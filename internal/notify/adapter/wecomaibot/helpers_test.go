package wecomaibot

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
	"go.uber.org/zap/zaptest/observer"

	"github.com/sunerpy/pt-tools/internal/notify"
	"github.com/sunerpy/pt-tools/models"
)

const (
	testBotID  = "aibBOT0123456789"
	testSecret = "test-secret-value-0123"
)

// gotFrame 是假服务收到的一帧。
type gotFrame struct {
	conn  *fakeConn
	Cmd   string
	ReqID string
	Body  map[string]any
}

// fakeConn 是假服务上的一条连接。
type fakeConn struct {
	ws         *websocket.Conn
	writeMu    sync.Mutex
	subscribed atomic.Bool
	// gone：连接已经结束（收到 close 帧或读出错），不再算作开着、订阅着
	gone   atomic.Bool
	closed chan struct{}
}

func (fc *fakeConn) send(v any) error {
	fc.writeMu.Lock()
	defer fc.writeMu.Unlock()
	return fc.ws.WriteJSON(v)
}

// fakeWeCom 是本地的假企业微信长连接服务：订阅、心跳、回执、推回调，并且像企业微信一样
// 新连接订阅成功时踢掉同一个机器人的旧连接（先推 disconnected_event 再断开）。
type fakeWeCom struct {
	t   *testing.T
	srv *httptest.Server

	mu    sync.Mutex
	conns []*fakeConn
	// open 是此刻开着的连接数，peakOpen 是同时开着的最多的时候
	open, peakOpen int
	// subscribedNow 是此刻订阅成功、还开着的连接数，peakSubscribed 是最多的时候
	subscribedNow, peakSubscribed int
	kicks                         int
	frames                        []gotFrame
	// subscribeCode 不为 0 时订阅回这个错误码
	subscribeCode int
	subscribeMsg  string
	// ack 决定回复与推送回什么；为空时回 0
	ack func(f gotFrame) (int, string)
	// silent 为 true 时什么都不回（心跳也不回）
	silent bool
	// holdSubscribe 不为空时，订阅的回执等它关闭以后才发（模拟建连、订阅还没完成）
	holdSubscribe chan struct{}

	subscribes atomic.Int32
	pings      atomic.Int32
	// subscribedCh 每有一条连接订阅成功就收到它
	subscribedCh chan *fakeConn
	// framesCh 每收到一帧回复或推送就收到它
	framesCh chan gotFrame
}

func newFakeWeCom(t *testing.T, tlsServer bool) *fakeWeCom {
	t.Helper()
	f := &fakeWeCom{t: t, subscribedCh: make(chan *fakeConn, 64), framesCh: make(chan gotFrame, 256)}
	up := websocket.Upgrader{CheckOrigin: func(*http.Request) bool { return true }}
	h := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ws, err := up.Upgrade(w, r, nil)
		if err != nil {
			return
		}
		fc := &fakeConn{ws: ws, closed: make(chan struct{})}
		f.mu.Lock()
		f.conns = append(f.conns, fc)
		f.open++
		f.peakOpen = max(f.peakOpen, f.open)
		f.mu.Unlock()
		// 像真的服务端一样：收到 close 帧时这条连接就结束了，回 close 帧以前先记下
		ws.SetCloseHandler(func(code int, _ string) error {
			f.markGone(fc)
			fc.writeMu.Lock()
			defer fc.writeMu.Unlock()
			_ = ws.WriteControl(websocket.CloseMessage, websocket.FormatCloseMessage(code, ""), time.Now().Add(time.Second))
			return nil
		})
		defer func() {
			_ = ws.Close()
			f.markGone(fc)
			close(fc.closed)
		}()
		for {
			_, data, err := ws.ReadMessage()
			if err != nil {
				return
			}
			var in struct {
				Cmd     string            `json:"cmd"`
				Headers map[string]string `json:"headers"`
				Body    map[string]any    `json:"body"`
			}
			if json.Unmarshal(data, &in) != nil {
				continue
			}
			g := gotFrame{conn: fc, Cmd: in.Cmd, ReqID: in.Headers["req_id"], Body: in.Body}
			f.mu.Lock()
			f.frames = append(f.frames, g)
			silent := f.silent
			f.mu.Unlock()
			if silent {
				continue
			}
			switch in.Cmd {
			case cmdSubscribe:
				f.subscribes.Add(1)
				f.onSubscribe(fc, g)
			case cmdPing:
				f.pings.Add(1)
				_ = fc.send(map[string]any{"headers": map[string]string{"req_id": g.ReqID}, "errcode": 0, "errmsg": "ok"})
			default:
				code, msg := 0, "ok"
				f.mu.Lock()
				ackFn := f.ack
				f.mu.Unlock()
				if ackFn != nil {
					code, msg = ackFn(g)
				}
				_ = fc.send(map[string]any{"headers": map[string]string{"req_id": g.ReqID}, "errcode": code, "errmsg": msg})
				f.framesCh <- g
			}
		}
	})
	if tlsServer {
		f.srv = httptest.NewTLSServer(h)
	} else {
		f.srv = httptest.NewServer(h)
	}
	t.Cleanup(f.srv.Close)
	return f
}

