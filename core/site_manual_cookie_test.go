package core

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/sunerpy/pt-tools/models"
	_ "github.com/sunerpy/pt-tools/site/v2/definitions"
)

func TestColaPTManualCookieSave(t *testing.T) {
	db, err := OpenTestDB(t)
	require.NoError(t, err)
	s := NewConfigStore(db)
	cfg := models.SiteConfig{AuthMethod: "cookie_and_api_key", APIKey: "test-key", Enabled: boolPtr(true), UploadLimitKBs: 12}
	require.NoError(t, s.UpsertSiteWithRSS("colapt", cfg))
	invalid := "other=PRIVATE"
	cfg.Cookie = invalid
	cfg.UploadLimitKBs = 34
	require.ErrorContains(t, s.UpsertSiteWithRSS("colapt", cfg), "reelcore_session")
	_, err = s.UpsertSite("colapt", cfg)
	require.ErrorContains(t, err, "reelcore_session")
	require.ErrorContains(t, s.UpdateSiteOptions("colapt", SiteOptions{Cookie: &invalid, UploadLimitKBs: &cfg.UploadLimitKBs}), "reelcore_session")
	require.Error(t, s.SaveSiteCredentials("colapt", &invalid, nil, nil))
	sc, err := s.GetSiteConf("colapt")
	require.NoError(t, err)
	assert.Empty(t, sc.Cookie)
	assert.Equal(t, 12, sc.UploadLimitKBs)
	assert.Equal(t, "test-key", sc.APIKey)

	cfg.Cookie = "other=PRIVATE; reelcore_session=first"
	require.NoError(t, s.UpsertSiteWithRSS("colapt", cfg))
	cfg.Cookie = ""
	require.NoError(t, s.UpsertSiteWithRSS("colapt", cfg))
	sc, err = s.GetSiteConf("colapt")
	require.NoError(t, err)
	assert.Equal(t, "reelcore_session=first", sc.Cookie)
	update := "reelcore_session=second; ignored=PRIVATE"
	require.NoError(t, s.UpdateSiteOptions("colapt", SiteOptions{Cookie: &update}))
	sc, err = s.GetSiteConf("colapt")
	require.NoError(t, err)
	assert.Equal(t, "reelcore_session=second", sc.Cookie)
	var row models.SiteSetting
	require.NoError(t, db.DB.Where("name = ?", "colapt").First(&row).Error)
	assert.Empty(t, row.Cookie)
	assert.NotContains(t, row.CookieEncrypted, "second")
	bad, err := s.SetSiteCookies(t.Context(), map[models.SiteGroup]string{"colapt": "reelcore_session=auto"})
	require.NoError(t, err)
	require.Error(t, bad["colapt"])
	sc, err = s.GetSiteConf("colapt")
	require.NoError(t, err)
	assert.Equal(t, "reelcore_session=second", sc.Cookie)
	empty := ""
	require.NoError(t, s.UpdateSiteOptions("colapt", SiteOptions{Cookie: &empty}))
	sc, err = s.GetSiteConf("colapt")
	require.NoError(t, err)
	assert.Empty(t, sc.Cookie)
}
