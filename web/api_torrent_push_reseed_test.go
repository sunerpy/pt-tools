package web

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/sunerpy/pt-tools/global"
	"github.com/sunerpy/pt-tools/internal"
	"github.com/sunerpy/pt-tools/models"
)

// fakePushReseeder 是假的推送前辅种：按 res、err 回，记下每次查的。
type fakePushReseeder struct {
	mu    sync.Mutex
	res   internal.PushReseedResult
	err   error
	calls []internal.PushReseedQuery
}

func (f *fakePushReseeder) CheckPushReseed(_ context.Context, q internal.PushReseedQuery) (internal.PushReseedResult, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, q)
	return f.res, f.err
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

// 选了几台下载器：改为辅种时挑原种子用的下载器和先问时一样（选的全部、按选的顺序），弹窗里说的那台就是加进去的那台
// （以前改为辅种只按第一台挑，数据在几台下载器里时会加进另一台，#933 手动推送第二轮评审）。
func TestTorrentPushReseedChooseUsesAllSelected(t *testing.T) {
	e := newReseedPushEnv(t)
	var first models.DownloaderSetting
	require.NoError(t, global.GlobalDB.DB.First(&first, e.dlID).Error)
	other := models.DownloaderSetting{Name: "保种", Type: "qbittorrent", URL: first.URL, Enabled: true}
	require.NoError(t, global.GlobalDB.DB.Create(&other).Error)
	// 推送的是选的第一台；数据所在的那台（保种）选在后面
	selected := []uint{e.dlID, other.ID}
	push := func(id, mode string) TorrentPushResponse {
		req := httptest.NewRequest(http.MethodPost, "/api/v2/torrents/push", nil)
		return e.server.processTorrentPush(req, TorrentPushRequest{
			DownloadURL: "/api/site/hdsky/torrent/" + id + "/download", DownloaderIDs: selected, TorrentTitle: "Movie." + id,
			Category: "movies", Tags: "t", Reseed: mode,
		})
	}
	e.f.res = internal.PushReseedResult{Action: internal.PushReseedFound, DownloaderID: other.ID, DownloaderName: "保种", SourceComplete: true, Message: "找到了"}
	resp := push("1", pushReseedAsk)
	require.NotNil(t, resp.Reseed)
	e.f.res = internal.PushReseedResult{Action: internal.PushReseedQueued, DownloaderID: other.ID, DownloaderName: "保种", JobID: 5, Message: "已改为辅种"}
	resp = push("1", pushReseedChoose)
	require.True(t, resp.Success, resp.Message)
	require.Len(t, e.f.calls, 2)
	assert.Equal(t, internal.ReseedCheckAsk, e.f.calls[0].Mode)
	assert.Equal(t, selected, e.f.calls[0].TargetDownloaderIDs)
	assert.Equal(t, internal.ReseedCheckForce, e.f.calls[1].Mode)
	assert.Equal(t, selected, e.f.calls[1].TargetDownloaderIDs, "改为辅种按选的全部下载器挑，和先问时一样")
	assert.Equal(t, "已改为辅种", resp.Results[0].Message, "加进的就在选的下载器里")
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

// qbitHoldingServer 是一个已经有任何种子的假 qBittorrent：查种子属性都回 200。
func qbitHoldingServer(t *testing.T) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/v2/auth/login":
			_, _ = w.Write([]byte("Ok."))
		case "/api/v2/app/version":
			_, _ = w.Write([]byte("v4.6.0"))
		case "/api/v2/torrents/properties":
			_, _ = w.Write([]byte(`{"save_path":"/downloads"}`))
		case "/api/v2/torrents/add":
			t.Errorf("不该往已经有的那台加种子")
		default:
			w.WriteHeader(http.StatusOK)
		}
	}))
	t.Cleanup(srv.Close)
	return srv
}

