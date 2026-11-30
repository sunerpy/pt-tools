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
		SiteID:   "sjtu",
		Search:   testSJTUSearch,
		Detail:   testSJTUDetail,
		UserInfo: testSJTUUserInfo,
	})
}

// 下面的页面按 issue #931 报告人 2026-11-26 采集的葡萄页面结构手写：用户名、用户 ID、邀请人、统计数、时间与 hash 都换成了
// 示例值，种子标题、副标题与编号换成了示例。列表与详情页保留了站点原样的写法：属性不加引号、链接里的 & 不转义、
// 「最近动向」后面的「(< 1分前)」、个人页没有闭合的 <td>。

// sjtuUserBar 是每一页顶部的用户栏（table#userbar）：用户链接，上传量、下载量、分享率；做种、下载数是页面脚本另取的，这里只有 Loading...
const sjtuUserBar = `<table id="userbar"><tr>
	<td class="bottom" align="left">
	<span class="medium" id="usermsglink"><span class='nobr'><a  href='userdetails.php?id=20001'  class='CrazyUser_Name'><b>demo</b></a></span>		<span>
			<img alt="Torrents seeding" title="" src="pic/trans.gif" class="arrowup" />1.234 TB			<img alt="Torrents seeding" title="" src="pic/trans.gif" class="arrowdown" />456.78 GB			<img alt="Torrents seeding" title="" src="pic/trans.gif" class="star" />2.766		</span>
		<ul class="hoverlist">
			<li><span>等级：Crazy User</span></li>
			<li><span>分享率：2.766</span></li>
			<li><span>上传量：1.234 TB</span></li>
			<li><span>下载量：456.78 GB</span></li>
			<li id="peersStatus">Loading...</li>
		</ul>
	</span>
	</td>
	<td class="bottom" align="right" id="userbarPanel">
		<span class="medium"><a href='/usercp.php'>控制面板</a></span>
		<span class="medium"><a href='/torrents.php?inclbookmarked=1&amp;allsec=1'>收藏</a></span>
		<span class="medium"><a href='/friends.php'>好友</a></span>
		<span class="medium"><a href='/messages.php' style=''>收件箱</a></span>
		<span class="medium"><a href='/invite.php?id=20001'>邀请 </a></span>
		<span class="medium"><a href='/mybonus.php'>魔力值 (12345)</a></span>
		<span class="medium"><a href='/getrss.php'>RSS</a></span>
				<span class='medium'><a class="logoutlink" href="logout.php?hash=demo" rel="facebox">退出</a></span>
	</td>
</tr></table>`

// 首页导航：没有签到入口
const sjtuMenu = `<table class='main' width='940' border='0' cellspacing='0' cellpadding='0'><tr><td class='embedded' ><div class="shadetabs"><span class='nobr'><ul><b name="menu"><a href="index.php">首&nbsp;&nbsp;页</a></b><b name="menu"><a href="forums.php">葡&nbsp;萄&nbsp;园</a></b><b name="menu"><a href="torrents.php">种&nbsp;&nbsp;子</a></b><b name="menu"><a href="pin.php">&nbsp;PIN&nbsp;</a></b><b name="menu"><a href="offers.php">候&nbsp;&nbsp;选</a></b><b name="menu"><a href="upload.php">上&nbsp;&nbsp;传</a></b><b name="menu"><a href="subtitles.php">字&nbsp;&nbsp;幕</a></b><b name="menu"><a href="topten.php">排行榜</a></b><b name="menu"><a href="log.php">日&nbsp;&nbsp;志</a></b><b name="menu"><a href="rules.php">规&nbsp;&nbsp;则</a></b><b name="menu"><a href="faq.php">常见问题</a></b><b name="menu"><a href="staff.php">葡萄园丁</a></b><b name="menu"><a href="helper.php">客服部</a></b></ul></span></div></td></tr></table>`

// sjtuPage 是登录以后的一页：顶部用户栏与导航，正文 body
func sjtuPage(title, body string) string {
	return `<!DOCTYPE html>
<html lang="zh-CN">
<head>
<meta http-equiv="content-type" content="text/html; charset=UTF-8" />
<title>葡萄 :: ` + title + `</title>
<link rel="alternate" type="application/rss+xml" title="Latest Torrents" href="rss.php" />
</head>
<body>
` + sjtuUserBar + `
<table class="mainouter" width="982" cellspacing="0" cellpadding="5" align="center">
	<tr><td class="text" align="center">
` + sjtuMenu + `
</td></tr>
<tr><td align="center" class="outer" style="padding-top: 20px; padding-bottom: 20px">
` + body + `
</td></tr></table><br /><div align='center' id='footer'>
 (c)  <a href='https://pt.sjtu.edu.cn' target='_self'>葡萄</a> 2009-2026 Powered by <a href='aboutnexus.php'>Nexus Project</a><br /></div>
</body></html>`
}

// sjtuRow 是种子列表的一行：rowAttrs 是行上的底色（促销），sticky 时标题前有置顶图标；full 是链接 title 里的完整标题，
// shown 是列表上显示的（超过 70 个字时截成前 68 个字加「..」）；label 是标题后面的「[热门]」「(新)」。
func sjtuRow(rowAttrs string, sticky bool, id, cat, catName, catImg, full, shown, label, subtitle, comments, added, age, size, seeders, leechers, snatched string) string {
	pin, hitfrom := "", "firstpage"
	if sticky {
		pin, hitfrom = `<img src=pic/sticky.gif alt=Sticky title="置顶">&nbsp;`, "sticky"
	}
	return `<tr ` + rowAttrs + ` >
<td class=rowfollow valign=middle width=16 height=16 style='padding: 0px'><span class='nobr'><a href="?cat=` + cat + `" title="` + catName + `"><img border="0" src="pic/category/chd/colytorrents/chs/` + catImg + `" alt="` + catName + `" ></a></span></td>
<td class=rowfollow width=100% align=left><table class=torrentname width=100%><tr><td class='embedded'>` + pin + `<a title="` + full + `"   href="details.php?id=` + id + `&hit=1&hitfrom=` + hitfrom + `"><b>` + shown + `</b></a>` + label + `<br />` + subtitle + `</td><td width=30 valign="middle" align="right" style="border:0px;"></td>
<td width=16 valign="middle" align="right" style="border:0px;"><a target="_blank" href="download.php?id=` + id + `"><img src=pic/trans.gif class=download border='0' style='padding-bottom: 2px;' alt=download title="下载本种"></a><br /><a id=bookmark0  href="javascript: changebookmark(` + id + `,0);" ><img src='pic/trans.gif' class='delbookmark' border='0' alt='Bookmark' title="加入收藏" /></a></td>
</tr></table></td><td class=rowfollow>` + comments + `</td><td class=rowfollow><span class='nobr' title='` + added + `'>` + age + `</span></td><td class=rowfollow>` + size + `</td><td class=rowfollow align=center>` + seeders + `</td>
<td class=rowfollow>` + leechers + `</td>
<td class=rowfollow>` + snatched + `</td>
<td class=rowfollow><i>匿名</i></td>
</tr>
`
}

