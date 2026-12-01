package scheduler

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/sunerpy/pt-tools/models"
	"github.com/sunerpy/pt-tools/thirdpart/downloader"
)

// 低收益规则组（#934 P1）：组内的条件都满足才删，组与组之间、组与单条规则之间任一满足即删。

func seedsPtr(n int) *int { return &n }

func activePtr(v bool) *bool { return &v }

// lyGap 是检查间隔 10 分钟的任务允许的采样间隔（brushSampleMaxGap）。
var lyGap = brushSampleMaxGap(models.BrushTask{IntervalMin: 10})

// lySamples 是每 10 分钟一次、最早在 31 分钟前的采样，种子一直在下载或做种，累计上传都是 upAt30；
// seeds 依次记在 21、11、1 分钟前的那几次上。配上累计上传 30 MiB 的种子，最近 31 分钟平均约 16.5 KB/s。
func lySamples(upAt30 int64, seeds ...int) []models.BrushTorrentSample {
	var out []models.BrushTorrentSample
	for i, m := range []int{31, 21, 11, 1} {
		s := models.BrushTorrentSample{At: brushNow.Add(-time.Duration(m) * time.Minute), Uploaded: upAt30, Active: activePtr(true)}
		if i >= 1 && i-1 < len(seeds) {
			s.Seeds = seedsPtr(seeds[i-1])
		}
		out = append(out, s)
	}
	return out
}

