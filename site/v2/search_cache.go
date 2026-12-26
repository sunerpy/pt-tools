package v2

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"maps"
	"slices"
	"strings"
	"sync"
	"time"
)

// SearchCache provides caching for search results
type SearchCache struct {
	mu      sync.RWMutex
	entries map[string]*searchCacheEntry
	ttl     time.Duration
	maxSize int
	// items 按（站点, 种子编号）索引缓存的结果里的每个种子，同样的过期时间（一键追剧按搜索结果里的种子取条目）
	items map[string]itemCacheEntry
}

type itemCacheEntry struct {
	item      TorrentItem
	expiresAt time.Time
	// 按 InfoHash 合并后可能带有其他站点的下载链接。nil 表示只依赖本站，空切片表示查询了全部站点。
	mergedFrom []string
}

// maxCachedItems 是种子索引最多几条。
const maxCachedItems = 50000

func itemKey(site, id string) string { return strings.ToLower(site) + "\x00" + id }

type searchCacheEntry struct {
	result    *MultiSiteSearchResult
	sites     []string // 按请求范围失效，空表示全部站点，包含搜过却没有命中的站点
	expiresAt time.Time
	createdAt time.Time
}

// SearchCacheConfig holds configuration for SearchCache
type SearchCacheConfig struct {
	// TTL is the time-to-live for cache entries (default: 5 minutes)
	TTL time.Duration `json:"ttl,omitempty"`
	// MaxSize is the maximum number of entries (default: 1000)
	MaxSize int `json:"maxSize,omitempty"`
}

// NewSearchCache creates a new SearchCache
func NewSearchCache(config SearchCacheConfig) *SearchCache {
	if config.TTL <= 0 {
		config.TTL = 5 * time.Minute
	}
	if config.MaxSize <= 0 {
		config.MaxSize = 1000
	}

	return &SearchCache{
		entries: make(map[string]*searchCacheEntry),
		ttl:     config.TTL,
		maxSize: config.MaxSize,
		items:   make(map[string]itemCacheEntry),
	}
}

// Get retrieves a cached search result
func (c *SearchCache) Get(query MultiSiteSearchQuery) (*MultiSiteSearchResult, bool) {
	key := c.hashQuery(query)

	c.mu.RLock()
	entry, ok := c.entries[key]
	c.mu.RUnlock()

	if !ok {
		return nil, false
	}

	if time.Now().After(entry.expiresAt) {
		// Entry expired, remove it
		c.mu.Lock()
		if c.entries[key] == entry {
			delete(c.entries, key)
		}
		c.mu.Unlock()
		return nil, false
	}

	return entry.result, true
}

// Set stores a search result in the cache
func (c *SearchCache) Set(query MultiSiteSearchQuery, result *MultiSiteSearchResult) {
	key := c.hashQuery(query)
	now := time.Now()

	c.mu.Lock()
	defer c.mu.Unlock()

	// Evict old entries if at capacity
	if len(c.entries) >= c.maxSize {
		c.evictOldest()
	}

	sites := append([]string{}, query.Sites...)
	c.entries[key] = &searchCacheEntry{
		result:    result,
		sites:     sites,
		expiresAt: now.Add(c.ttl),
		createdAt: now,
	}
	if result == nil {
		return
	}
	for _, it := range result.Items {
		if it.SourceSite == "" || it.ID == "" {
			continue
		}
		entry := itemCacheEntry{item: it, expiresAt: now.Add(c.ttl)}
		if !query.KeepDuplicates && it.InfoHash != "" && result.TotalResults > len(result.Items) {
			entry.mergedFrom = sites
		}
		c.items[itemKey(it.SourceSite, it.ID)] = entry
	}
	if len(c.items) > maxCachedItems {
		for k, e := range c.items {
			if now.After(e.expiresAt) {
				delete(c.items, k)
			}
		}
		for k := range c.items {
			if len(c.items) <= maxCachedItems {
				break
			}
			delete(c.items, k)
		}
	}
}

// Item 取缓存的搜索结果里的一个种子（按站点与种子编号；过期的不算）。
func (c *SearchCache) Item(site, id string) (TorrentItem, bool) {
	c.mu.RLock()
	e, ok := c.items[itemKey(site, id)]
	c.mu.RUnlock()
	if !ok || time.Now().After(e.expiresAt) {
		return TorrentItem{}, false
	}
	return e.item, true
}

// Delete removes a specific entry from the cache
func (c *SearchCache) Delete(query MultiSiteSearchQuery) {
	key := c.hashQuery(query)

	c.mu.Lock()
	defer c.mu.Unlock()

	delete(c.entries, key)
}

// Clear removes all entries from the cache
func (c *SearchCache) Clear() {
	c.mu.Lock()
	defer c.mu.Unlock()

	c.entries = make(map[string]*searchCacheEntry)
	c.items = make(map[string]itemCacheEntry)
}

// Size returns the number of entries in the cache
func (c *SearchCache) Size() int {
	c.mu.RLock()
	defer c.mu.RUnlock()

	return len(c.entries)
}

// Cleanup removes expired entries from the cache
func (c *SearchCache) Cleanup() int {
	c.mu.Lock()
	defer c.mu.Unlock()

	now := time.Now()
	removed := 0

	for key, entry := range c.entries {
		if now.After(entry.expiresAt) {
			delete(c.entries, key)
			removed++
		}
	}
	for key, e := range c.items {
		if now.After(e.expiresAt) {
			delete(c.items, key)
		}
	}

	return removed
}

