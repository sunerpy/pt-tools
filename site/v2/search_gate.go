package v2

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"
)

// 站点自己限制搜索频率时（HDSky：两次打开种子列表或搜索要隔 60 秒，否则回标题 403 的「请求过于频繁，限制访问间隔 60 秒/次」页），
// 站点定义写 SearchInterval，同一个站点的每一次搜索（刷流读列表、追剧与按条目搜索、网页与 App 的搜索都走 Search）
// 按它排队：一次只发一个，上一次请求结束以后满一个间隔才发下一个；轮到的时刻还在调用方的时限以内就等，等不到就不发请求、
// 回 ErrSearchThrottled。以前只有刷流在一轮里隔开两次读列表，追剧一个订阅连着搜两个关键字、按条目搜索几个关键字同时搜，
// 第二次总被站点挡下（2026-12-08 生产一天 21 次）。
//
// 间隔从上一次请求结束时算、不从开始时算：请求经代理要好几秒，站点收到请求的时刻在发出与收到回应之间，按开始算时
// 站点看到的间隔会比 SearchInterval 短。站点实例重建（改 Cookie、CookieCloud 同步、改站点代理）时用 CarrySearchPacing
// 把排队交给新实例。

// ErrSearchThrottled 是本地按站点的搜索间隔没有发出去的搜索：轮到它的时候调用方已经等不了了。它也算限流（errors.Is 认
// ErrRateLimited）：刷流照样不再读这个站点，重试也不会重试它。
var ErrSearchThrottled = fmt.Errorf("%w: 本地按站点要求的搜索间隔没有发出", ErrRateLimited)

// searchGateMinRequest 是轮到以后至少要留给请求本身的时间：调用方剩下的时间不够时不排队。
const searchGateMinRequest = 5 * time.Second

// SearchThrottledError 说明为什么没搜：站点要求的间隔，还要等多久（0 是现在就能搜、但调用方剩下的时间不够发一次请求）。
type SearchThrottledError struct {
	Interval time.Duration
	Wait     time.Duration
}

func (e *SearchThrottledError) Error() string {
	if ceilSec(e.Wait) == 0 {
		return fmt.Sprintf("站点要求两次搜索至少隔 %d 秒，剩下的时间不够发一次搜索，这次没搜", ceilSec(e.Interval))
	}
	return fmt.Sprintf("站点要求两次搜索至少隔 %d 秒，还要等 %d 秒才能再搜，这次没搜", ceilSec(e.Interval), ceilSec(e.Wait))
}

// Unwrap 让 errors.Is(err, ErrSearchThrottled) 与 errors.Is(err, ErrRateLimited) 成立。
func (e *SearchThrottledError) Unwrap() error { return ErrSearchThrottled }

// IsSearchThrottled 报告 err 是不是本地按搜索间隔没有发出的搜索（不是站点回的限流）。
func IsSearchThrottled(err error) bool { return errors.Is(err, ErrSearchThrottled) }

func ceilSec(d time.Duration) int64 {
	if d <= 0 {
		return 0
	}
	return int64((d + time.Second - 1) / time.Second)
}

// SearchPacer 是按搜索间隔排队的站点实例：NextSearch 是下一次搜索最早能发出去的时刻（没有间隔、或者现在就能发时不晚于现在）。
// 刷流读列表前用它算要等多久（见 scheduler 的 brushLister.ready）。
type SearchPacer interface {
	NextSearch() time.Time
}

// searchGateHolder 是带搜索排队的站点实例（BaseSite 与内嵌它的站点）。
type searchGateHolder interface {
	searchGate() *searchGate
	setSearchGate(*searchGate)
}

// CarrySearchPacing 让站点重建以后的新实例 next 接着用旧实例 old 的搜索排队（两个是同一个站点时）：
// 改了凭证、站点代理而重建实例时，刚发过的搜索仍然算数，新实例不会马上再搜一次撞上站点的限流。
// old 为 nil、不是同一个站点、或者不排队的实例不动。
func CarrySearchPacing(old, next Site) {
	if old == nil || next == nil || old.ID() != next.ID() {
		return
	}
	o, ok1 := old.(searchGateHolder)
	n, ok2 := next.(searchGateHolder)
	if !ok1 || !ok2 {
		return
	}
	if g := o.searchGate(); g != nil {
		n.setSearchGate(g)
	}
}

// searchClock 是搜索排队用的时钟与等待：生产按真实时间；测试用 SetSearchGateClockForTest 换成假时钟。
var searchClock = struct {
	mu    sync.RWMutex
	now   func() time.Time
	sleep func(context.Context, time.Duration) error
}{now: time.Now, sleep: sleepUntilDone}

// sleepUntilDone 等 d；ctx 先结束时回 ctx.Err()。
func sleepUntilDone(ctx context.Context, d time.Duration) error {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}