const sjtuTorrentsHeader = `<table class=torrents border="1" cellspacing="0" cellpadding="5" width="100%">
<tr>

<td class="colhead"><nobr>类型</nobr></td>
<td class="colhead"><a href="?sort=1&type=asc"><nobr>标题</nobr></a></td>
<td class="colhead"><a href="?sort=3&type=desc"><img src=pic/trans.gif class=comments border='0' alt=comments title="评论数"></a></td>

<td class="colhead"><a href="?sort=4&type=desc"><img src=pic/trans.gif class=time border='0' alt=time title="存活时间"></a></td>
<td class="colhead"><a href="?sort=5&type=desc"><img src=pic/trans.gif class=size border='0' alt=size title="大小"></a></td>
<td class="colhead"><a href="?sort=7&type=desc"><img src=pic/trans.gif class=seeders border='0' alt=seeders title="种子数"></a></td>
<td class="colhead"><a href="?sort=8&type=desc"><img src=pic/trans.gif class=leechers border='0' alt=leechers title="下载数"></a></td>
<td class="colhead"><a href="?sort=6&type=desc"><img src=pic/trans.gif class=snatched border='0' alt=snatched title="完成数"></a></td>
<td class="colhead"><a href="?sort=9&type=desc"><nobr>发布者</nobr></a></td>
</tr>
`

// 列表下面的图例：用户的促销显示方式是默认的「高亮」时，行的底色就是这几个类名加 _bg（免费&2x上传那一项站点注释掉了）
const sjtuPromotionLegend = `<p align=center> <b>高亮的种子是：&nbsp;&nbsp;</b> <a href="?spstate=2" target="_self" title="查看免费种子"><font class='free'><b>免费</b></font></a> | <a href="?spstate=3" target="_self" title="查看两倍上传量种子"><font class='twoup'><b>2x上传</b></font></a> <!--| <a href="?spstate=4" target="_self" title="查看免费且两倍上传种子"><font class='twoupfree'><b>免费&2x上传</b></font></a> -->| <a href="?spstate=5" target="_self" title="查看50%下载种子"><font class='halfdown'><b>50%下载</b></font></a> | <a href="?spstate=6" target="_self" title="查看30%下载种子"><font class='d30down'><b>30%下载</b></font></a> | <a href="?spstate=7" target="_self" title="查看70%下载种子"><font class='d70down'><b>70%下载</b></font></a><br>下载它们是提高分享率的好方式！</p>`

const (
	sjtuTitle1 = "[示例赛事] Demo Sports Games Badminton Women's Team Semifinals Team Alpha Vs Team Beta 20260923 HDTV 1080i H264-DEMO"
	sjtuShown1 = "[示例赛事] Demo Sports Games Badminton Women's Team Semifinals Team Alph.."
	sjtuTitle2 = "[示例发布会] Demo Autumn Event 20260910 FEED 1080i H264-DEMO"
	sjtuTitle3 = "[示例动画] Demo Shell 1995 2160p UHD BluRay TrueHD Atmos 7.1 Dolby Vision x265-DEMO"
	sjtuShown3 = "[示例动画] Demo Shell 1995 2160p UHD BluRay TrueHD Atmos 7.1 Dolby Visio.."
	sjtuTitle4 = "[示例金曲+]Demo Gold Songs 1080p DTS H264"
	sjtuTitle5 = "[示例剧]  Demo Echoes S01 2026 1080p WEB-DL H264 AAC-DEMO"
)

// 列表：促销显示方式是默认的「高亮」。前三行置顶：30% 下载（d30down_bg，标题截短了）、免费（free_bg）、30% 下载且有「[热门]」；
// 后两行是没有优惠的新种，第五行的大小是 MB，副标题里有转义的 & 与引号。评论数、做种数、下载数也是 details.php 的链接，
// 但不在 table.torrentname 里。
var sjtuSearchFixture = sjtuPage("种子", `<form method="get" name="searchbox" action=?>
	<table border="1" class="searchbox" cellspacing="0" cellpadding="5" width="100%"><tr><td class=rowfollow>
	<input id="searchinput" name="search" type="text" autocomplete="off" value="" style="width: 300px" />
	<select class=med name="spstate" style="width: 100px;">
		<option value="0">全部</option>
		<option value="1" >普通</option>
		<option value="2" >免费</option>
		<option value="3" >2x上传</option>
		<option value="4" >免费&2x上传</option>
		<option value="5" >50%下载</option>
		<option value="6" >30%下载</option>
		<option value="7" >70%下载</option>
	</select>
	</td><td class=rowfollow align="center"><input type="submit" class="btn" value=搜索 ></td></tr></table>
	</form>
<p align="center"><font class=gray><b>&lt;&lt;&nbsp;上一页</b></font>&nbsp;&nbsp;&nbsp;&nbsp;&nbsp;&nbsp;<a href="?inclbookmarked=0&incldead=0&spstate=0&page=1"><b>下一页&nbsp;&gt;&gt;</b></a></p>
`+sjtuTorrentsHeader+
	sjtuRow(`class='d30down_bg'`, true, "300101", "432", "体育", "sports.png", sjtuTitle1, sjtuShown1, "",
		"2026 示例运动会 羽毛球女团半决赛 甲队-乙队 CCTV5",
		`<a href="comment.php?action=add&pid=300101&type=torrent" title="添加评论">0</a>`,
		"2026-09-24 17:20:36", "2月<br />2天", "13.33<br/>GB",
		`<b><a href=details.php?id=300101&hit=1&toseeders=1><font color=>12</font></a></b>`, "0",
		`<a href=viewsnatches.php?id=300101><b>84</b></a>`)+
	sjtuRow(`class='free_bg'`, true, "300102", "450", "其他", "misc.png", sjtuTitle2, sjtuTitle2, "",
		"示例发布会 FEED无台标版",
		`<b><a  href="details.php?id=300102&hit=1&tocomm=1" >15</a></b>`,
		"2026-08-18 11:41:22", "3月<br />9天", "5.36<br/>GB",
		`<b><a href=details.php?id=300102&hit=1&toseeders=1><font color=>114</font></a></b>`, "0",
		`<a href=viewsnatches.php?id=300102><b>393</b></a>`)+
	sjtuRow(`class='d30down_bg'`, true, "300103", "431", "动漫", "anime.png", sjtuTitle3, sjtuShown3,
		` <b>[<font class='hot'>热门</font>]</b>`,
		"示例 *内封命名章节|繁简英日等字幕* *Dolby Vision+Dolby Atmos*",
		`<b><a  href="details.php?id=300103&hit=1&tocomm=1" >1</a></b>`,
		"2021-02-08 13:12:52", "5年<br />10月", "20.25<br/>GB",
		`<b><a href=details.php?id=300103&hit=1&toseeders=1><font color=>75</font></a></b>`, "0",
		`<a href=viewsnatches.php?id=300103><b>490</b></a>`)+
	sjtuRow("", false, "300104", "427", "Music Videos", "mv.png", sjtuTitle4, sjtuTitle4,
		`<b> (<font class='new'>新</font>)</b>`,
		"示例金曲专辑+    *1080p MV*",
		`<a href="comment.php?action=add&pid=300104&type=torrent" title="添加评论">0</a>`,
		"2026-11-26 06:19:26", "4时<br />16分", "18.03<br/>GB",
		`<b><a href=details.php?id=300104&hit=1&toseeders=1><font color=>1</font></a></b>`,
		`<b><a href=details.php?id=300104&hit=1&todlers=1>1</a></b>`, "0")+
	sjtuRow("", false, "300105", "409", "大陆电视剧", "tv_mainland.png", sjtuTitle5, sjtuTitle5,
		`<b> (<font class='new'>新</font>)</b>`,
		"示例剧/Demo Echoes 第08集 |国语/简繁字幕 | Tom &amp; Jerry &quot;特别篇&quot;",
		`<a href="comment.php?action=add&pid=300105&type=torrent" title="添加评论">0</a>`,
		"2026-11-25 17:48:50", "16时<br />46分", "182.62<br/>MB",
		`<b><a href=details.php?id=300105&hit=1&toseeders=1><font color=>2</font></a></b>`,
		`<b><a href=details.php?id=300105&hit=1&todlers=1>1</a></b>`,
		`<a href=viewsnatches.php?id=300105><b>1</b></a>`)+
	`</table>`+sjtuPromotionLegend)

