package definitions

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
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
		SiteID:   "hdupt",
		Search:   testHDUPTSearch,
		Detail:   testHDUPTDetail,
		UserInfo: testHDUPTUserInfo,
	})
}

// 下面的页面按 issue #1028 报告人 2026-12-14 用扩展采集的 HDU 页面（简体界面）手写：结构照搬，用户名、用户 ID（含邀请、
// 清除冗余种子、送魔力表单里的那几处）、统计数、种子标题、副标题、编号与海报地址都换成了示例值，IP、客户端、
// 在线用户名单、群聊链接、广告与统计脚本没有带上。

// hduptInfoBlock 是每一页顶部的 table#info_block：用户链接是相对地址，类名随等级变（PowerUser_Name……）；
// 「[签到]」是当天还没签到时的入口（点了以后页面脚本向 added.php 提交，换成「[已签到]」）；页头没有 H&R 计数。
const hduptInfoBlock = `<table id="info_block" cellpadding="4" cellspacing="0" border="0" width="100%"><tr>
	<td><table width="100%" cellspacing="0" cellpadding="0" border="0"><tr>
		<td class="bottom" align="left"><span class="medium">欢迎回来, <span class="nowrap"><a  href="userdetails.php?id=90001" class='PowerUser_Name'><b>fixture_user</b></a></span>  [<a href="logout.php">退出</a>]  [<a href="torrents.php?inclbookmarked=1&amp;allsec=1&amp;incldead=0">收藏</a>]  [<a href="torrents.php?inclrssmarked=1&amp;allsec=1&amp;incldead=0"><b style="color:#ea68a2;">老汉的车</b></a>]&nbsp<font class = 'color_bonus'>魔力值 </font>[<a href="mybonus.php">使用</a>]: 12,345.6 <font class = 'color_invite'>邀请 </font>[<a href="invite.php?id=90001">发送</a>]: 0

		<br>

	<font class="color_ratio">分享率：</font> 2.500  <font class='color_uploaded'>上传量：</font> 250.00 GB<font class='color_downloaded'> 下载量：</font> 100.00 GB  <font class='color_active'>当前活动：</font> <img class="arrowup" alt="Torrents seeding" title="当前做种" src="pic/trans.gif" />3  <img class="arrowdown" alt="Torrents leeching" title="当前下载" src="pic/trans.gif" />1&nbsp;&nbsp;<font class='color_connectable'></font> </span>

		<font style=" font-weight: bold; color:red">  &nbsp&nbsp&nbsp<span id="qiandao"><a href="#" onclick="javascript:qiandao('qiandao')">[签到]</a></span><span id="yiqiandao" style="display: none;">[已签到]</span></font> 签到次数：12
         <br>
		 <hr>
	</td>
	<td>

	</td>

	<td class="bottom" align="right"><span class="medium">当前时间：11:12<br />
<br><a href="messages.php"><img class="inbox" src="pic/trans.gif" alt="inbox" title="收件箱&nbsp;(无新短讯)" /></a> 0  <a href="messages.php?action=viewmailbox&amp;box=-1"><img class="sentbox" alt="sentbox" title="发件箱" src="pic/trans.gif" /></a> 0 <a href="friends.php"><img class="buddylist" alt="Buddylist" title="社交名单" src="pic/trans.gif" /></a> <a href="getrss.php"><img class="rss" alt="RSS" title="获取RSS" src="pic/trans.gif" /></a>
	</span></td>
	</tr></table></td>
</tr></table>`

// hduptPage 是登录以后的一页：页头、导航、用户栏、每一页都有的 H&R 规则提示，正文 body，页脚
func hduptPage(title, body string) string {
	return `<!DOCTYPE html PUBLIC "-//W3C//DTD XHTML 1.0 Transitional//EN" "http://www.w3.org/TR/xhtml1/DTD/xhtml1-transitional.dtd">
<html xmlns="http://www.w3.org/1999/xhtml">
<head>
<meta http-equiv="Content-Type" content="text/html; charset=utf-8" />
<meta name="generator" content="UpxinPT 2.0.0" />
<title>HDU :: ` + title + `(Z For A)-High Definition In Upxin|Privte Torrents </title>
<link rel="shortcut icon" href="favicon.ico" type="image/x-icon" />
<link rel="alternate" type="application/rss+xml" title="Latest Torrents" href="torrentrss.php" />
<script type="text/javascript" async src="common.js"></script>
</head>
<body class="hdu-member" data-page="index.php">

<table class="head" cellspacing="0" cellpadding="0" align="center">
	<tr>
		<td class="clear">
			<div class="logo_img">	<a href="http://www.upxin.net"><img src="/logo.png" alt="HDU" title="HDU - 高清有你，你有UPXIN" /></a></div>
		</td>
	</tr>
</table>

<table class="mainouter" width=980 cellspacing="0" cellpadding="5" align="center">
	<tr><td id="nav_block" class="text" align="center">
<div id="nav"><ul id="mainmenu" class="menu"><li><a href="index.php">首页</a></li><li><a href="torrents.php">种子</a></li><li><a href="rules.php">&nbsp&nbsp;规&nbsp;&nbsp;则&nbsp;&nbsp</a></li><li><a href="faq.php">&nbsp&nbsp;常见问题&nbsp;&nbsp</a></li></ul></div>

` + hduptInfoBlock + `

</td></tr>
<tr><td id="outer" align="center" class="outer" style="padding-top: 20px; padding-bottom: 20px">
<hr>
<p><font color="red"><b>新用户三天内没有产生流量，你的账户会自动删除！！！</b></font></p>
<p><font color="red"><b>HR规则: 单种分享率达到1:1或者在两周内做种三天(以个人页面中完成种子为准)严重违规者将被警告或封禁.<br><font style=" font-family:'Times New Roman'">All torrents must be seeded for a minimum of 72 hours or 1.0 ratio per torrent(seeding time bases on completed torrents of your personal page). <br>Not following this rule will result in a warning or worse.</b></font><hr></font></p>
` + body + `
</td></tr></table><div id="footer"><div style="margin-top: 10px; margin-bottom: 30px;" align="center"><a href='#top'>返回顶部</br></br> (c)  <a href="http://pt.hdupt.com" target="_self">HDU</a> 2014-2026 Powered by <a href="aboutnexus.php">UpxinPT 2.0.0</a> &middot; 基于 NexusPHP v1.5 beta 5 (GPL v2)<br /><br /></div>
</div></body></html>`
}

// hduptTorrentsHeader 是种子列表的表头：类型 | 标题 | 评论数 | 存活时间 | 大小 | 种子数 | 下载数 | 完成数 | 发布者
const hduptTorrentsHeader = `<table class="torrents" cellspacing="0" cellpadding="5" width="100%">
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

// hduptSearchBox 是列表上面的图例与「优惠」下拉框（spstate：免费是 2，永久免费是 8）
const hduptSearchBox = `<form method="get" name="searchbox" action="?">
	<label>优惠 <select name="spstate"><option value="0">全部</option><option value="1">普通</option><option value="2">免费</option><option value="3">2X</option><option value="4">2X免费</option><option value="5">50%</option><option value="6">2X 50%</option><option value="7">30%</option><option value="8">永久免费</option></select></label>
	<input id="searchinput" name="search" type="text" value="" autocomplete="off" style="width: 200px" />
</form>
<p align="center"> <b>高亮的种子是：&nbsp;&nbsp;</b> <a href="?spstate=2" target="_self" title="查看免费种子"><font class='free'><b>免费</b></font></a> | <a href="?spstate=3" target="_self" title="查看两倍上传量种子"><font class='twoup'><b>2x上传</b></font></a> | <a href="?spstate=4" target="_self" title="查看免费且两倍上传种子"><font class='twoupfree'><b>免费&amp;2x上传</b></font></a></p>
`

// hduptRowSpec 是列表里的一行。title 是标题链接的 title（完整标题），shown 是链接里看得见的字（长标题截成「..」），
// promo 是标题后面的促销图标与「(剩余时间：…)」，subtitle 是 <br /> 之后的裸文字。
type hduptRowSpec struct {
	cat, catClass, catName, extraAlt  string
	id, title, shown, promo, subtitle string
	added, age, size                  string
	seeders, seedersAlign, leechers   string
	snatched                          string
}

func hduptRow(r hduptRowSpec) string {
	shown := r.shown
	if shown == "" {
		shown = r.title
	}
	return `<tr>
