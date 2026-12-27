// Package freewatch 是「等免费再下」（媒体中心 M2b）：记下一个现在不免费的种子要推到哪里，后台定时读它现在的优惠，
// 免费了才推送（照常过免费门禁、磁盘与站点容量闸门，免费结束时暂停），等到期了还没免费就放弃。
package freewatch

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"math/rand/v2"
	"strings"
	"sync"
	"time"

	"go.uber.org/zap"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	ptinternal "github.com/sunerpy/pt-tools/internal"
	"github.com/sunerpy/pt-tools/internal/guard"
	"github.com/sunerpy/pt-tools/models"
	v2 "github.com/sunerpy/pt-tools/site/v2"
)

const (
	// MaxWatching 是最多同时在等几条的默认值（设置里可以改，见 Settings）
	MaxWatching = 200
	// DefaultDays 是默认等待天数的默认值；MaxDays 是最长天数的默认值（设置里都可以改，最长一年）
	DefaultDays = 7
	MaxDays     = 30
	// PerSiteRound 是默认设置下每一轮每个站点最多读几个种子：每小时 120 次摊到每 5 分钟一轮（见 Settings.RoundSlice）
	PerSiteRound = 10
	// NotFreeRetry 是还没免费（或者免费剩得太少、闸门没放行）时隔多久再看的默认值（设置里可以改，实际在 80%–120% 之间随机）
	NotFreeRetry = 30 * time.Minute
	// MaxFailures 是连续读不到几次以后不再等
	MaxFailures = 5
)

// failBackoff 是第 1、2、3、4 次读不到以后隔多久再看。
var failBackoff = []time.Duration{time.Hour, 2 * time.Hour, 4 * time.Hour, 4 * time.Hour}

var (
	ErrInvalid  = errors.New("参数不对")
	ErrNotFound = errors.New("没有这条记录")
)

// 通知的种类（Message.Kind）。
const (
	KindPushed  = "pushed"
	KindExpired = "expired"
	KindFailed  = "failed"
	// KindRound 是一轮里批量、接口登记的到期与不再等合成的一条（#935 P2）
	KindRound = "round"
)

// Message 是要发的一条通知：推送了、到期了、读不到不再等，或者一轮的汇总。Event 由 Notice 生成。
type Message struct {
	Kind  string
	Watch models.FreeWatch
	// Downloader 是推送到的下载器名字（推送了时）
	Downloader string
	// Snapshot 是推送时读到的优惠（推送了时）
	Snapshot *v2.PromotionSnapshot
	// PushError 是推送时下载器报了错、种子其实加进去了（推送了时，见 ownPushPending）：种子可能还暂停着
	PushError bool
	// Error 是最近一次读不到的原因（不再等时）
	Error string
	// Round 是一轮的汇总（KindRound 时）
	Round *Round
}

// Round 是一轮里批量、接口登记的种子的到期与不再等（手动登记的仍然逐条通知）。
type Round struct {
	// Start 是这一轮开始的时间（通知去重用，同一秒里可能有两轮）
	Start   time.Time
	Expired []models.FreeWatch
	Failed  []RoundFailure
}

// RoundFailure 是一轮里不再等的一条与最近一次的原因。
type RoundFailure struct {
	Watch models.FreeWatch
	Error string
}

// empty 报告这一轮有没有要汇总的。
func (r *Round) empty() bool { return r == nil || len(r.Expired)+len(r.Failed) == 0 }

// Config 是等免费的依赖，测试里都换成假的。
type Config struct {
	DB *gorm.DB
	// Site 是注册了、启用着的站点；没有时为 nil
	Site func(name string) v2.Site
	// Fresh 读种子现在的优惠（生产是 internal.FreshPromotion），读不到时返回 nil
	Fresh func(ctx context.Context, site v2.Site, siteName, torrentID string, attemptStart time.Time) *v2.PromotionSnapshot
	// Push 推送（生产是 internal.PushTorrentToDownloader）
	Push func(ctx context.Context, req ptinternal.PushTorrentRequest) (*ptinternal.PushTorrentResult, error)
	// Notify 发通知；为空时不发
	Notify func(ctx context.Context, m Message)
	// SafetyMargin 是免费剩余时间至少要有多少（为空时用 internal.DefaultSafetyMargin）
	SafetyMargin func() time.Duration
	// HR 是批量登记时站点级的 H&R（为空时按站点定义与站点设置算，同 App 推送）
	HR HRFunc
	// Tick 是后台多久跑一轮（为空时是 DefaultTick），每轮每站的读取配额按它摊开每小时上限
	Tick time.Duration
	// Jitter 返回 [0, limit) 里的一个时长，复查间隔加抖动用（为空时随机）
	Jitter func(limit time.Duration) time.Duration
	// Present 报告这些哈希（小写）里哪些已经在下载器里（检查前的本地判断用，为空时不查）
	Present func(ctx context.Context, downloaderID uint, hashes []string) (map[string]bool, error)
	// Search 是搜索订阅用的多站点搜索（生产是带缓存的搜索编排器，#935 P3）；为空时搜索订阅报错不跑
	Search func(ctx context.Context, q v2.MultiSiteSearchQuery) (*v2.MultiSiteSearchResult, error)
	// ReseedState 是推送改为辅种以后辅种现在的情况（#933，生产是 internal.PushReseedStateOf）
	ReseedState func(ctx context.Context, k ptinternal.PushReseedKey) ptinternal.PushReseedState
	Now         func() time.Time
	Logger      *zap.SugaredLogger
}

