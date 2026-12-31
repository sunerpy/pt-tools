package v2

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"go.uber.org/zap"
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

// TorrentPageURL 按架构拼详情页：NexusPHP 默认 /details.php?id=（不带 hit），改过路由的按 DetailPath；HDDolby、IPTorrents、
// TTG 照各自驱动；猪猪与 M-Team 用网页地址（baseURL 是接口地址也不用它）。地址只留协议、主机与路径。
// 编号不是纯数字、架构的详情页拼不出（FireFly、Rousi、Gazelle、Unit3D、ColaPT）时返回 false。
func TestTorrentPageURL(t *testing.T) {
	nexus := &SiteDefinition{ID: "hdsky", Schema: SchemaNexusPHP, URLs: []string{"https://hdsky.me/"}}
	city := &SiteDefinition{
		ID: "hdcity", Schema: SchemaNexusPHP, URLs: []string{"https://hdcity.city/", "https://hdcity.work/"},
		NexusRoutes: &NexusPHPRoutes{DetailPath: "/t-{id}"},
	}
	dolby := &SiteDefinition{ID: "hddolby", Schema: SchemaHDDolby, URLs: []string{"https://www.uhddolby.com/"}}
	ipt := &SiteDefinition{ID: "iptorrents", Schema: SchemaIPTorrents, URLs: []string{"https://iptorrents.com/"}}
	ttg := &SiteDefinition{ID: "ttg", Schema: SchemaTTG, URLs: []string{"https://ttg.example.com/"}}
	pig := &SiteDefinition{ID: "pig", Schema: SchemaPigGo, URLs: []string{"https://api.pig.example.com/"}, WebURL: "https://pig.example.com/"}
	mteam := &SiteDefinition{ID: "mteam", Schema: SchemaMTorrent, URLs: []string{"https://api.m-team.cc/"}, WebURL: "https://kp.m-team.cc"}
	cola := &SiteDefinition{
		ID: "colapt", Schema: SchemaMTorrent, URLs: []string{"https://api.cola.example.com/"}, WebURL: "https://www.cola.example.com/",
		CreateDriver: func(SiteConfig, *zap.Logger) (Site, error) { return nil, nil },
	}
	ff := &SiteDefinition{ID: "ff", Schema: SchemaFireFly, URLs: []string{"https://ff.example.com/"}}
	rousi := &SiteDefinition{ID: "rousi", Schema: SchemaRousi, URLs: []string{"https://rousi.example.com/"}}
	gazelle := &SiteDefinition{ID: "gz", Schema: SchemaGazelle, URLs: []string{"https://gz.example.com/"}}
	cases := []struct {
		name string
		def  *SiteDefinition
		base string
		id   string
		want string
	}{
		{"NexusPHP 用站点定义的第一个地址", nexus, "", "7", "https://hdsky.me/details.php?id=7"},
		{"NexusPHP 用设置里的地址", nexus, "https://hdsky.example.org/", "7", "https://hdsky.example.org/details.php?id=7"},
		{"地址里的用户名密码、参数与 # 都不要", nexus, "https://u:p@hdsky.me/?passkey=x#a", "7", "https://hdsky.me/details.php?id=7"},
		{"改过路由的 NexusPHP", city, "https://hdcity.work", "69265", "https://hdcity.work/t-69265"},
		{"HDDolby", dolby, "", "12", "https://www.uhddolby.com/details.php?id=12"},
		{"IPTorrents", ipt, "", "9900123", "https://iptorrents.com/t/9900123"},
		{"TTG", ttg, "", "843981", "https://ttg.example.com/t/843981/"},
		{"猪猪用网页地址", pig, "https://api.pig.example.com/", "57403", "https://pig.example.com/detail/57403"},
		{"M-Team 用网页地址", mteam, "https://api.m-team.cc/", "1001", "https://kp.m-team.cc/detail/1001"},
		{"编号两边的空白去掉", nexus, "", " 7 ", "https://hdsky.me/details.php?id=7"},
		{"ColaPT 没有核实", cola, "", "1", ""},
		{"FireFly 分不出区", ff, "", "42", ""},
		{"Rousi 用 UUID", rousi, "", "42", ""},
		{"Gazelle 没有核实", gazelle, "", "42", ""},
		{"info hash 不是种子编号", nexus, "", "0123456789abcdef0123456789abcdef01234567", ""},
		{"编号为空", nexus, "", "", ""},
		{"没有定义", nil, "https://hdsky.me/", "7", ""},
		{"地址不是 http(s)", nexus, "ftp://hdsky.me/", "7", ""},
		{"定义里没有地址", &SiteDefinition{ID: "x", Schema: SchemaNexusPHP}, "", "7", ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, ok := TorrentPageURL(c.def, c.base, c.id)
			assert.Equal(t, c.want, got)
			assert.Equal(t, c.want != "", ok)
		})
	}
}

