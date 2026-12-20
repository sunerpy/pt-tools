package wecomaibot

import (
	"bufio"
	"context"
	"crypto/tls"
	"crypto/x509"
	"io"
	"net"
	"net/http"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/sunerpy/pt-tools/internal/notify"
)

// Init 不连网；第一次 OnInbound 才连，订阅帧带 Bot ID 与 Secret（文档「订阅请求」）。
func TestSubscribe(t *testing.T) {
	isolate(t)
	f := newFakeWeCom(t, false)
	ch := newTestChannel(t, f, 1, baseConfig(""))
	assert.True(t, ch.Healthy())
	assert.Equal(t, notify.LinkWaiting, ch.LinkState())
	time.Sleep(50 * time.Millisecond)
	assert.Zero(t, f.subscribes.Load(), "Init 不连网")

	ch.OnInbound(newRecorder().handler)
	f.waitSubscribed(t)
	waitFor(t, func() bool { return ch.LinkState() == notify.LinkConnected }, "连上")
	assert.True(t, ch.Healthy())

	f.mu.Lock()
	sub := f.frames[0]
	f.mu.Unlock()
	assert.Equal(t, cmdSubscribe, sub.Cmd)
	assert.True(t, strings.HasPrefix(sub.ReqID, cmdSubscribe+"_"), sub.ReqID)
	assert.Equal(t, map[string]any{"bot_id": testBotID, "secret": testSecret}, sub.Body)

	// 再调一次 OnInbound 不会多连一条
	ch.OnInbound(newRecorder().handler)
	time.Sleep(50 * time.Millisecond)
	assert.EqualValues(t, 1, f.subscribes.Load())
}

// 订阅被拒：标异常、错误里没有 Secret，按订阅的退避重试；改对以后（这里是假服务放行）连上。
func TestSubscribeRejected(t *testing.T) {
	isolate(t)
	f := newFakeWeCom(t, false)
	f.set(func(f *fakeWeCom) { f.subscribeCode, f.subscribeMsg = 40058, "invalid secret "+testSecret })
	ch := newTestChannel(t, f, 1, baseConfig(""))
	logs := captureLogs(ch)
	ch.OnInbound(newRecorder().handler)
	waitFor(t, func() bool { return f.subscribes.Load() >= 2 }, "重试订阅")
	assert.False(t, ch.Healthy())
	assert.Equal(t, notify.LinkWaiting, ch.LinkState())
	assert.Contains(t, ch.lastError(), "errcode=40058")
	assert.NotContains(t, ch.lastError(), testSecret)
	assert.NotContains(t, allLogs(logs), testSecret)

	err := ch.Send(context.Background(), notify.Notification{Text: "x", UserID: "zhangsan"})
	require.Error(t, err)

	f.set(func(f *fakeWeCom) { f.subscribeCode = 0 })
	f.waitSubscribed(t)
	waitFor(t, func() bool { return ch.Healthy() && ch.LinkState() == notify.LinkConnected }, "改对以后连上")
}

// 每个心跳间隔发一次 ping（文档「心跳请求」：cmd=ping，只有 req_id）。
func TestHeartbeat(t *testing.T) {
	isolate(t)
	f := newFakeWeCom(t, false)
	startChannel(t, f, 1, baseConfig(""))
	waitFor(t, func() bool { return f.pings.Load() >= 2 }, "两次心跳")
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, g := range f.frames {
		if g.Cmd == cmdPing {
			assert.True(t, strings.HasPrefix(g.ReqID, cmdPing+"_"))
			assert.Nil(t, g.Body, "心跳没有 body")
		}
	}
}

// 对方不再回任何帧（心跳也不回）时，读超时到了就当连接已死，重连。
func TestDeadConnectionReconnects(t *testing.T) {
	isolate(t)
	f := newFakeWeCom(t, false)
	ch := newTestChannel(t, f, 1, baseConfig(""))
	ch.readTimeout = 300 * time.Millisecond
	ch.OnInbound(newRecorder().handler)
	f.waitSubscribed(t)
	f.set(func(f *fakeWeCom) { f.silent = true })
	waitFor(t, func() bool { return !ch.Healthy() }, "读超时以后标异常")
	f.set(func(f *fakeWeCom) { f.silent = false })
	f.waitSubscribed(t)
	waitFor(t, func() bool { return ch.Healthy() && ch.LinkState() == notify.LinkConnected }, "重连以后恢复")
}