// Service 管理等免费的记录并做定时检查。
type Service struct {
	cfg Config
	// createMu 让新建（查重、数条数、写入）一条一条来：同一个种子不会同时有两条在等
	createMu sync.Mutex
	// mu 让检查、取消与改到期一条一条来：检查（读优惠、推送）当中不会被取消，取消以后不会再推送
	mu sync.Mutex
}

// New 建服务。
func New(cfg Config) *Service {
	if cfg.Now == nil {
		cfg.Now = time.Now
	}
	// 写进库的时间一律用本地时区（同 internal.DBTime），查询比较用 julianday()：SQLite 按文本存时间，混着时区比文本会差几个小时
	clock := cfg.Now
	cfg.Now = func() time.Time { return ptinternal.DBTime(clock()) }
	if cfg.Logger == nil {
		cfg.Logger = zap.NewNop().Sugar()
	}
	if cfg.SafetyMargin == nil {
		cfg.SafetyMargin = ptinternal.DefaultSafetyMargin
	}
	if cfg.Fresh == nil {
		cfg.Fresh = ptinternal.FreshPromotion
	}
	if cfg.ReseedState == nil {
		cfg.ReseedState = ptinternal.PushReseedStateOf
	}
	if cfg.Push == nil {
		cfg.Push = ptinternal.PushTorrentToDownloader
	}
	if cfg.Tick <= 0 {
		cfg.Tick = DefaultTick
	}
	if cfg.Jitter == nil {
		cfg.Jitter = func(limit time.Duration) time.Duration {
			if limit <= 0 {
				return 0
			}
			return rand.N(limit)
		}
	}
	return &Service{cfg: cfg}
}

// Tick 是后台多久跑一轮。
func (s *Service) Tick() time.Duration { return s.cfg.Tick }

// Supports 报告这个站点能不能等免费：注册了、启用着，而且能读种子详情（读优惠要用）。
func (s *Service) Supports(name string) bool {
	if s.cfg.Site == nil {
		return false
	}
	return canRead(s.cfg.Site(name))
}

func canRead(site v2.Site) bool {
	if site == nil {
		return false
	}
	p, ok := site.(v2.DetailFetcherProvider)
	return ok && p.GetDetailFetcher() != nil
}

// CreateInput 是新建一条等免费：要推的种子、推到哪里（同推送弹窗）、等多久。
type CreateInput struct {
	HRKnown      bool   `json:"-"` // 只由服务端搜索结果设置
	Site         string `json:"site"`
	TorrentID    string `json:"torrent_id"`
	Title        string `json:"title"`
	Subtitle     string `json:"subtitle"`
	SizeBytes    int64  `json:"size_bytes"`
	HasHR        bool   `json:"has_hr"`
	HRSeedTimeH  int    `json:"hr_seed_time_h"`
	DownloaderID uint   `json:"downloader_id"`
	SavePath     string `json:"save_path"`
	Category     string `json:"category"`
	Tags         string `json:"tags"`
	// MediaType、TMDBID、Season 是按条目搜索里带上的条目（可选）
	MediaType string `json:"media_type"`
	TMDBID    int    `json:"tmdb_id"`
	Season    int    `json:"season"`
	// Days 是等多久（1 到设置里的最长天数，默认 30、最多 365；0 是设置里的默认等待天数，默认 7）
	Days int `json:"days"`
}

func clip(s string, n int) string {
	s = strings.TrimSpace(s)
	if len(s) <= n {
		return s
	}
	for n > 0 && s[n]&0xC0 == 0x80 {
		n--
	}
	return s[:n]
}

func (in *CreateInput) normalize(st Settings) error {
	in.Site, in.TorrentID = strings.TrimSpace(in.Site), strings.TrimSpace(in.TorrentID)
	if in.Site == "" || in.TorrentID == "" || len(in.Site) > 64 || len(in.TorrentID) > 128 {
		return fmt.Errorf("%w: 种子的站点或编号不对", ErrInvalid)
	}
	in.Title, in.Subtitle = clip(in.Title, 512), clip(in.Subtitle, 512)
	in.SavePath, in.Category, in.Tags = clip(in.SavePath, 1024), clip(in.Category, 128), clip(in.Tags, 255)
	if in.DownloaderID == 0 {
		return fmt.Errorf("%w: 要选下载器", ErrInvalid)
	}
	if in.Days == 0 {
		in.Days = st.DefaultDays()
	}
	if in.Days < 1 || in.Days > st.MaxDays {
		return fmt.Errorf("%w: 等多久要在 1 到 %d 天之间", ErrInvalid, st.MaxDays)
	}
	in.SizeBytes, in.HRSeedTimeH = max(in.SizeBytes, 0), max(in.HRSeedTimeH, 0)
	switch {
	case in.TMDBID <= 0:
		in.MediaType, in.TMDBID, in.Season = "", 0, 0
	case in.MediaType == models.MediaKindMovie:
		in.Season = 0
	case in.MediaType == models.MediaKindTV:
		in.Season = max(in.Season, 0)
	default:
		return fmt.Errorf("%w: 条目的类型要是电影或剧集", ErrInvalid)
	}
	return nil
}

