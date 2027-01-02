package definitions

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/PuerkitoBio/goquery"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/sunerpy/pt-tools/internal/sitelogin"
	v2 "github.com/sunerpy/pt-tools/site/v2"
)

func init() {
	for _, def := range []*v2.SiteDefinition{SkyeySnowDefinition, SkyeySnowAltDefinition} {
		RegisterFixtureSuite(FixtureSuite{SiteID: def.ID,
			Search:   func(t *testing.T) { testSkyeySnowSearch(t, def) },
			Detail:   func(t *testing.T) { testSkyeySnowDetail(t, def) },
			UserInfo: func(t *testing.T) { testSkyeySnowUserInfo(t, def) },
		})
	}
}

// Reduced anonymous structure from #1102. All values are synthetic.
const skyeysnowSearch = `<!doctype html><html><head><meta charset="utf-8"><title>匿名结构样本</title></head><body><div id="um"><strong class="vwmy"><a href="home.php?mod=space&amp;uid=12345">SampleUser</a></strong></div><table class="torrents"><tbody><tr><td class="colhead">类型</td><td class="colhead">标题</td><td class="colhead"><a><img alt="发布时间" title="发布时间"></a></td><td class="colhead"><a><img alt="大小" title="大小"></a></td><td class="colhead"><a><img alt="网盘下载数" title="网盘下载数"></a></td><td class="colhead"><a><img alt="下载数" title="下载数"></a></td><td class="colhead"><a><img alt="种子数" title="种子数"></a></td><td class="colhead">发布者</td></tr><tr><td class="rowfollow nowrap"><font><a href="/forum.php?mod=torrents">Rip:BDRip</a></font></td><td class="rowfollow"><table class="torrentname"><tbody><tr><td class="embedded torrent_title"><a href="/forum.php?mod=viewthread&amp;tid=123" title="Sample title"><b>Sample title</b></a></td><td class="embedded"><a href="/download.php?id=456"><img class="download" alt="下载"></a></td></tr></tbody></table></td><td class="rowfollow nowrap">2026-01-01<br>12:00:00</td><td class="rowfollow">2.00 GB</td><td class="rowfollow">5</td><td class="rowfollow">1</td><td class="rowfollow">3</td><td class="rowfollow"><span class="nowrap"><font><b>SampleAuthor</b></font></span></td></tr></tbody></table></body></html>`
const skyeysnowDetail = `<!doctype html><html><head><meta charset="utf-8"><title>匿名结构样本</title></head><body><div id="um"><strong class="vwmy"><a href="home.php?mod=space&amp;uid=12345">SampleUser</a></strong></div><div id="postlist"><table class="plhin"><tbody><tr><td class="plc"><h1 class="ts"><a>分类</a><span id="thread_subject">Sample title</span></h1><div class="pct"><div class="pi"><a href="download.php?id=456">下载种子</a></div><div class="pcb"><div class="t_fsz"><table><tbody><tr><td class="t_f"><font>Sample description</font><br><font>2.00 GB</font></td></tr></tbody></table></div></div></div></td></tr></tbody></table></div></body></html>`
const skyeysnowUser = `<!doctype html><html><head><meta charset="utf-8"><title>匿名结构样本</title></head><body><div id="um"><strong class="vwmy"><a href="home.php?mod=space&amp;uid=12345">SampleUser</a></strong></div><div id="ct"><div class="mn"><div class="bm_c u_profile"><div class="pbm mbm bbda cl"><h2 class="mbn">SampleUser</h2><ul class="cl bbda pbm mbm"><li><em>用户组</em><a href="home.php?mod=spacecp&amp;ac=usergroup">用户组: Lv.4 小雪</a><br><em>分享率</em>2.00</li></ul></div><ul id="pbbs" class="pf_l cl"><li><em>注册时间</em>2020-01-01</li><li><em>最后访问</em>2026-01-01</li></ul><ul id="psts" class="pf_l cl"><li><em>保种积分</em>1000</li><li><em>积分</em>2000</li><li><em>金币</em>500</li><li><em>做种数估计</em>3</li><li><em>经验</em>150</li><li><em>爱</em>10</li><li><em>保种时间</em>12 小时</li><li><em>上传积分/上传量</em>100 / 20.00 GB</li><li><em>实际上传/实际保种</em>20.00 GB / 10.00 GB</li><li><em>完成体积</em>8.00 GB</li><li><em>下载积分/下载量</em>50 / 10.00 GB</li><li><em>网盘下载/实际下载</em>2.00 GB / 10.00 GB</li></ul></div></div></div></body></html>`
const skyeysnowFile = "d8:announce22:https://example.invalid4:infod6:lengthi1e4:name4:fake12:piece lengthi16384e6:pieces20:aaaaaaaaaaaaaaaaaaaaee"

