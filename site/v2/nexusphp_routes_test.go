package v2

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/PuerkitoBio/goquery"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// routedDef 是改过路由的 NexusPHP 站点（照 HDCiTY 的写法，issue #1078）。
func routedDef() *SiteDefinition {
	return &SiteDefinition{
		ID: "routed", Name: "Routed", Schema: SchemaNexusPHP, URLs: []string{"https://routed.example/"},
		NexusRoutes: &NexusPHPRoutes{
			DetailPath: "/t-{id}", DownloadPath: "/download", SearchKeyword: "iwannaseethis",
			SearchParams: map[string]string{"notnewword": "1"}, SeedingListPath: "/getusertorrentlistajax",
		},
	}
}

func routedDriver(def *SiteDefinition) *NexusPHPDriver {
	d := NewNexusPHPDriver(NexusPHPDriverConfig{BaseURL: "https://routed.example", Cookie: "c=1"})
	d.SetSiteDefinition(def)
	return d
}

func TestNexusPHPRoutes_DetailPathAndID(t *testing.T) {
	r := routedDef().NexusRoutes
	path, params := r.DetailURLPath("69357")
	assert.Equal(t, "/t-69357", path)
	assert.Nil(t, params)

	for link, want := range map[string]string{
		"t-69265":                              "69265",
		"/t-69265":                             "69265",
		"https://routed.example/t-69265":       "69265",
		"https://routed.example/t-69265?hit=1": "69265",
		"t-abc":                                "",
		"t-":                                   "",
		"details.php?id=1":                     "",
		"/u-69265":                             "",
	} {
		assert.Equal(t, want, r.TorrentIDFromPath(link), link)
	}

	// 没写路由（或没写 DetailPath）的站点照上游的写法
	var none *NexusPHPRoutes
	path, params = none.DetailURLPath("12")
	assert.Equal(t, "/details.php", path)
	assert.Equal(t, url.Values{"id": {"12"}, "hit": {"1"}}, params)
	assert.Empty(t, none.TorrentIDFromPath("t-12"))
	assert.Empty(t, (&NexusPHPRoutes{SearchKeyword: "q"}).TorrentIDFromPath("t-12"))
}

func TestNexusPHPRoutes_Requests(t *testing.T) {
	d := routedDriver(routedDef())

	req, err := d.PrepareSearch(SearchQuery{Keyword: "Pressure 2026", Page: 2})
	require.NoError(t, err)
	assert.Equal(t, "/torrents.php", req.Path)
	assert.Equal(t, "Pressure 2026", req.Params.Get("iwannaseethis"))
	assert.Equal(t, "1", req.Params.Get("notnewword"))
	assert.Empty(t, req.Params.Get("search"))
	assert.Equal(t, "1", req.Params.Get("page"))

	req, err = d.PrepareDetail("69357")
	require.NoError(t, err)
	assert.Equal(t, "/t-69357", req.Path)
	assert.Empty(t, req.Params)
	req, err = d.PrepareDownload("69357")
	require.NoError(t, err)
	assert.Equal(t, "/t-69357", req.Path, "下载先取详情页")

	req, err = d.PrepareUserSeedingPage("12345", "seeding")
	require.NoError(t, err)
	assert.Equal(t, "/getusertorrentlistajax", req.Path)
	assert.Equal(t, url.Values{"userid": {"12345"}, "type": {"seeding"}}, req.Params)

	// 没写路由的站点不变
	plain := routedDriver(&SiteDefinition{ID: "plain", Schema: SchemaNexusPHP, URLs: []string{"https://plain.example/"}})
	req, _ = plain.PrepareSearch(SearchQuery{Keyword: "x"})
	assert.Equal(t, "x", req.Params.Get("search"))
	assert.Empty(t, req.Params.Get("notnewword"))
	req, _ = plain.PrepareDetail("5")
	assert.Equal(t, "/details.php", req.Path)
	assert.Equal(t, "5", req.Params.Get("id"))
	req, _ = plain.PrepareUserSeedingPage("1", "seeding")
	assert.Equal(t, "/getusertorrentlistajax.php", req.Path)
}

