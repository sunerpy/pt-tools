package definitions

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strconv"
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
		SiteID:   "itzmx",
		Search:   testITZMXSearch,
		Detail:   testITZMXDetail,
		UserInfo: testITZMXUserInfo,
	})
}

// 下面的页面按 issue #988 报告人 2026-12-02 用扩展采集的 PT分享站页面（简体界面）手写：结构照搬，用户名、用户 ID（含邀请、
// 清除冗余种子链接里没有脱敏的那几处）、种子标题、副标题、编号、发布者与海报地址都换成了示例值，IP 与归属地、公告、
// 统计脚本没有带上。报告人的账号刚注册，用户栏、个人页与魔力值页上的数都是 0；不为 0 的写法另在 TestITZMX_GetUserInfoNonZero
// 里按 NexusPHP 的通用写法换了数值来测。

// itzmxInfoBlock 是每一页顶部的 table#info_block。样本里分享率是「---」（上传下载都是 0），流量与魔力值都是 0；
// 类名随等级变（User_Name……）；用户栏里没有签到入口，也没有 H&R 计数。
func itzmxInfoBlock(bonus, ratio, uploaded, downloaded, seeding, leeching string) string {
	return `<table id="info_block" cellpadding="4" cellspacing="0" border="0" width="100%"><tr>
	<td><table width="100%" cellspacing="0" cellpadding="0" border="0"><tr>
		<td class="bottom" align="left"><span class="medium">欢迎回来, <span class="nowrap"><a  href="userdetails.php?id=90001" class='User_Name'><b>fixture_user</b></a></span>  [<a href="logout.php">退出</a>]  [<a href="torrents.php?inclbookmarked=1&amp;allsec=1&amp;incldead=0">收藏</a>] <font class = 'color_bonus'>魔力值 </font>[<a href="mybonus.php">使用</a>]: ` + bonus + ` <font class = 'color_invite'>邀请 </font>[<a href="invite.php?id=90001">发送</a>]: 0<br />

	<font class="color_ratio">分享率：</font> ` + ratio + `  <font class='color_uploaded'>上传量：</font> ` + uploaded + `<font class='color_downloaded'> 下载量：</font> ` + downloaded + `  <font class='color_active'>当前活动：</font> <img class="arrowup" alt="Torrents seeding" title="当前做种" src="pic/trans.gif" />` + seeding + `  <img class="arrowdown" alt="Torrents leeching" title="当前下载" src="pic/trans.gif" />` + leeching + `&nbsp;&nbsp;<font class='color_connectable'><!--可连接：</font>未知 <font class='color_slots'>连接数：</font>无限制--></span></td>

	<td class="bottom" align="right"><span class="medium">当前时间：23:17<br />

<a href="messages.php"><img class="inbox" src="pic/trans.gif" alt="inbox" title="收件箱&nbsp;(无新短讯)" /></a> 1 (0 新)  <a href="messages.php?action=viewmailbox&amp;box=-1"><img class="sentbox" alt="sentbox" title="发件箱" src="pic/trans.gif" /></a> 0 <a href="friends.php"><img class="buddylist" alt="Buddylist" title="社交名单" src="pic/trans.gif" /></a> <a href="getrss.php"><img class="rss" alt="RSS" title="获取RSS" src="pic/trans.gif" /></a>
	</span></td>
	</tr></table></td>
</tr></table>`
}

// itzmxZeroInfoBlock 是样本里的用户栏：没有流量，分享率是「---」
var itzmxZeroInfoBlock = itzmxInfoBlock("0.0", "---", "0.00 KB", "0.00 KB", "0", "0")

// itzmxPageWith 是登录以后的一页：页头、导航（没有签到、论坛入口）、用户栏、正文 body、页脚。每一页的标题都是「PT分享站 - itzmx.com」
func itzmxPageWith(infoBlock, body string) string {
	return `<!DOCTYPE html PUBLIC "-//W3C//DTD XHTML 1.0 Transitional//EN" "http://www.w3.org/TR/xhtml1/DTD/xhtml1-transitional.dtd">
<html xmlns="http://www.w3.org/1999/xhtml">
<head>
<meta http-equiv="Content-Type" content="text/html; charset=utf-8" />
<meta name="generator" content="NexusPHP" />
<title>PT分享站 - itzmx.com</title>
<link rel="shortcut icon" href="favicon.ico" type="image/x-icon" />
<link rel="alternate" type="application/rss+xml" title="Latest Torrents" href="torrentrss.php" />
</head>
<body>
<table class="head" cellspacing="0" cellpadding="0" align="center">
	<tr>
		<td class="clear">
			<div class="logo">PT分享站 - itzmx.com</div>
			<div class="slogan"></div>
		</td>
	</tr>
</table>

<table class="mainouter" width="90%" cellspacing="0" cellpadding="5" align="center">
	<tr><td id="nav_block" class="text" align="center">
<table class="main" width="940" border="0" cellspacing="0" cellpadding="0"><tr><td class="embedded" ><div id="nav"><ul id="mainmenu" class="menu"><li class="selected"><a href="index.php">&nbsp;首&nbsp;&nbsp;页&nbsp;</a></li><li><a href="torrents.php">&nbsp;种&nbsp;&nbsp;子&nbsp;</a></li><li><a href="offers.php">&nbsp;候&nbsp;&nbsp;选&nbsp;</a></li><li><a href="upload.php">&nbsp;发&nbsp;&nbsp;布&nbsp;</a></li><li><a href="usercp.php">&nbsp;控制面板&nbsp;</a></li><li><a href="topten.php">排&nbsp;行&nbsp;榜</a></li><li><a href="log.php">&nbsp;日&nbsp;&nbsp;志&nbsp;</a></li><li><a href="rules.php">&nbsp;规&nbsp;&nbsp;则&nbsp;</a></li><li><a href="faq.php">&nbsp;常见问题&nbsp;</a></li><li><a href="staff.php">管&nbsp;理&nbsp;组</a></li></ul></div></td></tr></table>

` + infoBlock + `

</td></tr>

<tr><td id="outer" align="center" class="outer" style="padding-top: 20px; padding-bottom: 20px">
` + body + `
</td></tr></table><div id="footer"><div style="margin-top: 10px; margin-bottom: 30px;" align="center"> (c)  <a href="https://pt.itzmx.com" target="_self">PT分享站 - itzmx.com</a> 2013-2026 Powered by <a href="aboutnexus.php">NexusPHP</a><br /><br /></div>
</div></body></html>`
}

func itzmxPage(body string) string { return itzmxPageWith(itzmxZeroInfoBlock, body) }

// itzmxSearchBox 是列表上面「显示促销种子？」下拉框（spstate：免费是 2）
const itzmxSearchBox = `<form method="get" name="searchbox" action="?">
<select class="med" name="spstate" style="width: 100px;">
<option value="0">全部</option>
<option value="1">普通</option><option value="2">免费</option><option value="3">2X</option><option value="4">2X免费</option><option value="5">50%</option><option value="6">2X 50%</option><option value="7">30%</option></select>
<input id="searchinput" name="search" type="text" value="" autocomplete="off" style="width: 200px" />
<input type="submit" class="btn" value="给我搜" />
</form>
`

// itzmxTorrentsHeader 是种子列表的表头：类型 | 标题 | 评论数 | 存活时间 | 大小 | 种子数 | 下载数 | 完成数 | 发布者
const itzmxTorrentsHeader = `<table class="torrents" cellspacing="0" cellpadding="5" width="100%">
<tr>
<td class="colhead" style="padding: 0px">类型</td>
<td class="colhead"><a href="?sort=1&amp;type=asc">标题</a></td>
<td class="colhead"><a href="?sort=3&amp;type=desc"><img class="comments" src="pic/trans.gif" alt="comments" title="评论数" /></a></td>

<td class="colhead"><a href="?sort=4&amp;type=desc"><img class="time" src="pic/trans.gif" alt="time" title="存活时间" /></a></td>
<td class="colhead"><a href="?sort=5&amp;type=desc"><img class="size" src="pic/trans.gif" alt="size" title="大小" /></a></td>
<td class="colhead"><a href="?sort=7&amp;type=desc"><img class="seeders" src="pic/trans.gif" alt="seeders" title="种子数" /></a></td>
<td class="colhead"><a href="?sort=8&amp;type=desc"><img class="leechers" src="pic/trans.gif" alt="leechers" title="下载数" /></a></td>
<td class="colhead"><a href="?sort=6&amp;type=desc"><img class="snatched" src="pic/trans.gif" alt="snatched" title="完成数" /></a></td>
<td class="colhead"><a href="?sort=9&amp;type=desc">发布者</a></td>
</tr>
`

