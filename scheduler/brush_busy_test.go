package scheduler

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	"github.com/sunerpy/pt-tools/models"
	v2 "github.com/sunerpy/pt-tools/site/v2"
	"github.com/sunerpy/pt-tools/thirdpart/downloader"
)

// brushDoneRig 是一个分享率达到 2 就连数据删的刷流任务，下载器里有一个已经达到的种子 done（内容在 /dl/Movie）。
func brushDoneRig(t *testing.T) (*brushRig, *models.BrushTask) {
	t.Helper()
	r := newBrushRig(t)
	task := r.task(t, func(bt *models.BrushTask) { bt.RemoveRatio = 2; bt.Enabled = false; bt.RemoveWithData = true })
	require.NoError(t, models.NewBrushRepository(r.db.DB).RecordAdded(&models.BrushTorrent{
		TaskID: task.ID, InfoHash: "done", SiteName: "hdsky", TorrentID: "done", Title: "T-done",
		AddedAt: r.clock.Now().Add(-time.Hour), State: models.BrushTorrentActive, DownloaderID: 1,
	}, "2026-10-06"))
	r.dl.torrents = []downloader.Torrent{
		{ID: "id-done", InfoHash: "done", Tags: models.BrushTaskTag(task.ID), Progress: 1, Ratio: 2.5, ContentPath: "/dl/Movie"},
	}
	return r, task
}

// addRunningReseed 在 1 号下载器里建一个进行中的辅种任务（新种子还没加进下载器），原种子是 src。
func addRunningReseed(t *testing.T, r *brushRig, src string) { addRunningReseedOn(t, r, 1, src) }

// addRunningReseedOn 在 dlID 号下载器里建一个进行中的辅种任务，原种子是 src。
func addRunningReseedOn(t *testing.T, r *brushRig, dlID uint, src string) {
	t.Helper()
	job := models.TorrentTransferJob{
		Kind: models.JobKindReseed, SourceDownloaderID: dlID, TargetDownloaderID: dlID, InfoHash: "newhash", State: models.TransferExported,
	}
	require.NoError(t, r.db.DB.Create(&job).Error)
	require.NoError(t, r.db.DB.Create(&models.ReseedRecord{
		InfoHash: "newhash", SiteName: "ourbits", TorrentID: "9", SourceHash: src, DownloaderID: dlID, Name: "N", State: models.ReseedQueued, JobID: &job.ID,
	}).Error)
}

// 刷流删种：有进行中的辅种任务要用它的数据（它是原种子）时这一轮不删，任务结束以后照常删。
func TestBrushKeepsSourceOfRunningReseed(t *testing.T) {
	r, task := brushDoneRig(t)
	addRunningReseed(t, r, "done")

	res, err := r.mon.RunTask(context.Background(), task.ID)
	require.NoError(t, err)
	assert.Empty(t, r.dl.removedSingle, "辅种任务还要用它的数据")
	assert.Zero(t, res.Removed)
	rows, _, err := models.NewBrushRepository(r.db.DB).ListRuns(task.ID, 10, 0)
	require.NoError(t, err)
	require.NotEmpty(t, rows)
	assert.Contains(t, stepTexts(rows[0], brushStepSkip), "T-done：有进行中的辅种任务（「N」）要用它的数据，任务结束以后再判断")

	require.NoError(t, r.db.DB.Model(&models.TorrentTransferJob{}).Where("info_hash = ?", "newhash").Update("state", models.TransferRolledBack).Error)
	r.clock.Advance(10 * time.Minute)
	_, err = r.mon.RunTask(context.Background(), task.ID)
	require.NoError(t, err)
	assert.Equal(t, []string{"id-done"}, r.dl.removedSingle, "任务结束以后照常删")
}

// 删除锁里刚有了要用它数据的辅种任务（一轮开头还没有）：也不删。
func TestBrushKeepsSourceOfReseedStartedDuringRound(t *testing.T) {
	r, task := brushDoneRig(t)
	r.mon.beforeRemoveLock = func(models.BrushTorrent) { addRunningReseed(t, r, "done") }

	_, err := r.mon.RunTask(context.Background(), task.ID)
	require.NoError(t, err)
	assert.Empty(t, r.dl.removedSingle)
}

// 要连数据删时，删除锁里重新看一遍：一轮开头的列表里还没有、后来才加进来的辅种还用着这份数据时只删种子。
func TestBrushRechecksSharedDataBeforeRemoving(t *testing.T) {
	r, task := brushDoneRig(t)
	r.mon.beforeRemoveLock = func(models.BrushTorrent) {
		r.dl.torrents = append(r.dl.torrents, downloader.Torrent{ID: "id-new", InfoHash: "new", Tags: "ourbits,pt-tools-reseed", Progress: 1, ContentPath: "/dl/Movie"})
	}

	res, err := r.mon.RunTask(context.Background(), task.ID)
	require.NoError(t, err)
	assert.Equal(t, []string{"id-done"}, r.dl.removedSingle)
	assert.Equal(t, []bool{false}, r.dl.removeDataFlags, "刚加进来的辅种还用着数据")
	assert.Equal(t, 1, res.Removed)
}

