package web

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/sunerpy/pt-tools/core"
	"github.com/sunerpy/pt-tools/global"
	ptinternal "github.com/sunerpy/pt-tools/internal"
	"github.com/sunerpy/pt-tools/internal/events"
	"github.com/sunerpy/pt-tools/internal/guard"
	"github.com/sunerpy/pt-tools/models"
	v2 "github.com/sunerpy/pt-tools/site/v2"
	"github.com/sunerpy/pt-tools/thirdpart/downloader"
	"github.com/sunerpy/pt-tools/thirdpart/downloader/qbit"
)

type DownloaderTorrentItem struct {
	DownloaderID   uint    `json:"downloader_id"`
	DownloaderName string  `json:"downloader_name"`
	DownloaderType string  `json:"downloader_type"`
	TaskID         string  `json:"task_id"`
	InfoHash       string  `json:"info_hash"`
	Title          string  `json:"title"`
	Progress       float64 `json:"progress"`
	Seeds          int     `json:"seeds"`
	Connections    int     `json:"connections"`
	Size           int64   `json:"size"`
	AddedAt        int64   `json:"added_at"`
	CompletedAt    int64   `json:"completed_at"`
	Ratio          float64 `json:"ratio"`
	State          string  `json:"state"`
	SavePath       string  `json:"save_path"`
	Category       string  `json:"category"`
	Tags           string  `json:"tags"`
	UploadSpeed    int64   `json:"upload_speed"`
	DownloadSpeed  int64   `json:"download_speed"`
	ETA            int64   `json:"eta"`
}

// DownloaderFailure 记录一台没能取到数据的下载器。
//
// 为什么要有它：这个接口会聚合多台下载器，以前某一台连不上就静默 continue，
// 然后照样返回 200 —— 前端看到的是一份「少了一台下载器的种子」的完整列表，
// 既没法提示用户，也无从判断数字为什么不对。设计文档 §5 的 partial 态
// （「14 个站点里 12 个成功时，页面既不该整体报错也不该假装正常」）就是为这种情形定的，
// 而要表达它，响应里必须带上失败信息。
type DownloaderFailure struct {
	DownloaderID   uint   `json:"downloader_id"`
	DownloaderName string `json:"downloader_name"`
	Error          string `json:"error"`
}

type DownloaderTorrentsResponse struct {
	Items    []DownloaderTorrentItem `json:"items"`
	Total    int                     `json:"total"`
	Page     int                     `json:"page"`
	PageSize int                     `json:"page_size"`
	// Failures 为空表示所有已启用的下载器都取到了数据。非空即 partial：
	// Items 里的数据是真的，但不完整。
	Failures []DownloaderFailure `json:"failures,omitempty"`
}

type TorrentActionTarget struct {
	DownloaderID uint   `json:"downloader_id"`
	TaskID       string `json:"task_id"`
}

type BatchTorrentActionRequest struct {
	Action   string                `json:"action"`
	Targets  []TorrentActionTarget `json:"targets"`
	SavePath string                `json:"save_path"`
}

type DownloaderCapability struct {
	DownloaderID      uint   `json:"downloader_id"`
	DownloaderName    string `json:"downloader_name"`
	DownloaderType    string `json:"downloader_type"`
	CanPause          bool   `json:"can_pause"`
	CanResume         bool   `json:"can_resume"`
	CanDelete         bool   `json:"can_delete"`
	CanDeleteWithData bool   `json:"can_delete_with_data"`
	CanSetLocation    bool   `json:"can_set_location"`
	CanAddTorrent     bool   `json:"can_add_torrent"`
	CanRecheck        bool   `json:"can_recheck"`
	CanViewFiles      bool   `json:"can_view_files"`
	CanViewTrackers   bool   `json:"can_view_trackers"`
	// CanExportTorrent 表示能把种子导出成 .torrent（qBittorrent 4.5 起；实际版本在调用时再核对）。
	CanExportTorrent bool `json:"can_export_torrent"`
	// CanEditTrackers 表示能修改种子的 tracker 地址（qBittorrent 与 Transmission 都支持）。
	CanEditTrackers bool `json:"can_edit_trackers"`
	// CanKeep 表示能一键加、去「保留」标签（pt-tools-keep）：qBittorrent 用标签，Transmission 用 labels。
	CanKeep bool `json:"can_keep"`
}

type DownloaderCapabilitiesResponse struct {
	Items []DownloaderCapability `json:"items"`
}

type TorrentDetailRequest struct {
	DownloaderID uint   `json:"downloader_id"`
	TaskID       string `json:"task_id"`
}

type TorrentDetailFile struct {
	Index    int     `json:"index"`
	Name     string  `json:"name"`
	Size     int64   `json:"size"`
	Progress float64 `json:"progress"`
	Priority int     `json:"priority"`
}

type TorrentDetailTracker struct {
	URL     string `json:"url"`
	Status  int    `json:"status"`
	Peers   int    `json:"peers"`
	Seeds   int    `json:"seeds"`
	Leeches int    `json:"leeches"`
	Message string `json:"message"`
}

type TorrentDetailResponse struct {
	Torrent  DownloaderTorrentItem  `json:"torrent"`
	Files    []TorrentDetailFile    `json:"files"`
	Trackers []TorrentDetailTracker `json:"trackers"`
	Features DownloaderCapability   `json:"features"`
}

type BatchTorrentActionResult struct {
	DownloaderID   uint   `json:"downloader_id"`
	DownloaderName string `json:"downloader_name"`
	TaskID         string `json:"task_id"`
	Success        bool   `json:"success"`
	Message        string `json:"message,omitempty"`
}

type BatchTorrentActionResponse struct {
	SuccessCount int                        `json:"success_count"`
	FailedCount  int                        `json:"failed_count"`
	Results      []BatchTorrentActionResult `json:"results"`
}

type AddDownloaderTorrentRequest struct {
	DownloaderIDs []uint `json:"downloader_ids"`
	SourceURL     string `json:"source_url"`
	MagnetLink    string `json:"magnet_link"`
	TorrentBase64 string `json:"torrent_base64"`
	SavePath      string `json:"save_path"`
	Category      string `json:"category"`
	Tags          string `json:"tags"`
	AddPaused     bool   `json:"add_paused"`
}

type AddDownloaderTorrentResult struct {
	DownloaderID   uint   `json:"downloader_id"`
	DownloaderName string `json:"downloader_name"`
	Success        bool   `json:"success"`
	TaskID         string `json:"task_id,omitempty"`
	Hash           string `json:"hash,omitempty"`
	Message        string `json:"message,omitempty"`
}

type AddDownloaderTorrentResponse struct {
	SuccessCount int                          `json:"success_count"`
	FailedCount  int                          `json:"failed_count"`
	Results      []AddDownloaderTorrentResult `json:"results"`
}

type downloaderRecord struct {
	ID   uint
	Name string
	Type string
	// URL 只用于「按机器缓存版本号」的键：换了地址就是换了一台机器（见 clientVersionOf）
	URL string
}

