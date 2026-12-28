package definitions

import (
	"net/http"

	v2 "github.com/sunerpy/pt-tools/site/v2"
)

// HDCityDefinition 是 HDCiTY（高清城市，hdcity.city）的站点定义。按 issue #1078 报告人 2026-12-28 采集的页面（简体界面、
// 表格样式的种子列表）核对。代码是 HDCiTY Team 改过路由的 NexusPHP，地址写法照 NexusRoutes：
//   - 种子列表 torrents.php 的关键字参数是 iwannaseethis（站点自己的热门搜索链接带 notnewword=1，关键字不记进热门搜索）；
//     每个种子单独一个 div.text 里的表格，标题链接是 t-<id>，做种、下载、完成数前面是 <i class="material-icons"> 图标字
//   - 优惠写在大小一格里的 [<font class="free|twoup|halfdown|…">]，没有优惠的写 [100%]；免费、2X 等不写结束时间，
//     50% 只写相对的「剩余时间：12月2天」，所以列表上的免费都是「结束时间未知」
//   - 详情页是 /t-<id>：大小在「基本信息」一块，下载链接是 download?id=<id>&cuhash=<hash>（按编号下载时先取详情页再按这个链接下）。
//     没有优惠时「种子操作」一块的标题写 [100%]，和列表一样；有优惠时怎么写没有样本（采到的两个种子都是 [100%]），
//     按列表的写法认这个标题里的 <font class>
//   - 自己的个人页是 /userdetails（不带编号）：ID、加入日期、最近动向、上传量与下载量、魅力值（站点把魔力值叫魅力值）；
//     等级取页面底栏用户名后面的「[天使]」。首页上没有自己的用户编号，所以先取个人页
//   - 做种列表是 getusertorrentlistajax?userid=&type=seeding（不带 .php，页面脚本 common.min.js 这样请求）
//   - 签到是 GET /sign：已经签过时写「今天已经签过到~」，下面一行「本次签到获得魅力10」（默认的成功规则会把它当成签到成功，
//     所以成功规则只写「签到成功」）。当天第一次签到的回执没有样本
//   - Cookie 失效时跳到 /login：登录表单提交到 signinhandler，字段名是随机的
//   - rules.php、faq.php 没有 H&R 规则，列表与详情页没有 H&R 标记，不按 H&R 处理
//
// 没核实的：RSS 的订阅链接与 guid（/getrss 是生成订阅链接的页面）；tracker 的域名；报告人说要 cf_clearance，采集时浏览器里
// 并没有这个 Cookie；站规没有写允不允许脚本访问。
var HDCityDefinition = &v2.SiteDefinition{
	ID:             "hdcity",
	Name:           "HDCiTY",
	Aka:            []string{"高清城市"},
	Description:    "高清城市，综合影视 PT 站点",
	Schema:         v2.SchemaNexusPHP,
	URLs:           []string{"https://hdcity.city/", "https://hdcity.leniter.org/", "https://hdcity.work/"},
	FaviconURL:     "https://hdcity.city/favicon.ico",
	AuthMethod:     v2.AuthMethodCookie,
	TimezoneOffset: "+0800",
	RateLimit:      0.5,
	RateBurst:      2,
	NexusRoutes: &v2.NexusPHPRoutes{
		DetailPath:      "/t-{id}",
		DownloadPath:    "/download",
		SearchKeyword:   "iwannaseethis",
		SearchParams:    map[string]string{"notnewword": "1"},
		SeedingListPath: "/getusertorrentlistajax",
	},
	Attendance: &v2.AttendanceConfig{
		Path:            "/sign",
		Method:          http.MethodGet,
		SuccessPatterns: []string{`签到成功`},
		AlreadyPatterns: []string{`今天已经签过到`},
	},
	Selectors: &v2.SiteSelectors{
		TableRows: "div.text > table > tbody > tr:has(a.torname), div.text > table > tr:has(a.torname)",
		Title:     "a.torname",
		TitleLink: "a.torname",
		// 副标题是带 class 的那个 span（red、yellow……），后面只带 style 的灰色 span 多是导演与主演；带 class 的那个是空的时候，
		// 中文名写在灰色的里面（50 行里有 3 行这样）。按顺序取第一个不空的
		SubtitleSelector: &v2.FieldSelector{Selector: []string{"td:nth-child(2) > span[class]", "td:nth-child(2) > span[style]"}},
		Size:             "td:nth-child(3) > b",
		Seeders:          "td:nth-child(4) a",
		Leechers:         "td:nth-child(5) a",
		Snatched:         "td:nth-child(6) a",
		CountIgnore:      "i.material-icons",
		// 列表上没有可读的结束时间（见上面的说明）；默认的结束时间元素在这个站的列表上不会出现
		DiscountIcon: "td:nth-child(3) font[class]",
		Category:     "td:nth-child(1) img",
		UploadTime:   "td:nth-child(8)",
		DownloadLink: "a[href^='download?id=']",
		// 详情页「种子操作」那一块里的下载按钮；简介里别人贴的 download?id= 链接排在它后面
		DetailDownloadLink: "div.blocktitle:contains('种子操作') + div.blockcontent a[href^='download?id='], a[href^='download?id=']",
	},
	DetailParser: &v2.DetailParserConfig{
		TimeLayout:    "2006-01-02 15:04:05",
		TitleSelector: "input[name='torrent_name']",
		IDSelector:    "input[name='detail_torrent_id']",
		// 「种子操作  [100%]」这个标题里的优惠：有优惠时的写法按列表的「[<font class="free">免费</font>]」推测，没有样本。
		// 不写的话用默认的 h1 font，这个站的详情页上没有 h1，有优惠也会读成确定的不免费
		DiscountSelector: "div.blocktitle:contains('种子操作') font[class]",
		// 「基本信息」一块：标题后面那一格是「sd_storage6.17 GB」（体积图标字连着数字）
		SizeSelector: "div.blocktitle:contains('基本信息')",
		SizeRegex:    `([\d.]+)\s*(TB|GB|MB|KB)`,
	},
	UserInfo: &v2.UserInfoConfig{
		RequestDelay: 1000,
		Process: []v2.UserInfoProcess{
			{
				RequestConfig: v2.RequestConfig{URL: "/userdetails", ResponseType: "document"},
				Fields: []string{
					"id", "name", "uploaded", "downloaded", "ratio", "bonus", "levelName",
					"seeding", "leeching", "joinTime", "lastAccessAt",
				},
			},
			{
				RequestConfig: v2.RequestConfig{URL: "/mybonus.php", ResponseType: "document"},
				Fields:        []string{"bonusPerHour"},
			},
		},
		Selectors: map[string]v2.FieldSelector{
			// 个人页「<b>ID</b>&nbsp;&nbsp;12345」（中间是不换行空格，\s 不认，写成 \p{Zs}）
			"id": {
				Selector: []string{"div.text:has(b:contains('ID'))"},
				Filters:  []v2.Filter{{Name: "regex", Args: []any{`ID[\s\p{Zs}]*(\d+)`}}},
			},
			// 底栏「<a href="userdetails">…<strong>用户名</strong>[天使]…」
			"name": {Selector: []string{"#bottomnav a[href='userdetails'] strong"}},
			"levelName": {
				Selector: []string{"#bottomnav a[href='userdetails']"},
				Filters:  []v2.Filter{{Name: "regex", Args: []any{`\[([^\]]+)\]`}}},
			},
			"uploaded": {
				Selector: []string{"div.text:has(strong:contains('上传量'))"},
				Attr:     "html",
				Filters: []v2.Filter{
					{Name: "regex", Args: []any{`上传量</strong>\s*[:：]\s*([\d.,]+\s*[KMGTPE]?i?B)`}},
					{Name: "parseSize"},
				},
			},
			"downloaded": {
				Selector: []string{"div.text:has(strong:contains('下载量'))"},
				Attr:     "html",
				Filters: []v2.Filter{
					{Name: "regex", Args: []any{`下载量</strong>\s*[:：]\s*([\d.,]+\s*[KMGTPE]?i?B)`}},
					{Name: "parseSize"},
				},
			},
			// 底栏「分享率：」图标后面的数；下载量是 0 时写「---」，取不到，按上传与下载量算
			"ratio": {
				Selector: []string{"#bottomnav a[href='userdetails']"},
				Attr:     "html",
				Filters: []v2.Filter{
					{Name: "regex", Args: []any{`title="分享率："[^>]*>assessment</i>\s*([\d.,]+)`}},
					{Name: "parseNumber"},
				},
			},
			"bonus": {
				Selector: []string{"div.text:has(b:contains('魅力值'))"},
				Filters: []v2.Filter{
					{Name: "regex", Args: []any{`魅力值[\s\p{Zs}]*([\d.,]+)`}},
					{Name: "parseNumber"},
				},
			},
			"seeding": {
				Selector: []string{"#bottomnav span[title='当前做种']"},
				Filters:  []v2.Filter{{Name: "parseNumber"}},
			},
			"leeching": {
				Selector: []string{"#bottomnav span[title='当前下载']"},
				Filters:  []v2.Filter{{Name: "parseNumber"}},
			},
			"joinTime": {
				Selector: []string{"div.text:has(b:contains('加入日期'))"},
				Filters: []v2.Filter{
					{Name: "regex", Args: []any{`(\d{4}-\d{2}-\d{2}\s+\d{2}:\d{2}:\d{2})`}},
					{Name: "parseTime"},
				},
			},
			"lastAccessAt": {
				Selector: []string{"div.text:has(b:contains('最近动向'))"},
				Filters: []v2.Filter{
					{Name: "regex", Args: []any{`(\d{4}-\d{2}-\d{2}\s+\d{2}:\d{2}:\d{2})`}},
					{Name: "parseTime"},
				},
			},
			// 魅力值页「你当前每小时能获取138.382个魅力值 (A = 23608.4)」；这一页没有「合计」表格
			"bonusPerHour": {
				Selector: []string{"body"},
				Filters: []v2.Filter{
					{Name: "regex", Args: []any{`你当前每小时能获取\s*([\d.,]+)\s*个魅力值`}},
					{Name: "parseNumber"},
				},
			},
		},
	},
	LevelRequirements: hdcityLevelRequirements,
}

