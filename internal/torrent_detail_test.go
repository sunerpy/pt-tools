// MIT License
// Copyright (c) 2025 pt-tools

package internal

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/mmcdole/gofeed"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/sunerpy/pt-tools/core"
	"github.com/sunerpy/pt-tools/global"
	"github.com/sunerpy/pt-tools/models"
	v2 "github.com/sunerpy/pt-tools/site/v2"
	_ "github.com/sunerpy/pt-tools/site/v2/definitions"
)

func TestFetchMTorrentDetail_DecodeError(t *testing.T) {
	db := setupDB(t)
	t.Cleanup(func() { global.GlobalDB = nil })
	srv := badJSONServer(t)
	require.NoError(t, core.NewConfigStore(db).UpsertSiteWithRSS(models.SiteGroup("mteam"), models.SiteConfig{
		Enabled: boolPtrIX(true), AuthMethod: "api_key", APIKey: "k", APIUrl: srv.URL,
	}))
	_, err := fetchMTorrentDetail(context.Background(), models.SiteGroup("mteam"), &gofeed.Item{GUID: "1"})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "解析 JSON")
}

func TestFetchMTorrentDetail_ProxyBranch(t *testing.T) {
	db := setupDB(t)
	t.Cleanup(func() { global.GlobalDB = nil })
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"code":"0","data":{"id":"1","name":"N","smallDescr":"S","size":"1024","status":{"discount":"FREE"}}}`))
	}))
	t.Cleanup(srv.Close)
	require.NoError(t, core.NewConfigStore(db).UpsertSiteWithRSS(models.SiteGroup("mteam"), models.SiteConfig{
		Enabled: boolPtrIX(true), AuthMethod: "api_key", APIKey: "k", APIUrl: srv.URL,
	}))

	t.Setenv("HTTP_PROXY", srv.URL)
	t.Setenv("HTTPS_PROXY", srv.URL)
	detail, err := fetchMTorrentDetail(context.Background(), models.SiteGroup("mteam"), &gofeed.Item{GUID: "1"})
	if err == nil {
		require.NotNil(t, detail)
		assert.Equal(t, "N", detail.GetName())
	}
}

func TestGetTorrentDetailForTest_MTorrentRateLimitCanceled(t *testing.T) {
	db := setupDB(t)
	t.Cleanup(func() { global.GlobalDB = nil })
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"code":"0","data":{"id":"1","name":"N","status":{"discount":"FREE"}}}`))
	}))
	t.Cleanup(srv.Close)
	require.NoError(t, core.NewConfigStore(db).UpsertSiteWithRSS(models.SiteGroup("mteam"), models.SiteConfig{
		Enabled: boolPtrIX(true), AuthMethod: "api_key", APIKey: "k", APIUrl: srv.URL,
	}))

	site := models.SiteGroup("mteam")
	require.NoError(t, waitMTorrentDetailRateLimit(context.Background(), site))
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	res, err := GetTorrentDetailForTest(ctx, site, &gofeed.Item{GUID: "1", Title: "fb"})
	require.NoError(t, err)
	require.NotNil(t, res)
}

func TestFetchMTorrentDetail_MissingConfig(t *testing.T) {
	db := setupDB(t)
	t.Cleanup(func() { global.GlobalDB = nil })
	require.NoError(t, db.DB.Create(&models.SiteSetting{Name: "mteam", AuthMethod: "api_key"}).Error)
	_, ferr := fetchMTorrentDetail(context.Background(), models.SiteGroup("mteam"), &gofeed.Item{GUID: "1"})
	require.Error(t, ferr)
	assert.Contains(t, ferr.Error(), "API 未配置")
}