func skyeysnowFixture(t *testing.T, handler http.HandlerFunc) v2.Site {
	t.Helper()
	return skyeysnowFixtureFor(t, SkyeySnowDefinition, handler)
}
func skyeysnowFixtureFor(t *testing.T, def *v2.SiteDefinition, handler http.HandlerFunc) v2.Site {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "fixture=1", r.Header.Get("Cookie"))
		handler(w, r)
	}))
	t.Cleanup(server.Close)
	base, err := url.Parse(server.URL)
	require.NoError(t, err)
	site := newSkyeySnowSite(v2.SiteConfig{ID: def.ID, Name: def.Name}, nil, base, "fixture=1")
	t.Cleanup(func() { _ = site.Close() })
	return site
}

func testSkyeySnowSearch(t *testing.T, def *v2.SiteDefinition) {
	site := skyeysnowFixtureFor(t, def, func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "/forum.php", r.URL.Path)
		if r.URL.Query().Get("mod") == "viewthread" {
			assert.Equal(t, "123", r.URL.Query().Get("tid"))
			fmt.Fprint(w, skyeysnowDetail)
			return
		}
		assert.Equal(t, "torrents", r.URL.Query().Get("mod"))
		assert.Equal(t, "A & B", r.URL.Query().Get("search"))
		assert.Equal(t, "2", r.URL.Query().Get("page"))
		fmt.Fprint(w, skyeysnowSearch)
	})
	items, e := site.Search(t.Context(), v2.SearchQuery{Keyword: "A & B", Page: 2})
	require.NoError(t, e)
	require.Len(t, items, 1)
	item := items[0]
	assert.Equal(t, "123", item.ID)
	assert.Equal(t, "Sample title", item.Title)
	assert.EqualValues(t, 2<<30, item.SizeBytes)
	assert.Equal(t, 3, item.Seeders)
	assert.Equal(t, 1, item.Leechers)
	assert.Positive(t, item.UploadedAt)
	assert.Equal(t, "/api/site/skyeysnow/torrent/123/download", item.DownloadURL)
	assert.True(t, strings.HasSuffix(item.URL, "/forum.php?mod=viewthread&tid=123"))
}

func testSkyeySnowDetail(t *testing.T, def *v2.SiteDefinition) {
	site := skyeysnowFixtureFor(t, def, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.RequestURI() {
		case "/forum.php?mod=viewthread&tid=123":
			fmt.Fprint(w, skyeysnowDetail)
		case "/download.php?id=456":
			fmt.Fprint(w, skyeysnowFile)
		default:
			t.Errorf("unexpected request path %s", r.URL.Path)
			w.WriteHeader(404)
		}
	})
	b, e := site.Download(t.Context(), "123")
	require.NoError(t, e)
	assert.Equal(t, skyeysnowFile, string(b))
	_, e = site.Download(t.Context(), "../bad")
	require.Error(t, e)
}

