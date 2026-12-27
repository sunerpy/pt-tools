// MIT License
// Copyright (c) 2025 pt-tools

package web

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"

	"github.com/sunerpy/pt-tools/global"
	"github.com/sunerpy/pt-tools/internal"
	v2 "github.com/sunerpy/pt-tools/site/v2"
	"github.com/sunerpy/pt-tools/thirdpart/downloader/qbit"
)

// TorrentPushRequest 种子推送请求
type TorrentPushRequest struct {
	// 种子信息（二选一）
	DownloadURL string `json:"downloadUrl,omitempty"` // 种子下载链接（内部API路径）
	TorrentID   string `json:"torrentId,omitempty"`   // 种子ID

	// 下载器配置
	DownloaderIDs []uint `json:"downloaderIds"`       // 目标下载器ID列表
	SavePath      string `json:"savePath,omitempty"`  // 保存路径（可选）
	Category      string `json:"category,omitempty"`  // 分类
	Tags          string `json:"tags,omitempty"`      // 标签
	AutoStart     *bool  `json:"autoStart,omitempty"` // false 要求暂停添加，true 或未指定时仍遵守下载器的设置

	// 种子元信息（用于日志和数据库记录）
	TorrentTitle string `json:"torrentTitle,omitempty"`
	SourceSite   string `json:"sourceSite,omitempty"`
	SizeBytes    int64  `json:"sizeBytes,omitempty"`
	// HasHR 是搜索结果里这个种子带 H&R 标记（#936）：加进下载器以后记进种子记录，自动删种按它保护
	HasHR bool `json:"hasHR,omitempty"`

	// 条目（可选，按条目搜索的结果里推送时带上）：写进种子记录，整理入库按它整理，不再识别
	MediaType string `json:"mediaType,omitempty"` // movie 或 tv
	TMDBID    int    `json:"tmdbId,omitempty"`
	Season    int    `json:"season,omitempty"` // 剧集的季
	// ItemSubdir 为真时按条目建子目录（要带条目）：保存路径（空的是每台下载器的默认保存路径）下按订阅设置里的模板起名的一级子目录
	ItemSubdir bool `json:"itemSubdir,omitempty"`

	// Reseed 是推送前辅种（#933）：空串不查（和以前一样）；ask 先看下载器里有没有同一个种子或文件完全相同的种子，
	// 有的话不推，回 reseed 让用户选；reseed 是用户选了改为辅种；download 是用户选了照常下载（不查）
	Reseed string `json:"reseed,omitempty"`
	// ReseedDownloaderID、ReseedSourceHash 是 reseed=reseed 时带回的、先问时找到的原种子：只核对它，不重新挑
	ReseedDownloaderID uint   `json:"reseedDownloaderId,omitempty"`
	ReseedSourceHash   string `json:"reseedSourceHash,omitempty"`
}

// 推送前辅种的选择（TorrentPushRequest.Reseed）。
const (
	pushReseedAsk      = "ask"
	pushReseedChoose   = "reseed"
	pushReseedDownload = "download"
)

// TorrentPushResponse 种子推送响应
type TorrentPushResponse struct {
	Success bool                    `json:"success"`
	Results []TorrentPushResultItem `json:"results"`
	Message string                  `json:"message,omitempty"`
	// Reseed 只在 reseed=ask、找到了时有：这次没有推送，等用户选
	Reseed *TorrentPushReseed `json:"reseed,omitempty"`
}

// TorrentPushReseed 是推送前辅种找到的（#933）。Kind：same_hash 是同一个种子已经在别的下载器里；same_files 是有文件完全相同的种子
// （SourceComplete 是它下完了没有，没下完时不能改为辅种）；reseeding 是这个种子已经有进行中的辅种任务。
type TorrentPushReseed struct {
	Kind           string  `json:"kind"`
	DownloaderID   uint    `json:"downloaderId"`
	DownloaderName string  `json:"downloaderName"`
	SourceName     string  `json:"sourceName,omitempty"`
	SourceHash     string  `json:"sourceHash,omitempty"`
	SourceComplete bool    `json:"sourceComplete"`
	SourceProgress float64 `json:"sourceProgress"`
	Message        string  `json:"message"`
}