// 列表的标题链接是 t-<id>、计数格里数字前有图标字：按路由认出编号，按 CountIgnore 去掉图标再读数
func TestNexusPHPRoutes_ParseSearch(t *testing.T) {
	d := routedDriver(routedDef())
	d.Selectors = SiteSelectors{
		TableRows: "tr:has(a.torname)", Title: "a.torname", Size: "td:nth-child(3) > b",
		Seeders: "td:nth-child(4) a", Leechers: "td:nth-child(5) a", Snatched: "td:nth-child(6) a",
		CountIgnore: "i.material-icons",
	}
	page := `<html><body><a href="logout?key=x">退出</a><table><tr><td></td><td><a href="t-69265" class="torname">Demo 2026</a></td>` +
		`<td><b>4.44 GB</b></td><td><a href="t?id=69265"><i class="material-icons">arrow_upward</i><font>1,019</font></a></td>` +
		`<td><a href="t?id=69265"><i class="material-icons">arrow_downward</i>2</a></td>` +
		`<td><a href="viewsnatches?id=69265"><i class="material-icons">cloud_done</i>43</a></td></tr></table></body></html>`
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(page))
	require.NoError(t, err)
	items, err := d.ParseSearch(NexusPHPResponse{Document: doc})
	require.NoError(t, err)
	require.Len(t, items, 1)
	assert.Equal(t, "69265", items[0].ID)
	assert.Equal(t, 1019, items[0].Seeders)
	assert.Equal(t, 2, items[0].Leechers)
	assert.Equal(t, 43, items[0].Snatched)
	assert.Contains(t, page, "arrow_downward", "只在拷贝上去掉图标，页面不改")
	assert.Equal(t, 1, doc.Find("i.material-icons:contains('arrow_downward')").Length())

	// 不写 CountIgnore 时照旧读整格的文字（图标字连着数字，读不出数）
	d.Selectors.CountIgnore = ""
	items, err = d.ParseSearch(NexusPHPResponse{Document: doc})
	require.NoError(t, err)
	assert.Zero(t, items[0].Leechers)
}

// 登录表单提交到 signinhandler、带密码框的页面认成登录页；只有 signinhandler 字样或只有密码框的不算
func TestIsLoginPage_SigninHandler(t *testing.T) {
	for page, want := range map[string]bool{
		`<html><head><title>HDCiTY</title></head><body><form action="login" method="post"><select name="lang"></select></form>` +
			`<form method="post" name="llf" action="signinhandler"><input name="nftsidl1c03b"><input type="password" name="insf0urO0abl1i"></form></body></html>`: true,
		`<html><body><form action="signinhandler"><input name="q"></form></body></html>`:                                               false,
		`<html><body><a href="logout">退出</a><form action="usercp.php"><input type="password" name="oldpassword"></form></body></html>`: false,
	} {
		doc, err := goquery.NewDocumentFromReader(strings.NewReader(page))
		require.NoError(t, err)
		assert.Equal(t, want, isLoginPage(doc), page)
	}
}

