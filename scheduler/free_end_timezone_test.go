package scheduler

import (
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"go.uber.org/zap/zaptest/observer"

	"github.com/sunerpy/pt-tools/global"
	"github.com/sunerpy/pt-tools/models"
	"github.com/sunerpy/pt-tools/thirdpart/downloader"
)

// 到期任务会并发检查、暂停、回读同一台下载器。
type freeEndBatchDownloader struct {
	*schedFakeDownloader
	mu sync.Mutex
}

func (d *freeEndBatchDownloader) GetTorrent(id string) (downloader.Torrent, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.schedFakeDownloader.GetTorrent(id)
}

func (d *freeEndBatchDownloader) PauseTorrent(id string) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.schedFakeDownloader.PauseTorrent(id)
}

func freeEndZoneEnv(t *testing.T) (*FreeEndMonitor, *freeEndBatchDownloader, *observer.ObservedLogs) {
	t.Helper()
	prevDB := global.GlobalDB
	t.Cleanup(func() { global.GlobalDB = prevDB })
	db := setupTestDB(t).DB
	sqlDB, err := db.DB()
	require.NoError(t, err)
	sqlDB.SetMaxOpenConns(1)
	require.NoError(t, db.Create(&models.SettingsGlobal{FreeEndAdvanceMinutes: 5}).Error)
	core, logs := observer.New(zap.WarnLevel)
	prevLogger := global.GlobalLogger
	global.GlobalLogger = zap.New(core)
	t.Cleanup(func() { global.GlobalLogger = prevLogger })

	fake := &freeEndBatchDownloader{schedFakeDownloader: newSchedFakeDownloader("qb1")}
	dm := downloader.NewDownloaderManager()
	dm.RegisterFactory(downloader.DownloaderQBittorrent, func(_ downloader.DownloaderConfig, _ string) (downloader.Downloader, error) {
		return fake, nil
	})
	require.NoError(t, dm.RegisterConfig(fake.name, downloader.NewGenericConfig(downloader.DownloaderQBittorrent, "http://localhost:8080", "u", "p", true), true))
	_, err = dm.GetDownloader(fake.name)
	require.NoError(t, err)
	m := NewFreeEndMonitor(db, dm)
	m.pauseConfirmWait = time.Millisecond
	t.Cleanup(func() {
		m.cancel()
		for _, id := range m.pendingTaskIDs() {
			m.CancelTorrent(id)
		}
		m.wg.Wait()
	})
	return m, fake, logs
}

