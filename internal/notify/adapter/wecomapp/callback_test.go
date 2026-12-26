package wecomapp

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/sunerpy/pt-tools/internal/notify"
	"github.com/sunerpy/pt-tools/models"
)

// sampleNow 是官方示例的 timestamp 之后 10 秒：用官方的请求原样测试。
var sampleNow = time.Unix(1409659813+10, 0)

// receiverConfig 是用官方示例参数（企业 ID、Token、EncodingAESKey、AgentId 218）打开接收消息的配置。
func receiverConfig(extra string) string {
	s := `{"corp_id":"` + sampleCorpID + `","agent_id":218,"secret":"` + testSecret + `",` +
		`"receive_enabled":true,"token":"` + sampleToken + `","encoding_aes_key":"` + sampleAESKey + `",` +
		`"callback_key":"` + testCallbackKey + `","admin_users":["mycreate"]`
	if extra != "" {
		s += "," + extra
	}
	return s + "}"
}

// recorder 是假的 MessageChain.Process：记下收到的消息。
type recorder struct {
	mu   sync.Mutex
	msgs []notify.InboundMessage
	got  chan notify.InboundMessage
	// block 不为空时，处理每条消息都等它关闭（或 ctx 取消）
	block chan struct{}
}

func newRecorder() *recorder { return &recorder{got: make(chan notify.InboundMessage, 256)} }

func (r *recorder) handle(ctx context.Context, m notify.InboundMessage) error {
	r.mu.Lock()
	r.msgs = append(r.msgs, m)
	block := r.block
	r.mu.Unlock()
	r.got <- m
	if block != nil {
		select {
		case <-block:
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	return nil
}

func (r *recorder) count() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return len(r.msgs)
}

// wait 等下一条消息（最多 2 秒）。
func (r *recorder) wait(t *testing.T) notify.InboundMessage {
	t.Helper()
	select {
	case m := <-r.got:
		return m
	case <-time.After(2 * time.Second):
		t.Fatal("等不到交给 MessageChain 的消息")
		return notify.InboundMessage{}
	}
}

// none 确认 d 之内没有消息交给 MessageChain。
func (r *recorder) none(t *testing.T, d time.Duration) {
	t.Helper()
	select {
	case m := <-r.got:
		t.Fatalf("不该交给 MessageChain：%+v", m)
	case <-time.After(d):
	}
}

// newReceiver 建一个打开了接收消息、登记了回调的通道。
func newReceiver(t *testing.T, f *fakeWeCom, confID uint, cfgJSON string, rec *recorder) *Channel {
	t.Helper()
	ch := New()
	ch.base = f.srv.URL
	ch.now = func() time.Time { return sampleNow }
	require.NoError(t, ch.Init(context.Background(), &models.NotificationConf{ID: confID, ChannelType: ChannelType, ConfigJSON: cfgJSON}))
	ch.OnInbound(rec.handle)
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		_ = ch.Close(ctx)
	})
	return ch
}

var ipSeq atomic.Int32

// call 发一个回调请求；每次用不同的来源 IP，免得撞上按 IP 的限流。
func call(method, key string, query url.Values, body string) *httptest.ResponseRecorder {
	target := CallbackPrefix + key
	if query != nil {
		target += "?" + query.Encode()
	}
	r := httptest.NewRequest(method, target, strings.NewReader(body))
	w := httptest.NewRecorder()
	n := ipSeq.Add(1)
	ServeCallback(w, r, key, fmt.Sprintf("198.51.%d.%d", n/250%250, n%250))
	return w
}

// samplePost 是「加解密方案说明」举例里的那个 POST 请求。
func samplePost() (url.Values, string) {
	q := url.Values{"msg_signature": {sampleSignature}, "timestamp": {sampleTimestamp}, "nonce": {sampleNonce}}
	body := "<xml><ToUserName><![CDATA[" + sampleCorpID + "]]></ToUserName><Encrypt><![CDATA[" + sampleEncrypt +
		"]]></Encrypt><AgentID><![CDATA[218]]></AgentID></xml>"
	return q, body
}