// sjtuDetailPage 是详情页：promotion 是 h1 标题后面的促销文字（样本是 <b>[<font class='d30down'>30%</font>]</b>，没有优惠时为空）。
// 标题与编号在字幕表单的隐藏域里；「下载」一行是 download.php?id=；「随机同类资源」里是别的种子（标题也截短了）。
func sjtuDetailPage(promotion string) string {
	h1 := sjtuTitle1
	if promotion != "" {
		h1 += "&nbsp;&nbsp;&nbsp; " + promotion
	}
	return sjtuPage("种子详情 \"[示例赛事] Demo Sports Games Badminton\"", `<script language="JavaScript" src="ajaxbasic.js" type="text/javascript"></script><h1 align='center'>`+h1+`</h1>
<table width='940' border="1" cellspacing="0" cellpadding="5">
<tr><td class='rowhead' width='13%'><span class='nobr'>友情提示</span></td><td class='rowfollow' width='87%' align='left'>PT提供教学资源分享平台，该下载内容仅做宽带测试使用，请在下载后24小时内删除，请您购买正版资源!</td></tr><tr><td class='rowhead' width='13%'><span class='nobr'>下载</span></td><td class='rowfollow' width='87%' align='left'><a target="_blank" class="index" href="download.php?id=300101">[PT].Demo.Sports.Games.Badminton.Women's.Team.Semifinals.Team.Alpha.Vs.Team.Beta.20260923.HDTV.1080i.H264-DEMO.torrent</a>&nbsp;&nbsp;由&nbsp;<i>匿名</i>上传于2月2天前</td></tr><tr><td class="rowhead" valign="top" align="right"><span class='nobr'>副标题</span></td><td class="rowfollow" valign="top" align='left'>2026 示例运动会 羽毛球女团半决赛 甲队-乙队 CCTV5</td></tr>
<tr><td class="rowhead" valign="top" align="right">基本信息</td><td class="rowfollow" valign="top" align='left'><b>大小：</b>13.33 GB&nbsp;&nbsp;&nbsp;<b><span class='nobr'>类型</span>:</b>&nbsp;体育&nbsp;&nbsp;&nbsp;<b>编码:&nbsp;</b>H.264&nbsp;&nbsp;&nbsp;<b>分辨率:&nbsp;</b>1080i</td></tr>
<tr><td class="rowhead" valign="top" align="right">行为</td><td class="rowfollow" valign="top" align='left'><a target="_blank" title="下载种子" href="download.php?id=300101"><img src='pic/dt_download.gif' border='0' alt='Download' />&nbsp;<b><font class='small'>下载种子</font></b></a>&nbsp;|&nbsp;<a id='bookmark1' href="javascript: bookmark(300101,1,true,'加入收藏','取消收藏');" style="font-weight:bold" class='small'><img src='pic/trans.gif' class='delbookmark' border='0' alt='Bookmark' title="加入收藏" />&nbsp;加入收藏</a>&nbsp;|&nbsp;<a title='举报该种子违反了规则' href='report.php?torrent=300101'><img src='pic/dt_report.gif' border='0' alt='Report' />&nbsp;<b><font class='small'>举报种子</font></b></a>()</td></tr>
<tr><td class='rowhead' valign='top'><span class='nobr'>字幕</span></td><td class='rowfollow' align='left' valign='top'><table style='vertical-align:top' border='0' cellspacing='0' class='torrentname'><tr><td class='embedded'><span class='nobr'>该种子暂无字幕</span></td></tr></table><table style='vertical-align:top' border='0' cellspacing='0'><tr><td class='embedded'><form method="post" action='subtitles.php'><input class='btn' type="hidden" name="torrent_name" value="`+sjtuTitle1+`" /><input class='btn' type="hidden" name="detail_torrent_id" value="300101" /><input class='btn' type="hidden" name="in_detail" value="in_detail" /><input class="btn" type="submit" value='上传字幕' /></form></td></tr></table></td>
<tr><td class="rowhead" valign="top" align="right"><a href="javascript: klappe_news('descr')"><span class='nobr'><img border="0" src="pic/minus.gif" alt="Show/Hide" id="picdescr" title="" /> <span class='nobr'>简介</span></span></a></td><td class="rowfollow" valign="top" align='left'><div id='kdescr'>2026 示例运动会 羽毛球女团半决赛 甲队-乙队 CCTV5</div></td></tr>
<tr><td class="rowhead" valign="top" align="right">随机同类资源</td><td class="rowfollow" valign="top" align='left'><table border="1" cellspacing='0' cellpadding="5">
<tr><td class='colhead' align='left'><span class='nobr'>标题</span></td><td class='colhead' align='center'><img src='pic/size.gif' border='0' alt='大小' /></td><td class='colhead' align='center'><img src='pic/time.gif' border='0' alt='添加时间' /></td><td class='colhead' align='center'><img src='pic/seeders.gif' border='0' alt='种子数' /></td><td class='colhead' align='center'><img src='pic/leechers.gif' border='0' alt='下载数' /></td></tr>
<tr  ><td class='rowfollow' align='left'><a href='https://pt.sjtu.edu.cn/details.php?id=300199&amp;hit=1&amp;hitfrom=detailsrandom'>[示例网球][2014 示例公开赛 女单决赛 甲选手vs乙选手 **无台标版**..</a></td><td class='rowfollow' align='center'>4.36 GB</td><td class='rowfollow' align='center'><span class='nobr'>12年12月</span></td><td class='rowfollow' align='center'>0</td><td class='rowfollow' align='center'>0</td></tr>
</table>
</td></tr>
<tr><td class="rowhead" valign="top" align="right"><span class='nobr'>种子文件</span></td><td class="rowfollow" valign="top" align='left'><table><tr><td class='no_border_wide'><strong>文件数：</strong>1个文件<br /><span id='showfl'><a href="javascript: viewfilelist(300101)" >[查看列表]</a></span><span id='hidefl' style="display: none;"><a href="javascript: hidefilelist()">[隐藏列表]</a></span></td><td class='no_border_wide'><b><span class='nobr'>Hash码</span>:</b>&nbsp;0123456789abcdef0123456789abcdef01234567</td></tr></table><span id='filelist'></span></td></tr>
<tr><td class="rowhead" valign="top" align="right"><span class='nobr'>热度表</span></td><td class="rowfollow" valign="top" align='left'><table><tr><td class='no_border_wide'><b>查看:</b> 378</td><td class='no_border_wide'><b>点击:</b> 187</td><td class='no_border_wide'><b>完成:</b> <a href='viewsnatches.php?id=300101'><b>84</b>次</a> &lt;--- 点击查看完成详情</td></tr></table></td></tr>
<tr><td class="rowhead" valign="top" align="right"><a name='seeders'></a><a name='leechers'></a><span class='nobr'>同伴</span><br /><span id='showpeer'><a href="javascript: viewpeerlist(300101);" class="sublink">[查看列表]</a></span></td><td class="rowfollow" valign="top" align='left'><div id='peercount'><b>12个做种者</b> | <b>0个下载者</b></div><div id='peerlist'></div></td></tr>
<tr><td class="rowhead" valign="top" align="right">感谢者</td><td class="rowfollow" valign="top" align='left'><span id='thx'>loading...</span></td></tr>
</table>`)
}

