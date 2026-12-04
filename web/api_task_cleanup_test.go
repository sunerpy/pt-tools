package web

import (
	"bytes"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	"github.com/sunerpy/pt-tools/internal/taskrecord"
	"github.com/sunerpy/pt-tools/models"
	"github.com/sunerpy/pt-tools/scheduler"
	"github.com/sunerpy/pt-tools/thirdpart/downloader"
)

// newTaskCleanupEnv 建一个带下载器 qb1 的服务（经真实路由、带登录会话），qb1 里是 torrents（listErr 不为空时读不出列表）。
func newTaskCleanupEnv(t *testing.T, torrents []downloader.Torrent, listErr error) (*gorm.DB, http.Handler) {
	t.Helper()
	srv, db := setupTestServer(t)
	require.NoError(t, db.AutoMigrate(&models.TorrentInfo{}, &models.TorrentInfoArchive{}))
	require.NoError(t, db.Create(&models.SettingsGlobal{DownloadDir: "downloads"}).Error)

	fake := &fakeDownloader{torrents: torrents, listErr: listErr}
	mgr := scheduler.NewManager()
	t.Cleanup(mgr.StopAll)
	dm := mgr.GetDownloaderManager()
	dm.RegisterFactory(downloader.DownloaderQBittorrent, func(_ downloader.DownloaderConfig, name string) (downloader.Downloader, error) {
		fake.name, fake.dlType = name, downloader.DownloaderQBittorrent
		return fake, nil
	})
	require.NoError(t, dm.RegisterConfig("qb1", downloader.NewGenericConfig(downloader.DownloaderQBittorrent, "http://qb1", "u", "p", true), true))
	require.NoError(t, db.Create(&models.DownloaderSetting{Name: "qb1", Type: "qbittorrent", URL: "http://qb1", Enabled: true}).Error)
	srv.mgr = mgr
	srv.sessions.put("sess-test", "admin")
	return db, srv.buildHandler()
}

// serveTask 带着登录会话经真实路由发一个请求。
func serveTask(h http.Handler, method, path, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, bytes.NewBufferString(body))
	req.Header.Set("Content-Type", "application/json")
	req.AddCookie(&http.Cookie{Name: "session", Value: "sess-test"})
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)
	return w
}

func taskRow(t *testing.T, db *gorm.DB, ti models.TorrentInfo, at time.Time) models.TorrentInfo {
	t.Helper()
	require.NoError(t, db.Create(&ti).Error)
	if !at.IsZero() {
		require.NoError(t, db.Model(&models.TorrentInfo{}).Where("id = ?", ti.ID).
			UpdateColumns(map[string]any{"created_at": at, "updated_at": at}).Error)
	}
	return ti
}

func taskExists(t *testing.T, db *gorm.DB, model any, id uint) bool {
	t.Helper()
	var n int64
	require.NoError(t, db.Model(model).Where("id = ?", id).Count(&n).Error)
	return n == 1
}

// 勾选删除：没推送过的删掉，已推送的看下载器——种子已经不在的删掉，还在的留着并写明原因。只删记录，不碰下载器。
func TestApiDeleteTasks_PushedRecordsFollowDownloader(t *testing.T) {
	db, h := newTaskCleanupEnv(t, []downloader.Torrent{{ID: "livehash", InfoHash: "livehash"}}, nil)
	pushed := true
	live := taskRow(t, db, models.TorrentInfo{SiteName: "s", TorrentID: "1", Title: "还在做种", IsPushed: &pushed, TorrentHash: strPtr("livehash"), DownloaderName: "qb1"}, time.Time{})
	gone := taskRow(t, db, models.TorrentInfo{SiteName: "s", TorrentID: "2", Title: "种子已删", IsPushed: &pushed, TorrentHash: strPtr("gonehash"), DownloaderName: "qb1"}, time.Time{})
	unpushed := taskRow(t, db, models.TorrentInfo{SiteName: "s", TorrentID: "3", Title: "没推送"}, time.Time{})

	body := `{"ids":[` + jsonIDs(live.ID, gone.ID, unpushed.ID) + `]}`
	w := serveTask(h, http.MethodPost, "/api/tasks/batch-delete", body)
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	var resp DeleteTasksResponse
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
	assert.Equal(t, 2, resp.Success)
	assert.Equal(t, 1, resp.Failed)
	assert.Equal(t, []uint{live.ID}, resp.FailedIDs)
	require.Len(t, resp.FailedErrors, 1)
	assert.Contains(t, resp.FailedErrors[0], "还在做种: 种子还在下载器里")
	assert.Equal(t, []taskrecord.KeptCount{{Reason: "in_downloader", Text: "种子还在下载器里，免费结束暂停、自动删种和 H&R 保护要靠这条记录认出它", Count: 1}}, resp.Kept)
	assert.Empty(t, resp.DownloaderErrors)
	assert.True(t, taskExists(t, db, &models.TorrentInfo{}, live.ID))
	assert.False(t, taskExists(t, db, &models.TorrentInfo{}, gone.ID))
	assert.False(t, taskExists(t, db, &models.TorrentInfo{}, unpushed.ID))

	tooMany := make([]uint, maxDeleteTaskIDs+1)
	for i := range tooMany {
		tooMany[i] = uint(i + 1)
	}
	w = serveTask(h, http.MethodPost, "/api/tasks/batch-delete", `{"ids":[`+jsonIDs(tooMany...)+`]}`)
	assert.Equal(t, http.StatusBadRequest, w.Code)
}

