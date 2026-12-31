package definitions

import (
	"math"
	"strconv"
	"testing"

	"github.com/stretchr/testify/assert"

	v2 "github.com/sunerpy/pt-tools/site/v2"
)

// 分享率不到 1 时，上游 NexusPHP 把数值包在带颜色的 <font> 里（include/functions.php 的 get_ratio、
// public/userdetails.php 的「传输」格，颜色来自 get_ratio_color）。分享率正则不能停在颜色值上：
// 以前 25 个站点的 [^\d∞]* 会把 0.750 取成 880000 / 990000 这类数。
// 每个 NexusPHP 站的 ratio 选择器要么取到 0.75，要么取不到（取不到时按上传量 / 下载量计算）；
// 按上游写法改过的站（fixedRatioSites）必须取到 0.75，不能靠「取不到」通过。
func TestAllSites_RatioIgnoresFontColor(t *testing.T) {
	fixedRatioSites := map[string]bool{
		"52pt": true, "byrpt": true, "carpt": true, "cyanbug": true, "dubhe": true, "duckboobee": true,
		"gtkpw": true, "hdfans": true, "hdhome": true, "hdtime": true, "hdvideo": true, "hxpt": true,
		"lajidui": true, "lemonhd": true, "longpt": true, "nicept": true, "ourbits": true, "ptcafe": true,
		"ptlover": true, "ptskit": true, "raingfh": true, "tmpt": true, "ubits": true, "xingyunge": true,
		"zmpt": true, "gamegamept": true, "crabpt": true,
		"kufei": true, "xingtan": true, "hdkylin": true, "oshenpt": true, "kelu": true,
		"hdwing": true, "sjtu": true, "ptsbao": true, "hdupt": true,
	}
	seen := 0
	colors := []string{"#ff0000", "#ee0000", "#dd0000", "#cc0000", "#bb0000", "#aa0000", "#990000", "#880000", "#770000", "#660000"}
	// 标签与数值之间的空白轮流用普通空格、&nbsp;（解析后是 U+00A0）、全角空格、&ensp;。
	// 「传输」格里的实际分享率故意写成 0.760：分享率后面的空白跳不过去时，正则会接着匹配「实际分享率」，不能让它碰巧取到同一个数
	seps := []string{" ", "&nbsp;", "　", "&ensp;"}
	for i, color := range colors {
		sep := seps[i%len(seps)]
		ratio := `<font color="` + color + `">0.750</font>`
		page := `<html><body><table id="info_block"><tr><td><span class="medium">` +
			`<font class="color_ratio">分享率:</font>` + sep + ratio + ` <font class='color_uploaded'>上传量:</font> 750.00 GB ` +
			`<font class='color_downloaded'>下载量:</font> 1.00 TB</span></td></tr></table>` +
			`<table><tr><td class="rowhead nowrap">传输</td><td class="rowfollow"><table>` +
			`<tr><td class="embedded"><strong>分享率</strong>:` + sep + ratio + `（<strong>实际分享率</strong>：0.760）</td></tr>` +
			`<tr><td class="embedded"><strong>上传量</strong>:  750.00 GB</td><td class="embedded"><strong>下载量</strong>:  1.00 TB</td></tr>` +
			`</table></td></tr><tr><td class="rowhead">分享率</td><td class="rowfollow">` + ratio + `</td></tr></table></body></html>`
		doc := FixtureDoc(t, "ratio_font_color", page)
		for _, def := range v2.GetDefinitionRegistry().GetAll() {
			if def.Schema != v2.SchemaNexusPHP || def.UserInfo == nil {
				continue
			}
			sel, ok := def.UserInfo.Selectors["ratio"]
			if !ok {
				continue
			}
			got := newTestNexusPHPDriver(def).ExtractFieldValuePublic(doc, sel)
			fixed := fixedRatioSites[def.ID]
			if fixed {
				seen++
			} else if got == "" || got == "0" {
				continue
			}
			v, err := strconv.ParseFloat(got, 64)
			if !assert.NoError(t, err, "%s color=%s sep=%q ratio=%q", def.ID, color, sep, got) {
				continue
			}
			if fixed {
				assert.InDelta(t, 0.75, v, 1e-9, "%s color=%s sep=%q ratio=%q", def.ID, color, sep, got)
				continue
			}
			// 名单外的站用 [：:\s]*(?:<font[^>]*>)? 这类写法：遇到 &nbsp;、全角空格会接着匹配「实际分享率」（0.76），
			// 这是它们已有的局限（上游页面用的是普通空格）；这里只管它们不能取到颜色值
			assert.True(t, math.Abs(v-0.75) < 1e-9 || math.Abs(v-0.76) < 1e-9,
				"%s color=%s sep=%q ratio=%q", def.ID, color, sep, got)
		}
	}
	// 名单里的站都还注册着：改名或删站时这里会提醒同步名单
	assert.Equal(t, len(fixedRatioSites)*len(colors), seen)
}
