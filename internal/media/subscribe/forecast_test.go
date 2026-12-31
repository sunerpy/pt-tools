package subscribe

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/sunerpy/pt-tools/models"
)

func samplesOf(day int, mins ...int) []models.MediaReleaseSample {
	out := make([]models.MediaReleaseSample, 0, len(mins))
	for i, m := range mins {
		out = append(out, models.MediaReleaseSample{Episode: 100 - i, DayIndex: day, OffsetSeconds: int64(m) * 60})
	}
	return out
}

// 预测：最近 6 个样本的第 20 到第 80 百分位，窗口最短 30 分钟、最长 6 小时；少于 2 个不预测；当天第几集分开算。
func TestForecastOf(t *testing.T) {
	assert.Empty(t, forecastOf(nil))
	assert.Empty(t, forecastOf(samplesOf(0, 50)), "一个样本不预测")

	fc := forecastOf(samplesOf(0, 40, 50, 60, 70, 80, 90))
	w, ok := fc[0]
	require.True(t, ok)
	assert.Equal(t, 50*time.Minute, w.From, "第 20 百分位")
	assert.Equal(t, 80*time.Minute, w.To, "第 80 百分位")
	assert.Equal(t, 6, w.N)

	// 只看最近 6 个（按集号从新到旧）：更早的 600 分钟不算
	fc = forecastOf(append(samplesOf(0, 40, 50, 60, 70, 80, 90), models.MediaReleaseSample{Episode: 1, OffsetSeconds: 600 * 60}))
	assert.Equal(t, 80*time.Minute, fc[0].To)

	// 太窄的撑到 30 分钟（以中间为准），太宽的截到 6 小时
	fc = forecastOf(samplesOf(0, 60, 62))
	assert.Equal(t, 30*time.Minute, fc[0].To-fc[0].From)
	assert.InDelta(t, 61, (fc[0].From+fc[0].To).Minutes()/2, 0.5)
	fc = forecastOf(samplesOf(0, -600, 900))
	assert.Equal(t, 6*time.Hour, fc[0].To-fc[0].From)

	// WEB 版比电视台早：窗口可以在播出以前
	fc = forecastOf(samplesOf(0, -120, -90, -100))
	assert.Less(t, fc[0].To, time.Duration(0))

	// 一天两集：第二集单独算，样本不够的不预测
	both := append(samplesOf(0, 40, 50), samplesOf(1, 100, 110)...)
	fc = forecastOf(both)
	assert.Less(t, fc[0].To, fc[1].From+time.Minute)
	only := append(samplesOf(0, 40, 50), samplesOf(1, 100)...)
	_, ok = forecastOf(only)[1]
	assert.False(t, ok)
}

// 按播出时间排下次搜索时用预测：窗口还没到就到窗口开始时搜（可以早于「播出后 2 小时」）；窗口里每 10 分钟一次
// （窗口长时按一集最多 12 次放宽）；窗口过了回到原来的排法；当天第二集用第二集的窗口。
func TestAirtimeNextUsesForecast(t *testing.T) {
	now := time.Date(2026, 12, 9, 12, 0, 0, 0, time.Local)
	sub := &models.MediaSubscription{MediaType: models.MediaKindTV, ScheduleKind: models.MediaScheduleAirtime, ScheduleAt: "20:00"}
	today := now.Format(time.DateOnly)
	lg := &ledger{required: []int{1}, rows: []models.MediaSubscriptionEpisode{{Episode: 1, State: models.MediaEpisodeUpcoming, AirDate: today}}}
	air := time.Date(2026, 12, 9, 20, 0, 0, 0, time.Local)

	next, probe := airtimeNext(sub, lg, now)
	sameTime(t, air.Add(2*time.Hour), next, "没有预测：播出后 2 小时")
	assert.False(t, probe)

	lg.forecast = releaseForecast{0: {From: 40 * time.Minute, To: 70 * time.Minute, N: 4}}
	next, probe = airtimeNext(sub, lg, now)
	sameTime(t, air.Add(40*time.Minute), next, "窗口开始时搜")
	assert.True(t, probe)

	in := air.Add(45 * time.Minute)
	next, probe = airtimeNext(sub, lg, in)
	sameTime(t, in.Add(10*time.Minute), next, "窗口里每 10 分钟")
	assert.True(t, probe)

	after := air.Add(71 * time.Minute)
	next, probe = airtimeNext(sub, lg, after)
	sameTime(t, air.Add(2*time.Hour), next, "窗口过了回到播出后 2 小时")
	assert.False(t, probe)

	lg.forecast = releaseForecast{0: {From: 0, To: 6 * time.Hour, N: 6}}
	next, _ = airtimeNext(sub, lg, air.Add(time.Hour))
	sameTime(t, air.Add(time.Hour+30*time.Minute), next, "6 小时的窗口最多 12 次：每 30 分钟")

	// 当天第二集用第二集的窗口
	two := &ledger{required: []int{1, 2}, rows: []models.MediaSubscriptionEpisode{
		{Episode: 1, State: models.MediaEpisodeLibrary, AirDate: today},
		{Episode: 2, State: models.MediaEpisodeUpcoming, AirDate: today},
	}, forecast: releaseForecast{0: {From: 40 * time.Minute, To: 70 * time.Minute}, 1: {From: 100 * time.Minute, To: 130 * time.Minute}}}
	next, _ = airtimeNext(sub, two, now)
	sameTime(t, air.Add(100*time.Minute), next)
	assert.Equal(t, 1, two.dayIndex(2))
	assert.Equal(t, 0, two.dayIndex(1))

	// nextSearch：窗口里不受「最短 30 分钟」限制，按 10 分钟
	e := newEnv(t)
	set, err := e.svc.Settings(e.ctx)
	require.NoError(t, err)
	lg.forecast = releaseForecast{0: {From: 40 * time.Minute, To: 70 * time.Minute, N: 4}}
	sameTime(t, in.Add(10*time.Minute), e.svc.nextSearch(sub, set, lg, in))
	sameTime(t, air.Add(40*time.Minute), e.svc.nextSearch(sub, set, lg, air.Add(35*time.Minute)), "离窗口开始只有 5 分钟：照样窗口开始时搜")
	// 窗口里离「播出后 2 小时」只有 5 分钟：照样那时搜，不按 30 分钟推后
	lg.forecast = releaseForecast{0: {From: 100 * time.Minute, To: 140 * time.Minute, N: 4}}
	sameTime(t, air.Add(2*time.Hour), e.svc.nextSearch(sub, set, lg, air.Add(115*time.Minute)))
}

