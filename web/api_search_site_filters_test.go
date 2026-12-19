package web

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/sunerpy/pt-tools/models"
	v2 "github.com/sunerpy/pt-tools/site/v2"
)

// filterRecordSite 记下每次搜索带的分类筛选与搜索次数（缓存命中时不会再搜）。
type filterRecordSite struct {
	fakeV2Site
	mu    sync.Mutex
	calls int
	seen  []v2.SearchFilters
}

func (s *filterRecordSite) Search(_ context.Context, q v2.SearchQuery) ([]v2.TorrentItem, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.calls++
	s.seen = append(s.seen, q.Filters)
	return []v2.TorrentItem{{ID: fmt.Sprint(s.calls), Title: "T", SourceSite: s.id, InfoHash: fmt.Sprintf("%s-%d", s.id, s.calls)}}, nil
}

func (s *filterRecordSite) snapshot() (int, v2.SearchFilters) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.seen) == 0 {
		return 0, nil
	}
	return s.calls, s.seen[len(s.seen)-1]
}

// 网页搜索的分类筛选：只对明确选中的站点、照分类配置校验，校验不过回 400 且不问任何站点；
// 值规整后交给站点；筛选写进缓存键。
func TestApiMultiSiteSearch_SiteFilters(t *testing.T) {
	writeWebTestSecretKey(t)
	srv := setupServer(t)
	on, off := true, false
	for _, id := range []string{"hdsky", "mteam", "hddolby"} {
		require.NoError(t, srv.store.UpsertSiteWithRSS(models.SiteGroup(id), models.SiteConfig{Enabled: &on, AuthMethod: "cookie", Cookie: "c"}))
	}
	require.NoError(t, srv.store.UpsertSiteWithRSS(models.SiteGroup("springsunday"), models.SiteConfig{Enabled: &off, AuthMethod: "cookie", Cookie: "c"}))
	hd := &filterRecordSite{fakeV2Site: fakeV2Site{id: "hdsky", name: "HDSky"}}
	mt := &filterRecordSite{fakeV2Site: fakeV2Site{id: "mteam", name: "M-Team"}}
	dolby := &filterRecordSite{fakeV2Site: fakeV2Site{id: "hddolby", name: "HDDolby"}}
	ssd := &filterRecordSite{fakeV2Site: fakeV2Site{id: "springsunday", name: "SSD"}}
	withOrchestrator(t, hd, mt, dolby, ssd)

	post := func(t *testing.T, body string) (int, string, MultiSiteSearchResponse) {
		t.Helper()
		w := httptest.NewRecorder()
		srv.apiMultiSiteSearch(w, httptest.NewRequest(http.MethodPost, "/api/v2/search/multi", bytes.NewBufferString(body)))
		var resp MultiSiteSearchResponse
		if w.Code == http.StatusOK {
			require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
		}
		return w.Code, w.Body.String(), resp
	}
	totalCalls := func() int {
		n := 0
		for _, s := range []*filterRecordSite{hd, mt, dolby, ssd} {
			c, _ := s.snapshot()
			n += c
		}
		return n
	}

	t.Run("校验不过回 400，不问任何站点", func(t *testing.T) {
		bad := map[string]struct{ body, msg string }{
			"不认识的站点":       {`{"keyword":"a1","sites":["hdsky","nosuch"],"siteParams":{"nosuch":{"cat":["1"]}}}`, "没有分类筛选"},
			"不认识的筛选项":      {`{"keyword":"a2","sites":["hdsky"],"siteParams":{"hdsky":{"foo":["1"]}}}`, "请刷新"},
			"不认识的选项":       {`{"keyword":"a3","sites":["hdsky"],"siteParams":{"hdsky":{"cat":["999"]}}}`, "请刷新"},
			"先不列的媒介 1":     {`{"keyword":"a4","sites":["hdsky"],"siteParams":{"hdsky":{"medium":["1"]}}}`, "没有"},
			"去掉的优惠 0":      {`{"keyword":"a5","sites":["hdsky"],"siteParams":{"hdsky":{"spstate":["0"]}}}`, "没有"},
			"单选项给了两个值":     {`{"keyword":"a6","sites":["hdsky"],"siteParams":{"hdsky":{"spstate":["2","3"]}}}`, "只能选一个"},
			"成人区的类别搜综合区":   {`{"keyword":"a7","sites":["mteam"],"siteParams":{"mteam":{"categories_adult":["410"]}}}`, "成人区"},
			"综合区的类别搜成人区":   {`{"keyword":"a8","sites":["mteam"],"section":"adult","siteParams":{"mteam":{"categories":["401"]}}}`, "综合区"},
			"category 一起带": {`{"keyword":"a10","sites":["hdsky"],"category":"401","siteParams":{"hdsky":{"cat":["401"]}}}`, "category"},
			"值是对象":         {`{"keyword":"a11","sites":["hdsky"],"siteParams":{"hdsky":{"cat":{"v":1}}}}`, "分类筛选的值"},
			"数组里有 null":    {`{"keyword":"a12","sites":["hdsky"],"siteParams":{"hdsky":{"cat":[null]}}}`, "分类筛选的值"},
		}
		for name, c := range bad {
			t.Run(name, func(t *testing.T) {
				code, text, _ := post(t, c.body)
				assert.Equal(t, http.StatusBadRequest, code)
				assert.Contains(t, text, c.msg)
			})
		}
		assert.Zero(t, totalCalls(), "校验不过时不发起搜索")
	})

	t.Run("值规整后交给站点", func(t *testing.T) {
		code, _, _ := post(t, `{"keyword":"b1","sites":["hdsky"],"siteParams":{"hdsky":{"cat":["402"," 401","401",""],"spstate":[2],"incldead":["1"],"medium":[]}}}`)
		require.Equal(t, http.StatusOK, code)
		_, got := hd.snapshot()
		assert.Equal(t, v2.SearchFilters{"cat": {"401", "402"}, "spstate": {"2"}, "incldead": {"1"}}, got)
	})

	t.Run("数字数组与字符串混着发也认", func(t *testing.T) {
		code, _, _ := post(t, `{"keyword":"b2","sites":["hddolby"],"siteParams":{"hddolby":{"cat":[401,"402"]}}}`)
		require.Equal(t, http.StatusOK, code)
		_, got := dolby.snapshot()
		assert.Equal(t, v2.SearchFilters{"cat": {"401", "402"}}, got)
	})

	t.Run("成人区的类别在成人区搜索时发", func(t *testing.T) {
		code, _, _ := post(t, `{"keyword":"b3","sites":["mteam"],"section":"adult","siteParams":{"mteam":{"categories_adult":["410"],"standards":["6"]}}}`)
		require.Equal(t, http.StatusOK, code)
		_, got := mt.snapshot()
		assert.Equal(t, v2.SearchFilters{"categories_adult": {"410"}, "standards": {"6"}}, got)
	})

	t.Run("没选中的站点的筛选不算", func(t *testing.T) {
		code, _, _ := post(t, `{"keyword":"c1","sites":["mteam"],"siteParams":{"hdsky":{"cat":["999"]},"mteam":{"visible":["1"]}}}`)
		require.Equal(t, http.StatusOK, code, "残留的、没选中站点的筛选既不校验也不发")
		_, got := mt.snapshot()
		assert.Equal(t, v2.SearchFilters{"visible": {"1"}}, got)

		before, _ := hd.snapshot()
		code, _, _ = post(t, `{"keyword":"c2","siteParams":{"hdsky":{"cat":["401"]}}}`)
		require.Equal(t, http.StatusOK, code)
		after, got := hd.snapshot()
		assert.Equal(t, before+1, after, "不指定站点时搜所有启用的站点")
		assert.Nil(t, got, "不指定站点时不带筛选")
	})

	// 升级前打开、没刷新的页面每项发一个字符串，搜全部时还会带上没选中站点的筛选（按钮已经不显示）：
	// 和升级前一样不生效，不悄悄筛掉结果，旧的筛选项也不回 400（#968 评审）
	t.Run("升级前的页面发的筛选不生效", func(t *testing.T) {
		for _, body := range []string{
			`{"keyword":"g1","sites":["hdsky","mteam","hddolby"],"siteParams":{"hdsky":{"spstate":"2"},"mteam":{"cat":"401","standard":"5"},"hddolby":{"medium":"1"}}}`,
			`{"keyword":"g2","sites":["hdsky"],"siteParams":{"hdsky":{"spstate":"0","cat":"401"}}}`,
		} {
			code, text, _ := post(t, body)
			require.Equal(t, http.StatusOK, code, text)
			_, got := hd.snapshot()
			assert.Nil(t, got, body)
		}
		_, got := mt.snapshot()
		assert.Nil(t, got)
		_, got = dolby.snapshot()
		assert.Nil(t, got)
	})

	t.Run("没带分类筛选时站点拿到空的", func(t *testing.T) {
		code, _, _ := post(t, `{"keyword":"d1","sites":["hdsky"]}`)
		require.Equal(t, http.StatusOK, code)
		_, got := hd.snapshot()
		assert.Nil(t, got)
	})

	t.Run("筛选写进缓存键", func(t *testing.T) {
		start, _ := hd.snapshot()
		for _, body := range []string{
			`{"keyword":"e1","sites":["hdsky"]}`,
			`{"keyword":"e1","sites":["hdsky"],"siteParams":{"hdsky":{"cat":["401"]}}}`,
			`{"keyword":"e1","sites":["hdsky"],"siteParams":{"hdsky":{"cat":[401]}}}`,
			`{"keyword":"e1","sites":["hdsky"]}`,
		} {
			code, _, _ := post(t, body)
			require.Equal(t, http.StatusOK, code)
		}
		end, _ := hd.snapshot()
		assert.Equal(t, start+2, end, "筛选过与没筛选的各搜一次，重复的走缓存")
	})

	t.Run("没启用的站点的筛选不进缓存键", func(t *testing.T) {
		start, _ := hd.snapshot()
		code, _, resp := post(t, `{"keyword":"f1","sites":["hdsky","springsunday"],"siteParams":{"hdsky":{"cat":["401"]},"springsunday":{"cat":["501"]}}}`)
		require.Equal(t, http.StatusOK, code)
		require.Len(t, resp.Errors, 1)
		assert.Equal(t, "springsunday", resp.Errors[0].Site)
		code, _, _ = post(t, `{"keyword":"f1","sites":["hdsky"],"siteParams":{"hdsky":{"cat":["401"]}}}`)
		require.Equal(t, http.StatusOK, code)
		end, _ := hd.snapshot()
		assert.Equal(t, start+1, end, "两次搜的是同一个站点、同样的筛选，第二次走缓存")
		ssdCalls, _ := ssd.snapshot()
		assert.Zero(t, ssdCalls)
	})
}

