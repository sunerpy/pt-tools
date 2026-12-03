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
		{"正好从第 1 集起", -9, 9, 11, 0 + 1, 2, true},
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
	} {
		assert.True(t, Special(s), s)
	}
	for _, s := range []string{
		"The.Last.of.Us.S01E10.1080p.WEB-DL-GRP",
		"The.Last.of.Us.E11.1080p.WEB-DL-GRP",
		"[GRP] Show - 25 [1080p]",
		"The.Last.of.Us.S10E05.1080p",
		"Show.2026.DS00E1.1080p",
		"The.Last.of.Us.S00.1080p",
	} {
		assert.False(t, Special(s), s)
	}
}
