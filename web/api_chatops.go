package web

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"gorm.io/gorm"

	"github.com/sunerpy/pt-tools/global"
	"github.com/sunerpy/pt-tools/internal/app"
	"github.com/sunerpy/pt-tools/internal/redact"
	"github.com/sunerpy/pt-tools/models"
)

type chatopsHandlers struct {
	deps *ChatOpsDeps
}

type errResp struct {
	Error  string `json:"error"`
	Detail string `json:"detail,omitempty"`
}

func writeChatopsErr(w http.ResponseWriter, status int, errKey, detail string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(errResp{Error: errKey, Detail: detail})
}

func parseUintPathValue(r *http.Request, key string) (uint, error) {
	raw := r.PathValue(key)
	if raw == "" {
		return 0, errors.New("missing path value: " + key)
	}
	n, err := strconv.ParseUint(raw, 10, 64)
	if err != nil {
		return 0, err
	}
	return uint(n), nil
}

func decodeJSONBody(r *http.Request, v any) error {
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		return err
	}
	return nil
}

func mapServiceErr(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, app.ErrConfNotFound) || errors.Is(err, gorm.ErrRecordNotFound):
		writeChatopsErr(w, http.StatusNotFound, "not_found", err.Error())
	case errors.Is(err, app.ErrInvalidReplyLang),
		errors.Is(err, app.ErrInvalidConf),
		errors.Is(err, app.ErrTooManyActiveCodes),
		errors.Is(err, app.ErrCodeUsedOrExpired):
		writeChatopsErr(w, http.StatusBadRequest, "invalid_argument", err.Error())
	default:
		writeChatopsErr(w, http.StatusInternalServerError, "internal_error", err.Error())
	}
}

// ----- notifications -----

func (h *chatopsHandlers) listNotifications(w http.ResponseWriter, r *http.Request) {
	items, err := h.deps.NotificationSvc.ListConfs(r.Context())
	if err != nil {
		mapServiceErr(w, err)
		return
	}
	if items == nil {
		items = []app.NotificationConfDTO{}
	}
	writeJSON(w, items)
}

func (h *chatopsHandlers) getNotification(w http.ResponseWriter, r *http.Request) {
	id, err := parseUintPathValue(r, "id")
	if err != nil {
		writeChatopsErr(w, http.StatusBadRequest, "invalid_id", err.Error())
		return
	}
	dto, err := h.deps.NotificationSvc.GetConf(r.Context(), id)
	if err != nil {
		mapServiceErr(w, err)
		return
	}
	writeJSON(w, dto)
}

type createNotificationBody struct {
	ChannelType string          `json:"channel_type"`
	Name        string          `json:"name"`
	ConfigJSON  json.RawMessage `json:"config_json"`
	Enabled     bool            `json:"enabled"`
}

func (h *chatopsHandlers) createNotification(w http.ResponseWriter, r *http.Request) {
	var body createNotificationBody
	if err := decodeJSONBody(r, &body); err != nil {
		writeChatopsErr(w, http.StatusBadRequest, "invalid_body", err.Error())
		return
	}
	if strings.TrimSpace(body.ChannelType) == "" {
		writeChatopsErr(w, http.StatusBadRequest, "invalid_argument", "channel_type is required")
		return
	}
	if strings.TrimSpace(body.Name) == "" {
		writeChatopsErr(w, http.StatusBadRequest, "invalid_argument", "name is required")
		return
	}
	dto, err := h.deps.NotificationSvc.CreateConf(r.Context(), app.CreateConfReq{
		ChannelType: body.ChannelType,
		Name:        body.Name,
		ConfigJSON:  body.ConfigJSON,
		Enabled:     body.Enabled,
	})
	if err != nil {
		mapServiceErr(w, err)
		return
	}
	writeJSON(w, dto)
}

