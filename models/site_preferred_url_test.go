package models

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// 升级（#1001）：AutoMigrate 给已有的站点表加上 preferred_url，旧行是空串（用站点定义的第一个地址），别的列不变。
func TestSiteSetting_UpgradeAddsPreferredURL(t *testing.T) {
	db := newMemDB(t)
	type oldSiteSetting struct {
		ID              uint   `gorm:"primaryKey"`
		Name            string `gorm:"uniqueIndex;size:64;not null"`
		BaseURL         string `gorm:"size:512"`
		Enabled         bool
		AuthMethod      string `gorm:"size:16;not null"`
		CookieEncrypted string `gorm:"type:text"`
		APIUrl          string `gorm:"size:512"`
		IsBuiltin       bool
	}
	require.NoError(t, db.Table("site_settings").AutoMigrate(&oldSiteSetting{}))
	require.NoError(t, db.Table("site_settings").Create(&oldSiteSetting{
		Name: "gtkpw", BaseURL: "https://pt.gtkpw.xyz/", Enabled: true, AuthMethod: "cookie", CookieEncrypted: "cipher", IsBuiltin: true,
	}).Error)
	require.False(t, db.Migrator().HasColumn(&SiteSetting{}, "preferred_url"))

	require.NoError(t, db.AutoMigrate(&SiteSetting{}))
	assert.True(t, db.Migrator().HasColumn(&SiteSetting{}, "preferred_url"))
	var row SiteSetting
	require.NoError(t, db.Where("name = ?", "gtkpw").First(&row).Error)
	assert.Empty(t, row.PreferredURL)
	assert.Equal(t, "https://pt.gtkpw.xyz/", row.BaseURL)
	assert.Equal(t, "cipher", row.CookieEncrypted)
	assert.True(t, row.Enabled)
}

// RequestBaseURL 是新建站点实例时交给 CreateSite 的地址：选了首选地址用它，否则照旧用 APIUrl（空串是站点定义的第一个地址）。
func TestSiteConfig_RequestBaseURL(t *testing.T) {
	assert.Empty(t, SiteConfig{}.RequestBaseURL())
	assert.Equal(t, "https://api.m-team.cc", SiteConfig{APIUrl: "https://api.m-team.cc"}.RequestBaseURL())
	assert.Equal(t, "https://t.myaltbox.com/", SiteConfig{PreferredURL: "https://t.myaltbox.com/"}.RequestBaseURL())
	assert.Equal(t, "https://kp.m-team.cc", SiteConfig{APIUrl: "https://api.m-team.cc", PreferredURL: "https://kp.m-team.cc"}.RequestBaseURL())
}

// 每次启动按站点定义对齐站点（SyncSitesFromRegistry）时不动用户选的首选地址。
func TestSyncSitesFromRegistry_KeepsPreferredURL(t *testing.T) {
	db := newMemDB(t, &SiteSetting{}, &RSSSubscription{})
	require.NoError(t, db.Create(&SiteSetting{Name: "gtkpw", AuthMethod: "cookie", IsBuiltin: true, PreferredURL: "https://t.myaltbox.com/"}).Error)
	require.NoError(t, SyncSitesFromRegistry(db, []RegisteredSite{{ID: "gtkpw", Name: "GTKPW", AuthMethod: "cookie", DefaultBaseURL: "https://pt.gtkpw.xyz/"}}))
	var row SiteSetting
	require.NoError(t, db.Where("name = ?", "gtkpw").First(&row).Error)
	assert.Equal(t, "https://t.myaltbox.com/", row.PreferredURL)
	assert.Equal(t, "https://pt.gtkpw.xyz/", row.BaseURL)
}
