package subscribe

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/sunerpy/pt-tools/internal/media/tmdb"
	"github.com/sunerpy/pt-tools/models"
	v2 "github.com/sunerpy/pt-tools/site/v2"
)

func decTime(day, hour, minute int) time.Time {
	return time.Date(2026, 12, day, hour, minute, 0, 0, time.Local)
}

// 每天两集。测试从 25 日下午 E07–16 已播，E17/18 还没有播出日期的状态开始。
func decemberSeason(t *testing.T, day string) string {
	t.Helper()
	s := tmdb.Season{Number: 2}
	for n := 1; n <= 18; n++ {
		date := day
		if n <= 16 {
			date = decTime(17+(n+1)/2, 0, 0).Format(time.DateOnly)
		}
		s.Episodes = append(s.Episodes, tmdb.Episode{Number: n, AirDate: date, Name: fmt.Sprintf("第 %d 集", n)})
	}
	raw, err := json.Marshal(s)
	require.NoError(t, err)
	return string(raw)
}

func decemberSub(t *testing.T, forecast bool) (*env, *models.MediaSubscription) {
	t.Helper()
	e := newEnv(t)
	e.enable(nil)
	e.setNow(decTime(25, 17, 31))
	e.tmdb.set("/3/tv/100088/season/2", decemberSeason(t, ""))
	start := 17
	sub := e.sub(SubscriptionInput{MediaType: models.MediaKindTV, TMDBID: 100088, Season: 2, StartEpisode: &start, Schedule: &Schedule{Kind: models.MediaScheduleAirtime, At: "20:00"}})
	if forecast {
		for n := 7; n <= 16; n++ {
			// 09:57 左右出现，最短窗口扩到 09:42–10:12。
			require.NoError(t, e.db.Create(&models.MediaReleaseSample{SubscriptionID: sub.ID, Episode: n, DayIndex: (n - 1) % 2, AiredAt: decTime(17+(n+1)/2, 20, 0), OffsetSeconds: -603 * 60, FromSite: true}).Error)
		}
	}
	e.svc.Tick(e.ctx)
	require.NotEmpty(t, searchedKeywords(e))
	return e, sub
}

func expectSchedule(t *testing.T, e *env, id uint, when time.Time) {
	t.Helper()
	got := e.subRow(id)
	require.NotNil(t, got.NextSearchAt)
	require.True(t, got.NextSearchAt.Equal(when), "want %v, got %v", when, got.NextSearchAt)
}

func TestRefreshPullsLateAirDatesIntoForecast(t *testing.T) {
	e, sub := decemberSub(t, true)
	// 升级前已写入了「24 小时以后」。不能只修新排的搜索。
	require.NoError(t, e.db.Model(&models.MediaSubscription{}).Where("id = ?", sub.ID).Update("next_search_at", decTime(26, 17, 31)).Error)
	queries := len(searchedKeywords(e))
	e.tmdb.set("/3/tv/100088/season/2", decemberSeason(t, "2026-12-26"))
	e.setNow(decTime(25, 23, 57))
	e.svc.Tick(e.ctx)
	expectSchedule(t, e, sub.ID, decTime(26, 9, 42))
	e.setNow(decTime(26, 9, 41))
	e.svc.Tick(e.ctx)
	assert.Len(t, searchedKeywords(e), queries, "窗口前没有搜索")
	e.search.set(e.item("mteam", "1718", "The.Last.of.Us.S02E17-E18.2160p.WEB-DL-GRP", "", 4, 100))
	e.setNow(decTime(26, 9, 42))
	e.svc.Tick(e.ctx)
	assert.Equal(t, []string{"1718"}, pushedIDs(e))
	require.Greater(t, len(searchedKeywords(e)), queries)
	after := len(searchedKeywords(e))
	e.advance(time.Minute)
	e.svc.Tick(e.ctx)
	assert.Len(t, searchedKeywords(e), after, "已覆盖的集不能下一分钟又搜")
}

