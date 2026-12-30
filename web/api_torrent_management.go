package web

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"gorm.io/gorm"

	"github.com/sunerpy/pt-tools/global"
	"github.com/sunerpy/pt-tools/internal/taskrecord"
	"github.com/sunerpy/pt-tools/models"
	"github.com/sunerpy/pt-tools/scheduler"
	"github.com/sunerpy/pt-tools/thirdpart/downloader"
)

// PausedTorrentResponse 暂停种子响应结构
type PausedTorrentResponse struct {
	ID               uint       `json:"id"`
	SiteName         string     `json:"site_name"`
	Title            string     `json:"title"`
	TorrentHash      *string    `json:"torrent_hash,omitempty"`
	Progress         float64    `json:"progress"`
	TorrentSize      int64      `json:"torrent_size"`
	DownloaderName   string     `json:"downloader_name"`
	DownloaderTaskID string     `json:"downloader_task_id"`
	PausedAt         *time.Time `json:"paused_at"`
	PauseReason      string     `json:"pause_reason"`
	FreeEndTime      *time.Time `json:"free_end_time,omitempty"`
	CreatedAt        time.Time  `json:"created_at"`
}

// DeletePausedRequest 删除暂停种子请求
type DeletePausedRequest struct {
	IDs        []uint `json:"ids"`         // 指定删除的种子 ID 列表（为空则删除全部）
	RemoveData bool   `json:"remove_data"` // 是否同时删除数据文件
}

// DeletePausedResponse 删除暂停种子响应
type DeletePausedResponse struct {
	Success      int      `json:"success"`       // 成功删除数量
	Failed       int      `json:"failed"`        // 失败数量
	FailedIDs    []uint   `json:"failed_ids"`    // 失败的种子 ID
	FailedErrors []string `json:"failed_errors"` // 失败原因
}

// DeleteTasksRequest 批量删除任务请求
type DeleteTasksRequest struct {
	IDs []uint `json:"ids"` // 任务 ID 列表
}

// DeleteTasksResponse 批量删除任务响应。Failed 是留着没删的记录（每条的原因在 FailedErrors，按原因的合计在 Kept）。
type DeleteTasksResponse struct {
	Success      int      `json:"success"`       // 删掉的记录数
	Failed       int      `json:"failed"`        // 留着的记录数
	FailedIDs    []uint   `json:"failed_ids"`    // 留着的记录 ID
	FailedErrors []string `json:"failed_errors"` // 「标题: 原因」
	// Kept 是留着的条数，按原因
	Kept []taskrecord.KeptCount `json:"kept"`
	// DownloaderErrors 是读不出种子列表的下载器：有它们时已推送的记录都留着
	DownloaderErrors []taskrecord.DownloaderError `json:"downloader_errors"`
}

// ArchiveTorrentResponse 归档种子响应结构
type ArchiveTorrentResponse struct {
	ID                uint       `json:"id"`
	OriginalID        uint       `json:"original_id"`
	SiteName          string     `json:"site_name"`
	Title             string     `json:"title"`
	TorrentHash       *string    `json:"torrent_hash,omitempty"`
	IsFree            bool       `json:"is_free"`
	FreeEndTime       *time.Time `json:"free_end_time,omitempty"`
	IsCompleted       bool       `json:"is_completed"`
	Progress          float64    `json:"progress"`
	IsPausedBySystem  bool       `json:"is_paused_by_system"`
	PauseReason       string     `json:"pause_reason,omitempty"`
	DownloaderName    string     `json:"downloader_name,omitempty"`
	OriginalCreatedAt time.Time  `json:"original_created_at"`
	ArchivedAt        time.Time  `json:"archived_at"`
}

// ResumeTorrentResponse 恢复种子响应
type ResumeTorrentResponse struct {
	Success bool   `json:"success"`
	Message string `json:"message,omitempty"`
	// Warning：下载器恢复了，但记录没有按预期改（没写成，或已经不是这一次的系统暂停），页面按提醒显示 Message
	Warning bool `json:"warning,omitempty"`
}