// signedPost 加密一条消息 XML 并签名，返回请求参数与请求体。
func signedPost(t *testing.T, crypt *msgCrypt, msgXML, ts, nonce string) (url.Values, string) {
	t.Helper()
	enc := encryptForTest(t, crypt.key, msgXML, crypt.receiveID, nil)
	q := url.Values{"msg_signature": {crypt.signature(ts, nonce, enc)}, "timestamp": {ts}, "nonce": {nonce}}
	return q, "<xml><ToUserName><![CDATA[" + crypt.receiveID + "]]></ToUserName><Encrypt><![CDATA[" + enc + "]]></Encrypt></xml>"
}

func textXML(from, content, msgID string, created int64) string {
	return fmt.Sprintf("<xml><ToUserName><![CDATA[%s]]></ToUserName><FromUserName><![CDATA[%s]]></FromUserName>"+
		"<CreateTime>%d</CreateTime><MsgType><![CDATA[text]]></MsgType><Content><![CDATA[%s]]></Content>"+
		"<MsgId>%s</MsgId><AgentID>218</AgentID></xml>", sampleCorpID, from, created, content, msgID)
}

func TestCallback_VerifyURL(t *testing.T) {
	isolate(t)
	f := newFakeWeCom(t)
	rec := newRecorder()
	ch := newReceiver(t, f, 1, receiverConfig(""), rec)
	logs := captureLogs(ch)

	echo := encryptForTest(t, ch.crypt.key, "8741356214523", sampleCorpID, nil)
	q := url.Values{"msg_signature": {ch.crypt.signature(sampleTimestamp, sampleNonce, echo)}, "timestamp": {sampleTimestamp}, "nonce": {sampleNonce}, "echostr": {echo}}
	w := call(http.MethodGet, testCallbackKey, q, "")
	require.Equal(t, http.StatusOK, w.Code)
	assert.Equal(t, "8741356214523", w.Body.String(), "原样回明文：不加引号、不带换行")

	// 企业微信没有转义 + 时，查询参数里的 + 会被解成空格：换回来照样能验证
	plus, plain := "", ""
	for i := 0; plus == ""; i++ {
		plain = strconv.Itoa(1000 + i)
		if e := encryptForTest(t, ch.crypt.key, plain, sampleCorpID, nil); strings.Contains(e, "+") {
			plus = e
		}
	}
	raw := "msg_signature=" + ch.crypt.signature(sampleTimestamp, sampleNonce, plus) + "&timestamp=" + sampleTimestamp +
		"&nonce=" + sampleNonce + "&echostr=" + plus
	r := httptest.NewRequest(http.MethodGet, CallbackPrefix+testCallbackKey+"?"+raw, nil)
	w = httptest.NewRecorder()
	ServeCallback(w, r, testCallbackKey, "192.0.2.1")
	assert.Equal(t, http.StatusOK, w.Code)
	assert.Equal(t, plain, w.Body.String())

	// 签名不对
	q.Set("msg_signature", strings.Repeat("a", 40))
	w = call(http.MethodGet, testCallbackKey, q, "")
	assert.Equal(t, http.StatusForbidden, w.Code)
	assert.NotContains(t, w.Body.String(), "签名", "拒绝时不写原因")

	text := allLogs(logs)
	assert.NotContains(t, text, echo, "日志里不写 echostr")
	assert.NotContains(t, text, "8741356214523")
	assert.NotContains(t, text, testCallbackKey, "日志里不写回调随机段")
	assert.Zero(t, rec.count())
}

func TestCallback_OfficialSampleMessage(t *testing.T) {
	isolate(t)
	f := newFakeWeCom(t)
	rec := newRecorder()
	ch := newReceiver(t, f, 7, receiverConfig(""), rec)
	logs := captureLogs(ch)

	q, body := samplePost()
	w := call(http.MethodPost, testCallbackKey, q, body)
	require.Equal(t, http.StatusOK, w.Code)
	assert.Empty(t, w.Body.String(), "收下以后马上回空串")

	m := rec.wait(t)
	assert.Equal(t, notify.InboundMessage{
		ChannelType: ChannelType, SourceConfID: 7, ChannelUserID: "mycreate", Username: "mycreate",
		ChatID: "mycreate", MessageType: "private", Text: "hello",
	}, m)

	// 同一条（企业微信的重发，或者有人重放）：回 200，不再处理
	w = call(http.MethodPost, testCallbackKey, q, body)
	assert.Equal(t, http.StatusOK, w.Code)
	rec.none(t, 100*time.Millisecond)
	assert.Equal(t, 1, rec.count())

	text := allLogs(logs)
	assert.Contains(t, text, "收到消息 user=mycreate")
	assert.NotContains(t, text, "hello", "日志里不写消息内容")
	assert.NotContains(t, text, sampleToken)
	assert.NotContains(t, text, sampleAESKey)
}

