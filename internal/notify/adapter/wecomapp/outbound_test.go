package wecomapp

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/time/rate"

	"github.com/sunerpy/pt-tools/internal/notify"
	"github.com/sunerpy/pt-tools/models"
)

func TestSend_TextToDefaultRecipients(t *testing.T) {
	isolate(t)
	f := newFakeWeCom(t)
	ch := newTestChannel(t, f, 1, baseConfig(`"to_user":"zhangsan|lisi","to_party":"2","to_tag":"7"`))
	assert.True(t, ch.Healthy())

	ev := notify.NewEvent(notify.EventTest, time.Now(), map[string]any{"channel": "x"})
	require.NoError(t, ch.Send(context.Background(), notify.Notification{
		Event: ev, Title: "标题", Text: `正文 <a href="http://evil">点我</a> [x](http://evil)`, Link: "https://example.com/t/1",
	}))
	sends := f.recorded()
	require.Len(t, sends, 1)
	body := sends[0]
	assert.Equal(t, "text", body["msgtype"])
	assert.EqualValues(t, testAgentID, body["agentid"])
	assert.Equal(t, "zhangsan|lisi", body["touser"])
	assert.Equal(t, "2", body["toparty"])
	assert.Equal(t, "7", body["totag"])
	c := content(body)
	assert.Equal(t, "标题\n正文 ＜a href=\"http://evil\">点我</a> [x］(http://evil)\nhttps://example.com/t/1", c)
	_, dedupe := body["enable_duplicate_check"]
	assert.False(t, dedupe, "测试消息不开重复消息检查：连点两次测试，第二条会被企业微信丢掉")
}

func TestSend_RecipientOrderAndDedupe(t *testing.T) {
	isolate(t)
	f := newFakeWeCom(t)
	ch := newTestChannel(t, f, 1, baseConfig(`"to_user":"def","to_party":"2"`))
	ev := notify.NewEvent(notify.EventReportDaily, time.Now(), nil)

	require.NoError(t, ch.Send(context.Background(), notify.Notification{Event: ev, Text: "a", UserID: "u1", Targets: map[string]string{"chat_id": "c1"}}))
	require.NoError(t, ch.Send(context.Background(), notify.Notification{Event: ev, Text: "b", UserID: "u1"}))
	require.NoError(t, ch.Send(context.Background(), notify.Notification{Event: ev, Text: "c"}))
	sends := f.recorded()
	require.Len(t, sends, 3)
	assert.Equal(t, "c1", sends[0]["touser"])
	assert.Nil(t, sends[0]["toparty"], "指定了成员时不再发给默认部门")
	assert.Equal(t, "u1", sends[1]["touser"])
	assert.Equal(t, "def", sends[2]["touser"])
	assert.Equal(t, "2", sends[2]["toparty"])
	// 业务通知开重复消息检查，间隔盖住 outbox 的重试
	assert.EqualValues(t, 1, sends[0]["enable_duplicate_check"])
	assert.EqualValues(t, dedupeInterval, sends[0]["duplicate_check_interval"])

	// ChatOps 的回复（没有事件）不开
	require.NoError(t, ch.Send(context.Background(), notify.Notification{Text: "reply", UserID: "u1", Targets: map[string]string{"chat_id": "u1", "message_type": "private"}}))
	_, dedupe := f.recorded()[3]["enable_duplicate_check"]
	assert.False(t, dedupe)
}

func TestSend_NoRecipientOrBadTarget(t *testing.T) {
	isolate(t)
	f := newFakeWeCom(t)
	ch := newTestChannel(t, f, 1, baseConfig(""))
	err := ch.Send(context.Background(), notify.Notification{Text: "x"})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "没有收件人")
	assert.Error(t, ch.Send(context.Background(), notify.Notification{Text: "x", Targets: map[string]string{"chat_id": "a<b>"}}))
	assert.Zero(t, f.sendCalls.Load())
}