// 断线（对方直接断开）以后按退避重连。
func TestReconnectAfterDrop(t *testing.T) {
	isolate(t)
	f := newFakeWeCom(t, false)
	ch, _, fc := startChannel(t, f, 1, baseConfig(""))
	_ = fc.ws.Close()
	f.waitSubscribed(t)
	waitFor(t, func() bool { return ch.LinkState() == notify.LinkConnected }, "重连")
	assert.EqualValues(t, 2, f.subscribes.Load())
	_, _, kicks := f.stats()
	assert.Zero(t, kicks)
}

// 连不上（地址没有人听）时标异常、按退避重试，错误里写原因。
func TestDialFailure(t *testing.T) {
	isolate(t)
	f := newFakeWeCom(t, false)
	ch := newTestChannel(t, f, 1, baseConfig(""))
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	addr := ln.Addr().String()
	require.NoError(t, ln.Close())
	ch.wsURL = "ws://" + addr
	ch.OnInbound(newRecorder().handler)
	waitFor(t, func() bool { return !ch.Healthy() && ch.lastError() != "" }, "标异常")
	assert.Contains(t, ch.lastError(), "连接企业微信失败")
	_, err = chats.remember(testBotID, "zhangsan", false, time.Now())
	require.NoError(t, err)
	err = ch.Send(context.Background(), notify.Notification{Text: "x", UserID: "zhangsan"})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "长连接没有连上")
}

// 被踢（别处用同一个机器人建了新连接）：标异常、不自动重连。
func TestKickedNoReconnect(t *testing.T) {
	isolate(t)
	f := newFakeWeCom(t, false)
	ch, _, fc := startChannel(t, f, 1, baseConfig(""))
	logs := captureLogs(ch)
	require.NoError(t, fc.send(map[string]any{
		"cmd": cmdEventCallback, "headers": map[string]string{"req_id": "e1"},
		"body": map[string]any{"msgid": "m", "aibotid": testBotID, "msgtype": "event", "event": map[string]string{"eventtype": eventDisconnected}},
	}))
	waitFor(t, func() bool { return ch.state.Load() == stateKicked }, "被踢")
	assert.False(t, ch.Healthy())
	assert.Equal(t, notify.LinkWaiting, ch.LinkState())
	assert.Contains(t, ch.lastError(), "别处")
	time.Sleep(300 * time.Millisecond)
	assert.EqualValues(t, 1, f.subscribes.Load(), "被踢以后不重连")
	assert.Contains(t, allLogs(logs), "不自动重连")
}

// 热重载：旧实例还没关掉时新实例就 OnInbound，新实例等旧连接关掉才连。假服务看到的订阅连接任何时候都只有一条，
// 也没有踢过谁。
func TestHotReloadNeverTwoConnections(t *testing.T) {
	isolate(t)
	f := newFakeWeCom(t, false)
	for round := 0; round < 5; round++ {
		old, _, _ := startChannel(t, f, 1, baseConfig(""))
		before := f.subscribes.Load()
		next := newTestChannel(t, f, 1, baseConfig(""))
		next.OnInbound(newRecorder().handler)
		time.Sleep(50 * time.Millisecond)
		assert.Equal(t, notify.LinkConnected, old.LinkState())
		assert.Equal(t, before, f.subscribes.Load(), "旧的还连着时新的不连")
		assert.True(t, next.Healthy(), "等上一个实例不算异常")
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		require.NoError(t, old.Close(ctx))
		cancel()
		f.waitSubscribed(t)
		waitFor(t, func() bool { return next.LinkState() == notify.LinkConnected }, "新实例接手")
		ctx, cancel = context.WithTimeout(context.Background(), 3*time.Second)
		require.NoError(t, next.Close(ctx))
		cancel()
	}
	_, peakSubscribed, kicks := f.stats()
	assert.Equal(t, 1, peakSubscribed, "同时订阅着的连接最多一条")
	assert.Zero(t, kicks, "没有踢过旧连接")
}

// 两个通道用同一个机器人：第二个不连、标异常；第一个停下以后第二个接手。
func TestSameBotTwoChannels(t *testing.T) {
	isolate(t)
	f := newFakeWeCom(t, false)
	first, _, _ := startChannel(t, f, 1, baseConfig(""))
	second := newTestChannel(t, f, 2, baseConfig(""))
	second.OnInbound(newRecorder().handler)
	waitFor(t, func() bool { return second.conflict.Load() }, "第二个标冲突")
	assert.False(t, second.Healthy())
	assert.Contains(t, second.lastError(), "#1")
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	require.NoError(t, first.Close(ctx))
	f.waitSubscribed(t)
	waitFor(t, func() bool { return second.Healthy() && second.LinkState() == notify.LinkConnected }, "第二个接手")
	_, peak, kicks := f.stats()
	assert.Equal(t, 1, peak)
	assert.Zero(t, kicks)
}

