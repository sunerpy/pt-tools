package scheduler

import (
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/sunerpy/pt-tools/core"
	"github.com/sunerpy/pt-tools/internal/taskrecord"
	"github.com/sunerpy/pt-tools/models"
	"github.com/sunerpy/pt-tools/thirdpart/downloader"
)

// agedRecord 建一条任务记录，入库与更新时间改成 at（UpdateColumns 不会把更新时间改回现在）。
func agedRecord(t *testing.T, db *models.TorrentDB, ti models.TorrentInfo, at time.Time) models.TorrentInfo {
	t.Helper()
	require.NoError(t, db.DB.Create(&ti).Error)
	require.NoError(t, db.DB.Model(&models.TorrentInfo{}).Where("id = ?", ti.ID).
		UpdateColumns(map[string]any{"created_at": at, "updated_at": at}).Error)
	return ti
}

func recordExists(t *testing.T, db *models.TorrentDB, model any, id uint) bool {
	t.Helper()
	var n int64
	require.NoError(t, db.DB.Model(model).Where("id = ?", id).Count(&n).Error)
	return n == 1
}

func newCleanupMonitor(t *testing.T, fake *schedFakeDownloader) (*FreeEndMonitor, *models.TorrentDB) {
	t.Helper()
	m, db := newFreeEndMonitorWithFake(t, fake)
	require.NoError(t, db.DB.Create(&models.SettingsGlobal{DownloadDir: t.TempDir()}).Error)
	require.NoError(t, db.DB.Create(&models.DownloaderSetting{
		Name: fake.name, Type: "qbittorrent", URL: "http://localhost:8080", Enabled: true,
	}).Error)
	return m, db
}

// 自动清理按全局设置的保留天数（新建的全局设置是 30 天）：没推送过的、种子已经不在下载器里的旧记录删掉，任务列表与归档都清；
// 还在下载器里的、最近有变动的留着；删掉的记录还排着的免费结束计时一并取消。
func TestCleanTaskRecords_UsesRetentionAndDownloaders(t *testing.T) {
	fake := newSchedFakeDownloader("qb1")
	fake.torrents = []downloader.Torrent{{ID: "keephash", InfoHash: "keephash"}}
	m, db := newCleanupMonitor(t, fake)
	pushed := true
	old := time.Now().AddDate(0, 0, -40)

	unpushed := agedRecord(t, db, models.TorrentInfo{SiteName: "s", TorrentID: "1", Title: "旧的没推送"}, old)
	seeding := agedRecord(t, db, models.TorrentInfo{
		SiteName: "s", TorrentID: "2", Title: "还在做种", IsPushed: &pushed, TorrentHash: strPtr("keephash"), DownloaderName: "qb1",
	}, old)
	gone := agedRecord(t, db, models.TorrentInfo{
		SiteName: "s", TorrentID: "3", Title: "种子已删", IsPushed: &pushed, TorrentHash: strPtr("gonehash"), DownloaderName: "qb1",
		DownloaderTaskID: "gonehash",
	}, old)
	recent := agedRecord(t, db, models.TorrentInfo{SiteName: "s", TorrentID: "4", Title: "新的"}, time.Now().AddDate(0, 0, -3))
	arch := models.TorrentInfoArchive{SiteName: "s", TorrentID: "5", IsSkipped: true, OriginalCreatedAt: old, OriginalUpdatedAt: old}
	require.NoError(t, db.DB.Create(&arch).Error)

	m.mu.Lock()
	m.pendingTasks[gone.ID] = &monitorTask{torrentID: gone.ID, timer: time.NewTimer(time.Hour)}
	m.mu.Unlock()

	prev := taskrecord.LastAutoRun()
	t.Cleanup(func() { taskrecord.SetLastAutoRun(prev) })
	before := time.Now()
	m.cleanTaskRecords()

	last := taskrecord.LastAutoRun()
	require.NotNil(t, last, "网页上要写明上次自动清理的结果")
	assert.False(t, last.At.Before(before))
	assert.Equal(t, 30, last.OlderThanDays)
	assert.Equal(t, taskrecord.Counts{Unpushed: 1, Gone: 1}, last.Active)
	assert.Equal(t, taskrecord.Counts{Unpushed: 1}, last.Archive)
	assert.Equal(t, 3, last.Deleted)
	assert.Equal(t, 1, last.KeptTotal)
	assert.Empty(t, last.Error)

	assert.False(t, recordExists(t, db, &models.TorrentInfo{}, unpushed.ID))
	assert.False(t, recordExists(t, db, &models.TorrentInfo{}, gone.ID))
	assert.True(t, recordExists(t, db, &models.TorrentInfo{}, seeding.ID), "种子还在下载器里")
	assert.True(t, recordExists(t, db, &models.TorrentInfo{}, recent.ID), "没到保留天数")
	assert.False(t, recordExists(t, db, &models.TorrentInfoArchive{}, arch.ID), "归档也清")
	m.mu.Lock()
	_, scheduled := m.pendingTasks[gone.ID]
	m.mu.Unlock()
	assert.False(t, scheduled, "删掉的记录不再排免费结束计时")
}

// 保留天数为 0 时不清理。
func TestCleanTaskRecords_ZeroRetentionDisables(t *testing.T) {
	m, db := newCleanupMonitor(t, newSchedFakeDownloader("qb1"))
	require.NoError(t, core.NewConfigStore(db).SaveTaskCleanupSettings(core.TaskCleanupSettings{RetentionDays: 0}))
	r := agedRecord(t, db, models.TorrentInfo{SiteName: "s", TorrentID: "1"}, time.Now().AddDate(0, 0, -400))

	m.cleanTaskRecords()

	assert.True(t, recordExists(t, db, &models.TorrentInfo{}, r.ID))
}

// 下载器读不出种子列表时，已推送的记录这次都留着（种子可能还在那台下载器里），没推送过的照删。
func TestCleanTaskRecords_DownloaderDownKeepsPushed(t *testing.T) {
	fake := newSchedFakeDownloader("qb1")
	fake.getAllErr = errors.New("connection refused")
	m, db := newCleanupMonitor(t, fake)
	pushed := true
	old := time.Now().AddDate(0, 0, -40)
	unpushed := agedRecord(t, db, models.TorrentInfo{SiteName: "s", TorrentID: "1"}, old)
	gone := agedRecord(t, db, models.TorrentInfo{SiteName: "s", TorrentID: "2", IsPushed: &pushed, TorrentHash: strPtr("x")}, old)

	m.cleanTaskRecords()

	assert.False(t, recordExists(t, db, &models.TorrentInfo{}, unpushed.ID))
	assert.True(t, recordExists(t, db, &models.TorrentInfo{}, gone.ID))
}
