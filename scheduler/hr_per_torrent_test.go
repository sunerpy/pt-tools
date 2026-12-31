package scheduler

import (
	"context"
	"testing"
	"time"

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

func TestBrushHRMarkOnly(t *testing.T) {
	for _, tc := range []struct {
		name          string
		only, exclude bool
		added         int
	}{
		{"siteDefault", false, true, 0}, {"markedOnly", true, true, 1}, {"both", true, false, 2}, {"all", false, false, 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := newBrushRig(t)
			r.siteName = "btschool"
			require.NoError(t, r.db.DB.Model(&models.SiteSetting{}).Create(map[string]any{"name": r.siteName, "auth_method": "cookie", "hr_mark_only": tc.only, "hr_seed_time_h": 72}).Error)
			task := r.task(t, func(b *models.BrushTask) { b.SiteName = r.siteName; b.ExcludeHR = tc.exclude })
			r.addItem(t, "1", nil)
			r.addItem(t, "2", func(i *v2.TorrentItem) { i.HasHR = true })
			result, err := r.mon.RunTask(t.Context(), task.ID)
			require.NoError(t, err)
			require.Equal(t, tc.added, result.Added, result.Summary())
			var rows []struct {
				TorrentID   string
				HRSite      bool
				HRMarked    *bool
				HasHR       bool
				HRSeedTimeH int
			}
			require.NoError(t, r.db.DB.Model(&models.BrushTorrent{}).Find(&rows).Error)
			require.Len(t, rows, tc.added)
			for _, row := range rows {
				require.True(t, row.HRSite)
				require.NotNil(t, row.HRMarked)
				require.Equal(t, row.TorrentID == "2", *row.HRMarked)
				require.Equal(t, !tc.only || *row.HRMarked, row.HasHR)
				if row.HasHR {
					require.Positive(t, row.HRSeedTimeH)
				}
			}
		})
	}
}

func TestHRSourcePreservedAfterArchive(t *testing.T) {
	r := newBrushRig(t)
	db := r.db.DB
	yes := true
	for _, row := range []struct {
		hash               string
		source             models.HRSource
		effective, unknown bool
	}{
		{"legacy", models.HRSource{}, false, false},
		{"plain", models.NewHRSource(true, false), false, false},
		{"site", models.NewHRSource(true, false), true, false},
		{"marked", models.NewHRSource(true, true), true, false},
		{"uncertain", models.NewHRSource(true, false), false, true},
	} {
		require.NoError(t, db.Create(&models.TorrentInfo{
			SiteName: "btschool", TorrentID: row.hash, TorrentHash: &row.hash, IsPushed: &yes,
			HRSource: row.source, HasHR: row.effective, HRUnverified: row.unknown, IsCompleted: true, CreatedAt: time.Now().AddDate(0, 0, -90),
		}).Error)
	}
	check := func() {
		m, err := loadHRInfo(db)
		require.NoError(t, err)
		require.NotContains(t, m, "plain")
		for _, h := range []string{"legacy", "site", "marked", "uncertain"} {
			require.True(t, m[h].HasHR, h)
		}
		require.True(t, m["uncertain"].Unverified)
	}
	check()
	monitor := newTestFreeEndMonitor(t, db, nil)
	defer monitor.Stop()
	monitor.archiveOldTorrents()
	var archived []models.TorrentInfoArchive
	require.NoError(t, db.Find(&archived).Error)
	require.Len(t, archived, 5)
	check()
}

// 下载器补齐实际体积后，按体积计算的要求不能停留在原先较低的档位；已经记下的更长时长也不能缩短。
func TestHRRecheckSizeTier(t *testing.T) {
	cm := newTestCleanupMonitor(t)
	for _, tc := range []struct {
		hash           string
		recorded, want int
	}{
		{"lower", 24, 72}, {"stricter", 96, 96},
	} {
		require.NoError(t, cm.db.Create(&models.TorrentInfo{
			SiteName: "tjupt", TorrentID: tc.hash, TorrentHash: &tc.hash,
			HRSource: models.NewHRSource(true, false), HasHR: true, HRSeedTimeH: tc.recorded, TorrentSize: 25 * gib,
		}).Error)
		m, err := loadHRInfo(cm.db)
		require.NoError(t, err)
		require.Equal(t, tc.want, m[tc.hash].HRSeedTimeH)
		require.Equal(t, GuardHR, hrGuard(seedingTorrent(tc.hash, tc.hash, "tier", 25, 1), m).Rule)
		require.Empty(t, hrGuard(seedingTorrent(tc.hash, tc.hash, "tier", tc.want, 1), m).Rule)
	}
}