type updateNotificationBody struct {
	ChannelType     *string         `json:"channel_type,omitempty"`
	Name            *string         `json:"name,omitempty"`
	ConfigJSON      json.RawMessage `json:"config_json,omitempty"`
	Enabled         *bool           `json:"enabled,omitempty"`
	QuietHoursStart *string         `json:"quiet_hours_start,omitempty"`
	QuietHoursEnd   *string         `json:"quiet_hours_end,omitempty"`
}

func (h *chatopsHandlers) updateNotification(w http.ResponseWriter, r *http.Request) {
	id, err := parseUintPathValue(r, "id")
	if err != nil {
		writeChatopsErr(w, http.StatusBadRequest, "invalid_id", err.Error())
		return
	}
	var body updateNotificationBody
	if err := decodeJSONBody(r, &body); err != nil {
		writeChatopsErr(w, http.StatusBadRequest, "invalid_body", err.Error())
		return
	}
	req := app.UpdateConfReq{
		ChannelType:     body.ChannelType,
		Name:            body.Name,
		ConfigJSON:      body.ConfigJSON,
		Enabled:         body.Enabled,
		QuietHoursStart: body.QuietHoursStart,
		QuietHoursEnd:   body.QuietHoursEnd,
	}
	if err := h.deps.NotificationSvc.UpdateConf(r.Context(), id, req); err != nil {
		mapServiceErr(w, err)
		return
	}
	writeJSON(w, map[string]string{"status": "ok"})
}

func (h *chatopsHandlers) deleteNotification(w http.ResponseWriter, r *http.Request) {
	id, err := parseUintPathValue(r, "id")
	if err != nil {
		writeChatopsErr(w, http.StatusBadRequest, "invalid_id", err.Error())
		return
	}
	if err := h.deps.NotificationSvc.DeleteConf(r.Context(), id); err != nil {
		mapServiceErr(w, err)
		return
	}
	writeJSON(w, map[string]string{"status": "ok"})
}

func (h *chatopsHandlers) testNotification(w http.ResponseWriter, r *http.Request) {
	id, err := parseUintPathValue(r, "id")
	if err != nil {
		writeChatopsErr(w, http.StatusBadRequest, "invalid_id", err.Error())
		return
	}
	if err := h.deps.NotificationSvc.TestConf(r.Context(), id); err != nil {
		if errors.Is(err, app.ErrConfNotFound) || errors.Is(err, gorm.ErrRecordNotFound) {
			writeChatopsErr(w, http.StatusNotFound, "not_found", err.Error())
			return
		}
		writeChatopsErr(w, http.StatusBadGateway, "send_failed", notificationTestDetail(err))
		return
	}
	writeJSON(w, map[string]any{"success": true, "status": "sent"})
}

// notificationTestDetail 保留适配器给出的明确原因（例如企微的出口 IP 或飞书的错误码）。
// 无需用户查看的完整请求地址可能含有路径密钥，连同查询串一起去掉。
func notificationTestDetail(err error) string {
	reason := redact.Secrets(addrURLRe.ReplaceAllString(err.Error(), "<地址>"))
	reason = strings.TrimSpace(reason)
	var failure *app.NotificationTestError
	if !errors.As(err, &failure) {
		return reason
	}
	if failure.Disabled {
		return "通道已停用。请先启用通道，再发送测试消息。"
	}
	// 收件人设置错误和平台已给出说明的错误，直接显示原有指引。
	if strings.Contains(reason, "无可用收件人") || strings.HasPrefix(reason, "企业微信") || strings.HasPrefix(reason, "飞书应用机器人") {
		return reason
	}
	switch failure.ChannelType {
	case "telegram":
		return reason + "。请检查服务器能否访问 Telegram，以及通道的代理设置。"
	case "qq_onebot":
		return reason + "。请确认 QQ 已登录 NapCat，反向 WebSocket 已连接。"
	case "feishu_app":
		return reason + "。请核对飞书应用机器人的 App ID、App Secret 和收件人可用范围。"
	case "wecom_app":
		return reason + "。请核对企业微信自建应用的企业可信IP 和收件人可见范围。"
	case "wecom_aibot":
		return reason + "。请检查企业微信智能机器人的长连接，等通道显示「已连接」后再试。"
	default:
		return reason
	}
}

