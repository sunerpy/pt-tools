package v2

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// 网页搜索的分类筛选（SearchQuery.Filters）按各站点自己的写法发出去；没选筛选时请求和以前一字不差。

func TestNexusPHPPrepareSearch_Filters(t *testing.T) {
	plain := NewNexusPHPDriver(NexusPHPDriverConfig{BaseURL: "https://example.com"})
	withDef := NewNexusPHPDriver(NexusPHPDriverConfig{BaseURL: "https://brush.example"})
	withDef.SetSiteDefinition(brushListDef())

	cases := []struct {
		name  string
		d     *NexusPHPDriver
		query SearchQuery
		want  string
	}{
		{
			// 多选组发成「组名+值=1」，组内是或、组间是且；单值的 cat=401,402 站点不认
			name:  "多选组与单选项",
			d:     plain,
			query: SearchQuery{Keyword: "k", Filters: SearchFilters{"cat": {"401", "402"}, "medium": {"14"}, "incldead": {"0"}, "spstate": {"2"}}},
			want:  "cat401=1&cat402=1&incldead=0&medium14=1&search=k&spstate=2",
		},
		{
			name:  "其余多选组",
			d:     plain,
			query: SearchQuery{Keyword: "k", Filters: SearchFilters{"source": {"1"}, "codec": {"13"}, "audiocodec": {"7"}, "standard": {"5"}, "team": {"6"}, "processing": {"2"}}},
			want:  "audiocodec7=1&codec13=1&processing2=1&search=k&source1=1&standard5=1&team6=1",
		},
		{
			name:  "收藏",
			d:     plain,
			query: SearchQuery{Keyword: "k", Filters: SearchFilters{"inclbookmarked": {"1"}}},
			want:  "inclbookmarked=1&search=k",
		},
		{
			// 有了多选框就不能再带单值的 cat=：站点见到单值整排多选框都不看
			name:  "有多选筛选时不带 Category",
			d:     plain,
			query: SearchQuery{Keyword: "k", Category: "401", Filters: SearchFilters{"medium": {"14"}}},
			want:  "medium14=1&search=k",
		},
		{
			name:  "只有单选项时 Category 照旧",
			d:     plain,
			query: SearchQuery{Keyword: "k", Category: "401", Filters: SearchFilters{"spstate": {"2"}}},
			want:  "cat=401&search=k&spstate=2",
		},
		{
			// 「仅免费」另外在本地筛，选了别的优惠时两者是且
			name:  "选的优惠优先于仅免费",
			d:     plain,
			query: SearchQuery{Keyword: "k", FreeOnly: true, Filters: SearchFilters{"spstate": {"5"}}},
			want:  "search=k&spstate=5",
		},
		{
			name:  "刷流的优惠类型优先于筛选",
			d:     withDef,
			query: SearchQuery{BrushDiscount: DiscountFree, Filters: SearchFilters{"spstate": {"5"}}},
			want:  "spstate=2",
		},
		{
			// 驱动自己的保险：不认识的 key、不是数字的值、单选项给了几个值都不发
			name:  "不认识的与不合法的不发",
			d:     plain,
			query: SearchQuery{Keyword: "k", Filters: SearchFilters{"foo": {"1"}, "cat": {"40a", ""}, "spstate": {"2", "3"}, "incldead": {"1234567890"}}},
			want:  "search=k",
		},
		{
			name:  "没有筛选和以前一样",
			d:     plain,
			query: SearchQuery{Keyword: "k", Category: "401", FreeOnly: true, Page: 2},
			want:  "cat=401&page=1&search=k&spstate=2",
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			before := cloneFilters(c.query.Filters)
			req, err := c.d.PrepareSearch(c.query)
			require.NoError(t, err)
			assert.Equal(t, c.want, req.Params.Encode())
			assert.Equal(t, before, c.query.Filters, "驱动不能改调用方的筛选（几个站点共用一份）")
		})
	}
}

