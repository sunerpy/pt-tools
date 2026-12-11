package scheduler

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/sunerpy/pt-tools/models"
	v2 "github.com/sunerpy/pt-tools/site/v2"
	"github.com/sunerpy/pt-tools/thirdpart/downloader"
)

// smartTask 是开了择优刷流的任务：总体积 10 GB，下载数不限。
func (r *brushRig) smartTask(t *testing.T, mod func(*models.BrushTask)) *models.BrushTask {
	t.Helper()
	return r.task(t, func(bt *models.BrushTask) {
		bt.MaxDownloading, bt.MaxTotalSizeGB = 10, 10
		bt.SmartReplace, bt.SmartMinKeepH, bt.SmartMaxMBPerGBH = true, 24, 50
		if mod != nil {
			mod(bt)
		}
	})
}

// seeding 记一个这个任务在做、已经下完的 4 GiB 种子：做种 seedH 小时，过去 25 小时每 10 分钟一次采样，每小时上传 upPerHour。
func (r *brushRig) seeding(t *testing.T, task *models.BrushTask, hash string, seedH int, upPerHour int64, mod func(*models.BrushTorrent)) *models.BrushTorrent {
	t.Helper()
	repo := models.NewBrushRepository(r.db.DB)
	now := r.clock.Now()
	bt := &models.BrushTorrent{
		TaskID: task.ID, InfoHash: hash, SiteName: "hdsky", TorrentID: "old-" + hash, Title: "Old " + hash,
		SizeBytes: 4 * gib, AddedAt: now.Add(-time.Duration(seedH+2) * time.Hour), State: models.BrushTorrentActive, DownloaderID: 1,
	}
	if mod != nil {
		mod(bt)
	}
	require.NoError(t, repo.RecordAdded(bt, "2026-10-05"))
	active := true
	start := now.Add(-25 * time.Hour)
	var up int64
	for at := start; !at.After(now.Add(-10 * time.Minute)); at = at.Add(10 * time.Minute) {
		up = int64(at.Sub(start).Hours() * float64(upPerHour))
		require.NoError(t, r.db.DB.Create(&models.BrushTorrentSample{BrushTorrentID: bt.ID, At: at, Uploaded: up, Active: &active}).Error)
	}
	r.dl.torrents = append(r.dl.torrents, downloader.Torrent{
		ID: "id-" + hash, InfoHash: hash, Tags: models.BrushTaskTag(task.ID), State: downloader.TorrentSeeding,
		Progress: 1, IsCompleted: true, TotalSize: 4 * gib, SeedingTime: int64(seedH) * 3600,
		TotalUploaded: int64(25 * float64(upPerHour)),
	})
	return bt
}

func smartRow(t *testing.T, r *brushRig, id uint) models.BrushTorrent {
	t.Helper()
	var row models.BrushTorrent
	require.NoError(t, r.db.DB.First(&row, id).Error)
	return row
}

