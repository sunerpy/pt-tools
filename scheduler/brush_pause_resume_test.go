package scheduler

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/sunerpy/pt-tools/models"
	"github.com/sunerpy/pt-tools/thirdpart/downloader"
)

// 这一轮怎么处理没下完的种子（#932 P3）：只有任务开着、现在是设定的不加种的时段才删或暂停；
// 选了暂停、时段设置读不出来时什么都不动；其余情况恢复刷流暂停过的。
func TestBrushOffHoursPlan(t *testing.T) {
	off := BrushGate{OffHours: true, Reason: "暂停加种"}
	open := BrushGate{CanAdd: true}
	broken := BrushGate{Reason: "暂停加种：运行时段读不出来，请在任务里重新设置"}
	task := func(enabled bool, mode string) models.BrushTask {
		return models.BrushTask{Enabled: enabled, OffHoursIncomplete: mode}
	}
	cases := []struct {
		name string
		task models.BrushTask
		gate BrushGate
		want brushOffHours
	}{
		{"删除：不加种的时段里删，H&R 保护下来的恢复", task(true, models.BrushOffHoursRemove), off, brushOffHours{remove: true, resume: true}},
		{"暂停：不加种的时段里暂停", task(true, models.BrushOffHoursPause), off, brushOffHours{pause: true}},
		{"暂停：能加种了就恢复", task(true, models.BrushOffHoursPause), open, brushOffHours{resume: true}},
		{"暂停：设置读不出来时不动", task(true, models.BrushOffHoursPause), broken, brushOffHours{}},
		{"暂停：任务关着时恢复", task(false, models.BrushOffHoursPause), off, brushOffHours{resume: true}},
		{"继续下载：恢复以前暂停过的", task(true, ""), off, brushOffHours{resume: true}},
		{"删除：设置读不出来时不删", task(true, models.BrushOffHoursRemove), broken, brushOffHours{resume: true}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			assert.Equal(t, c.want, brushOffHoursPlan(c.task, c.gate))
		})
	}
}

// 「没有活动 N 小时」：刷流暂停着的不判，恢复过的从恢复时重新起算（#932 P3）。
func TestBrushRemoval_InactivePausedAndResumed(t *testing.T) {
	now := time.Date(2026, 12, 7, 20, 0, 0, 0, time.UTC)
	task := models.BrushTask{RemoveInactiveH: 1}
	tr := downloader.Torrent{State: downloader.TorrentDownloading, Progress: 0.5, LastActivity: now.Add(-10 * time.Hour).Unix()}
	paused := now.Add(-9 * time.Hour)
	ok, _ := brushRemoval(task, models.BrushTorrent{PausedAt: &paused}, tr, nil, 0, false, now)
	assert.False(t, ok, "刷流暂停着：不按没有活动删")

	resumed := now.Add(-30 * time.Minute)
	ok, _ = brushRemoval(task, models.BrushTorrent{ResumedAt: &resumed}, tr, nil, 0, false, now)
	assert.False(t, ok, "半小时前恢复的：从恢复时算，还没满 1 小时")

	resumed = now.Add(-61 * time.Minute)
	ok, why := brushRemoval(task, models.BrushTorrent{ResumedAt: &resumed}, tr, nil, 0, false, now)
	assert.True(t, ok)
	assert.Equal(t, "已 1.0 小时没有上传或下载", why)

	ok, _ = brushRemoval(task, models.BrushTorrent{}, tr, nil, 0, false, now)
	assert.True(t, ok, "没暂停过的照旧按下载器记的最后活动时间算")

	// 恢复以后又有了活动：按更晚的那个算
	active := downloader.Torrent{State: downloader.TorrentDownloading, Progress: 0.5, LastActivity: now.Add(-5 * time.Minute).Unix()}
	ok, _ = brushRemoval(task, models.BrushTorrent{ResumedAt: &resumed}, active, nil, 0, false, now)
	assert.False(t, ok)
}

// pauseRig 建一个选了暂停的任务和几个种子；测试时钟是 04:00 UTC，时段 17:30–02:00 之外是不加种的时段。
type pauseRig struct {
	*brushRig
	repo *models.BrushRepository
	task *models.BrushTask
}

func newPauseRig(t *testing.T, mod func(*models.BrushTask)) *pauseRig {
	t.Helper()
	r := newBrushRig(t)
	task := r.task(t, func(bt *models.BrushTask) {
		bt.RemoveFreeExpiredIncomplete = false
		bt.RunWindows = models.BrushRunWindows{{Start: "17:30", End: "02:00"}}
		bt.OffHoursIncomplete = models.BrushOffHoursPause
		if mod != nil {
			mod(bt)
		}
	})
	return &pauseRig{brushRig: r, repo: models.NewBrushRepository(r.db.DB), task: task}
}

