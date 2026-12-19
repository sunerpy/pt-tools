package web

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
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

// detailSite 是能读种子详情的假站点（等免费要用）。
type detailSite struct {
	mockSearchSiteForAPI
	detail bool
}

func (d *detailSite) GetDetailFetcher() v2.TorrentDetailFetcher {
	if !d.detail {
		return nil
	}
	return struct{ v2.TorrentDetailFetcher }{}
}

var freeWatchRoutes = []struct{ method, path string }{
	{http.MethodGet, "/api/free-watches"},
	{http.MethodPost, "/api/free-watches"},
	{http.MethodPost, "/api/free-watches/batch"},
	{http.MethodGet, "/api/free-watches/sites"},
	{http.MethodGet, "/api/free-watches/settings"},
	{http.MethodPut, "/api/free-watches/settings"},
	{http.MethodGet, "/api/free-watches/stats"},
	{http.MethodPatch, "/api/free-watches/1"},
	{http.MethodPost, "/api/free-watches/1/cancel"},
}

// newFreeWatchEnv 建等免费的测试服务；hdtimeItems 是站点 hdtime 搜索时回的种子（测补全用）。
func newFreeWatchEnv(t *testing.T, hdtimeItems ...v2.TorrentItem) (*http.ServeMux, uint) {
	t.Helper()
	srv := setupServer(t)
	srv.mgr.StopAll()
	db := global.GlobalDB.DB
	require.NoError(t, db.AutoMigrate(&models.FreeWatch{}, &models.DownloaderSetting{}, &models.SiteSetting{}, &models.FreeWatchSetting{}, &models.FreeWatchUsage{}))
	dl := models.DownloaderSetting{Name: "qb", Type: "qbittorrent", URL: "http://qb", Enabled: true}
	require.NoError(t, db.Create(&dl).Error)
	for _, s := range []models.SiteSetting{
		{Name: "hdtime", Enabled: true, AuthMethod: "cookie"},
		{Name: "unit3d", Enabled: true, AuthMethod: "cookie"},
		{Name: "offsite", Enabled: false, AuthMethod: "cookie"},
	} {
		require.NoError(t, db.Create(&s).Error)
	}
	require.NoError(t, db.Model(&models.SiteSetting{}).Where("name = ?", "offsite").Update("enabled", false).Error)
	sites := map[string]*detailSite{
		"hdtime":  {mockSearchSiteForAPI: mockSearchSiteForAPI{id: "hdtime", name: "HDTime", kind: v2.SiteNexusPHP, items: hdtimeItems}, detail: true},
		"unit3d":  {mockSearchSiteForAPI: mockSearchSiteForAPI{id: "unit3d", name: "Unit3D", kind: v2.SiteNexusPHP}},
		"offsite": {mockSearchSiteForAPI: mockSearchSiteForAPI{id: "offsite", name: "Off", kind: v2.SiteNexusPHP}, detail: true},
	}
	orch := v2.NewSearchOrchestrator(v2.SearchOrchestratorConfig{})
	for _, s := range sites {
		orch.RegisterSite(s)
	}
	prev := searchOrchestrator
	InitSearchOrchestrator(v2.NewCachedSearchOrchestrator(orch, v2.SearchCacheConfig{TTL: time.Minute}))
	t.Cleanup(func() { InitSearchOrchestrator(prev) })
	svc := freewatch.New(freewatch.Config{
		DB: db,
		Site: func(name string) v2.Site {
			if s, ok := sites[name]; ok {
				return s
			}
			return nil
		},
		Fresh: func(context.Context, v2.Site, string, string, time.Time) *v2.PromotionSnapshot { return nil },
	})
	srv.mgr.SetFreeWatchWorker(scheduler.NewFreeWatchWorker(svc, time.Hour))
	mux := http.NewServeMux()
	srv.registerFreeWatchRoutes(mux)
	srv.sessions.put("sess-test", "admin")
	return mux, dl.ID
}

func TestFreeWatchAPI_RequiresSessionAndService(t *testing.T) {
	mux, _ := newFreeWatchEnv(t)
	for _, c := range freeWatchRoutes {
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, httptest.NewRequest(c.method, c.path, nil))
		assert.Equal(t, http.StatusUnauthorized, w.Code, c.method+" "+c.path)
	}
	srv := setupServer(t)
	srv.mgr.StopAll()
	bare := http.NewServeMux()
	srv.registerFreeWatchRoutes(bare)
	srv.sessions.put("sess-test", "admin")
	for _, c := range freeWatchRoutes {
		assert.Equal(t, http.StatusServiceUnavailable, serveAuthed(bare, c.method, c.path, "{}").Code, c.method+" "+c.path)
	}
}

