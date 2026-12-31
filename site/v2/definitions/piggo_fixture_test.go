package definitions

import (
	"context"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"

	"github.com/sunerpy/pt-tools/internal/sitelogin"
	v2 "github.com/sunerpy/pt-tools/site/v2"
)

func init() {
	RegisterFixtureSuite(FixtureSuite{
		SiteID:   "piggo",
		Search:   testPigGoSearch,
		Detail:   testPigGoDetail,
		UserInfo: testPigGoUserInfo,
	})
}

// 下面的回包照猪猪「实验室接口」页（/lab-api）文档里的示例与 2026-11-30 用真实令牌实测的回包结构写：信封、字段名与写法
// （体积是字节数，/me 的上传下载是「1.00 GB」这样的文本，时间是不带时区的「2026-11-08 12:00:00」，page_url 在 piggo.me 上）。
// 编号、标题、用户名与统计数是编的，/me 里的 email、ip、location 这些隐私字段去掉了。标着「前台字段」的几项（优惠、H&R）
// 是前台接口 /v1/web 的同名字段，实验室接口实测不返回，用来验证站点以后补上时的读法。

// piggoSearchFixture 是 /torrents 的回包。990001 只有实测有的字段；990002 带前台字段的免费优惠（倍率 down 0）与
// 72 小时的 H&R；990003 的优惠已经不生效（promotion_active false，前台显示「已到期，按普通种结算」）。
const piggoSearchFixture = `{
  "code": 0,
  "data": {
    "items": [
      {
        "id": 990001,
        "name": "Sample.Show.S01.2026.2160p.WEB-DL.H.265.HDR-Demo",
        "small_descr": "示例剧集 第一季 全30集 | 类型：剧情",
        "cover": "https://img.example.invalid/cover/990001.jpg",
        "size": 69052336701,
        "section_id": 2,
        "category_ids": [12],
        "taxonomy_ids": [31],
        "tag_ids": [4],
        "media": { "douban": "99000001", "imdb": "tt9900001", "tmdb": "990001", "tmdb_kind": "tv", "tmdb_season": 1 },
        "seeders": 5,
        "leechers": 0,
        "times_completed": 3,
        "added_at": "2026-11-08 12:00:00",
        "page_url": "https://piggo.me/detail/990001"
      },
      {
        "id": 990002,
        "name": "Sample.Movie.2026.1080p.BluRay.x264-Demo",
        "small_descr": "示例电影",
        "cover": "https://img.example.invalid/cover/990002.jpg",
        "size": 1073741824,
        "section_id": 1,
        "category_ids": [3, 5],
        "taxonomy_ids": [10],
        "tag_ids": [],
        "media": { "douban": "", "imdb": "", "tmdb": "", "tmdb_kind": "", "tmdb_season": null },
        "seeders": 20,
        "leechers": 2,
        "times_completed": 41,
        "added_at": "2026-11-29 08:30:00",
        "page_url": "https://piggo.me/detail/990002",
        "sp_state": 2,
        "promotion_active": true,
        "promotion": { "down": 0, "up": 1 },
        "promotion_until": "2026-12-01 20:30:00",
        "hr_effective_hours": 72
      },
      {
        "id": 990003,
        "name": "Sample.Docu.2025.1080p.WEB-DL-Demo",
        "small_descr": "示例纪录片",
        "cover": "",
        "size": 536870912,
        "section_id": 6,
        "category_ids": [60],
        "taxonomy_ids": [],
        "tag_ids": [],
        "media": { "douban": "", "imdb": "", "tmdb": "", "tmdb_kind": "", "tmdb_season": null },
        "seeders": 1,
        "leechers": 0,
        "times_completed": 7,
        "added_at": "2026-10-01 00:00:00",
        "page_url": "https://piggo.me/detail/990003",
        "sp_state": 5,
        "promotion_active": false,
        "promotion": { "down": 0.5, "up": 1 },
        "promotion_until": "2026-11-20 08:00:00",
        "hr_effective_hours": 0
      }
    ],
    "page": 1,
    "pages": 1,
    "per_page": 50,
    "total": 3,
    "total_capped": false
  },
  "msg": "",
  "time": 0.012
}`

const piggoEmptySearchFixture = `{"code":0,"data":{"items":[],"page":1,"pages":0,"per_page":50,"total":0,"total_capped":false},"msg":"","time":0.004}`

// piggoDetailHalfFixture 是 /torrents/{id} 的回包：实测有的字段，加上前台字段的 50%（倍率 down 0.5）、长期（promotion_until 为空）。
const piggoDetailHalfFixture = `{
  "code": 0,
  "data": {
    "id": 990004,
    "name": "Sample.Guesthouse.Rules.S01.2026.1080p.WEB-DL.H.264-Demo",
    "small_descr": "示例民宿法则 第1季 10集全",
    "cover": "https://img.example.invalid/cover/990004.jpg",
    "size": 27058293964,
    "section_id": 5,
    "category_ids": [40],
    "taxonomy_ids": [10],
    "tag_ids": [],
    "media": { "douban": "", "imdb": "", "tmdb": "", "tmdb_kind": "", "tmdb_season": null },
    "seeders": 12,
    "leechers": 1,
    "times_completed": 30,
    "added_at": "2026-11-20 09:15:00",
    "page_url": "https://piggo.me/detail/990004",
    "sp_state": 5,
    "promotion_active": true,
    "promotion": { "down": 0.5, "up": 1 },
    "promotion_until": "",
    "hr_effective_hours": 0
  },
  "msg": "",
  "time": 0.02
}`

// piggoDetailDocFixture 只有实测有的字段（和 2026-11-30 实测一样，没有优惠与 H&R 的信息）。
const piggoDetailDocFixture = `{
  "code": 0,
  "data": {
    "id": 990005,
    "name": "Sample.NoPromo.2026.1080p.WEB-DL.H.264-Demo",
    "small_descr": "示例电影 无优惠",
    "cover": "https://img.example.invalid/cover/990005.jpg",
    "size": 10737418240,
    "section_id": 1,
    "category_ids": [3],
    "taxonomy_ids": [10],
    "tag_ids": [4],
    "media": { "douban": "99000005", "imdb": "tt9900005", "tmdb": "990005", "tmdb_kind": "movie", "tmdb_season": null },
    "seeders": 1,
    "leechers": 0,
    "times_completed": 10,
    "added_at": "2026-11-08 12:00:00",
    "page_url": "https://piggo.me/detail/990005"
  },
  "msg": "",
  "time": 0.012
}`

// piggoMeDocFixture 是 /me 的回包，字段只有文档示例里的那些（等级名「乳猪」是站点的等级）：验证缺字段时的读法，
// 实测的 /me 字段更多，见 piggoMeExtendedFixture。
const piggoMeDocFixture = `{
  "code": 0,
  "data": {
    "user": {
      "id": 990099,
      "username": "demouser",
      "enabled": true,
      "class": { "id": 2, "slug": "user", "name": "乳猪", "sort": 2 },
      "stats": { "bonus": 1234.5, "uploaded": "1.50 TB", "downloaded": "512.00 GB" },
      "download_allowed": true
    },
    "online": true,
    "appeal": true,
    "notice_gate": null,
    "wiki_gate": null,
    "unread_notices": 0
  },
  "msg": "",
  "time": 0.01
}`

// piggoMeExtendedFixture 是实测的 /me 结构（2026-11-30）：文档字段之外还有实际上传下载、分享率文本、做种积分与每小时的
// 饲料、做种与下载数、做种与下载时长、加入时间，以及带相对时间的最近访问。
const piggoMeExtendedFixture = `{
  "code": 0,
  "data": {
    "user": {
      "id": 990099,
      "username": "demouser",
      "enabled": true,
      "created_at": "2024-03-15 20:11:09",
      "last_access": "2026-11-30 10:52:00 (< 9分钟前)",
      "class": { "id": 2, "slug": "user", "name": "乳猪", "sort": 2 },
      "stats": {
        "bonus": 1234.5,
        "seed_points": 4321,
        "seed_points_per_hour": 3.25,
        "seedbonus_per_hour": 12.5,
        "ratio": "2.500",
        "true_ratio": "1.200",
        "uploaded": "1.25 TB",
        "downloaded": "512.00 GB",
        "true_uploaded": "1.50 TB",
        "true_downloaded": "1.25 TB",
        "seeding": 2,
        "leeching": 1,
        "seed_time": "12天03:04:05",
        "leech_time": "0天01:02:03"
      },
      "download_allowed": true
    },
    "online": true,
    "appeal": true,
    "notice_gate": null,
    "wiki_gate": null,
    "unread_notices": 0
  },
  "msg": "",
  "time": 0.01
}`