func TestSend_TokenCachedAcrossInstancesAndSingleflight(t *testing.T) {
	isolate(t)
	f := newFakeWeCom(t)
	f.tokenDelay = 50 * time.Millisecond
	cfg := baseConfig(`"to_user":"u"`)
	a := newTestChannel(t, f, 1, cfg)
	b := newTestChannel(t, f, 2, cfg)

	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		ch := a
		if i%2 == 1 {
			ch = b
		}
		wg.Go(func() {
			assert.NoError(t, ch.Send(context.Background(), notify.Notification{Text: "x", UserID: "u" + string(rune('a'+i))}))
		})
	}
	wg.Wait()
	assert.EqualValues(t, 1, f.tokenCalls.Load(), "同一个应用同时只换一次 token，两个实例共用缓存")

	// 热重载：新实例照样用缓存里的 token
	c := newTestChannel(t, f, 3, cfg)
	require.NoError(t, c.Send(context.Background(), notify.Notification{Text: "y"}))
	assert.EqualValues(t, 1, f.tokenCalls.Load())

	// Secret 换了：按新的指纹另换一个
	f.mu.Lock()
	f.tokenErr = 0
	f.mu.Unlock()
	other := New()
	other.base = f.srv.URL
	require.NoError(t, other.Init(context.Background(), &models.NotificationConf{ID: 4, ConfigJSON: `{"corp_id":"` + testCorpID + `","agent_id":1000002,"secret":"another","to_user":"u"}`}))
	assert.Error(t, other.Send(context.Background(), notify.Notification{Text: "z"}))
	assert.EqualValues(t, 2, f.tokenCalls.Load())
}

func TestTokenCache_RefreshesBeforeExpiry(t *testing.T) {
	isolate(t)
	f := newFakeWeCom(t)
	ch := newTestChannel(t, f, 1, baseConfig(`"to_user":"u"`))
	now := time.Unix(1_700_000_000, 0)
	var mu sync.Mutex
	tokens.setClock(func() time.Time { mu.Lock(); defer mu.Unlock(); return now })
	advance := func(d time.Duration) { mu.Lock(); now = now.Add(d); mu.Unlock() }

	require.NoError(t, ch.Send(context.Background(), notify.Notification{Text: "1"}))
	advance(6800 * time.Second)
	require.NoError(t, ch.Send(context.Background(), notify.Notification{Text: "2"}))
	assert.EqualValues(t, 1, f.tokenCalls.Load(), "离过期还早，用缓存")
	advance(200 * time.Second) // 7000 秒：过了「到期前 5 分钟」
	require.NoError(t, ch.Send(context.Background(), notify.Notification{Text: "3"}))
	assert.EqualValues(t, 2, f.tokenCalls.Load(), "到期前 5 分钟换新")
}

func TestSend_TokenRejectedRetriesOnce(t *testing.T) {
	isolate(t)
	f := newFakeWeCom(t)
	ch := newTestChannel(t, f, 1, baseConfig(`"to_user":"u"`))
	// 第一次回 42001（企业微信提前让 token 失效了）：作废缓存、重换、再发一次
	f.sendReply = func(n int, _ string, _ map[string]any) map[string]any {
		if n == 1 {
			return map[string]any{"errcode": 42001, "errmsg": "access_token expired"}
		}
		return map[string]any{"errcode": 0, "errmsg": "ok"}
	}
	require.NoError(t, ch.Send(context.Background(), notify.Notification{Text: "x"}))
	assert.EqualValues(t, 2, f.tokenCalls.Load())
	assert.EqualValues(t, 2, f.sendCalls.Load())
	assert.NotEqual(t, f.tokens[0], f.tokens[1])

	// 一直说 token 无效：只重试一次，不会一直换
	f.sendReply = func(int, string, map[string]any) map[string]any {
		return map[string]any{"errcode": 40014, "errmsg": "invalid access_token"}
	}
	err := ch.Send(context.Background(), notify.Notification{Text: "y"})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "errcode=40014")
	assert.EqualValues(t, 3, f.tokenCalls.Load())
	assert.EqualValues(t, 4, f.sendCalls.Load())
}