// 改为辅种按选的顺序找一台推：推不了（连不上）、里面已经有这个种子的换下一台，原因写进结果；选的都推不了时报出各台的原因，
// 都已经有了时是跳过（结果写已经有的那台）；推送前辅种本身出错时不换（换了也一样，#933 网页推送评审）。
func TestTorrentPushReseedChooseFallsBack(t *testing.T) {
	e := newReseedPushEnv(t)
	db := global.GlobalDB.DB
	down := models.DownloaderSetting{Name: "坏的", Type: "qbittorrent", URL: "http://127.0.0.1:9", Enabled: true}
	require.NoError(t, db.Create(&down).Error)
	has := models.DownloaderSetting{Name: "有了", Type: "qbittorrent", URL: qbitHoldingServer(t).URL, Enabled: true}
	require.NoError(t, db.Create(&has).Error)
	push := func(id string, ids ...uint) TorrentPushResponse {
		req := httptest.NewRequest(http.MethodPost, "/api/v2/torrents/push", nil)
		return e.server.processTorrentPush(req, TorrentPushRequest{
			DownloadURL: "/api/site/hdsky/torrent/" + id + "/download", DownloaderIDs: ids, TorrentTitle: "Movie." + id, Reseed: pushReseedChoose,
		})
	}
	e.f.res = internal.PushReseedResult{
		Action: internal.PushReseedQueued, DownloaderID: 9, DownloaderName: "保种", JobID: 5, Created: true, Message: "已改为辅种（任务 5）",
	}
	resp := push("1", down.ID, has.ID, e.dlID)
	require.True(t, resp.Success, resp.Message)
	require.Len(t, resp.Results, 1)
	r := resp.Results[0]
	assert.Equal(t, uint(9), r.DownloaderID)
	assert.Equal(t, "保种", r.DownloaderName)
	assert.True(t, strings.HasPrefix(r.Message, "已改为辅种（任务 5）；没有加进你选的下载器；下载器 坏的 推不了："), r.Message)
	assert.True(t, strings.HasSuffix(r.Message, "；下载器 有了 里已经有这个种子"), r.Message)
	require.Len(t, e.f.calls, 1, "推到没有这个种子的那台时才查")
	assert.Equal(t, internal.ReseedCheckForce, e.f.calls[0].Mode)
	assert.Equal(t, []uint{down.ID, has.ID, e.dlID}, e.f.calls[0].TargetDownloaderIDs, "挑原种子照旧按选的全部")
	assert.Nil(t, e.added, "不加进推送的那台")

	// 选的都推不了：报错，原因是各台的
	resp = push("2", down.ID)
	assert.False(t, resp.Success)
	require.Len(t, resp.Results, 1)
	assert.Equal(t, down.ID, resp.Results[0].DownloaderID)
	assert.Equal(t, "坏的", resp.Results[0].DownloaderName)
	assert.True(t, strings.HasPrefix(resp.Results[0].Message, "下载器 坏的 推不了：创建下载器实例失败"), resp.Results[0].Message)

	// 有了的以外都推不了：跳过，结果写已经有的那台
	resp = push("3", down.ID, has.ID)
	assert.True(t, resp.Success)
	require.Len(t, resp.Results, 1)
	assert.True(t, resp.Results[0].Skipped)
	assert.Equal(t, has.ID, resp.Results[0].DownloaderID)
	assert.Equal(t, "有了", resp.Results[0].DownloaderName)
	assert.NotEmpty(t, resp.Results[0].TorrentHash)
	assert.True(t, strings.HasSuffix(resp.Results[0].Message, "；下载器 有了 里已经有这个种子"), resp.Results[0].Message)
	assert.Len(t, e.f.calls, 1, "没推到要查的那一步")

	// 换到第二台推、没找到能辅种的：结果写推到的那台
	e.f.res = internal.PushReseedResult{}
	resp = push("4", down.ID, e.dlID)
	assert.False(t, resp.Success)
	require.Len(t, resp.Results, 1)
	assert.Equal(t, e.dlID, resp.Results[0].DownloaderID)
	assert.Equal(t, "qbmock", resp.Results[0].DownloaderName)
	assert.Contains(t, resp.Results[0].Message, "没有找到文件完全相同、已经下完的种子")
	assert.Contains(t, resp.Results[0].Message, "；下载器 坏的 推不了：")
	assert.Nil(t, e.added)

	// 推送前辅种本身出错：不换下一台，直接报
	other := models.DownloaderSetting{Name: "另一台", Type: "qbittorrent", URL: qbitHoldingServer(t).URL, Enabled: true}
	require.NoError(t, db.Create(&other).Error)
	calls := len(e.f.calls)
	e.f.err = errors.New("读不到设置")
	resp = push("5", e.dlID, other.ID)
	assert.False(t, resp.Success)
	require.Len(t, resp.Results, 1)
	assert.Equal(t, e.dlID, resp.Results[0].DownloaderID)
	assert.Equal(t, "推送前辅种失败: 读不到设置", resp.Results[0].Message)
	assert.Len(t, e.f.calls, calls+1, "只查了一次")
}

// 先问回原种子的 info hash；改为辅种时页面带回下载器与它，推送前辅种只核对这一个（#933 网页推送评审）。
func TestTorrentPushReseedChooseCarriesSource(t *testing.T) {
	e := newReseedPushEnv(t)
	e.f.res = internal.PushReseedResult{
		Action: internal.PushReseedFound, DownloaderID: 2, DownloaderName: "保种", SourceName: "Movie.A", SourceHash: "aaaa",
		SourceComplete: true, SourceProgress: 1, Message: "找到了",
	}
	resp := e.push("1", pushReseedAsk)
	require.NotNil(t, resp.Reseed)
	assert.Equal(t, "aaaa", resp.Reseed.SourceHash)

	e.f.res = internal.PushReseedResult{Action: internal.PushReseedQueued, DownloaderID: 2, DownloaderName: "保种", JobID: 5, Message: "已改为辅种"}
	req := httptest.NewRequest(http.MethodPost, "/api/v2/torrents/push", nil)
	resp = e.server.processTorrentPush(req, TorrentPushRequest{
		DownloadURL: "/api/site/hdsky/torrent/1/download", DownloaderIDs: []uint{e.dlID}, TorrentTitle: "Movie.1",
		Reseed: pushReseedChoose, ReseedDownloaderID: 2, ReseedSourceHash: "aaaa",
	})
	require.True(t, resp.Success, resp.Message)
	require.Len(t, e.f.calls, 2)
	assert.Equal(t, &internal.PushReseedSource{DownloaderID: 2, Hash: "aaaa"}, e.f.calls[1].Chosen)

	// 没带（旧页面）：不核对某一个
	resp = e.push("2", pushReseedChoose)
	require.True(t, resp.Success, resp.Message)
	require.Len(t, e.f.calls, 3)
	assert.Nil(t, e.f.calls[2].Chosen)
}
