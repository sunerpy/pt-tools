package definitions

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/sunerpy/pt-tools/internal/sitelogin"
	v2 "github.com/sunerpy/pt-tools/site/v2"
)

func init() {
	RegisterFixtureSuite(FixtureSuite{
		SiteID:   "hdcity",
		Search:   testHDCitySearch,
		Detail:   testHDCityDetail,
		UserInfo: testHDCityUserInfo,
	})
}

// --- Fixtures ---
//
// 结构照 issue #1078 报告人 2026-12-28 采集的页面（表格样式的种子列表、简体界面），标题、编号、用户名、流量、cuhash 都换成了
// 虚构值；DirectLink 通行证链接、IP、邮箱、其他用户都没有带进来。

// 页面底栏（每页都有）：用户名后面是等级，分享率、上传、下载前面是 material-icons 图标字
const hdcityBottomNav = `<div id="bottomnav"><div class="button-group" style="float:left;"><a class="button button-raised button-tiny" href="userdetails"><img src="//static.leniter.org/pic/default_avatar.jpg" style="width:14px;height:14px;"> <strong>fixture_user</strong>[权天使]&nbsp;&nbsp;<i class="material-icons" title="分享率：">assessment</i> 3.205 <i class="material-icons" title="上传量：">arrow_upward</i>1.250 TB <i class="material-icons" title="下载量：">arrow_downward</i>400.00 GB <i class="material-icons" title="当前活动：">play_arrow</i><span title="当前做种" style="color:green;">2</span>/<span title="当前下载" style="color:red;">1</span></a><a href="sign" class="button button-raised button-tiny button-glow button-primary"><i class="material-icons Azure">assignment_turned_in</i>签到</a><a href="mybonus" class="button button-raised button-tiny lentip"><i class="material-icons DarkOrange1">flare</i>12346<span class="lentip bbb">魅力值 </span></a><a href="logout?key=fixture" class="button button-raised button-tiny">退出</a></div></div>`

func hdcityPage(title, body string) string {
	return `<!DOCTYPE html><html><head><meta charset="utf-8"><title>` + title + ` - HDCiTY</title></head><body>` + hdcityBottomNav + body + `</body></html>`
}

// hdcityRow 是列表上的一个种子：每个种子单独一个 div.text 里的表格，八格依次是分类、标题、大小（带优惠）、做种、下载、完成、空、发布时间。
// 计数为 0 时那一格只有 <nobr>&nbsp;</nobr>
func hdcityRow(cat, catName, id, title, subtitle, size, promo, seeders, leechers, snatched, at string) string {
	count := func(n, href, icon, color, tip string) string {
		if n == "" {
			return `<td width="40"><nobr>&nbsp;</nobr></td>`
		}
		return `<td width="40"><nobr><a href="` + href + `" title="` + tip + `"><i class="material-icons ` + color + `">` + icon + `</i>` + n + `</a></nobr></td>`
	}
	return `<div class="text"><table border="0" cellspacing="0" cellpadding="4" style="line-height:26px;"><tr valign="middle">` +
		`<td width="1%"><a href="?cat=` + cat + `" title="` + catName + `"><img src="//static.leniter.org/pic/category/hct/citystyle/movie.png" alt="` + catName + `" /></a></td>` +
		`<td><i class="material-icons Firebrick" title="置顶">pin_drop</i>  <a href="t-` + id + `" class="torname  altlink"><strong>` + title + `</strong></a>&nbsp;&nbsp;<i class="material-icons CornflowerBlue" title="该资源的影视文件内嵌软字幕">subtitles</i><br />&nbsp;` +
		`<a href="download?id=` + id + `&cuhash=fixture0cuhash" target="_blank"><i class="material-icons CornflowerBlue" title="下载本种">cloud_download</i></a>&nbsp;&nbsp;` +
		`<a href="upload?citeid=` + id + `"><i class="material-icons CornflowerBlue" title="引用发布">format_quote</i></a>&nbsp;&nbsp;` +
		`<span class="red">` + subtitle + `</span>&nbsp;&nbsp;&nbsp;<span style="color:#999">导演: 示例导演 | 主演: 示例演员</span><!--na--></td>` +
		`<td width="80" align="right"><b>` + size + `</b><br /> [` + promo + `]</td>` +
		count(seeders, "t?id="+id+"&dllist=1#seeders", "arrow_upward", "ForestGreen", "种子数") +
		count(leechers, "t?id="+id+"&dllist=1#leechers", "arrow_downward", "RoyalBlue2", "下载数") +
		count(snatched, "viewsnatches?id="+id, "cloud_done", "Orchid4", "完成数") +
		`<td width="40"><nobr>&nbsp;</nobr></td><td width="40" align="center">` + at + `</td></tr></table></div>`
}

