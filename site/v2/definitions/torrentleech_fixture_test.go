package definitions

import (
	"context"
	"encoding/json"
	"math"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/PuerkitoBio/goquery"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"

	v2 "github.com/sunerpy/pt-tools/site/v2"
)

func init() {
	RegisterFixtureSuite(FixtureSuite{
		SiteID:   "torrentleech",
		Search:   testTorrentLeechSearch,
		Detail:   testTorrentLeechDetail,
		UserInfo: testTorrentLeechUserInfo,
	})
}

// --- Fixtures ---
//
// 结构按 2026-12-26 用户登录后保存的 TorrentLeech 页面整理（站点时间 UTC，首页与关键词搜索每页 35 条）：
//   - 搜索是 /torrents/browse/list 的 JSON，没有磁力链或 info hash；download_multiplier 为 0 时免费。
//   - 详情页的标题、下载按钮、免费徽章、分类链接与 td.description 行照真实结构；
//   - 个人页顶部栏的用户链接、上传/下载/做种数、H&R 数、TL Points，以及资料表里的 Class/Registration date/Last visit。
//
// 用户名、用户 ID、统计数字、种子编号、标题、域名与 RSS key 全都换成了虚构值；Cookie、2FA、邮箱、IP、
// passkey 与邀请链接没有放进来。用户页已在 2026-12-26 的采集里核对：做种页是 table#profile-seedingTable
// （第 2 列是每个种子的体积，11 行），下载页是空的 table#snatchListTable，H&R 页 table#harsTable 有 1 行；
// 顶部栏的做种数、下载数与 H&R 数分别与这三页一致。用户信息只请求个人页和做种页；H&R/下载数取顶部栏。

const tlFixtureCookie = "PHPSESSID=FAKE_TEST_SESSION"

var tlFixtureNow = time.Date(2026, 12, 26, 13, 30, 0, 0, time.UTC)

const tlSearchFixture = `{
  "numFound": 4,
  "torrentList": [
    {
      "fid": "9900001",
      "filename": "Fixture.Movie.2026.2160p.WEB-DL.torrent",
      "name": "Fixture Movie 2026 2160p WEB-DL",
      "addedTimestamp": "2026-12-26 13:16:25",
      "categoryID": 47,
      "size": 12036376425,
      "completed": 12,
      "seeders": 34,
      "leechers": 5,
      "numComments": 3,
      "tags": ["Drama", "comedy"],
      "new": false,
      "imdbID": "tt0091790",
      "rating": 6.7,
      "genres": "Comedy, Drama",
      "tvmazeID": "",
      "igdbID": 0,
      "animeID": 0,
      "download_multiplier": 1,
      "commentsDisabled": 0
    },
    {
      "fid": "9900002",
      "filename": "Fixture.Show.S01.1080p.WEB-DL.torrent",
      "name": "Fixture Show S01 1080p WEB-DL",
      "addedTimestamp": "2026-12-26 12:42:34",
      "categoryID": 27,
      "size": 33576378221,
      "completed": 126,
      "seeders": 108,
      "leechers": 40,
      "tags": ["Action", "Drama", "FREELEECH"],
      "download_multiplier": 0,
      "imdbID": ""
    },
    {
      "fid": "9900003",
      "filename": "Fixture.Movie.2026.1080p.BluRay.torrent",
      "name": "Fixture Movie 2026 1080p BluRay",
      "addedTimestamp": "2026-12-26 12:40:14",
      "categoryID": 13,
      "size": 5000000000,
      "completed": 7,
      "seeders": 8,
      "leechers": 1,
      "tags": "",
      "download_multiplier": 0.5,
      "imdbID": ""
    },
    {
      "fid": 9900004,
      "filename": "Fallback.Title.2026.torrent",
      "name": null,
      "addedTimestamp": "2026-12-26 12:28:37",
      "categoryID": 31,
      "size": 500000000,
      "completed": 1,
      "seeders": 2,
      "leechers": 0,
      "tags": null,
      "download_multiplier": null,
      "imdbID": ""
    }
  ],
  "userTimeZone": "UTC",
  "page": 1,
  "perPage": 35
}`

// tlTopBarFixture 是每页顶部的用户栏。统计值、H&R 数与 TL Points 都是示例值。
const tlTopBarFixture = `<div class="col-md-9 col-sm-8 centerTopBar">
  <span class="centerTopBar">
    <span class="link" onclick="window.location.href='/profile/fixture_user/view'">fixture_user</span>
    <span class="div-menu-item" onclick="window.location.href='/profile/fixture_user/notifications'"><i class="fa fa-bell"></i> 1</span>
  </span>
  <span class="centerTopBar">
    <div title="Uploaded (Seeding)" class="div-menu-item"><i class="fa fa-arrow-circle-o-up"></i> <span class="link" onclick="window.location.href='/profile/fixture_user/seeding'">10.50 GB</span> (3)</div>
    <div title="Downloaded (Leeching)" class="div-menu-item"><i class="fa fa-arrow-circle-o-down"></i> <span class="link" onclick="window.location.href='/profile/fixture_user/leeching'">5.25 GB</span> (3)</div>
    <div title="Ratio" class="div-menu-item"><i class="fa fa-percent"></i> 2.000</div>
    <div title="Hit and Run" class="div-menu-item"><span class="link" onclick="window.location.href='/profile/fixture_user/hnr'"><i class="fa fa-ban"></i> 2</span></div>
    <div class="div-menu-item"><span class="link">TL Points: <span class="total-TL-points">2,750.50</span></span></div>
  </span>
</div>`

const tlHomeFixture = `<!DOCTYPE html><html><head><title>TorrentLeech</title></head><body>` + tlTopBarFixture + `</body></html>`

// tlProfileFixture 是个人页。资料表里的上传、下载与分享率故意和顶部栏取不一样的值（真实页面上两处相同），
// 这样个人页的选择器写坏了、退回顶部栏的值时测试能发现。
const tlProfileFixture = `<!DOCTYPE html><html><head><title>fixture_user :: TorrentLeech</title></head><body>` + tlTopBarFixture + `
<table class="table table-bordered profileViewTable"><tbody>
  <tr><td>
    <div class="profile-details text-left">
      <div class="profile-username profile-details-item">fixture_user</div>
      <div class="label label-success label-user-class profile-details-item">Registered</div>
    </div>
  </td><td>
    <div class="profile-info">
      <div class="profile-uploaded">uploaded:<span class="profile-info-details profile-uploaded-details">10.75 GB</span></div>
      <div class="profile-downloaded">downloaded: <span class="profile-info-details">5.50 GB</span></div>
      <div class="profile-ratio">ratio:<span class="profile-info-details profile-ratio-details">1.955</span></div>
    </div>
  </td></tr>
  <tr><td>Class</td><td>Registered</td></tr>
  <tr><td>Registration date</td><td>Thursday 8th June 2023</td></tr>
  <tr><td>Last visit</td><td>Saturday 26th December 2026 01:04:21 PM <strong>(18 minutes ago)</strong></td></tr>
</tbody></table>
<script type="text/javascript">var userLogUserID = '1234567';</script>
</body></html>`