// 「我的种子」（/me/torrents，kind=seeding）两页：条目是搜索的字段，另附这个账号在这一种上的上传下载（字节）、做种时长、分享率。
const piggoSeedingPage1Fixture = `{
  "code": 0,
  "data": {
    "kind": "seeding",
    "items": [
      { "id": 990001, "name": "Sample.Show.S01.2026.2160p.WEB-DL.H.265.HDR-Demo", "size": 2147483648, "seeders": 5, "leechers": 0, "times_completed": 3, "added_at": "2026-11-08 12:00:00", "page_url": "https://piggo.me/detail/990001", "snatched": true, "uploaded": 1048576, "downloaded": 0, "seed_seconds": 3600, "leech_seconds": 0, "completed_at": "2026-11-08 12:00:00", "ratio": "Inf." },
      { "id": 990002, "name": "Sample.Movie.2026.1080p.BluRay.x264-Demo", "size": 1073741824, "seeders": 20, "leechers": 2, "times_completed": 41, "added_at": "2026-11-29 08:30:00", "page_url": "https://piggo.me/detail/990002", "snatched": true, "uploaded": 0, "downloaded": 1073741824, "seed_seconds": 60, "leech_seconds": 600, "completed_at": "2026-11-29 09:00:00", "ratio": "0.000" }
    ],
    "page": 1,
    "pages": 2,
    "per_page": 2,
    "total": 3
  },
  "msg": "",
  "time": 0.01
}`

const piggoSeedingPage2Fixture = `{
  "code": 0,
  "data": {
    "kind": "seeding",
    "items": [
      { "id": 990003, "name": "Sample.Docu.2025.1080p.WEB-DL-Demo", "size": 536870912, "seeders": 1, "leechers": 0, "times_completed": 7, "added_at": "2026-10-01 00:00:00", "page_url": "https://piggo.me/detail/990003", "snatched": true, "uploaded": 0, "downloaded": 0, "seed_seconds": 7200, "leech_seconds": 0, "completed_at": "2026-10-01 01:00:00", "ratio": "Inf." }
    ],
    "page": 2,
    "pages": 2,
    "per_page": 2,
    "total": 3
  },
  "msg": "",
  "time": 0.01
}`

// piggoNoticeGateFixture 是文档「必读公告」一节的回包（HTTP 403，信封 code 仍为 0），原样照抄。
const piggoNoticeGateFixture = `{
  "code": 0,
  "data": {
    "code": "notice_unread",
    "notice_gate": {
      "id": 18,
      "title": "公告标题",
      "body_md": "Markdown 正文",
      "read_wait": 17,
      "unread": 1
    },
    "unread_notices": 1
  },
  "msg": "请先阅读公告",
  "time": 0.23
}`

// 其它错误：文档写明信封 code 与 HTTP 状态相同、原因在 msg；msg 的原文没有样本，下面几句是占位的。
const (
	piggoUnauthorizedFixture = `{"code":401,"data":{},"msg":"令牌无效","time":0.001}`
	piggoForbiddenFixture    = `{"code":403,"data":{},"msg":"无权下载","time":0.001}`
	piggoNotFoundFixture     = `{"code":404,"data":{},"msg":"不存在","time":0.001}`
	piggoRateLimitedFixture  = `{"code":429,"data":{},"msg":"请求过于频繁","time":0.001}`
	// piggoChallengeFixture 是 Cloudflare 质询页的骨架（2026-11-30 在浏览器里请求 /torrents.php 拿到的就是这一页，HTTP 403）
	piggoChallengeFixture = `<!DOCTYPE html><html lang="en-US"><head><title>Just a moment...</title></head><body><script>window._cf_chl_opt={cType:'managed'};</script></body></html>`
)

// piggoFakeTorrent 是一份最小的种子文件（bencode 字典，带 info）。
const piggoFakeTorrent = "d8:announce22:https://example.invalid4:infod6:lengthi1e4:name4:fake12:piece lengthi16384e6:pieces20:aaaaaaaaaaaaaaaaaaaaee"

const piggoFixtureToken = "FAKE_TEST_PIGGO_TOKEN_00000000000"

// piggoFixtureNow 是测试里的「现在」：2026-11-30 12:00（北京时间）。
var piggoFixtureNow = time.Date(2026, 11, 30, 12, 0, 0, 0, time.FixedZone("CST", 8*3600))

// --- Helpers ---

// piggoOpt 是给了、类型也对的可选字段（piggoOptional）
func piggoOpt[T any](v T) piggoOptional[T] { return piggoOptional[T]{Value: v, Valid: true} }

type piggoRecorded struct {
	method, path, auth, contentType string
	body                            map[string]any
}

type piggoHandler func(w http.ResponseWriter, r *http.Request, body map[string]any)

// piggoServer 按路径回接口，记下每个请求的方法、路径、Authorization、Content-Type 与 JSON 正文；没写的路径回 404。
func piggoServer(t *testing.T, routes map[string]piggoHandler) (*httptest.Server, func() []piggoRecorded) {
	t.Helper()
	var mu sync.Mutex
	var got []piggoRecorded
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		var body map[string]any
		if len(raw) > 0 {
			_ = json.Unmarshal(raw, &body)
		}
		mu.Lock()
		got = append(got, piggoRecorded{method: r.Method, path: r.URL.Path, auth: r.Header.Get("Authorization"), contentType: r.Header.Get("Content-Type"), body: body})
		mu.Unlock()
		if h, ok := routes[r.URL.Path]; ok {
			h(w, r, body)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(piggoNotFoundFixture))
	}))
	t.Cleanup(srv.Close)
	return srv, func() []piggoRecorded {
		mu.Lock()
		defer mu.Unlock()
		return append([]piggoRecorded(nil), got...)
	}
}

func piggoJSON(t *testing.T, name string, code int, body string) piggoHandler {
	t.Helper()
	RequireNoSecrets(t, name, body)
	return func(w http.ResponseWriter, _ *http.Request, _ map[string]any) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(code)
		_, _ = w.Write([]byte(body))
	}
}

// newPigGoTestDriver 直接建驱动（固定「现在」），包上 BaseSite 走和生产一样的限速与重试。
func newPigGoTestDriver(baseURL string) (*piggoDriver, v2.Site) {
	d := newPigGoDriver(piggoDriverConfig{
		BaseURL: baseURL, WebURL: "https://piggo.me/", Token: piggoFixtureToken, SiteID: "piggo",
		Now: func() time.Time { return piggoFixtureNow },
	})
	return d, v2.NewBaseSite(d, v2.BaseSiteConfig{ID: "piggo", Name: "PigGo", Kind: v2.SitePigGo, RateLimit: 100, RateBurst: 100})
}

// newPigGoFactorySite 用站点定义的 CreateDriver 建站点（生产的工厂与凭据入口）。
func newPigGoFactorySite(t *testing.T, baseURL string) v2.Site {
	t.Helper()
	opts, err := json.Marshal(v2.PigGoOptions{APIKey: piggoFixtureToken})
	require.NoError(t, err)
	site, err := PigGoDefinition.CreateDriver(v2.SiteConfig{
		ID: "piggo", Name: "PigGo", BaseURL: baseURL, Options: opts, RateLimit: 100, RateBurst: 100,
	}, zap.NewNop())
	require.NoError(t, err)
	return site
}

func piggoNoPageDelay(t *testing.T) {
	t.Helper()
	old := piggoPageDelay
	piggoPageDelay = 0
	t.Cleanup(func() { piggoPageDelay = old })
}

func piggoCST(y int, m time.Month, d, hh, mm, ss int) time.Time {
	return time.Date(y, m, d, hh, mm, ss, 0, time.FixedZone("CST", 8*3600))
}

// --- Suite: Search ---

