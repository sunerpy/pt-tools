package subscribe

import (
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/sunerpy/pt-tools/models"
	"github.com/sunerpy/pt-tools/thirdpart/downloader"
)

// 已下载与剩余的判断按 speedTrack 算：停了多久、按最近一段时间的速度还要多久。
func TestSpeedTrackNote(t *testing.T) {
	start := time.Date(2026, 12, 9, 20, 0, 0, 0, time.UTC)
	var tr speedTrack
	at := func(m int) time.Time { return start.Add(time.Duration(m) * time.Minute) }

	tr.observe(at(0), 1*int64(gib))
	assert.Empty(t, tr.note(at(0), 3*int64(gib)), "刚看到")
	tr.observe(at(29), 1*int64(gib))
	assert.Empty(t, tr.note(at(29), 3*int64(gib)), "停了 29 分钟还不算")
	tr.observe(at(30), 1*int64(gib))
	assert.Equal(t, "下载停了 30 分钟", tr.note(at(30), 3*int64(gib)))

	// 又动了：从这一刻起重新计；最近 15 分钟的速度算出来还要 3 小时以上才算慢
	tr = speedTrack{}
	for m := 0; m <= 20; m++ {
		tr.observe(at(m), 1*int64(gib)+int64(m)*10<<20) // 每分钟 10 MiB，约 170 KB/s
	}
	note := tr.note(at(20), 3*int64(gib))
	assert.True(t, strings.HasPrefix(note, "下载很慢：按最近 15 分钟的速度还要约 "), note)
	assert.Contains(t, note, "5 小时")

	fast := speedTrack{}
	for m := 0; m <= 20; m++ {
		fast.observe(at(m), int64(m)*int64(gib)/10) // 每分钟 0.1 GiB
	}
	assert.Empty(t, fast.note(at(20), 3*int64(gib)), "30 分钟就能下完")

	short := speedTrack{}
	for m := 0; m <= 10; m++ {
		short.observe(at(m), 1*int64(gib)+int64(m)<<20)
	}
	assert.Empty(t, short.note(at(10), 3*int64(gib)), "不到 15 分钟的采样不算慢")
}

func TestRemainText(t *testing.T) {
	assert.Equal(t, "3 小时 20 分", remainText(3*time.Hour+20*time.Minute+10*time.Second))
	assert.Equal(t, "5 小时", remainText(5*time.Hour))
	assert.Equal(t, "2 天 3 小时", remainText(51*time.Hour+30*time.Minute))
	assert.Equal(t, "超过 30 天", remainText(800*time.Hour))
}

