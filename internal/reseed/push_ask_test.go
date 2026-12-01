package reseed

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	ptinternal "github.com/sunerpy/pt-tools/internal"
	"github.com/sunerpy/pt-tools/models"
	"github.com/sunerpy/pt-tools/thirdpart/downloader"
)

// manualEnv 是选了手动推送来源的推送前辅种环境。
func manualEnv(t *testing.T) *pushEnv {
	t.Helper()
	p := newPushEnv(t)
	src := []string{ptinternal.SourceKindRSS, ptinternal.SourceKindManual}
	_, err := p.svc.SaveSettings(p.ctx, SettingsUpdate{PushSources: &src})
	require.NoError(t, err)
	return p
}

func (p *pushEnv) modeQuery(mode ptinternal.ReseedCheckMode) ptinternal.PushReseedQuery {
	q := p.query()
	q.Mode, q.Source = mode, ptinternal.SourceKindManual
	return q
}

func (p *pushEnv) jobs() int64 {
	p.t.Helper()
	var n int64
	require.NoError(p.t, p.db.Model(&models.TorrentTransferJob{}).Count(&n).Error)
	return n
}

// 只看（网页手动推送先问用户，#933 P2）：报出文件完全相同的种子（下完、没下完与进度）、别处同一个种子、进行中的辅种任务，
// 不建任务、不写记录、不动别的入口在等的记录。
func TestPushReseedAskMode(t *testing.T) {
	p := manualEnv(t)
	p.dls[2].add("aaaa", "Movie", onDisk("Movie"), 1, downloader.TorrentSeeding)
	res := p.check(p.modeQuery(ptinternal.ReseedCheckAsk))
	assert.Equal(t, ptinternal.PushReseedFound, res.Action)
	assert.True(t, res.SourceComplete)
	assert.InDelta(t, 1, res.SourceProgress, 1e-9)
	assert.Equal(t, uint(2), res.DownloaderID)
	assert.Equal(t, "Movie", res.SourceName)
	assert.Equal(t, "下载器 保种 里已有文件完全相同的种子「Movie」", res.Message)
	assert.Zero(t, p.jobs(), "不建任务")
	assert.Zero(t, p.record().ID, "不写记录")

	d := manualEnv(t)
	d.dls[2].add("aaaa", "Movie", onDisk("Movie"), 0.4, downloader.TorrentDownloading)
	res = d.check(d.modeQuery(ptinternal.ReseedCheckAsk))
	assert.Equal(t, ptinternal.PushReseedFound, res.Action)
	assert.False(t, res.SourceComplete)
	assert.InDelta(t, 0.4, res.SourceProgress, 1e-9)
	assert.Equal(t, "下载器 保种 里有文件完全相同、还没下完（40%）的种子「Movie」", res.Message)
	assert.Zero(t, d.record().ID, "不等")

	// RSS 在等原种子：只看不动这条记录（原种子暂停以后没找到也不改）
	w := manualEnv(t)
	w.dls[2].add("aaaa", "Movie", onDisk("Movie"), 0.4, downloader.TorrentDownloading)
	require.Equal(t, ptinternal.PushReseedWaiting, w.check(w.query()).Action)
	w.expire()
	w.dls[2].set("aaaa", func(t *downloader.Torrent, _ []downloader.TorrentFile) { t.State = downloader.TorrentPaused })
	assert.Equal(t, ptinternal.PushReseedNone, w.check(w.modeQuery(ptinternal.ReseedCheckAsk)).Action)
	assert.Equal(t, models.ReseedWaiting, w.record().State)

	// 进行中的辅种任务、别处同一个种子
	a := manualEnv(t)
	a.dls[2].add("aaaa", "Movie", onDisk("Movie"), 1, downloader.TorrentSeeding)
	require.Equal(t, ptinternal.PushReseedQueued, a.check(a.query()).Action)
	res = a.check(a.modeQuery(ptinternal.ReseedCheckAsk))
	assert.Equal(t, ptinternal.PushReseedQueued, res.Action)
	assert.False(t, res.Created)
	assert.EqualValues(t, 1, a.jobs())
	e := manualEnv(t)
	e.dls[2].add(e.hash, "Movie", onDisk("Movie"), 1, downloader.TorrentSeeding)
	assert.Equal(t, ptinternal.PushReseedElsewhere, e.check(e.modeQuery(ptinternal.ReseedCheckAsk)).Action)

	// 没选手动推送：不查
	n := newPushEnv(t)
	n.dls[2].add("aaaa", "Movie", onDisk("Movie"), 1, downloader.TorrentSeeding)
	assert.Equal(t, ptinternal.PushReseedNone, n.check(n.modeQuery(ptinternal.ReseedCheckAsk)).Action)
}

// 用户选了改为辅种（Force）：已经下完的建任务；只有没下完的时不等、不写记录（没找到），也不动别的入口在等的记录。
func TestPushReseedForceMode(t *testing.T) {
	p := manualEnv(t)
	p.dls[2].add("aaaa", "Movie", onDisk("Movie"), 1, downloader.TorrentSeeding)
	res := p.check(p.modeQuery(ptinternal.ReseedCheckForce))
	assert.Equal(t, ptinternal.PushReseedQueued, res.Action)
	assert.True(t, res.Created)
	assert.Equal(t, ptinternal.SourceKindManual, p.record().Origin)

	d := manualEnv(t)
	d.dls[2].add("aaaa", "Movie", onDisk("Movie"), 0.4, downloader.TorrentDownloading)
	assert.Equal(t, ptinternal.PushReseedNone, d.check(d.modeQuery(ptinternal.ReseedCheckForce)).Action)
	assert.Zero(t, d.record().ID, "不等原种子")

	w := manualEnv(t)
	w.dls[2].add("aaaa", "Movie", onDisk("Movie"), 0.4, downloader.TorrentDownloading)
	require.Equal(t, ptinternal.PushReseedWaiting, w.check(w.query()).Action)
	w.expire()
	w.dls[2].set("aaaa", func(t *downloader.Torrent, _ []downloader.TorrentFile) { t.State = downloader.TorrentPaused })
	assert.Equal(t, ptinternal.PushReseedNone, w.check(w.modeQuery(ptinternal.ReseedCheckForce)).Action)
	assert.Equal(t, models.ReseedWaiting, w.record().State, "不动 RSS 在等的记录")
}
