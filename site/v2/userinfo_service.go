package v2

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"go.uber.org/zap"
	"golang.org/x/sync/errgroup"
	"golang.org/x/sync/semaphore"
)

// UserInfoService provides user information management across multiple sites
type UserInfoService struct {
	repo    UserInfoRepo
	sites   map[string]Site
	cache   *userInfoCache
	logger  *zap.Logger
	onSaved UserInfoSavedFunc
	mu      sync.RWMutex
}

// UserInfoSavedFunc 在用户信息保存成功以后调用（FetchAndSave 里 repo.Save 之后，同步执行）：site 是站点 ID，
// cur 是保存的数据，partial 为真表示这次只取到一部分、上传或下载量是沿用上一次的（不该拿来判断增量）。
// 登录探测、手动同步、网页登录后同步都经 FetchAndSave，都会调到它。分享率保护（internal/guard）用它写样本与评估。
type UserInfoSavedFunc func(ctx context.Context, site string, cur UserInfo, partial bool)

// UserInfoServiceConfig holds configuration for UserInfoService
type UserInfoServiceConfig struct {
	Repo     UserInfoRepo
	CacheTTL time.Duration
	Logger   *zap.Logger
	// OnSaved 在每次保存成功以后调用（可以为空），见 UserInfoSavedFunc
	OnSaved UserInfoSavedFunc
}

// userInfoCache provides in-memory caching for user info
type userInfoCache struct {
	mu   sync.RWMutex
	data map[string]cachedUserInfo
	ttl  time.Duration
}

type cachedUserInfo struct {
	info      UserInfo
	expiresAt time.Time
}

// NewUserInfoService creates a new UserInfoService
func NewUserInfoService(config UserInfoServiceConfig) *UserInfoService {
	if config.Repo == nil {
		config.Repo = NewInMemoryUserInfoRepo()
	}
	if config.CacheTTL <= 0 {
		config.CacheTTL = 5 * time.Minute
	}
	if config.Logger == nil {
		config.Logger = zap.NewNop()
	}

	return &UserInfoService{
		repo:  config.Repo,
		sites: make(map[string]Site),
		cache: &userInfoCache{
			data: make(map[string]cachedUserInfo),
			ttl:  config.CacheTTL,
		},
		logger:  config.Logger,
		onSaved: config.OnSaved,
	}
}

// RegisterSite registers a site for user info fetching
func (s *UserInfoService) RegisterSite(site Site) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.sites[site.ID()] = site
	s.logger.Info("Registered site", zap.String("site", site.ID()))
}

// UnregisterSite removes a site from the service
func (s *UserInfoService) UnregisterSite(siteID string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.sites, siteID)
	s.logger.Info("Unregistered site", zap.String("site", siteID))
}

// GetSite returns a registered site by ID
func (s *UserInfoService) GetSite(siteID string) (Site, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	site, ok := s.sites[siteID]
	return site, ok
}

// ListSites returns all registered site IDs
func (s *UserInfoService) ListSites() []string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	ids := make([]string, 0, len(s.sites))
	for id := range s.sites {
		ids = append(ids, id)
	}
	return ids
}

