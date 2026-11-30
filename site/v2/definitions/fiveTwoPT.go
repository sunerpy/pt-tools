package definitions

import (
	v2 "github.com/sunerpy/pt-tools/site/v2"
)

// FiveTwoPTDefinition 是 52PT（52pt.site）的站点定义：NexusPHP，CHD 模板，简体界面。
//
// 2026-11-26 按 issue #937 的采集核对（首页、种子列表、免费列表、详情、个人页、魔力值、H&R、规则、常见问题、RSS）：
//   - 签到：页头不再有 bakatest.php，只有下拉菜单里的「做种会员签到处」。签到前它是 a#game，地址每隔一段时间换一个
//     （52bakatest0818.php、bakatestfinal.php……），签到页要过 Cloudflare 人机验证（Turnstile）再提交；签到以后
//     换成 nebuirobot.php（这个地址 404）。issue 反馈要做种数量够才能签到，门槛没有核实。签到前的页面与回执这次没采到，
//     入口与人机验证的说法来自两份第三方签到插件的实测记录，与这次采到的签到以后的页头一致。pt-tools 过不了人机验证，
//     标为不支持，不再请求 bakatest.php。
//   - 列表：副标题是 <br /> 后面的裸文字，前面一串 inline-block 的 span 是标签（官组、简繁……）；没有优惠的种子标题后面
//     是写着 100% 的黑色 span（黑种），不是副标题也不是优惠。行背景 thirtypercentdown_bg 是置顶，不是 30%。
//   - 详情页 h1 写着「[Free（下载量不统计）]」这类促销文字，标题取「上传字幕」表单里的隐藏域；大小在「基本信息」那一格。
//   - 个人页「传输」一格写分享率、上传量、下载量；「BT时间」一格的「做种/下载时间比率」是做种时间与下载时间之比，不是分享率。
var FiveTwoPTDefinition = &v2.SiteDefinition{
	ID:          "52pt",
	Name:        "52PT",
	Aka:         []string{"我爱PT"},
	Description: "低调地在这个PT校园快乐成长 快乐分享",
	Schema:      v2.SchemaNexusPHP,
	// 原因会写进每日签到汇总，那里按 80 个字截断，后半句「请在网页上签到」要留得住
	Attendance: &v2.AttendanceConfig{
		Unsupported: "52PT 的签到入口改成首页「做种会员签到处」，签到页要过 Cloudflare 人机验证，pt-tools 不能自动签到，请在网页上签到",
	},
	URLs:           []string{"https://52pt.site/"},
	FaviconURL:     "https://52pt.site/favicon.ico",
	TimezoneOffset: "+0800",
	RateLimit:      0.5,
	RateBurst:      2,
	// H&R（faq.php「什么是我的H&R」）：全站种子下载完成都记一条，完成起 5 天内做种累计满 24 小时，或者这个种子的实际分享率
	// 达到 1，满足一条就达标；未达标满 4 条暂停下载，7 天不清除停用账号。VIP 不因 H&R 降级。分享率这一条可以在站点设置里
	// 把「H&R 上传量达标（倍）」填成 1。
	HREnabled:       true,
	HRSeedTimeHours: 24,
	UserInfo: &v2.UserInfoConfig{
		PickLast:     []string{"id"},
		RequestDelay: 500,
		Process: []v2.UserInfoProcess{
			{
				RequestConfig: v2.RequestConfig{URL: "/index.php", ResponseType: "document"},
				Fields:        []string{"id", "name", "seeding", "leeching", "bonus", "hnrUnsatisfied"},
			},
			{
				RequestConfig: v2.RequestConfig{URL: "/mybonus.php", ResponseType: "document"},
				Fields:        []string{"bonusPerHour"},
			},
			{
				RequestConfig: v2.RequestConfig{URL: "/userdetails.php", ResponseType: "document"},
				Assertion:     map[string]string{"id": "params.id"},
				Fields:        []string{"name", "uploaded", "downloaded", "ratio", "levelName", "joinTime", "lastAccessAt"},
			},
		},
		Selectors: map[string]v2.FieldSelector{
			"id": {
				Selector: []string{"a[href*='userdetails.php'][class*='Name']", "a.User_Name[href*='userdetails.php']", "#info_block a[href*='userdetails.php']", "a[href*='userdetails.php']"},
				Attr:     "href",
				Filters:  []v2.Filter{{Name: "querystring", Args: []any{"id"}}},
			},
			"name": {
				Selector: []string{"a[href*='userdetails.php'][class*='Name']", "a.User_Name[href*='userdetails.php']", "#info_block a[href*='userdetails.php']"},
			},
			"uploaded": {
				Selector: []string{"td.rowhead:contains('传输') + td", "td.rowhead:contains('傳輸') + td", "td.rowhead:contains('Transfer') + td", "td.rowhead:contains('上传量') + td", "td.rowhead:contains('上傳量') + td", "td.rowhead:contains('Uploaded') + td"},
				Attr:     "html",
				Filters: []v2.Filter{
					{Name: "regex", Args: []any{`上[传傳][量]?</strong>[：:\s]*\s*([\d.,]+\s*[KMGTP]?i?B)`}},
					{Name: "parseSize"},
				},
			},
			"downloaded": {
				Selector: []string{"td.rowhead:contains('传输') + td", "td.rowhead:contains('傳輸') + td", "td.rowhead:contains('Transfer') + td", "td.rowhead:contains('下载量') + td", "td.rowhead:contains('下載量') + td", "td.rowhead:contains('Downloaded') + td"},
				Attr:     "html",
				Filters: []v2.Filter{
					{Name: "regex", Args: []any{`下[载載][量]?</strong>[：:\s]*\s*([\d.,]+\s*[KMGTP]?i?B)`}},
					{Name: "parseSize"},
				},
			},
			// 分享率取页头「<font class="color_ratio">分享率：</font> 1.234」。个人页「传输」一格也写分享率，但只在下载量
			// 不为 0 时才写（上游 userdetails.php）；「BT时间」一格的「做种/下载时间比率」是做种时间与下载时间之比，不是分享率。
			// 只上传、没下载时页头按上游写「无限」，和 GameGamePT 一样折算成 9999999（52PT 上没采到这种页面）
			"ratio": {
				Selector: []string{"#info_block", "td.rowhead:contains('传输') + td", "td.rowhead:contains('傳輸') + td", "td.rowhead:contains('Transfer') + td"},
				Attr:     "html",
				Filters: []v2.Filter{
					{Name: "regex", Args: []any{`(?:分享率|Ratio)(?:<[^>]*>|[\s\p{Zs}：:])*([\d.,]+|无限|無限|∞|Inf|---)`}},
					{Name: "replace", Args: []any{"无限", "9999999"}},
					{Name: "replace", Args: []any{"無限", "9999999"}},
					{Name: "replace", Args: []any{"∞", "9999999"}},
					{Name: "replace", Args: []any{"Inf", "9999999"}},
					{Name: "parseNumber"},
				},
			},
			"levelName": {
				Selector: []string{"td.rowhead:contains('等级') + td > img", "td.rowhead:contains('等級') + td > img", "td.rowhead:contains('Class') + td > img", "td.rowhead:contains('等级') + td img"},
				Attr:     "title",
			},
			"bonus": {
				Selector: []string{"#info_block", "#info_block a[href*='mybonus.php']", "td.rowhead:contains('魔力值') + td", "td.rowhead:contains('Bonus') + td"},
				Attr:     "html",
				Filters: []v2.Filter{
					{Name: "regex", Args: []any{`(?:魔力值|Bonus)[^\d]*([\d.,]+)`}},
					{Name: "parseNumber"},
				},
			},
			// 时魔：魔力值页只有一句「你当前每小时能获取12.345个魔力值 (A = 678.9)」
			"bonusPerHour": {
				Selector: []string{"#outer", "body"},
				Filters: []v2.Filter{
					{Name: "regex", Args: []any{`(?:你當前每小時能獲取|你当前每小时能获取|您當前每小時能獲取|您当前每小时能获取)[^\d-]{0,20}([\d.,]+)`}},
					{Name: "parseNumber"},
				},
			},
			// 页头「【一键清除不达标H&R 考查中2/未达标1】」（链接到 myhr.php）：取「未达标」后面的数，「考查中」是还在 5 天里的
			"hnrUnsatisfied": {
				Selector: []string{"#info_block"},
				Attr:     "html",
				Filters: []v2.Filter{
					{Name: "regex", Args: []any{`未[达達][标標](?:<[^>]*>|\s)*(\d+)`}},
					{Name: "parseNumber"},
				},
			},
			"joinTime": {
				Selector: []string{"td.rowhead:contains('加入日期') + td", "td.rowhead:contains('Join') + td"},
				Filters: []v2.Filter{
					{Name: "split", Args: []any{" (", 0}},
					{Name: "parseTime"},
				},
			},
			// 个人页「最近动向」：2026-11-20 21:05:06 (5天前)；下一行「最近动向(地点)」是空的，取第一行
			"lastAccessAt": {
				Selector: []string{"td.rowhead:contains('最近动向') + td", "td.rowhead:contains('最近動向') + td", "td.rowhead:contains('Last access') + td"},
				Filters: []v2.Filter{
					{Name: "regex", Args: []any{`(\d{4}-\d{2}-\d{2}\s+\d{2}:\d{2}:\d{2})`}},
					{Name: "parseTime"},
				},
			},
			"seeding": {
				Selector: []string{"#info_block"},
				Attr:     "html",
				Filters: []v2.Filter{
					{Name: "regex", Args: []any{`class="arrowup"[^>]*/>\s*(?:做种数:)?(\d+)`}},
					{Name: "parseNumber"},
				},
			},
			"leeching": {
				Selector: []string{"#info_block"},
				Attr:     "html",
				Filters: []v2.Filter{
					{Name: "regex", Args: []any{`class="arrowdown"[^>]*/>\s*(?:下载数:)?(\d+)`}},
					{Name: "parseNumber"},
				},
			},
		},
	},
	Selectors: &v2.SiteSelectors{
		TableRows: "table.torrents > tbody > tr:has(table.torrentname), table.torrents > tr:has(table.torrentname)",
		Title:     "table.torrentname a[href*='details.php']",
		TitleLink: "table.torrentname a[href*='details.php']",
		// 副标题是标题格里 <br /> 后面的裸文字，前面 style 写着 inline-block 的 span 是标签（官组、Remux、简繁……），只取文字。
		// 没有 <br /> 时没有副标题，不能退回整格（那是标题）
		SubtitleSelector: &v2.FieldSelector{
			Selector: []string{"table.torrentname td.embedded"},
			Attr:     "html",
			Filters: []v2.Filter{
				{Name: "regex", Args: []any{`(?s)<br\s*/?>(.*)$`}},
				{Name: "regexReplace", Args: []any{`<span[^>]*inline-block[^>]*>[^<]*</span>`, ""}},
				{Name: "regexReplace", Args: []any{`<[^>]+>`, ""}},
				// 走 html 取值会保留实体编码，需手动还原；&amp; 必须最后替换以避免二次解码
				{Name: "replace", Args: []any{"&#39;", "'"}},
				{Name: "replace", Args: []any{"&#34;", `"`}},
				{Name: "replace", Args: []any{"&lt;", "<"}},
				{Name: "replace", Args: []any{"&gt;", ">"}},
				{Name: "replace", Args: []any{"&amp;", "&"}},
				{Name: "replace", Args: []any{"\u00a0", " "}},
				{Name: "trim"},
			},
		},
		Size:               "td.rowfollow:nth-child(5)",
		Seeders:            "td.rowfollow:nth-child(6)",
		Leechers:           "td.rowfollow:nth-child(7)",
		Snatched:           "td.rowfollow:nth-child(8)",
		DiscountIcon:       "img.pro_free, img.pro_free2up, img.pro_50pctdown, img.pro_30pctdown, img.pro_2up, img.pro_50pctdown2up",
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
		HRKeywords: []string{"hitandrun", "hit_run.gif", "Hit and Run", "Hit & Run", "H&R"},
		// h1 里标题后面跟着「[Free（下载量不统计）]」这类促销文字，标题与编号取「上传字幕」表单里的隐藏域
		TitleSelector:    "input[name='torrent_name']",
		IDSelector:       "input[name='detail_torrent_id']",
		DiscountSelector: "h1 font.free, h1 font[class]",
		EndTimeSelector:  "h1 span[title]",
		// 「基本信息」那一格的下一格：<b><b>大小：</b></b>53.92 GB&nbsp;&nbsp;&nbsp;<b>类型:</b>…
		SizeSelector: "td.rowhead:contains('基本信息')",
		SizeRegex:    `大小[：:]\s*([\d.]+)\s*(GB|MB|KB|TB)`,
	},
	LevelRequirements: fiveTwoPTLevelRequirements,
}

