package scheduler

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	"github.com/sunerpy/pt-tools/global"
	"github.com/sunerpy/pt-tools/models"
)

// v1.5.0 通过网页推送的 OurBits，即使种子带 H&R，记录里的 has_hr 也可能为假。
func TestOurBitsLegacyHRCleanupPreview(t *testing.T) {
	prevDB := global.GlobalDB
	t.Cleanup(func() { global.GlobalDB = prevDB })
	fake := newSchedFakeDownloader("qb1")
	cm := newCleanupMonitorWithFake(t, fake)
	db := cm.db
	sm := models.NewSchemaManager(db, "test")
	require.NoError(t, sm.EnsureSchemaVersionTable())
	require.NoError(t, sm.RecordVersion(17, "v1.5.0"))
	pushed := true
	live, archived, fresh := "live", "archived", "fresh"
	require.NoError(t, db.Create(&models.TorrentInfo{
		SiteName: "ourbits", TorrentID: "11", TorrentHash: &live, IsPushed: &pushed, DownloadSource: "manual_push",
		DownloaderName: fake.name, IsCompleted: true, CreatedAt: time.Now().AddDate(0, 0, -90),
	}).Error)
	require.NoError(t, db.Create(&models.TorrentInfoArchive{
		SiteName: "OurBits", TorrentID: "12", TorrentHash: &archived, IsPushed: &pushed, DownloadSource: "manual_push", DownloaderName: fake.name,
	}).Error)
	require.NoError(t, sm.RunMigrations())
	require.NoError(t, db.Create(&models.TorrentInfo{
		SiteName: "ourbits", TorrentID: "13", TorrentHash: &fresh, IsPushed: &pushed, DownloadSource: "manual_push", DownloaderName: fake.name,
	}).Error)
	require.NoError(t, sm.RunMigrations())
	cfg := baseCfg()
	cfg.CleanupScope, cfg.CleanupMaxSeedTimeH = "database", 12
	for _, hash := range []string{live, archived, fresh} {
		fake.torrents = append(fake.torrents, seedingTorrent(hash, hash, hash, 36, 1))
	}
	check := func() {
		t.Helper()
		got := cm.Preview(t.Context(), cfg)
		require.Len(t, got, 1)
		r := got[0]
		assert.Equal(t, 3, r.Managed)
		require.Len(t, r.Items, 1, "只有升级后明确无标记的可删")
		assert.Equal(t, fresh, r.Items[0].InfoHash)
		require.Len(t, r.ProtectedItems, 2)
		for _, it := range r.ProtectedItems {
			assert.Contains(t, it.Reasons[0], "待核实")
		}
		assert.Empty(t, fake.removedBatch)
	}
	check()
	m := newTestFreeEndMonitor(t, db, nil)
	defer m.Stop()
	m.archiveOldTorrents()
	var count int64
	require.NoError(t, db.Model(&models.TorrentInfoArchive{}).Where("torrent_hash = ?", live).Count(&count).Error)
	require.EqualValues(t, 1, count)
	check()
}

// 归档先取候选再逐条移动。读过候选以后用户补上的保护不能被旧快照覆盖。
func TestOurBitsLegacyHRArchiveRace(t *testing.T) {
	prev := global.GlobalDB
	t.Cleanup(func() { global.GlobalDB = prev })
	db := setupTestDB(t).DB
	hash := "archive-race"
	row := models.TorrentInfo{
		SiteName: "ourbits", TorrentID: "44", TorrentHash: &hash, IsCompleted: true, CreatedAt: time.Now().AddDate(0, 0, -90),
	}
	require.NoError(t, db.Create(&row).Error)
	var updated bool
	require.NoError(t, db.Callback().Query().After("gorm:query").Register("test:verify_hr", func(tx *gorm.DB) {
		if !updated && tx.Statement.Table == "torrent_infos" {
			updated = true
			require.NoError(t, db.Model(&row).UpdateColumn("has_hr", true).Error)
		}
	}))
	m := newTestFreeEndMonitor(t, db, nil)
	defer m.Stop()
	m.archiveOldTorrents()
	require.True(t, updated)
	hr, err := loadHRInfo(db)
	require.NoError(t, err)
	assert.True(t, hr[hash].HasHR)
}
