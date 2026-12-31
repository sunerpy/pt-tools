// Package taskrecord 清理任务记录：任务列表的 torrent_infos 与归档的 torrent_info_archives。
//
// 能删的只有两种：没推送过的记录，和已推送、种子已经不在任何启用的下载器里的记录。种子还在下载器里时记录要留着——
// 免费结束暂停、自动删种的管理范围与 H&R 保护、追剧、整理入库都靠它认出种子是 pt-tools 推的；
// 有下载器读不出、推到的下载器停用了、推送还在记账（push_pending_at）、推送前辅种还要用暂存的种子文件时也留着。
//
// 删除带着读到时的样子做条件（又推送了、刚检查过的不删），任务列表的记录先拿同一个种子的推送放置锁
// （internal.LockTorrentPlacement），等正在进行的推送记完账再删。只删 pt-tools 里的记录，不碰下载器里的种子与文件。
package taskrecord

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"

	"go.uber.org/zap"
	"gorm.io/gorm"

	"github.com/sunerpy/pt-tools/global"
	ptinternal "github.com/sunerpy/pt-tools/internal"
	"github.com/sunerpy/pt-tools/internal/redact"
	"github.com/sunerpy/pt-tools/models"
)

// batchSize 是一次读多少条记录。
const batchSize = 500

// Reason 是一条记录留着、没删的原因。
type Reason string

const (
	// ReasonInDownloader 是种子还在下载器里。
	ReasonInDownloader Reason = "in_downloader"
	// ReasonUnverified 是有启用的下载器读不出种子列表（或下载器管理器还没初始化），没法确认种子已经删了。
	ReasonUnverified Reason = "unverified"
	// ReasonDownloaderDisabled 是推到的下载器停用了，没法确认种子已经删了。
	ReasonDownloaderDisabled Reason = "downloader_disabled"
	// ReasonPushPending 是推送还在记账：加入下载器以后记账没写成，免费结束监控对完账以前要留着。
	ReasonPushPending Reason = "push_pending"
	// ReasonReseedHold 是推送前辅种还在等结果，暂存的种子文件要用这条记录。
	ReasonReseedHold Reason = "reseed_hold"
	// ReasonChanged 是读到以后记录又变了（又推送了、刚检查过），这次没删。
	ReasonChanged Reason = "changed"
)

var reasonTexts = map[Reason]string{
	ReasonInDownloader:       "种子还在下载器里，免费结束暂停、自动删种和 H&R 保护要靠这条记录认出它",
	ReasonUnverified:         "有下载器读不出种子列表，没法确认种子已经删了",
	ReasonDownloaderDisabled: "推到的下载器停用了，没法确认种子已经删了",
	ReasonPushPending:        "推送还在记账，免费结束监控对完账以前要留着",
	ReasonReseedHold:         "推送前辅种还在等结果，暂存的种子文件要用这条记录",
	ReasonChanged:            "记录刚有变动（又推送了或刚检查过），这次没删",
}

// Text 是原因的说明。
func (r Reason) Text() string {
	if t, ok := reasonTexts[r]; ok {
		return t
	}
	return string(r)
}

// Reasons 是全部原因，按说明的顺序。
func Reasons() []Reason {
	return []Reason{ReasonInDownloader, ReasonUnverified, ReasonDownloaderDisabled, ReasonPushPending, ReasonReseedHold, ReasonChanged}
}

// Options 是一次清理的范围，三种取一种：IDs（任务列表里勾选的记录）、AllUnpushed（任务列表里全部没推送过的记录，
// 旧接口不带编号时的语义）、OlderThan（最后一次变动早于这么久的记录，自动清理与「立即清理」）。
type Options struct {
	IDs         []uint
	AllUnpushed bool
	OlderThan   time.Duration
	// Archive 为真时归档表也按 OlderThan 清，只用于按时间清理。
	Archive bool
	// DryRun 只数不删。
	DryRun bool
}

// MinOlderThan 是按时间清理至少保留多久。
const MinOlderThan = 24 * time.Hour

// ErrInvalidOptions 表示清理范围不对。
var ErrInvalidOptions = errors.New("清理范围不对")

func (o Options) validate() error {
	modes := 0
	if len(o.IDs) > 0 {
		modes++
	}
	if o.AllUnpushed {
		modes++
	}
	if o.OlderThan > 0 {
		modes++
	}
	switch {
	case modes != 1:
		return fmt.Errorf("%w：勾选的记录、全部没推送过的记录、按时间三种要选且只选一种", ErrInvalidOptions)
	case o.OlderThan > 0 && o.OlderThan < MinOlderThan:
		return fmt.Errorf("%w：至少保留 1 天", ErrInvalidOptions)
	case o.Archive && o.OlderThan <= 0:
		return fmt.Errorf("%w：归档只能按时间清理", ErrInvalidOptions)
	}
	return nil
}

