package v2_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	v2 "github.com/sunerpy/pt-tools/site/v2"
	_ "github.com/sunerpy/pt-tools/site/v2/definitions"
)

func TestNewSiteRegistry(t *testing.T) {
	registry := v2.NewSiteRegistry(nil)
	require.NotNil(t, registry)

	// Should have default sites registered
	sites := registry.List()
	assert.GreaterOrEqual(t, len(sites), 3, "should have at least 3 default sites")

	// Check mteam
	meta, ok := registry.Get("mteam")
	assert.True(t, ok, "mteam should be registered")
	assert.Equal(t, v2.SiteMTorrent, meta.Kind)
	assert.Equal(t, v2.AuthMethodAPIKey, meta.AuthMethod)
	assert.NotEmpty(t, meta.DefaultBaseURL)

	// Check hdsky
	meta, ok = registry.Get("hdsky")
	assert.True(t, ok, "hdsky should be registered")
	assert.Equal(t, v2.SiteNexusPHP, meta.Kind)
	assert.Equal(t, v2.AuthMethodCookie, meta.AuthMethod)

	// Check springsunday
	meta, ok = registry.Get("springsunday")
	assert.True(t, ok, "springsunday should be registered")
	assert.Equal(t, v2.SiteNexusPHP, meta.Kind)
	assert.Equal(t, v2.AuthMethodCookie, meta.AuthMethod)
}

func TestSiteRegistry_Register(t *testing.T) {
	registry := v2.NewSiteRegistry(nil)

	// Register a new site
	registry.Register(v2.SiteMeta{
		ID:             "testsite",
		Name:           "Test Site",
		Kind:           v2.SiteUnit3D,
		DefaultBaseURL: "https://test.example.com",
		AuthMethod:     v2.AuthMethodAPIKey,
	})

	meta, ok := registry.Get("testsite")
	assert.True(t, ok)
	assert.Equal(t, "Test Site", meta.Name)
	assert.Equal(t, v2.SiteUnit3D, meta.Kind)
}

func TestSiteRegistry_Get(t *testing.T) {
	registry := v2.NewSiteRegistry(nil)

	// Existing site
	meta, ok := registry.Get("mteam")
	assert.True(t, ok)
	assert.Equal(t, "mteam", meta.ID)

	// Non-existing site
	_, ok = registry.Get("nonexistent")
	assert.False(t, ok)
}

func TestSiteRegistry_GetSiteKind(t *testing.T) {
	registry := v2.NewSiteRegistry(nil)

	kind, ok := registry.GetSiteKind("mteam")
	assert.True(t, ok)
	assert.Equal(t, v2.SiteMTorrent, kind)

	kind, ok = registry.GetSiteKind("hdsky")
	assert.True(t, ok)
	assert.Equal(t, v2.SiteNexusPHP, kind)

	_, ok = registry.GetSiteKind("nonexistent")
	assert.False(t, ok)
}

func TestSiteRegistry_GetDefaultBaseURL(t *testing.T) {
	registry := v2.NewSiteRegistry(nil)

	url, ok := registry.GetDefaultBaseURL("mteam")
	assert.True(t, ok)
	assert.Equal(t, "https://api.m-team.cc", url)

	url, ok = registry.GetDefaultBaseURL("hdsky")
	assert.True(t, ok)
	assert.Equal(t, "https://hdsky.me/", url)

	_, ok = registry.GetDefaultBaseURL("nonexistent")
	assert.False(t, ok)
}

func TestSiteRegistry_CreateSite_MTorrent(t *testing.T) {
	registry := v2.NewSiteRegistry(nil)

	// Missing API key
	_, err := registry.CreateSite("mteam", v2.SiteCredentials{}, "")
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "requires API key")

	// With API key
	site, err := registry.CreateSite("mteam", v2.SiteCredentials{APIKey: "test-api-key"}, "")
	assert.NoError(t, err)
	assert.NotNil(t, site)
	assert.Equal(t, "mteam", site.ID())
	assert.Equal(t, v2.SiteMTorrent, site.Kind())
}

func TestSiteRegistry_CreateSite_NexusPHP(t *testing.T) {
	registry := v2.NewSiteRegistry(nil)

	// Missing cookie
	_, err := registry.CreateSite("hdsky", v2.SiteCredentials{}, "")
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "requires cookie")

	// With cookie
	site, err := registry.CreateSite("hdsky", v2.SiteCredentials{Cookie: "test-cookie"}, "")
	assert.NoError(t, err)
	assert.NotNil(t, site)
	assert.Equal(t, "hdsky", site.ID())
	assert.Equal(t, v2.SiteNexusPHP, site.Kind())
}

// IPTorrents 用 Cookie：凭据入口按 Cookie 收，建出来的实例是 IPTorrents 自己的站点类型。
func TestSiteRegistry_CreateSite_IPTorrents(t *testing.T) {
	registry := v2.NewSiteRegistry(nil)

	meta, ok := registry.Get("iptorrents")
	require.True(t, ok)
	assert.Equal(t, v2.SiteIPTorrents, meta.Kind)
	assert.Equal(t, v2.AuthMethodCookie, meta.AuthMethod)

	_, err := registry.CreateSite("iptorrents", v2.SiteCredentials{}, "")
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "requires cookie")

	site, err := registry.CreateSite("iptorrents", v2.SiteCredentials{Cookie: "uid=1; pass=fake"}, "")
	require.NoError(t, err)
	assert.Equal(t, "iptorrents", site.ID())
	assert.Equal(t, v2.SiteIPTorrents, site.Kind())
}

