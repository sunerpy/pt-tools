package models

import "time"

// MediaReleaseSample 是追剧的一集第一次推送时记下的发布时间：站点上的发布时间（不可信时用 pt-tools 看到它的时间）
// 减去这一集的播出时刻。按播出时间搜索的追剧用最近几集的样本预测下一集什么时候出现，那段时间里多搜几次。
// 同一个追剧的同一集只记第一次。
type MediaReleaseSample struct {
	ID             uint `gorm:"primaryKey" json:"id"`
	SubscriptionID uint `gorm:"not null;uniqueIndex:idx_media_release_sample" json:"subscription_id"`
	Episode        int  `gorm:"not null;uniqueIndex:idx_media_release_sample" json:"episode"`
	// DayIndex 是这一集是播出当天的第几集（0 起）：一天播两集时第二集常比第一集晚，分开算
	DayIndex int       `gorm:"not null;default:0" json:"day_index"`
	AiredAt  time.Time `json:"aired_at"`
	// OffsetSeconds 是发布时间减播出时刻（秒，WEB 版早于电视台播出时是负的）
	OffsetSeconds int64 `gorm:"not null;default:0" json:"offset_seconds"`
	// FromSite 为真时发布时间是站点上写的；为假时站点没写或不可信，用的是 pt-tools 看到它的时间
	FromSite  bool      `gorm:"not null;default:false" json:"from_site"`
	SiteName  string    `gorm:"size:64;not null;default:''" json:"site_name"`
	TorrentID string    `gorm:"size:128;not null;default:''" json:"torrent_id"`
	CreatedAt time.Time `json:"created_at"`
}

func (MediaReleaseSample) TableName() string { return "media_release_samples" }
