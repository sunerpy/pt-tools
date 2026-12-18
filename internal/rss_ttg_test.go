package internal

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/mmcdole/gofeed"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/sunerpy/pt-tools/core"
	"github.com/sunerpy/pt-tools/global"
	"github.com/sunerpy/pt-tools/models"
	v2 "github.com/sunerpy/pt-tools/site/v2"
)

// TTG 的 RSS 条目格式没有核实（rsstools.php 要提交表单才建得出订阅）。guid 已经是种子编号时照用；不是时（种子页地址、
// info hash、空着）依次从 guid、link、附件里站点上的地址取编号（种子页 /t/{id}/、details.php?id= 与下载地址 /dl/{id}/…），
// 取不到再照旧：记录与暂存文件（<站点>-<编号>.torrent）按站点的种子编号对得上。
func TestRSSItemGUID_TTG(t *testing.T) {
	ttg, ok := v2.GetDefinitionRegistry().Get("ttg")
	require.True(t, ok)
	require.Equal(t, v2.SchemaTTG, ttg.Schema)
	const dl = "https://totheglory.im/dl/843981/FAKE_TEST_PASSKEY"
	const page = "https://totheglory.im/t/843981/"

	cases := []struct {
		name string
		item *gofeed.Item
		want string
	}{
		{"已经是编号的不动", &gofeed.Item{GUID: "843981", Link: dl}, "843981"},
		{"种子页地址换成里面的编号", &gofeed.Item{GUID: page, Link: dl}, "843981"},
		{"没有 guid 时按链接", &gofeed.Item{Link: page}, "843981"},
		{"只有附件里的下载地址", &gofeed.Item{GUID: "https://totheglory.im/x", Enclosures: []*gofeed.Enclosure{nil, {URL: dl}}}, "843981"},
		{"info hash 的 guid 取 details.php 里的编号", &gofeed.Item{GUID: ssHashGUID, Link: "https://totheglory.im/details.php?id=843981&hit=1"}, "843981"},
		{"打包下载不认", &gofeed.Item{GUID: ssHashGUID, Link: "https://totheglory.im/dl/843981/zip/4593"}, ssHashGUID},
		{"别的域名上的链接不认", &gofeed.Item{GUID: "https://totheglory.im/x", Link: "https://elsewhere.invalid/t/7/"}, "https://totheglory.im/x"},
	}
	for _, c := range cases {
		assert.Equal(t, c.want, rssItemGUID(ttg, c.item), c.name)
	}
}

// TTG 用 Cookie 读种子页（/t/{id}/）：过滤规则测试经站点驱动的 TorrentDetailFetcher 取得到标题、体积与免费。
func TestGetTorrentDetailForTest_TTGSchema(t *testing.T) {
	db := setupDB(t)
	t.Cleanup(func() { global.GlobalDB = nil })

	var gotPath, gotCookie string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath, gotCookie = r.URL.Path, r.Header.Get("Cookie")
		_, _ = w.Write([]byte(`<html><head><title>TTG :: 种子详情</title></head><body>
			<a href="/logout.php">退出</a>
			<h1>TTG.Show.S01.1080p-GRP [示例剧集]</h1>
			<table><tbody>
			<tr><td class="heading">简述</td><td><div id="kt_d">简介<br><img class="topic" src="/pic/ico_free.gif"> <font color="red">本种子限时不计流量（Freeleech）下载！到期时间为2099-01-02 03:04</font></div></td></tr>
			<tr><td class="heading">尺寸</td><td>2.50 GB (2,684,354,560 字节)</td></tr>
			</tbody></table></body></html>`))
	}))
	t.Cleanup(srv.Close)

	require.NoError(t, core.NewConfigStore(db).UpsertSiteWithRSS(models.SiteGroup("ttg"), models.SiteConfig{
		Enabled: boolPtrPS(true), AuthMethod: "cookie", Cookie: "uid=1; pass=x", APIUrl: srv.URL,
	}))

	item := &gofeed.Item{Title: "fallback", GUID: "42", Link: srv.URL + "/t/42/"}
	res, err := GetTorrentDetailForTest(context.Background(), models.SiteGroup("ttg"), item)
	require.NoError(t, err)
	require.NotNil(t, res)
	assert.False(t, res.DetailMissing)
	assert.Equal(t, "TTG.Show.S01.1080p-GRP [示例剧集]", res.Title)
	assert.True(t, res.IsFree)
	assert.Equal(t, int64(2_684_354_560), res.SizeBytes)
	assert.Equal(t, "/t/42/", gotPath)
	assert.Equal(t, "uid=1; pass=x", gotCookie)
}

// TTG 的 RSS 附件是 /dl/{id}/{passkey}：下载出错时错误文本（会写进日志）里不能有 passkey。
func TestAttemptDownload_RedactsPathPasskey(t *testing.T) {
	const passkey = "0123456789abcdef0123456789abcdef"
	srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	addr := srv.URL
	srv.Close() // 关掉以后请求被拒，错误里带着完整地址

	_, err := attemptDownload("ttg", addr+"/dl/843981/"+passkey, "fixture", t.TempDir())
	require.Error(t, err)
	assert.NotContains(t, err.Error(), passkey)
	assert.Contains(t, err.Error(), "/dl/843981/***")
}