func TestUndatedForecastProbesWithoutInventingDates(t *testing.T) {
	e, sub := decemberSub(t, true)
	expectSchedule(t, e, sub.ID, decTime(26, 9, 42))
	e.setNow(decTime(26, 9, 42))
	e.svc.Tick(e.ctx)
	expectSchedule(t, e, sub.ID, decTime(26, 9, 52))
	before := len(searchedKeywords(e))
	for n := 1; n < 10; n++ {
		e.advance(time.Minute)
		e.svc.Tick(e.ctx)
	}
	require.Len(t, searchedKeywords(e), before)
	e.search.set(e.item("mteam", "first", "The.Last.of.Us.S02E17.2160p.WEB-DL-GRP", "", 2, 10))
	e.advance(time.Minute)
	e.svc.Tick(e.ctx)
	require.Equal(t, []string{"first"}, pushedIDs(e), "TMDB 未填日期的单集按实际搜索结果推送")
	lg := e.ledger(sub)
	for _, n := range []int{17, 18} {
		assert.Empty(t, lg.row(n).AirDate)
	}
	assert.Equal(t, models.MediaEpisodeUpcoming, lg.row(18).State)
	var samples int64
	require.NoError(t, e.db.Model(&models.MediaReleaseSample{}).Where("subscription_id = ? AND episode >= 17", sub.ID).Count(&samples).Error)
	assert.Zero(t, samples, "估算时间不写进预测样本")
}

func TestLateMissingSchedulesOnce(t *testing.T) {
	for _, date := range []string{"2026-12-25", "2026-12-24"} {
		t.Run(date, func(t *testing.T) {
			e, sub := decemberSub(t, false)
			expectSchedule(t, e, sub.ID, decTime(26, 17, 31))
			prev := len(searchedKeywords(e))
			e.setNow(decTime(25, 23, 57))
			e.tmdb.set("/3/tv/100088/season/2", decemberSeason(t, date))
			e.svc.Tick(e.ctx)
			after := len(searchedKeywords(e))
			require.Greater(t, after, prev, "新获知已过开搜时间的必需集应在同一拍搜索")
			expectSchedule(t, e, sub.ID, decTime(26, 5, 57))
			e.advance(time.Minute)
			e.svc.Tick(e.ctx)
			assert.Len(t, searchedKeywords(e), after)
			expectSchedule(t, e, sub.ID, decTime(26, 5, 57))
		})
	}
}

func TestRefreshRespectsEarlierAndNonAirtimeSchedules(t *testing.T) {
	for _, tc := range []struct {
		name, kind string
		at         time.Time
	}{
		{"已更早的重试", models.MediaScheduleAirtime, decTime(26, 8, 0)},
		{"固定时刻", models.MediaScheduleDaily, decTime(26, 18, 0)},
		{"全局间隔", "", decTime(26, 18, 0)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e, sub := decemberSub(t, true)
			require.NoError(t, e.db.Model(&models.MediaSubscription{}).Where("id = ?", sub.ID).Updates(map[string]any{"next_search_at": tc.at, "schedule_kind": tc.kind}).Error)
			e.setNow(decTime(25, 23, 57))
			e.tmdb.set("/3/tv/100088/season/2", decemberSeason(t, "2026-12-26"))
			e.svc.Tick(e.ctx)
			expectSchedule(t, e, sub.ID, tc.at)
		})
	}
}

func TestAirtimeDailyDoesNotDrift(t *testing.T) {
	e, sub := decemberSub(t, false)
	e.setNow(decTime(26, 17, 32))
	e.svc.Tick(e.ctx)
	expectSchedule(t, e, sub.ID, decTime(27, 17, 31))
	e.setNow(decTime(27, 17, 32))
	e.svc.Tick(e.ctx)
	expectSchedule(t, e, sub.ID, decTime(28, 17, 31))
}

