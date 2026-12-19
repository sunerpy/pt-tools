package models

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var ratioGuardSettingColumns = []string{
	"ratio_guard_enabled", "ratio_guard_billable_enabled", "ratio_guard_billable_gib", "ratio_guard_ratio_drop_enabled",
	"ratio_guard_ratio_drop_pct", "ratio_guard_window_h", "ratio_guard_interval_min", "ratio_guard_channel_ids",
}

func assertRatioGuardDefaults(t *testing.T, gs SettingsGlobal) {
	t.Helper()
	assert.True(t, gs.RatioGuardEnabled, "默认开启")
	assert.True(t, gs.RatioGuardBillableEnabled)
	assert.InDelta(t, 50.0, gs.RatioGuardBillableGiB, 1e-9)
	assert.True(t, gs.RatioGuardRatioDropEnabled)
	assert.InDelta(t, 15.0, gs.RatioGuardRatioDropPct, 1e-9)
	assert.Equal(t, 24, gs.RatioGuardWindowH)
	assert.Equal(t, 60, gs.RatioGuardIntervalMin)
	assert.Equal(t, "[]", gs.RatioGuardChannelIDs)
}

// 新装的库：分享率保护的五张表都在（表名与唯一索引按设计），全局设置里保护默认开启、默认阈值。
func TestNewDB_RatioGuardTablesAndDefaults(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	tdb, err := NewDB(zapNopGormLogger())
	require.NoError(t, err)
	t.Cleanup(func() { closeTestGorm(tdb.DB) })
	m := tdb.DB.Migrator()
	for _, table := range []string{"ratio_guard_states", "ratio_guard_samples", "ratio_guard_torrent_marks", "ratio_guard_cum", "ratio_guard_paused"} {
		assert.True(t, m.HasTable(table), table)
	}
	assert.True(t, m.HasIndex(&RatioGuardTorrentMark{}, "idx_ratio_guard_mark"))
	assert.True(t, m.HasIndex(&RatioGuardPaused{}, "idx_ratio_guard_paused"))
	assert.True(t, m.HasIndex(&RatioGuardSample{}, "idx_ratio_guard_sample_site_at"))

	var gs SettingsGlobal
	require.NoError(t, tdb.DB.First(&gs).Error)
	assertRatioGuardDefaults(t, gs)

	// (downloader_id, info_hash) 唯一
	require.NoError(t, tdb.DB.Create(&RatioGuardTorrentMark{DownloaderID: 1, InfoHash: "aa"}).Error)
	assert.Error(t, tdb.DB.Create(&RatioGuardTorrentMark{DownloaderID: 1, InfoHash: "aa"}).Error)
	require.NoError(t, tdb.DB.Create(&RatioGuardTorrentMark{DownloaderID: 2, InfoHash: "aa"}).Error)
}

// 上一版的库：启动时 AutoMigrate 建五张新表、全局设置加上保护的几列（已有的安装默认开启）、站点设置加上单站开关
// （默认不关），别的设置与数据不变。只加不改，不需要编号迁移。
func TestNewDB_UpgradeAddsRatioGuard(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	tdb, err := NewDB(zapNopGormLogger())
	require.NoError(t, err)
	m := tdb.DB.Migrator()
	for _, tbl := range []any{&RatioGuardState{}, &RatioGuardSample{}, &RatioGuardTorrentMark{}, &RatioGuardCum{}, &RatioGuardPaused{}} {
		require.NoError(t, m.DropTable(tbl), "模拟上一版没有这些表")
	}
	for _, col := range ratioGuardSettingColumns {
		require.NoError(t, m.DropColumn(&SettingsGlobal{}, col))
	}
	require.NoError(t, m.DropColumn(&SiteSetting{}, "ratio_guard_disabled"))
	require.NoError(t, tdb.DB.Model(&SettingsGlobal{}).Where("1 = 1").Update("retain_hours", 48).Error)
	require.NoError(t, tdb.DB.Omit("RatioGuardDisabled").Create(&SiteSetting{Name: "hdsky", AuthMethod: "cookie", Enabled: true, UploadLimitKBs: 512}).Error)
	require.NoError(t, tdb.DB.Create(&TorrentInfo{SiteName: "hdsky", TorrentID: "1", Title: "旧记录"}).Error)
	closeTestGorm(tdb.DB)

	tdb, err = NewDB(zapNopGormLogger())
	require.NoError(t, err)
	t.Cleanup(func() { closeTestGorm(tdb.DB) })
	m = tdb.DB.Migrator()
	for _, table := range []string{"ratio_guard_states", "ratio_guard_samples", "ratio_guard_torrent_marks", "ratio_guard_cum", "ratio_guard_paused"} {
		assert.True(t, m.HasTable(table), table)
	}
	var gs SettingsGlobal
	require.NoError(t, tdb.DB.First(&gs).Error)
	assertRatioGuardDefaults(t, gs)
	assert.Equal(t, 48, gs.RetainHours, "别的设置不变")
	var site SiteSetting
	require.NoError(t, tdb.DB.Where("name = ?", "hdsky").First(&site).Error)
	assert.False(t, site.RatioGuardDisabled, "已有的站点默认不关保护")
	assert.Equal(t, 512, site.UploadLimitKBs)
	got, err := tdb.GetTorrentBySiteAndID("hdsky", "1")
	require.NoError(t, err)
	require.NotNil(t, got)
	assert.Equal(t, "旧记录", got.Title)
}
