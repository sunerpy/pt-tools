package web

import (
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/sunerpy/pt-tools/global"
	"github.com/sunerpy/pt-tools/internal/guard"
	"github.com/sunerpy/pt-tools/web/middleware"
)

// App API v1 的分享率保护：GET /guard 看各站点的状态，POST /guard/{site}/resume 手动恢复一个已触发的站点。
// 设置只在网页上改；72 小时的样本走势也只在网页的接口里（GET /api/ratio-guard）。

// AppGuardStatus 是 GET /guard 的回应：保护开着没有、已触发的站点数与各站点的状态（已触发的在前）。
type AppGuardStatus struct {
	Enabled bool           `json:"enabled"`
	Tripped int            `json:"tripped"`
	Sites   []AppGuardSite `json:"sites"`
}

// AppGuardSite 是一个站点的保护状态。时间是 Unix 秒。
type AppGuardSite struct {
	Site string `json:"site"`
	Name string `json:"name"`
	// State 是 ok 或 tripped；Signal（billable、ratio_drop）、SignalLabel、Reason、TrippedAt、Metrics 只在 tripped 时有
	State       string           `json:"state"`
	Signal      string           `json:"signal,omitempty"`
	SignalLabel string           `json:"signal_label,omitempty"`
	Reason      string           `json:"reason,omitempty"`
	TrippedAt   *int64           `json:"tripped_at,omitempty"`
	Metrics     *AppGuardMetrics `json:"metrics,omitempty"`
	ResumedAt   *int64           `json:"resumed_at,omitempty"`
	ResumedBy   string           `json:"resumed_by,omitempty"`
	// Disabled 是站点设置里关掉了保护；Active 是有下载入口（按间隔刷新、检测）
	Disabled bool `json:"disabled"`
	Active   bool `json:"active"`
	// Paused 是保护暂停着的种子数，PausePending 是还没暂停成的，ResumePending 是恢复以后还没开始成的
	Paused        int            `json:"paused"`
	PausePending  int            `json:"pause_pending"`
	ResumePending int            `json:"resume_pending"`
	LastSampleAt  *int64         `json:"last_sample_at,omitempty"`
	LastCheck     *AppGuardCheck `json:"last_check,omitempty"`
}

// AppGuardMetrics 是一次评估的数据（触发时的，或者最近一次检测的）。大小是字节，分享率在下载量为 0 时是 -1。
type AppGuardMetrics struct {
	WindowHours      int      `json:"window_hours"`
	BaselineAt       *int64   `json:"baseline_at,omitempty"`
	At               int64    `json:"at"`
	BilledBytes      int64    `json:"billed_bytes"`
	ExpectedBytes    int64    `json:"expected_bytes"`
	UnexplainedBytes int64    `json:"unexplained_bytes"`
	RatioBefore      float64  `json:"ratio_before"`
	RatioNow         float64  `json:"ratio_now"`
	RatioAdjusted    float64  `json:"ratio_adjusted"`
	DropPct          float64  `json:"drop_pct"`
	ThresholdBytes   int64    `json:"threshold_bytes"`
	ThresholdPct     float64  `json:"threshold_pct"`
	LedgerPartial    bool     `json:"ledger_partial"`
	Missing          []string `json:"missing,omitempty"`
	PartialJudged    bool     `json:"partial_judged"`
}

// AppGuardCheck 是最近一次检测：判断了没有，没判断时 Skip 写明原因。
type AppGuardCheck struct {
	At        int64            `json:"at"`
	Evaluated bool             `json:"evaluated"`
	Skip      string           `json:"skip,omitempty"`
	Signal    string           `json:"signal,omitempty"`
	Reason    string           `json:"reason,omitempty"`
	Metrics   *AppGuardMetrics `json:"metrics,omitempty"`
}

// AppGuardResume 是 POST /guard/{site}/resume 的请求体（可以不带）。ResumeTorrents 没给时按 true：同时开始保护暂停的种子。
type AppGuardResume struct {
	ResumeTorrents *bool `json:"resume_torrents"`
}

// AppGuardResumeResult 是恢复的结果：Resumed 读回确认已开始，Pending 还没开始成（之后自动重试），Gone 已不在下载器里，
// Kept 选了不恢复、保持暂停。
type AppGuardResumeResult struct {
	Site           string `json:"site"`
	ResumeTorrents bool   `json:"resume_torrents"`
	Resumed        int    `json:"resumed"`
	Pending        int    `json:"pending"`
	Gone           int    `json:"gone"`
	Kept           int    `json:"kept"`
	Message        string `json:"message"`
}

// appRatioGuard 是分享率保护；没装时回 503。
func (s *Server) appRatioGuard(w http.ResponseWriter) (*guard.Guard, bool) {
	if s == nil || s.ratioGuard == nil {
		appError(w, http.StatusServiceUnavailable, "unavailable", "分享率保护没有启动")
		return nil, false
	}
	return s.ratioGuard, true
}

func appUnix(t time.Time) *int64 {
	return unixPtr(&t)
}

