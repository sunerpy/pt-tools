package v2

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"
)

// 站点自己限制搜索频率时（HDSky：两次打开种子列表或搜索要隔 60 秒，否则回标题 403 的「请求过于频繁，限制访问间隔 60 秒/次」页），
// 站点定义写 SearchInterval，同一个站点实例的每一次搜索（刷流读列表、追剧与按条目搜索、网页与 App 的搜索都走 Search）
// 按它排队：轮到的时刻还在调用方的时限以内就等，等不到就不发请求、回 ErrSearchThrottled。以前只有刷流在一轮里隔开两次读列表，
// 追剧一个订阅连着搜两个关键字、按条目搜索几个关键字同时搜，第二次总被站点挡下（2026-12-08 生产一天 21 次）。

// ErrSearchThrottled 是本地按站点的搜索间隔没有发出去的搜索：轮到它的时候调用方已经等不了了。它也算限流（errors.Is 认
// ErrRateLimited）：刷流照样不再读这个站点，重试也不会重试它。
var ErrSearchThrottled = fmt.Errorf("%w: 本地按站点要求的搜索间隔没有发出", ErrRateLimited)

// searchGateMinRequest 是轮到以后至少要留给请求本身的时间：调用方剩下的时间不够时不排队。
const searchGateMinRequest = 5 * time.Second

// SearchThrottledError 说明为什么没搜：站点要求的间隔，还要等多久。
type SearchThrottledError struct {
	Interval time.Duration
	Wait     time.Duration
}

func (e *SearchThrottledError) Error() string {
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

// searchGate 是一个站点实例的搜索排队：next 是下一次搜索最早能发出去的时刻。
type searchGate struct {
	mu   sync.Mutex
	next time.Time
}

// wait 排一次搜索：轮到的时刻在调用方的时限以内（还留 searchGateMinRequest 给请求）时占下这个时刻、等到它；
// 等不到时不占位，回 SearchThrottledError。interval 为 0 时不排队。等的时候调用方取消了，占下的时刻不还回去（宁可多隔一会儿）。
func (g *searchGate) wait(ctx context.Context, interval time.Duration) error {
	if interval <= 0 {
		return nil
	}
	nowFn, sleep := gateClock()
	g.mu.Lock()
	now := nowFn()
	at := g.next
	if at.Before(now) {
		at = now
	}
	if deadline, ok := ctx.Deadline(); ok && at.Add(searchGateMinRequest).After(deadline) {
		g.mu.Unlock()
		return &SearchThrottledError{Interval: interval, Wait: at.Sub(now)}
	}
	g.next = at.Add(interval)
	g.mu.Unlock()
	if d := at.Sub(now); d > 0 {
		return sleep(ctx, d)
	}
	return ctx.Err()
}

// hit 记下站点回了限流页（别的地方——浏览器、别的工具——刚搜过，或者站点的计时和这里不一样）：从现在起再等满 interval。
func (g *searchGate) hit(interval time.Duration) {
	if interval <= 0 {
		return
	}
	nowFn, _ := gateClock()
	g.mu.Lock()
	defer g.mu.Unlock()
	if n := nowFn().Add(interval); n.After(g.next) {
		g.next = n
	}
}

// nextAt 是下一次搜索最早能发出去的时刻。
func (g *searchGate) nextAt() time.Time {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.next
}
