// Package wecomapp 是企业微信自建应用通道（类型 wecom_app）：经服务端 API 的 message/send 发应用消息。
//
// 与 adapter/wecom（群机器人 Webhook，只出站）是两种通道，配置与行为都不同。
package wecomapp

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"

	"go.uber.org/zap"

	"github.com/sunerpy/pt-tools/global"
	"github.com/sunerpy/pt-tools/internal/notify"
	"github.com/sunerpy/pt-tools/models"
)

// ChannelType 是通道类型（注册表的键，也写进审计的 channel_type）。
const ChannelType = "wecom_app"

// Channel 实现 notify.Channel 与 notify.ConfigChecker。
type Channel struct {
	mu     sync.RWMutex
	cfg    *Config
	confID uint
	client *client

	// log 是通道自己的 logger（测试换成记录用的）；为空时用全局 logger
	log atomic.Pointer[zap.SugaredLogger]
	// base 不为空时替代服务端 API 的地址（测试用）
	base string

	inited atomic.Bool
	closed atomic.Bool
}

// New 新建一个通道实例。
func New() *Channel { return &Channel{} }

// Type 返回通道类型。
func (c *Channel) Type() string { return ChannelType }

// SupportsInbound 恒为 false：这个通道只发通知。
func (c *Channel) SupportsInbound() bool { return false }

// CheckConfig 只检查配置、不发请求：保存配置前调用。ConfigJSON 是明文。
func (c *Channel) CheckConfig(conf *models.NotificationConf) error {
	if conf == nil {
		return errors.New("NotificationConf 为空")
	}
	_, err := parseConfig(conf.ConfigJSON)
	return err
}

// Init 解析明文配置、建好发消息用的 client。不连网。
func (c *Channel) Init(_ context.Context, conf *models.NotificationConf) error {
	if conf == nil {
		return errors.New("NotificationConf 为空")
	}
	cfg, err := parseConfig(conf.ConfigJSON)
	if err != nil {
		return err
	}
	base := c.base
	if base == "" {
		base = baseURL()
	}
	cl := newClient(base, cfg)
	c.mu.Lock()
	c.cfg, c.confID, c.client = cfg, conf.ID, cl
	c.mu.Unlock()
	c.inited.Store(true)
	return nil
}

// OnInbound 什么都不做：这个通道只发通知。
func (c *Channel) OnInbound(notify.InboundHandler) {}

// Healthy 报告通道能不能用：已经初始化、没有关闭。企业微信的 API 是无状态的 HTTPS 请求，没有长连接可判断。
func (c *Channel) Healthy() bool {
	return c.inited.Load() && !c.closed.Load()
}

// Close 标记关闭，之后的发送一律拒绝。
func (c *Channel) Close(context.Context) error {
	c.closed.Store(true)
	return nil
}

func (c *Channel) logger() *zap.SugaredLogger {
	if l := c.log.Load(); l != nil {
		return l
	}
	if l := global.GetSloggerSafe(); l != nil {
		return l
	}
	return zap.NewNop().Sugar()
}

func init() {
	notify.RegisterChannel(ChannelType, func() notify.Channel { return New() })
}
