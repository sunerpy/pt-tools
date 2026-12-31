package models

import "time"

// 分享率保护（ratio guard）的五张表。站点计费下载量异常增长或分享率异常下降时停止这个站点的新增下载、暂停它在下载的种子，
// 由用户确认后手动恢复。检测与执行在 internal/guard。

// 站点的保护状态（RatioGuardState.State）。
const (
	RatioGuardOK      = "ok"
	RatioGuardTripped = "tripped"
)

// 保护暂停表（RatioGuardPaused.State）的状态。pausing、resuming 是意图（已经写下、下载器里还没确认），
// 对账时重做；paused、resumed 是读回确认过的；user_resumed 是保护暂停以后用户自己开始了的，不再暂停；
// gone 是下载器里已经没有这个种子；kept 是恢复保护时用户选了不恢复种子，保持暂停，保护不再管它。
const (
	RatioGuardRowPausing     = "pausing"
	RatioGuardRowPaused      = "paused"
	RatioGuardRowUserResumed = "user_resumed"
	RatioGuardRowGone        = "gone"
	RatioGuardRowResuming    = "resuming"
	RatioGuardRowResumed     = "resumed"
	RatioGuardRowKept        = "kept"
)

// PauseReasonRatioGuard 是分享率保护暂停的种子在 TorrentInfo.PauseReason 里的原因（「暂停任务」页显示它）。
const PauseReasonRatioGuard = "分享率保护"

// RatioGuardState 是一个站点的保护状态：只有 ok、tripped 两种，tripped 只能手动恢复，重启后仍有效。
// 状态只经 internal/guard 在站点写锁里改，库里用条件更新（state='ok' → 'tripped'），并发的几条刷新路径只触发一次。
type RatioGuardState struct {
	ID    uint   `gorm:"primaryKey" json:"id"`
	Site  string `gorm:"size:64;not null;uniqueIndex" json:"site"`
	State string `gorm:"size:16;not null;default:'ok'" json:"state"`
	// Signal 是触发的信号（billable：计费下载异常；ratio_drop：分享率异常下降），Reason 是给人看的一句话
	Signal string `gorm:"size:32;not null;default:''" json:"signal"`
	Reason string `gorm:"size:512;not null;default:''" json:"reason"`
	// Metrics 是触发时的数据（JSON：窗口、Δ计费、Δ预计、分享率前后等，见 guard.Metrics）
	Metrics   string     `gorm:"type:text;not null;default:''" json:"metrics"`
	TrippedAt *time.Time `json:"tripped_at,omitempty"`
	// ResumedAt 是最近一次手动恢复的时间：之前的样本不再用作基线
	ResumedAt *time.Time `json:"resumed_at,omitempty"`
	ResumedBy string     `gorm:"size:128;not null;default:''" json:"resumed_by"`
	// PauseScanned 是这次触发以后已经扫过（暂停过在下的种子）的下载器编号（JSON 数组）；触发时清空，
	// 当时连不上的下载器在对账时补扫
	PauseScanned string    `gorm:"type:text;not null;default:''" json:"-"`
	CreatedAt    time.Time `json:"created_at"`
	UpdatedAt    time.Time `json:"updated_at"`
}

// RatioGuardSample 是站点用户信息保存一次时的样本：站点报的上传、计费下载量，加上 pt-tools 按种子台账累计的
// 计费与不计费下载量（这一刻的累计值）。保留 7 天。
type RatioGuardSample struct {
	ID             uint      `gorm:"primaryKey" json:"id"`
	Site           string    `gorm:"size:64;not null;index:idx_ratio_guard_sample_site_at,priority:1" json:"site"`
	At             time.Time `gorm:"not null;index:idx_ratio_guard_sample_site_at,priority:2;index" json:"at"`
	SiteUploaded   int64     `gorm:"not null;default:0" json:"site_uploaded"`
	SiteDownloaded int64     `gorm:"not null;default:0" json:"site_downloaded"`
	PTBillableCum  int64     `gorm:"column:pt_billable_cum;not null;default:0" json:"pt_billable_cum"`
	PTFreeCum      int64     `gorm:"column:pt_free_cum;not null;default:0" json:"pt_free_cum"`
	// LedgerPartial 表示写这个样本时有下载器没读到（它的下载量留到下次）
	LedgerPartial bool `gorm:"not null;default:false" json:"ledger_partial"`
}

// RatioGuardTorrentMark 是按种子的下载字节台账：每台下载器里每个种子上次读到的累计下载量
// （qB 的 downloaded、Transmission 的 downloadedEver）。Site 是单站归属的结果（不归属任何站点时为空）。
// 7 天没再见到的种子删除。
type RatioGuardTorrentMark struct {
	ID             uint   `gorm:"primaryKey" json:"id"`
	DownloaderID   uint   `gorm:"not null;uniqueIndex:idx_ratio_guard_mark,priority:1" json:"downloader_id"`
	InfoHash       string `gorm:"size:64;not null;uniqueIndex:idx_ratio_guard_mark,priority:2" json:"info_hash"`
	Site           string `gorm:"size:64;not null;default:'';index" json:"site"`
	LastDownloaded int64  `gorm:"not null;default:0" json:"last_downloaded"`
	// AddedOn 是下载器报的加入时间（Unix 秒，0 是没报）：变了说明种子删掉后重新加入过，按新的累计值算
	AddedOn int64     `gorm:"not null;default:0" json:"added_on"`
	SeenAt  time.Time `gorm:"not null;index" json:"seen_at"`
}

// RatioGuardCum 是按站点的累计值：pt-tools 读到的下载字节里按优惠算计费的与不计费的。只增不减，一直保留。
type RatioGuardCum struct {
	ID            uint      `gorm:"primaryKey" json:"id"`
	Site          string    `gorm:"size:64;not null;uniqueIndex" json:"site"`
	PTBillableCum int64     `gorm:"column:pt_billable_cum;not null;default:0" json:"pt_billable_cum"`
	PTFreeCum     int64     `gorm:"column:pt_free_cum;not null;default:0" json:"pt_free_cum"`
	UpdatedAt     time.Time `json:"updated_at"`
}

// TableName 是表名 ratio_guard_cum（按站点一行的累计值）。
func (RatioGuardCum) TableName() string { return "ratio_guard_cum" }

// RatioGuardPaused 是保护暂停的意图表：先写 pausing、再动下载器、最后读回确认；恢复时先写 resuming。
// 进程在中间退出时，启动与每次评估的对账按这里重做。
type RatioGuardPaused struct {
	ID           uint   `gorm:"primaryKey" json:"id"`
	Site         string `gorm:"size:64;not null;uniqueIndex:idx_ratio_guard_paused,priority:1" json:"site"`
	DownloaderID uint   `gorm:"not null;uniqueIndex:idx_ratio_guard_paused,priority:2" json:"downloader_id"`
	InfoHash     string `gorm:"size:64;not null;uniqueIndex:idx_ratio_guard_paused,priority:3" json:"info_hash"`
	Name         string `gorm:"size:512;not null;default:''" json:"name"`
	State        string `gorm:"size:16;not null;index" json:"state"`
	// LastError 是最近一次暂停或恢复没成的原因（下载器连不上等），成功后清空
	LastError string    `gorm:"size:256;not null;default:''" json:"last_error"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

// TableName 是表名 ratio_guard_paused。
func (RatioGuardPaused) TableName() string { return "ratio_guard_paused" }
