package scheduler

import (
	"fmt"
	"strings"
	"time"

	"github.com/sunerpy/pt-tools/internal/schedule"
	"github.com/sunerpy/pt-tools/models"
)

// BrushGate 是一个刷流任务这一刻能不能加种（#932）。
type BrushGate struct {
	// CanAdd 为真时能加种
	CanAdd bool
	// Reason 是不能加种时的说明，例如「暂停加种，17:30 起恢复」
	Reason string
	// Next 是之后第一次变化（能否加种）的时刻，找不到时为零值
	Next time.Time
	// OffHours 为真表示现在是任务设定的不加种的时段（运行时段或停刷日期）；设置读不出来时也不能加种，
	// 但那不是用户设定的时段，不算（没下完的种子不按「不加种的时段」处理）
	OffHours bool
}

// BrushGateAt 算一个任务在 now 能不能加种：停刷日期优先，其次是运行时段；都没有时总能。
// 只管加种：采样、删种照常，任务开关也不动。
func BrushGateAt(task models.BrushTask, now time.Time, loc *time.Location) BrushGate {
	if len(task.RunWindows) == 0 && len(task.PauseDates) == 0 {
		return BrushGate{CanAdd: true}
	}
	if schedule.ValidateWindows(task.RunWindows) != nil {
		// 库里的时段读不出来或写得不对：不加种（两种模式都一样），等用户重新设置
		return BrushGate{Reason: "暂停加种：运行时段读不出来，请在任务里重新设置"}
	}
	if schedule.ValidateDateRanges(task.PauseDates) != nil {
		return BrushGate{Reason: "暂停加种：停刷日期读不出来，请在任务里重新设置"}
	}
	if loc == nil {
		loc = time.Local
	}
	if paused, until := schedule.InDateRanges(task.PauseDates, now, loc); paused {
		// 停刷日期过了还在不加种的时段、或者时段放开时又落进后面一段停刷日期：到两样都允许为止
		next := brushResumeAt(task, until, loc)
		reason := "暂停加种（停刷日期）"
		if !next.IsZero() {
			reason += "，" + brushClockText(now, next, loc) + " 起恢复"
		}
		return BrushGate{Reason: reason, Next: next, OffHours: true}
	}
	ok, next := brushWindowsOpen(task, now, loc)
	if ok {
		// 能加种时，下一次变化也可能是停刷日期开始
		if start := schedule.NextDateRangeStart(task.PauseDates, now, loc); !start.IsZero() && (next.IsZero() || start.Before(next)) {
			next = start
		}
		return BrushGate{CanAdd: true, Next: next}
	}
	if next.IsZero() {
		return BrushGate{Reason: brushNoOpeningText(task), OffHours: true}
	}
	resume := brushResumeAt(task, next, loc)
	if resume.IsZero() {
		// 时段放开的时候都落在停刷日期里，找不到能加种的时刻：不写恢复时间
		return BrushGate{Reason: "暂停加种", OffHours: true}
	}
	return BrushGate{Reason: "暂停加种，" + brushClockText(now, resume, loc) + " 起恢复", Next: resume, OffHours: true}
}

// brushNoOpeningText 是运行时段里再也找不到能加种的时间时的说明。「时段内加种」有「工作日里的法定假日」的段时，
// 多半是内置的节假日数据用完了（没有数据的年份没有法定假日，#932 P2）：写明数据只到哪一年。
func brushNoOpeningText(task models.BrushTask) string {
	if task.RunWindowMode != models.BrushWindowOutside {
		for _, w := range task.RunWindows {
			if strings.EqualFold(strings.TrimSpace(w.DayType), string(schedule.DayHoliday)) {
				if years := schedule.CalendarYears(); len(years) > 0 {
					return fmt.Sprintf("暂停加种：内置的节假日数据只到 %d 年，之后的年份没有工作日里的法定假日", years[len(years)-1])
				}
			}
		}
	}
	return "暂停加种：运行时段里没有能加种的时间"
}

