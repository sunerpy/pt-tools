package web

import (
	"errors"
	"io"
	"net/http"
	"slices"
	"strings"

	"github.com/sunerpy/pt-tools/global"
	"github.com/sunerpy/pt-tools/internal/freewatch"
	"github.com/sunerpy/pt-tools/models"
)

// App API v1 的等免费（#935 P1）：列表、批量登记（dry_run 只算不写）、取消。批量登记只写记录，从不推送：
// 免费了以后由后台检查照常重读详情、过免费门禁与推送闸门再推。

// AppFreeWatch 是一条等免费：不含下载、详情链接与密钥。时间是 Unix 秒，大小是字节。
type AppFreeWatch struct {
	ID           uint   `json:"id"`
	Site         string `json:"site"`
	TorrentID    string `json:"torrent_id"`
	Title        string `json:"title"`
	Subtitle     string `json:"subtitle,omitempty"`
	Size         int64  `json:"size"`
	HasHR        bool   `json:"has_hr"`
	HRSeedTimeH  int    `json:"hr_seed_time_h,omitempty"`
	DownloaderID uint   `json:"downloader_id"`
	Downloader   string `json:"downloader"`
	SavePath     string `json:"save_path,omitempty"`
	Category     string `json:"category,omitempty"`
	Tags         string `json:"tags,omitempty"`
	MediaType    string `json:"media_type,omitempty"`
	TMDBID       int    `json:"tmdb_id,omitempty"`
	Season       int    `json:"season,omitempty"`
	Status       string `json:"status"`
	// Source 是登记来源：manual 网页单条、batch 网页多选、app App API、search 搜索订阅
	Source string `json:"source"`
	// EndReason 是不再等的原因（在等的为空）：pushed 等到免费推送了、duplicate 推送时下载器里已有、elsewhere 已经从别处下载、
	// expired 到期、failed 连续读不到、user 用户取消、blocked 拉黑了、replaced 被同一搜索订阅的新版本换掉了
	EndReason string `json:"end_reason,omitempty"`
	// LastDiscount 是最近一次读到的优惠（NONE、FREE、2XFREE、PERCENT_50、PERCENT_30、PERCENT_70、2XUP、2X50；没读过时为空），
	// LastDiscountEndAt 是它的结束时间（没有时不带）
	LastDiscount      string `json:"last_discount,omitempty"`
	LastDiscountEndAt *int64 `json:"last_discount_end_at,omitempty"`
	// FirstFreeAt 是第一次读到免费的时间
	FirstFreeAt *int64 `json:"first_free_at,omitempty"`
	Message     string `json:"message,omitempty"`
	CheckCount  int    `json:"check_count"`
	Failures    int    `json:"failures"`
	NextCheckAt *int64 `json:"next_check_at,omitempty"`
	LastCheckAt *int64 `json:"last_check_at,omitempty"`
	ExpiresAt   int64  `json:"expires_at"`
	InfoHash    string `json:"info_hash,omitempty"`
	CreatedAt   int64  `json:"created_at"`
	UpdatedAt   int64  `json:"updated_at"`
}

// AppFreeWatchPage 是 GET /free-watches 的回应：一页记录、合计条数与各状态的条数（不受筛选影响）。
type AppFreeWatchPage struct {
	Items    []AppFreeWatch   `json:"items"`
	Total    int              `json:"total"`
	Page     int              `json:"page"`
	PageSize int              `json:"page_size"`
	Counts   map[string]int64 `json:"counts"`
}

// AppFreeWatchBatchRequest 是 POST /free-watches/batch。DownloaderID 为 0 时用默认下载器（同 /push）。
type AppFreeWatchBatchRequest struct {
	DryRun       bool                    `json:"dry_run"`
	DownloaderID uint                    `json:"downloader_id"`
	SavePath     string                  `json:"save_path"`
	Category     string                  `json:"category"`
	Tags         string                  `json:"tags"`
	Days         int                     `json:"days"`
	Items        []AppFreeWatchBatchItem `json:"items"`
}