const tlSeedingFixture = `<!DOCTYPE html><html><head><title>TorrentLeech.org</title></head><body>
<table id="profile-seedingTable" class="table table-striped table-hover data-table dataTable no-footer">
  <thead><tr><th class="sorting_asc">Name</th><th class="sorting">Size</th><th class="sorting">Sna</th><th class="sorting">Dld</th><th class="sorting">Uld</th><th class="sorting">Rto</th><th class="sorting">Ann</th><th class="sorting">Co</th><th class="sorting">Act.</th><th class="sorting">S.T.</th><th class="sorting">HnR</th><th class="sorting">Cl.</th></tr></thead>
  <tbody>
    <tr class="odd" role="row">
      <td class="sorting_1" data-sort="Fixture Show S01"><a class="torrent_name" href="/torrent/9900002" id="9900002" target="_blank">Fixture Show S01<span class="new label labelfreeleech">FL</span></a></td>
      <td data-sort="1342177280">1.25 GB</td><td title="Snatches">12</td><td data-sort="1342177280" title="Downloaded">1.25 GB</td><td data-sort="0" title="Uploaded">0 B</td><td title="Ratio">0.00</td><td title="Announcements">3</td><td title="Completed">0</td><td title="Active">Yes</td><td data-sort="9000" title="Seeding Time">2 hrs, 30 mins, 0 secs</td><td title="Contained in HitnRUn list">No</td><td><span class="peerId">N/A</span></td>
    </tr>
    <tr class="even" role="row">
      <td class="sorting_1" data-sort="Fixture Movie 2026"><a class="torrent_name" href="/torrent/9900001" id="9900001" target="_blank">Fixture Movie 2026</a></td>
      <td data-sort="2684354560">2.50 GB</td><td title="Snatches">34</td><td data-sort="2684354560" title="Downloaded">2.50 GB</td><td data-sort="0" title="Uploaded">0 B</td><td title="Ratio">0.00</td><td title="Announcements">7</td><td title="Completed">0</td><td title="Active">Yes</td><td data-sort="18000" title="Seeding Time">5 hrs, 0 mins, 0 secs</td><td title="Contained in HitnRUn list">No</td><td><span class="peerId">N/A</span></td>
    </tr>
    <tr class="odd" role="row">
      <td class="sorting_1" data-sort="Fixture Collection"><a class="torrent_name" href="/torrent/9900003" id="9900003" target="_blank">Fixture Collection</a></td>
      <td data-sort="536870912">0.50 GB</td><td title="Snatches">5</td><td data-sort="536870912" title="Downloaded">0.50 GB</td><td data-sort="0" title="Uploaded">0 B</td><td title="Ratio">0.00</td><td title="Announcements">1</td><td title="Completed">0</td><td title="Active">Yes</td><td data-sort="3600" title="Seeding Time">1 hr, 0 mins, 0 secs</td><td title="Contained in HitnRUn list">No</td><td><span class="peerId">N/A</span></td>
    </tr>
  </tbody>
</table>
<div class="dataTables_info">Showing 1 to 3 of 3 entries</div>
</body></html>`

const tlDetailFixture = `<!DOCTYPE html><html><head><title>Torrent Details for Fixture Movie 2026 :: TorrentLeech</title></head><body>
<h2 id="torrentnameid" class="mb-20 text-center page-heading">Fixture Movie 2026 2160p WEB-DL </h2>
<table><tbody>
  <tr><td class="description">Category</td><td><a href="/torrents/browse/index/categories/47">4K</a></td></tr>
  <tr><td class="description">Added</td><td>Saturday 26th December 2026 01:16:25 PM <strong>(3 minutes ago)</strong></td></tr>
  <tr><td class="description">Size</td><td>11.21 GB</td></tr>
  <tr><td class="description">Peers</td><td>39 Peers (34 Seeders and 5 leechers)</td></tr>
  <tr><td class="description">Downloaded</td><td>12 times</td></tr>
  <tr><td class="description">Tags</td><td><span class="tag label label-info">Drama</span> <span class="tag label label-info">comedy</span></td></tr>
  <tr><td class="description">Seeders</td><td><span class="seeders-text">34 </span></td></tr>
  <tr><td class="description">Leechers</td><td><span class="leechers-text">5</span></td></tr>
</tbody></table>
<input type="hidden" name="imdbID" value="tt0091790">
<input type="hidden" name="torrentID" value="9900001">
<a id="detailsDownloadButton" class="btn tl-btn btn-success" title="Download Torrent" href="/download/9900001/Fixture.Movie.2026.2160p.WEB-DL.torrent">Download Torrent</a>
<a id="detailsDownloadButton" class="btn btn-primary tl-btn" title="Download NFO" href="/nfo/download/9900001">Download NFO</a>
</body></html>`

const tlDetailFreeFixture = `<!DOCTYPE html><html><head><title>Torrent Details for Fixture Show :: TorrentLeech</title></head><body>
<h2 id="torrentnameid" class="mb-20 text-center page-heading">Fixture Show S01 1080p WEB-DL <span class="new label labelfreeleech">FREELEECH</span></h2>
<table><tbody>
  <tr><td class="description">Category</td><td><a href="/torrents/browse/index/categories/27">BoxSets</a></td></tr>
  <tr><td class="description">Added</td><td>Saturday 26th December 2026 12:42:34 PM <strong>(38 minutes ago)</strong></td></tr>
  <tr><td class="description">Size</td><td>31.27 GB</td></tr>
  <tr><td class="description">Peers</td><td>149 Peers (116 Seeders and 33 leechers)</td></tr>
  <tr><td class="description">Downloaded</td><td>132 times</td></tr>
  <tr><td class="description">Tags</td><td><span class="tag label label-info">Action</span> <span class="tag label label-info">Drama</span> <span class="tag label label-info">FREELEECH</span></td></tr>
  <tr><td class="description">Seeders</td><td><span class="seeders-text">116 </span></td></tr>
  <tr><td class="description">Leechers</td><td><span class="leechers-text">33</span></td></tr>
</tbody></table>
<input type="hidden" name="imdbID" value="">
<input type="hidden" name="torrentID" value="9900002">
<a id="detailsDownloadButton" class="btn tl-btn btn-success" title="Download Torrent" href="/download/9900002/Fixture.Show.S01.1080p.WEB-DL.torrent">Download Torrent</a>
<a id="detailsDownloadButton" class="btn btn-primary tl-btn" title="Download NFO" href="/nfo/download/9900002">Download NFO</a>
</body></html>`

const tlExternalLinkDetailFixture = `<!DOCTYPE html><html><body>
<h2 id="torrentnameid">Fixture External Link</h2>
<a id="detailsDownloadButton" title="Download Torrent" href="https://elsewhere.invalid/download/9900001/file.torrent">Download Torrent</a>
</body></html>`

const tlLoginFixture = `<!DOCTYPE html><html><head><title>Login :: TorrentLeech</title></head><body>
<div class="login-container"><form name="login-form" action="/user/account/login/" method="post">
<input type="text" name="username"><input type="password" name="password"><button type="submit">Login</button>
</form></div></body></html>`

const tlMissingDetailFixture = `<html><body><h2>Torrent does not exist</h2></body></html>`

// tlFakeTorrent 是一份最小的种子文件（合法的 bencode 字典，带 info；TestTorrentLeechFakeTorrentIsValid 解析它）。
const tlFakeTorrent = "d8:announce23:https://example.invalid4:infod6:lengthi1e4:name4:fake12:piece lengthi16384e6:pieces20:aaaaaaaaaaaaaaaaaaaaee"

// --- Helpers ---

type tlRecorded struct {
	path, query, cookie, xrw, accept string
}

func tlServer(t *testing.T, pages map[string]func(http.ResponseWriter, *http.Request)) (*httptest.Server, func() []tlRecorded) {
	t.Helper()
	var mu sync.Mutex
	var got []tlRecorded
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		got = append(got, tlRecorded{
			path: r.URL.Path, query: r.URL.RawQuery, cookie: r.Header.Get("Cookie"),
			xrw: r.Header.Get("X-Requested-With"), accept: r.Header.Get("Accept"),
		})
		mu.Unlock()
		if h, ok := pages[r.URL.Path]; ok {
			h(w, r)
			return
		}
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(`<html><body>Not Found</body></html>`))
	}))
	t.Cleanup(srv.Close)
	return srv, func() []tlRecorded {
		mu.Lock()
		defer mu.Unlock()
		return append([]tlRecorded(nil), got...)
	}
}

func tlFixtureResponse(t *testing.T, name, contentType, body string) func(http.ResponseWriter, *http.Request) {
	t.Helper()
	RequireNoSecrets(t, name, body)
	return func(w http.ResponseWriter, _ *http.Request) {
		if contentType != "" {
			w.Header().Set("Content-Type", contentType)
		}
		_, _ = w.Write([]byte(body))
	}
}

func tlHTMLPage(t *testing.T, name, body string) func(http.ResponseWriter, *http.Request) {
	return tlFixtureResponse(t, name, "text/html; charset=utf-8", body)
}

func tlJSONPage(t *testing.T, name, body string) func(http.ResponseWriter, *http.Request) {
	return tlFixtureResponse(t, name, "application/json; charset=utf-8", body)
}

func tlStatusPage(code int, contentType, body string) func(http.ResponseWriter, *http.Request) {
	return func(w http.ResponseWriter, _ *http.Request) {
		if contentType != "" {
			w.Header().Set("Content-Type", contentType)
		}
		w.WriteHeader(code)
		_, _ = w.Write([]byte(body))
	}
}

