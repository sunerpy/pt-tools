package models

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func newBrushTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	return newMemDB(t, &BrushTask{}, &BrushTorrent{}, &BrushTorrentSample{}, &BrushDailyStat{}, &BrushRun{})
}

func TestBrushTask_TagList(t *testing.T) {
	task := BrushTask{ID: 7, SiteName: "hdsky", Tags: " 刷流 ,hdsky, PT-TOOLS-BRUSH ,,extra"}
	assert.Equal(t, []string{"hdsky", "pt-tools-brush", "pt-brush-7", "刷流", "extra"}, task.TagList(),
		"站点名、总标签、任务标签在前，用户标签去重（大小写不敏感）后跟上")
}

func TestBrushRepository_SaveTaskKeepsRunColumns(t *testing.T) {
	repo := NewBrushRepository(newBrushTestDB(t))
	task := &BrushTask{Name: "a", SiteName: "hdsky", DownloaderID: 1, IntervalMin: 10, ExcludeHR: true}
	require.NoError(t, repo.SaveTask(task))
	require.NotZero(t, task.ID)
	at := time.Date(2026, 10, 6, 1, 0, 0, 0, time.UTC)
	require.NoError(t, repo.MarkRun(task.ID, at, "加入 1 个", ""))

	task.Enabled = true
	task.ExcludeHR = false
	task.LastResult = "不该写进去"
	require.NoError(t, repo.SaveTask(task))

	got, err := repo.GetTask(task.ID)
	require.NoError(t, err)
	assert.True(t, got.Enabled)
	assert.False(t, got.ExcludeHR, "零值也要写回（整行更新）")
	assert.Equal(t, "加入 1 个", got.LastResult, "保存配置不覆盖运行状态列")
	require.NotNil(t, got.LastRunAt)
	assert.True(t, got.LastRunAt.Equal(at))

	_, err = repo.GetTask(999)
	assert.ErrorIs(t, err, ErrBrushTaskNotFound)
}

// 新建时的零值（关掉的开关、0 表示不限）原样写入，不被列的默认值顶掉：
// remove_with_data=false 被存成 true 就会在删种时连文件一起删。
func TestBrushRepository_CreateKeepsZeroValues(t *testing.T) {
	repo := NewBrushRepository(newBrushTestDB(t))
	task := &BrushTask{Name: "keep", SiteName: "hdsky", DownloaderID: 1, IntervalMin: 10}
	require.NoError(t, repo.SaveTask(task))
	require.NotZero(t, task.ID)

	got, err := repo.GetTask(task.ID)
	require.NoError(t, err)
	assert.False(t, got.ExcludeHR)
	assert.False(t, got.RemoveFreeExpiredIncomplete)
	assert.False(t, got.RemoveWithData)
	assert.Zero(t, got.MaxDownloading)
	assert.Zero(t, got.RemoveLowSpeedWindowMin)
	assert.False(t, got.CreatedAt.IsZero())

	second := &BrushTask{Name: "second", SiteName: "hdsky", DownloaderID: 1, IntervalMin: 10}
	require.NoError(t, repo.SaveTask(second))
	assert.Greater(t, second.ID, task.ID)
}

func TestBrushRepository_RecordAddedIsIdempotent(t *testing.T) {
	repo := NewBrushRepository(newBrushTestDB(t))
	bt := &BrushTorrent{TaskID: 1, InfoHash: "abc", SiteName: "hdsky", TorrentID: "11", SizeBytes: 100, AddedAt: time.Now(), State: BrushTorrentActive}
	require.NoError(t, repo.RecordAdded(bt, "2026-10-06"))
	dup := &BrushTorrent{TaskID: 1, InfoHash: "abc", SiteName: "hdsky", TorrentID: "11", SizeBytes: 100, AddedAt: time.Now(), State: BrushTorrentActive}
	require.NoError(t, repo.RecordAdded(dup, "2026-10-06"))

	stats, err := repo.DailyStats(1, "2026-10-06", "2026-10-06")
	require.NoError(t, err)
	require.Len(t, stats, 1)
	assert.Equal(t, 1, stats[0].Added, "同一个种子只记一次")
	assert.EqualValues(t, 100, stats[0].AddedBytes)

	seen, err := repo.SeenSiteTorrentIDs("hdsky")
	require.NoError(t, err)
	assert.True(t, seen["11"])
}

