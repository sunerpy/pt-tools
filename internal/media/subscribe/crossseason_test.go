package subscribe

import (
	"fmt"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/sunerpy/pt-tools/internal/media/epoffset"
	"github.com/sunerpy/pt-tools/internal/media/meta"
	"github.com/sunerpy/pt-tools/internal/media/tmdb"
	"github.com/sunerpy/pt-tools/models"
	v2 "github.com/sunerpy/pt-tools/site/v2"
	"github.com/sunerpy/pt-tools/thirdpart/downloader"
)

// tlouS2Sub 是最后生还者第 2 季的追剧（第 1 季 9 集，第 2 季 3 集）。
func tlouS2Sub() models.MediaSubscription {
	return models.MediaSubscription{
		MediaType: models.MediaKindTV, TMDBID: 100088, Season: 2, Title: "最后生还者", OriginalTitle: "The Last of Us",
		Year: 2025, TotalEpisodes: 3,
	}
}

// crossMapper 是第 2 季的集号映射：TMDB 上第 2 季 3 集，加上给的规则（追的季与总集数同 mapperFor 给的）。
func crossMapper(rules ...models.MediaEpisodeRule) *episodeMapper {
	se := &tmdb.Season{Number: 2, Episodes: []tmdb.Episode{{Number: 1}, {Number: 2}, {Number: 3}}}
	mp := newEpisodeMapper(newEpisodeIndex(se, nil), rules)
	mp.season, mp.total = 2, 3
	return mp
}

func crossTitle(sub models.MediaSubscription, mp *episodeMapper, title string) (span, bool, string) {
	return newMatcher(sub).withMapper(mp).matchMapped(meta.Parse(title, ""), v2.TorrentItem{Title: title})
}

func crossTitleSub(sub models.MediaSubscription, mp *episodeMapper, title, subtitle string) (span, bool, string) {
	return newMatcher(sub).withMapper(mp).matchMapped(meta.Parse(title, subtitle), v2.TorrentItem{Title: title, Subtitle: subtitle})
}

// searchedKeywords 是主动搜索搜过的关键字（按顺序）。
func searchedKeywords(e *env) []string {
	e.search.mu.Lock()
	defer e.search.mu.Unlock()
	var out []string
	for _, q := range e.search.queries {
		out = append(out, q.Keyword)
	}
	return out
}

func offsetRule(group string, offset int, cross bool) models.MediaEpisodeRule {
	return models.MediaEpisodeRule{Group: group, Mode: models.MediaEpisodeRuleOffset, Offset: offset, CrossSeason: cross}
}

// 跨季接着编号：有的组把第 2 季接着第 1 季往下编（第 2 季第 1 集写成 S01E10）。给这个组设勾着「跨季接着编号」的集号偏移 -9 以后，
// 写的是第 1 季、按偏移算得出第 2 季的集的种子算作第 2 季的集；算出来不到第 1 集（第 1 季自己的集）、在这一季的总集数以后
// （后面的季的集）的不是这个追剧的种子，不写原因。
func TestCrossSeasonOffset(t *testing.T) {
	grp := offsetRule("GRP", -9, true)
	cases := []struct {
		name  string
		rules []models.MediaEpisodeRule
		title string
		ok    bool
		sp    span
		why   string
	}{
		{
			"第 1 季的集号接着往下编",
			[]models.MediaEpisodeRule{grp},
			"The.Last.of.Us.S01E10.1080p.WEB-DL-GRP", true,
			span{Start: 1, End: 1},
			"标题写的是第 1 季第 10 集，按集号偏移 -9 算作第 2 季第 1 集",
		},
		{
			"几集一起",
			[]models.MediaEpisodeRule{grp},
			"The.Last.of.Us.S01E10-E11.1080p.WEB-DL-GRP", true,
			span{Start: 1, End: 2},
			"标题写的是第 1 季第 10–11 集，按集号偏移 -9 算作第 2 季第 1–2 集",
		},
		{
			"跨过第 1 集的保留第 1 集以后的部分",
			[]models.MediaEpisodeRule{grp},
			"The.Last.of.Us.S01E08-E11.1080p.WEB-DL-GRP", true,
			span{Start: 1, End: 2},
			"标题写的是第 1 季第 8–11 集，按集号偏移 -9 算作第 2 季第 1–2 集",
		},
		{
			"只写了集号（当作第 1 季）",
			[]models.MediaEpisodeRule{grp},
			"The.Last.of.Us.E11.1080p.WEB-DL-GRP", true,
			span{Start: 2, End: 2},
			"标题只写了第 11 集（当作第 1 季），按集号偏移 -9 算作第 2 季第 2 集",
		},
		{
			"组名不填的规则对所有组",
			[]models.MediaEpisodeRule{offsetRule("", -9, true)},
			"The.Last.of.Us.S01E10.1080p.WEB-DL-OTHER", true,
			span{Start: 1, End: 1},
			"标题写的是第 1 季第 10 集，按集号偏移 -9 算作第 2 季第 1 集",
		},
		{
			"超过总集数的部分照收（台账只要这一季的集）",
			[]models.MediaEpisodeRule{grp},
			"The.Last.of.Us.S01E12-E13.1080p.WEB-DL-GRP", true,
			span{Start: 3, End: 4},
			"标题写的是第 1 季第 12–13 集，按集号偏移 -9 算作第 2 季第 3–4 集",
		},
		// 下面这些不是这一季的种子：不写原因
		{"真的是第 1 季的集", []models.MediaEpisodeRule{grp}, "The.Last.of.Us.S01E05.1080p.WEB-DL-GRP", false, span{}, ""},
		{"第 1 季的最后一集", []models.MediaEpisodeRule{grp}, "The.Last.of.Us.S01E09.1080p.WEB-DL-GRP", false, span{}, ""},
		{"整段都在这一季的总集数以后（后面的季）", []models.MediaEpisodeRule{grp}, "The.Last.of.Us.S01E13.1080p.WEB-DL-GRP", false, span{}, ""},
		{"写明 S00 的特别篇", []models.MediaEpisodeRule{offsetRule("", -9, true)}, "The.Last.of.Us.S00E10.Making.Of.1080p.WEB-DL-OTHER", false, span{}, ""},
		{"动画只写集号", []models.MediaEpisodeRule{grp}, "[GRP] The Last of Us - 10 [1080p]", true, span{Start: 1, End: 1}, "标题只写了第 10 集（当作第 1 季），按集号偏移 -9 算作第 2 季第 1 集"},
		{"动画只写集号（第 1 季的）", []models.MediaEpisodeRule{grp}, "[GRP] The Last of Us - 09 [1080p]", false, span{}, ""},
		{"规则的组名带空格、大小写不同", []models.MediaEpisodeRule{offsetRule(" grp ", -9, true)}, "The.Last.of.Us.S01E10.1080p.WEB-DL-GRP", true, span{Start: 1, End: 1}, "标题写的是第 1 季第 10 集，按集号偏移 -9 算作第 2 季第 1 集"},
		{"中文写的季集", []models.MediaEpisodeRule{offsetRule("", -9, true)}, "最后生还者 第1季 第10集 1080p", true, span{Start: 1, End: 1}, "标题写的是第 1 季第 10 集，按集号偏移 -9 算作第 2 季第 1 集"},
		{"没勾跨季", []models.MediaEpisodeRule{offsetRule("GRP", -9, false)}, "The.Last.of.Us.S01E10.1080p.WEB-DL-GRP", false, span{}, ""},
		{"正的偏移不跨季", []models.MediaEpisodeRule{offsetRule("GRP", 1, true)}, "The.Last.of.Us.S01E10.1080p.WEB-DL-GRP", false, span{}, ""},
		{"别的组不受这条规则影响", []models.MediaEpisodeRule{grp}, "The.Last.of.Us.S01E10.1080p.WEB-DL-OTHER", false, span{}, ""},
		{
			"这个组自己的规则不是偏移",
			[]models.MediaEpisodeRule{offsetRule("", -9, true), {Group: "GRP", Mode: models.MediaEpisodeRuleTMDB}},
			"The.Last.of.Us.S01E10.1080p.WEB-DL-GRP", false,
			span{},
			"",
		},
		{"没有规则", nil, "The.Last.of.Us.S01E10.1080p.WEB-DL-GRP", false, span{}, ""},
		{
			"不是集号偏移的规则不跨季（库里有跨季的标记也不算）",
			[]models.MediaEpisodeRule{{Group: "GRP", Mode: models.MediaEpisodeRuleTMDB, Offset: -9, CrossSeason: true}},
			"The.Last.of.Us.S01E10.1080p.WEB-DL-GRP", false,
			span{},
			"",
		},
		{"后面的季", []models.MediaEpisodeRule{grp}, "The.Last.of.Us.S03E10.1080p.WEB-DL-GRP", false, span{}, ""},
		{"整季包", []models.MediaEpisodeRule{grp}, "The.Last.of.Us.S01.1080p.WEB-DL-GRP", false, span{}, ""},
		{"别的剧", []models.MediaEpisodeRule{grp}, "Another.Show.S01E10.1080p.WEB-DL-GRP", false, span{}, ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			sp, ok, why := crossTitle(tlouS2Sub(), crossMapper(c.rules...), c.title)
			assert.Equal(t, c.ok, ok)
			assert.Equal(t, c.why, why)
			if c.ok {
				assert.Equal(t, c.sp, sp)
			}
		})
	}

	// 不知道这一季有几集时不按总集数挡
	mp := crossMapper(grp)
	mp.total = 0
	sp, ok, _ := crossTitle(tlouS2Sub(), mp, "The.Last.of.Us.S01E13.1080p.WEB-DL-GRP")
	assert.True(t, ok)
	assert.Equal(t, span{Start: 4, End: 4}, sp)

	// 标题写明 S00、副标题写了「第一季」（季按副标题解析成第 1 季）：特别篇照样不跨季
	_, ok, why := crossTitleSub(tlouS2Sub(), crossMapper(offsetRule("", -9, true)), "The.Last.of.Us.S00E10.Making.Of.1080p.WEB-DL-GRP", "最后生还者 第一季 幕后特辑")
	assert.False(t, ok)
	assert.Empty(t, why)

	// 按每集算体积的集数是种子里写的几集（跨季时去掉不到第 1 集的部分以前）
	o := newMatcher(tlouS2Sub()).withMapper(crossMapper(grp)).matchOffer(meta.Parse("The.Last.of.Us.S01E08-E11.1080p.WEB-DL-GRP", ""), v2.TorrentItem{Title: "The.Last.of.Us.S01E08-E11.1080p.WEB-DL-GRP"})
	require.True(t, o.ok)
	assert.Equal(t, span{Start: 1, End: 2}, o.sp)
	assert.Equal(t, 4, o.count(3))
	assert.Empty(t, o.why, "跨季的说明另外给，推送时才写进运行记录")
	assert.Equal(t, "标题写的是第 1 季第 8–11 集，按集号偏移 -9 算作第 2 季第 1–2 集", o.note)
}

