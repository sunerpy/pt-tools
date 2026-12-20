package wecomaibot

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"sync"
	"time"

	"github.com/gorilla/websocket"
)

/*
 * 长连接的帧（「智能机器人长连接」文档，/document/path/101463，2026-10-10 版）：
 *   - 开发者发出的：{"cmd": …, "headers": {"req_id": …}, "body": {…}}，心跳没有 body；
 *   - 企业微信推来的回调：同样的形状，cmd 是 aibot_msg_callback 或 aibot_event_callback；
 *   - 企业微信的回执：{"headers": {"req_id": …}, "errcode": 0, "errmsg": "ok"}，没有 cmd，按 req_id 对上请求。
 *
 * 回执没有 cmd、按 req_id 对应，以及订阅与心跳的 req_id 用「命令名_毫秒时间_随机串」，与官方 Node.js SDK
 * （github.com/WecomTeam/aibot-node-sdk 的 src/ws.ts、src/utils.ts）一致。
 */

const (
	cmdSubscribe     = "aibot_subscribe"
	cmdPing          = "ping"
	cmdMsgCallback   = "aibot_msg_callback"
	cmdEventCallback = "aibot_event_callback"
	cmdRespondMsg    = "aibot_respond_msg"
	cmdSendMsg       = "aibot_send_msg"
	// cmdRespondWelcome 是回复欢迎语：只用于进入会话事件，收到事件以后 5 秒内（文档「回复欢迎语」）
	cmdRespondWelcome = "aibot_respond_welcome_msg"

	// eventDisconnected 是旧连接被新连接顶替时收到的事件（同一个机器人只能有一条长连接）。
	eventDisconnected = "disconnected_event"
	// eventEnterChat 是进入会话事件：用户当天首次进入机器人的单聊会话。
	eventEnterChat = "enter_chat"
)

const (
	// readLimit 是一帧的上限：回调都是几 KiB 的 JSON，上传素材的回执也不大。
	readLimit = 1 << 20
	// writeTimeout 是写一帧的时限。
	writeTimeout = 10 * time.Second
	// closeGrace 是关闭时等对方回 close 帧的时间。
	closeGrace = time.Second
)

var (
	errLinkClosed = errors.New("长连接已断开")
	errAckTimeout = errors.New("等企业微信的回执超时")
	// errKicked 表示这个机器人在别处建了新的长连接，企业微信断开了这一条（disconnected_event）。
	errKicked = errors.New("这个机器人在别处建立了新的长连接，企业微信断开了 pt-tools 的这一条")
)

type frameHeaders struct {
	ReqID string `json:"req_id"`
}

// outFrame 是发出去的一帧。
type outFrame struct {
	Cmd     string       `json:"cmd"`
	Headers frameHeaders `json:"headers"`
	Body    any          `json:"body,omitempty"`
}

// inFrame 是收到的一帧：回调有 cmd 与 body，回执有 errcode 与 errmsg。
type inFrame struct {
	Cmd     string          `json:"cmd"`
	Headers frameHeaders    `json:"headers"`
	Body    json.RawMessage `json:"body"`
	ErrCode *int            `json:"errcode"`
	ErrMsg  string          `json:"errmsg"`
}

// ack 是一次请求的回执。
type ack struct {
	Code int
	Msg  string
}

// codeNoErrcode 表示回执里没有 errcode。
const codeNoErrcode = -1

func toAck(f inFrame) ack {
	if f.ErrCode == nil {
		return ack{Code: codeNoErrcode, Msg: "回执里没有 errcode"}
	}
	return ack{Code: *f.ErrCode, Msg: f.ErrMsg}
}

// newReqID 生成请求标识：前缀_毫秒时间_8 位随机十六进制。
func newReqID(prefix string) string {
	b := make([]byte, 4)
	_, _ = rand.Read(b)
	return prefix + "_" + strconv.FormatInt(time.Now().UnixMilli(), 10) + "_" + hex.EncodeToString(b)
}

// link 是一条已经建好的 WebSocket 连接：一个读协程、写入加锁（gorilla 的连接只允许一个并发写者），
// 请求按 req_id 等回执。同一个 req_id 的请求一条一条发（回复同一条消息的几段共用回调的 req_id）。
type link struct {
	ws      *websocket.Conn
	writeMu sync.Mutex

	mu      sync.Mutex
	pending map[string]chan inFrame
	// busy 是正在等回执的 req_id：同一个 req_id 的下一条等它结束（关闭 chan）
	busy map[string]chan struct{}

	done   chan struct{} // 读协程退出时关闭
	err    error         // 读协程为什么退出（done 关闭以前写好）
	kicked bool          // 收到了 disconnected_event（mu 保护）
	// onCallback 处理有 cmd 的帧（在读协程里调用，不能阻塞）
	onCallback func(f inFrame)
	// readTimeout 是多久没收到任何帧就当连接已死（心跳的回执也算）
	readTimeout time.Duration
}

func newLink(ws *websocket.Conn, readTimeout time.Duration, onCallback func(inFrame)) *link {
	ws.SetReadLimit(readLimit)
	return &link{
		ws:          ws,
		pending:     map[string]chan inFrame{},
		busy:        map[string]chan struct{}{},
		done:        make(chan struct{}),
		onCallback:  onCallback,
		readTimeout: readTimeout,
	}
}

