package definitions

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	v2 "github.com/sunerpy/pt-tools/site/v2"
)

func init() {
	RegisterFixtureSuite(FixtureSuite{
		SiteID:   "baozi",
		Search:   testBaoziSearch,
		Detail:   testBaoziDetail,
		UserInfo: testBaoziUserInfo,
	})
}

// --- Fixtures (anonymized, modeled on real p.t-baozi.cc HTML) ---

const baoziSearchFixture = `<html><body>
<table class="torrents table2" cellspacing="0" cellpadding="5" width="100%">
<tr class="table2_title">
	<td class="colhead">类型</td>
	<td class="colhead">标题</td>
	<td class="colhead">评论数</td>
	<td class="colhead">存活时间</td>
	<td class="colhead">大小</td>
	<td class="colhead">种子数</td>
	<td class="colhead">下载数</td>
	<td class="colhead">完成数</td>
	<td class="colhead">发布者</td>
</tr>
<tr>
	<td class="rowfollow nowrap" valign="middle"><a href="?cat=402"><img class="c_tvseries" src="pic/cattrans.gif" alt="剧集" title="剧集" /></a></td>
	<td class="rowfollow" width="100%" align="left"><table class="torrentname" width="100%"><tr><td class="embedded"><a title="Sample.Show.The.Complete.Series.1994-2003.BluRay.1080p.x265.10bit-GRP" href="details.php?id=7&amp;hit=1"><b>Sample.Show.The.Complete.Series.1994-2003.BluRay.1080p.x265.10bit-GRP</b></a> <img class="pro_free2up" src="pic/trans.gif" alt="2X Free" title="2X免费" /><br /><span title="中文字幕">中字</span><span title="">HDR</span>【样例剧集全十季】 十年朋友 一生珍藏 10bit HEVC版本</td><td width="20" class="embedded"><a href="download.php?id=7"><img class="download" src="pic/trans.gif" alt="download" title="下载本种" /></a></td></tr></table></td>
	<td class="rowfollow"><a href="comment.php?action=add&amp;pid=7&amp;type=torrent">0</a></td>
	<td class="rowfollow nowrap"><span title="2025-11-29 14:46:01">7月<br />16天</span></td>
	<td class="rowfollow">190.36<br />GB</td>
	<td class="rowfollow" align="center"><b><a href="details.php?id=7&amp;hit=1&amp;dllist=1#seeders">79</a></b></td>
	<td class="rowfollow"><b><a href="details.php?id=7&amp;hit=1&amp;dllist=1#leechers">1</a></b></td>
	<td class="rowfollow"><a href="viewsnatches.php?id=7"><b>135</b></a></td>
	<td class="rowfollow"><i>匿名</i></td>
</tr>
<tr>
	<td class="rowfollow nowrap" valign="middle"><a href="?cat=402"><img class="c_tvseries" src="pic/cattrans.gif" alt="剧集" title="剧集" /></a></td>
	<td class="rowfollow" width="100%" align="left"><table class="torrentname" width="100%"><tr><td class="embedded"><a title="Sample.Series.2026.S03E02.2160p.WEB-DL.HEVC-GRP" href="details.php?id=59250&amp;hit=1"><b>Sample.Series.2026.S03E02.2160p.WEB-DL.HEVC-GRP</b></a> <img class="pro_free2" src="/styles/Baozi/torrents_icon10.png" alt="Free" onmouseover="domTT_activate(this, event, 'content', '&lt;b&gt;&lt;font class=&quot;free&quot;&gt;免费&lt;/font&gt;&lt;/b&gt;剩余时间：&lt;b&gt;&lt;span title=&quot;2026-07-14 16:34:27&quot;&gt;23时55分钟&lt;/span&gt;&lt;/b&gt;', 'trail', false);" /> <font color='#0000FF'>剩余时间：<span title="2026-07-14 16:34:27">23时55分钟</span></font><br /><span title="中文字幕">中字</span>样例剧集</td><td width="20" class="embedded"><a href="download.php?id=59250"><img class="download" src="pic/trans.gif" alt="download" title="下载本种" /></a></td></tr></table></td>
	<td class="rowfollow"><a href="comment.php?action=add&amp;pid=59250&amp;type=torrent">3</a></td>
	<td class="rowfollow nowrap"><span title="2026-07-13 16:00:00">1天</span></td>
	<td class="rowfollow">5.42<br />GB</td>
	<td class="rowfollow" align="center"><b><a href="details.php?id=59250&amp;dllist=1#seeders">50</a></b></td>
	<td class="rowfollow"><b><a href="details.php?id=59250&amp;dllist=1#leechers">10</a></b></td>
	<td class="rowfollow"><a href="viewsnatches.php?id=59250"><b>200</b></a></td>
	<td class="rowfollow"><i>匿名</i></td>
</tr>
</table>
</body></html>`