// #1062：第一条已经到期，后面 13 条在北京时间看似已过期，但无时区的时间在库里按 UTC 读取。
// 启动和巡检都要继续处理同时到期的其他任务；不能把无时区的记录擅自提前八小时暂停或删除。
func TestFreeEndMonitor_MixedTimeZones(t *testing.T) {
	for _, path := range []string{"startup", "sweep"} {
		t.Run(path, func(t *testing.T) {
			m, fake, logs := freeEndZoneEnv(t)
			now := time.Now().In(time.FixedZone("CST", 8*60*60)).Truncate(time.Second)
			var paused []string
			var pending []uint
			add := func(id, raw string, end time.Time) {
				row := monitoredRow(t, m, id, end)
				require.NoError(t, m.db.Model(&row).UpdateColumn("free_end_time", raw).Error)
				actual := pauseDeadline(reload(t, m, row.ID), 5*time.Minute)
				require.True(t, actual.Equal(end.Add(-5*time.Minute)), "%s: %s", raw, actual)
				fake.torrentByID[row.DownloaderTaskID] = downloader.Torrent{
					ID: row.DownloaderTaskID, Progress: 0.3, State: downloader.TorrentDownloading,
				}
				if end.Add(-5 * time.Minute).Before(now) {
					paused = append(paused, row.DownloaderTaskID)
				} else {
					pending = append(pending, row.ID)
				}
			}
			first := now.Add(-14 * time.Hour)
			add("private-first", first.Format(time.DateTime), first.Add(8*time.Hour))
			for i := range 13 {
				wall := now.Add(-4*time.Hour + time.Duration(i)*15*time.Minute)
				add(fmt.Sprintf("private%d", i), wall.Format(time.DateTime), wall.Add(8*time.Hour))
				add(fmt.Sprintf("local%d", i), wall.Format("2006-01-02 15:04:05-07:00"), wall)
			}
			add("utc", first.UTC().Format(time.RFC3339), first)
			soon := now.Add(4 * time.Minute)
			add("within-advance", soon.Format(time.RFC3339), soon)
			if path == "startup" {
				require.NoError(t, m.loadPendingTasksFromDB())
			} else {
				m.checkAndProcessExpiredTorrents()
			}
			m.wg.Wait()
			require.ElementsMatch(t, paused, fake.pausedIDs)
			require.ElementsMatch(t, pending, m.pendingTaskIDs())
			var recorded []string
			require.NoError(t, m.db.Model(&models.TorrentInfo{}).Where("is_paused_by_system = ?", true).Pluck("downloader_task_id", &recorded).Error)
			require.ElementsMatch(t, paused, recorded)
			for _, id := range pending {
				require.False(t, reload(t, m, id).IsPausedBySystem)
			}
			require.Len(t, logs.All(), 1)
			warn := logs.All()[0].Message
			require.Contains(t, warn, "free_end_time")
			require.Contains(t, warn, "UTC")
			require.Contains(t, warn, "批量等免费")
			require.NotContains(t, warn, "private")
			m.checkAndProcessExpiredTorrents()
			m.wg.Wait()
			require.Len(t, logs.All(), 1, "不重复告警")
			require.ElementsMatch(t, paused, fake.pausedIDs)
		})
	}
}

func TestFreeEndMonitor_ZoneWarningScope(t *testing.T) {
	m, _, logs := freeEndZoneEnv(t)
	future := time.Now().UTC().Add(24 * time.Hour).Truncate(time.Second)
	for i, raw := range []string{
		future.Format(time.RFC3339),
		future.In(time.FixedZone("west", -5*60*60)).Format(time.RFC3339),
		future.Format("2006-01-02 15:04:05+00:00"),
	} {
		row := monitoredRow(t, m, fmt.Sprint(i), future)
		require.NoError(t, m.db.Model(&row).UpdateColumn("free_end_time", raw).Error)
	}
	off := monitoredRow(t, m, "off", future)
	require.NoError(t, m.db.Model(&off).UpdateColumns(map[string]any{
		"pause_on_free_end": false, "free_end_time": future.Format(time.DateTime),
	}).Error)
	require.NoError(t, m.loadPendingTasksFromDB())
	require.Empty(t, logs.All())

	// 启动以后补进来的计划暂停时间也要诊断，不泄露标题、任务编号或原始记录。
	row := monitoredRow(t, m, "secret", future)
	raw := future.Add(-time.Hour).Format("2006-01-02T15:04:05.000")
	require.NoError(t, m.db.Model(&row).UpdateColumn("pause_planned_at", raw).Error)
	m.checkAndProcessExpiredTorrents()
	require.True(t, m.pending(row.ID))
	require.Len(t, logs.All(), 1)
	warn := logs.All()[0].Message
	require.Contains(t, warn, "pause_planned_at")
	require.NotContains(t, warn, "secret")
	var stored string
	require.NoError(t, m.db.Raw("SELECT CAST(pause_planned_at AS TEXT) FROM torrent_infos WHERE id = ?", row.ID).Scan(&stored).Error)
	require.Equal(t, raw, stored)

	m.CancelTorrent(row.ID)
	m.checkAndProcessExpiredTorrents()
	require.Len(t, logs.All(), 1)
	m.zoneWarnedAt = time.Now().Add(-time.Hour)
	m.CancelTorrent(row.ID)
	m.checkAndProcessExpiredTorrents()
	require.Len(t, logs.All(), 2)
}
