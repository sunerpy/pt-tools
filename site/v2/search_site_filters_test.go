package v2

import (
	"context"
	"encoding/json"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// filterSite 记下每次搜索拿到的分类筛选。
type filterSite struct {
	mockSearchSite
	mu   sync.Mutex
	seen []SearchFilters
}

func (s *filterSite) Search(ctx context.Context, q SearchQuery) ([]TorrentItem, error) {
	s.mu.Lock()
	s.seen = append(s.seen, q.Filters)
	s.mu.Unlock()
	return s.mockSearchSite.Search(ctx, q)
}

func (s *filterSite) last() SearchFilters {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.seen) == 0 {
		return SearchFilters{"never": nil}
	}
	return s.seen[len(s.seen)-1]
}

// 每个站点只拿到自己的那一份筛选；查询顶层的 Filters 不会漏给别的站点。
func TestSearchOrchestrator_SiteFilters(t *testing.T) {
	o := NewSearchOrchestrator(SearchOrchestratorConfig{})
	hd := &filterSite{mockSearchSite: mockSearchSite{id: "hdsky", items: []TorrentItem{{ID: "1", Title: "A", SourceSite: "hdsky", InfoHash: "a"}}}}
	mt := &filterSite{mockSearchSite: mockSearchSite{id: "mteam", items: []TorrentItem{{ID: "2", Title: "B", SourceSite: "mteam", InfoHash: "b"}}}}
	o.RegisterSite(hd)
	o.RegisterSite(mt)

	hdFilters := SearchFilters{"cat": {"401"}, "spstate": {"2"}}
	res, err := o.Search(context.Background(), MultiSiteSearchQuery{
		SearchQuery: SearchQuery{Keyword: "k", Filters: SearchFilters{"leak": {"1"}}},
		Sites:       []string{"hdsky", "mteam"},
		SiteFilters: map[string]SearchFilters{"hdsky": hdFilters, "other": {"cat": {"9"}}},
	})
	require.NoError(t, err)
	assert.Len(t, res.Items, 2)
	assert.Equal(t, hdFilters, hd.last())
	assert.Nil(t, mt.last(), "没有筛选的站点拿到空的，顶层的 Filters 被替换掉")

	_, err = o.Search(context.Background(), MultiSiteSearchQuery{SearchQuery: SearchQuery{Keyword: "k"}, Sites: []string{"hdsky", "mteam"}})
	require.NoError(t, err)
	assert.Nil(t, hd.last(), "不带筛选的搜索和以前一样")
	assert.Nil(t, mt.last())
}

// 缓存键：没有筛选时与以前一字不差（订阅、App 接口的缓存不受影响）；筛选不同分开缓存；同样的筛选不管 map 怎么建都是同一个键。
func TestSearchCache_KeyIncludesSiteFilters(t *testing.T) {
	base := MultiSiteSearchQuery{SearchQuery: SearchQuery{Keyword: "k"}, Sites: []string{"hdsky", "mteam"}, Timeout: 30 * time.Second}
	raw, err := json.Marshal(base)
	require.NoError(t, err)
	assert.Equal(t, `{"keyword":"k","sites":["hdsky","mteam"],"timeout":30000000000}`, string(raw))

	withA := base
	withA.SiteFilters = map[string]SearchFilters{"hdsky": {"cat": {"401", "402"}}}
	raw, err = json.Marshal(withA)
	require.NoError(t, err)
	assert.JSONEq(t, `{"keyword":"k","sites":["hdsky","mteam"],"timeout":30000000000,"siteFilters":{"hdsky":{"cat":["401","402"]}}}`, string(raw))

	withB := base
	withB.SiteFilters = map[string]SearchFilters{"hdsky": {"cat": {"401"}}}

	c := NewSearchCache(SearchCacheConfig{})
	keys := map[string]bool{c.hashQuery(base): true, c.hashQuery(withA): true, c.hashQuery(withB): true}
	assert.Len(t, keys, 3, "没有筛选与两种筛选是三个键")

	one := base
	one.SiteFilters = map[string]SearchFilters{}
	one.SiteFilters["mteam"] = SearchFilters{"standards": {"6"}, "categories": {"401"}}
	one.SiteFilters["hdsky"] = SearchFilters{"spstate": {"2"}, "cat": {"401"}}
	two := base
	two.SiteFilters = map[string]SearchFilters{}
	two.SiteFilters["hdsky"] = SearchFilters{"cat": {"401"}, "spstate": {"2"}}
	two.SiteFilters["mteam"] = SearchFilters{"categories": {"401"}, "standards": {"6"}}
	assert.Equal(t, c.hashQuery(one), c.hashQuery(two))
}
