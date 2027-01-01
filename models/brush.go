package models

import (
	"database/sql/driver"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"github.com/sunerpy/pt-tools/internal/schedule"
)

// 刷流种子的状态。active 之外都是终态。
const (
	BrushTorrentActive  = "active"
	BrushTorrentRemoved = "removed"
	// BrushTorrentGone 表示种子已经不在下载器里了（被人手动删掉，或被低空间紧急清理删掉），不是刷流删的。
	BrushTorrentGone = "gone"
)

// BrushTagAll 是所有刷流种子都带的标签，方便在下载器里认出刷流种子。归属不按它认：自动删种、做种竞争度按刷流记录
// （BrushRepository.ActiveHashesOn）认刷流任务正在管的种子，交还以后的种子即使还带着它，也按自动删种的规则处理。
const BrushTagAll = "pt-tools-brush"

// BrushTaskTag 是某个刷流任务专属的标签，删种只处理带这个标签、且有 BrushTorrent 记录的种子。
func BrushTaskTag(taskID uint) string {
	return fmt.Sprintf("pt-brush-%d", taskID)
}

// BrushTask 是一个刷流任务：从一个站点的免费列表里按入场条件挑种子推给一个下载器，再按删种规则删掉。
// 默认关闭。时长、体积的 0 一律表示「不限」。
// 列的默认值一律是零值：GORM 新建时会把零值换成 default，非零的默认值会让关掉的开关（如删种不删文件）存成打开；
// 新任务的默认取值在前端表单里。
type BrushTask struct {
	ID           uint   `gorm:"primaryKey" json:"id"`
	Name         string `gorm:"size:64;not null;uniqueIndex" json:"name"`
	Enabled      bool   `gorm:"not null;default:false" json:"enabled"`
	SiteName     string `gorm:"size:64;not null;index" json:"site_name"`
	DownloaderID uint   `gorm:"not null" json:"downloader_id"`
	SavePath     string `gorm:"size:512;default:''" json:"save_path"`
	// PathSpace 让 qB 按保存目录核实空间并直接下载到该目录。关闭时沿用默认盘和下载器的临时目录设置。
	PathSpace bool   `gorm:"not null;default:false" json:"path_space"`
	Category  string `gorm:"size:128;default:''" json:"category"`
	// Tags 是用户额外加的标签（逗号分隔）；站点名、pt-tools-brush 和任务标签总会带上。
	Tags        string `gorm:"size:256;default:''" json:"tags"`
	IntervalMin int    `gorm:"not null;default:0" json:"interval_min"`
	// Section 是读哪个分区的种子列表，只对 M-Team：normal 综合区、adult 成人区、all 两个都读；空值等于 normal。
	// 别的站点保存为空。
	Section string `gorm:"size:16;default:''" json:"section"`
	// RunWindows 是运行时段（#932）：按服务器时区，空表示全天都能加种。只管加种：采样、删种不看它，
	// 调度器也从不改 Enabled。RunWindowMode 是 inside（时段内加种，空值同）或 outside（时段内不加种）。
	RunWindows    BrushRunWindows `gorm:"type:text;default:''" json:"run_windows"`
	RunWindowMode string          `gorm:"size:16;default:''" json:"run_window_mode"`
	// PauseDates 是停刷日期（#932 P1）：这几天整天不加种（含首尾两天，按服务器时区），优先于运行时段。
	PauseDates BrushPauseDates `gorm:"type:text;default:''" json:"pause_dates"`
	// OffHoursIncomplete 是不加种的时段（运行时段与停刷日期）里没下完的种子怎么办：空是继续下载，
	// remove 是删除（H&R 没做满的、带保留或保护标签的不删），pause 是暂停、可以加种时恢复（#932 P3）。
	// 只在任务开着、时段设置读得出来时才删或暂停；任务关着或改成继续下载时，刷流暂停过的种子会恢复，
	// 不加种的时段里改成删除时按删除处理（删不了的恢复）。
	OffHoursIncomplete string `gorm:"size:16;default:''" json:"off_hours_incomplete"`

	// 入场条件
	// Discounts 是允许的优惠类型（逗号分隔的 DiscountLevel，如 FREE,2XFREE）；为空时只收免费（FREE、2XFREE）。
	Discounts        string  `gorm:"size:128;default:''" json:"discounts"`
	MinFreeRemainMin int     `gorm:"not null;default:0" json:"min_free_remain_min"`
	MinSizeGB        float64 `gorm:"not null;default:0" json:"min_size_gb"`
	MaxSizeGB        float64 `gorm:"not null;default:0" json:"max_size_gb"`
	MaxSeeders       int     `gorm:"not null;default:0" json:"max_seeders"`
	MinLeechers      int     `gorm:"not null;default:0" json:"min_leechers"`
	MaxPublishAgeMin int     `gorm:"not null;default:0" json:"max_publish_age_min"`
	ExcludeHR        bool    `gorm:"not null;default:false" json:"exclude_hr"`
	// IncludeKeywords / ExcludeKeywords 按行或逗号分隔，大小写不敏感地匹配标题与副标题。
	IncludeKeywords string `gorm:"size:1024;default:''" json:"include_keywords"`
	ExcludeKeywords string `gorm:"size:1024;default:''" json:"exclude_keywords"`

	// 限额
	MaxDownloading     int     `gorm:"not null;default:0" json:"max_downloading"`
	MaxTotalSizeGB     float64 `gorm:"not null;default:0" json:"max_total_size_gb"`
	MaxDailyDownloadGB float64 `gorm:"not null;default:0" json:"max_daily_download_gb"`

	// 删种规则（任一条满足即删）
	RemoveSeedTimeH float64 `gorm:"not null;default:0" json:"remove_seed_time_h"`
	RemoveRatio     float64 `gorm:"not null;default:0" json:"remove_ratio"`
	// RemoveLowSpeedKBs 与 RemoveLowSpeedWindowMin 一起用：已完成的种子最近 N 分钟的平均上传速度低于阈值时删。
	RemoveLowSpeedKBs           float64 `gorm:"not null;default:0" json:"remove_low_speed_kbs"`
	RemoveLowSpeedWindowMin     int     `gorm:"not null;default:0" json:"remove_low_speed_window_min"`
	RemoveInactiveH             float64 `gorm:"not null;default:0" json:"remove_inactive_h"`
	RemoveFreeExpiredIncomplete bool    `gorm:"not null;default:false" json:"remove_free_expired_incomplete"`
	RemoveWithData              bool    `gorm:"not null;default:false" json:"remove_with_data"`
	// 择优刷流（默认关）：任务总体积到上限、又有新种子因为它进不来时，删掉上传效率最低的已下完种子换进新种子，一轮最多
	// BrushSmartMaxPerRound 个。只换做种满 SmartMinKeepH 小时、H&R 已做满、最近 24 小时上传效率（每 GB 体积每小时上传多少 MB）
	// 低于 SmartMaxMBPerGBH、采样完整的；保留与保护标签、有进行中辅种任务的照旧不删。要先设任务总体积上限
	SmartReplace     bool    `gorm:"not null;default:false" json:"smart_replace"`
	SmartMinKeepH    float64 `gorm:"not null;default:0" json:"smart_min_keep_h"`
	SmartMaxMBPerGBH float64 `gorm:"not null;default:0" json:"smart_max_mb_per_gb_h"`
	// LowYieldRules 是低收益规则组（#934）：组内的条件都满足才删，组与组之间、组与上面的单条规则之间任一满足即删。
	// 默认为空（不按组删），最多 MaxBrushLowYieldRules 组；库里存成 JSON 文本，见 BrushLowYieldRules。
	LowYieldRules BrushLowYieldRules `gorm:"type:text;default:''" json:"low_yield_rules"`

	LastRunAt  *time.Time `json:"last_run_at,omitempty"`
	LastError  string     `gorm:"size:1024;default:''" json:"last_error"`
	LastResult string     `gorm:"size:512;default:''" json:"last_result"`
	CreatedAt  time.Time  `json:"created_at"`
	UpdatedAt  time.Time  `json:"updated_at"`
}

