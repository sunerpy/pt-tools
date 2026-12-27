package v2

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"go.uber.org/zap"
	"golang.org/x/time/rate"
)

// BaseSite wraps a Driver and provides common functionality like rate limiting and logging.
// It implements the Site interface by delegating to the underlying Driver.
type BaseSite[Req any, Res any] struct {
	id       string
	name     string
	kind     SiteKind
	driver   Driver[Req, Res]
	limiter  *rate.Limiter
	logger   *zap.Logger
	creds    Credentials
	loggedIn bool
	mu       sync.RWMutex
	// searchInterval 是站点要求的两次搜索的最短间隔（见 SiteDefinition.SearchInterval），searches 按它排队；
	// 站点实例重建时新实例接着用旧实例的 searches（见 CarrySearchPacing）
	searchInterval time.Duration
	gateMu         sync.Mutex
	searches       *searchGate
	// 由注册表在返回实例前设置，用来识别重建时搜索地址是否改变。
	searchOrigin searchOrigin
}

func (b *BaseSite[Req, Res]) searchAddress() searchOrigin { return b.searchOrigin }

func (b *BaseSite[Req, Res]) setSearchAddress(origin searchOrigin) { b.searchOrigin = origin }

// BaseSiteConfig holds configuration for creating a BaseSite
type BaseSiteConfig struct {
	ID        string
	Name      string
	Kind      SiteKind
	RateLimit float64 // Requests per second
	RateBurst int     // Maximum burst size
	// SearchInterval 是两次搜索至少隔多久（站点定义的 SearchInterval）；0 是不限
	SearchInterval time.Duration
	Logger         *zap.Logger
}

// NewBaseSite creates a new BaseSite with the given driver and configuration
func NewBaseSite[Req, Res any](driver Driver[Req, Res], config BaseSiteConfig) *BaseSite[Req, Res] {
	// Default rate limit: 1 request per second with burst of 3
	rateLimit := config.RateLimit
	if rateLimit <= 0 {
		rateLimit = 1.0
	}
	rateBurst := config.RateBurst
	if rateBurst <= 0 {
		rateBurst = 3
	}

	logger := config.Logger
	if logger == nil {
		logger = zap.NewNop()
	}

	return &BaseSite[Req, Res]{
		id:             config.ID,
		name:           config.Name,
		kind:           config.Kind,
		driver:         driver,
		limiter:        rate.NewLimiter(rate.Limit(rateLimit), rateBurst),
		logger:         logger,
		searchInterval: max(config.SearchInterval, 0),
		searches:       newSearchGate(),
	}
}

func (b *BaseSite[Req, Res]) searchGate() *searchGate {
	b.gateMu.Lock()
	defer b.gateMu.Unlock()
	return b.searches
}

func (b *BaseSite[Req, Res]) setSearchGate(g *searchGate) {
	b.gateMu.Lock()
	b.searches = g
	b.gateMu.Unlock()
}

// searchGap 是两次搜索至少隔多久：建站点时给的，没给时用驱动带着的站点定义里的 SearchInterval（站点定义可以在建好以后才设上）。
func (b *BaseSite[Req, Res]) searchGap() time.Duration {
	if b.searchInterval > 0 {
		return b.searchInterval
	}
	if sd, ok := any(b.driver).(siteDefinitionDriver); ok {
		if def := sd.GetSiteDefinition(); def != nil && def.SearchInterval > 0 {
			return def.SearchInterval
		}
	}
	return 0
}

// NextSearch 是下一次搜索最早能发出去的时刻（见 SearchPacer）：站点没有搜索间隔时是零值。
func (b *BaseSite[Req, Res]) NextSearch() time.Time {
	if b.searchGap() <= 0 {
		return time.Time{}
	}
	return b.searchGate().nextAt(b.searchGap())
}

// searchTurn 排一次搜索请求：先按站点的搜索间隔排队（见 searchGate.acquire），再拿限速的令牌。返回的 done 在请求发出以后调用
// （done(true)），下一次搜索从那时起再隔一个间隔；没发出去时排队已经还回去了。
func (b *BaseSite[Req, Res]) searchTurn(ctx context.Context) (done func(sent bool), err error) {
	done, err = b.searchGate().acquire(ctx, b.searchGap())
	if err != nil {
		return nil, err
	}
	if err := b.limiter.Wait(ctx); err != nil {
		done(false)
		return nil, err
	}
	return done, nil
}

// ID returns the unique site identifier
func (b *BaseSite[Req, Res]) ID() string {
	return b.id
}