func testSkyeySnowUserInfo(t *testing.T, def *v2.SiteDefinition) {
	site := skyeysnowFixtureFor(t, def, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/" {
			fmt.Fprint(w, skyeysnowSearch)
			return
		}
		assert.Equal(t, "/home.php?mod=space&uid=12345", r.URL.RequestURI())
		fmt.Fprint(w, skyeysnowUser)
	})
	info, e := site.GetUserInfo(t.Context())
	require.NoError(t, e)
	assert.Equal(t, "SampleUser", info.Username)
	assert.Equal(t, "12345", info.UserID)
	assert.EqualValues(t, 20<<30, info.Uploaded)
	assert.EqualValues(t, 10<<30, info.Downloaded)
	assert.Equal(t, 2.0, info.Ratio)
	assert.Equal(t, 3, info.Seeding)
	assert.Equal(t, 1000.0, info.Bonus)
	assert.Equal(t, "Lv.4 小雪", info.Rank)
	assert.Positive(t, info.LastAccess)
	assert.Positive(t, info.JoinDate)
	result, err := sitelogin.Probe(t.Context(), def, site, sitelogin.NewFakeClock(time.Now()))
	require.NoError(t, err)
	require.Equal(t, sitelogin.OK, result.Status)
	require.NotNil(t, result.LastAccessAt)
	require.Equal(t, info.LastAccess, result.LastAccessAt.Unix())
}

func TestSkyeySnowGuards(t *testing.T) {
	ok, reason := v2.AttendanceSupport(SkyeySnowDefinition)
	require.False(t, ok)
	require.Contains(t, reason, "无需签到")
	for _, def := range []*v2.SiteDefinition{SkyeySnowDefinition, SkyeySnowAltDefinition} {
		base := def.URLs[0]
		link, ok := v2.TorrentPageURL(def, base, "123")
		require.True(t, ok)
		id, ok := v2.ParseTorrentPageURL(def, link)
		require.True(t, ok)
		require.Equal(t, "123", id)
		require.True(t, v2.IsTorrentPageLink(def, link))
		require.False(t, v2.IsTorrentPageLink(def, link+"&token=example"))
	}
	site := skyeysnowFixture(t, func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `<form><input type=password></form>`)
	})
	_, e := site.GetUserInfo(t.Context())
	require.ErrorIs(t, e, v2.ErrSessionExpired)
	_, e = v2.NewSiteRegistry(nil).CreateSite("skyeysnow", v2.SiteCredentials{}, "")
	require.Error(t, e)
	free, e := site.Search(t.Context(), v2.SearchQuery{FreeOnly: true})
	require.ErrorIs(t, e, v2.ErrSessionExpired)
	require.Empty(t, free)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	_, e = site.Search(ctx, v2.SearchQuery{})
	require.ErrorIs(t, e, context.Canceled)
	for _, target := range []string{"https://example.invalid/download.php?id=456", "/wrong"} {
		bad := skyeysnowFixture(t, func(w http.ResponseWriter, r *http.Request) {
			assert.Equal(t, "/forum.php?mod=viewthread&tid=123", r.URL.RequestURI())
			fmt.Fprint(w, strings.ReplaceAll(skyeysnowDetail, "download.php?id=456", target))
		})
		_, e = bad.Download(t.Context(), "123")
		require.Error(t, e)
	}
}

func TestSkyeySnowThreadID(t *testing.T) {
	def := SkyeySnowAltDefinition
	// Download attachment IDs cannot be used to construct Discuz thread URLs.
	_, ok := v2.ParseTorrentPageURL(def, "https://skyeysnow.com/download.php?id=456")
	assert.False(t, ok)
	for _, q := range []string{"mod=redirect&tid=123", "mod=viewthread&tid=123&tid=456", "mod=viewthread&tid=123&key=x"} {
		assert.False(t, v2.IsTorrentPageLink(def, "https://skyeysnow.com/forum.php?"+q))
	}
}