// 运行时段的模式。
const (
	BrushWindowInside  = "inside"
	BrushWindowOutside = "outside"
	// BrushOffHoursRemove 是 OffHoursIncomplete 的「删除」；空值是继续下载
	BrushOffHoursRemove = "remove"
	// BrushOffHoursPause 是 OffHoursIncomplete 的「暂停，可以加种时恢复」（#932 P3）
	BrushOffHoursPause = "pause"
)

// BrushRunWindows 是刷流任务的运行时段，库里存成 JSON 文本（没有时段时是空串），接口里是数组（没有时是 []）。
type BrushRunWindows []schedule.Window

// Value 写库：没有时段时写空串。
func (w BrushRunWindows) Value() (driver.Value, error) {
	if len(w) == 0 {
		return "", nil
	}
	b, err := json.Marshal([]schedule.Window(w))
	if err != nil {
		return nil, fmt.Errorf("运行时段写不进库: %w", err)
	}
	return string(b), nil
}

// Scan 读库：空串、NULL 是没有时段。
func (w *BrushRunWindows) Scan(src any) error {
	var text string
	switch v := src.(type) {
	case nil:
	case string:
		text = v
	case []byte:
		text = string(v)
	default:
		return fmt.Errorf("运行时段的列类型不对: %T", src)
	}
	if strings.TrimSpace(text) == "" {
		*w = nil
		return nil
	}
	var out []schedule.Window
	if err := json.Unmarshal([]byte(text), &out); err != nil {
		// 读不出来（手改过库等）时不让整张任务表都读不出来（那样所有任务的采样、删种都会停）：
		// 换成一段写不对的时段，加种闸门见到它就不加种（scheduler.BrushAddGate），页面上提示重新设置
		*w = BrushRunWindows{{Start: BrokenWindowClock, End: BrokenWindowClock}}
		return nil
	}
	*w = out
	return nil
}

// BrokenWindowClock 是库里的运行时段读不出来时换上的钟点：不是 HH:MM，校验不过，加种闸门按「读不出来」处理。
const BrokenWindowClock = "??:??"

// BrushPauseDates 是刷流任务的停刷日期，库里存成 JSON 文本（没有时是空串），接口里是数组（没有时是 []）。
type BrushPauseDates []schedule.DateRange

// Value 写库：没有停刷日期时写空串。
func (d BrushPauseDates) Value() (driver.Value, error) {
	if len(d) == 0 {
		return "", nil
	}
	b, err := json.Marshal([]schedule.DateRange(d))
	if err != nil {
		return nil, fmt.Errorf("停刷日期写不进库: %w", err)
	}
	return string(b), nil
}

// Scan 读库：空串、NULL 是没有停刷日期；读不出来时换成一段写不对的日期（加种闸门按「读不出来」不加种），
// 不让整张任务表读不出来。
func (d *BrushPauseDates) Scan(src any) error {
	var text string
	switch v := src.(type) {
	case nil:
	case string:
		text = v
	case []byte:
		text = string(v)
	default:
		return fmt.Errorf("停刷日期的列类型不对: %T", src)
	}
	if strings.TrimSpace(text) == "" {
		*d = nil
		return nil
	}
	var out []schedule.DateRange
	if err := json.Unmarshal([]byte(text), &out); err != nil {
		*d = BrushPauseDates{{From: BrokenPauseDate, To: BrokenPauseDate}}
		return nil
	}
	*d = out
	return nil
}

// BrokenPauseDate 是库里的停刷日期读不出来时换上的日期：不是 YYYY-MM-DD，校验不过。
const BrokenPauseDate = "????-??-??"

// MarshalJSON 没有停刷日期时写 []，不写 null（配置网关整份提交时形状要一致）。
func (d BrushPauseDates) MarshalJSON() ([]byte, error) {
	if d == nil {
		return []byte("[]"), nil
	}
	return json.Marshal([]schedule.DateRange(d))
}

// MarshalJSON 没有时段时写 []，不写 null：配置网关按列表接口的值整份提交，形状要和请求一样。
func (w BrushRunWindows) MarshalJSON() ([]byte, error) {
	if w == nil {
		return []byte("[]"), nil
	}
	return json.Marshal([]schedule.Window(w))
}

// BrushLowYieldRule 是一组低收益删种条件（#934），组内的条件都满足才删。平均上传是必填的：
// 只按体积或做种人数的一组会把整类种子全删掉。做种人数取窗口里采样到的最大值（种子群的人数，不只是连上的）。
type BrushLowYieldRule struct {
	Name string `json:"name"`
	// WindowMin 是看最近多少分钟（5–1440）；MaxUploadKBs 是这段时间的平均上传低于多少 KB/s（大于 0）。
	WindowMin    int     `json:"window_min"`
	MaxUploadKBs float64 `json:"max_upload_kbs"`
	// MinSeeds 是窗口里做种人数的最大值不少于多少，0 不看人数。
	MinSeeds int `json:"min_seeds"`
	// MinSizeGB、MaxSizeGB 是体积范围（GB，按 1024³ 算，含两头），0 不限。
	MinSizeGB float64 `json:"min_size_gb"`
	MaxSizeGB float64 `json:"max_size_gb"`
	// Progress 是只看哪些种子：空（不限）、downloading（下载中）、completed（已下完）。
	Progress string `json:"progress"`
}

// 低收益规则组的进度条件与上限。
const (
	BrushProgressAny         = ""
	BrushProgressDownloading = "downloading"
	BrushProgressCompleted   = "completed"
	MaxBrushLowYieldRules    = 5
	// BrushSmartMaxPerRound 是择优刷流一轮最多换掉几个种子；DefaultBrushSmartMinKeepH、DefaultBrushSmartMaxMBPerGBH 是两项设置的默认值
	BrushSmartMaxPerRound        = 2
	DefaultBrushSmartMinKeepH    = 24
	DefaultBrushSmartMaxMBPerGBH = 50
	maxBrushLowYieldName         = 20
)