func TestCallback_Rejections(t *testing.T) {
	isolate(t)
	f := newFakeWeCom(t)
	rec := newRecorder()
	ch := newReceiver(t, f, 1, receiverConfig(""), rec)
	good := func() (url.Values, string) { return samplePost() }

	type tc struct {
		name   string
		method string
		key    string
		build  func() (url.Values, string)
		now    time.Time
		want   int
	}
	otherCrypt := &msgCrypt{token: sampleToken, key: ch.crypt.key, receiveID: "wwothercorp"}
	ts := strconv.FormatInt(sampleNow.Unix(), 10)
	cases := []tc{
		{name: "签名不对", method: http.MethodPost, key: testCallbackKey, want: http.StatusForbidden, build: func() (url.Values, string) {
			q, b := good()
			q.Set("msg_signature", strings.Repeat("0", 40))
			return q, b
		}},
		{
			name: "timestamp 超过 5 分钟", method: http.MethodPost, key: testCallbackKey, want: http.StatusForbidden, build: good,
			now: time.Unix(1409659813, 0).Add(maxSkew + time.Second),
		},
		{
			name: "timestamp 是将来的", method: http.MethodPost, key: testCallbackKey, want: http.StatusForbidden, build: good,
			now: time.Unix(1409659813, 0).Add(-maxSkew - time.Second),
		},
		{name: "缺少参数", method: http.MethodPost, key: testCallbackKey, want: http.StatusForbidden, build: func() (url.Values, string) {
			q, b := good()
			q.Del("nonce")
			return q, b
		}},
		{name: "请求体超过 64 KiB", method: http.MethodPost, key: testCallbackKey, want: http.StatusForbidden, build: func() (url.Values, string) {
			q, b := good()
			return q, b + strings.Repeat(" ", maxBody)
		}},
		{name: "请求体不是 XML", method: http.MethodPost, key: testCallbackKey, want: http.StatusForbidden, build: func() (url.Values, string) {
			q, _ := good()
			return q, `{"Encrypt":"` + sampleEncrypt + `"}`
		}},
		{name: "receiveid 不是本企业", method: http.MethodPost, key: testCallbackKey, want: http.StatusForbidden, build: func() (url.Values, string) {
			return signedPost(t, otherCrypt, textXML("mycreate", "/help", "1", sampleNow.Unix()), ts, "n1")
		}},
		{name: "PKCS#7 填充不对", method: http.MethodPost, key: testCallbackKey, want: http.StatusForbidden, build: func() (url.Values, string) {
			enc := encryptForTest(t, ch.crypt.key, textXML("mycreate", "/help", "2", sampleNow.Unix()), sampleCorpID, func(n int) []byte { return make([]byte, n) })
			q := url.Values{"msg_signature": {ch.crypt.signature(ts, "n2", enc)}, "timestamp": {ts}, "nonce": {"n2"}}
			return q, "<xml><Encrypt><![CDATA[" + enc + "]]></Encrypt></xml>"
		}},
		{name: "AgentId 对不上", method: http.MethodPost, key: testCallbackKey, want: http.StatusForbidden, build: func() (url.Values, string) {
			x := strings.Replace(textXML("mycreate", "/help", "3", sampleNow.Unix()), "<AgentID>218</AgentID>", "<AgentID>219</AgentID>", 1)
			return signedPost(t, ch.crypt, x, ts, "n3")
		}},
		{name: "未知的随机段", method: http.MethodPost, key: strings.Repeat("Z", 43), want: http.StatusNotFound, build: good},
		{name: "空的随机段", method: http.MethodPost, key: "", want: http.StatusNotFound, build: good},
		{name: "别的请求方法", method: http.MethodPut, key: testCallbackKey, want: http.StatusNotFound, build: good},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			now := sampleNow
			if !c.now.IsZero() {
				now = c.now
			}
			ch.now = func() time.Time { return now }
			q, b := c.build()
			w := call(c.method, c.key, q, b)
			assert.Equal(t, c.want, w.Code)
			assert.NotContains(t, w.Body.String(), "不对", "拒绝时不写原因")
		})
	}
	ch.now = func() time.Time { return sampleNow }
	rec.none(t, 100*time.Millisecond)
}

