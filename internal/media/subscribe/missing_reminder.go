package subscribe

import (
	"context"
	"crypto/sha256"
	"fmt"
	"strings"
	"time"

	"gorm.io/gorm"

	"github.com/sunerpy/pt-tools/internal/notify"
	"github.com/sunerpy/pt-tools/models"
)

const (
	missingAfter = 14 * 24 * time.Hour
	missingRetry = time.Hour
)

// trackMissing 只从第一次确认已经播出且确实缺这一集时开始算。老剧、新订阅和升级前的台账都不追溯。
// 有些只读入口重建空台账时不带设置，不能因此中断计时。暂停和关闭总开关在保存时清零。
func trackMissing(row *models.MediaSubscriptionEpisode, sub *models.MediaSubscription, enabled bool, now time.Time) {
	at, ok := airTime(sub, row.AirDate)
	if !isFollow(sub) || sub.Status != models.MediaSubActive || row.State != models.MediaEpisodeMissing ||
		row.ManualSkip || !ok || at.After(now) {
		row.MissingSince, row.MissingNotifiedAt = nil, nil
		return
	}
	if enabled && (row.MissingSince == nil || row.MissingSince.Before(at)) {
		row.MissingSince, row.MissingNotifiedAt = &now, nil
	}
}

func resetMissing(tx *gorm.DB, subID uint) error {
	q := tx.Model(&models.MediaSubscriptionEpisode{}).Where("missing_since IS NOT NULL")
	if subID != 0 {
		q = q.Where("subscription_id = ?", subID)
	}
	return q.UpdateColumns(map[string]any{"missing_since": nil, "missing_notified_at": nil}).Error
}

// saveStatus 在同一笔事务里暂停订阅并结束缺集计时。普通入口和 Servarr 共用。
func (s *Service) saveStatus(ctx context.Context, id uint, changes map[string]any) error {
	return s.cfg.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Model(&models.MediaSubscription{}).Where("id = ?", id).Updates(changes).Error; err != nil {
			return err
		}
		if changes["status"] == models.MediaSubPaused {
			return resetMissing(tx, id)
		}
		return nil
	})
}

func missingDue(row models.MediaSubscriptionEpisode, now time.Time) bool {
	return row.State == models.MediaEpisodeMissing && !row.ManualSkip && row.MissingNotifiedAt == nil &&
		row.MissingSince != nil && now.Sub(*row.MissingSince) >= missingAfter
}

// remindMissing 同一轮到期的集按订阅合成一条。通知入队以后交给现有的监控通知投递器处理静默和重试。
func (s *Service) remindMissing(ctx context.Context, sub *models.MediaSubscription, lg *ledger, set Settings) {
	if lg == nil || lg.listErr != "" || !isFollow(sub) || sub.Status != models.MediaSubActive ||
		!set.Enabled || len(set.NotifyChannels) == 0 || s.cfg.Notify == nil {
		return
	}
	now := s.cfg.Now()
	for _, row := range lg.rows {
		if missingDue(row, now) {
			s.sendMissing(ctx, sub.ID, now)
			return
		}
	}
}

func (s *Service) sendMissing(ctx context.Context, subID uint, now time.Time) {
	// 到期才查库。等待期间别的入口可能已推送、暂停或删除了订阅，或已经发过这批提醒。
	s.missingMu.Lock()
	defer s.missingMu.Unlock()
	if now.Before(s.missingRetry[subID]) {
		return
	}
	delete(s.missingRetry, subID)
	sub, err := s.subRow(ctx, subID)
	if err != nil || !isFollow(&sub) || sub.Status != models.MediaSubActive {
		return
	}
	set, err := s.Settings(ctx)
	if err != nil || !set.Enabled || len(set.NotifyChannels) == 0 {
		return
	}
	db := s.cfg.DB.WithContext(ctx)
	var rows []models.MediaSubscriptionEpisode
	if err = db.Where("subscription_id = ? AND state = ? AND missing_since IS NOT NULL AND missing_notified_at IS NULL",
		subID, models.MediaEpisodeMissing).Order("episode").Find(&rows).Error; err != nil {
		s.cfg.Logger.Warnf("[订阅] 读取缺集提醒失败: %v", err)
		return
	}
	var due []int
	var ids []uint
	var latest time.Time
	// 同一批缺集有相同的事件键。补齐后再次缺失时，新的开始时间会产生新键。
	key := sha256.New()
	for _, row := range rows {
		if !missingDue(row, now) || row.Episode < sub.StartEpisode {
			continue
		}
		if at, ok := airTime(&sub, row.AirDate); !ok || row.MissingSince.Before(at) {
			continue
		}
		due = append(due, row.Episode)
		ids = append(ids, row.ID)
		latest = laterOf(latest, *row.MissingSince)
		fmt.Fprintf(key, "%d/%d;", row.Episode, row.MissingSince.UnixNano())
	}
	if len(due) == 0 {
		return
	}
	title, episodes := subTitle(&sub), episodeList(due)
	sites := strings.Join(decodeList(sub.Sites), "、")
	if sites == "" {
		sites = "不限"
	}
	days := int(now.Sub(latest) / (24 * time.Hour))
	n := Notice{
		Channels: set.NotifyChannels, Kind: NoticeFollowMissing, Subject: fmt.Sprintf("sub-%d", sub.ID),
		EventKey: fmt.Sprintf("followshow-missing-%d-%x", sub.ID, key.Sum(nil)), Title: "追剧缺集提醒：" + title,
		Body: fmt.Sprintf("%s 已播出，连续缺少至少 %d 天。\n订阅限定站点：%s。请检查站点选择、质量档案和关键词筛选。", episodes, days, sites),
	}
	n.Event = notify.NewEvent(notify.EventFollowMissing, now, map[string]any{
		"subscription": title, "subscription_id": int64(sub.ID), "season": sub.Season, "episodes": episodes, "days": days, "sites": sites,
	})
	// 重试时到期的集可能变了，不能只靠汇总的事件键去重。所有通道和这批集同时提交，
	// 任一通道入队失败或等待期间有集已经补齐，都回滚本次入队。实际投递由后台处理。
	err = db.Transaction(func(tx *gorm.DB) error {
		n.EnqueueTx = tx
		if enqueueErr := s.cfg.Notify(ctx, n); enqueueErr != nil {
			return enqueueErr
		}
		res := tx.Model(&models.MediaSubscriptionEpisode{}).
			Where("id IN ? AND subscription_id = ? AND state = ? AND manual_skip = ?", ids, sub.ID, models.MediaEpisodeMissing, false).
			Where("missing_notified_at IS NULL AND julianday(missing_since) <= julianday(?)", now.Add(-missingAfter)).
			UpdateColumn("missing_notified_at", now)
		if res.Error != nil {
			return fmt.Errorf("标记缺集提醒失败: %w", res.Error)
		}
		if res.RowsAffected != int64(len(ids)) {
			return fmt.Errorf("缺集提醒到期的集已变化")
		}
		return nil
	})
	if err != nil {
		if s.missingRetry == nil {
			s.missingRetry = map[uint]time.Time{}
		}
		s.missingRetry[subID] = now.Add(missingRetry)
		s.cfg.Logger.Warnf("[订阅] 缺集提醒未完成，%s 后再试: %v", missingRetry, err)
	}
}
