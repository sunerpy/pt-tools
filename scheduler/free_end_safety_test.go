package scheduler

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/sunerpy/pt-tools/models"
	"github.com/sunerpy/pt-tools/thirdpart/downloader"
)

// 免费结束监控的安全语义（docs/design/free-expiry-safety.md 附录 B.2.10）。

func monitoredRow(t *testing.T, m *FreeEndMonitor, id string, end time.Time) models.TorrentInfo {
	t.Helper()
	pushed := true
	row := models.TorrentInfo{
		SiteName: "s", TorrentID: id, Title: "T" + id, PauseOnFreeEnd: true, IsFree: true, IsPushed: &pushed,
		FreeLevel: "free", FreeValidity: "free_until", FreeEndTime: &end, DownloaderTaskID: "task-" + id, DownloaderName: "qb1",
	}
	require.NoError(t, m.db.Create(&row).Error)
	return row
}

func reload(t *testing.T, m *FreeEndMonitor, id uint) models.TorrentInfo {
	t.Helper()
	var got models.TorrentInfo
	require.NoError(t, m.db.First(&got, id).Error)
	return got
}

func (m *FreeEndMonitor) pending(id uint) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	_, ok := m.pendingTasks[id]
	return ok
}

// 暂停以后回读下载器，状态是暂停才算暂停成功；记下请求暂停与确认的时间。
func TestFreeEnd_PauseConfirmedByReadback(t *testing.T) {
	fake := newSchedFakeDownloader("qb1")
	m, _ := newFreeEndMonitorWithFake(t, fake)
	m.pauseConfirmWait = time.Millisecond
	row := monitoredRow(t, m, "c1", time.Now().Add(-time.Minute))
	fake.torrentByID["task-c1"] = downloader.Torrent{ID: "task-c1", Progress: 0.4, State: downloader.TorrentDownloading}

	m.handleFreeEndedTorrent(row)

	got := reload(t, m, row.ID)
	assert.True(t, got.IsPausedBySystem)
	require.NotNil(t, got.PauseRequestedAt)
	require.NotNil(t, got.PausedAt)
	assert.Zero(t, got.FreeEndFailures)
	assert.Equal(t, []string{"task-c1"}, fake.pausedIDs)
}

// 暂停接口返回成功但下载器里还在下载：不算暂停，记一次失败并安排重试。
func TestFreeEnd_PauseAcceptedButStateUnchanged(t *testing.T) {
	fake := newSchedFakeDownloader("qb1")
	fake.pauseNoop = true
	m, _ := newFreeEndMonitorWithFake(t, fake)
	m.pauseConfirmWait = time.Millisecond
	row := monitoredRow(t, m, "u1", time.Now().Add(-time.Minute))
	fake.torrentByID["task-u1"] = downloader.Torrent{ID: "task-u1", Progress: 0.4, State: downloader.TorrentDownloading}

	m.handleFreeEndedTorrent(row)

	got := reload(t, m, row.ID)
	assert.False(t, got.IsPausedBySystem, "状态没变不能记成已暂停")
	assert.Nil(t, got.PausedAt)
	require.NotNil(t, got.PauseRequestedAt)
	assert.Equal(t, 1, got.FreeEndFailures)
	assert.Contains(t, got.LastError, "仍是")
	assert.Zero(t, got.RetryCount, "监控失败不占推送的重试次数")
	assert.True(t, m.pending(row.ID), "安排了重试")
	m.Stop()
}

