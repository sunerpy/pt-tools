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
		SiteID:   "ptsbao",
		Search:   testPtsbaoSearch,
		Detail:   testPtsbaoDetail,
		UserInfo: testPtsbaoUserInfo,
	})
}

// 下面的页面按 issue #995 报告人 2026-12-03 用扩展采集的烧包页面（简体界面）手写：结构照搬，用户名、用户 ID、邀请链接、
// 统计数、种子标题、副标题、编号与海报地址都换成了示例值，邮箱、IP、客户端列表、群聊与公告没有带上。

// ptsbaoInfoBlock 是每一页顶部的 table#info_block：用户链接是绝对地址，类名随等级变（PowerUser_Name……）；
// 「[签到得魔力]」是当天未签到时的入口；页头没有 H&R 计数。
const ptsbaoInfoBlock = `<table id="info_block" cellpadding="4" cellspacing="0" border="0" width="100%"><tr>
	<td><table width="100%" cellspacing="0" cellpadding="0" border="0"><tr>
		<td class="bottom" align="left">
 <span class="medium">
                欢迎回来, <span class="nowrap"><a  href="https://ptsbao.club/userdetails.php?id=90001" class='PowerUser_Name'><b>fixture_user</b></a></span>                [<a href="logout.php">退出</a>]
                [<a href="usercp.php">控制面板</a>]
                                                                [<a href="torrents.php?inclbookmarked=1&amp;allsec=1&amp;incldead=0">收藏</a>]
                <font class = 'color_bonus'>魔力值 </font>[<a href="mybonus.php">使用</a>]: 12,345.6                 <a href="attendance.php" class="faqlink">[签到得魔力]</a>                <a href="medal.php">[勋章]</a>
                <a href="giftmanager.php">[<font style="color: #EE0000; font-weight: bold;">红包</font>]</a>
                <a href="task.php">[任务]</a>
                <font class = 'color_invite'>邀请 </font>[<a href="invite.php?id=90001">发送</a>]: 0(0)                                <br />
	            <font class="color_ratio">分享率:</font> 3.364                <font class='color_uploaded'>上传量:</font> 1.250 TB                <font class='color_downloaded'> 下载量:</font> 380.50 GB                <font class='color_active'>当前活动:</font> <img class="arrowup" alt="Torrents seeding" title="当前做种" src="pic/trans.gif" />23  <img class="arrowdown" alt="Torrents leeching" title="当前下载" src="pic/trans.gif" />2&nbsp;&nbsp;
                <font class='color_connectable'>可连接:</font><b><font color="green">是</font></b> <font class='color_slots'>连接数：</font>无限制                                            </span>
        </td>
                	<td class="bottom" align="right"><span class="medium">
 <a href="friends.php"><img class="buddylist" alt="Buddylist" title="社交名单" src="pic/trans.gif" /></a> <a href="getrss.php"><img class="rss" alt="RSS" title="获取RSS" src="pic/trans.gif" /></a><br/><a href="messages.php"><img class="inbox" src="pic/trans.gif" alt="inbox" title="收件箱&nbsp;(无新短讯)" /></a> 1 (0 新)  <a href="messages.php?action=viewmailbox&amp;box=-1"><img class="sentbox" alt="sentbox" title="发件箱" src="pic/trans.gif" /></a> 0
	</span></td>
	</tr></table></td>
</tr></table>`

// ptsbaoPage 是登录以后的一页：页头、导航、用户栏，正文 body，页脚
func ptsbaoPage(title, body string) string {
	return `<!DOCTYPE html PUBLIC "-//W3C//DTD XHTML 1.0 Transitional//EN" "http://www.w3.org/TR/xhtml1/DTD/xhtml1-transitional.dtd">
<html xmlns="http://www.w3.org/1999/xhtml">
<head>
<meta http-equiv="Content-Type" content="text/html; charset=utf-8" />
<meta name="generator" content="NexusPHP" />
<title>烧包 :: ` + title + ` - Powered by NexusPHP</title>
<link rel="shortcut icon" href="favicon.ico" type="image/x-icon" />
<link rel="alternate" type="application/rss+xml" title="Latest Torrents" href="torrentrss.php" />
</head>
<body>
<table class="head" cellspacing="0" cellpadding="0" align="center" style="width: 1228.66px">
	<tr>
		<td class="clear">
			<div class="logo">烧包</div>
			<div class="slogan">烧包</div>
		</td>
	</tr>
</table>

<table class="mainouter" width="1200" cellspacing="0" cellpadding="5" align="center">
	<tr><td id="nav_block" class="text" align="center">
<table class="main" width="1200" border="0" cellspacing="0" cellpadding="0"><tr><td class="embedded" ><div id="nav"><ul id="mainmenu" class="menu"><li class="selected"><a href="index.php">&nbsp;首&nbsp;&nbsp;页&nbsp;</a></li><li><a href="forums.php">&nbsp;论&nbsp;&nbsp;坛&nbsp;</a></li><li><a href="torrents.php" rel='sub-menu'>&nbsp;种&nbsp;&nbsp;子&nbsp;</a></li><li><a href="rules.php">&nbsp;规&nbsp;&nbsp;则&nbsp;</a></li><li><a href="faq.php">&nbsp;常见问题&nbsp;</a></li></ul></div></td></tr></table>

` + ptsbaoInfoBlock + `
</td></tr>
<tr><td id="outer" align="center" class="outer" style="padding-top: 20px; padding-bottom: 20px">
` + body + `
</td></tr></table><div id="footer"><div style="margin-top: 10px; margin-bottom: 30px;" align="center"> (c)  <a href="https://ptsbao.club" target="_self">烧包</a> 2019-2026 Powered by <a href="aboutnexus.php">NexusPHP</a><br /><br /></div>
</div></body></html>`
}

// ptsbaoTorrentsHeader 是种子列表的表头：类型 | 标题 | 评论数 | 存活时间 | 大小 | 种子数 | 下载数 | 完成数 | 发布者
const ptsbaoTorrentsHeader = `<table class="torrents" cellspacing="0" cellpadding="5" width="100%">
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

// ptsbaoSearchBox 是列表上面的搜索框：「显示促销种子？」spstate 的选项（免费是 2）
const ptsbaoSearchBox = `<form method="get" name="searchbox" action="?">
<table border="1" class="searchbox" cellspacing="0" cellpadding="5" width="100%"><tr><td class="rowfollow" align="left">
<input id="searchinput" name="search" type="text" value="" autocomplete="off" style="width: 200px" />
<select class="med" name="spstate" style="width: 100px;"><option value="0">全部</option><option value="1">普通</option><option value="2">免费</option><option value="3">2X</option><option value="4">2X免费</option><option value="5">50%</option><option value="6">2X 50%</option><option value="7">30%</option></select>
</td><td class="rowfollow" align="center"><input type="submit" class="btn" value="给我搜" /></td></tr></table>
</form>
<p align="center"><font class="gray"><b title="Alt+Pageup">&lt;&lt;&nbsp;上一页</b></font>&nbsp;&nbsp;&nbsp;&nbsp;&nbsp;&nbsp;<a href="?inclbookmarked=0&amp;incldead=1&amp;spstate=0&amp;page=1"><b title="Alt+Pagedown">下一页&nbsp;&gt;&gt;</b></a></p>
`

const (
	ptsbaoTitle1 = "Demo.Farm.Story.2018.WEB-DL.1080p.H264.AAC-DEMO"
	ptsbaoTitle2 = "Demo.Hunters.S01.2022.Complete.WEB-DL.2160p.AVC.AAC.Mandarin-DEMO"
	ptsbaoTitle3 = "Demo Family 2026 S01 2160p 60fps WEB-DL HEVC 10bit DV AV3A5.1.4 4Audios-DEMO"
	ptsbaoTitle4 = "Demo Family 2026 S01 2160p 60fps WEB-DL HEVC 10bit HDR Vivid 4Audios-DEMO"
	ptsbaoTitle5 = "示例剧 (2026) 4K WEB-DL HDR [全34集][国语][简中硬字幕]"
	ptsbaoTitle6 = "Demo.Angel.1995.AI.1500p-DEMO"
	ptsbaoTitle7 = "Demo Feather 2017 Complete WEB-DL 1080p H264 PCM Mandarin-DEMO"
)

// ptsbaoBadge 是副标题前面的标签（首发、国语、中字、禁转……）
func ptsbaoBadge(color, text string) string {
	return `<span style="background-color:` + color + `;color:#ffffff;border-radius:0;font-size:12px;margin:0 4px 0 0;padding:1px 2px" title="">` + text + `</span>`
}

// ptsbaoRowSpec 是列表里的一行：rowStyle 是置顶行的底色（置顶促销 #FFF3CD、一级置顶 #89c9e6），lead 是标题前面的置顶标记，
// label 是标题后面的「[热门]」「(新)」，promo 是促销图标和剩余时间，subtitle 是 <br /> 之后的部分（可能带标签）。
type ptsbaoRowSpec struct {
	rowStyle, cat, catClass, catName, catImg string
	poster, lead, id, title, label, promo    string
	subtitle, comments, added, age, size     string
	seeders, leechers, snatched, uploader    string
}

func ptsbaoRow(r ptsbaoRowSpec) string {
	style := ""
	if r.rowStyle != "" {
		style = ` style="background-color: ` + r.rowStyle + `"`
	}
	return `<tr` + style + `>
