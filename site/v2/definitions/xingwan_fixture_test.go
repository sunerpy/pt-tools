package definitions

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	v2 "github.com/sunerpy/pt-tools/site/v2"
)

func init() {
	RegisterFixtureSuite(FixtureSuite{
		SiteID:   "xingwan",
		Search:   testXingwanSearch,
		Detail:   testXingwanDetail,
		UserInfo: testXingwanUserInfo,
	})
}

// --- Fixtures (anonymized, modeled on NexusPHP xingwan.cc HTML) ---

const xingwanSearchFixture = `<html><body>
<table class="torrents" cellspacing="0" cellpadding="5" width="100%">
<tr>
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
	<td class="rowfollow"><a href="?cat=401"><img alt="Movies" title="电影" src="pic/cat.gif" /></a></td>
	<td class="rowfollow"><table class="torrentname"><tr><td class="embedded"><a title="Sample.Film.2025.1080p.BluRay.x264-GRP" href="details.php?id=101&amp;hit=1"><b>Sample.Film.2025.1080p.BluRay.x264-GRP</b></a> <img class="pro_free" src="pic/trans.gif" alt="Free" /><br /><span>示例电影 1080p</span></td><td class="embedded"><a href="download.php?id=101">DL</a></td></tr></table></td>
	<td class="rowfollow">0</td>
	<td class="rowfollow"><span title="2026-01-10 12:00:00">2天</span></td>
	<td class="rowfollow">12.50 GB</td>
	<td class="rowfollow"><b>35</b></td>
	<td class="rowfollow"><b>4</b></td>
	<td class="rowfollow"><b>88</b></td>
	<td class="rowfollow"><i>匿名</i></td>
</tr>
<tr>
	<td class="rowfollow"><a href="?cat=402"><img alt="TV Series" title="剧集" src="pic/cat.gif" /></a></td>
	<td class="rowfollow"><table class="torrentname"><tr><td class="embedded"><a title="Sample.Drama.S01.2160p.WEB-DL-GRP" href="details.php?id=102&amp;hit=1"><b>Sample.Drama.S01.2160p.WEB-DL-GRP</b></a> <img class="pro_50pctdown" src="pic/trans.gif" alt="50%" /><br /><span>示例剧集 4K</span></td><td class="embedded"><a href="download.php?id=102">DL</a></td></tr></table></td>
	<td class="rowfollow">2</td>
	<td class="rowfollow"><span title="2026-01-11 08:30:00">1天</span></td>
	<td class="rowfollow">25.00 GB</td>
	<td class="rowfollow"><b>20</b></td>
	<td class="rowfollow"><b>2</b></td>
	<td class="rowfollow"><b>40</b></td>
	<td class="rowfollow"><i>匿名</i></td>
</tr>
</table>
</body></html>`

const xingwanIndexFixture = `<html><body>
<div id="info_block">
	<span>欢迎回来, <a href="userdetails.php?id=8888" class="User_Name"><b>sample_xw_user</b></a></span>
	<span><img class="arrowup" src="pic/trans.gif" />15 <img class="arrowdown" src="pic/trans.gif" />1</span>
</div>
</body></html>`

const xingwanUserdetailsFixture = `<html><body>
<table>
<tr><td class="rowhead">加入日期</td><td>2025-06-01 10:00:00 (1年)</td></tr>
<tr><td class="rowhead">最近动向</td><td>2026-01-12 09:15:00 (1分钟前)</td></tr>
<tr><td class="rowhead">传输</td><td><strong>上传量</strong>: 200.00 GB &nbsp; <strong>下载量</strong>: 10.00 GB</td></tr>
<tr><td class="rowhead">等级</td><td><img title="Power User" src="pic/pu.gif" /></td></tr>
<tr><td class="rowhead">魔力值</td><td>9,876.5</td></tr>
</table>
</body></html>`

const xingwanMyBonusFixture = `<html><body>
<div id="outer">
<table><tr><td>合计</td><td rowspan="2">42.75</td></tr></table>
</div>
</body></html>`

const xingwanDetailFixture = `<html><body>
<input type="hidden" name="detail_torrent_id" value="101" />
<input type="hidden" name="torrent_name" value="Sample.Film.2025.1080p.BluRay.x264-GRP" />
<h1>Sample.Film.2025.1080p.BluRay.x264-GRP <font class="free">免费</font> <span title="2026-01-15 12:00:00">3天</span></h1>
<table>
<tr><td class="rowhead">基本信息</td><td>大小：12.50 GB</td></tr>
<tr><td class="rowhead">副标题</td><td>示例电影 1080p</td></tr>
<tr><td class="rowhead">下载</td><td><a href="download.php?id=101">下载</a></td></tr>
</table>
</body></html>`

