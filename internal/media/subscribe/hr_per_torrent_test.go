package subscribe

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	v2 "github.com/sunerpy/pt-tools/site/v2"
	_ "github.com/sunerpy/pt-tools/site/v2/definitions"
)

// OurBits 按种子标记 H&R（#936）：订阅开着「排除 H&R」时，不带标记的 OurBits 种子照样收，带标记的不收。
func TestSiteHR_OurBitsPerTorrentMark(t *testing.T) {
	hr, def := siteHR("ourbits")
	require.NotNil(t, def, "内置的 OurBits 定义")
	assert.False(t, hr, "整站不是 H&R")

	p := Profile{ExcludeHR: true}
	plain := cand("A.2024.1080p.WEB-DL.H264-X", "", nil)
	plain.Site, plain.SiteHR = "ourbits", hr
	assert.Empty(t, p.Score(plain, 1).Reject)

	marked := cand("A.2024.1080p.WEB-DL.H264-X", "", func(it *v2.TorrentItem) { it.HasHR = true })
	marked.Site, marked.SiteHR = "ourbits", hr
	assert.Contains(t, p.Score(marked, 1).Reject, "H&R")
}