// 暂时失败一直按退避重试，不因次数放弃；连续 3 次失败起告警一次。
func TestFreeEnd_PersistentBackoffAndSingleAlert(t *testing.T) {
	fake := newSchedFakeDownloader("qb1")
	fake.pauseErr = errors.New("连接被拒绝")
	m, db := newFreeEndMonitorWithFake(t, fake)
	m.pauseConfirmWait = time.Millisecond
	require.NoError(t, db.DB.AutoMigrate(&models.NotificationConf{}, &models.MonitorNotificationLog{}))
	require.NoError(t, db.DB.Create(&models.NotificationConf{Name: "tg", ChannelType: "telegram", Enabled: true}).Error)
	sent := 0
	m.SetNotifier(NewMonitorNotifier(db.DB, MonitorSenderFunc(func(context.Context, uint, MonitorMessage) error {
		sent++
		return nil
	}), nil, nil))
	row := monitoredRow(t, m, "b1", time.Now().Add(-time.Minute))
	fake.torrentByID["task-b1"] = downloader.Torrent{ID: "task-b1", Progress: 0.4, State: downloader.TorrentDownloading}

	for i := 1; i <= 5; i++ {
		m.handleFreeEndedTorrent(reload(t, m, row.ID))
		got := reload(t, m, row.ID)
		assert.Equal(t, i, got.FreeEndFailures)
		assert.False(t, got.IsPausedBySystem)
		assert.True(t, m.pending(row.ID), "第 %d 次失败以后仍安排重试", i)
		if i < 3 {
			assert.Nil(t, got.FreeEndAlertedAt)
		} else {
			assert.NotNil(t, got.FreeEndAlertedAt, "第 %d 次", i)
		}
	}
	var logs []models.MonitorNotificationLog
	require.NoError(t, db.DB.Where("source = ?", freeEndNotifySource).Find(&logs).Error)
	require.Len(t, logs, 1, "同一个免费期只告警一次")
	assert.Contains(t, logs[0].PayloadJSON, "Tb1")
	assert.NotContains(t, logs[0].PayloadJSON, "passkey")

	// 退避：30 秒起，翻倍，10 分钟封顶
	assert.Equal(t, 30*time.Second, freeEndBackoff(1))
	assert.Equal(t, time.Minute, freeEndBackoff(2))
	assert.Equal(t, 10*time.Minute, freeEndBackoff(10))
	m.Stop()
}

// 处理前重读记录：关掉了到期暂停的不再暂停；免费延长了的按新的结束时间重新预约。
func TestFreeEnd_RereadsRecordBeforeActing(t *testing.T) {
	fake := newSchedFakeDownloader("qb1")
	m, db := newFreeEndMonitorWithFake(t, fake)
	m.pauseConfirmWait = time.Millisecond
	off := monitoredRow(t, m, "r1", time.Now().Add(-time.Minute))
	fake.torrentByID["task-r1"] = downloader.Torrent{ID: "task-r1", Progress: 0.4, State: downloader.TorrentDownloading}
	require.NoError(t, db.DB.Model(&models.TorrentInfo{}).Where("id = ?", off.ID).Update("pause_on_free_end", false).Error)

	m.handleFreeEndedTorrent(off) // 带着登记时的旧结构体
	assert.Empty(t, fake.pausedIDs, "已经关掉到期暂停")

	ext := monitoredRow(t, m, "r2", time.Now().Add(-time.Minute))
	fake.torrentByID["task-r2"] = downloader.Torrent{ID: "task-r2", Progress: 0.4, State: downloader.TorrentDownloading}
	later := time.Now().Add(3 * time.Hour)
	require.NoError(t, db.DB.Model(&models.TorrentInfo{}).Where("id = ?", ext.ID).Update("free_end_time", later).Error)

	m.handleFreeEndedTorrent(ext)
	assert.Empty(t, fake.pausedIDs, "免费延长了，还不到暂停的时候")
	assert.False(t, reload(t, m, ext.ID).IsPausedBySystem)
	assert.True(t, m.pending(ext.ID), "按新的结束时间重新预约")
	m.Stop()
}