// apiPausedTorrents 获取已暂停种子列表
// GET /api/torrents/paused
func (s *Server) apiPausedTorrents(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}

	// 解析分页参数
	page := 1
	pageSize := 50
	if p := r.URL.Query().Get("page"); p != "" {
		if v, err := strconv.Atoi(p); err == nil && v > 0 {
			page = v
		}
	}
	if ps := r.URL.Query().Get("page_size"); ps != "" {
		if v, err := strconv.Atoi(ps); err == nil && v > 0 && v <= 200 {
			pageSize = v
		}
	}

	// 可选的站点过滤
	siteFilter := r.URL.Query().Get("site")

	db := global.GlobalDB.DB
	tx := db.Model(&models.TorrentInfo{}).Where("is_paused_by_system = ?", true)

	if siteFilter != "" {
		tx = tx.Where("site_name = ?", siteFilter)
	}

	// 计数
	var total int64
	if err := tx.Count(&total).Error; err != nil {
		http.Error(w, "查询失败: "+err.Error(), http.StatusInternalServerError)
		return
	}

	// 查询
	var torrents []models.TorrentInfo
	if err := tx.Order("paused_at DESC").Limit(pageSize).Offset((page - 1) * pageSize).Find(&torrents).Error; err != nil {
		http.Error(w, "查询失败: "+err.Error(), http.StatusInternalServerError)
		return
	}

	// 转换为响应结构
	resp := make([]PausedTorrentResponse, 0, len(torrents))
	for _, t := range torrents {
		resp = append(resp, PausedTorrentResponse{
			ID:               t.ID,
			SiteName:         t.SiteName,
			Title:            t.Title,
			TorrentHash:      t.TorrentHash,
			Progress:         t.Progress,
			TorrentSize:      t.TorrentSize,
			DownloaderName:   t.DownloaderName,
			DownloaderTaskID: t.DownloaderTaskID,
			PausedAt:         t.PausedAt,
			PauseReason:      t.PauseReason,
			FreeEndTime:      t.FreeEndTime,
			CreatedAt:        t.CreatedAt,
		})
	}

	writeJSON(w, struct {
		Items    []PausedTorrentResponse `json:"items"`
		Total    int64                   `json:"total"`
		Page     int                     `json:"page"`
		PageSize int                     `json:"page_size"`
	}{Items: resp, Total: total, Page: page, PageSize: pageSize})
}

