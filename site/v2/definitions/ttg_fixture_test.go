package definitions

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/PuerkitoBio/goquery"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"

	"github.com/sunerpy/pt-tools/internal/sitelogin"
	v2 "github.com/sunerpy/pt-tools/site/v2"
)

func init() {
	RegisterFixtureSuite(FixtureSuite{
		SiteID:   "ttg",
		Search:   testTTGSearch,
		Detail:   testTTGDetail,
		UserInfo: testTTGUserInfo,
	})
}

// --- Fixtures ---
//
// 结构照搬用户提交的采集包（2026-12-11 登录后的中文界面，账号时区 GMT+8）：页头、种子列表的表头与六行、
// 一个免费种子的详情页、用户详情页都是原样的 HTML，删掉了脚本、导航里与本站无关的链接、简述的正文与大部分做种列表。
// 用户名、用户编号、上传者、上传下载与积分这些统计、注册与访问时间换成了虚构的值；「种子链接」里的 passkey 换成
// FAKE_TEST_PASSKEY，签到参数换成假的。积分页与登录页没有采到，是按 PT-depiler 的定义与这一系程序的写法编的，
// 测试里另有说明。

const ttgFixtureCookie = "uid=12345; pass=fakepass0001"

// ttgSignLink 是页头还没签到时那一格的内容；签过以后站点把它换成 ttgSignedBox 这样的文字。
const (
	ttgSignLink  = `<a href="#" id="signed" data-signed="1"><b style="color:red;">签到</b></a>`
	ttgSignedBox = `<b style="color:green;">已签到</b>`
)

// ttgFixtureHeader 是登录以后每一页的页头：用户链接、签到那一格、退出链接与第二行的统计（title 是精确到 0.01 MB 的值）。
func ttgFixtureHeader(sign, ratio, uploadedTitle, uploaded, downloadedTitle, downloaded string) string {
	return `<table cellpadding="4" cellspacing="1" border="0" style="width:100%; min-width:1126px;"> <tbody><tr><td><table style="width:100%" cellspacing="0" cellpadding="0" border="0"> <tbody><tr> <td class="bottom" align="left"> <span class="smallfont">欢迎回来，<b><a href="/userdetails.php?id=12345">fixture_user</a></b> &nbsp;&nbsp;&nbsp; [<span id="sp_signed">` + sign + `</span>]&nbsp;&nbsp;&nbsp;[<a href="/donate.php">捐助</a>] &nbsp;&nbsp;&nbsp;[<a href="/my.php">控制面板</a>] &nbsp;&nbsp;&nbsp;[<a href="/bookmarks.php">收藏夹</a>] &nbsp;&nbsp;&nbsp;[<a href="/invite.php">邀请：<span id="invites">0</span></a>] &nbsp;&nbsp;&nbsp;[<a href="/rsstools.php">RSS订阅</a>] &nbsp;&nbsp;&nbsp;[<a href="/logout.php">退出</a>]<br> <font color="1900D1">分享率 :</font> ` + ratio + `&nbsp;&nbsp;<font color="green">上传量 : </font> <font color="black"><a href="#" data-noop="1" title="` + uploadedTitle + `">` + uploaded + `</a></font>&nbsp;&nbsp;<font color="darkred">下载量 :</font> <font color="black"><a href="#" data-noop="1" title="` + downloadedTitle + `">` + downloaded + `</a></font>&nbsp;&nbsp;&nbsp;&nbsp;<font color="1900D1">做种活动 :&nbsp;</font></span> <img alt="做种中" title="做种中" src="/pic/arrowup.gif">&nbsp;<font color="black"><span class="smallfont">3</span></font>&nbsp;&nbsp;<img alt="下载中" title="下载中" src="/pic/arrowdown.gif">&nbsp;<font color="black"><span class="smallfont">1</span></font>&nbsp;&nbsp;<font color="A83838">HP:&nbsp;</font>5&nbsp;&nbsp;积分 : <a href="/mybonus.php">12345.67</a>&nbsp;&nbsp;<a href="/mall.php"><b style="color:#FF8000;">积分商城</b></a> </td> <td class="bottom" align="right"> <a href="?id=12345&amp;changelang=8"><img src="/pic/flag/china.gif" width="16" height="10" title="中文(Chinese)" border="0" alt="中文"></a> <span class="smallfont">当前时间 : 16:55<br> <span class="smallfont"><a href="/messages.php?action=viewmailbox&amp;box=1"><img height="14px" style="border:none" alt="inbox" title="inbox (no new messages)" src="/pic/pn_inbox.gif"></a> 7 (0 <b>新</b>)</span></span></td></tr></tbody></table>
</td></tr></tbody></table>`
}

// ttgSignedScript 是每一页底部的签到脚本（参数是假的）。
const ttgSignedScript = `<script type="text/javascript">
  $(document).ready(function(){
    $(document).on("click", "a[data-signed]", function(e){
        e.preventDefault();
        $.post("/signed.php", {signed_timestamp: "1796978877", signed_token: "FAKE_SIGNED_TOKEN"}, function(data) {
            $('#sp_signed').html("<b style=\"color:green;\">已签到</b>");
            alert(data);
        });
    });
  });
</script>`

// ttgFixturePage 是登录以后的一页：标题、页头（sign 是签到那一格）、正文、页底的脚本。
func ttgFixturePage(title, sign, body string) string {
	return `<!DOCTYPE html>
<html><head><meta http-equiv="Content-Type" content="text/html; charset=utf-8"><title>` + title + `</title>
<link type="image/x-icon" href="/favicon.ico" rel="icon"></head>
<body>
` + ttgFixtureHeader(sign, "2048.000", "1,048,576.00 MB", "1.000 TB", "512.00 MB", "512.00 MB") + `
<table class="mainouter" border="1" cellspacing="0" cellpadding="10" id="main_table"> <tbody><tr><td align="center" class="outer" style="padding-top: 20px; padding-bottom: 20px">
` + body + `
</td></tr></tbody></table>
` + ttgSignedScript + `
</body></html>`
}

const ttgSearchForm = `<form action="browse.php" method="get" data-browse-search=""><input name="search_field" autocomplete="off" id="s_input" class="s_input" type="text" value=""><input type="hidden" name="c" value="M"></form>`

const ttgSearchPager = `<p align="center"><b>&lt;&lt;&nbsp;上页</b>&nbsp;&nbsp;&nbsp;&nbsp;&nbsp;&nbsp;<a href="browse.php?search_field=&amp;c=M&amp;&amp;page=1&amp;"><b>下页&nbsp;&gt;&gt;</b></a><br><b>1&nbsp;-&nbsp;100</b> | <a href="browse.php?search_field=&amp;c=M&amp;&amp;page=1&amp;"><b>101&nbsp;-&nbsp;200</b></a></p>`

// ttgSearchHeaderRow 是列表的表头：Rating、Views、Hits 三列在页面里是注释掉的（原样保留）。
const ttgSearchHeaderRow = `<table id="torrent_table" border="1" cellspacing="0" cellpadding="5" width="98%" style="width: 90%;"> <tbody><tr> <td class="colhead" align="center" width="1%">类别</td> <td class="colhead" align="left"><a href="/browse.php?c=M&amp;sort=1&amp;type=asc" style="color:#FFFFFF">名称</a></td> <!--<td class="heading" align=left>DL</td>--> <td class="colhead" align="right"><a href="/browse.php?c=M&amp;sort=2&amp;type=desc" style="color:#FFFFFF">文件</a></td> <td class="colhead" align="right"><a href="/browse.php?c=M&amp;sort=3&amp;type=desc" style="color:#FFFFFF">评论</a></td> <!--<td class="colhead" align="center">Rating</td>--> <td class="colhead" align="center"><a href="/browse.php?c=M&amp;sort=4&amp;type=desc" style="color:#FFFFFF">添加于</a></td> <td class="colhead" align="center">TTL</td> <td class="colhead" align="center"><a href="/browse.php?c=M&amp;sort=5&amp;type=desc" style="color:#FFFFFF">大小</a></td> <!--<td class="colhead" align="right">Views</td>--> <!--<td class="colhead" align="right">Hits</td>--> <td class="colhead" align="center"><a href="/browse.php?c=M&amp;sort=6&amp;type=desc" style="color:#FFFFFF">完成</a></td> <td class="colhead" align="right"><a href="/browse.php?c=M&amp;sort=7&amp;type=desc" style="color:#FFFFFF">做种/下载</a></td> <td class="colhead" align="center"><a href="/browse.php?c=M&amp;sort=9&amp;type=desc" style="color:#FFFFFF">上传者</a></td> </tr>`

