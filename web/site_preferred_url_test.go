package web

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	"github.com/sunerpy/pt-tools/global"
	"github.com/sunerpy/pt-tools/models"
	v2 "github.com/sunerpy/pt-tools/site/v2"
)

const preferredSearchPage = `<html><body><table class="torrents"><tbody>
<tr><td class="colhead">类型</td></tr>
<tr>
  <td class="rowfollow"><img alt="电影/Movies" /></td>
  <td class="rowfollow"><table class="torrentname"><tr><td class="embedded">
    <a href="details.php?id=7">Demo.Movie.2026.1080p-DEMO</a>
  </td></tr></table></td>
  <td class="rowfollow">0</td>
  <td class="rowfollow"><span title="2026-12-01 12:00:00">1天</span></td>
  <td class="rowfollow">1.00 GB</td>
  <td class="rowfollow">3</td>
  <td class="rowfollow">0</td>
  <td class="rowfollow">5</td>
</tr>
</tbody></table></body></html>`

const preferredDetailPage = `<html><body><table>
<tr><td class="rowhead">下载</td><td><a href="download.php?id=7&amp;passkey=pk-demo">Demo.Movie.torrent</a></td></tr>
</table></body></html>`

// preferredDownBudget 是首选地址打不开时搜索的时间上限：站点请求层会重试几次，超时也算失败。
const preferredDownBudget = 3 * time.Second