// FetchAndSave fetches user info from a site and saves it.
// 站点没注册时错误包装 ErrSiteNotFound，用户名为空时包装 ErrEmptyUsername；
// 保存失败时同时返回取到的 UserInfo 和包装 ErrUserInfoPersist 的错误（不更新缓存）。
func (s *UserInfoService) FetchAndSave(ctx context.Context, siteID string) (UserInfo, error) {
	s.mu.RLock()
	site, ok := s.sites[siteID]
	s.mu.RUnlock()

	if !ok {
		return UserInfo{}, fmt.Errorf("site %s not registered: %w", siteID, ErrSiteNotFound)
	}

	s.logger.Debug("Fetching user info", zap.String("site", siteID))

	// 失败的原因由调用方记（并发同步时一个站点一行，带原因分类，见 FetchAndSaveAllWithConcurrency）
	info, err := site.GetUserInfo(ctx)
	var partial *PartialUserInfoError
	// keptCore 表示上传或下载量是沿用上一次的：分享率保护不拿这次的结果判断
	keptCore := false
	if errors.As(err, &partial) && strings.TrimSpace(info.Username) != "" {
		// 只取到一部分：缺的字段沿用上一次的；连上传、下载量都缺、又没有上一次的时不保存（免得统计里冒出 0）
		merged, kept, ok := s.fillMissing(ctx, siteID, info, partial.Missing)
		if !ok {
			return UserInfo{}, fmt.Errorf("fetch user info from %s: %w", siteID, err)
		}
		s.logger.Warn(
			"Partial user info, kept previous values",
			zap.String("site", siteID),
			zap.String("reason", FetchFailureReason(partial.Err)),
			zap.Strings("kept", kept),
			zap.Error(partial.Err),
		)
		info, err = merged, nil
		keptCore = missesCore(kept)
	}
	if err != nil {
		return UserInfo{}, fmt.Errorf("fetch user info from %s: %w", siteID, err)
	}
	if strings.TrimSpace(info.Username) == "" {
		return UserInfo{}, fmt.Errorf("fetch user info from %s: %w", siteID, ErrEmptyUsername)
	}
	// 无穷分享率统一记成 InfiniteRatio（站点写「无限」没认出来的、以前记成 -1 的），见 normalizeRatio
	normalizeRatio(&info)

	// Save to repository
	saveCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
	defer cancel()
	if err := s.repo.Save(saveCtx, info); err != nil {
		s.logger.Error(
			"Failed to save user info",
			zap.String("site", siteID),
			zap.Error(err),
		)
		// 站点本身是可达的：把取到的数据一并返回，调用方（如登录探测）可以按它判断站点状态。
		return info, fmt.Errorf("save user info for %s: %w: %w", siteID, ErrUserInfoPersist, err)
	}

	// Update cache
	s.cache.set(siteID, info)
	if s.onSaved != nil {
		s.onSaved(ctx, siteID, info, keptCore)
	}

	// 账号的下载量有两种口径，日志里并列写明：downloaded_billed 是站点计费的下载量（按免费、折扣折算以后
	// 计入分享率），downloaded_actual 是部分站点另外报的实际传输量（站点不报时没有这一项）。
	// 免费种子只让实际下载增长，判断有没有产生计费下载看 downloaded_billed。
	fields := []zap.Field{
		zap.String("site", siteID),
		zap.String("username", info.Username),
		zap.Int64("uploaded", info.Uploaded),
		zap.Int64("downloaded_billed", info.Downloaded),
	}
	if info.TrueDownloaded > 0 {
		fields = append(fields, zap.Int64("downloaded_actual", info.TrueDownloaded))
	}
	s.logger.Info("User info fetched and saved", fields...)

	return info, nil
}

// fillMissing 用上一次保存的数据补上这次没取到的字段；补了哪些一并返回。上传、下载量缺了又没有上一次的时 ok 为假。
func (s *UserInfoService) fillMissing(ctx context.Context, siteID string, info UserInfo, missing []string) (UserInfo, []string, bool) {
	// 部分结果常常是时限到了才回来的：读上一次的记录不跟着这个已经结束的 ctx（和下面保存一样）
	getCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
	defer cancel()
	prev, err := s.repo.Get(getCtx, siteID)
	if err != nil {
		if missesCore(missing) {
			return info, nil, false
		}
		return info, nil, true
	}
	merged, kept := mergeMissingUserInfo(info, prev, missing)
	return merged, kept, true
}

// FetchAndSaveAll fetches user info from all registered sites
func (s *UserInfoService) FetchAndSaveAll(ctx context.Context) ([]UserInfo, []error) {
	s.mu.RLock()
	siteIDs := make([]string, 0, len(s.sites))
	for id := range s.sites {
		siteIDs = append(siteIDs, id)
	}
	s.mu.RUnlock()

	var (
		results []UserInfo
		errors  []error
		mu      sync.Mutex
		wg      sync.WaitGroup
	)

	for _, siteID := range siteIDs {
		wg.Add(1)
		go func(id string) {
			defer wg.Done()

			info, err := s.FetchAndSave(ctx, id)
			mu.Lock()
			defer mu.Unlock()

			if err != nil {
				errors = append(errors, err)
			} else {
				results = append(results, info)
			}
		}(siteID)
	}

	wg.Wait()
	return results, errors
}

// GetUserInfo retrieves user info for a site (from cache or repository)
func (s *UserInfoService) GetUserInfo(ctx context.Context, siteID string) (UserInfo, error) {
	// Check cache first
	if info, ok := s.cache.get(siteID); ok {
		return info, nil
	}

	// Fall back to repository
	info, err := s.repo.Get(ctx, siteID)
	if err != nil {
		return UserInfo{}, err
	}

	// Update cache
	s.cache.set(siteID, info)
	return info, nil
}

// GetAllUserInfo retrieves all stored user info
func (s *UserInfoService) GetAllUserInfo(ctx context.Context) ([]UserInfo, error) {
	return s.repo.ListAll(ctx)
}

