package definitions

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/PuerkitoBio/goquery"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	v2 "github.com/sunerpy/pt-tools/site/v2"
)

func tlDoc(t *testing.T, html string) *goquery.Document {
	t.Helper()
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(html))
	require.NoError(t, err)
	return doc
}

func TestTorrentLeech_ConstructorsAndDefaults(t *testing.T) {
	site, err := createTorrentLeechSite(v2.SiteConfig{
		Options: json.RawMessage(`{"cookie":"FAKE_TEST_COOKIE"}`),
	}, nil)
	require.NoError(t, err)
	require.NotNil(t, site)

	client := v2.NewSiteHTTPClient(v2.SiteHTTPClientConfig{Timeout: time.Second, SiteID: "torrentleech"})
	d := newTLDriver(tlDriverConfig{
		BaseURL: " https://torrentleech.me/// ", Cookie: " cookie ", HTTPClient: client,
	})
	assert.Equal(t, "https://torrentleech.me", d.baseURL)
	assert.Equal(t, "cookie", d.cookie)
	assert.Equal(t, tlDefaultSiteID, d.siteID, "工厂没给 siteID 时用默认 ID")
	require.NotNil(t, d.now)
	assert.False(t, d.now().IsZero())
	assert.Same(t, client, d.httpClient)
	assert.Equal(t, "https://elsewhere.invalid/x", d.fullURL("https://elsewhere.invalid/x"))
	assert.Equal(t, "https://torrentleech.me/x", d.fullURL("/x"))
}

func TestTorrentLeech_FlexJSONTypes(t *testing.T) {
	var fid tlFlexString
	require.NoError(t, json.Unmarshal([]byte(`null`), &fid))
	assert.Equal(t, "", string(fid))
	require.NoError(t, json.Unmarshal([]byte(`"9900001"`), &fid))
	assert.Equal(t, "9900001", string(fid))
	require.NoError(t, json.Unmarshal([]byte(`9900002`), &fid))
	assert.Equal(t, "9900002", string(fid))
	require.Error(t, fid.UnmarshalJSON([]byte(`"unterminated`)))
	require.Error(t, fid.UnmarshalJSON([]byte(`bad`)))

	var tags tlTags
	require.NoError(t, json.Unmarshal([]byte(`null`), &tags))
	assert.Nil(t, tags)
	require.NoError(t, json.Unmarshal([]byte(`"  "`), &tags))
	assert.Nil(t, tags)
	require.NoError(t, json.Unmarshal([]byte(`"FREELEECH"`), &tags))
	assert.Equal(t, []string{"FREELEECH"}, []string(tags))
	require.NoError(t, json.Unmarshal([]byte(`["Action","Drama"]`), &tags))
	assert.Equal(t, []string{"Action", "Drama"}, []string(tags))
	require.Error(t, tags.UnmarshalJSON([]byte(`"unterminated`)))
	require.Error(t, tags.UnmarshalJSON([]byte(`[bad`)))
}

func TestTorrentLeech_LowLevelHelpers(t *testing.T) {
	assert.False(t, tlIsLoginPage(nil))
	assert.True(t, tlIsLoginPage(tlDoc(t, `<form name="login-form"></form>`)))
	assert.True(t, tlIsLoginPage(tlDoc(t, `<input type="password" name="password">`)))
	assert.False(t, tlIsLoginPage(tlDoc(t, `<input type="password"><a href="/user/account/logout">logout</a>`)))
	assert.False(t, tlIsLoginPage(tlDoc(t, `<html><body>plain page</body></html>`)))

	baseErr := errors.New("base")
	assert.ErrorIs(t, tlWithTitle(baseErr, nil), baseErr)
	assert.ErrorIs(t, tlWithTitle(baseErr, tlDoc(t, `<html><head></head><body>x</body></html>`)), baseErr)
	long := strings.Repeat("x", 80)
	err := tlWithTitle(baseErr, tlDoc(t, `<html><head><title>`+long+`</title></head></html>`))
	require.Error(t, err)
	assert.Contains(t, err.Error(), "…")
	assert.NotContains(t, err.Error(), long)

	for _, tc := range []struct {
		status int
		detail bool
		body   string
		want   error
	}{
		{http.StatusUnauthorized, false, "", v2.ErrInvalidCredentials},
		{http.StatusForbidden, false, "", v2.ErrInvalidCredentials},
		{http.StatusTooManyRequests, false, "", v2.ErrRateLimited},
		{http.StatusNotFound, true, "", v2.ErrTorrentNotFound},
		{http.StatusInternalServerError, true, "Torrent does not exist", v2.ErrTorrentNotFound},
	} {
		err := tlResponseError(&v2.HTTPResponse{StatusCode: tc.status, Body: []byte(tc.body)}, tc.detail)
		assert.ErrorIs(t, err, tc.want, "status=%d detail=%v", tc.status, tc.detail)
	}
	assert.ErrorIs(t, tlResponseError(&v2.HTTPResponse{StatusCode: http.StatusForbidden, Body: []byte("cf_chl_opt")}, false), v2.ErrCloudflareChallenge)
	var httpErr *v2.HTTPStatusError
	assert.ErrorAs(t, tlResponseError(&v2.HTTPResponse{StatusCode: http.StatusBadGateway}, false), &httpErr)
	assert.NoError(t, tlResponseError(&v2.HTTPResponse{StatusCode: http.StatusOK}, false))
}

