package scheduler

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/sunerpy/pt-tools/models"
	"github.com/sunerpy/pt-tools/thirdpart/downloader"
)

// 免费结束暂停过、用户在「暂停任务」页手动恢复了的种子（issue #1079）：记录还开着到期暂停、计划暂停时间早就过了，
// 周期巡检的查询、到点处理和预约都不再管它，不会几分钟后又暂停。没有手动恢复过的同样一条照常归监控管
func TestFreeEndMonitor_ManualResumeOverridden(t *testing.T) {
	fake := newSchedFakeDownloader("qb1")
	fake.torrentByID["task-ov"] = downloader.Torrent{
		ID: "task-ov", Progress: 0.7, State: downloader.TorrentDownloading, TotalSize: 100,
	}
	m, db := newFreeEndMonitorWithFake(t, fake)

	planned := time.Now().Add(-time.Hour)
	ended := time.Now().Add(-2 * time.Hour)
	tor := models.TorrentInfo{
		SiteName: "s", TorrentID: "ov1", Title: "OV", PauseOnFreeEnd: true, FreeEndPauseOverridden: true,
		PausePlannedAt: &planned, FreeEndedAt: &ended, DownloaderTaskID: "task-ov", DownloaderName: "qb1",
	}
	require.NoError(t, db.DB.Create(&tor).Error)
	normal := tor
	normal.ID, normal.TorrentID, normal.DownloaderTaskID, normal.FreeEndPauseOverridden = 0, "ov2", "task-n", false
	require.NoError(t, db.DB.Create(&normal).Error)

	assert.False(t, freeEndMonitored(tor))
	assert.True(t, freeEndMonitored(normal))
	rows, err := m.monitoredRows(db.DB)
	require.NoError(t, err)
	ids := make([]uint, 0, len(rows))
	for _, r := range rows {
		ids = append(ids, r.ID)
	}
	assert.Equal(t, []uint{normal.ID}, ids, "周期巡检与启动加载只读到没有手动恢复过的那条")

	m.handleFreeEndedTorrent(tor)
	m.ScheduleTorrent(tor)

	var got models.TorrentInfo
	require.NoError(t, db.DB.First(&got, tor.ID).Error)
	assert.False(t, got.IsPausedBySystem)
	assert.Empty(t, fake.pausedIDs)
	assert.NotContains(t, m.pendingTaskIDs(), tor.ID)
}

// 暂停原因是免费结束处理写下的（暂停、提前暂停、受保护改成暂停）才算免费结束暂停；竞争度、分享率保护暂停的不算
func TestIsFreeEndPause(t *testing.T) {
	for reason, want := range map[string]bool{
		"免费期结束，下载未完成":                   true,
		"免费期临近结束，已暂停（未完成）":              true,
		"免费期结束，下载未完成（受保护，没有删除：保留标签）":    true,
		"免费期临近结束，已暂停（未完成；受保护，没有删除：H&R）": true,
		PauseReasonPeerRatio:         false,
		models.PauseReasonRatioGuard: false,
		"":                           false,
	} {
		assert.Equal(t, want, IsFreeEndPause(reason), reason)
	}
}

// 停止时恰好到点的计时器：回调在 mu 里看上下文再登记到 wg，停止（在 mu 里取消）以后不再开始处理，
// wg.Wait 返回以后也不会再有处理在跑（以前回调先看上下文、再登记，两步之间停止的话处理在停止以后照样暂停种子）
func TestFreeEndMonitor_StopBeatsFiringTimer(t *testing.T) {
	fake := newSchedFakeDownloader("qb1")
	fake.torrentByID["task-st"] = downloader.Torrent{
		ID: "task-st", Progress: 0.5, State: downloader.TorrentDownloading, TotalSize: 100,
	}
	m, db := newFreeEndMonitorWithFake(t, fake)
	ended := time.Now().Add(-time.Minute)
	tor := models.TorrentInfo{
		SiteName: "s", TorrentID: "st1", Title: "ST", PauseOnFreeEnd: true, IsFree: true,
		FreeEndTime: &ended, DownloaderTaskID: "task-st", DownloaderName: "qb1",
	}
	require.NoError(t, db.DB.Create(&tor).Error)

	m.mu.Lock()
	m.scheduleAtLocked(tor, time.Now()) // 马上到点
	// 给计时器的回调一点时间跑起来：它要等 mu，停在登记之前（这里没有别的信号可等）
	time.Sleep(50 * time.Millisecond)
	m.cancel()
	m.mu.Unlock()
	m.wg.Wait()

	assert.Never(t, func() bool {
		var got models.TorrentInfo
		return db.DB.First(&got, tor.ID).Error == nil && got.IsPausedBySystem
	}, 300*time.Millisecond, 20*time.Millisecond, "停止以后不再暂停")
}

