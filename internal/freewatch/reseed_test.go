package freewatch

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	ptinternal "github.com/sunerpy/pt-tools/internal"
	"github.com/sunerpy/pt-tools/models"
	v2 "github.com/sunerpy/pt-tools/site/v2"
)

// withReseedState 换上假的辅种状态：按 state 回，记下问了哪些种子。
func withReseedState(e *env, state *ptinternal.PushReseedState) *[]ptinternal.PushReseedKey {
	var asked []ptinternal.PushReseedKey
	e.svc.cfg.ReseedState = func(_ context.Context, k ptinternal.PushReseedKey) ptinternal.PushReseedState {
		asked = append(asked, k)
		return *state
	}
	return &asked
}

// 推送前辅种（#933）：免费了、推送改为辅种（或在等原种子下完）时记下哈希、过一会儿再看；辅种进行中不读站点、不下种子文件；
// 辅种成了按已推送结束，照常通知（下载器写辅种所在的那台）。推送请求要求查推送前辅种。
func TestFreeWatchReseedQueued(t *testing.T) {
	e := newEnv(t)
	st := ptinternal.PushReseedState{}
	asked := withReseedState(e, &st)
	w := e.create("1", nil)
	e.setSnap("1", v2.DiscountFree, v2.FreeUntil, 24*time.Hour)
	e.pushRes = &ptinternal.PushTorrentResult{
		Status: ptinternal.PushStatusReseedQueued, TorrentHash: "ABCDEF", Message: "已改为辅种：下载器 保种 里有……",
		Reseed: &ptinternal.PushReseedResult{Action: ptinternal.PushReseedQueued, DownloaderID: 9, DownloaderName: "保种"},
	}
	e.svc.RunOnce(e.ctx)
	require.Len(t, e.pushes, 1)
	assert.Equal(t, ptinternal.ReseedCheckAuto, e.pushes[0].ReseedCheck)
	row := e.row(w.ID)
	assert.Equal(t, models.FreeWatchWatching, row.Status)
	assert.Equal(t, "abcdef", row.InfoHash, "记下哈希")
	assert.Equal(t, "已改为辅种：下载器 保种 里有……", row.Message)
	require.NotNil(t, row.NextCheckAt)
	assert.Empty(t, e.kinds(), "改为辅种时不通知")

	// 辅种进行中：不读站点、不推送
	reads, pushes := e.reads, len(e.pushes)
	st = ptinternal.PushReseedState{Result: "active", Message: "已在下载器 保种 里辅种（任务 3）"}
	e.advance(time.Hour)
	assert.Zero(t, e.svc.RunOnce(e.ctx), "不花读详情的配额")
	assert.Equal(t, reads, e.reads)
	assert.Len(t, e.pushes, pushes)
	assert.Equal(t, models.FreeWatchWatching, e.row(w.ID).Status)
	require.NotEmpty(t, *asked)
	assert.Equal(t, ptinternal.PushReseedKey{Site: "hdtime", Hash: "abcdef", TorrentID: "1"}, (*asked)[len(*asked)-1])

	// 在等原种子下完（还没好）：同样不读站点
	st = ptinternal.PushReseedState{Result: "waiting"}
	e.advance(time.Hour)
	e.svc.RunOnce(e.ctx)
	assert.Equal(t, reads, e.reads)

	// 辅种成了：按已推送结束，发「等到免费了，已推送」
	st = ptinternal.PushReseedState{Result: "done", DownloaderName: "保种"}
	e.advance(time.Hour)
	e.svc.RunOnce(e.ctx)
	row = e.row(w.ID)
	assert.Equal(t, models.FreeWatchPushed, row.Status)
	assert.Equal(t, models.FreeWatchEndPushed, row.EndReason)
	assert.Equal(t, "已在下载器 保种 里辅种，不用再下", row.Message)
	assert.Equal(t, reads, e.reads)
	require.Equal(t, []string{"pushed:1"}, e.kinds())
	assert.Equal(t, "保种", e.msgs[0].Downloader)
}

