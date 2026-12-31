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
		SiteID:   "52pt",
		Search:   testFiveTwoPTSearch,
		Detail:   testFiveTwoPTDetail,
		UserInfo: testFiveTwoPTUserInfo,
	})
}

// 下面的页面结构照 issue #937 的采集（2026-11-26，简体界面）：标题、编号、时间、人数、体积与账号的数据都换成了示例值，
// 用户名、用户编号、邀请链接里的编号也换掉了。

// 页头（每一页都有）：签到入口已经是签到以后的 nebuirobot.php；H&R 计数写坏了标签（照原样留着）
const fiveTwoPTInfoBlock = `<table id="info_block" cellpadding="4" cellspacing="0" border="0" width="100%"><tr>
	<td><table width="100%" cellspacing="0" cellpadding="0" border="0"><tr>
 <td class="bottom" align="left"><span class="medium">欢迎回来, <span class="nowrap"><a  href="userdetails.php?id=70001" class='CrazyUser_Name'><b>demo_user</b></a></span>  [<a href="logout.php">退出</a>][<a href="suicide.php"><font color="red" >自助封号</font></a>]   [<a href="torrents.php?inclbookmarked=1&allsec=1&incldead=0">我的收藏夹</a>] <font class = 'color_bonus'>魔力值 </font>[<a href="mybonus.php"><font color=red>查看魔力值用途</font></a>]: 123,456.7 	<span id="gamelist" class="dropmenu" style="display: none"><ul>
				<li><a href="nebuirobot.php"><b><b>做种会员签到处</b></b></a></li>	</ul></span>
				 <font class = 'color_invite'>邀请系统</font>[<a href="invite.php?id=70001">发送/查看我的邀请 当前剩余0</a>] <br />
				<font class="color_ratio">分享率：</font> 4.260  <font class='color_uploaded'>上传量：</font> 1.25 TB<font class='color_downloaded'> 下载量：</font> 300.50 GB  <font class='color_active'>当前活动：</font> <a href=getusertorrentlist.php?type=seeding><img class="arrowup" alt="Torrents seeding" title="当前做种" src="pic/trans.gif" />做种数:2</a>  <a href="getusertorrentlist.php?type=leeching"><img class="arrowdown" alt="Torrents leeching" title="当前下载" src="pic/trans.gif" />下载数:3</a>&nbsp;&nbsp;<font color='rgb($i,".(255-$j).",0)'><b><a href="myhr.php">【一键清除不达标H&R</font> 考查中3/<font color=red>未达标1</a>】</b> &nbsp;&nbsp;<font class='color_connectable'>可连接：</font><b><font color="green">是</font></b> <font class='color_slots'>连接数：</font>无限制</td>
</tr></table></td>
</tr></table>
<table  cellpadding="2" cellspacing="0" border="0" width="100%">
<tr>
<td align="center"><font size=2><div id="scrollobj"><font color="red">新手请认真阅读规则及常见问题和关注论坛；全站种子H&R记录，每个种子完成后须在5天内累计做种时间至少24小时，请主动及时用魔力值或上传量消除，4个不达标自动暂停下载，清零后会在1-2分钟内自动恢复下载权限。无视H&R规则七天后自动封号！</font></div>
</td></tr>
</table>`

