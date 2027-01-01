package internal

import (
	"context"
	"errors"
	"fmt"
	"math"
	"time"

	"github.com/sunerpy/pt-tools/core"
	"github.com/sunerpy/pt-tools/global"
	"github.com/sunerpy/pt-tools/models"
	"github.com/sunerpy/pt-tools/thirdpart/downloader"
)

// PathSpaceInfo 中的字节数针对一个保存目录，不合计多条路径返回的可用空间。
type PathSpaceInfo struct {
	FreeBytes      int64  `json:"free_bytes"`
	PendingBytes   int64  `json:"pending_bytes"`
	ReservedBytes  int64  `json:"reserved_bytes"`
	FloorBytes     int64  `json:"floor_bytes"`
	AvailableBytes int64  `json:"available_bytes"`
	VolumeGroup    string `json:"volume_group"`
}

type volumeLayout map[uint][]models.DownloaderDirectory

func (v volumeLayout) group(id uint, path string) string {
	if !downloader.ValidVolumePath(path) {
		return ""
	}
	return models.VolumeGroupAt(v[id], path)
}

// 未知卷可能和目标卷共用磁盘，只有两边都已标明且不同时才扣除别的卷的占用。
func mayShareVolume(a, b string) bool { return a == "" || b == "" || a == b }

// pendingOn 对每个任务最多计一次。跨卷搬入时目标卷要容纳整份文件，
// 临时卷只扣剩余下载量。正在移动时 qB 可能已更新路径，按整份保守计算。
func (v volumeLayout) pendingOn(id uint, group string, it downloader.PendingItem) int64 {
	if it.Moving {
		return it.Size
	}
	dest := v.group(id, it.SavePath)
	if it.DownloadPath != "" {
		tmp := v.group(id, it.DownloadPath)
		if mayShareVolume(dest, group) && (tmp == "" || dest != tmp) {
			return it.Size
		}
		if mayShareVolume(tmp, group) {
			return it.Remaining
		}
	}
	if mayShareVolume(dest, group) || (it.ContentPath != "" && mayShareVolume(v.group(id, it.ContentPath), group)) {
		return it.Remaining
	}
	return 0
}

func spaceSum(a, b int64) int64 {
	if b < 0 || a > math.MaxInt64-b {
		return math.MaxInt64
	}
	return a + b
}

// CheckBrushPathSpace 提供编辑页和保存时的只读预览。实际推送在 PushMutex 下重新读取并预留。
func CheckBrushPathSpace(ctx context.Context, dl downloader.Downloader, target models.DownloaderSetting, savePath string) (PathSpaceInfo, error) {
	return brushPathSpace(ctx, dl, target, savePath, false)
}

var (
	errPathUnavailable = errors.New("无法核实保存目录空间，请确认 qBittorrent 为 5.3 或更高版本、目录已存在且可读")
	errPathConfig      = errors.New("无法核实磁盘保护或卷分组设置，暂停加种")
)

