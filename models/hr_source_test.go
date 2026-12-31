package models

import (
	"path/filepath"
	"testing"

	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

// 从只有合并结果的旧表升级，原始标记必须保持未知，不按今天的站点定义回填。
func TestHRSourceUpgrade(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(filepath.Join(t.TempDir(), "v18.db")), &gorm.Config{})
	require.NoError(t, err)
	t.Cleanup(func() { closeTestGorm(db) })
	tables := []any{&SiteSetting{}, &TorrentInfo{}, &TorrentInfoArchive{}, &BrushTorrent{}, &FreeWatch{}, &MediaSubscriptionTorrent{}}
	require.NoError(t, db.AutoMigrate(tables...))
	require.NoError(t, db.Create(&SiteSetting{Name: "btschool", AuthMethod: "cookie"}).Error)
	require.NoError(t, db.Exec("ALTER TABLE site_settings DROP COLUMN hr_mark_only").Error)
	for _, table := range []string{"torrent_infos", "torrent_info_archives"} {
		require.NoError(t, db.Exec("DROP INDEX idx_"+table+"_hash_lower").Error)
		require.NoError(t, db.Exec("ALTER TABLE "+table+" DROP COLUMN hr_site").Error)
		require.NoError(t, db.Exec("ALTER TABLE "+table+" DROP COLUMN hr_marked").Error)
		require.NoError(t, db.Exec("INSERT INTO "+table+" (site_name,torrent_id,has_hr,hr_unverified) VALUES ('btschool','1',1,0),('ourbits','2',0,1)").Error)
	}
	for range 2 {
		require.NoError(t, db.AutoMigrate(tables...))
		var site SiteSetting
		require.NoError(t, db.First(&site).Error)
		require.False(t, site.HRMarkOnly)
		for _, table := range []string{"torrent_infos", "torrent_info_archives"} {
			require.True(t, db.Migrator().HasIndex(table, "idx_"+table+"_hash_lower"))
			var rows []struct {
				HRSource
				HasHR, HRUnverified bool
			}
			require.NoError(t, db.Table(table).Order("id").Find(&rows).Error)
			require.Len(t, rows, 2)
			require.True(t, rows[0].HasHR)
			require.True(t, rows[1].HRUnverified)
			for _, r := range rows {
				require.Nil(t, r.HRMarked)
			}
		}
	}
}