// 追第 3 季、这个组从第 2 季才接着编（第 3 季第 1 集写成 S02E13，偏移是第 2 季的 12 集）：写的是第 1 季的集号在 TMDB 上第 1 季的
// 集数以内的，是第 1 季自己的集，不按偏移算；写的是第 2 季（早一季）的照偏移算。TMDB 的季列表没取到时照偏移算。
func TestCrossSeasonEarlierSeasons(t *testing.T) {
	sub := tlouS2Sub()
	sub.Season, sub.TotalEpisodes = 3, 12
	var eps []tmdb.Episode
	for n := 1; n <= 12; n++ {
		eps = append(eps, tmdb.Episode{Number: n})
	}
	mapper := func(counts map[int]int) *episodeMapper {
		mp := newEpisodeMapper(newEpisodeIndex(&tmdb.Season{Number: 3, Episodes: eps}, nil), []models.MediaEpisodeRule{offsetRule("", -12, true)})
		mp.season, mp.total, mp.counts = 3, 12, counts
		return mp
	}
	counts := map[int]int{1: 24, 2: 12}
	sp, ok, why := crossTitle(sub, mapper(counts), "The.Last.of.Us.S02E13.1080p.WEB-DL-GRP")
	require.True(t, ok, why)
	assert.Equal(t, span{Start: 1, End: 1}, sp)
	_, ok, why = crossTitle(sub, mapper(counts), "The.Last.of.Us.S01E13.1080p.WEB-DL-OTHER")
	assert.False(t, ok, "第 1 季有 24 集，S01E13 是第 1 季自己的集")
	assert.Empty(t, why)
	sp, ok, _ = crossTitle(sub, mapper(nil), "The.Last.of.Us.S01E13.1080p.WEB-DL-OTHER")
	assert.True(t, ok, "不知道第 1 季有几集")
	assert.Equal(t, span{Start: 1, End: 1}, sp)
}

// 写的就是这一季的种子照常按偏移算：不到第 1 集的部分去掉（几集一起的种子照收，1.3.0 会算成第 0 集），整段都不到第 1 集时不要、
// 写明原因（以前会算成第 -8 集、什么集都对不上）。规则勾了跨季接着编号时，写成这一季的是正常编号的集，按 TMDB 的集号。
func TestSameSeasonOffset(t *testing.T) {
	sp, ok, why := crossTitle(tlouS2Sub(), crossMapper(offsetRule("GRP", 1, false)), "The.Last.of.Us.S02E01.1080p.WEB-DL-GRP")
	require.True(t, ok, why)
	assert.Equal(t, span{Start: 2, End: 2}, sp)

	title := "The.Last.of.Us.S02E01-E04.1080p.WEB-DL-GRP"
	o := newMatcher(tlouS2Sub()).withMapper(crossMapper(offsetRule("GRP", -1, false))).matchOffer(meta.Parse(title, ""), v2.TorrentItem{Title: title})
	require.True(t, o.ok, o.why)
	assert.Equal(t, span{Start: 1, End: 3}, o.sp, "第 1 集是先导片（TMDB 上没有），其余的照收")
	assert.Equal(t, 4, o.count(3), "按每集算体积时还是种子里的 4 集")

	_, ok, why = crossTitle(tlouS2Sub(), crossMapper(offsetRule("GRP", -9, false)), "The.Last.of.Us.S02E01.1080p.WEB-DL-GRP")
	assert.False(t, ok)
	assert.Equal(t, "集号对不上：标题写的是第 1 集，加上集号偏移 -9 以后不到第 1 集", why)
	_, ok, why = crossTitle(tlouS2Sub(), crossMapper(offsetRule("GRP", -9, false)), "The.Last.of.Us.S02E01-E02.1080p.WEB-DL-GRP")
	assert.False(t, ok)
	assert.Equal(t, "集号对不上：标题写的是第 1–2 集，加上集号偏移 -9 以后不到第 1 集", why)

	// 跨季接着编号的组写成这一季的：正常编号，不按偏移算
	sp, ok, why = crossTitle(tlouS2Sub(), crossMapper(offsetRule("GRP", -9, true)), "The.Last.of.Us.S02E01.1080p.WEB-DL-GRP")
	require.True(t, ok, why)
	assert.Equal(t, span{Start: 1, End: 1}, sp)
	assert.Empty(t, why)
	sp, ok, _ = crossTitle(tlouS2Sub(), crossMapper(offsetRule("GRP", -9, true)), "The.Last.of.Us.S02.1080p.WEB-DL-GRP")
	require.True(t, ok)
	assert.Equal(t, span{Whole: true}, sp)
}

