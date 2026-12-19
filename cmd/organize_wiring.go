package cmd

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/sunerpy/pt-tools/core"
	"github.com/sunerpy/pt-tools/global"
	"github.com/sunerpy/pt-tools/internal/media/bangumi"
	"github.com/sunerpy/pt-tools/internal/media/douban"
	"github.com/sunerpy/pt-tools/internal/media/organize"
	"github.com/sunerpy/pt-tools/internal/media/probe"
	"github.com/sunerpy/pt-tools/internal/media/recognize"
	"github.com/sunerpy/pt-tools/internal/media/tmdb"
	"github.com/sunerpy/pt-tools/models"
	"github.com/sunerpy/pt-tools/scheduler"
	v2 "github.com/sunerpy/pt-tools/site/v2"
	"github.com/sunerpy/pt-tools/thirdpart/downloader"
)

// newOrganizeService 构造并启动整理入库服务：媒体服务器的 Token 用 ConfigStore 的 Cookie 密钥加解密，
// 下载器取 DownloaderManager 的共享实例，入库通知写进监控通知日志、由现有的投递器发出。媒体库的数据来源选了豆瓣或
// Bangumi 时，刮削经它们的客户端补充简介、评分与每一集的标题（响应缓存在 media_cache 表里，和 TMDB 共用）；
// Fanart.tv 与 OMDb 的客户端按「媒体识别」里填的 Key 由识别服务建。下载站点字幕用 UserInfoService 里注册的共享站点实例。
func newOrganizeService(store *core.ConfigStore, mgr *scheduler.Manager, rec *recognize.Service, notifier *scheduler.MonitorNotifier, sites *v2.UserInfoService) *organize.Service {
	if global.GlobalDB == nil || global.GlobalDB.DB == nil || store == nil || mgr == nil || rec == nil {
		global.GetSlogger().Warn("整理入库跳过初始化：数据库或媒体识别服务未就绪")
		return nil
	}
	svc := organize.New(organize.Config{
		DB:            global.GlobalDB.DB,
		Cipher:        storeCipher{store: store},
		Recognizer:    rec,
		Downloaders:   organizeDownloaders{mgr: mgr},
		Notify:        organizeNotifier(notifier),
		Logger:        global.GetSlogger(),
		Douban:        douban.New(douban.Config{Cache: tmdb.NewDBCache(global.GlobalDB.DB)}),
		Bangumi:       bangumi.New(bangumi.Config{Cache: tmdb.NewDBCache(global.GlobalDB.DB)}),
		SubtitleSites: organizeSubtitleSites(sites),
		// 实测整理好的文件的画面：调 PATH 里的 mediainfo（Docker 镜像里装了），没装时不测
		Prober: &probe.Runner{},
	})
	svc.Start()
	global.GetSlogger().Info("整理入库服务已启动")
	return svc
}

// organizeSubtitleSites 让整理入库下载站点字幕时用 UserInfoService 里注册的共享站点实例（限速与站点别的请求共用，
// 改了站点设置重新注册后用新的）；站点没有注册、驱动不支持字幕时是 nil。
func organizeSubtitleSites(sites *v2.UserInfoService) organize.SubtitleSites {
	if sites == nil {
		return nil
	}
	return func(id string) v2.SubtitleProvider {
		site, ok := sites.GetSite(id)
		if !ok {
			return nil
		}
		src, ok := site.(v2.SubtitleSource)
		if !ok {
			return nil
		}
		return src.Subtitles()
	}
}

// organizeNotifier 把入库通知写进监控通知日志（source=media），不直接调用 Push、也不自建 Router。
func organizeNotifier(n *scheduler.MonitorNotifier) organize.Notifier {
	if !n.Enabled() {
		return nil
	}
	return func(ctx context.Context, no organize.Notice) error {
		// Subject 是种子的 hash（列宽 64），EventKey 是这一批整理（hash 加第一条记录的编号）；
		// 播放通知的 Subject 是服务器，EventKey 带上时刻（同一部再播一次也发）
		subject, _, _ := strings.Cut(no.Key, ":")
		if len(subject) > 64 {
			subject = subject[:64]
		}
		kind := no.Kind
		if kind == "" {
			kind = "organized"
		}
		_, err := n.Enqueue(ctx, scheduler.MonitorNotifyEntry{
			Source: "media", Subject: subject, Kind: kind, EventKey: no.Key,
			Title: no.Title, Text: no.Text, ConfIDs: no.ChannelIDs, Event: no.Event,
		})
		return err
	}
}

// organizeDownloaders 按下载器设置取 DownloaderManager 的共享实例（用完不能 Close）。
type organizeDownloaders struct {
	mgr *scheduler.Manager
}

var errOrganizeNoDownloader = errors.New("下载器不存在")

func (d organizeDownloaders) instance(ctx context.Context, s models.DownloaderSetting) (downloader.Downloader, models.DownloaderSetting, error) {
	if !s.Enabled {
		return nil, s, fmt.Errorf("下载器「%s」没有启用", s.Name)
	}
	dl, err := d.mgr.GetDownloaderManager().GetDownloaderContext(ctx, s.Name)
	if err != nil {
		return nil, s, fmt.Errorf("连接下载器「%s」失败: %w", s.Name, err)
	}
	return dl, s, nil
}

func (d organizeDownloaders) Get(ctx context.Context, id uint) (downloader.Downloader, models.DownloaderSetting, error) {
	var s models.DownloaderSetting
	if err := global.GlobalDB.DB.WithContext(ctx).Where("id = ?", id).Limit(1).Find(&s).Error; err != nil {
		return nil, s, fmt.Errorf("读取下载器失败: %w", err)
	}
	if s.ID == 0 {
		return nil, s, errOrganizeNoDownloader
	}
	return d.instance(ctx, s)
}

func (d organizeDownloaders) ByName(ctx context.Context, name string) (downloader.Downloader, models.DownloaderSetting, error) {
	var s models.DownloaderSetting
	if err := global.GlobalDB.DB.WithContext(ctx).Where("name = ?", name).Limit(1).Find(&s).Error; err != nil {
		return nil, s, fmt.Errorf("读取下载器失败: %w", err)
	}
	if s.ID == 0 {
		return nil, s, errOrganizeNoDownloader
	}
	return d.instance(ctx, s)
}

func (d organizeDownloaders) List(ctx context.Context) ([]models.DownloaderSetting, error) {
	var out []models.DownloaderSetting
	if err := global.GlobalDB.DB.WithContext(ctx).Where("enabled = ?", true).Order("id").Find(&out).Error; err != nil {
		return nil, fmt.Errorf("读取下载器失败: %w", err)
	}
	return out, nil
}