// ----- bindings -----

func (h *chatopsHandlers) listBindings(w http.ResponseWriter, r *http.Request) {
	items, err := h.deps.BindingSvc.ListBindings(r.Context())
	if err != nil {
		mapServiceErr(w, err)
		return
	}
	if items == nil {
		items = []app.BindingDTO{}
	}
	pending, err := h.deps.BindingSvc.ListPendingCodes(r.Context())
	if err != nil {
		mapServiceErr(w, err)
		return
	}
	if pending == nil {
		pending = []app.BindCodeDTO{}
	}
	writeJSON(w, map[string]any{
		"bindings": items,
		"pending":  pending,
	})
}

// listBindingChannels 是绑定页的「通道」一栏：每个能收命令的通道名单里有谁、谁已经绑定、最近一次往来，
// 以及没有指定收件人的通知发给谁（见 app.ChannelBindingView）。运行状态取自通知通道列表，取不到时留空。
func (h *chatopsHandlers) listBindingChannels(w http.ResponseWriter, r *http.Request) {
	items, err := h.deps.BindingSvc.ListChannels(r.Context())
	if err != nil {
		mapServiceErr(w, err)
		return
	}
	if items == nil {
		items = []app.ChannelBindingView{}
	}
	if h.deps.NotificationSvc != nil {
		if confs, err := h.deps.NotificationSvc.ListConfs(r.Context()); err == nil {
			state := make(map[uint]string, len(confs))
			for _, c := range confs {
				state[c.ID] = c.RuntimeState
			}
			for i := range items {
				items[i].RuntimeState = state[items[i].ConfID]
			}
		}
	}
	writeJSON(w, map[string]any{"channels": items})
}

type bindDirectBody struct {
	ConfID        uint   `json:"conf_id"`
	ChannelUserID string `json:"channel_user_id"`
}

// bindDirect 在网页上直接绑定通道名单里的账号（效果与绑定码相同），并记一条审计（命令 bind，参数 via=web）。
func (h *chatopsHandlers) bindDirect(w http.ResponseWriter, r *http.Request) {
	var body bindDirectBody
	if err := decodeJSONBody(r, &body); err != nil {
		writeChatopsErr(w, http.StatusBadRequest, "invalid_body", err.Error())
		return
	}
	body.ChannelUserID = strings.TrimSpace(body.ChannelUserID)
	if body.ConfID == 0 || body.ChannelUserID == "" {
		writeChatopsErr(w, http.StatusBadRequest, "invalid_argument", "conf_id 与 channel_user_id 都要填")
		return
	}
	dto, err := h.deps.BindingSvc.BindDirect(r.Context(), body.ConfID, body.ChannelUserID)
	// 通道不存在或不收命令时没有可记的通道；其余（成功、名单外、已经绑定）都记一条
	if h.deps.AuditSvc != nil && dto.ChannelType != "" && !errors.Is(err, app.ErrBindUnsupportedChannel) {
		_ = h.deps.AuditSvc.Record(r.Context(), app.AuditEntry{
			NotificationConfID: body.ConfID, ChannelType: dto.ChannelType, ChannelUserID: body.ChannelUserID,
			Command: "bind", Args: map[string]any{"via": "web"}, Result: bindAuditResult(err),
		})
	}
	switch {
	case err == nil:
		writeJSON(w, dto)
	case errors.Is(err, app.ErrConfNotFound):
		writeChatopsErr(w, http.StatusNotFound, "not_found", "通知通道不存在")
	case errors.Is(err, app.ErrBindUnsupportedChannel), errors.Is(err, app.ErrBindNotInWhitelist):
		writeChatopsErr(w, http.StatusBadRequest, "invalid_argument", err.Error())
	case errors.Is(err, app.ErrAlreadyBound):
		writeChatopsErr(w, http.StatusConflict, "already_bound", err.Error())
	default:
		mapServiceErr(w, err)
	}
}

