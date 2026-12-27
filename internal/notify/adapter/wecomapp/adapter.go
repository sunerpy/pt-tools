// Package wecomapp 是企业微信自建应用通道（类型 wecom_app）：经服务端 API 的 message/send 发应用消息，
// 打开「接收消息」以后经回调地址收成员发给应用的消息，交给 ChatOps（命令与 AI 助手对话）。
//
// 与 adapter/wecom（群机器人 Webhook，只出站）是两种通道，配置与行为都不同。
//
// 回调地址（/api/notify/wecom/callback/<随机段>）是 pt-tools 里不经登录、要放到公网上的入口：
// 只有知道随机段、签名对得上（Token）、能用 EncodingAESKey 解开且 receiveid 是本企业的请求才会被处理（callback.go）。
// Init 只解析配置、建好发消息用的 client，不登记回调：保存前的检查与 outbox 的回退只 Init 不 OnInbound，
// 它们不会收消息。第一次 OnInbound（生产里 initEnabledChannels 登记该实例的回复通道后调用）时才把回调登记上。
package wecomapp

import (
	"context"
	"crypto/sha256"
	"errors"
	"sync"
	"sync/atomic"
	"time"

	"go.uber.org/zap"
	"golang.org/x/time/rate"

	"github.com/sunerpy/pt-tools/global"
	"github.com/sunerpy/pt-tools/internal/notify"
	"github.com/sunerpy/pt-tools/models"
)

// ChannelType 是通道类型（注册表的键，也写进绑定与审计的 channel_type）。
const ChannelType = "wecom_app"

// CallbackPrefix 是回调地址的路径前缀，后面跟随机段。
const CallbackPrefix = "/api/notify/wecom/callback/"

// Channel 实现 notify.Channel、notify.ConfigChecker 与 notify.ConfigPreparer。
type Channel struct {
	mu      sync.RWMutex
	cfg     *Config
	confID  uint
	client  *client
	crypt   *msgCrypt
	handler notify.InboundHandler
	// keyHash 是回调随机段的 SHA-256：登记表按它做常量时间比较
	keyHash [32]byte
	// callbacks 是这个实例的回调限流：签名与解密之前先挡住刷请求的
	callbacks *rate.Limiter

	// log 是通道自己的 logger（测试换成记录用的）；为空时用全局 logger
	log atomic.Pointer[zap.SugaredLogger]
	now func() time.Time
	// base 不为空时替代服务端 API 的地址（测试用）
	base string

	inited          atomic.Bool
	closed          atomic.Bool
	registered      bool // 回调已经登记（c.mu 保护）
	callbackRevoked bool // 保存配置时撤销后不可重新登记（c.mu 保护）
	closeOnce       sync.Once

	// 生命周期：Init 时建好，Close 时取消（进行中的消息处理与后台提示都收到取消）
	ctx    context.Context
	cancel context.CancelFunc
	// goMu 保护 stopping 与 wg.Add：Close 开始以后不再起新的处理
	goMu     sync.Mutex
	stopping bool
	wg       sync.WaitGroup
}

// New 新建一个通道实例。不起协程：保存前的检查经注册表新建实例只为检查配置。
func New() *Channel {
	return &Channel{now: time.Now, callbacks: rate.NewLimiter(channelRate, channelBurst)}
}

// Type 返回通道类型。
func (c *Channel) Type() string { return ChannelType }

// SupportsInbound 恒为 true：打开「接收消息」以后成员可以给应用发命令、和 AI 助手对话。
// 没打开时 OnInbound 不登记回调，回调地址回 404。
func (c *Channel) SupportsInbound() bool { return true }

// CheckConfig 只检查配置、不发请求：保存配置前调用。ConfigJSON 是明文。
func (c *Channel) CheckConfig(conf *models.NotificationConf) error {
	if conf == nil {
		return errors.New("NotificationConf 为空")
	}
	_, err := parseConfig(conf.ConfigJSON)
	return err
}

// Init 解析明文配置、建好发消息用的 client。不连网，也不起协程（见包注释）。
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
	var crypt *msgCrypt
	var keyHash [32]byte
	if cfg.Receive {
		crypt = &msgCrypt{token: cfg.Token, key: cfg.AESKey, receiveID: cfg.CorpID}
		keyHash = sha256.Sum256([]byte(cfg.CallbackKey))
	}
	ctx, cancel := context.WithCancel(context.Background())
	c.mu.Lock()
	c.cfg, c.confID, c.client, c.crypt, c.keyHash = cfg, conf.ID, cl, crypt, keyHash
	c.ctx, c.cancel = ctx, cancel
	c.mu.Unlock()
	if c.now == nil {
		c.now = time.Now
	}
	c.inited.Store(true)
	return nil
}

// OnInbound 登记收到消息以后交给谁（MessageChain.Process）。打开了接收消息、传入非空的 handler 时把回调登记上，
// 回调地址从这时起才认；交接队列里等着这个通道的消息也从这时起接着处理（inbox.go）。
func (c *Channel) OnInbound(handler notify.InboundHandler) {
	c.mu.Lock()
	c.handler = handler
	register := handler != nil && c.cfg != nil && c.cfg.Receive && !c.registered && !c.callbackRevoked && !c.closed.Load()
	if register {
		c.registered = true
		receivers.add(c)
	}
	c.mu.Unlock()
	if register {
		c.logger().Infof("企业微信自建应用(%d): 回调地址已启用", c.confID)
	}
}

// RevokeCallback 与登记和最后的入队判断互斥，撤销时不等待网络读写或热重载。
func (c *Channel) RevokeCallback() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.callbackRevoked = true
	if c.registered {
		receivers.remove(c)
		c.registered = false
	}
}

// Healthy 报告通道能不能用：已经初始化、没有关闭，启用接收时回调也没有被撤销。企业微信的 API 是无状态的 HTTPS 请求，没有长连接可判断。
func (c *Channel) Healthy() bool {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.inited.Load() && !c.closed.Load() && (!c.cfg.Receive || !c.callbackRevoked)
}

// Close 只执行一次：撤下回调登记（之后的回调回 404，企业微信会重试，由重建的实例接着收），取消生命周期，
// 再等进行中的处理与提示退出。ctx 到期就返回 ctx.Err()，不卡关机。
func (c *Channel) Close(ctx context.Context) error {
	c.closeOnce.Do(func() {
		c.closed.Store(true)
		c.RevokeCallback()
		c.goMu.Lock()
		c.stopping = true
		c.goMu.Unlock()
		c.mu.RLock()
		cancel := c.cancel
		c.mu.RUnlock()
		if cancel != nil {
			cancel()
		}
	})
	done := make(chan struct{})
	go func() {
		c.wg.Wait()
		close(done)
	}()
	select {
	case <-done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// track 在关闭开始以前登记一个要等的协程；已经开始关闭时返回 false。
func (c *Channel) track() bool {
	c.goMu.Lock()
	defer c.goMu.Unlock()
	if c.stopping {
		return false
	}
	c.wg.Add(1)
	return true
}

// spawn 在后台执行 fn（Close 会等它）；已经开始关闭时不执行。
func (c *Channel) spawn(fn func()) {
	if !c.track() {
		return
	}
	go func() {
		defer c.wg.Done()
		fn()
	}()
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
