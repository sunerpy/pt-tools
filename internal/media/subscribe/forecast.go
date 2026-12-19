package subscribe

import (
	"context"
	"math"
	"slices"
	"time"

	"gorm.io/gorm/clause"

	"github.com/sunerpy/pt-tools/models"
)

// 按前几集的发布时间预测下一集什么时候出现（只用于按播出时间搜索的追剧）：每一集第一次推送时记一个样本
// （站点上的发布时间减播出时刻，见 recordRelease）；取最近 forecastSamples 个样本的第 20 到第 80 百分位作为窗口，
// 窗口里每 probeEvery 搜一次（窗口长时放宽到一集最多 probeMax 次），窗口过了回到原来的「播出后 2 小时、没找到隔 6 小时」。
// 一天播两集的按当天第几集分开算。样本少于 2 个不预测。2026-12 E25、E26 都是手动提前搜的：WEB 版常在播出后
// 一小时左右就有，原来要等到播出后 2 小时。搜索仍走每个站点的排队（HDSky 61 秒一次）。
const (
	forecastSamples   = 6
	forecastMinWindow = 30 * time.Minute
	forecastMaxWindow = 6 * time.Hour
	probeEvery        = 10 * time.Minute
	probeMax          = 12
	// probeFloor 是窗口里下次搜索最早在多久以后（窗口外仍按 minNextSearch）
	probeFloor = 5 * time.Minute
	// 发布时间早于播出 3 天、晚于现在的不可信（站点时区写错之类），用 pt-tools 看到它的时间；偏得更多的不记
	sampleEarliest = -3 * 24 * time.Hour
	sampleLatest   = 7 * 24 * time.Hour
)

// releaseWindow 是「播出后多久出现」的预测：From 到 To（相对播出时刻，WEB 版早于电视台时是负的），N 是用了几个样本。
type releaseWindow struct {
	From, To time.Duration
	N        int
}

// releaseForecast 是一个追剧的预测，按当天第几集（0 起）分开；样本不够的不在里面。
type releaseForecast map[int]releaseWindow

// forecastOf 按样本算预测：每个「当天第几集」取集号最新的 forecastSamples 个。
func forecastOf(samples []models.MediaReleaseSample) releaseForecast {
	groups := map[int][]models.MediaReleaseSample{}
	for _, s := range samples {
		groups[s.DayIndex] = append(groups[s.DayIndex], s)
	}
	out := releaseForecast{}
	for day, g := range groups {
		slices.SortFunc(g, func(a, b models.MediaReleaseSample) int { return b.Episode - a.Episode })
		g = g[:min(len(g), forecastSamples)]
		if len(g) < 2 {
			continue
		}
		offs := make([]float64, len(g))
		for i, s := range g {
			offs[i] = float64(s.OffsetSeconds)
		}
		slices.Sort(offs)
		from, to := percentile(offs, 0.2), percentile(offs, 0.8)
		w := releaseWindow{From: time.Duration(from) * time.Second, To: time.Duration(to) * time.Second, N: len(g)}
		if d := w.To - w.From; d < forecastMinWindow {
			mid := w.From + d/2
			w.From, w.To = mid-forecastMinWindow/2, mid+forecastMinWindow/2
		} else if d > forecastMaxWindow {
			w.To = w.From + forecastMaxWindow
		}
		w.From, w.To = w.From.Round(time.Minute), w.To.Round(time.Minute)
		out[day] = w
	}
	return out
}

// percentile 是排好序的 xs 的第 p 百分位（线性插值）。
func percentile(xs []float64, p float64) float64 {
	pos := p * float64(len(xs)-1)
	lo := int(math.Floor(pos))
	hi := min(lo+1, len(xs)-1)
	return xs[lo] + (xs[hi]-xs[lo])*(pos-float64(lo))
}

// dayIndex 是第 n 集是播出当天的第几集（0 起）：同一天播出、集号更小的有几集。不知道播出日期时是 0。
func (l *ledger) dayIndex(n int) int {
	row := l.row(n)
	if row == nil || row.AirDate == "" {
		return 0
	}
	k := 0
	for _, r := range l.rows {
		if r.AirDate == row.AirDate && r.Episode < n {
			k++
		}
	}
	return k
}