func testPigGoSearch(t *testing.T) {
	srv, requests := piggoServer(t, map[string]piggoHandler{
		"/v1/api/torrents": piggoJSON(t, "piggo_search", http.StatusOK, piggoSearchFixture),
	})
	_, site := newPigGoTestDriver(srv.URL)

	items, err := site.Search(context.Background(), v2.SearchQuery{Keyword: " 示例 ", Page: 2})
	require.NoError(t, err)
	require.Len(t, items, 3)

	reqs := requests()
	require.Len(t, reqs, 1)
	assert.Equal(t, http.MethodPost, reqs[0].method, "实验室接口一律 POST")
	assert.Equal(t, "/v1/api/torrents", reqs[0].path)
	assert.Equal(t, "Bearer "+piggoFixtureToken, reqs[0].auth)
	assert.Equal(t, "application/json", reqs[0].contentType)
	assert.Equal(t, map[string]any{"q": "示例", "page": float64(2), "per_page": float64(50)}, reqs[0].body)

	// 990001：只有实测有的字段，没有优惠与 H&R 的信息，按普通种、不标 H&R
	doc := items[0]
	assert.Equal(t, "990001", doc.ID)
	assert.Equal(t, "https://piggo.me/detail/990001", doc.URL)
	assert.Equal(t, "Sample.Show.S01.2026.2160p.WEB-DL.H.265.HDR-Demo", doc.Title)
	assert.Equal(t, "示例剧集 第一季 全30集 | 类型：剧情", doc.Subtitle)
	assert.Equal(t, int64(69052336701), doc.SizeBytes)
	assert.Equal(t, 5, doc.Seeders)
	assert.Equal(t, 0, doc.Leechers)
	assert.Equal(t, 3, doc.Snatched)
	assert.Equal(t, piggoCST(2026, 11, 8, 12, 0, 0).Unix(), doc.UploadedAt, "added_at 按北京时间")
	assert.Equal(t, "tt9900001", doc.IMDbID)
	assert.Equal(t, "99000001", doc.DoubanID)
	assert.Equal(t, v2.DiscountNone, doc.DiscountLevel)
	assert.True(t, doc.DiscountEndTime.IsZero())
	assert.False(t, doc.HasHR)
	assert.Equal(t, "/api/site/piggo/torrent/990001/download", doc.DownloadURL, "下载走 pt-tools 的代理，令牌不下发")
	assert.Equal(t, "piggo", doc.SourceSite)

	// 990002：前台字段写着免费、2026-12-01 20:30 结束，H&R 72 小时
	free := items[1]
	assert.Equal(t, "990002", free.ID)
	assert.Equal(t, v2.DiscountFree, free.DiscountLevel)
	assert.Equal(t, piggoCST(2026, 12, 1, 20, 30, 0).Unix(), free.DiscountEndTime.Unix())
	assert.Equal(t, v2.FreeUntil, free.Promotion(piggoFixtureNow).Validity)
	assert.True(t, free.HasHR)
	assert.Empty(t, free.IMDbID)

	// 990003：优惠不生效了（sp_state 还是 5），按普通种
	expired := items[2]
	assert.Equal(t, v2.DiscountNone, expired.DiscountLevel)
	assert.True(t, expired.DiscountEndTime.IsZero())
	assert.False(t, expired.HasHR, "hr_effective_hours 为 0 不是考核种")

	t.Run("FreeOnly", func(t *testing.T) {
		got, err := site.Search(context.Background(), v2.SearchQuery{Keyword: "示例", FreeOnly: true})
		require.NoError(t, err)
		require.Len(t, got, 1, "接口没有按优惠筛的参数，读回来只留免费的；不知道优惠的不算免费")
		assert.Equal(t, "990002", got[0].ID)
		last := requests()[len(requests())-1]
		assert.Equal(t, map[string]any{"q": "示例", "page": float64(1), "per_page": float64(50)}, last.body)
	})

	t.Run("ExternalIDsAndCategory", func(t *testing.T) {
		cases := []struct {
			query v2.SearchQuery
			want  map[string]any
		}{
			{v2.SearchQuery{Keyword: "tt0111161"}, map[string]any{"imdb_id": "tt0111161"}},
			{v2.SearchQuery{Keyword: "https://www.imdb.com/title/tt0111161/"}, map[string]any{"imdb_id": "tt0111161"}},
			{v2.SearchQuery{Keyword: "https://movie.douban.com/subject/1292052/"}, map[string]any{"douban_id": "1292052"}},
			{v2.SearchQuery{Keyword: "1917"}, map[string]any{"q": "1917"}},
			{v2.SearchQuery{Keyword: "示例", Category: "3, 5,abc"}, map[string]any{"q": "示例", "category_id": []any{float64(3), float64(5)}}},
			{v2.SearchQuery{PageSize: 500}, map[string]any{}},
		}
		for _, tc := range cases {
			_, err := site.Search(context.Background(), tc.query)
			require.NoError(t, err)
			body := requests()[len(requests())-1].body
			want := map[string]any{"page": float64(1), "per_page": float64(50)}
			if tc.query.PageSize > 0 {
				want["per_page"] = float64(100)
			}
			for k, v := range tc.want {
				want[k] = v
			}
			assert.Equal(t, want, body, tc.query.Keyword)
		}
	})

	t.Run("LongKeywordTruncated", func(t *testing.T) {
		_, err := site.Search(context.Background(), v2.SearchQuery{Keyword: strings.Repeat("猪", 100)})
		require.NoError(t, err)
		body := requests()[len(requests())-1].body
		assert.Equal(t, strings.Repeat("猪", 80), body["q"], "前端搜索框也只取前 80 个字")
	})

	t.Run("Empty", func(t *testing.T) {
		srv, _ := piggoServer(t, map[string]piggoHandler{
			"/v1/api/torrents": piggoJSON(t, "piggo_search_empty", http.StatusOK, piggoEmptySearchFixture),
		})
		_, other := newPigGoTestDriver(srv.URL)
		got, err := other.Search(context.Background(), v2.SearchQuery{Keyword: "没有"})
		require.NoError(t, err)
		assert.Empty(t, got)
	})

	t.Run("NotAList", func(t *testing.T) {
		srv, _ := piggoServer(t, map[string]piggoHandler{
			"/v1/api/torrents": piggoJSON(t, "piggo_me_as_search", http.StatusOK, piggoMeDocFixture),
		})
		_, other := newPigGoTestDriver(srv.URL)
		_, err := other.Search(context.Background(), v2.SearchQuery{Keyword: "x"})
		assert.ErrorIs(t, err, v2.ErrParseError, "data 里没有 items 不能当成没有结果")
	})

	t.Run("Errors", func(t *testing.T) {
		cases := []struct {
			name, body string
			code       int
			want       error
		}{
			{"Unauthorized", piggoUnauthorizedFixture, http.StatusUnauthorized, v2.ErrInvalidCredentials},
			{"NoticeGate", piggoNoticeGateFixture, http.StatusForbidden, errPigGoNoticeUnread},
			{"RateLimited", piggoRateLimitedFixture, http.StatusTooManyRequests, v2.ErrRateLimited},
			{"Challenge", piggoChallengeFixture, http.StatusForbidden, v2.ErrCloudflareChallenge},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				srv, _ := piggoServer(t, map[string]piggoHandler{
					"/v1/api/torrents": piggoJSON(t, "piggo_"+tc.name, tc.code, tc.body),
				})
				_, other := newPigGoTestDriver(srv.URL)
				_, err := other.Search(context.Background(), v2.SearchQuery{Keyword: "x"})
				require.Error(t, err)
				assert.ErrorIs(t, err, tc.want)
			})
		}
	})

	t.Run("BusinessError", func(t *testing.T) {
		srv, _ := piggoServer(t, map[string]piggoHandler{
			"/v1/api/torrents": piggoJSON(t, "piggo_code_nonzero", http.StatusOK, `{"code":500,"data":{},"msg":"服务器错误","time":0.001}`),
		})
		_, other := newPigGoTestDriver(srv.URL)
		_, err := other.Search(context.Background(), v2.SearchQuery{Keyword: "x"})
		require.Error(t, err, "HTTP 200 但信封 code 不是 0 不能当成功")
		assert.Contains(t, err.Error(), "服务器错误")
	})
}

// --- Suite: Detail ---

