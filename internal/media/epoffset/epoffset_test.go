package epoffset

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestShift(t *testing.T) {
	cases := []struct {
		name               string
		offset, start, end int
		from, to           int
		ok                 bool
	}{
		{"一集", -9, 10, 0, 1, 1, true},
		{"几集", -9, 10, 11, 1, 2, true},
		{"正的偏移", 1, 1, 0, 2, 2, true},
		{"跨过第 1 集的去掉前面的部分", -1, 1, 4, 1, 3, true},
		{"正好从第 1 集起", -9, 9, 11, 1, 2, true},
		{"整段都不到第 1 集", -9, 1, 9, 0, 0, false},
		{"正好是第 0 集", -10, 10, 0, 0, 0, false},
		{"结束的集比开始的小时是一集", -9, 12, 3, 3, 3, true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			from, to, ok := Shift(c.offset, c.start, c.end)
			assert.Equal(t, c.ok, ok)
			assert.Equal(t, c.from, from)
			assert.Equal(t, c.to, to)
		})
	}
}

func TestCrosses(t *testing.T) {
	cross := Rule{Offset: -9, Cross: true}
	assert.True(t, cross.Crosses(1, 2))
	assert.True(t, cross.Crosses(0, 2), "只写了集号的当作第 1 季")
	assert.True(t, cross.Crosses(2, 3))
	assert.False(t, cross.Crosses(2, 2), "写的就是追剧的季")
	assert.False(t, cross.Crosses(3, 2), "后面的季")
	assert.False(t, cross.Crosses(0, 1), "追第 1 季")
	assert.False(t, Rule{Offset: -9}.Crosses(1, 2), "没勾跨季")
	assert.False(t, Rule{Offset: 9, Cross: true}.Crosses(1, 2), "跨季的偏移要小于 0")
	assert.False(t, Rule{Cross: true}.Crosses(1, 2), "别的方式的规则")
}

// TMDB 上第 1 季 24 集、第 2 季 12 集。
func counts(n int) int { return map[int]int{1: 24, 2: 12}[n] }

// 同上，另有 30 集特别篇（第 0 季）。
func countsWithSpecials(n int) int { return map[int]int{0: 30, 1: 24, 2: 12}[n] }

func TestCross(t *testing.T) {
	cases := []struct {
		name                          string
		r                             Rule
		season, follow, start, end, n int
		count                         func(int) int
		from, to                      int
		ok                            bool
	}{
		{"早一季：按偏移算", Rule{Offset: -24, Cross: true}, 1, 2, 25, 26, 12, counts, 1, 2, true},
		{"早一季：不看 TMDB 上那一季的集数（偏移就是这个组那一季的集数）", Rule{Offset: -23, Cross: true}, 1, 2, 24, 0, 12, counts, 1, 1, true},
		{"只写了集号", Rule{Offset: -24, Cross: true}, 0, 2, 25, 0, 12, counts, 1, 1, true},
		{"只写了集号：当作第 1 季，不看第 0 季（特别篇）的集数", Rule{Offset: -24, Cross: true}, 0, 2, 25, 0, 12, countsWithSpecials, 1, 1, true},
		{"去掉不到第 1 集的部分", Rule{Offset: -24, Cross: true}, 1, 2, 23, 26, 12, counts, 1, 2, true},
		{"整段都不到第 1 集：前面那一季的集", Rule{Offset: -24, Cross: true}, 1, 2, 5, 0, 12, counts, 0, 0, false},
		{"整段都在总集数以后：后面的季的集", Rule{Offset: -24, Cross: true}, 1, 2, 37, 0, 12, counts, 0, 0, false},
		{"跨过总集数的照收", Rule{Offset: -24, Cross: true}, 1, 2, 36, 37, 12, counts, 12, 13, true},
		{"不知道总集数时不限", Rule{Offset: -24, Cross: true}, 1, 2, 37, 0, 0, counts, 13, 13, true},
		// 追第 3 季：这个组从第 2 季才接着编（第 3 季第 1 集写成 S02E13），偏移是第 2 季的 12 集
		{"早两季：那一季集数以内的是那一季自己的集", Rule{Offset: -12, Cross: true}, 1, 3, 13, 0, 12, counts, 0, 0, false},
		{"早两季：正好是那一季的最后一集", Rule{Offset: -12, Cross: true}, 1, 3, 24, 0, 12, counts, 0, 0, false},
		{"早两季：那一季集数以内的，不知道总集数时也不是这一季的", Rule{Offset: -12, Cross: true}, 1, 3, 13, 0, 0, counts, 0, 0, false},
		{"早两季：比那一季的集数大的照算", Rule{Offset: -36, Cross: true}, 1, 3, 37, 0, 12, counts, 1, 1, true},
		{"早两季：跨过那一季集数的只算后面的部分", Rule{Offset: -36, Cross: true}, 1, 3, 24, 38, 12, counts, 1, 2, true},
		{"早两季：不知道那一季的集数时照偏移算", Rule{Offset: -12, Cross: true}, 1, 3, 13, 0, 12, nil, 1, 1, true},
		{"早一季（追第 3 季写第 2 季）：按偏移算", Rule{Offset: -12, Cross: true}, 2, 3, 13, 0, 12, counts, 1, 1, true},
		{"没写集号", Rule{Offset: -24, Cross: true}, 1, 2, 0, 0, 12, counts, 0, 0, false},
		{"不能跨季", Rule{Offset: -24}, 1, 2, 25, 0, 12, counts, 0, 0, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			from, to, ok := Cross(c.r, c.season, c.follow, c.start, c.end, c.n, c.count)
			assert.Equal(t, c.ok, ok)
			assert.Equal(t, c.from, from)
			assert.Equal(t, c.to, to)
		})
	}
}