func TestSend_ErrorHintsWithoutSecrets(t *testing.T) {
	isolate(t)
	f := newFakeWeCom(t)
	ch := newTestChannel(t, f, 1, baseConfig(`"to_user":"u"`))
	f.sendReply = func(_ int, token string, _ map[string]any) map[string]any {
		return map[string]any{"errcode": 60020, "errmsg": "not allow to access from your ip, hint: [1734567890], from ip: 203.0.113.7, token " + token + ", more info at https://open.work.weixin.qq.com/devtool/query?e=60020"}
	}
	err := ch.Send(context.Background(), notify.Notification{Text: "x"})
	require.Error(t, err)
	msg := err.Error()
	assert.Contains(t, msg, "errcode=60020")
	assert.Contains(t, msg, "企业可信IP")
	assert.Contains(t, msg, "203.0.113.7")
	assert.NotContains(t, msg, issuedPrefix, "错误里不带 access_token")
	assert.NotContains(t, msg, "more info at")

	f.sendReply = func(int, string, map[string]any) map[string]any {
		return map[string]any{"errcode": 81013, "errmsg": "user & party & tag all invalid"}
	}
	err = ch.Send(context.Background(), notify.Notification{Text: "x"})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "可见范围")

	// 部分收件人无效：照常算成功
	f.sendReply = func(int, string, map[string]any) map[string]any {
		return map[string]any{"errcode": 0, "errmsg": "ok", "invaliduser": "nobody"}
	}
	logs := captureLogs(ch)
	require.NoError(t, ch.Send(context.Background(), notify.Notification{Text: "x"}))
	assert.Contains(t, allLogs(logs), "invaliduser=nobody")
}

func TestSend_TokenErrorIsCachedBriefly(t *testing.T) {
	isolate(t)
	f := newFakeWeCom(t)
	f.tokenErr = 40001
	ch := newTestChannel(t, f, 1, baseConfig(`"to_user":"u"`))
	err := ch.Send(context.Background(), notify.Notification{Text: "x"})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "获取 access_token 失败")
	assert.Contains(t, err.Error(), "Secret 不对")
	assert.NotContains(t, err.Error(), testSecret, "错误信息里回显的 Secret 要打码")
	// 30 秒里不再去换：Secret 错的时候反复去换会让企业微信把 IP 禁用一小时
	assert.Error(t, ch.Send(context.Background(), notify.Notification{Text: "x"}))
	assert.EqualValues(t, 1, f.tokenCalls.Load())
	assert.Zero(t, f.sendCalls.Load())
}

func TestSend_TransportErrorsHaveNoURL(t *testing.T) {
	isolate(t)
	f := newFakeWeCom(t)
	ch := newTestChannel(t, f, 1, baseConfig(`"to_user":"u"`))
	require.NoError(t, ch.Send(context.Background(), notify.Notification{Text: "ok"}))

	// HTTP 500：只报状态码
	f.sendReply = nil
	broken := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/cgi-bin/gettoken") {
			writeJSON(w, map[string]any{"errcode": 0, "access_token": "tok-secret-500", "expires_in": 7200})
			return
		}
		http.Error(w, "boom tok-secret-500", http.StatusInternalServerError)
	}))
	defer broken.Close()
	b := New()
	b.base = broken.URL
	require.NoError(t, b.Init(context.Background(), &models.NotificationConf{ID: 9, ConfigJSON: baseConfig(`"to_user":"u"`)}))
	err := b.Send(context.Background(), notify.Notification{Text: "x"})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "HTTP 500")
	assert.NotContains(t, err.Error(), "tok-secret-500")

	// 连不上：错误里没有地址（地址里有 corpsecret 与 access_token）
	broken.Close()
	tokens.reset()
	err = b.Send(context.Background(), notify.Notification{Text: "x"})
	require.Error(t, err)
	assert.NotContains(t, err.Error(), testSecret)
	assert.NotContains(t, err.Error(), "corpsecret")
	assert.NotContains(t, err.Error(), "access_token=")
}