// countingServer 数一共收到几次请求；pages 按路径回内容，别的路径回 404。
func countingServer(t *testing.T, pages map[string]string) (*httptest.Server, *atomic.Int32, *atomic.Value) {
	t.Helper()
	var hits atomic.Int32
	var cookie atomic.Value
	cookie.Store("")
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		cookie.Store(r.Header.Get("Cookie"))
		body, ok := pages[r.URL.Path]
		if !ok {
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(ts.Close)
	return ts, &hits, &cookie
}

func preferredRefreshEnv(t *testing.T) *v2.UserInfoService {
	t.Helper()
	svc := v2.NewUserInfoService(v2.UserInfoServiceConfig{})
	InitUserInfoService(svc)
	t.Cleanup(func() { InitUserInfoService(nil) })
	InitSiteRegistry(v2.NewSiteRegistry(nil))
	t.Cleanup(func() { InitSiteRegistry(nil) })
	prevOrch := searchOrchestrator
	searchOrchestrator = v2.NewCachedSearchOrchestrator(v2.NewSearchOrchestrator(v2.SearchOrchestratorConfig{}), v2.SearchCacheConfig{})
	t.Cleanup(func() { searchOrchestrator = prevOrch })
	return svc
}

// 选了首选地址（#1001）：刷新站点注册以后，搜索、下载都只访问首选地址，种子页面链接也是首选地址；
// 站点设置里存的接口地址（APIUrl）与站点定义的第一个地址都不再用。
func TestRefreshSiteRegistrations_UsesPreferredURL(t *testing.T) {
	svc := preferredRefreshEnv(t)
	first, firstHits, _ := countingServer(t, map[string]string{"/torrents.php": preferredSearchPage})
	preferred, preferredHits, preferredCookie := countingServer(t, map[string]string{
		"/torrents.php": preferredSearchPage,
		"/details.php":  preferredDetailPage,
		"/download.php": "d4:infod4:name4:demoee",
	})

	enabled := true
	require.NoError(t, RefreshSiteRegistrations(registerRefreshStore{sites: map[models.SiteGroup]models.SiteConfig{
		"gtkpw": {Enabled: &enabled, AuthMethod: "cookie", Cookie: "c_secure_uid=1", APIUrl: first.URL, PreferredURL: preferred.URL + "/"},
	}}))
	site, ok := svc.GetSite("gtkpw")
	require.True(t, ok)

	items, err := site.Search(context.Background(), v2.SearchQuery{Keyword: "demo"})
	require.NoError(t, err)
	require.Len(t, items, 1)
	assert.Equal(t, preferred.URL+"/details.php?id=7", items[0].URL, "种子页面链接用首选地址")

	data, err := site.Download(context.Background(), "7")
	require.NoError(t, err)
	assert.Equal(t, "d4:infod4:name4:demoee", string(data))
	assert.Equal(t, "c_secure_uid=1", preferredCookie.Load(), "Cookie 发给首选地址")

	assert.GreaterOrEqual(t, preferredHits.Load(), int32(3), "搜索、详情页、种子文件")
	assert.Zero(t, firstHits.Load(), "别的地址一次都没访问")
}

// 首选地址打不开时报错，不换用别的地址（不把 Cookie 发到用户没选的地址）。
func TestRefreshSiteRegistrations_PreferredURLDownNoFallback(t *testing.T) {
	svc := preferredRefreshEnv(t)
	first, firstHits, _ := countingServer(t, map[string]string{"/torrents.php": preferredSearchPage})
	down := httptest.NewServer(http.NotFoundHandler())
	downURL := down.URL
	down.Close()

	enabled := true
	require.NoError(t, RefreshSiteRegistrations(registerRefreshStore{sites: map[models.SiteGroup]models.SiteConfig{
		"gtkpw": {Enabled: &enabled, AuthMethod: "cookie", Cookie: "c_secure_uid=1", APIUrl: first.URL, PreferredURL: downURL},
	}}))
	site, ok := svc.GetSite("gtkpw")
	require.True(t, ok)
	ctx, cancel := context.WithTimeout(context.Background(), preferredDownBudget)
	defer cancel()
	_, err := site.Search(ctx, v2.SearchQuery{Keyword: "demo"})
	require.Error(t, err)
	assert.Zero(t, firstHits.Load(), "没有换用别的地址")
}

// 没选首选地址时和以前一样：用站点设置里的地址（内置站点为空时是站点定义的第一个地址）。
func TestRefreshSiteRegistrations_EmptyPreferredURLUnchanged(t *testing.T) {
	svc := preferredRefreshEnv(t)
	first, firstHits, _ := countingServer(t, map[string]string{"/torrents.php": preferredSearchPage})
	enabled := true
	require.NoError(t, RefreshSiteRegistrations(registerRefreshStore{sites: map[models.SiteGroup]models.SiteConfig{
		"gtkpw": {Enabled: &enabled, AuthMethod: "cookie", Cookie: "c_secure_uid=1", APIUrl: first.URL},
	}}))
	site, ok := svc.GetSite("gtkpw")
	require.True(t, ok)
	items, err := site.Search(context.Background(), v2.SearchQuery{Keyword: "demo"})
	require.NoError(t, err)
	require.Len(t, items, 1)
	assert.True(t, strings.HasPrefix(items[0].URL, first.URL+"/"), items[0].URL)
	assert.Equal(t, int32(1), firstHits.Load())
}

// 网页站点详情（#1001）：读出来带首选地址与内置地址；保存时只认内置地址（不分大小写、末尾斜杠不计），定义外的回 400、库里不变；
// 不带首选地址的保存回到默认。站点列表也带上首选地址。
func TestApiSiteDetail_PreferredURL(t *testing.T) {
	writeWebTestSecretKey(t)
	srv := setupServer(t)
	require.NoError(t, global.GlobalDB.DB.AutoMigrate(&models.SiteTemplate{}))
	post := func(body string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		srv.apiSiteDetail(rec, httptest.NewRequest(http.MethodPost, "/api/sites/gtkpw", bytes.NewBufferString(body)))
		return rec
	}
	get := func() map[string]any {
		rec := httptest.NewRecorder()
		srv.apiSiteDetail(rec, httptest.NewRequest(http.MethodGet, "/api/sites/gtkpw", nil))
		require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
		var got map[string]any
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &got))
		return got
	}

	rec := post(`{"enabled":true,"auth_method":"cookie","cookie":"c=1","preferred_url":"https://T.MYALTBOX.COM","rss":[]}`)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	got := get()
	assert.Equal(t, "https://t.myaltbox.com/", got["preferred_url"])
	assert.Len(t, got["urls"], 4)

	rec = post(`{"enabled":true,"auth_method":"cookie","cookie":"c=1","preferred_url":"https://evil.example/","rss":[]}`)
	assert.Equal(t, http.StatusBadRequest, rec.Code)
	assert.Contains(t, rec.Body.String(), "首选地址")
	assert.Equal(t, "https://t.myaltbox.com/", get()["preferred_url"], "定义外的地址不存")

	list := httptest.NewRecorder()
	srv.apiSites(list, httptest.NewRequest(http.MethodGet, "/api/sites", nil))
	require.Equal(t, http.StatusOK, list.Code, list.Body.String())
	var sites map[string]map[string]any
	require.NoError(t, json.Unmarshal(list.Body.Bytes(), &sites))
	assert.Equal(t, "https://t.myaltbox.com/", sites["gtkpw"]["preferred_url"])

	rec = post(`{"enabled":true,"auth_method":"cookie","cookie":"c=1","rss":[]}`)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	assert.Equal(t, "", get()["preferred_url"], "不带首选地址回到默认")
}