// 重启：新的监控器从库里重建预约；已经到期没暂停的立刻处理；结束时间未知的、已暂停的不预约。
func TestFreeEnd_RestartRebuildsMonitoring(t *testing.T) {
	fake := newSchedFakeDownloader("qb1")
	m1, db := newFreeEndMonitorWithFake(t, fake)
	future := monitoredRow(t, m1, "f1", time.Now().Add(2*time.Hour))
	due := monitoredRow(t, m1, "d1", time.Now().Add(-time.Minute))
	fake.torrentByID["task-d1"] = downloader.Torrent{ID: "task-d1", Progress: 0.4, State: downloader.TorrentDownloading}
	pushed := true
	unknown := models.TorrentInfo{
		SiteName: "s", TorrentID: "n1", Title: "Tn1", PauseOnFreeEnd: true, IsFree: true, IsPushed: &pushed,
		FreeLevel: "free", FreeValidity: "unknown", DownloaderTaskID: "task-n1", DownloaderName: "qb1",
	}
	require.NoError(t, db.DB.Create(&unknown).Error)

	m1.ScheduleTorrent(future)
	require.True(t, m1.pending(future.ID))
	m1.Stop() // 进程退出，内存里的预约没了

	m2 := newTestFreeEndMonitor(t, db.DB, m1.downloaderMgr)
	m2.pauseConfirmWait = time.Millisecond
	m2.checkInterval = time.Hour
	require.NoError(t, m2.Start())
	t.Cleanup(m2.Stop)

	assert.True(t, m2.pending(future.ID), "未到期的从库里重建")
	assert.False(t, m2.pending(unknown.ID), "结束时间未知的不预约")
	require.Eventually(t, func() bool { return reload(t, m2, due.ID).IsPausedBySystem }, 5*time.Second, 10*time.Millisecond,
		"重启前已经到期、还没暂停的立刻处理")
	m2.Stop() // 等暂停与进度检查都退出再读记录的调用
	assert.Contains(t, fake.pausedIDs, "task-d1")
}

// 承诺到期暂停的推送加进了下载器、记账没写成：周期对账按哈希找回任务，补上记账并登记监控，保持暂停。
func TestFreeEnd_ReconcilesPendingPush(t *testing.T) {
	fake := newSchedFakeDownloader("qb1")
	m, db := newFreeEndMonitorWithFake(t, fake)
	ds := models.DownloaderSetting{Name: "qb1", Type: "qbittorrent", URL: "http://x", Enabled: true}
	require.NoError(t, db.DB.Create(&ds).Error)
	end := time.Now().Add(6 * time.Hour)
	pendingAt := time.Now().Add(-3 * time.Minute)
	hash := "abcdef0123456789abcdef0123456789abcdef01"
	notPushed := false
	// 上一份在免费结束时被系统删掉过、以前也下完过：补上记账以后都按这一次新加的算
	pausedAt, doneAt := time.Now().Add(-48*time.Hour), time.Now().Add(-72*time.Hour)
	row := models.TorrentInfo{
		SiteName: "s", TorrentID: "p1", Title: "Tp1", PauseOnFreeEnd: true, IsFree: true, IsPushed: &notPushed,
		FreeLevel: "free", FreeValidity: "free_until", FreeEndTime: &end, TorrentHash: &hash,
		DownloaderID: &ds.ID, DownloaderName: "qb1", PushPendingAt: &pendingAt,
		IsPausedBySystem: true, PausedAt: &pausedAt, PauseReason: "免费期结束，自动删除（未完成）",
		IsCompleted: true, CompletedAt: &doneAt, Progress: 100, FreeEndFailures: 4, FreeEndAlertedAt: &pausedAt,
	}
	require.NoError(t, db.DB.Create(&row).Error)
	// 任务编号是 Transmission 那样的数字：记账记 info hash
	fake.torrents = append(fake.torrents, downloader.Torrent{ID: "7", InfoHash: hash, State: downloader.TorrentPaused, DateAdded: time.Now().Unix()})

	goneAt := time.Now().Add(-40 * time.Minute)
	gone := models.TorrentInfo{
		SiteName: "s", TorrentID: "p2", Title: "Tp2", PauseOnFreeEnd: true, IsFree: true, IsPushed: &notPushed,
		FreeLevel: "free", FreeValidity: "free_until", FreeEndTime: &end, TorrentHash: strPtr("ffff0123456789abcdef0123456789abcdef0123"),
		DownloaderID: &ds.ID, DownloaderName: "qb1", PushPendingAt: &goneAt,
	}
	require.NoError(t, db.DB.Create(&gone).Error)

	m.reconcilePendingPushes()

	got := reload(t, m, row.ID)
	require.NotNil(t, got.IsPushed)
	assert.True(t, *got.IsPushed)
	assert.Equal(t, hash, got.DownloaderTaskID)
	assert.Nil(t, got.PushPendingAt)
	require.NotNil(t, got.PausePlannedAt)
	assert.False(t, got.IsPausedBySystem, "这一次是新加的，不算系统暂停")
	assert.Nil(t, got.PausedAt)
	assert.Empty(t, got.PauseReason)
	assert.False(t, got.IsCompleted, "这一次还没下完")
	assert.Zero(t, got.Progress)
	assert.Zero(t, got.FreeEndFailures, "到期处理的失败次数与告警按这一次重新算")
	assert.Nil(t, got.FreeEndAlertedAt)
	assert.True(t, m.pending(row.ID), "补上记账以后登记了监控")
	assert.Empty(t, fake.resumedIDs, "补记账时保持暂停，不自动开始")

	g := reload(t, m, gone.ID)
	assert.Nil(t, g.PushPendingAt, "下载器里没有、标记也早就过了：加入没发生，清掉标记")
	assert.False(t, *g.IsPushed)
	m.Stop()
}

