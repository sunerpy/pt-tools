package internal

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/sunerpy/pt-tools/models"
)

// RSS 的推送前辅种（#933）：改为辅种、在等原种子下完、同一个种子在别的下载器里时，暂存文件都留着、不加入下载器，
// 计入「暂不推送」；辅种成了（记录写成已推送）下一轮删文件；辅种进行中、在等时超过保留时长也不删，没结果了才删。
func TestRSSPushReseed(t *testing.T) {
	r := newRSSRig(t)
	feed := newFeedServer(t, "u1")
	rss := r.addRSS(feed, models.RSSConfig{Name: "free", Tag: "movie", IntervalMinutes: 10})[0]
	r.site.set("u1", freeUntil(48*time.Hour))
	f := &fakeReseeder{res: PushReseedResult{Action: PushReseedQueued, DownloaderID: 9, DownloaderName: "保种", Message: "已改为辅种：……"}}
	withReseeder(t, f)

	r.round(rss)
	require.Len(t, f.calls, 1)
	q := f.calls[0]
	assert.Equal(t, ReseedCheckAuto, q.Mode)
	assert.Equal(t, SourceKindRSS, q.Source)
	assert.Equal(t, "springsunday", q.SiteID)
	assert.NotEmpty(t, q.TorrentID)
	assert.Empty(t, r.dls["qb"].addCalls(), "改为辅种：不加入")
	assert.True(t, r.staged(rss, "u1"), "暂存文件留着")
	ti := r.record("u1")
	assert.False(t, pushedOf(ti))
	assert.Equal(t, "已改为辅种：……", ti.LastError)

	for _, a := range []PushReseedAction{PushReseedWaiting, PushReseedElsewhere} {
		f.res = PushReseedResult{Action: a, Message: string(a)}
		r.round(rss)
		assert.Empty(t, r.dls["qb"].addCalls(), a)
		assert.True(t, r.staged(rss, "u1"), a)
	}

	// 辅种进行中：超过保留时长也不删（文件的时间也旧了）
	res := r.db.DB.Model(&models.SettingsGlobal{}).Where("1 = 1").Update("retain_hours", 1)
	require.NoError(t, res.Error)
	require.Positive(t, res.RowsAffected)
	old := time.Now().Add(-3 * time.Hour)
	require.NoError(t, r.db.DB.Model(&models.TorrentInfo{}).Where("torrent_id = ?", "u1").Update("last_check_time", old).Error)
	file := filepath.Join(r.stagingDir(rss), "springsunday-u1.torrent")
	require.NoError(t, os.Chtimes(file, old, old))
	f.state = PushReseedState{Result: "active"}
	f.res = PushReseedResult{Action: PushReseedQueued, Message: "已在下载器 保种 里辅种"}
	r.push(WithRSSAttempt(t.Context(), time.Now()), rss)
	assert.True(t, r.staged(rss, "u1"), "辅种进行中不删")

	// 辅种成了：记录写成已推送，下一轮删文件，不再推
	yes := true
	require.NoError(t, r.db.DB.Model(&models.TorrentInfo{}).Where("torrent_id = ?", "u1").Updates(map[string]any{
		"is_pushed": &yes, "last_check_time": time.Now(),
	}).Error)
	f.state = PushReseedState{Result: "done"}
	calls := len(f.calls)
	r.push(WithRSSAttempt(t.Context(), time.Now()), rss)
	assert.False(t, r.staged(rss, "u1"), "已推送：删文件")
	assert.Len(t, f.calls, calls, "已推送的不再查")
	assert.Empty(t, r.dls["qb"].addCalls())
}

// 辅种没有结果了（撤回、失败）且超过保留时长：照常清理暂存文件。
func TestRSSPushReseedRetentionAfterFailure(t *testing.T) {
	r := newRSSRig(t)
	feed := newFeedServer(t, "u2")
	rss := r.addRSS(feed, models.RSSConfig{Name: "free", Tag: "movie", IntervalMinutes: 10})[0]
	r.site.set("u2", freeUntil(48*time.Hour))
	f := &fakeReseeder{res: PushReseedResult{Action: PushReseedWaiting, Message: "等原种子"}}
	withReseeder(t, f)
	r.round(rss)
	require.True(t, r.staged(rss, "u2"))
	require.NoError(t, r.db.DB.Model(&models.SettingsGlobal{}).Where("1 = 1").Update("retain_hours", 1).Error)
	old := time.Now().Add(-3 * time.Hour)
	require.NoError(t, r.db.DB.Model(&models.TorrentInfo{}).Where("torrent_id = ?", "u2").Update("last_check_time", old).Error)
	require.NoError(t, os.Chtimes(filepath.Join(r.stagingDir(rss), "springsunday-u2.torrent"), old, old))
	f.state = PushReseedState{Result: "waiting"}
	r.push(WithRSSAttempt(t.Context(), time.Now()), rss)
	assert.True(t, r.staged(rss, "u2"), "还在等：不删")
	f.state = PushReseedState{Result: "failed"}
	r.push(WithRSSAttempt(t.Context(), time.Now()), rss)
	assert.False(t, r.staged(rss, "u2"), "没有结果了：照常清理")
	assert.Empty(t, r.dls["qb"].addCalls())
}

