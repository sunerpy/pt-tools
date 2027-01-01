package web

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"github.com/sunerpy/pt-tools/global"
	"github.com/sunerpy/pt-tools/models"
)

// AppMobileOption is an editor choice. It deliberately contains no credentials or addresses.
type AppMobileOption struct {
	ID   uint   `json:"id"`
	Name string `json:"name"`
}
type AppMobileSiteOption struct {
	Name        string `json:"name"`
	DisplayName string `json:"display_name"`
}

// AppMobileDownloaderOption is a downloader choice. Disabled downloaders are listed too (marked
// enabled=false) so an editor can say why a saved choice no longer takes effect.
type AppMobileDownloaderOption struct {
	ID      uint   `json:"id"`
	Name    string `json:"name"`
	Enabled bool   `json:"enabled"`
}

// AppMobileDirectory is a preset save directory of a downloader (the paths as the downloader sees them).
type AppMobileDirectory struct {
	DownloaderID uint   `json:"downloader_id"`
	Path         string `json:"path"`
	Alias        string `json:"alias,omitempty"`
	IsDefault    bool   `json:"is_default,omitempty"`
}

type AppMobileOptions struct {
	Sites       []AppMobileSiteOption       `json:"sites"`
	Downloaders []AppMobileDownloaderOption `json:"downloaders"`
	Directories []AppMobileDirectory        `json:"directories"`
	Profiles    []AppMobileOption           `json:"profiles"`
	Libraries   []AppMobileOption           `json:"libraries"`
	Errors      map[string]string           `json:"errors,omitempty"`
}

func (s *Server) appMobileOptions(w http.ResponseWriter, r *http.Request) {
	out := AppMobileOptions{
		Sites: []AppMobileSiteOption{}, Downloaders: []AppMobileDownloaderOption{}, Directories: []AppMobileDirectory{},
		Profiles: []AppMobileOption{}, Libraries: []AppMobileOption{}, Errors: map[string]string{},
	}
	for _, source := range []string{"sites", "downloaders", "quality_profiles", "libraries"} {
		state, err := s.ConfigRead(r.Context(), source, "")
		if err != nil {
			out.Errors[source] = appRedactAddr(err.Error())
			continue
		}
		out.add(source, state.Items)
	}
	if err := out.addDirectories(r); err != nil {
		out.Errors["directories"] = appRedactAddr(err.Error())
	}
	appJSON(w, out)
}

// addDirectories reads every downloader's preset directories, ordered by downloader and then as configured.
func (o *AppMobileOptions) addDirectories(r *http.Request) error {
	if global.GlobalDB == nil {
		return errors.New("数据库没有初始化")
	}
	var rows []models.DownloaderDirectory
	if err := global.GlobalDB.DB.WithContext(r.Context()).Order("downloader_id, id").Find(&rows).Error; err != nil {
		return fmt.Errorf("读取下载器目录失败: %w", err)
	}
	for _, d := range rows {
		o.Directories = append(o.Directories, AppMobileDirectory{DownloaderID: d.DownloaderID, Path: d.Path, Alias: d.Alias, IsDefault: d.IsDefault})
	}
	return nil
}

// add puts one configuration resource's items into the choices: only enabled sites (named by
// their display name, or their name when it is empty); other resources keep just ID and name.
func (o *AppMobileOptions) add(source string, items []map[string]any) {
	for _, item := range items {
		name, _ := item["name"].(string)
		if source == "sites" {
			if enabled, ok := item["enabled"].(bool); ok && !enabled {
				continue
			}
			display, _ := item["display_name"].(string)
			if display == "" {
				display = name
			}
			o.Sites = append(o.Sites, AppMobileSiteOption{Name: name, DisplayName: display})
			continue
		}
		id, _ := strconv.ParseUint(configIDText(item["id"]), 10, 64)
		option := AppMobileOption{ID: uint(id), Name: name}
		switch source {
		case "downloaders":
			enabled, _ := item["enabled"].(bool)
			o.Downloaders = append(o.Downloaders, AppMobileDownloaderOption{ID: option.ID, Name: name, Enabled: enabled})
		case "quality_profiles":
			o.Profiles = append(o.Profiles, option)
		case "libraries":
			o.Libraries = append(o.Libraries, option)
		}
	}
}

// Only this named configuration resource is exposed; devices cannot select arbitrary resources.
func (s *Server) appBrushConfig(w http.ResponseWriter, r *http.Request) {
	id, ok := appID(w, r)
	if !ok {
		return
	}
	got, err := s.ConfigRead(r.Context(), "brush_tasks", strconv.FormatUint(uint64(id), 10))
	if err != nil {
		configWriteError(w, err)
		return
	}
	if len(got.Items) != 1 {
		appError(w, 404, "not_found", "没有这个刷流任务")
		return
	}
	appJSON(w, appBrushConfigView(got.Items[0]))
}