// 种子列表：置顶的 2X 免费（行背景 thirtypercentdown_bg 是置顶，不是 30%）、限时免费（结束时间在图标的提示和后面的
// 「不计算下载量剩余时间」里）、50%、没有优惠的黑种（标题后面写着 100% 的黑色 span）。副标题是 <br /> 后面的裸文字，
// 前面 inline-block 的 span 是标签
const fiveTwoPTSearchFixture = `<html><body>` + fiveTwoPTInfoBlock + `
<table class="torrents" cellspacing="0" cellpadding="5" width="100%">
<tr>
<td class="colhead" style="padding: 0px">类型</td>
<td class="colhead"><a href="?sort=1&amp;type=asc">标题</a></td>
<td class="colhead"><a href="?sort=3&amp;type=desc"><img class="comments" src="pic/trans.gif" alt="comments" title="评论数" /></a></td>

<td class="colhead"><a href="?sort=4&amp;type=desc"><img class="time" src="pic/trans.gif" alt="time" title="发布时间" /></a></td>
<td class="colhead"><a href="?sort=5&amp;type=desc"><img class="size" src="pic/trans.gif" alt="size" title="大小" /></a></td>
<td class="colhead"><a href="?sort=7&amp;type=desc"><img class="seeders" src="pic/trans.gif" alt="seeders" title="种子数量" /></a></td>
<td class="colhead"><a href="?sort=8&amp;type=desc"><img class="leechers" src="pic/trans.gif" alt="leechers" title="下载中" /></a></td>
<td class="colhead"><a href="?sort=6&amp;type=desc"><img class="snatched" src="pic/trans.gif" alt="snatched" title="完成数" /></a></td>
<td class="colhead"><a href="?sort=10&amp;type="><img class="unsnatched" src="pic/trans.gif" alt="unsnatched" title="未完成数" /></a></td>
<td class="colhead"><a href="?sort=9&amp;type=desc">发布者</a></td>
</tr>
<tr class='thirtypercentdown_bg'>
<td class="rowfollow nowrap" valign="middle" style='padding: 0px'><a href="?cat=401"><img class="c_movies" src="pic/cattrans.gif" alt="Movies/电影" title="Movies/电影" style="background-image: url(pic/category/chd/scenetorrents/chs/catsprites.png);" /></a></td>
<td class="rowfollow" width="100%" align="left"><table class="torrentname" width="100%"><tr class='thirtypercentdown_bg'><td class="embedded"><img class="sticky" src="pic/trans.gif" alt="Sticky" title="置顶" />&nbsp;<a title="Sample Movie 2026 2160p UHD Blu-ray Remux HEVC Atmos TrueHD7 1-52pt"  href="details.php?id=700101&amp;hit=1"><b>Sample Movie 2026 2160p UHD Blu-ray Remux HEVC Atmos TrueHD7 1-52pt</b></a><b> (<font class='new'>新</font>)</b> <img class="pro_free2up" src="pic/trans.gif" alt="2X Free" title="2x Free(上传量双倍计算 下载量不统计)" /><!-- tags_str = 官组,Remux,简繁 --><br /><span style="display: inline-block; background: #c41e3a; color: white; padding: 2px 6px; margin-right: 2px; border-radius: 3px; font-size: 12px;">官组</span><span style="display: inline-block; background: #b85e00; color: white; padding: 2px 6px; margin-right: 2px; border-radius: 3px; font-size: 12px;">Remux</span><span style="display: inline-block; background: #2e7d32; color: white; padding: 2px 6px; margin-right: 2px; border-radius: 3px; font-size: 12px;">简繁</span>样片 第三季/Sample &amp; Show(台)【内封简繁 简繁英双语字幕】<td width="20" class="embedded" style="text-align: right; " valign="middle"><div style="display: flex; align-items: center; gap: 8px;"><a href="download.php?id=700101"><img class="download" src="pic/trans.gif" style='padding-bottom: 2px;' alt="download" title="下载这个种子文件" /></a><br /><a id="bookmark0"  href="javascript: bookmark(700101,0);" ><img class="delbookmark" src="pic/trans.gif" alt="Unbookmarked" title="点击收藏" /></a><br /><a href="shopping_cart.php?action=add&torrentid=700101" title="放入购物车">🛒</a></div></td>
</tr></table></td><td class="rowfollow"><a href="comment.php?action=add&amp;pid=700101&amp;type=torrent" title="添加评论">0</a></td><td class="rowfollow nowrap"><span title="2026-11-20 08:15:00">5天<br />9时</span></td><td class="rowfollow">88.66<br />GB</td><td class="rowfollow" align="center" ><b><a href="details.php?id=700101&amp;hit=1&amp;dllist=1#seeders">31</a></b></td>
<td class="rowfollow" ><b><a href="details.php?id=700101&amp;hit=1&amp;dllist=1#leechers">2</a></b></td>
<td class="rowfollow" ><a href="viewsnatches.php?id=700101"><b>45</b></a></td>
<td class="rowfollow">0</td>
<td  COLSPAN ="" class="rowfollow"><i>匿名</i></td>
</tr>
<tr>
<td class="rowfollow nowrap" valign="middle" style='padding: 0px'><a href="?cat=402"><img class="c_tvseries" src="pic/cattrans.gif" alt="TV Series/剧集" title="TV Series/剧集" style="background-image: url(pic/category/chd/scenetorrents/chs/catsprites.png);" /></a></td>
<td class="rowfollow" width="100%" align="left"><table class="torrentname" width="100%"><tr><td class="embedded"><a title="Sample Show S01 2010 1080p BluRay x265 10bit DTS-HD MA 5.1-HDS"  href="details.php?id=700102&amp;hit=1"><b>Sample Show S01 2010 1080p BluRay x265 10bit DTS-HD MA 5.1-HDS</b></a><b> (<font class='new'>新</font>)</b> <img class="pro_free" src="pic/trans.gif" alt="Free"  onmouseover="domTT_activate(this, event, 'content', '&lt;b&gt;&lt;font class=&quot;free&quot;&gt;Free（下载量不统计）&lt;/font&gt;&lt;/b&gt;不计算下载量剩余时间：&lt;b&gt;&lt;span title=&quot;2026-11-28 09:30:00&quot;&gt;1天17时&lt;/span&gt;&lt;/b&gt;', 'trail', false, 'delay',500,'lifetime',3000,'fade','both','styleClass','niceTitle', 'fadeMax',87, 'maxWidth', 300);" /> (<font color='#000000'>不计算下载量剩余时间：<b><span title="2026-11-28 09:30:00">1天17时</span></b></font>)<!-- tags_str = 简中 --><br /><span style="display: inline-block; background: #2e7d32; color: white; padding: 2px 6px; margin-right: 2px; border-radius: 3px; font-size: 12px;">简中</span>样例剧 第一季 全4集 /简繁字幕|双语字幕<td width="20" class="embedded" style="text-align: right; " valign="middle"><div style="display: flex; align-items: center; gap: 8px;"><a href="download.php?id=700102"><img class="download" src="pic/trans.gif" style='padding-bottom: 2px;' alt="download" title="下载这个种子文件" /></a><br /><a id="bookmark1"  href="javascript: bookmark(700102,1);" ><img class="delbookmark" src="pic/trans.gif" alt="Unbookmarked" title="点击收藏" /></a><br /><a href="shopping_cart.php?action=add&torrentid=700102" title="放入购物车">🛒</a></div></td>
</tr></table></td><td class="rowfollow"><a href="comment.php?action=add&amp;pid=700102&amp;type=torrent" title="添加评论">0</a></td><td class="rowfollow nowrap"><span title="2026-11-23 09:30:00">3天</span></td><td class="rowfollow">12.50<br />GB</td><td class="rowfollow" align="center" ><b><a href="details.php?id=700102&amp;hit=1&amp;dllist=1#seeders">7</a></b></td>
<td class="rowfollow" ><b><a href="details.php?id=700102&amp;hit=1&amp;dllist=1#leechers">4</a></b></td>
<td class="rowfollow">0</td>
<td class="rowfollow">0</td>
<td  COLSPAN ="" class="rowfollow"><i>匿名</i></td>
</tr>
<tr>
<td class="rowfollow nowrap" valign="middle" style='padding: 0px'><a href="?cat=406"><img class="c_mv" src="pic/cattrans.gif" alt="Music Videos/音乐MV(演唱会)" title="Music Videos/音乐MV(演唱会)" style="background-image: url(pic/category/chd/scenetorrents/chs/catsprites.png);" /></a></td>
<td class="rowfollow" width="100%" align="left"><table class="torrentname" width="100%"><tr><td class="embedded"><a title="Sample Concert 2010 Blu-ray 1080i AVC LPCM DD51-Mteam iso"  href="details.php?id=700103&amp;hit=1"><b>Sample Concert 2010 Blu-ray 1080i AVC LPCM DD51-Mteam iso</b></a><b> (<font class='new'>新</font>)</b> <img class="pro_50pctdown" src="pic/trans.gif" alt="50%" title="50%（下载量按50%统计）" /><!-- tags_str = 原盘,国语 --><br /><span style="display: inline-block; background: #3B82F6; color: white; padding: 2px 6px; margin-right: 2px; border-radius: 3px; font-size: 12px;">原盘</span><span style="display: inline-block; background: #0066cc; color: white; padding: 2px 6px; margin-right: 2px; border-radius: 3px; font-size: 12px;">国语</span>【样例演唱会 原盘中字ISO】<td width="20" class="embedded" style="text-align: right; " valign="middle"><div style="display: flex; align-items: center; gap: 8px;"><a href="download.php?id=700103"><img class="download" src="pic/trans.gif" style='padding-bottom: 2px;' alt="download" title="下载这个种子文件" /></a><br /><a id="bookmark2"  href="javascript: bookmark(700103,2);" ><img class="delbookmark" src="pic/trans.gif" alt="Unbookmarked" title="点击收藏" /></a><br /><a href="shopping_cart.php?action=add&torrentid=700103" title="放入购物车">🛒</a></div></td>
</tr></table></td><td class="rowfollow"><a href="comment.php?action=add&amp;pid=700103&amp;type=torrent" title="添加评论">0</a></td><td class="rowfollow nowrap"><span title="2026-11-24 14:02:11">1天<br />2时</span></td><td class="rowfollow">20.00<br />GB</td><td class="rowfollow" align="center" ><b><a href="details.php?id=700103&amp;hit=1&amp;dllist=1#seeders">9</a></b></td>
<td class="rowfollow" ><b><a href="details.php?id=700103&amp;hit=1&amp;dllist=1#leechers">1</a></b></td>
<td class="rowfollow" ><a href="viewsnatches.php?id=700103"><b>9</b></a></td>
<td class="rowfollow">0</td>
<td  COLSPAN ="" class="rowfollow"><i>匿名</i></td>
</tr>
<tr>
<td class="rowfollow nowrap" valign="middle" style='padding: 0px'><a href="?cat=405"><img class="c_anime" src="pic/cattrans.gif" alt="Animations/动漫(画)" title="Animations/动漫(画)" style="background-image: url(pic/category/chd/scenetorrents/chs/catsprites.png);" /></a></td>
<td class="rowfollow" width="100%" align="left"><table class="torrentname" width="100%"><tr><td class="embedded"><a title="Sample Anime S01E08 2026 1080p Baha WEB-DL x264 AAC-ADWeb"  href="details.php?id=700104&amp;hit=1"><b>Sample Anime S01E08 2026 1080p Baha WEB-DL x264 AAC-ADWeb</b></a><b> (<font class='new'>新</font>)</b> <span style='display:inline-block; width:36px; height:12px; background:#000; color:#fff; font-size:12px; text-align:center; line-height:12px; margin-left:1px;' title='100%（黑种 下载量全额统计）'>100%</span><!-- tags_str =  --><br />2026年10月新番 样例动画 第08集 | ARDTU<td width="20" class="embedded" style="text-align: right; " valign="middle"><div style="display: flex; align-items: center; gap: 8px;"><a href="download.php?id=700104"><img class="download" src="pic/trans.gif" style='padding-bottom: 2px;' alt="download" title="下载这个种子文件" /></a><br /><a id="bookmark3"  href="javascript: bookmark(700104,3);" ><img class="delbookmark" src="pic/trans.gif" alt="Unbookmarked" title="点击收藏" /></a><br /><a href="shopping_cart.php?action=add&torrentid=700104" title="放入购物车">🛒</a></div></td>
</tr></table></td><td class="rowfollow"><a href="comment.php?action=add&amp;pid=700104&amp;type=torrent" title="添加评论">0</a></td><td class="rowfollow nowrap"><span title="2026-11-25 07:25:09">9时<br />7分</span></td><td class="rowfollow">512.00<br />MB</td><td class="rowfollow" align="center" ><b><a href="details.php?id=700104&amp;hit=1&amp;dllist=1#seeders">6</a></b></td>
<td class="rowfollow">0</td>
<td class="rowfollow" ><a href="viewsnatches.php?id=700104"><b>4</b></a></td>
<td class="rowfollow">0</td>
<td  COLSPAN ="" class="rowfollow"><i>匿名</i></td>
</tr>
</table>
</body></html>`

