package web

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/sunerpy/pt-tools/internal/app"
	"github.com/sunerpy/pt-tools/internal/notify/adapter/feishuapp"
)

const msgFeishuRegManual = "可以重新生成二维码，或者改用「填写 App ID 与 App Secret」"

type feishuRegistrar struct {
	*botRegistrar[feishuapp.RegisteredApp]
	bind  func(ctx context.Context, confID uint, openID string) (app.BindingDTO, error)
	audit func(ctx context.Context, e app.AuditEntry) error
}

// 飞书在确认页建应用，返回扫码人的 open_id 时将他加入管理员名单并直接绑定。
func newFeishuRegistrar(deps *ChatOpsDeps) *feishuRegistrar {
	r := &feishuRegistrar{botRegistrar: newBotRegistrar[feishuapp.RegisteredApp]("/api/chatops/feishu-app/register", "飞书应用机器人")}
	r.noLink = "飞书没有及时返回二维码"
	r.saving = "上一个一键创建已经在飞书建好应用，正在保存通道，稍等几秒再试"
	r.includeLink = true
	r.appID = func(a *feishuapp.RegisteredApp) string { return a.AppID }
	r.persist = r.save
	r.outcome = feishuRegOutcome
	if deps.FeishuRegister != nil && deps.NotificationSvc != nil && deps.BindingSvc != nil {
		r.run = deps.FeishuRegister
		r.create = deps.NotificationSvc.CreateConf
		r.bind = deps.BindingSvc.BindDirect
	}
	if deps.AuditSvc != nil {
		r.audit = deps.AuditSvc.Record
	}
	return r
}

// save 建通道并把扫码人直接绑定，返回终态、提示与通道编号。
func (r *feishuRegistrar) save(ctx context.Context, j *botReg, a *feishuapp.RegisteredApp) (state, msg string, confID uint) {
	domain := feishuapp.DomainFeishu
	if a.Brand == feishuapp.DomainLark {
		domain = feishuapp.DomainLark
	}
	openID := strings.TrimSpace(a.OpenID)
	admins := []string{}
	if strings.HasPrefix(openID, "ou_") {
		admins = []string{openID}
	}
	// 只有字符串与字符串数组，编码不会失败
	raw, _ := json.Marshal(map[string]any{
		"app_id": a.AppID, "app_secret": a.AppSecret, "domain": domain,
		"admin_users": admins, "allowed_users": []string{}, "default_chat_id": "", "proxy_url": "",
	})
	conf, err := r.create(ctx, app.CreateConfReq{ChannelType: feishuapp.ChannelType, Name: j.name, ConfigJSON: raw, Enabled: true})
	if err != nil {
		return botRegFailed, fmt.Sprintf("飞书应用已经建好（App ID %s），但保存通道失败：%s；请在开发者后台复制 App Secret 手动新建通道", a.AppID, err.Error()), 0
	}
	if len(admins) == 0 {
		return botRegDone, "通道已经建好，但飞书没有给出扫码人的 open_id，管理员没有填：请拿到 open_id 填进通道详情的「管理员 open_id」，再到绑定页绑定", conf.ID
	}
	_, berr := r.bind(ctx, conf.ID, openID)
	if r.audit != nil {
		e := app.AuditEntry{
			NotificationConfID: conf.ID, ChannelType: feishuapp.ChannelType, ChannelUserID: openID,
			Command: "bind", Args: map[string]any{"via": "feishu_register"}, Result: bindAuditResult(berr),
		}
		if aerr := r.audit(ctx, e); aerr != nil {
			j.logf(true, "id=%s 记审计失败: %v", shortRegID(j.id), aerr)
		}
	}
	if berr != nil {
		return botRegDone, "通道已经建好，绑定失败：" + berr.Error() + "，请在绑定页手动绑定", conf.ID
	}
	return botRegDone, "", conf.ID
}

// feishuRegOutcome 按一键创建返回的错误定终态与原因。
func feishuRegOutcome(err error) (state, msg string) {
	switch {
	case errors.Is(err, feishuapp.ErrRegisterDenied):
		return botRegDenied, err.Error()
	case errors.Is(err, feishuapp.ErrRegisterExpired):
		return botRegExpired, err.Error()
	case errors.Is(err, context.Canceled):
		return botRegCanceled, msgBotRegCanceled
	default:
		return botRegFailed, err.Error() + "。" + msgFeishuRegManual
	}
}
