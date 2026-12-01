package transfer

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/sunerpy/pt-tools/internal/events"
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
	require.NotNil(t, rec.CompletedAt, "算这次下载完成：事件丢了有整理入库的补查兜底")
	assert.WithinDuration(t, e.now, *rec.CompletedAt, time.Second)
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
	var rec2 models.TorrentInfo
	require.NoError(t, f.db.Where("site_name = ? AND torrent_id = ?", "hdsky", "guid-2").First(&rec2).Error)
	assert.Equal(t, ReseedSource, rec2.DownloadSource)
	assert.Nil(t, rec2.CompletedAt, "照 IYUU 辅种写的记录没有完成时间")
}

// 推送前辅种的任务做完以后发一次下载完成的事件（整理入库按它整理一次）；IYUU 辅种不发（#933 P1b 后续评审）。
func TestReseedJobPushOriginPublishesCompleted(t *testing.T) {
	ctx := context.Background()
	_, ch, cancel := events.Subscribe(64)
	t.Cleanup(cancel)
	e := newEnv(t)
	run := func(name, origin string) string {
		t.Helper()
		data := torrentFile(t, name)
		h, err := qbit.ComputeTorrentHash(data)
		require.NoError(t, err)
		j := models.TorrentTransferJob{
			TargetDownloaderID: dstID, InfoHash: h, Name: name, TotalSize: 1 << 30, SiteName: "hdsky", TorrentID: name,
			TargetSavePath: "/data/movies", SourceSavePath: "/data/movies", TorrentData: data, Origin: origin,
		}
		require.NoError(t, e.svc.EnqueueReseed(ctx, &j, nil))
		e.svc.RunOnce(ctx)
		e.svc.RunOnce(ctx)
		e.dst.finishCheck(h)
		e.svc.RunOnce(ctx)
		e.svc.RunOnce(ctx)
		e.svc.RunOnce(ctx)
		require.Equal(t, models.TransferDone, e.job(j.ID).State, e.job(j.ID).Message)
		return h
	}
	push := run("Movie.Push", models.JobOriginPush)
	iyuu := run("Movie.IYUU", "")

	var got []events.TorrentCompletedPayload
	for len(ch) > 0 {
		ev := <-ch
		if ev.Type != events.EvtTorrentCompleted {
			continue
		}
		var pl events.TorrentCompletedPayload
		require.NoError(t, json.Unmarshal(ev.Payload, &pl))
		if pl.InfoHash == push || pl.InfoHash == iyuu {
			got = append(got, pl)
		}
	}
	require.Len(t, got, 1, "推送前辅种发一次，IYUU 辅种不发")
	assert.Equal(t, events.TorrentCompletedPayload{
		TorrentID: "Movie.Push", SiteName: "hdsky", Title: "Movie.Push",
		DownloaderID: dstID, DownloaderName: "tr-dst", TaskID: push, InfoHash: push,
	}, got[0])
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

// 辅种任务加不进数据所在的下载器时不能一直等（推送前辅种在任务结束以前一直算进行中）：那台下载器删掉或者停用了马上算没成；
// 连不上时还没加进去的等 24 小时；已经加进去在校验的接着等；转移任务不受影响（#933 第二轮评审）。
func TestReseedJobStuckOnUnavailableTarget(t *testing.T) {
	ctx := context.Background()
	enqueue := func(e *env, name string) models.TorrentTransferJob {
		t.Helper()
		data := torrentFile(t, name)
		h, err := qbit.ComputeTorrentHash(data)
		require.NoError(t, err)
		j := models.TorrentTransferJob{
			TargetDownloaderID: dstID, InfoHash: h, Name: name, TotalSize: 1 << 30, SiteName: "hdsky", TorrentID: "1",
			TargetSavePath: "/data", SourceSavePath: "/data", TorrentData: data,
		}
		require.NoError(t, e.svc.EnqueueReseed(ctx, &j, nil))
		return j
	}

	t.Run("连不上：还没加进去的等 24 小时", func(t *testing.T) {
		e := newEnv(t)
		j := enqueue(e, "Movie.Stuck")
		e.down[dstID] = true
		e.now = e.now.Add(23 * time.Hour)
		e.svc.RunOnce(ctx)
		assert.Equal(t, models.TransferExported, e.job(j.ID).State)
		e.now = e.now.Add(2 * time.Hour)
		e.svc.RunOnce(ctx)
		got := e.job(j.ID)
		assert.Equal(t, models.TransferFailed, got.State)
		assert.Equal(t, "数据所在的下载器 24 小时都连不上，这次辅种没成", got.Message)
	})
	t.Run("下载器停用或者删掉了：马上算没成", func(t *testing.T) {
		e := newEnv(t)
		require.NoError(t, e.db.AutoMigrate(&models.DownloaderSetting{}))
		require.NoError(t, e.db.Create(&models.DownloaderSetting{ID: dstID, Name: "tr-dst", Type: "transmission", URL: "http://x"}).Error)
		require.NoError(t, e.db.Model(&models.DownloaderSetting{}).Where("id = ?", dstID).Update("enabled", false).Error)
		j := enqueue(e, "Movie.Off")
		e.down[dstID] = true
		e.svc.RunOnce(ctx)
		got := e.job(j.ID)
		assert.Equal(t, models.TransferFailed, got.State)
		assert.Equal(t, "数据所在的下载器删掉或者停用了，这次辅种没成", got.Message)
	})
	t.Run("已经加进去在校验：连不上时接着等", func(t *testing.T) {
		e := newEnv(t)
		j := enqueue(e, "Movie.Checking")
		e.svc.RunOnce(ctx) // 加入
		e.svc.RunOnce(ctx)
		require.Equal(t, models.TransferChecking, e.job(j.ID).State)
		e.down[dstID] = true
		e.now = e.now.Add(48 * time.Hour)
		e.svc.RunOnce(ctx)
		assert.Equal(t, models.TransferChecking, e.job(j.ID).State)
	})
	t.Run("转移任务不受影响", func(t *testing.T) {
		e := newEnv(t)
		x := e.seed(e.src.fakeDL, "Movie.X", 1<<30, true)
		id := e.create(Item{srcID, x})[0].ID
		e.svc.RunOnce(ctx) // 导出
		e.down[dstID] = true
		e.now = e.now.Add(48 * time.Hour)
		e.svc.RunOnce(ctx)
		assert.NotEqual(t, models.TransferFailed, e.job(id).State)
	})
}
