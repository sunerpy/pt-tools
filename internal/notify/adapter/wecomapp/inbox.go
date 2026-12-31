package wecomapp

import (
	"context"
	"sync"
	"time"

	"go.uber.org/zap"

	"github.com/sunerpy/pt-tools/global"
	"github.com/sunerpy/pt-tools/internal/notify"
)

/*
 * 收下的消息按「应用 + 成员」排队、异步交给 ChatOps：同一个成员的消息一条处理完才处理下一条（「/delete x」和随后的「确认」不会颠倒），
 * 不同成员并行，全局最多 16 条同时处理。
 *
 * 队列是进程级的，不属于某个通道实例：改任何一条通知设置都会关掉全部通道再重建（cmd 的热重载），而这些消息已经回过
 * 企业微信 200，不会再重发。所以排着队、还没开始处理的消息留在这里，等同一个通道编号、同一个应用重建出来的实例
 * 登记回调以后接着处理；正在处理的那一条随旧实例的 ctx 取消，与 Telegram、QQ、飞书一致。最多等 2 分钟，
 * 等不到（通道停用、关了接收消息、换了应用）就丢掉并记一条 Warn。
 */

const (
	// userQueueSize 是每个成员排队（还没开始处理）的消息上限。
	userQueueSize = 8
	// maxHandlers 是全局同时处理的消息数（与 QQ、飞书相同）。
	maxHandlers = 16
	// handoffWait 是排着队的消息等新实例的最长时间。
	handoffWait = 2 * time.Minute
)

type inboxKey struct {
	scope string
	conf  uint
	user  string
}

type inboxItem struct {
	msg notify.InboundMessage
	// scope 是收下它的应用（企业 ID + AgentId）：只交给同一个应用的实例
	scope string
	// msgID 只用于日志
	msgID string
}

type inboxQueues struct {
	mu     sync.Mutex
	queues map[inboxKey][]inboxItem
	slots  chan struct{}
	// wait 是等新实例的时长（测试里调小）
	wait time.Duration
	// afterTrack 不为空时，在登记了要等的协程以后、等处理槽以前调用（测试用：在这里关掉实例）
	afterTrack func(*Channel)
}

var inbox = newInbox()

func newInbox() *inboxQueues {
	return &inboxQueues{queues: map[inboxKey][]inboxItem{}, slots: make(chan struct{}, maxHandlers), wait: handoffWait}
}

// push 把消息排进这个成员的队列；排着的满了返回 false。队列从空变成非空时起一个工作协程。
func (b *inboxQueues) push(it inboxItem) bool {
	// 排队和交接使用同一份身份，旧实例超时不会清空其他应用或机器人的消息。
	key := inboxKey{conf: it.msg.SourceConfID, user: it.msg.ChannelUserID, scope: it.scope}
	b.mu.Lock()
	defer b.mu.Unlock()
	items, running := b.queues[key]
	if len(items) >= userQueueSize {
		return false
	}
	b.queues[key] = append(items, it)
	if !running {
		go b.drain(key)
	}
	return true
}

// drain 一条一条处理这个成员的消息，队列空了就退出（键从表里删掉，下一条进来时重新起）。
func (b *inboxQueues) drain(key inboxKey) {
	for {
		b.mu.Lock()
		items := b.queues[key]
		if len(items) == 0 {
			delete(b.queues, key)
			b.mu.Unlock()
			return
		}
		it := items[0]
		b.queues[key] = items[1:]
		b.mu.Unlock()
		if !b.run(it) {
			b.dropAll(key, it)
		}
	}
}

// run 把一条消息交给还在收消息的实例；等不到实例时返回 false。
func (b *inboxQueues) run(it inboxItem) bool {
	b.mu.Lock()
	wait, afterTrack := b.wait, b.afterTrack
	b.mu.Unlock()
	deadline := time.Now().Add(wait)
	for {
		c, changed := receivers.live(it.msg.SourceConfID, it.scope)
		if c != nil && c.track() {
			if afterTrack != nil {
				afterTrack(c)
			}
			if b.handleOn(c, it) {
				return true
			}
			// 等处理槽时实例关掉了：这一条接着等重建的实例
			continue
		}
		left := time.Until(deadline)
		if left <= 0 {
			return false
		}
		timer := time.NewTimer(left)
		select {
		case <-changed:
		case <-timer.C:
		}
		timer.Stop()
	}
}

