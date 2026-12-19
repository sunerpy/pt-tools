package models

import "time"

// FreeWatchSearch 是一条搜索订阅（#935 P3）：定时在一个站点上搜，命中的种子只登记成等免费，从不自己推送。
// 列的默认值一律是零值（GORM 新建时会把零值换成 default）。
type FreeWatchSearch struct {
	ID      uint   `gorm:"primaryKey" json:"id"`
	Name    string `gorm:"size:64;not null;default:''" json:"name"`
	Enabled bool   `gorm:"not null;default:false" json:"enabled"`
	// 搜什么：一个站点、关键词（可以为空，这时读站点最新的一页）、M-Team 的分区、这个站点的分类筛选（JSON：筛选项 → 值）
	SiteName    string `gorm:"size:64;not null;default:'';index" json:"site_name"`
	Keyword     string `gorm:"size:255;not null;default:''" json:"keyword"`
	Section     string `gorm:"size:16;not null;default:''" json:"section"`
	SiteFilters string `gorm:"type:text;not null;default:''" json:"-"`
	// MinSizeBytes、MaxSizeBytes 是体积范围（0 是不限）；WithinDays 是只看最近 N 天发布的（0 是不限）
	MinSizeBytes int64 `gorm:"not null;default:0" json:"min_size_bytes"`
	MaxSizeBytes int64 `gorm:"not null;default:0" json:"max_size_bytes"`
	WithinDays   int   `gorm:"not null;default:0" json:"within_days"`
	// 本地筛选（匹配器同过滤规则）：MatchType 是空（不筛）、keyword、wildcard、regex；MatchField 是 title、tag（副标题）、both；
	// ExcludePattern 是正则，标题或副标题命中就不要
	MatchType      string `gorm:"size:16;not null;default:''" json:"match_type"`
	MatchPattern   string `gorm:"size:512;not null;default:''" json:"match_pattern"`
	MatchField     string `gorm:"size:16;not null;default:''" json:"match_field"`
	ExcludePattern string `gorm:"size:512;not null;default:''" json:"exclude_pattern"`
	// 按作品去重：WorkKeyPattern 是取作品键的正则；KeepPolicy 是同一作品留哪个：newest（默认）、largest、first
	WorkKeyPattern string `gorm:"size:255;not null;default:''" json:"work_key_pattern"`
	KeepPolicy     string `gorm:"size:16;not null;default:''" json:"keep_policy"`
	// MaxPerRun 是每次最多登记几条（1–200，0 是 20）；IntervalMinutes 是多久搜一次（60–1440，0 是 120）
	MaxPerRun       int `gorm:"not null;default:0" json:"max_per_run"`
	IntervalMinutes int `gorm:"not null;default:0" json:"interval_minutes"`
	// 登记到哪里（同等免费）
	DownloaderID uint   `gorm:"not null;default:0" json:"downloader_id"`
	SavePath     string `gorm:"size:1024;not null;default:''" json:"save_path"`
	Category     string `gorm:"size:128;not null;default:''" json:"category"`
	Tags         string `gorm:"size:255;not null;default:''" json:"tags"`
	Days         int    `gorm:"not null;default:0" json:"days"`
	// 运行
	LastRunAt  *time.Time `json:"last_run_at,omitempty"`
	NextRunAt  *time.Time `gorm:"index" json:"next_run_at,omitempty"`
	LastResult string     `gorm:"size:1024;not null;default:''" json:"last_result"`
	Failures   int        `gorm:"not null;default:0" json:"failures"`
	LastError  string     `gorm:"size:1024;not null;default:''" json:"last_error"`
	CreatedAt  time.Time  `json:"created_at"`
	UpdatedAt  time.Time  `json:"updated_at"`
}

func (FreeWatchSearch) TableName() string { return "free_watch_searches" }

// FreeWatchEndReplaced 是被同一搜索订阅的新版本换掉了（#935 P3，FreeWatch.EndReason）。
const FreeWatchEndReplaced = "replaced"