<td class="rowfollow nowrap" valign="middle" style='padding: 0px'><a href="?cat=` + r.cat + `"><img class="` + r.catClass + `" src="pic/cattrans.gif" alt="` + r.catName + `" title="` + r.catName + `" style="background-image: url(pic/category/CHD/scenetorrents/chs/` + r.catImg + `);" /></a></td>
<td class="rowfollow" width="100%" align="left" style='padding: 0px'><table class="torrentname" width="100%"><tr` + style + `><td class="embedded" style="text-align: center;width: 46px;height: 46px"><img src="pic/misc/spinner.svg" data-src="` + r.poster + `" class="nexus-lazy-load" style="max-height: 46px;max-width: 46px" /></td><td class="embedded" style='padding-left: 5px'>` + r.lead + `<a title="` + r.title + `"  href="details.php?id=` + r.id + `&amp;hit=1"><b>` + r.title + `</b></a>` + r.label + r.promo + `<br />` + r.subtitle + `</td><td width="20" class="embedded" style="text-align: right;padding-right: 5px" valign="middle"><a href="download.php?id=` + r.id + `"><img class="download" src="pic/trans.gif" style='padding-bottom: 2px;' alt="download" title="下载本种" /></a><br /><a id="bookmark0"  href="javascript: bookmark(` + r.id + `,0);" ><img class="delbookmark" src="pic/trans.gif" alt="Unbookmarked" title="收藏" /></a></td>
</tr></table></td><td class="rowfollow">` + r.comments + `</td><td class="rowfollow nowrap"><span title="` + r.added + `">` + r.age + `</span></td><td class="rowfollow">` + r.size + `</td><td class="rowfollow" align="center">` + r.seeders + `</td>
<td class="rowfollow">` + r.leechers + `</td>
<td class="rowfollow">` + r.snatched + `</td>
<td class="rowfollow">` + r.uploader + `</td>
</tr>
`
}

// ptsbaoPromo 是促销图标：限时的图标带 onmouseover 提示（里面有结束时间），后面跟着看得见的「剩余时间」；
// 2X 免费、免费的剩余时间包在 <font color> 里，30%、2X 50% 的是裸文字。end 为空时是没写结束时间的促销。
func ptsbaoPromo(class, alt, title, fontClass, word, end, left string, fontWrap bool) string {
	if end == "" {
		return ` <img class="` + class + `" src="pic/trans.gif" alt="` + alt + `" title="` + title + `" />`
	}
	tip := ` onmouseover="domTT_activate(this, event, 'content', '&lt;b&gt;&lt;font class=&quot;` + fontClass + `&quot;&gt;` + word +
		`&lt;/font&gt;&lt;/b&gt;剩余时间：&lt;b&gt;&lt;span title=&quot;` + end + `&quot;&gt;` + left +
		`&lt;/span&gt;&lt;/b&gt;', 'trail', false, 'delay',500,'lifetime',3000,'fade','both','styleClass','niceTitle', 'fadeMax',87, 'maxWidth', 300);"`
	visible := `剩余时间：<span title="` + end + `">` + left + `</span>`
	if fontWrap {
		visible = `<font color='#00CC66'>` + visible + `</font>`
	}
	return ` <img class="` + class + `" src="pic/trans.gif" alt="` + alt + `" ` + tip + ` /> ` + visible
}

const (
	ptsbaoAnon = `<i>匿名</i>`
	// ptsbaoStickyPromotion 是「置顶促销」（用户花魔力把种子顶上去）的标记：一个带 title 的 span 套着图标，不是促销本身
	ptsbaoStickyPromotion = `&nbsp;<span title="置顶促销"><svg t="1654506315555" class="icon" viewBox="0 0 1024 1024" version="1.1" xmlns="http://www.w3.org/2000/svg" p-id="15064" width="16" height="16"><path d="M554.62 810.68h-85.31z" fill="#F6BB42" p-id="15065"></path></svg></span>&nbsp;`
	ptsbaoSticky          = `<img class="sticky" src="pic/trans.gif" alt="Sticky" title="一级置顶" />&nbsp;<img class="sticky" src="pic/trans.gif" alt="Sticky" title="一级置顶" />&nbsp;`
	ptsbaoHot             = ` <b>[<font class='hot'>热门</font>]</b>`
	ptsbaoNew             = `<b> (<font class='new'>新</font>)</b>`
	ptsbaoRecommended     = ` <b>[<font class='recommended'>推荐</font>]</b>`
)

func ptsbaoLink(id, anchor, text string) string {
	return `<b><a href="details.php?id=` + id + `&amp;hit=1&amp;dllist=1#` + anchor + `">` + text + `</a></b>`
}

// ptsbaoSearchRows 是列表的七行，按采集到的页面排：
//  1. 置顶促销（底色 #FFF3CD）、2X 免费、限时、「[热门]」，标题后面还有「[奖励魔力：100,000]」；做种数是 <span class="red">0</span>
//  2. 一级置顶（底色 #89c9e6）、免费、没写结束时间
//  3. 新种、免费、没写结束时间，副标题前有「首发」「国语」「中字」「HDR」标签
//  4. 新种、30%、限时（剩余时间是裸文字）
//  5. 新种、2X 50%、限时，发布者不匿名
//  6. 一级置顶、「[推荐]」、没有促销，体积是 MB，完成数带千分位
//  7. 一级置顶、新种、「[推荐]」、2X 免费、限时到 2027 年，体积是 TB，副标题前有「禁转」等标签，做种数套着 <font color>
var ptsbaoSearchRows = []ptsbaoRowSpec{
	{
		rowStyle: "#FFF3CD", cat: "401", catClass: "c_movies", catName: "电影", catImg: "movies_dvdr.png",
		lead: ptsbaoStickyPromotion, id: "300101", title: ptsbaoTitle1, label: ptsbaoHot,
		promo: ptsbaoPromo("pro_free2up", "2X Free", "", "twoupfree", "2X免费", "2026-12-04 09:13:48", "14时13分钟", true) +
			`&nbsp;<span style="font-weight: bold;color: orangered">[奖励魔力：100,000]</span>`,
		subtitle: "示例农场故事/Demo Farm Story 日语/中繁[硬]",
		comments: `<b><a href="details.php?id=300101&amp;hit=1&amp;cmtpage=1#startcomments" >6</a></b>`,
		added:    "2021-10-25 18:19:05", age: "5年<br />2月", size: "3.38<br />GB",
		seeders: `<span class="red">0</span>`, leechers: ptsbaoLink("300101", "leechers", "24"),
		snatched: `<a href="viewsnatches.php?id=300101"><b>126</b></a>`, uploader: ptsbaoAnon,
	},
	{
		rowStyle: "#89c9e6", cat: "402", catClass: "c_tvseries", catName: "剧集", catImg: "tvseries_xvid.png",
		lead: ptsbaoSticky, id: "300102", title: ptsbaoTitle2, label: ptsbaoHot,
		promo:    ptsbaoPromo("pro_free", "Free", "免费", "", "", "", "", false),
		subtitle: "示例猎人 第一季 全20集 国剧/悬疑/犯罪 高码 国语/中字（硬）| 主演：示例甲 示例乙",
		comments: `<b><a href="details.php?id=300102&amp;hit=1&amp;cmtpage=1#startcomments" >2</a></b>`,
		added:    "2025-05-09 11:44:26", age: "1年<br />7月", size: "384.42<br />GB",
		seeders: ptsbaoLink("300102", "seeders", "1"), leechers: ptsbaoLink("300102", "leechers", "1"),
		snatched: `<a href="viewsnatches.php?id=300102"><b>8</b></a>`, uploader: ptsbaoAnon,
	},
	{
		cat: "402", catClass: "c_tvseries", catName: "剧集", catImg: "tvseries_xvid.png",
		poster: "pic/fixture-poster-3.png", id: "300103", title: ptsbaoTitle3, label: ptsbaoNew,
		promo: ptsbaoPromo("pro_free", "Free", "免费", "", "", "", "", false),
		subtitle: ptsbaoBadge("#8F77B5", "首发") + ptsbaoBadge("#6a3906", "国语") + ptsbaoBadge("#006400", "中字") + ptsbaoBadge("#38b03f", "HDR") +
			"示例一家人 第25集【杜比视界 | 4K高帧率】【导演：示例 | 主演：示例甲 &amp; 示例乙】",
		comments: `<a href="comment.php?action=add&amp;pid=300103&amp;type=torrent" title="添加评论">0</a>`,
		added:    "2026-12-03 18:26:12", age: "34分钟", size: "3.20<br />GB",
		seeders: ptsbaoLink("300103", "seeders", "5"), leechers: ptsbaoLink("300103", "leechers", "3"),
		snatched: `<a href="viewsnatches.php?id=300103"><b>3</b></a>`, uploader: ptsbaoAnon,
	},
	{
		cat: "402", catClass: "c_tvseries", catName: "剧集", catImg: "tvseries_xvid.png",
		poster: "pic/fixture-poster-4.png", id: "300104", title: ptsbaoTitle4, label: ptsbaoNew,
		promo:    ptsbaoPromo("pro_30pctdown", "30%", "", "thirtypercent", "30%", "2027-01-02 18:29:05", "29天23时", false),
		subtitle: ptsbaoBadge("#6a3906", "国语") + ptsbaoBadge("#006400", "中字") + "示例一家人 第25集【菁彩影像 | 内封简中】",
		comments: `<a href="comment.php?action=add&amp;pid=300104&amp;type=torrent" title="添加评论">0</a>`,
		added:    "2026-12-03 18:29:05", age: "31分钟", size: "5.03<br />GB",
		seeders: ptsbaoLink("300104", "seeders", "2"), leechers: ptsbaoLink("300104", "leechers", "1"),
		snatched: `<a href="viewsnatches.php?id=300104"><b>1</b></a>`, uploader: ptsbaoAnon,
	},
	{
		cat: "402", catClass: "c_tvseries", catName: "剧集", catImg: "tvseries_xvid.png",
		poster: "pic/fixture-poster-5.jpg", id: "300105", title: ptsbaoTitle5, label: ptsbaoNew,
		promo:    ptsbaoPromo("pro_50pctdown2up", "2X 50%", "", "twouphalfdown", "2X 50%", "2027-01-02 14:39:08", "29天19时", false),
		subtitle: "示例剧 (2026) 第一季",
		comments: `<a href="comment.php?action=add&amp;pid=300105&amp;type=torrent" title="添加评论">0</a>`,
		added:    "2026-12-03 14:39:08", age: "4时<br />21分钟", size: "55.90<br />GB",
		seeders: ptsbaoLink("300105", "seeders", "1"), leechers: ptsbaoLink("300105", "leechers", "1"), snatched: "0",
		uploader: `<span class="nowrap"><a  href="https://ptsbao.club/userdetails.php?id=90009" class='PowerUser_Name'><b>fixture_uploader</b></a></span>`,
	},
	{
		rowStyle: "#89c9e6", cat: "409", catClass: "c_misc", catName: "其他", catImg: "misc.png",
		lead: ptsbaoSticky, id: "300106", title: ptsbaoTitle6, label: ptsbaoRecommended,
		subtitle: "【示例独家修复】示例写真集",
		comments: `<b><a href="details.php?id=300106&amp;hit=1&amp;cmtpage=1#startcomments" >2</a></b>`,
		added:    "2023-07-25 11:26:12", age: "3年<br />4月", size: "39.72<br />MB",
		seeders: ptsbaoLink("300106", "seeders", "108"), leechers: "0",
		snatched: `<a href="viewsnatches.php?id=300106"><b>1,026</b></a>`, uploader: ptsbaoAnon,
	},
	{
		rowStyle: "#89c9e6", cat: "402", catClass: "c_tvseries", catName: "剧集", catImg: "tvseries_xvid.png",
		poster: "pic/fixture-poster-7.jpg", lead: ptsbaoSticky, id: "300107", title: ptsbaoTitle7, label: ptsbaoNew + ptsbaoRecommended,
		promo: ptsbaoPromo("pro_free2up", "2X Free", "", "twoupfree", "2X免费", "2027-01-01 20:55:33", "29天1时", true),
		subtitle: ptsbaoBadge("#ff0000", "禁转") + ptsbaoBadge("#8F77B5", "首发") + ptsbaoBadge("#0000ff", "官方") +
			"示例飞羽 全58集 国剧/剧情  高码 源码 国语/简中（硬）",
		comments: `<a href="comment.php?action=add&amp;pid=300107&amp;type=torrent" title="添加评论">0</a>`,
		added:    "2026-12-02 20:55:33", age: "22时<br />5分钟", size: "3.056<br />TB",
		seeders:  `<b><a href="details.php?id=300107&amp;hit=1&amp;dllist=1#seeders"><font color="#550000">1</font></a></b>`,
		leechers: ptsbaoLink("300107", "leechers", "4"), snatched: "0", uploader: ptsbaoAnon,
	},
}

