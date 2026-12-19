package subscribe

import (
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/sunerpy/pt-tools/internal/media/epgroup"
	"github.com/sunerpy/pt-tools/internal/media/epoffset"
	"github.com/sunerpy/pt-tools/internal/media/meta"
	"github.com/sunerpy/pt-tools/internal/media/tmdb"
	"github.com/sunerpy/pt-tools/models"
)

// 综艺的集号映射：种子标题里的集号常常不是 TMDB 的集号。综艺在 TMDB 上一期常拆成「第1期上」「第1期下」两集，
// 制作组有的按 TMDB 的集号编（E03 = 第2期上），有的写「E01 Part 2」（第1期下），有的写「第1期下」或播出日期。
// 映射的顺序：这个追剧给这个组设的规则 → 写了 Part 或上下的按（期，部分）找 → 写了日期的按播出日期找
// （同一天几集时再按部分分）→ 只有 E{n} 的就是 TMDB 的第 n 集。拿不准时不要这个种子（「集号对不上」）。

// TMDB 的类型：真人秀与脱口秀。
const (
	genreReality = 10764
	genreTalk    = 10767
)

// part 是一期里的部分：上、中、下，加更与会员版排在后面。
var partOrder = []string{"上", "中", "下", "加更", "会员"}

func partRank(p string) int {
	if i := slices.Index(partOrder, p); i >= 0 {
		return i
	}
	return len(partOrder)
}

var (
	// 集名里的「第1期上」「第1期（下）」「第 12 期加更」「第3期会员版」
	periodNameRe = regexp.MustCompile(`第\s*(\d{1,4})\s*期\s*[（(]?\s*(上|中|下|加更|会员版?|纯享版?)?`)
	// 占位的集名「第 5 集」「Episode 5」：不参与期号索引
	placeholderRe = regexp.MustCompile(`(?i)^\s*(第\s*\d+\s*集|episode\s*\d+)\s*$`)
	// 标题里的「E01 Part 2」「E01.Part.2」「E02 part1」
	partHintRe = regexp.MustCompile(`(?i)(?:^|[^a-z0-9])(?:S\d{1,4})?E(\d{1,4})[\s._-]*Part[\s._-]*(\d)(?:[^0-9]|$)`)
	// 标题里的完整日期：20261018、2026.10.18、2026-10-18
	dateHintRe = regexp.MustCompile(`(?:^|[^0-9])(20\d{2})[.\-]?(0[1-9]|1[0-2])[.\-]?(0[1-9]|[12][0-9]|3[01])(?:[^0-9]|$)`)
	// 标题里只有月日的「1018期」
	monthDayHintRe = regexp.MustCompile(`(?:^|[^0-9])(0[1-9]|1[0-2])(0[1-9]|[12][0-9]|3[01])\s*期`)
)

// normPart 把「会员版」「纯享版」规整成会员、纯享。
func normPart(p string) string {
	return strings.TrimSuffix(p, "版")
}

// epHint 是从标题里补充解析出的集号线索（meta.Parse 不认这些写法）。
type epHint struct {
	// period、part：第几期、哪一部分（上中下加更会员；Part n 时是 n 的序号写法 "#n"）
	period int
	part   string
	// periodInSubtitle：期号只在副标题里（标题里没有）
	periodInSubtitle bool
	// date 是完整日期（YYYY-MM-DD），monthDay 是只有月日（MM-DD）
	date, monthDay string
}

func (h epHint) empty() bool { return h.period == 0 && h.date == "" && h.monthDay == "" }

// parseHint 从种子标题（与副标题）里找期号、部分与日期。
func parseHint(title, subtitle string) epHint {
	var h epHint
	for i, s := range []string{title, subtitle} {
		if s == "" {
			continue
		}
		if h.period == 0 {
			if m := partHintRe.FindStringSubmatch(s); m != nil {
				h.period, _ = strconv.Atoi(m[1])
				h.part = "#" + m[2]
			} else if m := periodNameRe.FindStringSubmatch(s); m != nil {
				h.period, _ = strconv.Atoi(m[1])
				h.part = normPart(m[2])
			}
			h.periodInSubtitle = h.period > 0 && i == 1
		}
		if h.date == "" && h.monthDay == "" {
			if m := dateHintRe.FindStringSubmatch(s); m != nil {
				h.date = m[1] + "-" + m[2] + "-" + m[3]
			} else if m := monthDayHintRe.FindStringSubmatch(s); m != nil {
				h.monthDay = m[1] + "-" + m[2]
			}
		}
	}
	return h
}