// ttgSearchRows 是列表上的六行：30%、免费（带结束时间）、50%、禁转 + H&R、两个没有优惠的。
var ttgSearchRows = []string{
	`<tr class="hover_hr forcesticky" id="844018"> <td align="center" style="padding: 0px"><a href="/browse.php?c=M&amp;search_field=category:%22%E7%94%B5%E5%BD%B11080i%2Fp%22"><img border="0" src="/pic/cate/cate_m1080p.png" alt="电影1080i/p" style="margin:2px;"></a></td> <td align="left"><div class="name_left"><img src="/pic/headtopic.gif" alt="置顶">&nbsp;<a href="/t/844018/"><b>Mumu 2025 1080p BluRay x265 10bit-WiKi <br><span style="font-weight:normal;border">不说话的爱「内封中字」</span> </b></a> &nbsp;<img src="/pic/ico_30.gif" border="0" align="absbottom" alt="30%"></div><div class="name_right"><span style="line-height:100%;"><img style="width: 16px;margin:0 2px 0 0;" src="/pic/ck_que.png" border="0"><a class="dl_a" href="/dl/844018/954"><img class="dl_img" src="/pic/dl.gif" border="0" alt="下载种子文件" title="下载种子文件"></a><a href="#" class="bookmark" tid="844018"><img border="0" src="/pic/bookmark.gif" alt="收藏" title="收藏"></a></span><br><img src="/pic/IMDb.png" border="0" style="vertical-align:text-bottom;margin:2px 2px 0 0;" alt="IMDb"><span class="imdb_rate"><a href="https://www.imdb.com/title/tt35635579/">7.3</a></span></div><div style="clear:both;"></div></td> <td align="right"><b><a href="/details.php?id=844018&amp;hit=1&amp;filelist=1">3</a></b></td> <td align="right">0</td> <td align="center"><nobr>2026-12-10<br>21:49:50</nobr></td> <td align="center">18<br>小时</td> <td align="center">5.90<br>GB</td> <td align="center">342<br>次</td> <td align="right"><b><a href="/details.php?id=844018&amp;hit=1&amp;toseeders=1"><font color="#000000">233</font></a></b>/ <b><a href="/details.php?id=844018&amp;hit=1&amp;todlers=1">7</a></b></td> <td align="center"><a href="/userdetails.php?id=54321"><b>uploader_a</b></a></td> </tr>`,
	`<tr class="hover_hr sticky" id="843981"> <td align="center" style="padding: 0px"><a href="/browse.php?c=M&amp;search_field=category:%22BluRay%E5%8E%9F%E7%9B%98%22"><img border="0" src="/pic/cate/cate_mbluray.png" alt="BluRay原盘" style="margin:2px;"></a></td> <td align="left"><div class="name_left"><img src="/pic/headtopic.gif" alt="置顶">&nbsp;<a href="/t/843981/"><b>Zakken! 2026 1080p JPN Blu-ray AVC DTS-HD MA 5 1-Nazuna <br><span style="font-weight:normal;border">杂草研！ / ザッケン！</span> 自购日版原盘</b></a> &nbsp;<img src="/pic/ico_free.gif" border="0" align="absbottom" alt="free">&nbsp; <span data-freeleech-msg="Freeleech将持续到2026年12月11日22点08分,加油呀~" style="font-size:12px">剩余&nbsp;5 小时 </span></div><div class="name_right"><span style="line-height:100%;"><img style="width: 16px;margin:0 2px 0 0;" src="/pic/ck_que.png" border="0"><a class="dl_a" href="/dl/843981/4020"><img class="dl_img" src="/pic/dl.gif" border="0" alt="下载种子文件" title="下载种子文件"></a><a href="#" class="bookmark" tid="843981"><img border="0" src="/pic/bookmark.gif" alt="收藏" title="收藏"></a></span><br><img src="/pic/IMDb.png" border="0" style="vertical-align:text-bottom;margin:2px 2px 0 0;" alt="IMDb"><span class="imdb_rate"><a href="https://www.imdb.com/title/tt41635271/">0.0</a></span></div><div style="clear:both;"></div></td> <td align="right"><b><a href="/details.php?id=843981&amp;hit=1&amp;filelist=1">98</a></b></td> <td align="right">0</td> <td align="center"><nobr>2026-12-10<br>13:36:46</nobr></td> <td align="center">27<br>小时</td> <td align="center">41.70<br>GB</td> <td align="center">111<br>次</td> <td align="right"><b><a href="/details.php?id=843981&amp;hit=1&amp;toseeders=1"><font color="#000000">68</font></a></b>/ <b><a href="/details.php?id=843981&amp;hit=1&amp;todlers=1">9</a></b></td> <td align="center"><b>[匿名用户]</b></td> </tr>`,
	`<tr class="hover_hr sticky" id="843965"> <td align="center" style="padding: 0px"><a href="/browse.php?c=M&amp;search_field=category:%22%E9%9F%A9%E5%89%A7%E5%8C%85%22"><img border="0" src="/pic/cate/cate_hjb.png" alt="韩剧包" style="margin:2px;"></a></td> <td align="left"><div class="name_left"><img src="/pic/headtopic.gif" alt="置顶">&nbsp;<a href="/t/843965/"><b>HOY 77 Guardian The Lonely and Great God 2016 COMPLETE 1080i HDTV H264-NGB <br><span style="font-weight:normal;border">HOY 77 孤单又灿烂的神：鬼怪 / 灿烂的守护神：鬼怪(台) / 孤独又灿烂的神 全27集</span> 粤韩双语 | 繁体硬字幕</b></a> &nbsp;<img title="0" src="/pic/ico_half.gif" border="0" align="absbottom" alt="50%"></div><div class="name_right"><span style="line-height:100%;"><img style="width: 16px;margin:0 2px 0 0;" src="/pic/ck_que.png" border="0"><a class="dl_a" href="/dl/843965/7468"><img class="dl_img" src="/pic/dl.gif" border="0" alt="下载种子文件" title="下载种子文件"></a><a href="#" class="bookmark" tid="843965"><img border="0" src="/pic/bookmark.gif" alt="收藏" title="收藏"></a></span><br><img src="/pic/IMDb.png" border="0" style="vertical-align:text-bottom;margin:2px 2px 0 0;" alt="IMDb"><span class="imdb_rate"><a href="https://www.imdb.com/title/tt5994364/">8.5</a></span></div><div style="clear:both;"></div></td> <td align="right"><b><a href="/details.php?id=843965&amp;hit=1&amp;filelist=1">27</a></b></td> <td align="right">0</td> <td align="center"><nobr>2026-12-10<br>11:06:16</nobr></td> <td align="center">29<br>小时</td> <td align="center">52.89<br>GB</td> <td align="center">185<br>次</td> <td align="right"><b><a href="/details.php?id=843965&amp;hit=1&amp;toseeders=1"><font color="#000000">82</font></a></b>/ <b><a href="/details.php?id=843965&amp;hit=1&amp;todlers=1">2</a></b></td> <td align="center"><b>[匿名用户]</b></td> </tr>`,
	`<tr class="hover_hr sticky" id="844008"> <td align="center" style="padding: 0px"><a href="/browse.php?c=M&amp;search_field=category:%22%E7%94%B5%E5%BD%B1DVDRip%22"><img border="0" src="/pic/cate/cate_mdvd.png" alt="电影DVDRip" style="margin:2px;"></a></td> <td align="left"><div class="name_left"><img src="/pic/headtopic.gif" alt="置顶">&nbsp;<span class="browse excl"><b>禁转</b></span><a href="/t/844008/"><b>レガッタ 君といた永遠 DISC 1<br><span style="font-weight:normal;border"></span>速水もこみち・相武紗季・松田翔太・若槻千夏 下載前請先留意內文說明 請自覺做種</b></a> &nbsp;<img title="Hit and Run" src="/pic/hit_run.gif" border="0" align="absbottom"></div><div class="name_right"><span style="line-height:100%;"><img style="width: 16px;margin:0 2px 0 0;" src="/pic/ck_que.png" border="0"><a class="dl_a" href="/dl/844008/5671"><img class="dl_img" src="/pic/dl.gif" border="0" alt="下载种子文件" title="下载种子文件"></a><a href="#" class="bookmark" tid="844008"><img border="0" src="/pic/bookmark.gif" alt="收藏" title="收藏"></a></span></div><div style="clear:both;"></div></td> <td align="right">1</td> <td align="right">0</td> <td align="center"><nobr>2026-12-10<br>21:00:14</nobr></td> <td align="center">19<br>小时</td> <td align="center">3.42<br>GB</td> <td align="center">9<br>次</td> <td align="right"><b><a href="/details.php?id=844008&amp;hit=1&amp;toseeders=1"><font color="#000000">4</font></a></b>/ 0</td> <td align="center"><a href="/userdetails.php?id=54321"><b>uploader_a</b></a></td> </tr>`,
	`<tr class="hover_hr sticky" id="843960"> <td align="center" style="padding: 0px"><a href="/browse.php?c=M&amp;search_field=category:%22BluRay%E5%8E%9F%E7%9B%98%22"><img border="0" src="/pic/cate/cate_mbluray.png" alt="BluRay原盘" style="margin:2px;"></a></td> <td align="left"><div class="name_left"><img src="/pic/headtopic.gif" alt="置顶">&nbsp;<a href="/t/843960/"><b>Sense and Sensibility 2026 1080p USA Blu-ray AVC TrueHD 7.1-TMT <br><span style="font-weight:normal;border">理智与情感 / 理智与感情(港) / Sense and Sensibility | 类别：剧情 爱情 </span></b></a> </div><div class="name_right"><span style="line-height:100%;"><img style="width: 16px;margin:0 2px 0 0;" src="/pic/ck_que.png" border="0"><a class="dl_a" href="/dl/843960/3092"><img class="dl_img" src="/pic/dl.gif" border="0" alt="下载种子文件" title="下载种子文件"></a><a href="#" class="bookmark" tid="843960"><img border="0" src="/pic/bookmark.gif" alt="收藏" title="收藏"></a></span><br><img src="/pic/IMDb.png" border="0" style="vertical-align:text-bottom;margin:2px 2px 0 0;" alt="IMDb"><span class="imdb_rate"><a href="https://www.imdb.com/title/tt13609648/">7.1</a></span></div><div style="clear:both;"></div></td> <td align="right"><b><a href="/details.php?id=843960&amp;hit=1&amp;filelist=1">254</a></b></td> <td align="right">0</td> <td align="center"><nobr>2026-12-10<br>09:14:13</nobr></td> <td align="center">31<br>小时</td> <td align="center">39.07<br>GB</td> <td align="center">36<br>次</td> <td align="right"><b><a href="/details.php?id=843960&amp;hit=1&amp;toseeders=1"><font color="#000000">25</font></a></b>/ <b><a href="/details.php?id=843960&amp;hit=1&amp;todlers=1">3</a></b></td> <td align="center"><a href="/userdetails.php?id=54321"><b>uploader_a</b></a></td> </tr>`,
	`<tr class="hover_hr sticky" id="843956"> <td align="center" style="padding: 0px"><a href="/browse.php?c=M&amp;search_field=category:%22BluRay%E5%8E%9F%E7%9B%98%22"><img border="0" src="/pic/cate/cate_mbluray.png" alt="BluRay原盘" style="margin:2px;"></a></td> <td align="left"><div class="name_left"><img src="/pic/headtopic.gif" alt="置顶">&nbsp;<a href="/t/843956/"><b>Verity 2026 1080p Blu-ray AVC TrueHD 7.1-BAKED <br><span style="font-weight:normal;border">不存在的罪人 / 维瑞蒂 / 维丽蒂 | 类别：剧情 悬疑 惊悚 犯罪</span></b></a> </div><div class="name_right"><span style="line-height:100%;"><img style="width: 16px;margin:0 2px 0 0;" src="/pic/ck_que.png" border="0"><a class="dl_a" href="/dl/843956/2718"><img class="dl_img" src="/pic/dl.gif" border="0" alt="下载种子文件" title="下载种子文件"></a><a href="#" class="bookmark" tid="843956"><img border="0" src="/pic/bookmark.gif" alt="收藏" title="收藏"></a></span><br><img src="/pic/IMDb.png" border="0" style="vertical-align:text-bottom;margin:2px 2px 0 0;" alt="IMDb"><span class="imdb_rate"><a href="https://www.imdb.com/title/tt32261958/">6.0</a></span></div><div style="clear:both;"></div></td> <td align="right"><b><a href="/details.php?id=843956&amp;hit=1&amp;filelist=1">189</a></b></td> <td align="right">0</td> <td align="center"><nobr>2026-12-10<br>08:32:11</nobr></td> <td align="center">32<br>小时</td> <td align="center">37.62<br>GB</td> <td align="center">29<br>次</td> <td align="right"><b><a href="/details.php?id=843956&amp;hit=1&amp;toseeders=1"><font color="#000000">20</font></a></b>/ <b><a href="/details.php?id=843956&amp;hit=1&amp;todlers=1">3</a></b></td> <td align="center"><a href="/userdetails.php?id=54321"><b>uploader_a</b></a></td> </tr>`,
}

func ttgSearchPage(rows ...string) string {
	return ttgFixturePage("TTG", ttgSignLink, ttgSearchForm+ttgSearchPager+ttgSearchHeaderRow+strings.Join(rows, "\n")+`</tbody></table>`+ttgSearchPager)
}

// ttgFreeSentence 是站点在免费种子的简述末尾加的一句（优惠图标 + 红字）。
const ttgFreeSentence = `<img class="topic" border="0" src="/pic/ico_free.gif" referrerpolicy="no-referrer" style="width: 35px; height: 12px;"> <font color="red">本种子限时不计流量（Freeleech）下载！在限定时间内只计算上传流量，下载不计。离过期时间还有5 小时 ，到期时间为2026-12-11 22:08</font>`

