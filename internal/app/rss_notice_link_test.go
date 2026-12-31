package app

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/mmcdole/gofeed"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/sunerpy/pt-tools/models"
)

// rssCredentialItems 是三种带凭据的 RSS 条目（编号、凭据是示例值）与 RSS 管线给它们拼的详情页：
// IPTorrents 的 <link> 与附件是带 torrent_pass 的下载地址（guid 已被换成种子编号），TorrentLeech 把 rsskey 写在
// 下载地址的路径里（pt-tools 没有它的站点定义，拼不出详情页），NexusPHP 的订阅选了下载链接时带 passkey。
func rssCredentialItems() []struct {
	name    string
	site    string
	tid     string
	item    *gofeed.Item
	detail  string
	secrets []string
} {
	pub := time.Date(2026, 11, 21, 11, 23, 0, 0, time.Local)
	iptDL := "https://iptorrents.com/download.php/9900123/Fixture.Show.S01.2160p-FIXTURE.torrent?torrent_pass=FAKE_TEST_PASS"
	tlDL := "https://www.torrentleech.org/rss/download/123/FAKE_TEST_RSSKEY/a.torrent"
	nexusDL := "https://springsunday.net/download.php?id=4242&passkey=FAKE_TEST_PASSKEY"
	enc := func(u string) []*gofeed.Enclosure {
		return []*gofeed.Enclosure{{URL: u, Type: "application/x-bittorrent"}}
	}
	return []struct {
		name    string
		site    string
		tid     string
		item    *gofeed.Item
		detail  string
		secrets []string
	}{
		{
			name: "IPTorrents", site: "iptorrents", tid: "9900123",
			item:    &gofeed.Item{Title: "Fixture.Show.S01.2160p-FIXTURE", Link: iptDL, GUID: "9900123", PublishedParsed: &pub, Enclosures: enc(iptDL)},
			detail:  "https://iptorrents.com/t/9900123",
			secrets: []string{"FAKE_TEST_PASS", "torrent_pass", "download.php"},
		},
		{
			name: "TorrentLeech", site: "torrentleech", tid: "123",
			item:    &gofeed.Item{Title: "Fixture.TL", Link: tlDL, GUID: tlDL, PublishedParsed: &pub, Enclosures: enc(tlDL)},
			detail:  "",
			secrets: []string{"FAKE_TEST_RSSKEY", "/rss/download/"},
		},
		{
			name: "NexusPHP", site: "springsunday", tid: "4242",
			item: &gofeed.Item{
				Title: "Fixture.Movie", Link: nexusDL, GUID: "0123456789abcdef0123456789abcdef01234567",
				PublishedParsed: &pub, Enclosures: enc(nexusDL),
			},
			detail:  "https://springsunday.net/details.php?id=4242",
			secrets: []string{"FAKE_TEST_PASSKEY", "passkey", "download.php"},
		},
	}
}

// 「全部」通知的链接只用 DetailURL：条目 <link>、附件、guid 里的凭据不出现在正文、事件字段、通知记录（PayloadJSON）
// 与通道没送到时写的 outbox 里。拼不出详情页时不写链接这一行，事件里的 link 是空的；其余内置文本与原来逐字节相同。
func TestRSSNotifyAll_LinkIsDetailPageWithoutCredentials(t *testing.T) {
	for _, c := range rssCredentialItems() {
		t.Run(c.name, func(t *testing.T) {
			db := setupRSSNotifierDB(t)
			// 没有运行中的通道：Push 把通知写进 outbox，正好看到重试时存下的内容
			svc := NewNotificationService(db, nil, time.Second)
			n := NewRSSNotifier(db, svc)
			rss := &models.RSSConfig{ID: 1, Name: "r", NotifyMode: "all", NotifyConfIDs: "[7]"}
			require.NoError(t, n.NotifyNewItem(context.Background(), RSSItemEvent{
				RSS: rss, FeedItem: c.item, SiteName: c.site, TorrentID: c.tid, DetailURL: c.detail,
			}))

			var row models.RSSNotificationLog
			require.NoError(t, db.First(&row).Error)
			var payload renderedNotice
			require.NoError(t, json.Unmarshal([]byte(row.PayloadJSON), &payload))
			want := "🆕 [" + c.site + "] " + c.item.Title + "\n\n📅 2026-11-21 11:23"
			if c.detail != "" {
				want += "\n🔗 " + c.detail
			}
			assert.Equal(t, want, payload.Text)
			require.NotNil(t, payload.Event)
			assert.Equal(t, c.detail, payload.Event.Fields["link"])
			assert.Equal(t, c.tid, payload.Event.Fields["torrent_id"])

			var outbox models.NotificationOutbox
			require.NoError(t, db.First(&outbox).Error)
			var queued Notification
			require.NoError(t, json.Unmarshal([]byte(outbox.PayloadJSON), &queued))
			assert.Equal(t, payload.Text, queued.Text)
			for _, s := range c.secrets {
				assert.NotContains(t, row.PayloadJSON, s)
				assert.NotContains(t, outbox.PayloadJSON, s)
			}
		})
	}
}

// 摘要合并发出的通知（单条与多条）也不带凭据。
func TestRSSNotifyAll_DigestWithoutCredentials(t *testing.T) {
	for _, c := range rssCredentialItems() {
		t.Run(c.name, func(t *testing.T) {
			db := setupRSSNotifierDB(t)
			push := &capturePushService{}
			n, buf := newDigestNotifier(t, db, push)
			rss := &models.RSSConfig{ID: 1, Name: "r", NotifyMode: "all", NotifyConfIDs: "[7]"}
			for _, tid := range []string{c.tid, c.tid + "0"} {
				require.NoError(t, n.NotifyNewItem(context.Background(), RSSItemEvent{
					RSS: rss, FeedItem: c.item, SiteName: c.site, TorrentID: tid, DetailURL: c.detail,
				}))
			}
			buf.FlushAll()
			require.Equal(t, 1, push.callCount())
			sent, err := json.Marshal(push.calls[0])
			require.NoError(t, err)
			var rows []models.RSSNotificationLog
			require.NoError(t, db.Find(&rows).Error)
			require.Len(t, rows, 2)
			for _, s := range c.secrets {
				assert.NotContains(t, string(sent), s)
				for _, r := range rows {
					assert.NotContains(t, r.PayloadJSON, s)
				}
			}
		})
	}
}
