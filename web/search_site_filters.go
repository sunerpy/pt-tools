package web

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

	v2 "github.com/sunerpy/pt-tools/site/v2"
)

// SiteFilterValues 是网页搜索里一项分类筛选选中的值。现在的页面发数组（字符串或数字，数字按原样转成字符串：
// 401 → "401"）。升级前打开、还没刷新的页面每项发一个字符串，而且没选站点（搜全部）时会把没选中站点的筛选也带上，
// 这种写法解出来记成 Legacy、不用：和升级前一样不生效，不会悄悄筛掉结果，也不会因为旧的筛选项回 400。
type SiteFilterValues struct {
	Values []string
	Legacy bool
}

var errSiteFilterValue = errors.New("分类筛选的值只能是字符串、数字或它们的数组")

// UnmarshalJSON 见 SiteFilterValues。
func (v *SiteFilterValues) UnmarshalJSON(b []byte) error {
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.UseNumber()
	var raw any
	if err := dec.Decode(&raw); err != nil {
		return err
	}
	one := func(x any) (string, bool) {
		switch y := x.(type) {
		case string:
			return y, true
		case json.Number:
			return y.String(), true
		}
		return "", false
	}
	switch x := raw.(type) {
	case nil:
		*v = SiteFilterValues{}
		return nil
	case []any:
		out := make([]string, 0, len(x))
		for _, e := range x {
			s, ok := one(e)
			if !ok {
				return errSiteFilterValue
			}
			out = append(out, s)
		}
		*v = SiteFilterValues{Values: out}
		return nil
	}
	if s, ok := one(raw); ok {
		*v = SiteFilterValues{Values: []string{s}, Legacy: true}
		return nil
	}
	return errSiteFilterValue
}

// siteSearchFilters 按站点分类配置（GetAllSiteCategories，和页面画的是同一份）校验网页搜索带的分类筛选，
// 返回规整后的每个站点的筛选：值去掉两头空白、去重、排序，空的项与空的站点不要；一项都不剩时是 nil，
// 查询和以前一样。
//
// sites 是请求里明确指定的站点：别的站点的筛选丢掉（页面只给选中的站点画筛选按钮，残留的不算错）；
// sites 为空是搜所有站点，筛选全部丢掉。
//
// 不认识的站点、筛选项、选项都回错误：NexusPHP 站点见到表单里没有的值会改成 0，还会在管理日志里记一笔
// 这个账号在改参数（上游 torrents.php）；也不能悄悄丢掉，那样搜出来的结果没筛过，用户却以为筛过了。
func siteSearchFilters(params map[string]map[string]SiteFilterValues, sites []string, category, section string) (map[string]v2.SearchFilters, error) {
	if len(params) == 0 || len(sites) == 0 {
		return nil, nil
	}
	if section == "" {
		section = v2.MTeamSectionNormal
	}
	want := make(map[string]bool, len(sites))
	for _, id := range sites {
		want[id] = true
	}
	ids := make([]string, 0, len(params))
	for id := range params {
		if want[id] {
			ids = append(ids, id)
		}
	}
	slices.Sort(ids)

	configs := GetAllSiteCategories()
	var out map[string]v2.SearchFilters
	for _, id := range ids {
		cfg, known := configs[id]
		keys := make([]string, 0, len(params[id]))
		for k := range params[id] {
			keys = append(keys, k)
		}
		slices.Sort(keys)
		var groups v2.SearchFilters
		for _, key := range keys {
			if params[id][key].Legacy {
				continue // 升级前的页面发的，见 SiteFilterValues
			}
			vals := normalizeFilterValues(params[id][key].Values)
			if len(vals) == 0 {
				continue
			}
			if !known {
				return nil, fmt.Errorf("站点 %s 没有分类筛选，页面可能是旧的，请刷新后重试", id)
			}
			group := findSiteCategory(cfg, key)
			if group == nil {
				return nil, fmt.Errorf("%s 没有「%s」这项分类筛选，页面可能是旧的，请刷新后重试", cfg.SiteName, key)
			}
			if group.Section != "" && group.Section != section {
				return nil, fmt.Errorf("%s 的「%s」只能在%s搜索时用", cfg.SiteName, group.Name, mteamSectionName(group.Section))
			}
			for _, v := range vals {
				if !siteCategoryHasOption(group, v) {
					return nil, fmt.Errorf("%s 的「%s」没有 %q 这个选项，页面可能是旧的，请刷新后重试", cfg.SiteName, group.Name, v)
				}
			}
			if !group.Cross && len(vals) > 1 {
				return nil, fmt.Errorf("%s 的「%s」只能选一个", cfg.SiteName, group.Name)
			}
			if groups == nil {
				groups = v2.SearchFilters{}
			}
			groups[key] = vals
		}
		if len(groups) > 0 {
			if out == nil {
				out = map[string]v2.SearchFilters{}
			}
			out[id] = groups
		}
	}
	// category 在 NexusPHP 上是单值的 cat=，在 M-Team 上是 categories，会和分类筛选抢同一个参数
	if len(out) > 0 && category != "" {
		return nil, errors.New("category 不能和分类筛选一起用")
	}
	return out, nil
}

// keepSiteFilters 只留要搜的站点的筛选（指定了却没启用的站点不搜，它的筛选也不进缓存键）；一个不剩时是 nil。
func keepSiteFilters(filters map[string]v2.SearchFilters, sites []string) map[string]v2.SearchFilters {
	if len(filters) == 0 {
		return nil
	}
	var out map[string]v2.SearchFilters
	for _, id := range sites {
		if f, ok := filters[id]; ok {
			if out == nil {
				out = map[string]v2.SearchFilters{}
			}
			out[id] = f
		}
	}
	return out
}

// normalizeFilterValues 去掉两头空白与空串、去重、排序：同样的筛选不管怎么发都是同一个缓存键。
func normalizeFilterValues(vals []string) []string {
	out := make([]string, 0, len(vals))
	for _, v := range vals {
		if v = strings.TrimSpace(v); v != "" {
			out = append(out, v)
		}
	}
	slices.Sort(out)
	return slices.Compact(out)
}

func findSiteCategory(cfg SiteCategoriesConfig, key string) *SiteCategory {
	for i := range cfg.Categories {
		if cfg.Categories[i].Key == key {
			return &cfg.Categories[i]
		}
	}
	return nil
}

func siteCategoryHasOption(group *SiteCategory, value string) bool {
	for _, opt := range group.Options {
		if fmt.Sprint(opt.Value) == value {
			return true
		}
	}
	return false
}

func mteamSectionName(section string) string {
	if section == v2.MTeamSectionAdult {
		return "成人区"
	}
	return "综合区"
}