// itzmxRowSpec 是列表里的一行。catClass 为空时分类图标没有类名（样本里的「软件」）；title 是标题链接的 title（完整标题），
// shown 是链接里看得见的字（长标题截成「..」）；promo 是促销图标；subtitle 为空时标题那一格里没有 <br />。
type itzmxRowSpec struct {
	cat, catClass, catName, catSprite string
	id, title, shown, promo, subtitle string
	added, age, size                  string
	seeders, seedersAlign, leechers   string
	snatched                          string
}

func itzmxRow(r itzmxRowSpec) string {
	shown := r.shown
	if shown == "" {
		shown = r.title
	}
	class := ""
	if r.catClass != "" {
		class = ` class="` + r.catClass + `"`
	}
	sprite := r.catSprite
	if sprite == "" {
		sprite = "catsprites.png"
	}
	subtitle := ""
	if r.subtitle != "" {
		subtitle = `<br />` + r.subtitle
	}
	return `<tr>
<td class="rowfollow nowrap" valign="middle" style='padding: 0px'><a href="?cat=` + r.cat + `"><img` + class + ` src="pic/cattrans.gif" alt="` + r.catName + `" title="` + r.catName + `" style="background-image: url(pic/category/chd/scenetorrents/chs/` + sprite + `);" /></a></td>
<td class="rowfollow" width="100%" align="left"><table class="torrentname" width="100%"><tr><td class="embedded"><a title="` + r.title + `"  href="details.php?id=` + r.id + `&amp;hit=1"><b>` + shown + `</b></a><b> (<font class='new'>新</font>)</b> ` + r.promo + subtitle + `</td><td width="20" class="embedded" style="text-align: right; " valign="middle"><a href="download.php?id=` + r.id + `"><img class="download" src="pic/trans.gif" style='padding-bottom: 2px;' alt="download" title="下载本种" /></a><br /><a id="bookmark0"  href="javascript: bookmark(` + r.id + `,0);" ><img class="delbookmark" src="pic/trans.gif" alt="Unbookmarked" title="收藏" /></a></td>
</tr></table></td><td class="rowfollow"><a href="comment.php?action=add&amp;pid=` + r.id + `&amp;type=torrent" title="添加评论">0</a></td><td class="rowfollow nowrap"><span title="` + r.added + `">` + r.age + `</span></td><td class="rowfollow">` + r.size + `</td><td class="rowfollow"` + r.seedersAlign + `>` + r.seeders + `</td>
<td class="rowfollow">` + r.leechers + `</td>
<td class="rowfollow">` + r.snatched + `</td>
<td class="rowfollow"><span class="nowrap"><a  href="userdetails.php?id=90002" class='User_Name'><b>fixture_uploader</b></a></span></td>
</tr>
`
}

// 样本里的三种促销图标：没有 onmouseover 提示，也没有「(剩余时间：…)」
const (
	itzmxPromoFree   = `<img class="pro_free" src="pic/trans.gif" alt="Free" title="免费" />`
	itzmxPromo2xFree = `<img class="pro_free2up" src="pic/trans.gif" alt="2X Free" title="2X免费" />`
	itzmxPromo2x     = `<img class="pro_2up" src="pic/trans.gif" alt="2X" title="2X" />`
	itzmxPromoHalf   = `<img class="pro_50pctdown" src="pic/trans.gif" alt="50%" title="50%" />`
)

// itzmxSeedersLink、itzmxLeechersLink 是有人做种、下载时那一格的写法：<b><a> 链到详情页的同伴列表
func itzmxSeedersLink(id, n string) string {
	return `<b><a href="details.php?id=` + id + `&amp;hit=1&amp;dllist=1#seeders">` + n + `</a></b>`
}

func itzmxLeechersLink(id, n string) string {
	return `<b><a href="details.php?id=` + id + `&amp;hit=1&amp;dllist=1#leechers">` + n + `</a></b>`
}

const (
	itzmxTitle1 = "Demo Super Hero 2021 2160p 60FPS WEB-DL H.265 AAC-DEMO Extended Edition Remux AVC LPCM 2.0"
	itzmxTitle2 = "Demo Secret Files S01 2018 1080p WEB-DL H.265 AAC-DEMO"
	itzmxTitle3 = "Demo_Office_Suite 16 115 26110837 dmg"
	itzmxTitle4 = "Demo & Cloe 2025 1080p Blu-ray AVC DTS-HD MA 5.1-DEMO"
	itzmxTitle5 = "Demo Friends S01 2011 1080p BluRay Remux AVC LPCM 2.0-DEMO"
	itzmxTitle6 = "Demo Concert 2019 1080p WEB-DL AAC-DEMO"
)

var itzmxSearchRows = []itzmxRowSpec{
	{
		// 2X 免费；标题截成「..」，完整的在链接的 title 里。做种数是 <span class="red">0</span>，下载数在 <b><a> 里
		cat: "401", catClass: "c_movies", catName: "电影",
		id: "50101", title: itzmxTitle1, shown: "Demo Super Hero 2021 2160p 60FPS WEB-DL H.265 AAC-DEMO Extended Editio..",
		promo: itzmxPromo2xFree, subtitle: "示例的我 Demo Super Hero 2021 2160p 60FPS WEB-DL H265 AAC-DEMO",
		added: "2026-12-02 14:45:15", age: "8时<br />31分", size: "3.48<br />GB",
		seeders: `<span class="red">0</span>`, leechers: itzmxLeechersLink("50101", "1"), snatched: "0",
	},
	{
		// 2X；做种数是链到详情页的 <b><a>（不能被当成标题链接）
		cat: "402", catClass: "c_tvseries", catName: "电视剧",
		id: "50102", title: itzmxTitle2,
		promo: itzmxPromo2x, subtitle: "示例档案 | 全41集 | 1080P | 类型:剧情/悬疑 | 主演:示例甲/示例乙",
		added: "2026-12-01 23:02:29", age: "1天<br />0时", size: "48.57<br />GB",
		seeders: itzmxSeedersLink("50102", "1"), seedersAlign: ` align="center"`, leechers: "0", snatched: "0",
	},
	{
		// 免费；「软件」分类的图标没有类名，标题那一格里没有副标题（也没有 <br />），完成数在 <a><b> 里
		cat: "410", catName: "软件", catSprite: "appz.png",
		id: "50103", title: itzmxTitle3,
		promo: itzmxPromoFree,
		added: "2026-11-20 01:38:09", age: "12天<br />21时", size: "2.76<br />GB",
		seeders: itzmxSeedersLink("50103", "4"), seedersAlign: ` align="center"`, leechers: "0",
		snatched: `<a href="viewsnatches.php?id=50103"><b>6</b></a>`,
	},
	{
		// 免费；标题与副标题里有 &amp;（样本 search-free 里就有这样的种子），大小写成 MB
		cat: "401", catClass: "c_movies", catName: "电影",
		id: "50104", title: "Demo &amp; Cloe 2025 1080p Blu-ray AVC DTS-HD MA 5.1-DEMO",
		promo: itzmxPromoFree, subtitle: "示例与克洛伊 | Demo &amp; Cloe | 2026",
		added: "2026-10-30 20:11:03", age: "1月<br />3天", size: "712.35<br />MB",
		seeders: itzmxSeedersLink("50104", "12"), seedersAlign: ` align="center"`, leechers: "0",
		snatched: `<a href="viewsnatches.php?id=50104"><b>35</b></a>`,
	},
	{
		// 50% 下载：规则页写着随机促销会有「50%下载」，样本的两页里没有，图标按上游 NexusPHP 的 pro_50pctdown 写
		cat: "405", catClass: "c_anime", catName: "动画",
		id: "50105", title: itzmxTitle5,
		promo: itzmxPromoHalf, subtitle: "示例的朋友很少 第一季 + 特典 [内封中字]",
		added: "2026-12-01 22:55:25", age: "1天<br />0时", size: "77.70<br />GB",
		seeders: `<span class="red">0</span>`, leechers: "0", snatched: "0",
	},
	{
		// 没有优惠：「显示促销种子？」里有「普通」，样本的两页里没有这样的种子，按同一写法去掉了促销图标
		cat: "406", catClass: "c_mv", catName: "MV",
		id: "50106", title: itzmxTitle6,
		subtitle: "示例演唱会",
		added:    "2019-05-01 20:00:00", age: "7年<br />7月", size: "512.00<br />MB",
		seeders: itzmxSeedersLink("50106", "108"), seedersAlign: ` align="center"`, leechers: "0",
		snatched: `<a href="viewsnatches.php?id=50106"><b>1,026</b></a>`,
	},
}