func (s *Server) apiDownloaderTorrents(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}

	q := torrentQuery{Page: 1, PageSize: 100}
	if p := r.URL.Query().Get("page"); p != "" {
		if v, err := strconv.Atoi(p); err == nil && v > 0 {
			q.Page = v
		}
	}
	if ps := r.URL.Query().Get("page_size"); ps != "" {
		if v, err := strconv.Atoi(ps); err == nil {
			if v == 0 {
				q.PageSize = 0
			} else if v > 0 && v <= 500 {
				q.PageSize = v
			}
		}
	}

	q.Search = strings.ToLower(strings.TrimSpace(r.URL.Query().Get("search")))
	q.State = strings.TrimSpace(r.URL.Query().Get("state"))
	// 「活动中」不是下载器的一种状态，是「此刻在传数据」；只有这个网页接口认它，App API 的 state 不变
	if q.State == torrentFilterActive {
		q.State, q.Active = "", true
	}
	downloaderIDStr := strings.TrimSpace(r.URL.Query().Get("downloader_id"))
	q.SortBy = strings.TrimSpace(r.URL.Query().Get("sort_by"))
	q.SortOrder = strings.TrimSpace(r.URL.Query().Get("sort_order"))
	q.Category = strings.TrimSpace(r.URL.Query().Get("category"))
	q.Tag = strings.TrimSpace(r.URL.Query().Get("tag"))

	if downloaderIDStr != "" {
		id64, err := strconv.ParseUint(downloaderIDStr, 10, 64)
		if err != nil {
			http.Error(w, "无效的 downloader_id", http.StatusBadRequest)
			return
		}
		id := uint(id64)
		q.DownloaderID = &id
	}

	resp, err := s.collectDownloaderTorrents(r.Context(), q)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	writeJSON(w, resp)
}

// torrentFilterActive 是网页「状态」里的「活动中」：上传或下载速度大于 0 的任务，不管下载器报的是哪种状态。
// qBittorrent 把没人下载的做种（stalledUP）算作做种、没速度的下载（stalledDL）算作下载，光看状态挑不出它们。
const torrentFilterActive = "active"

// torrentQuery 是聚合各下载器种子列表的筛选、排序与分页。Search 要先转成小写；PageSize 为 0 时不分页。
// Active 只留此刻在传数据的任务（见 torrentFilterActive）。
type torrentQuery struct {
	Page, PageSize               int
	Search, State, Category, Tag string
	Active                       bool
	DownloaderID                 *uint
	SortBy, SortOrder            string
}

// collectDownloaderTorrents 取各启用下载器的种子，筛选、排序、分页；一台取不到时记进 Failures，不让整个列表失败。
func (s *Server) collectDownloaderTorrents(ctx context.Context, q torrentQuery) (DownloaderTorrentsResponse, error) {
	records, err := s.listEnabledDownloaderRecords(q.DownloaderID)
	if err != nil {
		return DownloaderTorrentsResponse{}, err
	}

	dm := s.getDownloaderManager()
	if dm == nil {
		return DownloaderTorrentsResponse{}, errors.New("下载器管理器未初始化")
	}

	items := make([]DownloaderTorrentItem, 0)
	// 逐台记录失败而不是只打日志：不上报的话前端拿到的是一份静默缺料的列表
	failures := make([]DownloaderFailure, 0)
	for _, rec := range records {
		dl, dlErr := acquireDownloader(ctx, dm, rec.Name)
		if dlErr != nil {
			global.GetSlogger().Warnf("[DownloaderTorrents] 获取下载器失败: name=%s, err=%v", rec.Name, dlErr)
			failures = append(failures, DownloaderFailure{
				DownloaderID: rec.ID, DownloaderName: rec.Name, Error: dlErr.Error(),
			})
			continue
		}

		torrents, listErr := dl.GetAllTorrents()
		if listErr != nil {
			global.GetSlogger().Warnf("[DownloaderTorrents] 获取种子失败: downloader=%s, err=%v", rec.Name, listErr)
			failures = append(failures, DownloaderFailure{
				DownloaderID: rec.ID, DownloaderName: rec.Name, Error: listErr.Error(),
			})
			continue
		}

		for _, t := range torrents {
			if q.State != "" && string(t.State) != q.State {
				continue
			}
			if q.Active && t.UploadSpeed <= 0 && t.DownloadSpeed <= 0 {
				continue
			}

			if q.Search != "" {
				// 画板 18 的 q 写的是「搜索标题、分类、标签…」，所以分类与标签也要参与匹配：
				// 只匹配标题时那句占位文字是在许一个做不到的承诺。
				haystacks := []string{t.Name, t.InfoHash, rec.Name, t.Category, t.Tags}
				hit := false
				for _, h := range haystacks {
					if h != "" && strings.Contains(strings.ToLower(h), q.Search) {
						hit = true
						break
					}
				}
				if !hit {
					continue
				}
			}

			if q.Category != "" && t.Category != q.Category {
				continue
			}

			if q.Tag != "" {
				tagFound := false
				for _, tag := range strings.Split(t.Tags, ",") {
					if strings.TrimSpace(tag) == q.Tag {
						tagFound = true
						break
					}
				}
				if !tagFound {
					continue
				}
			}

			progress := t.Progress
			if progress <= 1 {
				progress *= 100
			}

			items = append(items, DownloaderTorrentItem{
				DownloaderID:   rec.ID,
				DownloaderName: rec.Name,
				DownloaderType: rec.Type,
				TaskID:         t.ID,
				InfoHash:       t.InfoHash,
				Title:          t.Name,
				Progress:       progress,
				Seeds:          t.NumSeeds,
				Connections:    t.NumPeers,
				Size:           t.TotalSize,
				AddedAt:        t.DateAdded,
				CompletedAt:    t.CompletionOn,
				Ratio:          t.Ratio,
				State:          string(t.State),
				SavePath:       t.SavePath,
				Category:       t.Category,
				Tags:           t.Tags,
				UploadSpeed:    t.UploadSpeed,
				DownloadSpeed:  t.DownloadSpeed,
				ETA:            t.ETA,
			})
		}
	}

	sortOrder, sortBy := q.SortOrder, q.SortBy
	if sortOrder != "asc" && sortOrder != "desc" {
		sortOrder = "desc"
	}
	if sortBy == "" {
		sortBy = "added_at"
	}
	sort.Slice(items, func(i, j int) bool {
		cmp := compareDownloaderTorrentItem(items[i], items[j], sortBy)
		if sortOrder == "asc" {
			return cmp < 0
		}
		return cmp > 0
	})

	total := len(items)
	start := 0
	end := total
	if q.PageSize > 0 {
		start = (q.Page - 1) * q.PageSize
		if start > total {
			start = total
		}
		end = start + q.PageSize
		if end > total {
			end = total
		}
	}

	return DownloaderTorrentsResponse{
		Items:    items[start:end],
		Total:    total,
		Page:     q.Page,
		PageSize: q.PageSize,
		Failures: failures,
	}, nil
}

