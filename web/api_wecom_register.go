package web

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/sunerpy/pt-tools/internal/app"
	"github.com/sunerpy/pt-tools/internal/notify/adapter/wecomaibot"
)

func newWeComRegistrar(deps *ChatOpsDeps) *botRegistrar[wecomaibot.RegisteredBot] {
	r := newBotRegistrar[wecomaibot.RegisteredBot]("/api/chatops/wecom-aibot/register", "企业微信智能机器人")
	r.noLink = "企业微信没有及时返回二维码"
	r.saving = "上一个智能机器人正在保存通道，稍等几秒再试"
	r.jobTimeout = r.linkWait + 5*time.Minute
	r.outcome = wecomRegOutcome
	if deps.NotificationSvc != nil {
		r.run = deps.WeComRegister
		r.create = deps.NotificationSvc.CreateConf
	}
	r.persist = func(ctx context.Context, j *botReg, bot *wecomaibot.RegisteredBot) (string, string, uint) {
		// 企微授权只确认机器人凭据。扫码者与第一个发来私聊的人都不能据此取得管理员权限。
		raw, err := json.Marshal(map[string]any{
			"bot_id": bot.BotID, "secret": bot.Secret, "admin_users": []string{}, "allowed_users": []string{},
			"default_chat_id": "", "proxy_url": "",
		})
		if err != nil {
			return botRegFailed, "生成企业微信智能机器人配置失败", 0
		}
		conf, err := r.create(ctx, app.CreateConfReq{
			ChannelType: wecomaibot.ChannelType, Name: j.name, ConfigJSON: raw, Enabled: true,
		})
		if err != nil {
			// 上游已创建机器人，勿重扫导致重复创建。不要将带凭证的下游错误写入状态或日志。
			return botRegFailed, "企业微信已创建机器人，但通道保存失败。请先检查通道列表，未保存时用该机器人的 Bot ID 与 Secret 手动添加。", 0
		}
		return botRegDone, "机器人已创建，还需设置管理员。请单聊发送 /help，在通道详情核对 6 位码并点「设为管理员」。使用命令还需完成 ChatOps 绑定。", conf.ID
	}
	return r
}

func wecomRegOutcome(err error) (state, msg string) {
	switch {
	case errors.Is(err, wecomaibot.ErrRegisterDenied):
		return botRegDenied, "企业微信未授权创建机器人"
	case errors.Is(err, wecomaibot.ErrRegisterExpired), errors.Is(err, context.DeadlineExceeded):
		return botRegExpired, "二维码已过期，请重新生成"
	case errors.Is(err, context.Canceled):
		return botRegCanceled, msgBotRegCanceled
	default:
		return botRegFailed, "企业微信扫码创建失败，请检查网络和创建权限。已有机器人可改用「填写 Bot ID 与 Secret」。"
	}
}