// 种子列表：50% 带相对的剩余时间、免费没有时限、2X 免费、没有优惠的 [100%]（做种数带千分位）
var hdcitySearchFixture = hdcityPage("种子", `<form method="get" name="searchbox" action="?"><input name="iwannaseethis" value="" /></form>`+
	hdcityRow("401", "Movies/电影", "300265", "Demo Pressure 2026 BluRay 1080p x264 AC3-DEMO", "示例高压 / 演示片名", "4.44 GB",
		`<font class="halfdown" title="50% 剩余时间：12月2天">50%</font>`, "19", "2", "43", "2026-12-25 17:19:36")+
	hdcityRow("402", "Series/剧集", "300224", "Demo Fame S01 2026 WEB-DL 720p x264 aac-DEMO", "示例成名 全14集", "2.51 GB",
		`<font class="free" title="">免费</font>`, "10", "", "58", "2026-12-24 17:26:36")+
	hdcityRow("401", "Movies/电影", "300219", "Demo Dino Movie 2026 BluRay 1080p x264 AC3-DEMO", "示例恐龙岛", "5.76 GB",
		`<font class="twoupfree" title="">2X免费</font>`, "10", "", "25", "2026-12-24 16:53:51")+
	hdcityRow("401", "Movies/电影", "300210", "Demo Classic 1999 BluRay 1080p x264 DTS-DEMO", "示例经典", "12.30 GB",
		`100%`, "1,019", "", "", "2026-12-20 09:00:00"))

// 详情页 /t-<id>：标题与编号在「字幕」一块的隐藏 input 里，大小在「基本信息」，下载链接在「种子操作」（[100%] 是没有优惠）
var hdcityDetailFixture = hdcityPage("种子详情", `<div class="block"><div class="blocktitle"><span style="font-size:1.3em;">Demo Employee 2006 1080p WEB-DL x264 DDP 5.1-DEMO</span></div>`+
	`<div class="blockcontent"><strong><span class="red" style="font-size:1.2em;">示例雇员 | 导演: 示例导演</span></strong></div></div>`+
	`<div id="tdcontainer" style="width:100%;"><div class="block"><div class="blocktitle">基本信息</div><div class="blockcontent"><i class="material-icons CornflowerBlue" title="体积">sd_storage</i>6.17 GB&nbsp;&nbsp;<i class="material-icons CornflowerBlue" title="类型">confirmation_number</i>Movies/电影&nbsp;&nbsp;<i class="material-icons CornflowerBlue" title="分辨率">ondemand_video</i><a href="/pt?standard=1">1080p</a></div></div>`+
	`<div class="block"><div class="blocktitle" "="">种子操作  [100%]</div><div class="blockcontent">这不是下载站，<b>请禁用迅雷等国产软件</b>。&nbsp;&nbsp;<a href="https://www.qbittorrent.org/download.php" target="_blank" class="faqlink">qBittorrent</a><br>`+
	`<a title="" class="button button-raised button-pill button-royal button-tiny" href="download?id=300357&amp;cuhash=fixture0cuhash">下载种子</a></div></div>`+
	`<div class="block"><div class="blocktitle"><form method="post" action="subtitles">字幕&nbsp;&nbsp;<input type="hidden" name="torrent_name" value="Demo Employee 2006 1080p WEB-DL x264 DDP 5.1-DEMO" /><input type="hidden" name="detail_torrent_id" value="300357" /></form></div><div class="blockcontent"><em>该种子暂无字幕</em></div></div>`+
	`<div class="block"><div class="blocktitle">简介</div><div class="blockcontent"><a href="https://www.imdb.com/title/tt0424993/">IMDb</a> <a href="https://movie.douban.com/subject/1860741/">豆瓣</a></div></div></div>`)

// 自己的个人页 /userdetails：一项一个 div.text，名字和值之间是 &nbsp;&nbsp;；IP 换成了示例地址
var hdcityUserdetailsFixture = hdcityPage("用户详情", `<div class="text"><b>ID</b>&nbsp;&nbsp;90001</div>`+
	`<div class="text"><b>加入日期</b>&nbsp;&nbsp;2025-03-02 08:30:00 (1年9月前)&nbsp;&nbsp;&nbsp;[<a href="https://www.ip138.com/iplookup.asp?action=2&amp;ip=192.0.2.10" target="_blank">192.0.2.10</a>]</div>`+
	`<div class="text"><b>最近动向</b>&nbsp;&nbsp;2026-12-28 13:32:57 (1分前)</div>`+
	`<div class="text"><b>邀请</b>&nbsp;&nbsp;<a href="invite?id=90001">没有邀请</a></div>`+
	`<div class="text"><div style="float:left;padding-right:10px;"><b>PT客户端</b></div></div>`+
	`<div class="text"><strong>上传量</strong>: 1.250 TB&nbsp;&nbsp;&nbsp;&nbsp;<strong>下载量</strong>: 400.00 GB&nbsp;&nbsp;&nbsp;&nbsp;</div>`+
	`<div class="text"><strong>做种时间</strong>: 121:00&nbsp;&nbsp;&nbsp;&nbsp;<strong>下载时间</strong>: 2:00&nbsp;&nbsp;&nbsp;&nbsp;</div>`+
	`<div class="text"><b>种子评论</b>&nbsp;&nbsp;0</div>`+
	`<div class="text"><b>魅力值</b> &nbsp;&nbsp;12345.6</div>`)

// 魅力值页 mybonus.php：说明时魔的那句话（这一页没有「合计」表格）
var hdcityBonusFixture = hdcityPage("魅力值", `<table width="100%"><tr><td class="text" align="left"><h1>做种每小时将得到如下的魅力值</h1>`+
	`<div align="center">你当前每小时能获取56.789个魅力值 (A = 1234.5)</div></td></tr></table>`)