// Create 新建一条等免费，建好以后马上可以检查（NextCheckAt 是现在）。站点要能读种子详情，下载器要存在并启用；
// 同一个种子已经在等时报错；在等的最多是设置里的条数（见 Settings）。
func (s *Service) Create(ctx context.Context, in CreateInput) (*models.FreeWatch, error) {
	st := s.Settings(ctx)
	if err := in.normalize(st); err != nil {
		return nil, err
	}
	if !s.Supports(in.Site) {
		return nil, fmt.Errorf("%w: 站点 %s 读不了种子详情（或者没有启用），不能等免费", ErrInvalid, in.Site)
	}
	db := s.cfg.DB.WithContext(ctx)
	var dl models.DownloaderSetting
	if err := db.Where("id = ?", in.DownloaderID).Limit(1).Find(&dl).Error; err != nil {
		return nil, fmt.Errorf("读取下载器失败: %w", err)
	}
	if dl.ID == 0 {
		return nil, fmt.Errorf("%w: 下载器不存在", ErrInvalid)
	}
	if !dl.Enabled {
		return nil, fmt.Errorf("%w: 下载器 %s 没有启用", ErrInvalid, dl.Name)
	}
	s.createMu.Lock()
	defer s.createMu.Unlock()
	var n int64
	if err := db.Model(&models.FreeWatch{}).Where("status = ?", models.FreeWatchWatching).Count(&n).Error; err != nil {
		return nil, fmt.Errorf("读取等免费失败: %w", err)
	}
	if n >= int64(st.MaxWatching) {
		return nil, fmt.Errorf("%w: 在等的已经有 %d 条了，先取消一些", ErrInvalid, n)
	}
	var dup int64
	if err := db.Model(&models.FreeWatch{}).Where("status = ? AND lower(site_name) = ? AND torrent_id = ?",
		models.FreeWatchWatching, strings.ToLower(in.Site), in.TorrentID).Count(&dup).Error; err != nil {
		return nil, fmt.Errorf("读取等免费失败: %w", err)
	}
	if dup > 0 {
		return nil, fmt.Errorf("%w: 这个种子已经在等免费了", ErrInvalid)
	}
	now := s.cfg.Now()
	src, hasHR, hours := s.watchHR(in.Site, in.SizeBytes, in.HasHR, in.HRKnown, in.HRSeedTimeH)
	row := &models.FreeWatch{
		SiteName: in.Site, TorrentID: in.TorrentID, Title: in.Title, Subtitle: in.Subtitle, SizeBytes: in.SizeBytes,
		HRSource: src, HasHR: hasHR, HRSeedTimeH: hours, DownloaderID: in.DownloaderID, SavePath: in.SavePath,
		Category: in.Category, Tags: in.Tags, MediaType: in.MediaType, TMDBID: in.TMDBID, Season: in.Season,
		Status: models.FreeWatchWatching, NextCheckAt: &now, ExpiresAt: now.Add(time.Duration(in.Days) * 24 * time.Hour),
		Message: "等第一次检查", Source: SourceManual, CreatedAt: now, UpdatedAt: now,
	}
	if err := db.Create(row).Error; err != nil {
		return nil, fmt.Errorf("保存等免费失败: %w", err)
	}
	return row, nil
}

// Counts 是各状态的条数。
type Counts map[string]int64

// watching 读一条在等的记录。
func (s *Service) watching(ctx context.Context, id uint) (models.FreeWatch, error) {
	var row models.FreeWatch
	if err := s.cfg.DB.WithContext(ctx).Where("id = ?", id).Limit(1).Find(&row).Error; err != nil {
		return row, fmt.Errorf("读取等免费失败: %w", err)
	}
	if row.ID == 0 {
		return row, ErrNotFound
	}
	if row.Status != models.FreeWatchWatching {
		return row, ErrNotWatching
	}
	return row, nil
}

// Cancel 取消一条在等的。
func (s *Service) Cancel(ctx context.Context, id uint) (*models.FreeWatch, error) {
	return s.CancelWithReason(ctx, id, "")
}