func TestBrushLowYield(t *testing.T) {
	const mib = 1024 * 1024
	added := brushNow.Add(-2 * time.Hour)
	downloading := downloader.Torrent{State: downloader.TorrentDownloading, Progress: 0.4, TotalUploaded: 30 * mib, TotalSize: 50 * gib}
	seeding := downloader.Torrent{State: downloader.TorrentSeeding, Progress: 1, SeedingTime: 7200, TotalUploaded: 30 * mib, TotalSize: 50 * gib}
	base := models.BrushLowYieldRule{Name: "慢种", WindowMin: 30, MaxUploadKBs: 100}
	cases := []struct {
		name    string
		rule    func(*models.BrushLowYieldRule)
		bt      models.BrushTorrent
		tor     downloader.Torrent
		samples []models.BrushTorrentSample
		remove  bool
		reason  []string
	}{
		{
			name: "下载中、加入满一个窗口、平均上传低：删", bt: models.BrushTorrent{AddedAt: added}, tor: downloading, samples: lySamples(0),
			remove: true, reason: []string{"低收益「慢种」", "最近 30 分钟平均上传 16.5 KB/s，低于 100 KB/s"},
		},
		{name: "下载中、加入不满一个窗口：不删", bt: models.BrushTorrent{AddedAt: brushNow.Add(-20 * time.Minute)}, tor: downloading, samples: lySamples(0)},
		{name: "平均上传够快：不删", rule: func(r *models.BrushLowYieldRule) { r.MaxUploadKBs = 10 }, bt: models.BrushTorrent{AddedAt: added}, tor: downloading, samples: lySamples(0)},
		{name: "采样没覆盖整个窗口：不删", bt: models.BrushTorrent{AddedAt: added}, tor: downloading, samples: []models.BrushTorrentSample{{At: brushNow.Add(-10 * time.Minute)}}},
		{name: "累计上传变小（计数清零）：不删", bt: models.BrushTorrent{AddedAt: added}, tor: downloading, samples: lySamples(40 * mib)},
		{name: "已下完、做种满一个窗口：删", bt: models.BrushTorrent{AddedAt: added}, tor: seeding, samples: lySamples(0), remove: true, reason: []string{"低收益「慢种」"}},
		{
			name: "已下完、做种不满一个窗口：不删", bt: models.BrushTorrent{AddedAt: added},
			tor: downloader.Torrent{State: downloader.TorrentSeeding, Progress: 1, SeedingTime: 600, TotalUploaded: 30 * mib}, samples: lySamples(0),
		},
		{name: "只看下载中：已下完的不删", rule: func(r *models.BrushLowYieldRule) { r.Progress = models.BrushProgressDownloading }, bt: models.BrushTorrent{AddedAt: added}, tor: seeding, samples: lySamples(0)},
		{name: "只看已下完：下载中的不删", rule: func(r *models.BrushLowYieldRule) { r.Progress = models.BrushProgressCompleted }, bt: models.BrushTorrent{AddedAt: added}, tor: downloading, samples: lySamples(0)},
		{
			name: "体积在范围里：删，原因写体积", rule: func(r *models.BrushLowYieldRule) { r.MinSizeGB = 40 },
			bt: models.BrushTorrent{AddedAt: added, SizeBytes: 45 * gib}, tor: downloading, samples: lySamples(0), remove: true, reason: []string{"体积 45.0 GB"},
		},
		{name: "体积太小：不删", rule: func(r *models.BrushLowYieldRule) { r.MinSizeGB = 40 }, bt: models.BrushTorrent{AddedAt: added, SizeBytes: 20 * gib}, tor: downloading, samples: lySamples(0)},
		{name: "体积太大：不删", rule: func(r *models.BrushLowYieldRule) { r.MaxSizeGB = 40 }, bt: models.BrushTorrent{AddedAt: added, SizeBytes: 45 * gib}, tor: downloading, samples: lySamples(0)},
		{
			name: "体积未知时不按体积判", rule: func(r *models.BrushLowYieldRule) { r.MinSizeGB = 1 }, bt: models.BrushTorrent{AddedAt: added},
			tor: downloader.Torrent{State: downloader.TorrentDownloading, Progress: 0.4, TotalUploaded: 30 * mib}, samples: lySamples(0),
		},
		{
			name: "窗口里做种人数最多 12，不少于 10：删", rule: func(r *models.BrushLowYieldRule) { r.MinSeeds = 10 },
			bt: models.BrushTorrent{AddedAt: added}, tor: downloading, samples: lySamples(0, 3, 12, 8), remove: true, reason: []string{"做种人数最多 12，不少于 10"},
		},
		{name: "做种人数不够：不删", rule: func(r *models.BrushLowYieldRule) { r.MinSeeds = 10 }, bt: models.BrushTorrent{AddedAt: added}, tor: downloading, samples: lySamples(0, 3, 9)},
		{name: "窗口里没读到做种人数：不删", rule: func(r *models.BrushLowYieldRule) { r.MinSeeds = 1 }, bt: models.BrushTorrent{AddedAt: added}, tor: downloading, samples: lySamples(0)},
		{
			name: "窗口起点以前的人数不算", rule: func(r *models.BrushLowYieldRule) { r.MinSeeds = 10 }, bt: models.BrushTorrent{AddedAt: added}, tor: downloading,
			samples: func() []models.BrushTorrentSample {
				out := lySamples(0, 2)
				out[0].Seeds = seedsPtr(50) // 31 分钟前，窗口起点以前
				return out
			}(),
		},
		{name: "没有名称时写第几组", rule: func(r *models.BrushLowYieldRule) { r.Name = "" }, bt: models.BrushTorrent{AddedAt: added}, tor: downloading, samples: lySamples(0), remove: true, reason: []string{"低收益「第 3 组」"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rule := base
			if tc.rule != nil {
				tc.rule(&rule)
			}
			ok, why := brushLowYield(rule, 2, tc.bt, tc.tor, tc.samples, brushNow, lyGap)
			assert.Equal(t, tc.remove, ok, why)
			for _, want := range tc.reason {
				assert.Contains(t, why, want)
			}
		})
	}

	// 暂停、停止、排队、校验、出错、状态不明的种子不判
	for _, st := range []downloader.TorrentState{downloader.TorrentPaused, downloader.TorrentStopped, downloader.TorrentQueued, downloader.TorrentChecking, downloader.TorrentError, downloader.TorrentUnknown} {
		tor := downloading
		tor.State = st
		ok, _ := brushLowYield(base, 0, models.BrushTorrent{AddedAt: added}, tor, lySamples(0), brushNow, lyGap)
		assert.False(t, ok, st)
	}
	// 库里存着不对的旧值（没有窗口或平均上传）时不删
	ok, _ := brushLowYield(models.BrushLowYieldRule{WindowMin: 30}, 0, models.BrushTorrent{AddedAt: added}, downloading, lySamples(0), brushNow, lyGap)
	assert.False(t, ok)
	// 库里的进度不认识时不删（保存时只认三种）
	ok, _ = brushLowYield(models.BrushLowYieldRule{WindowMin: 30, MaxUploadKBs: 100, Progress: "Completed"}, 0, models.BrushTorrent{AddedAt: added}, seeding, lySamples(0), brushNow, lyGap)
	assert.False(t, ok)
}