// ttgDetailPage 是种子 843981 的详情页；promo 是简述末尾的优惠说明（没有优惠时为空）。
func ttgDetailPage(promo string) string {
	return ttgFixturePage(`TTG :: 种子 "Zakken! 2026 1080p JPN Blu-ray AVC DTS-HD MA 5 1-Nazuna [杂草研！ / ザッケン！] 自购日版原盘" 的详情`, ttgSignLink,
		`<h1>Zakken! 2026 1080p JPN Blu-ray AVC DTS-HD MA 5 1-Nazuna [杂草研！ / ザッケン！] 自购日版原盘</h1> <table width="750" border="1" cellspacing="0" cellpadding="5"> <tbody><tr><td class="rowhead" nowrap="">下载种子文件</td><td width="99%" align="left"><img src="/pic/bittorrent.gif" alt="Bittorent"> <a class="index" href="/dl/843981/zip/4593">[TTG] [BDMV][261125][ASBD-1304] ザッケン！.zip</a><br><img src="/pic/zip_file.gif"> <a class="index" href="/dl/843981/587">[TTG] [BDMV][261125][ASBD-1304] ザッケン！.torrent</a></td></tr><tr><td class="heading" valign="top" align="right" nowrap="">种子链接</td><td valign="top" align="left"><a href="https://totheglory.im/dl/843981/FAKE_TEST_PASSKEY">点击复制到剪切板</a><br><span style="color:red;margin-top:5px;"><b>此链接包含个人passkey，请勿泄露。</b></span></td></tr> <tr><td class="heading" valign="top" align="right" nowrap="">加入收藏</td><td valign="top" align="left"><a href="#" class="bookmark" data-bookmark="1" data-tid="843981">收藏</a></td></tr> <tr><td class="heading" valign="top" align="right" nowrap=""><img src="/pic/minus.gif" id="pict_d">&nbsp;<span id="t_d">简述</span></td><td valign="top" align="left"><div id="kt_d"><font size="4">◎片 名 杂草研！<br>◎年 代 2026</font><br><br>`+promo+`</div></td></tr> <tr><td class="heading" valign="top" align="right" nowrap="">类型</td><td valign="top" align="left">BluRay原盘</td></tr> <tr><td class="heading" valign="top" align="right" nowrap="">尺寸</td><td valign="top" align="left">41.70 GB (44,773,061,281 字节)</td></tr> <tr><td class="heading" valign="top" align="right" nowrap="">文件数<br><a href="/details.php?id=843981&amp;filelist=1#filelist" class="sublink">[完整列表]</a></td><td valign="top" align="left">98 文件</td></tr> <tr><td class="heading" valign="top" align="right" nowrap="">上传者</td><td valign="top" align="left"><b>[匿名用户]</b></td></tr> <tr><td class="heading" valign="top" align="right" nowrap="">IMDb</td><td valign="top" align="left"><a href="https://www.imdb.com/title/tt41635271">0.0</a></td></tr> <tr><td class="heading" valign="top" align="right" nowrap="">做种活动</td><td valign="top" align="left">2026-12-10 13:36:46，最近活动0:08 前</td></tr> <tr><td class="heading" valign="top" align="right" nowrap="">下载/查看数</td><td valign="top" align="left">186 / 1。完成下载：<b>111</b> 次，总流量：<b>6.914 TB</b></td></tr> <tr><td class="heading" valign="top" align="right" nowrap="">活跃用户<br><a id="dllist" href="/details.php?id=843981&amp;dllist=1#seeders" class="sublink">[完整列表]</a></td><td valign="top" align="left"><span id="dlstatus">68 做种者，9 下载者 = 77 活跃用户</span><div id="dllist_table"></div></td></tr> </tbody></table>`)
}

const ttgSeedingTableHead = `<tr><td class="colhead" align="center">类型</td><td class="colhead">名称</td><td class="colhead" align="center">TTL</td><td class="colhead" align="center">尺寸</td><td class="colhead" align="right">做种者</td><td class="colhead" align="right">下载者</td><td class="colhead" align="center">上传量</td> <td class="colhead" align="center">下载量</td><td class="colhead" align="center">分享率</td></tr>`

// ttgUserDetailPage 是自己的用户详情页；hrRows 是「HR记录」表里表头以下的行（样本里是空表）。
func ttgUserDetailPage(hrRows string) string {
	return ttgFixturePage("TTG :: fixture_user 的详情", ttgSignLink, `<p><table class="main" border="0" cellspacing="0" cellpadding="0"><tbody><tr><td class="embedded"><h1 style="margin:0px">fixture_user</h1></td></tr></tbody></table></p> <table class="main" width="1024" border="0" cellspacing="0" cellpadding="0"><tbody><tr><td class="embedded"> <table width="100%" border="1" cellspacing="0" cellpadding="5"> <tbody>
<tr><td class="rowhead">注册日期</td><td align="left">2024-05-06 07:08:09</td></tr>
<tr><td class="rowhead">上次访问</td><td align="left">2026-12-11 16:55:16</td></tr>
<tr><td class="rowhead">网络地址</td><td align="left"><span class="" title="美国">192.0.2.1 - 美国</span></td></tr>
<tr> <td class="rowhead">上传量</td> <td align="left">1.000 TB</td> </tr>
<tr> <td class="rowhead">下载量</td> <td align="left">512.00 MB</td> </tr>
<tr><td class="rowhead" style="vertical-align: middle">做种/下载时间比率</td><td align="left" valign="center" style="padding-top: 1px; padding-bottom: 0px; vertical-align: middle"><font color="#000000">34.256</font>&nbsp;&nbsp;<img src="pic/smilies/w00t.gif">&nbsp;&nbsp;[做种时间: 22 天 11 小时 45 分钟 , 下载时间: 6 天 11 小时 36 分钟 ]</td></tr>
<tr><td class="rowhead">HP</td><td align="left">5</td></tr>
<tr><td class="rowhead">等级</td><td align="left">GigaByte</td></tr>
<tr><td class="rowhead">邀请</td><td align="left"><a href="/inviterecover.php?uid=12345">查看/回收</a></td></tr>
<tr><td class="rowhead" nowrap="">积分</td><td align="left">12345.67</td></tr>
<tr><td class="rowhead" nowrap="">种子评论数</td><td align="left">0</td></tr>
<tr valign="top"><td class="rowhead">当前上传<a href="javascript: klappe_news('a2')"><br><img border="0" src="/pic/viewinfo.gif" id="pica" alt="[显示/隐藏]" title="显示/隐藏"></a></td><td align="left"><div id="ka2" style="display: none;"><table class="main" border="1" cellspacing="0" cellpadding="5"><tbody>`+ttgSeedingTableHead+`
<tr><td style="padding: 0px"><img src="pic/cate/cate_m2160p.png" alt="影视2160p"></td> <td><a href="details.php?id=839504&amp;hit=1"><b>Lurk 2008 S01 Complete 2160p WEB-DL HQ H{@}265 10bit AAC-UBWEB [潜伏 | 全30集](<b style="color: rgb(255, 153, 0);">匿</b>)</b></a></td><td align="center">1059<br>小时</td><td align="center">121.89<br>GB</td><td align="right">3</td><td align="right">0</td><td align="center">0.00<br>kB</td> <td align="center">0.00<br>kB</td><td align="center">---</td></tr>
<tr><td style="padding: 0px"><img src="pic/cate/cate_m1080p.png" alt="电影1080i/p"></td> <td><a href="details.php?id=663657&amp;hit=1"><b>The Reader 2008 BluRay 1080p x265 10bit AC3 MNHD-FRDS [为爱朗读(台)](<b style="color: rgb(255, 153, 0);">匿</b>)</b></a></td><td align="center">22584<br>小时</td><td align="center">4.01<br>GB</td><td align="right">1,011</td><td align="right">0</td><td align="center">0.00<br>kB</td> <td align="center">0.00<br>kB</td><td align="center">---</td></tr>
<tr><td style="padding: 0px"><img src="pic/cate/cate_m1080p.png" alt="电影1080i/p"></td> <td><a href="details.php?id=822430&amp;hit=1"><b>Love 2015 1080p BluRay x265 10bit DDP 5{@}1 MNHD-FRDS [爱恋](<b style="color: rgb(255, 153, 0);">匿</b>)</b></a></td><td align="center">3930<br>小时</td><td align="center">8.42<br>GB</td><td align="right">189</td><td align="right">0</td><td align="center">36.53<br>MB</td> <td align="center">0.00<br>kB</td><td align="center">Inf.</td></tr>
</tbody></table></div></td></tr>
<tr valign="top"><td class="rowhead">当前下载<a href="javascript: klappe_news('a3')"><br><img border="0" src="/pic/viewinfo.gif" id="pica" alt="[显示/隐藏]" title="显示/隐藏"></a></td><td align="left"><div id="ka3" style="display: none;"><table class="main" border="1" cellspacing="0" cellpadding="5"><tbody>`+ttgSeedingTableHead+`
<tr><td style="padding: 0px"><img src="pic/cate/cate_hjb.png" alt="韩剧包"></td> <td><a href="details.php?id=844128&amp;hit=1"><b>Spooky in Love 2026 S01 1080p NF WEB-DL AAC2{@}0 H{@}264-SCOPE [毛骨悚然的恋爱 全12集](<b style="color: rgb(255, 153, 0);">匿</b>)</b></a></td><td align="center">0<br>小时</td><td align="center">27.78<br>GB</td><td align="right">1</td><td align="right">6</td><td align="center">0.00<br>kB</td> <td align="center">0.00<br>kB</td><td align="center">---</td></tr>
</tbody></table></div></td></tr>
<tr valign="top"><td class="rowhead"><a name="hr"></a>HR记录<a href="javascript: klappe_news('a5')"><br><img border="0" src="/pic/viewinfo.gif" id="pica" alt="[显示/隐藏]"></a></td><td align="left"><div id="ka5" style="display: none;"><table class="main" border="1" cellspacing="0" cellpadding="5"><tbody><tr><td class="colhead" align="center">类型</td><td class="colhead">名称</td><td class="colhead" align="center">开始</td><td class="colhead" align="center">做种时间</td><td class="colhead" align="center">累计时间</td><td class="colhead" align="right">做种者</td><td class="colhead" align="right">下载者</td><td class="colhead" align="center">上传量</td> <td class="colhead" align="center">下载量</td><td class="colhead" align="center">分享率</td><td class="colhead" align="center">HR检测</td></tr> `+hrRows+`</tbody></table> </div></td></tr>
</tbody></table> </td></tr></tbody></table>`)
}

// ttgBonusPage 是积分页。没有采到样本：按 PT-depiler 的 TTG 定义（td.rowhead「总计」的下一格，第一个数是每小时的积分）编的。
const ttgBonusBody = `<table width="100%" border="1" cellspacing="0" cellpadding="5"><tbody>
<tr><td class="rowhead">做种数量积分</td><td align="left">1.20</td></tr>
<tr><td class="rowhead">总计</td><td align="left">6.50 积分/小时</td></tr>
</tbody></table>`