// SetExpiry 改一条在等的到期时间：要晚于现在，最多是现在起设置里的最长天数。
func (s *Service) SetExpiry(ctx context.Context, id uint, at time.Time) (*models.FreeWatch, error) {
	now := s.cfg.Now()
	at = ptinternal.DBTime(at)
	if !at.After(now) {
		return nil, fmt.Errorf("%w: 到期时间要晚于现在", ErrInvalid)
	}
	if maxDays := s.Settings(ctx).MaxDays; at.After(now.Add(time.Duration(maxDays) * 24 * time.Hour)) {
		return nil, fmt.Errorf("%w: 最多等到 %d 天以后", ErrInvalid, maxDays)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	row, err := s.watching(ctx, id)
	if err != nil {
		return nil, err
	}
	if err := s.cfg.DB.WithContext(ctx).Model(&models.FreeWatch{}).Where("id = ?", row.ID).
		Updates(map[string]any{"expires_at": at, "updated_at": now}).Error; err != nil {
		return nil, fmt.Errorf("保存等免费失败: %w", err)
	}
	row.ExpiresAt, row.UpdatedAt = at, now
	return &row, nil
}

// roundState 是一轮里共用的东西：设置、各站点这一整点的用量、下载器里已有的种子、要合成一条通知的到期与不再等。
type roundState struct {
	st      Settings
	usage   *roundUsage
	present map[uint]map[string]bool
	// unreachable 是这一轮查不了的下载器（本地判断不再问它）
	unreachable map[uint]bool
	notice      *Round
}

// RunOnce 做一轮（#935 P2）：先把到期的记成过期，再按站点取到点的记录，各站点轮流检查，每个站点读详情的次数不超过
// 这一轮的配额：每小时上限按轮次摊开的切片（默认每轮 10 次），和这一整点还剩的取小。站点里先查搜索结果看到免费的，
// 再查 24 小时内到期的（到期早的先），其余按下次检查时间。读详情以前先用本地记录判断（拉黑、推送过、下载器里已有），
// 这些不花配额。批量、接口登记的到期与不再等这一轮合成一条通知。返回读了几次详情。
func (s *Service) RunOnce(ctx context.Context) int {
	now := s.cfg.Now()
	r := &roundState{st: s.Settings(ctx), notice: &Round{Start: now}}
	// 汇总通知在这一轮结束时发：这一轮超时或停机时 ctx 已经失效，而记录早在轮首就结束了，所以用不会被取消的 ctx 发，
	// 不然这一轮到期、不再等的记录就再也没有通知
	defer s.sendRound(context.WithoutCancel(ctx), r.notice)
	db := s.cfg.DB.WithContext(ctx)
	var expired []models.FreeWatch
	if err := db.Where("status = ? AND julianday(expires_at) <= julianday(?)", models.FreeWatchWatching, now).Order("id").Find(&expired).Error; err != nil {
		s.cfg.Logger.Warnf("[等免费] 读取记录失败: %v", err)
		return 0
	}
	for _, w := range expired {
		s.expire(ctx, w.ID, r)
	}
	r.usage = s.loadUsage(ctx, now)
	defer s.saveUsage(ctx, r.usage, now)
	// 搜索订阅（#935 P3）在检查以前跑：这一轮新登记的、已经免费的种子同一轮就能被检查
	s.runDueSearches(ctx, r)
	now = s.cfg.Now()
	due := db.Model(&models.FreeWatch{}).Where("status = ? AND julianday(next_check_at) <= julianday(?) AND julianday(expires_at) > julianday(?)",
		models.FreeWatchWatching, now, now)
	var sites []string
	if err := due.Session(&gorm.Session{}).Distinct("lower(site_name)").Order("lower(site_name)").Pluck("lower(site_name)", &sites).Error; err != nil {
		s.cfg.Logger.Warnf("[等免费] 读取记录失败: %v", err)
		return 0
	}
	if len(sites) == 0 {
		return 0
	}
	slice := r.st.RoundSlice(s.cfg.Tick)
	soon := now.Add(24 * time.Hour)
	order := clause.OrderBy{Expression: clause.Expr{
		SQL: `CASE WHEN free_hint_at IS NOT NULL AND (last_check_at IS NULL OR julianday(free_hint_at) > julianday(last_check_at)) THEN 0
		WHEN julianday(expires_at) <= julianday(?) THEN 1 ELSE 2 END,
		CASE WHEN julianday(expires_at) <= julianday(?) THEN julianday(expires_at) ELSE 0 END, julianday(next_check_at), id`,
		Vars: []any{soon, soon}, WithoutParentheses: true,
	}}
	type queue struct {
		site  string
		quota int
		rows  []models.FreeWatch
		next  int
	}
	var queues []*queue
	var all []models.FreeWatch
	for _, site := range sites {
		quota := min(slice, r.st.SiteHourlyRequests-r.usage.limited(site))
		if quota <= 0 {
			s.cfg.Logger.Infof("[等免费] %s 这一小时的请求用完了（每小时 %d 次），下一小时再看", site, r.st.SiteHourlyRequests)
			continue
		}
		var rows []models.FreeWatch
		// 多取一些：本地判断处理掉的不花配额
		if err := due.Session(&gorm.Session{}).Where("lower(site_name) = ?", site).Order(order).Limit(quota*2 + 10).Find(&rows).Error; err != nil {
			s.cfg.Logger.Warnf("[等免费] 读取 %s 的记录失败: %v", site, err)
			continue
		}
		queues = append(queues, &queue{site: site, quota: quota, rows: rows})
		all = append(all, rows...)
	}
	r.present = s.presentIn(ctx, all)
	checked := 0
	// 各站点轮流：每次给一个站点读一次详情，对单个站点的请求也分散开
	for busy := true; busy && ctx.Err() == nil; {
		busy = false
		for _, q := range queues {
			for q.quota > 0 && q.next < len(q.rows) && ctx.Err() == nil {
				w := q.rows[q.next]
				q.next++
				if s.precheck(ctx, w, r) {
					continue
				}
				if s.check(ctx, w.ID, r) {
					q.quota--
					checked++
					busy = true
					break
				}
			}
		}
	}
	return checked
}

// expire 把到期的记成过期并通知（批量、接口登记的收进这一轮的汇总）。
func (s *Service) expire(ctx context.Context, id uint, r *roundState) {
	s.mu.Lock()
	defer s.mu.Unlock()
	w, err := s.watching(ctx, id)
	if err != nil || w.ExpiresAt.After(s.cfg.Now()) {
		return
	}
	// 推送已经改为辅种（#933）：辅种还没有结果时这一轮不判到期，辅种成了按已推送结束
	if st := s.reseedState(ctx, w); st.Result == "done" {
		s.reseedDone(ctx, w, st)
		return
	} else if st.Pending() {
		return
	}
	// 上一次自己推送报错（或被打断）、种子其实加进去了，下一次检查以前就到期了：按已推送结束（#973 第六轮评审）；
	// 是别处推送加进去的记成从别处下载（#973 第七轮评审）
	if hit, ok := s.landedAfterOwnError(ctx, w, r); ok {
		s.endLanded(ctx, w, hit, false)
		return
	}
	msg := "等到期了还没免费"
	if w.FirstFreeAt != nil {
		// 读到过免费、一直没推成（刷流一直在管、闸门一直不放行）：不写「还没免费」
		msg = "等到期了：读到过免费，但一直没推成（最近一次：" + w.Message + "）"
	}
	row, ferr := s.finish(ctx, w, models.FreeWatchExpired, models.FreeWatchEndExpired, msg, "", false)
	if ferr != nil {
		return
	}
	if SourceOf(*row) != SourceManual {
		r.notice.Expired = append(r.notice.Expired, *row)
		return
	}
	s.notify(ctx, Message{Kind: KindExpired, Watch: *row})
}

// check 检查一条：读优惠，免费了就推送。返回这次有没有读详情（花了这个站点的配额）。
func (s *Service) check(ctx context.Context, id uint, r *roundState) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	w, err := s.watching(ctx, id)
	if err != nil {
		return false
	}
	if dl, ok := ctx.Deadline(); ok && time.Until(dl) < pushBudget {
		return false
	}
	attempt := s.cfg.Now()
	// 推送已经改为辅种（#933）：辅种成了就结束；辅种进行中、还在等原种子下完时不读站点，过一会儿再看
	if st := s.reseedState(ctx, w); st.Result == "done" {
		s.reseedDone(ctx, w, st)
		return false
	} else if st.Pending() {
		s.later(ctx, w, cmp.Or(st.Message, "在等辅种的结果"), r)
		return false
	}
	// 站点的分享率保护已触发：不读站点、不推送，照常等（不算失败、不推迟到失败退避），恢复保护以后的检查照常推送
	if _, tripped := guard.Default().Tripped(w.SiteName); tripped {
		s.later(ctx, w, guard.BlockedMessage(w.SiteName), r)
		return false
	}
	var site v2.Site
	if s.cfg.Site != nil {
		site = s.cfg.Site(w.SiteName)
	}
	if site == nil {
		s.failed(ctx, w, "站点没有启用或者不存在", r)
		return false
	}
	r.usage.add(w.SiteName, 1, 0, 0)
	snap := s.cfg.Fresh(ctx, site, w.SiteName, w.TorrentID, attempt)
	if snap == nil {
		s.failed(ctx, w, "读不到种子现在的优惠", r)
		return true
	}
	s.recordDiscount(ctx, &w, snap)
	policy := ptinternal.AdmissionPolicy{
		RequireFree: true, PauseOnFreeEnd: true, SafetyMargin: s.cfg.SafetyMargin(),
		SourceKind: ptinternal.SourceKindFreeWatch, AttemptStart: attempt, Clock: s.cfg.Now,
	}
	if d := ptinternal.CheckAdmission(policy, snap, s.cfg.Now()); !d.Allow {
		s.later(ctx, w, notFreeText(snap, d), r)
		return true
	}
	r.usage.add(w.SiteName, 0, 1, 0)
	data, err := site.Download(ctx, w.TorrentID)
	if err != nil {
		s.failed(ctx, w, "免费了，但下载种子文件失败："+err.Error(), r)
		return true
	}
	parsed, perr := v2.ParseTorrent(data)
	if perr == nil && w.HasHR && parsed.Size > 0 && parsed.Size != w.SizeBytes {
		// 登记时可能只有列表估值，推送前用种子文件复核分档时长和上传量基数。
		w.SizeBytes = parsed.Size
		if def, ok := v2.GetDefinitionRegistry().Get(w.SiteName); ok {
			w.HRSeedTimeH = max(w.HRSeedTimeH, def.CalcHRSeedTimeH(parsed.Size))
		}
	}
	if perr == nil && w.KnownHash == "" {
		// 推送以前记下哈希：推送报错、种子其实加进去了时，之后不读详情也能在选的下载器里认出它（见 ownPushPending）；
		// 这一次连续失败到了上限时也要用（见 failed）
		s.rememberHash(ctx, w.ID, parsed.InfoHash)
		w.KnownHash = strings.ToLower(strings.TrimSpace(parsed.InfoHash))
	}
	if w.Title == "" {
		// 登记时没有标题（App 只带了站点与编号，搜索结果也补不上）：用种子文件里的名字，同 App 推送，
		// 任务列表与通知里不留没有标题的记录
		if perr == nil && strings.TrimSpace(parsed.Name) != "" {
			w.Title = clip(parsed.Name, 512)
			if uerr := s.cfg.DB.WithContext(ctx).Model(&models.FreeWatch{}).Where("id = ? AND title = ''", w.ID).
				Update("title", w.Title).Error; uerr != nil {
				s.cfg.Logger.Warnf("[等免费] 补记 #%d 的标题失败: %v", w.ID, uerr)
			}
		}
	}
	req := ptinternal.PushTorrentRequest{
		SiteID: w.SiteName, TorrentID: w.TorrentID, TorrentData: data, Title: w.Title, Category: w.Category, Tags: w.Tags,
		SavePath: w.SavePath, DownloaderID: w.DownloaderID, Source: ptinternal.SourceKindFreeWatch,
		Meta:   &ptinternal.PushTorrentMeta{HRSource: w.HRSource, SizeBytes: w.SizeBytes, HasHR: w.HasHR, HRSeedTimeH: w.HRSeedTimeH},
		Policy: policy, Snapshot: snap, ReseedCheck: ptinternal.ReseedCheckAuto,
	}
	if w.TMDBID > 0 {
		req.Media = &ptinternal.PushMedia{Type: w.MediaType, TMDBID: w.TMDBID, Season: w.Season}
	}
	res, err := s.cfg.Push(ctx, req)
	// 推成了、下载器里本来就有、改为辅种或者在等原种子（#933，辅种任务或等待已经记下了）都算推送有了结果
	done := err == nil && res != nil && (res.Success || res.Skipped || res.Status == ptinternal.PushStatusDuplicate ||
		res.Status == ptinternal.PushStatusReseedQueued || res.Status == ptinternal.PushStatusReseedWaiting)
	// 这次确定没有加进下载器（预检查报错、下载器不可用，或者下载器明确说一个都没加：qBittorrent 5.2 以前的 Fails. 是报错，
	// 5.2 起的 409 是 PushStatusFailed 的结果），上一次也不是自己推送报错、被打断的：不当成被打断，也不按「自己推送报错、
	// 种子其实可能加进去了」处理，不然选的下载器里本来就有的那一份会被记成自己推的、发「已推送」通知。上一次是的照旧按推送
	// 报错记：这一次没加进去说明不了那一次（#986 第 6、7、8 轮评审）
	own := ownPushPending(w)
	rejected := err == nil && res != nil && res.Status == ptinternal.PushStatusFailed
	notAdded := !own && ((err != nil && ptinternal.IsPushNotAdded(err)) || rejected)
	if !done && !notAdded && ctx.Err() != nil {
		// 这一轮超时或停机打断了推送（推送出错、闸门读不到磁盘多半就是因为这个）：第一次只写说明、不推迟，下一轮马上再试；
		// 连着两次被打断按失败退避（不然推送总跑不完时每一轮都重读详情、重下种子文件）
		s.cfg.Logger.Infof("[等免费] 推送「%s」时这一轮被打断: err=%v, ctx=%v", w.Title, err, ctx.Err())
		s.interrupted(context.WithoutCancel(ctx), w, err, r)
		return true
	}
	// 推送已经发生了（加进了下载器，或者下载器里本来就有）：之后记结果、发通知不随这一轮超时或停机取消。不然种子进了下载器、
	// 记录还是「在等」，下一轮的本地判断会把它记成从别处下载，也不发「已推送」的通知
	ctx = context.WithoutCancel(ctx)
	switch {
	case notAdded && err != nil:
		s.failed(ctx, w, pushNotAddedText+err.Error(), r)
	case err != nil:
		s.failed(ctx, w, pushFailedText+err.Error(), r)
	case res == nil:
		s.failed(ctx, w, pushNoResultText, r)
	case res.Status == ptinternal.PushStatusBlockedByGuard:
		// 读完优惠、下完种子文件以后站点的分享率保护触发了：照常等，不算失败
		s.later(ctx, w, "免费了，但"+res.Message, r)
	case res.Status == ptinternal.PushStatusReseedQueued || res.Status == ptinternal.PushStatusReseedWaiting:
		// 推送前辅种（#933）：记下哈希，之后按辅种的结果结束；这期间不再读站点
		s.later(ctx, w, res.Message, r)
		s.setInfoHash(ctx, w.ID, res.TorrentHash)
	case res.Status == ptinternal.PushStatusSkippedElsewhere:
		_, _ = s.finish(ctx, w, models.FreeWatchPushed, models.FreeWatchEndElsewhere, res.Message, res.TorrentHash, true)
	case (res.Status == ptinternal.PushStatusDuplicate || res.Skipped) && s.brushHeld(ctx, w.DownloaderID, res.TorrentHash):
		// 选的下载器里那份是刷流加的：刷流按自己的规则会删，照常等；记下哈希，之后不用读详情就能看它还在不在
		s.later(ctx, w, "免费了，但"+brushHeldText, r)
		s.rememberHash(ctx, w.ID, res.TorrentHash)
	case res.Status == ptinternal.PushStatusDuplicate && ownPushPending(w):
		// 上一次自己推送报错（或被打断）、种子其实加进去了：按已推送结束，照常发通知（#973 第六轮评审）
		s.ownPushed(ctx, w, s.ownHit(ctx, w, "", res.TorrentHash), true)
	case res.Status == ptinternal.PushStatusDuplicate || res.Skipped:
		_, _ = s.finish(ctx, w, models.FreeWatchPushed, models.FreeWatchEndDuplicate, "下载器里已经有这个种子，不用再推", res.TorrentHash, true)
	case res.Success:
		msg := "免费了，已推送"
		if res.Status == ptinternal.PushStatusMonitorDegraded {
			msg += "（免费结束监控没登记上：" + res.Message + "）"
		}
		row, ferr := s.finish(ctx, w, models.FreeWatchPushed, models.FreeWatchEndPushed, msg, res.TorrentHash, true)
		if ferr == nil {
			s.notify(ctx, Message{Kind: KindPushed, Watch: *row, Downloader: s.downloaderName(ctx, w.DownloaderID), Snapshot: snap})
		}
	case rejected && own:
		// 下载器回了一个都没加、上一次是自己推送报错的：照旧按推送报错记，那一次可能其实加进去了
		s.failed(ctx, w, pushFailedText+res.Message, r)
	default:
		// 门禁或闸门没放行（免费剩得太少、磁盘不够、站点做种上限），或者下载器回了一个都没加：过一会儿再看
		s.later(ctx, w, "免费了，但这次没推送："+res.Message, r)
	}
	return true
}