func TestNexusPHPRoutes_TrackerResolve(t *testing.T) {
	def := routedDef()
	id, ok := ParseDownloadURL(def, "https://routed.example/download?id=69357&cuhash=abc")
	assert.True(t, ok)
	assert.Equal(t, "69357", id)
	id, ok = ParseTorrentPageURL(def, "https://routed.example/t-69357")
	assert.True(t, ok)
	assert.Equal(t, "69357", id)
	_, ok = ParseTorrentPageURL(def, "https://other.example/t-69357")
	assert.False(t, ok, "别的站点的地址不认")
	_, ok = ParseDownloadURL(def, "https://routed.example/download?id=abc")
	assert.False(t, ok)
	id, ok = ParseDownloadURL(def, "https://routed.example/download.php?id=7")
	assert.True(t, ok, "上游的 download.php 照样认")
	assert.Equal(t, "7", id)

	// 没写路由的 NexusPHP 站点：/download 与 /t-<id> 都不认，和以前一样
	plain := &SiteDefinition{ID: "plain", Schema: SchemaNexusPHP, URLs: []string{"https://plain.example/"}}
	_, ok = ParseDownloadURL(plain, "https://plain.example/download?id=1")
	assert.False(t, ok)
	_, ok = ParseTorrentPageURL(plain, "https://plain.example/t-1")
	assert.False(t, ok)
}

// 定义校验只看 NexusRoutes 自己的写法（这份测试定义没写选择器与用户信息，那几条错误不管）
func TestNexusPHPRoutes_Validate(t *testing.T) {
	routeErr := func(def *SiteDefinition) string {
		err := def.Validate()
		if err == nil {
			return ""
		}
		var lines []string
		for _, line := range strings.Split(err.Error(), "\n") {
			if strings.Contains(line, "NexusRoutes") {
				lines = append(lines, line)
			}
		}
		return strings.Join(lines, "\n")
	}
	assert.Empty(t, routeErr(routedDef()))
	cases := []struct {
		want   string
		mutate func(*NexusPHPRoutes)
	}{
		{"NexusRoutes.DetailPath", func(r *NexusPHPRoutes) { r.DetailPath = "/t-" }},
		{"NexusRoutes.DetailPath", func(r *NexusPHPRoutes) { r.DetailPath = "/t-{id}-{id}" }},
		{"NexusRoutes.DetailPath", func(r *NexusPHPRoutes) { r.DetailPath = "/t?id={id}" }},
		{"NexusRoutes.SeedingListPath", func(r *NexusPHPRoutes) { r.SeedingListPath = "getusertorrentlistajax" }},
		{"NexusRoutes.DownloadPath", func(r *NexusPHPRoutes) { r.DownloadPath = "/download?x=1" }},
	}
	for _, c := range cases {
		d := routedDef()
		c.mutate(d.NexusRoutes)
		assert.Contains(t, routeErr(d), c.want)
	}
	other := routedDef()
	other.Schema = SchemaGazelle
	assert.Contains(t, routeErr(other), "SchemaUnsupported")
}

// mergeSelectors：CountIgnore 照写的取；只写了 SubtitleSelector 时不沿用默认的 Subtitle（两项互不影响）
func TestMergeSelectors_CountIgnoreAndSubtitle(t *testing.T) {
	cases := []struct {
		name         string
		src          SiteSelectors
		wantSubtitle string
		wantIgnore   string
	}{
		{"only SubtitleSelector", SiteSelectors{SubtitleSelector: &FieldSelector{Selector: []string{"span"}}}, "", ""},
		{"Subtitle and SubtitleSelector", SiteSelectors{Subtitle: "span.sub", SubtitleSelector: &FieldSelector{Selector: []string{"span"}}}, "span.sub", ""},
		{"SubtitleSelector and CountIgnore", SiteSelectors{SubtitleSelector: &FieldSelector{Selector: []string{"span"}}, CountIgnore: "i"}, "", "i"},
		{"only CountIgnore", SiteSelectors{CountIgnore: "i"}, DefaultNexusPHPSelectors().Subtitle, "i"},
	}
	for _, c := range cases {
		dst := DefaultNexusPHPSelectors()
		src := c.src
		mergeSelectors(&dst, &src)
		assert.Equal(t, c.wantSubtitle, dst.Subtitle, c.name)
		assert.Equal(t, c.wantIgnore, dst.CountIgnore, c.name)
	}
}