// hashQuery creates a hash key for a search query
func (c *SearchCache) hashQuery(query MultiSiteSearchQuery) string {
	// Create a deterministic representation of the query
	data, _ := json.Marshal(query)
	hash := sha256.Sum256(data)
	return hex.EncodeToString(hash[:])
}

// evictOldest removes the oldest entry from the cache
func (c *SearchCache) evictOldest() {
	var oldestKey string
	var oldestTime time.Time

	for key, entry := range c.entries {
		if oldestKey == "" || entry.createdAt.Before(oldestTime) {
			oldestKey = key
			oldestTime = entry.createdAt
		}
	}

	if oldestKey != "" {
		delete(c.entries, oldestKey)
	}
}

// CachedSearchOrchestrator wraps SearchOrchestrator with caching
type CachedSearchOrchestrator struct {
	*SearchOrchestrator
	cache *SearchCache
	// 由 SearchOrchestrator.mu 保护，只在读取缓存、核对和写回时加锁，搜站时不持锁。
	seen, cleared uint64
}

// NewCachedSearchOrchestrator creates a new CachedSearchOrchestrator
func NewCachedSearchOrchestrator(orchestrator *SearchOrchestrator, cacheConfig SearchCacheConfig) *CachedSearchOrchestrator {
	return &CachedSearchOrchestrator{
		SearchOrchestrator: orchestrator,
		cache:              NewSearchCache(cacheConfig),
	}
}

// affected 报告这组查询的站点自 since 后是否变过。调用者持有搜索器的锁。
func (c *CachedSearchOrchestrator) affected(sites []string, since uint64) bool {
	return c.revision != since && (len(sites) == 0 || slices.ContainsFunc(sites, func(id string) bool {
		return c.changedAt[strings.ToLower(id)] > since
	}))
}

// syncSites 在下一次读缓存前合并处理一轮站点更新。如仅重建了同地址的实例，
// 不扫描缓存。只丢弃包含变更站点的查询和该站的单项索引。
func (c *CachedSearchOrchestrator) syncSites() (revision, cleared uint64) {
	c.mu.RLock()
	if c.seen == c.revision {
		revision, cleared = c.seen, c.cleared
		c.mu.RUnlock()
		return revision, cleared
	}
	c.mu.RUnlock()
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.seen != c.revision {
		c.cache.mu.Lock()
		maps.DeleteFunc(c.cache.entries, func(_ string, entry *searchCacheEntry) bool {
			return c.affected(entry.sites, c.seen)
		})
		maps.DeleteFunc(c.cache.items, func(_ string, entry itemCacheEntry) bool {
			return c.changedAt[strings.ToLower(entry.item.SourceSite)] > c.seen ||
				(entry.mergedFrom != nil && c.affected(entry.mergedFrom, c.seen))
		})
		c.cache.mu.Unlock()
		c.seen = c.revision
	}
	return c.seen, c.cleared
}

// Search performs a cached search
func (c *CachedSearchOrchestrator) Search(ctx context.Context, query MultiSiteSearchQuery) (*MultiSiteSearchResult, error) {
	revision, cleared := c.syncSites()
	if !query.RefreshCache {
		if result, ok := c.cache.Get(query); ok {
			return result, nil
		}
	}

	start := time.Now()
	items, errs := c.searchSites(ctx, query)

	// 和站点更新、手动清除互斥，旧请求最后才返回时也不能把旧链接写回来。
	c.mu.RLock()
	defer c.mu.RUnlock()
	if c.affected(query.Sites, revision) {
		// 在合并同一 InfoHash 的资源前去掉旧站点，避免它的链接混入其他站点的结果。
		items = slices.DeleteFunc(items, func(it TorrentItem) bool {
			return c.changedAt[strings.ToLower(it.SourceSite)] > revision
		})
		errs = slices.DeleteFunc(errs, func(e SearchError) bool {
			return c.changedAt[strings.ToLower(e.Site)] > revision
		})
		for _, id := range slices.Sorted(maps.Keys(c.changedAt)) {
			if c.changedAt[id] > revision && (len(query.Sites) == 0 ||
				slices.ContainsFunc(query.Sites, func(site string) bool { return strings.EqualFold(site, id) })) {
				errs = append(errs, SearchError{Site: id, Error: "站点配置已变化，请重新搜索"})
			}
		}
	}
	result := c.searchResult(start, query, items, errs)
	// 有站点出错（超时、限流等）的结果不缓存：否则站点恢复后，同样的查询在 TTL 内仍拿到旧的失败
	if len(result.Errors) == 0 && c.cleared == cleared {
		c.cache.Set(query, result)
	}

	return result, nil
}

// CachedTorrent 取最近搜索结果里的一个种子（按站点与种子编号，与搜索结果同样的过期时间）。
func (c *CachedSearchOrchestrator) CachedTorrent(site, id string) (TorrentItem, bool) {
	c.syncSites()
	return c.cache.Item(site, id)
}

// ClearCache clears the search cache
func (c *CachedSearchOrchestrator) ClearCache() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.cleared++
	c.seen = c.revision
	c.cache.Clear()
}

// CacheSize returns the number of cached entries
func (c *CachedSearchOrchestrator) CacheSize() int {
	c.syncSites()
	return c.cache.Size()
}

// CleanupCache removes expired entries
func (c *CachedSearchOrchestrator) CleanupCache() int {
	c.syncSites()
	return c.cache.Cleanup()
}