// apiDeletePausedTorrents 删除已暂停种子
// POST /api/torrents/delete-paused
func (s *Server) apiDeletePausedTorrents(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}

	var req DeletePausedRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "请求体解析失败: "+err.Error(), http.StatusBadRequest)
		return
	}

	db := global.GlobalDB.DB

	// 查询要删除的种子
	var torrents []models.TorrentInfo
	tx := db.Where("is_paused_by_system = ?", true)
	if len(req.IDs) > 0 {
		tx = tx.Where("id IN ?", req.IDs)
	}
	if err := tx.Find(&torrents).Error; err != nil {
		http.Error(w, "查询失败: "+err.Error(), http.StatusInternalServerError)
		return
	}

	if len(torrents) == 0 {
		writeJSON(w, DeletePausedResponse{Success: 0, Failed: 0})
		return
	}

	// 获取下载器管理器
	dlMgr := s.getDownloaderManager()
	if dlMgr == nil {
		http.Error(w, "下载器管理器未初始化", http.StatusInternalServerError)
		return
	}

	var success, failed int
	var failedIDs []uint
	var failedErrors []string

	for _, t := range torrents {
		// 从下载器删除
		if t.DownloaderTaskID != "" && t.DownloaderName != "" {
			dl, err := acquireDownloader(r.Context(), dlMgr, t.DownloaderName)
			switch {
			case errors.Is(err, downloader.ErrDownloaderNotConfigured):
				// 这台下载器已经不在配置里（被删除或停用），它名下的记录是孤儿：只清数据库
				global.GetSlogger().Warnf("下载器 %s 已不在配置中，仅删除数据库记录 (种子:%s)", t.DownloaderName, t.Title)
			case err != nil:
				// 获取超时、失败冷却、建连失败：下载器里的任务和数据都还在。
				// 这时删库会让 pt-tools 不再追踪一个仍然存在的任务，所以计失败、保留记录
				global.GetSlogger().Warnf("获取下载器失败 (种子:%s): %v", t.Title, err)
				failed++
				failedIDs = append(failedIDs, t.ID)
				failedErrors = append(failedErrors, t.Title+": 获取下载器失败: "+err.Error())
				continue
			default:
				if err := dl.RemoveTorrent(t.DownloaderTaskID, req.RemoveData); err != nil {
					// 记录错误但继续处理
					global.GetSlogger().Warnf("从下载器删除种子失败 (种子:%s): %v", t.Title, err)
					// 如果是种子不存在的错误，视为成功
					if err != downloader.ErrTorrentNotFound {
						failed++
						failedIDs = append(failedIDs, t.ID)
						failedErrors = append(failedErrors, t.Title+": "+err.Error())
						continue
					}
				}
			}
		}

		// 从数据库删除记录
		if err := db.Delete(&t).Error; err != nil {
			failed++
			failedIDs = append(failedIDs, t.ID)
			failedErrors = append(failedErrors, t.Title+": 数据库删除失败: "+err.Error())
			continue
		}

		success++
		global.GetSlogger().Infof("已删除暂停种子: %s (ID:%d)", t.Title, t.ID)
	}

	writeJSON(w, DeletePausedResponse{
		Success:      success,
		Failed:       failed,
		FailedIDs:    failedIDs,
		FailedErrors: failedErrors,
	})
}

// maxDeleteTaskIDs 是一次最多勾选删除多少条记录。
const maxDeleteTaskIDs = 5000

// apiDeleteTasks 批量删除任务记录（只删 pt-tools 里的记录，不碰下载器里的种子与文件）
// POST /api/tasks/batch-delete
//
// 规则见 internal/taskrecord：没推送过的直接删；已推送的读一遍启用的下载器，种子已经不在了才删，还在、读不出、停用了的留着，
// 原因写进 failed_errors。不带编号时删全部没推送过的记录（旧接口的语义，已推送的不在范围里）。
func (s *Server) apiDeleteTasks(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}

	var req DeleteTasksRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "请求体解析失败: "+err.Error(), http.StatusBadRequest)
		return
	}
	if len(req.IDs) > maxDeleteTaskIDs {
		http.Error(w, fmt.Sprintf("一次最多删 %d 条记录", maxDeleteTaskIDs), http.StatusBadRequest)
		return
	}

	opts := taskrecord.Options{IDs: req.IDs}
	if len(req.IDs) == 0 {
		opts = taskrecord.Options{AllUnpushed: true}
	}
	rep, err := s.taskRecordCleaner().Run(r.Context(), opts)
	if err != nil {
		http.Error(w, "删除任务记录失败: "+err.Error(), http.StatusInternalServerError)
		return
	}
	s.cancelFreeEndTimers(rep.DeletedActiveIDs)

	resp := DeleteTasksResponse{
		Success:          rep.Active.Total(),
		Failed:           rep.KeptTotal(),
		Kept:             rep.KeptList(),
		DownloaderErrors: rep.DownloaderErrors,
	}
	for _, it := range rep.Items {
		if !it.Deleted {
			resp.FailedIDs = append(resp.FailedIDs, it.ID)
			resp.FailedErrors = append(resp.FailedErrors, it.Title+": "+it.Reason.Text())
		}
	}
	writeJSON(w, resp)
}

