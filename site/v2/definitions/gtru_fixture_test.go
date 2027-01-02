package definitions

import (
	"context"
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
	RegisterFixtureSuite(FixtureSuite{SiteID: "gtru", Search: testGayTorrentSearch, Detail: testGayTorrentDetail, UserInfo: testGayTorrentUserInfo})
}

// Reduced anonymous structure from #1103. All values are synthetic.
const gtruSearch = `<!doctype html><html><head><meta charset="utf-8"><title>匿名结构样本</title></head><body><nav><a href="userdetails.php?id=12345">SampleUser</a></nav><input name="search"><div class="dc-search-grid"><article class="dc-grid-card tocol1 dc-browse-card"><a class="dc-grid-card-title" title="Sample title" href="details.php?id=SampleID&amp;hit=1">Sample title</a><div class="dc-grid-card-meta"><span class="dc-grid-card-seeders" title="Seeders"><i class="fa fa-arrow-up"></i>3</span><span class="dc-grid-card-leechers" title="Leechers"><i class="fa fa-arrow-down"></i>1</span><span class="dc-grid-card-files dc-grid-meta-hover"><i class="fa fa-file-o"></i>2</span><span class="dc-grid-card-size" title="Size">2.00 GB</span><span class="dc-grid-card-snat" title="Snatched"><i class="fa fa-cloud-download"></i>5</span></div><div class="dc-grid-card-cats"><span class="dc-grid-main-cat" title="Sample category"></span><span class="dc-grid-card-age" title="2026-01-01 12:00:00"><i class="fa fa-clock-o"></i>1 day</span></div></article></div></body></html>`
const gtruDetail = `<!doctype html><html><head><meta charset="utf-8"><title>匿名结构样本</title></head><body><nav><a href="userdetails.php?id=12345">SampleUser</a></nav><div class="dc-details-page"><div class="dc-details-title-row"><a class="dc-details-cat-badge"><span class="dc-details-cat-badge-label">Sample category</span></a><h1 class="dc-details-title"><span class="dc-details-title-display">Sample title</span></h1></div><div class="dc-details-actions"><a class="dc-btn dc-btn-solid-green" href="download.php/SampleID/Sample"><i class="fa fa-cloud-download"></i>Download</a></div><div class="dc-details-grid"><div class="dc-details-left"><table class="dc-details-info-table"><tbody><tr><th>尺寸</th><td><span class="dc-details-info-muted">2.00 GB</span></td></tr><tr><th>文件数量</th><td><a class="dc-details-inline-link">2</a></td></tr><tr><th>已添加</th><td><time>2026-01-01 12:00:00</time></td></tr><tr><th>浏览量</th><td>10</td></tr><tr><th>Snatched</th><td>5</td></tr><tr><th>Peers</th><td><span class="dc-details-peers-seeders"><i class="fa fa-arrow-up"></i>3</span><span class="dc-details-peers-leechers"><i class="fa fa-arrow-down"></i>1</span></td></tr><tr><th>Seedbonus</th><td>100</td></tr></tbody></table></div></div><div class="dc-description dc-details-descr-dis">Sample description</div></div></body></html>`
const gtruUser = `<!doctype html><html><head><meta charset="utf-8"><title>匿名结构样本</title></head><body><nav><a href="userdetails.php?id=12345">SampleUser</a></nav><div class="ud-area"><div class="ud-profile-header"><div class="ud-profile-info"><div class="ud-profile-name">SampleUser</div><div class="ud-profile-meta"><span>Member</span><span><i class="fa fa-calendar-o"></i>2020-01-01 12:00:00</span><span><i class="fa fa-clock-o"></i>2026-01-01 12:00:00</span></div></div></div><div class="ud-stats-grid"><div class="ud-stat-card"><div class="ud-stat-card-header">传输统计数据</div><div class="ud-stat-card-body"><div class="ud-stat-row"><span class="ud-stat-label">已上传</span><span class="ud-stat-value">20.00 GB</span></div><div class="ud-stat-row"><span class="ud-stat-label">已下载</span><span class="ud-stat-value">10.00 GB</span></div><div class="ud-stat-row"><span class="ud-stat-label">份额Ratio</span><span class="ud-stat-value">2.00</span></div><div class="ud-stat-row"><span class="ud-stat-label">当前最低Ratio</span><span class="ud-stat-value">1.00</span></div><div class="ud-stat-row"><span class="ud-stat-label">DownloadBuffer</span><span class="ud-stat-value">10.00 GB</span></div></div></div><div class="ud-stat-card"><div class="ud-stat-card-header">账户与奖金</div><div class="ud-stat-card-body"><div class="ud-stat-row"><span class="ud-stat-label">总种子奖励</span><span class="ud-stat-value">1000</span></div></div></div><div class="ud-stat-card"><div class="ud-stat-card-header">Torrents</div><div class="ud-stat-card-body"><span id="activeseed">3</span><span id="activeleech">1</span></div></div></div></div></body></html>`
const gtruFile = "d8:announce22:https://example.invalid4:infod6:lengthi1e4:name4:fake12:piece lengthi16384e6:pieces20:aaaaaaaaaaaaaaaaaaaaee"

