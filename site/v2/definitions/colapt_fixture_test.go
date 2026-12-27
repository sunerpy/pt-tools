package definitions

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/sunerpy/pt-tools/internal/sitelogin"
	v2 "github.com/sunerpy/pt-tools/site/v2"
)

func init() {
	RegisterFixtureSuite(FixtureSuite{
		SiteID:   "colapt",
		Search:   testColaPTSearch,
		Detail:   testColaPTDetail,
		UserInfo: testColaPTUserInfo,
	})
}

// #1066 的会话、统计与搜索响应裁剪后改写了账号、流量和资源信息。搜索结果的促销标为
// accounting_applied=false，不能因为 download.num=0 就让它通过免费检查。
const (
	colaPTMe    = `{"id":42,"username":"example","session":{"csrf_token":"test-csrf","expires_at":"2099-01-01T00:00:00Z"}}`
	colaPTStats = `{"user":{"id":42,"username":"example"},"class_name":"VIP","billed_uploaded_bytes":"9000",
        "billed_downloaded_bytes":"2000","raw_uploaded_bytes":"6000","raw_downloaded_bytes":"5000",
        "points_balance":"21.23","ratio":null,"joined_at":"2025-01-01T00:00:00Z","seeding":6,
        "leeching":2,"seeding_bytes":"12345678901","unread_messages":3}`
	colaPTMedia = `{"page":2,"page_size":2,"items":[{"media":{"category":"movie","douban_id":"1234567"},"versions":[
        {"id":101,"release_name":"Example.S01","size_bytes":"8589934592","seeders":9,"leechers":3,"completions":4,
        "subtitle":"示例","download_allowed":true,"published_at":"2026-12-23T04:38:59.098077Z",
        "promotion":{"accounting_applied":false,"download":{"num":0,"den":1},"ends_at":"2099-01-01T02:10:00Z"}},
        {"id":102,"release_name":"Example.S02","size_bytes":"9000","download_allowed":true}]}]}`
	// #1005 提供的兼容协议示例，保留了数字/字符串混用与毫秒时间戳。
	colaPTTorrent = `{"id":123,"name":"Example.2026","size":17179869184,"createdDate":1736908200000,
        "smallDescr":"示例","category":405,"status":{"seeders":12,"leechers":"2","timesCompleted":6,
        "discount":"FREE","discountEndTime":4076049600000}}`
	colaPTProfile = `{"id":42,"username":"example","createdDate":1710475200000,"role":2,"lastModifiedDate":1736908200000,
        "memberCount":{"uploaded":9000,"downloaded":"2000","bonus":21.23,"shareRate":4.5},"memberStatus":{"vip":false}}`
	colaPTCookie = "other=private; reelcore_session=test-session"
)

func colaPTSite(t *testing.T, cookie string, reply func(*http.Request) (int, string)) v2.Site {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		status, body := reply(r)
		w.WriteHeader(status)
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(server.Close)
	reg := v2.NewSiteRegistry(nil)
	site, err := reg.CreateSite("colapt", v2.SiteCredentials{APIKey: "test-key", Cookie: cookie}, server.URL)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, site.Close()) })
	return site
}

func colaPTNative(t *testing.T, r *http.Request) (int, string) {
	assert.Equal(t, http.MethodGet, r.Method)
	assert.Empty(t, r.Header.Get("X-API-Key"))
	assert.Equal(t, "reelcore_session=test-session", r.Header.Get("Cookie"))
	if r.URL.Path == "/api/v1/me" {
		assert.Empty(t, r.Header.Get("X-CSRF-Token"))
		return 200, colaPTMe
	}
	assert.Equal(t, "test-csrf", r.Header.Get("X-CSRF-Token"))
	if r.URL.Path == "/api/v1/me/stats" {
		return 200, colaPTStats
	}
	assert.Equal(t, "/api/v1/media", r.URL.Path)
	assert.Equal(t, "示例 & A", r.URL.Query().Get("q"))
	assert.Equal(t, "2", r.URL.Query().Get("page"))
	assert.Equal(t, "2", r.URL.Query().Get("page_size"))
	return 200, colaPTMedia
}

