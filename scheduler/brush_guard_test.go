package scheduler

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	ptinternal "github.com/sunerpy/pt-tools/internal"
	"github.com/sunerpy/pt-tools/internal/guard"
	"github.com/sunerpy/pt-tools/models"
	"github.com/sunerpy/pt-tools/thirdpart/downloader"
)

// installGuard 装上进程里的分享率保护（t.Cleanup 换回原来的），tripped 里的站点记成已触发。
func installGuard(t *testing.T, db *gorm.DB, tripped ...string) *guard.Guard {
	t.Helper()
	g := guard.New(guard.Config{DB: db})
	for _, site := range tripped {
		setGuardTripped(t, db, g, site, true)
	}
	require.NoError(t, g.Load(context.Background()))
	t.Cleanup(guard.SwapDefault(g))
	return g
}

// setGuardTripped 把站点的保护状态写进库并重新读入（模拟触发、恢复）。
func setGuardTripped(t *testing.T, db *gorm.DB, g *guard.Guard, site string, tripped bool) {
	t.Helper()
	at := time.Date(2026, 12, 18, 3, 0, 0, 0, time.UTC)
	row := models.RatioGuardState{Site: site, State: models.RatioGuardOK}
	require.NoError(t, db.Where(models.RatioGuardState{Site: site}).FirstOrCreate(&row).Error)
	state := models.RatioGuardOK
	if tripped {
		state = models.RatioGuardTripped
	}
	require.NoError(t, db.Model(&models.RatioGuardState{}).Where("site = ?", site).
		Updates(map[string]any{"state": state, "signal": guard.SignalBillable, "tripped_at": at}).Error)
	require.NoError(t, g.Load(context.Background()))
}

// 站点的分享率保护已触发：采样照常，不读列表、不加种；停止原因写「分享率保护已停止加种」，运行记录写明怎么恢复；
// 任务开关不动。恢复保护以后照常加种。
func TestBrushMonitor_GuardStopsAdmitting(t *testing.T) {
	r := newBrushRig(t)
	task := r.task(t, nil)
	repo := models.NewBrushRepository(r.db.DB)
	require.NoError(t, repo.RecordAdded(&models.BrushTorrent{
		TaskID: task.ID, InfoHash: "old", SiteName: "hdsky", TorrentID: "old", Title: "Old",
		AddedAt: r.clock.Now().Add(-time.Hour), State: models.BrushTorrentActive, DownloaderID: 1,
	}, "2026-10-06"))
	r.dl.torrents = []downloader.Torrent{{ID: "id-old", InfoHash: "old", Tags: models.BrushTaskTag(task.ID), State: downloader.TorrentSeeding, Progress: 1}}
	r.addItem(t, "1", nil)
	g := installGuard(t, r.db.DB, "hdsky")

	res, err := r.mon.RunTask(context.Background(), task.ID)
	require.NoError(t, err)
	assert.Equal(t, 1, res.Sampled, "采样照常")
	assert.False(t, res.ListRead)
	assert.Empty(t, r.site.searches, "不读列表")
	assert.Empty(t, r.pushes, "不加种")
	assert.Equal(t, brushStopRatioGuard, res.Stopped)
	assert.Equal(t, "分享率保护已停止加种，这一轮没读列表", res.Summary())
	run := onlyRun(t, r, task.ID)
	assert.Contains(t, stepTexts(run, brushStepInfo), guard.BlockedMessage("hdsky"))
	assert.Equal(t, []string{brushStopRatioGuard}, stepTexts(run, brushStepStop))
	got, err := repo.GetTask(task.ID)
	require.NoError(t, err)
	assert.True(t, got.Enabled, "不改任务开关")

	setGuardTripped(t, r.db.DB, g, "hdsky", false)
	r.clock.Advance(15 * time.Minute)
	res, err = r.mon.RunTask(context.Background(), task.ID)
	require.NoError(t, err)
	assert.Equal(t, 1, res.Added, res.Summary())
}

