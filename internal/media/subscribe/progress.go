package subscribe

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/sunerpy/pt-tools/internal/media/organize"
	"github.com/sunerpy/pt-tools/models"
	"github.com/sunerpy/pt-tools/thirdpart/downloader"
)

// Progress 是订阅的进度。电影：Total 为 1，入了库 InLibrary 为 1。剧集按追剧台账算：Total 是有效总集数，
// Required 是要追的集（起始集以后、没有跳过的），Missing 是其中已播、不在库也不在下载的（含等版本的）。
type Progress struct {
	Total       int `json:"total"`
	Required    int `json:"required"`
	Aired       int `json:"aired"`
	InLibrary   int `json:"in_library"`
	Downloading int `json:"downloading"`
	Waiting     int `json:"waiting"`
	Skipped     int `json:"skipped"`
	// Downloaded 是 Downloading 里种子在下载器里已经下完、等整理入库的集数（电影是 0 或 1），DownloadedEpisodes 是这几集
	// （剧集，按集号）。这几集的状态仍是下载中：集的状态不加新的取值（旧版的 App 不认识）
	Downloaded         int   `json:"downloaded"`
	DownloadedEpisodes []int `json:"downloaded_episodes,omitempty"`
	Missing            []int `json:"missing,omitempty"`
	// States 是每一集的状态（按集号，剧集才有）：列表里画格子用，不用另读详情
	States []string `json:"states,omitempty"`
	// Episodes 是每一集的情况（详情里才有）
	Episodes []EpisodeState `json:"episodes,omitempty"`
}

// EpisodeState 是一集的情况：library 已入库、downloading 下载中、missing 缺、waiting_version 等锁住的版本、
// upcoming 还没播出、skipped 不追（起始集以前的或跳过的）。
type EpisodeState struct {
	Number  int    `json:"number"`
	Name    string `json:"name,omitempty"`
	AirDate string `json:"air_date,omitempty"`
	State   string `json:"state"`
	// Source 是状态从哪里来的（library、subscription、downloader）；Version 是这一集现在的版本（制作组与分辨率）
	Source       string `json:"source,omitempty"`
	Version      string `json:"version,omitempty"`
	ManualSkip   bool   `json:"manual_skip,omitempty"`
	ManualUnlock bool   `json:"manual_unlock,omitempty"`
	// Downloaded 是下载中的这一集的种子在下载器里已经下完、等整理入库
	Downloaded bool `json:"downloaded,omitempty"`
}

// 一集的情况。
const (
	EpisodeLibrary     = models.MediaEpisodeLibrary
	EpisodeDownloading = models.MediaEpisodeDownloading
	EpisodeMissing     = models.MediaEpisodeMissing
	EpisodeUpcoming    = models.MediaEpisodeUpcoming
	EpisodeWaiting     = models.MediaEpisodeWaitingVersion
	EpisodeSkipped     = models.MediaEpisodeSkipped
)

func yearOf(date string) int {
	if len(date) < 4 {
		return 0
	}
	y, _ := strconv.Atoi(date[:4])
	return y
}

// movieInLibrary 报告电影有没有已整理的记录。
func (s *Service) movieInLibrary(ctx context.Context, sub *models.MediaSubscription) (bool, error) {
	var n int64
	if err := s.cfg.DB.WithContext(ctx).Model(&models.MediaTransferHistory{}).
		Where("status = ? AND media_type = ? AND tmdb_id = ?", models.MediaTransferDone, models.MediaKindMovie, sub.TMDBID).
		Count(&n).Error; err != nil {
		return false, fmt.Errorf("读取整理记录失败: %w", err)
	}
	return n > 0, nil
}

func (s *Service) torrents(ctx context.Context, subID uint, statuses ...string) ([]models.MediaSubscriptionTorrent, error) {
	var rows []models.MediaSubscriptionTorrent
	db := s.cfg.DB.WithContext(ctx).Where("subscription_id = ?", subID)
	if len(statuses) > 0 {
		db = db.Where("status IN ?", statuses)
	}
	if err := db.Order("id").Find(&rows).Error; err != nil {
		return nil, fmt.Errorf("读取订阅的种子失败: %w", err)
	}
	return rows, nil
}

func spanOf(t models.MediaSubscriptionTorrent) span {
	return span{Start: t.Episode, End: max(t.EpisodeEnd, t.Episode), Whole: t.Complete}
}