func TestAirtimeProbeCrossesMidnightAndCatchesLateReleases(t *testing.T) {
	sub := &models.MediaSubscription{MediaType: models.MediaKindTV, ScheduleKind: models.MediaScheduleAirtime, ScheduleAt: "20:00"}
	lg := &ledger{
		required: []int{1}, rows: []models.MediaSubscriptionEpisode{{Episode: 1, State: models.MediaEpisodeUpcoming}},
		forecast: releaseForecast{0: {From: 230 * time.Minute, To: 265 * time.Minute, N: 4}},
	}
	when, probe := airtimeNext(sub, lg, decTime(26, 0, 6))
	assert.True(t, probe)
	sameTime(t, decTime(26, 0, 16), when)
	// 超过原本的开搜时刻才发布，窗口结束后应有一次有界补搜。
	lg.rows[0].AirDate = "2026-12-25"
	when, _ = airtimeNext(sub, lg, decTime(26, 0, 31))
	assert.True(t, when.After(decTime(26, 0, 31)) && when.Before(decTime(26, 2, 0)), when)
}

type airtimeSite struct {
	v2.Site
	items    []v2.TorrentItem
	requests int
}

func (*airtimeSite) ID() string { return "mteam" }
func (site *airtimeSite) Search(context.Context, v2.SearchQuery) ([]v2.TorrentItem, error) {
	site.requests++
	return slices.Clone(site.items), nil
}

func TestForecastProbeSeesFreshSiteResults(t *testing.T) {
	e, sub := decemberSub(t, true)
	o := v2.NewSearchOrchestrator(v2.SearchOrchestratorConfig{})
	site := &airtimeSite{}
	o.RegisterSite(site)
	cached := v2.NewCachedSearchOrchestrator(o, v2.SearchCacheConfig{TTL: 10 * time.Minute})
	e.svc.cfg.Search = cached
	e.setNow(decTime(26, 9, 42))
	e.svc.Tick(e.ctx)
	require.Positive(t, site.requests)
	first := site.requests
	site.items = []v2.TorrentItem{e.item("mteam", "late", "The.Last.of.Us.S02E17.2160p.WEB-DL-GRP", "", 2, 10)}
	e.advance(10 * time.Minute)
	// 假时钟已经向前，而真实缓存刚写入，模拟第一轮搜得慢、缓存仍然有效。
	e.svc.Tick(e.ctx)
	assert.Greater(t, site.requests, first)
	assert.Equal(t, []string{"late"}, pushedIDs(e))
	_, ok := cached.CachedTorrent("mteam", "late")
	assert.True(t, ok, "新结果应回填索引")
	after := site.requests
	for _, kw := range keywords(sub, false) {
		_, err := cached.Search(e.ctx, v2.MultiSiteSearchQuery{SearchQuery: v2.SearchQuery{Keyword: kw}, Timeout: searchTimeout, RawTitles: true})
		require.NoError(t, err)
	}
	assert.Equal(t, after, site.requests, "普通查询仍使用刚更新的缓存")
}

func TestUndatedForecastTailIsBounded(t *testing.T) {
	sub := &models.MediaSubscription{MediaType: models.MediaKindTV, ScheduleKind: models.MediaScheduleAirtime, ScheduleAt: "20:00"}
	lg := &ledger{
		required: []int{1}, rows: []models.MediaSubscriptionEpisode{{Episode: 1, State: models.MediaEpisodeUpcoming}},
		forecast: releaseForecast{0: {From: -618 * time.Minute, To: -559 * time.Minute, N: 4}},
	}
	for _, tc := range []struct{ at, want time.Time }{
		{decTime(26, 10, 42), decTime(26, 11, 41)},
		{decTime(26, 11, 41), decTime(26, 13, 41)},
		{decTime(26, 13, 41), decTime(27, 9, 42)},
	} {
		when, probe := airtimeNext(sub, lg, tc.at)
		sameTime(t, tc.want, when)
		assert.Equal(t, tc.want.Day() == 27, probe)
	}
	sub.AirRetryHours = 4
	when, _ := airtimeNext(sub, lg, decTime(26, 10, 42))
	sameTime(t, decTime(27, 9, 42), when, "自定义重试不额外加密")
}