// BrushLowYieldRules 是刷流任务的低收益规则组，库里存成 JSON 文本（没有时是空串），接口里是数组（没有时是 []）。
type BrushLowYieldRules []BrushLowYieldRule

// Value 写库：没有规则组时写空串。
func (r BrushLowYieldRules) Value() (driver.Value, error) {
	if len(r) == 0 {
		return "", nil
	}
	b, err := json.Marshal([]BrushLowYieldRule(r))
	if err != nil {
		return nil, fmt.Errorf("低收益规则组写不进库: %w", err)
	}
	return string(b), nil
}

// Scan 读库：空串、NULL 是没有规则组。
func (r *BrushLowYieldRules) Scan(src any) error {
	var text string
	switch v := src.(type) {
	case nil:
	case string:
		text = v
	case []byte:
		text = string(v)
	default:
		return fmt.Errorf("低收益规则组的列类型不对: %T", src)
	}
	if strings.TrimSpace(text) == "" {
		*r = nil
		return nil
	}
	var out []BrushLowYieldRule
	if err := json.Unmarshal([]byte(text), &out); err != nil {
		// 读不出来（手改过库等）时不让整张任务表都读不出来：当作没有规则组，只少删、不多删
		*r = nil
		return nil
	}
	*r = out
	return nil
}

// MarshalJSON 没有规则组时写 []，不写 null：配置网关按列表接口的值整份提交，形状要和请求一样。
func (r BrushLowYieldRules) MarshalJSON() ([]byte, error) {
	if r == nil {
		return []byte("[]"), nil
	}
	return json.Marshal([]BrushLowYieldRule(r))
}

// NormalizeLowYieldRules 检查并规整低收益规则组：去掉名称两头的空白、进度写成小写；
// 每组要有时间窗（5–1440 分钟）和平均上传条件（大于 0），体积、人数不能是负数，最小体积不能大于最大体积。
func NormalizeLowYieldRules(rules []BrushLowYieldRule) ([]BrushLowYieldRule, error) {
	if len(rules) > MaxBrushLowYieldRules {
		return nil, fmt.Errorf("低收益规则组最多 %d 组", MaxBrushLowYieldRules)
	}
	out := make([]BrushLowYieldRule, 0, len(rules))
	for i, r := range rules {
		n := i + 1
		r.Name = strings.TrimSpace(r.Name)
		r.Progress = strings.ToLower(strings.TrimSpace(r.Progress))
		switch {
		case utf8.RuneCountInString(r.Name) > maxBrushLowYieldName:
			return nil, fmt.Errorf("低收益规则组第 %d 组的名称不能超过 %d 个字", n, maxBrushLowYieldName)
		case r.WindowMin < 5 || r.WindowMin > 1440:
			return nil, fmt.Errorf("低收益规则组第 %d 组的时间窗应为 5–1440 分钟", n)
		case !(r.MaxUploadKBs > 0):
			return nil, fmt.Errorf("低收益规则组第 %d 组要填平均上传低于多少 KB/s（大于 0）：只按体积或人数删会把整类种子都删掉", n)
		case r.MinSeeds < 0 || r.MinSizeGB < 0 || r.MaxSizeGB < 0:
			return nil, fmt.Errorf("低收益规则组第 %d 组的体积和做种人数不能是负数", n)
		case r.MaxSizeGB > 0 && r.MinSizeGB > r.MaxSizeGB:
			return nil, fmt.Errorf("低收益规则组第 %d 组的最小体积不能大于最大体积", n)
		}
		switch r.Progress {
		case BrushProgressAny, BrushProgressDownloading, BrushProgressCompleted:
		default:
			return nil, fmt.Errorf("低收益规则组第 %d 组不认识的进度 %s（downloading 下载中、completed 已下完，空是不限）", n, r.Progress)
		}
		out = append(out, r)
	}
	return out, nil
}

// TagList 返回推送时给种子打的全部标签：站点名、pt-tools-brush、任务标签，再加用户标签（去重、保持顺序）。
func (t BrushTask) TagList() []string {
	seen := map[string]bool{}
	out := make([]string, 0, 4)
	add := func(tag string) {
		tag = strings.TrimSpace(tag)
		key := strings.ToLower(tag)
		if tag == "" || seen[key] {
			return
		}
		seen[key] = true
		out = append(out, tag)
	}
	add(t.SiteName)
	add(BrushTagAll)
	add(BrushTaskTag(t.ID))
	for tag := range strings.SplitSeq(t.Tags, ",") {
		add(tag)
	}
	return out
}

// BrushTorrent 是刷流任务推送过的一个种子；(task_id, info_hash) 唯一。
type BrushTorrent struct {
	ID       uint   `gorm:"primaryKey" json:"id"`
	TaskID   uint   `gorm:"not null;uniqueIndex:idx_brush_task_hash,priority:1;index" json:"task_id"`
	InfoHash string `gorm:"size:64;not null;uniqueIndex:idx_brush_task_hash,priority:2" json:"info_hash"`
	// (site_name, torrent_id) 唯一：同一个站点种子只由一个刷流任务加入一次（删掉之后也不再加回来）
	SiteName  string `gorm:"size:64;not null;uniqueIndex:idx_brush_site_torrent,priority:1" json:"site_name"`
	TorrentID string `gorm:"size:128;not null;uniqueIndex:idx_brush_site_torrent,priority:2" json:"torrent_id"`
	Title     string `gorm:"size:512;default:''" json:"title"`
	SizeBytes int64  `gorm:"not null;default:0" json:"size_bytes"`
	// Discount 是推送时的优惠类型（DiscountLevel）。
	Discount  string     `gorm:"size:16;default:''" json:"discount"`
	FreeEndAt *time.Time `json:"free_end_at,omitempty"`
	HRSource
	HasHR        bool       `gorm:"not null;default:false" json:"has_hr"`
	HRSeedTimeH  int        `gorm:"not null;default:0" json:"hr_seed_time_h"`
	DownloaderID uint       `gorm:"not null" json:"downloader_id"`
	State        string     `gorm:"size:16;not null;default:'active';index" json:"state"`
	AddedAt      time.Time  `gorm:"not null" json:"added_at"`
	RemovedAt    *time.Time `json:"removed_at,omitempty"`
	RemoveReason string     `gorm:"size:256;default:''" json:"remove_reason"`

	// 最近一次采样时下载器报告的累计值，用于算每天的增量。
	Uploaded       int64      `gorm:"not null;default:0" json:"uploaded"`
	Downloaded     int64      `gorm:"not null;default:0" json:"downloaded"`
	Progress       float64    `gorm:"not null;default:0" json:"progress"`
	Ratio          float64    `gorm:"not null;default:0" json:"ratio"`
	SeedingTimeSec int64      `gorm:"not null;default:0" json:"seeding_time_sec"`
	LastActivityAt *time.Time `json:"last_activity_at,omitempty"`
	LastSampleAt   *time.Time `json:"last_sample_at,omitempty"`
	// PausedAt 是刷流在不加种的时段里暂停这个种子的时刻（#932 P3），刷流恢复它以后清空；为空表示刷流没暂停它
	// （用户自己暂停的不算，刷流也不会去恢复）。暂停前先写下来：接口出错时种子也可能已经停了，记录在就不会忘了恢复。
	PausedAt *time.Time `json:"paused_at,omitempty"`
	// ResumedAt 是刷流最近一次恢复它的时刻：「没有活动 N 小时」从这时重新起算，停了一夜的种子不会一恢复就被当成不活跃删掉
	ResumedAt *time.Time `json:"resumed_at,omitempty"`
}