// apiArchiveTorrents 获取归档种子列表
// GET /api/torrents/archive
func (s *Server) apiArchiveTorrents(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}

	// 解析分页参数
	page := 1
	pageSize := 50
	if p := r.URL.Query().Get("page"); p != "" {
		if v, err := strconv.Atoi(p); err == nil && v > 0 {
			page = v
		}
	}
	if ps := r.URL.Query().Get("page_size"); ps != "" {
		if v, err := strconv.Atoi(ps); err == nil && v > 0 && v <= 200 {
			pageSize = v
		}
	}

	// 可选的站点过滤
	siteFilter := r.URL.Query().Get("site")

	db := global.GlobalDB.DB
	tx := db.Model(&models.TorrentInfoArchive{})

	if siteFilter != "" {
		tx = tx.Where("site_name = ?", siteFilter)
	}

	// 计数
	var total int64
	if err := tx.Count(&total).Error; err != nil {
		http.Error(w, "查询失败: "+err.Error(), http.StatusInternalServerError)
		return
	}

	// 查询
	var archives []models.TorrentInfoArchive
	if err := tx.Order("archived_at DESC").Limit(pageSize).Offset((page - 1) * pageSize).Find(&archives).Error; err != nil {
		http.Error(w, "查询失败: "+err.Error(), http.StatusInternalServerError)
		return
	}

	// 转换为响应结构
	resp := make([]ArchiveTorrentResponse, 0, len(archives))
	for _, a := range archives {
		resp = append(resp, ArchiveTorrentResponse{
			ID:                a.ID,
			OriginalID:        a.OriginalID,
			SiteName:          a.SiteName,
			Title:             a.Title,
			TorrentHash:       a.TorrentHash,
			IsFree:            a.IsFree,
			FreeEndTime:       a.FreeEndTime,
			IsCompleted:       a.IsCompleted,
			Progress:          a.Progress,
			IsPausedBySystem:  a.IsPausedBySystem,
			PauseReason:       a.PauseReason,
			DownloaderName:    a.DownloaderName,
			OriginalCreatedAt: a.OriginalCreatedAt,
			ArchivedAt:        a.ArchivedAt,
		})
	}

	writeJSON(w, struct {
		Items    []ArchiveTorrentResponse `json:"items"`
		Total    int64                    `json:"total"`
		Page     int                      `json:"page"`
		PageSize int                      `json:"page_size"`
	}{Items: resp, Total: total, Page: page, PageSize: pageSize})
}