func tlNoPageDelay(t *testing.T) {
	t.Helper()
	old := tlPageDelay
	tlPageDelay = 0
	t.Cleanup(func() { tlPageDelay = old })
}

func newTLTestDriver(baseURL string) (*tlDriver, v2.Site) {
	d := newTLDriver(tlDriverConfig{
		BaseURL: baseURL, Cookie: tlFixtureCookie, SiteID: "torrentleech",
		Now: func() time.Time { return tlFixtureNow },
	})
	site := v2.NewBaseSite(d, v2.BaseSiteConfig{
		ID: "torrentleech", Name: "TorrentLeech", Kind: v2.SiteTorrentLeech, RateLimit: 100, RateBurst: 100,
	})
	return d, site
}

func tlGib(n float64) int64 { return int64(n * float64(1<<30)) }

// --- Suite: Search ---

func testTorrentLeechSearch(t *testing.T) {
	const (
		keywordPath = "/torrents/browse/list/categories/47,27/exact/1/query/Fixture/page/2"
		freePath    = "/torrents/browse/list/facets/tags:FREELEECH/newfilter/2"
	)
	srv, requests := tlServer(t, map[string]func(http.ResponseWriter, *http.Request){
		keywordPath: tlJSONPage(t, "torrentleech_search", tlSearchFixture),
		freePath:    tlJSONPage(t, "torrentleech_search_free", tlSearchFixture),
	})
	d, site := newTLTestDriver(srv.URL)

	items, err := site.Search(context.Background(), v2.SearchQuery{
		Keyword: " Fixture ", Category: "47, 27, bogus", Page: 2,
	})
	require.NoError(t, err)
	require.Len(t, items, 4)
	reqs := requests()
	require.Len(t, reqs, 1)
	assert.Equal(t, keywordPath, reqs[0].path)
	assert.Equal(t, tlFixtureCookie, reqs[0].cookie)
	assert.Equal(t, "XMLHttpRequest", reqs[0].xrw)
	assert.Contains(t, reqs[0].accept, "application/json")

	first := items[0]
	assert.Equal(t, "9900001", first.ID)
	assert.Equal(t, "Fixture Movie 2026 2160p WEB-DL", first.Title)
	assert.Equal(t, srv.URL+"/torrent/9900001", first.URL)
	assert.Equal(t, int64(12036376425), first.SizeBytes)
	assert.Equal(t, 34, first.Seeders)
	assert.Equal(t, 5, first.Leechers)
	assert.Equal(t, 12, first.Snatched)
	assert.Equal(t, int64(1798290985), first.UploadedAt)
	assert.Equal(t, "Movies/4K", first.Category)
	assert.Equal(t, []string{"Drama", "comedy"}, first.Tags)
	assert.Equal(t, v2.DiscountNone, first.DiscountLevel)
	assert.True(t, first.HasHR)
	assert.Equal(t, "tt0091790", first.IMDbID)
	assert.Equal(t, "/api/site/torrentleech/torrent/9900001/download", first.DownloadURL)
	assert.Equal(t, "torrentleech", first.SourceSite)

	free := items[1]
	assert.Equal(t, "9900002", free.ID)
	assert.Equal(t, v2.DiscountFree, free.DiscountLevel)
	assert.Equal(t, v2.FreeUnknown, free.DiscountValidity, "免费没有结束时间，不能当作长期免费")
	assert.Equal(t, "TV/BoxSets", free.Category)
	assert.Equal(t, int64(1798288954), free.UploadedAt)
	assert.True(t, free.HasHR, "免费种也有 H&R")

	assert.Equal(t, v2.DiscountPercent50, items[2].DiscountLevel)
	assert.Equal(t, "Movies/Bluray", items[2].Category)
	// name 为 null 时回退到文件名去掉 .torrent；multiplier 为 null 按非免费保守处理
	assert.Equal(t, "Fallback.Title.2026", items[3].Title)
	assert.Equal(t, "Music/Audio", items[3].Category)
	assert.Equal(t, v2.DiscountNone, items[3].DiscountLevel)

	t.Run("FreeOnlyFiltersLocally", func(t *testing.T) {
		items, err := site.Search(context.Background(), v2.SearchQuery{FreeOnly: true})
		require.NoError(t, err)
		require.Len(t, items, 1)
		assert.Equal(t, "9900002", items[0].ID)
		reqs := requests()
		require.Len(t, reqs, 2)
		assert.Equal(t, freePath, reqs[1].path)
	})

	t.Run("PrepareSearchStripsLeadingDashes", func(t *testing.T) {
		req, err := d.PrepareSearch(v2.SearchQuery{Keyword: " -Fixture "})
		require.NoError(t, err)
		assert.Equal(t, "/torrents/browse/list/exact/1/query/Fixture", req.Path)
	})

	t.Run("ParseSearchErrorsOnUnrecognizedRows", func(t *testing.T) {
		_, err := d.ParseSearch(tlResponse{Search: &tlSearchResponse{TorrentList: []tlTorrent{{FID: "not-a-number"}}}})
		assert.ErrorIs(t, err, v2.ErrParseError)
	})
}

func TestTorrentLeech_TimeZone(t *testing.T) {
	// 站点默认 UTC；采集里 userTimeZone 是 UTC，响应里的 addedTimestamp 与北京时间差 8 小时。
	assert.Equal(t, int64(1798290985), tlParseTimestamp("2026-12-26 13:16:25", tlLocation("UTC")))
	// 账号把 site timezone 改成东八区时，响应会带时区名；同一时刻的本地时间写 21:16:25。
	assert.Equal(t, int64(1798290985), tlParseTimestamp("2026-12-26 21:16:25", tlLocation("Asia/Shanghai")))
	assert.Equal(t, int64(1798290985), tlParseTimestamp("2026-12-26 21:16:25", tlLocation("UTC+8")))
	assert.Equal(t, time.UTC, tlLocation("认不出的时区"))

	// ParseSearch 按响应里的 userTimeZone 换算列表时间。
	var parsed tlSearchResponse
	require.NoError(t, json.Unmarshal([]byte(tlSearchFixture), &parsed))
	parsed.UserTimeZone = "Asia/Shanghai"
	for i := range parsed.TorrentList {
		parsed.TorrentList[i].AddedTimestamp = "2026-12-26 21:16:25"
	}
	d := newTLDriver(tlDriverConfig{BaseURL: "https://torrentleech.me", Cookie: tlFixtureCookie, SiteID: "torrentleech"})
	items, err := d.ParseSearch(tlResponse{Search: &parsed})
	require.NoError(t, err)
	assert.Equal(t, int64(1798290985), items[0].UploadedAt)
}

func TestTorrentLeech_SearchErrorPages(t *testing.T) {
	cases := []struct {
		name    string
		handler func(http.ResponseWriter, *http.Request)
		want    error
	}{
		{"login", tlHTMLPage(t, "torrentleech_login_search", tlLoginFixture), v2.ErrSessionExpired},
		{"rate limited", tlStatusPage(http.StatusTooManyRequests, "text/html", "Too Many Requests"), v2.ErrRateLimited},
		{"cloudflare", tlStatusPage(http.StatusForbidden, "text/html", `<html><body><script>window.cf_chl_opt={}</script></body></html>`), v2.ErrCloudflareChallenge},
		{"not json", tlHTMLPage(t, "torrentleech_unexpected", `<html><head><title>Maintenance</title></head><body>maintenance</body></html>`), v2.ErrParseError},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			srv, _ := tlServer(t, map[string]func(http.ResponseWriter, *http.Request){
				"/torrents/browse/list/newfilter/2": tc.handler,
			})
			_, site := newTLTestDriver(srv.URL)
			_, err := site.Search(context.Background(), v2.SearchQuery{})
			require.Error(t, err)
			assert.ErrorIs(t, err, tc.want)
		})
	}
}

func TestTorrentLeech_SearchEmptyAndMissingList(t *testing.T) {
	cases := []struct {
		name string
		body string
		want int
	}{
		{"empty", `{"numFound":0,"torrentList":[],"userTimeZone":"UTC"}`, 0},
		{"empty string", `{"numFound":0,"torrentList":[],"userTimeZone":""}`, 0},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			srv, _ := tlServer(t, map[string]func(http.ResponseWriter, *http.Request){
				"/torrents/browse/list/newfilter/2": tlJSONPage(t, "torrentleech_empty_"+tc.name, tc.body),
			})
			_, site := newTLTestDriver(srv.URL)
			items, err := site.Search(context.Background(), v2.SearchQuery{})
			require.NoError(t, err)
			assert.Len(t, items, tc.want)
		})
	}

	srv, _ := tlServer(t, map[string]func(http.ResponseWriter, *http.Request){
		"/torrents/browse/list/newfilter/2": tlJSONPage(t, "torrentleech_no_list", `{"numFound":3}`),
	})
	_, site := newTLTestDriver(srv.URL)
	_, err := site.Search(context.Background(), v2.SearchQuery{})
	assert.ErrorIs(t, err, v2.ErrParseError)
}