// 组与单条规则之间任一满足即删；H&R 没做满时下载中的种子也不删；没有组时结果与以前一样
func TestBrushRemoval_LowYieldGroups(t *testing.T) {
	const mib = 1024 * 1024
	added := brushNow.Add(-2 * time.Hour)
	tor := downloader.Torrent{State: downloader.TorrentDownloading, Progress: 0.4, TotalUploaded: 30 * mib, Ratio: 0.1}
	slow := models.BrushLowYieldRule{Name: "慢种", WindowMin: 30, MaxUploadKBs: 100}
	never := models.BrushLowYieldRule{Name: "大包", WindowMin: 30, MaxUploadKBs: 100, MinSizeGB: 1000}
	task := models.BrushTask{IntervalMin: 10, LowYieldRules: models.BrushLowYieldRules{never, slow}}

	ok, why := brushRemoval(task, models.BrushTorrent{AddedAt: added}, tor, lySamples(0), 0, false, brushNow)
	assert.True(t, ok)
	assert.Contains(t, why, "低收益「慢种」", "第一组不满足，第二组满足")

	ok, _ = brushRemoval(task, models.BrushTorrent{AddedAt: added, HasHR: true, HRSeedTimeH: 72}, tor, lySamples(0), 0, false, brushNow)
	assert.False(t, ok, "H&R 没做满的不删，下载中的也一样")

	// 单条规则先判：分享率也满足时原因写分享率
	task.RemoveRatio = 0.05
	ok, why = brushRemoval(task, models.BrushTorrent{AddedAt: added}, tor, lySamples(0), 0, false, brushNow)
	assert.True(t, ok)
	assert.Contains(t, why, "分享率")

	// 没有组：以前的规则都不满足时不删
	ok, _ = brushRemoval(models.BrushTask{IntervalMin: 10}, models.BrushTorrent{AddedAt: added}, tor, lySamples(0), 0, false, brushNow)
	assert.False(t, ok)
}

// 几条规则的窗口不一样时采样一起读（按最长的窗口）：平均上传低速仍按它自己的窗口算起点
func TestBrushRemoval_LowSpeedUsesItsOwnWindow(t *testing.T) {
	const mib = 1024 * 1024
	task := models.BrushTask{
		IntervalMin: 10, RemoveLowSpeedKBs: 100, RemoveLowSpeedWindowMin: 30,
		LowYieldRules: models.BrushLowYieldRules{{Name: "长窗口", WindowMin: 120, MaxUploadKBs: 1}},
	}
	// 121 分钟前到 31 分钟前每 10 分钟多传 100 MiB，之后几乎不动：低速按 30 分钟算，应该删
	var samples []models.BrushTorrentSample
	for m := 121; m >= 1; m -= 10 {
		up := int64(min(121-m, 90)/10) * 100 * mib
		samples = append(samples, models.BrushTorrentSample{At: brushNow.Add(-time.Duration(m) * time.Minute), Uploaded: up, Active: activePtr(true)})
	}
	samples = append(samples, models.BrushTorrentSample{At: brushNow, Uploaded: 901 * mib, Active: activePtr(true)})
	tor := downloader.Torrent{State: downloader.TorrentSeeding, Progress: 1, SeedingTime: 3 * 3600, TotalUploaded: 901 * mib}
	ok, why := brushRemoval(task, models.BrushTorrent{AddedAt: brushNow.Add(-3 * time.Hour)}, tor, samples, 0, false, brushNow)
	assert.True(t, ok)
	assert.Contains(t, why, "最近 30 分钟平均上传 0.5 KB/s")
	assert.Equal(t, 120*time.Minute, brushSampleWindow(task))
	assert.Equal(t, 30*time.Minute, brushSampleWindow(models.BrushTask{RemoveLowSpeedKBs: 1, RemoveLowSpeedWindowMin: 30}))
	assert.Zero(t, brushSampleWindow(models.BrushTask{RemoveLowSpeedWindowMin: 30}), "低速没开、没有组时不读采样")
}

