package schedule

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
)

// DateRange 是一段日期（刷流的停刷日期，#932）：From、To 是 YYYY-MM-DD，含首尾两天，按服务器时区的日历算。
type DateRange struct {
	From string `json:"from"`
	To   string `json:"to"`
}

// MaxDateRanges 是一组停刷日期最多几段。
const MaxDateRanges = 20

// ErrInvalidDateRange 是停刷日期写得不对。
var ErrInvalidDateRange = errors.New("停刷日期不对")

const dateLayout = "2006-01-02"

// lastDate 是能写的最后一天：再往后一天是五位数的年份，算不出结束后那天的零点。
var lastDate = time.Date(9999, 12, 30, 0, 0, 0, 0, time.UTC)

// ValidateDateRanges 检查一组日期段：最多 MaxDateRanges 段，日期是 YYYY-MM-DD，结束不早于开始，不晚于 9999-12-30。
func ValidateDateRanges(rs []DateRange) error {
	if len(rs) > MaxDateRanges {
		return fmt.Errorf("%w: 停刷日期最多 %d 段", ErrInvalidDateRange, MaxDateRanges)
	}
	for i, r := range rs {
		from, err1 := time.Parse(dateLayout, strings.TrimSpace(r.From))
		to, err2 := time.Parse(dateLayout, strings.TrimSpace(r.To))
		if err1 != nil || err2 != nil {
			return fmt.Errorf("%w: 第 %d 段的日期要写成 YYYY-MM-DD（例如 2026-12-24）", ErrInvalidDateRange, i+1)
		}
		if to.Before(from) {
			return fmt.Errorf("%w: 第 %d 段的结束日期早于开始日期", ErrInvalidDateRange, i+1)
		}
		if to.After(lastDate) {
			return fmt.Errorf("%w: 第 %d 段的日期不能晚于 9999-12-30", ErrInvalidDateRange, i+1)
		}
	}
	return nil
}

// NormalizeDateRanges 把校验过的日期段写成统一的样子：去掉空白，按开始日期排；没有时是 nil。
func NormalizeDateRanges(rs []DateRange) []DateRange {
	if len(rs) == 0 {
		return nil
	}
	out := make([]DateRange, 0, len(rs))
	for _, r := range rs {
		out = append(out, DateRange{From: strings.TrimSpace(r.From), To: strings.TrimSpace(r.To)})
	}
	slices.SortStableFunc(out, func(a, b DateRange) int { return strings.Compare(a.From, b.From) })
	return out
}

// InDateRanges 报告 t（按 loc 的日历）落不落在某一段里；在里面时 until 是这一段结束后那天的 00:00，
// 和它重叠或紧接着的段连在一起算。日期写得不对的段跳过。
func InDateRanges(rs []DateRange, t time.Time, loc *time.Location) (in bool, until time.Time) {
	if loc == nil {
		loc = time.Local
	}
	today := t.In(loc).Format(dateLayout)
	end := ""
	for _, r := range rs {
		if validRange(r) && r.From <= today && today <= r.To && r.To > end {
			end = r.To
		}
	}
	if end == "" {
		return false, time.Time{}
	}
	// 后面的段从结束后第二天以前开始的，连上去（日期都是 YYYY-MM-DD，按字符串比就是按日子比）
	for changed := true; changed; {
		changed = false
		next := nextDay(end)
		for _, r := range rs {
			if validRange(r) && r.From <= next && r.To > end {
				end, changed = r.To, true
			}
		}
	}
	return true, midnight(nextDay(end), loc)
}

// NextDateRangeStart 是 t 之后最早开始的一段的开始时刻（那天按 loc 的 00:00）；没有时是零值。
func NextDateRangeStart(rs []DateRange, t time.Time, loc *time.Location) time.Time {
	if loc == nil {
		loc = time.Local
	}
	today := t.In(loc).Format(dateLayout)
	first := ""
	for _, r := range rs {
		if validRange(r) && r.From > today && (first == "" || r.From < first) {
			first = r.From
		}
	}
	if first == "" {
		return time.Time{}
	}
	return midnight(first, loc)
}

func validRange(r DateRange) bool {
	from, err1 := time.Parse(dateLayout, r.From)
	to, err2 := time.Parse(dateLayout, r.To)
	return err1 == nil && err2 == nil && !to.Before(from) && !to.After(lastDate)
}

// nextDay 是 YYYY-MM-DD 的后一天（按 UTC 推日子，与时区无关）。
func nextDay(day string) string {
	d, _ := time.Parse(dateLayout, day)
	return d.AddDate(0, 0, 1).Format(dateLayout)
}

// midnight 是这一天按 loc 开始的时刻（00:00）。在零点拨快的时区这一天没有 00:00：time.Date 在负偏移的时区会落到
// 前一天 23:00，这时改用拨钟的那一刻（当天 01:00），不让停刷早开始或早结束一小时。
func midnight(day string, loc *time.Location) time.Time {
	d, _ := time.Parse(dateLayout, day)
	t := time.Date(d.Year(), d.Month(), d.Day(), 0, 0, 0, 0, loc)
	if t.Format(dateLayout) != day {
		_, t = t.ZoneBounds()
	}
	return t
}
