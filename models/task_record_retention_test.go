package models

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// 新装的库：全局设置的任务记录保留天数是默认的 30 天，任务表按入库时间与推送时间有索引。
func TestNewDB_TaskRecordRetentionDefaultAndIndexes(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	tdb, err := NewDB(zapNopGormLogger())
	require.NoError(t, err)
	t.Cleanup(func() { closeTestGorm(tdb.DB) })

	var gs SettingsGlobal
	require.NoError(t, tdb.DB.First(&gs).Error)
	assert.Equal(t, DefaultTaskRecordRetentionDays, gs.TaskRecordRetentionDays)
	assert.True(t, tdb.DB.Migrator().HasIndex(&TorrentInfo{}, "idx_torrent_infos_created_at"))
	assert.True(t, tdb.DB.Migrator().HasIndex(&TorrentInfo{}, "idx_torrent_infos_push_time"))
}

// 上一版的库：启动时 AutoMigrate 加上保留天数这一列（已有的全局设置行是 30，默认开启）和两个索引，别的设置不变。
// 不需要编号迁移：列是只增的，索引不改数据。
func TestNewDB_UpgradeAddsTaskRecordRetentionAndIndexes(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	tdb, err := NewDB(zapNopGormLogger())
	require.NoError(t, err)
	m := tdb.DB.Migrator()
	require.NoError(t, m.DropColumn(&SettingsGlobal{}, "task_record_retention_days"), "模拟上一版没有这一列")
	require.NoError(t, m.DropIndex(&TorrentInfo{}, "idx_torrent_infos_created_at"))
	require.NoError(t, m.DropIndex(&TorrentInfo{}, "idx_torrent_infos_push_time"))
	require.NoError(t, tdb.DB.Model(&SettingsGlobal{}).Where("1 = 1").Update("retain_hours", 48).Error)
	require.NoError(t, tdb.DB.Create(&TorrentInfo{SiteName: "s", TorrentID: "old", Title: "旧记录"}).Error)
	closeTestGorm(tdb.DB)

	tdb, err = NewDB(zapNopGormLogger())
	require.NoError(t, err)
	t.Cleanup(func() { closeTestGorm(tdb.DB) })
	m = tdb.DB.Migrator()
	require.True(t, m.HasColumn(&SettingsGlobal{}, "task_record_retention_days"))
	var gs SettingsGlobal
	require.NoError(t, tdb.DB.First(&gs).Error)
	assert.Equal(t, DefaultTaskRecordRetentionDays, gs.TaskRecordRetentionDays, "已有的安装默认开启，保留 30 天")
	assert.Equal(t, 48, gs.RetainHours, "别的设置不变")
	assert.True(t, m.HasIndex(&TorrentInfo{}, "idx_torrent_infos_created_at"))
	assert.True(t, m.HasIndex(&TorrentInfo{}, "idx_torrent_infos_push_time"))
	got, err := tdb.GetTorrentBySiteAndID("s", "old")
	require.NoError(t, err)
	require.NotNil(t, got)
	assert.Equal(t, "旧记录", got.Title)
}
