package v2

import (
	"context"
	"errors"
	"fmt"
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

// 没有搜索间隔的站点不排队；有间隔时第二次搜索等到第一次以后满一个间隔，过了间隔的不等。
func TestSearchGate_Queues(t *testing.T) {
	clock := newGateClock(t, time.Date(2026, 12, 8, 18, 0, 0, 0, time.UTC))
	var g searchGate
	require.NoError(t, g.wait(context.Background(), 0))
	require.NoError(t, g.wait(context.Background(), 0))
	assert.Empty(t, clock.Slept(), "没有间隔不等")
	assert.True(t, g.nextAt().IsZero())

	require.NoError(t, g.wait(context.Background(), 61*time.Second))
	assert.Empty(t, clock.Slept(), "第一次马上发")
	clock.Advance(20 * time.Second)
	require.NoError(t, g.wait(context.Background(), 61*time.Second))
	assert.Equal(t, []time.Duration{41 * time.Second}, clock.Slept(), "第二次等到第一次以后 61 秒")

	clock.Advance(5 * time.Minute)
	require.NoError(t, g.wait(context.Background(), 61*time.Second))
	assert.Len(t, clock.Slept(), 1, "过了间隔的不等")
}

// 调用方等不到轮到的时刻（还要给请求本身留 5 秒）时不排队、不占位，回 SearchThrottledError：它也算限流，写明间隔与还要等多久。
func TestSearchGate_ThrottlesWhenCallerCannotWait(t *testing.T) {
	newGateClock(t, time.Now())
	var g searchGate
	require.NoError(t, g.wait(context.Background(), 61*time.Second))
	first := g.nextAt()

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	err := g.wait(ctx, 61*time.Second)
	require.Error(t, err)
	assert.True(t, IsSearchThrottled(err))
	assert.True(t, errors.Is(err, ErrRateLimited), "本地没发的也算限流：刷流照样不再读这个站点")
	var te *SearchThrottledError
	require.True(t, errors.As(err, &te))
	assert.Equal(t, 61*time.Second, te.Interval)
	assert.InDelta(t, 61, te.Wait.Seconds(), 1)
	assert.Contains(t, err.Error(), "至少隔 61 秒")
	assert.Contains(t, err.Error(), "这次没搜")
	assert.Equal(t, first, g.nextAt(), "没排上的不占位")

	// 时限够等到轮到、还留出请求的时间：排上
	ctx2, cancel2 := context.WithTimeout(context.Background(), 70*time.Second)
	defer cancel2()
	require.NoError(t, g.wait(ctx2, 61*time.Second))
	assert.Equal(t, first.Add(61*time.Second), g.nextAt())
}

// 站点回了限流页（别处刚搜过）：从现在起再等满间隔；更晚的已占位不提前。
func TestSearchGate_HitPushesNext(t *testing.T) {
	start := time.Date(2026, 12, 8, 18, 0, 0, 0, time.UTC)
	clock := newGateClock(t, start)
	var g searchGate
	g.hit(0)
	assert.True(t, g.nextAt().IsZero(), "没有间隔不记")
	g.hit(61 * time.Second)
	assert.Equal(t, start.Add(61*time.Second), g.nextAt())
	clock.Advance(10 * time.Second)
	require.NoError(t, g.wait(context.Background(), 61*time.Second))
	assert.Equal(t, []time.Duration{51 * time.Second}, clock.Slept())
	g.hit(61 * time.Second)
	assert.Equal(t, start.Add(122*time.Second), g.nextAt(), "排在后面的位子不被限流页提前")
}

// paceDriver 是有站点定义的假驱动：每次 Execute 记一次，ParseSearch 按 parseErr 回。
type paceDriver struct {
	MockDriver
	def      *SiteDefinition
	mu       sync.Mutex
	executes int
	parseErr error
}

func (d *paceDriver) GetSiteDefinition() *SiteDefinition { return d.def }

func (d *paceDriver) PrepareSearch(SearchQuery) (string, error) { return "torrents.php", nil }

func (d *paceDriver) Execute(context.Context, string) (string, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.executes++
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