// progress 算订阅的进度（detail 为真时带上每一集）：剧集读追剧台账（没有时重建一次）。
func (s *Service) progress(ctx context.Context, sub *models.MediaSubscription, detail bool) (*Progress, error) {
	if sub.MediaType == models.MediaKindMovie {
		downloading, err := s.torrents(ctx, sub.ID, models.MediaSubTorrentDownloading)
		if err != nil {
			return nil, err
		}
		in, merr := s.movieInLibrary(ctx, sub)
		if merr != nil {
			return nil, merr
		}
		p := &Progress{Total: 1, Required: 1, Aired: 1}
		switch {
		case in:
			p.InLibrary = 1
		case len(downloading) > 0:
			p.Downloading = 1
			if slices.ContainsFunc(downloading, func(t models.MediaSubscriptionTorrent) bool { return t.DownloadedAt != nil }) {
				p.Downloaded = 1
			}
		default:
			p.Missing = []int{1}
		}
		return p, nil
	}
	lg, err := s.ledgerRows(ctx, sub)
	if err != nil {
		return nil, err
	}
	if lg.downloaded == nil {
		if lg.downloaded, lg.unconfirmed, err = s.displayTorrentIDs(ctx, []uint{sub.ID}); err != nil {
			return nil, err
		}
		lg.today, lg.start = s.cfg.Now().In(time.Local).Format(time.DateOnly), sub.StartEpisode
	}
	return progressOf(lg, detail), nil
}

// progressOf 是台账的进度。
func progressOf(lg *ledger, detail bool) *Progress {
	p := &Progress{Total: len(lg.rows)}
	if len(lg.unconfirmed) == 0 {
		p.Required, p.Aired, p.Missing = len(lg.required), lg.aired, lg.missing
	}
	if lg.total > p.Total {
		p.Total = lg.total
	}
	for _, r := range lg.rows {
		if len(lg.unconfirmed) != 0 {
			// 台账防重时也给未播、跳过的集占了位置，展示时按实际能确认的集重新计数。
			r = visibleEpisode(r, lg.unconfirmed, lg.start, lg.today)
			if r.Episode >= lg.start && !r.ManualSkip && r.State != models.MediaEpisodeSkipped {
				p.Required++
				if airedOn(r.AirDate, lg.today) || (r.AirDate == "" && (r.State == models.MediaEpisodeLibrary || r.State == models.MediaEpisodeDownloading)) {
					p.Aired++
				}
				if r.State == models.MediaEpisodeMissing || r.State == models.MediaEpisodeWaitingVersion {
					p.Missing = append(p.Missing, r.Episode)
				}
			}
		}
		p.States = append(p.States, r.State)
		switch r.State {
		case models.MediaEpisodeLibrary:
			p.InLibrary++
		case models.MediaEpisodeDownloading:
			p.Downloading++
		case models.MediaEpisodeWaitingVersion:
			p.Waiting++
		case models.MediaEpisodeSkipped:
			p.Skipped++
		}
		// 下载中的集记的是订阅种子的编号（Ref）：种子在下载器里已经下完、等整理入库
		downloaded := r.State == models.MediaEpisodeDownloading && lg.downloaded[uint(refID(r.Ref))]
		if downloaded {
			p.Downloaded++
			p.DownloadedEpisodes = append(p.DownloadedEpisodes, r.Episode)
		}
		if detail {
			e := EpisodeState{
				Number: r.Episode, Name: r.Name, AirDate: r.AirDate, State: r.State, Source: r.Source, ManualSkip: r.ManualSkip, ManualUnlock: r.ManualUnlock,
				Downloaded: downloaded,
			}
			e.Version = strings.TrimSpace(r.VersionGroup + " " + r.VersionResolution)
			p.Episodes = append(p.Episodes, e)
		}
	}
	return p
}

// stuckAfter 是订阅下载的种子过了多久还没下完、也没整理入库就算失败（这些集重新算缺的，之后的搜索会再找）。
// 在下载器里已经下完的不算（订阅自己让整理入库整理，见 downloaded.go）。
const stuckAfter = 7 * 24 * time.Hour