// RSS 的快速筛：季对不上的种子，这个组有勾着跨季的偏移、按偏移算得出这一季的集时才放过（不用读 TMDB，不看总集数）。
func TestCrossSeasonMayMatch(t *testing.T) {
	grp := offsetRule("GRP", -9, true)
	may := func(rules []models.MediaEpisodeRule, title string) bool {
		mt := newMatcher(tlouS2Sub())
		if len(rules) > 0 {
			mt = mt.withMapper(newEpisodeMapper(nil, rules))
		}
		return mt.mayMatch(meta.Parse(title, ""), v2.TorrentItem{Title: title})
	}
	assert.True(t, may([]models.MediaEpisodeRule{grp}, "The.Last.of.Us.S01E10.1080p.WEB-DL-GRP"))
	assert.True(t, may([]models.MediaEpisodeRule{grp}, "The.Last.of.Us.E11.1080p.WEB-DL-GRP"))
	assert.True(t, may(nil, "The.Last.of.Us.S02E01.1080p.WEB-DL-GRP"), "这一季的照常放过")
	assert.False(t, may([]models.MediaEpisodeRule{grp}, "The.Last.of.Us.S01E05.1080p.WEB-DL-GRP"), "第 1 季自己的集")
	assert.True(t, may([]models.MediaEpisodeRule{grp}, "The.Last.of.Us.S01E13.1080p.WEB-DL-GRP"),
		"快速筛不按总集数挡（库里记的可能还是 TMDB 加上新的一集以前的），评估时再挡")
	assert.False(t, may(nil, "The.Last.of.Us.S01E10.1080p.WEB-DL-GRP"), "没有规则时季对不上就不要")
	assert.False(t, may([]models.MediaEpisodeRule{offsetRule("GRP", -9, false)}, "The.Last.of.Us.S01E10.1080p.WEB-DL-GRP"), "没勾跨季")
	assert.False(t, may([]models.MediaEpisodeRule{grp}, "The.Last.of.Us.S01E10.1080p.WEB-DL-OTHER"), "别的组")
	assert.False(t, may([]models.MediaEpisodeRule{grp}, "The.Last.of.Us.S03E10.1080p.WEB-DL-GRP"), "后面的季")
	assert.False(t, may([]models.MediaEpisodeRule{grp}, "The.Last.of.Us.S01.1080p.WEB-DL-GRP"), "整季包")
	assert.False(t, may([]models.MediaEpisodeRule{offsetRule("", -9, true)}, "The.Last.of.Us.S00E10.1080p.WEB-DL-GRP"), "特别篇")
	assert.False(t, may([]models.MediaEpisodeRule{grp}, "Another.Show.S01E10.1080p.WEB-DL-GRP"), "别的剧")
}

// 多季合集与选了剧集组的追剧都不跨季：合集写的季是个范围；剧集组自己换算季集，再按偏移跨季就换算了两次。
func TestCrossSeasonExclusions(t *testing.T) {
	grp := offsetRule("GRP", -9, true)
	_, _, ok := newMatcher(tlouS2Sub()).withMapper(crossMapper(grp)).crossSeason(
		meta.Meta{NameEN: "The Last of Us", Season: 1, SeasonEnd: 2, Episode: 10, Group: "GRP"}, v2.TorrentItem{},
	)
	assert.False(t, ok, "多季合集（标题解析不出季的范围加集号，这里直接给）")

	// 剧集组里没有第 13 集：照默认的季集是第 1 季第 13 集，按跨季的偏移 -12 本来算得出第 2 季第 1 集，选了剧集组时不这样算
	mp := groupMapper(t, absoluteGroup(), 2, 1, 2, 3)
	mp.rules = map[string]models.MediaEpisodeRule{"grp": offsetRule("GRP", -12, true)}
	sub := tlouS2Sub()
	sub.EpisodeGroupID = tlouAbsolute
	title := "The.Last.of.Us.E13.1080p.WEB-DL-GRP"
	_, ok, why := newMatcher(sub).withMapper(mp).matchMapped(meta.Parse(title, ""), v2.TorrentItem{Title: title})
	assert.False(t, ok, "剧集组里没有的集按默认的季集算，不是第 2 季的")
	assert.Contains(t, why, "不是第 2 季的")
}

// 跨季接着编号只能和小于 0 的集号偏移一起用，追第 1 季不能勾；别的方式的规则不记这一项。
func TestCrossSeasonRule(t *testing.T) {
	e := newEnv(t)
	e.tmdb.set("/3/tv/100088", tlouFull())
	in := SubscriptionInput{MediaType: models.MediaKindTV, TMDBID: 100088, Season: 2}
	FollowDefaults(&in)
	sub := e.sub(in)
	rules, err := e.svc.SaveEpisodeRule(e.ctx, sub.ID, EpisodeRuleInput{Group: "GRP", Mode: models.MediaEpisodeRuleOffset, Offset: -9, CrossSeason: true})
	require.NoError(t, err)
	require.Len(t, rules, 1)
	assert.True(t, rules[0].CrossSeason)
	assert.Contains(t, runSteps(e, sub.ID), "设了集号规则：GRP 按 集号偏移 -9（跨季接着编号）")

	rules, err = e.svc.SaveEpisodeRule(e.ctx, sub.ID, EpisodeRuleInput{Group: "GRP", Mode: models.MediaEpisodeRuleOffset, Offset: -8})
	require.NoError(t, err)
	require.Len(t, rules, 1, "同一个组替换")
	assert.False(t, rules[0].CrossSeason, "替换时跨季跟着这次的")
	assert.Equal(t, -8, rules[0].Offset)

	rules, err = e.svc.SaveEpisodeRule(e.ctx, sub.ID, EpisodeRuleInput{Group: "GRP", Mode: models.MediaEpisodeRuleTMDB, Offset: -9, CrossSeason: true})
	require.NoError(t, err)
	assert.False(t, rules[0].CrossSeason, "不是集号偏移的规则不记跨季")
	assert.Zero(t, rules[0].Offset)

	_, err = e.svc.SaveEpisodeRule(e.ctx, sub.ID, EpisodeRuleInput{Group: "GRP", Mode: models.MediaEpisodeRuleOffset, Offset: 1, CrossSeason: true})
	require.ErrorIs(t, err, ErrInvalid)
	assert.Contains(t, err.Error(), "跨季接着编号的偏移要小于 0")

	s1 := models.MediaSubscription{MediaType: models.MediaKindTV, TMDBID: 100088, Season: 1, Title: "最后生还者", Status: models.MediaSubActive}
	require.NoError(t, e.db.Create(&s1).Error)
	_, err = e.svc.SaveEpisodeRule(e.ctx, s1.ID, EpisodeRuleInput{Mode: models.MediaEpisodeRuleOffset, Offset: -9, CrossSeason: true})
	require.ErrorIs(t, err, ErrInvalid)
	assert.Contains(t, err.Error(), "追第 1 季不能勾跨季接着编号")
}