func TestCallback_NotFoundUnlessReceiving(t *testing.T) {
	isolate(t)
	f := newFakeWeCom(t)
	q, body := samplePost()

	// 只 Init、没 OnInbound（保存前的检查、outbox 的回退）：不收消息
	idle := New()
	idle.base = f.srv.URL
	require.NoError(t, idle.Init(context.Background(), &models.NotificationConf{ID: 1, ConfigJSON: receiverConfig("")}))
	assert.Equal(t, http.StatusNotFound, call(http.MethodPost, testCallbackKey, q, body).Code)

	// OnInbound 了，但没开接收消息：没有回调地址
	rec := newRecorder()
	off := New()
	off.base = f.srv.URL
	require.NoError(t, off.Init(context.Background(), &models.NotificationConf{ID: 2, ConfigJSON: baseConfig("")}))
	off.OnInbound(rec.handle)
	assert.Equal(t, http.StatusNotFound, call(http.MethodPost, testCallbackKey, q, body).Code)

	// 打开了接收消息：认；关掉（停用通道、热重载）以后一律 404
	ch := newReceiver(t, f, 3, receiverConfig(""), rec)
	assert.Equal(t, http.StatusForbidden, call(http.MethodPost, testCallbackKey, url.Values{}, body).Code)
	require.NoError(t, ch.Close(context.Background()))
	assert.Equal(t, http.StatusNotFound, call(http.MethodPost, testCallbackKey, q, body).Code)
	rec.none(t, 50*time.Millisecond)
}

func TestCallback_OnlyTextFromPermittedUsers(t *testing.T) {
	isolate(t)
	f := newFakeWeCom(t)
	rec := newRecorder()
	ch := newReceiver(t, f, 1, receiverConfig(""), rec)
	ts := strconv.FormatInt(sampleNow.Unix(), 10)

	// 事件与图片忽略
	event := "<xml><ToUserName><![CDATA[" + sampleCorpID + "]]></ToUserName><FromUserName><![CDATA[mycreate]]></FromUserName>" +
		"<CreateTime>" + ts + "</CreateTime><MsgType><![CDATA[event]]></MsgType><Event><![CDATA[enter_agent]]></Event><AgentID>218</AgentID></xml>"
	q, b := signedPost(t, ch.crypt, event, ts, "e1")
	assert.Equal(t, http.StatusOK, call(http.MethodPost, testCallbackKey, q, b).Code)
	image := strings.Replace(textXML("mycreate", "", "11", sampleNow.Unix()), "[text]", "[image]", 1)
	q, b = signedPost(t, ch.crypt, image, ts, "e2")
	assert.Equal(t, http.StatusOK, call(http.MethodPost, testCallbackKey, q, b).Code)

	// 发出超过 30 分钟的旧消息不执行
	q, b = signedPost(t, ch.crypt, textXML("mycreate", "/delete 1", "12", sampleNow.Add(-time.Hour).Unix()), ts, "e3")
	assert.Equal(t, http.StatusOK, call(http.MethodPost, testCallbackKey, q, b).Code)
	rec.none(t, 100*time.Millisecond)

	// 名单外的人：不交给 MessageChain，回一句带 UserID 的提示，10 分钟里只回一次
	for i, id := range []string{"21", "22"} {
		q, b = signedPost(t, ch.crypt, textXML("Stranger", "/help", id, sampleNow.Unix()), ts, "s"+strconv.Itoa(i))
		assert.Equal(t, http.StatusOK, call(http.MethodPost, testCallbackKey, q, b).Code)
	}
	require.Eventually(t, func() bool { return f.sendCalls.Load() == 1 }, 2*time.Second, 10*time.Millisecond)
	time.Sleep(50 * time.Millisecond) // 留时间给可能多发的第二条提示
	sends := f.recorded()
	require.Len(t, sends, 1)
	assert.Equal(t, "stranger", sends[0]["touser"])
	assert.Contains(t, content(sends[0]), "你的 UserID 是 stranger")
	assert.Zero(t, rec.count())

	// UserID 不分大小写
	q, b = signedPost(t, ch.crypt, textXML("MyCreate", "/status", "23", sampleNow.Unix()), ts, "u1")
	assert.Equal(t, http.StatusOK, call(http.MethodPost, testCallbackKey, q, b).Code)
	m := rec.wait(t)
	assert.Equal(t, "mycreate", m.ChannelUserID)
	assert.Equal(t, "/status", m.Text)
}