func TestFetchMTorrentDetail_APIErrorCode(t *testing.T) {
	db := setupDB(t)
	t.Cleanup(func() { global.GlobalDB = nil })
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"code":"500","message":"boom"}`))
	}))
	t.Cleanup(srv.Close)
	require.NoError(t, core.NewConfigStore(db).UpsertSiteWithRSS(models.SiteGroup("mteam"), models.SiteConfig{
		Enabled: boolPtrIX(true), AuthMethod: "api_key", APIKey: "k", APIUrl: srv.URL,
	}))
	_, err := fetchMTorrentDetail(context.Background(), models.SiteGroup("mteam"), &gofeed.Item{GUID: "1"})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "API error")
}

func TestFetchMTorrentDetail_Non200(t *testing.T) {
	db := setupDB(t)
	t.Cleanup(func() { global.GlobalDB = nil })
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	t.Cleanup(srv.Close)
	require.NoError(t, core.NewConfigStore(db).UpsertSiteWithRSS(models.SiteGroup("mteam"), models.SiteConfig{
		Enabled: boolPtrIX(true), AuthMethod: "api_key", APIKey: "k", APIUrl: srv.URL,
	}))
	_, err := fetchMTorrentDetail(context.Background(), models.SiteGroup("mteam"), &gofeed.Item{GUID: "1"})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "状态码")
}

func TestFetchNexusPHPDetail_MissingCookie(t *testing.T) {
	db := setupDB(t)
	t.Cleanup(func() { global.GlobalDB = nil })
	require.NoError(t, db.DB.Create(&models.SiteSetting{Name: "springsunday", AuthMethod: "cookie"}).Error)
	_, err := fetchNexusPHPDetail(context.Background(), models.SiteGroup("springsunday"), &gofeed.Item{GUID: "1"})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "Cookie 未配置")
}

func TestGetTorrentDetailForTest_NexusPHPSchema(t *testing.T) {
	db := setupDB(t)
	t.Cleanup(func() { global.GlobalDB = nil })

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`<html><body>
			<input name="torrent_name" value="Nexus.Movie">
			<input name="detail_torrent_id" value="42">
			<h1><font class="free">免费</font><span title="2030-01-20 15:30:00">2天</span></h1>
			<td class="rowhead">基本信息</td><td>大小：10.00 GB</td>
		</body></html>`))
	}))
	t.Cleanup(srv.Close)

	require.NoError(t, core.NewConfigStore(db).UpsertSiteWithRSS(models.SiteGroup("springsunday"), models.SiteConfig{
		Enabled: boolPtrPS(true), AuthMethod: "cookie", Cookie: "c=1", APIUrl: srv.URL,
	}))

	item := &gofeed.Item{Title: "fallback", GUID: "42", Link: srv.URL + "/details.php?id=42"}
	res, err := GetTorrentDetailForTest(context.Background(), models.SiteGroup("springsunday"), item)
	require.NoError(t, err)
	require.NotNil(t, res)
	assert.Equal(t, "Nexus.Movie", res.Title)
	assert.True(t, res.IsFree)
}

// IPTorrents 也用 Cookie 读详情页：过滤规则测试取得到标题与免费（经站点驱动的 TorrentDetailFetcher）。
func TestGetTorrentDetailForTest_IPTorrentsSchema(t *testing.T) {
	db := setupDB(t)
	t.Cleanup(func() { global.GlobalDB = nil })

	var gotPath, gotCookie string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath, gotCookie = r.URL.Path, r.Header.Get("Cookie")
		_, _ = w.Write([]byte(`<html><head><title>T</title></head><body>
			<form action="/lout.php" method="post"></form>
			<div class="dBox"><h2>IPT.Show.S01.1080p-GRP</h2><div class="info">
			<div><a href="download.php/42/IPT.Show.S01.1080p-GRP.torrent">dl</a></div>
			<div class="sub">Size: 2.5 GB in <a href="/t/42/files">3 files</a></div>
			<div class="tags sub ipx tz"><span class="tz-g"><span class="tz-free">Freeleech</span></span></div>
			</div></div></body></html>`))
	}))
	t.Cleanup(srv.Close)

	require.NoError(t, core.NewConfigStore(db).UpsertSiteWithRSS(models.SiteGroup("iptorrents"), models.SiteConfig{
		Enabled: boolPtrPS(true), AuthMethod: "cookie", Cookie: "uid=1; pass=x", APIUrl: srv.URL,
	}))

	item := &gofeed.Item{Title: "fallback", GUID: "42", Link: srv.URL + "/t/42"}
	res, err := GetTorrentDetailForTest(context.Background(), models.SiteGroup("iptorrents"), item)
	require.NoError(t, err)
	require.NotNil(t, res)
	assert.False(t, res.DetailMissing)
	assert.Equal(t, "IPT.Show.S01.1080p-GRP", res.Title)
	assert.True(t, res.IsFree)
	assert.Equal(t, int64(5)<<29, res.SizeBytes)
	assert.Equal(t, "/t/42", gotPath)
	assert.Equal(t, "uid=1; pass=x", gotCookie)
}

// FireFly（Star-space）也用 Cookie 读详情页：过滤规则测试取得到标题、体积与免费（经站点驱动的 TorrentDetailFetcher）。
func TestGetTorrentDetailForTest_FireFlySchema(t *testing.T) {
	db := setupDB(t)
	t.Cleanup(func() { global.GlobalDB = nil })

	var gotPath, gotQuery, gotCookie string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath, gotQuery, gotCookie = r.URL.Path, r.URL.RawQuery, r.Header.Get("Cookie")
		_, _ = w.Write([]byte(`<html><head><title>视频 : 种子详情</title></head><body>
			<a href='../p_login/logout.php'>退出</a>
			<table class='table_detail'><tr id='tr_top'><th class='corner_top' colspan='2'>种子详情</th></tr>
			<tr><td class='nowrap'>标题</td><td>FF.Show.S01.1080p-GRP</td></tr>
			<tr><td class='nowrap'>种子</td><td><a href='../p_torrent/download.php?tid=42&passkey=FAKE'>FF.Show.S01.1080p-GRP</a></td></tr>
			<tr><td class='nowrap'>属性</td><td>媒介 <span class='tag'>Web-DL</span> 体积 <span class='tag'>2.50 G</span></td></tr>
			<tr><td class='nowrap'>行为</td><td><span id='free'>(免费剩余1日2时)</span></td></tr>
			</table></body></html>`))
	}))
	t.Cleanup(srv.Close)

	require.NoError(t, core.NewConfigStore(db).UpsertSiteWithRSS(models.SiteGroup("starspace"), models.SiteConfig{
		Enabled: boolPtrPS(true), AuthMethod: "cookie", Cookie: "ffid=1; ff1=x; ff2=y", APIUrl: srv.URL,
	}))

	item := &gofeed.Item{Title: "fallback", GUID: "42", Link: srv.URL + "/p_torrent/download.php?tid=42&passkey=FAKE"}
	res, err := GetTorrentDetailForTest(context.Background(), models.SiteGroup("starspace"), item)
	require.NoError(t, err)
	require.NotNil(t, res)
	assert.False(t, res.DetailMissing)
	assert.Equal(t, "FF.Show.S01.1080p-GRP", res.Title)
	assert.True(t, res.IsFree)
	assert.Equal(t, int64(5)<<29, res.SizeBytes)
	assert.Equal(t, "/p_torrent/video_detail.php", gotPath)
	assert.Equal(t, "tid=42", gotQuery)
	assert.Equal(t, "ffid=1; ff1=x; ff2=y", gotCookie)
}

// 猪猪用存取令牌读实验室接口的种子详情：过滤规则测试取得到标题、副标题，回包带着优惠字段时也取得到免费（经站点驱动的
// TorrentDetailFetcher；2026-11-30 实测实验室接口不给优惠，这里用的是前台同名的优惠字段）；没填令牌时不去请求。
func TestGetTorrentDetailForTest_PigGoSchema(t *testing.T) {
	db := setupDB(t)
	t.Cleanup(func() { global.GlobalDB = nil })

	var gotMethod, gotPath, gotAuth string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotMethod, gotPath, gotAuth = r.Method, r.URL.Path, r.Header.Get("Authorization")
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"code":0,"data":{"id":42,"name":"Pig.Show.S01.1080p-Demo","small_descr":"示例剧集",
			"size":2684354560,"seeders":3,"leechers":0,"times_completed":1,"added_at":"2026-11-08 12:00:00",
			"sp_state":2,"promotion_active":true,"promotion":{"down":0,"up":1},"promotion_until":"2030-01-20 15:30:00"},
			"msg":"","time":0.01}`))
	}))
	t.Cleanup(srv.Close)

	require.NoError(t, core.NewConfigStore(db).UpsertSiteWithRSS(models.SiteGroup("piggo"), models.SiteConfig{
		Enabled: boolPtrPS(true), AuthMethod: "api_key", APIKey: "FAKE_TEST_PIGGO_TOKEN", APIUrl: srv.URL,
	}))

	item := &gofeed.Item{Title: "fallback", GUID: "42", Link: "https://piggo.me/detail/42"}
	res, err := GetTorrentDetailForTest(context.Background(), models.SiteGroup("piggo"), item)
	require.NoError(t, err)
	require.NotNil(t, res)
	assert.False(t, res.DetailMissing)
	assert.Equal(t, "Pig.Show.S01.1080p-Demo", res.Title)
	assert.Equal(t, "示例剧集", res.Tag, "副标题（small_descr）")
	assert.True(t, res.IsFree)
	assert.Equal(t, int64(5)<<29, res.SizeBytes)
	assert.Equal(t, http.MethodPost, gotMethod)
	assert.Equal(t, "/v1/api/torrents/42", gotPath)
	assert.Equal(t, "Bearer FAKE_TEST_PIGGO_TOKEN", gotAuth)

	t.Run("MissingToken", func(t *testing.T) {
		_, err := fetchSiteDetail(context.Background(), models.SiteGroup("piggo-missing"), item, v2.SchemaPigGo)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "存取令牌（API Key）未配置")
	})
}