// TorrentPushResultItem 单个下载器的推送结果
type TorrentPushResultItem struct {
	DownloaderID   uint   `json:"downloaderId"`
	DownloaderName string `json:"downloaderName"`
	Success        bool   `json:"success"`
	Skipped        bool   `json:"skipped,omitempty"` // 种子已存在时跳过
	Message        string `json:"message,omitempty"`
	TorrentHash    string `json:"torrentHash,omitempty"`
}

// BatchTorrentPushRequest 批量种子推送请求
type BatchTorrentPushRequest struct {
	Torrents      []TorrentPushItem `json:"torrents"`
	DownloaderIDs []uint            `json:"downloaderIds"`
	SavePath      string            `json:"savePath,omitempty"`
	Category      string            `json:"category,omitempty"`
	Tags          string            `json:"tags,omitempty"`
	AutoStart     *bool             `json:"autoStart,omitempty"`
}

// TorrentPushItem 批量推送中的单个种子项
type TorrentPushItem struct {
	DownloadURL  string `json:"downloadUrl,omitempty"`
	TorrentID    string `json:"torrentId,omitempty"`
	TorrentTitle string `json:"torrentTitle,omitempty"`
	SourceSite   string `json:"sourceSite,omitempty"`
	SizeBytes    int64  `json:"sizeBytes,omitempty"`
	HasHR        bool   `json:"hasHR,omitempty"`
	// 条目（可选，同 TorrentPushRequest）
	MediaType string `json:"mediaType,omitempty"`
	TMDBID    int    `json:"tmdbId,omitempty"`
	Season    int    `json:"season,omitempty"`
}

// BatchTorrentPushResponse 批量推送响应
type BatchTorrentPushResponse struct {
	Success      bool                         `json:"success"`
	TotalCount   int                          `json:"totalCount"`
	SuccessCount int                          `json:"successCount"`
	SkippedCount int                          `json:"skippedCount"` // 跳过的数量（种子已存在）
	FailedCount  int                          `json:"failedCount"`
	Results      []BatchTorrentPushResultItem `json:"results"`
}

// BatchTorrentPushResultItem 批量推送单项结果
type BatchTorrentPushResultItem struct {
	TorrentTitle string                  `json:"torrentTitle"`
	SourceSite   string                  `json:"sourceSite"`
	Success      bool                    `json:"success"`
	Skipped      bool                    `json:"skipped,omitempty"` // 所有下载器都跳过时为true
	Message      string                  `json:"message,omitempty"`
	Results      []TorrentPushResultItem `json:"results,omitempty"`
}

// apiTorrentPush handles POST /api/v2/torrents/push
// Push a single torrent to one or more downloaders
func (s *Server) apiTorrentPush(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}

	var req TorrentPushRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, fmt.Sprintf("Invalid request body: %v", err), http.StatusBadRequest)
		return
	}

	// Validate request
	if req.DownloadURL == "" {
		http.Error(w, "downloadUrl is required", http.StatusBadRequest)
		return
	}

	if len(req.DownloaderIDs) == 0 {
		http.Error(w, "At least one downloaderId is required", http.StatusBadRequest)
		return
	}
	switch req.Reseed {
	case "", pushReseedAsk, pushReseedChoose, pushReseedDownload:
	default:
		http.Error(w, "reseed must be ask, reseed or download", http.StatusBadRequest)
		return
	}

	// Process push
	response := s.processTorrentPush(r, req)
	writeJSON(w, response)
}

