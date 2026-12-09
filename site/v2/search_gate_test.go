package v2

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
)

// gateClockRig 把搜索排队换成从 start 起的假时钟：等待只推进时钟、记下等了多久。
type gateClockRig struct {
	mu    sync.Mutex
	now   time.Time
	slept []time.Duration
}

func newGateClock(t *testing.T, start time.Time) *gateClockRig {
	t.Helper()
	c := &gateClockRig{now: start}
	t.Cleanup(SetSearchGateClockForTest(c.Now, c.Sleep))
	return c
}

func (c *gateClockRig) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

func (c *gateClockRig) Sleep(ctx context.Context, d time.Duration) error {
	c.mu.Lock()
	c.slept = append(c.slept, d)
	c.now = c.now.Add(d)
	c.mu.Unlock()
	return ctx.Err()
}

func (c *gateClockRig) Advance(d time.Duration) {
	c.mu.Lock()
	c.now = c.now.Add(d)
	c.mu.Unlock()
}

func (c *gateClockRig) Slept() []time.Duration {
	c.mu.Lock()
	defer c.mu.Unlock()
	return append([]time.Duration(nil), c.slept...)
}

// mustAcquire 排一次搜索，失败时测试失败。
func mustAcquire(t *testing.T, g *searchGate, ctx context.Context, interval time.Duration) func(bool) {
	t.Helper()
	done, err := g.acquire(ctx, interval)
	require.NoError(t, err)
	return done
}

// pendingOf 是 g 里拿着或等着发请求资格的搜索有几个。
func pendingOf(g *searchGate) int {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.pending
}

// 没有搜索间隔的站点不排队；有间隔时第二次搜索等到第一次结束以后满一个间隔，过了间隔的不等。
func TestSearchGate_Queues(t *testing.T) {
	clock := newGateClock(t, time.Date(2026, 12, 8, 18, 0, 0, 0, time.UTC))
	g := newSearchGate()
	mustAcquire(t, g, context.Background(), 0)(true)
	mustAcquire(t, g, context.Background(), 0)(true)
	assert.Empty(t, clock.Slept(), "没有间隔不等")
	assert.True(t, g.nextAt(0).IsZero())

	mustAcquire(t, g, context.Background(), 61*time.Second)(true)
	assert.Empty(t, clock.Slept(), "第一次马上发")
	clock.Advance(20 * time.Second)
	mustAcquire(t, g, context.Background(), 61*time.Second)(true)
	assert.Equal(t, []time.Duration{41 * time.Second}, clock.Slept(), "第二次等到第一次以后 61 秒")

	clock.Advance(5 * time.Minute)
	mustAcquire(t, g, context.Background(), 61*time.Second)(true)
	assert.Len(t, clock.Slept(), 1, "过了间隔的不等")
}

// 间隔从上一次请求结束时算：请求经代理花了 10 秒，下一次在它结束以后满 61 秒才发（按开始算，站点看到的只隔 51 秒）。
func TestSearchGate_CountsFromRequestEnd(t *testing.T) {
	start := time.Date(2026, 12, 9, 10, 0, 0, 0, time.UTC)
	clock := newGateClock(t, start)
	g := newSearchGate()
	done := mustAcquire(t, g, context.Background(), 61*time.Second)
	clock.Advance(10 * time.Second)
	done(true)
	assert.Equal(t, start.Add(71*time.Second), g.nextAt(61*time.Second))

	mustAcquire(t, g, context.Background(), 61*time.Second)(true)
	assert.Equal(t, []time.Duration{61 * time.Second}, clock.Slept())

	// 没发出去的（done(false)）不改下一次的时刻；同一个 done 调两次只算一次
	next := g.nextAt(61 * time.Second)
	clock.Advance(2 * time.Minute)
	d := mustAcquire(t, g, context.Background(), 61*time.Second)
	d(false)
	d(true)
	assert.Equal(t, next, g.nextAt(61*time.Second))
	assert.Zero(t, pendingOf(g))
}

