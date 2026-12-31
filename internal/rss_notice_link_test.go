package internal

import (
	"context"
	"fmt"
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

// noticeCapture 记下 RSS 管线交给通知的每一条「全部」通知。
type noticeCapture struct {
	mu      sync.Mutex
	notices []RSSItemNotice
}

func (c *noticeCapture) NotifyNewItem(_ context.Context, ev RSSItemNotice) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.notices = append(c.notices, ev)
	return nil
}

func (c *noticeCapture) NotifyFilteredItem(context.Context, RSSFilteredNotice) error { return nil }

// torrentleechFake 是站点分组为 torrentleech 的 unifiedFake：pt-tools 没有这个站点的定义。
type torrentleechFake struct{ *unifiedFake }

func (torrentleechFake) SiteGroup() models.SiteGroup { return models.SiteGroup("torrentleech") }

// 「全部」通知的链接是种子详情页，不是 RSS 条目的 <link> 或附件：IPTorrents 的 <link> 与附件是带 torrent_pass 的下载地址，
// NexusPHP 的订阅选了下载链接时带 passkey，TorrentLeech 把 rsskey 写在下载地址的路径里。详情页按站点定义与种子编号拼，
// 地址用站点设置里的；没有站点定义时拼不出，guid 也没法确认在站点主机上，不给链接。
func TestFetchUnified_AllNoticeLinksToDetailPage(t *testing.T) {
	nexusDL := "https://springsunday.net/download.php?id=4242&passkey=FAKE_TEST_PASSKEY"
	tlDL := "https://www.torrentleech.org/rss/download/123/FAKE_TEST_RSSKEY/a.torrent"
	cases := []struct {
		name    string
		site    func(*unifiedFake) UnifiedPTSite
		apiURL  string
		item    string
		wantID  string
		wantURL string
		secret  string
	}{
		{
			name:    "IPTorrents",
			site:    func(f *unifiedFake) UnifiedPTSite { return iptorrentsFake{f} },
			item:    iptRSSItem("9900123", "Fixture.Show.S01.2160p-FIXTURE"),
			wantID:  "9900123",
			wantURL: "https://iptorrents.com/t/9900123",
			secret:  "FAKE_TEST_PASS",
		},
		{
			name: "NexusPHP 下载链接带 passkey",
			site: func(f *unifiedFake) UnifiedPTSite { return f },
			item: fmt.Sprintf(`<item><title>Fixture.Movie</title><link>%s</link>`+
				`<guid isPermaLink="false">0123456789abcdef0123456789abcdef01234567</guid>`+
				`<enclosure url="%s" type="application/x-bittorrent"/></item>`, nexusDL, nexusDL),
			wantID:  "4242",
			wantURL: "https://springsunday.net/details.php?id=4242",
			secret:  "FAKE_TEST_PASSKEY",
		},
		{
			name:   "NexusPHP 用站点设置里的地址",
			site:   func(f *unifiedFake) UnifiedPTSite { return f },
			apiURL: "https://hdcmct.org/",
			item: fmt.Sprintf(`<item><title>Fixture.Movie</title><link>%s</link>`+
				`<guid isPermaLink="false">0123456789abcdef0123456789abcdef01234567</guid></item>`, nexusDL),
			wantID:  "4242",
			wantURL: "https://hdcmct.org/details.php?id=4242",
			secret:  "FAKE_TEST_PASSKEY",
		},
		{
			name: "TorrentLeech 没有站点定义",
			site: func(f *unifiedFake) UnifiedPTSite { return torrentleechFake{f} },
			item: fmt.Sprintf(`<item><title>Fixture.TL</title><link>%s</link>`+
				`<guid>https://www.torrentleech.org/torrent/123</guid>`+
				`<enclosure url="%s" type="application/x-bittorrent"/></item>`, tlDL, tlDL),
			wantID:  "123",
			wantURL: "",
			secret:  "FAKE_TEST_RSSKEY",
		},
		{
			// <link> 取不到编号时退回 guid：guid 是带 passkey 的下载地址，只取里面的种子编号
			name: "NexusPHP 没有 <link>，guid 是带 passkey 的下载地址",
			site: func(f *unifiedFake) UnifiedPTSite { return f },
			item: `<item><title>Fixture.Movie</title>` +
				`<guid isPermaLink="false">https://springsunday.net/download.php?id=14&amp;passkey=FAKE_TEST_PASSKEY</guid>` +
				`<enclosure url="https://springsunday.net/download.php?id=14&amp;passkey=FAKE_TEST_PASSKEY" type="application/x-bittorrent"/></item>`,
			wantID:  "14",
			wantURL: "https://springsunday.net/details.php?id=14",
			secret:  "FAKE_TEST_PASSKEY",
		},
		{
			name: "NexusPHP <link> 里没有编号，guid 是带 passkey 的下载地址",
			site: func(f *unifiedFake) UnifiedPTSite { return f },
			item: `<item><title>Fixture.Movie</title><link>https://springsunday.net/torrents.php</link>` +
				`<guid isPermaLink="false">https://springsunday.net/download.php?id=16&amp;passkey=FAKE_TEST_PASSKEY</guid></item>`,
			wantID:  "16",
			wantURL: "https://springsunday.net/details.php?id=16",
			secret:  "FAKE_TEST_PASSKEY",
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			db := setupDB(t)
			t.Cleanup(func() { global.GlobalDB = nil })
			if c.apiURL != "" {
				require.NoError(t, core.NewConfigStore(db).UpsertSiteWithRSS(models.SiteGroup("springsunday"), models.SiteConfig{
					Enabled: boolPtrIX(true), AuthMethod: "cookie", Cookie: "c=1", APIUrl: c.apiURL,
				}))
			}
			n := &noticeCapture{}
			SetRSSNotifier(n)
			t.Cleanup(func() { SetRSSNotifier(nil) })

			srv := feedServerUnified(t, rssBody(c.item))
			site := c.site(&unifiedFake{
				enabled: true,
				detail:  &v2.TorrentItem{ID: c.wantID, Title: "Fixture", DiscountLevel: v2.DiscountNone, SizeBytes: 1024},
			})
			require.NoError(t, FetchAndDownloadFreeRSSUnified(context.Background(), site,
				models.RSSConfig{ID: 7, Name: "r", URL: srv.URL, Tag: "movie", NotifyMode: "all", NotifyConfIDs: "[1]"}))

			n.mu.Lock()
			defer n.mu.Unlock()
			require.Len(t, n.notices, 1)
			got := n.notices[0]
			assert.Equal(t, c.wantID, got.TorrentID)
			assert.Equal(t, c.wantURL, got.DetailURL)
			assert.NotContains(t, got.DetailURL, c.secret)
			assert.NotContains(t, got.TorrentID, c.secret)
		})
	}
}