func TestRefreshDoesNotOverrideNewerSearchOrDeferredCreate(t *testing.T) {
	e, sub := decemberSub(t, true)
	db := e.db.Model(&models.MediaSubscription{}).Where("id = ?", sub.ID)
	stale := e.subRow(sub.ID)
	due := decTime(26, 19, 1)
	require.NoError(t, db.Updates(map[string]any{"last_search_at": decTime(25, 18, 1), "next_search_at": due}).Error)
	e.setNow(decTime(25, 18, 2))
	e.svc.replanAirtime(e.ctx, &stale, e.ledger(sub), e.enable(nil))
	expectSchedule(t, e, sub.ID, due)
	// 没有搜过且明确推迟首次搜索的订阅不能在下一拍被刷新拉回。
	f := newEnv(t)
	f.enable(nil)
	in := SubscriptionInput{MediaType: models.MediaKindTV, TMDBID: 100088, Season: 2, Deferred: true}
	FollowDefaults(&in)
	deferred, err := f.svc.CreateSubscription(f.ctx, in, models.MediaSubFromServarr)
	require.NoError(t, err)
	original := *deferred.NextSearchAt
	f.advance(time.Minute)
	f.svc.Tick(f.ctx)
	assert.Empty(t, searchedKeywords(f))
	expectSchedule(t, f, deferred.ID, original)
}

func TestAirtimeProbeBeatsThrottledRegularRetry(t *testing.T) {
	// 09:37 搜完，第一集的窗后补查本来排在 09:40，受 30 分钟下限约束。
	// 第二集 09:42 开窗，不能跟着第一集推到 10:07。
	sub := &models.MediaSubscription{MediaType: models.MediaKindTV, ScheduleKind: models.MediaScheduleAirtime, ScheduleAt: "20:00"}
	for _, tc := range []struct {
		name     string
		dates    []string
		required []int
	}{
		{"不同集", []string{"2026-12-26", "2026-12-26"}, []int{1, 2}},
		{"同一集有两个可能的窗口", []string{"", "2026-12-26"}, []int{2}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			lg := slotLedger(tc.dates...)
			lg.required = tc.required
			lg.forecast[0] = releaseWindow{From: -720 * time.Minute, To: -680 * time.Minute}
			lg.forecast[1] = releaseWindow{From: -618 * time.Minute, To: -588 * time.Minute}
			sameTime(t, decTime(26, 9, 42), (&Service{}).nextSearch(sub, Settings{}, lg, decTime(26, 9, 37)))
		})
	}
}

func TestAirtimeExplicitSchedulesSurviveRefresh(t *testing.T) {
	for _, action := range []string{"延后恢复", "改播出时刻"} {
		t.Run(action, func(t *testing.T) {
			e, sub := decemberSub(t, false)
			first := e.subRow(sub.ID)
			before := len(searchedKeywords(e))
			require.NotNil(t, first.LastSearchAt)
			if action == "延后恢复" {
				_, err := e.svc.SetMonitored(e.ctx, sub.ID, false, false)
				require.NoError(t, err)
			}
			e.setNow(decTime(27, 10, 0))
			if action == "延后恢复" {
				_, err := e.svc.SetMonitored(e.ctx, sub.ID, true, false)
				require.NoError(t, err)
			} else {
				_, err := e.svc.UpdateSubscription(e.ctx, sub.ID, SubscriptionInput{Schedule: &Schedule{Kind: models.MediaScheduleAirtime, At: "19:00"}})
				require.NoError(t, err)
			}
			want := decTime(28, 10, 0)
			expectSchedule(t, e, sub.ID, want)
			e.svc = New(e.svc.cfg)
			e.advance(time.Minute)
			e.svc.Tick(e.ctx)
			assert.Len(t, searchedKeywords(e), before)
			expectSchedule(t, e, sub.ID, want)
			after := e.subRow(sub.ID)
			require.NotNil(t, after.LastSearchAt)
			sameTime(t, *first.LastSearchAt, *after.LastSearchAt, "延后搜索不能伪造上次搜索时间")
			// 真的补了播出日期仍应提前。
			e.tmdb.set("/3/tv/100088/season/2", decemberSeason(t, "2026-12-27"))
			e.setNow(decTime(27, 17, 30))
			e.svc.Tick(e.ctx)
			wantAt := 22
			if action == "改播出时刻" {
				wantAt = 21
			}
			expectSchedule(t, e, sub.ID, decTime(27, wantAt, 0))
		})
	}
}

