package definitions

import (
	v2 "github.com/sunerpy/pt-tools/site/v2"
)

// HDUPTDefinition 是 HDU（pt.hdupt.com）的站点定义：影视为主的综合站，页脚写着「UpxinPT 2.0.0 · 基于 NexusPHP v1.5 beta 5」，
// 是改过的旧版 NexusPHP。登录页要填图片验证码，所以只用 Cookie。按 issue #1028 报告人 2026-12-14 用扩展采集的页面（简体界面）适配：
//   - pt.upxin.net 是站点自己的只走 IPv4 的地址：详情页「Direct DL URL」一行给了 pt.upxin.net（仅支持 IPv4）与
//     pt.hdupt.com（IPv4 与 IPv6）两个下载地址，页面上的图片、论坛帖子链接也在 pt.upxin.net 上；两个都登记，pt.hdupt.com 在前
//   - 登录 Cookie 是 c_secure_uid、c_secure_pass、c_secure_tracker_ssl 这一套
//   - 列表是 table.torrents，标题格里套着 table.torrentname：封面缩略图（td.hdu-cover，也链到详情页）、分类小标签与标题、
//     下载与收藏三格。标题链接带 title（长标题在页面上截短成「..」），副标题是 <br /> 之后的裸文字
//   - 促销按 pro_* 图标认：样本里有免费、2X 免费、2X、30%、50%、2X 50%；限时促销的结束时间在图标的 onmouseover 提示里，
//     50% 是永久的（规则页「促销时限」），没有结束时间。只看免费是 spstate=2（样本 search-free 就是这一页），8 是「永久免费」
//   - 详情页 h1 只写 [<font class='free'>免费</font>]，不写剩余时间（列表上同一个种子写着）：取详情时到免费列表第一页按编号补结束时间
//   - 个人页「传输」一格有分享率与上传、下载量（没有实际上传下载）；「做种 体积 Seeding Size」一行是做种体积，与做种列表
//     （getusertorrentlistajax.php）各行加起来一样，不再请求做种列表；没有做种积分。魔力值页只有一句「你当前每小时能获取…个魔力值」
//   - 时间都是北京时间：「最近动向」与采集时刻差不到一分钟，RSS 的 pubDate 写的是 +0800
//
// 签到：首页用户栏有「[签到]」，点了以后页面脚本（common.js 的 qiandao）向 added.php POST action=qiandao，把站点回的文字当成
// 这次得到的魔力值显示出来，并把入口换成「[已签到]」。签到的回执、当天已经签到时首页这一块与再次提交时站点回什么都没有采集到，
// 认不出成功和已签到，所以先不自动签到。
//
// H&R：整站 H&R。规则页「保种规则」：所有完成下载的种子，分享率应达到 1:1，未达标的应在两周内累计保种 72 小时；每一页顶部也写着
// 「单种分享率达到1:1或者在两周内做种三天」。种子列表与详情页上没有单独的 H&R 标记，按整站 72 小时保护（分享率 1:1 这一条由
// 站点设置里的「H&R 上传量达标」表达）。
//
// 没核实的：签到；访问网页算不算规则里的「登录」（未封存的账号连续 120 天不登录删号）；除 Power User 外各等级在个人页上的写法
// （样本里是 title="初窥门径power"）。
var HDUPTDefinition = &v2.SiteDefinition{
	ID:          "hdupt",
	Name:        "HDU",
	Aka:         []string{"HDUPT", "UPXIN", "好多油"},
	Description: "影视为主的综合站（pt.hdupt.com）",
	Schema:      v2.SchemaNexusPHP,
	URLs:        []string{"https://pt.hdupt.com/", "https://pt.upxin.net/"},
	FaviconURL:  "https://pt.hdupt.com/favicon.ico",
	AuthMethod:  v2.AuthMethodCookie,
	Attendance: &v2.AttendanceConfig{
		Unsupported: "HDU 的签到由首页「[签到]」提交到 added.php，签到回执和当天已签到时的页面没有采集到，暂不支持自动签到，请在网页上签到",
	},
	TimezoneOffset: "+0800",
	RateLimit:      0.5,
	RateBurst:      2,
	// 规则页「保种规则」：所有完成下载的种子分享率应达到 1:1，未达标的两周内累计保种 72 小时
	HREnabled:       true,
	HRSeedTimeHours: 72,
	// 详情页 h1 只写「免费」、不写剩余时间，结束时间只在列表图标的提示里：取详情时到免费列表第一页补
	DetailFreeEndFromList: true,
	UserInfo: &v2.UserInfoConfig{
		PickLast:     []string{"id"},
		RequestDelay: 500,
		Process: []v2.UserInfoProcess{
			{
				RequestConfig: v2.RequestConfig{URL: "/index.php", ResponseType: "document"},
				Fields:        []string{"id", "name", "seeding", "leeching"},
			},
			{
				RequestConfig: v2.RequestConfig{URL: "/userdetails.php", ResponseType: "document"},
				Assertion:     map[string]string{"id": "params.id"},
				Fields: []string{
					"uploaded", "downloaded", "ratio", "levelName", "bonus",
					"seedingSize", "joinTime", "lastAccessAt",
				},
			},
			{
				RequestConfig: v2.RequestConfig{URL: "/mybonus.php", ResponseType: "document"},
				Fields:        []string{"bonusPerHour"},
			},
		},
		Selectors: map[string]v2.FieldSelector{
			// 用户栏：欢迎回来, <a  href="userdetails.php?id=…" class='PowerUser_Name'><b>用户名</b></a>；
			// 首页下方「ONLINE HDUer」里别人的链接不在 #info_block 里
			"id": {
				Selector: []string{
					"#info_block a[href*='userdetails.php'][class*='_Name']",
					"#info_block a[href*='userdetails.php']",
				},
				Attr:    "href",
				Filters: []v2.Filter{{Name: "querystring", Args: []any{"id"}}},
			},
			"name": {
				Selector: []string{
					"#info_block a[href*='userdetails.php'][class*='_Name'] b",
					"#info_block a[href*='userdetails.php']",
				},
			},
			// 「当前活动：<img class="arrowup" … />3  <img class="arrowdown" … />1」
			"seeding": {
				Selector: []string{"#info_block"},
				Attr:     "html",
				Filters: []v2.Filter{
					{Name: "regex", Args: []any{`class="arrowup"[^>]*/?>\s*(\d+)`}},
					{Name: "parseNumber"},
				},
			},
			"leeching": {
				Selector: []string{"#info_block"},
				Attr:     "html",
				Filters: []v2.Filter{
					{Name: "regex", Args: []any{`class="arrowdown"[^>]*/?>\s*(\d+)`}},
					{Name: "parseNumber"},
				},
			},
			// 个人页「传输」一格：<strong>上传量</strong>:  250.00 GB
			"uploaded": {
				Selector: []string{"td.rowhead:contains('传输') + td"},
				Attr:     "html",
				Filters: []v2.Filter{
					{Name: "regex", Args: []any{`<strong>上传量</strong>[：:\s\p{Zs}]*([\d.,]+[\s\p{Zs}]*[KMGTPE]?i?B)`}},
					{Name: "parseSize"},
				},
			},
			"downloaded": {
				Selector: []string{"td.rowhead:contains('传输') + td"},
				Attr:     "html",
				Filters: []v2.Filter{
					{Name: "regex", Args: []any{`<strong>下载量</strong>[：:\s\p{Zs}]*([\d.,]+[\s\p{Zs}]*[KMGTPE]?i?B)`}},
					{Name: "parseSize"},
				},
			},
			// <strong>分享率</strong>:  <font color="">2.500</font>。分享率不到 1 时 font 带颜色值，标签与数值之间只跳过标签、空白和冒号；
			// 不接 parseNumber：分享率由 parseRatio 解析，它认得无穷的写法
			"ratio": {
				Selector: []string{"td.rowhead:contains('传输') + td"},
				Attr:     "html",
				Filters: []v2.Filter{
					{Name: "regex", Args: []any{`<strong>分享率</strong>(?:<[^>]*>|[\s\p{Zs}：:])*([\d.,]+|无限|無限|∞|[Ii]nf\.?)`}},
				},
			},
			// <img alt="初窥门径power" title="初窥门径power" src="pic/power.gif" />：照站点写的记下，等级表的 NameAka 认得出
			"levelName": {
				Selector: []string{"td.rowhead:contains('等级') + td > img[title]", "td.rowhead:contains('等级') + td img[title]"},
				Attr:     "title",
			},
			// 「魔力值」一行：12345.6（「捐赠魔力」一行不带「值」字，不会被选上）
			"bonus": {
				Selector: []string{"td.rowhead:contains('魔力值') + td"},
				Filters:  []v2.Filter{{Name: "parseNumber"}},
			},
			// 「做种   体积<br>Seeding Size」一行：64.50 GB，等于做种列表各行大小的合计
			"seedingSize": {
				Selector: []string{"td.rowhead:contains('Seeding Size') + td", "td.rowhead:contains('体积') + td"},
				Filters:  []v2.Filter{{Name: "parseSize"}},
			},
			"joinTime": {
				Selector: []string{"td.rowhead:contains('加入日期') + td"},
				Filters: []v2.Filter{
					{Name: "regex", Args: []any{`(\d{4}-\d{2}-\d{2}\s+\d{2}:\d{2}:\d{2})`}},
					{Name: "parseTime"},
				},
			},
			// 「最近动向」是访问网页的时间
			"lastAccessAt": {
				Selector: []string{"td.rowhead:contains('最近动向') + td"},
				Filters: []v2.Filter{
					{Name: "regex", Args: []any{`(\d{4}-\d{2}-\d{2}\s+\d{2}:\d{2}:\d{2})`}},
					{Name: "parseTime"},
				},
			},
			// 魔力值页只有一句「你当前每小时能获取6.512个魔力值 (A = 98.7)」，括号里的 A 值不是时魔
			"bonusPerHour": {
				Selector: []string{"#outer", "body"},
				Filters: []v2.Filter{
					{Name: "regex", Args: []any{`(?:你当前每小时能获取|你當前每小時能獲取)\s*([\d.,]+)\s*个?魔力值`}},
					{Name: "parseNumber"},
				},
			},
		},
	},
	Selectors: &v2.SiteSelectors{
		TableRows: "table.torrents > tbody > tr:has(table.torrentname), table.torrents > tr:has(table.torrentname)",
		// 封面缩略图那一格也链到详情页（没有 title、没有文字），标题链接带 title
		Title:     "table.torrentname a[title][href*='details.php']",
		TitleLink: "table.torrentname a[title][href*='details.php']",
		// 副标题是标题那一格里 <br /> 之后的裸文字
		SubtitleSelector: &v2.FieldSelector{
			Selector: []string{"table.torrentname td.embedded:has(a[title][href*='details.php'])"},
			Attr:     "html",
			Filters: []v2.Filter{
				{Name: "regex", Args: []any{`(?s)<br\s*/?>\s*([^<]+)`}},
				// 走 html 取值会保留实体编码，需手动还原；&amp; 必须最后替换以避免二次解码
				{Name: "replace", Args: []any{"&#39;", "'"}},
				{Name: "replace", Args: []any{"&#34;", `"`}},
				{Name: "replace", Args: []any{"&quot;", `"`}},
				{Name: "replace", Args: []any{"&lt;", "<"}},
				{Name: "replace", Args: []any{"&gt;", ">"}},
				{Name: "replace", Args: []any{"&nbsp;", " "}},
				{Name: "replace", Args: []any{"&amp;", "&"}},
				{Name: "trim"},
			},
		},
		// 列序：1 类型 2 标题 3 评论数 4 存活时间 5 大小 6 种子数 7 下载数 8 完成数 9 发布者
		Size:     "td.rowfollow:nth-child(5)",
		Seeders:  "td.rowfollow:nth-child(6)",
		Leechers: "td.rowfollow:nth-child(7)",
		Snatched: "td.rowfollow:nth-child(8)",
		// 不设 DiscountEndTime：结束时间交给驱动从图标的 onmouseover 提示里取（图标后面「(剩余时间：…)」里的时间与提示里的一样）
		DiscountIcon:       "img.pro_free, img.pro_free2up, img.pro_2up, img.pro_50pctdown, img.pro_50pctdown2up, img.pro_30pctdown",
		DownloadLink:       "a[href*='download.php']",
		Category:           "td.rowfollow:nth-child(1) img[alt]",
		UploadTime:         "td.rowfollow:nth-child(4) span[title]",
		DetailDownloadLink: "td.rowhead:contains('下载') + td a[href*='download.php']",
		DetailSubtitle:     "td.rowhead:contains('副标题') + td",
	},
	DetailParser: &v2.DetailParserConfig{
		TimeLayout: "2006-01-02 15:04:05",
		// 详情页 h1 的类名：样本里是 free；其余按列表图标提示里的类名（twoupfree、twoup、twouphalfdown、thirtypercent）
		// 与上游 NexusPHP 的 halfdown
		DiscountMapping: map[string]v2.DiscountLevel{
			"free":          v2.DiscountFree,
			"twoup":         v2.Discount2xUp,
			"twoupfree":     v2.Discount2xFree,
			"thirtypercent": v2.DiscountPercent30,
			"halfdown":      v2.DiscountPercent50,
			"twouphalfdown": v2.Discount2x50,
		},
		TitleSelector: "input[name='torrent_name']",
		IDSelector:    "input[name='detail_torrent_id']",
		// h1：标题&nbsp;&nbsp;&nbsp; <b>[<font class='free' >免费</font>]</b>
		DiscountSelector: "h1 font[class]",
		EndTimeSelector:  "h1 font span[title]",
		// 「<b><b>大小：</b></b>178.73 GB&nbsp;&nbsp;&nbsp;<b>类型:</b>」；ParseSizeMB 读 SizeSelector 的 .Next()，指向标签格本身
		SizeSelector: "td.rowhead:contains('基本信息')",
		SizeRegex:    `大小[：:][^\d]*([\d.]+)[\s\x{00a0}]*(TiB|TB|GiB|GB|MiB|MB|KiB|KB)`,
	},
	LevelRequirements: hduptLevelRequirements,
}

