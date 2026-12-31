package cmd

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/sunerpy/pt-tools/global"
	"github.com/sunerpy/pt-tools/internal"
	"github.com/sunerpy/pt-tools/internal/app"
	"github.com/sunerpy/pt-tools/internal/notify"
	"github.com/sunerpy/pt-tools/models"
)

// springsundayFakeSite 是站点分组为 springsunday 的 fakeUnifiedSite（用内置的 NexusPHP 站点定义）。
type springsundayFakeSite struct{ *fakeUnifiedSite }

func (springsundayFakeSite) SiteGroup() models.SiteGroup { return models.SiteGroup("springsunday") }

// capturedPush 记下交给通知服务的每一条通知。
type capturedPush struct {
	mu    sync.Mutex
	calls []app.Notification
}

func (c *capturedPush) Push(_ context.Context, n app.Notification) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.calls = append(c.calls, n)
	return nil
}

// RSS 条目没有 <link>（只有附件），或者 <link> 是列表页时，种子编号退回 guid；guid 是带 passkey 的下载地址时只取里面的
// 种子编号。从 RSS 管线经适配器到通知：通知记录的 torrent_id 列与 payload_json、事件字段，以及合并发出的通知里都没有 passkey。
func TestRSSNotifyAll_GUIDDownloadURLKeepsPasskeyOut(t *testing.T) {
	const secret = "FAKE_TEST_PASSKEY"
	prevDB := global.GlobalDB
	t.Cleanup(func() { global.GlobalDB = prevDB })
	seedGlobalWithDownloadDir(t)
	db := global.GlobalDB.DB
	require.NoError(t, db.AutoMigrate(&models.RSSNotificationLog{}))

	push := &capturedPush{}
	inner := app.NewRSSNotifier(db, push)
	buf := notify.NewDigestBufferWithWindow(context.Background(), app.NewRSSDigestFlush(db, push, nil), time.Hour, 100)
	inner.(interface{ SetDigestBuffer(*notify.DigestBuffer) }).SetDigestBuffer(buf)
	internal.SetRSSNotifier(&rssNotifierAdapter{inner: inner})
	t.Cleanup(func() { internal.SetRSSNotifier(nil) })

	feed := `<?xml version="1.0" encoding="UTF-8"?><rss version="2.0"><channel><title>t</title><link>http://x</link><description>d</description>` +
		`<item><title>Fixture.A</title>` +
		`<guid isPermaLink="false">https://springsunday.net/download.php?id=14&amp;passkey=` + secret + `</guid>` +
		`<enclosure url="https://springsunday.net/download.php?id=14&amp;passkey=` + secret + `" type="application/x-bittorrent"/></item>` +
		`<item><title>Fixture.B</title><link>https://springsunday.net/torrents.php</link>` +
		`<guid isPermaLink="false">https://springsunday.net/download.php?id=16&amp;passkey=` + secret + `</guid></item>` +
		`</channel></rss>`
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/rss+xml")
		_, _ = w.Write([]byte(feed))
	}))
	t.Cleanup(srv.Close)

	site := springsundayFakeSite{&fakeUnifiedSite{enabled: true}}
	require.NoError(t, internal.FetchAndDownloadFreeRSSUnified(context.Background(), site,
		models.RSSConfig{ID: 7, Name: "r", URL: srv.URL, NotifyMode: "all", NotifyConfIDs: "[1]"}))

	var rows []models.RSSNotificationLog
	require.NoError(t, db.Order("torrent_id").Find(&rows).Error)
	require.Len(t, rows, 2)
	for i, wantID := range []string{"14", "16"} {
		row := rows[i]
		assert.Equal(t, wantID, row.TorrentID)
		assert.NotContains(t, row.PayloadJSON, secret)
		var payload struct {
			Text  string
			Event *notify.Event `json:"event"`
		}
		require.NoError(t, json.Unmarshal([]byte(row.PayloadJSON), &payload))
		require.NotNil(t, payload.Event)
		assert.Equal(t, wantID, payload.Event.Fields["torrent_id"])
		assert.Equal(t, "https://springsunday.net/details.php?id="+wantID, payload.Event.Fields["link"])
		assert.Contains(t, payload.Text, "🔗 https://springsunday.net/details.php?id="+wantID)
	}

	buf.FlushAll()
	push.mu.Lock()
	defer push.mu.Unlock()
	require.Len(t, push.calls, 1)
	require.NotNil(t, push.calls[0].Event)
	assert.Equal(t, notify.EventRSSDigest, push.calls[0].Event.Type)
	sent, err := json.Marshal(push.calls[0])
	require.NoError(t, err)
	assert.NotContains(t, string(sent), secret)
	assert.NotContains(t, string(sent), "passkey")
}