func TestSkyeySnowAttachmentLinks(t *testing.T) {
	for _, id := range []string{"456", "789"} {
		site := skyeysnowFixture(t, func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == "/download.php" {
				assert.Equal(t, "456", id)
				assert.Equal(t, "id=456", r.URL.RawQuery)
				fmt.Fprint(w, skyeysnowFile)
				return
			}
			fmt.Fprintf(w, `<div class="pi"><b><a href="download.php?id=%s&amp;passkey=fixture">alternate</a></b><a href="download.php?id=456">standard</a></div>`, id)
		})
		_, err := site.Download(t.Context(), "123")
		if id == "456" {
			require.NoError(t, err)
		} else {
			require.ErrorIs(t, err, v2.ErrParseError)
		}
	}
}

// Synthetic Discuz fragments. An authenticated search can omit the entire
// results table, while login and error pages can also return HTTP 200.
func TestSkyeySnowSearchPageStates(t *testing.T) {
	const member = `<div id="um"><strong class="vwmy">SampleUser</strong></div>`
	const input = `<input name="search">`
	const marker = `<div><div> Nothing Find </div></div>`
	const search = `<div id="ct">` + input + marker + `</div>`
	const shell = member + search
	for _, tc := range []struct {
		name, html string
		want       error
	}{
		{"empty without table", shell, nil},
		{"no empty marker", member + `<div id="ct">` + input + `</div>`, v2.ErrParseError},
		{"unrelated text", member + `<div id="ct">` + input + `<div>Nothing Find failed</div></div>`, v2.ErrParseError},
		{"marker outside content", member + marker + `<div id="ct">` + input + `</div>`, v2.ErrParseError},
		{"generic search outside content", member + input + `<div id="ct">` + marker + `</div>`, v2.ErrParseError},
		{"discuz login", `<div id="messagetext">您需要先登录才能继续本操作</div>`, v2.ErrSessionExpired},
		{"traditional login", `<div id="messagetext">請重新登入</div>`, v2.ErrSessionExpired},
		{"thread without table", member + `<div id="ct">` + input + marker + `<a href="forum.php?mod=viewthread&amp;tid=1">link</a></div>`, v2.ErrParseError},
		{"header only", shell + `<table class="torrents"><tr><td class="colhead">标题</td></tr></table>`, v2.ErrParseError},
		{"login form", search + `<form><input type="password"></form>`, v2.ErrSessionExpired},
		{"login required", `<div id="messagetext">抱歉，您尚未登录，请登录后再试</div>`, v2.ErrSessionExpired},
		{"expired session", shell + `<div id="messagetext">登录状态已失效，请重新登录</div>`, v2.ErrSessionExpired},
		{"site error", shell + `<div id="messagetext">系统维护中</div>`, v2.ErrParseError},
		{"unknown page", `<html><body>unexpected</body></html>`, v2.ErrParseError},
		{"missing member", search, v2.ErrParseError},
		{"missing search", member + `<div id="ct">` + marker + `</div>`, v2.ErrParseError},
		{"missing container", member + `<input name="search">`, v2.ErrParseError},
		{"orphan title", shell + `<table><tr><td class="torrent_title">x</td></tr></table>`, v2.ErrParseError},
		{"unrecognized table", shell + `<table class="torrents"><tr><td>unexpected</td></tr></table>`, v2.ErrParseError},
		{"changed row markup", strings.Replace(skyeysnowSearch, "torrent_title", "changed_title", 1), v2.ErrParseError},
		{"invalid thread", strings.Replace(skyeysnowSearch, "tid=123", "tid=invalid", 1), v2.ErrParseError},
	} {
		t.Run(tc.name, func(t *testing.T) {
			site := skyeysnowFixture(t, func(w http.ResponseWriter, r *http.Request) {
				assert.Equal(t, "torrents", r.URL.Query().Get("mod"))
				fmt.Fprint(w, tc.html)
			})
			items, err := site.Search(t.Context(), v2.SearchQuery{Keyword: "Sample"})
			require.ErrorIs(t, err, tc.want)
			require.Empty(t, items)
		})
	}
}