// markGone 记下连接结束（只记一次）。
func (f *fakeWeCom) markGone(fc *fakeConn) {
	if !fc.gone.CompareAndSwap(false, true) {
		return
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.open--
	if fc.subscribed.Load() {
		f.subscribedNow--
	}
}

func (f *fakeWeCom) onSubscribe(fc *fakeConn, g gotFrame) {
	f.mu.Lock()
	hold := f.holdSubscribe
	f.mu.Unlock()
	if hold != nil {
		<-hold
	}
	f.mu.Lock()
	code, msg := f.subscribeCode, f.subscribeMsg
	if code == 0 && (g.Body["bot_id"] != testBotID || g.Body["secret"] != testSecret) {
		code, msg = 40001, "invalid bot_id or secret"
	}
	var old []*fakeConn
	if code == 0 {
		for _, c := range f.conns {
			if c != fc && c.subscribed.Load() && !c.gone.Load() {
				old = append(old, c)
			}
		}
		fc.subscribed.Store(true)
		f.subscribedNow++
		f.peakSubscribed = max(f.peakSubscribed, f.subscribedNow)
		f.kicks += len(old)
	}
	f.mu.Unlock()
	_ = fc.send(map[string]any{"headers": map[string]string{"req_id": g.ReqID}, "errcode": code, "errmsg": msg})
	for _, c := range old {
		_ = c.send(map[string]any{
			"cmd": cmdEventCallback, "headers": map[string]string{"req_id": "evt"},
			"body": map[string]any{"msgid": "kick", "aibotid": testBotID, "msgtype": "event", "event": map[string]string{"eventtype": eventDisconnected}},
		})
		_ = c.ws.Close()
	}
	if code == 0 {
		f.subscribedCh <- fc
	}
}

func (f *fakeWeCom) url() string { return "ws" + strings.TrimPrefix(f.srv.URL, "http") }

// waitSubscribed 等下一条订阅成功的连接。
func (f *fakeWeCom) waitSubscribed(t *testing.T) *fakeConn {
	t.Helper()
	select {
	case fc := <-f.subscribedCh:
		return fc
	case <-time.After(5 * time.Second):
		t.Fatal("等不到订阅成功的连接")
		return nil
	}
}

// waitFrame 等下一帧回复或推送。
func (f *fakeWeCom) waitFrame(t *testing.T) gotFrame {
	t.Helper()
	select {
	case g := <-f.framesCh:
		return g
	case <-time.After(5 * time.Second):
		t.Fatal("等不到回复或推送")
		return gotFrame{}
	}
}

// noFrame 断言 d 之内没有回复或推送。
func (f *fakeWeCom) noFrame(t *testing.T, d time.Duration) {
	t.Helper()
	select {
	case g := <-f.framesCh:
		t.Fatalf("不该发出 %s: %v", g.Cmd, g.Body)
	case <-time.After(d):
	}
}

func (f *fakeWeCom) stats() (peakOpen, peakSubscribed, kicks int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.peakOpen, f.peakSubscribed, f.kicks
}

func (f *fakeWeCom) set(fn func(f *fakeWeCom)) {
	f.mu.Lock()
	defer f.mu.Unlock()
	fn(f)
}

// textCallback 是一条文本消息回调（文档「消息推送格式」的形状）。chatID 为空时是单聊。
func textCallback(reqID, msgID, user, chatID, content string) map[string]any {
	body := map[string]any{
		"msgid": msgID, "aibotid": testBotID, "chattype": "single",
		"from": map[string]string{"userid": user}, "msgtype": "text",
		"text": map[string]string{"content": content},
	}
	if chatID != "" {
		body["chattype"] = "group"
		body["chatid"] = chatID
	}
	return map[string]any{"cmd": cmdMsgCallback, "headers": map[string]string{"req_id": reqID}, "body": body}
}

// streamContent 取出回复帧里流式消息的内容。
func streamContent(t *testing.T, g gotFrame) (string, bool) {
	t.Helper()
	require.Equal(t, "stream", g.Body["msgtype"])
	s, _ := g.Body["stream"].(map[string]any)
	content, _ := s["content"].(string)
	finish, _ := s["finish"].(bool)
	id, _ := s["id"].(string)
	require.NotEmpty(t, id, "流式消息要有 id")
	return content, finish
}

// markdownContent 取出推送帧里的 markdown 内容。
func markdownContent(g gotFrame) string {
	m, _ := g.Body["markdown"].(map[string]any)
	s, _ := m["content"].(string)
	return s
}

// baseConfig 是最小配置；extra 是要合并进去的字段（JSON 对象的内容，不带花括号）。
func baseConfig(extra string) string {
	s := `{"bot_id":"` + testBotID + `","secret":"` + testSecret + `"`
	if extra != "" {
		s += "," + extra
	}
	return s + "}"
}

// inboundRecorder 记下交给 ChatOps 的消息。
type inboundRecorder struct {
	mu   sync.Mutex
	msgs []notify.InboundMessage
	ch   chan notify.InboundMessage
	// block 不为空时处理函数等它关闭（或 ctx 取消）再返回
	block chan struct{}
}

func newRecorder() *inboundRecorder {
	return &inboundRecorder{ch: make(chan notify.InboundMessage, 64)}
}

func (r *inboundRecorder) handler(ctx context.Context, m notify.InboundMessage) error {
	r.mu.Lock()
	r.msgs = append(r.msgs, m)
	block := r.block
	r.mu.Unlock()
	r.ch <- m
	if block != nil {
		select {
		case <-block:
		case <-ctx.Done():
		}
	}
	return nil
}

func (r *inboundRecorder) wait(t *testing.T) notify.InboundMessage {
	t.Helper()
	select {
	case m := <-r.ch:
		return m
	case <-time.After(5 * time.Second):
		t.Fatal("等不到交给 ChatOps 的消息")
		return notify.InboundMessage{}
	}
}

func (r *inboundRecorder) none(t *testing.T, d time.Duration) {
	t.Helper()
	select {
	case m := <-r.ch:
		t.Fatalf("不该交给 ChatOps: %+v", m)
	case <-time.After(d):
	}
}

// newTestChannel 建一个连假服务的通道并 Init（不连）；时长都调小。测试结束时关掉。
func newTestChannel(t *testing.T, f *fakeWeCom, confID uint, cfgJSON string) *Channel {
	t.Helper()
	ch := New()
	ch.wsURL = f.url()
	ch.heartbeat = 200 * time.Millisecond
	ch.ackTimeout = 2 * time.Second
	ch.handshakeTimeout = 2 * time.Second
	ch.backoffBase = 20 * time.Millisecond
	ch.backoffMax = 100 * time.Millisecond
	ch.subscribeWait = 50 * time.Millisecond
	ch.subscribeWaitMax = 100 * time.Millisecond
	ch.claimRetry = time.Second
	require.NoError(t, ch.Init(context.Background(), &models.NotificationConf{ID: confID, ChannelType: ChannelType, ConfigJSON: cfgJSON}))
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		_ = ch.Close(ctx)
	})
	return ch
}

