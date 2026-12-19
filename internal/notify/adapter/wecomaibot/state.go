package wecomaibot

import (
	"container/list"
	"sync"
	"time"

	"golang.org/x/time/rate"
)

/*
 * 进程级的状态：不随热重载丢失。改任何一条通知设置都会关掉全部通道实例再全量重建（cmd 的热重载），
 * 这几张表要跨实例有效。
 */

const (
	// seenTTL 是消息去重表的有效期。文档说 msgid「用于事件排重」，没写重推的时间；按半小时记。
	seenTTL = 30 * time.Minute
	seenMax = 10000
	// replyWindow 是收到消息以后能回复的时长：文档写的是 24 小时，留 5 分钟余量。
	replyWindow = 24*time.Hour - 5*time.Minute
	repliesMax  = 10000
	// denyNoticeEvery 是给名单外的同一个人回提示的最短间隔。
	denyNoticeEvery = 10 * time.Minute
	throttleMax     = 1024
)

// 每个会话每分钟最多 30 条、每小时最多 1000 条（回复与主动推送合计，文档「回复普通消息」与「主动推送消息」）。
// 自己限速：每分钟 15 条、桶里最多 10 个令牌，任意一分钟最多 25 条、任意一小时最多 910 条。
const (
	sendPerMinute = 15
	sendBurst     = 10
	maxLimiters   = 1024
)

var (
	// seen 按「BotID + msgid」去重。
	seen = newDedupe(seenTTL, seenMax)
	// replies 记下每个消息回调的 req_id 属于哪个会话：回复时用回复帧（aibot_respond_msg）要它。
	replies = newReplyBook(replyWindow, repliesMax)
	// denyNotices 是名单外提示的节流：同一个人 10 分钟最多一次。
	denyNotices = newThrottle(denyNoticeEvery)
	// limiters 是按「BotID + 会话」的发送限速。
	limiters = newKeyedLimiter(rate.Limit(float64(sendPerMinute)/60), sendBurst, maxLimiters)
	// bots 是 BotID → 正在用它连长连接的通道实例。
	bots = newBotHub()
)

// resetForTest 清空进程级的状态，测试用。
func resetForTest() {
	seen.reset()
	replies.reset()
	denyNotices.reset()
	limiters.reset()
	bots.reset()
	chats.reset()
	inbox.reset()
}

/*
 * botHub 保证进程里同一个 BotID 只有一条长连接：企业微信对同一个机器人只保留一条，新连接订阅成功会踢掉旧的。
 *
 * 实例在连长连接以前先登记（claim），连接真正关掉、读协程退出以后才释放（release）。热重载时旧实例还没断开，
 * 重建的实例就等着：释放的那一刻被叫醒（wake），所以两条连接不会同时存在。另一个通道（编号不同）用着同一个
 * BotID 时，这个通道不连，标异常，等对方释放。
 */
type botHub struct {
	mu      sync.Mutex
	holders map[string]*Channel
	wake    map[string]chan struct{}
	// changed 在有实例登记、或者长连接订阅成功时关闭并换新：等着交接的消息队列据此醒来（inbox.go）
	changed chan struct{}
}

func newBotHub() *botHub {
	return &botHub{holders: map[string]*Channel{}, wake: map[string]chan struct{}{}, changed: make(chan struct{})}
}

// claim 登记 c 用 botID。被别的实例占着时返回占着的通道编号与释放时关闭的 chan。
func (h *botHub) claim(botID string, c *Channel) (holder uint, ok bool, wake <-chan struct{}) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if cur := h.holders[botID]; cur != nil && cur != c {
		w := h.wake[botID]
		if w == nil {
			w = make(chan struct{})
			h.wake[botID] = w
		}
		return cur.confID, false, w
	}
	h.holders[botID] = c
	close(h.changed)
	h.changed = make(chan struct{})
	return c.confID, true, nil
}

// release 释放 c 对 botID 的登记，并叫醒等着的实例。
func (h *botHub) release(botID string, c *Channel) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.holders[botID] != c {
		return
	}
	delete(h.holders, botID)
	if w := h.wake[botID]; w != nil {
		close(w)
		delete(h.wake, botID)
	}
}

// owner 是正在用 botID 的实例；没有时为 nil。
func (h *botHub) owner(botID string) *Channel {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.holders[botID]
}

// live 是这个通道编号、这个 BotID 的、还没关闭、长连接已经订阅成功的实例；changed 在下一次有实例登记或连上时关闭。
// 没连上的不算：交给它的消息回复不出去。热重载时新实例登记 BotID 以后还要建连、订阅，排着队的消息等它连上。
func (h *botHub) live(botID string, confID uint) (*Channel, <-chan struct{}) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if c := h.holders[botID]; c != nil && c.confID == confID && !c.closed.Load() {
		if l := c.cur.Load(); l != nil && l.alive() {
			return c, h.changed
		}
	}
	return nil, h.changed
}

// linked 在一条长连接订阅成功、可以收发以后调用：叫醒等着交接的消息队列。
func (h *botHub) linked() {
	h.mu.Lock()
	defer h.mu.Unlock()
	close(h.changed)
	h.changed = make(chan struct{})
}

func (h *botHub) reset() {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.holders = map[string]*Channel{}
	for _, w := range h.wake {
		close(w)
	}
	h.wake = map[string]chan struct{}{}
}