// 任务换了下载器：旧下载器里的种子按它所在的下载器看进行中的辅种任务。
func TestBrushKeepsSourceOfRunningReseedInPreviousDownloader(t *testing.T) {
	r := newBrushRig(t)
	old := newSchedFakeDownloader("qb-old")
	r.mon.cfg.Downloaders = BrushDownloadersFunc(func(id uint) (downloader.Downloader, string, error) {
		switch id {
		case 1:
			return r.dl, "qb", nil
		case 9:
			return old, "qb-old", nil
		}
		return nil, "", errors.New("no such downloader")
	})
	task := r.task(t, func(bt *models.BrushTask) { bt.RemoveRatio = 2; bt.Enabled = false; bt.RemoveWithData = true })
	require.NoError(t, models.NewBrushRepository(r.db.DB).RecordAdded(&models.BrushTorrent{
		TaskID: task.ID, InfoHash: "done", SiteName: "hdsky", TorrentID: "done", Title: "T-done",
		AddedAt: r.clock.Now().Add(-time.Hour), State: models.BrushTorrentActive, DownloaderID: 9,
	}, "2026-10-06"))
	old.torrents = []downloader.Torrent{
		{ID: "id-done", InfoHash: "done", Tags: models.BrushTaskTag(task.ID), Progress: 1, Ratio: 2.5, ContentPath: "/dl/Movie"},
	}
	addRunningReseedOn(t, r, 9, "done")

	_, err := r.mon.RunTask(context.Background(), task.ID)
	require.NoError(t, err)
	assert.Empty(t, old.removedSingle, "旧下载器里的辅种任务还要用它的数据")
}

// 删除前读不到进行中的辅种任务，或者重新读种子列表失败：这一轮不删，记一条错误。
func TestBrushKeepsTorrentWhenRecheckFails(t *testing.T) {
	t.Run("读不到进行中的辅种任务", func(t *testing.T) {
		r, task := brushDoneRig(t)
		orig := pendingReseedSources
		pendingReseedSources = func(*gorm.DB, uint) (map[string]string, error) {
			return nil, fmt.Errorf("读取进行中的辅种任务失败: %w", errors.New("boom"))
		}
		t.Cleanup(func() { pendingReseedSources = orig })

		res, err := r.mon.RunTask(context.Background(), task.ID)
		require.NoError(t, err)
		assert.Empty(t, r.dl.removedSingle)
		assert.Contains(t, res.Errors, "删除 T-done 前读取进行中的辅种任务失败: boom")
	})
	t.Run("重新读种子失败", func(t *testing.T) {
		r, task := brushDoneRig(t)
		r.mon.beforeRemoveLock = func(models.BrushTorrent) { r.dl.getAllErr = errors.New("boom") }

		res, err := r.mon.RunTask(context.Background(), task.ID)
		require.NoError(t, err)
		assert.Empty(t, r.dl.removedSingle)
		assert.Contains(t, res.Errors, "删除 T-done 前重新读种子失败: boom")
	})
}

// 以前的版本写的刷流记录没有下载器编号（按任务的下载器算）：同样看进行中的辅种任务。
func TestBrushKeepsSourceOfRunningReseedLegacyRow(t *testing.T) {
	r, task := brushDoneRig(t)
	require.NoError(t, r.db.DB.Model(&models.BrushTorrent{}).Where("info_hash = ?", "done").Update("downloader_id", 0).Error)
	addRunningReseed(t, r, "done")

	_, err := r.mon.RunTask(context.Background(), task.ID)
	require.NoError(t, err)
	assert.Empty(t, r.dl.removedSingle)
}

// 同一份数据的两个刷流种子这一轮都要删：先删的只删种子（另一个还用着数据），后删的连数据删（删除前重新读的列表里还有先删的那个，
// 它已经删掉了，不算）。
func TestBrushRemovesBothSharingTorrentsSameRound(t *testing.T) {
	r, task := brushDoneRig(t)
	require.NoError(t, models.NewBrushRepository(r.db.DB).RecordAdded(&models.BrushTorrent{
		TaskID: task.ID, InfoHash: "done2", SiteName: "hdsky", TorrentID: "done2", Title: "T-done2",
		AddedAt: r.clock.Now().Add(-time.Hour), State: models.BrushTorrentActive, DownloaderID: 1,
	}, "2026-10-06"))
	r.dl.torrents = append(r.dl.torrents, downloader.Torrent{
		ID: "id-done2", InfoHash: "done2", Tags: models.BrushTaskTag(task.ID), Progress: 1, Ratio: 2.5, ContentPath: "/dl/Movie",
	})

	res, err := r.mon.RunTask(context.Background(), task.ID)
	require.NoError(t, err)
	assert.Equal(t, 2, res.Removed)
	assert.ElementsMatch(t, []string{"id-done", "id-done2"}, r.dl.removedSingle)
	assert.Equal(t, []bool{false, true}, r.dl.removeDataFlags, "先删的只删种子，后删的连数据删")
}