func TestFreeWatchAPI_Flow(t *testing.T) {
	mux, dl := newFreeWatchEnv(t)
	w := serveAuthed(mux, http.MethodGet, "/api/free-watches/sites", "")
	require.Equal(t, http.StatusOK, w.Code)
	assert.JSONEq(t, `{"sites":["hdtime"],"max_days":30,"default_days":7}`, w.Body.String(), "启用着、能读详情的才算；天数上限与默认按设置")

	body := `{"site":"hdtime","torrent_id":"300101","title":"Fake.Movie","size_bytes":1024,"downloader_id":` + strconv.Itoa(int(dl)) + `,"days":3}`
	w = serveAuthed(mux, http.MethodPost, "/api/free-watches", body)
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	var row models.FreeWatch
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &row))
	assert.Equal(t, models.FreeWatchWatching, row.Status)
	assert.Equal(t, http.StatusBadRequest, serveAuthed(mux, http.MethodPost, "/api/free-watches", body).Code, "已经在等")
	assert.Equal(t, http.StatusBadRequest, serveAuthed(mux, http.MethodPost, "/api/free-watches", `{"site":"unit3d","torrent_id":"1","downloader_id":1}`).Code)
	assert.Equal(t, http.StatusBadRequest, serveAuthed(mux, http.MethodPost, "/api/free-watches", `{"site":"hdtime","torrent":"1"}`).Code, "拼错的字段")

	w = serveAuthed(mux, http.MethodGet, "/api/free-watches", "")
	require.Equal(t, http.StatusOK, w.Code)
	assert.Contains(t, w.Body.String(), `"counts":{"watching":1}`)
	assert.Contains(t, w.Body.String(), `"torrent_id":"300101"`)
	w = serveAuthed(mux, http.MethodGet, "/api/free-watches?status=pushed", "")
	require.Equal(t, http.StatusOK, w.Code)
	assert.Contains(t, w.Body.String(), `"items":[]`)
	assert.Equal(t, http.StatusBadRequest, serveAuthed(mux, http.MethodGet, "/api/free-watches?status=bad", "").Code)

	id := strconv.Itoa(int(row.ID))
	at := time.Now().Add(48 * time.Hour).UTC().Truncate(time.Second)
	w = serveAuthed(mux, http.MethodPatch, "/api/free-watches/"+id, `{"expires_at":"`+at.Format(time.RFC3339)+`"}`)
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	var patched models.FreeWatch
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &patched))
	assert.True(t, at.Equal(patched.ExpiresAt), "到期时间按时刻比（库里存本地时区）：%s", patched.ExpiresAt)
	assert.Equal(t, http.StatusBadRequest, serveAuthed(mux, http.MethodPatch, "/api/free-watches/"+id, `{"expires_at":"2020-01-01T00:00:00Z"}`).Code)
	assert.Equal(t, http.StatusNotFound, serveAuthed(mux, http.MethodPatch, "/api/free-watches/999", `{"expires_at":"`+at.Format(time.RFC3339)+`"}`).Code)
	assert.Equal(t, http.StatusBadRequest, serveAuthed(mux, http.MethodPatch, "/api/free-watches/x", `{}`).Code)
	assert.Equal(t, http.StatusBadRequest, serveAuthed(mux, http.MethodPatch, "/api/free-watches/"+id, `{"days":1}`).Code)

	w = serveAuthed(mux, http.MethodPost, "/api/free-watches/"+id+"/cancel", "")
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	assert.Contains(t, w.Body.String(), `"status":"canceled"`)
	assert.Equal(t, http.StatusBadRequest, serveAuthed(mux, http.MethodPost, "/api/free-watches/"+id+"/cancel", "").Code)
	assert.Equal(t, http.StatusNotFound, serveAuthed(mux, http.MethodPost, "/api/free-watches/999/cancel", "").Code)
	assert.Equal(t, http.StatusBadRequest, serveAuthed(mux, http.MethodPost, "/api/free-watches/x/cancel", "").Code)
}

func TestWriteFreeWatchError(t *testing.T) {
	w := httptest.NewRecorder()
	writeFreeWatchError(w, context.DeadlineExceeded)
	assert.Equal(t, http.StatusGatewayTimeout, w.Code)
	w = httptest.NewRecorder()
	writeFreeWatchError(w, assert.AnError)
	assert.Equal(t, http.StatusInternalServerError, w.Code)
}

