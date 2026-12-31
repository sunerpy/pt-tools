package models

import (
	"time"
)

// 间隔时间常量
const (
	MinIntervalMinutes     int32 = 5    // 最小间隔时间（分钟）
	DefaultIntervalMinutes int32 = 10   // 默认间隔时间（分钟）
	MaxIntervalMinutes     int32 = 1440 // 最大间隔时间（分钟）
)

// 并发数常量
const (
	MinConcurrency     int32 = 1  // 最小并发数
	DefaultConcurrency int32 = 3  // 默认并发数
	MaxConcurrency     int32 = 10 // 最大并发数
)

// 刷流额外保留空间（SettingsGlobal.BrushDiskHeadroomGB）：默认 30 GB，0 不留，最多 10000 GB。
// 默认值同时写在列的 gorm default 里（已有的安装加列时用它），两处要一致。
const (
	DefaultBrushDiskHeadroomGB = 30.0
	MaxBrushDiskHeadroomGB     = 10000.0
)

// 任务记录自动清理的保留天数（SettingsGlobal.TaskRecordRetentionDays）：默认 30 天，0 不自动清理，最多 3650 天。
// 默认值同时写在列的 gorm default 里（已有的安装加列时用它），两处要一致。
const (
	DefaultTaskRecordRetentionDays = 30
	MaxTaskRecordRetentionDays     = 3650
)

// FilterMode controls which download channels are active for an RSS feed.
type FilterMode string

const (
	// FilterModeAutoFree enables both the free auto-download channel and
	// the filter-rule channel. This preserves pre-v0.25 behavior and is the default.
	FilterModeAutoFree FilterMode = "auto_free"
	// FilterModeFilterOnly disables the free auto-download channel; only torrents
	// matching an associated filter rule are downloaded.
	FilterModeFilterOnly FilterMode = "filter_only"
	// FilterModeFreeOnly disables the filter-rule channel; only free torrents
	// that can be finished in time are downloaded (ignores associated rules).
	FilterModeFreeOnly FilterMode = "free_only"
)

// DefaultFilterMode is the fallback when neither RSS nor Global specifies one.
const DefaultFilterMode = FilterModeAutoFree

// NormalizeFilterMode returns a validated FilterMode, falling back to DefaultFilterMode
// when the input is empty or unrecognized.
func NormalizeFilterMode(m FilterMode) FilterMode {
	switch m {
	case FilterModeAutoFree, FilterModeFilterOnly, FilterModeFreeOnly:
		return m
	default:
		return DefaultFilterMode
	}
}

// Admin 用户（单用户登录）
type AdminUser struct {
	ID           uint   `gorm:"primaryKey"`
	Username     string `gorm:"uniqueIndex;size:64"`
	PasswordHash string `gorm:"size:255"`
	CreatedAt    time.Time
	UpdatedAt    time.Time
}