// 详情页（限时免费的种子）：h1 里标题后面跟着促销文字，没写结束时间；标题与编号在「上传字幕」表单的隐藏域里，
// 大小在「基本信息」的下一格。页头与滚动公告里都有「H&R」字样，种子本身没有单独的 H&R 标记（整站 H&R）
const fiveTwoPTDetailFixture = `<html><body>` + fiveTwoPTInfoBlock + `
<h1 align="center" id="top">Sample Movie 2011 2160p UHD Blu-ray HEVC DTS-HD MA 7.1-SUPERSIZE&nbsp;&nbsp;&nbsp; <b>[<font class='free' >Free（下载量不统计）</font>]</b></h1>
<table width="1492" cellspacing="0" cellpadding="5">
<tr><td class="rowhead" width="13%">下载</td><td class="rowfollow" width="87%" align="left"><a class="index" href="download.php?id=700201">[52pt].Sample.Movie.2011.COMPLETE.UHD.BLURAY-SUPERSIZE.torrent</a>&nbsp;&nbsp;&nbsp;由&nbsp;<i>匿名</i>发布于<span title="2024-05-07 15:58:22">2年7月前</span></td></tr>
<tr><td class="rowhead nowrap" valign="top" align="right">副标题</td><td class="rowfollow" valign="top" align="left">样片(下)/样片：示例 4k UHD原盘粤语繁体中字</td></tr>
<tr><td class="rowhead nowrap" valign="top" align="right">基本信息</td><td class="rowfollow" valign="top" align="left"><b><b>大小：</b></b>37.25 GB&nbsp;&nbsp;&nbsp;<b>类型:</b>&nbsp;Movies/电影&nbsp;&nbsp;&nbsp;<b>媒介:&nbsp;</b>4K原盘中字（国粤语）&nbsp;&nbsp;&nbsp;<b>编码:&nbsp;</b>H.265(HEVC)&nbsp;&nbsp;&nbsp;<b>分辨率:&nbsp;</b>4K/2160P</td></tr>
<tr><td class="rowhead" valign="top">字幕</td><td class="rowfollow" align="left" valign="top"><table border="0" cellspacing="0"><tr><td class="embedded">该种子暂无字幕</td></tr></table><table border="0" cellspacing="0"><tr><td class="embedded"><form method="post" action="subtitles.php"><input type="hidden" name="torrent_name" value="Sample Movie 2011 2160p UHD Blu-ray HEVC DTS-HD MA 7.1-SUPERSIZE" /><input type="hidden" name="detail_torrent_id" value="700201" /><input type="hidden" name="in_detail" value="in_detail" /><input type="submit" value="上传字幕" /></form></td></tr></table></td></tr>
<tr><td class="rowhead nowrap" valign="top" align="right"><a href="javascript: klappe_news('descr')"><span class="nowrap"><img class="minus" src="pic/trans.gif" alt="Show/Hide" id="picdescr" title="" /> 简介</span></a></td><td class="rowfollow" valign="top" align="left"><div id='kdescr'>◎IMDB链接 &nbsp;<a class="faqlink" href="http://www.imdb.com/title/tt9900001">http://www.imdb.com/title/tt9900001</a><br /></div></td></tr>
</table>
</body></html>`

