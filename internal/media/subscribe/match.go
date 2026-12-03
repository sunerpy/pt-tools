package subscribe

import (
	"fmt"
	"strings"
	"unicode"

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
	labeled := 0 // 跨季连续编号的种子标题写的季（见 crossSeason）
	if !ok {
		if raw, season, yes := mt.crossSeason(m, it); yes {
			sp, ok, labeled = raw, true, season
		}
	}
	if !ok {
		if note != "" {
			// 剧集组里没有、按默认的季集算又不是这一季的（多半是剧集组还没加上的新的集）：写明，看得出为什么没要
			return sp, false, fmt.Sprintf("%s，不是第 %d 季的", note, mt.sub.Season)
		}
		return sp, false, ""
	}
	if mt.sub.MediaType != models.MediaKindTV || mt.mapper == nil {
		return sp, true, note
	}
	raw := sp
	sp, ok, why := mt.mapper.mapEpisodes(m, it.Title, it.Subtitle, sp)
	if ok && labeled > 0 {
		r, _ := mt.mapper.rule(m.Group)
		why = fmt.Sprintf("标题写的是第 %d 季%s，按集号偏移 %+d 算作第 %d 季%s", labeled, raw.text(), r.Offset, mt.sub.Season, sp.text())
	}
	if ok && why == "" {
		why = note
	}
	return sp, ok, why
}

// crossCandidate 报告种子可能是跨季连续编号的：有的组把后面的季接着前面的季往下编（第 2 季第 1 集写成 S01E171），追剧给这个组
// （或者所有组）设了集号偏移，种子写的是前面的一季、写了集号（不是整季包、多季合集）。返回标题写的季（只写了集号的当作第 1 季）。
func (mt matcher) crossCandidate(m meta.Meta, it v2.TorrentItem) (int, bool) {
	if mt.sub.MediaType != models.MediaKindTV || mt.grouped() || mt.mapper == nil {
		return 0, false
	}
	if r, ok := mt.mapper.rule(m.Group); !ok || r.Mode != models.MediaEpisodeRuleOffset {
		return 0, false
	}
	season := max(m.Season, 1)
	if m.Episode <= 0 || m.SeasonEnd > season || season >= mt.sub.Season || !mt.sameTitle(m, it) {
		return 0, false
	}
	return season, true
}

// crossSeason 认跨季连续编号的种子（见 crossCandidate）：标题写的集号比它写的那一季在 TMDB 上的集数还大、不可能是那一季的集时，
// 当作这一季的种子，返回标题里的集（偏移在 mapEpisodes 里算，偏移以后不到第 1 集的也在那里不要）。TMDB 的季列表没取到时
// 分不清，照旧不要。
func (mt matcher) crossSeason(m meta.Meta, it v2.TorrentItem) (span, int, bool) {
	season, ok := mt.crossCandidate(m, it)
	if !ok {
		return span{}, 0, false
	}
	if n := mt.mapper.counts[season]; n <= 0 || m.Episode <= n {
		return span{}, 0, false
	}
	return span{Start: m.Episode, End: max(m.EpisodeEnd, m.Episode)}, season, true
}

// grouped 报告这个追剧选了剧集组（种子里的季集要先换算）。
func (mt matcher) grouped() bool {
	return mt.sub.MediaType == models.MediaKindTV && mt.sub.EpisodeGroupID != ""
}

// mayMatch 是 RSS 交来的种子的快速筛：选了剧集组的追剧只看是不是这部剧（季集要按剧集组换算，评估时再对），其余同 match；
// 季对不上、可能是跨季连续编号的（见 crossCandidate，要带上这个追剧的集号规则）也放过，评估时按 TMDB 各季的集数再对。
func (mt matcher) mayMatch(m meta.Meta, it v2.TorrentItem) bool {
	if mt.grouped() {
		return mt.sameTitle(m, it)
	}
	if _, ok := mt.match(m, it); ok {
		return true
	}
	_, ok := mt.crossCandidate(m, it)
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