func testPigGoDetail(t *testing.T) {
	srv, requests := piggoServer(t, map[string]piggoHandler{
		"/v1/api/torrents/990004": piggoJSON(t, "piggo_detail_half", http.StatusOK, piggoDetailHalfFixture),
		"/v1/api/torrents/990005": piggoJSON(t, "piggo_detail_doc", http.StatusOK, piggoDetailDocFixture),
	})
	d, _ := newPigGoTestDriver(srv.URL)

	t.Run("HalfDown", func(t *testing.T) {
		item, err := d.GetTorrentDetail(context.Background(), "990004", "https://piggo.me/detail/990004", "")
		require.NoError(t, err)
		reqs := requests()
		last := reqs[len(reqs)-1]
		assert.Equal(t, http.MethodPost, last.method)
		assert.Equal(t, "/v1/api/torrents/990004", last.path)
		assert.Equal(t, map[string]any{}, last.body, "没有参数时发 {}")
		assert.Equal(t, "990004", item.ID)
		assert.Equal(t, "Sample.Guesthouse.Rules.S01.2026.1080p.WEB-DL.H.264-Demo", item.Title)
		assert.Equal(t, "示例民宿法则 第1季 10集全", item.Subtitle)
		assert.Equal(t, "示例民宿法则 第1季 10集全", item.GetSubTitle(), "RSS 过滤规则按 GetSubTitle 匹配副标题")
		assert.Equal(t, int64(27058293964), item.SizeBytes)
		assert.Equal(t, v2.DiscountPercent50, item.DiscountLevel)
		assert.True(t, item.DiscountEndTime.IsZero(), "promotion_until 为空是长期")
		assert.False(t, item.HasHR)
		assert.Equal(t, piggoCST(2026, 11, 20, 9, 15, 0).Unix(), item.UploadedAt)
		assert.Equal(t, piggoFixtureNow.Unix(), item.FetchedAt.Unix())
		assert.Equal(t, time.UTC, item.FetchedAt.Location())
	})

	t.Run("DocumentedFieldsOnly", func(t *testing.T) {
		item, err := d.GetTorrentDetail(context.Background(), "990005", "", "")
		require.NoError(t, err)
		assert.Equal(t, "990005", item.ID)
		assert.Equal(t, int64(10)<<30, item.SizeBytes)
		assert.Equal(t, v2.DiscountNone, item.DiscountLevel, "没有优惠字段：不知道，按普通种")
		assert.False(t, item.HasHR)
		assert.Equal(t, "tt9900005", item.IMDbID)
		assert.Equal(t, "99000005", item.DoubanID)
		assert.Equal(t, v2.FreeNotFree, item.Promotion(piggoFixtureNow).Validity)
	})

	t.Run("IDFromLinks", func(t *testing.T) {
		links := []struct{ guid, link string }{
			{"", "https://piggo.me/detail/990005"},
			{"", "https://api.piggo.me/v1/web/torrents/990005/dl/FAKEDLTOKEN0000000"},
			{"", "https://piggo.me/torrents/990005?tab=files"},
			{"anything", "details.php?id=990005"}, // 推送前重新验证资格时拼的链接
			{"990005", ""},
			{"https://piggo.me/detail/990005", ""},
		}
		for _, l := range links {
			before := len(requests())
			item, err := d.GetTorrentDetail(context.Background(), l.guid, l.link, "")
			require.NoError(t, err, l)
			assert.Equal(t, "990005", item.ID, l)
			reqs := requests()
			require.Len(t, reqs, before+1)
			assert.Equal(t, "/v1/api/torrents/990005", reqs[before].path, l)
		}
	})

	t.Run("NotFound", func(t *testing.T) {
		_, err := d.GetTorrentDetail(context.Background(), "990099", "", "")
		require.Error(t, err)
		assert.ErrorIs(t, err, v2.ErrTorrentNotFound)
		assert.ErrorIs(t, err, v2.ErrTorrentDetailUnavailable)
	})

	t.Run("NoID", func(t *testing.T) {
		before := len(requests())
		_, err := d.GetTorrentDetail(context.Background(), "abc", "https://piggo.me/torrents", "")
		require.Error(t, err)
		assert.ErrorIs(t, err, v2.ErrInvalidTorrentID)
		assert.Len(t, requests(), before, "认不出编号就不去请求")
	})

	t.Run("FactoryExposesDetailFetcher", func(t *testing.T) {
		site := newPigGoFactorySite(t, srv.URL)
		provider, ok := site.(v2.DetailFetcherProvider)
		require.True(t, ok)
		fetcher := provider.GetDetailFetcher()
		require.NotNil(t, fetcher, "RSS 取详情、推送前核对免费要用它")
		item, err := fetcher.GetTorrentDetail(context.Background(), "990004", "", "")
		require.NoError(t, err)
		assert.Equal(t, v2.DiscountPercent50, item.DiscountLevel)
	})
}

// --- Suite: UserInfo ---

func piggoUserRoutes(t *testing.T, me string, seeding piggoHandler) map[string]piggoHandler {
	t.Helper()
	return map[string]piggoHandler{
		"/v1/api/me":          piggoJSON(t, "piggo_me", http.StatusOK, me),
		"/v1/api/me/torrents": seeding,
	}
}

func piggoSeedingPages(t *testing.T) piggoHandler {
	t.Helper()
	p1 := piggoJSON(t, "piggo_seeding_p1", http.StatusOK, piggoSeedingPage1Fixture)
	p2 := piggoJSON(t, "piggo_seeding_p2", http.StatusOK, piggoSeedingPage2Fixture)
	return func(w http.ResponseWriter, r *http.Request, body map[string]any) {
		if body["page"] == float64(2) {
			p2(w, r, body)
			return
		}
		p1(w, r, body)
	}
}

func testPigGoUserInfo(t *testing.T) {
	piggoNoPageDelay(t)
	srv, requests := piggoServer(t, piggoUserRoutes(t, piggoMeDocFixture, piggoSeedingPages(t)))
	site := newPigGoFactorySite(t, srv.URL)
	assert.Equal(t, v2.SitePigGo, site.Kind())

	info, err := site.GetUserInfo(context.Background())
	require.NoError(t, err)

	reqs := requests()
	require.Len(t, reqs, 3)
	assert.Equal(t, "/v1/api/me", reqs[0].path)
	assert.Equal(t, map[string]any{}, reqs[0].body)
	assert.Equal(t, "Bearer "+piggoFixtureToken, reqs[0].auth)
	assert.Equal(t, "/v1/api/me/torrents", reqs[1].path)
	assert.Equal(t, map[string]any{"kind": "seeding", "page": float64(1), "per_page": float64(100)}, reqs[1].body)
	assert.Equal(t, map[string]any{"kind": "seeding", "page": float64(2), "per_page": float64(100)}, reqs[2].body)
	for _, r := range reqs {
		assert.Equal(t, http.MethodPost, r.method)
	}

	assert.Equal(t, "piggo", info.Site)
	assert.Equal(t, "990099", info.UserID)
	assert.Equal(t, "demouser", info.Username)
	assert.Equal(t, "乳猪", info.LevelName)
	assert.Equal(t, "乳猪", info.Rank)
	assert.Equal(t, 2, info.LevelID)
	// 「1.50 TB」「512.00 GB」按 1024 进位；文档里没有分享率，用上传除以下载
	assert.Equal(t, int64(3)<<39, info.Uploaded, "1.5 TiB")
	assert.Equal(t, int64(512)<<30, info.Downloaded, "512 GiB")
	assert.InDelta(t, 3.0, info.Ratio, 1e-9)
	assert.InDelta(t, 1234.5, info.Bonus, 1e-9)
	assert.Zero(t, info.TrueUploaded)
	assert.Zero(t, info.JoinDate)
	assert.Zero(t, info.LastAccess, "文档的 /me 没有最近访问时间，不拿探测时间顶替")
	// 做种：两页一共 3 个，2 GiB + 1 GiB + 512 MiB
	assert.Equal(t, 3, info.Seeding)
	assert.Equal(t, 3, info.SeederCount)
	assert.Equal(t, int64(2)<<30+int64(1)<<30+int64(512)<<20, info.SeederSize)

	// 登录探测：用户名有了但没有最近访问时间，报解析失败（猪猪不用 NexusPHP 那样按探测时间兜底）
	clock := sitelogin.NewFakeClock(piggoFixtureNow)
	res := sitelogin.ClassifyUserInfo(PigGoDefinition, info, nil, clock)
	assert.Equal(t, sitelogin.PARSE_ERROR, res.Status)
	assert.Nil(t, res.LastAccessAt)

	t.Run("ExtendedFields", func(t *testing.T) {
		srv, _ := piggoServer(t, piggoUserRoutes(t, piggoMeExtendedFixture, piggoSeedingPages(t)))
		site := newPigGoFactorySite(t, srv.URL)
		info, err := site.GetUserInfo(context.Background())
		require.NoError(t, err)
		assert.Equal(t, int64(5)<<38, info.Uploaded, "1.25 TiB")
		assert.Equal(t, int64(512)<<30, info.Downloaded)
		assert.InDelta(t, 2.5, info.Ratio, 1e-9, "接口给了分享率就用它")
		assert.Equal(t, int64(3)<<39, info.TrueUploaded)
		assert.Equal(t, int64(5)<<38, info.TrueDownloaded)
		assert.InDelta(t, 4321, info.SeedingBonus, 1e-9)
		assert.InDelta(t, 12.5, info.BonusPerHour, 1e-9)
		assert.InDelta(t, 3.25, info.SeedingBonusPerHour, 1e-9)
		assert.Equal(t, 1, info.Leeching)
		assert.Equal(t, 3, info.Seeding, "做种数以做种列表的总数为准")
		assert.Equal(t, piggoCST(2024, 3, 15, 20, 11, 9).Unix(), info.JoinDate)
		assert.Equal(t, piggoCST(2026, 11, 30, 10, 52, 0).Unix(), info.LastAccess, "不看后面的相对时间")

		clock := sitelogin.NewFakeClock(piggoFixtureNow)
		res := sitelogin.ClassifyUserInfo(PigGoDefinition, info, nil, clock)
		require.Equal(t, sitelogin.OK, res.Status)
		require.NotNil(t, res.LastAccessAt)
		assert.Equal(t, piggoCST(2026, 11, 30, 10, 52, 0).Unix(), res.LastAccessAt.Unix())
		assert.Equal(t, sitelogin.ProbeSourceHTTPAPIKey, res.Source)

		probe, err := sitelogin.HTTPTransport{}.FetchUserInfo(context.Background(), PigGoDefinition, site, clock)
		require.NoError(t, err)
		assert.Equal(t, sitelogin.OK, probe.Status)
		assert.Equal(t, sitelogin.ProbeSourceHTTPAPIKey, probe.Source)
	})

	t.Run("SeedingListUnavailable", func(t *testing.T) {
		srv, _ := piggoServer(t, piggoUserRoutes(t, piggoMeDocFixture, piggoJSON(t, "piggo_seeding_429", http.StatusTooManyRequests, piggoRateLimitedFixture)))
		site := newPigGoFactorySite(t, srv.URL)
		info, err := site.GetUserInfo(context.Background())
		require.Error(t, err)
		var partial *v2.PartialUserInfoError
		require.ErrorAs(t, err, &partial)
		assert.Equal(t, []string{"seeding", "seederSize"}, partial.Missing)
		assert.ErrorIs(t, err, v2.ErrRateLimited)
		assert.Equal(t, "demouser", info.Username, "取到的部分照样交回去")
		assert.Equal(t, int64(3)<<39, info.Uploaded)
	})

	t.Run("SeedingTooManyPages", func(t *testing.T) {
		page := `{"code":0,"data":{"kind":"seeding","items":[{"id":990001,"name":"x","size":1073741824}],"page":1,"pages":99,"per_page":1,"total":99},"msg":"","time":0.01}`
		srv, reqs := piggoServer(t, piggoUserRoutes(t, piggoMeDocFixture, piggoJSON(t, "piggo_seeding_many", http.StatusOK, page)))
		site := newPigGoFactorySite(t, srv.URL)
		info, err := site.GetUserInfo(context.Background())
		var partial *v2.PartialUserInfoError
		require.ErrorAs(t, err, &partial)
		assert.Equal(t, []string{"seederSize"}, partial.Missing, "做种数有总数，体积没读完")
		assert.Equal(t, 99, info.Seeding)
		assert.Zero(t, info.SeederSize)
		assert.Len(t, reqs(), 1+piggoSeedingMaxPages)
	})

	t.Run("Errors", func(t *testing.T) {
		cases := []struct {
			name, body string
			code       int
			want       error
			probe      sitelogin.ProbeStatus
		}{
			{"Unauthorized", piggoUnauthorizedFixture, http.StatusUnauthorized, v2.ErrInvalidCredentials, sitelogin.KEY_ERROR},
			{"NoticeGate", piggoNoticeGateFixture, http.StatusForbidden, errPigGoNoticeUnread, sitelogin.UNKNOWN},
			{"RateLimited", piggoRateLimitedFixture, http.StatusTooManyRequests, v2.ErrRateLimited, sitelogin.RATE_LIMITED},
			{"Challenge", piggoChallengeFixture, http.StatusForbidden, v2.ErrCloudflareChallenge, sitelogin.CHALLENGE},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				srv, _ := piggoServer(t, map[string]piggoHandler{
					"/v1/api/me": piggoJSON(t, "piggo_me_"+tc.name, tc.code, tc.body),
				})
				site := newPigGoFactorySite(t, srv.URL)
				_, err := site.GetUserInfo(context.Background())
				require.Error(t, err)
				assert.ErrorIs(t, err, tc.want)
				probe, perr := sitelogin.HTTPTransport{}.FetchUserInfo(context.Background(), PigGoDefinition, site, sitelogin.NewFakeClock(piggoFixtureNow))
				require.NoError(t, perr)
				assert.Equal(t, tc.probe, probe.Status)
				if tc.name == "NoticeGate" {
					assert.Contains(t, probe.Diagnostic, "必读公告", "说清楚是公告挡住了，不说成 Cookie 失效")
				}
			})
		}
	})

	t.Run("NoUser", func(t *testing.T) {
		srv, _ := piggoServer(t, map[string]piggoHandler{
			"/v1/api/me": piggoJSON(t, "piggo_me_empty", http.StatusOK, `{"code":0,"data":{"user":null},"msg":"","time":0.001}`),
		})
		site := newPigGoFactorySite(t, srv.URL)
		_, err := site.GetUserInfo(context.Background())
		assert.ErrorIs(t, err, v2.ErrParseError)
	})
}