// 详情页（没有优惠的黑种）：h1 里是 <font class='Nofree'>100%（黑种 下载量全额统计）</font>，大小按 MB 写
const fiveTwoPTDetailNoPromoFixture = `<html><body>` + fiveTwoPTInfoBlock + `
<h1 align="center" id="top">Sample Anime S01E08 2026 1080p Baha WEB-DL x264 AAC-AnimeS@ADWeb&nbsp;&nbsp;&nbsp; <b>[<font class='Nofree' >100%（黑种 下载量全额统计）</font>]</b></h1>
<table width="1492" cellspacing="0" cellpadding="5">
<tr><td class="rowhead" width="13%">下载</td><td class="rowfollow" width="87%" align="left"><a class="index" href="download.php?id=700104">[52pt].Sample.Anime.S01.2026.1080p.Baha.WEB-DL.x264.AAC-ADWeb.torrent</a>&nbsp;&nbsp;&nbsp;由&nbsp;<i>匿名</i>发布于<span title="2026-11-25 07:25:09">9时7分前</span></td></tr>
<tr><td class="rowhead nowrap" valign="top" align="right">基本信息</td><td class="rowfollow" valign="top" align="left"><b><b>大小：</b></b>512.00 MB&nbsp;&nbsp;&nbsp;<b>类型:</b>&nbsp;Animations/动漫(画)</td></tr>
<tr><td class="rowhead" valign="top">字幕</td><td class="rowfollow" align="left" valign="top"><table border="0" cellspacing="0"><tr><td class="embedded"><form method="post" action="subtitles.php"><input type="hidden" name="torrent_name" value="Sample Anime S01E08 2026 1080p Baha WEB-DL x264 AAC-AnimeS@ADWeb" /><input type="hidden" name="detail_torrent_id" value="700104" /><input type="hidden" name="in_detail" value="in_detail" /><input type="submit" value="上传字幕" /></form></td></tr></table></td></tr>
<tr><td class="rowhead nowrap" valign="top" align="right"><a href="javascript: klappe_news('descr')"><span class="nowrap"><img class="minus" src="pic/trans.gif" alt="Show/Hide" id="picdescr" title="" /> 简介</span></a></td><td class="rowfollow" valign="top" align="left"><div id='kdescr'>◎豆瓣链接　<a class="faqlink" href="https://movie.douban.com/subject/99000001/">https://movie.douban.com/subject/99000001/</a><br /></div></td></tr>
</table>
</body></html>`

// 带通用 H&R 图标的详情页（52PT 的种子页面上没有这种标记，只用来确认 HRKeywords 还认 hit_run.gif）
const fiveTwoPTDetailWithHRFixture = `<html><body>
<h1 value="HR.Movie.2025.1080p">
  <input name="torrent_name" type="hidden" value="HR.Movie.2025.1080p" />
  <input name="detail_torrent_id" type="hidden" value="36012" />
</h1>
<table><tr><td class="rowhead">基本信息</td><td class="rowfollow">大小</td><td class="rowfollow">大小：5.00 GB</td></tr></table>
<img src="pic/hit_run.gif" alt="Hit and Run" />
</body></html>`

const fiveTwoPTIndexFixture = `<html><body>` + fiveTwoPTInfoBlock + `
<table class="main" width="1452" border="0" cellspacing="0" cellpadding="0"><tr><td class="embedded"><h2>最近消息</h2></td></tr></table>
</body></html>`

// 个人页：「传输」一格写分享率（下载量为 0 时上游不写这一行）、上传量、下载量；「BT时间」的「做种/下载时间比率」不是分享率。
// 「最近动向」下面紧跟一行空的「最近动向(地点)」。当前 IP、BT 客户端两行删掉了
const fiveTwoPTUserdetailsFixture = `<html><body>` + fiveTwoPTInfoBlock + `
<table width="100%" border="1" cellspacing="0" cellpadding="5">
<tr><td width="1%" class="rowhead nowrap" valign="top" align="right">邀请</td><td width="99%" class="rowfollow" valign="top" align="left"><a href="invite.php?id=70001" title="发送邀请">0</a></td></tr>
<tr><td width="1%" class="rowhead nowrap" valign="top" align="right">加入日期</td><td width="99%" class="rowfollow" valign="top" align="left">2024-03-09 10:20:30 (<span title="2024-03-09 10:20:30">2年8月前</span>)</td></tr>
<tr><td width="1%" class="rowhead nowrap" valign="top" align="right">最近动向</td><td width="99%" class="rowfollow" valign="top" align="left">2026-11-20 21:05:06 (<span title="2026-11-20 21:05:06">5天前</span>)</td></tr>
<tr><td width="1%" class="rowhead nowrap" valign="top" align="right">最近动向(地点)</td><td width="99%" class="rowfollow" valign="top" align="left"></td></tr>
<tr><td width="1%" class="rowhead nowrap" valign="top" align="right">传输</td><td width="99%" class="rowfollow" valign="top" align="left"><table border="0" cellspacing="0" cellpadding="0"><tr><td class="embedded"><strong>分享率</strong>:  <font color="">4.259</font></td><td class="embedded">&nbsp;&nbsp;<img src="pic/smilies/5.gif" alt="" /></td></tr><tr><td class="embedded"><strong>上传量</strong>:  1.25 TB</td><td class="embedded">&nbsp;&nbsp;<strong>下载量</strong>:  300.50 GB</td></tr></table></td></tr>
<tr><td width="1%" class="rowhead nowrap" valign="top" align="right">BT时间</td><td width="99%" class="rowfollow" valign="top" align="left"><table border="0" cellspacing="0" cellpadding="0"><tr><td class="embedded"><strong>做种/下载时间比率</strong>:  <font color="">512.250</font></td><td class="embedded">&nbsp;&nbsp;<img src="pic/smilies/163.gif" alt="" /></td></tr><tr><td class="embedded"><strong>做种时间</strong>:  1024天01:02:03</td><td class="embedded">&nbsp;&nbsp;<strong>下载时间</strong>:  2天00:00:00</td></tr></table></td></tr>
<tr><td width="1%" class="rowhead nowrap" valign="top" align="right">等级</td><td width="99%" class="rowfollow" valign="top" align="left"><img alt="(高中)Crazy User" title="(高中)Crazy User" src="pic/crazy.gif" /> </td></tr>
<tr><td width="1%" class="rowhead nowrap" valign="top" align="right">魔力值</td><td width="99%" class="rowfollow" valign="top" align="left">123456.70</td></tr>
<tr><td width="1%" class="rowhead nowrap" valign="top" align="right">H&R不达标记录</td><td width="99%" class="rowfollow" valign="top" align="left">1</td></tr>
<tr><td width="1%" class="rowhead nowrap" valign="top" align="right">当前做种: 2</td><td width="99%" class="rowfollow" valign="top" align="left"><a href="javascript: getusertorrentlistajax('70001', 'seeding', 'ka1'); klappe_news('a1')"><img class="plus" src="pic/trans.gif" id="pica1" alt="Show/Hide" title="显示/隐藏" />   <u>[显示/隐藏]</u></a><div id="ka1" style="display: none;"></div></td></tr>
</table>
</body></html>`

// 魔力值页：前面「0.2个魔力值 * 你的做种数」是规则说明，时魔只看「你当前每小时能获取…个魔力值」那一句
const fiveTwoPTMybonusFixture = `<html><body>` + fiveTwoPTInfoBlock + `
<table width="1452" cellpadding="3"><tr><td id="outer" class="text" align="left">
<h1>魔力值到底是什麽玩意儿，我怎样才能得到它？</h1><ul><li>做种每小时将得到如下的魔力值<ul><li>0.2个魔力值 * 你的做种数 (做种数最多计1520个)</li></ul></li><li>VIP捐赠者每次将得到2倍的魔力值</li></ul><div align="center">你当前每小时能获取45.678个魔力值 (A = 321.5)</div><table align="center" border="0" width="400"><tr><td class="loadbarbg" style='border: none; padding: 0px;'><img class="loadbarred" src="pic/trans.gif" style="width: 36.5px;" alt="9.1%" /></td></tr></table><h1>其他获取方式</h1><ul><li>发布新种子 = 80个魔力值</li></ul>
</td></tr></table>
</body></html>`

