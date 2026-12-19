package web

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/sunerpy/pt-tools/core"
	"github.com/sunerpy/pt-tools/global"
	"github.com/sunerpy/pt-tools/internal"
	"github.com/sunerpy/pt-tools/models"
	"github.com/sunerpy/pt-tools/scheduler"
	"github.com/sunerpy/pt-tools/thirdpart/downloader"
)

// ==== merged from api_dl_cloak_cov3_test.go ====
func TestApiAddDownloaderTorrent_ListEnabledAndGetDownloaderError(t *testing.T) {
	fake := &fakeDownloader{freSpace: 1 << 40}
	server, _ := setupServerWithFakeDownloader(t, fake)
	gs, err := server.store.GetGlobalSettings()
	require.NoError(t, err)
	require.NoError(t, server.store.SaveGlobalSettings(gs))
	require.NoError(t, global.GlobalDB.DB.Model(&models.SettingsGlobal{}).
		Where("1 = 1").Update("cleanup_disk_protect", false).Error)

	// A second enabled downloader present in DB but NOT registered in the manager,
	// exercising the GetDownloader error branch.
	require.NoError(t, global.GlobalDB.DB.Create(&models.DownloaderSetting{
		Name: "phantom", Type: "qbittorrent", URL: "http://127.0.0.1:2", Enabled: true,
	}).Error)

	body, _ := json.Marshal(AddDownloaderTorrentRequest{
		MagnetLink: "magnet:?xt=urn:btih:abc",
	})
	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/downloader-torrents/add", bytes.NewReader(body))
	server.apiAddDownloaderTorrent(w, req)
	require.Equal(t, http.StatusOK, w.Code)
	var resp AddDownloaderTorrentResponse
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
	assert.GreaterOrEqual(t, resp.SuccessCount+resp.FailedCount, 1)
}

