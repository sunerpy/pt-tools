package internal

import (
	"testing"

	"github.com/mmcdole/gofeed"
	"github.com/stretchr/testify/assert"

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
}
