package internal

import (
	"context"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/mmcdole/gofeed"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/sunerpy/pt-tools/core"
	"github.com/sunerpy/pt-tools/global"
	"github.com/sunerpy/pt-tools/models"
	v2 "github.com/sunerpy/pt-tools/site/v2"
)

// 改过路由的 NexusPHP 站点（HDCiTY，issue #1078，订阅格式没有核实）：guid 是种子编号时照用；不是时（info hash、种子页地址）
// 从链接、附件里按定义的路由取编号（/t-{id}、/download?id=），记录与暂存文件按站点的种子编号对得上。没写路由的站点不动
func TestRSSItemGUID_NexusRoutes(t *testing.T) {
	routed := &v2.SiteDefinition{
		ID: "routed", Schema: v2.SchemaNexusPHP, URLs: []string{"https://routed.example/"},
		NexusRoutes: &v2.NexusPHPRoutes{DetailPath: "/t-{id}", DownloadPath: "/download"},
	}
	cases := []struct {
		name string
		item *gofeed.Item
		want string
	}{
		{"已经是编号的不动", &gofeed.Item{GUID: "300357", Link: "https://routed.example/t-300357"}, "300357"},
		{"info hash 的 guid 取种子页里的编号", &gofeed.Item{GUID: ssHashGUID, Link: "https://routed.example/t-300357"}, "300357"},
		{"只有附件里的下载地址", &gofeed.Item{GUID: ssHashGUID, Enclosures: []*gofeed.Enclosure{{URL: "https://routed.example/download?id=300357&passkey=x"}}}, "300357"},
		{"guid 是种子页地址", &gofeed.Item{GUID: "https://routed.example/t-300357"}, "300357"},
		{"别的域名上的链接不认", &gofeed.Item{GUID: ssHashGUID, Link: "https://elsewhere.invalid/t-7"}, ssHashGUID},
		// 取详情按 <link>（下载地址从详情页的「种子操作」按钮取），入库的编号也按 <link>，两边对得上
		{"附件与链接对不上时按链接", &gofeed.Item{
			GUID: ssHashGUID, Link: "https://routed.example/t-111",
			Enclosures: []*gofeed.Enclosure{{URL: "https://routed.example/download?id=222&cuhash=x"}},
		}, "111"},
		{"种子页地址带 id 参数时按路由", &gofeed.Item{GUID: ssHashGUID, Link: "https://routed.example/t-101?id=202"}, "101"},
	}
	for _, c := range cases {
		assert.Equal(t, c.want, rssItemGUID(routed, c.item), c.name)
	}

	plain := &v2.SiteDefinition{ID: "plain", Schema: v2.SchemaNexusPHP, URLs: []string{"https://plain.example/"}}
	item := &gofeed.Item{GUID: ssHashGUID, Link: "https://plain.example/details.php?id=5"}
	assert.Equal(t, ssHashGUID, rssItemGUID(plain, item), "没写路由的 NexusPHP 站点照旧用 guid")
}

// RSS 条目的种子编号（详情编号、通知、交给订阅的编号）：改过路由的站点按路由认，和 rssItemGUID 一致；别的站点照旧取 ?id=
func TestTorrentRefFor_NexusRoutes(t *testing.T) {
	routed := &v2.SiteDefinition{
		ID: "routed", Schema: v2.SchemaNexusPHP, URLs: []string{"https://routed.example/"},
		NexusRoutes: &v2.NexusPHPRoutes{DetailPath: "/t-{id}", DownloadPath: "/download"},
	}
	item := &gofeed.Item{GUID: ssHashGUID, Link: "https://routed.example/t-101?id=202"}
	assert.Equal(t, "101", torrentRefFor(routed, item))
	assert.Equal(t, rssItemGUID(routed, item), torrentRefFor(routed, item), "入库编号与详情编号一致")
	assert.Equal(t, "202", torrentRefFor(nil, item), "没有定义时照旧取 ?id=")
	plain := &v2.SiteDefinition{ID: "plain", Schema: v2.SchemaNexusPHP, URLs: []string{"https://plain.example/"}}
	assert.Equal(t, "5", torrentRefFor(plain, &gofeed.Item{Link: "https://plain.example/details.php?id=5"}))
	assert.Equal(t, "", torrentRefFor(routed, nil))

	// 整理过的 guid 是纯数字时就用它（记录的编号），不看 <link>；别的主机上的同形链接不认
	assert.Equal(t, "111", torrentRefFor(routed, &gofeed.Item{GUID: "111", Link: "https://routed.example/t-222"}))
	assert.Equal(t, "", torrentRefFor(routed, &gofeed.Item{GUID: ssHashGUID, Link: "https://elsewhere.invalid/t-7"}))
}