// refresh 更新订阅下载的种子与订阅的状态：入库了的种子标成完成（洗版时替换旧版本），太久没下完的标成失败；
// 电影入了库、剧集这一季都入了库的订阅标成完成（洗版要达到目标质量）。
func (s *Service) refresh(ctx context.Context) {
	set, err := s.Settings(ctx)
	if err != nil {
		return
	}
	var rows []models.MediaSubscriptionTorrent
	if err = s.cfg.DB.WithContext(ctx).Where("status = ?", models.MediaSubTorrentDownloading).Order("id").Find(&rows).Error; err != nil {
		s.cfg.Logger.Warnf("[订阅] 读取下载中的种子失败: %v", err)
		return
	}
	for i := range rows {
		s.refreshTorrent(ctx, &rows[i], set)
	}
	s.dropVanished(ctx, rows)
	s.watchSlow(ctx, rows)
	var subs []models.MediaSubscription
	if err = s.cfg.DB.WithContext(ctx).Where("status = ?", models.MediaSubActive).Find(&subs).Error; err != nil {
		s.cfg.Logger.Warnf("[订阅] 读取订阅失败: %v", err)
		return
	}
	for i := range subs {
		sub := &subs[i]
		var lg *ledger
		if sub.MediaType == models.MediaKindTV {
			// 追剧台账按 TMDB 现在的集列表重建（每 6 小时不读缓存地问一次），认领下载器里已有的种子
			s.mu.Lock()
			lg, err = s.rebuildLedger(ctx, sub, rebuildOpts{set: set, adopt: true, fresh: true})
			s.mu.Unlock()
			if err != nil {
				s.cfg.Logger.Debugf("[订阅] 重建「%s」的追剧台账失败: %v", sub.Title, err)
				continue
			}
			// 等版本满了设置的天数的集改用别的版本：放开以后再重建一次，这几集回到「缺」，不再提醒，同一拍后面的搜索马上找
			if s.autoUnlock(ctx, sub, lg, set) {
				s.mu.Lock()
				nlg, rerr := s.rebuildLedger(ctx, sub, rebuildOpts{set: set})
				s.mu.Unlock()
				if rerr != nil {
					s.cfg.Logger.Debugf("[订阅] 重建「%s」的追剧台账失败: %v", sub.Title, rerr)
					continue
				}
				lg = nlg
			}
			s.replanAirtime(ctx, sub, lg, set)
			s.remindWaiting(ctx, sub, lg, set)
			s.remindMissing(ctx, sub, lg, set)
		}
		s.checkDone(ctx, sub, set, lg)
	}
	s.doneDue(ctx, set)
	s.pruneRuns(ctx)
}

func (s *Service) setTorrent(ctx context.Context, id uint, status, msg string) {
	if err := s.cfg.DB.WithContext(ctx).Model(&models.MediaSubscriptionTorrent{}).Where("id = ?", id).
		Updates(map[string]any{"status": status, "message": truncate(msg, 1024), "updated_at": s.cfg.Now()}).Error; err != nil {
		s.cfg.Logger.Warnf("[订阅] 更新种子记录失败: %v", err)
	}
}

// historyFor 是这个订阅种子的整理记录：再推过一次的（补当时没下的集）只算那以后的，之前那些集早就入库了，
// 不能因为它们把这一次标成已入库。
func (s *Service) historyFor(ctx context.Context, t *models.MediaSubscriptionTorrent) ([]models.MediaTransferHistory, error) {
	hist, err := s.historyOf(ctx, t.InfoHash)
	if err != nil || t.RepushedAt == nil {
		return hist, err
	}
	at := *t.RepushedAt
	return slices.DeleteFunc(hist, func(h models.MediaTransferHistory) bool { return h.CreatedAt.Before(at) }), nil
}

func (s *Service) historyOf(ctx context.Context, hash string) ([]models.MediaTransferHistory, error) {
	var hist []models.MediaTransferHistory
	if hash == "" {
		return nil, nil
	}
	if err := s.cfg.DB.WithContext(ctx).Where("info_hash = ?", strings.ToLower(hash)).Order("id").Find(&hist).Error; err != nil {
		return nil, fmt.Errorf("读取整理记录失败: %w", err)
	}
	return hist, nil
}