// 登录状态里的站点地址（扩展弹窗、站点列表打开站点用）：选了首选地址时是首选地址，没选或不在定义里时照旧。
func TestBuildLoginStateResponse_PreferredURL(t *testing.T) {
	now := time.Now()
	site := models.SiteSetting{Name: "gtkpw", BaseURL: "https://pt.gtkpw.xyz/"}
	assert.Equal(t, "https://pt.gtkpw.xyz/", buildLoginStateResponse(site, models.SiteLoginState{SiteName: "gtkpw"}, now).BaseURL)
	site.PreferredURL = "https://t.myaltbox.com/"
	assert.Equal(t, "https://t.myaltbox.com/", buildLoginStateResponse(site, models.SiteLoginState{SiteName: "gtkpw"}, now).BaseURL)
	site.PreferredURL = "https://evil.example/"
	assert.Equal(t, "https://pt.gtkpw.xyz/", buildLoginStateResponse(site, models.SiteLoginState{SiteName: "gtkpw"}, now).BaseURL)
}

// 配置网关（AI 助手与 App API 改配置）：sites 读出首选地址和能选的地址；改首选地址按站点定义校验，定义外的不收。
func TestConfigSites_PreferredURL(t *testing.T) {
	e := newConfigEnv(t)
	ctx := context.Background()
	db := global.GlobalDB.DB
	site := models.SiteSetting{Name: "gtkpw", AuthMethod: "cookie", IsBuiltin: true}
	require.NoError(t, db.Create(&site).Error)

	st, err := e.srv.ConfigRead(ctx, "sites", "gtkpw")
	require.NoError(t, err)
	require.Len(t, st.Items, 1)
	assert.Equal(t, "", st.Items[0]["preferred_url"])
	assert.Equal(t, []any{"https://pt.gtkpw.xyz/", "https://pt.gtk.pw/", "https://pt.gtk.xyz/", "https://t.myaltbox.com/"}, st.Items[0]["site_urls"])

	_, err = e.srv.ConfigApply(ctx, "sites", ConfigChange{Op: "update", ID: "gtkpw", Values: map[string]any{"preferred_url": "https://evil.example/"}})
	require.Error(t, err)
	assert.Equal(t, http.StatusBadRequest, configStatus(err))
	require.NoError(t, db.First(&site, site.ID).Error)
	assert.Empty(t, site.PreferredURL, "定义外的地址不存")

	_, err = e.srv.ConfigApply(ctx, "sites", ConfigChange{Op: "update", ID: "gtkpw", Values: map[string]any{"preferred_url": "https://t.myaltbox.com"}})
	require.NoError(t, err)
	require.NoError(t, db.First(&site, site.ID).Error)
	assert.Equal(t, "https://t.myaltbox.com/", site.PreferredURL)

	_, err = e.srv.ConfigApply(ctx, "sites", ConfigChange{Op: "update", ID: "gtkpw", Values: map[string]any{"site_urls": []any{"https://evil.example/"}}})
	require.Error(t, err, "能选的地址只给看")
}