// fiveTwoPTLevelRequirements 按常见问题（faq.php「不同的用户等级代表了什么含义」「提升和降级又是怎样被执行的呢」，2026-11-26 读）：
// 注册周数、下载量、分享率都满足时自动升级（24 小时执行一次），分享率低于降级线自动降级。个人页显示的等级名是「(初中)Elite User」
// 这样的写法。
var fiveTwoPTLevelRequirements = []v2.SiteLevelRequirement{
	{
		ID: 0, Name: "(留校察看)Peasant", NameAka: []string{"留校察看", "Peasant"},
		Privilege: "降级用户：分享率不高于 0.2，或者下载超过 15GB 而分享率不高于 0.5（50GB 不高于 0.6、100GB 不高于 0.7、260GB 不高于 0.8、520GB 不高于 1.0）时降为本级，7 天内不回到默认级别会被封禁",
	},
	{ID: 1, Name: "(幼儿班)User", NameAka: []string{"幼儿班", "幼儿园", "User"}, Privilege: "新用户的默认级别"},
	{
		ID: 2, Name: "(小学)Power User", NameAka: []string{"小学", "Power User"},
		Interval: "P4W", Downloaded: "50GB", Ratio: 1.05,
		Privilege: "分享率低于 0.95 降级；得到一个邀请名额，可以查看 NFO、请求续种",
	},
	{
		ID: 3, Name: "(初中)Elite User", NameAka: []string{"初中", "Elite User"},
		Interval: "P8W", Downloaded: "120GB", Ratio: 1.55,
		Privilege: "分享率低于 1.45 降级；封存账号后不会被删除，超过三个月不活跃会被自动封禁",
	},
	{
		ID: 4, Name: "(高中)Crazy User", NameAka: []string{"高中", "Crazy User"},
		Interval: "P15W", Downloaded: "300GB", Ratio: 2.05,
		Privilege: "分享率低于 1.95 降级；得到两个邀请名额，做种、下载、发布时可以匿名",
	},
	{
		ID: 5, Name: "(中专)Insane User", NameAka: []string{"中专", "Insane User"},
		Interval: "P25W", Downloaded: "1536GB", Ratio: 2.55,
		Privilege: "分享率低于 2.45 降级；可以查看普通日志",
	},
	{
		ID: 6, Name: "(大专)Veteran User", NameAka: []string{"大专", "Veteran User"},
		Interval: "P40W", Downloaded: "2560GB", Ratio: 3.05,
		Privilege: "分享率低于 2.95 降级；得到三个邀请名额；不会被删除账号，但三个月不活跃会被自动封禁",
	},
	{
		ID: 7, Name: "(本科)Extreme User", NameAka: []string{"本科", "Extreme User"},
		Interval: "P60W", Downloaded: "3072GB", Ratio: 3.55,
		Privilege: "分享率低于 3.45 降级；可以更新过期的外部信息",
	},
	{
		ID: 8, Name: "(研究生)Ultimate User", NameAka: []string{"研究生", "Ultimate User"},
		Interval: "P80W", Downloaded: "4608GB", Ratio: 4.05,
		Privilege: "分享率低于 3.95 降级；得到五个邀请名额",
	},
	{
		ID: 9, Name: "(博士)Nexus Master", NameAka: []string{"博士", "Nexus Master"},
		Interval: "P100W", Downloaded: "5632GB", Ratio: 4.55,
		Privilege: "分享率低于 4.45 降级；得到十个邀请名额",
	},
	{
		ID: v2.MinVipLevelID, Name: "名誉校长(VIP)", NameAka: []string{"名誉校长", "VIP"},
		GroupType: v2.LevelGroupVIP,
		Privilege: "和博士（Nexus Master）权限相同，免除自动降级；VIP 期间不用清除 H&R，到期时一次清零",
	},
}

func init() {
	v2.RegisterSiteDefinition(FiveTwoPTDefinition)
}
