package web

import (
	"net/http"

	"github.com/sunerpy/pt-tools/internal/notify/adapter/wecomapp"
)

// registerWeComCallbackRoutes 挂上企业微信自建应用的回调地址（/api/notify/wecom/callback/{key}）。
//
// 这条路由不经 s.auth：企业微信推消息不会带登录 Cookie。能不能用全凭地址里的随机段（256 位，常量时间比较）、
// Token 签名与 EncodingAESKey 加密，校验都在 wecomapp.ServeCallback 里；随机段不对、通道停用、没开接收消息
// 一律回 404，和不存在的地址一样。随机段在日志里打码（logPath）。
func (s *Server) registerWeComCallbackRoutes(mux *http.ServeMux) {
	mux.HandleFunc(wecomapp.CallbackPrefix+"{key}", s.apiWeComCallback)
}

// apiWeComCallback handles GET/POST /api/notify/wecom/callback/{key}：GET 是保存回调配置时的验证 URL，POST 是推送消息。
// 限流按连接的对端地址（clientIP，不读 X-Forwarded-For：没有反向代理时这个头可以随意伪造）。
func (s *Server) apiWeComCallback(w http.ResponseWriter, r *http.Request) {
	wecomapp.ServeCallback(w, r, r.PathValue("key"), clientIP(r))
}
