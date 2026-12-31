package web

import (
	"context"
	"encoding/json"
	"net/http"
	"strconv"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/sunerpy/pt-tools/global"
	"github.com/sunerpy/pt-tools/internal/apitoken"
	"github.com/sunerpy/pt-tools/internal/guard"
	"github.com/sunerpy/pt-tools/internal/remote"
	"github.com/sunerpy/pt-tools/models"
	"github.com/sunerpy/pt-tools/web/middleware"
)

// guardAt 是测试里 hdsky 触发的时间。
var guardAt = time.Date(2026, 12, 18, 2, 30, 0, 0, time.UTC)

// installAppGuard 给 App API 的测试服务装上分享率保护：hdsky 已触发（计费下载异常），保护暂停了一个种子。
func installAppGuard(t *testing.T, srv *Server) *guard.Guard {
	t.Helper()
	db := global.GlobalDB.DB
	require.NoError(t, db.AutoMigrate(&models.NotificationConf{}, &models.ActionAudit{}))
	require.NoError(t, srv.store.SaveGlobalSettings(models.SettingsGlobal{DownloadDir: t.TempDir(), DefaultIntervalMinutes: 10}))
	require.NoError(t, db.Create(&models.SiteSetting{Name: "hdsky", AuthMethod: "cookie", Enabled: true}).Error)
	raw, err := json.Marshal(guard.Metrics{
		WindowHours: 24, BaselineAt: guardAt.Add(-24 * time.Hour), At: guardAt,
		BilledBytes: 1600 << 30, ExpectedBytes: 166 << 30, UnexplainedBytes: 1434 << 30,
		RatioBefore: 3.2, RatioNow: 1.9, RatioAdjusted: 2.1, DropPct: 34.4, ThresholdBytes: 50 << 30, ThresholdPct: 15,
		LedgerPartial: true, Missing: []string{"tr"}, PartialJudged: true,
	})
	require.NoError(t, err)
	at := guardAt
	require.NoError(t, db.Create(&models.RatioGuardState{
		Site: "hdsky", State: models.RatioGuardTripped, Signal: guard.SignalBillable, Reason: "24 小时内多出 1.40 TiB",
		Metrics: string(raw), TrippedAt: &at,
	}).Error)
	require.NoError(t, db.Create(&models.RatioGuardPaused{Site: "hdsky", DownloaderID: 1, InfoHash: "aaaa", State: models.RatioGuardRowPaused}).Error)
	g := guard.New(guard.Config{DB: db, Settings: srv.store.RatioGuardSettings})
	require.NoError(t, g.Load(context.Background()))
	srv.SetRatioGuard(g)
	return g
}

func guardState(t *testing.T) models.RatioGuardState {
	t.Helper()
	var st models.RatioGuardState
	require.NoError(t, global.GlobalDB.DB.Where("site = ?", "hdsky").First(&st).Error)
	return st
}

// retrip 把 hdsky 改回已触发，暂停表里再放一个保护暂停的种子。
func retrip(t *testing.T, g *guard.Guard) {
	t.Helper()
	db := global.GlobalDB.DB
	require.NoError(t, db.Model(&models.RatioGuardState{}).Where("site = ?", "hdsky").
		Updates(map[string]any{"state": models.RatioGuardTripped, "tripped_at": time.Now().UTC()}).Error)
	require.NoError(t, db.Create(&models.RatioGuardPaused{Site: "hdsky", DownloaderID: 1, InfoHash: "bbbb", State: models.RatioGuardRowPaused}).Error)
	require.NoError(t, g.Load(context.Background()))
}