func testColaPTSearch(t *testing.T) {
	RequireNoSecrets(t, "media", colaPTMedia)
	site := colaPTSite(t, colaPTCookie, func(r *http.Request) (int, string) { return colaPTNative(t, r) })
	items, err := site.Search(t.Context(), v2.SearchQuery{Keyword: "示例 & A", Page: 2, PageSize: 2})
	require.NoError(t, err)
	require.Len(t, items, 2)
	assert.Equal(t, "version-101", items[0].ID)
	assert.Equal(t, "Example.S01", items[0].Title)
	assert.Equal(t, "1234567", items[0].DoubanID)
	assert.Equal(t, "colapt", items[0].SourceSite)
	assert.Equal(t, int64(8)<<30, items[0].SizeBytes)
	assert.Equal(t, time.Date(2026, 12, 23, 4, 38, 59, 0, time.UTC).Unix(), items[0].UploadedAt)
	assert.Equal(t, 9, items[0].Seeders)
	assert.Equal(t, 4, items[0].Snatched)
	assert.False(t, items[0].IsFree())
	assert.Empty(t, items[0].DownloadURL)
	_, err = site.Download(t.Context(), "101")
	require.ErrorIs(t, err, v2.ErrNotImplemented)
	assert.Nil(t, site.(v2.DetailFetcherProvider).GetDetailFetcher())
	_, err = site.(*colaReadOnlySite).GetDriver().(*colaDriver).GetTorrentDetail(t.Context(), "101", "", "")
	require.ErrorIs(t, err, v2.ErrTorrentDetailUnavailable)
}

func testColaPTDetail(t *testing.T) {
	RequireNoSecrets(t, "compatibility", colaPTTorrent)
	site := colaPTSite(t, "", func(r *http.Request) (int, string) {
		assert.Equal(t, http.MethodPost, r.Method)
		assert.Equal(t, "test-key", r.Header.Get("X-API-Key"))
		assert.Empty(t, r.Header.Get("Cookie"))
		assert.Empty(t, r.Header.Get("X-CSRF-Token"))
		if r.URL.Path == "/api/torrent/search" {
			return 200, `{"code":0,"data":{"data":[` + colaPTTorrent + `]}}`
		}
		assert.Equal(t, "/api/torrent/detail", r.URL.Path)
		assert.Equal(t, "123", r.FormValue("id"))
		return 200, `{"code":"0","data":` + colaPTTorrent + `}`
	})
	items, err := site.Search(t.Context(), v2.SearchQuery{Keyword: "Example"})
	require.NoError(t, err)
	require.Len(t, items, 1)
	assert.Equal(t, "/api/site/colapt/torrent/123/download", items[0].DownloadURL)
	assert.Empty(t, items[0].URL, "未提供实际详情页 URL")
	item, err := site.(v2.DetailFetcherProvider).GetDetailFetcher().GetTorrentDetail(t.Context(), "123", "", "")
	require.NoError(t, err)
	for _, got := range []*v2.TorrentItem{item, &items[0]} {
		assert.Equal(t, "123", got.ID)
		assert.Equal(t, "Example.2026", got.Title)
		assert.Equal(t, "示例", got.GetSubTitle())
		assert.Equal(t, int64(16)<<30, got.SizeBytes)
		assert.Equal(t, int64(1736908200), got.UploadedAt)
		assert.Equal(t, 2, got.Leechers)
		assert.Equal(t, v2.DiscountFree, got.DiscountLevel)
		assert.Equal(t, int64(4076049600), got.DiscountEndTime.Unix())
	}
}

func testColaPTUserInfo(t *testing.T) {
	RequireNoSecrets(t, "session", colaPTMe)
	RequireNoSecrets(t, "stats", colaPTStats)
	site := colaPTSite(t, colaPTCookie, func(r *http.Request) (int, string) { return colaPTNative(t, r) })
	info, err := site.GetUserInfo(t.Context())
	require.NoError(t, err)
	assert.Equal(t, "42", info.UserID)
	assert.Equal(t, "example", info.Username)
	assert.Equal(t, int64(9000), info.Uploaded)
	assert.Equal(t, int64(2000), info.Downloaded)
	assert.Equal(t, int64(6000), info.TrueUploaded)
	assert.Equal(t, int64(5000), info.TrueDownloaded)
	assert.Equal(t, 4.5, info.Ratio)
	assert.Equal(t, 21.23, info.Bonus)
	assert.Equal(t, 6, info.Seeding)
	assert.Equal(t, int64(12345678901), info.SeederSize)
	assert.Equal(t, 2, info.Leeching)
	assert.Equal(t, 3, info.UnreadMessageCount)
	assert.Equal(t, time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC).Unix(), info.JoinDate)
	assert.Zero(t, info.LastAccess)
	assert.Zero(t, info.BonusPerHour)
}

