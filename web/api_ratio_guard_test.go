package web

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/sunerpy/pt-tools/core"
	"github.com/sunerpy/pt-tools/global"
	"github.com/sunerpy/pt-tools/internal/guard"
	"github.com/sunerpy/pt-tools/models"
)

type ratioGuardWeb struct {
	srv     *Server
	handler http.Handler
	g       *guard.Guard
}

func newRatioGuardWeb(t *testing.T) *ratioGuardWeb {
	t.Helper()
	srv := setupServer(t)
	srv.mgr.StopAll()
	db := global.GlobalDB.DB
	require.NoError(t, db.AutoMigrate(&models.NotificationConf{}, &models.ActionAudit{}))
	require.NoError(t, srv.store.SaveGlobalSettings(models.SettingsGlobal{DownloadDir: t.TempDir(), DefaultIntervalMinutes: 10}))
	require.NoError(t, db.Create(&models.SiteSetting{Name: "hdsky", AuthMethod: "cookie", Enabled: true}).Error)
	srv.sessions.put("sess-guard", "admin")
	g := guard.New(guard.Config{DB: db, Settings: srv.store.RatioGuardSettings})
	return &ratioGuardWeb{srv: srv, handler: srv.buildHandler(), g: g}
}

func (e *ratioGuardWeb) do(method, path, body string, authed bool) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, bytes.NewBufferString(body))
	req.Header.Set("Content-Type", "application/json")
	if authed {
		req.AddCookie(&http.Cookie{Name: "session", Value: "sess-guard"})
	}
	w := httptest.NewRecorder()
	e.handler.ServeHTTP(w, req)
	return w
}

// 接口只认网页登录；没装保护时状态与恢复回 503，设置照常可用。
func TestRatioGuardAPI_AuthAndUnavailable(t *testing.T) {
	e := newRatioGuardWeb(t)
	for _, c := range []struct{ method, path string }{
		{http.MethodGet, "/api/ratio-guard"},
		{http.MethodGet, "/api/ratio-guard/settings"},
		{http.MethodPut, "/api/ratio-guard/settings"},
		{http.MethodPost, "/api/ratio-guard/hdsky/resume"},
		{http.MethodPut, "/api/ratio-guard/hdsky/disabled"},
	} {
		assert.Equal(t, http.StatusUnauthorized, e.do(c.method, c.path, "{}", false).Code, c.path)
	}
	assert.Equal(t, http.StatusServiceUnavailable, e.do(http.MethodGet, "/api/ratio-guard", "", true).Code)
	assert.Equal(t, http.StatusServiceUnavailable, e.do(http.MethodPost, "/api/ratio-guard/hdsky/resume", "", true).Code)
	assert.Equal(t, http.StatusOK, e.do(http.MethodGet, "/api/ratio-guard/settings", "", true).Code)
}

// 设置：只改给了的字段；输入有误回 400；不认识的字段回 400。
func TestRatioGuardAPI_Settings(t *testing.T) {
	e := newRatioGuardWeb(t)
	w := e.do(http.MethodGet, "/api/ratio-guard/settings", "", true)
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	var cfg core.RatioGuardSettings
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &cfg))
	assert.Equal(t, core.DefaultRatioGuardSettings(), cfg)

	w = e.do(http.MethodPut, "/api/ratio-guard/settings", `{"window_hours":48,"billable_gib":80}`, true)
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &cfg))
	assert.Equal(t, 48, cfg.WindowHours)
	assert.InDelta(t, 80.0, cfg.BillableGiB, 1e-9)
	assert.True(t, cfg.Enabled, "没给的字段不变")
	assert.InDelta(t, 15.0, cfg.RatioDropPct, 1e-9)

	assert.Equal(t, http.StatusBadRequest, e.do(http.MethodPut, "/api/ratio-guard/settings", `{"window_hours":5}`, true).Code)
	assert.Equal(t, http.StatusBadRequest, e.do(http.MethodPut, "/api/ratio-guard/settings", `{"nope":1}`, true).Code)
	assert.Equal(t, http.StatusBadRequest, e.do(http.MethodPut, "/api/ratio-guard/settings", `{`, true).Code)
}