// 第一次采样把累计值整个算进当天（推送前下载器里没有它）；之后只计正的差值；没有增长时活动时间不动。
func TestBrushRepository_RecordSampleAccumulatesDeltas(t *testing.T) {
	repo := NewBrushRepository(newBrushTestDB(t))
	t0 := time.Date(2026, 10, 6, 1, 0, 0, 0, time.UTC)
	bt := &BrushTorrent{TaskID: 1, InfoHash: "abc", SiteName: "hdsky", TorrentID: "11", AddedAt: t0, State: BrushTorrentActive}
	require.NoError(t, repo.RecordAdded(bt, "2026-10-06"))

	require.NoError(t, repo.RecordSample(bt, BrushTorrentSample{At: t0.Add(time.Minute), Uploaded: 50, Downloaded: 200}, 0.5, 0.25, 0, time.UTC))
	require.NoError(t, repo.RecordSample(bt, BrushTorrentSample{At: t0.Add(2 * time.Minute), Uploaded: 80, Downloaded: 400}, 1, 0.2, 60, time.UTC))
	activity := *bt.LastActivityAt
	// 下载器重启后累计值变小：按 0 计，不倒扣
	require.NoError(t, repo.RecordSample(bt, BrushTorrentSample{At: t0.Add(3 * time.Minute), Uploaded: 70, Downloaded: 400}, 1, 0.17, 120, time.UTC))
	assert.True(t, bt.LastActivityAt.Equal(activity), "没有增长时活动时间不前进")
	// 跨到次日的这一段（01:03 → 次日 01:00）按时长分摊：次日只占 1 小时
	require.NoError(t, repo.RecordSample(bt, BrushTorrentSample{At: t0.Add(24 * time.Hour), Uploaded: 170, Downloaded: 400}, 1, 0.42, 3600, time.UTC))

	stats, err := repo.DailyStats(1, "2026-10-06", "2026-10-07")
	require.NoError(t, err)
	require.Len(t, stats, 2)
	assert.EqualValues(t, 80+95, stats[0].Uploaded)
	assert.EqualValues(t, 400, stats[0].Downloaded)
	assert.EqualValues(t, 5, stats[1].Uploaded)
	assert.EqualValues(t, 0, stats[1].Downloaded)

	var row BrushTorrent
	require.NoError(t, repo.db.First(&row, bt.ID).Error)
	assert.EqualValues(t, 170, row.Uploaded)
	assert.EqualValues(t, 3600, row.SeedingTimeSec)
	assert.InDelta(t, 0.42, row.Ratio, 1e-9)

	samples, err := repo.SamplesSince(bt.ID, t0.Add(150*time.Second))
	require.NoError(t, err)
	require.Len(t, samples, 3, "窗口起点之前最近的一条也带上")
	assert.EqualValues(t, 80, samples[0].Uploaded)

	n, err := repo.PruneSamples(t0.Add(150 * time.Second))
	require.NoError(t, err)
	assert.EqualValues(t, 2, n)
}

func TestBrushRepository_MarkEndedCountsRemovedOnce(t *testing.T) {
	repo := NewBrushRepository(newBrushTestDB(t))
	now := time.Date(2026, 10, 6, 1, 0, 0, 0, time.UTC)
	removed := &BrushTorrent{TaskID: 1, InfoHash: "a", SiteName: "s", TorrentID: "1", AddedAt: now, State: BrushTorrentActive}
	gone := &BrushTorrent{TaskID: 1, InfoHash: "b", SiteName: "s", TorrentID: "2", AddedAt: now, State: BrushTorrentActive}
	require.NoError(t, repo.RecordAdded(removed, "2026-10-06"))
	require.NoError(t, repo.RecordAdded(gone, "2026-10-06"))

	require.NoError(t, repo.MarkEnded(removed, BrushTorrentRemoved, "分享率 2.00 ≥ 2", now, "2026-10-06"))
	require.NoError(t, repo.MarkEnded(removed, BrushTorrentRemoved, "再来一次", now, "2026-10-06"))
	require.NoError(t, repo.MarkEnded(gone, BrushTorrentGone, "下载器里已经没有了", now, "2026-10-06"))

	stats, err := repo.DailyStats(1, "2026-10-06", "2026-10-06")
	require.NoError(t, err)
	require.Len(t, stats, 1)
	assert.Equal(t, 1, stats[0].Removed, "只有刷流删掉的计删除，重复标记不重复计")

	active, err := repo.ActiveTorrents(1)
	require.NoError(t, err)
	assert.Empty(t, active)

	rows, total, err := repo.ListTorrents(1, BrushTorrentRemoved, 1, 20)
	require.NoError(t, err)
	assert.EqualValues(t, 1, total)
	assert.Equal(t, "分享率 2.00 ≥ 2", rows[0].RemoveReason)
}

func TestBrushRepository_DeleteTaskCascades(t *testing.T) {
	db := newBrushTestDB(t)
	repo := NewBrushRepository(db)
	task := &BrushTask{Name: "a", SiteName: "hdsky", DownloaderID: 1}
	require.NoError(t, repo.SaveTask(task))
	bt := &BrushTorrent{TaskID: task.ID, InfoHash: "a", SiteName: "hdsky", TorrentID: "1", AddedAt: time.Now(), State: BrushTorrentActive}
	require.NoError(t, repo.RecordAdded(bt, "2026-10-06"))
	require.NoError(t, repo.RecordSample(bt, BrushTorrentSample{At: time.Now(), Uploaded: 1}, 0, 0, 0, time.UTC))

	_, err := repo.StartRun(task.ID, BrushRunSchedule, time.Now())
	require.NoError(t, err)

	require.NoError(t, repo.DeleteTask(task.ID))
	for _, model := range []any{&BrushTask{}, &BrushTorrent{}, &BrushTorrentSample{}, &BrushDailyStat{}, &BrushRun{}} {
		var n int64
		require.NoError(t, db.Model(model).Count(&n).Error)
		assert.Zero(t, n)
	}
	assert.ErrorIs(t, repo.DeleteTask(task.ID), ErrBrushTaskNotFound)
}

func TestBrushRepository_TaskTotals(t *testing.T) {
	repo := NewBrushRepository(newBrushTestDB(t))
	now := time.Date(2026, 10, 6, 1, 0, 0, 0, time.UTC)
	for i, day := range []string{"2026-10-05", "2026-10-06"} {
		bt := &BrushTorrent{TaskID: 3, InfoHash: day, SiteName: "s", TorrentID: day, AddedAt: now, State: BrushTorrentActive}
		require.NoError(t, repo.RecordAdded(bt, day))
		require.NoError(t, repo.RecordSample(bt, BrushTorrentSample{At: now.Add(time.Duration(i) * time.Hour), Uploaded: 10, Downloaded: 5}, 1, 2, 0, time.UTC))
	}
	totals, err := repo.TaskTotals()
	require.NoError(t, err)
	assert.EqualValues(t, 20, totals[3].Uploaded)
	assert.EqualValues(t, 10, totals[3].Downloaded)
	assert.Equal(t, 2, totals[3].Added)
}

