package subscribe

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/sunerpy/pt-tools/models"
)

const missingKind = "followshow_missing"

func missingEnv(t *testing.T) (*env, *models.MediaSubscription) {
	t.Helper()
	e := newEnv(t)
	e.setNow(time.Date(2026, 10, 8, 19, 0, 0, 0, time.Local))
	e.enable(func(s *Settings) { s.NotifyChannels = []uint{1, 3} })
	sub := e.follow(func(in *SubscriptionInput) {
		in.Sites = []string{"springsunday"}
		in.LockVersion = off()
	})
	return e, sub
}

func TestFollowMissingReminder(t *testing.T) {
	e, sub := missingEnv(t)
	e.svc.refresh(e.ctx)
	e.advance(14*24*time.Hour - time.Second)
	e.svc.refresh(e.ctx)
	assert.Empty(t, e.noticesOf(missingKind))
	e.advance(time.Second)
	e.svc.refresh(e.ctx)
	items := e.noticesOf(missingKind)
	require.Len(t, items, 1)
	n := items[0]
	require.NotNil(t, n.Event)
	assert.Equal(t, []uint{1, 3}, n.Channels)
	assert.Contains(t, n.Body, "springsunday")
	assert.Contains(t, n.Body, "筛选")
	assert.Contains(t, n.Title, sub.Title)
	assert.Equal(t, "media.followshow.missing", n.Event.Type)
	assert.Equal(t, subTitle(sub), n.Event.Fields["subscription"])
	assert.Equal(t, int64(sub.ID), n.Event.Fields["subscription_id"])
	assert.Equal(t, int64(4), n.Event.Fields["season"])
	assert.Equal(t, "E01、E02", n.Event.Fields["episodes"], "E03 和 E04 首次检查时还没到播出时刻")
	assert.Equal(t, int64(14), n.Event.Fields["days"])
	assert.Equal(t, "springsunday", n.Event.Fields["sites"])
	assert.Equal(t, sub.Sites, e.subRow(sub.ID).Sites, "提醒不修改选站")
	e.svc = New(e.svc.cfg)
	e.svc.refresh(e.ctx)
	require.Len(t, e.noticesOf(missingKind), 1, "重启后不重复")
	e.advance(14 * 24 * time.Hour)
	e.svc.refresh(e.ctx)
	items = e.noticesOf(missingKind)
	require.Len(t, items, 2)
	assert.Equal(t, "E03、E04、E05", items[1].Event.Fields["episodes"], "没有日期的 E06 不计")
	assert.NotEqual(t, n.EventKey, items[1].EventKey)
}

func TestFollowMissingReminderRestarts(t *testing.T) {
	for _, action := range []string{"pause", "disable", "servarr", "library", "waiting"} {
		t.Run(action, func(t *testing.T) {
			e, sub := missingEnv(t)
			e.setNow(time.Date(2028, 1, 8, 20, 0, 0, 0, time.Local))
			e.svc.refresh(e.ctx)
			assert.Empty(t, e.noticesOf(missingKind), "初次观察已播很久的集不提醒")
			e.advance(13 * 24 * time.Hour)
			switch action {
			case "pause":
				_, err := e.svc.SetStatus(e.ctx, sub.ID, models.MediaSubPaused)
				require.NoError(t, err)
			case "disable":
				_, err := e.svc.SaveSettings(e.ctx, Settings{})
				require.NoError(t, err)
			case "servarr":
				_, err := e.svc.SetMonitored(e.ctx, sub.ID, false, false)
				require.NoError(t, err)
			case "library":
				e.organized("h", models.MediaKindTV, sub.TMDBID, 4, 1, "/lib/nh/E01.mkv")
			case "waiting":
				require.NoError(t, e.db.Model(sub).Updates(map[string]any{
					"lock_version": true, "lock_group": "HHWEB", "lock_resolution": "2160p",
				}).Error)
			}
			e.svc.refresh(e.ctx)
			e.advance(2 * 24 * time.Hour)
			e.svc.refresh(e.ctx)
			if action == "library" {
				items := e.noticesOf(missingKind)
				require.Len(t, items, 1)
				assert.Equal(t, "E02、E03、E04、E05", items[0].Event.Fields["episodes"])
				return
			}
			assert.Empty(t, e.noticesOf(missingKind))
			switch action {
			case "pause", "servarr":
				_, err := e.svc.SetStatus(e.ctx, sub.ID, models.MediaSubActive)
				require.NoError(t, err)
			case "disable":
				e.enable(func(s *Settings) { s.NotifyChannels = []uint{1} })
			case "waiting":
				require.NoError(t, e.db.Model(sub).Update("lock_version", false).Error)
			}
			e.svc.refresh(e.ctx)
			assert.Empty(t, e.noticesOf(missingKind), "中断后重新计时")
			e.advance(14 * 24 * time.Hour)
			e.svc.refresh(e.ctx)
			assert.Len(t, e.noticesOf(missingKind), 1)
		})
	}
}