func jsonIDs(ids ...uint) string {
	b, _ := json.Marshal(ids)
	return string(b[1 : len(b)-1])
}

// 按时间清理：先预览（不删），再真删；任务列表与归档都清，还在下载器里的、没到天数的留着。
func TestApiTaskCleanup_PreviewThenRun(t *testing.T) {
	db, h := newTaskCleanupEnv(t, []downloader.Torrent{{ID: "livehash", InfoHash: "livehash"}}, nil)
	pushed := true
	old := time.Now().AddDate(0, 0, -45)
	oldUnpushed := taskRow(t, db, models.TorrentInfo{SiteName: "s", TorrentID: "1"}, old)
	oldGone := taskRow(t, db, models.TorrentInfo{SiteName: "s", TorrentID: "2", IsPushed: &pushed, TorrentHash: strPtr("gonehash")}, old)
	oldLive := taskRow(t, db, models.TorrentInfo{SiteName: "s", TorrentID: "3", IsPushed: &pushed, TorrentHash: strPtr("livehash")}, old)
	recent := taskRow(t, db, models.TorrentInfo{SiteName: "s", TorrentID: "4"}, time.Now().AddDate(0, 0, -5))
	arch := models.TorrentInfoArchive{SiteName: "s", TorrentID: "5", IsPushed: &pushed, TorrentHash: strPtr("archgone"), OriginalCreatedAt: old, OriginalUpdatedAt: old}
	require.NoError(t, db.Create(&arch).Error)

	w := serveTask(h, http.MethodPost, "/api/tasks/cleanup", `{"older_than_days":30,"include_archive":true,"dry_run":true}`)
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	var preview taskCleanupResponse
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &preview))
	assert.True(t, preview.DryRun)
	assert.Equal(t, 30, preview.OlderThanDays)
	assert.Equal(t, 1, preview.Active.Unpushed)
	assert.Equal(t, 1, preview.Active.Gone)
	assert.Equal(t, 1, preview.Archive.Gone)
	assert.Equal(t, 3, preview.Deleted)
	assert.Equal(t, 1, preview.KeptTotal)
	assert.Equal(t, 1, preview.ActiveRecent, "30 天以内有变动的一条不在范围里")
	assert.Zero(t, preview.ArchiveRecent)
	assert.Contains(t, w.Body.String(), `"active_recent":1`)
	assert.True(t, taskExists(t, db, &models.TorrentInfo{}, oldUnpushed.ID), "预览不删")

	w = serveTask(h, http.MethodPost, "/api/tasks/cleanup", `{"older_than_days":30,"include_archive":true,"dry_run":false}`)
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	var done taskCleanupResponse
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &done))
	assert.False(t, done.DryRun)
	assert.Equal(t, 3, done.Deleted)
	assert.False(t, taskExists(t, db, &models.TorrentInfo{}, oldUnpushed.ID))
	assert.False(t, taskExists(t, db, &models.TorrentInfo{}, oldGone.ID))
	assert.False(t, taskExists(t, db, &models.TorrentInfoArchive{}, arch.ID))
	assert.True(t, taskExists(t, db, &models.TorrentInfo{}, oldLive.ID))
	assert.True(t, taskExists(t, db, &models.TorrentInfo{}, recent.ID))
}