// 跨午夜的两次采样：差值按时长分摊到两天，合计不变。
func TestBrushRepository_RecordSampleSplitsAcrossMidnight(t *testing.T) {
	repo := NewBrushRepository(newBrushTestDB(t))
	added := time.Date(2026, 10, 6, 23, 50, 0, 0, time.UTC)
	bt := &BrushTorrent{TaskID: 1, InfoHash: "abc", SiteName: "s", TorrentID: "1", AddedAt: added, State: BrushTorrentActive}
	require.NoError(t, repo.RecordAdded(bt, "2026-10-06"))
	// 第一次采样在 23:55，从加入时刻算起：全部记在 10-06
	require.NoError(t, repo.RecordSample(bt, BrushTorrentSample{At: added.Add(5 * time.Minute), Uploaded: 100}, 1, 0, 0, time.UTC))
	// 23:55 → 00:05：600 在两天之间各一半
	require.NoError(t, repo.RecordSample(bt, BrushTorrentSample{At: added.Add(15 * time.Minute), Uploaded: 700}, 1, 0, 0, time.UTC))
	stats, err := repo.DailyStats(1, "2026-10-06", "2026-10-07")
	require.NoError(t, err)
	require.Len(t, stats, 2)
	assert.EqualValues(t, 100+300, stats[0].Uploaded)
	assert.EqualValues(t, 300, stats[1].Uploaded)
}

// 采样时间按本地时区（东八区）给出：窗口与清理按实际时刻算，不按文本比较（#934 §4.1）。
// 以前东八区的 30 分钟窗口会从 8 个半小时前取起，早先的高速上传把平均值抬高。
func TestBrushRepository_SamplesWindowWithLocalTimes(t *testing.T) {
	repo := NewBrushRepository(newBrushTestDB(t))
	cst := time.FixedZone("CST", 8*3600)
	t0 := time.Date(2026, 10, 6, 9, 0, 0, 0, cst)
	bt := &BrushTorrent{TaskID: 1, InfoHash: "abc", SiteName: "hdsky", TorrentID: "11", AddedAt: t0, State: BrushTorrentActive}
	require.NoError(t, repo.RecordAdded(bt, "2026-10-06"))
	// 10 小时里每 10 分钟采样一次，共 61 条
	for i := 0; i <= 60; i++ {
		at := t0.Add(time.Duration(i) * 10 * time.Minute)
		require.NoError(t, repo.RecordSample(bt, BrushTorrentSample{At: at, Uploaded: int64(i) << 20}, 1, 1, int64(i*600), cst))
	}
	now := t0.Add(10 * time.Hour)

	samples, err := repo.SamplesSince(bt.ID, now.Add(-30*time.Minute))
	require.NoError(t, err)
	require.Len(t, samples, 5, "窗口起点之前最近的一条，加窗口里的 4 条")
	assert.True(t, samples[0].At.Equal(now.Add(-40*time.Minute)), "窗口起点是 %s", samples[0].At)
	assert.True(t, samples[4].At.Equal(now))

	var raw string
	require.NoError(t, repo.db.Raw("SELECT at FROM brush_torrent_samples ORDER BY id DESC LIMIT 1").Scan(&raw).Error)
	assert.NotContains(t, raw, "+08:00", "新写的采样按 UTC 存")

	n, err := repo.PruneSamples(now.Add(-time.Hour))
	require.NoError(t, err)
	assert.EqualValues(t, 54, n, "一小时以前的 54 条")
}

// 升级前按 +08:00 写下的旧行与之后按 UTC 写的新行混在一起：窗口、排序与清理都按实际时刻（#934 §4.1）。
func TestBrushRepository_SamplesMixedOffsets(t *testing.T) {
	db := newBrushTestDB(t)
	repo := NewBrushRepository(db)
	cst := time.FixedZone("CST", 8*3600)
	t0 := time.Date(2026, 10, 6, 9, 0, 0, 0, cst)
	bt := &BrushTorrent{TaskID: 1, InfoHash: "abc", SiteName: "hdsky", TorrentID: "11", AddedAt: t0, State: BrushTorrentActive}
	require.NoError(t, repo.RecordAdded(bt, "2026-10-06"))
	// 旧版本把东八区时间原样写进表里
	for i := 0; i < 3; i++ {
		require.NoError(t, db.Create(&BrushTorrentSample{BrushTorrentID: bt.ID, At: t0.Add(time.Duration(i) * 10 * time.Minute), Uploaded: int64(i)}).Error)
	}
	for i := 3; i < 5; i++ {
		require.NoError(t, repo.RecordSample(bt, BrushTorrentSample{At: t0.Add(time.Duration(i) * 10 * time.Minute), Uploaded: int64(i)}, 1, 1, 0, cst))
	}
	uploads := func(rows []BrushTorrentSample) []int64 {
		out := make([]int64, 0, len(rows))
		for _, r := range rows {
			out = append(out, r.Uploaded)
		}
		return out
	}

	samples, err := repo.SamplesSince(bt.ID, t0.Add(15*time.Minute))
	require.NoError(t, err)
	assert.Equal(t, []int64{1, 2, 3, 4}, uploads(samples), "起点是 09:10 的旧行，之后新旧行按时刻排")
	// 窗口起点之前新旧行都有：取时刻上最近的 09:40 新行。按文本倒序取的话，东八区的旧行排在所有 UTC 新行前面，
	// 会把 09:20 的旧行当成起点，窗口一直拉长到旧行被清理
	samples, err = repo.SamplesSince(bt.ID, t0.Add(45*time.Minute))
	require.NoError(t, err)
	assert.Equal(t, []int64{4}, uploads(samples), "起点是时刻上最近的 09:40 新行，不是文本最大的旧行")

	n, err := repo.PruneSamples(t0.Add(25 * time.Minute))
	require.NoError(t, err)
	assert.EqualValues(t, 3, n)
	samples, err = repo.SamplesSince(bt.ID, t0)
	require.NoError(t, err)
	assert.Equal(t, []int64{3, 4}, uploads(samples))
}

