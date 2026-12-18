package guard

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"runtime"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/sunerpy/pt-tools/internal/notify"
	"github.com/sunerpy/pt-tools/models"
	"github.com/sunerpy/pt-tools/thirdpart/downloader"
)

// tripBox 让 hdsky 走一遍盒子案例：先写基线，24 小时以后计费下载多了 1.4 TiB（pt-tools 下的都是免费种）。
func (e *env) tripBox() {
	e.save("hdsky", 50*tib, 10*tib)
	e.advance(24 * time.Hour)
	e.save("hdsky", 50*tib+512*gib, 10*tib+1434*gib)
}

// 没装保护时一律放行；已触发的站点 Hold 拒绝，返回 *BlockedError，文字写明站点与恢复方式。
func TestHold_NilAndBlocked(t *testing.T) {
	var g *Guard
	release, err := g.Hold("hdsky")
	require.NoError(t, err)
	release()
	_, tripped := g.Tripped("hdsky")
	assert.False(t, tripped)

	e := newEnv(t)
	release, err = e.g.Hold("hdsky")
	require.NoError(t, err)
	release()
	release() // 重复调用无害

	e.tripBox()
	_, err = e.g.Hold("HDSky")
	require.Error(t, err)
	assert.ErrorIs(t, err, ErrBlocked)
	var be *BlockedError
	require.ErrorAs(t, err, &be)
	assert.Equal(t, "hdsky", be.Site)
	assert.Equal(t, SignalBillable, be.Signal)
	assert.Contains(t, err.Error(), "全局设置 → 分享率保护")
	assert.Contains(t, BlockedMessage("hdsky"), "hdsky")
	release, err = e.g.Hold("hdtime")
	assert.NoError(t, err, "别的站点不受影响")
	release()
	release, err = e.g.Hold("")
	assert.NoError(t, err)
	release()
}