// 调用方等不到轮到的时刻（还要给请求本身留 5 秒）时不排队、不占位，回 SearchThrottledError：它也算限流，写明间隔与还要等多久。
func TestSearchGate_ThrottlesWhenCallerCannotWait(t *testing.T) {
	clock := newGateClock(t, time.Now())
	g := newSearchGate()
	mustAcquire(t, g, context.Background(), 61*time.Second)(true)
	first := g.nextAt(61 * time.Second)

	ctx, cancel := context.WithDeadline(context.Background(), clock.Now().Add(30*time.Second))
	defer cancel()
	_, err := g.acquire(ctx, 61*time.Second)
	require.Error(t, err)
	assert.True(t, IsSearchThrottled(err))
	assert.True(t, errors.Is(err, ErrRateLimited), "本地没发的也算限流：刷流照样不再读这个站点")
	var te *SearchThrottledError
	require.True(t, errors.As(err, &te))
	assert.Equal(t, 61*time.Second, te.Interval)
	assert.InDelta(t, 61, te.Wait.Seconds(), 1)
	assert.Contains(t, err.Error(), "至少隔 61 秒")
	assert.Contains(t, err.Error(), "这次没搜")
	assert.Equal(t, first, g.nextAt(61*time.Second), "没排上的不占位")
	assert.Zero(t, pendingOf(g))

	// 时限够等到轮到、还留出请求的时间：排上
	ctx2, cancel2 := context.WithDeadline(context.Background(), clock.Now().Add(70*time.Second))
	defer cancel2()
	mustAcquire(t, g, ctx2, 61*time.Second)(true)
	assert.Equal(t, first.Add(61*time.Second), g.nextAt(61*time.Second))

	// 现在就能搜、只是剩下的时间不够发一次请求：不写「还要等 0 秒」
	clock.Advance(5 * time.Minute)
	ctx3, cancel3 := context.WithDeadline(context.Background(), clock.Now().Add(3*time.Second))
	defer cancel3()
	_, err = g.acquire(ctx3, 61*time.Second)
	require.True(t, IsSearchThrottled(err))
	assert.Contains(t, err.Error(), "剩下的时间不够发一次搜索")
	assert.NotContains(t, err.Error(), "等 0 秒")
}

// 一次只发一个：前一个还没结束时，后来的按「前一个结束 + 间隔」估算，等不到的马上回 throttled；排上的等前一个结束、
// 再从那一刻起等满间隔。
func TestSearchGate_OneAtATime(t *testing.T) {
	clock := newGateClock(t, time.Now())
	g := newSearchGate()
	holder := mustAcquire(t, g, context.Background(), 61*time.Second)
	assert.WithinDuration(t, clock.Now().Add(61*time.Second), g.nextAt(61*time.Second), time.Second, "前一个没结束：至少一个间隔以后")

	short, cancel := context.WithDeadline(context.Background(), clock.Now().Add(30*time.Second))
	defer cancel()
	_, err := g.acquire(short, 61*time.Second)
	require.True(t, IsSearchThrottled(err), "前一个在发：30 秒的时限等不到")

	got := make(chan error, 1)
	go func() {
		done, err := g.acquire(context.Background(), 61*time.Second)
		if err == nil {
			done(true)
		}
		got <- err
	}()
	require.Eventually(t, func() bool { return pendingOf(g) == 2 }, 5*time.Second, time.Millisecond)
	clock.Advance(8 * time.Second) // 前一个请求花了 8 秒
	holder(true)
	select {
	case err := <-got:
		require.NoError(t, err)
	case <-time.After(5 * time.Second):
		t.Fatal("后一个一直没轮到")
	}
	assert.Equal(t, []time.Duration{61 * time.Second}, clock.Slept(), "从前一个结束起等满 61 秒")
	assert.Zero(t, pendingOf(g))
}

// 调用方已经取消的不排队；排着的时候取消了，把位置还回去；轮到以后在等间隔时取消了，资格也还回去。
func TestSearchGate_CancelledCallers(t *testing.T) {
	clock := newGateClock(t, time.Now())
	g := newSearchGate()
	cancelled, cancel := context.WithCancel(context.Background())
	cancel()
	_, err := g.acquire(cancelled, 61*time.Second)
	require.ErrorIs(t, err, context.Canceled)
	assert.Zero(t, pendingOf(g))
	assert.True(t, g.nextAt(61*time.Second).IsZero(), "取消的不占位")

	holder := mustAcquire(t, g, context.Background(), 61*time.Second)
	waitCtx, waitCancel := context.WithCancel(context.Background())
	got := make(chan error, 1)
	go func() {
		_, werr := g.acquire(waitCtx, 61*time.Second)
		got <- werr
	}()
	require.Eventually(t, func() bool { return pendingOf(g) == 2 }, 5*time.Second, time.Millisecond)
	waitCancel()
	require.ErrorIs(t, <-got, context.Canceled)
	assert.Equal(t, 1, pendingOf(g))

	holder(true)
	assert.Zero(t, pendingOf(g))

	// 轮到以后在等间隔时取消：资格还回去，下一次的时刻不动
	next := g.nextAt(61 * time.Second)
	stopping, stop := context.WithCancel(context.Background())
	restore := SetSearchGateClockForTest(clock.Now, func(context.Context, time.Duration) error { stop(); return context.Canceled })
	_, err = g.acquire(stopping, 61*time.Second)
	restore()
	require.ErrorIs(t, err, context.Canceled)
	assert.Zero(t, pendingOf(g))
	assert.Equal(t, next, g.nextAt(61*time.Second))
	mustAcquire(t, g, context.Background(), 61*time.Second)(true)
}

