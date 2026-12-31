package v2

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// 详情页只写「免费」；免费列表的免费图标提示里写着结束时间（KEEPFRDS 的写法，#989）
const freeEndDetailPage = `<html><body>
<h1 id="top">Sample.Movie.2026.1080p <b>[<font class='free'>免费</font>]</b></h1>
<table><tr><td class="rowhead">下载</td><td class="rowfollow"><a class="index" href="download.php?id=%[1]s">Sample.torrent</a></td></tr>
<tr><td class="rowhead">基本信息</td><td class="rowfollow"><b>大小：</b>1.00 GB</td></tr></table>
<form><input type="hidden" name="pid" value="%[1]s"></form>
</body></html>`

const freeEndListRow = `<tr><td class="rowfollow"><a href="?cat=401">电影</a></td><td class="rowfollow">
<table class="torrentname"><tr><td class="embedded"><a title="Sample" href="details.php?id=%s&amp;hit=1"><b>Sample</b></a></td>
<td class="embedded"><img class="%s" src="pic/trans.gif" onmouseover="domTT_activate(this, event, 'content', '&lt;b&gt;免费&lt;/b&gt;剩余时间：&lt;b&gt;&lt;span title=&quot;%s&quot;&gt;4时&lt;/span&gt;&lt;/b&gt;');" /></td></tr></table></td>
<td class="rowfollow">0</td><td class="rowfollow"><span title="2026-12-01 10:00:00">1天</span></td><td class="rowfollow">1.00 GB</td>
<td class="rowfollow">10</td><td class="rowfollow">1</td><td class="rowfollow">5</td><td class="rowfollow"><i>匿名</i></td></tr>`

func freeEndListPage(rows ...string) string {
	s := `<html><body><table class="torrents"><tr><td class="colhead">类型</td><td class="colhead">标题</td><td class="colhead">评论</td><td class="colhead">存活</td><td class="colhead">大小</td><td class="colhead">做种</td><td class="colhead">下载</td><td class="colhead">完成</td><td class="colhead">发布者</td></tr>`
	for _, r := range rows {
		s += r
	}
	return s + `</table></body></html>`
}

type freeEndRig struct {
	t         *testing.T
	srv       *httptest.Server
	mu        sync.Mutex
	listPage  string
	listCode  int
	listCalls atomic.Int32
	driver    *NexusPHPDriver
}

// newFreeEndRig：详情页是种子 detailID 的免费页，免费列表回 listPage（listCode 不是 200 时回错误）
func newFreeEndRig(t *testing.T, enabled bool, detailID string) *freeEndRig {
	t.Helper()
	resetFreeEndCache()
	t.Cleanup(resetFreeEndCache)
	r := &freeEndRig{t: t, listCode: http.StatusOK}
	r.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		switch req.URL.Path {
		case "/details.php":
			_, _ = fmt.Fprintf(w, freeEndDetailPage, detailID)
		case "/torrents.php":
			assert.Equal(t, "2", req.URL.Query().Get("spstate"), "读的是免费列表")
			r.listCalls.Add(1)
			r.mu.Lock()
			code, page := r.listCode, r.listPage
			r.mu.Unlock()
			w.WriteHeader(code)
			_, _ = w.Write([]byte(page))
		default:
			http.NotFound(w, req)
		}
	}))
	t.Cleanup(r.srv.Close)
	r.driver = NewNexusPHPDriver(NexusPHPDriverConfig{BaseURL: r.srv.URL, Cookie: "c=1", SiteID: "freeendtest"})
	r.driver.SetSiteDefinition(&SiteDefinition{
		ID: "freeendtest", Schema: SchemaNexusPHP, TimezoneOffset: "+0800", DetailFreeEndFromList: enabled,
		DetailParser: &DetailParserConfig{
			TimeLayout:       "2006-01-02 15:04:05",
			DiscountMapping:  map[string]DiscountLevel{"free": DiscountFree},
			TitleSelector:    "h1#top",
			IDSelector:       "input[name='pid']",
			DiscountSelector: "h1#top font[class]",
			EndTimeSelector:  "h1#top span[title]",
		},
	})
	return r
}

