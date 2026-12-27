package v2

import (
	"context"
	"strings"
	"sync"
	"time"

	"go.uber.org/zap"
)

// SearchOrchestrator coordinates concurrent searches across multiple sites
type SearchOrchestrator struct {
	sites      map[string]Site
	normalizer *Normalizer
	deduper    *Deduper
	ranker     *Ranker
	logger     *zap.Logger
	mu         sync.RWMutex
	// 站点更新从底层和带缓存的搜索器都能进来。changedAt 记每个站点最后一次
	// 新增、换地址、切换搜索模式或注销时的序号，注销后保留，供之前发出的多站点搜索核对。
	revision  uint64
	changedAt map[string]uint64
}

// 同一配置地址可能对应不同的搜索接口，种子编号与下载能力也随之变化。
func searchMode(site Site) string {
	if s, ok := site.(interface{ SearchMode() string }); ok {
		return s.SearchMode()
	}
	return ""
}

func sameSearchAddress(a, b Site) bool {
	old, ok1 := a.(registeredSearchSite)
	next, ok2 := b.(registeredSearchSite)
	return ok1 && ok2 && old.searchAddress() != (searchOrigin{}) && old.searchAddress() == next.searchAddress() && searchMode(a) == searchMode(b)
}

// SearchOrchestratorConfig holds configuration for SearchOrchestrator
type SearchOrchestratorConfig struct {
	Logger *zap.Logger
}

// MultiSiteSearchQuery extends SearchQuery with multi-site options
type MultiSiteSearchQuery struct {
	SearchQuery
	// Sites specifies which sites to search (empty means all)
	Sites []string `json:"sites,omitempty"`
	// Timeout is the maximum time to wait for all searches
	Timeout time.Duration `json:"timeout,omitempty"`
	// MinSeeders filters results by minimum seeders
	MinSeeders int `json:"minSeeders,omitempty"`
	// MaxSizeBytes filters results by maximum size
	MaxSizeBytes int64 `json:"maxSizeBytes,omitempty"`
	// MinSizeBytes filters results by minimum size
	MinSizeBytes int64 `json:"minSizeBytes,omitempty"`
	// RawTitles 为真时不规整标题：订阅要按站点上原样的标题解析画质（规整会把 UHD 换成 2160p、x265 换成 H.265）
	RawTitles bool `json:"rawTitles,omitempty"`
	// RefreshCache 让到期的追剧搜索现读站点，仍按站点限速并更新原来的缓存。只供内部调用。
	RefreshCache bool `json:"-"`
	// KeepDuplicates 为真时不按 InfoHash 合并，各站点的结果原样返回：按条目搜索要列出同一资源的每个来源
	// （合并只留一条，其他站点的种子编号与下载入口就丢了）。缓存键是整个查询，两种结果分开缓存
	KeepDuplicates bool `json:"keepDuplicates,omitempty"`
	// SiteFilters 是每个站点自己的分类筛选（站点 ID → 筛选）：搜索时把这个站点那一份放进它的 SearchQuery.Filters，
	// 别的站点拿到的是空的。多站点搜索时 SearchQuery.Filters 不起作用（每个站点都会被这里的那一份替换）。
	// 写进缓存键：筛选不同的搜索分开缓存。
	SiteFilters map[string]SearchFilters `json:"siteFilters,omitempty"`
}

// MultiSiteSearchResult contains results from a multi-site search
type MultiSiteSearchResult struct {
	// Items contains deduplicated and ranked torrent items
	Items []TorrentItem `json:"items"`
	// TotalResults is the total number of results before deduplication
	TotalResults int `json:"totalResults"`
	// SiteResults contains per-site result counts
	SiteResults map[string]int `json:"siteResults"`
	// Errors contains any errors that occurred during search
	Errors []SearchError `json:"errors,omitempty"`
	// Duration is how long the search took
	Duration time.Duration `json:"duration"`
}