// RSS 通知用的种子编号（rssNoticeTorrentID）在改过路由的站点上跟 torrentRefFor 一致：按站点自己的种子页认，
// guid 是同可注册域名下别的主机上的同形地址时不按通用取法取编号，这条不发通知
func TestRSSNoticeTorrentID_NexusRoutes(t *testing.T) {
	routed := &v2.SiteDefinition{
		ID: "routed", Schema: v2.SchemaNexusPHP, URLs: []string{"https://routed.example/"},
		NexusRoutes: &v2.NexusPHPRoutes{DetailPath: "/t-{id}", DownloadPath: "/download"},
	}
	cases := []struct {
		name string
		item *gofeed.Item
		want string
	}{
		{"种子页带 id 参数时按路由", &gofeed.Item{GUID: ssHashGUID, Link: "https://routed.example/t-101?id=202"}, "101"},
		{"整理过的纯数字 guid", &gofeed.Item{GUID: "111", Link: "https://routed.example/t-222"}, "111"},
		{"guid 是站点的种子页", &gofeed.Item{GUID: "https://routed.example/t-300357"}, "300357"},
		{"guid 是别的主机上的同形地址", &gofeed.Item{GUID: "https://static.routed.example/files/9?id=9"}, ""},
		{"认不出编号时照旧用不是地址的 guid", &gofeed.Item{GUID: ssHashGUID, Link: "https://elsewhere.invalid/t-7"}, ssHashGUID},
	}
	for _, c := range cases {
		assert.Equal(t, c.want, rssNoticeTorrentID(routed, c.item), c.name)
	}
}

// hdcityFake 是站点分组为 hdcity 的 unifiedFake：RSS 按 HDCiTY 的站点定义（改过路由）认条目的编号，
// 并记下按编号下载（DownloadTorrentByID）的编号。
type hdcityFake struct {
	*unifiedFake
	mu      sync.Mutex
	byID    []string
	byIDErr error
	seen    []gofeed.Item // 取详情时收到的条目（看 <link>、附件是不是已经换掉）
}

func (f *hdcityFake) GetTorrentDetailsContext(_ context.Context, item *gofeed.Item) (*v2.TorrentItem, error) {
	f.mu.Lock()
	f.seen = append(f.seen, *item)
	f.mu.Unlock()
	return f.GetTorrentDetails(item)
}

func (*hdcityFake) SiteGroup() models.SiteGroup { return models.SiteGroup("hdcity") }

func (f *hdcityFake) DownloadTorrentByID(_ context.Context, torrentID, title, downloadDir string) (string, error) {
	f.mu.Lock()
	f.byID = append(f.byID, torrentID)
	f.mu.Unlock()
	if f.byIDErr != nil {
		return "", f.byIDErr
	}
	return writeTorrentFile([]byte(testTorrentFile), 0, title, downloadDir)
}

func (f *hdcityFake) ids() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.byID...)
}

// testTorrentFile 是最小的合法种子文件（示例值）。
const testTorrentFile = "d8:announce14:http://tr.test4:infod6:lengthi1e4:name1:a12:piece lengthi16384e6:pieces20:aaaaaaaaaaaaaaaaaaaaee"