// 配置网关：M-Team 这类另有网页地址的站点没有首选地址（请求发到接口地址）。读出来 preferred_url 是空串
// （库里存了也一样）、没有能选的地址；改首选地址回 400，库里不变。
func TestConfigSites_WebURLSiteHasNoPreferredURL(t *testing.T) {
	e := newConfigEnv(t)
	ctx := context.Background()
	db := global.GlobalDB.DB
	site := models.SiteSetting{Name: "mteam", AuthMethod: "api_key", APIKey: "demo-key", IsBuiltin: true, PreferredURL: "https://kp.m-team.cc"}
	require.NoError(t, db.Create(&site).Error)

	st, err := e.srv.ConfigRead(ctx, "sites", "mteam")
	require.NoError(t, err)
	require.Len(t, st.Items, 1)
	assert.Equal(t, "", st.Items[0]["preferred_url"], "库里存的值当作没选")
	assert.Equal(t, []any{}, st.Items[0]["site_urls"], "没有能选的地址")

	_, err = e.srv.ConfigApply(ctx, "sites", ConfigChange{Op: "update", ID: "mteam", Values: map[string]any{"preferred_url": "https://kp.m-team.cc"}})
	require.Error(t, err)
	assert.Equal(t, http.StatusBadRequest, configStatus(err))
	assert.Contains(t, err.Error(), "不能设首选地址")
	require.NoError(t, db.First(&site, site.ID).Error)
	assert.Equal(t, "https://kp.m-team.cc", site.PreferredURL, "拒绝时库里不变")
}

// 配置网关读站点时按小写的站点名找站点定义，和站点配置（siteConfigOf）一样：库里的站点名大小写不同时，
// 能选的地址、首选地址、显示名照样读得出来。
func TestConfigSites_DefinitionLookupLowercasesName(t *testing.T) {
	e := newConfigEnv(t)
	ctx := context.Background()
	db := global.GlobalDB.DB
	require.NoError(t, db.Create(&models.SiteSetting{Name: "GtkPw", AuthMethod: "cookie", IsBuiltin: true, PreferredURL: "https://t.myaltbox.com/"}).Error)

	st, err := e.srv.ConfigRead(ctx, "sites", "GtkPw")
	require.NoError(t, err)
	require.Len(t, st.Items, 1)
	assert.Equal(t, "https://t.myaltbox.com/", st.Items[0]["preferred_url"])
	assert.Len(t, st.Items[0]["site_urls"], 4)
	def, ok := v2.GetDefinitionRegistry().Get("gtkpw")
	require.True(t, ok)
	assert.Equal(t, def.Name, st.Items[0]["display_name"])
}

// 模拟启动时的注册和配置重载。重复相同的网页搜索必须使用当前地址，
// 同一地址重建实例时，保留刚搜到的列表与按站点、编号取种子的索引。
func TestSearchCacheAfterPreferredURLChange(t *testing.T) {
	svc := preferredRefreshEnv(t)
	first, oldHits, _ := countingServer(t, map[string]string{"/torrents.php": preferredSearchPage})
	next, newHits, _ := countingServer(t, map[string]string{"/torrents.php": preferredSearchPage})
	const siteID = "gtkpw"
	site, err := GetSiteRegistry().CreateSite(siteID, v2.SiteCredentials{Cookie: "c=1"}, first.URL)
	require.NoError(t, err)
	svc.RegisterSite(site)
	searchOrchestrator.RegisterSite(site)
	refresh := func(addr string, enabled bool) {
		t.Helper()
		require.NoError(t, RefreshSiteRegistrations(registerRefreshStore{sites: map[models.SiteGroup]models.SiteConfig{
			siteID: {Enabled: &enabled, AuthMethod: "cookie", Cookie: "c=1", APIUrl: first.URL, PreferredURL: addr},
		}}))
	}
	search := func(want string) {
		t.Helper()
		rec := httptest.NewRecorder()
		(&Server{}).apiMultiSiteSearch(rec, httptest.NewRequest(http.MethodPost, "/api/v2/search/multi",
			strings.NewReader(`{"keyword":"demo","sites":["gtkpw"]}`)))
		require.Equal(t, http.StatusOK, rec.Code)
		var resp MultiSiteSearchResponse
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &resp))
		require.Empty(t, resp.Errors)
		require.Len(t, resp.Items, 1)
		assert.Equal(t, want+"/details.php?id=7", resp.Items[0].URL)
		it, ok := searchOrchestrator.CachedTorrent(siteID, "7")
		require.True(t, ok)
		assert.Equal(t, want+"/details.php?id=7", it.URL)
	}
	search(first.URL)
	refresh(first.URL+"/", true)
	search(first.URL)
	assert.Equal(t, int32(1), oldHits.Load())
	refresh(next.URL+"/", true)
	_, ok := searchOrchestrator.CachedTorrent(siteID, "7")
	assert.False(t, ok)
	search(next.URL)
	refresh(next.URL+"/", true)
	search(next.URL)
	assert.Equal(t, int32(1), newHits.Load())
	assert.Equal(t, int32(1), oldHits.Load())
	refresh("", true)
	search(first.URL)
	assert.Equal(t, int32(2), oldHits.Load())
	refresh("", false)
	_, ok = searchOrchestrator.CachedTorrent(siteID, "7")
	assert.False(t, ok)
	assert.Zero(t, searchOrchestrator.CacheSize())
}

