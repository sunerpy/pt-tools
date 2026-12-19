package wecomapp

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/sunerpy/pt-tools/models"
)

const testCallbackKey = "AbCdEfGhIjKlMnOpQrStUvWxYz0123456789_-AbCdE"

func TestParseConfig_Valid(t *testing.T) {
	cfg, err := parseConfig(`{"corp_id":" ww1234 ","agent_id":"1000002","secret":" s3cret ",
		"to_user":"ZhangSan | lisi,lisi","to_party":"2|3","to_tag":"7","msg_type":"Markdown",
		"proxy_url":"socks5://u:p@127.0.0.1:1080","admin_users":["Admin"," ","admin"],"allowed_users":"Bob, carol"}`)
	require.NoError(t, err)
	assert.Equal(t, "ww1234", cfg.CorpID)
	assert.EqualValues(t, 1000002, cfg.AgentID)
	assert.Equal(t, "s3cret", cfg.Secret)
	assert.Equal(t, "ZhangSan|lisi", cfg.ToUser)
	assert.Equal(t, "2|3", cfg.ToParty)
	assert.Equal(t, "7", cfg.ToTag)
	assert.Equal(t, MsgMarkdown, cfg.MsgType)
	assert.Equal(t, []string{"admin"}, cfg.AdminUsers)
	assert.Equal(t, []string{"bob", "carol"}, cfg.AllowedUsers)
	assert.False(t, cfg.Receive)
	assert.True(t, cfg.permitted("bob"))
	assert.False(t, cfg.permitted("dave"))

	cfg, err = parseConfig(`{"corp_id":"ww1","agent_id":5,"secret":"s","to_user":"@all"}`)
	require.NoError(t, err)
	assert.Equal(t, MsgText, cfg.MsgType, "默认用文本：微信插件里看不到 markdown")
	assert.Equal(t, "@all", cfg.ToUser)

	cfg, err = parseConfig(`{"corp_id":"ww1","agent_id":5,"secret":"s","receive_enabled":true,"token":"QDG6eK",
		"encoding_aes_key":"` + sampleAESKey + `","callback_key":"` + testCallbackKey + `"}`)
	require.NoError(t, err)
	assert.True(t, cfg.Receive)
	assert.Len(t, cfg.AESKey, 32)
	assert.Equal(t, testCallbackKey, cfg.CallbackKey)
}

func TestParseConfig_Invalid(t *testing.T) {
	recv := `"receive_enabled":true,"token":"QDG6eK","encoding_aes_key":"` + sampleAESKey + `"`
	for name, raw := range map[string]string{
		"空配置":          ``,
		"不是 JSON":      `{`,
		"没有企业 ID":      `{"agent_id":1,"secret":"s"}`,
		"企业 ID 带符号":    `{"corp_id":"ww/1","agent_id":1,"secret":"s"}`,
		"没有 AgentId":   `{"corp_id":"ww1","secret":"s"}`,
		"AgentId 不是数字": `{"corp_id":"ww1","agent_id":"abc","secret":"s"}`,
		"AgentId 为 0":  `{"corp_id":"ww1","agent_id":0,"secret":"s"}`,
		"没有 Secret":    `{"corp_id":"ww1","agent_id":1}`,
		"Secret 带空白":   `{"corp_id":"ww1","agent_id":1,"secret":"a b"}`,
		"消息格式不认":       `{"corp_id":"ww1","agent_id":1,"secret":"s","msg_type":"news"}`,
		"部门不是数字":       `{"corp_id":"ww1","agent_id":1,"secret":"s","to_party":"研发"}`,
		"@all 混着别人":    `{"corp_id":"ww1","agent_id":1,"secret":"s","to_user":"@all|bob"}`,
		"成员带非法字符":      `{"corp_id":"ww1","agent_id":1,"secret":"s","to_user":"a<b"}`,
		"代理没有端口":       `{"corp_id":"ww1","agent_id":1,"secret":"s","proxy_url":"http://127.0.0.1"}`,
		"代理协议不认":       `{"corp_id":"ww1","agent_id":1,"secret":"s","proxy_url":"ftp://127.0.0.1:21"}`,
		"名单里有 @all":    `{"corp_id":"ww1","agent_id":1,"secret":"s","admin_users":["@all"]}`,
		"名单不是字符串":      `{"corp_id":"ww1","agent_id":1,"secret":"s","admin_users":[1]}`,
		"接收消息没填 Token": `{"corp_id":"ww1","agent_id":1,"secret":"s","receive_enabled":true,"encoding_aes_key":"` + sampleAESKey + `","callback_key":"` + testCallbackKey + `"}`,
		"Token 太长":     `{"corp_id":"ww1","agent_id":1,"secret":"s","receive_enabled":true,"token":"012345678901234567890123456789012","encoding_aes_key":"` + sampleAESKey + `","callback_key":"` + testCallbackKey + `"}`,
		"AESKey 长度不对":  `{"corp_id":"ww1","agent_id":1,"secret":"s","receive_enabled":true,"token":"t","encoding_aes_key":"abc","callback_key":"` + testCallbackKey + `"}`,
		"AESKey 有符号":   `{"corp_id":"ww1","agent_id":1,"secret":"s","receive_enabled":true,"token":"t","encoding_aes_key":"` + sampleAESKey[:42] + `+","callback_key":"` + testCallbackKey + `"}`,
		"没有回调随机段":      `{"corp_id":"ww1","agent_id":1,"secret":"s",` + recv + `}`,
		"回调随机段格式不对":    `{"corp_id":"ww1","agent_id":1,"secret":"s",` + recv + `,"callback_key":"short"}`,
	} {
		_, err := parseConfig(raw)
		assert.Error(t, err, name)
	}
}