// 排队时上传不涨：排了 30 分钟、刚开始下载的种子不能按「最近 30 分钟平均上传」删（#967 评审）。
// 采样记下当时在不在下载或做种，窗口里有排队时的采样就不判；一直在下载、攒满一个窗口以后照常判。
func TestBrushMonitor_LowYieldQueuedNotJudged(t *testing.T) {
	r := newBrushRig(t)
	task := r.task(t, func(bt *models.BrushTask) {
		bt.Enabled = false
		bt.LowYieldRules = models.BrushLowYieldRules{{Name: "慢种", WindowMin: 30, MaxUploadKBs: 100}}
	})
	repo := models.NewBrushRepository(r.db.DB)
	bt := &models.BrushTorrent{
		TaskID: task.ID, InfoHash: "q", SiteName: "hdsky", TorrentID: "1", Title: "Queued",
		AddedAt: r.clock.Now().Add(-time.Hour), State: models.BrushTorrentActive, DownloaderID: 1,
	}
	require.NoError(t, repo.RecordAdded(bt, "2026-10-06"))
	r.dl.torrents = []downloader.Torrent{{ID: "id-q", InfoHash: "q", Tags: models.BrushTaskTag(task.ID), State: downloader.TorrentQueued, Progress: 0}}
	run := func() {
		t.Helper()
		_, err := r.mon.RunTask(context.Background(), task.ID)
		require.NoError(t, err)
	}
	for range 4 { // 排队 30 分钟：每 10 分钟一轮
		run()
		r.clock.Advance(10 * time.Minute)
	}
	// 开始下载，这一轮上传 1 MiB：窗口里有排队时的采样，不判
	r.dl.torrents[0].State = downloader.TorrentDownloading
	r.dl.torrents[0].TotalUploaded = 1024 * 1024
	run()
	assert.Empty(t, r.dl.removedSingle, "刚开始下载的种子不按排队那段时间算平均")
	var samples []models.BrushTorrentSample
	require.NoError(t, r.db.DB.Order("id").Find(&samples).Error)
	require.Len(t, samples, 5)
	require.NotNil(t, samples[0].Active)
	assert.False(t, *samples[0].Active, "排队时的采样记成不在传")
	require.NotNil(t, samples[4].Active)
	assert.True(t, *samples[4].Active)

	// 之后一直在下载、上传还是很慢：攒满一个窗口以后按组删
	for range 3 {
		r.clock.Advance(10 * time.Minute)
		run()
	}
	assert.Equal(t, []string{"id-q"}, r.dl.removedSingle)
}

func TestBrushSwarmSeeds(t *testing.T) {
	qb := newSchedFakeDownloader("qb")
	r := &swarmReader{ctx: context.Background(), dl: qb}
	n, ok := brushSwarmSeeds(r, downloader.Torrent{SwarmSeeds: 7, NumSeeds: 9})
	assert.True(t, ok)
	assert.Equal(t, 9, n, "qB 取种子群与连上的做种人数里大的")
	n, ok = brushSwarmSeeds(r, downloader.Torrent{SwarmSeeds: -1, NumSeeds: 3})
	assert.True(t, ok)
	assert.Equal(t, 3, n)

	tr := newSchedFakeDownloader("tr")
	tr.dlType = downloader.DownloaderTransmission
	tr.trackers["t1"] = []downloader.TorrentTracker{{Status: 2, Seeds: 15}, {Status: 1, Seeds: 99}}
	r = &swarmReader{ctx: context.Background(), dl: tr}
	n, ok = brushSwarmSeeds(r, downloader.Torrent{ID: "t1", InfoHash: "t1", SwarmSeeds: -1, SwarmLeechers: -1, NumSeeds: 40})
	assert.True(t, ok)
	assert.Equal(t, 15, n, "Transmission 读工作中的 tracker，不用 NumSeeds")
	tr.trackersErr = assert.AnError
	_, ok = brushSwarmSeeds(&swarmReader{ctx: context.Background(), dl: tr}, downloader.Torrent{ID: "t2", InfoHash: "t2", SwarmSeeds: -1, SwarmLeechers: -1})
	assert.False(t, ok)
}