// 先读到原配置的一轮同步取完站点后被拖慢，用户又改了首选地址。
// 两轮都结束后，搜索器和用户信息服务应使用后一次保存的地址。
type delayedSiteConfig struct {
	registerRefreshStore
	read, release chan struct{}
}

func (d delayedSiteConfig) ListSites() (map[models.SiteGroup]models.SiteConfig, error) {
	close(d.read)
	<-d.release
	return d.registerRefreshStore.ListSites()
}

func TestRefreshSiteRegistrations_PreferredURLConcurrentSaves(t *testing.T) {
	svc := preferredRefreshEnv(t)
	old, oldHits, _ := countingServer(t, map[string]string{"/torrents.php": preferredSearchPage})
	current, newHits, _ := countingServer(t, map[string]string{"/torrents.php": preferredSearchPage})
	enabled := true
	config := func(addr string) registerRefreshStore {
		return registerRefreshStore{sites: map[models.SiteGroup]models.SiteConfig{
			"gtkpw": {Enabled: &enabled, AuthMethod: "cookie", Cookie: "c=1", PreferredURL: addr},
		}}
	}
	slow := delayedSiteConfig{registerRefreshStore: config(old.URL), read: make(chan struct{}), release: make(chan struct{})}
	first := make(chan error, 1)
	go func() { first <- RefreshSiteRegistrations(slow) }()
	<-slow.read
	// 允许第二轮先返回，串行读取配置时它会等待第一轮结束。
	timer := time.AfterFunc(50*time.Millisecond, func() { close(slow.release) })
	err := RefreshSiteRegistrations(config(current.URL))
	if timer.Stop() {
		close(slow.release)
	}
	require.NoError(t, <-first)
	require.NoError(t, err)
	registered, ok := svc.GetSite("gtkpw")
	require.True(t, ok)
	require.Same(t, registered, searchOrchestrator.GetSite("gtkpw"))
	result, err := searchOrchestrator.Search(t.Context(), v2.MultiSiteSearchQuery{SearchQuery: v2.SearchQuery{Keyword: "demo"}})
	require.NoError(t, err)
	require.Empty(t, result.Errors)
	require.Len(t, result.Items, 1)
	assert.Equal(t, current.URL+"/details.php?id=7", result.Items[0].URL)
	assert.Zero(t, oldHits.Load())
	assert.Equal(t, int32(1), newHits.Load())
}

func newPreferredSiteEnv(t *testing.T, first, next string) (*Server, models.SiteConfig) {
	t.Helper()
	const id = "gtkpw"
	// 全局注册表惰性初始化，先让它读取正式定义，测试用地址只交给本次临时注册表。
	_, ok := v2.GetGlobalSiteRegistry().Get(id)
	require.True(t, ok)
	def, ok := v2.GetDefinitionRegistry().Get(id)
	require.True(t, ok)
	oldURLs := def.URLs
	def.URLs = []string{first + "/", next + "/"}
	t.Cleanup(func() { def.URLs = oldURLs })
	prevDB, prevLog := global.GlobalDB, global.GlobalLogger
	t.Cleanup(func() { global.GlobalDB, global.GlobalLogger = prevDB, prevLog })
	preferredRefreshEnv(t)
	srv := newConfigEnv(t).srv
	db := global.GlobalDB.DB
	require.NoError(t, db.AutoMigrate(&models.SiteTemplate{}))
	enabled := true
	cfg := models.SiteConfig{Enabled: &enabled, AuthMethod: "cookie", Cookie: "c=demo", APIUrl: first}
	require.NoError(t, srv.store.UpsertSiteWithRSS(id, cfg))
	require.NoError(t, RefreshSiteRegistrations(srv.store))
	return srv, cfg
}