// 整条 RSS 流程（1.7.0 发布前评审第四轮）：改过路由的站点按记录的编号经站点下载，不用 RSS 给的地址（附件指向
// 另一个种子时下的仍是这一条）；认不出编号时不下载
func TestFetchUnified_RoutedSiteDownloadsByID(t *testing.T) {
	db := setupDB(t)
	t.Cleanup(func() { global.GlobalDB = nil })
	free := &v2.TorrentItem{ID: "300357", Title: "Demo.2006.1080p", DiscountLevel: v2.DiscountFree, SizeBytes: 1024}
	item := `<item><title>Demo.2006.1080p</title><link>https://hdcity.city/t-300357</link>` +
		`<guid isPermaLink="false">300357</guid>` +
		`<enclosure url="https://hdcity.city/download?id=999&amp;cuhash=FAKE_CUHASH" type="application/x-bittorrent" /></item>`

	site := &hdcityFake{unifiedFake: &unifiedFake{enabled: true, writeFile: true, detail: free}}
	require.NoError(t, FetchAndDownloadFreeRSSUnified(context.Background(), site,
		models.RSSConfig{Name: "r", URL: feedServerUnified(t, rssBody(item)).URL, Tag: "tv"}))
	assert.Equal(t, []string{"300357"}, site.ids(), "按记录的编号下载")
	assert.Zero(t, site.downloadCalls.Load(), "不用 RSS 给的地址")
	ti, err := db.GetTorrentBySiteAndID("hdcity", "300357")
	require.NoError(t, err)
	require.NotNil(t, ti)
	assert.True(t, ti.IsDownloaded)

	unknown := `<item><title>Unknown</title><link>https://elsewhere.invalid/t-7</link>` +
		`<guid isPermaLink="false">` + ssHashGUID + `</guid></item>`
	site2 := &hdcityFake{unifiedFake: &unifiedFake{enabled: true, writeFile: true, detail: free}}
	require.NoError(t, FetchAndDownloadFreeRSSUnified(context.Background(), site2,
		models.RSSConfig{Name: "r2", URL: feedServerUnified(t, rssBody(unknown)).URL, Tag: "tv"}))
	assert.Empty(t, site2.ids(), "认不出编号：不下载")
	assert.Zero(t, site2.downloadCalls.Load())
	assert.Zero(t, site2.detailCalls.Load(), "认不出编号：不取详情（guid 可能是带凭据的地址，不进日志）")
	byHash, err := db.GetTorrentBySiteAndID("hdcity", ssHashGUID)
	require.NoError(t, err)
	assert.Nil(t, byHash, "认不出编号：不入库、不通知")
}