// 做种列表 getusertorrentlistajax?userid=&type=seeding：开头「<b>2</b>条记录」，大小一格是「102.45<br>GB」
const hdcitySeedingFixture = `<b>2</b>条记录<br /><table border="1" cellspacing="0" cellpadding="5" width="800"><tr><td class="colhead" style="padding: 0px">类型</td><td class="colhead" align="center">标题</td><td class="colhead" align="center"><img class="size" src="pic/trans.gif" alt="size" title="大小" /></td><td class="colhead" align="center"><img class="seeders" src="pic/trans.gif" alt="seeders" title="种子数" /></td><td class="colhead" align="center"><img class="leechers" src="pic/trans.gif" alt="leechers" title="下载数" /></td><td class="colhead" align="center">上传</td><td class="colhead" align="center">下载</td><td class="colhead" align="center">分享率</td></tr>
<tr><td class="rowfollow nowrap" valign="middle" style='padding: 0px'><a href="torrents.php?allsec=1&amp;cat=402" title="Series/剧集"><img src="//static.leniter.org/pic/category/hct/citystyle/drama.png" alt="Series/剧集"></a></td><td class="rowfollow" width="100%" align="left"><a href="t-300853" title="Demo Ship S01 2014 1080p BluRay x265-DEMO"><b>Demo Ship S01 2014 1080p BluRay x265-DEMO</b></a><br />示例舰</td><td class="rowfollow" align="center">102.45<br>GB</td><td class="rowfollow" align="center">13</td><td class="rowfollow" align="center">1</td><td class="rowfollow" align="center">0.00<br>KB</td><td class="rowfollow" align="center">0.00<br>KB</td><td class="rowfollow" align="center">---</td></tr>
<tr><td class="rowfollow nowrap" valign="middle" style='padding: 0px'><a href="torrents.php?allsec=1&amp;cat=401" title="Movies/电影"><img src="//static.leniter.org/pic/category/hct/citystyle/movie.png" alt="Movies/电影"></a></td><td class="rowfollow" width="100%" align="left"><a href="t-300384" title="Demo Portrait 2020 1080p BluRay x264-DEMO"><b>Demo Portrait 2020 1080p BluRay x264-DEMO</b></a><br />示例肖像</td><td class="rowfollow" align="center">8.50<br>GB</td><td class="rowfollow" align="center">5</td><td class="rowfollow" align="center">0</td><td class="rowfollow" align="center">1.20<br>GB</td><td class="rowfollow" align="center">0.00<br>KB</td><td class="rowfollow" align="center">Inf.</td></tr>
</table>`

// 签到页 /sign 已经签过时的回执；下面一行也写着「本次签到获得」
var hdcitySignedFixture = hdcityPage("城市签到", `<div class="fh5co-page-title"><div class="container"><div class="row"><div class="col-md-12"><h1><span class="colored">今天已经签过到~</span> </h1><p>本次签到获得魅力10</p></div></div></div></div><div id="best-deal"><p>今日签到名单（最多显示三十人）</p></div>`)

// Cookie 失效时跳到的 /login：语言选择表单 + 提交到 signinhandler 的登录表单（字段名是随机的），标题只写站名
const hdcityLoginFixture = `<!DOCTYPE html><html><head><title>HDCiTY</title></head><body><form action="login" method="post"><select name="sitelanguage"><option value="25">简体中文</option></select></form>` +
	`<form method="post" name="llf" action="signinhandler"><input type="text" name="fx0user0field" /><input type="password" name="fx0pass0field" /><input type="submit" value="登录" /></form></body></html>`

const hdcityTorrentFile = "d8:announce35:https://tracker.example.invalid/annc4:infod6:lengthi1e4:name4:demo12:piece lengthi16384e6:pieces20:aaaaaaaaaaaaaaaaaaaaee"

// --- Helpers ---

func getHDCityDef(t *testing.T) *v2.SiteDefinition {
	t.Helper()
	def, ok := v2.GetDefinitionRegistry().Get("hdcity")
	require.True(t, ok, "hdcity definition not found")
	return def
}

// hdcityServer 按路径回固定的页面，记下每个路径收到的查询串。
type hdcityServer struct {
	*httptest.Server
	mu      sync.Mutex
	queries map[string][]string
}

func newHDCityServer(t *testing.T, pages map[string]string) *hdcityServer {
	t.Helper()
	for name, page := range pages {
		RequireNoSecrets(t, name, page)
	}
	hs := &hdcityServer{queries: map[string][]string{}}
	hs.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, ok := pages[r.URL.Path]
		if !ok {
			http.NotFound(w, r)
			return
		}
		hs.mu.Lock()
		hs.queries[r.URL.Path] = append(hs.queries[r.URL.Path], r.URL.RawQuery)
		hs.mu.Unlock()
		if strings.HasPrefix(body, "d8:") {
			w.Header().Set("Content-Type", "application/x-bittorrent")
		} else {
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
		}
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(hs.Close)
	return hs
}

func (hs *hdcityServer) query(path string) []string {
	hs.mu.Lock()
	defer hs.mu.Unlock()
	return append([]string(nil), hs.queries[path]...)
}