func TestCallback_ReplyGoesThroughMessageSend(t *testing.T) {
	isolate(t)
	f := newFakeWeCom(t)
	var ch *Channel
	done := make(chan error, 1)
	// 和 cmd 的 liveNotifyManager.Reply 一样：回复发给 ChatID，带 message_type
	handler := func(ctx context.Context, m notify.InboundMessage) error {
		err := ch.Send(ctx, notify.Notification{
			Text: "收到：" + m.Text, UserID: m.ChannelUserID,
			Targets: map[string]string{"chat_id": m.ChatID, "message_type": m.MessageType},
		})
		done <- err
		return err
	}
	ch = New()
	ch.base = f.srv.URL
	ch.now = func() time.Time { return sampleNow }
	require.NoError(t, ch.Init(context.Background(), &models.NotificationConf{ID: 1, ConfigJSON: receiverConfig("")}))
	ch.OnInbound(handler)
	defer ch.Close(context.Background())

	q, body := samplePost()
	require.Equal(t, http.StatusOK, call(http.MethodPost, testCallbackKey, q, body).Code)
	select {
	case err := <-done:
		require.NoError(t, err)
	case <-time.After(2 * time.Second):
		t.Fatal("等不到回复")
	}
	sends := f.recorded()
	require.Len(t, sends, 1)
	assert.Equal(t, "mycreate", sends[0]["touser"])
	assert.EqualValues(t, 218, sends[0]["agentid"])
	assert.Equal(t, "收到：hello", content(sends[0]))
}

func TestCallback_ConcurrentOnlyOnce(t *testing.T) {
	isolate(t)
	f := newFakeWeCom(t)
	rec := newRecorder()
	ch := newReceiver(t, f, 1, receiverConfig(`"allowed_users":["u0","u1","u2","u3","u4"]`), rec)
	ts := strconv.FormatInt(sampleNow.Unix(), 10)

	type req struct {
		q url.Values
		b string
	}
	var reqs []req
	for i := 0; i < 20; i++ {
		q, b := signedPost(t, ch.crypt, textXML("u"+strconv.Itoa(i%5), "/tasks", strconv.Itoa(1000+i), sampleNow.Unix()), ts, "c"+strconv.Itoa(i))
		reqs = append(reqs, req{q, b})
	}
	var wg sync.WaitGroup
	for round := 0; round < 3; round++ { // 每条发三遍（企业微信的重发）
		for _, r := range reqs {
			wg.Go(func() {
				w := call(http.MethodPost, testCallbackKey, r.q, r.b)
				assert.Equal(t, http.StatusOK, w.Code)
			})
		}
	}
	wg.Wait()
	seenIDs := map[string]int{}
	for i := 0; i < 20; i++ {
		m := rec.wait(t)
		seenIDs[m.ChannelUserID]++
	}
	rec.none(t, 100*time.Millisecond)
	assert.Equal(t, 20, rec.count(), "每条只处理一次")
	for u, n := range seenIDs {
		assert.Equal(t, 4, n, u)
	}
}

func TestCallback_RateLimitedPerIP(t *testing.T) {
	isolate(t)
	codes := map[int]int{}
	for i := 0; i < ipBurst+5; i++ {
		r := httptest.NewRequest(http.MethodPost, CallbackPrefix+"nope", nil)
		w := httptest.NewRecorder()
		ServeCallback(w, r, "nope", "203.0.113.9")
		codes[w.Code]++
	}
	assert.Equal(t, ipBurst, codes[http.StatusNotFound])
	assert.Equal(t, 5, codes[http.StatusTooManyRequests])
}

