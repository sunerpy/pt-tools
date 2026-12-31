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
		SiteID:   "starspace",
		Search:   testStarSpaceSearch,
		Detail:   testStarSpaceDetail,
		UserInfo: testStarSpaceUserInfo,
	})
}

// --- Fixtures ---
//
// 结构照搬 2026-11-30 登录后经浏览器取到的真实页面（中文界面）：服务端原样输出的 HTML 用单引号，页头第二行的统计、
// 列表的 id（tm_td_size 这类）、详情页一行一项的写法都保留，导航菜单、群聊、简介与 MediaInfo 删掉了。用户名、用户编号、
// 邮箱、BT 客户端一整行、各项统计（含邀请名额与评论数）、加入与访问时间、种子名与编号、豆瓣与 IMDb 编号都换成了虚构的值，
// 音乐区详情的文件体积、做种人数与年份也是编的；下载链接里的 passkey 换成 FAKE_TEST_PASSKEY。「提示信息」页与登录页
// 原样保留（页面上没有账号信息）。

// ssFixtureNow 是换算列表上相对时间（发布时间、免费剩余时间）用的「现在」（北京时间）。
var ssFixtureNow = time.Date(2026, 11, 30, 11, 0, 0, 0, ssLocation)

const ssFixtureCookie = "PHPSESSID=fakesession; ffid=12345; ff1=fake0001; ff2=fake0002"

// ssFixtureTop 是登录以后每一页的页头：站名、全站公告、导航（「用户面板」下有退出链接）与第二行的个人统计。
const ssFixtureTop = `<body id='green' class='body'>
<span id='top'></span>
<table class='table_outside' id='table_top' style='width: 95%;'>
<tr>
    <td id='td_top1'>
    <div class='logo'>影</div>
    </td>
    <td id='td_top2'>
    音乐版块所有种子 FREE 到 2027-01-01
    </td>
<tr>
</table>
<table class='table_outside' style='width: 95%;'><tr><td>
<table id='table_navigate' class='corner_top6'>
<tr>
<td id='td_navigate'>
  <table id='table_menu'>
  <tr>
  <td id='td_menu'>
<ul id='nav_menu'>
<li class='dropdown'><a class='tablink' href='../p_index/index.php'><i id='menu_ico' class='fas fa-home'></i> 首页</a></li>
<li class='dropdown'><a class='tablink' href='../p_user/edit_user.php'><i class='fas fa-tools'></i> 用户面板</a>
  <div>
    <table class='table_ddl'>
      <tr><td id='menu_sub'><a href='../p_login/logout.php'><span class='href_menu'>退出</span></a></td></tr>
    </table>
  </div>
</li>
<li class='dropdown'><a class='tablink' href='../p_torrent/video_list_g.php'><i class='fas fa-tv'></i> 视频</a></li>
<li class='dropdown'><a class='tablink' href='../p_music/music_list_t.php'><i class='fas fa-music'></i> 音乐</a>
</li><li class='dropdown'><a class='tablink' href='../p_torrent/video_list_t.php?pop=10'><i class='fas fa-arrow-circle-up'></i> 置顶免费</a></li>
</ul>
  </td>
  </tr>
  </table>
</td>
</tr>
<tr>
<td style='text-align: center; padding-top: 5px; padding-bottom: 5px;'>
<span id='user_info'>欢迎：<a href='../p_user/user_detail.php?uid=12345'><span class='uc3'>fixture_user</span></a></span>
<span id='user_info'><a href='../page/top.php?type=total'>贡献：45.678</a></span>
<span id='user_info'><a href='../page/top.php?type=total'>排名：321</a></span>
<span id='user_info'><a href='../p_bonus/bonus_hour.php'>魔力：12,345.6</a></span>
<span id='user_info'><a href='../p_bonus/bonus_hour.php'>积分：6,543.2</a></span>
<span id='user_info'><a href='../p_user/user_upload.php'>上传：512.00 G</a></span>
<span id='user_info_no_hover'>下载：128.00 G</span>
<span id='user_info'><a href='../p_torrent/torrent_user.php?pop=7'>发种：3</a></span>
<span id='user_info'><a href='../p_torrent/torrent_user.php?pop=8'><img style='padding-bottom: 1px;margin: 0;' src='../images/ico_up.png' alt='做种数' title='做种数'> 42&nbsp; </a></span>
<span id='user_info'><a href='../p_torrent/torrent_user.php?pop=9'><img style='padding-bottom: 1px;margin: 0;' src='../images/ico_dl.png' title='下载数' alt='下载数'> 2&nbsp; </a></span>
<span id='user_info'><a href='../p_torrent/torrent_user.php?pop=6'>收藏</a></span>
<span id='user_info'><a href='../p_rss/rss_create.php'>RSS</a></span>
</td>
</tr>
</table>
<table id='tb_content' class='corner_bottom6'><tr><td style='border-style: none; border-top-style: solid; vertical-align: top;'>
<br>
<!-- page begin -->
`

const ssFixtureBottom = `
<!-- page end -->
<br>
</td></tr></table>
</td></tr></table>
<div class='div_footer'>Created in 0.00405 seconds, 4 database query, 4 cache read, 4 cache write. Powered by FireFly.</div>
<span id='bottom'></span></body>
</html>`

// ssFixturePage 是登录以后的一页：标题、页头、正文、页脚。
func ssFixturePage(title, body string) string {
	return "<!DOCTYPE html>\n<html lang='cmn-Hans-CN'>\n<head>\n<title>" + title +
		"</title>\n<meta http-equiv='Content-Type' content='text/html; charset=utf-8'>\n" +
		"<link type='text/css' rel='stylesheet' href='../css/css_main.css?d=1'>\n</head>\n\n" +
		ssFixtureTop + body + ssFixtureBottom
}

// ssSearchForm 是列表上方的筛选表单（关键词输入框最多 32 个字，免费勾选框的值是 2）。
const ssSearchForm = `<form method='get' action='video_list_t.php'>
<table class='table_detail width1'>
<tr id='tr_top'>
<th class='corner1'>官方</th>
<th>免费</th>
<th>中字</th>
<th>完结</th>
<th>做种数</th>
<th>媒介</th>
<th>分类</th>
<th>关键字/范围</th>
<th>排序</th>
<th class='corner2'></th>
</tr>
<tr id='tr_item' style='border-style: none; text-align: center;'>
<td class='corner4'><input type='checkbox' id='tag_gf' name='tag_gf' value='1' ></td>
<td><input type='checkbox' id='tag_free' name='tag_free' value='2' ></td>
<td><input type='checkbox' id='tag_zz' name='tag_zz' value='1' ></td>
<td><input type='checkbox' id='complete' name='complete' value='1' ></td>
<td><select name='seeder' style='width: 40px;'>
<option value=''></option>
<option value='1' >≤1</option>
</select>
</td>
<td><select name='source' >
<option value='' selected='selected'></option>
<option value='s13'>Web-DL</option>
<option value='s44'>BD ISO</option>
</select>
</td>
<td><select name='cat' >
<option value=''></option>
<option value='mo'>电影</option>
<option value='tv'>剧集</option>
<option value='an'>动画</option>
<option value='do'>纪录片</option>
<option value='mv'>MV</option>
<option value='sp'>体育</option>
<option value='ot'>综艺</option>
</select>
</td>
<td><input name='search' type='text' maxlength='32' value='fixture' autocomplete='off' />&nbsp;
<select name='area'><option value='name' >标题/副标题</option><option value='imdb' >IMDB ID</option><option value='douban' >豆瓣</option></select></td>
<td><select name='column'>
<option value='tr_create_time' >发布日期</option>
<option value='tr_size' >体积</option>
</select>
<select name='sort'>
<option value='desc' >降序</option>
<option value='asc' >升序</option>
</select>
</td>
<td class='corner3'><input id='btn_search' name='btn_search' type='submit' value='搜索'><input type='hidden' name='suggest' value='' /></td>
</tr>
</table>
</form>
<br>
`