// probeIn 是窗口里每隔多久搜一次：probeEvery，窗口长时放宽到一集最多 probeMax 次。
func (w releaseWindow) probeIn() time.Duration {
	return max(probeEvery, (w.To-w.From)/probeMax)
}

// forecastFor 读一个追剧的预测；不是按播出时间的剧集、读不到时为空。
func (s *Service) forecastFor(ctx context.Context, sub *models.MediaSubscription) releaseForecast {
	if sub.MediaType != models.MediaKindTV || sub.ScheduleKind != models.MediaScheduleAirtime {
		return nil
	}
	var rows []models.MediaReleaseSample
	if err := s.cfg.DB.WithContext(ctx).Where("subscription_id = ?", sub.ID).Find(&rows).Error; err != nil {
		s.cfg.Logger.Debugf("[订阅] 读取「%s」的发布时间样本失败: %v", subTitle(sub), err)
		return nil
	}
	return forecastOf(rows)
}

// withForecast 把预测带进台账（按播出时间排下次搜索时用，见 airtimeNext），返回同一个台账。
func (s *Service) withForecast(ctx context.Context, sub *models.MediaSubscription, lg *ledger) *ledger {
	if lg != nil {
		lg.forecast = s.forecastFor(ctx, sub)
	}
	return lg
}

// recordRelease 记下推送的种子里每一集第一次出现的时间（见本文件开头）。只记按播出时间搜索的追剧、单集或几集的种子
// （整季包不算），再推一次补集的不算。
func (s *Service) recordRelease(ctx context.Context, sub *models.MediaSubscription, o scored) {
	if sub.MediaType != models.MediaKindTV || sub.ScheduleKind != models.MediaScheduleAirtime || o.repush != nil || o.sp.Whole || o.sp.Start <= 0 {
		return
	}
	lg, err := s.ledgerRows(ctx, sub)
	if err != nil {
		return
	}
	now := s.cfg.Now()
	for n := o.sp.Start; n <= max(o.sp.End, o.sp.Start); n++ {
		row := lg.row(n)
		if row == nil {
			continue
		}
		at, ok := airTime(sub, row.AirDate)
		if !ok {
			continue
		}
		seen, fromSite := now, false
		if o.c.Item.UploadedAt > 0 {
			if up := time.Unix(o.c.Item.UploadedAt, 0); !up.Before(at.Add(sampleEarliest)) && !up.After(now.Add(5*time.Minute)) {
				seen, fromSite = up, true
			}
		}
		off := seen.Sub(at)
		if off < sampleEarliest || off > sampleLatest {
			continue
		}
		sample := models.MediaReleaseSample{
			SubscriptionID: sub.ID, Episode: n, DayIndex: lg.dayIndex(n), AiredAt: at, OffsetSeconds: int64(off / time.Second),
			FromSite: fromSite, SiteName: o.c.Site, TorrentID: o.c.Item.ID, CreatedAt: now,
		}
		if err := s.cfg.DB.WithContext(ctx).Clauses(clause.OnConflict{DoNothing: true}).Create(&sample).Error; err != nil {
			s.cfg.Logger.Debugf("[订阅] 记下「%s」第 %d 集的发布时间失败: %v", subTitle(sub), n, err)
		}
	}
}

// ForecastView 是追剧详情里的预测：当天第几集（0 起）、播出后多少分钟到多少分钟、用了几集、窗口里隔几分钟搜一次。
type ForecastView struct {
	DayIndex     int `json:"day_index"`
	FromMinutes  int `json:"from_minutes"`
	ToMinutes    int `json:"to_minutes"`
	Samples      int `json:"samples"`
	ProbeMinutes int `json:"probe_minutes"`
}

// forecastViews 是给详情看的预测（按当天第几集排）。
func forecastViews(fc releaseForecast) []ForecastView {
	out := make([]ForecastView, 0, len(fc))
	for day, w := range fc {
		out = append(out, ForecastView{
			DayIndex: day, FromMinutes: int(w.From / time.Minute), ToMinutes: int(w.To / time.Minute),
			Samples: w.N, ProbeMinutes: int(w.probeIn() / time.Minute),
		})
	}
	slices.SortFunc(out, func(a, b ForecastView) int { return a.DayIndex - b.DayIndex })
	return out
}