// Star-space（FireFly）用 Cookie：凭据入口按 Cookie 收，建出来的实例是 FireFly 自己的站点类型。
func TestSiteRegistry_CreateSite_FireFly(t *testing.T) {
	registry := v2.NewSiteRegistry(nil)

	meta, ok := registry.Get("starspace")
	require.True(t, ok)
	assert.Equal(t, v2.SiteFireFly, meta.Kind)
	assert.Equal(t, v2.AuthMethodCookie, meta.AuthMethod)

	_, err := registry.CreateSite("starspace", v2.SiteCredentials{}, "")
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "requires cookie")

	site, err := registry.CreateSite("starspace", v2.SiteCredentials{Cookie: "ffid=1; ff1=fake; ff2=fake"}, "")
	require.NoError(t, err)
	assert.Equal(t, "starspace", site.ID())
	assert.Equal(t, v2.SiteFireFly, site.Kind())
}

// 猪猪用实验室接口的存取令牌：凭据入口按 API Key 收（旧的 Cookie 不够），建出来的实例是 PigGo 自己的站点类型。
func TestSiteRegistry_CreateSite_PigGo(t *testing.T) {
	registry := v2.NewSiteRegistry(nil)

	meta, ok := registry.Get("piggo")
	require.True(t, ok)
	assert.Equal(t, v2.SitePigGo, meta.Kind)
	assert.Equal(t, v2.AuthMethodAPIKey, meta.AuthMethod)
	assert.Equal(t, "https://api.piggo.me/", meta.DefaultBaseURL)

	_, err := registry.CreateSite("piggo", v2.SiteCredentials{Cookie: "c_secure_uid=1"}, "")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "requires API key")

	site, err := registry.CreateSite("piggo", v2.SiteCredentials{APIKey: "FAKE_TEST_PIGGO_TOKEN"}, "")
	require.NoError(t, err)
	assert.Equal(t, "piggo", site.ID())
	assert.Equal(t, v2.SitePigGo, site.Kind())
}

// TTG 用 Cookie：凭据入口按 Cookie 收，建出来的实例是 TTG 自己的站点类型。
func TestSiteRegistry_CreateSite_TTG(t *testing.T) {
	registry := v2.NewSiteRegistry(nil)

	meta, ok := registry.Get("ttg")
	require.True(t, ok)
	assert.Equal(t, v2.SiteTTG, meta.Kind)
	assert.Equal(t, v2.AuthMethodCookie, meta.AuthMethod)

	_, err := registry.CreateSite("ttg", v2.SiteCredentials{}, "")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "requires cookie")

	site, err := registry.CreateSite("ttg", v2.SiteCredentials{Cookie: "uid=1; pass=FAKE"}, "")
	require.NoError(t, err)
	assert.Equal(t, "ttg", site.ID())
	assert.Equal(t, v2.SiteTTG, site.Kind())
}

// TorrentLeech 用 Cookie：凭据入口按 Cookie 收，建出来的实例是 TorrentLeech 自己的站点类型。
func TestSiteRegistry_CreateSite_TorrentLeech(t *testing.T) {
	registry := v2.NewSiteRegistry(nil)

	meta, ok := registry.Get("torrentleech")
	require.True(t, ok)
	assert.Equal(t, v2.SiteTorrentLeech, meta.Kind)
	assert.Equal(t, v2.AuthMethodCookie, meta.AuthMethod)

	_, err := registry.CreateSite("torrentleech", v2.SiteCredentials{}, "")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "requires cookie")

	site, err := registry.CreateSite("torrentleech", v2.SiteCredentials{Cookie: "PHPSESSID=FAKE_TEST_SESSION"}, "")
	require.NoError(t, err)
	assert.Equal(t, "torrentleech", site.ID())
	assert.Equal(t, v2.SiteTorrentLeech, site.Kind())
}

func TestSiteRegistry_CreateSite_CustomBaseURL(t *testing.T) {
	registry := v2.NewSiteRegistry(nil)

	customURL := "https://custom.example.com"
	site, err := registry.CreateSite("mteam", v2.SiteCredentials{APIKey: "test-api-key"}, customURL)
	assert.NoError(t, err)
	assert.NotNil(t, site)
}

func TestSiteRegistry_CreateSite_NotFound(t *testing.T) {
	registry := v2.NewSiteRegistry(nil)

	_, err := registry.CreateSite("nonexistent", v2.SiteCredentials{}, "")
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "not found in registry")
}

func TestSiteCredentials(t *testing.T) {
	creds := v2.SiteCredentials{
		Cookie: "my-cookie",
		APIKey: "my-api-key",
	}

	assert.Equal(t, "my-cookie", creds.Cookie)
	assert.Equal(t, "my-api-key", creds.APIKey)
}