func TestApiCloakTest_TokenFromStoreOnly(t *testing.T) {
	srv, store, cleanup := newCloakTestServer(t)
	defer cleanup()

	mock := newCloakManagerMock(t, func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"status":"ok","version":"2.0.0"}`))
	})
	defer mock.Close()

	require.NoError(t, store.SaveCloakConfig(mock.URL, "stored-tok", false, nil))

	// Provide endpoint in request but NO token -> token loaded from store.
	body := map[string]any{"endpoint": mock.URL}
	w := httptest.NewRecorder()
	srv.apiCloakTest(w, cloakAuthedReq(http.MethodPost, "/api/cloak/test", body))
	require.Equal(t, http.StatusOK, w.Code)
	var out map[string]any
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &out))
	assert.Equal(t, "success", out["category"])
}

// ==== merged from api_downloader_torrents_cov2_test.go ====
func TestApiDownloaderTorrentActions_MoreBranches(t *testing.T) {
	fake := &fakeDownloader{torrents: sampleTorrents()}
	server, _ := setupServerWithFakeDownloader(t, fake)

	t.Run("bad body", func(t *testing.T) {
		w := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, "/api/downloader-torrents/batch-action", bytes.NewBufferString(`{bad`))
		server.apiDownloaderTorrentActions(w, req)
		assert.Equal(t, http.StatusBadRequest, w.Code)
	})

	t.Run("empty targets", func(t *testing.T) {
		body, _ := json.Marshal(BatchTorrentActionRequest{Action: "pause"})
		w := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, "/api/downloader-torrents/batch-action", bytes.NewReader(body))
		server.apiDownloaderTorrentActions(w, req)
		assert.Equal(t, http.StatusOK, w.Code)
	})

	t.Run("empty action", func(t *testing.T) {
		body, _ := json.Marshal(BatchTorrentActionRequest{Targets: []TorrentActionTarget{{DownloaderID: 1, TaskID: "t1"}}})
		w := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, "/api/downloader-torrents/batch-action", bytes.NewReader(body))
		server.apiDownloaderTorrentActions(w, req)
		assert.Equal(t, http.StatusBadRequest, w.Code)
	})

	t.Run("unsupported action", func(t *testing.T) {
		body, _ := json.Marshal(BatchTorrentActionRequest{
			Action: "bogus", Targets: []TorrentActionTarget{{DownloaderID: 1, TaskID: "t1"}},
		})
		w := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, "/api/downloader-torrents/batch-action", bytes.NewReader(body))
		server.apiDownloaderTorrentActions(w, req)
		assert.Equal(t, http.StatusBadRequest, w.Code)
	})

	t.Run("set_location without path fails per target", func(t *testing.T) {
		body, _ := json.Marshal(BatchTorrentActionRequest{
			Action: "set_location", Targets: []TorrentActionTarget{{DownloaderID: 1, TaskID: "t1"}},
		})
		w := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, "/api/downloader-torrents/batch-action", bytes.NewReader(body))
		server.apiDownloaderTorrentActions(w, req)
		require.Equal(t, http.StatusOK, w.Code)
		var resp BatchTorrentActionResponse
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
		assert.Equal(t, 1, resp.FailedCount)
	})

	t.Run("set_location with path succeeds", func(t *testing.T) {
		body, _ := json.Marshal(BatchTorrentActionRequest{
			Action: "set_location", SavePath: "/downloads",
			Targets: []TorrentActionTarget{{DownloaderID: 1, TaskID: "t1"}},
		})
		w := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, "/api/downloader-torrents/batch-action", bytes.NewReader(body))
		server.apiDownloaderTorrentActions(w, req)
		require.Equal(t, http.StatusOK, w.Code)
		var resp BatchTorrentActionResponse
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
		assert.Equal(t, 1, resp.SuccessCount)
	})
}

func TestApiDownloaderTorrentActions_BatchError(t *testing.T) {
	fake := &fakeDownloader{torrents: sampleTorrents(), pauseErr: assertErr("pausefail")}
	server, _ := setupServerWithFakeDownloader(t, fake)

	body, _ := json.Marshal(BatchTorrentActionRequest{
		Action: "pause", Targets: []TorrentActionTarget{{DownloaderID: 1, TaskID: "t1"}},
	})
	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/downloader-torrents/batch-action", bytes.NewReader(body))
	server.apiDownloaderTorrentActions(w, req)
	require.Equal(t, http.StatusOK, w.Code)
	var resp BatchTorrentActionResponse
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
	assert.Equal(t, 1, resp.FailedCount)
}

func TestApiDownloaderTorrentDetail_ErrorBranches(t *testing.T) {
	server, _ := setupServerWithFakeDownloader(t, &fakeDownloader{getErr: assertErr("nope")})

	t.Run("method not allowed", func(t *testing.T) {
		w := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, "/api/downloader-torrents/detail", nil)
		server.apiDownloaderTorrentDetail(w, req)
		assert.Equal(t, http.StatusMethodNotAllowed, w.Code)
	})

	t.Run("missing params", func(t *testing.T) {
		w := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/api/downloader-torrents/detail", nil)
		server.apiDownloaderTorrentDetail(w, req)
		assert.Equal(t, http.StatusBadRequest, w.Code)
	})

	t.Run("invalid downloader id", func(t *testing.T) {
		w := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/api/downloader-torrents/detail?downloader_id=abc&task_id=t1", nil)
		server.apiDownloaderTorrentDetail(w, req)
		assert.Equal(t, http.StatusBadRequest, w.Code)
	})

	t.Run("downloader not found", func(t *testing.T) {
		w := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/api/downloader-torrents/detail?downloader_id=999&task_id=t1", nil)
		server.apiDownloaderTorrentDetail(w, req)
		assert.Equal(t, http.StatusNotFound, w.Code)
	})

	t.Run("get torrent error", func(t *testing.T) {
		w := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/api/downloader-torrents/detail?downloader_id=1&task_id=t1", nil)
		server.apiDownloaderTorrentDetail(w, req)
		assert.Equal(t, http.StatusBadGateway, w.Code)
	})
}

func TestApiAddDownloaderTorrent_TorrentFileSuccess(t *testing.T) {
	fake := &fakeDownloader{
		addResult: downloader.AddTorrentResult{Success: true, ID: "new1", Hash: "h1", Message: "ok"},
		freSpace:  1 << 40,
	}
	server, _ := setupServerWithFakeDownloader(t, fake)
	require.NoError(t, global.GlobalDB.DB.Model(&models.SettingsGlobal{}).
		Where("1 = 1").Update("cleanup_disk_protect", false).Error)
	f := withForgetReseeder(t)

	req := AddDownloaderTorrentRequest{
		DownloaderIDs: []uint{1},
		TorrentBase64: base64.StdEncoding.EncodeToString(minimalTorrentBytes(1024)),
		AddPaused:     true,
		SavePath:      "/dl",
		Category:      "movie",
		Tags:          "hd",
	}
	body, _ := json.Marshal(req)
	w := httptest.NewRecorder()
	r := httptest.NewRequest(http.MethodPost, "/api/downloader-torrents/add", bytes.NewReader(body))
	server.apiAddDownloaderTorrent(w, r)
	require.Equal(t, http.StatusOK, w.Code)
	var resp AddDownloaderTorrentResponse
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
	assert.Equal(t, 1, resp.SuccessCount)
	assert.Equal(t, []uint{1}, f.forgotIDs(), "推送前辅种丢掉这台下载器的种子列表缓存（#933 刷流评审）")
}

// forgetPushReseeder 是只记下「丢掉哪台下载器的种子列表缓存」的假推送前辅种。
type forgetPushReseeder struct {
	mu     sync.Mutex
	forgot []uint
}

func (f *forgetPushReseeder) CheckPushReseed(context.Context, internal.PushReseedQuery) (internal.PushReseedResult, error) {
	return internal.PushReseedResult{}, nil
}

func (f *forgetPushReseeder) PushReseedState(context.Context, internal.PushReseedKey) internal.PushReseedState {
	return internal.PushReseedState{}
}

func (f *forgetPushReseeder) ForgetPushList(id uint) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.forgot = append(f.forgot, id)
}

func (f *forgetPushReseeder) forgotIDs() []uint {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]uint(nil), f.forgot...)
}

func withForgetReseeder(t *testing.T) *forgetPushReseeder {
	t.Helper()
	f := &forgetPushReseeder{}
	internal.SetPushReseeder(f)
	t.Cleanup(func() { internal.SetPushReseeder(nil) })
	return f
}

// 下载器页面加种子、开着磁盘保护：加入时预留着种子大小；加入报错或下载器回没加上时还回去，加上了就留着
// （等种子出现在下载器里或过期再放）。
func TestApiAddDownloaderTorrent_AddErrorReleasesBudget(t *testing.T) {
	cases := []struct {
		name   string
		result downloader.AddTorrentResult
		err    error
		kept   bool
		msg    string
	}{
		{name: "加入报错", err: assertErr("addfail"), msg: "addfail"},
		{name: "下载器没加上", result: downloader.AddTorrentResult{Message: "已经有了"}, msg: "已经有了"},
		{name: "加上了", result: downloader.AddTorrentResult{Success: true, Message: "ok", Hash: "h"}, kept: true, msg: "ok"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			internal.GetDiskBudget().Reset()
			t.Cleanup(func() { internal.GetDiskBudget().Reset() })
			during := int64(-1)
			fake := &fakeDownloader{addResult: tc.result, addErr: tc.err, freSpace: 1 << 40}
			fake.onAdd = func() { during = internal.GetDiskBudget().Reserved() }
			server, _ := setupServerWithFakeDownloader(t, fake)
			// 先写下全局设置这一行（测试库里本来没有，没有时按默认值），再打开磁盘保护
			gs, err := server.store.GetGlobalSettings()
			require.NoError(t, err)
			require.NoError(t, server.store.SaveGlobalSettings(gs))
			upd := global.GlobalDB.DB.Model(&models.SettingsGlobal{}).
				Where("1 = 1").Updates(map[string]any{"cleanup_disk_protect": true, "cleanup_min_disk_space_gb": 10})
			require.NoError(t, upd.Error)
			require.Equal(t, int64(1), upd.RowsAffected, "开着磁盘保护，保底 10 GB")

			body, _ := json.Marshal(AddDownloaderTorrentRequest{
				DownloaderIDs: []uint{1}, TorrentBase64: base64.StdEncoding.EncodeToString(minimalTorrentBytes(1024)),
			})
			w := httptest.NewRecorder()
			server.apiAddDownloaderTorrent(w, httptest.NewRequest(http.MethodPost, "/api/downloader-torrents/add", bytes.NewReader(body)))
			require.Equal(t, http.StatusOK, w.Code)
			var resp AddDownloaderTorrentResponse
			require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
			require.Len(t, resp.Results, 1)
			assert.Equal(t, tc.msg, resp.Results[0].Message, "走到了加入这一步")
			assert.Equal(t, int64(1024), during, "加入时预留着种子大小")
			if tc.kept {
				assert.Equal(t, 1, resp.SuccessCount)
				assert.Equal(t, int64(1024), internal.GetDiskBudget().Reserved(), "加上了的预留留着")
				return
			}
			assert.Equal(t, 1, resp.FailedCount)
			assert.Zero(t, internal.GetDiskBudget().Reserved(), "没加上就还回去")
		})
	}
}

// 下载器页面加种子报错时也让推送前辅种丢掉这台下载器的种子列表缓存：响应超时但其实加进去了（#933 刷流评审）。
func TestApiAddDownloaderTorrent_AddErrorForgetsPushList(t *testing.T) {
	fake := &fakeDownloader{addErr: assertErr("timeout"), freSpace: 1 << 40}
	server, _ := setupServerWithFakeDownloader(t, fake)
	f := withForgetReseeder(t)
	body, _ := json.Marshal(AddDownloaderTorrentRequest{
		DownloaderIDs: []uint{1}, TorrentBase64: base64.StdEncoding.EncodeToString(minimalTorrentBytes(1024)),
	})
	w := httptest.NewRecorder()
	server.apiAddDownloaderTorrent(w, httptest.NewRequest(http.MethodPost, "/api/downloader-torrents/add", bytes.NewReader(body)))
	require.Equal(t, http.StatusOK, w.Code)
	var resp AddDownloaderTorrentResponse
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
	require.Len(t, resp.Results, 1)
	assert.Equal(t, "timeout", resp.Results[0].Message, "走到了加入这一步")
	assert.Equal(t, []uint{1}, f.forgotIDs())
}

// ==== merged from api_downloader_torrents_cov3_test.go ====
func TestApiDownloaderTorrents_ErrorBranches(t *testing.T) {
	t.Run("method not allowed", func(t *testing.T) {
		server, _ := setupTestServer(t)
		w := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, "/api/downloader-torrents", nil)
		server.apiDownloaderTorrents(w, req)
		assert.Equal(t, http.StatusMethodNotAllowed, w.Code)
	})

	t.Run("invalid downloader_id", func(t *testing.T) {
		server, _ := setupServerWithFakeDownloader(t, &fakeDownloader{})
		w := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/api/downloader-torrents?downloader_id=abc", nil)
		server.apiDownloaderTorrents(w, req)
		assert.Equal(t, http.StatusBadRequest, w.Code)
	})

	t.Run("no manager", func(t *testing.T) {
		server, _ := setupTestServer(t)
		w := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/api/downloader-torrents", nil)
		server.apiDownloaderTorrents(w, req)
		assert.Equal(t, http.StatusInternalServerError, w.Code)
	})

	t.Run("list error surfaces empty then ok", func(t *testing.T) {
		fake := &fakeDownloader{listErr: assertErr("listfail")}
		server, _ := setupServerWithFakeDownloader(t, fake)
		w := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/api/downloader-torrents", nil)
		server.apiDownloaderTorrents(w, req)
		require.Equal(t, http.StatusOK, w.Code)
		var resp DownloaderTorrentsResponse
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
		assert.Equal(t, 0, resp.Total)
	})

	t.Run("filter by downloader_id with data", func(t *testing.T) {
		fake := &fakeDownloader{torrents: sampleTorrents()}
		server, id := setupServerWithFakeDownloader(t, fake)
		w := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/api/downloader-torrents?downloader_id=1&page_size=0", nil)
		require.Equal(t, uint(1), id)
		server.apiDownloaderTorrents(w, req)
		require.Equal(t, http.StatusOK, w.Code)
	})
}

func TestApiAddDownloaderTorrent_DiskProtectRejectsMagnet(t *testing.T) {
	fake := &fakeDownloader{freSpace: 1 << 40}
	server, _ := setupServerWithFakeDownloader(t, fake)
	require.NoError(t, global.GlobalDB.DB.Model(&models.SettingsGlobal{}).
		Where("1 = 1").Updates(map[string]any{
		"cleanup_disk_protect":      true,
		"cleanup_min_disk_space_gb": 10.0,
	}).Error)

	body, _ := json.Marshal(AddDownloaderTorrentRequest{
		DownloaderIDs: []uint{1},
		MagnetLink:    "magnet:?xt=urn:btih:abc",
	})
	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/downloader-torrents/add", bytes.NewReader(body))
	server.apiAddDownloaderTorrent(w, req)
	require.Equal(t, http.StatusOK, w.Code)
	var resp AddDownloaderTorrentResponse
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
	assert.Equal(t, 1, resp.FailedCount)
}

func TestApiAddDownloaderTorrent_UnknownDownloaderInList(t *testing.T) {
	fake := &fakeDownloader{
		freSpace: 1 << 40,
	}
	server, _ := setupServerWithFakeDownloader(t, fake)
	require.NoError(t, global.GlobalDB.DB.Model(&models.SettingsGlobal{}).
		Where("1 = 1").Update("cleanup_disk_protect", false).Error)

	body, _ := json.Marshal(AddDownloaderTorrentRequest{
		DownloaderIDs: []uint{1, 999},
		MagnetLink:    "magnet:?xt=urn:btih:abc",
	})
	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/downloader-torrents/add", bytes.NewReader(body))
	server.apiAddDownloaderTorrent(w, req)
	require.Equal(t, http.StatusOK, w.Code)
}

// ==== merged from api_downloader_torrents_cov4_test.go ====
func TestDownloaderTorrentSubHandlers_NoManager(t *testing.T) {
	server, _ := setupTestServer(t)

	handlers := []struct {
		name string
		fn   func(http.ResponseWriter, *http.Request)
		mth  string
	}{
		{"torrents", server.apiDownloaderTorrents, http.MethodGet},
		{"meta", server.apiDownloaderTorrentMeta, http.MethodGet},
		{"transfer-stats", server.apiDownloaderTransferStats, http.MethodGet},
	}
	for _, h := range handlers {
		t.Run(h.name+" no manager", func(t *testing.T) {
			w := httptest.NewRecorder()
			req := httptest.NewRequest(h.mth, "/api/x", nil)
			h.fn(w, req)
			assert.Equal(t, http.StatusInternalServerError, w.Code)
		})
	}
}

func TestDownloaderTorrentSubHandlers_MethodNotAllowed(t *testing.T) {
	server, _ := setupServerWithFakeDownloader(t, &fakeDownloader{})

	handlers := []func(http.ResponseWriter, *http.Request){
		server.apiDownloaderTorrentMeta,
		server.apiDownloaderTransferStats,
	}
	for _, fn := range handlers {
		w := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, "/api/x", nil)
		fn(w, req)
		assert.Equal(t, http.StatusMethodNotAllowed, w.Code)
	}
}

func TestDownloaderTorrentMeta_ListErrSkips(t *testing.T) {
	fake := &fakeDownloader{listErr: assertErr("boom")}
	server, _ := setupServerWithFakeDownloader(t, fake)

	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/downloader-torrents/meta", nil)
	server.apiDownloaderTorrentMeta(w, req)
	assert.Equal(t, http.StatusOK, w.Code)
}

func TestDownloaderTransferStats_WithStatus(t *testing.T) {
	fake := &fakeDownloader{
		status:   downloader.ClientStatus{UpSpeed: 5, DlSpeed: 6, UpData: 70, DlData: 80},
		freSpace: 4096,
	}
	server, _ := setupServerWithFakeDownloader(t, fake)

	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/downloader-torrents/transfer-stats", nil)
	server.apiDownloaderTransferStats(w, req)
	assert.Equal(t, http.StatusOK, w.Code)

	var resp DownloaderTransferStatsResponse
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
	require.Len(t, resp.Downloaders, 1)
	assert.True(t, resp.Downloaders[0].Reachable)
	assert.Empty(t, resp.Downloaders[0].Error)
}

// 两个探测都失败时，条目照样会被追加（前端要按台显示），但必须自报没连上。
//
// 这是一次评审指出的真缺陷：状态栏原来靠「这台出现在 downloaders 里」判「已连接」，
// 而这个循环只要拿到实例就 append —— 取不到数据时各字段留零值。
// acquireDownloader 可能命中缓存实例，Transmission 的实现在普通 RPC 失败后也不清
// healthy 标志，于是一台断线的客户端照样被显示成「已连接」。
func TestDownloaderTransferStats_UnreachableIsReported(t *testing.T) {
	fake := &fakeDownloader{
		statusErr:    assertErr("dial tcp: connection refused"),
		freeSpaceErr: assertErr("dial tcp: connection refused"),
	}
	server, _ := setupServerWithFakeDownloader(t, fake)

	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/downloader-torrents/transfer-stats", nil)
	server.apiDownloaderTransferStats(w, req)
	require.Equal(t, http.StatusOK, w.Code)

	var resp DownloaderTransferStatsResponse
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
	require.Len(t, resp.Downloaders, 1, "取不到数据也要报这一台，否则前端分不清「没配」和「连不上」")
	assert.False(t, resp.Downloaders[0].Reachable)
	assert.Contains(t, resp.Downloaders[0].Error, "connection refused")
	assert.Zero(t, resp.TotalUploadSpeed)
}

// 任务详情必须能从**前端真正用的那个地址**打开：路径形式
// `/api/downloader-torrents/{downloader_id}/{task_id}`，而且要走真实 mux。
//
// 为什么这条测试必须存在：处理器原来只读查询串，于是真实入口恒定 400
// 「downloader_id 和 task_id 不能为空」——「任务详情」在生产里根本打不开。
// 而已有的成功用例是直接调处理器、用查询串传参的，正好绕过这个不一致。
func TestDownloaderTorrentDetail_PathFormThroughMux(t *testing.T) {
	fake := &fakeDownloader{torrents: sampleTorrents()}
	server, _ := setupServerWithFakeDownloader(t, fake)

	mux := http.NewServeMux()
	server.registerDownloaderHubRoutes(mux)
	ts := httptest.NewServer(mux)
	defer ts.Close()

	// 会话 cookie：这些接口都在 s.auth 后面，直接往会话表里塞一条
	const sid = "test-session"
	server.sessions.put(sid, "admin")
	get := func(path string) *http.Response {
		req, err := http.NewRequest(http.MethodGet, ts.URL+path, nil)
		require.NoError(t, err)
		req.AddCookie(&http.Cookie{Name: "session", Value: sid})
		resp, err := ts.Client().Do(req)
		require.NoError(t, err)
		return resp
	}

	t.Run("路径形式（前端契约）", func(t *testing.T) {
		resp := get("/api/downloader-torrents/1/" + url.PathEscape(sampleTorrents()[0].ID))
		defer resp.Body.Close()
		require.Equal(t, http.StatusOK, resp.StatusCode, "前端用的路径形式必须能取到详情")

		var out TorrentDetailResponse
		require.NoError(t, json.NewDecoder(resp.Body).Decode(&out))
		assert.Equal(t, sampleTorrents()[0].ID, out.Torrent.TaskID)
	})

	t.Run("查询串形式（保留给已有调用方）", func(t *testing.T) {
		resp := get("/api/downloader-torrents/detail?downloader_id=1&task_id=" +
			url.QueryEscape(sampleTorrents()[0].ID))
		defer resp.Body.Close()
		assert.Equal(t, http.StatusOK, resp.StatusCode)
	})

	t.Run("两者都没给才是 400", func(t *testing.T) {
		resp := get("/api/downloader-torrents/detail")
		defer resp.Body.Close()
		assert.Equal(t, http.StatusBadRequest, resp.StatusCode)
	})
}

// 版本号只问一次：它是画板 41 状态栏那格的第三段，而 GetClientVersion 在两个实现里
// 都是一次真实 HTTP 往返且自己不缓存。transfer-stats 是 30 秒一拍的接口，
// 每拍多问一次等于白加一次往返。
func TestDownloaderTransferStats_ClientVersionCachedOncePerMachine(t *testing.T) {
	fake := &fakeDownloader{status: downloader.ClientStatus{UpSpeed: 1}, version: "v4.6.7"}
	server, _ := setupServerWithFakeDownloader(t, fake)

	for range 3 {
		w := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/api/downloader-torrents/transfer-stats", nil)
		server.apiDownloaderTransferStats(w, req)
		require.Equal(t, http.StatusOK, w.Code)

		var resp DownloaderTransferStatsResponse
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
		require.Len(t, resp.Downloaders, 1)
		assert.Equal(t, "v4.6.7", resp.Downloaders[0].ClientVersion)
	}

	assert.Equal(t, 1, fake.versionCalls, "三次请求只该问一次版本")
}

// 问不到版本就留空，并且**不缓存失败** —— 这台下次连上了应该能问到。
func TestDownloaderTransferStats_VersionErrorLeavesFieldEmpty(t *testing.T) {
	fake := &fakeDownloader{
		status:     downloader.ClientStatus{UpSpeed: 1},
		versionErr: assertErr("not supported"),
	}
	server, _ := setupServerWithFakeDownloader(t, fake)

	for range 2 {
		w := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/api/downloader-torrents/transfer-stats", nil)
		server.apiDownloaderTransferStats(w, req)
		require.Equal(t, http.StatusOK, w.Code)

		var resp DownloaderTransferStatsResponse
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
		require.Len(t, resp.Downloaders, 1)
		assert.Empty(t, resp.Downloaders[0].ClientVersion)
	}

	assert.Equal(t, 2, fake.versionCalls, "失败不该被缓存，两次请求就该问两次")
}

// 只有剩余空间失败时仍算连得上：有的客户端拿不到磁盘信息，但机器是活的。
func TestDownloaderTransferStats_FreeSpaceOnlyFailureStaysReachable(t *testing.T) {
	fake := &fakeDownloader{
		status:       downloader.ClientStatus{UpSpeed: 1},
		freeSpaceErr: assertErr("no such method"),
	}
	server, _ := setupServerWithFakeDownloader(t, fake)

	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/downloader-torrents/transfer-stats", nil)
	server.apiDownloaderTransferStats(w, req)
	require.Equal(t, http.StatusOK, w.Code)

	var resp DownloaderTransferStatsResponse
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
	require.Len(t, resp.Downloaders, 1)
	assert.True(t, resp.Downloaders[0].Reachable)
	assert.Zero(t, resp.Downloaders[0].FreeSpace)
}

// ==== merged from api_downloader_torrents_cov5_test.go ====
func TestApiDownloaderTorrentActions_BatchFailsPerTargetFallback(t *testing.T) {
	fake := &fakeDownloader{
		torrents:      sampleTorrents(),
		batchPauseErr: assertErr("batchfail"),
	}
	server, _ := setupServerWithFakeDownloader(t, fake)

	body, _ := json.Marshal(BatchTorrentActionRequest{
		Action:  "pause",
		Targets: []TorrentActionTarget{{DownloaderID: 1, TaskID: "t1"}},
	})
	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/downloader-torrents/batch-action", bytes.NewReader(body))
	server.apiDownloaderTorrentActions(w, req)
	require.Equal(t, http.StatusOK, w.Code)
	var resp BatchTorrentActionResponse
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
	assert.Equal(t, 1, resp.SuccessCount)
}

func TestApiDownloaderTorrentActions_PerTargetError(t *testing.T) {
	fake := &fakeDownloader{
		torrents:      sampleTorrents(),
		batchPauseErr: assertErr("batchfail"),
		pauseErr:      assertErr("perfail"),
	}
	server, _ := setupServerWithFakeDownloader(t, fake)

	body, _ := json.Marshal(BatchTorrentActionRequest{
		Action:  "pause",
		Targets: []TorrentActionTarget{{DownloaderID: 1, TaskID: "t1"}},
	})
	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/downloader-torrents/batch-action", bytes.NewReader(body))
	server.apiDownloaderTorrentActions(w, req)
	require.Equal(t, http.StatusOK, w.Code)
	var resp BatchTorrentActionResponse
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
	assert.Equal(t, 1, resp.FailedCount)
}

func TestApiDownloaderTorrentActions_RecheckError(t *testing.T) {
	fake := &fakeDownloader{torrents: sampleTorrents()}
	server, _ := setupServerWithFakeDownloader(t, fake)

	body, _ := json.Marshal(BatchTorrentActionRequest{
		Action:  "recheck",
		Targets: []TorrentActionTarget{{DownloaderID: 1, TaskID: "t1"}},
	})
	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/downloader-torrents/batch-action", bytes.NewReader(body))
	server.apiDownloaderTorrentActions(w, req)
	require.Equal(t, http.StatusOK, w.Code)
	var resp BatchTorrentActionResponse
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
	assert.Equal(t, 1, resp.SuccessCount)
}

// ==== merged from api_downloader_torrents_cov_test.go ====
func TestCompareIntHelpers(t *testing.T) {
	assert.Equal(t, -1, compareInt(1, 2))
	assert.Equal(t, 1, compareInt(3, 2))
	assert.Equal(t, 0, compareInt(2, 2))

	assert.Equal(t, -1, compareInt64(1, 2))
	assert.Equal(t, 1, compareInt64(3, 2))
	assert.Equal(t, 0, compareInt64(2, 2))

	assert.Equal(t, -1, compareFloat64(1.0, 2.0))
	assert.Equal(t, 1, compareFloat64(3.0, 2.0))
	assert.Equal(t, 0, compareFloat64(2.0, 2.0))
}

func TestCompareDownloaderTorrentItem(t *testing.T) {
	a := DownloaderTorrentItem{
		DownloaderName: "aaa", DownloaderType: "qbittorrent", Title: "Alpha",
		Progress: 10, Seeds: 1, Connections: 2, Size: 100, UploadSpeed: 5,
		DownloadSpeed: 6, AddedAt: 1000, CompletedAt: 2000, Ratio: 0.5, State: "downloading", ETA: 50,
	}
	b := DownloaderTorrentItem{
		DownloaderName: "bbb", DownloaderType: "transmission", Title: "Beta",
		Progress: 20, Seeds: 3, Connections: 4, Size: 200, UploadSpeed: 7,
		DownloadSpeed: 8, AddedAt: 3000, CompletedAt: 4000, Ratio: 1.5, State: "seeding", ETA: 60,
	}

	sortFields := []string{
		"downloader_name", "downloader_type", "title", "progress", "seeds",
		"connections", "size", "upload_speed", "download_speed", "added_at",
		"completed_at", "ratio", "state", "eta", "total_speed", "unknown_default",
	}
	for _, f := range sortFields {
		t.Run(f, func(t *testing.T) {
			assert.Equal(t, -1, compareDownloaderTorrentItem(a, b, f))
			assert.Equal(t, 1, compareDownloaderTorrentItem(b, a, f))
		})
	}
}

func TestDownloaderCapabilityFromRecord(t *testing.T) {
	rec := downloaderRecord{ID: 3, Name: "qb", Type: "qbittorrent"}
	cap := downloaderCapabilityFromRecord(rec)
	assert.Equal(t, uint(3), cap.DownloaderID)
	assert.Equal(t, "qb", cap.DownloaderName)
	assert.Equal(t, "qbittorrent", cap.DownloaderType)
	assert.True(t, cap.CanPause)
	assert.True(t, cap.CanResume)
	assert.True(t, cap.CanAddTorrent)
	assert.True(t, cap.CanViewTrackers)
	assert.True(t, cap.CanExportTorrent, "qBittorrent 4.5 起能导出种子")
	assert.True(t, cap.CanEditTrackers)

	tr := downloaderCapabilityFromRecord(downloaderRecord{ID: 4, Name: "tr", Type: "transmission"})
	assert.False(t, tr.CanExportTorrent, "Transmission 没有导出种子的接口")
	assert.True(t, tr.CanEditTrackers)
}

func TestListEnabledDownloaderRecords(t *testing.T) {
	server, db := setupTestServer(t)

	require.NoError(t, db.Create(&models.DownloaderSetting{Name: "on1", Type: "qbittorrent", Enabled: true}).Error)
	require.NoError(t, db.Create(&models.DownloaderSetting{Name: "on2", Type: "transmission", Enabled: true}).Error)
	require.NoError(t, db.Create(&models.DownloaderSetting{Name: "off1", Type: "qbittorrent", Enabled: false}).Error)

	t.Run("all enabled", func(t *testing.T) {
		recs, err := server.listEnabledDownloaderRecords(nil)
		require.NoError(t, err)
		assert.Len(t, recs, 2)
	})

	t.Run("filter by id", func(t *testing.T) {
		var dl models.DownloaderSetting
		require.NoError(t, db.Where("name = ?", "on1").First(&dl).Error)
		recs, err := server.listEnabledDownloaderRecords(&dl.ID)
		require.NoError(t, err)
		require.Len(t, recs, 1)
		assert.Equal(t, "on1", recs[0].Name)
	})
}

func TestGetDownloaderRecordMap(t *testing.T) {
	server, db := setupTestServer(t)
	require.NoError(t, db.Create(&models.DownloaderSetting{Name: "d1", Type: "qbittorrent", Enabled: true}).Error)
	require.NoError(t, db.Create(&models.DownloaderSetting{Name: "d2", Type: "qbittorrent", Enabled: false}).Error)

	m, err := server.getDownloaderRecordMap()
	require.NoError(t, err)
	assert.Len(t, m, 1)
	for _, rec := range m {
		assert.Equal(t, "d1", rec.Name)
	}
}

func TestApiDownloaderCapabilities(t *testing.T) {
	server, db := setupTestServer(t)
	require.NoError(t, db.Create(&models.DownloaderSetting{Name: "d1", Type: "qbittorrent", Enabled: true}).Error)

	t.Run("GET returns capabilities", func(t *testing.T) {
		w := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/api/downloader-torrents/capabilities", nil)
		server.apiDownloaderCapabilities(w, req)
		require.Equal(t, http.StatusOK, w.Code)

		var resp DownloaderCapabilitiesResponse
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
		assert.Len(t, resp.Items, 1)
	})

	t.Run("method not allowed", func(t *testing.T) {
		w := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, "/api/downloader-torrents/capabilities", nil)
		server.apiDownloaderCapabilities(w, req)
		assert.Equal(t, http.StatusMethodNotAllowed, w.Code)
	})
}

func TestApiDownloaderTorrents_NoManager(t *testing.T) {
	server, db := setupTestServer(t)
	require.NoError(t, db.Create(&models.DownloaderSetting{Name: "d1", Type: "qbittorrent", Enabled: true}).Error)

	t.Run("method not allowed", func(t *testing.T) {
		w := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, "/api/downloader-torrents", nil)
		server.apiDownloaderTorrents(w, req)
		assert.Equal(t, http.StatusMethodNotAllowed, w.Code)
	})

	t.Run("invalid downloader_id", func(t *testing.T) {
		w := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/api/downloader-torrents?downloader_id=abc", nil)
		server.apiDownloaderTorrents(w, req)
		assert.Equal(t, http.StatusBadRequest, w.Code)
	})

	t.Run("manager not init returns 500", func(t *testing.T) {
		w := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/api/downloader-torrents", nil)
		server.apiDownloaderTorrents(w, req)
		assert.Equal(t, http.StatusInternalServerError, w.Code)
	})
}

func TestApiDownloaderTorrentDetail_BadInput(t *testing.T) {
	server, db := setupTestServer(t)
	require.NoError(t, db.Create(&models.DownloaderSetting{Name: "d1", Type: "qbittorrent", Enabled: true}).Error)

	t.Run("method not allowed", func(t *testing.T) {
		w := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, "/api/downloader-torrents/detail", nil)
		server.apiDownloaderTorrentDetail(w, req)
		assert.Equal(t, http.StatusMethodNotAllowed, w.Code)
	})

	t.Run("missing params", func(t *testing.T) {
		w := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/api/downloader-torrents/detail", nil)
		server.apiDownloaderTorrentDetail(w, req)
		assert.Equal(t, http.StatusBadRequest, w.Code)
	})

	t.Run("invalid downloader_id", func(t *testing.T) {
		w := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/api/downloader-torrents/detail?downloader_id=abc&task_id=x", nil)
		server.apiDownloaderTorrentDetail(w, req)
		assert.Equal(t, http.StatusBadRequest, w.Code)
	})

	t.Run("downloader not found", func(t *testing.T) {
		w := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/api/downloader-torrents/detail?downloader_id=999&task_id=x", nil)
		server.apiDownloaderTorrentDetail(w, req)
		assert.Equal(t, http.StatusNotFound, w.Code)
	})
}

func TestApiDownloaderTorrentActions_BadInput(t *testing.T) {
	server, _ := setupTestServer(t)

	t.Run("method not allowed", func(t *testing.T) {
		w := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/api/downloader-torrents/batch-action", nil)
		server.apiDownloaderTorrentActions(w, req)
		assert.Equal(t, http.StatusMethodNotAllowed, w.Code)
	})

	t.Run("invalid body", func(t *testing.T) {
		w := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, "/api/downloader-torrents/batch-action", bytes.NewBufferString(`{bad`))
		server.apiDownloaderTorrentActions(w, req)
		assert.Equal(t, http.StatusBadRequest, w.Code)
	})

	t.Run("empty targets returns ok empty", func(t *testing.T) {
		body, _ := json.Marshal(BatchTorrentActionRequest{Action: "pause"})
		w := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, "/api/downloader-torrents/batch-action", bytes.NewReader(body))
		server.apiDownloaderTorrentActions(w, req)
		assert.Equal(t, http.StatusOK, w.Code)
	})

	t.Run("empty action", func(t *testing.T) {
		body, _ := json.Marshal(BatchTorrentActionRequest{
			Targets: []TorrentActionTarget{{DownloaderID: 1, TaskID: "x"}},
		})
		w := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, "/api/downloader-torrents/batch-action", bytes.NewReader(body))
		server.apiDownloaderTorrentActions(w, req)
		assert.Equal(t, http.StatusBadRequest, w.Code)
	})

	t.Run("manager not init", func(t *testing.T) {
		body, _ := json.Marshal(BatchTorrentActionRequest{
			Action:  "pause",
			Targets: []TorrentActionTarget{{DownloaderID: 1, TaskID: "x"}},
		})
		w := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, "/api/downloader-torrents/batch-action", bytes.NewReader(body))
		server.apiDownloaderTorrentActions(w, req)
		assert.Equal(t, http.StatusInternalServerError, w.Code)
	})
}

func TestApiAddDownloaderTorrent_BadInput(t *testing.T) {
	server, _ := setupTestServer(t)

	t.Run("method not allowed", func(t *testing.T) {
		w := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/api/downloader-torrents/add", nil)
		server.apiAddDownloaderTorrent(w, req)
		assert.Equal(t, http.StatusMethodNotAllowed, w.Code)
	})

	t.Run("invalid body", func(t *testing.T) {
		w := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, "/api/downloader-torrents/add", bytes.NewBufferString(`{bad`))
		server.apiAddDownloaderTorrent(w, req)
		assert.Equal(t, http.StatusBadRequest, w.Code)
	})

	t.Run("no source", func(t *testing.T) {
		body, _ := json.Marshal(AddDownloaderTorrentRequest{})
		w := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, "/api/downloader-torrents/add", bytes.NewReader(body))
		server.apiAddDownloaderTorrent(w, req)
		assert.Equal(t, http.StatusBadRequest, w.Code)
	})

	t.Run("manager not init", func(t *testing.T) {
		body, _ := json.Marshal(AddDownloaderTorrentRequest{MagnetLink: "magnet:?xt=urn:btih:abc"})
		w := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, "/api/downloader-torrents/add", bytes.NewReader(body))
		server.apiAddDownloaderTorrent(w, req)
		assert.Equal(t, http.StatusInternalServerError, w.Code)
	})
}

func TestApiDownloaderTransferStats_NoManager(t *testing.T) {
	server, _ := setupTestServer(t)

	t.Run("method not allowed", func(t *testing.T) {
		w := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, "/api/downloader-torrents/transfer-stats", nil)
		server.apiDownloaderTransferStats(w, req)
		assert.Equal(t, http.StatusMethodNotAllowed, w.Code)
	})

	t.Run("manager not init", func(t *testing.T) {
		w := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/api/downloader-torrents/transfer-stats", nil)
		server.apiDownloaderTransferStats(w, req)
		assert.Equal(t, http.StatusInternalServerError, w.Code)
	})
}

func TestApiDownloaderTorrentMeta_NoManager(t *testing.T) {
	server, _ := setupTestServer(t)

	t.Run("method not allowed", func(t *testing.T) {
		w := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, "/api/downloader-torrents/meta", nil)
		server.apiDownloaderTorrentMeta(w, req)
		assert.Equal(t, http.StatusMethodNotAllowed, w.Code)
	})

	t.Run("manager not init", func(t *testing.T) {
		w := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/api/downloader-torrents/meta", nil)
		server.apiDownloaderTorrentMeta(w, req)
		assert.Equal(t, http.StatusInternalServerError, w.Code)
	})
}

// ==== merged from api_downloader_torrents_data_test.go ====
// setupServerWithFakeDownloader creates a server whose scheduler.Manager has a
// registered fake downloader named "qb1" wired through the real
// DownloaderManager factory/config path.
func setupServerWithFakeDownloader(t *testing.T, fake *fakeDownloader) (*Server, uint) {
	t.Helper()
	server, db := setupTestServer(t)

	mgr := scheduler.NewManager()
	t.Cleanup(func() { mgr.StopAll() })
	dm := mgr.GetDownloaderManager()
	dm.RegisterFactory(downloader.DownloaderQBittorrent, func(_ downloader.DownloaderConfig, name string) (downloader.Downloader, error) {
		fake.name = name
		fake.dlType = downloader.DownloaderQBittorrent
		return fake, nil
	})
	require.NoError(t, dm.RegisterConfig("qb1", downloader.NewGenericConfig(
		downloader.DownloaderQBittorrent, "http://localhost:8080", "u", "p", true,
	), true))

	server.mgr = mgr

	dl := models.DownloaderSetting{Name: "qb1", Type: "qbittorrent", Enabled: true}
	require.NoError(t, db.Create(&dl).Error)
	return server, dl.ID
}

func sampleTorrents() []downloader.Torrent {
	return []downloader.Torrent{
		{
			ID: "t1", InfoHash: "hash1", Name: "Alpha Movie", Progress: 0.5,
			State: downloader.TorrentDownloading, TotalSize: 1000, Category: "movie",
			Tags: "hd,foreign", DateAdded: 100, Ratio: 0.5,
		},
		{
			ID: "t2", InfoHash: "hash2", Name: "Beta Show", Progress: 1.0,
			State: downloader.TorrentSeeding, TotalSize: 2000, Category: "tv",
			Tags: "sd", DateAdded: 200, Ratio: 2.0,
		},
	}
}

func TestApiDownloaderTorrents_WithData(t *testing.T) {
	fake := &fakeDownloader{torrents: sampleTorrents()}
	server, _ := setupServerWithFakeDownloader(t, fake)

	t.Run("list all", func(t *testing.T) {
		w := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/api/downloader-torrents", nil)
		server.apiDownloaderTorrents(w, req)
		require.Equal(t, http.StatusOK, w.Code)

		var resp DownloaderTorrentsResponse
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
		assert.Equal(t, 2, resp.Total)
	})

	t.Run("search filter", func(t *testing.T) {
		w := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/api/downloader-torrents?search=alpha", nil)
		server.apiDownloaderTorrents(w, req)
		require.Equal(t, http.StatusOK, w.Code)

		var resp DownloaderTorrentsResponse
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
		require.Equal(t, 1, resp.Total)
		assert.Equal(t, "Alpha Movie", resp.Items[0].Title)
	})

	t.Run("state filter", func(t *testing.T) {
		w := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/api/downloader-torrents?state=seeding", nil)
		server.apiDownloaderTorrents(w, req)
		require.Equal(t, http.StatusOK, w.Code)

		var resp DownloaderTorrentsResponse
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
		assert.Equal(t, 1, resp.Total)
	})

	t.Run("category filter", func(t *testing.T) {
		w := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/api/downloader-torrents?category=tv", nil)
		server.apiDownloaderTorrents(w, req)
		require.Equal(t, http.StatusOK, w.Code)

		var resp DownloaderTorrentsResponse
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
		assert.Equal(t, 1, resp.Total)
	})

	t.Run("tag filter and sort asc", func(t *testing.T) {
		w := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/api/downloader-torrents?tag=hd&sort_by=title&sort_order=asc&page_size=1&page=1", nil)
		server.apiDownloaderTorrents(w, req)
		require.Equal(t, http.StatusOK, w.Code)

		var resp DownloaderTorrentsResponse
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
		assert.Equal(t, 1, resp.Total)
	})
}

// 「活动中」只看此刻有没有在传数据：做种但没人下载（qB 的 stalledUP）、下载但没速度（stalledDL）都不算，
// 状态不限；「总速度」按上传加下载排。
func TestApiDownloaderTorrents_ActiveFilterAndTotalSpeedSort(t *testing.T) {
	fake := &fakeDownloader{torrents: []downloader.Torrent{
		{ID: "idle-seed", Name: "Idle Seed", State: downloader.TorrentSeeding, DateAdded: 400},
		{ID: "uploading", Name: "Uploading", State: downloader.TorrentSeeding, UploadSpeed: 500, DateAdded: 100},
		{ID: "stalled-dl", Name: "Stalled DL", State: downloader.TorrentDownloading, DateAdded: 300},
		{ID: "downloading", Name: "Downloading", State: downloader.TorrentDownloading, UploadSpeed: 100, DownloadSpeed: 300, DateAdded: 200},
		{ID: "paused-dl", Name: "Paused Fetching", State: downloader.TorrentPaused, DownloadSpeed: 50, DateAdded: 50},
	}}
	server, _ := setupServerWithFakeDownloader(t, fake)

	list := func(t *testing.T, query string) DownloaderTorrentsResponse {
		t.Helper()
		w := httptest.NewRecorder()
		server.apiDownloaderTorrents(w, httptest.NewRequest(http.MethodGet, "/api/downloader-torrents?"+query, nil))
		require.Equal(t, http.StatusOK, w.Code)
		var resp DownloaderTorrentsResponse
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
		return resp
	}
	ids := func(items []DownloaderTorrentItem) []string {
		out := make([]string, 0, len(items))
		for _, it := range items {
			out = append(out, it.TaskID)
		}
		return out
	}

	t.Run("active filter keeps only transferring tasks", func(t *testing.T) {
		resp := list(t, "state=active")
		assert.Equal(t, 3, resp.Total)
		assert.ElementsMatch(t, []string{"uploading", "downloading", "paused-dl"}, ids(resp.Items))
	})

	t.Run("total speed sorts by upload plus download", func(t *testing.T) {
		resp := list(t, "sort_by=total_speed&sort_order=desc")
		require.Equal(t, 5, resp.Total)
		// 两个速度为 0 的按添加日期：降序时新加的在前
		assert.Equal(t, []string{"uploading", "downloading", "paused-dl", "idle-seed", "stalled-dl"}, ids(resp.Items))

		resp = list(t, "sort_by=total_speed&sort_order=asc")
		assert.Equal(t, []string{"stalled-dl", "idle-seed", "paused-dl", "downloading", "uploading"}, ids(resp.Items))
	})

	t.Run("active filter with total speed and paging", func(t *testing.T) {
		resp := list(t, "state=active&sort_by=total_speed&sort_order=desc&page_size=2&page=1")
		assert.Equal(t, 3, resp.Total)
		assert.Equal(t, []string{"uploading", "downloading"}, ids(resp.Items))
	})

	t.Run("active combines with search", func(t *testing.T) {
		resp := list(t, "state=active&search=seed")
		assert.Equal(t, 0, resp.Total)
	})
}

func TestApiDownloaderTorrentDetail_WithData(t *testing.T) {
	fake := &fakeDownloader{
		torrents: sampleTorrents(),
		files:    []downloader.TorrentFile{{Index: 0, Name: "file.mkv", Size: 999, Progress: 0.5, Priority: 1}},
		trackers: []downloader.TorrentTracker{{URL: "http://tr", Status: 2, Peers: 3, Seeds: 4, Leeches: 1}},
	}
	server, dlID := setupServerWithFakeDownloader(t, fake)

	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/downloader-torrents/detail?downloader_id=1&task_id=t1", nil)
	// path-based downloader id is via query; dlID must be 1
	require.Equal(t, uint(1), dlID)
	server.apiDownloaderTorrentDetail(w, req)
	require.Equal(t, http.StatusOK, w.Code)

	var resp TorrentDetailResponse
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
	assert.Equal(t, "t1", resp.Torrent.TaskID)
	assert.Len(t, resp.Files, 1)
	assert.Len(t, resp.Trackers, 1)
}

func TestApiDownloaderTorrentActions_WithData(t *testing.T) {
	fake := &fakeDownloader{torrents: sampleTorrents()}
	server, _ := setupServerWithFakeDownloader(t, fake)

	tests := []string{"pause", "resume", "delete", "delete_with_files", "recheck"}
	for _, action := range tests {
		t.Run(action, func(t *testing.T) {
			body, _ := json.Marshal(BatchTorrentActionRequest{
				Action:  action,
				Targets: []TorrentActionTarget{{DownloaderID: 1, TaskID: "t1"}},
			})
			w := httptest.NewRecorder()
			req := httptest.NewRequest(http.MethodPost, "/api/downloader-torrents/batch-action", bytes.NewReader(body))
			server.apiDownloaderTorrentActions(w, req)
			require.Equal(t, http.StatusOK, w.Code)

			var resp BatchTorrentActionResponse
			require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
			assert.GreaterOrEqual(t, resp.SuccessCount+resp.FailedCount, 1)
		})
	}

	t.Run("unknown downloader id fails", func(t *testing.T) {
		body, _ := json.Marshal(BatchTorrentActionRequest{
			Action:  "pause",
			Targets: []TorrentActionTarget{{DownloaderID: 999, TaskID: "x"}},
		})
		w := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, "/api/downloader-torrents/batch-action", bytes.NewReader(body))
		server.apiDownloaderTorrentActions(w, req)
		require.Equal(t, http.StatusOK, w.Code)

		var resp BatchTorrentActionResponse
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
		assert.Equal(t, 1, resp.FailedCount)
	})
}

func TestApiDownloaderTransferStats_WithData(t *testing.T) {
	fake := &fakeDownloader{
		status:   downloader.ClientStatus{UpSpeed: 10, DlSpeed: 20, UpData: 100, DlData: 200},
		freSpace: 5000,
	}
	server, _ := setupServerWithFakeDownloader(t, fake)

	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/downloader-torrents/transfer-stats", nil)
	server.apiDownloaderTransferStats(w, req)
	require.Equal(t, http.StatusOK, w.Code)

	var resp DownloaderTransferStatsResponse
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
	assert.Equal(t, int64(10), resp.TotalUploadSpeed)
	assert.Equal(t, int64(5000), resp.TotalFreeSpace)
	assert.Len(t, resp.Downloaders, 1)
}

func TestApiDownloaderTorrentMeta_WithData(t *testing.T) {
	fake := &fakeDownloader{torrents: sampleTorrents()}
	server, _ := setupServerWithFakeDownloader(t, fake)

	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/downloader-torrents/meta", nil)
	server.apiDownloaderTorrentMeta(w, req)
	require.Equal(t, http.StatusOK, w.Code)

	var resp DownloaderTorrentMetaResponse
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
	assert.Contains(t, resp.Categories, "movie")
	assert.Contains(t, resp.Categories, "tv")
	assert.Contains(t, resp.Tags, "hd")
}

func TestApiAddDownloaderTorrent_WithData(t *testing.T) {
	fake := &fakeDownloader{
		addResult: downloader.AddTorrentResult{Success: true, ID: "new1", Hash: "h1", Message: "ok"},
		freSpace:  1 << 40,
	}
	server, _ := setupServerWithFakeDownloader(t, fake)

	t.Run("magnet add succeeds with disk protect off", func(t *testing.T) {
		gs, err := server.store.GetGlobalSettings()
		require.NoError(t, err)
		require.NoError(t, server.store.SaveGlobalSettings(gs))
		require.NoError(t, global.GlobalDB.DB.Model(&models.SettingsGlobal{}).
			Where("1 = 1").Update("cleanup_disk_protect", false).Error)

		body, _ := json.Marshal(AddDownloaderTorrentRequest{
			DownloaderIDs: []uint{1},
			MagnetLink:    "magnet:?xt=urn:btih:abc",
		})
		w := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, "/api/downloader-torrents/add", bytes.NewReader(body))
		server.apiAddDownloaderTorrent(w, req)
		require.Equal(t, http.StatusOK, w.Code)

		var resp AddDownloaderTorrentResponse
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
		assert.Equal(t, 1, resp.SuccessCount)
	})

	t.Run("no downloaders matched", func(t *testing.T) {
		body, _ := json.Marshal(AddDownloaderTorrentRequest{
			DownloaderIDs: []uint{999},
			MagnetLink:    "magnet:?xt=urn:btih:abc",
		})
		w := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, "/api/downloader-torrents/add", bytes.NewReader(body))
		server.apiAddDownloaderTorrent(w, req)
		assert.Equal(t, http.StatusBadRequest, w.Code)
	})

	t.Run("invalid base64", func(t *testing.T) {
		body, _ := json.Marshal(AddDownloaderTorrentRequest{
			DownloaderIDs: []uint{1},
			TorrentBase64: "!!!not-base64!!!",
		})
		w := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, "/api/downloader-torrents/add", bytes.NewReader(body))
		server.apiAddDownloaderTorrent(w, req)
		assert.Equal(t, http.StatusBadRequest, w.Code)
	})

	_ = global.GlobalDB
	_ = core.NewConfigStore
}

// ==== merged from api_downloader_torrents_err_test.go ====
func TestApiDownloaderTorrentDetail_GetError(t *testing.T) {
	fake := &fakeDownloader{getErr: errors.New("boom")}
	server, _ := setupServerWithFakeDownloader(t, fake)

	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/downloader-torrents/detail?downloader_id=1&task_id=t1", nil)
	server.apiDownloaderTorrentDetail(w, req)
	assert.Equal(t, http.StatusBadGateway, w.Code)
}

func TestApiAddDownloaderTorrent_AddFailure(t *testing.T) {
	fake := &fakeDownloader{
		addResult: downloader.AddTorrentResult{Success: false, Message: "rejected"},
		addErr:    errors.New("add failed"),
		freSpace:  1 << 40,
	}
	server, _ := setupServerWithFakeDownloader(t, fake)
	require.NoError(t, global.GlobalDB.DB.Model(&models.SettingsGlobal{}).
		Where("1 = 1").Update("cleanup_disk_protect", false).Error)

	body, _ := json.Marshal(AddDownloaderTorrentRequest{
		DownloaderIDs: []uint{1},
		MagnetLink:    "magnet:?xt=urn:btih:abc",
	})
	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/downloader-torrents/add", bytes.NewReader(body))
	server.apiAddDownloaderTorrent(w, req)
	require.Equal(t, http.StatusOK, w.Code)

	var resp AddDownloaderTorrentResponse
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
	assert.Equal(t, 1, resp.FailedCount)
}

func TestApiAddDownloaderTorrent_ResultNotSuccess(t *testing.T) {
	fake := &fakeDownloader{
		addResult: downloader.AddTorrentResult{Success: false, Message: "dup"},
		freSpace:  1 << 40,
	}
	server, _ := setupServerWithFakeDownloader(t, fake)
	require.NoError(t, global.GlobalDB.DB.Model(&models.SettingsGlobal{}).
		Where("1 = 1").Update("cleanup_disk_protect", false).Error)

	body, _ := json.Marshal(AddDownloaderTorrentRequest{
		DownloaderIDs: []uint{1},
		MagnetLink:    "magnet:?xt=urn:btih:abc",
	})
	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/downloader-torrents/add", bytes.NewReader(body))
	server.apiAddDownloaderTorrent(w, req)
	require.Equal(t, http.StatusOK, w.Code)

	var resp AddDownloaderTorrentResponse
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
	assert.Equal(t, 1, resp.FailedCount)
}

func TestApiDownloaderTorrentActions_ListFallbackSingle(t *testing.T) {
	fake := &fakeDownloader{
		torrents:  sampleTorrents(),
		pauseErr:  errors.New("batch pause failed"),
		resumeErr: nil,
	}
	server, _ := setupServerWithFakeDownloader(t, fake)

	body, _ := json.Marshal(BatchTorrentActionRequest{
		Action:  "pause",
		Targets: []TorrentActionTarget{{DownloaderID: 1, TaskID: "t1"}},
	})
	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/downloader-torrents/batch-action", bytes.NewReader(body))
	server.apiDownloaderTorrentActions(w, req)
	require.Equal(t, http.StatusOK, w.Code)

	var resp BatchTorrentActionResponse
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
	assert.Equal(t, 1, resp.FailedCount)
}

// ==== merged from api_extra_cov_test.go ====
func TestProcessTorrentPush_ValidTorrentData(t *testing.T) {
	server, db := setupTestServer(t)
	require.NoError(t, db.AutoMigrate(&models.TorrentInfo{}, &models.DownloaderSetting{}, &models.SiteSetting{}, &models.SettingsGlobal{}))
	withOrchestrator(t, &fakeV2Site{id: "hdsky", name: "HDSky", data: minimalTorrentBytes(1024)})

	require.NoError(t, db.Create(&models.DownloaderSetting{Name: "qb1", Type: "qbittorrent", URL: "http://127.0.0.1:1", Enabled: true, AutoStart: true}).Error)
	require.NoError(t, db.Model(&models.SettingsGlobal{}).Where("1=1").Update("cleanup_disk_protect", false).Error)

	req := httptest.NewRequest(http.MethodPost, "/api/v2/torrents/push", nil)
	resp := server.processTorrentPush(req, TorrentPushRequest{
		DownloadURL:   "/api/site/hdsky/torrent/1/download",
		DownloaderIDs: []uint{1},
		TorrentTitle:  "T1",
	})
	require.Len(t, resp.Results, 1)
	assert.Equal(t, uint(1), resp.Results[0].DownloaderID)
}

func TestApiFavicon_FetchThroughDefinition(t *testing.T) {
	server := setupFaviconServer(t)

	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "image/png")
		_, _ = w.Write([]byte{0x89, 0x50, 0x4e, 0x47, 1, 2, 3})
	}))
	defer ts.Close()

	require.NoError(t, faviconService.fetchAndSave("hdsky", "HDSky", ts.URL))

	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/favicon/hdsky", nil)
	server.apiFavicon(w, req)
	require.Equal(t, http.StatusOK, w.Code)
	assert.NotEmpty(t, w.Body.Bytes())
}

func TestApiDeleteTasks_Errors(t *testing.T) {
	server, db := setupTestServer(t)
	require.NoError(t, db.AutoMigrate(&models.TorrentInfo{}))

	t.Run("method not allowed", func(t *testing.T) {
		w := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/api/tasks/batch-delete", nil)
		server.apiDeleteTasks(w, req)
		assert.Equal(t, http.StatusMethodNotAllowed, w.Code)
	})

	t.Run("invalid body", func(t *testing.T) {
		w := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, "/api/tasks/batch-delete", bytes.NewBufferString(`{bad`))
		server.apiDeleteTasks(w, req)
		assert.Equal(t, http.StatusBadRequest, w.Code)
	})

	t.Run("no rows returns zero", func(t *testing.T) {
		body, _ := json.Marshal(DeleteTasksRequest{IDs: []uint{999}})
		w := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, "/api/tasks/batch-delete", bytes.NewReader(body))
		server.apiDeleteTasks(w, req)
		require.Equal(t, http.StatusOK, w.Code)

		var resp DeleteTasksResponse
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
		assert.Equal(t, 0, resp.Success)
	})
}

func TestApiDownloaderRouter_ApplyToSites(t *testing.T) {
	server, db := setupTestServer(t)
	require.NoError(t, db.AutoMigrate(&models.SiteSetting{}, &models.DownloaderSetting{}, &models.RSSSubscription{}))
	require.NoError(t, db.Create(&models.DownloaderSetting{Name: "qb1", Type: "qbittorrent", Enabled: true}).Error)

	body, _ := json.Marshal(ApplyDownloaderToSitesRequest{SiteIDs: nil})
	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/downloaders/1/apply-to-sites", bytes.NewReader(body))
	server.apiDownloaderRouter(w, req)
	assert.Equal(t, http.StatusOK, w.Code)
}

func TestApiDownloaderTorrentActions_SetLocation(t *testing.T) {
	fake := &fakeDownloader{torrents: sampleTorrents()}
	server, _ := setupServerWithFakeDownloader(t, fake)

	t.Run("set_location missing path fails", func(t *testing.T) {
		body, _ := json.Marshal(BatchTorrentActionRequest{
			Action:  "set_location",
			Targets: []TorrentActionTarget{{DownloaderID: 1, TaskID: "t1"}},
		})
		w := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, "/api/downloader-torrents/batch-action", bytes.NewReader(body))
		server.apiDownloaderTorrentActions(w, req)
		require.Equal(t, http.StatusOK, w.Code)

		var resp BatchTorrentActionResponse
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
		assert.Equal(t, 1, resp.FailedCount)
	})

	t.Run("set_location with path succeeds", func(t *testing.T) {
		body, _ := json.Marshal(BatchTorrentActionRequest{
			Action:   "set_location",
			SavePath: "/downloads",
			Targets:  []TorrentActionTarget{{DownloaderID: 1, TaskID: "t1"}},
		})
		w := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, "/api/downloader-torrents/batch-action", bytes.NewReader(body))
		server.apiDownloaderTorrentActions(w, req)
		require.Equal(t, http.StatusOK, w.Code)

		var resp BatchTorrentActionResponse
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
		assert.Equal(t, 1, resp.SuccessCount)
	})

	t.Run("unknown action", func(t *testing.T) {
		body, _ := json.Marshal(BatchTorrentActionRequest{
			Action:  "explode",
			Targets: []TorrentActionTarget{{DownloaderID: 1, TaskID: "t1"}},
		})
		w := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, "/api/downloader-torrents/batch-action", bytes.NewReader(body))
		server.apiDownloaderTorrentActions(w, req)
		assert.Equal(t, http.StatusBadRequest, w.Code)
	})
}

// TestApiDownloaderTorrents_ReportsPerDownloaderFailures 聚合接口必须逐台上报失败。
//
// 回归背景：以前某台下载器连不上或列表取不到，处理器只打一行日志然后 continue，
// 照样返回 200。前端因此拿到一份「少了一台下载器的任务」的列表，既无法提示用户，
// 也无从解释数字为什么不对 —— 设计文档 §5 的 partial 态就无法表达。
func TestApiDownloaderTorrents_ReportsPerDownloaderFailures(t *testing.T) {
	t.Run("列表失败要出现在 failures 里", func(t *testing.T) {
		fake := &fakeDownloader{listErr: errors.New("listfail")}
		server, _ := setupServerWithFakeDownloader(t, fake)

		w := httptest.NewRecorder()
		server.apiDownloaderTorrents(w, httptest.NewRequest(http.MethodGet, "/api/downloader-torrents", nil))
		require.Equal(t, http.StatusOK, w.Code)

		var resp DownloaderTorrentsResponse
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
		assert.Equal(t, 0, resp.Total)
		require.Len(t, resp.Failures, 1, "列表失败必须被上报，而不是静默跳过")
		assert.Equal(t, "qb1", resp.Failures[0].DownloaderName)
		assert.Contains(t, resp.Failures[0].Error, "listfail")
	})

	t.Run("拿不到下载器实例同样要上报", func(t *testing.T) {
		fake := &fakeDownloader{torrents: sampleTorrents()}
		server, _ := setupServerWithFakeDownloader(t, fake)
		// 库里再加一台已启用但没注册进 manager 的下载器：acquireDownloader 会失败
		require.NoError(t, global.GlobalDB.DB.Create(&models.DownloaderSetting{
			Name: "phantom", Type: "qbittorrent", URL: "http://127.0.0.1:2", Enabled: true,
		}).Error)

		w := httptest.NewRecorder()
		server.apiDownloaderTorrents(w, httptest.NewRequest(http.MethodGet, "/api/downloader-torrents?page_size=0", nil))
		require.Equal(t, http.StatusOK, w.Code)

		var resp DownloaderTorrentsResponse
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
		// 健康那台的任务照常返回 —— partial 的要点是「不整体报错、也不假装正常」
		assert.Positive(t, resp.Total)
		require.Len(t, resp.Failures, 1)
		assert.Equal(t, "phantom", resp.Failures[0].DownloaderName)
		assert.NotEmpty(t, resp.Failures[0].Error)
	})

	t.Run("全部成功时 failures 不出现在 JSON 里", func(t *testing.T) {
		fake := &fakeDownloader{torrents: sampleTorrents()}
		server, _ := setupServerWithFakeDownloader(t, fake)

		w := httptest.NewRecorder()
		server.apiDownloaderTorrents(w, httptest.NewRequest(http.MethodGet, "/api/downloader-torrents?page_size=0", nil))
		require.Equal(t, http.StatusOK, w.Code)

		var raw map[string]any
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &raw))
		_, present := raw["failures"]
		assert.False(t, present, "没有失败时不该多出一个空数组字段，响应体应保持干净")
	})
}

// 连数据删时，数据还被这一批以外的种子用着（辅种和原种子共用一份数据）：只删种子、留下数据，结果里写明；
// 一起删的照常连数据删；读不到种子列表时不删（#933 订阅评审：追剧「不要这个种子」连数据删会删掉原种子的数据）。
func TestApiDownloaderTorrentActions_KeepSharedData(t *testing.T) {
	shared := []downloader.Torrent{
		{ID: "a", InfoHash: "aaaa", Name: "Movie", SavePath: "/data", State: downloader.TorrentSeeding, Progress: 1},
		{ID: "b", InfoHash: "bbbb", Name: "Movie", SavePath: "/data", State: downloader.TorrentSeeding, Progress: 1}, // 辅种：同一份数据
		{ID: "c", InfoHash: "cccc", Name: "Other", SavePath: "/data", State: downloader.TorrentSeeding, Progress: 1},
	}
	act := func(t *testing.T, server *Server, ids ...string) BatchTorrentActionResponse {
		t.Helper()
		targets := make([]TorrentActionTarget, 0, len(ids))
		for _, id := range ids {
			targets = append(targets, TorrentActionTarget{DownloaderID: 1, TaskID: id})
		}
		body, _ := json.Marshal(BatchTorrentActionRequest{Action: "delete_with_files", Targets: targets})
		w := httptest.NewRecorder()
		server.apiDownloaderTorrentActions(w, httptest.NewRequest(http.MethodPost, "/api/downloader-torrents/batch-action", bytes.NewReader(body)))
		require.Equal(t, http.StatusOK, w.Code)
		var resp BatchTorrentActionResponse
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
		return resp
	}
	t.Run("别的种子还用着：只删种子", func(t *testing.T) {
		fake := &fakeDownloader{torrents: shared}
		server, _ := setupServerWithFakeDownloader(t, fake)
		resp := act(t, server, "b", "c")
		assert.Equal(t, 2, resp.SuccessCount)
		assert.Equal(t, []string{"b data=false", "c data=true"}, fake.removed)
		for _, r := range resp.Results {
			if r.TaskID == "b" {
				assert.Equal(t, sharedDataKeptNote, r.Message)
			} else {
				assert.Empty(t, r.Message)
			}
		}
	})
	t.Run("一起删：连数据删", func(t *testing.T) {
		fake := &fakeDownloader{torrents: shared}
		server, _ := setupServerWithFakeDownloader(t, fake)
		act(t, server, "a", "b")
		assert.Equal(t, []string{"a,b data=true"}, fake.removed)
	})
	t.Run("读不到平铺种子的文件列表：只删种子，写明没法确认", func(t *testing.T) {
		// qBittorrent 不建子文件夹的多文件种子（内容路径就是保存路径）要比对文件列表才知道共不共用
		flat := []downloader.Torrent{
			{ID: "f1", InfoHash: "f1f1", Name: "Pack1", SavePath: "/data", ContentPath: "/data", State: downloader.TorrentSeeding, Progress: 1},
			{ID: "f2", InfoHash: "f2f2", Name: "Pack2", SavePath: "/data", ContentPath: "/data", State: downloader.TorrentSeeding, Progress: 1},
		}
		fake := &fakeDownloader{torrents: flat, filesErr: errors.New("读不了")}
		server, _ := setupServerWithFakeDownloader(t, fake)
		resp := act(t, server, "f1")
		assert.Equal(t, 1, resp.SuccessCount)
		assert.Equal(t, []string{"f1 data=false"}, fake.removed)
		require.Len(t, resp.Results, 1)
		assert.Equal(t, unsureDataKeptNote, resp.Results[0].Message)
	})
	t.Run("一起删的互相共用、外面只有读不到文件列表的：写没法确认", func(t *testing.T) {
		// a、b 是同一份数据、一起删；c 是保存在同一目录里的平铺种子，读不到文件列表
		list := []downloader.Torrent{
			{ID: "a", InfoHash: "aaaa", Name: "X", SavePath: "/data", ContentPath: "/data/X", State: downloader.TorrentSeeding, Progress: 1},
			{ID: "b", InfoHash: "bbbb", Name: "X", SavePath: "/data", ContentPath: "/data/X", State: downloader.TorrentSeeding, Progress: 1},
			{ID: "c", InfoHash: "cccc", Name: "Pack", SavePath: "/data/X", ContentPath: "/data/X", State: downloader.TorrentSeeding, Progress: 1},
		}
		fake := &fakeDownloader{torrents: list, filesErr: errors.New("读不了")}
		server, _ := setupServerWithFakeDownloader(t, fake)
		resp := act(t, server, "a", "b")
		assert.Equal(t, 2, resp.SuccessCount)
		assert.Equal(t, []string{"a,b data=false"}, fake.removed)
		require.Len(t, resp.Results, 2)
		for _, r := range resp.Results {
			assert.Equal(t, unsureDataKeptNote, r.Message, r.TaskID)
		}
	})
	t.Run("读不到种子列表：不删", func(t *testing.T) {
		fake := &fakeDownloader{torrents: shared, listErr: errors.New("连不上")}
		server, _ := setupServerWithFakeDownloader(t, fake)
		resp := act(t, server, "b")
		assert.Equal(t, 1, resp.FailedCount)
		assert.Contains(t, resp.Results[0].Message, "没法确认数据有没有别的种子用着")
		assert.Empty(t, fake.removed)
	})
}