func TestSkyeySnowProfilePointsUnit(t *testing.T) {
	site := skyeysnowFixture(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/" {
			fmt.Fprint(w, skyeysnowSearch)
			return
		}
		fmt.Fprint(w, strings.Replace(skyeysnowUser, "</em>1000</li>", "</em>1,234.5&nbsp;G</li>", 1))
	})
	info, err := site.GetUserInfo(t.Context())
	require.NoError(t, err)
	assert.Equal(t, 1234.5, info.Bonus)
}

func TestSkyeySnowNegativePeers(t *testing.T) {
	html := strings.NewReplacer(">1</td>", ">-2</td>", ">3</td>", ">-1</td>").Replace(skyeysnowSearch)
	site := skyeysnowFixture(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("mod") == "viewthread" {
			fmt.Fprint(w, skyeysnowDetail)
			return
		}
		fmt.Fprint(w, html)
	})
	items, err := site.Search(t.Context(), v2.SearchQuery{})
	require.NoError(t, err)
	require.Len(t, items, 1)
	require.Zero(t, items[0].Seeders)
	require.Zero(t, items[0].Leechers)
}

func TestSkyeySnowFreeOnly(t *testing.T) {
	end := time.Now().In(v2.CSTLocation).Add(time.Hour).Truncate(time.Second)
	detail := strings.Replace(skyeysnowDetail, "</a></div>", "</a><b>[FREE,直到 "+end.Format("01-02 15:04:05")+"]</b></div>", 1)
	site := skyeysnowFixture(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Query().Get("mod") {
		case "torrents":
			fmt.Fprint(w, skyeysnowSearch)
		case "viewthread":
			assert.Equal(t, "123", r.URL.Query().Get("tid"))
			fmt.Fprint(w, strings.Replace(detail, "<body>", `<body><div id="um"><strong class="vwmy">Demo</strong></div>`, 1))
		default:
			t.Errorf("unexpected path %s", r.URL.Path)
		}
	})
	items, err := site.Search(t.Context(), v2.SearchQuery{FreeOnly: true, PageSize: 1})
	require.NoError(t, err)
	require.Len(t, items, 1)
	require.Equal(t, v2.DiscountFree, items[0].DiscountLevel)
	require.True(t, end.Equal(items[0].DiscountEndTime))
}

func TestSkyeySnowFreeUntil(t *testing.T) {
	now := time.Date(2026, 12, 31, 23, 0, 0, 0, v2.CSTLocation)
	for _, tc := range []struct {
		label string
		valid bool
	}{
		{"[FREE,直到 01-01 01:00:00]", true},
		{"[FREE,直到 12-31 20:00:00]", false},
		{"[FREE,直到 12-32 20:00:00]", false},
		{"[FREE,直到 01-01 01:00:00][FREE,直到 01-02 01:00:00]", false},
		{"2x优惠", false},
		{"[FREE][70%下载]", false},
		{"[FREE,直到 01-01 01:00:00][70%下载]", false},
		{"[FREE][显示做种列表][隐藏做种列表]", false},
		{`[FREE,直到 01-01 01:00:00]<a>[显示做种列表]</a> <a>[隐藏做种列表]</a>`, true},
		{`[FREE]<a>[显示做种列表]</a><a>[隐藏做种列表]</a>[70%下载]`, false},
		{"[70%下载][其他]", false},
		{"[FREE]</b><b>[70%下载]", false},
		{`[70%下载]<a>[显示做种列表]</a><a>[未知]</a>`, false},
		{"[HTTPS]", false},
		{`<a href="#">[未知优惠]</a>`, false},
		{`<a href="#">[搜索字幕]</a>[优惠待确认]`, false},
		{"", false},
	} {
		html := `<div id="um"><strong class="vwmy">Demo</strong></div><div id="postlist"><div class="pct"><div class="pi"><a href="download.php?id=1">link</a><b>` + tc.label + `</b></div><p>[FREE,直到 01-01 01:00:00]</p></div></div>`
		doc, err := goquery.NewDocumentFromReader(strings.NewReader(html))
		require.NoError(t, err)
		_, end, err := skyeysnowPromotion(doc, now)
		if tc.valid || tc.label == "" || tc.label == "[FREE,直到 12-31 20:00:00]" {
			require.NoError(t, err)
		} else {
			require.ErrorIs(t, err, errSkyeySnowPromotion)
		}
		require.Equal(t, tc.valid, !end.IsZero(), tc.label)
		if tc.valid {
			require.Equal(t, 2*time.Hour, end.Sub(now))
		}
	}
}

