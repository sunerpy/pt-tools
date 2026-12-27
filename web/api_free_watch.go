package web

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/sunerpy/pt-tools/internal/freewatch"
	"github.com/sunerpy/pt-tools/models"
	"github.com/sunerpy/pt-tools/scheduler"
)

// 等免费再下（媒体中心 M2b）：搜索结果里点「等免费」建一条，后台定时读优惠、免费了才推送。只认会话。

func (s *Server) registerFreeWatchRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/free-watches", s.auth(s.apiFreeWatches))
	mux.HandleFunc("POST /api/free-watches", s.auth(s.apiFreeWatchCreate))
	mux.HandleFunc("POST /api/free-watches/batch", s.auth(s.apiFreeWatchBatch))
	mux.HandleFunc("GET /api/free-watches/sites", s.auth(s.apiFreeWatchSites))
	mux.HandleFunc("GET /api/free-watches/settings", s.auth(s.apiFreeWatchSettings))
	mux.HandleFunc("PUT /api/free-watches/settings", s.auth(s.apiFreeWatchSaveSettings))
	mux.HandleFunc("GET /api/free-watches/stats", s.auth(s.apiFreeWatchStats))
	mux.HandleFunc("PATCH /api/free-watches/{id}", s.auth(s.apiFreeWatchUpdate))
	mux.HandleFunc("POST /api/free-watches/{id}/cancel", s.auth(s.apiFreeWatchCancel))
}

func (s *Server) freeWatchService(w http.ResponseWriter) (*scheduler.FreeWatchWorker, *freewatch.Service, bool) {
	var worker *scheduler.FreeWatchWorker
	if s != nil && s.mgr != nil {
		worker = s.mgr.GetFreeWatchWorker()
	}
	if worker == nil || worker.Service() == nil {
		http.Error(w, "等免费服务没有启动", http.StatusServiceUnavailable)
		return nil, nil, false
	}
	return worker, worker.Service(), true
}

func writeFreeWatchError(w http.ResponseWriter, err error) {
	status := http.StatusInternalServerError
	switch {
	case errors.Is(err, freewatch.ErrInvalid):
		status = http.StatusBadRequest
	case errors.Is(err, freewatch.ErrNotFound):
		status = http.StatusNotFound
	case errors.Is(err, context.DeadlineExceeded):
		status = http.StatusGatewayTimeout
	}
	http.Error(w, err.Error(), status)
}

var freeWatchStatuses = []string{
	models.FreeWatchWatching, models.FreeWatchPushed, models.FreeWatchExpired, models.FreeWatchCanceled, models.FreeWatchFailed,
}

// freeWatchSources 是列表能筛的登记来源。
var freeWatchSources = []string{freewatch.SourceManual, freewatch.SourceBatch, freewatch.SourceApp, freewatch.SourceSearch}

// apiFreeWatches handles GET /api/free-watches?page=&page_size=&status=&source=&site=&q=&search_id=（#935 P2 起真分页）：
// 一页记录（新建的在前，page 从 1 开始，page_size 默认 50、最多 200）、合计条数与各状态的条数（不受筛选影响）。
// 以前的记录没写来源与不再等的原因，回应里按状态补上。
func (s *Server) apiFreeWatches(w http.ResponseWriter, r *http.Request) {
	_, svc, ok := s.freeWatchService(w)
	if !ok {
		return
	}
	q := r.URL.Query()
	page, size, ok := freeWatchPaging(q.Get("page"), q.Get("page_size"))
	if !ok {
		http.Error(w, "page 与 page_size 要是正整数，page_size 最多 200", http.StatusBadRequest)
		return
	}
	status, source := q.Get("status"), q.Get("source")
	if status != "" && !slices.Contains(freeWatchStatuses, status) {
		http.Error(w, "状态不对", http.StatusBadRequest)
		return
	}
	if source != "" && !slices.Contains(freeWatchSources, source) {
		http.Error(w, "来源不对", http.StatusBadRequest)
		return
	}
	var searchID uint
	if t := q.Get("search_id"); t != "" {
		n, err := strconv.ParseUint(t, 10, 64)
		if err != nil || n == 0 {
			http.Error(w, "search_id 要是正整数", http.StatusBadRequest)
			return
		}
		searchID = uint(n)
	}
	res, err := svc.Page(r.Context(), freewatch.Query{
		Status: status, Source: source, Site: strings.TrimSpace(q.Get("site")), Keyword: q.Get("q"), SearchID: searchID,
		Limit: size, Offset: (page - 1) * size,
	})
	if err != nil {
		writeFreeWatchError(w, err)
		return
	}
	for i := range res.Items {
		res.Items[i].Source = freewatch.SourceOf(res.Items[i])
		res.Items[i].EndReason = freewatch.EndReasonOf(res.Items[i])
	}
	writeJSON(w, map[string]any{"items": res.Items, "total": res.Total, "page": page, "page_size": size, "counts": res.Counts})
}