// apiTorrentBatchPush handles POST /api/v2/torrents/batch-push
// Push multiple torrents to one or more downloaders
func (s *Server) apiTorrentBatchPush(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}

	var req BatchTorrentPushRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, fmt.Sprintf("Invalid request body: %v", err), http.StatusBadRequest)
		return
	}

	// Validate request
	if len(req.Torrents) == 0 {
		http.Error(w, "At least one torrent is required", http.StatusBadRequest)
		return
	}

	if len(req.DownloaderIDs) == 0 {
		http.Error(w, "At least one downloaderId is required", http.StatusBadRequest)
		return
	}

	// Process batch push
	response := s.processBatchTorrentPush(r, req)
	writeJSON(w, response)
}

// processTorrentPush processes a single torrent push request
// 复用 internal.PushTorrentToDownloader 逻辑，支持数据库记录
func (s *Server) processTorrentPush(r *http.Request, req TorrentPushRequest) TorrentPushResponse {
	ctx := r.Context()
	response := TorrentPushResponse{
		Success: true,
		Results: make([]TorrentPushResultItem, 0, len(req.DownloaderIDs)),
	}

	// 解析 downloadUrl 获取 siteID 和 torrentID
	parsed, err := parseDownloadURL(req.DownloadURL)
	if err != nil {
		response.Success = false
		response.Message = fmt.Sprintf("Invalid download URL: %v", err)
		return response
	}

	siteID := parsed.SiteID
	torrentID := parsed.TorrentID
	downhash := parsed.Downhash

	// 如果请求中提供了 torrentID，使用它
	if req.TorrentID != "" {
		torrentID = req.TorrentID
	}

	// 如果请求中提供了 sourceSite，使用它
	if req.SourceSite != "" {
		siteID = req.SourceSite
	}

	// 使用 SearchOrchestrator 下载种子数据
	orchestrator := GetSearchOrchestrator()
	if orchestrator == nil {
		response.Success = false
		response.Message = "Search service not initialized"
		return response
	}

	site := orchestrator.GetSite(siteID)
	if site == nil {
		response.Success = false
		response.Message = fmt.Sprintf("Site not found: %s", siteID)
		return response
	}

	// 下载种子数据 - use hash if available (required by some sites like HDDolby)
	var torrentData []byte
	if downhash != "" {
		if hd, ok := site.(v2.HashDownloader); ok {
			torrentData, err = hd.DownloadWithHash(ctx, torrentID, downhash)
		} else {
			torrentData, err = site.Download(ctx, torrentID)
		}
	} else {
		torrentData, err = site.Download(ctx, torrentID)
	}
	if err != nil {
		response.Success = false
		response.Message = fmt.Sprintf("Failed to download torrent: %v", err)
		return response
	}

	hr := manualPushHR(orchestrator, req, siteID, torrentID, torrentData)
	// 推送前辅种（#933）：先看一下，找到了就不推，让用户选；用户选了改为辅种时只推一次
	switch req.Reseed {
	case pushReseedAsk:
		if found := previewPushReseed(ctx, req, siteID, torrentID, torrentData); found != nil {
			response.Success = false
			response.Reseed = found
			response.Message = found.Message
			return response
		}
	case pushReseedChoose:
		return s.pushAsReseed(ctx, req, siteID, torrentID, torrentData, hr)
	}

	// 推送到每个下载器
	successCount := 0
	for _, dlID := range req.DownloaderIDs {
		result := TorrentPushResultItem{
			DownloaderID: dlID,
		}

		// 获取下载器名称
		var dlName string
		if global.GlobalDB != nil {
			var dlSetting struct {
				Name string
			}
			if err := global.GlobalDB.DB.Table("downloader_settings").Select("name").Where("id = ?", dlID).First(&dlSetting).Error; err == nil {
				dlName = dlSetting.Name
			}
		}
		result.DownloaderName = dlName

		// 使用 internal.PushTorrentToDownloader 进行推送（复用现有逻辑，记录数据库）
		pushReq := internal.PushTorrentRequest{
			SiteID:       siteID,
			TorrentID:    torrentID,
			TorrentData:  torrentData,
			Title:        req.TorrentTitle,
			Category:     req.Category,
			Tags:         req.Tags,
			SavePath:     req.SavePath,
			DownloaderID: dlID,
			AddPaused:    req.AutoStart != nil && !*req.AutoStart,
			ManualHR:     hr,
			// 网页里的手动推送：明确的用户操作，不要求免费
			Policy: internal.AdmissionPolicy{SourceKind: internal.SourceKindManual, SafetyMargin: internal.DefaultSafetyMargin()},
		}
		if req.TMDBID > 0 {
			pushReq.Media = &internal.PushMedia{Type: req.MediaType, TMDBID: req.TMDBID, Season: req.Season}
		}
		subdirNote := ""
		if req.ItemSubdir && req.TMDBID > 0 {
			subdirNote = s.itemSubdir(ctx, &pushReq, req)
		}
		placed := pushReq.ForceSavePath

		pushResult, err := internal.PushTorrentToDownloader(ctx, pushReq)
		if err != nil {
			result.Success = false
			result.Message = err.Error()
		} else if !pushResult.Success {
			result.Success = false
			result.Message = pushResult.Message
			result.TorrentHash = pushResult.TorrentHash
		} else {
			result.Success = true
			result.TorrentHash = pushResult.TorrentHash
			result.Skipped = pushResult.Skipped
			if pushResult.Skipped {
				result.Message = pushResult.Message // "种子已存在于下载器中"
			} else {
				result.Message = cmp.Or(pushResult.Message, "推送成功")
			}
			successCount++
		}
		// 子目录的说明：建不了的原因都写；放进了子目录的只在真的加了种子时写（下载器里本来就有时没动它）
		if subdirNote != "" && (!placed || (result.Success && !result.Skipped)) {
			result.Message = strings.TrimPrefix(result.Message+"；"+subdirNote, "；")
		}

		response.Results = append(response.Results, result)
	}

	if successCount == 0 {
		response.Success = false
		response.Message = "Failed to push torrent to any downloader"
	} else if successCount < len(req.DownloaderIDs) {
		response.Message = fmt.Sprintf("Pushed to %d/%d downloaders", successCount, len(req.DownloaderIDs))
	} else {
		response.Message = "Torrent pushed successfully to all downloaders"
	}

	global.GetSlogger().Infof("[TorrentPush] Push completed: title=%s, site=%s, success=%d/%d",
		req.TorrentTitle, siteID, successCount, len(req.DownloaderIDs))

	return response
}

