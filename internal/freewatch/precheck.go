package freewatch

import (
	"cmp"
	"context"
	"errors"
	"strings"
	"time"

	ptinternal "github.com/sunerpy/pt-tools/internal"
	"github.com/sunerpy/pt-tools/models"
)

// 检查前的本地判断（#935 P2）：读详情以前先看本地记录，不用再等的直接结束，不发站点请求、不花配额。
// 顺序：拉黑了 → 种子记录里推送过 → 下载器里已经有（只对登记时有哈希的）。这几种都不发通知（不是等免费推的）。
// 查库、查下载器出错时只记日志，照常读详情：本地判断只是省请求，推送时的重复检测还在。

// precheck 用本地记录判断这一条还用不用等，处理掉了返回 true。
func (s *Service) precheck(ctx context.Context, w models.FreeWatch, r *roundState) bool {
	// 推送已经改为辅种（#933）：先看辅种的结果。辅种成了按已推送结束、照常通知（入口的种子记录这时已经写成推送过，
	// 下面的判断会把它当成从别处推送的）；辅种进行中、在等原种子下完时不读详情，过一会儿再看（选的下载器就是数据所在的
	// 那台时，里面那份是还在校验的新种子，不能当成已经有了）
	if st := s.reseedState(ctx, w); st.Result == "done" {
		s.mu.Lock()
		defer s.mu.Unlock()
		s.reseedDone(ctx, w, st)
		return true
	} else if st.Pending() {
		return s.deferLocal(ctx, w.ID, cmp.Or(st.Message, "在等辅种的结果"), r)
	}
	if msg, ok := s.blockedText(ctx, w); ok {
		return s.endLocal(ctx, w, models.FreeWatchCanceled, models.FreeWatchEndBlocked, msg, "")
	}
	if hit, ok := s.pushedElsewhere(ctx, w, r); ok {
		if hit.own {
			return s.endOwnPush(ctx, w, hit)
		}
		return s.endLocal(ctx, w, models.FreeWatchPushed, models.FreeWatchEndElsewhere, hit.msg, hit.hash)
	}
	if w.KnownHash != "" && r.present[w.DownloaderID][w.KnownHash] {
		if s.brushHeld(ctx, w.DownloaderID, w.KnownHash) {
			return s.deferLocal(ctx, w.ID, brushHeldText, r)
		}
		if ownPushPending(w) {
			return s.endOwnPush(ctx, w, s.ownHit(ctx, w, "", w.KnownHash))
		}
		return s.endLocal(ctx, w, models.FreeWatchPushed, models.FreeWatchEndElsewhere, "下载器里已经有这个种子，不用再等", w.KnownHash)
	}
	return false
}

// 这一条自己推送时出错、被打断时说明的开头（见 check、interrupted）。
const (
	pushFailedText   = "免费了，但推送失败："
	pushNoResultText = "免费了，但推送没有结果"
	pushTwiceText    = "免费了，但推送连着两次被这一轮打断"
	// pushNotAddedText 是推送报错、但确定没有加进下载器时的开头（见 ptinternal.IsPushNotAdded）：不算自己推送报错，
	// 之后在选的下载器里看到这个种子时是别处加的
	pushNotAddedText = "免费了，但这次没加进下载器："
)

// ownPushPending 报告这一条上一次是自己推送时出错或被打断（说明还是那一次写的）：报错时种子也可能其实加进了选的下载器
// （例如响应超时），之后在选的下载器里看到它时按自己推的算。之后又有了别的结果的（刷流在管、没放行、读不到优惠）不算：
// 那时候选的下载器里的种子不是这一条推的，或者说不准（#973 第六轮评审）。
func ownPushPending(w models.FreeWatch) bool {
	m := w.Message
	return m == interruptedText || strings.HasPrefix(m, pushFailedText) || strings.HasPrefix(m, pushNoResultText) ||
		strings.HasPrefix(m, pushTwiceText)
}

// ownHit 是这一条自己推送报错、种子其实在选的下载器（名字是 name，为空时按选的下载器查）里时的结果。
func (s *Service) ownHit(ctx context.Context, w models.FreeWatch, name, hash string) pushHit {
	if name == "" {
		name = s.downloaderName(ctx, w.DownloaderID)
	}
	return pushHit{
		msg: "免费了，已推送：推送时下载器报了错，但种子已经在 " + name + " 里了（可能还暂停着，需要时请手动开始）", hash: hash,
		downloader: name, own: true,
	}
}