// ssSearchFixture 是关键词搜索的结果：普通的一行（豆瓣、IMDb、发布者匿名）、置顶免费的两行（剩余「1日23时」与「7时16分」，
// 其中一行有「下载过未在做种」的进度条、一行发布者是用户链接）、没有标签与评分链接的一行（发布者「--」）。
var ssSearchFixture = ssFixturePage("视频 : 种子列表", ssSearchForm+`<table id='table_pager' style='width: 92%;'>
<tr><td style='text-align: center;'>
<span class='pager_current'>4</span>
</td></tr>
</table>

<br><table id='table_tm' class='table_detail width1'>
<tr id='tr_top'>
<th class='corner1'>分类</th>
<th>媒介</th>
<th>标题</th>
<th>评分</th>
<th>体积</th>
<th><img class='ico_up' src='../images/trans.gif' alt='做种人数' title='做种人数' /></th>
<th><img class='ico_down' src='../images/trans.gif' title='下载人数' alt='下载人数'/></th>
<th><img class='ico_complete' src='../images/trans.gif' alt='完成次数' title='完成次数' /></th>
<th class='corner2'>发布者</th>
</tr>

<tr id='tr_list' class='tm_tr_top0'>
<td id='tm_td_cat'>
<table id='table_cat'><tr id='table_cat_tr1'><td class='corner_top icon_status' id='table_cat_td1'><i class='fas fa-video' style='margin-top: 3px;'></i></td></tr><tr id='table_cat_tr2'><td class='corner_bottom' id='table_cat_td2'>电影</td></tr></table></td>
<td id='tm_td_cat'>
<table id='table_cat'><tr id='table_cat_tr1'><td class='corner_top' id='table_cat_td1'>BD ISO</td></tr><tr id='table_cat_tr2'><td class='corner_bottom' id='table_cat_td3'>1080</td></tr></table></td>
<td id='tm_td_info'>
<div id='tm_div_name'><a href='video_detail.php?tid=9904338'>Fixture Movie 1986 1080p Blu-ray AVC DTS-HD MA 2.0</a></div>
<div id='tm_div_desc'>示例电影 | 类别：恐怖 【区锁已解】</div>
<div id='tm_div_ico' style='vertical-align: bottom; display: inline;'>
<img class='check_no' src='../images/trans.gif' alt='Bookmarked' title='未审核' />&nbsp;
<a id='bm_9904338'  href="javascript: bookmark('9904338');"><img class='add_to_bm' src='../images/trans.gif' alt='Add to bookmark' title='Add to bookmark' /></a>&nbsp;
<a href='../p_torrent/download.php?tid=9904338&passkey=FAKE_TEST_PASSKEY'><img class='download' src='../images/trans.gif' title='下载本种' alt='下载' /></a>&nbsp;
</div>
<span class='tag'>英字</span>&nbsp;
<span class='tag'>英语</span>&nbsp;
</td>
<td id='tm_td_score'><a href='https://movie.douban.com/subject/9990001/' target='_blank'><img class='ico_douban' src='../images/trans.gif' title='' alt=''/> -1.0</a><br><a href='https://www.imdb.com/title/tt0999001/' target='_blank'><img class='ico_imdb' src='../images/trans.gif' title='' alt=''/> -1.0</a></td>
<td id='tm_td_size'>37.25 G</td>
<td id='tm_td_seed'><a href='video_detail.php?tid=9904338&peer=1'>2</a></td>
<td id='tm_td_dl'><a href='video_detail.php?tid=9904338&peer=1'>0</a></td>
<td id='tm_td_complete'><a href='video_detail.php?tid=9904338&snatch=1'>3</a></td>
<td id='tm_td_uploader'>4天10时<br><span>匿名</span></td>
</tr>

<tr id='tr_list' class='tm_tr_top1'>
<td id='tm_td_cat'>
<table id='table_cat'><tr id='table_cat_tr1'><td class='corner_top icon_status' id='table_cat_td1'><i class='fas fa-clone' style='margin-top: 3px;'></i></td></tr><tr id='table_cat_tr2'><td class='corner_bottom' id='table_cat_td2'>综艺</td></tr></table></td>
<td id='tm_td_cat'>
<table id='table_cat'><tr id='table_cat_tr1'><td class='corner_top' id='table_cat_td1'>Web-DL</td></tr><tr id='table_cat_tr2'><td class='corner_bottom' id='table_cat_td3'>1080</td></tr></table></td>
<td id='tm_td_info'>
<div id='tm_div_name'><a href='video_detail.php?tid=9900223'>Fixture Sunset 2020 S02 Complete 1080p NF WEB-DL H264 DDP-YingWEB</a></div>
<div id='tm_div_desc'>示例家园 第二季 全8集 | 类型:真人秀 | | 英语 / </div>
<div id='tm_div_ico' style='vertical-align: bottom; display: inline;'>
<img class='ico_top1' src='../images/trans.gif' alt='' title='' />&nbsp;
<img class='check_yes' src='../images/trans.gif' alt='Bookmarked' title='通过' />&nbsp;
<a id='bm_9900223'  href="javascript: bookmark('9900223');"><img class='add_to_bm' src='../images/trans.gif' alt='Add to bookmark' title='Add to bookmark' /></a>&nbsp;
<a href='../p_torrent/download.php?tid=9900223&passkey=FAKE_TEST_PASSKEY'><img class='download' src='../images/trans.gif' title='下载本种' alt='下载' /></a>&nbsp;
</div>
<span class='tag'>官方</span>&nbsp;
<span class='tag'>中字</span>&nbsp;
<span class='tag'>完结</span>&nbsp;
<span id='free'>(免费剩余1日23时)</span><div style='width: 100%; background: #bbbbbb; height: 5px; margin-top: 3px; border-radius: 2px;' title='下载过未在做种'></div></td>
<td id='tm_td_score'><a href='https://movie.douban.com/subject/9990002/' target='_blank'><img class='ico_douban' src='../images/trans.gif' title='' alt=''/> 7.2</a><br><a href='https://www.imdb.com/title/tt0999002/' target='_blank'><img class='ico_imdb' src='../images/trans.gif' title='' alt=''/> 6.8</a></td>
<td id='tm_td_size'>3.50 G</td>
<td id='tm_td_seed'><a href='video_detail.php?tid=9900223&peer=1'>1</a></td>
<td id='tm_td_dl'><a href='video_detail.php?tid=9900223&peer=1'>0</a></td>
<td id='tm_td_complete'><a href='video_detail.php?tid=9900223&snatch=1'>46</a></td>
<td id='tm_td_uploader'>3年6月<br><span>匿名</span></td>
</tr>

<tr id='tr_list' class='tm_tr_top1'>
<td id='tm_td_cat'>
<table id='table_cat'><tr id='table_cat_tr1'><td class='corner_top icon_status' id='table_cat_td1'><i class='fas fa-cat' style='margin-top: 3px;'></i></td></tr><tr id='table_cat_tr2'><td class='corner_bottom' id='table_cat_td2'>动画</td></tr></table></td>
<td id='tm_td_cat'>
<table id='table_cat'><tr id='table_cat_tr1'><td class='corner_top' id='table_cat_td1'>Web-DL</td></tr><tr id='table_cat_tr2'><td class='corner_bottom' id='table_cat_td3'>2160</td></tr></table></td>
<td id='tm_td_info'>
<div id='tm_div_name'><a href='video_detail.php?tid=9901723'>Fixture Island 2025 2160p WEB-DL 60fps H265 10bit DDP5.1-YingWEB</a></div>
<div id='tm_div_desc'>示例总动员 | 类型:动画 [国语|内嵌中字]</div>
<div id='tm_div_ico' style='vertical-align: bottom; display: inline;'>
<img class='ico_top1' src='../images/trans.gif' alt='' title='' />&nbsp;
<img class='check_no' src='../images/trans.gif' alt='Bookmarked' title='未审核' />&nbsp;
<a id='bm_9901723'  href="javascript: bookmark('9901723');"><img class='add_to_bm' src='../images/trans.gif' alt='Add to bookmark' title='Add to bookmark' /></a>&nbsp;
<a href='../p_torrent/download.php?tid=9901723&passkey=FAKE_TEST_PASSKEY'><img class='download' src='../images/trans.gif' title='下载本种' alt='下载' /></a>&nbsp;
</div>
<span class='tag'>官方</span>&nbsp;
<span class='tag'>中字</span>&nbsp;
<span class='tag'>国语</span>&nbsp;
<span id='free'>(免费剩余7时16分)</span></td>
<td id='tm_td_score'><a href='https://movie.douban.com/subject/9990003/' target='_blank'><img class='ico_douban' src='../images/trans.gif' title='' alt=''/> 0.0</a><br><a href='https://www.imdb.com/title/tt0999003/' target='_blank'><img class='ico_imdb' src='../images/trans.gif' title='' alt=''/> 0.0</a></td>
<td id='tm_td_size'>512.50 M</td>
<td id='tm_td_seed'><a href='video_detail.php?tid=9901723&peer=1'>1</a></td>
<td id='tm_td_dl'><a href='video_detail.php?tid=9901723&peer=1'>1</a></td>
<td id='tm_td_complete'><a href='video_detail.php?tid=9901723&snatch=1'>29</a></td>
<td id='tm_td_uploader'>1月7天<br><a href='../p_user/user_detail.php?uid=10001'><span class='uc22'>fixture_uploader</span></a></td>
</tr>

<tr id='tr_list' class='tm_tr_top0'>
<td id='tm_td_cat'>
<table id='table_cat'><tr id='table_cat_tr1'><td class='corner_top icon_status' id='table_cat_td1'><i class='fas fa-tv' style='margin-top: 3px;'></i></td></tr><tr id='table_cat_tr2'><td class='corner_bottom' id='table_cat_td2'>剧集</td></tr></table></td>
<td id='tm_td_cat'>
<table id='table_cat'><tr id='table_cat_tr1'><td class='corner_top' id='table_cat_td1'>Web-DL</td></tr><tr id='table_cat_tr2'><td class='corner_bottom' id='table_cat_td3'>1080</td></tr></table></td>
<td id='tm_td_info'>
<div id='tm_div_name'><a href='video_detail.php?tid=9960105'>示例家园.Fixture.Sunset.2020.S02.1080p.NF.WEB-DL.H264.DDP5.1-LeagueNF</a></div>
<div id='tm_div_desc'></div>
<div id='tm_div_ico' style='vertical-align: bottom; display: inline;'>
<img class='check_yes' src='../images/trans.gif' alt='Bookmarked' title='通过' />&nbsp;
<a id='bm_9960105'  href="javascript: bookmark('9960105');"><img class='add_to_bm' src='../images/trans.gif' alt='Add to bookmark' title='Add to bookmark' /></a>&nbsp;
<a href='../p_torrent/download.php?tid=9960105&passkey=FAKE_TEST_PASSKEY'><img class='download' src='../images/trans.gif' title='下载本种' alt='下载' /></a>&nbsp;
</div>
</td>
<td id='tm_td_score'></td>
<td id='tm_td_size'>10.50 G</td>
<td id='tm_td_seed'><a href='video_detail.php?tid=9960105&peer=1'>0</a></td>
<td id='tm_td_dl'><a href='video_detail.php?tid=9960105&peer=1'>0</a></td>
<td id='tm_td_complete'><a href='video_detail.php?tid=9960105&snatch=1'>12</a></td>
<td id='tm_td_uploader'>1年9月<br>--</td>
</tr>
</table><br>
<table id='table_pager' style='width: 92%;'>
<tr><td style='text-align: center;'>
<span class='pager_current'>4</span>
</td></tr>
</table>`)

// ssEmptySearchFixture 是没有结果的搜索：没有种子表，写着「没有符合条件的种子」。
var ssEmptySearchFixture = ssFixturePage("视频 : 种子列表", ssSearchForm+`<table class='table_detail width1' style='text-align: center;'>
<tr id='tr_item'><td class='corner_all'>没有符合条件的种子</td>
</tr>
</table><br>`)

// ssLoginFixture 是 Cookie 失效时跳到的登录页（/p_login/login.php?error=cookie），原样保留。
const ssLoginFixture = `<!DOCTYPE html>
<html lang='cmn-Hans-CN'>
<head>
    <title>Login</title>
    <meta name='viewport' content='width=device-width,height=device-height,initial-scale=1.0,user-scalable=yes,minimum-scale=1.0,maximum-scale=1.0' />
    <meta http-equiv='content-type' content='text/html; charset=UTF-8'>
    <meta charset='utf-8'>
    <link type='text/css' href='../p_login/login.css' rel='stylesheet'>
    <style>
    </style>
</head>
<body style='height: 100%;'>
<canvas id='canvas' style='display:block; width: 100%; height: 100%;'></canvas>
<script type='text/javascript' src='../p_login/login.js'></script>
    <div style='width:100%; border:1px none red; position:absolute;'>
    <form method='post' action='login_act.php'>
        <table id='table_login' style='width: 400px; margin: 240px auto auto auto; position: relative; border:1px none gray;'>
            <tr>
                <td style='width: 130px;'>E-mail / Name</td>
                <td style='text-align: center;'><input type='text' name='txt_email' class='input' maxlength='50'/></td>
            </tr>
            <tr>
                <td>Password</td>
                <td style='text-align: center;'><input type='password' name='txt_pwd' class='input' maxlength='20'/></td>
            </tr>
            <tr>
                <td>Verify Image</td>
                <td style='text-align: center;'><img style='background-color: transparent; color: transparent;' src='../p_login/login_image.php?action=login' alt='CAPTCHA'></td>
            </tr>
            <tr>
                <td>Verify Code</td>
                <td style='text-align: center;'><input type='text' autocomplete='off' name='txt_code' class='input' value='' maxlength='6'></td>
            </tr>
            <tr>
                <td></td>
                <td style='text-align: center;'>
                    <input id='btn_login' name='btn_login' type='submit' value='Login System' class='btn' style='margin-bottom: 16px; margin-top: 8px;'/>
                    <br>
                    <a href='../p_login/pwd_recover.php'>Reset Password</a>
                </td>
            </tr>
        </table>
    </form>
    </div>
</body>
</html>`

// ssMessageFixture 是站点的「提示信息」页（拿视频详情页打开音乐区的编号时回的），原样保留；ssMessagePage 换一句提示。
const ssMessageFixture = `<!DOCTYPE html>
<html lang='cmn-Hans-CN'>
<head>
<title>提示信息</title>
<meta http-equiv='Content-Type' content='text/html; charset=utf-8'>
<meta name='viewport' content='width=device-width,initial-scale=0.35'>
<link type='text/css' rel='stylesheet' href='../css/css_color.css'>
<link type='text/css' rel='stylesheet' href='../css/css_main.css'>
<link type='text/css' rel='stylesheet' href='../css/css_main_border.css'>
</head>

<body id='green' class='body'>
<table class='table_detail' style='width: 35%; position: absolute; top: 20%; left: 50%; transform: translate(-50%, -50%);'>
<tr id='tr_top'>
<th style='text-align: left;' class='corner_top'>
提示信息：
</th>
</tr>
<tr id='tr_item'>
<td style='text-align: left; padding: 12px;' class='corner_bottom'>
种子不存在
</td>
</tr>
</table>
</body>
</html>`

func ssMessagePage(msg string) string {
	return strings.Replace(ssMessageFixture, "\n种子不存在\n", "\n"+msg+"\n", 1)
}