// 同一个站点的两个刷流任务推往不同的下载器：一个被放置闸门拒绝，另一个照常挑这个种子（闸门只拦推往别处的）。
func TestBrushPlacedPerDownloader(t *testing.T) {
	r := newBrushRig(t)
	r.mon.notePlaced(r.siteName, 9, "1")
	task := r.task(t, func(bt *models.BrushTask) { bt.MaxDownloading = 5 })
	r.addItem(t, "1", func(i *v2.TorrentItem) { i.Leechers = 90 })

	res, err := r.mon.RunTask(context.Background(), task.ID)
	require.NoError(t, err)
	assert.Equal(t, 1, res.Added, "推往 1 号下载器的任务不看推往 9 号时记下的")
	assert.Equal(t, []string{"1"}, r.site.downloads)
}

// 一轮开头和别的种子共用数据、进删除锁以前那个种子被删了：按锁里重新读到的列表判断，连数据删（不然这份数据谁也不删）。
func TestBrushRemovesDataWhenSharerGoneBeforeLock(t *testing.T) {
	r, task := brushDoneRig(t)
	r.dl.torrents = append(r.dl.torrents, downloader.Torrent{ID: "id-other", InfoHash: "other", Tags: "other-tool", Progress: 1, ContentPath: "/dl/Movie"})
	r.mon.beforeRemoveLock = func(models.BrushTorrent) { r.dl.torrents = r.dl.torrents[:1] }

	res, err := r.mon.RunTask(context.Background(), task.ID)
	require.NoError(t, err)
	assert.Equal(t, []string{"id-done"}, r.dl.removedSingle)
	assert.Equal(t, []bool{true}, r.dl.removeDataFlags)
	rows, _, err := models.NewBrushRepository(r.db.DB).ListRuns(task.ID, 10, 0)
	require.NoError(t, err)
	require.NotEmpty(t, rows)
	for _, s := range stepTexts(rows[0], brushStepRemove) {
		assert.NotContains(t, s, "保留数据")
	}
	assert.Equal(t, 1, res.Removed)
}

// 按删除锁里重新读到的任务编号删：Transmission 重启以后编号会变，一轮开头读到的编号可能已经是别的种子。
func TestBrushRemovesByFreshID(t *testing.T) {
	r, task := brushDoneRig(t)
	r.mon.beforeRemoveLock = func(models.BrushTorrent) { r.dl.torrents[0].ID = "id-after-restart" }

	_, err := r.mon.RunTask(context.Background(), task.ID)
	require.NoError(t, err)
	assert.Equal(t, []string{"id-after-restart"}, r.dl.removedSingle)
}

// 删除锁里只读一次整张列表，判断共用沿用锁外读好的文件列表：qBittorrent 不建子文件夹的种子放在同一目录时，
// 锁里不再把同目录的种子的文件列表读一遍。
func TestBrushRecheckReusesFileLists(t *testing.T) {
	r, task := brushDoneRig(t)
	flatTag := models.BrushTaskTag(task.ID)
	r.dl.torrents = []downloader.Torrent{
		{ID: "id-done", InfoHash: "done", Tags: flatTag, Progress: 1, Ratio: 2.5, SavePath: "/dl", ContentPath: "/dl"},
		{ID: "id-u1", InfoHash: "u1", Tags: "other", Progress: 1, SavePath: "/dl", ContentPath: "/dl"},
		{ID: "id-u2", InfoHash: "u2", Tags: "other", Progress: 1, SavePath: "/dl", ContentPath: "/dl"},
	}
	r.dl.files = map[string][]downloader.TorrentFile{
		"id-done": {{Name: "a.mkv"}}, "id-u1": {{Name: "x.mkv"}}, "id-u2": {{Name: "y.mkv"}},
	}
	lists := 0
	r.mon.beforeRemoveLock = func(models.BrushTorrent) { lists = r.dl.listCalls }

	_, err := r.mon.RunTask(context.Background(), task.ID)
	require.NoError(t, err)
	assert.Equal(t, []bool{true}, r.dl.removeDataFlags, "同目录的种子文件都不一样，连数据删")
	assert.Equal(t, 1, r.dl.listCalls-lists, "锁里只读一次整张列表")
	assert.Zero(t, r.dl.lockedFileCalls, "锁里不再读文件列表")
}