// 推送前辅种进行中、在等原种子下完：这一轮不推（不查推送前辅种、不加入、不认领），保留时长没到也一样。数据就在目标下载器里时，
// 推送会把还在校验的新种子当成已经有了、写成已推送，辅种撤回以后这个种子就再也不下了（#933 第二轮评审）。
func TestRSSPushReseedHeldWhilePending(t *testing.T) {
	r := newRSSRig(t)
	feed := newFeedServer(t, "u3")
	rss := r.addRSS(feed, models.RSSConfig{Name: "free", Tag: "movie", IntervalMinutes: 10})[0]
	r.site.set("u3", freeUntil(48*time.Hour))
	f := &fakeReseeder{res: PushReseedResult{Action: PushReseedQueued, DownloaderID: 1, DownloaderName: "qb", Message: "已改为辅种"}}
	withReseeder(t, f)
	r.round(rss)
	require.Len(t, f.calls, 1)
	for _, st := range []PushReseedState{{Result: "active"}, {Result: "waiting"}} {
		f.state = st
		r.push(WithRSSAttempt(t.Context(), time.Now()), rss)
		assert.Len(t, f.calls, 1, "%s：不再查", st.Result)
		assert.True(t, r.staged(rss, "u3"), st.Result)
		assert.False(t, pushedOf(r.record("u3")), "%s：不写成已推送", st.Result)
	}
	assert.Empty(t, r.dls["qb"].addCalls())
	// 辅种撤回了：照常推送
	f.state, f.res = PushReseedState{Result: "failed"}, PushReseedResult{}
	r.push(WithRSSAttempt(t.Context(), time.Now()), rss)
	assert.Len(t, f.calls, 2)
	assert.Len(t, r.dls["qb"].addCalls(), 1, "撤回以后照常下载")
}

// 等完原种子以后（下完了、不在了、等到期了，后台也可能已经改成没成）文件超过了保留时长：这一轮照常推送（辅种或者照常下载），
// 不按保留时长删；等到期以后又过了一个保留时长才删（#933 第二轮评审）。
func TestRSSPushReseedAfterWaitNotSwept(t *testing.T) {
	setup := func(t *testing.T, id string) (*rssRig, models.RSSConfig, *fakeReseeder) {
		t.Helper()
		r := newRSSRig(t)
		feed := newFeedServer(t, id)
		rss := r.addRSS(feed, models.RSSConfig{Name: "free", Tag: "movie", IntervalMinutes: 10})[0]
		r.site.set(id, freeUntil(48*time.Hour))
		f := &fakeReseeder{res: PushReseedResult{Action: PushReseedWaiting, Message: "等原种子"}}
		withReseeder(t, f)
		r.round(rss)
		require.True(t, r.staged(rss, id))
		require.NoError(t, r.db.DB.Model(&models.SettingsGlobal{}).Where("1 = 1").Update("retain_hours", 1).Error)
		old := time.Now().Add(-3 * time.Hour)
		require.NoError(t, r.db.DB.Model(&models.TorrentInfo{}).Where("torrent_id = ?", id).Update("last_check_time", old).Error)
		require.NoError(t, os.Chtimes(filepath.Join(r.stagingDir(rss), "springsunday-"+id+".torrent"), old, old))
		f.res = PushReseedResult{} // 这一轮：照常推送
		return r, rss, f
	}
	recent, long := time.Now().Add(-30*time.Minute), time.Now().Add(-2*time.Hour)
	for name, st := range map[string]PushReseedState{
		"原种子好了":      {Result: "waiting", Ready: true},
		"刚等到期、改成了没成": {Result: "failed", WaitUntil: &recent},
	} {
		t.Run(name, func(t *testing.T) {
			r, rss, f := setup(t, "w1")
			f.state = st
			r.push(WithRSSAttempt(t.Context(), time.Now()), rss)
			assert.Len(t, f.calls, 2, "这一轮再查一次")
			assert.Len(t, r.dls["qb"].addCalls(), 1, "照常下载")
		})
	}
	t.Run("等到期以后又过了一个保留时长：照常清理", func(t *testing.T) {
		r, rss, f := setup(t, "w2")
		f.state = PushReseedState{Result: "failed", WaitUntil: &long}
		r.push(WithRSSAttempt(t.Context(), time.Now()), rss)
		assert.False(t, r.staged(rss, "w2"))
		assert.Empty(t, r.dls["qb"].addCalls())
	})
}

// 统一清理（清理工作目录、pt-tools clean）用同一个判断：推送前辅种还要用的暂存文件不删。
func TestStagedReseedHold(t *testing.T) {
	f := &fakeReseeder{}
	withReseeder(t, f)
	rec := &models.TorrentInfo{SiteName: "hdsky", TorrentID: "1"}
	recent := time.Now().Add(-time.Hour)
	for _, c := range []struct {
		st   PushReseedState
		want bool
	}{
		{PushReseedState{}, false},
		{PushReseedState{Result: "active"}, true},
		{PushReseedState{Result: "waiting"}, true},
		{PushReseedState{Result: "waiting", Ready: true}, true},
		{PushReseedState{Result: "failed", WaitUntil: &recent}, true},
		{PushReseedState{Result: "failed"}, false},
		{PushReseedState{Result: "done"}, false},
	} {
		f.state = c.st
		assert.Equal(t, c.want, StagedReseedHold(rec, "abc", 24), "%+v", c.st)
	}
	assert.False(t, StagedReseedHold(nil, "abc", 24))
}