// --- Suite: Detail ---

func testTorrentLeechDetail(t *testing.T) {
	srv, requests := tlServer(t, map[string]func(http.ResponseWriter, *http.Request){
		"/torrent/9900001": tlHTMLPage(t, "torrentleech_detail", tlDetailFixture),
		"/torrent/9900002": tlHTMLPage(t, "torrentleech_detail_free", tlDetailFreeFixture),
	})
	_, site := newTLTestDriver(srv.URL)
	provider, ok := site.(v2.DetailFetcherProvider)
	require.True(t, ok)
	fetcher := provider.GetDetailFetcher()
	require.NotNil(t, fetcher)

	free, err := fetcher.GetTorrentDetail(context.Background(), "9900002", "", "")
	require.NoError(t, err)
	assert.Equal(t, "9900002", free.ID)
	assert.Equal(t, "Fixture Show S01 1080p WEB-DL", free.Title, "标题不带 FREELEECH 徽章文字")
	assert.Equal(t, "TV/BoxSets", free.Category)
	assert.Equal(t, int64(33575906836), free.SizeBytes)
	assert.Equal(t, int64(1798288954), free.UploadedAt)
	assert.Equal(t, 116, free.Seeders)
	assert.Equal(t, 33, free.Leechers)
	assert.Equal(t, 132, free.Snatched)
	assert.Equal(t, v2.DiscountFree, free.DiscountLevel)
	assert.Equal(t, v2.FreeUnknown, free.DiscountValidity)
	assert.True(t, free.HasHR)
	assert.Equal(t, []string{"Action", "Drama", "FREELEECH"}, free.Tags)
	assert.Equal(t, "/api/site/torrentleech/torrent/9900002/download", free.DownloadURL)
	assert.Equal(t, tlFixtureNow, free.FetchedAt)

	normal, err := fetcher.GetTorrentDetail(context.Background(), "", "https://torrentleech.me/torrent/9900001", "")
	require.NoError(t, err)
	assert.Equal(t, "9900001", normal.ID)
	assert.Equal(t, "Fixture Movie 2026 2160p WEB-DL", normal.Title)
	assert.Equal(t, "Movies/4K", normal.Category)
	assert.Equal(t, int64(12036645847), normal.SizeBytes)
	assert.Equal(t, int64(1798290985), normal.UploadedAt)
	assert.Equal(t, 34, normal.Seeders)
	assert.Equal(t, 5, normal.Leechers)
	assert.Equal(t, 12, normal.Snatched)
	assert.Equal(t, v2.DiscountNone, normal.DiscountLevel)
	assert.Equal(t, "tt0091790", normal.IMDbID)
	assert.True(t, normal.HasHR)

	reqs := requests()
	require.Len(t, reqs, 2)
	assert.Equal(t, "/torrent/9900002", reqs[0].path)
	assert.Equal(t, tlFixtureCookie, reqs[0].cookie)
}

func TestTorrentLeech_DetailMissingAndErrors(t *testing.T) {
	t.Run("500DoesNotExist", func(t *testing.T) {
		srv, _ := tlServer(t, map[string]func(http.ResponseWriter, *http.Request){
			"/torrent/9900999": tlStatusPage(http.StatusInternalServerError, "text/html", tlMissingDetailFixture),
		})
		_, site := newTLTestDriver(srv.URL)
		fetcher := site.(v2.DetailFetcherProvider).GetDetailFetcher()
		_, err := fetcher.GetTorrentDetail(context.Background(), "9900999", "", "")
		require.Error(t, err)
		assert.ErrorIs(t, err, v2.ErrTorrentDetailUnavailable)
		assert.ErrorIs(t, err, v2.ErrTorrentNotFound)
	})

	t.Run("404IsNotFound", func(t *testing.T) {
		srv, _ := tlServer(t, map[string]func(http.ResponseWriter, *http.Request){})
		_, site := newTLTestDriver(srv.URL)
		fetcher := site.(v2.DetailFetcherProvider).GetDetailFetcher()
		_, err := fetcher.GetTorrentDetail(context.Background(), "9900999", "", "")
		require.Error(t, err)
		assert.ErrorIs(t, err, v2.ErrTorrentDetailUnavailable)
		assert.ErrorIs(t, err, v2.ErrTorrentNotFound)
	})

	t.Run("LoginPage", func(t *testing.T) {
		srv, _ := tlServer(t, map[string]func(http.ResponseWriter, *http.Request){
			"/torrent/9900001": tlHTMLPage(t, "torrentleech_login_detail", tlLoginFixture),
		})
		_, site := newTLTestDriver(srv.URL)
		fetcher := site.(v2.DetailFetcherProvider).GetDetailFetcher()
		_, err := fetcher.GetTorrentDetail(context.Background(), "9900001", "", "")
		require.Error(t, err)
		assert.ErrorIs(t, err, v2.ErrSessionExpired)
	})

	t.Run("UnrecognizedID", func(t *testing.T) {
		d, _ := newTLTestDriver("https://torrentleech.me")
		_, err := d.GetTorrentDetail(context.Background(), "https://elsewhere.invalid/x", "", "")
		require.Error(t, err)
		assert.ErrorIs(t, err, v2.ErrTorrentDetailUnavailable)
		assert.ErrorIs(t, err, v2.ErrInvalidTorrentID)
	})
}

// 详情页每遇到一行认不出分类的 Category 都取一遍整页文本、再用正则扫一遍时，耗时按行数的平方增长。这里比较
// 1000 行与 4000 行的耗时：线性时约 4 倍，平方时约 16 倍。每种取 3 次里最快的一次，阈值放宽到 10 倍，
// 免得机器忙时误报。
func TestTorrentLeechDetailManyCategoryRowsLinear(t *testing.T) {
	d := newTLDriver(tlDriverConfig{BaseURL: "https://torrentleech.invalid", Cookie: "x", SiteID: "torrentleech"})
	const pair = `<td class="description">Category</td><td>Unknown Category</td>`
	layouts := []struct {
		name string
		body func(n int) string
	}{
		{"每行一组", func(n int) string { return strings.Repeat("<tr>"+pair+"</tr>", n) }},
		// 一行里好几组时，每组都去找一遍整行里的分类链接也会按平方增长
		{"同一行好几组", func(n int) string { return "<tr>" + strings.Repeat(pair, n) + "</tr>" }},
	}
	for _, layout := range layouts {
		t.Run(layout.name, func(t *testing.T) {
			build := func(n int) *goquery.Document {
				doc, err := goquery.NewDocumentFromReader(strings.NewReader(
					`<html><body><h2 id="torrentnameid">Fixture</h2><table><tbody>` + layout.body(n) +
						`</tbody></table><script>var parentCategory = '1';</script></body></html>`,
				))
				require.NoError(t, err)
				return doc
			}
			fastest := func(doc *goquery.Document) time.Duration {
				best := time.Duration(math.MaxInt64)
				for range 3 {
					start := time.Now()
					item, err := d.parseDetail(doc, "1")
					elapsed := time.Since(start)
					require.NoError(t, err)
					require.Equal(t, "Movies/Unknown Category", item.Category, "认不出分类链接时按脚本里的 parentCategory 补大类")
					best = min(best, elapsed)
				}
				return best
			}
			small := fastest(build(1000))
			large := fastest(build(4000))
			assert.Less(t, large, 10*small, "1000 组 %v，4000 组 %v：耗时不该按组数平方增长", small, large)
		})
	}
}

// --- Suite: UserInfo ---