func (p *pauseRig) record(t *testing.T, hash string, hr bool) *models.BrushTorrent {
	t.Helper()
	bt := &models.BrushTorrent{
		TaskID: p.task.ID, InfoHash: hash, SiteName: "hdsky", TorrentID: hash, Title: hash,
		AddedAt: p.clock.Now().Add(-time.Hour), State: models.BrushTorrentActive, DownloaderID: 1, HasHR: hr, HRSeedTimeH: 72,
	}
	require.NoError(t, p.repo.RecordAdded(bt, "2026-10-06"))
	return bt
}

func (p *pauseRig) setState(id string, st downloader.TorrentState) {
	for i := range p.dl.torrents {
		if p.dl.torrents[i].ID == id {
			p.dl.torrents[i].State = st
		}
	}
}

// touch 把这几个种子的最后活动时间记成现在（它们一直在传，不会被「没有活动」删掉）。
func (p *pauseRig) touch(ids ...string) {
	for i := range p.dl.torrents {
		for _, id := range ids {
			if p.dl.torrents[i].ID == id {
				p.dl.torrents[i].LastActivity = p.clock.Now().Unix()
			}
		}
	}
}

func (p *pauseRig) row(t *testing.T, hash string) models.BrushTorrent {
	t.Helper()
	var bt models.BrushTorrent
	require.NoError(t, p.db.DB.Where("info_hash = ?", hash).First(&bt).Error)
	return bt
}

func (p *pauseRig) run(t *testing.T) BrushRunResult {
	t.Helper()
	res, err := p.mon.RunTask(context.Background(), p.task.ID)
	require.NoError(t, err)
	return res
}

// 一整个来回：进入不加种的时段暂停自己加的、正在下载或排队的（含 H&R 的），做种的和用户自己暂停的不动；
// 暂停期间不按没有活动删，手动恢复的下一轮再停；能加种时只恢复刷流暂停过的，没有活动从恢复时重新算。
func TestBrushMonitor_PauseThenResume(t *testing.T) {
	p := newPauseRig(t, func(bt *models.BrushTask) { bt.RemoveInactiveH = 1 })
	tag := models.BrushTaskTag(p.task.ID)
	for _, h := range []string{"dl", "queued", "done", "mine"} {
		p.record(t, h, false)
	}
	p.record(t, "hr", true)
	recent := p.clock.Now().Add(-10 * time.Minute).Unix()
	p.dl.torrents = []downloader.Torrent{
		{ID: "id-dl", InfoHash: "dl", Tags: tag, State: downloader.TorrentDownloading, Progress: 0.4, LastActivity: recent},
		{ID: "id-queued", InfoHash: "queued", Tags: tag, State: downloader.TorrentQueued, Progress: 0.2, LastActivity: recent},
		{ID: "id-done", InfoHash: "done", Tags: tag, State: downloader.TorrentSeeding, Progress: 1, LastActivity: recent},
		{ID: "id-mine", InfoHash: "mine", Tags: tag, State: downloader.TorrentPaused, Progress: 0.3, LastActivity: recent},
		{ID: "id-hr", InfoHash: "hr", Tags: tag, State: downloader.TorrentDownloading, Progress: 0.1, LastActivity: recent},
	}

	// 04:00 不加种的时段：暂停三个
	res := p.run(t)
	assert.Equal(t, []string{"id-dl", "id-queued", "id-hr"}, p.dl.pausedIDs)
	assert.Equal(t, 3, res.Paused)
	assert.Contains(t, res.Summary(), "暂停 3 个没下完的")
	for _, h := range []string{"dl", "queued", "hr"} {
		require.NotNil(t, p.row(t, h).PausedAt, h)
	}
	assert.Nil(t, p.row(t, "done").PausedAt, "做种的不动")
	assert.Nil(t, p.row(t, "mine").PausedAt, "用户自己暂停的不记")
	for _, id := range []string{"id-dl", "id-queued", "id-hr"} {
		p.setState(id, downloader.TorrentStopped) // qBittorrent 5 暂停以后是 stoppedDL
	}

	// 3 小时后仍在不加种的时段：已经停着的不再暂停，也不按没有活动删（做种的、用户暂停的一直有活动）
	p.clock.Advance(3 * time.Hour)
	p.touch("id-done", "id-mine")
	p.run(t)
	assert.Len(t, p.dl.pausedIDs, 3)
	assert.Empty(t, p.dl.removedSingle)

	// 用户手动恢复了 hr：下一轮再停
	p.setState("id-hr", downloader.TorrentDownloading)
	p.clock.Advance(10 * time.Minute)
	p.touch("id-done", "id-mine")
	p.run(t)
	assert.Equal(t, []string{"id-dl", "id-queued", "id-hr", "id-hr"}, p.dl.pausedIDs)
	p.setState("id-hr", downloader.TorrentStopped)

	// 18:00 能加种了：只恢复刷流暂停过的
	p.clock.Advance(18*time.Hour - p.clock.Now().Sub(p.clock.Now().Truncate(24*time.Hour)))
	resumedAt := p.clock.Now()
	p.touch("id-done", "id-mine")
	res = p.run(t)
	assert.Equal(t, []string{"id-dl", "id-queued", "id-hr"}, p.dl.resumedIDs)
	assert.Equal(t, 3, res.Resumed)
	assert.Empty(t, p.dl.removedSingle, "最后活动是十几个小时前，但从恢复时算还没满 1 小时")
	for _, h := range []string{"dl", "queued", "hr"} {
		bt := p.row(t, h)
		assert.Nil(t, bt.PausedAt, h)
		require.NotNil(t, bt.ResumedAt, h)
		assert.True(t, bt.ResumedAt.Equal(resumedAt), h)
	}
	assert.Equal(t, downloader.TorrentPaused, p.dl.torrents[3].State, "用户自己暂停的不恢复")

	// 恢复以后一直没有活动：满 1 小时按没有活动删，H&R 没做满的不删
	for _, id := range []string{"id-dl", "id-queued", "id-hr"} {
		p.setState(id, downloader.TorrentDownloading)
	}
	p.clock.Advance(61 * time.Minute)
	p.touch("id-done", "id-mine")
	p.run(t)
	assert.ElementsMatch(t, []string{"id-dl", "id-queued"}, p.dl.removedSingle)
	assert.Len(t, p.dl.resumedIDs, 3)
}