func TestSend_ProxyURL(t *testing.T) {
	isolate(t)
	f := newFakeWeCom(t)
	target, _ := url.Parse(f.srv.URL)
	var proxied atomic.Int32
	// 一个最简单的正向代理：收到绝对地址的请求，转给假企业微信
	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		proxied.Add(1)
		req, _ := http.NewRequestWithContext(r.Context(), r.Method, "http://"+target.Host+r.URL.RequestURI(), r.Body)
		req.Header = r.Header.Clone()
		resp, err := http.DefaultTransport.RoundTrip(req)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadGateway)
			return
		}
		defer resp.Body.Close()
		w.WriteHeader(resp.StatusCode)
		_, _ = io.Copy(w, resp.Body)
	}))
	defer proxy.Close()
	ch := newTestChannel(t, f, 1, baseConfig(`"to_user":"u","proxy_url":"`+proxy.URL+`"`))
	require.NoError(t, ch.Send(context.Background(), notify.Notification{Text: "x"}))
	assert.EqualValues(t, 2, proxied.Load(), "换 token 与发消息都经通道的代理")
}

func TestSend_SplitsLongText(t *testing.T) {
	isolate(t)
	f := newFakeWeCom(t)
	ch := newTestChannel(t, f, 1, baseConfig(`"to_user":"u"`))
	var lines []string
	for i := 0; i < 120; i++ {
		lines = append(lines, strings.Repeat("种子标题", 5)+string(rune('A'+i%26)))
	}
	text := strings.Join(lines, "\n")
	require.Greater(t, len(text), 3*maxContentBytes)
	require.NoError(t, ch.Send(context.Background(), notify.Notification{Text: text}))
	sends := f.recorded()
	require.Greater(t, len(sends), 3)
	var joined []string
	for _, s := range sends {
		c := content(s)
		assert.LessOrEqual(t, len(c), maxContentBytes)
		assert.True(t, utf8.ValidString(c))
		assert.False(t, strings.HasSuffix(c, "\n"))
		joined = append(joined, c)
	}
	assert.Equal(t, text, strings.Join(joined, "\n"), "在换行处切，拼回来和原文一样")
}

func TestSplitBytes(t *testing.T) {
	assert.Equal(t, []string{"abc"}, splitBytes("abc", 10, 3))
	// 没有换行：按字节切，不切坏汉字
	parts := splitBytes(strings.Repeat("汉", 10), 7, 10)
	for _, p := range parts {
		assert.True(t, utf8.ValidString(p))
		assert.LessOrEqual(t, len(p), 7)
	}
	assert.Equal(t, strings.Repeat("汉", 10), strings.Join(parts, ""))
	// 超过段数：最后一段截断并注明
	parts = splitBytes(strings.Repeat("a", 200), 40, 3)
	require.Len(t, parts, 3)
	assert.True(t, strings.HasSuffix(parts[2], truncatedNote))
	assert.LessOrEqual(t, len(parts[2]), 40)
}

// 不是合法 UTF-8 的文字（站点页面没转对编码的种子标题）：不卡住，每段都是合法 UTF-8 且不超过上限。
// 以前一长串续字节找不到字符边界，切点一直是 0，循环不前进。
func TestSplitBytes_InvalidUTF8(t *testing.T) {
	done := make(chan []string, 1)
	go func() { done <- splitBytes(strings.Repeat("\x80", 3*maxContentBytes), maxContentBytes, maxSegments) }()
	var parts []string
	select {
	case parts = <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("splitBytes 卡住了")
	}
	require.NotEmpty(t, parts)
	for _, p := range parts {
		assert.True(t, utf8.ValidString(p))
		assert.LessOrEqual(t, len(p), maxContentBytes)
	}
}