func ptsbaoSearchPage(rows []ptsbaoRowSpec) string {
	var b strings.Builder
	b.WriteString(ptsbaoSearchBox)
	b.WriteString(ptsbaoTorrentsHeader)
	for _, r := range rows {
		b.WriteString(ptsbaoRow(r))
	}
	b.WriteString(`</table>`)
	return ptsbaoPage("种子", b.String())
}

var ptsbaoSearchFixture = ptsbaoSearchPage(ptsbaoSearchRows)

const (
	ptsbaoDetailTitle = "Demo Ghost Story II 1990 GBR DV HDR UHD BluRay 2160p HEVC DTS-HD MA 5.1-DEMO"
	// ptsbaoDetailPromo 是详情页 h1 里标题后面的促销：<font class='twoupfree'>，剩余时间在无 class 的 <font color> 里
	ptsbaoDetailPromo = `<b>[<font class='twoupfree' >2X免费</font>]</b> <font color='#00CC66'>剩余时间：<span title="2026-12-08 22:29:46">5天3时</span></font>`
)

// ptsbaoDetailPage 是详情页：promotion 是 h1 标题后面的促销，hr 是标题后面的 H&R 标记（采集到的两张详情页都没有）。
// 标题与编号在字幕表单的隐藏域里；「下载」一行是 download.php?id=，「种子链接」一行是当天有效的 downhash 链接；
// 简介里有 IMDb 与豆瓣链接；「热度表」里的「最近活动」也带 span[title]，不能当成促销的结束时间。
func ptsbaoDetailPage(promotion, hr string) string {
	h1 := ptsbaoDetailTitle
	if promotion != "" || hr != "" {
		h1 += "&nbsp;&nbsp;&nbsp; " + promotion + hr
	}
	return ptsbaoPage(`种子详情 "`+ptsbaoDetailTitle+`"`, `<h1 align="center" id="top">`+h1+`</h1>
<table width="97%" cellspacing="0" cellpadding="5">
<tr><td class="rowhead" width="13%">下载</td><td class="rowfollow" width="87%" align="left"><a class="index" href="download.php?id=300201">[PtSbao].Demo.Ghost.Story.II.1990.GBR.DV.HDR.UHD.BluRay.2160p.HEVC.DTS-HD.MA.5.1-DEMO.iso.torrent</a>&nbsp;&nbsp;<a id="bookmark0" href="javascript: bookmark(300201,0);"><img class="delbookmark" src="pic/trans.gif" alt="Unbookmarked" title="收藏" /></a>&nbsp;&nbsp;&nbsp;由&nbsp;<i>匿名</i>发布于<span title="2026-12-01 22:29:46">1天20时前</span></td></tr><tr><td class="rowhead nowrap" valign="top" align="right">副标题</td><td class="rowfollow" valign="top" align="left">示例幽魂2||Demo||英版UHD原盘DIY国粤配简繁中字||主演: 示例甲 / 示例乙</td></tr><tr><td class="rowhead nowrap" valign="top" align="right">标签</td><td class="rowfollow" valign="top" align="left">`+
		ptsbaoBadge("#0000ff", "官方")+ptsbaoBadge("#46d5ff", "DIY")+ptsbaoBadge("#6a3906", "国语")+ptsbaoBadge("#006400", "中字")+ptsbaoBadge("#38b03f", "HDR")+
		`</td></tr><tr><td class="rowhead nowrap" valign="top" align="right">基本信息</td><td class="rowfollow" valign="top" align="left"><b><b>大小：</b></b>91.12 GB&nbsp;&nbsp;&nbsp;<b>类型:</b>&nbsp;电影&nbsp;&nbsp;&nbsp;<b>媒介: </b>UHD&nbsp;&nbsp;&nbsp;<b>编码: </b>H.265&nbsp;&nbsp;&nbsp;<b>音频编码: </b>DTSHD&nbsp;&nbsp;&nbsp;<b>分辨率: </b>4K&nbsp;&nbsp;&nbsp;<b>处理: </b>Other&nbsp;&nbsp;&nbsp;<b>制作组: </b>DEMO</td></tr><tr><td class="rowhead nowrap" valign="top" align="right">行为</td><td class="rowfollow" valign="top" align="left"><a title="下载种子" href="download.php?id=300201"><img class="dt_download" src="pic/trans.gif" alt="download" />&nbsp;<b><font class="small">下载种子</font></b></a>&nbsp;|&nbsp;<a href="javascript:;"><b><font class="small sticky-promotion" data-torrent_id="300201">&nbsp;置顶促销</font></b></a>&nbsp;|&nbsp;<a title="举报该种子违反了规则" href="report.php?torrent=300201"><img class="dt_report" src="pic/trans.gif" alt="report" />&nbsp;<b><font class="small">举报种子</font></b></a></td></tr><tr><td class="rowhead nowrap" valign="top" align="right">种子链接</td><td class="rowfollow" valign="top" align="left"><a title="可在BT客户端使用，当天有效。" href="https://ptsbao.club/download.php?downhash=DEMO">右键查看。</a></td></tr><tr><td class="rowhead" valign="top">字幕</td><td class="rowfollow" align="left" valign="top"><table border="0" cellspacing="0"><tr><td class="embedded">该种子暂无字幕</td></tr></table><table border="0" cellspacing="0"><tr><td class="embedded"><form method="post" action="subtitles.php"><input type="hidden" name="torrent_name" value="`+ptsbaoDetailTitle+`" /><input type="hidden" name="detail_torrent_id" value="300201" /><input type="hidden" name="in_detail" value="in_detail" /><input type="submit" value="上传字幕" /></form></td></tr></table></td></tr>
<tr><td class="rowhead nowrap" valign="top" align="right"><a href="javascript: klappe_news('descr')"><span class="nowrap"><img class="minus" src="pic/trans.gif" alt="Show/Hide" id="picdescr" title="显示&nbsp;或&nbsp;隐藏" /> 简介</span></a></td><td class="rowfollow" valign="top" align="left"><div id='kdescr'>◎译　　名　示例幽魂2 / Demo Ghost Story II<br />
◎年　　代　1990<br />
◎IMDb链接  <a class="faqlink" href="https://www.imdb.com/title/tt7654321/" target="_blank">https://www.imdb.com/title/tt7654321/</a><br />
◎豆瓣链接　<a class="faqlink" href="https://movie.douban.com/subject/7654321/" target="_blank">https://movie.douban.com/subject/7654321/</a><br />
◎片　　长　104 分钟<br />
</div></td></tr><tr><td class="rowhead nowrap" valign="top" align="right">种子文件</td><td class="rowfollow" valign="top" align="left"><table><tr><td class="no_border_wide"><b>Hash码:</b>&nbsp;0123456789abcdef0123456789abcdef01234567</td><td class="no_border_wide"><b>种子结构：</b><a href="torrent_info.php?id=300201">[查看结构]</a></td></tr></table><span id='filelist'></span></td></tr><tr><td class="rowhead nowrap" valign="top" align="right">热度表</td><td class="rowfollow" valign="top" align="left"><table><tr><td class="no_border_wide"><b>查看: </b>108</td><td class="no_border_wide"><b>点击: </b>75</td><td class="no_border_wide"><b><b>完成:</b> </b><a href="viewsnatches.php?id=300201"><b>55</b>次</a> &lt;--- 点击查看完成详情</td><td class="no_border_wide"><b>最近活动：</b><span title="2026-12-03 18:36:01">24分钟前</span></td></tr></table></td></tr><tr><td class="rowhead nowrap" valign="top" align="right">同伴</td><td class="rowfollow" valign="top" align="left"><div id="peercount"><b>39个做种者</b> | <b>4个下载者</b></div><div id="peerlist"></div></td></tr></table>`)
}