// site 是和生产上一样由 SiteFactory 建的站点实例（定义里的选择器并进默认值），只是地址换成测试服务器
func (hs *hdcityServer) site(t *testing.T) v2.Site {
	t.Helper()
	site, err := v2.NewSiteFactory(nil).CreateSite(v2.SiteConfig{
		ID: "hdcity", BaseURL: hs.URL, Options: json.RawMessage(`{"cookie":"c_secure_pass=demo"}`), RateLimit: 100, RateBurst: 10,
	})
	require.NoError(t, err)
	return site
}

// --- Suite ---

func testHDCitySearch(t *testing.T) {
	hs := newHDCityServer(t, map[string]string{"/torrents.php": hdcitySearchFixture})
	items, err := hs.site(t).Search(context.Background(), v2.SearchQuery{Keyword: "Demo Pressure"})
	require.NoError(t, err)

	q := hs.query("/torrents.php")
	require.Len(t, q, 1)
	assert.Contains(t, q[0], "iwannaseethis=Demo+Pressure", "关键字参数是 iwannaseethis，不是 search")
	assert.Contains(t, q[0], "notnewword=1", "关键字不记进站点的热门搜索")

	require.Len(t, items, 4)
	cst := v2.CSTLocation
	first := items[0]
	assert.Equal(t, "300265", first.ID, "标题链接是 t-<id>")
	assert.Equal(t, "Demo Pressure 2026 BluRay 1080p x264 AC3-DEMO", first.Title)
	assert.Equal(t, "示例高压 / 演示片名", first.Subtitle, "副标题不带后面的导演、主演")
	assert.InDelta(t, 4.44*(1<<30), float64(first.SizeBytes), 1)
	assert.Equal(t, 19, first.Seeders)
	assert.Equal(t, 2, first.Leechers, "去掉 arrow_downward 图标字再读数")
	assert.Equal(t, 43, first.Snatched)
	assert.Equal(t, v2.DiscountPercent50, first.DiscountLevel)
	assert.True(t, first.DiscountEndTime.IsZero(), "「剩余时间：12月2天」是相对时长，不当成结束时间")
	assert.Equal(t, "Movies/电影", first.Category)
	assert.Equal(t, time.Date(2026, 12, 25, 17, 19, 36, 0, cst).Unix(), first.UploadedAt)
	assert.Equal(t, "/api/site/hdcity/torrent/300265/download", first.DownloadURL)
	assert.False(t, first.HasHR)

	assert.Equal(t, v2.DiscountFree, items[1].DiscountLevel)
	assert.True(t, items[1].DiscountEndTime.IsZero(), "免费不写时限：结束时间未知")
	assert.Zero(t, items[1].Leechers, "下载数为 0 时那一格是空的")
	assert.Equal(t, v2.Discount2xFree, items[2].DiscountLevel)
	assert.Equal(t, v2.DiscountNone, items[3].DiscountLevel, "[100%] 是没有优惠")
	assert.Equal(t, 1019, items[3].Seeders)
	assert.Zero(t, items[3].Snatched)
}

func testHDCityDetail(t *testing.T) {
	def := getHDCityDef(t)
	doc := FixtureDoc(t, "hdcity_detail", hdcityDetailFixture)
	info := v2.NewNexusPHPParserFromDefinition(def).ParseAll(doc.Selection)
	assert.Equal(t, "300357", info.TorrentID)
	assert.Equal(t, "Demo Employee 2006 1080p WEB-DL x264 DDP 5.1-DEMO", info.Title)
	assert.InDelta(t, 6.17*1024, info.SizeMB, 0.01)
	assert.Equal(t, v2.DiscountNone, info.DiscountLevel)
	assert.False(t, info.HasHR)
	assert.Equal(t, "tt0424993", info.IMDbID)
	assert.Equal(t, "1860741", info.DoubanID)

	// 走站点实例：详情页按 /t-<id> 取
	hs := newHDCityServer(t, map[string]string{"/t-300357": hdcityDetailFixture})
	fetcher, ok := hs.site(t).(v2.DetailFetcherProvider)
	require.True(t, ok)
	item, err := fetcher.GetDetailFetcher().GetTorrentDetail(context.Background(), "300357", "https://hdcity.city/t-300357", "")
	require.NoError(t, err)
	assert.Equal(t, "300357", item.ID)
	assert.Equal(t, []string{""}, hs.query("/t-300357"))

	// RSS 整理过的 guid（纯数字）和 <link> 对不上时按 guid 取：记录、资格、下载用同一个编号
	hs2 := newHDCityServer(t, map[string]string{"/t-300357": hdcityDetailFixture})
	fetcher2, ok := hs2.site(t).(v2.DetailFetcherProvider)
	require.True(t, ok)
	_, err = fetcher2.GetDetailFetcher().GetTorrentDetail(context.Background(), "300357", "https://hdcity.city/t-111", "")
	require.NoError(t, err)
	assert.Len(t, hs2.query("/t-300357"), 1, "按 guid 取，不按 <link> 的 111")
}

