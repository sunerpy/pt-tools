package web

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/sunerpy/pt-tools/global"
	"github.com/sunerpy/pt-tools/internal/app"
	"github.com/sunerpy/pt-tools/internal/notify/adapter/wecomaibot"
	"github.com/sunerpy/pt-tools/models"
)

const setupURL = "/api/chatops/notifications/3/wecom-setup"

func TestWeComSetupSessionOnly(t *testing.T) {
	e := newConfigEnv(t)
	for _, method := range []string{http.MethodGet, http.MethodPost} {
		w := e.do(appReq{method: method, path: setupURL, bearer: "ptt_1_no_cookie"})
		assert.Equal(t, http.StatusUnauthorized, w.Code)
		w = e.do(appReq{method: method, path: setupURL, session: true, body: `{"ticket":"0123456789abcdef0123456789abcdef"}`})
		assert.Equal(t, http.StatusNotFound, w.Code)
		assert.Equal(t, "no-store", w.Header().Get("Cache-Control"))
	}
}

func (s *stubNotificationSvc) WeComSetup(context.Context, uint) (app.WeComSetupState, error) {
	return app.WeComSetupState{}, app.ErrConfNotFound
}

// 真实数据库与通知服务，只有长连接收到的票据由本地替身提供。
func TestWeComSetupConfirm(t *testing.T) {
	e := newConfigEnv(t)
	db := global.GlobalDB.DB
	require.NoError(t, db.AutoMigrate(&models.ChannelBinding{}))
	svc := e.srv.chatopsDeps.NotificationSvc
	row, err := svc.CreateConf(t.Context(), app.CreateConfReq{
		Name: "企微", ChannelType: "wecom_aibot", Enabled: true,
		ConfigJSON: []byte(`{"bot_id":"aibTester","secret":"no-echo-private","proxy_url":"http://foo:pass@proxy:1080","allowed_users":["other"],"default_chat_id":"chosen"}`),
	})
	require.NoError(t, err)
	candidate := wecomaibot.SetupCandidate{Code: "012301", Ticket: strings.Repeat("a", 32), ExpiresAt: time.Now().Add(time.Minute)}
	var selected int
	h := weComSetupHandler{
		svc: svc,
		list: func(id uint, raw []byte) []wecomaibot.SetupCandidate {
			assert.Equal(t, row.ID, id)
			assert.Contains(t, string(raw), "aibTester")
			return []wecomaibot.SetupCandidate{candidate}
		},
		take: func(id uint, raw []byte, ticket string) (string, bool) {
			assert.Equal(t, row.ID, id)
			assert.Contains(t, string(raw), "aibTester")
			if ticket != candidate.Ticket {
				return "", false
			}
			selected++
			return "MemberAbC", true
		},
	}
	run := func(method, body string, status int) map[string]any {
		t.Helper()
		w := httptest.NewRecorder()
		req := httptest.NewRequest(method, setupURL, strings.NewReader(body))
		req.SetPathValue("id", fmt.Sprint(row.ID))
		h.serve(w, req)
		require.Equal(t, status, w.Code)
		assert.Equal(t, "no-store", w.Header().Get("Cache-Control"))
		for _, private := range []string{"aibTester", "MemberAbC", "other", "no-echo-private", "chosen", "proxy:1080", "config_json", "bot_id", "secret"} {
			assert.NotContains(t, w.Body.String(), private)
		}
		var result map[string]any
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &result))
		return result
	}
	get := run(http.MethodGet, "", 200)
	assert.Equal(t, false, get["has_admin"])
	assert.Equal(t, true, get["has_recipient"])
	require.Len(t, get["candidates"], 1)
	assert.Equal(t, candidate.Code, get["candidates"].([]any)[0].(map[string]any)["code"])
	valid := `{"ticket":"` + candidate.Ticket + `"}`
	head := run(http.MethodHead, valid, 200)
	require.Len(t, head["candidates"], 1, "HEAD 必须与 GET 同样只读")
	require.Zero(t, selected)
	for _, bad := range []string{`{"user_id":"MemberAbC"}`, `{"ticket":"012301"}`, valid + `{}`, valid + strings.Repeat(" ", 1024), `{"ticket":"` + candidate.Ticket + `","user_id":"forged"}`} {
		run(http.MethodPost, bad, 400)
	}
	run(http.MethodPost, strings.ReplaceAll(valid, "aaa", "bbb"), 409)
	assert.Zero(t, selected)
	assert.Equal(t, "ok", run(http.MethodPost, valid, 200)["status"])
	run(http.MethodPost, valid, 409)
	assert.Equal(t, 1, selected)
	saved := run(http.MethodGet, "", 200)
	assert.Equal(t, true, saved["has_admin"])
	assert.Empty(t, saved["candidates"])
	cfg := e.channelConfig(t, fmt.Sprint(row.ID))
	assert.Equal(t, []any{"MemberAbC"}, cfg["admin_users"])
	assert.Equal(t, []any{"other"}, cfg["allowed_users"])
	assert.Equal(t, "no-echo-private", cfg["secret"])
	assert.Equal(t, "chosen", cfg["default_chat_id"])
	assert.Equal(t, "http://foo:pass@proxy:1080", cfg["proxy_url"])
	var n int64
	require.NoError(t, db.Model(&models.ChannelBinding{}).Count(&n).Error)
	assert.Zero(t, n, "未授权 ChatOps 命令")
	assert.Zero(t, e.srv.chatopsDeps.BindingSvc.(*stubBindingSvc).lastBindConf)
}

func TestWeComSetupRouting(t *testing.T) {
	e := newConfigEnv(t)
	db := global.GlobalDB.DB
	require.NoError(t, db.AutoMigrate(&models.ChannelBinding{}))
	svc := e.srv.chatopsDeps.NotificationSvc
	for _, tc := range []struct {
		typ     string
		enabled bool
		want    int
	}{
		{"wecom_aibot", true, 200},
		{"wecom_aibot", false, 200},
		{"telegram", true, 404},
	} {
		data := `{"bot_id":"aib_live","secret":"hidden-private"}`
		if tc.typ == "telegram" {
			data = `{"bot_token":"hidden-private"}`
		}
		row, err := svc.CreateConf(t.Context(), app.CreateConfReq{ChannelType: tc.typ, Name: "测试", ConfigJSON: []byte(data), Enabled: tc.enabled})
		require.NoError(t, err)
		path := fmt.Sprintf("/api/chatops/notifications/%d/wecom-setup", row.ID)
		w := e.do(appReq{method: http.MethodGet, session: true, path: path})
		require.Equal(t, tc.want, w.Code)
		assert.NotContains(t, w.Body.String(), "hidden-private")
		if tc.want == 200 {
			assert.Contains(t, w.Body.String(), `"candidates":[]`)
			assert.Contains(t, w.Body.String(), `"has_recipient":false`)
			w = e.do(appReq{method: http.MethodPost, session: true, path: path, body: `{"ticket":"0123456789abcdef0123456789abcdef"}`})
			assert.Equal(t, http.StatusConflict, w.Code)
		}
	}
	for _, r := range e.srv.configResources() {
		assert.NotContains(t, r.Path, "wecom-setup")
		assert.NotContains(t, r.ItemPath, "wecom-setup")
	}
	for _, r := range e.srv.appRoutes() {
		assert.NotContains(t, r.Path, "wecom-setup")
	}
}