// 批量等免费（#935）：试算不写、正式登记写来源 batch；标题、体积、H&R、哈希按最近的搜索结果补全；多出来的字段回 400。
func TestFreeWatchAPI_Batch(t *testing.T) {
	hash := strings.Repeat("ab", 20)
	mux, dl := newFreeWatchEnv(t, v2.TorrentItem{ID: "77", Title: "Cached.Title.2026", SizeBytes: 5 << 30, HasHR: true, InfoHash: hash, SourceSite: "hdtime"})
	_, err := searchOrchestrator.Search(context.Background(), v2.MultiSiteSearchQuery{SearchQuery: v2.SearchQuery{Keyword: "cached"}, Sites: []string{"hdtime"}})
	require.NoError(t, err)
	body := `{"downloader_id":` + strconv.Itoa(int(dl)) + `,"dry_run":true,"items":[{"site":"hdtime","torrent_id":"77"},{"site":"unit3d","torrent_id":"1"}]}`
	w := serveAuthed(mux, http.MethodPost, "/api/free-watches/batch", body)
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	var dry freewatch.BatchResult
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &dry))
	assert.Equal(t, 1, dry.Created)
	assert.EqualValues(t, 5<<30, dry.TotalSizeBytes, "体积按搜索结果补全")
	assert.Equal(t, "Cached.Title.2026", dry.Items[0].Title)
	assert.Equal(t, freewatch.SkipSiteUnsupported, dry.Items[1].Reason)

	w = serveAuthed(mux, http.MethodPost, "/api/free-watches/batch", strings.Replace(body, `"dry_run":true`, `"dry_run":false`, 1))
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	var got freewatch.BatchResult
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &got))
	require.NotZero(t, got.Items[0].ID)
	var row models.FreeWatch
	require.NoError(t, global.GlobalDB.DB.First(&row, got.Items[0].ID).Error)
	assert.Equal(t, freewatch.SourceBatch, row.Source)
	assert.True(t, row.HasHR, "H&R 按搜索结果补上")
	assert.Equal(t, hash, row.KnownHash)

	w = serveAuthed(mux, http.MethodPost, "/api/free-watches/batch", `{"downloader_id":1,"items":[{"site":"hdtime","torrent_id":"1"}],"source":"app"}`)
	assert.Equal(t, http.StatusBadRequest, w.Code, "来源由接口填，请求里带不了")
}

// 设置（#935 P2）：读出默认值、范围与在等的条数；只改带了的项，严格解析，越界 400；/sites 的天数跟着设置走。
func TestFreeWatchAPI_Settings(t *testing.T) {
	mux, dlID := newFreeWatchEnv(t)
	w := serveAuthed(mux, http.MethodPost, "/api/free-watches", `{"site":"hdtime","torrent_id":"1","downloader_id":`+strconv.Itoa(int(dlID))+`}`)
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	w = serveAuthed(mux, http.MethodGet, "/api/free-watches/settings", "")
	require.Equal(t, http.StatusOK, w.Code)
	assert.JSONEq(t, `{"max_watching":200,"max_days":30,"site_hourly_requests":120,"recheck_minutes":30,"default_days":7,"watching":1,
		"limits":{"max_watching":[1,2000],"max_days":[1,365],"default_days":[1,365],"site_hourly_requests":[10,600],"recheck_minutes":[10,1440]}}`, w.Body.String())

	for _, body := range []string{
		`{"max_days":366}`, `{"default_days":0}`, `{"default_days":31}`, `{"site_hourly_requests":5}`, `{"max_watching":10,"nope":1}`,
		`{"recheck_minutes":"30"}`,
	} {
		w = serveAuthed(mux, http.MethodPut, "/api/free-watches/settings", body)
		assert.Equal(t, http.StatusBadRequest, w.Code, body)
	}
	w = serveAuthed(mux, http.MethodPut, "/api/free-watches/settings", `{"max_days":5,"max_watching":500}`)
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	var got map[string]any
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &got))
	assert.EqualValues(t, 5, got["max_days"])
	assert.EqualValues(t, 500, got["max_watching"])
	assert.EqualValues(t, 120, got["site_hourly_requests"], "没带的保留")
	assert.EqualValues(t, 5, got["default_days"])
	w = serveAuthed(mux, http.MethodGet, "/api/free-watches/sites", "")
	assert.JSONEq(t, `{"sites":["hdtime"],"max_days":5,"default_days":5}`, w.Body.String())
	w = serveAuthed(mux, http.MethodPost, "/api/free-watches", `{"site":"hdtime","torrent_id":"2","days":6,"downloader_id":`+strconv.Itoa(int(dlID))+`}`)
	assert.Equal(t, http.StatusBadRequest, w.Code, "超过最长天数")

	// 默认等待天数：最长天数改到一年，默认 60 天；登记时不填天数按它
	w = serveAuthed(mux, http.MethodPut, "/api/free-watches/settings", `{"max_days":365,"default_days":60}`)
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &got))
	assert.EqualValues(t, 60, got["default_days"])
	w = serveAuthed(mux, http.MethodGet, "/api/free-watches/sites", "")
	assert.JSONEq(t, `{"sites":["hdtime"],"max_days":365,"default_days":60}`, w.Body.String())
	w = serveAuthed(mux, http.MethodPost, "/api/free-watches", `{"site":"hdtime","torrent_id":"3","downloader_id":`+strconv.Itoa(int(dlID))+`}`)
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	var created struct {
		CreatedAt time.Time `json:"created_at"`
		ExpiresAt time.Time `json:"expires_at"`
	}
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &created))
	assert.InDelta(t, 60*24, created.ExpiresAt.Sub(created.CreatedAt).Hours(), 0.1, "不填天数按默认 60 天")
}

