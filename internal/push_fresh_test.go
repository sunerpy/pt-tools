package internal

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/sunerpy/pt-tools/global"
	"github.com/sunerpy/pt-tools/models"
	v2 "github.com/sunerpy/pt-tools/site/v2"
)

// seedCompleted 记一条以前下完过的种子记录。
func seedCompleted(t *testing.T, db *models.TorrentDB, id string) {
	t.Helper()
	done := time.Now().Add(-time.Hour)
	require.NoError(t, db.DB.Create(&models.TorrentInfo{
		SiteName: "springsunday", TorrentID: id, IsCompleted: true, CompletedAt: &done, Progress: 100,
	}).Error)
}

// 以前下完、从下载器里删掉以后再推的种子：记录改回没下完，进度监控接着看它、下完时再发完成事件。
func TestPushTorrent_FreshAddClearsCompletion(t *testing.T) {
	db := setupDB(t)
	t.Cleanup(func() { global.GlobalDB = nil })
	GetDiskBudget().Reset()
	t.Cleanup(func() { GetDiskBudget().Reset() })
	seedCompleted(t, db, "again-1")

	srv := fakeQbitServer(t, false, 500*gb)
	dlID := seedQbitDownloader(t, srv.URL)
	res, err := PushTorrentToDownloader(context.Background(), PushTorrentRequest{
		SiteID: "springsunday", TorrentID: "again-1", TorrentData: makeSizedTorrentBytes(t, "again", gb), DownloaderID: dlID,
	})
	require.NoError(t, err)
	require.True(t, res.Success)
	require.False(t, res.Skipped)

	ti, err := db.GetTorrentBySiteAndID("springsunday", "again-1")
	require.NoError(t, err)
	assert.False(t, ti.IsCompleted)
	assert.Nil(t, ti.CompletedAt)
	assert.Zero(t, ti.Progress)
}

// 下载器里本来就有的（补记账）：完成状态不动。
func TestPushTorrent_AdoptExistingKeepsCompletion(t *testing.T) {
	db := setupDB(t)
	t.Cleanup(func() { global.GlobalDB = nil })
	seedCompleted(t, db, "kept-1")

	srv := fakeQbitServer(t, true, 500*gb)
	dlID := seedQbitDownloader(t, srv.URL)
	res, err := PushTorrentToDownloader(context.Background(), PushTorrentRequest{
		SiteID: "springsunday", TorrentID: "kept-1", TorrentData: makeSizedTorrentBytes(t, "kept", gb), DownloaderID: dlID,
		AdoptExisting: true,
	})
	require.NoError(t, err)
	require.True(t, res.Success)
	require.True(t, res.Skipped)

	ti, err := db.GetTorrentBySiteAndID("springsunday", "kept-1")
	require.NoError(t, err)
	assert.True(t, ti.IsCompleted)
	assert.NotNil(t, ti.CompletedAt)
	require.NotNil(t, ti.IsPushed, "照样记账")
	assert.True(t, *ti.IsPushed)
}