func TestSiteFilterValues_Unmarshal(t *testing.T) {
	ok := map[string]SiteFilterValues{
		`[401,"402"]`:        {Values: []string{"401", "402"}},
		`["12345678901234"]`: {Values: []string{"12345678901234"}},
		`[]`:                 {Values: []string{}},
		`null`:               {},
		// 升级前的页面每项发一个值：记成 Legacy，不用
		`"401"`: {Values: []string{"401"}, Legacy: true},
		`401`:   {Values: []string{"401"}, Legacy: true},
	}
	for in, want := range ok {
		var v SiteFilterValues
		require.NoError(t, json.Unmarshal([]byte(in), &v), in)
		assert.Equal(t, want, v, in)
	}
	for _, in := range []string{`{"a":1}`, `true`, `[true]`, `[[1]]`, `[null]`} {
		var v SiteFilterValues
		assert.Error(t, json.Unmarshal([]byte(in), &v), in)
	}
}

// 分类配置里的每个选项都真的会发到站点：只带这一项筛选的请求必须和不带时不同。
// 以前 M-Team 与 HDDolby 的配置用的是 NexusPHP 网页的 key，驱动一个都不认，这个用例会失败。
func TestSiteCategories_EveryOptionReachesDriver(t *testing.T) {
	nexus := v2.NewNexusPHPDriver(v2.NexusPHPDriverConfig{BaseURL: "https://example.com"})
	mteam := v2.NewMTorrentDriver(v2.MTorrentDriverConfig{BaseURL: "https://api.example", APIKey: "k"})
	dolby := v2.NewHDDolbyDriver(v2.HDDolbyDriverConfig{BaseURL: "https://api.example", APIKey: "k"})
	prepare := func(t *testing.T, site string, q v2.SearchQuery) string {
		t.Helper()
		switch site {
		case "hdsky", "springsunday":
			req, err := nexus.PrepareSearch(q)
			require.NoError(t, err)
			return req.Params.Encode()
		case "mteam":
			req, err := mteam.PrepareSearch(q)
			require.NoError(t, err)
			b, err := json.Marshal(req.Body)
			require.NoError(t, err)
			return string(b)
		case "hddolby":
			req, err := dolby.PrepareSearch(q)
			require.NoError(t, err)
			b, err := json.Marshal(req.Body)
			require.NoError(t, err)
			return string(b)
		}
		t.Fatalf("站点 %s 有分类配置，却不知道它用哪个驱动", site)
		return ""
	}

	all := GetAllSiteCategories()
	require.ElementsMatch(t, []string{"hdsky", "springsunday", "hddolby", "mteam"}, keysOf(all))
	for site, cfg := range all {
		for _, group := range cfg.Categories {
			for _, opt := range group.Options {
				q := v2.SearchQuery{Keyword: "k", Section: group.Section}
				without := prepare(t, site, q)
				q.Filters = v2.SearchFilters{group.Key: {fmt.Sprint(opt.Value)}}
				assert.NotEqual(t, without, prepare(t, site, q), "%s 的「%s」= %v 没有发到站点", site, group.Name, opt.Value)
			}
		}
	}
}