func TestAirtimeQueuedSearchDoesNotReplaceNewSchedule(t *testing.T) {
	for _, action := range []string{"暂停", "修改定时", "手动已搜"} {
		t.Run(action, func(t *testing.T) {
			e, sub := decemberSub(t, false)
			e.setNow(decTime(26, 17, 31))
			stale := e.subRow(sub.ID) // 此时已到期，仍在等排在前面的订阅搜完
			set, err := e.svc.Settings(e.ctx)
			require.NoError(t, err)
			switch action {
			case "暂停":
				_, err = e.svc.SetStatus(e.ctx, sub.ID, models.MediaSubPaused)
			case "修改定时":
				_, err = e.svc.UpdateSubscription(e.ctx, sub.ID, SubscriptionInput{Schedule: &Schedule{Kind: models.MediaScheduleDaily, At: "19:00"}})
			case "手动已搜":
				_, err = e.svc.SearchNow(e.ctx, sub.ID)
			}
			require.NoError(t, err)
			before := len(searchedKeywords(e))
			current := e.subRow(sub.ID)
			e.advance(time.Minute)
			e.svc.searchOne(e.ctx, &stale, set, models.MediaRunSchedule)
			assert.Len(t, searchedKeywords(e), before)
			expectSchedule(t, e, sub.ID, *current.NextSearchAt)
			got := e.subRow(sub.ID)
			sameTime(t, *current.LastSearchAt, *got.LastSearchAt)
		})
	}
}

// 从原来的数据库升级，老排期只有 last/next。分集表补了 E17–18 的日期，E19–40 仍是占位。
func TestAirtimeLatePairWithFuturePlaceholders(t *testing.T) {
	e, sub := decemberSub(t, true)
	require.NoError(t, e.db.Exec("ALTER TABLE media_subscriptions DROP COLUMN airtime_plan_at").Error)
	require.NoError(t, e.db.AutoMigrate(models.AllModels()...))
	row := e.subRow(sub.ID)
	require.Nil(t, row.AirtimePlanAt)
	require.NotNil(t, row.LastSearchAt)
	sameTime(t, decTime(25, 17, 31), *row.LastSearchAt)
	require.NoError(t, e.db.Model(&models.MediaSubscription{}).Where("id = ?", sub.ID).Update("next_search_at", decTime(26, 17, 31).UTC()).Error)
	var season tmdb.Season
	require.NoError(t, json.Unmarshal([]byte(decemberSeason(t, "2026-12-26")), &season))
	for n := 19; n <= 40; n++ {
		season.Episodes = append(season.Episodes, tmdb.Episode{Number: n})
	}
	data, err := json.Marshal(season)
	require.NoError(t, err)
	e.tmdb.set("/3/tv/100088/season/2", string(data))
	e.setNow(decTime(25, 23, 57))
	e.svc.Tick(e.ctx)
	expectSchedule(t, e, sub.ID, decTime(26, 9, 42))
	it := e.item("mteam", "1718", "The.Last.of.Us.S02E17-E18.2160p.WEB-DL-GRP", "", 4, 100)
	it.UploadedAt = decTime(26, 9, 34).Unix()
	e.search.set(it)
	e.setNow(decTime(26, 9, 42))
	e.svc.Tick(e.ctx)
	require.Equal(t, []string{"1718"}, pushedIDs(e))
	count := len(searchedKeywords(e))
	// 后面的占位集不能在 09:52 又触发当天已补齐的窗口。
	for _, at := range []time.Time{decTime(26, 9, 52), decTime(26, 10, 12), decTime(26, 11, 12), decTime(26, 13, 12)} {
		e.setNow(at)
		e.svc.Tick(e.ctx)
	}
	assert.Len(t, searchedKeywords(e), count)
	lg := e.ledger(sub)
	assert.Empty(t, lg.row(19).AirDate)
	assert.Equal(t, models.MediaEpisodeUpcoming, lg.row(19).State)
	got := e.subRow(sub.ID)
	require.NotNil(t, got.NextSearchAt)
	assert.Equal(t, 27, got.NextSearchAt.In(time.Local).Day())
}