// Both domains use bold text for these controls next to the promotion.
const skyeysnowToolbar = `<b>[<a href="#">HTTPS</a>]</b>
<b><span>[<a href="#">显示做种列表</a>]</span><span hidden>[<a href="#">隐藏做种列表</a>]</span></b>
<b><a href="#">[搜索萌百]</a><a href="#">[搜索字幕]</a></b>`

func TestSkyeySnowOrdinaryPromotions(t *testing.T) {
	end := time.Now().In(v2.CSTLocation).Add(time.Hour).Truncate(time.Second)
	_, tail, _ := strings.Cut(skyeysnowSearch, "</tr>")
	row, _, _ := strings.Cut(tail, "</tbody></table></body>")
	listing := strings.Replace(skyeysnowSearch, row, row+strings.Replace(row, "tid=123", "tid=124", 1), 1)
	site := skyeysnowFixture(t, func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "/forum.php", r.URL.Path)
		switch r.URL.Query().Get("mod") {
		case "torrents":
			fmt.Fprint(w, listing)
		case "viewthread":
			switch r.URL.Query().Get("tid") {
			case "123":
				fmt.Fprint(w, strings.Replace(skyeysnowDetail, "</a></div>", "</a>"+skyeysnowToolbar+"</div>", 1))
			case "124":
				fmt.Fprint(w, strings.Replace(skyeysnowDetail, "</a></div>", "</a><b>[FREE,直到 "+end.Format("01-02 15:04:05")+"]</b>"+skyeysnowToolbar+"</div>", 1))
			default:
				t.Error("unknown thread")
			}
		default:
			t.Error("unexpected request")
		}
	})
	items, err := site.Search(t.Context(), v2.SearchQuery{Keyword: "sample"})
	require.NoError(t, err)
	require.Len(t, items, 2)
	require.Equal(t, "123", items[0].ID)
	require.Empty(t, items[0].DiscountErr)
	require.Equal(t, v2.DiscountNone, items[0].DiscountLevel)
	require.False(t, items[0].IsFree())
	require.Equal(t, items[0].SizeBytes, v2.CalculateEffectiveDownload(items[0].SizeBytes, items[0].DiscountLevel))
	require.Equal(t, "124", items[1].ID)
	require.Equal(t, v2.DiscountFree, items[1].DiscountLevel)
	require.True(t, end.Equal(items[1].DiscountEndTime))
	require.Zero(t, v2.CalculateEffectiveDownload(items[1].SizeBytes, items[1].DiscountLevel))
	require.Equal(t, items[1].SizeBytes, v2.CalculateEffectiveUpload(items[1].SizeBytes, items[1].DiscountLevel))
	require.Equal(t, "124", v2.NewRanker(v2.RankerConfig{}).Rank(items)[0].ID)
}