// AppFreeWatchBatchItem 是要登记的一个种子；标题、体积、H&R、哈希可以不带（最近搜索过时按搜索结果补全）。
type AppFreeWatchBatchItem struct {
	Site      string `json:"site"`
	TorrentID string `json:"torrent_id"`
	Title     string `json:"title"`
	Subtitle  string `json:"subtitle"`
	Size      int64  `json:"size"`
	HasHR     bool   `json:"has_hr"`
	InfoHash  string `json:"info_hash"`
}

// AppFreeWatchBatchResult 是批量登记的汇总与逐条结果。
type AppFreeWatchBatchResult struct {
	DryRun       bool                          `json:"dry_run"`
	Total        int                           `json:"total"`
	Created      int                           `json:"created"`
	Skipped      map[string]int                `json:"skipped"`
	TotalSize    int64                         `json:"total_size"`
	UnknownSize  int                           `json:"unknown_size"`
	Watching     int64                         `json:"watching"`
	Limit        int                           `json:"limit"`
	DownloaderID uint                          `json:"downloader_id"`
	Downloader   string                        `json:"downloader"`
	Items        []AppFreeWatchBatchItemResult `json:"items"`
}

// AppFreeWatchBatchItemResult 是一条的结果：created、would_create 或 skipped（Reason 写原因）。
type AppFreeWatchBatchItemResult struct {
	Site      string `json:"site"`
	TorrentID string `json:"torrent_id"`
	Result    string `json:"result"`
	Reason    string `json:"reason,omitempty"`
	Message   string `json:"message,omitempty"`
	ID        uint   `json:"id,omitempty"`
}

// AppFreeWatchCancel 是 POST /free-watches/{id}/cancel 的请求体（可以不带）：Reason 最多 100 个字，写进说明。
type AppFreeWatchCancel struct {
	Reason string `json:"reason"`
}

var appFreeWatchSources = []string{freewatch.SourceManual, freewatch.SourceBatch, freewatch.SourceApp, freewatch.SourceSearch}

// appFreeWatchService 是等免费服务；没有启动时回 503。
func (s *Server) appFreeWatchService(w http.ResponseWriter) (*freewatch.Service, func(), bool) {
	if s != nil && s.mgr != nil {
		if worker := s.mgr.GetFreeWatchWorker(); worker != nil && worker.Service() != nil {
			return worker.Service(), worker.Trigger, true
		}
	}
	appError(w, http.StatusServiceUnavailable, "unavailable", "等免费服务没有启动")
	return nil, nil, false
}

// appFreeWatchDownloaders 是下载器编号到名字。
func appFreeWatchDownloaders() map[uint]string {
	out := map[uint]string{}
	if global.GlobalDB == nil {
		return out
	}
	var rows []models.DownloaderSetting
	if err := global.GlobalDB.DB.Select("id", "name").Find(&rows).Error; err == nil {
		for _, r := range rows {
			out[r.ID] = r.Name
		}
	}
	return out
}

func appFreeWatchView(w models.FreeWatch, names map[uint]string) AppFreeWatch {
	v := AppFreeWatch{
		ID: w.ID, Site: w.SiteName, TorrentID: w.TorrentID, Title: w.Title, Subtitle: w.Subtitle, Size: w.SizeBytes,
		HasHR: w.HasHR, HRSeedTimeH: w.HRSeedTimeH, DownloaderID: w.DownloaderID, Downloader: names[w.DownloaderID],
		SavePath: w.SavePath, Category: w.Category, Tags: w.Tags, MediaType: w.MediaType, TMDBID: w.TMDBID, Season: w.Season,
		Status: w.Status, Source: freewatch.SourceOf(w), EndReason: freewatch.EndReasonOf(w), LastDiscount: w.LastDiscount,
		Message: appRedactAddr(w.Message), CheckCount: w.CheckCount,
		Failures: w.Failures, ExpiresAt: w.ExpiresAt.Unix(), InfoHash: w.InfoHash,
		CreatedAt: w.CreatedAt.Unix(), UpdatedAt: w.UpdatedAt.Unix(),
	}
	if w.NextCheckAt != nil {
		t := w.NextCheckAt.Unix()
		v.NextCheckAt = &t
	}
	if w.LastCheckAt != nil {
		t := w.LastCheckAt.Unix()
		v.LastCheckAt = &t
	}
	if w.LastDiscountEndAt != nil {
		t := w.LastDiscountEndAt.Unix()
		v.LastDiscountEndAt = &t
	}
	if w.FirstFreeAt != nil {
		t := w.FirstFreeAt.Unix()
		v.FirstFreeAt = &t
	}
	return v
}