// SearchError represents an error from a specific site
type SearchError struct {
	Site  string `json:"site"`
	Error string `json:"error"`
	// Throttled 为真时这个站点这次没有搜：站点要求的搜索间隔还没到，调用方等不了（ErrSearchThrottled），不是站点出了错
	Throttled bool `json:"throttled,omitempty"`
}

// NewSearchOrchestrator creates a new SearchOrchestrator
func NewSearchOrchestrator(config SearchOrchestratorConfig) *SearchOrchestrator {
	if config.Logger == nil {
		config.Logger = zap.NewNop()
	}

	return &SearchOrchestrator{
		sites:      make(map[string]Site),
		changedAt:  make(map[string]uint64),
		normalizer: NewNormalizer(),
		deduper:    NewDeduper(),
		ranker:     NewRanker(RankerConfig{}),
		logger:     config.Logger,
	}
}

// RegisterSite adds a site to the orchestrator
func (o *SearchOrchestrator) RegisterSite(site Site) {
	o.mu.Lock()
	defer o.mu.Unlock()
	if !sameSearchAddress(o.sites[site.ID()], site) {
		o.revision++
		o.changedAt[strings.ToLower(site.ID())] = o.revision
	}
	o.sites[site.ID()] = site
	o.logger.Info("Registered site for search", zap.String("site", site.ID()))
}

// UnregisterSite removes a site from the orchestrator
func (o *SearchOrchestrator) UnregisterSite(siteID string) {
	o.mu.Lock()
	defer o.mu.Unlock()
	if _, ok := o.sites[siteID]; !ok {
		return
	}
	o.revision++
	o.changedAt[strings.ToLower(siteID)] = o.revision
	delete(o.sites, siteID)
	o.logger.Info("Unregistered site from search", zap.String("site", siteID))
}

// ListSites returns all registered site IDs
func (o *SearchOrchestrator) ListSites() []string {
	o.mu.RLock()
	defer o.mu.RUnlock()
	ids := make([]string, 0, len(o.sites))
	for id := range o.sites {
		ids = append(ids, id)
	}
	return ids
}

// GetSite returns a registered site by ID, or nil if not found
func (o *SearchOrchestrator) GetSite(siteID string) Site {
	o.mu.RLock()
	defer o.mu.RUnlock()
	return o.sites[siteID]
}

// Search performs a concurrent search across multiple sites
func (o *SearchOrchestrator) Search(ctx context.Context, query MultiSiteSearchQuery) (*MultiSiteSearchResult, error) {
	start := time.Now()
	items, errs := o.searchSites(ctx, query)
	return o.searchResult(start, query, items, errs), nil
}

// searchSites 只收集各站点原始结果，供带缓存的搜索在去重以前排除已失效的来源。
func (o *SearchOrchestrator) searchSites(ctx context.Context, query MultiSiteSearchQuery) ([]TorrentItem, []SearchError) {
	// Apply timeout if specified
	if query.Timeout > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, query.Timeout)
		defer cancel()
	}

	// Determine which sites to search
	sitesToSearch := o.getSitesToSearch(query.Sites)
	if len(sitesToSearch) == 0 {
		return []TorrentItem{}, nil
	}

	return o.searchConcurrently(ctx, sitesToSearch, query.SearchQuery, query.SiteFilters)
}

func (o *SearchOrchestrator) searchResult(start time.Time, query MultiSiteSearchQuery, results []TorrentItem, errors []SearchError) *MultiSiteSearchResult {
	// Normalize titles
	if !query.RawTitles {
		for i := range results {
			results[i].Title = o.normalizer.NormalizeTitle(results[i].Title)
		}
	}

	// Apply filters
	results = o.applyFilters(results, query)

	// Deduplicate by InfoHash
	totalBeforeDedup := len(results)
	if !query.KeepDuplicates {
		results = o.deduper.Deduplicate(results)
	}

	// Rank results
	results = o.ranker.Rank(results)

	// Build site results map
	siteResults := make(map[string]int)
	for _, item := range results {
		siteResults[item.SourceSite]++
	}

	return &MultiSiteSearchResult{
		Items:        results,
		TotalResults: totalBeforeDedup,
		SiteResults:  siteResults,
		Errors:       errors,
		Duration:     time.Since(start),
	}
}

