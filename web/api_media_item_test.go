package web

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/sunerpy/pt-tools/global"
	"github.com/sunerpy/pt-tools/internal/media/hardlink"
	"github.com/sunerpy/pt-tools/internal/media/organize"
	"github.com/sunerpy/pt-tools/internal/media/subscribe"
	"github.com/sunerpy/pt-tools/internal/media/tmdb"
	"github.com/sunerpy/pt-tools/internal/media/transfer"
	"github.com/sunerpy/pt-tools/models"
	"github.com/sunerpy/pt-tools/thirdpart/downloader"
)

var mediaItemRoutes = []struct{ method, path string }{
	{http.MethodGet, "/api/media/items/movie/278"},
	{http.MethodGet, "/api/media/items/tv/1001/seasons/1"},
	{http.MethodGet, "/api/media/items/tv/1001/episode-groups"},
	{http.MethodPost, "/api/media/items/delete/preview"},
	{http.MethodPost, "/api/media/items/delete"},
	{http.MethodPost, "/api/media/items/delete/link-scan"},
	{http.MethodGet, "/api/media/link-scans/abc"},
	{http.MethodGet, "/api/media/calendar"},
}

func newMediaItemEnv(t *testing.T) *http.ServeMux {
	t.Helper()
	srv, mux := newSubscribeEnv(t)
	srv.registerMediaItemRoutes(mux)
	return mux
}

func TestMediaItemAPI_RequiresSessionAndService(t *testing.T) {
	mux := newMediaItemEnv(t)
	for _, c := range mediaItemRoutes {
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, httptest.NewRequest(c.method, c.path, nil))
		assert.Equal(t, http.StatusUnauthorized, w.Code, c.method+" "+c.path)
	}
	srv := setupServer(t)
	srv.mgr.StopAll()
	bare := http.NewServeMux()
	srv.registerMediaItemRoutes(bare)
	srv.sessions.put("sess-test", "admin")
	for _, c := range mediaItemRoutes {
		assert.Equal(t, http.StatusServiceUnavailable, serveAuthed(bare, c.method, c.path, "").Code, c.method+" "+c.path)
	}
}

