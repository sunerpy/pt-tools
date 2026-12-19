package schedule

import (
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// 运行时段（#932）：跨零点的部分算在开始那天，开始等于结束是 24 小时，多段取并集，开始算在内、结束不算。
func TestInWindows(t *testing.T) {
	cst := time.FixedZone("CST", 8*3600)
	// 2026-12-07 是星期一
	at := func(day, hour, minute int) time.Time { return time.Date(2026, 12, day, hour, minute, 0, 0, cst) }
	workdays := []Window{{Days: []int{1, 2, 3, 4, 5}, Start: "17:30", End: "02:00"}}
	cases := []struct {
		name string
		ws   []Window
		now  time.Time
		in   bool
		next time.Time
	}{
		{"工作日晚上在时段里，次日 02:00 出", workdays, at(7, 18, 0), true, at(8, 2, 0)},
		{"跨零点的部分算在开始那天（周一的段延到周二凌晨）", workdays, at(8, 1, 0), true, at(8, 2, 0)},
		{"周五的段延到周六凌晨", workdays, at(12, 1, 0), true, at(12, 2, 0)},
		{"周六晚上不在，下次是周一 17:30", workdays, at(12, 18, 0), false, at(14, 17, 30)},
		{"周日凌晨不在（周六没有段）", workdays, at(13, 1, 0), false, at(14, 17, 30)},
		{"开始算在内", workdays, at(7, 17, 30), true, at(8, 2, 0)},
		{"结束不算", workdays, at(8, 2, 0), false, at(8, 17, 30)},
		{"每天 00:00–00:00 一直在", []Window{{Start: "00:00", End: "00:00"}}, at(9, 12, 0), true, time.Time{}},
		{"开始等于结束是 24 小时", []Window{{Days: []int{6}, Start: "08:00", End: "08:00"}}, at(13, 7, 0), true, at(13, 8, 0)},
		{"重叠的两段取并集", []Window{{Start: "10:00", End: "12:00"}, {Start: "11:00", End: "13:00"}}, at(9, 10, 30), true, at(9, 13, 0)},
		{"首尾相接的两段连起来", []Window{{Start: "10:00", End: "12:00"}, {Start: "12:00", End: "14:00"}}, at(9, 11, 0), true, at(9, 14, 0)},
		{"没有时段", nil, at(9, 11, 0), false, time.Time{}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			in, next := InWindows(tc.ws, tc.now, cst)
			assert.Equal(t, tc.in, in)
			assert.True(t, next.Equal(tc.next), "下次变化 %v，应为 %v", next, tc.next)
		})
	}

	// 按给定的时区算墙上时间：同一时刻在 UTC 下算是另一回事
	in, _ := InWindows(workdays, at(7, 18, 0), time.UTC)
	assert.False(t, in, "18:00 CST 是 10:00 UTC，不在 UTC 的 17:30–02:00 里")
}

func TestValidateWindows(t *testing.T) {
	ok := Window{Days: []int{0, 6}, Start: "9:00", End: "23:30"}
	require.NoError(t, ValidateWindows(nil))
	require.NoError(t, ValidateWindows([]Window{ok, {Start: "17:30", End: "02:00"}}))
	many := make([]Window, MaxWindows+1)
	for i := range many {
		many[i] = ok
	}
	for name, ws := range map[string][]Window{
		"段数超过上限": many,
		"星期超出范围": {{Days: []int{7}, Start: "10:00", End: "11:00"}},
		"星期重复":   {{Days: []int{1, 1}, Start: "10:00", End: "11:00"}},
		"开始写错":   {{Start: "25:00", End: "11:00"}},
		"结束写错":   {{Start: "10:00", End: "11"}},
	} {
		err := ValidateWindows(ws)
		assert.True(t, errors.Is(err, ErrInvalidWindow), "%s：%v", name, err)
	}
	assert.Equal(t, []Window{{Days: []int{0, 6}, Start: "09:00", End: "23:30"}}, NormalizeWindows([]Window{{Days: []int{6, 0}, Start: "9:00", End: "23:30"}}))
	assert.Nil(t, NormalizeWindows([]Window{}))
}

// 夏令时切换的那一天：时段按墙上的钟点算。春天拨快时空掉的那一小时里的时段是空的，不会变成 24 小时；
// 在零点切换的时区，那一天的星期与日期照样认得出来，当天的时段不丢
func TestInWindowsDST(t *testing.T) {
	london, err := time.LoadLocation("Europe/London")
	require.NoError(t, err)
	// 2026-03-29（星期日）01:00 GMT 直接到 02:00 BST：01:00–02:00 这一段当天不存在
	gap := []Window{{Start: "01:00", End: "02:00"}}
	noon := time.Date(2026, 3, 29, 12, 0, 0, 0, london)
	in, next := InWindows(gap, noon, london)
	assert.False(t, in)
	assert.Equal(t, time.Date(2026, 3, 30, 1, 0, 0, 0, london), next, "下一次是次日 01:00，不是把空掉的一小时当成 24 小时")

	ny, err := time.LoadLocation("America/New_York")
	require.NoError(t, err)
	in, _ = InWindows([]Window{{Start: "02:00", End: "03:00"}}, time.Date(2026, 3, 8, 12, 0, 0, 0, ny), ny)
	assert.False(t, in, "空掉的 02:00–03:00 不会变成整天")

	santiago, err := time.LoadLocation("America/Santiago")
	require.NoError(t, err)
	// 2026-09-06（星期日）00:00 拨到 01:00：当天的零点不存在，星期日的时段照样算
	sunday := []Window{{Days: []int{0}, Start: "10:00", End: "18:00"}}
	in, next = InWindows(sunday, time.Date(2026, 9, 6, 12, 0, 0, 0, santiago), santiago)
	assert.True(t, in, "星期日 12:00 在星期日的时段里")
	assert.Equal(t, time.Date(2026, 9, 6, 18, 0, 0, 0, santiago), next)
	in, _ = InWindows(sunday, time.Date(2026, 9, 5, 12, 0, 0, 0, santiago), santiago)
	assert.False(t, in, "星期六不在")
}
