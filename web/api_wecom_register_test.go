package web

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/sunerpy/pt-tools/global"
	"github.com/sunerpy/pt-tools/internal/notify/adapter/wecomaibot"
	"github.com/sunerpy/pt-tools/models"
)

const wecomRegisterPath = "/api/chatops/wecom-aibot/register"

func TestWeComRegisterSessionOnly(t *testing.T) {
	s := &Server{sessions: newSessionStore()}
	s.SetChatOpsDeps(&ChatOpsDeps{})
	mux := http.NewServeMux()
	s.registerChatOpsIfWired(mux)
	s.sessions.put("test-wecom-session", "admin")

	for _, route := range [][2]string{
		{http.MethodPost, wecomRegisterPath},
		{http.MethodGet, wecomRegisterPath + "/abc"},
		{http.MethodPost, wecomRegisterPath + "/abc/cancel"},
	} {
		req := httptest.NewRequest(route[0], route[1], nil)
		req.Header.Set("Authorization", "Bearer ptt_1_anything")
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, req)
		assert.Equal(t, http.StatusUnauthorized, w.Code, route[1])

		req.AddCookie(&http.Cookie{Name: "session", Value: "test-wecom-session"})
		w = httptest.NewRecorder()
		mux.ServeHTTP(w, req)
		assert.Equal(t, http.StatusServiceUnavailable, w.Code, route[1])
		assert.Equal(t, "no-store", w.Header().Get("Cache-Control"))
	}
	for _, r := range s.configResources() {
		assert.NotContains(t, r.Path, "wecom-aibot/register")
		assert.NotContains(t, r.ItemPath, "wecom-aibot/register")
	}
	for _, r := range s.appRoutes() {
		assert.NotContains(t, r.Path, "wecom-aibot/register")
	}
}

const (
	fakeWeComAuthURL = "https://work.weixin.qq.com/ai/qc/auth?s=once-only-for-user"
	fakeWeComSecret  = "wecom-secret-no-echo"
)

func TestWeComRegisterEncryptsWithoutBinding(t *testing.T) {
	e := newConfigEnv(t)
	f := newFakeFeishuRun()
	deps := e.srv.chatopsDeps
	deps.FeishuRegister = f.run
	done := make(chan struct{})
	deps.WeComRegister = func(ctx context.Context, onQR func(string, int)) (*wecomaibot.RegisteredBot, error) {
		onQR(fakeWeComAuthURL, 300)
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-done:
			return &wecomaibot.RegisteredBot{BotID: "aib_test", Secret: fakeWeComSecret}, nil
		}
	}
	e.handler = e.srv.buildHandler()
	request := func(method, path, body string, code int) map[string]any {
		t.Helper()
		w := e.do(appReq{method: method, path: path, session: true, body: body})
		require.Equal(t, code, w.Code)
		assert.Equal(t, "no-store", w.Header().Get("Cache-Control"))
		for _, hidden := range []string{fakeWeComSecret, "once-only-for-user", "aib_test"} {
			assert.NotContains(t, w.Body.String(), hidden)
		}
		var response map[string]any
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &response))
		return response
	}
	const feishuPath = "/api/chatops/feishu-app/register"
	fs := request(http.MethodPost, feishuPath, "{}", http.StatusOK)
	fc := f.next(t)
	t.Cleanup(func() {
		e.do(appReq{method: http.MethodPost, path: feishuPath + "/" + fs["id"].(string) + "/cancel", session: true})
	})

	before := time.Now()
	start := request(http.MethodPost, wecomRegisterPath, `{"name":"  我的企微  "}`, http.StatusOK)
	path := wecomRegisterPath + "/" + start["id"].(string)
	t.Cleanup(func() { e.do(appReq{method: http.MethodPost, path: path + "/cancel", session: true}) })
	assert.Equal(t, "pending", start["state"])
	assert.NotContains(t, start, "url")
	qr, err := qrSVG(fakeWeComAuthURL)
	require.NoError(t, err)
	assert.Equal(t, qr, start["qr_svg"])
	expires, err := time.Parse(time.RFC3339Nano, start["expires_at"].(string))
	require.NoError(t, err)
	assert.WithinDuration(t, before.Add(5*time.Minute), expires, 5*time.Second)

	// 两个平台同时等扫码，互不取代，编号也不能通用。
	assert.NoError(t, fc.ctx.Err())
	request(http.MethodPost, feishuPath+"/"+start["id"].(string)+"/cancel", "", http.StatusNotFound)
	request(http.MethodGet, wecomRegisterPath+"/"+fs["id"].(string), "", http.StatusNotFound)
	assert.Equal(t, "canceled", request(http.MethodPost, feishuPath+"/"+fs["id"].(string)+"/cancel", "", http.StatusOK)["state"])
	waiting := request(http.MethodGet, path, "", http.StatusOK)
	assert.Equal(t, "pending", waiting["state"])
	assert.NotContains(t, waiting, "qr_svg")

	close(done)
	var result map[string]any
	require.Eventually(t, func() bool {
		w := e.do(appReq{method: http.MethodGet, path: path, session: true})
		return json.Unmarshal(w.Body.Bytes(), &result) == nil && result["state"] == "done"
	}, 3*time.Second, 10*time.Millisecond)
	result = request(http.MethodPost, path+"/cancel", "", http.StatusOK)
	assert.Equal(t, "done", result["state"])
	assert.NotContains(t, result, "app_id")
	assert.NotContains(t, result, "qr_svg")
	assert.Contains(t, result["message"], "/help")
	assert.Contains(t, result["message"], "绑定")

	var rows []models.NotificationConf
	require.NoError(t, global.GlobalDB.DB.Find(&rows).Error)
	require.Len(t, rows, 1)
	row := rows[0]
	assert.EqualValues(t, row.ID, result["conf_id"])
	assert.True(t, row.Enabled)
	assert.Equal(t, "wecom_aibot", row.ChannelType)
	assert.Equal(t, "我的企微", row.Name)
	assert.NotContains(t, row.ConfigJSON, fakeWeComSecret)
	cfg := e.channelConfig(t, fmt.Sprint(row.ID))
	assert.Equal(t, map[string]any{"bot_id": "aib_test", "secret": fakeWeComSecret, "default_chat_id": "", "proxy_url": "", "admin_users": []any{}, "allowed_users": []any{}}, cfg)
	assert.Zero(t, deps.BindingSvc.(*stubBindingSvc).lastBindConf)
	assert.Empty(t, deps.AuditSvc.(*stubAuditSvc).recorded)
}