// BrushTorrentSample 是一次采样：种子在下载器里的累计上传、下载量。只为算「最近 N 分钟的平均上传速度」保留，
// 超过最长窗口的旧行定期删掉。
type BrushTorrentSample struct {
	ID uint `gorm:"primaryKey" json:"id"`
	// idx_brush_sample_torrent_jd 给按 julianday(at) 比较、排序的查询用（SamplesSince）：时间按时刻比较，见那里
	BrushTorrentID uint      `gorm:"not null;index:idx_brush_sample_torrent_at,priority:1;index:idx_brush_sample_torrent_jd,priority:1" json:"brush_torrent_id"`
	At             time.Time `gorm:"not null;index:idx_brush_sample_torrent_at,priority:2;index;index:idx_brush_sample_torrent_jd,priority:2,expression:julianday(at)" json:"at"`
	Uploaded       int64     `gorm:"not null" json:"uploaded"`
	Downloaded     int64     `gorm:"not null" json:"downloaded"`
	// Seeds 是采样时种子群的做种人数（#934 低收益规则组用）；没读（任务没有按人数的组）或读不到时为空
	Seeds *int `json:"seeds,omitempty"`
	// Active 是采样时种子在不在下载或做种（#934）：排队、暂停、校验时上传不会涨，窗口里有这样的采样就不按平均上传判。
	// 升级前的采样为空，当作不知道（等攒满新的一个窗口）
	Active *bool `json:"active,omitempty"`
}

// BrushDailyStat 是刷流任务每天的收益：(task_id, day) 唯一；上传、下载是当天采样差值的累加。
type BrushDailyStat struct {
	ID          uint   `gorm:"primaryKey" json:"id"`
	TaskID      uint   `gorm:"not null;uniqueIndex:idx_brush_stat_task_day,priority:1" json:"task_id"`
	Day         string `gorm:"size:10;not null;uniqueIndex:idx_brush_stat_task_day,priority:2;index" json:"day"`
	Uploaded    int64  `gorm:"not null;default:0" json:"uploaded"`
	Downloaded  int64  `gorm:"not null;default:0" json:"downloaded"`
	Added       int    `gorm:"not null;default:0" json:"added"`
	AddedBytes  int64  `gorm:"not null;default:0" json:"added_bytes"`
	Removed     int    `gorm:"not null;default:0" json:"removed"`
	LastUpdated time.Time
}

// 刷流运行的触发方式。
const (
	BrushRunSchedule = "schedule"
	BrushRunManual   = "manual"
)

// 刷流运行的结果。
const (
	BrushRunRunning = "running"
	BrushRunOK      = "ok"
	// BrushRunPartial 是这一轮跑完了，但有个别种子下载、推送、删除或记录失败
	BrushRunPartial = "partial"
	BrushRunFailed  = "failed"
	// BrushRunInterrupted 是这一轮没跑完进程就退出了（重启时补记）
	BrushRunInterrupted = "interrupted"
)

// BrushRun 是刷流任务的一轮运行（定时或手动「立即运行」）：先写一条进行中的记录，跑完再补上结果与步骤。
// 每个任务保留最近 500 条，且不超过 14 天（见 scheduler 的 brushRunKeep*）。
type BrushRun struct {
	ID         uint       `gorm:"primaryKey" json:"id"`
	TaskID     uint       `gorm:"not null;index" json:"task_id"`
	Trigger    string     `gorm:"size:16;not null;default:''" json:"trigger"`
	StartedAt  time.Time  `gorm:"not null;index" json:"started_at"`
	FinishedAt *time.Time `json:"finished_at,omitempty"`
	Status     string     `gorm:"size:16;not null;default:''" json:"status"`
	Summary    string     `gorm:"size:1024;not null;default:''" json:"summary"`
	Error      string     `gorm:"size:1024;not null;default:''" json:"error"`
	Listed     int        `gorm:"not null;default:0" json:"listed"`
	Eligible   int        `gorm:"not null;default:0" json:"eligible"`
	Added      int        `gorm:"not null;default:0" json:"added"`
	Removed    int        `gorm:"not null;default:0" json:"removed"`
	Gone       int        `gorm:"not null;default:0" json:"gone"`
	// Steps 是这一轮的步骤（BrushRunStep 的 JSON 数组，最多 16 KiB；超出时后面的不记，StepsTruncated 为真）
	Steps          string `gorm:"type:text;not null;default:''" json:"-"`
	StepsTruncated bool   `gorm:"not null;default:false" json:"steps_truncated"`
}

func (BrushRun) TableName() string { return "brush_runs" }

// BrushRunStep 是一轮运行里的一步：Kind 是种类（list、reject、add、remove、gone、skip、stop、error、info），Text 给人看。
type BrushRunStep struct {
	Kind string `json:"kind"`
	Text string `json:"text"`
}

// StepList 解出这一轮的步骤；没有记下或解不开时为空。
func (r BrushRun) StepList() []BrushRunStep {
	if r.Steps == "" {
		return []BrushRunStep{}
	}
	var steps []BrushRunStep
	if err := json.Unmarshal([]byte(r.Steps), &steps); err != nil || steps == nil {
		return []BrushRunStep{}
	}
	return steps
}

// BrushRepository 封装刷流相关表的读写。
type BrushRepository struct {
	db *gorm.DB
}

func NewBrushRepository(db *gorm.DB) *BrushRepository {
	return &BrushRepository{db: db}
}

// ErrBrushTaskNotFound 表示任务不存在。
var ErrBrushTaskNotFound = errors.New("刷流任务不存在")

func (r *BrushRepository) ListTasks() ([]BrushTask, error) {
	var tasks []BrushTask
	if err := r.db.Order("id ASC").Find(&tasks).Error; err != nil {
		return nil, fmt.Errorf("读取刷流任务失败: %w", err)
	}
	return tasks, nil
}

func (r *BrushRepository) GetTask(id uint) (*BrushTask, error) {
	var task BrushTask
	if err := r.db.First(&task, id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrBrushTaskNotFound
		}
		return nil, fmt.Errorf("读取刷流任务失败: %w", err)
	}
	return &task, nil
}