<td class="rowfollow nowrap" valign="middle" style='padding: 0px'><a href="?cat=` + r.cat + `"><img class="` + r.catClass + `" src="pic/cattrans.gif" alt="` + r.catName + `" title="` + r.catName + `" style="background-image: url(pic/category/chd/scenetorrents/chs/catsprites.png);" /></a><a href="torrents.php?cat` + r.cat + `=1&codec0=1&medium13=1&standard5=1"><img src="pic/cattrans.gif" style="background-image: url(pic/category/chd/scenetorrents/chs/additional/4kno.png);" alt="` + r.extraAlt + `" title="` + r.extraAlt + `" /></a></td>
<td class="rowfollow" width="100%" align="left"><table class="torrentname" width="100%"><tr><td class="embedded hdu-cover"><a href="details.php?id=` + r.id + `&amp;hit=1"><img src="https://img.example.com/poster/` + r.id + `.jpg" alt="" loading="lazy" decoding="async" referrerpolicy="no-referrer" onerror="this.parentNode.parentNode.className+=' hdu-nocover';this.parentNode.removeChild(this)" /></a></td><td class="embedded"><a class="hdu-catchip" href="?cat=` + r.cat + `">` + r.catName + `</a><a title="` + r.title + `"  href="details.php?id=` + r.id + `&amp;hit=1"><b>` + shown + `</b></a><b> (<font class='new'>新</font>)</b> ` + r.promo + `<br />` + r.subtitle + `</td><td width="20" class="embedded" style="text-align: right; " valign="middle"><a href="download.php?id=` + r.id + `"><img class="download" src="pic/trans.gif" style='padding-bottom: 2px;' alt="download" title="下载本种" /></a><br /><a id="bookmark0"  href="javascript: bookmark(` + r.id + `,0);" ><img class="delbookmark" src="pic/trans.gif" alt="Unbookmarked" title="收藏" /></a><br /><a id="rssmark0"  href="javascript: rssmark(` + r.id + `,0);" ><img class="delrssmark" src="pic/off.png" alt="Unrssmarked" title="马上上车" /></a></td>
</tr></table></td><td class="rowfollow"><a href="comment.php?action=add&amp;pid=` + r.id + `&amp;type=torrent" title="添加评论">0</a></td><td class="rowfollow nowrap"><span title="` + r.added + `">` + r.age + `</span></td><td class="rowfollow">` + r.size + `</td><td class="rowfollow"` + r.seedersAlign + `>` + r.seeders + `</td>
<td class="rowfollow">` + r.leechers + `</td>
<td class="rowfollow">` + r.snatched + `</td>
<td class="rowfollow"><i>匿名</i></td>
</tr>
`
}

// hduptPromo 是促销图标：限时的带 onmouseover 提示（结束时间在提示里的 span title），后面跟「(剩余时间：…)」；
// 50% 是永久的，只有图标。wrap 是「剩余时间」外面那层 <font color>（免费是 #0000FF，2X 免费是 #00CC66，其余没有）。
func hduptPromo(class, alt, fontClass, word, end, left, wrap string) string {
	if end == "" {
		return `<img class="` + class + `" src="pic/trans.gif" alt="` + alt + `" title="` + alt + `" />`
	}
	tip := `&lt;b&gt;&lt;font class=&quot;` + fontClass + `&quot;&gt;` + word + `&lt;/font&gt;&lt;/b&gt;剩余时间：&lt;b&gt;&lt;span title=&quot;` + end + `&quot;&gt;` + left + `&lt;/span&gt;&lt;/b&gt;`
	remain := `剩余时间：<span title="` + end + `">` + left + `</span>`
	if wrap != "" {
		remain = `<font color='` + wrap + `'>` + remain + `</font>`
	}
	return `<img class="` + class + `" src="pic/trans.gif" alt="` + alt + `"  onmouseover="domTT_activate(this, event, 'content', '` + tip + `', 'trail', false, 'delay',500,'lifetime',3000,'fade','both','styleClass','niceTitle', 'fadeMax',87, 'maxWidth', 300);" /> (` + remain + `)`
}

func hduptLeechLink(id, n string) string {
	return `<b><a href="details.php?id=` + id + `&amp;hit=1&amp;dllist=1#leechers">` + n + `</a></b>`
}

const (
	hduptTitle1 = "Demo Gilded Story 2026 S04E07 2160p HMAX WEB-DL H265 10bit DDP5.1 Atmos-DEMO"
	hduptTitle2 = "Demo Empress 2007 S01 Complete 2160p WEB-DL H265 AAC-DEMO"
	hduptTitle3 = "Demo Gilded Story 2026 S04E07 2160p HMAX WEB-DL DoVi HDR10 H265 10bit DDP5.1 Atmos-DEMO"
	hduptTitle4 = "Demo Riddle 2026 S01 Complete 1080p WEB-DL H264 AAC-DEMO"
	hduptTitle5 = "Demo Life Now 2026 S01E14-E23 2160p WEB-DL H265 HDR DDP5.1-DEMO"
	hduptTitle6 = "Demo Town Detective 2026 S01 2160p WEB-DL H265 AAC-DEMO"
	hduptTitle7 = "Demo Concert 2019 1080p WEB-DL AAC-DEMO"

	// 样本里免费种子的结束时间，测试取详情、补结束时间时换成以后的时间
	hduptFreeEnd = "2026-12-17 11:07:25"
)

var hduptSearchRows = []hduptRowSpec{
	{
		// 30% 限时；标题截成「..」，完整的在链接的 title 里；副标题也截短了
		cat: "402", catClass: "c_tvseries", catName: "TV Series/电视剧", extraAlt: "4k web TV",
		id: "300101", title: hduptTitle1, shown: "Demo Gilded Story 2026 S04E07 2160p HMAX WEB-DL H265 10bit DDP5.1 Atmos..",
		promo:    hduptPromo("pro_30pctdown", "30%", "thirtypercent", "30%", "2026-12-19 11:11:50", "4天23时", ""),
		subtitle: "示例时代 第四季/示例年代 | 第07集 | 导演: 示例 | 主演: 示例甲 示例乙 示..",
		added:    "2026-12-14 11:11:50", age: "&lt; 1分", size: "3.68<br />GB",
		seeders: `<span class="red">0</span>`, leechers: hduptLeechLink("300101", "2"), snatched: "0",
	},
	{
		// 免费限时：剩余时间外面套着 <font color='#0000FF'>
		cat: "402", catClass: "c_tvseries", catName: "TV Series/电视剧", extraAlt: "4k web TV",
		id: "300102", title: hduptTitle2,
		promo:    hduptPromo("pro_free", "Free", "free", "免费", hduptFreeEnd, "2天23时", "#0000FF"),
		subtitle: "示例凌空 | 全62集 | 导演: 示例 | 主演: 示例甲 示例乙 [国语/中字] [4K版]",
		added:    "2026-12-14 11:07:25", age: "5分", size: "178.73<br />GB",
		seeders: `<span class="red">0</span>`, leechers: hduptLeechLink("300102", "1"), snatched: "0",
	},
	{
		// 50% 是永久的：只有图标，没有结束时间。做种数是链到详情页的 <b><a>（不能被当成标题链接）
		cat: "402", catClass: "c_tvseries", catName: "TV Series/电视剧", extraAlt: "4k web TV",
		id: "300103", title: hduptTitle3, shown: "Demo Gilded Story 2026 S04E07 2160p HMAX WEB-DL DoVi HDR10 H265 10bit D..",
		promo:    hduptPromo("pro_50pctdown", "50%", "", "", "", "", ""),
		subtitle: "示例时代 第四季/示例年代 | 第07集 | 导演: 示例 | 主演: 示例甲 示例乙 示..",
		added:    "2026-12-14 10:47:09", age: "25分", size: "6.46<br />GB",
		seeders: `<b><a href="details.php?id=300103&amp;hit=1&amp;dllist=1#seeders">6</a></b>`, seedersAlign: ` align="center"`,
		leechers: hduptLeechLink("300103", "1"), snatched: "0",
	},
	{
		// 2X 免费限时：剩余时间外面套着 <font color='#00CC66'>；大小写成 TB（样本里没有，按同一写法换了单位）
		cat: "401", catClass: "c_movies", catName: "Movies/电影", extraAlt: "4k web",
		id: "300104", title: hduptTitle4,
		promo:    hduptPromo("pro_free2up", "2X Free", "twoupfree", "2X免费", "2026-12-15 08:25:59", "21时13分", "#00CC66"),
		subtitle: "示例之谜 | 全6集 | 导演: 示例 | 主演: 示例甲 示例乙 [日语/简繁中字]",
		added:    "2026-12-14 08:25:59", age: "2时 46分", size: "1.20<br />TB",
		seeders: `<b><a href="details.php?id=300104&amp;hit=1&amp;dllist=1#seeders">6</a></b>`, seedersAlign: ` align="center"`,
		leechers: hduptLeechLink("300104", "1"), snatched: "0",
	},
	{
		// 2X 50% 限时；副标题里有 & 这类要还原的实体
		cat: "402", catClass: "c_tvseries", catName: "TV Series/电视剧", extraAlt: "4k web TV",
		id: "300105", title: hduptTitle5,
		promo:    hduptPromo("pro_50pctdown2up", "2X 50%", "twouphalfdown", "2X 50%", "2026-12-17 08:43:29", "2天21时", ""),
		subtitle: "示例生活 第14-23集【杜比环绕音 &amp; 简繁中文字幕】【导演：示例 | 主演：示例甲】",
		added:    "2026-12-14 08:43:29", age: "2时 29分", size: "15.25<br />GB",
		seeders: `<b><a href="details.php?id=300105&amp;hit=1&amp;dllist=1#seeders">5</a></b>`, seedersAlign: ` align="center"`,
		leechers: "0", snatched: "0",
	},
	{
		// 2X 限时 60 天
		cat: "402", catClass: "c_tvseries", catName: "TV Series/电视剧", extraAlt: "4k web TV",
		id: "300106", title: hduptTitle6,
		promo:    hduptPromo("pro_2up", "2X", "twoup", "2X", "2027-02-11 21:09:24", "1月29天", ""),
		subtitle: "示例太平镇",
		added:    "2026-12-13 21:09:24", age: "14时<br />3分", size: "6.33<br />GB",
		seeders: `<b><a href="details.php?id=300106&amp;hit=1&amp;dllist=1#seeders">8</a></b>`, seedersAlign: ` align="center"`,
		leechers: "0", snatched: "0",
	},
	{
		// 没有优惠：规则里有「普通」（40 天后变成 2X），样本第一页没有这样的种子，按同一写法去掉了促销图标；
		// 大小写成 MB、完成数带千分位
		cat: "406", catClass: "c_mv", catName: "Music Videos/音乐 MV", extraAlt: "web",
		id: "300107", title: hduptTitle7,
		subtitle: "示例演唱会",
		added:    "2019-05-01 20:00:00", age: "7年<br />7月", size: "512.00<br />MB",
		seeders: "108", leechers: "0", snatched: "1,026",
	},
}

func hduptSearchPage(rows []hduptRowSpec) string {
	var b strings.Builder
	b.WriteString(hduptSearchBox)
	b.WriteString(hduptTorrentsHeader)
	for _, r := range rows {
		b.WriteString(hduptRow(r))
	}
	b.WriteString(`</table><p align="center"><font class="gray"><b>1&nbsp;-&nbsp;50</b></font> | <a href="?inclbookmarked=0&amp;incldead=0&amp;spstate=0&amp;page=1"><b>51&nbsp;-&nbsp;100</b></a><br /><font class="gray"><b title="Alt+Pageup">&lt;&lt;&nbsp;上一页</b></font>&nbsp;&nbsp;&nbsp;&nbsp;&nbsp;&nbsp;<a href="?inclbookmarked=0&amp;incldead=0&amp;spstate=0&amp;page=1"><b title="Alt+Pagedown">下一页&nbsp;&gt;&gt;</b></a></p>`)
	return hduptPage("种子", b.String())
}

var hduptSearchFixture = hduptSearchPage(hduptSearchRows)

// hduptFreeListPage 是只看免费（spstate=2）的第一页：和样本 search-free 一样只有 pro_free 的行，2X 免费不在这一页上。
// end 是免费种子 300102 的结束时间（北京时间写法）
func hduptFreeListPage(end string) string {
	free := hduptSearchRows[1]
	free.promo = hduptPromo("pro_free", "Free", "free", "免费", end, "2天23时", "#0000FF")
	return hduptSearchPage([]hduptRowSpec{free})
}

const hduptDetailTitle = hduptTitle2

// hduptDetailPage 是种子 300102 的详情页。promo 是 h1 标题后面的促销（样本是 <b>[<font class='free' >免费</font>]</b>，
// 详情页不写剩余时间）。「下载」一行是 download.php?id=，「Direct DL URL」一行是带 passkey 的两个地址（采集时已换成 REMOVED）
func hduptDetailPage(promo string) string {
	return hduptPage("种子详情 \""+hduptDetailTitle+"\"", `<h1 align="center" id="top">`+hduptDetailTitle+`&nbsp;&nbsp;&nbsp; `+promo+`</h1>
