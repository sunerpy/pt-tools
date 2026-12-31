package web

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"html/template"
	"io"
	"io/fs"
	"math"
	"mime"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"gorm.io/gorm"

	"github.com/sunerpy/pt-tools/config"
	"github.com/sunerpy/pt-tools/core"
	"github.com/sunerpy/pt-tools/global"
	"github.com/sunerpy/pt-tools/internal/apitoken"
	"github.com/sunerpy/pt-tools/internal/assistant"
	"github.com/sunerpy/pt-tools/internal/guard"
	"github.com/sunerpy/pt-tools/internal/health"
	"github.com/sunerpy/pt-tools/internal/media/organize"
	"github.com/sunerpy/pt-tools/internal/media/recognize"
	"github.com/sunerpy/pt-tools/internal/media/subscribe"
	"github.com/sunerpy/pt-tools/internal/nas"
	"github.com/sunerpy/pt-tools/internal/remote"
	"github.com/sunerpy/pt-tools/models"
	"github.com/sunerpy/pt-tools/scheduler"
	v2 "github.com/sunerpy/pt-tools/site/v2"
	"github.com/sunerpy/pt-tools/utils"
	"github.com/sunerpy/pt-tools/version"
	"github.com/sunerpy/pt-tools/web/qbitcompat"
)

type Server struct {
	store       *core.ConfigStore
	mgr         *scheduler.Manager
	tpl         *template.Template
	sessions    *sessionStore // sessionID -> username，并发安全
	logins      *loginLimiter // 登录失败计数与口令校验并发上限
	chatopsDeps *ChatOpsDeps
	media       *recognize.Service // 媒体识别（M9）；为空时接口回 503
	organizer   *organize.Service  // 整理入库（M10）；为空时接口回 503
	subscriber  *subscribe.Service // 订阅（M11）；为空时接口回 503
	// tokens 是 API 令牌（M12）；为空时令牌管理接口回 503，App API 只认 session
	tokens *apitoken.Store
	// appAudit 记下 API 令牌等非 session 主体经 App API 做的写操作（M12）
	appAudit appAuditRecorder
	// qbitCompat 是 qB 兼容入口（M13），设置页用它显示登录情况；qbitCompatCtl 管它的监听（cmd 里实现）
	qbitCompat    *qbitcompat.Server
	qbitCompatCtl QbitCompatControl
	// qbitCompatMu 让存设置与换监听一次只做一个（见 apiQbitCompatPut）
	qbitCompatMu sync.Mutex
	// servarr 是 Servarr 兼容入口（媒体中心 M10，Seerr 把 pt-tools 当成 Radarr、Sonarr 用）；为空时 /servarr/ 回 404
	servarr http.Handler
	// backupMu 让网页上的「立即备份」与上传恢复一次只做一个（见 api_backup.go）
	backupMu sync.Mutex
	// remote 是远程访问的主机端（M15）；为空时直连入口 404，设置接口回 503
	remote *remote.Host
	// assistant 是内置 AI 助手（M19）；为空时接口回 503
	assistant *assistant.Service
	// ratioGuard 是分享率保护（1.5.0）；为空时状态与恢复接口回 503
	ratioGuard *guard.Guard
	qaHook     func(*http.ServeMux) // qa-build-only test hook installer

	// nasCollector 是「NAS 监控」的采集器（首页 NAS 概览）；为空时接口回 503、首页的 nas 块写原因。
	// nasPending 暂存测试连接登录产生的新长期凭据，nasTests 让同一个来源 10 秒只测一次，nasMu 让来源与设置的保存一次只做一个（见 api_nas.go）
	nasCollector *nas.Collector
	nasPending   nas.Pending
	nasTests     nasTestLimiter
	nasMu        sync.Mutex

	// lifecycleMu 保护 httpServer 与 shuttingDown：关闭信号可能在 Serve 起来之前到达，
	// 两者分别在信号处理 goroutine 与 Serve 所在 goroutine 里读写。
	lifecycleMu  sync.Mutex
	httpServer   *http.Server // active server, set in Serve, used by Shutdown
	shuttingDown bool         // Shutdown 调用过：之后的 Serve 不再监听

	// clientVersions 缓存每台下载器自报的版本号，键是「下载器 id + URL」。
	//
	// 为什么要缓存：状态栏那一格（画板 41 的 statusbar 右端「名称 · 连接态 · 版本」）
	// 挂在 30 秒一拍的 transfer-stats 上，而 GetClientVersion 在两个实现里都是一次真实
	// HTTP 往返，没有任何缓存。版本只在用户升级下载器时才变，为它每拍多拨一次不值得。
	// 键里带 URL：换了地址就是换了一台机器，缓存必须失效。
	clientVersionMu sync.RWMutex
	clientVersions  map[string]string

	// background 跟踪处理器派生的后台任务（如自动禁用不可用站点），测试据此等任务结束再清理临时目录。
	background sync.WaitGroup

	// attendanceRun 是网页「一键签到」的进度（见 apiAttendanceRun）
	attendanceRun attendanceRunState

	// speeds 是全部下载器的总速度的最近几条采样（首页的速度柱，见 speed_history.go）
	speeds speedHistory
	// homeCache 是首页上一次的结果（见 api_home.go）；health 是系统体检的执行器（见 api_system_check.go）
	homeCache  homeCache
	health     *health.Runner
	healthOnce sync.Once

	// verifyCookie 是扩展推来认不出格式的 Cookie 时验证它的方法（见 credential_verify.go）；为空时用 probeSiteCookie，测试里替换
	verifyCookie cookieVerifier

	// checkUpdates 是 App API 的 /updates 查新版本用的（version.Checker；测试里换成假的，不访问 GitHub）
	checkUpdates func(ctx context.Context, opts version.CheckOptions) (*version.VersionCheckResult, error)

	// configMux 是 buildHandler 建出的路由：配置网关在进程内经它调网页用的接口（见 config_gateway.go）
	configMux atomic.Pointer[http.ServeMux]
	// mcpHTTP 是 MCP 的处理；mcpAccess 是开关与路径，mcpGate 按它分发（见 mcp_setting.go）
	mcpHTTP   http.Handler
	mcpAccess atomic.Pointer[mcpAccessState]
}

// goBackground 在后台执行 fn，并计入 background。
func (s *Server) goBackground(fn func()) { s.background.Go(fn) }

// SetQAHook installs a callback invoked once during Serve, after all production
// routes are registered. Used by the qa build tag (cmd/web_qa.go) to attach
// /test/* test injection endpoints. No-op in production builds.
func (s *Server) SetQAHook(fn func(*http.ServeMux)) { s.qaHook = fn }

func NewServer(store *core.ConfigStore, mgr *scheduler.Manager) *Server {
	t := template.Must(template.New("login").Parse(loginHTML))
	return &Server{
		store:          store,
		mgr:            mgr,
		tpl:            t,
		sessions:       newSessionStore(),
		logins:         newLoginLimiter(),
		clientVersions: map[string]string{},
		checkUpdates:   version.GetChecker().CheckForUpdates,
	}
}

func (s *Server) ensureAdminFromEnv() {
	user := strings.TrimSpace(os.Getenv("PT_ADMIN_USER"))
	pass := strings.TrimSpace(os.Getenv("PT_ADMIN_PASS"))
	if user == "" {
		user = "admin"
	}
	if pass == "" {
		pass = "adminadmin"
	}
	hash := hashPassword(pass)
	_ = s.store.EnsureAdmin(user, hash)
	// 启动时重置密码（一次性）
	if strings.TrimSpace(os.Getenv("PT_ADMIN_RESET")) == "1" {
		if err := s.store.UpdateAdminPassword(user, hash); err == nil {
			global.GetSlogger().Infow("admin_reset", "user", user)
		} else {
			global.GetSlogger().Warnw("admin_reset_failed", "user", user, "err", err)
		}
	}
}

func (s *Server) Serve(addr string) error {
	s.ensureAdminFromEnv()
	handler := s.buildHandler()
	// ReadTimeout 限制读完整个请求（含请求体）的时间，避免慢速发送长期占住连接；
	// 不设 WriteTimeout：批量下载等响应可能较久。
	srv := &http.Server{
		Addr:              addr,
		Handler:           handler,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       5 * time.Minute,
		IdleTimeout:       2 * time.Minute,
	}
	s.lifecycleMu.Lock()
	if s.shuttingDown {
		// 关闭信号在 Serve 起来之前就到了：不再监听，否则进程收到信号后仍会一直运行
		s.lifecycleMu.Unlock()
		return nil
	}
	s.httpServer = srv
	s.lifecycleMu.Unlock()
	if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}