// 对账找到的任务在推送标记以前就在下载器里（不是这一次加进去的）：补上记账，暂停标记与完成状态不动。
func TestFreeEnd_ReconcileKeepsFlagsOfEarlierTorrent(t *testing.T) {
	fake := newSchedFakeDownloader("qb1")
	m, db := newFreeEndMonitorWithFake(t, fake)
	ds := models.DownloaderSetting{Name: "qb1", Type: "qbittorrent", URL: "http://x", Enabled: true}
	require.NoError(t, db.DB.Create(&ds).Error)
	end := time.Now().Add(6 * time.Hour)
	pendingAt := time.Now().Add(-3 * time.Minute)
	pausedAt := time.Now().Add(-48 * time.Hour)
	hash := "abcdef0123456789abcdef0123456789abcdef02"
	notPushed := false
	row := models.TorrentInfo{
		SiteName: "s", TorrentID: "p3", Title: "Tp3", PauseOnFreeEnd: true, IsFree: true, IsPushed: &notPushed,
		FreeLevel: "free", FreeValidity: "free_until", FreeEndTime: &end, TorrentHash: &hash,
		DownloaderID: &ds.ID, DownloaderName: "qb1", PushPendingAt: &pendingAt,
		IsPausedBySystem: true, PausedAt: &pausedAt, PauseReason: "免费期结束",
	}
	require.NoError(t, db.DB.Create(&row).Error)
	for _, added := range []int64{pendingAt.Add(-time.Hour).Unix(), 0} {
		fake.torrents = []downloader.Torrent{{ID: hash, InfoHash: hash, State: downloader.TorrentPaused, DateAdded: added}}
		require.NoError(t, db.DB.Model(&models.TorrentInfo{}).Where("id = ?", row.ID).Update("push_pending_at", pendingAt).Error)
		m.reconcilePendingPushes()
		got := reload(t, m, row.ID)
		assert.Nil(t, got.PushPendingAt, "补上了记账")
		assert.True(t, got.IsPausedBySystem, "加入时间 %d：分不清是不是这一次加的，暂停标记不动", added)
	}
	m.Stop()
}

func strPtr(s string) *string { return &s }

