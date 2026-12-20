package web

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	"github.com/sunerpy/pt-tools/global"
	"github.com/sunerpy/pt-tools/internal"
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

// qbitStateServer 是能指定「种子已在下载器里」「加入失败」的 qB 假服务。
func qbitStateServer(t *testing.T, exists, addFails bool) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/v2/auth/login":
			_, _ = w.Write([]byte("Ok."))
		case "/api/v2/app/version":
			_, _ = w.Write([]byte("v4.6.0"))
		case "/api/v2/torrents/properties":
			if !exists {
				w.WriteHeader(http.StatusNotFound)
				return
			}
			_, _ = w.Write([]byte(`{"save_path":"/downloads"}`))
		case "/api/v2/sync/maindata":
			_, _ = w.Write([]byte(`{"server_state":{"free_space_on_disk":1099511627776}}`))
		case "/api/v2/torrents/add":
			if addFails {
				w.WriteHeader(http.StatusInternalServerError)
				return
			}
			_, _ = w.Write([]byte("Ok."))
		case "/api/v2/torrents/info":
			_, _ = w.Write([]byte(`[]`))
		default:
			w.WriteHeader(http.StatusOK)
		}
	}))
}

// 种子已经在下载器里（跳过）时也给已有的记录补上 H&R：升级前从网页推送、没记下标记的种子，再推一次带 H&R 的搜索结果就受保护；
// 加入失败时不记。
func TestProcessTorrentPush_HRMarkOnSkippedNotOnFailure(t *testing.T) {
	server, db := newHRPushServer(t)
	old := "old-hash"
	require.NoError(t, db.Create(&models.TorrentInfo{SiteName: "hdsky", TorrentID: "21", TorrentHash: &old}).Error)
	use := func(exists, addFails bool) {
		mock := qbitStateServer(t, exists, addFails)
		t.Cleanup(mock.Close)
		require.NoError(t, db.Model(&models.DownloaderSetting{}).Where("id = ?", 1).Update("url", mock.URL).Error)
	}
	push := func(id string) TorrentPushResponse {
		req := httptest.NewRequest(http.MethodPost, "/api/v2/torrents/push", nil)
		return server.processTorrentPush(req, TorrentPushRequest{
			DownloadURL: "/api/site/hdsky/torrent/" + id + "/download", DownloaderIDs: []uint{1}, TorrentTitle: "T" + id, HasHR: true,
		})
	}

	use(true, false)
	resp := push("21")
	require.True(t, resp.Success, resp.Message)
	require.True(t, resp.Results[0].Skipped)
	marked := pushedRecord(t, db, "21")
	assert.True(t, marked.HasHR, "跳过时也补上已有记录的标记")
	assert.Equal(t, 72, marked.HRSeedTimeH)

	use(true, false)
	resp = push("22")
	require.True(t, resp.Results[0].Skipped)
	var n int64
	require.NoError(t, db.Model(&models.TorrentInfo{}).Where("site_name = ? AND torrent_id = ?", "hdsky", "22").Count(&n).Error)
	assert.Zero(t, n, "没有记录时不新建")

	use(false, true)
	resp = push("23")
	require.False(t, resp.Success)
	var failed models.TorrentInfo
	if err := db.Where("site_name = ? AND torrent_id = ?", "hdsky", "23").First(&failed).Error; err == nil {
		assert.False(t, failed.HasHR, "加入失败时不记")
	}
}

// 改为辅种（#933）也记 H&R：辅种任务建好时推送前辅种给这个种子写了种子记录（辅种成了以后按它认种子，H&R 照它），
// 带 H&R 的搜索结果改为辅种时给这条记录记上 H&R 与站点设置的做种要求，自动删种按它保护；
// 没带标记的不记，没找到能辅种的种子（这次没推）时也不记。
func TestTorrentPushReseedChoose_RecordsHRMark(t *testing.T) {
	e := newReseedPushEnv(t)
	db := global.GlobalDB.DB
	require.NoError(t, db.Table("site_settings").Create(map[string]any{
		"name": "hdsky", "auth_method": "cookie", "enabled": true, "hr_seed_time_h": 72,
	}).Error)
	push := func(id string, hr bool) TorrentPushResponse {
		req := httptest.NewRequest(http.MethodPost, "/api/v2/torrents/push", nil)
		return e.server.processTorrentPush(req, TorrentPushRequest{
			DownloadURL: "/api/site/hdsky/torrent/" + id + "/download", DownloaderIDs: []uint{e.dlID}, TorrentTitle: "Movie." + id,
			Reseed: pushReseedChoose, HasHR: hr,
		})
	}

	e.f.res = internal.PushReseedResult{Action: internal.PushReseedQueued, DownloaderID: e.dlID, DownloaderName: "qbmock", JobID: 5, Message: "已改为辅种"}
	resp := push("1", true)
	require.True(t, resp.Success, resp.Message)
	marked := pushedRecord(t, db, "1")
	assert.True(t, marked.HasHR, "改为辅种也记下 H&R")
	assert.Equal(t, 72, marked.HRSeedTimeH, "做种要求按站点设置")

	resp = push("2", false)
	require.True(t, resp.Success, resp.Message)
	assert.False(t, pushedRecord(t, db, "2").HasHR, "没带标记的不记")

	e.f.res = internal.PushReseedResult{}
	resp = push("3", true)
	require.False(t, resp.Success)
	var n int64
	require.NoError(t, db.Model(&models.TorrentInfo{}).Where("site_name = ? AND torrent_id = ? AND has_hr", "hdsky", "3").Count(&n).Error)
	assert.Zero(t, n, "没找到能辅种的种子、这次没推时不记")
	assert.Nil(t, e.added, "改为辅种不往选的下载器加种子")
}
