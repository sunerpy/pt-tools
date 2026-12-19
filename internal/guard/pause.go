package guard

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"github.com/sunerpy/pt-tools/models"
	"github.com/sunerpy/pt-tools/thirdpart/downloader"
)

// 暂停在下的种子（B5）：先写意图、再动下载器、最后读回确认，都在删除锁里做（和自动删种、刷流暂停不打架）。
//  1. 找出这个站点 Progress<1、在下载或排队的种子（单站归属，规则同台账；D4：包括用户自己加的）；
//  2. 每个种子先写一行 pausing，pt-tools 推送过的同一个事务里在 TorrentInfo 记系统暂停（进「暂停任务」页）；
//  3. 按下载器批量 PauseTorrents；
//  4. 读回：已暂停 → paused；仍在下载 → 保持 pausing；下载器里没有了 → gone。
// 对账（启动、每次评估、监控每一拍）：pausing 的再暂停、再读回；paused 的又在跑了 → 用户手动开的，记 user_resumed；
// 触发时连不上的下载器补扫。恢复：resuming → ResumeTorrents → 读回确认 resumed 并清系统暂停标记。

// errSiteNotTripped 表示写意图时站点已经恢复了（别处刚恢复），这一批不再暂停。
var errSiteNotTripped = errors.New("站点已恢复")

// pauseOutcome 是一次暂停或对账的结果：paused 是这个站点现在确认暂停的种子数，pending 是还没暂停成的，
// unreachable 是没读到的下载器。
type pauseOutcome struct {
	paused      int
	pending     int
	unreachable []string
}

// downloading 报告种子是不是在下载：没下完，状态是下载中、排队（qB 的停滞下载也归在下载中）。
func downloading(t downloader.Torrent) bool {
	if t.Progress >= 1 || t.IsCompleted {
		return false
	}
	return t.State == downloader.TorrentDownloading || t.State == downloader.TorrentQueued
}

// stopped 报告种子是不是停着（qB 4 的暂停、5 的停止，Transmission 的停止）。
func stopped(t downloader.Torrent) bool {
	return t.State == downloader.TorrentPaused || t.State == downloader.TorrentStopped
}

func parseIDs(raw string) []uint {
	var ids []uint
	if strings.TrimSpace(raw) == "" {
		return ids
	}
	_ = json.Unmarshal([]byte(raw), &ids)
	return ids
}

// pauseSite 在删除锁里暂停这个站点在下的种子（触发以后与对账补扫时调用）。
func (g *Guard) pauseSite(ctx context.Context, site string) pauseOutcome {
	unlock, err := g.lockRemoval(ctx)
	if err != nil {
		g.cfg.Logger.Warnf("[分享率保护] 等删除锁超时，%s 的种子留到对账时暂停: %v", site, err)
		return g.countOutcome(ctx, site, pauseOutcome{unreachable: []string{"删除锁"}})
	}
	defer unlock()
	dls, failed, err := g.downloaders(ctx)
	if err != nil {
		g.cfg.Logger.Warnf("[分享率保护] 读取下载器列表失败，%s 的种子留到对账时暂停: %v", site, err)
		return g.countOutcome(ctx, site, pauseOutcome{unreachable: []string{"全部下载器"}})
	}
	out := pauseOutcome{}
	for _, f := range failed {
		out.unreachable = append(out.unreachable, f.Name)
	}
	g.scanLocked(ctx, site, dls, &out)
	return g.countOutcome(ctx, site, out)
}