var ptsbaoDetailFixture = ptsbaoDetailPage(ptsbaoDetailPromo, "")

// 首页：用户栏之外的公告、群聊与站点数据不带，取用户信息只用用户栏
var ptsbaoIndexFixture = ptsbaoPage("首页", `<h2>最近消息</h2><table width="100%"><tr><td class="text">示例公告</td></tr></table>`)

// 个人页：「传输」一格是内嵌小表格，分享率后面跟着「（实际分享率：…）」，下一行上传量、下载量，再下一行实际上传、下载；
// 「最近动向」后面紧跟一行空的「最近动向(地点)」；「魔力值」「做种积分」各占一行；页面上没有 H&R 一行。
// 邮箱、当前 IP、BT 客户端几行没有带上。
var ptsbaoUserdetailsFixture = ptsbaoPage("用户详情 - fixture_user", `<table width="100%" border="0" cellspacing="0" cellpadding="0"><tr><td class="embedded"><h1 style='margin:0px'><span class="nowrap"><b>fixture_user</b></span><img src="pic/flag/china.gif" alt="中国" style="margin-left: 8pt" /></h1></td></tr></table>
<table width="100%" border="1" cellspacing="0" cellpadding="5">
<tr><td width="1%" class="rowhead nowrap" valign="top" align="right">用户ID/UID</td><td width="99%" class="rowfollow" valign="top" align="left">90001</td></tr>
<tr><td width="1%" class="rowhead nowrap" valign="top" align="right">邀请</td><td width="99%" class="rowfollow" valign="top" align="left">没有邀请资格</td></tr>
<tr><td width="1%" class="rowhead nowrap" valign="top" align="right">加入日期</td><td width="99%" class="rowfollow" valign="top" align="left">2025-06-15 08:30:12 (<span title="2025-06-15 08:30:12">1年5月前</span>, 76.6周)</td></tr>
<tr><td width="1%" class="rowhead nowrap" valign="top" align="right">最近动向</td><td width="99%" class="rowfollow" valign="top" align="left">2026-12-03 19:00:50 (<span title="2026-12-03 19:00:50">&lt; 1分钟前</span>)</td></tr>
<tr><td width="1%" class="rowhead nowrap" valign="top" align="right">最近动向(地点)</td><td width="99%" class="rowfollow" valign="top" align="left"></td></tr>
<tr><td width="1%" class="rowhead nowrap" valign="top" align="right">传输</td><td width="99%" class="rowfollow" valign="top" align="left"><table border="0" cellspacing="0" cellpadding="0"><tr><td class="embedded"><strong>分享率</strong>:  <font color="">3.364</font>（<strong>实际分享率</strong>：1.024）</td><td class="embedded">&nbsp;&nbsp;<img src="pic/smilies/163.gif" alt="" /></td></tr><tr><td class="embedded"><strong>上传量</strong>:  1.250 TB</td><td class="embedded">&nbsp;&nbsp;<strong>下载量</strong>:  380.50 GB</td></tr><tr><td class="embedded"><strong>实际上传量</strong>:  860.20 GB</td><td class="embedded">&nbsp;&nbsp;<strong>实际下载量</strong>:  840.10 GB</td><td class="embedded text-muted">&nbsp;&nbsp;实际上传/下载量 (仅用于记录, 不参与分享率计算)</td></tr></table></td></tr>
<tr><td width="1%" class="rowhead nowrap" valign="top" align="right">BT时间</td><td width="99%" class="rowfollow" valign="top" align="left"><table border="0" cellspacing="0" cellpadding="0"><tr><td class="embedded"><strong>做种时间</strong>:  0:00</td><td class="embedded">&nbsp;&nbsp;<strong>下载时间</strong>:  0:00</td><td class="embedded text-muted">&nbsp;&nbsp;(更新时间: )</td></tr></table></td></tr>
<tr><td width="1%" class="rowhead nowrap" valign="top" align="right">等级</td><td width="99%" class="rowfollow" valign="top" align="left"><img alt="Power User" title="Power User" src="pic/power.gif" /> </td></tr>
<tr><td width="1%" class="rowhead nowrap" valign="top" align="right">种子评论</td><td width="99%" class="rowfollow" valign="top" align="left">0</td></tr>
<tr><td width="1%" class="rowhead nowrap" valign="top" align="right">魔力值</td><td width="99%" class="rowfollow" valign="top" align="left">12,345.6&nbsp;&nbsp;<a href="bonus-log.php?uid=90001" target="_blank" class="altlink">[明细]</a></td></tr>
<tr><td width="1%" class="rowhead nowrap" valign="top" align="right">做种积分</td><td width="99%" class="rowfollow" valign="top" align="left">45,678.9&nbsp;&nbsp;<span class='text-muted'>(更新时间: 2026-12-03 18:48:24)</span></td></tr>
<tr><td width="1%" class="rowhead nowrap" valign="top" align="right">当前做种</td><td width="99%" class="rowfollow" valign="top" align="left"><a href="javascript: getusertorrentlistajax('90001', 'seeding', 'ka1'); klappe_news('a1')"><img class="plus" src="pic/trans.gif" id="pica1" alt="Show/Hide" title="显示/隐藏" />&nbsp;<u>[显示/隐藏]</u></a><div id="ka1" style="display: none;" data-type="seeding"></div></td></tr>
</table>`)

// ptsbaoBonusPage 是魔力值页（mybonus.php）里说明时魔的一段：「你当前每小时能获取……个魔力值」只是基本奖励的基础魔力，
// 下面「每小时获得的合计魔力值」表格的「合计」一格（rowspan 跨过所有奖励类型的行）才是每小时实际得到的。rows 是表格里的奖励行。
func ptsbaoBonusPage(base, rows, total string, rowspan int) string {
	return ptsbaoPage("魔力值", `<table width="100%" cellpadding="3"><tr><td class="text" align="left">
<h1>做种每小时将得到如下的魔力值</h1><ul><li>0.3个魔力值 * <i>你的做种数</i> (做种数最多计500个)</li><li><b>B0</b>为参数，代表用户1小时获得魔力值的上限。<b>B0</b> = 120</li></ul>
<div align="center">你当前每小时能获取`+base+`个魔力值 (A = 203.6)</div><h1>每小时获得的合计魔力值</h1><div style="display: flex;justify-content: center;margin-top: 20px;"><table cellpadding="5" style="width: 50%"><tr><td class="colhead">奖励类型</td><td class="colhead">数量</td><td class="colhead">体积</td><td class="colhead">A 值</td><td class="colhead">基础魔力</td><td class="colhead">系数</td><td class="colhead">获得魔力</td><td class="colhead">合计</td></tr>`+
		strings.Replace(rows, "{TOTAL}", `<td rowspan="`+strconv.Itoa(rowspan)+`">`+total+`</td>`, 1)+
		`</table></div><h1>其他获取方式</h1><ul><li>发布新种子 = 10000个魔力值</li><li>说谢谢 = 10个魔力值</li></ul>
</td></tr></table>`)
}

// 采集到的那一页：只有基本奖励一行，系数 1，合计与基础魔力一样
var ptsbaoBonusFixture = ptsbaoBonusPage("7.215",
	`<tr><td>基本奖励</td><td>23</td><td>356.82 GB</td><td>203.612</td><td>7.215</td><td>1</td><td>7.215</td>{TOTAL}</tr>`, "7.215", 1)