func testTorrentLeechUserInfo(t *testing.T) {
	tlNoPageDelay(t)
	srv, requests := tlServer(t, map[string]func(http.ResponseWriter, *http.Request){
		"/":                             tlHTMLPage(t, "torrentleech_home", tlHomeFixture),
		"/profile/fixture_user/view":    tlHTMLPage(t, "torrentleech_profile", tlProfileFixture),
		"/profile/fixture_user/seeding": tlHTMLPage(t, "torrentleech_seeding", tlSeedingFixture),
	})
	_, site := newTLTestDriver(srv.URL)

	info, err := site.GetUserInfo(context.Background())
	require.NoError(t, err)
	assert.Equal(t, "torrentleech", info.Site)
	assert.Equal(t, "1234567", info.UserID)
	assert.Equal(t, "fixture_user", info.Username)
	// 上传、下载与分享率取个人页资料表的（样本里故意和顶部栏的 10.50 GB、5.25 GB、2.000 不同）
	assert.Equal(t, tlGib(10.75), info.Uploaded)
	assert.Equal(t, tlGib(5.50), info.Downloaded)
	assert.InDelta(t, 1.955, info.Ratio, 1e-9)
	assert.InDelta(t, 2750.50, info.Bonus, 1e-9)
	assert.Equal(t, 3, info.Seeding)
	assert.Equal(t, 3, info.SeederCount)
	assert.Equal(t, 3, info.Leeching)
	assert.Equal(t, 3, info.LeecherCount)
	assert.Equal(t, 2, info.HnRUnsatisfied)
	assert.Equal(t, "Registered", info.LevelName)
	assert.Equal(t, "Registered", info.Rank)
	assert.Equal(t, int64(1686182400), info.JoinDate)
	assert.Equal(t, int64(1798290261), info.LastAccess)
	assert.Equal(t, tlGib(4.25), info.SeederSize)

	reqs := requests()
	require.Len(t, reqs, 3)
	assert.Equal(t, []string{"/", "/profile/fixture_user/view", "/profile/fixture_user/seeding"}, []string{reqs[0].path, reqs[1].path, reqs[2].path})
	for _, req := range reqs {
		assert.Equal(t, tlFixtureCookie, req.cookie)
	}
}

func TestTorrentLeech_UserInfoInfiniteRatio(t *testing.T) {
	tlNoPageDelay(t)
	profile := strings.Replace(tlProfileFixture, `>1.955<`, `>∞<`, 1)
	require.NotEqual(t, tlProfileFixture, profile)
	withRatio := profile
	profile = strings.Replace(profile, `<span class="profile-info-details">5.50 GB</span>`, `<span class="profile-info-details">0 B</span>`, 1)
	require.NotEqual(t, withRatio, profile)
	srv, _ := tlServer(t, map[string]func(http.ResponseWriter, *http.Request){
		"/":                             tlHTMLPage(t, "torrentleech_home_inf", tlHomeFixture),
		"/profile/fixture_user/view":    tlHTMLPage(t, "torrentleech_profile_inf", profile),
		"/profile/fixture_user/seeding": tlHTMLPage(t, "torrentleech_seeding_inf", tlSeedingFixture),
	})
	_, site := newTLTestDriver(srv.URL)
	info, err := site.GetUserInfo(context.Background())
	require.NoError(t, err)
	assert.Equal(t, float64(v2.InfiniteRatio), info.Ratio)
}

// VIP 实测（2026-12-27）：个人页的等级徽章写 VIP，顶部栏 H&R 归零，/hnr 的 harsTable 是空表，
// 页面说明 VIP 期间系统不计 H&R、已有 H&R 全部清除、结束后恢复正常；个人页不显示 VIP 到期时间。
// 用户信息仍只读顶部栏与做种页；H&R 保护不按等级免除，继续按 240 小时保守处理。
func TestTorrentLeech_UserInfoVIP(t *testing.T) {
	tlNoPageDelay(t)
	vipTopBar := strings.Replace(tlTopBarFixture,
		`<i class="fa fa-ban"></i> 2</span>`, `<i class="fa fa-ban"></i> 0</span>`, 1)
	require.NotEqual(t, tlTopBarFixture, vipTopBar)
	vipHome := "<!DOCTYPE html><html><head><title>TorrentLeech</title></head><body>" + vipTopBar + "</body></html>"
	vipProfile := strings.Replace(tlProfileFixture, tlTopBarFixture, vipTopBar, 1)
	vipProfile = strings.ReplaceAll(vipProfile, "Registered", "VIP")
	vipProfile = strings.Replace(vipProfile,
		"Saturday 26th December 2026 01:04:21 PM", "Sunday 27th December 2026 10:14:41 AM", 1)
	srv, _ := tlServer(t, map[string]func(http.ResponseWriter, *http.Request){
		"/":                             tlHTMLPage(t, "torrentleech_vip_home", vipHome),
		"/profile/fixture_user/view":    tlHTMLPage(t, "torrentleech_vip_profile", vipProfile),
		"/profile/fixture_user/seeding": tlHTMLPage(t, "torrentleech_vip_seeding", tlSeedingFixture),
	})
	_, site := newTLTestDriver(srv.URL)
	info, err := site.GetUserInfo(context.Background())
	require.NoError(t, err)
	assert.Equal(t, "1234567", info.UserID)
	assert.Equal(t, "VIP", info.LevelName)
	assert.Equal(t, "VIP", info.Rank)
	assert.Equal(t, 0, info.HnRUnsatisfied)
	assert.Equal(t, 3, info.Seeding)
	assert.Equal(t, tlGib(4.25), info.SeederSize)
	assert.Equal(t, int64(1798366481), info.LastAccess)
	assert.Equal(t, 100, v2.GuessUserLevelID(&info, TorrentLeechDefinition.LevelRequirements), "VIP 徽章对应 LevelRequirements 的 VIP 档")
}

func TestTorrentLeech_UserInfoPartialSeeding(t *testing.T) {
	tlNoPageDelay(t)
	srv, _ := tlServer(t, map[string]func(http.ResponseWriter, *http.Request){
		"/":                             tlHTMLPage(t, "torrentleech_home_partial", tlHomeFixture),
		"/profile/fixture_user/view":    tlHTMLPage(t, "torrentleech_profile_partial", tlProfileFixture),
		"/profile/fixture_user/seeding": tlStatusPage(http.StatusInternalServerError, "text/html", "maintenance"),
	})
	_, site := newTLTestDriver(srv.URL)
	info, err := site.GetUserInfo(context.Background())
	require.Error(t, err)
	var partial *v2.PartialUserInfoError
	require.ErrorAs(t, err, &partial)
	assert.Equal(t, []string{"seederSize"}, partial.Missing)
	assert.Equal(t, "fixture_user", info.Username)
	assert.Equal(t, int64(1798290261), info.LastAccess)
	assert.NoError(t, v2.IgnorePartial(info, err), "用户名与最近访问到手了，登录探测仍算成功")
}

// 读完个人页、等着去取做种页时 ctx 被取消：回已取到的部分（用户名、上传下载、最近访问），错误是
// PartialUserInfoError，取消仍能用 errors.Is 认出来；不再去请求做种页。
func TestTorrentLeech_UserInfoCanceledBeforeSeeding(t *testing.T) {
	tlNoPageDelay(t)
	srv, requests := tlServer(t, map[string]func(http.ResponseWriter, *http.Request){
		"/":                             tlHTMLPage(t, "torrentleech_home_cancel", tlHomeFixture),
		"/profile/fixture_user/view":    tlHTMLPage(t, "torrentleech_profile_cancel", tlProfileFixture),
		"/profile/fixture_user/seeding": tlHTMLPage(t, "torrentleech_seeding_cancel", tlSeedingFixture),
	})
	d, _ := newTLTestDriver(srv.URL)
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	pauses := 0
	d.pause = func(ctx context.Context) error {
		pauses++
		if pauses == 2 { // 第二次间隔在个人页之后、做种页之前
			cancel()
		}
		return tlPause(ctx)
	}

	info, err := d.GetUserInfo(ctx)
	require.Error(t, err)
	assert.ErrorIs(t, err, context.Canceled)
	var partial *v2.PartialUserInfoError
	require.ErrorAs(t, err, &partial)
	assert.Equal(t, []string{"seederSize"}, partial.Missing)
	assert.Equal(t, "fixture_user", info.Username)
	assert.Equal(t, "1234567", info.UserID)
	assert.Equal(t, tlGib(10.75), info.Uploaded)
	assert.Equal(t, int64(1798290261), info.LastAccess)
	assert.Zero(t, info.SeederSize)
	reqs := requests()
	require.Len(t, reqs, 2, "取消后不再请求做种页")
	assert.Equal(t, "/profile/fixture_user/view", reqs[1].path)
}

