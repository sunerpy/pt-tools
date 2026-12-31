package subscribe

import (
	"cmp"
	"context"
	"math"
	"slices"
	"time"

	"gorm.io/gorm/clause"

	"github.com/sunerpy/pt-tools/models"
)

// 按前几集的发布时间预测下一集什么时候出现（只用于按播出时间搜索的追剧）：播出日期与当天序号明确时记首个样本
// （站点上的发布时间减播出时刻，见 recordRelease）；取最近 forecastSamples 个样本的第 20 到第 80 百分位作为窗口，
// 窗口里每 probeEvery 搜一次（窗口长时放宽到一集最多 probeMax 次），窗口外的排期见 airtimeNext。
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

// forecastDate 只用 TMDB 给出的有效日期。无效日期与空日期一样，不能作为换天的依据。
func forecastDate(row *models.MediaSubscriptionEpisode) string {
	if row == nil || row.AirDate == "" {
		return ""
	}
	if _, err := time.Parse(time.DateOnly, row.AirDate); err != nil {
		return ""
	}
	return row.AirDate
}

// slotRange 是第 n 集在当天可能的序号范围（0 起）。下限只算明确同日的前几集，包含不追的集。
// 上限再加上相邻的空日期，遇到确定在另一天播出的集就停止。
func (l *ledger) slotRange(n int) (lo, hi int) {
	row := l.row(n)
	if row == nil || n < 1 {
		return 0, -1
	}
	day := forecastDate(row)
	if day == "" {
		return 0, n - 1
	}
	for i := range l.rows {
		r := &l.rows[i]
		if r.Episode >= n {
			break
		}
		if r.AirDate == day {
			lo++
		}
	}
	hi = lo
	for k := n - 1; k > 0; k-- {
		d := forecastDate(l.row(k))
		if d == "" {
			hi++
		} else if d != day {
			break
		}
	}
	return lo, hi
}

// dayIndex 只用于写样本。前面缺少日期、无法确定实际序号时不把推测写入历史。
func (l *ledger) dayIndex(n int) int {
	lo, hi := l.slotRange(n)
	if lo != hi || forecastDate(l.row(n)) == "" {
		return -1
	}
	return lo
}

// nextPairSlot 仅用于排搜索时间。前面连续两次各播两集时，只看紧接着的这一对。
// 不按集号奇偶猜。当天实播三集、前后日期对不上等情形不套用双更。
func (l *ledger) nextPairSlot(n int) (int, bool) {
	// 台账按集号连续排列，只看相邻几集。缺行时不猜双更。
	if l == nil || len(l.rows) == 0 || l.rows[len(l.rows)-1].Episode-l.rows[0].Episode != len(l.rows)-1 {
		return 0, false
	}
	date := func(ep int) string {
		i := ep - l.rows[0].Episode
		if i < 0 || i >= len(l.rows) {
			return ""
		}
		return forecastDate(&l.rows[i])
	}
	for slot := range 2 {
		first := n - slot
		if first < 5 {
			continue
		}
		a, b := date(first-4), date(first-2)
		if a == "" || b <= a || date(first-3) != a || date(first-1) != b {
			continue
		}
		// 需要知道第一对从这里开始。再前一集日期缺失时，可能是同一天的三集。
		if prev := date(first - 5); first > 5 && (prev == "" || prev >= a) {
			continue
		}
		one, two, after := date(first), date(first+1), date(first+2)
		day := cmp.Or(one, two)
		if one != "" && two != "" && one != two {
			continue
		}
		if day != "" && day <= b || after != "" && after <= max(day, b) {
			continue
		}
		return slot, true
	}
	return 0, false
}

// forecastDateFloors 只限制空日期的预测窗口。紧接完整双更的占位集最早从次日算，
// 缺的是第二集时仍可在第一集当天搜。连续占位共用同一下界，不把推测当作播出日期。
func (l *ledger) forecastDateFloors() map[int]string {
	if l == nil || len(l.forecast) == 0 {
		return nil
	}
	var floors map[int]string
	for i := 0; i < len(l.rows); {
		if forecastDate(&l.rows[i]) != "" {
			i++
			continue
		}
		start := i
		i++
		for i < len(l.rows) && forecastDate(&l.rows[i]) == "" {
			i++
		}
		if start == 0 {
			continue
		}
		day := l.rows[start-1].AirDate
		if i < len(l.rows) && l.rows[i].AirDate <= day {
			continue // 空日期之后仍是同一天或日期倒退
		}
		slot, ok := l.nextPairSlot(l.rows[start].Episode)
		if !ok {
			continue
		}
		if slot == 0 {
			last, err := time.Parse(time.DateOnly, day)
			if err != nil {
				continue
			}
			day = last.AddDate(0, 0, 1).Format(time.DateOnly)
		}
		if floors == nil {
			floors = make(map[int]string, i-start)
		}
		for j := start; j < i; j++ {
			floors[l.rows[j].Episode] = day
		}
	}
	return floors
}

// forecastWindows 只返回已有样本算出的窗口，不改日期或集状态。双更节奏不明时覆盖所有
// 可能的序号，按窗口开始时间排序（当天第二集的资源也可能先发布）。
func (l *ledger) forecastWindows(n int) []releaseWindow {
	if l == nil || len(l.forecast) == 0 {
		return nil
	}
	lo, hi := l.slotRange(n)
	if lo < hi {
		if slot, ok := l.nextPairSlot(n); ok && slot >= lo && slot <= hi {
			if w, has := l.forecast[slot]; has {
				return []releaseWindow{w}
			}
		}
	}
	var windows []releaseWindow
	for slot, w := range l.forecast {
		if slot >= lo && slot <= hi {
			windows = append(windows, w)
		}
	}
	slices.SortFunc(windows, func(a, b releaseWindow) int {
		return cmp.Or(cmp.Compare(a.From, b.From), cmp.Compare(a.To, b.To), cmp.Compare(b.N, a.N))
	})
	return windows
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
// （整季包不算），再推一次补集的不算。能核对文件时仅采纳标题和实际下载都包含的集，避免占掉缺集的首个样本。
func (s *Service) recordRelease(ctx context.Context, sub *models.MediaSubscription, o scored, actual ...int) {
	if sub.MediaType != models.MediaKindTV || sub.ScheduleKind != models.MediaScheduleAirtime || o.repush != nil || o.sp.Whole || o.sp.Start <= 0 {
		return
	}
	lg, err := s.ledgerRows(ctx, sub)
	if err != nil {
		return
	}
	now := s.cfg.Now()
	for n := o.sp.Start; n <= max(o.sp.End, o.sp.Start); n++ {
		if len(actual) > 0 && !slices.Contains(actual, n) {
			continue
		}
		row := lg.row(n)
		if row == nil {
			continue
		}
		at, ok := airTime(sub, row.AirDate)
		if !ok {
			continue
		}
		day := lg.dayIndex(n)
		if day < 0 {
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
			SubscriptionID: sub.ID, Episode: n, DayIndex: day, AiredAt: at, OffsetSeconds: int64(off / time.Second),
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