// SaveTask 新建（ID 为 0）或整行更新一个任务的配置；运行状态列（last_*）由 MarkRun 单独写，这里不覆盖。
func (r *BrushRepository) SaveTask(task *BrushTask) error {
	if task.ID == 0 {
		if err := r.db.Create(task).Error; err != nil {
			return fmt.Errorf("保存刷流任务失败: %w", err)
		}
		return nil
	}
	err := r.db.Model(&BrushTask{}).Where("id = ?", task.ID).
		Select("*").Omit("id", "created_at", "last_run_at", "last_error", "last_result").
		Updates(task).Error
	if err != nil {
		return fmt.Errorf("保存刷流任务失败: %w", err)
	}
	return nil
}

// DeleteTask 删除任务和它的统计、采样、种子与运行记录。下载器里的种子不动。
func (r *BrushRepository) DeleteTask(id uint) error {
	return r.db.Transaction(func(tx *gorm.DB) error {
		var ids []uint
		if err := tx.Model(&BrushTorrent{}).Where("task_id = ?", id).Pluck("id", &ids).Error; err != nil {
			return err
		}
		if len(ids) > 0 {
			if err := tx.Where("brush_torrent_id IN ?", ids).Delete(&BrushTorrentSample{}).Error; err != nil {
				return err
			}
		}
		if err := tx.Where("task_id = ?", id).Delete(&BrushTorrent{}).Error; err != nil {
			return err
		}
		if err := tx.Where("task_id = ?", id).Delete(&BrushDailyStat{}).Error; err != nil {
			return err
		}
		if err := tx.Where("task_id = ?", id).Delete(&BrushRun{}).Error; err != nil {
			return err
		}
		res := tx.Delete(&BrushTask{}, id)
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected == 0 {
			return ErrBrushTaskNotFound
		}
		return nil
	})
}

// MarkRun 记下一轮运行的时间、结果摘要与错误（错误为空表示这一轮正常）。
func (r *BrushRepository) MarkRun(id uint, at time.Time, result, lastErr string) error {
	return r.db.Model(&BrushTask{}).Where("id = ?", id).Updates(map[string]any{
		"last_run_at": at.UTC(),
		"last_result": truncateRunes(result, 500),
		"last_error":  truncateRunes(lastErr, 1000),
	}).Error
}

// ActiveTorrents 返回任务名下仍在做的种子。
func (r *BrushRepository) ActiveTorrents(taskID uint) ([]BrushTorrent, error) {
	var rows []BrushTorrent
	if err := r.db.Where("task_id = ? AND state = ?", taskID, BrushTorrentActive).Order("id ASC").Find(&rows).Error; err != nil {
		return nil, fmt.Errorf("读取刷流种子失败: %w", err)
	}
	return rows, nil
}

// activeOn 是下载器 dlID 上仍在做的刷流记录：按记录上的下载器编号认，编号为 0 的旧记录按所属任务的下载器。
func (r *BrushRepository) activeOn(dlID uint) *gorm.DB {
	return r.db.Model(&BrushTorrent{}).
		Joins("LEFT JOIN brush_tasks ON brush_tasks.id = brush_torrents.task_id").
		Where("brush_torrents.state = ?", BrushTorrentActive).
		Where("brush_torrents.downloader_id = ? OR (brush_torrents.downloader_id = 0 AND brush_tasks.downloader_id = ?)", dlID, dlID)
}

// ActiveHashesOn 返回下载器 dlID 上刷流任务正在管的种子（info hash，小写）。自动删种据此把它们留给刷流自己的删种规则。
func (r *BrushRepository) ActiveHashesOn(dlID uint) (map[string]bool, error) {
	var hashes []string
	if err := r.activeOn(dlID).Distinct().Pluck("brush_torrents.info_hash", &hashes).Error; err != nil {
		return nil, fmt.Errorf("读取刷流种子失败: %w", err)
	}
	out := make(map[string]bool, len(hashes))
	for _, h := range hashes {
		out[strings.ToLower(h)] = true
	}
	return out, nil
}

// HoldsOn 报告下载器 dlID 上刷流任务是不是正在管这个种子（info hash 不区分大小写）：交还了（保留、摘标签、删任务）的不算。
func (r *BrushRepository) HoldsOn(dlID uint, hash string) (bool, error) {
	var n int64
	if err := r.activeOn(dlID).Where("LOWER(brush_torrents.info_hash) = ?", strings.ToLower(strings.TrimSpace(hash))).
		Count(&n).Error; err != nil {
		return false, fmt.Errorf("读取刷流种子失败: %w", err)
	}
	return n > 0, nil
}

// MarkPaused 记下刷流在 at 暂停了这个种子（#932 P3）：只给仍在做的记录写，记过的保留第一次的时刻。返回记录是不是仍在做：
// 已经交还、删掉的不写，返回 false，调用方就不暂停（交还以后刷流不再管它，停住了就没人恢复）。
func (r *BrushRepository) MarkPaused(bt *BrushTorrent, at time.Time) (bool, error) {
	at = at.UTC()
	res := r.db.Model(&BrushTorrent{}).Where("id = ? AND state = ?", bt.ID, BrushTorrentActive).
		Update("paused_at", gorm.Expr("COALESCE(paused_at, ?)", at))
	if res.Error != nil {
		return false, fmt.Errorf("记录刷流暂停失败: %w", res.Error)
	}
	if res.RowsAffected == 0 {
		return false, nil
	}
	if bt.PausedAt == nil {
		bt.PausedAt = &at
	}
	return true, nil
}

// MarkResumed 记下刷流在 at 恢复了这个种子（或者它已经不是暂停的了）：清掉暂停时刻，「没有活动 N 小时」从 at 重新起算。
func (r *BrushRepository) MarkResumed(bt *BrushTorrent, at time.Time) error {
	at = at.UTC()
	if err := r.db.Model(&BrushTorrent{}).Where("id = ?", bt.ID).
		Updates(map[string]any{"paused_at": nil, "resumed_at": at}).Error; err != nil {
		return fmt.Errorf("记录刷流恢复失败: %w", err)
	}
	bt.PausedAt, bt.ResumedAt = nil, &at
	return nil
}

// PausedTorrents 是任务名下仍在做、被刷流暂停着的种子（删除任务前要先恢复它们）。
func (r *BrushRepository) PausedTorrents(taskID uint) ([]BrushTorrent, error) {
	var rows []BrushTorrent
	if err := r.db.Where("task_id = ? AND state = ? AND paused_at IS NOT NULL", taskID, BrushTorrentActive).
		Order("id ASC").Find(&rows).Error; err != nil {
		return nil, fmt.Errorf("读取刷流暂停的种子失败: %w", err)
	}
	return rows, nil
}

// PausedByHash 报告下载器 dlID 上这个种子有没有仍在做、被刷流暂停着的记录（交还给用户前要先恢复它）。
func (r *BrushRepository) PausedByHash(dlID uint, hash string) (bool, error) {
	var n int64
	if err := r.activeOn(dlID).Where("LOWER(brush_torrents.info_hash) = ? AND brush_torrents.paused_at IS NOT NULL", strings.ToLower(hash)).
		Count(&n).Error; err != nil {
		return false, fmt.Errorf("读取刷流种子失败: %w", err)
	}
	return n > 0, nil
}