// Counts 是一张表里删掉（预览时是能删）的记录数。
type Counts struct {
	// Unpushed 是没推送过的记录
	Unpushed int `json:"unpushed"`
	// Gone 是已推送、种子已经不在下载器里的记录
	Gone int `json:"gone"`
}

// Total 是合计。
func (c Counts) Total() int { return c.Unpushed + c.Gone }

// Item 是勾选删除时一条记录的结果。Deleted 为假时 Reason 是留着的原因。
type Item struct {
	ID      uint   `json:"id"`
	Title   string `json:"title"`
	Deleted bool   `json:"deleted"`
	Reason  Reason `json:"reason,omitempty"`
}

// Report 是一次清理的结果。预览（DryRun）时 Active、Archive 是能删的条数。
type Report struct {
	DryRun  bool   `json:"dry_run"`
	Active  Counts `json:"active"`
	Archive Counts `json:"archive"`
	// Kept 是留着的记录数，按原因
	Kept map[Reason]int `json:"kept"`
	// DownloaderErrors 是读不出种子列表的下载器：有它们时已推送的记录都留着
	DownloaderErrors []DownloaderError `json:"downloader_errors"`
	// ActiveRecent、ArchiveRecent 是按时间清理时最后一次变动还在期限以内、这次不在范围里的记录数（归档只在也清归档时数）
	ActiveRecent  int `json:"active_recent"`
	ArchiveRecent int `json:"archive_recent"`
	// Items 是勾选删除（IDs）时每一条的结果，按编号排
	Items []Item `json:"items,omitempty"`
	// DeletedActiveIDs 是删掉的任务列表记录，调用方用它取消免费结束监控里还排着的计时
	DeletedActiveIDs []uint `json:"-"`
}

// Deleted 是删掉（预览时是能删）的合计。
func (r *Report) Deleted() int { return r.Active.Total() + r.Archive.Total() }

// KeptTotal 是留着的合计。
func (r *Report) KeptTotal() int {
	n := 0
	for _, v := range r.Kept {
		n += v
	}
	return n
}

// KeptCount 是留着的记录按原因的合计，Text 是原因的说明。
type KeptCount struct {
	Reason Reason `json:"reason"`
	Text   string `json:"text"`
	Count  int    `json:"count"`
}

// KeptList 是留着的条数按原因排好（顺序同 Reasons）；没有留着的时是空切片。
func (r *Report) KeptList() []KeptCount {
	out := []KeptCount{}
	for _, why := range Reasons() {
		if n := r.Kept[why]; n > 0 {
			out = append(out, KeptCount{Reason: why, Text: why.Text(), Count: n})
		}
	}
	return out
}

// Config 是 Cleaner 的依赖。
type Config struct {
	DB *gorm.DB
	// Presence 读此刻下载器里有哪些种子；为 nil 时已推送的记录都按「没法确认」留着
	Presence PresenceFunc
	// Now 默认 time.Now
	Now func() time.Time
	// Lock 默认 internal.LockTorrentPlacement
	Lock func(site, hash, torrentID string) (unlock func())
	// Held 报告没推送过的记录还被推送前辅种用着（暂存的种子文件要留着）；默认 internal.StagedReseedHold
	Held func(rec *models.TorrentInfo, retainHours int) bool
	// Logger 默认全局日志
	Logger *zap.SugaredLogger
}

// Cleaner 清理任务记录。
type Cleaner struct {
	cfg Config
}

// New 建一个 Cleaner。
func New(cfg Config) *Cleaner {
	if cfg.Now == nil {
		cfg.Now = time.Now
	}
	if cfg.Lock == nil {
		cfg.Lock = ptinternal.LockTorrentPlacement
	}
	if cfg.Held == nil {
		cfg.Held = func(rec *models.TorrentInfo, retainHours int) bool {
			hash := ""
			if rec.TorrentHash != nil {
				hash = *rec.TorrentHash
			}
			return ptinternal.StagedReseedHold(rec, hash, retainHours)
		}
	}
	return &Cleaner{cfg: cfg}
}

// runMu 让同一时刻只有一次真删的清理（自动清理与网页上的清理），预览不拿。
var runMu sync.Mutex

