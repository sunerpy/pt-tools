package wecomapp

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/sunerpy/pt-tools/models"
)

func TestParseConfig_Valid(t *testing.T) {
	cfg, err := parseConfig(`{"corp_id":" ww1234 ","agent_id":"1000002","secret":" s3cret ",
		"to_user":"ZhangSan | lisi,lisi","to_party":"2|3","to_tag":"7","msg_type":"Markdown",
		"proxy_url":"socks5://u:p@127.0.0.1:1080"}`)
	require.NoError(t, err)
	assert.Equal(t, "ww1234", cfg.CorpID)
	assert.EqualValues(t, 1000002, cfg.AgentID)
	assert.Equal(t, "s3cret", cfg.Secret)
	assert.Equal(t, "ZhangSan|lisi", cfg.ToUser)
	assert.Equal(t, "2|3", cfg.ToParty)
	assert.Equal(t, "7", cfg.ToTag)
	assert.Equal(t, MsgMarkdown, cfg.MsgType)

	cfg, err = parseConfig(`{"corp_id":"ww1","agent_id":5,"secret":"s","to_user":"@all"}`)
	require.NoError(t, err)
	assert.Equal(t, MsgText, cfg.MsgType, "默认用文本：微信插件里看不到 markdown")
	assert.Equal(t, "@all", cfg.ToUser)
}

func TestParseConfig_Invalid(t *testing.T) {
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
