package internal

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/sunerpy/pt-tools/core"
	"github.com/sunerpy/pt-tools/models"
	"github.com/sunerpy/pt-tools/thirdpart/downloader"
)

// fastPushStart 把开始以后读回状态的间隔调短，测试不用等几秒。
func fastPushStart(t *testing.T) {
	t.Helper()
	old := pushStartChecks
	pushStartChecks = []time.Duration{0, time.Millisecond, 2 * time.Millisecond, 3 * time.Millisecond, 4 * time.Millisecond}
	t.Cleanup(func() { pushStartChecks = old })
}

// startStub 是只实现开始与读状态的下载器：states 依次是每次读回来的状态（用完以后一直是最后一个），resumeErr 是开始命令的错误。
type startStub struct {
	downloader.Downloader
	mu        sync.Mutex
	states    []downloader.Torrent
	errs      []error
	reads     int
	resumes   int
	resumeErr error
}

func (s *startStub) ResumeTorrent(string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.resumes++
	return s.resumeErr
}

func (s *startStub) GetTorrent(string) (downloader.Torrent, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	i := min(s.reads, len(s.states)-1)
	s.reads++
	var err error
	if i < len(s.errs) {
		err = s.errs[i]
	}
	return s.states[i], err
}

func torrentIn(state downloader.TorrentState) downloader.Torrent {
	return downloader.Torrent{ID: "h", State: state}
}

func TestStartAndConfirm(t *testing.T) {
	fastPushStart(t)
	allowed := func() bool { return true }

	t.Run("第一次读就在跑：只发一次", func(t *testing.T) {
		dl := &startStub{states: []downloader.Torrent{torrentIn(downloader.TorrentDownloading)}}
		out := startAndConfirm(context.Background(), dl, "h", allowed)
		assert.True(t, out.Started)
		assert.Equal(t, 1, out.Sends)
		assert.Equal(t, 1, dl.resumes)
	})
	t.Run("排队也算开始了", func(t *testing.T) {
		dl := &startStub{states: []downloader.Torrent{torrentIn(downloader.TorrentQueued)}}
		out := startAndConfirm(context.Background(), dl, "h", allowed)
		assert.True(t, out.Started)
	})
	t.Run("开始命令被跳过（还没登记进会话）：再发一次就开始了", func(t *testing.T) {
		dl := &startStub{
			states: []downloader.Torrent{{}, torrentIn(downloader.TorrentStopped), torrentIn(downloader.TorrentDownloading)},
			errs:   []error{downloader.ErrTorrentNotFound},
		}
		out := startAndConfirm(context.Background(), dl, "h", allowed)
		assert.True(t, out.Started)
		assert.False(t, out.Stopped)
		assert.Equal(t, 3, dl.resumes, "看不到任务、仍是停止各重发一次")
	})
	t.Run("一直停着：发满次数以后报没生效", func(t *testing.T) {
		dl := &startStub{states: []downloader.Torrent{torrentIn(downloader.TorrentPaused)}}
		out := startAndConfirm(context.Background(), dl, "h", allowed)
		assert.False(t, out.Started)
		assert.True(t, out.Stopped)
		assert.Equal(t, pushStartMaxSends, dl.resumes)
		assert.Equal(t, pushStartNotTakenMessage, startFailureMessage(out))
	})
	t.Run("到了计划暂停的时刻不再发", func(t *testing.T) {
		dl := &startStub{states: []downloader.Torrent{torrentIn(downloader.TorrentStopped)}}
		out := startAndConfirm(context.Background(), dl, "h", func() bool { return false })
		assert.True(t, out.PauseDue)
		assert.Equal(t, 1, dl.resumes)
		assert.Equal(t, pauseDueMessage, startFailureMessage(out))
	})
	t.Run("已经下过东西的停着任务不替用户再开始", func(t *testing.T) {
		stopped := torrentIn(downloader.TorrentStopped)
		stopped.TotalDownloaded = 1024
		dl := &startStub{states: []downloader.Torrent{stopped}}
		out := startAndConfirm(context.Background(), dl, "h", allowed)
		assert.True(t, out.Stopped)
		assert.Equal(t, 1, dl.resumes)
	})
	t.Run("校验中不重发，最后看不出结果时不算失败", func(t *testing.T) {
		dl := &startStub{states: []downloader.Torrent{torrentIn(downloader.TorrentChecking)}}
		out := startAndConfirm(context.Background(), dl, "h", allowed)
		assert.False(t, out.Started)
		assert.False(t, out.Stopped)
		assert.Equal(t, 1, dl.resumes)
		assert.Empty(t, startFailureMessage(out))
	})
	t.Run("读状态出错不重发", func(t *testing.T) {
		boom := errors.New("connection reset")
		dl := &startStub{states: []downloader.Torrent{{}}, errs: []error{boom, boom, boom, boom, boom}}
		out := startAndConfirm(context.Background(), dl, "h", allowed)
		assert.False(t, out.Stopped)
		assert.Equal(t, 1, dl.resumes)
	})
	t.Run("第一次开始命令就报错", func(t *testing.T) {
		dl := &startStub{states: []downloader.Torrent{torrentIn(downloader.TorrentPaused)}, resumeErr: errors.New("403")}
		out := startAndConfirm(context.Background(), dl, "h", allowed)
		require.Error(t, out.Err)
		assert.Contains(t, startFailureMessage(out), "开始下载失败: 403")
		assert.Zero(t, dl.reads)
	})
	t.Run("取消时马上停下", func(t *testing.T) {
		old := pushStartChecks
		pushStartChecks = []time.Duration{0, time.Hour}
		t.Cleanup(func() { pushStartChecks = old })
		ctx, cancel := context.WithCancel(context.Background())
		dl := &startStub{states: []downloader.Torrent{torrentIn(downloader.TorrentPaused)}}
		done := make(chan pushStartOutcome, 1)
		go func() { done <- startAndConfirm(ctx, dl, "h", allowed) }()
		time.Sleep(10 * time.Millisecond)
		cancel()
		select {
		case <-done:
		case <-time.After(5 * time.Second):
			t.Fatal("取消以后没有停下")
		}
	})
}

