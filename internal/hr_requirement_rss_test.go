package internal

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/sunerpy/pt-tools/models"
	v2 "github.com/sunerpy/pt-tools/site/v2"
)

// #727：站点定义里没有 H&R 做种时长时，RSS 记录按站点设置里填的「H&R 做种要求」记（自动删种按它保护）。
func TestRSS_HRSeedTimeFromSiteSetting(t *testing.T) {
	r := newRSSRig(t)
	feed := newFeedServer(t, "r1")
	rss := r.addRSS(feed, models.RSSConfig{Name: "free", Tag: "movie", IntervalMinutes: 10})[0]
	require.NoError(t, r.db.DB.Table("site_settings").Where("name = ?", "springsunday").Update("hr_seed_time_h", 48).Error)
	item := freeUntil(48 * time.Hour)
	item.HasHR = true
	r.site.set("r1", item)
	r.round(rss)

	ti := r.record("r1")
	assert.True(t, ti.HasHR)
	assert.Equal(t, 48, ti.HRSeedTimeH)
}

func TestRSSLaterHRMark(t *testing.T) {
	r := newRSSRig(t)
	feed := newFeedServer(t, "hr-staged", "hr-pushed")
	rss := r.addRSS(feed, models.RSSConfig{Name: "free", Tag: "movie", IntervalMinutes: 10})[0]
	require.NoError(t, r.db.DB.Table("site_settings").Where("name = ?", "springsunday").Update("hr_seed_time_h", 48).Error)
	r.site.set("hr-staged", v2.TorrentItem{DiscountLevel: v2.DiscountNone})
	r.site.set("hr-pushed", freeUntil(48*time.Hour))
	r.round(rss)
	require.False(t, r.record("hr-staged").HasHR)
	require.True(t, pushedOf(r.record("hr-pushed")))
	marked := freeUntil(48 * time.Hour)
	marked.HasHR = true
	for _, id := range []string{"hr-staged", "hr-pushed"} {
		r.site.set(id, marked)
	}
	r.round(rss)
	for _, id := range []string{"hr-staged", "hr-pushed"} {
		got := r.record(id)
		assert.True(t, got.HasHR, id)
		assert.Equal(t, models.NewHRSource(false, true), got.HRSource, id)
		assert.Equal(t, 48, got.HRSeedTimeH)
		r.site.set(id, freeUntil(48*time.Hour))
	}
	r.round(rss)
	assert.True(t, r.record("hr-pushed").HasHR)
}