// 任务关掉、改成继续下载时恢复暂停过的；时段读不出来时既不暂停新的也不恢复；已经被手动恢复的只清掉记录；
// 恢复出错时记录留着，下一轮再试。
func TestBrushMonitor_ResumeTransitions(t *testing.T) {
	setup := func(t *testing.T, mod func(*models.BrushTask)) *pauseRig {
		p := newPauseRig(t, mod)
		tag := models.BrushTaskTag(p.task.ID)
		bt := p.record(t, "dl", false)
		require.NoError(t, p.repo.MarkPaused(bt, p.clock.Now().Add(-time.Hour)))
		p.record(t, "new", false)
		p.dl.torrents = []downloader.Torrent{
			{ID: "id-dl", InfoHash: "dl", Tags: tag, State: downloader.TorrentStopped, Progress: 0.4},
			{ID: "id-new", InfoHash: "new", Tags: tag, State: downloader.TorrentDownloading, Progress: 0.2},
		}
		return p
	}
	t.Run("任务关着：恢复", func(t *testing.T) {
		p := setup(t, func(bt *models.BrushTask) { bt.Enabled = false })
		p.run(t)
		assert.Equal(t, []string{"id-dl"}, p.dl.resumedIDs)
		assert.Empty(t, p.dl.pausedIDs, "关着的任务不再暂停")
		assert.Nil(t, p.row(t, "dl").PausedAt)
	})
	t.Run("改成继续下载：恢复", func(t *testing.T) {
		p := setup(t, func(bt *models.BrushTask) { bt.OffHoursIncomplete = "" })
		p.run(t)
		assert.Equal(t, []string{"id-dl"}, p.dl.resumedIDs)
		assert.Empty(t, p.dl.pausedIDs)
	})
	t.Run("时段读不出来：不动", func(t *testing.T) {
		p := setup(t, func(bt *models.BrushTask) {
			bt.RunWindows = models.BrushRunWindows{{Start: models.BrokenWindowClock, End: models.BrokenWindowClock}}
		})
		p.run(t)
		assert.Empty(t, p.dl.resumedIDs)
		assert.Empty(t, p.dl.pausedIDs)
		assert.NotNil(t, p.row(t, "dl").PausedAt)
	})
	t.Run("已经被手动恢复：只清掉记录", func(t *testing.T) {
		p := setup(t, func(bt *models.BrushTask) { bt.RunWindows = models.BrushRunWindows{{Start: "03:00", End: "05:00"}} })
		p.setState("id-dl", downloader.TorrentDownloading)
		p.run(t)
		assert.Empty(t, p.dl.resumedIDs)
		bt := p.row(t, "dl")
		assert.Nil(t, bt.PausedAt)
		assert.NotNil(t, bt.ResumedAt, "没有活动从这时重新算")
	})
	t.Run("恢复出错：记录留着，下一轮再试", func(t *testing.T) {
		p := setup(t, func(bt *models.BrushTask) { bt.RunWindows = models.BrushRunWindows{{Start: "03:00", End: "05:00"}} })
		p.dl.resumeErr = errors.New("下载器超时")
		res := p.run(t)
		require.NotEmpty(t, res.Errors)
		assert.Contains(t, res.Errors[0], "恢复 dl 失败")
		assert.NotNil(t, p.row(t, "dl").PausedAt)
		p.dl.resumeErr = nil
		p.run(t)
		assert.Equal(t, []string{"id-dl"}, p.dl.resumedIDs)
		assert.Nil(t, p.row(t, "dl").PausedAt)
	})
	t.Run("暂停出错：记录先写下了，能加种时照样去恢复", func(t *testing.T) {
		p := setup(t, nil)
		p.dl.pauseErr = errors.New("下载器超时")
		res := p.run(t)
		require.NotEmpty(t, res.Errors)
		assert.Contains(t, res.Errors[len(res.Errors)-1], "暂停 new 失败")
		assert.NotNil(t, p.row(t, "new").PausedAt)
	})
}

