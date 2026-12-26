package subscribe

import (
	"encoding/json"
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/sunerpy/pt-tools/internal/media/cachectl"
	"github.com/sunerpy/pt-tools/internal/media/tmdb"
	"github.com/sunerpy/pt-tools/models"
)

// 12 月 24 日的复现。TMDB 最初只列到 E18，均已入库。其后再补出当天的 E19、E20。
func doneSeason(e *env, added ...string) {
	e.t.Helper()
	s := tmdb.Season{Number: 4}
	for n := 1; n <= 18; n++ {
		s.Episodes = append(s.Episodes, tmdb.Episode{Number: n, AirDate: "2026-12-23"})
	}
	for _, day := range added {
		s.Episodes = append(s.Episodes, tmdb.Episode{Number: len(s.Episodes) + 1, AirDate: day})
	}
	raw, err := json.Marshal(s)
	require.NoError(e.t, err)
	e.tmdb.set("/3/tv/231620/season/4", string(raw))
}

func completedFollow(t *testing.T, at time.Time, mod func(*SubscriptionInput)) (*env, *models.MediaSubscription, Settings) {
	t.Helper()
	e := newEnv(t)
	e.setNow(at)
	doneSeason(e)
	sub := e.follow(mod)
	set := e.enable(nil)
	for n := 1; n <= 18; n++ {
		e.organized(fmt.Sprintf("h%d", n), sub.MediaType, sub.TMDBID, sub.Season, n, fmt.Sprintf("/lib/E%02d.mkv", n))
	}
	e.svc.refresh(e.ctx)
	got := e.subRow(sub.ID)
	require.Equal(t, models.MediaSubDone, got.Status)
	require.Equal(t, 18, got.TotalEpisodes)
	return e, &got, set
}

func TestDoneAirtimeReopensOnAirWithFreshSeason(t *testing.T) {
	air := time.Date(2026, 12, 24, 20, 0, 0, 0, time.Local)
	for _, last := range []time.Time{air.Add(-8*time.Hour - 15*time.Minute), air.Add(-time.Minute)} {
		t.Run(last.Format("15:04"), func(t *testing.T) {
			e, sub, set := completedFollow(t, last, nil)
			// 另一入口在播前刚取过旧的 TMDB 集数。
			e.setNow(air.Add(-time.Minute))
			_, err := e.svc.seasonFor(e.ctx, sub, true)
			require.NoError(t, err)
			e.svc.doneDue(e.ctx, set)
			require.Equal(t, models.MediaSubDone, e.subRow(sub.ID).Status)
			doneSeason(e, "2026-12-24", "2026-12-24")
			e.setNow(air)
			e.svc.doneDue(e.ctx, set)
			got := e.subRow(sub.ID)
			require.Equal(t, models.MediaSubActive, got.Status)
			assert.Nil(t, got.CompletedAt)
			assert.Equal(t, 20, got.TotalEpisodes)
			sameTime(t, air, *got.NextSearchAt)
			assert.Equal(t, []int{19, 20}, e.ledger(sub).missing)
			e.search.set(
				e.item("mteam", "19", "Natural.High.S04E19.2160p.WEB-DL.H.265-HHWEB", "", 2, 80),
				e.item("mteam", "20", "Natural.High.S04E20.2160p.WEB-DL.H.265-HHWEB", "", 2, 70),
			)
			e.svc.searchDue(e.ctx, set)
			assert.ElementsMatch(t, []string{"19", "20"}, pushedIDs(e))
		})
	}
}

func TestDoneAirtimeLateListingAndNextSeason(t *testing.T) {
	air := time.Date(2026, 12, 24, 23, 45, 0, 0, time.Local)
	e, sub, set := completedFollow(t, air.Add(-time.Minute), func(in *SubscriptionInput) {
		yes := true
		in.FollowNextSeason = &yes
		in.Schedule = &Schedule{Kind: models.MediaScheduleAirtime, At: "23:45"}
	})
	e.setNow(air)
	e.svc.doneDue(e.ctx, set)
	doneSeason(e, "2026-12-24")
	e.tmdb.set("/3/tv/231620/season/5", `{"season_number":5,"episodes":[{"episode_number":1,"air_date":"2027-01-01"}]}`)
	for n := 1; n < 30; n++ {
		e.advance(time.Minute)
		e.svc.doneDue(e.ctx, set)
		row := e.subRow(sub.ID)
		require.Equal(t, models.MediaSubDone, row.Status, "播后第 %d 分钟不逐分钟刷新", n)
		require.Zero(t, row.NextSeasonID, "下一季仍只按每天一次检查")
	}
	e.advance(time.Minute)
	e.svc.doneDue(e.ctx, set)
	got := e.subRow(sub.ID)
	assert.Equal(t, models.MediaSubActive, got.Status, "跨午夜的补查应能读到播出点之后补写的集")
	assert.Zero(t, got.NextSeasonID)
}