func TestBuildPayloads_MarkdownAndTextCard(t *testing.T) {
	n := notify.Notification{Title: "<b>新种</b> [x](http://evil)", Text: "大小 1 GB\n<a href=x>点</a> & 更多", Link: "https://pt.example/details.php?id=1"}

	md := buildPayloads(n, MsgMarkdown)
	require.Len(t, md, 1)
	c := content(md[0])
	assert.Equal(t, "markdown", md[0]["msgtype"])
	assert.True(t, strings.HasPrefix(c, "**<b>新种</b> [x］(http://evil)**\n"))
	assert.Contains(t, c, "＜a href=x>")
	assert.True(t, strings.HasSuffix(c, "[查看详情](https://pt.example/details.php?id=1)"))

	card := buildPayloads(n, MsgTextCard)
	require.Len(t, card, 1)
	tc := card[0][MsgTextCard].(map[string]string)
	assert.Equal(t, "＜b＞新种＜/b＞ [x](http://evil)", tc["title"])
	assert.Equal(t, "大小 1 GB<br>&lt;a href=x&gt;点&lt;/a&gt; &amp; 更多", tc["description"])
	assert.Equal(t, "https://pt.example/details.php?id=1", tc["url"])

	// 没有链接（或不是 http(s) 链接）的通知照文本发
	for _, link := range []string{"", "javascript:alert(1)", "https://a.example/x y"} {
		p := buildPayloads(notify.Notification{Title: "t", Text: "b", Link: link}, MsgTextCard)
		require.Len(t, p, 1)
		assert.Equal(t, "text", p[0]["msgtype"], link)
	}
	// 描述超过 512 个字符时截断
	long := buildPayloads(notify.Notification{Title: "t", Text: strings.Repeat("<", 400), Link: "https://a.example"}, MsgTextCard)
	desc := long[0][MsgTextCard].(map[string]string)["description"]
	assert.LessOrEqual(t, utf8.RuneCountInString(desc), cardDescRunes)
	assert.True(t, strings.HasSuffix(desc, "…"))

	assert.Empty(t, buildPayloads(notify.Notification{}, MsgText))
}

func TestSend_RateLimitedPerRecipient(t *testing.T) {
	isolate(t)
	f := newFakeWeCom(t)
	ch := newTestChannel(t, f, 1, baseConfig(""))
	for i := 0; i < sendBurst; i++ {
		require.NoError(t, ch.Send(context.Background(), notify.Notification{Text: "x", UserID: "same"}))
	}
	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()
	err := ch.Send(ctx, notify.Notification{Text: "x", UserID: "same"})
	require.Error(t, err, "同一个成员的配额用完以后要等，不能直接发（超出的企业微信会悄悄丢掉）")
	assert.Contains(t, err.Error(), "发送配额")
	// 别的成员不受影响
	require.NoError(t, ch.Send(context.Background(), notify.Notification{Text: "x", UserID: "other"}))
}

// 企业微信的上限是「每个成员每分钟 30 条」：同一个成员出现在两次不同的收件人列表里，也只有他自己的那一份配额。
// 一次发给几个成员时每个人的桶都要有令牌才发，等不到时谁的令牌都不扣。
func TestSend_RateLimitedPerMemberAcrossLists(t *testing.T) {
	isolate(t)
	f := newFakeWeCom(t)
	ch := newTestChannel(t, f, 1, baseConfig(""))
	short := func() context.Context {
		ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
		t.Cleanup(cancel)
		return ctx
	}
	for range sendBurst {
		require.NoError(t, ch.Send(context.Background(), notify.Notification{Text: "x", UserID: "a|b"}))
	}
	err := ch.Send(short(), notify.Notification{Text: "x", UserID: "A|c"})
	require.Error(t, err, "a 的配额已经用完：换一组收件人也不能再发给他")
	assert.Contains(t, err.Error(), "发送配额")
	assert.Error(t, ch.Send(short(), notify.Notification{Text: "x", Targets: map[string]string{"chat_id": "b"}}), "单发给 b 也一样")
	calls := f.sendCalls.Load()
	// 上面那次没发出去，c 的令牌没有被扣：c 照样能连发 sendBurst 条
	for range sendBurst {
		require.NoError(t, ch.Send(short(), notify.Notification{Text: "x", UserID: "c"}))
	}
	assert.Equal(t, calls+sendBurst, f.sendCalls.Load())
}