// UnifiedSiteImpl.DownloadTorrentByID 走真的 HDCiTY 驱动：先取 /t-<id>，再按「种子操作」按钮带 Cookie 下载、写文件
func TestUnifiedSite_DownloadTorrentByID_HDCity(t *testing.T) {
	db := setupDB(t)
	t.Cleanup(func() { global.GlobalDB = nil })
	var mu sync.Mutex
	var paths []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		paths = append(paths, r.URL.Path+"?"+r.URL.RawQuery+" cookie="+r.Header.Get("Cookie"))
		mu.Unlock()
		switch r.URL.Path {
		case "/t-300357":
			_, _ = w.Write([]byte(`<html><body><a href="logout">退出</a>` +
				`<div class="block"><div class="blocktitle">种子操作  [100%]</div><div class="blockcontent">` +
				`<a href="download?id=300357&amp;cuhash=FAKE_CUHASH">下载种子</a></div></div>` +
				`<input type="hidden" name="detail_torrent_id" value="300357" /></body></html>`))
		case "/download":
			w.Header().Set("Content-Type", "application/x-bittorrent")
			_, _ = w.Write([]byte(testTorrentFile))
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	require.NoError(t, core.NewConfigStore(db).UpsertSiteWithRSS(models.SiteGroup("hdcity"), models.SiteConfig{
		Enabled: boolPtrPS(true), AuthMethod: "cookie", Cookie: "c_secure_pass=FAKE", APIUrl: srv.URL,
	}))
	live, err := NewUnifiedSiteImpl(context.Background(), models.SiteGroup("hdcity"))
	require.NoError(t, err)
	dir := t.TempDir()
	hash, err := live.DownloadTorrentByID(context.Background(), "300357", "hdcity-300357", dir)
	require.NoError(t, err)
	assert.Len(t, hash, 40)
	assert.FileExists(t, filepath.Join(dir, "hdcity-300357.torrent"))
	mu.Lock()
	defer mu.Unlock()
	require.Len(t, paths, 2)
	assert.Equal(t, "/t-300357?", strings.SplitN(paths[0], " ", 2)[0])
	assert.Equal(t, "/download?id=300357&cuhash=FAKE_CUHASH cookie=c_secure_pass=FAKE", paths[1])
}

// DownloadTorrentByID 的失败分支：站点没启用、限速等待被取消、站点返回错误（不写文件）
func TestUnifiedSite_DownloadTorrentByID_Errors(t *testing.T) {
	db := setupDB(t)
	t.Cleanup(func() { global.GlobalDB = nil })
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNotFound)
	}))
	t.Cleanup(srv.Close)
	store := core.NewConfigStore(db)
	require.NoError(t, store.UpsertSiteWithRSS(models.SiteGroup("hdcity"), models.SiteConfig{
		Enabled: boolPtrPS(true), AuthMethod: "cookie", Cookie: "c_secure_pass=FAKE", APIUrl: srv.URL,
	}))
	live, err := NewUnifiedSiteImpl(context.Background(), models.SiteGroup("hdcity"))
	require.NoError(t, err)
	dir := t.TempDir()

	_, err = live.DownloadTorrentByID(context.Background(), "300357", "hdcity-300357", dir)
	require.Error(t, err, "站点返回 404")
	assert.NoFileExists(t, filepath.Join(dir, "hdcity-300357.torrent"))

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err = live.DownloadTorrentByID(ctx, "300357", "hdcity-300357", dir)
	require.Error(t, err, "限速等待被取消")

	require.NoError(t, store.UpsertSiteWithRSS(models.SiteGroup("hdcity"), models.SiteConfig{
		Enabled: boolPtrPS(false), AuthMethod: "cookie", Cookie: "c_secure_pass=FAKE", APIUrl: srv.URL,
	}))
	_, err = live.DownloadTorrentByID(context.Background(), "300357", "hdcity-300357", dir)
	require.Error(t, err, "站点没启用")
}

// 改过路由的站点入队前：<link> 换成站点自己的种子页、去掉附件（RSS 给的地址可能带 cuhash、passkey，不进通知、日志和库）；
// 只有 guid（完整的种子页地址）的条目也认（第七轮评审）
func TestFetchUnified_RoutedSiteCanonicalLink(t *testing.T) {
	db := setupDB(t)
	t.Cleanup(func() { global.GlobalDB = nil })
	free := &v2.TorrentItem{ID: "300357", Title: "Demo", DiscountLevel: v2.DiscountFree, SizeBytes: 1024}
	items := `<item><title>A</title><link>https://hdcity.city/download?id=300357&amp;cuhash=SECRETCU0700</link>` +
		`<guid isPermaLink="false"> 300357 </guid>` +
		`<enclosure url="https://hdcity.city/download?id=300357&amp;passkey=SECRETPK0701" type="application/x-bittorrent" /></item>` +
		`<item><title>B</title><guid isPermaLink="true">https://hdcity.city/t-300358</guid></item>`
	site := &hdcityFake{unifiedFake: &unifiedFake{enabled: true, writeFile: true, detail: free}}
	require.NoError(t, FetchAndDownloadFreeRSSUnified(context.Background(), site,
		models.RSSConfig{Name: "r", URL: feedServerUnified(t, rssBody(items)).URL, Tag: "tv"}))
	site.mu.Lock()
	defer site.mu.Unlock()
	require.Len(t, site.seen, 2)
	links := map[string]string{}
	for _, it := range site.seen {
		links[it.GUID] = it.Link
		assert.Empty(t, it.Enclosures, it.GUID)
		assert.Empty(t, it.Links, it.GUID)
		assert.NotContains(t, it.Link, "SECRET", it.GUID)
	}
	assert.Equal(t, "https://hdcity.city/t-300357", links["300357"], "guid 两头的空白去掉，<link> 换成种子页")
	assert.Equal(t, "https://hdcity.city/t-300358", links["300358"], "只有 guid 的条目也认")
	ti, err := db.GetTorrentBySiteAndID("hdcity", "300357")
	require.NoError(t, err)
	require.NotNil(t, ti)
}