// refreshTorrent 看订阅下载的一个种子整理得怎样：有文件入了库、别的文件也不再自动重试时标成已入库
// （洗版时接着换掉旧版本）；过了 7 天还没下完、也没入库的标成失败。还要重试的：记录里有重试时间，或者整理服务说它排上队了。
// 返回这次是不是由它把种子标成了已入库：后台刷新、整理完成的回调与「重新整理」可能同时看同一个种子，
// 标成已入库是按读到的状态做的条件更新（见 claimTorrent），只有一方成功，洗版替换也只跑一次。
func (s *Service) refreshTorrent(ctx context.Context, t *models.MediaSubscriptionTorrent, set Settings) bool {
	hist, err := s.historyFor(ctx, t)
	if err != nil {
		return false
	}
	sub, err := s.subRow(ctx, t.SubscriptionID)
	if errors.Is(err, ErrNotFound) {
		// 订阅已经删掉了（推送和删除撞上，删除以后才记下这个种子）：记录留着没有用
		s.cfg.DB.WithContext(ctx).Delete(&models.MediaSubscriptionTorrent{}, t.ID)
		return false
	}
	if err != nil {
		return false
	}
	// 洗版的新版本和旧版本整理到同一个文件名时，整理记成「目标已有同名文件」：先删掉旧版本库里的那个文件再重试；
	// 新版本还是没整理成时把旧版本整理回来，库里不缺这个文件
	if sub.Upgrade && s.cfg.Organizer != nil {
		prof := s.profileFor(ctx, &sub, set)
		score := s.versionPoints(ctx, prof, t.Title, t.Subtitle)
		retried := false
		for i := range hist {
			h := &hist[i]
			if h.Status != models.MediaTransferSkipped {
				continue
			}
			freed := s.freeTarget(ctx, &sub, h, t, prof, score)
			if len(freed) == 0 {
				continue
			}
			retried = true
			_, rerr := s.cfg.Organizer.Retry(ctx, h.ID)
			if rerr == nil && s.historyDone(ctx, h.ID) {
				continue
			}
			s.cfg.Logger.Warnf("[订阅] 洗版后重新整理 %s 没有成功（%v），把旧版本整理回来", h.TorrentName, rerr)
			for _, id := range freed {
				if _, berr := s.cfg.Organizer.Retry(ctx, id); berr != nil {
					s.cfg.Logger.Warnf("[订阅] 把旧版本整理回来失败 (记录 %d): %v", id, berr)
				}
			}
		}
		if retried {
			if hist, err = s.historyFor(ctx, t); err != nil {
				return false
			}
		}
	}
	done, notDone, retrying := 0, 0, false
	for _, h := range hist {
		switch {
		case h.Status == models.MediaTransferDone:
			done++
		case h.Status == models.MediaTransferFailed && (h.NextRetryAt != nil || (s.cfg.Organizer != nil && s.cfg.Organizer.Retrying(h.ID))):
			retrying = true
		case h.Status == models.MediaTransferFailed || h.Status == models.MediaTransferSkipped:
			notDone++
		}
	}
	if done > 0 && !retrying {
		msg := "已整理入库"
		if notDone > 0 {
			msg = fmt.Sprintf("已整理入库，%d 个文件没整理成", notDone)
		}
		if !s.claimTorrent(ctx, t.ID, t.Status, models.MediaSubTorrentDone, msg) {
			// 别的路径已经标成了已入库（状态不再是读到的那样）：洗版替换由它做过了
			return false
		}
		if sub.Upgrade {
			s.replaceOlder(ctx, &sub, t, hist, set)
			if t.Complete {
				// 洗版的整季包整理成了：版本锁改成新的版本
				s.relock(ctx, &sub, t)
			}
		}
		return true
	}
	// 7 天从推送（或者手动重新整理）那时算：手动重新整理会把种子改回等整理、记下更新时间。下载器里已经下完的不判：
	// 订阅自己让整理入库整理，说明里写着在等什么（见 watchDownloaded）
	if s.cfg.Now().Sub(laterOf(t.CreatedAt, t.UpdatedAt)) > stuckAfter && t.DownloadedAt == nil {
		what := "7 天仍未整理入库"
		if s.cfg.Downloaders != nil && t.InfoHash != "" && t.DownloaderID != 0 {
			finished, known, missing := s.finishedState(ctx, t)
			if finished {
				return false
			}
			// 这一拍看不出下没下完（下载器读不到、校验中、出错、推送前辅种还没成）：不判失败，等看得出的那一拍。
			// 列表里没有这个种子（包括空列表，下载器刚重启时会这样）：连着 vanishGrace 都看不到才判失败，
			// 期间恢复了的照常处理（第一次看不到的时间和 dropVanished 记在同一处）
			wait := !known && !missing
			if wait {
				s.forgetGone(t.ID) // 看不出来的这一拍不算「看不到」（辅种还在进行、校验中、出错）
			}
			if missing {
				now := s.cfg.Now()
				wait = now.Sub(s.noteGone(t.ID, now)) < vanishGrace
			}
			if wait {
				if t.Message != noteStuckUnknown {
					s.noteDownloaded(ctx, t, noteStuckUnknown)
				}
				return false
			}
			what = "7 天仍未下完"
		}
		msg := what + "，这些集重新算缺的"
		if t.Adopted && strings.HasPrefix(t.SiteName, models.MediaAdoptedSitePrefix) {
			msg = "认领的下载器里的种子" + what + "，这些集重新算缺的"
		}
		s.setTorrent(ctx, t.ID, models.MediaSubTorrentFailed, msg)
	}
	return false
}