// 改过路由的站点：同一个链接在列表、详情、RSS 里认成同一个编号（先按路由认），非数字的编号不拼进路径
func TestNexusPHPRoutes_IDConsistencyAndValidation(t *testing.T) {
	d := routedDriver(routedDef())
	d.Selectors = SiteSelectors{TableRows: "tr:has(a.torname)", Title: "a.torname"}
	page := `<html><body><a href="logout?key=x">退出</a><table><tr><td><a href="t-101?id=202" class="torname">Demo</a></td></tr></table></body></html>`
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(page))
	require.NoError(t, err)
	items, err := d.ParseSearch(NexusPHPResponse{Document: doc})
	require.NoError(t, err)
	require.Len(t, items, 1)
	assert.Equal(t, "101", items[0].ID, "按路由认，不按后面的 id=")
	id, ok := ParseTorrentPageURL(routedDef(), "https://routed.example/t-101?id=202")
	require.True(t, ok)
	assert.Equal(t, "101", id)
	assert.Equal(t, "123", routedDef().NexusRoutes.TorrentIDFromPath("https://routed.example/t-123/"), "末尾的 / 不算")
	slashed := &NexusPHPRoutes{DetailPath: "/t/{id}/"}
	p, _ := slashed.DetailURLPath("77")
	assert.Equal(t, "77", slashed.TorrentIDFromPath("https://routed.example"+p), "模板末尾带 / 时拼出来的地址认得回来")
	assert.Equal(t, "77", slashed.TorrentIDFromPath("https://routed.example/t/77"))

	for _, bad := range []string{"abc", "../../logout", "1/2", "", "12a"} {
		_, badErr := d.PrepareDetail(bad)
		assert.ErrorIs(t, badErr, ErrInvalidTorrentID, bad)
	}
	req, err := d.PrepareDetail("69357")
	require.NoError(t, err)
	assert.Equal(t, "/t-69357", req.Path)

	plain := routedDriver(&SiteDefinition{ID: "plain", Schema: SchemaNexusPHP, URLs: []string{"https://plain.example/"}})
	_, err = plain.PrepareDetail("abc")
	assert.NoError(t, err, "没写路由的站点不变")
}

// 改过路由的站点只认站点地址里写的主机（同可注册域名的别的主机不算），也不按通用规则在整页里找 download.php
// （1.7.0 发布前评审第二轮）；没写路由的站点照旧
func TestNexusPHPRoutes_SiteHostAndNoGenericFallback(t *testing.T) {
	def := routedDef()
	def.URLs = []string{"https://routed.example/", "https://mirror.shared.example/"}
	d := routedDriver(def)
	assert.True(t, d.isSiteHost("routed.example"))
	assert.True(t, d.isSiteHost("MIRROR.shared.example"))
	assert.False(t, d.isSiteHost("static.shared.example"), "同可注册域名的别的主机不算")
	assert.False(t, d.isSiteHost("shared.example"))

	plain := routedDriver(&SiteDefinition{ID: "plain", Schema: SchemaNexusPHP, URLs: []string{"https://pt.plain.example/"}})
	assert.True(t, plain.isSiteHost("dl.plain.example"), "没写路由的站点照旧认同可注册域名")

	page := `<html><body><div class="blockcontent"><a href="https://routed.example/download.php?id=9&passkey=x">别人贴的</a>` +
		`<form action="download.php?id=9"></form></div></body></html>`
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(page))
	require.NoError(t, err)
	d.Selectors.DetailDownloadLink = "div.blocktitle:contains('种子操作') + div.blockcontent a[href^='download?id=']"
	detail, err := d.ParseDetail(NexusPHPResponse{Document: doc})
	require.NoError(t, err)
	assert.Empty(t, detail.DownloadURL, "改过路由的站点不按通用规则兜底")
	plainDetail, err := plain.ParseDetail(NexusPHPResponse{Document: doc})
	require.NoError(t, err)
	assert.Contains(t, plainDetail.DownloadURL, "download.php?id=9", "没写路由的站点照旧")
}

