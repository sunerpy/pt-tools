package core

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strings"
	"time"

	"gorm.io/gorm"

	"github.com/sunerpy/pt-tools/internal/events"
	"github.com/sunerpy/pt-tools/models"
)

// RatioGuardSettings 是分享率保护的设置（internal/guard 按它检测）。
type RatioGuardSettings struct {
	// Enabled 是总开关：关着时不检测、不触发；已经触发的站点照样要手动恢复
	Enabled bool `json:"enabled"`
	// BillableEnabled、BillableGiB 是「计费下载异常」：窗口内站点计费下载量比 pt-tools 预计的多出这么多 GiB 就触发
	BillableEnabled bool    `json:"billable_enabled"`
	BillableGiB     float64 `json:"billable_gib"`
	// RatioDropEnabled、RatioDropPct 是「分享率异常下降」：扣掉可解释的计费下载以后，分享率比基线低这么多（%）
	// 且有无法解释的计费下载时触发
	RatioDropEnabled bool    `json:"ratio_drop_enabled"`
	RatioDropPct     float64 `json:"ratio_drop_pct"`
	// WindowHours 是比较的窗口（6–72 小时）
	WindowHours int `json:"window_hours"`
	// IntervalMin 是有下载入口的站点多久刷新一次用户信息并检测（30–360 分钟）
	IntervalMin int `json:"interval_min"`
	// ChannelIDs 是触发与恢复的通知发到哪些通道；空表示所有启用的通道
	ChannelIDs []uint `json:"channel_ids"`
}

// 分享率保护的默认值与范围。默认值同时写在 SettingsGlobal 各列的 gorm default 里（已有的安装加列时用它），两处要一致。
const (
	DefaultRatioGuardBillableGiB  = 50.0
	DefaultRatioGuardRatioDropPct = 15.0
	DefaultRatioGuardWindowH      = 24
	DefaultRatioGuardIntervalMin  = 60

	MinRatioGuardWindowH      = 6
	MaxRatioGuardWindowH      = 72
	MinRatioGuardIntervalMin  = 30
	MaxRatioGuardIntervalMin  = 360
	MinRatioGuardBillableGiB  = 1.0
	MaxRatioGuardBillableGiB  = 102400.0
	MinRatioGuardRatioDropPct = 1.0
	MaxRatioGuardRatioDropPct = 90.0
)

// ErrRatioGuardInvalid 标记分享率保护设置的输入有误（与存储故障区分，接口据此回 400）。
var ErrRatioGuardInvalid = errors.New("分享率保护设置有误")

// DefaultRatioGuardSettings 是新装与读不到设置时的默认值：开启、两种信号都看、50 GiB / 15%、24 小时、每小时检测、所有启用的通道。
func DefaultRatioGuardSettings() RatioGuardSettings {
	return RatioGuardSettings{
		Enabled:          true,
		BillableEnabled:  true,
		BillableGiB:      DefaultRatioGuardBillableGiB,
		RatioDropEnabled: true,
		RatioDropPct:     DefaultRatioGuardRatioDropPct,
		WindowHours:      DefaultRatioGuardWindowH,
		IntervalMin:      DefaultRatioGuardIntervalMin,
		ChannelIDs:       []uint{},
	}
}

// Window 是比较的窗口。
func (s RatioGuardSettings) Window() time.Duration { return time.Duration(s.WindowHours) * time.Hour }

// Interval 是检测间隔。
func (s RatioGuardSettings) Interval() time.Duration {
	return time.Duration(s.IntervalMin) * time.Minute
}

// BillableBytes 是计费下载异常的阈值（字节）。
func (s RatioGuardSettings) BillableBytes() int64 {
	return int64(math.Round(s.BillableGiB * float64(1<<30)))
}

var ratioGuardColumns = []string{
	"ratio_guard_enabled", "ratio_guard_billable_enabled", "ratio_guard_billable_gib", "ratio_guard_ratio_drop_enabled",
	"ratio_guard_ratio_drop_pct", "ratio_guard_window_h", "ratio_guard_interval_min", "ratio_guard_channel_ids",
}

// RatioGuardSettings 读出分享率保护的设置；全局设置行还不存在时返回默认值。存的值超出范围的项按默认值。
func (s *ConfigStore) RatioGuardSettings() (RatioGuardSettings, error) {
	out := DefaultRatioGuardSettings()
	var gs models.SettingsGlobal
	err := s.db.DB.Select(ratioGuardColumns).First(&gs).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return out, nil
	}
	if err != nil {
		return out, fmt.Errorf("读取分享率保护设置失败: %w", err)
	}
	out.Enabled = gs.RatioGuardEnabled
	out.BillableEnabled = gs.RatioGuardBillableEnabled
	out.RatioDropEnabled = gs.RatioGuardRatioDropEnabled
	if inRange(gs.RatioGuardBillableGiB, MinRatioGuardBillableGiB, MaxRatioGuardBillableGiB) {
		out.BillableGiB = gs.RatioGuardBillableGiB
	}
	if inRange(gs.RatioGuardRatioDropPct, MinRatioGuardRatioDropPct, MaxRatioGuardRatioDropPct) {
		out.RatioDropPct = gs.RatioGuardRatioDropPct
	}
	if gs.RatioGuardWindowH >= MinRatioGuardWindowH && gs.RatioGuardWindowH <= MaxRatioGuardWindowH {
		out.WindowHours = gs.RatioGuardWindowH
	}
	if gs.RatioGuardIntervalMin >= MinRatioGuardIntervalMin && gs.RatioGuardIntervalMin <= MaxRatioGuardIntervalMin {
		out.IntervalMin = gs.RatioGuardIntervalMin
	}
	out.ChannelIDs = parseChannelIDs(gs.RatioGuardChannelIDs)
	return out, nil
}