func TestWeComRegisterFailuresAndCancel(t *testing.T) {
	for _, tc := range []struct {
		name, state          string
		resultErr, createErr error
		calls                int32
	}{
		{"deny", "denied", wecomaibot.ErrRegisterDenied, nil, 0},
		{"expired", "expired", wecomaibot.ErrRegisterExpired, nil, 0},
		{"deadline", "expired", context.DeadlineExceeded, nil, 0},
		{"cancel", "canceled", context.Canceled, nil, 0},
		{"network", "failed", errors.New(fakeWeComAuthURL), nil, 0},
		{"save", "failed", nil, errors.New(fakeWeComSecret), 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			store := &stubNotificationSvc{createErr: tc.createErr}
			r := newWeComRegistrar(&ChatOpsDeps{
				NotificationSvc: store,
				WeComRegister: func(ctx context.Context, onQR func(string, int)) (*wecomaibot.RegisteredBot, error) {
					onQR(fakeWeComAuthURL, 300)
					if tc.resultErr == context.Canceled {
						<-ctx.Done()
						return nil, ctx.Err()
					}
					if tc.resultErr != nil {
						return nil, tc.resultErr
					}
					return &wecomaibot.RegisteredBot{BotID: "aib_test", Secret: fakeWeComSecret}, nil
				},
			})
			mux := http.NewServeMux()
			r.register(mux, func(h http.HandlerFunc) http.Handler { return h })
			call := func(method, path, body string, code int) botRegisterStatus {
				t.Helper()
				w := httptest.NewRecorder()
				mux.ServeHTTP(w, httptest.NewRequest(method, path, strings.NewReader(body)))
				require.Equal(t, code, w.Code)
				assert.NotContains(t, w.Body.String(), fakeWeComAuthURL)
				assert.NotContains(t, w.Body.String(), fakeWeComSecret)
				var status botRegisterStatus
				require.NoError(t, json.Unmarshal(w.Body.Bytes(), &status))
				return status
			}
			for _, bad := range []string{`{"secret":"x"}`, `{"name":"valid"}{}`, `{}` + strings.Repeat(" ", 4096), `{"name":"` + strings.Repeat("企", 65) + `"}`} {
				call(http.MethodPost, wecomRegisterPath, bad, http.StatusBadRequest)
			}
			start := call(http.MethodPost, wecomRegisterPath, "", http.StatusOK)
			path := wecomRegisterPath + "/" + start.ID
			if tc.name == "cancel" {
				assert.Equal(t, tc.state, call(http.MethodPost, path+"/cancel", "", http.StatusOK).State)
			}
			r.jobs.Wait()
			result := call(http.MethodGet, path, "", http.StatusOK)
			assert.Zero(t, result.ConfID)
			assert.NotEmpty(t, result.Message)
			assert.Equal(t, tc.state, result.State)
			assert.Equal(t, tc.calls, store.createCalls)
			if tc.calls > 0 {
				assert.Equal(t, "企业微信智能机器人", store.lastCreate.Name)
			}
		})
	}
}
