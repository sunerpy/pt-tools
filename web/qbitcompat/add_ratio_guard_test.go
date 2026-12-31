package qbitcompat

import (
	"context"
	"net/http"
	"net/url"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/sunerpy/pt-tools/global"
	"github.com/sunerpy/pt-tools/internal"
	"github.com/sunerpy/pt-tools/internal/apitoken"
	"github.com/sunerpy/pt-tools/internal/guard"
	"github.com/sunerpy/pt-tools/models"
	"github.com/sunerpy/pt-tools/thirdpart/downloader"
)

// pushOnlyDL 是推送汇合点用的假下载器：预检查说没有这个种子；加入只记次数（被分享率保护拦下时不该调到）。
type pushOnlyDL struct {
	downloader.Downloader
	mu   sync.Mutex
	adds int
}

func (d *pushOnlyDL) CheckTorrentExists(string) (bool, error) { return false, nil }
func (d *pushOnlyDL) Close() error                            { return nil }

func (d *pushOnlyDL) AddTorrentFileEx([]byte, downloader.AddTorrentOptions) (downloader.AddTorrentResult, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.adds++
	return downloader.AddTorrentResult{Success: true}, nil
}

func (d *pushOnlyDL) addCount() int {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.adds
}

// tripForCompat 在兼容入口的测试库里把 sites 记成已触发，装上读这个库的分享率保护。
func (e *env) tripForCompat(sites ...string) {
	e.t.Helper()
	require.NoError(e.t, e.db.AutoMigrate(&models.RatioGuardState{}, &models.RatioGuardPaused{}))
	at := e.now.Add(-time.Hour)
	for _, s := range sites {
		require.NoError(e.t, e.db.Create(&models.RatioGuardState{Site: s, State: models.RatioGuardTripped, Signal: guard.SignalBillable, TrippedAt: &at}).Error)
	}
	g := guard.New(guard.Config{DB: e.db})
	require.NoError(e.t, g.Load(context.Background()))
	e.t.Cleanup(guard.SwapDefault(g))
}

// 经真实的推送汇合点：站点的分享率保护已触发时种子不加进下载器，按 qB 的语义回 Fails.，审计记 denied:ratio_guard、
// 原因是统一文字；兼容入口不记所有权（没有加进去）。
func TestAddRatioGuardBlocked(t *testing.T) {
	e := newEnv(t)
	e.withSites()
	ck := e.login(e.token(apitoken.ScopeQbitCompat))
	e.tripForCompat("qasite")

	prev := global.GlobalDB
	global.GlobalDB = &models.TorrentDB{DB: e.db}
	t.Cleanup(func() { global.GlobalDB = prev })
	dl := &pushOnlyDL{}
	t.Cleanup(internal.SwapPushDownloaderFactory(func(models.DownloaderSetting) (downloader.Downloader, error) { return dl, nil }))
	e.srv.deps.Push = internal.PushTorrentToDownloader

	known := torrentFile("Dune.2024.2160p", "https://qa.example/announce.php?passkey=pk", "")
	w := e.postAdd(ck, [][]byte{known}, nil)
	require.Equal(t, http.StatusOK, w.Code)
	assert.Equal(t, "Fails.", w.Body.String())
	assert.Zero(t, dl.addCount(), "没有加进下载器")

	// 链接（经站点下载）也一样
	w = e.do(http.MethodPost, "/api/v2/torrents/add", url.Values{"urls": {"https://qa.example/download.php?id=42"}}, ck)
	require.Equal(t, http.StatusOK, w.Code)
	assert.Equal(t, "Fails.", w.Body.String())
	assert.Zero(t, dl.addCount())

	a := e.audit.all()
	require.Len(t, a, 2)
	for _, x := range a {
		assert.Equal(t, "denied:ratio_guard", x.Result)
		assert.Equal(t, []string{internal.GuardBlockedMessage("qasite")}, x.Args["reasons"])
	}
	var owned int64
	require.NoError(t, e.db.Model(&models.QbitCompatTorrent{}).Count(&owned).Error)
	assert.Zero(t, owned, "没有加进去的不记所有权")
}

// 一批里有被保护拦下的、也有加进去的：和别的部分失败一样回 Ok.，审计记 error:partial；全被拦下时回 Fails.。
func TestAddRatioGuardPartial(t *testing.T) {
	e := newEnv(t)
	e.withSites()
	ck := e.login(e.token(apitoken.ScopeQbitCompat))
	base := e.srv.deps.Push
	e.srv.deps.Push = func(ctx context.Context, req internal.PushTorrentRequest) (*internal.PushTorrentResult, error) {
		if req.SiteID == "qasite" {
			return internal.GuardBlockedResult(req.SiteID, ""), nil
		}
		return base(ctx, req)
	}

	known := torrentFile("Dune.2024.2160p", "https://qa.example/announce.php?passkey=pk", "")
	unknown := torrentFile("other", "https://tracker.unknown.example/announce", "")
	w := e.postAdd(ck, [][]byte{known, unknown}, nil)
	require.Equal(t, http.StatusOK, w.Code)
	assert.Equal(t, "Ok.", w.Body.String())

	w = e.postAdd(ck, [][]byte{known}, nil)
	assert.Equal(t, "Fails.", w.Body.String())

	a := e.audit.all()
	require.Len(t, a, 2)
	assert.Equal(t, "error:partial", a[0].Result)
	assert.Equal(t, "denied:ratio_guard", a[1].Result)
}
