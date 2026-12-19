package web

import (
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/sunerpy/pt-tools/internal/freewatch"
)

// 按搜索登记等免费（#935 P3）：搜索订阅的增删改查、试运行、立即运行。只认会话；App API 这次不加。

func (s *Server) registerFreeWatchSearchRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/free-watch-searches", s.auth(s.apiFreeWatchSearches))
	mux.HandleFunc("POST /api/free-watch-searches", s.auth(s.apiFreeWatchSearchCreate))
	mux.HandleFunc("POST /api/free-watch-searches/preview", s.auth(s.apiFreeWatchSearchPreview))
	mux.HandleFunc("PUT /api/free-watch-searches/{id}", s.auth(s.apiFreeWatchSearchUpdate))
	mux.HandleFunc("DELETE /api/free-watch-searches/{id}", s.auth(s.apiFreeWatchSearchDelete))
	mux.HandleFunc("POST /api/free-watch-searches/{id}/run", s.auth(s.apiFreeWatchSearchRun))
}

// FreeWatchSearchRequest 是新建、保存、试运行一条搜索订阅的请求体：freewatch.SearchInput 加这个站点的分类筛选
// （{"<筛选项>": ["值"]}，按站点的分类配置校验，见 siteSearchFilters）。
type FreeWatchSearchRequest struct {
	freewatch.SearchInput
	SiteFilters map[string]SiteFilterValues `json:"site_filters"`
}

// searchInput 校验分类筛选并交给服务；不认识的筛选项、选项回 ErrInvalid。
func (req FreeWatchSearchRequest) searchInput() (freewatch.SearchInput, error) {
	in := req.SearchInput
	site := strings.ToLower(strings.TrimSpace(in.SiteName))
	if len(req.SiteFilters) > 0 && site != "" {
		section := in.Section
		if site != "mteam" {
			section = ""
		}
		filters, err := siteSearchFilters(map[string]map[string]SiteFilterValues{site: req.SiteFilters}, []string{site}, "", section)
		if err != nil {
			return in, fmt.Errorf("%w: %v", freewatch.ErrInvalid, err)
		}
		in.SiteFilters = filters[site]
	}
	return in, nil
}

func freeWatchSearchID(w http.ResponseWriter, r *http.Request) (uint, bool) {
	id, err := strconv.ParseUint(r.PathValue("id"), 10, 64)
	if err != nil || id == 0 {
		http.Error(w, "编号不对", http.StatusBadRequest)
		return 0, false
	}
	return uint(id), true
}

// apiFreeWatchSearches handles GET /api/free-watch-searches：全部搜索订阅（新建的在前），带每条登记的在等、已推送的条数。
func (s *Server) apiFreeWatchSearches(w http.ResponseWriter, r *http.Request) {
	_, svc, ok := s.freeWatchService(w)
	if !ok {
		return
	}
	rows, err := svc.ListSearches(r.Context())
	if err != nil {
		writeFreeWatchError(w, err)
		return
	}
	writeJSON(w, map[string]any{"items": rows})
}

func (s *Server) searchView(r *http.Request, svc *freewatch.Service, id uint) (any, error) {
	rows, err := svc.ListSearches(r.Context())
	if err != nil {
		return nil, err
	}
	for _, row := range rows {
		if row.ID == id {
			return row, nil
		}
	}
	return nil, freewatch.ErrNotFound
}

// apiFreeWatchSearchCreate handles POST /api/free-watch-searches：新建一条，启用着的马上排一轮。
func (s *Server) apiFreeWatchSearchCreate(w http.ResponseWriter, r *http.Request) {
	worker, svc, ok := s.freeWatchService(w)
	if !ok {
		return
	}
	var req FreeWatchSearchRequest
	if !decodeStrictBody(w, r, &req) {
		return
	}
	in, err := req.searchInput()
	if err != nil {
		writeFreeWatchError(w, err)
		return
	}
	row, err := svc.CreateSearch(r.Context(), in)
	if err != nil {
		writeFreeWatchError(w, err)
		return
	}
	if row.Enabled {
		worker.Trigger()
	}
	v, err := s.searchView(r, svc, row.ID)
	if err != nil {
		writeFreeWatchError(w, err)
		return
	}
	writeJSON(w, v)
}

