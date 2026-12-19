package subscribe

import (
	"context"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/sunerpy/pt-tools/models"
	v2 "github.com/sunerpy/pt-tools/site/v2"
)

// 站点要求两次搜索隔开（HDSky 61 秒）时，按条目搜索几个关键字同时搜，只有一个能在时限里发出去，别的关键字在这个站点上没搜
// （v2.ErrSearchThrottled）。2026-12-08 生产一天被 HDSky 挡下 21 次，多半就是这样连着搜的。

// pacedSite 第一次搜索回 items，之后每次都回「这次没搜」。
type pacedSite struct {
	v2.Site
	id       string
	items    []v2.TorrentItem
	searches atomic.Int32
	// always 为真时每次都没搜（这个站点一个关键字都没搜成）
	always bool
}

func (s *pacedSite) ID() string        { return s.id }
func (s *pacedSite) Name() string      { return s.id }
func (s *pacedSite) Kind() v2.SiteKind { return v2.SiteNexusPHP }
func (s *pacedSite) Close() error      { return nil }

func (s *pacedSite) Search(context.Context, v2.SearchQuery) ([]v2.TorrentItem, error) {
	if s.searches.Add(1) > 1 || s.always {
		return nil, &v2.SearchThrottledError{Interval: 61 * time.Second, Wait: 58 * time.Second}
	}
	out := make([]v2.TorrentItem, len(s.items))
	copy(out, s.items)
	for i := range out {
		out[i].SourceSite = s.id
	}
	return out, nil
}

// 一个关键字在这个站点上搜成了：别的关键字没搜不当错误给页面看，结果照常成组。
func TestSearchMediaHidesThrottledWhenAnotherKeywordSearched(t *testing.T) {
	e := newEnv(t)
	items := e.tlouItems()
	site := &pacedSite{id: "hdsky", items: []v2.TorrentItem{items[0]}}
	e.withSites(site)
	res := e.searchMedia(MediaSearchInput{MediaType: models.MediaKindTV, TMDBID: 100088, Season: 2})
	require.Greater(t, len(res.Keywords), 1, "要有两个关键字才会撞上间隔")
	assert.EqualValues(t, len(res.Keywords), site.searches.Load(), "每个关键字都问了站点")
	assert.Empty(t, res.Errors, "有一个关键字搜成了，没搜的不算错误")
	require.Len(t, res.Groups, 1)
}

// 这个站点一个关键字都没搜成：写进 errors（只写一条），说明是间隔没到、这次没搜。
func TestSearchMediaKeepsThrottledWhenNoKeywordSearched(t *testing.T) {
	e := newEnv(t)
	site := &pacedSite{id: "hdsky", always: true}
	e.withSites(site)
	res := e.searchMedia(MediaSearchInput{MediaType: models.MediaKindTV, TMDBID: 100088, Season: 2})
	require.Len(t, res.Errors, 1)
	assert.Equal(t, "hdsky", res.Errors[0].Site)
	assert.Contains(t, res.Errors[0].Error, "至少隔 61 秒")
	assert.False(t, res.Errors[0].TimedOut)
}

// 追剧的主动搜索：站点这次没搜写成一步说明，不算「搜索出错」，也不写进结果说明。
func TestSubscriptionSearchThrottledIsNotAnError(t *testing.T) {
	e := newEnv(t)
	e.enable(nil)
	m := e.sub(SubscriptionInput{MediaType: models.MediaKindMovie, TMDBID: 693134})
	e.search.set(e.item("mteam", "12", "Dune.Part.Two.2024.2160p.UHD.BluRay.x265-FRDS", "沙丘2", 60, 20))
	e.search.siteErrs = []v2.SearchError{{
		Site: "hdsky", Error: (&v2.SearchThrottledError{Interval: 61 * time.Second, Wait: 30 * time.Second}).Error(), Throttled: true,
	}}

	msg, err := e.svc.SearchNow(e.ctx, m.ID)
	require.NoError(t, err)
	assert.NotContains(t, msg, "hdsky", "没搜不是站点出错")
	texts := runTexts(e.runs(m.ID))
	assert.Contains(t, texts, "hdsky 这次没搜「沙丘2」：站点要求两次搜索至少隔 61 秒，还要等 30 秒才能再搜，这次没搜")
	assert.NotContains(t, texts, "hdsky 搜索出错")
	require.Len(t, e.gotPushes(), 1, "别的站点的结果照常推")
}
