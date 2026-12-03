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

// 停刷日期（#932 P1）：这几天整天不加种，优先于运行时段；过了以后若还在不加种的时段，到时段放开为止。
func TestBrushGate_PauseDates(t *testing.T) {
	cst := time.FixedZone("CST", 8*3600)
	at := func(s string) time.Time {
		v, err := time.ParseInLocation("2006-01-02 15:04", s, cst)
		require.NoError(t, err)
		return v
	}
	pause := models.BrushPauseDates{{From: "2026-12-07", To: "2026-12-08"}} // 星期一、星期二
	evening := models.BrushRunWindows{{Days: []int{1, 2, 3, 4, 5}, Start: "17:30", End: "02:00"}}
	short := models.BrushRunWindows{{Start: "17:30", End: "20:00"}}
	cases := []struct {
		name     string
		task     models.BrushTask
		now      string
		canAdd   bool
		offHours bool
		reason   string
		next     string
	}{
		{"停刷日期里：整天不加种", models.BrushTask{PauseDates: pause}, "2026-12-07 18:00", false, true, "暂停加种（停刷日期），12-09 00:00 起恢复", "2026-12-09 00:00"},
		{"停刷日期优先于时段：时段里也不加种", models.BrushTask{PauseDates: pause, RunWindows: evening}, "2026-12-08 18:00", false, true, "暂停加种（停刷日期），明天 00:00 起恢复", "2026-12-09 00:00"},
		{"停刷日期过后时段还关着：到时段放开", models.BrushTask{PauseDates: pause, RunWindows: short}, "2026-12-08 12:00", false, true, "暂停加种（停刷日期），明天 17:30 起恢复", "2026-12-09 17:30"},
		{"停刷日期之前：能加种，下一次变化是停刷开始", models.BrushTask{PauseDates: pause}, "2026-12-06 12:00", true, false, "", "2026-12-07 00:00"},
		{"能加种、时段先关：下一次变化是时段结束", models.BrushTask{PauseDates: pause, RunWindows: short}, "2026-12-06 18:00", true, false, "", "2026-12-06 20:00"},
		{"停刷日期之后：照时段", models.BrushTask{PauseDates: pause, RunWindows: short}, "2026-12-09 12:00", false, true, "暂停加种，17:30 起恢复", "2026-12-09 17:30"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			g := BrushGateAt(c.task, at(c.now), cst)
			assert.Equal(t, c.canAdd, g.CanAdd)
			assert.Equal(t, c.offHours, g.OffHours)
			assert.Equal(t, c.reason, g.Reason)
			assert.True(t, g.Next.Equal(at(c.next)), "next %s", g.Next)
		})
	}

	// 设置读不出来：不加种，但不是用户设定的不加种的时段（没下完的种子不按它删）
	g := BrushGateAt(models.BrushTask{PauseDates: models.BrushPauseDates{{From: models.BrokenPauseDate, To: models.BrokenPauseDate}}}, at("2026-12-07 18:00"), cst)
	assert.False(t, g.CanAdd)
	assert.False(t, g.OffHours)
	assert.Contains(t, g.Reason, "停刷日期读不出来")
	g = BrushGateAt(models.BrushTask{RunWindows: models.BrushRunWindows{{Start: models.BrokenWindowClock, End: models.BrokenWindowClock}}}, at("2026-12-07 18:00"), cst)
	assert.False(t, g.OffHours, "运行时段读不出来也不算")
	// 时段关着：是不加种的时段
	assert.True(t, BrushGateAt(models.BrushTask{RunWindows: short}, at("2026-12-09 12:00"), cst).OffHours)
	assert.True(t, BrushGateAt(models.BrushTask{}, at("2026-12-09 12:00"), cst).CanAdd)
}

// 过了停刷日期的边界马上跑一轮，不等间隔
func TestBrushDue_PauseDateEdge(t *testing.T) {
	last := time.Date(2026, 12, 6, 23, 58, 0, 0, time.UTC)
	task := models.BrushTask{IntervalMin: 60, LastRunAt: &last, PauseDates: models.BrushPauseDates{{From: "2026-12-07", To: "2026-12-07"}}}
	assert.True(t, brushDue(task, time.Date(2026, 12, 7, 0, 0, 0, 0, time.UTC), time.UTC), "00:00 进了停刷日期，马上跑")
	assert.False(t, brushDue(task, time.Date(2026, 12, 6, 23, 59, 0, 0, time.UTC), time.UTC))
}

