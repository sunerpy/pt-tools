package definitions

import (
	v2 "github.com/sunerpy/pt-tools/site/v2"
)

// SJTUDefinition is the site definition for 葡萄 (pt.sjtu.edu.cn), 上海交通大学的校园 PT.
// 很老的 NexusPHP（页脚「Powered by Nexus Project」，jQuery 1.3.2）。按 issue #931 报告人 2026-11-26 采集的页面适配：
//   - 每一页顶部是 table#userbar（不是 #info_block）：用户链接、上传量、下载量、分享率；做种数、下载数由页面脚本另取
//     viewpeerstatus.php（回的是「当前活动：」那一段）
//   - 促销默认按种子行的底色区分（常见问题「默认是通过种子的底色来区分的」），class 写在列表那一行的 <tr> 上，行里没有
//     图标；控制面板里改成文字显示时是 <font class='d30down'>30%</font> 这种。类名按列表底部的图例「高亮的种子是：」：
//     free 免费、twoup 2x上传、twoupfree 免费&2x上传、halfdown 50%下载、d30down 30%下载、d70down 70%下载，底色是类名加
//     _bg。样本里有 free_bg（免费列表 spstate=2 的 50 行都是）与 d30down_bg（详情页 h1 写着 [30%]），另外四种没有样本
//   - 列表与详情页都不写促销的结束时间（规则：随机促销 3 小时后恢复普通，也有长期 Free、50% 的资源），免费的结束时间按未知算
//   - 列表把太长的标题截短成「..」，完整标题在链接的 title 里（驱动按 title 取）；副标题是标题后面 <br> 之后的裸文本
//   - 详情页的「下载」一行是 download.php?id=，按 Cookie 下载；标题与编号在字幕表单的隐藏域里
//   - 站点没有 getusertorrentlistajax.php（采集时回 404），做种列表也没采到：做种体积不取
//
// 规则页与常见问题（2026-11-26）都没有 H&R 条款，列表与详情页没有 H&R 标记，按没有 H&R 处理（站点的 H&R 页没采到）；
// 也没有关于程序、脚本访问的规定。首页导航与用户栏都没有签到入口，魔力值页列的获取方式里也没有签到，不自动签到。
var SJTUDefinition = &v2.SiteDefinition{
	ID:          "sjtu",
	Name:        "葡萄",
	Aka:         []string{"PuTao", "SJTU"},
	Description: "上海交通大学的校园 PT（教育网）",
	Schema:      v2.SchemaNexusPHP,
	URLs:        []string{"https://pt.sjtu.edu.cn/"},
	AuthMethod:  v2.AuthMethodCookie,
	Attendance: &v2.AttendanceConfig{
		Unsupported: "葡萄的页面上没有找到签到入口（首页和用户栏都没有，魔力值页列的获取方式里也没有签到），pt-tools 不自动签到",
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
				Fields:        []string{"id", "name"},
			},
			{
				RequestConfig: v2.RequestConfig{URL: "/userdetails.php", ResponseType: "document"},
				Assertion:     map[string]string{"id": "params.id"},
				Fields:        []string{"uploaded", "downloaded", "ratio", "levelName", "bonus", "joinTime", "lastAccessAt"},
			},
			{
				// 「你当前每小时能获取15.06个魔力值 (A = 230.5)」
				RequestConfig: v2.RequestConfig{URL: "/mybonus.php", ResponseType: "document"},
				Fields:        []string{"bonusPerHour"},
			},
			{
				// 用户栏里的当前做种、下载数是页面脚本另取的这一页
				RequestConfig: v2.RequestConfig{URL: "/viewpeerstatus.php", ResponseType: "document"},
				Fields:        []string{"seeding", "leeching"},
			},
		},
		Selectors: map[string]v2.FieldSelector{
			// 用户栏：<span id="usermsglink"><a href='userdetails.php?id=…' class='User_Name'><b>用户名</b></a>
			"id": {
				Selector: []string{"#usermsglink a[href*='userdetails.php']", "#userbar a[href*='userdetails.php']"},
				Attr:     "href",
				Filters:  []v2.Filter{{Name: "querystring", Args: []any{"id"}}},
			},
			"name": {
				Selector: []string{"#usermsglink a[href*='userdetails.php'] b", "#usermsglink a[href*='userdetails.php']"},
			},
			// 个人页「传输」一格：<strong><nobr>上传量</nobr></strong>:  1.234 TB。标签外面多套了一层 nobr，
			// 驱动按「传输」一行的通用写法认不出
			"uploaded": {
				Selector: []string{"td.rowhead:contains('传输') + td"},
				Attr:     "html",
				Filters: []v2.Filter{
					{Name: "regex", Args: []any{`<strong>(?:<nobr>)?\s*上传量\s*(?:</nobr>)?</strong>(?:<[^>]*>|[\s:：\p{Zs}]|&nbsp;)*([\d.,]+[\s\p{Zs}]*[KMGTPE]?i?B)`}},
					{Name: "parseSize"},
				},
			},
			"downloaded": {
				Selector: []string{"td.rowhead:contains('传输') + td"},
				Attr:     "html",
				Filters: []v2.Filter{
					{Name: "regex", Args: []any{`<strong>(?:<nobr>)?\s*下载量\s*(?:</nobr>)?</strong>(?:<[^>]*>|[\s:：\p{Zs}]|&nbsp;)*([\d.,]+[\s\p{Zs}]*[KMGTPE]?i?B)`}},
					{Name: "parseSize"},
				},
			},
			// 「<strong><nobr>分享率</nobr></strong>:  <font color=>2.766</font>」，不到 1 时 font 带颜色值；
			// 上传、下载都是 0 时写「---」（常见问题），取不到时驱动按上传量 / 下载量算
			"ratio": {
				Selector: []string{"td.rowhead:contains('传输') + td"},
				Attr:     "html",
				Filters: []v2.Filter{
					{Name: "regex", Args: []any{`<strong>(?:<nobr>)?\s*分享率\s*(?:</nobr>)?</strong>(?:<[^>]*>|[\s:：\p{Zs}]|&nbsp;)*([\d.,]+|无限|無限|∞|[Ii]nf\.?)`}},
				},
			},
			// 「等级」一格是图片：<img alt="User" title="User" src=pic/user.gif>
			"levelName": {
				Selector: []string{"td.rowhead:contains('等级') + td > img", "td.rowhead:contains('等级') + td img"},
				Attr:     "title",
			},
			// 「魔力值」一格是 12345.6；用户栏的「魔力值 (12345)」只到整数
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
			// 「最近动向」：2026-11-25 22:40:12 (< 1分前)，北京时间
			"lastAccessAt": {
				Selector: []string{"td.rowhead:contains('最近动向') + td"},
				Filters: []v2.Filter{
					{Name: "regex", Args: []any{`(\d{4}-\d{2}-\d{2}\s+\d{2}:\d{2}:\d{2})`}},
					{Name: "parseTime"},
				},
			},
			"bonusPerHour": {
				Selector: []string{"body"},
				Filters: []v2.Filter{
					{Name: "regex", Args: []any{`(?:你当前每小时能获取|你當前每小時能獲取)[^\d-]{0,20}([\d.,]+)`}},
					{Name: "parseNumber"},
				},
			},
			// viewpeerstatus.php：<font class='color_active'>当前活动：</font><img … class="arrowup">0<img … class="arrowdown">0。
			// 用户栏里另有一个 img.arrowup，后面跟的是上传量，所以只看「当前活动」这一项
			"seeding": {
				Selector: []string{"li:has(font.color_active)"},
				Attr:     "html",
				Filters: []v2.Filter{
					{Name: "regex", Args: []any{`class="arrowup"[^>]*>\s*(\d+)`}},
					{Name: "parseNumber"},
				},
			},
			"leeching": {
				Selector: []string{"li:has(font.color_active)"},
				Attr:     "html",
				Filters: []v2.Filter{
					{Name: "regex", Args: []any{`class="arrowdown"[^>]*>\s*(\d+)`}},
					{Name: "parseNumber"},
				},
			},
		},
	},
	Selectors: &v2.SiteSelectors{
		// 列表一行：类型 | 标题（table.torrentname 里套着标题、副标题与下载、收藏） | 评论 | 存活时间 | 大小 | 种子 | 下载 | 完成 | 发布者
		TableRows: "table.torrents > tbody > tr:has(table.torrentname), table.torrents > tr:has(table.torrentname)",
		Title:     "table.torrentname a[href*='details.php']",
		TitleLink: "table.torrentname a[href*='details.php']",
		SubtitleSelector: &v2.FieldSelector{
			Selector: []string{"table.torrentname td.embedded:has(a[href*='details.php'])"},
			Attr:     "html",
			Filters: []v2.Filter{
				{Name: "regex", Args: []any{`(?s)<br\s*/?>\s*([^<]+)`}},
				// 走 html 取值会保留实体编码，需手动还原；&amp; 必须最后替换以避免二次解码
				{Name: "replace", Args: []any{"&#39;", "'"}},
				{Name: "replace", Args: []any{"&#34;", `"`}},
				{Name: "replace", Args: []any{"&quot;", `"`}},
				{Name: "replace", Args: []any{"&lt;", "<"}},
				{Name: "replace", Args: []any{"&gt;", ">"}},
				{Name: "replace", Args: []any{"&amp;", "&"}},
				{Name: "trim"},
			},
		},
		Size:     "td.rowfollow:nth-child(5)",
		Seeders:  "td.rowfollow:nth-child(6)",
		Leechers: "td.rowfollow:nth-child(7)",
		Snatched: "td.rowfollow:nth-child(8)",
		// 默认的底色写在行上（驱动认行自己的 class），改成文字显示时在标题后面
		DiscountIcon: "tr.free_bg, tr.twoup_bg, tr.twoupfree_bg, tr.halfdown_bg, tr.d30down_bg, tr.d70down_bg, " +
			"table.torrentname font.free, table.torrentname font.twoup, table.torrentname font.twoupfree, " +
			"table.torrentname font.halfdown, table.torrentname font.d30down, table.torrentname font.d70down",
		// 底色与文字的类名都按包含比，长的先比：twoupfree_bg 不会读成免费或 2x 上传；d30down、d70down 驱动默认的判断认不出
		DiscountMapping: map[string]v2.DiscountLevel{
			"twoupfree": v2.Discount2xFree,
			"halfdown":  v2.DiscountPercent50,
			"d30down":   v2.DiscountPercent30,
			"d70down":   v2.DiscountPercent70,
			"twoup":     v2.Discount2xUp,
			"free":      v2.DiscountFree,
		},
		Category:           "td.rowfollow:nth-child(1) img[alt]",
		UploadTime:         "td.rowfollow:nth-child(4) span[title]",
		DetailDownloadLink: "td.rowhead:contains('下载') + td a[href*='download.php']",
		DetailSubtitle:     "td.rowhead:contains('副标题') + td",
	},
	DetailParser: &v2.DetailParserConfig{
		TimeLayout: "2006-01-02 15:04:05",
		// h1 标题后面的促销：<b>[<font class='d30down'>30%</font>]</b>，类名与列表的图例一样
		DiscountMapping: map[string]v2.DiscountLevel{
			"free":      v2.DiscountFree,
			"twoup":     v2.Discount2xUp,
			"twoupfree": v2.Discount2xFree,
			"halfdown":  v2.DiscountPercent50,
			"d30down":   v2.DiscountPercent30,
			"d70down":   v2.DiscountPercent70,
		},
		TitleSelector:    "input[name='torrent_name']",
		IDSelector:       "input[name='detail_torrent_id']",
		DiscountSelector: "h1 font",
		SizeSelector:     "td.rowhead:contains('基本信息')",
		// 「<b>大小：</b>13.33 GB&nbsp;&nbsp;&nbsp;<b>类型:</b>」
		SizeRegex: `大小[：:][\s\p{Zs}]*([\d.]+)[\s\p{Zs}]*([KMGT]i?B)`,
	},
	LevelRequirements: sjtuLevelRequirements,
}