// buildHandler 建出完整的路由（接口、App API、SPA 与静态资源），Serve 与测试共用。
// 远程访问的隧道不经这里分发：它只挂 App API 的路由（见 RemoteDispatcher）。
func (s *Server) buildHandler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/login", s.loginHandler)
	mux.HandleFunc("/logout", s.logoutHandler)
	mux.HandleFunc("/api/ping", s.apiPing)
	// JSON APIs
	mux.HandleFunc("/api/global", s.auth(s.apiGlobal))
	mux.HandleFunc("/api/site-proxy", s.auth(s.apiSiteProxy))
	mux.HandleFunc("/api/qbit", s.auth(s.apiQbit))
	mux.HandleFunc("/api/sites", s.auth(s.apiSites))
	mux.HandleFunc("/api/sites/", s.auth(s.apiSiteDetail))
	mux.HandleFunc("/api/password", s.auth(s.apiPassword))
	mux.HandleFunc("/api/tasks", s.auth(s.apiTasks))
	mux.HandleFunc("/api/tasks/stats", s.auth(s.apiTaskStats))
	mux.HandleFunc("/api/filter-rules/hits", s.auth(s.apiFilterRuleHits))
	mux.HandleFunc("/api/logs/files", s.auth(s.apiLogFiles))
	mux.HandleFunc("/api/tasks/batch-delete", s.auth(s.apiDeleteTasks))
	mux.HandleFunc("/api/tasks/cleanup", s.auth(s.apiTaskCleanup))
	mux.HandleFunc("/api/tasks/cleanup/settings", s.auth(s.apiTaskCleanupSettings))
	mux.HandleFunc("/api/logs", s.auth(s.apiLogs))
	mux.HandleFunc("/api/control/stop", s.auth(s.apiStopAll))
	mux.HandleFunc("/api/control/start", s.auth(s.apiStartAll))
	mux.HandleFunc("/api/control/status", s.auth(s.apiControlStatus))
	mux.HandleFunc("/api/control/auto-start", s.auth(s.apiControlAutoStart))
	// Downloader management APIs
	mux.HandleFunc("/api/downloaders", s.auth(s.apiDownloaders))
	mux.HandleFunc("/api/downloaders/all-directories", s.auth(s.apiAllDownloaderDirectories))
	mux.HandleFunc("/api/downloaders/", s.auth(s.apiDownloaderRouter))
	// Site management APIs
	mux.HandleFunc("/api/sites/downloader-summary", s.auth(s.apiSiteDownloaderSummary))
	mux.HandleFunc("/api/sites/validate", s.auth(s.apiSiteValidate))
	mux.HandleFunc("/api/sites/definitions", s.auth(s.apiSiteDefinitions))
	mux.HandleFunc("/api/sites/dynamic", s.auth(s.apiDynamicSites))
	mux.HandleFunc("/api/sites/templates", s.auth(s.apiSiteTemplates))
	mux.HandleFunc("/api/sites/templates/import", s.auth(s.apiSiteTemplateImport))
	mux.HandleFunc("/api/sites/templates/", s.auth(s.apiSiteTemplateExport))
	// Filter rules API
	mux.HandleFunc("/api/filter-rules", s.auth(s.apiFilterRules))
	mux.HandleFunc("/api/filter-rules/", s.auth(s.apiFilterRuleDetail))
	// RSS-Filter association API
	mux.HandleFunc("/api/rss/", s.auth(s.apiRSSFilterAssociation))
	mux.HandleFunc("POST /api/rss/test", s.auth(s.apiRSSLinkTest))
	// Log level API
	mux.HandleFunc("/api/log-level", s.auth(s.apiLogLevel))
	// Maintenance clean API (destructive; authenticated only)
	mux.HandleFunc("/api/maintenance/clean", s.auth(s.apiMaintenanceClean))
	// User info v2 APIs
	mux.HandleFunc("/api/v2/userinfo/aggregated", s.auth(s.apiUserInfoAggregated))
	mux.HandleFunc("/api/v2/userinfo/sites", s.auth(s.apiUserInfoSites))
	mux.HandleFunc("/api/v2/userinfo/sites/", s.auth(s.apiUserInfoSiteDetail))
	mux.HandleFunc("/api/v2/userinfo/sync", s.auth(s.apiUserInfoSync))
	mux.HandleFunc("/api/v2/userinfo/registered", s.auth(s.apiUserInfoRegisteredSites))
	mux.HandleFunc("/api/v2/userinfo/cache/clear", s.auth(s.apiUserInfoClearCache))
	mux.HandleFunc("/api/v2/userinfo/history", s.auth(s.apiUserInfoHistory))
	mux.HandleFunc("/api/v2/userinfo/summary", s.auth(s.apiUserInfoSummary))
	mux.HandleFunc("/api/v2/userinfo/trends", s.auth(s.apiUserInfoTrends))
	mux.HandleFunc("/api/v2/userinfo/daily-report", s.auth(s.apiDailyReportSettings))
	s.registerLoginStateRoutes(mux)
	s.registerAttendanceRoutes(mux)
	s.registerBrushRoutes(mux)
	s.registerDownloaderAssistantRoutes(mux)
	s.registerTransferRoutes(mux)
	s.registerReseedRoutes(mux)
	s.registerCookieCloudRoutes(mux)
	s.registerMediaRoutes(mux)
	s.registerOrganizeRoutes(mux)
	s.registerSubscribeRoutes(mux)
	s.registerBlockRoutes(mux)
	s.registerMediaItemRoutes(mux)
	s.registerHomeRoutes(mux)
	s.registerNASRoutes(mux)
	s.registerRatioGuardRoutes(mux)
	s.registerFreeWatchRoutes(mux)
	s.registerFreeWatchSearchRoutes(mux)
	s.registerExtensionActionRoutes(mux)
	s.registerTokenRoutes(mux)
	s.registerQbitCompatRoutes(mux)
	s.registerServarrRoutes(mux)
	s.registerCleanupRoutes(mux)
	s.registerBackupRoutes(mux)
	s.registerAppV1Routes(mux)
	s.registerMCPRoutes(mux)
	s.registerRemoteRoutes(mux)
	s.registerAssistantRoutes(mux)
	// 企业微信自建应用的回调地址：不认会话，凭随机段、签名与加密（api_wecom_callback.go）
	s.registerWeComCallbackRoutes(mux)
	// CloakBrowser-Manager 接入配置 + 连接测试（v2 / T10）
	mux.HandleFunc("/api/cloak/config", s.auth(s.apiCloakConfig))
	mux.HandleFunc("/api/cloak/test", s.auth(s.apiCloakTest))
	// Site levels API
	mux.HandleFunc("/api/v2/sites/", s.auth(s.apiSiteLevelsRouter))
	// Site favicon API (with caching)
	mux.HandleFunc("/api/favicons", s.auth(s.apiFaviconList))
	mux.HandleFunc("/api/favicon/", s.auth(s.apiFavicon))
	// Search v2 APIs
	mux.HandleFunc("/api/v2/search/multi", s.auth(s.apiMultiSiteSearch))
	mux.HandleFunc("/api/v2/search/sites", s.auth(s.apiSearchSites))
	mux.HandleFunc("/api/v2/search/cache/clear", s.auth(s.apiSearchCacheClear))
	mux.HandleFunc("/api/v2/search/cache/stats", s.auth(s.apiSearchCacheStats))
	// Torrent push v2 APIs
	mux.HandleFunc("/api/v2/torrents/push", s.auth(s.apiTorrentPush))
	mux.HandleFunc("/api/v2/torrents/batch-push", s.auth(s.apiTorrentBatchPush))
	mux.HandleFunc("/api/v2/torrents/batch-download", s.auth(s.apiBatchTorrentDownload))
	// Torrent management APIs (paused torrents, archive)
	mux.HandleFunc("/api/torrents/paused", s.auth(s.apiPausedTorrents))
	mux.HandleFunc("/api/torrents/delete-paused", s.auth(s.apiDeletePausedTorrents))
	mux.HandleFunc("/api/torrents/archive", s.auth(s.apiArchiveTorrents))
	mux.HandleFunc("/api/torrents/", s.auth(s.apiTorrentManagementRouter))
	// Version check API
	mux.HandleFunc("/api/version", s.auth(s.apiVersion))
	mux.HandleFunc("/api/version/check", s.auth(s.apiVersionCheck))
	mux.HandleFunc("/api/version/runtime", s.auth(s.apiVersionRuntime))
	mux.HandleFunc("/api/version/upgrade", s.auth(s.apiVersionUpgrade))
	s.registerChatOpsIfWired(mux)
	if s.qaHook != nil {
		s.qaHook(mux)
	}

	// Downloader Hub (mixed downloader management)
	s.registerDownloaderHubRoutes(mux)
	// Torrent download proxy API
	mux.HandleFunc("/api/site/", s.auth(s.apiSiteRouter))
	// Static UI - Vue 3 SPA
	distFS := mustSub(staticFS, "static/dist")
	assetsServer := http.FileServer(http.FS(distFS))
	mux.Handle("/assets/", assetsServer)
	// 登录页是未认证入口，走不了下面那条 "/" 兜底（它会把未登录请求 302 回 /login），
	// 所以它引用的品牌矢量与站点图标单独开路由。文件仍然只有 dist 里那一份，
	// 不在 web/static 下再复制一遍，避免两份资产漂移。
	//
	// index.html 的 <head> 引用的根路径图标也必须在这里：漏掉的那几个，未登录被 302，
	// 登录后又被 "/" 兜底换成 index.html，浏览器永远拿不到图片。
	// 清单与 web/frontend/index.html 的 <link> 保持一致（TestServe_RootIconsAreServedOutsideAuth 守着）。
	for _, asset := range []string{
		"logo.svg", "logo-dark.svg", "wordmark.svg", "favicon.ico",
		"favicon-32x32.png", "favicon-16x16.png", "apple-touch-icon.png",
	} {
		mux.HandleFunc("/"+asset, func(w http.ResponseWriter, r *http.Request) {
			http.ServeFileFS(w, r, distFS, asset)
		})
	}
	// Legacy static files (for login page CSS) with proper MIME types
	legacyFS := mustSub(staticFS, "static")
	mux.HandleFunc("/static/", func(w http.ResponseWriter, r *http.Request) {
		path := strings.TrimPrefix(r.URL.Path, "/static/")
		// Set proper Content-Type for CSS files
		if strings.HasSuffix(path, ".css") {
			w.Header().Set("Content-Type", "text/css; charset=utf-8")
		} else if strings.HasSuffix(path, ".js") {
			w.Header().Set("Content-Type", "application/javascript; charset=utf-8")
		}
		http.ServeFileFS(w, r, legacyFS, path)
	})
	// SPA fallback - serve index.html for all routes
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		sid, err := r.Cookie("session")
		if err != nil || !s.sessions.valid(sid.Value) {
			http.Redirect(w, r, "/login", http.StatusFound)
			return
		}
		// Serve Vue SPA index.html
		http.ServeFileFS(w, r, distFS, "index.html")
	})
	s.configMux.Store(mux)
	return logMiddleware(s.mcpGate(mux))
}