// 端到端：第 2 季的追剧，给 GRP 设跨季接着编号的集号偏移 -9。主动搜索也搜不带季的英文名，搜到的 S01E10 推成第 2 季第 1 集，
// 运行记录写明是怎么算的；RSS 送来的 S01E11 推成第 2 集；真的是第 1 季的 S01E05 不要、也不留记录。整理入库按同一条规则记成
// 第 2 季的集以后，台账认得出，不再推同一集的别的版本。
func TestCrossSeasonFollow(t *testing.T) {
	e := newEnv(t)
	e.tmdb.set("/3/tv/100088", tlouFull())
	e.enable(nil)
	in := SubscriptionInput{MediaType: models.MediaKindTV, TMDBID: 100088, Season: 2}
	FollowDefaults(&in)
	sub := e.sub(in)
	_, err := e.svc.SaveEpisodeRule(e.ctx, sub.ID, EpisodeRuleInput{Group: "GRP", Mode: models.MediaEpisodeRuleOffset, Offset: -9, CrossSeason: true, Note: "第 2 季接着第 1 季编"})
	require.NoError(t, err)

	e.search.set(e.item("hdsky", "301", "The.Last.of.Us.S01E10.1080p.WEB-DL.H264-GRP", "", 2, 10))
	msg, err := e.svc.SearchNow(e.ctx, sub.ID)
	require.NoError(t, err)
	assert.Equal(t, []string{"301"}, pushedIDs(e), msg)
	assert.Equal(t, []string{"The Last of Us S02", "The Last of Us", "最后生还者"}, searchedKeywords(e), "英文名再搜一次不带季的")
	links := e.linked(sub.ID)
	require.Len(t, links, 1)
	assert.Equal(t, 1, links[0].Episode)
	assert.Contains(t, runSteps(e, sub.ID), "info:The.Last.of.Us.S01E10.1080p.WEB-DL.H264-GRP：标题写的是第 1 季第 10 集，按集号偏移 -9 算作第 2 季第 1 集")

	runs := len(e.runs(sub.ID))
	e.svc.considerOffer(e.ctx, Candidate{Site: "hdsky", Item: e.item("hdsky", "302", "The.Last.of.Us.S01E05.1080p.WEB-DL.H264-GRP", "", 2, 10), From: fromRSS, SeenAt: e.Now()})
	assert.Equal(t, []string{"301"}, pushedIDs(e), "第 1 季自己的集不要")
	assert.Len(t, e.runs(sub.ID), runs, "不是这个追剧的种子，不留记录")
	e.svc.considerOffer(e.ctx, Candidate{Site: "hdsky", Item: e.item("hdsky", "303", "The.Last.of.Us.S01E11.1080p.WEB-DL.H264-GRP", "", 2, 10), From: fromRSS, SeenAt: e.Now()})
	assert.Equal(t, []string{"301", "303"}, pushedIDs(e))
	eps := map[string]int{}
	for _, l := range e.linked(sub.ID) {
		eps[l.TorrentID] = l.Episode
	}
	assert.Equal(t, map[string]int{"301": 1, "303": 2}, eps)
	assert.Empty(t, e.ledger(sub).missing, "第 1、2 集都在下载（第 3 集还没播）")

	// 整理入库问到的是追剧的季与这条规则（按它把 S01E10 记成 S02E01，见 organize 的 TestOrganizeCrossSeasonOffset）
	hint, found, err := e.svc.MediaFor(e.ctx, 1, e.hashOf("301"))
	require.NoError(t, err)
	require.True(t, found)
	require.Len(t, hint.Follows, 1)
	assert.Equal(t, 2, hint.Follows[0].Season)
	assert.Equal(t, "The.Last.of.Us.S01E10.1080p.WEB-DL.H264-GRP", hint.Follows[0].Title, "对种子用的标题一起回：整理按它选规则")
	r, ok := hint.Follows[0].Offsets.For("GRP")
	require.True(t, ok)
	assert.Equal(t, -9, r.Offset)
	assert.True(t, r.Cross)
	e.organized(e.hashOf("301"), models.MediaKindTV, 100088, 2, 1, "/lib/tlou/Season 2/S02E01.mkv")
	e.svc.refreshHash(e.ctx, e.hashOf("301"))
	e.search.set(e.item("mteam", "304", "The.Last.of.Us.S01E10.2160p.WEB-DL.H265-GRP", "", 4, 10))
	_, err = e.svc.SearchNow(e.ctx, sub.ID)
	require.NoError(t, err)
	assert.Equal(t, []string{"301", "303"}, pushedIDs(e), "第 1 集已经入库：不再推别的版本")
}

// 条目搜索里每集的情况：带这个条目的推送记录按追剧现在的集号规则对集，和对种子一样——跨季接着编号的 S01E11 标成第 2 集，这个组
// 写成这一季的 S02E01 按正常编号是第 1 集；按规则对不出集的不标（YY 没勾跨季，S02E03 按偏移 -9 不到第 1 集：以前退回标题里的
// 集号，把第 3 集标成在下载）。
func TestSearchMediaEpisodesOffset(t *testing.T) {
	e := newEnv(t)
	in := SubscriptionInput{MediaType: models.MediaKindTV, TMDBID: 100088, Season: 2}
	FollowDefaults(&in)
	sub := e.sub(in)
	for _, r := range []EpisodeRuleInput{
		{Group: "XX", Mode: models.MediaEpisodeRuleOffset, Offset: -9, CrossSeason: true},
		{Group: "YY", Mode: models.MediaEpisodeRuleOffset, Offset: -9},
	} {
		_, err := e.svc.SaveEpisodeRule(e.ctx, sub.ID, r)
		require.NoError(t, err)
	}
	pushed := true
	for i, title := range []string{"The.Last.of.Us.S02E01.1080p.WEB-DL-XX", "The.Last.of.Us.S01E11.1080p.WEB-DL-XX", "The.Last.of.Us.S02E03.1080p.WEB-DL-YY"} {
		h := fmt.Sprintf("pushed%d", i)
		require.NoError(t, e.db.Create(&models.TorrentInfo{
			SiteName: "ourbits", TorrentID: fmt.Sprint(90 + i), TorrentHash: &h, Title: title, IsPushed: &pushed,
			MediaType: models.MediaKindTV, TMDBID: 100088, MediaSeason: 2,
		}).Error)
	}
	res := e.searchMedia(MediaSearchInput{MediaType: models.MediaKindTV, TMDBID: 100088, Season: 2})
	require.Len(t, res.Episodes, 3)
	assert.Equal(t, models.MediaEpisodeDownloading, res.Episodes[0].State, "S02E01-XX：正常编号的第 1 集")
	assert.Equal(t, models.MediaEpisodeDownloading, res.Episodes[1].State, "S01E11-XX：跨季接着编号，是第 2 集")
	assert.NotEqual(t, models.MediaEpisodeDownloading, res.Episodes[2].State, "S02E03-YY 按偏移对不出集")
	assert.Equal(t, []string{"The Last of Us S02", "The Last of Us", "最后生还者"}, res.Keywords, "跨季接着编号：英文名再搜一次不带季的")
}

// crossFollow 建最后生还者第 2 季的追剧（第 2 季 3 集都已播出），给 GRP 设勾着跨季的偏移 -9。
func crossFollow(t *testing.T) (*env, *models.MediaSubscription) {
	t.Helper()
	e := newEnv(t)
	e.tmdb.set("/3/tv/100088", tlouFull())
	e.tmdb.set("/3/tv/100088/season/2", `{"season_number":2,"air_date":"2025-04-13","episodes":[
		{"episode_number":1,"name":"未来","air_date":"2025-04-13"},{"episode_number":2,"name":"穿越","air_date":"2025-04-20"},
		{"episode_number":3,"name":"路","air_date":"2025-04-27"}]}`)
	e.enable(nil)
	in := SubscriptionInput{MediaType: models.MediaKindTV, TMDBID: 100088, Season: 2}
	FollowDefaults(&in)
	sub := e.sub(in)
	_, err := e.svc.SaveEpisodeRule(e.ctx, sub.ID, EpisodeRuleInput{Group: "GRP", Mode: models.MediaEpisodeRuleOffset, Offset: -9, CrossSeason: true})
	require.NoError(t, err)
	return e, sub
}

