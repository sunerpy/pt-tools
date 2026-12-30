package scheduler

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"strconv"
	"strings"
	"sync"
	"time"

	"gorm.io/gorm"

	"github.com/sunerpy/pt-tools/core"
	"github.com/sunerpy/pt-tools/global"
	ptinternal "github.com/sunerpy/pt-tools/internal"
	"github.com/sunerpy/pt-tools/internal/events"
	"github.com/sunerpy/pt-tools/internal/notify"
	"github.com/sunerpy/pt-tools/internal/redact"
	"github.com/sunerpy/pt-tools/internal/taskrecord"
	"github.com/sunerpy/pt-tools/models"
	"github.com/sunerpy/pt-tools/thirdpart/downloader"
)

const (
	defaultCheckInterval     = 5 * time.Minute
	progressUpdateInterval   = 1 * time.Minute
	allTasksProgressInterval = 2 * time.Minute
	archiveCheckInterval     = 6 * time.Hour
	archiveRetentionDays     = 14
	maxRetryCount            = 3
	baseRetryDelay           = 30 * time.Second
	maxRetryDelay            = 10 * time.Minute
	completionCheckTimeout   = 10 * time.Second
	progressUpdateBatchSize  = 50
	maxFreeEndAdvance        = 60 * time.Minute
)

type FreeEndMonitor struct {
	mu            sync.Mutex
	ctx           context.Context
	cancel        context.CancelFunc
	db            *gorm.DB
	downloaderMgr *downloader.DownloaderManager
	checkInterval time.Duration
	pendingTasks  map[uint]*monitorTask
	// inFlight 记录正在处理的种子：独立定时器与周期巡检可能同时拿到同一个到期种子，
	// 只让先到的那个处理，避免重复暂停、删除和改写状态。
	inFlight map[uint]struct{}
	// rerun 是处理期间又到点、被跳过的记录：那次处理结束时再处理一次
	rerun   map[uint]models.TorrentInfo
	wg      sync.WaitGroup
	running bool
	// 每小时最多记录一条缺少时区的示例，避免启动加载和周期巡检重复提醒。
	zoneWarnedAt time.Time
	// pauseConfirmWait 是暂停以后回读状态的间隔（测试里改短）
	pauseConfirmWait time.Duration
	notifier         *MonitorNotifier
	// beforeReschedule 只给测试用：到点处理改期前调用，模拟处理期间别处登记的预约
	beforeReschedule func()
}

// freeEndNotifySource 是免费结束监控告警在通知日志里的来源。
const freeEndNotifySource = "free_end"

// SetNotifier 接上告警用的通知投递器（暂停连续失败时发）。
func (m *FreeEndMonitor) SetNotifier(n *MonitorNotifier) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.notifier = n
}

const (
	// freeEndAlertAfter：暂停（或删除）连续失败这么多次起告警（每个免费期一次）
	freeEndAlertAfter = 3
	// pauseConfirmReads 是暂停以后回读状态的次数，间隔 pauseConfirmWait
	pauseConfirmReads       = 3
	defaultPauseConfirmWait = time.Second
	// pendingPushGrace：推送标记写下不到这么久的不碰（推送可能还在进行）
	pendingPushGrace = 2 * time.Minute
	// pendingPushExpire：标记写下这么久下载器里还没有，就是加入没发生
	pendingPushExpire = 30 * time.Minute
)

// freeEndBackoff 是第 n 次失败以后的重试间隔：30 秒起翻倍，10 分钟封顶。
func freeEndBackoff(n int) time.Duration {
	if n < 1 {
		n = 1
	}
	d := baseRetryDelay
	for i := 1; i < n && d < maxRetryDelay; i++ {
		d *= 2
	}
	return min(d, maxRetryDelay)
}

// freeEndMonitored 报告这条记录现在还归免费结束监控管：开着到期暂停、没有手动恢复过、没暂停也没完成、有任务编号，
// 而且有处理时刻（计划暂停时间，或者免费的结束时间）。
func freeEndMonitored(t models.TorrentInfo) bool {
	return t.PauseOnFreeEnd && !t.FreeEndPauseOverridden && !t.IsPausedBySystem && !t.IsCompleted && t.DownloaderTaskID != "" &&
		(t.PausePlannedAt != nil || (t.IsFree && t.FreeEndTime != nil))
}

// 免费结束处理写下的暂停原因的开头（见 markPaused、markAutoDeleted）
const (
	freeEndedReasonPrefix  = "免费期结束"
	freeEndingReasonPrefix = "免费期临近结束"
)

// IsFreeEndPause 报告暂停原因是免费结束处理写下的（到期暂停、提前暂停、受保护改成的暂停）。
// 「暂停任务」页手动恢复这样的种子时记下 FreeEndPauseOverridden，免费结束的处理不再暂停它。
func IsFreeEndPause(reason string) bool {
	return strings.HasPrefix(reason, freeEndedReasonPrefix) || strings.HasPrefix(reason, freeEndingReasonPrefix)
}

// pauseDeadline 是这条记录该处理（暂停或删除）的时刻：计划暂停时间与「免费结束时间减提前量」里更早的那个，
// 都没有时为零。计划暂停时间在推送时按结束时间写下；RSS 读到已推送的种子免费缩短、取消时把它改早。
func pauseDeadline(t models.TorrentInfo, advance time.Duration) time.Time {
	var d time.Time
	if t.PausePlannedAt != nil {
		d = *t.PausePlannedAt
	}
	if t.IsFree && t.FreeEndTime != nil {
		if e := effectiveDeadline(t.FreeEndTime, advance); d.IsZero() || e.Before(d) {
			d = e
		}
	}
	return d
}

// dbTime 把写进库里、会在 SQL 里比较的时间换成进程本地时区，与 internal.DBTime 一致（见那里的说明）。
func dbTime(t time.Time) time.Time { return t.In(time.Local) }

// 归免费结束监控管的记录（与 freeEndMonitored 同一个条件）
const monitoredWhere = "pause_on_free_end = ? AND free_end_pause_overridden = ? AND is_paused_by_system = ? AND is_completed = ? AND " +
	"downloader_task_id != '' AND " +
	"(pause_planned_at IS NOT NULL OR (is_free = ? AND free_end_time IS NOT NULL))"

// 到了处理时刻的记录：计划暂停时间已到，或者免费结束时间减提前量已到
//
// 时间按时刻比较（julianday），不按文本：SQLite 按文本存时间，旧记录与新记录的时区可能不一样。
const dueWhere = "((pause_planned_at IS NOT NULL AND julianday(pause_planned_at) <= julianday(?)) OR " +
	"(is_free = ? AND free_end_time IS NOT NULL AND julianday(free_end_time) <= julianday(?)))"

// SQLite 和驱动都把没写时区的时间当成 UTC。转成 time.Time 后已经无法区分裸时间与明确的 UTC，
// 所以在原有查询里一并读出文本。只用它做诊断，不猜时区、不改变暂停或删除的时刻（#1062）。
type freeEndRow struct {
	models.TorrentInfo
	EndText  string
	PlanText string
}

func (m *FreeEndMonitor) monitoredRows(query *gorm.DB) ([]freeEndRow, error) {
	var rows []freeEndRow
	err := query.Model(&models.TorrentInfo{}).
		Select("*, CAST(free_end_time AS TEXT) AS end_text, CAST(pause_planned_at AS TEXT) AS plan_text").
		Where(monitoredWhere, true, false, false, false, true).Find(&rows).Error
	if err != nil {
		return nil, err
	}
	for i := range rows {
		row := &rows[i]
		if row.IsFree && row.FreeEndTime != nil && missingTimeZone(row.EndText) {
			m.warnMissingTimeZone(row.ID, "free_end_time", *row.FreeEndTime)
			break
		}
		if row.PausePlannedAt != nil && missingTimeZone(row.PlanText) {
			m.warnMissingTimeZone(row.ID, "pause_planned_at", *row.PausePlannedAt)
			break
		}
	}
	return rows, nil
}

func missingTimeZone(raw string) bool {
	// 跳过日期中的两个减号。带时区的值在日期后面有 Z、正偏移或负偏移。
	return len(raw) >= len(time.DateOnly) && !strings.ContainsAny(raw[len(time.DateOnly):], "Zz+-")
}

func (m *FreeEndMonitor) warnMissingTimeZone(id uint, field string, value time.Time) {
	m.mu.Lock()
	if time.Since(m.zoneWarnedAt) < time.Hour {
		m.mu.Unlock()
		return
	}
	m.zoneWarnedAt = time.Now()
	m.mu.Unlock()

	global.GetSlogger().Warnf("[FreeEndMonitor] 检测到缺少时区的时间，按 UTC 读取（例如种子记录 ID=%d 的 %s 对应本机时间 %s）。"+
		"请核对同批任务的免费结束时间，有偏差请先在下载器暂停。新任务请用「批量等免费」，不要手动改库。", id, field, value.Local().Format(time.RFC3339))
}

