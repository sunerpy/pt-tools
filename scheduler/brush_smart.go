package scheduler

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"time"

	ptinternal "github.com/sunerpy/pt-tools/internal"
	"github.com/sunerpy/pt-tools/models"
	"github.com/sunerpy/pt-tools/thirdpart/downloader"
)

// 择优刷流（默认关，见 models.BrushTask.SmartReplace）：任务总体积到了上限、列表里又有新的种子因为它进不来时，
// 删掉上传效率最低的已下完种子，换进新种子。效率是最近 24 小时的平均上传 ÷ 体积（每 GB 每小时上传多少 MB），
// 按 brushWindowUpload 的规则算：采样不全、中间停过的不算，也就不会被换掉。一轮最多换 models.BrushSmartMaxPerRound 个；
// 要腾出的空间两个也不够时一个都不换。先删再推送：硬盘本来就快满时先推送会被空间闸门拒掉。
// 不用暂停代替删除：暂停以后不再向 tracker 汇报，有 H&R 风险。

// brushSmartWindow 是算上传效率的时间窗。
const brushSmartWindow = 24 * time.Hour

// brushSmartPick 是一个可以被换掉的种子与它的上传效率（MB/GB·h）。
type brushSmartPick struct {
	bt   models.BrushTorrent
	t    downloader.Torrent
	rate float64
}

// size 是这个种子算进任务总体积的体积（记录里的，没有时用下载器给的）。
func (p brushSmartPick) size() int64 {
	if p.bt.SizeBytes > 0 {
		return p.bt.SizeBytes
	}
	return p.t.TotalSize
}

// brushRate 是平均上传 kbs（KB/s）对 size 字节的种子的上传效率：每 GB 体积每小时上传多少 MB。
func brushRate(kbs float64, size int64) float64 {
	if size <= 0 {
		return math.Inf(1)
	}
	return kbs * 3600 / 1024 / (float64(size) / gib)
}

// brushRateText 是写进原因的效率：一位小数。
func brushRateText(rate float64) string {
	return strconv.FormatFloat(math.Floor(max(rate, 0)*10)/10, 'f', 1, 64)
}

// brushSmartLimits 是任务的两项设置（没填的用默认值）。
func brushSmartLimits(task models.BrushTask) (minKeep time.Duration, maxRate float64) {
	keepH := task.SmartMinKeepH
	if keepH <= 0 {
		keepH = models.DefaultBrushSmartMinKeepH
	}
	maxRate = task.SmartMaxMBPerGBH
	if maxRate <= 0 {
		maxRate = models.DefaultBrushSmartMaxMBPerGBH
	}
	return time.Duration(keepH * float64(time.Hour)), maxRate
}

// brushSmartEligible 报告这个种子能不能被换掉，能的时候给出效率。samples 是它最近 brushSmartWindow 的采样。
func brushSmartEligible(task models.BrushTask, bt models.BrushTorrent, t downloader.Torrent, samples []models.BrushTorrentSample, hrRatio float64, now time.Time) (float64, bool) {
	minKeep, maxRate := brushSmartLimits(task)
	if !brushCompleted(t) || time.Duration(t.SeedingTime)*time.Second < minKeep || brushHRPending(bt, t, hrRatio) {
		return 0, false
	}
	kbs, ok := brushWindowUpload(samples, t, now, brushSmartWindow, brushSampleMaxGap(task))
	if !ok {
		return 0, false
	}
	rate := brushRate(kbs, brushSmartPick{bt: bt, t: t}.size())
	return rate, rate < maxRate
}

// sortBrushSmart 按效率从低到高排（一样时先加入的在前）。
func sortBrushSmart(picks []brushSmartPick) {
	slices.SortStableFunc(picks, func(a, b brushSmartPick) int {
		switch {
		case a.rate < b.rate:
			return -1
		case a.rate > b.rate:
			return 1
		}
		return a.bt.AddedAt.Compare(b.bt.AddedAt)
	})
}

// brushSmartVictims 从排好序的 picks 里按效率从低到高取，取到腾出的体积不少于 need 为止，最多 slots 个；不够时返回 false。
func brushSmartVictims(picks []brushSmartPick, need int64, slots int) ([]brushSmartPick, bool) {
	var out []brushSmartPick
	var freed int64
	for _, p := range picks {
		if freed >= need || len(out) >= slots {
			break
		}
		out = append(out, p)
		freed += p.size()
	}
	return out, freed >= need && len(out) > 0
}