func TestTorrentLeech_Pause(t *testing.T) {
	old := tlPageDelay
	t.Cleanup(func() { tlPageDelay = old })

	tlPageDelay = 0
	assert.NoError(t, tlPause(context.Background()))
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	assert.ErrorIs(t, tlPause(ctx), context.Canceled)

	tlPageDelay = time.Millisecond
	assert.NoError(t, tlPause(context.Background()))
	ctx, cancel = context.WithCancel(context.Background())
	cancel()
	assert.ErrorIs(t, tlPause(ctx), context.Canceled)
}

func TestTorrentLeech_SearchHelpers(t *testing.T) {
	assert.Equal(t, v2.DiscountNone, tlDiscountFromMultiplier(nil))
	for _, tc := range []struct {
		v    float64
		want v2.DiscountLevel
	}{
		{0, v2.DiscountFree},
		{0.5, v2.DiscountPercent50},
		{0.3, v2.DiscountPercent30},
		{0.7, v2.DiscountPercent70},
		{1, v2.DiscountNone},
		{0.25, v2.DiscountNone},
	} {
		v := tc.v
		assert.Equal(t, tc.want, tlDiscountFromMultiplier(&v), "multiplier=%v", tc.v)
	}

	d := newTLDriver(tlDriverConfig{BaseURL: "https://torrentleech.me", SiteID: "torrentleech"})
	_, err := d.ParseSearch(tlResponse{})
	assert.ErrorIs(t, err, v2.ErrParseError)
	for _, row := range []tlTorrent{
		{FID: "not-a-number", Filename: "a.torrent"},
		{FID: "9900001", Name: stringPtr(""), Filename: ""},
	} {
		_, ok := d.parseSearchRow(row, time.UTC)
		assert.False(t, ok)
	}

	assert.Equal(t, "123", tlTorrentIDFromLink("123"))
	assert.Equal(t, "", tlTorrentIDFromLink(""))
	assert.Equal(t, "", tlTorrentIDFromLink("::bad"))
	assert.Equal(t, "9900001", tlTorrentIDFromLink("https://torrentleech.me/torrent/9900001"))
	assert.Equal(t, "", tlTorrentIDFromLinks("", ""))
	assert.Equal(t, "9900001", tlTorrentIDFromLinks("", "https://torrentleech.me/torrent/9900001"))

	_, err = tlTorrentID("not-a-number")
	assert.ErrorIs(t, err, v2.ErrInvalidTorrentID)
	_, err = d.PrepareDownload("not-a-number")
	assert.ErrorIs(t, err, v2.ErrInvalidTorrentID)
	_, err = d.ParseDownload(tlResponse{})
	assert.ErrorIs(t, err, v2.ErrParseError)
	_, err = d.ParseDownloadContext(context.Background(), tlResponse{})
	assert.ErrorIs(t, err, v2.ErrParseError)

	_, err = d.siteURL("%zz")
	require.Error(t, err)
	badBase := newTLDriver(tlDriverConfig{BaseURL: "https://[::1", SiteID: "torrentleech"})
	_, err = badBase.siteURL("/download/1/x.torrent")
	require.Error(t, err)
}

func stringPtr(s string) *string { return &s }

// tlCategoryFromDoc 照 parseDetail 的写法给 tlCategoryFromDetail 传整行的分类链接与整页的大类名
func tlCategoryFromDoc(doc *goquery.Document, row, value *goquery.Selection) string {
	return tlCategoryFromDetail(value, func() string {
		if row == nil {
			return ""
		}
		return row.Find("a[href*='/categories/']").First().AttrOr("href", "")
	}, func() string { return tlParentCategory(doc) })
}