// A 的保存先提交，等 B 已经提交并读到配置时，A 的刷新才开始。此时库里可能
// 仍是 B，也可能确实又切回了 A。仅凭 A 的请求体与当前实例相同无法区分两者。
func TestPreferredURLConcurrentSingleSiteRefresh(t *testing.T) {
	const id = "gtkpw"
	for _, tc := range []struct {
		name  string
		reset bool
	}{
		{"lateA", false},
		{"backToA", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			first, oldHits, _ := countingServer(t, nil)
			next, newHits, _ := countingServer(t, nil)
			srv, cfg := newPreferredSiteEnv(t, first.URL, next.URL)
			cfg.Cookie, cfg.PreferredURL = "", next.URL
			require.NoError(t, srv.store.UpsertSiteWithRSS(id, cfg))
			read, release, done := make(chan struct{}), make(chan struct{}), make(chan struct{})
			var held atomic.Bool
			require.NoError(t, global.GlobalDB.DB.Callback().Query().After("gorm:query").Register("test:hold-single-site", func(q *gorm.DB) {
				if _, single := q.Statement.Dest.(*models.SiteSetting); single && held.CompareAndSwap(false, true) {
					close(read)
					select {
					case <-release:
					case <-time.After(4 * time.Second):
						t.Error("单站回读阻塞了并发保存")
					}
				}
			}))
			go func() {
				defer close(done)
				srv.refreshPreferredAddress(id, &next.URL)
			}()
			finish := sync.OnceFunc(func() {
				close(release)
				<-done
			})
			defer finish()
			select {
			case <-read:
			case <-time.After(4 * time.Second):
				t.Fatal("等待单站回读超时")
			}
			want := next.URL
			if tc.reset {
				want, cfg.PreferredURL = first.URL, ""
				require.NoError(t, srv.store.UpsertSiteWithRSS(id, cfg))
			}
			srv.refreshPreferredAddress(id, &first.URL)
			finish()
			site, ok := userInfoService.GetSite(id)
			require.True(t, ok)
			require.Same(t, site, searchOrchestrator.GetSite(id))
			assert.True(t, siteRegistry.UsesBaseURL(site, want), "两次单站刷新结束后应使用最后保存的地址")
			assert.Zero(t, oldHits.Load())
			assert.Zero(t, newHits.Load())
		})
	}
}

// 全量重载读到 B 之后才停用。迟到的快照不能重新注册已停用的站点，
// 但不能因此漏掉同一轮里其他站点的更新。
func TestPreferredURLDisableDuringBatchRefresh(t *testing.T) {
	const id = "gtkpw"
	first, oldHits, _ := countingServer(t, nil)
	next, newHits, _ := countingServer(t, nil)
	srv, cfg := newPreferredSiteEnv(t, first.URL, next.URL)
	enabled := true
	slow := delayedSiteConfig{
		registerRefreshStore: registerRefreshStore{sites: map[models.SiteGroup]models.SiteConfig{
			id:      {Enabled: &enabled, Cookie: "c=demo", PreferredURL: next.URL},
			"hdsky": {Enabled: &enabled, Cookie: "c=other", APIUrl: first.URL},
		}},
		read: make(chan struct{}), release: make(chan struct{}),
	}
	done := make(chan error, 1)
	go func() { done <- RefreshSiteRegistrations(slow) }()
	finish := sync.OnceFunc(func() {
		close(slow.release)
		assert.NoError(t, <-done)
	})
	defer finish()
	<-slow.read
	*cfg.Enabled = false
	require.NoError(t, srv.store.UpsertSiteWithRSS(id, cfg))
	srv.refreshPreferredAddress(id, &first.URL)
	finish()
	assert.NotContains(t, userInfoService.ListSites(), id)
	assert.NotContains(t, searchOrchestrator.ListSites(), id)
	assert.Contains(t, searchOrchestrator.ListSites(), "hdsky")
	assert.Zero(t, oldHits.Load())
	assert.Zero(t, newHits.Load())
}