func TestSplitByDay(t *testing.T) {
	loc := time.FixedZone("CST", 8*3600)
	from := time.Date(2026, 10, 6, 23, 0, 0, 0, loc)
	to := time.Date(2026, 10, 8, 1, 0, 0, 0, loc)
	parts := splitByDay(from, to, 2600, 26, loc)
	require.Len(t, parts, 3)
	assert.Equal(t, []string{"2026-10-06", "2026-10-07", "2026-10-08"}, []string{parts[0].day, parts[1].day, parts[2].day})
	assert.EqualValues(t, 100, parts[0].up)
	assert.EqualValues(t, 2400, parts[1].up)
	assert.EqualValues(t, 2600, parts[0].up+parts[1].up+parts[2].up, "零头归最后一天，合计不变")
	assert.EqualValues(t, 26, parts[0].down+parts[1].down+parts[2].down)
	same := splitByDay(to, to, 5, 1, loc)
	require.Len(t, same, 1)
	assert.Equal(t, "2026-10-08", same[0].day)
}

// 同一个站点种子只能归一个任务：另一个任务再记它返回 ErrBrushTorrentTaken，不写统计。
func TestBrushRepository_RecordAddedRejectsOtherTasksTorrent(t *testing.T) {
	repo := NewBrushRepository(newBrushTestDB(t))
	now := time.Now()
	require.NoError(t, repo.RecordAdded(&BrushTorrent{TaskID: 1, InfoHash: "h", SiteName: "hdsky", TorrentID: "9", AddedAt: now, State: BrushTorrentActive}, "2026-10-06"))
	err := repo.RecordAdded(&BrushTorrent{TaskID: 2, InfoHash: "h", SiteName: "hdsky", TorrentID: "9", AddedAt: now, State: BrushTorrentActive}, "2026-10-06")
	require.ErrorIs(t, err, ErrBrushTorrentTaken)
	stats, err := repo.DailyStats(2, "2026-10-06", "2026-10-06")
	require.NoError(t, err)
	assert.Empty(t, stats)
	seen, err := repo.SeenSiteTorrentIDs("hdsky")
	require.NoError(t, err)
	assert.True(t, seen["9"])
}

// 读写失败（这里用删掉表来模拟）时每个方法都把错误返回给调用方，不当成「没有」。
func TestBrushRepository_ReturnsDatabaseErrors(t *testing.T) {
	day := "2026-10-06"
	now := time.Date(2026, 10, 6, 12, 0, 0, 0, time.UTC)
	fresh := func(t *testing.T) (*gorm.DB, *BrushRepository, *BrushTask, *BrushTorrent) {
		t.Helper()
		db := newBrushTestDB(t)
		repo := NewBrushRepository(db)
		task := &BrushTask{Name: "a", SiteName: "hdsky", DownloaderID: 1, IntervalMin: 10}
		require.NoError(t, repo.SaveTask(task))
		bt := &BrushTorrent{TaskID: task.ID, InfoHash: "h", SiteName: "hdsky", TorrentID: "1", AddedAt: now, State: BrushTorrentActive}
		require.NoError(t, repo.RecordAdded(bt, day))
		require.NoError(t, repo.RecordSample(bt, BrushTorrentSample{At: now, Uploaded: 1}, 0, 0, 0, time.UTC))
		return db, repo, task, bt
	}
	sample := BrushTorrentSample{At: now.Add(time.Minute), Uploaded: 2}

	t.Run("tasks", func(t *testing.T) {
		db, repo, task, _ := fresh(t)
		tasks, err := repo.ListTasks()
		require.NoError(t, err)
		require.Len(t, tasks, 1)
		require.NoError(t, db.Migrator().DropTable(&BrushTask{}))
		_, err = repo.ListTasks()
		assert.Error(t, err)
		_, err = repo.GetTask(task.ID)
		require.Error(t, err)
		assert.NotErrorIs(t, err, ErrBrushTaskNotFound)
		assert.Error(t, repo.SaveTask(&BrushTask{Name: "b"}))
		assert.Error(t, repo.SaveTask(task))
		assert.Error(t, repo.MarkRun(task.ID, now, "", ""))
		assert.Error(t, repo.DeleteTask(task.ID))
	})
	t.Run("torrents", func(t *testing.T) {
		db, repo, task, bt := fresh(t)
		require.NoError(t, db.Migrator().DropTable(&BrushTorrent{}))
		_, err := repo.ActiveTorrents(task.ID)
		assert.Error(t, err)
		_, err = repo.CountActive(task.ID)
		assert.Error(t, err)
		_, _, err = repo.ListTorrents(task.ID, BrushTorrentActive, 1, 10)
		assert.Error(t, err)
		_, err = repo.SeenSiteTorrentIDs("hdsky")
		assert.Error(t, err)
		assert.Error(t, repo.RecordAdded(&BrushTorrent{TaskID: task.ID, InfoHash: "h2", SiteName: "hdsky", TorrentID: "2", AddedAt: now}, day))
		assert.Error(t, repo.RecordSample(bt, sample, 0, 0, 0, time.UTC))
		assert.Error(t, repo.MarkEnded(bt, BrushTorrentRemoved, "x", now, day))
		assert.Error(t, repo.DeleteTask(task.ID))
	})
	t.Run("samples", func(t *testing.T) {
		db, repo, task, bt := fresh(t)
		require.NoError(t, db.Migrator().DropTable(&BrushTorrentSample{}))
		assert.Error(t, repo.RecordSample(bt, sample, 0, 0, 0, time.UTC))
		_, err := repo.SamplesSince(bt.ID, now)
		assert.Error(t, err)
		_, err = repo.PruneSamples(now)
		assert.Error(t, err)
		assert.Error(t, repo.DeleteTask(task.ID))
	})
	t.Run("daily stats", func(t *testing.T) {
		db, repo, task, bt := fresh(t)
		require.NoError(t, db.Migrator().DropTable(&BrushDailyStat{}))
		assert.Error(t, repo.RecordAdded(&BrushTorrent{TaskID: task.ID, InfoHash: "h2", SiteName: "hdsky", TorrentID: "2", AddedAt: now}, day))
		assert.Error(t, repo.RecordSample(bt, sample, 0, 0, 0, time.UTC))
		assert.Error(t, repo.MarkEnded(bt, BrushTorrentRemoved, "x", now, day))
		_, err := repo.DailyStats(0, day, day)
		assert.Error(t, err)
		_, err = repo.TaskTotals()
		assert.Error(t, err)
		assert.Error(t, repo.DeleteTask(task.ID))
	})
}