// ttgLoginPage 是登录页。没有采到样本：按这一系程序的登录表单（提交到 takelogin.php）编的。
const ttgLoginPage = `<!DOCTYPE html><html><head><title>TTG :: 登录</title></head><body>
<form method="post" action="takelogin.php"><input type="text" name="username"><input type="password" name="password"><input type="submit" value="登录"></form>
</body></html>`

const ttgFakeTorrent = "d8:announce22:https://example.invalid4:infod6:lengthi1e4:name4:fake12:piece lengthi16384e6:pieces20:aaaaaaaaaaaaaaaaaaaaee"

// --- Test helpers ---

type ttgRecorded struct {
	method, path, query, cookie string
	form                        url.Values
	header                      http.Header
}

func ttgServer(t *testing.T, pages map[string]http.HandlerFunc) (*httptest.Server, func() []ttgRecorded) {
	t.Helper()
	var mu sync.Mutex
	var got []ttgRecorded
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		rec := ttgRecorded{method: r.Method, path: r.URL.Path, query: r.URL.RawQuery, cookie: r.Header.Get("Cookie"), header: r.Header.Clone()}
		if r.Method == http.MethodPost {
			_ = r.ParseForm()
			rec.form = r.PostForm
		}
		mu.Lock()
		got = append(got, rec)
		mu.Unlock()
		if h, ok := pages[r.Method+" "+r.URL.Path]; ok {
			h(w, r)
			return
		}
		if h, ok := pages[r.URL.Path]; ok {
			h(w, r)
			return
		}
		w.WriteHeader(http.StatusNotFound)
	}))
	t.Cleanup(srv.Close)
	return srv, func() []ttgRecorded {
		mu.Lock()
		defer mu.Unlock()
		return append([]ttgRecorded(nil), got...)
	}
}

func ttgPage(t *testing.T, name, html string) http.HandlerFunc {
	t.Helper()
	RequireNoSecrets(t, name, html)
	return func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(html))
	}
}

// ttgPages 依次回几页（同一个地址打开多次，例如签到前后的控制面板）；回完以后一直回最后一页。
func ttgPages(t *testing.T, name string, htmls ...string) http.HandlerFunc {
	t.Helper()
	for _, h := range htmls {
		RequireNoSecrets(t, name, h)
	}
	var mu sync.Mutex
	n := 0
	return func(w http.ResponseWriter, _ *http.Request) {
		mu.Lock()
		i := n
		if n < len(htmls)-1 {
			n++
		}
		mu.Unlock()
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(htmls[i]))
	}
}

func ttgStatus(code int, body string) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(code)
		_, _ = w.Write([]byte(body))
	}
}

func ttgNoPageDelay(t *testing.T) {
	t.Helper()
	old := ttgPageDelay
	ttgPageDelay = 0
	t.Cleanup(func() { ttgPageDelay = old })
}

var ttgFixtureNow = time.Date(2026, 12, 11, 16, 55, 0, 0, v2.CSTLocation)

func newTTGTestDriver(baseURL string) (*ttgDriver, v2.Site) {
	d := newTTGDriver(ttgDriverConfig{BaseURL: baseURL, Cookie: ttgFixtureCookie, SiteID: "ttg", Now: func() time.Time { return ttgFixtureNow }})
	return d, v2.NewBaseSite(d, v2.BaseSiteConfig{ID: "ttg", Name: "TTG", Kind: v2.SiteTTG, RateLimit: 100, RateBurst: 100})
}

// ttgFixedClock 把工厂建出来的驱动的「现在」固定成 ttgFixtureNow（与页头的「当前时间 : 16:55」对得上）。
func ttgFixedClock(t *testing.T) {
	t.Helper()
	old := ttgNow
	ttgNow = func() time.Time { return ttgFixtureNow }
	t.Cleanup(func() { ttgNow = old })
}

// newTTGFactorySite 用站点定义的 CreateDriver 建站点（生产的工厂与凭据入口）。
func newTTGFactorySite(t *testing.T, baseURL string) v2.Site {
	t.Helper()
	ttgFixedClock(t)
	opts, err := json.Marshal(v2.TTGOptions{Cookie: ttgFixtureCookie})
	require.NoError(t, err)
	site, err := TTGDefinition.CreateDriver(v2.SiteConfig{
		ID: "ttg", Name: "TTG", BaseURL: baseURL, Options: opts, RateLimit: 100, RateBurst: 100,
	}, zap.NewNop())
	require.NoError(t, err)
	return site
}

// ttgSize 是 v × 2^shift 字节（运行时算，和驱动一样截掉小数）。
func ttgSize(v float64, shift uint) int64 {
	return int64(v * float64(uint64(1)<<shift))
}

func ttgCST(y int, m time.Month, d, h, mi, s int) time.Time {
	return time.Date(y, m, d, h, mi, s, 0, v2.CSTLocation)
}

// --- Suite: Search ---

func testTTGSearch(t *testing.T) {
	srv, requests := ttgServer(t, map[string]http.HandlerFunc{
		"/browse.php": ttgPage(t, "ttg_search", ttgSearchPage(ttgSearchRows...)),
	})
	site := newTTGFactorySite(t, srv.URL)
	items, err := site.Search(context.Background(), v2.SearchQuery{Keyword: "Zakken"})
	require.NoError(t, err)

	reqs := requests()
	require.Len(t, reqs, 1)
	assert.Equal(t, "/browse.php", reqs[0].path)
	assert.Equal(t, url.Values{"search_field": {"Zakken"}, "c": {"M"}}, ttgQuery(t, reqs[0].query), "不写区时搜影视&音乐")
	assert.Equal(t, ttgFixtureCookie, reqs[0].cookie)

	require.Len(t, items, 6)
	byID := map[string]v2.TorrentItem{}
	for _, it := range items {
		byID[it.ID] = it
	}

	thirty := byID["844018"]
	assert.Equal(t, "Mumu 2025 1080p BluRay x265 10bit-WiKi", thirty.Title)
	assert.Equal(t, "不说话的爱「内封中字」", thirty.Subtitle)
	assert.Equal(t, v2.DiscountPercent30, thirty.DiscountLevel)
	assert.True(t, thirty.DiscountEndTime.IsZero(), "30% 的行上没有结束时间")
	assert.Equal(t, ttgSize(5.90, 30), thirty.SizeBytes, "5.90 GB，按 1024 进位")
	assert.Equal(t, 233, thirty.Seeders)
	assert.Equal(t, 7, thirty.Leechers)
	assert.Equal(t, 342, thirty.Snatched)
	assert.Equal(t, ttgCST(2026, 12, 10, 21, 49, 50).Unix(), thirty.UploadedAt, "「添加于」是北京时间，日期和时间之间是 <br>")
	assert.Equal(t, "电影1080i/p", thirty.Category)
	assert.Equal(t, "tt35635579", thirty.IMDbID)
	assert.False(t, thirty.HasHR)
	assert.Equal(t, srv.URL+"/t/844018/", thirty.URL)
	assert.Equal(t, "/api/site/ttg/torrent/844018/download", thirty.DownloadURL, "下载走 pt-tools 的代理，不把站点链接交给浏览器")

	free := byID["843981"]
	assert.Equal(t, "Zakken! 2026 1080p JPN Blu-ray AVC DTS-HD MA 5 1-Nazuna", free.Title)
	assert.Equal(t, "杂草研！ / ザッケン！ 自购日版原盘", free.Subtitle, "副标题是 <br> 后面的 span 加上跟着的文字")
	assert.Equal(t, v2.DiscountFree, free.DiscountLevel)
	assert.Equal(t, ttgCST(2026, 12, 11, 22, 8, 0), free.DiscountEndTime, "Freeleech将持续到2026年12月11日22点08分")
	assert.Equal(t, ttgSize(41.70, 30), free.SizeBytes)
	assert.Equal(t, 68, free.Seeders)
	assert.Equal(t, 9, free.Leechers)
	assert.Equal(t, 111, free.Snatched)
	assert.Equal(t, ttgCST(2026, 12, 10, 13, 36, 46).Unix(), free.UploadedAt)
	assert.Equal(t, v2.FreeUntil, free.Promotion(ttgFixtureNow).Validity)

	half := byID["843965"]
	assert.Equal(t, v2.DiscountPercent50, half.DiscountLevel, `<img title="0" src="/pic/ico_half.gif" alt="50%">`)
	assert.Equal(t, "韩剧包", half.Category)

	hr := byID["844008"]
	assert.True(t, hr.HasHR, `<img title="Hit and Run" src="/pic/hit_run.gif">`)
	assert.Equal(t, []string{"禁转"}, hr.Tags)
	assert.Equal(t, v2.DiscountNone, hr.DiscountLevel)
	assert.Equal(t, 4, hr.Seeders)
	assert.Equal(t, 0, hr.Leechers, "下载者是 0 时只写数字、没有链接")
	assert.Empty(t, hr.IMDbID)
	assert.Equal(t, "速水もこみち・相武紗季・松田翔太・若槻千夏 下載前請先留意內文說明 請自覺做種", hr.Subtitle, "副标题的 span 是空的，文字跟在后面")

	plain := byID["843960"]
	assert.Equal(t, v2.DiscountNone, plain.DiscountLevel)
	assert.False(t, plain.HasHR)
	assert.Nil(t, plain.Tags)
	assert.Equal(t, "理智与情感 / 理智与感情(港) / Sense and Sensibility | 类别：剧情 爱情", plain.Subtitle)
}

func ttgQuery(t *testing.T, raw string) url.Values {
	t.Helper()
	q, err := url.ParseQuery(raw)
	require.NoError(t, err)
	return q
}

func TestTTGSearchRequests(t *testing.T) {
	d := newTTGDriver(ttgDriverConfig{BaseURL: "https://totheglory.im/", Cookie: ttgFixtureCookie})
	cases := []struct {
		name  string
		query v2.SearchQuery
		want  url.Values
	}{
		{"关键词与页码（从 0 起）", v2.SearchQuery{Keyword: " Verity ", Page: 3}, url.Values{"search_field": {"Verity"}, "c": {"M"}, "page": {"2"}}},
		{"第一页不带 page", v2.SearchQuery{Keyword: "x", Page: 1}, url.Values{"search_field": {"x"}, "c": {"M"}}},
		{"IMDb 编号写成 IMDB 加数字", v2.SearchQuery{Keyword: "tt41635271"}, url.Values{"search_field": {"IMDB41635271"}, "c": {"M"}}},
		{"游戏&软件区", v2.SearchQuery{Keyword: "x", Category: "g"}, url.Values{"search_field": {"x"}, "c": {"G"}}},
		{"别的分类照样搜影视&音乐", v2.SearchQuery{Category: "53"}, url.Values{"search_field": {""}, "c": {"M"}}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			req, err := d.PrepareSearch(tc.query)
			require.NoError(t, err)
			assert.Equal(t, "/browse.php", req.Path)
			assert.Equal(t, tc.want, req.Params)
		})
	}
	req, err := d.PrepareSearch(v2.SearchQuery{Keyword: "x", FreeOnly: true})
	require.NoError(t, err)
	assert.True(t, req.FreeOnly)
	_, hasFree := req.Params["free"]
	assert.False(t, hasFree, "站点的免费筛选写法没有核实，不往查询里加")
}