// 排着的时候前一个请求拖得太久：轮到时剩下的时间不够了，不发、回 throttled、把资格还回去；时限到了还在排的也回 throttled。
func TestSearchGate_DeadlineWhileQueued(t *testing.T) {
	clock := newGateClock(t, time.Now())
	g := newSearchGate()
	holder := mustAcquire(t, g, context.Background(), 61*time.Second)
	ctx, cancel := context.WithDeadline(context.Background(), clock.Now().Add(70*time.Second))
	defer cancel()
	got := make(chan error, 1)
	go func() {
		_, err := g.acquire(ctx, 61*time.Second)
		got <- err
	}()
	require.Eventually(t, func() bool { return pendingOf(g) == 2 }, 5*time.Second, time.Millisecond)
	clock.Advance(40 * time.Second) // 前一个请求花了 40 秒：轮到的时刻是 101 秒，时限 70 秒
	holder(true)
	err := <-got
	require.True(t, IsSearchThrottled(err), "%v", err)
	assert.Zero(t, pendingOf(g))
	mustAcquire(t, g, context.Background(), 61*time.Second)(true)

	// 前一个一直没结束、等着的时限到了：回 throttled，位置还回去
	newGateClock(t, time.Now().Add(-time.Hour)) // 假时钟比真实时间早一小时：开头的估算不拦，时限按真实时间到
	g2 := newSearchGate()
	holder2 := mustAcquire(t, g2, context.Background(), 61*time.Second)
	short, cancelShort := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancelShort()
	_, err = g2.acquire(short, 61*time.Second)
	require.True(t, IsSearchThrottled(err), "%v", err)
	assert.Equal(t, 1, pendingOf(g2))
	holder2(true)
	assert.Zero(t, pendingOf(g2))
}

// paceDriver 是有站点定义的假驱动：每次 Execute 记一次，ParseSearch 按 parseErr 回。
type paceDriver struct {
	MockDriver
	def      *SiteDefinition
	mu       sync.Mutex
	executes int
	parseErr error
	// execute 不为 nil 时每次 Execute 调它（第几次，从 1 起），用它的错误
	execute func(n int) error
}

func (d *paceDriver) GetSiteDefinition() *SiteDefinition { return d.def }

func (d *paceDriver) PrepareSearch(SearchQuery) (string, error) { return "torrents.php", nil }

func (d *paceDriver) Execute(context.Context, string) (string, error) {
	d.mu.Lock()
	d.executes++
	n, fn := d.executes, d.execute
	d.mu.Unlock()
	if fn != nil {
		if err := fn(n); err != nil {
			return "", err
		}
	}
	return "page", nil
}

func (d *paceDriver) ParseSearch(string) ([]TorrentItem, error) {
	if d.parseErr != nil {
		return nil, d.parseErr
	}
	return []TorrentItem{{ID: "1", Title: "t"}}, nil
}

func (d *paceDriver) count() int {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.executes
}