// 运行记录：先记进行中，跑完补结果与步骤；列出时新的在前、可以分页；启动时把没跑完的记成中途退出
func TestBrushRepository_RunsLifecycle(t *testing.T) {
	repo := NewBrushRepository(newBrushTestDB(t))
	task := &BrushTask{Name: "a", SiteName: "hdsky", DownloaderID: 1}
	require.NoError(t, repo.SaveTask(task))
	base := time.Date(2026, 10, 27, 1, 0, 0, 0, time.UTC)

	var ids []uint
	for i := range 3 {
		run, err := repo.StartRun(task.ID, BrushRunSchedule, base.Add(time.Duration(i)*time.Minute))
		require.NoError(t, err)
		assert.Equal(t, BrushRunRunning, run.Status)
		ids = append(ids, run.ID)
	}
	done := base.Add(90 * time.Second)
	require.NoError(t, repo.FinishRun(&BrushRun{
		ID: ids[1], FinishedAt: &done, Status: BrushRunPartial, Summary: "列表 50 个、符合条件 3 个、加入 2 个", Error: "下载 x 的种子文件失败",
		Listed: 50, Eligible: 3, Added: 2, Removed: 1, Gone: 1,
		Steps: `[{"kind":"add","text":"加入 A（FREE，1.00 GB）"},{"kind":"error","text":"下载 x 的种子文件失败"}]`, StepsTruncated: true,
	}))

	rows, total, err := repo.ListRuns(task.ID, 2, 0)
	require.NoError(t, err)
	assert.EqualValues(t, 3, total)
	require.Len(t, rows, 2)
	assert.Equal(t, []uint{ids[2], ids[1]}, []uint{rows[0].ID, rows[1].ID}, "新的在前")
	got := rows[1]
	assert.Equal(t, BrushRunPartial, got.Status)
	assert.Equal(t, 50, got.Listed)
	assert.Equal(t, 2, got.Added)
	assert.True(t, got.StepsTruncated)
	require.NotNil(t, got.FinishedAt)
	assert.True(t, got.FinishedAt.Equal(done))
	assert.Equal(t, []BrushRunStep{{Kind: "add", Text: "加入 A（FREE，1.00 GB）"}, {Kind: "error", Text: "下载 x 的种子文件失败"}}, got.StepList())
	assert.Equal(t, []BrushRunStep{}, rows[0].StepList(), "还没跑完的没有步骤")

	rows, _, err = repo.ListRuns(task.ID, 2, 2)
	require.NoError(t, err)
	require.Len(t, rows, 1)
	assert.Equal(t, ids[0], rows[0].ID)

	// ids[2] 在 before 之后开始：算这个进程的，不动
	n, err := repo.MarkInterruptedRuns(base.Add(2*time.Minute), base.Add(time.Hour))
	require.NoError(t, err)
	assert.EqualValues(t, 1, n, "只改 before 以前开始、还在进行中的")
	rows, _, err = repo.ListRuns(task.ID, 10, 0)
	require.NoError(t, err)
	assert.Equal(t, BrushRunRunning, rows[0].Status)
	assert.Equal(t, BrushRunInterrupted, rows[2].Status)
	n, err = repo.MarkInterruptedRuns(base.Add(time.Hour), base.Add(time.Hour))
	require.NoError(t, err)
	assert.EqualValues(t, 1, n)
	rows, _, err = repo.ListRuns(task.ID, 10, 0)
	require.NoError(t, err)
	assert.Equal(t, BrushRunInterrupted, rows[0].Status)
	assert.NotEmpty(t, rows[0].Error)
	assert.Equal(t, BrushRunPartial, rows[1].Status, "跑完的不动")
}

// 清理：超过保留时长的删掉；每个任务只留最新的 N 条，别的任务不受影响
func TestBrushRepository_PruneRuns(t *testing.T) {
	repo := NewBrushRepository(newBrushTestDB(t))
	a := &BrushTask{Name: "a", SiteName: "hdsky", DownloaderID: 1}
	b := &BrushTask{Name: "b", SiteName: "pttime", DownloaderID: 1}
	require.NoError(t, repo.SaveTask(a))
	require.NoError(t, repo.SaveTask(b))
	now := time.Date(2026, 10, 27, 1, 0, 0, 0, time.UTC)

	_, err := repo.StartRun(b.ID, BrushRunSchedule, now.Add(-20*24*time.Hour))
	require.NoError(t, err)
	var aIDs []uint
	for i := range 5 {
		run, startErr := repo.StartRun(a.ID, BrushRunSchedule, now.Add(time.Duration(i-5)*time.Hour))
		require.NoError(t, startErr)
		aIDs = append(aIDs, run.ID)
	}
	for i := range 2 {
		_, err = repo.StartRun(b.ID, BrushRunManual, now.Add(time.Duration(i-2)*time.Hour))
		require.NoError(t, err)
	}

	n, err := repo.PruneRuns(now.Add(-14*24*time.Hour), 3)
	require.NoError(t, err)
	assert.EqualValues(t, 3, n, "b 的一条过期，a 多出的两条")

	rows, total, err := repo.ListRuns(a.ID, 10, 0)
	require.NoError(t, err)
	assert.EqualValues(t, 3, total)
	assert.Equal(t, []uint{aIDs[4], aIDs[3], aIDs[2]}, []uint{rows[0].ID, rows[1].ID, rows[2].ID})
	_, total, err = repo.ListRuns(b.ID, 10, 0)
	require.NoError(t, err)
	assert.EqualValues(t, 2, total)
}