// 做种列表（getusertorrentlistajax.php?type=seeding）：体积写成「12.50<br />GB」，黑种与优惠标记跟在标题后面
const fiveTwoPTSeedingFixture = `<b>2</b>条记录<br /><table border="1" cellspacing="0" cellpadding="5" width="1302"><tr><td class="colhead" style="padding: 0px">类型</td><td class="colhead" align="center">标题</td><td class="colhead" align="center"><img class="size" src="pic/trans.gif" alt="size" title="大小" /></td><td class="colhead" align="center"><img class="seeders" src="pic/trans.gif" alt="seeders" title="种子数" /></td><td class="colhead" align="center"><img class="leechers" src="pic/trans.gif" alt="leechers" title="下载数" /></td><td class="colhead" align="center">上传</td><td class="colhead" align="center">下载</td><td class="colhead" align="center">分享率</td></tr>
<tr><td class="rowfollow nowrap" valign="middle" style='padding: 0px'><a href="torrents.php?allsec=1&amp;cat=402"><img class="c_tvseries" src="pic/cattrans.gif" alt="TV Series/剧集" title="TV Series/剧集" style="background-image: url(pic/category/chd/scenetorrents/chs/catsprites.png);" /></a></td>
<td class="rowfollow" width="100%" align="left"><a href="details.php?id=700102&amp;hit=1" title="Sample Show S01 2010 1080p BluRay x265 10bit DTS-HD MA 5.1-HDS"><b>Sample Show S01 2010 1080p BluRay x265 10bit DTS-HD MA 5.1-HDS</b></a> <span style='display:inline-block; width:36px; height:12px; background:#000; color:#fff; font-size:12px; text-align:center; line-height:12px; margin-left:1px;' title='100%（黑种 下载量全额统计）'>100%</span><br />样例剧 第一季 全4集 | 4K HDR</td><td class="rowfollow" align="center">12.50<br />GB</td><td class="rowfollow" align="center">3</td><td class="rowfollow" align="center">0</td><td class="rowfollow" align="center">0.00<br />KB</td><td class="rowfollow" align="center">0.00<br />KB</td><td class="rowfollow" align="center">---</td></tr>
<tr><td class="rowfollow nowrap" valign="middle" style='padding: 0px'><a href="torrents.php?allsec=1&amp;cat=401"><img class="c_movies" src="pic/cattrans.gif" alt="Movies/电影" title="Movies/电影" style="background-image: url(pic/category/chd/scenetorrents/chs/catsprites.png);" /></a></td>
<td class="rowfollow" width="100%" align="left"><a href="details.php?id=700201&amp;hit=1" title="Sample Movie 1988 BluRay 1080p x264 DTS-HD MA 2.0 2Audio-MTeam"><b>Sample Movie 1988 BluRay 1080p x264 DTS-HD MA 2.0 2Audio-MTeam</b></a> <img class="pro_50pctdown" src="pic/trans.gif" alt="50%" title="50%（下载量按50%统计）" /><br />样片 | 1988 | 喜剧 | ARDTU</td><td class="rowfollow" align="center">1.20<br />TB</td><td class="rowfollow" align="center">6</td><td class="rowfollow" align="center">0</td><td class="rowfollow" align="center">3.15<br />GB</td><td class="rowfollow" align="center">0.00<br />KB</td><td class="rowfollow" align="center">Inf.</td></tr>
</table>
`

// Cookie 失效时首页跳到登录页（2026-11-26 采集的 login.php，验证码的 imagehash 换成了示例值）
const fiveTwoPTLoginFixture = `<html><head><title>52PT :: 登录 - Powered by NexusPHP</title></head><body>
<form method="post" action="takelogin.php">
<table border="0" cellpadding="5">
<tr><td class="rowhead">用户名：</td><td class="rowfollow" align="left"><input type="text" name="username" style="width: 180px; border: 1px solid gray" /></td></tr>
<tr><td class="rowhead">密码：</td><td class="rowfollow" align="left"><input type="password" name="password" style="width: 180px; border: 1px solid gray"/></td></tr>
<tr><td class="rowhead">验证码：</td><td align="left"><input type="text" autocomplete="off" style="width: 180px; border: 1px solid gray; font-size:20px;" name="imagestring" value="" /><input type="hidden" name="imagehash" value="00000000000000000000000000000000" /></td></tr>
<tr><td class="toolbox" colspan="2" align="right"><input type="submit" value="点击这里登录" class="btn" /></td></tr>
</table>
</form>
</body></html>`

func getFiveTwoPTDef(t *testing.T) *v2.SiteDefinition {
	t.Helper()
	def, ok := v2.GetDefinitionRegistry().Get("52pt")
	require.True(t, ok)
	return def
}

var fiveTwoPTCST = time.FixedZone("CST", 8*3600)

// fiveTwoPTServer 按路径回页面，记下每个路径的查询串。
type fiveTwoPTServer struct {
	*httptest.Server
	mu      sync.Mutex
	queries map[string][]string
}

func newFiveTwoPTServer(t *testing.T, pages map[string]string) *fiveTwoPTServer {
	t.Helper()
	s := &fiveTwoPTServer{queries: map[string][]string{}}
	s.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s.mu.Lock()
		s.queries[r.URL.Path] = append(s.queries[r.URL.Path], r.URL.RawQuery)
		s.mu.Unlock()
		page, ok := pages[r.URL.Path]
		if !ok {
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write([]byte(page))
	}))
	t.Cleanup(s.Close)
	return s
}

func (s *fiveTwoPTServer) requests(path string) []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]string(nil), s.queries[path]...)
}

// site 按真正运行时的建法建站点：SiteFactory 把定义里的选择器并进默认值。
func (s *fiveTwoPTServer) site(t *testing.T) *v2.BaseSite[v2.NexusPHPRequest, v2.NexusPHPResponse] {
	t.Helper()
	site, err := v2.NewSiteFactory(nil).CreateSite(v2.SiteConfig{
		ID: "52pt", BaseURL: s.URL, Options: json.RawMessage(`{"cookie":"test_cookie=1"}`), RateLimit: 100, RateBurst: 10,
	})
	require.NoError(t, err)
	base, ok := site.(*v2.BaseSite[v2.NexusPHPRequest, v2.NexusPHPResponse])
	require.True(t, ok)
	return base
}

