package freewatch

import (
	"context"
	"errors"
	"fmt"
	"math"
	"time"

	"gorm.io/gorm/clause"

	"github.com/sunerpy/pt-tools/models"
)

// 设置的默认值与范围（#935 P2）。MaxWatching、MaxDays、DefaultDays、NotFreeRetry 是默认值，实际按 Settings 算。
const (
	// DefaultSiteHourlyRequests 是每个站点每小时最多读几次详情的默认值：等于以前的每 5 分钟每站 10 个
	DefaultSiteHourlyRequests = 120
	// DefaultTick 是后台多久跑一轮
	DefaultTick = 5 * time.Minute
)

// Range 是一项设置能填的范围（含两端）。
type Range [2]int

// SettingLimits 是各项设置的范围。
var SettingLimits = struct {
	MaxWatching        Range `json:"max_watching"`
	MaxDays            Range `json:"max_days"`
	DefaultDays        Range `json:"default_days"`
	SiteHourlyRequests Range `json:"site_hourly_requests"`
	RecheckMinutes     Range `json:"recheck_minutes"`
}{
	// 最长等一年：馒头这类站点的站免一个月不一定能凑够；默认天数另外不超过最长天数
	MaxWatching: Range{1, 2000}, MaxDays: Range{1, 365}, DefaultDays: Range{1, 365}, SiteHourlyRequests: Range{10, 600},
	RecheckMinutes: Range{10, 1440},
}

// Settings 是等免费现在的设置（没有改过的项是默认值）。
type Settings struct {
	MaxWatching int `json:"max_watching"`
	MaxDays     int `json:"max_days"`
	// DefaultWaitDays 是登记时不填天数用几天（不超过 MaxDays，见 DefaultDays）
	DefaultWaitDays    int `json:"default_days"`
	SiteHourlyRequests int `json:"site_hourly_requests"`
	RecheckMinutes     int `json:"recheck_minutes"`
}

// DefaultSettings 是没有改过时的设置。
func DefaultSettings() Settings {
	return Settings{
		MaxWatching: MaxWatching, MaxDays: MaxDays, DefaultWaitDays: DefaultDays, SiteHourlyRequests: DefaultSiteHourlyRequests,
		RecheckMinutes: int(NotFreeRetry / time.Minute),
	}
}

// DefaultDays 是新建时不填天数用几天：设置里的默认等待天数（没设时 7 天），不超过最长天数。
func (st Settings) DefaultDays() int {
	d := st.DefaultWaitDays
	if d <= 0 {
		d = DefaultDays
	}
	return min(d, st.MaxDays)
}

// Recheck 是还没免费时隔多久再看（抖动以前）。
func (st Settings) Recheck() time.Duration { return time.Duration(st.RecheckMinutes) * time.Minute }

// RoundSlice 是每一轮每个站点最多读几次详情：每小时上限按轮次摊开（向上取整），tick 是一轮的间隔。
func (st Settings) RoundSlice(tick time.Duration) int {
	if tick <= 0 {
		tick = DefaultTick
	}
	return max(int(math.Ceil(float64(st.SiteHourlyRequests)*float64(tick)/float64(time.Hour))), 1)
}

// Settings 读等免费的设置：没有设置、某一项是 0 时用默认值；读不出来时也用默认值（记日志），不挡登记与检查。
func (s *Service) Settings(ctx context.Context) Settings {
	st := DefaultSettings()
	var row models.FreeWatchSetting
	if err := s.cfg.DB.WithContext(ctx).Where("id = ?", 1).Limit(1).Find(&row).Error; err != nil {
		s.cfg.Logger.Warnf("[等免费] 读取设置失败，按默认值: %v", err)
		return st
	}
	if row.MaxWatching > 0 {
		st.MaxWatching = row.MaxWatching
	}
	if row.MaxDays > 0 {
		st.MaxDays = row.MaxDays
	}
	if row.DefaultDays > 0 {
		st.DefaultWaitDays = row.DefaultDays
	}
	st.DefaultWaitDays = st.DefaultDays()
	if row.SiteHourlyRequests > 0 {
		st.SiteHourlyRequests = row.SiteHourlyRequests
	}
	if row.RecheckMinutes > 0 {
		st.RecheckMinutes = row.RecheckMinutes
	}
	return st
}

// SettingsUpdate 是改设置：只改带了的项。
type SettingsUpdate struct {
	MaxWatching        *int `json:"max_watching"`
	MaxDays            *int `json:"max_days"`
	DefaultDays        *int `json:"default_days"`
	SiteHourlyRequests *int `json:"site_hourly_requests"`
	RecheckMinutes     *int `json:"recheck_minutes"`
}

// SaveSettings 改等免费的设置，返回改好以后的样子。越界时返回 ErrInvalid。改小在等的条数、最长天数不影响已有的记录。
// 默认等待天数不能超过最长等待天数：一起带了、比它大时报错；只把最长天数改小时，默认天数跟着改成最长天数。
func (s *Service) SaveSettings(ctx context.Context, up SettingsUpdate) (Settings, error) {
	check := func(name string, v *int, r Range) error {
		if v != nil && (*v < r[0] || *v > r[1]) {
			return fmt.Errorf("%w: %s 要在 %d 到 %d 之间", ErrInvalid, name, r[0], r[1])
		}
		return nil
	}
	if err := errors.Join(
		check("最多同时在等", up.MaxWatching, SettingLimits.MaxWatching),
		check("最长等待天数", up.MaxDays, SettingLimits.MaxDays),
		check("默认等待天数", up.DefaultDays, SettingLimits.DefaultDays),
		check("每站每小时请求上限", up.SiteHourlyRequests, SettingLimits.SiteHourlyRequests),
		check("复查间隔（分钟）", up.RecheckMinutes, SettingLimits.RecheckMinutes),
	); err != nil {
		return Settings{}, err
	}
	st := s.Settings(ctx)
	if up.MaxWatching != nil {
		st.MaxWatching = *up.MaxWatching
	}
	if up.MaxDays != nil {
		st.MaxDays = *up.MaxDays
	}
	if up.DefaultDays != nil {
		if *up.DefaultDays > st.MaxDays {
			return Settings{}, fmt.Errorf("%w: 默认等待天数不能超过最长等待天数（%d 天）", ErrInvalid, st.MaxDays)
		}
		st.DefaultWaitDays = *up.DefaultDays
	}
	st.DefaultWaitDays = st.DefaultDays()
	if up.SiteHourlyRequests != nil {
		st.SiteHourlyRequests = *up.SiteHourlyRequests
	}
	if up.RecheckMinutes != nil {
		st.RecheckMinutes = *up.RecheckMinutes
	}
	row := models.FreeWatchSetting{
		ID: 1, MaxWatching: st.MaxWatching, MaxDays: st.MaxDays, DefaultDays: st.DefaultWaitDays,
		SiteHourlyRequests: st.SiteHourlyRequests, RecheckMinutes: st.RecheckMinutes, UpdatedAt: s.cfg.Now(),
	}
	err := s.cfg.DB.WithContext(ctx).Clauses(clause.OnConflict{
		Columns: []clause.Column{{Name: "id"}},
		DoUpdates: clause.AssignmentColumns([]string{
			"max_watching", "max_days", "default_days", "site_hourly_requests", "recheck_minutes", "updated_at",
		}),
	}).Create(&row).Error
	if err != nil {
		return Settings{}, fmt.Errorf("保存等免费设置失败: %w", err)
	}
	return st, nil
}