// brushResumeAt 是从 from 起第一个能加种的时刻：既不在停刷日期里，运行时段也放开。落在停刷日期里就跳到那一段结束，
// 时段关着就跳到时段放开，交替着找；时段再也不放开时是零值。每一段停刷日期最多跳过一次，循环有上限。
func brushResumeAt(task models.BrushTask, from time.Time, loc *time.Location) time.Time {
	at := from
	for range 2*schedule.MaxDateRanges + 2 {
		if paused, until := schedule.InDateRanges(task.PauseDates, at, loc); paused {
			at = until
			continue
		}
		ok, n := brushWindowsOpen(task, at, loc)
		if ok {
			return at
		}
		if n.IsZero() {
			return time.Time{}
		}
		at = n
	}
	return time.Time{}
}

// brushWindowsOpen 是只看运行时段时 at 能不能加种，以及之后第一次进出时段的时刻：没有时段时总能；
// 「时段内加种」只在时段里能，「时段内不加种」只在时段外能。
func brushWindowsOpen(task models.BrushTask, at time.Time, loc *time.Location) (bool, time.Time) {
	if len(task.RunWindows) == 0 {
		return true, time.Time{}
	}
	in, next := schedule.InWindows(task.RunWindows, at, loc)
	if task.RunWindowMode == models.BrushWindowOutside {
		return !in, next
	}
	return in, next
}

// brushOffHours 是一轮里怎么处理任务名下没下完的种子（#932）。
type brushOffHours struct {
	// remove：不加种的时段里删掉没下完的（P1）
	remove bool
	// pause：不加种的时段里暂停没下完、正在下载或排队的（P3）
	pause bool
	// resume：恢复刷流暂停过的。能加种了、任务关了、改成别的处理方式时都恢复
	resume bool
}

// brushOffHoursPlan 按任务设置与这一刻的闸门决定这一轮怎么处理没下完的种子。只有任务开着、现在是用户设定的
// 不加种的时段（gate.OffHours）才删或暂停。选了暂停、时段设置却读不出来时既不暂停新的也不恢复：那不是用户设定的
// 时段，也还不能加种，暂停着的保持原样，等用户重新设置。
func brushOffHoursPlan(task models.BrushTask, gate BrushGate) brushOffHours {
	off := task.Enabled && gate.OffHours
	switch {
	case off && task.OffHoursIncomplete == models.BrushOffHoursRemove:
		return brushOffHours{remove: true, resume: true}
	case off && task.OffHoursIncomplete == models.BrushOffHoursPause:
		return brushOffHours{pause: true}
	case task.Enabled && task.OffHoursIncomplete == models.BrushOffHoursPause && !gate.CanAdd:
		return brushOffHours{}
	}
	return brushOffHours{resume: true}
}

// BrushAddGate 是 BrushGateAt 的简写：能不能加种、不能时的说明、下一次变化的时刻。
func BrushAddGate(task models.BrushTask, now time.Time, loc *time.Location) (ok bool, reason string, next time.Time) {
	g := BrushGateAt(task, now, loc)
	return g.CanAdd, g.Reason, g.Next
}

// brushClockText 写一个时刻：今天的只写钟点，明天的写「明天 02:00」，再往后写「12-14 17:30」，不在今年的带上年份
// （「2027-02-06 00:00」）。
func brushClockText(now, at time.Time, loc *time.Location) string {
	n, a := now.In(loc), at.In(loc)
	day := func(t time.Time) time.Time { return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, loc) }
	switch d := day(a).Sub(day(n)); {
	case d <= 0:
		return a.Format("15:04")
	case d <= 25*time.Hour:
		return "明天 " + a.Format("15:04")
	case a.Year() != n.Year():
		return a.Format("2006-01-02 15:04")
	}
	return a.Format("01-02 15:04")
}
