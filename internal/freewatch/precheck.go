package freewatch

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/sunerpy/pt-tools/models"
)

// 检查前的本地判断（#935 P2）：读详情以前先看本地记录，不用再等的直接结束，不发站点请求、不花配额。
// 顺序：拉黑了 → 种子记录里推送过 → 下载器里已经有（只对登记时有哈希的）。这几种都不发通知（不是等免费推的）。
// 查库、查下载器出错时只记日志，照常读详情：本地判断只是省请求，推送时的重复检测还在。

// precheck 用本地记录判断这一条还用不用等，处理掉了返回 true。
func (s *Service) precheck(ctx context.Context, w models.FreeWatch, r *roundState) bool {
	if msg, ok := s.blockedText(ctx, w); ok {
		return s.endLocal(ctx, w, models.FreeWatchCanceled, models.FreeWatchEndBlocked, msg, "")
	}
	if msg, hash, ok := s.pushedElsewhere(ctx, w, r); ok {
		return s.endLocal(ctx, w, models.FreeWatchPushed, models.FreeWatchEndElsewhere, msg, hash)
	}
	if w.KnownHash != "" && r.present[w.DownloaderID][w.KnownHash] {
		return s.endLocal(ctx, w, models.FreeWatchPushed, models.FreeWatchEndElsewhere, "下载器里已经有这个种子，不用再等", w.KnownHash)
	}
	return false
}

// endLocal 按本地判断结束一条。这期间被取消、已经结束时（finish 返回错误）也算处理掉了，不再读详情。
func (s *Service) endLocal(ctx context.Context, w models.FreeWatch, status, reason, msg, hash string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, err := s.finish(ctx, w, status, reason, msg, hash, false); err != nil && !errors.Is(err, ErrNotWatching) {
		return false
	}
	return true
}

// blockedText 报告这个种子是不是拉黑了：对所有条目生效的拉黑，或者与这条记录的条目（类型、TMDB、季）相同的拉黑。
func (s *Service) blockedText(ctx context.Context, w models.FreeWatch) (string, bool) {
	db := s.cfg.DB.WithContext(ctx)
	if !db.Migrator().HasTable(&models.MediaTorrentBlock{}) {
		return "", false
	}
	q := db.Where("lower(site_name) = ? AND torrent_id = ?", strings.ToLower(w.SiteName), w.TorrentID)
	if w.TMDBID > 0 {
		q = q.Where("tmdb_id = 0 OR (tmdb_id = ? AND media_type = ? AND season = ?)", w.TMDBID, w.MediaType, w.Season)
	} else {
		q = q.Where("tmdb_id = 0")
	}
	var b models.MediaTorrentBlock
	if err := q.Order("id").Limit(1).Find(&b).Error; err != nil {
		s.cfg.Logger.Warnf("[等免费] 读取拉黑记录失败，照常检查: %v", err)
		return "", false
	}
	if b.ID == 0 {
		return "", false
	}
	if b.Reason != "" {
		return "已拉黑（" + b.Reason + "），不再等", true
	}
	return "已拉黑，不再等", true
}