// 条目详情、一季的每一集与订阅日历：只读；类型、编号、日期不对时 400，TMDB 上没有时 404。
func TestMediaItemAPI_Flow(t *testing.T) {
	mux := newMediaItemEnv(t)
	w := serveAuthed(mux, http.MethodGet, "/api/media/items/movie/278", "")
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	var d subscribe.ItemDetail
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &d))
	assert.Equal(t, "肖申克的救赎", d.Item.Title)
	assert.Equal(t, "tt0111161", d.Item.IMDbID)
	var raw map[string]any
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &raw))
	for _, k := range []string{"seasons", "subscriptions", "torrents", "recommendations", "errors"} {
		assert.IsType(t, []any{}, raw[k], "%s 给 [] 不给 null", k)
	}
	assert.Equal(t, http.StatusBadRequest, serveAuthed(mux, http.MethodGet, "/api/media/items/book/278", "").Code)
	assert.Equal(t, http.StatusBadRequest, serveAuthed(mux, http.MethodGet, "/api/media/items/movie/x", "").Code)
	assert.Equal(t, http.StatusNotFound, serveAuthed(mux, http.MethodGet, "/api/media/items/movie/999", "").Code)

	w = serveAuthed(mux, http.MethodPost, "/api/media/subscriptions", `{"media_type":"tv","tmdb_id":1001,"season":1}`)
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	w = serveAuthed(mux, http.MethodGet, "/api/media/items/tv/1001/seasons/1", "")
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	var season subscribe.SeasonDetail
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &season))
	require.Len(t, season.Episodes, 2)
	require.NotNil(t, season.Subscription)
	assert.Equal(t, http.StatusBadRequest, serveAuthed(mux, http.MethodGet, "/api/media/items/tv/1001/seasons/x", "").Code)
	assert.Equal(t, http.StatusBadRequest, serveAuthed(mux, http.MethodGet, "/api/media/items/tv/-1/seasons/1", "").Code)

	w = serveAuthed(mux, http.MethodGet, "/api/media/items/tv/1001/episode-groups", "")
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	var groups struct {
		Groups []tmdb.EpisodeGroupSummary `json:"groups"`
	}
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &groups))
	require.Len(t, groups.Groups, 1)
	assert.Equal(t, tmdb.EpisodeGroupSummary{ID: "5b11ba820e0a265a53000ce9", Name: "Absolute Order", Type: tmdb.EpisodeGroupAbsolute, GroupCount: 1, EpisodeCount: 2}, groups.Groups[0])
	w = serveAuthed(mux, http.MethodGet, "/api/media/items/tv/278/episode-groups", "")
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	assert.JSONEq(t, `{"groups":[]}`, w.Body.String(), "没有剧集组时给 []")
	assert.Equal(t, http.StatusBadRequest, serveAuthed(mux, http.MethodGet, "/api/media/items/tv/x/episode-groups", "").Code)
	assert.Equal(t, http.StatusBadRequest, serveAuthed(mux, http.MethodGet, "/api/media/items/tv/0/episode-groups", "").Code)
	assert.Equal(t, http.StatusNotFound, serveAuthed(mux, http.MethodGet, "/api/media/items/tv/999/episode-groups", "").Code)

	w = serveAuthed(mux, http.MethodGet, "/api/media/calendar?from=2026-01-01&to=2026-01-31", "")
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	var cal subscribe.Calendar
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &cal))
	assert.Equal(t, "2026-01-01", cal.From)
	require.Len(t, cal.Entries, 2)
	assert.Equal(t, "假综艺", cal.Entries[0].Title)
	assert.Equal(t, "第1期上", cal.Entries[0].Name)
	assert.Equal(t, http.StatusBadRequest, serveAuthed(mux, http.MethodGet, "/api/media/calendar?from=2026-1-1", "").Code)
	assert.Equal(t, http.StatusBadRequest, serveAuthed(mux, http.MethodGet, "/api/media/calendar?from=2026-01-01&to=2026-06-01", "").Code, "超过 62 天")
}

// noGuard 是什么都不保护的删种规则（这里只测接口）。
// itemDLs 是只有一台假下载器的下载器们（彻底删除要读得到下载器才删）。
type itemDLs struct{ dl *fakeDownloader }

func (d itemDLs) Get(context.Context, uint) (downloader.Downloader, models.DownloaderSetting, error) {
	return d.dl, models.DownloaderSetting{ID: 1, Name: "qb"}, nil
}

func (d itemDLs) ByName(ctx context.Context, _ string) (downloader.Downloader, models.DownloaderSetting, error) {
	return d.Get(ctx, 1)
}

func (d itemDLs) List(context.Context) ([]models.DownloaderSetting, error) {
	return []models.DownloaderSetting{{ID: 1, Name: "qb"}}, nil
}

type noGuard struct{}

func (noGuard) Check(downloader.Torrent) subscribe.Protection { return subscribe.Protection{} }
func (noGuard) Rules() []string                               { return []string{"保留标签"} }