// 免费结束时被系统删掉（或者暂停以后在下载器里删掉）的种子再推：记录不再算系统暂停，免费结束的监控照常看它。
func TestPushTorrent_FreshAddClearsSystemPause(t *testing.T) {
	db := setupDB(t)
	t.Cleanup(func() { global.GlobalDB = nil })
	GetDiskBudget().Reset()
	t.Cleanup(func() { GetDiskBudget().Reset() })
	paused := time.Now().Add(-time.Hour)
	ended := time.Now().Add(-48 * time.Hour)
	require.NoError(t, db.DB.Create(&models.TorrentInfo{
		SiteName: "springsunday", TorrentID: "again-2", IsPausedBySystem: true, PausedAt: &paused, PauseReason: "免费期结束，自动删除（未完成）",
		IsFree: true, FreeEndTime: &ended, FreeEndedAt: &ended, FreeEndPauseOverridden: true,
	}).Error)

	require.NoError(t, db.DB.Model(&models.TorrentInfo{}).Where("torrent_id = ?", "again-2").Update("free_end_alerted_at", paused).Error)

	srv := fakeQbitServer(t, false, 500*gb)
	dlID := seedQbitDownloader(t, srv.URL)
	res, err := PushTorrentToDownloader(context.Background(), PushTorrentRequest{
		SiteID: "springsunday", TorrentID: "again-2", TorrentData: makeSizedTorrentBytes(t, "again2", gb), DownloaderID: dlID,
	})
	require.NoError(t, err)
	require.True(t, res.Success)
	require.False(t, res.Skipped)

	ti, err := db.GetTorrentBySiteAndID("springsunday", "again-2")
	require.NoError(t, err)
	assert.False(t, ti.IsPausedBySystem)
	assert.Nil(t, ti.PausedAt)
	assert.Empty(t, ti.PauseReason)
	assert.Nil(t, ti.FreeEndAlertedAt, "上一次到期处理的告警不带到这一次")
	assert.Nil(t, ti.FreeEndTime, "这次没有资格快照：以前那一份已经过去的免费结束时间不再用")
	assert.Nil(t, ti.FreeEndedAt, "「免费期过了」也是以前那一份的")
	assert.False(t, ti.FreeEndPauseOverridden, "以前那一份手动恢复过：这一次重新受免费结束的处理")
	assert.False(t, ti.IsFree, "以前那一份的免费期过了：按已经不免费记")
	assert.Equal(t, string(v2.FreeNotFree), ti.FreeValidity)

	// RSS 下一轮读到不免费：不再当成「原来免费、刚结束」记下免费结束（不然「免费到期没下完就删」会删掉它）
	_, err = refreshPushedRecord(ti, v2.PromotionSnapshot{Level: v2.DiscountNone, Validity: v2.FreeNotFree, VerifiedAt: time.Now()}, time.Now())
	require.NoError(t, err)
	ti, err = db.GetTorrentBySiteAndID("springsunday", "again-2")
	require.NoError(t, err)
	assert.Nil(t, ti.FreeEndedAt)
}

// 下载器里本来就有的（补记账）：暂停标记不动，它在下载器里还是暂停着的。
func TestPushTorrent_AdoptExistingKeepsSystemPause(t *testing.T) {
	db := setupDB(t)
	t.Cleanup(func() { global.GlobalDB = nil })
	paused := time.Now().Add(-time.Hour)
	require.NoError(t, db.DB.Create(&models.TorrentInfo{
		SiteName: "springsunday", TorrentID: "kept-2", IsPausedBySystem: true, PausedAt: &paused, PauseReason: "免费期结束",
	}).Error)

	srv := fakeQbitServer(t, true, 500*gb)
	dlID := seedQbitDownloader(t, srv.URL)
	res, err := PushTorrentToDownloader(context.Background(), PushTorrentRequest{
		SiteID: "springsunday", TorrentID: "kept-2", TorrentData: makeSizedTorrentBytes(t, "kept2", gb), DownloaderID: dlID,
		AdoptExisting: true,
	})
	require.NoError(t, err)
	require.True(t, res.Success)
	require.True(t, res.Skipped)

	ti, err := db.GetTorrentBySiteAndID("springsunday", "kept-2")
	require.NoError(t, err)
	assert.True(t, ti.IsPausedBySystem)
	assert.Equal(t, "免费期结束", ti.PauseReason)
}

// 这次推送没有资格快照、记录上的免费结束时间还没到：照旧留着（还在免费期里，到期照常处理）。
func TestPushTorrent_FreshAddKeepsFutureFreeEnd(t *testing.T) {
	db := setupDB(t)
	t.Cleanup(func() { global.GlobalDB = nil })
	GetDiskBudget().Reset()
	t.Cleanup(func() { GetDiskBudget().Reset() })
	end := time.Now().Add(5 * time.Hour).Truncate(time.Second)
	require.NoError(t, db.DB.Create(&models.TorrentInfo{
		SiteName: "springsunday", TorrentID: "again-3", IsFree: true, FreeEndTime: &end, FreeValidity: string(v2.FreeUntil),
	}).Error)

	srv := fakeQbitServer(t, false, 500*gb)
	dlID := seedQbitDownloader(t, srv.URL)
	res, err := PushTorrentToDownloader(context.Background(), PushTorrentRequest{
		SiteID: "springsunday", TorrentID: "again-3", TorrentData: makeSizedTorrentBytes(t, "again3", gb), DownloaderID: dlID,
	})
	require.NoError(t, err)
	require.True(t, res.Success)
	ti, err := db.GetTorrentBySiteAndID("springsunday", "again-3")
	require.NoError(t, err)
	require.NotNil(t, ti.FreeEndTime)
	assert.True(t, end.Equal(*ti.FreeEndTime))
	assert.True(t, ti.IsFree, "还在免费期里")
	// 不然推到第二台下载器的推送不再被拒绝（受监控要求 free_until），原来那一处失去到期监控
	assert.Equal(t, string(v2.FreeUntil), ti.FreeValidity, "资格照旧")
}