// 触发一次：库里与内存都是 tripped；审计有一行；在下的种子暂停并在 TorrentInfo 记系统暂停；做种的不动；
// 通知写明信号、窗口、Δ计费、Δ预计、分享率前后、停了哪些入口、暂停了几个、怎么恢复（变量值逐个核对）。
func TestTrip_FullFlow(t *testing.T) {
	e := newEnv(t)
	dl := e.dl(1)
	require.NoError(t, e.db.Create(&models.BrushTask{Name: "刷 HDSky", Enabled: true, SiteName: "hdsky", DownloaderID: 1}).Error)
	e.info(models.TorrentInfo{SiteName: "hdsky", TorrentID: "1", TorrentHash: ptr("aaaa"), DownloaderID: ptr(uint(1)), FreeLevel: "FREE", FreeValidity: "free_permanent"})
	dl.put(downloader.Torrent{InfoHash: "aaaa", Name: "A", Tracker: tracker("hdsky"), Progress: 0.3})
	dl.put(downloader.Torrent{InfoHash: "bbbb", Name: "B 用户自己加的", Tracker: tracker("hdsky"), Progress: 0.5, State: downloader.TorrentQueued})
	dl.put(downloader.Torrent{InfoHash: "cccc", Name: "C 做种", Tracker: tracker("hdsky"), Progress: 1, State: downloader.TorrentSeeding})
	dl.put(downloader.Torrent{InfoHash: "dddd", Name: "D 别的站", Tracker: tracker("hdtime"), Progress: 0.1})

	e.tripBox()

	st := e.state("hdsky")
	assert.Equal(t, models.RatioGuardTripped, st.State)
	assert.Equal(t, SignalBillable, st.Signal)
	require.NotNil(t, st.TrippedAt)
	info, tripped := e.g.Tripped("hdsky")
	require.True(t, tripped)
	assert.Equal(t, st.TrippedAt.UTC(), info.TrippedAt)
	var m Metrics
	require.NoError(t, json.Unmarshal([]byte(st.Metrics), &m))
	assert.Equal(t, 2, m.Paused)
	assert.Equal(t, 1434*gib, m.BilledBytes)

	assert.Equal(t, downloader.TorrentPaused, dl.state("aaaa"))
	assert.Equal(t, downloader.TorrentPaused, dl.state("bbbb"), "D4：用户自己加的也暂停")
	assert.Equal(t, downloader.TorrentSeeding, dl.state("cccc"), "做种的不动")
	assert.Equal(t, downloader.TorrentDownloading, dl.state("dddd"), "别的站点不动")
	assert.Equal(t, map[string]string{"aaaa": models.RatioGuardRowPaused, "bbbb": models.RatioGuardRowPaused}, e.pausedRows("hdsky"))
	var ti models.TorrentInfo
	require.NoError(t, e.db.Where("torrent_id = ?", "1").First(&ti).Error)
	assert.True(t, ti.IsPausedBySystem)
	assert.Equal(t, models.PauseReasonRatioGuard, ti.PauseReason)

	var audits []models.ActionAudit
	require.NoError(t, e.db.Find(&audits).Error)
	require.Len(t, audits, 1)
	assert.Equal(t, "ratio_guard", audits[0].ChannelType)
	assert.Equal(t, "ratio_guard:tripped", audits[0].Command)

	notes := e.notifier.all()
	require.Len(t, notes, 1)
	n := notes[0]
	assert.Equal(t, NoticeTripped, n.Kind)
	assert.Equal(t, fmt.Sprint(info.TrippedAt.Unix()), n.EventKey)
	assert.Contains(t, n.Title, "已停止新增下载")
	for _, want := range []string{"计费下载异常", "1.40 TiB", "pt-tools 预计 0 B", "分享率：5.00 → ", "刷流（1 个任务）", "暂停这个站点在下载的 2 个种子", "/guard resume hdsky", "全局设置 → 分享率保护"} {
		assert.Contains(t, n.Text, want)
	}
	require.NotNil(t, n.Event)
	assert.Equal(t, notify.EventRatioGuardTripped, n.Event.Type)
	f := n.Event.Fields
	assert.Equal(t, "hdsky", f["site"])
	assert.Equal(t, "billable", f["signal"])
	assert.Equal(t, "计费下载异常", f["signal_label"])
	assert.Equal(t, int64(24), f["window_hours"])
	assert.Equal(t, 1434*gib, f["billed_bytes"])
	assert.Equal(t, int64(0), f["expected_bytes"])
	assert.Equal(t, 1434*gib, f["unexplained_bytes"])
	assert.Equal(t, "1.40 TiB", f["unexplained"])
	assert.Equal(t, "50.00 GiB", f["threshold"])
	assert.InDelta(t, 5.0, f["ratio_before"], 1e-9)
	assert.Equal(t, int64(2), f["paused"])
	assert.Equal(t, int64(0), f["pause_pending"])
	assert.Contains(t, f["stopped_entrances"], "刷流（1 个任务）")
	assert.Contains(t, f["resume_hint"], "/guard resume hdsky")

	// 再来一次保存：已经触发的不再触发、不再通知
	e.advance(time.Hour)
	e.save("hdsky", 50*tib+512*gib, 10*tib+2000*gib)
	assert.Len(t, e.notifier.all(), 1)
	require.NoError(t, e.db.Model(&models.ActionAudit{}).Find(&audits).Error)
	assert.Len(t, audits, 1)
}

// 多条刷新路径同时评估到触发：条件更新只让一次成功（一行审计、一条通知）。
func TestTrip_ConcurrentOnlyOnce(t *testing.T) {
	e := newEnv(t)
	e.save("hdsky", 50*tib, 10*tib)
	e.advance(24 * time.Hour)
	var wg sync.WaitGroup
	for range 6 {
		wg.Go(func() { e.save("hdsky", 50*tib, 10*tib+1434*gib) })
	}
	wg.Wait()
	assert.Len(t, e.notifier.all(), 1)
	var n int64
	require.NoError(t, e.db.Model(&models.ActionAudit{}).Where("command = ?", "ratio_guard:tripped").Count(&n).Error)
	assert.EqualValues(t, 1, n)
}

// 总开关关着、站点设置里关掉了保护：不触发。
func TestTrip_Disabled(t *testing.T) {
	e := newEnv(t)
	e.settings.Enabled = false
	e.tripBox()
	_, tripped := e.g.Tripped("hdsky")
	assert.False(t, tripped)
	c, ok := e.g.check("hdsky")
	require.True(t, ok)
	assert.Contains(t, c.Skip, "已关闭")

	e2 := newEnv(t)
	require.NoError(t, e2.db.Model(&models.SiteSetting{}).Where("name = ?", "hdsky").Update("ratio_guard_disabled", true).Error)
	e2.tripBox()
	_, tripped = e2.g.Tripped("hdsky")
	assert.False(t, tripped)
	assert.Empty(t, e2.notifier.all())
}

