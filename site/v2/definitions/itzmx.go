package definitions

import (
	v2 "github.com/sunerpy/pt-tools/site/v2"
)

// ITZMXDefinition 是 PT分享站（pt.itzmx.com）的站点定义：页面标题与页脚都写「PT分享站 - itzmx.com」，页脚写着 Powered by NexusPHP，
// 是服务端渲染的旧版 NexusPHP。登录页要填图片验证码，所以只用 Cookie。按 issue #988 报告人 2026-12-02 用扩展采集的页面
// （简体界面）适配，报告人的账号刚注册，上传、下载、魔力值、做种都是 0：
//   - 登录 Cookie 是 c_secure_uid、c_secure_pass、c_secure_tracker_ssl 这一套（另有 c_secure_login、c_secure_ssl）
//   - 列表是 table.torrents，9 列：类型、标题、评论数、存活时间、大小、种子数、下载数、完成数、发布者。标题格里套着
//     table.torrentname：标题链接带 title（长标题在页面上截短成「..」），副标题是 <br /> 之后的裸文字（有的种子没有副标题）
//   - 促销按 pro_* 图标认：样本里只有免费、2X 免费与 2X，图标没有 onmouseover 提示，列表和详情页都不写结束时间，
//     按「结束时间未知」处理。规则页另写了 50% 下载与 50%&2X，「优惠」下拉框里还有 30%，这三种按上游 NexusPHP 的类名认。
//     只看免费是 spstate=2（样本 search-free 就是这一页）
//   - 详情页没有 torrent_name、detail_torrent_id 隐藏域：标题取 h1#top，编号取快速评论表单的 input[name='pid']，
//     h1 后面是 [<font class='free'>免费</font>]，大小在「基本信息」一行
//   - 个人页「传输」一格只有上传量与下载量（下载量是 0 时 NexusPHP 不显示分享率）；分享率取每一页用户栏的「分享率：」，
//     没有流量时写「---」。没有实际上传下载、没有做种积分；做种体积按 NexusPHP 的做种列表（getusertorrentlistajax.php）读，
//     采集时列表是「没有记录」。魔力值页有「你当前每小时能获取…个魔力值」一句，采集时是 0
//   - 时间都是北京时间：首页「当前时间：23:17」与采集时刻（15:17 UTC）一致，列表的发布时间与存活时间对得上
//
// 签到：首页导航、用户栏、常见问题、规则页都没有签到入口，魔力值页列的获取方式里也没有签到。
//
// H&R：规则页与常见问题都没有 H&R 条款，列表与详情页也没有 H&R 标记，不按 H&R 处理。
//
// 没核实的：上传、下载、分享率、魔力值、时魔不为 0 时页面上的写法（按 NexusPHP 通用写法解析）；做种列表有种子时的样子；
// 除 User 外各等级在个人页上的写法（样本里是 title="(士兵)User"）；促销什么时候结束；访问网页算不算规则里的「登录」。
var ITZMXDefinition = &v2.SiteDefinition{
	ID:          "itzmx",
	Name:        "PT分享站",
	Aka:         []string{"itzmx", "PT分享站 - itzmx.com"},
	Description: "综合站（pt.itzmx.com），影视、动画、音乐与软件",
	Schema:      v2.SchemaNexusPHP,
	URLs:        []string{"https://pt.itzmx.com/"},
	FaviconURL:  "https://pt.itzmx.com/favicon.ico",
	AuthMethod:  v2.AuthMethodCookie,
	Attendance: &v2.AttendanceConfig{
		Unsupported: "PT分享站的页面上没有找到签到入口（首页导航和用户栏都没有，魔力值页列的获取方式里也没有签到），pt-tools 不自动签到",
	},
	TimezoneOffset: "+0800",
	RateLimit:      0.5,
	RateBurst:      2,
	UserInfo: &v2.UserInfoConfig{
		PickLast:     []string{"id"},
		RequestDelay: 500,
		Process: []v2.UserInfoProcess{
			{
				RequestConfig: v2.RequestConfig{URL: "/index.php", ResponseType: "document"},
				Fields:        []string{"id", "name", "ratio", "seeding", "leeching"},
			},
			{
				RequestConfig: v2.RequestConfig{URL: "/userdetails.php", ResponseType: "document"},
				Assertion:     map[string]string{"id": "params.id"},
				Fields:        []string{"uploaded", "downloaded", "levelName", "bonus", "joinTime", "lastAccessAt"},
			},
			{
				RequestConfig: v2.RequestConfig{URL: "/mybonus.php", ResponseType: "document"},
				Fields:        []string{"bonusPerHour"},
			},
		},
		Selectors: map[string]v2.FieldSelector{
			// 用户栏：欢迎回来, <a  href="userdetails.php?id=…" class='User_Name'><b>用户名</b></a>；类名随等级变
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
			// 用户栏「<font class="color_ratio">分享率：</font> ---」：没有流量时是 ---（按 0 记），只上传没下载时 NexusPHP 写 Inf.，
			// 分享率不到 1 时数值包在 <font color="…"> 里，所以只跳过标签与空白。不接 parseNumber：分享率由 parseRatio 解析，它认得无穷
			"ratio": {
				Selector: []string{"#info_block"},
				Attr:     "html",
				Filters: []v2.Filter{
					{Name: "regex", Args: []any{`分享率[：:]\s*</font>(?:<[^>]*>|[\s\p{Zs}])*([\d.,]+|无限|無限|∞|[Ii]nf\.?|---)`}},
				},
			},
			// 「当前活动：<img class="arrowup" … />0  <img class="arrowdown" … />0」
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
			// 个人页「传输」一格：<strong>上传量</strong>:  0.00 KB … <strong>下载量</strong>:  0.00 KB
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
			// <img alt="(士兵)User" title="(士兵)User" src="pic/user.gif" />：照站点写的记下，等级表里写了同样的名字
			"levelName": {
				Selector: []string{"td.rowhead:contains('等级') + td > img[title]", "td.rowhead:contains('等级') + td img[title]"},
				Attr:     "title",
			},
			// 「魔力值」一行：0.0
			"bonus": {
				Selector: []string{"td.rowhead:contains('魔力值') + td"},
				Filters:  []v2.Filter{{Name: "parseNumber"}},
			},
			"joinTime": {
				Selector: []string{"td.rowhead:contains('加入日期') + td"},
				Filters: []v2.Filter{
					{Name: "regex", Args: []any{`(\d{4}-\d{2}-\d{2}\s+\d{2}:\d{2}:\d{2})`}},
					{Name: "parseTime"},
				},
			},
			// 「最近动向」是访问网页的时间（「最近动向(地点)」那一行是空的，不含日期，正则取不到）
			"lastAccessAt": {
				Selector: []string{"td.rowhead:contains('最近动向') + td"},
				Filters: []v2.Filter{
					{Name: "regex", Args: []any{`(\d{4}-\d{2}-\d{2}\s+\d{2}:\d{2}:\d{2})`}},
					{Name: "parseTime"},
				},
			},
			// 魔力值页公式说明后面的「你当前每小时能获取0个魔力值 (A = 0)」，括号里的 A 值不是时魔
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
		// 标题链接带 title：长标题在页面上截短成「..」，完整的在 title 里
		Title:     "table.torrentname a[title][href*='details.php']",
		TitleLink: "table.torrentname a[title][href*='details.php']",
		// 副标题是标题那一格里 <br /> 之后的裸文字；没有副标题的种子那一格里没有 <br />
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
		// 图标没有 onmouseover 提示，结束时间为空（未知）
		DiscountIcon:       "img.pro_free, img.pro_free2up, img.pro_2up, img.pro_50pctdown, img.pro_50pctdown2up, img.pro_30pctdown",
		DownloadLink:       "a[href*='download.php']",
		Category:           "td.rowfollow:nth-child(1) img[alt]",
		UploadTime:         "td.rowfollow:nth-child(4) span[title]",
		DetailDownloadLink: "td.rowhead:contains('下载') + td a[href*='download.php']",
		DetailSubtitle:     "td.rowhead:contains('副标题') + td",
	},
	DetailParser: &v2.DetailParserConfig{
		TimeLayout: "2006-01-02 15:04:05",
		// 详情页 h1 的类名：样本里是 free；其余按上游 NexusPHP 的类名
		DiscountMapping: map[string]v2.DiscountLevel{
			"free":          v2.DiscountFree,
			"twoup":         v2.Discount2xUp,
			"twoupfree":     v2.Discount2xFree,
			"thirtypercent": v2.DiscountPercent30,
			"halfdown":      v2.DiscountPercent50,
			"twouphalfdown": v2.Discount2x50,
		},
		// 详情页没有隐藏域：标题取 h1#top 文本（共享解析器会剥离尾部 [免费] 促销标记），种子编号取快速评论表单的 input[name='pid']
		TitleSelector:    "h1#top",
		IDSelector:       "input[name='pid']",
		DiscountSelector: "h1#top font[class]",
		// 详情页不写剩余时间；限定在 h1 里找，不会误取「下载」一行的发布时间与「热度表」的最近活动
		EndTimeSelector: "h1#top span[title]",
		// 「<b><b>大小：</b></b>68.32 MB&nbsp;&nbsp;&nbsp;<b>类型:</b>」；ParseSizeMB 读 SizeSelector 的 .Next()，指向标签格本身
		SizeSelector: "td.rowhead:contains('基本信息')",
		SizeRegex:    `大小[：:][^\d]*([\d.]+)[\s\x{00a0}]*(TiB|TB|GiB|GB|MiB|MB|KiB|KB)`,
	},
	LevelRequirements: itzmxLevelRequirements,
}

// itzmxLevelRequirements 按常见问题「不同的用户等级代表了什么含义？」「提升和降级又是怎样被执行的呢？」（2026-12-02 采集）：
// 注册周数、下载量与分享率三项都要满足（分享率写的是「大于」，这里按不低于算），分享率低于降级线时降级。站内名字是
// 「(士兵)User」「(排长)Power User」这样的写法，个人页等级图标的 title 也是这样（只核对了 User）。账号保留规则在规则页总则里：
// Veteran User 及以上永久保留，Elite User 及以上封存后不删；封存的账号连续 300 天、未封存的 90 天不登录删号，
// 上传下载都是 0 的账号注册满 7 天删号。
var itzmxLevelRequirements = []v2.SiteLevelRequirement{
	{
		ID: 0, Name: "(俘虏)Peasant", NameAka: []string{"俘虏", "Peasant"},
		Privilege: "降级用户：下载超过 10GB 且分享率低于 1.0（100GB 低于 1.2、200GB 低于 1.4、400GB 低于 1.6、800GB 低于 1.8）时降为本级，3 天内不提升分享率会被踢",
	},
	{ID: 1, Name: "(士兵)User", NameAka: []string{"士兵", "User"}, Privilege: "新用户的默认级别"},
	{
		ID: 2, Name: "(排长)Power User", NameAka: []string{"排长", "Power User"},
		Interval: "P5W", Downloaded: "100GB", Ratio: 2,
		Privilege: "分享率低于 1.9 降级；可以直接发布种子、查看 NFO、请求续种、发送邀请",
	},
	{
		ID: 3, Name: "(连长)Elite User", NameAka: []string{"连长", "Elite User"},
		Interval: "P5W", Downloaded: "200GB", Ratio: 2.5,
		Privilege: "分享率低于 2.4 降级；封存账号后不会被删除",
	},
	{
		ID: 4, Name: "(营长)Crazy User", NameAka: []string{"营长", "Crazy User"},
		Interval: "P10W", Downloaded: "400GB", Ratio: 3,
		Privilege: "分享率低于 2.9 降级；做种、下载、发布时可以匿名",
	},
	{
		ID: 5, Name: "(团长)Insane User", NameAka: []string{"团长", "Insane User"},
		Interval: "P10W", Downloaded: "800GB", Ratio: 3.5,
		Privilege: "分享率低于 3.4 降级；得到一个邀请名额，可以查看普通日志",
	},
	{
		ID: 6, Name: "(旅长)Veteran User", NameAka: []string{"旅长", "Veteran User"},
		Interval: "P10W", Downloaded: "2000GB", Ratio: 4,
		Privilege: "分享率低于 3.9 降级；得到一个邀请名额；账号永久保留",
	},
	{
		ID: 7, Name: "(师长)Extreme User", NameAka: []string{"师长", "Extreme User"},
		Interval: "P52W", Downloaded: "8000GB", Ratio: 5,
		Privilege: "分享率低于 4.9 降级；得到一个邀请名额，可以更新过期的外部信息",
	},
	{
		ID: 8, Name: "(军长)Ultimate User", NameAka: []string{"军长", "Ultimate User"},
		Interval: "P104W", Downloaded: "12000GB", Ratio: 5.5,
		Privilege: "分享率低于 5.4 降级；得到一个邀请名额",
	},
	{
		ID: 9, Name: "(司令)Nexus Master", NameAka: []string{"司令", "Nexus Master"},
		Interval: "P156W", Downloaded: "16000GB", Ratio: 6,
		Privilege: "分享率低于 5.9 降级；得到一个邀请名额",
	},
	{
		ID: v2.MinVipLevelID, Name: "贵宾(VIP)", NameAka: []string{"贵宾", "VIP"},
		GroupType: v2.LevelGroupVIP,
		Privilege: "由管理员分配；和 Nexus Master 权限相同，免除自动降级",
	},
	{
		ID: v2.MinManagerLevelID, Name: "养老族(Retiree)", NameAka: []string{"养老族", "Retiree"},
		GroupType: v2.LevelGroupManager,
		Privilege: "退休后的管理组成员",
	},
	{
		ID: v2.MinManagerLevelID + 1, Name: "发布员(Uploader)", NameAka: []string{"发布员", "Uploader"},
		GroupType: v2.LevelGroupManager,
		Privilege: "免除自动降级",
	},
	{
		ID: v2.MinManagerLevelID + 2, Name: "总版主(Moderator)", NameAka: []string{"总版主", "Moderator"},
		GroupType: v2.LevelGroupManager,
	},
	{
		ID: v2.MinManagerLevelID + 3, Name: "管理员(Administrator)", NameAka: []string{"管理员", "Administrator"},
		GroupType: v2.LevelGroupManager,
	},
	{
		ID: v2.MinManagerLevelID + 4, Name: "维护开发员(Sysop)", NameAka: []string{"维护开发员", "Sysop"},
		GroupType: v2.LevelGroupManager,
	},
	{
		ID: v2.MinManagerLevelID + 5, Name: "主管(Staff Leader)", NameAka: []string{"主管", "Staff Leader"},
		GroupType: v2.LevelGroupManager,
	},
}

func init() {
	v2.RegisterSiteDefinition(ITZMXDefinition)
}