// 任务总体积满了、又有新的免费种子：删掉上传效率最低、做种满 24 小时、低于阈值的已下完种子，换进新种子；效率高的不动。
func TestBrushSmartReplace(t *testing.T) {
	r := newBrushRig(t)
	task := r.smartTask(t, nil)
	slow := r.seeding(t, task, "slow", 30, 20<<20, nil) // 每小时 20 MiB：5 MB/GB·h
	fast := r.seeding(t, task, "fast", 30, 2<<30, nil)  // 每小时 2 GiB
	r.addItem(t, "1", nil)

	res, err := r.mon.RunTask(context.Background(), task.ID)
	require.NoError(t, err)
	assert.Equal(t, 1, res.Added, res.Summary())
	assert.Equal(t, []string{"id-slow"}, r.dl.removedSingle)
	got := smartRow(t, r, slow.ID)
	assert.Equal(t, models.BrushTorrentRemoved, got.State)
	assert.Contains(t, got.RemoveReason, "择优刷流")
	assert.Contains(t, got.RemoveReason, "MB/GB·h")
	assert.Equal(t, models.BrushTorrentActive, smartRow(t, r, fast.ID).State)
	steps := stepTexts(onlyRun(t, r, task.ID), brushStepRemove)
	require.Len(t, steps, 1)
	assert.Contains(t, steps[0], "择优刷流")
	assert.Contains(t, steps[0], "Title 1")

	// 一开始就超出了总体积（只差总体积）：照样读列表，换不出来时写明原因
	r2 := newBrushRig(t)
	task2 := r2.smartTask(t, func(bt *models.BrushTask) { bt.MaxTotalSizeGB = 7 })
	r2.seeding(t, task2, "x", 30, 20<<20, nil)
	r2.seeding(t, task2, "y", 30, 2<<30, nil)
	r2.addItem(t, "9", nil)
	res, err = r2.mon.RunTask(context.Background(), task2.ID)
	require.NoError(t, err)
	assert.Len(t, r2.site.searches, 1, "照样读列表")
	assert.Zero(t, res.Added)
	assert.Empty(t, r2.dl.removedSingle, "要腾出 5 GB，只有一个能换：一个都不换")
	assert.Contains(t, res.Stopped, "没有能换掉的种子腾出 5.00 GB")
}

// 不换：没开择优刷流；做种不到 24 小时；H&R 还没做满；效率不低于阈值；采样不全（不知道效率）；同时下载数到上限（不是总体积）。
func TestBrushSmartReplaceGuards(t *testing.T) {
	cases := []struct {
		name  string
		task  func(*models.BrushTask)
		seedH int
		up    int64
		row   func(*models.BrushTorrent)
		gap   bool
		why   string
	}{
		{name: "关着", task: func(bt *models.BrushTask) { bt.SmartReplace = false }, seedH: 30, up: 20 << 20, why: "任务总体积将超过"},
		{name: "做种不到 24 小时", seedH: 10, up: 20 << 20, why: "没有能换掉的"},
		{name: "H&R 没做满", seedH: 30, up: 20 << 20, row: func(bt *models.BrushTorrent) { bt.HasHR, bt.HRSeedTimeH = true, 72 }, why: "没有能换掉的"},
		{name: "效率不低", seedH: 30, up: 1 << 30, why: "没有能换掉的"},
		{name: "采样不全", seedH: 30, up: 20 << 20, gap: true, why: "没有能换掉的"},
		{name: "下载数到上限", task: func(bt *models.BrushTask) { bt.MaxDownloading = 1 }, seedH: 30, up: 20 << 20, why: "达到上限"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			r := newBrushRig(t)
			task := r.smartTask(t, c.task)
			a := r.seeding(t, task, "a", c.seedH, c.up, c.row)
			r.seeding(t, task, "b", 30, 1<<30, nil)
			if c.gap {
				require.NoError(t, r.db.DB.Where("brush_torrent_id = ? AND julianday(at) > julianday(?)", a.ID, r.clock.Now().Add(-12*time.Hour)).
					Where("julianday(at) < julianday(?)", r.clock.Now().Add(-8*time.Hour)).Delete(&models.BrushTorrentSample{}).Error)
			}
			if c.name == "下载数到上限" {
				r.dl.torrents[0].Progress, r.dl.torrents[0].State = 0.5, downloader.TorrentDownloading
				require.NoError(t, r.db.DB.Model(&models.BrushTorrent{}).Where("id = ?", a.ID).Update("progress", 0.5).Error)
			}
			r.addItem(t, "1", nil)
			res, err := r.mon.RunTask(context.Background(), task.ID)
			require.NoError(t, err)
			assert.Zero(t, res.Added, res.Summary())
			assert.Empty(t, r.dl.removedSingle)
			assert.Contains(t, res.Stopped, c.why)
		})
	}
}