func itzmxSearchPage(rows []itzmxRowSpec) string {
	var b strings.Builder
	b.WriteString(itzmxSearchBox)
	b.WriteString(`<p align="center"><font class="gray"><b title="Alt+Pageup">&lt;&lt;&nbsp;上一页</b></font>&nbsp;&nbsp;&nbsp;&nbsp;&nbsp;&nbsp;<a href="?inclbookmarked=0&amp;incldead=0&amp;spstate=0&amp;page=1"><b title="Alt+Pagedown">下一页&nbsp;&gt;&gt;</b></a><br /><font class="gray"><b>1&nbsp;-&nbsp;100</b></font> | <a href="?inclbookmarked=0&amp;incldead=0&amp;spstate=0&amp;page=1"><b>101&nbsp;-&nbsp;200</b></a></p>
`)
	b.WriteString(itzmxTorrentsHeader)
	for _, r := range rows {
		b.WriteString(itzmxRow(r))
	}
	b.WriteString(`</table>`)
	return itzmxPage(b.String())
}

var itzmxSearchFixture = itzmxSearchPage(itzmxSearchRows)

const (
	itzmxDetailID    = "50201"
	itzmxDetailTitle = "Demo Visage and Soul S01 2026 1080p WEB-DL H.264 AAC-DEMO"
)

// itzmxDetailPage 是种子 50201 的详情页。promo 是 h1 标题后面的促销（样本是 <b>[<font class='free' >免费</font>]</b>，
// 不写剩余时间）。页面上没有 torrent_name、detail_torrent_id 隐藏域，编号只在快速评论表单的 pid 里。
// 「下载」一行是 download.php?id=，「行为」一行是带 passkey 的地址（采集时已换成 REMOVED）
func itzmxDetailPage(promo string) string {
	return itzmxPage(`<h1 align="center" id="top">` + itzmxDetailTitle + `&nbsp;&nbsp;&nbsp; ` + promo + `</h1>
<table width="90%" cellspacing="0" cellpadding="5">
<tr><td class="rowhead" width="13%">下载</td><td class="rowfollow" width="87%" align="left"><a class="index" href="download.php?id=50201">[pt.itzmx.com].[示例借颜].Demo.Visage.and.Soul.2026.S01.Complete.1080p.WEB-DL.H264.AAC-DEMO.torrent</a>&nbsp;&nbsp;<a id="bookmark0" href="javascript: bookmark(50201,0);"><img class="delbookmark" src="pic/trans.gif" alt="Unbookmarked" title="收藏" /></a>&nbsp;&nbsp;&nbsp;由&nbsp;<span class="nowrap"><a  href="userdetails.php?id=90002" class='User_Name'><b>fixture_uploader</b></a> (<b class='User_Name'>(士兵)User</b></b></span>)</span>发布于<span title="2026-11-30 22:14:30">2天1时前</span></td></tr><tr><td class="rowhead nowrap" valign="top" align="right">副标题</td><td class="rowfollow" valign="top" align="left">示例借颜/不一样的她 | 第20集 | 导演: 示例 | 主演: 示例甲 示例乙 [国语/中字]</td></tr> <tr><td class="rowhead nowrap" valign="top" align="right">基本信息</td><td class="rowfollow" valign="top" align="left"><b><b>大小：</b></b>68.32 MB&nbsp;&nbsp;&nbsp;<b>类型:</b>&nbsp;电视剧&nbsp;&nbsp;&nbsp;<b>分辨率:&nbsp;</b>1080p&nbsp;&nbsp;&nbsp;<b>制作组:&nbsp;</b>Other</td></tr>
<tr><td class="rowhead nowrap" valign="top" align="right">行为</td><td class="rowfollow" valign="top" align="left"><a title="下载种子" href="download.php?id=50201&passkey=REMOVED"><img class="dt_download" src="pic/trans.gif" alt="download" />&nbsp;<b><font class="small">下载种子</font></b></a>&nbsp;|&nbsp;<a title="举报该种子违反了规则" href="report.php?torrent=50201"><img class="dt_report" src="pic/trans.gif" alt="report" />&nbsp;<b><font class="small">举报种子</font></b></a></td></tr>
<tr><td class="rowhead" valign="top">字幕</td><td class="rowfollow" align="left" valign="top"><table border="0" cellspacing="0"><tr><td class="embedded">该种子暂无字幕</td></tr></table></td></tr>
<tr><td class="rowhead nowrap" valign="top" align="right"><a href="javascript: klappe_news('descr')"><span class="nowrap"><img class="minus" src="pic/trans.gif" alt="Show/Hide" id="picdescr" title="" /> 简介</span></a></td><td class="rowfollow" valign="top" align="left"><div id='kdescr'><fieldset><legend> 引用 </legend><br /><b>示例官组作品，感谢原制作者发布。</b></fieldset><br /><br />
<img alt="image" src="https://img.example.com/poster/50201.jpg" /><br />
◎片　　名　示例借颜<br />
◎年　　代　2026<br />
◎豆瓣链接　<a class="faqlink" href="https://movie.douban.com/subject/7654321/">https://movie.douban.com/subject/7654321/</a><br />
◎集　　数　24<br />
</div></td></tr>
<tr><td class="rowhead nowrap" valign="top" align="right">热度表</td><td class="rowfollow" valign="top" align="left"><table><tr><td class="no_border_wide"><b>查看: </b>1</td><td class="no_border_wide"><b>点击: </b>6</td><td class="no_border_wide"><b><b>完成:</b> </b><a href="viewsnatches.php?id=50201"><b>4</b>次</a> &lt;--- 点击查看完成详情</td><td class="no_border_wide"><b>最近活动：</b><span title="2026-12-02 11:16:40">12时0分前</span></td></tr></table></td></tr>
<tr><td class="rowhead nowrap" valign="top" align="right"><span id="seeders"></span><span id="leechers"></span>同伴<br /><span id="showpeer"><a href="javascript: viewpeerlist(50201);" class="sublink">[查看列表]</a></span></td><td class="rowfollow" valign="top" align="left"><div id="peercount"><b>3个做种者</b> | <b>0个下载者</b></div><div id="peerlist"></div></td></tr>
<tr><td class="rowhead nowrap" valign="top" align="right">感谢者</td><td class="rowfollow" valign="top" align="left"><span id="nothanks">暂无感谢者</span></td></tr>
</table>
<br /><br /><table style='border:1px solid #000000;'><tr><td class="text" align="center"><b>快速评论</b><br /><br /><form id="compose" name="comment" method="post" action="comment.php?action=add&amp;type=torrent" onsubmit="return postvalid(this);"><input type="hidden" name="pid" value="50201" /><br /><textarea name='body' cols="100" rows="8" style="width: 450px"></textarea><input type="submit" class="btn" value="添加" /></form></td></tr></table>`)
}

const itzmxDetailPromo = `<b>[<font class='free' >免费</font>]</b>`

var itzmxDetailFixture = itzmxDetailPage(itzmxDetailPromo)

// 首页：用户栏之外只留一段公告（样本的公告、趣味盒、在线用户名单没有带上）
var itzmxIndexFixture = itzmxPage(`<table class="main" width="940" border="0" cellspacing="0" cellpadding="0"><tr><td class="embedded" ><h2>最近消息</h2><table width="100%"><tr><td class="text">示例公告</td></tr></table></td></tr></table>`)