// ssDetailFreeFixture 是视频区的免费种子详情：文件不多，列出了每个文件精确到字节的体积；「行为」一行有免费剩余时间。
var ssDetailFreeFixture = ssFixturePage("视频 : 种子详情", `<table class='' style='width: 96%;'>
<tr id='tr_item'>
<td class='nowrap' style='width: 340px; vertical-align: top; border-style: none;'><img alt='Cover' style='width: 320px;' src='../images/fixture_cover.jpg' onclick='Preview(this);' /><br></td>
<td style='border-style: none; vertical-align: top;'><table class='table_detail' style='width: 98%; vertical-align: top;'>
<tr id='tr_top'><th class='corner_top' colspan='2'>种子详情</th></tr>
<tr id='tr_item'>
<td class='nowrap' style='width: 115px; font-weight: bold;'>标题</td>
<td>Fixture Sunset 2020 S02 Complete 1080p NF WEB-DL H264 DDP-YingWEB</td>
</tr>
<tr id='tr_item'>
<td class='nowrap' style='width: 115px; font-weight: bold;'>副标题</td>
<td>示例家园 第二季 全8集 | 类型:真人秀 | | 英语 / </td>
</tr>
<tr id='tr_item'>
<td class='nowrap' style='width: 115px; font-weight: bold;'>种子</td>
<td><a href='../p_torrent/download.php?tid=9900223&passkey=FAKE_TEST_PASSKEY'>示例家园.Fixture.Sunset.2020.S02.1080p.NF.WEB-DL.H264.DDP-YingWEB</a></td>
</tr>
<tr id='tr_item'>
<td class='nowrap' style='font-weight: bold;'>标签</td><td><span class='tag'>官方</span>&nbsp;
<span class='tag'>中字</span>&nbsp;
<span class='tag'>完结</span>&nbsp;
</td>
</tr>
<tr id='tr_item'>
<td class='nowrap' style='width: 115px; font-weight: bold;'>分类 / 制作组</td>
<td>综艺 / YingWEB</td>
</tr>
<tr id='tr_item'>
<td class='nowrap' style='width: 115px; font-weight: bold;'>属性</td>
<td>媒介 <span class='tag'>Web-DL</span> &nbsp; &nbsp; &nbsp;编码 <span class='tag'>H264 (AVC)</span> &nbsp; &nbsp; &nbsp;音频 <span class='tag'>DD/DD+/AC3</span> &nbsp; &nbsp; &nbsp;分辨率 <span class='tag'>1080</span> &nbsp; &nbsp; &nbsp;HDR <span class='tag'>--</span> &nbsp; &nbsp; &nbsp;体积 <span class='tag'>3.50 G</span> &nbsp; &nbsp; &nbsp;</td>
</tr>
<tr id='tr_item'>
<td class='nowrap' style='font-weight: bold; vertical-align: top;'>相关资源</td><td><table class='table_inside' style='float: left;'>
<tr id='tr_top'><th class='corner1'>媒介</th><th style='text-align: center;'>编码</th><th style='text-align: center;'>音频</th><th style='text-align: center;'>分辨率</th><th style='text-align: center;'>HDR</th><th style='text-align: center;'>体积</th><th class='corner2' style='text-align: center;'>种子</th></tr>
<tr id='tr_item_min'><td>Web-DL</td><td>H264 (AVC)</td><td>DD/DD+/AC3</td><td>1080</td><td>--</td><td>3.50 G</td><td style='color: gray;'>示例家园.Fixture.Sunset.2020.S02.1080p.NF.WEB-DL.H264.DDP-YingWEB</td></tr>
<tr id='tr_item_min'><td class='corner4'>Web-DL</td><td>H264 (AVC)</td><td>DD/DD+/AC3</td><td>1080</td><td>--</td><td>10.50 G</td><td class='corner3'><a href='../p_torrent/video_detail.php?tid=9960105'>示例家园.Fixture.Sunset.2020.S02.1080p.NF.WEB-DL.H264.DDP5.1-LeagueNF</a></td></tr>
</table>
</td>
</tr>
<tr id='tr_item'>
<td class='nowrap' style='font-weight: bold;'>字幕</td><td><a href='../p_subtitles/subtitles.php?tid=9900223'>上传字幕</a></td>
</tr>
<tr id='tr_item'>
<td class='nowrap' style='width: 115px; font-weight: bold;'>行为</td>
<td><a href='../p_torrent/download.php?tid=9900223&passkey=FAKE_TEST_PASSKEY'>[下载种子]</a> &nbsp; &nbsp; [<a href='../p_report/report.php?type=torrent&id=9900223'>反馈种子问题</a>] &nbsp; &nbsp; <span id='free'>(免费剩余1日23时)</span></td>
</tr>
<tr id='tr_item'>
<td class='nowrap' style='width: 115px; font-weight: bold;'>豆瓣</td>
<td><a target='_blank' href='https://movie.douban.com/subject/9990002/'>https://movie.douban.com/subject/9990002/</a></td>
</tr>
<tr id='tr_item'>
<td class='nowrap' style='width: 115px; font-weight: bold;'>IMDB</td>
<td><a target='_blank' href='https://www.imdb.com/title/tt0999002/'>https://www.imdb.com/title/tt0999002/</a></td>
</tr>
<tr id='tr_item'>
<td class='nowrap' style='width: 115px; font-weight: bold; vertical-align: top;'>简介</td>
<td><fieldset><span>示例简介</span></fieldset></td>
</tr>
<tr id='tr_item'>
<td class='nowrap' style='font-weight: bold;'>做种情况</td><td style='text-align: left;'><span id='user_info'><img style='padding-bottom: 1px;margin: 0; display: inline-block;' src='../images/ico_up.png' alt='做种数' title='做种数'> 1&nbsp; </span>
<span id='user_info'><img style='padding-bottom: 1px;margin: 0; display: inline-block;' src='../images/ico_dl.png' title='下载数' alt='下载数'> 0&nbsp; </span>
<span id='span_peer' style='cursor: pointer;' onclick="PreviewUrl(80,'查看连接列表','../p_torrent/view_peers.php?tid=9900223');">[查看连接列表]</span></td>
</tr>
<tr id='tr_item'>
<td class='nowrap' style='font-weight: bold; vertical-align: top;'>文件(3)</td><td style='text-align: left;'><table class='table_inside' style='float: left;'>
<tr id='tr_top'><th class='corner1'>文件</th><th style='text-align: center;'>体积</th><th class='corner2' style='text-align: center;'>体积</th></tr>
<tr id='tr_item_min'><td>Fixture.Sunset.2020.S02E01.1080p.NF.WEB-DL.H264.DDP-YingWEB.mp4</td><td style='text-align: right;'>1000000000</td><td style='text-align: right;'>953.67 M</td></tr>
<tr id='tr_item_min'><td>Fixture.Sunset.2020.S02E02.1080p.NF.WEB-DL.H264.DDP-YingWEB.mp4</td><td style='text-align: right;'>600000000</td><td style='text-align: right;'>572.20 M</td></tr>
<tr id='tr_item_min'><td class='corner4'>Fixture.Sunset.2020.S02E03.1080p.NF.WEB-DL.H264.DDP-YingWEB.mp4</td><td style='text-align: right;'>2158096000</td><td class='corner3' style='text-align: right;'>2.01 G</td></tr>
</table>
</td>
</tr>
<tr id='tr_item'>
<td class='nowrap' style='font-weight: bold;'>奖励</td><td style='text-align: left;'>共获得 0 人奖励 0 魔力
<span class='forum_btn'><a onclick='return confirm("确认要奖励 300 魔力给发布者吗？");' href='../p_torrent/t_magic.php?type=reward&tid=9900223&qty=300'>奖励 300</a></span>
</td>
</tr>
</table>
<br>
</td>
</tr>
</table>`)

// ssDetailFixture 是视频区不免费的种子详情：文件多，只有「查看文件」（体积按「属性」一行），「行为」一行是「置顶和免费」的购买入口。
var ssDetailFixture = ssFixturePage("视频 : 种子详情", `<table class='' style='width: 96%;'>
<tr id='tr_item'>
<td class='nowrap' style='width: 340px; vertical-align: top; border-style: none;'><img alt='Cover' style='width: 320px;' src='../images/fixture_cover.jpg' onclick='Preview(this);' /><br></td>
<td style='border-style: none; vertical-align: top;'><table class='table_detail' style='width: 98%; vertical-align: top;'>
<tr id='tr_top'><th class='corner_top' colspan='2'>种子详情</th></tr>
<tr id='tr_item'>
<td class='nowrap' style='width: 115px; font-weight: bold;'>标题</td>
<td>Fixture Movie 1986 1080p Blu-ray AVC DTS-HD MA 2.0</td>
</tr>
<tr id='tr_item'>
<td class='nowrap' style='width: 115px; font-weight: bold;'>副标题</td>
<td>示例电影 | 类别：恐怖 【区锁已解】</td>
</tr>
<tr id='tr_item'>
<td class='nowrap' style='width: 115px; font-weight: bold;'>种子</td>
<td><a href='../p_torrent/download.php?tid=9904338&passkey=FAKE_TEST_PASSKEY'>FIXTURE_MOVIE</a></td>
</tr>
<tr id='tr_item'>
<td class='nowrap' style='font-weight: bold;'>标签</td><td><span class='tag'>英字</span>&nbsp;
<span class='tag'>英语</span>&nbsp;
</td>
</tr>
<tr id='tr_item'>
<td class='nowrap' style='width: 115px; font-weight: bold;'>分类 / 制作组</td>
<td>电影 / Other</td>
</tr>
<tr id='tr_item'>
<td class='nowrap' style='width: 115px; font-weight: bold;'>属性</td>
<td>媒介 <span class='tag'>BD ISO</span> &nbsp; &nbsp; &nbsp;编码 <span class='tag'>H264 (AVC)</span> &nbsp; &nbsp; &nbsp;音频 <span class='tag'>DTS-HD MA</span> &nbsp; &nbsp; &nbsp;分辨率 <span class='tag'>1080</span> &nbsp; &nbsp; &nbsp;HDR <span class='tag'>--</span> &nbsp; &nbsp; &nbsp;体积 <span class='tag'>37.25 G</span> &nbsp; &nbsp; &nbsp;</td>
</tr>
<tr id='tr_item'>
<td class='nowrap' style='font-weight: bold; vertical-align: top;'>相关资源</td><td>--</td>
</tr>
<tr id='tr_item'>
<td class='nowrap' style='width: 115px; font-weight: bold;'>行为</td>
<td><a href='../p_torrent/download.php?tid=9904338&passkey=FAKE_TEST_PASSKEY'>[下载种子]</a> &nbsp; &nbsp; [<a href='../p_report/report.php?type=torrent&id=9904338'>反馈种子问题</a>] &nbsp; &nbsp; [<a href='t_top.php?tid=9904338'>置顶和免费</a>]</td>
</tr>
<tr id='tr_item'>
<td class='nowrap' style='width: 115px; font-weight: bold;'>豆瓣</td>
<td><a target='_blank' href='https://movie.douban.com/subject/9990001/'>https://movie.douban.com/subject/9990001/</a></td>
</tr>
<tr id='tr_item'>
<td class='nowrap' style='width: 115px; font-weight: bold;'>IMDB</td>
<td><a target='_blank' href='https://www.imdb.com/title/tt0999001/'>https://www.imdb.com/title/tt0999001/</a></td>
</tr>
<tr id='tr_item'>
<td class='nowrap' style='font-weight: bold;'>做种情况</td><td style='text-align: left;'><span id='user_info'><img style='padding-bottom: 1px;margin: 0; display: inline-block;' src='../images/ico_up.png' alt='做种数' title='做种数'> 2&nbsp; </span>
<span id='user_info'><img style='padding-bottom: 1px;margin: 0; display: inline-block;' src='../images/ico_dl.png' title='下载数' alt='下载数'> 0&nbsp; </span>
<span id='span_peer' style='cursor: pointer;' onclick="PreviewUrl(80,'查看连接列表','../p_torrent/view_peers.php?tid=9904338');">[查看连接列表]</span></td>
</tr>
<tr id='tr_item'>
<td class='nowrap' style='font-weight: bold; vertical-align: top;'>文件(95)</td><td style='text-align: left;'><span style='cursor: pointer;' onclick="PreviewUrl(80,'种子文件','../p_torrent/view_files.php?tid=9904338');">[查看文件]</span></td>
</tr>
</table>
<br>
</td>
</tr>
</table>`)

// ssMusicDetailFixture 是音乐区的种子详情（/p_music/music_detail.php）：种子标题在「种子」一行，「标题」是艺术家 / 专辑 / … / 年份，
// 没有「属性」一行；整个音乐区免费到 2027-01-01，剩余时间写成「1月1日」。
var ssMusicDetailFixture = ssFixturePage("音乐 : 种子详情", `<table class='' style='width: 96%;'>
<tr id='tr_item'>
<td class='nowrap' style='width: 340px; vertical-align: top; border-style: none;'><img alt='Cover' style='width: 320px;' src='../images/fixture_cover.jpg' onclick='Preview(this);' /><br></td>
<td style='border-style: none; vertical-align: top;'><table class='table_detail' style='width: 98%; vertical-align: top;'>
<tr id='tr_top'><th class='corner_top' colspan='2'>种子详情</th></tr>
<tr id='tr_item'>
<td class='nowrap' style='width: 115px; font-weight: bold;'>种子</td>
<td><a href='../p_torrent/download.php?tid=9370001&passkey=FAKE_TEST_PASSKEY'>Fixture Artist - Fixture Album (2003) [FLAC]</a></td>
</tr>
<tr id='tr_item'>
<td class='nowrap' style='font-weight: bold;'>标签</td><td></td>
</tr>
<tr id='tr_item'>
<td class='nowrap' style='width: 115px; font-weight: bold;'>标题</td>
<td>Fixture Artist  / Fixture Album / -- / 2003 / 0</td>
</tr>
<tr id='tr_item'>
<td class='nowrap' style='width: 115px; font-weight: bold;'>格式</td>
<td>-- / -- / --</td>
</tr>
<tr id='tr_item'>
<td class='nowrap' style='font-weight: bold; vertical-align: top;'>相关资源</td><td>--</td>
</tr>
<tr id='tr_item'>
<td class='nowrap' style='width: 115px; font-weight: bold;'>行为</td>
<td><a href='../p_torrent/download.php?tid=9370001&passkey=FAKE_TEST_PASSKEY'>[下载种子]</a> &nbsp; &nbsp; [<a href='../p_report/report.php?type=music&id=9370001'>反馈种子问题</a>] &nbsp; &nbsp; <span id='free'>(免费剩余1月1日)</span></td>
</tr>
<tr id='tr_item'>
<td class='nowrap' style='font-weight: bold;'>做种情况</td><td style='text-align: left;'><span id='user_info'><img style='padding-bottom: 1px;margin: 0; display: inline-block;' src='../images/ico_up.png' alt='做种数' title='做种数'> 9&nbsp; </span>
<span id='user_info'><img style='padding-bottom: 1px;margin: 0; display: inline-block;' src='../images/ico_dl.png' title='下载数' alt='下载数'> 0&nbsp; </span>
<span id='span_peer' style='cursor: pointer;' onclick="PreviewUrl(80,'查看连接列表','../p_torrent/view_peers.php?tid=9370001');">[查看连接列表]</span></td>
</tr>
<tr id='tr_item'>
<td class='nowrap' style='width: 115px; font-weight: bold; vertical-align: top;'>简介</td>
<td></td>
</tr>
<tr id='tr_item'>
<td class='nowrap' style='font-weight: bold; vertical-align: top;'>文件(2)</td><td style='text-align: left;'><table class='table_inside' style='float: left;'>
<tr id='tr_top'><th class='corner1'>文件</th><th style='text-align: center;'>体积</th><th class='corner2' style='text-align: center;'>体积</th></tr>
<tr id='tr_item_min'><td>Fixture Track 1 - Fixture Artist.flac</td><td style='text-align: right;'>6291456</td><td style='text-align: right;'>6.00 M</td></tr>
<tr id='tr_item_min'><td class='corner4'>Fixture Track 2 - Fixture Artist.flac</td><td style='text-align: right;'>31457280</td><td class='corner3' style='text-align: right;'>30.00 M</td></tr>
</table>
</td>
</tr>
</table>
<br>
</td>
</tr>
</table>`)

// ssBonusFixture 是魔力页「时魔和保种积分」：视频区按官种、无改动原盘、其他分开统计做种个数与体积，音乐区只统计个数；
// 这个账号音乐区没有做种（「做种人数-音乐」是 0）。
var ssBonusFixture = ssFixturePage("魔力 : 时魔", ssBonusBody("0", "0", "0.0"))