// 状态：只读令牌能看，已触发的在前，触发时间与数据是 Unix 秒与字节，回应里没有密钥与链接；meta 的功能组里有 ratio_guard。
func TestAppGuard_Status(t *testing.T) {
	e := newAppEnv(t)
	installAppGuard(t, e.srv)
	read := e.token(apitoken.ScopeAppRead)

	w := e.do(appReq{method: http.MethodGet, path: appPrefix + "/guard", bearer: read})
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	assertNoSecrets(t, w.Body.Bytes())
	var out AppGuardStatus
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &out))
	assert.True(t, out.Enabled)
	assert.Equal(t, 1, out.Tripped)
	require.NotEmpty(t, out.Sites)
	s := out.Sites[0]
	assert.Equal(t, "hdsky", s.Site)
	assert.Equal(t, models.RatioGuardTripped, s.State)
	assert.Equal(t, guard.SignalBillable, s.Signal)
	assert.Equal(t, guard.SignalLabel(guard.SignalBillable), s.SignalLabel)
	assert.Equal(t, "24 小时内多出 1.40 TiB", s.Reason)
	require.NotNil(t, s.TrippedAt)
	assert.Equal(t, guardAt.Unix(), *s.TrippedAt)
	assert.Equal(t, 1, s.Paused)
	require.NotNil(t, s.Metrics)
	assert.EqualValues(t, 1434<<30, s.Metrics.UnexplainedBytes)
	require.NotNil(t, s.Metrics.BaselineAt)
	assert.Equal(t, guardAt.Add(-24*time.Hour).Unix(), *s.Metrics.BaselineAt)
	assert.Equal(t, guardAt.Unix(), s.Metrics.At)
	assert.True(t, s.Metrics.PartialJudged)
	assert.Equal(t, []string{"tr"}, s.Metrics.Missing)
	assert.Empty(t, e.audit.all(), "读请求不记审计")

	w = e.do(appReq{method: http.MethodGet, path: appPrefix + "/meta", bearer: read})
	require.Equal(t, http.StatusOK, w.Code)
	var meta AppMeta
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &meta))
	assert.Contains(t, meta.Features, "ratio_guard")
}

// 恢复：要 app:write（只读令牌被拒并记审计）；resume_torrents 为 false 时暂停的种子保持暂停；恢复人记 api_token:令牌编号，
// 审计通道是 api_token、带站点与结果；没触发回 409；多出来的字段回 400；不带请求体时同时开始种子。
func TestAppGuard_Resume(t *testing.T) {
	e := newAppEnv(t)
	g := installAppGuard(t, e.srv)
	read := e.token(apitoken.ScopeAppRead)
	full := e.token(apitoken.ScopeAppRead, apitoken.ScopeAppWrite)
	tok, err := e.tokens.Verify(context.Background(), full)
	require.NoError(t, err)
	tokID := strconv.FormatUint(uint64(tok.ID), 10)
	path := appPrefix + "/guard/hdsky/resume"

	w := e.do(appReq{method: http.MethodPost, path: path, bearer: read, body: `{"resume_torrents":false}`})
	assert.Equal(t, http.StatusForbidden, w.Code)
	assert.Equal(t, models.RatioGuardTripped, guardState(t).State, "被拒时不恢复")

	w = e.do(appReq{method: http.MethodPost, path: path, bearer: full, body: `{"resume_torrents":false}`})
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	assertNoSecrets(t, w.Body.Bytes())
	var res AppGuardResumeResult
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &res))
	assert.Equal(t, "hdsky", res.Site)
	assert.False(t, res.ResumeTorrents)
	assert.Equal(t, 1, res.Kept)
	assert.Contains(t, res.Message, "保持暂停")
	st := guardState(t)
	assert.Equal(t, models.RatioGuardOK, st.State)
	assert.Equal(t, "api_token:"+tokID, st.ResumedBy)
	_, tripped := g.Tripped("hdsky")
	assert.False(t, tripped, "恢复以后不再拦截")
	var row models.RatioGuardPaused
	require.NoError(t, global.GlobalDB.DB.Where("info_hash = ?", "aaaa").First(&row).Error)
	assert.Equal(t, models.RatioGuardRowKept, row.State)
	var guardAudit models.ActionAudit
	require.NoError(t, global.GlobalDB.DB.Where("channel_type = ? AND command = ?", "ratio_guard", "ratio_guard:resumed").First(&guardAudit).Error)
	assert.Equal(t, "api_token:"+tokID, guardAudit.ChannelUserID, "保护自己的审计也记令牌编号")

	w = e.do(appReq{method: http.MethodPost, path: path, bearer: full})
	assert.Equal(t, http.StatusConflict, w.Code, "没触发")
	assert.Equal(t, "conflict", errorCode(t, w))
	w = e.do(appReq{method: http.MethodPost, path: path, bearer: full, body: `{"x":1}`})
	assert.Equal(t, http.StatusBadRequest, w.Code)

	retrip(t, g)
	w = e.do(appReq{method: http.MethodPost, path: appPrefix + "/guard/HDSky/resume", bearer: full})
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &res))
	assert.True(t, res.ResumeTorrents, "不带请求体时同时开始保护暂停的种子")
	assert.Zero(t, res.Kept)
	var row2 models.RatioGuardPaused
	require.NoError(t, global.GlobalDB.DB.Where("info_hash = ?", "bbbb").First(&row2).Error)
	assert.NotEqual(t, models.RatioGuardRowPaused, row2.State, "交给保护去开始")

	var results []string
	for _, a := range e.audit.all() {
		require.Equal(t, "POST "+appPrefix+"/guard/{site}/resume", a.Command)
		assert.Equal(t, middleware.KindAPIToken, a.ChannelType)
		results = append(results, a.Result)
		if a.Result == "success" {
			assert.Equal(t, tokID, a.ChannelUserID)
			assert.Equal(t, "hdsky", a.Args["site"])
		}
	}
	assert.Equal(t, []string{"denied:scope", "success", "error:http_409", "error:http_400", "success"}, results)
	first := e.audit.all()[1]
	assert.Equal(t, false, first.Args["resume_torrents"])
	assert.Equal(t, 1, first.Args["kept"])
}

