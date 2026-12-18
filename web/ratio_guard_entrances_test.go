package web

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	"github.com/sunerpy/pt-tools/global"
	"github.com/sunerpy/pt-tools/internal"
	"github.com/sunerpy/pt-tools/internal/apitoken"
	"github.com/sunerpy/pt-tools/internal/app"
	"github.com/sunerpy/pt-tools/internal/guard"
	"github.com/sunerpy/pt-tools/models"
	v2 "github.com/sunerpy/pt-tools/site/v2"
	"github.com/sunerpy/pt-tools/thirdpart/downloader"
)

// 分享率保护在网页这一侧的入口：下载器页面直接添加（按 tracker 认站点、持读锁到加入返回）、网页推送与 App 推送
// （MCP、AI 助手走同一个 App 推送处理）都经推送汇合点，把统一文字原样显示。

// tripGuardForEntrances 把 sites 在测试库里记成已触发，装上读这个库的分享率保护（测试结束换回）。
func tripGuardForEntrances(t *testing.T, db *gorm.DB, sites ...string) *guard.Guard {
	t.Helper()
	require.NoError(t, db.AutoMigrate(&models.RatioGuardState{}, &models.RatioGuardPaused{}))
	at := time.Now().Add(-time.Hour).UTC()
	for _, s := range sites {
		require.NoError(t, db.Create(&models.RatioGuardState{Site: s, State: models.RatioGuardTripped, Signal: guard.SignalBillable, TrippedAt: &at}).Error)
	}
	g := guard.New(guard.Config{DB: db})
	require.NoError(t, g.Load(context.Background()))
	t.Cleanup(guard.SwapDefault(g))
	return g
}

// guardTorrentBytes 是一个带 announce 的单文件种子。
func guardTorrentBytes(name, announce string) []byte {
	info := fmt.Sprintf("d6:lengthi1024e4:name%d:%s12:piece lengthi16384e6:pieces20:%se", len(name), name, strings.Repeat("x", 20))
	return []byte(fmt.Sprintf("d8:announce%d:%s4:info%se", len(announce), announce, info))
}

// 下载器页面直接添加：种子文件按 tracker、种子地址按主机名认站点；站点的分享率保护已触发时回 409 与统一文字，不加入；
// 磁力链接认不出站点，放行；认不出站点的种子文件、别的站点照常加入。
func TestDownloaderAdd_RatioGuard(t *testing.T) {
	var adds atomic.Int64
	fake := &fakeDownloader{
		addResult: downloader.AddTorrentResult{Success: true, ID: "new1", Hash: "h1", Message: "ok"},
		freSpace:  1 << 40,
		onAdd:     func() { adds.Add(1) },
	}
	server, dlID := setupServerWithFakeDownloader(t, fake)
	gs, err := server.store.GetGlobalSettings()
	require.NoError(t, err)
	require.NoError(t, server.store.SaveGlobalSettings(gs))
	require.NoError(t, global.GlobalDB.DB.Model(&models.SettingsGlobal{}).Where("1 = 1").Update("cleanup_disk_protect", false).Error)
	withForgetReseeder(t)
	orig := newDownloaderAddResolver
	newDownloaderAddResolver = func() *v2.TrackerResolver {
		return v2.NewTrackerResolverFrom(&v2.SiteDefinition{
			ID: "hdsky", Schema: v2.SchemaNexusPHP, URLs: []string{"https://hdsky.me/"}, TrackerHosts: []string{"tracker.hdsky.me"},
		})
	}
	t.Cleanup(func() { newDownloaderAddResolver = orig })
	tripGuardForEntrances(t, global.GlobalDB.DB, "hdsky")

	post := func(req AddDownloaderTorrentRequest) *httptest.ResponseRecorder {
		req.DownloaderIDs = []uint{dlID}
		body, merr := json.Marshal(req)
		require.NoError(t, merr)
		w := httptest.NewRecorder()
		server.apiAddDownloaderTorrent(w, httptest.NewRequest(http.MethodPost, "/api/downloader-torrents/add", bytes.NewReader(body)))
		return w
	}
	hdsky := base64.StdEncoding.EncodeToString(guardTorrentBytes("guard-hdsky", "https://tracker.hdsky.me/announce.php?passkey=pk"))

	w := post(AddDownloaderTorrentRequest{TorrentBase64: hdsky})
	assert.Equal(t, http.StatusConflict, w.Code)
	assert.Equal(t, internal.GuardBlockedMessage("hdsky"), strings.TrimSpace(w.Body.String()), "页面显示统一文字")
	w = post(AddDownloaderTorrentRequest{SourceURL: "https://hdsky.me/download.php?id=1&passkey=pk"})
	assert.Equal(t, http.StatusConflict, w.Code, "种子地址按主机名认站点")
	assert.Zero(t, adds.Load(), "被拦下的没有加入")

	ok := func(req AddDownloaderTorrentRequest, why string) {
		t.Helper()
		before := adds.Load()
		w := post(req)
		require.Equal(t, http.StatusOK, w.Code, why)
		var resp AddDownloaderTorrentResponse
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
		assert.Equal(t, 1, resp.SuccessCount, why)
		assert.Equal(t, before+1, adds.Load(), why)
	}
	ok(AddDownloaderTorrentRequest{MagnetLink: "magnet:?xt=urn:btih:abc&tr=https%3A%2F%2Ftracker.hdsky.me%2Fannounce"}, "磁力链接认不出站点，放行")
	ok(AddDownloaderTorrentRequest{TorrentBase64: base64.StdEncoding.EncodeToString(guardTorrentBytes("guard-other", "https://tracker.other.example/announce"))},
		"认不出站点的种子文件照常加入")
	ok(AddDownloaderTorrentRequest{SourceURL: "https://files.example/x.torrent"}, "认不出站点的地址照常加入")

	// 每台下载器加入前在读锁里再查一次：查状态与加入之间触发的，这一台回统一文字、不加入
	item := addToDownloader(context.Background(), fake, downloaderRecord{ID: dlID, Name: "qb1"}, "hdsky",
		guardTorrentBytes("guard-hdsky-2", "https://tracker.hdsky.me/announce"), "", downloader.AddTorrentOptions{})
	assert.False(t, item.Success)
	assert.Equal(t, internal.GuardBlockedMessage("hdsky"), item.Message)
	assert.EqualValues(t, 3, adds.Load())
}