// crossPack 把一个多文件种子放上站点与下载器，搜索结果只有它；返回 info hash。
func crossPack(e *env, id, name string, files ...string) string {
	it := e.item("hdsky", id, name, "", 8, 10)
	e.site.files[id] = packBytes(name, files...)
	h := e.hashOf(id)
	var list []downloader.TorrentFile
	for i, f := range files {
		list = append(list, downloader.TorrentFile{Index: i, Name: name + "/" + f, Priority: 1})
	}
	e.dl.setFiles(h, list...)
	e.search.set(it)
	return h
}

// 按文件认集（推送时只下缺的集、认领、再推）和对种子、整理入库用同一套：规则先按种子标题的组（文件名里没写组时也是 GRP 的规则），
// 写的是第 1 季的按偏移换成第 2 季的集，第 1 季自己的集、写明 S00 的特别篇不是这一季的，写成第 2 季的是正常编号的集。
func TestCrossSeasonPackFiles(t *testing.T) {
	e, sub := crossFollow(t)
	name := "The.Last.of.Us.S01E09-E12.1080p.WEB-DL-GRP"
	files := []string{
		"The.Last.of.Us.S01E09.1080p.WEB-DL-GRP.mkv", "The.Last.of.Us.S01E10-E11.1080p.WEB-DL-GRP.mkv", "The.Last.of.Us.E12.1080p.mkv",
		"The.Last.of.Us.S00E12.1080p.WEB-DL-GRP.mkv", "The.Last.of.Us.S02E05.1080p.WEB-DL-GRP.mkv",
	}
	mp := e.svc.fileMapper(e.ctx, sub, meta.Parse(name, ""), name)
	got := map[string][]int{}
	for _, f := range files {
		eps, video := e.svc.videoEpisodes(e.ctx, mp, name+"/"+f)
		require.True(t, video)
		got[f] = eps
	}
	assert.Equal(t, map[string][]int{
		"The.Last.of.Us.S01E09.1080p.WEB-DL-GRP.mkv":     nil,
		"The.Last.of.Us.S01E10-E11.1080p.WEB-DL-GRP.mkv": {1, 2},
		"The.Last.of.Us.E12.1080p.mkv":                   {3},
		"The.Last.of.Us.S00E12.1080p.WEB-DL-GRP.mkv":     nil,
		"The.Last.of.Us.S02E05.1080p.WEB-DL-GRP.mkv":     {5},
	}, got)

	// 种子标题写的是第 2 季、文件名只写了集号：是这个组正常编号的第 2 季的集，按 TMDB 的集号
	name3 := "The.Last.of.Us.S02E02-E03.1080p.WEB-DL-GRP"
	eps, video := e.svc.videoEpisodes(e.ctx, e.svc.fileMapper(e.ctx, sub, meta.Parse(name3, ""), name3), name3+"/The.Last.of.Us.E02.1080p.mkv")
	require.True(t, video)
	assert.Equal(t, []int{2}, eps)
	// 认领时只有下载器里的种子名（没有副标题）：季取种子名解析出的
	eps, _ = e.svc.videoEpisodes(e.ctx, e.svc.fileMapper(e.ctx, sub, meta.Parse(name3, ""), ""), name3+"/The.Last.of.Us.E02.1080p.mkv")
	assert.Equal(t, []int{2}, eps)

	// 文件名都没写组的跨季种子：照样按 GRP 的规则，推送并下第 1、2 集
	e2, sub2 := crossFollow(t)
	name2 := "The.Last.of.Us.S01E10-E11.1080p.WEB-DL.H264-GRP"
	crossPack(e2, "401", name2, "The.Last.of.Us.S01E10.1080p.WEB-DL.H264.mkv", "The.Last.of.Us.S01E11.1080p.WEB-DL.H264.mkv")
	msg, err := e2.svc.SearchNow(e2.ctx, sub2.ID)
	require.NoError(t, err)
	assert.Equal(t, []string{"401"}, pushedIDs(e2), msg)
	links := e2.linked(sub2.ID)
	require.Len(t, links, 1)
	assert.Equal(t, []int{1, 2}, []int{links[0].Episode, links[0].EpisodeEnd})
	assert.Empty(t, e2.dl.prioCalls(), "两个文件都要，不设不下载")
}

// RSS 送来跨季的组的另一个版本（第 1、2 集已经入库，用不上）：不留运行记录，跨季的说明只在推送时写（和同一季的种子一样）。
func TestCrossSeasonRSSQuiet(t *testing.T) {
	e, sub := crossFollow(t)
	e.organized("lib1", models.MediaKindTV, 100088, 2, 1, "/lib/tlou/Season 2/S02E01.mkv")
	e.organized("lib2", models.MediaKindTV, 100088, 2, 2, "/lib/tlou/Season 2/S02E02.mkv")
	e.ledger(sub)
	before := len(e.runs(sub.ID))
	e.svc.considerOffer(e.ctx, Candidate{Site: "mteam", Item: e.item("mteam", "601", "The.Last.of.Us.S01E10.2160p.WEB-DL.H265-GRP", "", 4, 10), From: fromRSS, SeenAt: e.Now()})
	assert.Empty(t, pushedIDs(e))
	assert.Len(t, e.runs(sub.ID), before)
}

// 认领：下载器里已有跨季的单集种子 S01E10-GRP，种子里的文件名没写组：按种子标题的组认成第 2 季第 1 集。
func TestCrossSeasonAdoptFile(t *testing.T) {
	e, sub := crossFollow(t)
	name := "The.Last.of.Us.S01E10.1080p.WEB-DL.H264-GRP"
	e.dl.setTorrents(downloader.Torrent{ID: "adopt1", InfoHash: "adopt1", Name: name, TotalSize: 2 << 30, Progress: 0.5})
	e.dl.setFiles("adopt1", downloader.TorrentFile{Index: 0, Name: name + "/The.Last.of.Us.S01E10.1080p.mkv", Priority: 1})
	lg := e.ledger(sub)
	links := e.linked(sub.ID)
	require.Len(t, links, 1)
	assert.Equal(t, "[1]", links[0].CoveredEpisodes)
	assert.NotContains(t, lg.missing, 1)
}

// 评估在重建台账以后才按新的总集数算：TMDB 刚列出第 3 集时，第一次搜索就推跨季的 S01E12（第 3 集）。
func TestCrossSeasonFreshTotal(t *testing.T) {
	e := newEnv(t)
	e.tmdb.set("/3/tv/100088", tlouFull())
	e.tmdb.set("/3/tv/100088/season/2", `{"season_number":2,"air_date":"2025-04-13","episodes":[
		{"episode_number":1,"name":"未来","air_date":"2025-04-13"},{"episode_number":2,"name":"穿越","air_date":"2025-04-20"}]}`)
	e.enable(nil)
	in := SubscriptionInput{MediaType: models.MediaKindTV, TMDBID: 100088, Season: 2}
	FollowDefaults(&in)
	sub := e.sub(in)
	_, err := e.svc.SaveEpisodeRule(e.ctx, sub.ID, EpisodeRuleInput{Group: "GRP", Mode: models.MediaEpisodeRuleOffset, Offset: -9, CrossSeason: true})
	require.NoError(t, err)
	e.organized("lib1", models.MediaKindTV, 100088, 2, 1, "/lib/tlou/Season 2/S02E01.mkv")
	e.organized("lib2", models.MediaKindTV, 100088, 2, 2, "/lib/tlou/Season 2/S02E02.mkv")
	e.ledger(sub)
	require.Equal(t, 2, e.subRow(sub.ID).TotalEpisodes)
	e.tmdb.set("/3/tv/100088/season/2", `{"season_number":2,"air_date":"2025-04-13","episodes":[
		{"episode_number":1,"name":"未来","air_date":"2025-04-13"},{"episode_number":2,"name":"穿越","air_date":"2025-04-20"},
		{"episode_number":3,"name":"路","air_date":"2025-04-27"}]}`)
	require.NoError(t, e.db.Where("1 = 1").Delete(&models.MediaCache{}).Error)
	e.search.set(e.item("hdsky", "501", "The.Last.of.Us.S01E12.1080p.WEB-DL.H264-GRP", "", 2, 10))
	msg, err := e.svc.SearchNow(e.ctx, sub.ID)
	require.NoError(t, err)
	assert.Equal(t, []string{"501"}, pushedIDs(e), msg)
}

