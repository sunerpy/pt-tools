package schedule

import (
	"errors"
	"fmt"
	"slices"
	"sort"
	"time"
)

// ErrInvalidWindow 是运行时段写得不对。
var ErrInvalidWindow = errors.New("运行时段不对")

// Window 是一周里的一个时段（刷流的运行时段，#932）。Days 是星期几（0–6，0 是星期日），空表示每天；
// Start、End 是 HH:MM。End 不晚于 Start 时表示到次日的 End，跨零点的部分算在开始的那天；Start 等于 End 是整整 24 小时。
type Window struct {
	Days  []int  `json:"days"`
	Start string `json:"start"`
	End   string `json:"end"`
}

// MaxWindows 是一组运行时段最多几段。
const MaxWindows = 14

// windowHorizon 是找下一次变化时往后看几天：一周里的每一段都至少出现一次。
const windowHorizon = 8

// ValidateWindows 检查一组时段写得对不对：最多 MaxWindows 段，星期在 0–6 之间、不重复，开始与结束是 HH:MM。
func ValidateWindows(ws []Window) error {
	if len(ws) > MaxWindows {
		return fmt.Errorf("%w: 运行时段最多 %d 段", ErrInvalidWindow, MaxWindows)
	}
	for i, w := range ws {
		seen := map[int]bool{}
		for _, d := range w.Days {
			if d < 0 || d > 6 {
				return fmt.Errorf("%w: 第 %d 段的星期要在 0 到 6 之间（0 是星期日）", ErrInvalidWindow, i+1)
			}
			if seen[d] {
				return fmt.Errorf("%w: 第 %d 段的星期重复了", ErrInvalidWindow, i+1)
			}
			seen[d] = true
		}
		if _, _, err := Clock(w.Start); err != nil {
			return fmt.Errorf("%w: 第 %d 段的开始时间要写成 HH:MM（例如 17:30）", ErrInvalidWindow, i+1)
		}
		if _, _, err := Clock(w.End); err != nil {
			return fmt.Errorf("%w: 第 %d 段的结束时间要写成 HH:MM（例如 02:00）", ErrInvalidWindow, i+1)
		}
	}
	return nil
}

// NormalizeWindows 把校验过的时段写成统一的样子：钟点补零（9:00 写成 09:00），星期从小到大排。
func NormalizeWindows(ws []Window) []Window {
	if len(ws) == 0 {
		return nil
	}
	out := make([]Window, 0, len(ws))
	for _, w := range ws {
		days := slices.Clone(w.Days)
		if days == nil {
			days = []int{} // 每天：接口里写 []，不写 null
		}
		slices.Sort(days)
		sh, sm, _ := Clock(w.Start)
		eh, em, _ := Clock(w.End)
		out = append(out, Window{Days: days, Start: fmt.Sprintf("%02d:%02d", sh, sm), End: fmt.Sprintf("%02d:%02d", eh, em)})
	}
	return out
}

// span 是某一天的一段，[from, to)。
type span struct{ from, to time.Time }

// spans 列出 day 前一天到往后 windowHorizon 天里各段的起止（按 loc 的墙上时间）。时段不对的跳过。
// 日期与星期按日历算（用 UTC 推日子）：在零点拨钟的时区，那一天的 00:00 不存在，按 loc 取零点会落到前一天。
// 跨不跨零点按钟点比：夏令时拨快的那一小时里的时刻会被挪动，拿挪过的时刻比会把一小时的段当成到次日。
func spans(ws []Window, day time.Time, loc *time.Location) []span {
	var out []span
	for i := -1; i <= windowHorizon; i++ {
		d := time.Date(day.Year(), day.Month(), day.Day()+i, 0, 0, 0, 0, time.UTC)
		for _, w := range ws {
			if len(w.Days) > 0 && !slices.Contains(w.Days, int(d.Weekday())) {
				continue
			}
			sh, sm, err1 := Clock(w.Start)
			eh, em, err2 := Clock(w.End)
			if err1 != nil || err2 != nil {
				continue
			}
			from := time.Date(d.Year(), d.Month(), d.Day(), sh, sm, 0, 0, loc)
			to := time.Date(d.Year(), d.Month(), d.Day(), eh, em, 0, 0, loc)
			if eh*60+em <= sh*60+sm {
				// 结束不晚于开始：到次日的这个钟点（相等时是整整一天）
				to = time.Date(d.Year(), d.Month(), d.Day()+1, eh, em, 0, 0, loc)
			}
			if to.After(from) { // 拨快时空掉的那一小时里的段是空的
				out = append(out, span{from, to})
			}
		}
	}
	return out
}

func inSpans(ss []span, t time.Time) bool {
	return slices.ContainsFunc(ss, func(s span) bool { return !t.Before(s.from) && t.Before(s.to) })
}

// InWindows 报告 t 是否落在某一段里（开始算在内、结束不算），以及之后第一次进出时段的时刻；
// 一直在时段里或一直不在时（例如每天 00:00–00:00）next 是零值。没有时段时 in 为假、next 为零值。
func InWindows(ws []Window, t time.Time, loc *time.Location) (in bool, next time.Time) {
	if len(ws) == 0 {
		return false, time.Time{}
	}
	if loc == nil {
		loc = time.Local
	}
	local := t.In(loc)
	ss := spans(ws, local, loc)
	in = inSpans(ss, t)
	// 列出的段从前一天到往后 windowHorizon 天开始：再往后的时刻可能落在没列出的段里，不拿来比
	limit := time.Date(local.Year(), local.Month(), local.Day()+windowHorizon+1, 0, 0, 0, 0, loc)
	var edges []time.Time
	for _, s := range ss {
		for _, e := range []time.Time{s.from, s.to} {
			if e.After(t) && e.Before(limit) {
				edges = append(edges, e)
			}
		}
	}
	sort.Slice(edges, func(i, j int) bool { return edges[i].Before(edges[j]) })
	for _, e := range edges {
		if inSpans(ss, e) != in {
			return in, e
		}
	}
	return in, time.Time{}
}
