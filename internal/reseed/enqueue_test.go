package reseed

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	ptinternal "github.com/sunerpy/pt-tools/internal"
	"github.com/sunerpy/pt-tools/models"
	"github.com/sunerpy/pt-tools/thirdpart/downloader"
)

// jobCreateLocks 记下每次建辅种任务（写 torrent_transfer_jobs）时删除锁是不是拿着：建任务要和确认原种子还在一起，
// 都在删除锁里（自动删种在锁里重读进行中的辅种任务）。
func jobCreateLocks(t *testing.T, db *gorm.DB) func() []bool {
	t.Helper()
	var mu sync.Mutex
	var seen []bool
	name := "test:removal-lock:" + t.Name()
	require.NoError(t, db.Callback().Create().Before("gorm:create").Register(name, func(tx *gorm.DB) {
		if tx.Statement.Table != "torrent_transfer_jobs" {
			return
		}
		held := !ptinternal.RemovalMutex().TryLock()
		if !held {
			ptinternal.RemovalMutex().Unlock()
		}
		mu.Lock()
		seen = append(seen, held)
		mu.Unlock()
	}))
	t.Cleanup(func() { _ = db.Callback().Create().Remove(name) })
	return func() []bool {
		mu.Lock()
		defer mu.Unlock()
		return append([]bool(nil), seen...)
	}
}

// 建辅种任务以前在删除锁里确认原种子还在（自动删种在这把锁里重读进行中的辅种任务，两边一个接一个），任务也在锁里建：
// 原种子还在时照常建；核对完以后原种子被删了、问不了下载器时这次不建、不写记录（名额照占），以后的轮次照常再试。
func TestRunChecksSourceUnderRemovalLock(t *testing.T) {
	cases := []struct {
		name    string
		mod     func(e *env)
		created int
		skip    string
		step    string
	}{
		{name: "原种子还在", mod: func(*env) {}, created: 1},
		{name: "核对完以后被删了", mod: func(e *env) {
			e.dl.beforeCheck = func(string) { e.dl.torrents = e.dl.torrents[1:] }
		}, skip: SkipSourceGone, step: "原种子已经不在下载器里了"},
		{name: "问不了下载器", mod: func(e *env) { e.dl.checkErr = errors.New("boom") }, skip: SkipSourceUnknown, step: "确认不了原种子还在下载器里: boom"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			e := newEnv(t)
			locks := jobCreateLocks(t, e.db)
			e.enable(nil)
			good := e.candidate("11", map[string]int64{"a.mkv": 100, "sub/b.srt": 1})
			e.setResults(map[string]any{"sid": 1, "torrent_id": 11, "info_hash": good})
			orig := append([]downloader.Torrent(nil), e.dl.torrents...)
			tc.mod(e)

			res, err := e.svc.Run(context.Background(), RunOptions{})
			require.NoError(t, err)
			assert.Equal(t, tc.created, res.Created)
			assert.Equal(t, 1, e.dl.checks)
			assert.Equal(t, 1, e.dl.lockedChecks, "在删除锁里问")
			recs := e.records(RecordFilter{})
			if tc.created == 1 {
				require.Len(t, recs, 1)
				assert.Equal(t, models.ReseedQueued, recs[0].State)
				assert.Equal(t, []bool{true}, locks(), "任务也在删除锁里建")
				return
			}
			assert.Empty(t, recs, "不写记录：以后的轮次照常再试")
			assert.Empty(t, locks(), "没建任务")
			assert.Equal(t, 1, res.Skipped[tc.skip])
			assert.Zero(t, res.Failed)
			var att models.ReseedAttempt
			require.NoError(t, e.db.First(&att).Error)
			assert.Equal(t, models.ReseedAttemptActive, att.Outcome, "名额照占，统计里算跳过")
			assert.Contains(t, att.Message, tc.step)

			// 下一轮（原种子回来了、下载器好了）照常再试
			e.dl.checkErr = nil
			e.dl.torrents = orig
			e.now = e.now.Add(time.Hour)
			res, err = e.svc.Run(context.Background(), RunOptions{})
			require.NoError(t, err)
			assert.Equal(t, 1, res.Created)
		})
	}
}