// periodKey 是（期号，部分）。
type periodKey struct {
	period int
	part   string
}

// episodeIndex 是一季的集号映射用的索引。
type episodeIndex struct {
	variety bool
	// byPeriod：（期号，部分）→ TMDB 集号；periods：期号 → 这一期的各集（按部分排好）
	byPeriod map[periodKey]int
	periods  map[int][]int
	// byDate：播出日期 → 那天播出的集；airOf：集号 → 播出日期（没有日期的不在里面）
	byDate  map[string][]int
	airOf   map[int]string
	partOf  map[int]string
	numbers map[int]bool
}

// newEpisodeIndex 按 TMDB 这一季的集列表建索引。genres 是剧集的类型编号（判断是不是综艺）。
func newEpisodeIndex(season *tmdb.Season, genres []int) *episodeIndex {
	ix := &episodeIndex{
		byPeriod: map[periodKey]int{}, periods: map[int][]int{}, byDate: map[string][]int{}, airOf: map[int]string{}, partOf: map[int]string{},
		numbers: map[int]bool{},
	}
	if season == nil {
		return ix
	}
	named, periodic := 0, 0
	for _, e := range season.Episodes {
		ix.numbers[e.Number] = true
		if e.AirDate != "" {
			ix.byDate[e.AirDate] = append(ix.byDate[e.AirDate], e.Number)
			ix.airOf[e.Number] = e.AirDate
		}
		if e.Name == "" || placeholderRe.MatchString(e.Name) {
			continue
		}
		named++
		m := periodNameRe.FindStringSubmatch(e.Name)
		if m == nil {
			continue
		}
		periodic++
		n, _ := strconv.Atoi(m[1])
		part := normPart(m[2])
		key := periodKey{n, part}
		if _, dup := ix.byPeriod[key]; dup {
			continue
		}
		ix.byPeriod[key] = e.Number
		ix.partOf[e.Number] = part
		ix.periods[n] = append(ix.periods[n], e.Number)
	}
	for n := range ix.periods {
		slices.SortFunc(ix.periods[n], func(a, b int) int { return partRank(ix.partOf[a]) - partRank(ix.partOf[b]) })
	}
	ix.variety = slices.Contains(genres, genreReality) || slices.Contains(genres, genreTalk) || (named > 0 && periodic*2 >= named)
	return ix
}

// byPart 找一期里的一部分：中文的部分直接对；Part n 按这一期的第 n 个部分（上、下……）。
func (ix *episodeIndex) byPart(period int, part string) (int, bool) {
	if strings.HasPrefix(part, "#") {
		i, _ := strconv.Atoi(part[1:])
		eps := ix.periods[period]
		if i < 1 || i > len(eps) {
			return 0, false
		}
		return eps[i-1], true
	}
	n, ok := ix.byPeriod[periodKey{period, part}]
	return n, ok
}

// byDay 找某天播出的集：同一天几集时按部分分（Part n 是那天的第 n 集）。
func (ix *episodeIndex) byDay(date, part string) (int, bool) {
	eps := ix.byDate[date]
	switch {
	case len(eps) == 1 && part == "":
		return eps[0], true
	case len(eps) == 0:
		return 0, false
	}
	sorted := slices.Clone(eps)
	slices.Sort(sorted)
	if strings.HasPrefix(part, "#") {
		i, _ := strconv.Atoi(part[1:])
		if i >= 1 && i <= len(sorted) {
			return sorted[i-1], true
		}
		return 0, false
	}
	for _, n := range sorted {
		if part != "" && ix.partOf[n] == part {
			return n, true
		}
	}
	return 0, false
}

// byMonthDay 找只写了月日的集：这一季里只有一个那样的日期时才算。
func (ix *episodeIndex) byMonthDay(md, part string) (int, bool) {
	var found string
	for d := range ix.byDate {
		if strings.HasSuffix(d, "-"+md) {
			if found != "" {
				return 0, false
			}
			found = d
		}
	}
	if found == "" {
		return 0, false
	}
	return ix.byDay(found, part)
}