// freeWatchPaging 读分页参数：都可以不带（第 1 页、每页 50 条），带了要是正整数，每页最多 200 条。
func freeWatchPaging(pageText, sizeText string) (page, size int, ok bool) {
	page, size = 1, 50
	if pageText != "" {
		n, err := strconv.Atoi(pageText)
		if err != nil || n < 1 {
			return 0, 0, false
		}
		page = n
	}
	if sizeText != "" {
		n, err := strconv.Atoi(sizeText)
		if err != nil || n < 1 || n > 200 {
			return 0, 0, false
		}
		size = n
	}
	return page, size, true
}

// FreeWatchSettingsView 是等免费的设置（#935 P2）：现在的值（含新建时的默认天数 default_days）、在等的条数与各项能填的范围。
type FreeWatchSettingsView struct {
	freewatch.Settings
	Watching int64 `json:"watching"`
	Limits   any   `json:"limits"`
}

func (s *Server) freeWatchSettingsView(r *http.Request, svc *freewatch.Service, st freewatch.Settings) (FreeWatchSettingsView, error) {
	counts, err := svc.StatusCounts(r.Context())
	if err != nil {
		return FreeWatchSettingsView{}, err
	}
	return FreeWatchSettingsView{Settings: st, Watching: counts[models.FreeWatchWatching], Limits: freewatch.SettingLimits}, nil
}

// apiFreeWatchSettings handles GET /api/free-watches/settings。
func (s *Server) apiFreeWatchSettings(w http.ResponseWriter, r *http.Request) {
	_, svc, ok := s.freeWatchService(w)
	if !ok {
		return
	}
	v, err := s.freeWatchSettingsView(r, svc, svc.Settings(r.Context()))
	if err != nil {
		writeFreeWatchError(w, err)
		return
	}
	writeJSON(w, v)
}

// apiFreeWatchSaveSettings handles PUT /api/free-watches/settings：只带要改的项（见 freewatch.SettingsUpdate），越界回 400。
func (s *Server) apiFreeWatchSaveSettings(w http.ResponseWriter, r *http.Request) {
	_, svc, ok := s.freeWatchService(w)
	if !ok {
		return
	}
	var up freewatch.SettingsUpdate
	if !decodeStrictBody(w, r, &up) {
		return
	}
	st, err := svc.SaveSettings(r.Context(), up)
	if err != nil {
		writeFreeWatchError(w, err)
		return
	}
	v, err := s.freeWatchSettingsView(r, svc, st)
	if err != nil {
		writeFreeWatchError(w, err)
		return
	}
	writeJSON(w, v)
}

// apiFreeWatchStats handles GET /api/free-watches/stats?days=7|30|90（默认 30）：转化统计与各站点的请求用量。
func (s *Server) apiFreeWatchStats(w http.ResponseWriter, r *http.Request) {
	_, svc, ok := s.freeWatchService(w)
	if !ok {
		return
	}
	days := 30
	if t := r.URL.Query().Get("days"); t != "" {
		n, err := strconv.Atoi(t)
		if err != nil {
			http.Error(w, "天数只能是 7、30 或 90", http.StatusBadRequest)
			return
		}
		days = n
	}
	st, err := svc.Stats(r.Context(), days)
	if err != nil {
		writeFreeWatchError(w, err)
		return
	}
	writeJSON(w, st)
}

// apiFreeWatchCreate handles POST /api/free-watches：新建一条（见 freewatch.CreateInput），建好马上检查一次。
func (s *Server) apiFreeWatchCreate(w http.ResponseWriter, r *http.Request) {
	worker, svc, ok := s.freeWatchService(w)
	if !ok {
		return
	}
	var in freewatch.CreateInput
	if !decodeStrictBody(w, r, &in) {
		return
	}
	if searchOrchestrator != nil {
		if cached, found := searchOrchestrator.CachedTorrent(in.Site, in.TorrentID); found {
			in.HRKnown = true
			in.HasHR = in.HasHR || cached.HasHR
		}
	}
	row, err := svc.Create(r.Context(), in)
	if err != nil {
		writeFreeWatchError(w, err)
		return
	}
	worker.Trigger()
	writeJSON(w, row)
}