// claimTorrent 把种子的状态从 from 改成 to（条件更新）：状态已经不是 from 时不改，返回假。
func (s *Service) claimTorrent(ctx context.Context, id uint, from, to, msg string) bool {
	res := s.cfg.DB.WithContext(ctx).Model(&models.MediaSubscriptionTorrent{}).Where("id = ? AND status = ?", id, from).
		Updates(map[string]any{"status": to, "message": truncate(msg, 1024), "updated_at": s.cfg.Now()})
	if res.Error != nil {
		s.cfg.Logger.Warnf("[订阅] 更新种子记录失败: %v", res.Error)
		return false
	}
	return res.RowsAffected == 1
}

// refreshHash 在整理服务整理完一个种子以后马上刷新订阅里这个种子（见 AfterOrganize）：只看下载中的，
// 由这次标成已入库的种子所属订阅马上重建台账、看完成没有（同「重新整理」以后的 afterOrganize）。总开关关着时不做。
func (s *Service) refreshHash(ctx context.Context, hash string) {
	set, err := s.Settings(ctx)
	if err != nil || !set.Enabled {
		return
	}
	var rows []models.MediaSubscriptionTorrent
	if err = s.cfg.DB.WithContext(ctx).Where("info_hash = ? AND status = ?", strings.ToLower(hash), models.MediaSubTorrentDownloading).
		Order("id").Find(&rows).Error; err != nil {
		s.cfg.Logger.Warnf("[订阅] 读取下载中的种子失败: %v", err)
		return
	}
	if len(rows) == 0 {
		return
	}
	var subIDs []uint
	seen := map[uint]bool{}
	for i := range rows {
		if s.refreshTorrent(ctx, &rows[i], set) && !seen[rows[i].SubscriptionID] {
			seen[rows[i].SubscriptionID] = true
			subIDs = append(subIDs, rows[i].SubscriptionID)
		}
	}
	short := hash
	if len(short) > 8 {
		short = short[:8]
	}
	s.cfg.Logger.Infof("[订阅] 整理入库以后马上刷新了 %d 个种子（%s）", len(rows), short)
	for _, id := range subIDs {
		sub, err := s.subRow(ctx, id)
		if err != nil {
			continue
		}
		s.afterOrganize(ctx, &sub, set)
	}
}

// sameMedia 是和订阅同一个条目（剧集还要同一季）的已整理记录。
func (s *Service) sameMedia(ctx context.Context, sub *models.MediaSubscription) ([]models.MediaTransferHistory, error) {
	db := s.cfg.DB.WithContext(ctx).Where("status = ? AND media_type = ? AND tmdb_id = ?", models.MediaTransferDone, sub.MediaType, sub.TMDBID)
	if sub.MediaType == models.MediaKindTV {
		db = db.Where("season = ?", sub.Season)
	}
	var rows []models.MediaTransferHistory
	if err := db.Order("id").Find(&rows).Error; err != nil {
		return nil, fmt.Errorf("读取整理记录失败: %w", err)
	}
	return rows, nil
}

// version 是这个条目现在库里的一个文件，带上打分用的标题：订阅下载的用站点上的标题与副标题，
// 别的用种子名（没有时用源文件名）。
type version struct {
	row             models.MediaTransferHistory
	title, subtitle string
}

// libraryVersions 是库里这个条目（剧集是这一季）已整理的文件，不管是不是订阅下载的。
func (s *Service) libraryVersions(ctx context.Context, sub *models.MediaSubscription) ([]version, error) {
	rows, err := s.sameMedia(ctx, sub)
	if err != nil {
		return nil, err
	}
	linked, err := s.torrents(ctx, sub.ID)
	if err != nil {
		return nil, err
	}
	byHash := map[string]models.MediaSubscriptionTorrent{}
	for _, t := range linked {
		if t.InfoHash != "" {
			byHash[strings.ToLower(t.InfoHash)] = t
		}
	}
	out := make([]version, 0, len(rows))
	for _, r := range rows {
		v := version{row: r, title: r.TorrentName}
		if t, ok := byHash[strings.ToLower(r.InfoHash)]; ok {
			v.title, v.subtitle = t.Title, t.Subtitle
		} else if v.title == "" {
			v.title = filepath.Base(r.SourcePath)
		}
		out = append(out, v)
	}
	return out, nil
}

