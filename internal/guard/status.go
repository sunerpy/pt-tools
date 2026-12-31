package guard

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/sunerpy/pt-tools/core"
	"github.com/sunerpy/pt-tools/models"
)

// 状态、有下载入口的站点、保留期清理。

// Retention 是样本与台账标记的保留期：样本 7 天；台账里 7 天没再见到的种子删除；累计值一直留着。
const Retention = 7 * 24 * time.Hour

// statusSampleWindow 是状态接口给出的样本走势的时长，statusSampleMax 是每个站点最多给几个点。
const (
	statusSampleWindow = 72 * time.Hour
	statusSampleMax    = 100
)

// Entrances 是一个站点的下载入口：启用的刷流任务、RSS、在等的等免费、在追的订阅。
type Entrances struct {
	Brush         int `json:"brush"`
	RSS           int `json:"rss"`
	FreeWatch     int `json:"free_watch"`
	Subscriptions int `json:"subscriptions"`
}

// Any 报告有没有下载入口。
func (e Entrances) Any() bool { return e.Brush+e.RSS+e.FreeWatch+e.Subscriptions > 0 }

// stoppedText 是「停了哪些入口」的一句话。
func (e Entrances) stoppedText() string {
	var parts []string
	if e.Brush > 0 {
		parts = append(parts, fmt.Sprintf("刷流（%d 个任务）", e.Brush))
	}
	if e.RSS > 0 {
		parts = append(parts, fmt.Sprintf("RSS（%d 条）", e.RSS))
	}
	if e.FreeWatch > 0 {
		parts = append(parts, fmt.Sprintf("等免费（%d 条）", e.FreeWatch))
	}
	if e.Subscriptions > 0 {
		parts = append(parts, fmt.Sprintf("订阅（%d 个）", e.Subscriptions))
	}
	parts = append(parts, "网页、App、MCP、AI 助手与 qB 兼容入口的推送、下载器页面添加")
	return strings.Join(parts, "、")
}

// enabledSites 是启用的站点（小写）与其中关掉了保护的。
func (g *Guard) enabledSites(ctx context.Context) (map[string]bool, map[string]bool, error) {
	var rows []models.SiteSetting
	if err := g.cfg.DB.WithContext(ctx).Select("id", "name", "enabled", "ratio_guard_disabled").Find(&rows).Error; err != nil {
		return nil, nil, fmt.Errorf("读取站点失败: %w", err)
	}
	enabled, disabled := map[string]bool{}, map[string]bool{}
	for _, r := range rows {
		name := normSite(r.Name)
		if r.Enabled {
			enabled[name] = true
		}
		if r.RatioGuardDisabled {
			disabled[name] = true
		}
	}
	return enabled, disabled, nil
}

// entrances 数各站点的下载入口。订阅没限定站点时算进全部启用的站点。
func (g *Guard) entrances(ctx context.Context, enabled map[string]bool) (map[string]*Entrances, error) {
	db := g.cfg.DB.WithContext(ctx)
	out := map[string]*Entrances{}
	get := func(site string) *Entrances {
		site = normSite(site)
		e := out[site]
		if e == nil {
			e = &Entrances{}
			out[site] = e
		}
		return e
	}
	var brush []string
	if err := db.Model(&models.BrushTask{}).Where("enabled = ?", true).Pluck("site_name", &brush).Error; err != nil {
		return nil, fmt.Errorf("读取刷流任务失败: %w", err)
	}
	for _, s := range brush {
		get(s).Brush++
	}
	type rssRow struct{ Name string }
	var rss []rssRow
	if err := db.Table("rss_subscriptions AS r").Select("s.name AS name").
		Joins("JOIN site_settings AS s ON s.id = r.site_id").
		Where("r.is_example = ? AND r.url <> ''", false).Scan(&rss).Error; err != nil {
		return nil, fmt.Errorf("读取 RSS 失败: %w", err)
	}
	for _, r := range rss {
		get(r.Name).RSS++
	}
	if db.Migrator().HasTable(&models.FreeWatch{}) {
		var fw []string
		if err := db.Model(&models.FreeWatch{}).Where("status = ?", models.FreeWatchWatching).Pluck("site_name", &fw).Error; err != nil {
			return nil, fmt.Errorf("读取等免费失败: %w", err)
		}
		for _, s := range fw {
			get(s).FreeWatch++
		}
	}
	if db.Migrator().HasTable(&models.MediaSubscription{}) {
		var subs []string
		if err := db.Model(&models.MediaSubscription{}).Where("status = ?", models.MediaSubActive).Pluck("sites", &subs).Error; err != nil {
			return nil, fmt.Errorf("读取订阅失败: %w", err)
		}
		for _, raw := range subs {
			var sites []string
			if strings.TrimSpace(raw) != "" {
				_ = json.Unmarshal([]byte(raw), &sites)
			}
			if len(sites) == 0 {
				for s := range enabled {
					get(s).Subscriptions++
				}
				continue
			}
			for _, s := range sites {
				get(s).Subscriptions++
			}
		}
	}
	return out, nil
}