func TestTorrentLeech_SeedingSizePrefersDataSort(t *testing.T) {
	page := func(sizeCells ...string) *goquery.Document {
		var b strings.Builder
		b.WriteString(`<html><body><table id="profile-seedingTable"><tbody>`)
		for _, cell := range sizeCells {
			b.WriteString(`<tr><td data-sort="Fixture">Fixture</td>` + cell + `<td title="Snatches">1</td></tr>`)
		}
		b.WriteString(`</tbody></table></body></html>`)
		doc, err := goquery.NewDocumentFromReader(strings.NewReader(b.String()))
		require.NoError(t, err)
		return doc
	}
	cases := []struct {
		name  string
		cells []string
		want  int64
	}{
		{"精确字节数优先", []string{`<td data-sort="1342999999">1.25 GB</td>`, `<td data-sort="2684354561">2.50 GB</td>`}, 1342999999 + 2684354561},
		{"没有 data-sort 用显示文字", []string{`<td>1.25 GB</td>`}, tlGib(1.25)},
		{"data-sort 不是整数用显示文字", []string{`<td data-sort="1.25 GB">1.25 GB</td>`, `<td data-sort="">0.50 GB</td>`}, tlGib(1.75)},
		{"两种混着", []string{`<td data-sort="1000">1.25 GB</td>`, `<td>0.50 GB</td>`}, 1000 + tlGib(0.50)},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var info v2.UserInfo
			require.True(t, tlApplySeeding(&info, page(tc.cells...)))
			assert.Equal(t, tc.want, info.SeederSize)
		})
	}

	// 样本做种页的 data-sort 改成和显示文字对不上的值，合计跟着 data-sort 走
	fixture := strings.Replace(tlSeedingFixture, `<td data-sort="1342177280">1.25 GB</td>`, `<td data-sort="1342000000">1.25 GB</td>`, 1)
	require.NotEqual(t, tlSeedingFixture, fixture)
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(fixture))
	require.NoError(t, err)
	var info v2.UserInfo
	require.True(t, tlApplySeeding(&info, doc))
	assert.Equal(t, int64(1342000000+2684354560+536870912), info.SeederSize)
}

func TestTorrentLeech_UserInfoSessionExpired(t *testing.T) {
	srv, _ := tlServer(t, map[string]func(http.ResponseWriter, *http.Request){
		"/": tlHTMLPage(t, "torrentleech_login_home", tlLoginFixture),
	})
	_, site := newTLTestDriver(srv.URL)
	_, err := site.GetUserInfo(context.Background())
	require.Error(t, err)
	assert.ErrorIs(t, err, v2.ErrSessionExpired)
}

// --- Download ---

func TestTorrentLeechDownload(t *testing.T) {
	tlNoPageDelay(t)
	const torrentPath = "/download/9900002/Fixture.Show.S01.1080p.WEB-DL.torrent"
	srv, requests := tlServer(t, map[string]func(http.ResponseWriter, *http.Request){
		"/torrent/9900002": tlHTMLPage(t, "torrentleech_detail_free", tlDetailFreeFixture),
		torrentPath: func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "application/x-bittorrent")
			_, _ = w.Write([]byte(tlFakeTorrent))
		},
	})
	_, site := newTLTestDriver(srv.URL)
	data, err := site.Download(context.Background(), "9900002")
	require.NoError(t, err)
	assert.Equal(t, tlFakeTorrent, string(data))
	reqs := requests()
	require.Len(t, reqs, 2, "先打开详情页，再拿下载按钮的链接带 Cookie 下载种子文件")
	assert.Equal(t, "/torrent/9900002", reqs[0].path)
	assert.Equal(t, torrentPath, reqs[1].path)
	assert.Equal(t, tlFixtureCookie, reqs[0].cookie)
	assert.Equal(t, tlFixtureCookie, reqs[1].cookie)

	t.Run("LoginPageInsteadOfTorrent", func(t *testing.T) {
		srv, _ := tlServer(t, map[string]func(http.ResponseWriter, *http.Request){
			"/torrent/9900002": tlHTMLPage(t, "torrentleech_detail_free", tlDetailFreeFixture),
			torrentPath:        tlHTMLPage(t, "torrentleech_login_download", tlLoginFixture),
		})
		_, site := newTLTestDriver(srv.URL)
		_, err := site.Download(context.Background(), "9900002")
		require.Error(t, err)
		assert.ErrorIs(t, err, v2.ErrSessionExpired)
		assert.ErrorIs(t, err, v2.ErrNotTorrentFile)
	})

	t.Run("OtherHtmlInsteadOfTorrent", func(t *testing.T) {
		srv, _ := tlServer(t, map[string]func(http.ResponseWriter, *http.Request){
			"/torrent/9900002": tlHTMLPage(t, "torrentleech_detail_free", tlDetailFreeFixture),
			torrentPath:        tlHTMLPage(t, "torrentleech_html_download", `<html><body>not a torrent</body></html>`),
		})
		_, site := newTLTestDriver(srv.URL)
		_, err := site.Download(context.Background(), "9900002")
		require.Error(t, err)
		assert.ErrorIs(t, err, v2.ErrNotTorrentFile)
	})

	t.Run("ButtonForOtherTorrentNotRequested", func(t *testing.T) {
		const otherPath = "/download/9900003/Fixture.Movie.2026.1080p.BluRay.torrent"
		page := strings.Replace(tlDetailFreeFixture, `href="/download/9900002/Fixture.Show.S01.1080p.WEB-DL.torrent"`, `href="`+otherPath+`"`, 1)
		require.NotEqual(t, tlDetailFreeFixture, page)
		srv, requests := tlServer(t, map[string]func(http.ResponseWriter, *http.Request){
			"/torrent/9900002": tlHTMLPage(t, "torrentleech_detail_other_id", page),
			otherPath: func(w http.ResponseWriter, _ *http.Request) {
				w.Header().Set("Content-Type", "application/x-bittorrent")
				_, _ = w.Write([]byte(tlFakeTorrent))
			},
		})
		_, site := newTLTestDriver(srv.URL)
		_, err := site.Download(context.Background(), "9900002")
		require.Error(t, err)
		assert.Contains(t, err.Error(), "没有种子下载链接")
		reqs := requests()
		require.Len(t, reqs, 1, "下载按钮的编号和请求的种子对不上，不去下载")
		assert.Equal(t, "/torrent/9900002", reqs[0].path)
	})

	t.Run("ExternalDownloadLinkNotRequested", func(t *testing.T) {
		srv, requests := tlServer(t, map[string]func(http.ResponseWriter, *http.Request){
			"/torrent/9900001": tlHTMLPage(t, "torrentleech_detail_external", tlExternalLinkDetailFixture),
		})
		_, site := newTLTestDriver(srv.URL)
		_, err := site.Download(context.Background(), "9900001")
		require.Error(t, err)
		assert.Contains(t, err.Error(), "不在站点的域名上")
		reqs := requests()
		require.Len(t, reqs, 1, "外站下载链接不能带 Cookie 去请求")
		assert.Equal(t, "/torrent/9900001", reqs[0].path)
	})
}

