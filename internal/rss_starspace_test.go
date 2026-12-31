package internal

import (
	"context"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"github.com/mmcdole/gofeed"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/sunerpy/pt-tools/core"
	"github.com/sunerpy/pt-tools/global"
	"github.com/sunerpy/pt-tools/models"
	v2 "github.com/sunerpy/pt-tools/site/v2"
)

// ssHashGUID 是 NexusPHP 式订阅的 guid：种子的 40 位 info hash（示例值）。
const ssHashGUID = "0123456789abcdef0123456789abcdef01234567"

// Star-space（FireFly）的 RSS 条目格式没有核实（建订阅要在站点上提交表单）。guid 已经是种子编号时照用；不是时（info hash、
// 详情页地址、空着）依次从 guid、link、附件里站点上的地址取 tid（下载链接与两个区的详情页都认），取不到再照旧：记录与暂存
// 文件（<站点>-<编号>.torrent）按站点的种子编号对得上，推送前重新验证资格、通知里的下载按钮也都能按这个编号回站点取。
func TestRSSItemGUID_FireFly(t *testing.T) {
	ss, ok := v2.GetDefinitionRegistry().Get("starspace")
	require.True(t, ok)
	require.Equal(t, v2.SchemaFireFly, ss.Schema)
	const dl = "https://star-space.net/p_torrent/download.php?tid=1004338&passkey=FAKE_TEST_PASSKEY"
	const detail = "https://star-space.net/p_torrent/video_detail.php?tid=1004338"

	cases := []struct {
		name string
		item *gofeed.Item
		want string
	}{
		{"已经是编号的不动", &gofeed.Item{GUID: "1004338", Link: dl}, "1004338"},
		{"详情页地址换成里面的编号", &gofeed.Item{GUID: detail, Link: dl}, "1004338"},
		{"没有 guid 时按下载链接", &gofeed.Item{Link: dl}, "1004338"},
		{"只有附件也认", &gofeed.Item{GUID: "https://star-space.net/x", Enclosures: []*gofeed.Enclosure{nil, {URL: dl}}}, "1004338"},
		{"guid 与链接都是详情页时取详情页里的编号", &gofeed.Item{GUID: "https://star-space.net/p_torrent/video_detail.php?tid=7", Link: "https://star-space.net/p_torrent/video_detail.php?tid=7"}, "7"},
		{"info hash 的 guid 取链接（详情页）里的编号", &gofeed.Item{GUID: ssHashGUID, Link: detail, Enclosures: []*gofeed.Enclosure{{URL: dl}}}, "1004338"},
		{"info hash 的 guid、链接是音乐区详情页", &gofeed.Item{GUID: ssHashGUID, Link: "https://star-space.net/p_music/music_detail.php?tid=9370001"}, "9370001"},
		{"info hash 的 guid、只有附件里的下载链接", &gofeed.Item{GUID: ssHashGUID, Enclosures: []*gofeed.Enclosure{{URL: dl}}}, "1004338"},
		{"都认不出编号时照旧", &gofeed.Item{GUID: ssHashGUID, Link: "https://star-space.net/p_index/index.php"}, ssHashGUID},
		{"别的域名上的链接不认", &gofeed.Item{GUID: "https://star-space.net/x", Link: "https://elsewhere.invalid/p_torrent/download.php?tid=7"}, "https://star-space.net/x"},
		{"别的域名上的详情页不认", &gofeed.Item{GUID: "https://elsewhere.invalid/p_torrent/video_detail.php?tid=7", Link: dl}, "1004338"},
	}
	for _, c := range cases {
		assert.Equal(t, c.want, rssItemGUID(ss, c.item), c.name)
	}
}

// starspaceFake 是站点分组为 starspace 的 unifiedFake：RSS 按 Star-space 的站点定义认条目的编号。
type starspaceFake struct{ *unifiedFake }

func (starspaceFake) SiteGroup() models.SiteGroup { return models.SiteGroup("starspace") }