type monitorTask struct {
	torrentID uint
	timer     *time.Timer
	cancel    context.CancelFunc
	// deadline 是这次预约的处理时刻（ScheduleTorrent 据此判断要不要换掉旧的预约）
	deadline time.Time
}

func NewFreeEndMonitor(db *gorm.DB, downloaderMgr *downloader.DownloaderManager) *FreeEndMonitor {
	ctx, cancel := context.WithCancel(context.Background())
	return &FreeEndMonitor{
		ctx:           ctx,
		cancel:        cancel,
		db:            db,
		downloaderMgr: downloaderMgr,
		checkInterval: defaultCheckInterval,
		pendingTasks:  make(map[uint]*monitorTask),
		inFlight:      make(map[uint]struct{}),
	}
}

// beginProcessing 占用种子的处理权；已有协程在处理时返回 false。
func (m *FreeEndMonitor) beginProcessing(id uint) bool {
	return m.beginProcessingOrRerun(models.TorrentInfo{ID: id})
}

// beginProcessingOrRerun 取得这条记录的处理权；正在处理时在同一次加锁里记下补跑（rec 是到点时手里的记录），
// 由那次处理结束时的 endProcessing 接着做。判断与记下补跑分两次加锁的话，中间那次处理可能已经结束、没看到补跑
func (m *FreeEndMonitor) beginProcessingOrRerun(rec models.TorrentInfo) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.inFlight == nil {
		m.inFlight = make(map[uint]struct{})
	}
	if _, busy := m.inFlight[rec.ID]; busy {
		if m.rerun == nil {
			m.rerun = make(map[uint]models.TorrentInfo)
		}
		m.rerun[rec.ID] = rec
		return false
	}
	delete(m.rerun, rec.ID) // 这次处理会读最新的记录，之前记下的补跑不用了
	m.inFlight[rec.ID] = struct{}{}
	return true
}

// endProcessing 结束一条记录的处理。处理期间这条记录又到点了（RSS 把免费期改短、计时器立刻触发，那次因为正在处理
// 直接返回）：这里马上再处理一次，按库里最新的记录办；不然那个已经触发过的计时器不会再响，要等周期巡检。
func (m *FreeEndMonitor) endProcessing(id uint) {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.inFlight, id)
	again, ok := m.rerun[id]
	if !ok {
		return
	}
	delete(m.rerun, id)
	if m.ctx.Err() != nil {
		return // 已经停止：下次启动时按记录重新预约
	}
	m.wg.Add(1)
	go func() {
		defer m.wg.Done()
		m.handleFreeEndedTorrent(again)
	}()
}

func (m *FreeEndMonitor) advanceDuration() time.Duration {
	var cfg models.SettingsGlobal
	if err := m.db.First(&cfg).Error; err != nil {
		return 0
	}
	adv := time.Duration(cfg.FreeEndAdvanceMinutes) * time.Minute
	if adv < 0 {
		return 0
	}
	if adv > maxFreeEndAdvance {
		return maxFreeEndAdvance
	}
	return adv
}

func effectiveDeadline(freeEnd *time.Time, advance time.Duration) time.Time {
	if freeEnd == nil {
		return time.Time{}
	}
	return freeEnd.Add(-advance)
}

func (m *FreeEndMonitor) Start() error {
	m.mu.Lock()
	if m.running {
		m.mu.Unlock()
		return nil
	}
	m.running = true
	m.mu.Unlock()

	if err := m.loadPendingTasksFromDB(); err != nil {
		global.GetSlogger().Errorf("加载待处理任务失败: %v", err)
	}

	m.wg.Add(4)
	go m.periodicCheck()
	go m.periodicProgressUpdate()
	go m.periodicArchive()
	go m.periodicAllTasksProgressUpdate()

	global.GetSlogger().Info("免费结束监控器已启动")
	return nil
}

func (m *FreeEndMonitor) Stop() {
	m.mu.Lock()
	if !m.running {
		m.mu.Unlock()
		return
	}
	m.running = false
	m.mu.Unlock()

	m.stopTimers()
	m.wg.Wait()
	global.GetSlogger().Info("免费结束监控器已停止")
}

func (m *FreeEndMonitor) loadPendingTasksFromDB() error {
	torrents, err := m.monitoredRows(m.db)
	if err != nil {
		return fmt.Errorf("查询待监控种子失败: %w", err)
	}

	now := time.Now()
	adv := m.advanceDuration()
	for i := range torrents {
		t := torrents[i].TorrentInfo
		if pauseDeadline(t, adv).Before(now) {
			m.wg.Add(1)
			go func(torrent models.TorrentInfo) {
				defer m.wg.Done()
				m.handleFreeEndedTorrent(torrent)
			}(t)
			continue
		}
		m.scheduleTask(t)
	}

	global.GetSlogger().Infof("从数据库加载了 %d 个待监控种子", len(torrents))
	return nil
}

// ScheduleTorrent 按记录预约到期处理。已经预约过、处理时刻没变的不重复预约；时刻变了（RSS 读到免费缩短、取消或延长）就换掉旧的。
func (m *FreeEndMonitor) ScheduleTorrent(torrent models.TorrentInfo) {
	// 只管免费的种子：半价、2X 这类优惠结束时不暂停也不删（以前 RSS 把它们的结束时间也记成了免费到期）
	if !torrent.PauseOnFreeEnd || torrent.FreeEndPauseOverridden {
		return
	}
	if torrent.PausePlannedAt == nil && (!torrent.IsFree || torrent.FreeEndTime == nil) {
		if torrent.IsFree {
			global.GetSlogger().Debugf("[FreeEndMonitor] 跳过调度 (种子:%s, ID:%d): FreeEndTime 为空", torrent.Title, torrent.ID)
		}
		return
	}
	if torrent.DownloaderTaskID == "" {
		global.GetSlogger().Debugf("[FreeEndMonitor] 跳过调度 (种子:%s, ID:%d): DownloaderTaskID 为空，将由周期巡检兜底", torrent.Title, torrent.ID)
		return
	}

	adv := m.advanceDuration()
	deadline := pauseDeadline(torrent, adv)

	m.mu.Lock()
	defer m.mu.Unlock()

	if old, exists := m.pendingTasks[torrent.ID]; exists {
		if old.deadline.Equal(deadline) {
			return
		}
		stopTask(old)
		delete(m.pendingTasks, torrent.ID)
	}

	if !m.scheduleAtLocked(torrent, deadline) {
		return
	}
	global.GetSlogger().Infof("[FreeEndMonitor] 已调度种子 %s (ID:%d) 的免费结束监控，将在 %v 后检查",
		torrent.Title, torrent.ID, time.Until(deadline))
}

// stopTimers 取消监控器的上下文并停掉全部预约，都在 mu 里做。到点的计时器回调也在 mu 里先看上下文、再登记到 wg，
// 所以 stopTimers 之后的 wg.Wait 要么等到已经开始的处理，要么那次回调看到已取消、不再开始；不然回调在 wg.Wait
// 返回以后才 Add，处理在停止以后接着跑（读已经关掉的库、和别的代码同时改全局状态）。
func (m *FreeEndMonitor) stopTimers() {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.cancel()
	for _, task := range m.pendingTasks {
		stopTask(task)
	}
	m.pendingTasks = make(map[uint]*monitorTask)
}

func stopTask(task *monitorTask) {
	if task.timer != nil {
		task.timer.Stop()
	}
	if task.cancel != nil {
		task.cancel()
	}
}

// scheduleTask 按当前的提前量登记这条记录，登记了返回 true（监控已停止时不登记）。
func (m *FreeEndMonitor) scheduleTask(torrent models.TorrentInfo) bool {
	adv := m.advanceDuration()
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.scheduleTaskLockedWithAdvance(torrent, adv)
}

// scheduleTaskLockedWithAdvance 按提前量登记这条记录（调用方持有 mu），登记了返回 true。
func (m *FreeEndMonitor) scheduleTaskLockedWithAdvance(torrent models.TorrentInfo, advance time.Duration) bool {
	deadline := pauseDeadline(torrent, advance)
	if deadline.IsZero() {
		return false
	}
	return m.scheduleAtLocked(torrent, deadline)
}