// reseedState 是推送改为辅种以后辅种现在的情况：还没改为辅种（没记下哈希）时是零值。
func (s *Service) reseedState(ctx context.Context, w models.FreeWatch) ptinternal.PushReseedState {
	if w.InfoHash == "" {
		return ptinternal.PushReseedState{}
	}
	return s.cfg.ReseedState(ctx, ptinternal.PushReseedKey{Site: w.SiteName, Hash: w.InfoHash, TorrentID: w.TorrentID})
}

// reseedDone 是辅种成了：按已推送结束，照常发「等到免费了，已推送」的通知（下载器写辅种所在的那台）。
func (s *Service) reseedDone(ctx context.Context, w models.FreeWatch, st ptinternal.PushReseedState) {
	msg := fmt.Sprintf("已在下载器 %s 里辅种，不用再下", st.DownloaderName)
	row, err := s.finish(ctx, w, models.FreeWatchPushed, models.FreeWatchEndPushed, msg, w.InfoHash, false)
	if err == nil {
		s.notify(ctx, Message{Kind: KindPushed, Watch: *row, Downloader: st.DownloaderName})
	}
}

// setInfoHash 记下改为辅种的种子的哈希（推送前辅种以后按它看辅种的结果）。
func (s *Service) setInfoHash(ctx context.Context, id uint, hash string) {
	if hash == "" {
		return
	}
	if err := s.cfg.DB.WithContext(ctx).Model(&models.FreeWatch{}).Where("id = ? AND status = ?", id, models.FreeWatchWatching).
		Update("info_hash", strings.ToLower(hash)).Error; err != nil {
		s.cfg.Logger.Warnf("[等免费] 记下 #%d 的种子哈希失败: %v", id, err)
	}
}