func TestInbox_SerialPerUserAndHandoff(t *testing.T) {
	isolate(t)
	f := newFakeWeCom(t)
	rec := newRecorder()
	rec.block = make(chan struct{})
	a := newReceiver(t, f, 5, receiverConfig(""), rec)
	ts := strconv.FormatInt(sampleNow.Unix(), 10)

	post := func(c *Channel, text, id string) {
		q, b := signedPost(t, c.crypt, textXML("mycreate", text, id, sampleNow.Unix()), ts, "h"+id)
		require.Equal(t, http.StatusOK, call(http.MethodPost, testCallbackKey, q, b).Code)
	}
	post(a, "/delete 1", "1")
	first := rec.wait(t)
	assert.Equal(t, "/delete 1", first.Text)
	// 第一条还在处理：同一个人的第二条排着队，不并行
	post(a, "确认", "2")
	rec.none(t, 100*time.Millisecond)

	// 热重载：旧实例关掉（正在处理的那条随 ctx 取消），排着的交给同一个通道重建出来的实例
	require.NoError(t, a.Close(context.Background()))
	rec2 := newRecorder()
	newReceiver(t, f, 5, receiverConfig(""), rec2)
	m := rec2.wait(t)
	assert.Equal(t, "确认", m.Text)
	assert.Equal(t, 1, rec.count())
}

// 热重载把这个人移出了名单：排着队的消息交给新实例时按新实例的名单再查一次，不在名单里就不交给 MessageChain。
// 否则管理员刚撤掉的人，排在队里的命令照样执行。
func TestInbox_HandoffRechecksAllowlist(t *testing.T) {
	isolate(t)
	f := newFakeWeCom(t)
	rec := newRecorder()
	rec.block = make(chan struct{})
	a := newReceiver(t, f, 5, receiverConfig(""), rec)
	ts := strconv.FormatInt(sampleNow.Unix(), 10)
	post := func(text, id string) {
		q, b := signedPost(t, a.crypt, textXML("mycreate", text, id, sampleNow.Unix()), ts, "h"+id)
		require.Equal(t, http.StatusOK, call(http.MethodPost, testCallbackKey, q, b).Code)
	}
	post("/status", "1")
	rec.wait(t)
	post("/delete 1", "2")
	rec.none(t, 100*time.Millisecond)

	require.NoError(t, a.Close(context.Background()))
	// 新配置的名单里没有 mycreate 了
	b := New()
	b.base = f.srv.URL
	b.now = func() time.Time { return sampleNow }
	require.NoError(t, b.Init(context.Background(), &models.NotificationConf{
		ID: 5, ChannelType: ChannelType, ConfigJSON: receiverConfig(`"admin_users":["lisi"]`),
	}))
	logs := captureLogs(b)
	rec2 := newRecorder()
	b.OnInbound(rec2.handle)
	t.Cleanup(func() { _ = b.Close(context.Background()) })

	rec2.none(t, 200*time.Millisecond)
	inbox.mu.Lock()
	left := len(inbox.queues)
	inbox.mu.Unlock()
	assert.Zero(t, left, "排着的消息已经取走，不再等别的实例")
	assert.Contains(t, allLogs(logs), "不在名单里")
	assert.Equal(t, 1, rec.count())
}

// 实例在登记了要等的协程以后马上关掉：处理槽与 Done 同时就绪，select 随机选一个。选中处理槽时也不能把消息
// 交给已经取消的实例，要接着等重建的实例。循环多次：旧代码每一轮都有一半的机会把消息交给关掉的实例。
func TestInbox_ClosedRightAfterTrackWaitsForReplacement(t *testing.T) {
	isolate(t)
	f := newFakeWeCom(t)
	ts := strconv.FormatInt(sampleNow.Unix(), 10)
	for i := range 40 {
		old := newRecorder()
		a := newReceiver(t, f, 10, receiverConfig(""), old)
		hooked := make(chan struct{})
		inbox.setAfterTrack(func(c *Channel) {
			if c != a {
				return
			}
			// Close 会等这个已经登记的协程，所以放到后台；等到生命周期取消，两个分支就都就绪了
			go func() { _ = a.Close(context.Background()) }()
			<-a.lifetime().Done()
			close(hooked)
		})
		id := strconv.Itoa(100 + i)
		q, b := signedPost(t, a.crypt, textXML("mycreate", "/m"+id, id, sampleNow.Unix()), ts, "r"+id)
		require.Equal(t, http.StatusOK, call(http.MethodPost, testCallbackKey, q, b).Code)
		select {
		case <-hooked:
		case <-time.After(2 * time.Second):
			t.Fatal("消息没有交到实例上")
		}

		next := newRecorder()
		b2 := newReceiver(t, f, 10, receiverConfig(""), next)
		m := next.wait(t)
		require.Equal(t, "/m"+id, m.Text, "第 %d 轮", i)
		require.Equal(t, 0, old.count(), "第 %d 轮：消息交给了已经关掉的实例", i)
		require.NoError(t, b2.Close(context.Background()))
	}
}