// getusertorrentlistajax.php?type=seeding 的回包（个人页「当前做种」点开时页面脚本取的一段）：开头是「23 条记录 | 总大小：356.82 GB」，
// 下面的列表一页只列一部分（这里留两行）；客户端与 IP 列换成了示例值。
const ptsbaoSeedingFixture = `<br/><div style="display: flex;justify-content: space-between"><div><b>23</b> 条记录 | 总大小：356.82 GB</div><div></div></div><p align="center" class='nexus-pagination'><font class="gray"><b title="Alt+Pageup">&lt;&lt;&nbsp;上一页</b></font>&nbsp;&nbsp;&nbsp;&nbsp;&nbsp;&nbsp;<font class="gray"><b title="Alt+Pagedown">下一页&nbsp;&gt;&gt;</b></font><br /><font class="gray"><b>1&nbsp;-&nbsp;23</b></font></p>
<table border="1" cellspacing="0" cellpadding="5" width="100%"><tr><td class="colhead" style="padding: 0px">类型</td><td class="colhead" align="center">标题</td><td class="colhead" align="center">发布时间</td><td class="colhead" align="center"><img class="size" src="pic/trans.gif" alt="size" title="大小" /></td><td class="colhead" align="center"><img class="seeders" src="pic/trans.gif" alt="seeders" title="种子数" /></td><td class="colhead" align="center"><img class="leechers" src="pic/trans.gif" alt="leechers" title="下载数" /></td><td class="colhead" align="center">上传</td><td class="colhead" align="center">下载</td><td class="colhead" align="center">分享率</td><td class="colhead" align="center">做种时间</td><td class="colhead" align="center">客户端</td><td class="colhead" align="center">IP</td><td class="colhead" align="center">操作</td></tr><tr><td class="rowfollow nowrap" valign="middle" style='padding: 0px'><a href="torrents.php?allsec=1&amp;cat=401"><img class="c_movies" src="pic/cattrans.gif" alt="电影" title="电影" /></a></td>
<td class="rowfollow" width="100%" align="left"><a href="details.php?id=300301&amp;hit=1" title="Demo Love 2014 1080p BluRay DDP5.1 x264-DEMO"><b>Demo Love 2014 1080p BluRay DDP5.1 x264-DEMO</b></a> <img class="pro_free" src="pic/trans.gif" alt="Free" title="免费" /><br />示例的爱</td><td class="rowfollow nowrap" align="center">2024-03-09<br/>20:19:52</td><td class="rowfollow" align="center">14.39<br />GB</td><td class="rowfollow" align="center">14</td><td class="rowfollow" align="center">0</td><td class="rowfollow" align="center">0.00<br />KB</td><td class="rowfollow" align="center">15.80<br />GB</td><td class="rowfollow" align="center"><font color="#ff0000">0.000</font></td><td class="rowfollow" align="center">11:24:41</td><td class="rowfollow" align="center">qBittorrent/5.3.1<br/>6881</td><td class="rowfollow" align="center"><span class="nowrap">127.0.0.1</span></td><td class="rowfollow" align="center"></td></tr>
<tr><td class="rowfollow nowrap" valign="middle" style='padding: 0px'><a href="torrents.php?allsec=1&amp;cat=401"><img class="c_movies" src="pic/cattrans.gif" alt="电影" title="电影" /></a></td>
<td class="rowfollow" width="100%" align="left"><a href="details.php?id=300302&amp;hit=1" title="Demo Nights 1978 USA BluRay 1080p AVC DTS-HD MA 2.0-DEMO"><b>Demo Nights 1978 USA BluRay 1080p AVC DTS-HD MA 2.0-DEMO</b></a><br />示例之夜</td><td class="rowfollow nowrap" align="center">2024-07-12<br/>21:03:31</td><td class="rowfollow" align="center">43.78<br />GB</td><td class="rowfollow" align="center">47</td><td class="rowfollow" align="center">0</td><td class="rowfollow" align="center">28.70<br />GB</td><td class="rowfollow" align="center">0.00<br />KB</td><td class="rowfollow" align="center">Inf.</td><td class="rowfollow" align="center">1天10:16:37</td><td class="rowfollow" align="center">Transmission/4.1.4<br/>51413</td><td class="rowfollow" align="center"><span class="nowrap">127.0.0.1</span></td><td class="rowfollow" align="center"></td></tr>
</table>`

// Cookie 失效时首页跳到的登录页（样本：index.php 跳到 login.php，状态 200）：表单提交到 takelogin.php，带图片验证码与两步验证码
const ptsbaoLoginFixture = `<!DOCTYPE html PUBLIC "-//W3C//DTD XHTML 1.0 Transitional//EN" "http://www.w3.org/TR/xhtml1/DTD/xhtml1-transitional.dtd">
<html xmlns="http://www.w3.org/1999/xhtml">
<head>
<meta http-equiv="Content-Type" content="text/html; charset=utf-8" />
<meta name="generator" content="NexusPHP" />
<title>烧包 :: 登录 - Powered by NexusPHP</title>
</head>
<body>
<table class="mainouter" width="1200" cellspacing="0" cellpadding="5" align="center">
	<tr><td id="nav_block" class="text" align="center">
			<a href="login.php"><font class="big"><b>登录</b></font></a> / <a href="signup.php"><font class="big"><b>注册</b></font></a>
<form id="login-form" method="post" action="takelogin.php">
    <input type="hidden" name="secret" value="DEMO">
<p><b>注意</b>: 你需要启用cookies才能登录或切换语言<br /> [<b>10</b>] 次连续登录失败将导致你的IP地址被禁用!</p>
<table border="0" cellpadding="5">
<tr><td class="rowhead">用户名：</td><td class="rowfollow" align="left"><input type="text" class="username" name="username" autocomplete="username" /></td></tr>
<tr><td class="rowhead">密码：</td><td class="rowfollow" align="left"><input type="password" class="password" name="password" autocomplete="current-password" /></td></tr>
<tr><td class="rowhead">两步验证</td><td class="rowfollow" align="left"><input type="text" name="two_step_code" inputmode="numeric" pattern="[0-9]*" placeholder="如有设置必须填写" /></td></tr>
<tr><td class="rowhead">验证图片：</td><td align="left"><img src="image.php?action=regimage&amp;imagehash=00000000000000000000000000000000" alt="CAPTCHA" /></td></tr>
<tr><td class="rowhead">验证码：</td><td align="left"><input type="text" autocomplete="off" name="imagestring" value="" /><input type="hidden" name="imagehash" value="00000000000000000000000000000000" /></td></tr>
<tr><td class="toolbox" colspan="2" align="right"><input id="submit-btn" type="button" value="登录" class="btn" /> <input type="reset" value="重置" class="btn" /></td></tr>
</table>
</form>
<p>还没有账号? 马上<a href="signup.php"><b>注册</b></a>！</p>
</td></tr></table>
</body></html>`

// 一个最小的种子文件（bencode 字典）；tracker 地址按采集信息里的 tracker 主机 ptsbao.club 写
const ptsbaoTorrentFile = "d8:announce32:https://ptsbao.club/announce.php4:infod6:lengthi1e4:name4:demo12:piece lengthi16384e6:pieces20:aaaaaaaaaaaaaaaaaaaaee"

func getPtsbaoDef(t *testing.T) *v2.SiteDefinition {
	t.Helper()
	def, ok := v2.GetDefinitionRegistry().Get("ptsbao")
	require.True(t, ok, "ptsbao definition not found")
	return def
}

// ptsbaoServer 回固定的页面，记下每个地址收到的查询串与 Cookie。
type ptsbaoServer struct {
	*httptest.Server
	mu      sync.Mutex
	queries map[string][]string
	cookies map[string]string
}

func newPtsbaoServer(t *testing.T, pages map[string]string) *ptsbaoServer {
	t.Helper()
	ps := &ptsbaoServer{queries: map[string][]string{}, cookies: map[string]string{}}
	mux := http.NewServeMux()
	for path, body := range pages {
		mux.HandleFunc(path, func(w http.ResponseWriter, r *http.Request) {
			ps.mu.Lock()
			ps.queries[r.URL.Path] = append(ps.queries[r.URL.Path], r.URL.RawQuery)
			ps.cookies[r.URL.Path] = r.Header.Get("Cookie")
			ps.mu.Unlock()
			if strings.HasPrefix(body, "d8:") {
				w.Header().Set("Content-Type", "application/x-bittorrent")
			} else {
				w.Header().Set("Content-Type", "text/html; charset=UTF-8")
			}
			_, _ = w.Write([]byte(body))
		})
	}
	ps.Server = httptest.NewServer(mux)
	t.Cleanup(ps.Close)
	return ps
}

func (ps *ptsbaoServer) query(path string) []string {
	ps.mu.Lock()
	defer ps.mu.Unlock()
	return append([]string(nil), ps.queries[path]...)
}

func (ps *ptsbaoServer) cookie(path string) string {
	ps.mu.Lock()
	defer ps.mu.Unlock()
	return ps.cookies[path]
}

// site 是和生产上一样由 SiteFactory 建的站点实例（定义里的选择器并进默认值），只是地址换成测试服务器。
// 新版 NexusPHP 登录只设一个 c_secure_pass（采集到的 Cookie 只有它）
func (ps *ptsbaoServer) site(t *testing.T) *v2.BaseSite[v2.NexusPHPRequest, v2.NexusPHPResponse] {
	t.Helper()
	site, err := v2.NewSiteFactory(nil).CreateSite(v2.SiteConfig{
		ID: "ptsbao", BaseURL: ps.URL, Options: json.RawMessage(`{"cookie":"c_secure_pass=demo"}`), RateLimit: 100, RateBurst: 10,
	})
	require.NoError(t, err)
	base, ok := site.(*v2.BaseSite[v2.NexusPHPRequest, v2.NexusPHPResponse])
	require.True(t, ok)
	return base
}

func (ps *ptsbaoServer) driver(t *testing.T) *v2.NexusPHPDriver {
	t.Helper()
	d, ok := ps.site(t).GetDriver().(*v2.NexusPHPDriver)
	require.True(t, ok)
	return d
}