const baoziIndexFixture = `<html><body>
<div id="info_block">
	<span class="nowrap"><a href="https://p.t-baozi.cc/userdetails.php?id=13143" class='User_Name'><b>sample_user</b></a></span>
	<div id="menu_lists_text">
		<div><span>分享率:</span> 无限</div>
		<div><span>上传量:</span> 100.00 GB</div>
		<div><span>下载量:</span> 0.00 KB</div>
		<div><span>当前活动:</span> <img class="arrowup" alt="Torrents seeding" title="当前做种" src="pic/trans.gif" />7  <img class="arrowdown" alt="Torrents leeching" title="当前下载" src="pic/trans.gif" />2&nbsp;&nbsp;</div>
		<div><a href="mybonus.php"><span>魔力值 ：</span></a> 12345.6 <a href="attendance.php">[签到已得1]</a></div>
	</div>
</div>
</body></html>`

const baoziUserdetailsFixture = `<html><body>
<table>
	<tr>
		<td class="rowhead nowrap">用户ID/UID</td>
		<td class="rowfollow">13143</td>
	</tr>
	<tr>
		<td class="rowhead nowrap">加入日期</td>
		<td class="rowfollow">2025-12-02 09:36:15 (<span title="2025-12-02 09:36:15">7月13天前</span>, 31.9周)</td>
	</tr>
	<tr>
		<td class="rowhead nowrap">最近动向</td>
		<td class="rowfollow">2026-07-13 16:05:55 (<span title="2026-07-13 16:05:55">32分钟前</span>)</td>
	</tr>
	<tr>
		<td class="rowhead nowrap">传输</td>
		<td class="rowfollow"><table border="0"><tr><td class="embedded"><strong>上传量</strong>: 30.610 TB</td><td class="embedded">&nbsp;&nbsp;<strong>下载量</strong>: 4.50 GB</td></tr><tr><td class="embedded"><strong>实际上传量</strong>: 15.311 TB</td><td class="embedded">&nbsp;&nbsp;<strong>实际下载量</strong>: 2.75 GB</td></tr></table></td>
	</tr>
	<tr>
		<td class="rowhead nowrap">等级</td>
		<td class="rowfollow"><img alt="Power User" title="Power User" src="pic/power.gif" /> </td>
	</tr>
</table>
</body></html>`

// 新版顶栏（构造的样本，不是真实采集的页面）：按 #1006 的报告，魔力值在 .userbar__bonus-value 里，数字中间夹着 <wbr>；
// 用户链接按 PT-depiler（MIT）包子定义的选择器放在 #welcome_text > span.nowrap 里，不带 User_Name 这类 class。
// 其余的结构（#info_block 包着整条顶栏、魔力值前面的标签、签到链接）是照旧版猜的。用户名特意用数字开头的，数值虚构
const baoziNewUIHeader = `<div id="info_block">
	<div class="userbar">
		<span id="welcome_text">欢迎回来，<span class="nowrap"><a href="userdetails.php?id=13143"><b>2333abc</b></a></span></span>
		<span class="userbar__bonus"><span class="userbar__bonus-label">魔力值</span> <a class="userbar__bonus-value" href="mybonus.php">45,891<wbr/>.2</a></span>
		<a href="attendance.php">[签到已得1]</a>
	</div>
</div>`

