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