func TestTTGSearchPages(t *testing.T) {
	t.Run("FreeOnly 只留免费的", func(t *testing.T) {
		srv, _ := ttgServer(t, map[string]http.HandlerFunc{"/browse.php": ttgPage(t, "ttg_search", ttgSearchPage(ttgSearchRows...))})
		_, site := newTTGTestDriver(srv.URL)
		items, err := site.Search(context.Background(), v2.SearchQuery{Keyword: "x", FreeOnly: true})
		require.NoError(t, err)
		require.Len(t, items, 1)
		assert.Equal(t, "843981", items[0].ID)
	})
	t.Run("搜不到东西的页面是空列表", func(t *testing.T) {
		srv, _ := ttgServer(t, map[string]http.HandlerFunc{"/browse.php": ttgPage(t, "ttg_empty", ttgFixturePage("TTG", ttgSignLink, ttgSearchForm+`<p>没有找到种子</p>`))})
		_, site := newTTGTestDriver(srv.URL)
		items, err := site.Search(context.Background(), v2.SearchQuery{Keyword: "nothing"})
		require.NoError(t, err)
		assert.Empty(t, items)
	})
	t.Run("列表只有表头也是空列表", func(t *testing.T) {
		srv, _ := ttgServer(t, map[string]http.HandlerFunc{"/browse.php": ttgPage(t, "ttg_empty_table", ttgSearchPage())})
		_, site := newTTGTestDriver(srv.URL)
		items, err := site.Search(context.Background(), v2.SearchQuery{Keyword: "nothing"})
		require.NoError(t, err)
		assert.Empty(t, items)
	})
	t.Run("登录页报会话过期", func(t *testing.T) {
		srv, _ := ttgServer(t, map[string]http.HandlerFunc{"/browse.php": ttgPage(t, "ttg_login", ttgLoginPage)})
		_, site := newTTGTestDriver(srv.URL)
		_, err := site.Search(context.Background(), v2.SearchQuery{Keyword: "x"})
		require.ErrorIs(t, err, v2.ErrSessionExpired)
	})
	t.Run("不是登录以后的页面报不是种子列表", func(t *testing.T) {
		srv, _ := ttgServer(t, map[string]http.HandlerFunc{"/browse.php": ttgPage(t, "ttg_other", `<html><head><title>维护中</title></head><body>站点维护</body></html>`)})
		_, site := newTTGTestDriver(srv.URL)
		_, err := site.Search(context.Background(), v2.SearchQuery{Keyword: "x"})
		require.ErrorIs(t, err, v2.ErrUnexpectedPage)
		assert.Contains(t, err.Error(), "维护中")
	})
	t.Run("一行也认不出报解析失败", func(t *testing.T) {
		broken := strings.ReplaceAll(ttgSearchRows[4], `href="/t/843960/"`, `href="/x/"`)
		broken = strings.ReplaceAll(broken, `id="843960"`, `id="abc"`)
		srv, _ := ttgServer(t, map[string]http.HandlerFunc{"/browse.php": ttgPage(t, "ttg_broken", ttgSearchPage(broken))})
		_, site := newTTGTestDriver(srv.URL)
		_, err := site.Search(context.Background(), v2.SearchQuery{Keyword: "x"})
		require.ErrorIs(t, err, v2.ErrParseError)
	})
	t.Run("免费的结束时间认不出时有效性是未知", func(t *testing.T) {
		row := strings.ReplaceAll(ttgSearchRows[1], "Freeleech将持续到2026年12月11日22点08分,加油呀~", "Freeleech将持续到不久以后")
		srv, _ := ttgServer(t, map[string]http.HandlerFunc{"/browse.php": ttgPage(t, "ttg_bad_msg", ttgSearchPage(row))})
		_, site := newTTGTestDriver(srv.URL)
		items, err := site.Search(context.Background(), v2.SearchQuery{Keyword: "x"})
		require.NoError(t, err)
		require.Len(t, items, 1)
		assert.Equal(t, v2.DiscountFree, items[0].DiscountLevel)
		assert.True(t, items[0].DiscountEndTime.IsZero())
		assert.Equal(t, v2.FreeUnknown, items[0].Promotion(ttgFixtureNow).Validity, "认不出结束时间，不能当成长期免费")
	})
	t.Run("免费没写结束时间时是未知", func(t *testing.T) {
		row := strings.ReplaceAll(ttgSearchRows[1], ` <span data-freeleech-msg="Freeleech将持续到2026年12月11日22点08分,加油呀~" style="font-size:12px">剩余&nbsp;5 小时 </span>`, "")
		srv, _ := ttgServer(t, map[string]http.HandlerFunc{"/browse.php": ttgPage(t, "ttg_no_msg", ttgSearchPage(row))})
		_, site := newTTGTestDriver(srv.URL)
		items, err := site.Search(context.Background(), v2.SearchQuery{Keyword: "x"})
		require.NoError(t, err)
		require.Len(t, items, 1)
		assert.Equal(t, v2.FreeUnknown, items[0].Promotion(ttgFixtureNow).Validity)
	})
}

// --- Suite: Detail ---

func testTTGDetail(t *testing.T) {
	srv, requests := ttgServer(t, map[string]http.HandlerFunc{
		"/t/843981/": ttgPage(t, "ttg_detail", ttgDetailPage(ttgFreeSentence)),
	})
	d, _ := newTTGTestDriver(srv.URL)
	item, err := d.GetTorrentDetail(context.Background(), "843981", srv.URL+"/t/843981/", "")
	require.NoError(t, err)
	require.Len(t, requests(), 1)

	assert.Equal(t, "843981", item.ID)
	assert.Equal(t, "Zakken! 2026 1080p JPN Blu-ray AVC DTS-HD MA 5 1-Nazuna [杂草研！ / ザッケン！] 自购日版原盘", item.Title, "h1 原样作为标题")
	assert.Equal(t, int64(44_773_061_281), item.SizeBytes, "「尺寸」括号里的字节数")
	assert.Equal(t, "BluRay原盘", item.Category)
	assert.Equal(t, "tt41635271", item.IMDbID)
	assert.Equal(t, ttgCST(2026, 12, 10, 13, 36, 46).Unix(), item.UploadedAt, "「做种活动」的第一个时间与列表的「添加于」相同")
	assert.Equal(t, 68, item.Seeders)
	assert.Equal(t, 9, item.Leechers)
	assert.Equal(t, 111, item.Snatched)
	assert.Equal(t, v2.DiscountFree, item.DiscountLevel)
	assert.Equal(t, ttgCST(2026, 12, 11, 22, 8, 0), item.DiscountEndTime, "到期时间为2026-12-11 22:08")
	assert.False(t, item.HasHR)
	assert.Equal(t, "/api/site/ttg/torrent/843981/download", item.DownloadURL)
	assert.Equal(t, ttgFixtureNow.UTC(), item.FetchedAt)

	t.Run("没有优惠说明时没有优惠", func(t *testing.T) {
		srv, _ := ttgServer(t, map[string]http.HandlerFunc{"/t/843981/": ttgPage(t, "ttg_detail_plain", ttgDetailPage(""))})
		d, _ := newTTGTestDriver(srv.URL)
		item, err := d.GetTorrentDetail(context.Background(), "", "https://totheglory.im/t/843981/", "")
		require.NoError(t, err)
		assert.Equal(t, v2.DiscountNone, item.DiscountLevel)
		assert.True(t, item.DiscountEndTime.IsZero())
	})
	t.Run("有免费图标、说明里没写到期时间时是免费、结束时间未知", func(t *testing.T) {
		promo := `<img class="topic" border="0" src="/pic/ico_free.gif"> <font color="red">本种子不计流量（Freeleech）下载！</font>`
		srv, _ := ttgServer(t, map[string]http.HandlerFunc{"/t/843981/": ttgPage(t, "ttg_detail_free_noend", ttgDetailPage(promo))})
		d, _ := newTTGTestDriver(srv.URL)
		item, err := d.GetTorrentDetail(context.Background(), "843981", "", "")
		require.NoError(t, err)
		assert.Equal(t, v2.DiscountFree, item.DiscountLevel)
		assert.True(t, item.DiscountEndTime.IsZero())
		assert.Equal(t, v2.FreeUnknown, item.Promotion(ttgFixtureNow).Validity, "不能当成不免费，也不能当成长期免费")
	})
	t.Run("按最后一个优惠图标认（站点的说明加在末尾）", func(t *testing.T) {
		promo := `<img class="topic" src="/pic/ico_half.gif"> 上传者正文里的图<br>` + ttgFreeSentence
		srv, _ := ttgServer(t, map[string]http.HandlerFunc{"/t/843981/": ttgPage(t, "ttg_detail_two_icons", ttgDetailPage(promo))})
		d, _ := newTTGTestDriver(srv.URL)
		item, err := d.GetTorrentDetail(context.Background(), "843981", "", "")
		require.NoError(t, err)
		assert.Equal(t, v2.DiscountFree, item.DiscountLevel)
		assert.Equal(t, ttgCST(2026, 12, 11, 22, 8, 0), item.DiscountEndTime)
	})
	t.Run("H&R 图标", func(t *testing.T) {
		page := strings.Replace(ttgDetailPage(""), "</h1>", ` <img title="Hit and Run" src="/pic/hit_run.gif"></h1>`, 1)
		srv, _ := ttgServer(t, map[string]http.HandlerFunc{"/t/843981/": ttgPage(t, "ttg_detail_hr", page)})
		d, _ := newTTGTestDriver(srv.URL)
		item, err := d.GetTorrentDetail(context.Background(), "843981", "", "")
		require.NoError(t, err)
		assert.True(t, item.HasHR)
	})
	t.Run("编号从各种链接取", func(t *testing.T) {
		srv, requests := ttgServer(t, map[string]http.HandlerFunc{"/t/843981/": ttgPage(t, "ttg_detail", ttgDetailPage(ttgFreeSentence))})
		d, _ := newTTGTestDriver(srv.URL)
		for _, link := range []string{"https://totheglory.im/dl/843981/FAKE_TEST_PASSKEY", "https://totheglory.im/details.php?id=843981&hit=1", "/t/843981"} {
			item, err := d.GetTorrentDetail(context.Background(), "", link, "")
			require.NoError(t, err, link)
			assert.Equal(t, "843981", item.ID)
		}
		assert.Len(t, requests(), 3)
		_, err := d.GetTorrentDetail(context.Background(), "", "https://totheglory.im/dl/843981/zip/4593", "")
		require.ErrorIs(t, err, v2.ErrInvalidTorrentID, "打包下载不是种子")
		require.ErrorIs(t, err, v2.ErrTorrentDetailUnavailable)
	})
	t.Run("404 是种子不在了", func(t *testing.T) {
		srv, _ := ttgServer(t, map[string]http.HandlerFunc{})
		d, _ := newTTGTestDriver(srv.URL)
		_, err := d.GetTorrentDetail(context.Background(), "1", "", "")
		require.ErrorIs(t, err, v2.ErrTorrentNotFound)
		require.ErrorIs(t, err, v2.ErrTorrentDetailUnavailable)
	})
	t.Run("不是详情页报解析失败", func(t *testing.T) {
		srv, _ := ttgServer(t, map[string]http.HandlerFunc{"/t/2/": ttgPage(t, "ttg_detail_other", ttgFixturePage("TTG :: 错误", ttgSignLink, `<p>没有该ID的种子</p>`))})
		d, _ := newTTGTestDriver(srv.URL)
		_, err := d.GetTorrentDetail(context.Background(), "2", "", "")
		require.ErrorIs(t, err, v2.ErrParseError)
		require.ErrorIs(t, err, v2.ErrTorrentDetailUnavailable)
	})
}

