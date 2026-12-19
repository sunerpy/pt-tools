package web

import (
	"encoding/json"
	"errors"
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/sunerpy/pt-tools/global"
	"github.com/sunerpy/pt-tools/models"
	"github.com/sunerpy/pt-tools/thirdpart/downloader"
)

// #932 P3：刷流在不加种的时段里暂停的种子，交还给用户和删除任务之前先恢复。

// pausedRecord 记一个刷流暂停着的种子。
func (r *brushDeleteRig) pausedRecord(t *testing.T, dl, hash string) models.BrushTorrent {
	t.Helper()
	bt := r.record(t, dl, hash, models.BrushTorrentActive)
	ok, err := r.repo.MarkPaused(&bt, time.Now().Add(-time.Hour))
	require.NoError(t, err)
	require.True(t, ok)
	return bt
}

// 处理方式认 pause（大小写、空白规整）
func TestBrushAPI_OffHoursPause(t *testing.T) {
	_, mux, ds := newBrushServer(t)
	w := serveAuthed(mux, http.MethodPost, "/api/brush/tasks", brushBody("夜里停", ds.ID, func(m map[string]any) {
		m["run_windows"] = []map[string]any{{"days": []int{}, "start": "01:00", "end": "07:00"}}
		m["off_hours_incomplete"] = " Pause "
	}))
	require.Equal(t, http.StatusCreated, w.Code, w.Body.String())
	var created BrushTaskView
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &created))
	assert.Equal(t, models.BrushOffHoursPause, created.OffHoursIncomplete)
}

// 交给自动删种（默认）：先恢复刷流暂停着、还停着的（qBittorrent 4 的暂停、5 的停止），已经在下载的与用户自己暂停的不动，
// 再删任务。
func TestBrushDelete_HandoverResumesPaused(t *testing.T) {
	r := newBrushDeleteRig(t)
	qb := r.dls["qb"]
	qb.torrents = []downloader.Torrent{
		{ID: "p1", InfoHash: "p1", State: downloader.TorrentStopped},
		{ID: "p2", InfoHash: "p2", State: downloader.TorrentPaused},
		{ID: "back", InfoHash: "back", State: downloader.TorrentDownloading},
		{ID: "mine", InfoHash: "mine", State: downloader.TorrentPaused},
	}
	r.pausedRecord(t, "qb", "p1")
	r.pausedRecord(t, "qb", "p2")
	r.pausedRecord(t, "qb", "back")
	r.pausedRecord(t, "qb", "gone") // 已经不在下载器里
	r.record(t, "qb", "mine", models.BrushTorrentActive)

	code, body := r.serv(http.MethodDelete, r.path(""))
	require.Equal(t, http.StatusOK, code, body)
	assert.Equal(t, []string{"p1", "p2"}, qb.resumed)
	assert.False(t, r.taskExists(t))
}

// 恢复不了（恢复出错、下载器连不上或没启用）时任务不删，回 502 列出是哪几个；下载器已经从设置里删掉的没有可恢复的，不算失败。
// 没有暂停着的种子时不连下载器，直接删。
func TestBrushDelete_HandoverResumeFailuresLeaveTask(t *testing.T) {
	r := newBrushDeleteRig(t)
	qb := r.dls["qb"]
	qb.torrents = []downloader.Torrent{{ID: "p1", InfoHash: "p1", State: downloader.TorrentStopped}}
	qb.resumeErr = errors.New("boom")
	r.setting(t, "qb-down", downloader.DownloaderQBittorrent, true)
	r.setting(t, "qb-off", downloader.DownloaderQBittorrent, false)
	r.ids["ghost"] = 9999
	r.pausedRecord(t, "qb", "p1")
	r.pausedRecord(t, "qb-down", "d1")
	r.pausedRecord(t, "qb-off", "o1")
	r.pausedRecord(t, "ghost", "g1")

	code, body := r.serv(http.MethodDelete, r.path("?torrents=handover"))
	require.Equal(t, http.StatusBadGateway, code, body)
	got := decodeBrushDelete(t, body)
	assert.False(t, got.Success)
	assert.Equal(t, "有 3 个刷流暂停的种子没能恢复下载，任务没有删除", got.Error)
	byHash := map[string]string{}
	for _, f := range got.Failed {
		byHash[f.InfoHash] = f.DownloaderName + "｜" + f.Message
	}
	assert.Equal(t, "qb｜恢复下载失败: boom", byHash["p1"])
	assert.Contains(t, byHash["d1"], "qb-down｜没能恢复下载：下载器不可用")
	assert.Equal(t, "qb-off｜没能恢复下载：下载器 qb-off 未启用", byHash["o1"])
	assert.NotContains(t, byHash, "g1")
	assert.True(t, r.taskExists(t))

	// 下载器恢复正常、没启用的那台的种子不再暂停着以后，照常删除
	qb.resumeErr = nil
	require.NoError(t, global.GlobalDB.DB.Model(&models.BrushTorrent{}).Where("info_hash IN ?", []string{"d1", "o1"}).
		Update("paused_at", nil).Error)
	code, body = r.serv(http.MethodDelete, r.path(""))
	require.Equal(t, http.StatusOK, code, body)
	assert.False(t, r.taskExists(t))
}

