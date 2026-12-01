package schedule

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestValidateDateRanges(t *testing.T) {
	require.NoError(t, ValidateDateRanges(nil))
	require.NoError(t, ValidateDateRanges([]DateRange{{From: "2026-12-24", To: "2026-12-24"}, {From: " 2027-01-01", To: "2027-01-03 "}}))
	for name, rs := range map[string][]DateRange{
		"格式不对":          {{From: "2026/12/24", To: "2026-12-25"}},
		"没有结束":          {{From: "2026-12-24"}},
		"日子不存在":         {{From: "2026-02-30", To: "2026-03-01"}},
		"结束早于开始":        {{From: "2026-12-25", To: "2026-12-24"}},
		"超过 20 段":       make([]DateRange, MaxDateRanges+1),
		"晚于 9999-12-30": {{From: "2026-12-24", To: "9999-12-31"}},
	} {
		assert.ErrorIs(t, ValidateDateRanges(rs), ErrInvalidDateRange, name)
	}
	assert.Equal(t, []DateRange{{From: "2026-01-01", To: "2026-01-02"}, {From: "2026-12-24", To: "2026-12-26"}},
		NormalizeDateRanges([]DateRange{{From: "2026-12-24 ", To: "2026-12-26"}, {From: "2026-01-01", To: " 2026-01-02"}}))
	assert.Nil(t, NormalizeDateRanges(nil))
}

func TestInDateRanges(t *testing.T) {
	cst := time.FixedZone("CST", 8*3600)
	at := func(s string) time.Time {
		v, err := time.ParseInLocation("2006-01-02 15:04", s, cst)
		require.NoError(t, err)
		return v
	}
	rs := []DateRange{
		{From: "2026-12-24", To: "2026-12-25"},
		{From: "2026-12-26", To: "2026-12-26"}, // 紧接着上一段：连在一起
		{From: "2027-01-01", To: "2027-01-03"},
		{From: "bad", To: "2027-01-05"},
	}
	cases := []struct {
		at    string
		in    bool
		until string
	}{
		{"2026-12-23 23:59", false, ""},
		{"2026-12-24 00:00", true, "2026-12-27 00:00"},
		{"2026-12-25 12:00", true, "2026-12-27 00:00"},
		{"2026-12-26 23:59", true, "2026-12-27 00:00"},
		{"2026-12-27 00:00", false, ""},
		{"2027-01-02 08:00", true, "2027-01-04 00:00"},
		{"2027-01-05 08:00", false, ""}, // 写错的段不算
	}
	for _, c := range cases {
		in, until := InDateRanges(rs, at(c.at), cst)
		assert.Equal(t, c.in, in, c.at)
		if c.in {
			assert.True(t, until.Equal(at(c.until)), "%s: until %s", c.at, until)
		} else {
			assert.True(t, until.IsZero(), c.at)
		}
	}
	// 按服务器时区的日历算：UTC 的 12-23 16:00 是东八区的 12-24 00:00
	in, _ := InDateRanges(rs, time.Date(2026, 12, 23, 16, 0, 0, 0, time.UTC), cst)
	assert.True(t, in)

	assert.True(t, NextDateRangeStart(rs, at("2026-12-20 10:00"), cst).Equal(at("2026-12-24 00:00")))
	assert.True(t, NextDateRangeStart(rs, at("2026-12-25 10:00"), cst).Equal(at("2026-12-26 00:00")), "下一段从明天开始")
	assert.True(t, NextDateRangeStart(rs, at("2027-01-02 10:00"), cst).IsZero(), "后面没有了")

	// 能写的最后一天：结束后那天的零点照样算得出来
	in, until := InDateRanges([]DateRange{{From: "9999-12-01", To: "9999-12-30"}}, time.Date(9999, 12, 15, 12, 0, 0, 0, cst), cst)
	assert.True(t, in)
	assert.Equal(t, time.Date(9999, 12, 31, 0, 0, 0, 0, cst), until)
	in, _ = InDateRanges([]DateRange{{From: "9999-12-01", To: "9999-12-31"}}, time.Date(9999, 12, 15, 12, 0, 0, 0, cst), cst)
	assert.False(t, in, "写错的段（晚于 9999-12-30）不算")
}

// 零点拨快的时区（负偏移）：这一天没有 00:00，停刷从拨钟的那一刻（当天 01:00）开始、到那一刻结束，不早一小时
func TestDateRangesMidnightDST(t *testing.T) {
	for _, name := range []string{"America/Santiago", "America/Havana", "Atlantic/Azores", "Asia/Beirut"} {
		loc, err := time.LoadLocation(name)
		require.NoError(t, err)
		var day string
		switch name {
		case "America/Santiago":
			day = "2026-09-06"
		case "America/Havana":
			day = "2026-03-08"
		case "Atlantic/Azores":
			day = "2026-03-29"
		case "Asia/Beirut":
			day = "2026-03-29"
		}
		d, _ := time.Parse(dateLayout, day)
		start := midnight(day, loc)
		assert.Equal(t, day, start.In(loc).Format(dateLayout), "%s：开始时刻落在当天", name)
		before := start.Add(-time.Minute)
		assert.Equal(t, d.AddDate(0, 0, -1).Format(dateLayout), before.In(loc).Format(dateLayout), "%s：前一刻还是前一天", name)
		next := NextDateRangeStart([]DateRange{{From: day, To: day}}, d.Add(-12*time.Hour).In(loc), loc)
		assert.True(t, next.Equal(start), "%s：下一段从 %s 开始，得到 %s", name, start, next)
		in, until := InDateRanges([]DateRange{{From: d.AddDate(0, 0, -1).Format(dateLayout), To: d.AddDate(0, 0, -1).Format(dateLayout)}}, before, loc)
		assert.True(t, in, name)
		assert.True(t, until.Equal(start), "%s：前一天的停刷到 %s 结束，得到 %s", name, start, until)
	}
}
