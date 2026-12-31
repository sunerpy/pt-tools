// Package guard 是分享率保护（ratio guard）：站点的计费下载量比 pt-tools 预计的多出很多，或分享率异常下降时，
// 停止这个站点的全部新增下载、暂停它在下载器里还在下载的种子并通知，由用户确认后手动恢复。
//
// 检测的数据有两份：站点用户信息里的上传、计费下载量（每次保存用户信息时 OnUserInfoSaved 写一个样本），
// 和 pt-tools 按种子记的下载字节台账（按下载这一刻的优惠事实分成计费与不计费）。窗口里站点计费的增量减去
// pt-tools 能解释的那部分，就是无法解释的计费下载。
//
// 同步协议（不依赖 PushMutex）：每个站点一把读写锁与内存里的状态（启动时 Load 从库里读入，只在写锁里改）。
// 新增下载的入口在「最后一次查状态」到「加入下载器返回」之间持有这个站点的读锁（Hold）；触发时取写锁、
// 库里条件更新、改内存、放锁，再暂停在下的种子。已经过了检查的加入一定在写锁拿到之前加完，暂停扫描看得到它们；
// 写锁放开以后的加入一律被拒绝。
//
// 本包不依赖 internal（internal/push.go 要调用它）：删除锁 internal.LockRemoval、下载器列表、通知都由 cmd 经 Config 注入。
package guard

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"go.uber.org/zap"
	"gorm.io/gorm"

	"github.com/sunerpy/pt-tools/core"
	"github.com/sunerpy/pt-tools/internal/notify"
	"github.com/sunerpy/pt-tools/models"
	v2 "github.com/sunerpy/pt-tools/site/v2"
	"github.com/sunerpy/pt-tools/thirdpart/downloader"
)

// 触发的信号。
const (
	// SignalBillable 是计费下载异常：窗口内无法解释的计费下载量达到阈值
	SignalBillable = "billable"
	// SignalRatioDrop 是分享率异常下降：扣掉可解释的部分以后分享率降幅达到阈值，且有无法解释的计费下载
	SignalRatioDrop = "ratio_drop"
)

// ErrBlocked 是被分享率保护拦下的错误：errors.Is(err, ErrBlocked) 为真时 err 是 *BlockedError。
var ErrBlocked = errors.New("分享率保护已触发")

// ErrNotTripped 是恢复一个没有触发的站点。
var ErrNotTripped = errors.New("这个站点的分享率保护没有触发")

// BlockedError 是新增下载被拦下：站点、触发时间与信号。Error() 是给用户看的统一文字（BlockedMessage）。
type BlockedError struct {
	Site      string
	TrippedAt time.Time
	Signal    string
}

func (e *BlockedError) Error() string { return BlockedMessage(e.Site) }

// Is 让 errors.Is(err, ErrBlocked) 认得它。
func (e *BlockedError) Is(target error) bool { return target == ErrBlocked }

// BlockedMessage 是新增下载被分享率保护拦下时的统一文字：推送结果、刷流运行记录、RSS 任务状态、qB 兼容入口的日志都用它。
func BlockedMessage(site string) string {
	return fmt.Sprintf("站点 %s 的分享率保护已触发，已停止新增下载；确认原因后到「全局设置 → 分享率保护」恢复", DisplayName(site))
}

// DisplayName 是站点的显示名（站点定义里的名字），认不出的原样返回。
func DisplayName(site string) string {
	if def, ok := v2.GetDefinitionRegistry().Get(normSite(site)); ok && def.Name != "" {
		return def.Name
	}
	return site
}

// Downloader 是一台启用的下载器（cmd 从下载器管理器取，共用实例，不要关闭）。
type Downloader struct {
	ID   uint
	Name string
	DL   downloader.Downloader
}