var sjtuDetailFixture = sjtuDetailPage(`<b>[<font class='d30down'>30%</font>]</b>`)

// 首页：用户栏之外是群聊区与站点数据，取用户信息只用用户栏
var sjtuIndexFixture = sjtuPage("首页", `<table width=970 class=main border=0 cellspacing=0 cellpadding=0><tr><td class=embedded  valign=top><h2>最新公告</h2><h2>群聊区</h2><div id="shboxShowDiv" style="height:600px;width:100%;overflow-y:auto;"></div></td><td class=embedded width=300 valign=top><h2>站点数据</h2>
<table width=100% class="main" border="1" cellspacing="0" cellpadding="10">
<tr><td class="rowhead">注册用户</td><td class="rowfollow">19,116</td></tr>
<tr><td class="rowhead">种子</td><td class="rowfollow">155,566</td></tr>
<tr><td class="rowhead">种子总大小</td><td class="rowfollow">3.076 PB</td></tr>
</table></td></tr></table>`)

// 个人页：「传输」一格的标签外面套着 nobr；「等级」是图片的 title；「魔力值」一格没有闭合的 </td>；
// 「Torrents details」一行由页面脚本另取 viewtorrentsdetail.php 换掉（样本里换成了完成、未完成种子数，没有做种体积）
var sjtuUserdetailsFixture = sjtuPage("用户详情 - demo", `<script language="JavaScript" src="ajaxbasic.js" type="text/javascript"></script><p><table class=main border=0 cellspacing=0 cellpadding=0><tr><td class=embedded><h1 style='margin:0px'><span class='nobr'><b>demo</b></span></h1></td></tr></table></p>
<table class='main' width='940' border='0' cellspacing='0' cellpadding='0'><tr><td class='embedded' ><h2>清除冗余种子，点击<a class=altlink href=takeflush.php?id=20001>这里</a></h2>
<table width=100% border=1 cellspacing=0 cellpadding=5>
<tr><td class=rowhead width=1%><nobr>邀请</nobr></td><td class=rowfollow align=left width=99%><a href=invite.php?id=20001 title=发送邀请>0</a></td></tr>
<tr><td class=rowhead><nobr>邀请人</nobr></td><td class=rowfollow align=left><span class='nobr'><a  href='userdetails.php?id=20002'  class='Administrator_Name'><b>inviter</b></a></span></td></tr>
<tr><td class=rowhead width=1%><nobr>加入日期</nobr></td><td class=rowfollow align=left width=99%>2021-04-12 20:15:33 (5年7月前)</td></tr>
<tr><td class=rowhead width=1%><nobr>最近动向</nobr></td><td class=rowfollow align=left>2026-11-25 22:40:12 (< 1分前)</td>
<tr><td class=rowhead width=1%><nobr>当前IP</nobr></td><td class=rowfollow align=left>127.0.0.1 <span title=''>[未知]</span></td></tr>
<tr><td class=rowhead width=1%>传输</td><td class=rowfollow align=left><table border=0 cellspacing=0 cellpadding=0><tr><td class=embedded><strong><nobr>分享率</nobr></strong>:  <font color=>2.766</font></td><td class=embedded>&nbsp;&nbsp;<img class=smilies src=pic/smilies/super.gif></td></tr><tr><td class=embedded><strong><nobr>上传量</nobr></strong>:  1.234 TB</td><td class=embedded>&nbsp;&nbsp;<strong><nobr>下载量</nobr></strong>:  456.78 GB</td></tr></table></td></tr><tr><td class=rowhead width=1%>BT时间</td><td class=rowfollow align=left><table border=0 cellspacing=0 cellpadding=0><tr><td class=embedded><strong>做种/下载时间比率</strong>:  <font color=>5.432</font></td><td class=embedded>&nbsp;&nbsp;<img class=smilies src=pic/smilies/super.gif></td></tr><tr><td class=embedded><strong>做种时间</strong>:  321天04:05:06</td><td class=embedded>&nbsp;&nbsp;<strong>下载时间</strong>:  59天01:02:03</td></tr></table></td></tr>
<tr><td class=rowhead width=1%><nobr>等级</nobr></td><td class=rowfollow align=left><img alt="Crazy User" title="Crazy User" src=pic/crazy.gif> </td></tr>
<tr><td class=rowhead width=1%><nobr>种子评论</nobr></td><td class=rowfollow align=left>0</td></tr>
<tr><td class=rowhead width=1%><nobr>论坛帖子</nobr></td><td class=rowfollow align=left>0</td></tr>
<tr><td class=rowhead style='text-align:right;'><b><nobr>魔力值</nobr></b></td><td class=rowfollow align=left>12345.6 </tr>
<tr id="TdTemp"><td class=rowhead align=right><b><nobr>Torrents details</nobr></b></td><td class=rowfollow align=left>loading</tr><script>
function tdshow(id)
{
jQuery.get("viewtorrentsdetail.php?",{id:id}, function(data){
 jQuery("#TdTemp").replaceWith(data); ;
},"html");
}
tdshow(20001);
</script>
</table>
</td></tr></table>`)

// 魔力值页（mybonus.php）：开头是兑换表，后面的说明里有「你当前每小时能获取……个魔力值」；获取方式里没有签到
var sjtuBonusFixture = sjtuPage("魔力值", `<table align=center width=940 border="1" cellspacing="0" cellpadding="3">
<tr><td class=colhead colspan=4 align=center><font class=big>葡萄魔力值系统</font></td></tr>
<tr><td class=text align=center colspan=4>用你的魔力值（当前12,345.6）换东东！<br><b>如果按钮不可点，则你的魔力值不足以交换该项。</b>
<tr><td class=colhead align=center><nobr>项目</nobr></td><td class=colhead align=left>简介</td><td class=colhead align=center>价格</td><td class=colhead align=center>交换</td></tr><form action=mybonus.php?action=exchange method=post onSubmit='javascript:disBtns();'>
<tr><td class=rowhead_center><b>1</b></td><td  class=rowfollow align='left'><h1>1.0 GB上传量</h1>如果有足够的魔力值，你可以用它来换取上传量。交易完成后，你的魔力值会减少，上传量则会增加。</td><td  class=rowfollow align='center'>248</td><input type="hidden" name="option" value="1">
<input type="hidden" name="art" value="traffic">
<td class=rowfollow align=center><input class=btn type=submit name=submit value="交换"></td></tr></form><form action=mybonus.php?action=exchange method=post onSubmit='javascript:disBtns();'>
<tr><td class=rowhead_center><b>6</b></td><td  class=rowfollow align='left'><h1>贵宾待遇</h1>如果有足够的魔力值，你可以用它来换取一个月的贵宾待遇。交易完成后，你的魔力值会减少，同时你的等级将变为贵宾。</td><td  class=rowfollow align='center'>50000</td><input type="hidden" name="option" value="6">
<input type="hidden" name="art" value="class">
<td class=rowfollow align=center><input class=btn type=submit name=submit onclick="javascript:return confirm('Are you sure?');" value="交换"></td></tr></form></table><br>
<table width=940 cellpadding="3">
<tr><td class=colhead align="center"><font class="big">魔力值到底是什么玩意儿，我怎样才能得到它？</font></td></tr>
<tr><td class=text align = left>
<h1>做种每小时将得到如下的魔力值</h1><ul><li>0.5个魔力值 * <i>你的做种数</i> (做种数最多计30个)</li><li>每小时获得的魔力值点数由下面的公式给出<br>式中<ul><li><b>B0</b>为参数，代表用户1小时获得魔力值的上限。<b>B0</b> = 100</li><li><b>L</b>为参数。<b>L</b> = 450</li></ul></li></ul><div align="center">你当前每小时能获取15.06个魔力值 (A = 230.5)</div>
<h1>其他获取方式</h1><ul><li>上传一个字幕 = 30个魔力值</li><li>发布新主题 = 1个魔力值</li><li>回复帖子 = 0.5个魔力值</li><li>收到感谢 = 0.5个魔力值</li></ul>
</td></tr></table>`)

