package scheduler

import (
	"context"
	"encoding/json"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"gorm.io/gorm"

	"github.com/sunerpy/pt-tools/core"
	"github.com/sunerpy/pt-tools/internal/guard"
	"github.com/sunerpy/pt-tools/internal/notify"
	"github.com/sunerpy/pt-tools/internal/sitelogin"
	"github.com/sunerpy/pt-tools/models"
	v2 "github.com/sunerpy/pt-tools/site/v2"
)

type busyLocker struct {
	mu   sync.Mutex
	busy map[string]bool
}

func (l *busyLocker) TryAcquireProbeLock(site string) (func(), bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.busy[site] {
		return nil, false
	}
	return func() {}, true
}

type ratioGuardFixture struct {
	db       *gorm.DB
	g        *guard.Guard
	clock    *sitelogin.FakeClock
	settings core.RatioGuardSettings
	mu       sync.Mutex
	calls    []string
	failing  map[string]bool
	locker   *busyLocker
	mon      *RatioGuardMonitor
}

func newRatioGuardFixture(t *testing.T) *ratioGuardFixture {
	t.Helper()
	tdb, err := core.OpenTestDB(t)
	require.NoError(t, err)
	db := tdb.DB
	require.NoError(t, db.AutoMigrate(&models.ActionAudit{}, &models.NotificationConf{}, &models.MonitorNotificationLog{}))
	for _, name := range []string{"hdsky", "hdtime", "mteam"} {
		require.NoError(t, db.Create(&models.SiteSetting{Name: name, AuthMethod: "cookie", Enabled: true}).Error)
	}
	require.NoError(t, db.Create(&models.BrushTask{Name: "b", Enabled: true, SiteName: "hdsky", DownloaderID: 1}).Error)
	var hdtime models.SiteSetting
	require.NoError(t, db.Where("name = ?", "hdtime").First(&hdtime).Error)
	require.NoError(t, db.Create(&models.RSSSubscription{SiteID: hdtime.ID, Name: "r", URL: "https://hdtime.org/rss", IntervalMinutes: 10}).Error)
	f := &ratioGuardFixture{
		db: db, clock: sitelogin.NewFakeClock(time.Date(2026, 12, 18, 2, 0, 0, 0, time.UTC)),
		settings: core.DefaultRatioGuardSettings(), failing: map[string]bool{}, locker: &busyLocker{busy: map[string]bool{}},
	}
	f.g = guard.New(guard.Config{
		DB: db, Now: f.clock.Now,
		Settings: func() (core.RatioGuardSettings, error) { f.mu.Lock(); defer f.mu.Unlock(); return f.settings, nil },
	})
	f.mon = NewRatioGuardMonitor(RatioGuardMonitorConfig{
		Guard: f.g, Locker: f.locker, Clock: f.clock, Logger: zap.NewNop().Sugar(),
		Refresh: func(ctx context.Context, site string) error {
			f.mu.Lock()
			f.calls = append(f.calls, site)
			fail := f.failing[site]
			f.mu.Unlock()
			if fail {
				return errors.New("站点超时")
			}
			// 同 UserInfoService.FetchAndSave：保存成功以后经 OnSaved 写样本
			f.g.OnUserInfoSaved(ctx, site, v2.UserInfo{Username: "u", Uploaded: 10, Downloaded: 5}, false)
			return nil
		},
	})
	return f
}

func (f *ratioGuardFixture) takeCalls() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := f.calls
	f.calls = nil
	return out
}

// 有下载入口的站点按间隔刷新：到了间隔才刷；正在探测的跳过（下一拍再看）；刷新失败的也等满一个间隔；
// 已触发的不刷新；保护关着时不刷新。
func TestRatioGuardMonitor_RefreshesActiveSitesByInterval(t *testing.T) {
	f := newRatioGuardFixture(t)
	ctx := context.Background()
	assert.Equal(t, 2, f.mon.RunOnce(ctx))
	assert.ElementsMatch(t, []string{"hdsky", "hdtime"}, f.takeCalls(), "mteam 没有下载入口")

	f.clock.Advance(10 * time.Minute)
	assert.Zero(t, f.mon.RunOnce(ctx), "没到间隔")
	f.clock.Advance(51 * time.Minute)
	f.locker.busy["hdsky"] = true
	f.failing["hdtime"] = true
	assert.Zero(t, f.mon.RunOnce(ctx))
	assert.Equal(t, []string{"hdtime"}, f.takeCalls(), "hdsky 正在探测：跳过")
	f.clock.Advance(5 * time.Minute)
	f.locker.busy["hdsky"] = false
	assert.Equal(t, 1, f.mon.RunOnce(ctx))
	assert.Equal(t, []string{"hdsky"}, f.takeCalls(), "刷新失败的 hdtime 等满一个间隔")

	require.NoError(t, f.db.Create(&models.RatioGuardState{Site: "hdtime", State: models.RatioGuardTripped}).Error)
	require.NoError(t, f.g.Load(ctx))
	f.clock.Advance(2 * time.Hour)
	f.failing["hdtime"] = false
	assert.Equal(t, 1, f.mon.RunOnce(ctx))
	assert.Equal(t, []string{"hdsky"}, f.takeCalls(), "已触发的不再刷新")

	f.settings.Enabled = false
	f.clock.Advance(2 * time.Hour)
	assert.Zero(t, f.mon.RunOnce(ctx))
	assert.Empty(t, f.takeCalls())

	var nilMon *RatioGuardMonitor
	assert.Zero(t, nilMon.RunOnce(ctx))
	nilMon.Stop()
}