func TestGetTorrentDetailForTest_NexusPHPMissingCookie(t *testing.T) {
	db := setupDB(t)
	t.Cleanup(func() { global.GlobalDB = nil })
	require.NoError(t, core.NewConfigStore(db).UpsertSiteWithRSS(models.SiteGroup("springsunday"), models.SiteConfig{
		Enabled: boolPtrPS(true), AuthMethod: "cookie", Cookie: "c=1", APIUrl: "http://127.0.0.1:0",
	}))
	item := &gofeed.Item{Title: "fb", GUID: "1"}
	res, err := GetTorrentDetailForTest(context.Background(), models.SiteGroup("springsunday"), item)
	require.NoError(t, err)
	assert.Equal(t, "fb", res.Title)
}

func TestGetTorrentDetailForTest_NilItem(t *testing.T) {
	_ = setupDB(t)
	t.Cleanup(func() { global.GlobalDB = nil })
	_, err := GetTorrentDetailForTest(context.Background(), models.SiteGroup("mteam"), nil)
	require.Error(t, err)
}

func TestGetTorrentDetailForTest_UnknownSiteFallsBackToRSS(t *testing.T) {
	_ = setupDB(t)
	t.Cleanup(func() { global.GlobalDB = nil })
	item := &gofeed.Item{Title: "RSS Title", GUID: "g1", Categories: []string{"Movie", "HD"}}
	res, err := GetTorrentDetailForTest(context.Background(), models.SiteGroup("unknown-site-xyz"), item)
	require.NoError(t, err)
	require.NotNil(t, res)
	assert.Equal(t, "RSS Title", res.Title)
	assert.Equal(t, "Movie,HD", res.Tag)
}