func TestColaPTCompatProfile(t *testing.T) {
	RequireNoSecrets(t, "profile", colaPTProfile)
	site := colaPTSite(t, "", func(r *http.Request) (int, string) {
		assert.Equal(t, "test-key", r.Header.Get("X-API-Key"))
		assert.Empty(t, r.Header.Get("Cookie"))
		switch r.URL.Path {
		case "/api/member/profile":
			return 200, `{"code":"0","data":` + colaPTProfile + `}`
		case "/api/tracker/mybonus":
			return 403, `{"error":{"code":"api_key_scope_denied","message":"PRIVATE"}}`
		case "/api/tracker/myPeerStatus":
			return 200, `{"code":0,"data":{"seeder":2,"leecher":"1"}}`
		case "/api/member/getUserTorrentList":
			return 200, `{"code":0,"data":{"data":[{"torrent":{"size":"1024"}},{"torrent":{"size":2048}}]}}`
		default:
			t.Errorf("unexpected path %q", r.URL.Path)
			return 404, ""
		}
	})
	info, err := site.GetUserInfo(t.Context())
	var partial *v2.PartialUserInfoError
	require.ErrorAs(t, err, &partial)
	assert.NotContains(t, err.Error(), "PRIVATE")
	assert.Equal(t, []string{"bonusPerHour"}, partial.Missing)
	assert.Zero(t, info.BonusPerHour)
	assert.Equal(t, int64(1736908200), info.LastAccess)
	assert.Equal(t, int64(1710475200), info.JoinDate)
	assert.Equal(t, 2, info.Seeding)
	assert.Equal(t, 1, info.Leeching)
	assert.Equal(t, int64(3072), info.SeederSize)
	assert.Equal(t, 4.5, info.Ratio)
	assert.Equal(t, 21.23, info.Bonus)
	assert.Equal(t, "42", info.UserID)
	assert.Equal(t, int64(2000), info.Downloaded)
}

func TestColaPTFailures(t *testing.T) {
	for _, tc := range []struct {
		name, cookie string
		status       int
		body         string
		want         error
	}{
		{"scope", "", 403, `{"error":{"code":"api_key_scope_denied","reason":"api_key_scope_denied","message":"PRIVATE"}}`, v2.ErrInvalidCredentials},
		{"session", colaPTCookie, 401, "PRIVATE", v2.ErrSessionExpired},
		{"challenge", "", 403, "cf_chl_opt PRIVATE", v2.ErrCloudflareChallenge},
		{"rate", "", 429, "PRIVATE", v2.ErrRateLimited},
		{"login html", colaPTCookie, 200, "<html>PRIVATE</html>", v2.ErrParseError},
		{"bad search", "", 200, `{"code":0,"data":{"items":[]}}`, v2.ErrParseError},
	} {
		t.Run(tc.name, func(t *testing.T) {
			site := colaPTSite(t, tc.cookie, func(r *http.Request) (int, string) { return tc.status, tc.body })
			_, err := site.Search(t.Context(), v2.SearchQuery{})
			require.ErrorIs(t, err, tc.want)
			assert.NotContains(t, err.Error(), "PRIVATE")
			if tc.name == "scope" {
				_, err = site.GetUserInfo(t.Context())
				require.ErrorIs(t, err, v2.ErrInvalidCredentials)
				assert.Contains(t, err.Error(), "api_key_scope_denied")
				assert.NotContains(t, err.Error(), "PRIVATE")
			}
		})
	}
}