// episodeMapper 把种子标题里的集对到 TMDB 的集。
type episodeMapper struct {
	index *episodeIndex
	// rules：制作组（小写，空 = 所有组）→ 规则
	rules map[string]models.MediaEpisodeRule
	// today 是今天（YYYY-MM-DD，和 TMDB 的播出日期比）；为空时不按播出进度判断副标题写错的期号
	today string
	// group 是追剧选的剧集组（见 epgroup.go；没选时为空），season 是追剧的季；groupErr 是读不到剧集组时不要种子的原因
	group    *epgroup.Map
	groupErr string
	season   int
	// packSeason 是种子标题写的季（剧集组里是组）：文件名里只写了集时按它；packGroup 是种子标题的制作组：按文件认集时
	// 先按它选规则（都见 forTorrent）
	packSeason int
	packGroup  string
	// packTitleSeason 是种子标题自己写的季（不看副标题，0 是没写）：跨季接着编号时文件名里没写季的按它（见 fileSpan）。
	// forTorrent 取 m 的季，m 是带副标题解析的时候由 fileMapper 换成只按标题解析的
	packTitleSeason int
	// total 是这一季的总集数（订阅记的，没有时 TMDB 列出的最后一集；0 是不知道）：跨季接着编号的集在它以后的是后面的季的
	total int
	// counts 是 TMDB 上各季的集数（季号 → 集数），追第 3 季以后、有跨季接着编号的规则时才取（见 epoffset.Cross）；取不到时为空
	counts map[int]int
}

func newEpisodeMapper(ix *episodeIndex, rules []models.MediaEpisodeRule) *episodeMapper {
	mp := &episodeMapper{index: ix, rules: map[string]models.MediaEpisodeRule{}}
	for _, r := range rules {
		mp.rules[strings.ToLower(strings.TrimSpace(r.Group))] = r
	}
	return mp
}

// crossRule 报告有没有勾了「跨季接着编号」的集号偏移（mp 为空时没有）。
func (mp *episodeMapper) crossRule() bool {
	if mp == nil {
		return false
	}
	for _, r := range mp.rules {
		if r.Mode == models.MediaEpisodeRuleOffset && r.CrossSeason {
			return true
		}
	}
	return false
}

// countOf 是 TMDB 上第 n 季的集数，不知道时为 0。
func (mp *episodeMapper) countOf(n int) int {
	return mp.counts[n]
}

// acrossSeasons 报告集号偏移规则 r 按跨季接着编号算：勾了跨季、追剧没选剧集组。选了剧集组的追剧上还勾着的（剧集组是后来选的，
// 去掉勾没成）照普通的集号偏移算，按每集算体积也一样。
func (mp *episodeMapper) acrossSeasons(r models.MediaEpisodeRule) bool {
	return mp != nil && r.CrossSeason && !mp.grouped()
}

// crossRuleFor 是 group 的规则能不能跨季接着编号（见 epoffset；选了剧集组的追剧不跨季），能时返回它。
func (mp *episodeMapper) crossRuleFor(group string) (epoffset.Rule, bool) {
	if mp == nil || mp.grouped() {
		return epoffset.Rule{}, false
	}
	r, ok := mp.rule(group)
	if !ok || r.Mode != models.MediaEpisodeRuleOffset || !mp.acrossSeasons(r) {
		return epoffset.Rule{}, false
	}
	return epoffset.Rule{Offset: r.Offset, Cross: true}, true
}

// fileSpan 是种子里一个视频文件对应的这一季的集（m 是文件名解析出的，name 是文件名，sp 是文件名里的集）。规则先按种子标题的组，
// 认不出时按文件名的组（和整理入库一样）。规则勾了跨季接着编号时：写的是前面的季（文件名里没写季时按种子标题自己写的，不看副标题）
// 的按偏移换成这一季的集（见 epoffset.Cross，写明 S00 的不算），写的是别的季、换不出这一季的集的不是这一季的；写的就是这一季的按
// TMDB 的集号。
// 其余同 mapEpisodes。第二个返回值为假时对不出这一季的集。
func (mp *episodeMapper) fileSpan(m meta.Meta, name string, sp span) (span, bool) {
	if mp == nil {
		return sp, true
	}
	if mp.packGroup != "" {
		m.Group = mp.packGroup
	}
	if r, ok := mp.crossRuleFor(m.Group); ok && !sp.Whole && sp.Start > 0 {
		if epoffset.Special(name) {
			return span{}, false
		}
		season := m.Season
		if season == 0 {
			season = mp.packTitleSeason
		}
		if max(season, 1) != mp.season {
			from, to, ok := epoffset.Cross(r, season, mp.season, sp.Start, sp.End, mp.total, mp.countOf)
			if !ok {
				return span{}, false
			}
			return span{Start: from, End: to}, true
		}
	}
	mapped, ok, _ := mp.mapEpisodes(m, name, "", sp)
	return mapped, ok
}

func (mp *episodeMapper) rule(group string) (models.MediaEpisodeRule, bool) {
	if r, ok := mp.rules[strings.ToLower(group)]; ok && group != "" {
		return r, true
	}
	r, ok := mp.rules[""]
	return r, ok
}

