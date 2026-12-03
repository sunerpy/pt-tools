package subscribe

import (
	"fmt"
	"strings"
	"unicode"

	"github.com/sunerpy/pt-tools/internal/media/epoffset"
	"github.com/sunerpy/pt-tools/internal/media/meta"
	"github.com/sunerpy/pt-tools/internal/media/recognize"
	"github.com/sunerpy/pt-tools/models"
	v2 "github.com/sunerpy/pt-tools/site/v2"
)

// span 是种子里的集：Whole 为真时是整季（或包含这一季的多季合集），否则是 [Start, End]。电影为零值。
type span struct {
	Start, End int
	Whole      bool
}

// count 是这段有几集；整季时用这一季的集数（不知道时当作 1）。
func (s span) count(total int) int {
	if s.Whole {
		return max(total, 1)
	}
	if s.Start == 0 {
		return 1
	}
	return s.End - s.Start + 1
}

// covers 报告这段包不包括第 n 集。
func (s span) covers(n int) bool {
	return s.Whole || (n >= s.Start && n <= s.End)
}

// text 是写进说明的集：第 3 集、第 3–4 集（整季写整季）。
func (s span) text() string {
	switch {
	case s.Whole:
		return "整季"
	case s.End > s.Start:
		return fmt.Sprintf("第 %d–%d 集", s.Start, s.End)
	}
	return fmt.Sprintf("第 %d 集", s.Start)
}

// matcher 是一个订阅用来对种子的信息。
type matcher struct {
	sub   models.MediaSubscription
	names map[string]bool
	// mapper 是追剧的集号映射（综艺的期上下、Part、日期）；为空时标题里的集号就是 TMDB 的集号
	mapper *episodeMapper
}

// withMapper 带上集号映射。
func (mt matcher) withMapper(mp *episodeMapper) matcher {
	mt.mapper = mp
	return mt
}

// matchMapped 和 match 一样对种子，剧集先按追剧选的剧集组换成 TMDB 默认的季集（见 regroup），再按集号映射对到 TMDB 的集：
// 对不上时第二个返回值为假、第三个写明原因（名字、季对不上的不写原因，不是这个订阅的种子）；对上了时第三个是要写进运行记录的
// 说明（剧集组里没有写的集、按默认的季集算的），没有时为空。剧集的年份不参与（综艺常写播出的年份）。
func (mt matcher) matchMapped(m meta.Meta, it v2.TorrentItem) (span, bool, string) {
	if why := mt.otherShow(m, it); why != "" {
		return span{}, false, why
	}
	note := ""
	if mt.grouped() {
		if !mt.sameTitle(m, it) {
			return span{}, false, ""
		}
		if mt.mapper == nil {
			return span{}, false, "读不到剧集组"
		}
		out, r := mt.mapper.regroup(m)
		switch {
		case r.reject != "":
			return span{}, false, r.reject
		case r.other:
			return span{}, false, ""
		}
		m, note = out, r.note
	}
	sp, ok := mt.match(m, it)
	if !ok {
		if cs, why, yes := mt.crossSeason(m, it); yes {
			return cs, true, why
		}
		if note != "" {
			// 剧集组里没有、按默认的季集算又不是这一季的（多半是剧集组还没加上的新的集）：写明，看得出为什么没要
			return sp, false, fmt.Sprintf("%s，不是第 %d 季的", note, mt.sub.Season)
		}
		return sp, false, ""
	}
	if mt.sub.MediaType != models.MediaKindTV || mt.mapper == nil {
		return sp, true, note
	}
	sp, ok, why := mt.mapper.mapEpisodes(m, it.Title, it.Subtitle, sp)
	if ok && why == "" {
		why = note
	}
	return sp, ok, why
}