// Name returns the human-readable site name
func (b *BaseSite[Req, Res]) Name() string {
	return b.name
}

// Kind returns the site architecture type
func (b *BaseSite[Req, Res]) Kind() SiteKind {
	return b.kind
}

// Login authenticates with the site
func (b *BaseSite[Req, Res]) Login(ctx context.Context, creds Credentials) error {
	b.mu.Lock()
	defer b.mu.Unlock()

	b.creds = creds
	b.loggedIn = true
	b.logger.Info("Logged in to site", zap.String("site", b.name))
	return nil
}

// IsLoggedIn returns whether the site is currently logged in
func (b *BaseSite[Req, Res]) IsLoggedIn() bool {
	b.mu.RLock()
	defer b.mu.RUnlock()
	return b.loggedIn
}

// Search searches for torrents on the site
func (b *BaseSite[Req, Res]) Search(ctx context.Context, query SearchQuery) ([]TorrentItem, error) {
	// Validate query
	if err := query.Validate(); err != nil {
		return nil, fmt.Errorf("invalid query: %w", err)
	}

	// Prepare request using driver
	req, err := b.driver.PrepareSearch(query)
	if err != nil {
		b.logger.Error("Failed to prepare search request", zap.Error(err))
		return nil, fmt.Errorf("prepare search: %w", err)
	}

	startTime := time.Now()
	b.logger.Debug(
		"Starting search",
		zap.String("site", b.name),
		zap.String("keyword", query.Keyword),
		zap.Bool("freeOnly", query.FreeOnly),
	)

	// Execute request：每次请求（含一时出错以后的重试，见 retryTransient）都先按站点的搜索间隔排队、拿限速的令牌，
	// 请求结束以后才放下一个搜索；等不到时不发请求（ErrSearchThrottled）
	var done func(bool)
	turn := func(ctx context.Context) (err error) {
		done, err = b.searchTurn(ctx)
		return err
	}
	if err = turn(ctx); err != nil {
		if IsSearchThrottled(err) {
			b.logger.Info("Search skipped: site search interval", zap.String("site", b.name), zap.Error(err))
			return nil, err
		}
		b.logger.Warn("Rate limit wait failed", zap.Error(err))
		return nil, fmt.Errorf("rate limit: %w", err)
	}
	res, err := retryTransient(ctx, turn, func() (Res, error) {
		defer done(true)
		return b.driver.Execute(ctx, req)
	})
	if err != nil {
		b.logger.Error("Failed to execute search request", zap.Error(err))
		return nil, fmt.Errorf("execute search: %w", err)
	}

	// Parse response
	items, err := b.driver.ParseSearch(res)
	if err != nil {
		b.logger.Error("Failed to parse search response", zap.Error(err))
		return nil, fmt.Errorf("parse search: %w", err)
	}

	// Set source site for all items
	for i := range items {
		items[i].SourceSite = b.id
	}

	b.logger.Info(
		"Search completed",
		zap.String("site", b.name),
		zap.Int("results", len(items)),
		zap.Duration("duration", time.Since(startTime)),
	)

	return items, nil
}

// GetUserInfo fetches the current user's information
func (b *BaseSite[Req, Res]) GetUserInfo(ctx context.Context) (UserInfo, error) {
	// Rate limiting
	if err := b.limiter.Wait(ctx); err != nil {
		return UserInfo{}, fmt.Errorf("rate limit: %w", err)
	}

	startTime := time.Now()
	b.logger.Debug("Fetching user info", zap.String("site", b.name))

	// Delegate to driver which handles all API calls
	info, err := b.getUserInfo(ctx)
	// 只取到一部分（*PartialUserInfoError）时把取到的部分一起交回去，由 UserInfoService 补上缺的字段再保存；
	// 失败的原因由调用方记（UserInfoService 一次失败只记一行）
	var partial *PartialUserInfoError
	if err != nil && !errors.As(err, &partial) {
		b.logger.Debug("Failed to fetch user info", zap.Error(err))
		return UserInfo{}, fmt.Errorf("get user info: %w", err)
	}

	// Set site and update time
	info.Site = b.id
	info.LastUpdate = time.Now().Unix()

	b.logger.Info(
		"User info fetched",
		zap.String("site", b.name),
		zap.String("username", info.Username),
		zap.Bool("partial", partial != nil),
		zap.Duration("duration", time.Since(startTime)),
	)

	if partial != nil {
		return info, fmt.Errorf("get user info: %w", err)
	}
	return info, nil
}