// viewpeerstatus.php 的回包（用户栏的脚本把它填进 li#peersStatus）：一段 li，不是整页；可连接那一项的标签站点没写对
const sjtuPeerStatusFixture = `<li><span>
<font class='color_active'>当前活动：</font>
<img alt="Torrents seeding"
	title="当前做种"
	src="pic/trans.gif" class="arrowup">37<img alt="Torrents leeching"
	title=当前下载	src="pic/trans.gif" class="arrowdown">2</span></li>
<li>
<span>
<font class='color_connectable'>可连接：</font>未知</li>
</span>
<li><span><font class = 'color_slots'>连接数：</font><span class=smallfont>无限制</span></font></span>
</li>
`

// Cookie 失效时首页跳到的登录页（样本：index.php 跳到 login.php，状态 200）
const sjtuLoginFixture = `<!DOCTYPE html>
<html lang="zh-CN">
<head>
<meta http-equiv="content-type" content="text/html; charset=UTF-8" />
<title>葡萄 :: 登录</title>
</head>
<body>
<!-- login form -->
<form method="post" action="takelogin.php">
	<span class="logintext">
		用户名:		<input type="text" name="username" />
		密码:		<input type="password" name="password"/>
					<input name='checkcode' type='hidden' value='XxXx' />
				<input type="submit" value="登录" />&nbsp;<a href="signup.php">注册</a>&nbsp;
	</span>
	<input class="checkbox" type="checkbox" name="logout" value="yes" /> 15分钟不活动后自动登出</form>
</body></html>`

// 一个最小的种子文件（bencode 字典）；tracker 的主机名是样本里的 tracker.sjtu.edu.cn
const sjtuTorrentFile = "d8:announce40:https://tracker.sjtu.edu.cn/announce.php4:infod6:lengthi1e4:name4:demo12:piece lengthi16384e6:pieces20:aaaaaaaaaaaaaaaaaaaaee"

func getSJTUDef(t *testing.T) *v2.SiteDefinition {
	t.Helper()
	def, ok := v2.GetDefinitionRegistry().Get("sjtu")
	require.True(t, ok, "sjtu definition not found")
	return def
}

// sjtuServer 回固定的页面，记下每个地址收到的查询串与 Cookie。
type sjtuServer struct {
	*httptest.Server
	mu      sync.Mutex
	queries map[string][]string
	cookies map[string]string
}

func newSJTUServer(t *testing.T, pages map[string]string) *sjtuServer {
	t.Helper()
	ss := &sjtuServer{queries: map[string][]string{}, cookies: map[string]string{}}
	mux := http.NewServeMux()
	for path, body := range pages {
		mux.HandleFunc(path, func(w http.ResponseWriter, r *http.Request) {
			ss.mu.Lock()
			ss.queries[r.URL.Path] = append(ss.queries[r.URL.Path], r.URL.RawQuery)
			ss.cookies[r.URL.Path] = r.Header.Get("Cookie")
			ss.mu.Unlock()
			if strings.HasPrefix(body, "d8:") {
				w.Header().Set("Content-Type", "application/x-bittorrent")
			} else {
				w.Header().Set("Content-Type", "text/html; charset=UTF-8")
			}
			_, _ = w.Write([]byte(body))
		})
	}
	ss.Server = httptest.NewServer(mux)
	t.Cleanup(ss.Close)
	return ss
}

func (ss *sjtuServer) query(path string) []string {
	ss.mu.Lock()
	defer ss.mu.Unlock()
	return append([]string(nil), ss.queries[path]...)
}

// site 是和生产上一样由 SiteFactory 建的站点实例（定义里的选择器并进默认值），只是地址换成测试服务器
func (ss *sjtuServer) site(t *testing.T) *v2.BaseSite[v2.NexusPHPRequest, v2.NexusPHPResponse] {
	t.Helper()
	site, err := v2.NewSiteFactory(nil).CreateSite(v2.SiteConfig{
		ID: "sjtu", BaseURL: ss.URL, Options: json.RawMessage(`{"cookie":"c_secure_uid=demo; c_secure_pass=demo"}`), RateLimit: 100, RateBurst: 10,
	})
	require.NoError(t, err)
	base, ok := site.(*v2.BaseSite[v2.NexusPHPRequest, v2.NexusPHPResponse])
	require.True(t, ok)
	return base
}

func (ss *sjtuServer) driver(t *testing.T) *v2.NexusPHPDriver {
	t.Helper()
	d, ok := ss.site(t).GetDriver().(*v2.NexusPHPDriver)
	require.True(t, ok)
	return d
}