// 按播出时间搜索的追剧推送一集时记下发布时间：站点写的发布时间可信时用它，不可信（晚于现在、早于播出 3 天以上）时用
// 看到它的时间，偏得太多的不记；同一集只记第一次；攒够两集以后详情里有预测；删掉订阅时样本一起删。
func TestRecordReleaseSamples(t *testing.T) {
	e := newEnv(t)
	e.enable(nil)
	tv := e.sub(SubscriptionInput{MediaType: models.MediaKindTV, TMDBID: 100088, Season: 2, Schedule: &Schedule{Kind: models.MediaScheduleAirtime}})
	e1Air := time.Date(2025, 4, 13, 20, 0, 0, 0, time.Local)
	e1 := e.item("hdsky", "201", "The.Last.of.Us.S02E01.1080p.WEB-DL.H264-X", "", 3, 10)
	e1.UploadedAt = e1Air.Add(50 * time.Minute).Unix()
	e2 := e.item("hdsky", "202", "The.Last.of.Us.S02E02.1080p.WEB-DL.H264-X", "", 3, 10)
	e2.UploadedAt = e.Now().Add(time.Hour).Unix() // 晚于现在：不可信，看到它的时间离播出一年多，不记
	e.search.set(e1, e2)
	_, err := e.svc.SearchNow(e.ctx, tv.ID)
	require.NoError(t, err)
	samples := func() []models.MediaReleaseSample {
		var rows []models.MediaReleaseSample
		require.NoError(t, e.db.Where("subscription_id = ?", tv.ID).Order("episode").Find(&rows).Error)
		return rows
	}
	got := samples()
	require.Len(t, got, 1)
	assert.Equal(t, 1, got[0].Episode)
	assert.Equal(t, int64(50*60), got[0].OffsetSeconds)
	assert.True(t, got[0].FromSite)
	assert.Equal(t, "hdsky", got[0].SiteName)
	d, err := e.svc.Subscription(e.ctx, tv.ID)
	require.NoError(t, err)
	assert.Empty(t, d.Forecast, "一集不预测")

	// 同一集再记一次：不改
	sub := e.subRow(tv.ID)
	again := e1
	again.UploadedAt = e1Air.Add(3 * time.Hour).Unix()
	e.svc.recordRelease(e.ctx, &sub, scored{c: Candidate{Site: "hdsky", Item: again}, sp: span{Start: 1, End: 1}})
	assert.Equal(t, int64(50*60), samples()[0].OffsetSeconds)

	// 第 3 集播出后 70 分钟推送、站点没写发布时间：用看到它的时间
	e3Air := time.Date(2026, 12, 1, 20, 0, 0, 0, time.Local)
	e.advance(e3Air.Add(70 * time.Minute).Sub(e.Now()))
	e.search.set(e.item("hdsky", "203", "The.Last.of.Us.S02E03.1080p.WEB-DL.H264-X", "", 3, 10))
	_, err = e.svc.SearchNow(e.ctx, tv.ID)
	require.NoError(t, err)
	got = samples()
	require.Len(t, got, 2)
	assert.Equal(t, 3, got[1].Episode)
	assert.Equal(t, int64(70*60), got[1].OffsetSeconds)
	assert.False(t, got[1].FromSite)

	d, err = e.svc.Subscription(e.ctx, tv.ID)
	require.NoError(t, err)
	require.Len(t, d.Forecast, 1)
	assert.Equal(t, ForecastView{DayIndex: 0, FromMinutes: 45, ToMinutes: 75, Samples: 2, ProbeMinutes: 10}, d.Forecast[0])

	// 不是按播出时间的追剧不记
	prow := models.MediaSubscription{ID: 999, MediaType: models.MediaKindTV, TMDBID: 100088, Season: 2}
	e.svc.recordRelease(e.ctx, &prow, scored{c: Candidate{Site: "hdsky", Item: e1}, sp: span{Start: 1, End: 1}})
	var n int64
	require.NoError(t, e.db.Model(&models.MediaReleaseSample{}).Where("subscription_id = ?", prow.ID).Count(&n).Error)
	assert.Zero(t, n)
	assert.Nil(t, e.svc.forecastFor(e.ctx, &prow))

	require.NoError(t, e.svc.DeleteSubscription(e.ctx, tv.ID))
	assert.Empty(t, samples(), "删掉订阅时样本一起删")
}
