// Package wecomaibot 是企业微信智能机器人通道（类型 wecom_aibot）：pt-tools 主动连企业微信的长连接
// （wss://openws.work.weixin.qq.com，「智能机器人长连接」文档 /document/path/101463），收成员发给机器人的消息、
// 交给 ChatOps（命令与 AI 助手对话），回复与通知也经这条长连接发出。不需要公网地址，也不需要企业可信IP。
//
// 与 adapter/wecom（群机器人 Webhook，只出站）、adapter/wecomapp（自建应用，经 HTTPS 接口发、经公网回调收）
// 是三种通道，配置与行为都不同。
//
// 同一个机器人同一时间只能有一条长连接：新连接订阅成功会把旧的踢掉。所以 Init 只解析配置、不连网；第一次
// OnInbound（生产里 initEnabledChannels 在 Init 成功后马上调）时才起监督协程去连。保存前的检查与 outbox 的回退
// 只 Init 不 OnInbound，它们不会成为第二条连接；它们要发消息时借用进程里已经连上的那一条（见 Send）。
// 进程里同一个 BotID 由 bots 登记表保证只连一条：热重载时旧连接真正关掉以后，重建的实例才连。
package wecomaibot

import (
	"context"
	"errors"
	"fmt"
	"math/rand/v2"
	"sync"
	"sync/atomic"
	"time"

	"go.uber.org/zap"

	"github.com/sunerpy/pt-tools/global"
	"github.com/sunerpy/pt-tools/internal/notify"
	"github.com/sunerpy/pt-tools/internal/notify/adapter/outbound"
	"github.com/sunerpy/pt-tools/models"
)

// ChannelType 是通道类型（注册表的键，也写进绑定与审计的 channel_type）。
const ChannelType = "wecom_aibot"

// defaultWSURL 是长连接的地址（文档「WebSocket 连接地址」）。
const defaultWSURL = "wss://openws.work.weixin.qq.com"

// 长连接的状态。
const (
	stateWaiting int32 = iota
	stateConnected
	stateFailed
	// stateKicked：被别处的新连接顶替了，不自动重连
	stateKicked
)

// 时长的默认值（测试里调小，见 Channel 的字段）。
const (
	// defaultHeartbeat 是心跳间隔：文档建议每 30 秒一次。
	defaultHeartbeat = 30 * time.Second
	// defaultAckTimeout 是等订阅、回复、推送回执的时限。
	defaultAckTimeout = 10 * time.Second
	// defaultHandshake 是建连（含经代理、TLS 与 WebSocket 握手）的时限。
	defaultHandshake = 15 * time.Second
	// 断线重连的退避：从 2 秒起翻倍，最长 2 分钟；上一轮连上以后跑过 5 分钟，就从头算。
	defaultBackoffBase = 2 * time.Second
	defaultBackoffMax  = 2 * time.Minute
	defaultResetAfter  = 5 * time.Minute
	// 订阅被拒（Bot ID 或 Secret 不对等）的退避：从 1 分钟起翻倍，最长 10 分钟。文档说订阅请求有频率保护，
	// 不能反复请求；改对凭据保存以后会热重载、马上重连。
	defaultSubscribeWait    = time.Minute
	defaultSubscribeWaitMax = 10 * time.Minute
	// defaultClaimRetry：BotID 被另一个通道占着时多久重试一次登记。
	defaultClaimRetry = time.Minute
	// noticeTimeout 是回一条提示（名单外、不支持的消息类型）的时限。
	noticeTimeout = 20 * time.Second
)