func TestColaPTDownload(t *testing.T) {
	other := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { t.Error("不应访问签发接口以外的服务") }))
	t.Cleanup(other.Close)
	for _, variant := range []string{"valid", "wrong host", "login html", "redirect"} {
		t.Run(variant, func(t *testing.T) {
			site := colaPTSite(t, "", func(r *http.Request) (int, string) {
				if r.URL.Path == "/api/torrent/genDlToken" {
					assert.Equal(t, "123", r.FormValue("id"))
					assert.Equal(t, "test-key", r.Header.Get("X-API-Key"))
					base := "http://" + r.Host
					if variant == "wrong host" {
						base = other.URL
					}
					return 200, fmt.Sprintf(`{"code":0,"data":"%s/sample?sign=PRIVATE"}`, base)
				}
				assert.Equal(t, "/sample", r.URL.Path)
				assert.Empty(t, r.Header.Get("X-API-Key"))
				assert.Empty(t, r.Header.Get("Cookie"))
				if variant == "login html" {
					return 200, "<html>PRIVATE</html>"
				}
				if variant == "redirect" {
					return 302, "PRIVATE"
				}
				return 200, "d4:infod4:name1:xee"
			})
			_, err := site.Download(t.Context(), "version-123")
			require.ErrorIs(t, err, v2.ErrInvalidTorrentID)
			data, err := site.Download(t.Context(), "123")
			if variant == "valid" {
				require.NoError(t, err)
				assert.Equal(t, "d4:infod4:name1:xee", string(data))
				return
			}
			require.Error(t, err)
			assert.NotContains(t, err.Error(), "PRIVATE")
			assert.Empty(t, data)
		})
	}
}

func TestColaPTCredentialsAndProbe(t *testing.T) {
	reg := v2.NewSiteRegistry(nil)
	meta, ok := reg.Get("colapt")
	require.True(t, ok)
	assert.Equal(t, v2.AuthMethodCookieAndAPIKey, meta.AuthMethod)
	assert.Equal(t, colaAPI+"/", meta.DefaultBaseURL)
	_, err := reg.CreateSite("colapt", v2.SiteCredentials{}, "")
	require.Error(t, err)
	_, err = reg.CreateSite("colapt", v2.SiteCredentials{APIKey: "test-key", Cookie: "unrelated=PRIVATE"}, "")
	require.Error(t, err)
	assert.NotContains(t, err.Error(), "PRIVATE")
	native, err := reg.CreateSite("colapt", v2.SiteCredentials{APIKey: "test-key", Cookie: colaPTCookie}, "")
	require.NoError(t, err)
	defer native.Close()
	driver := native.(*colaReadOnlySite).GetDriver().(*colaDriver)
	assert.Equal(t, colaWeb, driver.base)
	assert.Empty(t, driver.key)
	assert.Equal(t, "reelcore_session=test-session", driver.session)
	support, reason := v2.AttendanceSupport(ColaPTDefinition)
	assert.False(t, support)
	assert.Contains(t, reason, "尚未核实")
	for _, tc := range []struct {
		name, cookie string
		status       int
		body         string
		want         sitelogin.ProbeStatus
	}{
		{"key denied", "", 403, `{"error":{"code":"api_key_scope_denied"}}`, sitelogin.KEY_ERROR},
		{"expired", colaPTCookie, 401, "", sitelogin.SESSION_EXPIRED},
		{"rate limited", "", 429, "", sitelogin.RATE_LIMITED},
		{"no access timestamp", colaPTCookie, 200, colaPTStats, sitelogin.PARSE_ERROR},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := colaPTSite(t, tc.cookie, func(r *http.Request) (int, string) {
				if r.URL.Path == "/api/v1/me" {
					return 200, colaPTMe
				}
				return tc.status, tc.body
			})
			res, probeErr := sitelogin.HTTPTransport{}.FetchUserInfo(t.Context(), ColaPTDefinition, s, nil)
			require.NoError(t, probeErr)
			assert.Equal(t, tc.want, res.Status)
			assert.Nil(t, res.LastAccessAt)
		})
	}
}

