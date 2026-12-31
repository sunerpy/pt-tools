package scheduler

import (
	"context"
	"errors"
	"sync"
	"time"

	"go.uber.org/zap"

	"github.com/sunerpy/pt-tools/internal/guard"
	"github.com/sunerpy/pt-tools/internal/sitelogin"
)

// 分享率保护的后台：登录探测 6 小时一次太慢（盒子案例两次之间约 350 GiB），所以对有下载入口的站点（启用的刷流任务、
// RSS、等免费、订阅）按设置的间隔刷新用户信息（走站点自己的限速），保存成功以后经 UserInfoServiceConfig.OnSaved
// 由 internal/guard 写样本与评估。探测模式是 manual、disabled 的站点在保护开着时也照此刷新。
// 每一拍还对账（没暂停成的再暂停、没开始成的再开始）；每 6 小时清理一次过期的样本与台账。

const (
	ratioGuardTick           = 5 * time.Minute
	ratioGuardStartupDelay   = 90 * time.Second
	ratioGuardRefreshTimeout = 3 * time.Minute
	ratioGuardPruneEvery     = 6 * time.Hour
	// RatioGuardNotifySource 是保护的通知在 MonitorNotificationLog 里的来源。
	RatioGuardNotifySource = "ratio_guard"
)

// RatioGuardMonitorConfig 是分享率保护后台的依赖。
type RatioGuardMonitorConfig struct {
	Guard *guard.Guard
	// Refresh 刷新一个站点的用户信息并保存（UserInfoService.FetchAndSave）；保存成功以后保护经 OnSaved 评估
	Refresh func(ctx context.Context, site string) error
	// Locker 是登录探测与签到共用的单站锁：站点正在探测时这一拍跳过它（探测保存时同样会评估）
	Locker ProbeLocker
	Clock  sitelogin.Clock
	Logger *zap.SugaredLogger
	Tick   time.Duration
}

// RatioGuardMonitor 按间隔刷新有下载入口的站点的用户信息、对账与清理。
type RatioGuardMonitor struct {
	cfg RatioGuardMonitorConfig

	mu      sync.Mutex
	running bool
	cancel  context.CancelFunc
	wg      sync.WaitGroup
	// attempts 是各站点上次由这里发起刷新的时间：刷新失败的站点也等满一个间隔再试
	attempts  map[string]time.Time
	lastPrune time.Time
}

// NewRatioGuardMonitor 构造后台，不启动。
func NewRatioGuardMonitor(cfg RatioGuardMonitorConfig) *RatioGuardMonitor {
	if cfg.Clock == nil {
		cfg.Clock = sitelogin.NewRealClock()
	}
	if cfg.Logger == nil {
		cfg.Logger = zap.NewNop().Sugar()
	}
	if cfg.Tick <= 0 {
		cfg.Tick = ratioGuardTick
	}
	return &RatioGuardMonitor{cfg: cfg, attempts: map[string]time.Time{}}
}

// Start 启动调度循环；重复调用无效果。
func (m *RatioGuardMonitor) Start() {
	if m == nil || m.cfg.Guard == nil {
		return
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.running {
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	m.cancel = cancel
	m.running = true
	m.wg.Go(func() { m.loop(ctx) })
}

// Stop 停止调度循环并等它退出（包括正在刷新的站点）；重复调用无效果。
func (m *RatioGuardMonitor) Stop() {
	if m == nil {
		return
	}
	m.mu.Lock()
	if !m.running {
		m.mu.Unlock()
		return
	}
	m.running = false
	cancel := m.cancel
	m.mu.Unlock()
	cancel()
	m.wg.Wait()
}

func (m *RatioGuardMonitor) loop(ctx context.Context) {
	select {
	case <-ctx.Done():
		return
	case <-time.After(ratioGuardStartupDelay):
		m.RunOnce(ctx)
	}
	ticker := time.NewTicker(m.cfg.Tick)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			m.RunOnce(ctx)
		}
	}
}