func ssBonusBody(musicCount, musicValid, musicScore string) string {
	return `<table class='table_detail' style='text-align: center;'>
<tr id='tr_top'><th class='corner_top'>魔力</th>
</tr>
<tr id='tr_item'><td class='corner_bottom'>
<span class='not_link'>时魔和保种积分</span>
 | <a href='bonus_spend.php'>兑换上传</a>
 | <a href='bonus_give.php'>赠送</a>
 | <a href='bonus_log.php'>魔力日志</a>
</td></tr>
</table><br>
<table class='table_detail' style='text-align: left;'>
<tr id='tr_top'><th class='corner1'>项目</th>
<th>说明</th>
<th style='text-align: right;'>数量/体积</th>
<th style='text-align: right;'>有效数量/体积</th>
<th class='corner2' style='text-align: right;'>分数</th>
</tr>
<tr id='tr_list'>
<td>做种人数-视频官种</td>
<td>做种人数少于或等于5人的官方视频种子，每个1积分，上限200积分。</td>
<td style='text-align: right;'>5</td>
<td style='text-align: right;'>2</td>
<td style='text-align: right;'>2.0</td>
</tr>
<tr id='tr_list'>
<td>做种人数-视频无改动原盘</td>
<td>做种人数少于或等于5人的视频无改动原盘种子，每个1积分，上限200积分。</td>
<td style='text-align: right;'>1</td>
<td style='text-align: right;'>1</td>
<td style='text-align: right;'>1.0</td>
</tr>
<tr id='tr_list'>
<td>做种人数-视频其他</td>
<td>做种人数少于或等于5人的其他视频种子，每个0.5积分，上限100积分。</td>
<td style='text-align: right;'>36</td>
<td style='text-align: right;'>3</td>
<td style='text-align: right;'>1.5</td>
</tr>
<tr id='tr_list'>
<td>做种人数-音乐</td>
<td>做种人数少于10人的音乐种子，每个0.1积分，无上限。</td>
<td style='text-align: right;'>` + musicCount + `</td>
<td style='text-align: right;'>` + musicValid + `</td>
<td style='text-align: right;'>` + musicScore + `</td>
</tr>
<tr id='tr_list'>
<td>体积-官种</td>
<td>公式=SUM(每个种子字节数 / 1073741824 / 做种人数 * 0.6)</td>
<td style='text-align: right;'>120.00 G</td>
<td style='text-align: right;'>40.00 G</td>
<td style='text-align: right;'>1.2</td>
</tr>
<tr id='tr_list'>
<td>体积-无改动原盘</td>
<td>公式=SUM(每个种子字节数 / 1073741824 / 做种人数 * 0.3)</td>
<td style='text-align: right;'>45.50 G</td>
<td style='text-align: right;'>45.50 G</td>
<td style='text-align: right;'>0.4</td>
</tr>
<tr id='tr_list'>
<td>体积-其他</td>
<td>公式=SUM(每个种子字节数 / 1073741824 / 做种人数 * 0.1)</td>
<td style='text-align: right;'>90.25 G</td>
<td style='text-align: right;'>10.00 G</td>
<td style='text-align: right;'>0.4</td>
</tr>
<tr id='tr_list'>
<td>合计时魔/保种积分</td>
<td></td>
<td style='text-align: right;'></td>
<td style='text-align: right;'></td>
<td style='text-align: right;'>6.5</td>
</tr>
<tr id='tr_list'>
<td>合计体积</td>
<td></td>
<td style='text-align: right;'>255.75 G</td>
<td style='text-align: right;'>95.50 G</td>
<td style='text-align: right;'>--</td>
</tr>
<tr id='tr_item'>
<td class='corner4'></td>
<td>注意：<br>1. 公式中的 1073741824 为每G字节数。<br>2. 已连续做种超过3小时的种子，才会计算积分。<br>3. 统计数据每6分钟更新一次。</td>
<td></td>
<td></td>
<td class='corner3' style='text-align: left;'></td>
</tr>
</table><br>`
}

// ssUserDetailFixture 是自己的用户详情页（/p_user/user_detail.php?uid=12345）。邮箱在真实页面上是 Cloudflare 编码过的
// 链接，这里只留「[email protected]」。「BT客户端」一行整行是虚构的：IP 用文档地址（192.0.2.10、2001:db8::10），
// 客户端 ExampleClient/1.0、端口 54321 与连接数都是编的。
var ssUserDetailFixture = ssFixturePage("用户详情", `<table class='table_detail' style='text-align: left;'>
<tr id='tr_top'>
<th class='corner_top' colspan='2'>用户详情 - fixture_user</th>
</tr>
<tr id='tr_item'>
<td class='nowrap' style='width: 115px; font-weight: bold;'>用户ID</td>
<td>12345</td>
</tr>
<tr id='tr_item'>
<td class='nowrap' style='width: 115px; font-weight: bold;'>用户名称</td>
<td><a href='../p_user/user_detail.php?uid=12345'><span class='uc3'>fixture_user</span></a></td>
</tr>
<tr id='tr_item'>
<td class='nowrap' style='width: 115px; font-weight: bold;'>用户等级</td>
<td><img style='margin: 6px 0 3px 0;' src='../images/class/class3.gif' alt='class3'></td>
</tr>
<tr id='tr_item'>
<td class='nowrap' style='width: 115px; font-weight: bold;'>Email</td>
<td>[email&#160;protected]</td>
</tr>
<tr id='tr_item'>
<td class='nowrap' style='width: 115px; font-weight: bold;'>邀请人</td>
<td></td>
</tr>
<tr id='tr_item'>
<td class='nowrap' style='width: 115px; font-weight: bold;'>邀请名额</td>
<td>2</td>
</tr>
<tr id='tr_item'>
<td class='nowrap' style='width: 115px; font-weight: bold;'>加入日期</td>
<td>2024-05-06 07:08:09</td>
</tr>
<tr id='tr_item'>
<td class='nowrap' style='width: 115px; font-weight: bold;'>最近访问</td>
<td>2026-11-29 22:33:44</td>
</tr>
<tr id='tr_item'>
<td class='nowrap' style='width: 115px; font-weight: bold;'>魔力</td>
<td>12,345.6</td>
</tr>
<tr id='tr_item'>
<td class='nowrap' style='width: 115px; font-weight: bold;'>保种积分</td>
<td>6,543.2</td>
</tr>
<tr id='tr_item'>
<td class='nowrap' style='width: 115px; font-weight: bold;'>统计更新于</td>
<td>2026-11-29 23:15:00</td>
</tr>
<tr id='tr_item'>
<td class='nowrap' style='width: 115px; font-weight: bold;'>BT客户端</td>
<td><table class='table_inside' style='float: left;'>
<tr id='tr_top'><th class='corner1'>IPV4</th><th>IPV6</th><th>Client</th><th>Port</th><th style='text-align: right;' class='corner2'>连接数</th></tr>
<tr><td>192.0.2.10</td><td>2001:db8::10</td><td>ExampleClient/1.0</td><td>54321</td><td style='text-align: right;'>42</td></tr>
</table>
</td>
</tr>
<tr id='tr_item'>
<td class='nowrap' style='width: 115px; font-weight: bold;'>传输</td>
<td><table class='table_inside' style='text-align: center; float: left;'>
<tr id='tr_top'><th class='corner1'>出种上传</th><th>保种上传</th><th>下载</th><th>分享率</th><th>实际上传</th><th>实际下载</th><th class='corner2'>实际分享率</th></tr>
<tr id='tr_item_min'><td class='corner4'>300.00 G</td><td>212.00 G</td><td>128.00 G</td><td>4.00</td><td>512.00 G</td><td>640.00 G</td><td class='corner3'>0.80</td></tr>
</table>
</td>
</tr>
<tr id='tr_item'>
<td class='nowrap' style='width: 115px; font-weight: bold;'>种子评论</td>
<td>5</td>
</tr>
<tr id='tr_item'>
<td class='nowrap' style='font-weight: bold;'>种子列表</td>
<td>
<a href='../p_torrent/torrent_user.php?pop=4&uid=12345'>[未完成]</a> &nbsp;
<a href='../p_torrent/torrent_user.php?pop=8&uid=12345'>[正在做种]</a> &nbsp;
<a href='../p_torrent/torrent_user.php?pop=9&uid=12345'>[正在下载]</a> &nbsp;
</td>
</tr>
</table><br>`)

// ssFakeTorrent 是一份最小的种子文件（bencode 字典，带 info）。
const ssFakeTorrent = "d8:announce22:https://example.invalid4:infod6:lengthi1e4:name4:fake12:piece lengthi16384e6:pieces20:aaaaaaaaaaaaaaaaaaaaee"

// --- Helpers ---

type ssRecorded struct {
	path, query, cookie string
}

// ssServer 按路径回页面，记下每个请求的路径、查询串与 Cookie；没写的路径回 404。
func ssServer(t *testing.T, pages map[string]http.HandlerFunc) (*httptest.Server, func() []ssRecorded) {
	t.Helper()
	var mu sync.Mutex
	var got []ssRecorded
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		got = append(got, ssRecorded{path: r.URL.Path, query: r.URL.RawQuery, cookie: r.Header.Get("Cookie")})
		mu.Unlock()
		if h, ok := pages[r.URL.Path]; ok {
			h(w, r)
			return
		}
		w.WriteHeader(http.StatusNotFound)
	}))
	t.Cleanup(srv.Close)
	return srv, func() []ssRecorded {
		mu.Lock()
		defer mu.Unlock()
		return append([]ssRecorded(nil), got...)
	}
}

func ssPage(t *testing.T, name, html string) http.HandlerFunc {
	t.Helper()
	RequireNoSecrets(t, name, html)
	return func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=UTF-8")
		_, _ = w.Write([]byte(html))
	}
}

// ssByTID 按 tid 回不同的页面（同一个详情页地址打开不同的种子）；没写的编号回「种子不存在」。
func ssByTID(t *testing.T, pages map[string]string) http.HandlerFunc {
	t.Helper()
	for id, html := range pages {
		RequireNoSecrets(t, "starspace_detail_"+id, html)
	}
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=UTF-8")
		if html, ok := pages[r.URL.Query().Get("tid")]; ok {
			_, _ = w.Write([]byte(html))
			return
		}
		_, _ = w.Write([]byte(ssMessageFixture))
	}
}

func ssStatus(code int, body string) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(code)
		_, _ = w.Write([]byte(body))
	}
}

func ssTorrentFile(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "application/x-bittorrent")
	_, _ = w.Write([]byte(ssFakeTorrent))
}

// newSSTestDriver 直接建驱动（固定「现在」），包上 BaseSite 走和生产一样的限速与重试。
func newSSTestDriver(baseURL string) (*ssDriver, v2.Site) {
	d := newSSDriver(ssDriverConfig{BaseURL: baseURL, Cookie: ssFixtureCookie, SiteID: "starspace", Now: func() time.Time { return ssFixtureNow }})
	return d, v2.NewBaseSite(d, v2.BaseSiteConfig{ID: "starspace", Name: "Star-space", Kind: v2.SiteFireFly, RateLimit: 100, RateBurst: 100})
}

// newSSFactorySite 用站点定义的 CreateDriver 建站点（生产的工厂与凭据入口）。
func newSSFactorySite(t *testing.T, baseURL string) v2.Site {
	t.Helper()
	opts, err := json.Marshal(v2.FireFlyOptions{Cookie: ssFixtureCookie})
	require.NoError(t, err)
	site, err := StarSpaceDefinition.CreateDriver(v2.SiteConfig{
		ID: "starspace", Name: "Star-space", BaseURL: baseURL, Options: opts, RateLimit: 100, RateBurst: 100,
	}, zap.NewNop())
	require.NoError(t, err)
	return site
}

func ssNoPageDelay(t *testing.T) {
	t.Helper()
	old := starSpacePageDelay
	starSpacePageDelay = 0
	t.Cleanup(func() { starSpacePageDelay = old })
}

// --- Suite: Search ---

