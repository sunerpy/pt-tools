package cmd

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/sunerpy/pt-tools/core"
	"github.com/sunerpy/pt-tools/global"
	"github.com/sunerpy/pt-tools/internal/freewatch"
	"github.com/sunerpy/pt-tools/models"
	"github.com/sunerpy/pt-tools/scheduler"
	v2 "github.com/sunerpy/pt-tools/site/v2"
	"github.com/sunerpy/pt-tools/thirdpart/downloader"
	"github.com/sunerpy/pt-tools/web"
)

// freeWatchNotifySource 是等免费的通知来源（监控通知日志的 source，种类是 pushed、expired、failed）。
const freeWatchNotifySource = "free_watch"

// wireFreeWatchWorker 构造并启动等免费后台：读优惠与下种子用搜索编排器里启用着的站点（同网页推送与 qB 兼容入口）；
// 推送走 internal.PushTorrentToDownloader（免费门禁、磁盘与站点容量闸门不变）；通知写进监控通知日志，发给所有启用的通道。
func wireFreeWatchWorker(mgr *scheduler.Manager, store *core.ConfigStore, notifier *scheduler.MonitorNotifier) *scheduler.FreeWatchWorker {
	if mgr == nil || global.GlobalDB == nil || global.GlobalDB.DB == nil {
		global.GetSlogger().Warn("等免费跳过初始化：数据库未就绪")
		return nil
	}
	cfg := freewatch.Config{
		DB: global.GlobalDB.DB, Notify: freeWatchNotifier(notifier), Logger: global.GetSlogger(), Present: freeWatchPresent(mgr),
		Search: freeWatchSearch,
	}
	if store != nil {
		cfg.Site = enabledSite(store)
	}
	svc := freewatch.New(cfg)
	w := scheduler.NewFreeWatchWorker(svc, svc.Tick())
	mgr.SetFreeWatchWorker(w)
	w.Start()
	global.GetSlogger().Info("等免费后台已启动")
	return w
}

// freeWatchNotifier 把等免费的通知写进监控通知日志（同一条记录的同一种通知只发一次）。
func freeWatchNotifier(n *scheduler.MonitorNotifier) func(ctx context.Context, m freewatch.Message) {
	if !n.Enabled() {
		return nil
	}
	return func(ctx context.Context, m freewatch.Message) {
		subject, key := freeWatchNotifyKey(m)
		title, text, ev := freewatch.Notice(m, time.Now())
		if _, err := n.Enqueue(ctx, scheduler.MonitorNotifyEntry{
			Source: freeWatchNotifySource, Subject: subject, Kind: m.Kind, EventKey: key, Title: title, Text: text, Event: ev,
		}); err != nil {
			global.GetSlogger().Warnf("[等免费] 写入通知失败: %v", err)
		}
	}
}

// freeWatchNotifyKey 是通知去重用的主题与键：一条记录的通知按记录编号；一轮的汇总（#935 P2）按这一轮开始的时刻
// （纳秒：Trigger 可能在上一轮结束的同一秒里再开一轮，按秒算两轮会撞上）。
func freeWatchNotifyKey(m freewatch.Message) (subject, key string) {
	if m.Kind == freewatch.KindRound && m.Round != nil {
		return "round", strconv.FormatInt(m.Round.Start.UnixNano(), 10)
	}
	id := strconv.FormatUint(uint64(m.Watch.ID), 10)
	return id, id
}

// freeWatchSearch 是搜索订阅用的搜索（#935 P3）：每次取网页搜索用的那个带缓存的编排器（启动时它可能还没建好）。
func freeWatchSearch(ctx context.Context, q v2.MultiSiteSearchQuery) (*v2.MultiSiteSearchResult, error) {
	orch := web.GetSearchOrchestrator()
	if orch == nil {
		return nil, errors.New("搜索还没准备好")
	}
	return orch.Search(ctx, q)
}

// freeWatchPresent 查这些哈希（小写）哪些已经在下载器里（等免费读详情以前的本地判断，#935 P2）。下载器没启用、
// 连不上时返回错误，等免费照常读详情。
func freeWatchPresent(mgr *scheduler.Manager) func(ctx context.Context, id uint, hashes []string) (map[string]bool, error) {
	return presentVia(mgr.TransferDownloader)
}

// presentVia 是 freeWatchPresent 的实现（get 取下载器）。列种子的接口不看 ctx（qB 自己最长等 30 秒）：放在协程里等，
// ctx 到期就不再等它，按查不了返回。
func presentVia(get func(ctx context.Context, id uint) (downloader.Downloader, models.DownloaderSetting, error),
) func(ctx context.Context, id uint, hashes []string) (map[string]bool, error) {
	return func(ctx context.Context, id uint, hashes []string) (map[string]bool, error) {
		dl, _, err := get(ctx, id)
		if err != nil {
			return nil, err
		}
		type listed struct {
			list []downloader.Torrent
			err  error
		}
		ch := make(chan listed, 1)
		go func() {
			list, err := dl.GetTorrentsBy(downloader.TorrentFilter{Hashes: hashes})
			ch <- listed{list, err}
		}()
		var got listed
		select {
		case got = <-ch:
		case <-ctx.Done():
			return nil, fmt.Errorf("下载器 %d 没有及时列出种子: %w", id, ctx.Err())
		}
		if got.err != nil {
			return nil, got.err
		}
		out := make(map[string]bool, len(got.list))
		for _, t := range got.list {
			if t.InfoHash != "" {
				out[strings.ToLower(t.InfoHash)] = true
			}
		}
		return out, nil
	}
}