// rescheduleLocked 给到期处理里的改期与重试用（调用方持有 mu）：这条记录的计时器已经在处理开始时停掉、从表里删了，
// 表里还有预约说明是处理期间别处（RSS 刷新资格、推送）按更新的记录登记的。那个预约不晚于 deadline 就留着它
// （到时处理函数会重读记录，早到无害；按这里读到的旧记录换掉它，缩短了的免费期会被推迟到下一轮巡检），
// 否则停掉它再按 deadline 登记。返回实际生效的处理时刻；监控已停止时第二个返回值为 false。
func (m *FreeEndMonitor) rescheduleLocked(torrent models.TorrentInfo, deadline time.Time) (time.Time, bool) {
	if old, exists := m.pendingTasks[torrent.ID]; exists {
		// 不晚于 deadline 的留着，到点了的也留着：它的回调要么还在等锁、马上就跑，要么已经跑过、因为这次处理正在进行
		// 记下了补跑（beginProcessingOrRerun），这次处理结束时接着做。停掉它的话，还在等锁的回调看到已取消就直接返回了
		if !old.deadline.After(deadline) {
			return old.deadline, m.ctx.Err() == nil
		}
		stopTask(old)
	}
	if !m.scheduleAtLocked(torrent, deadline) {
		return time.Time{}, false
	}
	return deadline, true
}

// scheduleAtLocked 在 deadline 处理这条记录（调用方持有 mu），登记了返回 true。到时处理函数会重读记录，不用这里的结构体判断。
func (m *FreeEndMonitor) scheduleAtLocked(torrent models.TorrentInfo, deadline time.Time) bool {
	if m.ctx.Err() != nil {
		return false // 已经停止（stopTimers）：停止时还在跑的处理（重试、改期）不再登记新的计时器
	}
	delay := max(time.Until(deadline), 0)

	ctx, cancel := context.WithCancel(m.ctx)
	task := &monitorTask{
		torrentID: torrent.ID,
		cancel:    cancel,
		deadline:  deadline,
	}

	task.timer = time.AfterFunc(delay, func() {
		// 在 mu 里看上下文、登记到 wg（见 stopTimers）：停止与取消也在 mu 里做，两边不会交错
		m.mu.Lock()
		if ctx.Err() != nil {
			m.mu.Unlock()
			return
		}
		m.wg.Add(1)
		m.mu.Unlock()
		go func() {
			defer m.wg.Done()
			m.handleFreeEndedTorrent(torrent)
		}()
	})

	m.pendingTasks[torrent.ID] = task
	global.GetSlogger().Debugf("已调度种子 %s (ID:%d) 的免费结束监控，将在 %v 后检查", torrent.Title, torrent.ID, delay)
	return true
}

func (m *FreeEndMonitor) CancelTorrent(torrentID uint) {
	m.mu.Lock()
	defer m.mu.Unlock()

	if task, exists := m.pendingTasks[torrentID]; exists {
		stopTask(task)
		delete(m.pendingTasks, torrentID)
	}
}

func (m *FreeEndMonitor) periodicCheck() {
	defer m.wg.Done()

	m.checkAndProcessExpiredTorrents()
	m.reconcilePendingPushes()

	ticker := time.NewTicker(m.checkInterval)
	defer ticker.Stop()

	for {
		select {
		case <-m.ctx.Done():
			return
		case <-ticker.C:
			m.checkAndProcessExpiredTorrents()
			m.reconcilePendingPushes()
		}
	}
}

func (m *FreeEndMonitor) periodicProgressUpdate() {
	defer m.wg.Done()

	m.updateAllMonitoredProgress()

	ticker := time.NewTicker(progressUpdateInterval)
	defer ticker.Stop()

	for {
		select {
		case <-m.ctx.Done():
			return
		case <-ticker.C:
			m.updateAllMonitoredProgress()
		}
	}
}

func (m *FreeEndMonitor) updateAllMonitoredProgress() {
	var torrents []models.TorrentInfo
	// 按上次检查时间轮转：每批处理最久没更新的，任务多于一批时后面的也能轮到。
	err := m.db.Where(
		"pause_on_free_end = ? AND is_paused_by_system = ? AND is_completed = ? AND downloader_task_id != ''",
		true, false, false,
	).Order("last_check_time ASC, id ASC").Limit(progressUpdateBatchSize).Find(&torrents).Error
	if err != nil {
		global.GetSlogger().Errorf("查询待更新进度的种子失败: %v", err)
		return
	}

	if len(torrents) == 0 {
		return
	}

	global.GetSlogger().Debugf("开始更新 %d 个种子的下载进度", len(torrents))

	// 缓存的是 DownloaderManager 持有的共享实例，用完不能 Close。
	downloaderCache := make(map[string]downloader.Downloader)

	for _, t := range torrents {
		dl, ok := downloaderCache[t.DownloaderName]
		if !ok {
			var err error
			dl, err = m.getDownloader(t)
			if err != nil {
				global.GetSlogger().Warnf("获取下载器失败 (种子:%s): %v", t.Title, err)
				m.touchCheckTime(t.ID)
				continue
			}
			downloaderCache[t.DownloaderName] = dl
		}

		info, err := dl.GetTorrent(t.DownloaderTaskID)
		if err != nil {
			if errors.Is(err, downloader.ErrTorrentNotFound) {
				global.GetSlogger().Warnf("种子已从下载器删除，标记任务状态 (种子:%s, TaskID:%s)", t.Title, t.DownloaderTaskID)
				m.markRemovedFromDownloader(t)
				continue
			}
			global.GetSlogger().Warnf("获取种子信息失败 (种子:%s, TaskID:%s): %v", t.Title, t.DownloaderTaskID, err)
			m.touchCheckTime(t.ID)
			continue
		}

		progress := info.Progress * 100
		updates := map[string]any{
			"progress":        progress,
			"torrent_size":    info.TotalSize,
			"last_check_time": time.Now(),
			"check_count":     gorm.Expr("check_count + 1"),
		}

		completed := isTorrentTrulyCompleted(info)
		if completed {
			updates["is_completed"] = true
			updates["completed_at"] = time.Now()
			global.GetSlogger().Infof("种子已完成下载: %s (ID:%d, state=%s)", t.Title, t.ID, info.State)
		}

		if res := m.progressUpdate(t.ID, completed).Updates(updates); res.Error != nil {
			global.GetSlogger().Errorf("更新种子进度失败 (种子:%s): %v", t.Title, res.Error)
		} else if completed && res.RowsAffected > 0 {
			publishCompleted(t, info.InfoHash)
		}
	}

	global.GetSlogger().Debugf("已更新 %d 个种子的下载进度", len(torrents))
}

// isTorrentTrulyCompleted returns true only when the torrent is *actually*
// finished from the user's perspective: progress == 1.0 AND the downloader
// reports a state that means the data is complete (seeding/queued/checking
// post-download). A 100% progress reading on its own is unreliable because:
//   - qBit may briefly report progress=1.0 in transient states like
//     `checkingResumeData` after add, then drop back as files mismatch
//     (`missingFiles`) — marking complete locks us out of the free-end timer.
//   - paused/error/missingFiles at 100% means user/downloader interrupted
//     and we cannot infer "done". Free-end timer must still fire.
//
// isTorrentTrulyCompleted returns true only when the torrent is *actually*
// finished from the user's perspective: progress == 1.0 AND the downloader
// reports a state that means the data is complete (seeding/queued).
//
// Why TorrentChecking is excluded: qBit's mapQbitState collapses
// checkingDL / checkingUP / checkingResumeData onto a single generic
// TorrentChecking. checkingResumeData runs *before* downloading on add,
// so progress=1.0 there is meaningless (it's verifying an unexpectedly
// pre-existing file, not real completion). Excluding the whole group
// costs at most one cycle of latency for a torrent in checkingUP, which
// flips to TorrentSeeding on the next pass anyway.
//
// Why TorrentPaused / TorrentError are excluded: a paused-at-100% or
// missingFiles-at-100% torrent is in a degraded state where we cannot
// claim completion; the free-end timer must still fire so we can pause
// it explicitly when the free window closes.
func isTorrentTrulyCompleted(info downloader.Torrent) bool {
	if info.Progress < 1.0 {
		return false
	}
	switch info.State {
	case downloader.TorrentSeeding, downloader.TorrentQueued:
		return true
	}
	return false
}

func (m *FreeEndMonitor) checkAndProcessExpiredTorrents() {
	now := time.Now()
	cutoff := now.Add(m.advanceDuration())

	torrents, err := m.monitoredRows(m.db.Where(dueWhere, now, true, cutoff))
	if err != nil {
		global.GetSlogger().Errorf("查询已过期种子失败: %v", err)
		return
	}

	if len(torrents) > 0 {
		global.GetSlogger().Infof("发现 %d 个免费期已结束的种子，开始处理", len(torrents))
	}

	for i := range torrents {
		m.wg.Add(1)
		go func(torrent models.TorrentInfo) {
			defer m.wg.Done()
			m.handleFreeEndedTorrent(torrent)
		}(torrents[i].TorrentInfo)
	}

	m.rescheduleMissingFutureTorrents(cutoff)
}