// apiResumeTorrent 恢复已暂停的种子
// POST /api/torrents/:id/resume
func (s *Server) apiResumeTorrent(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}

	// 解析路径中的 ID
	path := strings.TrimPrefix(r.URL.Path, "/api/torrents/")
	path = strings.TrimSuffix(path, "/resume")
	id, err := strconv.ParseUint(path, 10, 64)
	if err != nil {
		http.Error(w, "无效的种子ID", http.StatusBadRequest)
		return
	}
	// 同一条记录的恢复一个一个来：读记录、恢复下载器、核对并写记录、必要时停回去是一整段，两个恢复交错时
	// 后一个的「停回去」会盖掉前一个刚做完的恢复（库里已恢复、下载器却暂停）
	unlock, lockErr := resumeLocks.lock(r.Context(), id)
	if lockErr != nil {
		http.Error(w, "请求已取消，没有恢复", http.StatusServiceUnavailable)
		return
	}
	defer unlock()

	db := global.GlobalDB.DB

	// 查找种子
	var torrent models.TorrentInfo
	if dbErr := db.First(&torrent, uint(id)).Error; dbErr != nil {
		http.Error(w, "种子不存在", http.StatusNotFound)
		return
	}

	// 检查是否是暂停状态
	if !torrent.IsPausedBySystem {
		writeJSON(w, ResumeTorrentResponse{
			Success: false,
			Message: "种子未被系统暂停",
		})
		return
	}

	// 获取下载器
	if torrent.DownloaderTaskID == "" || torrent.DownloaderName == "" {
		http.Error(w, "种子缺少下载器信息", http.StatusBadRequest)
		return
	}

	dlMgr := s.getDownloaderManager()
	if dlMgr == nil {
		http.Error(w, "下载器管理器未初始化", http.StatusInternalServerError)
		return
	}

	dl, err := acquireDownloader(r.Context(), dlMgr, torrent.DownloaderName)
	if err != nil {
		if r.Context().Err() != nil {
			http.Error(w, "请求已取消，没有恢复", http.StatusServiceUnavailable)
			return
		}
		http.Error(w, "获取下载器失败: "+err.Error(), http.StatusInternalServerError)
		return
	}

	// 恢复下载：请求已经取消（用户放弃了）就不再发给下载器
	if err := r.Context().Err(); err != nil {
		http.Error(w, "请求已取消，没有恢复", http.StatusServiceUnavailable)
		return
	}
	if err := dl.ResumeTorrent(torrent.DownloaderTaskID); err != nil {
		http.Error(w, "恢复下载失败: "+err.Error(), http.StatusInternalServerError)
		return
	}

	// 更新数据库状态
	now := time.Now()
	updates := map[string]any{
		"is_paused_by_system": false,
		"paused_at":           nil,
		"pause_reason":        "",
		"last_check_time":     now,
	}
	message := "种子已恢复下载"
	// 竞争度暂停的种子手动恢复了：自动删种的竞争度以后不再暂停它（别的删除条件照常）
	if torrent.PauseReason == scheduler.PauseReasonPeerRatio {
		updates["peer_pause_overridden"] = true
	}
	// 免费结束暂停的种子手动恢复了：免费结束的处理以后不再暂停它（issue #1079，以前下一轮巡检又暂停）。
	// 到期暂停的选择与计划暂停时间不改：自动删种按它认出这个种子归免费结束处理，不按「免费过了没下完」删掉
	if scheduler.IsFreeEndPause(torrent.PauseReason) {
		updates["free_end_pause_overridden"] = true
		message = "种子已恢复下载，免费结束的处理不再暂停它"
	}
	// 只改还是这一次暂停的那一份：读完记录以后这个种子又推送了一次（新加入时清掉暂停与手动恢复的标记）、
	// 甚至又被暂停了一次，迟到的恢复不能把「手动恢复过」写到新的那一次上。事务里重读，暂停原因与暂停时间都对得上才改
	var changed, warning bool
	var cur models.TorrentInfo
	txErr := db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Select("id", "is_paused_by_system", "pause_reason", "paused_at", "downloader_name", "downloader_task_id").
			First(&cur, torrent.ID).Error; err != nil {
			return err
		}
		if !samePause(torrent, cur) {
			return nil
		}
		res := tx.Model(&models.TorrentInfo{}).Where("id = ? AND is_paused_by_system = ?", torrent.ID, true).Updates(updates)
		changed = res.RowsAffected > 0
		return res.Error
	})
	if txErr != nil {
		global.GetSlogger().Errorf("更新种子恢复状态失败 (种子:%s): %v", torrent.Title, txErr)
		// 下载器已恢复，数据库没写成：照样返回成功，但不说「不再暂停」（记录没改，下一轮巡检可能再暂停它）
		message = "种子已恢复下载，但记录没有写成，下一轮检查可能再次暂停它"
		warning = true
	} else if !changed && cur.IsPausedBySystem && cur.DownloaderName == torrent.DownloaderName &&
		cur.DownloaderTaskID == torrent.DownloaderTaskID {
		// 读完记录以后同一个任务又被系统暂停了一次（暂停原因或时间变了）：上面的恢复让它又跑起来了，
		// 按新的这次暂停把它停回去，下载器与记录一致
		warning = true
		if err := dl.PauseTorrent(torrent.DownloaderTaskID); err != nil {
			global.GetSlogger().Errorf("恢复期间种子又被暂停，停回去失败 (种子:%s): %v", torrent.Title, err)
			message = "种子刚又被系统暂停了一次（" + cur.PauseReason + "），恢复让它又跑起来了，停回去失败，请在下载器里手动暂停"
		} else {
			message = "种子刚又被系统暂停了一次（" + cur.PauseReason + "），已按这次暂停停回去，没有改动"
		}
	} else if !changed {
		message = "种子已恢复下载（这条记录已经不是这一次的系统暂停了，没有改动）"
		warning = true
	}

	global.GetSlogger().Infof("已恢复暂停种子: %s (ID:%d)", torrent.Title, torrent.ID)

	writeJSON(w, ResumeTorrentResponse{
		Success: true,
		Message: message,
		Warning: warning,
	})
}