// scanLocked 扫这次触发以后还没扫过的下载器：暂停这个站点在下的种子，扫完的下载器记进 pause_scanned。调用方持删除锁。
func (g *Guard) scanLocked(ctx context.Context, site string, dls []Downloader, out *pauseOutcome) {
	db := g.cfg.DB.WithContext(ctx)
	var state models.RatioGuardState
	if err := db.Where("site = ?", site).Limit(1).Find(&state).Error; err != nil || state.State != models.RatioGuardTripped {
		return
	}
	scanned := parseIDs(state.PauseScanned)
	resolver := g.cfg.Resolver()
	changed := false
	for _, d := range dls {
		if slices.Contains(scanned, d.ID) {
			continue
		}
		if d.DL == nil {
			out.unreachable = append(out.unreachable, d.Name)
			continue
		}
		torrents, err := d.DL.GetAllTorrents()
		if err != nil {
			g.cfg.Logger.Warnf("[分享率保护] 读取下载器 %s 的种子列表失败，%s 的种子留到对账时暂停: %v", d.Name, site, err)
			out.unreachable = append(out.unreachable, d.Name)
			continue
		}
		var cands []downloader.Torrent
		var hashes []string
		for _, t := range torrents {
			if h := strings.ToLower(strings.TrimSpace(t.InfoHash)); h != "" && downloading(t) {
				cands = append(cands, t)
				hashes = append(hashes, h)
			}
		}
		var targets []downloader.Torrent
		if len(cands) > 0 {
			set, err := loadRecords(ctx, g.cfg.DB, hashes)
			if err != nil {
				g.cfg.Logger.Warnf("[分享率保护] %v，下载器 %s 留到对账时再扫", err, d.Name)
				out.unreachable = append(out.unreachable, d.Name)
				continue
			}
			for _, t := range cands {
				if attribute(t, set.byHash[strings.ToLower(t.InfoHash)], resolver) == site {
					targets = append(targets, t)
				}
			}
		}
		if len(targets) > 0 {
			if err := g.writePausing(ctx, site, d.ID, targets); err != nil {
				if errors.Is(err, errSiteNotTripped) {
					return
				}
				g.cfg.Logger.Warnf("[分享率保护] 写暂停意图失败，下载器 %s 留到对账时再扫: %v", d.Name, err)
				out.unreachable = append(out.unreachable, d.Name)
				continue
			}
			g.pauseRows(ctx, site, d, hashesOf(targets))
		}
		scanned = append(scanned, d.ID)
		changed = true
	}
	if changed {
		raw, _ := json.Marshal(scanned)
		db.Model(&models.RatioGuardState{}).Where("site = ? AND state = ?", site, models.RatioGuardTripped).
			Update("pause_scanned", string(raw))
	}
}

func hashesOf(ts []downloader.Torrent) []string {
	out := make([]string, 0, len(ts))
	for _, t := range ts {
		out = append(out, strings.ToLower(t.InfoHash))
	}
	return out
}

// writePausing 在一个事务里写 pausing 的意图，并给 pt-tools 推送过的记录记系统暂停。站点在事务里已经不是 tripped 时放弃。
func (g *Guard) writePausing(ctx context.Context, site string, dlID uint, targets []downloader.Torrent) error {
	now := g.now()
	hashes := hashesOf(targets)
	return g.cfg.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var state models.RatioGuardState
		if err := tx.Where("site = ?", site).Limit(1).Find(&state).Error; err != nil {
			return err
		}
		if state.State != models.RatioGuardTripped {
			return errSiteNotTripped
		}
		rows := make([]models.RatioGuardPaused, 0, len(targets))
		for _, t := range targets {
			rows = append(rows, models.RatioGuardPaused{
				Site: site, DownloaderID: dlID, InfoHash: strings.ToLower(t.InfoHash), Name: truncate(t.Name, 512),
				State: models.RatioGuardRowPausing, CreatedAt: now, UpdatedAt: now,
			})
		}
		if err := tx.Clauses(clause.OnConflict{
			Columns:   []clause.Column{{Name: "site"}, {Name: "downloader_id"}, {Name: "info_hash"}},
			DoUpdates: clause.AssignmentColumns([]string{"name", "state", "last_error", "updated_at"}),
		}).CreateInBatches(rows, 200).Error; err != nil {
			return fmt.Errorf("写暂停意图失败: %w", err)
		}
		for _, part := range chunks(hashes, queryChunk) {
			if err := tx.Model(&models.TorrentInfo{}).
				Where("downloader_id = ? AND LOWER(torrent_hash) IN ? AND is_pushed = ?", dlID, part, true).
				Updates(map[string]any{
					"is_paused_by_system": true, "pause_reason": models.PauseReasonRatioGuard, "paused_at": now.In(time.Local),
				}).Error; err != nil {
				return fmt.Errorf("记系统暂停失败: %w", err)
			}
		}
		return nil
	})
}

