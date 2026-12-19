package transfer

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/sunerpy/pt-tools/models"
	"github.com/sunerpy/pt-tools/thirdpart/downloader/qbit"
)

// 辅种收尾写种子记录时，不接管同一个站内编号推到别的下载器、还没下完的记录：那边还要靠它做免费结束的监控与进度
// （改到这台的话，过了免费期那边接着下，计费）。这个辅种就不写记录；那台下载器停用了也一样（可能再启用）。
// 下完了的、本来就是这台下载器的、没有编号但名字是这台的、那台下载器已经删掉了的，照常改到辅种上。
func TestReseedRecordKeepsLiveRecordOnOtherDownloader(t *testing.T) {
	ctx := context.Background()
	pushed := true
	other, target, gone := uint(srcID), uint(dstID), uint(99)
	existing := func(dlID *uint, name string, completed bool) func(e *env) {
		return func(e *env) {
			h := "1111111111111111111111111111111111111111"
			require.NoError(t, e.db.Create(&models.TorrentInfo{
				SiteName: "hdsky", TorrentID: "321", Title: "RSS 推的", TorrentHash: &h, IsPushed: &pushed, IsCompleted: completed,
				DownloaderID: dlID, DownloaderName: name, DownloaderTaskID: h, PauseOnFreeEnd: true,
			}).Error)
		}
	}
	// pendingSeed 是推到 dlID 号下载器、记账等对账补上的推送（还没算已推送）
	pendingSeed := func(dlID *uint, name string) func(e *env) {
		return func(e *env) {
			h := "1111111111111111111111111111111111111111"
			notPushed := false
			pending := time.Now().Add(-10 * time.Minute)
			require.NoError(t, e.db.Create(&models.TorrentInfo{
				SiteName: "hdsky", TorrentID: "321", Title: "RSS 推的", TorrentHash: &h, IsPushed: &notPushed,
				DownloaderID: dlID, DownloaderName: name, PauseOnFreeEnd: true, PushPendingAt: &pending,
			}).Error)
		}
	}
	cases := []struct {
		name  string
		seed  func(e *env)
		taken bool
	}{
		{name: "别的下载器、还没下完", seed: existing(&other, "qb-src", false)},
		{name: "没有编号、名字是别的下载器、还没下完", seed: existing(nil, "qb-src", false)},
		{name: "别的下载器、下完了", seed: existing(&other, "qb-src", true), taken: true},
		{name: "这台下载器、还没下完", seed: existing(&target, "tr-dst", false), taken: true},
		{name: "没有编号、名字是这台、还没下完", seed: existing(nil, "tr-dst", false), taken: true},
		{name: "没有记录", seed: func(*env) {}, taken: true},
		{name: "别的下载器删掉了、还没下完", seed: existing(&gone, "qb-gone", false), taken: true},
		{name: "没有编号、名字对不上任何下载器、还没下完", seed: existing(nil, "qb-gone", false), taken: true},
		{name: "别的下载器停用了、还没下完", seed: func(e *env) {
			existing(&other, "qb-src", false)(e)
			require.NoError(t, e.db.Model(&models.DownloaderSetting{}).Where("id = ?", srcID).Update("enabled", false).Error)
		}},
		// 下载器删掉以后同名重新添加（编号变了）：监控按名字照样找得到它
		{name: "别的下载器同名重新添加了、还没下完", seed: existing(&gone, "qb-src", false)},
		{name: "这台下载器同名重新添加了、还没下完", seed: existing(&gone, "tr-dst", false), taken: true},
		// 推送标记在这台下载器上、或者那台下载器已经删掉了：照常接管，标记一起清掉
		{name: "这台下载器上记账等对账补上的推送", seed: pendingSeed(&target, "tr-dst"), taken: true},
		{name: "删掉的下载器上记账等对账补上的推送", seed: pendingSeed(&gone, "qb-gone"), taken: true},
		{name: "别的下载器上记账等对账补上的推送", seed: func(e *env) {
			h := "1111111111111111111111111111111111111111"
			notPushed := false
			pending := time.Now().Add(-10 * time.Minute)
			require.NoError(t, e.db.Create(&models.TorrentInfo{
				SiteName: "hdsky", TorrentID: "321", Title: "RSS 推的", TorrentHash: &h, IsPushed: &notPushed,
				DownloaderID: &other, DownloaderName: "qb-src", PauseOnFreeEnd: true, PushPendingAt: &pending,
			}).Error)
		}},
	}
	for _, origin := range []string{"", models.JobOriginPush} {
		for _, tc := range cases {
			t.Run(origin+"/"+tc.name, func(t *testing.T) {
				runTakeover(t, ctx, origin, tc.seed, tc.taken)
			})
		}
	}
}

