package reseed

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	ptinternal "github.com/sunerpy/pt-tools/internal"
	"github.com/sunerpy/pt-tools/models"
	"github.com/sunerpy/pt-tools/thirdpart/downloader"
)

// 建辅种任务以前在删除锁里确认原种子还在（自动删种在这把锁里重读进行中的辅种任务，两边一个接一个）：
// 原种子还在时照常建；核对完以后原种子被删了、问不了下载器时这次不建，过一段时间再试。
func TestRunChecksSourceUnderRemovalLock(t *testing.T) {
	cases := []struct {
		name    string
		mod     func(e *env)
		created int
		msg     string
	}{
		{name: "原种子还在", mod: func(*env) {}, created: 1},
		{name: "核对完以后被删了", mod: func(e *env) {
			e.dl.beforeCheck = func() { e.dl.torrents = e.dl.torrents[1:] }
		}, msg: "原种子已经不在下载器里了，没有建辅种任务"},
		{name: "问不了下载器", mod: func(e *env) { e.dl.checkErr = errors.New("boom") }, msg: "建辅种任务失败: 确认原种子还在下载器里失败: boom"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			e := newEnv(t)
			e.enable(nil)
			good := e.candidate("11", map[string]int64{"a.mkv": 100, "sub/b.srt": 1})
			e.setResults(map[string]any{"sid": 1, "torrent_id": 11, "info_hash": good})
			tc.mod(e)

			res, err := e.svc.Run(context.Background(), RunOptions{})
			require.NoError(t, err)
			assert.Equal(t, tc.created, res.Created)
			assert.Equal(t, 1, e.dl.checks)
			assert.Equal(t, 1, e.dl.lockedChecks, "在删除锁里问")
			recs := e.records(RecordFilter{})
			require.Len(t, recs, 1)
			var jobs int64
			require.NoError(t, e.db.Model(&models.TorrentTransferJob{}).Count(&jobs).Error)
			assert.EqualValues(t, tc.created, jobs)
			if tc.created == 1 {
				assert.Equal(t, models.ReseedQueued, recs[0].State)
				return
			}
			assert.Equal(t, models.ReseedFailed, recs[0].State)
			assert.Equal(t, tc.msg, recs[0].Message)
			assert.True(t, recs[0].Retryable, "过一段时间再试")
		})
	}
}

// 推送前辅种查完候选以后原种子被删了：不建任务、不写记录，照常推送；问不了下载器时这次推送报错（下一次再试）。
func TestPushReseedSourceGoneBeforeEnqueue(t *testing.T) {
	setup := func(t *testing.T, onFiles func(f *pushDLFake)) *pushEnv {
		p := newPushEnv(t)
		p.dls[2].add("aaaa", "Movie", onDisk("Movie"), 1, downloader.TorrentSeeding)
		f := p.dls[2]
		f.onFiles = func() { onFiles(f) }
		return p
	}
	jobs := func(p *pushEnv) int64 {
		var n int64
		require.NoError(t, p.db.Model(&models.TorrentTransferJob{}).Where("kind = ?", models.JobKindReseed).Count(&n).Error)
		return n
	}

	p := setup(t, func(f *pushDLFake) {
		f.mu.Lock()
		f.torrents = nil
		f.mu.Unlock()
	})
	res := p.check(p.query())
	assert.Equal(t, ptinternal.PushReseedNone, res.Action, res.Message)
	assert.Zero(t, p.record().ID, "不写记录")
	assert.Zero(t, jobs(p), "不建辅种任务")

	p = setup(t, func(f *pushDLFake) {
		f.mu.Lock()
		f.existsErr = errors.New("boom")
		f.mu.Unlock()
	})
	_, err := p.svc.CheckPushReseed(p.ctx, p.query())
	assert.ErrorContains(t, err, "确认原种子还在下载器里失败: boom")
	assert.Zero(t, jobs(p))
}