// itzmxUserdetailsPage 是个人页。「传输」一格只有上传量与下载量（样本里下载量是 0，NexusPHP 这时不显示分享率），
// 「等级」是 title="(士兵)User" 的图标，「魔力值」一行是 0.0。样本的「当前IP」一行（含归属地）没有带上
func itzmxUserdetailsPage(uploaded, downloaded, level, bonus string) string {
	return itzmxPage(`<h1 style='margin:0px'><span class="nowrap"><b>fixture_user</b></span><img src="pic/flag/china.gif" alt="中国" style='margin-left: 8pt' /></h1><table class="main" width="940" border="0" cellspacing="0" cellpadding="0"><tr><td class="embedded" ><h2>清除冗余种子，点击<a class="altlink" href="takeflush.php?id=90001">这里</a></h2>
<table width="100%" border="1" cellspacing="0" cellpadding="5">
<tr><td width="1%" class="rowhead nowrap" valign="top" align="right">邀请</td><td width="99%" class="rowfollow" valign="top" align="left">没有邀请资格</td></tr>
<tr><td width="1%" class="rowhead nowrap" valign="top" align="right">加入日期</td><td width="99%" class="rowfollow" valign="top" align="left">2026-12-02 02:58:49 (<span title="2026-12-02 02:58:49">20时18分前</span>)</td></tr>
<tr><td width="1%" class="rowhead nowrap" valign="top" align="right">最近动向</td><td width="99%" class="rowfollow" valign="top" align="left">2026-12-02 23:16:49 (<span title="2026-12-02 23:16:49">&lt; 1分前</span>)</td></tr>
<tr><td width="1%" class="rowhead nowrap" valign="top" align="right">最近动向(地点)</td><td width="99%" class="rowfollow" valign="top" align="left"></td></tr>
<tr><td width="1%" class="rowhead nowrap" valign="top" align="right">传输</td><td width="99%" class="rowfollow" valign="top" align="left"><table border="0" cellspacing="0" cellpadding="0"><tr><td class="embedded"><strong>上传量</strong>:  ` + uploaded + `</td><td class="embedded">&nbsp;&nbsp;<strong>下载量</strong>:  ` + downloaded + `</td></tr></table></td></tr>
<tr><td width="1%" class="rowhead nowrap" valign="top" align="right">BT时间</td><td width="99%" class="rowfollow" valign="top" align="left"><table border="0" cellspacing="0" cellpadding="0"><tr><td class="embedded"><strong>做种时间</strong>:  0:00</td><td class="embedded">&nbsp;&nbsp;<strong>下载时间</strong>:  0:00</td></tr></table></td></tr>
<tr><td width="1%" class="rowhead nowrap" valign="top" align="right">性别</td><td width="99%" class="rowfollow" valign="top" align="left"><img class='male' src='pic/trans.gif' alt='Male' title='男生' style='margin-left: 4pt' /></td></tr>
<tr><td width="1%" class="rowhead nowrap" valign="top" align="right">等级</td><td width="99%" class="rowfollow" valign="top" align="left"><img alt="` + level + `" title="` + level + `" src="pic/user.gif" /> </td></tr>
<tr><td width="1%" class="rowhead nowrap" valign="top" align="right">种子评论</td><td width="99%" class="rowfollow" valign="top" align="left">0</td></tr>
<tr><td width="1%" class="rowhead nowrap" valign="top" align="right">论坛帖子</td><td width="99%" class="rowfollow" valign="top" align="left">0</td></tr>
<tr><td width="1%" class="rowhead nowrap" valign="top" align="right">魔力值</td><td width="99%" class="rowfollow" valign="top" align="left">` + bonus + `</td></tr>
<tr><td width="1%" class="rowhead nowrap" valign="top" align="right">当前做种</td><td width="99%" class="rowfollow" valign="top" align="left"><a href="javascript: getusertorrentlistajax('90001', 'seeding', 'ka1'); klappe_news('a1')"><img class="plus" src="pic/trans.gif" id="pica1" alt="Show/Hide" title="显示/隐藏" />   <u>[显示/隐藏]</u></a><div id="ka1" style="display: none;"></div></td></tr>
<tr><td width="1%" class="rowhead nowrap" valign="top" align="right">完成种子</td><td width="99%" class="rowfollow" valign="top" align="left"><a href="javascript: getusertorrentlistajax('90001', 'completed', 'ka3'); klappe_news('a3')"><img class="plus" src="pic/trans.gif" id="pica3" alt="Show/Hide" title="显示/隐藏" />   <u>[显示/隐藏]</u></a><div id="ka3" style="display: none;"></div></td></tr>
</table>
</td></tr></table>`)
}

var itzmxUserdetailsFixture = itzmxUserdetailsPage("0.00 KB", "0.00 KB", "(士兵)User", "0.0")

// itzmxBonusPage 是魔力值页：交换表格之后是「魔力值到底是什么玩意儿」的公式说明，最后一句是「你当前每小时能获取…个魔力值 (A = …)」；
// 「其他获取方式」里没有签到
func itzmxBonusPage(perHour, a string) string {
	return itzmxPage(`<table width="940" cellspacing="0" cellpadding="5">
<tr><td class="colhead" colspan="4" align="center"><font class="big">PT分享站 - itzmx.com魔力值系统</font></td></tr>
<tr><td class="text" align="center" colspan="4">用你的魔力值（当前0.0）换东东！<br /><b>如果按钮不可点，则你的魔力值不足以交换该项。</b></td></tr>
<tr><td class="colhead" align="center">项目</td><td class="colhead" align="left">简介</td><td class="colhead" align="center">价格</td><td class="colhead" align="center">交换</td></tr><tr><form action="?action=exchange" method="post"><td class="rowhead_center"><input type="hidden" name="option" value="1" /><b>1</b></td><td class="rowfollow" align='left'><h1>1.0 GB上传量</h1>如果有足够的魔力值，你可以用它来换取上传量。</td><td class="rowfollow" align='center'>500</td><td class="rowfollow" align="center"><input type="submit" name="submit" value="交换" /></td></form></tr>
</table>
<table width="940" cellspacing="0" cellpadding="5">
<tr><td class="colhead" align="center"><font class="big">魔力值到底是什么玩意儿，我怎样才能得到它？</font></td></tr>
<tr><td class="text" align="left">
<h1>做种每小时将得到如下的魔力值</h1><ul><li>1个魔力值 * <i>你的做种数</i> (做种数最多计20个)</li><li>每小时获得的魔力值点数由下面的公式给出<br />
式中<ul><li><b>T0</b>为参数。<b>T0</b> = 2</li><li><b>N0</b>为参数。<b>N0</b> = 5</li><li><b>B0</b>为参数，代表用户1小时获得魔力值的上限。<b>B0</b> = 150</li><li><b>L</b>为参数。<b>L</b> = 300</li></ul>简言之，为做种人数少、文件体积大的种子做种能获得更多魔力值。</li></ul><div align="center">你当前每小时能获取` + perHour + `个魔力值 (A = ` + a + `)</div>
<h1>其他获取方式</h1><ul><li>发布新种子 = <b>20</b>个魔力值</li><li>发布种子、候选的评论 = <b>1</b>个魔力值</li><li>参与一次调查投票 = <b>1</b>个魔力值</li><li>参与一次候选投票 = <b>1</b>个魔力值</li><li>说谢谢 = <b>0.5</b>个魔力值</li></ul>
</td></tr></table>`)
}

var itzmxBonusFixture = itzmxBonusPage("0", "0")

// 做种列表（getusertorrentlistajax.php?userid=…&type=seeding）：样本里没有在做种的种子
const itzmxSeedingEmpty = "没有记录"

// 登录页：Cookie 失效时 index.php 跳到 login.php。表单提交到 takelogin.php，要填图片验证码
const itzmxLoginFixture = `<!DOCTYPE html PUBLIC "-//W3C//DTD XHTML 1.0 Transitional//EN" "http://www.w3.org/TR/xhtml1/DTD/xhtml1-transitional.dtd">
<html xmlns="http://www.w3.org/1999/xhtml">
<head>
<meta http-equiv="Content-Type" content="text/html; charset=utf-8" />
<title>PT分享站 - itzmx.com</title>
</head>
<body>
<table class="head" cellspacing="0" cellpadding="0" align="center"><tr><td class="clear"><div class="logo">PT分享站 - itzmx.com</div></td></tr></table>
<table class="mainouter" width="90%" cellspacing="0" cellpadding="5" align="center">
	<tr><td id="nav_block" class="text" align="center">
			<a href="login.php"><font class="big"><b>登录</b></font></a> / <a href="signup.php"><font class="big"><b>注册</b></font></a>
<form method="post" action="takelogin.php">
<p><b>注意</b>: 你需要启用cookies才能登录或切换语言<br /> [<b>5</b>] 次连续登录失败将导致你的IP地址被禁用!</p>
<table border="0" cellpadding="5">
<tr><td class="rowhead">用户名：</td><td class="rowfollow" align="left"><input type="text" name="username" style="width: 180px; border: 1px solid gray" /></td></tr>
<tr><td class="rowhead">密码：</td><td class="rowfollow" align="left"><input type="password" name="password" style="width: 180px; border: 1px solid gray"/></td></tr>
<tr><td class="rowhead">验证图片：</td><td align="left"><img src="image.php?action=regimage&amp;imagehash=00000000000000000000000000000000" border="0" alt="CAPTCHA" /></td></tr><tr><td class="rowhead">验证码：</td><td align="left"><input type="text" autocomplete="off" style="width: 180px; border: 1px solid gray" name="imagestring" value="" /><input type="hidden" name="imagehash" value="00000000000000000000000000000000" /></td></tr>
<tr><td class="toolbox" colspan="2" align="right"><input type="submit" value="登录" class="btn" /> <input type="reset" value="重置" class="btn" /></td></tr>
</table>
</form>
<p>还没有账号? 马上<a href="signup.php"><b>注册</b></a>！</p>
</td></tr></table></body></html>`