// 洗版：跨季的包里有第 1 季自己的第 9 集（整理进的是第 1 季），换旧版本时只算整理进这一季的集，第 2 季第 9 集的旧版本不动。
func TestCrossSeasonUpgradeThisSeasonOnly(t *testing.T) {
	e := newEnv(t)
	e.tmdb.set("/3/tv/100088", tlouFull())
	var eps []string
	for n := 1; n <= 12; n++ {
		eps = append(eps, fmt.Sprintf(`{"episode_number":%d,"air_date":"2025-04-%02d"}`, n, 10+n))
	}
	e.tmdb.set("/3/tv/100088/season/2", `{"season_number":2,"air_date":"2025-04-11","episodes":[`+strings.Join(eps, ",")+`]}`)
	e.enable(nil)
	p := e.profile4K()
	tv := e.sub(SubscriptionInput{MediaType: models.MediaKindTV, TMDBID: 100088, Season: 2, ProfileID: p.ID, Upgrade: true})
	_, err := e.svc.SaveEpisodeRule(e.ctx, tv.ID, EpisodeRuleInput{Group: "GRP", Mode: models.MediaEpisodeRuleOffset, Offset: -9, CrossSeason: true})
	require.NoError(t, err)
	old := map[int]models.MediaTransferHistory{}
	for n := 4; n <= 12; n++ {
		old[n] = e.libraryFile(fmt.Sprintf("old%d", n), fmt.Sprintf("The.Last.of.Us.S02E%02d.720p.WEB-DL.H264-OLD", n), models.MediaKindTV, 100088, 2, n, 0,
			fmt.Sprintf("/lib/tlou/Season 2/S02E%02d.mkv", n))
	}
	e.search.set(e.item("hdsky", "q1", "The.Last.of.Us.S01E09-E12.2160p.WEB-DL.H265-GRP", "", 8, 10))
	msg, err := e.svc.SearchNow(e.ctx, tv.ID)
	require.NoError(t, err)
	require.Equal(t, []string{"q1"}, pushedIDs(e), msg)
	h := e.hashOf("q1")
	// 整理入库按跨季的规则写下的记录：第 1 季第 9 集，第 2 季第 1–3 集
	for _, r := range []struct{ season, ep int }{{1, 9}, {2, 1}, {2, 2}, {2, 3}} {
		require.NoError(t, e.db.Create(&models.MediaTransferHistory{
			InfoHash: h, SourcePath: fmt.Sprintf("/dl/q1/%d-%d", r.season, r.ep), TargetPath: fmt.Sprintf("/lib/x%d%d", r.season, r.ep), MediaType: models.MediaKindTV,
			TMDBID: 100088, Season: r.season, Episode: r.ep, Status: models.MediaTransferDone, Mode: models.MediaModeHardlink,
		}).Error)
	}
	e.svc.refresh(e.ctx)
	assert.NotContains(t, e.org.retired, old[9].ID, "新种子里没有第 2 季第 9 集")
}

// mapperFor 给跨季接着编号带上追的季与这一季的总集数（订阅记的，没有时 TMDB 列出的最后一集）；TMDB 各季的集数只在追第 3 季以后、
// 有跨季的规则时才读。
func TestMapperForCross(t *testing.T) {
	e, sub := crossFollow(t)
	season, err := e.svc.seasonFor(e.ctx, sub, false)
	require.NoError(t, err)
	mp := e.svc.mapperFor(e.ctx, sub, season)
	assert.Equal(t, 2, mp.season)
	assert.Equal(t, 3, mp.total)
	assert.Nil(t, mp.counts, "追第 2 季不读各季的集数")
	cp := *sub
	cp.TotalEpisodes = 0
	assert.Equal(t, 3, e.svc.mapperFor(e.ctx, &cp, season).total, "订阅没记时取 TMDB 列出的最后一集")
	cp.TotalEpisodes = 5
	assert.Equal(t, 5, e.svc.mapperFor(e.ctx, &cp, season).total, "订阅记的优先（例如手填的集数）")
	cp.Season = 3
	assert.Equal(t, map[int]int{0: 2, 1: 9, 2: 3}, e.svc.mapperFor(e.ctx, &cp, season).counts, "追第 3 季、有跨季的规则时读各季的集数")
}

// 跨季的规则只认勾着跨季的集号偏移；选了剧集组的追剧不跨季（剧集组自己换算季集）。
func TestCrossRuleFor(t *testing.T) {
	mp := crossMapper(offsetRule("GRP", -9, true), offsetRule("YY", -9, false))
	r, ok := mp.crossRuleFor("grp")
	require.True(t, ok)
	assert.Equal(t, epoffset.Rule{Offset: -9, Cross: true}, r)
	_, ok = mp.crossRuleFor("YY")
	assert.False(t, ok, "没勾跨季")
	_, ok = mp.crossRuleFor("ZZ")
	assert.False(t, ok, "没有规则")
	mp.groupErr = "读不到剧集组"
	_, ok = mp.crossRuleFor("GRP")
	assert.False(t, ok, "选了剧集组的追剧不跨季")
	_, ok = (*episodeMapper)(nil).crossRuleFor("GRP")
	assert.False(t, ok)
}

// 按每集算体积：跨季的种子按标题写的几集算（第 8–11 集共 4 集 8 GB，每集 2 GB），不按算作这一季的 2 集算；
// 推送与按条目搜索一样。
func TestCrossSeasonSizePerEpisode(t *testing.T) {
	e, sub := crossFollow(t)
	p, err := e.svc.SaveProfile(e.ctx, 0, ProfileInput{Name: "每集不超过 2.5 GB", MaxSizeGB: 2.5})
	require.NoError(t, err)
	require.NoError(t, e.db.Model(&models.MediaSubscription{}).Where("id = ?", sub.ID).Update("profile_id", p.ID).Error)
	e.search.set(e.item("hdsky", "701", "The.Last.of.Us.S01E08-E11.1080p.WEB-DL.H264-GRP", "", 8, 10))

	res := e.searchMedia(MediaSearchInput{MediaType: models.MediaKindTV, TMDBID: 100088, Season: 2})
	require.Len(t, res.Groups, 1)
	require.Len(t, res.Groups[0].Members, 1)
	require.NotNil(t, res.Groups[0].Members[0].Verdict)
	assert.Empty(t, res.Groups[0].Members[0].Verdict.Reject)

	msg, err := e.svc.SearchNow(e.ctx, sub.ID)
	require.NoError(t, err)
	assert.Equal(t, []string{"701"}, pushedIDs(e), msg)
}