// 读列表的这段时间里触发了：一个都不推；推送入口回了被保护拦下：停在这里，后面的不再下种子文件。
func TestBrushMonitor_GuardTripsMidRound(t *testing.T) {
	t.Run("读列表时触发", func(t *testing.T) {
		r := newBrushRig(t)
		task := r.task(t, nil)
		r.addItem(t, "1", nil)
		g := installGuard(t, r.db.DB)
		r.site.onSearch = func() { setGuardTripped(t, r.db.DB, g, "hdsky", true) }

		res, err := r.mon.RunTask(context.Background(), task.ID)
		require.NoError(t, err)
		assert.True(t, res.ListRead)
		assert.Empty(t, r.site.downloads, "不下种子文件")
		assert.Empty(t, r.pushes)
		assert.Equal(t, brushStopRatioGuard, res.Stopped)
	})
	t.Run("推送被拦下", func(t *testing.T) {
		r := newBrushRig(t)
		task := r.task(t, func(bt *models.BrushTask) { bt.MaxDownloading = 5 })
		r.addItem(t, "1", nil)
		r.addItem(t, "2", nil)
		installGuard(t, r.db.DB)
		r.pushResult = ptinternal.GuardBlockedResult("hdsky", "")

		res, err := r.mon.RunTask(context.Background(), task.ID)
		require.NoError(t, err)
		assert.Len(t, r.pushes, 1, "被拦以后不再推后面的")
		assert.Len(t, r.site.downloads, 1, "后面的不再下种子文件")
		assert.Zero(t, res.Added)
		assert.Empty(t, res.Errors, "不算出错")
		assert.Equal(t, brushStopRatioGuard, res.Stopped)
		assert.Contains(t, stepTexts(onlyRun(t, r, task.ID), brushStepInfo), guard.BlockedMessage("hdsky"))
	})
}

// 择优刷流：下新种子文件的时候保护触发了，旧种子不删（删了也推不进去）。
func TestBrushMonitor_GuardStopsSmartReplace(t *testing.T) {
	r := newBrushRig(t)
	task := r.smartTask(t, nil)
	slow := r.seeding(t, task, "slow", 30, 20<<20, nil)
	r.seeding(t, task, "fast", 30, 2<<30, nil)
	r.addItem(t, "1", nil)
	g := installGuard(t, r.db.DB)
	r.site.onDownload = func(string) { setGuardTripped(t, r.db.DB, g, "hdsky", true) }

	res, err := r.mon.RunTask(context.Background(), task.ID)
	require.NoError(t, err)
	assert.Equal(t, []string{"1"}, r.site.downloads)
	assert.Empty(t, r.dl.removedSingle, "不换种")
	assert.Empty(t, r.pushes)
	assert.Equal(t, models.BrushTorrentActive, smartRow(t, r, slow.ID).State)
	assert.Equal(t, brushStopRatioGuard, res.Stopped)
}

// 不加种的时段结束、要恢复刷流暂停过的种子：保护已触发时不恢复，暂停记录留着；恢复保护以后的下一轮再恢复。
func TestBrushMonitor_GuardHoldsOffHoursResume(t *testing.T) {
	// 运行时段 03:00–05:00，测试时钟 04:00：能加种，要恢复
	p := newPauseRig(t, func(bt *models.BrushTask) { bt.RunWindows = models.BrushRunWindows{{Start: "03:00", End: "05:00"}} })
	tag := models.BrushTaskTag(p.task.ID)
	p.markPaused(t, p.record(t, "dl", false))
	p.dl.torrents = []downloader.Torrent{{ID: "id-dl", InfoHash: "dl", Tags: tag, State: downloader.TorrentStopped, Progress: 0.4}}
	g := installGuard(t, p.db.DB, "hdsky")

	res := p.run(t)
	assert.Empty(t, p.dl.resumedIDs, "保护已触发：不恢复")
	assert.Zero(t, res.Resumed)
	assert.NotNil(t, p.row(t, "dl").PausedAt, "暂停记录留着")
	assert.Equal(t, brushStopRatioGuard, res.Stopped)
	var rows int64
	require.NoError(t, p.db.DB.Model(&models.RatioGuardPaused{}).Count(&rows).Error)
	assert.Zero(t, rows, "刷流自己管恢复，不记进保护暂停表")

	setGuardTripped(t, p.db.DB, g, "hdsky", false)
	p.clock.Advance(10 * time.Minute)
	res = p.run(t)
	assert.Equal(t, []string{"id-dl"}, p.dl.resumedIDs)
	assert.Equal(t, 1, res.Resumed)
	assert.Nil(t, p.row(t, "dl").PausedAt)
}

