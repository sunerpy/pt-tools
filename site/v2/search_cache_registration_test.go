package v2

import (
	"context"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func searchCacheSite(id, title string) *mockSearchSite {
	return &mockSearchSite{id: id, items: []TorrentItem{{ID: "7", SourceSite: id, Title: title}}}
}

func cachedSearch(t *testing.T, c *CachedSearchOrchestrator, q MultiSiteSearchQuery) *MultiSiteSearchResult {
	t.Helper()
	got, err := c.Search(t.Context(), q)
	require.NoError(t, err)
	require.Empty(t, got.Errors)
	return got
}

// 站点注册在启动时和热更新时分别从底层搜索器和带缓存的搜索器进入。是否受影响
// 要看查询范围。站点上次没有命中任何结果、甚至当时还没启用，也可能影响新的查询。
func TestSearchCacheRegistrationScope(t *testing.T) {
	o := NewSearchOrchestrator(SearchOrchestratorConfig{})
	c := NewCachedSearchOrchestrator(o, SearchCacheConfig{})
	o.RegisterSite(searchCacheSite("a", "first"))
	o.RegisterSite(&mockSearchSite{id: "b"})
	query := func(ids ...string) MultiSiteSearchQuery {
		return MultiSiteSearchQuery{SearchQuery: SearchQuery{Keyword: "demo"}, Sites: ids}
	}
	a := cachedSearch(t, c, query("a"))
	for _, q := range []MultiSiteSearchQuery{query("b"), query("a", "b"), query()} {
		require.Zero(t, cachedSearch(t, c, q).SiteResults["b"])
	}
	require.Equal(t, 4, c.CacheSize())
	o.RegisterSite(searchCacheSite("b", "second"))
	assert.Equal(t, 1, c.CacheSize())
	assert.Same(t, a, cachedSearch(t, c, query("a")))
	for _, q := range []MultiSiteSearchQuery{query("b"), query("a", "b"), query()} {
		require.Equal(t, 1, cachedSearch(t, c, q).SiteResults["b"])
	}
	c.UnregisterSite("b")
	_, ok := c.CachedTorrent("B", "7")
	assert.False(t, ok, "注销时单项索引也失效")
	_, ok = c.CachedTorrent("A", "7")
	assert.True(t, ok, "其他站点的索引保留")
	assert.Equal(t, 1, c.CacheSize())
	assert.Empty(t, cachedSearch(t, c, query("b")).Items)
	assert.Len(t, cachedSearch(t, c, query()).Items, 1)
	c.RegisterSite(searchCacheSite("b", "new"))
	assert.Len(t, cachedSearch(t, c, query()).Items, 2)
	require.Len(t, cachedSearch(t, c, query("b")).Items, 1)
	assert.Same(t, a, cachedSearch(t, c, query("a")))
}

type delayedSearchSite struct {
	*mockSearchSite
	started, release chan struct{}
	first            atomic.Bool
}

func (s *delayedSearchSite) Search(ctx context.Context, q SearchQuery) ([]TorrentItem, error) {
	if s.first.CompareAndSwap(false, true) {
		close(s.started)
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-s.release:
		}
		item := s.items[0]
		item.Title = "old"
		return []TorrentItem{item}, nil
	}
	return s.mockSearchSite.Search(ctx, q)
}

func TestSearchCacheLateResults(t *testing.T) {
	for _, mode := range []string{"replace", "unregister", "clear", "unrelated"} {
		t.Run(mode, func(t *testing.T) {
			o := NewSearchOrchestrator(SearchOrchestratorConfig{})
			c := NewCachedSearchOrchestrator(o, SearchCacheConfig{})
			old := &delayedSearchSite{mockSearchSite: searchCacheSite("a", "new"), started: make(chan struct{}), release: make(chan struct{})}
			// 同一资源原本会合并两个站的下载链接和做种数。切换或注销 a 时只应留下 b 的结果。
			stable := searchCacheSite("b", "stable")
			if mode == "replace" || mode == "unregister" {
				old.items[0].InfoHash, stable.items[0].InfoHash = "shared", "shared"
				old.items[0].Seeders, old.items[0].DownloadURL = 10, "/old/download"
			}
			c.RegisterSite(old)
			c.RegisterSite(stable)
			q := MultiSiteSearchQuery{SearchQuery: SearchQuery{Keyword: "demo"}, Sites: []string{"a", "b"}, Timeout: 5 * time.Second}
			type response struct {
				res *MultiSiteSearchResult
				err error
			}
			done := make(chan response, 1)
			go func() {
				res, err := c.Search(t.Context(), q)
				done <- response{res, err}
			}()
			select {
			case <-old.started:
			case <-time.After(2 * time.Second):
				t.Fatal("等待搜索开始超时")
			}
			switch mode {
			case "replace":
				o.RegisterSite(searchCacheSite("a", "new"))
			case "unregister":
				o.UnregisterSite("a")
			case "clear":
				c.ClearCache()
			case "unrelated":
				c.RegisterSite(searchCacheSite("other", "unused"))
			}
			var fresh *MultiSiteSearchResult
			if mode == "replace" || mode == "clear" {
				fresh = cachedSearch(t, c, q)
			}
			close(old.release)
			late := <-done
			require.NoError(t, late.err)
			if mode == "replace" || mode == "unregister" {
				require.NotEmpty(t, late.res.Errors, "旧地址的结果要提示重新搜索")
				assert.Equal(t, "a", late.res.Errors[0].Site)
				require.Len(t, late.res.Items, 1)
				assert.Equal(t, "b", late.res.Items[0].SourceSite)
				assert.Empty(t, late.res.Items[0].DownloadURL)
				assert.Zero(t, late.res.Items[0].Seeders)
				assert.Equal(t, map[string]int{"b": 1}, late.res.SiteResults)
				assert.Equal(t, 1, late.res.TotalResults)
			}
			item, ok := c.CachedTorrent("a", "7")
			switch mode {
			case "unregister":
				assert.False(t, ok)
				assert.Zero(t, c.CacheSize())
			case "unrelated":
				assert.True(t, ok)
				assert.Same(t, late.res, cachedSearch(t, c, q))
			default:
				assert.True(t, ok)
				assert.Equal(t, "new", item.Title)
				assert.Same(t, fresh, cachedSearch(t, c, q), "迟到的结果不能冲掉更新的缓存")
			}
		})
	}
}

func TestSearchCacheInvalidatesMergedLinks(t *testing.T) {
	for _, ids := range [][]string{nil, {"a", "b"}} {
		o := NewSearchOrchestrator(SearchOrchestratorConfig{})
		c := NewCachedSearchOrchestrator(o, SearchCacheConfig{})
		for _, site := range []string{"a", "b"} {
			r := searchCacheSite(site, site)
			r.items[0].InfoHash = "shared"
			o.RegisterSite(r)
		}
		q := MultiSiteSearchQuery{SearchQuery: SearchQuery{Keyword: "movie"}, Sites: ids}
		first := cachedSearch(t, c, q)
		require.Len(t, first.Items, 1)
		item := first.Items[0]
		other := "a"
		if item.SourceSite == "a" {
			other = "b"
		}
		_, ok := c.CachedTorrent(item.SourceSite, item.ID)
		require.True(t, ok)
		c.UnregisterSite(other)
		_, ok = c.CachedTorrent(item.SourceSite, item.ID)
		assert.False(t, ok, "合并后的结果可能带有另一站点的链接")
	}
}