func testPtsbaoSearch(t *testing.T) {
	ps := newPtsbaoServer(t, map[string]string{"/torrents.php": ptsbaoSearchFixture})

	items, err := ps.site(t).Search(context.Background(), v2.SearchQuery{Keyword: "Demo"})
	require.NoError(t, err)
	require.Len(t, items, len(ptsbaoSearchRows), "表头不算种子")

	q, err := url.ParseQuery(ps.query("/torrents.php")[0])
	require.NoError(t, err)
	assert.Equal(t, "Demo", q.Get("search"))
	assert.Equal(t, "c_secure_pass=demo", ps.cookie("/torrents.php"))

	gib, mib, tib := float64(1<<30), float64(1<<20), float64(1<<40)
	cst := v2.CSTLocation
	now := time.Date(2026, 12, 3, 11, 0, 40, 0, time.UTC) // 采集列表的时刻

	sticky := items[0]
	assert.Equal(t, "300101", sticky.ID)
	assert.Equal(t, ptsbaoTitle1, sticky.Title, "「[热门]」与「[奖励魔力：…]」不拼进标题")
	assert.Equal(t, "示例农场故事/Demo Farm Story 日语/中繁[硬]", sticky.Subtitle, "副标题从 <br /> 后面取，前面的奖励魔力不算")
	assert.Equal(t, v2.Discount2xFree, sticky.DiscountLevel, "置顶促销的行：促销按图标 pro_free2up 认，不按底色")
	assert.True(t, sticky.DiscountEndTime.Equal(time.Date(2026, 12, 4, 9, 13, 48, 0, cst)), "结束时间取图标提示里的北京时间：%v", sticky.DiscountEndTime)
	assert.Equal(t, v2.FreeUntil, sticky.Promotion(now).Validity)
	assert.Equal(t, int64(3.38*gib), sticky.SizeBytes, "大小是「3.38<br />GB」")
	assert.Equal(t, 0, sticky.Seeders, "做种数是 <span class=\"red\">0</span>")
	assert.Equal(t, 24, sticky.Leechers)
	assert.Equal(t, 126, sticky.Snatched)
	assert.Equal(t, "电影", sticky.Category)
	assert.Equal(t, time.Date(2021, 10, 25, 18, 19, 5, 0, cst).Unix(), sticky.UploadedAt, "发布时间取 span 的 title，按北京时间")
	assert.Equal(t, ps.URL+"/details.php?id=300101&hit=1", sticky.URL)
	assert.Equal(t, "/api/site/ptsbao/torrent/300101/download", sticky.DownloadURL)

	pinnedFree := items[1]
	assert.Equal(t, "300102", pinnedFree.ID)
	assert.Equal(t, ptsbaoTitle2, pinnedFree.Title, "标题前面的两个「一级置顶」图标不算")
	assert.Equal(t, v2.DiscountFree, pinnedFree.DiscountLevel)
	assert.True(t, pinnedFree.DiscountEndTime.IsZero(), "列表上没写剩余时间")
	assert.Equal(t, v2.FreeUnknown, pinnedFree.Promotion(now).Validity, "没写结束时间的免费按结束时间未知算，不当成长期免费")
	assert.Equal(t, int64(384.42*gib), pinnedFree.SizeBytes)
	assert.Equal(t, 1, pinnedFree.Seeders, "做种数在 <b><a> 里")
	assert.Equal(t, 8, pinnedFree.Snatched)
	assert.Equal(t, "剧集", pinnedFree.Category)

	tagged := items[2]
	assert.Equal(t, "300103", tagged.ID)
	assert.Equal(t, ptsbaoTitle3, tagged.Title, "「(新)」不拼进标题")
	assert.Equal(t, "示例一家人 第25集【杜比视界 | 4K高帧率】【导演：示例 | 主演：示例甲 & 示例乙】", tagged.Subtitle,
		"「首发」「国语」「中字」「HDR」标签不算副标题，实体要还原")
	assert.Equal(t, v2.DiscountFree, tagged.DiscountLevel)
	assert.Equal(t, 5, tagged.Seeders)
	assert.Equal(t, 3, tagged.Leechers)
	assert.Equal(t, 3, tagged.Snatched)
	assert.Equal(t, time.Date(2026, 12, 3, 18, 26, 12, 0, cst).Unix(), tagged.UploadedAt)

	thirty := items[3]
	assert.Equal(t, "300104", thirty.ID)
	assert.Equal(t, v2.DiscountPercent30, thirty.DiscountLevel)
	assert.True(t, thirty.DiscountEndTime.Equal(time.Date(2027, 1, 2, 18, 29, 5, 0, cst)), "30% 也限时：%v", thirty.DiscountEndTime)
	assert.Equal(t, "示例一家人 第25集【菁彩影像 | 内封简中】", thirty.Subtitle)
	assert.Equal(t, int64(5.03*gib), thirty.SizeBytes)

	twoUpHalf := items[4]
	assert.Equal(t, "300105", twoUpHalf.ID)
	assert.Equal(t, ptsbaoTitle5, twoUpHalf.Title)
	assert.Equal(t, v2.Discount2x50, twoUpHalf.DiscountLevel, "pro_50pctdown2up 是 2X 50%，不是 50%")
	assert.True(t, twoUpHalf.DiscountEndTime.Equal(time.Date(2027, 1, 2, 14, 39, 8, 0, cst)), "%v", twoUpHalf.DiscountEndTime)
	assert.Equal(t, int64(55.90*gib), twoUpHalf.SizeBytes)
	assert.Equal(t, 0, twoUpHalf.Snatched, "完成数是裸文字 0")

	plain := items[5]
	assert.Equal(t, "300106", plain.ID)
	assert.Equal(t, ptsbaoTitle6, plain.Title, "「[推荐]」不拼进标题")
	assert.Equal(t, v2.DiscountNone, plain.DiscountLevel, "一级置顶的底色不是促销")
	assert.True(t, plain.DiscountEndTime.IsZero())
	assert.Equal(t, int64(39.72*mib), plain.SizeBytes, "大小是 MB")
	assert.Equal(t, 108, plain.Seeders)
	assert.Equal(t, 0, plain.Leechers)
	assert.Equal(t, 1026, plain.Snatched, "完成数「1,026」带千分位")
	assert.Equal(t, "其他", plain.Category)

	big := items[6]
	assert.Equal(t, "300107", big.ID)
	assert.Equal(t, ptsbaoTitle7, big.Title)
	assert.Equal(t, "示例飞羽 全58集 国剧/剧情  高码 源码 国语/简中（硬）", big.Subtitle, "「禁转」「首发」「官方」标签不算副标题")
	assert.Equal(t, v2.Discount2xFree, big.DiscountLevel)
	assert.True(t, big.DiscountEndTime.Equal(time.Date(2027, 1, 1, 20, 55, 33, 0, cst)), "%v", big.DiscountEndTime)
	assert.Equal(t, int64(3.056*tib), big.SizeBytes, "大小是 TB")
	assert.Equal(t, 1, big.Seeders, "做种数套着 <font color>")
	assert.Equal(t, 4, big.Leechers)

	for _, it := range items {
		assert.False(t, it.HasHR, "%s：列表上没有 H&R 标记", it.ID)
		assert.Empty(t, it.DiscountErr, it.ID)
		assert.Equal(t, "ptsbao", it.SourceSite, it.ID)
	}
}

// 只看免费：torrents.php?spstate=2（搜索框「免费」的值；样本 search-free 就是这一页，非置顶的行全是免费）
func TestPtsbao_SearchFreeOnly(t *testing.T) {
	ps := newPtsbaoServer(t, map[string]string{"/torrents.php": ptsbaoSearchFixture})
	_, err := ps.site(t).Search(context.Background(), v2.SearchQuery{FreeOnly: true})
	require.NoError(t, err)
	q, err := url.ParseQuery(ps.query("/torrents.php")[0])
	require.NoError(t, err)
	assert.Equal(t, "2", q.Get("spstate"))
}

// 搜不到东西：样本里没有这样的页面。照登录以后的页面（有用户栏）、种子列表只剩表头来测：列表是空的，不报错；
// 回登录页时报 Cookie 失效，不当成空列表（登录页上有两步验证码一栏，也不能当成二次验证页）
func TestPtsbao_SearchEmptyAndLoginPage(t *testing.T) {
	ps := newPtsbaoServer(t, map[string]string{"/torrents.php": ptsbaoSearchPage(nil)})
	items, err := ps.site(t).Search(context.Background(), v2.SearchQuery{Keyword: "nothing"})
	require.NoError(t, err)
	assert.Empty(t, items)

	login := newPtsbaoServer(t, map[string]string{"/torrents.php": ptsbaoLoginFixture})
	_, err = login.site(t).Search(context.Background(), v2.SearchQuery{Keyword: "Demo"})
	require.Error(t, err)
	assert.ErrorIs(t, err, v2.ErrSessionExpired)
	assert.NotErrorIs(t, err, v2.Err2FARequired)
}