// landedAfterOwnError 是到期、连续失败到了上限这两种最后的结果以前的判断（别的时候由 precheck、check 判断），只看上一次是
// 自己推送报错、被打断的（见 ownPushPending）：种子记录里登记以后的推送还在（来源是等免费、在选的下载器里的是自己推的，别的
// 照 precheck 记成从别处下载，#973 第七轮评审），或者选的下载器里现在有它（下好种子文件时记下了哈希，算自己推的）。
func (s *Service) landedAfterOwnError(ctx context.Context, w models.FreeWatch, r *roundState) (pushHit, bool) {
	if !ownPushPending(w) {
		return pushHit{}, false
	}
	if hit, ok := s.pushedElsewhere(ctx, w, r); ok {
		return hit, true
	}
	if w.KnownHash != "" && s.cfg.Present != nil && s.stillPresent(ctx, r, w.DownloaderID, w.KnownHash) &&
		!s.brushHeld(ctx, w.DownloaderID, w.KnownHash) {
		return s.ownHit(ctx, w, "", w.KnownHash), true
	}
	return pushHit{}, false
}

// endLanded 按 landedAfterOwnError 的结果结束（调用方持有 s.mu）：自己推的按已推送结束、发通知；别处推送的记成从别处下载、
// 不发通知（同 precheck）。checked 为真时是检查的结果。
func (s *Service) endLanded(ctx context.Context, w models.FreeWatch, hit pushHit, checked bool) {
	if hit.own {
		s.ownPushed(ctx, w, hit, checked)
		return
	}
	_, _ = s.finish(ctx, w, models.FreeWatchPushed, models.FreeWatchEndElsewhere, hit.msg, hit.hash, checked)
}

// brushHeldText 是选的下载器里的这个种子是刷流加的时的说明。
const brushHeldText = "选的下载器里有刷流加的这个种子：刷流按自己的规则会删掉它，删掉以后照常等免费再推"

// brushHeld 报告这台下载器上刷流任务是不是正在管这个种子（按刷流记录认，同自动删种；交还了的不算）：刷流按自己的规则
// 随时会删，不算已有（同订阅不认领刷流的种子），等它删掉以后照常推。查不了时按是刷流的算：照常等，不结束。
func (s *Service) brushHeld(ctx context.Context, dlID uint, hash string) bool {
	if hash == "" || dlID == 0 {
		return false
	}
	held, err := models.NewBrushRepository(s.cfg.DB.WithContext(ctx)).HoldsOn(dlID, hash)
	switch {
	case err != nil && strings.Contains(err.Error(), "no such table"):
		return false
	case err != nil:
		s.cfg.Logger.Warnf("[等免费] 查种子是不是刷流在管失败，照常等: %v", err)
		return true
	}
	return held
}

// deferLocal 按本地判断这一轮不读详情，过一个复查间隔再看（不算一次检查）。已经不在等了的不动。
func (s *Service) deferLocal(ctx context.Context, id uint, msg string, r *roundState) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.cfg.Now()
	gap := r.st.Recheck()
	if err := s.cfg.DB.WithContext(ctx).Model(&models.FreeWatch{}).Where("id = ? AND status = ?", id, models.FreeWatchWatching).
		Updates(map[string]any{"next_check_at": now.Add(gap*4/5 + s.cfg.Jitter(gap*2/5)), "message": clip(msg, 1024), "updated_at": now}).Error; err != nil {
		s.cfg.Logger.Warnf("[等免费] 保存 #%d 的检查结果失败: %v", id, err)
	}
	return true
}

// rememberHash 记下推送时算出的哈希（登记时不知道的）：之后的本地判断能直接看选的下载器里有没有它，不用再读详情。
func (s *Service) rememberHash(ctx context.Context, id uint, hash string) {
	if hash = strings.ToLower(strings.TrimSpace(hash)); hash == "" {
		return
	}
	if err := s.cfg.DB.WithContext(ctx).Model(&models.FreeWatch{}).Where("id = ? AND known_hash = ''", id).
		Update("known_hash", hash).Error; err != nil {
		s.cfg.Logger.Warnf("[等免费] 记下 #%d 的哈希失败: %v", id, err)
	}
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

// endOwnPush 按已推送结束等免费自己推的那一次（推送时下载器报了错、种子其实加进去了，见 ownPushPending），
// 照常发「已推送」的通知，写明种子可能还暂停着。这期间被取消、已经结束时也算处理掉了。
func (s *Service) endOwnPush(ctx context.Context, w models.FreeWatch, hit pushHit) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.ownPushed(ctx, w, hit, false)
}