// ssDetailPage 是视频区种子详情页的最小结构（照 site/v2/definitions 的 Star-space fixture）：标题、带 passkey 的下载链接、
// 免费剩余时间。编号、标题都是示例值。
const ssDetailPage = `<html><head><title>视频 : 种子详情</title></head><body>
<a href='../p_login/logout.php'>退出</a>
<table class='table_detail'><tr id='tr_top'><th class='corner_top' colspan='2'>种子详情</th></tr>
<tr><td class='nowrap'>标题</td><td>FF.Show.S01.1080p-GRP</td></tr>
<tr><td class='nowrap'>种子</td><td><a href='../p_torrent/download.php?tid=9904338&passkey=FAKE_TEST_PASSKEY'>FF.Show.S01.1080p-GRP</a></td></tr>
<tr><td class='nowrap'>行为</td><td><span id='free'>(免费剩余1日2时)</span></td></tr>
</table></body></html>`

// 订阅沿用 NexusPHP 的写法（guid 是 40 位 info hash，link 是详情页，附件是带 passkey 的下载链接）时：记录按 tid 存，
// 暂存文件对得上；推送前重新验证资格（RevalidateFromSite）按记录里的编号回站点取得到详情，要求免费的推送不会因为
// 编号无效被拒。
func TestFetchUnified_FireFlyHashGUIDBecomesTID(t *testing.T) {
	db := setupDB(t)
	t.Cleanup(func() { global.GlobalDB = nil })

	item := `<item><title>FF.Show.S01.1080p-GRP</title>` +
		`<link>https://star-space.net/p_torrent/video_detail.php?tid=9904338</link>` +
		`<guid isPermaLink="false">` + ssHashGUID + `</guid>` +
		`<enclosure url="https://star-space.net/p_torrent/download.php?tid=9904338&amp;passkey=FAKE_TEST_PASSKEY" ` +
		`type="application/x-bittorrent" /></item>`
	srv := feedServerUnified(t, rssBody(item))
	site := starspaceFake{&unifiedFake{
		enabled: true, writeFile: true,
		detail: &v2.TorrentItem{ID: "9904338", Title: "FF.Show.S01.1080p-GRP", DiscountLevel: v2.DiscountFree, SizeBytes: 1024},
	}}
	require.NoError(t, FetchAndDownloadFreeRSSUnified(context.Background(), site,
		models.RSSConfig{Name: "r", URL: srv.URL, Tag: "tv"}))

	ti, err := db.GetTorrentBySiteAndID("starspace", "9904338")
	require.NoError(t, err)
	require.NotNil(t, ti, "记录按站点的种子编号（tid）存，不按 guid 里的 info hash")
	assert.True(t, ti.IsDownloaded, "暂存文件与记录对得上")
	gl, err := core.NewConfigStore(db).GetGlobalOnly()
	require.NoError(t, err)
	assert.FileExists(t, filepath.Join(gl.DownloadDir, "tv", "starspace-9904338.torrent"))
	byHash, err := db.GetTorrentBySiteAndID("starspace", ssHashGUID)
	require.NoError(t, err)
	assert.Nil(t, byHash, "没有按 info hash 存的记录")

	// 推送前重新验证资格：用真的 Star-space 驱动，按这条记录回站点取详情
	var gotPath, gotQuery string
	detailSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath, gotQuery = r.URL.Path, r.URL.RawQuery
		_, _ = w.Write([]byte(ssDetailPage))
	}))
	t.Cleanup(detailSrv.Close)
	require.NoError(t, core.NewConfigStore(db).UpsertSiteWithRSS(models.SiteGroup("starspace"), models.SiteConfig{
		Enabled: boolPtrPS(true), AuthMethod: "cookie", Cookie: "ffid=1; ff1=x; ff2=y", APIUrl: detailSrv.URL,
	}))
	live, err := NewUnifiedSiteImpl(context.Background(), models.SiteGroup("starspace"))
	require.NoError(t, err)
	d, err := RevalidateFromSite(live)(context.Background(), *ti)
	require.NoError(t, err)
	require.NotNil(t, d)
	assert.Equal(t, "9904338", d.ID)
	assert.Equal(t, "/p_torrent/video_detail.php", gotPath)
	assert.Equal(t, "tid=9904338", gotQuery)
	assert.Equal(t, v2.FreeUntil, d.Promotion(d.FetchedAt).Validity, "复核取到的免费资格能给推送门禁用")
}