// bindAuditResult 是直接绑定记进审计的结果：网页直接绑定与扫码一键创建用同一套取值。
func bindAuditResult(err error) string {
	switch {
	case err == nil:
		return "success"
	case errors.Is(err, app.ErrBindNotInWhitelist):
		return "denied:not_in_whitelist"
	case errors.Is(err, app.ErrAlreadyBound):
		return "denied:already_bound"
	default:
		return "error:bind_failed"
	}
}

type issueCodeBody struct {
	ConfID     uint   `json:"conf_id"`
	Label      string `json:"label"`
	TTLSeconds *int64 `json:"ttl_seconds"`
}

func (h *chatopsHandlers) issueBindCode(w http.ResponseWriter, r *http.Request) {
	var body issueCodeBody
	if err := decodeJSONBody(r, &body); err != nil {
		writeChatopsErr(w, http.StatusBadRequest, "invalid_body", err.Error())
		return
	}
	if body.ConfID == 0 {
		writeChatopsErr(w, http.StatusBadRequest, "invalid_argument", "conf_id is required")
		return
	}
	ttl := 5 * time.Minute
	if body.TTLSeconds != nil {
		const maxTTLSeconds = int64(100 * 365 * 24 * 3600) // 100 years
		if *body.TTLSeconds < 0 || *body.TTLSeconds > maxTTLSeconds {
			writeChatopsErr(w, http.StatusBadRequest, "invalid_argument",
				"ttl_seconds 超出允许范围 (0~100年, 0=永久)")
			return
		}
		ttl = time.Duration(*body.TTLSeconds) * time.Second
	}
	dto, err := h.deps.BindingSvc.IssueCode(r.Context(), body.ConfID, body.Label, ttl)
	if err != nil {
		mapServiceErr(w, err)
		return
	}
	resp := map[string]any{
		"code":       dto.Code,
		"conf_id":    dto.ConfID,
		"label":      dto.Label,
		"created_at": dto.CreatedAt,
	}
	if dto.ExpiresAt != nil {
		resp["expires_at"] = *dto.ExpiresAt
	}
	writeJSON(w, resp)
}

func (h *chatopsHandlers) revokeBinding(w http.ResponseWriter, r *http.Request) {
	id, err := parseUintPathValue(r, "id")
	if err != nil {
		writeChatopsErr(w, http.StatusBadRequest, "invalid_id", err.Error())
		return
	}
	if err := h.deps.BindingSvc.Revoke(r.Context(), id); err != nil {
		mapServiceErr(w, err)
		return
	}
	writeJSON(w, map[string]string{"status": "ok"})
}

// revokeBindCode 作废「待绑定」里一个没用掉的绑定码（按编号；码本身不进地址，免得进访问日志）。
func (h *chatopsHandlers) revokeBindCode(w http.ResponseWriter, r *http.Request) {
	id, err := parseUintPathValue(r, "id")
	if err != nil {
		writeChatopsErr(w, http.StatusBadRequest, "invalid_id", err.Error())
		return
	}
	if _, err := h.deps.BindingSvc.RevokeCode(r.Context(), id); err != nil {
		mapServiceErr(w, err)
		return
	}
	writeJSON(w, map[string]string{"status": "ok"})
}

type patchBindingBody struct {
	ReplyLang *string `json:"reply_lang,omitempty"`
}