// hduptLevelRequirements 按常见问题「提升和降级又是怎样被执行的呢？」（2026-12-14 采集）：注册周数、下载量与分享率三项都要满足
// （分享率写的是「大于」，这里按不低于算）；分享率低于降级线时降级。每一级的站内名字写在「不同的用户等级代表了什么含义？」里，
// 个人页上的写法是 title="初窥门径power"（只核对了 Power User），NameAka 写成「中文名 英文名」，「初窥门径」「初窥门径power」
// 「初窥门径(Power User)」都认得出。账号保留规则在规则页总则里：Veteran User 及以上永久保留，Elite User 及以上封存后不删；
// 封存的账号连续 365 天、未封存的 120 天不登录删号，上传下载都是 0 的账号 3 天不登录删号。
var hduptLevelRequirements = []v2.SiteLevelRequirement{
	{
		ID: 1, Name: "User", NameAka: []string{"初学乍练", "初学乍练 User", "初学乍练(User)"},
		Privilege: "新用户的默认级别",
	},
	{
		ID: 2, Name: "Power User", NameAka: []string{"初窥门径 Power User", "初窥门径(Power User)"},
		Interval: "P4W", Downloaded: "50GB", Ratio: 2,
		Privilege: "分享率低于 1.8 降级；可以发送邀请",
	},
	{
		ID: 3, Name: "Elite User", NameAka: []string{"略有小成 Elite User", "略有小成(Elite User)"},
		Interval: "P8W", Downloaded: "120GB", Ratio: 2.5,
		Privilege: "分享率低于 2.3 降级；封存账号后不会被删除",
	},
	{
		ID: 4, Name: "Crazy User", NameAka: []string{"驾轻就熟 Crazy User", "驾轻就熟(Crazy User)"},
		Interval: "P15W", Downloaded: "300GB", Ratio: 3,
		Privilege: "分享率低于 2.8 降级；得到一个邀请名额",
	},
	{
		ID: 5, Name: "Insane User", NameAka: []string{"渐入佳境 Insane User", "渐入佳境(Insane User)"},
		Interval: "P25W", Downloaded: "500GB", Ratio: 3.85,
		Privilege: "分享率低于 3.65 降级；得到一个邀请名额",
	},
	{
		ID: 6, Name: "Veteran User", NameAka: []string{"炉火纯青 Veteran User", "炉火纯青(Veteran User)"},
		Interval: "P40W", Downloaded: "750GB", Ratio: 5.95,
		Privilege: "分享率低于 5.75 降级；得到一个邀请名额；账号永久保留",
	},
	{
		ID: 7, Name: "Extreme User", NameAka: []string{"登峰造极 Extreme User", "登峰造极(Extreme User)"},
		Interval: "P60W", Downloaded: "1TB", Ratio: 6.55,
		Privilege: "分享率低于 6.35 降级；得到一个邀请名额",
	},
	{
		ID: 8, Name: "Ultimate User", NameAka: []string{"举世无双 Ultimate User", "举世无双(Ultimate User)"},
		Interval: "P80W", Downloaded: "1.5TB", Ratio: 7.05,
		Privilege: "分享率低于 6.85 降级；得到两个邀请名额",
	},
	{
		ID: 9, Name: "Nexus Master", NameAka: []string{"超凡入圣 Nexus Master", "超凡入圣(Nexus Master)"},
		Interval: "P100W", Downloaded: "3TB", Ratio: 8.85,
		Privilege: "分享率低于 8.65 降级；得到三个邀请名额",
	},
	{
		ID: v2.MinVipLevelID, Name: "VIP", NameAka: []string{"贵宾", "贵宾(VIP)"},
		GroupType: v2.LevelGroupVIP,
		Privilege: "由管理员分配；免除自动降级",
	},
	{
		ID: v2.MinManagerLevelID, Name: "Retiree", NameAka: []string{"养老族", "养老族(Retiree)"},
		GroupType: v2.LevelGroupManager,
		Privilege: "退休后的管理组成员",
	},
	{
		ID: v2.MinManagerLevelID + 1, Name: "Uploader", NameAka: []string{"发布员", "发布员(Uploader)"},
		GroupType: v2.LevelGroupManager,
		Privilege: "免除自动降级",
	},
	{
		ID: v2.MinManagerLevelID + 2, Name: "Moderator", NameAka: []string{"总版主", "总版主(Moderator)"},
		GroupType: v2.LevelGroupManager,
	},
	{
		ID: v2.MinManagerLevelID + 3, Name: "Administrator", NameAka: []string{"管理员", "管理员(Administrator)"},
		GroupType: v2.LevelGroupManager,
	},
}

func init() {
	v2.RegisterSiteDefinition(HDUPTDefinition)
}