// --- Suite: UserInfo ---

func testTTGUserInfo(t *testing.T) {
	ttgNoPageDelay(t)
	srv, requests := ttgServer(t, map[string]http.HandlerFunc{
		"/my.php":          ttgPage(t, "ttg_panel", ttgFixturePage("TTG :: fixture_user 的个人页面", ttgSignLink, `<h1>欢迎您！</h1>`)),
		"/userdetails.php": ttgPage(t, "ttg_userdetail", ttgUserDetailPage("")),
		"/mybonus.php":     ttgPage(t, "ttg_bonus", ttgFixturePage("TTG :: 积分", ttgSignLink, ttgBonusBody)),
	})
	site := newTTGFactorySite(t, srv.URL)
	assert.Equal(t, v2.SiteTTG, site.Kind())

	info, err := site.GetUserInfo(context.Background())
	require.NoError(t, err)

	reqs := requests()
	require.Len(t, reqs, 3)
	assert.Equal(t, "/my.php", reqs[0].path)
	assert.Equal(t, "/userdetails.php", reqs[1].path)
	assert.Equal(t, "id=12345", reqs[1].query)
	assert.Equal(t, "/mybonus.php", reqs[2].path)
	for _, r := range reqs {
		assert.Equal(t, ttgFixtureCookie, r.cookie)
	}

	assert.Equal(t, "ttg", info.Site)
	assert.Equal(t, "12345", info.UserID)
	assert.Equal(t, "fixture_user", info.Username)
	assert.Equal(t, int64(1)<<40, info.Uploaded, "页头 title 的 1,048,576.00 MB")
	assert.Equal(t, int64(512)<<20, info.Downloaded)
	assert.InDelta(t, 2048.0, info.Ratio, 1e-9)
	assert.InDelta(t, 12345.67, info.Bonus, 1e-9)
	assert.InDelta(t, 6.5, info.BonusPerHour, 1e-9, "积分页「总计」")
	assert.Equal(t, "GigaByte", info.LevelName)
	assert.Equal(t, "GigaByte", info.Rank)
	assert.Equal(t, ttgCST(2024, 5, 6, 7, 8, 9).Unix(), info.JoinDate)
	assert.Equal(t, ttgCST(2026, 12, 11, 16, 55, 16).Unix(), info.LastAccess, "「上次访问」，北京时间")
	assert.Equal(t, 3, info.Seeding, "「当前上传」三行")
	assert.Equal(t, 3, info.SeederCount)
	wantSize := ttgSize(121.89, 30) + ttgSize(4.01, 30) + ttgSize(8.42, 30)
	assert.Equal(t, wantSize, info.SeederSize, "「当前上传」的尺寸加起来")
	assert.Equal(t, 1, info.Leeching, "页头的下载中")
	assert.Zero(t, info.HnRUnsatisfied, "HR记录是空表")

	// 登录探测：用真实的分类与 HTTP 主通道判断，最近访问取站点记的时间，不按探测时间兜底
	clock := sitelogin.NewFakeClock(ttgFixtureNow)
	res := sitelogin.ClassifyUserInfo(TTGDefinition, info, nil, clock)
	assert.Equal(t, sitelogin.OK, res.Status)
	require.NotNil(t, res.LastAccessAt)
	assert.Equal(t, time.Date(2026, 12, 11, 8, 55, 16, 0, time.UTC), *res.LastAccessAt)
	probe, err := sitelogin.HTTPTransport{}.FetchUserInfo(context.Background(), TTGDefinition, site, clock)
	require.NoError(t, err)
	assert.Equal(t, sitelogin.OK, probe.Status)
	assert.Equal(t, sitelogin.ProbeSourceHTTPCookie, probe.Source)

	t.Run("没有上次访问不按探测时间兜底", func(t *testing.T) {
		noAccess := info
		noAccess.LastAccess = 0
		res := sitelogin.ClassifyUserInfo(TTGDefinition, noAccess, nil, clock)
		assert.Equal(t, sitelogin.PARSE_ERROR, res.Status)
	})
}

func TestTTGUserInfoVariants(t *testing.T) {
	ttgNoPageDelay(t)
	panel := ttgFixturePage("TTG :: fixture_user 的个人页面", ttgSignLink, `<h1>欢迎您！</h1>`)
	bonus := ttgFixturePage("TTG :: 积分", ttgSignLink, ttgBonusBody)

	t.Run("HR记录每一行算一个", func(t *testing.T) {
		row := `<tr><td style="padding: 0px"><img src="pic/cate/cate_mdvd.png" alt="电影DVDRip"></td><td><a href="details.php?id=844008&amp;hit=1"><b>Fixture HR</b></a></td><td align="center">2026-12-10 21:00:14</td><td align="center">3:00:00</td><td align="center">3:00:00</td><td align="right">4</td><td align="right">0</td><td align="center">0.00 kB</td><td align="center">3.42 GB</td><td align="center">0.000</td><td align="center">检测中</td></tr>`
		srv, _ := ttgServer(t, map[string]http.HandlerFunc{
			"/my.php": ttgPage(t, "ttg_panel", panel), "/userdetails.php": ttgPage(t, "ttg_userdetail_hr", ttgUserDetailPage(row)), "/mybonus.php": ttgPage(t, "ttg_bonus", bonus),
		})
		info, err := newTTGFactorySite(t, srv.URL).GetUserInfo(context.Background())
		require.NoError(t, err)
		assert.Equal(t, 1, info.HnRUnsatisfied)
	})
	t.Run("没下载过时分享率是无穷", func(t *testing.T) {
		inf := strings.Replace(panel, ttgFixtureHeader(ttgSignLink, "2048.000", "1,048,576.00 MB", "1.000 TB", "512.00 MB", "512.00 MB"),
			ttgFixtureHeader(ttgSignLink, "Inf.", "60,418,715.84 MB", "57.620 TB", "0.00 kB", "0.00 kB"), 1)
		require.NotEqual(t, panel, inf)
		srv, _ := ttgServer(t, map[string]http.HandlerFunc{
			"/my.php": ttgPage(t, "ttg_panel_inf", inf), "/userdetails.php": ttgPage(t, "ttg_userdetail", ttgUserDetailPage("")), "/mybonus.php": ttgPage(t, "ttg_bonus", bonus),
		})
		info, err := newTTGFactorySite(t, srv.URL).GetUserInfo(context.Background())
		require.NoError(t, err)
		assert.Equal(t, float64(v2.InfiniteRatio), info.Ratio)
		assert.Equal(t, ttgSize(60_418_715.84, 20), info.Uploaded, "按 title 里精确到 0.01 MB 的值")
		assert.Zero(t, info.Downloaded)
	})
	t.Run("积分页没取到时回取到的部分", func(t *testing.T) {
		srv, _ := ttgServer(t, map[string]http.HandlerFunc{
			"/my.php": ttgPage(t, "ttg_panel", panel), "/userdetails.php": ttgPage(t, "ttg_userdetail", ttgUserDetailPage("")), "/mybonus.php": ttgStatus(http.StatusInternalServerError, "oops"),
		})
		info, err := newTTGFactorySite(t, srv.URL).GetUserInfo(context.Background())
		var partial *v2.PartialUserInfoError
		require.ErrorAs(t, err, &partial)
		assert.Equal(t, []string{"bonusPerHour"}, partial.Missing)
		assert.Equal(t, "fixture_user", info.Username)
		assert.Equal(t, ttgCST(2026, 12, 11, 16, 55, 16).Unix(), info.LastAccess)
		require.NoError(t, v2.IgnorePartial(info, err))
	})
	t.Run("积分页上认不出时魔也是部分", func(t *testing.T) {
		srv, _ := ttgServer(t, map[string]http.HandlerFunc{
			"/my.php": ttgPage(t, "ttg_panel", panel), "/userdetails.php": ttgPage(t, "ttg_userdetail", ttgUserDetailPage("")),
			"/mybonus.php": ttgPage(t, "ttg_bonus_other", ttgFixturePage("TTG :: 积分", ttgSignLink, `<p>积分商城</p>`)),
		})
		_, err := newTTGFactorySite(t, srv.URL).GetUserInfo(context.Background())
		var partial *v2.PartialUserInfoError
		require.ErrorAs(t, err, &partial)
		require.ErrorIs(t, err, v2.ErrParseError)
	})
	t.Run("Cookie 失效", func(t *testing.T) {
		srv, _ := ttgServer(t, map[string]http.HandlerFunc{"/my.php": ttgPage(t, "ttg_login", ttgLoginPage)})
		site := newTTGFactorySite(t, srv.URL)
		_, err := site.GetUserInfo(context.Background())
		require.ErrorIs(t, err, v2.ErrSessionExpired)
		probe, perr := sitelogin.HTTPTransport{}.FetchUserInfo(context.Background(), TTGDefinition, site, sitelogin.NewFakeClock(ttgFixtureNow))
		require.NoError(t, perr)
		assert.Equal(t, sitelogin.SESSION_EXPIRED, probe.Status)
	})
	t.Run("用户详情页认不出", func(t *testing.T) {
		srv, _ := ttgServer(t, map[string]http.HandlerFunc{
			"/my.php": ttgPage(t, "ttg_panel", panel), "/userdetails.php": ttgPage(t, "ttg_userdetail_other", ttgFixturePage("TTG :: 错误", ttgSignLink, `<p>没有这个用户</p>`)),
		})
		_, err := newTTGFactorySite(t, srv.URL).GetUserInfo(context.Background())
		require.ErrorIs(t, err, v2.ErrParseError)
		assert.Contains(t, err.Error(), "中文")
	})
	t.Run("页头没有自己的用户链接", func(t *testing.T) {
		srv, _ := ttgServer(t, map[string]http.HandlerFunc{
			"/my.php": ttgPage(t, "ttg_panel_nouser", `<html><head><title>TTG</title></head><body><a href="/logout.php">退出</a></body></html>`),
		})
		_, err := newTTGFactorySite(t, srv.URL).GetUserInfo(context.Background())
		require.ErrorIs(t, err, v2.ErrParseError)
	})
}

// --- 账号时区 ---