// 改过路由的站点：站点定义的选择器选中了别的主机上的下载地址，也不去请求（报「不在站点上」）
func TestNexusPHPRoutes_RejectsForeignDownloadHost(t *testing.T) {
	var hits atomic.Int32
	foreign := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		hits.Add(1)
		_, _ = w.Write([]byte("d8:announce0:e"))
	}))
	defer foreign.Close()
	evil := strings.Replace(foreign.URL, "127.0.0.1", "localhost", 1) + "/download?id=5"
	page := `<html><body><div class="blocktitle">种子操作</div><div class="blockcontent"><a class="dl" href="` + evil + `">下载</a></div></body></html>`
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(page))
	require.NoError(t, err)
	d := routedDriver(routedDef())
	d.Selectors.DetailDownloadLink = "a.dl"
	_, err = d.ParseDownloadContext(context.Background(), NexusPHPResponse{Document: doc})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "不在站点上")
	assert.Zero(t, hits.Load(), "不请求别的主机")
}

// routedDownloadMatches 的各个分支（在 site/v2 包里测，覆盖率按包统计）：要下的编号从请求路径或页面隐藏编号认，
// 查询串严格解析，只发 id 与 cuhash，去掉 #
func TestNexusPHPRoutes_RoutedDownloadMatches(t *testing.T) {
	d := routedDriver(routedDef())
	page := func(hidden string) *goquery.Document {
		doc, err := goquery.NewDocumentFromReader(strings.NewReader(`<html><body>` + hidden + `</body></html>`))
		require.NoError(t, err)
		return doc
	}
	hidden := `<input type="hidden" name="detail_torrent_id" value="5" />`
	cases := []struct {
		name, path, hidden, link, want, errPart string
	}{
		{"按请求路径", "/t-5", "", "https://routed.example/download?id=5&cuhash=c#x", "https://routed.example/download?id=5&cuhash=c", ""},
		{"没有 cuhash", "/t-5", "", "https://routed.example/download?id=5", "https://routed.example/download?id=5", ""},
		{"路径认不出时按隐藏编号", "", hidden, "https://routed.example/download?id=5&cuhash=c", "https://routed.example/download?id=5&cuhash=c", ""},
		{"都认不出", "", "", "https://routed.example/download?id=5", "", "认不出"},
		{"地址解析不了", "/t-5", "", "http://[::1", "", "解析不了"},
		{"参数解析不了", "/t-5", "", "https://routed.example/download?id=5&cuhash=SECRET%zz", "", "参数解析不了"},
		{"编号两次", "/t-5", "", "https://routed.example/download?id=5&id=6", "", "不是要下的种子"},
		{"编号不同", "/t-5", "", "https://routed.example/download?id=6", "", "不是要下的种子"},
		{"编号里编码进了凭据（不回显）", "/t-5", "", "https://routed.example/download?id=5%26cuhash%3DSECRET", "", "不是要下的种子"},
		{"cuhash 两次", "/t-5", "", "https://routed.example/download?id=5&cuhash=a&cuhash=b", "", "多个 cuhash"},
	}
	for _, c := range cases {
		got, err := d.routedDownloadMatches(NexusPHPResponse{RequestPath: c.path, Document: page(c.hidden)}, c.link)
		if c.errPart != "" {
			require.Error(t, err, c.name)
			assert.Contains(t, err.Error(), c.errPart, c.name)
			assert.NotContains(t, err.Error(), "SECRET", c.name)
			continue
		}
		require.NoError(t, err, c.name)
		assert.Equal(t, c.want, got, c.name)
	}
}