// #1000：开了「免费结束暂停」的推送暂停加入、记账以后开始。开始命令落空（种子还没登记进下载器的会话）时重发；
// 一直不生效时报 pushed_paused、原因写进记录，不再显示成正常推送。
func TestPush_StartConfirm(t *testing.T) {
	fastPushStart(t)
	push := func(t *testing.T, r *rssRig, id string) *PushTorrentResult {
		t.Helper()
		now := time.Now()
		res, err := PushTorrentToDownloader(context.Background(), PushTorrentRequest{
			SiteID: "springsunday", TorrentID: id, TorrentData: roundTorrentBytes(id), DownloaderID: r.dlID("qb"),
			Policy:   AdmissionPolicy{PauseOnFreeEnd: true, SourceKind: SourceKindManual, AttemptStart: now},
			Snapshot: untilSnap(now, now.Add(3*time.Hour)),
		})
		require.NoError(t, err)
		return res
	}

	t.Run("第一次开始命令落空，重发以后开始了", func(t *testing.T) {
		r := pushRig(t)
		r.dls["qb"].lostStarts = 1
		res := push(t, r, "sc1")
		assert.Equal(t, PushStatusPushed, res.Status)
		assert.Len(t, r.dls["qb"].resumeCalls(), 2)
		assert.Empty(t, r.record("sc1").LastError)
	})
	t.Run("一直不开始：pushed_paused，原因写进记录", func(t *testing.T) {
		r := pushRig(t)
		r.dls["qb"].neverStart = true
		res := push(t, r, "sc2")
		assert.True(t, res.Success, "种子已经加进下载器")
		assert.Equal(t, PushStatusPushedPaused, res.Status)
		assert.Equal(t, pushStartNotTakenMessage, res.Message)
		assert.Len(t, r.dls["qb"].resumeCalls(), pushStartMaxSends)
		ti := r.record("sc2")
		assert.Equal(t, pushStartNotTakenMessage, ti.LastError)
		require.NotNil(t, ti.PausePlannedAt, "免费结束监控照常登记")
	})
	t.Run("确认期间放开了全局推送锁", func(t *testing.T) {
		r := pushRig(t)
		require.NoError(t, core.NewConfigStore(r.db).SaveGlobalSettings(models.SettingsGlobal{
			DownloadDir: r.base, DefaultIntervalMinutes: 10, CleanupDiskProtect: true, CleanupMinDiskSpaceGB: 1,
		}))
		var reads, lockedDuringRead int
		r.dls["qb"].onGetTorrent = func() {
			reads++
			if PushMutex().TryLock() {
				PushMutex().Unlock()
			} else {
				lockedDuringRead++
			}
		}
		res := push(t, r, "sc3")
		assert.Equal(t, PushStatusPushed, res.Status)
		require.Positive(t, reads, "开始以后读回了状态")
		assert.Zero(t, lockedDuringRead, "读状态时全局推送锁已经放开，别的推送不用等")
		assert.True(t, PushMutex().TryLock(), "推送返回以后锁也放开了")
		PushMutex().Unlock()
	})
}