// 账号时区不是 GMT+8 时，页面上的时间都按那个时区写：按页头的「当前时间」与现在的北京时间算出时差，换算回真实时间；
// 差的不是半小时的整数倍时，免费的结束时间按认不出处理（不能放行要求免费的推送）。
func TestTTGTimeZone(t *testing.T) {
	gmt9 := func(page string) string {
		return strings.Replace(page, "当前时间 : 16:55", "当前时间 : 17:55", 1)
	}

	t.Run("GMT+9 的列表换算回北京时间", func(t *testing.T) {
		row := strings.Replace(ttgSearchRows[1], "2026年12月11日22点08分", "2026年12月11日23点08分", 1)
		row = strings.Replace(row, "2026-12-10<br>13:36:46", "2026-12-10<br>14:36:46", 1)
		srv, _ := ttgServer(t, map[string]http.HandlerFunc{"/browse.php": ttgPage(t, "ttg_search_gmt9", gmt9(ttgSearchPage(row)))})
		_, site := newTTGTestDriver(srv.URL)
		items, err := site.Search(context.Background(), v2.SearchQuery{Keyword: "x"})
		require.NoError(t, err)
		require.Len(t, items, 1)
		assert.Equal(t, ttgCST(2026, 12, 11, 22, 8, 0), items[0].DiscountEndTime.In(v2.CSTLocation))
		assert.Equal(t, ttgCST(2026, 12, 10, 13, 36, 46).Unix(), items[0].UploadedAt)
	})
	t.Run("GMT+9 的详情页与用户详情页", func(t *testing.T) {
		ttgNoPageDelay(t)
		detail := strings.Replace(ttgDetailPage(ttgFreeSentence), "到期时间为2026-12-11 22:08", "到期时间为2026-12-11 23:08", 1)
		user := strings.Replace(ttgUserDetailPage(""), "2026-12-11 16:55:16", "2026-12-11 17:55:16", 1)
		srv, _ := ttgServer(t, map[string]http.HandlerFunc{
			"/t/843981/":       ttgPage(t, "ttg_detail_gmt9", gmt9(detail)),
			"/my.php":          ttgPage(t, "ttg_panel_gmt9", gmt9(ttgFixturePage("TTG", ttgSignLink, ""))),
			"/userdetails.php": ttgPage(t, "ttg_user_gmt9", gmt9(user)),
			"/mybonus.php":     ttgPage(t, "ttg_bonus", ttgFixturePage("TTG :: 积分", ttgSignLink, ttgBonusBody)),
		})
		d, site := newTTGTestDriver(srv.URL)
		item, err := d.GetTorrentDetail(context.Background(), "843981", "", "")
		require.NoError(t, err)
		assert.Equal(t, ttgCST(2026, 12, 11, 22, 8, 0), item.DiscountEndTime.In(v2.CSTLocation))
		info, err := site.GetUserInfo(context.Background())
		require.NoError(t, err)
		assert.Equal(t, ttgCST(2026, 12, 11, 16, 55, 16).Unix(), info.LastAccess)
	})
	t.Run("时差对不上半小时时结束时间按认不出", func(t *testing.T) {
		odd := strings.Replace(ttgSearchPage(ttgSearchRows[1]), "当前时间 : 16:55", "当前时间 : 17:12", 1)
		srv, _ := ttgServer(t, map[string]http.HandlerFunc{"/browse.php": ttgPage(t, "ttg_search_odd", odd)})
		_, site := newTTGTestDriver(srv.URL)
		items, err := site.Search(context.Background(), v2.SearchQuery{Keyword: "x"})
		require.NoError(t, err)
		require.Len(t, items, 1)
		assert.Equal(t, v2.DiscountFree, items[0].DiscountLevel)
		assert.Equal(t, v2.FreeUnknown, items[0].Promotion(ttgFixtureNow).Validity)
	})
	t.Run("时差的换算", func(t *testing.T) {
		page := func(clock string) *goquery.Document {
			return FixtureDoc(t, "ttg_clock", `<table><tr><td class="bottom">当前时间 : `+clock+`</td></tr></table>`)
		}
		cases := []struct {
			clock string
			now   time.Time
			shift time.Duration
			ok    bool
		}{
			{"16:55", ttgCST(2026, 12, 11, 16, 55, 40), 0, true},
			{"16:56", ttgCST(2026, 12, 11, 16, 55, 59), 0, true},
			{"09:25", ttgCST(2026, 12, 11, 16, 55, 0), -7*time.Hour - 30*time.Minute, true},
			{"00:10", ttgCST(2026, 12, 11, 23, 10, 0), time.Hour, true},
			{"23:10", ttgCST(2026, 12, 11, 0, 10, 0), -time.Hour, true},
			{"17:12", ttgCST(2026, 12, 11, 16, 55, 0), 0, false},
		}
		for _, c := range cases {
			got := ttgPageClock(page(c.clock), c.now)
			assert.Equal(t, c.ok, got.ok, c.clock)
			assert.Equal(t, c.shift, got.shift, c.clock)
		}
		assert.Equal(t, ttgClock{ok: true}, ttgPageClock(FixtureDoc(t, "ttg_noclock", `<p>没有页头</p>`), ttgFixtureNow), "没有「当前时间」按北京时间")
	})
}

// --- Download ---

func TestTTGDownload(t *testing.T) {
	ttgNoPageDelay(t)
	t.Run("取「下载种子文件」的链接带 Cookie 下载", func(t *testing.T) {
		srv, requests := ttgServer(t, map[string]http.HandlerFunc{
			"/t/843981/": ttgPage(t, "ttg_detail", ttgDetailPage(ttgFreeSentence)),
			"/dl/843981/587": func(w http.ResponseWriter, _ *http.Request) {
				w.Header().Set("Content-Type", "application/x-bittorrent")
				_, _ = w.Write([]byte(ttgFakeTorrent))
			},
		})
		site := newTTGFactorySite(t, srv.URL)
		data, err := site.Download(context.Background(), "843981")
		require.NoError(t, err)
		assert.Equal(t, ttgFakeTorrent, string(data))
		reqs := requests()
		require.Len(t, reqs, 2)
		assert.Equal(t, "/t/843981/", reqs[0].path)
		assert.Equal(t, "/dl/843981/587", reqs[1].path, "不是打包下载，也不是带 passkey 的「种子链接」")
		assert.Equal(t, ttgFixtureCookie, reqs[1].cookie)
	})
	t.Run("下回来的是登录页", func(t *testing.T) {
		srv, _ := ttgServer(t, map[string]http.HandlerFunc{
			"/t/843981/":     ttgPage(t, "ttg_detail", ttgDetailPage("")),
			"/dl/843981/587": ttgPage(t, "ttg_login", ttgLoginPage),
		})
		_, site := newTTGTestDriver(srv.URL)
		_, err := site.Download(context.Background(), "843981")
		require.ErrorIs(t, err, v2.ErrSessionExpired)
		require.ErrorIs(t, err, v2.ErrNotTorrentFile)
	})
	t.Run("下回来的不是种子文件", func(t *testing.T) {
		srv, _ := ttgServer(t, map[string]http.HandlerFunc{
			"/t/843981/":     ttgPage(t, "ttg_detail", ttgDetailPage("")),
			"/dl/843981/587": ttgPage(t, "ttg_html", ttgFixturePage("TTG", ttgSignLink, "<p>错误</p>")),
		})
		_, site := newTTGTestDriver(srv.URL)
		_, err := site.Download(context.Background(), "843981")
		require.ErrorIs(t, err, v2.ErrNotTorrentFile)
	})
	t.Run("详情页上没有下载链接", func(t *testing.T) {
		page := strings.ReplaceAll(ttgDetailPage(""), `class="index"`, `class="other"`)
		srv, _ := ttgServer(t, map[string]http.HandlerFunc{"/t/843981/": ttgPage(t, "ttg_detail_nolink", page)})
		_, site := newTTGTestDriver(srv.URL)
		_, err := site.Download(context.Background(), "843981")
		require.ErrorIs(t, err, errTTGNoDownloadLink)
		assert.NotContains(t, err.Error(), "FAKE_TEST_PASSKEY", "不退回带 passkey 的链接")
	})
	t.Run("种子不在了", func(t *testing.T) {
		srv, _ := ttgServer(t, map[string]http.HandlerFunc{})
		_, site := newTTGTestDriver(srv.URL)
		_, err := site.Download(context.Background(), "843981")
		require.ErrorIs(t, err, v2.ErrTorrentNotFound)
	})
	t.Run("编号不是数字", func(t *testing.T) {
		d, _ := newTTGTestDriver("https://totheglory.im")
		_, err := d.PrepareDownload("abc")
		require.ErrorIs(t, err, v2.ErrInvalidTorrentID)
	})
	t.Run("不在站点域名上的链接不去请求", func(t *testing.T) {
		d, _ := newTTGTestDriver("https://totheglory.im")
		_, err := d.siteURL("https://evil.invalid/dl/1/2")
		require.Error(t, err)
		got, err := d.siteURL("/dl/843981/587")
		require.NoError(t, err)
		assert.Equal(t, "https://totheglory.im/dl/843981/587", got)
	})
}

// --- Attendance ---