// apiFreeWatchBatch handles POST /api/free-watches/batch：关键字搜索里多选「批量等免费」（#935）。请求是
// freewatch.BatchInput（dry_run 为真时只算不写），回应是逐条结果与汇总。只登记，不推送；正式登记有新增时马上检查一轮。
func (s *Server) apiFreeWatchBatch(w http.ResponseWriter, r *http.Request) {
	worker, svc, ok := s.freeWatchService(w)
	if !ok {
		return
	}
	var in freewatch.BatchInput
	if !decodeStrictBody(w, r, &in) {
		return
	}
	in.Source = freewatch.SourceBatch
	in.Items = enrichFreeWatchItems(in.Items, nil)
	res, err := svc.CreateBatch(r.Context(), in)
	if err != nil {
		writeFreeWatchError(w, err)
		return
	}
	if !in.DryRun && res.Created > 0 {
		worker.Trigger()
	}
	writeJSON(w, res)
}

// enrichFreeWatchItems 用最近的搜索结果补全批量登记的条目：空的标题、副标题、体积、哈希用缓存里的，H&R 与免费取两者的「或」。
// hit 是 App 搜索记下的命中（为 nil 时不查）。缓存里没有时用请求里的。
func enrichFreeWatchItems(items []freewatch.BatchItem, hit func(site, id string) (freeWatchHit, bool)) []freewatch.BatchItem {
	out := make([]freewatch.BatchItem, len(items))
	for i, it := range items {
		if searchOrchestrator != nil {
			if c, ok := searchOrchestrator.CachedTorrent(it.Site, it.TorrentID); ok {
				if it.Title == "" {
					it.Title = c.Title
				}
				if it.Subtitle == "" {
					it.Subtitle = c.Subtitle
				}
				if it.SizeBytes <= 0 {
					it.SizeBytes = c.SizeBytes
				}
				if it.InfoHash == "" {
					it.InfoHash = c.InfoHash
				}
				it.HRKnown = true
				it.HasHR = it.HasHR || c.HasHR
				it.Free = it.Free || c.IsFree()
			}
		}
		if hit != nil {
			if h, ok := hit(it.Site, it.TorrentID); ok {
				if it.SizeBytes <= 0 {
					it.SizeBytes = h.size
				}
				it.HRKnown = true
				it.HasHR = it.HasHR || h.hasHR
				it.Free = it.Free || h.free
			}
		}
		out[i] = it
	}
	return out
}

// freeWatchHit 是 App 搜索记下的一条结果里批量登记用得上的：体积、H&R、免费。
type freeWatchHit struct {
	size        int64
	hasHR, free bool
}

// apiFreeWatchSites handles GET /api/free-watches/sites：能等免费的站点（启用着、能读种子详情）。
func (s *Server) apiFreeWatchSites(w http.ResponseWriter, r *http.Request) {
	_, svc, ok := s.freeWatchService(w)
	if !ok {
		return
	}
	out := []string{}
	if searchOrchestrator != nil {
		enabled := s.getEnabledSiteIDs()
		for _, name := range filterEnabledSites(searchOrchestrator.ListSites(), enabled) {
			if svc.Supports(name) {
				out = append(out, name)
			}
		}
	}
	slices.Sort(out)
	st := svc.Settings(r.Context())
	writeJSON(w, map[string]any{"sites": out, "max_days": st.MaxDays, "default_days": st.DefaultDays()})
}

// freeWatchUpdate 是改一条在等的：现在只能改到期时间。
type freeWatchUpdate struct {
	ExpiresAt time.Time `json:"expires_at"`
}

// apiFreeWatchUpdate handles PATCH /api/free-watches/{id} {expires_at}：改到期时间。
func (s *Server) apiFreeWatchUpdate(w http.ResponseWriter, r *http.Request) {
	_, svc, ok := s.freeWatchService(w)
	if !ok {
		return
	}
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var in freeWatchUpdate
	if !decodeStrictBody(w, r, &in) {
		return
	}
	row, err := svc.SetExpiry(r.Context(), id, in.ExpiresAt)
	if err != nil {
		writeFreeWatchError(w, err)
		return
	}
	writeJSON(w, row)
}

// apiFreeWatchCancel handles POST /api/free-watches/{id}/cancel：取消一条在等的。
func (s *Server) apiFreeWatchCancel(w http.ResponseWriter, r *http.Request) {
	_, svc, ok := s.freeWatchService(w)
	if !ok {
		return
	}
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	row, err := svc.Cancel(r.Context(), id)
	if err != nil {
		writeFreeWatchError(w, err)
		return
	}
	writeJSON(w, row)
}