func TestMissingClockCannotRestartFromStaleRefresh(t *testing.T) {
	for _, action := range []string{"暂停", "关闭总开关"} {
		t.Run(action, func(t *testing.T) {
			e, sub := missingEnv(t)
			old, err := e.svc.Settings(e.ctx)
			require.NoError(t, err)
			if action == "暂停" {
				_, err = e.svc.SetStatus(e.ctx, sub.ID, models.MediaSubPaused)
			} else {
				_, err = e.svc.SaveSettings(e.ctx, Settings{})
			}
			require.NoError(t, err)
			// 刷新可能在用户保存前读了旧开关与旧订阅，保存后才写回台账。
			_, err = e.svc.rebuildLedger(e.ctx, sub, rebuildOpts{set: old, fresh: true})
			require.NoError(t, err)
			e.advance(15 * 24 * time.Hour)
			if action == "暂停" {
				_, err = e.svc.SetStatus(e.ctx, sub.ID, models.MediaSubActive)
			} else {
				_, err = e.svc.SaveSettings(e.ctx, old)
			}
			require.NoError(t, err)
			e.svc.refresh(e.ctx)
			assert.Empty(t, e.noticesOf(missingKind), "暂停时间不能算作连续缺集")
		})
	}
}

func TestLateForecastFollowupBeforeEvening(t *testing.T) {
	sub := &models.MediaSubscription{MediaType: models.MediaKindTV, ScheduleKind: models.MediaScheduleAirtime, ScheduleAt: "20:00"}
	lg := &ledger{
		required: []int{1}, rows: []models.MediaSubscriptionEpisode{{Episode: 1, AirDate: "2026-12-26", State: models.MediaEpisodeMissing}},
		forecast: releaseForecast{0: {From: -618 * time.Minute, To: -559 * time.Minute, N: 5}},
	}
	// 09:42–10:41 的预测没找到时，默认补查之后也不能从 13:41 一直空到 22:00。
	for _, tc := range []struct{ at, want time.Time }{
		{decTime(26, 10, 42), decTime(26, 11, 41)},
		{decTime(26, 11, 41), decTime(26, 13, 41)},
		{decTime(26, 13, 41), decTime(26, 19, 41)},
		{decTime(26, 19, 41), decTime(26, 22, 0)},
	} {
		when, _ := airtimeNext(sub, lg, tc.at)
		sameTime(t, tc.want, when)
	}
	sub.AirRetryHours = 8
	when, _ := airtimeNext(sub, lg, decTime(26, 10, 42))
	sameTime(t, decTime(26, 22, 0), when, "自定义重试不增加窗口外补查")
}

func TestLateAirDateCanCatchUpAfterRecentSearch(t *testing.T) {
	e, sub := decemberSub(t, false)
	e.setNow(decTime(25, 23, 48))
	_, err := e.svc.SearchNow(e.ctx, sub.ID)
	require.NoError(t, err)
	before := len(searchedKeywords(e))
	e.tmdb.set("/3/tv/100088/season/2", decemberSeason(t, "2026-12-25"))
	e.setNow(decTime(25, 23, 57))
	e.svc.Tick(e.ctx)
	after := len(searchedKeywords(e))
	assert.Greater(t, after, before, "刚补录的日期已过正常开搜时刻，本轮就应补搜")
	e.advance(time.Minute)
	e.svc.Tick(e.ctx)
	assert.Len(t, searchedKeywords(e), after, "相同日期下一轮无需重复补搜")
}