func testStarSpaceSearch(t *testing.T) {
	srv, requests := ssServer(t, map[string]http.HandlerFunc{
		"/p_torrent/video_list_t.php": ssPage(t, "starspace_search", ssSearchFixture),
	})
	_, site := newSSTestDriver(srv.URL)

	items, err := site.Search(context.Background(), v2.SearchQuery{Keyword: " fixture ", FreeOnly: true, Category: "tv", Page: 2})
	require.NoError(t, err)
	require.Len(t, items, 4)

	reqs := requests()
	require.Len(t, reqs, 1)
	assert.Equal(t, "/p_torrent/video_list_t.php", reqs[0].path)
	q, err := url.ParseQuery(reqs[0].query)
	require.NoError(t, err)
	assert.Equal(t, "fixture", q.Get("search"))
	assert.Equal(t, "name", q.Get("area"), "搜标题与副标题")
	assert.Equal(t, "2", q.Get("tag_free"), "免费勾选框的值是 2")
	assert.Equal(t, "tv", q.Get("cat"))
	assert.Equal(t, "2", q.Get("page"), "页码从 1 起，第 2 页写 page=2")
	assert.Equal(t, ssFixtureCookie, reqs[0].cookie)

	normal := items[0]
	assert.Equal(t, "9904338", normal.ID)
	assert.Equal(t, "Fixture Movie 1986 1080p Blu-ray AVC DTS-HD MA 2.0", normal.Title)
	assert.Equal(t, "示例电影 | 类别：恐怖 【区锁已解】", normal.Subtitle)
	assert.Equal(t, srv.URL+"/p_torrent/video_detail.php?tid=9904338", normal.URL)
	assert.Equal(t, "/api/site/starspace/torrent/9904338/download", normal.DownloadURL, "下载链接带着 passkey，不放进搜索结果")
	assert.Equal(t, int64(149)<<28, normal.SizeBytes, "37.25 G 按 1024 进位")
	assert.Equal(t, 2, normal.Seeders)
	assert.Equal(t, 0, normal.Leechers)
	assert.Equal(t, 3, normal.Snatched)
	assert.Equal(t, ssFixtureNow.Add(-(4*24+10)*time.Hour).Unix(), normal.UploadedAt, "4天10时以前")
	assert.Equal(t, "电影", normal.Category)
	assert.Equal(t, []string{"英字", "英语"}, normal.Tags)
	assert.Equal(t, "tt0999001", normal.IMDbID)
	assert.Equal(t, "9990001", normal.DoubanID)
	assert.Equal(t, v2.DiscountNone, normal.DiscountLevel)
	assert.True(t, normal.DiscountEndTime.IsZero())
	assert.False(t, normal.HasHR, "站点没有 H&R")
	assert.Equal(t, "starspace", normal.SourceSite)

	pinned := items[1]
	assert.Equal(t, "9900223", pinned.ID)
	assert.Equal(t, v2.DiscountFree, pinned.DiscountLevel)
	assert.Equal(t, ssFixtureNow.Add(47*time.Hour).Unix(), pinned.DiscountEndTime.Unix(), "免费剩余1日23时")
	assert.Equal(t, v2.FreeUntil, pinned.Promotion(ssFixtureNow).Validity)
	assert.Empty(t, pinned.DiscountErr)
	assert.Equal(t, int64(7)<<29, pinned.SizeBytes, "3.50 G")
	assert.Equal(t, 46, pinned.Snatched)
	assert.Equal(t, ssFixtureNow.Add(-(3*365+6*30)*24*time.Hour).Unix(), pinned.UploadedAt, "3年6月：年按 365 天、月按 30 天")
	assert.Equal(t, "综艺", pinned.Category)
	assert.Equal(t, []string{"官方", "中字", "完结"}, pinned.Tags)
	assert.False(t, pinned.HasHR)

	minutes := items[2]
	assert.Equal(t, "9901723", minutes.ID)
	assert.Equal(t, v2.DiscountFree, minutes.DiscountLevel)
	assert.Equal(t, ssFixtureNow.Add(7*time.Hour+16*time.Minute).Unix(), minutes.DiscountEndTime.Unix(), "免费剩余7时16分")
	assert.Equal(t, int64(1025)<<19, minutes.SizeBytes, "512.50 M")
	assert.Equal(t, 1, minutes.Leechers)
	assert.Equal(t, ssFixtureNow.Add(-37*24*time.Hour).Unix(), minutes.UploadedAt, "1月7天；发布者是用户链接也不影响")
	assert.Equal(t, "动画", minutes.Category)

	plain := items[3]
	assert.Equal(t, "9960105", plain.ID)
	assert.Empty(t, plain.Subtitle)
	assert.Empty(t, plain.Tags)
	assert.Empty(t, plain.IMDbID)
	assert.Empty(t, plain.DoubanID)
	assert.Equal(t, int64(21)<<29, plain.SizeBytes, "10.50 G")
	assert.Equal(t, ssFixtureNow.Add(-(365+9*30)*24*time.Hour).Unix(), plain.UploadedAt, "1年9月，发布者写「--」")
	assert.Equal(t, v2.DiscountNone, plain.DiscountLevel)
	assert.Equal(t, "剧集", plain.Category)

	t.Run("EmptyResult", func(t *testing.T) {
		srv, _ := ssServer(t, map[string]http.HandlerFunc{
			"/p_torrent/video_list_t.php": ssPage(t, "starspace_search_empty", ssEmptySearchFixture),
		})
		_, site := newSSTestDriver(srv.URL)
		items, err := site.Search(context.Background(), v2.SearchQuery{Keyword: "zzzznotexist"})
		require.NoError(t, err)
		assert.Empty(t, items)
	})

	t.Run("LoginPage", func(t *testing.T) {
		srv, _ := ssServer(t, map[string]http.HandlerFunc{
			"/p_torrent/video_list_t.php": ssPage(t, "starspace_login", ssLoginFixture),
		})
		_, site := newSSTestDriver(srv.URL)
		_, err := site.Search(context.Background(), v2.SearchQuery{Keyword: "x"})
		require.Error(t, err)
		assert.ErrorIs(t, err, v2.ErrSessionExpired)
		assert.Contains(t, err.Error(), "Login")
	})

	t.Run("LoginRedirect", func(t *testing.T) {
		// 站点把 Cookie 失效的请求跳到 /p_login/login.php?error=cookie：跟着跳过去，照样认成登录页
		srv, _ := ssServer(t, map[string]http.HandlerFunc{
			"/p_torrent/video_list_t.php": func(w http.ResponseWriter, r *http.Request) {
				http.Redirect(w, r, "/p_login/login.php?error=cookie", http.StatusFound)
			},
			"/p_login/login.php": ssPage(t, "starspace_login", ssLoginFixture),
		})
		_, site := newSSTestDriver(srv.URL)
		_, err := site.Search(context.Background(), v2.SearchQuery{Keyword: "x"})
		assert.ErrorIs(t, err, v2.ErrSessionExpired)
	})

	t.Run("CloudflareChallenge", func(t *testing.T) {
		srv, _ := ssServer(t, map[string]http.HandlerFunc{
			"/p_torrent/video_list_t.php": func(w http.ResponseWriter, _ *http.Request) {
				w.Header().Set("Cf-Mitigated", "challenge")
				w.WriteHeader(http.StatusForbidden)
				_, _ = w.Write([]byte(`<html><head><title>Just a moment...</title></head><body><script src="/cdn-cgi/challenge-platform/h/b/orchestrate/chl_page/v1"></script></body></html>`))
			},
		})
		_, site := newSSTestDriver(srv.URL)
		_, err := site.Search(context.Background(), v2.SearchQuery{Keyword: "x"})
		require.Error(t, err)
		assert.ErrorIs(t, err, v2.ErrCloudflareChallenge)
		assert.NotErrorIs(t, err, v2.ErrInvalidCredentials, "质询不是凭证无效")
	})

	t.Run("Forbidden", func(t *testing.T) {
		srv, _ := ssServer(t, map[string]http.HandlerFunc{
			"/p_torrent/video_list_t.php": ssStatus(http.StatusForbidden, "forbidden"),
		})
		_, site := newSSTestDriver(srv.URL)
		_, err := site.Search(context.Background(), v2.SearchQuery{Keyword: "x"})
		assert.ErrorIs(t, err, v2.ErrInvalidCredentials)
	})

	t.Run("RateLimited", func(t *testing.T) {
		srv, _ := ssServer(t, map[string]http.HandlerFunc{
			"/p_torrent/video_list_t.php": ssStatus(http.StatusTooManyRequests, "slow down"),
		})
		_, site := newSSTestDriver(srv.URL)
		_, err := site.Search(context.Background(), v2.SearchQuery{Keyword: "x"})
		assert.ErrorIs(t, err, v2.ErrRateLimited)
	})

	t.Run("NotTorrentList", func(t *testing.T) {
		// 登录着、却不是种子列表（站点改了页面、被跳到别的页）：不能当成没有结果
		srv, _ := ssServer(t, map[string]http.HandlerFunc{
			"/p_torrent/video_list_t.php": ssPage(t, "starspace_bonus", ssBonusFixture),
		})
		_, site := newSSTestDriver(srv.URL)
		_, err := site.Search(context.Background(), v2.SearchQuery{Keyword: "x"})
		assert.ErrorIs(t, err, v2.ErrUnexpectedPage)
	})

	t.Run("MessagePage", func(t *testing.T) {
		srv, _ := ssServer(t, map[string]http.HandlerFunc{
			// 提示的话是为这条分支编的；真实的提示页结构见 ssMessageFixture
			"/p_torrent/video_list_t.php": ssPage(t, "starspace_message", ssMessagePage("示例提示：暂时不能浏览")),
		})
		_, site := newSSTestDriver(srv.URL)
		_, err := site.Search(context.Background(), v2.SearchQuery{Keyword: "x"})
		assert.ErrorIs(t, err, v2.ErrUnexpectedPage)
		assert.Contains(t, err.Error(), "示例提示：暂时不能浏览")
	})

	t.Run("RowsNotRecognised", func(t *testing.T) {
		broken := strings.ReplaceAll(ssSearchFixture, `<a href='video_detail.php?tid=99`, `<a href='video_gone.php?x=99`)
		srv, _ := ssServer(t, map[string]http.HandlerFunc{
			"/p_torrent/video_list_t.php": ssPage(t, "starspace_search_broken", broken),
		})
		_, site := newSSTestDriver(srv.URL)
		_, err := site.Search(context.Background(), v2.SearchQuery{Keyword: "x"})
		assert.ErrorIs(t, err, v2.ErrParseError)
	})

	t.Run("PrepareSearch", func(t *testing.T) {
		d, _ := newSSTestDriver("https://star-space.net/")
		req, err := d.PrepareSearch(v2.SearchQuery{Category: "bogus, MO ,tv", Page: 1})
		require.NoError(t, err)
		assert.Equal(t, "/p_torrent/video_list_t.php", req.Path)
		assert.Equal(t, url.Values{"cat": {"mo"}}, req.Params, "站点只认一个分类，取第一个认得的；第 1 页不写 page，没写关键词不写 search 与 area")

		long := strings.Repeat("长", 20) + strings.Repeat("a", 20)
		req, err = d.PrepareSearch(v2.SearchQuery{Keyword: long})
		require.NoError(t, err)
		assert.Equal(t, strings.Repeat("长", 20)+strings.Repeat("a", 12), req.Params.Get("search"), "输入框最多 32 个字，按字截断")
	})
}

// --- Suite: Detail ---

