package web

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/sunerpy/pt-tools/global"
	"github.com/sunerpy/pt-tools/internal/freewatch"
	"github.com/sunerpy/pt-tools/models"
	"github.com/sunerpy/pt-tools/scheduler"
	v2 "github.com/sunerpy/pt-tools/site/v2"
)

// newFreeWatchSearchEnv 建搜索订阅的测试服务：hdsky 能等免费、有分类配置；Search 回 hdsky 的 items。
func newFreeWatchSearchEnv(t *testing.T, items []v2.TorrentItem) (*http.ServeMux, uint, *freewatch.Service) {
	t.Helper()
	srv := setupServer(t)
	srv.mgr.StopAll()
	db := global.GlobalDB.DB
	require.NoError(t, db.AutoMigrate(&models.FreeWatch{}, &models.DownloaderSetting{}, &models.SiteSetting{}, &models.FreeWatchSetting{},
		&models.FreeWatchUsage{}, &models.FreeWatchSearch{}, &models.TorrentInfo{}, &models.TorrentInfoArchive{}, &models.MediaTorrentBlock{}))
	dl := models.DownloaderSetting{Name: "qb", Type: "qbittorrent", URL: "http://qb", Enabled: true}
	require.NoError(t, db.Create(&dl).Error)
	require.NoError(t, db.Create(&models.SiteSetting{Name: "hdsky", Enabled: true, AuthMethod: "cookie"}).Error)
	site := &detailSite{mockSearchSiteForAPI: mockSearchSiteForAPI{id: "hdsky", name: "HDSky", kind: v2.SiteNexusPHP}, detail: true}
	svc := freewatch.New(freewatch.Config{
		DB: db,
		Site: func(name string) v2.Site {
			if name == "hdsky" {
				return site
			}
			return nil
		},
		Fresh: func(context.Context, v2.Site, string, string, time.Time) *v2.PromotionSnapshot { return nil },
		Search: func(_ context.Context, q v2.MultiSiteSearchQuery) (*v2.MultiSiteSearchResult, error) {
			return &v2.MultiSiteSearchResult{Items: items}, nil
		},
	})
	srv.mgr.SetFreeWatchWorker(scheduler.NewFreeWatchWorker(svc, time.Hour))
	mux := http.NewServeMux()
	srv.registerFreeWatchRoutes(mux)
	srv.registerFreeWatchSearchRoutes(mux)
	srv.sessions.put("sess-test", "admin")
	return mux, dl.ID, svc
}

var freeWatchSearchRoutes = []struct{ method, path string }{
	{http.MethodGet, "/api/free-watch-searches"},
	{http.MethodPost, "/api/free-watch-searches"},
	{http.MethodPost, "/api/free-watch-searches/preview"},
	{http.MethodPut, "/api/free-watch-searches/1"},
	{http.MethodDelete, "/api/free-watch-searches/1"},
	{http.MethodPost, "/api/free-watch-searches/1/run"},
}

func searchBody(dlID uint, extra string) string {
	return `{"name":"订阅","enabled":true,"site_name":"hdsky","keyword":"kw","downloader_id":` + strconv.Itoa(int(dlID)) + extra + `}`
}