// Run 按 opts 清理（或预览）。出错时返回到出错为止的结果。
func (c *Cleaner) Run(ctx context.Context, opts Options) (*Report, error) {
	if c == nil || c.cfg.DB == nil {
		return nil, errors.New("数据库没有初始化")
	}
	if err := opts.validate(); err != nil {
		return nil, err
	}
	if !opts.DryRun {
		runMu.Lock()
		defer runMu.Unlock()
	}
	s := &run{
		c: c, ctx: ctx, opts: opts,
		rep: &Report{DryRun: opts.DryRun, Kept: map[Reason]int{}, DownloaderErrors: []DownloaderError{}},
	}
	if opts.OlderThan > 0 {
		s.cutoff = c.cfg.Now().Add(-opts.OlderThan)
	}
	s.retainHours = c.retainHours(ctx)
	if err := s.activeTable(); err != nil {
		return s.rep, err
	}
	if opts.Archive {
		if err := s.archiveTable(); err != nil {
			return s.rep, err
		}
	}
	if opts.OlderThan > 0 {
		if err := s.countRecent(); err != nil {
			return s.rep, err
		}
	}
	if !opts.DryRun {
		c.logReport(opts, s.rep)
	}
	return s.rep, nil
}

// retainHours 是全局设置的暂存种子保留时长（推送前辅种等原种子的时长按它算），没设置时 24 小时，与暂存清理一致。
func (c *Cleaner) retainHours(ctx context.Context) int {
	var gs models.SettingsGlobal
	if err := c.cfg.DB.WithContext(ctx).Select("retain_hours").Limit(1).Find(&gs).Error; err != nil || gs.RetainHours <= 0 {
		return 24
	}
	return gs.RetainHours
}

func (c *Cleaner) logger() *zap.SugaredLogger {
	if c.cfg.Logger != nil {
		return c.cfg.Logger
	}
	if l := global.GetSloggerSafe(); l != nil {
		return l
	}
	return zap.NewNop().Sugar()
}

func (c *Cleaner) logReport(opts Options, r *Report) {
	lg := c.logger()
	for _, e := range r.DownloaderErrors {
		lg.Warnf("[任务记录清理] 下载器 %s 读不出种子列表，已推送的记录这次都留着: %s", cmpName(e.Name), e.Error)
	}
	if r.Deleted() == 0 && r.KeptTotal() == 0 {
		return
	}
	scope := "勾选的记录"
	switch {
	case opts.AllUnpushed:
		scope = "全部没推送过的记录"
	case opts.OlderThan > 0:
		scope = fmt.Sprintf("最后一次变动在 %d 天以前的记录", int(opts.OlderThan/(24*time.Hour)))
	}
	kept := ""
	if r.KeptTotal() > 0 {
		parts := make([]string, 0, len(r.Kept))
		for _, why := range Reasons() {
			if n := r.Kept[why]; n > 0 {
				parts = append(parts, fmt.Sprintf("%s %d", why, n))
			}
		}
		kept = fmt.Sprintf("；留着 %d 条（%s）", r.KeptTotal(), strings.Join(parts, "、"))
	}
	lg.Infof("[任务记录清理] %s：删掉任务列表 %d 条（没推送过 %d、种子已删 %d），归档 %d 条（没推送过 %d、种子已删 %d）%s",
		scope, r.Active.Total(), r.Active.Unpushed, r.Active.Gone, r.Archive.Total(), r.Archive.Unpushed, r.Archive.Gone, kept)
}

func cmpName(name string) string {
	if name == "" {
		return "（未知）"
	}
	return name
}

// 最后一次变动：入库、更新、检查、推送、下完、暂停里最晚的那个（按时刻比，库里的时间带着各自的时区）。
const (
	activeActivity = "MAX(COALESCE(julianday(created_at), 0), COALESCE(julianday(updated_at), 0), COALESCE(julianday(last_check_time), 0)," +
		" COALESCE(julianday(push_time), 0), COALESCE(julianday(completed_at), 0), COALESCE(julianday(paused_at), 0))"
	archiveActivity = "MAX(COALESCE(julianday(original_created_at), 0), COALESCE(julianday(original_updated_at), 0)," +
		" COALESCE(julianday(last_check_time), 0), COALESCE(julianday(push_time), 0), COALESCE(julianday(completed_at), 0)," +
		" COALESCE(julianday(paused_at), 0))"
	recordColumns = "id, site_name, torrent_id, detail_id, torrent_hash, title, is_pushed, is_downloaded, push_pending_at," +
		" downloader_id, downloader_name, downloader_task_id"
	activeColumns = recordColumns + ", updated_at, last_check_time, push_time"
)