// 跨季接着编号只看标题里写的季：站点在副标题里写了第几季（「最后生还者 第二季」）、标题只写了接着编的集号时，副标题的季不算，
// 按只写了集号跨季算（和整理入库、按文件认集一样，它们不看副标题）。标题自己写了季、这个组不跨季时照旧按副标题的季。
func TestCrossViewSubtitleSeason(t *testing.T) {
	e, sub := crossFollow(t)
	season, err := e.svc.seasonFor(e.ctx, sub, false)
	require.NoError(t, err)
	mt := newMatcher(*sub).withMapper(e.svc.mapperFor(e.ctx, sub, season))
	view := func(title, subtitle string) meta.Meta {
		it := v2.TorrentItem{Title: title, Subtitle: subtitle}
		return e.svc.crossView(e.ctx, mt, e.svc.parse(e.ctx, title, subtitle), it)
	}

	it := v2.TorrentItem{Title: "[GRP] The Last of Us - 10 [1080p]", Subtitle: "最后生还者 第二季"}
	require.Equal(t, 2, e.svc.parse(e.ctx, it.Title, it.Subtitle).Season, "季是从副标题读出来的")
	m := view(it.Title, it.Subtitle)
	assert.Zero(t, m.Season)
	o := mt.matchOffer(m, it)
	require.True(t, o.ok, o.why)
	assert.Equal(t, span{Start: 1, End: 1}, o.sp)
	assert.Equal(t, "标题只写了第 10 集（当作第 1 季），按集号偏移 -9 算作第 2 季第 1 集", o.note)

	assert.Equal(t, 2, view("The.Last.of.Us.S02E01.1080p.WEB-DL-GRP", "最后生还者 第二季").Season, "标题自己写了季")
	assert.Equal(t, 2, view("[YY] The Last of Us - 10 [1080p]", "最后生还者 第二季").Season, "这个组没有跨季的规则")
	assert.Equal(t, e.svc.parse(e.ctx, it.Title, ""), view(it.Title, ""), "没有副标题时原样")
	whole := v2.TorrentItem{Title: "[GRP] The Last of Us [1080p]", Subtitle: "最后生还者 第二季 全3集"}
	wo := mt.matchOffer(view(whole.Title, whole.Subtitle), whole)
	require.True(t, wo.ok, "整季包没写集号：照旧按副标题的季对上（文件按标题的季换算，见 TestCrossSeasonPackSubtitleSeason）")
	assert.True(t, wo.sp.Whole)
	special := v2.TorrentItem{Title: "[GRP] The Last of Us S00E10 [1080p]", Subtitle: "最后生还者 第二季"}
	sm := view(special.Title, special.Subtitle)
	assert.Zero(t, sm.Season, "标题写明 S00：副标题的季也不算")
	assert.False(t, mt.matchOffer(sm, special).ok, "特别篇不跨季")

	// 按条目搜索也一样：这个种子是第 2 季第 1 集
	e.search.set(e.item("hdsky", "901", it.Title, it.Subtitle, 2, 10))
	res := e.searchMedia(MediaSearchInput{MediaType: models.MediaKindTV, TMDBID: 100088, Season: 2})
	require.Len(t, res.Groups, 1)
	require.Len(t, res.Groups[0].Members, 1)
	require.NotNil(t, res.Groups[0].Span)
	assert.Equal(t, MediaSearchSpan{Start: 1, End: 1}, *res.Groups[0].Span)

	// 端到端：推送成第 2 季第 1 集（以前按副标题当作第 2 季第 10 集，TMDB 上没有，一直不要）
	msg, err := e.svc.SearchNow(e.ctx, sub.ID)
	require.NoError(t, err)
	require.Equal(t, []string{"901"}, pushedIDs(e), msg)
	links := e.linked(sub.ID)
	require.Len(t, links, 1)
	assert.Equal(t, []int{1, 1}, []int{links[0].Episode, max(links[0].EpisodeEnd, links[0].Episode)})
}

// 整季包只在副标题里写了第几季、文件名只写了接着编的集号：文件按标题自己写的季（没写，当作第 1 季）跨季换算，和整理入库一样。
func TestCrossSeasonPackSubtitleSeason(t *testing.T) {
	e, sub := crossFollow(t)
	title, subtitle := "[GRP] The Last of Us [1080p]", "最后生还者 第二季 全3集"
	m := e.svc.parse(e.ctx, title, subtitle)
	require.Equal(t, 2, m.Season)
	mp := e.svc.fileMapper(e.ctx, sub, m, title)
	got := map[string][]int{}
	for _, f := range []string{"[GRP] The Last of Us - 10 [1080p].mkv", "[GRP] The Last of Us - 11 [1080p].mkv", "[GRP] The Last of Us - 12 [1080p].mkv"} {
		eps, video := e.svc.videoEpisodes(e.ctx, mp, title+"/"+f)
		require.True(t, video)
		got[f] = eps
	}
	assert.Equal(t, map[string][]int{
		"[GRP] The Last of Us - 10 [1080p].mkv": {1},
		"[GRP] The Last of Us - 11 [1080p].mkv": {2},
		"[GRP] The Last of Us - 12 [1080p].mkv": {3},
	}, got)
}

// 选了剧集组的追剧不跨季：保存时不能勾跨季；先有跨季的规则、后来选了剧集组时去掉勾，照普通的集号偏移算（剧集组换算之后再挪）。
func TestCrossSeasonEpisodeGroup(t *testing.T) {
	e := newEnv(t)
	sub := e.tlouGroupSub(tlouAbsolute)
	_, err := e.svc.SaveEpisodeRule(e.ctx, sub.ID, EpisodeRuleInput{Group: "GRP", Mode: models.MediaEpisodeRuleOffset, Offset: -1, CrossSeason: true})
	require.ErrorIs(t, err, ErrInvalid)
	assert.Contains(t, err.Error(), "选了剧集组的追剧不能勾跨季接着编号")

	// 运行时：剧集组换算成第 2 季第 2 集以后，勾着跨季的规则也照偏移 -1 算成第 1 集
	mp := groupMapper(t, absoluteGroup(), 2, 1, 2, 3)
	title := "The.Last.of.Us.E11.1080p.WEB-DL-GRP"
	for _, cross := range []bool{false, true} {
		mp.rules = newEpisodeMapper(nil, []models.MediaEpisodeRule{offsetRule("GRP", -1, cross)}).rules
		sp, ok, why := newMatcher(*sub).withMapper(mp).matchMapped(meta.Parse(title, ""), v2.TorrentItem{Title: title})
		require.True(t, ok, why)
		assert.Equal(t, span{Start: 1, End: 1}, sp, "cross=%v", cross)
	}

	// 按每集算体积也和普通的集号偏移一样：标题写的 2 集（剧集组换算成第 1–2 集，挪成第 0–1 集、去掉第 0 集）
	pack := "The.Last.of.Us.E10-E11.1080p.WEB-DL-GRP"
	for _, cross := range []bool{false, true} {
		mp.rules = newEpisodeMapper(nil, []models.MediaEpisodeRule{offsetRule("GRP", -1, cross)}).rules
		o := newMatcher(*sub).withMapper(mp).matchOffer(meta.Parse(pack, ""), v2.TorrentItem{Title: pack})
		require.True(t, o.ok, o.why)
		assert.Equal(t, span{Start: 1, End: 1}, o.sp, "cross=%v", cross)
		assert.Equal(t, 2, o.count(3), "cross=%v", cross)
	}

	// 后来选了剧集组：规则上的勾去掉，运行记录写明
	e2, s2 := crossFollow(t)
	e2.withGroups()
	group := tlouAbsolute
	_, err = e2.svc.UpdateSubscription(e2.ctx, s2.ID, SubscriptionInput{EpisodeGroupID: &group})
	require.NoError(t, err)
	rules, err := e2.svc.EpisodeRules(e2.ctx, s2.ID)
	require.NoError(t, err)
	require.Len(t, rules, 1)
	assert.False(t, rules[0].CrossSeason)
	assert.Equal(t, -9, rules[0].Offset, "偏移留着，照普通的集号偏移算")
	assert.Contains(t, runSteps(e2, s2.ID), "选了剧集组，集号规则不再跨季接着编号（照普通的集号偏移算）")
}