func testFiveTwoPTSearch(t *testing.T) {
	srv := newFiveTwoPTServer(t, map[string]string{"/torrents.php": fiveTwoPTSearchFixture})

	items, err := srv.site(t).Search(context.Background(), v2.SearchQuery{Keyword: "Sample", FreeOnly: true})
	require.NoError(t, err)
	require.Len(t, items, 4, "表头不算种子")

	// 免费列表的筛选是 spstate=2（采集的免费列表就是 torrents.php?spstate=2）
	reqs := srv.requests("/torrents.php")
	require.Len(t, reqs, 1)
	q, err := url.ParseQuery(reqs[0])
	require.NoError(t, err)
	assert.Equal(t, "Sample", q.Get("search"))
	assert.Equal(t, "2", q.Get("spstate"))

	before := time.Date(2026, 11, 26, 12, 0, 0, 0, fiveTwoPTCST)

	// 置顶的 2X 免费：没写结束时间，有效期未知；副标题去掉标签、还原实体；整站 H&R 在列表上没有单独的标记
	sticky := items[0]
	assert.Equal(t, "700101", sticky.ID)
	assert.Equal(t, "Sample Movie 2026 2160p UHD Blu-ray Remux HEVC Atmos TrueHD7 1-52pt", sticky.Title)
	assert.Equal(t, "样片 第三季/Sample & Show(台)【内封简繁 简繁英双语字幕】", sticky.Subtitle)
	assert.Equal(t, v2.Discount2xFree, sticky.DiscountLevel, "行背景 thirtypercentdown_bg 是置顶，不是 30%")
	assert.True(t, sticky.DiscountEndTime.IsZero())
	assert.Equal(t, v2.FreeUnknown, sticky.Promotion(before).Validity)
	assert.InDelta(t, 88.66*(1<<30), float64(sticky.SizeBytes), 1)
	assert.Equal(t, 31, sticky.Seeders)
	assert.Equal(t, 2, sticky.Leechers)
	assert.Equal(t, 45, sticky.Snatched)
	assert.Equal(t, "Movies/电影", sticky.Category)
	// 发布时间取第 4 列 span 的 title。NexusPHP 列表的发布时间现在按 UTC 解析（各站一样的已知问题，不在这里改），只确认取到了
	assert.NotZero(t, sticky.UploadedAt)
	assert.False(t, sticky.HasHR)

	// 限时免费：结束时间取图标提示里的 span title（北京时间）
	free := items[1]
	assert.Equal(t, "700102", free.ID)
	assert.Equal(t, v2.DiscountFree, free.DiscountLevel)
	assert.True(t, free.DiscountEndTime.Equal(time.Date(2026, 11, 28, 9, 30, 0, 0, fiveTwoPTCST)), free.DiscountEndTime)
	assert.Equal(t, v2.FreeUntil, free.Promotion(before).Validity)
	assert.Equal(t, "样例剧 第一季 全4集 /简繁字幕|双语字幕", free.Subtitle)
	assert.InDelta(t, 12.5*(1<<30), float64(free.SizeBytes), 1)
	assert.Equal(t, 7, free.Seeders)
	assert.Equal(t, 4, free.Leechers)
	assert.Equal(t, 0, free.Snatched, "没人完成时完成数一格只写 0，没有链接")
	assert.Equal(t, "TV Series/剧集", free.Category)

	half := items[2]
	assert.Equal(t, "700103", half.ID)
	assert.Equal(t, v2.DiscountPercent50, half.DiscountLevel)
	assert.True(t, half.DiscountEndTime.IsZero())
	assert.Equal(t, "【样例演唱会 原盘中字ISO】", half.Subtitle)
	assert.InDelta(t, 20.0*(1<<30), float64(half.SizeBytes), 1)

	// 黑种：100% 的黑色 span 不是优惠，也不是副标题
	black := items[3]
	assert.Equal(t, "700104", black.ID)
	assert.Equal(t, v2.DiscountNone, black.DiscountLevel)
	assert.Equal(t, "2026年10月新番 样例动画 第08集 | ARDTU", black.Subtitle)
	assert.InDelta(t, 512.0*(1<<20), float64(black.SizeBytes), 1)
	assert.Equal(t, 6, black.Seeders)
	assert.Equal(t, 0, black.Leechers)
	assert.Equal(t, 4, black.Snatched)
	assert.Equal(t, "Animations/动漫(画)", black.Category)
}

func testFiveTwoPTDetail(t *testing.T) {
	def := getFiveTwoPTDef(t)
	parser := v2.NewNexusPHPParserFromDefinition(def)

	t.Run("限时免费", func(t *testing.T) {
		info := parser.ParseAll(FixtureDoc(t, "52pt_detail", fiveTwoPTDetailFixture).Selection)
		assert.Equal(t, "700201", info.TorrentID)
		assert.Equal(t, "Sample Movie 2011 2160p UHD Blu-ray HEVC DTS-HD MA 7.1-SUPERSIZE", info.Title, "标题不带 h1 里的促销文字")
		assert.Equal(t, v2.DiscountFree, info.DiscountLevel)
		assert.True(t, info.DiscountEnd.IsZero(), "详情页不写结束时间")
		assert.InDelta(t, 37.25*1024, info.SizeMB, 0.01)
		assert.Equal(t, "tt9900001", info.IMDbID)
		assert.False(t, info.HasHR, "页头与公告里的「H&R」不是种子的标记")
	})

	t.Run("没有优惠的黑种", func(t *testing.T) {
		info := parser.ParseAll(FixtureDoc(t, "52pt_detail_nopromo", fiveTwoPTDetailNoPromoFixture).Selection)
		assert.Equal(t, "700104", info.TorrentID)
		assert.Equal(t, "Sample Anime S01E08 2026 1080p Baha WEB-DL x264 AAC-AnimeS@ADWeb", info.Title)
		assert.Equal(t, v2.DiscountNone, info.DiscountLevel, "Nofree 是 100%")
		assert.InDelta(t, 512.0, info.SizeMB, 0.01)
		assert.Equal(t, "99000001", info.DoubanID)
		assert.False(t, info.HasHR)
	})

	t.Run("通用 H&R 图标", func(t *testing.T) {
		hrInfo := parser.ParseAll(FixtureDoc(t, "52pt_detail_hr", fiveTwoPTDetailWithHRFixture).Selection)
		assert.Equal(t, "36012", hrInfo.TorrentID)
		assert.True(t, hrInfo.HasHR)
	})
}