// IsActive 报告这条刷流记录现在是不是仍在做：刷流删种在删除锁里用它复查，一轮开头读进内存的记录可能已经被交还。
func (r *BrushRepository) IsActive(id uint) (bool, error) {
	var n int64
	if err := r.db.Model(&BrushTorrent{}).Where("id = ? AND state = ?", id, BrushTorrentActive).Count(&n).Error; err != nil {
		return false, fmt.Errorf("读取刷流种子失败: %w", err)
	}
	return n > 0, nil
}

// EndActiveByHash 把下载器 dlID 上这个种子仍在做的刷流记录都交还给用户（gone，终态：刷流不再管它，也不会再加回来），返回交还了几条。
// 网页点「保留」时在同一次操作里调用，不等刷流下一轮发现标签。
func (r *BrushRepository) EndActiveByHash(dlID uint, hash, reason string, at time.Time) (int, error) {
	var rows []BrushTorrent
	if err := r.activeOn(dlID).Where("LOWER(brush_torrents.info_hash) = ?", strings.ToLower(hash)).
		Select("brush_torrents.*").Find(&rows).Error; err != nil {
		return 0, fmt.Errorf("读取刷流种子失败: %w", err)
	}
	for i := range rows {
		// gone 不记进每天的统计（MarkEnded 只给 removed 记），day 用不到
		if err := r.MarkEnded(&rows[i], BrushTorrentGone, reason, at, ""); err != nil {
			return i, err
		}
	}
	return len(rows), nil
}

// ActiveByHash 是下载器 dlID 上这个种子仍在做的刷流记录（info hash 不区分大小写）：追剧接管刷流的种子时用它写明是哪个任务在管。
func (r *BrushRepository) ActiveByHash(dlID uint, hash string) ([]BrushTorrent, error) {
	var rows []BrushTorrent
	if err := r.activeOn(dlID).Where("LOWER(brush_torrents.info_hash) = ?", strings.ToLower(strings.TrimSpace(hash))).
		Select("brush_torrents.*").Order("brush_torrents.id").Find(&rows).Error; err != nil {
		return nil, fmt.Errorf("读取刷流种子失败: %w", err)
	}
	return rows, nil
}

// RemovedSince 报告下载器 dlID 上的这个种子（info hash 不区分大小写）是不是在 since 以后被刷流任务删掉的（removed）：
// 订阅记下的种子从下载器里没了，是刷流删的就不当成用户不要它（见 subscribe 的 releaseBrushRemoved）。交还（gone）的不算。
// 时间读出来按时刻比：订阅的时间存成本地时区，刷流的是 UTC，按文本比会差几个小时。
func (r *BrushRepository) RemovedSince(dlID uint, hash string, since time.Time) (bool, error) {
	var at []*time.Time
	if err := r.db.Model(&BrushTorrent{}).
		Joins("LEFT JOIN brush_tasks ON brush_tasks.id = brush_torrents.task_id").
		Where("brush_torrents.state = ? AND LOWER(brush_torrents.info_hash) = ?", BrushTorrentRemoved, strings.ToLower(strings.TrimSpace(hash))).
		Where("brush_torrents.downloader_id = ? OR (brush_torrents.downloader_id = 0 AND brush_tasks.downloader_id = ?)", dlID, dlID).
		Pluck("brush_torrents.removed_at", &at).Error; err != nil {
		return false, fmt.Errorf("读取刷流种子失败: %w", err)
	}
	for _, t := range at {
		if t != nil && !t.Before(since) {
			return true, nil
		}
	}
	return false, nil
}

// IsBrushTag 报告这个标签是不是刷流加的、用来认刷流种子的标签：BrushTagAll 或某个任务的 BrushTaskTag（大小写不敏感）。
// 追剧接管刷流的种子时去掉它们；站点名与用户自己填的标签不算。
func IsBrushTag(tag string) bool {
	tag = strings.ToLower(strings.TrimSpace(tag))
	if tag == BrushTagAll {
		return true
	}
	n, ok := strings.CutPrefix(tag, "pt-brush-")
	if !ok || n == "" {
		return false
	}
	_, err := strconv.ParseUint(n, 10, 64)
	return err == nil
}

// CountActive 返回任务名下仍在做的种子数。
func (r *BrushRepository) CountActive(taskID uint) (int64, error) {
	var n int64
	err := r.db.Model(&BrushTorrent{}).Where("task_id = ? AND state = ?", taskID, BrushTorrentActive).Count(&n).Error
	return n, err
}

// ListTorrents 分页列出任务的种子；state 为空时列全部，新的在前。
func (r *BrushRepository) ListTorrents(taskID uint, state string, page, pageSize int) ([]BrushTorrent, int64, error) {
	q := r.db.Model(&BrushTorrent{}).Where("task_id = ?", taskID)
	if state != "" {
		q = q.Where("state = ?", state)
	}
	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	if page < 1 {
		page = 1
	}
	if pageSize < 1 || pageSize > 200 {
		pageSize = 50
	}
	var rows []BrushTorrent
	if err := q.Order("added_at DESC, id DESC").Offset((page - 1) * pageSize).Limit(pageSize).Find(&rows).Error; err != nil {
		return nil, 0, err
	}
	return rows, total, nil
}

// SeenSiteTorrentIDs 返回所有刷流任务在这个站点推送过的种子 ID（不论哪个任务、现在什么状态）：
// 同一个站点种子不会被两个任务各加一份（两份会争用同一条 TorrentInfo 记录）。
func (r *BrushRepository) SeenSiteTorrentIDs(siteName string) (map[string]bool, error) {
	var ids []string
	if err := r.db.Model(&BrushTorrent{}).Where("site_name = ?", siteName).Pluck("torrent_id", &ids).Error; err != nil {
		return nil, err
	}
	out := make(map[string]bool, len(ids))
	for _, id := range ids {
		out[id] = true
	}
	return out, nil
}

// ErrBrushTorrentTaken 表示这个站点种子已经由别的刷流任务加入过（site_name + torrent_id 唯一）。
var ErrBrushTorrentTaken = errors.New("这个种子已经由别的刷流任务加入")

// RecordAdded 记下一个推送成功的种子，并把当天的加入数与体积记进统计。同一任务同一 hash 已有记录时不重复记；
// 这个站点种子已经归别的任务时返回 ErrBrushTorrentTaken（调用方应撤回刚加的这一份）。
func (r *BrushRepository) RecordAdded(bt *BrushTorrent, day string) error {
	return r.db.Transaction(func(tx *gorm.DB) error {
		res := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(bt)
		if res.Error != nil {
			return fmt.Errorf("记录刷流种子失败: %w", res.Error)
		}
		if res.RowsAffected == 0 {
			var mine int64
			if err := tx.Model(&BrushTorrent{}).Where("task_id = ? AND info_hash = ?", bt.TaskID, bt.InfoHash).Count(&mine).Error; err != nil {
				return fmt.Errorf("记录刷流种子失败: %w", err)
			}
			if mine > 0 {
				return nil
			}
			return ErrBrushTorrentTaken
		}
		return addDailyStat(tx, bt.TaskID, day, BrushDailyStat{Added: 1, AddedBytes: bt.SizeBytes})
	})
}