func (s *Server) apiDownloaderCapabilities(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}

	records, err := s.listEnabledDownloaderRecords(nil)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	items := make([]DownloaderCapability, 0, len(records))
	for _, rec := range records {
		items = append(items, downloaderCapabilityFromRecord(rec))
	}

	writeJSON(w, DownloaderCapabilitiesResponse{Items: items})
}

// registerDownloaderHubRoutes 注册下载器控制台那一组接口。
//
// 单独抽出来是为了让测试能走**真实的 mux**：任务详情的地址是路径形式
// `/api/downloader-torrents/{id}/{task_id}`，而处理器一度只读查询串 —— 直接调处理器的测试
// 拿查询串传参，正好绕过了这个不一致，于是「详情打不开」在测试里看不出来。
func (s *Server) registerDownloaderHubRoutes(mux *http.ServeMux) {
	mux.HandleFunc("/api/downloader-torrents", s.auth(s.apiDownloaderTorrents))
	mux.HandleFunc("/api/downloader-torrents/transfer-stats", s.auth(s.apiDownloaderTransferStats))
	mux.HandleFunc("/api/downloader-torrents/seeding-stats", s.auth(s.apiDownloaderSeedingStats))
	mux.HandleFunc("/api/downloader-torrents/capabilities", s.auth(s.apiDownloaderCapabilities))
	mux.HandleFunc("/api/downloader-torrents/meta", s.auth(s.apiDownloaderTorrentMeta))
	mux.HandleFunc("/api/downloader-torrents/batch-action", s.auth(s.apiDownloaderTorrentActions))
	mux.HandleFunc("/api/downloader-torrents/add", s.auth(s.apiAddDownloaderTorrent))
	mux.HandleFunc("/api/downloader-torrents/", s.auth(s.apiDownloaderTorrentDetail))
}

// detailTargetOf 解析任务详情的目标。
//
// 前端用的是**路径形式** `/api/downloader-torrents/{downloader_id}/{task_id}`
// （api/index.ts 的 downloaderTorrentsApi.detail），而这个处理器原来只读查询串，
// 于是真实入口恒定 400「downloader_id 和 task_id 不能为空」——「任务详情」在生产里
// 根本打不开。两头从一开始就不一致（git blame 到 214b998），之所以一直没被发现：
// 已有的成功用例直接调处理器并用查询串传参，绕过了 mux；浏览器验收那边又被假数据接住了。
//
// 两种形式都接：路径形式是前端契约，查询串形式保留给已有调用方与手工排查。
func detailTargetOf(r *http.Request) (idStr, taskID string) {
	idStr = strings.TrimSpace(r.URL.Query().Get("downloader_id"))
	taskID = strings.TrimSpace(r.URL.Query().Get("task_id"))
	if idStr != "" && taskID != "" {
		return idStr, taskID
	}

	rest := strings.TrimPrefix(r.URL.Path, "/api/downloader-torrents/")
	parts := strings.SplitN(rest, "/", 2)
	if len(parts) != 2 {
		return idStr, taskID
	}
	if idStr == "" {
		idStr = strings.TrimSpace(parts[0])
	}
	if taskID == "" {
		// task_id 里可能有被转义的字符（前端用 encodeURIComponent 编过）
		if decoded, err := url.PathUnescape(parts[1]); err == nil {
			taskID = strings.TrimSpace(decoded)
		} else {
			taskID = strings.TrimSpace(parts[1])
		}
	}
	return idStr, taskID
}

func (s *Server) apiDownloaderTorrentDetail(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}

	downloaderIDStr, taskID := detailTargetOf(r)
	if downloaderIDStr == "" || taskID == "" {
		http.Error(w, "downloader_id 和 task_id 不能为空", http.StatusBadRequest)
		return
	}

	id64, err := strconv.ParseUint(downloaderIDStr, 10, 64)
	if err != nil {
		http.Error(w, "无效的 downloader_id", http.StatusBadRequest)
		return
	}
	downloaderID := uint(id64)

	recordMap, err := s.getDownloaderRecordMap()
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	rec, ok := recordMap[downloaderID]
	if !ok {
		http.Error(w, "下载器不存在", http.StatusNotFound)
		return
	}

	dm := s.getDownloaderManager()
	if dm == nil {
		http.Error(w, "下载器管理器未初始化", http.StatusInternalServerError)
		return
	}

	dl, err := acquireDownloader(r.Context(), dm, rec.Name)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadGateway)
		return
	}

	t, err := dl.GetTorrent(taskID)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadGateway)
		return
	}

	files, err := dl.GetTorrentFiles(taskID)
	if err != nil {
		files = []downloader.TorrentFile{}
	}

	trackers, err := dl.GetTorrentTrackers(taskID)
	if err != nil {
		trackers = []downloader.TorrentTracker{}
	}

	progress := t.Progress
	if progress <= 1 {
		progress *= 100
	}

	resp := TorrentDetailResponse{
		Torrent: DownloaderTorrentItem{
			DownloaderID:   rec.ID,
			DownloaderName: rec.Name,
			DownloaderType: rec.Type,
			TaskID:         t.ID,
			InfoHash:       t.InfoHash,
			Title:          t.Name,
			Progress:       progress,
			Seeds:          t.NumSeeds,
			Connections:    t.NumPeers,
			Size:           t.TotalSize,
			AddedAt:        t.DateAdded,
			CompletedAt:    t.CompletionOn,
			Ratio:          t.Ratio,
			State:          string(t.State),
			SavePath:       t.SavePath,
			Category:       t.Category,
			Tags:           t.Tags,
			UploadSpeed:    t.UploadSpeed,
			DownloadSpeed:  t.DownloadSpeed,
			ETA:            t.ETA,
		},
		Files:    make([]TorrentDetailFile, 0, len(files)),
		Trackers: make([]TorrentDetailTracker, 0, len(trackers)),
		Features: downloaderCapabilityFromRecord(rec),
	}

	for _, f := range files {
		resp.Files = append(resp.Files, TorrentDetailFile{
			Index:    f.Index,
			Name:     f.Name,
			Size:     f.Size,
			Progress: f.Progress,
			Priority: f.Priority,
		})
	}

	for _, tr := range trackers {
		resp.Trackers = append(resp.Trackers, TorrentDetailTracker{
			URL:     tr.URL,
			Status:  tr.Status,
			Peers:   tr.Peers,
			Seeds:   tr.Seeds,
			Leeches: tr.Leeches,
			Message: tr.Message,
		})
	}

	writeJSON(w, resp)
}

func (s *Server) apiDownloaderTorrentActions(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}

	var req BatchTorrentActionRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	if len(req.Targets) == 0 {
		writeJSON(w, BatchTorrentActionResponse{})
		return
	}

	if strings.TrimSpace(req.Action) == "" {
		http.Error(w, "action 不能为空", http.StatusBadRequest)
		return
	}

	resp, err := s.runTorrentActions(r.Context(), req)
	if errors.Is(err, errUnsupportedAction) {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	writeJSON(w, resp)
}