// 分类配置的形状：各站点有哪些筛选项、哪些单选、哪些只属于 M-Team 的某个分区，以及几处容易写错的编号。
func TestSiteCategories_Shape(t *testing.T) {
	all := GetAllSiteCategories()
	groupKeys := func(site string) []string {
		var out []string
		for _, g := range all[site].Categories {
			out = append(out, g.Key)
		}
		return out
	}
	assert.Equal(t, []string{"cat", "medium", "codec", "audiocodec", "standard", "team", "incldead", "spstate", "inclbookmarked"}, groupKeys("hdsky"))
	assert.Equal(t, []string{"cat", "source", "medium", "standard", "codec", "audiocodec", "team", "incldead", "spstate"}, groupKeys("springsunday"))
	assert.Equal(t, []string{"cat"}, groupKeys("hddolby"), "HDDolby 的接口只认类别")
	assert.Equal(t, []string{"categories", "categories_adult", "standards", "videoCodecs", "audioCodecs", "visible"}, groupKeys("mteam"))

	single := map[string]bool{"incldead": true, "spstate": true, "inclbookmarked": true, "visible": true}
	options := map[string]map[string]map[string]string{}
	for site, cfg := range all {
		options[site] = map[string]map[string]string{}
		for _, g := range cfg.Categories {
			assert.Equal(t, !single[g.Key], g.Cross, "%s 的 %s", site, g.Key)
			if site == "mteam" && (g.Key == "categories" || g.Key == "categories_adult") {
				assert.NotEmpty(t, g.Section, "M-Team 的类别分区用")
			} else {
				assert.Empty(t, g.Section, "%s 的 %s 不分区", site, g.Key)
			}
			byValue := map[string]string{}
			for _, o := range g.Options {
				v := fmt.Sprint(o.Value)
				_, dup := byValue[v]
				assert.False(t, dup, "%s 的 %s 有重复的值 %s", site, g.Key, v)
				byValue[v] = o.Name
			}
			options[site][g.Key] = byValue
		}
	}
	assert.Equal(t, "adult", sectionOf(all["mteam"], "categories_adult"))
	assert.Equal(t, "normal", sectionOf(all["mteam"], "categories"))

	for _, site := range []string{"hdsky", "springsunday"} {
		assert.NotContains(t, options[site]["spstate"], "0", "spstate 不发和发 0 一样")
		assert.Equal(t, "活种和断种", options[site]["incldead"]["0"], "incldead 不发是按站点设置，0 是活种和断种都看")
		assert.Equal(t, "按站点设置", findSiteCategory(all[site], "incldead").Placeholder, "没选时框里不能写「全部」")
	}
	assert.NotContains(t, options["hdsky"]["inclbookmarked"], "0")
	assert.NotContains(t, options["hdsky"]["medium"], "1", "编号 1 是 UHD Blu-ray 还是 Blu-ray 没核实")

	// M-Team 接口的编号与 NexusPHP 网页的不同：5 是 SD、6 是 4K、7 是 8K
	assert.Equal(t, map[string]string{"1": "1080p", "2": "1080i", "3": "720p", "5": "SD", "6": "4K", "7": "8K"}, options["mteam"]["standards"])
	assert.Equal(t, "TrueHD Atmos", options["mteam"]["audioCodecs"]["10"])
	assert.Equal(t, "DTS-HD MA", options["mteam"]["audioCodecs"]["11"])
	assert.NotContains(t, options["mteam"]["videoCodecs"], "19", "19、21 哪个是 AV1 资料对不上")
	assert.NotContains(t, options["mteam"]["videoCodecs"], "21")
	assert.Equal(t, "教育影片", options["mteam"]["categories"]["451"])
}

func keysOf(m map[string]SiteCategoriesConfig) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	return out
}

func sectionOf(cfg SiteCategoriesConfig, key string) string {
	for _, g := range cfg.Categories {
		if g.Key == key {
			return g.Section
		}
	}
	return ""
}