// rescheduleMissingFutureTorrents catches torrents that should have an
// in-process timer but don't — e.g. when the initial Schedule call was
// missed because DownloaderTaskID hadn't been written yet, or a process
// restart dropped the timer for a row whose loadPendingTasksFromDB
// excluded it (transient is_paused_by_system / is_completed flag, etc.).
//
// Without this safety net, a future-expiring torrent missed by the
// in-memory scheduler would only be picked up after free_end_time has
// already passed (worst case: 5 minutes of non-free download before
// pause). Calling ScheduleTorrent is idempotent (it returns early when
// the torrent is already in pendingTasks), so this is a cheap reconcile.
func (m *FreeEndMonitor) rescheduleMissingFutureTorrents(cutoff time.Time) {
	now := time.Now()
	// Cap the scan like updateAllMonitoredProgress: rows beyond the batch are
	// reconciled by the next 5-min periodicCheck (idempotent), so capping here
	// bounds a restart-time mass load without dropping any torrent permanently.
	// 已在内存里预约过的种子在 SQL 里排除：否则前 50 条都已预约时，每一批都只拿到它们，后面的永远补不上。
	query := m.db.Where("NOT "+dueWhere, now, true, cutoff)
	if pending := m.pendingTaskIDs(); len(pending) > 0 {
		query = query.Where("id NOT IN ?", pending)
	}
	torrents, err := m.monitoredRows(query.Order("COALESCE(pause_planned_at, free_end_time) ASC, id ASC").Limit(progressUpdateBatchSize))
	if err != nil {
		global.GetSlogger().Errorf("查询待补预约种子失败: %v", err)
		return
	}

	// Read advance once outside the hot mutex to avoid a DB query per torrent
	// under the lock.
	adv := m.advanceDuration()
	rescheduled := 0
	m.mu.Lock()
	for i := range torrents {
		t := torrents[i].TorrentInfo
		if _, exists := m.pendingTasks[t.ID]; exists {
			continue
		}
		if m.scheduleTaskLockedWithAdvance(t, adv) {
			rescheduled++
		}
	}
	m.mu.Unlock()

	if rescheduled > 0 {
		global.GetSlogger().Infof("[FreeEndMonitor] 周期巡检：补预约了 %d 个未在内存中的未来过期种子", rescheduled)
	}
}

// touchCheckTime 只更新检查时间：这一轮没能更新进度的任务也排到队尾，
// 否则持续失败的任务会一直占着每批最前面的名额。
func (m *FreeEndMonitor) touchCheckTime(id uint) {
	if err := m.db.Model(&models.TorrentInfo{}).Where("id = ?", id).Update("last_check_time", time.Now()).Error; err != nil {
		global.GetSlogger().Warnf("更新检查时间失败 (ID:%d): %v", id, err)
	}
}

// pendingTaskIDs 返回当前已在内存里预约的种子 ID。
func (m *FreeEndMonitor) pendingTaskIDs() []uint {
	m.mu.Lock()
	defer m.mu.Unlock()
	ids := make([]uint, 0, len(m.pendingTasks))
	for id := range m.pendingTasks {
		ids = append(ids, id)
	}
	return ids
}

// handleFreeEndedTorrent 处理到了暂停时间的种子。登记时的结构体只用来找记录：处理前重读，
// 不再归监控管（关了到期暂停、已暂停、已完成）就不动，免费延长了就按新的结束时间重新预约。
func (m *FreeEndMonitor) handleFreeEndedTorrent(scheduled models.TorrentInfo) {
	if !m.beginProcessingOrRerun(scheduled) {
		// 正在处理：已经记下补跑，那次处理结束时按最新的记录再处理一次（见 endProcessing）
		global.GetSlogger().Debugf("[FreeEndMonitor] 种子正在处理中，处理完再看一次 (种子:%s, ID:%d)", scheduled.Title, scheduled.ID)
		return
	}
	defer m.endProcessing(scheduled.ID)

	// 表里这条记录的预约停掉再删（周期巡检触发时它可能是别处刚登记、还没到点的那个）：处理完要改期时再登记一个，
	// 同一条记录不会同时挂着两个计时器
	m.mu.Lock()
	if task, exists := m.pendingTasks[scheduled.ID]; exists {
		stopTask(task)
		delete(m.pendingTasks, scheduled.ID)
	}
	m.mu.Unlock()

	var torrent models.TorrentInfo
	if err := m.db.First(&torrent, scheduled.ID).Error; err != nil {
		global.GetSlogger().Warnf("[FreeEndMonitor] 读取种子记录失败，周期巡检会再处理 (ID:%d): %v", scheduled.ID, err)
		return
	}
	if !freeEndMonitored(torrent) {
		global.GetSlogger().Debugf("[FreeEndMonitor] 种子已不需要到期处理，跳过 (种子:%s, ID:%d)", torrent.Title, torrent.ID)
		return
	}
	adv := m.advanceDuration()
	if deadline := pauseDeadline(torrent, adv); deadline.After(time.Now()) {
		// 免费延长了（或提前量改小了）：按记录里现在的处理时刻重新预约
		// 用上面算好的时刻登记（不再读一次提前量），日志写的就是实际生效的时刻；表里已有更早的预约（处理期间 RSS 按
		// 更新的记录登记的）就留着它
		if m.beforeReschedule != nil {
			m.beforeReschedule()
		}
		m.mu.Lock()
		at, scheduled := m.rescheduleLocked(torrent, deadline)
		m.mu.Unlock()
		if scheduled {
			global.GetSlogger().Infof("[FreeEndMonitor] 种子 %s 的处理时刻变晚了，改在 %s 处理", torrent.Title, at.Format(time.DateTime))
		}
		return
	}
	advanced := adv > 0
	global.GetSlogger().Debugf("[FreeEndMonitor] 开始处理免费期结束的种子: ID=%d, Title=%s, TaskID=%s, Downloader=%s",
		torrent.ID, torrent.Title, torrent.DownloaderTaskID, torrent.DownloaderName)

	// 种子仍处于待处理状态才继续：已被前一次处理暂停或标记完成的直接跳过。
	// 同时处理同一个种子由上面的 inFlight 挡住，这个条件更新只更新 last_check_time，挡不住并发。
	result := m.db.Model(&models.TorrentInfo{}).
		Where("id = ? AND is_paused_by_system = ? AND is_completed = ?", torrent.ID, false, false).
		Update("last_check_time", time.Now())
	if result.Error != nil {
		global.GetSlogger().Errorf("[FreeEndMonitor] 获取处理锁失败 (种子:%s, ID:%d): %v", torrent.Title, torrent.ID, result.Error)
		return
	}
	if result.RowsAffected == 0 {
		// 种子已被其他 goroutine 处理（已暂停或已完成），跳过
		global.GetSlogger().Debugf("[FreeEndMonitor] 种子已被处理，跳过 (种子:%s, ID:%d)", torrent.Title, torrent.ID)
		return
	}

	dl, err := m.getDownloader(torrent)
	if err != nil {
		global.GetSlogger().Errorf("[FreeEndMonitor] 获取下载器失败 (种子:%s, ID:%d): %v", torrent.Title, torrent.ID, err)
		m.markRetry(torrent, fmt.Sprintf("获取下载器失败: %v", err))
		return
	}
	// dl 是 DownloaderManager 持有的共享实例，不能 Close：关掉会断开其他调用方正在用的会话。

	global.GetSlogger().Debugf("[FreeEndMonitor] 成功获取下载器: %s (类型:%s)", dl.GetName(), dl.GetType())

	ctx, cancel := context.WithTimeout(m.ctx, completionCheckTimeout)
	defer cancel()

	completed, progress, totalSize, err := m.checkTorrentCompletion(ctx, dl, torrent.DownloaderTaskID)
	if err != nil {
		if errors.Is(err, downloader.ErrTorrentNotFound) {
			// 任务已经不在下载器里：不会再下载，不用暂停
			global.GetSlogger().Infof("[FreeEndMonitor] 种子 %s 已不在下载器里，不再监控", torrent.Title)
			m.markRemovedFromDownloader(torrent)
			return
		}
		global.GetSlogger().Errorf("[FreeEndMonitor] 检查种子完成状态失败 (种子:%s, TaskID:%s): %v", torrent.Title, torrent.DownloaderTaskID, err)
		m.markRetry(torrent, fmt.Sprintf("检查完成状态失败: %v", err))
		return
	}

	global.GetSlogger().Debugf("[FreeEndMonitor] 种子状态: Title=%s, Progress=%.2f%%, TotalSize=%d, Completed=%v",
		torrent.Title, progress, totalSize, completed)

	if completed {
		m.markCompleted(torrent, totalSize)
		global.GetSlogger().Infof("[FreeEndMonitor] 种子 %s 已完成下载，无需暂停", torrent.Title)
		return
	}

	protectedWhy := ""
	// 删除还是暂停看推送时写进记录的选择（这条 RSS 当时的设置），不看 RSS 现在的设置
	if torrent.FreeEndDelete {
		why, handled := m.autoDeleteFreeEnded(dl, torrent, progress, totalSize, advanced)
		if handled {
			return
		}
		// 受保护（保留、保护标签或 H&R 没做满），或者读不出保护信息：不删，改成暂停
		protectedWhy = why
		global.GetSlogger().Infof("[FreeEndMonitor] 种子 %s 受保护，不删除、改成暂停：%s", torrent.Title, why)
	}

	global.GetSlogger().Infof("[FreeEndMonitor] 准备暂停种子: %s (进度:%.1f%%, TaskID:%s)", torrent.Title, progress, torrent.DownloaderTaskID)

	if err := m.pauseAndConfirm(ctx, dl, torrent); err != nil {
		global.GetSlogger().Errorf("[FreeEndMonitor] 暂停种子失败 (种子:%s): %v", torrent.Title, err)
		m.markRetry(torrent, err.Error())
		return
	}

	m.markPaused(torrent, progress, totalSize, advanced, protectedWhy)
	global.GetSlogger().Infof("[FreeEndMonitor] 种子 %s 已暂停 (进度:%.1f%%, 原因:免费期结束)", torrent.Title, progress)
}

