package cmd

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"gorm.io/gorm"

	"github.com/sunerpy/pt-tools/global"
	"github.com/sunerpy/pt-tools/internal/freewatch"
	"github.com/sunerpy/pt-tools/models"
	"github.com/sunerpy/pt-tools/scheduler"
	"github.com/sunerpy/pt-tools/thirdpart/downloader"
)

func TestWireFreeWatchWorker(t *testing.T) {
	global.InitLogger(zap.NewNop())
	prevDB := global.GlobalDB
	t.Cleanup(func() { global.GlobalDB = prevDB })

	global.GlobalDB = nil
	noDB := scheduler.NewManager()
	t.Cleanup(noDB.StopAll)
	assert.Nil(t, wireFreeWatchWorker(noDB, nil, nil), "没有数据库时不接线")

	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	sqlDB, err := db.DB()
	require.NoError(t, err)
	sqlDB.SetMaxOpenConns(1)
	require.NoError(t, db.AutoMigrate(&models.FreeWatch{}, &models.DownloaderSetting{}, &models.MonitorNotificationLog{}, &models.NotificationConf{}))
	global.GlobalDB = &models.TorrentDB{DB: db}
	mgr := scheduler.NewManager()
	t.Cleanup(mgr.StopAll)

	w := wireFreeWatchWorker(mgr, nil, nil)
	require.NotNil(t, w)
	assert.Same(t, w, mgr.GetFreeWatchWorker())
	require.NotNil(t, w.Service())
	assert.False(t, w.Service().Supports("hdtime"), "没有配置时没有能等免费的站点")

	// 通知：没有通道服务时不发；有时写进监控通知日志，来源 free_watch，同一条只写一次
	assert.Nil(t, freeWatchNotifier(nil))
	require.NoError(t, db.Create(&models.NotificationConf{ChannelType: "telegram", Name: "tg", Enabled: true}).Error)
	sender := scheduler.MonitorSenderFunc(func(context.Context, uint, scheduler.MonitorMessage) error { return nil })
	notify := freeWatchNotifier(scheduler.NewMonitorNotifier(db, sender, nil, nil))
	require.NotNil(t, notify)
	m := freewatch.Message{Kind: freewatch.KindPushed, Watch: models.FreeWatch{ID: 7, SiteName: "hdtime", TorrentID: "1", Title: "T"}, Downloader: "qb"}
	notify(context.Background(), m)
	notify(context.Background(), m)
	var rows []models.MonitorNotificationLog
	require.NoError(t, db.Find(&rows).Error)
	require.Len(t, rows, 1)
	assert.Equal(t, []string{"free_watch", "7", "pushed", "7"}, []string{rows[0].Source, rows[0].Subject, rows[0].Kind, rows[0].EventKey})
	assert.Contains(t, rows[0].PayloadJSON, "等到免费了，已推送")
	assert.Contains(t, rows[0].PayloadJSON, "torrent.free_watch.pushed")
}

// 一轮的汇总（#935 P2）：主题是 round，去重键是这一轮开始的纳秒，同一秒里的两轮不会撞上；单条的仍按记录编号。
func TestFreeWatchNotifyKey(t *testing.T) {
	start := time.Date(2026, 12, 1, 10, 0, 0, 100, time.UTC)
	subject, key := freeWatchNotifyKey(freewatch.Message{Kind: freewatch.KindRound, Round: &freewatch.Round{Start: start}})
	assert.Equal(t, "round", subject)
	_, key2 := freeWatchNotifyKey(freewatch.Message{Kind: freewatch.KindRound, Round: &freewatch.Round{Start: start.Add(time.Millisecond)}})
	assert.NotEqual(t, key, key2, "同一秒里的两轮")
	subject, key = freeWatchNotifyKey(freewatch.Message{Kind: freewatch.KindExpired, Watch: models.FreeWatch{ID: 9}})
	assert.Equal(t, []string{"9", "9"}, []string{subject, key})
}

// hangingDL 列种子时一直不回（主机不回应、实例还标着健康），直到 release 关上。
type hangingDL struct {
	downloader.Downloader
	release chan struct{}
	list    []downloader.Torrent
}

func (h *hangingDL) GetTorrentsBy(downloader.TorrentFilter) ([]downloader.Torrent, error) {
	<-h.release
	return h.list, nil
}

// 本地判断查下载器（#935 P2）：列种子的接口不看 ctx，下载器一直不回时到时限就返回错误，不等它自己的 30 秒；
// 回得及时按小写哈希返回；取不到下载器时返回错误。
func TestFreeWatchPresentTimeout(t *testing.T) {
	h := &hangingDL{release: make(chan struct{}), list: []downloader.Torrent{{InfoHash: "ABCD"}, {InfoHash: ""}}}
	get := func(context.Context, uint) (downloader.Downloader, models.DownloaderSetting, error) {
		return h, models.DownloaderSetting{}, nil
	}
	present := presentVia(get)
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	start := time.Now()
	_, err := present(ctx, 3, []string{"abcd"})
	require.Error(t, err)
	assert.ErrorIs(t, err, context.DeadlineExceeded)
	assert.Contains(t, err.Error(), "下载器 3 没有及时列出种子")
	assert.Less(t, time.Since(start), 5*time.Second, "不等下载器自己的超时")

	close(h.release)
	got, err := present(context.Background(), 3, []string{"abcd"})
	require.NoError(t, err)
	assert.Equal(t, map[string]bool{"abcd": true}, got)

	_, err = presentVia(func(context.Context, uint) (downloader.Downloader, models.DownloaderSetting, error) {
		return nil, models.DownloaderSetting{}, errors.New("下载器 qb 未启用")
	})(context.Background(), 1, []string{"abcd"})
	assert.EqualError(t, err, "下载器 qb 未启用")
}