func gtruFixture(t *testing.T, handler http.HandlerFunc) v2.Site {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "fixture=1", r.Header.Get("Cookie"))
		handler(w, r)
	}))
	t.Cleanup(server.Close)
	site, err := v2.NewSiteRegistry(nil).CreateSite("gtru", v2.SiteCredentials{Cookie: "fixture=1"}, server.URL)
	require.NoError(t, err)
	t.Cleanup(func() { _ = site.Close() })
	return site
}

func testGayTorrentSearch(t *testing.T) {
	site := gtruFixture(t, func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "/search.php", r.URL.Path)
		assert.Equal(t, "1", r.URL.Query().Get("incldead"))
		assert.Equal(t, "A & B", r.URL.Query().Get("search"))
		assert.Equal(t, "2", r.URL.Query().Get("page"))
		fmt.Fprint(w, gtruSearch)
	})
	items, e := site.Search(t.Context(), v2.SearchQuery{Keyword: "A & B", Page: 2})
	require.NoError(t, e)
	require.Len(t, items, 1)
	item := items[0]
	assert.Equal(t, "SampleID", item.ID)
	assert.Equal(t, "Sample title", item.Title)
	assert.EqualValues(t, 2<<30, item.SizeBytes)
	assert.Equal(t, 3, item.Seeders)
	assert.Equal(t, 1, item.Leechers)
	assert.Positive(t, item.UploadedAt)
	assert.Equal(t, "/api/site/gtru/torrent/SampleID/download", item.DownloadURL)
	assert.True(t, strings.HasSuffix(item.URL, "/details.php?id=SampleID"))
}

func testGayTorrentDetail(t *testing.T) {
	site := gtruFixture(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.RequestURI() {
		case "/details.php?id=SampleID":
			fmt.Fprint(w, gtruDetail)
		case "/download.php/SampleID/Sample":
			fmt.Fprint(w, gtruFile)
		default:
			t.Errorf("unexpected request path %s", r.URL.Path)
			w.WriteHeader(404)
		}
	})
	b, e := site.Download(t.Context(), "SampleID")
	require.NoError(t, e)
	assert.Equal(t, gtruFile, string(b))
	_, e = site.Download(t.Context(), "../bad")
	require.Error(t, e)
}