// guid 是站点上的详情页地址时，拼不出详情页的架构用它；guid 带疑似凭据的参数、是下载地址，或者不在站点主机上时不用。
func TestRSSNoticeDetailURL_GUIDFallback(t *testing.T) {
	rousi := &v2.SiteDefinition{ID: "rousi", Schema: v2.SchemaRousi, URLs: []string{"https://rousi.example.com/"}}
	page := "https://rousi.example.com/torrent/2b0c3f1e-0000-4000-8000-000000000001"
	cases := []struct {
		guid string
		want string
	}{
		{page, page},
		{page + "?passkey=FAKE_TEST_PASSKEY", ""},
		{"https://rousi.example.com/api/torrent/1/download?token=FAKE", ""},
		{"https://evil.example.net/torrent/1", ""},
		{"2b0c3f1e-0000-4000-8000-000000000001", ""},
	}
	for _, c := range cases {
		item := &gofeed.Item{GUID: c.guid, Link: "https://rousi.example.com/api/torrent/1/download?token=FAKE"}
		assert.Equal(t, c.want, rssNoticeDetailURL(rousi, "", item, "1"), c.guid)
	}
	assert.Empty(t, rssNoticeDetailURL(nil, "", nil, "1"))
}

// 通知用的种子编号先从 <link> 取，取不到再看 guid。guid 不是地址时原样用；是地址时只取里面的种子编号（站点主机上不带凭据的
// 详情页原样用），取不到就是空（不发通知），带凭据的地址不会原样当编号。同一条目两次取到的相同（编号是去重唯一键的一部分）。
func TestRSSNoticeTorrentID(t *testing.T) {
	const secret = "FAKE_TEST_PASSKEY"
	ssd := v2.GetDefinitionRegistry().GetOrDefault("springsunday")
	require.NotNil(t, ssd)
	rousi := &v2.SiteDefinition{ID: "rousi", Schema: v2.SchemaRousi, URLs: []string{"https://rousi.example.com/"}}
	rousiPage := "https://rousi.example.com/torrent/2b0c3f1e-0000-4000-8000-000000000001"
	cases := []struct {
		name string
		def  *v2.SiteDefinition
		link string
		guid string
		want string
	}{
		{"<link> 里的 id=", ssd, "https://springsunday.net/details.php?id=7", "https://springsunday.net/download.php?id=8&passkey=" + secret, "7"},
		{"guid 是纯数字编号", ssd, "", "300101", "300101"},
		{"guid 是 info hash", ssd, "", "0123456789abcdef0123456789abcdef01234567", "0123456789abcdef0123456789abcdef01234567"},
		{"没有 <link> 也没有 guid", ssd, "", "", ""},
		{"没有 <link>，guid 是带 passkey 的下载地址", ssd, "", "https://springsunday.net/download.php?id=14&passkey=" + secret, "14"},
		{"<link> 是列表页，guid 是带 passkey 的下载地址", ssd, "https://springsunday.net/torrents.php", "https://springsunday.net/download.php?id=16&passkey=" + secret, "16"},
		{"guid 是相对的下载地址", ssd, "", "download.php?id=31&passkey=" + secret, "31"},
		{"guid 是站点上不带凭据的详情页", ssd, "", "https://springsunday.net/details.php?id=21", "https://springsunday.net/details.php?id=21"},
		{"guid 是只带 passkey 的订阅地址", ssd, "", "https://springsunday.net/torrentrss.php?passkey=" + secret, ""},
		{"Rousi guid 是带 passkey 的下载地址", rousi, rousiPage, "https://rousi.example.com/api/torrent/2b0c3f1e/download?passkey=" + secret, ""},
		{"Rousi guid 是详情页", rousi, "", rousiPage, rousiPage},
		{"没有站点定义，rsskey 在路径里", nil, "", "https://www.torrentleech.org/rss/download/123/" + secret + "/a.torrent", "123"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			item := &gofeed.Item{Link: c.link, GUID: c.guid}
			got := rssNoticeTorrentID(c.def, item)
			assert.Equal(t, c.want, got)
			assert.NotContains(t, got, secret)
			assert.Equal(t, got, rssNoticeTorrentID(c.def, item), "同一条目两次取到的编号要相同")
		})
	}
	assert.Empty(t, rssNoticeTorrentID(ssd, nil))
}