// 运行时段（#932）：存成 JSON 文本、读回原样；没有时段时库里是空串、接口里是 []；整行更新时照样写。
func TestBrushTask_RunWindowsRoundTrip(t *testing.T) {
	db := newBrushTestDB(t)
	repo := NewBrushRepository(db)
	task := &BrushTask{Name: "w", SiteName: "hdsky", DownloaderID: 1, IntervalMin: 10}
	require.NoError(t, repo.SaveTask(task))
	var raw string
	require.NoError(t, db.Raw("SELECT run_windows FROM brush_tasks WHERE id = ?", task.ID).Scan(&raw).Error)
	assert.Empty(t, raw, "没有时段时存空串")
	got, err := repo.GetTask(task.ID)
	require.NoError(t, err)
	assert.Empty(t, got.RunWindows)
	b, err := json.Marshal(got)
	require.NoError(t, err)
	assert.Contains(t, string(b), `"run_windows":[]`, "接口里没有时段是 []，不是 null")

	task.RunWindows = BrushRunWindows{{Days: []int{1, 2, 3, 4, 5}, Start: "17:30", End: "02:00"}, {Start: "09:00", End: "09:00"}}
	task.RunWindowMode = BrushWindowOutside
	require.NoError(t, repo.SaveTask(task))
	got, err = repo.GetTask(task.ID)
	require.NoError(t, err)
	assert.Equal(t, task.RunWindows, got.RunWindows)
	assert.Equal(t, BrushWindowOutside, got.RunWindowMode)
	require.NoError(t, db.Raw("SELECT run_windows FROM brush_tasks WHERE id = ?", task.ID).Scan(&raw).Error)
	assert.JSONEq(t, `[{"days":[1,2,3,4,5],"start":"17:30","end":"02:00"},{"days":null,"start":"09:00","end":"09:00"}]`, raw)

	task.RunWindows = nil
	require.NoError(t, repo.SaveTask(task))
	require.NoError(t, db.Raw("SELECT run_windows FROM brush_tasks WHERE id = ?", task.ID).Scan(&raw).Error)
	assert.Empty(t, raw, "清空时段写回空串")
}

// 库里的 run_windows 读不出来（手改过库等）：整张任务表照样读得出来，这一行换成一段写不对的时段（加种闸门见到它就不加种）
func TestBrushTask_RunWindowsCorruptedRow(t *testing.T) {
	db := newBrushTestDB(t)
	repo := NewBrushRepository(db)
	ok := &BrushTask{Name: "ok", SiteName: "hdsky", DownloaderID: 1, IntervalMin: 10}
	bad := &BrushTask{Name: "bad", SiteName: "hdsky", DownloaderID: 1, IntervalMin: 10}
	require.NoError(t, repo.SaveTask(ok))
	require.NoError(t, repo.SaveTask(bad))
	require.NoError(t, db.Exec("UPDATE brush_tasks SET run_windows = ? WHERE id = ?", `{"days":[1]}`, bad.ID).Error)
	tasks, err := repo.ListTasks()
	require.NoError(t, err, "一行坏了不让整张表读不出来")
	require.Len(t, tasks, 2)
	assert.Empty(t, tasks[0].RunWindows)
	assert.Equal(t, BrushRunWindows{{Start: BrokenWindowClock, End: BrokenWindowClock}}, tasks[1].RunWindows)
	got, err := repo.GetTask(bad.ID)
	require.NoError(t, err, "读得出来才改得回去")
	assert.Len(t, got.RunWindows, 1)
}

// #934：低收益规则组随任务存成 JSON 文本，读回原样；没有时存空串、接口里是 []
func TestBrushTask_LowYieldRulesRoundTrip(t *testing.T) {
	db := newBrushTestDB(t)
	repo := NewBrushRepository(db)
	task := &BrushTask{Name: "l", SiteName: "hdsky", DownloaderID: 1, IntervalMin: 10}
	require.NoError(t, repo.SaveTask(task))
	var raw string
	require.NoError(t, db.Raw("SELECT low_yield_rules FROM brush_tasks WHERE id = ?", task.ID).Scan(&raw).Error)
	assert.Empty(t, raw, "没有规则组时存空串")
	got, err := repo.GetTask(task.ID)
	require.NoError(t, err)
	b, err := json.Marshal(got)
	require.NoError(t, err)
	assert.Contains(t, string(b), `"low_yield_rules":[]`)

	task.LowYieldRules = BrushLowYieldRules{
		{Name: "大包慢种", WindowMin: 20, MaxUploadKBs: 1024, MinSizeGB: 40},
		{Name: "人多", WindowMin: 30, MaxUploadKBs: 50, MinSeeds: 10, Progress: BrushProgressDownloading},
	}
	require.NoError(t, repo.SaveTask(task))
	got, err = repo.GetTask(task.ID)
	require.NoError(t, err)
	assert.Equal(t, task.LowYieldRules, got.LowYieldRules)

	task.LowYieldRules = nil
	require.NoError(t, repo.SaveTask(task))
	require.NoError(t, db.Raw("SELECT low_yield_rules FROM brush_tasks WHERE id = ?", task.ID).Scan(&raw).Error)
	assert.Empty(t, raw, "清空写回空串")
}

