package subscribe

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	ptinternal "github.com/sunerpy/pt-tools/internal"
	"github.com/sunerpy/pt-tools/models"
	"github.com/sunerpy/pt-tools/thirdpart/downloader"
)

// 追剧推送时请推送从刷流接过下载器里已有的同一个种子（见 internal/push_takeover.go）；接过来的种子是追剧自己的：
// 不算认领（洗版时照常换掉、可以拉黑、可以再推），说明写接管的经过。
func TestPushTakesOverBrushTorrent(t *testing.T) {
	e := newEnv(t)
	e.enable(nil)
	tv := e.sub(SubscriptionInput{MediaType: models.MediaKindTV, TMDBID: 100088, Season: 2})
	e.search.set(e.item("hdsky", "91", "The.Last.of.Us.S02E01.1080p.WEB-DL.H264-X", "", 3, 10))
	took := "刷流任务「hdsky 刷流」在做这个种子，接了过来：移到 /medias/initial/Tv，分类改成「追剧」"
	e.pushRes = &ptinternal.PushTorrentResult{
		Success: true, Skipped: true, TakenOver: true, TorrentHash: e.hashOf("91"), Message: took, Status: ptinternal.PushStatusDuplicate,
	}

	msg, err := e.svc.SearchNow(e.ctx, tv.ID)
	require.NoError(t, err)
	pushes := e.gotPushes()
	require.Len(t, pushes, 1)
	assert.Equal(t, subTitle(tv), pushes[0].TakeOverFor, "追剧的推送都请推送从刷流接管")
	assert.Contains(t, msg, "下载了 The.Last.of.Us.S02E01.1080p.WEB-DL.H264-X（"+took+"）")

	rows := e.linked(tv.ID)
	require.Len(t, rows, 1)
	assert.False(t, rows[0].Adopted, "接过来的是追剧自己的种子")
	assert.Equal(t, models.MediaSubTorrentDownloading, rows[0].Status)
	assert.Equal(t, took, rows[0].Message)
	assert.Equal(t, e.hashOf("91"), rows[0].InfoHash)
}

// 失败的订阅种子是在记下以后被刷流任务删掉的（以前推送时记成了自己的，刷流按自己的规则删了）：不再挡着这个种子，
// 下次搜索照常再推一次；用户自己删的（没有刷流记录、刷流删在记下以前、交还给用户的）照旧不再推。
func TestBrushRemovedTorrentNoLongerBlocks(t *testing.T) {
	e := newEnv(t)
	e.enable(nil)
	tv, tor := followOneEpisode(t, e)
	fail := func() {
		require.NoError(t, e.db.Model(&models.MediaSubscriptionTorrent{}).Where("subscription_id = ?", tv.ID).
			Updates(map[string]any{"status": models.MediaSubTorrentFailed, "message": "种子已经不在下载器里了（被删掉了），第 1 集重新算缺的"}).Error)
	}
	// 同一个任务里一个种子只有一条记录：每条记录一个任务
	brush := func(id, state string, at time.Time) {
		task := &models.BrushTask{Name: "hdsky 刷流 " + id, SiteName: "hdsky", DownloaderID: tor.DownloaderID}
		require.NoError(t, models.NewBrushRepository(e.db).SaveTask(task))
		require.NoError(t, e.db.Create(&models.BrushTorrent{
			TaskID: task.ID, InfoHash: tor.InfoHash, SiteName: "hdsky", TorrentID: id, DownloaderID: tor.DownloaderID,
			State: state, AddedAt: at.Add(-time.Hour), RemovedAt: &at,
		}).Error)
	}
	fail()

	// 用户删的：没有刷流记录，刷流删在记下以前，交还给用户的，都不算
	brush("old", models.BrushTorrentRemoved, tor.CreatedAt.Add(-time.Minute))
	brush("kept", models.BrushTorrentGone, tor.CreatedAt.Add(3*time.Minute))
	_, err := e.svc.SearchNow(e.ctx, tv.ID)
	require.NoError(t, err)
	assert.Len(t, e.gotPushes(), 1, "用户删的不再推")
	require.Len(t, e.linked(tv.ID), 1)
	assert.Equal(t, models.MediaSubTorrentFailed, e.linked(tv.ID)[0].Status)

	// 刷流在订阅记下以后删的：这一行删掉，同一个种子再推一次
	brush("91", models.BrushTorrentRemoved, tor.CreatedAt.Add(3*time.Minute))
	e.advance(time.Hour)
	_, err = e.svc.SearchNow(e.ctx, tv.ID)
	require.NoError(t, err)
	pushes := e.gotPushes()
	require.Len(t, pushes, 2, "刷流删的照常再推")
	assert.Equal(t, "91", pushes[1].TorrentID)
	rows := e.linked(tv.ID)
	require.Len(t, rows, 1)
	assert.Equal(t, models.MediaSubTorrentDownloading, rows[0].Status)
	assert.True(t, rows[0].CreatedAt.After(tor.CreatedAt), "新记下的一行")
	var steps []string
	for _, st := range e.runs(tv.ID)[0].Steps {
		steps = append(steps, st.Text)
	}
	assert.Contains(t, steps, "The.Last.of.Us.S02E01.1080p.WEB-DL.H264-X 是被刷流任务删掉的（不是手动删的），不再挡着这个种子，这次可以再推")

	// 再推的这一份又被删了：刷流那次删在这一行记下以前，不再推
	fail()
	e.advance(time.Hour)
	_, err = e.svc.SearchNow(e.ctx, tv.ID)
	require.NoError(t, err)
	assert.Len(t, e.gotPushes(), 2, "只再推一次")
}