// brushSmart 是一轮里择优刷流的状态：能换掉的种子（第一次要用时读）、这一轮还能换几个，删除用的保护标签与共用数据判断。
type brushSmart struct {
	m       *BrushMonitor
	task    *models.BrushTask
	dl      downloader.Downloader
	active  []models.BrushTorrent
	byHash  map[string]downloader.Torrent
	loaded  bool
	picks   []brushSmartPick
	slots   int
	tags    []string
	tagsErr error
	sharing *downloader.DataSharing
	removed map[string]bool
}

func (m *BrushMonitor) newBrushSmart(task *models.BrushTask, dl downloader.Downloader, active []models.BrushTorrent, byHash map[string]downloader.Torrent) *brushSmart {
	if !task.SmartReplace || task.MaxTotalSizeGB <= 0 {
		return nil
	}
	return &brushSmart{m: m, task: task, dl: dl, active: active, byHash: byHash, slots: models.BrushSmartMaxPerRound, removed: map[string]bool{}}
}

// load 读能换掉的种子（只看这个任务现在的下载器里的）。
func (s *brushSmart) load(res *BrushRunResult) {
	if s.loaded {
		return
	}
	s.loaded = true
	s.tags, s.tagsErr = s.m.protectTags()
	now := s.m.cfg.Clock.Now()
	hrRatio := ptinternal.SiteHRUploadRatio(s.task.SiteName)
	all := make([]downloader.Torrent, 0, len(s.byHash))
	for _, t := range s.byHash {
		all = append(all, t)
	}
	s.sharing = downloader.NewDataSharing(all, downloader.FilesOf(s.dl))
	for _, bt := range s.active {
		if bt.DownloaderID != 0 && bt.DownloaderID != s.task.DownloaderID {
			continue
		}
		t, ok := s.byHash[bt.InfoHash]
		if !ok || !brushCompleted(t) {
			continue
		}
		samples, err := s.m.repo.SamplesSince(bt.ID, now.Add(-brushSmartWindow))
		if err != nil {
			res.addError(err.Error())
			continue
		}
		if rate, ok := brushSmartEligible(*s.task, bt, t, samples, hrRatio, now); ok {
			s.picks = append(s.picks, brushSmartPick{bt: bt, t: t, rate: rate})
		}
	}
	sortBrushSmart(s.picks)
}

// plan 是给一个体积 need 的空缺要换掉的种子；换不了时 why 写明原因。
func (s *brushSmart) plan(need int64, res *BrushRunResult) (victims []brushSmartPick, why string) {
	if s.slots <= 0 {
		return nil, fmt.Sprintf("择优刷流这一轮已经换了 %d 个", models.BrushSmartMaxPerRound)
	}
	s.load(res)
	if s.tagsErr != nil {
		return nil, "择优刷流：读不出保护标签，这一轮不换"
	}
	victims, ok := brushSmartVictims(s.picks, need, s.slots)
	if !ok {
		minKeep, maxRate := brushSmartLimits(*s.task)
		return nil, fmt.Sprintf("择优刷流：没有能换掉的种子腾出 %s（要做种满 %s 小时、H&R 已做满、最近 24 小时上传效率低于 %s MB/GB·h，最多换 %d 个）",
			brushGB(need), strconv.FormatFloat(minKeep.Hours(), 'f', -1, 64), brushRateText(maxRate), s.slots)
	}
	return victims, ""
}

// replace 删掉 victims 给 title 腾位置，返回腾出的体积；有一个没删成时返回 false（这一轮不再加种）。
func (s *brushSmart) replace(victims []brushSmartPick, title string, res *BrushRunResult) (int64, bool) {
	_, maxRate := brushSmartLimits(*s.task)
	var freed int64
	for _, v := range victims {
		reason := fmt.Sprintf("择优刷流：最近 24 小时上传效率 %s MB/GB·h，低于 %s，换成 %s", brushRateText(v.rate), brushRateText(maxRate), title)
		bt := v.bt
		done, _ := s.m.removeLocked(s.task, s.dl, &bt, v.t, reason, s.tags, s.sharing, s.removed, res)
		s.picks = slices.DeleteFunc(s.picks, func(p brushSmartPick) bool { return p.bt.ID == v.bt.ID })
		if !done {
			return freed, false
		}
		s.removed[downloader.TorrentKey(v.t)] = true
		s.slots--
		freed += v.size()
	}
	return freed, true
}
