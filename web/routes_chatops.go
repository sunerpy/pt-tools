package web

import (
	"context"
	"net/http"

	"github.com/sunerpy/pt-tools/internal/app"
	"github.com/sunerpy/pt-tools/internal/notify/adapter/feishuapp"
	"github.com/sunerpy/pt-tools/internal/notify/adapter/wecomaibot"
)

type ChatOpsDeps struct {
	NotificationSvc app.NotificationService
	BindingSvc      app.BindingService
	AuditSvc        app.AuditService
	// TemplateSvc 是全局消息模板（M21）；为 nil 时模板接口回 503
	TemplateSvc app.TemplateService
	// FeishuRegister 是飞书应用机器人的扫码一键创建（生产里是 feishuapp.RegisterApp）；为 nil 时一键创建的接口回 503
	FeishuRegister func(ctx context.Context, onQR func(url string, expireIn int)) (*feishuapp.RegisteredApp, error)
	// WeComRegister 仅获取企业微信智能机器人的长连接凭证，不认证扫码人的 ChatOps 身份。
	WeComRegister func(ctx context.Context, onQR func(url string, expireIn int)) (*wecomaibot.RegisteredBot, error)
}

func RegisterChatOpsRoutes(mux *http.ServeMux, deps *ChatOpsDeps, requireAuth func(http.Handler) http.Handler) {
	if mux == nil || deps == nil || requireAuth == nil {
		panic("RegisterChatOpsRoutes: nil mux, deps, or requireAuth")
	}
	h := &chatopsHandlers{deps: deps}

	wrap := func(f http.HandlerFunc) http.Handler {
		return requireAuth(f)
	}

	mux.Handle("GET /api/chatops/notifications", wrap(h.listNotifications))
	mux.Handle("GET /api/chatops/notifications/stats", wrap(h.notifyStats))
	mux.Handle("GET /api/chatops/notifications/recent", wrap(h.notifyRecent))
	mux.Handle("GET /api/chatops/notifications/{id}", wrap(h.getNotification))
	mux.Handle("POST /api/chatops/notifications", wrap(h.createNotification))
	mux.Handle("PUT /api/chatops/notifications/{id}", wrap(h.updateNotification))
	mux.Handle("DELETE /api/chatops/notifications/{id}", wrap(h.deleteNotification))
	mux.Handle("POST /api/chatops/notifications/{id}/test", wrap(h.testNotification))
	setup := weComSetupHandler{svc: deps.NotificationSvc, list: wecomaibot.SetupCandidates, take: wecomaibot.TakeSetupUser}
	mux.Handle("GET /api/chatops/notifications/{id}/wecom-setup", wrap(setup.serve))
	mux.Handle("POST /api/chatops/notifications/{id}/wecom-setup", wrap(setup.serve))

	mux.Handle("GET /api/chatops/templates", wrap(h.listTemplates))
	mux.Handle("POST /api/chatops/templates/preview", wrap(h.previewTemplate))
	mux.Handle("PUT /api/chatops/templates/{type}", wrap(h.saveTemplate))
	mux.Handle("DELETE /api/chatops/templates/{type}", wrap(h.resetTemplate))
	mux.Handle("POST /api/chatops/webhook/preview", wrap(h.previewWebhook))

	mux.Handle("GET /api/chatops/bindings", wrap(h.listBindings))
	mux.Handle("GET /api/chatops/bindings/channels", wrap(h.listBindingChannels))
	mux.Handle("POST /api/chatops/bindings", wrap(h.bindDirect))
	mux.Handle("POST /api/chatops/bindings/issue-code", wrap(h.issueBindCode))
	mux.Handle("DELETE /api/chatops/bindings/codes/{id}", wrap(h.revokeBindCode))
	mux.Handle("DELETE /api/chatops/bindings/{id}", wrap(h.revokeBinding))
	mux.Handle("PATCH /api/chatops/bindings/{id}", wrap(h.patchBinding))

	mux.Handle("GET /api/chatops/audit", wrap(h.queryAudit))
	mux.Handle("GET /api/chatops/audit/stats", wrap(h.auditStats))

	mux.Handle("GET /api/chatops/rss-notifications", wrap(h.listRSSNotifications))
	mux.Handle("POST /api/chatops/rss-notifications/{id}/retry", wrap(h.retryRSSNotification))
	mux.Handle("POST /api/chatops/rss-notifications/{id}/cancel", wrap(h.cancelRSSNotification))

	// 飞书与企业微信独立等扫码，都只走网页登录会话。
	newFeishuRegistrar(deps).register(mux, wrap)
	newWeComRegistrar(deps).register(mux, wrap)
}

func (s *Server) SetChatOpsDeps(deps *ChatOpsDeps) {
	s.chatopsDeps = deps
}

// registerChatOpsIfWired 注册 ChatOps 的管理接口：和其他 /api/* 一样只认 session（通知详情会解密通道凭证，
// API 令牌与远程设备都不能访问，见路线图 M12）。
func (s *Server) registerChatOpsIfWired(mux *http.ServeMux) {
	if s.chatopsDeps == nil {
		return
	}
	RegisterChatOpsRoutes(mux, s.chatopsDeps, func(h http.Handler) http.Handler { return s.auth(h.ServeHTTP) })
}

func (s *Server) sessionChecker(_ http.ResponseWriter, r *http.Request) bool {
	sid, err := r.Cookie("session")
	if err != nil || sid.Value == "" {
		return false
	}
	return s.sessions.valid(sid.Value)
}