func testPtsbaoDetail(t *testing.T) {
	def := getPtsbaoDef(t)
	parser := v2.NewNexusPHPParserFromDefinition(def)

	doc := FixtureDoc(t, "ptsbao_detail", ptsbaoDetailFixture)
	info := parser.ParseAll(doc.Selection)
	assert.Equal(t, "300201", info.TorrentID)
	assert.Equal(t, ptsbaoDetailTitle, info.Title)
	assert.Equal(t, v2.Discount2xFree, info.DiscountLevel, "h1 里的 <font class='twoupfree'>2X免费</font>")
	assert.True(t, info.DiscountEnd.Equal(time.Date(2026, 12, 8, 22, 29, 46, 0, v2.CSTLocation)),
		"结束时间取 h1 里的 span[title]，不是「下载」一行的发布时间或「热度表」的最近活动：%v", info.DiscountEnd)
	assert.Empty(t, info.DiscountErr)
	assert.InDelta(t, 91.12*1024, info.SizeMB, 0.01, "「大小：91.12 GB」")
	assert.False(t, info.HasHR, "详情页没有 H&R 标记")
	assert.Equal(t, "tt7654321", info.IMDbID)
	assert.Equal(t, "7654321", info.DoubanID)
	assert.Equal(t, "download.php?id=300201", doc.Find(def.Selectors.DetailDownloadLink).First().AttrOr("href", ""),
		"「下载」一行，不是「种子链接」的 downhash")
	assert.Equal(t, "示例幽魂2||Demo||英版UHD原盘DIY国粤配简繁中字||主演: 示例甲 / 示例乙",
		strings.TrimSpace(doc.Find(def.Selectors.DetailSubtitle).First().Text()))

	// 没有优惠的种子：h1 后面没有促销（采集的「没有优惠」的那张详情页其实是 2X 免费，这里按样本去掉促销）
	plain := parser.ParseAll(FixtureDoc(t, "ptsbao_detail_plain", ptsbaoDetailPage("", "")).Selection)
	assert.Equal(t, v2.DiscountNone, plain.DiscountLevel)
	assert.True(t, plain.DiscountEnd.IsZero(), "没有促销时不把别处的 span[title] 当结束时间")
	assert.Equal(t, ptsbaoDetailTitle, plain.Title)
	assert.InDelta(t, 91.12*1024, plain.SizeMB, 0.01)

	// RSS 取详情：样本里没有 RSS，按 NexusPHP 的通用写法，link 是详情页，按 link 里的 id 取一次详情页
	ps := newPtsbaoServer(t, map[string]string{"/details.php": ptsbaoDetailFixture})
	item, err := ps.site(t).GetDetailFetcher().GetTorrentDetail(context.Background(),
		"0123456789abcdef0123456789abcdef01234567", "https://ptsbao.club/details.php?id=300201", "")
	require.NoError(t, err)
	assert.Equal(t, "300201", item.ID)
	assert.Equal(t, ptsbaoDetailTitle, item.Title)
	assert.Equal(t, v2.Discount2xFree, item.DiscountLevel)
	assert.True(t, item.DiscountEndTime.Equal(time.Date(2026, 12, 8, 22, 29, 46, 0, v2.CSTLocation)), "%v", item.DiscountEndTime)
	assert.InDelta(t, 91.12*float64(1<<30), float64(item.SizeBytes), 1)
	assert.False(t, item.HasHR)
	queries := ps.query("/details.php")
	require.Len(t, queries, 1)
	q, err := url.ParseQuery(queries[0])
	require.NoError(t, err)
	assert.Equal(t, url.Values{"id": {"300201"}, "hit": {"1"}}, q)
}

// 豆瓣链接：采集到的详情页、列表页里多数写成 https://douban.com/subject/…（不带 movie.，样本 20739 号就是），
// 也有写成 movie.douban.com 的，两种都要认；book.douban.com、music.douban.com 的条目不是影视，不认
func TestPtsbao_DetailDoubanLinkForms(t *testing.T) {
	parser := v2.NewNexusPHPParserFromDefinition(getPtsbaoDef(t))
	const movieLink = "https://movie.douban.com/subject/7654321/"
	cases := map[string]string{
		"https://douban.com/subject/7654321/":     "7654321",
		"https://www.douban.com/subject/7654321/": "7654321",
		movieLink: "7654321",
		"https://book.douban.com/subject/7654321/": "",
	}
	for link, want := range cases {
		page := strings.ReplaceAll(ptsbaoDetailFixture, movieLink, link)
		info := parser.ParseAll(FixtureDoc(t, "ptsbao_detail_douban", page).Selection)
		assert.Equal(t, want, info.DoubanID, link)
		assert.Equal(t, "tt7654321", info.IMDbID, link)
	}
}

// 详情页 h1 的促销文字：类名是上游 NexusPHP 的写法（样本里只有 twoupfree），列表图标的六种对应的六个
func TestPtsbao_DetailPromotionClasses(t *testing.T) {
	parser := v2.NewNexusPHPParserFromDefinition(getPtsbaoDef(t))
	cases := map[string]v2.DiscountLevel{
		"free":          v2.DiscountFree,
		"twoup":         v2.Discount2xUp,
		"twoupfree":     v2.Discount2xFree,
		"halfdown":      v2.DiscountPercent50,
		"twouphalfdown": v2.Discount2x50,
		"thirtypercent": v2.DiscountPercent30,
	}
	for class, want := range cases {
		page := ptsbaoDetailPage(`<b>[<font class='`+class+`' >示例</font>]</b>`, "")
		info := parser.ParseAll(FixtureDoc(t, "ptsbao_detail_"+class, page).Selection)
		assert.Equal(t, want, info.DiscountLevel, class)
		assert.Equal(t, ptsbaoDetailTitle, info.Title, class)
	}
}

func testPtsbaoUserInfo(t *testing.T) {
	def := getPtsbaoDef(t)
	driver := newTestNexusPHPDriver(def)
	cst := v2.CSTLocation
	gib, tib := float64(1<<30), float64(1<<40)

	pages := []struct {
		name    string
		fixture string
		want    map[string]string
	}{
		{"index", ptsbaoIndexFixture, map[string]string{
			// 用户链接是绝对地址，querystring 照样取到 id；公告、群聊里别人的链接不在 #info_block 里
			"id":       "90001",
			"name":     "fixture_user",
			"seeding":  "23",
			"leeching": "2",
		}},
		{"userdetails", ptsbaoUserdetailsFixture, map[string]string{
			"uploaded":       strconv.FormatInt(int64(1.25*tib), 10),
			"downloaded":     strconv.FormatInt(int64(380.50*gib), 10),
			"trueUploaded":   strconv.FormatInt(int64(860.20*gib), 10),
			"trueDownloaded": strconv.FormatInt(int64(840.10*gib), 10),
			// 取 3.364，不能被后面的「（实际分享率：1.024）」抢走
			"ratio":        "3.364",
			"levelName":    "Power User",
			"bonus":        "12345.6",
			"seedingBonus": "45678.9",
			"joinTime":     strconv.FormatInt(time.Date(2025, 6, 15, 8, 30, 12, 0, cst).Unix(), 10),
			// 「最近动向」取第一行，不是空的「最近动向(地点)」
			"lastAccessAt": strconv.FormatInt(time.Date(2026, 12, 3, 19, 0, 50, 0, cst).Unix(), 10),
		}},
		{"mybonus", ptsbaoBonusFixture, map[string]string{
			"bonusPerHour": "7.215",
		}},
	}
	for _, page := range pages {
		t.Run(page.name, func(t *testing.T) {
			doc := FixtureDoc(t, "ptsbao_"+page.name, page.fixture)
			for field, want := range page.want {
				sel, ok := def.UserInfo.Selectors[field]
				require.True(t, ok, "selector %q missing", field)
				assert.Equal(t, want, driver.ExtractFieldValuePublic(doc, sel), "field %q", field)
			}
		})
	}
}

// 时魔取「合计」：用户有勋章这类加成时，表格多出几行，合计比「你当前每小时能获取」那句里的基础魔力大。
// 采集到的页面只有基本奖励一行，这一页按上游 NexusPHP 表格的写法（合计一格 rowspan 跨过各行）加了一行勋章加成
func TestPtsbao_BonusPerHourTakesTotal(t *testing.T) {
	def := getPtsbaoDef(t)
	page := ptsbaoBonusPage("7.215",
		`<tr><td>基本奖励</td><td>23</td><td>356.82 GB</td><td>203.612</td><td>7.215</td><td>1</td><td>7.215</td>{TOTAL}</tr>`+
			`<tr><td>勋章加成</td><td>1</td><td></td><td></td><td>7.215</td><td>0.5</td><td>3.608</td></tr>`, "10.823", 2)
	doc := FixtureDoc(t, "ptsbao_mybonus_medal", page)
	assert.Equal(t, "10.823", newTestNexusPHPDriver(def).ExtractFieldValuePublic(doc, def.UserInfo.Selectors["bonusPerHour"]))
}

// 走 GetUserInfo 全流程：首页取 ID、用户名与做种、下载数，个人页按 ID 取流量、等级、魔力值与时间，魔力值页取时魔，
// 做种列表（getusertorrentlistajax.php）按开头的「23 条记录 | 总大小：356.82 GB」取做种体积。
func TestPtsbao_GetUserInfo(t *testing.T) {
	def := getPtsbaoDef(t)
	ps := newPtsbaoServer(t, map[string]string{
		"/index.php":                  ptsbaoIndexFixture,
		"/userdetails.php":            ptsbaoUserdetailsFixture,
		"/mybonus.php":                ptsbaoBonusFixture,
		"/getusertorrentlistajax.php": ptsbaoSeedingFixture,
	})

	info, err := ps.site(t).GetUserInfo(context.Background())
	require.NoError(t, err)

	assert.Equal(t, []string{"id=90001"}, ps.query("/userdetails.php"))
	assert.Equal(t, []string{""}, ps.query("/mybonus.php"))
	seedQ := ps.query("/getusertorrentlistajax.php")
	require.Len(t, seedQ, 1)
	q, err := url.ParseQuery(seedQ[0])
	require.NoError(t, err)
	assert.Equal(t, url.Values{"userid": {"90001"}, "type": {"seeding"}}, q)
	assert.Equal(t, "c_secure_pass=demo", ps.cookie("/userdetails.php"))

	cst := v2.CSTLocation
	gib, tib := float64(1<<30), float64(1<<40)
	assert.Equal(t, "90001", info.UserID)
	assert.Equal(t, "fixture_user", info.Username)
	assert.Equal(t, int64(1.25*tib), info.Uploaded)
	assert.Equal(t, int64(380.50*gib), info.Downloaded)
	assert.Equal(t, int64(860.20*gib), info.TrueUploaded)
	assert.Equal(t, int64(840.10*gib), info.TrueDownloaded)
	assert.InDelta(t, 3.364, info.Ratio, 1e-9)
	assert.InDelta(t, 12345.6, info.Bonus, 1e-6)
	assert.InDelta(t, 45678.9, info.SeedingBonus, 1e-6)
	assert.InDelta(t, 7.215, info.BonusPerHour, 1e-9)
	assert.Equal(t, "Power User", info.LevelName)
	assert.Equal(t, 23, info.Seeding)
	assert.Equal(t, 2, info.Leeching)
	assert.Equal(t, int64(356.82*gib), info.SeederSize)
	assert.Equal(t, time.Date(2025, 6, 15, 8, 30, 12, 0, cst).Unix(), info.JoinDate)
	assert.Equal(t, time.Date(2026, 12, 3, 19, 0, 50, 0, cst).Unix(), info.LastAccess)
	assert.Zero(t, info.HnRUnsatisfied, "页面上没有 H&R 计数")
	assert.Equal(t, 2, v2.GuessUserLevelID(&info, def.LevelRequirements))

	// 保号探测：NexusPHP 的分类按个人页「最近动向」记最近访问，不用探测时间兜底
	clock := sitelogin.NewFakeClock(time.Date(2026, 12, 3, 12, 0, 0, 0, time.UTC))
	probe := sitelogin.ClassifyUserInfo(def, info, nil, clock)
	require.Equal(t, sitelogin.OK, probe.Status, probe.Diagnostic)
	require.NotNil(t, probe.LastAccessAt)
	assert.Equal(t, time.Date(2026, 12, 3, 19, 0, 50, 0, cst).Unix(), probe.LastAccessAt.Unix())
}