// pushedElsewhere 报告这个种子是不是登记以后从别处推送了、现在还在下载器里（种子记录里同站同编号，或者登记时的哈希），
// 以及推送时记下的哈希。不算的：登记以前推送的（照常读详情，推送时再按下载器里有没有判断）、刷流推的（按刷流规则随时会删，
// 同订阅）、自动删种删掉的（is_expired）、免费期结束删掉的（任务编号清空）、归档了的。删掉以后再等免费、免费了再推是支持的用法。
// 记录里有下载器与哈希时再到那台下载器现查一次（在下载器页面删掉的种子记录里看不出来）：不在了不算，查不了时也不算、照常读详情。
func (s *Service) pushedElsewhere(ctx context.Context, w models.FreeWatch, r *roundState) (string, string, bool) {
	db := s.cfg.DB.WithContext(ctx)
	type pushed struct {
		TorrentHash    *string
		DownloadSource string
		DownloaderName string
		DownloaderID   *uint
	}
	if !db.Migrator().HasTable("torrent_infos") {
		return "", "", false
	}
	q := db.Table("torrent_infos").Select("torrent_hash, download_source, downloader_name, downloader_id").
		Where("is_pushed = ? AND downloader_task_id <> '' AND push_time IS NOT NULL AND julianday(push_time) >= julianday(?)", true, w.CreatedAt).
		Where("COALESCE(download_source, '') <> ? AND (is_expired IS NULL OR is_expired = ?)", models.DownloadSourceBrush, false)
	site := strings.ToLower(w.SiteName)
	if w.KnownHash != "" {
		q = q.Where("(lower(site_name) = ? AND (torrent_id = ? OR detail_id = ?)) OR lower(torrent_hash) = ?", site, w.TorrentID, w.TorrentID, w.KnownHash)
	} else {
		q = q.Where("lower(site_name) = ? AND (torrent_id = ? OR detail_id = ?)", site, w.TorrentID, w.TorrentID)
	}
	var rows []pushed
	if err := q.Order("id").Limit(3).Scan(&rows).Error; err != nil {
		s.cfg.Logger.Warnf("[等免费] 读取种子记录失败，照常检查: %v", err)
		return "", "", false
	}
	for _, p := range rows {
		hash := ""
		if p.TorrentHash != nil {
			hash = strings.ToLower(*p.TorrentHash)
		}
		if hash != "" && p.DownloaderID != nil && *p.DownloaderID != 0 && !s.stillPresent(ctx, r, *p.DownloaderID, hash) {
			continue
		}
		msg := "已经从别处推送过"
		var parts []string
		if p.DownloadSource != "" {
			parts = append(parts, "来源 "+p.DownloadSource)
		}
		if p.DownloaderName != "" {
			parts = append(parts, "推到 "+p.DownloaderName)
		}
		if len(parts) > 0 {
			msg += "（" + strings.Join(parts, "，") + "）"
		}
		return msg + "，不用再等", hash, true
	}
	return "", "", false
}

// stillPresent 报告种子记录里推到的那台下载器现在还有这个种子（没接上 Present 时按记录算）。查不了时按没有算，
// 这一轮同一台下载器不再问（连不上的下载器每问一次都要等到时限）。
func (s *Service) stillPresent(ctx context.Context, r *roundState, dlID uint, hash string) bool {
	if s.cfg.Present == nil {
		return true
	}
	if r.unreachable[dlID] {
		return false
	}
	pctx, cancel := context.WithTimeout(ctx, presentTimeout)
	got, err := s.cfg.Present(pctx, dlID, []string{hash})
	cancel()
	if err != nil {
		s.cfg.Logger.Warnf("[等免费] 查下载器 %d 里还有没有推送过的种子失败，照常检查: %v", dlID, err)
		if r.unreachable == nil {
			r.unreachable = map[uint]bool{}
		}
		r.unreachable[dlID] = true
		return false
	}
	for h, ok := range got {
		if ok && strings.EqualFold(h, hash) {
			return true
		}
	}
	return false
}

// presentTimeout 是本地判断时问一个下载器最多等多久；超时按这个下载器里都没有算，照常读详情。
var presentTimeout = 10 * time.Second

// presentIn 是这一轮要看的记录里，登记时有哈希的种子哪些已经在下载器里：每个下载器问一次。出错时那个下载器按都没有算。
func (s *Service) presentIn(ctx context.Context, rows []models.FreeWatch) map[uint]map[string]bool {
	out := map[uint]map[string]bool{}
	if s.cfg.Present == nil {
		return out
	}
	byDL := map[uint][]string{}
	for _, w := range rows {
		if w.KnownHash != "" {
			byDL[w.DownloaderID] = append(byDL[w.DownloaderID], w.KnownHash)
		}
	}
	for id, hashes := range byDL {
		// 每个下载器单独限时：连不上的下载器重连可能要等几十秒，不能拖住这一轮
		pctx, cancel := context.WithTimeout(ctx, presentTimeout)
		got, err := s.cfg.Present(pctx, id, hashes)
		cancel()
		if err != nil {
			s.cfg.Logger.Warnf("[等免费] 查下载器 %d 里有没有这些种子失败，照常检查: %v", id, err)
			continue
		}
		m := map[string]bool{}
		for h, ok := range got {
			if ok {
				m[strings.ToLower(h)] = true
			}
		}
		out[id] = m
	}
	return out
}