// resumeLocks 让同一条记录的恢复按顺序进行；不同记录互不等待。用完的锁随即删掉，不随记录数增长。
var resumeLocks = &keyedLock{m: map[uint64]*keyedEntry{}}

// keyedLock 是按编号的锁：等锁时请求取消了就不再等（用户放弃以后排着的恢复不会接着执行）。
type keyedLock struct {
	mu sync.Mutex
	m  map[uint64]*keyedEntry
}

type keyedEntry struct {
	ch   chan struct{} // 容量 1：放得进去就是拿到了锁
	refs int           // 正在用或等着用的请求数，为 0 时从表里删掉
}

func (k *keyedLock) lock(ctx context.Context, key uint64) (func(), error) {
	k.mu.Lock()
	e := k.m[key]
	if e == nil {
		e = &keyedEntry{ch: make(chan struct{}, 1)}
		k.m[key] = e
	}
	e.refs++
	k.mu.Unlock()
	select {
	case e.ch <- struct{}{}:
		var once sync.Once
		unlock := func() {
			once.Do(func() {
				<-e.ch
				k.release(key, e)
			})
		}
		// 取消与放锁同时发生时 select 随便挑一个：拿到了也再看一眼，已经取消就放回去
		if err := ctx.Err(); err != nil {
			unlock()
			return nil, err
		}
		return unlock, nil
	case <-ctx.Done():
		k.release(key, e)
		return nil, ctx.Err()
	}
}

func (k *keyedLock) release(key uint64, e *keyedEntry) {
	k.mu.Lock()
	defer k.mu.Unlock()
	e.refs--
	if e.refs == 0 && k.m[key] == e {
		delete(k.m, key)
	}
}

// samePause 判断重读的记录还是不是读到的那一次系统暂停：同一个下载器上的同一个任务，暂停原因、暂停时间都一样
// （转移做种只改下载器与任务、不改暂停时间和原因）
func samePause(read, cur models.TorrentInfo) bool {
	if !cur.IsPausedBySystem || cur.PauseReason != read.PauseReason ||
		cur.DownloaderName != read.DownloaderName || cur.DownloaderTaskID != read.DownloaderTaskID {
		return false
	}
	if read.PausedAt == nil || cur.PausedAt == nil {
		return read.PausedAt == nil && cur.PausedAt == nil
	}
	return read.PausedAt.Equal(*cur.PausedAt)
}

// apiTorrentManagementRouter 种子管理路由
// 处理 /api/torrents/* 路径
func (s *Server) apiTorrentManagementRouter(w http.ResponseWriter, r *http.Request) {
	path := strings.TrimPrefix(r.URL.Path, "/api/torrents")

	switch {
	case path == "/paused" || path == "/paused/":
		s.apiPausedTorrents(w, r)
	case path == "/delete-paused" || path == "/delete-paused/":
		s.apiDeletePausedTorrents(w, r)
	case path == "/archive" || path == "/archive/":
		s.apiArchiveTorrents(w, r)
	case strings.HasSuffix(path, "/resume"):
		s.apiResumeTorrent(w, r)
	default:
		http.NotFound(w, r)
	}
}

func (s *Server) getDownloaderManager() *downloader.DownloaderManager {
	if s.mgr == nil {
		return nil
	}
	return s.mgr.GetDownloaderManager()
}