// 新版首页（构造的，见 baoziNewUIHeader）：报告里没提做种、下载数，这里没写，做种数要靠做种列表
const baoziIndexNewUIFixture = "<html><body>\n" + baoziNewUIHeader + "\n</body></html>"

// baoziBonusRow 是个人页表格里的「魔力值」一行（构造的，写法照 PT-depiler 取个人页魔力值的选择器）
func baoziBonusRow(value string) string {
	return `<tr><td class="rowhead nowrap">魔力值</td><td class="rowfollow" align="left">` + value + `</td></tr>`
}

// baoziUserdetailsWith 在旧版个人页的样本前面加上每一页都有的顶栏，表格里加一行「魔力值」
func baoziUserdetailsWith(header, bonusRow string) string {
	return strings.Replace(baoziUserdetailsFixture, "<html><body>\n<table>", "<html><body>\n"+header+"\n<table>\n\t"+bonusRow, 1)
}

// 新版的个人页（构造的）：「魔力值」一行写成和顶栏不一样的数，看得出用的是顶栏的
var baoziUserdetailsNewUIFixture = baoziUserdetailsWith(baoziNewUIHeader, baoziBonusRow("40,000.0"))

// 认不出魔力值的顶栏（构造的，假设站点哪天又改了顶栏）：没有 .userbar__bonus-value，也没有「魔力值 ：」标签，
// 只有用户链接和一个不带标签的数。用户名是纯数字
const baoziUnknownHeader = `<div id="info_block"><span class="nowrap"><a href="userdetails.php?id=13143" class='User_Name'><b>123456</b></a></span> <span title="魔力">45,891.2</span></div>`

const baoziIndexUnknownHeaderFixture = "<html><body>\n" + baoziUnknownHeader + "\n</body></html>"

// 顶栏认不出时的个人页：「魔力值」一行是唯一能取的地方
var baoziUserdetailsUnknownHeaderFixture = baoziUserdetailsWith(baoziUnknownHeader, baoziBonusRow("45,891.2"))

// 魔力值页说明时魔的一段（数值虚构）：基本奖励一行加官种加成一行，合计比「你当前每小时能获取」那句里的基础魔力大
var baoziBonusFixture = nexusphpBonusPage(false, "21.345", "25.678",
	`<td>基本奖励</td><td>7</td><td>1.00 TB</td><td>456.789</td><td>21.345</td><td>1</td><td>21.345</td>`,
	`<td>官种加成</td><td>2</td><td>120.00 GB</td><td>60.123</td><td>8.666</td><td>0.500</td><td>4.333</td>`)

// 做种列表不是这次要核对的：回一段驱动认得的汇总（7 条、共 1 TB）
const baoziSeedingListFixture = `<b>7</b>条记录，共计<b>1.000 TB</b><table><tr><td class="colhead">大小</td></tr></table>`

// 只有 #welcome_text 里有自己的链接、前面还有别人的链接（构造的）：id 要取 #welcome_text 里的，不取页面上第一个 userdetails.php 链接
const baoziWelcomeTextFixture = `<html><body>
<div class="announce">公告由 <a href="userdetails.php?id=1"><b>sysop</b></a> 发布</div>
<div id="welcome_text"><span class="nowrap"><a href="userdetails.php?id=13143"><b>123456</b></a></span></div>
</body></html>`

const baoziDetailFixture = `<html><body>
<h1 align="center" id="top">
	<input type="hidden" name="torrent_name" value="Sample.Show.The.Complete.Series.1994-2003.BluRay.1080p.x265.10bit-GRP" />
	<input type="hidden" name="detail_torrent_id" value="7" />
	Sample.Show.The.Complete.Series.1994-2003.BluRay.1080p.x265.10bit-GRP&nbsp;&nbsp; <b>[<font class='twoupfree'>2X免费</font>]</b>
</h1>
<table>
	<tr><td class="rowhead nowrap">副标题</td><td class="rowfollow" align="left">【样例剧集全十季】 十年朋友 一生珍藏 10bit HEVC版本</td></tr>
	<tr><td class="rowhead nowrap">基本信息</td><td class="rowfollow" align="left"><b><b>大小：</b></b>190.36 GB&nbsp;&nbsp;&nbsp;<b>类型:</b>&nbsp;剧集&nbsp;&nbsp;&nbsp;<b>媒介: </b>Blu-ray 原盘</td></tr>
</table>
</body></html>`