// RecordSample 写一次采样，更新种子的最近状态，并把与上次采样的差值（只计正数）累加到每日统计里。
// 差值按时间比例分摊到它跨过的每一天（loc 是分天的时区）：23:55 与次日 00:05 之间的量不会全记到次日。
// 第一次采样从加入时刻算起：推送前下载器里没有这个种子，累计值本身就是这段时间的量。
func (r *BrushRepository) RecordSample(bt *BrushTorrent, sample BrushTorrentSample, progress, ratio float64, seedingSec int64, loc *time.Location) error {
	if loc == nil {
		loc = time.Local
	}
	return r.db.Transaction(func(tx *gorm.DB) error {
		up := sample.Uploaded - bt.Uploaded
		down := sample.Downloaded - bt.Downloaded
		from := bt.AddedAt
		if bt.LastSampleAt != nil {
			from = *bt.LastSampleAt
		} else {
			up, down = sample.Uploaded, sample.Downloaded
		}
		if up < 0 {
			up = 0
		}
		if down < 0 {
			down = 0
		}
		sample.BrushTorrentID = bt.ID
		sample.ID = 0
		// 按 UTC 存，和这张表的其他时间列一致；查询按 julianday 比较，升级前按本地时区存下的旧行也按实际时刻算
		sample.At = sample.At.UTC()
		if err := tx.Create(&sample).Error; err != nil {
			return fmt.Errorf("写刷流采样失败: %w", err)
		}
		at := sample.At.UTC()
		updates := map[string]any{
			"uploaded":         sample.Uploaded,
			"downloaded":       sample.Downloaded,
			"progress":         progress,
			"ratio":            ratio,
			"seeding_time_sec": seedingSec,
			"last_sample_at":   at,
		}
		if up > 0 || down > 0 || bt.LastActivityAt == nil {
			updates["last_activity_at"] = at
		}
		if err := tx.Model(&BrushTorrent{}).Where("id = ?", bt.ID).Updates(updates).Error; err != nil {
			return fmt.Errorf("更新刷流种子失败: %w", err)
		}
		bt.Uploaded, bt.Downloaded, bt.Progress, bt.Ratio, bt.SeedingTimeSec = sample.Uploaded, sample.Downloaded, progress, ratio, seedingSec
		bt.LastSampleAt = &at
		if v, ok := updates["last_activity_at"]; ok {
			t := v.(time.Time)
			bt.LastActivityAt = &t
		}
		if up == 0 && down == 0 {
			return nil
		}
		for _, part := range splitByDay(from, sample.At, up, down, loc) {
			if err := addDailyStat(tx, bt.TaskID, part.day, BrushDailyStat{Uploaded: part.up, Downloaded: part.down}); err != nil {
				return err
			}
		}
		return nil
	})
}

type dayShare struct {
	day      string
	up, down int64
}

// splitByDay 把 [from, to] 这段时间里的 up、down 按每天占的时长分摊（时区 loc）；to 不晚于 from 时整段记在 to 那天。
// 舍入的零头都归到最后一天，合计与输入相等。
func splitByDay(from, to time.Time, up, down int64, loc *time.Location) []dayShare {
	from, to = from.In(loc), to.In(loc)
	if !to.After(from) || from.Format(dateLayout) == to.Format(dateLayout) {
		return []dayShare{{day: to.Format(dateLayout), up: up, down: down}}
	}
	total := to.Sub(from).Seconds()
	var out []dayShare
	var usedUp, usedDown int64
	cur := from
	for cur.Before(to) {
		y, m, d := cur.Date()
		next := time.Date(y, m, d+1, 0, 0, 0, 0, loc)
		if next.After(to) {
			next = to
		}
		frac := next.Sub(cur).Seconds() / total
		share := dayShare{day: cur.Format(dateLayout), up: int64(float64(up) * frac), down: int64(float64(down) * frac)}
		usedUp += share.up
		usedDown += share.down
		out = append(out, share)
		cur = next
	}
	out[len(out)-1].up += up - usedUp
	out[len(out)-1].down += down - usedDown
	return out
}

const dateLayout = "2006-01-02"

// MarkEnded 把种子记为终态（removed 或 gone）；removed 时计入当天的删除数。
func (r *BrushRepository) MarkEnded(bt *BrushTorrent, state, reason string, at time.Time, day string) error {
	return r.db.Transaction(func(tx *gorm.DB) error {
		at = at.UTC()
		res := tx.Model(&BrushTorrent{}).Where("id = ? AND state = ?", bt.ID, BrushTorrentActive).Updates(map[string]any{
			"state":         state,
			"removed_at":    at,
			"remove_reason": truncateRunes(reason, 250),
		})
		if res.Error != nil {
			return fmt.Errorf("更新刷流种子失败: %w", res.Error)
		}
		bt.State, bt.RemovedAt, bt.RemoveReason = state, &at, reason
		if res.RowsAffected == 0 || state != BrushTorrentRemoved {
			return nil
		}
		return addDailyStat(tx, bt.TaskID, day, BrushDailyStat{Removed: 1})
	})
}

// SamplesSince 返回种子在 since 及之后的采样（按时间升序），外加 since 之前最近的一条（作为窗口起点）。
// 时间按时刻比较（julianday），不按文本：1.2.0 及以前的版本把采样按本地时区存，文本比较会让东八区的窗口起点提前约 8 小时（#934）。
func (r *BrushRepository) SamplesSince(brushTorrentID uint, since time.Time) ([]BrushTorrentSample, error) {
	var before BrushTorrentSample
	err := r.db.Where("brush_torrent_id = ? AND julianday(at) < julianday(?)", brushTorrentID, since.UTC()).
		Order("julianday(at) DESC").First(&before).Error
	if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, err
	}
	var rows []BrushTorrentSample
	if err := r.db.Where("brush_torrent_id = ? AND julianday(at) >= julianday(?)", brushTorrentID, since.UTC()).
		Order("julianday(at) ASC").Find(&rows).Error; err != nil {
		return nil, err
	}
	if before.ID != 0 {
		rows = append([]BrushTorrentSample{before}, rows...)
	}
	return rows, nil
}

// PruneSamples 删掉 before 之前的采样；返回删掉的行数。时间按时刻比较（julianday），见 SamplesSince。
func (r *BrushRepository) PruneSamples(before time.Time) (int64, error) {
	res := r.db.Where("julianday(at) < julianday(?)", before.UTC()).Delete(&BrushTorrentSample{})
	return res.RowsAffected, res.Error
}

// StartRun 写一条进行中的运行记录（进程中途退出时也看得到这一轮开始过）。
func (r *BrushRepository) StartRun(taskID uint, trigger string, at time.Time) (*BrushRun, error) {
	run := &BrushRun{TaskID: taskID, Trigger: trigger, StartedAt: at.UTC(), Status: BrushRunRunning}
	if err := r.db.Create(run).Error; err != nil {
		return nil, fmt.Errorf("记录刷流运行失败: %w", err)
	}
	return run, nil
}