// IsTorrentPageLink 只认站点主机上、不像下载地址、查询参数只有种子编号一类的地址：带 passkey、torrent_pass、rsskey、sign
// 的，路径里有 download、rss、dl 的，以 .torrent 结尾的，别的主机上的，都不认。
func TestIsTorrentPageLink(t *testing.T) {
	nexus := &SiteDefinition{ID: "hdsky", Schema: SchemaNexusPHP, URLs: []string{"https://hdsky.me/"}}
	ipt := &SiteDefinition{ID: "iptorrents", Schema: SchemaIPTorrents, URLs: []string{"https://iptorrents.com/"}}
	tl := &SiteDefinition{ID: "tl", Schema: SchemaNexusPHP, URLs: []string{"https://www.torrentleech.org/"}}
	rousi := &SiteDefinition{ID: "rousi", Schema: SchemaRousi, URLs: []string{"https://rousi.example.com/"}}
	cases := []struct {
		def  *SiteDefinition
		raw  string
		want bool
	}{
		{nexus, "https://hdsky.me/details.php?id=7", true},
		{nexus, "https://hdsky.me/details.php?id=7&hit=1", true},
		{nexus, " https://hdsky.me/details.php?id=7 ", true},
		{ipt, "https://iptorrents.com/t/9900123", true},
		{rousi, "https://rousi.example.com/torrent/2b0c3f1e-0000-4000-8000-000000000001", true},
		{nexus, "https://hdsky.me/download.php?id=7&passkey=FAKE_TEST_PASSKEY", false},
		{nexus, "https://hdsky.me/details.php?id=7&passkey=FAKE_TEST_PASSKEY", false},
		{nexus, "https://hdsky.me/details.php?id=7&sign=abc&t=1", false},
		{nexus, "https://hdsky.me/torrentrss.php?rows=10", false},
		{nexus, "https://hdsky.me/details.php?id=7#comments", false},
		{nexus, "https://user:pass@hdsky.me/details.php?id=7", false},
		{nexus, "https://hdsky.me/", false},
		{nexus, "https://hdsky.me", false},
		{nexus, "https://evil.example.net/details.php?id=7", false},
		{nexus, "http://hdsky.me/details.php?id=7;passkey=x", false},
		{nexus, "0123456789abcdef0123456789abcdef01234567", false},
		{nexus, "7", false},
		{nexus, "", false},
		{ipt, "https://iptorrents.com/download.php/9900123/Fixture.Show.torrent?torrent_pass=FAKE_TEST_PASS", false},
		{ipt, "https://iptorrents.com/download.php/9900123/Fixture.Show.torrent", false},
		{tl, "https://www.torrentleech.org/rss/download/123/FAKE_TEST_RSSKEY/a.torrent", false},
		{tl, "https://www.torrentleech.org/dl/123/FAKE_TEST_RSSKEY", false},
		{nil, "https://hdsky.me/details.php?id=7", false},
	}
	for _, c := range cases {
		assert.Equal(t, c.want, IsTorrentPageLink(c.def, c.raw), c.raw)
	}
}
