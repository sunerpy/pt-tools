package wecomaibot

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/sunerpy/pt-tools/internal/notify"
	"github.com/sunerpy/pt-tools/models"
)

func TestParseConfig(t *testing.T) {
	cfg, err := parseConfig(baseConfig(`"default_chat_id":" wrkSFfCgAAxxx ","proxy_url":"socks5://u:p@127.0.0.1:1080",` +
		`"admin_users":["ZhangSan"," zhangsan ","ZhangSan"],"allowed_users":"lisi, wangwu"`))
	require.NoError(t, err)
	assert.Equal(t, testBotID, cfg.BotID)
	assert.Equal(t, testSecret, cfg.Secret)
	assert.Equal(t, "wrkSFfCgAAxxx", cfg.DefaultChatID)
	assert.Equal(t, []string{"ZhangSan", "zhangsan"}, cfg.AdminUsers, "不转小写：加密的 userid 区分大小写")
	assert.Equal(t, []string{"lisi", "wangwu"}, cfg.AllowedUsers)
	assert.True(t, cfg.permitted("ZhangSan"))
	assert.False(t, cfg.permitted("ZHANGSAN"))
	assert.False(t, cfg.permitted(""))

	for name, raw := range map[string]string{
		"空":          ``,
		"不是 JSON":    `{`,
		"没有 Bot ID":  `{"secret":"s"}`,
		"Bot ID 有空格": `{"bot_id":"a b","secret":"s"}`,
		"没有 Secret":  `{"bot_id":"b"}`,
		"Secret 有空格": `{"bot_id":"b","secret":"a b"}`,
		"默认会话有逗号":    baseConfig(`"default_chat_id":"a,b"`),
		"默认会话有中文":    baseConfig(`"default_chat_id":"张三"`),
		"https 代理":   baseConfig(`"proxy_url":"https://127.0.0.1:443"`),
		"代理没有端口":     baseConfig(`"proxy_url":"http://127.0.0.1"`),
		"名单不是数组":     baseConfig(`"admin_users":{"a":1}`),
		"名单有坏项":      baseConfig(`"admin_users":["张三"]`),
	} {
		_, err := parseConfig(raw)
		assert.Error(t, err, name)
	}
	for _, p := range []string{"http://127.0.0.1:3128", "socks5://127.0.0.1:1080", "socks5h://h:1080"} {
		_, err := parseConfig(baseConfig(`"proxy_url":"` + p + `"`))
		assert.NoError(t, err, p)
	}
}

// 代理地址里的密码不进错误。
func TestCheckProxyURL_NoCredentialsInError(t *testing.T) {
	_, err := parseConfig(baseConfig(`"proxy_url":"ftp://user:hunter2@proxy:21"`))
	require.Error(t, err)
	assert.NotContains(t, err.Error(), "hunter2")
}

func TestCheckConfigAndRegistry(t *testing.T) {
	ch, err := notify.DefaultRegistry().Make(ChannelType)
	require.NoError(t, err)
	checker, ok := ch.(notify.ConfigChecker)
	require.True(t, ok)
	assert.NoError(t, checker.CheckConfig(&models.NotificationConf{ChannelType: ChannelType, ConfigJSON: baseConfig("")}))
	assert.Error(t, checker.CheckConfig(&models.NotificationConf{ChannelType: ChannelType, ConfigJSON: `{"bot_id":"b"}`}))
	assert.Error(t, checker.CheckConfig(nil))
	_, isStater := ch.(notify.LinkStater)
	assert.True(t, isStater)
	assert.True(t, ch.SupportsInbound())
	assert.Equal(t, ChannelType, ch.Type())
}

func TestValidID(t *testing.T) {
	for _, ok := range []string{"zhangsan", "Zhang.San@x-1_2", "wokSFfCgAA1234567890", "a=b+c/d"} {
		assert.True(t, validID(ok), ok)
	}
	for _, bad := range []string{"", "a b", "a|b", "a,b", "a;b", "张三", "a\nb", strings.Repeat("a", 129)} {
		assert.False(t, validID(bad), bad)
	}
}