func (s *Server) appBrushPreview(w http.ResponseWriter, r *http.Request) {
	var in ConfigChange
	if !appDecode(w, r, &in) {
		return
	}
	// 和保存（appBrushChange）一样，null 是不改：不然预览写着清空，按预览确认后保存的却是保留
	if !appBrushInput(w, in.Values) {
		return
	}
	out, err := s.ConfigPreview(r.Context(), "brush_tasks", in)
	if err != nil {
		configWriteError(w, err)
		return
	}
	appJSON(w, out)
}

func (s *Server) appBrushChange(w http.ResponseWriter, r *http.Request) {
	in := ConfigChange{Op: configOpAdd}
	if r.Method != http.MethodPost || r.PathValue("id") != "" {
		id, ok := appID(w, r)
		if !ok {
			return
		}
		in.ID = strconv.FormatUint(uint64(id), 10)
		in.Op = configOpUpdate
	}
	switch {
	case r.Method == http.MethodDelete:
		in.Op = configOpDelete
		if !appNoBody(w, r) {
			return
		}
	case strings.HasSuffix(r.URL.Path, "/status"):
		var body struct {
			Enabled *bool `json:"enabled"`
		}
		if !appDecode(w, r, &body) {
			return
		}
		if body.Enabled == nil {
			appError(w, 400, "invalid_argument", "缺少 enabled")
			return
		}
		in.Values = map[string]any{"enabled": *body.Enabled}
	default:
		if !appDecode(w, r, &in.Values) {
			return
		}
	}
	if !appBrushInput(w, in.Values) {
		return
	}
	appSetAuditArgs(r, map[string]any{"resource": "brush_tasks", "op": in.Op, "id": in.ID})
	out, err := s.ConfigApply(r.Context(), "brush_tasks", in)
	if err != nil {
		configWriteError(w, err)
		return
	}
	if in.Op == configOpDelete {
		appJSON(w, map[string]bool{"ok": true})
		return
	}
	appJSON(w, appBrushConfigView(out.Item))
}

// appMobileJSON adapts a trusted existing read handler and scrubs free-text errors.
// It never mounts the session mux or accepts a caller-selected handler/path.
func appMobileJSON(w http.ResponseWriter, r *http.Request, h http.HandlerFunc) {
	rec := &bufferWriter{header: http.Header{}}
	h(rec, r)
	if rec.statusCode() >= 400 {
		appError(w, rec.statusCode(), "request_failed", appRedactAddr(strings.TrimSpace(rec.body.String())))
		return
	}
	var value any
	decoder := json.NewDecoder(&rec.body)
	decoder.UseNumber()
	if err := decoder.Decode(&value); err != nil {
		appError(w, 500, "internal", "读取数据失败")
		return
	}
	appJSON(w, appMobileScrub(value))
}

func appMobileScrub(v any) any {
	switch x := v.(type) {
	case string:
		return appRedactAddr(x)
	case []any:
		for i := range x {
			x[i] = appMobileScrub(x[i])
		}
	case map[string]any:
		for k, item := range x {
			x[k] = appMobileScrub(item)
		}
	}
	return v
}

func (s *Server) appBrushRuns(w http.ResponseWriter, r *http.Request) {
	id, ok := appID(w, r)
	if !ok {
		return
	}
	// brushRepo answers in plain text; App API errors are JSON
	if global.GlobalDB == nil {
		appError(w, http.StatusServiceUnavailable, "unavailable", "数据库没有初始化")
		return
	}
	repo := models.NewBrushRepository(global.GlobalDB.DB)
	appMobileJSON(w, r, func(w http.ResponseWriter, r *http.Request) { listBrushRuns(w, r, repo, id) })
}

func (s *Server) appStatsAggregated(w http.ResponseWriter, r *http.Request) {
	appMobileJSON(w, r, s.apiUserInfoAggregated)
}

func (s *Server) appStatsSummary(w http.ResponseWriter, r *http.Request) {
	appMobileJSON(w, r, s.apiUserInfoSummary)
}

// path_space 只在网页和配置网关中提供。App v1 未声明该字段，修改其他选项时保留它。
func appBrushInput(w http.ResponseWriter, values map[string]any) bool {
	dropNullValues(values)
	if _, ok := values["path_space"]; ok {
		appError(w, http.StatusBadRequest, "invalid_argument", "请在网页的刷流任务中设置按目录检查空间")
		return false
	}
	return true
}

func appBrushConfigView(item map[string]any) map[string]any {
	out := map[string]any{"id": item["id"]}
	for _, key := range jsonFields[BrushTaskRequest]() {
		if key == "path_space" {
			continue
		}
		if value, ok := item[key]; ok {
			out[key] = value
		}
	}
	return out
}

// dropNullValues 去掉值为 null 的项：App 的刷流写入里 null 是「不改」（通用的配置网关里 null 是清空）。
func dropNullValues(values map[string]any) {
	for key, value := range values {
		if value == nil {
			delete(values, key)
		}
	}
}