func TestSkyeySnowOrdinaryDetailErrors(t *testing.T) {
	for _, tc := range []struct {
		name   string
		status int
		want   error
	}{
		{"missing", 404, nil}, {"malformed", 200, nil}, {"login", 403, v2.ErrInvalidCredentials}, {"throttled", 429, v2.ErrRateLimited},
	} {
		t.Run(tc.name, func(t *testing.T) {
			site := skyeysnowFixture(t, func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Query().Get("mod") == "torrents" {
					fmt.Fprint(w, skyeysnowSearch)
					return
				}
				assert.Equal(t, "/forum.php?mod=viewthread&tid=123", r.URL.RequestURI())
				w.WriteHeader(tc.status)
				fmt.Fprint(w, "<div id='um'><strong class='vwmy'>Demo</strong></div>")
			})
			items, err := site.Search(t.Context(), v2.SearchQuery{})
			if tc.want != nil {
				require.ErrorIs(t, err, tc.want)
				return
			}
			require.NoError(t, err)
			require.Len(t, items, 1)
			checkSkyeySnowUnknown(t, items[0])
			require.False(t, items[0].IsFree())
		})
	}
}

func TestSkyeySnowOrdinaryDetailBudget(t *testing.T) {
	site := skyeysnowFixture(t, func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "torrents", r.URL.Query().Get("mod"))
		fmt.Fprint(w, skyeysnowSearch)
	})
	// Leave a single token for the list. The next reservation is beyond the deadline.
	limiter := site.(*skyeysnowSite).GetRateLimiter()
	limiter.SetLimit(0.001)
	limiter.SetBurst(1)
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	items, err := site.Search(ctx, v2.SearchQuery{})
	require.NoError(t, err)
	require.Len(t, items, 1)
	checkSkyeySnowUnknown(t, items[0])
	require.False(t, items[0].IsFree())
}

func checkSkyeySnowUnknown(t *testing.T, item v2.TorrentItem) {
	t.Helper()
	require.NotEmpty(t, item.DiscountErr)
	require.Equal(t, v2.DiscountUnknown, item.DiscountLevel)
	require.False(t, item.IsDiscountActive())
	require.Equal(t, v2.FreeUnknown, item.Promotion(time.Now()).Validity)
	require.Equal(t, v2.UnknownTrafficBytes, v2.CalculateEffectiveDownload(item.SizeBytes, item.DiscountLevel))
	require.Equal(t, v2.UnknownTrafficBytes, v2.CalculateEffectiveUpload(item.SizeBytes, item.DiscountLevel))
	require.False(t, v2.CanDownloadInTimeSimple(item.SizeBytes, 1024, item.DiscountLevel, time.Time{}))
}

func TestSkyeySnowAmbiguousPromotion(t *testing.T) {
	site := skyeysnowFixture(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("mod") == "torrents" {
			fmt.Fprint(w, skyeysnowSearch)
			return
		}
		fmt.Fprint(w, strings.Replace(skyeysnowDetail, "</a></div>", "</a>"+skyeysnowToolbar+"<b>[FREE,直到 ?]</b></div>", 1))
	})
	items, err := site.Search(t.Context(), v2.SearchQuery{})
	require.NoError(t, err)
	require.Len(t, items, 1)
	checkSkyeySnowUnknown(t, items[0])
	items, err = site.Search(t.Context(), v2.SearchQuery{FreeOnly: true})
	require.NoError(t, err)
	require.Empty(t, items)
}

func TestSkyeySnowDisplayedRatio(t *testing.T) {
	for _, tc := range []struct {
		label string
		want  float64
	}{
		{"<em>分享率</em><span>1.99</span>", 1.99},
		{"<em>分享率：</em>0.00", 0},
		{"积分 123.00 分享率: 1.97 做种 3", 1.97},
		{"<em>分享率</em>1,234.56", 1234.56},
		{"", 2},
	} {
		t.Run(tc.label, func(t *testing.T) {
			site := skyeysnowFixture(t, func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path == "/" {
					fmt.Fprint(w, skyeysnowSearch)
					return
				}
				fmt.Fprint(w, strings.Replace(skyeysnowUser, "<em>分享率</em>2.00", tc.label, 1))
			})
			info, err := site.GetUserInfo(t.Context())
			require.NoError(t, err)
			assert.Equal(t, tc.want, info.Ratio)
		})
	}
}