// 核对完以后原种子被删了：这一轮另一个文件相同的原种子还可以拿同一个候选去辅种（不记成已经有、已经试过）。
func TestRunSourceGoneTriesOtherSource(t *testing.T) {
	e := newEnv(t)
	e.enable(nil)
	good := e.candidate("11", map[string]int64{"a.mkv": 100, "sub/b.srt": 1})
	// 另一个下完的种子 B：和原种子文件相同、放在同一个位置（例如别的站点的辅种）
	_, other := torrentWith(t, "Movie", map[string]int64{"a.mkv": 100, "sub/b.srt": 1}, "other")
	src := e.dl.torrents[0]
	b := src
	b.ID, b.InfoHash = other, other
	e.dl.torrents = append(e.dl.torrents, b)
	e.dl.files[other] = e.dl.files[src.ID]
	cand := map[string]any{"torrent": []map[string]any{{"sid": 1, "torrent_id": 11, "info_hash": good}}}
	e.iyuu.results[e.srcHash], e.iyuu.results[other] = cand, cand
	var gone string
	e.dl.beforeCheck = func(h string) {
		gone = h
		e.dl.torrents = slicesWithout(e.dl.torrents, h)
	}

	res, err := e.svc.Run(context.Background(), RunOptions{})
	require.NoError(t, err)
	assert.Equal(t, 1, res.Created, "换另一个原种子建成了")
	assert.Equal(t, 1, res.Skipped[SkipSourceGone])
	assert.Zero(t, res.Skipped[SkipExists])
	recs := e.records(RecordFilter{})
	require.Len(t, recs, 1)
	assert.NotEqual(t, gone, recs[0].SourceHash)
	assert.Equal(t, 2, e.site.downloads["11"], "种子文件下了两次")
}

func slicesWithout(ts []downloader.Torrent, hash string) []downloader.Torrent {
	var out []downloader.Torrent
	for _, t := range ts {
		if !strings.EqualFold(t.InfoHash, hash) {
			out = append(out, t)
		}
	}
	return out
}

// 等删除锁看时限：别的删除一直拿着锁时，等到时限就不建任务（不会等过一轮的时限再报错）；问下载器也有时限。
func TestEnqueueHeldTimeouts(t *testing.T) {
	e := newEnv(t)
	job := func() *models.TorrentTransferJob {
		return &models.TorrentTransferJob{TargetDownloaderID: 1, InfoHash: "abcd", TorrentData: []byte("x")}
	}

	ptinternal.RemovalMutex().Lock()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Millisecond)
	err := e.svc.enqueueHeld(ctx, e.dl, e.srcHash, job(), nil)
	cancel()
	ptinternal.RemovalMutex().Unlock()
	assert.ErrorIs(t, err, errSourceUnknown)
	assert.ErrorContains(t, err, "等删除锁超时")
	assert.Zero(t, e.dl.checks, "没拿到锁就不问")

	old := sourceCheckTimeout
	sourceCheckTimeout = 30 * time.Millisecond
	t.Cleanup(func() { sourceCheckTimeout = old })
	block := make(chan struct{})
	t.Cleanup(func() { close(block) })
	slow := &pushDLFake{existsBlock: block}
	err = e.svc.enqueueHeld(context.Background(), slow, e.srcHash, job(), nil)
	assert.ErrorIs(t, err, errSourceUnknown)
	assert.ErrorContains(t, err, "等下载器超时")
	assert.Eventually(t, func() bool {
		if ptinternal.RemovalMutex().TryLock() {
			ptinternal.RemovalMutex().Unlock()
			return true
		}
		return false
	}, time.Second, time.Millisecond, "问不出来也放锁")
	var n int64
	require.NoError(t, e.db.Model(&models.TorrentTransferJob{}).Count(&n).Error)
	assert.Zero(t, n)
}