// Shutdown gracefully stops the underlying http.Server so Serve returns.
// Safe to call before Serve (the later Serve returns without listening) and
// concurrent with Serve.
func (s *Server) Shutdown(ctx context.Context) error {
	if s == nil {
		return nil
	}
	s.lifecycleMu.Lock()
	s.shuttingDown = true
	srv := s.httpServer
	s.lifecycleMu.Unlock()
	if srv == nil {
		return nil
	}
	// Serve 拿到 srv 之后、ListenAndServe 之前被关闭也没关系：http.Server 关闭后 ListenAndServe 直接返回 ErrServerClosed
	return srv.Shutdown(ctx)
}

type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (s *statusRecorder) WriteHeader(code int) { s.status = code; s.ResponseWriter.WriteHeader(code) }

// Unwrap 让 http.ResponseController 与 WebSocket 找到底下的 ResponseWriter（远程访问的直连入口要 Hijack 连接）。
func (s *statusRecorder) Unwrap() http.ResponseWriter { return s.ResponseWriter }

func logMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		origin := r.Header.Get("Origin")
		if strings.HasPrefix(origin, "chrome-extension://") || strings.HasPrefix(origin, "moz-extension://") || strings.HasPrefix(origin, "extension://") {
			w.Header().Set("Access-Control-Allow-Origin", origin)
			w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS")
			w.Header().Set("Access-Control-Allow-Headers", "Content-Type")
			w.Header().Set("Access-Control-Allow-Credentials", "true")
			if r.Method == http.MethodOptions {
				w.WriteHeader(http.StatusNoContent)
				return
			}
		}

		start := time.Now()
		sr := &statusRecorder{ResponseWriter: w, status: 200}
		next.ServeHTTP(sr, r)
		d := time.Since(start).Milliseconds()
		if sr.status >= 400 {
			global.GetSlogger().Warnf("http method=%s path=%s status=%d dur=%dms remote=%s", r.Method, logPath(r.URL.Path), sr.status, d, r.RemoteAddr)
		} else {
			global.GetSlogger().Debugf("http method=%s path=%s status=%d dur=%dms remote=%s", r.Method, logPath(r.URL.Path), sr.status, d, r.RemoteAddr)
		}
	})
}

func (s *Server) auth(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		// 配置网关在进程内发的请求（只有进程里的代码能做这个标记，见 configInternalKey）
		if configInternal(r.Context()) {
			next(w, r)
			return
		}
		sid, err := r.Cookie("session")
		if err != nil || !s.sessions.valid(sid.Value) {
			// 对 API 请求返回 401 + JSON，避免浏览器扩展/CLI 客户端
			// 因 fetch 默认 follow 302 跳转到 /login → GET /login → 405
			// 而看不到真正的 "未登录" 提示。
			if strings.HasPrefix(r.URL.Path, "/api/") {
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(http.StatusUnauthorized)
				_ = json.NewEncoder(w).Encode(map[string]string{
					"error":   "unauthorized",
					"message": "session 无效或已过期，请重新登录",
				})
				return
			}
			// SPA 路径保持 302，让浏览器用户透明跳转到登录页
			http.Redirect(w, r, "/login", http.StatusFound)
			return
		}
		next(w, r)
	}
}

// displayVersion 返回登录页页脚用的版本号。
func displayVersion() string { return displayVersionOf(version.GetVersionInfo().Version) }

// displayVersionOf 规整版本号：ldflags 没注入时 version.Version 是 "unknown"，
// 这种情况返回空串，让模板整段省掉版本，而不是在登录页上印一个假版本。
func displayVersionOf(raw string) string {
	v := strings.TrimSpace(raw)
	if v == "" || v == "unknown" {
		return ""
	}
	if !strings.HasPrefix(v, "v") {
		v = "v" + v
	}
	return v
}

func (s *Server) loginHandler(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		_ = s.tpl.ExecuteTemplate(w, "login", loginPageData{
			Version: displayVersion(),
			Year:    time.Now().Year(),
		})
	case http.MethodPost:
		ip := clientIP(r)
		if wait, blocked := s.logins.blocked(ip); blocked {
			http.Error(w, fmt.Sprintf("登录失败次数过多，请 %d 分钟后再试", int(math.Ceil(wait.Minutes()))), http.StatusTooManyRequests)
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, loginMaxBodyBytes)
		user, pass, err := readLogin(r)
		if err != nil {
			http.Error(w, "请求体错误", http.StatusBadRequest)
			return
		}
		if user == "" || pass == "" {
			http.Error(w, "用户名或密码为空", http.StatusBadRequest)
			return
		}
		global.GetSlogger().Infof("login_attempt username=%s", user)
		// 若管理员不存在则自动创建默认账户
		cnt, _ := s.store.AdminCount()
		if cnt == 0 {
			_ = s.store.EnsureAdmin("admin", hashPassword("adminadmin"))
		}
		u, err := s.store.GetAdmin(user)
		global.GetSlogger().Infof("login_admin_lookup username=%s found=%t err=%v", user, u != nil, err)
		if err != nil {
			if strings.Contains(err.Error(), "record not found") {
				s.logins.fail(ip)
				http.Error(w, "用户不存在", http.StatusUnauthorized)
				return
			}
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		if u == nil {
			s.logins.fail(ip)
			http.Error(w, "用户不存在", http.StatusUnauthorized)
			return
		}
		release, err := s.logins.acquireVerify(r.Context())
		if err != nil {
			http.Error(w, "请求已取消", http.StatusServiceUnavailable)
			return
		}
		passOK := verifyPassword(u.PasswordHash, pass)
		if !passOK && verifyLegacyPassword(u.PasswordHash, pass) {
			u.PasswordHash = hashPassword(pass)
			_ = s.store.UpdateAdmin(u)
			passOK = true
		}
		release()
		if !passOK {
			s.logins.fail(ip)
			http.Error(w, "密码错误", http.StatusUnauthorized)
			return
		}
		s.logins.succeed(ip)
		sid := s.sessions.create(u.Username)
		cookie := &http.Cookie{Name: "session", Value: sid, HttpOnly: true, SameSite: http.SameSiteLaxMode, Path: "/"}
		http.SetCookie(w, cookie)

		// 登录成功后异步触发用户数据同步
		if userInfoService != nil {
			go func() {
				ctx, cancel := context.WithTimeout(context.Background(), 4*time.Minute)
				defer cancel()
				results, errors := userInfoService.FetchAndSaveAllWithConcurrency(ctx, 3, userInfoSiteTimeout)
				global.GetSlogger().Infof("[Login] Async sync completed: %d success, %d failed", len(results), len(errors))
			}()
		}

		if isJSONRequest(r) {
			writeJSON(w, map[string]any{"success": true, "username": u.Username})
		} else {
			http.Redirect(w, r, "/", http.StatusFound)
		}
	default:
		w.WriteHeader(http.StatusMethodNotAllowed)
	}
}