// 交还给用户之前先恢复刷流暂停过的；恢复不了时这一轮不交还。删种时在删除锁里复查到保留标签也一样。
func TestBrushMonitor_HandBackResumesFirst(t *testing.T) {
	setup := func(t *testing.T, mod func(*models.BrushTask)) *pauseRig {
		p := newPauseRig(t, mod)
		bt := p.record(t, "dl", false)
		require.NoError(t, p.repo.MarkPaused(bt, p.clock.Now().Add(-time.Hour)))
		return p
	}
	t.Run("打上保留标签", func(t *testing.T) {
		p := setup(t, nil)
		p.dl.torrents = []downloader.Torrent{{ID: "id-dl", InfoHash: "dl", Tags: models.BrushTaskTag(p.task.ID) + "," + models.KeepTag, State: downloader.TorrentStopped, Progress: 0.4}}
		res := p.run(t)
		assert.Equal(t, []string{"id-dl"}, p.dl.resumedIDs)
		assert.Equal(t, 1, res.Gone)
		assert.Equal(t, models.BrushTorrentGone, p.row(t, "dl").State)
	})
	t.Run("摘掉任务标签、恢复出错：这一轮不交还", func(t *testing.T) {
		p := setup(t, nil)
		p.dl.torrents = []downloader.Torrent{{ID: "id-dl", InfoHash: "dl", Tags: "别的", State: downloader.TorrentStopped, Progress: 0.4}}
		p.dl.resumeErr = errors.New("下载器超时")
		res := p.run(t)
		assert.Equal(t, 0, res.Gone)
		assert.Equal(t, models.BrushTorrentActive, p.row(t, "dl").State)
		p.dl.resumeErr = nil
		p.run(t)
		assert.Equal(t, []string{"id-dl"}, p.dl.resumedIDs)
		assert.Equal(t, models.BrushTorrentGone, p.row(t, "dl").State)
	})
	t.Run("删除锁里复查到保留标签", func(t *testing.T) {
		// 改成了删除、在不加种的时段里：列表里没有保留标签，判成要删；拿锁以后重新读到了保留标签，先恢复再交还
		p := setup(t, func(bt *models.BrushTask) { bt.OffHoursIncomplete = models.BrushOffHoursRemove })
		tag := models.BrushTaskTag(p.task.ID)
		p.dl.torrents = []downloader.Torrent{{ID: "id-dl", InfoHash: "dl", Tags: tag, State: downloader.TorrentStopped, Progress: 0.4}}
		p.dl.torrentByID["dl"] = downloader.Torrent{ID: "id-dl", InfoHash: "dl", Tags: tag + "," + models.KeepTag, State: downloader.TorrentStopped, Progress: 0.4}
		p.run(t)
		assert.Empty(t, p.dl.removedSingle)
		assert.Equal(t, []string{"id-dl"}, p.dl.resumedIDs)
		assert.Equal(t, models.BrushTorrentGone, p.row(t, "dl").State)
	})
}