func TestTorrentLeech_CategoryAndDetailHelpers(t *testing.T) {
	doc := tlDoc(t, `<div><a href="/torrents/browse/index/categories/27">BoxSets</a></div>`)
	row := doc.Find("div").First()
	value := row.Find("a").First()
	assert.Equal(t, "TV/BoxSets", tlCategoryFromDoc(doc, row, value))

	doc = tlDoc(t, `<div><span>Movies</span></div><div><a href="/torrents/browse/index/categories/47">4K</a></div>`)
	rows := doc.Find("div")
	assert.Equal(t, "Movies/4K", tlCategoryFromDoc(doc, rows.Eq(1), rows.Eq(0)))

	doc = tlDoc(t, `<script>var parentCategory = "1";</script><div>4K</div>`)
	row = doc.Find("div").First()
	assert.Equal(t, "Movies/4K", tlCategoryFromDoc(doc, row, row))

	doc = tlDoc(t, `<div>Unknown Cat</div>`)
	row = doc.Find("div").First()
	assert.Equal(t, "Unknown Cat", tlCategoryFromDoc(doc, row, row))
	assert.Equal(t, "", tlCategoryFromDoc(nil, nil, nil))
	assert.Equal(t, "", tlCategoryFromDoc(doc, row, doc.Find("p").First()))

	doc = tlDoc(t, `<div><span class="tag">Action</span><span class="label">Action</span><span class="tag"> </span></div>`)
	assert.Equal(t, []string{"Action"}, tlRowTags(doc.Find("div").First()))
	assert.Empty(t, tlRowTags(doc.Find("p").First()))

	_, err := newTLDriver(tlDriverConfig{}).parseDetail(nil, "1")
	assert.ErrorIs(t, err, v2.ErrParseError)
	_, err = newTLDriver(tlDriverConfig{}).parseDetail(tlDoc(t, `<html><body>no heading</body></html>`), "1")
	assert.ErrorIs(t, err, v2.ErrParseError)
	_, err = newTLDriver(tlDriverConfig{}).parseDetail(tlDoc(t, `<h2 id="torrentnameid"> <span class="label">FREELEECH</span></h2>`), "1")
	assert.ErrorIs(t, err, v2.ErrParseError)

	it, err := newTLDriver(tlDriverConfig{}).parseDetail(tlDoc(t, `<h2 id="torrentnameid">Title</h2>
		<table><tr><td class="description">Category</td></tr>
		<tr><td class="description">Size</td><td>1.5 GB</td></tr></table>`), "1")
	require.NoError(t, err)
	assert.Equal(t, int64(1610612736), it.SizeBytes)
}

func TestTorrentLeech_UserInfoHelpers(t *testing.T) {
	var info v2.UserInfo
	assert.False(t, tlApplyTopBar(nil, nil))
	assert.False(t, tlApplyTopBar(&info, nil))
	assert.False(t, tlApplyTopBar(&info, tlDoc(t, `<html><body>no user</body></html>`)))

	doc := tlDoc(t, `<span class="centerTopBar"><span class="link" onclick="window.location.href='/profile/%zz/view'">x</span></span>`)
	info = v2.UserInfo{}
	require.True(t, tlApplyTopBar(&info, doc))
	assert.Equal(t, "%zz", info.Username)

	doc = tlDoc(t, `<div class="profile-username">fallback_user</div>`)
	info = v2.UserInfo{}
	require.True(t, tlApplyTopBar(&info, doc))
	assert.Equal(t, "fallback_user", info.Username)

	assert.Equal(t, "", tlText(nil))
	assert.Equal(t, "", tlText(tlDoc(t, `<div></div>`).Find("span").First()))

	profile := tlDoc(t, `<table class="profileViewTable">
		<tr><td>Class</td><td>Power User</td></tr>
		<tr><td>Registration date</td><td>Thursday 8th June 2023</td></tr>
		<tr><td>Last visit</td><td>Saturday 26th December 2026 01:04:21 PM</td></tr>
		<tr><td>one cell</td></tr>
	</table>
	<div class="profile-ratio"><span class="profile-info-details">1.500</span></div>`)
	// 没有 .profile-username 与 .label-user-class 时：班级取表格、分享率取旧结构；调用方给过用户名就不报错。
	info = v2.UserInfo{Username: "given"}
	require.NoError(t, tlApplyProfile(&info, profile))
	assert.Equal(t, "Power User", info.LevelName)
	assert.Equal(t, "Power User", info.Rank)
	assert.Equal(t, int64(1686182400), info.JoinDate)
	assert.Equal(t, int64(1798290261), info.LastAccess)
	assert.InDelta(t, 1.5, info.Ratio, 1e-9)

	err := tlApplyProfile(nil, profile)
	assert.ErrorIs(t, err, v2.ErrParseError)
	info = v2.UserInfo{}
	err = tlApplyProfile(&info, nil)
	assert.ErrorIs(t, err, v2.ErrParseError)
	info = v2.UserInfo{}
	err = tlApplyProfile(&info, tlDoc(t, `<div class="label-user-class">Registered</div>`))
	assert.ErrorIs(t, err, v2.ErrParseError, "资料页没有用户名时报错")

	ok := tlApplySeeding(nil, nil)
	assert.False(t, ok)
	info = v2.UserInfo{}
	ok = tlApplySeeding(&info, nil)
	assert.False(t, ok)
	ok = tlApplySeeding(&info, tlDoc(t, `<html><body>no table</body></html>`))
	assert.False(t, ok)
	require.True(t, tlApplySeeding(&info, tlDoc(t, `<table id="profile-seedingTable"><tbody><tr><td>one</td></tr><tr><td>two</td><td>1.5 GB</td></tr></tbody></table>`)))
	assert.Equal(t, int64(1610612736), info.SeederSize)
}

