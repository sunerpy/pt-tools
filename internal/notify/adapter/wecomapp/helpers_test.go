package wecomapp

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
	"go.uber.org/zap/zaptest/observer"

	"github.com/sunerpy/pt-tools/models"
)

const (
	testSecret   = "test-secret-value"
	testCorpID   = "ww0123456789abcdef"
	testAgentID  = 1000002
	issuedPrefix = "tok-"
)

// fakeWeCom 是本地的假企业微信服务端 API：gettoken 与 message/send。
type fakeWeCom struct {
	srv *httptest.Server

	tokenCalls atomic.Int32
	sendCalls  atomic.Int32
	// tokenDelay 让 gettoken 慢一点（测并发换 token 只换一次）
	tokenDelay time.Duration

	mu sync.Mutex
	// issued 是发出去的 token 个数，token 是最近发出的那个
	issued int
	token  string
	// tokenErr 不为 0 时 gettoken 回这个错误码
	tokenErr int
	// sendReply 决定 message/send 回什么；为空时回 errcode 0
	sendReply func(n int, token string, body map[string]any) map[string]any
	sends     []map[string]any
	tokens    []string
}

func newFakeWeCom(t *testing.T) *fakeWeCom {
	t.Helper()
	f := &fakeWeCom{}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /cgi-bin/gettoken", func(w http.ResponseWriter, r *http.Request) {
		f.tokenCalls.Add(1)
		if f.tokenDelay > 0 {
			time.Sleep(f.tokenDelay)
		}
		f.mu.Lock()
		defer f.mu.Unlock()
		if f.tokenErr != 0 {
			writeJSON(w, map[string]any{"errcode": f.tokenErr, "errmsg": "invalid credential, secret " + r.URL.Query().Get("corpsecret")})
			return
		}
		if r.URL.Query().Get("corpsecret") != testSecret || r.URL.Query().Get("corpid") == "" {
			writeJSON(w, map[string]any{"errcode": 40001, "errmsg": "invalid credential"})
			return
		}
		f.issued++
		f.token = issuedPrefix + strings.Repeat("x", f.issued)
		writeJSON(w, map[string]any{"errcode": 0, "errmsg": "ok", "access_token": f.token, "expires_in": 7200})
	})
	mux.HandleFunc("POST /cgi-bin/message/send", func(w http.ResponseWriter, r *http.Request) {
		n := int(f.sendCalls.Add(1))
		token := r.URL.Query().Get("access_token")
		raw, _ := io.ReadAll(r.Body)
		var body map[string]any
		_ = json.Unmarshal(raw, &body)
		f.mu.Lock()
		f.sends = append(f.sends, body)
		f.tokens = append(f.tokens, token)
		reply := f.sendReply
		current := f.token
		f.mu.Unlock()
		if reply != nil {
			writeJSON(w, reply(n, token, body))
			return
		}
		if token != current {
			writeJSON(w, map[string]any{"errcode": 40014, "errmsg": "invalid access_token"})
			return
		}
		writeJSON(w, map[string]any{"errcode": 0, "errmsg": "ok", "msgid": "m1"})
	})
	f.srv = httptest.NewServer(mux)
	t.Cleanup(f.srv.Close)
	return f
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(v)
}

func (f *fakeWeCom) recorded() []map[string]any {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]map[string]any(nil), f.sends...)
}

// content 取出一次发送的文字内容（text 或 markdown）。
func content(body map[string]any) string {
	typ, _ := body["msgtype"].(string)
	switch m := body[typ].(type) {
	case map[string]string: // buildPayloads 直接返回的
		return m["content"]
	case map[string]any: // 假服务收到、JSON 解出来的
		s, _ := m["content"].(string)
		return s
	}
	return ""
}

// baseConfig 是发通知用的最小配置；extra 是要合并进去的字段（JSON 对象的内容，不带花括号）。
func baseConfig(extra string) string {
	s := `{"corp_id":"` + testCorpID + `","agent_id":1000002,"secret":"` + testSecret + `"`
	if extra != "" {
		s += "," + extra
	}
	return s + "}"
}

// newTestChannel 建一个连假服务的通道并 Init；测试结束时关掉、清空进程级的状态。
func newTestChannel(t *testing.T, f *fakeWeCom, confID uint, cfgJSON string) *Channel {
	t.Helper()
	ch := New()
	ch.base = f.srv.URL
	require.NoError(t, ch.Init(context.Background(), &models.NotificationConf{ID: confID, ChannelType: ChannelType, ConfigJSON: cfgJSON}))
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		_ = ch.Close(ctx)
	})
	return ch
}

// isolate 清空进程级的状态（token 缓存与限速），测试结束时再清一次。
func isolate(t *testing.T) {
	t.Helper()
	resetForTest()
	t.Cleanup(resetForTest)
}

// captureLogs 给通道换一个记录用的 logger。
func captureLogs(ch *Channel) *observer.ObservedLogs {
	core, logs := observer.New(zapcore.DebugLevel)
	ch.log.Store(zap.New(core).Sugar())
	return logs
}

func allLogs(logs *observer.ObservedLogs) string {
	var b strings.Builder
	for _, e := range logs.All() {
		b.WriteString(e.Message)
		b.WriteByte('\n')
	}
	return b.String()
}

// resetForTest 清空进程级的状态（token 缓存与限速），测试用。
func resetForTest() {
	tokens.reset()
	limiters.reset()
}
