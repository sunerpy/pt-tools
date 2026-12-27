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

// TorrentLeech 的 RSS 条目（2026-12 实际采集）：guid 是详情页地址 https://www.torrentleech.org/torrent/{id}，
// link 是带个人 RSS key 的直接下载地址 /rss/download/{id}/{rsskey}/{filename}，没有 enclosure；pubDate 带 +0000。
// 文件名里可能有 /（实测有 FLAC 16/44.1）；guid 是编号时照用。没有 guid 时依次从 guid、<link> 与附件里认编号。
func TestRSSItemGUID_TorrentLeech(t *testing.T) {
	tl, ok := v2.GetDefinitionRegistry().Get("torrentleech")
	require.True(t, ok)
	require.Equal(t, v2.SchemaTorrentLeech, tl.Schema)
	const (
		page     = "https://torrentleech.me/torrent/9900001"
		dl       = "https://torrentleech.me/download/9900001/Fixture.Release.torrent"
		rss      = "https://rss.torrentleech.org/rss/download/9900001/FAKE_TEST_RSSKEY/Fixture.Release.torrent"
		rssSlash = "https://www.torrentleech.org/rss/download/9900003/FAKE_TEST_RSSKEY/Fixture.Collection.FLAC.16/44.1.FIXTURE.torrent"
		hash     = "0123456789abcdef0123456789abcdef01234567"
	)
	cases := []struct {
		name string
		item *gofeed.Item
		want string
	}{
		{"已经是编号的不动", &gofeed.Item{GUID: "9900001", Link: page}, "9900001"},
		{"种子页地址换成里面的编号", &gofeed.Item{GUID: page, Link: dl}, "9900001"},
		{"没有 guid 时按链接", &gofeed.Item{Link: page}, "9900001"},
		{"附件里的 RSS 下载地址", &gofeed.Item{GUID: hash, Enclosures: []*gofeed.Enclosure{nil, {URL: rss}}}, "9900001"},
		{"没有 guid、只有带斜杠文件名的 RSS 下载地址", &gofeed.Item{Link: rssSlash}, "9900003"},
		{"info hash 的 guid 取 link 里的编号", &gofeed.Item{GUID: hash, Link: dl}, "9900001"},
		{"别的域名上的链接不认", &gofeed.Item{GUID: "https://torrentleech.me/x", Link: "https://elsewhere.invalid/torrent/7"}, "https://torrentleech.me/x"},
	}
	for _, c := range cases {
		assert.Equal(t, c.want, rssItemGUID(tl, c.item), c.name)
	}
	assert.Empty(t, rssItemGUID(tl, nil))
}