// mapEpisodes 把解析出的集（sp 是 meta 给的：E{n} 或整季）对到 TMDB 的集。第二个返回值为假时不要这个种子，第三个是原因。
func (mp *episodeMapper) mapEpisodes(m meta.Meta, title, subtitle string, sp span) (span, bool, string) {
	if mp == nil || mp.index == nil {
		return sp, true, ""
	}
	ix := mp.index
	h := parseHint(title, subtitle)
	one := func(n int) span { return span{Start: n, End: n} }
	if r, ok := mp.rule(m.Group); ok {
		switch r.Mode {
		case models.MediaEpisodeRuleOffset:
			if mp.acrossSeasons(r) {
				// 跨季接着编号的组接着编的集写的是前面的季（见 matcher.crossSeason）；写成这一季的是正常编号的，按 TMDB 的集号
				return sp, true, ""
			}
			switch {
			case sp.Whole && h.empty():
				return sp, true, ""
			case sp.Whole || sp.Start == 0:
				return sp, false, "集号对不上：规则是按偏移算，标题里没有 E 集号"
			}
			// 不到第 1 集的部分去掉（几集一起的种子里有这样的集时，其余的照收）
			from, to, ok := epoffset.Shift(r.Offset, sp.Start, sp.End)
			if !ok {
				return sp, false, fmt.Sprintf("集号对不上：标题写的是%s，加上集号偏移 %+d 以后不到第 1 集", sp.text(), r.Offset)
			}
			return span{Start: from, End: to}, true, ""
		case models.MediaEpisodeRuleTMDB:
			if !h.empty() && (sp.Whole || sp.Start == 0) {
				return sp, false, "集号对不上：规则是按 TMDB 集号算，标题里没有 E 集号"
			}
			return sp, true, ""
		case models.MediaEpisodeRulePeriodPart:
			period, part := h.period, h.part
			if period == 0 && sp.Start > 0 && !sp.Whole && sp.End == sp.Start {
				period = sp.Start
			}
			if period == 0 {
				return sp, false, "集号对不上：规则是按期号算，标题里没有期号"
			}
			if part == "" {
				// 只写了第几期：这一期的几集都在里面
				eps := ix.periods[period]
				if len(eps) == 0 {
					return sp, false, fmt.Sprintf("集号对不上：TMDB 上没有第 %d 期", period)
				}
				return span{Start: slices.Min(eps), End: slices.Max(eps)}, true, ""
			}
			if n, ok := ix.byPart(period, part); ok {
				return one(n), true, ""
			}
			return sp, false, fmt.Sprintf("集号对不上：TMDB 上没有第 %d 期%s", period, partLabel(part))
		case models.MediaEpisodeRuleDate:
			return mp.byDateHint(h, sp)
		}
	}
	// 写了期号与部分的（Part n、第N期上下）：按（期，部分）找
	if h.period > 0 {
		if !ix.variety {
			return sp, false, "集号对不上：标题写的是第几期，TMDB 上这一季不是按期编的"
		}
		// 期号只在副标题里、标题自己写了集号：两边要对得上（副标题是发布的人手写的，常有写错的），对不上的不要。
		// 副标题写错了期号的（见 subtitlePeriodWrong）按标题的集号
		if h.periodInSubtitle && !sp.Whole && sp.Start > 0 {
			if got, ok := mp.byPeriodHint(h); (ok && got == sp) || mp.subtitlePeriodWrong(h, sp) {
				return sp, true, ""
			}
			// 集号映射在标题关键词之前：加包含词收不下这个种子，要设集号规则
			return sp, false, fmt.Sprintf("集号对不上：标题写的是第 %d 集，副标题写的是第 %d 期%s；标题的集号对的话，在集号规则里给%s设「按 TMDB 的集号」（加标题包含词没有用）",
				sp.Start, h.period, partLabel(h.part), ruleTarget(m.Group))
		}
		if h.part == "" {
			eps := ix.periods[h.period]
			switch len(eps) {
			case 0:
				return sp, false, fmt.Sprintf("集号对不上：TMDB 上没有第 %d 期", h.period)
			case 1:
				return one(eps[0]), true, ""
			}
			return span{Start: slices.Min(eps), End: slices.Max(eps)}, true, ""
		}
		if n, ok := ix.byPart(h.period, h.part); ok {
			return one(n), true, ""
		}
		return sp, false, fmt.Sprintf("集号对不上：TMDB 上没有第 %d 期%s", h.period, partLabel(h.part))
	}
	// 写了日期的：按播出日期找
	if h.date != "" || h.monthDay != "" {
		return mp.byDateHint(h, sp)
	}
	return sp, true, ""
}