// Channel 实现 notify.Channel、notify.ConfigChecker 与 notify.LinkStater。
type Channel struct {
	setup   setupBook
	mu      sync.RWMutex
	cfg     *Config
	confID  uint
	handler notify.InboundHandler

	// log 是通道自己的 logger（测试换成记录用的）；为空时用全局 logger
	log atomic.Pointer[zap.SugaredLogger]
	now func() time.Time
	// wsURL 不为空时替代长连接的地址；dialTLS 不为空时用它的 TLS 设置（测试连本地的假服务）
	wsURL   string
	dialTLS *tlsSettings

	inited   atomic.Bool
	closed   atomic.Bool
	state    atomic.Int32
	conflict atomic.Bool // BotID 被同一进程里的另一个通道占着
	// lastErr 是最近一次连接失败的原因：发不出消息时写进错误里
	lastErr atomic.Pointer[string]
	// cur 是此刻订阅成功、可以收发的连接；没连上时为 nil
	cur       atomic.Pointer[link]
	started   bool // 监督协程已经起了（c.mu 保护）
	closeOnce sync.Once

	// 生命周期：Init 时建好，Close 时取消（监督协程、进行中的处理与后台提示都收到取消）
	ctx    context.Context
	cancel context.CancelFunc
	// goMu 保护 stopping 与 wg.Add：Close 开始以后不再起新协程
	goMu     sync.Mutex
	stopping bool
	wg       sync.WaitGroup

	// 时长，0 取默认值（测试里调小）
	heartbeat time.Duration
	// readTimeout 是多久没收到任何帧（心跳的回执也算）就当连接已死；0 时是两个心跳间隔再加 15 秒
	readTimeout      time.Duration
	ackTimeout       time.Duration
	handshakeTimeout time.Duration
	backoffBase      time.Duration
	backoffMax       time.Duration
	resetAfter       time.Duration
	subscribeWait    time.Duration
	subscribeWaitMax time.Duration
	claimRetry       time.Duration
}

// New 新建一个通道实例。不起协程：保存前的检查经注册表新建实例只为检查配置。
func New() *Channel { return &Channel{now: time.Now} }

// Type 返回通道类型。
func (c *Channel) Type() string { return ChannelType }

// SupportsInbound 恒为 true：单聊或在群里 @ 机器人可以发命令、和 AI 助手对话。
func (c *Channel) SupportsInbound() bool { return true }

// CheckConfig 只检查配置、不连网：保存配置前调用。ConfigJSON 是明文。
func (c *Channel) CheckConfig(conf *models.NotificationConf) error {
	if conf == nil {
		return errors.New("NotificationConf 为空")
	}
	_, err := parseConfig(conf.ConfigJSON)
	return err
}

// Init 解析明文配置。不连网，也不起协程（见包注释）。
func (c *Channel) Init(_ context.Context, conf *models.NotificationConf) error {
	if conf == nil {
		return errors.New("NotificationConf 为空")
	}
	cfg, err := parseConfig(conf.ConfigJSON)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithCancel(context.Background())
	c.mu.Lock()
	c.cfg, c.confID = cfg, conf.ID
	c.ctx, c.cancel = ctx, cancel
	if c.now == nil {
		c.now = time.Now
	}
	c.mu.Unlock()
	c.state.Store(stateWaiting)
	c.inited.Store(true)
	return nil
}

// OnInbound 登记收到消息以后交给谁（MessageChain.Process）。第一次传入非空的 handler 时起监督协程去连长连接
// （见包注释）；排在进程级队列里、等着这个通道的消息在长连接订阅成功以后接着处理（inbox.go）。
func (c *Channel) OnInbound(handler notify.InboundHandler) {
	c.mu.Lock()
	c.handler = handler
	start := handler != nil && c.cfg != nil && !c.started && !c.closed.Load()
	if start {
		c.started = true
	}
	c.mu.Unlock()
	if start {
		c.spawn(c.supervise)
	}
}

// Healthy 报告通道能不能正常工作：已经初始化、没有关闭、长连接没有报错、没有被别处顶替、BotID 没有被别的通道占着。
// 为 false 时界面显示「异常」。
func (c *Channel) Healthy() bool {
	if !c.inited.Load() || c.closed.Load() || c.conflict.Load() {
		return false
	}
	s := c.state.Load()
	return s != stateFailed && s != stateKicked
}

// LinkState 报告长连接是不是真的连上了（订阅成功）：连上以后是 connected，其余时候是 waiting。
func (c *Channel) LinkState() string {
	if c.state.Load() == stateConnected && !c.closed.Load() {
		return notify.LinkConnected
	}
	return notify.LinkWaiting
}