// pauseRows 对一台下载器里这些种子调 PauseTorrents 并读回，按结果改行（只改仍是 pausing 的行）。
func (g *Guard) pauseRows(ctx context.Context, site string, d Downloader, hashes []string) {
	if len(hashes) == 0 {
		return
	}
	if err := d.DL.PauseTorrents(hashes); err != nil {
		g.cfg.Logger.Warnf("[分享率保护] 下载器 %s 暂停 %s 的 %d 个种子失败，留到对账时重试: %v", d.Name, site, len(hashes), err)
		g.markRows(ctx, site, d.ID, hashes, models.RatioGuardRowPausing, models.RatioGuardRowPausing, truncate(err.Error(), 256))
		return
	}
	g.confirm(ctx, site, d, hashes, models.RatioGuardRowPausing)
}

// confirm 读回下载器里这些种子的状态，把仍是 from 的行改成确认后的状态：
// from 是 pausing 时已停 → paused；from 是 resuming 时在跑 → resumed（并清系统暂停标记）；下载器里没有了 → gone。
func (g *Guard) confirm(ctx context.Context, site string, d Downloader, hashes []string, from string) {
	torrents, err := d.DL.GetAllTorrents()
	if err != nil {
		g.markRows(ctx, site, d.ID, hashes, from, from, truncate("读回状态失败: "+err.Error(), 256))
		return
	}
	by := make(map[string]downloader.Torrent, len(torrents))
	for _, t := range torrents {
		by[strings.ToLower(t.InfoHash)] = t
	}
	var done, gone []string
	for _, h := range hashes {
		t, ok := by[h]
		switch {
		case !ok:
			gone = append(gone, h)
		case from == models.RatioGuardRowPausing && stopped(t):
			done = append(done, h)
		case from == models.RatioGuardRowResuming && downloader.Running(t):
			done = append(done, h)
		}
	}
	to := models.RatioGuardRowPaused
	if from == models.RatioGuardRowResuming {
		to = models.RatioGuardRowResumed
	}
	g.markRows(ctx, site, d.ID, done, from, to, "")
	g.markRows(ctx, site, d.ID, gone, from, models.RatioGuardRowGone, "")
	if from == models.RatioGuardRowResuming {
		g.clearSystemPause(ctx, d.ID, append(done, gone...))
		if len(done) > 0 && g.cfg.OnResumed != nil {
			g.cfg.OnResumed(ctx, d.ID, done)
		}
	}
}

// markRows 把仍是 from 的行改成 to（条件更新：别处刚改过的行不动）。
func (g *Guard) markRows(ctx context.Context, site string, dlID uint, hashes []string, from, to, lastErr string) {
	for _, part := range chunks(hashes, queryChunk) {
		if err := g.cfg.DB.WithContext(ctx).Model(&models.RatioGuardPaused{}).
			Where("site = ? AND downloader_id = ? AND info_hash IN ? AND state = ?", site, dlID, part, from).
			Updates(map[string]any{"state": to, "last_error": lastErr, "updated_at": g.now()}).Error; err != nil {
			g.cfg.Logger.Warnf("[分享率保护] 更新暂停表失败: %v", err)
		}
	}
}

// clearSystemPause 清掉保护记在 TorrentInfo 上的系统暂停标记（只清原因是分享率保护的）。
func (g *Guard) clearSystemPause(ctx context.Context, dlID uint, hashes []string) {
	for _, part := range chunks(hashes, queryChunk) {
		if err := g.cfg.DB.WithContext(ctx).Model(&models.TorrentInfo{}).
			Where("downloader_id = ? AND LOWER(torrent_hash) IN ? AND is_paused_by_system = ? AND pause_reason = ?",
				dlID, part, true, models.PauseReasonRatioGuard).
			Updates(map[string]any{"is_paused_by_system": false, "pause_reason": "", "paused_at": nil}).Error; err != nil {
			g.cfg.Logger.Warnf("[分享率保护] 清系统暂停标记失败: %v", err)
		}
	}
}

// countOutcome 按暂停表补上这个站点现在确认暂停与还没暂停成的种子数。
func (g *Guard) countOutcome(ctx context.Context, site string, out pauseOutcome) pauseOutcome {
	type cnt struct {
		State string
		N     int
	}
	var rows []cnt
	if err := g.cfg.DB.WithContext(ctx).Model(&models.RatioGuardPaused{}).Select("state, count(*) as n").
		Where("site = ?", site).Group("state").Scan(&rows).Error; err != nil {
		return out
	}
	for _, r := range rows {
		switch r.State {
		case models.RatioGuardRowPaused:
			out.paused = r.N
		case models.RatioGuardRowPausing:
			out.pending = r.N
		}
	}
	return out
}