func TestColaPTInvalidAndEmptyData(t *testing.T) {
	for _, tc := range []string{`{}`, `{"items":[{}]}`, `{"items":[{"versions":[{"download_allowed":true,"id":1}]}]}`} {
		_, err := colaMedia([]byte(tc))
		require.ErrorIs(t, err, v2.ErrParseError)
	}
	for _, tc := range []string{`{"items":[]}`, `{"items":[{"versions":[{"download_allowed":false}]}]}`} {
		items, err := colaMedia([]byte(tc))
		require.NoError(t, err)
		assert.Empty(t, items)
	}
	for _, sample := range []string{`{"code":"0","data":{}}`, `{"code":0,"data":{"id":123,"name":"sample","size":"wrong"}}`, `{"code":500,"message":"PRIVATE"}`, `{"code":0,"data":{"id":123}}`} {
		site := colaPTSite(t, "", func(*http.Request) (int, string) { return 200, sample })
		_, err := site.(v2.DetailFetcherProvider).GetDetailFetcher().GetTorrentDetail(t.Context(), "123", "", "")
		require.Error(t, err)
		assert.NotContains(t, err.Error(), "PRIVATE")
	}
	_, err := colaStats("1", "user", "100", "", "", "")
	require.ErrorIs(t, err, v2.ErrParseError, "缺计费下载量不能用 0 代替")
	assert.Equal(t, int64(1736908200), colaTime([]byte("1736908200")))
	assert.Equal(t, int64(1736908200), colaTime([]byte(`"2025-01-15T10:30:00.000+0800"`)))
	assert.Zero(t, colaTime([]byte("null")))
	s := colaPTSite(t, "", func(r *http.Request) (int, string) {
		return 200, `{"code":"0","data":{"data":[{"id":"101","name":"old","size":"100","status":{"discount":"FREE","discountEndTime":1736908200}},
        {"id":"102","name":"unknown","size":"200","status":{"discount":"FREE","discountEndTime":null}}]}}`
	})
	items, err := s.Search(t.Context(), v2.SearchQuery{})
	require.NoError(t, err)
	require.Len(t, items, 2)
	assert.False(t, items[0].IsFree())
	assert.Equal(t, v2.FreeUnknown, items[1].Promotion(time.Now()).Validity)
}

func TestColaPTPeerStatsPartial(t *testing.T) {
	for _, tc := range []struct {
		name, peers, list string
		missing           []string
		count             int
		size              int64
	}{
		{"none", `{"seeder":0,"leecher":0}`, "", nil, 0, 0},
		{"unknown", `{}`, `{"total":1,"totalPages":1,"data":[{"torrent":{"size":300}}]}`, []string{"leeching"}, 1, 300},
		{"missing list", `{}`, `{}`, []string{"leeching", "seeding", "seederSize"}, 0, 0},
		{"bad row", `{"seeder":1,"leecher":0}`, `{"data":[{"torrent":{}}]}`, []string{"seederSize"}, 1, 0},
		{"truncated", `{"seeder":2,"leecher":0}`, `{"data":[{"torrent":{"size":123}}]}`, []string{"seederSize"}, 2, 0},
		{"inconsistent", `{"seeder":1,"leecher":0}`, `{"total":2,"data":[{"torrent":{"size":123}}]}`, []string{"seederSize"}, 1, 0},
		{"page bound", `{"seeder":1,"leecher":0}`, `{"totalPages":100000,"data":[{"torrent":{"size":123}}]}`, []string{"seederSize"}, 1, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			site := colaPTSite(t, "", func(r *http.Request) (int, string) {
				var payload string
				switch r.URL.Path {
				case "/api/member/profile":
					payload = strings.Replace(colaPTProfile, `"lastModifiedDate":1736908200000`, `"other":true`, 1)
				case "/api/tracker/mybonus":
					payload = `{"formulaParams":{"finalBs":"5.25"}}`
				case "/api/tracker/myPeerStatus":
					payload = tc.peers
				case "/api/member/getUserTorrentList":
					assert.NotEmpty(t, tc.list)
					payload = tc.list
				default:
					t.Errorf("unexpected endpoint %s", r.URL.Path)
				}
				return 200, `{"code":"0","data":` + payload + `}`
			})
			info, err := site.GetUserInfo(t.Context())
			if tc.missing == nil {
				require.NoError(t, err)
			} else {
				var partial *v2.PartialUserInfoError
				require.ErrorAs(t, err, &partial)
				assert.Equal(t, tc.missing, partial.Missing)
			}
			assert.Zero(t, info.LastAccess)
			assert.Equal(t, 5.25, info.BonusPerHour)
			assert.Equal(t, tc.count, info.Seeding)
			assert.Equal(t, tc.size, info.SeederSize)
		})
	}
}