func TestDoneAirtimeRestartAndFallback(t *testing.T) {
	air := time.Date(2026, 12, 24, 20, 0, 0, 0, time.Local)
	for _, tc := range []struct {
		name      string
		last, got time.Duration
		restart   bool
	}{
		{"重启后不提前搜今天尚未播的集", -time.Hour, 0, true},
		{"错过播出时刻后第一拍补查", -time.Minute, 7 * time.Minute, false},
		{"错过集中补查后六小时内兜底", time.Hour, 7 * time.Hour, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e, sub, set := completedFollow(t, air.Add(tc.last), nil)
			doneSeason(e, "2026-12-24")
			if tc.restart {
				e.svc = New(e.svc.cfg)
				e.svc.doneDue(e.ctx, set)
				require.Equal(t, models.MediaSubDone, e.subRow(sub.ID).Status)
			}
			e.setNow(air.Add(tc.got))
			e.svc.doneDue(e.ctx, set)
			got := e.subRow(sub.ID)
			require.Equal(t, models.MediaSubActive, got.Status)
			sameTime(t, e.Now(), *got.NextSearchAt)
		})
	}
}

func TestDoneAirtimeForecastAndUndated(t *testing.T) {
	air := time.Date(2026, 12, 24, 20, 0, 0, 0, time.Local)
	t.Run("提前的发布窗口", func(t *testing.T) {
		e, sub, set := completedFollow(t, air.Add(-2*time.Hour), nil)
		for n := 1; n <= 2; n++ {
			require.NoError(t, e.db.Create(&models.MediaReleaseSample{
				SubscriptionID: sub.ID, Episode: n, DayIndex: 0, OffsetSeconds: -45 * 60,
			}).Error)
		}
		e.svc = New(e.svc.cfg)
		e.svc.doneDue(e.ctx, set)
		doneSeason(e, "2026-12-24")
		e.setNow(air.Add(-time.Hour))
		e.svc.doneDue(e.ctx, set)
		assert.Equal(t, models.MediaSubActive, e.subRow(sub.ID).Status)
	})
	t.Run("新集没有日期且已由其他入口刷新过", func(t *testing.T) {
		e, sub, set := completedFollow(t, air.Add(-time.Minute), nil)
		doneSeason(e, "", "")
		lg, err := e.svc.rebuildLedger(cachectl.Bypass(e.ctx), sub, rebuildOpts{})
		require.NoError(t, err)
		require.Equal(t, 20, lg.total)
		e.setNow(air)
		e.svc.doneDue(e.ctx, set)
		got := e.subRow(sub.ID)
		require.Equal(t, models.MediaSubActive, got.Status)
		e.search.set(e.item("mteam", "19", "Natural.High.S04E19.2160p.WEB-DL.H.265-HHWEB", "", 2, 80))
		e.svc.searchDue(e.ctx, set)
		assert.Equal(t, []string{"19"}, pushedIDs(e))
		assert.Equal(t, models.MediaEpisodeUpcoming, e.state(sub, 20))
		assert.Empty(t, e.ledger(sub).row(20).AirDate)
	})
}

func TestDoneAirtimeOtherSchedulesAndLimits(t *testing.T) {
	air := time.Date(2026, 12, 24, 20, 0, 0, 0, time.Local)
	for _, tt := range []struct {
		name   string
		change func(*SubscriptionInput)
		late   bool
	}{
		{"时间固定", func(in *SubscriptionInput) { in.Schedule = &Schedule{Kind: models.MediaScheduleDaily, At: "20:00"} }, true},
		{"手动总集数", func(in *SubscriptionInput) { total := 18; in.TotalEpisodes = &total }, false},
		{"30天后", nil, false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			e, sub, set := completedFollow(t, air.Add(-time.Minute), tt.change)
			doneSeason(e, "2026-12-24")
			if tt.change == nil {
				e.advance(31 * 24 * time.Hour)
			} else {
				e.setNow(air)
			}
			e.svc.doneDue(e.ctx, set)
			assert.Equal(t, models.MediaSubDone, e.subRow(sub.ID).Status)
			e.advance(25 * time.Hour)
			e.svc.doneDue(e.ctx, set)
			if tt.late {
				assert.Equal(t, models.MediaSubActive, e.subRow(sub.ID).Status)
			} else {
				assert.Equal(t, models.MediaSubDone, e.subRow(sub.ID).Status)
				assert.Equal(t, 18, e.subRow(sub.ID).TotalEpisodes)
			}
		})
	}
}