// 经数据库走一遍：有按人数的组时采样记下做种人数，下载中的慢种按组删掉，原因写组名与数字；
// 没有按人数的组时不读人数
func TestBrushMonitor_LowYieldGroupRemovesDownloading(t *testing.T) {
	r := newBrushRig(t)
	task := r.task(t, func(bt *models.BrushTask) {
		bt.Enabled = false
		bt.LowYieldRules = models.BrushLowYieldRules{{Name: "人多慢种", WindowMin: 30, MaxUploadKBs: 100, MinSeeds: 10}}
	})
	tag := models.BrushTaskTag(task.ID)
	repo := models.NewBrushRepository(r.db.DB)
	bt := &models.BrushTorrent{
		TaskID: task.ID, InfoHash: "slow", SiteName: "hdsky", TorrentID: "1", Title: "Slow",
		AddedAt: r.clock.Now().Add(-time.Hour), State: models.BrushTorrentActive, DownloaderID: 1,
	}
	require.NoError(t, repo.RecordAdded(bt, "2026-10-06"))
	r.dl.torrents = []downloader.Torrent{{ID: "id-slow", InfoHash: "slow", Tags: tag, State: downloader.TorrentDownloading, Progress: 0.3, SwarmSeeds: 20, NumSeeds: 5}}

	// 第一轮：记下采样（人数 20），窗口还没覆盖，不删
	_, err := r.mon.RunTask(context.Background(), task.ID)
	require.NoError(t, err)
	assert.Empty(t, r.dl.removedSingle)
	var samples []models.BrushTorrentSample
	require.NoError(t, r.db.DB.Find(&samples).Error)
	require.Len(t, samples, 1)
	require.NotNil(t, samples[0].Seeds)
	assert.Equal(t, 20, *samples[0].Seeds)

	// 每 10 分钟跑一轮；30 分钟以后采样才覆盖整个窗口，上传只多了 1 MiB：窗口平均很低，人数够，删
	for range 2 {
		r.clock.Advance(10 * time.Minute)
		_, err = r.mon.RunTask(context.Background(), task.ID)
		require.NoError(t, err)
		assert.Empty(t, r.dl.removedSingle, "采样还没覆盖整个窗口")
	}
	r.clock.Advance(10 * time.Minute)
	r.dl.torrents[0].TotalUploaded = 1024 * 1024
	res, err := r.mon.RunTask(context.Background(), task.ID)
	require.NoError(t, err)
	assert.Equal(t, []string{"id-slow"}, r.dl.removedSingle)
	assert.Equal(t, 1, res.Removed)
	rows, _, err := repo.ListTorrents(task.ID, "", 1, 10)
	require.NoError(t, err)
	require.Len(t, rows, 1)
	assert.Equal(t, models.BrushTorrentRemoved, rows[0].State)
	assert.Contains(t, rows[0].RemoveReason, "低收益「人多慢种」")
	assert.Contains(t, rows[0].RemoveReason, "做种人数最多 20，不少于 10")

	// 没有按人数的组：采样不记人数
	r2 := newBrushRig(t)
	task2 := r2.task(t, func(bt *models.BrushTask) {
		bt.Enabled = false
		bt.LowYieldRules = models.BrushLowYieldRules{{WindowMin: 30, MaxUploadKBs: 1}}
	})
	bt2 := &models.BrushTorrent{
		TaskID: task2.ID, InfoHash: "h2", SiteName: "hdsky", TorrentID: "2", Title: "T2",
		AddedAt: r2.clock.Now(), State: models.BrushTorrentActive, DownloaderID: 1,
	}
	require.NoError(t, models.NewBrushRepository(r2.db.DB).RecordAdded(bt2, "2026-10-06"))
	r2.dl.torrents = []downloader.Torrent{{ID: "id-2", InfoHash: "h2", Tags: models.BrushTaskTag(task2.ID), State: downloader.TorrentDownloading, SwarmSeeds: 20}}
	_, err = r2.mon.RunTask(context.Background(), task2.ID)
	require.NoError(t, err)
	var s2 []models.BrushTorrentSample
	require.NoError(t, r2.db.DB.Find(&s2).Error)
	require.Len(t, s2, 1)
	assert.Nil(t, s2[0].Seeds)
}