// 归档时免费资格、归属与暂停执行记录一起复制，不随原记录删掉。
func TestFreeEnd_ArchiveKeepsFreeStatusColumns(t *testing.T) {
	fake := newSchedFakeDownloader("qb1")
	m, db := newFreeEndMonitorWithFake(t, fake)
	old := time.Now().AddDate(0, 0, -40)
	alerted := time.Now().AddDate(0, 0, -39)
	pending := time.Now().AddDate(0, 0, -39)
	rss := uint(7)
	require.NoError(t, db.DB.Create(&models.TorrentInfo{
		SiteName: "s", TorrentID: "arch", Title: "Arch", IsCompleted: true, CreatedAt: old,
		FreeValidity: "free_until", DetailID: "42", SourceRSSID: &rss, RequireFree: true,
		FreeEndFailures: 3, FreeEndAlertedAt: &alerted, PushPendingAt: &pending, FreeEndedAt: &pending, PushedFilterRuleID: &rss,
		HasHR: true, HRSeedTimeH: 720, MediaType: models.MediaKindTV, TMDBID: 100088, MediaSeason: 2,
	}).Error)

	m.archiveOldTorrents()

	var a models.TorrentInfoArchive
	require.NoError(t, db.DB.Where("torrent_id = ?", "arch").First(&a).Error)
	assert.Equal(t, "free_until", a.FreeValidity)
	assert.Equal(t, "42", a.DetailID)
	require.NotNil(t, a.SourceRSSID)
	assert.Equal(t, rss, *a.SourceRSSID)
	assert.True(t, a.RequireFree)
	assert.Equal(t, 3, a.FreeEndFailures)
	assert.NotNil(t, a.FreeEndAlertedAt)
	assert.NotNil(t, a.PushPendingAt)
	assert.NotNil(t, a.FreeEndedAt)
	require.NotNil(t, a.PushedFilterRuleID)
	assert.Equal(t, rss, *a.PushedFilterRuleID)
	assert.True(t, a.HasHR, "H&R 标记一起归档（自动删种按它保护）")
	assert.Equal(t, 720, a.HRSeedTimeH)
	assert.Equal(t, models.MediaKindTV, a.MediaType, "推送时说明的条目一起归档（整理入库按它整理）")
	assert.Equal(t, 100088, a.TMDBID)
	assert.Equal(t, 2, a.MediaSeason)
}

// 计划暂停时间到了就处理，即使记录已经不是免费（RSS 读到免费被取消时把计划改成现在）。
func TestFreeEnd_PlannedPauseHandledAfterFreeCancelled(t *testing.T) {
	fake := newSchedFakeDownloader("qb1")
	m, db := newFreeEndMonitorWithFake(t, fake)
	m.pauseConfirmWait = time.Millisecond
	pushed := true
	planned := time.Now().Add(-time.Second)
	row := models.TorrentInfo{
		SiteName: "s", TorrentID: "pc1", Title: "Tpc1", PauseOnFreeEnd: true, IsPushed: &pushed,
		IsFree: false, FreeLevel: "NONE", FreeValidity: "not_free", PausePlannedAt: &planned,
		DownloaderTaskID: "task-pc1", DownloaderName: "qb1",
	}
	require.NoError(t, db.DB.Create(&row).Error)
	fake.torrentByID["task-pc1"] = downloader.Torrent{ID: "task-pc1", Progress: 0.3, State: downloader.TorrentDownloading}

	m.checkAndProcessExpiredTorrents()
	require.Eventually(t, func() bool { return reload(t, m, row.ID).IsPausedBySystem }, 5*time.Second, 10*time.Millisecond)
	assert.Contains(t, fake.pausedIDs, "task-pc1")

	// 计划还没到的不处理，只预约；处理时刻变了就换掉旧的预约
	later := time.Now().Add(2 * time.Hour)
	row2 := models.TorrentInfo{
		SiteName: "s", TorrentID: "pc2", Title: "Tpc2", PauseOnFreeEnd: true, IsPushed: &pushed,
		IsFree: true, FreeLevel: "FREE", FreeValidity: "free_until", FreeEndTime: &later, PausePlannedAt: &later,
		DownloaderTaskID: "task-pc2", DownloaderName: "qb1",
	}
	require.NoError(t, db.DB.Create(&row2).Error)
	m.ScheduleTorrent(row2)
	require.True(t, m.pending(row2.ID))
	sooner := time.Now().Add(30 * time.Minute)
	row2.PausePlannedAt = &sooner
	m.ScheduleTorrent(row2)
	m.mu.Lock()
	got := m.pendingTasks[row2.ID].deadline
	m.mu.Unlock()
	assert.True(t, got.Equal(sooner), "处理时刻提前时换掉旧的预约")
	m.CancelTorrent(row2.ID)
}

