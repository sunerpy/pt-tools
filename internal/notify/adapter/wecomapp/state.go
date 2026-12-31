package wecomapp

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
	// replayTTL 是去重表的有效期：回调的 timestamp 与当前时间最多差 5 分钟，同一条在前后 10 分钟里都认得出来。
	replayTTL = 10 * time.Minute
	dedupeMax = 10000
	// denyNoticeEvery 是给名单外的同一个人回提示的最短间隔。
	denyNoticeEvery = 10 * time.Minute
	throttleMax     = 1024
	// 每个来源 IP 每秒 10 个回调、最多攒 30 个（反向代理后面所有请求都是代理的 IP，所以不能太紧）。
	ipRate     = 10
	ipBurst    = 30
	maxIPLimit = 4096
	// 每个通道每秒 20 个回调、最多攒 60 个：签名与解密之前先挡住刷请求的。
	channelRate  = 20
	channelBurst = 60
)

var (
	// seen 按「企业 ID + AgentId + MsgId」去重（没有 MsgId 时按 nonce + timestamp）：企业微信 5 秒内收不到响应会重发，共 3 次。
	seen = newDedupe(replayTTL, dedupeMax)
	// denyNotices 是名单外提示的节流：同一个成员 10 分钟最多一次。
	denyNotices = newThrottle(denyNoticeEvery)
	// ipLimiters 是按来源 IP 的回调限流。
	ipLimiters = newKeyedLimiter(ipRate, ipBurst, maxIPLimit)
)

// resetForTest 清空进程级的状态，测试用。
func resetForTest() {
	seen.reset()
	denyNotices.reset()
	ipLimiters.reset()
	tokens.reset()
	limiters.reset()
	receivers.reset()
	inbox.reset()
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

// forget 把 key 移出表：这条消息没收下（排队的满了），企业微信重发时要能再处理。
func (d *dedupe) forget(key string) {
	d.mu.Lock()
	defer d.mu.Unlock()
	delete(d.at, key)
}

func (d *dedupe) prune(now time.Time) {
	for e := d.order.Front(); e != nil; e = d.order.Front() {
		if now.Sub(e.Value.(dedupeEntry).at) < d.ttl {
			return
		}
		d.drop(e)
	}
}

// drop 移掉一个顺序项；表里的同一个 key 只有记下的时间一致时才删（forget 以后又记下的不受影响）。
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
		t.last = map[string]time.Time{}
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

func (k *keyedLimiter) allow(key string) bool {
	k.mu.Lock()
	l := k.m[key]
	if l == nil {
		if len(k.m) >= k.max {
			k.m = map[string]*rate.Limiter{}
		}
		l = rate.NewLimiter(k.r, k.burst)
		k.m[key] = l
	}
	k.mu.Unlock()
	return l.Allow()
}

func (k *keyedLimiter) reset() {
	k.mu.Lock()
	defer k.mu.Unlock()
	k.m = map[string]*rate.Limiter{}
}
