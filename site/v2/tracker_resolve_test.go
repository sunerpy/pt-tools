package v2

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestTrackerResolver(t *testing.T) {
	r := newTrackerResolver([]*SiteDefinition{
		{ID: "hdsky", Schema: SchemaNexusPHP, URLs: []string{"https://hdsky.me/"}},
		{ID: "mteam", Schema: SchemaMTorrent, URLs: []string{"https://kp.m-team.cc/"}, LegacyURLs: []string{"https://pt.m-team.cc/"}},
		{ID: "other", Schema: SchemaNexusPHP, URLs: []string{"https://www.example.org/"}, TrackerHosts: []string{"t.example-tracker.net"}},
		// 两个站点共用一个可注册域：只认主机名完全相同的
		{ID: "a", Schema: SchemaNexusPHP, URLs: []string{"https://a.shared.com/"}},
		{ID: "b", Schema: SchemaNexusPHP, URLs: []string{"https://b.shared.com/"}},
	})
	cases := map[string]string{
		"https://tracker.hdsky.me/announce.php?passkey=x": "hdsky",
		"HTTPS://HDSKY.ME:443/announce":                   "hdsky",
		"https://tracker.m-team.cc/announce?credential=x": "mteam",
		"https://t.example-tracker.net/announce":          "other",
		"https://a.shared.com/announce":                   "a",
		"https://shared.com/announce":                     "",
		"https://unknown.net/announce":                    "",
		"udp://tracker.hdsky.me:6969/announce":            "hdsky",
		"":                                                "",
		"not a url":                                       "",
	}
	for in, want := range cases {
		got, ok := r.Resolve(in)
		assert.Equal(t, want, got, in)
		assert.Equal(t, want != "", ok, in)
	}
	var nilResolver *TrackerResolver
	_, ok := nilResolver.Resolve("https://hdsky.me/")
	assert.False(t, ok)
	_, ok = nilResolver.Definition("hdsky")
	assert.False(t, ok)
	def, ok := r.Definition("hdsky")
	assert.True(t, ok)
	assert.Equal(t, "hdsky", def.ID)
}