// versionPoints 按现在的档案重算一个已有版本的分数（档案改过以后，推送时记下的分数没法比）。不看硬条件。
func (s *Service) versionPoints(ctx context.Context, p Profile, title, subtitle string) int {
	return p.points(s.parse(ctx, title, subtitle))
}

// baseline 是现在的版本按当前档案的最高分：下载中与已入库的订阅种子，加上库里这个条目已整理的文件。
// 失败、已替换的不算。第二个返回值报告有没有现在的版本。
func (s *Service) baseline(ctx context.Context, p Profile, linked []models.MediaSubscriptionTorrent, vers []version) (int, bool) {
	best, has := 0, false
	for _, t := range linked {
		if t.Status == models.MediaSubTorrentDownloading || t.Status == models.MediaSubTorrentDone {
			best, has = max(best, s.versionPoints(ctx, p, t.Title, t.Subtitle)), true
		}
	}
	for _, v := range vers {
		best, has = max(best, s.versionPoints(ctx, p, v.title, v.subtitle)), true
	}
	return best, has
}

// freeTarget 在洗版的新版本整理时撞上旧版本的同名文件时，删掉旧版本库里的那个文件，返回删掉的记录（新版本没整理成时
// 调用方把它们整理回来）。先删后整理，所以只删分数比新版本低的：同分的留着（同一个文件名，库里本来就只有一份）。
func (s *Service) freeTarget(ctx context.Context, sub *models.MediaSubscription, skipped *models.MediaTransferHistory, t *models.MediaSubscriptionTorrent, prof Profile, score int) []uint {
	if skipped.TargetPath == "" {
		return nil
	}
	vers, err := s.libraryVersions(ctx, sub)
	if err != nil {
		return nil
	}
	var freed []uint
	for _, v := range vers {
		o := v.row
		if o.TargetPath != skipped.TargetPath || strings.EqualFold(o.InfoHash, t.InfoHash) || s.versionPoints(ctx, prof, v.title, v.subtitle) >= score {
			continue
		}
		if _, err := s.cfg.Organizer.Retire(ctx, o.ID, "洗版：换成了 "+t.Title); err != nil {
			// 导入的已有文件不删：新版本照旧整理不了（目标被它占着），记录里写明了
			if !errors.Is(err, organize.ErrExistingKept) {
				s.cfg.Logger.Warnf("[订阅] 洗版时删除旧版本失败 (%s): %v", o.TargetPath, err)
			}
			continue
		}
		freed = append(freed, o.ID)
	}
	return freed
}

// historyDone 报告一条整理记录现在是不是已整理。
func (s *Service) historyDone(ctx context.Context, id uint) bool {
	var row models.MediaTransferHistory
	if err := s.cfg.DB.WithContext(ctx).Select("status").Where("id = ?", id).Limit(1).Find(&row).Error; err != nil {
		return false
	}
	return row.Status == models.MediaTransferDone
}

// replaceOlder 在洗版的新版本入库以后换掉旧版本：库里被新版本盖住、按现在的档案分数不比新版本高的文件
// （同分的也换，库里不留两份），按整理历史的删除规则删掉（不管是不是订阅下载的）；比新版本好的留着。
// 订阅下载的旧种子在库里的文件都换掉以后标成已替换，
// 按设置继续做种或删除。剧集只算新种子真正整理进库的集：整季包有几集没整理成，那几集的旧版本留着；
// 旧文件是几集的合集时，这几集新版本都有才换。
func (s *Service) replaceOlder(ctx context.Context, sub *models.MediaSubscription, t *models.MediaSubscriptionTorrent, hist []models.MediaTransferHistory, set Settings) {
	prof := s.profileFor(ctx, sub, set)
	score := s.versionPoints(ctx, prof, t.Title, t.Subtitle)
	got := map[int]bool{}
	for _, h := range hist {
		// 只算这一季的：跨季接着编号的种子里可能有前面那一季自己的集，整理进的是那一季
		if h.Status == models.MediaTransferDone && (sub.MediaType != models.MediaKindTV || h.Season == sub.Season) {
			for n := h.Episode; n > 0 && n <= max(h.EpisodeEnd, h.Episode); n++ {
				got[n] = true
			}
		}
	}
	covered := func(start, end int) bool {
		if sub.MediaType == models.MediaKindMovie {
			return true
		}
		if start <= 0 {
			return false
		}
		for n := start; n <= max(end, start); n++ {
			if !got[n] {
				return false
			}
		}
		return true
	}
	if s.cfg.Organizer != nil {
		vers, err := s.libraryVersions(ctx, sub)
		if err != nil {
			s.cfg.Logger.Warnf("[订阅] 洗版时读取库里的版本失败: %v", err)
			return
		}
		for _, v := range vers {
			o := v.row
			if strings.EqualFold(o.InfoHash, t.InfoHash) || !covered(o.Episode, o.EpisodeEnd) || s.versionPoints(ctx, prof, v.title, v.subtitle) > score {
				continue
			}
			if _, err := s.cfg.Organizer.Retire(ctx, o.ID, "洗版：换成了 "+t.Title); err != nil && !errors.Is(err, organize.ErrExistingKept) {
				s.cfg.Logger.Warnf("[订阅] 洗版时删除旧版本失败 (%s): %v", o.TargetPath, err)
			}
		}
	}
	prev, err := s.torrents(ctx, sub.ID, models.MediaSubTorrentDone)
	if err != nil {
		return
	}
	for _, p := range prev {
		if p.ID == t.ID || s.versionPoints(ctx, prof, p.Title, p.Subtitle) > score {
			continue
		}
		// 旧种子还有文件在库里（新版本没有那几集，或者删除没成功）时不算换下来，种子也不动
		var left int64
		if err := s.cfg.DB.WithContext(ctx).Model(&models.MediaTransferHistory{}).
			Where("info_hash = ? AND status = ?", strings.ToLower(p.InfoHash), models.MediaTransferDone).Count(&left).Error; err != nil || left > 0 {
			continue
		}
		msg := "洗版：换成了 " + t.Title
		if set.UpgradeOld == models.MediaUpgradeDelete {
			msg += "；" + s.deleteOld(ctx, &p)
		}
		s.setTorrent(ctx, p.ID, models.MediaSubTorrentReplaced, msg)
	}
}