<table width="940" cellspacing="0" cellpadding="5">
<tr><td class="rowhead" width="13%">下载</td><td class="rowfollow" width="87%" align="left"><a class="index" href="download.php?id=300102">[UPXin].[示例凌空].Demo.Empress.2007.S01.2160p.WEB-DL.H265.AAC-DEMO.torrent</a>&nbsp;&nbsp;<a id="bookmark0" href="javascript: bookmark(300102,0);"><img class="delbookmark" src="pic/trans.gif" alt="Unbookmarked" title="收藏" /></a>&nbsp;&nbsp;&nbsp;由&nbsp;<i>匿名</i>发布于<span title="2026-12-14 11:07:25">5分前</span></td></tr><tr><td class="rowhead nowrap" valign="top" align="right">副标题</td><td class="rowfollow" valign="top" align="left">示例凌空 | 全62集 | 导演: 示例 | 主演: 示例甲 示例乙 [国语/中字] [4K版]</td></tr>
<tr><td class="rowhead nowrap" valign="top" align="right">基本信息</td><td class="rowfollow" valign="top" align="left"><b><b>大小：</b></b>178.73 GB&nbsp;&nbsp;&nbsp;<b>类型:</b>&nbsp;TV Series/电视剧&nbsp;&nbsp;&nbsp;<b>媒介:&nbsp;</b>WEB-DL/WEBRip TV&nbsp;&nbsp;&nbsp;<b>编码:&nbsp;</b>H.265/HEVC&nbsp;&nbsp;&nbsp;<b>音频编码:&nbsp;</b>AAC&nbsp;&nbsp;&nbsp;<b>分辨率:&nbsp;</b>4K/2160p&nbsp;&nbsp;&nbsp;<b>处理:&nbsp;</b>CN/中国内地&nbsp;&nbsp;&nbsp;<b>制作组:&nbsp;</b>Other</td></tr>
<tr><td class="rowhead nowrap" valign="top" align="right">行为</td><td class="rowfollow" valign="top" align="left"><a title="下载种子" href="download.php?id=300102"><img class="dt_download" src="pic/trans.gif" alt="download" />&nbsp;<b><font class="small">下载种子</font></b></a>&nbsp;|&nbsp;<a title="当没有种子时请求完成者续种" href="takereseed.php?reseedid=300102"><img class="dt_reseed" src="pic/trans.gif" alt="reseed">&nbsp;<b><font class="small">请求续种</font></b></a></td></tr>
<tr><td class="rowhead" valign="top">字幕</td><td class="rowfollow" align="left" valign="top"><table border="0" cellspacing="0"><tr><td class="embedded">该种子暂无字幕</td></tr></table><table border="0" cellspacing="0"><tr><td class="embedded"><form method="post" action="subtitles.php"><input type="hidden" name="torrent_name" value="`+hduptDetailTitle+`" /><input type="hidden" name="detail_torrent_id" value="300102" /><input type="hidden" name="in_detail" value="in_detail" /><input type="submit" value="上传字幕" /></form></td></tr></table></td></tr>
<tr><td class="rowhead" valign="top">Direct DL URL</td><td class="embedde d"><a href='https://pt.upxin.net/download.php?id=300102&passkey=REMOVED'>[IPV4](仅支持IPV4网络） <a href='https://pt.hdupt.com/download.php?id=300102&passkey=REMOVED'>[IPV4&IPV6]（支持V4/V6及双栅）<br>(此为你的直接下载链接，方便远程任务使用，切勿告诉他人)</a></td></tr>
<tr><td class="rowhead nowrap" valign="top" align="right"><a href="javascript: klappe_news('descr')"><span class="nowrap"><img class="minus" src="pic/trans.gif" alt="Show/Hide" id="picdescr" title="" /> 简介</span></a></td><td class="rowfollow" valign="top" align="left"><div id='kdescr'><fieldset><legend> 引用 </legend><br />转载声明：本资源转载自示例站，感谢原发布者分享。</fieldset><br /><br />
◎片名 示例凌空<br />
◎年代 2007<br />
◎IMDb链接 <a class="faqlink" href="https://www.imdb.com/title/tt7654321/">https://www.imdb.com/title/tt7654321/</a><br />
◎豆瓣链接 <a class="faqlink" href="https://movie.douban.com/subject/7654321/">https://movie.douban.com/subject/7654321/</a><br />
</div></td></tr>
<tr><td class="rowhead nowrap" valign="top" align="right">种子文件</td><td class="rowfollow" valign="top" align="left"><table><tr><td class="no_border_wide"><b>文件数：</b>62个文件<br /></td><td class="no_border_wide"><b>Hash码:暂不提供</td></tr></table><span id='filelist'></span></td></tr>
<tr><td class="rowhead nowrap" valign="top" align="right">热度表</td><td class="rowfollow" valign="top" align="left"><table><tr><td class="no_border_wide"><b>查看: </b>0</td><td class="no_border_wide"><b>点击: </b>2</td><td class="no_border_wide"><b><b>完成:</b> </b><a href="viewsnatches.php?id=300102"><b>0</b>次</a> &lt;--- 点击查看完成详情</td><td class="no_border_wide"><b>最近活动：</b><span title="2026-12-14 11:10:10">2分前</span></td></tr></table></td></tr>
<tr><td class="rowhead nowrap" valign="top" align="right"><span id="seeders"></span><span id="leechers"></span>同伴<br /></td><td class="rowfollow" valign="top" align="left"><div id="peercount"><b>0个做种者</b> | <b>1个下载者</b></div><div id="peerlist"></div></td></tr>
</table>`)
}

const hduptDetailPromo = `<b>[<font class='free' >免费</font>]</b>`

var hduptDetailFixture = hduptDetailPage(hduptDetailPromo)

// 首页：用户栏之外只留一段公告（样本下方「ONLINE HDUer」的在线用户名单、趣味盒、群聊链接没有带上）
var hduptIndexFixture = hduptPage("首页", `<h2>最近消息</h2><table width="100%"><tr><td class="text">示例公告</td></tr></table>`)

// 个人页：「传输」一格是分享率与上传、下载量（旧版 NexusPHP，没有实际上传下载），「做种 体积 Seeding Size」是做种体积，
// 等级图标的 title 是「初窥门径power」，没有做种积分
var hduptUserdetailsFixture = hduptPage("用户详情 - fixture_user", `<h1 style='margin:0px'><span class="nowrap"><b>fixture_user</b></span><img src="pic/flag/china.gif" alt="中国" style='margin-left: 8pt' /></h1><table class="main" width="940" border="0" cellspacing="0" cellpadding="0"><tr><td class="embedded" ><h2>清除冗余种子，点击<a class="altlink" href="takeflush.php?id=90001">这里</a></h2>


<table width="100%" border="1" cellspacing="0" cellpadding="5">
<tr><td width="1%" class="rowhead nowrap" valign="top" align="right">邀请</td><td width="99%" class="rowfollow" valign="top" align="left">没有邀请资格</td></tr>
<tr><td width="1%" class="rowhead nowrap" valign="top" align="right">加入日期</td><td width="99%" class="rowfollow" valign="top" align="left">2024-03-02 10:20:30 (<span title="2024-03-02 10:20:30">2年9月前</span>)</td></tr>
<tr><td width="1%" class="rowhead nowrap" valign="top" align="right">最近动向</td><td width="99%" class="rowfollow" valign="top" align="left">2026-12-14 11:12:54 (<span title="2026-12-14 11:12:54">&lt; 1分前</span>)</td></tr>
<tr><td width="1%" class="rowhead nowrap" valign="top" align="right">传输</td><td width="99%" class="rowfollow" valign="top" align="left"><table border="0" cellspacing="0" cellpadding="0"><tr><td class="embedded"><strong>分享率</strong>:  <font color="">2.500</font></td><td class="embedded">&nbsp;&nbsp;<img src="pic/smilies/3.gif" alt="" /></td></tr><tr><td class="embedded"><strong>上传量</strong>:  250.00 GB</td><td class="embedded">&nbsp;&nbsp;<strong>下载量</strong>:  100.00 GB</td></tr></table></td></tr>
<tr><td width="1%" class="rowhead nowrap" valign="top" align="right">BT时间</td><td width="99%" class="rowfollow" valign="top" align="left"><table border="0" cellspacing="0" cellpadding="0"><tr><td class="embedded"><strong>做种/下载时间比率</strong>:  <font color="">12.000</font></td><td class="embedded">&nbsp;&nbsp;<img src="pic/smilies/117.gif" alt="" /></td></tr><tr><td class="embedded"><strong>做种时间</strong>:  300天08:00:00</td><td class="embedded">&nbsp;&nbsp;<strong>下载时间</strong>:  25天00:40:00</td></tr></table></td></tr>
<tr><td width="1%" class="rowhead nowrap" valign="top" align="right">做种   体积<br>Seeding Size</td><td width="99%" class="rowfollow" valign="top" align="left">64.50 GB</td></tr>
<tr><td width="1%" class="rowhead nowrap" valign="top" align="right">捐赠魔力</td><td width="99%" class="rowfollow" valign="top" align="left">0</td></tr>
<tr><td width="1%" class="rowhead nowrap" valign="top" align="right">性别</td><td width="99%" class="rowfollow" valign="top" align="left"><img class='male' src='pic/trans.gif' alt='Male' title='男生' style='margin-left: 4pt' /></td></tr>
<tr><td width="1%" class="rowhead nowrap" valign="top" align="right">等级</td><td width="99%" class="rowfollow" valign="top" align="left"><img alt="初窥门径power" title="初窥门径power" src="pic/power.gif" /> </td></tr>
<tr><td width="1%" class="rowhead nowrap" valign="top" align="right">种子评论</td><td width="99%" class="rowfollow" valign="top" align="left">0</td></tr>
<tr><td width="1%" class="rowhead nowrap" valign="top" align="right">魔力值</td><td width="99%" class="rowfollow" valign="top" align="left">12345.6</td></tr>
<tr><td width="1%" class="rowhead nowrap" valign="top" align="right">当前做种</td><td width="99%" class="rowfollow" valign="top" align="left"><a href="javascript: getusertorrentlistajax('90001', 'seeding', 'ka1'); klappe_news('a1')"><img class="plus" src="pic/trans.gif" id="pica1" alt="Show/Hide" title="显示/隐藏" />   <u>[显示/隐藏]</u></a><div id="ka1" style="display: none;"></div></td></tr>
<tr><td width="1%" class="rowhead nowrap" valign="top" align="right">完成种子</td><td width="99%" class="rowfollow" valign="top" align="left"><a href="javascript: getusertorrentlistajax('90001', 'completed', 'ka3'); klappe_news('a3')"><img class="plus" src="pic/trans.gif" id="pica3" alt="Show/Hide" title="显示/隐藏" />   <u>[显示/隐藏]</u></a><div id="ka3" style="display: none;"></div></td></tr>
<tr><td align="left" colspan="2" class="text"></td></tr>
</table>
</td></tr></table>`)

// 魔力值页：公式说明后面只有一句「你当前每小时能获取…个魔力值 (A = …)」，没有「合计」表格
var hduptBonusFixture = hduptPage("fixture_user的魔力值", `<table width="940" cellspacing="0" cellpadding="5">
<tr><td class="colhead" colspan="4" align="center"><font class="big">HDU魔力值系统</font></td></tr>
<tr><td class="text" align="center" colspan="4">用你的魔力值（当前12,345.6）换东东！<br /><b>如果按钮不可点，则你的魔力值不足以交换该项。</b></td></tr>
<tr><td class="colhead" align="center">项目</td><td class="colhead" align="left">简介</td><td class="colhead" align="center">价格</td><td class="colhead" align="center">交换</td></tr><tr><form action="?action=exchange" method="post"><td class="rowhead_center"><input type="hidden" name="option" value="1" /><b>1</b></td><td class="rowfollow" align='left'><h1>1.0 GB上传量</h1>如果有足够的魔力值，你可以用它来换取上传量。</td><td class="rowfollow" align='center'>500</td><td class="rowfollow" align="center"><input type="submit" name="submit" value="交换" /></td></form></tr>
</table>
<table width="940" cellspacing="0" cellpadding="5">
<tr><td class="colhead" align="center"><font class="big">魔力值到底是什么玩意儿，我怎样才能得到它？</font></td></tr>
<tr><td class="text" align="left">
<h1>做种每小时将得到如下的魔力值</h1><ul><li>1个魔力值 * <i>你的做种数</i> (做种数最多计20个)</li><li>每小时获得的魔力值点数由下面的公式给出<br />
式中<ul><li><b>T0</b>为参数。<b>T0</b> = 4</li><li><b>N0</b>为参数。<b>N0</b> = 4</li><li><b>B0</b>为参数，代表用户1小时获得魔力值的上限。<b>B0</b> = 95</li><li><b>L</b>为参数。<b>L</b> = 1200</li></ul>简言之，为做种人数少、文件体积大的种子做种能获得更多魔力值。</li><li>捐赠者每次将得到2倍的魔力值</li></ul><div align="center">你当前每小时能获取6.512个魔力值 (A = 98.7)</div>
</td></tr></table>`)

// 登录页：Cookie 失效时 index.php 跳到 login.php。站点改过登录页的样子，表单仍提交到 takelogin.php，要填图片验证码
const hduptLoginFixture = `<!doctype html>
<html lang="zh-CN">
<head>
  <meta charset="utf-8">
  <meta name="viewport" content="width=device-width, initial-scale=1">
  <title>登录 HDU</title>
</head>
<body>
  <main class="login-shell">
        <form method="get" action="login.php" id="language-form">
          <select name="sitelanguage"><option value="25" selected>简体中文</option></select>
        </form>
            <form id="hdu-login" method="post" action="takelogin.php">
          <label for="username">用户名</label>
          <input class="input" id="username" name="username" type="text" autocapitalize="none" spellcheck="false" autocomplete="username" required>
          <label for="password">密码</label>
          <input class="input" id="password" name="password" type="password" autocomplete="current-password" required>
          <label for="captcha">验证码</label>
          <div class="captcha-row">
            <input class="input" id="captcha" name="imagestring" type="text" autocomplete="off" autocapitalize="characters" spellcheck="false" required>
            <div class="captcha-value"><img id="captcha-image" src="image.php?action=regimage&amp;imagehash=00000000000000000000000000000000" width="150" height="40" alt="验证码"></div>
            <button class="refresh" id="refresh" type="button" aria-controls="captcha-image" data-error="验证码未更新，请重试。">换一张</button>
            <input type="hidden" id="captcha-hash" name="imagehash" value="00000000000000000000000000000000">
          </div>
          <label><input type="checkbox" name="ssl" value="yes" checked><span>网站使用 HTTPS</span></label>
          <label><input type="checkbox" name="trackerssl" value="yes" checked><span>Tracker 使用 HTTPS</span></label>
          <button type="submit">登录</button>
            </form>
          <form class="invite-form" method="get" action="signup.php">
            <input type="hidden" name="type" value="invite">
            <input class="input" id="invite-code" name="invitenumber" type="text" autocomplete="off" required>
          </form>
        <a href="confirm_resend.php">重发验证邮件</a>
  </main>
</body>
</html>`

// 一个最小的种子文件（bencode 字典）；tracker 地址按采集信息里的 tracker 主机 pt.hdupt.com 写
const hduptTorrentFile = "d8:announce33:https://pt.hdupt.com/announce.php4:infod6:lengthi1e4:name4:demo12:piece lengthi16384e6:pieces20:aaaaaaaaaaaaaaaaaaaaee"

func getHDUPTDef(t *testing.T) *v2.SiteDefinition {
	t.Helper()
	def, ok := v2.GetDefinitionRegistry().Get("hdupt")
	require.True(t, ok, "hdupt definition not found")
	return def
}

// hduptServer 回固定的页面，记下每个地址收到的方法、查询串与 Cookie。
type hduptServer struct {
	*httptest.Server
	mu      sync.Mutex
	queries map[string][]string
	methods map[string][]string
	cookies map[string]string
}

func newHDUPTServer(t *testing.T, pages map[string]string) *hduptServer {
	t.Helper()
	hs := &hduptServer{queries: map[string][]string{}, methods: map[string][]string{}, cookies: map[string]string{}}
	mux := http.NewServeMux()
	for path, body := range pages {
		mux.HandleFunc(path, func(w http.ResponseWriter, r *http.Request) {
			hs.mu.Lock()
			hs.queries[r.URL.Path] = append(hs.queries[r.URL.Path], r.URL.RawQuery)
			hs.methods[r.URL.Path] = append(hs.methods[r.URL.Path], r.Method)
			hs.cookies[r.URL.Path] = r.Header.Get("Cookie")
			hs.mu.Unlock()
			if strings.HasPrefix(body, "d8:") {
				w.Header().Set("Content-Type", "application/x-bittorrent")
			} else {
				w.Header().Set("Content-Type", "text/html; charset=utf-8")
			}
			_, _ = w.Write([]byte(body))
		})
	}
	hs.Server = httptest.NewServer(mux)
	t.Cleanup(hs.Close)
	return hs
}

func (hs *hduptServer) query(path string) []string {
	hs.mu.Lock()
	defer hs.mu.Unlock()
	return append([]string(nil), hs.queries[path]...)
}

func (hs *hduptServer) method(path string) []string {
	hs.mu.Lock()
	defer hs.mu.Unlock()
	return append([]string(nil), hs.methods[path]...)
}

func (hs *hduptServer) cookie(path string) string {
	hs.mu.Lock()
	defer hs.mu.Unlock()
	return hs.cookies[path]
}

// hduptCookie 是采集到的登录 Cookie 名（值是示例）
const hduptCookie = "c_secure_uid=OTAwMDE%3D; c_secure_pass=demo; c_secure_tracker_ssl=bm9wZQ%3D%3D"

// site 是和生产上一样由 SiteFactory 建的站点实例（定义里的选择器并进默认值），只是地址换成测试服务器。
func (hs *hduptServer) site(t *testing.T) *v2.BaseSite[v2.NexusPHPRequest, v2.NexusPHPResponse] {
	t.Helper()
	opts, err := json.Marshal(map[string]string{"cookie": hduptCookie})
	require.NoError(t, err)
	site, err := v2.NewSiteFactory(nil).CreateSite(v2.SiteConfig{
		ID: "hdupt", BaseURL: hs.URL, Options: opts, RateLimit: 100, RateBurst: 10,
	})
	require.NoError(t, err)
	base, ok := site.(*v2.BaseSite[v2.NexusPHPRequest, v2.NexusPHPResponse])
	require.True(t, ok)
	return base
}

func (hs *hduptServer) driver(t *testing.T) *v2.NexusPHPDriver {
	t.Helper()
	d, ok := hs.site(t).GetDriver().(*v2.NexusPHPDriver)
	require.True(t, ok)
	return d
}

func testHDUPTSearch(t *testing.T) {
	hs := newHDUPTServer(t, map[string]string{"/torrents.php": hduptSearchFixture})

	items, err := hs.site(t).Search(context.Background(), v2.SearchQuery{Keyword: "Demo"})
	require.NoError(t, err)
	require.Len(t, items, len(hduptSearchRows), "表头不算种子")

	q, err := url.ParseQuery(hs.query("/torrents.php")[0])
	require.NoError(t, err)
	assert.Equal(t, "Demo", q.Get("search"))
	assert.Equal(t, hduptCookie, hs.cookie("/torrents.php"))

	gib, mib, tib := float64(1<<30), float64(1<<20), float64(1<<40)
	cst := v2.CSTLocation
	now := time.Date(2026, 12, 14, 3, 12, 51, 0, time.UTC) // 采集列表的时刻

	thirty := items[0]
	assert.Equal(t, "300101", thirty.ID, "编号取标题链接，不取封面那一格")
	assert.Equal(t, hduptTitle1, thirty.Title, "截短的标题按链接的 title 还原；分类小标签与「(新)」不拼进标题")
	assert.Equal(t, "示例时代 第四季/示例年代 | 第07集 | 导演: 示例 | 主演: 示例甲 示例乙 示..", thirty.Subtitle)
	assert.Equal(t, v2.DiscountPercent30, thirty.DiscountLevel)
	assert.True(t, thirty.DiscountEndTime.Equal(time.Date(2026, 12, 19, 11, 11, 50, 0, cst)), "结束时间取图标提示里的北京时间：%v", thirty.DiscountEndTime)
	assert.Equal(t, int64(3.68*gib), thirty.SizeBytes, "大小是「3.68<br />GB」")
	assert.Equal(t, 0, thirty.Seeders, "做种数是 <span class=\"red\">0</span>")
	assert.Equal(t, 2, thirty.Leechers, "下载数在 <b><a> 里")
	assert.Equal(t, 0, thirty.Snatched)
	assert.Equal(t, "TV Series/电视剧", thirty.Category, "第一个图标是分类，后面「4k web TV」那个不是")
	assert.Equal(t, time.Date(2026, 12, 14, 11, 11, 50, 0, cst).Unix(), thirty.UploadedAt, "发布时间取 span 的 title，按北京时间")
	assert.Equal(t, hs.URL+"/details.php?id=300101&hit=1", thirty.URL)
	assert.Equal(t, "/api/site/hdupt/torrent/300101/download", thirty.DownloadURL)

	free := items[1]
	assert.Equal(t, "300102", free.ID)
	assert.Equal(t, hduptTitle2, free.Title)
	assert.Equal(t, "示例凌空 | 全62集 | 导演: 示例 | 主演: 示例甲 示例乙 [国语/中字] [4K版]", free.Subtitle)
	assert.Equal(t, v2.DiscountFree, free.DiscountLevel)
	assert.True(t, free.DiscountEndTime.Equal(time.Date(2026, 12, 17, 11, 7, 25, 0, cst)), "%v", free.DiscountEndTime)
	assert.Equal(t, v2.FreeUntil, free.Promotion(now).Validity)
	assert.Equal(t, int64(178.73*gib), free.SizeBytes)
	assert.Equal(t, 1, free.Leechers)

	half := items[2]
	assert.Equal(t, "300103", half.ID, "做种数那一格也链到详情页，编号仍取标题链接")
	assert.Equal(t, hduptTitle3, half.Title)
	assert.Equal(t, v2.DiscountPercent50, half.DiscountLevel)
	assert.True(t, half.DiscountEndTime.IsZero(), "50% 是永久的，没有结束时间")
	assert.Empty(t, half.DiscountErr)
	assert.Equal(t, 6, half.Seeders, "做种数在 <b><a> 里")
	assert.Equal(t, int64(6.46*gib), half.SizeBytes)

	twoUpFree := items[3]
	assert.Equal(t, "300104", twoUpFree.ID)
	assert.Equal(t, v2.Discount2xFree, twoUpFree.DiscountLevel, "pro_free2up 是 2X 免费，不是免费")
	assert.True(t, twoUpFree.DiscountEndTime.Equal(time.Date(2026, 12, 15, 8, 25, 59, 0, cst)), "%v", twoUpFree.DiscountEndTime)
	assert.Equal(t, int64(1.20*tib), twoUpFree.SizeBytes, "大小是 TB")
	assert.Equal(t, "Movies/电影", twoUpFree.Category)

	twoUpHalf := items[4]
	assert.Equal(t, "300105", twoUpHalf.ID)
	assert.Equal(t, v2.Discount2x50, twoUpHalf.DiscountLevel, "pro_50pctdown2up 是 2X 50%，不是 50%")
	assert.True(t, twoUpHalf.DiscountEndTime.Equal(time.Date(2026, 12, 17, 8, 43, 29, 0, cst)), "%v", twoUpHalf.DiscountEndTime)
	assert.Equal(t, "示例生活 第14-23集【杜比环绕音 & 简繁中文字幕】【导演：示例 | 主演：示例甲】", twoUpHalf.Subtitle, "实体要还原")
	assert.Equal(t, 5, twoUpHalf.Seeders)
	assert.Equal(t, 0, twoUpHalf.Leechers, "下载数是裸文字 0")

	twoUp := items[5]
	assert.Equal(t, "300106", twoUp.ID)
	assert.Equal(t, v2.Discount2xUp, twoUp.DiscountLevel)
	assert.True(t, twoUp.DiscountEndTime.Equal(time.Date(2027, 2, 11, 21, 9, 24, 0, cst)), "%v", twoUp.DiscountEndTime)
	assert.Equal(t, time.Date(2026, 12, 13, 21, 9, 24, 0, cst).Unix(), twoUp.UploadedAt, "存活时间写成「14时<br />3分」时也取 title")
	assert.Equal(t, 8, twoUp.Seeders)

	plain := items[6]
	assert.Equal(t, "300107", plain.ID)
	assert.Equal(t, hduptTitle7, plain.Title)
	assert.Equal(t, v2.DiscountNone, plain.DiscountLevel)
	assert.True(t, plain.DiscountEndTime.IsZero())
	assert.Equal(t, int64(512*mib), plain.SizeBytes, "大小是 MB")
	assert.Equal(t, 108, plain.Seeders)
	assert.Equal(t, 1026, plain.Snatched, "完成数「1,026」带千分位")
	assert.Equal(t, "Music Videos/音乐 MV", plain.Category)

	for _, it := range items {
		assert.False(t, it.HasHR, "%s：列表上没有单独的 H&R 标记（整站 H&R 由定义表达）", it.ID)
		assert.Empty(t, it.DiscountErr, it.ID)
		assert.Equal(t, "hdupt", it.SourceSite, it.ID)
	}
}

// 只看免费：torrents.php?spstate=2（「优惠」下拉框里「免费」的值；样本 search-free 就是这一页）
func TestHDUPT_SearchFreeOnly(t *testing.T) {
	hs := newHDUPTServer(t, map[string]string{"/torrents.php": hduptSearchFixture})
	_, err := hs.site(t).Search(context.Background(), v2.SearchQuery{FreeOnly: true})
	require.NoError(t, err)
	q, err := url.ParseQuery(hs.query("/torrents.php")[0])
	require.NoError(t, err)
	assert.Equal(t, "2", q.Get("spstate"))
}

// 搜不到东西：样本里没有这样的页面。照登录以后的页面（有用户栏）、种子列表只剩表头来测：列表是空的，不报错；
// 回登录页时报 Cookie 失效，不当成空列表，也不当成二次验证页
func TestHDUPT_SearchEmptyAndLoginPage(t *testing.T) {
	hs := newHDUPTServer(t, map[string]string{"/torrents.php": hduptSearchPage(nil)})
	items, err := hs.site(t).Search(context.Background(), v2.SearchQuery{Keyword: "nothing"})
	require.NoError(t, err)
	assert.Empty(t, items)

	login := newHDUPTServer(t, map[string]string{"/torrents.php": hduptLoginFixture})
	_, err = login.site(t).Search(context.Background(), v2.SearchQuery{Keyword: "Demo"})
	require.Error(t, err)
	assert.ErrorIs(t, err, v2.ErrSessionExpired)
	assert.NotErrorIs(t, err, v2.Err2FARequired)
}

func testHDUPTDetail(t *testing.T) {
	def := getHDUPTDef(t)
	parser := v2.NewNexusPHPParserFromDefinition(def)

	doc := FixtureDoc(t, "hdupt_detail", hduptDetailFixture)
	info := parser.ParseAll(doc.Selection)
	assert.Equal(t, "300102", info.TorrentID)
	assert.Equal(t, hduptDetailTitle, info.Title)
	assert.Equal(t, v2.DiscountFree, info.DiscountLevel, "h1 里的 <font class='free'>免费</font>")
	assert.True(t, info.DiscountEnd.IsZero(),
		"详情页不写剩余时间，「下载」一行的发布时间、「热度表」的最近活动都不是结束时间：%v", info.DiscountEnd)
	assert.Empty(t, info.DiscountErr)
	assert.InDelta(t, 178.73*1024, info.SizeMB, 0.01, "「大小：178.73 GB」")
	assert.False(t, info.HasHR, "详情页没有单独的 H&R 标记；每一页顶部的 HR 规则说明不算")
	assert.Equal(t, "tt7654321", info.IMDbID)
	assert.Equal(t, "7654321", info.DoubanID)
	assert.Equal(t, "download.php?id=300102", doc.Find(def.Selectors.DetailDownloadLink).First().AttrOr("href", ""),
		"「下载」一行，不是「Direct DL URL」里带 passkey 的地址")
	assert.Equal(t, "示例凌空 | 全62集 | 导演: 示例 | 主演: 示例甲 示例乙 [国语/中字] [4K版]",
		strings.TrimSpace(doc.Find(def.Selectors.DetailSubtitle).First().Text()))

	// 没有优惠的种子：样本里没有这样的详情页（采集包也提示缺少），按同一页去掉 h1 后面的促销来测
	plain := parser.ParseAll(FixtureDoc(t, "hdupt_detail_plain", hduptDetailPage("")).Selection)
	assert.Equal(t, v2.DiscountNone, plain.DiscountLevel)
	assert.True(t, plain.DiscountEnd.IsZero())
	assert.Equal(t, hduptDetailTitle, plain.Title)
	assert.InDelta(t, 178.73*1024, plain.SizeMB, 0.01)

	// RSS 取详情：RSS 的 link 是 http://pt.hdupt.com/details.php?id=…，guid 是 info hash。按 link 里的编号取一次详情页，
	// 详情页只写「免费」，结束时间到免费列表第一页（spstate=2）按编号补
	end := time.Now().Add(6 * time.Hour).Truncate(time.Second)
	hs := newHDUPTServer(t, map[string]string{
		"/details.php":  hduptDetailFixture,
		"/torrents.php": hduptFreeListPage(end.In(v2.CSTLocation).Format(time.DateTime)),
	})
	item, err := hs.site(t).GetDetailFetcher().GetTorrentDetail(context.Background(),
		"0123456789abcdef0123456789abcdef01234567", "http://pt.hdupt.com/details.php?id=300102", "")
	require.NoError(t, err)
	assert.Equal(t, "300102", item.ID)
	assert.Equal(t, hduptDetailTitle, item.Title)
	assert.Equal(t, v2.DiscountFree, item.DiscountLevel)
	assert.True(t, item.DiscountEndTime.Equal(end), "结束时间从免费列表补上：%v", item.DiscountEndTime)
	assert.Equal(t, v2.FreeUntil, item.Promotion(time.Now()).Validity)
	assert.InDelta(t, 178.73*float64(1<<30), float64(item.SizeBytes), 1)
	assert.False(t, item.HasHR)
	queries := hs.query("/details.php")
	require.Len(t, queries, 1)
	q, err := url.ParseQuery(queries[0])
	require.NoError(t, err)
	assert.Equal(t, url.Values{"id": {"300102"}, "hit": {"1"}}, q)
	listQ := hs.query("/torrents.php")
	require.Len(t, listQ, 1)
	lq, err := url.ParseQuery(listQ[0])
	require.NoError(t, err)
	assert.Equal(t, "2", lq.Get("spstate"))
}

// 免费列表补不上的情况：2X 免费不在 spstate=2 那一页上（样本 search-free 只有 pro_free），列表里的结束时间已经过了，
// 列表读不到，都按「免费、结束时间未知」处理，不当成长期免费
func TestHDUPT_DetailFreeEndNotFilled(t *testing.T) {
	future := time.Now().Add(6 * time.Hour).In(v2.CSTLocation).Format(time.DateTime)
	cases := []struct {
		name  string
		promo string
		level v2.DiscountLevel
		pages map[string]string
	}{
		{
			"2X 免费不在免费列表上", `<b>[<font class='twoupfree' >2X免费</font>]</b>`, v2.Discount2xFree,
			map[string]string{"/torrents.php": hduptFreeListPage(future)},
		},
		{
			"列表里的结束时间已经过了", hduptDetailPromo, v2.DiscountFree,
			map[string]string{"/torrents.php": hduptFreeListPage(hduptFreeEnd)},
		},
		{
			"列表是登录页", hduptDetailPromo, v2.DiscountFree,
			map[string]string{"/torrents.php": hduptLoginFixture},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			pages := map[string]string{"/details.php": hduptDetailPage(tc.promo)}
			for k, v := range tc.pages {
				pages[k] = v
			}
			hs := newHDUPTServer(t, pages)
			item, err := hs.site(t).GetDetailFetcher().GetTorrentDetail(context.Background(), "",
				"http://pt.hdupt.com/details.php?id=300102", "")
			require.NoError(t, err)
			assert.Equal(t, tc.level, item.DiscountLevel)
			assert.True(t, item.DiscountEndTime.IsZero(), "%v", item.DiscountEndTime)
			assert.Equal(t, v2.FreeUnknown, item.Promotion(time.Now()).Validity)
		})
	}
}

// 详情页 h1 的促销文字：样本里只有 free；其余按列表图标提示里的类名（twoupfree、twoup、twouphalfdown、thirtypercent）
// 与上游 NexusPHP 的 halfdown
func TestHDUPT_DetailPromotionClasses(t *testing.T) {
	parser := v2.NewNexusPHPParserFromDefinition(getHDUPTDef(t))
	cases := map[string]v2.DiscountLevel{
		"free":          v2.DiscountFree,
		"twoup":         v2.Discount2xUp,
		"twoupfree":     v2.Discount2xFree,
		"halfdown":      v2.DiscountPercent50,
		"twouphalfdown": v2.Discount2x50,
		"thirtypercent": v2.DiscountPercent30,
	}
	for class, want := range cases {
		page := hduptDetailPage(`<b>[<font class='` + class + `' >示例</font>]</b>`)
		info := parser.ParseAll(FixtureDoc(t, "hdupt_detail_"+class, page).Selection)
		assert.Equal(t, want, info.DiscountLevel, class)
		assert.Equal(t, hduptDetailTitle, info.Title, class)
	}
}

func testHDUPTUserInfo(t *testing.T) {
	def := getHDUPTDef(t)
	driver := newTestNexusPHPDriver(def)
	cst := v2.CSTLocation
	gib := float64(1 << 30)

	pages := []struct {
		name    string
		fixture string
		want    map[string]string
	}{
		{"index", hduptIndexFixture, map[string]string{
			"id":       "90001",
			"name":     "fixture_user",
			"seeding":  "3",
			"leeching": "1",
		}},
		{"userdetails", hduptUserdetailsFixture, map[string]string{
			"uploaded":   strconv.FormatInt(int64(250*gib), 10),
			"downloaded": strconv.FormatInt(int64(100*gib), 10),
			"ratio":      "2.500",
			"levelName":  "初窥门径power",
			// 取「魔力值」一行，不是「捐赠魔力」
			"bonus":        "12345.6",
			"seedingSize":  strconv.FormatInt(int64(64.50*gib), 10),
			"joinTime":     strconv.FormatInt(time.Date(2024, 3, 2, 10, 20, 30, 0, cst).Unix(), 10),
			"lastAccessAt": strconv.FormatInt(time.Date(2026, 12, 14, 11, 12, 54, 0, cst).Unix(), 10),
		}},
		{"mybonus", hduptBonusFixture, map[string]string{
			// 取「每小时能获取」后面的数，不取括号里的 A 值，也不取前面公式说明里的数
			"bonusPerHour": "6.512",
		}},
	}
	for _, page := range pages {
		t.Run(page.name, func(t *testing.T) {
			doc := FixtureDoc(t, "hdupt_"+page.name, page.fixture)
			for field, want := range page.want {
				sel, ok := def.UserInfo.Selectors[field]
				require.True(t, ok, "selector %q missing", field)
				assert.Equal(t, want, driver.ExtractFieldValuePublic(doc, sel), "field %q", field)
			}
		})
	}
}

// 走 GetUserInfo 全流程：首页取 ID、用户名与做种、下载数，个人页按 ID 取流量、等级、魔力值、做种体积与时间，魔力值页取时魔。
// 做种体积已经在个人页上，不再请求做种列表（getusertorrentlistajax.php）
func TestHDUPT_GetUserInfo(t *testing.T) {
	def := getHDUPTDef(t)
	hs := newHDUPTServer(t, map[string]string{
		"/index.php":                  hduptIndexFixture,
		"/userdetails.php":            hduptUserdetailsFixture,
		"/mybonus.php":                hduptBonusFixture,
		"/getusertorrentlistajax.php": "<b>3</b>条记录<br />",
	})

	info, err := hs.site(t).GetUserInfo(context.Background())
	require.NoError(t, err)

	assert.Equal(t, []string{"id=90001"}, hs.query("/userdetails.php"))
	assert.Equal(t, []string{""}, hs.query("/mybonus.php"))
	assert.Empty(t, hs.query("/getusertorrentlistajax.php"), "做种体积取个人页那一行，不请求做种列表")
	assert.Equal(t, hduptCookie, hs.cookie("/userdetails.php"))

	cst := v2.CSTLocation
	gib := float64(1 << 30)
	assert.Equal(t, "90001", info.UserID)
	assert.Equal(t, "fixture_user", info.Username)
	assert.Equal(t, int64(250*gib), info.Uploaded)
	assert.Equal(t, int64(100*gib), info.Downloaded)
	assert.Zero(t, info.TrueUploaded, "个人页没有实际上传量")
	assert.InDelta(t, 2.5, info.Ratio, 1e-9)
	assert.InDelta(t, 12345.6, info.Bonus, 1e-6)
	assert.Zero(t, info.SeedingBonus, "站点没有做种积分")
	assert.InDelta(t, 6.512, info.BonusPerHour, 1e-9)
	assert.Equal(t, "初窥门径power", info.LevelName)
	assert.Equal(t, 3, info.Seeding)
	assert.Equal(t, 1, info.Leeching)
	assert.Equal(t, int64(64.50*gib), info.SeederSize)
	assert.Equal(t, time.Date(2024, 3, 2, 10, 20, 30, 0, cst).Unix(), info.JoinDate)
	assert.Equal(t, time.Date(2026, 12, 14, 11, 12, 54, 0, cst).Unix(), info.LastAccess)
	assert.Zero(t, info.HnRUnsatisfied, "页面上没有 H&R 计数")
	assert.Equal(t, 2, v2.GuessUserLevelID(&info, def.LevelRequirements), "「初窥门径power」是 Power User")

	// 保号探测：NexusPHP 的分类按个人页「最近动向」记最近访问，不用探测时间兜底
	clock := sitelogin.NewFakeClock(time.Date(2026, 12, 14, 4, 0, 0, 0, time.UTC))
	probe := sitelogin.ClassifyUserInfo(def, info, nil, clock)
	require.Equal(t, sitelogin.OK, probe.Status, probe.Diagnostic)
	require.NotNil(t, probe.LastAccessAt)
	assert.Equal(t, time.Date(2026, 12, 14, 11, 12, 54, 0, cst).Unix(), probe.LastAccessAt.Unix())
}

// Cookie 失效：首页跳到登录页（表单提交到 takelogin.php），报会话过期，不当成取到了空的用户信息
func TestHDUPT_GetUserInfoLoginPage(t *testing.T) {
	hs := newHDUPTServer(t, map[string]string{
		"/index.php":   hduptLoginFixture,
		"/mybonus.php": hduptLoginFixture,
	})

	_, err := hs.driver(t).GetUserInfo(context.Background())
	require.Error(t, err)
	assert.ErrorIs(t, err, v2.ErrSessionExpired)
	assert.NotErrorIs(t, err, v2.Err2FARequired)
}

// 按编号下载：先取详情页，再按「下载」一行的 download.php?id= 带着 Cookie 下载（不用「Direct DL URL」里带 passkey 的地址）；
// 回的是网页时报错，不当成种子文件。tracker 的主机 pt.hdupt.com 与只走 IPv4 的 pt.upxin.net 都认得出是 HDU 的
func TestHDUPT_Download(t *testing.T) {
	hs := newHDUPTServer(t, map[string]string{
		"/details.php":  hduptDetailFixture,
		"/download.php": hduptTorrentFile,
	})

	data, err := hs.site(t).Download(context.Background(), "300102")
	require.NoError(t, err)
	assert.Equal(t, hduptTorrentFile, string(data))
	parsed, err := v2.ParseTorrent(data)
	require.NoError(t, err, "下到的要是能解析的种子文件")
	assert.Equal(t, "demo", parsed.Name)
	resolver := v2.NewTrackerResolver()
	for _, announce := range []string{parsed.Announce, "https://pt.upxin.net/announce.php?passkey=REMOVED"} {
		owner, ok := resolver.Resolve(announce)
		assert.True(t, ok, announce)
		assert.Equal(t, "hdupt", owner, announce)
	}

	assert.Equal(t, []string{"id=300102"}, hs.query("/download.php"))
	assert.Equal(t, hduptCookie, hs.cookie("/download.php"))

	bad := newHDUPTServer(t, map[string]string{
		"/details.php":  hduptDetailFixture,
		"/download.php": hduptLoginFixture,
	})
	_, err = bad.site(t).Download(context.Background(), "300102")
	require.Error(t, err)
	assert.ErrorIs(t, err, v2.ErrNotTorrentFile)
}

// 签到：首页「[签到]」由页面脚本向 added.php POST action=qiandao，签到回执、当天已签到时的首页与再次提交的结果都没有采集到，
// 认不出成功与已签到。定义标为暂不支持；站点实例也报不支持，签到不发请求（attendance.php、added.php 都不请求）
func TestHDUPT_AttendanceUnsupported(t *testing.T) {
	def := getHDUPTDef(t)
	ok, reason := v2.AttendanceSupport(def)
	assert.False(t, ok)
	assert.Contains(t, reason, "签到回执")
	assert.Contains(t, reason, "added.php")

	hs := newHDUPTServer(t, map[string]string{
		"/attendance.php": "<html><body>签到成功</body></html>",
		"/added.php":      "5",
	})
	site := hs.site(t)
	assert.False(t, site.SupportsAttendance())
	_, err := site.Attend(context.Background())
	require.Error(t, err)
	assert.ErrorIs(t, err, v2.ErrAttendanceUnsupported)
	assert.Empty(t, hs.query("/attendance.php"), "不支持时不发签到请求")
	assert.Empty(t, hs.method("/added.php"), "不支持时不发签到请求")
}

// H&R：整站 H&R。规则页「保种规则」：所有完成下载的种子分享率应达到 1:1，未达标的两周内累计保种 72 小时；种子列表与详情页
// 上没有单独的标记。定义按 72 小时算，不随体积变，站点设置里填的做种要求不覆盖它（分享率 1:1 那一条由「H&R 上传量达标」表达）
func TestHDUPT_HR(t *testing.T) {
	def := getHDUPTDef(t)
	assert.True(t, def.HREnabled, "整站 H&R")
	assert.True(t, def.HasHRSeedTimeRule(), "定义写了做种时长")
	assert.Empty(t, def.HRSeedTimeRules, "不按体积分档")
	assert.Nil(t, def.HRCalcSeedTime)
	for _, size := range []int64{0, 512 << 20, 50 << 30, 2 << 40} {
		assert.Equal(t, 72, def.CalcHRSeedTimeH(size), "size=%d", size)
		assert.Equal(t, 72, v2.ResolveHRSeedTimeH(def, size, 0), "size=%d", size)
		assert.Equal(t, 72, v2.ResolveHRSeedTimeH(def, size, 24), "size=%d", size)
	}
}

// 等级：常见问题「提升和降级又是怎样被执行的呢？」写的升级条件是注册周数、下载量与分享率三项都要满足；
// 个人页的等级写成「初窥门径power」，常见问题写成「初窥门径(Power User)」
func TestHDUPT_LevelRequirements(t *testing.T) {
	reqs := getHDUPTDef(t).LevelRequirements
	require.NotEmpty(t, reqs)

	cases := map[string]int{
		"User":               1,
		"初学乍练":               1,
		"初窥门径power":          2,
		"初窥门径":               2,
		"初窥门径(Power User)":   2,
		"Power User":         2,
		"略有小成(Elite User)":   3,
		"Elite User":         3,
		"驾轻就熟":               4,
		"炉火纯青(Veteran User)": 6,
		"登峰造极":               7,
		"超凡入圣(Nexus Master)": 9,
		"贵宾":                 v2.MinVipLevelID,
		"养老族":                v2.MinManagerLevelID,
		"发布员(Uploader)":      v2.MinManagerLevelID + 1,
		"总版主":                v2.MinManagerLevelID + 2,
	}
	for name, want := range cases {
		assert.Equal(t, want, v2.GuessUserLevelID(&v2.UserInfo{LevelName: name}, reqs), name)
	}

	// 注册 10 周、下载 130 GB、分享率 2.4：注册周数与下载量够 Elite User，分享率还差（要 2.5）
	gib := int64(1 << 30)
	info := &v2.UserInfo{
		LevelName: "初窥门径power", JoinDate: time.Now().Add(-10 * 7 * 24 * time.Hour).Unix(),
		Downloaded: 130 * gib, Uploaded: 312 * gib, Ratio: 2.4,
	}
	progress := v2.CalculateSiteLevelProgress(info, reqs)
	require.NotNil(t, progress)
	require.NotNil(t, progress.NextLevel)
	assert.Equal(t, "Elite User", progress.NextLevel.Name)
	assert.Equal(t, "P8W", progress.NextLevel.Interval)
	assert.Equal(t, "120GB", progress.NextLevel.Downloaded)
	assert.InDelta(t, 2.5, progress.NextLevel.Ratio, 1e-9)
	assert.Contains(t, progress.UnmetRequirements, "ratio")
	assert.NotContains(t, progress.UnmetRequirements, "downloaded")
	assert.NotContains(t, progress.UnmetRequirements, "interval")
}

func TestHDUPT_Fixtures_NoSecrets(t *testing.T) {
	fixtures := map[string]string{
		"search":      hduptSearchFixture,
		"detail":      hduptDetailFixture,
		"index":       hduptIndexFixture,
		"userdetails": hduptUserdetailsFixture,
		"bonus":       hduptBonusFixture,
		"login":       hduptLoginFixture,
		"torrent":     hduptTorrentFile,
	}
	for name, data := range fixtures {
		t.Run(name, func(t *testing.T) {
			RequireNoSecrets(t, name, data)
			assert.NotRegexp(t, `passkey=[0-9a-fA-F]{8,}`, data, "%s: passkey 只能是占位符", name)
		})
	}
}