// 停止以后（stopTimers）还在跑的处理（重试、改期）不再登记新的计时器
func TestFreeEndMonitor_NoTimerAfterStop(t *testing.T) {
	m, _ := newFreeEndMonitorWithFake(t, newSchedFakeDownloader("qb1"))
	m.stopTimers()
	m.mu.Lock()
	scheduled := m.scheduleAtLocked(models.TorrentInfo{ID: 42, Title: "late"}, time.Now().Add(time.Hour))
	m.mu.Unlock()
	assert.False(t, scheduled, "停止以后不登记，调用方据此不写「已调度」日志")
	end := time.Now().Add(2 * time.Hour)
	m.mu.Lock()
	viaAdvance := m.scheduleTaskLockedWithAdvance(models.TorrentInfo{ID: 43, Title: "late2", IsFree: true, FreeEndTime: &end}, time.Minute)
	m.mu.Unlock()
	assert.False(t, viaAdvance, "周期补预约停止以后也不算补上了")
	assert.False(t, m.scheduleTask(models.TorrentInfo{ID: 44, Title: "late3", IsFree: true, FreeEndTime: &end}),
		"到期回调改期时停止了：不算登记上，不写「改在……处理」")
	assert.NotContains(t, m.pendingTaskIDs(), uint(42))
}

// rescheduleLocked：处理期间别处登记了更早的预约（RSS 刷新到缩短了的免费期）就留着它；更晚的才换掉；
// 同一条记录只挂一个计时器；停止以后不登记（第六轮评审）
func TestFreeEndMonitor_RescheduleLocked(t *testing.T) {
	m, _ := newFreeEndMonitorWithFake(t, newSchedFakeDownloader("qb1"))
	tor := models.TorrentInfo{ID: 51, Title: "r"}
	early, late := time.Now().Add(time.Hour), time.Now().Add(2*time.Hour)

	m.mu.Lock()
	require.True(t, m.scheduleAtLocked(tor, early))
	kept := m.pendingTasks[tor.ID]
	at, ok := m.rescheduleLocked(tor, late)
	require.True(t, ok)
	assert.True(t, at.Equal(early), "更早的预约留着")
	assert.Same(t, kept, m.pendingTasks[tor.ID])

	m.pendingTasks[tor.ID].deadline = late.Add(time.Hour) // 表里的比要登记的晚
	old := m.pendingTasks[tor.ID]
	at, ok = m.rescheduleLocked(tor, late)
	require.True(t, ok)
	assert.True(t, at.Equal(late))
	assert.NotSame(t, old, m.pendingTasks[tor.ID], "更晚的换掉")
	m.mu.Unlock()
	assert.False(t, old.timer.Stop(), "换掉的计时器已经停了")

	m.stopTimers()
	m.mu.Lock()
	defer m.mu.Unlock()
	_, ok = m.rescheduleLocked(tor, time.Now().Add(time.Hour))
	assert.False(t, ok, "停止以后不登记")
}