func testSJTUSearch(t *testing.T) {
	ss := newSJTUServer(t, map[string]string{"/torrents.php": sjtuSearchFixture})

	items, err := ss.site(t).Search(context.Background(), v2.SearchQuery{Keyword: "Demo"})
	require.NoError(t, err)
	require.Len(t, items, 5, "表头不算种子")

	q, err := url.ParseQuery(ss.query("/torrents.php")[0])
	require.NoError(t, err)
	assert.Equal(t, "Demo", q.Get("search"))

	gib, mib := float64(1<<30), float64(1<<20)
	now := time.Date(2026, 11, 26, 2, 40, 0, 0, time.UTC)

	thirty := items[0]
	assert.Equal(t, "300101", thirty.ID)
	assert.Equal(t, sjtuTitle1, thirty.Title, "列表上截短的标题按链接的 title 取完整的")
	assert.Equal(t, "2026 示例运动会 羽毛球女团半决赛 甲队-乙队 CCTV5", thirty.Subtitle)
	assert.Equal(t, v2.DiscountPercent30, thirty.DiscountLevel, "行的底色 d30down_bg 是 30% 下载")
	assert.True(t, thirty.DiscountEndTime.IsZero(), "站点不写促销的结束时间")
	assert.Equal(t, int64(13.33*gib), thirty.SizeBytes, "大小是「13.33<br/>GB」")
	assert.Equal(t, 12, thirty.Seeders, "做种数在 <b><a><font> 里")
	assert.Equal(t, 0, thirty.Leechers)
	assert.Equal(t, 84, thirty.Snatched)
	assert.Equal(t, "体育", thirty.Category)
	// 发布时间取 span 的 title；与别的 NexusPHP 站一样按 UTC 记
	assert.Equal(t, time.Date(2026, 9, 24, 17, 20, 36, 0, time.UTC).Unix(), thirty.UploadedAt)
	assert.Equal(t, ss.URL+"/details.php?id=300101&hit=1&hitfrom=sticky", thirty.URL)
	assert.Equal(t, "/api/site/sjtu/torrent/300101/download", thirty.DownloadURL)

	free := items[1]
	assert.Equal(t, "300102", free.ID)
	assert.Equal(t, sjtuTitle2, free.Title, "没截短的标题照旧，评论数的 details.php 链接不算标题")
	assert.Equal(t, v2.DiscountFree, free.DiscountLevel, "行的底色 free_bg 是免费")
	assert.Equal(t, v2.FreeUnknown, free.Promotion(now).Validity, "免费没有结束时间：结束时间按未知算，不当成长期免费")
	assert.Equal(t, 114, free.Seeders)
	assert.Equal(t, 393, free.Snatched)
	assert.Equal(t, "其他", free.Category)

	hot := items[2]
	assert.Equal(t, "300103", hot.ID)
	assert.Equal(t, sjtuTitle3, hot.Title, "「[热门]」不拼进标题")
	assert.Equal(t, "示例 *内封命名章节|繁简英日等字幕* *Dolby Vision+Dolby Atmos*", hot.Subtitle)
	assert.Equal(t, v2.DiscountPercent30, hot.DiscountLevel)
	assert.Equal(t, int64(20.25*gib), hot.SizeBytes)
	assert.Equal(t, time.Date(2021, 2, 8, 13, 12, 52, 0, time.UTC).Unix(), hot.UploadedAt)

	fresh := items[3]
	assert.Equal(t, "300104", fresh.ID)
	assert.Equal(t, sjtuTitle4, fresh.Title, "「(新)」不拼进标题")
	assert.Equal(t, "示例金曲专辑+    *1080p MV*", fresh.Subtitle)
	assert.Equal(t, v2.DiscountNone, fresh.DiscountLevel, "没有底色的行没有优惠")
	assert.Equal(t, 1, fresh.Seeders)
	assert.Equal(t, 1, fresh.Leechers, "下载数在 <b><a> 里")
	assert.Equal(t, 0, fresh.Snatched, "完成数是裸文字 0")
	assert.Equal(t, "Music Videos", fresh.Category)

	drama := items[4]
	assert.Equal(t, "300105", drama.ID)
	assert.Equal(t, sjtuTitle5, drama.Title, "标题里的两个空格原样保留")
	assert.Equal(t, `示例剧/Demo Echoes 第08集 |国语/简繁字幕 | Tom & Jerry "特别篇"`, drama.Subtitle, "副标题里的实体要还原")
	assert.Equal(t, int64(182.62*mib), drama.SizeBytes, "大小是 MB")
	assert.Equal(t, v2.DiscountNone, drama.DiscountLevel)

	for _, it := range items {
		assert.False(t, it.HasHR, "%s：站点没有 H&R 标记", it.ID)
		assert.Empty(t, it.DiscountErr, it.ID)
		assert.Equal(t, "sjtu", it.SourceSite, it.ID)
	}

	// 免费列表：spstate=2（站点的「显示促销种子？」里「免费」是 2，样本 torrents.php?spstate=2 的行都是 free_bg）
	free2 := newSJTUServer(t, map[string]string{"/torrents.php": sjtuSearchFixture})
	_, err = free2.site(t).Search(context.Background(), v2.SearchQuery{FreeOnly: true})
	require.NoError(t, err)
	q2, err := url.ParseQuery(free2.query("/torrents.php")[0])
	require.NoError(t, err)
	assert.Equal(t, "2", q2.Get("spstate"))
}

// 用户把「促销种子显示方式」改成别的、或者遇到样本里没有的促销：底色与文字的六种类名都要认对。
// 这一页是照列表的写法拼的（样本里只有 free_bg、d30down_bg 两种底色，文字显示的写法照详情页 h1 的 [30%]），类名来自列表底部的图例。
func TestSJTU_SearchPromotionClasses(t *testing.T) {
	cases := []struct {
		class string
		want  v2.DiscountLevel
	}{
		{"free", v2.DiscountFree},
		{"twoup", v2.Discount2xUp},
		{"twoupfree", v2.Discount2xFree},
		{"halfdown", v2.DiscountPercent50},
		{"d30down", v2.DiscountPercent30},
		{"d70down", v2.DiscountPercent70},
	}
	var rows strings.Builder
	for i, c := range cases {
		bg := strconv.Itoa(400100 + i)
		word := strconv.Itoa(400200 + i)
		rows.WriteString(sjtuRow("class='"+c.class+"_bg'", false, bg, "401", "华语电影", "movies_chinese.png", "Demo "+bg, "Demo "+bg, "",
			"示例", "0", "2026-11-25 10:00:00", "1天", "1.00<br/>GB", "1", "0", "0"))
		rows.WriteString(sjtuRow("", false, word, "401", "华语电影", "movies_chinese.png", "Demo "+word, "Demo "+word,
			" <b>[<font class='"+c.class+"'>示例</font>]</b>", "示例", "0", "2026-11-25 10:00:00", "1天", "1.00<br/>GB", "1", "0", "0"))
	}
	page := sjtuPage("种子", sjtuTorrentsHeader+rows.String()+`</table>`+sjtuPromotionLegend)
	ss := newSJTUServer(t, map[string]string{"/torrents.php": page})

	items, err := ss.site(t).Search(context.Background(), v2.SearchQuery{})
	require.NoError(t, err)
	require.Len(t, items, 2*len(cases), "图例在列表外面，不算种子")
	for i, c := range cases {
		assert.Equal(t, c.want, items[2*i].DiscountLevel, "底色 %s_bg", c.class)
		assert.Equal(t, c.want, items[2*i+1].DiscountLevel, "文字 font.%s", c.class)
	}
}

// 搜不到东西：样本里没有这样的页面。照登录以后的页面（有用户栏）、没有种子列表来测：列表是空的，不报错；
// 回登录页时报 Cookie 失效，不当成空列表
func TestSJTU_SearchEmptyAndLoginPage(t *testing.T) {
	ss := newSJTUServer(t, map[string]string{"/torrents.php": sjtuPage("种子", `<p align="center">没有种子</p>`)})
	items, err := ss.site(t).Search(context.Background(), v2.SearchQuery{Keyword: "nothing"})
	require.NoError(t, err)
	assert.Empty(t, items)

	login := newSJTUServer(t, map[string]string{"/torrents.php": sjtuLoginFixture})
	_, err = login.site(t).Search(context.Background(), v2.SearchQuery{Keyword: "Demo"})
	require.Error(t, err)
	assert.ErrorIs(t, err, v2.ErrSessionExpired)
}

