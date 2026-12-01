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

// 不加种的时段里没下完的种子（#932 P1）：选了删除时删，H&R 没做满的、已下完的、正在校验的不删；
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
			r.dl.torrents = []downloader.Torrent{
				{ID: "id-dl", InfoHash: "dl", Tags: tag, State: downloader.TorrentDownloading, Progress: 0.4},
				{ID: "id-hr", InfoHash: "hr", Tags: tag, State: downloader.TorrentDownloading, Progress: 0.4},
				{ID: "id-done", InfoHash: "done", Tags: tag, State: downloader.TorrentSeeding, Progress: 1, SeedingTime: 60},
				{ID: "id-check", InfoHash: "check", Tags: tag, State: downloader.TorrentChecking, Progress: 1},
			}
			res, err := r.mon.RunTask(context.Background(), task.ID)
			require.NoError(t, err)
			assert.ElementsMatch(t, c.removed, r.dl.removedSingle, res.Summary())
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
