package subscribe

import (
	"slices"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/sunerpy/pt-tools/models"
)

// 用真实台账重建和假时钟验证：只填了双更中后一集的日期时，不能把它学成当天第一集。
func TestReleaseSampleRequiresObservedSlot(t *testing.T) {
	e := newEnv(t)
	e.enable(nil)
	e.tmdb.set("/3/tv/100088/season/2", `{"season_number":2,"episodes":[
		{"episode_number":1,"air_date":"2026-10-05"},{"episode_number":2,"air_date":"2026-10-05"},
		{"episode_number":3,"air_date":"2026-10-06"},{"episode_number":4,"air_date":"2026-10-06"},
		{"episode_number":5,"air_date":""},{"episode_number":6,"air_date":"2026-10-07"}]}`)
	sub := e.sub(SubscriptionInput{MediaType: models.MediaKindTV, TMDBID: 100088, Season: 2, Schedule: &Schedule{Kind: models.MediaScheduleAirtime}})
	lg, err := e.svc.rebuildLedger(e.ctx, sub, rebuildOpts{})
	require.NoError(t, err)
	require.Empty(t, lg.row(5).AirDate)
	item := e.item("hdsky", "56", "The.Last.of.Us.S02E05-E06.1080p.WEB-DL.H264-X", "", 3, 10)
	item.UploadedAt = time.Date(2026, 10, 7, 21, 0, 0, 0, time.Local).Unix()
	record := func() []models.MediaReleaseSample {
		e.svc.recordRelease(e.ctx, sub, scored{c: Candidate{Site: "hdsky", Item: item}, sp: span{Start: 5, End: 6}})
		var got []models.MediaReleaseSample
		require.NoError(t, e.db.Where("subscription_id = ?", sub.ID).Order("episode").Find(&got).Error)
		return got
	}
	assert.Empty(t, record(), "缺少 E05 日期时，E06 的当天序号只有推测，不能记样本")
	require.NoError(t, e.db.Model(&models.MediaSubscriptionEpisode{}).Where("subscription_id = ? AND episode = ?", sub.ID, 5).UpdateColumn("air_date", "2026-10-07").Error)
	got := record()
	require.Len(t, got, 2)
	assert.Equal(t, 0, got[0].DayIndex)
	assert.Equal(t, 1, got[1].DayIndex)
}

func slotLedger(dates ...string) *ledger {
	lg := &ledger{forecast: forecastOf(append(samplesOf(0, -60, -20), samplesOf(1, 30, 90)...))}
	for i, d := range dates {
		lg.rows = append(lg.rows, models.MediaSubscriptionEpisode{Episode: i + 1, AirDate: d, State: models.MediaEpisodeUpcoming})
	}
	return lg
}

func TestForecastWindowsIncompletePairs(t *testing.T) {
	for _, tt := range []struct{ name, first, second string }{
		{"前一集缺日期", "", "2026-10-06"},
		{"后一集缺日期", "2026-10-06", ""},
		{"都没写日期", "", ""},
	} {
		t.Run(tt.name, func(t *testing.T) {
			lg := slotLedger("2026-10-01", "2026-10-01", "2026-10-02", "2026-10-02", "2026-10-03", "2026-10-03",
				"2026-10-04", "2026-10-04", "2026-10-05", "2026-10-05", tt.first, tt.second)
			// 从 E07 开始的真实分集日期。双更不能简单按集号奇偶猜。
			for i := range lg.rows {
				lg.rows[i].Episode += 6
			}
			lg.required = []int{17, 18}
			lg.row(17).State = models.MediaEpisodeLibrary
			before := slices.Clone(lg.rows)
			assert.Equal(t, []releaseWindow{lg.forecast[0]}, lg.forecastWindows(17))
			assert.Equal(t, []releaseWindow{lg.forecast[1]}, lg.forecastWindows(18))
			sub := &models.MediaSubscription{MediaType: models.MediaKindTV, ScheduleKind: models.MediaScheduleAirtime, ScheduleAt: "20:00"}
			air := time.Date(2026, 10, 6, 20, 0, 0, 0, time.Local)
			next, probe := airtimeNext(sub, lg, air.Add(-2*time.Hour))
			sameTime(t, air.Add(lg.forecast[1].From), next, "只缺 E18 时按第二个窗口排搜索")
			assert.True(t, probe)
			assert.Equal(t, before, lg.rows)
			assert.Zero(t, lg.aired)
			assert.Empty(t, lg.missing)
		})
	}
}

func TestForecastWindowsAmbiguousAndObserved(t *testing.T) {
	// 一天一集与两集交替，不能假定继续双更；当天序号不是按时间窗口的早晚排序。
	lg := slotLedger("2026-10-01", "2026-10-02", "2026-10-02", "", "2026-10-03", "2026-10-04", "2026-10-04")
	early, late := lg.forecast[0], lg.forecast[1]
	lg.forecast[0], lg.forecast[1] = late, early
	assert.Equal(t, []releaseWindow{early, late}, lg.forecastWindows(4))
	assert.Equal(t, []releaseWindow{early, late}, lg.forecastWindows(5))
	assert.Equal(t, -1, lg.dayIndex(5))
	assert.Equal(t, 0, lg.dayIndex(6), "已知相邻日期不同，之前的空日期不会影响新一天")
	assert.Equal(t, 1, lg.dayIndex(7))
	assert.Equal(t, []releaseWindow{late}, lg.forecastWindows(6))
	assert.Equal(t, []releaseWindow{early}, lg.forecastWindows(7))
	delete(lg.forecast, 1)
	assert.Empty(t, lg.forecastWindows(7), "确定的第二集不冒用第一集的窗口")
	assert.Equal(t, []releaseWindow{late}, lg.forecastWindows(5), "无法确定第几集时也能用唯一的已有窗口")
	assert.Empty(t, lg.forecastWindows(0))
	assert.Empty(t, lg.forecastWindows(8))
	assert.Empty(t, (*ledger)(nil).forecastWindows(2))
}