func (h *chatopsHandlers) patchBinding(w http.ResponseWriter, r *http.Request) {
	id, err := parseUintPathValue(r, "id")
	if err != nil {
		writeChatopsErr(w, http.StatusBadRequest, "invalid_id", err.Error())
		return
	}
	var body patchBindingBody
	if err := decodeJSONBody(r, &body); err != nil {
		writeChatopsErr(w, http.StatusBadRequest, "invalid_body", err.Error())
		return
	}
	if body.ReplyLang == nil {
		writeChatopsErr(w, http.StatusBadRequest, "invalid_argument", "no fields to patch")
		return
	}
	if err := h.deps.BindingSvc.SetReplyLang(r.Context(), id, *body.ReplyLang); err != nil {
		mapServiceErr(w, err)
		return
	}
	writeJSON(w, map[string]string{"status": "ok"})
}

// ----- audit -----

func parseAuditTime(raw string) (time.Time, error) {
	if raw == "" {
		return time.Time{}, nil
	}
	t, err := time.Parse(time.RFC3339, raw)
	if err != nil {
		return time.Time{}, err
	}
	return t, nil
}

func parseAuditInt(raw string, def int) (int, error) {
	if raw == "" {
		return def, nil
	}
	n, err := strconv.Atoi(raw)
	if err != nil {
		return 0, err
	}
	return n, nil
}

func (h *chatopsHandlers) queryAudit(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	since, err := parseAuditTime(q.Get("since"))
	if err != nil {
		writeChatopsErr(w, http.StatusBadRequest, "invalid_argument", "since: "+err.Error())
		return
	}
	until, err := parseAuditTime(q.Get("until"))
	if err != nil {
		writeChatopsErr(w, http.StatusBadRequest, "invalid_argument", "until: "+err.Error())
		return
	}
	page, err := parseAuditInt(q.Get("page"), 0)
	if err != nil {
		writeChatopsErr(w, http.StatusBadRequest, "invalid_argument", "page: "+err.Error())
		return
	}
	pageSize, err := parseAuditInt(q.Get("page_size"), 0)
	if err != nil {
		writeChatopsErr(w, http.StatusBadRequest, "invalid_argument", "page_size: "+err.Error())
		return
	}
	if c := q.Get("category"); c != "" && c != "notify" && c != "action" {
		writeChatopsErr(w, http.StatusBadRequest, "invalid_argument", "category 只能是 notify 或 action")
		return
	}

	items, total, err := h.deps.AuditSvc.Query(r.Context(), app.AuditQuery{
		Since:         since,
		Until:         until,
		ChannelUserID: q.Get("channel_user_id"),
		Command:       q.Get("command"),
		Keyword:       q.Get("q"),
		Result:        q.Get("result"),
		ChannelType:   q.Get("channel_type"),
		Category:      q.Get("category"),
		Page:          page,
		PageSize:      pageSize,
	})
	if err != nil {
		mapServiceErr(w, err)
		return
	}
	if items == nil {
		items = []app.AuditDTO{}
	}
	writeJSON(w, map[string]any{
		"items":     items,
		"total":     total,
		"page":      page,
		"page_size": pageSize,
	})
}

func (h *chatopsHandlers) auditStats(w http.ResponseWriter, r *http.Request) {
	stats, err := h.deps.AuditSvc.Stats(r.Context())
	if err != nil {
		mapServiceErr(w, err)
		return
	}
	writeJSON(w, stats)
}

// ----- tokens -----

// ----- rss notifications log -----