// 辅种没成（撤回、失败）或等的原种子好了：照常读站点再推一次。
func TestFreeWatchReseedRetryAfterFailure(t *testing.T) {
	e := newEnv(t)
	st := ptinternal.PushReseedState{}
	withReseedState(e, &st)
	w := e.create("1", nil)
	e.setSnap("1", v2.DiscountFree, v2.FreeUntil, 24*time.Hour)
	e.pushRes = &ptinternal.PushTorrentResult{Status: ptinternal.PushStatusReseedWaiting, TorrentHash: "abcdef", Message: "等原种子下完"}
	e.svc.RunOnce(e.ctx)
	reads := e.reads
	for _, s := range []ptinternal.PushReseedState{{Result: "failed"}, {Result: "waiting", Ready: true}} {
		st = s
		e.pushRes = nil
		e.advance(time.Hour)
		require.NoError(t, e.db.Model(&models.FreeWatch{}).Where("id = ?", w.ID).Updates(map[string]any{
			"status": models.FreeWatchWatching, "next_check_at": e.Now(),
		}).Error)
		e.svc.RunOnce(e.ctx)
		assert.Greater(t, e.reads, reads, s.Result)
		reads = e.reads
	}
	assert.Equal(t, models.FreeWatchPushed, e.row(w.ID).Status)
}

// 同一个种子已经在别的下载器里：按已从别处下载结束，说明写明在哪台。
func TestFreeWatchReseedElsewhere(t *testing.T) {
	e := newEnv(t)
	withReseedState(e, &ptinternal.PushReseedState{})
	w := e.create("1", nil)
	e.setSnap("1", v2.DiscountFree, v2.FreeUntil, 24*time.Hour)
	e.pushRes = &ptinternal.PushTorrentResult{
		Success: true, Skipped: true, Status: ptinternal.PushStatusSkippedElsewhere, TorrentHash: "abcdef",
		Message: "同一个种子已经在下载器 保种 里，没有再推",
	}
	e.svc.RunOnce(e.ctx)
	row := e.row(w.ID)
	assert.Equal(t, models.FreeWatchPushed, row.Status)
	assert.Equal(t, models.FreeWatchEndElsewhere, row.EndReason)
	assert.Equal(t, "同一个种子已经在下载器 保种 里，没有再推", row.Message)
}

// 到期：辅种还没有结果时不判到期；辅种成了按已推送结束。
func TestFreeWatchReseedAtExpiry(t *testing.T) {
	e := newEnv(t)
	st := ptinternal.PushReseedState{}
	withReseedState(e, &st)
	w := e.create("1", func(in *CreateInput) { in.Days = 1 })
	require.NoError(t, e.db.Model(&models.FreeWatch{}).Where("id = ?", w.ID).Update("info_hash", strings.Repeat("ab", 20)).Error)
	st = ptinternal.PushReseedState{Result: "active"}
	e.advance(25 * time.Hour)
	e.svc.RunOnce(e.ctx)
	assert.Equal(t, models.FreeWatchWatching, e.row(w.ID).Status, "辅种进行中不判到期")
	assert.Empty(t, e.kinds())
	st = ptinternal.PushReseedState{Result: "done", DownloaderName: "保种"}
	e.svc.RunOnce(e.ctx)
	row := e.row(w.ID)
	assert.Equal(t, models.FreeWatchPushed, row.Status)
	assert.Equal(t, models.FreeWatchEndPushed, row.EndReason)
	assert.Equal(t, []string{"pushed:1"}, e.kinds())

	// 没有哈希的照常到期，不问辅种
	f := newEnv(t)
	asked := withReseedState(f, &ptinternal.PushReseedState{Result: "active"})
	x := f.create("2", func(in *CreateInput) { in.Days = 1 })
	f.advance(25 * time.Hour)
	f.svc.RunOnce(f.ctx)
	assert.Equal(t, models.FreeWatchExpired, f.row(x.ID).Status)
	assert.Empty(t, *asked)
}