// 第一次下载提示页：Cookie 下载 download.php?id= 时站点先回这一页（样本 download-notice），带 letdown=1 才给种子文件
var itzmxDownloadNoticeFixture = itzmxPage(`<table class="main" width="940" border="0" cellspacing="0" cellpadding="0"><tr><td class="embedded" ><h2>第一次下载提示</h2>
<table width="100%"><tr>
<td colspan="2" class="text" align="left"><p>你好！<br />这可能是你<b>第一次</b>在本站下载种子。<br />在此之前请阅读以下几个简短的注意事项。</p></td></tr>
<tr>
<td class="text" colspan="2">
<form action="?" method="post"><p>了解更多信息，见<a class="faqlink" href="rules.php" target="_blank">规则</a>和<a class="faqlink" href="faq.php" target="_blank">常见问题</a><br />
<input type="hidden" name="id" value="50201" />
<input type="hidden" name="type" value="firsttime" />
<input type="checkbox" name="hidenotice" id="hidenotice" value="1" checked="checked" /><label for="hidenotice">下次不显示此提示</label>
</p>
<div><input type="submit" name="submit" id="continuedownload" style="font-size: 20pt; height: 40px;" value="下载种子文件" /></div>
</form>
</td>
</tr>
</table>
</td></tr></table>`)

// 一个最小的种子文件（bencode 字典）。tracker 地址采集时没有读到（下载回的是提示页），这里随手写站点的地址，测试不认它
const itzmxTorrentFile = "d8:announce33:https://pt.itzmx.com/announce.php4:infod6:lengthi1e4:name4:demo12:piece lengthi16384e6:pieces20:aaaaaaaaaaaaaaaaaaaaee"

func getITZMXDef(t *testing.T) *v2.SiteDefinition {
	t.Helper()
	def, ok := v2.GetDefinitionRegistry().Get("itzmx")
	require.True(t, ok, "itzmx definition not found")
	return def
}

// itzmxServer 回固定的页面（值是字符串），或者按请求回页面（值是 func(*http.Request) string），记下每个地址收到的查询串与 Cookie。
type itzmxServer struct {
	*httptest.Server
	mu      sync.Mutex
	queries map[string][]string
	cookies map[string]string
}

func newITZMXServer(t *testing.T, pages map[string]any) *itzmxServer {
	t.Helper()
	is := &itzmxServer{queries: map[string][]string{}, cookies: map[string]string{}}
	mux := http.NewServeMux()
	for path, page := range pages {
		mux.HandleFunc(path, func(w http.ResponseWriter, r *http.Request) {
			is.mu.Lock()
			is.queries[r.URL.Path] = append(is.queries[r.URL.Path], r.URL.RawQuery)
			is.cookies[r.URL.Path] = r.Header.Get("Cookie")
			is.mu.Unlock()
			var body string
			switch p := page.(type) {
			case string:
				body = p
			case func(*http.Request) string:
				body = p(r)
			default:
				t.Errorf("page %s: unsupported type %T", path, page)
			}
			if strings.HasPrefix(body, "d8:") {
				w.Header().Set("Content-Type", "application/x-bittorrent")
			} else {
				w.Header().Set("Content-Type", "text/html; charset=utf-8")
			}
			_, _ = w.Write([]byte(body))
		})
	}
	is.Server = httptest.NewServer(mux)
	t.Cleanup(is.Close)
	return is
}

func (is *itzmxServer) query(path string) []string {
	is.mu.Lock()
	defer is.mu.Unlock()
	return append([]string(nil), is.queries[path]...)
}

func (is *itzmxServer) cookie(path string) string {
	is.mu.Lock()
	defer is.mu.Unlock()
	return is.cookies[path]
}

// itzmxCookie 是采集到的登录 Cookie 名（值是示例）
const itzmxCookie = "c_secure_uid=OTAwMDE%3D; c_secure_pass=demo; c_secure_ssl=eWVhaA%3D%3D; c_secure_tracker_ssl=eWVhaA%3D%3D; c_secure_login=bm9wZQ%3D%3D"

// site 是和生产上一样由 SiteFactory 建的站点实例（定义里的选择器并进默认值），只是地址换成测试服务器。
func (is *itzmxServer) site(t *testing.T) *v2.BaseSite[v2.NexusPHPRequest, v2.NexusPHPResponse] {
	t.Helper()
	opts, err := json.Marshal(map[string]string{"cookie": itzmxCookie})
	require.NoError(t, err)
	site, err := v2.NewSiteFactory(nil).CreateSite(v2.SiteConfig{
		ID: "itzmx", BaseURL: is.URL, Options: opts, RateLimit: 100, RateBurst: 10,
	})
	require.NoError(t, err)
	base, ok := site.(*v2.BaseSite[v2.NexusPHPRequest, v2.NexusPHPResponse])
	require.True(t, ok)
	return base
}

func (is *itzmxServer) driver(t *testing.T) *v2.NexusPHPDriver {
	t.Helper()
	d, ok := is.site(t).GetDriver().(*v2.NexusPHPDriver)
	require.True(t, ok)
	return d
}

func testITZMXSearch(t *testing.T) {
	is := newITZMXServer(t, map[string]any{"/torrents.php": itzmxSearchFixture})

	items, err := is.site(t).Search(context.Background(), v2.SearchQuery{Keyword: "Demo"})
	require.NoError(t, err)
	require.Len(t, items, len(itzmxSearchRows), "表头不算种子")

	q, err := url.ParseQuery(is.query("/torrents.php")[0])
	require.NoError(t, err)
	assert.Equal(t, "Demo", q.Get("search"))
	assert.Equal(t, itzmxCookie, is.cookie("/torrents.php"))

	gib, mib := float64(1<<30), float64(1<<20)
	cst := v2.CSTLocation
	now := time.Date(2026, 12, 2, 15, 17, 12, 0, time.UTC) // 采集列表的时刻

	twoUpFree := items[0]
	assert.Equal(t, "50101", twoUpFree.ID)
	assert.Equal(t, itzmxTitle1, twoUpFree.Title, "截短的标题按链接的 title 还原；「(新)」不拼进标题")
	assert.Equal(t, "示例的我 Demo Super Hero 2021 2160p 60FPS WEB-DL H265 AAC-DEMO", twoUpFree.Subtitle)
	assert.Equal(t, v2.Discount2xFree, twoUpFree.DiscountLevel, "pro_free2up 是 2X 免费，不是免费")
	assert.True(t, twoUpFree.DiscountEndTime.IsZero(), "图标没有提示，列表不写结束时间：%v", twoUpFree.DiscountEndTime)
	assert.Equal(t, v2.FreeUnknown, twoUpFree.Promotion(now).Validity, "免费但不知道什么时候结束，不当成长期免费")
	assert.Equal(t, int64(3.48*gib), twoUpFree.SizeBytes, "大小是「3.48<br />GB」")
	assert.Equal(t, 0, twoUpFree.Seeders, "做种数是 <span class=\"red\">0</span>")
	assert.Equal(t, 1, twoUpFree.Leechers, "下载数在 <b><a> 里")
	assert.Equal(t, 0, twoUpFree.Snatched)
	assert.Equal(t, "电影", twoUpFree.Category)
	assert.Equal(t, time.Date(2026, 12, 2, 14, 45, 15, 0, cst).Unix(), twoUpFree.UploadedAt, "发布时间取 span 的 title，按北京时间")
	assert.Equal(t, is.URL+"/details.php?id=50101&hit=1", twoUpFree.URL)
	assert.Equal(t, "/api/site/itzmx/torrent/50101/download", twoUpFree.DownloadURL)

	twoUp := items[1]
	assert.Equal(t, "50102", twoUp.ID, "做种数那一格也链到详情页，编号仍取标题链接")
	assert.Equal(t, itzmxTitle2, twoUp.Title)
	assert.Equal(t, "示例档案 | 全41集 | 1080P | 类型:剧情/悬疑 | 主演:示例甲/示例乙", twoUp.Subtitle)
	assert.Equal(t, v2.Discount2xUp, twoUp.DiscountLevel)
	assert.Equal(t, v2.FreeNotFree, twoUp.Promotion(now).Validity, "2X 不免费")
	assert.Equal(t, int64(48.57*gib), twoUp.SizeBytes)
	assert.Equal(t, 1, twoUp.Seeders, "做种数在 <b><a> 里")
	assert.Equal(t, 0, twoUp.Leechers, "下载数是裸文字 0")
	assert.Equal(t, "电视剧", twoUp.Category)
	assert.Equal(t, time.Date(2026, 12, 1, 23, 2, 29, 0, cst).Unix(), twoUp.UploadedAt)

	app := items[2]
	assert.Equal(t, "50103", app.ID)
	assert.Equal(t, itzmxTitle3, app.Title)
	assert.Empty(t, app.Subtitle, "标题那一格里没有副标题，下载与收藏那一格里的 <br /> 不算")
	assert.Equal(t, v2.DiscountFree, app.DiscountLevel)
	assert.True(t, app.DiscountEndTime.IsZero())
	assert.Equal(t, v2.FreeUnknown, app.Promotion(now).Validity)
	assert.Equal(t, "软件", app.Category, "分类图标没有类名时也取 alt")
	assert.Equal(t, 4, app.Seeders)
	assert.Equal(t, 6, app.Snatched, "完成数在 <a><b> 里")

	amp := items[3]
	assert.Equal(t, "50104", amp.ID)
	assert.Equal(t, itzmxTitle4, amp.Title, "title 里的 &amp; 要还原")
	assert.Equal(t, "示例与克洛伊 | Demo & Cloe | 2026", amp.Subtitle, "副标题里的 &amp; 要还原")
	assert.Equal(t, v2.DiscountFree, amp.DiscountLevel)
	assert.Equal(t, int64(712.35*mib), amp.SizeBytes, "大小是 MB")
	assert.Equal(t, 12, amp.Seeders)
	assert.Equal(t, 35, amp.Snatched)

	half := items[4]
	assert.Equal(t, "50105", half.ID)
	assert.Equal(t, v2.DiscountPercent50, half.DiscountLevel, "pro_50pctdown 是 50%")
	assert.Equal(t, "动画", half.Category)
	assert.Equal(t, int64(77.70*gib), half.SizeBytes)

	plain := items[5]
	assert.Equal(t, "50106", plain.ID)
	assert.Equal(t, itzmxTitle6, plain.Title)
	assert.Equal(t, v2.DiscountNone, plain.DiscountLevel)
	assert.True(t, plain.DiscountEndTime.IsZero())
	assert.Equal(t, int64(512*mib), plain.SizeBytes)
	assert.Equal(t, 108, plain.Seeders)
	assert.Equal(t, 1026, plain.Snatched, "完成数「1,026」带千分位")

	for _, it := range items {
		assert.False(t, it.HasHR, "%s：列表上没有 H&R 标记", it.ID)
		assert.Empty(t, it.DiscountErr, it.ID)
		assert.Equal(t, "itzmx", it.SourceSite, it.ID)
	}
}