// 删除一部片：预览列出库里的文件，执行逐条回结果；请求不对时 400。
func TestMediaItemAPI_Delete(t *testing.T) {
	srv, mux := newSubscribeEnv(t, func(c *subscribe.Config) {
		c.Deleter = organize.New(organize.Config{DB: c.DB})
		c.Guard = func(context.Context) (subscribe.Guard, error) { return noGuard{}, nil }
	})
	srv.registerMediaItemRoutes(mux)
	db := global.GlobalDB.DB
	require.NoError(t, db.AutoMigrate(&models.TorrentInfoArchive{}))
	target := filepath.Join(t.TempDir(), "肖申克的救赎 (1994).mkv")
	require.NoError(t, os.WriteFile(target, []byte("x"), 0o644))
	id, err := transfer.FileID(target)
	require.NoError(t, err)
	row := models.MediaTransferHistory{
		SourcePath: "/dl/s.mkv", TargetPath: target, TargetFileID: id, Mode: models.MediaModeCopy, MediaType: models.MediaKindMovie, TMDBID: 278,
		Status: models.MediaTransferDone, Size: 1,
	}
	require.NoError(t, db.Create(&row).Error)

	w := serveAuthed(mux, http.MethodPost, "/api/media/items/delete/preview", `{"media_type":"movie","tmdb_id":278}`)
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	var p subscribe.DeletePreview
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &p))
	require.Len(t, p.Files, 1)
	assert.Equal(t, row.ID, p.Files[0].ID)
	var raw map[string]any
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &raw))
	for _, k := range []string{"files", "torrents", "subscriptions", "issues", "errors"} {
		assert.IsType(t, []any{}, raw[k], "%s 给 [] 不给 null", k)
	}

	w = serveAuthed(mux, http.MethodPost, "/api/media/items/delete", fmt.Sprintf(`{"media_type":"movie","tmdb_id":278,"history_ids":[%d],"subscription":"keep"}`, row.ID))
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	var res subscribe.DeleteResult
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &res))
	require.Len(t, res.Steps, 1)
	assert.True(t, res.Steps[0].OK, res.Steps[0].Message)
	assert.NoFileExists(t, target)

	for _, c := range []struct{ path, body string }{
		{"/api/media/items/delete/preview", `{"media_type":"book","tmdb_id":1}`},
		{"/api/media/items/delete/preview", `{"media_type":"movie","tmdb_id":278,"x":1}`},
		{"/api/media/items/delete/preview", `{`},
		{"/api/media/items/delete", `{"media_type":"movie","tmdb_id":278,"subscription":"keep"}`},
		{"/api/media/items/delete", `{"media_type":"movie","tmdb_id":278,"torrents":[{"downloader_id":0,"hash":"x"}]}`},
	} {
		assert.Equal(t, http.StatusBadRequest, serveAuthed(mux, http.MethodPost, c.path, c.body).Code, c.body)
	}
}