// previewPushReseed 看这个种子能不能改为辅种（推送前辅种只看，不建任务）：找到了返回给用户选的内容，没开、没找到、查不了时
// 返回 nil（照常推送；查不了只记日志，不挡用户推送）。
func previewPushReseed(ctx context.Context, req TorrentPushRequest, siteID, torrentID string, data []byte) *TorrentPushReseed {
	res, err := internal.PreviewPushReseed(ctx, internal.PushReseedQuery{
		Source: internal.SourceKindManual, SiteID: siteID, TorrentID: torrentID, DetailID: torrentID,
		Title: req.TorrentTitle, Category: req.Category, Tags: req.Tags, TorrentData: data,
		TargetDownloaderIDs: req.DownloaderIDs,
	})
	if err != nil {
		global.GetSlogger().Warnf("[TorrentPush] 推送前辅种查不了，照常推送: site=%s, id=%s, %v", siteID, torrentID, err)
		return nil
	}
	out := &TorrentPushReseed{
		DownloaderID: res.DownloaderID, DownloaderName: res.DownloaderName, SourceName: res.SourceName, SourceHash: res.SourceHash,
		SourceComplete: res.SourceComplete, SourceProgress: res.SourceProgress, Message: res.Message,
	}
	switch res.Action {
	case internal.PushReseedElsewhere:
		out.Kind = "same_hash"
	case internal.PushReseedFound:
		out.Kind = "same_files"
	case internal.PushReseedQueued:
		out.Kind = "reseeding"
	default:
		return nil
	}
	return out
}

