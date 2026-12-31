package core

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/sunerpy/pt-tools/internal/events"
	"github.com/sunerpy/pt-tools/models"
)

func waitConfigChanged(t *testing.T, ch <-chan events.Event, source string) {
	t.Helper()
	select {
	case e := <-ch:
		assert.Equal(t, events.ConfigChanged, e.Type)
		assert.Equal(t, source, e.Source)
	case <-time.After(time.Second):
		t.Fatal("保存以后应发布 ConfigChanged")
	}
}

// 默认开启、两种信号、50 GiB / 15%、24 小时、每小时；保存只写这几列并发布配置变更；保存全局设置不改它们。
func TestRatioGuardSettings_DefaultsAndRoundTrip(t *testing.T) {
	store := newDailyReportStore(t)
	got, err := store.RatioGuardSettings()
	require.NoError(t, err)
	assert.Equal(t, DefaultRatioGuardSettings(), got)
	assert.Equal(t, 24*time.Hour, got.Window())
	assert.Equal(t, time.Hour, got.Interval())
	assert.Equal(t, int64(50)<<30, got.BillableBytes())

	conf := models.NotificationConf{ChannelType: "webhook", Name: "w", Enabled: true}
	require.NoError(t, store.db.DB.Create(&conf).Error)
	_, ch, cancel := events.Subscribe(4)
	defer cancel()
	in := RatioGuardSettings{
		Enabled: true, BillableEnabled: false, BillableGiB: 80, RatioDropEnabled: true, RatioDropPct: 20,
		WindowHours: 48, IntervalMin: 30, ChannelIDs: []uint{conf.ID, conf.ID},
	}
	require.NoError(t, store.SaveRatioGuardSettings(in))
	waitConfigChanged(t, ch, "ratio_guard")
	got, err = store.RatioGuardSettings()
	require.NoError(t, err)
	in.ChannelIDs = []uint{conf.ID}
	assert.Equal(t, in, got)

	require.NoError(t, store.SaveGlobalSettings(models.SettingsGlobal{DownloadDir: t.TempDir(), DefaultIntervalMinutes: 15}))
	got, err = store.RatioGuardSettings()
	require.NoError(t, err)
	assert.Equal(t, in, got, "保存全局设置不改保护的几列")

	// 关掉总开关（两种信号都关也可以）：GORM 不会把 false 换成列默认值
	require.NoError(t, store.SaveRatioGuardSettings(RatioGuardSettings{BillableGiB: 50, RatioDropPct: 15, WindowHours: 24, IntervalMin: 60}))
	got, err = store.RatioGuardSettings()
	require.NoError(t, err)
	assert.False(t, got.Enabled)
	assert.False(t, got.BillableEnabled)
	assert.Equal(t, []uint{}, got.ChannelIDs)
}

func TestSaveRatioGuardSettings_Validation(t *testing.T) {
	store := newDailyReportStore(t)
	base := DefaultRatioGuardSettings()
	for name, mut := range map[string]func(*RatioGuardSettings){
		"阈值太小":       func(s *RatioGuardSettings) { s.BillableGiB = 0.5 },
		"降幅太大":       func(s *RatioGuardSettings) { s.RatioDropPct = 95 },
		"窗口太短":       func(s *RatioGuardSettings) { s.WindowHours = 5 },
		"窗口太长":       func(s *RatioGuardSettings) { s.WindowHours = 73 },
		"间隔太短":       func(s *RatioGuardSettings) { s.IntervalMin = 29 },
		"间隔太长":       func(s *RatioGuardSettings) { s.IntervalMin = 361 },
		"开着却一种信号也不看": func(s *RatioGuardSettings) { s.BillableEnabled, s.RatioDropEnabled = false, false },
		"通道不存在":      func(s *RatioGuardSettings) { s.ChannelIDs = []uint{999} },
	} {
		in := base
		mut(&in)
		assert.ErrorIs(t, store.SaveRatioGuardSettings(in), ErrRatioGuardInvalid, name)
	}

	// 库里存的值超出范围时按默认值读
	require.NoError(t, store.db.DB.Model(&models.SettingsGlobal{}).Where("1 = 1").Updates(map[string]any{
		"ratio_guard_window_h": 1000, "ratio_guard_interval_min": 1, "ratio_guard_billable_gib": -3, "ratio_guard_ratio_drop_pct": 0,
		"ratio_guard_channel_ids": "坏的",
	}).Error)
	got, err := store.RatioGuardSettings()
	require.NoError(t, err)
	assert.Equal(t, DefaultRatioGuardSettings(), got)

	emptyDB, openErr := OpenTestDB(t)
	require.NoError(t, openErr)
	empty := NewConfigStore(emptyDB)
	got, err = empty.RatioGuardSettings()
	require.NoError(t, err)
	assert.Equal(t, DefaultRatioGuardSettings(), got, "全局设置行还不存在时返回默认值")
	assert.ErrorIs(t, empty.SaveRatioGuardSettings(DefaultRatioGuardSettings()), ErrRatioGuardInvalid, "全局设置还没初始化")
}

// 单站开关只写这一列并发布配置变更；站点不存在时报错。
func TestSetSiteRatioGuardDisabled(t *testing.T) {
	store := newDailyReportStore(t)
	require.NoError(t, store.db.DB.Create(&models.SiteSetting{Name: "hdsky", AuthMethod: "cookie", Enabled: true, UploadLimitKBs: 100}).Error)
	_, ch, cancel := events.Subscribe(4)
	defer cancel()
	require.NoError(t, store.SetSiteRatioGuardDisabled("hdsky", true))
	waitConfigChanged(t, ch, "ratio_guard")
	var row models.SiteSetting
	require.NoError(t, store.db.DB.Where("name = ?", "hdsky").First(&row).Error)
	assert.True(t, row.RatioGuardDisabled)
	assert.Equal(t, 100, row.UploadLimitKBs)
	require.NoError(t, store.SetSiteRatioGuardDisabled("hdsky", false))
	require.NoError(t, store.db.DB.Where("name = ?", "hdsky").First(&row).Error)
	assert.False(t, row.RatioGuardDisabled)
	assert.ErrorIs(t, store.SetSiteRatioGuardDisabled("nope", true), ErrRatioGuardInvalid)
}
