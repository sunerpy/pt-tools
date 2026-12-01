package scheduler

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/sunerpy/pt-tools/models"
	v2 "github.com/sunerpy/pt-tools/site/v2"
)

// OurBits 按种子标记 H&R（#936）。这些测试用内置的 OurBits 定义（本包的测试引入了 site/v2/definitions）。

// 自动删种读库：没有 H&R 标记的 OurBits 记录不受 H&R 保护，标了的按推送时记下的做种要求保护。
func TestLoadHRInfo_OurBitsPerTorrentMark(t *testing.T) {
	cm := newTestCleanupMonitor(t)
	pushed := true
	add := func(id, hash string, hr bool, hours int) {
		require.NoError(t, cm.db.Create(&models.TorrentInfo{
			SiteName: "ourbits", TorrentID: id, TorrentHash: &hash, IsPushed: &pushed,
			HasHR: hr, HRSeedTimeH: hours, TorrentSize: 4 * gib,
		}).Error)
	}
	add("1", "hmarked", true, 50)
	add("2", "hplain", false, 0)

	m, err := loadHRInfo(cm.db)
	require.NoError(t, err)
	assert.Equal(t, hrInfo{HasHR: true, HRSeedTimeH: 50, SizeBytes: 4 * gib}, m["hmarked"])
	assert.NotContains(t, m, "hplain", "没有标记的种子不受 H&R 保护")
}

// 刷流开着「排除 H&R」：不带 H&R 图标的 OurBits 种子能入场，带图标的照旧不收。
func TestBrushMonitor_OurBitsExcludeHRByMark(t *testing.T) {
	r := newBrushRig(t)
	r.siteName = "ourbits"
	task := r.task(t, func(bt *models.BrushTask) { bt.Name = "OurBits 刷流"; bt.SiteName = "ourbits" })
	r.addItem(t, "plain", nil)
	r.addItem(t, "marked", func(i *v2.TorrentItem) { i.HasHR = true })

	res, err := r.mon.RunTask(context.Background(), task.ID)
	require.NoError(t, err)
	assert.Equal(t, 1, res.Added, res.Summary())
	require.Len(t, r.pushes, 1)
	assert.Equal(t, "plain", r.pushes[0].TorrentID)
	require.NotNil(t, r.pushes[0].Meta)
	assert.False(t, r.pushes[0].Meta.HasHR, "没有标记的种子按普通种记")
	assert.Equal(t, []BrushReject{{Reason: "有 H&R", Count: 1}}, res.Rejected)
}