// Cookie 失效：首页跳到登录页（表单提交到 takelogin.php），报会话过期，不当成取到了空的用户信息
func TestPtsbao_GetUserInfoLoginPage(t *testing.T) {
	ps := newPtsbaoServer(t, map[string]string{
		"/index.php":   ptsbaoLoginFixture,
		"/mybonus.php": ptsbaoLoginFixture,
	})

	_, err := ps.driver(t).GetUserInfo(context.Background())
	require.Error(t, err)
	assert.ErrorIs(t, err, v2.ErrSessionExpired)
}

// 按编号下载：先取详情页，再按「下载」一行的 download.php?id= 带着 Cookie 下载；回的是网页时报错，不当成种子文件。
// 种子里 tracker 的主机 ptsbao.club 认得出是烧包的（做种容量与下载器助手按它归属种子）
func TestPtsbao_Download(t *testing.T) {
	ps := newPtsbaoServer(t, map[string]string{
		"/details.php":  ptsbaoDetailFixture,
		"/download.php": ptsbaoTorrentFile,
	})

	data, err := ps.site(t).Download(context.Background(), "300201")
	require.NoError(t, err)
	assert.Equal(t, ptsbaoTorrentFile, string(data))
	parsed, err := v2.ParseTorrent(data)
	require.NoError(t, err, "下到的要是能解析的种子文件")
	assert.Equal(t, "demo", parsed.Name)
	owner, ok := v2.NewTrackerResolver().Resolve(parsed.Announce)
	assert.True(t, ok)
	assert.Equal(t, "ptsbao", owner)

	assert.Equal(t, []string{"id=300201"}, ps.query("/download.php"))
	assert.Equal(t, "c_secure_pass=demo", ps.cookie("/download.php"))

	bad := newPtsbaoServer(t, map[string]string{
		"/details.php":  ptsbaoDetailFixture,
		"/download.php": ptsbaoLoginFixture,
	})
	_, err = bad.site(t).Download(context.Background(), "300201")
	require.Error(t, err)
	assert.ErrorIs(t, err, v2.ErrNotTorrentFile)
}

// 签到：首页有「[签到得魔力]」入口（attendance.php），魔力值商店也卖补签卡，但签到页和签到回执都没有采集到，
// 看不出点进去是直接签到、要点按钮还是要填验证码。定义标为暂不支持；站点实例也报不支持，签到不发请求
func TestPtsbao_AttendanceUnsupported(t *testing.T) {
	def := getPtsbaoDef(t)
	ok, reason := v2.AttendanceSupport(def)
	assert.False(t, ok)
	assert.Contains(t, reason, "签到回执")

	ps := newPtsbaoServer(t, map[string]string{"/attendance.php": "<html><body>签到成功</body></html>"})
	site := ps.site(t)
	assert.False(t, site.SupportsAttendance())
	_, err := site.Attend(context.Background())
	require.Error(t, err)
	assert.ErrorIs(t, err, v2.ErrAttendanceUnsupported)
	assert.Empty(t, ps.query("/attendance.php"), "不支持时不发签到请求")
}

// H&R：站点装了 H&R（有 myhr.php，规则页写着「如果开启了H&R」），可采集的列表、详情页没有一个种子带 H&R 标记，
// 页头与个人页也没有 H&R 计数：不开整站 H&R，定义里也不写做种时长（单种的要求写在各自的详情页上，pt-tools 读不到）。
// 以后哪个种子带上上游 NexusPHP 的 H&R 图标（<img class="hitandrun">，样本里没有，按上游的写法拼的），列表与详情页都认得出，
// 免费也不会把 H&R 去掉
func TestPtsbao_HR(t *testing.T) {
	def := getPtsbaoDef(t)
	assert.False(t, def.HREnabled)
	assert.False(t, def.HasHRSeedTimeRule())
	assert.Zero(t, def.CalcHRSeedTimeH(50*1024*1024*1024))

	const hrIcon = ` <img class="hitandrun" src="pic/trans.gif" alt="H&amp;R" title="H&amp;R" />`
	rows := []ptsbaoRowSpec{ptsbaoSearchRows[2], ptsbaoSearchRows[5]}
	rows[0].promo += hrIcon
	rows[1].label += hrIcon
	ps := newPtsbaoServer(t, map[string]string{"/torrents.php": ptsbaoSearchPage(rows)})
	items, err := ps.site(t).Search(context.Background(), v2.SearchQuery{})
	require.NoError(t, err)
	require.Len(t, items, 2)
	assert.True(t, items[0].HasHR)
	assert.Equal(t, v2.DiscountFree, items[0].DiscountLevel, "免费不会把 H&R 去掉")
	assert.True(t, items[1].HasHR)

	info := v2.NewNexusPHPParserFromDefinition(def).ParseAll(
		FixtureDoc(t, "ptsbao_detail_hr", ptsbaoDetailPage(ptsbaoDetailPromo, hrIcon)).Selection,
	)
	assert.True(t, info.HasHR)
	assert.Equal(t, v2.Discount2xFree, info.DiscountLevel)
}

// 等级：常见问题「提升和降级又是怎样被执行的呢？」写的升级条件是注册周数、做种积分、下载量与分享率四项都要满足；
// 个人页的等级是英文名（Power User），规则页另写了几个等级的站内名字（妃、贵人、贵妃、皇后……）
func TestPtsbao_LevelRequirements(t *testing.T) {
	reqs := getPtsbaoDef(t).LevelRequirements
	require.NotEmpty(t, reqs)

	assert.Equal(t, 1, v2.GuessUserLevelID(&v2.UserInfo{LevelName: "User"}, reqs))
	assert.Equal(t, 2, v2.GuessUserLevelID(&v2.UserInfo{LevelName: "Power User"}, reqs))
	assert.Equal(t, 3, v2.GuessUserLevelID(&v2.UserInfo{LevelName: "贵人 (Elite User)"}, reqs))
	assert.Equal(t, 6, v2.GuessUserLevelID(&v2.UserInfo{LevelName: "妃"}, reqs))
	assert.Equal(t, 7, v2.GuessUserLevelID(&v2.UserInfo{LevelName: "贵妃"}, reqs), "贵妃不能认成妃")
	assert.Equal(t, 9, v2.GuessUserLevelID(&v2.UserInfo{LevelName: "皇后(Nexus Master)"}, reqs))
	assert.Equal(t, v2.MinVipLevelID, v2.GuessUserLevelID(&v2.UserInfo{LevelName: "客卿"}, reqs))
	assert.Equal(t, v2.MinManagerLevelID+2, v2.GuessUserLevelID(&v2.UserInfo{LevelName: "Moderator"}, reqs))

	// 注册 10 周、下载 130 GB、分享率 1.6、做种积分 50000：够 Power User，Elite User 只差做种积分（还差 30000）
	gib := int64(1 << 30)
	info := &v2.UserInfo{
		LevelName: "Power User", JoinDate: time.Now().Add(-10 * 7 * 24 * time.Hour).Unix(),
		Downloaded: 130 * gib, Uploaded: 208 * gib, Ratio: 1.6, SeedingBonus: 50000,
	}
	progress := v2.CalculateSiteLevelProgress(info, reqs)
	require.NotNil(t, progress)
	require.NotNil(t, progress.NextLevel)
	assert.Equal(t, "Elite User", progress.NextLevel.Name)
	assert.Equal(t, "P8W", progress.NextLevel.Interval)
	assert.Equal(t, "120GB", progress.NextLevel.Downloaded)
	assert.InDelta(t, 1.55, progress.NextLevel.Ratio, 1e-9)
	assert.InDelta(t, 80000, progress.NextLevel.SeedingBonus, 1e-9)
	assert.InDelta(t, 30000, progress.UnmetRequirements["seedingBonus"], 1e-6)
	assert.NotContains(t, progress.UnmetRequirements, "downloaded")
	assert.NotContains(t, progress.UnmetRequirements, "ratio")
	assert.NotContains(t, progress.UnmetRequirements, "interval")
}

func TestPtsbao_Fixtures_NoSecrets(t *testing.T) {
	fixtures := map[string]string{
		"search":      ptsbaoSearchFixture,
		"detail":      ptsbaoDetailFixture,
		"index":       ptsbaoIndexFixture,
		"userdetails": ptsbaoUserdetailsFixture,
		"bonus":       ptsbaoBonusFixture,
		"seeding":     ptsbaoSeedingFixture,
		"login":       ptsbaoLoginFixture,
		"torrent":     ptsbaoTorrentFile,
	}
	for name, data := range fixtures {
		t.Run(name, func(t *testing.T) {
			RequireNoSecrets(t, name, data)
		})
	}
}