// 不加种的时段里没下完的种子（#932 P1）：选了删除时删，H&R 没做满的、已下完的、正在校验的、出错的不删；
// 任务关着、选了继续下载、设置读不出来、能加种的时候都不删。
func TestBrushMonitor_OffHoursRemovesIncomplete(t *testing.T) {
	type setup struct {
		name    string
		mod     func(*models.BrushTask)
		removed []string
	}
	closed := models.BrushRunWindows{{Start: "17:30", End: "02:00"}} // 测试时钟是 04:00 UTC：时段外
	cases := []setup{
		{"选了删除：只删没下完、没有 H&R 的", func(bt *models.BrushTask) { bt.RunWindows = closed; bt.OffHoursIncomplete = models.BrushOffHoursRemove }, []string{"id-dl"}},
		{"停刷日期也算", func(bt *models.BrushTask) {
			bt.PauseDates = models.BrushPauseDates{{From: "2026-10-06", To: "2026-10-06"}}
			bt.OffHoursIncomplete = models.BrushOffHoursRemove
		}, []string{"id-dl"}},
		{"选了继续下载：不删", func(bt *models.BrushTask) { bt.RunWindows = closed }, nil},
		{"任务关着：不删", func(bt *models.BrushTask) {
			bt.RunWindows = closed
			bt.OffHoursIncomplete = models.BrushOffHoursRemove
			bt.Enabled = false
		}, nil},
		{"时段读不出来：不删", func(bt *models.BrushTask) {
			bt.RunWindows = models.BrushRunWindows{{Start: models.BrokenWindowClock, End: models.BrokenWindowClock}}
			bt.OffHoursIncomplete = models.BrushOffHoursRemove
		}, nil},
		{"能加种的时候：不删", func(bt *models.BrushTask) {
			bt.RunWindows = models.BrushRunWindows{{Start: "03:00", End: "05:00"}}
			bt.OffHoursIncomplete = models.BrushOffHoursRemove
		}, nil},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			r := newBrushRig(t)
			task := r.task(t, func(bt *models.BrushTask) { bt.RemoveFreeExpiredIncomplete = false; c.mod(bt) })
			repo := models.NewBrushRepository(r.db.DB)
			tag := models.BrushTaskTag(task.ID)
			add := func(hash string, hr bool) {
				t.Helper()
				bt := &models.BrushTorrent{
					TaskID: task.ID, InfoHash: hash, SiteName: "hdsky", TorrentID: hash, Title: hash,
					AddedAt: r.clock.Now().Add(-time.Hour), State: models.BrushTorrentActive, DownloaderID: 1, HasHR: hr, HRSeedTimeH: 72,
				}
				require.NoError(t, repo.RecordAdded(bt, "2026-10-06"))
			}
			add("dl", false)
			add("hr", true)
			add("done", false)
			add("check", false)
			add("err", false)
			r.dl.torrents = []downloader.Torrent{
				{ID: "id-dl", InfoHash: "dl", Tags: tag, State: downloader.TorrentDownloading, Progress: 0.4},
				{ID: "id-hr", InfoHash: "hr", Tags: tag, State: downloader.TorrentDownloading, Progress: 0.4},
				{ID: "id-done", InfoHash: "done", Tags: tag, State: downloader.TorrentSeeding, Progress: 1, SeedingTime: 60},
				// qBittorrent 校验时报的是校验进度：已下完的种子重新校验、重启后校验续传数据时可能是 0.3
				{ID: "id-check", InfoHash: "check", Tags: tag, State: downloader.TorrentChecking, Progress: 0.3},
				{ID: "id-err", InfoHash: "err", Tags: tag, State: downloader.TorrentError, Progress: 0.5},
			}
			res, err := r.mon.RunTask(context.Background(), task.ID)
			require.NoError(t, err)
			assert.ElementsMatch(t, c.removed, r.dl.removedSingle, res.Summary())
			assert.False(t, res.ListRead, "不加种的时段（或任务关着）不读列表")
			assert.Contains(t, res.Summary(), "这一轮没读列表")
			assert.NotRegexp(t, `列表 \d+ 个`, res.Summary())
			if len(c.removed) > 0 {
				ended, _, listErr := repo.ListTorrents(task.ID, models.BrushTorrentRemoved, 1, 10)
				require.NoError(t, listErr)
				require.Len(t, ended, 1)
				assert.Equal(t, "不加种的时段，删除没下完的种子", ended[0].RemoveReason)
			}
			got, err := repo.GetTask(task.ID)
			require.NoError(t, err)
			assert.Equal(t, task.Enabled, got.Enabled, "调度器从不改任务开关")
		})
	}
}