// autoDeleteFreeEnded 在删除锁里删免费期结束、还没下完的种子（推送时这条 RSS 选了删除，见 internal.RemovalMutex）：
// 先重新读这个种子，带保留、保护标签或 H&R 没做满（打开了「保护 H&R 种子」时）的不删，返回原因由调用方改成暂停；
// 读不出这些信息时同样不删。handled 为真时已经处理完：删掉了、种子已经不在了，或者失败了、已经安排重试。
func (m *FreeEndMonitor) autoDeleteFreeEnded(dl downloader.Downloader, torrent models.TorrentInfo, progress float64, totalSize int64, advanced bool) (protectedWhy string, handled bool) {
	mu := ptinternal.RemovalMutex()
	mu.Lock()
	defer mu.Unlock()
	fresh, err := dl.GetTorrent(torrent.DownloaderTaskID)
	if errors.Is(err, downloader.ErrTorrentNotFound) {
		global.GetSlogger().Infof("[FreeEndMonitor] 种子 %s 已不在下载器里，不再监控", torrent.Title)
		m.markRemovedFromDownloader(torrent)
		return "", true
	}
	if err != nil {
		global.GetSlogger().Errorf("[FreeEndMonitor] 自动删除前读取种子失败 (种子:%s): %v", torrent.Title, err)
		m.markRetry(torrent, fmt.Sprintf("自动删除前读取种子失败: %v", err))
		return "", true
	}
	if why := m.freeEndProtection(fresh); why != "" {
		return why, false
	}

	global.GetSlogger().Infof("[FreeEndMonitor] 准备自动删除种子: %s (进度:%.1f%%, TaskID:%s)", torrent.Title, progress, torrent.DownloaderTaskID)
	// 数据还被别的种子用着（如辅种）时只删种子、保留数据；读不到种子列表就下次再试
	withData, err := dataNotShared(dl, torrent.DownloaderTaskID)
	if err != nil {
		global.GetSlogger().Errorf("[FreeEndMonitor] 自动删除前读取种子列表失败 (种子:%s): %v", torrent.Title, err)
		m.markRetry(torrent, fmt.Sprintf("自动删除失败: %v", err))
		return "", true
	}
	if !withData {
		global.GetSlogger().Infof("[FreeEndMonitor] 种子 %s 的数据还被别的种子用着，只删种子、保留数据", torrent.Title)
	}
	if err := dl.RemoveTorrent(torrent.DownloaderTaskID, withData); err != nil {
		if !errors.Is(err, downloader.ErrTorrentNotFound) {
			global.GetSlogger().Errorf("[FreeEndMonitor] 自动删除种子失败 (种子:%s): %v", torrent.Title, err)
			m.markRetry(torrent, fmt.Sprintf("自动删除失败: %v", err))
			return "", true
		}
	}

	m.markAutoDeleted(torrent, progress, totalSize, advanced)
	global.GetSlogger().Infof("[FreeEndMonitor] 种子 %s 已自动删除 (进度:%.1f%%, 原因:免费期结束)", torrent.Title, progress)
	return "", true
}

// freeEndProtection 是免费结束时不删这个种子的原因，空串表示可以删：保留标签、保护标签、H&R 没做满（打开了「保护 H&R 种子」时），
// 与自动删种的 hard 保护相同（见 SeedGuard.Hard）。读不出全局设置或 H&R 信息时也不删（宁可暂停也不删掉受保护的种子）。
func (m *FreeEndMonitor) freeEndProtection(t downloader.Torrent) string {
	var cfg models.SettingsGlobal
	if err := m.db.First(&cfg).Error; err != nil {
		return "读不到全局设置"
	}
	guard, err := NewSeedGuard(m.db, &cfg)
	if err != nil {
		return "读不到 H&R 信息"
	}
	return guard.Hard(t).Text
}

// dataNotShared 报告删除下载器里的这个种子时能不能连数据一起删：没有别的种子用着它的数据。
// 种子已不在列表里时返回 true（删除会报种子不存在）。
func dataNotShared(dl downloader.Downloader, taskID string) (bool, error) {
	all, err := dl.GetAllTorrents()
	if err != nil {
		return false, fmt.Errorf("读取下载器种子失败: %w", err)
	}
	for _, t := range all {
		if t.ID == taskID || strings.EqualFold(t.InfoHash, taskID) {
			return !downloader.NewDataSharing(all, downloader.FilesOf(dl)).Shares(t, nil), nil
		}
	}
	return true, nil
}

// TestHandleFreeEndedTorrent 暴露给测试/调试命令使用
func (m *FreeEndMonitor) TestHandleFreeEndedTorrent(torrent models.TorrentInfo) {
	m.handleFreeEndedTorrent(torrent)
}

func (m *FreeEndMonitor) getDownloader(torrent models.TorrentInfo) (downloader.Downloader, error) {
	if m.downloaderMgr == nil {
		return nil, fmt.Errorf("下载器管理器未初始化")
	}

	if torrent.DownloaderName != "" {
		dl, err := m.downloaderMgr.GetDownloader(torrent.DownloaderName)
		if err == nil {
			return dl, nil
		}
	}

	if torrent.DownloaderID != nil {
		var dlSetting models.DownloaderSetting
		if err := m.db.First(&dlSetting, *torrent.DownloaderID).Error; err == nil {
			return m.downloaderMgr.GetDownloader(dlSetting.Name)
		}
	}

	return m.downloaderMgr.GetDefaultDownloader()
}

func (m *FreeEndMonitor) checkTorrentCompletion(_ context.Context, dl downloader.Downloader, taskID string) (bool, float64, int64, error) {
	info, err := dl.GetTorrent(taskID)
	if err != nil {
		return false, 0, 0, fmt.Errorf("获取种子信息失败: %w", err)
	}

	progress := info.Progress * 100
	return isTorrentTrulyCompleted(info), progress, info.TotalSize, nil
}

// pauseAndConfirm 暂停种子并回读下载器确认：状态是暂停或停止才算成功（接口返回成功不够）。
// 种子已经不在下载器里也算：不会再下载。
func (m *FreeEndMonitor) pauseAndConfirm(ctx context.Context, dl downloader.Downloader, torrent models.TorrentInfo) error {
	if err := m.db.Model(&models.TorrentInfo{}).Where("id = ?", torrent.ID).Update("pause_requested_at", time.Now()).Error; err != nil {
		global.GetSlogger().Warnf("[FreeEndMonitor] 记录暂停请求时间失败 (种子:%s): %v", torrent.Title, err)
	}
	if err := dl.PauseTorrent(torrent.DownloaderTaskID); err != nil {
		return fmt.Errorf("暂停失败: %w", err)
	}
	wait := m.pauseConfirmWait
	if wait <= 0 {
		wait = defaultPauseConfirmWait
	}
	state := downloader.TorrentUnknown
	var readErr error
	for i := range pauseConfirmReads {
		if i > 0 {
			select {
			case <-ctx.Done():
				return fmt.Errorf("确认暂停被取消: %w", ctx.Err())
			case <-time.After(wait):
			}
		}
		info, err := dl.GetTorrent(torrent.DownloaderTaskID)
		if errors.Is(err, downloader.ErrTorrentNotFound) {
			return nil
		}
		if err != nil {
			readErr = err
			continue
		}
		state = info.State
		if state == downloader.TorrentPaused || state == downloader.TorrentStopped {
			return nil
		}
	}
	if readErr != nil && state == downloader.TorrentUnknown {
		return fmt.Errorf("暂停后读不到下载器里的状态: %w", readErr)
	}
	return fmt.Errorf("暂停接口返回成功，但下载器里的状态仍是 %s", state)
}