func TestTorrentLeech_ParsingHelpers(t *testing.T) {
	for _, tc := range []struct {
		in   string
		want int64
	}{
		{"", 0},
		{"bad", 0},
		{"0 B", 0},
		{"1 KB", 1 << 10},
		{"2 MB", 2 << 20},
		{"3 GB", 3 << 30},
		{"4 TB", 4 << 40},
		{"5 PB", 5 << 50},
	} {
		assert.Equal(t, tc.want, tlParseSize(tc.in), tc.in)
	}
	assert.Equal(t, 0, tlParseInt(""))
	assert.Equal(t, 1234, tlParseInt("1,234 times"))
	assert.Equal(t, 0, tlParseInt(strings.Repeat("9", 40)))
	_, ok := tlParenInt("no count")
	assert.False(t, ok)
	_, ok = tlParenInt("(999999999999999999999999)")
	assert.False(t, ok)
	_, ok = tlParseFloat("no number")
	assert.False(t, ok)
	_, ok = tlParseFloat(strings.Repeat("9", 400))
	assert.False(t, ok)

	assert.Equal(t, float64(0), tlRatio("", 0, 0))
	assert.Equal(t, float64(v2.InfiniteRatio), tlRatio("", 2, 0))
	assert.InDelta(t, 0.5, tlRatio("", 1, 2), 1e-9)
	assert.InDelta(t, 1.5, tlRatio("1.5", 0, 0), 1e-9)
	assert.Equal(t, float64(v2.InfiniteRatio), tlRatio("Inf.", 0, 0))
	assert.Equal(t, float64(v2.InfiniteRatio), tlRatio("∞", 0, 0))

	assert.Equal(t, time.UTC, tlLocation(""))
	assert.Equal(t, time.UTC, tlLocation("GMT"))
	assert.NotEqual(t, time.UTC, tlLocation("Asia/Shanghai"))
	_, offset := time.Now().In(tlLocation("GMT-5:30")).Zone()
	assert.Equal(t, -19800, offset)
	_, offset = time.Now().In(tlLocation("UTC+05:30")).Zone()
	assert.Equal(t, 19800, offset)
	assert.Equal(t, time.UTC, tlLocation("not a timezone"))

	assert.Equal(t, int64(0), tlParseTimestamp("", nil))
	assert.Equal(t, int64(0), tlParseTimestamp("bad", nil))
	assert.Equal(t, int64(1798290985), tlParseTimestamp("2026-12-26 13:16:25", nil))
	assert.Equal(t, int64(0), tlParseDateTime("", nil))
	assert.Equal(t, int64(0), tlParseDateTime("bad", nil))
	assert.Equal(t, int64(1798288920), tlParseDateTime("Saturday 26th December 2026 12:42 PM", nil))
	assert.Equal(t, int64(1798288954), tlParseDateTime("26 December 2026 12:42:34", nil))
	assert.Equal(t, int64(0), tlParseDate("", nil))
	assert.Equal(t, int64(0), tlParseDate("bad", nil))
	assert.Equal(t, int64(1686182400), tlParseDate("Thursday 8th June 2023", nil))
}