// Notice 是一条要发的通知（触发或恢复），由 Notifier 交给 scheduler.MonitorNotifier 投递。
type Notice struct {
	// Kind 是 tripped 或 resumed
	Kind string
	Site string
	// EventKey 是去重键（站点 + 触发时间）：同一次触发、同一次恢复只发一次
	EventKey string
	Title    string
	Text     string
	// Event 是消息模板用的事件（notify.EventRatioGuardTripped / EventRatioGuardResumed）
	Event *notify.Event
	// ChannelIDs 为空时发给所有启用的通道
	ChannelIDs []uint
}

// Notifier 投递保护的通知（不受静默时段限制）。生产实现是 scheduler.NewRatioGuardNotifier。
type Notifier interface {
	Notify(ctx context.Context, n Notice) error
}

// Config 是 Guard 的依赖。DB 必填；其余为空时：Settings 用默认值，Downloaders 当作没有下载器，Resolver 用全部内置站点，
// LockRemoval 不加锁（只给测试用），Notifier 不发通知。
type Config struct {
	DB *gorm.DB
	// Settings 读保护设置（core.ConfigStore.RatioGuardSettings）
	Settings func() (core.RatioGuardSettings, error)
	// Downloaders 返回启用的下载器；连不上的放进第二个返回值（每台一条，名字写进错误），err 表示连列表都没读到
	Downloaders func(ctx context.Context) ([]Downloader, []DownloaderError, error)
	// Resolver 按 tracker 认站点
	Resolver func() *v2.TrackerResolver
	// LockRemoval 拿删除锁（internal.LockRemoval）：暂停与恢复在锁里做，和自动删种、刷流暂停不打架
	LockRemoval func(ctx context.Context) (func(), error)
	Notifier    Notifier
	// OnResumed 在保护开始的种子读回确认已在跑以后调用（一台下载器一次，哈希是小写）。cmd 接到 internal 的免费结束监控：
	// 保护暂停期间免费结束了的种子马上按到期策略暂停或删除，不等周期巡检（最多 5 分钟的计费下载）。为空时不调
	OnResumed func(ctx context.Context, downloaderID uint, hashes []string)
	Now       func() time.Time
	Logger    *zap.SugaredLogger
}

// DownloaderError 是一台没读到的下载器。
type DownloaderError struct {
	ID   uint
	Name string
	Err  error
}

func (e DownloaderError) Error() string { return fmt.Sprintf("%s: %v", e.Name, e.Err) }

// TripInfo 是一个已触发站点的内存状态。
type TripInfo struct {
	Site      string
	TrippedAt time.Time
	Signal    string
	Reason    string
}

// TorrentRef 是要开始的已加入种子（HoldStart 用）。DownloaderID 与 InfoHash 都给了时，被拦下的种子记进保护暂停表
// （state=paused），恢复保护时一并开始；不给时只拦不记（调用方自己管恢复，例如刷流停刷时段的恢复）。
type TorrentRef struct {
	DownloaderID uint
	InfoHash     string
	Name         string
}

// siteEntry 是一个站点的锁与内存状态。tripped、info 只在写锁里改；snap 是同一份状态的无锁副本
// （Tripped 读它，持着读锁的调用方再查状态也不会和等写锁的触发互相等）。
type siteEntry struct {
	mu      sync.RWMutex
	tripped bool
	info    TripInfo
	snap    atomic.Pointer[tripSnap]
}

type tripSnap struct {
	tripped bool
	info    TripInfo
}

// set 改状态，调用方持写锁。
func (e *siteEntry) set(tripped bool, info TripInfo) {
	e.tripped, e.info = tripped, info
	e.snap.Store(&tripSnap{tripped: tripped, info: info})
}

func (e *siteEntry) load() (TripInfo, bool) {
	if s := e.snap.Load(); s != nil {
		return s.info, s.tripped
	}
	return TripInfo{}, false
}