func appGuardMetrics(m *guard.Metrics) *AppGuardMetrics {
	if m == nil {
		return nil
	}
	return &AppGuardMetrics{
		WindowHours: m.WindowHours, BaselineAt: appUnix(m.BaselineAt), At: m.At.Unix(),
		BilledBytes: m.BilledBytes, ExpectedBytes: m.ExpectedBytes, UnexplainedBytes: m.UnexplainedBytes,
		RatioBefore: m.RatioBefore, RatioNow: m.RatioNow, RatioAdjusted: m.RatioAdjusted, DropPct: m.DropPct,
		ThresholdBytes: m.ThresholdBytes, ThresholdPct: m.ThresholdPct,
		LedgerPartial: m.LedgerPartial, Missing: m.Missing, PartialJudged: m.PartialJudged,
	}
}

// resumedChannel 只取恢复人的通道部分（web、api_token、remote_device、ChatOps 通道）：
// 网页登录用户名、令牌与设备编号不经 App API 给出。
func resumedChannel(by string) string {
	channel, _, _ := strings.Cut(by, ":")
	return channel
}

func appGuardSiteView(st guard.SiteStatus) AppGuardSite {
	v := AppGuardSite{
		Site: st.Site, Name: st.Name, State: st.State, Signal: st.Signal, SignalLabel: st.SignalLabel, Reason: st.Reason,
		TrippedAt: unixPtr(st.TrippedAt), Metrics: appGuardMetrics(st.Metrics), ResumedAt: unixPtr(st.ResumedAt), ResumedBy: resumedChannel(st.ResumedBy),
		Disabled: st.Disabled, Active: st.Active, Paused: st.Paused, PausePending: st.PausePending, ResumePending: st.ResumePending,
		LastSampleAt: unixPtr(st.LastSampleAt),
	}
	if c := st.LastCheck; c != nil {
		v.LastCheck = &AppGuardCheck{
			At: c.At.Unix(), Evaluated: c.Evaluated, Skip: c.Skip, Signal: c.Signal, Reason: c.Reason, Metrics: appGuardMetrics(c.Metrics),
		}
	}
	return v
}

func (s *Server) appGuard(w http.ResponseWriter, r *http.Request) {
	g, ok := s.appRatioGuard(w)
	if !ok {
		return
	}
	view, err := g.Status(r.Context())
	if err != nil {
		global.GetSlogger().Warnf("[App API] 读取分享率保护状态失败: %v", err)
		appError(w, http.StatusInternalServerError, "internal", "读取分享率保护状态失败")
		return
	}
	out := AppGuardStatus{Enabled: view.Settings.Enabled, Tripped: view.Tripped, Sites: make([]AppGuardSite, 0, len(view.Sites))}
	for _, st := range view.Sites {
		out.Sites = append(out.Sites, appGuardSiteView(st))
	}
	appJSON(w, out)
}

// appGuardActor 是恢复记下的恢复者：网页登录记 web:用户名，令牌记 api_token:令牌编号，远程设备记 remote_device:设备编号。
func appGuardActor(p *middleware.Principal) guard.Actor {
	switch {
	case p == nil:
		return guard.Actor{Channel: "app"}
	case p.Kind == middleware.KindSession:
		return guard.Actor{Channel: "web", User: p.ID}
	}
	return guard.Actor{Channel: p.Kind, User: p.ID}
}

func (s *Server) appGuardResume(w http.ResponseWriter, r *http.Request) {
	g, ok := s.appRatioGuard(w)
	if !ok {
		return
	}
	site := strings.ToLower(strings.TrimSpace(r.PathValue("site")))
	if site == "" {
		appError(w, http.StatusBadRequest, "invalid_argument", "站点不能为空")
		return
	}
	var body AppGuardResume
	if !appOptionalBody(w, r, &body) {
		return
	}
	resume := body.ResumeTorrents == nil || *body.ResumeTorrents
	appSetAuditArgs(r, map[string]any{"site": site, "resume_torrents": resume})
	res, err := g.Resume(r.Context(), site, guard.ResumeOptions{ResumeTorrents: resume, By: appGuardActor(middleware.PrincipalFrom(r.Context()))})
	switch {
	case errors.Is(err, guard.ErrNotTripped):
		appError(w, http.StatusConflict, "conflict", "站点 "+guard.DisplayName(site)+" 的分享率保护没有触发")
		return
	case err != nil:
		global.GetSlogger().Warnf("[App API] 恢复 %s 的分享率保护失败: %v", site, err)
		appError(w, http.StatusInternalServerError, "internal", "恢复分享率保护失败")
		return
	}
	appSetAuditArgs(r, map[string]any{"resumed": res.Resumed, "pending": res.Pending, "gone": res.Gone, "kept": res.Kept})
	appJSON(w, AppGuardResumeResult{
		Site: res.Site, ResumeTorrents: res.ResumeTorrents, Resumed: res.Resumed, Pending: res.Pending, Gone: res.Gone, Kept: res.Kept,
		Message: res.Message,
	})
}