// runTakeover 建一个辅种任务（origin 是任务的来源：空串是 IYUU 辅种，push 是推送前辅种），跑到收尾，核对 hdsky 321 那条种子记录。
func runTakeover(t *testing.T, ctx context.Context, origin string, seed func(e *env), taken bool) {
	t.Helper()
	e := newEnv(t)
	require.NoError(t, e.db.AutoMigrate(&models.DownloaderSetting{}))
	for id, name := range map[uint]string{srcID: "qb-src", dstID: "tr-dst"} {
		require.NoError(t, e.db.Create(&models.DownloaderSetting{ID: id, Name: name, Type: "qbittorrent", URL: "http://x", Enabled: true}).Error)
	}
	seed(e)
	data := torrentFile(t, "Movie.Takeover")
	h, err := qbit.ComputeTorrentHash(data)
	require.NoError(t, err)
	j := models.TorrentTransferJob{
		TargetDownloaderID: dstID, InfoHash: h, Name: "Movie.Takeover", TotalSize: 1 << 30,
		SiteName: "hdsky", TorrentID: "321", TargetSavePath: "/data/movies", SourceSavePath: "/data/movies", TorrentData: data,
		Origin: origin,
	}
	require.NoError(t, e.svc.EnqueueReseed(ctx, &j, nil))
	e.svc.RunOnce(ctx) // 加入
	e.svc.RunOnce(ctx) // 校验
	e.dst.finishCheck(h)
	e.svc.RunOnce(ctx)
	e.svc.RunOnce(ctx)
	require.Equal(t, models.TransferDone, e.job(j.ID).State, e.job(j.ID).Message)

	var rec models.TorrentInfo
	require.NoError(t, e.db.Where("site_name = ? AND torrent_id = ?", "hdsky", "321").First(&rec).Error)
	require.NotNil(t, rec.TorrentHash)
	if taken {
		assert.Equal(t, h, *rec.TorrentHash)
		require.NotNil(t, rec.DownloaderID)
		assert.Equal(t, uint(dstID), *rec.DownloaderID)
		assert.True(t, rec.IsCompleted)
		assert.False(t, rec.IsPausedBySystem, "记录说的是开始做种的辅种，不是以前那份的系统暂停")
		assert.Nil(t, rec.PausedAt)
		assert.Empty(t, rec.PauseReason)
		assert.Nil(t, rec.PushPendingAt, "推送标记清掉：对账不再把做种的辅种当成刚暂停加入的推送")
		return
	}
	assert.Equal(t, "1111111111111111111111111111111111111111", *rec.TorrentHash, "那边的记录不动")
	assert.Equal(t, "qb-src", rec.DownloaderName)
	assert.False(t, rec.IsCompleted, "那边还没下完，免费结束的监控照旧")
	assert.Equal(t, "RSS 推的", rec.Title)
}

// 以前那份在免费结束时被系统暂停或删掉的记录（暂停标记还在）被辅种接管时，暂停标记清掉：不然暂停任务页会列出这个辅种，
// 在那里连数据删就删掉了原种子在用的文件。同一台下载器上暂停着的、别的下载器上免费结束时删掉的（任务编号已清空）、
// 别的下载器上暂停着的（任务编号还在；进度跟踪与免费结束的监控不看它，用户在下载器里删掉以后也一直是这样）都接管。
func TestReseedRecordClearsSystemPause(t *testing.T) {
	ctx := context.Background()
	pushed := true
	paused := time.Date(2026, 10, 1, 0, 0, 0, 0, time.UTC)
	other, target := uint(srcID), uint(dstID)
	seed := func(dlID *uint, taskID string) func(e *env) {
		return func(e *env) {
			h := "2222222222222222222222222222222222222222"
			require.NoError(t, e.db.Create(&models.TorrentInfo{
				SiteName: "hdsky", TorrentID: "321", TorrentHash: &h, IsPushed: &pushed, DownloaderID: dlID, DownloaderTaskID: taskID,
				IsPausedBySystem: true, PausedAt: &paused, PauseReason: "免费期结束",
			}).Error)
		}
	}
	for _, origin := range []string{"", models.JobOriginPush} {
		t.Run(origin+"/同一台暂停着", func(t *testing.T) { runTakeover(t, ctx, origin, seed(&target, "2222"), true) })
		t.Run(origin+"/别的下载器删掉了", func(t *testing.T) { runTakeover(t, ctx, origin, seed(&other, ""), true) })
		t.Run(origin+"/别的下载器暂停着", func(t *testing.T) { runTakeover(t, ctx, origin, seed(&other, "2222"), true) })
	}
}