// 选「保留」：刷流暂停着、还停着的先恢复再加保留标签；恢复不了时不加标签，这个种子算保留失败，任务不删。
func TestBrushDelete_KeepResumesPausedFirst(t *testing.T) {
	r := newBrushDeleteRig(t)
	qb := r.dls["qb"]
	qb.torrents = []downloader.Torrent{
		{ID: "p1", InfoHash: "p1", State: downloader.TorrentStopped},
		{ID: "mine", InfoHash: "mine", State: downloader.TorrentPaused},
	}
	r.pausedRecord(t, "qb", "p1")
	r.record(t, "qb", "mine", models.BrushTorrentActive)

	qb.resumeErr = errors.New("boom")
	code, body := r.serv(http.MethodDelete, r.path("?torrents=keep"))
	require.Equal(t, http.StatusBadGateway, code, body)
	got := decodeBrushDelete(t, body)
	require.Len(t, got.Failed, 1)
	assert.Equal(t, "p1", got.Failed[0].InfoHash)
	assert.Equal(t, "恢复刷流暂停的种子失败: boom", got.Failed[0].Message)
	assert.Equal(t, [][2]string{{"mine", models.KeepTag}}, qb.setTags, "恢复不了的不加保留标签；用户自己暂停的照常保留、不恢复")

	qb.resumeErr = nil
	qb.resumed = nil
	code, body = r.serv(http.MethodDelete, r.path("?torrents=keep"))
	require.Equal(t, http.StatusOK, code, body)
	assert.Equal(t, []string{"p1"}, qb.resumed)
	assert.Equal(t, [][2]string{{"mine", models.KeepTag}, {"p1", models.KeepTag}}, qb.setTags)
	assert.False(t, r.taskExists(t))
}

// 下载器页的「保留」：刷流暂停着、还停着的先恢复下载再交还；恢复不了时不加标签、不交还，报失败。
// 不是刷流暂停的（用户自己暂停的）不恢复。
func TestKeepTorrents_ResumesBrushPaused(t *testing.T) {
	server, fake, dlID := setupKeepServer(t, downloader.DownloaderQBittorrent, []downloader.Torrent{
		{ID: "p1", InfoHash: "p1", State: downloader.TorrentStopped},
		{ID: "mine", InfoHash: "mine", State: downloader.TorrentPaused},
	})
	repo := models.NewBrushRepository(global.GlobalDB.DB)
	bt := addKeepBrush(t, dlID, "p1")
	_, err := repo.MarkPaused(&bt, time.Now().Add(-time.Hour))
	require.NoError(t, err)
	addKeepBrush(t, dlID, "mine")

	fake.resumeErr = errors.New("boom")
	resp := runKeep(t, server, "keep", dlID, "p1")
	require.Equal(t, 1, resp.FailedCount, resp.Results)
	assert.Equal(t, "恢复刷流暂停的种子失败: boom", resp.Results[0].Message)
	assert.Empty(t, fake.setTags)
	var got models.BrushTorrent
	require.NoError(t, global.GlobalDB.DB.First(&got, bt.ID).Error)
	assert.Equal(t, models.BrushTorrentActive, got.State)

	fake.resumeErr = nil
	fake.resumed = nil
	resp = runKeep(t, server, "keep", dlID, "p1", "mine")
	require.Equal(t, 2, resp.SuccessCount, resp.Results)
	assert.Equal(t, []string{"p1"}, fake.resumed)
	require.NoError(t, global.GlobalDB.DB.First(&got, bt.ID).Error)
	assert.Equal(t, models.BrushTorrentGone, got.State)
}

// 校验、出错、移动这些状态会盖住刷流的暂停（#932 P3）：保留与删除任务时，刷流暂停过、不是明确在跑的都先恢复；
// 在下载、做种、排队的不调恢复。
func TestBrushPaused_OverlaidStatesResumeOnHandOver(t *testing.T) {
	t.Run("保留", func(t *testing.T) {
		server, fake, dlID := setupKeepServer(t, downloader.DownloaderQBittorrent, []downloader.Torrent{
			{ID: "chk", InfoHash: "chk", State: downloader.TorrentChecking},
			{ID: "run", InfoHash: "run", State: downloader.TorrentSeeding},
		})
		repo := models.NewBrushRepository(global.GlobalDB.DB)
		for _, h := range []string{"chk", "run"} {
			bt := addKeepBrush(t, dlID, h)
			ok, err := repo.MarkPaused(&bt, time.Now().Add(-time.Hour))
			require.NoError(t, err)
			require.True(t, ok)
		}
		resp := runKeep(t, server, "keep", dlID, "chk", "run")
		require.Equal(t, 2, resp.SuccessCount, resp.Results)
		assert.Equal(t, []string{"chk"}, fake.resumed)
	})
	t.Run("交给自动删种", func(t *testing.T) {
		r := newBrushDeleteRig(t)
		qb := r.dls["qb"]
		qb.torrents = []downloader.Torrent{
			{ID: "err", InfoHash: "err", State: downloader.TorrentError},
			{ID: "mov", InfoHash: "mov", State: downloader.TorrentUnknown},
			{ID: "q", InfoHash: "q", State: downloader.TorrentQueued},
		}
		for _, h := range []string{"err", "mov", "q"} {
			r.pausedRecord(t, "qb", h)
		}
		code, body := r.serv(http.MethodDelete, r.path(""))
		require.Equal(t, http.StatusOK, code, body)
		assert.Equal(t, []string{"err", "mov"}, qb.resumed)
		assert.False(t, r.taskExists(t))
	})
}