// sjtuLevelRequirements 按常见问题「提升和降级又是怎样被执行的呢？」（2026-11-26 采集）：升级要同时满足注册周数、下载量与
// 分享率（写的是「大于」），条件符合时自动提升，分享率低于降级线时自动降级。页面上的 G、TB 都按 1024 进位。
// 账号保留规则在规则页总则里：未封存的账号连续 120 天不登录、封存的 240 天、上传下载都是 0 的 30 天不登录会删号。
var sjtuLevelRequirements = []v2.SiteLevelRequirement{
	{
		ID: 0, Name: "Peasant",
		Privilege: "降级用户：下载量超过 20GB 且分享率小于 0.3（超过 50GB 小于 0.4、100GB 小于 0.5、200GB 小于 0.6、400GB 小于 0.7）时降到这一级，8 天内不提升分享率会被封禁；只能同时下载 1 个种子，不能发表趣味盒内容",
	},
	{
		ID: 1, Name: "User",
		Privilege: "新用户的默认级别：可以同时下载 2 个种子，可以删除自己上传的字幕",
	},
	{
		ID: 2, Name: "Power User",
		Interval: "P4W", Downloaded: "50GB", Ratio: 1.05,
		Privilege: "分享率低于 0.95 降级；查看 NFO、用户列表与排行榜，请求续种，查看其他用户的种子历史（对方隐私等级不是「强」时），在魔力值系统购买邀请名额；可以同时下载 5 个种子",
	},
	{
		ID: 3, Name: "Elite User",
		Interval: "P8W", Downloaded: "120GB", Ratio: 1.55,
		Privilege: "分享率低于 1.45 降级；封存账号后不会被删除；可以直接上传种子，不用先过候选区；可以同时下载 8 个种子",
	},
	{
		ID: 4, Name: "Crazy User",
		Interval: "P15W", Downloaded: "300GB", Ratio: 2.05,
		Privilege: "分享率低于 1.95 降级；得到 1 个邀请名额，可以发送邀请，做种、下载、上传时可以选择匿名；可以同时下载 10 个种子",
	},
	{
		ID: 5, Name: "Insane User",
		Interval: "P25W", Downloaded: "500GB", Ratio: 2.55,
		Privilege: "分享率低于 2.45 降级；得到 1 个邀请名额，可以查看普通日志；同时下载的种子数不限",
	},
	{
		ID: 6, Name: "Veteran User",
		Interval: "P40W", Downloaded: "750GB", Ratio: 3.05,
		Privilege: "分享率低于 2.95 降级；查看其他用户的评论、帖子历史；账号永久保留",
	},
	{
		ID: 7, Name: "Extreme User",
		Interval: "P60W", Downloaded: "1TB", Ratio: 3.55,
		Privilege: "分享率低于 3.45 降级；得到 1 个邀请名额，可以更新过期的外部信息",
	},
	{
		ID: 8, Name: "Ultimate User",
		Interval: "P80W", Downloaded: "1.5TB", Ratio: 4.05,
		Privilege: "分享率低于 3.95 降级；可以查看种子文件结构",
	},
	{
		ID: 9, Name: "Nexus Master",
		Interval: "P100W", Downloaded: "3TB", Ratio: 4.55,
		Privilege: "分享率低于 4.45 降级；得到 1 个邀请名额",
	},
	{
		ID: v2.MinVipLevelID, Name: "VIP", NameAka: []string{"贵宾"},
		GroupType: v2.LevelGroupVIP,
		Privilege: "管理组分给对站点有特殊贡献的用户，也可以在魔力值页用 50000 魔力值换一个月的贵宾待遇；与 Nexus Master 权限相同，免除自动降级",
	},
	{
		ID: v2.MinManagerLevelID, Name: "Warehouse",
		GroupType: v2.LevelGroupManager,
		Privilege: "保种组组员：查看保种组页面，选择、取消要保种的种子；免除自动降级",
	},
	{
		ID: v2.MinManagerLevelID + 1, Name: "Uploader",
		GroupType: v2.LevelGroupManager,
		Privilege: "专注的上传者，面向全体会员招募",
	},
	{
		ID: v2.MinManagerLevelID + 2, Name: "Helper",
		GroupType: v2.LevelGroupManager,
		Privilege: "保种组各小组的组长：挑选、取消需要保种的种子，删除保种组页面上组员的名单",
	},
	{
		ID: v2.MinManagerLevelID + 3, Name: "Forummod",
		GroupType: v2.LevelGroupManager,
		Privilege: "论坛版主：封禁用户的发帖权限、警告用户，管理对应版面的帖子",
	},
	{
		ID: v2.MinManagerLevelID + 4, Name: "Coder",
		GroupType: v2.LevelGroupManager,
		Privilege: "网站的维护开发组成员",
	},
	{
		ID: v2.MinManagerLevelID + 5, Name: "Moderator",
		GroupType: v2.LevelGroupManager,
		Privilege: "查看管理组信箱、举报信箱，管理趣味盒、投票、候选、论坛帖子与用户评论，编辑或删除任何种子与字幕，查看机密日志与用户的邀请记录，管理用户账号的一般信息；不能删除账号",
	},
	{
		ID: v2.MinManagerLevelID + 6, Name: "Administrator",
		GroupType: v2.LevelGroupManager,
		Privilege: "除了改变站点设定、管理捐赠以外什么都能做",
	},
	{
		ID: v2.MinManagerLevelID + 7, Name: "SysOp",
		GroupType: v2.LevelGroupManager,
		Privilege: "网站开发、维护人员：可以改变站点设定，不能管理捐赠",
	},
	{
		ID: v2.MinManagerLevelID + 8, Name: "Staff Leader",
		GroupType: v2.LevelGroupManager,
		Privilege: "网站主管，什么都能做",
	},
}

func init() {
	v2.RegisterSiteDefinition(SJTUDefinition)
}