func TestMTorrentPrepareSearch_Filters(t *testing.T) {
	d := NewMTorrentDriver(MTorrentDriverConfig{BaseURL: "https://api.example", APIKey: "k"})
	body := func(t *testing.T, q SearchQuery) string {
		t.Helper()
		before := cloneFilters(q.Filters)
		req, err := d.PrepareSearch(q)
		require.NoError(t, err)
		b, err := json.Marshal(req.Body)
		require.NoError(t, err)
		assert.Equal(t, before, q.Filters, "驱动不能改调用方的筛选")
		return string(b)
	}

	assert.Equal(t, `{"mode":"normal","keyword":"k","pageNumber":1,"pageSize":100}`,
		body(t, SearchQuery{Keyword: "k"}), "没选筛选时请求和以前一字不差")
	assert.Equal(t, `{"mode":"normal","categories":["401","419"],"keyword":"k","pageNumber":1,"pageSize":100,"standards":["6"],"videoCodecs":["16"],"audioCodecs":["11"],"visible":1}`,
		body(t, SearchQuery{Keyword: "k", Filters: SearchFilters{
			"categories": {"401", "419"}, "standards": {"6"}, "videoCodecs": {"16"}, "audioCodecs": {"11"}, "visible": {"1"},
		}}))
	assert.Equal(t, `{"mode":"adult","categories":["410"],"keyword":"k","pageNumber":1,"pageSize":100}`,
		body(t, SearchQuery{Keyword: "k", Section: MTeamSectionAdult, Filters: SearchFilters{"categories_adult": {"410"}, "categories": {"401"}}}),
		"成人区只发成人区的类别，也发成 categories")
	assert.Equal(t, `{"mode":"normal","keyword":"k","pageNumber":1,"pageSize":100}`,
		body(t, SearchQuery{Keyword: "k", Filters: SearchFilters{"categories_adult": {"410"}}}),
		"综合区不发成人区的类别")
	assert.Equal(t, `{"mode":"normal","categories":["419"],"keyword":"k","pageNumber":1,"pageSize":100}`,
		body(t, SearchQuery{Keyword: "k", Category: "401", Filters: SearchFilters{"categories": {"419"}}}),
		"筛选的类别优先于 Category")
	assert.Equal(t, `{"mode":"normal","categories":["401"],"keyword":"k","pageNumber":1,"pageSize":100}`,
		body(t, SearchQuery{Keyword: "k", Category: "401"}), "只有 Category 时照旧")
	assert.Equal(t, `{"mode":"normal","keyword":"k","pageNumber":1,"pageSize":100,"visible":2}`,
		body(t, SearchQuery{Keyword: "k", FreeOnly: true, Filters: SearchFilters{"visible": {"2"}}}),
		"仅免费不发 discount")
	assert.Equal(t, `{"mode":"normal","keyword":"k","pageNumber":1,"pageSize":100}`,
		body(t, SearchQuery{Keyword: "k", Filters: SearchFilters{"visible": {"3"}, "standards": {"x"}, "discount": {"FREE"}}}),
		"visible 只认 1、2，不是数字的值与不认识的 key 不发")
}

func TestHDDolbyPrepareSearch_Filters(t *testing.T) {
	d := NewHDDolbyDriver(HDDolbyDriverConfig{BaseURL: "https://api.example", APIKey: "k"})
	body := func(t *testing.T, q SearchQuery) string {
		t.Helper()
		req, err := d.PrepareSearch(q)
		require.NoError(t, err)
		b, err := json.Marshal(req.Body)
		require.NoError(t, err)
		return string(b)
	}

	assert.Equal(t, `{"keyword":"k","page_number":0,"page_size":100,"visible":1}`,
		body(t, SearchQuery{Keyword: "k"}), "没选筛选时请求和以前一字不差")
	assert.Equal(t, `{"keyword":"k","page_number":0,"page_size":100,"categories":[401,402],"visible":1}`,
		body(t, SearchQuery{Keyword: "k", Filters: SearchFilters{"cat": {"401", "402"}}}))
	assert.Equal(t, `{"keyword":"k","page_number":0,"page_size":100,"visible":1}`,
		body(t, SearchQuery{Keyword: "k", Category: "401"}), "Category 仍然不看")
	assert.Equal(t, `{"keyword":"k","page_number":0,"page_size":100,"visible":1}`,
		body(t, SearchQuery{Keyword: "k", Filters: SearchFilters{"cat": {"x"}, "medium": {"1"}}}),
		"不是数字的类别、接口不认的筛选不发")
}

func cloneFilters(f SearchFilters) SearchFilters {
	if f == nil {
		return nil
	}
	out := make(SearchFilters, len(f))
	for k, v := range f {
		out[k] = append([]string(nil), v...)
	}
	return out
}