func TestTTGAttend(t *testing.T) {
	ttgNoPageDelay(t)
	before := ttgFixturePage("TTG :: fixture_user 的个人页面", ttgSignLink, `<h1>欢迎您！</h1>`)
	after := ttgFixturePage("TTG :: fixture_user 的个人页面", ttgSignedBox, `<h1>欢迎您！</h1>`)

	t.Run("签到成功", func(t *testing.T) {
		srv, requests := ttgServer(t, map[string]http.HandlerFunc{
			"GET /my.php":      ttgPages(t, "ttg_panel", before, after),
			"POST /signed.php": ttgStatus(http.StatusOK, "签到成功，获得 10 积分"),
		})
		site := newTTGFactorySite(t, srv.URL)
		capable, ok := site.(v2.AttendanceCapable)
		require.True(t, ok)
		assert.True(t, capable.SupportsAttendance())
		res, err := capable.Attend(context.Background())
		require.NoError(t, err)
		assert.Equal(t, v2.AttendSigned, res.Status)
		assert.Equal(t, "签到成功，获得 10 积分", res.Message)

		reqs := requests()
		require.Len(t, reqs, 3)
		assert.Equal(t, "GET", reqs[0].method)
		post := reqs[1]
		assert.Equal(t, "POST", post.method)
		assert.Equal(t, "/signed.php", post.path)
		assert.Equal(t, url.Values{"signed_timestamp": {"1796978877"}, "signed_token": {"FAKE_SIGNED_TOKEN"}}, post.form, "参数取自页面脚本")
		assert.Equal(t, "XMLHttpRequest", post.header.Get("X-Requested-With"))
		assert.Equal(t, srv.URL+"/my.php", post.header.Get("Referer"))
		assert.Equal(t, ttgFixtureCookie, post.cookie)
		assert.Equal(t, "/my.php", reqs[2].path, "签到以后再看一次页头")
	})
	t.Run("今天已经签过不再请求", func(t *testing.T) {
		srv, requests := ttgServer(t, map[string]http.HandlerFunc{"GET /my.php": ttgPage(t, "ttg_panel_signed", after)})
		_, site := newTTGTestDriver(srv.URL)
		res, err := site.(v2.AttendanceCapable).Attend(context.Background())
		require.NoError(t, err)
		assert.Equal(t, v2.AttendAlready, res.Status)
		assert.Equal(t, "已签到", res.Message)
		assert.Len(t, requests(), 1)
	})
	t.Run("回复说已经签过", func(t *testing.T) {
		srv, _ := ttgServer(t, map[string]http.HandlerFunc{
			"GET /my.php":      ttgPages(t, "ttg_panel", before, after),
			"POST /signed.php": ttgStatus(http.StatusOK, "今天已经签到过了"),
		})
		_, site := newTTGTestDriver(srv.URL)
		res, err := site.(v2.AttendanceCapable).Attend(context.Background())
		require.NoError(t, err)
		assert.Equal(t, v2.AttendAlready, res.Status)
	})
	t.Run("签到以后页头没变", func(t *testing.T) {
		srv, _ := ttgServer(t, map[string]http.HandlerFunc{
			"GET /my.php":      ttgPage(t, "ttg_panel", before),
			"POST /signed.php": ttgStatus(http.StatusOK, "参数错误"),
		})
		_, site := newTTGTestDriver(srv.URL)
		_, err := site.(v2.AttendanceCapable).Attend(context.Background())
		require.ErrorIs(t, err, v2.ErrAttendanceUnrecognized)
		assert.Contains(t, err.Error(), "参数错误")
	})
	t.Run("签到地址没有了", func(t *testing.T) {
		srv, _ := ttgServer(t, map[string]http.HandlerFunc{"GET /my.php": ttgPage(t, "ttg_panel", before)})
		_, site := newTTGTestDriver(srv.URL)
		_, err := site.(v2.AttendanceCapable).Attend(context.Background())
		require.ErrorIs(t, err, v2.ErrAttendancePageNotFound)
		assert.True(t, v2.IsAttendancePageNotFound(err))
	})
	t.Run("签到时回了登录页", func(t *testing.T) {
		srv, _ := ttgServer(t, map[string]http.HandlerFunc{
			"GET /my.php":      ttgPage(t, "ttg_panel", before),
			"POST /signed.php": ttgStatus(http.StatusOK, ttgLoginPage),
		})
		_, site := newTTGTestDriver(srv.URL)
		_, err := site.(v2.AttendanceCapable).Attend(context.Background())
		require.ErrorIs(t, err, v2.ErrSessionExpired)
	})
	t.Run("页面脚本里没有签到参数", func(t *testing.T) {
		noScript := strings.Replace(before, ttgSignedScript, "", 1)
		srv, requests := ttgServer(t, map[string]http.HandlerFunc{"GET /my.php": ttgPage(t, "ttg_panel_noscript", noScript)})
		_, site := newTTGTestDriver(srv.URL)
		_, err := site.(v2.AttendanceCapable).Attend(context.Background())
		require.ErrorIs(t, err, v2.ErrAttendanceUnrecognized)
		assert.Len(t, requests(), 1, "没有参数就不发签到请求")
	})
	t.Run("签到那一格是空的时不当成签过了", func(t *testing.T) {
		empty := ttgFixturePage("TTG :: fixture_user 的个人页面", "", `<h1>欢迎您！</h1>`)
		srv, requests := ttgServer(t, map[string]http.HandlerFunc{"GET /my.php": ttgPage(t, "ttg_panel_empty_sign", empty)})
		_, site := newTTGTestDriver(srv.URL)
		_, err := site.(v2.AttendanceCapable).Attend(context.Background())
		require.ErrorIs(t, err, v2.ErrAttendanceUnrecognized)
		assert.Len(t, requests(), 1)
	})
	t.Run("签到以后那一格变成别的提示也不算成功", func(t *testing.T) {
		other := ttgFixturePage("TTG :: fixture_user 的个人页面", `<b>签到维护中</b>`, `<h1>欢迎您！</h1>`)
		srv, _ := ttgServer(t, map[string]http.HandlerFunc{
			"GET /my.php":      ttgPages(t, "ttg_panel", before, other),
			"POST /signed.php": ttgStatus(http.StatusOK, "ok"),
		})
		_, site := newTTGTestDriver(srv.URL)
		_, err := site.(v2.AttendanceCapable).Attend(context.Background())
		require.ErrorIs(t, err, v2.ErrAttendanceUnrecognized)
	})
	t.Run("页头没有签到那一格", func(t *testing.T) {
		page := strings.Replace(before, `<span id="sp_signed">`, `<span id="other">`, 1)
		srv, _ := ttgServer(t, map[string]http.HandlerFunc{"GET /my.php": ttgPage(t, "ttg_panel_nosign", page)})
		_, site := newTTGTestDriver(srv.URL)
		_, err := site.(v2.AttendanceCapable).Attend(context.Background())
		require.ErrorIs(t, err, v2.ErrAttendanceUnrecognized)
	})
	t.Run("Cookie 失效", func(t *testing.T) {
		srv, _ := ttgServer(t, map[string]http.HandlerFunc{"GET /my.php": ttgPage(t, "ttg_login", ttgLoginPage)})
		_, site := newTTGTestDriver(srv.URL)
		_, err := site.(v2.AttendanceCapable).Attend(context.Background())
		require.ErrorIs(t, err, v2.ErrSessionExpired)
	})
}

// --- Definition, factory, link parsing ---

func TestTTGDefinition(t *testing.T) {
	def, ok := v2.GetDefinitionRegistry().Get("ttg")
	require.True(t, ok)
	assert.Same(t, TTGDefinition, def)
	assert.Equal(t, v2.SchemaTTG, def.Schema)
	assert.Equal(t, v2.AuthMethodCookie, def.AuthMethod)
	assert.Equal(t, "+0800", def.TimezoneOffset)
	assert.False(t, def.HREnabled, "H&R 只对标了图标的种子")
	assert.Zero(t, def.HRSeedTimeHours, "做种要求没有采到站规，不内置时长")
	require.NoError(t, def.Validate())

	supported, reason := v2.AttendanceSupport(def)
	assert.True(t, supported)
	assert.Empty(t, reason)

	require.NotEmpty(t, def.LevelRequirements)
	assert.Equal(t, "Byte", def.LevelRequirements[0].Name)
}

func TestTTGFactory(t *testing.T) {
	_, err := TTGDefinition.CreateDriver(v2.SiteConfig{ID: "ttg", Options: json.RawMessage(`{}`)}, zap.NewNop())
	require.Error(t, err)
	assert.Contains(t, err.Error(), "Cookie")

	_, err = TTGDefinition.CreateDriver(v2.SiteConfig{ID: "ttg", Options: json.RawMessage(`{bad`)}, zap.NewNop())
	require.Error(t, err)

	site, err := TTGDefinition.CreateDriver(v2.SiteConfig{ID: "ttg", Name: "TTG", Options: json.RawMessage(`{"cookie":"uid=1; pass=FAKE"}`)}, nil)
	require.NoError(t, err)
	assert.Equal(t, "ttg", site.ID())
	assert.Equal(t, v2.SiteTTG, site.Kind())
	base, ok := site.(*v2.BaseSite[ttgRequest, ttgResponse])
	require.True(t, ok)
	d, ok := base.GetDriver().(*ttgDriver)
	require.True(t, ok)
	assert.Equal(t, "https://totheglory.im", d.baseURL, "没给地址时用定义里的")
	assert.Equal(t, "ttg", d.siteID)

	// 生产的凭据入口：站点注册表按 Cookie 建实例
	reg, err := v2.NewSiteRegistry(nil).CreateSite("ttg", v2.SiteCredentials{Cookie: "uid=1; pass=FAKE"}, "https://totheglory.im/")
	require.NoError(t, err)
	assert.Equal(t, v2.SiteTTG, reg.Kind())
	_, err = v2.NewSiteRegistry(nil).CreateSite("ttg", v2.SiteCredentials{}, "")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "requires cookie")
}

func TestTTGLinks(t *testing.T) {
	cases := map[string]string{
		"/t/843981/":                                 "843981",
		"https://totheglory.im/t/843981":             "843981",
		"/dl/843981/587":                             "843981",
		"https://totheglory.im/dl/843981/FAKE_PASS":  "843981",
		"/dl/843981/zip/4593":                        "",
		"details.php?id=839504&hit=1":                "839504",
		"https://totheglory.im/details.php?id=abc":   "",
		"https://totheglory.im/browse.php?c=M":       "",
		"":                                           "",
		"https://totheglory.im/userdetails.php?id=1": "",
	}
	for link, want := range cases {
		assert.Equal(t, want, ttgTorrentIDFromLink(link), link)
	}

	def := TTGDefinition
	for raw, want := range map[string]string{
		"https://totheglory.im/dl/843981/FAKE_PASS":       "843981",
		"https://totheglory.im/t/843981/":                 "843981",
		"https://totheglory.im/details.php?id=843981":     "843981",
		"https://totheglory.im/dl/843981/zip/4593":        "",
		"https://not-this-site.invalid/t/843981/":         "",
		"https://not-this-site.invalid/dl/843981/FAKE_PK": "",
	} {
		got, ok := v2.ParseTorrentPageURL(def, raw)
		assert.Equal(t, want, got, raw)
		assert.Equal(t, want != "", ok, raw)
	}
	got, ok := v2.ParseDownloadURL(def, "https://totheglory.im/t/843981/")
	assert.False(t, ok, "种子页不是下载地址")
	assert.Empty(t, got)
}

func TestTTGParsers(t *testing.T) {
	assert.Equal(t, int64(512)<<20, ttgParseSize("512.00 MB"))
	assert.Equal(t, int64(1)<<40, ttgParseSize("1,048,576.00 MB"))
	assert.Equal(t, int64(0), ttgParseSize("0.00 kB"))
	assert.Equal(t, ttgSize(36.53, 20), ttgParseSize("36.53MB"), "<br> 读成文字时数字和单位连在一起")
	assert.Equal(t, int64(0), ttgParseSize("---"))

	assert.Equal(t, ttgCST(2026, 12, 10, 21, 49, 50).Unix(), ttgParseTime("2026-12-1021:49:50"))
	assert.Equal(t, ttgCST(2026, 12, 10, 13, 36, 46).Unix(), ttgParseTime("2026-12-10 13:36:46，最近活动0:08 前"))
	assert.Zero(t, ttgParseTime("昨天"))

	end, err := ttgParseFreeMsg("Freeleech将持续到2026年1月2日3点04分,加油呀~")
	require.NoError(t, err)
	assert.Equal(t, ttgCST(2026, 1, 2, 3, 4, 0), end)
	_, err = ttgParseFreeMsg("Freeleech")
	require.Error(t, err)

	assert.Equal(t, 1011, ttgParseInt("1,011"))
	assert.Equal(t, float64(v2.InfiniteRatio), ttgRatio("Inf.", 1, 0))
	assert.InDelta(t, 2.0, ttgRatio("", 2, 1), 1e-9)
	assert.Zero(t, ttgRatio("", 0, 0))

	assert.Equal(t, "签到成功", ttgShort("  ", "签到成功"))
	assert.Equal(t, 61, len([]rune(ttgShort(strings.Repeat("字", 100), ""))))

	redacted := ttgRedactFetchErr(&url.Error{Op: "Get", URL: "https://totheglory.im/dl/1/FAKE_TEST_PASSKEY", Err: errors.New("boom")})
	assert.NotContains(t, redacted.Error(), "FAKE_TEST_PASSKEY")
	assert.Equal(t, "请求下载链接失败", ttgRedactFetchErr(errors.New("https://x/dl/1/FAKE")).Error())
	require.ErrorIs(t, ttgRedactFetchErr(context.Canceled), context.Canceled)
}