// userInfoPageRetrier 是取用户信息时自己按页重试的驱动（有站点定义的 NexusPHP 站点，见 fetchUserInfoPage）。
type userInfoPageRetrier interface {
	retriesUserInfoPages() bool
}

// getUserInfo 交给驱动取用户信息。自己按页重试的驱动直接取；别的驱动（M-Team、Rousi 等走 API 的站点）一次取完，
// 遇到一时的错误时整次按指数退避重试，每次重试先等限速的令牌（见 retryTransient）。
func (b *BaseSite[Req, Res]) getUserInfo(ctx context.Context) (UserInfo, error) {
	if r, ok := any(b.driver).(userInfoPageRetrier); ok && r.retriesUserInfoPages() {
		return b.driver.GetUserInfo(ctx)
	}
	return retryTransient(ctx, b.limiter.Wait, func() (UserInfo, error) { return b.driver.GetUserInfo(ctx) })
}

// Download downloads a torrent file by ID
func (b *BaseSite[Req, Res]) Download(ctx context.Context, torrentID string) ([]byte, error) {
	// Rate limiting
	if err := b.limiter.Wait(ctx); err != nil {
		return nil, fmt.Errorf("rate limit: %w", err)
	}
	return b.download(ctx, torrentID)
}

// selfDownloader 是自己按种子编号取种子文件的驱动：要的东西不在 PrepareDownload 那一个请求里。HDDolby 的下载地址要带
// downhash（只在搜索结果里）或者用 Cookie 下载，PrepareDownload 只给得出 /download.php?id=，站点回的是登录页
// （2026-11-02 辅种）。BaseSite 下载时驱动实现了它就交给它。
type selfDownloader interface {
	Download(ctx context.Context, torrentID string) ([]byte, error)
}

// download 执行一次下载，不取限速令牌；调用方负责先 limiter.Wait，保证一次下载只消耗一个令牌。
func (b *BaseSite[Req, Res]) download(ctx context.Context, torrentID string) ([]byte, error) {
	startTime := time.Now()
	b.logger.Debug(
		"Downloading torrent",
		zap.String("site", b.name),
		zap.String("torrentID", torrentID),
	)

	if sd, ok := any(b.driver).(selfDownloader); ok {
		// 一时的错误（网络、5xx）按指数退避再下，每次重试先等限速的令牌（同 DownloadWithHash）
		data, err := retryTransient(ctx, b.limiter.Wait, func() ([]byte, error) { return sd.Download(ctx, torrentID) })
		if err != nil {
			b.logDownloadFailure(torrentID, err)
			return nil, fmt.Errorf("download: %w", err)
		}
		b.logDownloaded(torrentID, len(data), startTime)
		return data, nil
	}

	// Prepare request
	req, err := b.driver.PrepareDownload(torrentID)
	if err != nil {
		b.logger.Error("Failed to prepare download request", zap.Error(err))
		return nil, fmt.Errorf("prepare download: %w", err)
	}

	// Execute request：一时的错误（网络、5xx）按指数退避再发，每次重试先等限速的令牌（见 retryTransient）
	res, err := retryTransient(ctx, b.limiter.Wait, func() (Res, error) { return b.driver.Execute(ctx, req) })
	if err != nil {
		b.logger.Error("Failed to execute download request", zap.Error(err))
		return nil, fmt.Errorf("execute download: %w", err)
	}

	// Parse response（两段式下载的驱动用带 ctx 的版本，第二段请求跟着调用方取消）
	var data []byte
	if p, ok := any(b.driver).(ContextDownloadParser[Res]); ok {
		data, err = p.ParseDownloadContext(ctx, res)
	} else {
		data, err = b.driver.ParseDownload(res)
	}
	if err != nil {
		b.logDownloadFailure(torrentID, err)
		return nil, fmt.Errorf("parse download: %w", err)
	}

	b.logDownloaded(torrentID, len(data), startTime)
	return data, nil
}

// logDownloadFailure 记下没下到种子的原因。站点上已经没有这个种子（删了；IYUU 辅种常遇到）是站点的状态不是故障，记警告。
func (b *BaseSite[Req, Res]) logDownloadFailure(torrentID string, err error) {
	if errors.Is(err, ErrTorrentNotFound) {
		b.logger.Warn("Torrent not found on site", zap.String("torrentID", torrentID), zap.Error(err))
		return
	}
	b.logger.Error("Failed to parse download response", zap.String("torrentID", torrentID), zap.Error(err))
}

