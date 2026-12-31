package v2

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/sunerpy/pt-tools/models"
)

func TestSiteDefinitionMatchURL(t *testing.T) {
	def := &SiteDefinition{
		ID:         "multi",
		URLs:       []string{"https://a.example.org/", "https://B.example.org"},
		WebURL:     "https://web.example.org",
		LegacyURLs: []string{"https://old.example.org/"},
	}
	cases := []struct {
		raw  string
		want string
		ok   bool
	}{
		{"https://a.example.org/", "https://a.example.org/", true},
		{"https://a.example.org", "https://a.example.org/", true},
		{"  HTTPS://A.Example.ORG//  ", "https://a.example.org/", true},
		{"https://b.example.org/", "https://B.example.org", true},
		// 只认站点地址：网页地址、旧地址不能当首选地址
		{"https://web.example.org", "", false},
		{"https://old.example.org/", "", false},
		// 协议、路径、主机不同都不算
		{"http://a.example.org/", "", false},
		{"https://a.example.org/index.php", "", false},
		{"https://a.example.org.evil.test/", "", false},
		{"https://evil.test/?https://a.example.org/", "", false},
		{"", "", false},
		{"   ", "", false},
	}
	for _, c := range cases {
		got, ok := def.MatchURL(c.raw)
		assert.Equal(t, c.ok, ok, c.raw)
		assert.Equal(t, c.want, got, c.raw)
	}
	var nilDef *SiteDefinition
	_, ok := nilDef.MatchURL("https://a.example.org/")
	assert.False(t, ok)
}

func TestResolvePreferredURL(t *testing.T) {
	def := &SiteDefinition{ID: "preferredresolvetest", Name: "首选地址测试", Schema: SchemaNexusPHP, URLs: []string{"https://one.example.org/", "https://two.example.org/"}}
	GetDefinitionRegistry().Register(def)

	assert.Equal(t, "https://two.example.org/", ResolvePreferredURL(def.ID, "HTTPS://TWO.example.org"))
	assert.Equal(t, "https://one.example.org/", ResolvePreferredURL(def.ID, "https://one.example.org/"))
	assert.Empty(t, ResolvePreferredURL(def.ID, ""), "空串是用第一个地址")
	assert.Empty(t, ResolvePreferredURL(def.ID, "https://gone.example.org/"), "站点定义去掉了的地址不再用")
	assert.Empty(t, ResolvePreferredURL("no-such-site-for-preferred", "https://one.example.org/"), "没有站点定义")
}

func TestSettingRequestBaseURL(t *testing.T) {
	def := &SiteDefinition{ID: "preferredsettingtest", Name: "首选地址测试", Schema: SchemaNexusPHP, URLs: []string{"https://one.example.org/", "https://two.example.org/"}}
	GetDefinitionRegistry().Register(def)

	assert.Equal(t, "https://two.example.org/", SettingRequestBaseURL(models.SiteSetting{Name: def.ID, PreferredURL: "https://two.example.org"}))
	assert.Equal(t, "https://two.example.org/", SettingRequestBaseURL(models.SiteSetting{Name: "PreferredSettingTest", PreferredURL: "https://two.example.org/"}))
	assert.Empty(t, SettingRequestBaseURL(models.SiteSetting{Name: def.ID}), "没选：交给 CreateSite 用第一个地址")
	assert.Equal(t, "https://api.example.org", SettingRequestBaseURL(models.SiteSetting{Name: def.ID, APIUrl: "https://api.example.org"}))
	assert.Equal(t, "https://api.example.org", SettingRequestBaseURL(models.SiteSetting{Name: def.ID, APIUrl: "https://api.example.org", PreferredURL: "https://gone.example.org/"}),
		"不在定义里的首选地址不用")
}

// 定义里另有网页地址（WebURL）的站点（M-Team、猪猪）：请求发到接口地址（BaseURL/api/…），网页前端不一定有这些接口，
// 选了网页前端可能整个站点都用不了，所以不能选首选地址；库里存了也当作没选，照旧用站点设置里的接口地址。
func TestPreferredURLIgnoredForWebURLSites(t *testing.T) {
	def := &SiteDefinition{
		ID: "preferredweburltest", Name: "首选地址测试", Schema: SchemaMTorrent,
		URLs: []string{"https://api.example.org/", "https://web.example.org/"}, WebURL: "https://web.example.org/",
	}
	GetDefinitionRegistry().Register(def)

	assert.Empty(t, ResolvePreferredURL(def.ID, "https://web.example.org/"), "网页地址另算的站点不用首选地址")
	assert.Empty(t, ResolvePreferredURL(def.ID, "https://api.example.org/"))
	assert.Equal(t, "https://api.example.org", SettingRequestBaseURL(models.SiteSetting{
		Name: def.ID, APIUrl: "https://api.example.org", PreferredURL: "https://web.example.org/",
	}), "照旧用站点设置里的接口地址")
}