// /me 没给上传下载（stats 为 null、缺这两项、写法认不出或类型不对）时不交回 0 当统计：按部分结果报缺 uploaded、downloaded、
// ratio（没有饲料时报缺 bonus），由 UserInfoService 沿用上一次的、没有上一次的不保存；做种列表里有种子没有体积时报缺 seederSize。
func TestPigGoUserInfoMissingStats(t *testing.T) {
	piggoNoPageDelay(t)
	meWith := func(stats string) string {
		return `{"code":0,"data":{"user":{"id":990099,"username":"demouser","class":{"id":2,"slug":"user","name":"乳猪","sort":2},` +
			`"last_access":"2026-11-30 10:52:00 (< 9分钟前)","stats":` + stats + `}},"msg":"","time":0.01}`
	}
	cases := []struct {
		name, stats string
		missing     []string
	}{
		{"StatsNull", `null`, []string{"uploaded", "downloaded", "ratio", "bonus"}},
		{"NoTraffic", `{"bonus":1234.5}`, []string{"uploaded", "downloaded", "ratio"}},
		{"UnknownSizeText", `{"bonus":1234.5,"uploaded":"1.50 TB (实际)","downloaded":"512 GB↓"}`, []string{"uploaded", "downloaded", "ratio"}},
		{"UploadedOnly", `{"bonus":1234.5,"uploaded":"1.50 TB","ratio":"3.000"}`, []string{"uploaded", "downloaded", "ratio"}},
		{"WrongType", `{"bonus":1234.5,"uploaded":{"bytes":1},"downloaded":"512.00 GB"}`, []string{"uploaded", "downloaded", "ratio"}},
		{"NoBonus", `{"uploaded":"1.50 TB","downloaded":"512.00 GB"}`, []string{"bonus"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			srv, _ := piggoServer(t, piggoUserRoutes(t, meWith(tc.stats), piggoSeedingPages(t)))
			site := newPigGoFactorySite(t, srv.URL)
			info, err := site.GetUserInfo(context.Background())
			var partial *v2.PartialUserInfoError
			require.ErrorAs(t, err, &partial, "用户名到手了：按部分结果报，不把 0 当成完整的统计")
			assert.ElementsMatch(t, tc.missing, partial.Missing)
			assert.ErrorIs(t, err, v2.ErrParseError)
			assert.Equal(t, "demouser", info.Username)
			assert.Equal(t, 3, info.Seeding, "做种列表照样读")
			assert.Equal(t, int64(2)<<30+int64(1)<<30+int64(512)<<20, info.SeederSize)

			// 登录探测照样认：用户名与最近访问时间都有
			probe, perr := sitelogin.HTTPTransport{}.FetchUserInfo(context.Background(), PigGoDefinition, site, sitelogin.NewFakeClock(piggoFixtureNow))
			require.NoError(t, perr)
			assert.Equal(t, sitelogin.OK, probe.Status)
		})
	}

	t.Run("ServiceKeepsPrevious", func(t *testing.T) {
		srv, _ := piggoServer(t, piggoUserRoutes(t, meWith(`null`), piggoSeedingPages(t)))
		site := newPigGoFactorySite(t, srv.URL)
		repo := v2.NewInMemoryUserInfoRepo()
		svc := v2.NewUserInfoService(v2.UserInfoServiceConfig{Repo: repo, Logger: zap.NewNop()})
		svc.RegisterSite(site)
		ctx := context.Background()

		_, err := svc.FetchAndSave(ctx, "piggo")
		require.Error(t, err, "没有上一次的：不把 0 存进统计")
		_, err = repo.Get(ctx, "piggo")
		require.ErrorIs(t, err, v2.ErrSiteNotFound)

		require.NoError(t, repo.Save(ctx, v2.UserInfo{Site: "piggo", Username: "demouser", Uploaded: 3 << 39, Downloaded: 512 << 30, Ratio: 3, Bonus: 1234.5}))
		info, err := svc.FetchAndSave(ctx, "piggo")
		require.NoError(t, err)
		assert.Equal(t, int64(3)<<39, info.Uploaded, "沿用上一次的")
		assert.Equal(t, int64(512)<<30, info.Downloaded)
		assert.InDelta(t, 3.0, info.Ratio, 1e-9)
		assert.InDelta(t, 1234.5, info.Bonus, 1e-9)
		assert.Equal(t, 3, info.Seeding, "这次取到的照用")
		saved, err := repo.Get(ctx, "piggo")
		require.NoError(t, err)
		assert.Equal(t, int64(3)<<39, saved.Uploaded)
	})

	t.Run("SeedingItemWithoutSize", func(t *testing.T) {
		page := `{"code":0,"data":{"kind":"seeding","items":[{"id":990001,"name":"x","size":1073741824},{"id":990002,"name":"y"},` +
			`{"id":990003,"name":"z","size":"1 GB"}],"page":1,"pages":1,"per_page":100,"total":3},"msg":"","time":0.01}`
		srv, _ := piggoServer(t, piggoUserRoutes(t, piggoMeExtendedFixture, piggoJSON(t, "piggo_seeding_nosize", http.StatusOK, page)))
		site := newPigGoFactorySite(t, srv.URL)
		info, err := site.GetUserInfo(context.Background())
		var partial *v2.PartialUserInfoError
		require.ErrorAs(t, err, &partial)
		assert.Equal(t, []string{"seederSize"}, partial.Missing, "有种子没给体积：做种数照记，体积不当成做种体积")
		assert.Equal(t, 3, info.Seeding)
		assert.Zero(t, info.SeederSize)
		assert.Equal(t, int64(5)<<38, info.Uploaded, "/me 的统计照用")
	})
}

