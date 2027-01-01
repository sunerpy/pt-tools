package scheduler

import (
	"fmt"
	"strings"

	"github.com/sunerpy/pt-tools/models"
	"github.com/sunerpy/pt-tools/thirdpart/downloader"
)

// GetDiskInfo 只反映 qB 的默认保存目录。配置多卷后不能因为默认盘告急就去删其他盘的数据。
type emergencyVolume struct {
	dlID  uint
	group string
	dirs  []models.DownloaderDirectory
}

// 未配置分卷时沿用原有范围。读不到分组或默认盘时停止额外挑选，常规删种独立执行。
func (c *CleanupMonitor) defaultVolume(dlName, path string) (emergencyVolume, string) {
	var v emergencyVolume
	var ds models.DownloaderSetting
	const unknown = "无法核实默认卷分组，跳过额外紧急清理"
	if err := c.db.Select("id").Where("name = ?", dlName).Limit(1).Find(&ds).Error; err != nil {
		return v, unknown
	}
	// 热更新期间旧的实例名可能已经查不到。此时只要有任何分卷配置就不能退回单盘清理。
	v.dlID = ds.ID
	dirs := c.db.Where("volume_group <> ''")
	configured := c.db.Model(&models.BrushTask{}).Where("path_space = ?", true)
	if ds.ID != 0 {
		dirs = dirs.Where("downloader_id = ?", ds.ID)
		configured = configured.Where("downloader_id = ?", ds.ID)
	}
	if err := dirs.Find(&v.dirs).Error; err != nil {
		return v, unknown
	}
	if len(v.dirs) == 0 {
		var tasks int64
		if err := configured.Count(&tasks).Error; err != nil {
			return v, unknown
		}
		if tasks == 0 {
			return v, ""
		}
	}
	if ds.ID == 0 {
		return v, unknown
	}
	if downloader.ValidVolumePath(path) {
		v.group = models.VolumeGroupAt(v.dirs, path)
	}
	if v.group == "" {
		return v, "默认保存目录缺失或未标注卷组，跳过额外紧急清理"
	}
	return v, ""
}

func (v emergencyVolume) eligible(t downloader.Torrent) bool {
	// 没下完、正在移动或校验的任务可能还占着临时盘。保存目录和实际内容路径都要属于默认卷。
	if (!t.IsCompleted && t.Progress < 1) || t.AmountLeft != 0 {
		return false
	}
	switch t.State {
	case downloader.TorrentSeeding, downloader.TorrentPaused, downloader.TorrentStopped, downloader.TorrentQueued:
	default:
		return false
	}
	return downloader.ValidVolumePath(t.SavePath) && downloader.ValidVolumePath(t.ContentPath) &&
		models.VolumeGroupAt(v.dirs, t.SavePath) == v.group && models.VolumeGroupAt(v.dirs, t.ContentPath) == v.group
}

func (v emergencyVolume) onlyDefault(list []downloader.Torrent) []downloader.Torrent {
	if v.group == "" {
		return list
	}
	var out []downloader.Torrent
	for _, t := range list {
		if v.eligible(t) {
			out = append(out, t)
		}
	}
	return out
}

// 保留额外挑中的任务 ID。执行前复查发现归属或共享关系变化时，取消这批额外删除。
type emergencySelection struct {
	dlName string
	dlID   uint
	group  string
	extra  map[string]bool
}

func (c *CleanupMonitor) addEmergency(cfg *models.SettingsGlobal, dl downloader.Downloader, res *CleanupResult, sharing *downloader.DataSharing, candidates []downloader.Torrent,
	followers reseedFollowers, regular []downloader.Torrent, reasons map[string][]string,
) ([]downloader.Torrent, *emergencySelection) {
	disk, err := dl.GetDiskInfo()
	if err != nil || disk.FreeSpace < 0 {
		res.Notes = append(res.Notes, "读不到默认盘可用空间，跳过额外紧急清理")
		return regular, nil
	}
	freeGB := float64(disk.FreeSpace) / (1 << 30)
	if freeGB >= cfg.CleanupMinDiskSpaceGB {
		return regular, nil
	}
	res.Emergency, res.FreeGB = true, freeGB
	if !cfg.CleanupRemoveData {
		res.Notes = append(res.Notes, "剩余空间低于下限，但没打开「删除时连数据文件一起删」：紧急清理腾不出空间，没有多删")
		return regular, nil
	}
	var v emergencyVolume
	if dl.GetType() == downloader.DownloaderQBittorrent {
		var note string
		v, note = c.defaultVolume(res.Downloader, disk.Path)
		if note != "" {
			res.Notes = append(res.Notes, note)
			return regular, nil
		}
	}
	if v.group != "" {
		res.Notes = append(res.Notes, "仅在默认卷组「"+v.group+"」内额外挑选已完成且路径可确认的种子")
		candidates = v.onlyDefault(candidates)
		followers = followers.limitTo(v.onlyDefault(followers.list))
	}
	// 其他卷常规清理释放的空间不能抵消默认盘的缺口。共享判断仍用这台下载器上的全部种子。
	counted := v.onlyDefault(regular)
	picked := c.emergencyCleanup(cfg, sharing, c.withoutLinked(candidates, res.Downloader),
		followers.limitTo(c.withoutLinked(followers.list, res.Downloader)), counted, freeGB)
	if len(picked) == len(counted) {
		return regular, nil
	}
	why := fmt.Sprintf("剩余空间不足（剩 %.1f GB，下限 %.1f GB），紧急清理", freeGB, cfg.CleanupMinDiskSpaceGB)
	extras := picked[len(counted):]
	for _, t := range extras {
		if src, ok := followers.of[downloader.TorrentKey(t)]; ok {
			reasons[t.ID] = followReason(followers.byKey[src])
			continue
		}
		reasons[t.ID] = []string{why}
	}
	selected := followers.withFollowers(append(regular, extras...), reasons)
	if dl.GetType() != downloader.DownloaderQBittorrent {
		return selected, nil
	}
	extra := map[string]bool{}
	for _, t := range selected[len(regular):] {
		extra[t.ID] = true
	}
	return selected, &emergencySelection{dlName: res.Downloader, dlID: v.dlID, group: v.group, extra: extra}
}

func (c *CleanupMonitor) confirmEmergency(cfg *models.SettingsGlobal, dl downloader.Downloader, sel *emergencySelection,
	all []downloader.Torrent, fresh map[string]downloader.Torrent, drop map[string]bool, sharing *downloader.DataSharing,
) bool {
	var disk downloader.DiskInfo
	if sel.group != "" {
		var err error
		disk, err = dl.GetDiskInfo()
		if err != nil || disk.FreeSpace < 0 || float64(disk.FreeSpace)/(1<<30) >= cfg.CleanupMinDiskSpaceGB {
			return false
		}
	}
	v, note := c.defaultVolume(sel.dlName, disk.Path)
	if note != "" || v.dlID != sel.dlID || v.group != sel.group {
		return false
	}
	if v.group == "" {
		return true
	}
	deleting := map[string]bool{}
	for _, t := range all {
		if !drop[t.ID] {
			deleting[downloader.TorrentKey(fresh[t.ID])] = true
		}
	}
	for _, t := range all {
		if !sel.extra[t.ID] {
			continue
		}
		now := fresh[t.ID]
		if drop[t.ID] || !strings.EqualFold(t.InfoHash, now.InfoHash) || t.SavePath != now.SavePath || t.ContentPath != now.ContentPath ||
			!v.eligible(now) || sharing.Shares(now, deleting) {
			return false
		}
	}
	return true
}