func testFiveTwoPTUserInfo(t *testing.T) {
	def := getFiveTwoPTDef(t)
	driver := newTestNexusPHPDriver(def)

	t.Run("IndexPage", func(t *testing.T) {
		doc := FixtureDoc(t, "52pt_index", fiveTwoPTIndexFixture)
		for field, want := range map[string]string{
			"id":             "70001",
			"name":           "demo_user",
			"bonus":          "123456.7",
			"seeding":        "2",
			"leeching":       "3",
			"hnrUnsatisfied": "1",
		} {
			sel, ok := def.UserInfo.Selectors[field]
			require.True(t, ok, "selector %q missing", field)
			assert.Equal(t, want, driver.ExtractFieldValuePublic(doc, sel), "field %q", field)
		}
	})

	// 页头的 H&R 计数：采集是简体界面；繁体界面要是把这段站点自定义的文字翻成「未達標」，也取「未…标」后面的数
	for _, unmet := range []string{"未达标", "未達標", "未達标"} {
		t.Run("HnRUnsatisfied/"+unmet, func(t *testing.T) {
			page := `<html><body><table id="info_block"><tr><td><a href="myhr.php">【一键清除不达标H&R</font> 考查中4/<font color=red>` +
				unmet + `2</a>】</td></tr></table></body></html>`
			doc := FixtureDoc(t, "52pt_hnr", page)
			assert.Equal(t, "2", driver.ExtractFieldValuePublic(doc, def.UserInfo.Selectors["hnrUnsatisfied"]))
		})
	}

	t.Run("MybonusPage", func(t *testing.T) {
		doc := FixtureDoc(t, "52pt_mybonus", fiveTwoPTMybonusFixture)
		assert.Equal(t, "45.678", driver.ExtractFieldValuePublic(doc, def.UserInfo.Selectors["bonusPerHour"]),
			"取「你当前每小时能获取」那一句，不是规则里的 0.2")
	})

	t.Run("UserdetailsPage", func(t *testing.T) {
		doc := FixtureDoc(t, "52pt_userdetails", fiveTwoPTUserdetailsFixture)
		ratio := driver.ExtractFieldValuePublic(doc, def.UserInfo.Selectors["ratio"])
		assert.Equal(t, "4.26", ratio, "页头的分享率 4.260，不是「做种/下载时间比率」512.250")
		assert.Equal(t, "(高中)Crazy User", driver.ExtractFieldValuePublic(doc, def.UserInfo.Selectors["levelName"]))
		assert.Equal(t, "1709950830", driver.ExtractFieldValuePublic(doc, def.UserInfo.Selectors["joinTime"]))
		assert.Equal(t, "1795179906", driver.ExtractFieldValuePublic(doc, def.UserInfo.Selectors["lastAccessAt"]))
	})

	// 只上传、没下载时个人页不写分享率，页头按上游写无穷（lang_functions.php 的 text_inf）：和 GameGamePT 一样折算成 9999999，
	// 不当成 0（52PT 上没采到这种页面）
	for _, inf := range []string{"无限", "無限", "Inf.", "∞"} {
		t.Run("InfiniteRatio/"+inf, func(t *testing.T) {
			page := `<html><body><table id="info_block"><tr><td><font class="color_ratio">分享率：</font> ` + inf +
				`  <font class='color_uploaded'>上传量：</font> 1.00 TB<font class='color_downloaded'> 下载量：</font> 0.00 KB</td></tr></table></body></html>`
			doc := FixtureDoc(t, "52pt_infinite_ratio", page)
			got := driver.ExtractFieldValuePublic(doc, def.UserInfo.Selectors["ratio"])
			v, err := strconv.ParseFloat(got, 64)
			require.NoError(t, err, "ratio %q", got)
			assert.Equal(t, float64(v2.InfiniteRatio), v)
		})
	}

	t.Run("LevelNames", func(t *testing.T) {
		for name, id := range map[string]int{
			"(留校察看)Peasant":     0,
			"(幼儿班)User":         1,
			"(小学)Power User":    2,
			"(初中)Elite User":    3,
			"(高中)Crazy User":    4,
			"(大专)Veteran User":  6,
			"(博士)Nexus Master":  9,
			"名誉校长(VIP)":         v2.MinVipLevelID,
			"教员(Uploader)":      v2.MinManagerLevelID,
			"校长(Administrator)": v2.MinManagerLevelID,
		} {
			assert.Equal(t, id, v2.GuessUserLevelID(&v2.UserInfo{LevelName: name}, def.LevelRequirements), name)
		}
	})

	// 整个流程按真正运行时的建法走：首页、魔力值页、个人页（编号取自首页）、做种列表
	t.Run("GetUserInfo", func(t *testing.T) {
		srv := newFiveTwoPTServer(t, map[string]string{
			"/index.php":                  fiveTwoPTIndexFixture,
			"/mybonus.php":                fiveTwoPTMybonusFixture,
			"/userdetails.php":            fiveTwoPTUserdetailsFixture,
			"/getusertorrentlistajax.php": fiveTwoPTSeedingFixture,
		})

		info, err := srv.site(t).GetUserInfo(context.Background())
		require.NoError(t, err)
		assert.Equal(t, []string{"id=70001"}, srv.requests("/userdetails.php"))
		seedingQuery, err := url.ParseQuery(srv.requests("/getusertorrentlistajax.php")[0])
		require.NoError(t, err)
		assert.Equal(t, "70001", seedingQuery.Get("userid"))
		assert.Equal(t, "seeding", seedingQuery.Get("type"))

		assert.Equal(t, "70001", info.UserID)
		assert.Equal(t, "demo_user", info.Username)
		assert.InDelta(t, 1.25*(1<<40), float64(info.Uploaded), 1)
		assert.InDelta(t, 300.5*(1<<30), float64(info.Downloaded), 1)
		// 1.25 TB / 300.50 GB = 1280 / 300.5 ≈ 4.2596
		assert.InDelta(t, 4.26, info.Ratio, 0.001)
		assert.InDelta(t, 123456.7, info.Bonus, 0.01)
		assert.InDelta(t, 45.678, info.BonusPerHour, 0.0001)
		assert.Equal(t, 2, info.Seeding)
		assert.Equal(t, 3, info.Leeching)
		assert.Equal(t, 1, info.HnRUnsatisfied)
		assert.Equal(t, "(高中)Crazy User", info.LevelName)
		assert.Equal(t, time.Date(2024, 3, 9, 10, 20, 30, 0, fiveTwoPTCST).Unix(), info.JoinDate)
		assert.Equal(t, time.Date(2026, 11, 20, 21, 5, 6, 0, fiveTwoPTCST).Unix(), info.LastAccess)
		// 做种体积按列表的「大小」一列加起来：12.50 GB + 1.20 TB
		assert.InDelta(t, 12.5*(1<<30)+1.2*(1<<40), float64(info.SeederSize), 2)

		// 保号探测：按个人页「最近动向」记最近访问，不用探测时间兜底
		clock := sitelogin.NewFakeClock(time.Date(2026, 11, 26, 0, 0, 0, 0, time.UTC))
		probe := sitelogin.ClassifyUserInfo(def, info, nil, clock)
		require.Equal(t, sitelogin.OK, probe.Status, probe.Diagnostic)
		require.NotNil(t, probe.LastAccessAt)
		assert.Equal(t, time.Date(2026, 11, 20, 21, 5, 6, 0, fiveTwoPTCST).Unix(), probe.LastAccessAt.Unix())
	})

	// 只上传、没下载：页头分享率按上游写「无限」、下载量 0.00 KB；个人页「传输」一格上游不写分享率那一行，只有上传量与
	// 下载量。整个流程取到的下载量是 0、分享率是 InfiniteRatio，不是「BT时间」一格的「做种/下载时间比率」512.250
	t.Run("GetUserInfoInfiniteRatio", func(t *testing.T) {
		header := strings.NewReplacer(
			`<font class="color_ratio">分享率：</font> 4.260`, `<font class="color_ratio">分享率：</font> 无限`,
			`<font class='color_downloaded'> 下载量：</font> 300.50 GB`, `<font class='color_downloaded'> 下载量：</font> 0.00 KB`,
		)
		transfer := strings.NewReplacer(
			`<tr><td class="embedded"><strong>分享率</strong>:  <font color="">4.259</font></td><td class="embedded">&nbsp;&nbsp;<img src="pic/smilies/5.gif" alt="" /></td></tr>`, ``,
			`<strong>下载量</strong>:  300.50 GB`, `<strong>下载量</strong>:  0.00 KB`,
		)
		index := header.Replace(fiveTwoPTIndexFixture)
		userdetails := transfer.Replace(header.Replace(fiveTwoPTUserdetailsFixture))
		// 替换落空时测的就不是这种页面了
		for _, page := range []string{index, userdetails} {
			require.Contains(t, page, `分享率：</font> 无限`)
			require.Contains(t, page, `下载量：</font> 0.00 KB`)
		}
		require.NotContains(t, userdetails, "<strong>分享率</strong>")
		require.Contains(t, userdetails, "<strong>下载量</strong>:  0.00 KB")
		require.Contains(t, userdetails, "做种/下载时间比率")

		srv := newFiveTwoPTServer(t, map[string]string{
			"/index.php":                  index,
			"/mybonus.php":                header.Replace(fiveTwoPTMybonusFixture),
			"/userdetails.php":            userdetails,
			"/getusertorrentlistajax.php": fiveTwoPTSeedingFixture,
		})
		info, err := srv.site(t).GetUserInfo(context.Background())
		require.NoError(t, err)
		assert.InDelta(t, 1.25*(1<<40), float64(info.Uploaded), 1)
		assert.Zero(t, info.Downloaded)
		assert.Equal(t, float64(v2.InfiniteRatio), info.Ratio)
	})
}

