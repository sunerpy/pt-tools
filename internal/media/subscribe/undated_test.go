package subscribe

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/sunerpy/pt-tools/models"
)

// TMDB 列出了、还没写播出日期的集，站点上已经有了就照常补（2026-12-09《此刻的生活》TMDB 只给前 12 集写了日期，站点上有了
// E13、E14，追剧一直显示 12/12）。写了日期、日期还没到的集照旧等；整季包不算「站点上有了」。

// tlouUndated 是最后生还者第 2 季：E1、E2 播过了，E3 写了以后的日期，E4、E5 没写日期。
const tlouUndated = `{"season_number":2,"air_date":"2025-04-13","episodes":[
	{"episode_number":1,"name":"未来","air_date":"2025-04-13"},{"episode_number":2,"name":"穿越","air_date":"2025-04-20"},
	{"episode_number":3,"name":"路","air_date":"2026-12-01"},
	{"episode_number":4,"name":"第 4 集","air_date":""},{"episode_number":5,"name":"第 5 集"}]}`

func undatedSub(e *env) *models.MediaSubscription {
	e.t.Helper()
	e.tmdb.set("/3/tv/100088/season/2", tlouUndated)
	e.enable(nil)
	in := SubscriptionInput{MediaType: models.MediaKindTV, TMDBID: 100088, Season: 2}
	FollowDefaults(&in)
	return e.sub(in)
}

// 站点上有了没写日期的 E4：和缺的 E1、E2 一起推；写了以后日期的 E3 不推；E5 站点上没有，照旧是还没播。
// 推了以后在下载的 E4 算进已播。
func TestFollowPushesUndatedEpisodeFoundOnSite(t *testing.T) {
	e := newEnv(t)
	sub := undatedSub(e)
	e.search.set(
		e.item("hdsky", "1", "The.Last.of.Us.S02E01.2160p.WEB-DL.H265-GRP", "", 4, 30),
		e.item("hdsky", "2", "The.Last.of.Us.S02E02.2160p.WEB-DL.H265-GRP", "", 4, 30),
		e.item("hdsky", "3", "The.Last.of.Us.S02E03.2160p.WEB-DL.H265-GRP", "", 4, 30),
		e.item("hdsky", "4", "The.Last.of.Us.S02E04.2160p.WEB-DL.H265-GRP", "", 4, 30),
	)

	msg, err := e.svc.SearchNow(e.ctx, sub.ID)
	require.NoError(t, err)
	var pushed []string
	for _, p := range e.gotPushes() {
		pushed = append(pushed, p.TorrentID)
	}
	assert.ElementsMatch(t, []string{"1", "2", "4"}, pushed, msg)
	assert.Contains(t, runSteps(e, sub.ID), "info:第 4 集 TMDB 还没写播出日期，站点上已经有了，一起补")

	d, err := e.svc.Subscription(e.ctx, sub.ID)
	require.NoError(t, err)
	require.NotNil(t, d.Progress)
	assert.Equal(t, 3, d.Progress.Aired, "E1、E2 播过了，E4 在下载")
	states := map[int]string{}
	for _, ep := range d.Progress.Episodes {
		states[ep.Number] = ep.State
	}
	assert.Equal(t, models.MediaEpisodeDownloading, states[4])
	assert.Equal(t, models.MediaEpisodeUpcoming, states[3], "写了以后的日期：照旧等")
	assert.Equal(t, models.MediaEpisodeUpcoming, states[5], "站点上没有")
}

// 只有整季包覆盖没写日期的集：不算站点上有了这一集，不推。
func TestFollowIgnoresUndatedEpisodeOnlyInSeasonPack(t *testing.T) {
	e := newEnv(t)
	sub := undatedSub(e)
	e.search.set(e.item("hdsky", "9", "The.Last.of.Us.S02.2160p.WEB-DL.H265-GRP", "", 20, 30))
	_, err := e.svc.SearchNow(e.ctx, sub.ID)
	require.NoError(t, err)
	for _, p := range e.gotPushes() {
		assert.NotEqual(t, "9", p.TorrentID, "播出中的整季包不推")
	}
	assert.NotContains(t, runSteps(e, sub.ID), "TMDB 还没写播出日期")
}

// 按条目搜索：没写日期的集的单集种子写「能补上」，整季包不写。
func TestSearchMediaCoversUndatedEpisode(t *testing.T) {
	e := newEnv(t)
	undatedSub(e)
	e.search.set(
		e.item("hdsky", "4", "The.Last.of.Us.S02E04.2160p.WEB-DL.H265-GRP", "", 4, 30),
		e.item("hdsky", "9", "The.Last.of.Us.S02.2160p.WEB-DL.H265-GRP", "", 20, 30),
	)
	res := e.searchMedia(MediaSearchInput{MediaType: models.MediaKindTV, TMDBID: 100088, Season: 2})
	covers := map[string][]int{}
	for _, g := range res.Groups {
		covers[g.Members[0].TorrentID] = g.Covers
	}
	assert.Equal(t, []int{4}, covers["4"])
	assert.NotContains(t, covers["9"], 4, "整季包不算")
	assert.NotContains(t, covers["9"], 5)
}