// deleteOld 按设置删掉洗版换下来的旧种子（连数据）。拿不准时不删：下载器里原来就有的（不是订阅加进去的）、
// 推送时知道有 H&R 要求的、种子记录里写着有 H&R 的、读不到或找不到种子记录的都留着。同一台下载器里还有别的种子用着
// 这份数据时（辅种与原种子；推送前辅种加进来的订阅种子就是这样，#933）只删种子、数据留着，读不到下载器里的种子时不删。
// 返回结果说明。
func (s *Service) deleteOld(ctx context.Context, p *models.MediaSubscriptionTorrent) string {
	if p.Adopted {
		return "旧种子不是订阅加进下载器的，留着"
	}
	if p.HasHR {
		return "旧种子有 H&R 要求，留着做种"
	}
	var info models.TorrentInfo
	if err := s.cfg.DB.WithContext(ctx).Where("site_name = ? AND torrent_id = ?", p.SiteName, p.TorrentID).Limit(1).Find(&info).Error; err != nil {
		return "旧种子没有删（读不到种子记录）"
	}
	if info.ID == 0 {
		return "旧种子没有删（找不到种子记录，不知道有没有 H&R 要求）"
	}
	if info.HRUnverified {
		return "旧种子的 H&R 标记待核实，留着做种"
	}
	if info.HasHR {
		return "旧种子有 H&R 要求，留着做种"
	}
	if s.cfg.Downloaders == nil || p.InfoHash == "" {
		return "旧种子没有删（找不到下载器）"
	}
	dl, _, err := s.cfg.Downloaders.Get(ctx, p.DownloaderID)
	if err != nil {
		return "旧种子没有删（下载器连不上）"
	}
	all, err := dl.GetAllTorrents()
	if err != nil || len(all) == 0 {
		return "旧种子没有删（读不到下载器里的种子，没法确认是不是和别的种子共用数据）"
	}
	var cur *downloader.Torrent
	for i := range all {
		if strings.EqualFold(all[i].InfoHash, p.InfoHash) {
			cur = &all[i]
			break
		}
	}
	if cur == nil {
		return "旧种子已经不在下载器里了"
	}
	if shared, unsure := downloader.NewDataSharing(all, downloader.FilesOf(dl)).Check(*cur); len(shared)+len(unsure) > 0 {
		if err := dl.RemoveTorrent(cur.ID, false); err != nil && !errors.Is(err, downloader.ErrTorrentNotFound) {
			return fmt.Sprintf("删除旧种子失败：%v", err)
		}
		etc := func(n int) string {
			if n > 1 {
				return "等"
			}
			return ""
		}
		if len(shared) == 0 {
			// 读不到文件列表（qBittorrent 不建子文件夹的多文件种子要比对文件）：没法确认，按共用算
			return fmt.Sprintf("读不到文件列表，没法确认旧种子是不是和下载器里的 %d 个种子（「%s」%s）共用数据：只删了种子，数据留着",
				len(unsure), unsure[0].Name, etc(len(unsure)))
		}
		return fmt.Sprintf("旧种子和下载器里的 %d 个种子（「%s」%s）共用数据：只删了种子，数据留着", len(shared), shared[0].Name, etc(len(shared)))
	}
	if err := dl.RemoveTorrent(cur.ID, true); err != nil && !errors.Is(err, downloader.ErrTorrentNotFound) {
		return fmt.Sprintf("删除旧种子失败：%v", err)
	}
	return "旧种子连数据删掉了"
}