// 停止以后：推送后的预约（ScheduleTorrent）与到期处理失败的重试（markRetry）都不登记计时器
func TestFreeEndMonitor_ScheduleAndRetryAfterStop(t *testing.T) {
	m, db := newFreeEndMonitorWithFake(t, newSchedFakeDownloader("qb1"))
	end := time.Now().Add(2 * time.Hour)
	pushed := true
	tor := models.TorrentInfo{
		SiteName: "s", TorrentID: "late", Title: "late", IsFree: true, FreeEndTime: &end, PauseOnFreeEnd: true,
		DownloaderName: "qb1", DownloaderTaskID: "h-late", IsPushed: &pushed,
	}
	require.NoError(t, db.DB.Create(&tor).Error)
	m.stopTimers()
	m.ScheduleTorrent(tor)
	assert.NotContains(t, m.pendingTaskIDs(), tor.ID)
	m.markRetry(tor, "暂停失败")
	assert.NotContains(t, m.pendingTaskIDs(), tor.ID)
	var got models.TorrentInfo
	require.NoError(t, db.DB.First(&got, tor.ID).Error)
	assert.Equal(t, 1, got.FreeEndFailures, "失败次数照记")
}

// 到点处理时发现免费延长了：按记录里现在的处理时刻重新预约，不暂停（停止以后不登记）
func TestFreeEndMonitor_HandleLaterDeadlineReschedules(t *testing.T) {
	fake := newSchedFakeDownloader("qb1")
	m, db := newFreeEndMonitorWithFake(t, fake)
	end := time.Now().Add(3 * time.Hour)
	pushed := true
	tor := models.TorrentInfo{
		SiteName: "s", TorrentID: "ext", Title: "ext", IsFree: true, FreeEndTime: &end, PauseOnFreeEnd: true,
		DownloaderName: "qb1", DownloaderTaskID: "h-ext", IsPushed: &pushed,
	}
	require.NoError(t, db.DB.Create(&tor).Error)
	m.handleFreeEndedTorrent(tor)
	assert.Contains(t, m.pendingTaskIDs(), tor.ID, "按延长后的时刻重新预约")
	var got models.TorrentInfo
	require.NoError(t, db.DB.First(&got, tor.ID).Error)
	assert.False(t, got.IsPausedBySystem, "还没到时候，不暂停")

	m.stopTimers()
	m.handleFreeEndedTorrent(tor)
	assert.Empty(t, m.pendingTaskIDs(), "停止以后不再登记")
}

// 到点处理读记录时免费还长、改期前 RSS 已按缩短的免费期登记了更早的预约：改期不把它换成按旧记录算的晚时刻
func TestFreeEndMonitor_HandleKeepsEarlierRSSSchedule(t *testing.T) {
	m, db := newFreeEndMonitorWithFake(t, newSchedFakeDownloader("qb1"))
	end := time.Now().Add(3 * time.Hour)
	pushed := true
	tor := models.TorrentInfo{
		SiteName: "s", TorrentID: "short", Title: "short", IsFree: true, FreeEndTime: &end, PauseOnFreeEnd: true,
		DownloaderName: "qb1", DownloaderTaskID: "h-short", IsPushed: &pushed,
	}
	require.NoError(t, db.DB.Create(&tor).Error)
	shortened := time.Now().Add(30 * time.Minute)
	// 模拟处理期间 RSS 登记的更早预约：处理开始时会从表里删掉自己的那个，这里在删之后、改期之前放进去
	m.beforeReschedule = func() {
		m.mu.Lock()
		m.scheduleAtLocked(tor, shortened)
		m.mu.Unlock()
	}
	m.handleFreeEndedTorrent(tor)
	m.mu.Lock()
	defer m.mu.Unlock()
	require.Contains(t, m.pendingTasks, tor.ID)
	assert.True(t, m.pendingTasks[tor.ID].deadline.Equal(shortened), "留着更早的预约")
}

// 周期巡检触发到期处理时，表里那条记录的预约（别处刚登记、还没到点）先停掉：处理完改期只剩一个计时器（第六轮评审）
func TestFreeEndMonitor_HandleStopsPendingTimer(t *testing.T) {
	m, db := newFreeEndMonitorWithFake(t, newSchedFakeDownloader("qb1"))
	end := time.Now().Add(3 * time.Hour)
	pushed := true
	tor := models.TorrentInfo{
		SiteName: "s", TorrentID: "one", Title: "one", IsFree: true, FreeEndTime: &end, PauseOnFreeEnd: true,
		DownloaderName: "qb1", DownloaderTaskID: "h-one", IsPushed: &pushed,
	}
	require.NoError(t, db.DB.Create(&tor).Error)
	m.mu.Lock()
	require.True(t, m.scheduleAtLocked(tor, time.Now().Add(time.Hour)))
	pending := m.pendingTasks[tor.ID]
	m.mu.Unlock()

	m.handleFreeEndedTorrent(tor)
	assert.False(t, pending.timer.Stop(), "原来挂着的计时器已经停了")
	assert.Contains(t, m.pendingTaskIDs(), tor.ID, "处理完按记录改期")
}