// startChannel 建通道、接上记录器并等它订阅成功。
func startChannel(t *testing.T, f *fakeWeCom, confID uint, cfgJSON string) (*Channel, *inboundRecorder, *fakeConn) {
	t.Helper()
	ch := newTestChannel(t, f, confID, cfgJSON)
	rec := newRecorder()
	ch.OnInbound(rec.handler)
	fc := f.waitSubscribed(t)
	waitFor(t, func() bool { return ch.LinkState() == notify.LinkConnected }, "连上")
	return ch, rec, fc
}

// isolate 清空进程级的状态，测试结束时再清一次。
func isolate(t *testing.T) {
	t.Helper()
	resetForTest()
	SetChatStore(nil)
	t.Cleanup(func() {
		resetForTest()
		SetChatStore(nil)
	})
}

func waitFor(t *testing.T, cond func() bool, what string) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for !cond() {
		if time.Now().After(deadline) {
			t.Fatalf("等不到：%s", what)
		}
		time.Sleep(5 * time.Millisecond)
	}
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

// settleGoroutines 等协程数回到 base（加上 slack）以内，返回最后看到的数。
func settleGoroutines(base, slack int) int {
	deadline := time.Now().Add(5 * time.Second)
	n := runtime.NumGoroutine()
	for n > base+slack && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
		n = runtime.NumGoroutine()
	}
	return n
}

// memStore 是内存里的 ChatStore。
type memStore struct {
	mu    sync.Mutex
	m     map[string]string
	saves atomic.Int32
}

func (s *memStore) LoadChats(key string) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.m[key], nil
}

func (s *memStore) SaveChats(key, value string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.m == nil {
		s.m = map[string]string{}
	}
	s.m[key] = value
	s.saves.Add(1)
	return nil
}