// guid 是地址、<link> 与 guid 里都取不到种子编号时不发「全部」通知：整条地址可能带凭据，不能当编号发出去。
func TestFetchUnified_AllNoticeSkipsGUIDWithoutTorrentID(t *testing.T) {
	setupDB(t)
	t.Cleanup(func() { global.GlobalDB = nil })
	n := &noticeCapture{}
	SetRSSNotifier(n)
	t.Cleanup(func() { SetRSSNotifier(nil) })

	item := `<item><title>Fixture.Movie</title><link>https://springsunday.net/torrents.php</link>` +
		`<guid isPermaLink="false">https://springsunday.net/torrentrss.php?passkey=FAKE_TEST_PASSKEY</guid></item>`
	srv := feedServerUnified(t, rssBody(item))
	site := &unifiedFake{
		enabled: true,
		detail:  &v2.TorrentItem{ID: "1", Title: "Fixture", DiscountLevel: v2.DiscountNone, SizeBytes: 1024},
	}
	require.NoError(t, FetchAndDownloadFreeRSSUnified(context.Background(), site,
		models.RSSConfig{ID: 7, Name: "r", URL: srv.URL, Tag: "movie", NotifyMode: "all", NotifyConfIDs: "[1]"}))

	n.mu.Lock()
	defer n.mu.Unlock()
	assert.Empty(t, n.notices)
	assert.Equal(t, int32(1), site.detailCalls.Load(), "不发通知不影响后面读详情")
}