func TestInbox_DroppedWhenNoInstanceComesBack(t *testing.T) {
	isolate(t)
	inbox.setWait(100 * time.Millisecond)
	f := newFakeWeCom(t)
	rec := newRecorder()
	rec.block = make(chan struct{})
	a := newReceiver(t, f, 6, receiverConfig(""), rec)
	ts := strconv.FormatInt(sampleNow.Unix(), 10)
	for _, id := range []string{"1", "2"} {
		q, b := signedPost(t, a.crypt, textXML("mycreate", "/x"+id, id, sampleNow.Unix()), ts, "d"+id)
		require.Equal(t, http.StatusOK, call(http.MethodPost, testCallbackKey, q, b).Code)
	}
	rec.wait(t)
	require.NoError(t, a.Close(context.Background()))
	// 等不到新实例：排着的丢掉，队列清空
	require.Eventually(t, func() bool {
		inbox.mu.Lock()
		defer inbox.mu.Unlock()
		return len(inbox.queues) == 0
	}, 2*time.Second, 10*time.Millisecond)

	// 之后同一个通道换了应用（AgentId 不同）重建：不会收到旧应用的消息
	rec2 := newRecorder()
	newReceiver(t, f, 6, strings.Replace(receiverConfig(""), `"agent_id":218`, `"agent_id":219`, 1), rec2)
	rec2.none(t, 100*time.Millisecond)
	assert.Equal(t, 1, rec.count())
}

func TestInbox_QueueFullAsksForRetry(t *testing.T) {
	isolate(t)
	f := newFakeWeCom(t)
	rec := newRecorder()
	rec.block = make(chan struct{})
	release := sync.OnceFunc(func() { close(rec.block) })
	defer release()
	ch := newReceiver(t, f, 8, receiverConfig(""), rec)
	ts := strconv.FormatInt(sampleNow.Unix(), 10)
	post := func(id string) int {
		q, b := signedPost(t, ch.crypt, textXML("mycreate", "/t", id, sampleNow.Unix()), ts, "q"+id)
		return call(http.MethodPost, testCallbackKey, q, b).Code
	}
	require.Equal(t, http.StatusOK, post("0"))
	rec.wait(t) // 第一条在处理
	for i := 1; i <= userQueueSize; i++ {
		require.Equal(t, http.StatusOK, post(strconv.Itoa(i)))
	}
	// 排着的满了：回 503 让企业微信重发，去重记录不留，重发时照常收
	assert.Equal(t, http.StatusServiceUnavailable, post("99"))
	assert.False(t, seen.check(testScopeKey("99")), "没收下的不记进去重表")
	// 队列跨实例交接，测试结束前也要确认 8 条已接收的消息全部送达。
	release()
	for range userQueueSize {
		assert.Equal(t, "/t", rec.wait(t).Text)
	}
	require.Eventually(t, func() bool {
		inbox.mu.Lock()
		defer inbox.mu.Unlock()
		return len(inbox.queues) == 0
	}, 2*time.Second, time.Millisecond)
}

func testScopeKey(msgID string) string {
	return sampleCorpID + "\x00218\x00m:" + msgID
}