// 一轮最多换 2 个；总体积一开始就满了也照样读列表（只差总体积时）。
func TestBrushSmartReplaceAtMostTwo(t *testing.T) {
	r := newBrushRig(t)
	task := r.smartTask(t, func(bt *models.BrushTask) { bt.MaxTotalSizeGB = 12 })
	for _, h := range []string{"a", "b", "c"} {
		r.seeding(t, task, h, 30, int64(len(h))<<20, nil)
	}
	for i := 1; i <= 3; i++ {
		r.addItem(t, fmt.Sprint(i), nil)
	}
	res, err := r.mon.RunTask(context.Background(), task.ID)
	require.NoError(t, err)
	assert.Equal(t, 2, res.Added, res.Summary())
	assert.Len(t, r.dl.removedSingle, 2)
	assert.Contains(t, res.Stopped, "择优刷流这一轮已经换了 2 个")
}

// 换掉的按效率从低到高；要腾出的比一个大时换两个，两个也不够时一个都不换。
func TestBrushSmartVictims(t *testing.T) {
	pick := func(id uint, size int64, rate float64) brushSmartPick {
		return brushSmartPick{bt: models.BrushTorrent{ID: id, SizeBytes: size}, rate: rate}
	}
	cands := []brushSmartPick{pick(1, 4*gib, 9), pick(2, 2*gib, 1), pick(3, 4*gib, 5)}
	sortBrushSmart(cands)
	assert.Equal(t, []uint{2, 3, 1}, []uint{cands[0].bt.ID, cands[1].bt.ID, cands[2].bt.ID})
	got, ok := brushSmartVictims(cands, 1*gib, 2)
	require.True(t, ok)
	assert.Equal(t, uint(2), got[0].bt.ID)
	got, ok = brushSmartVictims(cands, 5*gib, 2)
	require.True(t, ok)
	assert.Len(t, got, 2)
	_, ok = brushSmartVictims(cands, 9*gib, 2)
	assert.False(t, ok, "两个也不够")
	_, ok = brushSmartVictims(cands, 1*gib, 0)
	assert.False(t, ok, "这一轮已经换满")
	assert.Equal(t, "5.0", brushRateText(5.04))
	assert.InDelta(t, 5, brushRate(20.0*1024/3600, 4*gib), 0.01, "每秒 20/3.6 KiB，4 GiB：每 GB 每小时 5 MB")
	_ = v2.DiscountFree
}

// 设置没填的用默认值；记录里没有体积时用下载器给的；体积为 0 时效率当作无穷大（不换）。
func TestBrushSmartLimitsAndSize(t *testing.T) {
	keep, rate := brushSmartLimits(models.BrushTask{})
	assert.Equal(t, 24*time.Hour, keep)
	assert.InDelta(t, 50, rate, 0)
	keep, rate = brushSmartLimits(models.BrushTask{SmartMinKeepH: 1.5, SmartMaxMBPerGBH: 8})
	assert.Equal(t, 90*time.Minute, keep)
	assert.InDelta(t, 8, rate, 0)
	assert.Equal(t, int64(3*gib), brushSmartPick{t: downloader.Torrent{TotalSize: 3 * gib}}.size())
	assert.True(t, brushRate(100, 0) > 1e300)
}

// 要换掉的种子删不成（下载器报错）：这一轮不再加种，新种子不推；别的下载器里的旧记录不当作能换的。
func TestBrushSmartReplaceRemoveFails(t *testing.T) {
	r := newBrushRig(t)
	task := r.smartTask(t, nil)
	r.seeding(t, task, "slow", 30, 20<<20, nil)
	r.seeding(t, task, "elsewhere", 30, 1<<20, func(bt *models.BrushTorrent) { bt.DownloaderID = 7 })
	r.addItem(t, "1", nil)
	r.dl.removeErr = assert.AnError
	res, err := r.mon.RunTask(context.Background(), task.ID)
	require.NoError(t, err)
	assert.Zero(t, res.Added)
	assert.Empty(t, r.pushes, "删不成时不推")
	assert.Contains(t, res.Stopped, "择优刷流没有删成")
}