func testSJTUDetail(t *testing.T) {
	def := getSJTUDef(t)
	parser := v2.NewNexusPHPParserFromDefinition(def)

	info := parser.ParseAll(FixtureDoc(t, "sjtu_detail", sjtuDetailFixture).Selection)
	assert.Equal(t, "300101", info.TorrentID)
	assert.Equal(t, sjtuTitle1, info.Title)
	assert.Equal(t, v2.DiscountPercent30, info.DiscountLevel, "h1 里的 <font class='d30down'>30%</font>")
	assert.True(t, info.DiscountEnd.IsZero(), "站点不写促销的结束时间")
	assert.Empty(t, info.DiscountErr)
	assert.InDelta(t, 13.33*1024, info.SizeMB, 0.01, "「大小：13.33 GB」")
	assert.False(t, info.HasHR)
	assert.Empty(t, info.IMDbID)
	assert.Empty(t, info.DoubanID)

	// 没有优惠的种子：h1 后面没有促销（样本里没有这样的详情页，按样本去掉 [30%]）
	plain := parser.ParseAll(FixtureDoc(t, "sjtu_detail_plain", sjtuDetailPage("")).Selection)
	assert.Equal(t, v2.DiscountNone, plain.DiscountLevel)
	assert.Equal(t, sjtuTitle1, plain.Title)

	// RSS 取详情：GUID 是种子的 hash，link 是详情页，按 link 里的 id 取一次详情页
	ss := newSJTUServer(t, map[string]string{"/details.php": sjtuDetailFixture})
	item, err := ss.site(t).GetDetailFetcher().GetTorrentDetail(context.Background(),
		"0123456789abcdef0123456789abcdef01234567", "https://pt.sjtu.edu.cn/details.php?id=300101", "")
	require.NoError(t, err)
	assert.Equal(t, "300101", item.ID)
	assert.Equal(t, sjtuTitle1, item.Title)
	assert.Equal(t, v2.DiscountPercent30, item.DiscountLevel)
	assert.InDelta(t, 13.33*float64(1<<30), float64(item.SizeBytes), 1)
	assert.False(t, item.HasHR)
	queries := ss.query("/details.php")
	require.Len(t, queries, 1)
	q, err := url.ParseQuery(queries[0])
	require.NoError(t, err)
	assert.Equal(t, url.Values{"id": {"300101"}, "hit": {"1"}}, q)
}

// 详情页 h1 的六种促销文字：类名与列表的图例一样（样本里只有 d30down）
func TestSJTU_DetailPromotionClasses(t *testing.T) {
	parser := v2.NewNexusPHPParserFromDefinition(getSJTUDef(t))
	cases := map[string]v2.DiscountLevel{
		"free":      v2.DiscountFree,
		"twoup":     v2.Discount2xUp,
		"twoupfree": v2.Discount2xFree,
		"halfdown":  v2.DiscountPercent50,
		"d30down":   v2.DiscountPercent30,
		"d70down":   v2.DiscountPercent70,
	}
	for class, want := range cases {
		page := sjtuDetailPage(`<b>[<font class='` + class + `'>示例</font>]</b>`)
		info := parser.ParseAll(FixtureDoc(t, "sjtu_detail_"+class, page).Selection)
		assert.Equal(t, want, info.DiscountLevel, class)
		assert.Equal(t, sjtuTitle1, info.Title, class)
	}
}

func testSJTUUserInfo(t *testing.T) {
	def := getSJTUDef(t)
	driver := newTestNexusPHPDriver(def)
	cst := time.FixedZone("CST", 8*3600)
	gib, tib := float64(1<<30), float64(1<<40)

	pages := []struct {
		name    string
		fixture string
		want    map[string]string
	}{
		{"index", sjtuIndexFixture, map[string]string{
			"id":   "20001",
			"name": "demo",
		}},
		{"userdetails", sjtuUserdetailsFixture, map[string]string{
			"uploaded":     strconv.FormatInt(int64(1.234*tib), 10),  // 1.234 TB
			"downloaded":   strconv.FormatInt(int64(456.78*gib), 10), // 456.78 GB
			"ratio":        "2.766",
			"levelName":    "Crazy User",
			"bonus":        "12345.6", // 「魔力值」一格，不是用户栏只到整数的 12345
			"joinTime":     strconv.FormatInt(time.Date(2021, 4, 12, 20, 15, 33, 0, cst).Unix(), 10),
			"lastAccessAt": strconv.FormatInt(time.Date(2026, 11, 25, 22, 40, 12, 0, cst).Unix(), 10),
		}},
		{"mybonus", sjtuBonusFixture, map[string]string{
			"bonusPerHour": "15.06",
		}},
		{"viewpeerstatus", sjtuPeerStatusFixture, map[string]string{
			"seeding":  "37",
			"leeching": "2",
		}},
	}
	for _, page := range pages {
		t.Run(page.name, func(t *testing.T) {
			doc := FixtureDoc(t, "sjtu_"+page.name, page.fixture)
			for field, want := range page.want {
				sel, ok := def.UserInfo.Selectors[field]
				require.True(t, ok, "selector %q missing", field)
				assert.Equal(t, want, driver.ExtractFieldValuePublic(doc, sel), "field %q", field)
			}
		})
	}

	// 首页用户栏里 img.arrowup 后面跟的是上传量：做种数只认 viewpeerstatus.php 的「当前活动」，在首页上取不到
	index := FixtureDoc(t, "sjtu_index", sjtuIndexFixture)
	assert.Empty(t, driver.ExtractFieldValuePublic(index, def.UserInfo.Selectors["seeding"]))
}

// 走 GetUserInfo 全流程：首页取 ID 与用户名，个人页按 ID 取流量、等级、魔力值与时间，魔力值页取时魔，viewpeerstatus.php 取做种、
// 下载数。站点没有 getusertorrentlistajax.php（采集时 404，测试服务器也没有），做种体积不取、也不算失败。
func TestSJTU_GetUserInfo(t *testing.T) {
	def := getSJTUDef(t)
	ss := newSJTUServer(t, map[string]string{
		"/index.php":          sjtuIndexFixture,
		"/userdetails.php":    sjtuUserdetailsFixture,
		"/mybonus.php":        sjtuBonusFixture,
		"/viewpeerstatus.php": sjtuPeerStatusFixture,
	})

	info, err := ss.site(t).GetUserInfo(context.Background())
	require.NoError(t, err)

	assert.Equal(t, []string{"id=20001"}, ss.query("/userdetails.php"))
	assert.Equal(t, []string{""}, ss.query("/mybonus.php"))
	assert.Equal(t, []string{""}, ss.query("/viewpeerstatus.php"))
	ss.mu.Lock()
	assert.Equal(t, "c_secure_uid=demo; c_secure_pass=demo", ss.cookies["/userdetails.php"])
	ss.mu.Unlock()

	cst := time.FixedZone("CST", 8*3600)
	gib, tib := float64(1<<30), float64(1<<40)
	assert.Equal(t, "20001", info.UserID)
	assert.Equal(t, "demo", info.Username)
	assert.Equal(t, int64(1.234*tib), info.Uploaded)
	assert.Equal(t, int64(456.78*gib), info.Downloaded)
	assert.InDelta(t, 2.766, info.Ratio, 1e-9)
	assert.InDelta(t, 12345.6, info.Bonus, 1e-6)
	assert.InDelta(t, 15.06, info.BonusPerHour, 1e-9)
	assert.Equal(t, "Crazy User", info.LevelName)
	assert.Equal(t, 37, info.Seeding)
	assert.Equal(t, 2, info.Leeching)
	assert.Equal(t, time.Date(2021, 4, 12, 20, 15, 33, 0, cst).Unix(), info.JoinDate)
	assert.Equal(t, time.Date(2026, 11, 25, 22, 40, 12, 0, cst).Unix(), info.LastAccess)
	assert.Zero(t, info.SeederSize, "做种体积不取")
	assert.Zero(t, info.TrueUploaded, "站点没有实际上传量")
	assert.Zero(t, info.HnRUnsatisfied)

	// 保号探测：NexusPHP 的分类按个人页「最近动向」记最近访问，不用探测时间兜底
	clock := sitelogin.NewFakeClock(time.Date(2026, 11, 26, 0, 0, 0, 0, time.UTC))
	probe := sitelogin.ClassifyUserInfo(def, info, nil, clock)
	require.Equal(t, sitelogin.OK, probe.Status, probe.Diagnostic)
	require.NotNil(t, probe.LastAccessAt)
	assert.Equal(t, time.Date(2026, 11, 25, 22, 40, 12, 0, cst).Unix(), probe.LastAccessAt.Unix())
}