// getSitesToSearch returns the sites to search based on the query
func (o *SearchOrchestrator) getSitesToSearch(requestedSites []string) []Site {
	o.mu.RLock()
	defer o.mu.RUnlock()

	if len(requestedSites) == 0 {
		// Search all sites
		sites := make([]Site, 0, len(o.sites))
		for _, site := range o.sites {
			sites = append(sites, site)
		}
		return sites
	}

	// Search only requested sites
	sites := make([]Site, 0, len(requestedSites))
	for _, siteID := range requestedSites {
		if site, ok := o.sites[siteID]; ok {
			sites = append(sites, site)
		}
	}
	return sites
}

// searchConcurrently executes searches on multiple sites concurrently.
// 每个站点拿一份自己的查询：Filters 换成 siteFilters 里这个站点的那一份（没有就是空的）。
func (o *SearchOrchestrator) searchConcurrently(ctx context.Context, sites []Site, query SearchQuery, siteFilters map[string]SearchFilters) ([]TorrentItem, []SearchError) {
	var (
		results []TorrentItem
		errors  []SearchError
		mu      sync.Mutex
		wg      sync.WaitGroup
	)

	startTime := time.Now()
	o.logger.Info(
		"Starting concurrent search",
		zap.Int("siteCount", len(sites)),
		zap.String("keyword", query.Keyword),
	)

	for _, site := range sites {
		q := query
		q.Filters = siteFilters[site.ID()]
		wg.Add(1)
		go func(s Site, q SearchQuery) {
			defer wg.Done()
			siteStart := time.Now()

			// Check context before starting
			select {
			case <-ctx.Done():
				mu.Lock()
				errors = append(errors, SearchError{
					Site:  s.ID(),
					Error: ctx.Err().Error(),
				})
				mu.Unlock()
				return
			default:
			}

			o.logger.Debug("Searching site", zap.String("site", s.ID()), zap.String("keyword", q.Keyword))

			items, err := s.Search(ctx, q)
			siteDuration := time.Since(siteStart)

			mu.Lock()
			defer mu.Unlock()

			if err != nil {
				o.logger.Warn(
					"Search failed",
					zap.String("site", s.ID()),
					zap.Duration("duration", siteDuration),
					zap.Error(err),
				)
				errors = append(errors, SearchError{
					Site:      s.ID(),
					Error:     err.Error(),
					Throttled: IsSearchThrottled(err),
				})
				return
			}

			o.logger.Info(
				"Site search completed",
				zap.String("site", s.ID()),
				zap.Int("results", len(items)),
				zap.Duration("duration", siteDuration),
			)
			results = append(results, items...)
		}(site, q)
	}

	wg.Wait()
	o.logger.Info(
		"All site searches completed",
		zap.Int("totalResults", len(results)),
		zap.Int("errorCount", len(errors)),
		zap.Duration("totalDuration", time.Since(startTime)),
	)
	return results, errors
}

// applyFilters applies query filters to results
func (o *SearchOrchestrator) applyFilters(items []TorrentItem, query MultiSiteSearchQuery) []TorrentItem {
	if query.MinSeeders == 0 && query.MaxSizeBytes == 0 && query.MinSizeBytes == 0 && !query.FreeOnly {
		return items
	}

	filtered := make([]TorrentItem, 0, len(items))
	for _, item := range items {
		// Filter by minimum seeders
		if query.MinSeeders > 0 && item.Seeders < query.MinSeeders {
			continue
		}

		// Filter by maximum size
		if query.MaxSizeBytes > 0 && item.SizeBytes > query.MaxSizeBytes {
			continue
		}

		// Filter by minimum size
		if query.MinSizeBytes > 0 && item.SizeBytes < query.MinSizeBytes {
			continue
		}

		// Filter by free only
		if query.FreeOnly && !item.IsFree() {
			continue
		}

		filtered = append(filtered, item)
	}

	return filtered
}