func testGayTorrentUserInfo(t *testing.T) {
	site := gtruFixture(t, func(w http.ResponseWriter, r *http.Request) {

		assert.Equal(t, "/userdetails.php", r.URL.RequestURI())
		fmt.Fprint(w, gtruUser)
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
	assert.Positive(t, info.LastAccess)
	assert.Positive(t, info.JoinDate)
	result, err := sitelogin.Probe(t.Context(), GayTorrentDefinition, site, sitelogin.NewFakeClock(time.Now()))
	require.NoError(t, err)
	require.Equal(t, sitelogin.OK, result.Status)
	require.NotNil(t, result.LastAccessAt)
	require.Equal(t, info.LastAccess, result.LastAccessAt.Unix())
}

func TestGayTorrentGuards(t *testing.T) {
	ok, reason := v2.AttendanceSupport(GayTorrentDefinition)
	require.False(t, ok)
	require.Contains(t, reason, "无需签到")
	for _, base := range GayTorrentDefinition.URLs {
		link, ok := v2.TorrentPageURL(GayTorrentDefinition, base, "SampleID")
		require.True(t, ok)
		id, ok := v2.ParseTorrentPageURL(GayTorrentDefinition, link)
		require.True(t, ok)
		require.Equal(t, "SampleID", id)
		require.True(t, v2.IsTorrentPageLink(GayTorrentDefinition, link))
		require.False(t, v2.IsTorrentPageLink(GayTorrentDefinition, link+"&token=example"))
	}
	site := gtruFixture(t, func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `<form><input type=password></form>`)
	})
	_, e := site.GetUserInfo(t.Context())
	require.ErrorIs(t, e, v2.ErrSessionExpired)
	_, e = v2.NewSiteRegistry(nil).CreateSite("gtru", v2.SiteCredentials{}, "")
	require.Error(t, e)
	free, e := site.Search(t.Context(), v2.SearchQuery{FreeOnly: true})
	require.ErrorIs(t, e, v2.ErrSessionExpired)
	require.Empty(t, free)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	_, e = site.Search(ctx, v2.SearchQuery{})
	require.ErrorIs(t, e, context.Canceled)
	for _, target := range []string{"https://example.invalid/download.php/SampleID/Sample", "/wrong"} {
		bad := gtruFixture(t, func(w http.ResponseWriter, r *http.Request) {
			assert.Equal(t, "/details.php?id=SampleID", r.URL.RequestURI())
			fmt.Fprint(w, strings.ReplaceAll(gtruDetail, "download.php/SampleID/Sample", target))
		})
		_, e = bad.Download(t.Context(), "SampleID")
		require.Error(t, e)
	}
}

func TestGayTorrentEnglishStats(t *testing.T) {
	html := strings.NewReplacer("已上传", "Uploaded", "已下载", "Downloaded", "总种子奖励", "Total Seed Bonus", "份额Ratio", "Share ratio").Replace(gtruUser)
	site := gtruFixture(t, func(w http.ResponseWriter, r *http.Request) { fmt.Fprint(w, html) })
	info, err := site.GetUserInfo(t.Context())
	require.NoError(t, err)
	assert.EqualValues(t, 20<<30, info.Uploaded)
	assert.EqualValues(t, 10<<30, info.Downloaded)
	assert.Equal(t, 1000.0, info.Bonus)
	for _, path := range []string{"/download.php/Sample_ID-1/test.torrent", "/download.php?id=Sample_ID-1"} {
		id, ok := v2.ParseDownloadURL(GayTorrentDefinition, "https://www.gaytor.rent"+path)
		require.True(t, ok)
		assert.Equal(t, "Sample_ID-1", id)
	}
}

func TestGayTorrentProfileNavigation(t *testing.T) {
	html := `<nav><a href="userdetails.php?id=11">Other</a></nav><div class="dc-profile-nav"><a class="dc-btn-active" href="userdetails.php?id=12345">Profile</a></div>` + strings.ReplaceAll(gtruUser, ">SampleUser</a>", ">Account</a>")
	site := gtruFixture(t, func(w http.ResponseWriter, r *http.Request) { fmt.Fprint(w, html) })
	info, err := site.GetUserInfo(t.Context())
	require.NoError(t, err)
	assert.Equal(t, "12345", info.UserID)
}