// subtitlePeriodWrong 报告副标题写的期号是写错了（常见的是把集号写成了期号）：期号只在副标题里、标题写了集号，
// 副标题写的那一期 TMDB 上还没有、按播出进度也还不可能播出。
func (mp *episodeMapper) subtitlePeriodWrong(h epHint, sp span) bool {
	if !h.periodInSubtitle || sp.Whole || sp.Start == 0 {
		return false
	}
	if _, ok := mp.byPeriodHint(h); ok {
		return false
	}
	return mp.periodNotAiredYet(h.period, sp)
}

// titleOverSubtitle 报告这个种子是因为副标题写错了期号才按标题的集号收下的（这个组没有集号规则时才会这样）：
// 推送成功以后给这个组记一条「按 TMDB 的集号」（见 Service.learnTitleNumbering）。
func (mp *episodeMapper) titleOverSubtitle(m meta.Meta, title, subtitle string, sp span) bool {
	if mp == nil || mp.index == nil || !mp.index.variety {
		return false
	}
	if _, ok := mp.rule(m.Group); ok {
		return false
	}
	return mp.subtitlePeriodWrong(parseHint(title, subtitle), sp)
}

// ruleTarget 是提示里设集号规则的对象：认得出制作组时是这个组，认不出时是组名不填的那条（对所有组）。
func ruleTarget(group string) string {
	if group = strings.TrimSpace(group); group == "" {
		return "所有制作组（组名不填）"
	}
	return " " + group + " "
}

// periodNotAiredYet 报告第 period 期按 TMDB 的播出进度还不可能播出，而标题写的那几集已经播出：这一季到今天播出的集数
// 连上一期的第一集都排不到（每期几集见 episodesPerPeriod）。留一期的余量，是因为会员常常提前几天看到、TMDB 的日期也会差几天。
// 不知道今天、标题的集没有播出日期时为假。
func (mp *episodeMapper) periodNotAiredYet(period int, sp span) bool {
	ix := mp.index
	if mp.today == "" || period <= 0 {
		return false
	}
	for n := sp.Start; n <= sp.End; n++ {
		if d, ok := ix.airOf[n]; !ok || d > mp.today {
			return false
		}
	}
	aired := 0
	for _, d := range ix.airOf {
		if d <= mp.today {
			aired++
		}
	}
	return aired < (period-2)*ix.episodesPerPeriod()+1
}

// episodesPerPeriod 是一期有几集：TMDB 已列出的期里最常见的集数，一样多时取少的；最新的那一期不算。TMDB 常常先列出一期的上、
// 下还是占位的集名，有时连着几期都这样，按最少的算会估成一期一集。没列出时当作一集。
func (ix *episodeIndex) episodesPerPeriod() int {
	latest := 0
	for n := range ix.periods {
		latest = max(latest, n)
	}
	counts := map[int]int{}
	for n, eps := range ix.periods {
		if n != latest || len(ix.periods) == 1 {
			counts[len(eps)]++
		}
	}
	per, best := 1, 0
	for size, c := range counts {
		if c > best || (c == best && size < per) {
			per, best = size, c
		}
	}
	return per
}

// byPeriodHint 按（期，部分）找 TMDB 的集：只写了第几期时是这一期的几集。
func (mp *episodeMapper) byPeriodHint(h epHint) (span, bool) {
	if h.part == "" {
		eps := mp.index.periods[h.period]
		if len(eps) == 0 {
			return span{}, false
		}
		return span{Start: slices.Min(eps), End: slices.Max(eps)}, true
	}
	n, ok := mp.index.byPart(h.period, h.part)
	return span{Start: n, End: n}, ok
}

func (mp *episodeMapper) byDateHint(h epHint, sp span) (span, bool, string) {
	ix := mp.index
	var n int
	var ok bool
	switch {
	case h.date != "":
		n, ok = ix.byDay(h.date, h.part)
	case h.monthDay != "":
		n, ok = ix.byMonthDay(h.monthDay, h.part)
	default:
		return sp, false, "集号对不上：规则是按日期算，标题里没有日期"
	}
	if !ok {
		day := h.date
		if day == "" {
			day = h.monthDay
		}
		return sp, false, fmt.Sprintf("集号对不上：TMDB 上找不到 %s 播出的这一集", day)
	}
	return span{Start: n, End: n}, true, ""
}

func partLabel(part string) string {
	if strings.HasPrefix(part, "#") {
		return " Part " + part[1:]
	}
	return part
}