func (b *BaseSite[Req, Res]) logDownloaded(torrentID string, size int, startTime time.Time) {
	b.logger.Info(
		"Torrent downloaded",
		zap.String("site", b.name),
		zap.String("torrentID", torrentID),
		zap.Int("size", size),
		zap.Duration("duration", time.Since(startTime)),
	)
}

// Close releases any resources held by the site
func (b *BaseSite[Req, Res]) Close() error {
	b.mu.Lock()
	defer b.mu.Unlock()

	b.loggedIn = false
	b.logger.Info("Site closed", zap.String("site", b.name))
	return nil
}

// CurrentCookie 是驱动现在用的那组 Cookie（续期过就是换发后的，见 session_cookies.go）；驱动没有续期会话时 ok 为假。
func (b *BaseSite[Req, Res]) CurrentCookie() (string, bool) {
	if h, ok := any(b.driver).(SessionCookieHolder); ok {
		return h.CurrentCookie()
	}
	return "", false
}

// siteDefinitionDriver 是带着站点定义的驱动（NexusPHP、M-Team）。
type siteDefinitionDriver interface {
	GetSiteDefinition() *SiteDefinition
}

// BrushList 是驱动的站点定义里写的刷流读列表能力（见 BrushListOf）；驱动不带站点定义、或者定义里没写时为 nil。
func (b *BaseSite[Req, Res]) BrushList() *BrushListConfig {
	if d, ok := any(b.driver).(siteDefinitionDriver); ok {
		if def := d.GetSiteDefinition(); def != nil {
			return def.BrushList
		}
	}
	return nil
}

// GetDriver returns the underlying driver (for testing purposes)
func (b *BaseSite[Req, Res]) GetDriver() Driver[Req, Res] {
	return b.driver
}

// GetRateLimiter returns the rate limiter (for testing purposes)
func (b *BaseSite[Req, Res]) GetRateLimiter() *rate.Limiter {
	return b.limiter
}

// DownloadWithHash downloads a torrent using hash if driver supports it
func (b *BaseSite[Req, Res]) DownloadWithHash(ctx context.Context, torrentID, hash string) ([]byte, error) {
	if err := b.limiter.Wait(ctx); err != nil {
		return nil, fmt.Errorf("rate limit: %w", err)
	}

	if hd, ok := any(b.driver).(HashDownloader); ok {
		// 一时的错误（网络、5xx）按指数退避再下，每次重试先等限速的令牌
		return retryTransient(ctx, b.limiter.Wait, func() ([]byte, error) { return hd.DownloadWithHash(ctx, torrentID, hash) })
	}
	// 上面已取过令牌，回退路径不能再走 Download，否则一次下载会等两次限速。
	return b.download(ctx, torrentID)
}

// Subtitles 是这个站点的字幕（驱动实现了 SubtitleProvider 时；不支持时为 nil）：每次请求先等限速的令牌，
// 一时的错误（网络、5xx）按指数退避再发，重试前同样先等令牌（同下载种子）。
func (b *BaseSite[Req, Res]) Subtitles() SubtitleProvider {
	p, ok := any(b.driver).(SubtitleProvider)
	if !ok {
		return nil
	}
	return limitedSubtitles{p: p, wait: b.limiter.Wait}
}

// limitedSubtitles 给驱动的字幕请求加上站点的限速与重试（见 BaseSite.Subtitles）。
type limitedSubtitles struct {
	p    SubtitleProvider
	wait func(context.Context) error
}

func (l limitedSubtitles) ListSubtitles(ctx context.Context, torrentID string) ([]Subtitle, error) {
	if err := l.wait(ctx); err != nil {
		return nil, fmt.Errorf("rate limit: %w", err)
	}
	return retryTransient(ctx, l.wait, func() ([]Subtitle, error) { return l.p.ListSubtitles(ctx, torrentID) })
}

func (l limitedSubtitles) DownloadSubtitle(ctx context.Context, sub Subtitle) (SubtitleFile, error) {
	if err := l.wait(ctx); err != nil {
		return SubtitleFile{}, fmt.Errorf("rate limit: %w", err)
	}
	return retryTransient(ctx, l.wait, func() (SubtitleFile, error) { return l.p.DownloadSubtitle(ctx, sub) })
}

func (b *BaseSite[Req, Res]) GetDetailFetcher() TorrentDetailFetcher {
	if fetcher, ok := any(b.driver).(TorrentDetailFetcher); ok {
		return fetcher
	}
	return nil
}
