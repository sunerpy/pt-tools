package subscribe

import (
	"context"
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

// offer 是 matchOffer 对一个种子的结果。
type offer struct {
	sp span
	ok bool
	// why：对不上时是原因（名字、季对不上的为空，不是这个订阅的种子）；对上了时是要写进运行记录的说明（剧集组里没有写的集、
	// 按默认的季集算的），没有时为空
	why string
	// note：跨季接着编号的种子是怎么算的（见 crossSeason）。只在用上这个种子（推送、或者推送没成）时写进运行记录：RSS 送来的
	// 这样的种子多是已经有了、还没播的集，每个都留一条记录会把有用的挤掉
	note string
	// n：按每集算体积时的集数，种子里写的几集（集号偏移去掉不到第 1 集的部分以前）；0 时按 sp 算（见 span.count）
	n int
}

// count 是按每集算体积时的集数（total 是这一季的集数）。
func (o offer) count(total int) int {
	if o.n > 0 {
		return o.n
	}
	return o.sp.count(total)
}

// matchMapped 和 match 一样对种子，剧集先按追剧选的剧集组换成 TMDB 默认的季集（见 regroup），再按集号映射对到 TMDB 的集：
// 对不上时第二个返回值为假、第三个写明原因（名字、季对不上的不写原因，不是这个订阅的种子）；对上了时第三个是要写进运行记录的
// 说明（剧集组里没有写的集、按默认的季集算的，跨季接着编号是怎么算的），没有时为空。剧集的年份不参与（综艺常写播出的年份）。
func (mt matcher) matchMapped(m meta.Meta, it v2.TorrentItem) (span, bool, string) {
	o := mt.matchOffer(m, it)
	if o.ok && o.why == "" {
		o.why = o.note
	}
	return o.sp, o.ok, o.why
}

// matchOffer 同 matchMapped，跨季接着编号的说明与按每集算体积的集数另外给（见 offer）。
func (mt matcher) matchOffer(m meta.Meta, it v2.TorrentItem) offer {
	if why := mt.otherShow(m, it); why != "" {
		return offer{why: why}
	}
	note := ""
	if mt.grouped() {
		if !mt.sameTitle(m, it) {
			return offer{}
		}
		if mt.mapper == nil {
			return offer{why: "读不到剧集组"}
		}
		out, r := mt.mapper.regroup(m)
		switch {
		case r.reject != "":
			return offer{why: r.reject}
		case r.other:
			return offer{}
		}
		m, note = out, r.note
	}
	sp, ok := mt.match(m, it)
	if !ok {
		if cs, why, yes := mt.crossSeason(m, it); yes {
			return offer{sp: cs, ok: true, note: why, n: max(m.EpisodeEnd, m.Episode) - m.Episode + 1}
		}
		if note != "" {
			// 剧集组里没有、按默认的季集算又不是这一季的（多半是剧集组还没加上的新的集）：写明，看得出为什么没要
			return offer{sp: sp, why: fmt.Sprintf("%s，不是第 %d 季的", note, mt.sub.Season)}
		}
		return offer{sp: sp}
	}
	if mt.sub.MediaType != models.MediaKindTV || mt.mapper == nil {
		return offer{sp: sp, ok: true, why: note}
	}
	raw := sp
	sp, ok, why := mt.mapper.mapEpisodes(m, it.Title, it.Subtitle, sp)
	if ok && why == "" {
		why = note
	}
	o := offer{sp: sp, ok: ok, why: why}
	// 集号偏移只挪集号、去掉不到第 1 集的部分：种子里还是写的那几集
	if r, has := mt.mapper.rule(m.Group); ok && has && r.Mode == models.MediaEpisodeRuleOffset && !mt.mapper.acrossSeasons(r) && !raw.Whole && raw.Start > 0 {
		o.n = raw.End - raw.Start + 1
	}
	return o
}

// crossSeason 认跨季接着编号的种子：有的组把后面的季接着前面的季往下编（第 2 季第 1 集写成 S01E171），追剧给这个组（或者
// 所有组，这个组没有自己的规则时）设了勾着「跨季接着编号」的集号偏移，种子写的是前面的季（只写了集号的当作第 1 季，标题写明
// S00 的特别篇不算）、写了集号（不是整季包、多季合集），名字对得上，追剧没选剧集组：按偏移算作这一季的集（见 epoffset.Cross），
// 第三个返回值为真，第二个是怎么算的说明。前面那一季自己的集、后面的季的集都不是这个追剧的，不写原因（追后面的季时，前面每一季的
// 种子都会这样）。RSS 的快速筛也用它（那时的映射只有规则，不知道总集数，不按它挡）。
func (mt matcher) crossSeason(m meta.Meta, it v2.TorrentItem) (span, string, bool) {
	if mt.sub.MediaType != models.MediaKindTV || mt.grouped() || m.Episode <= 0 || m.SeasonEnd > max(m.Season, 1) || epoffset.Special(it.Title) {
		return span{}, "", false
	}
	rule, ok := mt.mapper.crossRuleFor(m.Group)
	if !ok {
		return span{}, "", false
	}
	from, to, ok := epoffset.Cross(rule, m.Season, mt.sub.Season, m.Episode, m.EpisodeEnd, mt.mapper.total, mt.mapper.countOf)
	if !ok || !mt.sameTitle(m, it) {
		return span{}, "", false
	}
	raw, sp := span{Start: m.Episode, End: max(m.EpisodeEnd, m.Episode)}, span{Start: from, End: to}
	written := fmt.Sprintf("标题写的是第 %d 季%s", m.Season, raw.text())
	if m.Season == 0 {
		written = fmt.Sprintf("标题只写了%s（当作第 1 季）", raw.text())
	}
	return sp, fmt.Sprintf("%s，按集号偏移 %+d 算作第 %d 季%s", written, rule.Offset, mt.sub.Season, sp.text()), true
}

// crossView 是对种子用的解析结果 m（标题加副标题解析出的）在跨季接着编号时的样子：这个组的规则勾了跨季时，季只看标题里写的。
// 站点常在副标题里写第几季，标题只写了接着编的集号（「[GRP] 某剧 - 25」，副标题「第二季」）：这样的季不算，按只写了集号
// （当作第 1 季）跨季算，和整理入库、按文件认集看到的一样（它们不看副标题）；标题写明 S00 的也不算副标题的季，照样是特别篇。
// 标题自己写了季、没有副标题、没写集号、这个组的规则不跨季时原样返回。
func (s *Service) crossView(ctx context.Context, mt matcher, m meta.Meta, it v2.TorrentItem) meta.Meta {
	if m.Season == 0 || m.Episode <= 0 || strings.TrimSpace(it.Subtitle) == "" {
		return m
	}
	if _, ok := mt.mapper.crossRuleFor(m.Group); !ok {
		return m
	}
	if s.parse(ctx, it.Title, "").Season > 0 {
		return m
	}
	m.Season, m.SeasonEnd = 0, 0
	return m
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
