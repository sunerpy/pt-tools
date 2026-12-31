package web

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/sha1"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/sunerpy/pt-tools/internal/notify"
	"github.com/sunerpy/pt-tools/internal/notify/adapter/wecomapp"
	"github.com/sunerpy/pt-tools/models"
)

// 「加解密方案说明」举例里的 Token 与 EncodingAESKey。
const (
	wecomCorpID   = "wx5823bf96d3bd56c7"
	wecomToken    = "QDG6eK"
	wecomAESKey   = "jWmYm7qr5nMoAUwZRjGtBxmz3KA1tkAj3ykkR6q2B2C"
	wecomCallback = "Webtest-callback-key_0123456789abcdefghijkl"
)

// wecomEncrypt 照「加解密方案说明」加密：16 字节随机串 + 4 字节网络序长度 + msg + 企业 ID，PKCS#7 填充到 32 字节的倍数。
func wecomEncrypt(t *testing.T, msg string) string {
	t.Helper()
	key, err := base64.StdEncoding.DecodeString(wecomAESKey + "=")
	require.NoError(t, err)
	plain := append([]byte("0123456789abcdef"), binary.BigEndian.AppendUint32(nil, uint32(len(msg)))...)
	plain = append(plain, msg...)
	plain = append(plain, wecomCorpID...)
	n := 32 - len(plain)%32
	plain = append(plain, []byte(strings.Repeat(string(rune(n)), n))...)
	block, err := aes.NewCipher(key)
	require.NoError(t, err)
	out := make([]byte, len(plain))
	cipher.NewCBCEncrypter(block, key[:16]).CryptBlocks(out, plain)
	return base64.StdEncoding.EncodeToString(out)
}

func wecomSign(ts, nonce, enc string) string {
	parts := []string{wecomToken, ts, nonce, enc}
	sort.Strings(parts)
	sum := sha1.Sum([]byte(strings.Join(parts, "")))
	return hex.EncodeToString(sum[:])
}

// 回调地址挂在主端口上、不认会话（企业微信不会带登录 Cookie），凭随机段、签名与加密；未知的随机段回 404，不是 401，也不跳到登录页。
func TestWeComCallbackRoute(t *testing.T) {
	srv := setupServer(t)
	h := srv.buildHandler()
	serve := func(method, target, body string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest(method, target, strings.NewReader(body)))
		return w
	}
	assert.Equal(t, http.StatusNotFound, serve(http.MethodGet, wecomapp.CallbackPrefix+"unknown", "").Code)
	assert.Equal(t, http.StatusNotFound, serve(http.MethodPost, wecomapp.CallbackPrefix+wecomCallback, "").Code, "通道没开接收消息时与不存在的地址一样")

	got := make(chan notify.InboundMessage, 1)
	ch := wecomapp.New()
	cfg := `{"corp_id":"` + wecomCorpID + `","agent_id":218,"secret":"s","receive_enabled":true,"token":"` + wecomToken +
		`","encoding_aes_key":"` + wecomAESKey + `","callback_key":"` + wecomCallback + `","admin_users":["mycreate"]}`
	require.NoError(t, ch.Init(context.Background(), &models.NotificationConf{ID: 1, ChannelType: wecomapp.ChannelType, ConfigJSON: cfg}))
	ch.OnInbound(func(_ context.Context, m notify.InboundMessage) error {
		got <- m
		return nil
	})
	t.Cleanup(func() { _ = ch.Close(context.Background()) })

	ts := strconv.FormatInt(time.Now().Unix(), 10)
	echo := wecomEncrypt(t, "1616140317555161061")
	q := url.Values{"msg_signature": {wecomSign(ts, "n1", echo)}, "timestamp": {ts}, "nonce": {"n1"}, "echostr": {echo}}
	w := serve(http.MethodGet, wecomapp.CallbackPrefix+wecomCallback+"?"+q.Encode(), "")
	require.Equal(t, http.StatusOK, w.Code)
	assert.Equal(t, "1616140317555161061", w.Body.String())

	msg := "<xml><ToUserName><![CDATA[" + wecomCorpID + "]]></ToUserName><FromUserName><![CDATA[mycreate]]></FromUserName><CreateTime>" + ts +
		"</CreateTime><MsgType><![CDATA[text]]></MsgType><Content><![CDATA[/status]]></Content><MsgId>42</MsgId><AgentID>218</AgentID></xml>"
	enc := wecomEncrypt(t, msg)
	q = url.Values{"msg_signature": {wecomSign(ts, "n2", enc)}, "timestamp": {ts}, "nonce": {"n2"}}
	w = serve(http.MethodPost, wecomapp.CallbackPrefix+wecomCallback+"?"+q.Encode(), "<xml><Encrypt><![CDATA["+enc+"]]></Encrypt></xml>")
	require.Equal(t, http.StatusOK, w.Code)
	select {
	case m := <-got:
		assert.Equal(t, "/status", m.Text)
		assert.Equal(t, "mycreate", m.ChannelUserID)
	case <-time.After(2 * time.Second):
		t.Fatal("消息没有交给 MessageChain")
	}

	q.Set("msg_signature", strings.Repeat("0", 40))
	assert.Equal(t, http.StatusForbidden, serve(http.MethodPost, wecomapp.CallbackPrefix+wecomCallback+"?"+q.Encode(), "<xml><Encrypt>x</Encrypt></xml>").Code)
}

func TestLogPathMasksWeComCallbackKey(t *testing.T) {
	assert.Equal(t, "/api/notify/wecom/callback/***", logPath("/api/notify/wecom/callback/"+wecomCallback))
	assert.Equal(t, "/api/notify/wecom/callback/***", logPath("/api/notify/wecom/callback/a/b"))
	assert.Equal(t, "/api/notify/wecom/callback/", logPath("/api/notify/wecom/callback/"))
}