// 站点定义写了 SearchInterval 的站点：同一个实例的两次搜索隔开；第二次的时限等不到时不发请求、回 ErrSearchThrottled；
// NextSearch 给出下一次能发的时刻。没写的站点照旧。
func TestBaseSite_SearchFollowsSiteInterval(t *testing.T) {
	clock := newGateClock(t, time.Now())
	drv := &paceDriver{def: &SiteDefinition{ID: "hdsky", SearchInterval: 61 * time.Second}}
	site := NewBaseSite[string, string](drv, BaseSiteConfig{ID: "hdsky", Name: "HDSky", Kind: SiteNexusPHP, RateLimit: 100, RateBurst: 100, Logger: zap.NewNop()})

	_, err := site.Search(context.Background(), SearchQuery{Keyword: "Still a Family S01"})
	require.NoError(t, err)
	next := site.NextSearch()
	assert.WithinDuration(t, clock.Now().Add(61*time.Second), next, time.Second)

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	_, err = site.Search(ctx, SearchQuery{Keyword: "多喜一家人"})
	require.Error(t, err)
	assert.True(t, IsSearchThrottled(err))
	assert.Equal(t, 1, drv.count(), "等不到的不发请求")

	_, err = site.Search(context.Background(), SearchQuery{Keyword: "多喜一家人"})
	require.NoError(t, err)
	assert.Equal(t, 2, drv.count())
	require.Len(t, clock.Slept(), 1)
	assert.InDelta(t, 61, clock.Slept()[0].Seconds(), 1, "第二次等满间隔再发")

	// 没写间隔的站点：NextSearch 是零值，连着搜不等
	plain := &paceDriver{def: &SiteDefinition{ID: "mteam"}}
	other := NewBaseSite[string, string](plain, BaseSiteConfig{ID: "mteam", Name: "M-Team", Kind: SiteMTorrent, RateLimit: 100, RateBurst: 100, Logger: zap.NewNop()})
	for range 3 {
		_, err = other.Search(context.Background(), SearchQuery{Keyword: "x"})
		require.NoError(t, err)
	}
	assert.True(t, other.NextSearch().IsZero())
	assert.Len(t, clock.Slept(), 1, "没写间隔的站点不排队")
}

// 站点回了限流页：下一次搜索从现在起再等满间隔（别处刚搜过时不会马上再撞上）。
func TestBaseSite_RateLimitedPageDelaysNextSearch(t *testing.T) {
	clock := newGateClock(t, time.Now())
	drv := &paceDriver{def: &SiteDefinition{ID: "hdsky", SearchInterval: 61 * time.Second}}
	site := NewBaseSite[string, string](drv, BaseSiteConfig{ID: "hdsky", Name: "HDSky", Kind: SiteNexusPHP, RateLimit: 100, RateBurst: 100, Logger: zap.NewNop()})
	_, err := site.Search(context.Background(), SearchQuery{Keyword: "a"})
	require.NoError(t, err)

	clock.Advance(90 * time.Second)
	drv.parseErr = fmt.Errorf("%w：请求过于频繁，限制访问间隔 60 秒/次", ErrRateLimited)
	_, err = site.Search(context.Background(), SearchQuery{Keyword: "b"})
	require.Error(t, err)
	assert.False(t, IsSearchThrottled(err), "这是站点回的限流")
	assert.WithinDuration(t, clock.Now().Add(61*time.Second), site.NextSearch(), time.Second)
}

// newPacedSite 建一个 61 秒搜索间隔的 HDSky 假站点。
func newPacedSite(drv *paceDriver) *BaseSite[string, string] {
	if drv.def == nil {
		drv.def = &SiteDefinition{ID: "hdsky", SearchInterval: 61 * time.Second}
	}
	return NewBaseSite[string, string](drv, BaseSiteConfig{ID: "hdsky", Name: "HDSky", Kind: SiteNexusPHP, RateLimit: 100, RateBurst: 100, Logger: zap.NewNop()})
}

// 请求本身很慢（经代理 10 秒）时，站点看到的两次搜索也隔满 61 秒：下一次从上一次请求结束时算。
func TestBaseSite_SearchGapCountsFromRequestEnd(t *testing.T) {
	clock := newGateClock(t, time.Now())
	var mu sync.Mutex
	var starts, ends []time.Time
	drv := &paceDriver{execute: func(int) error {
		mu.Lock()
		defer mu.Unlock()
		starts = append(starts, clock.Now())
		clock.Advance(10 * time.Second)
		ends = append(ends, clock.Now())
		return nil
	}}
	site := newPacedSite(drv)
	for _, kw := range []string{"a", "b", "c"} {
		_, err := site.Search(context.Background(), SearchQuery{Keyword: kw})
		require.NoError(t, err)
	}
	require.Len(t, starts, 3)
	for i := 1; i < 3; i++ {
		assert.GreaterOrEqual(t, starts[i].Sub(ends[i-1]), 61*time.Second, "第 %d 次", i+1)
	}
}

