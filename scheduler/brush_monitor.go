package scheduler

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"math"
	"net/url"
	"slices"
	"strings"
	"sync"
	"time"

	"go.uber.org/zap"
	"gorm.io/gorm"

	ptinternal "github.com/sunerpy/pt-tools/internal"
	"github.com/sunerpy/pt-tools/internal/guard"
	"github.com/sunerpy/pt-tools/internal/sitelogin"
	"github.com/sunerpy/pt-tools/models"
	v2 "github.com/sunerpy/pt-tools/site/v2"
	"github.com/sunerpy/pt-tools/thirdpart/downloader"
	"github.com/sunerpy/pt-tools/thirdpart/downloader/qbit"
)

const (
	brushTick         = time.Minute
	brushStartupDelay = 45 * time.Second
	// 一轮运行（列种子、搜索、逐个下载推送、删种）的总预算
	brushRunTimeout = 5 * time.Minute
	// brushSearchTimeout 是读一次种子列表的时限：一时的网络错误按指数退避重试（site/v2 的 retryTransient），
	// 三次各 30 秒加上中间的等待要一百秒上下
	brushSearchTimeout = 2 * time.Minute
	brushFetchTimeout  = 60 * time.Second
	// 采样只为低速规则保留；窗口最长 24 小时，留两倍
	brushSampleRetention = 48 * time.Hour
	brushPruneEvery      = time.Hour
	brushSource          = models.DownloadSourceBrush
	// 一轮里连续这么多个种子文件下载或解析失败就停止加种
	brushMaxFetchFailures = 3
)

// ErrBrushBusy 表示这个任务正在运行（定时一轮与手动「立即运行」不会同时跑）。
var ErrBrushBusy = errors.New("刷流任务正在运行，请稍后再试")

// BrushSites 按站点名取共享站点实例；生产环境取 UserInfoService 里注册的实例，与搜索、登录探测共用限速器。
type BrushSites interface {
	BrushSite(siteName string) (v2.Site, bool)
}

// BrushSitesFunc 把函数适配为 BrushSites。
type BrushSitesFunc func(siteName string) (v2.Site, bool)

func (f BrushSitesFunc) BrushSite(siteName string) (v2.Site, bool) { return f(siteName) }

// BrushDownloaders 按 ID 取下载器实例（列种子、删种）与它的名称。
type BrushDownloaders interface {
	BrushDownloader(id uint) (downloader.Downloader, string, error)
}

// BrushDownloadersFunc 把函数适配为 BrushDownloaders。
type BrushDownloadersFunc func(id uint) (downloader.Downloader, string, error)

func (f BrushDownloadersFunc) BrushDownloader(id uint) (downloader.Downloader, string, error) {
	return f(id)
}

// BrushPushFunc 是推送入口，默认 internal.PushTorrentToDownloader（磁盘预算与站点容量闸门都在里面）。
type BrushPushFunc func(ctx context.Context, req ptinternal.PushTorrentRequest) (*ptinternal.PushTorrentResult, error)

// BrushMonitorConfig 是 BrushMonitor 的依赖。
type BrushMonitorConfig struct {
	DB          *gorm.DB
	Sites       BrushSites
	Downloaders BrushDownloaders
	Push        BrushPushFunc
	Clock       sitelogin.Clock
	Logger      *zap.SugaredLogger
	Tick        time.Duration
	// Location 是统计按天归档的时区，默认进程时区（time.Local）。
	Location *time.Location
	// Sleep 是两次读列表之间等站点要求的间隔（BrushList.MinInterval）用的，默认按真实时间等、ctx 结束时提前返回；
	// 测试换成推进假时钟的。
	Sleep func(ctx context.Context, d time.Duration) error
}

// BrushRunResult 是一轮运行的摘要，也是「立即运行」接口的返回值。
type BrushRunResult struct {
	TaskID   uint `json:"task_id"`
	Sampled  int  `json:"sampled"`
	Removed  int  `json:"removed"`
	Gone     int  `json:"gone"`
	Listed   int  `json:"listed"`
	Eligible int  `json:"eligible"`
	Added    int  `json:"added"`
	// ListRead 是这一轮读没读站点列表；为假时 Listed、Eligible、Added 没有意义（任务关闭、不在运行时段、开始时就到了
	// 限额，或者读完列表以前出错，这一轮都在读列表以前结束）
	ListRead bool `json:"list_read"`
	// Paused、Resumed 是这一轮在不加种的时段里暂停、可以加种以后恢复的种子数（#932 P3）
	Paused  int      `json:"paused,omitempty"`
	Resumed int      `json:"resumed,omitempty"`
	Skipped []string `json:"skipped,omitempty"`
	Errors  []string `json:"errors,omitempty"`
	// Rejected 是列表里不符合入场条件的原因与个数（多的在前），一个都不符合时 Summary 写出前两条
	Rejected []BrushReject `json:"rejected,omitempty"`
	// Stopped 说明这一轮为什么没有继续加种（限额已满、推送被闸门拒绝等）；为空表示列表里能加的都加了。
	Stopped string `json:"stopped,omitempty"`
	// Scope 是这一轮读了哪些列表（只对 M-Team，例如「M-Team 综合区、成人区第 1 页」），写在 Summary 前面，
	// 免得把整张列表的汇总读成某一个种子的判定；别的站点为空。
	Scope string `json:"scope,omitempty"`

	// log 收集这一轮的步骤，跑完写进运行记录（见 brush_runlog.go）
	log *brushRunLog
}

// BrushReject 是这一轮不符合入场条件的一类原因与个数。
type BrushReject struct {
	Reason string `json:"reason"`
	Count  int    `json:"count"`
}

// brushRejectHRUnknown 是有 H&R、做种要求未知时的拒收原因：站点定义里没有、站点设置里也没填（#727）。
const brushRejectHRUnknown = "H&R 要求的做种时长未知"

// brushRejectHRNoSize 是有 H&R、做种要求未知、站点设置里填了上传量要求（#542），但看不出体积时的拒收原因。
const brushRejectHRNoSize = "H&R 做种时长未知，体积也未知，没法按上传量判断"

// brushStopDisabled 是任务关闭时的停止原因：关闭的任务「立即运行」只采样、删种，不读列表、不加种。网页按它给黄色
// 提示（与前端 DISABLED_STOP_REASON 一致）。
const brushStopDisabled = "任务已关闭，不加种"

// brushStopRatioGuard 是站点的分享率保护已触发时这一轮的停止原因：不加种、不换种（采样与删种照常，任务开关不动）。
// 怎么恢复写在运行记录的上一步里（guard.BlockedMessage）。网页按它显示原因（与前端的常量一致）。
const brushStopRatioGuard = "分享率保护已停止加种"

// brushRejectDiscount 是优惠类型不在任务允许范围时的拒收原因，优惠类型写中文名（与前端 BRUSH_DISCOUNTS 一致）。
func brushRejectDiscount(d v2.DiscountLevel) string {
	return fmt.Sprintf("优惠类型 %s 不在允许范围", brushDiscountLabel(d))
}

// rejectSummary 是一个都不符合时写进 Summary 的原因（最多两条）；要求未知时提示去站点设置里填，
// 普通种被拦时提示把「无优惠」加进优惠类型（#941）。
func (r BrushRunResult) rejectSummary() string {
	if r.Eligible > 0 || len(r.Rejected) == 0 {
		return ""
	}
	var reasons []string
	hrHint, noneHint := false, false
	noneReason := brushRejectDiscount(v2.DiscountNone)
	for i, rj := range r.Rejected {
		if i == 2 {
			break
		}
		reasons = append(reasons, fmt.Sprintf("%s %d 个", rj.Reason, rj.Count))
		hrHint = hrHint || rj.Reason == brushRejectHRUnknown
		noneHint = noneHint || rj.Reason == noneReason
	}
	s := "不符合的原因：" + strings.Join(reasons, "、")
	if hrHint {
		s += "（可以在站点设置里填写 H&R 做种要求）"
	}
	if noneHint {
		s += "（要收没有优惠的普通种，把「无优惠」加进优惠类型，手机上填 NONE）"
	}
	return s
}