// 没装分享率保护：状态与恢复都回 503。
func TestAppGuard_Unavailable(t *testing.T) {
	e := newAppEnv(t)
	full := e.token(apitoken.ScopeAppRead, apitoken.ScopeAppWrite)
	w := e.do(appReq{method: http.MethodGet, path: appPrefix + "/guard", bearer: full})
	assert.Equal(t, http.StatusServiceUnavailable, w.Code)
	assert.Equal(t, "unavailable", errorCode(t, w))
	w = e.do(appReq{method: http.MethodPost, path: appPrefix + "/guard/hdsky/resume", bearer: full})
	assert.Equal(t, http.StatusServiceUnavailable, w.Code)
}

// 远程设备经隧道：只读设备能看不能恢复；完全控制的设备能恢复，恢复人记 remote_device:设备编号，审计通道是 remote_device。
func TestAppGuard_RemoteDevice(t *testing.T) {
	e := newRemoteEnv(t)
	installAppGuard(t, e.srv)
	_, readC := e.device(remote.ScopesRead)
	fullDev, fullC := e.device(remote.ScopesFull)
	devID := strconv.FormatUint(uint64(fullDev.ID), 10)

	status, body := tunnel(t, readC, http.MethodGet, appPrefix+"/guard", "", nil)
	require.Equal(t, http.StatusOK, status, body)
	assertNoSecrets(t, []byte(body))
	status, _ = tunnel(t, readC, http.MethodPost, appPrefix+"/guard/hdsky/resume", "", nil)
	assert.Equal(t, http.StatusForbidden, status)

	status, body = tunnel(t, fullC, http.MethodPost, appPrefix+"/guard/hdsky/resume", `{"resume_torrents":true}`, nil)
	require.Equal(t, http.StatusOK, status, body)
	assert.Equal(t, "remote_device:"+devID, guardState(t).ResumedBy)
	entries := e.audit.all()
	require.Len(t, entries, 2)
	assert.Equal(t, middleware.KindRemoteDevice, entries[1].ChannelType)
	assert.Equal(t, devID, entries[1].ChannelUserID)
	assert.Equal(t, "success", entries[1].Result)
	assert.Equal(t, true, entries[1].Args["resume_torrents"])
}

// App API 只给出恢复人的通道（web、api_token、remote_device、ChatOps 通道），不给出网页登录用户名或令牌编号
func TestAppGuardSiteView_ResumedByChannelOnly(t *testing.T) {
	for in, want := range map[string]string{
		"web:admin":          "web",
		"api_token:12":       "api_token",
		"remote_device:dev1": "remote_device",
		"telegram:10086":     "telegram",
		"":                   "",
		"web":                "web",
	} {
		assert.Equal(t, want, appGuardSiteView(guard.SiteStatus{ResumedBy: in}).ResumedBy, in)
	}
}