// customDetailDownloadLink：没写选择器时为空；选中表单时取 action；改过路由的站点按它下载，地址里的编号要对得上
func TestNexusPHPRoutes_CustomDetailDownloadLinkAndDownload(t *testing.T) {
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(`<html><body><form class="dl" action="download?id=5&cuhash=c"></form></body></html>`))
	require.NoError(t, err)
	d := routedDriver(routedDef())
	assert.Empty(t, d.customDetailDownloadLink(doc), "没写选择器")
	d.Selectors.DetailDownloadLink = "a.none, form.dl"
	assert.Equal(t, "download?id=5&cuhash=c", d.customDetailDownloadLink(doc), "选中表单时取 action")

	var hits atomic.Int32
	var gotQuery string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		gotQuery = r.URL.RawQuery
		_, _ = w.Write([]byte("d8:announce4:test4:infod4:name4:teste"))
	}))
	defer srv.Close()
	def := routedDef()
	def.URLs = []string{srv.URL + "/"}
	live := NewNexusPHPDriver(NexusPHPDriverConfig{BaseURL: srv.URL, Cookie: "c=1"})
	live.SetSiteDefinition(def)
	live.Selectors.DetailDownloadLink = "form.dl"
	data, err := live.ParseDownloadContext(context.Background(), NexusPHPResponse{Document: doc, RequestPath: "/t-5"})
	require.NoError(t, err)
	assert.NotEmpty(t, data)
	assert.Equal(t, "id=5&cuhash=c", gotQuery)

	_, err = live.ParseDownloadContext(context.Background(), NexusPHPResponse{Document: doc, RequestPath: "/t-6"})
	require.Error(t, err, "要下的是 6，地址里是 5")
	assert.Equal(t, int32(1), hits.Load(), "对不上时不请求")
}

// GetTorrentDetail（改过路由的站点）：guid 是纯数字时按它取；不是时只认站点主机上的种子页，认不出就报错、不请求；
// 页面上的编号是另一个种子时不用这页
func TestNexusPHPRoutes_GetTorrentDetailIDs(t *testing.T) {
	var mu sync.Mutex
	var paths []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		paths = append(paths, r.URL.Path)
		mu.Unlock()
		id := strings.TrimPrefix(r.URL.Path, "/t-")
		if id == "8" {
			id = "9" // 这一页写的是另一个种子
		}
		_, _ = w.Write([]byte(`<html><body><a href="logout">退出</a><input type="hidden" name="torrent_name" value="Demo" />` +
			`<input type="hidden" name="detail_torrent_id" value="` + id + `" /></body></html>`))
	}))
	defer srv.Close()
	def := routedDef()
	def.URLs = []string{srv.URL + "/"}
	def.DetailParser = &DetailParserConfig{TitleSelector: "input[name='torrent_name']", IDSelector: "input[name='detail_torrent_id']"}
	d := NewNexusPHPDriver(NexusPHPDriverConfig{BaseURL: srv.URL, Cookie: "c=1"})
	d.SetSiteDefinition(def)

	item, err := d.GetTorrentDetail(context.Background(), "7", srv.URL+"/t-3", "")
	require.NoError(t, err)
	assert.Equal(t, "7", item.ID, "纯数字 guid 优先")
	assert.Equal(t, srv.URL+"/t-7", item.URL, "详情页地址按核对过的编号拼")
	item, err = d.GetTorrentDetail(context.Background(), "0123456789abcdef0123456789abcdef01234567", srv.URL+"/t-3?id=4", "")
	require.NoError(t, err)
	assert.Equal(t, "3", item.ID, "站点主机上的种子页")
	_, err = d.GetTorrentDetail(context.Background(), "0123456789abcdef0123456789abcdef01234567", "https://elsewhere.invalid/t-3", "")
	require.ErrorIs(t, err, ErrInvalidTorrentID)
	_, err = d.GetTorrentDetail(context.Background(), "8", "", "")
	require.ErrorIs(t, err, ErrTorrentDetailUnavailable, "页面写着 9")
	mu.Lock()
	defer mu.Unlock()
	assert.Equal(t, []string{"/t-7", "/t-3", "/t-8"}, paths, "认不出编号时不请求")
}
