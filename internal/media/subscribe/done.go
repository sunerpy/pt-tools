package subscribe

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/sunerpy/pt-tools/internal/media/cachectl"
	"github.com/sunerpy/pt-tools/internal/media/tmdb"
	"github.com/sunerpy/pt-tools/models"
)

// 完成以后的观察：剧集完成以后 TMDB 还可能加集（加更、特别篇编进了这一季），也可能出了下一季。

const (
	// doneCheckEvery 是跟下一季及非按播出时间追剧的复查间隔。
	doneCheckEvery = 24 * time.Hour
	// reopenWithin 是完成以后多久内有了新的已播的集就重新打开
	reopenWithin = 30 * 24 * time.Hour
	// nextSeasonWithin 是完成以后多久内等下一季（之后不再看）
	nextSeasonWithin = 365 * 24 * time.Hour
)

// doneChecks 分开记录本季与下一季的复查时间。服务重启后第一次检查立即进行。
type doneChecks struct {
	last, nextSeason   time.Time
	nextAir, completed time.Time
	airAt              string
}

// nextDoneCheck 按当地播出时间检查本季，播后半小时、一小时再看两次，兜底间隔不超过季缓存刷新周期。
// 本季还没列出的集不知道哪天播、当天第几集，只额外查一次最早的预测窗口。
func nextDoneCheck(sub *models.MediaSubscription, now time.Time, fc releaseForecast) time.Time {
	next := now.Add(seasonRefresh)
	offsets := []time.Duration{0, 30 * time.Minute, time.Hour}
	var first time.Duration
	found := false
	for _, w := range fc {
		if !found || w.From < first {
			first, found = w.From, true
		}
	}
	if found {
		offsets = append(offsets, first)
	}
	for _, offset := range offsets {
		// 用偏移前的当地日期找播出点，23:45 的半小时补查在次日 00:15。
		at, _ := airTime(sub, now.Add(-offset).In(time.Local).Format(time.DateOnly))
		if !at.Add(offset).After(now) {
			at = at.AddDate(0, 0, 1)
		}
		if when := at.Add(offset); when.Before(next) {
			next = when
		}
	}
	return next
}

// timedReview 对已完成且自动跟随集数的追剧，在播出点复查 TMDB。
func timedReview(sub *models.MediaSubscription) bool {
	return sub.ScheduleKind == models.MediaScheduleAirtime && !sub.TotalEpisodesManual
}

// claimDoneChecks 先算到期项，再占用本次检查。读历史样本和请求 TMDB 均不持有 doneMu。
func (s *Service) claimDoneChecks(ctx context.Context, sub *models.MediaSubscription, now time.Time) (episodes, follow bool, fc releaseForecast) {
	s.doneMu.Lock()
	prev := s.doneAt[sub.ID]
	s.doneMu.Unlock()
	next := prev
	if now.Sub(*sub.CompletedAt) <= reopenWithin {
		episodes = now.Sub(prev.last) >= doneCheckEvery
		if timedReview(sub) {
			episodes = !now.Before(prev.nextAir) || !sub.CompletedAt.Equal(prev.completed) || prev.airAt != sub.ScheduleAt
			if episodes {
				fc = s.forecastFor(ctx, sub)
				next.nextAir = nextDoneCheck(sub, now, fc)
				next.completed, next.airAt = *sub.CompletedAt, sub.ScheduleAt
			}
		}
	}
	follow = sub.FollowNextSeason && sub.NextSeasonID == 0 && !now.Before(prev.nextSeason)
	if !episodes && !follow {
		return false, false, nil
	}
	if episodes {
		next.last = now
	}
	if follow {
		next.nextSeason = now.Add(doneCheckEvery)
	}
	s.doneMu.Lock()
	defer s.doneMu.Unlock()
	if s.doneAt[sub.ID] != prev || ctx.Err() != nil {
		return false, false, nil
	}
	s.doneAt[sub.ID] = next
	return episodes, follow, fc
}