func testHDCityUserInfo(t *testing.T) {
	def := getHDCityDef(t)
	driver := newTestNexusPHPDriver(def)
	pages := []struct {
		name    string
		fixture string
		want    map[string]string
	}{
		{"userdetails", hdcityUserdetailsFixture, map[string]string{
			"id":           "90001",
			"name":         "fixture_user",
			"levelName":    "权天使",
			"uploaded":     "1374389534720", // 1.250 TB
			"downloaded":   "429496729600",  // 400.00 GB
			"ratio":        "3.205",
			"bonus":        "12345.6",
			"seeding":      "2",
			"leeching":     "1",
			"joinTime":     "1740875400", // 2025-03-02 08:30:00 +0800
			"lastAccessAt": "1798435977", // 2026-12-28 13:32:57 +0800（最近动向）
		}},
		{"mybonus", hdcityBonusFixture, map[string]string{"bonusPerHour": "56.789"}},
	}
	for _, page := range pages {
		t.Run(page.name, func(t *testing.T) {
			doc := FixtureDoc(t, "hdcity_"+page.name, page.fixture)
			for field, want := range page.want {
				sel, ok := def.UserInfo.Selectors[field]
				require.True(t, ok, "selector %q missing", field)
				assert.Equal(t, want, driver.ExtractFieldValuePublic(doc, sel), "field %q", field)
			}
		})
	}
}

// --- Standalone Tests ---

// 走 GetUserInfo 全流程：个人页 /userdetails（不带编号，首页上没有自己的编号）取 ID、流量、等级与时间，魅力值页取时魔，
// 做种列表 getusertorrentlistajax（不带 .php）按 ID 取做种体积
func TestHDCity_GetUserInfo(t *testing.T) {
	def := getHDCityDef(t)
	hs := newHDCityServer(t, map[string]string{
		"/userdetails":            hdcityUserdetailsFixture,
		"/mybonus.php":            hdcityBonusFixture,
		"/getusertorrentlistajax": hdcitySeedingFixture,
	})
	info, err := hs.site(t).GetUserInfo(context.Background())
	require.NoError(t, err)

	assert.Equal(t, []string{""}, hs.query("/userdetails"))
	assert.Equal(t, []string{""}, hs.query("/mybonus.php"))
	assert.Equal(t, []string{"type=seeding&userid=90001"}, hs.query("/getusertorrentlistajax"))

	gib, tib := float64(1<<30), float64(1<<40)
	cst := v2.CSTLocation
	assert.Equal(t, "90001", info.UserID)
	assert.Equal(t, "fixture_user", info.Username)
	assert.Equal(t, "权天使", info.LevelName)
	assert.Equal(t, int64(1.25*tib), info.Uploaded)
	assert.Equal(t, int64(400*gib), info.Downloaded)
	assert.InDelta(t, 3.205, info.Ratio, 1e-9)
	assert.InDelta(t, 12345.6, info.Bonus, 1e-6)
	assert.InDelta(t, 56.789, info.BonusPerHour, 1e-9)
	assert.Equal(t, 2, info.Seeding)
	assert.Equal(t, 1, info.Leeching)
	assert.InDelta(t, 102.45*gib+8.5*gib, float64(info.SeederSize), 1024)
	assert.Equal(t, time.Date(2025, 3, 2, 8, 30, 0, 0, cst).Unix(), info.JoinDate)
	assert.Equal(t, time.Date(2026, 12, 28, 13, 32, 57, 0, cst).Unix(), info.LastAccess)
	assert.Equal(t, 3, v2.GuessUserLevelID(&info, def.LevelRequirements))

	// 保号探测：按个人页「最近动向」记最近访问
	clock := sitelogin.NewFakeClock(time.Date(2026, 12, 28, 6, 0, 0, 0, time.UTC))
	probe := sitelogin.ClassifyUserInfo(def, info, nil, clock)
	require.Equal(t, sitelogin.OK, probe.Status, probe.Diagnostic)
	require.NotNil(t, probe.LastAccessAt)
	assert.Equal(t, info.LastAccess, probe.LastAccessAt.Unix())
}

// 下载数是 0、分享率写「---」时：分享率取不到，按上传与下载量算（下载量是 0 时就是 0）
func TestHDCity_RatioDashes(t *testing.T) {
	def := getHDCityDef(t)
	page := strings.Replace(hdcityUserdetailsFixture, `assessment</i> 3.205 `, `assessment</i> --- `, 1)
	require.NotEqual(t, hdcityUserdetailsFixture, page)
	doc := FixtureDoc(t, "hdcity_userdetails_dashes", page)
	got := newTestNexusPHPDriver(def).ExtractFieldValuePublic(doc, def.UserInfo.Selectors["ratio"])
	assert.Contains(t, []string{"", "0"}, got)
}

// Cookie 失效：跳到 /login（表单提交到 signinhandler）。取用户信息报会话过期，不当成取到了空的用户信息
func TestHDCity_GetUserInfoLoginPage(t *testing.T) {
	hs := newHDCityServer(t, map[string]string{"/userdetails": hdcityLoginFixture, "/mybonus.php": hdcityLoginFixture})
	_, err := hs.site(t).GetUserInfo(context.Background())
	require.Error(t, err)
	assert.ErrorIs(t, err, v2.ErrSessionExpired)
}

// 按编号下载：先取详情页 /t-<id>，再按页面上的 download?id=&cuhash= 带着 Cookie 下载；不按 qBittorrent 官网的 download.php 链接下
func TestHDCity_Download(t *testing.T) {
	hs := newHDCityServer(t, map[string]string{"/t-300357": hdcityDetailFixture, "/download": hdcityTorrentFile})
	data, err := hs.site(t).Download(context.Background(), "300357")
	require.NoError(t, err)
	assert.Equal(t, hdcityTorrentFile, string(data))
	assert.Equal(t, []string{"id=300357&cuhash=fixture0cuhash"}, hs.query("/download"))
}

