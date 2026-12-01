package web

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/sunerpy/pt-tools/internal"
	"github.com/sunerpy/pt-tools/models"
)

// fakePushReseeder 是假的推送前辅种：按 res 回，记下每次查的。
type fakePushReseeder struct {
	mu    sync.Mutex
	res   internal.PushReseedResult
	calls []internal.PushReseedQuery
}

func (f *fakePushReseeder) CheckPushReseed(_ context.Context, q internal.PushReseedQuery) (internal.PushReseedResult, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, q)
	return f.res, nil
}

func (f *fakePushReseeder) PushReseedState(context.Context, internal.PushReseedKey) internal.PushReseedState {
	return internal.PushReseedState{}
}

type reseedPushEnv struct {
	server *Server
	dlID   uint
	// added 是假 qBittorrent 收到的加种子请求（没加时为空）
	added map[string][]string
	f     *fakePushReseeder
}

func newReseedPushEnv(t *testing.T) *reseedPushEnv {
	t.Helper()
	writeWebTestSecretKey(t)
	server, db := setupTestServer(t)
	require.NoError(t, db.AutoMigrate(&models.TorrentInfo{}, &models.DownloaderSetting{}, &models.SiteSetting{}, &models.SettingsGlobal{}))
	require.NoError(t, db.Create(&models.SettingsGlobal{DownloadDir: "downloads", CleanupDiskProtect: false}).Error)
	e := &reseedPushEnv{server: server, f: &fakePushReseeder{}}
	mock := qbitCaptureServer(t, &e.added)
	dl := models.DownloaderSetting{Name: "qbmock", Type: "qbittorrent", URL: mock.URL, Enabled: true}
	require.NoError(t, db.Create(&dl).Error)
	e.dlID = dl.ID
	withOrchestrator(t, &fakeV2Site{id: "hdsky", name: "HDSky", data: minimalTorrentBytes(4096)})
	internal.SetPushReseeder(e.f)
	t.Cleanup(func() { internal.SetPushReseeder(nil) })
	return e
}

func (e *reseedPushEnv) push(id, mode string) TorrentPushResponse {
	req := httptest.NewRequest(http.MethodPost, "/api/v2/torrents/push", nil)
	return e.server.processTorrentPush(req, TorrentPushRequest{
		DownloadURL: "/api/site/hdsky/torrent/" + id + "/download", DownloaderIDs: []uint{e.dlID}, TorrentTitle: "Movie." + id,
		Category: "movies", Tags: "t", Reseed: mode,
	})
}

// 推送前辅种（#933 P2）的 ask：找到了就不推，回找到的给用户选；没找到时照常推送（推送本身不再查）。
func TestTorrentPushReseedAsk(t *testing.T) {
	e := newReseedPushEnv(t)
	e.f.res = internal.PushReseedResult{
		Action: internal.PushReseedFound, DownloaderID: 2, DownloaderName: "保种", SourceName: "Movie.A", SourceComplete: true, SourceProgress: 1,
		Message: "下载器 保种 里已有文件完全相同的种子「Movie.A」",
	}
	resp := e.push("1", pushReseedAsk)
	assert.False(t, resp.Success)
	assert.Empty(t, resp.Results)
	require.NotNil(t, resp.Reseed)
	assert.Equal(t, TorrentPushReseed{
		Kind: "same_files", DownloaderID: 2, DownloaderName: "保种", SourceName: "Movie.A", SourceComplete: true, SourceProgress: 1,
		Message: "下载器 保种 里已有文件完全相同的种子「Movie.A」",
	}, *resp.Reseed)
	assert.Equal(t, resp.Reseed.Message, resp.Message)
	assert.Nil(t, e.added, "不推")
	require.Len(t, e.f.calls, 1)
	q := e.f.calls[0]
	assert.Equal(t, internal.ReseedCheckAsk, q.Mode)
	assert.Equal(t, internal.SourceKindManual, q.Source)
	assert.Equal(t, []string{"hdsky", "1", "1", "Movie.1", "movies", "t"}, []string{q.SiteID, q.TorrentID, q.DetailID, q.Title, q.Category, q.Tags})
	assert.Equal(t, []uint{e.dlID}, q.TargetDownloaderIDs)
	assert.Len(t, q.InfoHash, 40, "按种子文件算出 info hash")

	for action, kind := range map[internal.PushReseedAction]string{internal.PushReseedElsewhere: "same_hash", internal.PushReseedQueued: "reseeding"} {
		e.f.res = internal.PushReseedResult{Action: action, DownloaderID: 2, DownloaderName: "保种", Message: kind}
		resp = e.push("2", pushReseedAsk)
		require.NotNil(t, resp.Reseed, kind)
		assert.Equal(t, kind, resp.Reseed.Kind)
		assert.Nil(t, e.added)
	}

	// 没找到：照常推送，推送本身不再查
	e.f.res = internal.PushReseedResult{}
	calls := len(e.f.calls)
	resp = e.push("3", pushReseedAsk)
	assert.True(t, resp.Success, resp.Message)
	assert.Nil(t, resp.Reseed)
	assert.NotNil(t, e.added, "照常推送")
	assert.Len(t, e.f.calls, calls+1)
}