func (h *chatopsHandlers) listRSSNotifications(w http.ResponseWriter, r *http.Request) {
	if global.GlobalDB == nil || global.GlobalDB.DB == nil {
		writeChatopsErr(w, http.StatusServiceUnavailable, "not_wired", "database not initialized")
		return
	}
	q := r.URL.Query()
	page, _ := strconv.Atoi(q.Get("page"))
	if page <= 0 {
		page = 1
	}
	pageSize, _ := strconv.Atoi(q.Get("page_size"))
	if pageSize <= 0 || pageSize > 200 {
		pageSize = 50
	}

	db := global.GlobalDB.DB.WithContext(r.Context()).Model(&models.RSSNotificationLog{})
	if v := q.Get("rss_id"); v != "" {
		db = db.Where("rss_id = ?", v)
	}
	if v := q.Get("kind"); v != "" {
		db = db.Where("notify_kind = ?", v)
	}
	if v := q.Get("result"); v != "" {
		db = db.Where("result = ?", v)
	}
	// 画板 26 的 q「筛选站点、种子 ID…」：一个词同时匹配站点名与种子 ID。
	//
	// 放在服务端：这个接口分页，前端在本页里筛会让页脚的 total 与表里的行数对不上，
	// 而且要找的那条很可能不在当前这一页。
	if kw := strings.TrimSpace(q.Get("q")); kw != "" {
		like := "%" + kw + "%"
		db = db.Where("site_name LIKE ? OR torrent_id LIKE ?", like, like)
	}
	if v := q.Get("conf_id"); v != "" {
		db = db.Where("notification_conf_id = ?", v)
	}

	var total int64
	if err := db.Count(&total).Error; err != nil {
		writeChatopsErr(w, http.StatusInternalServerError, "db_error", err.Error())
		return
	}
	var rows []models.RSSNotificationLog
	if err := db.Order("created_at DESC").
		Offset((page - 1) * pageSize).
		Limit(pageSize).
		Find(&rows).Error; err != nil {
		writeChatopsErr(w, http.StatusInternalServerError, "db_error", err.Error())
		return
	}
	if rows == nil {
		rows = []models.RSSNotificationLog{}
	}
	writeJSON(w, map[string]any{
		"items":     rows,
		"total":     total,
		"page":      page,
		"page_size": pageSize,
	})
}

func (h *chatopsHandlers) retryRSSNotification(w http.ResponseWriter, r *http.Request) {
	if global.GlobalDB == nil || global.GlobalDB.DB == nil {
		writeChatopsErr(w, http.StatusServiceUnavailable, "not_wired", "database not initialized")
		return
	}
	id, err := parseUintPathValue(r, "id")
	if err != nil || id == 0 {
		writeChatopsErr(w, http.StatusBadRequest, "invalid_id", "id required")
		return
	}
	now := time.Now()
	res := global.GlobalDB.DB.WithContext(r.Context()).
		Model(&models.RSSNotificationLog{}).
		Where("id = ?", id).
		Updates(map[string]any{
			"result":        "pending",
			"next_retry_at": now,
			"last_error":    "",
			"updated_at":    now,
		})
	if res.Error != nil {
		writeChatopsErr(w, http.StatusInternalServerError, "db_error", res.Error.Error())
		return
	}
	if res.RowsAffected == 0 {
		writeChatopsErr(w, http.StatusNotFound, "not_found", "")
		return
	}
	writeJSON(w, map[string]any{"success": true, "queued": true})
}

func (h *chatopsHandlers) cancelRSSNotification(w http.ResponseWriter, r *http.Request) {
	if global.GlobalDB == nil || global.GlobalDB.DB == nil {
		writeChatopsErr(w, http.StatusServiceUnavailable, "not_wired", "database not initialized")
		return
	}
	id, err := parseUintPathValue(r, "id")
	if err != nil || id == 0 {
		writeChatopsErr(w, http.StatusBadRequest, "invalid_id", "id required")
		return
	}
	res := global.GlobalDB.DB.WithContext(r.Context()).
		Model(&models.RSSNotificationLog{}).
		Where("id = ? AND result IN ?", id, []string{"pending", "failed"}).
		Updates(map[string]any{
			"result":     "suppressed",
			"updated_at": time.Now(),
		})
	if res.Error != nil {
		writeChatopsErr(w, http.StatusInternalServerError, "db_error", res.Error.Error())
		return
	}
	if res.RowsAffected == 0 {
		writeChatopsErr(w, http.StatusBadRequest, "invalid_state", "row not in retryable state")
		return
	}
	writeJSON(w, map[string]any{"success": true})
}
