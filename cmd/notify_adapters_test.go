package cmd

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/sunerpy/pt-tools/internal/notify"
	"github.com/sunerpy/pt-tools/models"
)

// cmd 的副作用导入把每个通知适配器都注册进默认注册表：漏了导入，配置了的通道启动时会被跳过。
func TestNotifyAdaptersRegistered(t *testing.T) {
	types := notify.DefaultRegistry().Types()
	for _, want := range []string{"telegram", "qq_onebot", "webhook", "wecom_webhook", "bark", "serverchan", "ntfy", "dingtalk", "feishu", "feishu_app", "wecom_app", "wecom_aibot"} {
		assert.Contains(t, types, want)
	}
}

// 只出站的通道都支持保存前检查配置（app 层保存时调用），规则与 Init 相同。
func TestOutboundAdaptersCheckConfig(t *testing.T) {
	cases := map[string]struct{ good, bad string }{
		"bark":          {`{"device_key":"k"}`, `{"device_key":"k","server_url":"http://192.168.1.2"}`},
		"serverchan":    {`{"send_key":"SCTk"}`, `{"send_key":""}`},
		"ntfy":          {`{"topic":"pt"}`, `{"topic":"a.b"}`},
		"dingtalk":      {`{"webhook_url":"https://oapi.dingtalk.com/robot/send?access_token=t"}`, `{"webhook_url":"https://example.com/robot/send?access_token=t"}`},
		"feishu":        {`{"webhook_url":"https://open.feishu.cn/open-apis/bot/v2/hook/x"}`, `{"webhook_url":"https://example.com/hook/x"}`},
		"wecom_webhook": {`{"webhook_key":"k"}`, `{"webhook_key":"k","msg_type":"card"}`},
	}
	for typ, tc := range cases {
		ch, err := notify.DefaultRegistry().Make(typ)
		require.NoError(t, err, typ)
		checker, ok := ch.(notify.ConfigChecker)
		require.True(t, ok, "%s 要支持保存前检查", typ)
		assert.NoError(t, checker.CheckConfig(&models.NotificationConf{ChannelType: typ, ConfigJSON: tc.good}), typ)
		assert.Error(t, checker.CheckConfig(&models.NotificationConf{ChannelType: typ, ConfigJSON: tc.bad}), typ)
	}
}

// 飞书应用机器人也在保存前检查配置：凭据缺了、名单里填的不是 open_id 时拒绝保存。
func TestFeishuAppAdapterCheckConfig(t *testing.T) {
	ch, err := notify.DefaultRegistry().Make("feishu_app")
	require.NoError(t, err)
	checker, ok := ch.(notify.ConfigChecker)
	require.True(t, ok)
	assert.NoError(t, checker.CheckConfig(&models.NotificationConf{
		ChannelType: "feishu_app",
		ConfigJSON:  `{"app_id":"cli_a1","app_secret":"s","admin_users":["ou_a"]}`,
	}))
	for _, bad := range []string{
		`{"app_id":"cli_a1"}`,
		`{"app_id":"cli_a1","app_secret":"s","admin_users":["123"]}`,
		`{"app_id":"cli_a1","app_secret":"s","domain":"x"}`,
	} {
		assert.Error(t, checker.CheckConfig(&models.NotificationConf{ChannelType: "feishu_app", ConfigJSON: bad}), bad)
	}
}

// 企业微信自建应用在保存前检查配置，并在打开接收消息时补上回调地址的随机段（ConfigPreparer）。
func TestWeComAppAdapterChecksAndPreparesConfig(t *testing.T) {
	ch, err := notify.DefaultRegistry().Make("wecom_app")
	require.NoError(t, err)
	checker, ok := ch.(notify.ConfigChecker)
	require.True(t, ok)
	preparer, ok := ch.(notify.ConfigPreparer)
	require.True(t, ok)
	assert.NoError(t, checker.CheckConfig(&models.NotificationConf{ChannelType: "wecom_app", ConfigJSON: `{"corp_id":"ww1","agent_id":1000002,"secret":"s"}`}))
	for _, bad := range []string{
		`{"corp_id":"ww1","secret":"s"}`,
		`{"corp_id":"ww1","agent_id":1,"secret":"s","receive_enabled":true,"token":"t"}`,
	} {
		assert.Error(t, checker.CheckConfig(&models.NotificationConf{ChannelType: "wecom_app", ConfigJSON: bad}), bad)
	}
	raw := `{"corp_id":"ww1","agent_id":1,"secret":"s","receive_enabled":true,"token":"t","encoding_aes_key":"jWmYm7qr5nMoAUwZRjGtBxmz3KA1tkAj3ykkR6q2B2C"}`
	prepared, err := preparer.PrepareConfig(nil, []byte(raw))
	require.NoError(t, err)
	assert.Error(t, checker.CheckConfig(&models.NotificationConf{ChannelType: "wecom_app", ConfigJSON: raw}), "没有随机段")
	assert.NoError(t, checker.CheckConfig(&models.NotificationConf{ChannelType: "wecom_app", ConfigJSON: string(prepared)}))
}

// 企业微信智能机器人在保存前检查配置：Bot ID 与 Secret 必填，代理只认 http 与 socks5。
func TestWeComAIBotAdapterChecksConfig(t *testing.T) {
	ch, err := notify.DefaultRegistry().Make("wecom_aibot")
	require.NoError(t, err)
	checker, ok := ch.(notify.ConfigChecker)
	require.True(t, ok)
	assert.NoError(t, checker.CheckConfig(&models.NotificationConf{ChannelType: "wecom_aibot", ConfigJSON: `{"bot_id":"aib1","secret":"s"}`}))
	for _, bad := range []string{`{"bot_id":"aib1"}`, `{"bot_id":"aib1","secret":"s","proxy_url":"https://p:443"}`} {
		assert.Error(t, checker.CheckConfig(&models.NotificationConf{ChannelType: "wecom_aibot", ConfigJSON: bad}), bad)
	}
}