// Summary 是写进任务 last_result 的一句话。没读列表的一轮（关闭的任务手动运行、不在运行时段、开始时就到了限额）
// 不写「列表 0 个」，停止原因在前、写明这一轮没读列表：不然看起来像站点返回了空列表。
func (r BrushRunResult) Summary() string {
	if !r.ListRead {
		var parts []string
		if r.Stopped != "" {
			parts = append(parts, r.Stopped)
		}
		parts = append(parts, "这一轮没读列表")
		return strings.Join(append(parts, r.handledParts()...), "，")
	}
	parts := []string{fmt.Sprintf("列表 %d 个、符合条件 %d 个、加入 %d 个", r.Listed, r.Eligible, r.Added)}
	if r.Scope != "" {
		parts[0] = r.Scope + "：" + parts[0]
	}
	if s := r.rejectSummary(); s != "" {
		parts = append(parts, s)
	}
	parts = append(parts, r.handledParts()...)
	if r.Stopped != "" {
		parts = append(parts, r.Stopped)
	}
	return strings.Join(parts, "，")
}

// handledParts 是这一轮处理已加入的种子的计数（删除、已不在下载器里、暂停、恢复），有才写。
func (r BrushRunResult) handledParts() []string {
	var parts []string
	if r.Removed > 0 {
		parts = append(parts, fmt.Sprintf("删除 %d 个", r.Removed))
	}
	if r.Gone > 0 {
		parts = append(parts, fmt.Sprintf("%d 个已不在下载器里", r.Gone))
	}
	if r.Paused > 0 {
		parts = append(parts, fmt.Sprintf("暂停 %d 个没下完的", r.Paused))
	}
	if r.Resumed > 0 {
		parts = append(parts, fmt.Sprintf("恢复 %d 个", r.Resumed))
	}
	return parts
}

// BrushMonitor 按任务的间隔运行刷流：每一轮先给任务名下的种子采样、按删种规则删除，再从站点的免费列表里
// 按入场条件挑种子，在限额之内经 PushTorrentToDownloader 推送（磁盘与站点容量闸门不变）。
// 只处理带本任务标签、并且有 BrushTorrent 记录的种子。
type BrushMonitor struct {
	cfg  BrushMonitorConfig
	repo *models.BrushRepository

	// root 在 Stop 时取消：定时与手动运行的每一轮都挂在它下面，Stop 等它们全部退出
	root       context.Context
	rootCancel context.CancelFunc
	runs       sync.WaitGroup

	mu        sync.Mutex
	running   bool
	stopped   bool
	wg        sync.WaitGroup
	busy      map[uint]bool
	siteLocks map[string]*sync.Mutex
	lastPrune time.Time
	// created 是监控建好的时刻：早于它开始、还写着进行中的运行是上一个进程留下的
	created time.Time
	// beforeRemoveLock 是测试钩子：决定删一个种子以后、拿删除锁以前调用（模拟这期间网页点了保留、取消保留）
	beforeRemoveLock func(bt models.BrushTorrent)
	// beforePauseLock 是测试钩子：决定暂停一个种子以后、拿删除锁以前调用（模拟这期间网页点了保留）
	beforePauseLock func(bt models.BrushTorrent)

	// sameData 是推送前辅种（#933）查到下载器里已有这份数据、没收的种子（键是「站点|编号」，值是记下的时间）：
	// sameDataTTL 内挑候选时跳过，不再每轮重新下它的种子文件。只在内存里，重启后清空
	sameMu   sync.Mutex
	sameData map[string]time.Time
	// placed 是推送时被放置闸门拒绝（同一个种子已在别的下载器里并受免费结束监控）的种子（键是小写站点|推往的下载器编号|站内编号，
	// 值是记下的时间，也由 sameMu 保护）：placedTTL 内这个站点推往同一台下载器的任务挑候选时跳过，不再每轮重新下它的种子文件。
	// 闸门只拦推往别的下载器的，推往另一台下载器的任务不受影响。不管推送前辅种开没开都记，只在内存里，重启后清空
	placed map[string]time.Time
}

// sameDataTTL 是下载器里已有这份数据、没收的种子多久以内不再挑。
const sameDataTTL = 24 * time.Hour

// placedTTL 是已在别的下载器里受免费结束监控、没收的种子多久以内不再挑。
const placedTTL = 24 * time.Hour

// noteSameData 记下这个种子下载器里已有这份数据（不收）。
func (m *BrushMonitor) noteSameData(site, id string) {
	m.sameMu.Lock()
	defer m.sameMu.Unlock()
	if m.sameData == nil {
		m.sameData = map[string]time.Time{}
	}
	now := m.cfg.Clock.Now()
	for k, at := range m.sameData {
		if now.Sub(at) >= sameDataTTL {
			delete(m.sameData, k)
		}
	}
	m.sameData[strings.ToLower(site)+"|"+id] = now
}

// placedKey 是 placed 的键。
func placedKey(site string, dlID uint, id string) string {
	return fmt.Sprintf("%s|%d|%s", strings.ToLower(site), dlID, id)
}

// notePlaced 记下这个种子推往 dlID 号下载器时被放置闸门拒绝（已在别的下载器里受免费结束监控，不收）。
func (m *BrushMonitor) notePlaced(site string, dlID uint, id string) {
	m.sameMu.Lock()
	defer m.sameMu.Unlock()
	if m.placed == nil {
		m.placed = map[string]time.Time{}
	}
	now := m.cfg.Clock.Now()
	for k, at := range m.placed {
		if now.Sub(at) >= placedTTL {
			delete(m.placed, k)
		}
	}
	m.placed[placedKey(site, dlID, id)] = now
}

// placedSkip 是挑候选时用的：这个站点的种子推往 dlID 号下载器时 placedTTL 以内被放置闸门拒绝过。
func (m *BrushMonitor) placedSkip(site string, dlID uint) func(id string) bool {
	return func(id string) bool {
		m.sameMu.Lock()
		defer m.sameMu.Unlock()
		at, ok := m.placed[placedKey(site, dlID, id)]
		return ok && m.cfg.Clock.Now().Sub(at) < placedTTL
	}
}

// forgetSameData 清掉记下的全部「别处已有相同数据」（推送前辅种不再查刷流时）；放置闸门拒绝的不清（见 placed）。
func (m *BrushMonitor) forgetSameData() {
	m.sameMu.Lock()
	defer m.sameMu.Unlock()
	clear(m.sameData)
}

// sameDataSkip 是挑候选时用的：这个站点的种子 sameDataTTL 以内查到过下载器里已有这份数据。
func (m *BrushMonitor) sameDataSkip(site string) func(id string) bool {
	site = strings.ToLower(site)
	return func(id string) bool {
		m.sameMu.Lock()
		defer m.sameMu.Unlock()
		at, ok := m.sameData[site+"|"+id]
		return ok && m.cfg.Clock.Now().Sub(at) < sameDataTTL
	}
}

// ErrBrushStopped 表示刷流监控已经停止（进程正在退出）。
var ErrBrushStopped = errors.New("刷流服务已停止")

// NewBrushMonitor 构造刷流监控，不启动；调用 Start 开始调度。
func NewBrushMonitor(cfg BrushMonitorConfig) *BrushMonitor {
	if cfg.Clock == nil {
		cfg.Clock = sitelogin.NewRealClock()
	}
	if cfg.Logger == nil {
		cfg.Logger = zap.NewNop().Sugar()
	}
	if cfg.Tick <= 0 {
		cfg.Tick = brushTick
	}
	if cfg.Location == nil {
		cfg.Location = time.Local
	}
	if cfg.Push == nil {
		cfg.Push = ptinternal.PushTorrentToDownloader
	}
	if cfg.Sleep == nil {
		cfg.Sleep = brushSleep
	}
	root, cancel := context.WithCancel(context.Background())
	return &BrushMonitor{
		cfg: cfg, repo: models.NewBrushRepository(cfg.DB), busy: map[uint]bool{},
		root: root, rootCancel: cancel, created: cfg.Clock.Now(),
	}
}