// Close 干净退出：监督协程、读协程、提示协程都结束，协程数回到开始以前；关闭发 close 帧，假服务看到连接断开。
func TestCloseNoGoroutineLeak(t *testing.T) {
	isolate(t)
	f := newFakeWeCom(t, false)
	runtime.GC()
	base := runtime.NumGoroutine()
	for i := 0; i < 3; i++ {
		ch, rec, fc := startChannel(t, f, uint(10+i), baseConfig(`"admin_users":["zhangsan"]`))
		require.NoError(t, fc.send(textCallback("r"+string(rune('a'+i)), "m"+string(rune('a'+i)), "zhangsan", "", "/help")))
		rec.wait(t)
		require.NoError(t, fc.send(textCallback("rx"+string(rune('a'+i)), "mx"+string(rune('a'+i)), "stranger"+string(rune('a'+i)), "", "hi")))
		f.waitFrame(t) // 名单外的提示
		start := time.Now()
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		require.NoError(t, ch.Close(ctx))
		cancel()
		assert.Less(t, time.Since(start), 2*time.Second)
		select {
		case <-fc.closed:
		case <-time.After(3 * time.Second):
			t.Fatal("关闭以后假服务上的连接还开着")
		}
		assert.False(t, ch.Healthy())
		assert.Nil(t, bots.owner(testBotID), "关掉以后释放登记")
	}
	// 测试自己的假服务每条连接的协程在连接断开时退出；允许 httptest 留下的几个空闲协程
	n := settleGoroutines(base, 4)
	assert.LessOrEqual(t, n, base+4, "Close 以后协程没有退出：开始 %d，现在 %d", base, n)
}

// Close 不卡：ctx 到期就返回。
func TestCloseBeforeStartAndTwice(t *testing.T) {
	isolate(t)
	f := newFakeWeCom(t, false)
	ch := newTestChannel(t, f, 1, baseConfig(""))
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	require.NoError(t, ch.Close(ctx))
	require.NoError(t, ch.Close(ctx))
	ch.OnInbound(newRecorder().handler)
	time.Sleep(50 * time.Millisecond)
	assert.Zero(t, f.subscribes.Load(), "关掉以后不再连")
	assert.Error(t, ch.Send(ctx, notify.Notification{Text: "x"}))
}

// 经 HTTP 代理连 wss：代理收到的是 CONNECT 到企业微信（这里是假服务）的请求。
func TestProxyWSS(t *testing.T) {
	isolate(t)
	f := newFakeWeCom(t, true)
	var connects atomic.Int32
	var target atomic.Value
	proxy := newConnectProxy(t, func(host string) {
		connects.Add(1)
		target.Store(host)
	})
	ch := newTestChannel(t, f, 1, baseConfig(`"proxy_url":"http://user:pw@`+proxy+`"`))
	pool := x509.NewCertPool()
	pool.AddCert(f.srv.Certificate())
	ch.dialTLS = &tlsSettings{config: &tls.Config{RootCAs: pool, MinVersion: tls.VersionTLS12}}
	ch.wsURL = "wss://" + strings.TrimPrefix(f.srv.URL, "https://")
	ch.OnInbound(newRecorder().handler)
	f.waitSubscribed(t)
	waitFor(t, func() bool { return ch.LinkState() == notify.LinkConnected }, "经代理连上")
	assert.EqualValues(t, 1, connects.Load())
	assert.Equal(t, strings.TrimPrefix(f.srv.URL, "https://"), target.Load())
}

// newConnectProxy 起一个只认 CONNECT 的 HTTP 代理，返回地址。
func newConnectProxy(t *testing.T, onConnect func(host string)) string {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	var wg sync.WaitGroup
	t.Cleanup(func() {
		_ = ln.Close()
		wg.Wait()
	})
	wg.Add(1)
	go func() {
		defer wg.Done()
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			wg.Add(1)
			go func() {
				defer wg.Done()
				defer c.Close()
				req, err := http.ReadRequest(bufio.NewReader(c))
				if err != nil || req.Method != http.MethodConnect {
					return
				}
				onConnect(req.Host)
				up, err := net.Dial("tcp", req.Host)
				if err != nil {
					_, _ = io.WriteString(c, "HTTP/1.1 502 Bad Gateway\r\n\r\n")
					return
				}
				defer up.Close()
				_, _ = io.WriteString(c, "HTTP/1.1 200 Connection Established\r\n\r\n")
				done := make(chan struct{}, 2)
				go func() { _, _ = io.Copy(up, c); done <- struct{}{} }()
				go func() { _, _ = io.Copy(c, up); done <- struct{}{} }()
				<-done
			}()
		}
	}()
	return ln.Addr().String()
}
