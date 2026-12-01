package schedule

import (
	"errors"
	"strconv"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// 节假日表照通知原文抄录：每年的放假天数、调休上班天数与通知写的一致；调休上班都在周六或周日；放假与上班不重叠；
// 年份按顺序、来源都是 gov.cn。
func TestCNCalendarTable(t *testing.T) {
	assert.Equal(t, []int{2025, 2026, 2027}, CalendarYears())
	for _, y := range cnYears {
		year := y.notice.Year
		off, work := 0, 0
		for d, name := range cnOff {
			if d[:4] == strconv.Itoa(year) {
				off++
				assert.NotEmpty(t, name)
			}
		}
		for d := range cnWork {
			if d[:4] == strconv.Itoa(year) {
				work++
				day, err := time.Parse(dateLayout, d)
				require.NoError(t, err)
				assert.Contains(t, []time.Weekday{time.Saturday, time.Sunday}, day.Weekday(), "%s 调休上班应在周末", d)
				_, clash := cnOff[d]
				assert.False(t, clash, "%s 既放假又上班", d)
			}
		}
		assert.Equal(t, y.offDays, off, "%d 年放假天数", year)
		assert.Equal(t, y.workDays, work, "%d 年调休上班天数", year)
		assert.Contains(t, y.notice.URL, "https://www.gov.cn/")
		assert.Contains(t, y.notice.Title, strconv.Itoa(year)+"年部分节假日安排的通知")
	}
	assert.Len(t, CalendarNotices(), 3)
}

func TestDayKindOf(t *testing.T) {
	day := func(s string) time.Time {
		d, err := time.Parse(dateLayout, s)
		require.NoError(t, err)
		return d
	}
	cases := map[string]DayKind{
		"2026-12-02": DayWorkday, // 星期三
		"2026-12-05": DayWeekend, // 星期六
		"2026-10-05": DayHoliday, // 国庆节，星期一
		"2026-10-03": DayWeekend, // 国庆节，落在星期六：仍是周末
		"2026-10-10": DayWorkday, // 调休上班的星期六
		"2026-02-14": DayWorkday, // 春节前调休上班的星期六
		"2026-02-15": DayWeekend, // 春节第一天，星期日
		"2026-02-16": DayHoliday,
		"2025-01-01": DayHoliday,
		"2027-06-09": DayHoliday, // 端午节逢星期三，只放这一天
		"2027-01-31": DayWorkday, // 调休上班的星期日
		"2028-01-03": DayWorkday, // 没有数据的年份：星期一按工作日
		"2028-01-01": DayWeekend, // 没有数据的年份：星期六按周末
	}
	for d, want := range cases {
		assert.Equal(t, want, DayKindOf(day(d)), d)
	}
}

// 按日子类型的时段：跨零点的部分算在开始那天的类型里；下一次变化可以隔几个月（工作日里的法定假日）。
func TestInWindowsDayTypes(t *testing.T) {
	cst := time.FixedZone("CST", 8*3600)
	at := func(y int, m time.Month, d, h, min int) time.Time { return time.Date(y, m, d, h, min, 0, 0, cst) }
	workday := []Window{{DayType: "workday", Start: "17:30", End: "02:00"}}

	in, next := InWindows(workday, at(2026, 9, 30, 18, 0), cst)
	assert.True(t, in, "9-30 星期三是工作日")
	assert.Equal(t, at(2026, 10, 1, 2, 0), next)
	in, _ = InWindows(workday, at(2026, 10, 1, 1, 0), cst)
	assert.True(t, in, "9-30 晚上的段延到 10-1 凌晨：算在开始那天")
	in, next = InWindows(workday, at(2026, 10, 1, 18, 0), cst)
	assert.False(t, in, "国庆节不是工作日")
	assert.Equal(t, at(2026, 10, 8, 17, 30), next, "下一个工作日是 10-8")
	in, _ = InWindows(workday, at(2026, 10, 10, 18, 0), cst)
	assert.True(t, in, "调休上班的星期六按工作日")

	weekend := []Window{{DayType: " Weekend ", Start: "00:00", End: "00:00"}}
	in, next = InWindows(weekend, at(2026, 10, 9, 12, 0), cst)
	assert.False(t, in)
	assert.Equal(t, at(2026, 10, 11, 0, 0), next, "10-10 星期六调休上班，周末从 10-11 开始")

	holiday := []Window{{DayType: "holiday", Start: "00:00", End: "00:00"}}
	in, next = InWindows(holiday, at(2026, 12, 1, 12, 0), cst)
	assert.False(t, in)
	assert.Equal(t, at(2027, 1, 1, 0, 0), next, "下一个工作日里的法定假日是 2027-01-01（星期五）")
	in, next = InWindows(holiday, at(2027, 1, 1, 12, 0), cst)
	assert.True(t, in)
	assert.Equal(t, at(2027, 1, 2, 0, 0), next, "1-2、1-3 落在周末，不算工作日里的法定假日")
	in, next = InWindows(holiday, at(2027, 10, 8, 12, 0), cst)
	assert.False(t, in)
	assert.True(t, next.IsZero(), "2027 年以后没有数据：一年里都找不到")

	// 工作日、周末、法定假日各一段，整天都有：只有日子类型之间换的时候也不算变化
	all := []Window{{DayType: "workday", Start: "00:00", End: "00:00"}, {DayType: "weekend", Start: "00:00", End: "00:00"}, {DayType: "holiday", Start: "00:00", End: "00:00"}}
	in, next = InWindows(all, at(2026, 12, 1, 12, 0), cst)
	assert.True(t, in)
	assert.True(t, next.IsZero())
}

func TestValidateWindowsDayTypes(t *testing.T) {
	require.NoError(t, ValidateWindows([]Window{{DayType: "workday", Start: "17:30", End: "02:00"}, {DayType: "HOLIDAY ", Start: "00:00", End: "00:00"}}))
	for name, ws := range map[string][]Window{
		"日子类型不认识":    {{DayType: "festival", Start: "10:00", End: "11:00"}},
		"选了日子类型又选星期": {{DayType: "weekend", Days: []int{6}, Start: "10:00", End: "11:00"}},
	} {
		assert.True(t, errors.Is(ValidateWindows(ws), ErrInvalidWindow), name)
	}
	assert.Equal(t, []Window{{Days: []int{}, DayType: "holiday", Start: "09:00", End: "18:00"}},
		NormalizeWindows([]Window{{DayType: " Holiday", Start: "9:00", End: "18:00"}}))
}