func TestColaPTRejectsCredentialRedirect(t *testing.T) {
	sink := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		t.Error("API Key、CSRF 与会话不能跟随重定向")
	}))
	t.Cleanup(sink.Close)
	for _, cookie := range []string{colaPTCookie, ""} {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == "/api/v1/me" {
				_, _ = w.Write([]byte(colaPTMe))
				return
			}
			http.Redirect(w, r, sink.URL+"/private?value=PRIVATE", http.StatusTemporaryRedirect)
		}))
		t.Cleanup(server.Close)
		site, err := v2.NewSiteRegistry(nil).CreateSite("colapt", v2.SiteCredentials{APIKey: "test-key", Cookie: cookie}, server.URL)
		require.NoError(t, err)
		t.Cleanup(func() { require.NoError(t, site.Close()) })
		_, err = site.Search(t.Context(), v2.SearchQuery{})
		var status *v2.HTTPStatusError
		require.ErrorAs(t, err, &status)
		assert.Equal(t, http.StatusTemporaryRedirect, status.Code)
		assert.NotContains(t, err.Error(), "PRIVATE")
	}
}

func TestColaPTNativeStatsFailures(t *testing.T) {
	for _, tc := range []struct {
		status int
		data   string
		want   error
	}{
		{401, "PRIVATE", v2.ErrSessionExpired},
		{200, `{"user":{"id":"1","username":"anonymous"}}`, v2.ErrParseError},
		{200, "<html>PRIVATE</html>", v2.ErrParseError},
		{200, strings.Replace(colaPTStats, "seeding_bytes", "other", 1), v2.ErrSeedingSizeUnknown},
	} {
		s := colaPTSite(t, colaPTCookie, func(r *http.Request) (int, string) {
			if r.URL.Path == "/api/v1/me" {
				return 200, colaPTMe
			}
			return tc.status, tc.data
		})
		_, err := s.GetUserInfo(t.Context())
		require.ErrorIs(t, err, tc.want)
		assert.NotContains(t, err.Error(), "PRIVATE")
	}
}

func TestColaPTModeSwitchInvalidatesCache(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/v1/me":
			_, _ = w.Write([]byte(colaPTMe))
		case "/api/v1/media":
			_, _ = w.Write([]byte(colaPTMedia))
		case "/api/torrent/search":
			_, _ = w.Write([]byte(`{"code":"0","data":{"data":[` + colaPTTorrent + `]}}`))
		default:
			t.Errorf("unexpected path %s", r.URL.Path)
		}
	}))
	t.Cleanup(server.Close)
	reg := v2.NewSiteRegistry(nil)
	cache := v2.NewCachedSearchOrchestrator(v2.NewSearchOrchestrator(v2.SearchOrchestratorConfig{}), v2.SearchCacheConfig{})
	register := func(cookie string) v2.Site {
		t.Helper()
		s, err := reg.CreateSite("colapt", v2.SiteCredentials{APIKey: "test-key", Cookie: cookie}, server.URL)
		require.NoError(t, err)
		t.Cleanup(func() { require.NoError(t, s.Close()) })
		assert.True(t, reg.UsesBaseURL(s, server.URL))
		cache.RegisterSite(s)
		return s
	}
	q := v2.MultiSiteSearchQuery{SearchQuery: v2.SearchQuery{Keyword: "Example"}, Sites: []string{"colapt"}}
	search := func(id string) {
		t.Helper()
		result, err := cache.Search(t.Context(), q)
		require.NoError(t, err)
		require.Empty(t, result.Errors)
		_, ok := cache.CachedTorrent("colapt", id)
		assert.True(t, ok, id)
	}
	register("")
	search("123")
	native := register(colaPTCookie)
	assert.Nil(t, native.(v2.DetailFetcherProvider).GetDetailFetcher())
	assert.Zero(t, cache.CacheSize())
	_, ok := cache.CachedTorrent("colapt", "123")
	assert.False(t, ok)
	search("version-101")
	register("reelcore_session=next")
	assert.Equal(t, 1, cache.CacheSize(), "同模式换凭据保持现有缓存策略")
	register("")
	assert.Zero(t, cache.CacheSize())
	_, ok = cache.CachedTorrent("colapt", "version-101")
	assert.False(t, ok)
	search("123")
}