// 下载器读不出种子列表：已推送的这次都留着，没推送过的照删，响应里写明哪台下载器出错。
func TestApiTaskCleanup_DownloaderErrorKeepsPushed(t *testing.T) {
	db, h := newTaskCleanupEnv(t, nil, errors.New("dial tcp 10.0.0.2:8080: connection refused"))
	pushed := true
	old := time.Now().AddDate(0, 0, -45)
	unpushed := taskRow(t, db, models.TorrentInfo{SiteName: "s", TorrentID: "1"}, old)
	gone := taskRow(t, db, models.TorrentInfo{SiteName: "s", TorrentID: "2", IsPushed: &pushed, TorrentHash: strPtr("h")}, old)

	w := serveTask(h, http.MethodPost, "/api/tasks/cleanup", `{"older_than_days":30}`)
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	var resp taskCleanupResponse
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
	assert.Equal(t, 1, resp.Deleted)
	require.Len(t, resp.DownloaderErrors, 1)
	assert.Equal(t, "qb1", resp.DownloaderErrors[0].Name)
	assert.Contains(t, resp.DownloaderErrors[0].Error, "connection refused")
	assert.Equal(t, taskrecord.ReasonUnverified, resp.Kept[0].Reason)
	assert.False(t, taskExists(t, db, &models.TorrentInfo{}, unpushed.ID))
	assert.True(t, taskExists(t, db, &models.TorrentInfo{}, gone.ID))
}

func TestApiTaskCleanup_Validation(t *testing.T) {
	_, h := newTaskCleanupEnv(t, nil, nil)
	for name, body := range map[string]string{
		"没写天数":    `{}`,
		"天数太大":    `{"older_than_days":3651}`,
		"未知字段":    `{"older_than_days":30,"all":true}`,
		"不是 JSON": `{`,
	} {
		w := serveTask(h, http.MethodPost, "/api/tasks/cleanup", body)
		assert.Equal(t, http.StatusBadRequest, w.Code, name)
	}
	w := serveTask(h, http.MethodGet, "/api/tasks/cleanup", "")
	assert.Equal(t, http.StatusMethodNotAllowed, w.Code)

	// 没登录不能清理
	req, _ := http.NewRequest(http.MethodPost, "/api/tasks/cleanup", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	assert.Equal(t, http.StatusUnauthorized, rec.Code)
}

func TestApiTaskCleanupSettings(t *testing.T) {
	prev := taskrecord.LastAutoRun()
	t.Cleanup(func() { taskrecord.SetLastAutoRun(prev) })
	taskrecord.SetLastAutoRun(nil)
	_, h := newTaskCleanupEnv(t, nil, nil)
	get := func() int {
		w := serveTask(h, http.MethodGet, "/api/tasks/cleanup/settings", "")
		require.Equal(t, http.StatusOK, w.Code, w.Body.String())
		var s struct {
			RetentionDays int `json:"retention_days"`
		}
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &s))
		return s.RetentionDays
	}
	assert.Equal(t, models.DefaultTaskRecordRetentionDays, get(), "默认开启，保留 30 天")

	w := serveTask(h, http.MethodPut, "/api/tasks/cleanup/settings", `{"retention_days":0}`)
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	assert.JSONEq(t, `{"retention_days":0,"last_auto_run":null}`, w.Body.String(), "这次启动以来还没自动清理过")
	assert.Zero(t, get())

	for name, body := range map[string]string{
		"没写": `{}`, "负数": `{"retention_days":-1}`, "太大": `{"retention_days":3651}`, "未知字段": `{"retention_days":7,"x":1}`,
	} {
		assert.Equal(t, http.StatusBadRequest, serveTask(h, http.MethodPut, "/api/tasks/cleanup/settings", body).Code, name)
	}
	assert.Zero(t, get(), "改失败不动原值")
	w = serveTask(h, http.MethodDelete, "/api/tasks/cleanup/settings", "")
	assert.Equal(t, http.StatusMethodNotAllowed, w.Code)
}

// 设置里带上次自动清理的结果：网页据此写明上次什么时候删了多少、留着多少。
func TestApiTaskCleanupSettings_LastAutoRun(t *testing.T) {
	prev := taskrecord.LastAutoRun()
	t.Cleanup(func() { taskrecord.SetLastAutoRun(prev) })
	_, h := newTaskCleanupEnv(t, nil, nil)
	at := time.Date(2026, 12, 4, 15, 37, 0, 0, time.UTC)
	taskrecord.SetLastAutoRun(taskrecord.AutoRunOf(at, 30, &taskrecord.Report{
		Active:  taskrecord.Counts{Unpushed: 452},
		Archive: taskrecord.Counts{Unpushed: 584, Gone: 724},
		Kept:    map[taskrecord.Reason]int{taskrecord.ReasonInDownloader: 159},
	}, nil))

	w := serveTask(h, http.MethodGet, "/api/tasks/cleanup/settings", "")
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	assert.JSONEq(t, `{"retention_days":30,"last_auto_run":{"at":"2026-12-04T15:37:00Z","older_than_days":30,`+
		`"active":{"unpushed":452,"gone":0},"archive":{"unpushed":584,"gone":724},"deleted":1760,"kept_total":159,`+
		`"kept":[{"reason":"in_downloader","text":"`+taskrecord.ReasonInDownloader.Text()+`","count":159}],"downloader_errors":0}}`,
		w.Body.String())
}