// record 是判断与删除要用的列（两张表同名）。UpdatedAt、LastCheckTime、PushTime 只读任务列表的：删除时核对没变。
type record struct {
	ID               uint
	SiteName         string
	TorrentID        string
	DetailID         string
	TorrentHash      *string
	Title            string
	IsPushed         *bool
	IsDownloaded     bool
	PushPendingAt    *time.Time
	DownloaderID     *uint
	DownloaderName   string
	DownloaderTaskID string
	UpdatedAt        *time.Time
	LastCheckTime    *time.Time
	PushTime         *time.Time
}

func (r record) pushed() bool { return r.IsPushed != nil && *r.IsPushed }

func (r record) hash() string {
	if r.TorrentHash == nil {
		return ""
	}
	return strings.ToLower(strings.TrimSpace(*r.TorrentHash))
}

type run struct {
	c           *Cleaner
	ctx         context.Context
	opts        Options
	rep         *Report
	cutoff      time.Time
	retainHours int

	presenceLoaded bool
	presence       *Presence
}

// verified 读一次 Presence，报告能不能据它判断已推送的记录（每台启用的下载器都读出来了）。
func (s *run) verified() bool {
	if !s.presenceLoaded {
		s.presenceLoaded = true
		switch p, err := s.loadPresence(); {
		case err != nil:
			s.rep.DownloaderErrors = append(s.rep.DownloaderErrors, DownloaderError{Error: redact.Secrets(err.Error())})
		default:
			s.presence = p
			s.rep.DownloaderErrors = append(s.rep.DownloaderErrors, p.Errors()...)
		}
	}
	return s.presence != nil && len(s.rep.DownloaderErrors) == 0
}

func (s *run) loadPresence() (*Presence, error) {
	if s.c.cfg.Presence == nil {
		return nil, errors.New("下载器管理器还没初始化")
	}
	p, err := s.c.cfg.Presence(s.ctx)
	if err != nil {
		return nil, err
	}
	if p == nil {
		return nil, errors.New("没读到下载器里的种子")
	}
	return p, nil
}

// decide 判断一条记录能不能删；能删时 gone 说明是已推送、种子已经不在下载器里的，不能删时 why 是原因。
func (s *run) decide(r record) (ok, gone bool, why Reason) {
	if r.PushPendingAt != nil {
		return false, false, ReasonPushPending
	}
	if !r.pushed() {
		// 下载过才有暂存的种子文件；归档里没推送过的是跳过、没下载的，不会走到这里
		if r.IsDownloaded {
			rec := &models.TorrentInfo{SiteName: r.SiteName, TorrentID: r.TorrentID, DetailID: r.DetailID, TorrentHash: r.TorrentHash, IsPushed: r.IsPushed}
			if s.c.cfg.Held(rec, s.retainHours) {
				return false, false, ReasonReseedHold
			}
		}
		return true, false, ""
	}
	if !s.verified() {
		return false, false, ReasonUnverified
	}
	if s.presence.disabled(r.DownloaderID, r.DownloaderName) {
		return false, false, ReasonDownloaderDisabled
	}
	if s.presence.has(r.hash(), r.DownloaderTaskID) {
		return false, false, ReasonInDownloader
	}
	return true, true, ""
}

func (s *run) count(c *Counts, r record, ok, gone bool, why Reason) {
	switch {
	case !ok:
		s.rep.Kept[why]++
	case gone:
		c.Gone++
	default:
		c.Unpushed++
	}
	if len(s.opts.IDs) > 0 {
		s.rep.Items = append(s.rep.Items, Item{ID: r.ID, Title: r.Title, Deleted: ok, Reason: why})
	}
}

// pushedCond 是删除时核对的推送状态：读到时推送过的只删还是推送过的，没推送过的只删还没推送的。
func pushedCond(q *gorm.DB, pushed bool) *gorm.DB {
	if pushed {
		return q.Where("is_pushed = ?", true)
	}
	return q.Where("(is_pushed IS NULL OR is_pushed = ?)", false)
}