// 已完成后换成固定时刻，不能沿用先前按播出时间算出的复查点。
func TestDoneAirtimeSwitchToFixed(t *testing.T) {
	air := time.Date(2026, 12, 24, 20, 0, 0, 0, time.Local)
	e, sub, set := completedFollow(t, air.Add(-time.Minute), nil)
	_, err := e.svc.UpdateSubscription(e.ctx, sub.ID, SubscriptionInput{Schedule: &Schedule{Kind: models.MediaScheduleDaily, At: "19:30"}})
	require.NoError(t, err)
	doneSeason(e, "2026-12-24")
	// 另一个入口看到新增集并更新了 TMDB 缓存。
	_, err = e.svc.seasonFor(cachectl.Bypass(e.ctx), sub, false)
	require.NoError(t, err)
	e.setNow(air)
	e.svc.doneDue(e.ctx, set)
	assert.Equal(t, models.MediaSubDone, e.subRow(sub.ID).Status)
}

func TestDoneAirtimeSkipsAlreadyCovered(t *testing.T) {
	air := time.Date(2026, 12, 24, 20, 0, 0, 0, time.Local)
	e, sub, set := completedFollow(t, air.Add(-time.Minute), nil)
	doneSeason(e, "", "", "")
	require.NoError(t, e.db.Create(&models.MediaSubscriptionEpisode{
		SubscriptionID: sub.ID, Episode: 19, State: models.MediaEpisodeSkipped, ManualSkip: true,
	}).Error)
	e.organized("h20", sub.MediaType, sub.TMDBID, sub.Season, 20, "/lib/E20.mkv")
	require.NoError(t, e.db.Create(&models.MediaSubscriptionTorrent{
		SubscriptionID: sub.ID, Episode: 21, SiteName: "mteam", TorrentID: "21", Status: models.MediaSubTorrentDownloading,
	}).Error)
	e.setNow(air)
	e.svc.doneDue(e.ctx, set)
	got := e.subRow(sub.ID)
	require.Equal(t, 21, got.TotalEpisodes)
	assert.Equal(t, models.MediaSubDone, got.Status)
	assert.Equal(t, models.MediaEpisodeSkipped, e.state(sub, 19))
	assert.Equal(t, models.MediaEpisodeLibrary, e.state(sub, 20))
	assert.Equal(t, models.MediaEpisodeDownloading, e.state(sub, 21))
}

func TestDoneCheckCannotReopenAfterEditingPlan(t *testing.T) {
	for _, action := range []string{"改为固定时间", "手动限制集数", "修改播出时刻"} {
		t.Run(action, func(t *testing.T) {
			e, prior, set := completedFollow(t, decTime(24, 19, 59), nil)
			limit := 18
			var edit SubscriptionInput
			switch action {
			case "改为固定时间":
				edit.Schedule = &Schedule{Kind: models.MediaScheduleDaily, At: "22:00"}
			case "修改播出时刻":
				edit.Schedule = &Schedule{Kind: models.MediaScheduleAirtime, At: "23:00"}
			case "手动限制集数":
				edit.TotalEpisodes = &limit
			}
			_, err := e.svc.UpdateSubscription(e.ctx, prior.ID, edit)
			require.NoError(t, err)
			doneSeason(e, "2026-12-24", "2026-12-24")
			e.setNow(decTime(24, 20, 0))
			// 到期列表中的旧快照不能覆盖等待期间刚保存的限制。
			assert.False(t, e.svc.reopenIfNew(e.ctx, prior, set, nil))
			cur := e.subRow(prior.ID)
			assert.Equal(t, models.MediaSubDone, cur.Status)
			if edit.TotalEpisodes != nil {
				assert.Equal(t, limit, cur.TotalEpisodes)
				assert.Len(t, e.ledger(&cur).rows, limit)
			}
		})
	}
}