// 旧应用收过的消息还在等交接，新应用下同名成员的消息也到了。
// 旧队列等不到自己的实例时只能丢弃旧应用的消息。
func TestInboxAppIdentitySurvivesOtherAppTimeout(t *testing.T) {
	isolate(t)
	inbox.setWait(300 * time.Millisecond)
	f := newFakeWeCom(t)
	rec := newRecorder()
	active := newReceiver(t, f, 6, receiverConfig(""), rec)
	previous := newTestChannel(t, f, 6, strings.Replace(receiverConfig(""), `"agent_id":218`, `"agent_id":219`, 1))
	// 从通过校验、交给队列的边界进入。旧应用已没有接收实例。
	send := func(c *Channel, id string) {
		t.Helper()
		require.Equal(t, http.StatusOK, c.accept(c.cfg, message{FromUserName: "mycreate", MsgType: "text", Content: id, MsgID: id}))
	}
	send(previous, "old")
	send(active, "new-1")
	send(active, "new-2")
	require.Eventually(t, func() bool {
		inbox.mu.Lock()
		defer inbox.mu.Unlock()
		return len(inbox.queues) == 0
	}, 3*time.Second, 5*time.Millisecond)
	require.Equal(t, 2, rec.count(), "旧应用超时不应清空新应用的队列")
	assert.Equal(t, "new-1", rec.wait(t).Text)
	assert.Equal(t, "new-2", rec.wait(t).Text)
}

type revokingBody struct {
	*strings.Reader
	ch *Channel
}

func (b revokingBody) Read(p []byte) (int, error) {
	b.ch.RevokeCallback()
	return b.Reader.Read(p)
}

func TestWeComAppCallbackRevokedDuringBodyRead(t *testing.T) {
	isolate(t)
	f := newFakeWeCom(t)
	rec := newRecorder()
	old := newReceiver(t, f, 1, receiverConfig(""), rec)
	q, body := samplePost()
	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, CallbackPrefix+testCallbackKey+"?"+q.Encode(), revokingBody{strings.NewReader(body), old})
	ServeCallback(w, req, testCallbackKey, "192.0.2.17")
	require.Equal(t, http.StatusNotFound, w.Code, "读请求体时旧地址已撤销，不能入队或占用去重名额")
	old.OnInbound(rec.handle)
	require.Equal(t, http.StatusNotFound, call(http.MethodPost, testCallbackKey, q, body).Code)
	// 只有新实例能接收，原请求被拒绝后，同一条消息仍能被正确处理一次。
	newReceiver(t, f, 1, receiverConfig(""), rec)
	require.Equal(t, http.StatusOK, call(http.MethodPost, testCallbackKey, q, body).Code)
	require.NotEmpty(t, rec.wait(t).Text)
	assert.Equal(t, 1, rec.count())
}

func TestInboxRevokeAfterTrackWaitsForReplacement(t *testing.T) {
	isolate(t)
	f, old, next := newFakeWeCom(t), newRecorder(), newRecorder()
	a := newReceiver(t, f, 8, receiverConfig(""), old)
	revoked := make(chan struct{})
	inbox.setAfterTrack(func(c *Channel) {
		if c == a {
			c.RevokeCallback()
			close(revoked)
		}
	})
	q, body := samplePost()
	require.Equal(t, http.StatusOK, call(http.MethodPost, testCallbackKey, q, body).Code)
	select {
	case <-revoked:
	case <-time.After(2 * time.Second):
		t.Fatal("未等到撤销")
	}
	newReceiver(t, f, 8, receiverConfig(""), next)
	select {
	case <-old.got:
		t.Fatal("尚未开始执行的消息被已经撤销的实例接走了")
	case <-next.got:
	case <-time.After(2 * time.Second):
		t.Fatal("未交给新实例")
	}
	assert.Zero(t, old.count())
	assert.Equal(t, 1, next.count())
}

// 旧队首刚等到超时，同一身份的新实例已上线，且在清队列之前已有新消息入队。
func TestInboxTimeoutKeepsMessagesOfReconnectedInstance(t *testing.T) {
	isolate(t)
	active := newReceiver(t, newFakeWeCom(t), 7, receiverConfig(""), newRecorder())
	b := newInbox()
	key := inboxKey{conf: 7, scope: active.cfg.scope(), user: "mycreate"}
	b.queues[key] = []inboxItem{{msgID: "new"}}
	b.dropAll(key, inboxItem{msgID: "old"})
	require.Len(t, b.queues[key], 1, "不清空已经恢复接收的同一身份的队列")
	assert.Equal(t, "new", b.queues[key][0].msgID)
}