// 只看免费：torrents.php?spstate=2（「显示促销种子？」里「免费」的值；样本 search-free 就是这一页）
func TestITZMX_SearchFreeOnly(t *testing.T) {
	is := newITZMXServer(t, map[string]any{"/torrents.php": itzmxSearchFixture})
	_, err := is.site(t).Search(context.Background(), v2.SearchQuery{FreeOnly: true})
	require.NoError(t, err)
	q, err := url.ParseQuery(is.query("/torrents.php")[0])
	require.NoError(t, err)
	assert.Equal(t, "2", q.Get("spstate"))
}

// 搜不到东西：样本里没有这样的页面。照登录以后的页面（有用户栏）、种子列表只剩表头来测：列表是空的，不报错；
// 回登录页时报 Cookie 失效，不当成空列表，也不当成二次验证页
func TestITZMX_SearchEmptyAndLoginPage(t *testing.T) {
	is := newITZMXServer(t, map[string]any{"/torrents.php": itzmxSearchPage(nil)})
	items, err := is.site(t).Search(context.Background(), v2.SearchQuery{Keyword: "nothing"})
	require.NoError(t, err)
	assert.Empty(t, items)

	login := newITZMXServer(t, map[string]any{"/torrents.php": itzmxLoginFixture})
	_, err = login.site(t).Search(context.Background(), v2.SearchQuery{Keyword: "Demo"})
	require.Error(t, err)
	assert.ErrorIs(t, err, v2.ErrSessionExpired)
	assert.NotErrorIs(t, err, v2.Err2FARequired)
}

func testITZMXDetail(t *testing.T) {
	def := getITZMXDef(t)
	parser := v2.NewNexusPHPParserFromDefinition(def)

	doc := FixtureDoc(t, "itzmx_detail", itzmxDetailFixture)
	info := parser.ParseAll(doc.Selection)
	assert.Equal(t, itzmxDetailID, info.TorrentID, "没有隐藏域，编号取快速评论表单的 pid")
	assert.Equal(t, itzmxDetailTitle, info.Title, "标题取 h1，去掉后面的 [免费]")
	assert.Equal(t, v2.DiscountFree, info.DiscountLevel, "h1 里的 <font class='free'>免费</font>")
	assert.True(t, info.DiscountEnd.IsZero(),
		"详情页不写剩余时间，「下载」一行的发布时间、「热度表」的最近活动都不是结束时间：%v", info.DiscountEnd)
	assert.Empty(t, info.DiscountErr)
	assert.InDelta(t, 68.32, info.SizeMB, 0.01, "「大小：68.32 MB」")
	assert.False(t, info.HasHR, "详情页没有 H&R 标记")
	assert.Empty(t, info.IMDbID, "简介里没有 IMDb 链接")
	assert.Equal(t, "7654321", info.DoubanID)
	assert.Equal(t, "download.php?id=50201", doc.Find(def.Selectors.DetailDownloadLink).First().AttrOr("href", ""),
		"「下载」一行，不是「行为」里带 passkey 的地址")
	assert.Equal(t, "示例借颜/不一样的她 | 第20集 | 导演: 示例 | 主演: 示例甲 示例乙 [国语/中字]",
		strings.TrimSpace(doc.Find(def.Selectors.DetailSubtitle).First().Text()))

	// 没有优惠的种子：样本里没有这样的详情页（采集包也提示缺少），按同一页去掉 h1 后面的促销来测
	plain := parser.ParseAll(FixtureDoc(t, "itzmx_detail_plain", itzmxDetailPage("")).Selection)
	assert.Equal(t, v2.DiscountNone, plain.DiscountLevel)
	assert.True(t, plain.DiscountEnd.IsZero())
	assert.Equal(t, itzmxDetailTitle, plain.Title)
	assert.Equal(t, itzmxDetailID, plain.TorrentID)

	// RSS 取详情：按 link 里的编号取一次详情页；列表也不写结束时间，不去免费列表补
	is := newITZMXServer(t, map[string]any{
		"/details.php":  itzmxDetailFixture,
		"/torrents.php": itzmxSearchFixture,
	})
	item, err := is.site(t).GetDetailFetcher().GetTorrentDetail(context.Background(),
		"", "https://pt.itzmx.com/details.php?id=50201", "")
	require.NoError(t, err)
	assert.Equal(t, itzmxDetailID, item.ID)
	assert.Equal(t, itzmxDetailTitle, item.Title)
	assert.Equal(t, v2.DiscountFree, item.DiscountLevel)
	assert.True(t, item.DiscountEndTime.IsZero(), "%v", item.DiscountEndTime)
	assert.Equal(t, v2.FreeUnknown, item.Promotion(time.Now()).Validity, "免费、结束时间未知")
	assert.InDelta(t, 68.32*float64(1<<20), float64(item.SizeBytes), 1)
	assert.False(t, item.HasHR)
	queries := is.query("/details.php")
	require.Len(t, queries, 1)
	q, err := url.ParseQuery(queries[0])
	require.NoError(t, err)
	assert.Equal(t, itzmxDetailID, q.Get("id"))
	assert.Empty(t, is.query("/torrents.php"), "列表上也没有结束时间，不去免费列表补")
}

// 详情页 h1 的促销文字：样本里只有 free；其余按上游 NexusPHP 的类名与简体文字（规则页写了 50% 下载、免费&2x 上传、2x 上传、
// 50%&2x，「显示促销种子？」里还有 30%）
func TestITZMX_DetailPromotionClasses(t *testing.T) {
	parser := v2.NewNexusPHPParserFromDefinition(getITZMXDef(t))
	cases := []struct {
		class, word string
		want        v2.DiscountLevel
	}{
		{"free", "免费", v2.DiscountFree},
		{"twoup", "2X", v2.Discount2xUp},
		{"twoupfree", "2X免费", v2.Discount2xFree},
		{"halfdown", "50%", v2.DiscountPercent50},
		{"twouphalfdown", "2X 50%", v2.Discount2x50},
		{"thirtypercent", "30%", v2.DiscountPercent30},
	}
	for _, tc := range cases {
		page := itzmxDetailPage(`<b>[<font class='` + tc.class + `' >` + tc.word + `</font>]</b>`)
		info := parser.ParseAll(FixtureDoc(t, "itzmx_detail_"+tc.class, page).Selection)
		assert.Equal(t, tc.want, info.DiscountLevel, tc.class)
		assert.Equal(t, itzmxDetailTitle, info.Title, "%s：标题去掉后面的 [%s]", tc.class, tc.word)
	}
}