func TestForecastWindowsPairPhaseAndBreak(t *testing.T) {
	// E01 单独首播，之后 E02–03、E04–05 各两集，E07 仍然是第二集。
	lg := slotLedger("2026-10-01", "2026-10-02", "2026-10-02", "2026-10-03", "2026-10-03", "", "2026-10-04")
	assert.Equal(t, []releaseWindow{lg.forecast[1]}, lg.forecastWindows(7))
	lg.rows[5].AirDate = "2026-10-03"
	assert.Equal(t, []releaseWindow{lg.forecast[0]}, lg.forecastWindows(7), "实际日期优先，不沿用旧的双更节奏")
	lg.rows[6].AirDate = ""
	assert.Equal(t, []releaseWindow{lg.forecast[0], lg.forecast[1]}, lg.forecastWindows(7), "最近一天实际三更，不能据此猜第二集")
}

func TestForecastWindowsInvalidDate(t *testing.T) {
	lg := slotLedger("2026-10-01", "2026-10-01", "2026-10-02", "2026-10-02", "2026-02-30", "2026-10-03")
	assert.Equal(t, -1, lg.dayIndex(6), "解析不了的日期也不是确定的分界")
	assert.Equal(t, []releaseWindow{lg.forecast[1]}, lg.forecastWindows(6))
}

func TestForecastWindowsUncertainPairBoundary(t *testing.T) {
	// 看起来 E02–03、E04–05 是双更，实际 E01 的空日期可能属于 E02–03 那天。
	lg := slotLedger("", "2026-10-01", "2026-10-01", "2026-10-02", "2026-10-02", "", "2026-10-03")
	assert.Equal(t, []releaseWindow{lg.forecast[0], lg.forecast[1]}, lg.forecastWindows(7))
}

func TestForecastDateFloorsAfterDoubleRelease(t *testing.T) {
	lg := slotLedger("2026-12-24", "2026-12-25", "2026-12-25", "2026-12-26", "2026-12-26")
	for i := range lg.rows {
		lg.rows[i].Episode += 13
		lg.rows[i].State = models.MediaEpisodeLibrary
	}
	for n := 19; n <= 40; n++ {
		lg.rows = append(lg.rows, models.MediaSubscriptionEpisode{Episode: n, State: models.MediaEpisodeUpcoming})
	}
	before := slices.Clone(lg.rows)
	floors := lg.forecastDateFloors()
	require.Len(t, floors, 22)
	for n := 19; n <= 40; n++ {
		assert.Equal(t, "2026-12-27", floors[n], "连续的占位集共用一个下界，不逐日推算 E%d 的日期", n)
		assert.Equal(t, -1, lg.dayIndex(n))
	}
	assert.Equal(t, before, lg.rows)
}

func TestForecastDateFloorsAllowIncompletePair(t *testing.T) {
	// E01 单播，其后 E02–03、E04–05 各两集。E06 或 E07 一集有日期时，另一集当天仍要搜。
	const today = "2027-01-01"
	for _, tc := range []struct {
		first, second string
		want          map[int]string
	}{
		{"", today, map[int]string{6: today}},
		{today, "", map[int]string{7: today}},
		{"", "", map[int]string{6: today, 7: today}},
	} {
		lg := slotLedger("2026-12-28", "2026-12-29", "2026-12-29", "2026-12-31", "2026-12-31", tc.first, tc.second)
		assert.Equal(t, tc.want, lg.forecastDateFloors())
	}
}

func TestForecastDateFloorsRequireUnambiguousPairs(t *testing.T) {
	const a, b, c = "2026-10-01", "2026-10-02", "2026-10-03"
	for _, dates := range [][]string{
		{a, a, b, b, c, c},          // 没有空日期
		{a, a, b, ""},               // 只有一次双更
		{"", a, a, b, b, ""},        // 首组边界不明
		{a, a, b, b, b, ""},         // 上一次是三更
		{b, b, a, a, ""},            // 日期逆序
		{a, a, b, b, "", b},         // 可能仍在同一天
		{a, a, b, b, "", "", "", b}, // 整段的右侧也要核对
	} {
		assert.Nil(t, slotLedger(dates...).forecastDateFloors(), "%v", dates)
	}
	lg := slotLedger(a, a, b, b, "")
	lg.rows[4].Episode = 6
	assert.Nil(t, lg.forecastDateFloors(), "相邻行缺集号时不能把 E06 当成下一对的第一集")
	lg.rows[4].Episode = 5
	lg.forecast = nil
	assert.Nil(t, lg.forecastDateFloors())
	assert.Nil(t, (*ledger)(nil).forecastDateFloors())
}
