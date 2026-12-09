package subscribe

import (
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"go.uber.org/zap/zaptest/observer"
	"gorm.io/gorm"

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

// 接过来的种子是追剧自己的（Adopted=false）：在追剧详情里点「不要这个种子」能拉黑，种子改成失败、这一集重新找。
// 对照：下载器里已经有、没接过来的（只是跳过）记成认领的，不能拉黑。
func TestTakenOverTorrentCanBeBlocked(t *testing.T) {
	for _, c := range []struct {
		name    string
		res     ptinternal.PushTorrentResult
		adopted bool
	}{
		{
			name: "从刷流接过来的",
			res: ptinternal.PushTorrentResult{
				Success: true, Skipped: true, TakenOver: true, Status: ptinternal.PushStatusDuplicate,
				Message: "刷流任务「hdsky 刷流」在做这个种子，接了过来：移到 /medias/initial/Tv",
			},
		},
		{
			name:    "下载器里已经有、没接过来的",
			res:     ptinternal.PushTorrentResult{Success: true, Skipped: true, Status: ptinternal.PushStatusDuplicate, Message: "种子已存在于下载器中"},
			adopted: true,
		},
	} {
		t.Run(c.name, func(t *testing.T) {
			e := newEnv(t)
			e.enable(nil)
			tv := e.sub(SubscriptionInput{MediaType: models.MediaKindTV, TMDBID: 100088, Season: 2})
			e.search.set(e.item("hdsky", "91", "The.Last.of.Us.S02E01.1080p.WEB-DL.H264-X", "", 3, 10))
			res := c.res
			res.TorrentHash = e.hashOf("91")
			e.pushRes = &res
			_, err := e.svc.SearchNow(e.ctx, tv.ID)
			require.NoError(t, err)
			rows := e.linked(tv.ID)
			require.Len(t, rows, 1)
			require.Equal(t, c.adopted, rows[0].Adopted)
			require.Equal(t, models.MediaSubTorrentDownloading, rows[0].Status)

			br, err := e.svc.BlockSubscriptionTorrent(e.ctx, tv.ID, rows[0].ID, BlockTorrentInput{Reason: "版本不对"})
			if c.adopted {
				require.ErrorIs(t, err, ErrInvalid)
				assert.Contains(t, err.Error(), "不能拉黑")
				assert.Equal(t, models.MediaSubTorrentDownloading, e.linked(tv.ID)[0].Status, "拉黑没成：种子照旧在下载")
				return
			}
			require.NoError(t, err)
			require.Len(t, br.Blocks, 1)
			assert.Equal(t, []string{"hdsky", "91"}, []string{br.Blocks[0].SiteName, br.Blocks[0].TorrentID})
			after := e.linked(tv.ID)
			require.Len(t, after, 1)
			assert.Equal(t, models.MediaSubTorrentFailed, after[0].Status)
			assert.Equal(t, "不要这个种子：版本不对", after[0].Message)
			assert.Equal(t, models.MediaEpisodeMissing, e.state(tv, 1), "这一集重新算缺的")
		})
	}
}

// failedRow 记一条失败的订阅种子（在下载器 1 里、记下的时间是 at）。
func failedRow(t *testing.T, e *env, subID uint, id, hash string, ep int, at time.Time) models.MediaSubscriptionTorrent {
	t.Helper()
	row := models.MediaSubscriptionTorrent{
		SubscriptionID: subID, SiteName: "hdsky", TorrentID: id, InfoHash: hash, Title: "T-" + id, Episode: ep, EpisodeEnd: ep,
		DownloaderID: 1, Status: models.MediaSubTorrentFailed, CreatedAt: at, UpdatedAt: at,
	}
	require.NoError(t, e.db.Create(&row).Error)
	return row
}

// brushRemovedAt 记一条刷流在 at 删掉这个种子的记录（下载器 1）。
func brushRemovedAt(t *testing.T, e *env, task *models.BrushTask, id, hash string, at time.Time) {
	t.Helper()
	require.NoError(t, e.db.Create(&models.BrushTorrent{
		TaskID: task.ID, InfoHash: hash, SiteName: "hdsky", TorrentID: id, DownloaderID: 1,
		State: models.BrushTorrentRemoved, AddedAt: at.Add(-time.Hour), RemovedAt: &at,
	}).Error)
}

// 放开被刷流删掉的种子时读不了、删不掉订阅的种子：读不了时这一轮一行都不动，下次照常放开；一行删不掉时写进日志、
// 接着看别的行（不因为一行出错停下），下次再删这一行。
func TestReleaseBrushRemovedDBErrors(t *testing.T) {
	e := newEnv(t)
	logs, obs := observer.New(zap.WarnLevel)
	e.svc.cfg.Logger = zap.New(logs).Sugar()
	tv := e.sub(SubscriptionInput{MediaType: models.MediaKindTV, TMDBID: 100088, Season: 2})
	task := &models.BrushTask{Name: "hdsky 刷流", SiteName: "hdsky", DownloaderID: 1}
	require.NoError(t, models.NewBrushRepository(e.db).SaveTask(task))
	at := e.Now().Add(-2 * time.Hour)
	a := failedRow(t, e, tv.ID, "91", "aaaa0000000000000000000000000000000000a1", 1, at)
	b := failedRow(t, e, tv.ID, "92", "bbbb0000000000000000000000000000000000b2", 2, at)
	brushRemovedAt(t, e, task, "91", a.InfoHash, at.Add(time.Minute))
	brushRemovedAt(t, e, task, "92", b.InfoHash, at.Add(time.Minute))
	sub := e.subRow(tv.ID)

	// 读不了失败的种子：一行都不动
	const readCB = "test:fail_failed_rows"
	require.NoError(t, e.db.Callback().Query().Before("gorm:query").Register(readCB, func(tx *gorm.DB) {
		if c, ok := tx.Statement.Clauses["WHERE"]; ok && strings.Contains(fmt.Sprint(c.Expression), "site_name NOT LIKE ?") {
			_ = tx.AddError(errors.New("disk I/O error"))
		}
	}))
	e.svc.releaseBrushRemoved(e.ctx, &sub)
	require.NoError(t, e.db.Callback().Query().Remove(readCB))
	assert.Len(t, e.linked(tv.ID), 2)
	require.Equal(t, 1, obs.FilterMessageSnippet("失败的种子失败").Len(), "读不了时写进日志")

	// 第一次删不掉：那一行留着，另一行照样删
	const delCB = "test:fail_delete_row"
	var deletes int
	require.NoError(t, e.db.Callback().Delete().Before("gorm:delete").Register(delCB, func(tx *gorm.DB) {
		if _, ok := tx.Statement.Model.(*models.MediaSubscriptionTorrent); ok {
			deletes++
			if deletes == 1 {
				_ = tx.AddError(errors.New("database is locked"))
			}
		}
	}))
	e.svc.releaseBrushRemoved(e.ctx, &sub)
	require.NoError(t, e.db.Callback().Delete().Remove(delCB))
	assert.Equal(t, 2, deletes, "一行删不掉以后接着删下一行")
	left := e.linked(tv.ID)
	require.Len(t, left, 1, "删掉了一行")
	assert.Equal(t, models.MediaSubTorrentFailed, left[0].Status)
	assert.Equal(t, 1, obs.FilterMessageSnippet("失败: database is locked").Len(), "删不掉时写进日志")

	// 下次照常删掉留下的那一行
	e.svc.releaseBrushRemoved(e.ctx, &sub)
	assert.Empty(t, e.linked(tv.ID))
}

// 认领时查辅种的原种子是不是刷流在管、读辅种记录出错：按「可能是刷流的」处理，不认领（最坏是追剧自己再下一份）。
// 原种子查不清时只跳过这个辅种；辅种记录读不出来时这一轮一个都不认领，下一轮照常认领。
func TestAdoptBrushReseedReadErrors(t *testing.T) {
	const (
		src    = "eeee0000000000000000000000000000000000f2"
		reseed = "dddd0000000000000000000000000000000000f2"
		plain  = "cccc0000000000000000000000000000000000f3"
	)
	setup := func(t *testing.T) (*env, *models.MediaSubscription, *observer.ObservedLogs) {
		e := newEnv(t)
		logs, obs := observer.New(zap.WarnLevel)
		e.svc.cfg.Logger = zap.New(logs).Sugar()
		sub := e.follow(func(in *SubscriptionInput) { in.LockVersion = off() })
		// 原种子是用户自己的（不是刷流推的）：辅种照常可以认领
		require.NoError(t, e.db.Create(&models.ReseedRecord{
			InfoHash: reseed, SiteName: "zmpt", SourceHash: src, DownloaderID: 1, State: models.ReseedDone,
		}).Error)
		e.dl.setTorrents(
			downloader.Torrent{InfoHash: reseed, Name: "Natural.High.S04E02.2023.1080p.TX.WEB-DL.H.264.DDP2.0-HHWEB", DateAdded: 1},
			downloader.Torrent{InfoHash: plain, Name: "Natural.High.S04E03.2023.1080p.TX.WEB-DL.H.264.DDP2.0-HHWEB", DateAdded: 2},
		)
		return e, sub, obs
	}
	t.Run("对照：原种子不是刷流的，辅种照常认领", func(t *testing.T) {
		e, sub, _ := setup(t)
		lg := e.ledger(sub)
		assert.Equal(t, models.MediaEpisodeDownloading, lg.row(2).State)
		assert.Equal(t, models.MediaEpisodeDownloading, lg.row(3).State)
	})
	t.Run("查不清原种子是不是刷流在管", func(t *testing.T) {
		e, sub, obs := setup(t)
		require.NoError(t, e.db.Migrator().DropTable(&models.BrushTorrent{}))
		lg := e.ledger(sub)
		assert.Equal(t, models.MediaEpisodeMissing, lg.row(2).State, "查不清就当作是刷流种子的辅种，不认领")
		assert.Equal(t, models.MediaEpisodeDownloading, lg.row(3).State, "不是辅种的照常认领")
		assert.Equal(t, 1, obs.FilterMessageSnippet("查辅种的原种子是不是刷流在管失败").Len())
	})
	t.Run("读不到辅种记录", func(t *testing.T) {
		e, sub, obs := setup(t)
		require.NoError(t, e.db.Migrator().DropTable(&models.ReseedRecord{}))
		lg := e.ledger(sub)
		assert.Equal(t, models.MediaEpisodeMissing, lg.row(2).State)
		assert.Equal(t, models.MediaEpisodeMissing, lg.row(3).State, "这一轮一个都不认领")
		assert.Empty(t, e.linked(sub.ID))
		assert.Equal(t, 1, obs.FilterMessageSnippet("读取辅种记录失败，这一轮不再认领").Len())

		// 辅种记录又读得出来（没有记录）：下一轮照常认领
		require.NoError(t, e.db.AutoMigrate(&models.ReseedRecord{}))
		lg = e.ledger(sub)
		assert.Equal(t, models.MediaEpisodeDownloading, lg.row(2).State)
		assert.Equal(t, models.MediaEpisodeDownloading, lg.row(3).State)
	})
}