// 列表真分页（#935 P2）：page、page_size 越界 400；按来源、站点、关键字筛；以前的记录的来源与原因按状态补上。
func TestFreeWatchAPI_ListPaging(t *testing.T) {
	mux, dlID := newFreeWatchEnv(t)
	for i := range 3 {
		w := serveAuthed(mux, http.MethodPost, "/api/free-watches", `{"site":"hdtime","torrent_id":"`+strconv.Itoa(i)+`","title":"Show `+strconv.Itoa(i)+`","downloader_id":`+strconv.Itoa(int(dlID))+`}`)
		require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	}
	require.NoError(t, global.GlobalDB.DB.Model(&models.FreeWatch{}).Where("torrent_id = ?", "0").
		Updates(map[string]any{"status": models.FreeWatchCanceled, "source": ""}).Error)
	list := func(q string) (map[string]any, int) {
		w := serveAuthed(mux, http.MethodGet, "/api/free-watches"+q, "")
		var out map[string]any
		if w.Code == http.StatusOK {
			require.NoError(t, json.Unmarshal(w.Body.Bytes(), &out))
		}
		return out, w.Code
	}
	page, code := list("?page=2&page_size=2")
	require.Equal(t, http.StatusOK, code)
	assert.EqualValues(t, 3, page["total"])
	assert.EqualValues(t, 2, page["page"])
	items := page["items"].([]any)
	require.Len(t, items, 1)
	first := items[0].(map[string]any)
	assert.Equal(t, "0", first["torrent_id"], "新建的在前，第二页是最早的")
	assert.Equal(t, freewatch.SourceManual, first["source"], "以前没有来源的按手动")
	assert.Equal(t, models.FreeWatchEndUser, first["end_reason"], "以前没有原因的按状态推断")
	page, _ = list("?q=Show%201&source=manual&site=HDTIME")
	assert.EqualValues(t, 1, page["total"])
	page, _ = list("")
	assert.EqualValues(t, 50, page["page_size"], "默认每页 50 条")
	for _, q := range []string{"?page=0", "?page_size=201", "?page_size=x", "?source=rss", "?status=nope"} {
		_, code = list(q)
		assert.Equal(t, http.StatusBadRequest, code, q)
	}
}

// 转化统计：默认 30 天；只认 7、30、90。
func TestFreeWatchAPI_Stats(t *testing.T) {
	mux, dlID := newFreeWatchEnv(t)
	w := serveAuthed(mux, http.MethodPost, "/api/free-watches", `{"site":"hdtime","torrent_id":"1","downloader_id":`+strconv.Itoa(int(dlID))+`}`)
	require.Equal(t, http.StatusOK, w.Code)
	w = serveAuthed(mux, http.MethodGet, "/api/free-watches/stats", "")
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	var st freewatch.Stats
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &st))
	assert.Equal(t, 30, st.Days)
	assert.Equal(t, 1, st.Total.Registered)
	assert.Equal(t, 1, st.Total.Watching)
	for _, q := range []string{"?days=14", "?days=x"} {
		w = serveAuthed(mux, http.MethodGet, "/api/free-watches/stats"+q, "")
		assert.Equal(t, http.StatusBadRequest, w.Code, q)
	}
}