// 用实际 RSS 的条目结构（字段与 pubDate 格式照采集，值全部替换成示例）验证 gofeed 解析后
// guid 能取出编号，link 是可直接下载的地址。
func TestRSSItemGUID_TorrentLeechFeedShape(t *testing.T) {
	tl, ok := v2.GetDefinitionRegistry().Get("torrentleech")
	require.True(t, ok)
	const feed = `<?xml version="1.0" encoding="utf-8"?>
<rss version="2.0" xmlns:atom="http://www.w3.org/2005/Atom"><channel>
<title>TorrentLeech</title>
<link>https://www.torrentleech.org</link>
<description>The latest torrents from TorrentLeech.org</description>
<language>en</language><ttl>5</ttl>
<item>
  <title>Fixture Show S01 1080p WEB-DL</title>
  <pubDate>Sat, 26 Dec 2026 14:18:26 +0000</pubDate>
  <category>Episodes HD</category>
  <guid>https://www.torrentleech.org/torrent/9900002</guid>
  <comments>https://www.torrentleech.org/torrent/9900002#comments</comments>
  <link>https://www.torrentleech.org/rss/download/9900002/FAKE_TEST_RSSKEY/Fixture.Show.S01.1080p.WEB-DL.torrent</link>
  <description>Category: Episodes HD - Seeders: 0 - Leechers: 0</description>
</item>
<item>
  <title>Fixture Collection FLAC 16/44.1</title>
  <pubDate>Sat, 26 Dec 2026 14:17:17 +0000</pubDate>
  <category>Audio</category>
  <guid>https://www.torrentleech.org/torrent/9900003</guid>
  <comments>https://www.torrentleech.org/torrent/9900003#comments</comments>
  <link>https://www.torrentleech.org/rss/download/9900003/FAKE_TEST_RSSKEY/Fixture.Collection.FLAC.16/44.1.FIXTURE.torrent</link>
  <description>Category: Audio - Seeders: 3 - Leechers: 1</description>
</item>
</channel></rss>`
	parsed, err := gofeed.NewParser().ParseString(feed)
	require.NoError(t, err)
	require.Len(t, parsed.Items, 2)
	first := parsed.Items[0]
	require.NotNil(t, first.PublishedParsed)
	assert.Equal(t, int64(1798294706), first.PublishedParsed.UTC().Unix(), "pubDate 里带 +0000，按 UTC 解析")
	assert.Equal(t, "9900002", rssItemGUID(tl, first))
	assert.Equal(t, "https://www.torrentleech.org/rss/download/9900002/FAKE_TEST_RSSKEY/Fixture.Show.S01.1080p.WEB-DL.torrent", first.Link)
	second := parsed.Items[1]
	assert.Equal(t, "9900003", rssItemGUID(tl, second))
	assert.Contains(t, second.Link, "/44.1.")
}

// TorrentLeech 用 Cookie 读 /torrent/{id}：过滤规则测试经站点驱动的 TorrentDetailFetcher 取得到标题、体积与免费。
func TestGetTorrentDetailForTest_TorrentLeechSchema(t *testing.T) {
	db := setupDB(t)
	t.Cleanup(func() { global.GlobalDB = nil })

	var gotPath, gotCookie string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath, gotCookie = r.URL.Path, r.Header.Get("Cookie")
		_, _ = w.Write([]byte(`<html><head><title>Torrent Details for Fixture Show :: TorrentLeech</title></head><body>
<h2 id="torrentnameid">Fixture Show S01 1080p WEB-DL <span class="label labelfreeleech">FREELEECH</span></h2>
<table><tbody>
<tr><td class="description">Category</td><td><a href="/torrents/browse/index/categories/27">BoxSets</a></td></tr>
<tr><td class="description">Added</td><td>Saturday 26th December 2026 12:42:34 PM</td></tr>
<tr><td class="description">Size</td><td>31.27 GB</td></tr>
<tr><td class="description">Tags</td><td><span class="tag label label-info">FREELEECH</span></td></tr>
</tbody></table>
<input type="hidden" name="torrentID" value="9900002">
<a id="detailsDownloadButton" title="Download Torrent" href="/download/9900002/Fixture.Show.S01.1080p.WEB-DL.torrent">Download Torrent</a>
</body></html>`))
	}))
	t.Cleanup(srv.Close)

	require.NoError(t, core.NewConfigStore(db).UpsertSiteWithRSS(models.SiteGroup("torrentleech"), models.SiteConfig{
		Enabled: boolPtrPS(true), AuthMethod: "cookie", Cookie: "PHPSESSID=FAKE_TEST_SESSION", APIUrl: srv.URL,
	}))

	item := &gofeed.Item{Title: "fallback", GUID: "9900002", Link: srv.URL + "/torrent/9900002"}
	res, err := GetTorrentDetailForTest(context.Background(), models.SiteGroup("torrentleech"), item)
	require.NoError(t, err)
	require.NotNil(t, res)
	assert.False(t, res.DetailMissing)
	assert.Equal(t, "Fixture Show S01 1080p WEB-DL", res.Title)
	assert.True(t, res.IsFree)
	assert.Equal(t, int64(33575906836), res.SizeBytes)
	assert.Equal(t, "/torrent/9900002", gotPath)
	assert.Equal(t, "PHPSESSID=FAKE_TEST_SESSION", gotCookie)
}