func TestCheckConfig(t *testing.T) {
	ch := New()
	assert.Error(t, ch.CheckConfig(nil))
	assert.NoError(t, ch.CheckConfig(&models.NotificationConf{ConfigJSON: `{"corp_id":"ww1","agent_id":1,"secret":"s"}`}))
	assert.Error(t, ch.CheckConfig(&models.NotificationConf{ConfigJSON: `{"corp_id":"ww1","secret":"s"}`}))
}

func prepared(t *testing.T, prev, next string) map[string]any {
	t.Helper()
	var p []byte
	if prev != "" {
		p = []byte(prev)
	}
	out, err := New().PrepareConfig(p, []byte(next))
	require.NoError(t, err)
	var m map[string]any
	require.NoError(t, json.Unmarshal(out, &m))
	return m
}

func TestPrepareConfig_CallbackKey(t *testing.T) {
	// 打开接收消息：生成 43 个字符（256 位）的随机段，请求里带来的不认
	m := prepared(t, "", `{"corp_id":"ww1","receive_enabled":true,"callback_key":"`+testCallbackKey+`"}`)
	key, _ := m["callback_key"].(string)
	assert.Regexp(t, `^[A-Za-z0-9_-]{43}$`, key)
	assert.NotEqual(t, testCallbackKey, key)
	assert.Equal(t, "ww1", m["corp_id"], "别的字段原样保留")

	// 两次生成的不同
	m2 := prepared(t, "", `{"receive_enabled":true}`)
	assert.NotEqual(t, key, m2["callback_key"])

	// 库里已经有的保留（请求里带来的不认）；关掉接收消息也保留，再打开地址不变
	prev := `{"receive_enabled":true,"callback_key":"` + key + `"}`
	assert.Equal(t, key, prepared(t, prev, `{"receive_enabled":true,"callback_key":"`+testCallbackKey+`"}`)["callback_key"])
	assert.Equal(t, key, prepared(t, prev, `{"receive_enabled":false}`)["callback_key"])

	// 没打开、库里也没有：请求里带来的去掉
	_, has := prepared(t, "", `{"receive_enabled":false,"callback_key":"`+testCallbackKey+`"}`)["callback_key"]
	assert.False(t, has)

	// 不是 JSON 对象：原样交回，由 CheckConfig 报错
	out, err := New().PrepareConfig(nil, []byte(`[1]`))
	require.NoError(t, err)
	assert.Equal(t, `[1]`, string(out))
}

// 重新生成回调地址：只认明确的 regenerate_callback=true，新的随机段仍由 pt-tools 生成（请求里带来的不认），
// 这个标记本身不存进配置。
func TestPrepareConfig_RegenerateCallback(t *testing.T) {
	prev := `{"receive_enabled":true,"callback_key":"` + testCallbackKey + `"}`
	m := prepared(t, prev, `{"receive_enabled":true,"regenerate_callback":true,"callback_key":"Forged-callback-key_0123456789abcdefghijklm"}`)
	key, _ := m["callback_key"].(string)
	assert.Regexp(t, `^[A-Za-z0-9_-]{43}$`, key)
	assert.NotEqual(t, testCallbackKey, key, "换了新的随机段")
	assert.NotEqual(t, "Forged-callback-key_0123456789abcdefghijklm", key, "请求里带来的不认")
	_, has := m["regenerate_callback"]
	assert.False(t, has, "标记不存进配置")

	// 不是 true 的一律当没有：随机段不变，标记同样去掉
	for _, v := range []string{`false`, `"true"`, `1`, `null`} {
		m = prepared(t, prev, `{"receive_enabled":true,"regenerate_callback":`+v+`}`)
		assert.Equal(t, testCallbackKey, m["callback_key"], v)
		_, has = m["regenerate_callback"]
		assert.False(t, has, v)
	}
}