// apiFreeWatchSearchUpdate handles PUT /api/free-watch-searches/{id}：整份保存（页面总是发完整的表单）。
func (s *Server) apiFreeWatchSearchUpdate(w http.ResponseWriter, r *http.Request) {
	worker, svc, ok := s.freeWatchService(w)
	if !ok {
		return
	}
	id, ok := freeWatchSearchID(w, r)
	if !ok {
		return
	}
	var req FreeWatchSearchRequest
	if !decodeStrictBody(w, r, &req) {
		return
	}
	in, err := req.searchInput()
	if err != nil {
		writeFreeWatchError(w, err)
		return
	}
	row, err := svc.UpdateSearch(r.Context(), id, in)
	if err != nil {
		writeFreeWatchError(w, err)
		return
	}
	if row.Enabled && row.NextRunAt != nil && !row.NextRunAt.After(time.Now()) {
		worker.Trigger()
	}
	v, err := s.searchView(r, svc, row.ID)
	if err != nil {
		writeFreeWatchError(w, err)
		return
	}
	writeJSON(w, v)
}

// apiFreeWatchSearchDelete handles DELETE /api/free-watch-searches/{id}?cancel_watching=1：删除；带参数时一起取消它登记、
// 还在等的记录。回应 {"ok": true, "canceled": N}。
func (s *Server) apiFreeWatchSearchDelete(w http.ResponseWriter, r *http.Request) {
	_, svc, ok := s.freeWatchService(w)
	if !ok {
		return
	}
	id, ok := freeWatchSearchID(w, r)
	if !ok {
		return
	}
	cancel := false
	switch r.URL.Query().Get("cancel_watching") {
	case "", "0", "false":
	case "1", "true":
		cancel = true
	default:
		http.Error(w, "cancel_watching 只能是 0 或 1", http.StatusBadRequest)
		return
	}
	n, err := svc.DeleteSearch(r.Context(), id, cancel)
	if err != nil {
		writeFreeWatchError(w, err)
		return
	}
	writeJSON(w, map[string]any{"ok": true, "canceled": n})
}

// apiFreeWatchSearchPreview handles POST /api/free-watch-searches/preview?id=：按请求体里还没保存的表单试运行一次，
// 不写库。编辑已有的订阅时带上 id，才能算出「替换」。
func (s *Server) apiFreeWatchSearchPreview(w http.ResponseWriter, r *http.Request) {
	_, svc, ok := s.freeWatchService(w)
	if !ok {
		return
	}
	var id uint
	if t := r.URL.Query().Get("id"); t != "" {
		n, err := strconv.ParseUint(t, 10, 64)
		if err != nil || n == 0 {
			http.Error(w, "编号不对", http.StatusBadRequest)
			return
		}
		id = uint(n)
	}
	var req FreeWatchSearchRequest
	if !decodeStrictBody(w, r, &req) {
		return
	}
	in, err := req.searchInput()
	if err != nil {
		writeFreeWatchError(w, err)
		return
	}
	run, err := svc.PreviewSearch(r.Context(), in, id)
	if err != nil {
		writeFreeWatchError(w, err)
		return
	}
	writeJSON(w, run)
}

// apiFreeWatchSearchRun handles POST /api/free-watch-searches/{id}/run：立即运行（启用着的才行），在后台那一轮里跑。
func (s *Server) apiFreeWatchSearchRun(w http.ResponseWriter, r *http.Request) {
	worker, svc, ok := s.freeWatchService(w)
	if !ok {
		return
	}
	id, ok := freeWatchSearchID(w, r)
	if !ok {
		return
	}
	at, err := svc.RunSearchNow(r.Context(), id)
	if err != nil {
		writeFreeWatchError(w, err)
		return
	}
	worker.Trigger()
	writeJSON(w, map[string]any{"ok": true, "next_run_at": at})
}