// doneDue 完成后 30 天内检查本季，定时方式和手动集数限制仍然生效。
// 「跟下一季」一年内每天检查一次，不随本季的补查加频。
func (s *Service) doneDue(ctx context.Context, set Settings) {
	now := s.cfg.Now()
	var subs []models.MediaSubscription
	if err := s.cfg.DB.WithContext(ctx).Where("status = ? AND media_type = ? AND completed_at IS NOT NULL AND completed_at > ?",
		models.MediaSubDone, models.MediaKindTV, now.Add(-nextSeasonWithin)).Order("id").Find(&subs).Error; err != nil {
		s.cfg.Logger.Warnf("[订阅] 读取完成的追剧失败: %v", err)
		return
	}
	for i := range subs {
		if ctx.Err() != nil {
			return
		}
		sub := &subs[i]
		episodes, follow, fc := s.claimDoneChecks(ctx, sub, now)
		if episodes && s.reopenIfNew(ctx, sub, set, fc) {
			continue
		}
		if follow {
			s.followNextSeason(ctx, sub)
		}
	}
}

// doneMissing 已完成追剧要接着找的集。今天的集等到播出或预测窗口。
// TMDB 补了集却没写日期的只恢复搜索，不写假日期；是否能推仍由 addReleasedEarly 核对真实候选。
func doneMissing(sub *models.MediaSubscription, lg *ledger, now time.Time) []int {
	if sub.ScheduleKind != models.MediaScheduleAirtime {
		return lg.missing
	}
	var missing []int
	future := false
	for _, n := range lg.required {
		r := lg.row(n)
		if r == nil || r.State == models.MediaEpisodeLibrary || r.State == models.MediaEpisodeDownloading || r.State == models.MediaEpisodeSkipped {
			continue
		}
		if r.AirDate == "" {
			// 前面还有明确未播的集时，不因后面的无日期占位集提前重开。
			if !future && !sub.TotalEpisodesManual && lg.season.Episode(n) != nil {
				missing = append(missing, n)
			}
			continue
		}
		at, ok := airTime(sub, r.AirDate)
		if !ok || r.State == models.MediaEpisodeUpcoming || (now.Before(at) &&
			!slices.ContainsFunc(lg.forecastWindows(n), func(w releaseWindow) bool { return !now.Before(at.Add(w.From)) })) {
			future = true
			continue
		}
		missing = append(missing, n)
	}
	return missing
}

func (s *Service) reopenIfNew(ctx context.Context, sub *models.MediaSubscription, set Settings, fc releaseForecast) bool {
	s.mu.Lock()
	if timedReview(sub) {
		// 播前刚刷新过也要取最新的集数。同一分钟刚完成时复用活跃追剧已经取到的新数据。
		s.seasonMu.Lock()
		if s.seasonAt[sub.ID].Before(s.cfg.Now().Truncate(time.Minute)) {
			delete(s.seasonAt, sub.ID)
		}
		s.seasonMu.Unlock()
	}
	lg, err := s.rebuildLedger(ctx, sub, rebuildOpts{set: set, fresh: true})
	s.mu.Unlock()
	if err != nil {
		return false
	}
	now := s.cfg.Now()
	lg.forecast = fc
	missing := doneMissing(sub, lg, now)
	if len(missing) == 0 {
		return false
	}
	msg := fmt.Sprintf("完成以后 TMDB 上有了新的集（%s），接着追", episodeList(missing))
	// 复查 TMDB 期间可能已编辑定时、指定集数，或再次完成。旧快照不能重新打开这些追剧。
	res := s.cfg.DB.WithContext(ctx).Model(&models.MediaSubscription{}).
		Where("id = ? AND status = ? AND julianday(completed_at) = julianday(?)", sub.ID, models.MediaSubDone, sub.CompletedAt).
		Where("schedule_kind = ? AND schedule_at = ?", sub.ScheduleKind, sub.ScheduleAt).
		Where("total_episodes_manual = ? AND total_episodes = ?", sub.TotalEpisodesManual, sub.TotalEpisodes).
		Updates(map[string]any{"status": models.MediaSubActive, "completed_at": nil, "next_search_at": now, "message": msg, "updated_at": now})
	if res.Error != nil {
		s.cfg.Logger.Warnf("[订阅] 恢复追剧「%s」失败: %v", sub.Title, res.Error)
		return false
	}
	if res.RowsAffected == 0 {
		return false
	}
	rctx, run := s.startRun(ctx, sub, models.MediaRunSchedule)
	step(rctx, stepInfo, "%s", msg)
	s.finishRun(rctx, sub, run, msg, false)
	return true
}