// 下载地址（qB 兼容入口、MCP、助手按它认）与种子页地址（RSS 的链接按它认）认得出是 HDCiTY 的哪个种子
func TestHDCity_TrackerResolve(t *testing.T) {
	def := getHDCityDef(t)
	for raw, want := range map[string]string{
		"https://hdcity.city/download?id=300357&cuhash=abc":     "300357",
		"https://hdcity.leniter.org/download?id=300357&cuhash=": "300357",
		"https://hdcity.city/t-300357":                          "300357",
	} {
		id, ok := v2.ParseTorrentPageURL(def, raw)
		assert.True(t, ok, raw)
		assert.Equal(t, want, id, raw)
	}
	_, ok := v2.ParseTorrentPageURL(def, "https://hdcity.city/t-abc")
	assert.False(t, ok)
}

// 签到：GET /sign。已经签过的回执也写着「本次签到获得魅力10」，要认成今日已签，不能当成签到成功；不是签到页的不认
func TestHDCity_Attendance(t *testing.T) {
	cases := []struct {
		name string
		page string
		want v2.AttendStatus
		err  error
	}{
		{"already", hdcitySignedFixture, v2.AttendAlready, nil},
		{"signed", hdcityPage("城市签到", `<h1><span class="colored">签到成功~</span></h1><p>本次签到获得魅力10</p>`), v2.AttendSigned, nil},
		{"other page", hdcityPage("首页", `<h2>最新公告</h2>`), "", v2.ErrAttendanceUnrecognized},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var method string
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				method = r.Method
				assert.Equal(t, "/sign", r.URL.Path)
				w.Header().Set("Content-Type", "text/html; charset=utf-8")
				_, _ = w.Write([]byte(tc.page))
			}))
			defer srv.Close()
			d := v2.NewNexusPHPDriver(v2.NexusPHPDriverConfig{BaseURL: srv.URL, Cookie: "c_secure_uid=1"})
			d.SetSiteDefinition(getHDCityDef(t))
			res, err := d.Attend(context.Background())
			if tc.err != nil {
				require.ErrorIs(t, err, tc.err)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tc.want, res.Status)
			assert.Equal(t, http.MethodGet, method)
		})
	}
}

// 带 class 的副标题 span 是空的时候，中文名写在后面只带 style 的灰色 span 里（真实列表 50 行里有 3 行）：取灰色的
func TestHDCity_SubtitleFallback(t *testing.T) {
	row := hdcityRow("401", "Movies/电影", "300932", "Demo Heart 2010 1080p WEB-DL x264-DEMO", "", "3.20 GB", `100%`, "5", "", "9", "2026-12-21 10:00:00")
	row = strings.Replace(row, `导演: 示例导演 | 主演: 示例演员`, `示例赤子|2010|中国大陆`, 1)
	hs := newHDCityServer(t, map[string]string{"/torrents.php": hdcityPage("种子", row)})
	items, err := hs.site(t).Search(context.Background(), v2.SearchQuery{})
	require.NoError(t, err)
	require.Len(t, items, 1)
	assert.Equal(t, "示例赤子|2010|中国大陆", items[0].Subtitle)
}

// 详情页有优惠时的写法没有样本：按列表的写法（「[<font class="free">免费</font>]」）推测，写在「种子操作」那个标题里。
// 认得出时是免费（结束时间未知），认不出的 [100%] 是没有优惠
func TestHDCity_DetailPromotionInferred(t *testing.T) {
	def := getHDCityDef(t)
	page := strings.Replace(hdcityDetailFixture, `种子操作  [100%]`, `种子操作  [<font class="free" title="">免费</font>]`, 1)
	require.NotEqual(t, hdcityDetailFixture, page)
	info := v2.NewNexusPHPParserFromDefinition(def).ParseAll(FixtureDoc(t, "hdcity_detail_free", page).Selection)
	assert.Equal(t, v2.DiscountFree, info.DiscountLevel)
	assert.True(t, info.DiscountEnd.IsZero(), "没有写结束时间：结束时间未知")
}

func TestHDCity_NoHR(t *testing.T) {
	def := getHDCityDef(t)
	assert.False(t, def.HREnabled)
	assert.Zero(t, def.HRSeedTimeHours)
}

func TestHDCity_Fixtures_NoSecrets(t *testing.T) {
	for name, data := range map[string]string{
		"search": hdcitySearchFixture, "detail": hdcityDetailFixture, "userdetails": hdcityUserdetailsFixture,
		"bonus": hdcityBonusFixture, "seeding": hdcitySeedingFixture, "signed": hdcitySignedFixture, "login": hdcityLoginFixture,
	} {
		RequireNoSecrets(t, name, data)
		assert.NotContains(t, data, "dl.php?k=", "%s 不带 DirectLink 通行证链接", name)
	}
}