func TestRulesFor(t *testing.T) {
	rs := Rules{"": {Offset: -9, Cross: true}, "grp": {Offset: 1}, "tmdb": {}}
	r, ok := rs.For("GRP")
	assert.True(t, ok)
	assert.Equal(t, Rule{Offset: 1}, r, "这个组自己的规则（不分大小写）")
	r, ok = rs.For(" Other ")
	assert.True(t, ok)
	assert.Equal(t, Rule{Offset: -9, Cross: true}, r, "没有自己的规则时用所有组的")
	r, ok = rs.For("TMDB")
	assert.True(t, ok)
	assert.Equal(t, Rule{}, r, "这个组的规则是别的方式：不用所有组的偏移")
	r, ok = rs.For("")
	assert.True(t, ok)
	assert.Equal(t, Rule{Offset: -9, Cross: true}, r)
	_, ok = Rules{"grp": {Offset: 1}}.For("OTHER")
	assert.False(t, ok)
	_, ok = Rules(nil).For("GRP")
	assert.False(t, ok)
	assert.Equal(t, "grp", Key(" GRP "))
}

func TestSpecial(t *testing.T) {
	for _, s := range []string{
		"The.Last.of.Us.S00E05.1080p.WEB-DL-GRP",
		"The Last of Us S0E5 1080p",
		"The.Last.of.Us.S00.E05.1080p",
		"s00e12.mkv",
		"[GRP] Show - S00E01 [1080p]",
		"The.Last.of.Us.S00.EP10.1080p.WEB-DL-GRP",
		"The Last of Us S00 - E10 1080p WEB-DL-GRP",
		"The.Last.of.Us.Season.0.E10.1080p.WEB-DL-GRP",
		"最后生还者 第0季 第10集 1080p",
		"The.Last.of.Us.S00_E05.mkv",
		"The.Last.of.Us.S00.1080p",
	} {
		assert.True(t, Special(s), s)
	}
	for _, s := range []string{
		"The.Last.of.Us.S01E10.1080p.WEB-DL-GRP",
		"The.Last.of.Us.E11.1080p.WEB-DL-GRP",
		"[GRP] Show - 25 [1080p]",
		"The.Last.of.Us.S10E05.1080p",
		"Show.2026.DS00E1.1080p",
		"最后生还者 第二季 第10集",
		"The.Last.of.Us.Season.10.E05",
	} {
		assert.False(t, Special(s), s)
	}
}