// 部门、标签与 @all 不知道里面有哪些成员，按整组一个桶；和单发给成员的桶互不影响。
func TestSend_RateLimitedPerGroup(t *testing.T) {
	isolate(t)
	f := newFakeWeCom(t)
	ch := newTestChannel(t, f, 1, baseConfig(`"to_party":"2","to_tag":"5"`))
	for range sendBurst {
		require.NoError(t, ch.Send(context.Background(), notify.Notification{Text: "x"}))
	}
	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()
	err := ch.Send(ctx, notify.Notification{Text: "x"})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "发送配额")
	require.NoError(t, ch.Send(context.Background(), notify.Notification{Text: "x", UserID: "a"}))
	require.NoError(t, ch.Send(context.Background(), notify.Notification{Text: "x", UserID: "@all"}), "@all 是另一组")
}

func TestRecipientLimitKeys(t *testing.T) {
	const scope = "s"
	assert.Equal(t, []string{"s\x00u:a", "s\x00u:b"}, recipients{user: "a|B|b"}.limitKeys(scope), "成员按小写去重")
	assert.Equal(t, []string{"s\x00g:@all\x00\x00"}, recipients{user: "@all"}.limitKeys(scope))
	assert.Equal(t, []string{"s\x00u:a", "s\x00g:\x002\x00"}, recipients{user: "a", party: "2"}.limitKeys(scope))
	assert.Equal(t, []string{"s\x00g:\x00\x007"}, recipients{tag: "7"}.limitKeys(scope))
}

// 令牌桶表快满时先去掉攒满了令牌的桶（和新建的一样），用过的留着：整表重来会让刚用完配额的成员又能连发。
func TestLimiterSet_MakeRoomKeepsUsedBuckets(t *testing.T) {
	isolate(t)
	require.Zero(t, limiters.take([]string{"used"}))
	limiters.mu.Lock()
	for i := range maxLimiters - 1 {
		limiters.m[strconv.Itoa(i)] = rate.NewLimiter(rate.Limit(float64(sendPerMinute)/60), sendBurst)
	}
	limiters.mu.Unlock()
	require.Zero(t, limiters.take([]string{"new"}))
	limiters.mu.Lock()
	_, kept := limiters.m["used"]
	n := len(limiters.m)
	limiters.mu.Unlock()
	assert.True(t, kept)
	assert.Equal(t, 2, n)
}

func TestSend_LifecycleChecks(t *testing.T) {
	isolate(t)
	f := newFakeWeCom(t)
	assert.Error(t, New().Send(context.Background(), notify.Notification{Text: "x"}), "没有初始化")
	assert.False(t, New().Healthy())
	ch := newTestChannel(t, f, 1, baseConfig(`"to_user":"u"`))
	assert.True(t, ch.Healthy())
	assert.Equal(t, ChannelType, ch.Type())
	assert.True(t, ch.SupportsInbound())
	require.NoError(t, ch.Close(context.Background()))
	assert.False(t, ch.Healthy())
	assert.Error(t, ch.Send(context.Background(), notify.Notification{Text: "x"}))
	assert.NoError(t, ch.Close(context.Background()), "Close 可以重复调用")
	assert.Error(t, New().Init(context.Background(), nil))
}
