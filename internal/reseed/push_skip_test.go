package reseed

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	ptinternal "github.com/sunerpy/pt-tools/internal"
	"github.com/sunerpy/pt-tools/models"
	"github.com/sunerpy/pt-tools/thirdpart/downloader"
)

// brushEnv 是选了刷流来源的推送前辅种环境；skipQuery 是刷流的查询（只查不辅种）。
func brushEnv(t *testing.T) *pushEnv {
	t.Helper()
	p := newPushEnv(t)
	src := []string{ptinternal.SourceKindRSS, ptinternal.SourceKindBrush}
	_, err := p.svc.SaveSettings(p.ctx, SettingsUpdate{PushSources: &src})
	require.NoError(t, err)
	return p
}

func (p *pushEnv) skipQuery() ptinternal.PushReseedQuery {
	q := p.query()
	q.Mode, q.Source = ptinternal.ReseedCheckSkip, ptinternal.SourceKindBrush
	return q
}

// 只查不辅种（刷流，#933 P2）：下载器里有文件完全相同的种子（下完没下完都算）、已有进行中的辅种任务时不收，
// 不建任务、不写记录；别的入口在等的记录不动；没选刷流时不查。
func TestPushReseedSkipMode(t *testing.T) {
	p := brushEnv(t)
	p.dls[2].add("aaaa", "Movie", onDisk("Movie"), 1, downloader.TorrentSeeding)
	res := p.check(p.skipQuery())
	assert.Equal(t, ptinternal.PushReseedSameData, res.Action)
	assert.Equal(t, uint(2), res.DownloaderID)
	assert.Equal(t, "下载器 保种 里已有文件完全相同的种子「Movie」，不收", res.Message)
	assert.Zero(t, p.record().ID, "不写辅种记录")
	var jobs int64
	require.NoError(t, p.db.Model(&models.TorrentTransferJob{}).Count(&jobs).Error)
	assert.Zero(t, jobs, "不建任务")

	// 目标下载器里有相同数据也不收（刷流不在自己的下载器里存两份）
	t1 := brushEnv(t)
	t1.dls[1].add("aaaa", "Movie", onDisk("Movie"), 1, downloader.TorrentSeeding)
	assert.Equal(t, ptinternal.PushReseedSameData, t1.check(t1.skipQuery()).Action)

	// 还在下载：同样不收
	d := brushEnv(t)
	d.dls[2].add("aaaa", "Movie", onDisk("Movie"), 0.4, downloader.TorrentDownloading)
	res = d.check(d.skipQuery())
	assert.Equal(t, ptinternal.PushReseedSameData, res.Action)
	assert.Equal(t, "下载器 保种 里有文件完全相同、还在下载的种子「Movie」，不收", res.Message)

	// RSS 在等原种子：刷流不动这条记录（原种子暂停以后不算相同数据，照常推送）
	w := brushEnv(t)
	w.dls[2].add("aaaa", "Movie", onDisk("Movie"), 0.4, downloader.TorrentDownloading)
	require.Equal(t, ptinternal.PushReseedWaiting, w.check(w.query()).Action)
	w.expire()
	w.dls[2].set("aaaa", func(t *downloader.Torrent, _ []downloader.TorrentFile) { t.State = downloader.TorrentPaused })
	assert.Equal(t, ptinternal.PushReseedNone, w.check(w.skipQuery()).Action)
	assert.Equal(t, models.ReseedWaiting, w.record().State, "不动 RSS 在等的记录")

	// 已有进行中的辅种任务：不收，不说成「已改为辅种」
	a := brushEnv(t)
	a.dls[2].add("aaaa", "Movie", onDisk("Movie"), 1, downloader.TorrentSeeding)
	require.Equal(t, ptinternal.PushReseedQueued, a.check(a.query()).Action)
	res = a.check(a.skipQuery())
	assert.Equal(t, ptinternal.PushReseedSameData, res.Action)
	assert.Contains(t, res.Message, "已在下载器 保种 里辅种（任务 ")
	assert.Contains(t, res.Message, "），不收")

	// 别处有同一个种子：不推（同推送前辅种）
	e := brushEnv(t)
	e.dls[2].add(e.hash, "Movie", onDisk("Movie"), 1, downloader.TorrentSeeding)
	assert.Equal(t, ptinternal.PushReseedElsewhere, e.check(e.skipQuery()).Action)

	// 没选刷流：不查
	n := newPushEnv(t)
	n.dls[2].add("aaaa", "Movie", onDisk("Movie"), 1, downloader.TorrentSeeding)
	assert.Equal(t, ptinternal.PushReseedNone, n.check(n.skipQuery()).Action)
	assert.Zero(t, n.dls[2].lists, "没选时不读下载器")
}

// 这个种子以前改为辅种没成（撤回、取消、核对没过）：自动的入口照常推送、不再找原种子；只查不辅种（刷流）照样看同一个种子在
// 不在别处（在就不收），不再找文件相同的种子（多半也对不上，#933 刷流评审）。
func TestPushReseedSkipAfterEndedRecord(t *testing.T) {
	for _, st := range []string{models.ReseedRolledBack, models.ReseedCanceled, models.ReseedFailed} {
		p := brushEnv(t)
		require.NoError(t, p.db.Create(&models.ReseedRecord{InfoHash: p.hash, SiteName: "hdsky", TorrentID: "77", State: st}).Error)
		p.dls[2].add(p.hash, "Movie", onDisk("Movie"), 0.3, downloader.TorrentDownloading)
		assert.Equal(t, ptinternal.PushReseedElsewhere, p.check(p.skipQuery()).Action, st)
		assert.Equal(t, ptinternal.PushReseedNone, p.check(p.query()).Action, "自动的入口照旧不再找："+st)

		f := brushEnv(t)
		require.NoError(t, f.db.Create(&models.ReseedRecord{InfoHash: f.hash, SiteName: "hdsky", TorrentID: "77", State: st}).Error)
		f.dls[2].add("aaaa", "Movie", onDisk("Movie"), 1, downloader.TorrentSeeding)
		assert.Equal(t, ptinternal.PushReseedNone, f.check(f.skipQuery()).Action, "不再找文件相同的种子："+st)
	}
}