// 推送前辅种查完候选以后原种子被删了：去掉它再找一次，还有文件相同的种子就拿它辅种（任务在删除锁里建）；
// 没有了就不建任务、不写记录，照常推送。问不了下载器时也照常推送。
func TestPushReseedSourceGoneBeforeEnqueue(t *testing.T) {
	jobs := func(p *pushEnv) int64 {
		var n int64
		require.NoError(t, p.db.Model(&models.TorrentTransferJob{}).Where("kind = ?", models.JobKindReseed).Count(&n).Error)
		return n
	}
	// goneOnCheck 让第一次问原种子在不在时，它刚好被删掉
	goneOnCheck := func(f *pushDLFake) *string {
		var gone string
		f.beforeExists = func(h string) {
			f.mu.Lock()
			defer f.mu.Unlock()
			if gone != "" {
				return
			}
			gone = h
			f.torrents = slicesWithout(f.torrents, h)
		}
		return &gone
	}

	p := newPushEnv(t)
	locks := jobCreateLocks(t, p.db)
	p.dls[2].add("aaaa", "Movie", onDisk("Movie"), 1, downloader.TorrentSeeding)
	p.dls[2].add("bbbb", "Movie", onDisk("Movie"), 1, downloader.TorrentSeeding)
	gone := goneOnCheck(p.dls[2])
	res := p.check(p.query())
	require.Equal(t, ptinternal.PushReseedQueued, res.Action, res.Message)
	rec := p.record()
	assert.NotEqual(t, *gone, rec.SourceHash, "换了另一个原种子")
	assert.Contains(t, []string{"aaaa", "bbbb"}, rec.SourceHash)
	assert.Equal(t, []bool{true}, locks(), "任务在删除锁里建")

	p = newPushEnv(t)
	p.dls[2].add("aaaa", "Movie", onDisk("Movie"), 1, downloader.TorrentSeeding)
	goneOnCheck(p.dls[2])
	res = p.check(p.query())
	assert.Equal(t, ptinternal.PushReseedNone, res.Action)
	assert.Equal(t, "下载器 保种 里的「Movie」刚删掉了，这次没有改为辅种", res.Message)
	assert.Zero(t, p.record().ID, "不写记录")
	assert.Zero(t, jobs(p), "不建辅种任务")

	p = newPushEnv(t)
	p.dls[2].add("aaaa", "Movie", onDisk("Movie"), 1, downloader.TorrentSeeding)
	p.dls[2].existsErr = errors.New("boom")
	res = p.check(p.query())
	assert.Equal(t, ptinternal.PushReseedNone, res.Action, "照常推送，不报错")
	assert.Contains(t, res.Message, "确认不了下载器 保种 里还有「Movie」")
	assert.Contains(t, res.Message, "boom")
	assert.Zero(t, jobs(p))
}

// 网页上选了改为辅种（Force），弹窗里的原种子在建任务时刚被删、或者问不了：不推，写明原因。
func TestPushReseedForceSourceGoneAtEnqueue(t *testing.T) {
	cases := []struct {
		name string
		mod  func(f *pushDLFake)
		want string
	}{
		{"刚被删", func(f *pushDLFake) {
			f.beforeExists = func(h string) {
				if h != "aaaa" {
					return
				}
				f.mu.Lock()
				f.torrents = slicesWithout(f.torrents, h)
				f.mu.Unlock()
			}
		}, "下载器 保种 里已经没有弹窗里的那个种子，这次没有推送；可以再推一次重新找"},
		{"问不了", func(f *pushDLFake) {
			f.beforeExists = func(h string) {
				if h != "aaaa" {
					return
				}
				f.mu.Lock()
				f.existsErr = errors.New("boom")
				f.mu.Unlock()
			}
		}, "确认不了下载器 保种 里还有「Movie」"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			p := newPushEnv(t)
			p.dls[2].add("aaaa", "Movie", onDisk("Movie"), 1, downloader.TorrentSeeding)
			tc.mod(p.dls[2])
			q := p.query()
			q.Mode, q.Chosen = ptinternal.ReseedCheckForce, &ptinternal.PushReseedSource{DownloaderID: 2, Hash: "aaaa"}
			res := p.check(q)
			assert.Equal(t, ptinternal.PushReseedNone, res.Action)
			assert.Contains(t, res.Message, tc.want)
			var n int64
			require.NoError(t, p.db.Model(&models.TorrentTransferJob{}).Count(&n).Error)
			assert.Zero(t, n)
		})
	}
}
