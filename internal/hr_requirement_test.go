package internal

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/sunerpy/pt-tools/global"
	"github.com/sunerpy/pt-tools/models"
)

// #542：SiteHRUploadRatio 读站点设置里填的「H&R 上传量达标」；没填、站点不存在、库不可用时为 0（不按上传量）。
func TestSiteHRUploadRatio(t *testing.T) {
	setupTestDB(t)
	t.Cleanup(func() { global.GlobalDB = nil })
	require.NoError(t, global.GlobalDB.DB.Create(&models.SiteSetting{Name: "hdsky", AuthMethod: "cookie", HRUploadRatio: 0.9}).Error)
	require.NoError(t, global.GlobalDB.DB.Create(&models.SiteSetting{Name: "btschool", AuthMethod: "cookie"}).Error)

	assert.InDelta(t, 0.9, SiteHRUploadRatio("hdsky"), 1e-9)
	assert.Zero(t, SiteHRUploadRatio("btschool"), "没填")
	assert.Zero(t, SiteHRUploadRatio("nosuchsite"), "站点不存在")
	assert.Zero(t, SiteHRUploadRatio(""))

	global.GlobalDB = nil
	assert.Zero(t, SiteHRUploadRatio("hdsky"), "库不可用")
}

func TestPushHRSourceMonotone(t *testing.T) {
	prev := global.GlobalDB
	t.Cleanup(func() { global.GlobalDB = prev })
	setupTestDB(t)
	req := PushTorrentRequest{SiteID: "btschool", TorrentID: "123", Meta: &PushTorrentMeta{HRSource: models.NewHRSource(true, false)}}
	save := func() models.TorrentInfo {
		t.Helper()
		require.NoError(t, upsertPushRecord(req, "hash"))
		var got models.TorrentInfo
		require.NoError(t, global.GlobalDB.DB.Where("site_name = ? AND torrent_id = ?", req.SiteID, req.TorrentID).First(&got).Error)
		return got
	}
	plain := save()
	require.Equal(t, models.NewHRSource(true, false), plain.HRSource)
	require.False(t, plain.HasHR)
	req.Meta = &PushTorrentMeta{HRSource: models.NewHRSource(true, true), HasHR: true, HRSeedTimeH: 96}
	require.True(t, save().HasHR)
	req.Meta = &PushTorrentMeta{HRSource: models.NewHRSource(true, false)}
	kept := save()
	require.True(t, kept.HasHR)
	require.Equal(t, 96, kept.HRSeedTimeH)
	require.Equal(t, models.NewHRSource(true, true), kept.HRSource)
}

func TestExistingAppHRMarked(t *testing.T) {
	prev := global.GlobalDB
	t.Cleanup(func() { global.GlobalDB = prev })
	setupTestDB(t)
	db := global.GlobalDB.DB
	require.NoError(t, db.AutoMigrate(&models.TorrentInfoArchive{}))
	source := models.NewHRSource(true, false)
	for _, hash := range []string{"hash", "other"} {
		require.NoError(t, db.Create(&models.TorrentInfoArchive{SiteName: "btschool", TorrentID: "123", TorrentHash: &hash, HRSource: source}).Error)
	}
	req := PushTorrentRequest{SiteID: "btschool", TorrentID: "123", Meta: &PushTorrentMeta{HRSource: models.NewHRSource(true, true), HasHR: true, HRSeedTimeH: 96}}
	require.NoError(t, req.verifyExistingHR(t.Context(), "hash"))
	var rows []models.TorrentInfoArchive
	require.NoError(t, db.Order("id").Find(&rows).Error)
	require.True(t, rows[0].HasHR)
	require.Equal(t, 96, rows[0].HRSeedTimeH)
	require.Equal(t, models.NewHRSource(true, true), rows[0].HRSource)
	require.False(t, rows[1].HasHR)
}