// recordHeldStart 把被拦下、没开始的已加入种子记进暂停表（state=paused；已有的行改回 paused），恢复保护时一并开始。
func (g *Guard) recordHeldStart(ctx context.Context, site string, ref TorrentRef) error {
	if g.cfg.DB == nil {
		return errors.New("数据库未初始化")
	}
	now := g.now()
	row := models.RatioGuardPaused{
		Site: site, DownloaderID: ref.DownloaderID, InfoHash: strings.ToLower(strings.TrimSpace(ref.InfoHash)),
		Name: truncate(ref.Name, 512), State: models.RatioGuardRowPaused, CreatedAt: now, UpdatedAt: now,
	}
	return g.cfg.DB.WithContext(context.WithoutCancel(ctx)).Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "site"}, {Name: "downloader_id"}, {Name: "info_hash"}},
		DoUpdates: clause.AssignmentColumns([]string{"state", "last_error", "updated_at"}),
	}).Create(&row).Error
}

// HeldHashes 是这台下载器里由分享率保护暂停着的种子（暂停表里是 pausing 或 paused 的行），键是小写哈希。
// 刷流的「没有活动」删种规则不按它们判：没活动是因为保护把它们停了，恢复保护时要一并开始（同刷流自己暂停的，#932 P3）。
// 保护没装或读不到时返回空。
func (g *Guard) HeldHashes(ctx context.Context, downloaderID uint) map[string]bool {
	out := map[string]bool{}
	if g == nil || downloaderID == 0 {
		return out
	}
	var hashes []string
	if err := g.cfg.DB.WithContext(ctx).Model(&models.RatioGuardPaused{}).
		Where("downloader_id = ? AND state IN ?", downloaderID, []string{models.RatioGuardRowPausing, models.RatioGuardRowPaused}).
		Pluck("info_hash", &hashes).Error; err != nil {
		g.cfg.Logger.Warnf("[分享率保护] 读取下载器 %d 的保护暂停种子失败: %v", downloaderID, err)
		return out
	}
	for _, h := range hashes {
		out[strings.ToLower(h)] = true
	}
	return out
}

// HeldTripped 是这台下载器里由分享率保护暂停着、站点仍处于已触发状态的种子（暂停表里是 pausing 或 paused 的行），
// 键是小写哈希，值是站点。外部程序经 qB 兼容入口开始种子属于自动化、不算用户手动开始，要跳过它们（种子保持暂停，
// 恢复保护时一并开始）。没有站点触发、保护没装时返回空；读不到暂停表时返回错误（调用方不开始，不当成没有）。
func (g *Guard) HeldTripped(ctx context.Context, downloaderID uint) (map[string]string, error) {
	out := map[string]string{}
	if g == nil || downloaderID == 0 || len(g.TrippedSites()) == 0 {
		return out, nil
	}
	var rows []models.RatioGuardPaused
	if err := g.cfg.DB.WithContext(ctx).Select("site", "info_hash").
		Where("downloader_id = ? AND state IN ?", downloaderID, []string{models.RatioGuardRowPausing, models.RatioGuardRowPaused}).
		Find(&rows).Error; err != nil {
		return nil, fmt.Errorf("读取分享率保护暂停的种子失败: %w", err)
	}
	for _, r := range rows {
		if _, tripped := g.Tripped(r.Site); tripped {
			out[strings.ToLower(r.InfoHash)] = normSite(r.Site)
		}
	}
	return out, nil
}

// Reconcile 对账全部站点：已触发的站点补扫没扫过的下载器、再暂停没暂停成的、记下用户手动开了的；
// 没触发的站点重做没完成的恢复。启动时与监控每一拍调用。
func (g *Guard) Reconcile(ctx context.Context) {
	if g == nil {
		return
	}
	g.reconcile(ctx, nil)
}

