package internal

import (
	"context"
	"fmt"
	"path/filepath"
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

// piggoFake 是站点分组为 piggo 的 unifiedFake：RSS 按猪猪的站点定义认条目的编号；记下取详情时条目的编号。
type piggoFake struct {
	*unifiedFake
	mu    sync.Mutex
	guids []string
}

func (*piggoFake) SiteGroup() models.SiteGroup { return models.SiteGroup("piggo") }

func (f *piggoFake) GetTorrentDetails(item *gofeed.Item) (*v2.TorrentItem, error) {
	f.mu.Lock()
	f.guids = append(f.guids, item.GUID)
	f.mu.Unlock()
	return f.unifiedFake.GetTorrentDetails(item)
}

func (f *piggoFake) detailGUIDs() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.guids...)
}

// piggoRSSItem 是猪猪订阅条目的一种可能写法（订阅格式没有核实）：guid 是网页详情页地址，link 与附件是签发的下载地址。
// 编号、标题、体积是示例值。
func piggoRSSItem(id, name string) string {
	dl := fmt.Sprintf("https://piggo.me/v1/web/torrents/%s/dl/FAKEDLTOKEN0000000000", id)
	return fmt.Sprintf(`<item><title>%s</title><link>%s</link><guid isPermaLink="true">https://piggo.me/detail/%s</guid>`+
		`<pubDate>Sun, 29 Nov 2026 12:00:00 +0800</pubDate>`+
		`<enclosure url="%s" length="1073741824" type="application/x-bittorrent" /></item>`, name, dl, id, dl)
}

// 猪猪的 guid 要是详情页地址：原样当种子编号时，暂存文件名（<站点>-<编号>.torrent）里的「: / .」被去掉，记录与暂存文件
// 对不上，下好的种子被当成孤立文件删掉、每轮重新下载（收费种每次都扣饲料）。按链接里的种子编号记，取详情也用它。
func TestFetchUnified_PigGoGUIDBecomesTorrentID(t *testing.T) {
	db := setupDB(t)
	t.Cleanup(func() { global.GlobalDB = nil })

	srv := feedServerUnified(t, rssBody(piggoRSSItem("990123", "Fixture.Show.S01.1080p-Demo")))
	site := &piggoFake{unifiedFake: &unifiedFake{
		enabled: true, writeFile: true,
		// 详情按免费给，让这一条走到下载与暂存（实验室接口实测不给优惠，生产里只有不要求免费的规则会下猪猪的种子）
		detail: &v2.TorrentItem{ID: "990123", Title: "Fixture.Show.S01.1080p-Demo", DiscountLevel: v2.DiscountFree, SizeBytes: 1024},
	}}
	require.NoError(t, FetchAndDownloadFreeRSSUnified(context.Background(), site,
		models.RSSConfig{Name: "r", URL: srv.URL, Tag: "tv"}))

	ti, err := db.GetTorrentBySiteAndID("piggo", "990123")
	require.NoError(t, err)
	require.NotNil(t, ti, "记录按种子编号存，不按 guid 里的详情页地址")
	assert.True(t, ti.IsDownloaded, "暂存文件与记录对得上")
	assert.Equal(t, []string{"990123"}, site.detailGUIDs(), "取详情用种子编号")
	gl, err := core.NewConfigStore(db).GetGlobalOnly()
	require.NoError(t, err)
	assert.FileExists(t, filepath.Join(gl.DownloadDir, "tv", "piggo-990123.torrent"))

	var urlKeyed int64
	require.NoError(t, db.DB.Model(&models.TorrentInfo{}).Where("torrent_id LIKE ?", "%://%").Count(&urlKeyed).Error)
	assert.Zero(t, urlKeyed, "种子编号里不能是网址")
}

// 没有 guid 的条目按链接里的种子编号记（不都挤在编号为空的同一条记录上）；链接是认不出编号的短链时按 guid 里的详情页地址记。
func TestFetchUnified_PigGoItemsWithoutUsableGUID(t *testing.T) {
	db := setupDB(t)
	t.Cleanup(func() { global.GlobalDB = nil })

	body := rssBody(`<item><title>Fixture A</title><link>https://piggo.me/v1/web/torrents/990124/dl/FAKEDLTOKEN0000000000</link></item>` +
		`<item><title>Fixture B</title><link>https://api.piggo.me/v1/web/torrents/990125/dl/FAKEDLTOKEN0000000000</link></item>` +
		`<item><title>Fixture C</title><link>https://piggo.me/r/FAKESHORTLINK0000</link><guid>https://piggo.me/detail/990126</guid></item>`)
	srv := feedServerUnified(t, body)
	site := &piggoFake{unifiedFake: &unifiedFake{
		enabled: true, writeFile: true,
		detail: &v2.TorrentItem{ID: "990124", Title: "Fixture", DiscountLevel: v2.DiscountFree, SizeBytes: 1024},
	}}
	require.NoError(t, FetchAndDownloadFreeRSSUnified(context.Background(), site,
		models.RSSConfig{Name: "r", URL: srv.URL, Tag: "tv"}))

	for _, id := range []string{"990124", "990125", "990126"} {
		ti, err := db.GetTorrentBySiteAndID("piggo", id)
		require.NoError(t, err)
		require.NotNil(t, ti, id)
		assert.True(t, ti.IsDownloaded, id)
	}
	assert.Equal(t, int32(3), site.downloadCalls.Load(), "三条都下载")
	assert.ElementsMatch(t, []string{"990124", "990125", "990126"}, site.detailGUIDs())
}

func TestRSSItemGUID_PigGo(t *testing.T) {
	pig, ok := v2.GetDefinitionRegistry().Get("piggo")
	require.True(t, ok)
	const dl = "https://piggo.me/v1/web/torrents/123/dl/FAKEDLTOKEN0000000000"

	cases := []struct {
		name string
		item *gofeed.Item
		want string
	}{
		{"详情页地址换成下载链接里的编号", &gofeed.Item{GUID: "https://piggo.me/detail/123", Link: dl}, "123"},
		{"只有附件也认", &gofeed.Item{GUID: "https://piggo.me/detail/123", Enclosures: []*gofeed.Enclosure{nil, {URL: dl}}}, "123"},
		{"没有 guid 时按下载链接", &gofeed.Item{Link: dl}, "123"},
		{"换程序以前的下载链接只取编号", &gofeed.Item{Link: "https://piggo.me/download.php?id=123&passkey=FAKE_TEST_PASSKEY"}, "123"},
		{"链接认不出编号时按 guid 里的详情页地址", &gofeed.Item{GUID: "https://piggo.me/detail/456", Link: "https://piggo.me/r/FAKESHORTLINK0000"}, "456"},
		{"链接是详情页也认", &gofeed.Item{Link: "https://piggo.me/detail/789"}, "789"},
		{"已经是编号的不动", &gofeed.Item{GUID: "456", Link: dl}, "456"},
		{"别的域名上的链接不认", &gofeed.Item{GUID: "https://elsewhere.invalid/detail/123", Link: "https://elsewhere.invalid/v1/web/torrents/123/dl/x"}, "https://elsewhere.invalid/detail/123"},
		{"都认不出时照旧", &gofeed.Item{Link: "https://piggo.me/r/FAKESHORTLINK0000"}, ""},
	}
	for _, c := range cases {
		assert.Equal(t, c.want, rssItemGUID(pig, c.item), c.name)
	}
}