// episodeFloor 是必需集里每一集现在的版本里最差的那一集的分数（一集有几个版本时按最好的算）：
// 整季包要比它高，也就是至少有一集会变好；比新版本好的集入库以后也留着，不会变差。
func (s *Service) episodeFloor(ctx context.Context, p Profile, vers []version, required []int) int {
	best := map[int]int{}
	for _, v := range vers {
		pts := s.versionPoints(ctx, p, v.title, v.subtitle)
		for n := v.row.Episode; n > 0 && n <= max(v.row.EpisodeEnd, v.row.Episode); n++ {
			best[n] = max(best[n], pts)
		}
	}
	floor := -1
	for _, n := range required {
		if floor < 0 || best[n] < floor {
			floor = best[n]
		}
	}
	return max(floor, 0)
}

// targetReached 报告库里的版本是不是达到了洗版的目标：电影是有一个文件达到，剧集是必需集的每一集都有达到的文件。
func (s *Service) targetReached(ctx context.Context, sub *models.MediaSubscription, prof Profile, required []int) (bool, error) {
	vers, err := s.libraryVersions(ctx, sub)
	if err != nil {
		return false, err
	}
	ok := map[int]bool{}
	for _, v := range vers {
		if !prof.TargetReached(s.parse(ctx, v.title, v.subtitle)) {
			continue
		}
		if sub.MediaType == models.MediaKindMovie {
			return true, nil
		}
		for n := v.row.Episode; n > 0 && n <= max(v.row.EpisodeEnd, v.row.Episode); n++ {
			ok[n] = true
		}
	}
	if sub.MediaType == models.MediaKindMovie || len(required) == 0 {
		return false, nil
	}
	for _, n := range required {
		if !ok[n] {
			return false, nil
		}
	}
	return true, nil
}

// checkDone 看订阅是不是完成了：电影入了库；剧集是必需集都播出了、都入了库，而且 TMDB 已经列出了全部的集
// （开着洗版时还要库里的版本达到目标）。lg 是剧集刚重建的台账。
func (s *Service) checkDone(ctx context.Context, sub *models.MediaSubscription, set Settings, lg *ledger) {
	done := false
	if sub.MediaType == models.MediaKindMovie {
		in, err := s.movieInLibrary(ctx, sub)
		if err != nil {
			return
		}
		if !in && s.cfg.Library != nil && !sub.Upgrade {
			in, _ = s.cfg.Library.InLibrary(ctx, sub.MediaType, sub.TMDBID, sub.IMDbID, sub.Title)
		}
		done = in
	} else {
		if lg == nil {
			return
		}
		done = lg.requiredAired()
		for _, n := range lg.required {
			if r := lg.row(n); r == nil || r.State != models.MediaEpisodeLibrary {
				done = false
				break
			}
		}
	}
	if !done {
		return
	}
	msg := "已经入库"
	if sub.MediaType == models.MediaKindTV {
		msg = "这一季都入库了"
	}
	if sub.Upgrade {
		// 洗版要等库里的版本达到目标
		var required []int
		if lg != nil {
			required = lg.required
		}
		reached, err := s.targetReached(ctx, sub, s.profileFor(ctx, sub, set), required)
		if err != nil || !reached {
			return
		}
		msg += "，达到了洗版的目标"
	}
	now := s.cfg.Now()
	if err := s.cfg.DB.WithContext(ctx).Model(&models.MediaSubscription{}).Where("id = ? AND status = ?", sub.ID, models.MediaSubActive).
		Updates(map[string]any{"status": models.MediaSubDone, "message": msg, "completed_at": now, "updated_at": now}).Error; err != nil {
		s.cfg.Logger.Warnf("[订阅] 更新订阅状态失败: %v", err)
	}
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	for n > 0 && s[n]&0xC0 == 0x80 {
		n--
	}
	return s[:n]
}

func laterOf(a, b time.Time) time.Time {
	if b.After(a) {
		return b
	}
	return a
}
