package cmd

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"

	"github.com/sunerpy/pt-tools/core"
	"github.com/sunerpy/pt-tools/global"
	chatopscmds "github.com/sunerpy/pt-tools/internal/chatops/commands"
	"github.com/sunerpy/pt-tools/internal/guard"
	"github.com/sunerpy/pt-tools/models"
	"github.com/sunerpy/pt-tools/scheduler"
	v2 "github.com/sunerpy/pt-tools/site/v2"
)

// 接线：读入已触发的站点并装成进程里的保护（入口经 guard.Default() 查）、登记后台、接上 OnSaved；
// 没有数据库时不接线；下载器列表里停用的不算，连不上的单独报。
func TestWireRatioGuard(t *testing.T) {
	global.InitLogger(zap.NewNop())
	prevDB := global.GlobalDB
	t.Cleanup(func() { global.GlobalDB = prevDB })
	t.Cleanup(guard.SwapDefault(nil))
	t.Cleanup(func() { chatopscmds.SetGuardService(nil) })

	global.GlobalDB = nil
	noDB := scheduler.NewManager()
	t.Cleanup(noDB.StopAll)
	assert.Nil(t, wireRatioGuard(noDB, nil, nil, nil))
	ratioGuardOnSaved(context.Background(), "hdsky", v2.UserInfo{}, false) // 没装保护时什么也不做

	tdb, err := core.OpenTestDB(t)
	require.NoError(t, err)
	require.NoError(t, tdb.DB.AutoMigrate(&models.ActionAudit{}, &models.MonitorNotificationLog{}, &models.NotificationConf{}))
	require.NoError(t, tdb.DB.Create(&models.RatioGuardState{Site: "hdsky", State: models.RatioGuardTripped}).Error)
	require.NoError(t, tdb.DB.Create(&models.DownloaderSetting{Name: "qb", Type: "qbittorrent", URL: "http://127.0.0.1:1", Enabled: true}).Error)
	off := models.DownloaderSetting{Name: "off", Type: "qbittorrent", URL: "http://127.0.0.1:2", Enabled: true}
	require.NoError(t, tdb.DB.Create(&off).Error)
	require.NoError(t, tdb.DB.Model(&off).Update("enabled", false).Error)
	global.GlobalDB = tdb
	store := core.NewConfigStore(tdb)
	mgr := scheduler.NewManager()
	t.Cleanup(mgr.StopAll)

	g := wireRatioGuard(mgr, store, nil, nil)
	require.NotNil(t, g)
	assert.Same(t, g, guard.Default())
	assert.NotNil(t, mgr.GetRatioGuardMonitor())
	_, err = guard.Default().Hold("hdsky")
	assert.ErrorIs(t, err, guard.ErrBlocked, "重启后已触发的站点照样被拦")

	dls, failed, err := ratioGuardDownloaders(mgr)(context.Background())
	require.NoError(t, err)
	assert.Len(t, dls, 0)
	require.Len(t, failed, 1, "只有启用的下载器：连不上的单独报")
	assert.Equal(t, "qb", failed[0].Name)

	assert.Error(t, ratioGuardRefresh(nil)(context.Background(), "hdsky"))

	// OnSaved 经进程里的保护写样本
	ratioGuardOnSaved(context.Background(), "hdtime", v2.UserInfo{Username: "u", Uploaded: 1, Downloaded: 1}, false)
	var n int64
	require.NoError(t, tdb.DB.Model(&models.RatioGuardSample{}).Where("site = ?", "hdtime").Count(&n).Error)
	assert.EqualValues(t, 1, n)
}