// ActiveSites 是要按间隔刷新用户信息并检测的站点：启用、没关掉保护、有下载入口（启用的刷流任务、RSS、等免费、订阅）。
func (g *Guard) ActiveSites(ctx context.Context) ([]string, error) {
	if g == nil {
		return nil, nil
	}
	enabled, disabled, err := g.enabledSites(ctx)
	if err != nil {
		return nil, err
	}
	ent, err := g.entrances(ctx, enabled)
	if err != nil {
		return nil, err
	}
	var out []string
	for site, e := range ent {
		if enabled[site] && !disabled[site] && e.Any() {
			out = append(out, site)
		}
	}
	slices.Sort(out)
	return out, nil
}

// LastSampleAt 是站点最近一个样本的时间（没有样本时 ok 为假）。监控据此判断要不要刷新。
func (g *Guard) LastSampleAt(ctx context.Context, site string) (time.Time, bool) {
	if g == nil {
		return time.Time{}, false
	}
	var s models.RatioGuardSample
	if err := g.cfg.DB.WithContext(ctx).Where("site = ?", normSite(site)).Order("id DESC").Limit(1).Find(&s).Error; err != nil || s.ID == 0 {
		return time.Time{}, false
	}
	return s.At.UTC(), true
}

// Prune 删掉 7 天以前的样本、7 天没再见到的台账标记，以及 7 天以前就结束了的暂停表行（resumed、gone、user_resumed、kept）。
func (g *Guard) Prune(ctx context.Context) error {
	if g == nil {
		return nil
	}
	cut := g.now().Add(-Retention)
	db := g.cfg.DB.WithContext(ctx)
	if err := db.Where("at < ?", cut).Delete(&models.RatioGuardSample{}).Error; err != nil {
		return fmt.Errorf("清理样本失败: %w", err)
	}
	if err := db.Where("seen_at < ?", cut).Delete(&models.RatioGuardTorrentMark{}).Error; err != nil {
		return fmt.Errorf("清理台账失败: %w", err)
	}
	var done []models.RatioGuardPaused
	if err := db.Select("id", "updated_at").Where("state IN ?", []string{
		models.RatioGuardRowResumed, models.RatioGuardRowGone, models.RatioGuardRowUserResumed, models.RatioGuardRowKept,
	}).Find(&done).Error; err != nil {
		return fmt.Errorf("读取暂停表失败: %w", err)
	}
	var ids []uint
	for _, r := range done {
		if r.UpdatedAt.Before(cut) {
			ids = append(ids, r.ID)
		}
	}
	if len(ids) > 0 {
		if err := db.Where("id IN ?", ids).Delete(&models.RatioGuardPaused{}).Error; err != nil {
			return fmt.Errorf("清理暂停表失败: %w", err)
		}
	}
	return nil
}

// SamplePoint 是走势里的一个点。
type SamplePoint struct {
	At             time.Time `json:"at"`
	SiteUploaded   int64     `json:"site_uploaded"`
	SiteDownloaded int64     `json:"site_downloaded"`
	PTBillable     int64     `json:"pt_billable"`
	PTFree         int64     `json:"pt_free"`
	Partial        bool      `json:"partial,omitempty"`
}

// SiteStatus 是一个站点的保护状态。
type SiteStatus struct {
	Site string `json:"site"`
	Name string `json:"name"`
	// State 是 ok 或 tripped
	State  string `json:"state"`
	Signal string `json:"signal,omitempty"`
	// SignalLabel 是信号的中文名
	SignalLabel string     `json:"signal_label,omitempty"`
	Reason      string     `json:"reason,omitempty"`
	Metrics     *Metrics   `json:"metrics,omitempty"`
	TrippedAt   *time.Time `json:"tripped_at,omitempty"`
	ResumedAt   *time.Time `json:"resumed_at,omitempty"`
	ResumedBy   string     `json:"resumed_by,omitempty"`
	// Disabled 是站点设置里关掉了保护；Active 是有下载入口（按间隔刷新、检测）
	Disabled  bool      `json:"disabled"`
	Active    bool      `json:"active"`
	Entrances Entrances `json:"entrances"`
	// Paused 是保护暂停、确认暂停的种子数，PausePending 是还没暂停成的，ResumePending 是还没开始成的
	Paused        int           `json:"paused"`
	PausePending  int           `json:"pause_pending"`
	ResumePending int           `json:"resume_pending"`
	LastSampleAt  *time.Time    `json:"last_sample_at,omitempty"`
	LastCheck     *Check        `json:"last_check,omitempty"`
	Samples       []SamplePoint `json:"samples"`
}