func TestDownloaderAddSite(t *testing.T) {
	r := v2.NewTrackerResolverFrom(&v2.SiteDefinition{
		ID: "hdsky", Schema: v2.SchemaNexusPHP, URLs: []string{"https://hdsky.me/"}, TrackerHosts: []string{"tracker.hdsky.me"},
	})
	assert.Equal(t, "hdsky", downloaderAddSite(r, guardTorrentBytes("a", "https://tracker.hdsky.me/announce"), "https://x.example/"),
		"有种子文件时只看文件里的 tracker")
	assert.Empty(t, downloaderAddSite(r, guardTorrentBytes("b", "https://tracker.other.example/announce"), "https://hdsky.me/download.php?id=1"))
	assert.Empty(t, downloaderAddSite(r, []byte("not a torrent"), ""), "解析不了的种子文件认不出站点")
	assert.Equal(t, "hdsky", downloaderAddSite(r, nil, "https://hdsky.me/download.php?id=1"))
	assert.Empty(t, downloaderAddSite(r, nil, "magnet:?xt=urn:btih:abc&tr=https://tracker.hdsky.me/announce"))
	assert.Empty(t, downloaderAddSite(r, nil, ""))
}

// 网页推送：被保护拦下时这一台的结果是统一文字（前端原样显示），没有加入。
func TestProcessTorrentPush_RatioGuard(t *testing.T) {
	writeWebTestSecretKey(t)
	server, db := setupTestServer(t)
	require.NoError(t, db.AutoMigrate(&models.TorrentInfo{}, &models.DownloaderSetting{}, &models.SiteSetting{}, &models.SettingsGlobal{}))
	require.NoError(t, db.Create(&models.SettingsGlobal{DownloadDir: "downloads", CleanupDiskProtect: false}).Error)
	var adds atomic.Int64
	dl := &fakeDownloader{addResult: downloader.AddTorrentResult{Success: true, Hash: "abc"}, freSpace: 1 << 50, onAdd: func() { adds.Add(1) }}
	t.Cleanup(internal.SwapPushDownloaderFactory(func(models.DownloaderSetting) (downloader.Downloader, error) { return dl, nil }))
	ds := models.DownloaderSetting{Name: "qb", Type: "qbittorrent", URL: "http://127.0.0.1:1", Enabled: true}
	require.NoError(t, db.Create(&ds).Error)
	withOrchestrator(t, &fakeV2Site{id: "hdsky", name: "HDSky", data: minimalTorrentBytes(4096)})
	tripGuardForEntrances(t, db, "hdsky")

	resp := server.processTorrentPush(httptest.NewRequest(http.MethodPost, "/api/v2/torrents/push", nil), TorrentPushRequest{
		DownloadURL: "/api/site/hdsky/torrent/1/download", DownloaderIDs: []uint{ds.ID}, TorrentTitle: "Guarded",
	})
	require.Len(t, resp.Results, 1)
	assert.False(t, resp.Results[0].Success)
	assert.Equal(t, internal.GuardBlockedMessage("hdsky"), resp.Results[0].Message)
	assert.False(t, resp.Success)
	assert.Zero(t, adds.Load())
}