// 下载按钮的地址和站点地址不同源（协议、端口、带用户名密码）、编号对不上或是 /rss/download/ 的形式时都不去请求：
// 目标服务上这些路径都能下到种子，没拦住的话下载会成功、服务会收到带 Cookie 的请求。
func TestTorrentLeechDownloadRejectsUnsafeButtons(t *testing.T) {
	const okPath = "/download/9900002/Fixture.Show.S01.torrent"
	torrent := func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/x-bittorrent")
		_, _ = w.Write([]byte(tlFakeTorrent))
	}
	// base 与 href 里的 {target}、{targetHost}、{other} 换成目标服务的地址（http://127.0.0.1:端口）、
	// 它的主机与端口、另一台服务的地址
	cases := []struct {
		name, base, href, wantErr string
	}{
		{"同源照常下载", "{target}", okPath, ""},
		{"https 站点降成 http", "https://{targetHost}", "{target}" + okPath, "协议"},
		{"同一主机的其他端口", "{other}", "{target}" + okPath, "端口"},
		{"带用户名密码", "{target}", "http://fixture:fake@{targetHost}" + okPath, "用户名或密码"},
		{"编号和请求的种子对不上", "{target}", "/download/9900003/Fixture.Movie.torrent", "没有种子下载链接"},
		{"RSS 形式的下载地址", "{target}", "/rss/download/9900002/FAKE_TEST_RSSKEY/Fixture.Show.S01.torrent", "没有种子下载链接"},
		{"编号对得上但 ../ 指向别的种子", "{target}", "/download/9900002/../9900003/Fixture.Movie.torrent", "没有种子下载链接"},
		{"编号对得上但 ../ 指向站内别的页面", "{target}", "/download/9900002/../../user/account/logout", "没有种子下载链接"},
		{"路径里带转义的点", "{target}", "/download/9900002/%2e%2e/9900003/Fixture.Movie.torrent", "没有种子下载链接"},
		{"转义的点混着空格", "{target}", "/download/9900002/%2E%2E/9900003/Fixture Movie.torrent", "没有种子下载链接"},
		{"转义的斜杠", "{target}", "/download/9900002%2f..%2f9900003/Fixture.Movie.torrent", "没有种子下载链接"},
		{"反斜杠", "{target}", `/download/9900002/..\\9900003/Fixture.Movie.torrent`, "没有种子下载链接"},
		{"带查询参数", "{target}", okPath + "?rsskey=FAKE_TEST_RSSKEY", "没有种子下载链接"},
		{"空的查询参数", "{target}", okPath + "?", "没有种子下载链接"},
		{"带 # 片段", "{target}", okPath + "#rsskey=FAKE_TEST_RSSKEY", "没有种子下载链接"},
		{"空的 # 片段", "{target}", okPath + "#", "没有种子下载链接"},
		{"相对写法", "{target}", "download/9900002/Fixture.Show.S01.torrent", "没有种子下载链接"},
		{"没有文件名", "{target}", "/download/9900002", "没有种子下载链接"},
		{"文件名是空的", "{target}", "/download/9900002/", "没有种子下载链接"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			target, targetRequests := tlServer(t, map[string]func(http.ResponseWriter, *http.Request){
				okPath: torrent,
				"/download/9900003/Fixture.Movie.torrent":                         torrent,
				"/rss/download/9900002/FAKE_TEST_RSSKEY/Fixture.Show.S01.torrent": torrent,
			})
			other, otherRequests := tlServer(t, map[string]func(http.ResponseWriter, *http.Request){okPath: torrent})
			fill := strings.NewReplacer("{target}", target.URL, "{targetHost}", target.Listener.Addr().String(), "{other}", other.URL)
			href := fill.Replace(tc.href)
			doc, err := goquery.NewDocumentFromReader(strings.NewReader(`<html><body><h2 id="torrentnameid">Fixture</h2>` +
				`<a id="detailsDownloadButton" title="Download NFO" href="/nfo/download/9900002">Download NFO</a>` +
				`<a id="detailsDownloadButton" title="Download Torrent" href="` + href + `">Download Torrent</a></body></html>`))
			require.NoError(t, err)
			d := newTLDriver(tlDriverConfig{BaseURL: fill.Replace(tc.base), Cookie: tlFixtureCookie, SiteID: "torrentleech"})

			data, err := d.ParseDownloadContext(context.Background(), tlResponse{Document: doc, TorrentID: "9900002"})
			if tc.wantErr == "" {
				require.NoError(t, err)
				assert.Equal(t, tlFakeTorrent, string(data))
				reqs := targetRequests()
				require.Len(t, reqs, 1)
				assert.Equal(t, okPath, reqs[0].path)
				assert.Equal(t, tlFixtureCookie, reqs[0].cookie)
				return
			}
			require.Error(t, err)
			assert.Contains(t, err.Error(), tc.wantErr)
			assert.NotContains(t, err.Error(), "fake@", "错误里不带链接里的密码")
			assert.NotContains(t, err.Error(), "FAKE_TEST_RSSKEY", "错误里不带链接里的 rsskey")
			assert.Empty(t, targetRequests(), "不同源或认不出的下载地址不能带 Cookie 去请求")
			assert.Empty(t, otherRequests())
		})
	}
}

func TestTorrentLeechSiteURL(t *testing.T) {
	cases := []struct {
		name, base, href string
		want, wantErr    string
	}{
		{"相对地址", "https://www.torrentleech.org", "/download/1/a.torrent", "https://www.torrentleech.org/download/1/a.torrent", ""},
		{"同源的完整地址", "https://www.torrentleech.org", "https://www.torrentleech.org/download/1/a.torrent", "https://www.torrentleech.org/download/1/a.torrent", ""},
		{"写明默认端口、主机大小写不同", "https://www.torrentleech.org", "https://WWW.torrentleech.org:443/download/1/a.torrent", "", ""},
		{"端口前面带 0", "https://www.torrentleech.org", "https://www.torrentleech.org:0443/download/1/a.torrent", "", ""},
		{"http 站点的相对地址", "http://127.0.0.1:8080", "/download/1/a.torrent", "http://127.0.0.1:8080/download/1/a.torrent", ""},
		{"降成 http", "https://www.torrentleech.org", "http://www.torrentleech.org/download/1/a.torrent", "", "协议"},
		{"http 站点换成 https", "http://127.0.0.1:8080", "https://127.0.0.1:8080/download/1/a.torrent", "", "协议"},
		{"其他端口", "https://www.torrentleech.org", "https://www.torrentleech.org:8443/download/1/a.torrent", "", "端口"},
		{"写明的端口和默认端口不同", "http://127.0.0.1", "http://127.0.0.1:8080/download/1/a.torrent", "", "端口"},
		{"带用户名密码", "https://www.torrentleech.org", "https://u:p@www.torrentleech.org/download/1/a.torrent", "", "用户名或密码"},
		{"其他主机", "https://www.torrentleech.org", "//elsewhere.invalid/download/1/a.torrent", "", "域名"},
		{"另一个镜像", "https://www.torrentleech.org", "https://www.torrentleech.me/download/1/a.torrent", "", "域名"},
		{"站点地址不是 http", "ftp://www.torrentleech.org", "/download/1/a.torrent", "", "站点地址"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			d := newTLDriver(tlDriverConfig{BaseURL: tc.base, Cookie: "x", SiteID: "torrentleech"})
			got, err := d.siteURL(tc.href)
			if tc.wantErr != "" {
				require.Error(t, err)
				assert.Contains(t, err.Error(), tc.wantErr)
				return
			}
			require.NoError(t, err)
			if tc.want != "" {
				assert.Equal(t, tc.want, got)
			}
		})
	}
}

func TestTorrentLeechFakeTorrentIsValid(t *testing.T) {
	parsed, err := v2.ParseTorrent([]byte(tlFakeTorrent))
	require.NoError(t, err, "下载测试用的种子样本必须是合法的 bencode")
	assert.Equal(t, "https://example.invalid", parsed.Announce)
	assert.Equal(t, "fake", parsed.Name)
	assert.Equal(t, int64(1), parsed.Size)
	assert.Equal(t, int64(16384), parsed.PieceLength)
}

// --- Definition / wiring ---

