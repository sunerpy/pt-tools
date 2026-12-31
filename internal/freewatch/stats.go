package freewatch

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/sunerpy/pt-tools/models"
)

// StatsDays 是转化统计能选的天数。
var StatsDays = []int{7, 30, 90}

// FunnelCounts 是一组记录后来怎样了（#935 P2）。
type FunnelCounts struct {
	Registered int `json:"registered"`
	// BecameFree 是登记以后读到过免费的（P2 以前的记录没有记，统计从升级以后才完整）
	BecameFree int `json:"became_free"`
	Pushed     int `json:"pushed"`
	Duplicate  int `json:"duplicate"`
	Elsewhere  int `json:"elsewhere"`
	Expired    int `json:"expired"`
	Canceled   int `json:"canceled"`
	Blocked    int `json:"blocked"`
	Failed     int `json:"failed"`
	// Replaced 是被搜索订阅换成新版本的（#935 P3）
	Replaced int `json:"replaced"`
	Watching int `json:"watching"`
}

// SourceStats 是一种登记来源的转化。
type SourceStats struct {
	Source     string `json:"source"`
	Registered int    `json:"registered"`
	BecameFree int    `json:"became_free"`
	Pushed     int    `json:"pushed"`
}

// SiteStats 是一个站点的转化与请求：RequestsThisHour 是这一小时（从整点起）读详情与搜索的次数（受每小时上限限制），
// Requests24h 是最近 24 小时的全部请求（含下种子）。
type SiteStats struct {
	Site             string `json:"site"`
	Registered       int    `json:"registered"`
	BecameFree       int    `json:"became_free"`
	Pushed           int    `json:"pushed"`
	RequestsThisHour int    `json:"requests_this_hour"`
	Requests24h      int    `json:"requests_24h"`
}

// UsageRow 是用量表的一行。
type UsageRow struct {
	Site      string `json:"site"`
	Hour      int64  `json:"hour"`
	Reads     int    `json:"reads"`
	Downloads int    `json:"downloads"`
	Searches  int    `json:"searches"`
}

// Stats 是最近几天登记的等免费后来怎样了，以及各站点的请求用量。
type Stats struct {
	Days    int           `json:"days"`
	Total   FunnelCounts  `json:"total"`
	Sources []SourceStats `json:"sources"`
	Sites   []SiteStats   `json:"sites"`
	// WaitHoursMedian 是从登记到第一次读到免费的小时数的中位数（没有变免费的时为 0）
	WaitHoursMedian    float64    `json:"wait_hours_median"`
	SiteHourlyRequests int        `json:"site_hourly_requests"`
	Usage              []UsageRow `json:"usage"`
}

// Stats 算最近 days 天（按登记时间）登记的记录的转化，以及最近 24 小时的请求用量。days 只能是 7、30、90。
func (s *Service) Stats(ctx context.Context, days int) (*Stats, error) {
	if !slices.Contains(StatsDays, days) {
		return nil, fmt.Errorf("%w: 天数只能是 7、30 或 90", ErrInvalid)
	}
	now := s.cfg.Now()
	db := s.cfg.DB.WithContext(ctx)
	var rows []models.FreeWatch
	if err := db.Select("id", "site_name", "status", "end_reason", "source", "first_free_at", "created_at").
		Where("julianday(created_at) >= julianday(?)", now.Add(-time.Duration(days)*24*time.Hour)).Find(&rows).Error; err != nil {
		return nil, fmt.Errorf("读取等免费失败: %w", err)
	}
	out := &Stats{Days: days, SiteHourlyRequests: s.Settings(ctx).SiteHourlyRequests, Sources: []SourceStats{}, Sites: []SiteStats{}, Usage: []UsageRow{}}
	sources := map[string]*SourceStats{}
	sites := map[string]*SiteStats{}
	var waits []float64
	for _, w := range rows {
		src := SourceOf(w)
		if sources[src] == nil {
			sources[src] = &SourceStats{Source: src}
		}
		site := strings.ToLower(w.SiteName)
		if sites[site] == nil {
			sites[site] = &SiteStats{Site: site}
		}
		free := w.FirstFreeAt != nil
		pushed := EndReasonOf(w) == models.FreeWatchEndPushed
		t := &out.Total
		t.Registered++
		sources[src].Registered++
		sites[site].Registered++
		if free {
			t.BecameFree++
			sources[src].BecameFree++
			sites[site].BecameFree++
			waits = append(waits, w.FirstFreeAt.Sub(w.CreatedAt).Hours())
		}
		if pushed {
			sources[src].Pushed++
			sites[site].Pushed++
		}
		switch EndReasonOf(w) {
		case models.FreeWatchEndPushed:
			t.Pushed++
		case models.FreeWatchEndDuplicate:
			t.Duplicate++
		case models.FreeWatchEndElsewhere:
			t.Elsewhere++
		case models.FreeWatchEndExpired:
			t.Expired++
		case models.FreeWatchEndUser:
			t.Canceled++
		case models.FreeWatchEndBlocked:
			t.Blocked++
		case models.FreeWatchEndFailed:
			t.Failed++
		case models.FreeWatchEndReplaced:
			t.Replaced++
		default:
			if w.Status == models.FreeWatchWatching {
				t.Watching++
			}
		}
	}
	out.WaitHoursMedian = median(waits)

	var usage []models.FreeWatchUsage
	if err := db.Where("hour >= ?", usageHour(now.Add(-23*time.Hour))).Order("hour, site_name").Find(&usage).Error; err != nil {
		s.cfg.Logger.Warnf("[等免费] 读取请求用量失败: %v", err)
	}
	thisHour := usageHour(now)
	for _, u := range usage {
		out.Usage = append(out.Usage, UsageRow{Site: u.SiteName, Hour: u.Hour, Reads: u.Reads, Downloads: u.Downloads, Searches: u.Searches})
		if sites[u.SiteName] == nil {
			sites[u.SiteName] = &SiteStats{Site: u.SiteName}
		}
		sites[u.SiteName].Requests24h += u.Reads + u.Downloads + u.Searches
		if u.Hour == thisHour {
			sites[u.SiteName].RequestsThisHour += u.Reads + u.Searches
		}
	}
	for _, src := range []string{SourceManual, SourceBatch, SourceApp} {
		if v := sources[src]; v != nil {
			out.Sources = append(out.Sources, *v)
			delete(sources, src)
		}
	}
	for _, k := range slices.Sorted(maps.Keys(sources)) {
		out.Sources = append(out.Sources, *sources[k])
	}
	for _, k := range slices.Sorted(maps.Keys(sites)) {
		out.Sites = append(out.Sites, *sites[k])
	}
	return out, nil
}

// median 是中位数（偶数个时取中间两个的平均），保留一位小数；空时为 0。
func median(v []float64) float64 {
	if len(v) == 0 {
		return 0
	}
	slices.Sort(v)
	m := v[len(v)/2]
	if len(v)%2 == 0 {
		m = (v[len(v)/2-1] + v[len(v)/2]) / 2
	}
	return float64(int64(m*10+0.5)) / 10
}