// followNextSeason 给完成的追剧的下一季建追剧：TMDB 上下一季存在、至少一集有播出日期时才建（继承档案、站点、下载器、分类、标签、
// 保存目录、定时、版本锁（锁住的版本清空）、媒体库、剧集组与「跟下一季」，从第 1 集开始）。下一季已经有订阅时记下它的编号，不重复建。
func (s *Service) followNextSeason(ctx context.Context, sub *models.MediaSubscription) {
	c, err := s.cfg.Recognizer.TMDB(ctx)
	if err != nil {
		return
	}
	next := sub.Season + 1
	season, err := c.Season(cachectl.Bypass(ctx), sub.TMDBID, next)
	if err != nil || !slices.ContainsFunc(season.Episodes, func(e tmdb.Episode) bool { return e.AirDate != "" }) {
		return
	}
	var existing models.MediaSubscription
	if err := s.cfg.DB.WithContext(ctx).Select("id").Where("media_type = ? AND tmdb_id = ? AND season = ?", models.MediaKindTV, sub.TMDBID, next).
		Limit(1).Find(&existing).Error; err != nil {
		return
	}
	id := existing.ID
	if id == 0 {
		sc := scheduleOf(sub)
		lock, follow, start, lib, group := sub.LockVersion, true, 1, sub.LibraryID, sub.EpisodeGroupID
		row, err := s.CreateSubscription(ctx, SubscriptionInput{
			MediaType: models.MediaKindTV, TMDBID: sub.TMDBID, Season: next, ProfileID: sub.ProfileID, Sites: decodeList(sub.Sites),
			DownloaderID: sub.DownloaderID, Category: sub.Category, Tags: sub.Tags, SavePath: sub.SavePath, Upgrade: sub.Upgrade,
			Schedule: &sc, LockVersion: &lock, FollowNextSeason: &follow, StartEpisode: &start, LibraryID: &lib, EpisodeGroupID: &group,
		}, sub.Source)
		switch {
		case err == nil:
			id = row.ID
		case errors.Is(err, ErrInvalid):
			// 撞上了同时建的：用已有的那条
			if s.cfg.DB.WithContext(ctx).Select("id").Where("media_type = ? AND tmdb_id = ? AND season = ?", models.MediaKindTV, sub.TMDBID, next).
				Limit(1).Find(&existing).Error == nil {
				id = existing.ID
			}
		default:
			s.cfg.Logger.Warnf("[订阅] 给「%s」建第 %d 季的追剧失败: %v", sub.Title, next, err)
		}
	}
	if id == 0 {
		return
	}
	if err := s.cfg.DB.WithContext(ctx).Model(&models.MediaSubscription{}).Where("id = ? AND next_season_id = 0", sub.ID).
		Update("next_season_id", id).Error; err != nil {
		s.cfg.Logger.Warnf("[订阅] 记下下一季的追剧失败: %v", err)
		return
	}
	rctx, run := s.startRun(ctx, sub, models.MediaRunSchedule)
	msg := fmt.Sprintf("第 %d 季有了播出日期，建了它的追剧", next)
	step(rctx, stepInfo, "%s", msg)
	s.finishRun(rctx, sub, run, msg, false)
}