// itzmxRawSelector 去掉选择器最后的 parse* 过滤器，只留正则：正则没匹配上时 parseSize、parseNumber 也给 0，
// 样本里的数都是 0，要看取到的原文才知道选择器与正则确实对上了页面
func itzmxRawSelector(t *testing.T, def *v2.SiteDefinition, field string) v2.FieldSelector {
	t.Helper()
	sel, ok := def.UserInfo.Selectors[field]
	require.True(t, ok, "selector %q missing", field)
	raw := sel
	raw.Filters = nil
	for _, f := range sel.Filters {
		if strings.HasPrefix(f.Name, "parse") {
			break
		}
		raw.Filters = append(raw.Filters, f)
	}
	return raw
}

func testITZMXUserInfo(t *testing.T) {
	def := getITZMXDef(t)
	driver := newTestNexusPHPDriver(def)
	cst := v2.CSTLocation

	pages := []struct {
		name    string
		fixture string
		raw     map[string]string // 选择器与正则取到的原文
		want    map[string]string // 整条过滤器链的结果
	}{
		{
			"index", itzmxIndexFixture,
			map[string]string{"ratio": "---", "seeding": "0", "leeching": "0"},
			map[string]string{"id": "90001", "name": "fixture_user", "ratio": "---", "seeding": "0", "leeching": "0"},
		},
		{
			"userdetails", itzmxUserdetailsFixture,
			map[string]string{"uploaded": "0.00 KB", "downloaded": "0.00 KB", "bonus": "0.0"},
			map[string]string{
				"uploaded":     "0",
				"downloaded":   "0",
				"levelName":    "(士兵)User",
				"bonus":        "0",
				"joinTime":     strconv.FormatInt(time.Date(2026, 12, 2, 2, 58, 49, 0, cst).Unix(), 10),
				"lastAccessAt": strconv.FormatInt(time.Date(2026, 12, 2, 23, 16, 49, 0, cst).Unix(), 10),
			},
		},
		{
			"mybonus", itzmxBonusFixture,
			// 取「每小时能获取」后面的数，不取括号里的 A 值，也不取前面公式说明里的数
			map[string]string{"bonusPerHour": "0"},
			map[string]string{"bonusPerHour": "0"},
		},
	}
	for _, page := range pages {
		t.Run(page.name, func(t *testing.T) {
			doc := FixtureDoc(t, "itzmx_"+page.name, page.fixture)
			for field, want := range page.raw {
				assert.Equal(t, want, driver.ExtractFieldValuePublic(doc, itzmxRawSelector(t, def, field)), "raw %q", field)
			}
			for field, want := range page.want {
				sel, ok := def.UserInfo.Selectors[field]
				require.True(t, ok, "selector %q missing", field)
				assert.Equal(t, want, driver.ExtractFieldValuePublic(doc, sel), "field %q", field)
			}
		})
	}
}

// 走 GetUserInfo 全流程（样本里的数都是 0）：首页取 ID、用户名、分享率与做种、下载数，个人页按 ID 取流量、等级、魔力值与时间，
// 魔力值页取时魔，做种列表按 ID 取（采集时是「没有记录」）
func TestITZMX_GetUserInfo(t *testing.T) {
	def := getITZMXDef(t)
	is := newITZMXServer(t, map[string]any{
		"/index.php":                  itzmxIndexFixture,
		"/userdetails.php":            itzmxUserdetailsFixture,
		"/mybonus.php":                itzmxBonusFixture,
		"/getusertorrentlistajax.php": itzmxSeedingEmpty,
	})

	info, err := is.site(t).GetUserInfo(context.Background())
	require.NoError(t, err)

	assert.Equal(t, []string{"id=90001"}, is.query("/userdetails.php"))
	assert.Equal(t, []string{""}, is.query("/mybonus.php"))
	seedingQ := is.query("/getusertorrentlistajax.php")
	require.Len(t, seedingQ, 1)
	sq, err := url.ParseQuery(seedingQ[0])
	require.NoError(t, err)
	assert.Equal(t, "90001", sq.Get("userid"))
	assert.Equal(t, "seeding", sq.Get("type"))
	assert.Equal(t, itzmxCookie, is.cookie("/userdetails.php"))

	cst := v2.CSTLocation
	assert.Equal(t, "90001", info.UserID)
	assert.Equal(t, "fixture_user", info.Username)
	assert.Zero(t, info.Uploaded)
	assert.Zero(t, info.Downloaded)
	assert.Zero(t, info.Ratio, "「---」是没有流量，按 0 记")
	assert.Zero(t, info.Bonus)
	assert.Zero(t, info.BonusPerHour)
	assert.Zero(t, info.TrueUploaded, "个人页没有实际上传量")
	assert.Zero(t, info.SeedingBonus, "站点没有做种积分")
	assert.Zero(t, info.Seeding)
	assert.Zero(t, info.SeederSize)
	assert.Equal(t, "(士兵)User", info.LevelName)
	assert.Equal(t, time.Date(2026, 12, 2, 2, 58, 49, 0, cst).Unix(), info.JoinDate)
	assert.Equal(t, time.Date(2026, 12, 2, 23, 16, 49, 0, cst).Unix(), info.LastAccess)
	assert.Zero(t, info.HnRUnsatisfied, "页面上没有 H&R 计数")
	assert.Equal(t, 1, v2.GuessUserLevelID(&info, def.LevelRequirements), "「(士兵)User」是 User")

	// 保号探测：NexusPHP 的分类按个人页「最近动向」记最近访问，不用探测时间兜底
	clock := sitelogin.NewFakeClock(time.Date(2026, 12, 2, 15, 20, 0, 0, time.UTC))
	probe := sitelogin.ClassifyUserInfo(def, info, nil, clock)
	require.Equal(t, sitelogin.OK, probe.Status, probe.Diagnostic)
	require.NotNil(t, probe.LastAccessAt)
	assert.Equal(t, time.Date(2026, 12, 2, 23, 16, 49, 0, cst).Unix(), probe.LastAccessAt.Unix())
}

// 数不为 0 时：样本里没有这样的页面，按 NexusPHP 的通用写法在同一结构里换了数值——用户栏的分享率不到 1 时包在
// <font color="…"> 里、只上传没下载时写「Inf.」，流量按 mksize 写成「512.00 GB」「1.000 TB」，魔力值带千分位，
// 时魔与 A 值是小数。这条证明的是选择器与正则，不是站点的实际写法
func TestITZMX_GetUserInfoNonZero(t *testing.T) {
	gib, tib := float64(1<<30), float64(1<<40)
	cases := []struct {
		name      string
		ratio     string
		up, down  string
		wantRatio float64
		wantUp    int64
		wantDown  int64
	}{
		{"分享率不到 1", `<font color="#880000">0.500</font>`, "512.00 GB", "1.000 TB", 0.5, int64(512 * gib), int64(tib)},
		{"分享率大于 1", `<font color="#000000">2.345</font>`, "2.345 TB", "1.000 TB", 2.345, int64(2.345 * tib), int64(tib)},
		{"只上传没下载", "Inf.", "12.50 GB", "0.00 KB", v2.InfiniteRatio, int64(12.5 * gib), 0},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			index := itzmxPageWith(itzmxInfoBlock("12,345.6", tc.ratio, tc.up, tc.down, "3", "1"), `<h2>最近消息</h2>`)
			is := newITZMXServer(t, map[string]any{
				"/index.php":                  index,
				"/userdetails.php":            itzmxUserdetailsPage(tc.up, tc.down, "(排长)Power User", "12345.6"),
				"/mybonus.php":                itzmxBonusPage("6.512", "98.7"),
				"/getusertorrentlistajax.php": itzmxSeedingEmpty,
			})
			info, err := is.site(t).GetUserInfo(context.Background())
			// 首页说在做种、做种列表却是「没有记录」：做种体积按没取到算（保存时沿用上一次的），其余照常交回
			var partial *v2.PartialUserInfoError
			require.ErrorAs(t, err, &partial)
			assert.Equal(t, []string{"seederSize"}, partial.Missing)
			assert.InDelta(t, tc.wantRatio, info.Ratio, 1e-9)
			assert.Equal(t, tc.wantUp, info.Uploaded)
			assert.Equal(t, tc.wantDown, info.Downloaded)
			assert.InDelta(t, 12345.6, info.Bonus, 1e-6)
			assert.InDelta(t, 6.512, info.BonusPerHour, 1e-9, "取「每小时能获取」后面的数，不取 A 值")
			assert.Equal(t, 3, info.Seeding)
			assert.Equal(t, 1, info.Leeching)
			assert.Equal(t, "(排长)Power User", info.LevelName)
			assert.Equal(t, 2, v2.GuessUserLevelID(&info, getITZMXDef(t).LevelRequirements))
		})
	}
}