func (m *FreeEndMonitor) markCompleted(torrent models.TorrentInfo, totalSize int64) {
	now := time.Now()
	updates := map[string]any{
		"is_completed":    true,
		"completed_at":    now,
		"progress":        100.0,
		"torrent_size":    totalSize,
		"last_check_time": now,
	}
	res := m.progressUpdate(torrent.ID, true).Updates(updates)
	if res.Error != nil {
		global.GetSlogger().Errorf("更新种子完成状态失败 (种子:%s): %v", torrent.Title, res.Error)
		return
	}
	if res.RowsAffected > 0 {
		publishCompleted(torrent, "")
	}
}

// progressUpdate 是更新一个种子进度的语句。标记完成时只更新还没完成的记录：两个进度循环与免费到期处理
// 可能同时看到同一个种子下载完，只有真正把它改成完成的那一次发布完成事件。
func (m *FreeEndMonitor) progressUpdate(id uint, completing bool) *gorm.DB {
	q := m.db.Model(&models.TorrentInfo{}).Where("id = ?", id)
	if completing {
		q = q.Where("is_completed = ?", false)
	}
	return q
}

// publishCompleted 发布下载完成事件（整理入库订阅）。hash 为空时用记录里的。
func publishCompleted(t models.TorrentInfo, hash string) {
	if hash == "" && t.TorrentHash != nil {
		hash = *t.TorrentHash
	}
	payload := events.TorrentCompletedPayload{
		TorrentID: t.TorrentID, SiteName: t.SiteName, Title: t.Title,
		DownloaderName: t.DownloaderName, TaskID: t.DownloaderTaskID, InfoHash: strings.ToLower(hash),
	}
	if t.DownloaderID != nil {
		payload.DownloaderID = *t.DownloaderID
	}
	if err := events.PublishWithPayload(events.EvtTorrentCompleted, payload); err != nil {
		global.GetSlogger().Warnf("发布下载完成事件失败 (种子:%s): %v", t.Title, err)
	}
}

// markPaused 记下免费结束暂停了这个种子。protectedWhy 不为空时是推送时选了删除、但种子受保护而改成暂停的原因。
func (m *FreeEndMonitor) markPaused(torrent models.TorrentInfo, progress float64, totalSize int64, advanced bool, protectedWhy string) {
	now := time.Now()
	reason := freeEndedReasonPrefix + "，下载未完成"
	switch {
	case advanced && protectedWhy != "":
		reason = freeEndingReasonPrefix + "，已暂停（未完成；受保护，没有删除：" + protectedWhy + "）"
	case advanced:
		reason = freeEndingReasonPrefix + "，已暂停（未完成）"
	case protectedWhy != "":
		reason = freeEndedReasonPrefix + "，下载未完成（受保护，没有删除：" + protectedWhy + "）"
	}
	updates := map[string]any{
		"is_paused_by_system": true,
		"paused_at":           now,
		"pause_reason":        reason,
		"progress":            progress,
		"torrent_size":        totalSize,
		"last_check_time":     now,
		"retry_count":         0,
		"last_error":          "",
		"free_end_failures":   0,
		"free_end_alerted_at": nil,
	}
	if err := m.db.Model(&models.TorrentInfo{}).Where("id = ?", torrent.ID).Updates(updates).Error; err != nil {
		global.GetSlogger().Errorf("更新种子暂停状态失败 (种子:%s): %v", torrent.Title, err)
	}
}

// markRetry 记一次到期处理失败（读不到下载器、暂停没生效、删除失败）：用单独的失败计数（不占推送的重试次数），
// 按退避一直重试，不因次数放弃；连续失败 freeEndAlertAfter 次起向所有启用的通知通道告警一次。
func (m *FreeEndMonitor) markRetry(torrent models.TorrentInfo, errMsg string) {
	now := time.Now()
	failures := torrent.FreeEndFailures + 1
	updates := map[string]any{
		"free_end_failures": failures,
		"last_error":        errMsg,
		"last_check_time":   now,
	}
	if err := m.db.Model(&models.TorrentInfo{}).Where("id = ?", torrent.ID).Updates(updates).Error; err != nil {
		global.GetSlogger().Errorf("更新种子重试状态失败 (种子:%s): %v", torrent.Title, err)
	}
	if failures >= freeEndAlertAfter && torrent.FreeEndAlertedAt == nil {
		m.alertPauseFailing(torrent, failures, errMsg)
	}
	// 重试在 now+退避 触发，不受提前量影响；到时处理函数重读记录
	retry := torrent
	retry.FreeEndFailures = failures
	m.mu.Lock()
	at, scheduled := m.rescheduleLocked(retry, now.Add(freeEndBackoff(failures)))
	m.mu.Unlock()
	if !scheduled {
		// 监控已经停止：不再重试，下次启动时按记录重新预约
		global.GetSlogger().Warnf("[FreeEndMonitor] 种子 %s 到期处理失败（第 %d 次），监控已停止，没有安排重试: %s",
			torrent.Title, failures, errMsg)
		return
	}
	global.GetSlogger().Warnf("[FreeEndMonitor] 种子 %s 到期处理失败（第 %d 次），%v 后重试: %s",
		torrent.Title, failures, max(time.Until(at), 0).Round(time.Second), errMsg)
}

// alertPauseFailing 发一次「到期暂停一直没成功」的告警，同一个免费期只发一次。
func (m *FreeEndMonitor) alertPauseFailing(t models.TorrentInfo, failures int, errMsg string) {
	m.mu.Lock()
	n := m.notifier
	m.mu.Unlock()
	if !n.Enabled() {
		global.GetSlogger().Warnf("[FreeEndMonitor] 种子 %s 已连续 %d 次没能暂停，没有可用的通知服务，没有发出告警", t.Title, failures)
		return
	}
	end := "（免费已结束或已取消）"
	if t.FreeEndTime != nil {
		end = t.FreeEndTime.Local().Format("2006-01-02 15:04")
	}
	deadline := pauseDeadline(t, m.advanceDuration())
	safeErr := redact.Text(errMsg)
	text := fmt.Sprintf("「%s」（%s）的免费期在 %s 结束，已经连续 %d 次没能在下载器 %s 里暂停：%s。pt-tools 会继续重试；也请到下载器里手动暂停，避免产生计费下载量。",
		t.Title, t.SiteName, end, failures, t.DownloaderName, safeErr)
	subject := strconv.FormatUint(uint64(t.ID), 10)
	// 同一次计划暂停只告警一次（免费结束时间可能已被清空，按处理时刻算）
	key := strconv.FormatInt(deadline.Unix(), 10)
	inserted, err := n.Enqueue(m.ctx, MonitorNotifyEntry{
		Source: freeEndNotifySource, Subject: subject, Kind: "pause_failed", EventKey: key,
		Title: "免费结束暂停失败", Text: text,
		Event: notify.NewEvent(notify.EventFreeEndPauseFailed, time.Now(), map[string]any{
			"site": t.SiteName, "torrent_title": t.Title, "downloader": t.DownloaderName,
			"free_end": end, "failures": failures, "error": safeErr,
		}),
	})
	if err != nil {
		global.GetSlogger().Warnf("[FreeEndMonitor] 写入暂停失败告警失败，下次失败时再试 (种子:%s): %v", t.Title, err)
		return
	}
	if inserted == 0 && !n.Logged(m.ctx, freeEndNotifySource, subject, "pause_failed", key) {
		global.GetSlogger().Warnf("[FreeEndMonitor] 没有启用的通知通道，暂停失败告警没有发出 (种子:%s)", t.Title)
		return
	}
	if err := m.db.Model(&models.TorrentInfo{}).Where("id = ?", t.ID).Update("free_end_alerted_at", time.Now()).Error; err != nil {
		global.GetSlogger().Warnf("[FreeEndMonitor] 记录告警时间失败 (种子:%s): %v", t.Title, err)
	}
}