// 追剧下载中的种子停了 30 分钟、或者按最近的速度还要 3 小时以上：种子行写明，第一次记一条运行记录（之后只更新说明、
// 不再记）；又下得动了说明去掉；暂停的、下完的、认领的、下载器列不出来的不看。
func TestSlowTorrentNoted(t *testing.T) {
	e := newEnv(t)
	e.enable(nil)
	tv, tor := followOneEpisode(t, e)
	row := func() models.MediaSubscriptionTorrent { return e.linked(tv.ID)[0] }
	ours := func(left int64, st downloader.TorrentState) downloader.Torrent {
		return downloader.Torrent{
			ID: tor.InfoHash, InfoHash: strings.ToUpper(tor.InfoHash), Name: tor.Title, State: st,
			TotalSize: 4 * gib, AmountLeft: left, Progress: float64(4*int64(gib)-left) / float64(4*int64(gib)),
		}
	}
	runsBefore := len(e.runs(tv.ID))

	// 第一次看到以后一直不动：28 分钟不算，30 分钟算
	// relist 每次过 2 分钟：第 1 次第一次看到，第 15 次停了 28 分钟，第 16 次 30 分钟
	for range 15 {
		e.relist(otherTorrent, ours(3*int64(gib), downloader.TorrentDownloading))
	}
	assert.Empty(t, row().SlowNote, "停了 28 分钟")
	e.relist(otherTorrent, ours(3*int64(gib), downloader.TorrentDownloading))
	got := row()
	assert.Equal(t, "下载停了 30 分钟", got.SlowNote)
	require.NotNil(t, got.SlowSince)
	runs := e.runs(tv.ID)
	require.Len(t, runs, runsBefore+1)
	assert.Contains(t, runs[0].Summary, "「"+tor.Title+"」第 1 集下载停了 30 分钟")
	assert.Equal(t, models.MediaRunSchedule, runs[0].Trigger)

	// 还是不动：说明跟着改，不再记运行记录
	e.relist(otherTorrent, ours(3*int64(gib), downloader.TorrentDownloading))
	assert.Equal(t, "下载停了 32 分钟", row().SlowNote)
	assert.Len(t, e.runs(tv.ID), runsBefore+1)

	// 又下得动了：说明去掉，第一次的时间留着
	e.relist(otherTorrent, ours(2*int64(gib), downloader.TorrentDownloading))
	got = row()
	assert.Empty(t, got.SlowNote)
	assert.NotNil(t, got.SlowSince)

	// 很慢（每 2 分钟 10 MiB）：攒够 15 分钟以后写明还要多久，不再记运行记录
	left := 2 * int64(gib)
	for range 10 {
		left -= 10 << 20
		e.relist(otherTorrent, ours(left, downloader.TorrentDownloading))
	}
	// 采样每 5 分钟一个：算速度的那一段是 15 到 20 分钟
	assert.Regexp(t, `^下载很慢：按最近 1[5-9] 分钟的速度还要约 6 小时`, row().SlowNote)
	assert.Len(t, e.runs(tv.ID), runsBefore+1)

	// 下载器列不出来：保持原样
	note := row().SlowNote
	e.dl.mu.Lock()
	e.dl.listErr = assert.AnError
	e.dl.mu.Unlock()
	e.relist(otherTorrent)
	assert.Equal(t, note, row().SlowNote)
	e.dl.mu.Lock()
	e.dl.listErr = nil
	e.dl.mu.Unlock()

	// 暂停了：不看，说明去掉；再开始下以后重新计时
	e.relist(otherTorrent, ours(left, downloader.TorrentPaused))
	assert.Empty(t, row().SlowNote)
	for range 10 {
		e.relist(otherTorrent, ours(left, downloader.TorrentDownloading))
	}
	assert.Empty(t, row().SlowNote, "恢复下载以后才 20 分钟")
}

// 认领的种子（下载器里本来就有的）不看。
func TestSlowTorrentSkipsAdopted(t *testing.T) {
	e := newEnv(t)
	e.enable(nil)
	tv, tor := followOneEpisode(t, e)
	require.NoError(t, e.db.Model(&models.MediaSubscriptionTorrent{}).Where("subscription_id = ?", tv.ID).Update("adopted", true).Error)
	stuck := downloader.Torrent{
		ID: tor.InfoHash, InfoHash: tor.InfoHash, Name: tor.Title, State: downloader.TorrentDownloading,
		TotalSize: 4 * gib, AmountLeft: 3 * gib, Progress: 0.25,
	}
	for range 20 {
		e.relist(otherTorrent, stuck)
	}
	assert.Empty(t, e.linked(tv.ID)[0].SlowNote)
}

