package scheduler

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"

	"go.uber.org/zap"
	"gorm.io/gorm"

	"github.com/sunerpy/pt-tools/global"
	ptinternal "github.com/sunerpy/pt-tools/internal"
	"github.com/sunerpy/pt-tools/internal/events"
	"github.com/sunerpy/pt-tools/models"
	"github.com/sunerpy/pt-tools/thirdpart/downloader"
)

const (
	cleanupDefaultInterval = 30 * time.Minute
	cleanupMinInterval     = 5 * time.Minute
	emergencyBufferMinGB   = 10.0
	emergencyBufferPercent = 0.2
	diskEventDebounce      = 3 * time.Second
	// diskBudgetResetInterval 控制 CleanupEnabled=false 但 CleanupDiskProtect=true 时
	// 的 DiskBudget Reset 节奏。Issue #374 修复：原本这条路径下 Reset 永不触发。
	diskBudgetResetInterval = 5 * time.Minute

	// PauseReasonPeerRatio 是做种竞争度暂停写在记录上的原因：「暂停任务」页与手动开始的识别按它认出竞争度暂停的种子
	PauseReasonPeerRatio = "做种竞争度过高"
	cleanupActionDelete  = "delete"
	cleanupActionPause   = "pause"
)

type CleanupMonitor struct {
	mu            sync.Mutex
	ctx           context.Context
	cancel        context.CancelFunc
	db            *gorm.DB
	downloaderMgr *downloader.DownloaderManager
	logger        *zap.SugaredLogger
	running       bool
	// wg 跟踪 runLoop：Stop 返回前等它退出，被替换的旧实例不会再执行一轮删种或暂停。
	wg sync.WaitGroup
	// startDelay 是启动后第一次检查前的等待，测试里调小。
	startDelay time.Duration
	// hist 记最近一轮的结果与下一轮的时间（Manager 给的，换监控时不丢）；为空时不记
	hist *CleanupHistory
	// quiet 是预览用的实例：只算不删，不写「紧急清理、额外删除」这类像是真的删了的日志
	quiet bool
	// diskDebounce 是收到磁盘空间不足以后等多久再开始一轮（连着收到的合成一次），测试里调小
	diskDebounce time.Duration
}

// CleanupItem 是一个要删（或要暂停）的种子与为什么。
type CleanupItem struct {
	Name      string  `json:"name"`
	InfoHash  string  `json:"info_hash"`
	Size      int64   `json:"size"`
	SeedingH  float64 `json:"seeding_h"`
	Ratio     float64 `json:"ratio"`
	UploadKBs int64   `json:"upload_kbs"`
	// Reasons 是对上了的删种条件（紧急清理多挑的写磁盘空间不足）
	Reasons []string `json:"reasons"`
	// KeepData 是数据还被别的种子用着：只删种子、保留数据
	KeepData bool `json:"keep_data,omitempty"`
	// Action 是 delete（删除）或 pause（做种竞争度过高、设置成只暂停）；受保护的条目没有
	Action string `json:"action,omitempty"`
}

// CleanupResult 是一台下载器一轮自动删种（或预览）的结果：管理范围里多少个、受保护的、剩下的候选、要删的与为什么。
type CleanupResult struct {
	Downloader string `json:"downloader"`
	// Total 是下载器里的种子数（管理范围以外的也算）
	Total      int `json:"total"`
	Managed    int `json:"managed"`
	Protected  int `json:"protected"`
	Candidates int `json:"candidates"`
	// ProtectedItems 是受保护、这一轮不删的种子，Reasons 是命中的保护规则
	ProtectedItems []CleanupItem `json:"protected_items"`
	// Brush 是候选里刷流任务的种子（由刷流任务自己的删种规则管），自动删种的删除条件都不碰
	Brush int `json:"brush"`
	// Reseed 是跟着原种子的辅种（见 cleanup_reseed.go）：原种子还在，不单独删；原种子这一轮删的时候一起删。
	// 不算在 Protected 与 Candidates 里（带 hard 保护的辅种算受保护，不算在这里）
	Reseed int `json:"reseed"`
	// Emergency 是剩余空间低于下限、按紧急清理多挑了种子；FreeGB 是当时的剩余空间
	Emergency bool          `json:"emergency,omitempty"`
	FreeGB    float64       `json:"free_gb,omitempty"`
	Items     []CleanupItem `json:"items"`
	// Notes 是要让用户知道的情况（例如紧急清理腾不出空间）
	Notes []string `json:"notes,omitempty"`
	// Deleted、Paused 是真的删掉、因做种竞争度暂停的个数（预览时为 0）；Error 是这台下载器出的错
	Deleted int    `json:"deleted"`
	Paused  int    `json:"paused"`
	Error   string `json:"error,omitempty"`
}

// CleanupRun 是一轮自动删种。
type CleanupRun struct {
	At      time.Time       `json:"at"`
	Results []CleanupResult `json:"results"`
}

// CleanupHistory 记最近一轮自动删种的结果与下一轮大约什么时候（在内存里，重启以后重新算）。
type CleanupHistory struct {
	mu   sync.Mutex
	last *CleanupRun
	next time.Time
}

func (h *CleanupHistory) record(run CleanupRun) {
	if h == nil {
		return
	}
	h.mu.Lock()
	h.last = &run
	h.mu.Unlock()
}

func (h *CleanupHistory) setNext(t time.Time) {
	if h == nil {
		return
	}
	h.mu.Lock()
	h.next = t
	h.mu.Unlock()
}