const baoziDetailHRFixture = `<html><body>
<h1 align="center" id="top">
	<input type="hidden" name="torrent_name" value="Sample.Movie.2026.WEB-DL.1080p-GRP" />
	<input type="hidden" name="detail_torrent_id" value="8" />
	Sample.Movie.2026.WEB-DL.1080p-GRP
</h1>
<table>
	<tr><td class="rowhead nowrap">基本信息</td><td class="rowfollow" align="left"><b><b>大小：</b></b>8.50 GB&nbsp;&nbsp;&nbsp;<b>类型:</b>&nbsp;电影</td></tr>
</table>
<img src="pic/hit_run.gif" alt="Hit and Run" />
</body></html>`

// --- Helper ---

func getBaoziDef(t *testing.T) *v2.SiteDefinition {
	t.Helper()
	def, ok := v2.GetDefinitionRegistry().Get("baozi")
	require.True(t, ok, "baozi definition not found")
	return def
}

// --- Suite: Search ---

func testBaoziSearch(t *testing.T) {
	def := getBaoziDef(t)

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(baoziSearchFixture))
	}))
	defer server.Close()

	driver := v2.NewNexusPHPDriver(v2.NexusPHPDriverConfig{
		BaseURL:   server.URL,
		Cookie:    "test_cookie=1",
		Selectors: def.Selectors,
	})
	driver.SetSiteDefinition(def)

	res, err := driver.Execute(context.Background(), v2.NexusPHPRequest{Path: "/torrents.php", Method: "GET"})
	require.NoError(t, err)

	items, err := driver.ParseSearch(res)
	require.NoError(t, err)
	require.Len(t, items, 2, "should parse 2 torrent rows")

	first := items[0]
	assert.Equal(t, "7", first.ID)
	assert.Equal(t, "Sample.Show.The.Complete.Series.1994-2003.BluRay.1080p.x265.10bit-GRP", first.Title)
	assert.Equal(t, v2.Discount2xFree, first.DiscountLevel)
	assert.Equal(t, 79, first.Seeders)
	assert.Equal(t, 1, first.Leechers)
	assert.Equal(t, 135, first.Snatched)
	assert.True(t, first.SizeBytes > 0, "size should be parsed")

	// Second row: free with end time embedded in onmouseover tooltip (Pitfall #11)
	second := items[1]
	assert.Equal(t, "59250", second.ID)
	assert.Equal(t, v2.DiscountFree, second.DiscountLevel)
	assert.False(t, second.DiscountEndTime.IsZero(), "free-end time should parse from onmouseover")
	assert.Equal(t, 2026, second.DiscountEndTime.Year())
	assert.Equal(t, 7, int(second.DiscountEndTime.Month()))
	assert.Equal(t, 14, second.DiscountEndTime.Day())
	assert.Equal(t, 50, second.Seeders)
	assert.Equal(t, 10, second.Leechers)
	assert.Equal(t, 200, second.Snatched)
}

// --- Suite: Detail ---

func testBaoziDetail(t *testing.T) {
	def := getBaoziDef(t)

	t.Run("TwoUpFree", func(t *testing.T) {
		doc := FixtureDoc(t, "baozi_detail", baoziDetailFixture)
		parser := v2.NewNexusPHPParserFromDefinition(def)
		info := parser.ParseAll(doc.Selection)

		assert.Equal(t, "7", info.TorrentID)
		assert.Equal(t, "Sample.Show.The.Complete.Series.1994-2003.BluRay.1080p.x265.10bit-GRP", info.Title)
		assert.Equal(t, v2.Discount2xFree, info.DiscountLevel)
		assert.InDelta(t, 190.36*1024, info.SizeMB, 0.1)
		assert.False(t, info.HasHR)
	})

	t.Run("WithHR", func(t *testing.T) {
		doc := FixtureDoc(t, "baozi_detail_hr", baoziDetailHRFixture)
		parser := v2.NewNexusPHPParserFromDefinition(def)
		info := parser.ParseAll(doc.Selection)

		assert.Equal(t, "8", info.TorrentID)
		assert.True(t, info.HasHR, "should detect HR from hit_run.gif")
		assert.InDelta(t, 8.50*1024, info.SizeMB, 0.1)
	})
}

