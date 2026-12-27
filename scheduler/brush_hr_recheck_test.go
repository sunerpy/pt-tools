package scheduler

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/sunerpy/pt-tools/models"
)

// #936：入场时列表没有标记，同一轮决定按分享率删除以后，网页重复推送又补上了标记。
// 删除锁内要读到补强后的种子记录。做满以后，原来的删除规则仍然生效。
func TestBrushRechecksHRBeforeRemoving(t *testing.T) {
	r, task := brushDoneRig(t)
	hash := "DoNe"
	info := models.TorrentInfo{
		SiteName: task.SiteName, TorrentID: "done", TorrentHash: &hash, HRSource: models.NewHRSource(false, false),
	}
	require.NoError(t, r.db.DB.Create(&info).Error)
	r.mon.beforeRemoveLock = func(models.BrushTorrent) {
		require.NoError(t, r.db.DB.Model(&info).Updates(map[string]any{
			"hr_marked": true, "has_hr": true, "hr_seed_time_h": 72,
		}).Error)
	}
	res, err := r.mon.RunTask(t.Context(), task.ID)
	require.NoError(t, err)
	require.Empty(t, res.Errors)
	require.Zero(t, res.Removed)
	require.Empty(t, r.dl.removedSingle)
	steps := stepTexts(onlyRun(t, r, task.ID), brushStepSkip)
	require.Len(t, steps, 1)
	require.Contains(t, steps[0], "H&R")
	require.Contains(t, steps[0], "72")

	r.mon.beforeRemoveLock = nil
	r.clock.Advance(10 * time.Minute)
	r.dl.torrents[0].SeedingTime = 72 * 3600
	res, err = r.mon.RunTask(t.Context(), task.ID)
	require.NoError(t, err)
	require.Equal(t, 1, res.Removed)
	require.Equal(t, []string{"id-done"}, r.dl.removedSingle)
}

func TestBrushRechecksArchivedHRBeforeSmartReplace(t *testing.T) {
	r := newBrushRig(t)
	task := r.smartTask(t, nil)
	slow := r.seeding(t, task, "slow", 30, 20<<20, nil)
	r.seeding(t, task, "fast", 30, 2<<30, nil)
	r.addItem(t, "1", nil)
	// 活动记录的 24 小时已做满，但归档还有一条同哈希的要求待核实。
	require.NoError(t, r.db.DB.Create(&models.TorrentInfo{
		SiteName: task.SiteName, TorrentID: slow.TorrentID, TorrentHash: &slow.InfoHash, HasHR: true, HRSeedTimeH: 24,
	}).Error)
	r.mon.beforeRemoveLock = func(bt models.BrushTorrent) {
		require.Equal(t, slow.ID, bt.ID)
		hash := "SLOW"
		require.NoError(t, r.db.DB.Create(&models.TorrentInfoArchive{
			SiteName: "ourbits", TorrentHash: &hash, HRUnverified: true,
		}).Error)
	}

	res, err := r.mon.RunTask(t.Context(), task.ID)
	require.NoError(t, err)
	require.Empty(t, r.dl.removedSingle)
	require.Empty(t, r.pushes)
	require.Zero(t, res.Removed)
	require.Zero(t, res.Added)
	require.Equal(t, models.BrushTorrentActive, brushRow(t, r, slow.ID).State)
	require.Contains(t, res.Stopped, "择优刷流没有删成")
}

func TestBrushHRRecheckScope(t *testing.T) {
	for _, hash := range []string{"done", "unrelated"} {
		t.Run(hash, func(t *testing.T) {
			r, task := brushDoneRig(t)
			// 只看单种标记的新任务没有标记，可以按规则删。
			target := "done"
			require.NoError(t, r.db.DB.Create(&models.TorrentInfo{
				SiteName: "btschool", TorrentID: "1", TorrentHash: &target, HRSource: models.NewHRSource(true, false),
			}).Error)
			// 归档中的损坏记录读不出来时，只能挡住同哈希的删除。
			require.NoError(t, r.db.DB.Exec("INSERT INTO torrent_info_archives (torrent_hash, has_hr, hr_seed_time_h) VALUES (?, 1, 'broken')", hash).Error)
			res, err := r.mon.RunTask(t.Context(), task.ID)
			require.NoError(t, err)
			if hash == target {
				require.Zero(t, res.Removed)
				require.Empty(t, r.dl.removedSingle)
				require.NotEmpty(t, res.Errors)
				require.Contains(t, res.Errors[0], "H&R")
			} else {
				require.Empty(t, res.Errors)
				require.Equal(t, []string{"id-done"}, r.dl.removedSingle)
			}
		})
	}
}

// 复查沿用站点的上传量达标规则，其他站点的损坏配置不能影响这个种子。
func TestBrushHRRecheckUsesMatchingSiteSettings(t *testing.T) {
	r, task := brushDoneRig(t)
	hash := "done"
	require.NoError(t, r.db.DB.Create(&models.TorrentInfo{
		SiteName: task.SiteName, TorrentID: "done", TorrentHash: &hash, HasHR: true, TorrentSize: 100,
	}).Error)
	require.NoError(t, r.db.DB.Create(&models.SiteSetting{
		Name: task.SiteName, AuthMethod: "cookie", HRSeedTimeH: 72, HRUploadRatio: 1,
	}).Error)
	require.NoError(t, r.db.DB.Exec("INSERT INTO site_settings (name, auth_method, hr_seed_time_h) VALUES ('other', 'cookie', 'broken')").Error)
	r.dl.torrents[0].TotalUploaded = 99
	res, err := r.mon.RunTask(t.Context(), task.ID)
	require.NoError(t, err)
	require.Empty(t, res.Errors)
	require.Empty(t, r.dl.removedSingle)

	r.dl.torrents[0].TotalUploaded++
	r.clock.Advance(10 * time.Minute)
	res, err = r.mon.RunTask(t.Context(), task.ID)
	require.NoError(t, err)
	require.Empty(t, res.Errors)
	require.Equal(t, []string{"id-done"}, r.dl.removedSingle)
}

// 刷流逐个删除时两张记录表都应按哈希查索引，大小写不同也不需要全表扫描。
func TestBrushHRRecheckIndexes(t *testing.T) {
	r := newBrushRig(t)
	for _, table := range []string{"torrent_infos", "torrent_info_archives"} {
		var plan []struct{ Detail string }
		require.NoError(t, r.db.DB.Raw("EXPLAIN QUERY PLAN SELECT * FROM "+table+" WHERE lower(torrent_hash) = ?", "done").Scan(&plan).Error)
		require.Len(t, plan, 1)
		t.Log(plan[0].Detail)
		require.Contains(t, plan[0].Detail, "SEARCH "+table+" USING INDEX idx_"+table+"_hash_lower")
	}
}