// 刷流暂停过的种子交还给用户（摘掉了任务标签）时要先恢复下载：保护已触发时不恢复，记进保护暂停表以后照常交还，
// 恢复保护时由保护开始它。
func TestBrushMonitor_GuardHandBackWithoutResume(t *testing.T) {
	p := newPauseRig(t, nil)
	bt := p.record(t, "dl", false)
	p.markPaused(t, bt)
	p.dl.torrents = []downloader.Torrent{{ID: "id-dl", InfoHash: "dl", Tags: "", State: downloader.TorrentStopped, Progress: 0.4}}
	installGuard(t, p.db.DB, "hdsky")

	res := p.run(t)
	assert.Empty(t, p.dl.resumedIDs, "不恢复下载")
	assert.Equal(t, 1, res.Gone, "照常交还")
	assert.Equal(t, models.BrushTorrentGone, p.row(t, "dl").State)
	var row models.RatioGuardPaused
	require.NoError(t, p.db.DB.Where("site = ? AND info_hash = ?", "hdsky", "dl").First(&row).Error)
	assert.Equal(t, models.RatioGuardRowPaused, row.State, "恢复保护时一并开始")
	assert.EqualValues(t, 1, row.DownloaderID)
}

// 保护暂停着的刷流种子（触发时在下载、被保护暂停，刷流记录里没有暂停时间）不按「没有活动」删：没活动是因为保护
// 把它停了，恢复保护时要一并开始。没被保护暂停、同样停着的照常按规则删。
func TestBrushMonitor_GuardHeldNotRemovedAsInactive(t *testing.T) {
	r := newBrushRig(t)
	task := r.task(t, func(bt *models.BrushTask) {
		bt.RemoveInactiveH = 1
		bt.RemoveFreeExpiredIncomplete = false
	})
	repo := models.NewBrushRepository(r.db.DB)
	tag := models.BrushTaskTag(task.ID)
	idle := r.clock.Now().Add(-3 * time.Hour).Unix()
	for _, h := range []string{"held", "idle"} {
		require.NoError(t, repo.RecordAdded(&models.BrushTorrent{
			TaskID: task.ID, InfoHash: h, SiteName: "hdsky", TorrentID: h, Title: h,
			AddedAt: r.clock.Now().Add(-4 * time.Hour), State: models.BrushTorrentActive, DownloaderID: 1,
		}, "2026-10-06"))
		r.dl.torrents = append(r.dl.torrents, downloader.Torrent{
			ID: "id-" + h, InfoHash: h, Tags: tag, State: downloader.TorrentStopped, Progress: 0.4, LastActivity: idle,
		})
	}
	installGuard(t, r.db.DB, "hdsky")
	require.NoError(t, r.db.DB.Create(&models.RatioGuardPaused{
		Site: "hdsky", DownloaderID: 1, InfoHash: "held", State: models.RatioGuardRowPaused,
	}).Error)

	res, err := r.mon.RunTask(context.Background(), task.ID)
	require.NoError(t, err)
	assert.Equal(t, []string{"id-idle"}, r.dl.removedSingle, "只删没被保护暂停的；保护暂停着的留着等恢复")
	assert.Equal(t, 1, res.Removed, res.Summary())
	var held models.BrushTorrent
	require.NoError(t, r.db.DB.Where("info_hash = ?", "held").First(&held).Error)
	assert.Equal(t, models.BrushTorrentActive, held.State)
}