// 用户选了改为辅种：只推一次、要求辅种；辅种任务加进数据所在的那台下载器（不是选的那台时写明）；没找到时不推。
func TestTorrentPushReseedChoose(t *testing.T) {
	e := newReseedPushEnv(t)
	e.f.res = internal.PushReseedResult{
		Action: internal.PushReseedQueued, DownloaderID: 2, DownloaderName: "保种", JobID: 5, Created: true, Message: "已改为辅种：……（任务 5）",
	}
	resp := e.push("1", pushReseedChoose)
	assert.True(t, resp.Success)
	require.Len(t, resp.Results, 1)
	r := resp.Results[0]
	assert.Equal(t, uint(2), r.DownloaderID)
	assert.Equal(t, "保种", r.DownloaderName)
	assert.True(t, r.Success)
	assert.Equal(t, "已改为辅种：……（任务 5）；没有加进你选的下载器", r.Message)
	assert.NotEmpty(t, r.TorrentHash)
	assert.Nil(t, e.added, "不加进选的下载器")
	require.Len(t, e.f.calls, 1)
	assert.Equal(t, internal.ReseedCheckForce, e.f.calls[0].Mode)
	assert.Equal(t, internal.SourceKindManual, e.f.calls[0].Source)
	assert.Equal(t, []uint{e.dlID}, e.f.calls[0].TargetDownloaderIDs)

	// 数据就在选的那台下载器里
	e.f.res.DownloaderID, e.f.res.DownloaderName = e.dlID, "qbmock"
	resp = e.push("2", pushReseedChoose)
	require.Len(t, resp.Results, 1)
	assert.Equal(t, "已改为辅种：……（任务 5）", resp.Results[0].Message)

	// 没找到能辅种的：不推
	e.f.res = internal.PushReseedResult{}
	resp = e.push("3", pushReseedChoose)
	assert.False(t, resp.Success)
	require.Len(t, resp.Results, 1)
	assert.False(t, resp.Results[0].Success)
	assert.Equal(t, e.dlID, resp.Results[0].DownloaderID)
	assert.Equal(t, "qbmock", resp.Results[0].DownloaderName)
	assert.Contains(t, resp.Results[0].Message, "没有找到文件完全相同、已经下完的种子")
	assert.Nil(t, e.added)
}

// 用户选了照常下载、不带 reseed：照常推送，不查。
func TestTorrentPushReseedDownload(t *testing.T) {
	e := newReseedPushEnv(t)
	e.f.res = internal.PushReseedResult{Action: internal.PushReseedFound, Message: "找到了"}
	for i, mode := range []string{pushReseedDownload, ""} {
		e.added = nil
		resp := e.push(string(rune('1'+i)), mode)
		assert.True(t, resp.Success, mode)
		assert.Nil(t, resp.Reseed)
		assert.NotNil(t, e.added, mode)
	}
	assert.Empty(t, e.f.calls, "不查")
}

// reseed 只认 ask、reseed、download。
func TestApiTorrentPushReseedValidation(t *testing.T) {
	server, _ := setupTestServer(t)
	w := httptest.NewRecorder()
	body := `{"downloadUrl":"/api/site/hdsky/torrent/1/download","downloaderIds":[1],"reseed":"always"}`
	server.apiTorrentPush(w, httptest.NewRequest(http.MethodPost, "/api/v2/torrents/push", strings.NewReader(body)))
	assert.Equal(t, http.StatusBadRequest, w.Code)
	assert.Contains(t, w.Body.String(), "reseed must be ask, reseed or download")
}