// interruptedText 是推送被这一轮打断时的说明。
const interruptedText = "推送时这一轮被打断，下一轮再试"

// interrupted 记下推送被这一轮打断：第一次只写说明与检查时间（不加失败次数、不推迟）；上一次也是被打断的按失败退避。
func (s *Service) interrupted(ctx context.Context, w models.FreeWatch, err error, r *roundState) {
	if w.Message == interruptedText {
		why := pushTwiceText
		if err != nil {
			why += "：" + err.Error()
		}
		s.failed(ctx, w, why, r)
		return
	}
	now := s.cfg.Now()
	if uerr := s.cfg.DB.WithContext(ctx).Model(&models.FreeWatch{}).Where("id = ? AND status = ?", w.ID, models.FreeWatchWatching).
		Updates(map[string]any{"message": interruptedText, "last_check_at": now, "check_count": w.CheckCount + 1, "updated_at": now}).
		Error; uerr != nil {
		s.cfg.Logger.Warnf("[等免费] 保存「%s」的检查结果失败: %v", w.Title, uerr)
	}
}

// pushBudget 是读详情、下种子、推送至少要留的时间：这一轮剩下的不够时这一条不开始，留到下一轮（还排在前面），
// 免得读了详情、下了种子文件，推送却被这一轮的时限打断。
const pushBudget = 45 * time.Second