// reconcile 对账这些站点（nil 是全部有待办的站点与已触发的站点）。
func (g *Guard) reconcile(ctx context.Context, sites []string) {
	g.reconcileMu.Lock()
	defer g.reconcileMu.Unlock()
	db := g.cfg.DB.WithContext(ctx)
	if sites == nil {
		var pending []string
		if err := db.Model(&models.RatioGuardPaused{}).Distinct("site").
			Where("state IN ?", []string{models.RatioGuardRowPausing, models.RatioGuardRowPaused, models.RatioGuardRowResuming}).
			Pluck("site", &pending).Error; err != nil {
			g.cfg.Logger.Warnf("[分享率保护] 读取暂停表失败，这次不对账: %v", err)
			return
		}
		seen := map[string]bool{}
		for _, s := range pending {
			seen[normSite(s)] = true
		}
		for _, t := range g.TrippedSites() {
			seen[t.Site] = true
		}
		for s := range seen {
			sites = append(sites, s)
		}
		slices.Sort(sites)
	}
	if len(sites) == 0 {
		return
	}
	unlock, err := g.lockRemoval(ctx)
	if err != nil {
		g.cfg.Logger.Warnf("[分享率保护] 等删除锁超时，这次不对账: %v", err)
		return
	}
	defer unlock()
	dls, failed, err := g.downloaders(ctx)
	if err != nil {
		g.cfg.Logger.Warnf("[分享率保护] 读取下载器列表失败，这次不对账: %v", err)
		return
	}
	for _, site := range sites {
		if _, tripped := g.Tripped(site); tripped {
			out := pauseOutcome{}
			g.scanLocked(ctx, site, dls, &out)
			g.reconcilePaused(ctx, site, dls, failed)
			continue
		}
		// 没触发的站点不该还有暂停意图（恢复与改 resuming 在同一个事务里）；有的话按恢复处理
		db.Model(&models.RatioGuardPaused{}).Where("site = ? AND state IN ?", site,
			[]string{models.RatioGuardRowPausing, models.RatioGuardRowPaused}).
			Updates(map[string]any{"state": models.RatioGuardRowResuming, "updated_at": g.now()})
		g.resumeLocked(ctx, site, dls, failed)
	}
}

// rowsByDownloader 读出站点这些状态的行，按下载器分组。
func (g *Guard) rowsByDownloader(ctx context.Context, site string, states ...string) map[uint][]models.RatioGuardPaused {
	var rows []models.RatioGuardPaused
	if err := g.cfg.DB.WithContext(ctx).Where("site = ? AND state IN ?", site, states).Order("id").Find(&rows).Error; err != nil {
		g.cfg.Logger.Warnf("[分享率保护] 读取 %s 的暂停表失败: %v", site, err)
		return nil
	}
	out := map[uint][]models.RatioGuardPaused{}
	for _, r := range rows {
		out[r.DownloaderID] = append(out[r.DownloaderID], r)
	}
	return out
}

func findDownloader(dls []Downloader, id uint) (Downloader, bool) {
	for _, d := range dls {
		if d.ID == id && d.DL != nil {
			return d, true
		}
	}
	return Downloader{}, false
}

const unreachableText = "下载器连不上"

// reconcilePaused 对已触发的站点：pausing 的再暂停、再读回；paused 的在下载器里又在跑了（用户手动开的）记 user_resumed。
func (g *Guard) reconcilePaused(ctx context.Context, site string, dls []Downloader, _ []DownloaderError) {
	for dlID, rows := range g.rowsByDownloader(ctx, site, models.RatioGuardRowPausing, models.RatioGuardRowPaused) {
		d, ok := findDownloader(dls, dlID)
		if !ok {
			g.markRows(ctx, site, dlID, hashesOfRows(rows, models.RatioGuardRowPausing), models.RatioGuardRowPausing, models.RatioGuardRowPausing, unreachableText)
			continue
		}
		torrents, err := d.DL.GetAllTorrents()
		if err != nil {
			g.markRows(ctx, site, dlID, hashesOfRows(rows, models.RatioGuardRowPausing), models.RatioGuardRowPausing, models.RatioGuardRowPausing, unreachableText)
			continue
		}
		by := map[string]downloader.Torrent{}
		for _, t := range torrents {
			by[strings.ToLower(t.InfoHash)] = t
		}
		var gonePaused, gonePausing, userResumed, nowStopped, retry []string
		for _, r := range rows {
			t, ok := by[r.InfoHash]
			switch {
			case !ok && r.State == models.RatioGuardRowPaused:
				gonePaused = append(gonePaused, r.InfoHash)
			case !ok:
				gonePausing = append(gonePausing, r.InfoHash)
			case r.State == models.RatioGuardRowPaused && downloader.Running(t):
				userResumed = append(userResumed, r.InfoHash)
			case r.State == models.RatioGuardRowPausing && stopped(t):
				nowStopped = append(nowStopped, r.InfoHash)
			case r.State == models.RatioGuardRowPausing:
				retry = append(retry, r.InfoHash)
			}
		}
		g.markRows(ctx, site, dlID, gonePaused, models.RatioGuardRowPaused, models.RatioGuardRowGone, "")
		g.markRows(ctx, site, dlID, gonePausing, models.RatioGuardRowPausing, models.RatioGuardRowGone, "")
		g.markRows(ctx, site, dlID, userResumed, models.RatioGuardRowPaused, models.RatioGuardRowUserResumed, "")
		g.markRows(ctx, site, dlID, nowStopped, models.RatioGuardRowPausing, models.RatioGuardRowPaused, "")
		if len(userResumed) > 0 {
			g.cfg.Logger.Infof("[分享率保护] %s 有 %d 个保护暂停的种子被手动开始了，不再暂停它们", site, len(userResumed))
			g.clearSystemPause(ctx, dlID, userResumed)
		}
		g.pauseRows(ctx, site, d, retry)
	}
}