// FinishRun 补上一轮运行的结果、计数与步骤。
func (r *BrushRepository) FinishRun(run *BrushRun) error {
	var finished *time.Time
	if run.FinishedAt != nil {
		at := run.FinishedAt.UTC()
		finished = &at
	}
	err := r.db.Model(&BrushRun{}).Where("id = ?", run.ID).Updates(map[string]any{
		"finished_at":     finished,
		"status":          run.Status,
		"summary":         truncateRunes(run.Summary, 1000),
		"error":           truncateRunes(run.Error, 1000),
		"listed":          run.Listed,
		"eligible":        run.Eligible,
		"added":           run.Added,
		"removed":         run.Removed,
		"gone":            run.Gone,
		"steps":           run.Steps,
		"steps_truncated": run.StepsTruncated,
	}).Error
	if err != nil {
		return fmt.Errorf("记录刷流运行结果失败: %w", err)
	}
	return nil
}

// ListRuns 分页列出任务的运行记录，新的在前；同时给出总条数。
func (r *BrushRepository) ListRuns(taskID uint, limit, offset int) ([]BrushRun, int64, error) {
	q := r.db.Model(&BrushRun{}).Where("task_id = ?", taskID)
	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, fmt.Errorf("读取刷流运行记录失败: %w", err)
	}
	var rows []BrushRun
	if err := q.Order("id DESC").Limit(limit).Offset(offset).Find(&rows).Error; err != nil {
		return nil, 0, fmt.Errorf("读取刷流运行记录失败: %w", err)
	}
	return rows, total, nil
}

// MarkInterruptedRuns 把 before 以前开始、还写着「进行中」的运行记成没跑完（启动时调用：上一个进程在一轮中途退出了）。
// before 取这个进程的刷流监控建好的时刻，这个进程里刚开始的一轮不受影响。
func (r *BrushRepository) MarkInterruptedRuns(before, at time.Time) (int64, error) {
	res := r.db.Model(&BrushRun{}).Where("status = ? AND julianday(started_at) < julianday(?)", BrushRunRunning, before.UTC()).Updates(map[string]any{
		"status":      BrushRunInterrupted,
		"finished_at": at.UTC(),
		"error":       "pt-tools 在这一轮中途退出了，这一轮没有跑完",
	})
	return res.RowsAffected, res.Error
}

// PruneRuns 删掉 before 以前开始的运行记录，并且每个任务只留最新的 keepPerTask 条；返回删掉的行数。
// 时间按时刻比较（julianday），不按文本，存的时区不同也不会差几个小时。
func (r *BrushRepository) PruneRuns(before time.Time, keepPerTask int) (int64, error) {
	res := r.db.Where("julianday(started_at) < julianday(?)", before.UTC()).Delete(&BrushRun{})
	if res.Error != nil {
		return 0, fmt.Errorf("清理刷流运行记录失败: %w", res.Error)
	}
	removed := res.RowsAffected
	if keepPerTask <= 0 {
		return removed, nil
	}
	var over []struct {
		TaskID uint
		N      int64
	}
	if err := r.db.Model(&BrushRun{}).Select("task_id, COUNT(*) AS n").Group("task_id").
		Having("COUNT(*) > ?", keepPerTask).Scan(&over).Error; err != nil {
		return removed, fmt.Errorf("清理刷流运行记录失败: %w", err)
	}
	for _, o := range over {
		// 第 keepPerTask+1 新的那一条及更旧的都删（编号按开始顺序递增）
		var cut BrushRun
		if err := r.db.Where("task_id = ?", o.TaskID).Order("id DESC").Offset(keepPerTask).Limit(1).Take(&cut).Error; err != nil {
			return removed, fmt.Errorf("清理刷流运行记录失败: %w", err)
		}
		res := r.db.Where("task_id = ? AND id <= ?", o.TaskID, cut.ID).Delete(&BrushRun{})
		if res.Error != nil {
			return removed, fmt.Errorf("清理刷流运行记录失败: %w", res.Error)
		}
		removed += res.RowsAffected
	}
	return removed, nil
}

// DailyStats 返回 [fromDay, toDay] 的每日统计；taskID 为 0 时返回全部任务。
func (r *BrushRepository) DailyStats(taskID uint, fromDay, toDay string) ([]BrushDailyStat, error) {
	q := r.db.Where("day >= ? AND day <= ?", fromDay, toDay)
	if taskID != 0 {
		q = q.Where("task_id = ?", taskID)
	}
	var rows []BrushDailyStat
	if err := q.Order("day ASC, task_id ASC").Find(&rows).Error; err != nil {
		return nil, fmt.Errorf("读取刷流统计失败: %w", err)
	}
	return rows, nil
}

// TaskTotals 返回每个任务累计的上传与下载（全部日期）。
func (r *BrushRepository) TaskTotals() (map[uint]BrushDailyStat, error) {
	var rows []struct {
		TaskID     uint
		Uploaded   int64
		Downloaded int64
		Added      int
		Removed    int
	}
	if err := r.db.Model(&BrushDailyStat{}).
		Select("task_id, SUM(uploaded) AS uploaded, SUM(downloaded) AS downloaded, SUM(added) AS added, SUM(removed) AS removed").
		Group("task_id").Scan(&rows).Error; err != nil {
		return nil, fmt.Errorf("汇总刷流统计失败: %w", err)
	}
	out := make(map[uint]BrushDailyStat, len(rows))
	for _, row := range rows {
		out[row.TaskID] = BrushDailyStat{TaskID: row.TaskID, Uploaded: row.Uploaded, Downloaded: row.Downloaded, Added: row.Added, Removed: row.Removed}
	}
	return out, nil
}

// addDailyStat 把增量累加到 (task, day) 那一行，没有就建。
func addDailyStat(tx *gorm.DB, taskID uint, day string, d BrushDailyStat) error {
	row := BrushDailyStat{TaskID: taskID, Day: day, LastUpdated: time.Now().UTC()}
	if err := tx.Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "task_id"}, {Name: "day"}},
		DoNothing: true,
	}).Create(&row).Error; err != nil {
		return fmt.Errorf("初始化刷流统计失败: %w", err)
	}
	err := tx.Model(&BrushDailyStat{}).Where("task_id = ? AND day = ?", taskID, day).Updates(map[string]any{
		"uploaded":     gorm.Expr("uploaded + ?", d.Uploaded),
		"downloaded":   gorm.Expr("downloaded + ?", d.Downloaded),
		"added":        gorm.Expr("added + ?", d.Added),
		"added_bytes":  gorm.Expr("added_bytes + ?", d.AddedBytes),
		"removed":      gorm.Expr("removed + ?", d.Removed),
		"last_updated": time.Now().UTC(),
	}).Error
	if err != nil {
		return fmt.Errorf("更新刷流统计失败: %w", err)
	}
	return nil
}

func truncateRunes(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n])
}