// Guard 是分享率保护。方法对 nil 接收者安全：没装保护时一律放行。
type Guard struct {
	cfg Config

	mu    sync.Mutex
	sites map[string]*siteEntry
	// checks 是各站点最近一次评估的结论（只在内存里，页面上显示「上次检测」）
	checks map[string]Check

	// ledgerMu 是全局唯一的台账锁：更新台账与写样本整段在锁里
	ledgerMu sync.Mutex
	// lastRead 是上次读下载器的时间，lastMissing 是那一次没读到的下载器
	lastRead    time.Time
	lastMissing []string

	// reconcileMu 让对账一次只做一个（启动、监控与评估都会调）
	reconcileMu sync.Mutex
}

// New 构造保护，不读库。生产上 New 以后先 Load 再 SetDefault：Load 以前 Hold 当作没有站点触发。
func New(cfg Config) *Guard {
	if cfg.Now == nil {
		cfg.Now = time.Now
	}
	if cfg.Logger == nil {
		cfg.Logger = zap.NewNop().Sugar()
	}
	if cfg.Resolver == nil {
		cfg.Resolver = v2.NewTrackerResolver
	}
	return &Guard{cfg: cfg, sites: map[string]*siteEntry{}, checks: map[string]Check{}}
}

var (
	defaultMu sync.RWMutex
	current   *Guard
)

// SetDefault 装上进程里的保护（cmd 在 Load 以后调用）。入口经 Default() 拿到它；没装时 Default() 为 nil，方法一律放行。
func SetDefault(g *Guard) {
	defaultMu.Lock()
	defer defaultMu.Unlock()
	current = g
}

// Default 是进程里的保护（没装时为 nil，nil 的方法一律放行）。
func Default() *Guard {
	defaultMu.RLock()
	defer defaultMu.RUnlock()
	return current
}

// SwapDefault 换上 g 并返回换回原来的函数（测试用：t.Cleanup(guard.SwapDefault(g))）。
func SwapDefault(g *Guard) (restore func()) {
	defaultMu.Lock()
	prev := current
	current = g
	defaultMu.Unlock()
	return func() { SetDefault(prev) }
}

func normSite(site string) string { return strings.ToLower(strings.TrimSpace(site)) }

func (g *Guard) entry(site string) *siteEntry {
	g.mu.Lock()
	defer g.mu.Unlock()
	e := g.sites[site]
	if e == nil {
		e = &siteEntry{}
		g.sites[site] = e
	}
	return e
}

// Load 从库里读入各站点的状态（启动时调用一次）。
func (g *Guard) Load(ctx context.Context) error {
	if g == nil {
		return nil
	}
	var rows []models.RatioGuardState
	if err := g.cfg.DB.WithContext(ctx).Find(&rows).Error; err != nil {
		return fmt.Errorf("读取分享率保护状态失败: %w", err)
	}
	for _, r := range rows {
		site := normSite(r.Site)
		e := g.entry(site)
		e.mu.Lock()
		e.set(r.State == models.RatioGuardTripped, tripInfoOf(r))
		e.mu.Unlock()
	}
	return nil
}

func tripInfoOf(r models.RatioGuardState) TripInfo {
	info := TripInfo{Site: normSite(r.Site), Signal: r.Signal, Reason: r.Reason}
	if r.TrippedAt != nil {
		info.TrippedAt = r.TrippedAt.UTC()
	}
	return info
}

func noop() {}

// Hold 是新增下载（AddTorrentFileEx / AddTorrentEx）之前的检查：取站点的读锁并查状态。
// 没触发时返回 release，调用方在加入下载器的请求返回以后（成功失败都要）调用，期间一直持锁；已触发时不持锁，
// 返回 *BlockedError（errors.Is(err, ErrBlocked)），release 是空函数。release 可以重复调用。
//
// 持锁期间不要再对同一个站点调 Hold、HoldStart（读锁不可重入：中间有触发在等写锁时会死锁），也不要等别的保护操作。
// site 为空、保护没装（nil）时直接放行。
func (g *Guard) Hold(site string) (release func(), err error) {
	if g == nil {
		return noop, nil
	}
	site = normSite(site)
	if site == "" {
		return noop, nil
	}
	e := g.entry(site)
	e.mu.RLock()
	if e.tripped {
		info := e.info
		e.mu.RUnlock()
		return noop, &BlockedError{Site: site, TrippedAt: info.TrippedAt, Signal: info.Signal}
	}
	var once sync.Once
	return func() { once.Do(e.mu.RUnlock) }, nil
}

