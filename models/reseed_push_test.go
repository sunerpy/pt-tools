package models

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// 推送前辅种（#933）只加列、靠 AutoMigrate：旧表（现在的表去掉这几列）升级以后有这些列，旧行的值是零值
// （没开、IYUU 的记录、转移或 IYUU 的任务）。
func TestReseedPush_UpgradeAddsColumns(t *testing.T) {
	db := newMemDB(t)
	added := []struct {
		model any
		cols  []string
	}{
		{&ReseedSetting{}, []string{"push_enabled", "push_sources", "push_downloader_ids", "push_incomplete", "excluded_paths"}},
		{&ReseedRecord{}, []string{"origin", "wait_until"}},
		{&TorrentTransferJob{}, []string{"origin"}},
	}
	require.NoError(t, db.AutoMigrate(&ReseedSetting{}, &ReseedRecord{}, &TorrentTransferJob{}))
	for _, c := range added {
		for _, col := range c.cols {
			require.NoError(t, db.Migrator().DropColumn(c.model, col), col)
			require.False(t, db.Migrator().HasColumn(c.model, col), col)
		}
	}
	require.NoError(t, db.Exec("INSERT INTO reseed_settings (id, enabled) VALUES (1, 1)").Error)
	require.NoError(t, db.Exec("INSERT INTO reseed_records (info_hash, site_name, state) VALUES ('h', 'hdsky', ?)", ReseedQueued).Error)
	require.NoError(t, db.Exec("INSERT INTO torrent_transfer_jobs (kind, source_downloader_id, target_downloader_id, info_hash, state) VALUES (?, 1, 1, 'h', ?)",
		JobKindReseed, TransferPending).Error)

	require.NoError(t, db.AutoMigrate(&ReseedSetting{}, &ReseedRecord{}, &TorrentTransferJob{}))
	for _, c := range added {
		for _, col := range c.cols {
			assert.True(t, db.Migrator().HasColumn(c.model, col), col)
		}
	}
	var s ReseedSetting
	require.NoError(t, db.First(&s, 1).Error)
	assert.True(t, s.Enabled)
	assert.False(t, s.PushEnabled)
	assert.Empty(t, s.PushSources)
	assert.Empty(t, s.PushIncomplete)
	assert.Empty(t, s.ExcludedPaths)
	var r ReseedRecord
	require.NoError(t, db.First(&r).Error)
	assert.Empty(t, r.Origin, "旧记录是 IYUU 的")
	assert.Nil(t, r.WaitUntil)
	var j TorrentTransferJob
	require.NoError(t, db.First(&j).Error)
	assert.Empty(t, j.Origin)
}

// 辅种跳过校验（#1033）也只加列：旧表升级以后有 reseed_settings.skip_hash_check 与 torrent_transfer_jobs.skip_check，旧行是假（照常校验）。
func TestReseedSkipCheck_UpgradeAddsColumns(t *testing.T) {
	db := newMemDB(t)
	require.NoError(t, db.AutoMigrate(&ReseedSetting{}, &TorrentTransferJob{}))
	require.NoError(t, db.Migrator().DropColumn(&ReseedSetting{}, "skip_hash_check"))
	require.NoError(t, db.Migrator().DropColumn(&TorrentTransferJob{}, "skip_check"))
	require.NoError(t, db.Exec("INSERT INTO reseed_settings (id, enabled) VALUES (1, 1)").Error)
	require.NoError(t, db.Exec("INSERT INTO torrent_transfer_jobs (kind, source_downloader_id, target_downloader_id, info_hash, state) VALUES (?, 1, 1, 'h', ?)",
		JobKindReseed, TransferExported).Error)

	require.NoError(t, db.AutoMigrate(&ReseedSetting{}, &TorrentTransferJob{}))
	assert.True(t, db.Migrator().HasColumn(&ReseedSetting{}, "skip_hash_check"))
	assert.True(t, db.Migrator().HasColumn(&TorrentTransferJob{}, "skip_check"))
	var s ReseedSetting
	require.NoError(t, db.First(&s, 1).Error)
	assert.True(t, s.Enabled)
	assert.False(t, s.SkipHashCheck)
	var j TorrentTransferJob
	require.NoError(t, db.First(&j).Error)
	assert.False(t, j.SkipCheck, "旧任务照常校验")
}