// 同一个种子是同一部剧的两季的追剧推送、认领的（接着编号的合集跨了两季）：整理入库拿到两个追剧的季与规则，季从后往前，
// 各自带着对种子用的标题；别的剧的追剧不算，选了剧集组的追剧不带集号偏移。
func TestMediaForSeveralFollows(t *testing.T) {
	e := newEnv(t)
	e.tmdb.set("/3/tv/100088", tlouFull())
	mk := func(season int, group string, offset int) models.MediaSubscription {
		s := models.MediaSubscription{MediaType: models.MediaKindTV, TMDBID: 100088, Season: season, Title: "最后生还者", Status: models.MediaSubActive, TotalEpisodes: 3, EpisodeGroupID: group}
		require.NoError(t, e.db.Create(&s).Error)
		require.NoError(t, e.db.Create(&models.MediaEpisodeRule{SubscriptionID: s.ID, Group: "GRP", Mode: models.MediaEpisodeRuleOffset, Offset: offset, CrossSeason: group == ""}).Error)
		return s
	}
	s2, s3, s4 := mk(2, "", -9), mk(3, "", -12), mk(4, tlouAbsolute, -15)
	other := models.MediaSubscription{MediaType: models.MediaKindTV, TMDBID: 1396, Season: 2, Title: "绝命毒师", Status: models.MediaSubActive}
	require.NoError(t, e.db.Create(&other).Error)
	const hash = "cdcdcdcdcdcdcdcdcdcdcdcdcdcdcdcdcdcdcdcd"
	for _, r := range []struct {
		sub   uint
		title string
	}{{s2.ID, "The.Last.of.Us.S01E10-E15.1080p.WEB-DL-GRP"}, {other.ID, "x"}, {s4.ID, "y"}, {s3.ID, "The.Last.of.Us.S01E10-E15.1080p.WEB-DL-GRP.mkv"}} {
		require.NoError(t, e.db.Create(&models.MediaSubscriptionTorrent{SubscriptionID: r.sub, SiteName: "hdsky", TorrentID: fmt.Sprint(r.sub), InfoHash: hash, Title: r.title, DownloaderID: 1}).Error)
	}
	hint, found, err := e.svc.MediaFor(e.ctx, 1, hash)
	require.NoError(t, err)
	require.True(t, found)
	assert.Equal(t, 100088, hint.TMDBID)
	assert.Empty(t, hint.EpisodeGroup, "条目与剧集组照最新的那条（第 3 季）")
	var seasons []int
	for _, f := range hint.Follows {
		seasons = append(seasons, f.Season)
	}
	assert.Equal(t, []int{4, 3, 2}, seasons, "季从后往前，别的剧的不算")
	assert.Nil(t, hint.Follows[0].Offsets, "选了剧集组的追剧不跨季")
	assert.Equal(t, "The.Last.of.Us.S01E10-E15.1080p.WEB-DL-GRP.mkv", hint.Follows[1].Title)
	assert.Equal(t, epoffset.Rules{"grp": {Offset: -12, Cross: true}}, hint.Follows[1].Offsets)
	assert.Equal(t, "The.Last.of.Us.S01E10-E15.1080p.WEB-DL-GRP", hint.Follows[2].Title)
	assert.Equal(t, epoffset.Rules{"grp": {Offset: -9, Cross: true}}, hint.Follows[2].Offsets)
}

// 只有一个视频的种子推送前核对文件名：标题「- 12」（副标题写第二季）按跨季算是第 3 集，文件名写的「S2 - 12」是这一季的第 12 集，
// 整理入库按文件名会进 S02E12、台账认不出：不推，写明原因。文件名也只写了集号的照常推。
func TestCrossSeasonSingleVideoCheck(t *testing.T) {
	e, sub := crossFollow(t)
	title, subtitle := "[GRP] The Last of Us - 12 [1080p]", "最后生还者 第二季"
	e.search.set(e.item("hdsky", "801", title, subtitle, 2, 10))
	e.site.files["801"] = packBytes(title, "[GRP] The Last of Us S2 - 12 [1080p].mkv", "[GRP] The Last of Us S2 - 12 [1080p].chs.ass")
	msg, err := e.svc.SearchNow(e.ctx, sub.ID)
	require.NoError(t, err)
	assert.Empty(t, pushedIDs(e), msg)
	assert.Contains(t, runSteps(e, sub.ID), "种子里的视频 [GRP] The Last of Us S2 - 12 [1080p].mkv 按集号规则是 E12，标题算的是 E03，整理入库会对不上，没有推送")

	e2, sub2 := crossFollow(t)
	e2.search.set(e2.item("hdsky", "802", title, subtitle, 2, 10))
	e2.site.files["802"] = packBytes(title, "[GRP] The Last of Us - 12 [1080p].mkv")
	msg, err = e2.svc.SearchNow(e2.ctx, sub2.ID)
	require.NoError(t, err)
	assert.Equal(t, []string{"802"}, pushedIDs(e2), msg)
	links := e2.linked(sub2.ID)
	require.Len(t, links, 1)
	assert.Equal(t, 3, links[0].Episode)

	// 只有一个视频的整季包不核对（标题没写集）；没有跨季规则的追剧也不核对，和以前一样推
	e3, sub3 := crossFollow(t)
	whole := "[GRP] The Last of Us [1080p]"
	e3.search.set(e3.item("hdsky", "803", whole, "最后生还者 第二季 全3集", 2, 10))
	e3.site.files["803"] = packBytes(whole, "[GRP] The Last of Us - 10 [1080p].mkv")
	msg, err = e3.svc.SearchNow(e3.ctx, sub3.ID)
	require.NoError(t, err)
	assert.Equal(t, []string{"803"}, pushedIDs(e3), msg)

	e4, sub4 := crossFollow(t)
	_, err = e4.svc.DeleteEpisodeRule(e4.ctx, sub4.ID, "GRP")
	require.NoError(t, err)
	e4.search.set(e4.item("hdsky", "804", "The.Last.of.Us.S02E01.1080p.WEB-DL-GRP", "", 2, 10))
	e4.site.files["804"] = packBytes("The.Last.of.Us.S02E01.1080p.WEB-DL-GRP", "The.Last.of.Us.S02E02.1080p.WEB-DL-GRP.mkv")
	msg, err = e4.svc.SearchNow(e4.ctx, sub4.ID)
	require.NoError(t, err)
	assert.Equal(t, []string{"804"}, pushedIDs(e4), msg)

	// 选了剧集组的追剧（规则上还留着跨季的勾）也不核对：剧集组的追剧照以前的做法
	e5 := newEnv(t)
	e5.tmdb.set("/3/tv/100088/season/2", `{"season_number":2,"episodes":[{"episode_number":1,"air_date":"2025-04-13"},
		{"episode_number":2,"air_date":"2025-04-20"},{"episode_number":3,"air_date":"2025-04-27"}]}`)
	sub5 := e5.tlouGroupSub(tlouAbsolute)
	e5.enable(nil)
	require.NoError(t, e5.db.Create(&models.MediaEpisodeRule{SubscriptionID: sub5.ID, Group: "GRP", Mode: models.MediaEpisodeRuleOffset, Offset: -1, CrossSeason: true}).Error)
	gt := "The.Last.of.Us.E11.1080p.WEB-DL-GRP"
	e5.search.set(e5.item("hdsky", "805", gt, "", 2, 10))
	e5.site.files["805"] = packBytes(gt, "The.Last.of.Us.E12.1080p.WEB-DL-GRP.mkv")
	msg, err = e5.svc.SearchNow(e5.ctx, sub5.ID)
	require.NoError(t, err)
	assert.Equal(t, []string{"805"}, pushedIDs(e5), msg)
}