// Cookie 失效时首页回的是登录页：认成会话过期，不当成取到了空的用户信息
func TestFiveTwoPT_GetUserInfoLoginPage(t *testing.T) {
	def := getFiveTwoPTDef(t)
	srv := newFiveTwoPTServer(t, map[string]string{
		"/index.php":   fiveTwoPTLoginFixture,
		"/mybonus.php": fiveTwoPTLoginFixture,
	})

	info, err := srv.site(t).GetUserInfo(context.Background())
	require.Error(t, err)
	assert.ErrorIs(t, err, v2.ErrSessionExpired)
	probe := sitelogin.ClassifyUserInfo(def, info, err, sitelogin.NewFakeClock(time.Date(2026, 11, 26, 0, 0, 0, 0, time.UTC)))
	assert.Equal(t, sitelogin.SESSION_EXPIRED, probe.Status, probe.Diagnostic)
}

// 签到：issue #937 起签到改从首页「做种会员签到处」进入、要过 Cloudflare 人机验证，定义标为不支持；
// 站点实例也报不支持，不再打开 bakatest.php 答题，签到不发请求
func TestFiveTwoPT_AttendanceUnsupported(t *testing.T) {
	def := getFiveTwoPTDef(t)
	ok, reason := v2.AttendanceSupport(def)
	assert.False(t, ok)
	assert.Contains(t, reason, "做种会员签到处")
	assert.Contains(t, reason, "人机验证")
	assert.Contains(t, reason, "请在网页上签到")
	assert.Empty(t, v2.AttendanceChallengeOf(def), "不再按 bakatest.php 答题")

	srv := newFiveTwoPTServer(t, map[string]string{
		"/bakatest.php":   `<html><body><form action="/bakatest.php" method="post"><input type="hidden" name="questionid" value="1" /></form></body></html>`,
		"/attendance.php": `<html><body>签到成功</body></html>`,
		"/index.php":      fiveTwoPTIndexFixture,
	})
	site := srv.site(t)
	assert.False(t, site.SupportsAttendance())
	_, err := site.Attend(context.Background())
	require.Error(t, err)
	assert.ErrorIs(t, err, v2.ErrAttendanceUnsupported)
	assert.Contains(t, err.Error(), "人机验证")
	for _, path := range []string{"/bakatest.php", "/attendance.php", "/index.php"} {
		assert.Empty(t, srv.requests(path), "不支持时不发请求：%s", path)
	}
}

// H&R：整站 H&R，完成起 5 天内做种满 24 小时（另一条是单种实际分享率达到 1，在站点设置里填上传量达标）。
// 定义按 24 小时算，不随体积变；种子页面上没有单独的标记，消费方按整站 H&R 处理
func TestFiveTwoPT_HR(t *testing.T) {
	def := getFiveTwoPTDef(t)
	assert.True(t, def.HREnabled)
	assert.True(t, def.HasHRSeedTimeRule(), "定义写了做种时长")
	assert.Empty(t, def.HRSeedTimeRules, "不按体积分档")
	assert.Nil(t, def.HRCalcSeedTime)
	for _, size := range []int64{0, 512 << 20, 50 << 30, 2 << 40} {
		assert.Equal(t, 24, def.CalcHRSeedTimeH(size), "size=%d", size)
		assert.Equal(t, 24, v2.ResolveHRSeedTimeH(def, size, 0), "size=%d", size)
		// 定义算得出时按定义，站点设置里填的做种要求不覆盖它
		assert.Equal(t, 24, v2.ResolveHRSeedTimeH(def, size, 72), "size=%d", size)
	}
}

func TestFiveTwoPT_Fixtures_NoSecrets(t *testing.T) {
	fixtures := map[string]string{
		"search":         fiveTwoPTSearchFixture,
		"index":          fiveTwoPTIndexFixture,
		"userdetails":    fiveTwoPTUserdetailsFixture,
		"mybonus":        fiveTwoPTMybonusFixture,
		"seeding":        fiveTwoPTSeedingFixture,
		"detail":         fiveTwoPTDetailFixture,
		"detail_nopromo": fiveTwoPTDetailNoPromoFixture,
		"detail_hr":      fiveTwoPTDetailWithHRFixture,
		"login":          fiveTwoPTLoginFixture,
	}
	for name, data := range fixtures {
		t.Run(name, func(t *testing.T) {
			RequireNoSecrets(t, name, data)
			assert.NotContains(t, data, "passkey=", "%s: 不能带 passkey", name)
		})
	}
}