func testStarSpaceDetail(t *testing.T) {
	ssNoPageDelay(t)
	srv, requests := ssServer(t, map[string]http.HandlerFunc{
		"/p_torrent/video_detail.php": ssByTID(t, map[string]string{"9900223": ssDetailFreeFixture, "9904338": ssDetailFixture}),
		"/p_music/music_detail.php":   ssByTID(t, map[string]string{"9370001": ssMusicDetailFixture}),
	})
	d, site := newSSTestDriver(srv.URL)
	provider, ok := site.(v2.DetailFetcherProvider)
	require.True(t, ok)
	fetcher := provider.GetDetailFetcher()
	require.NotNil(t, fetcher, "RSS 取详情要用到 TorrentDetailFetcher")

	item, err := fetcher.GetTorrentDetail(context.Background(), "", "https://star-space.net/p_torrent/download.php?tid=9900223&passkey=FAKE_TEST_PASSKEY", "")
	require.NoError(t, err)
	require.NotNil(t, item)
	assert.Equal(t, "9900223", item.ID)
	assert.Equal(t, "Fixture Sunset 2020 S02 Complete 1080p NF WEB-DL H264 DDP-YingWEB", item.Title)
	assert.Equal(t, "示例家园 第二季 全8集 | 类型:真人秀 | | 英语 /", item.Subtitle)
	assert.Equal(t, int64(1000000000+600000000+2158096000), item.SizeBytes, "按文件列表的字节数加总，不用四舍五入过的 3.50 G")
	assert.Equal(t, 1, item.Seeders)
	assert.Equal(t, 0, item.Leechers)
	assert.Zero(t, item.UploadedAt, "详情页上没有发布时间")
	assert.Equal(t, v2.DiscountFree, item.DiscountLevel)
	assert.Equal(t, ssFixtureNow.Add(47*time.Hour).Unix(), item.DiscountEndTime.Unix())
	assert.Equal(t, v2.FreeUntil, item.Promotion(ssFixtureNow).Validity)
	assert.False(t, item.HasHR)
	assert.Equal(t, "综艺", item.Category, "「分类 / 制作组」取前半")
	assert.Equal(t, []string{"官方", "中字", "完结"}, item.Tags)
	assert.Equal(t, "tt0999002", item.IMDbID)
	assert.Equal(t, "9990002", item.DoubanID)
	assert.Equal(t, srv.URL+"/p_torrent/video_detail.php?tid=9900223", item.URL)
	assert.Equal(t, "/api/site/starspace/torrent/9900223/download", item.DownloadURL)
	assert.Equal(t, "starspace", item.SourceSite)
	assert.Equal(t, ssFixtureNow.UTC(), item.FetchedAt)

	// 不免费、文件多（只有「查看文件」）：体积按「属性」一行
	plain, err := d.GetTorrentDetail(context.Background(), "9904338", "", "")
	require.NoError(t, err)
	assert.Equal(t, "Fixture Movie 1986 1080p Blu-ray AVC DTS-HD MA 2.0", plain.Title)
	assert.Equal(t, v2.DiscountNone, plain.DiscountLevel, "「置顶和免费」只是购买入口")
	assert.True(t, plain.DiscountEndTime.IsZero())
	assert.Equal(t, int64(149)<<28, plain.SizeBytes, "37.25 G")
	assert.Equal(t, 2, plain.Seeders)
	assert.Equal(t, "电影", plain.Category)
	assert.Equal(t, "tt0999001", plain.IMDbID)

	// RSS 链接、详情页地址、推送前重新验证拼的 details.php?id= 都认得出编号
	for _, link := range []string{
		"https://star-space.net/p_torrent/download.php?tid=9904338&passkey=FAKE_TEST_PASSKEY",
		"video_detail.php?tid=9904338",
		"https://star-space.net/p_torrent/video_detail.php?tid=9904338&peer=1",
		"details.php?id=9904338",
	} {
		got, err := d.GetTorrentDetail(context.Background(), "", link, "")
		require.NoError(t, err, link)
		assert.Equal(t, "9904338", got.ID, link)
	}
	for _, r := range requests() {
		assert.Equal(t, ssFixtureCookie, r.cookie)
		assert.NotEqual(t, "/p_torrent/download.php", r.path, "取详情不下载种子")
	}

	t.Run("Music", func(t *testing.T) {
		srv, reqs := ssServer(t, map[string]http.HandlerFunc{
			"/p_torrent/video_detail.php": ssByTID(t, nil),
			"/p_music/music_detail.php":   ssByTID(t, map[string]string{"9370001": ssMusicDetailFixture}),
		})
		md, _ := newSSTestDriver(srv.URL)

		// 链接是音乐区的详情页：直接打开音乐区
		music, err := md.GetTorrentDetail(context.Background(), "", srv.URL+"/p_music/music_detail.php?tid=9370001", "")
		require.NoError(t, err)
		require.Len(t, reqs(), 1)
		assert.Equal(t, "/p_music/music_detail.php", reqs()[0].path)
		assert.Equal(t, "9370001", music.ID)
		assert.Equal(t, "Fixture Artist - Fixture Album (2003) [FLAC]", music.Title, "种子标题在「种子」一行")
		assert.Empty(t, music.Subtitle)
		assert.Equal(t, "音乐", music.Category)
		assert.Equal(t, int64(6291456+31457280), music.SizeBytes)
		assert.Equal(t, 9, music.Seeders)
		assert.Equal(t, v2.DiscountFree, music.DiscountLevel)
		assert.Equal(t, ssFixtureNow.Add(31*24*time.Hour).Unix(), music.DiscountEndTime.Unix(), "免费剩余1月1日：月按 30 天")
		assert.Equal(t, srv.URL+"/p_music/music_detail.php?tid=9370001", music.URL)

		// 只有编号：先看视频区，站点说「种子不存在」再看音乐区
		again, err := md.GetTorrentDetail(context.Background(), "9370001", "", "")
		require.NoError(t, err)
		assert.Equal(t, "Fixture Artist - Fixture Album (2003) [FLAC]", again.Title)
		all := reqs()
		require.Len(t, all, 3)
		assert.Equal(t, "/p_torrent/video_detail.php", all[1].path)
		assert.Equal(t, "tid=9370001", all[1].query)
		assert.Equal(t, "/p_music/music_detail.php", all[2].path)
	})

	t.Run("NotFound", func(t *testing.T) {
		before := len(requests())
		_, err := d.GetTorrentDetail(context.Background(), "9900099", "", "")
		require.Error(t, err)
		assert.ErrorIs(t, err, v2.ErrTorrentNotFound)
		assert.ErrorIs(t, err, v2.ErrTorrentDetailUnavailable)
		assert.Len(t, requests(), before+2, "视频区与音乐区各看一次")
	})

	t.Run("OtherMessage", func(t *testing.T) {
		// 别的「提示信息」（提示的话是为这条分支编的）：不当成种子不存在，原样报出来
		srv, _ := ssServer(t, map[string]http.HandlerFunc{
			"/p_torrent/video_detail.php": ssByTID(t, nil),
			"/p_music/music_detail.php":   ssPage(t, "starspace_message", ssMessagePage("示例提示：等级不够")),
		})
		other, _ := newSSTestDriver(srv.URL)
		_, err := other.GetTorrentDetail(context.Background(), "9370001", "", "")
		require.Error(t, err)
		assert.ErrorIs(t, err, v2.ErrUnexpectedPage)
		assert.NotErrorIs(t, err, v2.ErrTorrentNotFound)
		assert.Contains(t, err.Error(), "示例提示：等级不够")
	})

	t.Run("InvalidID", func(t *testing.T) {
		before := len(requests())
		_, err := d.GetTorrentDetail(context.Background(), "not-a-number", "https://star-space.net/p_rss/rss.php?x=1", "")
		require.Error(t, err)
		assert.ErrorIs(t, err, v2.ErrInvalidTorrentID)
		assert.ErrorIs(t, err, v2.ErrTorrentDetailUnavailable)
		assert.Len(t, requests(), before, "认不出编号时不发请求")
	})

	t.Run("LoginPage", func(t *testing.T) {
		srv, _ := ssServer(t, map[string]http.HandlerFunc{
			"/p_torrent/video_detail.php": ssPage(t, "starspace_login", ssLoginFixture),
		})
		d, _ := newSSTestDriver(srv.URL)
		_, err := d.GetTorrentDetail(context.Background(), "9900223", "", "")
		assert.ErrorIs(t, err, v2.ErrSessionExpired)
	})

	t.Run("NotDetailPage", func(t *testing.T) {
		srv, _ := ssServer(t, map[string]http.HandlerFunc{
			"/p_torrent/video_detail.php": ssPage(t, "starspace_bonus", ssBonusFixture),
		})
		d, _ := newSSTestDriver(srv.URL)
		_, err := d.GetTorrentDetail(context.Background(), "9900223", "", "")
		assert.ErrorIs(t, err, v2.ErrTorrentDetailUnavailable)
		assert.ErrorIs(t, err, v2.ErrParseError)
	})
}

// --- Suite: UserInfo ---

func testStarSpaceUserInfo(t *testing.T) {
	ssNoPageDelay(t)
	srv, requests := ssServer(t, map[string]http.HandlerFunc{
		"/p_bonus/bonus_hour.php": ssPage(t, "starspace_bonus", ssBonusFixture),
		"/p_user/user_detail.php": ssPage(t, "starspace_userdetail", ssUserDetailFixture),
	})
	site := newSSFactorySite(t, srv.URL)
	assert.Equal(t, v2.SiteFireFly, site.Kind())

	info, err := site.GetUserInfo(context.Background())
	require.NoError(t, err)

	reqs := requests()
	require.Len(t, reqs, 2)
	assert.Equal(t, ssRecorded{path: "/p_bonus/bonus_hour.php", cookie: ssFixtureCookie}, reqs[0])
	assert.Equal(t, ssRecorded{path: "/p_user/user_detail.php", query: "uid=12345", cookie: ssFixtureCookie}, reqs[1])

	assert.Equal(t, "starspace", info.Site)
	assert.Equal(t, "12345", info.UserID)
	assert.Equal(t, "fixture_user", info.Username)
	assert.Equal(t, 3, info.LevelID, "class3")
	assert.Equal(t, "Elite User", info.LevelName)
	assert.Equal(t, "Elite User", info.Rank)
	assert.Equal(t, int64(512)<<30, info.Uploaded, "实际上传 512.00 G（= 出种上传 + 保种上传）")
	assert.Equal(t, int64(512)<<30, info.TrueUploaded)
	assert.Equal(t, int64(128)<<30, info.Downloaded, "计费的下载量")
	assert.Equal(t, int64(640)<<30, info.TrueDownloaded, "实际下载")
	assert.InDelta(t, 4.0, info.Ratio, 1e-9, "分享率 = 实际上传 / 下载")
	assert.InDelta(t, 12345.6, info.Bonus, 1e-9)
	assert.InDelta(t, 6543.2, info.SeedingBonus, 1e-9)
	assert.InDelta(t, 6.5, info.BonusPerHour, 1e-9, "合计时魔/保种积分")
	assert.InDelta(t, 6.5, info.SeedingBonusPerHour, 1e-9)
	assert.Equal(t, time.Date(2024, 5, 6, 7, 8, 9, 0, ssLocation).Unix(), info.JoinDate)
	assert.Equal(t, time.Date(2026, 11, 29, 22, 33, 44, 0, ssLocation).Unix(), info.LastAccess, "用户详情的「最近访问」，北京时间")
	assert.Zero(t, info.LastLogin)
	assert.Equal(t, 42, info.Seeding)
	assert.Equal(t, 42, info.SeederCount)
	assert.Equal(t, 2, info.Leeching)
	assert.Equal(t, 2, info.LeecherCount)
	assert.Equal(t, 3, info.Uploads)
	assert.Equal(t, int64(1023)<<28, info.SeederSize, "音乐区没在做种：做种体积是「合计体积」255.75 G")
	assert.Zero(t, info.HnRUnsatisfied, "站点没有 H&R")

	// 登录探测：用真实的分类与 HTTP 主通道判断，最近访问取站点记的时间，不按探测时间兜底
	clock := sitelogin.NewFakeClock(ssFixtureNow)
	res := sitelogin.ClassifyUserInfo(StarSpaceDefinition, info, nil, clock)
	assert.Equal(t, sitelogin.OK, res.Status)
	require.NotNil(t, res.LastAccessAt)
	assert.Equal(t, time.Date(2026, 11, 29, 14, 33, 44, 0, time.UTC), *res.LastAccessAt)
	probe, err := sitelogin.HTTPTransport{}.FetchUserInfo(context.Background(), StarSpaceDefinition, site, clock)
	require.NoError(t, err)
	assert.Equal(t, sitelogin.OK, probe.Status)
	assert.Equal(t, sitelogin.ProbeSourceHTTPCookie, probe.Source)

	t.Run("MusicSeedsHideSeedingSize", func(t *testing.T) {
		// 音乐区也在做种：站点不统计音乐区的体积、也没有音乐区的做种列表，做种体积不知道，不拿视频区的冒充
		bonus := ssFixturePage("魔力 : 时魔", ssBonusBody("7", "5", "0.5"))
		srv, _ := ssServer(t, map[string]http.HandlerFunc{
			"/p_bonus/bonus_hour.php": ssPage(t, "starspace_bonus_music", bonus),
			"/p_user/user_detail.php": ssPage(t, "starspace_userdetail", ssUserDetailFixture),
		})
		info, err := newSSFactorySite(t, srv.URL).GetUserInfo(context.Background())
		require.NoError(t, err)
		assert.Zero(t, info.SeederSize)
		assert.Equal(t, 42, info.Seeding, "做种数照样取页头的")
	})

	t.Run("UnknownClass", func(t *testing.T) {
		page := strings.Replace(ssUserDetailFixture, `src='../images/class/class3.gif' alt='class3'`, `src='../images/class/class22.gif' alt='class22'`, 1)
		srv, _ := ssServer(t, map[string]http.HandlerFunc{
			"/p_bonus/bonus_hour.php": ssPage(t, "starspace_bonus", ssBonusFixture),
			"/p_user/user_detail.php": ssPage(t, "starspace_userdetail_class22", page),
		})
		info, err := newSSFactorySite(t, srv.URL).GetUserInfo(context.Background())
		require.NoError(t, err)
		assert.Zero(t, info.LevelID, "帮助页没有列出的等级不猜编号")
		assert.Equal(t, "class22", info.LevelName)
	})

	t.Run("NoLastAccess", func(t *testing.T) {
		// 用户详情页没有「最近访问」：用户信息照样回，登录探测按解析失败算，不按探测时间兜底
		page := strings.Replace(ssUserDetailFixture, "最近访问", "最近活动", 1)
		srv, _ := ssServer(t, map[string]http.HandlerFunc{
			"/p_bonus/bonus_hour.php": ssPage(t, "starspace_bonus", ssBonusFixture),
			"/p_user/user_detail.php": ssPage(t, "starspace_userdetail_nolast", page),
		})
		info, err := newSSFactorySite(t, srv.URL).GetUserInfo(context.Background())
		require.NoError(t, err)
		assert.Zero(t, info.LastAccess)
		res := sitelogin.ClassifyUserInfo(StarSpaceDefinition, info, nil, sitelogin.NewFakeClock(ssFixtureNow))
		assert.Equal(t, sitelogin.PARSE_ERROR, res.Status)
		assert.Nil(t, res.LastAccessAt)
	})

	t.Run("LoginPage", func(t *testing.T) {
		srv, reqs := ssServer(t, map[string]http.HandlerFunc{
			"/p_bonus/bonus_hour.php": ssPage(t, "starspace_login", ssLoginFixture),
		})
		site := newSSFactorySite(t, srv.URL)
		_, err := site.GetUserInfo(context.Background())
		assert.ErrorIs(t, err, v2.ErrSessionExpired)
		assert.Len(t, reqs(), 1, "登录页之后不再取别的页")
		probe, perr := sitelogin.HTTPTransport{}.FetchUserInfo(context.Background(), StarSpaceDefinition, site, sitelogin.NewFakeClock(ssFixtureNow))
		require.NoError(t, perr)
		assert.Equal(t, sitelogin.SESSION_EXPIRED, probe.Status)
	})

	t.Run("NoUserLink", func(t *testing.T) {
		page := strings.Replace(ssBonusFixture, `<a href='../p_user/user_detail.php?uid=12345'><span class='uc3'>fixture_user</span></a>`, `fixture_user`, 1)
		srv, _ := ssServer(t, map[string]http.HandlerFunc{
			"/p_bonus/bonus_hour.php": ssPage(t, "starspace_bonus_nouser", page),
		})
		d, _ := newSSTestDriver(srv.URL)
		_, err := d.GetUserInfo(context.Background())
		assert.ErrorIs(t, err, v2.ErrParseError)
	})

	t.Run("DetailPageChanged", func(t *testing.T) {
		srv, _ := ssServer(t, map[string]http.HandlerFunc{
			"/p_bonus/bonus_hour.php": ssPage(t, "starspace_bonus", ssBonusFixture),
			"/p_user/user_detail.php": ssPage(t, "starspace_bonus_as_detail", ssBonusFixture),
		})
		d, _ := newSSTestDriver(srv.URL)
		_, err := d.GetUserInfo(context.Background())
		assert.ErrorIs(t, err, v2.ErrParseError)
	})

	t.Run("TransferTableChanged", func(t *testing.T) {
		page := strings.Replace(ssUserDetailFixture, "<th>实际上传</th>", "<th>上传量</th>", 1)
		srv, _ := ssServer(t, map[string]http.HandlerFunc{
			"/p_bonus/bonus_hour.php": ssPage(t, "starspace_bonus", ssBonusFixture),
			"/p_user/user_detail.php": ssPage(t, "starspace_userdetail_transfer", page),
		})
		d, _ := newSSTestDriver(srv.URL)
		_, err := d.GetUserInfo(context.Background())
		assert.ErrorIs(t, err, v2.ErrParseError, "认不出上传量时不能当成 0 存下")
	})

	t.Run("Cancelled", func(t *testing.T) {
		old := starSpacePageDelay
		starSpacePageDelay = time.Hour
		t.Cleanup(func() { starSpacePageDelay = old })
		srv, _ := ssServer(t, map[string]http.HandlerFunc{
			"/p_bonus/bonus_hour.php": ssPage(t, "starspace_bonus", ssBonusFixture),
		})
		d, _ := newSSTestDriver(srv.URL)
		ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
		defer cancel()
		_, err := d.GetUserInfo(ctx)
		assert.ErrorIs(t, err, context.DeadlineExceeded)
	})
}