// 边角：没有采样、剩 0 字节的不算慢；整天不写 0 小时；下载器没给剩余字节时按进度算。
func TestSlowEdges(t *testing.T) {
	now := time.Date(2026, 12, 9, 20, 0, 0, 0, time.UTC)
	var empty speedTrack
	empty.grewAt = now
	assert.Empty(t, empty.note(now, 1), "没有采样")
	tr := speedTrack{}
	for m := 0; m <= 20; m++ {
		tr.observe(now.Add(time.Duration(m)*time.Minute), int64(m))
	}
	assert.Empty(t, tr.note(now.Add(20*time.Minute), 0), "剩 0 字节")
	assert.Equal(t, "2 天", remainText(48*time.Hour))

	done, left := doneLeft(downloader.Torrent{TotalSize: 1000, Progress: 0.25})
	assert.Equal(t, int64(250), done)
	assert.Equal(t, int64(750), left)
	done, left = doneLeft(downloader.Torrent{TotalSize: 1000, AmountLeft: 100, Progress: 0.5})
	assert.Equal(t, int64(900), done, "按下载器给的剩余字节（只下一部分文件时只算选了的）")
	assert.Equal(t, int64(100), left)
}

// 订阅暂停了：种子行照样写明，不记运行记录；种子不在下载中了，采样丢掉；没有下载器时什么都不做。
func TestSlowTorrentPausedSubscriptionAndPrune(t *testing.T) {
	e := newEnv(t)
	e.enable(nil)
	tv, tor := followOneEpisode(t, e)
	require.NoError(t, e.db.Model(&models.MediaSubscription{}).Where("id = ?", tv.ID).Update("status", models.MediaSubPaused).Error)
	stuck := downloader.Torrent{
		ID: tor.InfoHash, InfoHash: tor.InfoHash, Name: tor.Title, State: downloader.TorrentDownloading,
		TotalSize: 4 * int64(gib), AmountLeft: 3 * int64(gib), Progress: 0.25,
	}
	runsBefore := len(e.runs(tv.ID))
	for range 16 {
		e.relist(otherTorrent, stuck)
	}
	assert.Equal(t, "下载停了 30 分钟", e.linked(tv.ID)[0].SlowNote)
	assert.Len(t, e.runs(tv.ID), runsBefore, "暂停的订阅不记运行记录")
	e.svc.goneMu.Lock()
	assert.Len(t, e.svc.speed, 1)
	e.svc.goneMu.Unlock()

	require.NoError(t, e.db.Model(&models.MediaSubscriptionTorrent{}).Where("subscription_id = ?", tv.ID).
		Update("status", models.MediaSubTorrentDone).Error)
	e.relist(otherTorrent, stuck)
	e.svc.goneMu.Lock()
	assert.Empty(t, e.svc.speed, "不在下载中的种子不留采样")
	e.svc.goneMu.Unlock()

	bare := &Service{speed: map[uint]*speedTrack{}}
	bare.watchSlow(e.ctx, []models.MediaSubscriptionTorrent{{ID: 1}})
	assert.Empty(t, bare.speed, "没有下载器")
}

// 慢种的说明不改种子行的更新时间：7 天从推送算起，写了「下载停了」的种子照样 7 天判失败（以前每写一次说明，
// 7 天的起点就往后推一次）。
func TestSlowNoteKeepsStuckClock(t *testing.T) {
	e := newEnv(t)
	e.enable(nil)
	tv, tor := followOneEpisode(t, e)
	before := e.linked(tv.ID)[0].UpdatedAt
	e.relist(otherTorrent, downloader.Torrent{
		ID: tor.InfoHash, InfoHash: tor.InfoHash, Name: tor.Title, Progress: 0.2, State: downloader.TorrentDownloading,
		TotalSize: 10 * int64(gib), AmountLeft: 8 * int64(gib),
	})
	e.advance(31 * time.Minute)
	e.svc.refresh(e.ctx)
	row := e.linked(tv.ID)[0]
	require.Contains(t, row.SlowNote, "下载停了")
	require.NotNil(t, row.SlowSince)
	assert.True(t, row.UpdatedAt.Equal(before), "说明不改更新时间：%v → %v", before, row.UpdatedAt)

	e.advance(8 * 24 * time.Hour)
	e.svc.refresh(e.ctx)
	assert.Equal(t, models.MediaSubTorrentFailed, e.linked(tv.ID)[0].Status)
}