// 全局设置
type SettingsGlobal struct {
	ID                     uint   `gorm:"primaryKey" json:"id"`
	DefaultIntervalMinutes int32  `json:"default_interval_minutes" gorm:"default:10"` // 默认 RSS 执行间隔（分钟）
	DefaultConcurrency     int32  `json:"default_concurrency" gorm:"default:3"`       // 默认并发数
	DefaultEnabled         bool   `json:"default_enabled"`
	DownloadDir            string `gorm:"not null" json:"download_dir"`
	DownloadLimitEnabled   bool   `json:"download_limit_enabled"`
	DownloadSpeedLimit     int    `json:"download_speed_limit"`
	TorrentSizeGB          int    `json:"torrent_size_gb"`
	TorrentMinSizeGB       int    `json:"torrent_min_size_gb"` // 全局最小种子大小（GB），0 = 无下限
	MinFreeMinutes         int    `json:"min_free_minutes" gorm:"default:30"`
	AutoStart              bool   `json:"auto_start"`
	RetainHours            int    `json:"retain_hours" gorm:"default:24"`
	MaxRetry               int    `json:"max_retry" gorm:"default:3"`

	// 自动删种
	CleanupEnabled        bool    `json:"cleanup_enabled" gorm:"default:false"`
	CleanupIntervalMin    int     `json:"cleanup_interval_min" gorm:"default:30"`
	CleanupScope          string  `json:"cleanup_scope" gorm:"size:16;default:'database'"`
	CleanupScopeTags      string  `json:"cleanup_scope_tags" gorm:"size:256"`
	CleanupRemoveData     bool    `json:"cleanup_remove_data" gorm:"default:true"`
	CleanupConditionMode  string  `json:"cleanup_condition_mode" gorm:"size:8;default:'or'"`
	CleanupMaxSeedTimeH   int     `json:"cleanup_max_seed_time_h" gorm:"default:0"`
	CleanupMinRatio       float64 `json:"cleanup_min_ratio" gorm:"default:0"`
	CleanupMaxInactiveH   int     `json:"cleanup_max_inactive_h" gorm:"default:0"`
	CleanupSlowSeedTimeH  int     `json:"cleanup_slow_seed_time_h" gorm:"default:0"`
	CleanupSlowMaxRatio   float64 `json:"cleanup_slow_max_ratio" gorm:"default:0"`
	CleanupDelFreeExpired bool    `json:"cleanup_del_free_expired" gorm:"default:true"`
	CleanupDiskProtect    bool    `json:"cleanup_disk_protect" gorm:"default:true"`
	CleanupMinDiskSpaceGB float64 `json:"cleanup_min_disk_space_gb" gorm:"default:50"`
	// BrushDiskHeadroomGB 是刷流额外保留空间：刷流推送要在磁盘保底之外再留出这么多，这一段只给追剧、RSS、手动推送等用
	// （刷流会把保底线上面的空间一直填满，2026-12-19 追剧的新集因此晚了 18 小时）。只在磁盘空间保护开着时起作用；0 是不留。
	// 只经 GlobalSettingsPatch 改（没带这个字段的保存不动它）
	BrushDiskHeadroomGB float64 `json:"brush_disk_headroom_gb" gorm:"default:30"`
	// CleanupEmergency 是空间低于下限时紧急清理（自动删种按优先级多挑种子删、推送遇到空间不足时提前开始一轮检查）；
	// 只在 CleanupDiskProtect 开着时起作用。v16 以前没有这个开关，紧急清理跟着磁盘空间保护一起开
	CleanupEmergency   bool   `json:"cleanup_emergency" gorm:"default:true"`
	CleanupProtectDL   bool   `json:"cleanup_protect_dl" gorm:"default:false"`
	CleanupProtectHR   bool   `json:"cleanup_protect_hr" gorm:"default:true"`
	CleanupMinRetainH  int    `json:"cleanup_min_retain_h" gorm:"default:24"`
	CleanupProtectTags string `json:"cleanup_protect_tags" gorm:"size:256"`

	// 免费结束自动删除：v17 起不再生效，免费结束时删除还是暂停每条 RSS 自己选（RSSSubscription.FreeEndDelete）。
	// 列留着升级前的值，只给迁移换算与回退到旧版用，保存全局设置时不改它
	AutoDeleteOnFreeEnd bool `json:"auto_delete_on_free_end" gorm:"default:false"`

	// 免费期结束前提前处理的安全余量（分钟）。>0 时暂停/删除提前 N 分钟触发，规避删除延迟与
	// tracker 汇报滞后导致的超额下载量；0 = 到点处理（旧行为）。生效范围 [0,60]。
	FreeEndAdvanceMinutes int `json:"free_end_advance_minutes" gorm:"default:0"`

	// 默认下载模式（RSS 级别可 override）
	DefaultFilterMode FilterMode `json:"default_filter_mode" gorm:"size:16;default:'auto_free'"`

	// 做种竞争度：自动删种的一条删除条件（v16 以前是单独的监控），跟着自动删种的检查间隔。
	// PeerRatioRemoveData 为真时超标的种子删除（连不连数据跟着 CleanupRemoveData），否则只暂停。
	// PeerRatioIntervalMin 是原来竞争度监控的检查间隔：新版不再读写，只在 v16 迁移时换算成自动删种的间隔
	PeerRatioEnabled     bool    `json:"peer_ratio_enabled" gorm:"default:false"`
	PeerRatioMaxSL       float64 `json:"peer_ratio_max_sl" gorm:"default:30.0"` // Seeder/Leecher 比值上限
	PeerRatioIntervalMin int     `json:"peer_ratio_interval_min" gorm:"default:10"`
	PeerRatioRemoveData  bool    `json:"peer_ratio_remove_data" gorm:"default:false"`

	// 每日签到时间窗（HH:MM，进程时区）：各站每天在窗口内随机取一个时刻签到。
	// 只经 ConfigStore.SaveAttendanceWindow 写；SaveGlobalSettings 不改这两列。
	AttendanceWindowStart string `json:"attendance_window_start" gorm:"size:5;default:'08:00'"`
	AttendanceWindowEnd   string `json:"attendance_window_end" gorm:"size:5;default:'10:00'"`
	// AttendanceAIEnabled 让 AI 过签到的验证码与答题（HDSky、OpenCD 识别验证码，CHDBits 答题），默认关闭。
	// AttendanceVisionModel 是识别验证码用的模型（要能看图，用 AI 助手的服务商与 Key），空时用 AI 助手的模型。
	// 只经 ConfigStore.SaveAttendanceAI 写；SaveGlobalSettings 不改这两列。
	AttendanceAIEnabled   bool   `json:"attendance_ai_enabled" gorm:"default:false"`
	AttendanceVisionModel string `json:"attendance_vision_model" gorm:"size:128"`
	// AttendanceNotifyEnabled 每天所有站点签完后推一条签到结果，默认开（以前一直推给所有启用的通道）；
	// AttendanceNotifyChannelIDs 是推到哪些通知通道（JSON 数组），空表示所有启用的通道。
	// 只经 ConfigStore.SaveAttendanceNotify 写；SaveGlobalSettings 不改这两列。
	AttendanceNotifyEnabled    bool   `json:"attendance_notify_enabled" gorm:"default:true"`
	AttendanceNotifyChannelIDs string `json:"attendance_notify_channel_ids" gorm:"size:512;default:'[]'"`

	// 每日战报：每天在设定时刻（HH:MM，进程时区）加上本安装固定的偏移后，把当天的数据增量发到选定的通道。
	// 只经 ConfigStore.SaveDailyReportSettings 写；SaveGlobalSettings 不改这几列。
	DailyReportEnabled    bool   `json:"daily_report_enabled" gorm:"default:false"`
	DailyReportTime       string `json:"daily_report_time" gorm:"size:5;default:'22:00'"`
	DailyReportChannelIDs string `json:"daily_report_channel_ids" gorm:"size:512;default:'[]'"`
	// DailyReportScope 是统计范围：previous_day（前一天整天，默认，已有的安装加列时也是它）或 today（当天截至发送时刻）。
	DailyReportScope string `json:"daily_report_scope" gorm:"size:16;default:'previous_day'"`
	// DailyReportOffsetSeconds 是本安装固定的 1–600 秒偏移，首次用到时随机分配；0 表示还没分配。
	// 各安装错开发送时刻，不在同一分钟一起打通知接口。
	DailyReportOffsetSeconds int `json:"-" gorm:"default:0"`

	// 下载器助手的失效种子定时扫描：只通知、不删种。只经 ConfigStore.SaveDeadTorrentScanSettings 写。
	// 间隔为 0 时按 24 小时。列的默认值都是零值（GORM 新建时会把零值换成 default）。
	DeadTorrentScanEnabled    bool   `json:"dead_torrent_scan_enabled" gorm:"default:false"`
	DeadTorrentScanIntervalH  int    `json:"dead_torrent_scan_interval_h" gorm:"default:0"`
	DeadTorrentScanChannelIDs string `json:"dead_torrent_scan_channel_ids" gorm:"size:512;default:''"`

	// TaskRecordRetentionDays 是任务记录自动清理的保留天数（任务列表与归档）：没推送过的、种子已经不在任何启用的下载器里的记录，
	// 最后一次变动早于这么多天就删掉，随归档每 6 小时一次（见 internal/taskrecord）。0 是不自动清理。
	// 已有的安装加列时也是 30（默认开启，DefaultTaskRecordRetentionDays）；只经 ConfigStore.SaveTaskCleanupSettings 写，
	// SaveGlobalSettings 不改这一列。
	TaskRecordRetentionDays int `json:"task_record_retention_days" gorm:"default:30"`

	// 分享率保护（internal/guard）：站点的计费下载量比 pt-tools 预计的多出阈值，或分享率异常下降时，停止这个站点的新增下载
	// 并暂停它在下载的种子。默认开启，已有的安装加列时也是开启（列的 gorm default，与 core 里的默认值一致）。
	// 两种信号各有开关与阈值：计费下载异常是窗口内无法解释的计费下载量（GiB），分享率下降是扣掉可解释部分后的降幅（%）。
	// 窗口 6–72 小时、检测间隔 30–360 分钟；通知通道是 JSON 数组，空表示所有启用的通道。
	// 只经 ConfigStore.SaveRatioGuardSettings 写；SaveGlobalSettings 不改这几列。
	RatioGuardEnabled          bool    `json:"ratio_guard_enabled" gorm:"default:true"`
	RatioGuardBillableEnabled  bool    `json:"ratio_guard_billable_enabled" gorm:"default:true"`
	RatioGuardBillableGiB      float64 `json:"ratio_guard_billable_gib" gorm:"column:ratio_guard_billable_gib;default:50"`
	RatioGuardRatioDropEnabled bool    `json:"ratio_guard_ratio_drop_enabled" gorm:"default:true"`
	RatioGuardRatioDropPct     float64 `json:"ratio_guard_ratio_drop_pct" gorm:"default:15"`
	RatioGuardWindowH          int     `json:"ratio_guard_window_h" gorm:"column:ratio_guard_window_h;default:24"`
	RatioGuardIntervalMin      int     `json:"ratio_guard_interval_min" gorm:"default:60"`
	RatioGuardChannelIDs       string  `json:"ratio_guard_channel_ids" gorm:"size:512;default:'[]'"`

	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

// GetEffectiveIntervalMinutes 获取有效的间隔时间（带默认值和边界检查）
func (s *SettingsGlobal) GetEffectiveIntervalMinutes() int32 {
	if s.DefaultIntervalMinutes <= 0 {
		return DefaultIntervalMinutes
	}
	if s.DefaultIntervalMinutes < MinIntervalMinutes {
		return MinIntervalMinutes
	}
	if s.DefaultIntervalMinutes > MaxIntervalMinutes {
		return MaxIntervalMinutes
	}
	return s.DefaultIntervalMinutes
}

// GetEffectiveConcurrency 获取有效的并发数（带默认值和边界检查）
func (s *SettingsGlobal) GetEffectiveConcurrency() int32 {
	if s.DefaultConcurrency <= 0 {
		return DefaultConcurrency
	}
	if s.DefaultConcurrency < MinConcurrency {
		return MinConcurrency
	}
	if s.DefaultConcurrency > MaxConcurrency {
		return MaxConcurrency
	}
	return s.DefaultConcurrency
}

const (
	DefaultPeerRatioMaxSL       = 30.0
	MinPeerRatioMaxSL           = 1.0
	DefaultPeerRatioIntervalMin = 10
	MinPeerRatioIntervalMin     = 5
)

func (s *SettingsGlobal) GetEffectivePeerRatioMaxSL() float64 {
	if s.PeerRatioMaxSL < MinPeerRatioMaxSL {
		return DefaultPeerRatioMaxSL
	}
	return s.PeerRatioMaxSL
}

func (s *SettingsGlobal) GetEffectivePeerRatioIntervalMin() int {
	if s.PeerRatioIntervalMin < MinPeerRatioIntervalMin {
		return DefaultPeerRatioIntervalMin
	}
	return s.PeerRatioIntervalMin
}

// qBittorrent 设置
type QbitSettings struct {
	ID        uint      `gorm:"primaryKey" json:"id"`
	Enabled   bool      `json:"enabled"`
	URL       string    `gorm:"not null" json:"url"`
	User      string    `gorm:"not null" json:"user"`
	Password  string    `gorm:"not null" json:"password"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

// CloakSettings 持久化 CloakBrowser-Manager 接入信息（v2）。
// 单行表（约定 ID=1）。Token 仅以 AES-GCM 密文形式落库，
// 字段名 `TokenEncrypted` 与 SiteSetting.CookieEncrypted 保持一致。
type CloakSettings struct {
	ID             uint   `gorm:"primaryKey" json:"id"`
	Endpoint       string `gorm:"size:512" json:"endpoint"`
	TokenEncrypted string `gorm:"size:1024" json:"-"` // 永远不出现在 JSON
	// ProfileID 是登录探测后备使用的 CloakBrowser profile；与 Endpoint、Token 三项齐全才启用后备。
	ProfileID string    `gorm:"size:128" json:"profile_id"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

// SiteSetting 站点设置（统一表，合并原 DynamicSiteSetting）
type SiteSetting struct {
	ID                uint    `gorm:"primaryKey" json:"id"`
	Name              string  `gorm:"uniqueIndex;size:64;not null" json:"name"`
	DisplayName       string  `gorm:"size:128" json:"display_name"`
	BaseURL           string  `gorm:"size:512" json:"base_url"`
	Enabled           bool    `json:"enabled"`
	AuthMethod        string  `gorm:"size:16;not null" json:"auth_method"`
	Cookie            string  `gorm:"size:2048" json:"cookie,omitempty"`
	CookieEncrypted   string  `gorm:"type:text" json:"cookie_encrypted,omitempty"`
	APIKey            string  `gorm:"size:512" json:"api_key,omitempty"`
	APIUrl            string  `gorm:"size:512" json:"api_url,omitempty"`
	APIUrls           string  `gorm:"size:2048" json:"api_urls,omitempty"`
	Passkey           string  `gorm:"size:512" json:"passkey,omitempty"`
	DownloaderID      *uint   `gorm:"index" json:"downloader_id,omitempty"`
	ParserConfig      string  `gorm:"type:text" json:"parser_config,omitempty"`
	UploadLimitKBs    int     `gorm:"default:0" json:"upload_limit_kbs"`
	DownloadLimitKBs  int     `gorm:"default:0" json:"download_limit_kbs"`
	SeedingCapacityGB float64 `gorm:"default:0" json:"seeding_capacity_gb"` // 单站点刷流容量上限(GB)，0=不限制 (#405)
	HRMarkOnly        bool    `gorm:"not null;default:false" json:"hr_mark_only"`
	// HRSeedTimeH 是用户填的 H&R 做种要求（小时）：站点定义里没有 H&R 做种时长时用它（#727），0=未填
	HRSeedTimeH int `gorm:"default:0" json:"hr_seed_time_h"`
	// HRUploadRatio 是用户填的「H&R 上传量达标」（#542）：种子下完以后，上传量达到体积的这么多倍也算 H&R 达标；0=不用
	HRUploadRatio     float64 `gorm:"default:0" json:"hr_upload_ratio"`
	AttendanceEnabled bool    `gorm:"default:false" json:"attendance_enabled"` // 每日自动签到，默认关闭；只经 ConfigStore.SetSiteAttendanceEnabled 写
	// RatioGuardDisabled 是对这个站点关掉分享率保护（默认不关）：不检测、不触发；已经触发的照样要手动恢复。
	// 只经 ConfigStore.SetSiteRatioGuardDisabled 写
	RatioGuardDisabled bool      `gorm:"default:false" json:"ratio_guard_disabled"`
	IsBuiltin          bool      `json:"is_builtin"`
	TemplateID         *uint     `gorm:"index" json:"template_id,omitempty"`
	CreatedAt          time.Time `json:"created_at"`
	UpdatedAt          time.Time `json:"updated_at"`
	// PreferredURL 是用户选的首选地址（#1001）：pt-tools 访问站点、生成种子链接用它。只能是站点定义 URLs 里的一个，
	// 空串是用第一个。只经 ConfigStore 写（写入时按站点定义校验），读出来时不在定义里的值当作空串（见 v2.ResolvePreferredURL）
	PreferredURL string `gorm:"size:512;default:''" json:"preferred_url"`
}

// RSS 订阅
type RSSSubscription struct {
	ID              uint       `gorm:"primaryKey" json:"id"`
	SiteID          uint       `gorm:"index" json:"site_id"`
	Name            string     `gorm:"size:128;not null" json:"name"`
	URL             string     `gorm:"size:1024;not null" json:"url"`
	Category        string     `gorm:"size:128" json:"category"`
	Tag             string     `gorm:"size:128" json:"tag"`
	IntervalMinutes int32      `gorm:"check:interval_minutes >= 1" json:"interval_minutes"` // RSS 执行间隔（分钟），0 表示使用全局设置
	Concurrency     int32      `json:"concurrency"`                                         // 并发数，0 表示使用全局设置
	DownloadSubPath string     `gorm:"size:256" json:"download_sub_path"`
	DownloadPath    string     `gorm:"size:512" json:"download_path"` // 下载器中下载任务的目标下载路径（可选）
	DownloaderID    *uint      `gorm:"index" json:"downloader_id"`    // 指定下载器，nil 表示使用默认下载器
	IsExample       bool       `json:"is_example"`                    // 是否为示例配置，示例配置不会被执行
	PauseOnFreeEnd  bool       `gorm:"default:false" json:"pause_on_free_end"`
	FreeEndDelete   bool       `gorm:"default:false" json:"free_end_delete"`  // 免费结束时删除而不是暂停：只在 PauseOnFreeEnd 为真时有意义，推送时写进种子记录
	FilterMode      FilterMode `gorm:"size:16;default:''" json:"filter_mode"` // 空字符串表示使用全局 DefaultFilterMode

	NotifyMode              string `gorm:"column:notify_mode;default:''" json:"notify_mode"`
	NotifyConfIDs           string `gorm:"column:notify_conf_ids;default:'[]'" json:"notify_conf_ids"`
	MaxNotificationsPerHour int    `gorm:"column:max_notifications_per_hour;default:100" json:"max_notifications_per_hour"`

	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

// Runtime-friendly structures for API usage and scheduler/config load
type RSSConfig struct {
	ID              uint       `json:"id"`
	Name            string     `json:"name"`
	URL             string     `json:"url"`
	Category        string     `json:"category"`
	Tag             string     `json:"tag"`
	IntervalMinutes int32      `json:"interval_minutes"` // RSS 执行间隔（分钟），0 表示使用全局设置
	Concurrency     int32      `json:"concurrency"`      // 并发数，0 表示使用全局设置
	DownloadSubPath string     `json:"download_sub_path"`
	DownloadPath    string     `json:"download_path"`   // 下载器中下载任务的目标下载路径（可选）
	DownloaderID    *uint      `json:"downloader_id"`   // 指定下载器，nil 表示使用默认下载器
	FilterRuleIDs   []uint     `json:"filter_rule_ids"` // 关联的过滤规则 ID 列表
	IsExample       bool       `json:"is_example"`      // 是否为示例配置，示例配置不会被执行
	PauseOnFreeEnd  bool       `json:"pause_on_free_end"`
	FreeEndDelete   bool       `json:"free_end_delete"` // 免费结束时删除而不是暂停，只在 PauseOnFreeEnd 为真时有意义
	FilterMode      FilterMode `json:"filter_mode"`     // 空字符串表示使用全局 DefaultFilterMode

	NotifyMode              string `json:"notify_mode"`
	NotifyConfIDs           string `json:"notify_conf_ids"`
	MaxNotificationsPerHour int    `json:"max_notifications_per_hour"`
}

// ShouldSkip 判断是否应该跳过此 RSS 配置
// 示例配置或 URL 为空的配置应该被跳过
func (r *RSSConfig) ShouldSkip() bool {
	return r.IsExample || r.URL == ""
}

// GetEffectiveIntervalMinutes 获取有效的间隔时间
// 优先级：RSS 配置 > 全局配置 > 默认值
func (r *RSSConfig) GetEffectiveIntervalMinutes(globalSettings *SettingsGlobal) int32 {
	// RSS 配置优先
	if r.IntervalMinutes > 0 {
		if r.IntervalMinutes < MinIntervalMinutes {
			return MinIntervalMinutes
		}
		if r.IntervalMinutes > MaxIntervalMinutes {
			return MaxIntervalMinutes
		}
		return r.IntervalMinutes
	}
	// 使用全局配置
	if globalSettings != nil {
		return globalSettings.GetEffectiveIntervalMinutes()
	}
	// 默认值
	return DefaultIntervalMinutes
}

// GetEffectiveConcurrency 获取有效的并发数
// 优先级：RSS 配置 > 全局配置 > 默认值
func (r *RSSConfig) GetEffectiveConcurrency(globalSettings *SettingsGlobal) int32 {
	// RSS 配置优先
	if r.Concurrency > 0 {
		if r.Concurrency < MinConcurrency {
			return MinConcurrency
		}
		if r.Concurrency > MaxConcurrency {
			return MaxConcurrency
		}
		return r.Concurrency
	}
	// 使用全局配置
	if globalSettings != nil {
		return globalSettings.GetEffectiveConcurrency()
	}
	// 默认值
	return DefaultConcurrency
}

// GetEffectiveDownloadPath 获取有效的下载路径
// 如果 RSS 配置了 DownloadPath 则使用，否则返回空字符串（使用下载器默认路径）
func (r *RSSConfig) GetEffectiveDownloadPath() string {
	return r.DownloadPath
}

// HasCustomDownloadPath 检查是否配置了自定义下载路径
func (r *RSSConfig) HasCustomDownloadPath() bool {
	return r.DownloadPath != ""
}

// GetEffectiveFilterMode resolves the filter mode using the RSS > Global > Default priority.
// RSS-level value takes precedence; empty falls through to the global default; unknown
// values also fall back to DefaultFilterMode via NormalizeFilterMode.
func (r *RSSConfig) GetEffectiveFilterMode(globalSettings *SettingsGlobal) FilterMode {
	if r.FilterMode != "" {
		return NormalizeFilterMode(r.FilterMode)
	}
	if globalSettings != nil && globalSettings.DefaultFilterMode != "" {
		return NormalizeFilterMode(globalSettings.DefaultFilterMode)
	}
	return DefaultFilterMode
}

type SiteConfig struct {
	Enabled           *bool       `json:"enabled"`
	AuthMethod        string      `json:"auth_method"`
	Cookie            string      `json:"cookie"`
	APIKey            string      `json:"api_key"`
	APIUrl            string      `json:"api_url"`
	Passkey           string      `json:"passkey"`
	UploadLimitKBs    int         `json:"upload_limit_kbs"`
	DownloadLimitKBs  int         `json:"download_limit_kbs"`
	SeedingCapacityGB float64     `json:"seeding_capacity_gb"`
	HRMarkOnly        *bool       `json:"hr_mark_only,omitempty"`
	HRSeedTimeH       int         `json:"hr_seed_time_h"`
	HRUploadRatio     float64     `json:"hr_upload_ratio"`
	RSS               []RSSConfig `json:"rss"`
	// PreferredURL 是首选地址（#1001）：ConfigStore 读出来的一定是站点定义 URLs 里的写法或空串（空串是用第一个）。
	// 保存（UpsertSiteWithRSS）时整份覆盖：不带它就回到默认。
	PreferredURL string `json:"preferred_url"`
}

// RequestBaseURL 是 pt-tools 访问这个站点用的地址，即新建站点实例时交给 v2.SiteRegistry.CreateSite 的 customBaseURL：
// 选了首选地址用它，否则用 APIUrl（M-Team 是接口地址，其余内置站点是空串，即站点定义的第一个地址）。
// 首选地址打不开时不换用别的地址：Cookie 只发给用户选的那一个。
func (sc SiteConfig) RequestBaseURL() string {
	if sc.PreferredURL != "" {
		return sc.PreferredURL
	}
	return sc.APIUrl
}

type Config struct {
	Global SettingsGlobal           `json:"global"`
	Qbit   QbitSettings             `json:"qbit"`
	Sites  map[SiteGroup]SiteConfig `json:"sites"`
}

// FaviconCache 站点图标缓存（存储在数据库中）
type FaviconCache struct {
	ID          uint      `gorm:"primaryKey" json:"id"`
	SiteID      string    `gorm:"uniqueIndex;size:64;not null" json:"site_id"` // 站点标识，如 "hdsky", "mteam"
	SiteName    string    `gorm:"size:128" json:"site_name"`                   // 站点名称
	FaviconURL  string    `gorm:"size:512" json:"favicon_url"`                 // 原始 favicon URL
	Data        []byte    `gorm:"type:blob" json:"-"`                          // 图标二进制数据
	ContentType string    `gorm:"size:64" json:"content_type"`                 // MIME 类型
	ETag        string    `gorm:"size:128" json:"etag"`                        // 用于缓存验证
	LastFetched time.Time `json:"last_fetched"`                                // 最后获取时间
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}