// 同步协议：持读锁的加种与触发并发，加种要么在触发前完成并被暂停，要么被拒（-race）。
func TestSyncProtocol_AddsVsTrip(t *testing.T) {
	e := newEnv(t)
	dl := e.dl(1)
	var added, rejected atomic.Int64
	var wg sync.WaitGroup
	for w := range 8 {
		wg.Go(func() {
			for i := range 300 {
				release, err := e.g.Hold("hdsky")
				if err != nil {
					assert.ErrorIs(t, err, ErrBlocked)
					rejected.Add(1)
					return
				}
				dl.put(downloader.Torrent{InfoHash: fmt.Sprintf("w%d-%04d", w, i), Tracker: tracker("hdsky")})
				added.Add(1)
				release()
				runtime.Gosched()
			}
		})
	}
	for added.Load() < 50 {
		runtime.Gosched()
	}
	require.True(t, e.g.trip(t.Context(), "hdsky", Verdict{Evaluated: true, Signal: SignalBillable, Reason: "测试"}, e.settings))
	wg.Wait()

	torrents, err := dl.GetAllTorrents()
	require.NoError(t, err)
	assert.EqualValues(t, added.Load(), len(torrents))
	for _, tt := range torrents {
		assert.Equal(t, downloader.TorrentPaused, tt.State, "触发前加完的都被暂停扫描看到了：%s", tt.InfoHash)
	}
	assert.Equal(t, len(torrents), len(e.pausedRows("hdsky")))
	_, err = e.g.Hold("hdsky")
	assert.ErrorIs(t, err, ErrBlocked, "触发以后的加种一律被拒")
	t.Logf("加入 %d 个，拒绝 %d 次", added.Load(), rejected.Load())
}

// 开始已加入的种子（startAndConfirm、adoptExisting、停刷时段恢复）在触发后被拦：带了下载器与哈希的记进暂停表，
// 恢复保护时一并开始；不带的只拦不记。
func TestHoldStart(t *testing.T) {
	e := newEnv(t)
	dl := e.dl(1)
	release, err := e.g.HoldStart(t.Context(), "hdsky", TorrentRef{DownloaderID: 1, InfoHash: "eeee"})
	require.NoError(t, err)
	release()

	e.tripBox()
	dl.put(downloader.Torrent{InfoHash: "eeee", Name: "推送时暂停加入的", Tracker: tracker("hdsky"), State: downloader.TorrentPaused})
	_, err = e.g.HoldStart(t.Context(), "hdsky", TorrentRef{DownloaderID: 1, InfoHash: "EEEE", Name: "推送时暂停加入的"})
	assert.ErrorIs(t, err, ErrBlocked)
	_, err = e.g.HoldStart(t.Context(), "hdsky", TorrentRef{})
	assert.ErrorIs(t, err, ErrBlocked)
	assert.Equal(t, models.RatioGuardRowPaused, e.pausedRows("hdsky")["eeee"])

	res, err := e.g.Resume(t.Context(), "hdsky", ResumeOptions{ResumeTorrents: true, By: Actor{Channel: "web", User: "admin"}})
	require.NoError(t, err)
	assert.Equal(t, 1, res.Resumed)
	assert.Equal(t, downloader.TorrentDownloading, dl.state("eeee"))
}