// HoldStart 是「开始一个已经加入下载器的种子」之前的检查（startAndConfirm、adoptExistingTorrent 的开始、
// 刷流停刷时段结束时的恢复）：和 Hold 一样取读锁、查状态，没触发时调用方在开始请求返回以后调用 release。
// 已触发时不持锁、返回 *BlockedError；ref 带了下载器与哈希时把种子记进保护暂停表（state=paused），
// 恢复保护时一并开始。记录失败只写日志，照样拦下。
func (g *Guard) HoldStart(ctx context.Context, site string, ref TorrentRef) (release func(), err error) {
	release, err = g.Hold(site)
	if err == nil || ref.DownloaderID == 0 || strings.TrimSpace(ref.InfoHash) == "" {
		return release, err
	}
	if rerr := g.recordHeldStart(ctx, normSite(site), ref); rerr != nil {
		g.cfg.Logger.Warnf("[分享率保护] %s 的种子 %s 没开始，记进暂停表失败: %v", site, ref.InfoHash, rerr)
	}
	return release, err
}

// Tripped 报告站点是否处于已触发状态。不取锁（持着 Hold 的读锁时也能调），是快速判断：刷流一轮开头与择优换种前、
// RSS 轮次、订阅挑候选、等免费用它跳过；真正加入下载器前仍要 Hold。
func (g *Guard) Tripped(site string) (TripInfo, bool) {
	if g == nil {
		return TripInfo{}, false
	}
	site = normSite(site)
	if site == "" {
		return TripInfo{}, false
	}
	return g.entry(site).load()
}

// TrippedSites 是已触发的站点（按站点名排序）。
func (g *Guard) TrippedSites() []TripInfo {
	if g == nil {
		return nil
	}
	g.mu.Lock()
	entries := make(map[string]*siteEntry, len(g.sites))
	for k, v := range g.sites {
		entries[k] = v
	}
	g.mu.Unlock()
	var out []TripInfo
	for site, e := range entries {
		if info, tripped := e.load(); tripped {
			info.Site = site
			out = append(out, info)
		}
	}
	sortTrips(out)
	return out
}

func (g *Guard) settings() core.RatioGuardSettings {
	if g.cfg.Settings == nil {
		return core.DefaultRatioGuardSettings()
	}
	s, err := g.cfg.Settings()
	if err != nil {
		g.cfg.Logger.Warnf("[分享率保护] 读取设置失败，按默认设置: %v", err)
		return core.DefaultRatioGuardSettings()
	}
	return s
}

// Settings 是现在的保护设置。
func (g *Guard) Settings() core.RatioGuardSettings {
	if g == nil {
		return core.DefaultRatioGuardSettings()
	}
	return g.settings()
}

func (g *Guard) now() time.Time { return g.cfg.Now().UTC() }

func (g *Guard) downloaders(ctx context.Context) ([]Downloader, []DownloaderError, error) {
	if g.cfg.Downloaders == nil {
		return nil, nil, nil
	}
	return g.cfg.Downloaders(ctx)
}

func (g *Guard) lockRemoval(ctx context.Context) (func(), error) {
	if g.cfg.LockRemoval == nil {
		return noop, nil
	}
	return g.cfg.LockRemoval(ctx)
}

// siteDisabled 报告站点设置里是不是关掉了分享率保护（读不到时当作没关）。
func (g *Guard) siteDisabled(ctx context.Context, site string) bool {
	var row models.SiteSetting
	err := g.cfg.DB.WithContext(ctx).Select("ratio_guard_disabled").Where("name = ?", site).Limit(1).Find(&row).Error
	return err == nil && row.RatioGuardDisabled
}