// ownPushed 是 endOwnPush 不加锁的版本（调用方持有 s.mu）；checked 为真时是检查的结果。
func (s *Service) ownPushed(ctx context.Context, w models.FreeWatch, hit pushHit, checked bool) bool {
	row, err := s.finish(ctx, w, models.FreeWatchPushed, models.FreeWatchEndPushed, hit.msg, hit.hash, checked)
	if err != nil {
		return errors.Is(err, ErrNotWatching)
	}
	s.notify(ctx, Message{Kind: KindPushed, Watch: *row, Downloader: hit.downloader, PushError: true})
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

// pushHit 是本地记录里查到的、登记以后的推送（见 pushedElsewhere）。
type pushHit struct {
	msg, hash, downloader string
	// own 是这一条自己推的：推送时下载器报了错、种子其实加进了选的下载器（免费结束监控过一会儿补记成已推送，记录的来源是
	// 等免费、下载器是选的那台），并且这一条上一次就是推送报错或被打断（ownPushPending）。按已推送结束，不记成从别处下载。
	// 来源是等免费、却在别的下载器里的不算：被闸门挡下的推送也会把种子记录的来源改成等免费（#973 第六轮评审）
	own bool
}

// pushedElsewhere 报告这个种子是不是登记以后从别处推送了、现在还在下载器里（种子记录里同站同编号，或者登记时的哈希），
// 以及推送时记下的哈希。不算的：登记以前推送的（照常读详情，推送时再按下载器里有没有判断）、刷流在管的（按刷流规则随时会删，
// 同订阅；交还了的算用户的）、免费期结束删掉的（任务编号清空）、归档了的。删掉以后再等免费、免费了再推是支持的用法。
// 记录里有下载器与哈希时到那台下载器现查一次（在下载器页面、自动删种删掉的种子记录里看不出来）：不在了不算，查不了时也不算、
// 照常读详情；现查不了的（没有下载器或哈希、没接上下载器）才按自动删种的标记（is_expired，再推时不复位）排除。
func (s *Service) pushedElsewhere(ctx context.Context, w models.FreeWatch, r *roundState) (pushHit, bool) {
	db := s.cfg.DB.WithContext(ctx)
	type pushed struct {
		TorrentHash    *string
		DownloadSource string
		DownloaderName string
		DownloaderID   *uint
		IsExpired      bool
	}
	if !db.Migrator().HasTable("torrent_infos") {
		return pushHit{}, false
	}
	q := db.Table("torrent_infos").Select("torrent_hash, download_source, downloader_name, downloader_id, COALESCE(is_expired, 0) AS is_expired").
		Where("is_pushed = ? AND downloader_task_id <> '' AND push_time IS NOT NULL AND julianday(push_time) >= julianday(?)", true, w.CreatedAt)
	site := strings.ToLower(w.SiteName)
	if w.KnownHash != "" {
		q = q.Where("(lower(site_name) = ? AND (torrent_id = ? OR detail_id = ?)) OR lower(torrent_hash) = ?", site, w.TorrentID, w.TorrentID, w.KnownHash)
	} else {
		q = q.Where("lower(site_name) = ? AND (torrent_id = ? OR detail_id = ?)", site, w.TorrentID, w.TorrentID)
	}
	var rows []pushed
	if err := q.Order("id").Limit(3).Scan(&rows).Error; err != nil {
		s.cfg.Logger.Warnf("[等免费] 读取种子记录失败，照常检查: %v", err)
		return pushHit{}, false
	}
	for _, p := range rows {
		hash := ""
		if p.TorrentHash != nil {
			hash = strings.ToLower(*p.TorrentHash)
		}
		dlKnown := p.DownloaderID != nil && *p.DownloaderID != 0
		// 刷流在管的（按刷流记录认：交还了的算用户的）不算；来源是刷流、又认不出在哪台的也不算
		if (hash != "" && dlKnown && s.brushHeld(ctx, *p.DownloaderID, hash)) ||
			(p.DownloadSource == models.DownloadSourceBrush && (hash == "" || !dlKnown)) {
			continue
		}
		switch {
		case hash != "" && dlKnown && s.cfg.Present != nil:
			if !s.stillPresent(ctx, r, *p.DownloaderID, hash) {
				continue
			}
		case p.IsExpired:
			continue
		}
		if p.DownloadSource == ptinternal.SourceKindFreeWatch && dlKnown && *p.DownloaderID == w.DownloaderID && ownPushPending(w) {
			return s.ownHit(ctx, w, p.DownloaderName, hash), true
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
		return pushHit{msg: msg + "，不用再等", hash: hash}, true
	}
	return pushHit{}, false
}

// stillPresent 报告种子记录里推到的那台下载器现在还有这个种子。查不了时按没有算，
// 这一轮同一台下载器不再问（连不上的下载器每问一次都要等到时限）。
func (s *Service) stillPresent(ctx context.Context, r *roundState, dlID uint, hash string) bool {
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