// crossSeason 认跨季接着编号的种子：有的组把后面的季接着前面的季往下编（第 2 季第 1 集写成 S01E171），追剧给这个组（或者
// 所有组，这个组没有自己的规则时）设了勾着「跨季接着编号」的集号偏移，种子写的是前面的季（只写了集号的当作第 1 季，写明 S00
// 的特别篇不算）、写了集号（不是整季包、多季合集），名字对得上，追剧没选剧集组：按偏移算作这一季的集（见 epoffset），第三个
// 返回值为真，第二个是写进运行记录的说明。偏移以后整段都不到第 1 集的是前面那一季的集，整段都在这一季的总集数以后的是后面的季的
// 集，都不是这个追剧的，不写原因（追后面的季时，前面每一季的种子都会这样）。
func (mt matcher) crossSeason(m meta.Meta, it v2.TorrentItem) (span, string, bool) {
	if mt.sub.MediaType != models.MediaKindTV || mt.grouped() || mt.mapper == nil || m.Episode <= 0 {
		return span{}, "", false
	}
	r, ok := mt.mapper.rule(m.Group)
	if !ok || r.Mode != models.MediaEpisodeRuleOffset {
		return span{}, "", false
	}
	rule := epoffset.Rule{Offset: r.Offset, Cross: r.CrossSeason}
	if !rule.Crosses(m.Season, mt.sub.Season) || m.SeasonEnd > max(m.Season, 1) || (m.Season == 0 && epoffset.Special(it.Title)) {
		return span{}, "", false
	}
	from, to, ok := epoffset.Shift(r.Offset, m.Episode, m.EpisodeEnd)
	if total := mt.total(); !ok || (total > 0 && from > total) || !mt.sameTitle(m, it) {
		return span{}, "", false
	}
	raw, sp := span{Start: m.Episode, End: max(m.EpisodeEnd, m.Episode)}, span{Start: from, End: to}
	written := fmt.Sprintf("标题写的是第 %d 季%s", m.Season, raw.text())
	if m.Season == 0 {
		written = fmt.Sprintf("标题只写了%s（当作第 1 季）", raw.text())
	}
	return sp, fmt.Sprintf("%s，按集号偏移 %+d 算作第 %d 季%s", written, r.Offset, mt.sub.Season, sp.text()), true
}

// total 是这一季的总集数：订阅记的（台账按 TMDB 更新），没有时是 TMDB 列出的最后一集；都不知道时为 0。
func (mt matcher) total() int {
	if mt.sub.TotalEpisodes > 0 {
		return mt.sub.TotalEpisodes
	}
	if mt.mapper == nil || mt.mapper.index == nil {
		return 0
	}
	last := 0
	for n := range mt.mapper.index.numbers {
		last = max(last, n)
	}
	return last
}

// grouped 报告这个追剧选了剧集组（种子里的季集要先换算）。
func (mt matcher) grouped() bool {
	return mt.sub.MediaType == models.MediaKindTV && mt.sub.EpisodeGroupID != ""
}

// mayMatch 是 RSS 交来的种子的快速筛：选了剧集组的追剧只看是不是这部剧（季集要按剧集组换算，评估时再对），其余同 match；
// 跨季接着编号、按偏移算得出这一季的集的（见 crossSeason，要带上这个追剧的集号规则）也放过。
func (mt matcher) mayMatch(m meta.Meta, it v2.TorrentItem) bool {
	if mt.grouped() {
		return mt.sameTitle(m, it)
	}
	if _, ok := mt.match(m, it); ok {
		return true
	}
	_, _, ok := mt.crossSeason(m, it)
	return ok
}

// sameTitle 报告种子是不是这部片：两边都有 IMDb 编号时只看编号，否则解析出的中文名或英文名要和订阅的名字之一相同，
// 并且看不出是另一部同名的剧（见 otherShow）。
func (mt matcher) sameTitle(m meta.Meta, it v2.TorrentItem) bool {
	if imdb := v2.NormalizeIMDbID(it.IMDbID); imdb != "" && mt.sub.IMDbID != "" {
		return strings.EqualFold(imdb, mt.sub.IMDbID)
	}
	return mt.nameHit(m) && mt.otherShow(m, it) == ""
}

// nameHit 报告解析出的中文名或英文名和订阅的名字之一相同。
func (mt matcher) nameHit(m meta.Meta) bool {
	return mt.names[recognize.Normalize(m.NameCN)] || mt.names[recognize.Normalize(m.NameEN)]
}