// 搜索订阅（#935 P3）：只认会话；增删改查；分类筛选按站点的配置校验、不认识的回 400；试运行不写库；立即运行排上下一轮；
// 删除可以一起取消它登记、还在等的；等免费列表按订阅筛。
func TestFreeWatchSearchAPI(t *testing.T) {
	now := time.Now()
	mux, dlID, svc := newFreeWatchSearchEnv(t, []v2.TorrentItem{
		{ID: "11", Title: "Fake.Show.S01", SourceSite: "hdsky", SizeBytes: 1 << 30, UploadedAt: now.Add(-time.Hour).Unix()},
	})
	for _, c := range freeWatchSearchRoutes {
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, httptest.NewRequest(c.method, c.path, nil))
		assert.Equal(t, http.StatusUnauthorized, w.Code, c.method+" "+c.path)
	}

	for name, extra := range map[string]string{
		"不认识的筛选项": `,"site_filters":{"foo":["1"]}`,
		"不认识的选项":  `,"site_filters":{"cat":["999"]}`,
		"多出来的字段":  `,"nope":1`,
		"间隔太短":    `,"interval_minutes":30`,
	} {
		w := serveAuthed(mux, http.MethodPost, "/api/free-watch-searches", searchBody(dlID, extra))
		assert.Equal(t, http.StatusBadRequest, w.Code, name)
	}

	// 试运行：不写库
	w := serveAuthed(mux, http.MethodPost, "/api/free-watch-searches/preview", searchBody(dlID, `,"site_filters":{"cat":["401"]}`))
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	var run freewatch.SearchRun
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &run))
	assert.True(t, run.DryRun)
	assert.Equal(t, 1, run.Created)
	var n int64
	require.NoError(t, global.GlobalDB.DB.Model(&models.FreeWatch{}).Count(&n).Error)
	assert.Zero(t, n)
	require.NoError(t, global.GlobalDB.DB.Model(&models.FreeWatchSearch{}).Count(&n).Error)
	assert.Zero(t, n)

	w = serveAuthed(mux, http.MethodPost, "/api/free-watch-searches", searchBody(dlID, `,"site_filters":{"cat":["401"]}`))
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	var created map[string]any
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &created))
	id := uint(created["id"].(float64))
	assert.Equal(t, map[string]any{"cat": []any{"401"}}, created["site_filters"])
	assert.EqualValues(t, 0, created["watching"])

	// 后台跑一轮：登记一条；列表带在等的条数，等免费列表按订阅筛
	svc.RunOnce(context.Background())
	w = serveAuthed(mux, http.MethodGet, "/api/free-watch-searches", "")
	require.Equal(t, http.StatusOK, w.Code)
	var list struct {
		Items []map[string]any `json:"items"`
	}
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &list))
	require.Len(t, list.Items, 1)
	assert.EqualValues(t, 1, list.Items[0]["watching"])
	assert.Contains(t, list.Items[0]["last_result"], "新登记 1 条")
	w = serveAuthed(mux, http.MethodGet, "/api/free-watches?search_id="+strconv.Itoa(int(id))+"&source=search", "")
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	var page map[string]any
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &page))
	assert.EqualValues(t, 1, page["total"])
	w = serveAuthed(mux, http.MethodGet, "/api/free-watches?search_id=x", "")
	assert.Equal(t, http.StatusBadRequest, w.Code)

	// 保存（整份）、立即运行、关着的不能立即运行
	body := `{"name":"改名","enabled":false,"site_name":"hdsky","keyword":"kw","downloader_id":` + strconv.Itoa(int(dlID)) + `}`
	w = serveAuthed(mux, http.MethodPut, "/api/free-watch-searches/"+strconv.Itoa(int(id)), body)
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	w = serveAuthed(mux, http.MethodPost, "/api/free-watch-searches/"+strconv.Itoa(int(id))+"/run", "")
	assert.Equal(t, http.StatusBadRequest, w.Code, "关着的不能立即运行")
	w = serveAuthed(mux, http.MethodPut, "/api/free-watch-searches/"+strconv.Itoa(int(id)), searchBody(dlID, ""))
	require.Equal(t, http.StatusOK, w.Code)
	w = serveAuthed(mux, http.MethodPost, "/api/free-watch-searches/"+strconv.Itoa(int(id))+"/run", "")
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	assert.Contains(t, w.Body.String(), `"next_run_at"`)
	w = serveAuthed(mux, http.MethodPut, "/api/free-watch-searches/9999", searchBody(dlID, ""))
	assert.Equal(t, http.StatusNotFound, w.Code)

	// 删除：一起取消它登记、还在等的
	w = serveAuthed(mux, http.MethodDelete, "/api/free-watch-searches/"+strconv.Itoa(int(id))+"?cancel_watching=2", "")
	assert.Equal(t, http.StatusBadRequest, w.Code)
	w = serveAuthed(mux, http.MethodDelete, "/api/free-watch-searches/"+strconv.Itoa(int(id))+"?cancel_watching=1", "")
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	assert.JSONEq(t, `{"ok":true,"canceled":1}`, w.Body.String())
	w = serveAuthed(mux, http.MethodDelete, "/api/free-watch-searches/"+strconv.Itoa(int(id)), "")
	assert.Equal(t, http.StatusNotFound, w.Code)
}