var errUnsupportedAction = errors.New("不支持的 action")

// 连数据删时只删了种子的说明：确实共用数据，或者读不到文件列表、没法确认（qBittorrent 不建子文件夹的多文件种子）。
const (
	sharedDataKeptNote = "数据还被这台下载器里别的种子用着（例如辅种），只删了种子、留下数据"
	unsureDataKeptNote = "读不到文件列表，没法确认数据有没有被这台下载器里别的种子用着，只删了种子、留下数据"
)

// splitSharedTargets 把连数据删的一批分成三组：数据确实还被这一批以外的种子用着的（shared）、读不到文件列表没法确认的
// （unsure），这两组只删种子；以及可以连数据删的（rest，含下载器里已经没有的）。读不到种子列表时返回错误（不删）。
func splitSharedTargets(dl downloader.Downloader, targets []TorrentActionTarget) (shared, unsure, rest []TorrentActionTarget, err error) {
	if len(targets) == 0 {
		return nil, nil, nil, nil
	}
	all, err := dl.GetAllTorrents()
	if err != nil {
		return nil, nil, nil, err
	}
	byID := make(map[string]downloader.Torrent, len(all))
	for _, t := range all {
		byID[t.ID] = t
		byID[strings.ToLower(t.InfoHash)] = t
	}
	var sel []downloader.Torrent
	targetOf := map[string]TorrentActionTarget{}
	deleting := map[string]bool{}
	for _, tg := range targets {
		t, ok := byID[tg.TaskID]
		if !ok {
			t, ok = byID[strings.ToLower(tg.TaskID)]
		}
		if !ok {
			rest = append(rest, tg)
			continue
		}
		sel = append(sel, t)
		targetOf[downloader.TorrentKey(t)] = tg
		deleting[downloader.TorrentKey(t)] = true
	}
	ds := downloader.NewDataSharing(all, downloader.FilesOf(dl))
	withData, keepData := ds.KeepSharedData(sel)
	for _, t := range keepData {
		sure, _ := ds.Check(t)
		if slices.ContainsFunc(sure, func(o downloader.Torrent) bool { return !deleting[downloader.TorrentKey(o)] }) {
			shared = append(shared, targetOf[downloader.TorrentKey(t)])
		} else {
			unsure = append(unsure, targetOf[downloader.TorrentKey(t)])
		}
	}
	for _, t := range withData {
		rest = append(rest, targetOf[downloader.TorrentKey(t)])
	}
	return shared, unsure, rest, nil
}

// removeTargets 删一批种子（withData 时连数据），整批失败时逐个再删；成功的结果带上 note。
func removeTargets(dl downloader.Downloader, rec downloaderRecord, targets []TorrentActionTarget, withData bool, note string,
	resp *BatchTorrentActionResponse,
) {
	if len(targets) == 0 {
		return
	}
	ids := make([]string, 0, len(targets))
	for _, tg := range targets {
		ids = append(ids, tg.TaskID)
	}
	ok := func(tg TorrentActionTarget) {
		resp.SuccessCount++
		resp.Results = append(resp.Results, BatchTorrentActionResult{
			DownloaderID: tg.DownloaderID, DownloaderName: rec.Name, TaskID: tg.TaskID, Success: true, Message: note,
		})
	}
	if dl.RemoveTorrents(ids, withData) == nil {
		for _, tg := range targets {
			ok(tg)
		}
		return
	}
	for _, tg := range targets {
		if err := dl.RemoveTorrent(tg.TaskID, withData); err != nil {
			failTargets(rec, []TorrentActionTarget{tg}, err.Error(), resp)
			continue
		}
		ok(tg)
	}
}

// failTargets 把一批种子记成没做成，原因是 msg。
func failTargets(rec downloaderRecord, targets []TorrentActionTarget, msg string, resp *BatchTorrentActionResponse) {
	for _, tg := range targets {
		resp.FailedCount++
		resp.Results = append(resp.Results, BatchTorrentActionResult{
			DownloaderID: tg.DownloaderID, DownloaderName: rec.Name, TaskID: tg.TaskID, Success: false, Message: msg,
		})
	}
}

// runTorrentActions 对一批种子做同一个操作（暂停、继续、删除、连数据删除、改保存目录、重新校验、保留、取消保留），按下载器分组，
// 整批失败时逐个重试，返回每个种子的结果。不认识的操作返回 errUnsupportedAction。
func (s *Server) runTorrentActions(ctx context.Context, req BatchTorrentActionRequest) (BatchTorrentActionResponse, error) {
	action := strings.TrimSpace(req.Action)
	switch action {
	case "pause", "resume", "delete", "delete_with_files", "set_location", "recheck", "keep", "unkeep":
	default:
		return BatchTorrentActionResponse{}, errUnsupportedAction
	}

	dm := s.getDownloaderManager()
	if dm == nil {
		return BatchTorrentActionResponse{}, errors.New("下载器管理器未初始化")
	}

	records, err := s.getDownloaderRecordMap()
	if err != nil {
		return BatchTorrentActionResponse{}, err
	}

	resp := BatchTorrentActionResponse{Results: make([]BatchTorrentActionResult, 0, len(req.Targets))}
	groupedTargets := make(map[uint][]TorrentActionTarget)
	for _, target := range req.Targets {
		groupedTargets[target.DownloaderID] = append(groupedTargets[target.DownloaderID], target)
	}

	for downloaderID, targets := range groupedTargets {
		rec, ok := records[downloaderID]
		if !ok {
			for _, target := range targets {
				resp.FailedCount++
				resp.Results = append(resp.Results, BatchTorrentActionResult{
					DownloaderID: target.DownloaderID,
					TaskID:       target.TaskID,
					Success:      false,
					Message:      "下载器不存在",
				})
			}
			continue
		}

		dl, dlErr := acquireDownloader(ctx, dm, rec.Name)
		if dlErr != nil {
			for _, target := range targets {
				resp.FailedCount++
				resp.Results = append(resp.Results, BatchTorrentActionResult{
					DownloaderID:   target.DownloaderID,
					DownloaderName: rec.Name,
					TaskID:         target.TaskID,
					Success:        false,
					Message:        dlErr.Error(),
				})
			}
			continue
		}

		ids := make([]string, 0, len(targets))
		for _, target := range targets {
			ids = append(ids, target.TaskID)
		}

		switch action {
		case "keep", "unkeep":
			keepTorrents(dl, rec, targets, action == "keep", &resp)
		case "delete_with_files":
			// 数据还被这台下载器里这一批以外的种子用着（辅种和原种子共用一份数据）：只删种子、留下数据，否则另一个种子就坏了。
			// 读不到种子列表时不删（没法确认）
			shared, unsure, rest, err := splitSharedTargets(dl, targets)
			if err != nil {
				failTargets(rec, targets, "读不到下载器里的种子，没法确认数据有没有别的种子用着，没有删除: "+err.Error(), &resp)
				continue
			}
			removeTargets(dl, rec, shared, false, sharedDataKeptNote, &resp)
			removeTargets(dl, rec, unsure, false, unsureDataKeptNote, &resp)
			removeTargets(dl, rec, rest, true, "", &resp)
		case "pause", "resume", "delete":
			var batchErr error
			switch action {
			case "pause":
				batchErr = dl.PauseTorrents(ids)
			case "resume":
				batchErr = dl.ResumeTorrents(ids)
			case "delete":
				batchErr = dl.RemoveTorrents(ids, false)
			}

			if batchErr == nil {
				for _, target := range targets {
					resp.SuccessCount++
					resp.Results = append(resp.Results, BatchTorrentActionResult{
						DownloaderID:   target.DownloaderID,
						DownloaderName: rec.Name,
						TaskID:         target.TaskID,
						Success:        true,
					})
				}
				continue
			}

			for _, target := range targets {
				var singleErr error
				switch action {
				case "pause":
					singleErr = dl.PauseTorrent(target.TaskID)
				case "resume":
					singleErr = dl.ResumeTorrent(target.TaskID)
				case "delete":
					singleErr = dl.RemoveTorrent(target.TaskID, false)
				}

				if singleErr != nil {
					resp.FailedCount++
					resp.Results = append(resp.Results, BatchTorrentActionResult{
						DownloaderID:   target.DownloaderID,
						DownloaderName: rec.Name,
						TaskID:         target.TaskID,
						Success:        false,
						Message:        singleErr.Error(),
					})
					continue
				}

				resp.SuccessCount++
				resp.Results = append(resp.Results, BatchTorrentActionResult{
					DownloaderID:   target.DownloaderID,
					DownloaderName: rec.Name,
					TaskID:         target.TaskID,
					Success:        true,
				})
			}
		case "set_location", "recheck":
			for _, target := range targets {
				var opErr error
				switch action {
				case "set_location":
					if strings.TrimSpace(req.SavePath) == "" {
						opErr = downloader.ErrInvalidConfig
					} else {
						opErr = dl.SetTorrentSavePath(target.TaskID, req.SavePath)
					}
				case "recheck":
					opErr = dl.RecheckTorrent(target.TaskID)
				}

				if opErr != nil {
					resp.FailedCount++
					resp.Results = append(resp.Results, BatchTorrentActionResult{
						DownloaderID:   target.DownloaderID,
						DownloaderName: rec.Name,
						TaskID:         target.TaskID,
						Success:        false,
						Message:        opErr.Error(),
					})
					continue
				}

				resp.SuccessCount++
				resp.Results = append(resp.Results, BatchTorrentActionResult{
					DownloaderID:   target.DownloaderID,
					DownloaderName: rec.Name,
					TaskID:         target.TaskID,
					Success:        true,
				})
			}
		}
	}

	return resp, nil
}