// 彻底删除的查找：整理入库服务没在运行时 503；开始查找马上回任务，之后按编号看进度与结果（数组给 [] 不给 null）；编号不对 400、
// 不在了 404；请求体多了字段、范围不对 400；查找以后库里的文件变了，执行时 409，重新查找以后照常删。
func TestMediaItemAPI_LinkScan(t *testing.T) {
	var org *organize.Service
	fake := &fakeDownloader{name: "qb"}
	srv, mux := newSubscribeEnv(t, func(c *subscribe.Config) {
		org = organize.New(organize.Config{DB: c.DB, Downloaders: itemDLs{fake}})
		c.Deleter = org
		c.Guard = func(context.Context) (subscribe.Guard, error) { return noGuard{}, nil }
	})
	srv.registerMediaItemRoutes(mux)
	db := global.GlobalDB.DB
	require.NoError(t, db.AutoMigrate(&models.TorrentInfoArchive{}, &models.MediaPathMap{}, &models.MediaWatchDir{}, &models.MediaOrganizeSetting{},
		&models.MediaReplaceJournal{}, &models.DownloaderDirectory{}))
	dir := t.TempDir()
	record := func(name string) models.MediaTransferHistory {
		target := filepath.Join(dir, name)
		require.NoError(t, os.WriteFile(target, []byte(name), 0o644))
		id, err := transfer.FileID(target)
		require.NoError(t, err)
		row := models.MediaTransferHistory{
			SourcePath: "/dl/" + name, TargetPath: target, TargetFileID: id, Mode: models.MediaModeCopy, MediaType: models.MediaKindMovie, TMDBID: 278,
			Status: models.MediaTransferDone, Size: int64(len(name)),
		}
		require.NoError(t, db.Create(&row).Error)
		return row
	}
	row := record("肖申克的救赎 (1994).mkv")
	const body = `{"media_type":"movie","tmdb_id":278}`
	w := serveAuthed(mux, http.MethodPost, "/api/media/items/delete/link-scan", body)
	assert.Equal(t, http.StatusServiceUnavailable, w.Code, "整理入库服务没在运行")
	org.Start()
	t.Cleanup(org.Stop)

	scanOf := func() subscribe.ItemLinkScan {
		t.Helper()
		start := serveAuthed(mux, http.MethodPost, "/api/media/items/delete/link-scan", body)
		require.Equal(t, http.StatusOK, start.Code, start.Body.String())
		var scan subscribe.ItemLinkScan
		require.NoError(t, json.Unmarshal(start.Body.Bytes(), &scan))
		require.NotEmpty(t, scan.ID)
		var got *httptest.ResponseRecorder
		var derr error
		require.Eventually(t, func() bool {
			got = serveAuthed(mux, http.MethodGet, "/api/media/link-scans/"+scan.ID, "")
			if got.Code != http.StatusOK {
				return true
			}
			if derr = json.Unmarshal(got.Body.Bytes(), &scan); derr != nil {
				return true
			}
			return scan.Status == organize.LinkDone || scan.Status == organize.LinkFailed
		}, 10*time.Second, 20*time.Millisecond)
		require.Equal(t, http.StatusOK, got.Code, got.Body.String())
		require.NoError(t, derr)
		require.Equal(t, organize.LinkDone, scan.Status, scan.Error)
		var raw map[string]any
		require.NoError(t, json.Unmarshal(got.Body.Bytes(), &raw))
		for _, k := range []string{"targets", "linked", "unknown", "problems", "linked_torrents"} {
			assert.IsType(t, []any{}, raw[k], "%s 给 [] 不给 null", k)
		}
		return scan
	}
	scan := scanOf()
	require.Len(t, scan.Targets, 1)
	assert.Equal(t, []string{hardlink.Canon(row.TargetPath)}, scan.Targets[0].Known)

	assert.Equal(t, http.StatusNotFound, serveAuthed(mux, http.MethodGet, "/api/media/link-scans/nope", "").Code)
	assert.Equal(t, http.StatusBadRequest, serveAuthed(mux, http.MethodGet, "/api/media/link-scans/"+strings.Repeat("a", 65), "").Code)
	for _, bad := range []string{
		`{"media_type":"movie","tmdb_id":278,"x":1}`,
		`{"media_type":"book","tmdb_id":1}`,
		`{"media_type":"tv","tmdb_id":1,"season":1,"all_seasons":true}`,
		`{`,
	} {
		assert.Equal(t, http.StatusBadRequest, serveAuthed(mux, http.MethodPost, "/api/media/items/delete/link-scan", bad).Code, bad)
	}

	// 查找以后库里多了一个文件：要重新查找
	row2 := record("肖申克的救赎 (1994) - 2.mkv")
	purge := func(id string) *httptest.ResponseRecorder {
		return serveAuthed(mux, http.MethodPost, "/api/media/items/delete",
			fmt.Sprintf(`{"media_type":"movie","tmdb_id":278,"history_ids":[%d,%d],"purge":true,"link_scan_id":%q,"subscription":"keep"}`, row.ID, row2.ID, id))
	}
	w = purge(scan.ID)
	assert.Equal(t, http.StatusConflict, w.Code, w.Body.String())
	assert.FileExists(t, row.TargetPath)
	scan = scanOf()
	// 下载器读不到：判断不了别的种子在不在用这些文件，整次不做
	fake.listErr = errors.New("connection refused")
	w = purge(scan.ID)
	assert.Equal(t, http.StatusServiceUnavailable, w.Code, w.Body.String())
	assert.Contains(t, w.Body.String(), "读不到下载器「qb」的种子")
	assert.FileExists(t, row.TargetPath)
	fake.listErr = nil
	w = purge(scan.ID)
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	var res subscribe.DeleteResult
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &res))
	assert.Zero(t, res.Failed, "%+v", res.Steps)
	require.NotNil(t, res.Links)
	assert.NoFileExists(t, row.TargetPath)
	assert.NoFileExists(t, row2.TargetPath)
}
