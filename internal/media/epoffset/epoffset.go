// Package epoffset 按追剧的集号偏移规则换算种子标题与文件名里的集号：TMDB 的集号 = 写的集号 + 偏移。订阅对种子与整理入库都按
// 这里换算，两边算出的集一致。
//
// 规则：
//   - 写的季就是追剧的季：整段加上偏移，不到第 1 集的部分去掉；整段都不到第 1 集时换算不了。
//   - 规则勾了「跨季接着编号」（这个组把这一季接着前面的季往下编，例如第 2 季第 1 集写成 S01E171）、写的是前面的季：同样整段
//     加上偏移、去掉不到第 1 集的部分，算作追剧这一季的集；整段都不到第 1 集的是前面那一季的集。只写了集号的当作第 1 季，
//     写明 S00 的特别篇不算（见 Special）。跨季的偏移小于 0（减去前面各季的集数）。
package epoffset

import (
	"regexp"
	"strings"
)

// Rule 是一个制作组的集号偏移。Offset 为 0 的是别的方式的规则（按 TMDB 的集号、按期号、按日期），不换算。
type Rule struct {
	Offset int
	// Cross 是这个组跨季接着编号
	Cross bool
}

// Crosses 报告写的是第 season 季（0 是只写了集号，当作第 1 季）的集能不能按这条规则跨季算作第 follow 季的：规则勾了跨季、
// 偏移小于 0，写的季在追剧的季前面。
func (r Rule) Crosses(season, follow int) bool {
	return r.Cross && r.Offset < 0 && max(season, 1) < follow
}

// Shift 把第 start 到第 end 集（end 小于 start 时是一集）加上偏移，去掉不到第 1 集的部分。整段都不到第 1 集时 ok 为假。
func Shift(offset, start, end int) (from, to int, ok bool) {
	from, to = start+offset, max(end, start)+offset
	if to < 1 {
		return 0, 0, false
	}
	return max(from, 1), to, true
}

// Rules 是一个追剧的集号规则里每个制作组的偏移（制作组小写，空串是所有组）。别的方式的规则也在里面（偏移是 0）：这个组
// 有自己的规则时不用所有组的那条。
type Rules map[string]Rule

// Key 是制作组在 Rules 里的写法。
func Key(group string) string {
	return strings.ToLower(strings.TrimSpace(group))
}

// For 是制作组 group 的规则：这个组自己的，没有时是所有组的那条。
func (rs Rules) For(group string) (Rule, bool) {
	if k := Key(group); k != "" {
		if r, ok := rs[k]; ok {
			return r, true
		}
	}
	r, ok := rs[""]
	return r, ok
}

// specialRe 是写明第 0 季的集（S00E05、S0E5、S00.E05）。
var specialRe = regexp.MustCompile(`(?i)(?:^|[^a-z0-9])s0+[ ._-]?e\d`)

// Special 报告标题或文件名写明了是第 0 季（特别篇）：解析出的季是 0，和只写了集号的一样，跨季时要分开。
func Special(name string) bool {
	return specialRe.MatchString(name)
}
