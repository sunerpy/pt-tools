package scheduler

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	ptinternal "github.com/sunerpy/pt-tools/internal"
	"github.com/sunerpy/pt-tools/internal/schedule"
	"github.com/sunerpy/pt-tools/models"
	"github.com/sunerpy/pt-tools/thirdpart/downloader"
)

// 测试刷流 rig 的时钟是 2026-10-06 04:00 UTC（星期二），监控按 UTC 算墙上时间。
var tuesday0400 = time.Date(2026, 10, 6, 4, 0, 0, 0, time.UTC)

func TestBrushAddGate(t *testing.T) {
	cst := time.FixedZone("CST", 8*3600)
	// 2026-12-07 是星期一
	monday18 := time.Date(2026, 12, 7, 18, 0, 0, 0, cst)
	evening := models.BrushRunWindows{{Days: []int{1, 2, 3, 4, 5}, Start: "17:30", End: "02:00"}}
	cases := []struct {
		name   string
		task   models.BrushTask
		now    time.Time
		ok     bool
		reason string
	}{
		{"没有时段：全天都能加种", models.BrushTask{}, monday18, true, ""},
		{"时段内加种：在时段里", models.BrushTask{RunWindows: evening}, monday18, true, ""},
		{"时段内加种：不在时段里，今天 17:30 恢复", models.BrushTask{RunWindows: evening}, monday18.Add(-6 * time.Hour), false, "暂停加种，17:30 起恢复"},
		{"时段内加种：周六不在时段里，跨天写日期", models.BrushTask{RunWindows: evening}, monday18.AddDate(0, 0, 5), false, "暂停加种，12-14 17:30 起恢复"},
		{"时段内不加种：在时段里，明天 02:00 恢复", models.BrushTask{RunWindows: evening, RunWindowMode: models.BrushWindowOutside}, monday18, false, "暂停加种，明天 02:00 起恢复"},
		{"时段内不加种：不在时段里", models.BrushTask{RunWindows: evening, RunWindowMode: models.BrushWindowOutside}, monday18.Add(-6 * time.Hour), true, ""},
		{
			"时段内不加种：时段占满全天，没有能加种的时间",
			models.BrushTask{RunWindows: models.BrushRunWindows{{Start: "00:00", End: "00:00"}}, RunWindowMode: models.BrushWindowOutside},
			monday18, false, "暂停加种：运行时段里没有能加种的时间",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			ok, reason, _ := BrushAddGate(tc.task, tc.now, cst)
			assert.Equal(t, tc.ok, ok)
			assert.Equal(t, tc.reason, reason)
		})
	}
}

// 按节假日日历选日子的段（#932 P2）：跨年的恢复时间带上年份；内置数据用完以后，只在工作日里的法定假日加种的任务写明数据只到哪一年。
func TestBrushAddGate_HolidayCalendar(t *testing.T) {
	cst := time.FixedZone("CST", 8*3600)
	holiday := models.BrushRunWindows{{DayType: "holiday", Start: "00:00", End: "00:00"}}
	// 2026-12-30 是星期三；2027-01-01（星期五）是元旦放假
	ok, reason, next := BrushAddGate(models.BrushTask{RunWindows: holiday}, time.Date(2026, 12, 30, 10, 0, 0, 0, cst), cst)
	assert.False(t, ok)
	assert.Equal(t, "暂停加种，2027-01-01 00:00 起恢复", reason)
	assert.True(t, next.Equal(time.Date(2027, 1, 1, 0, 0, 0, 0, cst)))

	years := schedule.CalendarYears()
	require.NotEmpty(t, years)
	last := years[len(years)-1]
	ok, reason, next = BrushAddGate(models.BrushTask{RunWindows: holiday}, time.Date(last, 12, 1, 10, 0, 0, 0, cst), cst)
	assert.False(t, ok)
	assert.Equal(t, fmt.Sprintf("暂停加种：内置的节假日数据只到 %d 年，之后的年份没有工作日里的法定假日", last), reason)
	assert.True(t, next.IsZero())

	// 「时段内不加种」的法定假日段不会让任务找不到能加种的时间；占满全天的段照旧写没有能加种的时间
	full := models.BrushRunWindows{{Start: "00:00", End: "00:00"}, {DayType: "holiday", Start: "00:00", End: "00:00"}}
	_, reason, _ = BrushAddGate(models.BrushTask{RunWindows: full, RunWindowMode: models.BrushWindowOutside}, time.Date(last, 12, 1, 10, 0, 0, 0, cst), cst)
	assert.Equal(t, "暂停加种：运行时段里没有能加种的时间", reason)
}