func TestFollowMissingReminderRetry(t *testing.T) {
	e, _ := missingEnv(t)
	e.svc.refresh(e.ctx)
	e.advance(14 * 24 * time.Hour)
	var attempts []string
	e.svc.cfg.Notify = func(_ context.Context, n Notice) error {
		attempts = append(attempts, n.EventKey)
		if len(attempts) == 1 {
			return errors.New("通知入队失败")
		}
		return nil
	}
	e.svc.refresh(e.ctx)
	e.advance(time.Minute)
	e.svc.refresh(e.ctx)
	require.Len(t, attempts, 1, "失败不能每分钟刷屏")
	e.advance(time.Hour)
	e.svc.refresh(e.ctx)
	require.Len(t, attempts, 2)
	assert.Equal(t, attempts[0], attempts[1])
	e.advance(time.Hour)
	e.svc.refresh(e.ctx)
	assert.Len(t, attempts, 2)
}

func TestFollowMissingReminderEligibility(t *testing.T) {
	e, sub := missingEnv(t)
	now := e.Now()
	row := models.MediaSubscriptionEpisode{Episode: 1, AirDate: "2026-10-01", State: models.MediaEpisodeMissing}
	trackMissing(&row, sub, true, now)
	require.NotNil(t, row.MissingSince)
	trackMissing(&row, sub, false, now.Add(time.Hour))
	assert.Equal(t, now, *row.MissingSince, "只读入口没带设置时计时不变")
	for name, mutate := range map[string]func(*models.MediaSubscriptionEpisode, *models.MediaSubscription){
		"未播":   func(r *models.MediaSubscriptionEpisode, _ *models.MediaSubscription) { r.AirDate = "2026-10-08" },
		"日期未定": func(r *models.MediaSubscriptionEpisode, _ *models.MediaSubscription) { r.AirDate = "" },
		"日期无效": func(r *models.MediaSubscriptionEpisode, _ *models.MediaSubscription) { r.AirDate = "2026-02-31" },
		"下载中": func(r *models.MediaSubscriptionEpisode, _ *models.MediaSubscription) {
			r.State = models.MediaEpisodeDownloading
		},
		"已跳过":    func(r *models.MediaSubscriptionEpisode, _ *models.MediaSubscription) { r.ManualSkip = true },
		"沿用全局定时": func(_ *models.MediaSubscriptionEpisode, s *models.MediaSubscription) { s.ScheduleKind = "" },
		"电影": func(_ *models.MediaSubscriptionEpisode, s *models.MediaSubscription) {
			s.MediaType = models.MediaKindMovie
		},
		"待确认": func(_ *models.MediaSubscriptionEpisode, s *models.MediaSubscription) {
			s.Status = models.MediaSubPending
		},
		"已完成": func(_ *models.MediaSubscriptionEpisode, s *models.MediaSubscription) { s.Status = models.MediaSubDone },
	} {
		t.Run(name, func(t *testing.T) {
			r, s := row, *sub
			r.MissingNotifiedAt = &now
			mutate(&r, &s)
			trackMissing(&r, &s, true, now)
			assert.Nil(t, r.MissingSince)
			assert.Nil(t, r.MissingNotifiedAt)
		})
	}
}

func TestFollowMissingReminderNewPeriod(t *testing.T) {
	e, sub := missingEnv(t)
	e.svc.refresh(e.ctx)
	e.advance(14 * 24 * time.Hour)
	e.svc.refresh(e.ctx)
	items := e.noticesOf(missingKind)
	require.Len(t, items, 1)
	h := e.organized("h", sub.MediaType, sub.TMDBID, sub.Season, 1, "/lib/nh/E01.mkv")
	e.svc.refresh(e.ctx)
	require.NoError(t, e.db.Delete(&h).Error)
	e.svc.refresh(e.ctx)
	e.advance(14 * 24 * time.Hour)
	e.svc.refresh(e.ctx)
	items = e.noticesOf(missingKind)
	require.Len(t, items, 2)
	assert.Equal(t, "E01、E03、E04、E05", items[1].Event.Fields["episodes"])
	assert.NotEqual(t, items[0].EventKey, items[1].EventKey)
}

func TestFollowMissingReminderUpgrade(t *testing.T) {
	e, sub := missingEnv(t)
	e.svc.refresh(e.ctx)
	// 模拟旧表数据并按正式库的清单加列，不能把旧的 updated_at 当作开始缺集的时刻。
	for _, col := range []string{"missing_since", "missing_notified_at"} {
		require.NoError(t, e.db.Exec("ALTER TABLE media_subscription_episodes DROP COLUMN "+col).Error)
	}
	require.NoError(t, e.db.AutoMigrate(models.AllModels()...))
	var r models.MediaSubscriptionEpisode
	require.NoError(t, e.db.Where("subscription_id = ? AND episode = 1", sub.ID).First(&r).Error)
	assert.Equal(t, models.MediaEpisodeMissing, r.State)
	assert.Nil(t, r.MissingSince)
	assert.Nil(t, r.MissingNotifiedAt)
	e.advance(60 * 24 * time.Hour)
	e.svc.refresh(e.ctx)
	assert.Empty(t, e.noticesOf(missingKind))
	e.advance(14 * 24 * time.Hour)
	e.svc.refresh(e.ctx)
	assert.Len(t, e.noticesOf(missingKind), 1)
}