func TestParseDownloadURL(t *testing.T) {
	nexus := &SiteDefinition{ID: "hdsky", Schema: SchemaNexusPHP, URLs: []string{"https://hdsky.me/"}}
	dolby := &SiteDefinition{ID: "hddolby", Schema: SchemaHDDolby, URLs: []string{"https://www.hddolby.com/"}}
	unit3d := &SiteDefinition{ID: "u3d", Schema: SchemaUnit3D, URLs: []string{"https://u3d.example.com/"}}
	gazelle := &SiteDefinition{ID: "gz", Schema: SchemaGazelle, URLs: []string{"https://gz.example.com/"}}
	mteam := &SiteDefinition{ID: "mteam", Schema: SchemaMTorrent, URLs: []string{"https://kp.m-team.cc/"}}
	ipt := &SiteDefinition{ID: "ipt", Schema: SchemaIPTorrents, URLs: []string{"https://ipt.example.com/"}}
	ff := &SiteDefinition{ID: "ff", Schema: SchemaFireFly, URLs: []string{"https://ff.example.com/"}}
	pig := &SiteDefinition{ID: "pig", Schema: SchemaPigGo, URLs: []string{"https://api.pig.example.com/"}, WebURL: "https://pig.example.com/"}
	ttg := &SiteDefinition{ID: "ttg", Schema: SchemaTTG, URLs: []string{"https://ttg.example.com/"}}
	cases := []struct {
		def  *SiteDefinition
		raw  string
		want string
	}{
		{nexus, "https://hdsky.me/download.php?id=123&passkey=abc", "123"},
		{nexus, "https://hdsky.me/download.php?hash=abc", ""},
		{nexus, "https://hdsky.me/details.php?id=123", ""},
		{nexus, "https://evil.example.com/download.php?id=123", ""},
		{dolby, "https://www.hddolby.com/download.php?id=9&downhash=x", "9"},
		{unit3d, "https://u3d.example.com/torrents/download/42", "42"},
		{unit3d, "https://u3d.example.com/torrent/download/42.rsskey123", "42"},
		{unit3d, "https://u3d.example.com/torrents/42", ""},
		{gazelle, "https://gz.example.com/torrents.php?action=download&id=7&authkey=a&torrent_pass=b", "7"},
		{gazelle, "https://gz.example.com/torrents.php?id=7", ""},
		{mteam, "https://api.m-team.cc/api/rss/dl?credential=x", ""},
		// IPTorrents 的下载地址是 /download.php/{id}/{文件名}.torrent（列表与详情页里文件名有原样空格的，也有编码过的）
		{ipt, "https://ipt.example.com/download.php/7835663/Some.Release-GRP.torrent", "7835663"},
		{ipt, "https://ipt.example.com/download.php/7866288/Some%20Release%202026.torrent?torrent_pass=x", "7866288"},
		{ipt, "https://ipt.example.com/download.php/42", "42"},
		{ipt, "https://ipt.example.com/download.php?id=42", ""},
		{ipt, "https://ipt.example.com/t/42", ""},
		{ipt, "https://ipt.example.com/download.php/abc/x.torrent", ""},
		{ipt, "https://evil.example.net/download.php/42/x.torrent", ""},
		// FireFly（Star-space）的下载地址是 /p_torrent/download.php?tid={id}&passkey=…（视频区与音乐区共用）
		{ff, "https://ff.example.com/p_torrent/download.php?tid=1004338&passkey=x", "1004338"},
		{ff, "https://ff.example.com/p_torrent/download.php?id=42", ""},
		{ff, "https://ff.example.com/download.php?tid=42", ""},
		{ff, "https://ff.example.com/p_torrent/video_detail.php?tid=42", ""},
		{ff, "https://ff.example.com/p_torrent/download.php?tid=abc", ""},
		{ff, "https://evil.example.net/p_torrent/download.php?tid=42", ""},
		// 猪猪实验室接口签发的下载地址 /v1/web/torrents/{id}/dl/{令牌}；换程序以前的 download.php?id= 也认（只取编号，
		// 由驱动重新签发）；网页详情页不是下载地址
		{pig, "https://api.pig.example.com/v1/web/torrents/57403/dl/abcdef0123", "57403"},
		{pig, "https://pig.example.com/v1/web/torrents/57403/dl/abcdef0123", "57403"},
		{pig, "https://api.pig.example.com/v1/web/torrents/57403/dl/", ""},
		{pig, "https://api.pig.example.com/v1/web/torrents/abc/dl/x", ""},
		{pig, "https://pig.example.com/detail/57403", ""},
		{pig, "https://pig.example.com/download.php?id=57403", "57403"},
		{pig, "https://pig.example.com/download.php?id=57403&passkey=FAKE_TEST_PASSKEY", "57403"},
		{pig, "https://pig.example.com/download.php?id=abc", ""},
		{pig, "https://pig.example.com/details.php?id=57403", ""},
		{pig, "https://evil.example.net/download.php?id=57403", ""},
		{pig, "https://evil.example.net/v1/web/torrents/57403/dl/x", ""},
		// TTG 的下载地址是 /dl/{id}/{Cookie 下载用的数字或个人 passkey}；打包下载与种子页不是
		{ttg, "https://ttg.example.com/dl/843981/587", "843981"},
		{ttg, "https://ttg.example.com/dl/843981/FAKE_TEST_PASSKEY", "843981"},
		{ttg, "https://ttg.example.com/dl/843981/zip/4593", ""},
		{ttg, "https://ttg.example.com/dl/abc/587", ""},
		{ttg, "https://ttg.example.com/t/843981/", ""},
		{ttg, "https://ttg.example.com/download.php?id=843981", ""},
		{ttg, "https://evil.example.net/dl/843981/587", ""},
		{nil, "https://hdsky.me/download.php?id=1", ""},
		{nexus, "::bad", ""},
	}
	for _, c := range cases {
		got, ok := ParseDownloadURL(c.def, c.raw)
		assert.Equal(t, c.want, got, c.raw)
		assert.Equal(t, c.want != "", ok, c.raw)
	}

	r := newTrackerResolver([]*SiteDefinition{nexus, unit3d})
	site, id, ok := r.ResolveDownloadURL("https://hdsky.me/download.php?id=5")
	assert.True(t, ok)
	assert.Equal(t, "hdsky", site)
	assert.Equal(t, "5", id)
	_, _, ok = r.ResolveDownloadURL("https://unknown.example.net/download.php?id=5")
	assert.False(t, ok)
	_, _, ok = r.ResolveDownloadURL("https://hdsky.me/details.php?id=5")
	assert.False(t, ok)
}