// pushAsReseed 是用户选了改为辅种：推一次（挑原种子按选的全部下载器，和先问时一样，弹窗里说的那台就是加进去的那台），
// 辅种任务加进数据所在的那台下载器；没找到能辅种的种子时不推。推送按选的顺序找一台：这台推不了（读不到设置、没启用、
// 连不上）或者里面已经有这个种子时换下一台；别的错误（推送前辅种本身出错等）换了也一样，直接报。改为辅种不往推送的那台
// 加种子，它只用来过推送前的检查（#933 网页推送评审）。
func (s *Server) pushAsReseed(ctx context.Context, req TorrentPushRequest, siteID, torrentID string, data []byte, hr *internal.ManualPushHR) TorrentPushResponse {
	pushReq := internal.PushTorrentRequest{
		SiteID: siteID, TorrentID: torrentID, DetailID: torrentID, TorrentData: data, Title: req.TorrentTitle,
		Category: req.Category, Tags: req.Tags, SavePath: req.SavePath,
		ManualHR:    hr,
		Policy:      internal.AdmissionPolicy{SourceKind: internal.SourceKindManual, SafetyMargin: internal.DefaultSafetyMargin()},
		ReseedCheck: internal.ReseedCheckForce, ReseedTargets: req.DownloaderIDs,
	}
	if req.ReseedSourceHash != "" && req.ReseedDownloaderID != 0 {
		// 用户在弹窗里同意的那个原种子：只核对它（加进的就是弹窗里说的那台）
		pushReq.ReseedSource = &internal.PushReseedSource{DownloaderID: req.ReseedDownloaderID, Hash: req.ReseedSourceHash}
	}
	if req.TMDBID > 0 {
		pushReq.Media = &internal.PushMedia{Type: req.MediaType, TMDBID: req.TMDBID, Season: req.Season}
	}
	var (
		res, dup      *internal.PushTorrentResult
		used, dupID   uint
		notes         []string
		otherErr      error
		otherErrTried uint
	)
	for _, id := range req.DownloaderIDs {
		pushReq.DownloaderID = id
		r, err := internal.PushTorrentToDownloader(ctx, pushReq)
		if err != nil && !internal.IsPushTargetError(err) {
			otherErr, otherErrTried = err, id
			break
		}
		if err == nil && (r == nil || r.Status != internal.PushStatusDuplicate) {
			res, used = r, id
			break
		}
		name := cmp.Or(downloaderNameOf(id), strconv.FormatUint(uint64(id), 10))
		if err != nil {
			notes = append(notes, fmt.Sprintf("下载器 %s 推不了：%v", name, err))
		} else {
			if dup == nil {
				dup, dupID = r, id
			}
			notes = append(notes, fmt.Sprintf("下载器 %s 里已经有这个种子", name))
		}
	}
	item := TorrentPushResultItem{DownloaderID: cmp.Or(used, otherErrTried, dupID, req.DownloaderIDs[0])}
	item.DownloaderName = downloaderNameOf(item.DownloaderID)
	switch {
	case otherErr != nil:
		item.Message = otherErr.Error()
	case used == 0 && dup != nil:
		// 选的下载器里都已经有了，或者有了的以外都推不了：结果写已经有的那台
		item.Success, item.Skipped, item.TorrentHash = true, true, dup.TorrentHash
	case used == 0:
		// 选的都推不了：原因都在 notes 里
	case res == nil:
		item.Message = "推送没有结果"
	case res.Status == internal.PushStatusReseedQueued && res.Reseed != nil:
		item.DownloaderID, item.DownloaderName = res.Reseed.DownloaderID, res.Reseed.DownloaderName
		item.Success, item.TorrentHash, item.Message = true, res.TorrentHash, res.Message
		if !slices.Contains(req.DownloaderIDs, res.Reseed.DownloaderID) {
			item.Message += "；没有加进你选的下载器"
		}
	default:
		item.Success, item.Skipped, item.TorrentHash, item.Message = res.Success, res.Skipped, res.TorrentHash, res.Message
		if res.Reseed != nil && res.Status == internal.PushStatusSkippedElsewhere {
			item.DownloaderID, item.DownloaderName = res.Reseed.DownloaderID, res.Reseed.DownloaderName
		}
	}
	if len(notes) > 0 {
		item.Message = strings.TrimPrefix(item.Message+"；"+strings.Join(notes, "；"), "；")
	}
	out := TorrentPushResponse{Success: item.Success, Results: []TorrentPushResultItem{item}, Message: item.Message}
	global.GetSlogger().Infof("[TorrentPush] 改为辅种: title=%s, site=%s, success=%v: %s", req.TorrentTitle, siteID, item.Success, item.Message)
	return out
}