func getXingwanDef(t *testing.T) *v2.SiteDefinition {
	t.Helper()
	def, ok := v2.GetDefinitionRegistry().Get("xingwan")
	require.True(t, ok, "xingwan definition not found")
	return def
}

func testXingwanSearch(t *testing.T) {
	doc := FixtureDoc(t, "xingwan_search", xingwanSearchFixture)
	def := getXingwanDef(t)
	driver := newTestNexusPHPDriver(def)

	items, err := driver.ParseSearch(v2.NexusPHPResponse{Document: doc})
	require.NoError(t, err)
	require.Len(t, items, 2)

	assert.Equal(t, "101", items[0].ID)
	assert.Equal(t, "Sample.Film.2025.1080p.BluRay.x264-GRP", items[0].Title)
	assert.Equal(t, 35, items[0].Seeders)
	assert.Equal(t, 4, items[0].Leechers)
	assert.Equal(t, 88, items[0].Snatched)
	assert.Equal(t, v2.DiscountFree, items[0].DiscountLevel)

	assert.Equal(t, "102", items[1].ID)
	assert.Equal(t, v2.DiscountPercent50, items[1].DiscountLevel)
}

func testXingwanDetail(t *testing.T) {
	doc := FixtureDoc(t, "xingwan_detail", xingwanDetailFixture)
	def := getXingwanDef(t)
	parser := v2.NewNexusPHPParserFromDefinition(def)
	info := parser.ParseAll(doc.Selection)

	assert.Equal(t, "101", info.TorrentID)
	assert.Equal(t, "Sample.Film.2025.1080p.BluRay.x264-GRP", info.Title)
	assert.Equal(t, v2.DiscountFree, info.DiscountLevel)
	assert.InDelta(t, 12.50*1024, info.SizeMB, 0.1)
	assert.False(t, info.HasHR)
}

func testXingwanUserInfo(t *testing.T) {
	def := getXingwanDef(t)
	driver := newTestNexusPHPDriver(def)

	t.Run("IndexPage", func(t *testing.T) {
		doc := FixtureDoc(t, "xingwan_index", xingwanIndexFixture)
		for field, expected := range map[string]string{
			"id":       "8888",
			"name":     "sample_xw_user",
			"seeding":  "15",
			"leeching": "1",
		} {
			sel, ok := def.UserInfo.Selectors[field]
			require.True(t, ok, "selector %q missing", field)
			assert.Equal(t, expected, driver.ExtractFieldValuePublic(doc, sel), field)
		}
	})

	t.Run("UserdetailsPage", func(t *testing.T) {
		doc := FixtureDoc(t, "xingwan_userdetails", xingwanUserdetailsFixture)
		for field, expected := range map[string]string{
			"bonus":     "9876.5",
			"levelName": "Power User",
		} {
			sel, ok := def.UserInfo.Selectors[field]
			require.True(t, ok, "selector %q missing", field)
			assert.Equal(t, expected, driver.ExtractFieldValuePublic(doc, sel), field)
		}
		lastSel := def.UserInfo.Selectors["lastAccessAt"]
		gotLast := driver.ExtractFieldValuePublic(doc, lastSel)
		require.NotEmpty(t, gotLast)
		assert.NotEqual(t, "0", gotLast)
	})

	t.Run("MyBonusPage", func(t *testing.T) {
		doc := FixtureDoc(t, "xingwan_mybonus", xingwanMyBonusFixture)
		sel, ok := def.UserInfo.Selectors["bonusPerHour"]
		require.True(t, ok)
		assert.Equal(t, "42.75", driver.ExtractFieldValuePublic(doc, sel))
	})
}

func TestXingwan_Fixtures_NoSecrets(t *testing.T) {
	fixtures := map[string]string{
		"search":      xingwanSearchFixture,
		"index":       xingwanIndexFixture,
		"userdetails": xingwanUserdetailsFixture,
		"mybonus":     xingwanMyBonusFixture,
		"detail":      xingwanDetailFixture,
	}
	for name, data := range fixtures {
		t.Run(name, func(t *testing.T) {
			RequireNoSecrets(t, name, data)
		})
	}
}
