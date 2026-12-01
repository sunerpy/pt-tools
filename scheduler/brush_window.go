package scheduler

import (
	"time"

	"github.com/sunerpy/pt-tools/internal/schedule"
	"github.com/sunerpy/pt-tools/models"
)

// BrushAddGate 是这一刻能不能加种（运行时段，#932）：没有时段时总能；「时段内加种」只在时段里能，「时段内不加种」只在时段外能。
// 不能时 reason 写「暂停加种，17:30 起恢复」。next 是之后第一次进出时段的时刻（能否加种的状态在那时变化），找不到时为零值。
// 只管加种：采样、删种不看它，任务开关也不动。
func BrushAddGate(task models.BrushTask, now time.Time, loc *time.Location) (ok bool, reason string, next time.Time) {
	if len(task.RunWindows) == 0 {
		return true, "", time.Time{}
	}
	if schedule.ValidateWindows(task.RunWindows) != nil {
		// 库里的时段读不出来或写得不对：不加种（两种模式都一样），等用户重新设置
		return false, "暂停加种：运行时段读不出来，请在任务里重新设置", time.Time{}
	}
	if loc == nil {
		loc = time.Local
	}
	in, next := schedule.InWindows(task.RunWindows, now, loc)
	ok = in
	if task.RunWindowMode == models.BrushWindowOutside {
		ok = !in
	}
	if ok {
		return true, "", next
	}
	if next.IsZero() {
		return false, "暂停加种：运行时段里没有能加种的时间", next
	}
	return false, "暂停加种，" + brushClockText(now, next, loc) + " 起恢复", next
}

// brushClockText 写一个时刻：今天的只写钟点，明天的写「明天 02:00」，再往后写「12-14 17:30」。
func brushClockText(now, at time.Time, loc *time.Location) string {
	n, a := now.In(loc), at.In(loc)
	day := func(t time.Time) time.Time { return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, loc) }
	switch d := day(a).Sub(day(n)); {
	case d <= 0:
		return a.Format("15:04")
	case d <= 25*time.Hour:
		return "明天 " + a.Format("15:04")
	}
	return a.Format("01-02 15:04")
}