// --- 下载 ---

func TestPigGoDownload(t *testing.T) {
	const dlPath = "/v1/web/torrents/990001/dl/FAKEDLTOKEN0000000000"
	var srvURL string
	srv, requests := piggoServer(t, map[string]piggoHandler{
		"/v1/api/torrents/990001/download-link": func(w http.ResponseWriter, _ *http.Request, _ map[string]any) {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"code":0,"data":{"url":"` + srvURL + dlPath + `"},"msg":"","time":0.01}`))
		},
		dlPath: func(w http.ResponseWriter, _ *http.Request, _ map[string]any) {
			w.Header().Set("Content-Type", "application/x-bittorrent")
			_, _ = w.Write([]byte(piggoFakeTorrent))
		},
		"/v1/api/torrents/990002/download-link": piggoJSON(t, "piggo_dl_forbidden", http.StatusForbidden, piggoForbiddenFixture),
		"/v1/api/torrents/990003/download-link": piggoJSON(t, "piggo_dl_nourl", http.StatusOK, `{"code":0,"data":{},"msg":"","time":0.01}`),
	})
	srvURL = srv.URL
	_, site := newPigGoTestDriver(srv.URL)

	data, err := site.Download(context.Background(), "990001")
	require.NoError(t, err)
	assert.Equal(t, piggoFakeTorrent, string(data))
	reqs := requests()
	require.Len(t, reqs, 2, "先签发下载地址，再下载种子文件")
	assert.Equal(t, http.MethodPost, reqs[0].method)
	assert.Equal(t, "/v1/api/torrents/990001/download-link", reqs[0].path)
	assert.Equal(t, "Bearer "+piggoFixtureToken, reqs[0].auth)
	assert.Equal(t, http.MethodGet, reqs[1].method)
	assert.Equal(t, dlPath, reqs[1].path)
	assert.Empty(t, reqs[1].auth, "下载种子文件不带令牌")

	t.Run("ProductionFactory", func(t *testing.T) {
		factorySite := newPigGoFactorySite(t, srv.URL)
		data, err := factorySite.Download(context.Background(), "990001")
		require.NoError(t, err)
		assert.Equal(t, piggoFakeTorrent, string(data))
	})

	t.Run("ParseDownloadWithoutContext", func(t *testing.T) {
		d, _ := newPigGoTestDriver(srv.URL)
		req, err := d.PrepareDownload("990001")
		require.NoError(t, err)
		res, err := d.Execute(context.Background(), req)
		require.NoError(t, err)
		data, err := d.ParseDownload(res)
		require.NoError(t, err)
		assert.Equal(t, piggoFakeTorrent, string(data))
	})

	t.Run("Forbidden", func(t *testing.T) {
		_, err := site.Download(context.Background(), "990002")
		require.Error(t, err)
		assert.Contains(t, err.Error(), "无权")
		assert.NotErrorIs(t, err, v2.ErrInvalidCredentials, "无权下载不是令牌失效")
	})

	t.Run("NoURL", func(t *testing.T) {
		_, err := site.Download(context.Background(), "990003")
		assert.ErrorIs(t, err, errPigGoNoDownload)
	})

	t.Run("TorrentGone", func(t *testing.T) {
		before := len(requests())
		_, err := site.Download(context.Background(), "990099")
		assert.ErrorIs(t, err, v2.ErrTorrentNotFound)
		assert.Len(t, requests(), before+1, "签发 404 就不再去下载")
	})

	t.Run("InvalidID", func(t *testing.T) {
		before := len(requests())
		_, err := site.Download(context.Background(), "../etc")
		assert.ErrorIs(t, err, v2.ErrInvalidTorrentID)
		assert.Len(t, requests(), before)
	})

	t.Run("NotATorrent", func(t *testing.T) {
		var otherURL string
		srv, _ := piggoServer(t, map[string]piggoHandler{
			"/v1/api/torrents/990001/download-link": func(w http.ResponseWriter, _ *http.Request, _ map[string]any) {
				_, _ = w.Write([]byte(`{"code":0,"data":{"url":"` + otherURL + dlPath + `"},"msg":"","time":0.01}`))
			},
			dlPath: piggoJSON(t, "piggo_dl_json", http.StatusOK, piggoNotFoundFixture),
		})
		otherURL = srv.URL
		_, other := newPigGoTestDriver(srv.URL)
		_, err := other.Download(context.Background(), "990001")
		assert.ErrorIs(t, err, v2.ErrNotTorrentFile, "JSON 不能当种子")
	})

	t.Run("OffSiteLinkNotFetched", func(t *testing.T) {
		srv, reqs := piggoServer(t, map[string]piggoHandler{
			"/v1/api/torrents/990001/download-link": piggoJSON(t, "piggo_dl_offsite", http.StatusOK,
				`{"code":0,"data":{"url":"https://tracker.elsewhere.invalid`+dlPath+`"},"msg":"","time":0.01}`),
		})
		_, other := newPigGoTestDriver(srv.URL)
		_, err := other.Download(context.Background(), "990001")
		require.Error(t, err)
		assert.Contains(t, err.Error(), "不在站点的域名上")
		assert.NotErrorIs(t, err, v2.ErrNetworkError, "没有发出请求")
		assert.Len(t, reqs(), 1)
	})
}

// 签发的下载地址整段都是凭证：下载种子文件遇到传输错误时（错误文本里有完整地址），路径里的令牌、查询参数都要隐去，
// 令牌放在哪、多长都一样；只留主机与种子编号，错误链照旧（errors.Is 认得出网络错误）。
func TestPigGoDownloadErrorHidesToken(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	closed := "http://" + ln.Addr().String()
	require.NoError(t, ln.Close())

	const token = "FAKEDLTOKENabcdefghijklmnopqrstuvwxyz0123456789"
	cases := []struct{ name, url, secret, keep string }{
		{"PathToken", closed + "/v1/web/torrents/990001/dl/" + token, token, "/v1/web/torrents/990001/***"},
		{"QueryToken", closed + "/v1/web/torrents/990001/dl?t=" + token, token, "/v1/web/torrents/990001/***"},
		{"TrailingSlash", closed + "/v1/web/torrents/990001/dl/" + token + "/", token, "/v1/web/torrents/990001/***"},
		{"ShortToken", closed + "/v1/web/torrents/990001/dl/ab12", "ab12", "/v1/web/torrents/990001/***"},
		{"OtherShape", closed + "/files/" + token + ".torrent?sig=" + token, token, closed + "/***"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			srv, _ := piggoServer(t, map[string]piggoHandler{
				"/v1/api/torrents/990001/download-link": func(w http.ResponseWriter, _ *http.Request, _ map[string]any) {
					w.Header().Set("Content-Type", "application/json")
					_, _ = w.Write([]byte(`{"code":0,"data":{"url":"` + tc.url + `"},"msg":"","time":0.01}`))
				},
			})
			d, _ := newPigGoTestDriver(srv.URL)
			_, err := d.Download(context.Background(), "990001")
			require.Error(t, err)
			assert.ErrorIs(t, err, v2.ErrNetworkError, "错误链照旧")
			assert.NotContains(t, err.Error(), tc.secret, "错误文本里不能有下载令牌")
			assert.Contains(t, err.Error(), tc.keep, "留下主机与种子编号便于排查")
		})
	}
}

// qB 兼容入口、AI 助手与 MCP 按下载地址认站点和种子编号：签发的下载地址与换程序以前的 download.php?id= 都认成猪猪的种子
// （只取编号，由驱动重新签发下载地址）；网页详情页不是下载地址。
func TestPigGoResolveDownloadURL(t *testing.T) {
	r := v2.NewTrackerResolver()
	cases := map[string]string{
		"https://piggo.me/v1/web/torrents/990001/dl/FAKEDLTOKEN0000":             "990001",
		"https://api.piggo.me/v1/web/torrents/990001/dl/FAKEDLTOKEN0000":         "990001",
		"https://piggo.me/download.php?id=990001&passkey=FAKE_TEST_PASSKEY_1234": "990001",
		"https://piggo.me/detail/990001":                                         "",
	}
	for raw, want := range cases {
		site, id, ok := r.ResolveDownloadURL(raw)
		if want == "" {
			assert.False(t, ok, raw)
			continue
		}
		require.True(t, ok, raw)
		assert.Equal(t, "piggo", site, raw)
		assert.Equal(t, want, id, raw)
	}
}

// --- 定义、工厂、签到、H&R ---

func TestPigGoDefinition(t *testing.T) {
	def, ok := v2.GetDefinitionRegistry().Get("piggo")
	require.True(t, ok)
	assert.Same(t, PigGoDefinition, def)
	require.NoError(t, def.Validate())
	assert.Equal(t, v2.SchemaPigGo, def.Schema)
	assert.Equal(t, v2.AuthMethodAPIKey, def.AuthMethod)
	assert.Equal(t, []string{"https://api.piggo.me/"}, def.URLs)
	assert.Equal(t, "https://piggo.me/", def.WebURL)
	assert.Equal(t, "+0800", def.TimezoneOffset)
	assert.Nil(t, def.UserInfo, "用户信息由驱动读接口，不用 NexusPHP 的页面选择器")
	assert.Nil(t, def.Selectors)
	assert.Empty(t, def.TrackerHosts, "新 tracker 的域名没有核实，不登记")
	// 站点定义按每分钟 18 次限速，低于实验室接口最紧的签发下载链接（每分钟 20 次）
	assert.LessOrEqual(t, def.RateLimit*60, 20.0)

	// 签到：只在网页上，实验室接口没有；定义与实例都报不支持，也不会去请求
	supported, reason := v2.AttendanceSupport(def)
	assert.False(t, supported)
	assert.Contains(t, reason, "实验室接口没有签到")
	srv, requests := piggoServer(t, nil)
	site := newPigGoFactorySite(t, srv.URL)
	capable, ok := site.(v2.AttendanceCapable)
	require.True(t, ok)
	assert.False(t, capable.SupportsAttendance())
	_, err := capable.Attend(context.Background())
	assert.ErrorIs(t, err, v2.ErrAttendanceUnsupported)
	assert.Empty(t, requests())

	// H&R：考核种由分区与单种设置决定，不是整站；定义里不写时长，用站点设置里填的
	assert.False(t, def.HREnabled)
	for _, size := range []int64{0, 1 << 30, 1 << 40} {
		assert.Zero(t, v2.ResolveHRSeedTimeH(def, size, 0), size)
		assert.Equal(t, 72, v2.ResolveHRSeedTimeH(def, size, 72), size)
	}
	assert.Empty(t, def.LevelRequirements, "等级要求没有采到，不写")
}

func TestPigGoFactory(t *testing.T) {
	_, err := PigGoDefinition.CreateDriver(v2.SiteConfig{ID: "piggo", Options: json.RawMessage(`{}`)}, zap.NewNop())
	require.Error(t, err)
	assert.Contains(t, err.Error(), "存取令牌")

	_, err = PigGoDefinition.CreateDriver(v2.SiteConfig{ID: "piggo", Options: json.RawMessage(`{bad`)}, zap.NewNop())
	require.Error(t, err)

	site, err := PigGoDefinition.CreateDriver(v2.SiteConfig{
		ID: "piggo", Name: "PigGo", Options: json.RawMessage(`{"apiKey":" ` + piggoFixtureToken + ` "}`),
	}, nil)
	require.NoError(t, err)
	assert.Equal(t, "piggo", site.ID())
	assert.Equal(t, v2.SitePigGo, site.Kind())
	base, ok := site.(*v2.BaseSite[piggoRequest, piggoResponse])
	require.True(t, ok)
	d, ok := base.GetDriver().(*piggoDriver)
	require.True(t, ok)
	assert.Equal(t, "https://api.piggo.me", d.baseURL, "没给地址时用定义里的")
	assert.Equal(t, "https://piggo.me", d.webURL)
	assert.Equal(t, piggoFixtureToken, d.token, "令牌去掉首尾空白")

	// 填成接口根路径（…/v1/api）也认
	d2 := newPigGoDriver(piggoDriverConfig{BaseURL: "https://api.piggo.me/v1/api/", Token: "x"})
	assert.Equal(t, "https://api.piggo.me", d2.baseURL)

	// 生产的凭据入口：站点注册表按 API Key 建实例，没填时报缺什么
	registry := v2.NewSiteRegistry(nil)
	meta, ok := registry.Get("piggo")
	require.True(t, ok)
	assert.Equal(t, v2.SitePigGo, meta.Kind)
	assert.Equal(t, v2.AuthMethodAPIKey, meta.AuthMethod)
	_, err = registry.CreateSite("piggo", v2.SiteCredentials{Cookie: "c_secure_uid=1"}, "")
	require.Error(t, err, "旧的 Cookie 用不了")
	assert.Contains(t, err.Error(), "requires API key")
	reg, err := registry.CreateSite("piggo", v2.SiteCredentials{APIKey: piggoFixtureToken}, "")
	require.NoError(t, err)
	assert.Equal(t, v2.SitePigGo, reg.Kind())
}

func TestPigGoParsing(t *testing.T) {
	sizes := map[string]int64{
		"1.00 GB":   1 << 30,
		"999.99 GB": 1073731086581,  // 999.99 × 1024³ = 1073731086581.76，取整
		"9.99 TB":   10984121161482, // 9.99 × 1024⁴ = 10984121161482.24，取整
		"0 B":       0,
		"512 KB":    512 << 10,
		"1.5 GiB":   3 << 29,
		"1,024 MB":  1 << 30,
		"12345":     12345,
	}
	for text, want := range sizes {
		got, ok := piggoParseSize(text)
		assert.True(t, ok, text)
		assert.Equal(t, want, got, text)
	}
	for _, bad := range []string{"", "N/A", "GB", "1.2.3 GB"} {
		_, ok := piggoParseSize(bad)
		assert.False(t, ok, bad)
	}

	ratios := map[string]float64{`"1.234"`: 1.234, `2.5`: 2.5, `"Inf."`: v2.InfiniteRatio, `"∞"`: v2.InfiniteRatio, `"1,024.5"`: 1024.5}
	for raw, want := range ratios {
		got, ok := piggoRatio(json.RawMessage(raw))
		assert.True(t, ok, raw)
		assert.InDelta(t, want, got, 1e-9, raw)
	}
	for _, bad := range []string{``, `null`, `"---"`} {
		_, ok := piggoRatio(json.RawMessage(bad))
		assert.False(t, ok, bad)
	}

	times := map[string]int64{
		"2026-11-08 12:00:00":          piggoCST(2026, 11, 8, 12, 0, 0).Unix(),
		"2026-11-30 10:52:00 (< 9分钟前)": piggoCST(2026, 11, 30, 10, 52, 0).Unix(),
		"  2026-01-01 00:00:00  ":      piggoCST(2026, 1, 1, 0, 0, 0).Unix(),
		"2026-11-08T04:00:00Z":         time.Date(2026, 11, 8, 4, 0, 0, 0, time.UTC).Unix(),
		"2026-11-08T12:00:00+08:00":    piggoCST(2026, 11, 8, 12, 0, 0).Unix(),
		"2026-06-15 13:14:15 (1年5月前)":  piggoCST(2026, 6, 15, 13, 14, 15).Unix(),
	}
	for text, want := range times {
		got, ok := piggoParseTime(text)
		require.True(t, ok, text)
		assert.Equal(t, want, got.Unix(), text)
	}
	for _, bad := range []string{"", "昨天", "2026/11/08 12:00"} {
		_, ok := piggoParseTime(bad)
		assert.False(t, ok, bad)
	}

	levels := []struct {
		down, up float64
		want     v2.DiscountLevel
	}{
		{0, 1, v2.DiscountFree},
		{0, 2, v2.Discount2xFree},
		{0.5, 1, v2.DiscountPercent50},
		{0.5, 2, v2.Discount2x50},
		{0.3, 1, v2.DiscountPercent30},
		{0.7, 1, v2.DiscountPercent70},
		{1, 2, v2.Discount2xUp},
		{1, 1, v2.DiscountNone},
	}
	for _, l := range levels {
		assert.Equal(t, l.want, piggoLevelFromRates(l.down, l.up), "down=%v up=%v", l.down, l.up)
	}
	// 只有优惠编号、没有倍率时不判成免费：编号的含义没有核实，2（NexusPHP 的免费）不算优惠，4（2X 免费）只算 2X
	spStates := map[int]v2.DiscountLevel{
		0: v2.DiscountNone, 1: v2.DiscountNone, 2: v2.DiscountNone, 3: v2.Discount2xUp, 4: v2.Discount2xUp,
		5: v2.DiscountPercent50, 6: v2.Discount2x50, 7: v2.DiscountPercent30, 8: v2.DiscountNone,
	}
	for sp, want := range spStates {
		assert.Equal(t, want, piggoLevelFromSPState(sp), sp)
	}
}

// 优惠只在 promotion_active 为真时算：没有这个字段（实验室接口实测不返回）时不知道，按普通种；结束时间写了却读不了时免费按「未知」。
func TestPigGoPromotionRules(t *testing.T) {
	d := newPigGoDriver(piggoDriverConfig{BaseURL: "https://api.piggo.me/", Token: "x", Now: func() time.Time { return piggoFixtureNow }})
	active, inactive := piggoOpt(true), piggoOpt(false)
	two, four, five := piggoOpt(2), piggoOpt(4), piggoOpt(5)
	free := piggoOpt(piggoPromotion{Down: piggoOpt(0.0)})
	cases := []struct {
		name     string
		t        piggoTorrent
		level    v2.DiscountLevel
		validity v2.FreeValidity
	}{
		{"NoFields", piggoTorrent{ID: 1}, v2.DiscountNone, v2.FreeNotFree},
		{"SPStateWithoutActiveFlag", piggoTorrent{ID: 1, SPState: two}, v2.DiscountNone, v2.FreeNotFree},
		{"Inactive", piggoTorrent{ID: 1, SPState: two, PromotionActive: inactive}, v2.DiscountNone, v2.FreeNotFree},
		// 只有优惠编号时不判成免费（编号的含义没有核实），非免费的级别照样补上
		{"ActiveSPStateOnlyNotFree", piggoTorrent{ID: 1, SPState: two, PromotionActive: active, PromotionUntil: piggoOpt("2026-12-01 00:00:00")}, v2.DiscountNone, v2.FreeNotFree},
		{"ActiveSPState2xFreeOnlyIs2x", piggoTorrent{ID: 1, SPState: four, PromotionActive: active}, v2.Discount2xUp, v2.FreeNotFree},
		{"ActiveSPStateHalf", piggoTorrent{ID: 1, SPState: five, PromotionActive: active}, v2.DiscountPercent50, v2.FreeNotFree},
		{"RatesBeatSPState", piggoTorrent{ID: 1, SPState: five, PromotionActive: active, Promotion: free, PromotionUntil: piggoOpt("2026-12-01 00:00:00")}, v2.DiscountFree, v2.FreeUntil},
		{"ActiveNoEnd", piggoTorrent{ID: 1, PromotionActive: active, Promotion: free}, v2.DiscountFree, v2.FreeUnknown},
		{"EndPassed", piggoTorrent{ID: 1, PromotionActive: active, Promotion: free, PromotionUntil: piggoOpt("2026-11-30 11:59:59")}, v2.DiscountNone, v2.FreeNotFree},
		{"EndUnparsable", piggoTorrent{ID: 1, PromotionActive: active, Promotion: free, PromotionUntil: piggoOpt("下周")}, v2.DiscountFree, v2.FreeUnknown},
		{"EndNotText", piggoTorrent{ID: 1, PromotionActive: active, Promotion: free, PromotionUntil: piggoOptional[string]{Invalid: true}}, v2.DiscountFree, v2.FreeUnknown},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			item, ok := d.toItem(tc.t, piggoFixtureNow)
			require.True(t, ok)
			assert.Equal(t, tc.level, item.DiscountLevel)
			assert.Equal(t, tc.validity, item.Promotion(piggoFixtureNow).Validity)
		})
	}
	_, ok := d.toItem(piggoTorrent{}, piggoFixtureNow)
	assert.False(t, ok, "没有编号的条目不要")
}

// 文档里没有的字段（优惠、H&R、/me 的大部分统计与时间）类型对不上时当作没给：只丢掉那一项，搜索、详情、用户信息照样能用。
func TestPigGoUndocumentedFieldsWrongType(t *testing.T) {
	piggoNoPageDelay(t)
	const search = `{"code":0,"data":{"items":[
	  {"id":990011,"name":"Sample.Lenient.A.2026.1080p-Demo","small_descr":"示例 A","size":1073741824,"media":{"douban":"","imdb":"","tmdb":"","tmdb_kind":"","tmdb_season":null},
	   "seeders":1,"leechers":0,"times_completed":0,"added_at":"2026-11-08 12:00:00","page_url":"https://piggo.me/detail/990011",
	   "sp_state":"2","promotion_active":1,"promotion":"free","promotion_until":20261201,"hr_effective_hours":"72"},
	  {"id":990012,"name":"Sample.Lenient.B.2026.1080p-Demo","small_descr":"示例 B","size":2147483648,"media":{"douban":"","imdb":"","tmdb":"","tmdb_kind":"","tmdb_season":null},
	   "seeders":2,"leechers":1,"times_completed":3,"added_at":"2026-11-09 12:00:00","page_url":"https://piggo.me/detail/990012",
	   "promotion_active":true,"promotion":{"down":"0","up":"2"},"hr_effective_hours":true}
	],"page":1,"pages":1,"per_page":50,"total":2},"msg":"","time":0.01}`
	const detail = `{"code":0,"data":{"id":990013,"name":"Sample.Lenient.C.2026.1080p-Demo","small_descr":"示例 C","size":536870912,
	  "media":{"douban":"","imdb":"","tmdb":"","tmdb_kind":"","tmdb_season":null},"seeders":1,"leechers":0,"times_completed":1,
	  "added_at":"2026-11-10 12:00:00","page_url":"https://piggo.me/detail/990013",
	  "promotion_active":true,"promotion":{"down":"0.50","up":1},"promotion_until":["2026-12-01 00:00:00"],"hr_effective_hours":{"hours":72}},"msg":"","time":0.01}`
	const me = `{"code":0,"data":{"user":{"id":990099,"username":"demouser","created_at":1710504669,"last_access":false,
	  "class":{"id":2,"slug":"user","name":"乳猪","sort":2},
	  "stats":{"bonus":1234.5,"uploaded":"1.50 TB","downloaded":"512.00 GB","true_uploaded":{"bytes":1},"true_downloaded":[1],
	    "ratio":{"value":1},"seed_points":"4321","seed_points_per_hour":"3.25","seedbonus_per_hour":[],"seeding":"2","leeching":"1"}}},"msg":"","time":0.01}`
	srv, _ := piggoServer(t, map[string]piggoHandler{
		"/v1/api/torrents":        piggoJSON(t, "piggo_search_wrong_types", http.StatusOK, search),
		"/v1/api/torrents/990013": piggoJSON(t, "piggo_detail_wrong_types", http.StatusOK, detail),
		"/v1/api/me":              piggoJSON(t, "piggo_me_wrong_types", http.StatusOK, me),
		"/v1/api/me/torrents":     piggoSeedingPages(t),
	})
	d, site := newPigGoTestDriver(srv.URL)

	t.Run("Search", func(t *testing.T) {
		items, err := site.Search(context.Background(), v2.SearchQuery{Keyword: "示例"})
		require.NoError(t, err)
		require.Len(t, items, 2)
		for _, it := range items {
			assert.Equal(t, v2.DiscountNone, it.DiscountLevel, it.ID)
			assert.True(t, it.DiscountEndTime.IsZero(), it.ID)
			assert.False(t, it.HasHR, it.ID)
		}
		assert.Equal(t, "示例 B", items[1].Subtitle)
		assert.Equal(t, int64(2)<<30, items[1].SizeBytes)
	})

	t.Run("Detail", func(t *testing.T) {
		item, err := d.GetTorrentDetail(context.Background(), "990013", "", "")
		require.NoError(t, err)
		assert.Equal(t, "Sample.Lenient.C.2026.1080p-Demo", item.Title)
		assert.Equal(t, v2.DiscountNone, item.DiscountLevel, "倍率写成文本时不知道优惠，按普通种")
		assert.False(t, item.HasHR)
	})

	t.Run("UserInfo", func(t *testing.T) {
		info, err := site.GetUserInfo(context.Background())
		require.NoError(t, err)
		assert.Equal(t, "990099", info.UserID)
		assert.Equal(t, "demouser", info.Username)
		assert.Equal(t, "乳猪", info.LevelName)
		assert.Equal(t, int64(3)<<39, info.Uploaded)
		assert.Equal(t, int64(512)<<30, info.Downloaded)
		assert.InDelta(t, 3.0, info.Ratio, 1e-9, "分享率读不了时用上传除以下载")
		assert.InDelta(t, 1234.5, info.Bonus, 1e-9)
		assert.Zero(t, info.TrueUploaded)
		assert.Zero(t, info.TrueDownloaded)
		assert.Zero(t, info.SeedingBonus)
		assert.Zero(t, info.SeedingBonusPerHour)
		assert.Zero(t, info.BonusPerHour)
		assert.Zero(t, info.Leeching)
		assert.Equal(t, 3, info.Seeding, "做种数照样按做种列表")
		assert.Zero(t, info.JoinDate)
		assert.Zero(t, info.LastAccess, "最近访问不是文本时当作没给")
	})
}

func TestPigGo_Fixtures_NoSecrets(t *testing.T) {
	fixtures := map[string]string{
		"search":       piggoSearchFixture,
		"search_empty": piggoEmptySearchFixture,
		"detail_half":  piggoDetailHalfFixture,
		"detail_doc":   piggoDetailDocFixture,
		"me_doc":       piggoMeDocFixture,
		"me_extended":  piggoMeExtendedFixture,
		"seeding_p1":   piggoSeedingPage1Fixture,
		"seeding_p2":   piggoSeedingPage2Fixture,
		"notice_gate":  piggoNoticeGateFixture,
	}
	for name, data := range fixtures {
		t.Run(name, func(t *testing.T) {
			RequireNoSecrets(t, name, data)
			_ = DecodeFixtureJSON[map[string]any](t, name, data)
		})
	}
}
