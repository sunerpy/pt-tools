package subscribe

import (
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

// crossMapper 是第 2 季的集号映射：TMDB 上第 1 季 9 集、第 2 季 3 集，加上给的规则。
func crossMapper(rules ...models.MediaEpisodeRule) *episodeMapper {
	se := &tmdb.Season{Number: 2, Episodes: []tmdb.Episode{{Number: 1}, {Number: 2}, {Number: 3}}}
	mp := newEpisodeMapper(newEpisodeIndex(se, nil), rules)
	mp.counts = map[int]int{1: 9, 2: 3}
	return mp
}

func crossTitle(mp *episodeMapper, title string) (span, bool, string) {
	return newMatcher(tlouS2Sub()).withMapper(mp).matchMapped(meta.Parse(title, ""), v2.TorrentItem{Title: title})
}

// 跨季连续编号：有的组把第 2 季接着第 1 季往下编（第 2 季第 1 集写成 S01E10）。给这个组设集号偏移 -9 以后，标题的集号比它写的
// 那一季在 TMDB 上的集数大（不可能是第 1 季的集）时，按偏移算作第 2 季的集。
func TestCrossSeasonOffset(t *testing.T) {
	grp := models.MediaEpisodeRule{Group: "GRP", Mode: models.MediaEpisodeRuleOffset, Offset: -9}
	all := models.MediaEpisodeRule{Mode: models.MediaEpisodeRuleOffset, Offset: -9}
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
			"只写了集号（当作第 1 季）",
			[]models.MediaEpisodeRule{grp},
			"The.Last.of.Us.E11.1080p.WEB-DL-GRP", true,
			span{Start: 2, End: 2},
			"标题写的是第 1 季第 11 集，按集号偏移 -9 算作第 2 季第 2 集",
		},
		{
			"组名不填的规则对所有组",
			[]models.MediaEpisodeRule{all},
			"The.Last.of.Us.S01E10.1080p.WEB-DL-OTHER", true,
			span{Start: 1, End: 1},
			"标题写的是第 1 季第 10 集，按集号偏移 -9 算作第 2 季第 1 集",
		},
		// 偏移得太多：标题的集号不可能是第 1 季的，写明偏移以后的集号不对
		{
			"偏移以后不到第 1 集",
			[]models.MediaEpisodeRule{{Group: "GRP", Mode: models.MediaEpisodeRuleOffset, Offset: -20}},
			"The.Last.of.Us.S01E10.1080p.WEB-DL-GRP", false,
			span{},
			"集号对不上：标题写的是第 10 集，按集号偏移 -20 算是第 -10 集",
		},
		{
			"偏移以后正好是第 0 集",
			[]models.MediaEpisodeRule{{Group: "GRP", Mode: models.MediaEpisodeRuleOffset, Offset: -10}},
			"The.Last.of.Us.S01E10.1080p.WEB-DL-GRP", false,
			span{},
			"集号对不上：标题写的是第 10 集，按集号偏移 -10 算是第 0 集",
		},
		// 下面这些不是这一季的种子：不写原因
		{"真的是第 1 季的集", []models.MediaEpisodeRule{grp}, "The.Last.of.Us.S01E05.1080p.WEB-DL-GRP", false, span{}, ""},
		{"第 1 季的最后一集", []models.MediaEpisodeRule{grp}, "The.Last.of.Us.S01E09.1080p.WEB-DL-GRP", false, span{}, ""},
		{"别的组不受这条规则影响", []models.MediaEpisodeRule{grp}, "The.Last.of.Us.S01E10.1080p.WEB-DL-OTHER", false, span{}, ""},
		{
			"这个组自己的规则不是偏移",
			[]models.MediaEpisodeRule{all, {Group: "GRP", Mode: models.MediaEpisodeRuleTMDB}},
			"The.Last.of.Us.S01E10.1080p.WEB-DL-GRP", false,
			span{},
			"",
		},
		{"没有规则", nil, "The.Last.of.Us.S01E10.1080p.WEB-DL-GRP", false, span{}, ""},
		{"后面的季", []models.MediaEpisodeRule{grp}, "The.Last.of.Us.S03E10.1080p.WEB-DL-GRP", false, span{}, ""},
		{"整季包", []models.MediaEpisodeRule{grp}, "The.Last.of.Us.S01.1080p.WEB-DL-GRP", false, span{}, ""},
		{"别的剧", []models.MediaEpisodeRule{grp}, "Another.Show.S01E10.1080p.WEB-DL-GRP", false, span{}, ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			sp, ok, why := crossTitle(crossMapper(c.rules...), c.title)
			assert.Equal(t, c.ok, ok)
			assert.Equal(t, c.why, why)
			if c.ok {
				assert.Equal(t, c.sp, sp)
			}
		})
	}

	// TMDB 的季列表没取到（不知道第 1 季有几集）：分不清是不是接着编的，照旧不要
	mp := crossMapper(grp)
	mp.counts = nil
	_, ok, why := crossTitle(mp, "The.Last.of.Us.S01E10.1080p.WEB-DL-GRP")
	assert.False(t, ok)
	assert.Empty(t, why)

	// 这一季自己的种子照常按偏移算；偏移以后不到第 1 集的不要，写明原因（以前会算成第 -8 集、什么集都对不上）
	sp, ok, why := crossTitle(crossMapper(models.MediaEpisodeRule{Group: "GRP", Mode: models.MediaEpisodeRuleOffset, Offset: 1}), "The.Last.of.Us.S02E01.1080p.WEB-DL-GRP")
	require.True(t, ok, why)
	assert.Equal(t, span{Start: 2, End: 2}, sp)
	_, ok, why = crossTitle(crossMapper(grp), "The.Last.of.Us.S02E01.1080p.WEB-DL-GRP")
	assert.False(t, ok)
	assert.Equal(t, "集号对不上：标题写的是第 1 集，按集号偏移 -9 算是第 -8 集", why)
}