// 恢复：tripped → ok、记恢复人；保护暂停的种子开始并清系统暂停标记；基线从恢复时重新开始；写审计、发通知。
// 没触发的站点回 ErrNotTripped。
func TestResume(t *testing.T) {
	e := newEnv(t)
	dl := e.dl(1)
	e.info(models.TorrentInfo{SiteName: "hdsky", TorrentID: "1", TorrentHash: ptr("aaaa"), DownloaderID: ptr(uint(1)), FreeLevel: "FREE", FreeValidity: "free_permanent"})
	dl.put(downloader.Torrent{InfoHash: "aaaa", Tracker: tracker("hdsky")})
	dl.put(downloader.Torrent{InfoHash: "bbbb", Tracker: tracker("hdsky")})
	_, err := e.g.Resume(t.Context(), "hdsky", ResumeOptions{ResumeTorrents: true})
	assert.ErrorIs(t, err, ErrNotTripped)

	e.tripBox()
	dl.remove("bbbb") // 用户在下载器里删掉了一个
	e.advance(time.Minute)
	// 开始成了的种子交给免费结束监控（cmd 接线）：一台下载器一次，下载器里没有了的不算
	resumed := map[uint][]string{}
	e.g.cfg.OnResumed = func(_ context.Context, dlID uint, hashes []string) { resumed[dlID] = append(resumed[dlID], hashes...) }
	res, err := e.g.Resume(t.Context(), "hdsky", ResumeOptions{ResumeTorrents: true, By: Actor{Channel: "telegram", User: "42"}})
	require.NoError(t, err)
	assert.Equal(t, map[uint][]string{1: {"aaaa"}}, resumed)
	assert.Equal(t, 1, res.Resumed)
	assert.Equal(t, 1, res.Gone)
	assert.Contains(t, res.Message, "已开始保护暂停的 1 个种子")
	st := e.state("hdsky")
	assert.Equal(t, models.RatioGuardOK, st.State)
	assert.Equal(t, "telegram:42", st.ResumedBy)
	require.NotNil(t, st.ResumedAt)
	_, tripped := e.g.Tripped("hdsky")
	assert.False(t, tripped)
	release, err := e.g.Hold("hdsky")
	assert.NoError(t, err)
	release()
	assert.Equal(t, downloader.TorrentDownloading, dl.state("aaaa"))
	assert.Equal(t, map[string]string{"aaaa": models.RatioGuardRowResumed, "bbbb": models.RatioGuardRowGone}, e.pausedRows("hdsky"))
	var ti models.TorrentInfo
	require.NoError(t, e.db.Where("torrent_id = ?", "1").First(&ti).Error)
	assert.False(t, ti.IsPausedBySystem)
	assert.Empty(t, ti.PauseReason)

	var audit models.ActionAudit
	require.NoError(t, e.db.Where("command = ?", "ratio_guard:resumed").First(&audit).Error)
	assert.Equal(t, "telegram:42", audit.ChannelUserID)
	notes := e.notifier.all()
	require.Len(t, notes, 2)
	n := notes[1]
	assert.Equal(t, NoticeResumed, n.Kind)
	assert.Equal(t, notes[0].EventKey, n.EventKey, "去重键是同一次触发")
	assert.Equal(t, notify.EventRatioGuardResumed, n.Event.Type)
	assert.Equal(t, "telegram:42", n.Event.Fields["resumed_by"])
	assert.Equal(t, int64(1), n.Event.Fields["resumed"])
	assert.Equal(t, int64(1), n.Event.Fields["gone"])
	assert.Equal(t, true, n.Event.Fields["resume_torrents"])

	// 基线重来：恢复后不足 6 小时，同样的增量不再触发
	e.advance(time.Hour)
	e.save("hdsky", 50*tib+512*gib, 10*tib+3000*gib)
	_, tripped = e.g.Tripped("hdsky")
	assert.False(t, tripped)
	c, _ := e.g.check("hdsky")
	assert.Contains(t, c.Skip, "6 小时")
}

// 恢复时选不恢复种子：保护暂停的种子保持暂停（kept），对账不再管它们。
func TestResume_KeepTorrents(t *testing.T) {
	e := newEnv(t)
	dl := e.dl(1)
	dl.put(downloader.Torrent{InfoHash: "aaaa", Tracker: tracker("hdsky")})
	e.tripBox()
	res, err := e.g.Resume(t.Context(), "hdsky", ResumeOptions{ResumeTorrents: false, By: Actor{Channel: "web", User: "admin"}})
	require.NoError(t, err)
	assert.Equal(t, 1, res.Kept)
	assert.Contains(t, res.Message, "保持暂停")
	assert.Equal(t, downloader.TorrentPaused, dl.state("aaaa"))
	e.g.Reconcile(t.Context())
	assert.Equal(t, models.RatioGuardRowKept, e.pausedRows("hdsky")["aaaa"])
	assert.Equal(t, downloader.TorrentPaused, dl.state("aaaa"))
}

