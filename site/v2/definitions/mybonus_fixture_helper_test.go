package definitions

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"

	v2 "github.com/sunerpy/pt-tools/site/v2"
)

// nexusphpBonusPage 按 NexusPHP 魔力值页（mybonus.php）造一页，只留说明时魔的一段，放在 td#outer 里：
// 先是「你当前每小时能获取……个魔力值」那句（只算基本奖励的基础魔力），再是「每小时获得的合计魔力值」表格，
// 最后一列「合计」是 rowspan 跨过各奖励行的一格，也就是每小时实际得到的魔力。
// rows 是各奖励行的单元格（不含合计格），合计格接在第一行后面。cht 为 true 时按繁体语言包
// （NexusPHP lang/cht/lang_mybonus.php 的 text_you_are_currently_getting「你當前每小時能獲取」、total「合計」）写。
// 数值都是虚构的。
func nexusphpBonusPage(cht bool, base, total string, rows ...string) string {
	sentence, summary, header := "你当前每小时能获取", "每小时获得的合计魔力值", []string{"奖励类型", "数量", "体积", "A 值", "基础魔力", "系数", "获得魔力", "合计"}
	if cht {
		sentence, summary, header = "你當前每小時能獲取", "每小時獲得的合計魔力值", []string{"獎勵類型", "數量", "體積", "A 值", "基礎魔力", "系數", "獲得魔力", "合計"}
	}
	var b strings.Builder
	b.WriteString(`<html><body><table class="mainouter" width="100%"><tr><td id="outer" align="center" class="outer">`)
	b.WriteString(`<table width="100%"><tr><td class="text" align="left"><ul><li>0.5个魔力值 * <i>你的做种数</i></li></ul>`)
	b.WriteString(`<div align="center">` + sentence + base + `个魔力值 (A = 123.4)</div>`)
	b.WriteString(`<h1>` + summary + `</h1><table cellpadding="5" style="width: 50%"><tr>`)
	for _, h := range header {
		b.WriteString(`<td class="colhead">` + h + `</td>`)
	}
	b.WriteString(`</tr>`)
	for i, row := range rows {
		b.WriteString(`<tr>` + row)
		if i == 0 {
			b.WriteString(`<td rowspan="` + strconv.Itoa(len(rows)) + `">` + total + `</td>`)
		}
		b.WriteString(`</tr>`)
	}
	b.WriteString(`</table><h1>其他获取方式</h1><ul><li>发布新种子 = 10个魔力值</li></ul></td></tr></table></td></tr></table></body></html>`)
	return b.String()
}

// userInfoFromPages 用 httptest 按路径回放页面，走真实的 GetUserInfo，返回结果、各路径收到的查询串与错误。
// 没给的路径回 404（站点没有那一页）。
func userInfoFromPages(t *testing.T, def *v2.SiteDefinition, pages map[string]string) (v2.UserInfo, map[string][]string, error) {
	t.Helper()
	var mu sync.Mutex
	queries := map[string][]string{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, ok := pages[r.URL.Path]
		if !ok {
			http.NotFound(w, r)
			return
		}
		mu.Lock()
		queries[r.URL.Path] = append(queries[r.URL.Path], r.URL.RawQuery)
		mu.Unlock()
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(srv.Close)

	for name, page := range pages {
		RequireNoSecrets(t, name, page)
	}
	d := v2.NewNexusPHPDriver(v2.NexusPHPDriverConfig{BaseURL: srv.URL, Cookie: "test_cookie=1"})
	d.SetSiteDefinition(def)
	info, err := d.GetUserInfo(context.Background())
	mu.Lock()
	defer mu.Unlock()
	got := make(map[string][]string, len(queries))
	for k, v := range queries {
		got[k] = append([]string(nil), v...)
	}
	return info, got, err
}