// GetAggregated returns aggregated statistics across all sites
func (s *UserInfoService) GetAggregated(ctx context.Context) (AggregatedStats, error) {
	return s.repo.GetAggregated(ctx)
}

// DeleteUserInfo removes user info for a site
func (s *UserInfoService) DeleteUserInfo(ctx context.Context, siteID string) error {
	s.cache.delete(siteID)
	return s.repo.Delete(ctx, siteID)
}

// Cache methods

func (c *userInfoCache) get(siteID string) (UserInfo, bool) {
	c.mu.RLock()
	defer c.mu.RUnlock()

	cached, ok := c.data[siteID]
	if !ok {
		return UserInfo{}, false
	}

	if time.Now().After(cached.expiresAt) {
		return UserInfo{}, false
	}

	return cached.info, true
}

func (c *userInfoCache) set(siteID string, info UserInfo) {
	c.mu.Lock()
	defer c.mu.Unlock()

	c.data[siteID] = cachedUserInfo{
		info:      info,
		expiresAt: time.Now().Add(c.ttl),
	}
}

func (c *userInfoCache) delete(siteID string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	delete(c.data, siteID)
}

func (c *userInfoCache) clear() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.data = make(map[string]cachedUserInfo)
}

// ClearCache clears the user info cache
func (s *UserInfoService) ClearCache() {
	s.cache.clear()
}

// SyncError represents a sync error for a specific site
type SyncError struct {
	Site  string
	Error error
}

// FetchAndSaveAllWithConcurrency fetches user info from all registered sites with concurrency control
// maxConcurrent: maximum number of concurrent requests
// timeout: timeout for each site request
func (s *UserInfoService) FetchAndSaveAllWithConcurrency(
	ctx context.Context,
	maxConcurrent int,
	timeout time.Duration,
) ([]UserInfo, []SyncError) {
	startTime := time.Now()

	s.mu.RLock()
	siteIDs := make([]string, 0, len(s.sites))
	for id := range s.sites {
		siteIDs = append(siteIDs, id)
	}
	s.mu.RUnlock()

	if len(siteIDs) == 0 {
		return nil, nil
	}

	s.logger.Info(
		"Starting concurrent user info fetch",
		zap.Int("sites", len(siteIDs)),
		zap.Int("maxConcurrent", maxConcurrent),
		zap.Duration("timeout", timeout),
	)

	// Use semaphore for concurrency control with errgroup
	sem := semaphore.NewWeighted(int64(maxConcurrent))
	g, gctx := errgroup.WithContext(ctx)

	var mu sync.Mutex
	var results []UserInfo
	var errors []SyncError

	for _, siteID := range siteIDs {
		siteID := siteID // capture loop variable
		g.Go(func() error {
			// Acquire semaphore
			if err := sem.Acquire(gctx, 1); err != nil {
				mu.Lock()
				errors = append(errors, SyncError{Site: siteID, Error: err})
				mu.Unlock()
				return nil // Don't fail the whole operation
			}
			defer sem.Release(1)

			// Create context with timeout for this site
			siteCtx, cancel := context.WithTimeout(gctx, timeout)
			defer cancel()

			siteStartTime := time.Now()
			info, err := s.FetchAndSave(siteCtx, siteID)

			mu.Lock()
			defer mu.Unlock()

			if err != nil {
				s.logger.Warn(
					"Failed to fetch user info",
					zap.String("site", siteID),
					zap.String("reason", FetchFailureReason(err)),
					zap.Duration("duration", time.Since(siteStartTime)),
					zap.Error(err),
				)
				errors = append(errors, SyncError{Site: siteID, Error: err})
			} else {
				s.logger.Debug(
					"Fetched user info successfully",
					zap.String("site", siteID),
					zap.Duration("duration", time.Since(siteStartTime)),
				)
				results = append(results, info)
			}
			return nil
		})
	}

	// Wait for all to complete (errors are collected, not returned)
	_ = g.Wait()

	s.logger.Info(
		"Completed concurrent user info fetch",
		zap.Int("successful", len(results)),
		zap.Int("failed", len(errors)),
		zap.Duration("totalDuration", time.Since(startTime)),
	)

	return results, errors
}

// History 返回带每日快照的仓库；内存仓库没有历史数据，返回 false。
func (s *UserInfoService) History() (UserInfoHistoryRepo, bool) {
	if s == nil || s.repo == nil {
		return nil, false
	}
	h, ok := s.repo.(UserInfoHistoryRepo)
	return h, ok
}
