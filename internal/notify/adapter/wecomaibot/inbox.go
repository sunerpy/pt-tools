package wecomaibot

import (
	"sync"
	"time"

	"go.uber.org/zap"

	"github.com/sunerpy/pt-tools/global"
	"github.com/sunerpy/pt-tools/internal/notify"
)

/*
 * 收下的消息按「机器人 + 会话 + 成员」排队、异步交给 ChatOps：同一个人在同一个会话里的消息一条处理完才处理下一条
 * （「/delete x」和随后的「确认」不会颠倒），不同的人并行，全局最多 16 条同时处理。读协程不等处理。
 *
 * 队列是进程级的，不属于某个通道实例：改任何一条通知设置都会关掉全部通道再重建（cmd 的热重载），长连接的消息回调
 * 没有应答与重推（文档没有写），排着队、还没开始处理的消息丢了就没了。所以它们留在这里，等同一个通道编号、同一个
 * 机器人重建出来的实例连上长连接（订阅成功，回复发得出去）以后接着处理；正在处理的那一条随旧实例的 ctx 取消，与 Telegram、QQ、飞书一致。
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
	botID string
	conf  uint
	chat  string
	user  string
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
	// afterTrack 不为空时，在登记了要等的协程以后、等处理槽以前调用（测试用：在这里关掉实例）
	afterTrack func(*Channel)
}

var inbox = newInbox()

func newInbox() *inboxQueues {
	return &inboxQueues{queues: map[inboxKey][]inboxItem{}, slots: make(chan struct{}, maxHandlers), wait: handoffWait}
}

// push 把消息排进这个人的队列；排着的满了返回 false。队列从空变成非空时起一个工作协程。
func (b *inboxQueues) push(it inboxItem) bool {
	// 排队和交接使用同一份身份，旧实例超时不会清空其他应用或机器人的消息。
	key := inboxKey{conf: it.msg.SourceConfID, user: it.msg.ChannelUserID, botID: it.botID, chat: it.msg.ChatID}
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
	wait, afterTrack := b.wait, b.afterTrack
	b.mu.Unlock()
	deadline := time.Now().Add(wait)
	for {
		c, changed := bots.live(it.botID, it.msg.SourceConfID)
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
// 不能把消息交给关掉的实例（它的 handle 看到 ctx 取消就不处理，消息就丢了）。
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
	c.handle(it)
	return true
}

// dropAll 在仍然没有实例时丢掉这个人排着的全部消息（第一条 first 已经取出来了）。
func (b *inboxQueues) dropAll(key inboxKey, first inboxItem) {
	b.mu.Lock()
	// 等待超时和清队列之间可能已重新连上，锁内复查，避免带走新到的消息。
	n := 1
	if c, _ := bots.live(key.botID, key.conf); c == nil {
		n += len(b.queues[key])
		b.queues[key] = nil
	}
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

// handle 把消息交给 MessageChain（ctx 是实例的生命周期，Close 时取消）。名单按这个实例的配置再查一次：
// 排着队的消息可能是热重载以前收下的，新配置已经把这个人移出了名单。
func (c *Channel) handle(it inboxItem) {
	c.mu.RLock()
	h, ctx, confID, cfg := c.handler, c.ctx, c.confID, c.cfg
	c.mu.RUnlock()
	if h == nil || ctx == nil || ctx.Err() != nil || cfg == nil {
		return
	}
	if !cfg.permitted(it.msg.ChannelUserID) {
		c.logger().Infof("企业微信智能机器人(%d): 这个人已经不在名单里，不再处理排队的消息 user=%s msgid=%s",
			confID, it.msg.ChannelUserID, shorten(it.msgID, 64))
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
