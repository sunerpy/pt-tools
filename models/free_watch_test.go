package models

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// 升级（#935）：AutoMigrate 给已有的等免费表加上 source（带索引）与 known_hash 两列，旧行两列都是空串，别的列不变；
// P2 再加不再等的原因、最近的优惠、第一次免费与看到免费的时间几列和设置、用量两张表
func TestFreeWatch_UpgradeAddsSourceAndKnownHash(t *testing.T) {
	db := newMemDB(t)
	type oldFreeWatch struct {
		ID           uint      `gorm:"primaryKey"`
		SiteName     string    `gorm:"size:64;not null;index:idx_free_watch_torrent"`
		TorrentID    string    `gorm:"size:128;not null;index:idx_free_watch_torrent"`
		Title        string    `gorm:"size:512;not null;default:''"`
		DownloaderID uint      `gorm:"not null;default:0"`
		Status       string    `gorm:"size:16;not null;default:'';index"`
		ExpiresAt    time.Time `gorm:"not null"`
		InfoHash     string    `gorm:"size:64;not null;default:''"`
		Message      string    `gorm:"size:1024;not null;default:''"`
		CreatedAt    time.Time
		UpdatedAt    time.Time
	}
	require.NoError(t, db.Table("free_watches").AutoMigrate(&oldFreeWatch{}))
	require.NoError(t, db.Table("free_watches").Create(&oldFreeWatch{
		SiteName: "hdtime", TorrentID: "42", Title: "Fake.Movie", DownloaderID: 3, Status: FreeWatchWatching,
		ExpiresAt: time.Now().UTC().Add(time.Hour), Message: "等第一次检查",
	}).Error)
	require.False(t, db.Migrator().HasColumn(&FreeWatch{}, "source"))

	require.NoError(t, db.AutoMigrate(&FreeWatch{}, &FreeWatchSetting{}, &FreeWatchUsage{}))
	assert.True(t, db.Migrator().HasColumn(&FreeWatch{}, "source"))
	assert.True(t, db.Migrator().HasColumn(&FreeWatch{}, "known_hash"))
	assert.True(t, db.Migrator().HasIndex(&FreeWatch{}, "idx_free_watches_source"))
	// #935 P2 的列与两张表
	for _, col := range []string{"end_reason", "last_discount", "last_discount_end_at", "first_free_at", "free_hint_at"} {
		assert.True(t, db.Migrator().HasColumn(&FreeWatch{}, col), col)
	}
	assert.True(t, db.Migrator().HasTable(&FreeWatchSetting{}))
	assert.True(t, db.Migrator().HasTable(&FreeWatchUsage{}))
	var rows []FreeWatch
	require.NoError(t, db.Find(&rows).Error)
	require.Len(t, rows, 1)
	assert.Empty(t, rows[0].Source, "以前的记录没有来源，按 manual 算")
	assert.Empty(t, rows[0].KnownHash)
	assert.Equal(t, "42", rows[0].TorrentID)
	assert.Equal(t, uint(3), rows[0].DownloaderID)
	assert.Equal(t, FreeWatchWatching, rows[0].Status)
	assert.Empty(t, rows[0].EndReason)
	assert.Nil(t, rows[0].FirstFreeAt)
}