// dedupe 是带过期的去重表，最多 max 条，满了丢最旧的。
type dedupe struct {
	mu    sync.Mutex
	ttl   time.Duration
	max   int
	now   func() time.Time
	at    map[string]time.Time
	order *list.List // dedupeEntry，按记下的先后
}

type dedupeEntry struct {
	key string
	at  time.Time
}

func newDedupe(ttl time.Duration, maxEntries int) *dedupe {
	return &dedupe{ttl: ttl, max: maxEntries, now: time.Now, at: map[string]time.Time{}, order: list.New()}
}

// check 记下 key，返回它之前是否已经在表里（且没过期）。
func (d *dedupe) check(key string) bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	now := d.now()
	d.prune(now)
	if t, ok := d.at[key]; ok && now.Sub(t) < d.ttl {
		return true
	}
	d.at[key] = now
	d.order.PushBack(dedupeEntry{key: key, at: now})
	for len(d.at) > d.max && d.order.Len() > 0 {
		d.drop(d.order.Front())
	}
	return false
}

func (d *dedupe) prune(now time.Time) {
	for e := d.order.Front(); e != nil; e = d.order.Front() {
		if now.Sub(e.Value.(dedupeEntry).at) < d.ttl {
			return
		}
		d.drop(e)
	}
}

// drop 移掉一个顺序项；表里的同一个 key 只有记下的时间一致时才删。
func (d *dedupe) drop(e *list.Element) {
	ent := e.Value.(dedupeEntry)
	d.order.Remove(e)
	if t, ok := d.at[ent.key]; ok && t.Equal(ent.at) {
		delete(d.at, ent.key)
	}
}

func (d *dedupe) reset() {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.at = map[string]time.Time{}
	d.order.Init()
	d.now = time.Now
}

// replyRef 是一个消息回调能回复到哪：会话 ID 与类型。
type replyRef struct {
	chatID string
	group  bool
	at     time.Time
}

// replyBook 是 req_id → 会话的表，过了回复时限的丢掉，最多 max 条。
type replyBook struct {
	mu    sync.Mutex
	ttl   time.Duration
	max   int
	now   func() time.Time
	m     map[string]replyRef
	order *list.List // string（键），按记下的先后
}

func newReplyBook(ttl time.Duration, maxEntries int) *replyBook {
	return &replyBook{ttl: ttl, max: maxEntries, now: time.Now, m: map[string]replyRef{}, order: list.New()}
}

func (b *replyBook) put(key string, ref replyRef) {
	b.mu.Lock()
	defer b.mu.Unlock()
	ref.at = b.now()
	if _, ok := b.m[key]; !ok {
		b.order.PushBack(key)
	}
	b.m[key] = ref
	for len(b.m) > b.max && b.order.Len() > 0 {
		delete(b.m, b.order.Remove(b.order.Front()).(string))
	}
}

// get 返回还在回复时限里的记录。
func (b *replyBook) get(key string) (replyRef, bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	now := b.now()
	for e := b.order.Front(); e != nil; e = b.order.Front() {
		k := e.Value.(string)
		if r, ok := b.m[k]; ok && now.Sub(r.at) < b.ttl {
			break
		}
		delete(b.m, k)
		b.order.Remove(e)
	}
	r, ok := b.m[key]
	if !ok || now.Sub(r.at) >= b.ttl {
		return replyRef{}, false
	}
	return r, true
}

func (b *replyBook) reset() {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.m = map[string]replyRef{}
	b.order.Init()
	b.now = time.Now
}

// throttle 限制同一个 key 在 every 之内只放行一次。
type throttle struct {
	mu    sync.Mutex
	every time.Duration
	now   func() time.Time
	last  map[string]time.Time
}

func newThrottle(every time.Duration) *throttle {
	return &throttle{every: every, now: time.Now, last: map[string]time.Time{}}
}

func (t *throttle) allow(key string) bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	now := t.now()
	if last, ok := t.last[key]; ok && now.Sub(last) < t.every {
		return false
	}
	if len(t.last) >= throttleMax {
		for k, v := range t.last {
			if now.Sub(v) >= t.every {
				delete(t.last, k)
			}
		}
		if len(t.last) >= throttleMax {
			t.last = map[string]time.Time{}
		}
	}
	t.last[key] = now
	return true
}

func (t *throttle) reset() {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.last = map[string]time.Time{}
	t.now = time.Now
}

// keyedLimiter 是按键分开的令牌桶表，最多 max 个键，满了整表重来。
type keyedLimiter struct {
	mu    sync.Mutex
	m     map[string]*rate.Limiter
	r     rate.Limit
	burst int
	max   int
}

func newKeyedLimiter(r rate.Limit, burst, maxKeys int) *keyedLimiter {
	return &keyedLimiter{m: map[string]*rate.Limiter{}, r: r, burst: burst, max: maxKeys}
}

func (k *keyedLimiter) get(key string) *rate.Limiter {
	k.mu.Lock()
	defer k.mu.Unlock()
	l := k.m[key]
	if l == nil {
		if len(k.m) >= k.max {
			k.m = map[string]*rate.Limiter{}
		}
		l = rate.NewLimiter(k.r, k.burst)
		k.m[key] = l
	}
	return l
}

func (k *keyedLimiter) reset() {
	k.mu.Lock()
	defer k.mu.Unlock()
	k.m = map[string]*rate.Limiter{}
}