// Close 只执行一次：标记关闭、取消生命周期（监督协程关掉连接，进行中的处理收到取消），再等自己的协程退出。
// BotID 的登记由监督协程在连接真正关掉以后释放。ctx 到期就返回 ctx.Err()，不卡关机；收尾在后台接着做完。
func (c *Channel) Close(ctx context.Context) error {
	c.closeOnce.Do(func() {
		c.closed.Store(true)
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

// config 是解析好的配置与通道编号。
func (c *Channel) config() (*Config, uint) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.cfg, c.confID
}

func (c *Channel) lifetime() context.Context {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.ctx
}

func (c *Channel) setState(s int32) {
	if !c.closed.Load() {
		c.state.Store(s)
	}
}

func (c *Channel) setLastErr(msg string) { c.lastErr.Store(&msg) }

func (c *Channel) lastError() string {
	if p := c.lastErr.Load(); p != nil {
		return *p
	}
	return ""
}

func (c *Channel) timing(v, def time.Duration) time.Duration {
	if v > 0 {
		return v
	}
	return def
}

/*
 * supervise 是长连接的监督协程：
 *  1. 先在 bots 登记 BotID。被这个通道的上一个实例占着（热重载时旧连接还没关掉）就等它释放；被别的通道占着就标异常、
 *     等对方释放（另外每分钟重试一次）。
 *  2. 连上、订阅、每 30 秒心跳，连接断了按退避重连；订阅被拒时等得更久（订阅有频率保护）。
 *  3. 收到 disconnected_event（别处用同一个机器人建了新连接）时不再重连：重连会把那边踢掉，两边来回互踢。
 *     确认别处不再用以后，在通知设置里重新保存这个通道（热重载）就会重连。
 *  4. 退出时（Close）连接已经关掉、读协程已经退出，这时才释放登记：重建的实例不会和它同时连着。
 */
func (c *Channel) supervise() {
	ctx := c.lifetime()
	cfg, confID := c.config()
	claimed := false
	defer func() {
		if claimed {
			bots.release(cfg.BotID, c)
		}
	}()
	for warned := false; ; warned = true {
		holder, ok, wake := bots.claim(cfg.BotID, c)
		if ok {
			claimed = true
			break
		}
		if holder == confID {
			if !warned {
				c.logger().Infof("企业微信智能机器人(%d): 上一个实例的长连接还没关掉，关掉以后马上接手", confID)
			}
		} else {
			c.conflict.Store(true)
			c.setLastErr(fmt.Sprintf("同一个机器人已被通道 #%d 使用（一个机器人只能给一个通道用）", holder))
			if !warned {
				c.logger().Warnf("企业微信智能机器人(%d): 同一个机器人已被通道 #%d 使用，这个通道不连长连接"+
					"（同一个机器人只能有一条长连接），那个通道停下以后马上接手", confID, holder)
			}
		}
		if !waitClaim(ctx, wake, c.timing(c.claimRetry, defaultClaimRetry)) {
			return
		}
	}
	c.conflict.Store(false)
	if err := chats.preload(cfg.BotID); err != nil {
		c.logger().Warnf("企业微信智能机器人(%d): %v", confID, err)
	}

	base := c.timing(c.backoffBase, defaultBackoffBase)
	wait := base
	subWait := c.timing(c.subscribeWait, defaultSubscribeWait)
	for {
		started := time.Now()
		linked, err := c.connectOnce(ctx, cfg)
		if ctx.Err() != nil {
			return
		}
		var se *subscribeError
		var delay time.Duration
		switch {
		case errors.Is(err, errKicked):
			c.setState(stateKicked)
			c.setLastErr(errKicked.Error() + "；pt-tools 不自动重连，确认别处不再用这个机器人以后，在通知设置里重新保存这个通道")
			c.logger().Warnf("企业微信智能机器人(%d): %v。pt-tools 不自动重连（重连会把那边踢掉）；"+
				"确认别处不再用这个机器人以后，在通知设置里重新保存这个通道就会重连", confID, errKicked)
			<-ctx.Done()
			return
		case errors.As(err, &se):
			c.setState(stateFailed)
			c.setLastErr(se.Error())
			delay = subWait
			subWait = min(subWait*2, c.timing(c.subscribeWaitMax, defaultSubscribeWaitMax))
			wait = base
			c.logger().Warnf("企业微信智能机器人(%d): %v；%s 后重试（改对 Bot ID 与 Secret 并保存以后会马上重连）",
				confID, se, delay)
		default:
			c.setState(stateFailed)
			msg := c.clean(cfg, err)
			c.setLastErr(msg)
			if linked {
				subWait = c.timing(c.subscribeWait, defaultSubscribeWait)
				if time.Since(started) >= c.timing(c.resetAfter, defaultResetAfter) {
					wait = base
				}
			}
			delay = wait
			wait = min(wait*2, c.timing(c.backoffMax, defaultBackoffMax))
			c.logger().Warnf("企业微信智能机器人(%d): 长连接中断: %s；%s 后重连", confID, msg, delay.Round(time.Millisecond))
		}
		if !sleepCtx(ctx, jitter(delay)) {
			return
		}
	}
}

// subscribeError 是订阅被企业微信拒绝（回执的 errcode 不是 0）。
type subscribeError struct {
	code int
	msg  string
}

func (e *subscribeError) Error() string {
	return fmt.Sprintf("订阅被企业微信拒绝（errcode=%d，%s）：请检查 Bot ID 与 Secret，以及机器人是不是选了「使用长连接」", e.code, e.msg)
}

// connectOnce 连一次：建连、订阅、心跳，直到连接断开或 ctx 取消。linked 报告这一轮订阅成功过没有。
// 返回以前连接一定已经关掉、读协程已经退出。
// 状态在订阅成功以前不变：第一轮是 waiting，失败以后重试期间一直是 failed（界面上显示异常），连上才是 connected。
func (c *Channel) connectOnce(ctx context.Context, cfg *Config) (bool, error) {
	ws, err := c.dial(ctx, cfg)
	if err != nil {
		return false, err
	}
	l := newLink(ws, c.timing(c.readTimeout, 2*c.timing(c.heartbeat, defaultHeartbeat)+15*time.Second), c.onCallback)
	go l.readLoop()
	defer l.close()
	a, err := l.request(ctx, cmdSubscribe, newReqID(cmdSubscribe),
		map[string]string{"bot_id": cfg.BotID, "secret": cfg.Secret}, c.timing(c.ackTimeout, defaultAckTimeout))
	if err != nil {
		return false, fmt.Errorf("订阅没有回执: %w", err)
	}
	if a.Code != 0 {
		return false, &subscribeError{code: a.Code, msg: outbound.Clean(a.Msg, cfg.Secret)}
	}
	c.cur.Store(l)
	defer c.cur.CompareAndSwap(l, nil)
	c.setState(stateConnected)
	c.lastErr.Store(nil)
	// 排着队、等这个实例连上的消息（热重载交接、订阅回执之后紧跟着到的回调）从这时起接着处理
	bots.linked()
	_, confID := c.config()
	c.logger().Infof("企业微信智能机器人(%d): 长连接已连上", confID)
	ticker := time.NewTicker(c.timing(c.heartbeat, defaultHeartbeat))
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return true, ctx.Err()
		case <-l.done:
			return true, l.err
		case <-ticker.C:
			if err := l.ping(); err != nil {
				_ = l.ws.Close()
			}
		}
	}
}

// clean 把错误写成能进日志与发送结果的一句话：去掉 Secret 与代理地址里的用户名密码。
func (c *Channel) clean(cfg *Config, err error) string {
	if err == nil {
		return "长连接意外结束"
	}
	secrets := []string{cfg.Secret}
	if p := proxyPassword(cfg.ProxyURL); p != "" {
		secrets = append(secrets, p)
	}
	return outbound.Clean(err.Error(), secrets...)
}

// waitClaim 等占着登记的实例释放（wake 关闭）或 retry 到期；ctx 取消时返回 false。
func waitClaim(ctx context.Context, wake <-chan struct{}, retry time.Duration) bool {
	timer := time.NewTimer(retry)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-wake:
	case <-timer.C:
	}
	return ctx.Err() == nil
}

func sleepCtx(ctx context.Context, d time.Duration) bool {
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-timer.C:
		return true
	}
}

// jitter 加上 0–50% 的抖动，避免多个实例同时重连。
func jitter(d time.Duration) time.Duration {
	if d <= 0 {
		return 0
	}
	return d + rand.N(d/2+1)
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
func (c *Channel) spawn(fn func()) bool {
	if !c.track() {
		return false
	}
	go func() {
		defer c.wg.Done()
		fn()
	}()
	return true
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