func (s *Server) apiAddDownloaderTorrent(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}

	var req AddDownloaderTorrentRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	if strings.TrimSpace(req.SourceURL) == "" && strings.TrimSpace(req.MagnetLink) == "" && strings.TrimSpace(req.TorrentBase64) == "" {
		http.Error(w, "请提供 source_url、magnet_link 或 torrent_base64", http.StatusBadRequest)
		return
	}

	dm := s.getDownloaderManager()
	if dm == nil {
		http.Error(w, "下载器管理器未初始化", http.StatusInternalServerError)
		return
	}

	var records []downloaderRecord
	if len(req.DownloaderIDs) > 0 {
		recMap, err := s.getDownloaderRecordMap()
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		for _, id := range req.DownloaderIDs {
			rec, ok := recMap[id]
			if ok {
				records = append(records, rec)
			}
		}
	} else {
		allRecords, err := s.listEnabledDownloaderRecords(nil)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		records = allRecords
	}

	if len(records) == 0 {
		http.Error(w, "没有可用下载器", http.StatusBadRequest)
		return
	}

	opt := downloader.AddTorrentOptions{
		AddAtPaused: req.AddPaused,
		SavePath:    req.SavePath,
		Category:    req.Category,
		Tags:        req.Tags,
	}
	// 下载器页面直接加任务：明确的用户操作，不要求免费，也不承诺到期暂停（没有站点资格可依据）
	policy := ptinternal.AdmissionPolicy{SourceKind: ptinternal.SourceKindDownloaderAdd, SafetyMargin: ptinternal.DefaultSafetyMargin()}
	if d := ptinternal.CheckAdmission(policy, nil, policy.Now()); !d.Allow {
		http.Error(w, d.Reason, http.StatusConflict)
		return
	}

	var torrentBytes []byte
	if strings.TrimSpace(req.TorrentBase64) != "" {
		decoded, err := base64.StdEncoding.DecodeString(strings.TrimSpace(req.TorrentBase64))
		if err != nil {
			http.Error(w, "torrent_base64 无效", http.StatusBadRequest)
			return
		}
		torrentBytes = decoded
	}

	source := strings.TrimSpace(req.MagnetLink)
	if source == "" {
		source = strings.TrimSpace(req.SourceURL)
	}

	// 分享率保护：按种子文件的 tracker（种子地址按主机名）认站点，站点已触发时不添加。磁力链接认不出站点，放行
	site := downloaderAddSite(newDownloaderAddResolver(), torrentBytes, source)
	if _, tripped := guard.Default().Tripped(site); tripped {
		http.Error(w, ptinternal.GuardBlockedMessage(site), http.StatusConflict)
		return
	}

	resp := AddDownloaderTorrentResponse{Results: make([]AddDownloaderTorrentResult, 0, len(records))}
	for _, rec := range records {
		dl, err := acquireDownloader(r.Context(), dm, rec.Name)
		if err != nil {
			resp.FailedCount++
			resp.Results = append(resp.Results, AddDownloaderTorrentResult{
				DownloaderID:   rec.ID,
				DownloaderName: rec.Name,
				Success:        false,
				Message:        err.Error(),
			})
			continue
		}
		item := addToDownloader(r.Context(), dl, rec, site, torrentBytes, source, opt)
		if item.Success {
			resp.SuccessCount++
		} else {
			resp.FailedCount++
		}
		resp.Results = append(resp.Results, item)
	}

	writeJSON(w, resp)
}

// newDownloaderAddResolver 是下载器页面直接添加时认站点用的解析器（测试里换成只认测试站点的）。
var newDownloaderAddResolver = v2.NewTrackerResolver

// downloaderAddSite 认出下载器页面直接添加的种子属于哪个站点（分享率保护按站点拦）：有种子文件时按文件里的 tracker，
// 否则按种子地址的主机名（站点的下载链接）。磁力链接与认不出的返回空（放行）。
func downloaderAddSite(resolver *v2.TrackerResolver, torrentBytes []byte, source string) string {
	if len(torrentBytes) > 0 {
		parsed, err := v2.ParseTorrent(torrentBytes)
		if err != nil {
			return ""
		}
		urls := []string{parsed.Announce}
		for _, tier := range parsed.AnnounceList {
			urls = append(urls, tier...)
		}
		for _, u := range urls {
			if id, ok := resolver.Resolve(u); ok {
				return id
			}
		}
		return ""
	}
	if source == "" || strings.HasPrefix(strings.ToLower(source), "magnet:") {
		return ""
	}
	if id, ok := resolver.Resolve(source); ok {
		return id
	}
	return ""
}