// 详情页上别人贴的下载链接（简介、评论）：按「种子操作」里的按钮下载，不请求别的主机；页面上只有别处的链接时报错、
// 也不去请求（1.7.0 发布前评审：通用规则会先在整页里找 download.php?id=，HDCiTY 的按钮是 download?id=）
func TestHDCity_DownloadIgnoresForeignLinks(t *testing.T) {
	var foreignHits int
	var mu sync.Mutex
	foreign := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		mu.Lock()
		foreignHits++
		mu.Unlock()
		w.Header().Set("Content-Type", "application/x-bittorrent")
		_, _ = w.Write([]byte(hdcityTorrentFile))
	}))
	defer foreign.Close()
	// 站点的测试服务器在 127.0.0.1 上；别的主机用 localhost（主机名不同才认得出不是站点）
	evil := strings.Replace(foreign.URL, "127.0.0.1", "localhost", 1) + "/download.php?id=1"
	planted := `<div class="block"><div class="blocktitle">简介</div><div class="blockcontent"><a class="faqlink" href="` + evil + `">点这里下载</a></div></div>`

	withBoth := strings.Replace(hdcityDetailFixture, `<div id="tdcontainer"`, planted+`<div id="tdcontainer"`, 1)
	require.NotEqual(t, hdcityDetailFixture, withBoth)
	hs := newHDCityServer(t, map[string]string{"/t-300357": withBoth, "/download": hdcityTorrentFile})
	data, err := hs.site(t).Download(context.Background(), "300357")
	require.NoError(t, err)
	assert.Equal(t, hdcityTorrentFile, string(data))
	assert.Equal(t, []string{"id=300357&cuhash=fixture0cuhash"}, hs.query("/download"))

	onlyForeign := strings.Replace(withBoth, `href="download?id=300357&amp;cuhash=fixture0cuhash"`, `href="#"`, 1)
	require.NotEqual(t, withBoth, onlyForeign)
	hs2 := newHDCityServer(t, map[string]string{"/t-300357": onlyForeign})
	_, err = hs2.site(t).Download(context.Background(), "300357")
	require.Error(t, err)
	// 按钮不在时不按通用规则在整页里找，简介里的链接根本不会被选中（选中了也会因为不在站点上被拒，见 site/v2 的路由测试）
	assert.Contains(t, err.Error(), "no download URL")

	mu.Lock()
	defer mu.Unlock()
	assert.Zero(t, foreignHits, "不请求别的主机")
}

// 「种子操作」按钮的编号和这一页的种子对不上时不下载；按钮不在、只有简介里同站的 download?id=（可能是另一个种子）时
// 也不拿它兜底（1.7.0 发布前评审第二轮）
func TestHDCity_DownloadRejectsOtherTorrentLinks(t *testing.T) {
	button := `href="download?id=300357&amp;cuhash=fixture0cuhash"`
	mismatched := strings.Replace(hdcityDetailFixture, button, `href="download?id=999&amp;cuhash=fixture0cuhash"`, 1)
	require.NotEqual(t, hdcityDetailFixture, mismatched)
	hs := newHDCityServer(t, map[string]string{"/t-300357": mismatched, "/download": hdcityTorrentFile})
	_, err := hs.site(t).Download(context.Background(), "300357")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "不是要下的种子")
	assert.Empty(t, hs.query("/download"), "不去下载别的种子")

	// 按要下的编号（请求的 /t-<id>）核对，不只看页面隐藏的编号：隐藏编号缺了、或者也写成别的种子，都不下
	hidden := `<input type="hidden" name="detail_torrent_id" value="300357" />`
	require.Contains(t, mismatched, hidden)
	for name, page := range map[string]string{
		"隐藏编号缺了":         strings.Replace(mismatched, hidden, "", 1),
		"隐藏编号也是别的种子":     strings.Replace(mismatched, hidden, `<input type="hidden" name="detail_torrent_id" value="999" />`, 1),
		"编号写两次（站点取最后一个）": strings.Replace(hdcityDetailFixture, button, `href="download?id=300357&amp;id=999&amp;cuhash=fixture0cuhash"`, 1),
		"第一个编号空着":        strings.Replace(hdcityDetailFixture, button, `href="download?id=&amp;id=999&amp;cuhash=fixture0cuhash"`, 1),
	} {
		hsx := newHDCityServer(t, map[string]string{"/t-300357": page, "/download": hdcityTorrentFile})
		_, dlErr := hsx.site(t).Download(context.Background(), "300357")
		require.Error(t, dlErr, name)
		assert.Contains(t, dlErr.Error(), "不是要下的种子", name)
		assert.Empty(t, hsx.query("/download"), name)
	}
	// 按钮的地址里没有编号：选择器只认 download?id=，选不到就是没有下载地址，也不请求
	noID := strings.Replace(hdcityDetailFixture, button, `href="download?cuhash=fixture0cuhash"`, 1)
	hsn := newHDCityServer(t, map[string]string{"/t-300357": noID, "/download": hdcityTorrentFile})
	_, err = hsn.site(t).Download(context.Background(), "300357")
	require.Error(t, err)
	assert.Empty(t, hsn.query("/download"))

	planted := `<div class="block"><div class="blocktitle">简介</div><div class="blockcontent"><a href="download?id=999&amp;cuhash=x">另一部</a></div></div>`
	onlyPlanted := strings.Replace(strings.Replace(hdcityDetailFixture, button, `href="#"`, 1),
		`<div id="tdcontainer"`, planted+`<div id="tdcontainer"`, 1)
	require.Contains(t, onlyPlanted, planted)
	hs2 := newHDCityServer(t, map[string]string{"/t-300357": onlyPlanted, "/download": hdcityTorrentFile})
	_, err = hs2.site(t).Download(context.Background(), "300357")
	require.Error(t, err)
	assert.Empty(t, hs2.query("/download"), "简介里的链接不拿来兜底")
}