// otherShow 是名字对上了、却看得出是另一部同名剧集的原因，看不出时为空串。不同的剧英文名相同的不少（《谷雨》2026 与《宿敌》2024
// 都叫 The Silent Storm），只按英文名会对上别的剧。两条同时成立才算另一部：
//   - 副标题解析出了中文名，标题与副标题里却一个这部剧的中文名（包括别名）都没有。只凭这条不够：副标题解析出的中文名
//     常常是分类、活动字样（「动画」「活動置頂220」），所以还要有下一条；
//   - 种子写的年份比这部剧第一季的播出早两年以上（早一年的有写制作年份的）。只看第一季：后面的季的种子常写第一季的年份，
//     订阅存的却是这一季的年份；多季合集写的也是第一季的年份，不看。
//
// 两边都有 IMDb 编号时只看编号（见 sameTitle），这里不判断。
func (mt matcher) otherShow(m meta.Meta, it v2.TorrentItem) string {
	if mt.sub.MediaType != models.MediaKindTV || mt.sub.Season > 1 || mt.sub.Year == 0 || m.Year == 0 || m.NameCN == "" {
		return ""
	}
	if imdb := v2.NormalizeIMDbID(it.IMDbID); imdb != "" && mt.sub.IMDbID != "" {
		return ""
	}
	if m.Year >= mt.sub.Year-1 || m.SeasonEnd > max(m.Season, 1) || !mt.nameHit(m) {
		return ""
	}
	text := recognize.Normalize(it.Title + " " + it.Subtitle)
	han := false
	for n := range mt.names {
		if !hasHan(n) {
			continue
		}
		han = true
		if strings.Contains(text, n) {
			return ""
		}
	}
	if !han {
		return ""
	}
	return fmt.Sprintf("副标题是「%s」（%d），不是这部剧（第一季 %d 年播出）", m.NameCN, m.Year, mt.sub.Year)
}

func hasHan(s string) bool {
	for _, r := range s {
		if unicode.Is(unicode.Han, r) {
			return true
		}
	}
	return false
}

func newMatcher(sub models.MediaSubscription) matcher {
	m := matcher{sub: sub, names: map[string]bool{}}
	for _, n := range append([]string{sub.Title, sub.OriginalTitle}, decodeList(sub.Aliases)...) {
		if k := recognize.Normalize(n); k != "" {
			m.names[k] = true
		}
	}
	return m
}

// match 报告候选种子是不是这个订阅要的，是时返回种子里的集（剧集）：
// 两边都有 IMDb 编号时只看编号；否则解析出的中文名或英文名要和订阅的名字之一相同；电影年份差不超过 1 年，
// 只按名字对时种子要写了年份（同名的电影不同年份的多）；剧集要有季（只写了集的动画当作第 1 季），季对上，
// 要么是整季包要么写了集。
func (mt matcher) match(m meta.Meta, it v2.TorrentItem) (span, bool) {
	byID := v2.NormalizeIMDbID(it.IMDbID) != "" && mt.sub.IMDbID != ""
	if !mt.sameTitle(m, it) {
		return span{}, false
	}
	if mt.sub.MediaType == models.MediaKindMovie {
		if m.Type == meta.TypeTV {
			return span{}, false
		}
		if !byID && m.Year == 0 && mt.sub.Year > 0 {
			return span{}, false
		}
		if m.Year > 0 && mt.sub.Year > 0 && (m.Year-mt.sub.Year > 1 || mt.sub.Year-m.Year > 1) {
			return span{}, false
		}
		return span{}, true
	}
	season, seasonEnd := m.Season, m.SeasonEnd
	if season == 0 && m.Episode > 0 {
		season = 1
	}
	if season == 0 {
		return span{}, false
	}
	if seasonEnd > season {
		if mt.sub.Season < season || mt.sub.Season > seasonEnd {
			return span{}, false
		}
		return span{Whole: true}, true
	}
	if season != mt.sub.Season {
		return span{}, false
	}
	if m.Episode > 0 {
		return span{Start: m.Episode, End: max(m.EpisodeEnd, m.Episode)}, true
	}
	return span{Whole: true}, true
}
