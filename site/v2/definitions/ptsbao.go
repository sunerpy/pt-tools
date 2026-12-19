package definitions

import (
	v2 "github.com/sunerpy/pt-tools/site/v2"
)

// PtsbaoDefinition 是烧包（ptsbao.club）的站点定义：影视为主的综合站，新版 NexusPHP（页脚「Powered by NexusPHP」，
// 登录页有图片验证码、两步验证与通行密钥，所以只用 Cookie）。按 issue #995 报告人 2026-12-03 用扩展采集的页面（简体界面）适配：
//   - 新版 NexusPHP 登录只设一个 c_secure_pass（采集到的 Cookie 只有它），没有 c_secure_uid
//   - 列表是 table.torrents，标题格里套着 table.torrentname：46x46 海报缩略图、标题与副标题、下载与收藏三格；副标题是 <br /> 之后的
//     裸文字，前面可能有「首发」「国语」「禁转」这类标签（span）。置顶的行有底色（置顶促销 #FFF3CD、一级置顶 #89c9e6），
//     底色不是促销；促销看 pro_* 图标，限时的结束时间在图标的 onmouseover 提示里
//   - 样本里见到的促销有免费、2X 免费、30%、2X 50%，搜索框的「显示促销种子？」里还有 2X、50%；没写剩余时间的免费
//     （列表里很多，多半是长期免费）按结束时间未知处理。只看免费是 spstate=2（样本 search-free 就是这一页）
//   - 详情页标题与编号在字幕表单的隐藏域里，h1 里是 <font class='twoupfree'> 这类促销与「剩余时间」；「下载」一行是 download.php?id=
//   - 个人页与库非一样：「传输」一格里有分享率、上传下载与实际上传下载，「最近动向」后面跟一行空的「最近动向(地点)」；
//     魔力值页「每小时获得的合计魔力值」表格的合计是时魔；做种体积读 getusertorrentlistajax.php 开头的「N 条记录 | 总大小：…」
//   - 时间都是北京时间：「最近动向」与采集时刻差不到一分钟，促销「剩余时间」与结束时间对得上
//
// 签到：首页有「[签到得魔力]」入口（attendance.php），魔力值商店也卖补签卡，但签到页与签到回执都没有采集到，看不出打开
// attendance.php 是直接签到、要点「立即签到」还是要填验证码，所以先不自动签到。
//
// H&R：站点装了 H&R（有 myhr.php，规则页写着「系统如果开启了H&R，则默认的H&R规则为：7天内需要做种至少24小时(暂定)；
// 特定规则在种子详情页会提示，并只适用于该种子……单种分享率超过1.1时（暂定）则不计算H&R」），可是采集的列表（普通与免费各
// 50 多行）与两张详情页没有一个种子带 H&R 标记，页头、个人页也没有 H&R 计数，myhr.php 没有记录：不开整站 H&R。
// 带上 H&R 图标的种子照默认选择器认（img.hitandrun），时长不写进定义（单种的要求在各自详情页上，pt-tools 读不到），
// 按站点设置里用户填的「H&R 做种要求」算。
//
// 没核实的：RSS（采集时 torrentrss.php 回的是网页，没有样本，按 NexusPHP 的通用写法从 link 取编号）；签到；
// 访问网页算不算规则里的「登录」（未封存的账号连续 150 天不登录删号）。
var PtsbaoDefinition = &v2.SiteDefinition{
	ID:          "ptsbao",
	Name:        "烧包",
	Aka:         []string{"PTSBao", "PtSbao", "电影烧包"},
	Description: "影视为主的综合站（ptsbao.club）",
	Schema:      v2.SchemaNexusPHP,
	URLs:        []string{"https://ptsbao.club/"},
	FaviconURL:  "https://ptsbao.club/favicon.ico",
	AuthMethod:  v2.AuthMethodCookie,
	Attendance: &v2.AttendanceConfig{
		Unsupported: "烧包有签到入口，但签到页和签到回执没有采集到，暂不支持自动签到，请在网页上签到",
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
				Fields:        []string{"id", "name", "seeding", "leeching"},
			},
			{
				RequestConfig: v2.RequestConfig{URL: "/userdetails.php", ResponseType: "document"},
				Assertion:     map[string]string{"id": "params.id"},
				Fields: []string{
					"uploaded", "downloaded", "ratio",
					"trueUploaded", "trueDownloaded",
					"levelName", "bonus", "seedingBonus", "joinTime", "lastAccessAt",
				},
			},
			{
				RequestConfig: v2.RequestConfig{URL: "/mybonus.php", ResponseType: "document"},
				Fields:        []string{"bonusPerHour"},
			},
		},
		Selectors: map[string]v2.FieldSelector{
			// 用户栏：欢迎回来, <a href="https://ptsbao.club/userdetails.php?id=…" class='PowerUser_Name'><b>用户名</b></a>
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
			// 「当前活动: <img class="arrowup" … />23  <img class="arrowdown" … />2」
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
			// 个人页「传输」一格：<strong>上传量</strong>:  1.250 TB；<strong> 紧挨着标签名，「实际上传量」这些不会被误取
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
			"trueUploaded": {
				Selector: []string{"td.rowhead:contains('传输') + td"},
				Attr:     "html",
				Filters: []v2.Filter{
					{Name: "regex", Args: []any{`<strong>实际上传量</strong>[：:\s\p{Zs}]*([\d.,]+[\s\p{Zs}]*[KMGTPE]?i?B)`}},
					{Name: "parseSize"},
				},
			},
			"trueDownloaded": {
				Selector: []string{"td.rowhead:contains('传输') + td"},
				Attr:     "html",
				Filters: []v2.Filter{
					{Name: "regex", Args: []any{`<strong>实际下载量</strong>[：:\s\p{Zs}]*([\d.,]+[\s\p{Zs}]*[KMGTPE]?i?B)`}},
					{Name: "parseSize"},
				},
			},
			// <strong>分享率</strong>:  <font color="">3.364</font>（<strong>实际分享率</strong>：1.024）。分享率不到 1 时 font 带颜色值，
			// 标签与数值之间只跳过标签、空白和冒号；下载量是 0 时常见问题说写成「Inf.」，都是 0 时写「---」（取不到，按上传量 / 下载量算）。
			// 不接 parseNumber：分享率由 parseRatio 解析，它认得无穷的写法
			"ratio": {
				Selector: []string{"td.rowhead:contains('传输') + td"},
				Attr:     "html",
				Filters: []v2.Filter{
					{Name: "regex", Args: []any{`<strong>分享率</strong>(?:<[^>]*>|[\s\p{Zs}：:])*([\d.,]+|无限|無限|∞|[Ii]nf\.?)`}},
				},
			},
			// <img alt="Power User" title="Power User" src="pic/power.gif" />
			"levelName": {
				Selector: []string{"td.rowhead:contains('等级') + td > img[title]", "td.rowhead:contains('等级') + td img[title]"},
				Attr:     "title",
			},
			// 「魔力值」一行：12,345.6  [明细]
			"bonus": {
				Selector: []string{"td.rowhead:contains('魔力值') + td"},
				Filters:  []v2.Filter{{Name: "parseNumber"}},
			},
			// 「做种积分」一行：45,678.9  (更新时间: …)，升级条件里要用
			"seedingBonus": {
				Selector: []string{"td.rowhead:contains('做种积分') + td"},
				Filters:  []v2.Filter{{Name: "parseNumber"}},
			},
			"joinTime": {
				Selector: []string{"td.rowhead:contains('加入日期') + td"},
				Filters: []v2.Filter{
					{Name: "regex", Args: []any{`(\d{4}-\d{2}-\d{2}\s+\d{2}:\d{2}:\d{2})`}},
					{Name: "parseTime"},
				},
			},
			// 「最近动向」是访问网页的时间；「最近动向(地点)」排在它后面，选择器取第一个匹配
			"lastAccessAt": {
				Selector: []string{"td.rowhead:contains('最近动向') + td"},
				Filters: []v2.Filter{
					{Name: "regex", Args: []any{`(\d{4}-\d{2}-\d{2}\s+\d{2}:\d{2}:\d{2})`}},
					{Name: "parseTime"},
				},
			},
			// 魔力值页「每小时获得的合计魔力值」表格的「合计」一格（rowspan 跨过各奖励行）。上面「你当前每小时能获取X个魔力值」
			// 只是基本奖励的基础魔力，有勋章这类加成时比合计小；那句话在表格前面，不能和合计写成交替（正则取最左匹配）。
			"bonusPerHour": {
				Selector: []string{"#outer", "body"},
				Attr:     "html",
				Filters: []v2.Filter{
					{Name: "regex", Args: []any{`(?:合计|合計|Total)</td>.*?<td rowspan="\d+">([\d.,]+)</td>`}},
					{Name: "parseNumber"},
				},
			},
		},
	},
	Selectors: &v2.SiteSelectors{
		TableRows: "table.torrents > tbody > tr:has(table.torrentname), table.torrents > tr:has(table.torrentname)",
		Title:     "table.torrentname a[href*='details.php']",
		TitleLink: "table.torrentname a[href*='details.php']",
		// 名称子表的 td.embedded 依次是海报缩略图、标题、下载按钮，用 :has(a[href*='details.php']) 锁定标题那一格。
		// 副标题是 <br /> 之后的裸文字，前面可能有几个 <span title="">标签</span>，正则先跳过标签再取到下一个标签之前
		SubtitleSelector: &v2.FieldSelector{
			Selector: []string{"table.torrentname td.embedded:has(a[href*='details.php'])"},
			Attr:     "html",
			Filters: []v2.Filter{
				{Name: "regex", Args: []any{`(?s)<br\s*/?>(?:\s*<span[^>]*>[^<]*</span>)*\s*([^<]+)`}},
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
		// 样本里见到 pro_free、pro_free2up、pro_30pctdown、pro_50pctdown2up；pro_2up、pro_50pctdown 是搜索框里另两种（2X、50%）
		// 的上游类名。不设 DiscountEndTime：结束时间交给驱动从图标的 onmouseover 提示里取
		DiscountIcon:       "img.pro_free, img.pro_free2up, img.pro_2up, img.pro_50pctdown, img.pro_50pctdown2up, img.pro_30pctdown",
		DownloadLink:       "a[href*='download.php']",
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
		HRKeywords:    []string{"hitandrun", "hit_run.gif", "Hit and Run", "Hit & Run"},
		TitleSelector: "input[name='torrent_name']",
		IDSelector:    "input[name='detail_torrent_id']",
		// h1：标题&nbsp;&nbsp;&nbsp; <b>[<font class='twoupfree' >2X免费</font>]</b> <font color='#00CC66'>剩余时间：<span title="…">…</span></font>
		DiscountSelector: "h1 font[class]",
		EndTimeSelector:  "h1 font span[title]",
		// 「<b><b>大小：</b></b>91.12 GB&nbsp;&nbsp;&nbsp;<b>类型:</b>」；ParseSizeMB 读 SizeSelector 的 .Next()，指向标签格本身
		SizeSelector: "td.rowhead:contains('基本信息')",
		SizeRegex:    `大小[：:][^\d]*([\d.]+)[\s\x{00a0}]*(TiB|TB|GiB|GB|MiB|MB|KiB|KB)`,
		// 简介里的豆瓣链接多数写成 https://douban.com/subject/…（不带 movie.，样本 20739 号就是），也有 movie.douban.com 的；
		// 默认的正则只认 movie.douban.com。douban.com 前面只能是 //、movie.、m.、www.，book.、music. 的条目不认
		DoubanRegex: `(?://|movie\.|m\.|www\.)douban\.com/(?:movie/)?subject/(\d{4,12})`,
	},
	LevelRequirements: ptsbaoLevelRequirements,
}

// ptsbaoLevelRequirements 按常见问题「提升和降级又是怎样被执行的呢？」（2026-12-03 采集）：注册周数、做种积分、下载量与分享率
// 四项都要满足（写的是「大于」，这里按不低于算），服务器每天判定一次；分享率低于降级线时降级。
// 个人页的等级是英文名（Power User）。规则页另写了几个等级的站内名字：妃 (Veteran User)、贵人 (Elite User)、贵妃(Extreme User)、
// 皇后(Nexus Master)、客卿 (VIP)、致仕 (Retiree)、发布员 (Uploaders)、带刀侍卫 (Moderators)、太监总管 (Administrators)。
// 账号保留规则在规则页总则里：Veteran User 及以上永久保留，Elite User 及以上封存后不删；封存的账号连续 400 天、未封存的 150 天
// 不登录删号，上传下载都是 0 的账号 150 天不登录或注册满 360 天删号。
var ptsbaoLevelRequirements = []v2.SiteLevelRequirement{
	{
		ID: 1, Name: "User",
	},
	{
		ID: 2, Name: "Power User",
		Interval: "P4W", SeedingBonus: 40000, Downloaded: "50GB", Ratio: 1.05,
		Privilege: "分享率低于 0.95 降级；首次升到这一级没有邀请名额",
	},
	{
		ID: 3, Name: "Elite User", NameAka: []string{"贵人", "贵人 (Elite User)"},
		Interval: "P8W", SeedingBonus: 80000, Downloaded: "120GB", Ratio: 1.55,
		Privilege: "分享率低于 1.45 降级；首次升级得到 1 个邀请名额；封存账号后不会被删除",
	},
	{
		ID: 4, Name: "Crazy User",
		Interval: "P15W", SeedingBonus: 1000000, Downloaded: "1024GB", Ratio: 2.05,
		Privilege: "分享率低于 1.95 降级；首次升级得到 2 个邀请名额",
	},
	{
		ID: 5, Name: "Insane User",
		Interval: "P25W", SeedingBonus: 2000000, Downloaded: "2048GB", Ratio: 2.55,
		Privilege: "分享率低于 2.45 降级；首次升级得到 5 个邀请名额",
	},
	{
		ID: 6, Name: "Veteran User", NameAka: []string{"妃", "妃 (Veteran User)"},
		Interval: "P40W", SeedingBonus: 3000000, Downloaded: "5120GB", Ratio: 3.05,
		Privilege: "分享率低于 2.95 降级；首次升级得到 10 个邀请名额；账号永久保留",
	},
	{
		ID: 7, Name: "Extreme User", NameAka: []string{"贵妃", "贵妃(Extreme User)"},
		Interval: "P60W", SeedingBonus: 5000000, Downloaded: "10240GB", Ratio: 3.55,
		Privilege: "分享率低于 3.45 降级；首次升级得到 10 个邀请名额",
	},
	{
		ID: 8, Name: "Ultimate User",
		Interval: "P80W", SeedingBonus: 8000000, Downloaded: "20480GB", Ratio: 4.05,
		Privilege: "分享率低于 3.95 降级；首次升级得到 10 个邀请名额",
	},
	{
		ID: 9, Name: "Nexus Master", NameAka: []string{"皇后", "皇后(Nexus Master)"},
		Interval: "P100W", SeedingBonus: 10000000, Downloaded: "30720GB", Ratio: 4.55,
		Privilege: "分享率低于 4.45 降级；首次升级得到 10 个邀请名额",
	},
	{
		ID: v2.MinVipLevelID, Name: "VIP", NameAka: []string{"客卿", "客卿 (VIP)"},
		GroupType: v2.LevelGroupVIP,
		Privilege: "发布员升职 6 个月以上且发布过 100 个以上种子可成为客卿；带刀侍卫不满足致仕条件时也可成为客卿",
	},
	{
		ID: v2.MinManagerLevelID, Name: "Retiree", NameAka: []string{"致仕", "致仕 (Retiree)"},
		GroupType: v2.LevelGroupManager,
		Privilege: "管理组成员的退休待遇：发布员升职一年以上且发布过 200 个以上种子，带刀侍卫升职一年以上、参加过至少 2 次站务组正式会议并参与过规则或答疑的修订，太监总管及以上直接成为致仕",
	},
	{
		ID: v2.MinManagerLevelID + 1, Name: "Uploader", NameAka: []string{"发布员", "发布员 (Uploaders)", "Uploaders"},
		GroupType: v2.LevelGroupManager,
	},
	{
		ID: v2.MinManagerLevelID + 2, Name: "Moderator", NameAka: []string{"带刀侍卫", "带刀侍卫 (Moderators)", "Moderators"},
		GroupType: v2.LevelGroupManager,
	},
	{
		ID: v2.MinManagerLevelID + 3, Name: "Administrator", NameAka: []string{"太监总管", "太监总管 (Administrators)", "Administrators"},
		GroupType: v2.LevelGroupManager,
	},
}

func init() {
	v2.RegisterSiteDefinition(PtsbaoDefinition)
}
