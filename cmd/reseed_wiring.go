package cmd

import (
	"context"

	ptinternal "github.com/sunerpy/pt-tools/internal"
	"github.com/sunerpy/pt-tools/internal/maintenance"

	"github.com/sunerpy/pt-tools/core"
	"github.com/sunerpy/pt-tools/global"
	"github.com/sunerpy/pt-tools/internal/iyuu"
	"github.com/sunerpy/pt-tools/internal/reseed"
	"github.com/sunerpy/pt-tools/scheduler"
	v2 "github.com/sunerpy/pt-tools/site/v2"
)

// storeCipher 用 ConfigStore 的密钥加解密 IYUU token（与站点 Cookie 同一把 AES 密钥）。
type storeCipher struct{ store *core.ConfigStore }

func (c storeCipher) Encrypt(plain string) (string, error) { return c.store.EncryptCookie(plain) }
func (c storeCipher) Decrypt(text string) (string, error)  { return c.store.DecryptCookie(text) }

// wireReseedWorker 构造并启动 IYUU 辅种后台：加入、校验、回滚复用转移做种的任务（要先接好转移做种后台），
// 从站点下载种子用 UserInfoService 里的共享站点实例（与搜索、登录探测共用限速器）。辅种默认关闭。
// 每一轮的结果经后台监控共用的通知投递器推送（辅种设置里开了才发）；notifier 为空时不推送。
func wireReseedWorker(mgr *scheduler.Manager, svc *v2.UserInfoService, store *core.ConfigStore, notifier *scheduler.MonitorNotifier) *scheduler.ReseedWorker {
	if mgr == nil || global.GlobalDB == nil || store == nil {
		return nil
	}
	tw := mgr.GetTransferWorker()
	if tw == nil || tw.Service() == nil {
		global.GetSlogger().Warn("IYUU 辅种跳过初始化：转移做种后台没有启动")
		return nil
	}
	sites := brushSites(svc)
	service := reseed.New(reseed.Config{
		DB:          global.GlobalDB.DB,
		Cipher:      storeCipher{store: store},
		Transfer:    tw.Service(),
		Downloaders: mgr,
		Sites:       sites.BrushSite,
		SiteIDs: func() []string {
			if svc == nil {
				return nil
			}
			return svc.ListSites()
		},
		NewClient: func(token string) *iyuu.Client {
			c := iyuu.New(token)
			if u := qaIYUUBaseURL(); u != "" {
				c.BaseURL = u
			}
			return c
		},
		Logger: global.GetSlogger(),
	})
	w := scheduler.NewReseedWorker(scheduler.ReseedWorkerConfig{Service: service, Transfer: tw, Notifier: notifier, Logger: global.GetSlogger()})
	mgr.SetReseedWorker(w)
	// 推送前辅种（#933）：RSS、等免费推送前经它查；设置里没开时查不到，推送和以前一样
	ptinternal.SetPushReseeder(pushReseeder{svc: service, wake: tw.Trigger})
	// 统一清理（清理工作目录、pt-tools clean）也不删推送前辅种还要用的暂存种子文件
	maintenance.SetStagedHold(ptinternal.StagedReseedHold)
	w.Start()
	global.GetSlogger().Info("IYUU 辅种后台已启动")
	return w
}

// pushReseeder 把辅种服务接成推送前辅种的钩子：新建了辅种任务时让转移后台马上跑一轮，不用等下一拍。
type pushReseeder struct {
	svc  ptinternal.PushReseeder
	wake func()
}

func (p pushReseeder) CheckPushReseed(ctx context.Context, q ptinternal.PushReseedQuery) (ptinternal.PushReseedResult, error) {
	res, err := p.svc.CheckPushReseed(ctx, q)
	if err == nil && res.Created && p.wake != nil {
		p.wake()
	}
	return res, err
}

func (p pushReseeder) PushReseedState(ctx context.Context, k ptinternal.PushReseedKey) ptinternal.PushReseedState {
	return p.svc.PushReseedState(ctx, k)
}

// ForgetPushList 与 PushReseedEnabled 转给辅种服务（推送前辅种的可选能力）。
func (p pushReseeder) ForgetPushList(downloaderID uint) {
	if f, ok := p.svc.(interface{ ForgetPushList(uint) }); ok {
		f.ForgetPushList(downloaderID)
	}
}

func (p pushReseeder) PushReseedEnabled(ctx context.Context, source string) bool {
	if c, ok := p.svc.(interface {
		PushReseedEnabled(context.Context, string) bool
	}); ok {
		return c.PushReseedEnabled(ctx, source)
	}
	return true
}

// reseedReportLine 是每日战报里今天的辅种那一行：战报任务比辅种后台先接线，到发战报时才取辅种服务；
// 辅种没有启动或读不到统计时不写这一行。
func reseedReportLine(mgr *scheduler.Manager) func(ctx context.Context, day, label string) string {
	return func(ctx context.Context, day, label string) string {
		if mgr == nil {
			return ""
		}
		svc := mgr.GetReseedWorker().Service()
		if svc == nil {
			return ""
		}
		line, err := svc.DailyReportLine(ctx, day, label)
		if err != nil {
			global.GetSlogger().Warnf("每日战报读取辅种统计失败，这一行不写: %v", err)
			return ""
		}
		return line
	}
}