// 到期判断按时刻比较：库里的时间和进程时区不一样（旧记录、别的时区写的）也不提前、不推后。
func TestFreeEnd_DueCheckIgnoresStoredTimeZone(t *testing.T) {
	fake := newSchedFakeDownloader("qb1")
	m, db := newFreeEndMonitorWithFake(t, fake)
	m.pauseConfirmWait = time.Millisecond
	// 与本地时区不同的两种时区：到期的照样处理，没到的不提前暂停
	east := time.FixedZone("E", 12*3600)
	west := time.FixedZone("W", -5*3600)
	pushed := true
	future := time.Now().Add(2 * time.Hour).In(west)
	past := time.Now().Add(-time.Minute).In(east)
	notYet := models.TorrentInfo{
		SiteName: "s", TorrentID: "tz1", Title: "Ttz1", PauseOnFreeEnd: true, IsPushed: &pushed, IsFree: true,
		FreeLevel: "FREE", FreeValidity: "free_until", FreeEndTime: &future, DownloaderTaskID: "task-tz1", DownloaderName: "qb1",
	}
	due := models.TorrentInfo{
		SiteName: "s", TorrentID: "tz2", Title: "Ttz2", PauseOnFreeEnd: true, IsPushed: &pushed, IsFree: true,
		FreeLevel: "FREE", FreeValidity: "free_until", FreeEndTime: &past, DownloaderTaskID: "task-tz2", DownloaderName: "qb1",
	}
	require.NoError(t, db.DB.Create(&notYet).Error)
	require.NoError(t, db.DB.Create(&due).Error)
	fake.torrentByID["task-tz1"] = downloader.Torrent{ID: "task-tz1", Progress: 0.2, State: downloader.TorrentDownloading}
	fake.torrentByID["task-tz2"] = downloader.Torrent{ID: "task-tz2", Progress: 0.2, State: downloader.TorrentDownloading}

	m.checkAndProcessExpiredTorrents()
	require.Eventually(t, func() bool { return reload(t, m, due.ID).IsPausedBySystem }, 5*time.Second, 10*time.Millisecond)
	assert.False(t, reload(t, m, notYet.ID).IsPausedBySystem, "还有两小时，不提前暂停")
	assert.NotContains(t, fake.pausedIDs, "task-tz1")
	m.CancelTorrent(notYet.ID)
}

// 免费被取消（结束时间已清空、计划暂停改成现在）以后暂停一直失败：告警照样发，不因结束时间为空出错。
func TestFreeEnd_AlertWithoutFreeEndTime(t *testing.T) {
	fake := newSchedFakeDownloader("qb1")
	fake.pauseErr = errors.New("连接被拒绝")
	m, db := newFreeEndMonitorWithFake(t, fake)
	require.NoError(t, db.DB.AutoMigrate(&models.NotificationConf{}, &models.MonitorNotificationLog{}))
	require.NoError(t, db.DB.Create(&models.NotificationConf{Name: "tg", ChannelType: "telegram", Enabled: true}).Error)
	m.SetNotifier(NewMonitorNotifier(db.DB, MonitorSenderFunc(func(context.Context, uint, MonitorMessage) error { return nil }), nil, nil))
	pushed := true
	planned := time.Now().Add(-time.Second)
	row := models.TorrentInfo{
		SiteName: "s", TorrentID: "na1", Title: "Tna1", PauseOnFreeEnd: true, IsPushed: &pushed,
		FreeLevel: "NONE", FreeValidity: "not_free", PausePlannedAt: &planned, FreeEndFailures: 2,
		DownloaderTaskID: "task-na1", DownloaderName: "qb1",
	}
	require.NoError(t, db.DB.Create(&row).Error)
	fake.torrentByID["task-na1"] = downloader.Torrent{ID: "task-na1", Progress: 0.2, State: downloader.TorrentDownloading}

	require.NotPanics(t, func() { m.handleFreeEndedTorrent(row) })
	got := reload(t, m, row.ID)
	assert.Equal(t, 3, got.FreeEndFailures)
	assert.NotNil(t, got.FreeEndAlertedAt, "第 3 次失败发了告警")
	m.CancelTorrent(row.ID)
}