// RSS 的快速筛：季对不上的种子，这个组有集号偏移时放过（是不是接着编的，评估时按 TMDB 的集数再对）。
func TestCrossSeasonMayMatch(t *testing.T) {
	grp := models.MediaEpisodeRule{Group: "GRP", Mode: models.MediaEpisodeRuleOffset, Offset: -9}
	may := func(rules []models.MediaEpisodeRule, title string) bool {
		mt := newMatcher(tlouS2Sub())
		if len(rules) > 0 {
			mt = mt.withMapper(newEpisodeMapper(nil, rules))
		}
		return mt.mayMatch(meta.Parse(title, ""), v2.TorrentItem{Title: title})
	}
	assert.True(t, may([]models.MediaEpisodeRule{grp}, "The.Last.of.Us.S01E10.1080p.WEB-DL-GRP"))
	assert.True(t, may([]models.MediaEpisodeRule{grp}, "The.Last.of.Us.S01E05.1080p.WEB-DL-GRP"), "第 1 季有几集评估时才知道")
	assert.True(t, may(nil, "The.Last.of.Us.S02E01.1080p.WEB-DL-GRP"), "这一季的照常放过")
	assert.False(t, may(nil, "The.Last.of.Us.S01E10.1080p.WEB-DL-GRP"), "没有偏移规则时季对不上就不要")
	assert.False(t, may([]models.MediaEpisodeRule{grp}, "The.Last.of.Us.S01E10.1080p.WEB-DL-OTHER"), "别的组")
	assert.False(t, may([]models.MediaEpisodeRule{grp}, "The.Last.of.Us.S03E10.1080p.WEB-DL-GRP"), "后面的季")
	assert.False(t, may([]models.MediaEpisodeRule{grp}, "The.Last.of.Us.S01.1080p.WEB-DL-GRP"), "整季包")
	assert.False(t, may([]models.MediaEpisodeRule{grp}, "Another.Show.S01E10.1080p.WEB-DL-GRP"), "别的剧")
}

// 端到端：第 2 季的追剧，给 GRP 设集号偏移 -9。主动搜索到 S01E10 推成第 2 季第 1 集，运行记录写明是怎么算的；RSS 送来的 S01E11
// 推成第 2 集；真的是第 1 季的 S01E05 不要、也不留记录。
func TestCrossSeasonFollow(t *testing.T) {
	e := newEnv(t)
	e.tmdb.set("/3/tv/100088", tlouFull())
	e.enable(nil)
	in := SubscriptionInput{MediaType: models.MediaKindTV, TMDBID: 100088, Season: 2}
	FollowDefaults(&in)
	sub := e.sub(in)
	_, err := e.svc.SaveEpisodeRule(e.ctx, sub.ID, EpisodeRuleInput{Group: "GRP", Mode: models.MediaEpisodeRuleOffset, Offset: -9, Note: "第 2 季接着第 1 季编"})
	require.NoError(t, err)

	e.search.set(e.item("hdsky", "301", "The.Last.of.Us.S01E10.1080p.WEB-DL.H264-GRP", "", 2, 10))
	msg, err := e.svc.SearchNow(e.ctx, sub.ID)
	require.NoError(t, err)
	assert.Equal(t, []string{"301"}, pushedIDs(e), msg)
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
}

// 多季合集与选了剧集组的追剧都不按集号偏移跨季：合集写的季是个范围；剧集组自己换算季集，再按偏移算就换算了两次。
func TestCrossSeasonExclusions(t *testing.T) {
	grp := models.MediaEpisodeRule{Group: "GRP", Mode: models.MediaEpisodeRuleOffset, Offset: -9}
	// 标题解析不出「季的范围加集号」，这里直接给
	_, ok := newMatcher(tlouS2Sub()).withMapper(crossMapper(grp)).crossCandidate(
		meta.Meta{NameEN: "The Last of Us", Season: 1, SeasonEnd: 2, Episode: 10, Group: "GRP"}, v2.TorrentItem{},
	)
	assert.False(t, ok, "多季合集")

	mp := groupMapper(t, absoluteGroup(), 2, 1, 2, 3)
	mp.rules = map[string]models.MediaEpisodeRule{"grp": grp}
	mp.counts = map[int]int{1: 9, 2: 3}
	sub := tlouS2Sub()
	sub.EpisodeGroupID = tlouAbsolute
	title := "The.Last.of.Us.E15.1080p.WEB-DL-GRP"
	_, ok, why := newMatcher(sub).withMapper(mp).matchMapped(meta.Parse(title, ""), v2.TorrentItem{Title: title})
	assert.False(t, ok, "剧集组里没有的集按默认的季集算，不是第 2 季的")
	assert.Contains(t, why, "不是第 2 季的")
}