// 同一个站点同时来的几个搜索（按条目搜索几个关键字一起搜）一个一个发，每两个之间隔满间隔。
func TestBaseSite_ConcurrentSearchesGoOneByOne(t *testing.T) {
	clock := newGateClock(t, time.Now())
	var mu sync.Mutex
	inFlight, maxInFlight := 0, 0
	var starts, ends []time.Time
	drv := &paceDriver{execute: func(int) error {
		mu.Lock()
		inFlight++
		maxInFlight = max(maxInFlight, inFlight)
		starts = append(starts, clock.Now())
		mu.Unlock()
		clock.Advance(3 * time.Second)
		mu.Lock()
		inFlight--
		ends = append(ends, clock.Now())
		mu.Unlock()
		return nil
	}}
	site := newPacedSite(drv)
	var wg sync.WaitGroup
	errs := make([]error, 3)
	for i := range 3 {
		wg.Go(func() {
			_, errs[i] = site.Search(context.Background(), SearchQuery{Keyword: fmt.Sprintf("k%d", i)})
		})
	}
	wg.Wait()
	for _, err := range errs {
		require.NoError(t, err)
	}
	assert.Equal(t, 1, maxInFlight, "一次只发一个")
	require.Len(t, starts, 3)
	for i := 1; i < 3; i++ {
		assert.GreaterOrEqual(t, starts[i].Sub(ends[i-1]), 61*time.Second)
	}
}

// 一时出错（502）以后的重试也是一次搜索：排在同一个队里，等上一次请求结束满间隔才发（第一次请求花了 10 秒）。
func TestBaseSite_SearchRetryWaitsForInterval(t *testing.T) {
	oldBase, oldMin := siteRetryBase, siteRetryMinAttempt
	siteRetryBase, siteRetryMinAttempt = time.Millisecond, 0
	t.Cleanup(func() { siteRetryBase, siteRetryMinAttempt = oldBase, oldMin })
	clock := newGateClock(t, time.Now())
	var firstEnd, retryStart time.Time
	drv := &paceDriver{execute: func(n int) error {
		if n == 1 {
			clock.Advance(10 * time.Second)
			firstEnd = clock.Now()
			return &HTTPStatusError{Code: http.StatusBadGateway}
		}
		retryStart = clock.Now()
		return nil
	}}
	site := newPacedSite(drv)
	_, err := site.Search(context.Background(), SearchQuery{Keyword: "a"})
	require.NoError(t, err)
	assert.Equal(t, 2, drv.count())
	assert.GreaterOrEqual(t, retryStart.Sub(firstEnd), 61*time.Second, "重试从第一次请求结束起等满间隔")
}

// 排队与拿限速令牌时调用方取消了：不发请求，排队还回去。
func TestBaseSite_SearchCancelledBeforeSend(t *testing.T) {
	newGateClock(t, time.Now())
	drv := &paceDriver{}
	site := newPacedSite(drv)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err := site.Search(ctx, SearchQuery{Keyword: "a"})
	require.ErrorIs(t, err, context.Canceled)
	assert.Zero(t, drv.count())
	assert.True(t, site.NextSearch().IsZero(), "没发的不占位")

	// 限速令牌等不到（令牌桶空了、时限很短）：排队还回去
	slow := NewBaseSite[string, string](&paceDriver{def: &SiteDefinition{ID: "hdsky", SearchInterval: 61 * time.Second}},
		BaseSiteConfig{ID: "hdsky", Name: "HDSky", Kind: SiteNexusPHP, RateLimit: 0.001, RateBurst: 1, Logger: zap.NewNop()})
	slow.limiter.Allow()
	short, cancelShort := context.WithTimeout(context.Background(), 6*time.Second)
	defer cancelShort()
	_, err = slow.Search(short, SearchQuery{Keyword: "a"})
	require.Error(t, err)
	assert.False(t, IsSearchThrottled(err))
	assert.Zero(t, pendingOf(slow.searchGate()))
	assert.True(t, slow.NextSearch().IsZero())
}