// 保存成功后，后台批量读取站点还没完成时也要用新地址。保存不带明文 Cookie，
// 站点实例只可使用持久化后的配置。这里用两台本机服务替代站点定义中的地址。
func TestPreferredURLTakesEffectBeforeBackgroundRefresh(t *testing.T) {
	const id = "gtkpw"
	first, oldHits, _ := countingServer(t, map[string]string{"/torrents.php": preferredSearchPage})
	next, newHits, _ := countingServer(t, map[string]string{"/torrents.php": preferredSearchPage})
	srv, cfg := newPreferredSiteEnv(t, first.URL, next.URL)
	db := global.GlobalDB.DB
	search := func(addr string) {
		t.Helper()
		res, err := searchOrchestrator.Search(t.Context(), v2.MultiSiteSearchQuery{SearchQuery: v2.SearchQuery{Keyword: "demo"}, Sites: []string{id}})
		require.NoError(t, err)
		require.Empty(t, res.Errors)
		require.Len(t, res.Items, 1)
		assert.Equal(t, addr+"/details.php?id=7", res.Items[0].URL)
	}
	search(first.URL)
	// 暂停 ListSites 的第一条查询，不阻塞单站回读和配置网关有排序的读回。
	release := make(chan struct{})
	defer close(release)
	var siteReads atomic.Int32
	require.NoError(t, db.Callback().Query().Before("gorm:query").Register("test:hold-all-sites", func(q *gorm.DB) {
		if _, one := q.Statement.Dest.(*models.SiteSetting); one {
			siteReads.Add(1)
		}
		if _, all := q.Statement.Dest.(*[]models.SiteSetting); all && q.Statement.Clauses["ORDER BY"].Expression == nil {
			select {
			case <-release:
			case <-time.After(4 * time.Second):
				t.Error("保存等待了全量站点刷新")
			}
		}
	}))
	post := func(url string) int {
		cfg.Cookie, cfg.PreferredURL = "", url
		body, err := json.Marshal(cfg)
		require.NoError(t, err)
		rec := httptest.NewRecorder()
		srv.apiSiteDetail(rec, httptest.NewRequest(http.MethodPost, "/api/sites/"+id, bytes.NewReader(body)))
		return rec.Code
	}
	require.Equal(t, http.StatusOK, post(next.URL))
	assert.Zero(t, newHits.Load(), "注册时不访问站点")
	search(next.URL)
	assert.Equal(t, int32(1), newHits.Load())
	reads := siteReads.Load()
	srv.refreshPreferredAddress(id, &cfg.PreferredURL)
	assert.Equal(t, reads, siteReads.Load(), "地址未变不额外读取站点凭据")
	require.Equal(t, http.StatusBadRequest, post(next.URL+"/unlisted"))
	search(next.URL)
	assert.Equal(t, int32(1), newHits.Load(), "保存失败不影响原缓存")
	_, err := srv.ConfigApply(t.Context(), "sites", ConfigChange{Op: "update", ID: id, Values: map[string]any{"preferred_url": ""}})
	require.NoError(t, err)
	assert.Equal(t, int32(1), oldHits.Load(), "网关保存时也不访问站点")
	search(first.URL)
	assert.Equal(t, int32(2), oldHits.Load())
	unregistered := func() {
		t.Helper()
		_, ok := userInfoService.GetSite(id)
		assert.False(t, ok, "同一地址停用后用户信息服务立即注销")
		assert.NotContains(t, searchOrchestrator.ListSites(), id, "搜索不再包含已停用站点")
		_, hit := searchOrchestrator.CachedTorrent(id, "7")
		assert.False(t, hit, "停用前的种子链接立即失效")
	}
	*cfg.Enabled = false
	require.Equal(t, http.StatusOK, post(""))
	unregistered()
	setEnabled := func(on bool) {
		t.Helper()
		_, err := srv.ConfigApply(t.Context(), "sites", ConfigChange{Op: "update", ID: id, Values: map[string]any{"enabled": on}})
		require.NoError(t, err)
	}
	setEnabled(true)
	search(first.URL)
	setEnabled(false)
	unregistered()
	assert.Equal(t, int32(3), oldHits.Load(), "重新启用后重新搜索，不复用旧缓存")
	assert.Equal(t, int32(1), newHits.Load())
}