// --- 下载 ---

func TestStarSpaceDownload(t *testing.T) {
	ssNoPageDelay(t)
	srv, requests := ssServer(t, map[string]http.HandlerFunc{
		"/p_torrent/video_detail.php": ssByTID(t, map[string]string{"9900223": ssDetailFreeFixture}),
		"/p_music/music_detail.php":   ssByTID(t, map[string]string{"9370001": ssMusicDetailFixture}),
		"/p_torrent/download.php":     ssTorrentFile,
	})
	_, site := newSSTestDriver(srv.URL)

	data, err := site.Download(context.Background(), "9900223")
	require.NoError(t, err)
	assert.Equal(t, ssFakeTorrent, string(data))
	reqs := requests()
	require.Len(t, reqs, 2, "先打开详情页取下载链接，再下载种子文件")
	assert.Equal(t, "/p_torrent/video_detail.php", reqs[0].path)
	assert.Equal(t, "/p_torrent/download.php", reqs[1].path, "详情页里的 ../p_torrent/download.php 按详情页的路径补全")
	assert.Equal(t, "tid=9900223&passkey=FAKE_TEST_PASSKEY", reqs[1].query, "用详情页上带 passkey 的下载链接")
	assert.Equal(t, ssFixtureCookie, reqs[1].cookie)

	t.Run("MusicTorrent", func(t *testing.T) {
		before := len(requests())
		data, err := site.Download(context.Background(), "9370001")
		require.NoError(t, err)
		assert.Equal(t, ssFakeTorrent, string(data))
		got := requests()[before:]
		require.Len(t, got, 3, "视频区没有、换到音乐区，再下载")
		assert.Equal(t, "/p_torrent/video_detail.php", got[0].path)
		assert.Equal(t, "/p_music/music_detail.php", got[1].path)
		assert.Equal(t, "/p_torrent/download.php", got[2].path, "音乐区的 ../p_torrent/download.php 也补全到 /p_torrent/")
		assert.Equal(t, "tid=9370001&passkey=FAKE_TEST_PASSKEY", got[2].query)
	})

	t.Run("ParseDownloadWithoutContext", func(t *testing.T) {
		d, _ := newSSTestDriver(srv.URL)
		for _, id := range []string{"9900223", "9370001"} {
			req, err := d.PrepareDownload(id)
			require.NoError(t, err)
			assert.Equal(t, "/p_torrent/video_detail.php", req.Path)
			res, err := d.Execute(context.Background(), req)
			require.NoError(t, err)
			data, err := d.ParseDownload(res)
			require.NoError(t, err, id)
			assert.Equal(t, ssFakeTorrent, string(data), id)
		}
	})

	t.Run("TorrentGone", func(t *testing.T) {
		before := len(requests())
		_, err := site.Download(context.Background(), "9900099")
		assert.ErrorIs(t, err, v2.ErrTorrentNotFound)
		assert.Len(t, requests(), before+2, "两个区都说「种子不存在」就不再去下载")
	})

	t.Run("InvalidID", func(t *testing.T) {
		before := len(requests())
		_, err := site.Download(context.Background(), "../etc")
		assert.ErrorIs(t, err, v2.ErrInvalidTorrentID)
		assert.Len(t, requests(), before)
	})

	t.Run("LoginPageInsteadOfTorrent", func(t *testing.T) {
		srv, _ := ssServer(t, map[string]http.HandlerFunc{
			"/p_torrent/video_detail.php": ssByTID(t, map[string]string{"9900223": ssDetailFreeFixture}),
			"/p_torrent/download.php":     ssPage(t, "starspace_login", ssLoginFixture),
		})
		_, other := newSSTestDriver(srv.URL)
		_, err := other.Download(context.Background(), "9900223")
		require.Error(t, err)
		assert.ErrorIs(t, err, v2.ErrSessionExpired)
		assert.ErrorIs(t, err, v2.ErrNotTorrentFile, "登录页不能当种子")
	})

	t.Run("MessageInsteadOfTorrent", func(t *testing.T) {
		srv, _ := ssServer(t, map[string]http.HandlerFunc{
			"/p_torrent/video_detail.php": ssByTID(t, map[string]string{"9900223": ssDetailFreeFixture}),
			"/p_torrent/download.php":     ssPage(t, "starspace_message", ssMessageFixture),
		})
		_, other := newSSTestDriver(srv.URL)
		_, err := other.Download(context.Background(), "9900223")
		require.Error(t, err)
		assert.ErrorIs(t, err, v2.ErrNotTorrentFile)
		assert.ErrorIs(t, err, v2.ErrTorrentNotFound)
		assert.Contains(t, err.Error(), "种子不存在")
	})

	t.Run("OtherPageInsteadOfTorrent", func(t *testing.T) {
		srv, _ := ssServer(t, map[string]http.HandlerFunc{
			"/p_torrent/video_detail.php": ssByTID(t, map[string]string{"9900223": ssDetailFreeFixture}),
			"/p_torrent/download.php":     ssPage(t, "starspace_bonus", ssBonusFixture),
		})
		_, other := newSSTestDriver(srv.URL)
		_, err := other.Download(context.Background(), "9900223")
		assert.ErrorIs(t, err, v2.ErrNotTorrentFile)
	})

	t.Run("NoDownloadLink", func(t *testing.T) {
		page := strings.ReplaceAll(ssDetailFreeFixture, "download.php?tid=9900223", "download.php?tid=9900224")
		srv, reqs := ssServer(t, map[string]http.HandlerFunc{
			"/p_torrent/video_detail.php": ssByTID(t, map[string]string{"9900223": page}),
		})
		_, other := newSSTestDriver(srv.URL)
		_, err := other.Download(context.Background(), "9900223")
		require.Error(t, err)
		assert.Contains(t, err.Error(), "没有这个种子的下载链接", "别的编号的下载链接不算")
		assert.Len(t, reqs(), 1)
	})

	t.Run("OffSiteLinkNotFetched", func(t *testing.T) {
		// 链接指向别的域名时不去请求（请求要带 Cookie）；.invalid 域名解析不了，真去请求也只会报网络错误
		page := strings.Replace(ssDetailFreeFixture, `href='../p_torrent/download.php?tid=9900223`, `href='https://elsewhere.invalid/p_torrent/download.php?tid=9900223`, 1)
		srv, reqs := ssServer(t, map[string]http.HandlerFunc{
			"/p_torrent/video_detail.php": ssByTID(t, map[string]string{"9900223": page}),
		})
		_, other := newSSTestDriver(srv.URL)
		_, err := other.Download(context.Background(), "9900223")
		require.Error(t, err)
		assert.Contains(t, err.Error(), "不在站点的域名上")
		assert.NotErrorIs(t, err, v2.ErrNetworkError, "没有发出请求")
		assert.Len(t, reqs(), 1)
	})

	t.Run("NetworkErrorHidesPasskey", func(t *testing.T) {
		// 下载种子时连接断了：错误里不能有带 passkey 的地址，网络错误照样认得出（BaseSite 据此重试）
		srv, _ := ssServer(t, map[string]http.HandlerFunc{
			"/p_torrent/video_detail.php": ssByTID(t, map[string]string{"9900223": ssDetailFreeFixture}),
			"/p_torrent/download.php": func(w http.ResponseWriter, _ *http.Request) {
				hj, ok := w.(http.Hijacker)
				if !ok {
					http.Error(w, "no hijack", http.StatusInternalServerError)
					return
				}
				if conn, _, err := hj.Hijack(); err == nil {
					_ = conn.Close()
				}
			},
		})
		d, _ := newSSTestDriver(srv.URL)
		_, err := d.Download(context.Background(), "9900223")
		require.Error(t, err)
		assert.ErrorIs(t, err, v2.ErrNetworkError)
		assert.NotContains(t, err.Error(), "FAKE_TEST_PASSKEY")
		assert.NotContains(t, err.Error(), "passkey")
	})
}

// --- 定义、工厂、签到、H&R、等级 ---

func TestStarSpaceDefinition(t *testing.T) {
	def, ok := v2.GetDefinitionRegistry().Get("starspace")
	require.True(t, ok)
	assert.Same(t, StarSpaceDefinition, def)
	require.NoError(t, def.Validate())
	assert.Equal(t, v2.SchemaFireFly, def.Schema)
	assert.Equal(t, v2.AuthMethodCookie, def.AuthMethod)
	assert.Equal(t, []string{"https://star-space.net/"}, def.URLs)
	assert.Equal(t, "+0800", def.TimezoneOffset)
	assert.Empty(t, def.TrackerHosts, "tracker 域名没有核实，不登记")
	assert.Empty(t, def.LegacyURLs, "旧域名没有核实，不登记")

	// 签到：站点没有每日签到，定义与实例都报不支持，也不会去请求
	supported, reason := v2.AttendanceSupport(def)
	assert.False(t, supported)
	assert.Contains(t, reason, "没有每日签到")
	site := newSSFactorySite(t, "https://star-space.net/")
	capable, ok := site.(v2.AttendanceCapable)
	require.True(t, ok)
	assert.False(t, capable.SupportsAttendance())
	_, err := capable.Attend(context.Background())
	assert.ErrorIs(t, err, v2.ErrAttendanceUnsupported)

	// H&R：规则页与帮助页都没有 H&R，定义里不开整站 H&R、不写时长；站点设置里填的时长照常用
	assert.False(t, def.HREnabled)
	assert.Zero(t, def.HRSeedTimeHours)
	assert.Empty(t, def.HRSeedTimeRules)
	assert.Nil(t, def.HRCalcSeedTime)
	assert.Equal(t, 0, v2.ResolveHRSeedTimeH(def, 10<<30, 0))
	assert.Equal(t, 72, v2.ResolveHRSeedTimeH(def, 10<<30, 72))

	// 等级：11 级都只看贡献分数（要求表达不了，只写说明）；名称、中文别名都认得出
	levels := def.LevelRequirements
	require.Len(t, levels, 11)
	for i, lv := range levels {
		assert.Equal(t, i+1, lv.ID)
		assert.Equal(t, ssLevelNames[lv.ID], lv.Name, "等级图片 class%d 的名字与等级表一致", lv.ID)
		assert.Empty(t, lv.Interval, lv.Name)
		assert.Empty(t, lv.Uploaded, lv.Name)
		assert.Zero(t, lv.Ratio, lv.Name)
		assert.NotEmpty(t, lv.Privilege, lv.Name)
	}
	for name, want := range map[string]int{"User": 1, "Power User": 2, "入门": 2, "Crazy User": 4, "着迷": 4, "God User": 11, "神级": 11} {
		assert.Equal(t, want, v2.GuessUserLevelID(&v2.UserInfo{LevelName: name}, levels), name)
	}
	assert.Contains(t, levels[0].Privilege, "120 天")
	assert.Contains(t, levels[1].Privilege, "240 天")
	assert.Contains(t, levels[2].Privilege, "360 天")
	assert.Contains(t, levels[3].Privilege, "不会因为长期不登录被禁用")
}

func TestStarSpaceFactory(t *testing.T) {
	_, err := StarSpaceDefinition.CreateDriver(v2.SiteConfig{ID: "starspace", Options: json.RawMessage(`{}`)}, zap.NewNop())
	require.Error(t, err)
	assert.Contains(t, err.Error(), "Cookie")

	_, err = StarSpaceDefinition.CreateDriver(v2.SiteConfig{ID: "starspace", Options: json.RawMessage(`{bad`)}, zap.NewNop())
	require.Error(t, err)

	site, err := StarSpaceDefinition.CreateDriver(v2.SiteConfig{
		ID: "starspace", Name: "Star-space", Options: json.RawMessage(`{"cookie":"ffid=1; ff1=FAKE; ff2=FAKE"}`),
	}, nil)
	require.NoError(t, err)
	assert.Equal(t, "starspace", site.ID())
	assert.Equal(t, v2.SiteFireFly, site.Kind())
	base, ok := site.(*v2.BaseSite[ssRequest, ssResponse])
	require.True(t, ok)
	d, ok := base.GetDriver().(*ssDriver)
	require.True(t, ok)
	assert.Equal(t, "https://star-space.net", d.baseURL, "没给地址时用定义里的")
	assert.Equal(t, "starspace", d.siteID)

	// 生产的凭据入口：站点注册表按 Cookie 建实例
	reg, err := v2.NewSiteRegistry(nil).CreateSite("starspace", v2.SiteCredentials{Cookie: "ffid=1; ff1=FAKE; ff2=FAKE"}, "https://star-space.net/")
	require.NoError(t, err)
	assert.Equal(t, v2.SiteFireFly, reg.Kind())
	_, err = v2.NewSiteRegistry(nil).CreateSite("starspace", v2.SiteCredentials{}, "")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "requires cookie")
}