// 处理期间这条记录又到点（RSS 把免费期改短、计时器立刻触发）：那次因为正在处理被跳过，处理结束时按最新的记录
// 再处理一次，不等周期巡检（第七轮评审）；停止以后不补跑
func TestFreeEndMonitor_RerunAfterBusy(t *testing.T) {
	m, db := newFreeEndMonitorWithFake(t, newSchedFakeDownloader("qb1"))
	end := time.Now().Add(3 * time.Hour)
	pushed := true
	tor := models.TorrentInfo{
		SiteName: "s", TorrentID: "busy", Title: "busy", IsFree: true, FreeEndTime: &end, PauseOnFreeEnd: true,
		DownloaderName: "qb1", DownloaderTaskID: "h-busy", IsPushed: &pushed,
	}
	require.NoError(t, db.DB.Create(&tor).Error)

	require.True(t, m.beginProcessing(tor.ID), "模拟正在处理")
	m.handleFreeEndedTorrent(tor) // 又到点：正在处理，跳过并记下
	assert.Empty(t, m.pendingTaskIDs())
	m.endProcessing(tor.ID) // 处理结束：补跑一次
	m.wg.Wait()
	assert.Contains(t, m.pendingTaskIDs(), tor.ID, "补跑读了最新的记录并按它预约")

	m.mu.Lock()
	delete(m.pendingTasks, tor.ID)
	m.mu.Unlock()
	require.True(t, m.beginProcessing(tor.ID))
	m.handleFreeEndedTorrent(tor)
	m.stopTimers()
	m.endProcessing(tor.ID)
	m.wg.Wait()
	assert.Empty(t, m.pendingTaskIDs(), "停止以后不补跑")
}

// 表里留着的是已经到点的预约：留着它（第八轮评审）。它的回调要么还在等锁、马上就跑，要么已经跑过、因为正在处理记下了
// 补跑；停掉它的话，还在等锁的回调看到已取消就直接返回，这次到点就丢了
func TestFreeEndMonitor_RescheduleKeepsDueTimer(t *testing.T) {
	m, _ := newFreeEndMonitorWithFake(t, newSchedFakeDownloader("qb1"))
	tor := models.TorrentInfo{ID: 61, Title: "due"}
	m.mu.Lock()
	defer m.mu.Unlock()
	require.True(t, m.scheduleAtLocked(tor, time.Now().Add(time.Hour)))
	due := m.pendingTasks[tor.ID]
	due.deadline = time.Now().Add(-time.Minute)
	at, ok := m.rescheduleLocked(tor, time.Now().Add(30*time.Second))
	require.True(t, ok)
	assert.True(t, at.Equal(due.deadline))
	assert.Same(t, due, m.pendingTasks[tor.ID], "到点的预约不停")
}

// 判断正在处理与记下补跑在同一次加锁里：处理结束和新到点交错时，补跑不会落空（第八轮评审）
func TestFreeEndMonitor_RerunRecordedAtomically(t *testing.T) {
	m, _ := newFreeEndMonitorWithFake(t, newSchedFakeDownloader("qb1"))
	rec := models.TorrentInfo{ID: 62, Title: "atomic"}
	require.True(t, m.beginProcessingOrRerun(rec))
	assert.False(t, m.beginProcessingOrRerun(rec), "正在处理")
	m.mu.Lock()
	_, recorded := m.rerun[rec.ID]
	m.mu.Unlock()
	assert.True(t, recorded, "返回 false 时补跑已经记下")
	m.stopTimers() // 不让补跑真的跑起来（这里只看登记）
	m.endProcessing(rec.ID)
	m.wg.Wait()
	m.mu.Lock()
	defer m.mu.Unlock()
	assert.Empty(t, m.rerun)
	assert.Empty(t, m.inFlight)
}