func (r *freeEndRig) setList(code int, page string) {
	r.mu.Lock()
	r.listCode, r.listPage = code, page
	r.mu.Unlock()
}

func (r *freeEndRig) detail(id string) *TorrentItem {
	r.t.Helper()
	item, err := r.driver.GetTorrentDetail(context.Background(), id, "details.php?id="+id, "")
	require.NoError(r.t, err)
	require.Equal(r.t, id, item.ID)
	require.Equal(r.t, DiscountFree, item.DiscountLevel)
	return item
}

func cstStamp(t time.Time) string {
	return t.In(time.FixedZone("CST", 8*3600)).Format("2006-01-02 15:04:05")
}

func setFreeEndNow(t *testing.T, now time.Time) *time.Time {
	t.Helper()
	cur := now
	old := freeEndNow
	freeEndNow = func() time.Time { return cur }
	t.Cleanup(func() { freeEndNow = old })
	return &cur
}

func TestDetailFreeEndFromList(t *testing.T) {
	now := time.Now().Truncate(time.Second)
	end := now.Add(5 * time.Hour)

	t.Run("免费列表上有这个种子：补上结束时间，几个详情只读一次列表", func(t *testing.T) {
		r := newFreeEndRig(t, true, "42")
		setFreeEndNow(t, now)
		r.setList(http.StatusOK, freeEndListPage(
			fmt.Sprintf(freeEndListRow, "41", "pro_free", cstStamp(now.Add(time.Hour))),
			fmt.Sprintf(freeEndListRow, "42", "pro_free", cstStamp(end)),
		))
		item := r.detail("42")
		assert.True(t, item.DiscountEndTime.Equal(end), "end=%s", item.DiscountEndTime)
		assert.Equal(t, freeEndSource, item.DiscountSource)
		snap := item.Promotion(now)
		assert.Equal(t, FreeUntil, snap.Validity)

		r.detail("42")
		assert.EqualValues(t, 1, r.listCalls.Load(), "缓存期内不再读列表")
	})

	unknown := func(t *testing.T, r *freeEndRig, id string) {
		t.Helper()
		item := r.detail(id)
		assert.True(t, item.DiscountEndTime.IsZero())
		assert.Equal(t, FreeUnknown, item.Promotion(now).Validity)
	}

	t.Run("列表第一页上没有这个种子：仍是未知", func(t *testing.T) {
		r := newFreeEndRig(t, true, "42")
		setFreeEndNow(t, now)
		r.setList(http.StatusOK, freeEndListPage(fmt.Sprintf(freeEndListRow, "41", "pro_free", cstStamp(end))))
		unknown(t, r, "42")
	})
	t.Run("优惠等级对不上（列表上是 2X 免费）：仍是未知", func(t *testing.T) {
		r := newFreeEndRig(t, true, "42")
		setFreeEndNow(t, now)
		r.setList(http.StatusOK, freeEndListPage(fmt.Sprintf(freeEndListRow, "42", "pro_free2up", cstStamp(end))))
		unknown(t, r, "42")
		entries, err := r.driver.readFreeEndList(context.Background())
		require.NoError(t, err)
		assert.Equal(t, Discount2xFree, entries["42"].level, "列表那一行读到了，是等级对不上")
		assert.True(t, entries["42"].end.Equal(end))
	})
	t.Run("列表上的结束时间已经过了：仍是未知", func(t *testing.T) {
		r := newFreeEndRig(t, true, "42")
		setFreeEndNow(t, now)
		r.setList(http.StatusOK, freeEndListPage(fmt.Sprintf(freeEndListRow, "42", "pro_free", cstStamp(now.Add(-time.Minute)))))
		unknown(t, r, "42")
		entries, err := r.driver.readFreeEndList(context.Background())
		require.NoError(t, err)
		assert.Equal(t, DiscountFree, entries["42"].level, "列表那一行读到了，是结束时间已过")
	})
	t.Run("读列表失败：仍是未知，失败不缓存", func(t *testing.T) {
		r := newFreeEndRig(t, true, "42")
		setFreeEndNow(t, now)
		r.setList(http.StatusInternalServerError, "oops")
		unknown(t, r, "42")
		r.setList(http.StatusOK, freeEndListPage(fmt.Sprintf(freeEndListRow, "42", "pro_free", cstStamp(end))))
		item := r.detail("42")
		assert.True(t, item.DiscountEndTime.Equal(end), "列表恢复以后再取就补上了")
		assert.EqualValues(t, 2, r.listCalls.Load())
	})
	t.Run("缓存过了几分钟重新读：站点改了的结束时间跟着变", func(t *testing.T) {
		r := newFreeEndRig(t, true, "42")
		clock := setFreeEndNow(t, now)
		r.setList(http.StatusOK, freeEndListPage(fmt.Sprintf(freeEndListRow, "42", "pro_free", cstStamp(end))))
		r.detail("42")
		later := end.Add(24 * time.Hour)
		r.setList(http.StatusOK, freeEndListPage(fmt.Sprintf(freeEndListRow, "42", "pro_free", cstStamp(later))))
		*clock = now.Add(freeEndListTTL + time.Second)
		item := r.detail("42")
		assert.True(t, item.DiscountEndTime.Equal(later))
		assert.EqualValues(t, 2, r.listCalls.Load())
	})
	t.Run("站点定义没写这个选项：不读列表", func(t *testing.T) {
		r := newFreeEndRig(t, false, "42")
		setFreeEndNow(t, now)
		r.setList(http.StatusOK, freeEndListPage(fmt.Sprintf(freeEndListRow, "42", "pro_free", cstStamp(end))))
		unknown(t, r, "42")
		assert.Zero(t, r.listCalls.Load())
	})
	t.Run("同时取几个详情只读一次列表", func(t *testing.T) {
		r := newFreeEndRig(t, true, "42")
		setFreeEndNow(t, now)
		r.setList(http.StatusOK, freeEndListPage(fmt.Sprintf(freeEndListRow, "42", "pro_free", cstStamp(end))))
		var wg sync.WaitGroup
		for range 8 {
			wg.Add(1)
			go func() {
				defer wg.Done()
				item, err := r.driver.GetTorrentDetail(context.Background(), "42", "details.php?id=42", "")
				assert.NoError(t, err)
				assert.True(t, item.DiscountEndTime.Equal(end))
			}()
		}
		wg.Wait()
		assert.EqualValues(t, 1, r.listCalls.Load(), "同时发起的只读一次")
	})
}

func TestFillFreeEndFromList_LeavesKnownDetailsAlone(t *testing.T) {
	r := newFreeEndRig(t, true, "42")
	end := time.Now().Add(2 * time.Hour)
	for name, item := range map[string]*TorrentItem{
		"详情写了结束时间": {ID: "42", DiscountLevel: DiscountFree, DiscountEndTime: end},
		"结束时间解析不了": {ID: "42", DiscountLevel: DiscountFree, DiscountErr: "discountEndTime: 时间格式无法解析", DiscountValidity: FreeUnknown},
		"不是免费":     {ID: "42", DiscountLevel: DiscountPercent50},
		"驱动给了长期免费": {ID: "42", DiscountLevel: DiscountFree, DiscountValidity: FreePermanent},
	} {
		before := *item
		r.driver.fillFreeEndFromList(context.Background(), item)
		assert.Equal(t, before, *item, name)
	}
	assert.Zero(t, r.listCalls.Load())
}