// 不加种的时段里：不读列表、不推送，采样与「免费即将到期、尚未下完」的删种照常；任务开关不被改动。
func TestBrushMonitor_RunWindowPausesAddingOnly(t *testing.T) {
	r := newBrushRig(t)
	require.True(t, r.clock.Now().Equal(tuesday0400))
	task := r.task(t, func(bt *models.BrushTask) {
		bt.RunWindows = models.BrushRunWindows{{Start: "17:30", End: "02:00"}}
	})
	repo := models.NewBrushRepository(r.db.DB)
	freeEnd := r.clock.Now().Add(5 * time.Minute)
	bt := &models.BrushTorrent{
		TaskID: task.ID, InfoHash: "h1", SiteName: "hdsky", TorrentID: "old", Title: "old",
		AddedAt: r.clock.Now().Add(-time.Hour), State: models.BrushTorrentActive, DownloaderID: 1, FreeEndAt: &freeEnd,
	}
	require.NoError(t, repo.RecordAdded(bt, "2026-10-06"))
	r.dl.torrents = []downloader.Torrent{{
		ID: "id1", InfoHash: "h1", Tags: models.BrushTaskTag(task.ID), Progress: 0.4, State: downloader.TorrentDownloading,
	}}
	r.addItem(t, "new", nil)

	res, err := r.mon.RunTask(context.Background(), task.ID)
	require.NoError(t, err)
	assert.Equal(t, 1, res.Sampled)
	assert.Equal(t, 1, res.Removed, "免费即将到期、尚未下完的照样删：%s", res.Summary())
	assert.Zero(t, res.Added)
	assert.Empty(t, r.site.searches, "不加种的时段里不读列表")
	assert.Empty(t, r.pushes)
	assert.Equal(t, "暂停加种，17:30 起恢复", res.Stopped)
	got, err := repo.GetTask(task.ID)
	require.NoError(t, err)
	assert.True(t, got.Enabled, "调度器从不改任务开关")
}

// 一轮跑到一半过了时段的边界：之后的种子不再推送。
func TestBrushMonitor_RunWindowStopsMidRun(t *testing.T) {
	r := newBrushRig(t)
	task := r.task(t, func(bt *models.BrushTask) {
		bt.MaxDownloading = 5
		bt.RunWindows = models.BrushRunWindows{{Start: "02:00", End: "04:10"}}
	})
	for _, id := range []string{"1", "2", "3"} {
		r.addItem(t, id, nil)
	}
	pushed := 0
	orig := r.mon.cfg.Push
	r.mon.cfg.Push = func(ctx context.Context, req ptinternal.PushTorrentRequest) (*ptinternal.PushTorrentResult, error) {
		pushed++
		if pushed == 1 {
			r.clock.Advance(15 * time.Minute) // 第一个种子推完已经 04:15，过了 04:10
		}
		return orig(ctx, req)
	}

	res, err := r.mon.RunTask(context.Background(), task.ID)
	require.NoError(t, err)
	assert.Equal(t, 1, res.Added, res.Summary())
	assert.Equal(t, 1, pushed, "过了边界不再推送")
	assert.Contains(t, res.Stopped, "暂停加种")
}

// 能否加种的状态变了就马上跑一轮，不等任务的间隔；没变时照常按间隔。
func TestBrushDue_RunWindowEdge(t *testing.T) {
	last := tuesday0400.Add(-2 * time.Minute) // 03:58 跑过一轮，间隔 60 分钟
	task := models.BrushTask{IntervalMin: 60, LastRunAt: &last, RunWindows: models.BrushRunWindows{{Start: "04:00", End: "05:00"}}}
	assert.True(t, brushDue(task, tuesday0400, time.UTC), "04:00 进了时段，马上跑")
	assert.False(t, brushDue(task, tuesday0400.Add(-time.Minute), time.UTC), "还没到边界、也没到间隔")
	task.RunWindows = nil
	assert.False(t, brushDue(task, tuesday0400, time.UTC), "没有时段时照常按间隔")
	assert.True(t, brushDue(task, last.Add(time.Hour), time.UTC))
}

// 库里的时段读不出来：两种模式都不加种，原因写明要重新设置
func TestBrushAddGate_BrokenWindows(t *testing.T) {
	broken := models.BrushRunWindows{{Start: models.BrokenWindowClock, End: models.BrokenWindowClock}}
	for _, mode := range []string{"", models.BrushWindowInside, models.BrushWindowOutside} {
		ok, why, next := BrushAddGate(models.BrushTask{RunWindows: broken, RunWindowMode: mode}, time.Now(), time.UTC)
		assert.False(t, ok, mode)
		assert.Contains(t, why, "运行时段读不出来")
		assert.True(t, next.IsZero())
	}
}