// handleOn 等一个处理槽，把消息交给实例 c（调用方已经 track 过，这里负责 wg.Done）。c 在这期间关掉时返回 false。
// 处理槽与 Done 同时就绪时 select 随机选一个，所以拿到处理槽以后再看一次生命周期：已经取消的把槽还回去，
// 不能把消息交给关掉的实例（它的 ctx 已经取消，消息会被丢掉）。
func (b *inboxQueues) handleOn(c *Channel, it inboxItem) bool {
	defer c.wg.Done()
	life := c.lifetime()
	select {
	case b.slots <- struct{}{}:
	case <-life.Done():
		return false
	}
	defer func() { <-b.slots }()
	if life.Err() != nil {
		return false
	}
	return c.handle(it)
}

// dropAll 在仍然没有实例时丢掉这个成员排着的全部消息（第一条 first 已经取出来了）。
func (b *inboxQueues) dropAll(key inboxKey, first inboxItem) {
	b.mu.Lock()
	// 等待超时和清队列之间可能已重新连上，锁内复查，避免带走新到的消息。
	n := 1
	if c, _ := receivers.live(key.conf, key.scope); c == nil {
		n += len(b.queues[key])
		b.queues[key] = nil
	}
	wait := b.wait
	b.mu.Unlock()
	inboxLogger().Warnf("企业微信自建应用(%d): 通道关掉以后 %s 内没有重新启用接收消息，丢掉 %d 条排队的消息 user=%s msg_id=%s",
		key.conf, wait, n, key.user, first.msgID)
}

// setWait 改等新实例的时长（测试用）。
func (b *inboxQueues) setWait(d time.Duration) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.wait = d
}

// setAfterTrack 设置登记以后、等处理槽以前的钩子（测试用）。
func (b *inboxQueues) setAfterTrack(fn func(*Channel)) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.afterTrack = fn
}

func (b *inboxQueues) reset() {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.queues = map[inboxKey][]inboxItem{}
	b.wait = handoffWait
	b.afterTrack = nil
}

// lifetime 是实例的生命周期 ctx（Init 以后才有；live 只返回登记过回调的实例，那时一定 Init 过）。
func (c *Channel) lifetime() context.Context {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.ctx
}

// handle 把消息交给 MessageChain（ctx 是实例的生命周期，Close 时取消）。名单按这个实例的配置再查一次：
// 排着队的消息可能是热重载以前收下的，新配置已经把这个人移出了名单。
func (c *Channel) handle(it inboxItem) bool {
	c.mu.RLock()
	// 取到处理槽以前，回调可能已撤下而旧通道尚未关闭。让新实例接手。
	if c.callbackRevoked || c.closed.Load() {
		c.mu.RUnlock()
		return false
	}
	h, ctx, cfg := c.handler, c.ctx, c.cfg
	c.mu.RUnlock()
	if h == nil || ctx == nil || cfg == nil {
		return true
	}
	if !cfg.permitted(it.msg.ChannelUserID) {
		c.logger().Infof("企业微信自建应用(%d): 这个人已经不在名单里，不再处理排队的消息 user=%s msg_id=%s", c.confID, it.msg.ChannelUserID, it.msgID)
		return true
	}
	if err := h(ctx, it.msg); err != nil && ctx.Err() == nil {
		c.logger().Warnf("企业微信自建应用(%d): 处理消息失败 user=%s msg_id=%s: %v", c.confID, it.msg.ChannelUserID, it.msgID, err)
	}
	return true
}

func inboxLogger() *zap.SugaredLogger {
	if l := global.GetSloggerSafe(); l != nil {
		return l
	}
	return zap.NewNop().Sugar()
}
