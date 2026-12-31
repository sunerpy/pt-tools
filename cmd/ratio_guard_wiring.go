package cmd

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/sunerpy/pt-tools/core"
	"github.com/sunerpy/pt-tools/global"
	"github.com/sunerpy/pt-tools/internal"
	chatopscmds "github.com/sunerpy/pt-tools/internal/chatops/commands"
	"github.com/sunerpy/pt-tools/internal/guard"
	"github.com/sunerpy/pt-tools/models"
	"github.com/sunerpy/pt-tools/scheduler"
	v2 "github.com/sunerpy/pt-tools/site/v2"
)

// ratioGuardOnSaved 是 UserInfoServiceConfig.OnSaved：站点用户信息保存成功以后交给分享率保护写样本、评估
// （登录探测、手动同步、网页登录后同步都经这里）。保护还没装上时什么也不做。
func ratioGuardOnSaved(ctx context.Context, site string, cur v2.UserInfo, partial bool) {
	guard.Default().OnUserInfoSaved(ctx, site, cur, partial)
}

// wireRatioGuard 构造分享率保护：从库里读入各站点的状态，装成进程里的保护（推送、刷流等入口经 guard.Default() 查），
// 启动按间隔刷新用户信息、对账与清理的后台，并接上 /guard。通知与登录提醒共用投递器；数据库没就绪时返回 nil。
func wireRatioGuard(mgr *scheduler.Manager, store *core.ConfigStore, userInfo *v2.UserInfoService, notifier *scheduler.MonitorNotifier) *guard.Guard {
	if store == nil || global.GlobalDB == nil || global.GlobalDB.DB == nil {
		global.GetSlogger().Warn("分享率保护跳过初始化：配置或数据库未就绪")
		return nil
	}
	g := guard.New(guard.Config{
		DB:          global.GlobalDB.DB,
		Settings:    store.RatioGuardSettings,
		Downloaders: ratioGuardDownloaders(mgr),
		Resolver:    v2.NewTrackerResolver,
		LockRemoval: internal.LockRemoval,
		Notifier:    scheduler.NewRatioGuardNotifier(notifier),
		OnResumed:   ratioGuardRescheduleFreeEnd,
		Logger:      global.GetSlogger(),
	})
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if err := g.Load(ctx); err != nil {
		global.GetSlogger().Errorf("[分享率保护] %v；已触发的站点这次启动认不出来", err)
	}
	guard.SetDefault(g)
	var locker scheduler.ProbeLocker
	if lr := mgr.GetLoginReminderMonitor(); lr != nil {
		locker = lr
	}
	mon := scheduler.NewRatioGuardMonitor(scheduler.RatioGuardMonitorConfig{
		Guard: g, Refresh: ratioGuardRefresh(userInfo), Locker: locker, Logger: global.GetSlogger(),
	})
	mgr.SetRatioGuardMonitor(mon)
	mon.Start()
	chatopscmds.SetGuardService(g)
	if tripped := g.TrippedSites(); len(tripped) > 0 {
		global.GetSlogger().Warnf("[分享率保护] %d 个站点处于已触发状态，新增下载保持停止，等待手动恢复", len(tripped))
	}
	global.GetSlogger().Info("分享率保护已初始化")
	return g
}

// ratioGuardRescheduleFreeEnd 是 guard.Config.OnResumed：保护开始了的种子里 pt-tools 推送过的，重新交给免费结束监控。
// 保护暂停期间到了暂停时刻的，监控器当时看它是系统暂停、没有处理；现在马上按到期策略暂停或删除，不等周期巡检。
// 监控器按记录判断要不要管（没开到期暂停、免费还没结束的照常预约），重复登记没有副作用。
func ratioGuardRescheduleFreeEnd(ctx context.Context, downloaderID uint, hashes []string) {
	if global.GlobalDB == nil || global.GlobalDB.DB == nil || len(hashes) == 0 {
		return
	}
	var rows []models.TorrentInfo
	if err := global.GlobalDB.DB.WithContext(ctx).
		Where("downloader_id = ? AND LOWER(torrent_hash) IN ? AND is_pushed = ?", downloaderID, hashes, true).
		Find(&rows).Error; err != nil {
		global.GetSlogger().Warnf("[分享率保护] 读取恢复了的种子记录失败，免费结束监控由周期巡检补上: %v", err)
		return
	}
	for _, ti := range rows {
		internal.ScheduleTorrentForMonitoring(ti)
	}
}

// ratioGuardRefresh 刷新一个站点的用户信息（经 UserInfoService，共用站点实例与限速器）；保存成功以后 OnSaved 评估。
func ratioGuardRefresh(userInfo *v2.UserInfoService) func(ctx context.Context, site string) error {
	return func(ctx context.Context, site string) error {
		if userInfo == nil {
			return errors.New("用户信息服务不可用")
		}
		_, err := userInfo.FetchAndSave(ctx, site)
		return err
	}
}

// ratioGuardDownloaders 返回启用的下载器（共用下载器管理器里的实例）；连不上的放进第二个返回值。
func ratioGuardDownloaders(mgr *scheduler.Manager) func(ctx context.Context) ([]guard.Downloader, []guard.DownloaderError, error) {
	return func(ctx context.Context) ([]guard.Downloader, []guard.DownloaderError, error) {
		var settings []models.DownloaderSetting
		if err := global.GlobalDB.DB.WithContext(ctx).Where("enabled = ?", true).Order("id").Find(&settings).Error; err != nil {
			return nil, nil, fmt.Errorf("读取下载器失败: %w", err)
		}
		if mgr == nil || mgr.GetDownloaderManager() == nil {
			return nil, nil, errors.New("下载器管理器未初始化")
		}
		dm := mgr.GetDownloaderManager()
		out := make([]guard.Downloader, 0, len(settings))
		var failed []guard.DownloaderError
		for _, s := range settings {
			dl, err := dm.GetDownloaderContext(ctx, s.Name)
			if err != nil {
				failed = append(failed, guard.DownloaderError{ID: s.ID, Name: s.Name, Err: err})
				continue
			}
			out = append(out, guard.Downloader{ID: s.ID, Name: s.Name, DL: dl})
		}
		return out, failed, nil
	}
}