// Start 启动调度循环；重复调用、Stop 之后再调用都无效果。
func (m *BrushMonitor) Start() {
	if m == nil {
		return
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.running || m.stopped {
		return
	}
	m.running = true
	if m.cfg.DB != nil {
		if n, err := m.repo.MarkInterruptedRuns(m.created, m.cfg.Clock.Now()); err != nil {
			m.cfg.Logger.Warnf("[刷流] 补记没跑完的运行失败: %v", err)
		} else if n > 0 {
			m.cfg.Logger.Infof("[刷流] 上次退出时有 %d 轮没跑完，已记成未完成", n)
		}
	}
	m.wg.Go(func() { m.loop(m.root) })
}

// Stop 停止调度、取消正在跑的定时或手动的一轮，并等它们全部退出；之后的 RunTask 返回 ErrBrushStopped。
func (m *BrushMonitor) Stop() {
	if m == nil {
		return
	}
	m.mu.Lock()
	if m.stopped {
		m.mu.Unlock()
		return
	}
	m.stopped = true
	m.running = false
	m.mu.Unlock()
	m.rootCancel()
	m.wg.Wait()
	m.runs.Wait()
}

func (m *BrushMonitor) loop(ctx context.Context) {
	select {
	case <-ctx.Done():
		return
	case <-time.After(brushStartupDelay):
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

func (m *BrushMonitor) dayOf(t time.Time) string {
	return t.In(m.cfg.Location).Format("2006-01-02")
}

// RunOnce 依次运行到期的已启用任务（距上一轮满了任务的间隔），并每小时清理一次过期采样。
func (m *BrushMonitor) RunOnce(ctx context.Context) {
	if m == nil || m.cfg.DB == nil {
		return
	}
	tasks, err := m.repo.ListTasks()
	if err != nil {
		m.cfg.Logger.Warnf("[刷流] 读取任务失败: %v", err)
		return
	}
	now := m.cfg.Clock.Now()
	for _, task := range tasks {
		if ctx.Err() != nil {
			return
		}
		if !brushDue(task, now, m.cfg.Location) {
			continue
		}
		if !task.Enabled {
			// 关闭的任务不再加种，但已经加入的种子仍按删种规则处理，直到删完
			n, err := m.repo.CountActive(task.ID)
			if err != nil || n == 0 {
				continue
			}
		}
		_, err := m.RunTask(ctx, task.ID)
		switch {
		case errors.Is(err, ErrBrushStopped):
			return
		case err != nil && !errors.Is(err, ErrBrushBusy):
			m.cfg.Logger.Warnf("[刷流] 任务 %s 运行失败: %v", task.Name, err)
		}
	}
	m.maybePrune(now)
}

func brushDue(task models.BrushTask, now time.Time, loc *time.Location) bool {
	if task.LastRunAt == nil {
		return true
	}
	interval := time.Duration(max(task.IntervalMin, 1)) * time.Minute
	if !now.Before(task.LastRunAt.Add(interval)) {
		return true
	}
	// 上一轮以后过了运行时段或停刷日期的边界（能否加种的状态变了）：马上跑一轮，不等间隔，边界在一分钟内生效
	if len(task.RunWindows) > 0 || len(task.PauseDates) > 0 {
		_, _, next := BrushAddGate(task, *task.LastRunAt, loc)
		return !next.IsZero() && !now.Before(next)
	}
	return false
}

func (m *BrushMonitor) maybePrune(now time.Time) {
	m.mu.Lock()
	if now.Sub(m.lastPrune) < brushPruneEvery {
		m.mu.Unlock()
		return
	}
	m.lastPrune = now
	m.mu.Unlock()
	if n, err := m.repo.PruneSamples(now.Add(-brushSampleRetention)); err != nil {
		m.cfg.Logger.Warnf("[刷流] 清理采样失败: %v", err)
	} else if n > 0 {
		m.cfg.Logger.Debugf("[刷流] 清理了 %d 条过期采样", n)
	}
	if n, err := m.repo.PruneRuns(now.Add(-brushRunKeepFor), brushRunKeep); err != nil {
		m.cfg.Logger.Warnf("[刷流] %v", err)
	} else if n > 0 {
		m.cfg.Logger.Debugf("[刷流] 清理了 %d 条运行记录", n)
	}
}

// WithTaskLock 在任务没有运行时执行 fn（期间定时与手动运行都会拿到 ErrBrushBusy）；任务正在运行时返回 ErrBrushBusy。
// 删除与修改任务走这里：一轮运行用的是开始时读到的配置，改动不能落在一轮的中途。
func (m *BrushMonitor) WithTaskLock(taskID uint, fn func() error) error {
	if m == nil {
		return fn()
	}
	m.mu.Lock()
	if m.busy[taskID] {
		m.mu.Unlock()
		return ErrBrushBusy
	}
	m.busy[taskID] = true
	m.mu.Unlock()
	defer func() {
		m.mu.Lock()
		delete(m.busy, taskID)
		m.mu.Unlock()
	}()
	return fn()
}

// RunTask 运行一轮，运行记录写成定时触发（RunOnce 走这里）；同一任务正在运行时返回 ErrBrushBusy，
// 监控已停止时返回 ErrBrushStopped。关闭的任务也能运行：删种照常执行，加种只在任务开启时进行。
func (m *BrushMonitor) RunTask(ctx context.Context, taskID uint) (BrushRunResult, error) {
	return m.runTask(ctx, taskID, models.BrushRunSchedule)
}

// RunTaskManual 是「立即运行」：与 RunTask 一样，只是运行记录写成手动触发。
func (m *BrushMonitor) RunTaskManual(ctx context.Context, taskID uint) (BrushRunResult, error) {
	return m.runTask(ctx, taskID, models.BrushRunManual)
}

func (m *BrushMonitor) runTask(ctx context.Context, taskID uint, trigger string) (BrushRunResult, error) {
	res := BrushRunResult{TaskID: taskID}
	if m == nil || m.cfg.DB == nil {
		return res, errors.New("刷流服务不可用")
	}
	m.mu.Lock()
	if m.stopped {
		m.mu.Unlock()
		return res, ErrBrushStopped
	}
	if m.busy[taskID] {
		m.mu.Unlock()
		return res, ErrBrushBusy
	}
	m.busy[taskID] = true
	m.runs.Add(1)
	m.mu.Unlock()
	defer func() {
		m.mu.Lock()
		delete(m.busy, taskID)
		m.mu.Unlock()
		m.runs.Done()
	}()

	task, err := m.repo.GetTask(taskID)
	if err != nil {
		return res, err
	}
	start := m.cfg.Clock.Now()
	run := m.startRun(task, trigger, start)
	res.log = &brushRunLog{}
	ctx, cancel := context.WithTimeout(ctx, brushRunTimeout)
	defer cancel()
	stopWithRoot := context.AfterFunc(m.root, cancel)
	defer stopWithRoot()

	runErr := m.run(ctx, task, &res)
	now := m.cfg.Clock.Now()
	errText := ""
	if runErr != nil {
		errText = runErr.Error()
		res.log.add(brushStepError, errText)
	} else if len(res.Errors) > 0 {
		errText = strings.Join(res.Errors, "；")
	}
	m.finishRun(task, run, &res, runErr, errText, now)
	// 这一轮跑过了运行时段或停刷日期的边界（一轮读列表可能要几分钟）：上次运行记成开始的时刻，下一分钟的检查按它
	// 找到这个边界、马上再跑一轮，边界以后该删、该停的不用等满一个间隔
	markAt := now
	if len(task.RunWindows) > 0 || len(task.PauseDates) > 0 {
		if g := BrushGateAt(*task, start, m.cfg.Location); !g.Next.IsZero() && !now.Before(g.Next) {
			markAt = start
		}
	}
	if err := m.repo.MarkRun(task.ID, markAt, res.Summary(), errText); err != nil {
		m.cfg.Logger.Warnf("[刷流] 记录任务 %s 的运行结果失败: %v", task.Name, err)
	}
	if runErr != nil {
		return res, runErr
	}
	m.cfg.Logger.Infof("[刷流] %s：%s", task.Name, res.Summary())
	return res, nil
}

func (m *BrushMonitor) run(ctx context.Context, task *models.BrushTask, res *BrushRunResult) error {
	if m.cfg.Downloaders == nil {
		return errors.New("下载器服务不可用")
	}
	rows, err := m.repo.ActiveTorrents(task.ID)
	if err != nil {
		return err
	}
	// 保护标签每轮读一次；读不出来时分不清哪些种子受保护，这一轮不删种
	protectTags, tagErr := m.protectTags()
	if tagErr != nil {
		res.addError(tagErr.Error() + "，这一轮不删种")
	}
	// 种子按它们各自加入时的下载器管理：任务换了下载器之后，旧下载器里的种子照样采样、按规则删除。
	// 有种子的下载器按 ID 顺序逐个处理，哪个连不上都不影响其他的；任务当前的下载器只在加种时才需要。
	groups := map[uint][]models.BrushTorrent{}
	for _, bt := range rows {
		id := bt.DownloaderID
		if id == 0 {
			id = task.DownloaderID
		}
		groups[id] = append(groups[id], bt)
	}
	ids := make([]uint, 0, len(groups))
	for id := range groups {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	type listed struct {
		dl     downloader.Downloader
		byHash map[string]downloader.Torrent
		err    error
	}
	seen := map[uint]listed{}
	list := func(id uint) listed {
		if l, ok := seen[id]; ok {
			return l
		}
		var l listed
		dl, name, err := m.cfg.Downloaders.BrushDownloader(id)
		if err != nil {
			l.err = fmt.Errorf("下载器不可用: %w", err)
		} else if torrents, err := dl.GetAllTorrents(); err != nil {
			l.err = fmt.Errorf("读取下载器 %s 的种子失败: %w", name, err)
		} else {
			l.dl = dl
			l.byHash = make(map[string]downloader.Torrent, len(torrents))
			for _, t := range torrents {
				if t.InfoHash != "" {
					l.byHash[strings.ToLower(t.InfoHash)] = t
				}
			}
		}
		seen[id] = l
		return l
	}
	// 不加种的时段里没下完的种子（#932）：任务开着、现在确实是设定的不加种的时段（设置读不出来时不算）才删或暂停；
	// 能加种了、任务关了、改了处理方式时恢复刷流暂停过的
	off := brushOffHoursPlan(*task, BrushGateAt(*task, m.cfg.Clock.Now(), m.cfg.Location))
	var active []models.BrushTorrent
	for _, id := range ids {
		l := list(id)
		if l.err != nil {
			// 这个下载器暂时连不上：它名下的种子保持原状，不当成已经没了
			res.addError(fmt.Sprintf("下载器 %d 名下的 %d 个种子这一轮没处理: %v", id, len(groups[id]), l.err))
			active = append(active, groups[id]...)
			continue
		}
		active = append(active, m.sampleAndRemove(ctx, task, id, l.dl, groups[id], l.byHash, protectTags, tagErr == nil, off, res)...)
	}
	if !task.Enabled {
		res.stop(brushStopDisabled)
		return nil
	}
	// 分享率保护（internal/guard）：站点已触发时采样与删种照常做完，不读列表、不加种、不换种；不改任务开关
	// （关掉任务会让不加种的时段的处理把刷流暂停的种子恢复）
	if m.guardStopped(task, res) {
		return nil
	}
	// 运行时段与停刷日期（#932）：采样与删种照常做完，不加种的时段里不读列表、不推送
	if ok, why, _ := BrushAddGate(*task, m.cfg.Clock.Now(), m.cfg.Location); !ok {
		res.stop(why)
		return nil
	}
	cur := list(task.DownloaderID)
	if cur.err != nil {
		return cur.err
	}
	return m.admit(ctx, task, cur.dl, active, cur.byHash, res)
}

// sampleAndRemove 给一个下载器里的刷流种子采样并按规则删除；返回删完之后仍在做的种子（含这轮没法判断的）。
// 带保留标签（pt-tools-keep）或保护标签的种子交还给用户（终态，刷流不再管它，也不会再加回来），不删。
// canRemove 为假（读不出保护标签）时只采样、不删，也不暂停。off 是不加种的时段里没下完的种子怎么办（#932）：
// 删除、暂停，或者恢复刷流暂停过的；交还给用户之前，刷流暂停过的先恢复。dlID 是这个下载器的设置编号。
func (m *BrushMonitor) sampleAndRemove(ctx context.Context, task *models.BrushTask, dlID uint, dl downloader.Downloader, rows []models.BrushTorrent, byHash map[string]downloader.Torrent, protectTags []string, canRemove bool, off brushOffHours, res *BrushRunResult) []models.BrushTorrent {
	taskTag := models.BrushTaskTag(task.ID)
	kept := make([]models.BrushTorrent, 0, len(rows))
	all := make([]downloader.Torrent, 0, len(byHash))
	for _, t := range byHash {
		all = append(all, t)
	}
	sharing := downloader.NewDataSharing(all, downloader.FilesOf(dl))
	removed := map[string]bool{} // 这一轮已删掉的（键见 downloader.TorrentKey）
	// H&R 上传量要求（#542）按删除时站点设置里填的算：记录写成以后才填的也算，和自动删种的 H&R 保护一样
	hrRatio := ptinternal.SiteHRUploadRatio(task.SiteName)
	// 删种规则要用的采样窗口（平均上传低速、低收益规则组里最长的）；有按做种人数判断的组时采样顺带读人数（#934）
	window := brushSampleWindow(*task)
	var swarm *swarmReader
	if brushNeedsSeeds(*task) {
		swarm = &swarmReader{ctx: ctx, dl: dl}
	}
	// 分享率保护暂停着的种子（D4：触发时这个站点在下载的都暂停）不按「没有活动」删：没活动是因为保护把它们停了，
	// 恢复保护时要一并开始（同刷流自己暂停的，#932 P3）。别的删种规则照常
	held := guard.Default().HeldHashes(ctx, dlID)
	for i := range rows {
		bt := rows[i]
		now := m.cfg.Clock.Now()
		t, ok := byHash[bt.InfoHash]
		switch {
		case !ok:
			m.endGone(&bt, "下载器里已经没有这个种子", now, res)
			continue
		case !hasTag(t, taskTag):
			// 用户摘掉了任务标签：不再归这个任务管，删种规则也不再作用于它
			if !m.handBack(ctx, task, dl, &bt, t, "种子不再带任务标签，交还给用户", false, now, res) {
				kept = append(kept, withProgress(bt, t))
			}
			continue
		}
		if why := tagProtection(t, protectTags); why != "" {
			if !m.handBack(ctx, task, dl, &bt, t, "种子"+why+"，交还给用户", false, now, res) {
				kept = append(kept, withProgress(bt, t))
			}
			continue
		}
		// 记下这一刻在不在下载或做种：排队、暂停时的采样会把窗口平均拉低（见 brushWindowUpload）
		active := t.State == downloader.TorrentDownloading || t.State == downloader.TorrentSeeding
		sample := models.BrushTorrentSample{At: now, Uploaded: t.TotalUploaded, Downloaded: t.TotalDownloaded, Active: &active}
		if swarm != nil {
			if n, ok := brushSwarmSeeds(swarm, t); ok {
				sample.Seeds = &n
			}
		}
		if sampleErr := m.repo.RecordSample(&bt, sample, t.Progress, t.Ratio, t.SeedingTime, m.cfg.Location); sampleErr != nil {
			res.addError(sampleErr.Error())
		} else {
			res.Sampled++
		}
		var samples []models.BrushTorrentSample
		if window > 0 {
			var err error
			samples, err = m.repo.SamplesSince(bt.ID, now.Add(-window))
			if err != nil {
				res.addError(err.Error())
			}
		}
		rules := *task
		if held[strings.ToLower(bt.InfoHash)] {
			rules.RemoveInactiveH = 0
		}
		remove, reason := brushRemoval(rules, bt, t, samples, hrRatio, off.remove, now)
		if !remove || !canRemove {
			m.pauseOrResume(ctx, task, dl, &bt, t, off, canRemove, protectTags, res)
			kept = append(kept, withProgress(bt, t))
			continue
		}
		// 要连数据删时先在锁外读好同一位置的种子的文件列表：锁里按重新读到的列表判断共用时沿用，只读后来才加进来的
		if task.RemoveWithData {
			sharing.Sharers(t)
		}
		done, keep := m.removeLocked(task, dl, &bt, t, reason, protectTags, sharing, removed, res)
		if done {
			removed[downloader.TorrentKey(t)] = true
		}
		if keep {
			kept = append(kept, withProgress(bt, t))
		}
	}
	return kept
}

// handBack 把种子交还给用户（记成 gone）：刷流暂停过、现在不是明确在跑的先恢复下载（#932 P3，见 BrushRunning）。
// 恢复不了时这一轮不交还，返回 false，下一轮再试：交还以后刷流不再管它，停着的就一直停着了。
//
// 恢复下载是新的下载，要过分享率保护（internal/guard）。站点已触发时不恢复：锁外（locked 为假）在保护的读锁里查，
// 被拦下的种子记进保护暂停表以后照常交还，恢复保护时由保护开始它；调用方持有删除锁时（locked）不能取保护的读锁
// （推送入口持着读锁时会等删除锁），只做不取锁的判断，已触发就这一轮不交还，下一轮在锁外再处理。没触发时在删除锁里
// 恢复也不会漏：触发以后的暂停扫描要等这把删除锁，会看到它在下载。
func (m *BrushMonitor) handBack(ctx context.Context, task *models.BrushTask, dl downloader.Downloader, bt *models.BrushTorrent, t downloader.Torrent,
	why string, locked bool, now time.Time, res *BrushRunResult,
) bool {
	if bt.PausedAt != nil && !BrushRunning(t) {
		site := cmp.Or(bt.SiteName, task.SiteName)
		release := func() {}
		if locked {
			if _, tripped := guard.Default().Tripped(site); tripped {
				res.step(brushStepSkip, "%s：站点的分享率保护已触发，没有恢复下载，下一轮再交还给用户", bt.Title)
				return false
			}
		} else {
			ref := guard.TorrentRef{DownloaderID: cmp.Or(bt.DownloaderID, task.DownloaderID), InfoHash: t.InfoHash, Name: bt.Title}
			rel, err := guard.Default().HoldStart(ctx, site, ref)
			if err != nil {
				res.step(brushStepSkip, "%s：站点的分享率保护已触发，没有恢复下载（恢复保护时一并开始）", bt.Title)
				m.endGone(bt, why, now, res)
				return true
			}
			release = rel
		}
		err := dl.ResumeTorrent(t.ID)
		release()
		if err != nil {
			res.addError(fmt.Sprintf("%s 交还给用户前恢复下载失败，下一轮再试: %v", bt.Title, err))
			return false
		}
		res.Resumed++
		res.step(brushStepResume, "%s：交还给用户前恢复下载（刷流暂停过它）", bt.Title)
	}
	m.endGone(bt, why, now, res)
	return true
}

// pauseOrResume 按这一轮的处理方式暂停或恢复一个这一轮没删的种子（#932 P3）。暂停只动没下完、正在下载或排队的，
// 在删除锁里复查以后才停（见 pauseLocked）：不加种的时段里每一轮都会把它们停住（手动恢复的下一轮会再停；要它在这段时间
// 下载，点「保留」交还给自己）。恢复只动刷流暂停过的（PausedAt 不为空）：不是明确在跑的都恢复一次（停着的，也包括校验、
// 出错、移动这些盖住了暂停的状态，见 BrushRunning），已经在下载、做种或排队的（手动恢复了）只清掉记录；用户自己暂停的
// 从不恢复。canPause 为假（读不出保护标签，分不清哪些是用户要保护的）时不暂停。
//
// 恢复下载是新的下载：在分享率保护的读锁里查站点状态（HoldStart，不传种子：恢复由刷流自己管），已触发时不恢复、
// 暂停记录留着，保护恢复以后的下一轮再恢复。
func (m *BrushMonitor) pauseOrResume(ctx context.Context, task *models.BrushTask, dl downloader.Downloader, bt *models.BrushTorrent, t downloader.Torrent,
	off brushOffHours, canPause bool, protectTags []string, res *BrushRunResult,
) {
	switch {
	case off.pause && canPause && brushPausable(t):
		m.pauseLocked(task, dl, bt, t, protectTags, res)
	case off.resume && bt.PausedAt != nil:
		if !BrushRunning(t) {
			release, gerr := guard.Default().HoldStart(ctx, cmp.Or(bt.SiteName, task.SiteName), guard.TorrentRef{})
			if gerr != nil {
				res.step(brushStepSkip, "%s：站点的分享率保护已触发，暂不恢复下载（恢复保护以后的下一轮再恢复）", bt.Title)
				return
			}
			err := dl.ResumeTorrent(t.ID)
			release()
			if err != nil {
				res.addError(fmt.Sprintf("恢复 %s 失败，下一轮再试: %v", bt.Title, err))
				return
			}
			res.Resumed++
			res.step(brushStepResume, "%s：恢复下载", bt.Title)
		}
		if err := m.repo.MarkResumed(bt, m.cfg.Clock.Now()); err != nil {
			res.addError(err.Error())
		}
	}
}

// pauseLocked 在删除锁里暂停一个刷流种子（见 internal.RemovalMutex），和种子列表的「保留」（keepTorrents）串行：一轮开头读进
// 内存的记录与种子可能已经过时，所以先复查记录仍在做，再重新读种子，已经交还、摘掉任务标签、带上保留或保护标签、不再是
// 下载中或排队的都不停（交还的由下一轮的 handBack 处理）。先记下来再暂停：接口出错时种子也可能已经停了，记录在就不会忘了恢复。
func (m *BrushMonitor) pauseLocked(task *models.BrushTask, dl downloader.Downloader, bt *models.BrushTorrent, t downloader.Torrent, protectTags []string, res *BrushRunResult) {
	if m.beforePauseLock != nil {
		m.beforePauseLock(*bt)
	}
	mu := ptinternal.RemovalMutex()
	mu.Lock()
	defer mu.Unlock()
	active, err := m.repo.IsActive(bt.ID)
	switch {
	case err != nil:
		res.addError(fmt.Sprintf("暂停 %s 前复查刷流记录失败: %v", bt.Title, err))
		return
	case !active:
		res.step(brushStepSkip, "%s：已经交还给用户，不暂停", bt.Title)
		return
	}
	fresh, err := dl.GetTorrent(t.InfoHash)
	switch {
	case errors.Is(err, downloader.ErrTorrentNotFound):
		return // 下一轮按不在了处理
	case err != nil:
		res.addError(fmt.Sprintf("暂停 %s 前重新读种子失败: %v", bt.Title, err))
		return
	case !hasTag(fresh, models.BrushTaskTag(task.ID)), tagProtection(fresh, protectTags) != "", !brushPausable(fresh):
		return // 交还的下一轮由 handBack 处理；不再是下载中或排队的不停
	}
	marked, err := m.repo.MarkPaused(bt, m.cfg.Clock.Now())
	switch {
	case err != nil:
		res.addError(err.Error())
		return
	case !marked:
		return
	}
	if err := dl.PauseTorrent(fresh.ID); err != nil {
		res.addError(fmt.Sprintf("暂停 %s 失败: %v", bt.Title, err))
		return
	}
	res.Paused++
	res.step(brushStepPause, "%s：不加种的时段，暂停下载（可以加种时恢复）", bt.Title)
}

// brushPausable 报告不加种的时段里要不要暂停这个种子：没下完，正在下载或排队等着下载。
// 校验、出错的不动；做种的不动（运行时段不限制做种的上传）。
func brushPausable(t downloader.Torrent) bool {
	return t.Progress < 1 && (t.State == downloader.TorrentDownloading || t.State == downloader.TorrentQueued)
}

// BrushRunning 报告种子是不是明确在跑：在下载、做种或排队（#932 P3）。刷流暂停过的种子不是明确在跑时要恢复一次才算撤销了
// 刷流的暂停：停着的（qBittorrent 4 的暂停、5 的停止，Transmission 的停止）之外，校验（qBittorrent 启动时加载、强制校验）、
// 出错（含文件丢失）、移动这些状态会盖住暂停，状态过去以后种子又是停着的。对这些状态调恢复是安全的：qBittorrent 会取消
// 「校验完再停下」，Transmission 校验完就开始。网页的保留与删除任务也按它判断。
func BrushRunning(t downloader.Torrent) bool {
	return downloader.Running(t)
}

// endGone 把刷流记录记成 gone（终态）：种子不在了，或者交还给了用户。
func (m *BrushMonitor) endGone(bt *models.BrushTorrent, why string, now time.Time, res *BrushRunResult) {
	res.Gone++
	res.step(brushStepGone, "%s：%s", bt.Title, why)
	if err := m.repo.MarkEnded(bt, models.BrushTorrentGone, why, now, m.dayOf(now)); err != nil {
		res.addError(err.Error())
	}
}

// removeLocked 在删除锁里删一个刷流种子（见 internal.RemovalMutex）。一轮开头读进内存的记录可能已经被「保留」交还，
// 所以先按编号重新读刷流记录，已经不是 active 就不删；再重新读一次下载器里的全部种子（qBittorrent、Transmission 按 hash 找
// 一个种子也是读整张列表），刚摘掉任务标签、带上保留或保护标签的交还给用户，不删；有进行中的辅种任务要用它的数据（它是原种子）时
// 这一轮不删；要连数据删时按重新读到的列表判断有没有别的种子用着这份数据（后来才加进来的辅种算，一轮开头还在、后来删掉了的不算；
// deleting 是这一轮已经删掉的，也不算；文件列表沿用 sharing 读到的），有就只删种子；最后按重新读到的任务编号删
// （Transmission 重启以后编号会变），记成刷流删掉的。返回 done（删掉了）与 keep（仍归这个任务管、记录不变，下一轮再看）。
func (m *BrushMonitor) removeLocked(task *models.BrushTask, dl downloader.Downloader, bt *models.BrushTorrent, t downloader.Torrent,
	reason string, protectTags []string, sharing *downloader.DataSharing, deleting map[string]bool, res *BrushRunResult,
) (done, keep bool) {
	if m.beforeRemoveLock != nil {
		m.beforeRemoveLock(*bt)
	}
	mu := ptinternal.RemovalMutex()
	mu.Lock()
	defer mu.Unlock()
	now := m.cfg.Clock.Now()
	active, err := m.repo.IsActive(bt.ID)
	switch {
	case err != nil:
		res.addError(fmt.Sprintf("删除 %s 前复查刷流记录失败: %v", bt.Title, err))
		return false, true
	case !active:
		// 已经交还给用户（例如刚点了保留，又马上取消了保留）：不删，也不再归这个任务管
		res.step(brushStepSkip, "%s：已经交还给用户，不删", bt.Title)
		return false, false
	}
	all, err := dl.GetAllTorrents()
	if err != nil {
		res.addError(fmt.Sprintf("删除 %s 前重新读种子失败: %v", bt.Title, err))
		return false, true
	}
	fresh, ok := torrentByHash(all, t.InfoHash)
	switch {
	case !ok:
		m.endGone(bt, "下载器里已经没有这个种子", now, res)
		return false, false
	case !hasTag(fresh, models.BrushTaskTag(task.ID)):
		return false, !m.handBack(context.Background(), task, dl, bt, fresh, "种子不再带任务标签，交还给用户", true, now, res)
	}
	if why := tagProtection(fresh, protectTags); why != "" {
		return false, !m.handBack(context.Background(), task, dl, bt, fresh, "种子"+why+"，交还给用户", true, now, res)
	}
	// 建辅种任务也拿删除锁、确认原种子还在才建：这里读到以后才建的任务会看到原种子已经删了。
	// 看种子所在的下载器（任务换了下载器以后，旧下载器里的种子照样在这里删）
	dlID := bt.DownloaderID
	if dlID == 0 {
		dlID = task.DownloaderID
	}
	busy, err := pendingReseedSources(m.cfg.DB, dlID)
	if err != nil {
		res.addError(fmt.Sprintf("删除 %s 前%v", bt.Title, err))
		return false, true
	}
	if name, ok := busy[strings.ToLower(fresh.InfoHash)]; ok {
		res.step(brushStepSkip, "%s：%s", bt.Title, busyWhy(name))
		return false, true
	}
	// 数据还被别的种子用着（如给它加的辅种）时只删种子、保留数据
	withData := task.RemoveWithData && !sharing.WithTorrents(all).Shares(fresh, deleting)
	if task.RemoveWithData && !withData {
		reason += "；数据还被别的种子用着，保留数据"
	}
	// 入场后其他入口可能又补上了 H&R，不能只看刷流台账。普通删种和择优换种都在这里复查。
	hr, err := loadHRRecords(m.cfg.DB, fresh.InfoHash)
	if err != nil {
		res.addError(fmt.Sprintf("删除 %s 前复查 H&R 失败: %v", bt.Title, err))
		return false, true
	}
	if p := hrGuard(fresh, hr); p.Rule != "" {
		res.step(brushStepSkip, "%s：%s", bt.Title, p.Text)
		return false, true
	}
	if err := dl.RemoveTorrent(fresh.ID, withData); err != nil {
		res.addError(fmt.Sprintf("删除 %s 失败: %v", bt.Title, err))
		return false, true
	}
	res.Removed++
	res.step(brushStepRemove, "%s：%s", bt.Title, reason)
	m.cfg.Logger.Infof("[刷流] %s 删除 %s：%s", task.Name, bt.Title, reason)
	if err := m.repo.MarkEnded(bt, models.BrushTorrentRemoved, reason, now, m.dayOf(now)); err != nil {
		res.addError(err.Error())
	}
	return true, false
}

// torrentByHash 在 all 里按 info hash 找种子（不分大小写）。
func torrentByHash(all []downloader.Torrent, hash string) (downloader.Torrent, bool) {
	for _, t := range all {
		if strings.EqualFold(t.InfoHash, hash) {
			return t, true
		}
	}
	return downloader.Torrent{}, false
}

// protectTags 是全局设置里的保护标签（自动删种的「保护标签」）；还没有全局设置时为空。读库出错时返回错误。
func (m *BrushMonitor) protectTags() ([]string, error) {
	var g models.SettingsGlobal
	err := m.cfg.DB.Select("id", "cleanup_protect_tags").First(&g).Error
	switch {
	case errors.Is(err, gorm.ErrRecordNotFound):
		return nil, nil
	case err != nil:
		return nil, fmt.Errorf("读取保护标签失败: %w", err)
	}
	return splitTags(g.CleanupProtectTags), nil
}

// withProgress 记下这一轮看到的完成状态，供限额计算用（Progress 字段用 brushCompleted 的口径：没真正下完就小于 1）。
func withProgress(bt models.BrushTorrent, t downloader.Torrent) models.BrushTorrent {
	if brushCompleted(t) {
		bt.Progress = 1
	} else if t.Progress >= 1 {
		bt.Progress = 0.999
	} else {
		bt.Progress = t.Progress
	}
	return bt
}

// admit 在限额之内从站点的种子列表里加种（读哪些列表见 brushListPlan 与 listBrushItems）。
func (m *BrushMonitor) admit(ctx context.Context, task *models.BrushTask, dl downloader.Downloader, active []models.BrushTorrent, byHash map[string]downloader.Torrent, res *BrushRunResult) error {
	downloading := 0
	var totalSize int64
	for _, bt := range active {
		totalSize += bt.SizeBytes
		if bt.Progress < 1 {
			downloading++
		}
	}
	now := m.cfg.Clock.Now()
	day := m.dayOf(now)
	var todayAdded int64
	if stats, err := m.repo.DailyStats(task.ID, day, day); err == nil && len(stats) > 0 {
		todayAdded = stats[0].AddedBytes
	}
	res.step(brushStepInfo, "任务名下在做 %d 个种子（下载中 %d 个，共 %s），今天已加入 %s",
		len(active), downloading, brushGB(totalSize), brushGB(todayAdded))
	smart := m.newBrushSmart(task, dl, active, byHash)
	if stop, totalOnly := brushLimit(task, downloading, totalSize, todayAdded, 0); stop != "" {
		if !totalOnly || smart == nil {
			res.stop(stop)
			return nil
		}
		res.step(brushStepInfo, "%s，开了择优刷流：有新种子时换掉上传效率低的已下完种子", stop)
	}

	if m.cfg.Sites == nil {
		return errors.New("站点服务不可用")
	}
	site, ok := m.cfg.Sites.BrushSite(task.SiteName)
	if !ok || site == nil {
		return fmt.Errorf("站点 %s 未启用或未注册", task.SiteName)
	}
	// 这一轮列表的读取时间：只收免费的任务推送时以它为资格的「本次尝试」（直接问站点，不经搜索缓存）。
	// 读几张列表、几页时也只取一次、在读第一张之前：快照不能早于它，各取各的会让先读的列表的种子被闸门拒掉。
	searchAt := m.cfg.Clock.Now()
	requireFree := brushRequiresFree(*task)

	var def *v2.SiteDefinition
	if d, ok := v2.GetDefinitionRegistry().Get(task.SiteName); ok {
		def = d
	}
	// 站点定义里没有 H&R 做种时长时用站点设置里填的（#727）：入场判断与删种保护都按它；上传量要求（#542）也一起读
	hrPolicy := ptinternal.HRPolicyFor(m.cfg.DB, task.SiteName, def)
	picker := brushPicker{
		task: task, def: def, siteHR: hrPolicy.SiteApplies(), byHash: byHash,
		hrSettingH: ptinternal.SiteHRSeedTimeH(task.SiteName), hrRatio: ptinternal.SiteHRUploadRatio(task.SiteName),
		skipPlaced: m.placedSkip(task.SiteName, task.DownloaderID),
	}
	// 记下的「别处已有相同数据」只在推送前辅种现在还查刷流时用：关掉或者来源里去掉刷流以后，这些种子照常收，记下的清掉
	// （再打开时从头记，#933 刷流评审）
	if ptinternal.PushReseedEnabledFor(ctx, ptinternal.SourceKindBrush) {
		picker.skipSame = m.sameDataSkip(task.SiteName)
	} else {
		m.forgetSameData()
	}
	plan := brushListPlan(*task, site.Kind(), v2.BrushListOf(site))
	var need *brushNeed
	if brushPlanPages(plan) {
		// 补不补页看候选够不够：这里按锁外读到的「以前加过的」数，加种锁里还会重新读一次
		seenBefore, err := m.repo.SeenSiteTorrentIDs(task.SiteName)
		if err != nil {
			return err
		}
		need = &brushNeed{slots: brushSlots(task, downloading), count: func(items []v2.TorrentItem) int {
			return len(picker.pick(items, seenBefore, m.cfg.Clock.Now()).candidates)
		}}
	}
	items, err := m.listBrushItems(ctx, site, *task, plan, need, res)
	if err != nil {
		return err
	}
	res.Listed, res.ListRead = len(items), true

	// 同一站点的加种串行：「读已加过的种子 → 推送 → 记录」之间不能插进另一个任务的同一段，
	// 否则两个任务会同时把同一个种子各加一份（库里另有 site_name+torrent_id 唯一约束兜底）
	unlock := m.lockSite(task.SiteName)
	defer unlock()
	// 任何刷流任务在这个站点加过的种子都不再加：两个任务各加一份会争用同一条 TorrentInfo 记录
	seen, err := m.repo.SeenSiteTorrentIDs(task.SiteName)
	if err != nil {
		return err
	}
	// 读列表可能用了几分钟（站点要求的间隔）：入场判断按现在的时间
	picked := picker.pick(items, seen, m.cfg.Clock.Now())
	candidates := picked.candidates
	res.Eligible = len(candidates)
	res.Rejected = sortedRejects(picked.rejected)
	sortBrushCandidates(candidates)
	var counts []string
	if picked.seenCount > 0 {
		counts = append(counts, fmt.Sprintf("以前加过的 %d 个", picked.seenCount))
	}
	if picked.inDLCount > 0 {
		counts = append(counts, fmt.Sprintf("下载器里已有 %d 个", picked.inDLCount))
	}
	if picked.sameDataCount > 0 {
		counts = append(counts, fmt.Sprintf("别处已有相同数据 %d 个", picked.sameDataCount))
	}
	if picked.placedCount > 0 {
		counts = append(counts, fmt.Sprintf("已在别的下载器里受免费结束监控 %d 个", picked.placedCount))
	}
	if picked.rejectCount > 0 {
		counts = append(counts, fmt.Sprintf("不符合条件 %d 个", picked.rejectCount))
	}
	counts = append(counts, fmt.Sprintf("符合条件 %d 个", len(candidates)))
	res.step(brushStepInfo, "%s", strings.Join(counts, "、"))
	if picked.rejectCount > 0 {
		res.step(brushStepReject, "%s", brushRejectReasons(res.Rejected))
		for _, text := range picked.rejectSteps {
			res.step(brushStepReject, "%s", text)
		}
		if picked.rejectCount > len(picked.rejectSteps) {
			res.step(brushStepReject, "另有 %d 个不符合条件的种子没有逐个列出", picked.rejectCount-len(picked.rejectSteps))
		}
	}

	fetchFailures := 0
	// tooLarge 是这一轮放不下的种子里最小的体积：不小于它的不用再下种子文件，也放不下（有效空间只会越来越少）
	var tooLarge int64
	for _, it := range candidates {
		if ctx.Err() != nil {
			res.stop("本轮时间用完")
			return nil
		}
		// 连着几个种子都下不下来（站点出错、返回的不是种子文件）：这一轮不再继续，免得把整张列表都下一遍
		if fetchFailures >= brushMaxFetchFailures {
			res.stop(fmt.Sprintf("连续 %d 个种子文件下载失败，本轮停止加种", fetchFailures))
			return nil
		}
		// 一轮跑过了运行时段的边界：剩下的不再推送
		if ok, why, _ := BrushAddGate(*task, m.cfg.Clock.Now(), m.cfg.Location); !ok {
			res.stop(why)
			return nil
		}
		// 读列表、下种子文件的这段时间里站点的分享率保护触发了：剩下的不再推送
		if m.guardStopped(task, res) {
			return nil
		}
		// 只差任务总体积、开了择优刷流时先看能不能换出位置（换不了的不下种子文件），推送以前再删
		var victims []brushSmartPick
		if stop, totalOnly := brushLimit(task, downloading, totalSize, todayAdded, it.SizeBytes); stop != "" {
			if !totalOnly || smart == nil {
				res.stop(stop)
				return nil
			}
			var why string
			if victims, why = smart.plan(brushOverTotal(task, totalSize, it.SizeBytes), res); why != "" {
				res.stop(stop + "；" + why)
				return nil
			}
		}
		if tooLarge > 0 && it.SizeBytes >= tooLarge {
			res.addSkip(it.Title, fmt.Sprintf("体积 %s，不小于刚才放不下的 %s，跳过", brushGB(it.SizeBytes), brushGB(tooLarge)))
			continue
		}
		data, err := m.fetchTorrent(ctx, site, it)
		if err != nil {
			fetchFailures++
			res.addError(fmt.Sprintf("下载 %s 的种子文件失败: %v", it.Title, err))
			continue
		}
		hash, err := qbit.ComputeTorrentHash(data)
		if err != nil {
			fetchFailures++
			res.addError(fmt.Sprintf("%s 的种子文件无法解析: %v", it.Title, err))
			continue
		}
		fetchFailures = 0
		hash = strings.ToLower(hash)
		if _, inDL := byHash[hash]; inDL {
			res.addSkip(it.Title, "下载器里已经有了")
			continue
		}
		size := it.SizeBytes
		if size <= 0 {
			if s, sizeErr := qbit.ComputeTorrentSize(data); sizeErr == nil {
				size = s
			}
			if stop, totalOnly := brushLimit(task, downloading, totalSize, todayAdded, size); stop != "" {
				if !totalOnly || smart == nil {
					res.stop(stop)
					return nil
				}
				var why string
				if victims, why = smart.plan(brushOverTotal(task, totalSize, size), res); why != "" {
					res.stop(stop + "；" + why)
					return nil
				}
			}
		}
		if len(victims) > 0 {
			// 择优刷流先删旧种、再推新种：下种子文件期间保护触发了时不删，删了也推不进去
			if m.guardStopped(task, res) {
				return nil
			}
			freed, ok := smart.replace(victims, it.Title, res)
			totalSize -= freed
			if !ok {
				res.stop("择优刷流没有删成要换掉的种子，本轮停止加种")
				return nil
			}
		}
		hasHR := it.HasHR || picker.siteHR
		hrHours := 0
		if hasHR {
			hrHours = v2.ResolveHRSeedTimeH(def, size, picker.hrSettingH)
		}
		var freeEnd *time.Time
		if end := brushPromoEnd(it); !end.IsZero() {
			fe := end.UTC()
			freeEnd = &fe
		}
		pushRes, err := m.cfg.Push(ctx, ptinternal.PushTorrentRequest{
			SiteID:       task.SiteName,
			TorrentID:    it.ID,
			TorrentData:  data,
			Title:        it.Title,
			Category:     task.Category,
			Tags:         strings.Join(task.TagList(), ","),
			SavePath:     task.SavePath,
			PathSpace:    task.PathSpace,
			DownloaderID: task.DownloaderID,
			Source:       brushSource,
			IMDbID:       it.IMDbID,
			DoubanID:     it.DoubanID,
			// 刷流在磁盘保底之外再留出「刷流额外保留空间」，给追剧、RSS、手动推送用
			KeepDiskHeadroom: true,
			Meta: &ptinternal.PushTorrentMeta{
				SizeBytes: size, HRSource: hrPolicy.Source(it.HasHR), HasHR: hasHR, HRSeedTimeH: hrHours,
				IsFree: v2.IsFreeTorrent(it.DiscountLevel), FreeLevel: string(it.DiscountLevel), FreeEndTime: freeEnd,
			},
			Policy: ptinternal.AdmissionPolicy{
				RequireFree:  requireFree,
				SafetyMargin: ptinternal.DefaultSafetyMargin(),
				SourceKind:   ptinternal.SourceKindBrush,
				AttemptStart: searchAt,
				Clock:        m.cfg.Clock.Now,
			},
			Snapshot: brushSnapshot(it, searchAt),
			// 推送前辅种（#933）只查不辅种：设置里选了刷流时，别处已有这份数据就不收
			ReseedCheck: ptinternal.ReseedCheckSkip,
		})
		if err != nil {
			// 推送出错（下载器不可达等）：这一轮不再继续，免得对着同一个错误把列表里的种子全下一遍
			res.addError(fmt.Sprintf("推送 %s 失败: %v", it.Title, err))
			res.stop("推送失败，本轮停止加种")
			return nil
		}
		if pushRes.Skipped {
			if pushRes.Status == ptinternal.PushStatusSkippedSameData || pushRes.Status == ptinternal.PushStatusSkippedElsewhere {
				m.noteSameData(task.SiteName, it.ID)
			}
			res.addSkip(it.Title, pushRes.Message)
			continue
		}
		if !pushRes.Success {
			switch {
			case pushRes.Status == ptinternal.PushStatusBlockedByGuard:
				// 推送时站点的分享率保护已触发（上面的检查之后才触发）：后面的种子同样会被拦，停在这里
				m.guardStop(task, res)
				return nil
			case pushRes.Status.IsFreeRejection():
				// 这个种子的免费资格不够（快到期、结束时间未知）：跳过它，后面的种子不受影响
				res.addSkip(it.Title, pushRes.Message)
				continue
			case pushRes.Status == ptinternal.PushStatusRejectedPlacement:
				// 同一个种子已在别的下载器里并受免费结束监控：跳过它，后面的种子不受影响（以前整轮停下，每一轮都停在它这里，
				// 直到那边的监控结束，#933 刷流评审）；记下来，之后 24 小时不再下它的种子文件（不管推送前辅种开没开）
				m.notePlaced(task.SiteName, task.DownloaderID, it.ID)
				res.addSkip(it.Title, pushRes.Message)
				continue
			case pushRes.Status == ptinternal.PushStatusRejectedTooLarge:
				// 这个种子放不下（加上它有效空间会低于保底线）：跳过它，后面更小的可能放得下
				res.addSkip(it.Title, pushRes.Message)
				if size > 0 && (tooLarge == 0 || size < tooLarge) {
					tooLarge = size
				}
				continue
			}
			// 有效空间到了保底线、读不到空间，或者站点容量闸门拒绝：后面的种子同样会被拒，停在这里
			res.stop("推送被拒绝：" + pushRes.Message)
			return nil
		}
		now = m.cfg.Clock.Now()
		bt := &models.BrushTorrent{
			TaskID: task.ID, InfoHash: hash, SiteName: task.SiteName, TorrentID: it.ID, Title: it.Title,
			SizeBytes: size, Discount: string(it.DiscountLevel), FreeEndAt: freeEnd, HRSource: hrPolicy.Source(it.HasHR), HasHR: hasHR, HRSeedTimeH: hrHours,
			DownloaderID: task.DownloaderID, State: models.BrushTorrentActive, AddedAt: now.UTC(),
		}
		if err := m.repo.RecordAdded(bt, m.dayOf(now)); err != nil {
			// 记不下来就撤回：没有记录的刷流种子既不归刷流管，也被常规清理跳过，会一直留在下载器里
			taken := errors.Is(err, models.ErrBrushTorrentTaken)
			if taken {
				res.addSkip(it.Title, "已由别的刷流任务加入，撤回了这一份")
			} else {
				res.addError(fmt.Sprintf("%s 已加入下载器但记录失败，已撤回: %v", it.Title, err))
			}
			if rmErr := dl.RemoveTorrent(hash, true); rmErr != nil {
				m.cfg.Logger.Errorf("[刷流] %s 撤回 %s（%s）失败，需要手动删除: %v", task.Name, it.Title, hash, rmErr)
				res.addError(fmt.Sprintf("撤回 %s 失败，需要在下载器里手动删除: %v", it.Title, rmErr))
			}
			if taken {
				continue
			}
			res.stop("记录种子失败，本轮停止加种")
			return nil
		}
		res.Added++
		downloading++
		totalSize += size
		todayAdded += size
		res.step(brushStepAdd, "%s", brushAddedText(it.Title, it.DiscountLevel, size, freeEnd, hasHR, hrHours, m.cfg.Location))
		m.cfg.Logger.Infof("[刷流] %s 加入 %s（%s，%.2f GB）", task.Name, it.Title, it.DiscountLevel, float64(size)/gib)
	}
	return nil
}

// guardStopped 报告任务站点的分享率保护是不是已触发（不取锁的快速判断），已触发时记下这一轮的停止原因。
// 真正加入下载器时推送入口还会在保护的读锁里再查一次。
func (m *BrushMonitor) guardStopped(task *models.BrushTask, res *BrushRunResult) bool {
	if _, tripped := guard.Default().Tripped(task.SiteName); !tripped {
		return false
	}
	m.guardStop(task, res)
	return true
}

// guardStop 记下这一轮因为分享率保护停止加种：运行记录里先写怎么恢复，再写停止原因。
func (m *BrushMonitor) guardStop(task *models.BrushTask, res *BrushRunResult) {
	res.step(brushStepInfo, "%s", guard.BlockedMessage(task.SiteName))
	res.stop(brushStopRatioGuard)
}

// lockSite 拿到站点的加种锁，返回释放函数。
func (m *BrushMonitor) lockSite(site string) func() {
	m.mu.Lock()
	if m.siteLocks == nil {
		m.siteLocks = map[string]*sync.Mutex{}
	}
	l, ok := m.siteLocks[site]
	if !ok {
		l = &sync.Mutex{}
		m.siteLocks[site] = l
	}
	m.mu.Unlock()
	l.Lock()
	return l.Unlock
}

// brushLimit 返回已经达到的限额（加上下一个种子的体积 next 之后，都没到时为空），另外报告是不是只差任务总体积
// （同时下载数、每天体积都没到，择优刷流能换出位置）。
func brushLimit(task *models.BrushTask, downloading int, totalSize, todayAdded, next int64) (why string, totalOnly bool) {
	if task.MaxDownloading > 0 && downloading >= task.MaxDownloading {
		return fmt.Sprintf("同时下载已有 %d 个，达到上限", downloading), false
	}
	if task.MaxDailyDownloadGB > 0 && float64(todayAdded+next) > task.MaxDailyDownloadGB*gib {
		return fmt.Sprintf("今天加入的体积将超过 %.1f GB", task.MaxDailyDownloadGB), false
	}
	if task.MaxTotalSizeGB > 0 && float64(totalSize+next) > task.MaxTotalSizeGB*gib {
		return fmt.Sprintf("任务总体积将超过 %.1f GB", task.MaxTotalSizeGB), true
	}
	return "", false
}

// brushOverTotal 是加上 next 以后超出任务总体积多少字节（没超出时不大于 0）。
func brushOverTotal(task *models.BrushTask, totalSize, next int64) int64 {
	return totalSize + next - int64(math.Floor(task.MaxTotalSizeGB*gib))
}

// fetchTorrent 经站点实例下载种子文件（走站点限速）；HDDolby 这类要 hash 的站点从下载地址里取 downhash。
func (m *BrushMonitor) fetchTorrent(ctx context.Context, site v2.Site, it v2.TorrentItem) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, brushFetchTimeout)
	defer cancel()
	if hd, ok := site.(v2.HashDownloader); ok {
		if h := downhashOf(it.DownloadURL); h != "" {
			return hd.DownloadWithHash(ctx, it.ID, h)
		}
	}
	return site.Download(ctx, it.ID)
}

func downhashOf(raw string) string {
	if raw == "" {
		return ""
	}
	u, err := url.Parse(raw)
	if err != nil {
		return ""
	}
	return u.Query().Get("downhash")
}

// sortedRejects 把不符合的原因按个数从多到少排（个数相同按原因排，结果稳定）。
func sortedRejects(m map[string]int) []BrushReject {
	if len(m) == 0 {
		return nil
	}
	out := make([]BrushReject, 0, len(m))
	for reason, n := range m {
		out = append(out, BrushReject{Reason: reason, Count: n})
	}
	slices.SortFunc(out, func(a, b BrushReject) int {
		if c := cmp.Compare(b.Count, a.Count); c != 0 {
			return c
		}
		return cmp.Compare(a.Reason, b.Reason)
	})
	return out
}