func (s *Server) appFreeWatches(w http.ResponseWriter, r *http.Request) {
	svc, _, ok := s.appFreeWatchService(w)
	if !ok {
		return
	}
	q := r.URL.Query()
	page, size, ok := appPaging(r, 100)
	if !ok {
		appError(w, http.StatusBadRequest, "invalid_argument", "page 与 page_size 要是正整数，page_size 最多 100")
		return
	}
	status, source := q.Get("status"), q.Get("source")
	if status != "" && !slices.Contains(freeWatchStatuses, status) {
		appError(w, http.StatusBadRequest, "invalid_argument", "status 只能是 watching、pushed、expired、canceled、failed")
		return
	}
	if source != "" && !slices.Contains(appFreeWatchSources, source) {
		appError(w, http.StatusBadRequest, "invalid_argument", "source 只能是 manual、batch、app、search")
		return
	}
	res, err := svc.Page(r.Context(), freewatch.Query{
		Status: status, Source: source, Site: strings.TrimSpace(q.Get("site")), TorrentID: strings.TrimSpace(q.Get("torrent_id")),
		Keyword: q.Get("q"), Limit: size, Offset: (page - 1) * size,
	})
	switch {
	case errors.Is(err, freewatch.ErrInvalid):
		appError(w, http.StatusBadRequest, "invalid_argument", err.Error())
		return
	case err != nil:
		appError(w, http.StatusInternalServerError, "internal", "读取等免费失败")
		return
	}
	names := appFreeWatchDownloaders()
	out := AppFreeWatchPage{Items: make([]AppFreeWatch, 0, len(res.Items)), Total: int(res.Total), Page: page, PageSize: size, Counts: map[string]int64{}}
	for _, row := range res.Items {
		out.Items = append(out.Items, appFreeWatchView(row, names))
	}
	for k, v := range res.Counts {
		out.Counts[k] = v
	}
	appJSON(w, out)
}

func (s *Server) appFreeWatchBatch(w http.ResponseWriter, r *http.Request) {
	svc, trigger, ok := s.appFreeWatchService(w)
	if !ok {
		return
	}
	var req AppFreeWatchBatchRequest
	if !appDecode(w, r, &req) {
		return
	}
	if len(req.Items) == 0 || len(req.Items) > freewatch.MaxBatchItems {
		appError(w, http.StatusBadRequest, "invalid_argument", "items 要有 1 到 200 条")
		return
	}
	dl, err := appDownloaderFor(req.DownloaderID)
	if err != nil {
		appError(w, http.StatusBadRequest, "invalid_argument", err.Error())
		return
	}
	in := freewatch.BatchInput{
		BatchTarget: freewatch.BatchTarget{DownloaderID: dl.ID, SavePath: req.SavePath, Category: req.Category, Tags: req.Tags, Days: req.Days},
		DryRun:      req.DryRun, Source: freewatch.SourceApp,
	}
	for _, it := range req.Items {
		in.Items = append(in.Items, freewatch.BatchItem{
			Site: it.Site, TorrentID: it.TorrentID, Title: it.Title, Subtitle: it.Subtitle, SizeBytes: it.Size, HasHR: it.HasHR, InfoHash: it.InfoHash,
		})
	}
	in.Items = enrichFreeWatchItems(in.Items, func(site, id string) (freeWatchHit, bool) {
		h, ok := lookupHit(site, id)
		return freeWatchHit{size: h.size, hasHR: h.hasHR, free: h.free}, ok
	})
	res, err := svc.CreateBatch(r.Context(), in)
	switch {
	case errors.Is(err, freewatch.ErrInvalid):
		appError(w, http.StatusBadRequest, "invalid_argument", err.Error())
		return
	case err != nil:
		appError(w, http.StatusInternalServerError, "internal", "保存等免费失败")
		return
	}
	if !req.DryRun && res.Created > 0 {
		trigger()
	}
	out := AppFreeWatchBatchResult{
		DryRun: res.DryRun, Total: res.Total, Created: res.Created, Skipped: res.Skipped, TotalSize: res.TotalSizeBytes,
		UnknownSize: res.UnknownSize, Watching: res.Watching, Limit: res.Limit, DownloaderID: dl.ID, Downloader: dl.Name,
		Items: make([]AppFreeWatchBatchItemResult, 0, len(res.Items)),
	}
	for _, it := range res.Items {
		out.Items = append(out.Items, AppFreeWatchBatchItemResult{
			Site: it.Site, TorrentID: it.TorrentID, Result: it.Result, Reason: it.Reason, Message: appRedactAddr(it.Message), ID: it.ID,
		})
	}
	appSetAuditArgs(r, map[string]any{"dry_run": req.DryRun, "items": len(req.Items), "created": res.Created, "skipped": res.Skipped})
	appSetOutcome(r, freeWatchBatchOutcome(res))
	appJSON(w, out)
}