// Snapshot 是最近一轮的结果（没有时为空）与下一轮的时间（零值是不知道，例如没启用）。
func (h *CleanupHistory) Snapshot() (*CleanupRun, time.Time) {
	if h == nil {
		return nil, time.Time{}
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.last == nil {
		return nil, h.next
	}
	run := *h.last
	return &run, h.next
}

func NewCleanupMonitor(db *gorm.DB, downloaderMgr *downloader.DownloaderManager) *CleanupMonitor {
	ctx, cancel := context.WithCancel(context.Background())
	logger := global.GetSlogger()
	return &CleanupMonitor{
		ctx:           ctx,
		cancel:        cancel,
		db:            db,
		downloaderMgr: downloaderMgr,
		logger:        logger,
		startDelay:    10 * time.Second,
		diskDebounce:  diskEventDebounce,
	}
}

func (c *CleanupMonitor) Start() error {
	c.mu.Lock()
	defer c.mu.Unlock()

	if c.running {
		return nil
	}
	c.running = true

	c.wg.Add(1)
	go func() {
		defer c.wg.Done()
		c.runLoop()
	}()
	c.logger.Info("[自动删种] 监控服务已启动")
	return nil
}

func (c *CleanupMonitor) Stop() {
	c.mu.Lock()
	if !c.running {
		c.mu.Unlock()
		return
	}
	c.cancel()
	c.running = false
	c.mu.Unlock()
	// 锁外等待：正在执行的这一轮跑完、循环退出后才返回
	c.wg.Wait()
	c.logger.Info("[自动删种] 监控服务已停止")
}

func (c *CleanupMonitor) runLoop() {
	// 启动后稍等再开始；可被 Stop 打断，不会在停止之后醒来再跑一轮
	select {
	case <-c.ctx.Done():
		return
	case <-time.After(c.startDelay):
	}

	_, eventCh, cancelSub := events.Subscribe(8)
	defer cancelSub()

	for {
		cfg := c.loadConfig()
		c.maybeResetDiskBudget(cfg)

		if cfg == nil || !cfg.CleanupEnabled {
			c.hist.setNext(time.Time{})
			c.logger.Debug("[自动删种] 功能未启用，等待下次检查")
			select {
			case <-c.ctx.Done():
				return
			case <-time.After(diskBudgetResetInterval):
				continue
			case ev := <-eventCh:
				if ev.Type == events.DiskSpaceLow {
					c.logger.Info("[自动删种] 收到磁盘空间不足信号，但功能未启用，忽略")
				}
				continue
			}
		}

		c.logger.Infof("[自动删种] 开始检查 (间隔=%d分钟, 范围=%s, 磁盘保护=%v, 做种竞争度=%v)",
			cfg.CleanupIntervalMin, cfg.CleanupScope, cfg.CleanupDiskProtect, cfg.PeerRatioEnabled)
		c.runOnce(cfg)

		interval := time.Duration(cfg.CleanupIntervalMin) * time.Minute
		if interval < cleanupMinInterval {
			interval = cleanupDefaultInterval
		}
		next := time.Now().Add(interval)
		c.hist.setNext(next)
		if !c.waitNext(eventCh, next) {
			return
		}
	}
}

// waitNext 等到下一轮的时间 next；收到配置变更提前开始。收到磁盘空间不足时，打开了「空间低于下限时紧急清理」才短暂去抖后提前开始，
// 没打开就接着等（是否打开按收到时的设置）。返回 false 表示监控停了。
func (c *CleanupMonitor) waitNext(ch <-chan events.Event, next time.Time) bool {
	timer := time.NewTimer(time.Until(next))
	defer timer.Stop()
	for {
		select {
		case <-c.ctx.Done():
			return false
		case <-timer.C:
			return true
		case ev := <-ch:
			if ev.Type != events.DiskSpaceLow {
				return true
			}
			if cfg := c.loadConfig(); cfg == nil || !cfg.CleanupEmergency {
				c.logger.Info("[自动删种] 收到磁盘空间不足信号，没打开「空间低于下限时紧急清理」，不提前检查")
				continue
			}
			c.logger.Info("[自动删种] 收到磁盘空间不足信号，等待短暂去抖后立即执行清理")
			c.drainAndDebounce(ch)
			return c.ctx.Err() == nil
		}
	}
}

// maybeResetDiskBudget 在每次 runLoop 迭代顶部决定是否归还 DiskBudget。
// Issue #374 修复点：原本 Reset 仅在 runOnce 内被调用，而 runOnce 又被
// CleanupEnabled gate 拦下，导致 CleanupDiskProtect=true + CleanupEnabled=false
// 配置组合下预留永不归零。这里改为只要 CleanupDiskProtect=true 就 Reset，
// 与 CleanupEnabled 解耦。
//
// 抽成独立方法以便单测可在不进入完整 runLoop（含 10 秒 Sleep）的前提下
// 验证 fix 的契约。
func (c *CleanupMonitor) maybeResetDiskBudget(cfg *models.SettingsGlobal) {
	if cfg == nil || !cfg.CleanupDiskProtect {
		return
	}
	c.resetDiskBudget()
}

func (c *CleanupMonitor) drainAndDebounce(ch <-chan events.Event) {
	timer := time.NewTimer(c.diskDebounce)
	defer timer.Stop()
	for {
		select {
		case <-timer.C:
			return
		case ev := <-ch:
			if ev.Type == events.DiskSpaceLow {
				timer.Reset(c.diskDebounce)
			}
		case <-c.ctx.Done():
			return
		}
	}
}

func (c *CleanupMonitor) loadConfig() *models.SettingsGlobal {
	var cfg models.SettingsGlobal
	if err := c.db.First(&cfg).Error; err != nil {
		return nil
	}
	return &cfg
}

func (c *CleanupMonitor) runOnce(cfg *models.SettingsGlobal) {
	c.resetDiskBudget()

	run := CleanupRun{At: time.Now()}
	for _, name := range c.downloaderMgr.ListDownloaders() {
		dl, err := c.downloaderMgr.GetDownloader(name)
		if err != nil || !dl.IsHealthy() {
			run.Results = append(run.Results, errorResult(name, "下载器连不上，这一轮没检查"))
			continue
		}
		run.Results = append(run.Results, c.processDownloader(cfg, dl, name))
	}
	c.hist.record(run)
}

// Preview 算出按 cfg 现在会删哪些种子，不删、不动磁盘预留：每台连得上的下载器一个结果。取下载器以 ctx 为限
// （连不上的下载器不等它重连）。
func (c *CleanupMonitor) Preview(ctx context.Context, cfg *models.SettingsGlobal) []CleanupResult {
	var out []CleanupResult
	for _, name := range c.downloaderMgr.ListDownloaders() {
		dl, err := c.downloaderMgr.GetDownloaderContext(ctx, name)
		if err != nil || !dl.IsHealthy() {
			out = append(out, errorResult(name, "下载器连不上"))
			continue
		}
		res, _ := c.decide(cfg, dl, name)
		out = append(out, res)
	}
	return out
}

// resetDiskBudget 在 PushMutex 内清零 DiskBudget。
// PushMutex 内 Reset 是必须的：否则可能在某个 worker 的「Reserve → push」中间
// 清零，让下一个 worker 看到 pre_reserved=0 而重复借用同一份磁盘空间
// （Issue #299 race 的另一形态）。
func (c *CleanupMonitor) resetDiskBudget() {
	mu := ptinternal.PushMutex()
	mu.Lock()
	ptinternal.GetDiskBudget().Reset()
	mu.Unlock()
}

// cleanupPlan 是要删的种子：连数据一起删的与只删种子、保留数据的（数据还被别的种子用着）；以及做种竞争度过高、
// 设置成只暂停的种子。peers 是竞争度判断过的种子整个种子群的做种与下载人数（键是任务编号），暂停时记到记录上。
type cleanupPlan struct {
	withData, keepData []downloader.Torrent
	pause              []downloader.Torrent
	peers              map[string]swarmCount
	// follows 是跟着原种子删的辅种 → 原种子（任务编号）：删除前复查拿掉了原种子时，辅种也不删
	follows map[string]string
}

// decide 算出这台下载器这一轮要删、要暂停哪些种子与为什么，不删、不改库（预览走这里）。
func (c *CleanupMonitor) decide(cfg *models.SettingsGlobal, dl downloader.Downloader, dlName string) (CleanupResult, cleanupPlan) {
	allTorrents, err := dl.GetAllTorrents()
	if err != nil {
		return errorResult(dlName, "读取种子列表失败: "+err.Error()), cleanupPlan{}
	}
	return c.decideOn(cfg, dl, dlName, allTorrents)
}

// decideOn 按下载器里的种子 allTorrents 算出这一轮要删、要暂停哪些与为什么（预览与真的执行共用）。
// 候选种子过完保护规则以后按这个顺序判断：免费到期没下完 → 常规条件（满足任一 / 全部满足）→ 做种竞争度（单独判断，不参与条件关系）。
func (c *CleanupMonitor) decideOn(cfg *models.SettingsGlobal, dl downloader.Downloader, dlName string, allTorrents []downloader.Torrent) (CleanupResult, cleanupPlan) {
	res := errorResult(dlName, "")
	res.Total = len(allTorrents)

	managed := c.filterManagedTorrents(cfg, allTorrents, dlName)
	res.Managed = len(managed)
	if len(managed) == 0 {
		return res, cleanupPlan{}
	}

	// 免费过了还没下完的兜底只受 hard 保护挡：免费一过，再下载就计费了，不等最短保种时间、不管「保护下载中」
	var freeExpired func(downloader.Torrent) bool
	if cfg.CleanupDelFreeExpired {
		freeExpired = func(t downloader.Torrent) bool { return c.isFreeExpiredIncomplete(t, dlName) }
	}
	protected, candidates, err := c.splitProtectedWhy(cfg, managed, freeExpired)
	if err != nil {
		// 读不到 H&R 信息时分不清哪些种子受保护：这一轮不删
		res.Error = err.Error() + "，这一轮不删"
		return res, cleanupPlan{}
	}
	brushOwned, err := c.brushOwned(dlName)
	if err != nil {
		res.Error = err.Error() + "，这一轮不删"
		return res, cleanupPlan{}
	}
	// 分不清哪些是跟着原种子的辅种时也不删：辅种会被当成普通种子单独删掉
	links, err := c.reseedLinksOn(dlName)
	if err != nil {
		res.Error = err.Error() + "，这一轮不删"
		return res, cleanupPlan{}
	}
	// 有进行中的辅种任务要用它数据的种子这一轮不删（任务结束以后再判断）；读不到时也不删，免得删掉任务要用的数据
	busy, err := c.busySourcesOn(dlName)
	if err != nil {
		res.Error = err.Error() + "，这一轮不删"
		return res, cleanupPlan{}
	}
	holdBusy(busy, &protected, &candidates)
	sharing := downloader.NewDataSharing(allTorrents, downloader.FilesOf(dl))
	followers := splitFollowers(allTorrents, managed, reseedFollows(allTorrents, links, sharing), &protected, &candidates, brushOwned)
	res.Protected, res.Candidates, res.Reseed = len(protected), len(candidates), len(followers.list)
	for _, p := range protected {
		res.ProtectedItems = append(res.ProtectedItems, itemOf(p.t, []string{p.why}))
	}
	var peer *peerJudge
	if cfg.PeerRatioEnabled {
		recs, err := c.peerRecordsOn(dlName)
		if err != nil {
			res.Error = err.Error() + "，这一轮不删"
			return res, cleanupPlan{}
		}
		peer = &peerJudge{maxSL: cfg.GetEffectivePeerRatioMaxSL(), records: recs, swarm: &swarmReader{ctx: c.ctx, dl: dl}}
	}

	reasons := map[string][]string{}
	peers := map[string]swarmCount{}
	var toDelete, toPause []downloader.Torrent
	for _, t := range candidates {
		// 刷流任务正在管的种子（按刷流记录认）由任务自己的删种规则管，删除条件都不碰，免得两套规则争抢；紧急清理仍然覆盖它们
		if brushOwned[strings.ToLower(t.InfoHash)] {
			res.Brush++
			continue
		}
		if why := c.deleteReasons(cfg, t, dlName); len(why) > 0 {
			toDelete = append(toDelete, t)
			reasons[t.ID] = why
			continue
		}
		if peer == nil {
			continue
		}
		if why, sc, over := peer.judge(t); over {
			reasons[t.ID], peers[t.ID] = []string{why}, sc
			if cfg.PeerRatioRemoveData {
				toDelete = append(toDelete, t)
			} else {
				toPause = append(toPause, t)
			}
		}
	}
	if peer != nil && peer.unknown > 0 {
		res.Notes = append(res.Notes, fmt.Sprintf("%d 个种子读不到整个种子群的做种与下载人数，这一轮没判断做种竞争度", peer.unknown))
	}
	// 先跟上按条件要删的原种子：紧急清理算腾出的空间时，原种子与跟着它的辅种都删了才算数
	toDelete = followers.withFollowers(toDelete, reasons)

	if cfg.CleanupDiskProtect && cfg.CleanupEmergency && cfg.CleanupMinDiskSpaceGB > 0 {
		if diskInfo, derr := dl.GetDiskInfo(); derr == nil {
			freeGB := float64(diskInfo.FreeSpace) / (1024 * 1024 * 1024)
			if freeGB < cfg.CleanupMinDiskSpaceGB {
				res.Emergency, res.FreeGB = true, freeGB
				if !cfg.CleanupRemoveData {
					res.Notes = append(res.Notes, "剩余空间低于下限，但没打开「删除时连数据文件一起删」：紧急清理腾不出空间，没有多删")
				}
				before := len(toDelete)
				toDelete = c.emergencyCleanup(cfg, sharing, c.withoutLinked(candidates, dlName),
					followers.limitTo(c.withoutLinked(followers.list, dlName)), toDelete, freeGB)
				why := fmt.Sprintf("剩余空间不足（剩 %.1f GB，下限 %.1f GB），紧急清理", freeGB, cfg.CleanupMinDiskSpaceGB)
				for _, t := range toDelete[before:] {
					if src, ok := followers.of[downloader.TorrentKey(t)]; ok {
						reasons[t.ID] = followReason(followers.byKey[src])
						continue
					}
					reasons[t.ID] = []string{why}
				}
				toDelete = followers.withFollowers(toDelete, reasons)
			}
		}
	}
	// 紧急清理挑中的只删，不再暂停
	toPause = withoutTorrents(toPause, toDelete)
	if len(toDelete) == 0 && len(toPause) == 0 {
		return res, cleanupPlan{}
	}

	// 数据还被别的种子用着（如辅种与原种子共用同一份文件）的只删种子、保留数据，否则另一个种子就坏了
	plan := cleanupPlan{withData: toDelete, pause: toPause, peers: peers, follows: followers.sources(toDelete)}
	if cfg.CleanupRemoveData {
		plan.withData, plan.keepData = sharing.KeepSharedData(toDelete)
	}
	keep := make(map[string]bool, len(plan.keepData))
	for _, t := range plan.keepData {
		keep[t.ID] = true
	}
	for _, t := range toDelete {
		it := itemOf(t, reasons[t.ID])
		it.Action, it.KeepData = cleanupActionDelete, keep[t.ID]
		res.Items = append(res.Items, it)
	}
	for _, t := range toPause {
		it := itemOf(t, reasons[t.ID])
		it.Action = cleanupActionPause
		res.Items = append(res.Items, it)
	}
	return res, plan
}

// withoutTorrents 是 ts 里不在 drop 中的种子（按任务编号认），顺序不变。
func withoutTorrents(ts, drop []downloader.Torrent) []downloader.Torrent {
	if len(ts) == 0 || len(drop) == 0 {
		return ts
	}
	gone := make(map[string]bool, len(drop))
	for _, t := range drop {
		gone[t.ID] = true
	}
	out := ts[:0:0]
	for _, t := range ts {
		if !gone[t.ID] {
			out = append(out, t)
		}
	}
	return out
}

// errorResult 是一台下载器的结果（msg 不为空时是出的错）：列表都是空的、不是 nil，页面按列表算个数。
func errorResult(dlName, msg string) CleanupResult {
	return CleanupResult{Downloader: dlName, Error: msg, Items: []CleanupItem{}, ProtectedItems: []CleanupItem{}}
}

// itemOf 是预览与结果里的一个种子与原因（要删的写删种条件，受保护的写保护规则）。
func itemOf(t downloader.Torrent, reasons []string) CleanupItem {
	return CleanupItem{
		Name: t.Name, InfoHash: strings.ToLower(t.InfoHash), Size: t.TotalSize, SeedingH: float64(t.SeedingTime) / 3600,
		Ratio: t.Ratio, UploadKBs: t.UploadSpeed / 1024, Reasons: reasons,
	}
}

func (c *CleanupMonitor) processDownloader(cfg *models.SettingsGlobal, dl downloader.Downloader, dlName string) CleanupResult {
	allTorrents, err := dl.GetAllTorrents()
	if err != nil {
		res := errorResult(dlName, "读取种子列表失败: "+err.Error())
		c.logger.Errorf("[自动删种] %s: %s", dlName, res.Error)
		return res
	}
	// 先认出竞争度暂停以后又手动开始了的种子，这一轮的竞争度就不会再暂停它们
	c.releasePeerPauses(dlName, allTorrents)
	res, plan := c.decideOn(cfg, dl, dlName, allTorrents)
	switch {
	case res.Error != "":
		c.logger.Errorf("[自动删种] %s: %s", dlName, res.Error)
		return res
	case res.Managed == 0:
		c.logger.Infof("[自动删种] %s: 管理范围内无种子", dlName)
		return res
	}
	if res.Emergency {
		c.logger.Warnf("[自动删种] %s: 磁盘空间不足 (%.1f GB < %.1f GB)，启动紧急清理", dlName, res.FreeGB, cfg.CleanupMinDiskSpaceGB)
	}
	if len(res.Items) == 0 {
		c.logger.Infof("[自动删种] %s: 检查完成 (管理=%d, 保护=%d, 候选=%d, 无需删除)",
			dlName, res.Managed, res.Protected, res.Candidates)
		return res
	}

	c.logger.Infof("[自动删种] %s: 准备删除 %d 个、暂停 %d 个种子", dlName, len(plan.withData)+len(plan.keepData), len(plan.pause))
	for _, it := range res.Items {
		verb := "删除"
		if it.Action == cleanupActionPause {
			verb = "暂停"
		}
		c.logger.Infof("[自动删种] %s: %s (做种%.1fh, 分享率%.2f, 上传速度%d KB/s, %s)",
			verb, it.Name, it.SeedingH, it.Ratio, it.UploadKBs, strings.Join(it.Reasons, "；"))
	}

	// 删除锁里按重新读到的种子列表复查（见 internal.RemovalMutex）：判断之后刚点了「保留」的种子不删、不暂停
	mu := ptinternal.RemovalMutex()
	mu.Lock()
	defer mu.Unlock()
	fresh, err := dl.GetAllTorrents()
	if err != nil {
		res.Error = "删除前重新读种子列表失败: " + err.Error() + "，这一轮不删"
		c.logger.Errorf("[自动删种] %s: %s", dlName, res.Error)
		return res
	}
	// 判断以后刚建的辅种任务也要用原种子的数据：删除锁里再读一次。建辅种任务也拿这把锁、确认原种子还在才建
	// （见 internal.RemovalMutex），这里读到以后才建的任务会看到原种子已经删了，不会再建
	busy, err := c.busySourcesOn(dlName)
	if err != nil {
		res.Error = "删除前" + err.Error() + "，这一轮不删"
		c.logger.Errorf("[自动删种] %s: %s", dlName, res.Error)
		return res
	}
	plan, skips := c.recheck(cfg, dl, plan, fresh, busy)
	for _, s := range []struct {
		n    int
		text string
	}{
		{skips.gone, "%d 个种子删除前不在下载器里了，或者带上了保留、保护标签，没有删"},
		{skips.busy, "%d 个种子删除前有了进行中的辅种任务要用它的数据，没有删"},
		{skips.follow, "%d 个辅种跟着的原种子这一轮没有删，它们也没有删"},
		{skips.pause, "%d 个种子暂停前不在下载器里了、不在做种了，或者带上了保留、保护标签，没有暂停"},
	} {
		if s.n > 0 {
			note := fmt.Sprintf(s.text, s.n)
			res.Notes = append(res.Notes, note)
			c.logger.Infof("[自动删种] %s: %s", dlName, note)
		}
	}
	res.Items = itemsOfPlan(res.Items, plan)

	var errs []string
	deleted := make([]downloader.Torrent, 0, len(plan.withData)+len(plan.keepData))
	if len(plan.withData) > 0 {
		if err := dl.RemoveTorrents(torrentIDs(plan.withData), cfg.CleanupRemoveData); err != nil {
			c.logger.Errorf("[自动删种] %s: 批量删除失败: %v", dlName, err)
			errs = append(errs, "删除失败: "+err.Error())
		} else {
			deleted = append(deleted, plan.withData...)
		}
	}
	if len(plan.keepData) > 0 {
		for _, t := range plan.keepData {
			c.logger.Infof("[自动删种] %s: %s 的数据还被别的种子用着，只删种子、保留数据", dlName, t.Name)
		}
		if err := dl.RemoveTorrents(torrentIDs(plan.keepData), false); err != nil {
			c.logger.Errorf("[自动删种] %s: 批量删除（保留数据）失败: %v", dlName, err)
			errs = append(errs, "删除（保留数据）失败: "+err.Error())
		} else {
			deleted = append(deleted, plan.keepData...)
		}
	}
	if len(plan.pause) > 0 {
		if err := dl.PauseTorrents(torrentIDs(plan.pause)); err != nil {
			c.logger.Errorf("[自动删种] %s: 暂停失败: %v", dlName, err)
			errs = append(errs, "暂停失败: "+err.Error())
		} else {
			c.markPeerPaused(dlName, plan.pause, plan.peers)
			res.Paused = len(plan.pause)
			c.logger.Infof("[自动删种] %s: 因做种竞争度过高暂停了 %d 个种子", dlName, res.Paused)
		}
	}
	res.Deleted, res.Error = len(deleted), strings.Join(errs, "；")
	if len(deleted) > 0 {
		c.updateDatabase(deleted, dlName)
		c.logger.Infof("[自动删种] %s: 成功删除 %d 个种子", dlName, len(deleted))
	}
	return res
}

// recheckSkips 是删除前复查去掉的个数：不在下载器里了或带上了保留、保护标签的（gone），刚有了进行中的辅种任务要用它数据的（busy），
// 跟着的原种子没删、自己也不删的辅种（follow），与不暂停的（pause）。
type recheckSkips struct{ gone, busy, follow, pause int }

// recheck 在删除锁里按重新读到的种子列表 fresh 复查要删、要暂停的种子：不在下载器里的、带上了保留或保护标签的不处理，
// 有了进行中的辅种任务要用它数据的（busy 见 busySourcesOn）不删，跟着原种子删的辅种在原种子不删时也不删，
// 要暂停的不在做种了也不暂停。要删的剩下的重新按共用数据分成连数据删与只删种子：复查去掉的种子可能正和要删的共用数据，
// 不能连它的数据一起删。返回新的计划，以及去掉了几个。
func (c *CleanupMonitor) recheck(cfg *models.SettingsGlobal, dl downloader.Downloader, plan cleanupPlan, fresh []downloader.Torrent,
	busy map[string]string,
) (cleanupPlan, recheckSkips) {
	byID := make(map[string]downloader.Torrent, len(fresh))
	for _, t := range fresh {
		byID[t.ID] = t
	}
	protectTags := splitTags(cfg.CleanupProtectTags)
	all := append(append([]downloader.Torrent{}, plan.withData...), plan.keepData...)
	var n recheckSkips
	drop := map[string]bool{}
	for _, t := range all {
		ft, ok := byID[t.ID]
		switch {
		case !ok || tagProtection(ft, protectTags) != "":
			n.gone++
		case isBusy(busy, ft):
			n.busy++
		default:
			continue
		}
		drop[t.ID] = true
	}
	// 跟着原种子删的辅种：原种子不删了，它也不删（一层层跟）
	for changed := true; changed; {
		changed = false
		for id, src := range plan.follows {
			if !drop[id] && drop[src] {
				drop[id], changed = true, true
				n.follow++
			}
		}
	}
	var keep []downloader.Torrent
	for _, t := range all {
		if !drop[t.ID] {
			keep = append(keep, byID[t.ID])
		}
	}
	var pause []downloader.Torrent
	for _, t := range plan.pause {
		ft, ok := byID[t.ID]
		if !ok || ft.State != downloader.TorrentSeeding || tagProtection(ft, protectTags) != "" {
			n.pause++
			continue
		}
		pause = append(pause, ft)
	}
	out := cleanupPlan{withData: keep, pause: pause, peers: plan.peers, follows: plan.follows}
	if cfg.CleanupRemoveData && len(keep) > 0 {
		out.withData, out.keepData = downloader.NewDataSharing(fresh, downloader.FilesOf(dl)).KeepSharedData(keep)
	}
	return out, n
}

// itemsOfPlan 是复查以后还要删、要暂停的条目：去掉复查拿掉的种子，按新的计划重新标「只删种子、保留数据」。
func itemsOfPlan(items []CleanupItem, plan cleanupPlan) []CleanupItem {
	action := map[string]string{}
	keepData := map[string]bool{}
	for _, t := range plan.withData {
		action[strings.ToLower(t.InfoHash)] = cleanupActionDelete
	}
	for _, t := range plan.keepData {
		h := strings.ToLower(t.InfoHash)
		action[h], keepData[h] = cleanupActionDelete, true
	}
	for _, t := range plan.pause {
		action[strings.ToLower(t.InfoHash)] = cleanupActionPause
	}
	out := []CleanupItem{}
	for _, it := range items {
		if a, ok := action[it.InfoHash]; ok && a == it.Action {
			it.KeepData = keepData[it.InfoHash]
			out = append(out, it)
		}
	}
	return out
}

func (c *CleanupMonitor) filterManagedTorrents(cfg *models.SettingsGlobal, torrents []downloader.Torrent, dlName string) []downloader.Torrent {
	switch cfg.CleanupScope {
	case "tag":
		tags := splitTags(cfg.CleanupScopeTags)
		if len(tags) == 0 {
			return nil
		}
		var result []downloader.Torrent
		for _, t := range torrents {
			tTags := splitTags(t.Tags + "," + t.Category + "," + t.Label)
			for _, tag := range tags {
				if containsIgnoreCase(tTags, tag) {
					result = append(result, t)
					break
				}
			}
		}
		return result

	case "all":
		return torrents

	default:
		managedHashes := c.getManagedHashes(dlName)
		if len(managedHashes) == 0 {
			return nil
		}
		var result []downloader.Torrent
		for _, t := range torrents {
			if _, ok := managedHashes[strings.ToLower(t.InfoHash)]; ok {
				result = append(result, t)
			}
		}
		return result
	}
}

func (c *CleanupMonitor) getManagedHashes(dlName string) map[string]struct{} {
	hashes := make(map[string]struct{})
	dlID := c.downloaderID(dlName)

	var dbHashes []string
	recordsOn(c.db.Model(&models.TorrentInfo{}), dlID, dlName).
		Where("torrent_hash IS NOT NULL AND torrent_hash != '' AND is_pushed IS NOT NULL").
		Pluck("torrent_hash", &dbHashes)

	var archiveHashes []string
	recordsOn(c.db.Model(&models.TorrentInfoArchive{}), dlID, dlName).
		Where("torrent_hash IS NOT NULL AND torrent_hash != '' AND is_pushed IS NOT NULL").
		Pluck("torrent_hash", &archiveHashes)

	for _, h := range append(dbHashes, archiveHashes...) {
		hashes[strings.ToLower(h)] = struct{}{}
	}
	return hashes
}

// downloaderID 是叫这个名字的下载器在设置里的编号；查不到时为 nil。
func (c *CleanupMonitor) downloaderID(dlName string) *uint {
	return downloaderIDByName(c.db, dlName)
}

// downloaderIDByName 是叫这个名字的下载器在设置里的编号；查不到时为 nil。
func downloaderIDByName(db *gorm.DB, dlName string) *uint {
	var ds models.DownloaderSetting
	if err := db.Select("id").Where("name = ?", dlName).Take(&ds).Error; err != nil {
		return nil
	}
	return &ds.ID
}

// recordsOn 把查询限定在推到这个下载器的种子记录：按下载器编号认（下载器可以改名，名字也可能被后建的下载器复用）。
// 没有编号的旧记录在 v13 迁移时按当时的名字补上了编号；补不上的认不出是哪个下载器的，不算（删种分不清时宁可不删）。
// 设置里查不到这个下载器的编号时只按名字认。
func recordsOn(q *gorm.DB, dlID *uint, dlName string) *gorm.DB {
	if dlID == nil {
		return q.Where("downloader_name = ?", dlName)
	}
	return q.Where("downloader_id = ?", *dlID)
}

// splitProtected 同 splitProtectedWhy，不带原因；读不到 H&R 信息时全部算受保护（宁可不删）。
func (c *CleanupMonitor) splitProtected(cfg *models.SettingsGlobal, torrents []downloader.Torrent) (protected, candidates []downloader.Torrent) {
	pt, candidates, err := c.splitProtectedWhy(cfg, torrents, nil)
	if err != nil {
		return torrents, nil
	}
	for _, p := range pt {
		protected = append(protected, p.t)
	}
	return protected, candidates
}

// protectedTorrent 是受保护、这一轮不删的种子与命中的保护规则。
type protectedTorrent struct {
	t   downloader.Torrent
	why string
	// firm 是这个原因跟着原种子删时也挡得住：hard 保护（见 protection.go），或者有进行中的辅种任务要用它的数据（见 holdBusy）。
	// 跟着原种子的辅种只命中 soft 保护时照样跟着删
	firm bool
}

// splitProtectedWhy 把种子分成受保护的（带命中的第一条保护规则，先 hard 后 soft，见 protection.go）与剩下的候选。
// hardOnly 报告为真的种子只看 hard 保护（免费过了还没下完的兜底），为 nil 时都看。读不到 H&R 信息时返回错误，调用方这一轮不删。
func (c *CleanupMonitor) splitProtectedWhy(cfg *models.SettingsGlobal, torrents []downloader.Torrent, hardOnly func(downloader.Torrent) bool) ([]protectedTorrent, []downloader.Torrent, error) {
	guard, err := NewSeedGuard(c.db, cfg)
	if err != nil {
		return nil, nil, err
	}
	var protected []protectedTorrent
	var candidates []downloader.Torrent
	for _, t := range torrents {
		p := guard.Hard(t)
		hard := p.Rule != ""
		if !hard && (hardOnly == nil || !hardOnly(t)) {
			p = guard.Check(t)
		}
		if why := p.Text; why != "" {
			protected = append(protected, protectedTorrent{t: t, why: why, firm: hard})
			continue
		}
		candidates = append(candidates, t)
	}
	return protected, candidates, nil
}

// brushOwned 是这台下载器上刷流任务正在管的种子（见 brushOwnedHashes）。
func (c *CleanupMonitor) brushOwned(dlName string) (map[string]bool, error) {
	return brushOwnedHashes(c.db, c.downloaderID(dlName))
}

func (c *CleanupMonitor) shouldDelete(cfg *models.SettingsGlobal, t downloader.Torrent, dlName string) bool {
	return len(c.deleteReasons(cfg, t, dlName)) > 0
}

// deleteReasons 是这个种子对上的删种条件；为空时不删。条件之间按 cfg.CleanupConditionMode：or（默认）对上一个就删，
// and 设了的都对上才删。打开了「免费到期没下完就删」时，免费期过了还没下完的直接删。
func (c *CleanupMonitor) deleteReasons(cfg *models.SettingsGlobal, t downloader.Torrent, dlName string) []string {
	if cfg.CleanupDelFreeExpired && c.isFreeExpiredIncomplete(t, dlName) {
		return []string{"免费期过了还没下完"}
	}
	conds := []struct {
		on, hit bool
		text    string
	}{
		{
			cfg.CleanupMaxSeedTimeH > 0, t.SeedingTime >= int64(cfg.CleanupMaxSeedTimeH)*3600,
			fmt.Sprintf("做种超过 %d 小时", cfg.CleanupMaxSeedTimeH),
		},
		{
			cfg.CleanupMinRatio > 0, t.Ratio >= cfg.CleanupMinRatio,
			fmt.Sprintf("分享率达到 %g", cfg.CleanupMinRatio),
		},
		{
			cfg.CleanupMaxInactiveH > 0,
			t.State == downloader.TorrentSeeding && idleAtLeast(t, time.Now(), time.Duration(cfg.CleanupMaxInactiveH)*time.Hour),
			fmt.Sprintf("做种中，最近 %d 小时没有上传或下载", cfg.CleanupMaxInactiveH),
		},
		{
			cfg.CleanupSlowSeedTimeH > 0 && cfg.CleanupSlowMaxRatio > 0,
			t.SeedingTime >= int64(cfg.CleanupSlowSeedTimeH)*3600 && t.Ratio < cfg.CleanupSlowMaxRatio && t.IsCompleted,
			fmt.Sprintf("做种 %d 小时分享率还不到 %g", cfg.CleanupSlowSeedTimeH, cfg.CleanupSlowMaxRatio),
		},
	}
	on := 0
	var hit []string
	for _, cd := range conds {
		if !cd.on {
			continue
		}
		on++
		if cd.hit {
			hit = append(hit, cd.text)
		}
	}
	if on == 0 || (cfg.CleanupConditionMode == "and" && len(hit) < on) {
		return nil
	}
	return hit
}

// idleAtLeast 报告种子至少 d 这么久没有上传或下载数据了：按下载器给的最后活动时间（qB 的 last_activity、
// Transmission 的 activityDate）；没给时按下完的时间，再没有按加进下载器的时间。这一刻正在传的不算（最后活动时间可能还没跟上），
// 时间都不知道时也不算。
func idleAtLeast(t downloader.Torrent, now time.Time, d time.Duration) bool {
	if t.UploadSpeed > 0 || t.DownloadSpeed > 0 {
		return false
	}
	last := t.LastActivity
	if last <= 0 {
		last = t.CompletionOn
	}
	if last <= 0 {
		last = t.DateAdded
	}
	return last > 0 && now.Sub(time.Unix(last, 0)) >= d
}

// isFreeExpiredIncomplete 报告这个下载器里的种子没下载完、免费期已经过了：免费的记录结束时间已过，或者原来免费、
// RSS 后来读到不再免费（free_ended_at，免费取消或提前结束）。结束时间跟着 RSS 每轮读到的详情走，免费延长了就等新的时间。
// 只看推到这个下载器的记录（按下载器编号认，见 recordsOn；同一个哈希可能还有别的下载器、别的站点的记录），
// 而且要每一条都免费已过：有一条还在免费期内或从来不是免费推的就不删——删种会删任务和数据，分不清时宁可不删。
// 有一条开着免费结束处理（pause_on_free_end，按 RSS 的选择暂停或删除）的归免费结束处理，这里不管。
// 只认免费的记录（is_free）：以前 RSS 把半价等优惠的结束时间也记成了 free_end_time，库里留着的这类记录不当成免费到期。
// 时间按时刻比较（julianday），不按文本：库里的时间带各自的时区
func (c *CleanupMonitor) isFreeExpiredIncomplete(t downloader.Torrent, dlName string) bool {
	if t.Progress >= 1.0 {
		return false
	}

	hash := strings.ToLower(t.InfoHash)
	now := time.Now()
	var rows []struct{ Ended, Monitored int }
	err := recordsOn(c.db.Model(&models.TorrentInfo{}), c.downloaderID(dlName), dlName).
		Select("CASE WHEN (is_free = ? AND free_end_time IS NOT NULL AND julianday(free_end_time) < julianday(?))"+
			" OR (free_ended_at IS NOT NULL AND julianday(free_ended_at) <= julianday(?)) THEN 1 ELSE 0 END AS ended,"+
			" CASE WHEN pause_on_free_end = ? THEN 1 ELSE 0 END AS monitored", true, now, now, true).
		Where("LOWER(torrent_hash) = ?", hash).
		Scan(&rows).Error
	if err != nil || len(rows) == 0 {
		return false
	}
	for _, r := range rows {
		if r.Ended == 0 || r.Monitored == 1 {
			return false
		}
	}
	return true
}

// 数据还被别的种子用着时，删了也腾不出空间（只删种子、保留数据）：共用这份数据的种子都在候选里时整组一起挑、空间只算一次；
// 其中有不能删的（受保护、不在管理范围）时整组不挑。sharing 由下载器里的全部种子建。
func (c *CleanupMonitor) emergencyCleanup(cfg *models.SettingsGlobal, sharing *downloader.DataSharing, candidates []downloader.Torrent,
	followers reseedFollowers, alreadyMarked []downloader.Torrent, currentFreeGB float64,
) []downloader.Torrent {
	if !cfg.CleanupRemoveData {
		// 只从下载器移除任务、不删数据文件，磁盘空间一点也不会释放；
		// 继续按体积挑种子只会一轮轮删掉任务和做种状态，空间照样不够。
		if !c.quiet {
			c.logger.Warnf("[自动删种] 磁盘空间不足，但「删除时连数据文件一起删」未开启，紧急清理释放不了空间，跳过额外删除")
		}
		return alreadyMarked
	}

	markedSet := make(map[string]struct{})
	deleting := make(map[string]bool, len(alreadyMarked))
	for _, t := range alreadyMarked {
		markedSet[t.ID] = struct{}{}
		deleting[downloader.TorrentKey(t)] = true
	}
	// freed 是删掉 t 能腾出的空间：数据还被不删的种子用着的不算；共用同一份数据的种子只算一个
	//（同一目录下文件不同的平铺种子不是同一份数据，各算各的）
	counted := map[string]bool{}
	freed := func(t downloader.Torrent) float64 {
		if sharing.Shares(t, deleting) {
			return 0
		}
		for _, o := range sharing.Sharers(t) {
			if counted[downloader.TorrentKey(o)] {
				return 0
			}
		}
		counted[downloader.TorrentKey(t)] = true
		return float64(t.TotalSize)
	}

	type scored struct {
		torrent downloader.Torrent
		score   float64
	}

	candidateKeys := make(map[string]bool, len(candidates)+len(followers.list))
	// 跟着原种子的辅种只跟着它挑（见 cleanup_reseed.go），不单独挑
	for _, t := range followers.list {
		candidateKeys[downloader.TorrentKey(t)] = true
	}
	var extras []scored
	for _, t := range candidates {
		candidateKeys[downloader.TorrentKey(t)] = true
		if _, ok := markedSet[t.ID]; ok {
			continue
		}
		s := c.calcPriority(t)
		extras = append(extras, scored{torrent: t, score: s})
	}

	sort.Slice(extras, func(i, j int) bool {
		return extras[i].score > extras[j].score
	})

	result := make([]downloader.Torrent, len(alreadyMarked))
	copy(result, alreadyMarked)

	bufferGB := cfg.CleanupMinDiskSpaceGB * emergencyBufferPercent
	if bufferGB < emergencyBufferMinGB {
		bufferGB = emergencyBufferMinGB
	}
	targetGB := cfg.CleanupMinDiskSpaceGB + bufferGB
	neededBytes := (targetGB - currentFreeGB) * 1024 * 1024 * 1024
	// 按常规规则已经要删的种子也会释放空间，先算进去，免得再多删
	var freedBytes float64
	for _, t := range alreadyMarked {
		freedBytes += freed(t)
	}

	for _, e := range extras {
		if freedBytes >= neededBytes {
			break
		}
		if deleting[downloader.TorrentKey(e.torrent)] {
			continue // 已经跟着共用数据的种子一起挑上了
		}
		group, ok := []downloader.Torrent{e.torrent}, true
		for _, o := range sharing.Sharers(e.torrent) {
			k := downloader.TorrentKey(o)
			if deleting[k] {
				continue
			}
			if !candidateKeys[k] {
				ok = false
				break
			}
			group = append(group, o)
		}
		if !ok || !followers.together(group, deleting) {
			continue
		}
		for _, g := range group {
			deleting[downloader.TorrentKey(g)] = true
			result = append(result, g)
		}
		freedBytes += freed(e.torrent)
	}

	freedGB := freedBytes / (1024 * 1024 * 1024)
	if !c.quiet {
		c.logger.Infof("[自动删种] 紧急清理: 当前 %.1f GB, 目标 %.1f GB (阈值 %.1f + 缓冲 %.1f), 预计释放 %.1f GB, 额外删除 %d 个种子",
			currentFreeGB, targetGB, cfg.CleanupMinDiskSpaceGB, bufferGB, freedGB, len(result)-len(alreadyMarked))
	}

	return result
}

// withoutLinked 去掉已经硬链接整理进媒体库的种子：删掉它们连数据也腾不出空间（库里的链接还占着），
// 紧急清理不挑它们。打开了「删种时一并删除入库链接」时不去掉：删种后链接也会被清理，空间能腾出来。
func (c *CleanupMonitor) withoutLinked(candidates []downloader.Torrent, dlName string) []downloader.Torrent {
	if c.db == nil || len(candidates) == 0 || !c.db.Migrator().HasTable(&models.MediaTransferHistory{}) {
		return candidates
	}
	var set models.MediaOrganizeSetting
	if err := c.db.Where("id = ?", 1).Limit(1).Find(&set).Error; err == nil && set.DeleteLinksOnRemove {
		return candidates
	}
	var hashes []string
	if err := c.db.Model(&models.MediaTransferHistory{}).
		Where("status = ? AND mode = ? AND downloader_name = ?", models.MediaTransferDone, models.MediaModeHardlink, dlName).
		Distinct().Pluck("info_hash", &hashes).Error; err != nil || len(hashes) == 0 {
		return candidates
	}
	linked := make(map[string]bool, len(hashes))
	for _, h := range hashes {
		linked[strings.ToLower(h)] = true
	}
	out := make([]downloader.Torrent, 0, len(candidates))
	skipped := 0
	for _, t := range candidates {
		if linked[strings.ToLower(t.InfoHash)] {
			skipped++
			continue
		}
		out = append(out, t)
	}
	if skipped > 0 && !c.quiet {
		c.logger.Infof("[自动删种] %s: %d 个种子已经硬链接整理进媒体库，删掉也腾不出空间，紧急清理不挑它们", dlName, skipped)
	}
	return out
}

func (c *CleanupMonitor) calcPriority(t downloader.Torrent) float64 {
	var score float64

	// 停着的优先删：qBittorrent 4.x 叫暂停，5.x 与 Transmission 叫停止
	if t.State == downloader.TorrentPaused || t.State == downloader.TorrentStopped {
		score += 50
	}

	seedTimeH := float64(t.SeedingTime) / 3600
	score += seedTimeH * 0.5

	score += t.Ratio * 10

	if t.UploadSpeed == 0 {
		score += 20
	}

	sizeGB := float64(t.TotalSize) / (1024 * 1024 * 1024)
	score += sizeGB * 2

	return score
}

// updateDatabase 把删掉的种子在这台下载器上的记录标成已过期（按下载器编号认，见 recordsOn）。
func (c *CleanupMonitor) updateDatabase(deleted []downloader.Torrent, dlName string) {
	dlID := c.downloaderID(dlName)
	for _, t := range deleted {
		hash := strings.ToLower(t.InfoHash)
		now := time.Now()
		recordsOn(c.db.Model(&models.TorrentInfo{}), dlID, dlName).
			Where("LOWER(torrent_hash) = ?", hash).
			Updates(map[string]any{
				"is_expired":      true,
				"last_check_time": &now,
			})
	}
}

func splitTags(s string) []string {
	var tags []string
	for _, t := range strings.Split(s, ",") {
		t = strings.TrimSpace(t)
		if t != "" {
			tags = append(tags, t)
		}
	}
	return tags
}

func containsIgnoreCase(slice []string, target string) bool {
	target = strings.ToLower(strings.TrimSpace(target))
	for _, s := range slice {
		if strings.ToLower(strings.TrimSpace(s)) == target {
			return true
		}
	}
	return false
}

func (c *CleanupMonitor) RunManual() (int, error) {
	cfg := c.loadConfig()
	if cfg == nil {
		return 0, fmt.Errorf("无法加载配置")
	}
	if !cfg.CleanupEnabled {
		return 0, fmt.Errorf("自动删种未启用")
	}
	c.runOnce(cfg)
	return 0, nil
}

func torrentIDs(ts []downloader.Torrent) []string {
	ids := make([]string, 0, len(ts))
	for _, t := range ts {
		ids = append(ids, t.ID)
	}
	return ids
}