// addToDownloader 把种子加进一台下载器：分享率保护（持站点读锁到加入返回）、磁盘保护，再加入。
// 锁的顺序与推送一样：先保护读锁，再 PushMutex（在 reserveDownloaderAddDiskBudget 里）。
func addToDownloader(ctx context.Context, dl downloader.Downloader, rec downloaderRecord, site string, torrentBytes []byte, source string,
	opt downloader.AddTorrentOptions,
) AddDownloaderTorrentResult {
	item := AddDownloaderTorrentResult{DownloaderID: rec.ID, DownloaderName: rec.Name}
	hold, err := guard.Default().Hold(site)
	if err != nil {
		item.Message = ptinternal.GuardBlockedMessage(site)
		return item
	}
	defer hold()
	release, err := reserveDownloaderAddDiskBudget(ctx, dl, torrentBytes, source)
	if err != nil {
		item.Message = err.Error()
		return item
	}

	var result downloader.AddTorrentResult
	if len(torrentBytes) > 0 {
		result, err = dl.AddTorrentFileEx(torrentBytes, opt)
	} else {
		result, err = dl.AddTorrentEx(source, opt)
	}
	// 推送前辅种缓存的这台下载器的种子列表里没有刚加的这个（报错时也丢：可能其实加进去了，#933 刷流评审）
	ptinternal.ForgetPushList(rec.ID)
	if err != nil || !result.Success {
		release()
	}
	if err != nil {
		item.Message = err.Error()
		return item
	}
	item.Success, item.TaskID, item.Hash, item.Message = result.Success, result.ID, result.Hash, fmt.Sprint(result.Message)
	return item
}

// reserveDownloaderAddDiskBudget executes the disk-protect gate for the manual
// "add torrent" endpoint. On success it returns the function that gives the
// reservation back (call it when the add fails); a successful add keeps the
// reservation until the torrent shows up in the downloader (see
// ptinternal.PendingForGate). When disk protection is disabled it reserves
// nothing and the returned function does nothing.
//
// Magnet / URL sources cannot be sized before the metadata is fetched, so they
// are rejected when disk protection is on. This closes a bypass where a user
// could submit a magnet and skip the gate entirely.
func reserveDownloaderAddDiskBudget(ctx context.Context, dl downloader.Downloader, torrentBytes []byte, source string) (release func(), err error) {
	noop := func() {}
	glOnly, err := core.NewConfigStore(global.GlobalDB).GetGlobalOnly()
	if err != nil || !glOnly.CleanupDiskProtect || glOnly.CleanupMinDiskSpaceGB <= 0 {
		return noop, nil
	}

	if len(torrentBytes) == 0 {
		return noop, fmt.Errorf("[磁盘保护] 已启用，无法在添加前确定 magnet/URL 种子大小: %s。请改用 .torrent 文件上传，或在全局设置中关闭磁盘保护。", source)
	}

	torrentSize, sizeErr := qbit.ComputeTorrentSize(torrentBytes)
	if sizeErr != nil {
		return noop, fmt.Errorf("种子文件无效，无法解析大小: %w", sizeErr)
	}
	// 算不出 hash 时预留照样记，只是认不出它什么时候出现在下载器里（等过期或清理监控清零）
	torrentHash, _ := qbit.ComputeTorrentHash(torrentBytes)

	mu := ptinternal.PushMutex()
	mu.Lock()
	defer mu.Unlock()

	freeSpace, spaceErr := dl.GetClientFreeSpace(ctx)
	if spaceErr != nil {
		return noop, fmt.Errorf("[磁盘保护] %s: 获取磁盘空间失败，拒绝添加: %w", dl.GetName(), spaceErr)
	}
	pendingBytes, pendingErr := ptinternal.PendingForGate(ctx, dl, dl.GetName())
	if pendingErr != nil {
		pendingBytes = 0
	}
	budget := ptinternal.GetDiskBudget()
	effectiveFreeBytes := freeSpace - pendingBytes - budget.Reserved()
	if effectiveFreeBytes < 0 {
		effectiveFreeBytes = 0
	}
	minBytes := int64(glOnly.CleanupMinDiskSpaceGB * 1024 * 1024 * 1024)
	if effectiveFreeBytes-torrentSize < minBytes {
		effGB := float64(effectiveFreeBytes) / (1024 * 1024 * 1024)
		tGB := float64(torrentSize) / (1024 * 1024 * 1024)
		freeGB := float64(freeSpace) / (1024 * 1024 * 1024)
		pendingGB := float64(pendingBytes) / (1024 * 1024 * 1024)
		reservedGB := float64(budget.Reserved()) / (1024 * 1024 * 1024)
		global.GetSlogger().Warnf("[磁盘保护] %s: 空间不足 (qBit可用 %.1f GB - 下载中待占用 %.1f GB - 本进程预留 %.1f GB = 有效 %.1f GB；有效 - 种子 %.1f GB < 保底 %.1f GB)，跳过手动添加",
			dl.GetName(), freeGB, pendingGB, reservedGB, effGB, tGB, glOnly.CleanupMinDiskSpaceGB)
		if glOnly.CleanupEnabled && glOnly.CleanupEmergency {
			events.Publish(events.Event{Type: events.DiskSpaceLow, Source: "downloader-add", At: time.Now()})
		}
		return noop, fmt.Errorf("磁盘空间不足 (有效 %.1f GB - 种子 %.1f GB < %.1f GB)", effGB, tGB, glOnly.CleanupMinDiskSpaceGB)
	}
	return budget.ReserveTorrent(dl.GetName(), torrentHash, torrentSize), nil
}

// downloaderAcquireTimeout 是 Web 请求获取下载器实例的预算上限。
//
// 下载器连不上时，manager 会在后台按重连策略跑最长约 31s 的退避序列。HTTP 请求
// 不能等它：前端每 30s 全局轮询一次，浏览器对同一来源只有 6 个并发连接，几个卡住
// 的请求就能把连接池占满，整个页面随之取不到任何数据。所以这里只给一个短预算，
// 拿不到就跳过这台下载器，让后台那次尝试自己跑完并缓存结果。
const downloaderAcquireTimeout = 3 * time.Second

// acquireDownloader 在有界预算内获取下载器实例，供所有 HTTP 处理器使用。
//
// 与 dm.GetDownloader 的区别只在「等多久」：已就绪的实例照样瞬时返回，
// 需要新建连时最多等 downloaderAcquireTimeout，也受请求自身取消的约束。
func acquireDownloader(
	ctx context.Context,
	dm *downloader.DownloaderManager,
	name string,
) (downloader.Downloader, error) {
	acquireCtx, cancel := context.WithTimeout(ctx, downloaderAcquireTimeout)
	defer cancel()
	return dm.GetDownloaderContext(acquireCtx, name)
}