// freeWatchBatchOutcome 是批量登记写进审计的结果：试算、或者只因去重（已有记录、推送过、拉黑、同批重复）跳过时是
// success；有条目因为满了、站点不能等、写错被跳过时，有新增记 error:partial，没有新增记 error:none_created。
func freeWatchBatchOutcome(res *freewatch.BatchResult) string {
	if res.DryRun {
		return "success"
	}
	problems := res.Skipped[freewatch.SkipLimit] + res.Skipped[freewatch.SkipSiteUnsupported] + res.Skipped[freewatch.SkipInvalid]
	switch {
	case problems == 0:
		return "success"
	case res.Created > 0:
		return "error:partial"
	}
	return "error:none_created"
}

func (s *Server) appFreeWatchCancel(w http.ResponseWriter, r *http.Request) {
	svc, _, ok := s.appFreeWatchService(w)
	if !ok {
		return
	}
	id, ok := appID(w, r)
	if !ok {
		return
	}
	var body AppFreeWatchCancel
	if !appOptionalBody(w, r, &body) {
		return
	}
	// 审计只记前 100 个字：原因的长度在服务里才校验，超长的请求也会记一行
	appSetAuditArgs(r, map[string]any{"id": id, "reason": appClipRunes(body.Reason, 100)})
	row, err := svc.CancelWithReason(r.Context(), id, body.Reason)
	switch {
	case errors.Is(err, freewatch.ErrNotFound):
		appError(w, http.StatusNotFound, "not_found", "没有这条等免费")
		return
	case errors.Is(err, freewatch.ErrNotWatching):
		appError(w, http.StatusConflict, "conflict", "这一条已经不在等了")
		return
	case errors.Is(err, freewatch.ErrInvalid):
		appError(w, http.StatusBadRequest, "invalid_argument", err.Error())
		return
	case err != nil:
		appError(w, http.StatusInternalServerError, "internal", "取消等免费失败")
		return
	}
	appJSON(w, appFreeWatchView(*row, appFreeWatchDownloaders()))
}

// appClipRunes 截到前 n 个字。
func appClipRunes(s string, n int) string {
	if r := []rune(s); len(r) > n {
		return string(r[:n])
	}
	return s
}

// appOptionalBody 用在请求体可以不带的写接口：不带或只有空白时什么也不做；带了就严格解析（最多 1 MiB，
// 拒绝不认识的字段与多出来的内容）。
func appOptionalBody(w http.ResponseWriter, r *http.Request, dst any) bool {
	b, err := io.ReadAll(http.MaxBytesReader(w, r.Body, appMaxBody))
	if err != nil {
		appError(w, http.StatusBadRequest, "invalid_body", "请求格式错误: "+err.Error())
		return false
	}
	if strings.TrimSpace(string(b)) == "" {
		return true
	}
	r.Body = io.NopCloser(strings.NewReader(string(b)))
	return appDecode(w, r, dst)
}
