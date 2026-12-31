package core

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/sunerpy/pt-tools/models"
	v2 "github.com/sunerpy/pt-tools/site/v2"
)

// GTKPW 的站点定义有 4 个地址（#1001），首选地址只能在这 4 个里选。
const gtkpw = models.SiteGroup("gtkpw")

func gtkpwConfig(preferred string) models.SiteConfig {
	return models.SiteConfig{Enabled: boolPtr(true), AuthMethod: "cookie", Cookie: "c_secure_uid=1; c_secure_pass=x", PreferredURL: preferred}
}

func storedPreferred(t *testing.T, s *ConfigStore, site models.SiteGroup) string {
	t.Helper()
	var row models.SiteSetting
	require.NoError(t, s.db.DB.Where("name = ?", string(site)).First(&row).Error)
	return row.PreferredURL
}

func TestUpsertSiteWithRSS_PreferredURL(t *testing.T) {
	db, err := OpenTestDB(t)
	require.NoError(t, err)
	s := NewConfigStore(db)

	// 定义外的地址拒绝，什么都不存
	err = s.UpsertSiteWithRSS(gtkpw, gtkpwConfig("https://evil.example/"))
	require.Error(t, err)
	assert.Contains(t, err.Error(), "首选地址")
	assert.Contains(t, err.Error(), "https://t.myaltbox.com/", "错误里列出可选的地址")
	var n int64
	require.NoError(t, db.DB.Model(&models.SiteSetting{}).Where("name = ?", "gtkpw").Count(&n).Error)
	assert.Zero(t, n)

	// 同一主机换了协议、带了路径都不算定义里的地址；网页地址、旧地址也不行
	for _, bad := range []string{"http://t.myaltbox.com/", "https://t.myaltbox.com/index.php", "https://t.myaltbox.com.evil.example/"} {
		assert.Error(t, s.UpsertSiteWithRSS(gtkpw, gtkpwConfig(bad)), bad)
	}

	// 不分大小写、末尾斜杠不计，存定义里的写法
	require.NoError(t, s.UpsertSiteWithRSS(gtkpw, gtkpwConfig("  HTTPS://T.MyAltBox.com  ")))
	assert.Equal(t, "https://t.myaltbox.com/", storedPreferred(t, s, gtkpw))

	sc, err := s.GetSiteConf(gtkpw)
	require.NoError(t, err)
	assert.Equal(t, "https://t.myaltbox.com/", sc.PreferredURL)
	assert.Equal(t, "https://t.myaltbox.com/", sc.RequestBaseURL())
	sites, err := s.ListSites()
	require.NoError(t, err)
	assert.Equal(t, "https://t.myaltbox.com/", sites[gtkpw].PreferredURL)
	cfg, err := s.Load()
	require.NoError(t, err)
	assert.Equal(t, "https://t.myaltbox.com/", cfg.Sites[gtkpw].PreferredURL)

	// 读出来的整份配置原样存回（网页改别的设置、扩展同步 Cookie 都这样存）：首选地址不变
	sc.UploadLimitKBs = 512
	require.NoError(t, s.UpsertSiteWithRSS(gtkpw, sc))
	assert.Equal(t, "https://t.myaltbox.com/", storedPreferred(t, s, gtkpw))

	// 空串回到默认：用站点定义的第一个地址，和以前一样
	require.NoError(t, s.UpsertSiteWithRSS(gtkpw, gtkpwConfig("")))
	assert.Empty(t, storedPreferred(t, s, gtkpw))
	sc, err = s.GetSiteConf(gtkpw)
	require.NoError(t, err)
	assert.Empty(t, sc.PreferredURL)
	assert.Empty(t, sc.RequestBaseURL(), "空串交给 CreateSite，用定义的第一个地址")
}

// 站点没有内置定义时没有可选的地址，填了首选地址就拒绝。
func TestUpsertSiteWithRSS_PreferredURLNeedsDefinition(t *testing.T) {
	db, err := OpenTestDB(t)
	require.NoError(t, err)
	s := NewConfigStore(db)
	err = s.UpsertSiteWithRSS("custom-no-def", models.SiteConfig{AuthMethod: "cookie", Cookie: "c", APIUrl: "https://custom.example/", PreferredURL: "https://custom.example/"})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "首选地址")
	require.NoError(t, s.UpsertSiteWithRSS("custom-no-def", models.SiteConfig{AuthMethod: "cookie", Cookie: "c", APIUrl: "https://custom.example/"}))
}