func TestTorrentLeechDefinition(t *testing.T) {
	def, ok := v2.GetDefinitionRegistry().Get("torrentleech")
	require.True(t, ok)
	assert.Same(t, TorrentLeechDefinition, def)
	require.NoError(t, def.Validate())
	assert.Equal(t, v2.SchemaTorrentLeech, def.Schema)
	assert.Equal(t, "TorrentLeech", def.Name)
	assert.Equal(t, v2.AuthMethodCookie, def.AuthMethod)
	assert.Equal(t, []string{"TL"}, def.Aka)
	assert.Equal(t, 0.24, def.RateLimit)
	assert.Equal(t, 1, def.RateBurst)
	assert.True(t, def.HREnabled)
	assert.Equal(t, 240, def.HRSeedTimeHours, "按 Registered 的最长 10 天保守保护")
	for _, size := range []int64{0, 1 << 30, 10 << 30, 100 << 30} {
		assert.Equal(t, 240, v2.ResolveHRSeedTimeH(def, size, 0))
		assert.Equal(t, 240, v2.ResolveHRSeedTimeH(def, size, 72), "定义里有做种时长时按定义")
	}
	supported, reason := v2.AttendanceSupport(def)
	assert.False(t, supported)
	assert.NotEmpty(t, reason)
	assert.LessOrEqual(t, len([]rune(reason)), 80, "签到不支持原因在界面上最多显示 80 个字")
	assert.Contains(t, def.URLs, "https://torrentleech.me/")
	assert.Contains(t, def.URLs, "https://www.torrentleech.me/")
	assert.Contains(t, def.TrackerHosts, "tracker.torrentleech.org")
	assert.Contains(t, def.TrackerHosts, "tracker.tleechreload.org")

	levels := map[string]v2.SiteLevelRequirement{}
	for _, level := range def.LevelRequirements {
		levels[level.Name] = level
	}
	require.Contains(t, levels, "Power User")
	assert.Equal(t, "P2W", levels["Power User"].Interval)
	assert.Equal(t, "200GB", levels["Power User"].Uploaded)
	assert.InDelta(t, 1.1, levels["Power User"].Ratio, 1e-9)
	require.Contains(t, levels, "Super User")
	assert.Equal(t, "P12W", levels["Super User"].Interval)
	assert.Equal(t, "1TB", levels["Super User"].Uploaded)
	assert.InDelta(t, 2.0, levels["Super User"].Ratio, 1e-9)
	require.Contains(t, levels, "Extreme User")
	assert.Equal(t, "P24W", levels["Extreme User"].Interval)
	assert.Equal(t, "10TB", levels["Extreme User"].Uploaded)
	assert.InDelta(t, 5.0, levels["Extreme User"].Ratio, 1e-9)
	require.Contains(t, levels, "TL GOD")
	assert.Equal(t, "P52W", levels["TL GOD"].Interval)
	assert.Equal(t, "50TB", levels["TL GOD"].Uploaded)
	assert.InDelta(t, 8.0, levels["TL GOD"].Ratio, 1e-9)
	require.Contains(t, levels, "VIP")
	assert.Equal(t, v2.LevelGroupVIP, levels["VIP"].GroupType)
}

func TestTorrentLeechFactory(t *testing.T) {
	_, err := TorrentLeechDefinition.CreateDriver(v2.SiteConfig{ID: "torrentleech", Options: json.RawMessage(`{}`)}, zap.NewNop())
	require.Error(t, err)
	assert.Contains(t, err.Error(), "Cookie")

	_, err = TorrentLeechDefinition.CreateDriver(v2.SiteConfig{ID: "torrentleech", Options: json.RawMessage(`{bad`)}, zap.NewNop())
	require.Error(t, err)

	opts, err := json.Marshal(v2.TorrentLeechOptions{Cookie: tlFixtureCookie})
	require.NoError(t, err)
	site, err := TorrentLeechDefinition.CreateDriver(v2.SiteConfig{
		ID: "torrentleech", Name: "TorrentLeech", Options: opts,
	}, nil)
	require.NoError(t, err)
	assert.Equal(t, "torrentleech", site.ID())
	assert.Equal(t, v2.SiteTorrentLeech, site.Kind())
}

func TestTorrentLeechResolver(t *testing.T) {
	def, ok := v2.GetDefinitionRegistry().Get("torrentleech")
	require.True(t, ok)
	r := v2.NewTrackerResolver()
	for _, host := range []string{
		"https://tracker.torrentleech.org/a/FAKE_TEST_PASSKEY/announce",
		"https://tracker.tleechreload.org/a/FAKE_TEST_PASSKEY/announce",
	} {
		id, ok := r.Resolve(host)
		assert.True(t, ok, host)
		assert.Equal(t, "torrentleech", id, host)
	}
	for _, raw := range []string{
		"https://torrentleech.me/torrent/9900001",
		"https://www.torrentleech.me/torrent/9900001",
		"https://www.torrentleech.org/torrent/9900001",
		"https://www.torrentleech.cc/torrent/9900001",
		"https://www.tleechreload.org/torrent/9900001",
		"https://www.tlgetin.cc/torrent/9900001",
	} {
		got, ok := v2.ParseTorrentPageURL(def, raw)
		assert.True(t, ok, raw)
		assert.Equal(t, "9900001", got, raw)
	}

	downloads := map[string]string{
		"https://torrentleech.me/download/9900002/Fixture.Show.S01.1080p.WEB-DL.torrent":                           "9900002",
		"https://www.torrentleech.me/download/9900002/Fixture%20Show%20S01.torrent":                                "9900002",
		"https://www.torrentleech.org/rss/download/9900002/FAKE_TEST_RSSKEY/Fixture.Show.S01.1080p.WEB-DL.torrent": "9900002",
		"https://rss.torrentleech.org/rss/download/9900002/FAKE_TEST_RSSKEY/Fixture.Show.S01.1080p.WEB-DL.torrent": "9900002",
		// 实测 RSS 条目的文件名里可能有 /（Audio 分类的 "FLAC 16/44.1"），编号仍取 /rss/download/ 后面那一段。
		"https://www.torrentleech.org/rss/download/9900009/FAKE_TEST_RSSKEY/Fixture.Collection.FLAC.16/44.1.FIXTURE.torrent": "9900009",
	}
	for raw, want := range downloads {
		got, ok := v2.ParseDownloadURL(def, raw)
		assert.True(t, ok, raw)
		assert.Equal(t, want, got, raw)
	}
	for _, raw := range []string{
		"https://torrentleech.me/download/abc/file.torrent",
		"https://torrentleech.me/rss/download/feed/key/file.torrent",
		"https://elsewhere.invalid/download/9900002/file.torrent",
	} {
		_, ok := v2.ParseDownloadURL(def, raw)
		assert.False(t, ok, raw)
	}
}

func TestTorrentLeechSelectorsOnCapturedMarkup(t *testing.T) {
	// 防回归：真实采集里详情页的下载按钮有两个相同 id（另一个是 Download NFO），个人页的
	// downloaded 没有 profile-downloaded-details 这个 class。这里用最小 DOM 钉住这两处。
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(`<html><body>
	<h2 id="torrentnameid">Fixture <span class="labelfreeleech">FREELEECH</span></h2>
	<a id="detailsDownloadButton" href="/download/1/one.torrent">Download Torrent</a>
	<a id="detailsDownloadButton" href="/nfo/download/1">Download NFO</a>
	</body></html>`))
	require.NoError(t, err)
	it, err := newTLDriver(tlDriverConfig{BaseURL: "https://torrentleech.me", Cookie: "x", SiteID: "torrentleech"}).parseDetail(doc, "1")
	require.NoError(t, err)
	assert.Equal(t, "Fixture", it.Title)
	assert.Equal(t, v2.DiscountFree, it.DiscountLevel)

	// 两个同 id 的下载按钮，不论哪个在前都选种子文件那个（/download/{编号}/…），不选 NFO
	nfoFirst, err := goquery.NewDocumentFromReader(strings.NewReader(`<html><body>
	<a id="detailsDownloadButton" title="Download NFO" href="/nfo/download/1">Download NFO</a>
	<a id="detailsDownloadButton" title="Download Torrent" href="/download/1/one.torrent">Download Torrent</a>
	</body></html>`))
	require.NoError(t, err)
	for name, page := range map[string]*goquery.Document{"种子按钮在前": doc, "NFO 按钮在前": nfoFirst} {
		assert.Equal(t, "/download/1/one.torrent", tlDownloadButtonHref(page, "1"), name)
		assert.Equal(t, "/download/1/one.torrent", tlDownloadButtonHref(page, ""), name)
		assert.Empty(t, tlDownloadButtonHref(page, "2"), name+"：编号对不上时不选")
	}

	// 个人页：uploaded 带 profile-uploaded-details，downloaded 只有 profile-info-details
	profile, err := goquery.NewDocumentFromReader(strings.NewReader(`<html><body>
	<div class="profile-username profile-details-item">fixture_user</div>
	<div class="profile-uploaded">uploaded:<span class="profile-info-details profile-uploaded-details">10.75 GB</span></div>
	<div class="profile-downloaded">downloaded: <span class="profile-info-details">5.50 GB</span></div>
	<div class="profile-ratio">ratio:<span class="profile-info-details profile-ratio-details">1.955</span></div>
	</body></html>`))
	require.NoError(t, err)
	info := v2.UserInfo{Uploaded: 1, Downloaded: 1, Ratio: 1}
	require.NoError(t, tlApplyProfile(&info, profile))
	assert.Equal(t, "fixture_user", info.Username)
	assert.Equal(t, tlGib(10.75), info.Uploaded)
	assert.Equal(t, tlGib(5.50), info.Downloaded)
	assert.InDelta(t, 1.955, info.Ratio, 1e-9)
}
