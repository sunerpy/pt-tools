// Package epperiod 统一搜索、追剧选集和入库的综艺期号与分段映射。
package epperiod

import (
	"cmp"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/sunerpy/pt-tools/internal/media/tmdb"
)

const (
	Reality = 10764
	Talk    = 10767
)

var (
	periodName  = regexp.MustCompile(`第\s*(\d{1,4})\s*期\s*[（(]?\s*(上|中|下|加更|会员版?|纯享版?)?`)
	placeholder = regexp.MustCompile(`(?i)^\s*(第\s*\d+\s*集|episode\s*\d+)\s*$`)
	partHint    = regexp.MustCompile(`(?i)(?:^|[^a-z0-9])(?:S\d{1,4})?E(\d{1,4})[\s._-]*Part[\s._-]*(\d)(?:[^0-9]|$)`)
	partOrder   = []string{"上", "中", "下", "加更", "会员"}
)

// Parse 识别 S03E01.Part2、E01 Part 2 或「第1期（下）」。数字部分记成 "#2"。
func Parse(s string) (period int, part string) {
	if m := partHint.FindStringSubmatch(s); m != nil {
		period, _ = strconv.Atoi(m[1])
		return period, "#" + m[2]
	}
	return parseName(s)
}

func parseName(s string) (period int, part string) {
	if m := periodName.FindStringSubmatch(s); m != nil {
		period, _ = strconv.Atoi(m[1])
		part = strings.TrimSuffix(m[2], "版")
	}
	return period, part
}

// Index 按期号收集这一季的 TMDB 集号，按上、中、下、加更、会员排序，不假定每期都是两集。
type Index struct {
	Variety   bool
	Periods   map[int][]int
	PartOf    map[int]string
	duplicate map[int]map[string]bool
}

func New(season *tmdb.Season, genres []int) Index {
	ix := Index{Variety: slices.Contains(genres, Reality) || slices.Contains(genres, Talk), Periods: map[int][]int{}, PartOf: map[int]string{}}
	if season == nil {
		return ix
	}
	named, periodic := 0, 0
	for _, e := range season.Episodes {
		if e.Name == "" || placeholder.MatchString(e.Name) {
			continue
		}
		named++
		n, part := parseName(e.Name)
		if n <= 0 || e.Number <= 0 {
			continue
		}
		periodic++
		if slices.ContainsFunc(ix.Periods[n], func(ep int) bool { return ix.PartOf[ep] == part }) {
			if ix.duplicate == nil {
				ix.duplicate = map[int]map[string]bool{}
			}
			if ix.duplicate[n] == nil {
				ix.duplicate[n] = map[string]bool{}
			}
			ix.duplicate[n][part] = true
			continue
		}
		ix.PartOf[e.Number] = part
		ix.Periods[n] = append(ix.Periods[n], e.Number)
	}
	rank := func(ep int) int {
		if i := slices.Index(partOrder, ix.PartOf[ep]); i >= 0 {
			return i
		}
		return len(partOrder)
	}
	for _, eps := range ix.Periods {
		slices.SortFunc(eps, func(a, b int) int { return cmp.Compare(rank(a), rank(b)) })
	}
	ix.Variety = ix.Variety || (named > 0 && periodic*2 >= named)
	return ix
}

// ByPart 按这一期明确的正片分段找 TMDB 集号。只有上、下或上、中、下参与数字 Part 的匹配。
// 不用加更、会员版、纯享版补空位，不把缺失的上段推成下段。中文分段名称可以直接精确匹配。
func (ix Index) ByPart(period int, part string) (int, bool) {
	eps := ix.Periods[period]
	if strings.HasPrefix(part, "#") {
		i, _ := strconv.Atoi(part[1:])
		if i < 1 || i > 3 || i > len(eps) || ix.PartOf[eps[0]] != "上" {
			return 0, false
		}
		if i >= 2 && ix.PartOf[eps[1]] != "中" && ix.PartOf[eps[1]] != "下" {
			return 0, false
		}
		if i == 3 && (ix.PartOf[eps[1]] != "中" || ix.PartOf[eps[2]] != "下") {
			return 0, false
		}
		part = ix.PartOf[eps[i-1]]
	}
	if ix.duplicate[period][part] {
		return 0, false
	}
	for _, n := range eps {
		if ix.PartOf[n] == part {
			return n, true
		}
	}
	return 0, false
}