// 恢复时刻要同时看停刷日期和运行时段：时段放开的那一刻落在后面一段停刷日期里时，接着往后找（只影响说明与下一次变化）。
func TestBrushGate_ResumeSkipsLaterPauseDates(t *testing.T) {
	cst := time.FixedZone("CST", 8*3600)
	at := func(s string) time.Time {
		v, err := time.ParseInLocation("2006-01-02 15:04", s, cst)
		require.NoError(t, err)
		return v
	}
	weekday := models.BrushRunWindows{{Days: []int{1, 2, 3, 4, 5}, Start: "17:30", End: "02:00"}}
	cases := []struct {
		name   string
		task   models.BrushTask
		now    string
		reason string
		next   string
	}{
		{
			"时段关着、下次放开是停刷日：到停刷结束（12-09 00:00 还在周二晚上的时段里）",
			models.BrushTask{RunWindows: weekday, PauseDates: models.BrushPauseDates{{From: "2026-12-07", To: "2026-12-08"}}},
			"2026-12-06 12:00", "暂停加种，12-09 00:00 起恢复", "2026-12-09 00:00",
		},
		{
			"时段内不加种：停刷结束时还在时段里，到时段结束",
			models.BrushTask{RunWindows: models.BrushRunWindows{{Start: "22:00", End: "08:00"}}, RunWindowMode: models.BrushWindowOutside, PauseDates: models.BrushPauseDates{{From: "2026-12-07", To: "2026-12-08"}}},
			"2026-12-06 23:00", "暂停加种，12-09 08:00 起恢复", "2026-12-09 08:00",
		},
		{
			"停刷里，时段下次放开又落进后面一段停刷：再往后一周",
			models.BrushTask{RunWindows: models.BrushRunWindows{{Days: []int{3}, Start: "10:00", End: "12:00"}}, PauseDates: models.BrushPauseDates{{From: "2026-12-07", To: "2026-12-07"}, {From: "2026-12-09", To: "2026-12-10"}}},
			"2026-12-07 12:00", "暂停加种（停刷日期），12-16 10:00 起恢复", "2026-12-16 10:00",
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			g := BrushGateAt(c.task, at(c.now), cst)
			assert.False(t, g.CanAdd)
			assert.Equal(t, c.reason, g.Reason)
			assert.True(t, g.Next.Equal(at(c.next)), "next %s", g.Next)
		})
	}
}

// 一轮跑过了停刷的边界（读列表要几分钟）：上次运行记成开始的时刻，下一分钟的检查马上再跑一轮，边界以后该删的不用等满一个间隔。
func TestBrushMonitor_RoundAcrossBoundaryRunsAgain(t *testing.T) {
	r := newBrushRigAt(t, time.Date(2026, 10, 6, 23, 58, 0, 0, time.UTC))
	task := r.task(t, func(bt *models.BrushTask) {
		bt.IntervalMin = 60
		bt.PauseDates = models.BrushPauseDates{{From: "2026-10-07", To: "2026-10-07"}}
		bt.OffHoursIncomplete = models.BrushOffHoursRemove
	})
	r.addItem(t, "1", nil)
	r.site.onSearch = func() { r.clock.Advance(4 * time.Minute) } // 读列表时跨过 00:00
	start := r.clock.Now()
	_, err := r.mon.RunTask(context.Background(), task.ID)
	require.NoError(t, err)
	got, err := models.NewBrushRepository(r.db.DB).GetTask(task.ID)
	require.NoError(t, err)
	require.NotNil(t, got.LastRunAt)
	assert.True(t, got.LastRunAt.Equal(start), "上次运行记成开始的时刻：%s", got.LastRunAt)
	assert.True(t, brushDue(*got, r.clock.Now().Add(time.Minute), time.UTC), "下一分钟就该再跑一轮")

	// 没跨边界的一轮照旧记结束的时刻
	r.site.onSearch = nil
	r.clock.Advance(2 * time.Hour)
	_, err = r.mon.RunTask(context.Background(), task.ID)
	require.NoError(t, err)
	got, err = models.NewBrushRepository(r.db.DB).GetTask(task.ID)
	require.NoError(t, err)
	assert.True(t, got.LastRunAt.Equal(r.clock.Now()))
}