// recordDiscount 记下这次读到的优惠与结束时间（没有优惠、长期免费时结束时间为空）；读到免费时记下第一次免费的时间，之后不改
// （免费但结束时间未知也算变免费，只是门禁不放行）。出错只记日志。
func (s *Service) recordDiscount(ctx context.Context, w *models.FreeWatch, snap *v2.PromotionSnapshot) {
	fields := map[string]any{"last_discount": string(snap.Level), "last_discount_end_at": nil}
	if snap.HRMarked {
		w.HRSource = models.NewHRSource(w.HRSite, true)
		w.HasHR = true
		if w.HRSeedTimeH == 0 {
			def, _ := v2.GetDefinitionRegistry().Get(w.SiteName)
			w.HRSeedTimeH = ptinternal.HRSeedTimeH(w.SiteName, def, w.SizeBytes)
		}
		fields["hr_marked"], fields["has_hr"], fields["hr_seed_time_h"] = true, true, w.HRSeedTimeH
	}
	if snap.EndsAt != nil && snap.Level != v2.DiscountNone && snap.Level != "" {
		fields["last_discount_end_at"] = ptinternal.DBTime(*snap.EndsAt)
	}
	if v2.IsFreeTorrent(snap.Level) && snap.Validity != v2.FreeNotFree {
		fields["first_free_at"] = gorm.Expr("COALESCE(first_free_at, ?)", s.cfg.Now())
	}
	if err := s.cfg.DB.WithContext(ctx).Model(&models.FreeWatch{}).Where("id = ?", w.ID).Updates(fields).Error; err != nil {
		s.cfg.Logger.Warnf("[等免费] 记下「%s」的优惠失败: %v", w.Title, err)
	}
}

// notFreeText 是还没免费（或免费剩得太少）时的说明。
func notFreeText(snap *v2.PromotionSnapshot, d ptinternal.AdmissionDecision) string {
	if d.Status == ptinternal.PushStatusRejectedNotFree {
		if t := levelText(snap.Level); t != "" {
			return "还没免费（现在是 " + t + "）"
		}
		return "还没免费"
	}
	return d.Reason
}

// levelText 是不免费的优惠的写法；没有优惠时为空。
func levelText(l v2.DiscountLevel) string {
	switch l {
	case v2.DiscountPercent50:
		return "50%"
	case v2.DiscountPercent30:
		return "30%"
	case v2.DiscountPercent70:
		return "70%"
	case v2.Discount2xUp:
		return "2X 上传"
	case v2.Discount2x50:
		return "2X 50%"
	}
	return ""
}

// later 是还没免费：按设置里的复查间隔再看（在 80%–120% 之间随机，免得一批种子总在同一时刻读站点），连续失败清零。
func (s *Service) later(ctx context.Context, w models.FreeWatch, msg string, r *roundState) {
	now := s.cfg.Now()
	gap := r.st.Recheck()
	next := now.Add(gap*4/5 + s.cfg.Jitter(gap*2/5))
	if err := s.cfg.DB.WithContext(ctx).Model(&models.FreeWatch{}).Where("id = ?", w.ID).Updates(map[string]any{
		"next_check_at": next, "last_check_at": now, "check_count": w.CheckCount + 1, "failures": 0,
		"message": clip(msg, 1024), "updated_at": now,
	}).Error; err != nil {
		s.cfg.Logger.Warnf("[等免费] 保存「%s」的检查结果失败: %v", w.Title, err)
	}
}

