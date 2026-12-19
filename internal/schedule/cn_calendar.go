package schedule

import (
	"fmt"
	"slices"
	"time"
)

// 中国法定节假日日历（#932 P2）：放假与调休上班的日子随代码发布，来源是国务院办公厅每年的「部分节假日安排的通知」
// （www.gov.cn），每年通知发布后补下一年。运行时不请求任何外部接口。没有数据的年份按周一到周五是工作日、
// 周六周日是周末算。

// DayKind 是一天在节假日日历里的类型，运行时段按它选日子（Window.DayType）。
type DayKind string

const (
	// DayWorkday 是工作日：周一到周五（法定放假的除外），加上调休上班的周六、周日。
	DayWorkday DayKind = "workday"
	// DayWeekend 是周末：周六、周日（调休上班的除外）；落在周末的法定假日也算周末。
	DayWeekend DayKind = "weekend"
	// DayHoliday 是工作日里的法定假日：落在周一到周五的法定放假日。
	DayHoliday DayKind = "holiday"
)

// CalendarNotice 是一年的放假安排出自哪份通知。
type CalendarNotice struct {
	Year  int    `json:"year"`
	Title string `json:"title"`
	URL   string `json:"url"`
}

// cnFestival 是通知里的一项：放假的日子（首尾两天都算），以及为它调休上班的日子。
type cnFestival struct {
	name     string
	from, to string
	work     []string
}

type cnYear struct {
	notice    CalendarNotice
	festivals []cnFestival
	offDays   int // 通知写的放假天数合计，测试拿它核对展开后的日子
	workDays  int // 调休上班的天数合计
}

// cnYears 按年份列出通知里的放假与调休上班（日期照通知原文逐项抄录）。
var cnYears = []cnYear{
	{
		notice: CalendarNotice{
			Year: 2025, Title: "国务院办公厅关于2025年部分节假日安排的通知（国办发明电〔2024〕12号）",
			URL: "https://www.gov.cn/zhengce/zhengceku/202411/content_6986383.htm",
		},
		festivals: []cnFestival{
			{name: "元旦", from: "2025-01-01", to: "2025-01-01"},
			{name: "春节", from: "2025-01-28", to: "2025-02-04", work: []string{"2025-01-26", "2025-02-08"}},
			{name: "清明节", from: "2025-04-04", to: "2025-04-06"},
			{name: "劳动节", from: "2025-05-01", to: "2025-05-05", work: []string{"2025-04-27"}},
			{name: "端午节", from: "2025-05-31", to: "2025-06-02"},
			{name: "国庆节、中秋节", from: "2025-10-01", to: "2025-10-08", work: []string{"2025-09-28", "2025-10-11"}},
		},
		offDays: 28, workDays: 5,
	},
	{
		notice: CalendarNotice{
			Year: 2026, Title: "国务院办公厅关于2026年部分节假日安排的通知（国办发明电〔2025〕7号）",
			URL: "https://www.gov.cn/zhengce/zhengceku/202511/content_7047091.htm",
		},
		festivals: []cnFestival{
			{name: "元旦", from: "2026-01-01", to: "2026-01-03", work: []string{"2026-01-04"}},
			{name: "春节", from: "2026-02-15", to: "2026-02-23", work: []string{"2026-02-14", "2026-02-28"}},
			{name: "清明节", from: "2026-04-04", to: "2026-04-06"},
			{name: "劳动节", from: "2026-05-01", to: "2026-05-05", work: []string{"2026-05-09"}},
			{name: "端午节", from: "2026-06-19", to: "2026-06-21"},
			{name: "中秋节", from: "2026-09-25", to: "2026-09-27"},
			{name: "国庆节", from: "2026-10-01", to: "2026-10-07", work: []string{"2026-09-20", "2026-10-10"}},
		},
		offDays: 33, workDays: 6,
	},
	{
		notice: CalendarNotice{
			Year: 2027, Title: "国务院办公厅关于2027年部分节假日安排的通知（国办发明电〔2026〕10号）",
			URL: "https://www.gov.cn/zhengce/zhengceku/202611/content_7085102.htm",
		},
		festivals: []cnFestival{
			{name: "元旦", from: "2027-01-01", to: "2027-01-03"},
			{name: "春节", from: "2027-02-05", to: "2027-02-13", work: []string{"2027-01-31", "2027-02-14"}},
			{name: "清明节", from: "2027-04-03", to: "2027-04-05"},
			{name: "劳动节", from: "2027-05-01", to: "2027-05-05", work: []string{"2027-05-08"}},
			{name: "端午节", from: "2027-06-09", to: "2027-06-09"},
			{name: "中秋节", from: "2027-09-15", to: "2027-09-15"},
			{name: "国庆节", from: "2027-10-01", to: "2027-10-07", work: []string{"2027-09-26", "2027-10-09"}},
		},
		offDays: 29, workDays: 5,
	},
}

// cnOff、cnWork 是展开后的放假日与调休上班日（YYYY-MM-DD → 节日名）。
var cnOff, cnWork = cnDays()

func cnDays() (off, work map[string]string) {
	off, work = map[string]string{}, map[string]string{}
	for _, y := range cnYears {
		for _, f := range y.festivals {
			from, err1 := time.Parse(dateLayout, f.from)
			to, err2 := time.Parse(dateLayout, f.to)
			if err1 != nil || err2 != nil || to.Before(from) {
				panic(fmt.Sprintf("节假日表写错了：%d 年 %s", y.notice.Year, f.name))
			}
			for d := from; !d.After(to); d = d.AddDate(0, 0, 1) {
				off[d.Format(dateLayout)] = f.name
			}
			for _, w := range f.work {
				work[w] = f.name
			}
		}
	}
	return off, work
}

// CalendarYears 是内置了放假安排的年份（从小到大）。
func CalendarYears() []int {
	out := make([]int, 0, len(cnYears))
	for _, y := range cnYears {
		out = append(out, y.notice.Year)
	}
	slices.Sort(out)
	return out
}

// CalendarNotices 是各年的放假安排出自哪份通知。
func CalendarNotices() []CalendarNotice {
	out := make([]CalendarNotice, 0, len(cnYears))
	for _, y := range cnYears {
		out = append(out, y.notice)
	}
	return out
}

// DayKindOf 是 day 这一天（按它的年月日，不看钟点与时区）的类型：调休上班的是工作日；法定放假的，落在周一到周五是
// 工作日里的法定假日，落在周末仍是周末；其余周六周日是周末、周一到周五是工作日。没有数据的年份只按星期分。
func DayKindOf(day time.Time) DayKind {
	key := day.Format(dateLayout)
	weekend := day.Weekday() == time.Saturday || day.Weekday() == time.Sunday
	switch _, off := cnOff[key]; {
	case cnWork[key] != "":
		return DayWorkday
	case off && !weekend:
		return DayHoliday
	case weekend:
		return DayWeekend
	}
	return DayWorkday
}