// reconcilePendingPushes 补上承诺到期暂停的推送加入下载器以后没写成的记账：按哈希在下载器里找回任务，
// 写上任务编号、登记监控，任务保持暂停（不自动开始）。下载器里一直没有的，过了 pendingPushExpire 清掉标记。
func (m *FreeEndMonitor) reconcilePendingPushes() {
	now := time.Now()
	var rows []models.TorrentInfo
	if err := m.db.Where("push_pending_at IS NOT NULL AND julianday(push_pending_at) <= julianday(?)", now.Add(-pendingPushGrace)).
		Order("push_pending_at ASC, id ASC").Limit(progressUpdateBatchSize).Find(&rows).Error; err != nil {
		global.GetSlogger().Errorf("[FreeEndMonitor] 查询待补记账的推送失败: %v", err)
		return
	}
	for _, row := range rows {
		if row.TorrentHash == nil || *row.TorrentHash == "" {
			m.clearPushPending(row)
			continue
		}
		dl, err := m.getDownloader(row)
		if err != nil {
			continue // 下载器暂时不可用：下一轮再对
		}
		info, err := dl.GetTorrent(*row.TorrentHash)
		switch {
		case err == nil:
			m.finishPendingPush(row, info)
		case errors.Is(err, downloader.ErrTorrentNotFound):
			if row.PushPendingAt.Before(now.Add(-pendingPushExpire)) {
				m.clearPushPending(row)
			}
		default:
			global.GetSlogger().Warnf("[FreeEndMonitor] 对账时读取下载器失败，下一轮再试 (种子:%s): %v", row.Title, err)
		}
	}
}

func (m *FreeEndMonitor) finishPendingPush(row models.TorrentInfo, info downloader.Torrent) {
	// 任务编号记 info hash（同推送记账）：Transmission 的任务编号是会话里的数字，按它查不到种子，进度巡检会当成已删除
	taskID := strings.ToLower(info.InfoHash)
	if taskID == "" {
		taskID = *row.TorrentHash
	}
	pushed := true
	cols := map[string]any{
		"is_pushed":          &pushed,
		"push_time":          time.Now(),
		"downloader_task_id": taskID,
		"push_pending_at":    nil,
		"last_error":         "加入下载器以后的记账由对账补上：任务保持暂停，需要时请手动开始",
	}
	// 任务的加入时间不早于推送标记所在的那一秒：是这一次推送加进去的（标记在确认下载器里没有以后才写），还没下完、
	// 不算系统暂停（见 internal.FreshAddColumns），用户手动开始以后免费结束的监控照常看它；到期处理的计划与告警按这一次
	// 重新算（同推送记账），以前那一份留下的免费结束时间不再用（见 internal.StaleFreeColumns）。
	// 更早加入的、下载器没给加入时间的按下载器里本来就有的算：它的计划暂停与告警都不动
	if row.PushPendingAt != nil && info.DateAdded > 0 && info.DateAdded >= row.PushPendingAt.Unix() {
		maps.Copy(cols, ptinternal.FreshAddColumns())
		cols["pause_planned_at"], cols["free_end_failures"], cols["free_end_alerted_at"] = nil, 0, nil
		if stale := ptinternal.StaleFreeColumns(row); stale != nil {
			maps.Copy(cols, stale)
			row.IsFree, row.FreeEndTime = false, nil
		}
	}
	if row.PauseOnFreeEnd && row.IsFree && row.FreeEndTime != nil {
		cols["pause_planned_at"] = dbTime(row.FreeEndTime.Add(-m.advanceDuration()))
	}
	res := m.db.Model(&models.TorrentInfo{}).Where("id = ? AND push_pending_at IS NOT NULL", row.ID).Updates(cols)
	if res.Error != nil || res.RowsAffected == 0 {
		return
	}
	var updated models.TorrentInfo
	if err := m.db.First(&updated, row.ID).Error; err == nil {
		m.ScheduleTorrent(updated)
	}
	global.GetSlogger().Infof("[FreeEndMonitor] 补上了种子 %s 的加入记账（任务 %s），已登记到期监控", row.Title, taskID)
}

func (m *FreeEndMonitor) clearPushPending(row models.TorrentInfo) {
	if err := m.db.Model(&models.TorrentInfo{}).Where("id = ? AND push_pending_at IS NOT NULL", row.ID).
		Update("push_pending_at", nil).Error; err != nil {
		global.GetSlogger().Warnf("[FreeEndMonitor] 清除推送标记失败 (种子:%s): %v", row.Title, err)
	}
}

func (m *FreeEndMonitor) markRemovedFromDownloader(torrent models.TorrentInfo) {
	now := time.Now()
	updates := map[string]any{
		"is_completed":       true,
		"completed_at":       now,
		"last_check_time":    now,
		"last_error":         "种子已从下载器中删除",
		"downloader_task_id": "",
	}
	if err := m.db.Model(&models.TorrentInfo{}).Where("id = ?", torrent.ID).Updates(updates).Error; err != nil {
		global.GetSlogger().Errorf("更新种子删除状态失败 (种子:%s): %v", torrent.Title, err)
	}
	m.CancelTorrent(torrent.ID)
}

func (m *FreeEndMonitor) markAutoDeleted(torrent models.TorrentInfo, progress float64, totalSize int64, advanced bool) {
	now := time.Now()
	reason := freeEndedReasonPrefix + "，自动删除（未完成）"
	if advanced {
		reason = freeEndingReasonPrefix + "，自动删除（未完成）"
	}
	updates := map[string]any{
		"is_paused_by_system": true,
		"paused_at":           now,
		"pause_reason":        reason,
		"progress":            progress,
		"torrent_size":        totalSize,
		"last_check_time":     now,
		"retry_count":         0,
		"last_error":          "",
		"downloader_task_id":  "",
	}
	if err := m.db.Model(&models.TorrentInfo{}).Where("id = ?", torrent.ID).Updates(updates).Error; err != nil {
		global.GetSlogger().Errorf("更新种子自动删除状态失败 (种子:%s): %v", torrent.Title, err)
	}
}

func (m *FreeEndMonitor) periodicArchive() {
	defer m.wg.Done()

	m.archiveOldTorrents()
	m.cleanTaskRecords()

	ticker := time.NewTicker(archiveCheckInterval)
	defer ticker.Stop()

	for {
		select {
		case <-m.ctx.Done():
			return
		case <-ticker.C:
			m.archiveOldTorrents()
			m.cleanTaskRecords()
		}
	}
}

// cleanTaskRecords 是任务记录的自动清理（任务列表与归档，规则见 internal/taskrecord）：没推送过的、种子已经不在任何启用的
// 下载器里的记录，最后一次变动早于全局设置的保留天数就删掉；保留天数为 0 时不清。删掉的记录还排着的免费结束计时一并取消。
func (m *FreeEndMonitor) cleanTaskRecords() {
	settings, err := core.NewConfigStore(&models.TorrentDB{DB: m.db}).TaskCleanupSettings()
	if err != nil {
		global.GetSlogger().Warnf("[任务记录清理] 读取保留天数失败，这次不清理: %v", err)
		return
	}
	if settings.RetentionDays <= 0 {
		return
	}
	var dls taskrecord.Downloaders
	if m.downloaderMgr != nil {
		dls = m.downloaderMgr
	}
	cleaner := taskrecord.New(taskrecord.Config{DB: m.db, Presence: taskrecord.DownloaderPresence(m.db, dls)})
	started := time.Now()
	rep, err := cleaner.Run(m.ctx, taskrecord.Options{
		OlderThan: time.Duration(settings.RetentionDays) * 24 * time.Hour,
		Archive:   true,
	})
	if rep != nil {
		for _, id := range rep.DeletedActiveIDs {
			m.CancelTorrent(id)
		}
	}
	if errors.Is(err, context.Canceled) {
		return // 停止时被打断：不当成一次结果
	}
	// 网页「清理记录」里写明上次自动清理的时间与条数
	taskrecord.SetLastAutoRun(taskrecord.AutoRunOf(started, settings.RetentionDays, rep, err))
	if err != nil {
		global.GetSlogger().Errorf("[任务记录清理] 自动清理失败: %v", err)
	}
}

