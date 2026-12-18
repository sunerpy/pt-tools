package web

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"

	"github.com/sunerpy/pt-tools/core"
	"github.com/sunerpy/pt-tools/internal/guard"
)

// 分享率保护的接口（都只认网页登录）：
//
//	GET  /api/ratio-guard                       各站点的状态与最近的样本走势（guard.StatusView）
//	GET  /api/ratio-guard/settings              保护设置；PUT 保存（只改给了的字段）
//	POST /api/ratio-guard/{site}/resume         手动恢复，请求体可选 {"resume_torrents": false}（默认 true：同时开始保护暂停的种子）
//	PUT  /api/ratio-guard/{site}/disabled       对单个站点关掉或打开保护，请求体 {"disabled": true}
//
// App API v1 的 /guard 另见 app-api。

// SetRatioGuard 装上分享率保护（cmd 接线时调用）；没装时状态与恢复接口回 503，设置接口照常可用。
func (s *Server) SetRatioGuard(g *guard.Guard) { s.ratioGuard = g }

func (s *Server) registerRatioGuardRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/ratio-guard", s.auth(s.apiRatioGuardStatus))
	mux.HandleFunc("GET /api/ratio-guard/settings", s.auth(s.apiRatioGuardSettingsGet))
	mux.HandleFunc("PUT /api/ratio-guard/settings", s.auth(s.apiRatioGuardSettingsPut))
	mux.HandleFunc("POST /api/ratio-guard/{site}/resume", s.auth(s.apiRatioGuardResume))
	mux.HandleFunc("PUT /api/ratio-guard/{site}/disabled", s.auth(s.apiRatioGuardSiteDisabled))
}

func (s *Server) requireRatioGuard(w http.ResponseWriter) (*guard.Guard, bool) {
	if s.ratioGuard == nil {
		writeJSONError(w, "分享率保护未初始化", http.StatusServiceUnavailable)
		return nil, false
	}
	return s.ratioGuard, true
}

func (s *Server) apiRatioGuardStatus(w http.ResponseWriter, r *http.Request) {
	g, ok := s.requireRatioGuard(w)
	if !ok {
		return
	}
	view, err := g.Status(r.Context())
	if err != nil {
		writeJSONError(w, err.Error(), http.StatusInternalServerError)
		return
	}
	writeJSON(w, view)
}

func (s *Server) apiRatioGuardSettingsGet(w http.ResponseWriter, _ *http.Request) {
	if s.store == nil {
		writeJSONError(w, "配置存储未初始化", http.StatusServiceUnavailable)
		return
	}
	cfg, err := s.store.RatioGuardSettings()
	if err != nil {
		writeJSONError(w, err.Error(), http.StatusInternalServerError)
		return
	}
	writeJSON(w, cfg)
}

// apiRatioGuardSettingsPut 在现在的设置上覆盖请求里给了的字段再保存（没给的字段不变）。
func (s *Server) apiRatioGuardSettingsPut(w http.ResponseWriter, r *http.Request) {
	if s.store == nil {
		writeJSONError(w, "配置存储未初始化", http.StatusServiceUnavailable)
		return
	}
	cfg, err := s.store.RatioGuardSettings()
	if err != nil {
		writeJSONError(w, err.Error(), http.StatusInternalServerError)
		return
	}
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<10))
	dec.DisallowUnknownFields()
	if err = dec.Decode(&cfg); err != nil {
		writeJSONError(w, "请求格式错误: "+err.Error(), http.StatusBadRequest)
		return
	}
	if cfg.ChannelIDs == nil {
		cfg.ChannelIDs = []uint{}
	}
	if err = s.store.SaveRatioGuardSettings(cfg); err != nil {
		status := http.StatusInternalServerError
		if errors.Is(err, core.ErrRatioGuardInvalid) {
			status = http.StatusBadRequest
		}
		writeJSONError(w, err.Error(), status)
		return
	}
	saved, err := s.store.RatioGuardSettings()
	if err != nil {
		writeJSONError(w, err.Error(), http.StatusInternalServerError)
		return
	}
	writeJSON(w, saved)
}

// ratioGuardResumeRequest 是恢复的请求体；没有请求体或没给 resume_torrents 时按 true。
type ratioGuardResumeRequest struct {
	ResumeTorrents *bool `json:"resume_torrents"`
}

func (s *Server) apiRatioGuardResume(w http.ResponseWriter, r *http.Request) {
	g, ok := s.requireRatioGuard(w)
	if !ok {
		return
	}
	site := strings.TrimSpace(r.PathValue("site"))
	if site == "" {
		writeJSONError(w, "站点不能为空", http.StatusBadRequest)
		return
	}
	var req ratioGuardResumeRequest
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<10))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&req); err != nil && !errors.Is(err, io.EOF) {
		writeJSONError(w, "请求格式错误: "+err.Error(), http.StatusBadRequest)
		return
	}
	resume := req.ResumeTorrents == nil || *req.ResumeTorrents
	user := ""
	if c, err := r.Cookie("session"); err == nil {
		user, _ = s.sessions.lookup(c.Value)
	}
	res, err := g.Resume(r.Context(), site, guard.ResumeOptions{ResumeTorrents: resume, By: guard.Actor{Channel: "web", User: user}})
	switch {
	case errors.Is(err, guard.ErrNotTripped):
		writeJSONError(w, err.Error(), http.StatusConflict)
		return
	case err != nil:
		writeJSONError(w, err.Error(), http.StatusInternalServerError)
		return
	}
	writeJSON(w, res)
}

type ratioGuardSiteDisabledRequest struct {
	Disabled *bool `json:"disabled"`
}

func (s *Server) apiRatioGuardSiteDisabled(w http.ResponseWriter, r *http.Request) {
	if s.store == nil {
		writeJSONError(w, "配置存储未初始化", http.StatusServiceUnavailable)
		return
	}
	site := strings.TrimSpace(r.PathValue("site"))
	var req ratioGuardSiteDisabledRequest
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<10))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&req); err != nil || req.Disabled == nil {
		writeJSONError(w, "请求体应为 {\"disabled\": true 或 false}", http.StatusBadRequest)
		return
	}
	if err := s.store.SetSiteRatioGuardDisabled(site, *req.Disabled); err != nil {
		status := http.StatusInternalServerError
		if errors.Is(err, core.ErrRatioGuardInvalid) {
			status = http.StatusNotFound
		}
		writeJSONError(w, err.Error(), status)
		return
	}
	writeJSON(w, map[string]any{"site": site, "disabled": *req.Disabled})
}