// 重启以后：已触发的状态从库里读回来，入口照样被拦。
func TestLoad_RestoresTripped(t *testing.T) {
	e := newEnv(t)
	e.tripBox()
	g2 := e.newGuard()
	release, err := g2.Hold("hdsky")
	assert.NoError(t, err, "Load 以前当作没触发")
	release()
	require.NoError(t, g2.Load(t.Context()))
	_, err = g2.Hold("hdsky")
	assert.ErrorIs(t, err, ErrBlocked)
}

// 意图表：暂停时下载器连不上 → 行保持 pausing（或下载器整个没扫），通知写明；进程退出再启动后对账补上；
// 暂停接口回成功但种子还在下载 → 保持 pausing，对账再暂停。
// tr 一直连不上：台账连续不完整超过 6 小时以后才按读到的数据判断、触发。
func TestPause_ReconcileAfterRestart(t *testing.T) {
	e := newEnv(t)
	qb, tr := e.dl(1), e.dl(2)
	qb.put(downloader.Torrent{InfoHash: "aaaa", Tracker: tracker("hdsky")})
	tr.put(downloader.Torrent{InfoHash: "bbbb", Tracker: tracker("hdsky")})
	qb.pauseIgnored = true
	e.save("hdsky", 50*tib, 10*tib)
	e.setDown(2, true)
	e.advance(17 * time.Hour)
	e.save("hdsky", 50*tib, 10*tib+100*gib)
	e.advance(7 * time.Hour)
	e.save("hdsky", 50*tib, 10*tib+1434*gib)

	assert.Equal(t, map[string]string{"aaaa": models.RatioGuardRowPausing}, e.pausedRows("hdsky"), "读回仍在下载：保持 pausing；tr 没扫")
	notes := e.notifier.all()
	require.Len(t, notes, 1)
	assert.Contains(t, notes[0].Text, "1 个种子还没暂停成")
	assert.Contains(t, notes[0].Text, "没读到 tr")
	assert.Equal(t, "[1]", e.state("hdsky").PauseScanned)

	// 「重启」：新实例读回状态、对账
	qb.mu.Lock()
	qb.pauseIgnored = false
	qb.mu.Unlock()
	e.setDown(2, false)
	g2 := e.newGuard()
	require.NoError(t, g2.Load(t.Context()))
	g2.Reconcile(t.Context())
	assert.Equal(t, map[string]string{"aaaa": models.RatioGuardRowPaused, "bbbb": models.RatioGuardRowPaused}, e.pausedRows("hdsky"))
	assert.Equal(t, downloader.TorrentPaused, qb.state("aaaa"))
	assert.Equal(t, downloader.TorrentPaused, tr.state("bbbb"))
	assert.Equal(t, "[1,2]", e.state("hdsky").PauseScanned)
}

// 部分成功：一台下载器的暂停接口出错，另一台暂停成；出错的保持 pausing，对账时重试。
// 用户在下载器里手动开始了保护暂停的种子：记 user_resumed，不再暂停它。
func TestPause_PartialAndUserResumed(t *testing.T) {
	e := newEnv(t)
	qb, tr := e.dl(1), e.dl(2)
	qb.put(downloader.Torrent{InfoHash: "aaaa", Tracker: tracker("hdsky")})
	tr.put(downloader.Torrent{InfoHash: "bbbb", Tracker: tracker("hdsky")})
	tr.pauseErr = errors.New("502 Bad Gateway")
	e.tripBox()
	rows := e.pausedRows("hdsky")
	assert.Equal(t, models.RatioGuardRowPaused, rows["aaaa"])
	assert.Equal(t, models.RatioGuardRowPausing, rows["bbbb"])

	tr.mu.Lock()
	tr.pauseErr = nil
	tr.mu.Unlock()
	qb.setState("aaaa", downloader.TorrentDownloading) // 用户手动开始
	e.g.Reconcile(t.Context())
	rows = e.pausedRows("hdsky")
	assert.Equal(t, models.RatioGuardRowUserResumed, rows["aaaa"])
	assert.Equal(t, models.RatioGuardRowPaused, rows["bbbb"])
	assert.Equal(t, downloader.TorrentDownloading, qb.state("aaaa"), "用户开的不再暂停")

	e.g.Reconcile(t.Context())
	assert.Equal(t, downloader.TorrentDownloading, qb.state("aaaa"))

	// 恢复时 user_resumed 的不动，只开始 bbbb
	res, err := e.g.Resume(t.Context(), "hdsky", ResumeOptions{ResumeTorrents: true})
	require.NoError(t, err)
	assert.Equal(t, 1, res.Resumed)
	assert.Equal(t, models.RatioGuardRowUserResumed, e.pausedRows("hdsky")["aaaa"])
}

