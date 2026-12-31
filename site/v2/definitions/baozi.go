package definitions

import (
	v2 "github.com/sunerpy/pt-tools/site/v2"
)

var BaoziDefinition = &v2.SiteDefinition{
	ID:             "baozi",
	Name:           "T-Baozi",
	Aka:            []string{"包子", "Baozi", "T-包子"},
	Description:    "综合性 PT 站点",
	Schema:         v2.SchemaNexusPHP,
	URLs:           []string{"https://p.t-baozi.cc/"},
	FaviconURL:     "https://p.t-baozi.cc/favicon.ico",
	AuthMethod:     v2.AuthMethodCookie,
	TimezoneOffset: "+0800",
	RateLimit:      0.5,
	RateBurst:      2,
	UserInfo: &v2.UserInfoConfig{
		PickLast:     []string{"id"},
		RequestDelay: 500,
		Process: []v2.UserInfoProcess{
			{
				RequestConfig: v2.RequestConfig{URL: "/index.php", ResponseType: "document"},
				Fields:        []string{"id", "name", "seeding", "leeching", "bonus"},
			},
			{
				RequestConfig: v2.RequestConfig{URL: "/userdetails.php", ResponseType: "document"},
				Assertion:     map[string]string{"id": "params.id"},
				Fields:        []string{"uploaded", "downloaded", "levelName", "joinTime", "lastAccessAt", "bonus"},
			},
			{
				RequestConfig: v2.RequestConfig{URL: "/mybonus.php", ResponseType: "document"},
				Fields:        []string{"bonusPerHour"},
			},
		},
		Selectors: map[string]v2.FieldSelector{
			// #welcome_text 一条是新版首页的用户链接（选择器照 PT-depiler（MIT）的包子定义），排在旧版的两条后面。
			// id 的这一条放在最后那条「页面上第一个 userdetails.php 链接」前面：顶栏前面有别人的普通链接时那条会取错人。
			// 带 *_Name class 的别人链接挡不住（第一条在整页里找），要等拿到真实的新版首页再定顺序
			"id": {
				Selector: []string{
					"a[href*='userdetails.php'][class*='Name']",
					"#info_block a[href*='userdetails.php']",
					"#welcome_text > span.nowrap > a[href*='userdetails.php']",
					"a[href*='userdetails.php']",
				},
				Attr:    "href",
				Filters: []v2.Filter{{Name: "querystring", Args: []any{"id"}}},
			},
			"name": {
				Selector: []string{
					"a[href*='userdetails.php'][class*='Name']",
					"#info_block a[href*='userdetails.php']",
					"#welcome_text > span.nowrap > a[href*='userdetails.php']",
				},
			},
			"seeding": {
				Selector: []string{"#info_block"},
				Attr:     "html",
				Filters: []v2.Filter{
					{Name: "regex", Args: []any{`class="arrowup"[^>]*/>\s*(\d+)`}},
					{Name: "parseNumber"},
				},
			},
			"leeching": {
				Selector: []string{"#info_block"},
				Attr:     "html",
				Filters: []v2.Filter{
					{Name: "regex", Args: []any{`class="arrowdown"[^>]*/>\s*(\d+)`}},
					{Name: "parseNumber"},
				},
			},
			// 魔力值按顺序找三处。一页上只用第一个找到的元素，它里面认不出数时这一页就算没取到，不再试后面的：
			//   1. 新版顶栏的 .userbar__bonus-value（#1006）：整格是数，数字中间可能夹着 <wbr>；
			//   2. 旧版顶栏 #info_block 里「魔力值 ：」标签后面的数。#info_block 里有这个标签（a > span）才用它，
			//      顶栏改成别的样子时轮到下一处；
			//   3. 个人页的「魔力值」一行，顶栏两种写法都认不出时的后备（数后面可以跟着「[明细]」这类链接）。
			// 取到的整格必须以数开头、后面只能是空白或链接（第 2 处先截成标签后面的数），用户名和顶栏里别的数都不会被当成魔力值（#1006 的写法
			// 会把数字开头的用户名取成魔力值）。个人页上也有顶栏，同样先取顶栏，和首页取到的是同一个数。
			// 最后不用 parseNumber：它把没取到变成 0，个人页在首页之后取，这个 0 会盖掉首页取到的数。
			"bonus": {
				Selector: []string{
					".userbar__bonus-value",
					"#info_block:has(a > span:contains('魔力值'))",
					"td.rowhead:contains('魔力值') + td",
				},
				Attr: "html",
				Filters: []v2.Filter{
					{Name: "regexReplace", Args: []any{`<wbr\s*/?>`, ""}},
					{Name: "regexReplace", Args: []any{`(?s)^.*?魔力值\s*[：:]\s*</span>\s*</a>\s*([\d.,]+).*$`, "$1"}},
					{Name: "regex", Args: []any{`^(?:\s|\x{00a0}|&nbsp;)*(\d[\d.,]*)(?:\s|\x{00a0}|&nbsp;)*(?:<a\b[^>]*>[^<]*</a>(?:\s|\x{00a0}|&nbsp;)*)*$`}},
					{Name: "regexReplace", Args: []any{`,`, ""}},
				},
			},
			// 魔力值页「每小时获得的合计魔力值」表格的「合计」一格（rowspan 跨过各奖励行）。上面「你当前每小时能获取X个魔力值」
			// 只是基本奖励的基础魔力，有勋章、官种这类加成时比合计小；那句话在表格前面，不能和合计写成交替（正则取最左匹配）。
			"bonusPerHour": {
				Selector: []string{"#outer", "body"},
				Attr:     "html",
				Filters: []v2.Filter{
					{Name: "regex", Args: []any{`(?:合计|合計|Total)</td>.*?<td rowspan="\d+">([\d.,]+)</td>`}},
					{Name: "parseNumber"},
				},
			},
			"uploaded": {
				Selector: []string{"td.rowhead:contains('传输') + td", "td.rowhead:contains('傳輸') + td"},
				Attr:     "html",
				Filters: []v2.Filter{
					{Name: "regex", Args: []any{`<strong>上传量</strong>[：:\s]*([\d.,]+\s*[KMGTP]?i?B)`}},
					{Name: "parseSize"},
				},
			},
			"downloaded": {
				Selector: []string{"td.rowhead:contains('传输') + td", "td.rowhead:contains('傳輸') + td"},
				Attr:     "html",
				Filters: []v2.Filter{
					{Name: "regex", Args: []any{`<strong>下载量</strong>[：:\s]*([\d.,]+\s*[KMGTP]?i?B)`}},
					{Name: "parseSize"},
				},
			},
			"levelName": {
				Selector: []string{"td.rowhead:contains('等级') + td img", "td.rowhead:contains('等級') + td img"},
				Attr:     "title",
			},
			"joinTime": {
				Selector: []string{"td.rowhead:contains('加入日期') + td", "td.rowhead:contains('Join') + td"},
				Filters: []v2.Filter{
					{Name: "regex", Args: []any{`(\d{4}-\d{2}-\d{2}\s+\d{2}:\d{2}:\d{2})`}},
					{Name: "parseTime"},
				},
			},
			"lastAccessAt": {
				Selector: []string{
					"td.rowhead:contains('最近动向') + td",
					"td.rowhead:contains('最近動向') + td",
					"td.rowhead:contains('上次访问') + td",
					"td.rowhead:contains('Last access') + td",
				},
				Filters: []v2.Filter{
					{Name: "regex", Args: []any{`(\d{4}-\d{2}-\d{2}\s+\d{2}:\d{2}:\d{2})`}},
					{Name: "parseTime"},
				},
			},
		},
	},
	Selectors: &v2.SiteSelectors{
		TableRows:          "table.torrents > tbody > tr:has(table.torrentname), table.torrents > tr:has(table.torrentname)",
		Title:              "table.torrentname a[href*='details.php']",
		TitleLink:          "table.torrentname a[href*='details.php']",
		Subtitle:           "table.torrentname td.embedded > span:last-of-type, table.torrentname td.embedded > span",
		Size:               "td.rowfollow:nth-child(5)",
		Seeders:            "td.rowfollow:nth-child(6)",
		Leechers:           "td.rowfollow:nth-child(7)",
		Snatched:           "td.rowfollow:nth-child(8)",
		DiscountIcon:       "img.pro_free, img.pro_free2, img.pro_free2up, img.pro_50pctdown, img.pro_30pctdown, img.pro_2up, img.pro_50pctdown2up",
		Category:           "td.rowfollow:nth-child(1) img[alt]",
		UploadTime:         "td.rowfollow:nth-child(4) span[title]",
		DetailDownloadLink: "td.rowhead:contains('下载') + td a[href*='download.php']",
		DetailSubtitle:     "td.rowhead:contains('副标题') + td",
	},
	DetailParser: &v2.DetailParserConfig{
		TimeLayout: "2006-01-02 15:04:05",
		DiscountMapping: map[string]v2.DiscountLevel{
			"free":          v2.DiscountFree,
			"twoup":         v2.Discount2xUp,
			"twoupfree":     v2.Discount2xFree,
			"thirtypercent": v2.DiscountPercent30,
			"halfdown":      v2.DiscountPercent50,
			"twouphalfdown": v2.Discount2x50,
		},
		HRKeywords:       []string{"hitandrun", "hit_run.gif", "Hit and Run", "Hit & Run"},
		TitleSelector:    "input[name='torrent_name']",
		IDSelector:       "input[name='detail_torrent_id']",
		DiscountSelector: "h1 font.free, h1 font[class]",
		EndTimeSelector:  "h1 span[title]",
		SizeSelector:     "td.rowhead:contains('基本信息')",
		SizeRegex:        `大小[：:]\s*([\d.]+)\s*(GB|MB|KB|TB)`,
	},
}

func init() {
	v2.RegisterSiteDefinition(BaoziDefinition)
}