// 状态与恢复：已触发的站点出现在状态里；恢复默认同时开始保护暂停的种子，记恢复者 web:<用户名>；没触发的回 409。
func TestRatioGuardAPI_StatusAndResume(t *testing.T) {
	e := newRatioGuardWeb(t)
	db := global.GlobalDB.DB
	at := time.Now().UTC().Add(-time.Hour)
	require.NoError(t, db.Create(&models.RatioGuardState{Site: "hdsky", State: models.RatioGuardTripped, Signal: guard.SignalBillable, Reason: "多出 1.40 TiB", TrippedAt: &at}).Error)
	require.NoError(t, db.Create(&models.RatioGuardPaused{Site: "hdsky", DownloaderID: 1, InfoHash: "aaaa", State: models.RatioGuardRowPaused}).Error)
	require.NoError(t, e.g.Load(context.Background()))
	e.srv.SetRatioGuard(e.g)

	w := e.do(http.MethodGet, "/api/ratio-guard", "", true)
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	var view guard.StatusView
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &view))
	assert.Equal(t, 1, view.Tripped)
	require.NotEmpty(t, view.Sites)
	assert.Equal(t, "hdsky", view.Sites[0].Site)
	assert.Equal(t, models.RatioGuardTripped, view.Sites[0].State)
	assert.Equal(t, 1, view.Sites[0].Paused)
	assert.True(t, view.Settings.Enabled)

	w = e.do(http.MethodPost, "/api/ratio-guard/hdsky/resume", `{"resume_torrents":false}`, true)
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	var res guard.ResumeResult
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &res))
	assert.False(t, res.ResumeTorrents)
	assert.Equal(t, 1, res.Kept)
	var st models.RatioGuardState
	require.NoError(t, db.Where("site = ?", "hdsky").First(&st).Error)
	assert.Equal(t, models.RatioGuardOK, st.State)
	assert.Equal(t, "web:admin", st.ResumedBy)

	assert.Equal(t, http.StatusConflict, e.do(http.MethodPost, "/api/ratio-guard/hdsky/resume", "", true).Code, "没触发")
	assert.Equal(t, http.StatusBadRequest, e.do(http.MethodPost, "/api/ratio-guard/hdsky/resume", `{"x":1}`, true).Code)

	// 没有请求体：默认恢复种子
	at2 := time.Now().UTC()
	require.NoError(t, db.Model(&models.RatioGuardState{}).Where("site = ?", "hdsky").Updates(map[string]any{"state": models.RatioGuardTripped, "tripped_at": at2}).Error)
	require.NoError(t, e.g.Load(context.Background()))
	w = e.do(http.MethodPost, "/api/ratio-guard/hdsky/resume", "", true)
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &res))
	assert.True(t, res.ResumeTorrents)
}

// 单站开关：写进站点设置；站点不存在回 404；请求体不对回 400。
func TestRatioGuardAPI_SiteDisabled(t *testing.T) {
	e := newRatioGuardWeb(t)
	w := e.do(http.MethodPut, "/api/ratio-guard/hdsky/disabled", `{"disabled":true}`, true)
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	var row models.SiteSetting
	require.NoError(t, global.GlobalDB.DB.Where("name = ?", "hdsky").First(&row).Error)
	assert.True(t, row.RatioGuardDisabled)
	assert.Equal(t, http.StatusBadRequest, e.do(http.MethodPut, "/api/ratio-guard/hdsky/disabled", `{}`, true).Code)
	assert.Equal(t, http.StatusNotFound, e.do(http.MethodPut, "/api/ratio-guard/nope/disabled", `{"disabled":true}`, true).Code)
}

// 配置网关：ratio_guard 资源（App API /config、MCP、AI 助手改配置都经它）改一项、别的不变，接口的校验照样生效；
// 站点资源能单站关掉保护；全局设置资源不露出保护的几列。
func TestConfigRatioGuardResource(t *testing.T) {
	e := newConfigEnv(t)
	ctx := context.Background()
	_, err := e.srv.ConfigApply(ctx, "global", ConfigChange{Op: "set", Values: map[string]any{"download_dir": t.TempDir()}})
	require.NoError(t, err)

	res := configRoundTrip(t, e.srv, "ratio_guard", ConfigChange{Op: "set", Values: map[string]any{"interval_min": 30}})
	assert.Equal(t, json.Number("30"), res.Item["interval_min"])
	res = configRoundTrip(t, e.srv, "ratio_guard", ConfigChange{Op: "set", Values: map[string]any{"ratio_drop_pct": 20}})
	assert.Equal(t, json.Number("30"), res.Item["interval_min"], "没提到的字段不变")
	assert.Equal(t, true, res.Item["enabled"])
	got, err := e.srv.store.RatioGuardSettings()
	require.NoError(t, err)
	assert.Equal(t, 30, got.IntervalMin)
	assert.InDelta(t, 20.0, got.RatioDropPct, 1e-9)
	_, err = e.srv.ConfigApply(ctx, "ratio_guard", ConfigChange{Op: "set", Values: map[string]any{"window_hours": 100}})
	assert.Equal(t, http.StatusBadRequest, configStatus(err), "接口的校验照样生效")

	glob, err := e.srv.ConfigRead(ctx, "global", "")
	require.NoError(t, err)
	assert.NotContains(t, glob.Item, "ratio_guard_enabled", "保护的设置在自己的资源里")

	require.NoError(t, global.GlobalDB.DB.Create(&models.SiteSetting{Name: "hdsky", AuthMethod: "cookie", Enabled: true, CookieEncrypted: "x", IsBuiltin: true}).Error)
	_, err = e.srv.ConfigApply(ctx, "sites", ConfigChange{Op: "update", ID: "hdsky", Values: map[string]any{"ratio_guard_disabled": true}})
	require.NoError(t, err)
	var row models.SiteSetting
	require.NoError(t, global.GlobalDB.DB.Where("name = ?", "hdsky").First(&row).Error)
	assert.True(t, row.RatioGuardDisabled)
	sites, err := e.srv.ConfigRead(ctx, "sites", "hdsky")
	require.NoError(t, err)
	assert.Equal(t, true, sites.Items[0]["ratio_guard_disabled"])
}
