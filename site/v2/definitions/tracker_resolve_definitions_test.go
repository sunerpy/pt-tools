package definitions

import (
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/net/publicsuffix"

	v2 "github.com/sunerpy/pt-tools/site/v2"
)

// 每个内置站点：站点域名下的 tracker 子域都能识别回这个站点（容量闸门、下载器助手按 tracker 归属种子）。
func TestTrackerResolverCoversAllDefinitions(t *testing.T) {
	r := v2.NewTrackerResolver()
	owners := map[string][]string{}
	for _, def := range v2.GetDefinitionRegistry().GetAll() {
		require.NotEmpty(t, def.URLs, def.ID)
		for _, raw := range def.URLs {
			u, err := url.Parse(raw)
			require.NoError(t, err, def.ID)
			require.NotEmpty(t, u.Hostname(), "%s: %s", def.ID, raw)
			domain, err := publicsuffix.EffectiveTLDPlusOne(strings.ToLower(u.Hostname()))
			require.NoError(t, err, def.ID)
			owners[domain] = appendIfMissing(owners[domain], def.ID)
		}
	}
	for domain, ids := range owners {
		assert.Len(t, ids, 1, "可注册域 %s 被多个站点共用：%v，在定义里写 TrackerHosts 区分", domain, ids)
		if len(ids) != 1 {
			continue
		}
		got, ok := r.Resolve("https://tracker." + domain + "/announce.php?passkey=x")
		assert.True(t, ok, domain)
		assert.Equal(t, ids[0], got, domain)
	}
}

// 每个内置站点的下载地址都按架构解析出种子 ID（IPTorrents 是 /download.php/{id}/{文件名}.torrent，
// FireFly 是 /p_torrent/download.php?tid=，猪猪是实验室接口签发的 /v1/web/torrents/{id}/dl/{令牌}，TTG 是 /dl/{id}/{…}）；
// M-Team 与 Rousi 的下载地址不含可复用的种子 ID，解析不了。
func TestParseDownloadURLAllDefinitions(t *testing.T) {
	for _, def := range v2.GetDefinitionRegistry().GetAll() {
		base := strings.TrimRight(def.URLs[0], "/")
		var raw string
		want := "123"
		switch def.Schema {
		case v2.SchemaNexusPHP, v2.SchemaHDDolby:
			raw = base + "/download.php?id=123&passkey=x"
		case v2.SchemaUnit3D:
			raw = base + "/torrents/download/123"
		case v2.SchemaGazelle:
			raw = base + "/torrents.php?action=download&id=123&authkey=a&torrent_pass=b"
		case v2.SchemaGayTorrent:
			raw = base + "/download.php/123/Sample.torrent"
		case v2.SchemaIPTorrents:
			raw = base + "/download.php/123/Some.Release-GRP.torrent"
		case v2.SchemaFireFly:
			raw = base + "/p_torrent/download.php?tid=123&passkey=x"
		case v2.SchemaPigGo:
			raw = base + "/v1/web/torrents/123/dl/FAKEDLTOKEN"
		case v2.SchemaTTG:
			raw = base + "/dl/123/FAKE_TEST_PASSKEY"
		default:
			raw, want = base+"/download.php?id=123", ""
		}
		got, ok := v2.ParseDownloadURL(def, raw)
		assert.Equal(t, want, got, "%s (%s): %s", def.ID, def.Schema, raw)
		assert.Equal(t, want != "", ok, def.ID)

		_, ok = v2.ParseDownloadURL(def, "https://not-this-site.invalid/download.php?id=123")
		assert.False(t, ok, "%s: 别的主机不算这个站点", def.ID)
	}
}

func appendIfMissing(list []string, v string) []string {
	for _, x := range list {
		if x == v {
			return list
		}
	}
	return append(list, v)
}

// 每个内置站点：能拼详情页的架构拼出的地址在站点主机上、不是下载地址、自己也认得是详情页（IsTorrentPageLink），
// IPTorrents、TTG、猪猪与各自驱动给 TorrentItem.URL 的写法相同；FireFly、Rousi、Gazelle、ColaPT 拼不出。
func TestTorrentPageURLAllDefinitions(t *testing.T) {
	for _, def := range v2.GetDefinitionRegistry().GetAll() {
		got, ok := v2.TorrentPageURL(def, "", "123")
		switch {
		case def.Schema == v2.SchemaGayTorrent:
			require.True(t, ok, def.ID)
		case def.Schema == v2.SchemaNexusPHP, def.Schema == v2.SchemaHDDolby, def.Schema == v2.SchemaIPTorrents,
			def.Schema == v2.SchemaTTG, def.Schema == v2.SchemaPigGo,
			def.Schema == v2.SchemaMTorrent && def.CreateDriver == nil:
			require.True(t, ok, "%s (%s) 应当拼得出详情页", def.ID, def.Schema)
		default:
			assert.False(t, ok, "%s (%s): %s", def.ID, def.Schema, got)
			continue
		}
		assert.True(t, v2.IsTorrentPageLink(def, got), "%s: %s", def.ID, got)
		_, isDownload := v2.ParseDownloadURL(def, got)
		assert.False(t, isDownload, "%s: %s", def.ID, got)
		assert.Contains(t, got, "123", def.ID)

		base := strings.TrimRight(def.URLs[0], "/")
		switch def.Schema {
		case v2.SchemaIPTorrents:
			assert.Equal(t, newIPTDriver(iptDriverConfig{BaseURL: def.URLs[0], SiteID: def.ID}).detailURL("123"), got, def.ID)
		case v2.SchemaTTG:
			assert.Equal(t, newTTGDriver(ttgDriverConfig{BaseURL: def.URLs[0], SiteID: def.ID}).detailURL("123"), got, def.ID)
		case v2.SchemaPigGo:
			item, itemOK := newPigGoDriver(piggoDriverConfig{BaseURL: def.URLs[0], WebURL: def.WebURL, SiteID: def.ID}).
				toItem(piggoTorrent{ID: 123}, time.Now())
			require.True(t, itemOK, def.ID)
			assert.Equal(t, item.URL, got, def.ID)
		case v2.SchemaNexusPHP:
			if def.NexusRoutes == nil || def.NexusRoutes.DetailPath == "" {
				assert.Equal(t, base+"/details.php?id=123", got, def.ID)
			}
		}
	}
}
