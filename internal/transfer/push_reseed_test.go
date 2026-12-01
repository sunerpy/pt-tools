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

// 推送前辅种（#933）的任务：辅种成了以后改入口建的那条种子记录（写成已推送到这台下载器），标题、来源、分类、标签、H&R、体积
// 照入口写的，清掉推送标记与原因，记下推送它的过滤规则；那条记录被删了时照 IYUU 辅种新建一条。
func TestReseedJobPushOriginUpdatesEntryRecord(t *testing.T) {
	ctx := context.Background()
	e := newEnv(t)
	data := torrentFile(t, "Movie.Push")
	h, err := qbit.ComputeTorrentHash(data)
	require.NoError(t, err)
	rule := uint(7)
	pending := e.now.Add(-time.Minute)
	entry := models.TorrentInfo{
		SiteName: "hdsky", TorrentID: "guid-1", Title: "RSS 的标题", Category: "rss-cat", Tag: "rss-tag", DownloadSource: "filter_rule",
		HasHR: true, HRSeedTimeH: 72, TorrentSize: 123, LastError: "已改为辅种：……", FilterRuleID: &rule, PushPendingAt: &pending,
	}
	require.NoError(t, e.db.Create(&entry).Error)
	j := models.TorrentTransferJob{
		TargetDownloaderID: dstID, InfoHash: h, Name: "Movie.Push", TotalSize: 1 << 30, SiteName: "hdsky", TorrentID: "guid-1",
		TargetSavePath: "/data/movies", SourceSavePath: "/data/movies", Category: "movies", Tags: "rss-tag,hdsky", TorrentData: data,
		Origin: models.JobOriginPush,
	}
	require.NoError(t, e.svc.EnqueueReseed(ctx, &j, nil))
	e.svc.RunOnce(ctx) // 加入
	e.svc.RunOnce(ctx) // 校验
	e.dst.finishCheck(h)
	e.svc.RunOnce(ctx)
	e.svc.RunOnce(ctx)
	got := e.job(j.ID)
	require.Equal(t, models.TransferDone, got.State, got.Message)

	var rec models.TorrentInfo
	require.NoError(t, e.db.First(&rec, entry.ID).Error)
	require.NotNil(t, rec.IsPushed)
	assert.True(t, *rec.IsPushed)
	require.NotNil(t, rec.TorrentHash)
	assert.Equal(t, h, *rec.TorrentHash)
	assert.Equal(t, "tr-dst", rec.DownloaderName)
	require.NotNil(t, rec.DownloaderID)
	assert.Equal(t, uint(dstID), *rec.DownloaderID)
	assert.Equal(t, h, rec.DownloaderTaskID)
	assert.True(t, rec.IsCompleted)
	assert.Empty(t, rec.LastError)
	assert.Nil(t, rec.PushPendingAt)
	require.NotNil(t, rec.PushedFilterRuleID)
	assert.Equal(t, rule, *rec.PushedFilterRuleID)
	assert.Equal(t, "RSS 的标题", rec.Title, "标题照入口写的")
	assert.Equal(t, "filter_rule", rec.DownloadSource)
	assert.Equal(t, "rss-cat", rec.Category)
	assert.Equal(t, "rss-tag", rec.Tag)
	assert.True(t, rec.HasHR)
	assert.Equal(t, int64(123), rec.TorrentSize)
	var n int64
	require.NoError(t, e.db.Model(&models.TorrentInfo{}).Count(&n).Error)
	assert.EqualValues(t, 1, n, "不另建记录")

	// 入口的记录被删了：照 IYUU 辅种新建一条
	f := newEnv(t)
	data2 := torrentFile(t, "Movie.Push2")
	h2, err := qbit.ComputeTorrentHash(data2)
	require.NoError(t, err)
	j2 := models.TorrentTransferJob{
		TargetDownloaderID: dstID, InfoHash: h2, Name: "Movie.Push2", TotalSize: 1 << 30, SiteName: "hdsky", TorrentID: "guid-2",
		TargetSavePath: "/data/movies", SourceSavePath: "/data/movies", TorrentData: data2, Origin: models.JobOriginPush,
	}
	require.NoError(t, f.svc.EnqueueReseed(ctx, &j2, nil))
	f.svc.RunOnce(ctx)
	f.svc.RunOnce(ctx)
	f.dst.finishCheck(h2)
	f.svc.RunOnce(ctx)
	f.svc.RunOnce(ctx)
	require.Equal(t, models.TransferDone, f.job(j2.ID).State)
	require.NoError(t, f.db.Where("site_name = ? AND torrent_id = ?", "hdsky", "guid-2").First(&rec).Error)
	assert.Equal(t, ReseedSource, rec.DownloadSource)
}

// 推送前辅种的任务在同一台下载器的队列里排在 IYUU 辅种前面。
func TestRunOncePushOriginFirst(t *testing.T) {
	ctx := context.Background()
	e := newEnv(t)
	mk := func(name, origin string) models.TorrentTransferJob {
		data := torrentFile(t, name)
		h, err := qbit.ComputeTorrentHash(data)
		require.NoError(t, err)
		j := models.TorrentTransferJob{
			TargetDownloaderID: dstID, InfoHash: h, Name: name, TotalSize: 1 << 30, SiteName: "hdsky", TorrentID: name,
			TargetSavePath: "/data/movies", SourceSavePath: "/data/movies", TorrentData: data, Origin: origin,
		}
		require.NoError(t, e.svc.EnqueueReseed(ctx, &j, nil))
		return j
	}
	iyuu := mk("Movie.IYUU", "")
	push := mk("Movie.Push", models.JobOriginPush)
	e.svc.RunOnce(ctx)
	require.Len(t, e.pushes, 1, "每台下载器一次只加一个")
	assert.Equal(t, "Movie.Push", e.pushes[0].Title)
	assert.Equal(t, models.TransferChecking, e.job(push.ID).State)
	assert.Equal(t, models.TransferExported, e.job(iyuu.ID).State)
}