func (m *FreeEndMonitor) archiveOldTorrents() {
	cutoff := time.Now().AddDate(0, 0, -archiveRetentionDays)

	var torrentsToArchive []models.TorrentInfo
	// 归档条件：
	// 1. 已完成下载的任务
	// 2. 被系统暂停的任务
	// 3. 被跳过且未下载的任务
	// 4. 已推送但无法追踪的任务（downloader_task_id 为空）
	// 以上都需要超过保留期。分享率保护暂停着的（暂停表里是 pausing、paused、resuming）不归档：那是没下完、恢复保护时
	// 要接着下的种子，归档以后免费结束监控与「暂停任务」页都看不到它了
	q := m.db.Where(
		"(is_completed = ? OR is_paused_by_system = ? OR (is_skipped = ? AND is_downloaded = ?) OR (is_pushed = ? AND downloader_task_id = '')) AND created_at < ?",
		true, true, true, false, true, cutoff,
	)
	if m.db.Migrator().HasTable(&models.RatioGuardPaused{}) {
		q = q.Where("NOT EXISTS (SELECT 1 FROM ratio_guard_paused AS p WHERE p.downloader_id = torrent_infos.downloader_id "+
			"AND p.info_hash = LOWER(torrent_infos.torrent_hash) AND p.state IN ?)",
			[]string{models.RatioGuardRowPausing, models.RatioGuardRowPaused, models.RatioGuardRowResuming})
	}
	err := q.Find(&torrentsToArchive).Error
	if err != nil {
		global.GetSlogger().Errorf("查询待归档种子失败: %v", err)
		return
	}

	if len(torrentsToArchive) == 0 {
		return
	}

	archived := 0
	for _, t := range torrentsToArchive {
		archive := models.TorrentInfoArchive{
			OriginalID:         t.ID,
			SiteName:           t.SiteName,
			TorrentID:          t.TorrentID,
			TorrentHash:        t.TorrentHash,
			IsFree:             t.IsFree,
			IsDownloaded:       t.IsDownloaded,
			IsPushed:           t.IsPushed,
			IsSkipped:          t.IsSkipped,
			FreeLevel:          t.FreeLevel,
			FreeEndTime:        t.FreeEndTime,
			PushTime:           t.PushTime,
			Title:              t.Title,
			Category:           t.Category,
			Tag:                t.Tag,
			OriginalCreatedAt:  t.CreatedAt,
			OriginalUpdatedAt:  t.UpdatedAt,
			IsExpired:          t.IsExpired,
			LastCheckTime:      t.LastCheckTime,
			RetryCount:         t.RetryCount,
			LastError:          t.LastError,
			DownloadSource:     t.DownloadSource,
			FilterRuleID:       t.FilterRuleID,
			DownloaderID:       t.DownloaderID,
			DownloaderName:     t.DownloaderName,
			CompletedAt:        t.CompletedAt,
			IsPausedBySystem:   t.IsPausedBySystem,
			PauseOnFreeEnd:     t.PauseOnFreeEnd,
			PausedAt:           t.PausedAt,
			PauseReason:        t.PauseReason,
			IsCompleted:        t.IsCompleted,
			Progress:           t.Progress,
			TorrentSize:        t.TorrentSize,
			HRSource:           t.HRSource,
			HasHR:              t.HasHR,
			HRUnverified:       t.HRUnverified,
			HRSeedTimeH:        t.HRSeedTimeH,
			DownloaderTaskID:   t.DownloaderTaskID,
			CheckCount:         t.CheckCount,
			IMDbID:             t.IMDbID,
			DoubanID:           t.DoubanID,
			MediaType:          t.MediaType,
			TMDBID:             t.TMDBID,
			MediaSeason:        t.MediaSeason,
			FreeValidity:       t.FreeValidity,
			FreeVerifiedAt:     t.FreeVerifiedAt,
			FreeStatusSource:   t.FreeStatusSource,
			FreeStatusError:    t.FreeStatusError,
			SourceRSSID:        t.SourceRSSID,
			RequireFree:        t.RequireFree,
			PausePlannedAt:     t.PausePlannedAt,
			PauseRequestedAt:   t.PauseRequestedAt,
			FreeEndFailures:    t.FreeEndFailures,
			FreeEndAlertedAt:   t.FreeEndAlertedAt,
			DetailID:           t.DetailID,
			PushPendingAt:      t.PushPendingAt,
			FreeEndedAt:        t.FreeEndedAt,
			PushedFilterRuleID: t.PushedFilterRuleID,
		}

		var moved bool
		err := m.db.Transaction(func(tx *gorm.DB) error {
			// 查询候选与归档不在同一事务。期间有人核实或补写了 H&R 时跳过，下一轮按新记录归档。
			del := tx.Where("torrent_hash IS ? AND COALESCE(has_hr, 0) = ? AND hr_unverified = ? AND COALESCE(hr_seed_time_h, 0) = ? AND hr_site = ? AND hr_marked IS ?",
				t.TorrentHash, t.HasHR, t.HRUnverified, t.HRSeedTimeH, t.HRSite, t.HRMarked).Delete(&t)
			if del.Error != nil || del.RowsAffected == 0 {
				return del.Error
			}
			moved = true
			return tx.Create(&archive).Error
		})
		if err != nil {
			global.GetSlogger().Errorf("归档种子失败 (ID:%d, %s): %v", t.ID, t.Title, err)
			continue
		}
		if moved {
			archived++
		}
	}

	if archived > 0 {
		global.GetSlogger().Infof("已归档 %d 个超过 %d 天的种子记录", archived, archiveRetentionDays)
	}
}

func (m *FreeEndMonitor) periodicAllTasksProgressUpdate() {
	defer m.wg.Done()

	m.updateAllPushedTasksProgress()

	ticker := time.NewTicker(allTasksProgressInterval)
	defer ticker.Stop()

	for {
		select {
		case <-m.ctx.Done():
			return
		case <-ticker.C:
			m.updateAllPushedTasksProgress()
		}
	}
}

func (m *FreeEndMonitor) updateAllPushedTasksProgress() {
	var torrents []models.TorrentInfo
	pushed := true
	// 按上次检查时间轮转：每批处理最久没更新的，任务多于一批时后面的也能轮到。
	err := m.db.Where(
		"is_pushed = ? AND is_completed = ? AND is_paused_by_system = ? AND downloader_task_id != ''",
		&pushed, false, false,
	).Order("last_check_time ASC, id ASC").Limit(progressUpdateBatchSize).Find(&torrents).Error
	if err != nil {
		global.GetSlogger().Errorf("查询待更新进度的任务失败: %v", err)
		return
	}

	if len(torrents) == 0 {
		global.GetSlogger().Debugf("没有待更新进度的已推送任务")
		return
	}

	global.GetSlogger().Infof("开始更新 %d 个已推送任务的下载进度", len(torrents))

	// 缓存的是 DownloaderManager 持有的共享实例，用完不能 Close。
	downloaderCache := make(map[string]downloader.Downloader)

	updated := 0
	skipped := 0
	for _, t := range torrents {
		if t.DownloaderName == "" {
			global.GetSlogger().Warnf("任务缺少下载器名称 (ID:%d, Title:%s, TaskID:%s)", t.ID, t.Title, t.DownloaderTaskID)
			m.touchCheckTime(t.ID)
			skipped++
			continue
		}

		dl, ok := downloaderCache[t.DownloaderName]
		if !ok {
			var err error
			dl, err = m.getDownloader(t)
			if err != nil {
				global.GetSlogger().Warnf("获取下载器失败 (ID:%d, Title:%s, Downloader:%s): %v", t.ID, t.Title, t.DownloaderName, err)
				m.touchCheckTime(t.ID)
				skipped++
				continue
			}
			downloaderCache[t.DownloaderName] = dl
		}

		info, err := dl.GetTorrent(t.DownloaderTaskID)
		if err != nil {
			if errors.Is(err, downloader.ErrTorrentNotFound) {
				// 种子已从下载器中删除，更新数据库状态
				global.GetSlogger().Warnf("种子已从下载器删除，标记任务状态 (ID:%d, Title:%s, TaskID:%s)", t.ID, t.Title, t.DownloaderTaskID)
				m.markRemovedFromDownloader(t)
				updated++
				continue
			}
			global.GetSlogger().Warnf("获取种子信息失败 (ID:%d, Title:%s, TaskID:%s): %v", t.ID, t.Title, t.DownloaderTaskID, err)
			m.touchCheckTime(t.ID)
			skipped++
			continue
		}

		progress := info.Progress * 100
		updates := map[string]any{
			"progress":        progress,
			"torrent_size":    info.TotalSize,
			"last_check_time": time.Now(),
			"check_count":     gorm.Expr("check_count + 1"),
		}

		completed := isTorrentTrulyCompleted(info)
		if completed {
			updates["is_completed"] = true
			updates["completed_at"] = time.Now()
			global.GetSlogger().Infof("任务已完成下载 (ID:%d, Title:%s, state=%s)", t.ID, t.Title, info.State)
		}

		res := m.progressUpdate(t.ID, completed).Updates(updates)
		if res.Error != nil {
			global.GetSlogger().Errorf("更新任务进度失败 (ID:%d): %v", t.ID, res.Error)
			continue
		}
		if completed && res.RowsAffected > 0 {
			publishCompleted(t, info.InfoHash)
		}
		updated++
	}

	global.GetSlogger().Infof("已推送任务进度更新完成: 更新=%d, 跳过=%d, 总计=%d", updated, skipped, len(torrents))
}