// RSS 刷新用的是读详情以前读出的记录：读详情的工夫里种子在免费结束时被删以后又推了一次（记账按新加的写下不免费），
// 刷新读到不免费时按库里这一刻的值判断，不把以前那一份的免费结束记到这一次头上（不然「免费到期没下完就删」删掉它，
// #986 第 5 轮评审）。没再推的照旧记下，取原来的结束时间与读到的时间里早的那个。
func TestRefreshPushedRecord_FreeEndedAtUsesStoredRow(t *testing.T) {
	db := setupDB(t)
	t.Cleanup(func() { global.GlobalDB = nil })
	GetDiskBudget().Reset()
	t.Cleanup(func() { GetDiskBudget().Reset() })
	ended := time.Now().Add(-48 * time.Hour).Truncate(time.Second)
	pushed := true
	for _, id := range []string{"race-1", "plain-1"} {
		require.NoError(t, db.DB.Create(&models.TorrentInfo{
			SiteName: "springsunday", TorrentID: id, IsPushed: &pushed, IsPausedBySystem: true, PauseReason: "免费期结束，自动删除（未完成）",
			IsFree: true, FreeLevel: "free", FreeValidity: string(v2.FreeUntil), FreeEndTime: &ended,
		}).Error)
	}
	notFree := v2.PromotionSnapshot{Level: v2.DiscountNone, Validity: v2.FreeNotFree, VerifiedAt: time.Now()}

	stale, err := db.GetTorrentBySiteAndID("springsunday", "race-1")
	require.NoError(t, err)
	srv := fakeQbitServer(t, false, 500*gb)
	res, err := PushTorrentToDownloader(context.Background(), PushTorrentRequest{
		SiteID: "springsunday", TorrentID: "race-1", TorrentData: makeSizedTorrentBytes(t, "race1", gb), DownloaderID: seedQbitDownloader(t, srv.URL),
	})
	require.NoError(t, err)
	require.True(t, res.Success)
	_, err = refreshPushedRecord(stale, notFree, time.Now())
	require.NoError(t, err)
	ti, err := db.GetTorrentBySiteAndID("springsunday", "race-1")
	require.NoError(t, err)
	assert.Nil(t, ti.FreeEndedAt, "这一次推进来时已经不免费：不记免费结束")

	plain, err := db.GetTorrentBySiteAndID("springsunday", "plain-1")
	require.NoError(t, err)
	_, err = refreshPushedRecord(plain, notFree, time.Now())
	require.NoError(t, err)
	ti, err = db.GetTorrentBySiteAndID("springsunday", "plain-1")
	require.NoError(t, err)
	require.NotNil(t, ti.FreeEndedAt, "原来免费、现在不免费：记下免费结束")
	assert.True(t, ended.Equal(*ti.FreeEndedAt), "取原来的结束时间（比读到的早）")
}

// 免费结束暂停过、在「暂停任务」页手动恢复了的种子（issue #1079）：RSS 刷新资格时不再改它的计划暂停，也不再交给监控器预约
func TestRefreshPushedRecord_OverriddenNotMonitored(t *testing.T) {
	db := setupDB(t)
	t.Cleanup(func() { global.GlobalDB = nil })
	pushed := true
	planned := time.Now().Add(-time.Hour)
	rec := models.TorrentInfo{
		SiteName: "springsunday", TorrentID: "ov-1", IsPushed: &pushed, PauseOnFreeEnd: true, FreeEndPauseOverridden: true,
		PausePlannedAt: &planned, DownloaderTaskID: "task-ov", DownloaderName: "qb",
	}
	require.NoError(t, db.DB.Create(&rec).Error)
	assert.False(t, monitoredPushed(&rec))

	end := time.Now().Add(3 * time.Hour)
	_, err := refreshPushedRecord(&rec, v2.PromotionSnapshot{
		Level: v2.DiscountFree, Validity: v2.FreeUntil, EndsAt: &end, VerifiedAt: time.Now(),
	}, time.Now())
	require.NoError(t, err)
	got, err := db.GetTorrentBySiteAndID("springsunday", "ov-1")
	require.NoError(t, err)
	require.NotNil(t, got.PausePlannedAt)
	assert.WithinDuration(t, planned, *got.PausePlannedAt, time.Second, "计划暂停时间不跟着新的免费结束时间改")
	assert.True(t, got.FreeEndPauseOverridden)
}