// --- Suite: UserInfo ---

func testBaoziUserInfo(t *testing.T) {
	def := getBaoziDef(t)
	driver := newTestNexusPHPDriver(def)

	t.Run("IndexPage", func(t *testing.T) {
		doc := FixtureDoc(t, "baozi_index", baoziIndexFixture)
		fields := map[string]string{
			"id":       "13143",
			"name":     "sample_user",
			"seeding":  "7",
			"leeching": "2",
			"bonus":    "12345.6",
		}
		for field, expected := range fields {
			t.Run(field, func(t *testing.T) {
				sel, ok := def.UserInfo.Selectors[field]
				require.True(t, ok, "selector %q not found", field)
				got := driver.ExtractFieldValuePublic(doc, sel)
				assert.Equal(t, expected, got)
			})
		}
	})

	t.Run("UserdetailsPage", func(t *testing.T) {
		doc := FixtureDoc(t, "baozi_userdetails", baoziUserdetailsFixture)
		exact := map[string]string{
			"uploaded":   "33656050926223",
			"downloaded": "4831838208",
			"levelName":  "Power User",
		}
		for field, expected := range exact {
			t.Run(field, func(t *testing.T) {
				sel, ok := def.UserInfo.Selectors[field]
				require.True(t, ok, "selector %q not found", field)
				got := driver.ExtractFieldValuePublic(doc, sel)
				assert.Equal(t, expected, got)
			})
		}
	})

	// Login-state probe (保号) depends on lastAccessAt → LastAccess > 0 (Pitfall #16)
	t.Run("LastAccess", func(t *testing.T) {
		doc := FixtureDoc(t, "baozi_userdetails", baoziUserdetailsFixture)
		sel, ok := def.UserInfo.Selectors["lastAccessAt"]
		require.True(t, ok, "lastAccessAt selector required for 保号 probe")
		got := driver.ExtractFieldValuePublic(doc, sel)
		require.NotEmpty(t, got, "lastAccessAt must parse to a non-empty timestamp")
		assert.NotEqual(t, "0", got, "lastAccessAt must be a positive Unix timestamp")
	})
}

// --- Standalone Tests ---

func TestBaozi_Fixtures_NoSecrets(t *testing.T) {
	fixtures := map[string]string{
		"search":      baoziSearchFixture,
		"index":       baoziIndexFixture,
		"userdetails": baoziUserdetailsFixture,
		"detail":      baoziDetailFixture,
		"detail_hr":   baoziDetailHRFixture,

		"index_new_ui":               baoziIndexNewUIFixture,
		"userdetails_new_ui":         baoziUserdetailsNewUIFixture,
		"index_unknown_header":       baoziIndexUnknownHeaderFixture,
		"userdetails_unknown_header": baoziUserdetailsUnknownHeaderFixture,
		"mybonus":                    baoziBonusFixture,
		"seeding_list":               baoziSeedingListFixture,
		"welcome_text_after_other":   baoziWelcomeTextFixture,
	}
	for name, data := range fixtures {
		t.Run(name, func(t *testing.T) {
			RequireNoSecrets(t, name, data)
		})
	}
}

// baoziOldUIHeader 是旧版样本里的顶栏（#info_block 一段），拼个人页用
func baoziOldUIHeader() string {
	return strings.TrimSuffix(strings.TrimPrefix(baoziIndexFixture, "<html><body>\n"), "\n</body></html>")
}