// StatusView 是 GET /api/ratio-guard 的内容：设置、已触发的站点数与各站点的状态（已触发的在前）。
type StatusView struct {
	Settings core.RatioGuardSettings `json:"settings"`
	Tripped  int                     `json:"tripped"`
	Sites    []SiteStatus            `json:"sites"`
}

// Status 是各站点的状态与最近的样本走势：列出启用的站点与有状态记录的站点。
func (g *Guard) Status(ctx context.Context) (StatusView, error) {
	if g == nil {
		return StatusView{}, fmt.Errorf("分享率保护未初始化")
	}
	view := StatusView{Settings: g.settings(), Sites: []SiteStatus{}}
	enabled, disabled, err := g.enabledSites(ctx)
	if err != nil {
		return view, err
	}
	ent, err := g.entrances(ctx, enabled)
	if err != nil {
		return view, err
	}
	db := g.cfg.DB.WithContext(ctx)
	var states []models.RatioGuardState
	if err := db.Find(&states).Error; err != nil {
		return view, fmt.Errorf("读取分享率保护状态失败: %w", err)
	}
	stateBy := map[string]models.RatioGuardState{}
	sites := map[string]bool{}
	for s := range enabled {
		sites[s] = true
	}
	for _, st := range states {
		site := normSite(st.Site)
		stateBy[site] = st
		if st.State == models.RatioGuardTripped {
			sites[site] = true
		}
	}
	type cnt struct {
		Site  string
		State string
		N     int
	}
	var counts []cnt
	if err := db.Model(&models.RatioGuardPaused{}).Select("site, state, count(*) as n").Group("site, state").Scan(&counts).Error; err != nil {
		return view, fmt.Errorf("读取暂停表失败: %w", err)
	}
	var samples []models.RatioGuardSample
	if err := db.Where("at >= ?", g.now().Add(-statusSampleWindow)).Order("id").Find(&samples).Error; err != nil {
		return view, fmt.Errorf("读取样本失败: %w", err)
	}
	sampleBy := map[string][]SamplePoint{}
	for _, s := range samples {
		site := normSite(s.Site)
		sampleBy[site] = append(sampleBy[site], SamplePoint{
			At: s.At.UTC(), SiteUploaded: s.SiteUploaded, SiteDownloaded: s.SiteDownloaded,
			PTBillable: s.PTBillableCum, PTFree: s.PTFreeCum, Partial: s.LedgerPartial,
		})
	}
	for site := range sites {
		st := SiteStatus{Site: site, Name: DisplayName(site), State: models.RatioGuardOK, Disabled: disabled[site], Samples: []SamplePoint{}}
		if e := ent[site]; e != nil {
			st.Entrances = *e
		}
		st.Active = enabled[site] && !disabled[site] && st.Entrances.Any()
		if row, ok := stateBy[site]; ok {
			st.State = row.State
			if row.State == models.RatioGuardTripped {
				st.Signal, st.SignalLabel, st.Reason, st.TrippedAt = row.Signal, SignalLabel(row.Signal), row.Reason, utcPtr(row.TrippedAt)
				if row.Metrics != "" {
					var m Metrics
					if json.Unmarshal([]byte(row.Metrics), &m) == nil {
						st.Metrics = &m
					}
				}
			}
			st.ResumedAt, st.ResumedBy = utcPtr(row.ResumedAt), row.ResumedBy
		}
		for _, c := range counts {
			if normSite(c.Site) != site {
				continue
			}
			switch c.State {
			case models.RatioGuardRowPaused:
				st.Paused = c.N
			case models.RatioGuardRowPausing:
				st.PausePending = c.N
			case models.RatioGuardRowResuming:
				st.ResumePending = c.N
			}
		}
		if pts := sampleBy[site]; len(pts) > 0 {
			if len(pts) > statusSampleMax {
				pts = pts[len(pts)-statusSampleMax:]
			}
			st.Samples = pts
			last := pts[len(pts)-1].At
			st.LastSampleAt = &last
		}
		if c, ok := g.check(site); ok {
			st.LastCheck = &c
		}
		if st.State == models.RatioGuardTripped {
			view.Tripped++
		}
		view.Sites = append(view.Sites, st)
	}
	sort.SliceStable(view.Sites, func(i, j int) bool {
		a, b := view.Sites[i], view.Sites[j]
		if (a.State == models.RatioGuardTripped) != (b.State == models.RatioGuardTripped) {
			return a.State == models.RatioGuardTripped
		}
		return a.Site < b.Site
	})
	return view, nil
}

func utcPtr(t *time.Time) *time.Time {
	if t == nil {
		return nil
	}
	u := t.UTC()
	return &u
}

func sortTrips(list []TripInfo) {
	sort.Slice(list, func(i, j int) bool { return list[i].Site < list[j].Site })
}