// 下载地址按核对过的参数重新拼：只带 id 与 cuhash；查询串解析不了、cuhash 写两次时不下（1.7.0 发布前评审第四轮）
func TestHDCity_DownloadRebuildsVerifiedQuery(t *testing.T) {
	button := `href="download?id=300357&amp;cuhash=fixture0cuhash"`
	extra := strings.Replace(hdcityDetailFixture, button, `href="download?id=300357&amp;cuhash=fixture0cuhash&amp;id%5B%5D=999&amp;+id=999&amp;x=1"`, 1)
	hs := newHDCityServer(t, map[string]string{"/t-300357": extra, "/download": hdcityTorrentFile})
	data, err := hs.site(t).Download(context.Background(), "300357")
	require.NoError(t, err)
	assert.Equal(t, hdcityTorrentFile, string(data))
	// id[]、+id（PHP 会去掉参数名前的空格，取最后一个）这类站点会当成 id 的写法都不发出去
	assert.Equal(t, []string{"id=300357&cuhash=fixture0cuhash"}, hs.query("/download"), "只带核对过的 id 与 cuhash")

	// 解析不了的那段可能就是 cuhash：错误（会写进日志）里不带地址
	leaky := strings.Replace(hdcityDetailFixture, button, `href="download?id=300357&amp;cuhash=SECRETCU0001%zz"`, 1)
	hsl := newHDCityServer(t, map[string]string{"/t-300357": leaky, "/download": hdcityTorrentFile})
	_, leakErr := hsl.site(t).Download(context.Background(), "300357")
	require.Error(t, leakErr)
	assert.NotContains(t, leakErr.Error(), "SECRETCU0001")

	for name, href := range map[string]string{
		"查询串解析不了":    `href="download?id=300357&amp;cuhash=%zz"`,
		"cuhash 写两次": `href="download?id=300357&amp;cuhash=a&amp;cuhash=b"`,
	} {
		page := strings.Replace(hdcityDetailFixture, button, href, 1)
		hsx := newHDCityServer(t, map[string]string{"/t-300357": page, "/download": hdcityTorrentFile})
		_, dlErr := hsx.site(t).Download(context.Background(), "300357")
		require.Error(t, dlErr, name)
		assert.Empty(t, hsx.query("/download"), name)
	}
}

// 取详情：认不出编号时只认站点自己主机上的种子页；详情页上的编号是另一个种子时不用这页（订阅会按页面的编号去下载）
func TestHDCity_DetailRequiresConfirmedID(t *testing.T) {
	hs := newHDCityServer(t, map[string]string{"/t-300357": hdcityDetailFixture, "/t-7": hdcityDetailFixture})
	fetcher, ok := hs.site(t).(v2.DetailFetcherProvider)
	require.True(t, ok)
	_, err := fetcher.GetDetailFetcher().GetTorrentDetail(context.Background(),
		"0123456789abcdef0123456789abcdef01234567", "https://elsewhere.invalid/t-7?id=7", "")
	require.ErrorIs(t, err, v2.ErrInvalidTorrentID, "别的主机上的同形链接不认")
	assert.Empty(t, hs.query("/t-7"))

	item, err := fetcher.GetDetailFetcher().GetTorrentDetail(context.Background(),
		"0123456789abcdef0123456789abcdef01234567", "https://hdcity.city/t-300357", "")
	require.NoError(t, err, "站点自己主机上的种子页认得")
	assert.Equal(t, "300357", item.ID)

	_, err = fetcher.GetDetailFetcher().GetTorrentDetail(context.Background(), "7", "", "")
	require.ErrorIs(t, err, v2.ErrTorrentDetailUnavailable, "/t-7 返回的页面写着 300357：不用这页")
}

// 改过路由的站点认种子页、下载地址里的编号时只认站点地址里写的主机：同可注册域名的别的主机（leniter.org 下放静态文件、
// DirectLink 的）不算（1.7.0 发布前评审第五轮）
func TestHDCity_PageAndDownloadURLExactHost(t *testing.T) {
	def := getHDCityDef(t)
	for _, raw := range []string{"https://hdcity.city/t-5", "https://HDCity.Leniter.Org/t-5", "https://hdcity.work/t-5/"} {
		id, ok := v2.ParseTorrentPageURL(def, raw)
		assert.True(t, ok, raw)
		assert.Equal(t, "5", id, raw)
	}
	for _, raw := range []string{"https://static.leniter.org/t-5", "https://leniter.org/t-5", "https://www.hdcity.work/t-5", "https://x.hdcity.city/t-5"} {
		_, ok := v2.ParseTorrentPageURL(def, raw)
		assert.False(t, ok, raw)
	}
	_, ok := v2.ParseDownloadURL(def, "https://hctres.leniter.org/download?id=5")
	assert.False(t, ok)
	id, ok := v2.ParseDownloadURL(def, "https://hdcity.city/download?id=5&cuhash=x")
	assert.True(t, ok)
	assert.Equal(t, "5", id)
}