func TestGetTorrentDetailForTest_MTorrentSchema(t *testing.T) {
	db := setupDB(t)
	t.Cleanup(func() { global.GlobalDB = nil })

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "/api/torrent/detail", r.URL.Path)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"code":"0","data":{"id":"123","name":"中文名","smallDescr":"副标题","size":"1024","status":{"discount":"FREE"}}}`))
	}))
	t.Cleanup(srv.Close)

	require.NoError(t, core.NewConfigStore(db).UpsertSiteWithRSS(models.SiteGroup("mteam"), models.SiteConfig{
		Enabled:    boolPtrTD(true),
		AuthMethod: "api_key",
		APIKey:     "k",
		APIUrl:     srv.URL,
	}))

	item := &gofeed.Item{Title: "fallback", GUID: "123"}
	res, err := GetTorrentDetailForTest(context.Background(), models.SiteGroup("mteam"), item)
	require.NoError(t, err)
	require.NotNil(t, res)
	assert.Equal(t, "中文名", res.Title)
	assert.Equal(t, "副标题", res.Tag)
	assert.True(t, res.IsFree)
}

func TestGetTorrentDetailForTest_MTorrentMissingConfigSwallowsError(t *testing.T) {
	db := setupDB(t)
	t.Cleanup(func() { global.GlobalDB = nil })

	// mteam configured but the API endpoint is unreachable -> fetchMTorrentDetail
	// errors, which GetTorrentDetailForTest swallows, returning the RSS fallback.
	require.NoError(t, core.NewConfigStore(db).UpsertSiteWithRSS(models.SiteGroup("mteam"), models.SiteConfig{
		Enabled:    boolPtrTD(true),
		AuthMethod: "api_key",
		APIKey:     "k",
		APIUrl:     "http://127.0.0.1:0",
	}))

	item := &gofeed.Item{Title: "fallback-title", GUID: "999"}
	res, err := GetTorrentDetailForTest(context.Background(), models.SiteGroup("mteam"), item)
	require.NoError(t, err)
	require.NotNil(t, res)
	assert.Equal(t, "fallback-title", res.Title)
}

func TestWaitMTorrentDetailRateLimit(t *testing.T) {
	site := models.SiteGroup("mteam-rl-test")
	// first call returns immediately, second call is delayed ~1.2s but we don't
	// wait that long; just verify it returns without error under a generous ctx.
	require.NoError(t, waitMTorrentDetailRateLimit(context.Background(), site))
}

func TestWaitMTorrentDetailRateLimit_ContextCanceled(t *testing.T) {
	site := models.SiteGroup("mteam-rl-cancel")
	// Prime the limiter so the next call must wait.
	require.NoError(t, waitMTorrentDetailRateLimit(context.Background(), site))

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Millisecond)
	defer cancel()
	err := waitMTorrentDetailRateLimit(ctx, site)
	require.Error(t, err)
}

func TestGetTorrentDetailForTest_ColaPT(t *testing.T) {
	previous := global.GlobalDB
	db := setupDB(t)
	t.Cleanup(func() { global.GlobalDB = previous })
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "/api/torrent/detail", r.URL.Path)
		assert.Equal(t, "123", r.FormValue("id"))
		assert.Equal(t, "test-key", r.Header.Get("X-API-Key"))
		_, _ = w.Write([]byte(`{"code":"0","data":{"id":123,"size":1024,"name":"Example","status":{"discount":"FREE","discountEndTime":4076049600000}}}`))
	}))
	t.Cleanup(server.Close)
	cfg := models.SiteConfig{Enabled: boolPtrPS(true), AuthMethod: "cookie_and_api_key", APIKey: "test-key", APIUrl: server.URL}
	store := core.NewConfigStore(db)
	require.NoError(t, store.UpsertSiteWithRSS("colapt", cfg))
	item := &gofeed.Item{GUID: "123", Title: "fallback"}
	detail, err := GetTorrentDetailForTest(t.Context(), "colapt", item)
	require.NoError(t, err)
	assert.False(t, detail.DetailMissing)
	assert.Equal(t, "Example", detail.Title)
	assert.True(t, detail.IsFree)
	cfg.Cookie = "reelcore_session=test-session"
	require.NoError(t, store.UpsertSiteWithRSS("colapt", cfg))
	detail, err = GetTorrentDetailForTest(t.Context(), "colapt", item)
	require.NoError(t, err)
	assert.True(t, detail.DetailMissing)
	assert.Equal(t, "fallback", detail.Title)
}