func TestSkyeySnowOriginIsolation(t *testing.T) {
	for _, def := range []*v2.SiteDefinition{SkyeySnowDefinition, SkyeySnowAltDefinition} {
		for _, target := range []*v2.SiteDefinition{SkyeySnowDefinition, SkyeySnowAltDefinition} {
			site, err := v2.NewSiteRegistry(nil).CreateSite(def.ID, v2.SiteCredentials{Cookie: "fixture=1"}, target.URLs[0])
			if def != target {
				require.Error(t, err)
				continue
			}
			require.NoError(t, err)
			require.NoError(t, site.Close())
		}
	}
}

func TestSkyeySnowInlinePromotions(t *testing.T) {
	_, tail, _ := strings.Cut(skyeysnowSearch, "</tr>")
	row, _, _ := strings.Cut(tail, "</tbody></table></body>")
	listing := strings.Replace(skyeysnowSearch, row, row+strings.Replace(row, "tid=123", "tid=124", 1)+strings.Replace(row, "tid=123", "tid=125", 1), 1)
	for _, def := range []*v2.SiteDefinition{SkyeySnowDefinition, SkyeySnowAltDefinition} {
		t.Run(def.ID, func(t *testing.T) {
			site := skyeysnowFixtureFor(t, def, func(w http.ResponseWriter, r *http.Request) {
				if r.Method != "GET" || r.URL.Path != "/forum.php" {
					t.Error("unexpected route")
					return
				}
				switch r.URL.Query().Get("mod") {
				case "torrents":
					fmt.Fprint(w, listing)
				case "viewthread":
					badge := map[string]string{"123": "", "124": "[70%下载]", "125": "[FREE]"}[r.URL.Query().Get("tid")]
					toolbar := strings.Replace(skyeysnowToolbar, "<b><span>", "<b>"+badge+"<span>", 1)
					fmt.Fprint(w, strings.Replace(skyeysnowDetail, "</a></div>", "</a>"+toolbar+"</div>", 1))
				default:
					t.Error("unexpected request")
				}
			})
			site.(*skyeysnowSite).GetRateLimiter().SetLimit(1000)
			items, err := site.Search(t.Context(), v2.SearchQuery{Keyword: "sample"})
			require.NoError(t, err)
			require.Len(t, items, 3)
			for i, want := range []v2.DiscountLevel{v2.DiscountNone, v2.DiscountPercent70, v2.DiscountFree} {
				it := items[i]
				assert.Equal(t, want, it.DiscountLevel)
				assert.Equal(t, def.ID, it.SourceSite)
				assert.True(t, it.DiscountEndTime.IsZero())
				assert.Empty(t, it.DiscountErr)
				assert.Positive(t, it.SizeBytes)
				assert.Equal(t, it.SizeBytes, v2.CalculateEffectiveUpload(it.SizeBytes, it.DiscountLevel))
				assert.Equal(t, it.SizeBytes*[]int64{100, 70, 0}[i]/100, v2.CalculateEffectiveDownload(it.SizeBytes, it.DiscountLevel))
			}
			assert.True(t, items[2].IsFree())
			assert.Nil(t, items[2].Promotion(time.Now()).EndsAt)
			assert.Equal(t, v2.FreeUnknown, items[2].Promotion(time.Now()).Validity)
			ranked := v2.NewRanker(v2.RankerConfig{}).Rank(items)
			assert.Equal(t, []string{"125", "124", "123"}, []string{ranked[0].ID, ranked[1].ID, ranked[2].ID})
			free, err := site.Search(t.Context(), v2.SearchQuery{FreeOnly: true})
			require.NoError(t, err)
			require.Len(t, free, 1)
			require.Equal(t, "125", free[0].ID)
		})
	}
}