// 加入时间和推送标记在同一秒（标记写在确认下载器里没有以后、紧挨着加入）：算这一次加的。
// 免费结束时间不知道时，以前那一份留下的计划暂停时刻清掉，不会马上按它处理。
func TestFreeEnd_ReconcileSameSecondAndStalePlan(t *testing.T) {
	fake := newSchedFakeDownloader("qb1")
	m, db := newFreeEndMonitorWithFake(t, fake)
	ds := models.DownloaderSetting{Name: "qb1", Type: "qbittorrent", URL: "http://x", Enabled: true}
	require.NoError(t, db.DB.Create(&ds).Error)
	pendingAt := time.Now().Add(-3 * time.Minute)
	stalePlan := time.Now().Add(-47 * time.Hour)
	pausedAt := time.Now().Add(-48 * time.Hour)
	hash := "abcdef0123456789abcdef0123456789abcdef04"
	notPushed := false
	row := models.TorrentInfo{
		SiteName: "s", TorrentID: "p4", Title: "Tp4", PauseOnFreeEnd: true, IsPushed: &notPushed, TorrentHash: &hash,
		DownloaderID: &ds.ID, DownloaderName: "qb1", PushPendingAt: &pendingAt, PausePlannedAt: &stalePlan,
		IsPausedBySystem: true, PausedAt: &pausedAt, PauseReason: "免费期结束，自动删除（未完成）",
	}
	require.NoError(t, db.DB.Create(&row).Error)
	fake.torrents = []downloader.Torrent{{ID: hash, InfoHash: hash, State: downloader.TorrentPaused, DateAdded: pendingAt.Unix()}}

	m.reconcilePendingPushes()
	got := reload(t, m, row.ID)
	assert.False(t, got.IsPausedBySystem, "同一秒加入的算这一次加的")
	assert.Nil(t, got.PausePlannedAt, "免费结束时间不知道：以前的计划暂停时刻不再用")
	assert.False(t, m.pending(row.ID), "没有到期时刻，不登记")
	m.Stop()
}

// 对账找到的任务在推送标记以前就在下载器里（不是这一次加进去的）：它的计划暂停、失败次数与告警都不动，
// 免费结束时间读不出来（上一次推送没读到）时照旧按原来的计划暂停。
func TestFreeEnd_ReconcileKeepsPlanOfEarlierTorrent(t *testing.T) {
	fake := newSchedFakeDownloader("qb1")
	m, db := newFreeEndMonitorWithFake(t, fake)
	ds := models.DownloaderSetting{Name: "qb1", Type: "qbittorrent", URL: "http://x", Enabled: true}
	require.NoError(t, db.DB.Create(&ds).Error)
	pendingAt := time.Now().Add(-3 * time.Minute)
	plan := time.Now().Add(2 * time.Hour)
	alerted := time.Now().Add(-time.Hour)
	hash := "abcdef0123456789abcdef0123456789abcdef05"
	pushed := true
	row := models.TorrentInfo{
		SiteName: "s", TorrentID: "p5", Title: "Tp5", PauseOnFreeEnd: true, IsPushed: &pushed, TorrentHash: &hash,
		DownloaderID: &ds.ID, DownloaderName: "qb1", DownloaderTaskID: hash, PushPendingAt: &pendingAt,
		PausePlannedAt: &plan, FreeEndFailures: 2, FreeEndAlertedAt: &alerted,
	}
	require.NoError(t, db.DB.Create(&row).Error)
	fake.torrents = []downloader.Torrent{{ID: hash, InfoHash: hash, State: downloader.TorrentDownloading, DateAdded: pendingAt.Add(-time.Hour).Unix()}}

	m.reconcilePendingPushes()
	got := reload(t, m, row.ID)
	assert.Nil(t, got.PushPendingAt)
	require.NotNil(t, got.PausePlannedAt, "下载器里本来就有的那一份照旧按原来的计划暂停")
	assert.True(t, plan.Equal(*got.PausePlannedAt))
	assert.Equal(t, 2, got.FreeEndFailures)
	assert.NotNil(t, got.FreeEndAlertedAt)
	m.Stop()
}