func hashesOfRows(rows []models.RatioGuardPaused, state string) []string {
	var out []string
	for _, r := range rows {
		if r.State == state {
			out = append(out, r.InfoHash)
		}
	}
	return out
}

type resumeOutcome struct {
	resumed, pending, gone int
}

// resumeSite 在删除锁里开始站点保护暂停的种子（恢复以后调用）。
func (g *Guard) resumeSite(ctx context.Context, site string) resumeOutcome {
	unlock, err := g.lockRemoval(ctx)
	if err != nil {
		g.cfg.Logger.Warnf("[分享率保护] 等删除锁超时，%s 的种子留到对账时开始: %v", site, err)
		return g.countResume(ctx, site, nil)
	}
	defer unlock()
	dls, failed, err := g.downloaders(ctx)
	if err != nil {
		g.cfg.Logger.Warnf("[分享率保护] 读取下载器列表失败，%s 的种子留到对账时开始: %v", site, err)
		return g.countResume(ctx, site, nil)
	}
	before := g.rowsByDownloader(ctx, site, models.RatioGuardRowResuming)
	g.resumeLocked(ctx, site, dls, failed)
	return g.countResume(ctx, site, before)
}

// resumeLocked 对 resuming 的行：已经在跑的直接记 resumed；其余 ResumeTorrents 后读回确认。调用方持删除锁。
func (g *Guard) resumeLocked(ctx context.Context, site string, dls []Downloader, _ []DownloaderError) {
	for dlID, rows := range g.rowsByDownloader(ctx, site, models.RatioGuardRowResuming) {
		hashes := hashesOfRows(rows, models.RatioGuardRowResuming)
		d, ok := findDownloader(dls, dlID)
		if !ok {
			g.markRows(ctx, site, dlID, hashes, models.RatioGuardRowResuming, models.RatioGuardRowResuming, unreachableText)
			continue
		}
		if err := d.DL.ResumeTorrents(hashes); err != nil {
			g.cfg.Logger.Warnf("[分享率保护] 下载器 %s 开始 %s 的 %d 个种子失败，留到对账时重试: %v", d.Name, site, len(hashes), err)
			g.markRows(ctx, site, dlID, hashes, models.RatioGuardRowResuming, models.RatioGuardRowResuming, truncate(err.Error(), 256))
			continue
		}
		g.confirm(ctx, site, d, hashes, models.RatioGuardRowResuming)
	}
}

// countResume 数这次恢复的结果：before 里的行现在是 resumed、gone 还是仍是 resuming。
func (g *Guard) countResume(ctx context.Context, site string, before map[uint][]models.RatioGuardPaused) resumeOutcome {
	var ids []uint
	for _, rows := range before {
		for _, r := range rows {
			ids = append(ids, r.ID)
		}
	}
	out := resumeOutcome{}
	q := g.cfg.DB.WithContext(ctx).Model(&models.RatioGuardPaused{}).Where("site = ?", site)
	if before != nil {
		if len(ids) == 0 {
			return out
		}
		q = q.Where("id IN ?", ids)
	} else {
		q = q.Where("state = ?", models.RatioGuardRowResuming)
	}
	var rows []models.RatioGuardPaused
	if err := q.Find(&rows).Error; err != nil {
		return out
	}
	for _, r := range rows {
		switch r.State {
		case models.RatioGuardRowResumed:
			out.resumed++
		case models.RatioGuardRowGone:
			out.gone++
		case models.RatioGuardRowResuming:
			out.pending++
		}
	}
	return out
}