// App 推送（MCP 的 push_torrent 与 AI 助手经 mcpBackend 调同一个处理）：被保护拦下时 success 为假、message 是统一文字，没有加入。
func TestAppPush_RatioGuard(t *testing.T) {
	srv, _ := setupAppSearch(t)
	var adds atomic.Int64
	dl := &fakeDownloader{addResult: downloader.AddTorrentResult{Success: true, Hash: "abc"}, freSpace: 1 << 50, onAdd: func() { adds.Add(1) }}
	t.Cleanup(internal.SwapPushDownloaderFactory(func(models.DownloaderSetting) (downloader.Downloader, error) { return dl, nil }))
	internal.GetDiskBudget().Reset()
	t.Cleanup(func() { internal.GetDiskBudget().Reset() })
	ds := models.DownloaderSetting{Name: "qb", Type: "qbittorrent", URL: "http://127.0.0.1:1", Enabled: true, IsDefault: true}
	require.NoError(t, global.GlobalDB.DB.Create(&ds).Error)
	tripGuardForEntrances(t, global.GlobalDB.DB, "hdsky")

	w := appAsWith(t, srv.appPush, http.MethodPost, "/api/app/v1/push", `{"site":"hdsky","torrent_id":"2","title":"Dune 2"}`, "app:write")
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	assertNoSecrets(t, w.Body.Bytes())
	var res AppPushResult
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &res))
	assert.False(t, res.Success)
	assert.Equal(t, internal.GuardBlockedMessage("hdsky"), res.Message)
	assert.Zero(t, adds.Load())
}

// App 推送被分享率保护拦下时审计记 denied:ratio_guard（和 qB 兼容入口一致），不是 error:push_failed；
// 别的原因推送失败仍记 error:push_failed。
func TestAppPush_RatioGuardAudit(t *testing.T) {
	srv, _ := setupAppSearch(t)
	dl := &fakeDownloader{addResult: downloader.AddTorrentResult{Success: true, Hash: "abc"}, freSpace: 1 << 50}
	t.Cleanup(internal.SwapPushDownloaderFactory(func(models.DownloaderSetting) (downloader.Downloader, error) { return dl, nil }))
	internal.GetDiskBudget().Reset()
	t.Cleanup(func() { internal.GetDiskBudget().Reset() })
	db := global.GlobalDB.DB
	require.NoError(t, db.Create(&models.DownloaderSetting{Name: "qb", Type: "qbittorrent", URL: "http://127.0.0.1:1", Enabled: true, IsDefault: true}).Error)
	require.NoError(t, db.AutoMigrate(&models.APIToken{}))
	tokens := apitoken.New(db)
	audit := &fakeAppAudit{}
	srv.SetAPITokens(tokens, audit)
	_, plain, err := tokens.Create(context.Background(), apitoken.CreateInput{Name: "push", Scopes: []string{apitoken.ScopeAppWrite}}, "admin")
	require.NoError(t, err)
	h := srv.appHandler(appRoute{http.MethodPost, "/push", apitoken.ScopeAppWrite, srv.appPush})
	push := func(id string) (AppPushResult, app.AuditEntry) {
		t.Helper()
		req := httptest.NewRequest(http.MethodPost, appPrefix+"/push", strings.NewReader(`{"site":"hdsky","torrent_id":"`+id+`"}`))
		req.Header.Set("Authorization", "Bearer "+plain)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, req)
		require.Equal(t, http.StatusOK, w.Code, w.Body.String())
		var res AppPushResult
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &res))
		all := audit.all()
		require.NotEmpty(t, all)
		return res, all[len(all)-1]
	}

	tripGuardForEntrances(t, db, "hdsky")
	res, a := push("2")
	assert.False(t, res.Success)
	assert.Equal(t, internal.GuardBlockedMessage("hdsky"), res.Message)
	assert.Equal(t, "POST /api/app/v1/push", a.Command)
	assert.Equal(t, "denied:ratio_guard", a.Result)

	// 换下保护（测试结束由 tripGuardForEntrances 换回），下载器拒绝加入：仍是 error:push_failed
	_ = guard.SwapDefault(nil)
	dl.addResult = downloader.AddTorrentResult{Success: false, Message: "下载器拒绝了这个种子"}
	res, a = push("3")
	assert.False(t, res.Success)
	assert.Equal(t, "error:push_failed", a.Result)
}