// ParseTorrentPageURL 给 RSS 条目认编号：下载地址照 ParseDownloadURL；FireFly 两个区的详情页与下载地址共用编号，也认；
// 猪猪另认网页的详情页 /detail/{id}、/torrents/{id} 与实验室接口的 /v1/api/torrents/{id}（它的订阅格式没有核实，
// guid 可能是详情页地址）；TTG 另认种子页 /t/{id}/ 与 details.php?id=。别的架构只认下载地址。
func TestParseTorrentPageURL(t *testing.T) {
	nexus := &SiteDefinition{ID: "hdsky", Schema: SchemaNexusPHP, URLs: []string{"https://hdsky.me/"}}
	ttg := &SiteDefinition{ID: "ttg", Schema: SchemaTTG, URLs: []string{"https://ttg.example.com/"}}
	ff := &SiteDefinition{ID: "ff", Schema: SchemaFireFly, URLs: []string{"https://ff.example.com/"}}
	pig := &SiteDefinition{ID: "pig", Schema: SchemaPigGo, URLs: []string{"https://api.pig.example.com/"}, WebURL: "https://pig.example.com/"}
	cases := []struct {
		def  *SiteDefinition
		raw  string
		want string
	}{
		{ttg, "https://ttg.example.com/t/843981/", "843981"},
		{ttg, "https://ttg.example.com/t/843981", "843981"},
		{ttg, "https://ttg.example.com/details.php?id=843981&hit=1", "843981"},
		{ttg, "https://ttg.example.com/dl/843981/FAKE_TEST_PASSKEY", "843981"},
		{ttg, "https://ttg.example.com/userdetails.php?id=1", ""},
		{ttg, "https://ttg.example.com/t/abc/", ""},
		{ttg, "https://evil.example.net/t/843981/", ""},
		{ff, "https://ff.example.com/p_torrent/download.php?tid=42&passkey=x", "42"},
		{ff, "https://ff.example.com/p_torrent/video_detail.php?tid=42", "42"},
		{ff, "https://ff.example.com/p_torrent/video_detail.php?tid=42&peer=1", "42"},
		{ff, "https://ff.example.com/p_music/music_detail.php?tid=42", "42"},
		{ff, "https://ff.example.com/p_torrent/video_detail.php?tid=abc", ""},
		{ff, "https://ff.example.com/p_torrent/video_detail.php?id=42", ""},
		{ff, "https://ff.example.com/p_torrent/video_list_t.php?tid=42", ""},
		{ff, "https://ff.example.com/video_detail.php?tid=42", ""},
		{ff, "https://evil.example.net/p_torrent/video_detail.php?tid=42", ""},
		{ff, "/p_torrent/video_detail.php?tid=42", ""},
		{ff, "0123456789abcdef0123456789abcdef01234567", ""},
		{pig, "https://pig.example.com/v1/web/torrents/57403/dl/abcdef0123", "57403"},
		{pig, "https://pig.example.com/download.php?id=57403", "57403"},
		{pig, "https://pig.example.com/detail/57403", "57403"},
		{pig, "https://pig.example.com/detail/57403/", "57403"},
		{pig, "https://pig.example.com/detail/57403?tab=files#top", "57403"},
		{pig, "https://pig.example.com/torrents/57403", "57403"},
		{pig, "https://api.pig.example.com/v1/api/torrents/57403", "57403"},
		{pig, "https://pig.example.com/detail/abc", ""},
		{pig, "https://pig.example.com/detail/57403/comments", ""},
		{pig, "https://pig.example.com/r/SHORTLINK", ""},
		{pig, "https://evil.example.net/detail/57403", ""},
		{pig, "57403", ""},
		{pig, "", ""},
		// 两种架构的种子页面各认各的
		{ff, "https://ff.example.com/detail/42", ""},
		{pig, "https://pig.example.com/p_torrent/video_detail.php?tid=42", ""},
		// 别的架构只认下载地址
		{nexus, "https://hdsky.me/download.php?id=7", "7"},
		{nexus, "https://hdsky.me/details.php?id=7", ""},
		{nexus, "https://hdsky.me/detail/5", ""},
		{nil, "https://ff.example.com/p_torrent/video_detail.php?tid=42", ""},
		{nil, "https://pig.example.com/detail/57403", ""},
		{ff, "::bad", ""},
	}
	for _, c := range cases {
		got, ok := ParseTorrentPageURL(c.def, c.raw)
		assert.Equal(t, c.want, got, c.raw)
		assert.Equal(t, c.want != "", ok, c.raw)
	}
}

