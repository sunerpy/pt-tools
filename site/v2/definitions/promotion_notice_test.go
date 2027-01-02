package definitions

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/PuerkitoBio/goquery"
	"github.com/stretchr/testify/require"

	v2 "github.com/sunerpy/pt-tools/site/v2"
)

const noticeFreeIcon = `<img class="pro_free" alt="Free" title="免费">`
const noticeOfficial = `<span class="tags tgf" title="官方资源">官组</span>`

func parseNoticeRow(t *testing.T, def *v2.SiteDefinition, notice, markup string) v2.TorrentItem {
	t.Helper()
	page := `<table><tr><td id="outer">` + notice + `<table class="torrents"><tr><td><table class="torrentname"><tr><td class="embedded"><a href="details.php?id=1">Sample</a>` + markup + `</td></tr></table></td></tr></table></td></tr></table>`
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(page))
	require.NoError(t, err)
	d := v2.NewNexusPHPDriver(v2.NexusPHPDriverConfig{BaseURL: def.URLs[0], Selectors: def.Selectors})
	d.SetSiteDefinition(def)
	items, err := d.ParseSearch(v2.NexusPHPResponse{Document: doc, StatusCode: 200})
	require.NoError(t, err)
	require.Len(t, items, 1)
	return items[0]
}

func TestPromotionNotice(t *testing.T) {
	now := time.Now().In(v2.CSTLocation).Truncate(time.Second)
	start, end := now.Add(-time.Hour), now.Add(time.Hour)
	a, z := start.Format(time.DateTime), end.Format(time.DateTime)
	our := fmt.Sprintf(`<table><tr><td><b><a><span><center>全局优惠生效中</center><br>优惠类型： 免费<br>开始时间： %s<br>结束时间： %s</span></a></b></td></tr></table>`, a, z)
	aud := fmt.Sprintf(`<div><b>全局优惠生效：官组FREE</b><br>优惠开始：%s (GMT+08:00)<br>优惠截止：%s (GMT+08:00)</div>`, a, z)
	hd := `<img class="pro_free" alt="Free" onmouseover="domTT_activate(this, event, 'content', '优惠剩余时间：&lt;b&gt;&lt;span title=&quot;` + z + `&quot;&gt;1时&lt;/span&gt;&lt;/b&gt;')"><span>[优惠剩余时间：<b><span title="` + z + `">1时</span></b>]</span>`
	for _, tc := range []struct {
		name        string
		def         *v2.SiteDefinition
		notice, row string
		level       v2.DiscountLevel
		want        time.Time
	}{
		{"OurBits", OurBitsDefinition, our, noticeFreeIcon, v2.DiscountFree, end},
		{"Audiences", AudiencesDefinition, aud, noticeOfficial + noticeFreeIcon, v2.DiscountFree, end},
		{"half", AudiencesDefinition, aud, `<img class="pro_50pctdown" alt="50%">`, v2.DiscountPercent50, time.Time{}},
		{"HDSky", HDSkyDefinition, "", hd, v2.DiscountFree, end},
		{"CHDBits", PTCHDBitsDefinition, "", noticeFreeIcon, v2.DiscountFree, time.Time{}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			item := parseNoticeRow(t, tc.def, tc.notice, tc.row)
			require.Equal(t, tc.level, item.DiscountLevel)
			if tc.def == HDSkyDefinition {
				require.True(t, item.DiscountEndTime.Equal(tc.want))
			} else {
				require.True(t, item.DiscountEndTime.IsZero())
				if tc.want.IsZero() {
					require.Zero(t, item.CampaignEndAt)
				} else {
					require.Equal(t, tc.want.Unix(), item.CampaignEndAt)
				}
				if item.IsFree() {
					snapshot := item.Promotion(now)
					require.Equal(t, v2.FreeUnknown, snapshot.Validity)
					require.Nil(t, snapshot.EndsAt)
				}
			}
		})
	}
	for _, tc := range []struct {
		name        string
		def         *v2.SiteDefinition
		notice, row string
	}{
		{"duplicate", OurBitsDefinition, our + our, noticeFreeIcon},
		{"future", OurBitsDefinition, strings.Replace(our, a, z, 1), noticeFreeIcon},
		{"expired", OurBitsDefinition, strings.Replace(our, z, a, 1), noticeFreeIcon},
		{"malformed", OurBitsDefinition, strings.Replace(our, z, "?", 1), noticeFreeIcon},
		{"wrong offer", OurBitsDefinition, strings.Replace(our, "免费", "半价", 1), noticeFreeIcon},
		{"wrong zone", AudiencesDefinition, strings.Replace(aud, "+08", "+09", 1), noticeOfficial + noticeFreeIcon},
		{"non official", AudiencesDefinition, aud, noticeFreeIcon},
		{"negative badge", AudiencesDefinition, aud, strings.Replace(noticeOfficial, "官方", "非官方", 1) + noticeFreeIcon},
		{"ambiguous", AudiencesDefinition, aud, noticeOfficial + noticeFreeIcon + `<img class="pro_50pctdown">`},
		{"multiple classes", AudiencesDefinition, aud, noticeOfficial + `<img class="pro_free pro_50pctdown">`},
		{"custom beside free", AudiencesDefinition, aud, noticeOfficial + noticeFreeIcon + `<img class="pro_custom">`},
		{"unknown beside free", OurBitsDefinition, our, noticeFreeIcon + `<img class="pro_other">`},
		{"wrong site", PTCHDBitsDefinition, our, noticeFreeIcon},
		{"no badge", OurBitsDefinition, our, ""},
		{"bad row time", OurBitsDefinition, our, noticeFreeIcon + `<b><span title="?">?</span></b>`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			item := parseNoticeRow(t, tc.def, tc.notice, tc.row)
			require.Zero(t, item.CampaignEndAt)
		})
	}
	t.Run("individual time wins", func(t *testing.T) {
		item := parseNoticeRow(t, OurBitsDefinition, our, noticeFreeIcon+`<b><span title="`+a+`">time</span></b>`)
		require.True(t, item.DiscountEndTime.Equal(start))
		require.Zero(t, item.CampaignEndAt)
	})
}