// Cookie 失效：首页跳到登录页（表单提交到 takelogin.php），报会话过期，不当成取到了空的用户信息
func TestSJTU_GetUserInfoLoginPage(t *testing.T) {
	ss := newSJTUServer(t, map[string]string{
		"/index.php":          sjtuLoginFixture,
		"/mybonus.php":        sjtuLoginFixture,
		"/viewpeerstatus.php": sjtuLoginFixture,
	})

	_, err := ss.driver(t).GetUserInfo(context.Background())
	require.Error(t, err)
	assert.ErrorIs(t, err, v2.ErrSessionExpired)
}

// 按编号下载：先取详情页，再按「下载」一行的 download.php?id= 带着 Cookie 下载；回的是网页时报错，不当成种子文件。
// 种子里 tracker 的主机 tracker.sjtu.edu.cn 认得出是葡萄的（做种容量与下载器助手按它归属种子）
func TestSJTU_Download(t *testing.T) {
	ss := newSJTUServer(t, map[string]string{
		"/details.php":  sjtuDetailFixture,
		"/download.php": sjtuTorrentFile,
	})

	data, err := ss.site(t).Download(context.Background(), "300101")
	require.NoError(t, err)
	assert.Equal(t, sjtuTorrentFile, string(data))
	parsed, err := v2.ParseTorrent(data)
	require.NoError(t, err, "下到的要是能解析的种子文件")
	assert.Equal(t, "demo", parsed.Name)
	owner, ok := v2.NewTrackerResolver().Resolve(parsed.Announce)
	assert.True(t, ok)
	assert.Equal(t, "sjtu", owner)

	assert.Equal(t, []string{"id=300101"}, ss.query("/download.php"))
	ss.mu.Lock()
	assert.Equal(t, "c_secure_uid=demo; c_secure_pass=demo", ss.cookies["/download.php"])
	ss.mu.Unlock()

	bad := newSJTUServer(t, map[string]string{
		"/details.php":  sjtuDetailFixture,
		"/download.php": sjtuLoginFixture,
	})
	_, err = bad.site(t).Download(context.Background(), "300101")
	require.Error(t, err)
	assert.ErrorIs(t, err, v2.ErrNotTorrentFile)
}

// 签到：页面上没有签到入口，定义标为不支持；站点实例也报不支持，签到不发请求（也不去试 attendance.php）
func TestSJTU_AttendanceUnsupported(t *testing.T) {
	def := getSJTUDef(t)
	ok, reason := v2.AttendanceSupport(def)
	assert.False(t, ok)
	assert.Contains(t, reason, "签到入口")

	ss := newSJTUServer(t, map[string]string{"/attendance.php": "<html><body>签到成功</body></html>"})
	site := ss.site(t)
	assert.False(t, site.SupportsAttendance())
	_, err := site.Attend(context.Background())
	require.Error(t, err)
	assert.ErrorIs(t, err, v2.ErrAttendanceUnsupported)
	assert.Empty(t, ss.query("/attendance.php"), "不支持时不发签到请求")
}

// 没有 H&R：不开整站 H&R，定义算不出做种要求；列表、详情页没有 H&R 标记（见上面的测试）
func TestSJTU_NoHR(t *testing.T) {
	def := getSJTUDef(t)
	assert.False(t, def.HREnabled)
	assert.False(t, def.HasHRSeedTimeRule())
	assert.Zero(t, def.CalcHRSeedTimeH(50*1024*1024*1024))
}

// 等级：个人页「等级」是英文名；升级要同时满足注册周数、下载量与分享率
func TestSJTU_LevelRequirements(t *testing.T) {
	reqs := getSJTUDef(t).LevelRequirements
	require.NotEmpty(t, reqs)

	assert.Equal(t, 1, v2.GuessUserLevelID(&v2.UserInfo{LevelName: "User"}, reqs))
	assert.Equal(t, 4, v2.GuessUserLevelID(&v2.UserInfo{LevelName: "Crazy User"}, reqs))
	assert.Equal(t, 9, v2.GuessUserLevelID(&v2.UserInfo{LevelName: "Nexus Master"}, reqs))
	assert.Equal(t, v2.MinVipLevelID, v2.GuessUserLevelID(&v2.UserInfo{LevelName: "贵宾"}, reqs))
	assert.Equal(t, v2.MinManagerLevelID+5, v2.GuessUserLevelID(&v2.UserInfo{LevelName: "Moderator"}, reqs), "总版主不能认成论坛版主 Forummod")

	// 注册 30 周、下载 400 GB、分享率 2.8：够 Crazy User，不够 Insane User（还差 100 GB；周数与分享率已经够了）
	gib := int64(1 << 30)
	info := &v2.UserInfo{
		LevelName: "Crazy User", JoinDate: time.Now().Add(-30 * 7 * 24 * time.Hour).Unix(),
		Downloaded: 400 * gib, Uploaded: 1120 * gib, Ratio: 2.8,
	}
	progress := v2.CalculateSiteLevelProgress(info, reqs)
	require.NotNil(t, progress)
	require.NotNil(t, progress.NextLevel)
	assert.Equal(t, "Insane User", progress.NextLevel.Name)
	assert.Equal(t, "P25W", progress.NextLevel.Interval)
	assert.Equal(t, "500GB", progress.NextLevel.Downloaded)
	assert.InDelta(t, 2.55, progress.NextLevel.Ratio, 1e-9)
	assert.Equal(t, 100*gib, progress.UnmetRequirements["downloaded"])
	assert.NotContains(t, progress.UnmetRequirements, "ratio")
	assert.NotContains(t, progress.UnmetRequirements, "interval")
}

func TestSJTU_Fixtures_NoSecrets(t *testing.T) {
	fixtures := map[string]string{
		"search":         sjtuSearchFixture,
		"detail":         sjtuDetailFixture,
		"index":          sjtuIndexFixture,
		"userdetails":    sjtuUserdetailsFixture,
		"bonus":          sjtuBonusFixture,
		"viewpeerstatus": sjtuPeerStatusFixture,
		"login":          sjtuLoginFixture,
		"torrent":        sjtuTorrentFile,
	}
	for name, data := range fixtures {
		t.Run(name, func(t *testing.T) {
			RequireNoSecrets(t, name, data)
		})
	}
}