func TestNormalizeLowYieldRules(t *testing.T) {
	ok := BrushLowYieldRule{Name: " 慢种 ", WindowMin: 30, MaxUploadKBs: 50, Progress: " Completed "}
	got, err := NormalizeLowYieldRules([]BrushLowYieldRule{ok})
	require.NoError(t, err)
	assert.Equal(t, "慢种", got[0].Name)
	assert.Equal(t, BrushProgressCompleted, got[0].Progress)

	for name, tc := range map[string]struct {
		rule BrushLowYieldRule
		want string
	}{
		"没有平均上传": {BrushLowYieldRule{WindowMin: 30, MinSizeGB: 40}, "要填平均上传"},
		"时间窗太短":  {BrushLowYieldRule{WindowMin: 4, MaxUploadKBs: 1}, "5–1440"},
		"时间窗太长":  {BrushLowYieldRule{WindowMin: 1441, MaxUploadKBs: 1}, "5–1440"},
		"负数人数":   {BrushLowYieldRule{WindowMin: 30, MaxUploadKBs: 1, MinSeeds: -1}, "负数"},
		"体积反了":   {BrushLowYieldRule{WindowMin: 30, MaxUploadKBs: 1, MinSizeGB: 50, MaxSizeGB: 40}, "最小体积"},
		"不认识的进度": {BrushLowYieldRule{WindowMin: 30, MaxUploadKBs: 1, Progress: "paused"}, "不认识的进度"},
		"名称太长":   {BrushLowYieldRule{Name: strings.Repeat("长", 21), WindowMin: 30, MaxUploadKBs: 1}, "名称不能超过"},
	} {
		t.Run(name, func(t *testing.T) {
			_, verr := NormalizeLowYieldRules([]BrushLowYieldRule{ok, tc.rule})
			require.Error(t, verr)
			assert.Contains(t, verr.Error(), "第 2 组")
			assert.Contains(t, verr.Error(), tc.want)
		})
	}
	six := make([]BrushLowYieldRule, MaxBrushLowYieldRules+1)
	for i := range six {
		six[i] = ok
	}
	_, err = NormalizeLowYieldRules(six)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "最多 5 组")
}

// 采样的做种人数：读到 0 存 0（不被默认值顶掉），没读时为空；按 julianday 查采样走表达式索引
func TestBrushRepository_SampleSeedsAndIndex(t *testing.T) {
	db := newBrushTestDB(t)
	repo := NewBrushRepository(db)
	bt := &BrushTorrent{TaskID: 1, InfoHash: "h1", SiteName: "hdsky", TorrentID: "1", DownloaderID: 1, State: BrushTorrentActive, AddedAt: time.Now()}
	require.NoError(t, db.Create(bt).Error)
	zero, nine := 0, 9
	now := time.Now()
	require.NoError(t, repo.RecordSample(bt, BrushTorrentSample{At: now.Add(-20 * time.Minute), Seeds: &zero}, 0, 0, 0, time.UTC))
	require.NoError(t, repo.RecordSample(bt, BrushTorrentSample{At: now.Add(-10 * time.Minute)}, 0, 0, 0, time.UTC))
	require.NoError(t, repo.RecordSample(bt, BrushTorrentSample{At: now, Seeds: &nine}, 0, 0, 0, time.UTC))
	rows, err := repo.SamplesSince(bt.ID, now.Add(-30*time.Minute))
	require.NoError(t, err)
	require.Len(t, rows, 3)
	require.NotNil(t, rows[0].Seeds)
	assert.Equal(t, 0, *rows[0].Seeds)
	assert.Nil(t, rows[1].Seeds)
	assert.Equal(t, 9, *rows[2].Seeds)

	var plan []struct{ Detail string }
	require.NoError(t, db.Raw("EXPLAIN QUERY PLAN SELECT * FROM brush_torrent_samples WHERE brush_torrent_id = ? AND julianday(at) >= julianday(?) ORDER BY julianday(at) ASC", bt.ID, now.UTC()).Scan(&plan).Error)
	var details []string
	for _, p := range plan {
		details = append(details, p.Detail)
	}
	assert.Contains(t, strings.Join(details, "\n"), "idx_brush_sample_torrent_jd")
}

// 升级：AutoMigrate 给已有的采样表加上 seeds 列（旧行为空）和 julianday 表达式索引，任务表加上 low_yield_rules 列
func TestBrushSamples_UpgradeAddsSeedsAndIndex(t *testing.T) {
	db := newMemDB(t)
	type oldSample struct {
		ID             uint      `gorm:"primaryKey"`
		BrushTorrentID uint      `gorm:"not null;index:idx_brush_sample_torrent_at,priority:1"`
		At             time.Time `gorm:"not null;index:idx_brush_sample_torrent_at,priority:2;index"`
		Uploaded       int64     `gorm:"not null"`
		Downloaded     int64     `gorm:"not null"`
	}
	require.NoError(t, db.Table("brush_torrent_samples").AutoMigrate(&oldSample{}))
	require.NoError(t, db.Table("brush_torrent_samples").Create(&oldSample{BrushTorrentID: 1, At: time.Now().UTC(), Uploaded: 5}).Error)
	require.False(t, db.Migrator().HasIndex(&BrushTorrentSample{}, "idx_brush_sample_torrent_jd"))

	require.NoError(t, db.AutoMigrate(&BrushTorrentSample{}, &BrushTask{}))
	assert.True(t, db.Migrator().HasColumn(&BrushTorrentSample{}, "seeds"))
	assert.True(t, db.Migrator().HasIndex(&BrushTorrentSample{}, "idx_brush_sample_torrent_jd"))
	assert.True(t, db.Migrator().HasColumn(&BrushTask{}, "low_yield_rules"))
	var rows []BrushTorrentSample
	require.NoError(t, db.Find(&rows).Error)
	require.Len(t, rows, 1)
	assert.Nil(t, rows[0].Seeds, "升级前的采样没有做种人数")
	assert.Equal(t, int64(5), rows[0].Uploaded)
}