func inRange(v, lo, hi float64) bool { return !math.IsNaN(v) && v >= lo && v <= hi }

// ValidateRatioGuardSettings 校验设置：阈值、窗口与间隔在范围内，开启时至少看一种信号。
func ValidateRatioGuardSettings(in RatioGuardSettings) error {
	switch {
	case !inRange(in.BillableGiB, MinRatioGuardBillableGiB, MaxRatioGuardBillableGiB):
		return fmt.Errorf("%w：计费下载异常的阈值应为 %g–%g GiB", ErrRatioGuardInvalid, MinRatioGuardBillableGiB, MaxRatioGuardBillableGiB)
	case !inRange(in.RatioDropPct, MinRatioGuardRatioDropPct, MaxRatioGuardRatioDropPct):
		return fmt.Errorf("%w：分享率下降的阈值应为 %g%%–%g%%", ErrRatioGuardInvalid, MinRatioGuardRatioDropPct, MaxRatioGuardRatioDropPct)
	case in.WindowHours < MinRatioGuardWindowH || in.WindowHours > MaxRatioGuardWindowH:
		return fmt.Errorf("%w：窗口应为 %d–%d 小时", ErrRatioGuardInvalid, MinRatioGuardWindowH, MaxRatioGuardWindowH)
	case in.IntervalMin < MinRatioGuardIntervalMin || in.IntervalMin > MaxRatioGuardIntervalMin:
		return fmt.Errorf("%w：检测间隔应为 %d–%d 分钟", ErrRatioGuardInvalid, MinRatioGuardIntervalMin, MaxRatioGuardIntervalMin)
	case in.Enabled && !in.BillableEnabled && !in.RatioDropEnabled:
		return fmt.Errorf("%w：开启分享率保护时至少要看一种信号", ErrRatioGuardInvalid)
	}
	return nil
}

// SaveRatioGuardSettings 保存分享率保护的设置，只写这几列；选了通知通道时通道都要存在。保存后发布配置变更。
func (s *ConfigStore) SaveRatioGuardSettings(in RatioGuardSettings) error {
	if err := ValidateRatioGuardSettings(in); err != nil {
		return err
	}
	ids := dedupUint(in.ChannelIDs)
	if len(ids) > 0 {
		var n int64
		if err := s.db.DB.Model(&models.NotificationConf{}).Where("id IN ?", ids).Count(&n).Error; err != nil {
			return fmt.Errorf("检查通知通道失败: %w", err)
		}
		if int(n) != len(ids) {
			return fmt.Errorf("%w：选中的通知通道有的已经不存在，请重新选择", ErrRatioGuardInvalid)
		}
	}
	raw, err := json.Marshal(ids)
	if err != nil {
		return err
	}
	var gs models.SettingsGlobal
	if err := s.db.DB.Select("id").First(&gs).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return fmt.Errorf("%w：全局设置尚未初始化，请先保存一次全局设置", ErrRatioGuardInvalid)
		}
		return fmt.Errorf("读取全局设置失败: %w", err)
	}
	if err := s.db.DB.Model(&models.SettingsGlobal{}).Where("id = ?", gs.ID).Updates(map[string]any{
		"ratio_guard_enabled":            in.Enabled,
		"ratio_guard_billable_enabled":   in.BillableEnabled,
		"ratio_guard_billable_gib":       in.BillableGiB,
		"ratio_guard_ratio_drop_enabled": in.RatioDropEnabled,
		"ratio_guard_ratio_drop_pct":     in.RatioDropPct,
		"ratio_guard_window_h":           in.WindowHours,
		"ratio_guard_interval_min":       in.IntervalMin,
		"ratio_guard_channel_ids":        string(raw),
	}).Error; err != nil {
		return fmt.Errorf("保存分享率保护设置失败: %w", err)
	}
	sLogger().Infof("[分享率保护] 设置已更新：开启=%v 计费下载异常=%v(%g GiB) 分享率下降=%v(%g%%) 窗口=%d 小时 间隔=%d 分钟",
		in.Enabled, in.BillableEnabled, in.BillableGiB, in.RatioDropEnabled, in.RatioDropPct, in.WindowHours, in.IntervalMin)
	events.Publish(events.Event{Type: events.ConfigChanged, Version: time.Now().UnixNano(), Source: "ratio_guard", At: time.Now()})
	return nil
}

// SetSiteRatioGuardDisabled 对单个站点关掉或重新打开分享率保护，只写这一列。保存后发布配置变更。
func (s *ConfigStore) SetSiteRatioGuardDisabled(siteName string, disabled bool) error {
	res := s.db.DB.Model(&models.SiteSetting{}).Where("name = ?", strings.TrimSpace(siteName)).Update("ratio_guard_disabled", disabled)
	if res.Error != nil {
		return fmt.Errorf("保存站点的分享率保护开关失败: %w", res.Error)
	}
	if res.RowsAffected == 0 {
		return fmt.Errorf("%w：站点不存在: %s", ErrRatioGuardInvalid, siteName)
	}
	events.Publish(events.Event{Type: events.ConfigChanged, Version: time.Now().UnixNano(), Source: "ratio_guard", At: time.Now()})
	return nil
}