func (s *Server) getDownloaderRecordMap() (map[uint]downloaderRecord, error) {
	var settings []models.DownloaderSetting
	if err := global.GlobalDB.DB.Where("enabled = ?", true).Find(&settings).Error; err != nil {
		return nil, err
	}

	result := make(map[uint]downloaderRecord, len(settings))
	for _, dl := range settings {
		result[dl.ID] = downloaderRecord{ID: dl.ID, Name: dl.Name, Type: dl.Type}
	}
	return result, nil
}

func (s *Server) listEnabledDownloaderRecords(filterID *uint) ([]downloaderRecord, error) {
	var settings []models.DownloaderSetting
	tx := global.GlobalDB.DB.Where("enabled = ?", true)
	if filterID != nil {
		tx = tx.Where("id = ?", *filterID)
	}
	if err := tx.Find(&settings).Error; err != nil {
		return nil, err
	}

	result := make([]downloaderRecord, 0, len(settings))
	for _, dl := range settings {
		result = append(result, downloaderRecord{ID: dl.ID, Name: dl.Name, Type: dl.Type, URL: dl.URL})
	}
	return result, nil
}

func downloaderCapabilityFromRecord(rec downloaderRecord) DownloaderCapability {
	return DownloaderCapability{
		DownloaderID:      rec.ID,
		DownloaderName:    rec.Name,
		DownloaderType:    rec.Type,
		CanPause:          true,
		CanResume:         true,
		CanDelete:         true,
		CanDeleteWithData: true,
		CanSetLocation:    true,
		CanAddTorrent:     true,
		CanRecheck:        true,
		CanViewFiles:      true,
		CanViewTrackers:   true,
		CanExportTorrent:  rec.Type == string(downloader.DownloaderQBittorrent),
		CanEditTrackers:   true,
		CanKeep:           rec.Type == string(downloader.DownloaderQBittorrent) || rec.Type == string(downloader.DownloaderTransmission),
	}
}

func compareDownloaderTorrentItem(a, b DownloaderTorrentItem, sortBy string) int {
	switch sortBy {
	case "downloader_name":
		return strings.Compare(strings.ToLower(a.DownloaderName), strings.ToLower(b.DownloaderName))
	case "downloader_type":
		return strings.Compare(strings.ToLower(a.DownloaderType), strings.ToLower(b.DownloaderType))
	case "title":
		return strings.Compare(strings.ToLower(a.Title), strings.ToLower(b.Title))
	case "progress":
		return compareFloat64(a.Progress, b.Progress)
	case "seeds":
		return compareInt(a.Seeds, b.Seeds)
	case "connections":
		return compareInt(a.Connections, b.Connections)
	case "size":
		return compareInt64(a.Size, b.Size)
	case "upload_speed":
		return compareInt64(a.UploadSpeed, b.UploadSpeed)
	case "download_speed":
		return compareInt64(a.DownloadSpeed, b.DownloadSpeed)
	case "total_speed":
		// 大多数任务速度是 0：速度相同按添加日期排，不然这一大片的先后每次刷新都可能换
		if c := compareInt64(a.UploadSpeed+a.DownloadSpeed, b.UploadSpeed+b.DownloadSpeed); c != 0 {
			return c
		}
		return compareInt64(a.AddedAt, b.AddedAt)
	case "added_at":
		return compareInt64(a.AddedAt, b.AddedAt)
	case "completed_at":
		return compareInt64(a.CompletedAt, b.CompletedAt)
	case "ratio":
		return compareFloat64(a.Ratio, b.Ratio)
	case "state":
		return strings.Compare(strings.ToLower(a.State), strings.ToLower(b.State))
	case "eta":
		return compareInt64(a.ETA, b.ETA)
	default:
		return compareInt64(a.AddedAt, b.AddedAt)
	}
}

func compareInt(a, b int) int {
	if a < b {
		return -1
	}
	if a > b {
		return 1
	}
	return 0
}

func compareInt64(a, b int64) int {
	if a < b {
		return -1
	}
	if a > b {
		return 1
	}
	return 0
}

func compareFloat64(a, b float64) int {
	if a < b {
		return -1
	}
	if a > b {
		return 1
	}
	return 0
}

type DownloaderTorrentMetaResponse struct {
	Categories []string `json:"categories"`
	Tags       []string `json:"tags"`
}

func (s *Server) apiDownloaderTorrentMeta(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}

	records, err := s.listEnabledDownloaderRecords(nil)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	dm := s.getDownloaderManager()
	if dm == nil {
		http.Error(w, "下载器管理器未初始化", http.StatusInternalServerError)
		return
	}

	categorySet := make(map[string]struct{})
	tagSet := make(map[string]struct{})

	for _, rec := range records {
		dl, dlErr := acquireDownloader(r.Context(), dm, rec.Name)
		if dlErr != nil {
			continue
		}

		torrents, listErr := dl.GetAllTorrents()
		if listErr != nil {
			continue
		}

		for _, t := range torrents {
			if t.Category != "" {
				categorySet[t.Category] = struct{}{}
			}
			if t.Tags != "" {
				for _, tag := range strings.Split(t.Tags, ",") {
					trimmed := strings.TrimSpace(tag)
					if trimmed != "" {
						tagSet[trimmed] = struct{}{}
					}
				}
			}
		}
	}

	categories := make([]string, 0, len(categorySet))
	for cat := range categorySet {
		categories = append(categories, cat)
	}
	sort.Strings(categories)

	tags := make([]string, 0, len(tagSet))
	for tag := range tagSet {
		tags = append(tags, tag)
	}
	sort.Strings(tags)

	writeJSON(w, DownloaderTorrentMetaResponse{
		Categories: categories,
		Tags:       tags,
	})
}

type DownloaderTransferStatsResponse struct {
	TotalUploadSpeed       int64                        `json:"total_upload_speed"`
	TotalDownloadSpeed     int64                        `json:"total_download_speed"`
	TotalUploaded          int64                        `json:"total_uploaded"`
	TotalDownloaded        int64                        `json:"total_downloaded"`
	TotalSessionUploaded   int64                        `json:"total_session_uploaded"`
	TotalSessionDownloaded int64                        `json:"total_session_downloaded"`
	TotalFreeSpace         int64                        `json:"total_free_space"`
	Downloaders            []DownloaderTransferStatItem `json:"downloaders"`
	// SpeedHistory 是最近的总速度采样（首页的速度柱，旧的在前；只有 transfer-stats 接口给）
	SpeedHistory []SpeedSample `json:"speed_history,omitempty"`
}