// 对账找到的任务在推送标记以前就在下载器里、受到期监控、免费期已经过了：结束时间照旧（不按「这一次新加的」丢掉），
// 计划暂停按它排，免费结束以后不再接着下（#986 第 5 轮评审）。
func TestFreeEnd_ReconcileKeepsPastFreeEndOfEarlierTorrent(t *testing.T) {
	fake := newSchedFakeDownloader("qb1")
	m, db := newFreeEndMonitorWithFake(t, fake)
	t.Cleanup(m.Stop)
	ds := models.DownloaderSetting{Name: "qb1", Type: "qbittorrent", URL: "http://x", Enabled: true}
	require.NoError(t, db.DB.Create(&ds).Error)
	pendingAt := time.Now().Add(-3 * time.Minute)
	end := time.Now().Add(-2 * time.Hour).Truncate(time.Second)
	hash := "abcdef0123456789abcdef0123456789abcdef07"
	pushed := true
	row := models.TorrentInfo{
		SiteName: "s", TorrentID: "p7", Title: "Tp7", PauseOnFreeEnd: true, IsPushed: &pushed, TorrentHash: &hash,
		DownloaderID: &ds.ID, DownloaderName: "qb1", DownloaderTaskID: hash, PushPendingAt: &pendingAt,
		IsFree: true, FreeLevel: "free", FreeValidity: "free_until", FreeEndTime: &end,
	}
	require.NoError(t, db.DB.Create(&row).Error)
	fake.torrents = []downloader.Torrent{{ID: hash, InfoHash: hash, State: downloader.TorrentDownloading, DateAdded: pendingAt.Add(-time.Hour).Unix()}}

	m.reconcilePendingPushes()
	got := reload(t, m, row.ID)
	assert.Nil(t, got.PushPendingAt)
	assert.True(t, got.IsFree)
	require.NotNil(t, got.FreeEndTime, "下载器里本来就有的那一份：结束时间照旧")
	assert.True(t, end.Equal(*got.FreeEndTime))
	require.NotNil(t, got.PausePlannedAt, "按原来的结束时间排计划暂停")
	assert.WithinDuration(t, end.Add(-m.advanceDuration()), *got.PausePlannedAt, time.Second)
}

// 对账确认是这一次加的：免费结束时间不晚于推送标记的，是以前那一份的，按已经不免费记、不按它算计划暂停；
// 晚于推送标记的（推送时还在免费期里）照常按它算。
func TestFreeEnd_ReconcileDropsStaleFreeEnd(t *testing.T) {
	setup := func(t *testing.T, end time.Time) (*FreeEndMonitor, models.TorrentInfo) {
		fake := newSchedFakeDownloader("qb1")
		m, db := newFreeEndMonitorWithFake(t, fake)
		t.Cleanup(m.Stop)
		ds := models.DownloaderSetting{Name: "qb1", Type: "qbittorrent", URL: "http://x", Enabled: true}
		require.NoError(t, db.DB.Create(&ds).Error)
		pendingAt := time.Now().Add(-3 * time.Minute)
		hash := "abcdef0123456789abcdef0123456789abcdef06"
		notPushed := false
		row := models.TorrentInfo{
			SiteName: "s", TorrentID: "p6", Title: "Tp6", PauseOnFreeEnd: true, IsPushed: &notPushed, TorrentHash: &hash,
			DownloaderID: &ds.ID, DownloaderName: "qb1", PushPendingAt: &pendingAt,
			IsFree: true, FreeLevel: "free", FreeValidity: "free_until", FreeEndTime: &end,
		}
		require.NoError(t, db.DB.Create(&row).Error)
		fake.torrents = []downloader.Torrent{{ID: hash, InfoHash: hash, State: downloader.TorrentPaused, DateAdded: time.Now().Unix()}}
		m.reconcilePendingPushes()
		return m, reload(t, m, row.ID)
	}
	t.Run("以前那一份的", func(t *testing.T) {
		m, got := setup(t, time.Now().Add(-48*time.Hour))
		assert.False(t, got.IsFree)
		assert.Nil(t, got.FreeEndTime)
		assert.Equal(t, "not_free", got.FreeValidity)
		assert.Nil(t, got.PausePlannedAt, "不按以前那一份的结束时间马上暂停或删掉")
		assert.False(t, m.pending(got.ID))
	})
	t.Run("推送时还在免费期里", func(t *testing.T) {
		end := time.Now().Add(-time.Minute)
		m, got := setup(t, end)
		assert.True(t, got.IsFree)
		require.NotNil(t, got.FreeEndTime)
		require.NotNil(t, got.PausePlannedAt, "照常按这次的免费期处理")
		assert.WithinDuration(t, end.Add(-m.advanceDuration()), *got.PausePlannedAt, time.Second)
	})
}