// 库里存的首选地址后来不在站点定义里了（定义去掉了这个地址，或者有人直接改了库）：读出来当作没选，
// 用定义的第一个地址，不把 Cookie 发到定义外的地址。
func TestSiteConf_StalePreferredURLIgnored(t *testing.T) {
	db, err := OpenTestDB(t)
	require.NoError(t, err)
	s := NewConfigStore(db)
	require.NoError(t, s.UpsertSiteWithRSS(gtkpw, gtkpwConfig("https://pt.gtk.pw/")))
	require.NoError(t, db.DB.Model(&models.SiteSetting{}).Where("name = ?", "gtkpw").Update("preferred_url", "https://gone.example/").Error)

	sc, err := s.GetSiteConf(gtkpw)
	require.NoError(t, err)
	assert.Empty(t, sc.PreferredURL)
	assert.Empty(t, sc.RequestBaseURL())
	sites, err := s.ListSites()
	require.NoError(t, err)
	assert.Empty(t, sites[gtkpw].PreferredURL)
	cfg, err := s.Load()
	require.NoError(t, err)
	assert.Empty(t, cfg.Sites[gtkpw].PreferredURL)

	// 读出来的整份配置存回去时清掉那个旧值
	require.NoError(t, s.UpsertSiteWithRSS(gtkpw, sc))
	assert.Empty(t, storedPreferred(t, s, gtkpw))
}

// 配置网关（AI 与 App API 改配置）经 UpdateSiteOptions 改首选地址：同样只认定义里的地址，nil 不改，空串回到默认。
func TestUpdateSiteOptions_PreferredURL(t *testing.T) {
	db, err := OpenTestDB(t)
	require.NoError(t, err)
	s := NewConfigStore(db)
	require.NoError(t, s.UpsertSiteWithRSS(gtkpw, gtkpwConfig("")))

	bad := "https://evil.example/"
	err = s.UpdateSiteOptions(gtkpw, SiteOptions{PreferredURL: &bad})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "首选地址")
	assert.Empty(t, storedPreferred(t, s, gtkpw))

	good := "https://PT.GTK.XYZ"
	require.NoError(t, s.UpdateSiteOptions(gtkpw, SiteOptions{PreferredURL: &good}))
	assert.Equal(t, "https://pt.gtk.xyz/", storedPreferred(t, s, gtkpw))

	limit := 100
	require.NoError(t, s.UpdateSiteOptions(gtkpw, SiteOptions{UploadLimitKBs: &limit}))
	assert.Equal(t, "https://pt.gtk.xyz/", storedPreferred(t, s, gtkpw), "没给首选地址不改")

	empty := ""
	require.NoError(t, s.UpdateSiteOptions(gtkpw, SiteOptions{PreferredURL: &empty}))
	assert.Empty(t, storedPreferred(t, s, gtkpw))
}

func TestNormalizePreferredURL(t *testing.T) {
	got, err := NormalizePreferredURL("gtkpw", "")
	require.NoError(t, err)
	assert.Empty(t, got)
	got, err = NormalizePreferredURL("gtkpw", "https://pt.gtkpw.xyz")
	require.NoError(t, err)
	assert.Equal(t, "https://pt.gtkpw.xyz/", got)
	_, err = NormalizePreferredURL("gtkpw", "https://pt.gtkpw.xyz/?passkey=abc123")
	require.Error(t, err)
	assert.NotContains(t, err.Error(), "abc123", "错误里不带填进来的参数")

	def, ok := v2.GetDefinitionRegistry().Get("gtkpw")
	require.True(t, ok)
	require.Len(t, def.URLs, 4, "GTKPW 的 4 个地址都能选")
}

// M-Team、猪猪的站点定义另有网页地址（WebURL）：请求发到接口地址，选了网页前端可能整个站点都用不了，
// 所以不能设首选地址（写入时拒绝），库里存了也当作没选。
func TestPreferredURL_WebURLSitesHaveNone(t *testing.T) {
	for site, raw := range map[string]string{"mteam": "https://kp.m-team.cc", "piggo": "https://api.piggo.me/"} {
		_, err := NormalizePreferredURL(site, raw)
		require.Error(t, err, site)
		assert.Contains(t, err.Error(), "首选地址", site)
		got, err := NormalizePreferredURL(site, "")
		require.NoError(t, err, site)
		assert.Empty(t, got, site)
	}

	db, err := OpenTestDB(t)
	require.NoError(t, err)
	s := NewConfigStore(db)
	require.NoError(t, db.DB.Create(&models.SiteSetting{
		Name: "mteam", AuthMethod: "api_key", APIKey: "demo-key", APIUrl: "https://api.m-team.cc", Enabled: true,
		PreferredURL: "https://kp.m-team.cc",
	}).Error)
	sc, err := s.GetSiteConf("mteam")
	require.NoError(t, err)
	assert.Empty(t, sc.PreferredURL, "库里存的值当作没选")
	assert.Equal(t, "https://api.m-team.cc", sc.RequestBaseURL(), "照旧用接口地址")

	web := "https://kp.m-team.cc"
	err = s.UpdateSiteOptions("mteam", SiteOptions{PreferredURL: &web})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "首选地址")
	empty := ""
	require.NoError(t, s.UpdateSiteOptions("mteam", SiteOptions{PreferredURL: &empty}), "清空可以")
	assert.Empty(t, storedPreferred(t, s, "mteam"))
}