// readLoop 一直读到连接出错或被关掉。
func (l *link) readLoop() {
	var err error
	defer func() {
		l.mu.Lock()
		if l.kicked {
			err = errKicked
		}
		l.mu.Unlock()
		l.err = err
		close(l.done)
	}()
	for {
		_ = l.ws.SetReadDeadline(time.Now().Add(l.readTimeout))
		typ, data, rerr := l.ws.ReadMessage()
		if rerr != nil {
			err = fmt.Errorf("%w: %v", errLinkClosed, readError(rerr))
			return
		}
		if typ != websocket.TextMessage && typ != websocket.BinaryMessage {
			continue
		}
		var f inFrame
		if json.Unmarshal(data, &f) != nil {
			continue
		}
		if f.Cmd == "" {
			l.resolve(f)
			continue
		}
		if f.Cmd == cmdEventCallback && eventType(f.Body) == eventDisconnected {
			l.mu.Lock()
			l.kicked = true
			l.mu.Unlock()
			_ = l.ws.Close()
			continue
		}
		if l.onCallback != nil {
			l.onCallback(f)
		}
	}
}

// readError 把读错误写成不带对端地址的短句（close 帧带的原因照写）。
func readError(err error) string {
	var ce *websocket.CloseError
	if errors.As(err, &ce) {
		if ce.Text != "" {
			return fmt.Sprintf("对方关闭了连接（%d %s）", ce.Code, shorten(ce.Text, 64))
		}
		return fmt.Sprintf("对方关闭了连接（%d）", ce.Code)
	}
	var ne interface{ Timeout() bool }
	if errors.As(err, &ne) && ne.Timeout() {
		return "长时间没有收到任何数据"
	}
	return "连接中断"
}

// eventType 是事件回调的 eventtype。
func eventType(body json.RawMessage) string {
	var b struct {
		Event struct {
			EventType string `json:"eventtype"`
		} `json:"event"`
	}
	_ = json.Unmarshal(body, &b)
	return b.Event.EventType
}

// resolve 把回执交给等它的请求；没人等的（心跳的回执、超时以后才到的）丢掉。
func (l *link) resolve(f inFrame) {
	l.mu.Lock()
	ch := l.pending[f.Headers.ReqID]
	delete(l.pending, f.Headers.ReqID)
	l.mu.Unlock()
	if ch != nil {
		ch <- f // 有一格缓冲，不阻塞读协程
	}
}

// write 写一帧（加锁，带写超时）。
func (l *link) write(f outFrame) error {
	data, err := json.Marshal(f)
	if err != nil {
		return err
	}
	l.writeMu.Lock()
	defer l.writeMu.Unlock()
	_ = l.ws.SetWriteDeadline(time.Now().Add(writeTimeout))
	if err := l.ws.WriteMessage(websocket.TextMessage, data); err != nil {
		return fmt.Errorf("%w: 写入失败", errLinkClosed)
	}
	return nil
}

// request 发一帧并等它的回执，最多 timeout。同一个 req_id 的请求排队：上一条有了结果才发下一条。
func (l *link) request(ctx context.Context, cmd, reqID string, body any, timeout time.Duration) (ack, error) {
	ch, release, err := l.reserve(ctx, reqID)
	if err != nil {
		return ack{}, err
	}
	defer release()
	if err := l.write(outFrame{Cmd: cmd, Headers: frameHeaders{ReqID: reqID}, Body: body}); err != nil {
		return ack{}, err
	}
	timer := time.NewTimer(timeout)
	defer timer.Stop()
	select {
	case f := <-ch:
		return toAck(f), nil
	case <-timer.C:
		return ack{}, errAckTimeout
	case <-l.done:
		return ack{}, errLinkClosed
	case <-ctx.Done():
		return ack{}, ctx.Err()
	}
}

// reserve 占住 req_id：已经有同一个 req_id 的请求在等回执时，等它结束。返回收回执的 chan 与释放函数。
func (l *link) reserve(ctx context.Context, reqID string) (chan inFrame, func(), error) {
	for {
		l.mu.Lock()
		wait, busy := l.busy[reqID]
		if !busy {
			freed := make(chan struct{})
			ch := make(chan inFrame, 1)
			l.busy[reqID] = freed
			l.pending[reqID] = ch
			l.mu.Unlock()
			return ch, func() {
				l.mu.Lock()
				delete(l.busy, reqID)
				if l.pending[reqID] == ch {
					delete(l.pending, reqID)
				}
				l.mu.Unlock()
				close(freed)
			}, nil
		}
		l.mu.Unlock()
		select {
		case <-wait:
		case <-l.done:
			return nil, nil, errLinkClosed
		case <-ctx.Done():
			return nil, nil, ctx.Err()
		}
	}
}

// ping 发一次心跳，不等回执：回执由读协程收下丢掉，它刷新的读超时就是心跳的作用。
func (l *link) ping() error {
	return l.write(outFrame{Cmd: cmdPing, Headers: frameHeaders{ReqID: newReqID(cmdPing)}})
}

// close 发 close 帧并关掉连接，等读协程退出（最多 closeGrace 加一点）。
func (l *link) close() {
	_ = l.ws.WriteControl(websocket.CloseMessage,
		websocket.FormatCloseMessage(websocket.CloseNormalClosure, ""), time.Now().Add(closeGrace))
	timer := time.NewTimer(closeGrace)
	defer timer.Stop()
	select {
	case <-l.done:
	case <-timer.C:
	}
	_ = l.ws.Close()
	<-l.done
}

// alive 报告读协程还在不在。
func (l *link) alive() bool {
	select {
	case <-l.done:
		return false
	default:
		return true
	}
}