// downloaderNameOf 是下载器的名字（读不到时为空）。
func downloaderNameOf(id uint) string {
	if global.GlobalDB == nil {
		return ""
	}
	var row struct{ Name string }
	if err := global.GlobalDB.DB.Table("downloader_settings").Select("name").Where("id = ?", id).First(&row).Error; err != nil {
		return ""
	}
	return row.Name
}

// itemSubdir 给按条目推送算「按条目建子目录」的保存路径（每台下载器的默认保存路径不同，一台一台算）。算不出时照原来的保存路径推送，
// 返回写进这台下载器结果里的说明。
func (s *Server) itemSubdir(ctx context.Context, pushReq *internal.PushTorrentRequest, req TorrentPushRequest) string {
	if s.subscriber == nil {
		return "没有建子目录：订阅服务没有启动"
	}
	dir, err := s.subscriber.ItemDownloadDir(ctx, req.MediaType, req.TMDBID, req.Season, pushReq.DownloaderID, req.SavePath)
	if err != nil {
		return "没有建子目录：" + err.Error()
	}
	pushReq.SavePath, pushReq.ForceSavePath = dir, true
	return "放进 " + dir
}

// processBatchTorrentPush processes a batch torrent push request
func (s *Server) processBatchTorrentPush(r *http.Request, req BatchTorrentPushRequest) BatchTorrentPushResponse {
	response := BatchTorrentPushResponse{
		Success:    true,
		TotalCount: len(req.Torrents),
		Results:    make([]BatchTorrentPushResultItem, 0, len(req.Torrents)),
	}

	for _, torrent := range req.Torrents {
		itemResult := BatchTorrentPushResultItem{
			TorrentTitle: torrent.TorrentTitle,
			SourceSite:   torrent.SourceSite,
		}

		// Build single push request
		pushReq := TorrentPushRequest{
			DownloadURL:   torrent.DownloadURL,
			TorrentID:     torrent.TorrentID,
			DownloaderIDs: req.DownloaderIDs,
			SavePath:      req.SavePath,
			Category:      req.Category,
			Tags:          req.Tags,
			AutoStart:     req.AutoStart,
			TorrentTitle:  torrent.TorrentTitle,
			SourceSite:    torrent.SourceSite,
			SizeBytes:     torrent.SizeBytes,
			HasHR:         torrent.HasHR,
			MediaType:     torrent.MediaType,
			TMDBID:        torrent.TMDBID,
			Season:        torrent.Season,
		}

		// Process single push
		pushResult := s.processTorrentPush(r, pushReq)
		itemResult.Success = pushResult.Success
		itemResult.Message = pushResult.Message
		itemResult.Results = pushResult.Results

		// Check if all results were skipped
		allSkipped := true
		for _, r := range pushResult.Results {
			if !r.Skipped {
				allSkipped = false
				break
			}
		}
		itemResult.Skipped = allSkipped && pushResult.Success && len(pushResult.Results) > 0

		if pushResult.Success {
			if itemResult.Skipped {
				response.SkippedCount++
			} else {
				response.SuccessCount++
			}
		} else {
			response.FailedCount++
		}

		response.Results = append(response.Results, itemResult)
	}

	if response.FailedCount > 0 {
		if response.SuccessCount == 0 && response.SkippedCount == 0 {
			response.Success = false
		}
	}

	global.GetSlogger().Infof("[BatchTorrentPush] Batch push completed: total=%d, success=%d, skipped=%d, failed=%d",
		response.TotalCount, response.SuccessCount, response.SkippedCount, response.FailedCount)

	return response
}

