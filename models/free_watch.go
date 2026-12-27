package models

import "time"

// 等免费的状态。
const (
	// FreeWatchWatching 在等：后台定时读种子现在的优惠，免费了就推送
	FreeWatchWatching = "watching"
	// FreeWatchPushed 已推送（或下载器里已经有这个种子）
	FreeWatchPushed = "pushed"
	// FreeWatchExpired 等到期了还没免费
	FreeWatchExpired = "expired"
	// FreeWatchCanceled 用户取消了
	FreeWatchCanceled = "canceled"
	// FreeWatchFailed 连续几次读不到种子的优惠，不再等
	FreeWatchFailed = "failed"
)

// FreeWatch 是一个「等免费再下」：记下要推送的下载器与路径，免费了才推。同一个种子同一时间只有一条在等（watching）。
// 列的默认值一律是零值（GORM 新建时会把零值换成 default）。
type FreeWatch struct {
	ID        uint   `gorm:"primaryKey" json:"id"`
	SiteName  string `gorm:"size:64;not null;index:idx_free_watch_torrent" json:"site_name"`
	TorrentID string `gorm:"size:128;not null;index:idx_free_watch_torrent" json:"torrent_id"`
	Title     string `gorm:"size:512;not null;default:''" json:"title"`
	Subtitle  string `gorm:"size:512;not null;default:''" json:"subtitle"`
	SizeBytes int64  `gorm:"not null;default:0" json:"size_bytes"`
	// HasHR、HRSeedTimeH 是建立时知道的 H&R 要求：推送时写进种子记录，自动清理的 H&R 保护要用
	HRSource
	HasHR       bool `gorm:"not null;default:false" json:"has_hr"`
	HRSeedTimeH int  `gorm:"not null;default:0" json:"hr_seed_time_h"`
	// 推送到哪里，同推送弹窗
	DownloaderID uint   `gorm:"not null;default:0" json:"downloader_id"`
	SavePath     string `gorm:"size:1024;not null;default:''" json:"save_path"`
	Category     string `gorm:"size:128;not null;default:''" json:"category"`
	Tags         string `gorm:"size:255;not null;default:''" json:"tags"`
	// MediaType、TMDBID、Season 是按条目搜索里建的带上的条目：推送时写进种子记录，整理入库按它整理；没有时为空与 0
	MediaType string `gorm:"size:8;not null;default:''" json:"media_type"`
	TMDBID    int    `gorm:"column:tmdb_id;not null;default:0" json:"tmdb_id"`
	Season    int    `gorm:"not null;default:0" json:"season"`
	Status    string `gorm:"size:16;not null;default:'';index" json:"status"`
	// NextCheckAt 是下一次读优惠的时间（只对在等的有意义）
	NextCheckAt *time.Time `gorm:"index" json:"next_check_at,omitempty"`
	LastCheckAt *time.Time `json:"last_check_at,omitempty"`
	// CheckCount 是读过几次；Failures 是连续读不到的次数（读到一次就清零）
	CheckCount int       `gorm:"not null;default:0" json:"check_count"`
	Failures   int       `gorm:"not null;default:0" json:"failures"`
	ExpiresAt  time.Time `gorm:"not null" json:"expires_at"`
	// InfoHash 是推送成功以后的种子哈希；推送改为辅种（#933）以后也写，之后按它看辅种的结果
	InfoHash string `gorm:"size:64;not null;default:''" json:"info_hash"`
	// Source 是登记来源（#935）：manual 网页单条、batch 网页多选、app App API。以前的记录是空串，按 manual 算
	Source string `gorm:"size:16;not null;default:'';index" json:"source"`
	// KnownHash 是登记时搜索结果给的 info hash（小写的 40 或 64 位十六进制，没有时为空），或者推送以前下好种子文件时、推送查到
	// 选的下载器里有刷流加的这个种子时记下的；只给本地判断用，推送成功后的哈希仍记在 InfoHash
	KnownHash string `gorm:"size:64;not null;default:''" json:"known_hash"`
	// EndReason 是不再等的原因（#935 P2，见 FreeWatchEnd*）；在等的与以前的记录是空串，按状态推断（freewatch.EndReasonOf）
	EndReason string `gorm:"size:16;not null;default:''" json:"end_reason"`
	// LastDiscount、LastDiscountEndAt 是最近一次读到的优惠（v2.DiscountLevel）与它的结束时间（没有优惠、长期免费时为空）
	LastDiscount      string     `gorm:"size:16;not null;default:''" json:"last_discount"`
	LastDiscountEndAt *time.Time `json:"last_discount_end_at,omitempty"`
	// FirstFreeAt 是第一次读到免费的时间，之后不改（统计「变免费」用）
	FirstFreeAt *time.Time `json:"first_free_at,omitempty"`
	// FreeHintAt 是搜索结果里最近一次看到它免费的时间：只决定先查谁，不是免费的凭据
	FreeHintAt *time.Time `json:"free_hint_at,omitempty"`
	// SearchID 是登记它的搜索订阅（来源为 search 时，#935 P3），删了订阅也留着
	SearchID uint `gorm:"not null;default:0;index" json:"search_id"`
	// WorkKey 是登记时按订阅的作品键正则算出的作品键（只用于显示；判断时按订阅现在的正则重新算）
	WorkKey string `gorm:"size:255;not null;default:''" json:"work_key"`
	// PublishedAt 是搜索结果里的发布时间（保留策略 newest 比较用）
	PublishedAt *time.Time `json:"published_at,omitempty"`
	// Message 是最近一次检查的结果说明
	Message   string    `gorm:"size:1024;not null;default:''" json:"message"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

func (FreeWatch) TableName() string { return "free_watches" }

// 不再等的原因（FreeWatch.EndReason）。
const (
	// FreeWatchEndPushed 等到免费推送了
	FreeWatchEndPushed = "pushed"
	// FreeWatchEndDuplicate 推送时下载器里已经有这个种子
	FreeWatchEndDuplicate = "duplicate"
	// FreeWatchEndElsewhere 检查前发现已经从别处下载（种子记录推送过，或者下载器里已经有）
	FreeWatchEndElsewhere = "elsewhere"
	// FreeWatchEndExpired 等到期了
	FreeWatchEndExpired = "expired"
	// FreeWatchEndFailed 连续读不到，不再等
	FreeWatchEndFailed = "failed"
	// FreeWatchEndUser 用户取消
	FreeWatchEndUser = "user"
	// FreeWatchEndBlocked 检查前发现拉黑了
	FreeWatchEndBlocked = "blocked"
)

// FreeWatchSetting 是等免费的设置（#935 P2），只有一行（ID 为 1）。0 是用默认值（见 freewatch.Settings）。
type FreeWatchSetting struct {
	ID uint `gorm:"primaryKey" json:"id"`
	// MaxWatching 是最多同时在等几条
	MaxWatching int `gorm:"not null;default:0" json:"max_watching"`
	// MaxDays 是一条最多等几天
	MaxDays int `gorm:"not null;default:0" json:"max_days"`
	// DefaultDays 是登记时不填天数用几天（0 是默认的 7 天；不超过 MaxDays）
	DefaultDays int `gorm:"not null;default:0" json:"default_days"`
	// SiteHourlyRequests 是等免费每个站点每小时最多发几次读详情（下种子不算在里面）
	SiteHourlyRequests int `gorm:"not null;default:0" json:"site_hourly_requests"`
	// RecheckMinutes 是还没免费时隔多久再看（实际在 80%–120% 之间随机）
	RecheckMinutes int       `gorm:"not null;default:0" json:"recheck_minutes"`
	UpdatedAt      time.Time `json:"updated_at"`
}

func (FreeWatchSetting) TableName() string { return "free_watch_settings" }

// FreeWatchUsage 是等免费每个站点每小时发了几次请求（#935 P2），按整点分桶，留 48 小时。
type FreeWatchUsage struct {
	// SiteName 是小写的站点名
	SiteName string `gorm:"primaryKey;size:64" json:"site_name"`
	// Hour 是整点的 Unix 秒
	Hour int64 `gorm:"primaryKey;autoIncrement:false" json:"hour"`
	// Reads 是读详情的次数（受每小时上限限制）；Downloads 是下种子文件的次数（不受限制）；Searches 是搜索订阅的搜索（P3）
	Reads     int `gorm:"not null;default:0" json:"reads"`
	Downloads int `gorm:"not null;default:0" json:"downloads"`
	Searches  int `gorm:"not null;default:0" json:"searches"`
}

func (FreeWatchUsage) TableName() string { return "free_watch_usage" }
