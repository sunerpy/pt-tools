package freewatch

import (
	"context"
	"strings"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"github.com/sunerpy/pt-tools/models"
)

// usageKeep 是用量表留多久。
const usageKeep = 48 * time.Hour

// usageHour 是 t 所在整点的 Unix 秒。
func usageHour(t time.Time) int64 { return t.Truncate(time.Hour).Unix() }

// usageCount 是一个站点一小时里各种请求的次数。
type usageCount struct{ reads, downloads, searches int }

// roundUsage 是一轮里各站点这一整点的用量：开头读出已用的，这一轮在内存里加，结束时一次写回（#935 P2）。
// 读详情与搜索受每小时上限限制；下种子只计数、不限制（它只在已经免费、要推送时发生，挡住会错过免费）。
type roundUsage struct {
	hour  int64
	used  map[string]usageCount // 这一轮开始以前已经用的
	added map[string]usageCount // 这一轮新用的
}

// loadUsage 读出这一整点各站点已经用了多少。读不出来时按 0 算（记日志）：每一轮的切片仍然限着。
func (s *Service) loadUsage(ctx context.Context, now time.Time) *roundUsage {
	u := &roundUsage{hour: usageHour(now), used: map[string]usageCount{}, added: map[string]usageCount{}}
	var rows []models.FreeWatchUsage
	if err := s.cfg.DB.WithContext(ctx).Where("hour = ?", u.hour).Find(&rows).Error; err != nil {
		s.cfg.Logger.Warnf("[等免费] 读取请求用量失败，这一轮按 0 算: %v", err)
		return u
	}
	for _, r := range rows {
		u.used[r.SiteName] = usageCount{reads: r.Reads, downloads: r.Downloads, searches: r.Searches}
	}
	return u
}

// limited 是这一整点里这个站点已经用掉的、受上限限制的请求数（读详情与搜索）。
func (u *roundUsage) limited(site string) int {
	k := strings.ToLower(site)
	a, b := u.used[k], u.added[k]
	return a.reads + a.searches + b.reads + b.searches
}

func (u *roundUsage) add(site string, reads, downloads, searches int) {
	k := strings.ToLower(site)
	c := u.added[k]
	c.reads, c.downloads, c.searches = c.reads+reads, c.downloads+downloads, c.searches+searches
	u.added[k] = c
}

// saveUsage 把这一轮新用的加进用量表，再删掉 48 小时以前的。出错只记日志。
func (s *Service) saveUsage(ctx context.Context, u *roundUsage, now time.Time) {
	db := s.cfg.DB.WithContext(context.WithoutCancel(ctx))
	for site, c := range u.added {
		if c == (usageCount{}) {
			continue
		}
		row := models.FreeWatchUsage{SiteName: site, Hour: u.hour, Reads: c.reads, Downloads: c.downloads, Searches: c.searches}
		err := db.Clauses(clause.OnConflict{
			Columns: []clause.Column{{Name: "site_name"}, {Name: "hour"}},
			DoUpdates: clause.Assignments(map[string]any{
				"reads":     gorm.Expr("reads + ?", c.reads),
				"downloads": gorm.Expr("downloads + ?", c.downloads),
				"searches":  gorm.Expr("searches + ?", c.searches),
			}),
		}).Create(&row).Error
		if err != nil {
			s.cfg.Logger.Warnf("[等免费] 保存 %s 的请求用量失败: %v", site, err)
		}
	}
	if err := db.Where("hour < ?", usageHour(now.Add(-usageKeep))).Delete(&models.FreeWatchUsage{}).Error; err != nil {
		s.cfg.Logger.Warnf("[等免费] 清理请求用量失败: %v", err)
	}
	clear(u.added)
}