// Cookie 失效：首页跳到登录页（表单提交到 takelogin.php），报会话过期，不当成取到了空的用户信息
func TestITZMX_GetUserInfoLoginPage(t *testing.T) {
	is := newITZMXServer(t, map[string]any{
		"/index.php":   itzmxLoginFixture,
		"/mybonus.php": itzmxLoginFixture,
	})

	_, err := is.driver(t).GetUserInfo(context.Background())
	require.Error(t, err)
	assert.ErrorIs(t, err, v2.ErrSessionExpired)
	assert.NotErrorIs(t, err, v2.Err2FARequired)
}

// 按编号下载：先取详情页，再按「下载」一行的 download.php?id= 带着 Cookie 下载（不用「行为」里带 passkey 的地址）。
// 站点先回「第一次下载提示」页（样本 download-notice）时带上 letdown=1 再下一次；回登录页时报错，不当成种子文件
func TestITZMX_Download(t *testing.T) {
	download := func(r *http.Request) string {
		if r.URL.Query().Get("letdown") == "1" {
			return itzmxTorrentFile
		}
		return itzmxDownloadNoticeFixture
	}
	is := newITZMXServer(t, map[string]any{
		"/details.php":  itzmxDetailFixture,
		"/download.php": download,
	})

	data, err := is.site(t).Download(context.Background(), itzmxDetailID)
	require.NoError(t, err)
	assert.Equal(t, itzmxTorrentFile, string(data))
	parsed, err := v2.ParseTorrent(data)
	require.NoError(t, err, "下到的要是能解析的种子文件")
	assert.Equal(t, "demo", parsed.Name)
	assert.Equal(t, []string{"id=50201", "id=50201&letdown=1"}, is.query("/download.php"),
		"第一次回提示页，带 letdown=1 再下一次；不往提示页提交表单")
	assert.Equal(t, itzmxCookie, is.cookie("/download.php"))

	bad := newITZMXServer(t, map[string]any{
		"/details.php":  itzmxDetailFixture,
		"/download.php": itzmxLoginFixture,
	})
	_, err = bad.site(t).Download(context.Background(), itzmxDetailID)
	require.Error(t, err)
	assert.ErrorIs(t, err, v2.ErrNotTorrentFile)
	assert.ErrorIs(t, err, v2.ErrSessionExpired)
}

// 签到：首页导航、用户栏、常见问题、规则页都没有签到入口，魔力值页「其他获取方式」里也没有签到。定义标为不支持；
// 站点实例也报不支持，签到不发请求（也不去试 attendance.php）
func TestITZMX_AttendanceUnsupported(t *testing.T) {
	def := getITZMXDef(t)
	ok, reason := v2.AttendanceSupport(def)
	assert.False(t, ok)
	assert.Contains(t, reason, "签到入口")
	assert.NotContains(t, itzmxIndexFixture, "签到")
	assert.NotContains(t, itzmxBonusFixture, "签到")

	is := newITZMXServer(t, map[string]any{"/attendance.php": "<html><body>签到成功</body></html>"})
	site := is.site(t)
	assert.False(t, site.SupportsAttendance())
	_, err := site.Attend(context.Background())
	require.Error(t, err)
	assert.ErrorIs(t, err, v2.ErrAttendanceUnsupported)
	assert.Empty(t, is.query("/attendance.php"), "不支持时不发签到请求")
}

// 没有 H&R：规则页与常见问题都没有 H&R 条款，列表与详情页也没有 H&R 标记（见上面的测试）。不开整站 H&R，定义算不出做种要求
func TestITZMX_NoHR(t *testing.T) {
	def := getITZMXDef(t)
	assert.False(t, def.HREnabled)
	assert.False(t, def.HasHRSeedTimeRule())
	assert.Zero(t, def.CalcHRSeedTimeH(50<<30))
}

// 等级：常见问题「提升和降级又是怎样被执行的呢？」写的升级条件是注册周数、下载量与分享率三项都要满足；
// 站内名字是「(士兵)User」「(排长)Power User」这样的写法
func TestITZMX_LevelRequirements(t *testing.T) {
	reqs := getITZMXDef(t).LevelRequirements
	require.NotEmpty(t, reqs)

	cases := map[string]int{
		"(俘虏)Peasant":        0,
		"(士兵)User":           1,
		"User":               1,
		"(排长)Power User":     2,
		"Power User":         2,
		"(连长)Elite User":     3,
		"(营长)Crazy User":     4,
		"(团长)Insane User":    5,
		"(旅长)Veteran User":   6,
		"(师长)Extreme User":   7,
		"(军长)Ultimate User":  8,
		"(司令)Nexus Master":   9,
		"贵宾(VIP)":            v2.MinVipLevelID,
		"养老族(Retiree)":       v2.MinManagerLevelID,
		"发布员(Uploader)":      v2.MinManagerLevelID + 1,
		"总版主(Moderator)":     v2.MinManagerLevelID + 2,
		"管理员(Administrator)": v2.MinManagerLevelID + 3,
		"维护开发员(Sysop)":       v2.MinManagerLevelID + 4,
		"主管(Staff Leader)":   v2.MinManagerLevelID + 5,
		"Administrator":      v2.MinManagerLevelID + 3,
		"Staff Leader":       v2.MinManagerLevelID + 5,
	}
	for name, want := range cases {
		assert.Equal(t, want, v2.GuessUserLevelID(&v2.UserInfo{LevelName: name}, reqs), name)
	}

	// 注册 6 周、下载 250 GB、分享率 2.45：注册周数与下载量够 Elite User，分享率还差（要 2.5）
	gib := int64(1 << 30)
	info := &v2.UserInfo{
		LevelName: "(排长)Power User", JoinDate: time.Now().Add(-6 * 7 * 24 * time.Hour).Unix(),
		Downloaded: 250 * gib, Uploaded: 612 * gib, Ratio: 2.45,
	}
	progress := v2.CalculateSiteLevelProgress(info, reqs)
	require.NotNil(t, progress)
	require.NotNil(t, progress.NextLevel)
	assert.Equal(t, "(连长)Elite User", progress.NextLevel.Name)
	assert.Equal(t, "P5W", progress.NextLevel.Interval)
	assert.Equal(t, "200GB", progress.NextLevel.Downloaded)
	assert.InDelta(t, 2.5, progress.NextLevel.Ratio, 1e-9)
	assert.Contains(t, progress.UnmetRequirements, "ratio")
	assert.NotContains(t, progress.UnmetRequirements, "downloaded")
	assert.NotContains(t, progress.UnmetRequirements, "interval")
}

// itzmxUserIDPattern 找页面里带用户编号的地方：个人页、邀请、清除冗余种子链接与做种列表脚本的参数
var itzmxUserIDPattern = regexp.MustCompile(`(?:userdetails|invite|takeflush)\.php\?id=(\d+)|getusertorrentlistajax\('(\d+)'`)

func TestITZMX_Fixtures_NoSecrets(t *testing.T) {
	fixtures := map[string]string{
		"search":      itzmxSearchFixture,
		"detail":      itzmxDetailFixture,
		"index":       itzmxIndexFixture,
		"userdetails": itzmxUserdetailsFixture,
		"bonus":       itzmxBonusFixture,
		"login":       itzmxLoginFixture,
		"notice":      itzmxDownloadNoticeFixture,
		"torrent":     itzmxTorrentFile,
	}
	for name, data := range fixtures {
		t.Run(name, func(t *testing.T) {
			RequireNoSecrets(t, name, data)
			assert.NotRegexp(t, `passkey=[0-9a-fA-F]{8,}`, data, "%s: passkey 只能是占位符", name)
			// 样本的邀请、清除冗余种子链接里留着报告人的站内编号（扩展只换了个人页链接里的）：夹具里的用户编号只能是示例值
			for _, m := range itzmxUserIDPattern.FindAllStringSubmatch(data, -1) {
				id := m[1] + m[2]
				assert.Contains(t, []string{"90001", "90002"}, id, "%s: %s", name, m[0])
			}
			assert.NotContains(t, data, "当前IP", "%s: IP 与归属地不带上", name)
		})
	}
}