// 站点实例重建（改 Cookie、站点代理）以后，新实例接着用旧实例的排队：刚搜过的仍然算数。别的站点、nil 不动。
func TestCarrySearchPacing(t *testing.T) {
	clock := newGateClock(t, time.Now())
	old := newPacedSite(&paceDriver{})
	_, err := old.Search(context.Background(), SearchQuery{Keyword: "a"})
	require.NoError(t, err)

	next := newPacedSite(&paceDriver{})
	CarrySearchPacing(old, next)
	assert.Equal(t, old.NextSearch(), next.NextSearch())
	ctx, cancel := context.WithDeadline(context.Background(), clock.Now().Add(20*time.Second))
	defer cancel()
	_, err = next.Search(ctx, SearchQuery{Keyword: "b"})
	require.True(t, IsSearchThrottled(err), "新实例也知道刚搜过")

	other := NewBaseSite[string, string](&paceDriver{def: &SiteDefinition{ID: "mteam"}}, BaseSiteConfig{ID: "mteam", Name: "M-Team", Kind: SiteMTorrent, Logger: zap.NewNop()})
	CarrySearchPacing(old, other)
	assert.NotSame(t, old.searchGate(), other.searchGate(), "不是同一个站点不接")
	fresh := newPacedSite(&paceDriver{})
	CarrySearchPacing(nil, fresh)
	CarrySearchPacing(old, nil)
	notPaced := &MockSite{}
	notPaced.On("ID").Return("hdsky")
	CarrySearchPacing(notPaced, fresh)
	assert.True(t, fresh.NextSearch().IsZero())
}

// 多站点搜索：本地按间隔没发出的那个站点的错误标 Throttled，站点自己出的错不标。
func TestSearchOrchestrator_MarksThrottledSites(t *testing.T) {
	newGateClock(t, time.Now())
	paced := &paceDriver{def: &SiteDefinition{ID: "hdsky", SearchInterval: 61 * time.Second}}
	hdsky := NewBaseSite[string, string](paced, BaseSiteConfig{ID: "hdsky", Name: "HDSky", Kind: SiteNexusPHP, RateLimit: 100, RateBurst: 100, Logger: zap.NewNop()})
	broken := &MockDriver{}
	broken.On("PrepareSearch", mock.Anything).Return("req", nil)
	broken.On("Execute", mock.Anything, mock.Anything).Return("res", nil)
	broken.On("ParseSearch", mock.Anything).Return(nil, errors.New("页面坏了"))
	other := NewBaseSite[string, string](broken, BaseSiteConfig{ID: "other", Name: "Other", Kind: SiteNexusPHP, RateLimit: 100, RateBurst: 100, Logger: zap.NewNop()})
	o := NewSearchOrchestrator(SearchOrchestratorConfig{})
	o.RegisterSite(hdsky)
	o.RegisterSite(other)

	_, err := hdsky.Search(context.Background(), SearchQuery{Keyword: "first"})
	require.NoError(t, err)
	res, err := o.Search(context.Background(), MultiSiteSearchQuery{SearchQuery: SearchQuery{Keyword: "second"}, Timeout: 20 * time.Second})
	require.NoError(t, err)
	got := map[string]SearchError{}
	for _, e := range res.Errors {
		got[e.Site] = e
	}
	require.Contains(t, got, "hdsky")
	require.Contains(t, got, "other")
	assert.True(t, got["hdsky"].Throttled)
	assert.Contains(t, got["hdsky"].Error, "至少隔 61 秒")
	assert.False(t, got["other"].Throttled)
}

// 站点定义的 SearchInterval 不能是负数。
func TestSiteDefinition_SearchIntervalValidation(t *testing.T) {
	def := &SiteDefinition{ID: "x", Name: "X", Schema: SchemaNexusPHP, URLs: []string{"https://x.example/"}, SearchInterval: -time.Second}
	err := def.Validate()
	require.Error(t, err)
	assert.Contains(t, err.Error(), "SearchInterval")
}

// 真实的等待：等满时长回 nil，调用方先取消回 ctx.Err()。
func TestSleepUntilDone(t *testing.T) {
	require.NoError(t, sleepUntilDone(context.Background(), time.Millisecond))
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	require.ErrorIs(t, sleepUntilDone(ctx, time.Hour), context.Canceled)
}

// 建站点时给了搜索间隔的，用它，不看站点定义。
func TestBaseSite_ConfigSearchInterval(t *testing.T) {
	site := NewBaseSite[string, string](&paceDriver{def: &SiteDefinition{ID: "x", SearchInterval: 61 * time.Second}},
		BaseSiteConfig{ID: "x", Name: "X", Kind: SiteNexusPHP, SearchInterval: 30 * time.Second, Logger: zap.NewNop()})
	assert.Equal(t, 30*time.Second, site.searchGap())
}