// 新版首页（构造的样本）：id 与用户名取顶栏里的用户链接，魔力值取 .userbar__bonus-value，去掉 <wbr> 与千分位逗号
func TestBaozi_UserInfo_NewUIIndex(t *testing.T) {
	def := getBaoziDef(t)
	driver := newTestNexusPHPDriver(def)
	doc := FixtureDoc(t, "baozi_index_new_ui", baoziIndexNewUIFixture)
	for field, want := range map[string]string{"id": "13143", "name": "2333abc", "bonus": "45891.2"} {
		t.Run(field, func(t *testing.T) {
			assert.Equal(t, want, driver.ExtractFieldValuePublic(doc, def.UserInfo.Selectors[field]))
		})
	}
}

// 旧版首页上数字开头的用户名：魔力值只认「魔力值 ：」标签后面的数，不会把用户名里的数字当成魔力值
// （#1006 的写法在整个顶栏的文字开头找数字，用户名 2333abc 会取成 2333）
func TestBaozi_UserInfo_NumericUsername(t *testing.T) {
	def := getBaoziDef(t)
	driver := newTestNexusPHPDriver(def)
	for _, name := range []string{"2333abc", "123456"} {
		t.Run(name, func(t *testing.T) {
			page := strings.Replace(baoziIndexFixture, "<b>sample_user</b>", "<b>"+name+"</b>", 1)
			require.Contains(t, page, name)
			doc := FixtureDoc(t, "baozi_index_"+name, page)
			assert.Equal(t, "13143", driver.ExtractFieldValuePublic(doc, def.UserInfo.Selectors["id"]))
			assert.Equal(t, name, driver.ExtractFieldValuePublic(doc, def.UserInfo.Selectors["name"]))
			assert.Equal(t, "12345.6", driver.ExtractFieldValuePublic(doc, def.UserInfo.Selectors["bonus"]))
		})
	}
}

// 魔力值的三处按顺序找：顶栏（新版、旧版）在前，个人页「魔力值」一行是后备；都认不出时为空（不写 0）
func TestBaozi_UserInfo_BonusSources(t *testing.T) {
	def := getBaoziDef(t)
	driver := newTestNexusPHPDriver(def)
	sel := def.UserInfo.Selectors["bonus"]
	cases := []struct {
		name, page, want string
	}{
		{"新版个人页用顶栏的", baoziUserdetailsNewUIFixture, "45891.2"},
		{"旧版个人页用顶栏的", baoziUserdetailsWith(baoziOldUIHeader(), baoziBonusRow("40,000.0")), "12345.6"},
		{"顶栏认不出的首页", baoziIndexUnknownHeaderFixture, ""},
		{"顶栏认不出时用个人页那一行", baoziUserdetailsUnknownHeaderFixture, "45891.2"},
		{"个人页那一行是 0", baoziUserdetailsWith(baoziUnknownHeader, baoziBonusRow("0.0")), "0.0"},
		// NexusPHP 1.8 常见的写法：数后面跟着「[明细]」之类的链接
		{"个人页那一行后面跟着链接", baoziUserdetailsWith(baoziUnknownHeader, baoziBonusRow(`45,891.2&nbsp;&nbsp;<a href="bonus-log.php?uid=13143" class="altlink">[明细]</a>`)), "45891.2"},
		{"个人页那一行数后面直接是字", baoziUserdetailsWith(baoziUnknownHeader, baoziBonusRow("2333abc")), ""},
		{"顶栏的格子里不是数", `<html><body><div id="info_block"><span class="nowrap"><a href="userdetails.php?id=13143"><b>123456</b></a></span> <a class="userbar__bonus-value" href="mybonus.php">--</a></div></body></html>`, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.want, driver.ExtractFieldValuePublic(FixtureDoc(t, "baozi_bonus", tc.page), sel))
		})
	}
}

// 用户链接只在 #welcome_text 里时：id 与用户名取它，不取页面上排在前面的别人的链接
func TestBaozi_UserInfo_WelcomeText(t *testing.T) {
	def := getBaoziDef(t)
	driver := newTestNexusPHPDriver(def)
	doc := FixtureDoc(t, "baozi_welcome_text", baoziWelcomeTextFixture)
	assert.Equal(t, "13143", driver.ExtractFieldValuePublic(doc, def.UserInfo.Selectors["id"]))
	assert.Equal(t, "123456", driver.ExtractFieldValuePublic(doc, def.UserInfo.Selectors["name"]))
}