// pushTorrentSize 用种子文件的实际大小算 H&R 档位，无法解析时才用列表或客户端提供的值。
func pushTorrentSize(data []byte, fallback int64) int64 {
	if size, err := qbit.ComputeTorrentSize(data); err == nil && size > 0 {
		return size
	}
	return fallback
}

// manualPushHR 只接受客户端补充保护。解除 OurBits 旧记录的待核实标记还要有服务端自己的搜索结果，
// 列表带哈希时必须与这次下载的种子文件相符；重复推送时再按实际哈希核对记录。
func manualPushHR(orch *v2.CachedSearchOrchestrator, req TorrentPushRequest, siteID, torrentID string, data []byte) *internal.ManualPushHR {
	it, found := orch.CachedTorrent(siteID, torrentID)
	if found && it.InfoHash != "" {
		hash, err := qbit.ComputeTorrentHash(data)
		found = err == nil && strings.EqualFold(hash, it.InfoHash)
	}
	def, _ := v2.GetDefinitionRegistry().Get(siteID)
	p := internal.HRPolicyFor(nil, siteID, def)
	marked := req.HasHR || (found && it.HasHR)
	if !marked && !found && !p.SiteWide {
		return nil
	}
	src := p.Source(marked)
	if !found && !marked {
		// 没有可核对的搜索结果时，不能靠浏览器传来的 false 放弃整站保护。
		src.HRMarked = nil
	}
	if !marked && !p.SiteApplies() && found {
		return &internal.ManualPushHR{Source: src}
	}
	size := pushTorrentSize(data, req.SizeBytes)
	return &internal.ManualPushHR{Source: src, HasHR: true, SeedTimeH: internal.HRSeedTimeH(siteID, def, size)}
}

type parsedDownloadURL struct {
	SiteID    string
	TorrentID string
	Downhash  string
}

// parseDownloadURL 解析内部下载 URL
// 格式: /api/site/{siteID}/torrent/{torrentID}/download[?downhash={hash}]
func parseDownloadURL(urlStr string) (parsedDownloadURL, error) {
	var result parsedDownloadURL

	baseURL := urlStr
	if idx := strings.Index(urlStr, "?"); idx != -1 {
		baseURL = urlStr[:idx]
		query := urlStr[idx+1:]
		for _, param := range strings.Split(query, "&") {
			if strings.HasPrefix(param, "downhash=") {
				result.Downhash = strings.TrimPrefix(param, "downhash=")
			}
		}
	}

	if !strings.HasPrefix(baseURL, "/api/site/") {
		return result, fmt.Errorf("invalid internal download URL format")
	}

	path := strings.TrimPrefix(baseURL, "/api/site/")
	parts := strings.Split(path, "/")

	// Expected: [siteID, "torrent", torrentID, "download"] or [siteID, "torrent", torrentID]
	if len(parts) < 3 || parts[1] != "torrent" {
		return result, fmt.Errorf("invalid internal download URL format: expected /api/site/{siteID}/torrent/{torrentID}/download")
	}

	result.SiteID = parts[0]
	result.TorrentID = parts[2]
	return result, nil
}