// 刷流种子的辅种（辅种记录里的原种子是刷流推的）不认领：数据在刷流的目录里，整理入库看不到、自动整理的分类也对不上，
// 认领了要等 7 天才算失败（2026-12-02 生产：织梦的辅种被认领成《风生水起》E15–E16）。原种子已经删了也一样。
func TestAdoptSkipsBrushReseed(t *testing.T) {
	e := newEnv(t)
	sub := e.follow(func(in *SubscriptionInput) { in.LockVersion = off() })
	src := "eeee0000000000000000000000000000000000e2"
	require.NoError(t, e.db.Create(&models.TorrentInfo{SiteName: "hdsky", TorrentID: "9002", TorrentHash: &src, DownloadSource: models.DownloadSourceBrush}).Error)
	reseed := "dddd0000000000000000000000000000000000e2"
	require.NoError(t, e.db.Create(&models.ReseedRecord{
		InfoHash: reseed, SiteName: "zmpt", SourceHash: src, DownloaderID: 1, State: models.ReseedDone,
	}).Error)
	e.dl.setTorrents(
		downloader.Torrent{InfoHash: reseed, Name: "Natural.High.S04E02.2023.1080p.TX.WEB-DL.H.264.DDP2.0-HHWEB"},
		downloader.Torrent{InfoHash: "cccc0000000000000000000000000000000000e3", Name: "Natural.High.S04E03.2023.1080p.TX.WEB-DL.H.264.DDP2.0-HHWEB"},
	)
	lg := e.ledger(sub)
	assert.Equal(t, models.MediaEpisodeMissing, lg.row(2).State, "刷流种子的辅种不认领")
	assert.Equal(t, models.MediaEpisodeDownloading, lg.row(3).State)
	linked := e.linked(sub.ID)
	require.Len(t, linked, 1)
	assert.Equal(t, "cccc0000000000000000000000000000000000e3", linked[0].TorrentID)
}

// 再推过一次的订阅种子按再推的时间算：刷流删在再推以前的不算（那一次的删除已经放开过）；读不了刷流记录时这一轮不放开。
func TestBrushRemovedUsesRepushTime(t *testing.T) {
	e := newEnv(t)
	e.enable(nil)
	tv, tor := followOneEpisode(t, e)
	repushed := tor.CreatedAt.Add(2 * time.Hour)
	require.NoError(t, e.db.Model(&models.MediaSubscriptionTorrent{}).Where("id = ?", tor.ID).
		Updates(map[string]any{"status": models.MediaSubTorrentFailed, "repushed_at": repushed}).Error)
	task := &models.BrushTask{Name: "hdsky 刷流", SiteName: "hdsky", DownloaderID: tor.DownloaderID}
	require.NoError(t, models.NewBrushRepository(e.db).SaveTask(task))
	at := tor.CreatedAt.Add(time.Hour) // 记下以后、再推以前
	require.NoError(t, e.db.Create(&models.BrushTorrent{
		TaskID: task.ID, InfoHash: tor.InfoHash, SiteName: "hdsky", TorrentID: "91", DownloaderID: tor.DownloaderID,
		State: models.BrushTorrentRemoved, AddedAt: tor.CreatedAt, RemovedAt: &at,
	}).Error)

	sub := e.subRow(tv.ID)
	e.svc.releaseBrushRemoved(e.ctx, &sub)
	require.Len(t, e.linked(tv.ID), 1, "刷流删在再推以前：不放开")

	later := repushed.Add(time.Minute)
	require.NoError(t, e.db.Model(&models.BrushTorrent{}).Where("info_hash = ?", tor.InfoHash).Update("removed_at", later).Error)
	require.NoError(t, e.db.Migrator().DropTable(&models.BrushTorrent{}))
	e.svc.releaseBrushRemoved(e.ctx, &sub)
	require.Len(t, e.linked(tv.ID), 1, "读不了刷流记录：这一轮不放开")

	require.NoError(t, e.db.AutoMigrate(&models.BrushTorrent{}))
	require.NoError(t, e.db.Create(&models.BrushTorrent{
		TaskID: task.ID, InfoHash: tor.InfoHash, SiteName: "hdsky", TorrentID: "91", DownloaderID: tor.DownloaderID,
		State: models.BrushTorrentRemoved, AddedAt: tor.CreatedAt, RemovedAt: &later,
	}).Error)
	e.svc.releaseBrushRemoved(e.ctx, &sub)
	assert.Empty(t, e.linked(tv.ID), "刷流删在再推以后：放开")
}