// 恢复写了 resuming、进程在开始种子以前退出：重启后对账把它们开始。
func TestResume_ReconcileResuming(t *testing.T) {
	e := newEnv(t)
	dl := e.dl(1)
	dl.put(downloader.Torrent{InfoHash: "aaaa", Tracker: tracker("hdsky")})
	e.tripBox()
	dl.resumeErr = errors.New("连接被重置")
	res, err := e.g.Resume(t.Context(), "hdsky", ResumeOptions{ResumeTorrents: true})
	require.NoError(t, err)
	assert.Equal(t, 1, res.Pending)
	assert.Contains(t, res.Message, "还没开始成")
	assert.Equal(t, models.RatioGuardRowResuming, e.pausedRows("hdsky")["aaaa"])

	dl.mu.Lock()
	dl.resumeErr = nil
	dl.mu.Unlock()
	g2 := e.newGuard()
	require.NoError(t, g2.Load(t.Context()))
	g2.Reconcile(context.Background())
	assert.Equal(t, models.RatioGuardRowResumed, e.pausedRows("hdsky")["aaaa"])
	assert.Equal(t, downloader.TorrentDownloading, dl.state("aaaa"))
}

// 有下载入口的站点（启用的刷流任务、RSS、等免费、订阅），去掉停用的与关掉保护的；状态接口列出各站点；保留期清理。
func TestActiveSitesStatusAndPrune(t *testing.T) {
	e := newEnv(t)
	require.NoError(t, e.db.Create(&models.BrushTask{Name: "b", Enabled: true, SiteName: "hdsky", DownloaderID: 1}).Error)
	require.NoError(t, e.db.Create(&models.BrushTask{Name: "off", Enabled: false, SiteName: "mteam", DownloaderID: 1}).Error)
	var hdtime models.SiteSetting
	require.NoError(t, e.db.Where("name = ?", "hdtime").First(&hdtime).Error)
	require.NoError(t, e.db.Create(&models.RSSSubscription{SiteID: hdtime.ID, Name: "r", URL: "https://hdtime.org/rss", IntervalMinutes: 10}).Error)
	sites, err := e.g.ActiveSites(t.Context())
	require.NoError(t, err)
	assert.Equal(t, []string{"hdsky", "hdtime"}, sites)

	require.NoError(t, e.db.Create(&models.MediaSubscription{MediaType: "movie", TMDBID: 1, Title: "x", Status: models.MediaSubActive}).Error)
	require.NoError(t, e.db.Model(&models.SiteSetting{}).Where("name = ?", "hdtime").Update("ratio_guard_disabled", true).Error)
	sites, err = e.g.ActiveSites(t.Context())
	require.NoError(t, err)
	assert.Equal(t, []string{"hdsky", "mteam"}, sites, "订阅没限定站点：全部启用的站点都算；关掉保护的去掉")

	e.tripBox()
	view, err := e.g.Status(t.Context())
	require.NoError(t, err)
	assert.Equal(t, 1, view.Tripped)
	require.NotEmpty(t, view.Sites)
	first := view.Sites[0]
	assert.Equal(t, "hdsky", first.Site)
	assert.Equal(t, models.RatioGuardTripped, first.State)
	assert.Equal(t, "计费下载异常", first.SignalLabel)
	require.NotNil(t, first.Metrics)
	assert.Len(t, first.Samples, 2)
	assert.Equal(t, 1, first.Entrances.Brush)
	assert.True(t, first.Active)
	for _, s := range view.Sites {
		if s.Site == "hdtime" {
			assert.True(t, s.Disabled)
			assert.False(t, s.Active)
		}
	}
	at, ok := e.g.LastSampleAt(t.Context(), "hdsky")
	require.True(t, ok)
	assert.Equal(t, e.clock(), at)

	e.advance(8 * 24 * time.Hour)
	require.NoError(t, e.g.Prune(t.Context()))
	var n int64
	require.NoError(t, e.db.Model(&models.RatioGuardSample{}).Count(&n).Error)
	assert.Zero(t, n)
	assert.NotZero(t, e.state("hdsky").ID, "状态不清")
}
