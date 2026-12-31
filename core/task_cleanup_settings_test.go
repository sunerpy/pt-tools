package core

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/sunerpy/pt-tools/models"
)

func TestTaskCleanupSettings_DefaultsAndRoundTrip(t *testing.T) {
	db, err := OpenTestDB(t)
	require.NoError(t, err)
	store := NewConfigStore(db)

	got, err := store.TaskCleanupSettings()
	require.NoError(t, err)
	assert.Equal(t, models.DefaultTaskRecordRetentionDays, got.RetentionDays, "还没有全局设置行时按默认的 30 天")
	assert.ErrorContains(t, store.SaveTaskCleanupSettings(TaskCleanupSettings{RetentionDays: 7}), "请先保存一次全局设置")

	require.NoError(t, store.SaveGlobalSettings(models.SettingsGlobal{DownloadDir: t.TempDir(), DefaultIntervalMinutes: 10}))
	got, err = store.TaskCleanupSettings()
	require.NoError(t, err)
	assert.Equal(t, models.DefaultTaskRecordRetentionDays, got.RetentionDays, "新建的全局设置行用列的默认值")

	require.NoError(t, store.SaveTaskCleanupSettings(TaskCleanupSettings{RetentionDays: 0}))
	got, err = store.TaskCleanupSettings()
	require.NoError(t, err)
	assert.Zero(t, got.RetentionDays, "0 是关掉自动清理，要存得下")

	require.NoError(t, store.SaveTaskCleanupSettings(TaskCleanupSettings{RetentionDays: 90}))
	// 保存全局设置不会改动这一列
	require.NoError(t, store.SaveGlobalSettings(models.SettingsGlobal{DownloadDir: t.TempDir(), DefaultIntervalMinutes: 15}))
	got, err = store.TaskCleanupSettings()
	require.NoError(t, err)
	assert.Equal(t, 90, got.RetentionDays)

	gl, err := store.GetGlobalOnly()
	require.NoError(t, err)
	assert.EqualValues(t, 15, gl.DefaultIntervalMinutes, "保存保留天数只写这一列")
}

func TestTaskCleanupSettings_RejectsOutOfRange(t *testing.T) {
	db, err := OpenTestDB(t)
	require.NoError(t, err)
	store := NewConfigStore(db)
	require.NoError(t, store.SaveGlobalSettings(models.SettingsGlobal{DownloadDir: t.TempDir(), DefaultIntervalMinutes: 10}))

	for _, days := range []int{-1, models.MaxTaskRecordRetentionDays + 1} {
		require.ErrorIs(t, store.SaveTaskCleanupSettings(TaskCleanupSettings{RetentionDays: days}), ErrTaskCleanupDays, days)
	}
	require.NoError(t, store.SaveTaskCleanupSettings(TaskCleanupSettings{RetentionDays: models.MaxTaskRecordRetentionDays}))

	// 库里是超出范围的值（手改过）时按边界读出
	require.NoError(t, store.db.DB.Model(&models.SettingsGlobal{}).Where("1 = 1").Update("task_record_retention_days", -5).Error)
	got, err := store.TaskCleanupSettings()
	require.NoError(t, err)
	assert.Zero(t, got.RetentionDays)
}