// SetSearchGateClockForTest 换掉搜索排队用的时钟与等待（刷流用假时钟读 HDSky 这类有搜索间隔的站点时，排队也按假时钟），
// 返回换回去的函数。只给测试用。
func SetSearchGateClockForTest(now func() time.Time, sleep func(context.Context, time.Duration) error) (restore func()) {
	searchClock.mu.Lock()
	oldNow, oldSleep := searchClock.now, searchClock.sleep
	searchClock.now, searchClock.sleep = now, sleep
	searchClock.mu.Unlock()
	return func() {
		searchClock.mu.Lock()
		searchClock.now, searchClock.sleep = oldNow, oldSleep
		searchClock.mu.Unlock()
	}
}

func gateClock() (func() time.Time, func(context.Context, time.Duration) error) {
	searchClock.mu.RLock()
	defer searchClock.mu.RUnlock()
	return searchClock.now, searchClock.sleep
}

// searchGate 是一个站点的搜索排队：turn 是发请求的资格（一次只给一个），next 是上一次请求结束以后满一个间隔的时刻，
// pending 是拿着或等着资格的搜索有几个。
type searchGate struct {
	mu      sync.Mutex
	next    time.Time
	pending int
	turn    chan struct{}
}

func newSearchGate() *searchGate { return &searchGate{turn: make(chan struct{}, 1)} }

// estimate 是现在来排的搜索最早几时能发：前面每有一个拿着或等着的搜索，至少再晚一个间隔（它结束以后才开始算）。
// 只是下限：请求本身要的时间算不进来。调用方持有 g.mu。
func (g *searchGate) estimate(now time.Time, interval time.Duration) time.Time {
	at := g.next
	if at.Before(now) {
		at = now
	}
	return at.Add(time.Duration(g.pending) * interval)
}

// tooLate 报告调用方等到 at 以后还够不够发一次请求（见 searchGateMinRequest）。
func tooLate(ctx context.Context, at time.Time) bool {
	deadline, ok := ctx.Deadline()
	return ok && at.Add(searchGateMinRequest).After(deadline)
}

// acquire 排一次搜索：拿到发请求的资格、等到上一次请求结束满 interval，返回 done；请求发出以后（不论成败）调用 done(true)，
// 从那一刻起再隔 interval 才轮到下一个；没发出去时调用 done(false)，不改下一次的时刻。interval 为 0 时不排队。
//
// 调用方等不到轮到的时刻（还要给请求留 searchGateMinRequest）时不排队、回 SearchThrottledError；排着的时候时限到了也一样。
// 调用方取消了回 ctx.Err()，不占位。
func (g *searchGate) acquire(ctx context.Context, interval time.Duration) (done func(sent bool), err error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if interval <= 0 {
		return func(bool) {}, nil
	}
	nowFn, sleep := gateClock()

	g.mu.Lock()
	now := nowFn()
	if at := g.estimate(now, interval); tooLate(ctx, at) {
		g.mu.Unlock()
		return nil, &SearchThrottledError{Interval: interval, Wait: at.Sub(now)}
	}
	g.pending++
	g.mu.Unlock()

	select {
	case g.turn <- struct{}{}:
	case <-ctx.Done():
		g.mu.Lock()
		g.pending--
		left := nowFn()
		at := g.estimate(left, interval)
		g.mu.Unlock()
		if errors.Is(ctx.Err(), context.DeadlineExceeded) {
			return nil, &SearchThrottledError{Interval: interval, Wait: at.Sub(left)}
		}
		return nil, ctx.Err()
	}

	// 轮到了：前面的请求已经结束，按它结束的时刻再算一次
	g.mu.Lock()
	now = nowFn()
	at := g.next
	if at.Before(now) {
		at = now
	}
	if tooLate(ctx, at) {
		g.pending--
		<-g.turn
		g.mu.Unlock()
		return nil, &SearchThrottledError{Interval: interval, Wait: at.Sub(now)}
	}
	g.mu.Unlock()

	var once sync.Once
	done = func(sent bool) {
		once.Do(func() {
			g.mu.Lock()
			if sent {
				if n := nowFn().Add(interval); n.After(g.next) {
					g.next = n
				}
			}
			g.pending--
			<-g.turn
			g.mu.Unlock()
		})
	}
	if d := at.Sub(now); d > 0 {
		if err := sleep(ctx, d); err != nil {
			done(false)
			return nil, err
		}
	}
	return done, nil
}

// nextAt 是现在来排的搜索最早能发出去的时刻（见 estimate）；从没搜过、也没有在排的时是零值。
func (g *searchGate) nextAt(interval time.Duration) time.Time {
	nowFn, _ := gateClock()
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.pending == 0 {
		return g.next
	}
	return g.estimate(nowFn(), interval)
}