// TorrentLeech 的按编号下载地址、RSS 下载地址与种子页。RSS 的文件名里可能有 /（如 FLAC 16/44.1），
// 两种下载地址都只取编号，不把 RSS key 带出去。
func TestParseDownloadURL_TorrentLeech(t *testing.T) {
	tl := &SiteDefinition{
		ID: "torrentleech", Schema: SchemaTorrentLeech,
		URLs: []string{
			"https://www.torrentleech.org/", "https://torrentleech.me/",
			"https://www.torrentleech.me/", "https://www.torrentleech.cc/",
		},
	}
	downloads := map[string]string{
		"https://torrentleech.me/download/9900002/Fixture.Show.S01.1080p.WEB-DL.torrent":                                     "9900002",
		"https://www.torrentleech.me/download/9900002/a/b/Fixture.torrent":                                                   "9900002",
		"https://www.torrentleech.org/rss/download/9900002/FAKE_TEST_RSSKEY/Fixture.Show.torrent":                            "9900002",
		"https://www.torrentleech.org/rss/download/9900009/FAKE_TEST_RSSKEY/Fixture.Collection.FLAC.16/44.1.FIXTURE.torrent": "9900009",
	}
	for raw, want := range downloads {
		got, ok := ParseDownloadURL(tl, raw)
		assert.True(t, ok, raw)
		assert.Equal(t, want, got, raw)
	}
	for _, raw := range []string{
		"https://torrentleech.me/download/abc/file.torrent",
		"https://torrentleech.me/rss/download/feed/key/file.torrent",
		"https://elsewhere.invalid/download/9900002/file.torrent",
		"https://torrentleech.me/torrent/9900002",
	} {
		_, ok := ParseDownloadURL(tl, raw)
		assert.False(t, ok, raw)
	}

	pages := map[string]string{
		"https://torrentleech.me/torrent/9900002":        "9900002",
		"https://www.torrentleech.org/torrent/9900002":   "9900002",
		"https://www.torrentleech.org/torrent/9900002/":  "9900002",
		"https://www.torrentleech.cc/torrent/9900002":    "9900002",
		"https://www.torrentleech.org/torrents/browse/x": "",
		"https://elsewhere.invalid/torrent/9900002":      "",
		"https://torrentleech.me/torrent/abc":            "",
	}
	for raw, want := range pages {
		got, ok := ParseTorrentPageURL(tl, raw)
		assert.Equal(t, want, got, raw)
		assert.Equal(t, want != "", ok, raw)
	}
	rtl := NewTrackerResolverFrom(tl)
	site, id, ok := rtl.ResolveDownloadURL("https://www.torrentleech.org/rss/download/9900002/FAKE_TEST_RSSKEY/Fixture.Show.torrent")
	assert.True(t, ok)
	assert.Equal(t, "torrentleech", site)
	assert.Equal(t, "9900002", id)
}
