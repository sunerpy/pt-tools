package web

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/sunerpy/pt-tools/core"
	"github.com/sunerpy/pt-tools/global"
	"github.com/sunerpy/pt-tools/internal/taskrecord"
	"github.com/sunerpy/pt-tools/models"
)

// taskRecordCleaner 建一个任务记录清理：已推送的记录按下载器管理器里启用的下载器判断种子还在不在。
func (s *Server) taskRecordCleaner() *taskrecord.Cleaner {
	db := global.GlobalDB.DB
	var dls taskrecord.Downloaders
	if dm := s.getDownloaderManager(); dm != nil {
		dls = dm
	}
	return taskrecord.New(taskrecord.Config{DB: db, Presence: taskrecord.DownloaderPresence(db, dls)})
}

// cancelFreeEndTimers 取消删掉的记录在免费结束监控里还排着的计时。
func (s *Server) cancelFreeEndTimers(ids []uint) {
	if s.mgr == nil || len(ids) == 0 {
		return
	}
	if mon := s.mgr.GetFreeEndMonitor(); mon != nil {
		for _, id := range ids {
			mon.CancelTorrent(id)
		}
	}
}

// taskCleanupRequest 是 POST /api/tasks/cleanup 的请求体。
type taskCleanupRequest struct {
	// OlderThanDays：清最后一次变动在这么多天以前的记录（1–3650）
	OlderThanDays int `json:"older_than_days"`
	// IncludeArchive：归档（暂停任务页的归档记录）也清
	IncludeArchive bool `json:"include_archive"`
	// DryRun：只数能删多少，不删
	DryRun bool `json:"dry_run"`
}

// taskCleanupResponse 是一次按时间清理（或预览）的结果。预览时 active、archive、deleted 是能删的条数。
type taskCleanupResponse struct {
	DryRun           bool                         `json:"dry_run"`
	OlderThanDays    int                          `json:"older_than_days"`
	IncludeArchive   bool                         `json:"include_archive"`
	Active           taskrecord.Counts            `json:"active"`
	Archive          taskrecord.Counts            `json:"archive"`
	Deleted          int                          `json:"deleted"`
	KeptTotal        int                          `json:"kept_total"`
	Kept             []taskrecord.KeptCount       `json:"kept"`
	DownloaderErrors []taskrecord.DownloaderError `json:"downloader_errors"`
	// ActiveRecent、ArchiveRecent 是最后一次变动还在这几天以内、这次不在范围里的记录数（没勾归档时 archive_recent 为 0）
	ActiveRecent  int `json:"active_recent"`
	ArchiveRecent int `json:"archive_recent"`
}

// taskCleanupSettingsResponse 是自动清理的设置，带上次自动清理的结果（这次启动以来还没跑过时为 null）。
type taskCleanupSettingsResponse struct {
	core.TaskCleanupSettings
	LastAutoRun *taskrecord.AutoRun `json:"last_auto_run"`
}

// apiTaskCleanup 按时间清理任务记录（任务列表与可选的归档），规则与自动清理相同
// POST /api/tasks/cleanup  {"older_than_days":30,"include_archive":true,"dry_run":true}
//
// dry_run 为真时只预览；为假时真删。只删 pt-tools 里的记录，不碰下载器里的种子与文件。
func (s *Server) apiTaskCleanup(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	var req taskCleanupRequest
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<10))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&req); err != nil {
		http.Error(w, "请求体解析失败: "+err.Error(), http.StatusBadRequest)
		return
	}
	if req.OlderThanDays < 1 || req.OlderThanDays > models.MaxTaskRecordRetentionDays {
		http.Error(w, fmt.Sprintf("清理几天以前的记录：1 到 %d 天", models.MaxTaskRecordRetentionDays), http.StatusBadRequest)
		return
	}
	rep, err := s.taskRecordCleaner().Run(r.Context(), taskrecord.Options{
		OlderThan: time.Duration(req.OlderThanDays) * 24 * time.Hour,
		Archive:   req.IncludeArchive,
		DryRun:    req.DryRun,
	})
	if err != nil {
		http.Error(w, "清理任务记录失败: "+err.Error(), http.StatusInternalServerError)
		return
	}
	s.cancelFreeEndTimers(rep.DeletedActiveIDs)
	writeJSON(w, taskCleanupResponse{
		DryRun: rep.DryRun, OlderThanDays: req.OlderThanDays, IncludeArchive: req.IncludeArchive,
		Active: rep.Active, Archive: rep.Archive, Deleted: rep.Deleted(),
		KeptTotal: rep.KeptTotal(), Kept: rep.KeptList(), DownloaderErrors: rep.DownloaderErrors,
		ActiveRecent: rep.ActiveRecent, ArchiveRecent: rep.ArchiveRecent,
	})
}

// apiTaskCleanupSettings 读改任务记录的自动清理
// GET /api/tasks/cleanup/settings → {"retention_days":30,"last_auto_run":{...}}
// PUT /api/tasks/cleanup/settings {"retention_days":0}（0 是不自动清理）
func (s *Server) apiTaskCleanupSettings(w http.ResponseWriter, r *http.Request) {
	store := core.NewConfigStore(global.GlobalDB)
	switch r.Method {
	case http.MethodGet:
		settings, err := store.TaskCleanupSettings()
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		writeJSON(w, taskCleanupSettingsResponse{TaskCleanupSettings: settings, LastAutoRun: taskrecord.LastAutoRun()})
	case http.MethodPut:
		var req struct {
			RetentionDays *int `json:"retention_days"`
		}
		dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<10))
		dec.DisallowUnknownFields()
		if err := dec.Decode(&req); err != nil {
			http.Error(w, "请求体解析失败: "+err.Error(), http.StatusBadRequest)
			return
		}
		if req.RetentionDays == nil {
			http.Error(w, "缺少 retention_days（保留天数，0 是不自动清理）", http.StatusBadRequest)
			return
		}
		if err := store.SaveTaskCleanupSettings(core.TaskCleanupSettings{RetentionDays: *req.RetentionDays}); err != nil {
			status := http.StatusInternalServerError
			if errors.Is(err, core.ErrTaskCleanupDays) {
				status = http.StatusBadRequest
			}
			http.Error(w, err.Error(), status)
			return
		}
		settings, err := store.TaskCleanupSettings()
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		writeJSON(w, taskCleanupSettingsResponse{TaskCleanupSettings: settings, LastAutoRun: taskrecord.LastAutoRun()})
	default:
		w.WriteHeader(http.StatusMethodNotAllowed)
	}
}
