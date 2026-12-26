package models

import (
	"path/filepath"
	"testing"

	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func TestOurBitsLegacyHRMigration(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(filepath.Join(t.TempDir(), "v17.db")), &gorm.Config{})
	require.NoError(t, err)
	t.Cleanup(func() { closeTestGorm(db) })
	sm := NewSchemaManager(db, "test")
	require.NoError(t, db.AutoMigrate(&SchemaVersion{}, &TorrentInfo{}, &TorrentInfoArchive{}))
	require.NoError(t, sm.RecordVersion(17, "v1.5.0"))
	for _, table := range []string{"torrent_infos", "torrent_info_archives"} {
		if db.Migrator().HasColumn(table, "hr_unverified") {
			require.NoError(t, db.Exec("ALTER TABLE "+table+" DROP COLUMN hr_unverified").Error)
		}
		require.NoError(t, db.Exec("INSERT INTO "+table+" (site_name, torrent_id, torrent_hash, is_pushed, has_hr) VALUES "+
			"('ourbits', 'a', 'aa', 1, 0), ('ourbits', 'b', 'bb', 1, 1), ('other', 'c', 'cc', 1, 0), ('ourbits', 'd', '', 0, 0)").Error)
	}
	require.NoError(t, sm.RunMigrations())
	v, err := sm.GetCurrentVersion()
	require.NoError(t, err)
	require.GreaterOrEqual(t, v, 18)
	for _, table := range []string{"torrent_infos", "torrent_info_archives"} {
		var ids []string
		require.NoError(t, db.Table(table).Where("hr_unverified = 1").Pluck("torrent_id", &ids).Error)
		assert.Equal(t, []string{"a"}, ids)
		require.NoError(t, db.Table(table).Where("torrent_id = 'a'").UpdateColumn("hr_unverified", false).Error)
	}
	require.NoError(t, sm.RunMigrations())
	for _, table := range []string{"torrent_infos", "torrent_info_archives"} {
		var n int64
		require.NoError(t, db.Table(table).Where("hr_unverified = 1").Count(&n).Error)
		assert.Zero(t, n, "已经核实的不能在下次启动时重新保护")
	}
}