func brushPathSpace(ctx context.Context, dl downloader.Downloader, target models.DownloaderSetting, savePath string, commit bool) (PathSpaceInfo, error) {
	var info PathSpaceInfo
	client, ok := dl.(downloader.PathSpaceClient)
	if !ok || target.Type != string(downloader.DownloaderQBittorrent) {
		return info, errors.New("按目录检查空间需要 qBittorrent 5.3 或更高版本")
	}
	if !downloader.ValidVolumePath(savePath) {
		return info, errors.New("请填写下载器内已存在的绝对保存目录")
	}
	if global.GlobalDB == nil || target.ID == 0 || target.Name == "" {
		return info, errPathConfig
	}
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	db := global.GlobalDB.DB.WithContext(ctx)
	cfg, err := core.NewConfigStore(global.GlobalDB).DiskProtectionSettings(ctx)
	if err != nil {
		return info, errPathConfig
	}
	if cfg.CleanupDiskProtect {
		floor := max(0, cfg.CleanupMinDiskSpaceGB) + max(0, cfg.BrushDiskHeadroomGB)
		if math.IsNaN(floor) || floor >= float64(math.MaxInt64)/gibiByte {
			return info, errPathConfig
		}
		info.FloorBytes = int64(floor * gibiByte)
	}
	var rows []models.DownloaderDirectory
	if err = db.Where("volume_group <> ''").Find(&rows).Error; err != nil {
		return info, errPathConfig
	}
	layout := volumeLayout{}
	for _, r := range rows {
		layout[r.DownloaderID] = append(layout[r.DownloaderID], r)
	}
	info.VolumeGroup = layout.group(target.ID, savePath)
	free, err := client.GetFreeSpaceAtPath(ctx, savePath)
	if err != nil || free < 0 {
		if errors.Is(err, downloader.ErrCapabilityUnsupported) {
			return info, errors.New("当前下载器不支持按目录检查空间，请使用 qBittorrent 5.3 或更高版本")
		}
		return info, errPathUnavailable
	}
	info.FreeBytes = free

	seen := map[string]map[string]struct{}{}
	account := func(id uint, name string, c downloader.PathSpaceClient) error {
		snap, readErr := c.PathPendingSnapshot(ctx)
		if readErr != nil {
			return errors.New("无法核实下载中任务的路径和待占用空间，请检查下载器连接和版本")
		}
		seen[name] = snap.Hashes
		for _, it := range snap.Items {
			if it.Remaining < 0 || it.Size < it.Remaining || it.Size <= 0 {
				return errors.New("下载器返回的未完成任务体积无效，暂停加种")
			}
			info.PendingBytes = spaceSum(info.PendingBytes, layout.pendingOn(id, info.VolumeGroup, it))
		}
		return nil
	}
	if err = account(target.ID, target.Name, client); err != nil {
		return info, err
	}
	// 同一组也可以跨下载器。只连接显式共用这一组的其他启用下载器，不向每一台发请求。
	if info.VolumeGroup != "" {
		var peers []models.DownloaderSetting
		if err = db.Select("id", "name").Where("enabled = ? AND id <> ? AND id IN (?)", true, target.ID,
			db.Model(&models.DownloaderDirectory{}).Select("downloader_id").Where("volume_group = ?", info.VolumeGroup)).Find(&peers).Error; err != nil {
			return info, errPathConfig
		}
		for _, peer := range peers {
			client, connErr := sharedVolumeClient(ctx, peer.Name)
			if connErr != nil {
				return info, connErr
			}
			if err = account(peer.ID, peer.Name, client); err != nil {
				return info, err
			}
		}
	}
	if ctx.Err() != nil {
		return info, errors.New("核实保存目录空间超时或已取消")
	}
	info.ReservedBytes = GetDiskBudget().reservedFor(layout, info.VolumeGroup, seen, commit)
	info.AvailableBytes = max(0, free-spaceSum(spaceSum(info.PendingBytes, info.ReservedBytes), info.FloorBytes))
	return info, nil
}

func sharedVolumeClient(ctx context.Context, name string) (downloader.PathSpaceClient, error) {
	if mgr := GetGlobalDownloaderManager(); mgr != nil {
		dl, err := mgr.GetDownloaderContext(ctx, name)
		if c, ok := dl.(downloader.PathSpaceClient); ok && err == nil {
			return c, nil
		}
	}
	return nil, errors.New("无法连接同卷的其他下载器，不能核实待占用空间")
}

// 路径保护只影响本次加种。目标卷不足不触发按默认盘运作的紧急删种。
func reserveBrushPath(ctx context.Context, dl downloader.Downloader, target pushTarget, req PushTorrentRequest, hash string, size int64) (func(), *PushTorrentResult) {
	reject := func(status PushStatus, reason string) (func(), *PushTorrentResult) {
		return nil, rejectPush(req, false, hash, status, reason)
	}
	if size <= 0 {
		return reject(PushStatusRejectedDisk, "无法核实种子体积，暂停按目录加种")
	}
	info, err := brushPathSpace(ctx, dl, models.DownloaderSetting{ID: target.ID, Name: target.Name, Type: string(downloader.DownloaderQBittorrent)}, req.SavePath, true)
	if err != nil {
		return reject(PushStatusRejectedDisk, err.Error())
	}
	if info.AvailableBytes < size {
		status := PushStatusRejectedTooLarge
		if info.AvailableBytes == 0 {
			status = PushStatusRejectedDisk
		}
		return reject(status, fmt.Sprintf("保存目录可用 %.2f GiB，待占用 %.2f GiB，已预留 %.2f GiB，保护线 %.2f GiB，剩余可刷 %.2f GiB，种子需要 %.2f GiB",
			float64(info.FreeBytes)/gibiByte, float64(info.PendingBytes)/gibiByte, float64(info.ReservedBytes)/gibiByte, float64(info.FloorBytes)/gibiByte, float64(info.AvailableBytes)/gibiByte, float64(size)/gibiByte))
	}
	return GetDiskBudget().reservePath(target.Name, hash, size, target.ID, req.SavePath), nil
}
