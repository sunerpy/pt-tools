package subscribe

import (
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/sunerpy/pt-tools/internal/media/meta"
	"github.com/sunerpy/pt-tools/internal/media/tmdb"
	"github.com/sunerpy/pt-tools/models"
	v2 "github.com/sunerpy/pt-tools/site/v2"
)

// tlouS2Sub 是最后生还者第 2 季的追剧（第 1 季 9 集，第 2 季 3 集）。
func tlouS2Sub() models.MediaSubscription {
	return models.MediaSubscription{
		MediaType: models.MediaKindTV, TMDBID: 100088, Season: 2, Title: "最后生还者", OriginalTitle: "The Last of Us",
		Year: 2025, TotalEpisodes: 3,
	}
}

// crossMapper 是第 2 季的集号映射：TMDB 上第 2 季 3 集，加上给的规则。
func crossMapper(rules ...models.MediaEpisodeRule) *episodeMapper {
	se := &tmdb.Season{Number: 2, Episodes: []tmdb.Episode{{Number: 1}, {Number: 2}, {Number: 3}}}
	return newEpisodeMapper(newEpisodeIndex(se, nil), rules)
}

func crossTitle(sub models.MediaSubscription, mp *episodeMapper, title string) (span, bool, string) {
	return newMatcher(sub).withMapper(mp).matchMapped(meta.Parse(title, ""), v2.TorrentItem{Title: title})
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

	// 这一季的总集数：订阅没记时看 TMDB 列出的最后一集（第 3 集），都不知道时不限
	sub := tlouS2Sub()
	sub.TotalEpisodes = 0
	_, ok, _ := crossTitle(sub, crossMapper(grp), "The.Last.of.Us.S01E13.1080p.WEB-DL-GRP")
	assert.False(t, ok, "TMDB 上第 2 季只列到第 3 集")
	sp, ok, _ := crossTitle(sub, newEpisodeMapper(nil, []models.MediaEpisodeRule{grp}), "The.Last.of.Us.S01E13.1080p.WEB-DL-GRP")
	assert.True(t, ok, "不知道这一季有几集")
	assert.Equal(t, span{Start: 4, End: 4}, sp)
}

// 写的就是这一季的种子照常按偏移算：不到第 1 集的部分去掉（几集一起的种子照收，1.3.0 会算成第 0 集），整段都不到第 1 集时不要、
// 写明原因（以前会算成第 -8 集、什么集都对不上）。
func TestSameSeasonOffset(t *testing.T) {
	sp, ok, why := crossTitle(tlouS2Sub(), crossMapper(offsetRule("GRP", 1, false)), "The.Last.of.Us.S02E01.1080p.WEB-DL-GRP")
	require.True(t, ok, why)
	assert.Equal(t, span{Start: 2, End: 2}, sp)

	sp, ok, why = crossTitle(tlouS2Sub(), crossMapper(offsetRule("GRP", -1, false)), "The.Last.of.Us.S02E01-E04.1080p.WEB-DL-GRP")
	require.True(t, ok, why)
	assert.Equal(t, span{Start: 1, End: 3}, sp, "第 1 集是先导片（TMDB 上没有），其余的照收")

	_, ok, why = crossTitle(tlouS2Sub(), crossMapper(offsetRule("GRP", -9, true)), "The.Last.of.Us.S02E01.1080p.WEB-DL-GRP")
	assert.False(t, ok)
	assert.Equal(t, "集号对不上：标题写的是第 1 集，加上集号偏移 -9 以后不到第 1 集", why)
	_, ok, why = crossTitle(tlouS2Sub(), crossMapper(offsetRule("GRP", -9, false)), "The.Last.of.Us.S02E01-E02.1080p.WEB-DL-GRP")
	assert.False(t, ok)
	assert.Equal(t, "集号对不上：标题写的是第 1–2 集，加上集号偏移 -9 以后不到第 1 集", why)
}

// RSS 的快速筛：季对不上的种子，这个组有勾着跨季的偏移、按偏移算得出这一季的集时才放过（不用读 TMDB）。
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
	assert.False(t, may([]models.MediaEpisodeRule{grp}, "The.Last.of.Us.S01E13.1080p.WEB-DL-GRP"), "后面的季的集")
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

	_, err = e.svc.SaveEpisodeRule(e.ctx, sub.ID, EpisodeRuleInput{Group: "GRP", Mode: models.MediaEpisodeRuleOffset, Offset: 9, CrossSeason: true})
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
	assert.Equal(t, 2, hint.Season)
	r, ok := hint.Offsets.For("GRP")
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

// 条目搜索里每集的情况：带这个条目的推送记录按追剧现在的集号规则对集，跨季接着编号的（S01E11）标成第 2 季的集；对不出集的
// 不标（以前退回标题里的集号：S02E01 按偏移 -9 不到第 1 集，却把第 1 集标成在下载）。
func TestSearchMediaEpisodesOffset(t *testing.T) {
	e := newEnv(t)
	in := SubscriptionInput{MediaType: models.MediaKindTV, TMDBID: 100088, Season: 2}
	FollowDefaults(&in)
	sub := e.sub(in)
	_, err := e.svc.SaveEpisodeRule(e.ctx, sub.ID, EpisodeRuleInput{Group: "XX", Mode: models.MediaEpisodeRuleOffset, Offset: -9, CrossSeason: true})
	require.NoError(t, err)
	pushed := true
	for i, title := range []string{"The.Last.of.Us.S02E01.1080p.WEB-DL-XX", "The.Last.of.Us.S01E11.1080p.WEB-DL-XX"} {
		h := fmt.Sprintf("pushed%d", i)
		require.NoError(t, e.db.Create(&models.TorrentInfo{
			SiteName: "ourbits", TorrentID: fmt.Sprint(90 + i), TorrentHash: &h, Title: title, IsPushed: &pushed,
			MediaType: models.MediaKindTV, TMDBID: 100088, MediaSeason: 2,
		}).Error)
	}
	res := e.searchMedia(MediaSearchInput{MediaType: models.MediaKindTV, TMDBID: 100088, Season: 2})
	require.Len(t, res.Episodes, 3)
	assert.NotEqual(t, models.MediaEpisodeDownloading, res.Episodes[0].State, "S02E01 按偏移对不出集")
	assert.Equal(t, models.MediaEpisodeDownloading, res.Episodes[1].State, "S01E11 跨季接着编号，是第 2 集")
	assert.Equal(t, []string{"The Last of Us S02", "The Last of Us", "最后生还者"}, res.Keywords, "跨季接着编号：英文名再搜一次不带季的")
}