type DownloaderTransferStatItem struct {
	DownloaderID      uint   `json:"downloader_id"`
	DownloaderName    string `json:"downloader_name"`
	DownloaderType    string `json:"downloader_type"`
	UploadSpeed       int64  `json:"upload_speed"`
	DownloadSpeed     int64  `json:"download_speed"`
	Uploaded          int64  `json:"uploaded"`
	Downloaded        int64  `json:"downloaded"`
	SessionUploaded   int64  `json:"session_uploaded"`
	SessionDownloaded int64  `json:"session_downloaded"`
	FreeSpace         int64  `json:"free_space"`
	// Reachable 表示这一轮是否真的从这台下载器取到了数据（状态或剩余空间任一成功）。
	//
	// 为什么必须显式给出：本条目**只要能取到实例就会被追加**，取数失败时各字段留零值。
	// 于是「出现在 downloaders 里」只证明实例构造成功，不证明客户端连得上 ——
	// acquireDownloader 可能命中缓存实例，Transmission 的实现在普通 RPC 网络失败后
	// 也不会清掉缓存的 healthy 标志。前端曾据此显示「已连接」，那是会说谎的。
	Reachable bool `json:"reachable"`
	// Error 是这一轮失败的原因（取到数据时为空）。给人看的诊断，不参与聚合。
	Error string `json:"error,omitempty"`
	// ClientVersion 是下载器自报的版本（画板 41 状态栏那格的第三段）。
	//
	// 取不到就留空：它是背景信息，不该让这个接口因为多问一句版本而变慢或失败。
	// 值在 Server 上按「id + URL」缓存，所以每台只在第一次连上时问一次。
	ClientVersion string `json:"client_version,omitempty"`
}

// clientVersionOf 返回下载器自报的版本，带缓存。
//
// 缓存键带 URL：换了地址就是换了一台机器，旧版本号不能再用。
// 两个实现（qBittorrent 的 /api/v2/app/version、Transmission 的 session-get）都是一次
// 真实 HTTP 往返且自己不缓存，而调用方是 30 秒一拍的 transfer-stats —— 不缓存就等于
// 给每拍加一次往返。版本只在用户升级下载器时才变，缓存到进程结束足够。
func (s *Server) clientVersionOf(id uint, url string, dl downloader.Downloader) string {
	key := fmt.Sprintf("%d|%s", id, url)

	s.clientVersionMu.RLock()
	cached, ok := s.clientVersions[key]
	s.clientVersionMu.RUnlock()
	if ok {
		return cached
	}

	v, err := dl.GetClientVersion()
	if err != nil || strings.TrimSpace(v) == "" {
		// 不缓存失败：下次这台连上了应该能问到
		return ""
	}
	v = strings.TrimSpace(v)

	s.clientVersionMu.Lock()
	s.clientVersions[key] = v
	s.clientVersionMu.Unlock()
	return v
}

func (s *Server) apiDownloaderTransferStats(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}

	records, err := s.listEnabledDownloaderRecords(nil)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	dm := s.getDownloaderManager()
	if dm == nil {
		http.Error(w, "下载器管理器未初始化", http.StatusInternalServerError)
		return
	}

	resp := s.collectTransferStats(r.Context(), dm, records)
	resp.SpeedHistory = s.speeds.snapshot()
	writeJSON(w, resp)
}

// transferProbeParallel 是同时探测几台下载器。
const transferProbeParallel = 4

// collectTransferStats 读这些下载器现在的传输状态与剩余空间，几台同时探测。取不到实例的那台不在结果里；
// 取到实例但状态与剩余空间都读不出来的记 Reachable=false 与原因。ctx 结束时不再等还没回来的那几台
// （它们的请求有各自的超时），已经读到的照常给。顺序和 records 一样。
func (s *Server) collectTransferStats(ctx context.Context, dm *downloader.DownloaderManager, records []downloaderRecord) DownloaderTransferStatsResponse {
	type probe struct {
		i    int
		item DownloaderTransferStatItem
		ok   bool
	}
	results := make(chan probe, len(records))
	sem := make(chan struct{}, transferProbeParallel)
	for i, rec := range records {
		go func() {
			select {
			case sem <- struct{}{}:
			case <-ctx.Done():
				results <- probe{i: i}
				return
			}
			defer func() { <-sem }()
			item, ok := s.probeTransfer(ctx, dm, rec)
			results <- probe{i: i, item: item, ok: ok}
		}()
	}
	got := make([]*DownloaderTransferStatItem, len(records))
collect:
	for range records {
		select {
		case p := <-results:
			if p.ok {
				got[p.i] = &p.item
			}
		case <-ctx.Done():
			break collect
		}
	}
	resp := DownloaderTransferStatsResponse{
		Downloaders: make([]DownloaderTransferStatItem, 0, len(records)),
	}
	answered := 0
	for _, item := range got {
		if item == nil {
			continue
		}
		if item.Reachable {
			answered++
		}
		resp.TotalUploadSpeed += item.UploadSpeed
		resp.TotalDownloadSpeed += item.DownloadSpeed
		resp.TotalUploaded += item.Uploaded
		resp.TotalDownloaded += item.Downloaded
		resp.TotalSessionUploaded += item.SessionUploaded
		resp.TotalSessionDownloaded += item.SessionDownloaded
		resp.TotalFreeSpace += item.FreeSpace
		resp.Downloaders = append(resp.Downloaders, *item)
	}
	if len(records) > 0 {
		s.speeds.record(SpeedSample{
			At: time.Now(), Down: resp.TotalDownloadSpeed, Up: resp.TotalUploadSpeed, Answered: answered, Total: len(records),
		})
	}
	return resp
}

// probeTransfer 读一台下载器的传输状态、剩余空间与版本；取不到实例时 ok 为假。
func (s *Server) probeTransfer(ctx context.Context, dm *downloader.DownloaderManager, rec downloaderRecord) (DownloaderTransferStatItem, bool) {
	dl, dlErr := acquireDownloader(ctx, dm, rec.Name)
	if dlErr != nil {
		return DownloaderTransferStatItem{}, false
	}

	item := DownloaderTransferStatItem{
		DownloaderID:   rec.ID,
		DownloaderName: rec.Name,
		DownloaderType: rec.Type,
	}

	status, statusErr := dl.GetClientStatus()
	if statusErr == nil {
		item.UploadSpeed = status.UpSpeed
		item.DownloadSpeed = status.DlSpeed
		item.Uploaded = status.UpData
		item.Downloaded = status.DlData
		item.SessionUploaded = status.SessionUpData
		item.SessionDownloaded = status.SessionDlData
	}

	freeSpace, fsErr := dl.GetClientFreeSpace(ctx)
	if fsErr == nil {
		item.FreeSpace = freeSpace
	}

	// 两个探测任一成功就算连得上：有的客户端（或权限配置）拿不到剩余空间，
	// 但状态照样能回，那台机器是活的。两个都失败才是「这一轮没连上」。
	item.Reachable = statusErr == nil || fsErr == nil
	if !item.Reachable {
		item.Error = statusErr.Error()
	} else {
		// 只在连得上的时候问版本，且问到就缓存 —— 断线的那台不必为这一格再等一次超时
		item.ClientVersion = s.clientVersionOf(rec.ID, rec.URL, dl)
	}
	return item, true
}