// failed 是读不到（站点、详情、下种子、推送出错）：按 failBackoff 退避，连续 MaxFailures 次以后不再等并通知
// （批量、接口登记的收进这一轮的汇总）。
func (s *Service) failed(ctx context.Context, w models.FreeWatch, why string, r *roundState) {
	now := s.cfg.Now()
	fails := w.Failures + 1
	if fails >= MaxFailures {
		// 推送前辅种（#933）还没有结果或者成了：按辅种的结果算，不按没成结束（同 precheck、expire，#973 第八轮评审）
		if st := s.reseedState(ctx, w); st.Result == "done" {
			s.reseedDone(ctx, w, st)
			return
		} else if st.Pending() {
			s.later(ctx, w, cmp.Or(st.Message, "在等辅种的结果"), r)
			return
		}
		// 最后这一次是自己推送报错（或被打断）：先看种子其实加进去了没有，加进去了就不按没成结束（#973 第七轮评审）
		last := w
		last.Message = why
		if hit, ok := s.landedAfterOwnError(ctx, last, r); ok {
			s.endLanded(ctx, w, hit, true)
			return
		}
		w.Failures = fails
		row, err := s.finish(ctx, w, models.FreeWatchFailed, models.FreeWatchEndFailed, fmt.Sprintf("%s（连续 %d 次，不再等）", why, fails), "", true)
		if err != nil {
			return
		}
		if SourceOf(*row) != SourceManual {
			r.notice.Failed = append(r.notice.Failed, RoundFailure{Watch: *row, Error: why})
			return
		}
		s.notify(ctx, Message{Kind: KindFailed, Watch: *row, Error: why})
		return
	}
	wait := failBackoff[min(fails, len(failBackoff))-1]
	next := now.Add(wait)
	if err := s.cfg.DB.WithContext(ctx).Model(&models.FreeWatch{}).Where("id = ?", w.ID).Updates(map[string]any{
		"next_check_at": next, "last_check_at": now, "check_count": w.CheckCount + 1, "failures": fails,
		"message": clip(fmt.Sprintf("%s，%d 小时后再试", why, int(wait/time.Hour)), 1024), "updated_at": now,
	}).Error; err != nil {
		s.cfg.Logger.Warnf("[等免费] 保存「%s」的检查结果失败: %v", w.Title, err)
	}
}

// finish 把一条记成不再等的状态（推送了、过期、取消、失败），endReason 是原因（models.FreeWatchEnd*），返回写好的样子。
// checked 为真时这次是检查的结果（记下检查时间、次数与连续失败次数）。
func (s *Service) finish(ctx context.Context, w models.FreeWatch, status, endReason, msg, hash string, checked bool) (*models.FreeWatch, error) {
	now := s.cfg.Now()
	fields := map[string]any{"status": status, "end_reason": endReason, "next_check_at": nil, "message": clip(msg, 1024), "updated_at": now}
	if checked {
		fields["last_check_at"], fields["check_count"], fields["failures"] = now, w.CheckCount+1, w.Failures
	}
	if hash != "" {
		fields["info_hash"] = strings.ToLower(hash)
	}
	res := s.cfg.DB.WithContext(ctx).Model(&models.FreeWatch{}).Where("id = ? AND status = ?", w.ID, models.FreeWatchWatching).Updates(fields)
	if res.Error != nil {
		s.cfg.Logger.Warnf("[等免费] 保存「%s」的状态失败: %v", w.Title, res.Error)
		return nil, res.Error
	}
	if res.RowsAffected == 0 {
		return nil, ErrNotWatching
	}
	var row models.FreeWatch
	if err := s.cfg.DB.WithContext(ctx).Where("id = ?", w.ID).Limit(1).Find(&row).Error; err != nil {
		return nil, fmt.Errorf("读取等免费失败: %w", err)
	}
	return &row, nil
}

// sendRound 发这一轮的汇总（没有要汇总的不发）。
func (s *Service) sendRound(ctx context.Context, r *Round) {
	if r.empty() {
		return
	}
	s.notify(ctx, Message{Kind: KindRound, Round: r})
}

// EndReasonOf 是一条记录不再等的原因：以前的记录没有写，按状态推断（推送了算等到免费，取消算用户取消）；在等的为空。
func EndReasonOf(w models.FreeWatch) string {
	if w.EndReason != "" {
		return w.EndReason
	}
	switch w.Status {
	case models.FreeWatchPushed:
		return models.FreeWatchEndPushed
	case models.FreeWatchExpired:
		return models.FreeWatchEndExpired
	case models.FreeWatchCanceled:
		return models.FreeWatchEndUser
	case models.FreeWatchFailed:
		return models.FreeWatchEndFailed
	}
	return ""
}

func (s *Service) downloaderName(ctx context.Context, id uint) string {
	var dl models.DownloaderSetting
	if err := s.cfg.DB.WithContext(ctx).Select("id", "name").Where("id = ?", id).Limit(1).Find(&dl).Error; err != nil || dl.ID == 0 {
		return fmt.Sprintf("下载器 %d", id)
	}
	return dl.Name
}

func (s *Service) notify(ctx context.Context, m Message) {
	if s.cfg.Notify != nil {
		s.cfg.Notify(ctx, m)
	}
}