func TestStarSpaceParsers(t *testing.T) {
	spans := map[string]time.Duration{
		"4天10时":        (4*24 + 10) * time.Hour,
		"(免费剩余1日23时)":  47 * time.Hour,
		"(免费剩余7时16分)":  7*time.Hour + 16*time.Minute,
		"(免费剩余1月1日)":   31 * 24 * time.Hour,
		"3年6月":         (3*365 + 6*30) * 24 * time.Hour,
		"[12时34分]":     12*time.Hour + 34*time.Minute,
		"2小时30分钟":      2*time.Hour + 30*time.Minute,
		"45秒":          45 * time.Second,
		"(免费剩余16分20秒)": 16*time.Minute + 20*time.Second,
	}
	for in, want := range spans {
		got, ok := ssParseSpan(in)
		assert.True(t, ok, in)
		assert.Equal(t, want, got, in)
	}
	// 认不出的，以及大到 time.Duration 放不下（约 292 年）的：不能溢出成负数或别的时长
	for _, in := range []string{"", "--", "(免费)", "匿名", "300年", "99999999999999999999时", "292年5000000天"} {
		_, ok := ssParseSpan(in)
		assert.False(t, ok, in)
	}
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, ssLocation)
	assert.Equal(t, now.Add(-26*time.Hour).Unix(), ssParseAgo("1天2时", now))
	assert.Zero(t, ssParseAgo("刚才", now))

	sizes := map[string]int64{
		"37.25 G":      149 << 28,
		"0.00 K":       0,
		"上传：512.00 G":  512 << 30,
		"1.50 T":       3 << 39,
		"1,024.00 G":   1 << 40,
		"512 B":        512,
		"2.5 GiB":      5 << 29,
		"nothing here": 0,
	}
	for in, want := range sizes {
		assert.Equal(t, want, ssParseSize(in), in)
	}
	_, ok := ssParseSizeOK("--")
	assert.False(t, ok)
	// 站点详情页文件列表里的两对真实数值（精确字节数与旁边显示的体积）：按 1024 进位换算，差距在显示的两位小数以内
	assert.InDelta(t, 1612742987, ssParseSize("1.50 G"), 0.005*float64(1<<30))
	assert.InDelta(t, 1042997145, ssParseSize("994.68 M"), 0.005*float64(1<<20))

	assert.Equal(t, time.Date(2024, 2, 2, 20, 5, 6, 0, time.UTC).Unix(), ssParseTime("2024-02-03 04:05:06"), "北京时间")
	assert.Zero(t, ssParseTime("昨天"))

	// 分享率：页面写的数优先；写的不是数时按上传、下载算，没下载过有上传记成无穷
	assert.InDelta(t, 1.25, ssRatio("1.25", 5, 4), 1e-9)
	assert.InDelta(t, 2.5, ssRatio("--", 5, 2), 1e-9)
	assert.Equal(t, float64(v2.InfiniteRatio), ssRatio("∞", 5, 0))
	assert.Zero(t, ssRatio("--", 0, 0))

	for link, want := range map[string]string{
		"https://star-space.net/p_torrent/download.php?tid=123&passkey=FAKE": "123",
		"../p_torrent/download.php?tid=123&passkey=FAKE":                     "123",
		"video_detail.php?tid=123":                                           "123",
		"https://star-space.net/p_music/music_detail.php?tid=123":            "123",
		"details.php?id=123":                                                 "123",
		"https://star-space.net/p_torrent/video_detail.php?tid=abc":          "",
		"https://star-space.net/p_torrent/video_list_t.php?tid=123":          "",
		"https://star-space.net/p_report/report.php?type=torrent&id=123":     "",
		"": "",
	} {
		assert.Equal(t, want, ssTorrentIDFromLink(link), link)
	}
	assert.Equal(t, ssMusic, ssSectionOfLink("../p_music/music_detail.php?tid=1"))
	assert.Equal(t, ssVideo, ssSectionOfLink("video_detail.php?tid=1"))
	assert.Equal(t, ssVideo, ssSectionOfLink(""))
}

// 免费标记 <span id='free'>：只有「免费剩余」加时长才按剩余时间换算结束时间。别的写法（绝对日期、2X 免费、没写时长）按免费、
// 结束时间未知处理，剩余时间任何一级或合计超过 5 年也按未知；标记里没有「免费」时不当免费（按普通种子）。不确定的种子
// 都不能当免费放行。实测页面上只有「(免费剩余1日23时)」这类写法，反例是为这几条分支编的。
func TestStarSpaceFreeMarker(t *testing.T) {
	now := ssFixtureNow
	cases := []struct {
		name     string
		text     string
		level    v2.DiscountLevel
		validity v2.FreeValidity
		// left 是 validity 为 free_until 时的剩余时间
		left time.Duration
	}{
		{"剩余天与时", "(免费剩余1日23时)", v2.DiscountFree, v2.FreeUntil, 47 * time.Hour},
		{"剩余时与分", "(免费剩余7时16分)", v2.DiscountFree, v2.FreeUntil, 7*time.Hour + 16*time.Minute},
		{"剩余月与日", "(免费剩余1月1日)", v2.DiscountFree, v2.FreeUntil, 31 * 24 * time.Hour},
		{"全角括号与空格", "（免费剩余 2日 3时）", v2.DiscountFree, v2.FreeUntil, 51 * time.Hour},
		{"5 年以内", "(免费剩余4年11月)", v2.DiscountFree, v2.FreeUntil, (4*365 + 11*30) * 24 * time.Hour},
		{"绝对日期", "(免费到2027年01月01日)", v2.DiscountFree, v2.FreeUnknown, 0},
		{"绝对日期（横线）", "(免费至 2027-01-01)", v2.DiscountFree, v2.FreeUnknown, 0},
		{"2X 免费", "(2X免费剩余1日23时)", v2.DiscountFree, v2.FreeUnknown, 0},
		{"没写剩余时间", "(免费)", v2.DiscountFree, v2.FreeUnknown, 0},
		{"「免费剩余」后面不是时长", "(免费剩余--)", v2.DiscountFree, v2.FreeUnknown, 0},
		{"超过 5 年", "(免费剩余6年)", v2.DiscountFree, v2.FreeUnknown, 0},
		{"月数合计超过 5 年", "(免费剩余61月)", v2.DiscountFree, v2.FreeUnknown, 0},
		{"超大数（溢出）", "(免费剩余300年)", v2.DiscountFree, v2.FreeUnknown, 0},
		{"超大数（解析不了）", "(免费剩余99999999999999999999时)", v2.DiscountFree, v2.FreeUnknown, 0},
		{"空文字", "", v2.DiscountNone, v2.FreeNotFree, 0},
		{"没写「免费」", "(剩余1日23时)", v2.DiscountNone, v2.FreeNotFree, 0},
		{"别的优惠", "(50%剩余1日)", v2.DiscountNone, v2.FreeNotFree, 0},
	}
	for _, c := range cases {
		doc, err := goquery.NewDocumentFromReader(strings.NewReader("<span id='free'>" + c.text + "</span>"))
		require.NoError(t, err, c.name)
		item := v2.TorrentItem{DiscountLevel: v2.DiscountNone}
		ssApplyFree(&item, doc.Find("span#free").First(), now)
		snap := item.Promotion(now)
		assert.Equal(t, c.level, item.DiscountLevel, c.name)
		assert.Equal(t, c.validity, snap.Validity, c.name)
		if c.validity == v2.FreeUntil {
			assert.Equal(t, now.Add(c.left).UTC(), item.DiscountEndTime, c.name)
			assert.Empty(t, item.DiscountErr, c.name)
			continue
		}
		assert.True(t, item.DiscountEndTime.IsZero(), c.name)
		assert.NotEmpty(t, item.DiscountErr, "%s：记下认不出的原因", c.name)
		assert.False(t, snap.FreeFor(now, time.Minute), "%s：不能当免费放行", c.name)
	}

	// 没有 span#free：普通种子，不记原因
	item := v2.TorrentItem{DiscountLevel: v2.DiscountNone}
	ssApplyFree(&item, (&goquery.Selection{}).First(), now)
	assert.Equal(t, v2.DiscountNone, item.DiscountLevel)
	assert.Empty(t, item.DiscountErr)

	t.Run("List", func(t *testing.T) {
		page := strings.Replace(ssSearchFixture, "(免费剩余1日23时)", "(免费到2027年01月01日)", 1)
		page = strings.Replace(page, "(免费剩余7时16分)", "", 1)
		srv, _ := ssServer(t, map[string]http.HandlerFunc{
			"/p_torrent/video_list_t.php": ssPage(t, "starspace_search_free_changed", page),
		})
		_, site := newSSTestDriver(srv.URL)
		items, err := site.Search(context.Background(), v2.SearchQuery{Keyword: "fixture"})
		require.NoError(t, err)
		require.Len(t, items, 4)
		assert.Equal(t, v2.DiscountFree, items[1].DiscountLevel)
		assert.Equal(t, v2.FreeUnknown, items[1].Promotion(ssFixtureNow).Validity, "绝对日期不当剩余时长")
		assert.Equal(t, v2.DiscountNone, items[2].DiscountLevel, "标记里没写「免费」不当免费")
	})

	t.Run("Detail", func(t *testing.T) {
		ssNoPageDelay(t)
		page := strings.Replace(ssDetailFreeFixture, "(免费剩余1日23时)", "(2X免费剩余1日23时)", 1)
		srv, _ := ssServer(t, map[string]http.HandlerFunc{
			"/p_torrent/video_detail.php": ssByTID(t, map[string]string{"9900223": page}),
		})
		d, _ := newSSTestDriver(srv.URL)
		item, err := d.GetTorrentDetail(context.Background(), "9900223", "", "")
		require.NoError(t, err)
		assert.Equal(t, v2.DiscountFree, item.DiscountLevel)
		assert.Equal(t, v2.FreeUnknown, item.Promotion(ssFixtureNow).Validity, "写法和实测的不一样：结束时间未知")
		assert.True(t, item.DiscountEndTime.IsZero())
	})
}

func TestStarSpacePageChecks(t *testing.T) {
	doc := func(html string) *goquery.Document {
		d, err := goquery.NewDocumentFromReader(strings.NewReader(html))
		require.NoError(t, err)
		return d
	}
	assert.True(t, ssIsLoginPage(doc(ssLoginFixture)), "登录页")
	assert.False(t, ssIsLoginPage(doc(ssSearchFixture)), "登录以后的列表页")
	assert.False(t, ssIsLoginPage(doc(ssMessageFixture)), "提示信息页不是登录页")
	// 有密码框、又没有退出链接的页面按登录页算；登录以后带密码框的页面（改密码这类）不算
	assert.True(t, ssIsLoginPage(doc(`<html><body><form action="/x"><input type="password" name="p"></form></body></html>`)))
	assert.False(t, ssIsLoginPage(doc(`<html><body><a href='../p_login/logout.php'>退出</a><input type="password" name="p"></body></html>`)))
	assert.True(t, ssIsLoginBody([]byte(ssLoginFixture)))
	assert.False(t, ssIsLoginBody([]byte(ssSearchFixture)))

	msg, ok := ssMessage(doc(ssMessageFixture))
	assert.True(t, ok)
	assert.Equal(t, "种子不存在", msg)
	_, ok = ssMessage(doc(ssSearchFixture))
	assert.False(t, ok, "登录以后的页面不是提示信息页")
	_, ok = ssMessage(doc(ssLoginFixture))
	assert.False(t, ok)

	// 请求错误去掉地址：url.Error 只留操作与原因，网络错误与取消照样认得出
	uerr := &url.Error{Op: "Get", URL: "https://star-space.net/p_torrent/download.php?tid=1&passkey=FAKE_TEST_PASSKEY", Err: errors.New("connection reset by peer")}
	red := ssRedactFetchErr(errors.Join(v2.ErrNetworkError, uerr))
	assert.ErrorIs(t, red, v2.ErrNetworkError)
	assert.NotContains(t, red.Error(), "FAKE_TEST_PASSKEY")
	assert.Contains(t, red.Error(), "connection reset by peer")
	cancelled := ssRedactFetchErr(&url.Error{Op: "Get", URL: uerr.URL, Err: context.Canceled})
	assert.ErrorIs(t, cancelled, context.Canceled)
	assert.NotContains(t, cancelled.Error(), "passkey")
	plain := ssRedactFetchErr(errors.New("Get https://star-space.net/p_torrent/download.php?tid=1&passkey=FAKE_TEST_PASSKEY: boom"))
	assert.NotContains(t, plain.Error(), "passkey", "认不出结构的错误不用它的文字")
}