// 走真实的 GetUserInfo：按路径回放首页、魔力值页、个人页与做种列表。包子写了 RequestDelay，一页一页地取：
// 先首页与魔力值页（不用用户 ID），再按首页的用户 ID 取个人页与做种列表
func TestBaozi_GetUserInfo(t *testing.T) {
	def := getBaoziDef(t)
	cases := []struct {
		name               string
		index, userdetails string
		wantName           string
		wantBonus          float64
		wantLeeching       int
	}{
		{"旧版首页", baoziIndexFixture, baoziUserdetailsFixture, "sample_user", 12345.6, 2},
		{"新版首页", baoziIndexNewUIFixture, baoziUserdetailsNewUIFixture, "2333abc", 45891.2, 0},
		{"顶栏认不出时取个人页", baoziIndexUnknownHeaderFixture, baoziUserdetailsUnknownHeaderFixture, "123456", 45891.2, 0},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			pages := map[string]string{
				"/index.php":                  tc.index,
				"/mybonus.php":                baoziBonusFixture,
				"/userdetails.php":            tc.userdetails,
				"/getusertorrentlistajax.php": baoziSeedingListFixture,
			}
			var mu sync.Mutex
			var order []string
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				mu.Lock()
				order = append(order, r.URL.RequestURI())
				mu.Unlock()
				body, ok := pages[r.URL.Path]
				if !ok {
					http.NotFound(w, r)
					return
				}
				w.Header().Set("Content-Type", "text/html; charset=utf-8")
				_, _ = w.Write([]byte(body))
			}))
			t.Cleanup(srv.Close)

			d := v2.NewNexusPHPDriver(v2.NexusPHPDriverConfig{BaseURL: srv.URL, Cookie: "test_cookie=1"})
			d.SetSiteDefinition(def)
			info, err := d.GetUserInfo(context.Background())
			require.NoError(t, err)

			mu.Lock()
			defer mu.Unlock()
			assert.Equal(t, []string{
				"/index.php",
				"/mybonus.php",
				"/userdetails.php?id=13143",
				"/getusertorrentlistajax.php?type=seeding&userid=13143",
			}, order)
			assert.Equal(t, "13143", info.UserID)
			assert.Equal(t, tc.wantName, info.Username)
			assert.InDelta(t, tc.wantBonus, info.Bonus, 1e-9)
			assert.InDelta(t, 25.678, info.BonusPerHour, 1e-9)
			assert.Equal(t, int64(33656050926223), info.Uploaded)
			assert.Equal(t, int64(4831838208), info.Downloaded)
			assert.Equal(t, "Power User", info.LevelName)
			assert.Positive(t, info.LastAccess)
			// 旧版首页的做种数是 7，新版样本里没有，取做种列表的 7 条
			assert.Equal(t, 7, info.Seeding)
			assert.Equal(t, tc.wantLeeching, info.Leeching)
			assert.Equal(t, int64(1)<<40, info.SeederSize)
		})
	}
}

// 魔力值页没取到时：时魔按没取到报（保存时沿用上一次的），不当成 0；别的字段照样有
func TestBaozi_GetUserInfo_BonusPageMissing(t *testing.T) {
	info, queries, err := userInfoFromPages(t, getBaoziDef(t), map[string]string{
		"/index.php":       baoziIndexFixture,
		"/userdetails.php": baoziUserdetailsFixture,
	})
	var partial *v2.PartialUserInfoError
	require.True(t, errors.As(err, &partial), "want *PartialUserInfoError, got %v", err)
	assert.Equal(t, []string{"bonusPerHour"}, partial.Missing)
	assert.Equal(t, []string{"id=13143"}, queries["/userdetails.php"])
	assert.Equal(t, "sample_user", info.Username)
	assert.InDelta(t, 12345.6, info.Bonus, 1e-9)
	assert.Zero(t, info.BonusPerHour)
	assert.Equal(t, int64(33656050926223), info.Uploaded)
}