func readLogin(r *http.Request) (string, string, error) {
	ct := r.Header.Get("Content-Type")
	mt, _, _ := mime.ParseMediaType(ct)
	global.GetSlogger().Infof("login_ct ct=%s mt=%s", ct, mt)
	switch mt {
	case "application/json":
		var body struct {
			Username string `json:"username"`
			Password string `json:"password"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			return "", "", err
		}
		return strings.TrimSpace(body.Username), strings.TrimSpace(body.Password), nil
	case "multipart/form-data":
		if err := r.ParseMultipartForm(1 << 20); err != nil {
			return "", "", err
		}
		return strings.TrimSpace(r.FormValue("username")), strings.TrimSpace(r.FormValue("password")), nil
	default:
		if err := r.ParseForm(); err != nil {
			return "", "", err
		}
		return strings.TrimSpace(r.FormValue("username")), strings.TrimSpace(r.FormValue("password")), nil
	}
}

func isJSONRequest(r *http.Request) bool {
	ct := r.Header.Get("Content-Type")
	return strings.Contains(ct, "application/json")
}

func (s *Server) logoutHandler(w http.ResponseWriter, r *http.Request) {
	if c, err := r.Cookie("session"); err == nil {
		s.sessions.remove(c.Value)
		c.MaxAge = -1
		http.SetCookie(w, c)
	}
	http.Redirect(w, r, "/login", http.StatusFound)
}

func randomID() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

// 轻量级口令哈希：salt + 多轮 sha256（避免引入新依赖以兼容 vendor）
func hashPassword(pw string) string {
	salt := make([]byte, 16)
	_, _ = rand.Read(salt)
	iterations := 100000
	var sum []byte
	data := append([]byte{}, salt...)
	data = append(data, []byte(pw)...)
	h := sha256.Sum256(data)
	sum = h[:]
	for range iterations {
		h = sha256.Sum256(sum)
		sum = h[:]
	}
	return fmt.Sprintf("%s|%s|%d", hex.EncodeToString(salt), hex.EncodeToString(sum), iterations)
}

func verifyPassword(stored, pw string) bool {
	parts := strings.Split(stored, "|")
	if len(parts) != 3 {
		return false
	}
	saltHex, sumHex, itStr := parts[0], parts[1], parts[2]
	salt, err := hex.DecodeString(saltHex)
	if err != nil {
		return false
	}
	iterations, err := strconv.Atoi(itStr)
	if err != nil || iterations <= 0 {
		return false
	}
	data := append([]byte{}, salt...)
	data = append(data, []byte(pw)...)
	h := sha256.Sum256(data)
	sum := h[:]
	for i := 0; i < iterations; i++ {
		h = sha256.Sum256(sum)
		sum = h[:]
	}
	expect, err := hex.DecodeString(sumHex)
	if err != nil {
		return false
	}
	if len(expect) != len(sum) {
		return false
	}
	return subtle.ConstantTimeCompare(expect, sum) == 1
}

func verifyLegacyPassword(stored, pw string) bool {
	if strings.Contains(stored, "|") {
		return false
	}
	if stored == pw {
		return true
	}
	h := sha256.Sum256([]byte(pw))
	return stored == hex.EncodeToString(h[:])
}

// loginPageData 是 loginHTML 的模板数据。登录页在 SPA 之外，拿不到 /api/version，
// 所以页脚要的版本号只能在渲染时塞进来。
type loginPageData struct {
	// Version 已带 v 前缀；ldflags 没注入时为空串，此时页脚不显示版本段，
	// 不写一个假版本上去。
	Version string
	Year    int
}

/*
loginHTML 是登录页模板，设计来源：Penpot 文件 pt-tools / 页面 G Cockpit / 画板 43。

这一页不在 Vue 里，样式走 /static/style.css（那份文件带了与 theme.scss 逐字一致
的 8 套调色板副本）。<head> 里的内联脚本负责在首帧之前把 SPA 存的主题选择读出来
落到 <html> 上，所以登录页与主界面永远是同一套明暗与配色。

图标是 lucide 的 24 栅格路径，与 src/icons/lucide.ts 里同名图标逐字相同；
描边宽 1.75 是 viewBox 用户单位的常数，浏览器按 viewBox 缩放时会自己按比例收，
不要再乘一遍 size/24（同 PtIcon.ts 的注释）。
*/
const loginHTML = `{{define "login"}}
<!doctype html>
<html lang="zh-CN">
<head>
<meta charset="utf-8">
<title>登录 · pt-tools</title>
<meta name="viewport" content="width=device-width, initial-scale=1, viewport-fit=cover">
<link rel="icon" href="/favicon.ico" sizes="any">
<link rel="stylesheet" href="/static/style.css">
<script>
/* 首帧之前定主题：与 stores/theme.ts 的读取逻辑一一对应（含旧配色名的迁移表） */
(function () {
  var PALETTES = ['cockpit', 'atlas', 'deck', 'halo'];
  var LEGACY = { default: 'cockpit', ocean: 'cockpit', contrast: 'atlas', graphite: 'deck', emerald: 'cockpit' };
  var palette = 'cockpit';
  /* 与 stores/theme.ts 的 readMode 一致：没有存储偏好时默认明亮（TestLoginThemeScriptMatchesThemeStore 守着） */
  var mode = 'light';
  try {
    var rawPalette = localStorage.getItem('theme-style');
    if (rawPalette && PALETTES.indexOf(rawPalette) >= 0) palette = rawPalette;
    else if (rawPalette && LEGACY[rawPalette]) palette = LEGACY[rawPalette];
    var rawMode = localStorage.getItem('theme');
    if (rawMode === 'light' || rawMode === 'dark' || rawMode === 'auto') mode = rawMode;
  } catch (e) {
    /* 隐私模式下 localStorage 会抛，用默认值即可 */
  }
  var dark = mode === 'auto'
    ? (window.matchMedia ? window.matchMedia('(prefers-color-scheme: dark)').matches : true)
    : mode === 'dark';
  var root = document.documentElement;
  root.classList.add(dark ? 'dark' : 'light');
  root.setAttribute('data-theme-style', palette);
  root.style.colorScheme = dark ? 'dark' : 'light';
})();
</script>
</head>
<body class="login-page">
<div class="login-layout">
  <aside class="login-brand">
    <img class="login-brand__mark" src="/wordmark.svg" width="232" height="55" alt="pt-tools">
    <img class="login-brand__badge login-brand__badge--light" src="/logo.svg" width="52" height="52" alt="pt-tools">
    <img class="login-brand__badge login-brand__badge--dark" src="/logo-dark.svg" width="52" height="52" alt="pt-tools">
    <p class="login-brand__tagline">集中管理站点、RSS 与下载任务</p>
    <ul class="login-brand__features">
      <li class="login-feature">
        <span class="login-feature__tile" aria-hidden="true">
          <svg width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.75" stroke-linecap="round" stroke-linejoin="round"><path d="M15.914 4a1.5 1.5 0 00-2.474-1.561l-9 9A1.5 1.5 0 005.5 14h4.002a.5.5 0 01.471.666L8.086 20a1.5 1.5 0 002.475 1.56l9-9A1.5 1.5 0 0018.5 10h-3.997a.5.5 0 01-.472-.667z"/></svg>
        </span>
        <span>
          <p class="login-feature__title">RSS 自动推送</p>
          <p class="login-feature__desc">按站点规则抓取、过滤，推送到绑定的下载器</p>
        </span>
      </li>
      <li class="login-feature">
        <span class="login-feature__tile" aria-hidden="true">
          <svg width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.75" stroke-linecap="round" stroke-linejoin="round"><path d="M20 13c0 5-3.5 7.5-7.66 8.95a1 1 0 0 1-.67-.01C7.5 20.5 4 18 4 13V6a1 1 0 0 1 1-1c2 0 4.5-1.2 6.24-2.72a1.17 1.17 0 0 1 1.52 0C14.51 3.81 17 5 19 5a1 1 0 0 1 1 1z"/><path d="m9 12 2 2 4-4"/></svg>
        </span>
        <span>
          <p class="login-feature__title">磁盘与容量守门</p>
          <p class="login-feature__desc">推送前校验剩余空间与站点做种上限，失败即拒</p>
        </span>
      </li>
      <li class="login-feature">
        <span class="login-feature__tile" aria-hidden="true">
          <svg width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.75" stroke-linecap="round" stroke-linejoin="round"><path d="M14.536 21.686a.5.5 0 0 0 .937-.024l6.5-19a.496.496 0 0 0-.635-.635l-19 6.5a.5.5 0 0 0-.024.937l7.93 3.18a2 2 0 0 1 1.112 1.11z"/><path d="m21.854 2.147-10.94 10.939"/></svg>
        </span>
        <span>
          <p class="login-feature__title">ChatOps 双向指令</p>
          <p class="login-feature__desc">Telegram / 企业微信 等通道收发与操作审计</p>
        </span>
      </li>
    </ul>
    <p class="login-brand__foot">{{if .Version}}{{.Version}} · {{end}}单用户模式 · © {{.Year}} pt-tools</p>
  </aside>

  <main class="login-main">
    <div class="login-card">
      <p class="login-eyebrow">PT TOOLS</p>
      <h1 class="login-title">欢迎登录</h1>
      <p class="login-subtitle">集中管理站点、RSS 与下载任务</p>

      <div id="loginAlert" class="login-alert" role="alert">
        <svg id="loginAlertDang" class="login-alert__icon" width="17" height="17" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.75" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><circle cx="12" cy="12" r="10"/><line x1="12" x2="12" y1="8" y2="12"/><line x1="12" x2="12.01" y1="16" y2="16"/></svg>
        <svg id="loginAlertWarn" class="login-alert__icon" width="17" height="17" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.75" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true" hidden><path d="m21.73 18-8-14a2 2 0 0 0-3.48 0l-8 14A2 2 0 0 0 4 21h16a2 2 0 0 0 1.73-3"/><path d="M12 9v4"/><path d="M12 17h.01"/></svg>
        <span id="loginAlertText"></span>
      </div>

      <form id="loginForm" method="post" class="login-form">
        <div class="login-field">
          <label class="login-label" for="username">用户名<span class="login-label__req" aria-hidden="true">*</span></label>
          <div class="login-input">
            <svg class="login-input__icon" width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.75" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M19 21v-2a4 4 0 0 0-4-4H9a4 4 0 0 0-4 4v2"/><circle cx="12" cy="7" r="4"/></svg>
            <input id="username" name="username" value="admin" required autocomplete="username" placeholder="用户名">
          </div>
        </div>

        <div class="login-field">
          <label class="login-label" for="password">密码<span class="login-label__req" aria-hidden="true">*</span></label>
          <div class="login-input login-input--pass">
            <svg class="login-input__icon" width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.75" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><rect width="18" height="11" x="3" y="11" rx="2" ry="2"/><path d="M7 11V7a5 5 0 0 1 10 0v4"/></svg>
            <input id="password" name="password" type="password" required autocomplete="current-password" placeholder="密码">
            <button type="button" class="login-reveal" data-for="password" aria-label="显示密码">
              <svg data-eye="on" width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.75" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M2.062 12.348a1 1 0 0 1 0-.696 10.75 10.75 0 0 1 19.876 0 1 1 0 0 1 0 .696 10.75 10.75 0 0 1-19.876 0"/><circle cx="12" cy="12" r="3"/></svg>
              <svg data-eye="off" width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.75" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true" hidden><path d="M10.733 5.076a10.744 10.744 0 0 1 11.205 6.575 1 1 0 0 1 0 .696 10.747 10.747 0 0 1-1.444 2.49"/><path d="M14.084 14.158a3 3 0 0 1-4.242-4.242"/><path d="M17.479 17.499a10.75 10.75 0 0 1-15.417-5.151 1 1 0 0 1 0-.696 10.75 10.75 0 0 1 4.446-5.143"/><path d="m2 2 20 20"/></svg>
            </button>
          </div>
        </div>

        <button id="loginSubmit" type="submit" class="login-button">登录</button>
      </form>

      <p class="login-foot">首次登录的初始账号见安装文档；登录后请立刻在「修改密码」里更换。</p>
    </div>
  </main>
</div>
<script>
(function () {
  var form = document.getElementById('loginForm');
  var submit = document.getElementById('loginSubmit');
  var box = document.getElementById('loginAlert');
  var boxText = document.getElementById('loginAlertText');
  var iconDang = document.getElementById('loginAlertDang');
  var iconWarn = document.getElementById('loginAlertWarn');

  /* 画板 43 的两个失败态：用户不存在走 warn + triangle-alert，其余走 dang + circle-alert。
     后端返回的是纯文本，除这两条以外原样显示（例如「用户名或密码为空」）。 */
  function showError(raw) {
    var msg = (raw || '').trim();
    var missing = msg.indexOf('用户不存在') >= 0;
    if (msg === '' || msg === '密码错误') msg = '用户名或密码错误';
    boxText.textContent = msg;
    if (missing) box.classList.add('login-alert--warn');
    else box.classList.remove('login-alert--warn');
    /* 两枚图标都是 <svg>：SVGElement 没有 hidden 这个 IDL 属性，赋值 .hidden 不会改特性，
       必须直接切 hidden 特性（style.css 里有 svg[hidden] { display: none } 兜着） */
    iconDang.toggleAttribute('hidden', missing);
    iconWarn.toggleAttribute('hidden', !missing);
    box.classList.add('is-open');
  }

  Array.prototype.forEach.call(document.querySelectorAll('.login-reveal'), function (btn) {
    btn.addEventListener('click', function () {
      var input = document.getElementById(btn.getAttribute('data-for'));
      var reveal = input.type === 'password';
      input.type = reveal ? 'text' : 'password';
      btn.setAttribute('aria-label', reveal ? '隐藏密码' : '显示密码');
      btn.querySelector('[data-eye="on"]').toggleAttribute('hidden', reveal);
      btn.querySelector('[data-eye="off"]').toggleAttribute('hidden', !reveal);
      input.focus();
    });
  });

  form.addEventListener('submit', function (e) {
    e.preventDefault();
    box.classList.remove('is-open');
    submit.disabled = true;
    fetch('/login', { method: 'POST', body: new FormData(form) })
      .then(function (r) {
        if (r.ok) {
          location.href = '/';
          return null;
        }
        return r.text().then(showError);
      })
      .catch(function (err) {
        showError('登录失败：' + ((err && err.message) || '网络不可达'));
      })
      .then(function () {
        submit.disabled = false;
      });
  });
})();
</script>
</body>
</html>{{end}}`

// globalSettingsView 是 GET /api/global 的返回，去掉新版不再读写的两项：竞争度原来的检查间隔
// （v16 起跟着自动删种的间隔）与全局的免费结束自动删除（v17 起每条 RSS 自己选）。两列留在库里给回退到旧版用。
// 外层同名的 JSON 键盖过内嵌结构里的，nil 时 omitempty 不输出。
type globalSettingsView struct {
	models.SettingsGlobal
	PeerRatioIntervalMin *struct{} `json:"peer_ratio_interval_min,omitempty"`
	AutoDeleteOnFreeEnd  *struct{} `json:"auto_delete_on_free_end,omitempty"`
}

// JSON APIs
func (s *Server) apiGlobal(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		store := core.NewConfigStore(global.GlobalDB)
		gs, err := store.GetGlobalSettings()
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		writeJSON(w, globalSettingsView{SettingsGlobal: gs})
	case http.MethodPost:
		var req struct {
			DefaultIntervalMinutes int32   `json:"default_interval_minutes"`
			DefaultInterval        int64   `json:"default_interval"`
			DownloadDir            string  `json:"download_dir"`
			DownloadLimitEnabled   bool    `json:"download_limit_enabled"`
			DownloadSpeedLimit     int     `json:"download_speed_limit"`
			TorrentSizeGB          int     `json:"torrent_size_gb"`
			TorrentMinSizeGB       int     `json:"torrent_min_size_gb"`
			MinFreeMinutes         int     `json:"min_free_minutes"`
			AutoStart              bool    `json:"auto_start"`
			CleanupEnabled         bool    `json:"cleanup_enabled"`
			CleanupIntervalMin     int     `json:"cleanup_interval_min"`
			CleanupScope           string  `json:"cleanup_scope"`
			CleanupScopeTags       string  `json:"cleanup_scope_tags"`
			CleanupRemoveData      bool    `json:"cleanup_remove_data"`
			CleanupConditionMode   string  `json:"cleanup_condition_mode"`
			CleanupMaxSeedTimeH    int     `json:"cleanup_max_seed_time_h"`
			CleanupMinRatio        float64 `json:"cleanup_min_ratio"`
			CleanupMaxInactiveH    int     `json:"cleanup_max_inactive_h"`
			CleanupSlowSeedTimeH   int     `json:"cleanup_slow_seed_time_h"`
			CleanupSlowMaxRatio    float64 `json:"cleanup_slow_max_ratio"`
			CleanupDelFreeExpired  bool    `json:"cleanup_del_free_expired"`
			CleanupDiskProtect     bool    `json:"cleanup_disk_protect"`
			CleanupEmergency       bool    `json:"cleanup_emergency"`
			CleanupMinDiskSpaceGB  float64 `json:"cleanup_min_disk_space_gb"`
			CleanupProtectDL       bool    `json:"cleanup_protect_dl"`
			CleanupProtectHR       bool    `json:"cleanup_protect_hr"`
			CleanupMinRetainH      int     `json:"cleanup_min_retain_h"`
			CleanupProtectTags     string  `json:"cleanup_protect_tags"`
			FreeEndAdvanceMinutes  int     `json:"free_end_advance_minutes"`
			PeerRatioEnabled       bool    `json:"peer_ratio_enabled"`
			PeerRatioMaxSL         float64 `json:"peer_ratio_max_sl"`
			PeerRatioRemoveData    bool    `json:"peer_ratio_remove_data"`
			DefaultFilterMode      string  `json:"default_filter_mode"`
			DefaultEnabled         *bool   `json:"default_enabled"`
			RetainHours            *int    `json:"retain_hours"`
			MaxRetry               *int    `json:"max_retry"`
			DefaultConcurrency     *int32  `json:"default_concurrency"`
			// 刷流额外保留空间（GB）：没带时不改
			BrushDiskHeadroomGB *float64 `json:"brush_disk_headroom_gb"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		if req.DefaultIntervalMinutes == 0 && req.DefaultInterval > 0 {
			req.DefaultIntervalMinutes = int32(req.DefaultInterval / int64(time.Minute))
		}
		if req.DefaultIntervalMinutes < models.MinIntervalMinutes {
			req.DefaultIntervalMinutes = models.MinIntervalMinutes
		}
		if strings.TrimSpace(req.DownloadDir) == "" {
			http.Error(w, "下载目录不能为空", http.StatusBadRequest)
			return
		}
		// 下界必须严格小于上界，否则配置生效后所有种子都会被拦下，且现象隐晦。
		if req.TorrentMinSizeGB < 0 || req.TorrentSizeGB < 0 {
			http.Error(w, "种子大小限制不能为负数", http.StatusBadRequest)
			return
		}
		if req.TorrentMinSizeGB > 0 && req.TorrentSizeGB > 0 && req.TorrentMinSizeGB >= req.TorrentSizeGB {
			http.Error(w, "最小种子大小必须小于最大种子大小", http.StatusBadRequest)
			return
		}
		if v := req.BrushDiskHeadroomGB; v != nil && (math.IsNaN(*v) || *v < 0 || *v > models.MaxBrushDiskHeadroomGB) {
			http.Error(w, fmt.Sprintf("刷流额外保留空间要在 0 到 %.0f GB 之间", models.MaxBrushDiskHeadroomGB), http.StatusBadRequest)
			return
		}
		req.FreeEndAdvanceMinutes = max(0, min(req.FreeEndAdvanceMinutes, 60))
		gs := models.SettingsGlobal{
			DefaultIntervalMinutes: req.DefaultIntervalMinutes,
			DownloadDir:            req.DownloadDir,
			DownloadLimitEnabled:   req.DownloadLimitEnabled,
			DownloadSpeedLimit:     req.DownloadSpeedLimit,
			TorrentSizeGB:          req.TorrentSizeGB,
			TorrentMinSizeGB:       req.TorrentMinSizeGB,
			MinFreeMinutes:         req.MinFreeMinutes,
			AutoStart:              req.AutoStart,
			CleanupEnabled:         req.CleanupEnabled,
			CleanupIntervalMin:     req.CleanupIntervalMin,
			CleanupScope:           req.CleanupScope,
			CleanupScopeTags:       req.CleanupScopeTags,
			CleanupRemoveData:      req.CleanupRemoveData,
			CleanupConditionMode:   req.CleanupConditionMode,
			CleanupMaxSeedTimeH:    req.CleanupMaxSeedTimeH,
			CleanupMinRatio:        req.CleanupMinRatio,
			CleanupMaxInactiveH:    req.CleanupMaxInactiveH,
			CleanupSlowSeedTimeH:   req.CleanupSlowSeedTimeH,
			CleanupSlowMaxRatio:    req.CleanupSlowMaxRatio,
			CleanupDelFreeExpired:  req.CleanupDelFreeExpired,
			CleanupDiskProtect:     req.CleanupDiskProtect,
			CleanupEmergency:       req.CleanupEmergency,
			CleanupMinDiskSpaceGB:  req.CleanupMinDiskSpaceGB,
			CleanupProtectDL:       req.CleanupProtectDL,
			CleanupProtectHR:       req.CleanupProtectHR,
			CleanupMinRetainH:      req.CleanupMinRetainH,
			CleanupProtectTags:     req.CleanupProtectTags,
			FreeEndAdvanceMinutes:  req.FreeEndAdvanceMinutes,
			PeerRatioEnabled:       req.PeerRatioEnabled,
			PeerRatioMaxSL:         req.PeerRatioMaxSL,
			PeerRatioRemoveData:    req.PeerRatioRemoveData,
			DefaultFilterMode:      models.NormalizeFilterMode(models.FilterMode(req.DefaultFilterMode)),
		}
		patch := &core.GlobalSettingsPatch{
			DefaultEnabled:      req.DefaultEnabled,
			RetainHours:         req.RetainHours,
			MaxRetry:            req.MaxRetry,
			DefaultConcurrency:  req.DefaultConcurrency,
			BrushDiskHeadroomGB: req.BrushDiskHeadroomGB,
		}
		if err := s.store.SaveGlobalSettingsWithPatch(gs, patch); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		// 异步重新加载并触发任务重启，让 API 快速返回（计入后台任务：测试等它结束再清理临时目录）
		s.goBackground(func() {
			cfg, _ := s.store.Load()
			if cfg != nil {
				global.GetSlogger().Info("[Config] 异步重载配置...")
				s.mgr.Reload(cfg)
				global.GetSlogger().Info("[Config] 配置重载完成")
			}
		})
		writeJSON(w, map[string]string{"status": "ok"})
	default:
		w.WriteHeader(http.StatusMethodNotAllowed)
	}
}

// qbitSettingsResponse 是 /api/qbit 的 GET 响应：字段与 models.QbitSettings 相同，密码留空，用 has_password 表示是否已设置。
type qbitSettingsResponse struct {
	ID          uint      `json:"id"`
	Enabled     bool      `json:"enabled"`
	URL         string    `json:"url"`
	User        string    `json:"user"`
	Password    string    `json:"password"`
	HasPassword bool      `json:"has_password"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

func (s *Server) apiQbit(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		store := core.NewConfigStore(global.GlobalDB)
		qb, err := store.GetQbitSettings()
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		// 不回传下载器密码，只告诉调用方是否已经设置过。
		writeJSON(w, qbitSettingsResponse{
			ID:          qb.ID,
			Enabled:     qb.Enabled,
			URL:         qb.URL,
			User:        qb.User,
			Password:    "",
			HasPassword: qb.Password != "",
			CreatedAt:   qb.CreatedAt,
			UpdatedAt:   qb.UpdatedAt,
		})
	case http.MethodPost:
		var qb models.QbitSettings
		if err := json.NewDecoder(r.Body).Decode(&qb); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		// GET 不再返回密码，提交空密码表示沿用已保存的密码。
		if qb.Password == "" {
			if cur, err := s.store.GetQbitSettings(); err == nil {
				qb.Password = cur.Password
			}
		}
		if err := s.store.SaveQbitSettings(qb); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		// 异步重新加载并触发任务重启，让 API 快速返回（计入后台任务：测试等它结束再清理临时目录）
		s.goBackground(func() {
			cfg, _ := s.store.Load()
			if cfg != nil {
				global.GetSlogger().Info("[Qbit] 异步重载配置...")
				s.mgr.Reload(cfg)
				global.GetSlogger().Info("[Qbit] 配置重载完成")
			}
		})
		writeJSON(w, map[string]string{"status": "ok"})
	default:
		w.WriteHeader(http.StatusMethodNotAllowed)
	}
}

type SiteConfigResponse struct {
	Enabled            *bool   `json:"enabled"`
	AuthMethod         string  `json:"auth_method"`
	Cookie             string  `json:"cookie,omitempty"`
	CookieEncrypted    string  `json:"cookie_encrypted,omitempty"`
	HasCookie          bool    `json:"has_cookie"`
	CookieFieldVisible bool    `json:"cookie_field_visible"`
	APIKey             string  `json:"api_key"`
	APIUrl             string  `json:"api_url"`
	Passkey            string  `json:"passkey"`
	UploadLimitKBs     int     `json:"upload_limit_kbs"`
	DownloadLimitKBs   int     `json:"download_limit_kbs"`
	SeedingCapacityGB  float64 `json:"seeding_capacity_gb"`
	HRSite             bool    `json:"hr_site"`
	HRMarkOnly         bool    `json:"hr_mark_only"`
	HRSeedTimeH        int     `json:"hr_seed_time_h"`
	// HRUploadRatio 是「H&R 上传量达标」（#542）：下完以后上传量达到体积的这么多倍也算 H&R 达标，0 是不用
	HRUploadRatio float64 `json:"hr_upload_ratio"`
	// HRRuleBuiltin：站点定义里已经写了 H&R 做种时长，用户填的 HRSeedTimeH 只在定义算不出时才用
	HRRuleBuiltin     bool               `json:"hr_rule_builtin"`
	RSS               []models.RSSConfig `json:"rss"`
	URLs              []string           `json:"urls,omitempty"`
	WebURL            string             `json:"web_url,omitempty"`
	Unavailable       bool               `json:"unavailable,omitempty"`
	UnavailableReason string             `json:"unavailable_reason,omitempty"`
	IsBuiltin         bool               `json:"is_builtin"`
	// PreferredURL 是首选地址（#1001）：URLs 里的一个，空串是用第一个
	PreferredURL string `json:"preferred_url"`
}

func (s *Server) apiSites(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		sites, err := s.store.ListSites()
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		defRegistry := v2.GetDefinitionRegistry()
		result := make(map[models.SiteGroup]SiteConfigResponse)
		var sitesToDisable []models.SiteGroup
		for sg, sc := range sites {
			resp := SiteConfigResponse{
				Enabled:           sc.Enabled,
				AuthMethod:        sc.AuthMethod,
				Cookie:            "",
				CookieEncrypted:   "",
				HasCookie:         strings.TrimSpace(sc.Cookie) != "",
				APIKey:            sc.APIKey,
				APIUrl:            sc.APIUrl,
				Passkey:           sc.Passkey,
				UploadLimitKBs:    sc.UploadLimitKBs,
				DownloadLimitKBs:  sc.DownloadLimitKBs,
				SeedingCapacityGB: sc.SeedingCapacityGB,
				HRMarkOnly:        sc.HRMarkOnly != nil && *sc.HRMarkOnly,
				HRSeedTimeH:       sc.HRSeedTimeH,
				HRUploadRatio:     sc.HRUploadRatio,
				PreferredURL:      sc.PreferredURL,
				RSS:               sc.RSS,
			}
			if def, ok := defRegistry.Get(string(sg)); ok {
				resp.HRSite = def.HREnabled
				resp.HRRuleBuiltin = def.HasHRSeedTimeRule()
				resp.URLs = def.URLs
				resp.WebURL = def.WebURL
				resp.Unavailable = def.Unavailable
				resp.UnavailableReason = def.UnavailableReason
				resp.IsBuiltin = true
				if def.Unavailable {
					f := false
					resp.Enabled = &f
					if sc.Enabled != nil && *sc.Enabled {
						sitesToDisable = append(sitesToDisable, sg)
					}
				}
			}
			result[sg] = resp
		}
		if len(sitesToDisable) > 0 {
			s.goBackground(func() { s.disableUnavailableSites(sitesToDisable) })
		}
		writeJSON(w, result)
	case http.MethodDelete:
		name := r.URL.Query().Get("name")
		if name == "" {
			http.Error(w, "缺少站点名称", http.StatusBadRequest)
			return
		}
		global.GetSlogger().Infof("[Site] 删除站点: name=%s", name)
		if err := s.store.DeleteSite(name); err != nil {
			global.GetSlogger().Errorf("[Site] 删除站点失败: name=%s, err=%v", name, err)
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		global.GetSlogger().Infof("[Site] 站点删除成功: name=%s", name)
		// 异步重新加载并触发任务重启，让 API 快速返回（计入后台任务：测试等它结束再清理临时目录）
		s.goBackground(func() {
			// 刷新 UserInfoService 站点注册
			if err := RefreshSiteRegistrations(s.store); err != nil {
				global.GetSlogger().Warnf("[Site] 刷新站点注册失败: %v", err)
			}
			cfg, _ := s.store.Load()
			if cfg != nil {
				global.GetSlogger().Info("[Site] 异步重载配置...")
				s.mgr.Reload(cfg)
				global.GetSlogger().Info("[Site] 配置重载完成")
			}
		})
		writeJSON(w, map[string]string{"status": "ok"})
	default:
		w.WriteHeader(http.StatusMethodNotAllowed)
	}
}

// disableUnavailableSites 关掉站点定义标为不可用的站点。只改启用开关，凭证和其他配置都保留，
// 站点恢复可用后重新启用即可。
func (s *Server) disableUnavailableSites(sites []models.SiteGroup) {
	for _, sg := range sites {
		if err := s.store.SetSiteEnabled(sg, false); err != nil {
			global.GetSlogger().Warnf("[Site] 禁用不可用站点失败: %s, err=%v", sg, err)
			continue
		}
		global.GetSlogger().Infof("[Site] 已自动禁用不可用站点: %s", sg)
	}
	cfg, _ := s.store.Load()
	if cfg != nil {
		s.mgr.Reload(cfg)
	}
}

func (s *Server) apiSiteDetail(w http.ResponseWriter, r *http.Request) {
	name := strings.TrimPrefix(r.URL.Path, "/api/sites/")
	// 拦截 RESTful 形态的 login-state 子路径：/api/sites/{name}/login-state[/{action}]
	// 转发到既有的 login-state 处理器，保持与 apiSiteLoginStateRouter 行为一致（siteName 原样传递）。
	if siteName, ok := strings.CutSuffix(name, "/attendance"); ok && siteName != "" && !strings.Contains(siteName, "/") {
		s.handleSiteAttendance(w, r, siteName)
		return
	}
	if idx := strings.Index(name, "/login-state"); idx >= 0 {
		siteName := name[:idx]
		action := strings.TrimPrefix(name[idx:], "/login-state")
		switch action {
		case "":
			s.handleLoginStateGet(w, r, siteName)
		case "/probe":
			s.handleLoginStateProbe(w, r, siteName)
		case "/test-reminder":
			s.handleLoginStateTestReminder(w, r, siteName)
		case "/config":
			s.handleLoginStateConfigUpdate(w, r, siteName)
		default:
			writeJSONError(w, "未知操作", http.StatusNotFound)
		}
		return
	}
	registry := v2.GetGlobalSiteRegistry()
	if _, ok := registry.Get(strings.ToLower(name)); !ok {
		w.WriteHeader(http.StatusNotFound)
		return
	}
	sg := models.SiteGroup(strings.ToLower(name))
	switch r.Method {
	case http.MethodGet:
		sc, err := s.store.GetSiteConf(sg)
		if err != nil {
			http.Error(w, err.Error(), http.StatusNotFound)
			return
		}
		resp := SiteConfigResponse{
			Enabled:            sc.Enabled,
			AuthMethod:         sc.AuthMethod,
			Cookie:             "",
			CookieEncrypted:    "",
			HasCookie:          strings.TrimSpace(sc.Cookie) != "",
			CookieFieldVisible: true,
			APIKey:             sc.APIKey,
			APIUrl:             sc.APIUrl,
			Passkey:            sc.Passkey,
			UploadLimitKBs:     sc.UploadLimitKBs,
			DownloadLimitKBs:   sc.DownloadLimitKBs,
			SeedingCapacityGB:  sc.SeedingCapacityGB,
			HRMarkOnly:         sc.HRMarkOnly != nil && *sc.HRMarkOnly,
			HRSeedTimeH:        sc.HRSeedTimeH,
			HRUploadRatio:      sc.HRUploadRatio,
			PreferredURL:       sc.PreferredURL,
			RSS:                sc.RSS,
		}
		defRegistry := v2.GetDefinitionRegistry()
		if def, ok := defRegistry.Get(string(sg)); ok {
			resp.HRSite = def.HREnabled
			resp.HRRuleBuiltin = def.HasHRSeedTimeRule()
			resp.URLs = def.URLs
			resp.WebURL = def.WebURL
			resp.Unavailable = def.Unavailable
			resp.UnavailableReason = def.UnavailableReason
			resp.IsBuiltin = true
		}
		writeJSON(w, resp)
	case http.MethodPost:
		var sc models.SiteConfig
		if err := json.NewDecoder(r.Body).Decode(&sc); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		global.GetSlogger().Infof("[RSS] 保存站点配置: site=%s, rss_count=%d", name, len(sc.RSS))
		for i, r := range sc.RSS {
			global.GetSlogger().Infof("[RSS] RSS[%d]: name=%s, url=%s", i, r.Name, utils.SanitizeURL(r.URL))
		}
		if err := s.store.UpsertSiteWithRSS(sg, sc); err != nil {
			global.GetSlogger().Errorf("[RSS] 保存站点配置失败: site=%s, err=%v", name, err)
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		global.GetSlogger().Infof("[RSS] 站点配置保存成功: site=%s", name)
		address := sc.RequestBaseURL()
		s.refreshPreferredAddress(sg, &address)
		// 异步重新加载并触发任务重启，让 API 快速返回（计入后台任务：测试等它结束再清理临时目录）
		s.goBackground(func() {
			// 刷新 UserInfoService 站点注册，成功后再请求一次登录探测
			if err := RefreshSiteRegistrations(s.store); err != nil {
				global.GetSlogger().Warnf("[Site] 刷新站点注册失败: %v", err)
			} else {
				s.requestLoginProbe(string(sg))
			}
			cfg, _ := s.store.Load()
			if cfg != nil {
				global.GetSlogger().Info("[RSS] 异步重载配置...")
				s.mgr.Reload(cfg)
				global.GetSlogger().Info("[RSS] 配置重载完成")
			}
		})
		writeJSON(w, map[string]string{"status": "ok"})
	case http.MethodDelete:
		// 删除单条 RSS：通过查询参数 id 指定
		idStr := r.URL.Query().Get("id")
		if strings.TrimSpace(idStr) == "" {
			http.Error(w, "缺少 RSS id", http.StatusBadRequest)
			return
		}
		rid, convErr := strconv.ParseUint(idStr, 10, 64)
		if convErr != nil {
			http.Error(w, "RSS id 非法", http.StatusBadRequest)
			return
		}
		global.GetSlogger().Infof("[RSS] 删除 RSS: site=%s, rss_id=%d", name, rid)
		// 查找站点
		db := global.GlobalDB.DB
		var site models.SiteSetting
		if err := db.Where("name = ?", string(sg)).First(&site).Error; err != nil {
			global.GetSlogger().Errorf("[RSS] 删除 RSS 失败，站点不存在: site=%s", name)
			http.Error(w, "站点不存在", http.StatusBadRequest)
			return
		}
		// 先查询要删除的 RSS 信息用于日志
		var rssToDelete models.RSSSubscription
		if err := db.Where("site_id = ? AND id = ?", site.ID, uint(rid)).First(&rssToDelete).Error; err == nil {
			global.GetSlogger().Infof("[RSS] 删除 RSS 详情: name=%s, url=%s", rssToDelete.Name, utils.SanitizeURL(rssToDelete.URL))
		}
		// 和它与过滤规则的关联一起删；编号不是这个站点的 RSS 时什么都不删
		if err := db.Transaction(func(tx *gorm.DB) error {
			res := tx.Where("site_id = ? AND id = ?", site.ID, uint(rid)).Delete(&models.RSSSubscription{})
			if res.Error != nil || res.RowsAffected == 0 {
				return res.Error
			}
			return models.NewRSSFilterAssociationDB(tx).DeleteByRSSID(uint(rid))
		}); err != nil {
			global.GetSlogger().Errorf("[RSS] 删除 RSS 失败: site=%s, rss_id=%d, err=%v", name, rid, err)
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		global.GetSlogger().Infof("[RSS] RSS 删除成功: site=%s, rss_id=%d", name, rid)
		// 异步重新加载并触发任务重启，让 API 快速返回（计入后台任务：测试等它结束再清理临时目录）
		s.goBackground(func() {
			cfg, _ := s.store.Load()
			if cfg != nil {
				global.GetSlogger().Info("[RSS] 异步重载配置...")
				s.mgr.Reload(cfg)
				global.GetSlogger().Info("[RSS] 配置重载完成")
			}
		})
		writeJSON(w, map[string]string{"status": "deleted"})
	case http.MethodPut:
		s.updateSiteCredential(w, r, sg)
	default:
		w.WriteHeader(http.StatusMethodNotAllowed)
	}
}

func (s *Server) apiPassword(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	var body struct{ Username, Old, New string }
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, loginMaxBodyBytes)).Decode(&body); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	// 登录时会去掉口令首尾空白，这里同样处理，否则带空格的新口令永远对不上。
	// 空口令会让账号再也登录不了（登录页拒绝空口令），直接拒绝。
	newPassword := strings.TrimSpace(body.New)
	if newPassword == "" {
		http.Error(w, "新密码不能为空", http.StatusBadRequest)
		return
	}
	if len(newPassword) > maxPasswordBytes {
		http.Error(w, "新密码过长", http.StatusBadRequest)
		return
	}
	release, err := s.logins.acquireVerify(r.Context())
	if err != nil {
		http.Error(w, "请求已取消", http.StatusServiceUnavailable)
		return
	}
	u, err := s.store.GetAdmin(body.Username)
	oldOK := err == nil && u != nil && verifyPassword(u.PasswordHash, body.Old)
	if oldOK {
		u.PasswordHash = hashPassword(newPassword)
	}
	release()
	if !oldOK {
		http.Error(w, "原密码错误", http.StatusUnauthorized)
		return
	}
	if err := s.store.UpdateAdmin(u); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	// 改密码后其他浏览器、设备上的旧会话立即失效，只保留发起修改的这个会话。
	keep := ""
	if c, err := r.Cookie("session"); err == nil {
		keep = c.Value
	}
	s.sessions.removeAllExcept(keep)
	writeJSON(w, map[string]string{"status": "ok"})
}

// maxPasswordBytes 是管理员口令的长度上限。
const maxPasswordBytes = 256

// 控制接口：一键停止/启动任务
func (s *Server) apiStopAll(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	// 只停 RSS 任务：免费到期、自动删种等监控和配置热重载继续运行，「启动 RSS 任务」可以恢复。
	// StopAll 是进程退出用的最终关闭，停掉后无法再启动。
	s.mgr.StopJobs()
	writeJSON(w, map[string]string{"status": "stopped"})
}

func (s *Server) apiStartAll(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	cfg, _ := s.store.Load()
	if cfg == nil || strings.TrimSpace(cfg.Global.DownloadDir) == "" {
		http.Error(w, "配置未就绪", http.StatusBadRequest)
		return
	}
	if !cfg.Global.AutoStart {
		// manual start: allow request to control start
	}
	s.mgr.StartAll(cfg)
	writeJSON(w, map[string]string{"status": "started"})
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(v)
}

// static assets
//
//go:embed static/* static/dist/* static/dist/assets/*
var staticFS embed.FS

func mustSub(fsys embed.FS, dir string) fs.FS {
	sub, err := fs.Sub(fsys, dir)
	if err != nil {
		panic(err)
	}
	return sub
}

// 任务列表 API：分页、过滤、搜索、排序
func (s *Server) apiTasks(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query().Get("q")
	site := r.URL.Query().Get("site")
	sort := r.URL.Query().Get("sort")
	downloaded := r.URL.Query().Get("downloaded") == "1"
	pushed := r.URL.Query().Get("pushed") == "1"
	expired := r.URL.Query().Get("expired") == "1"
	page := 1
	size := 20
	if p := r.URL.Query().Get("page"); p != "" {
		if v, err := strconv.Atoi(p); err == nil && v > 0 {
			page = v
		}
	}
	if ssz := r.URL.Query().Get("page_size"); ssz != "" {
		if v, err := strconv.Atoi(ssz); err == nil && v > 0 && v <= 500 {
			size = v
		}
	}
	// 简化：第一页，固定 50 条
	db := global.GlobalDB.DB
	tx := db.Model(&models.TorrentInfo{})
	if site != "" {
		tx = tx.Where("site_name = ?", site)
	}
	if q != "" {
		like := "%" + q + "%"
		tx = tx.Where("title LIKE ? OR torrent_hash LIKE ?", like, like)
	}
	if downloaded {
		tx = tx.Where("is_downloaded = ?", true)
	}
	if pushed {
		tx = tx.Where("is_pushed = ?", true)
	}
	if expired {
		tx = tx.Where("is_expired = ?", true)
	}
	/*
	 * 优惠档位筛选（画板 16 的 chip-1「优惠: Free」）。
	 *
	 * 放在服务端而不是前端本地筛：这个接口是分页的，本地筛会让页脚的 total 与表里的行数
	 * 对不上 —— 那正是搜索页踩过的「站点命中 12 条配一张少几行的表」。
	 *
	 * 按别名集合匹配而不是按规范值等值匹配：这一列存过三代拼法（规范的 PERCENT_50、
	 * PHP 时代的 "50%"、建表默认的 normal），只认规范值会让存着 "50%" 的行在选「50%」
	 * 时静默消失。别名表与 NONE 的语义都在 models.FreeLevelAliases 里。
	 */
	if free := strings.TrimSpace(r.URL.Query().Get("free_level")); free != "" {
		vals := models.FreeLevelQueryValues(free)
		if models.CanonicalFreeLevel(free) == "NONE" {
			/* 没写过的行可能是 NULL，UPPER(NULL) 不参与 IN 比较，得单列一条 */
			tx = tx.Where("UPPER(COALESCE(free_level, '')) IN ?", vals)
		} else {
			tx = tx.Where("UPPER(free_level) IN ?", vals)
		}
	}
	var total int64
	if err := tx.Count(&total).Error; err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	switch sort {
	case "created_at_asc":
		tx = tx.Order("created_at ASC")
	default:
		tx = tx.Order("created_at DESC")
	}
	var items []models.TorrentInfo
	if err := tx.Limit(size).Offset((page - 1) * size).Find(&items).Error; err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	writeJSON(w, struct {
		Items []models.TorrentInfo `json:"items"`
		Total int64                `json:"total"`
		Page  int                  `json:"page"`
		Size  int                  `json:"page_size"`
	}{Items: items, Total: total, Page: page, Size: size})
}

// 任务计数接口：只回几个整数，供总览页的 KPI 带使用。
//
// 为什么不复用 /api/tasks：那个接口是分页列表，拿计数要请求三次、每次都带回一页行，
// 而 KPI 带要的只是「全库有多少」。三个口径都是设计稿 G 画板 10 的 KPI 格：
// 活跃任务、今日推送、免费种子。
func (s *Server) apiTaskStats(w http.ResponseWriter, r *http.Request) {
	db := global.GlobalDB.DB
	count := func(scope func(*gorm.DB) *gorm.DB) (int64, error) {
		var n int64
		err := scope(db.Model(&models.TorrentInfo{})).Count(&n).Error
		return n, err
	}

	// 活跃 = 免费期还没过：过期的种子既不会再推也不用管，不该算进「活跃」
	active, err := count(func(tx *gorm.DB) *gorm.DB {
		return tx.Where("is_expired = ?", false)
	})
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	// 今日推送按本地零点切分：用户看的是自己这一天推了多少，不是 UTC 的一天
	dayStart := time.Now().Truncate(24 * time.Hour)
	if loc := time.Now().Location(); loc != nil {
		now := time.Now()
		dayStart = time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, loc)
	}
	pushedToday, err := count(func(tx *gorm.DB) *gorm.DB {
		return tx.Where("push_time IS NOT NULL AND push_time >= ?", dayStart)
	})
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	// 免费种子只数还在免费期内的：过期的免费种子对「现在能下什么」没有意义
	free, err := count(func(tx *gorm.DB) *gorm.DB {
		return tx.Where("is_free = ? AND is_expired = ?", true, false)
	})
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	total, err := count(func(tx *gorm.DB) *gorm.DB { return tx })
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	/*
	 * 最近 7 天的按天计数。KPI 格右侧那张 48×22 柱图和任务页的「吞吐」卡都要它 ——
	 * 没有这一段就只能画「按站点的构成」，画不出「随时间的走势」。
	 * 按本地日切分，逐天一条 Count 查询：7 次 COUNT 比一次 GROUP BY 好在不依赖
	 * SQLite 的日期函数，也不受时区函数差异影响。
	 */
	type dailyRow struct {
		Date    string `json:"date"`
		Created int64  `json:"created"`
		Pushed  int64  `json:"pushed"`
		Free    int64  `json:"free"`
	}
	daily := make([]dailyRow, 0, 7)
	for i := 6; i >= 0; i-- {
		from := dayStart.AddDate(0, 0, -i)
		to := from.AddDate(0, 0, 1)
		created, err := count(func(tx *gorm.DB) *gorm.DB {
			return tx.Where("created_at >= ? AND created_at < ?", from, to)
		})
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		pushedDay, err := count(func(tx *gorm.DB) *gorm.DB {
			return tx.Where("push_time >= ? AND push_time < ?", from, to)
		})
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		freeDay, err := count(func(tx *gorm.DB) *gorm.DB {
			return tx.Where("is_free = ? AND created_at >= ? AND created_at < ?", true, from, to)
		})
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		daily = append(daily, dailyRow{
			Date:    from.Format("2006-01-02"),
			Created: created,
			Pushed:  pushedDay,
			Free:    freeDay,
		})
	}

	writeJSON(w, struct {
		Total       int64      `json:"total"`
		Active      int64      `json:"active"`
		PushedToday int64      `json:"pushedToday"`
		Free        int64      `json:"free"`
		Daily       []dailyRow `json:"daily"`
	}{Total: total, Active: active, PushedToday: pushedToday, Free: free, Daily: daily})
}

// 过滤规则命中数：哪条规则真的把种子下下来了。
//
// 已推送的按 PushedFilterRuleID（把它推进下载器的规则，推送时记下）计；没推送的按 FilterRuleID（RSS 最近一次判断命中的规则）。
// FilterRuleID 每轮刷新，免费结束或规则改了以后会变，已推送的不能按它数。
// 规则列表接口回的是 []FilterRule，不好塞这个额外字段，于是单独开一个只回计数的接口。
func (s *Server) apiFilterRuleHits(w http.ResponseWriter, r *http.Request) {
	type row struct {
		FilterRuleID uint  `json:"filter_rule_id"`
		Hits         int64 `json:"hits"`
	}
	var rows []row
	const rule = "CASE WHEN is_pushed = 1 THEN pushed_filter_rule_id ELSE filter_rule_id END"
	err := global.GlobalDB.DB.Model(&models.TorrentInfo{}).
		Select(rule + " AS filter_rule_id, COUNT(*) AS hits").
		Where(rule + " IS NOT NULL").
		Group(rule).
		Scan(&rows).Error
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	hits := make(map[string]int64, len(rows))
	for _, it := range rows {
		hits[strconv.FormatUint(uint64(it.FilterRuleID), 10)] = it.Hits
	}
	writeJSON(w, struct {
		Hits map[string]int64 `json:"hits"`
	}{Hits: hits})
}

// lumberjackBackupRe 认 lumberjack 轮转出来的备份：<名>-2006-01-02T15-04-05.000.log，压缩后再带 .gz。
//
// 不能用「不是 all.log 就是备份」：日志器同时写 all / debug / info / error 四个基础文件
// （config/zap.go），它们都是正在写的文件，清理程序也把它们列为受保护。之前那样判，
// 新装的机器上「轮转归档」就显示 3 份，页面还说清理会删掉它们。
var lumberjackBackupRe = regexp.MustCompile(`^[\w.-]+-\d{4}-\d{2}-\d{2}T\d{2}-\d{2}-\d{2}\.\d{3}\.log(\.gz)?$`)

// 日志目录清单：当前文件加轮转备份。
//
// 画板 29 的左栏要「文件清单」与「归档」两张卡，而日志是 lumberjack 轮转的 ——
// 目录里除了 all.log 还有一串带时间戳的备份。这个接口只读目录，不读内容。
func (s *Server) apiLogFiles(w http.ResponseWriter, r *http.Request) {
	homeDir, _ := os.UserHomeDir()
	dir := filepath.Join(homeDir, models.WorkDir, config.DefaultZapConfig.Directory)
	type fileRow struct {
		Name     string `json:"name"`
		Size     int64  `json:"size"`
		ModTime  int64  `json:"mod_time"`
		Rotated  bool   `json:"rotated"`
		IsActive bool   `json:"is_active"`
	}
	// 目录在不在，回的都是这一份结构：保留策略来自日志配置、与目录无关，
	// 前端靠它显示「保留最近 N 份、M 天」，缺了就成了「保留最近 份、 天」。
	type logFilesResponse struct {
		Dir        string    `json:"dir"`
		Files      []fileRow `json:"files"`
		MaxAge     int       `json:"max_age"`
		MaxBackups int       `json:"max_backups"`
	}
	resp := logFilesResponse{
		Dir:        dir,
		Files:      []fileRow{},
		MaxAge:     config.DefaultZapConfig.MaxAge,
		MaxBackups: config.DefaultZapConfig.MaxBackups,
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		// 目录还没建起来（一条日志都没写过）不是错误，回空清单
		if os.IsNotExist(err) {
			writeJSON(w, resp)
			return
		}
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	files := make([]fileRow, 0, len(entries))
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		info, err := e.Info()
		if err != nil {
			continue
		}
		name := e.Name()
		// lumberjack 的备份名是 <base>-<时间戳>.log，当前文件没有时间戳那一段。
		// IsActive 只标页面 tail 的那一个（all.log）；debug / info / error.log 同样是正在写的基础文件，
		// 既不是「当前显示」也不是「轮转备份」。
		active := name == "all.log"
		files = append(files, fileRow{
			Name:     name,
			Size:     info.Size(),
			ModTime:  info.ModTime().Unix(),
			Rotated:  lumberjackBackupRe.MatchString(name),
			IsActive: active,
		})
	}
	sort.Slice(files, func(i, j int) bool { return files[i].ModTime > files[j].ModTime })
	resp.Files = files
	writeJSON(w, resp)
}

// 日志查看接口：最多返回 5000 行，实时读取当前日志文件
func (s *Server) apiLogs(w http.ResponseWriter, r *http.Request) {
	homeDir, _ := os.UserHomeDir()
	logPath := filepath.Join(homeDir, models.WorkDir, config.DefaultZapConfig.Directory, "all.log")
	f, err := os.Open(logPath)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	defer f.Close()
	// 读取最后 5000 行（简化：读取整个文件并截取末尾）
	b, err := io.ReadAll(f)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	content := string(b)
	linesAll := strings.Split(content, "\n")
	truncated := false
	lines := linesAll
	if len(linesAll) > 5000 {
		truncated = true
		lines = linesAll[len(linesAll)-5000:]
	}
	type out struct {
		Lines     []string `json:"lines"`
		Path      string   `json:"path"`
		Truncated bool     `json:"truncated"`
	}
	writeJSON(w, out{Lines: lines, Path: logPath, Truncated: truncated})
}

// 已弃用：服务端模板 password，改为单页前端表单