// RunOnce 对账、按需清理，保护开着时刷新到了间隔的站点；返回这一拍刷新了几个站点。
func (m *RatioGuardMonitor) RunOnce(ctx context.Context) int {
	if m == nil || m.cfg.Guard == nil {
		return 0
	}
	g := m.cfg.Guard
	g.Reconcile(ctx)
	now := m.cfg.Clock.Now()
	m.mu.Lock()
	prune := m.lastPrune.IsZero() || now.Sub(m.lastPrune) >= ratioGuardPruneEvery
	if prune {
		m.lastPrune = now
	}
	m.mu.Unlock()
	if prune {
		if err := g.Prune(ctx); err != nil {
			m.cfg.Logger.Warnf("[分享率保护] 清理过期数据失败: %v", err)
		}
	}
	set := g.Settings()
	if !set.Enabled || m.cfg.Refresh == nil {
		return 0
	}
	sites, err := g.ActiveSites(ctx)
	if err != nil {
		m.cfg.Logger.Warnf("[分享率保护] 读取有下载入口的站点失败，这一拍不刷新: %v", err)
		return 0
	}
	refreshed := 0
	for _, site := range sites {
		if ctx.Err() != nil {
			break
		}
		if _, tripped := g.Tripped(site); tripped {
			continue
		}
		last, _ := g.LastSampleAt(ctx, site)
		m.mu.Lock()
		if a := m.attempts[site]; a.After(last) {
			last = a
		}
		m.mu.Unlock()
		if !last.IsZero() && now.Sub(last) < set.Interval() {
			continue
		}
		if m.refresh(ctx, site, now) {
			refreshed++
		}
	}
	return refreshed
}

// refresh 刷新一个站点：站点正在探测或签到时跳过（不记尝试，下一拍再看）。
func (m *RatioGuardMonitor) refresh(ctx context.Context, site string, now time.Time) bool {
	if m.cfg.Locker != nil {
		release, ok := m.cfg.Locker.TryAcquireProbeLock(site)
		if !ok {
			return false
		}
		defer release()
	}
	m.mu.Lock()
	m.attempts[site] = now
	m.mu.Unlock()
	rctx, cancel := context.WithTimeout(ctx, ratioGuardRefreshTimeout)
	defer cancel()
	if err := m.cfg.Refresh(rctx, site); err != nil {
		m.cfg.Logger.Infof("[分享率保护] 刷新 %s 的用户信息失败，下一个间隔再试: %v", site, err)
		return false
	}
	return true
}

// ratioGuardNotifier 把保护的通知写进 MonitorNotifier 的投递表：去重键是站点 + 触发时间，不受静默时段限制。
type ratioGuardNotifier struct{ n *MonitorNotifier }

// NewRatioGuardNotifier 是 guard.Config.Notifier 的生产实现（n 为空或不可用时通知只记日志）。
func NewRatioGuardNotifier(n *MonitorNotifier) guard.Notifier { return ratioGuardNotifier{n: n} }

func (r ratioGuardNotifier) Notify(ctx context.Context, notice guard.Notice) error {
	if !r.n.Enabled() {
		return errors.New("通知服务不可用")
	}
	inserted, err := r.n.Enqueue(ctx, MonitorNotifyEntry{
		Source: RatioGuardNotifySource, Subject: notice.Site, Kind: notice.Kind, EventKey: notice.EventKey,
		Title: notice.Title, Text: notice.Text, ConfIDs: notice.ChannelIDs, BypassQuiet: true, Event: notice.Event,
	})
	if err != nil {
		return err
	}
	if inserted == 0 && !r.n.Logged(ctx, RatioGuardNotifySource, notice.Site, notice.Kind, notice.EventKey) {
		return errors.New("选中的通知通道都不可用（停用或已删除）")
	}
	return nil
}
