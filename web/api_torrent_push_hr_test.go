package web

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	"github.com/sunerpy/pt-tools/models"
)

// newHRPushServer 是推送 H&R 测试用的环境：qB 假服务、站点设置里填了 72 小时的 H&R 做种要求。
func newHRPushServer(t *testing.T) (*Server, *gorm.DB) {
	t.Helper()
	writeWebTestSecretKey(t)
	server, db := setupTestServer(t)
	require.NoError(t, db.AutoMigrate(&models.TorrentInfo{}, &models.DownloaderSetting{}, &models.SiteSetting{}, &models.SettingsGlobal{}))
	require.NoError(t, db.Create(&models.SettingsGlobal{DownloadDir: "downloads", CleanupDiskProtect: false}).Error)
	require.NoError(t, db.Table("site_settings").Create(map[string]any{
		"name": "hdsky", "auth_method": "cookie", "enabled": true, "hr_seed_time_h": 72,
	}).Error)
	mock := qbitMockServer(t)
	t.Cleanup(mock.Close)
	require.NoError(t, db.Create(&models.DownloaderSetting{Name: "qbmock", Type: "qbittorrent", URL: mock.URL, Enabled: true}).Error)
	withOrchestrator(t, &fakeV2Site{id: "hdsky", name: "HDSky", data: minimalTorrentBytes(4096)})
	return server, db
}

func pushedRecord(t *testing.T, db *gorm.DB, id string) models.TorrentInfo {
	t.Helper()
	var row models.TorrentInfo
	require.NoError(t, db.Where("site_name = ? AND torrent_id = ?", "hdsky", id).First(&row).Error)
	return row
}

// #936：网页搜索推送带上搜索结果里的 H&R 标记，推送成功后记进种子记录，做种要求按站点设置算，自动删种按它保护；
// 没带标记的推送不改记录里已有的标记（RSS 读详情页时记下的）。
func TestProcessTorrentPush_RecordsHRMark(t *testing.T) {
	server, db := newHRPushServer(t)
	keep := "kept-hash"
	require.NoError(t, db.Create(&models.TorrentInfo{SiteName: "hdsky", TorrentID: "3", TorrentHash: &keep, HasHR: true, HRSeedTimeH: 48}).Error)

	push := func(id string, hr bool) {
		req := httptest.NewRequest(http.MethodPost, "/api/v2/torrents/push", nil)
		resp := server.processTorrentPush(req, TorrentPushRequest{
			DownloadURL: "/api/site/hdsky/torrent/" + id + "/download", DownloaderIDs: []uint{1}, TorrentTitle: "T" + id, HasHR: hr,
		})
		require.True(t, resp.Success, resp.Message)
		require.Len(t, resp.Results, 1)
		require.False(t, resp.Results[0].Skipped)
	}
	push("1", true)
	push("2", false)
	push("3", false)

	marked := pushedRecord(t, db, "1")
	assert.True(t, marked.HasHR)
	assert.Equal(t, 72, marked.HRSeedTimeH, "做种要求按站点设置")
	plain := pushedRecord(t, db, "2")
	assert.False(t, plain.HasHR)
	assert.Zero(t, plain.HRSeedTimeH)
	kept := pushedRecord(t, db, "3")
	assert.True(t, kept.HasHR, "没带标记的推送不清掉已有的标记")
	assert.Equal(t, 48, kept.HRSeedTimeH)
}

// 批量推送的每一项也带 H&R 标记。
func TestProcessBatchTorrentPush_RecordsHRMark(t *testing.T) {
	server, db := newHRPushServer(t)
	req := httptest.NewRequest(http.MethodPost, "/api/v2/torrents/batch-push", nil)
	resp := server.processBatchTorrentPush(req, BatchTorrentPushRequest{
		Torrents: []TorrentPushItem{
			{DownloadURL: "/api/site/hdsky/torrent/11/download", TorrentTitle: "marked", HasHR: true},
			{DownloadURL: "/api/site/hdsky/torrent/12/download", TorrentTitle: "plain"},
		},
		DownloaderIDs: []uint{1},
	})
	require.Equal(t, 2, resp.SuccessCount, "%+v", resp.Results)
	assert.True(t, pushedRecord(t, db, "11").HasHR)
	assert.Equal(t, 72, pushedRecord(t, db, "11").HRSeedTimeH)
	assert.False(t, pushedRecord(t, db, "12").HasHR)
}
