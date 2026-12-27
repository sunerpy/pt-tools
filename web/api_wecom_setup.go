package web

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"

	"github.com/sunerpy/pt-tools/internal/app"
	"github.com/sunerpy/pt-tools/internal/notify/adapter/wecomaibot"
)

type weComSetupHandler struct {
	svc  app.NotificationService
	list func(id uint, raw []byte) []wecomaibot.SetupCandidate
	take func(id uint, raw []byte, ticket string) (string, bool)
}

type weComSetupView struct {
	app.WeComSetupState
	Candidates []wecomaibot.SetupCandidate `json:"candidates"`
}

// 只有网页登录者能查看及确认，不能从请求体指定成员。核对码用于识别，实际提交的是一次性票据。
func (h weComSetupHandler) serve(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	id, err := parseUintPathValue(r, "id")
	if err != nil || id == 0 {
		writeChatopsErr(w, http.StatusBadRequest, "invalid_id", "无效的通知通道")
		return
	}
	if h.svc == nil {
		writeChatopsErr(w, http.StatusServiceUnavailable, "not_wired", "未连接通知服务")
		return
	}
	state, err := h.svc.WeComSetup(r.Context(), id)
	if err != nil {
		if errors.Is(err, app.ErrConfNotFound) {
			writeChatopsErr(w, http.StatusNotFound, "not_found", "找不到企业微信智能机器人通道")
		} else {
			writeChatopsErr(w, http.StatusInternalServerError, "read_failed", "无法读取通道设置，请刷新后重试")
		}
		return
	}
	if r.Method != http.MethodPost {
		out := weComSetupView{WeComSetupState: state, Candidates: []wecomaibot.SetupCandidate{}}
		if state.Enabled && !state.HasAdmin {
			out.Candidates = h.list(id, state.ConfigJSON)
		}
		writeJSON(w, out)
		return
	}
	if !state.Enabled || state.HasAdmin {
		writeChatopsErr(w, http.StatusConflict, "setup_unavailable", "通道已停用或已有管理员，请刷新后核对设置")
		return
	}
	var body struct {
		Ticket string `json:"ticket"`
	}
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1024))
	dec.DisallowUnknownFields()
	if dec.Decode(&body) != nil || len(body.Ticket) != 32 || !errors.Is(dec.Decode(new(json.RawMessage)), io.EOF) {
		writeChatopsErr(w, http.StatusBadRequest, "invalid_body", "请在通道详情选择与本人私聊回复一致的核对码")
		return
	}
	user, ok := h.take(id, state.ConfigJSON, body.Ticket)
	if !ok {
		writeChatopsErr(w, http.StatusConflict, "setup_expired", "核对码已失效，请重新单聊机器人发送 /help")
		return
	}
	update, err := state.AdminUpdate(user)
	if err == nil {
		err = h.svc.UpdateConf(r.Context(), id, update)
	}
	switch {
	case errors.Is(err, app.ErrInvalidConf), errors.Is(err, app.ErrConfNotFound):
		writeChatopsErr(w, http.StatusConflict, "setup_changed", "通道设置有变动，请刷新并重新核对")
	case err != nil:
		writeChatopsErr(w, http.StatusInternalServerError, "setup_failed", "保存管理员失败，请刷新并重新私聊 /help")
	default:
		writeJSON(w, map[string]string{"status": "ok"})
	}
}