// hdcityLevelRequirements 按 faq.php「提升和降级又是怎样被执行的呢？」（2026-12-28 的样本）：注册周数、上传量、分享率
// 三项都要满足（站规写的是「分享率大于」，这里按不低于算）。天使是新手等级，堕落者是分享率低于 1 时降到的等级。
var hdcityLevelRequirements = []v2.SiteLevelRequirement{
	{ID: 0, Name: "堕落者", Privilege: "初始等级；30 天不升级通行证会被禁用；分享率低于 1 时降到这一级"},
	{ID: 1, Name: "天使", Privilege: "新手上路，可以直接发布种子、使用 RSS"},
	{ID: 2, Name: "大天使", Interval: "P4W", Uploaded: "50GB", Ratio: 1.0, Privilege: "可以请求续种；分享率低于 1.0 降级"},
	{ID: 3, Name: "权天使", Interval: "P8W", Uploaded: "150GB", Ratio: 1.1, Privilege: "封存账号后不会被删除；分享率低于 1.0 降级"},
	{ID: 4, Name: "能天使", Interval: "P12W", Uploaded: "500GB", Ratio: 1.5, Privilege: "可以匿名做种、下载、发布；分享率低于 1.2 降级"},
	{ID: 5, Name: "力天使", Interval: "P16W", Uploaded: "1TB", Ratio: 2.0, Privilege: "可以查看普通日志；分享率低于 1.8 降级"},
	{ID: 6, Name: "主天使", Interval: "P40W", Uploaded: "5TB", Ratio: 2.5, Privilege: "永远保留账号；分享率低于 2.2 降级"},
	{ID: 7, Name: "座天使", Interval: "P60W", Uploaded: "10TB", Ratio: 2.6, Privilege: "分享率低于 2.4 降级"},
	{ID: 8, Name: "智天使", Interval: "P72W", Uploaded: "20TB", Ratio: 2.8, Privilege: "分享率低于 2.6 降级"},
	{ID: 9, Name: "炽天使", Interval: "P100W", Uploaded: "40TB", Ratio: 4.0, Privilege: "最高晋级等级；分享率低于 3.8 降级"},
	{
		ID: v2.MinVipLevelID, Name: "壕", NameAka: []string{"壕(VIP)", "VIP"}, GroupType: v2.LevelGroupVIP,
		Privilege: "管理员分配给捐助的市民，也可以用魅力值兑换有期限的；免除自动降级、无视分享率",
	},
}

func init() { v2.RegisterSiteDefinition(HDCityDefinition) }