func TestGtruSearchWithoutGrid(t *testing.T) {
	const page = `<nav><a href="userdetails.php?id=Sample">User</a></nav>
 <main id="main_search_container"><input name="search"><h2>Search results</h2>
 <div id="search-pager-top"></div><div id="search-results-pane"> </div>
 <div id="search-pager-bottom"></div></main>`
	for _, tc := range []struct {
		name, html string
		err        error
	}{
		{"empty", page, nil},
		{"login", `<form><input type="password"></form>`, v2.ErrSessionExpired},
		{"no account", strings.Replace(page, "userdetails.php", "other.php", 1), v2.ErrParseError},
		{"no search", strings.Replace(page, "name=\"search\"", "", 1), v2.ErrParseError},
		{"no pane", strings.Replace(page, "search-results-pane", "missing", 1), v2.ErrParseError},
		{"missing pager", strings.Replace(page, "search-pager-bottom", "missing", 1), v2.ErrParseError},
		{"has pages", strings.Replace(page, "top\"></div>", "top\">2</div>", 1), v2.ErrParseError},
		{"unknown layout", strings.Replace(page, "> </div>", "><article></article></div>", 1), v2.ErrParseError},
		{"error", strings.Replace(page, "> </div>", ">Error</div>", 1), v2.ErrParseError},
	} {
		t.Run(tc.name, func(t *testing.T) {
			site := gtruFixture(t, func(w http.ResponseWriter, r *http.Request) { fmt.Fprint(w, tc.html) })
			items, err := site.Search(t.Context(), v2.SearchQuery{Keyword: "sample"})
			require.ErrorIs(t, err, tc.err)
			require.Empty(t, items)
		})
	}
}

func TestGtruProfileRank(t *testing.T) {
	for _, tc := range []struct{ name, tag, want string }{
		{"title", `<span><gt-rank title=" Example Rank "></gt-rank></span>`, "Example Rank"},
		{"missing", "", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			html := `<gt-rank title="Other"></gt-rank>` + strings.Replace(gtruUser, `<div class="ud-profile-meta">`, `<div class="ud-profile-meta">`+tc.tag, 1)
			site := gtruFixture(t, func(w http.ResponseWriter, r *http.Request) { fmt.Fprint(w, html) })
			info, err := site.GetUserInfo(t.Context())
			require.NoError(t, err)
			assert.Equal(t, tc.want, info.Rank)
		})
	}
}

func TestGtruFreeleech(t *testing.T) {
	for _, only := range []bool{false, true} {
		site := gtruFixture(t, func(w http.ResponseWriter, r *http.Request) {
			assert.Equal(t, only, r.URL.Query().Has("infl"))
			if only {
				assert.Equal(t, "1", r.URL.Query().Get("infl"))
			}
			assert.Equal(t, "demo", r.URL.Query().Get("search"))
			fmt.Fprint(w, `<div class="dc-search-grid">`)
			for n, badge := range []string{
				`<span class="dc-grid-ribbon dc-grid-ribbon-fl" title="Freeleech">Freeleech</span><span class="dc-grid-card-fl" title="Freeleech - 2h:03m left">2h:03m left</span>`,
				`<span title="Freeleech">2h:03m left</span>`,
				`<span class="dc-grid-card-fl" title="Freeleech - expired">expired</span>`,
				`<span class="dc-grid-card-fl" title="Freeleech - 0h:00m left">0h:00m left</span>`,
				`<span class="dc-grid-card-fl" title="Freeleech - unknown">2h:90m left</span>`,
				`<span class="dc-grid-ribbon-fl">Freeleech</span>`,
			} {
				fmt.Fprintf(w, `<article class="dc-grid-card"><a class="dc-grid-card-title" href="/details.php?id=%d">Freeleech demo</a>%s</article>`, n+1, badge)
			}
			fmt.Fprint(w, "</div>")
		})
		start := time.Now()
		items, err := site.Search(t.Context(), v2.SearchQuery{Keyword: "demo", FreeOnly: only})
		require.NoError(t, err)
		if only {
			require.Len(t, items, 1)
		} else {
			require.Len(t, items, 6)
		}
		require.Equal(t, "1", items[0].ID)
		require.Equal(t, v2.DiscountFree, items[0].DiscountLevel)
		require.Equal(t, v2.FreeUntil, items[0].Promotion(start).Validity)
		end := items[0].DiscountEndTime
		require.False(t, end.Before(start.Add(123*time.Minute)))
		require.False(t, end.After(time.Now().Add(123*time.Minute)))
		for _, item := range items[1:] {
			if item.ID == "5" || item.ID == "6" {
				require.Equal(t, v2.DiscountUnknown, item.DiscountLevel)
				require.NotEmpty(t, item.DiscountErr)
				require.False(t, item.IsFree())
				continue
			}
			require.Equal(t, v2.DiscountNone, item.DiscountLevel)
		}
	}
}