// Start/Stop 可以重复调用；Manager 停下时一起停。
func TestRatioGuardMonitor_Lifecycle(t *testing.T) {
	f := newRatioGuardFixture(t)
	f.mon.Start()
	f.mon.Start()
	m := &Manager{}
	m.SetRatioGuardMonitor(f.mon)
	assert.Same(t, f.mon, m.GetRatioGuardMonitor())
	f.mon.Stop()
	f.mon.Stop()
	NewRatioGuardMonitor(RatioGuardMonitorConfig{}).Start()
}

// 通知经 MonitorNotifier：来源 ratio_guard、主体是站点、去重键是触发时间，不受静默时段限制；同一次触发只写一次。
func TestRatioGuardNotifier(t *testing.T) {
	db := newReminderTestDB(t)
	require.NoError(t, db.Create(&models.NotificationConf{ID: 1, ChannelType: "capture", Name: "c", Enabled: true, QuietHoursStart: "00:00", QuietHoursEnd: "23:59"}).Error)
	clock := sitelogin.NewFakeClock(time.Date(2026, 12, 18, 12, 0, 0, 0, time.Local))
	sender := &captureSender{}
	mn := NewMonitorNotifier(db, sender, clock, zap.NewNop().Sugar())
	n := NewRatioGuardNotifier(mn)
	ev := notify.NewEvent(notify.EventRatioGuardTripped, clock.Now(), map[string]any{"site": "hdsky", "paused": 3})
	notice := guard.Notice{Kind: guard.NoticeTripped, Site: "hdsky", EventKey: "1797", Title: "分享率保护：HDSky 已停止新增下载", Text: "正文", Event: ev}
	require.NoError(t, n.Notify(context.Background(), notice))
	require.NoError(t, n.Notify(context.Background(), notice), "同一次触发：已经写过，不算失败")
	var rows []models.MonitorNotificationLog
	require.NoError(t, db.Where("source = ?", RatioGuardNotifySource).Find(&rows).Error)
	require.Len(t, rows, 1)
	assert.Equal(t, "hdsky", rows[0].Subject)
	assert.Equal(t, guard.NoticeTripped, rows[0].Kind)
	assert.Equal(t, "1797", rows[0].EventKey)
	assert.True(t, rows[0].BypassQuiet)
	assert.False(t, rows[0].NextRetryAt.After(clock.Now()), "静默时段里也马上发")
	var p monitorNotifyPayload
	require.NoError(t, json.Unmarshal([]byte(rows[0].PayloadJSON), &p))
	require.NotNil(t, p.Event)
	assert.Equal(t, int64(3), p.Event.Fields["paused"])

	assert.Equal(t, 1, mn.DeliverDue(context.Background()))
	assert.Equal(t, "分享率保护：HDSky 已停止新增下载", sender.lastTitle)

	require.NoError(t, db.Model(&models.NotificationConf{}).Where("id = 1").Update("enabled", false).Error)
	notice.EventKey = "1798"
	assert.Error(t, n.Notify(context.Background(), notice), "通道都停用了")
	assert.Error(t, NewRatioGuardNotifier(nil).Notify(context.Background(), notice))
}

// 每日战报写一行现在处于已触发的站点。
func TestDailyReport_RatioGuardLine(t *testing.T) {
	now := time.Date(2026, 10, 6, 22, 30, 0, 0, time.UTC)
	f := newDailyReportFixture(t, now, quietConf(1, "", ""))
	job := NewDailyReportJob(f.cfg)
	assert.Empty(t, job.ratioGuardLine(context.Background()), "没有表时不写")
	require.NoError(t, f.db.AutoMigrate(&models.RatioGuardState{}))
	require.NoError(t, f.db.Create(&models.RatioGuardState{Site: "hdsky", State: models.RatioGuardTripped}).Error)
	require.NoError(t, f.db.Create(&models.RatioGuardState{Site: "mteam", State: models.RatioGuardOK}).Error)
	job.RunOnce(context.Background())
	rows := reportRows(t, f.db)
	require.Len(t, rows, 1)
	assert.Contains(t, reportText(t, rows[0]), "🛡 分享率保护：HDSky 已触发")
	assert.NotContains(t, reportText(t, rows[0]), "M-Team")
}