func (s *run) activeTable() error {
	ids := slices.Clone(s.opts.IDs)
	slices.Sort(ids)
	ids = slices.Compact(ids)
	var lastID uint
	for {
		if err := s.ctx.Err(); err != nil {
			return err
		}
		q := s.c.cfg.DB.WithContext(s.ctx).Model(&models.TorrentInfo{}).Select(activeColumns).Order("id")
		switch {
		case len(s.opts.IDs) > 0:
			if len(ids) == 0 {
				return nil
			}
			n := min(batchSize, len(ids))
			q = q.Where("id IN ?", ids[:n])
			ids = ids[n:]
		case s.opts.AllUnpushed:
			q = q.Where("id > ? AND (is_pushed IS NULL OR is_pushed = ?)", lastID, false).Limit(batchSize)
		default:
			q = q.Where("id > ? AND "+activeActivity+" < julianday(?)", lastID, s.cutoff).Limit(batchSize)
		}
		var rows []record
		if err := q.Find(&rows).Error; err != nil {
			return fmt.Errorf("读取任务记录失败: %w", err)
		}
		for _, r := range rows {
			if err := s.activeRecord(r); err != nil {
				return err
			}
		}
		if len(s.opts.IDs) > 0 {
			continue
		}
		if len(rows) < batchSize {
			return nil
		}
		lastID = rows[len(rows)-1].ID
	}
}

func (s *run) activeRecord(r record) error {
	ok, gone, why := s.decide(r)
	if ok && !s.opts.DryRun {
		deleted, err := s.deleteActive(r)
		if err != nil {
			return err
		}
		if !deleted {
			ok, gone, why = false, false, ReasonChanged
		} else {
			s.rep.DeletedActiveIDs = append(s.rep.DeletedActiveIDs, r.ID)
		}
	}
	s.count(&s.rep.Active, r, ok, gone, why)
	return nil
}

// deleteActive 拿着推送放置锁、按读到时的样子有条件地删一条任务记录：又推送了、刚写过推送标记、刚检查过（时间变了）的不删。
func (s *run) deleteActive(r record) (bool, error) {
	unlock := s.c.cfg.Lock(r.SiteName, r.hash(), r.TorrentID)
	defer unlock()
	q := pushedCond(s.c.cfg.DB.WithContext(s.ctx).Where("id = ? AND push_pending_at IS NULL", r.ID), r.pushed()).
		Where("julianday(updated_at) IS julianday(?) AND julianday(last_check_time) IS julianday(?) AND julianday(push_time) IS julianday(?)",
			r.UpdatedAt, r.LastCheckTime, r.PushTime)
	res := q.Delete(&models.TorrentInfo{})
	if res.Error != nil {
		return false, fmt.Errorf("删除任务记录 %d 失败: %w", r.ID, res.Error)
	}
	return res.RowsAffected == 1, nil
}

// countRecent 数最后一次变动还在期限以内的记录：这次不在范围里，预览与结果里写明，免得以为只有这么几条能清。
func (s *run) countRecent() error {
	var n int64
	if err := s.c.cfg.DB.WithContext(s.ctx).Model(&models.TorrentInfo{}).
		Where(activeActivity+" >= julianday(?)", s.cutoff).Count(&n).Error; err != nil {
		return fmt.Errorf("统计任务记录失败: %w", err)
	}
	s.rep.ActiveRecent = int(n)
	if !s.opts.Archive {
		return nil
	}
	n = 0
	if err := s.c.cfg.DB.WithContext(s.ctx).Model(&models.TorrentInfoArchive{}).
		Where(archiveActivity+" >= julianday(?)", s.cutoff).Count(&n).Error; err != nil {
		return fmt.Errorf("统计归档记录失败: %w", err)
	}
	s.rep.ArchiveRecent = int(n)
	return nil
}

func (s *run) archiveTable() error {
	var lastID uint
	for {
		if err := s.ctx.Err(); err != nil {
			return err
		}
		var rows []record
		if err := s.c.cfg.DB.WithContext(s.ctx).Model(&models.TorrentInfoArchive{}).Select(recordColumns).
			Where("id > ? AND "+archiveActivity+" < julianday(?)", lastID, s.cutoff).Order("id").Limit(batchSize).
			Find(&rows).Error; err != nil {
			return fmt.Errorf("读取归档记录失败: %w", err)
		}
		for _, r := range rows {
			ok, gone, why := s.decide(r)
			if ok && !s.opts.DryRun {
				// 归档的记录建好以后不再改；同一个种子又推送时活动表里另建一条，这里不用等推送
				res := pushedCond(s.c.cfg.DB.WithContext(s.ctx).Where("id = ? AND push_pending_at IS NULL", r.ID), r.pushed()).
					Delete(&models.TorrentInfoArchive{})
				if res.Error != nil {
					return fmt.Errorf("删除归档记录 %d 失败: %w", r.ID, res.Error)
				}
				if res.RowsAffected != 1 {
					ok, gone, why = false, false, ReasonChanged
				}
			}
			s.count(&s.rep.Archive, r, ok, gone, why)
		}
		if len(rows) < batchSize {
			return nil
		}
		lastID = rows[len(rows)-1].ID
	}
}
