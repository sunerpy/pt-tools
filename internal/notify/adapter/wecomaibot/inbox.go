package wecomaibot

import (
	"sync"
	"time"

	"go.uber.org/zap"

	"github.com/sunerpy/pt-tools/global"
	"github.com/sunerpy/pt-tools/internal/notify"
)

/*
 * 收下的消息按「会话 + 成员」排队、异步交给 ChatOps：同一个人在同一个会话里的消息一条处理完才处理下一条
 * （「/delete x」和随后的「确认」不会颠倒），不同的人并行，全局最多 16 条同时处理。读协程不等处理。
 *
 * 队列是进程级的，不属于某个通道实例：改任何一条通知设置都会关掉全部通道再重建（cmd 的热重载），长连接的消息回调
 * 没有应答与重推（文档没有写），排着队、还没开始处理的消息丢了就没了。所以它们留在这里，等同一个通道编号、同一个
 * 机器人重建出来的实例登记以后接着处理；正在处理的那一条随旧实例的 ctx 取消，与 Telegram、QQ、飞书一致。
 * 最多等 2 分钟，等不到（通道停用、换了机器人）就丢掉并记一条 Warn。
 */

const (
	// userQueueSize 是每个人排队（还没开始处理）的消息上限。
	userQueueSize = 8
	// maxHandlers 是全局同时处理的消息数（与 QQ、飞书相同）。
	maxHandlers = 16
	// handoffWait 是排着队的消息等新实例的最长时间。
	handoffWait = 2 * time.Minute
)

type inboxKey struct {
	conf uint
	chat string
	user string
}

type inboxItem struct {
	msg notify.InboundMessage
	// botID 是收下它的机器人：只交给同一个机器人的实例
	botID string
	// msgID 只用于日志
	msgID string
}

type inboxQueues struct {
	mu     sync.Mutex
	queues map[inboxKey][]inboxItem
	slots  chan struct{}
	// wait 是等新实例的时长（测试里调小）
	wait time.Duration
}

var inbox = newInbox()

func newInbox() *inboxQueues {
	return &inboxQueues{queues: map[inboxKey][]inboxItem{}, slots: make(chan struct{}, maxHandlers), wait: handoffWait}
}

// push 把消息排进这个人的队列；排着的满了返回 false。队列从空变成非空时起一个工作协程。
func (b *inboxQueues) push(key inboxKey, it inboxItem) bool {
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

// drain 一条一条处理这个人的消息，队列空了就退出（键从表里删掉，下一条进来时重新起）。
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

// run 把一条消息交给还在用这个机器人的实例；等不到实例时返回 false。
func (b *inboxQueues) run(it inboxItem) bool {
	b.mu.Lock()
	wait := b.wait
	b.mu.Unlock()
	deadline := time.Now().Add(wait)
	for {
		c, changed := bots.live(it.botID, it.msg.SourceConfID)
		if c != nil && c.track() {
			// 等处理槽时实例关掉了：这一条接着等重建的实例
			select {
			case b.slots <- struct{}{}:
				c.handle(it)
				<-b.slots
				c.wg.Done()
				return true
			case <-c.lifetime().Done():
				c.wg.Done()
				continue
			}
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

// dropAll 丢掉这个人排着的全部消息（第一条 first 已经取出来了）。
func (b *inboxQueues) dropAll(key inboxKey, first inboxItem) {
	b.mu.Lock()
	n := len(b.queues[key]) + 1
	b.queues[key] = nil
	wait := b.wait
	b.mu.Unlock()
	inboxLogger().Warnf("企业微信智能机器人(%d): 通道关掉以后 %s 内没有重建，丢掉 %d 条排队的消息 user=%s msgid=%s",
		key.conf, wait, n, key.user, shorten(first.msgID, 64))
}

// setWait 改等新实例的时长（测试用）。
func (b *inboxQueues) setWait(d time.Duration) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.wait = d
}

func (b *inboxQueues) reset() {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.queues = map[inboxKey][]inboxItem{}
	b.wait = handoffWait
}

// handle 把消息交给 MessageChain（ctx 是实例的生命周期，Close 时取消）。
func (c *Channel) handle(it inboxItem) {
	c.mu.RLock()
	h, ctx, confID := c.handler, c.ctx, c.confID
	c.mu.RUnlock()
	if h == nil || ctx == nil || ctx.Err() != nil {
		return
	}
	if err := h(ctx, it.msg); err != nil && ctx.Err() == nil {
		c.logger().Warnf("企业微信智能机器人(%d): 处理消息失败 user=%s msgid=%s: %v", confID, it.msg.ChannelUserID, shorten(it.msgID, 64), err)
	}
}

func inboxLogger() *zap.SugaredLogger {
	if l := global.GetSloggerSafe(); l != nil {
		return l
	}
	return zap.NewNop().Sugar()
}