// 库里的 low_yield_rules 读不出来：整张表照样读得出来，这一行当作没有规则组（只少删、不多删）
func TestBrushTask_LowYieldRulesCorruptedRow(t *testing.T) {
	db := newBrushTestDB(t)
	repo := NewBrushRepository(db)
	task := &BrushTask{Name: "x", SiteName: "hdsky", DownloaderID: 1, IntervalMin: 10}
	require.NoError(t, repo.SaveTask(task))
	require.NoError(t, db.Exec("UPDATE brush_tasks SET low_yield_rules = ? WHERE id = ?", `{"name":1}`, task.ID).Error)
	tasks, err := repo.ListTasks()
	require.NoError(t, err)
	require.Len(t, tasks, 1)
	assert.Empty(t, tasks[0].LowYieldRules)
}

// #932 P1：停刷日期随任务存成 JSON 文本，读回原样；没有时存空串、接口里是 []；读不出来时换成写不对的一段
func TestBrushTask_PauseDatesRoundTrip(t *testing.T) {
	db := newBrushTestDB(t)
	repo := NewBrushRepository(db)
	task := &BrushTask{Name: "p", SiteName: "hdsky", DownloaderID: 1, IntervalMin: 10}
	require.NoError(t, repo.SaveTask(task))
	var raw string
	require.NoError(t, db.Raw("SELECT pause_dates FROM brush_tasks WHERE id = ?", task.ID).Scan(&raw).Error)
	assert.Empty(t, raw, "没有停刷日期时存空串")
	got, err := repo.GetTask(task.ID)
	require.NoError(t, err)
	b, err := json.Marshal(got)
	require.NoError(t, err)
	assert.Contains(t, string(b), `"pause_dates":[]`)
	assert.Contains(t, string(b), `"off_hours_incomplete":""`)

	task.PauseDates = BrushPauseDates{{From: "2026-12-24", To: "2026-12-26"}}
	task.OffHoursIncomplete = BrushOffHoursRemove
	require.NoError(t, repo.SaveTask(task))
	got, err = repo.GetTask(task.ID)
	require.NoError(t, err)
	assert.Equal(t, task.PauseDates, got.PauseDates)
	assert.Equal(t, BrushOffHoursRemove, got.OffHoursIncomplete)

	require.NoError(t, db.Exec("UPDATE brush_tasks SET pause_dates = ? WHERE id = ?", `{"from":1}`, task.ID).Error)
	tasks, err := repo.ListTasks()
	require.NoError(t, err, "一行坏了不让整张表读不出来")
	require.Len(t, tasks, 1)
	assert.Equal(t, BrushPauseDates{{From: BrokenPauseDate, To: BrokenPauseDate}}, tasks[0].PauseDates)
}

// 刷流暂停与恢复的记录（#932 P3）：暂停时刻按第一次的算，已经结束的不记；恢复清掉暂停时刻、记下恢复时刻；
// 删除任务前按任务、交还前按下载器与 hash 找暂停着的。
func TestBrushRepository_PauseMarks(t *testing.T) {
	db := newBrushTestDB(t)
	repo := NewBrushRepository(db)
	task := &BrushTask{Name: "t", SiteName: "s", DownloaderID: 3, IntervalMin: 10}
	require.NoError(t, repo.SaveTask(task))
	now := time.Date(2026, 12, 7, 18, 0, 0, 0, time.UTC)
	a := &BrushTorrent{TaskID: task.ID, InfoHash: "AbC", SiteName: "s", TorrentID: "1", AddedAt: now, State: BrushTorrentActive}
	ended := &BrushTorrent{TaskID: task.ID, InfoHash: "def", SiteName: "s", TorrentID: "2", AddedAt: now, State: BrushTorrentActive}
	require.NoError(t, repo.RecordAdded(a, "2026-12-07"))
	require.NoError(t, repo.RecordAdded(ended, "2026-12-07"))
	require.NoError(t, repo.MarkEnded(ended, BrushTorrentGone, "交还", now, ""))

	for _, c := range []struct {
		bt   *BrushTorrent
		at   time.Time
		want bool
	}{{a, now, true}, {a, now.Add(time.Hour), true}, {ended, now, false}} {
		ok, err := repo.MarkPaused(c.bt, c.at)
		require.NoError(t, err)
		assert.Equal(t, c.want, ok, "仍在做的返回 true（记过的也是），已经结束的不记、返回 false")
	}
	var endedRow BrushTorrent
	require.NoError(t, db.First(&endedRow, ended.ID).Error)
	assert.Nil(t, endedRow.PausedAt)
	paused, err := repo.PausedTorrents(task.ID)
	require.NoError(t, err)
	require.Len(t, paused, 1)
	require.NotNil(t, paused[0].PausedAt)
	assert.True(t, paused[0].PausedAt.Equal(now), "按第一次暂停的时刻")

	ok, err := repo.PausedByHash(3, "abc")
	require.NoError(t, err)
	assert.True(t, ok, "hash 不分大小写；下载器编号为 0 的记录按任务的下载器")
	ok, err = repo.PausedByHash(4, "abc")
	require.NoError(t, err)
	assert.False(t, ok)

	later := now.Add(10 * time.Hour)
	require.NoError(t, repo.MarkResumed(a, later))
	assert.Nil(t, a.PausedAt)
	var row BrushTorrent
	require.NoError(t, db.First(&row, a.ID).Error)
	assert.Nil(t, row.PausedAt)
	require.NotNil(t, row.ResumedAt)
	assert.True(t, row.ResumedAt.Equal(later))
	paused, err = repo.PausedTorrents(task.ID)
	require.NoError(t, err)
	assert.Empty(t, paused)
}
