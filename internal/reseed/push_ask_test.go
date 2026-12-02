package reseed

import (
	"errors"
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

// 选的下载器里都已经有这个种子：只看时不问（照常推送每一台都会报已经有了，改为辅种也推不进去）；只有一部分有时照旧报，
// 改为辅种推到没有的那台。不在查找范围里的目标单独现读，读不了的按不知道算、照旧问（#933 网页推送评审）。
func TestPushReseedAskTargetsHold(t *testing.T) {
	p := manualEnv(t)
	p.dls[1].add(p.hash, "Movie", onDisk("Movie"), 1, downloader.TorrentSeeding)
	p.dls[2].add("aaaa", "Movie", onDisk("Movie"), 1, downloader.TorrentSeeding)
	assert.Equal(t, ptinternal.PushReseedNone, p.check(p.modeQuery(ptinternal.ReseedCheckAsk)).Action, "目标里已有，文件相同的在别处")
	p.dls[2].add(p.hash, "Movie", onDisk("Movie"), 1, downloader.TorrentSeeding)
	assert.Equal(t, ptinternal.PushReseedNone, p.check(p.modeQuery(ptinternal.ReseedCheckAsk)).Action, "同一个种子也在别处")

	// 选了 qb 和 tr，只有 qb 里有：照旧报找到的
	m := manualEnv(t)
	m.dls[1].add(m.hash, "Movie", onDisk("Movie"), 1, downloader.TorrentSeeding)
	m.dls[2].add("aaaa", "Movie", onDisk("Movie"), 1, downloader.TorrentSeeding)
	q := m.modeQuery(ptinternal.ReseedCheckAsk)
	q.TargetDownloaderIDs = []uint{1, 3}
	res := m.check(q)
	assert.Equal(t, ptinternal.PushReseedFound, res.Action)
	assert.Equal(t, uint(2), res.DownloaderID)

	// 查找范围只有保种：目标 qb 不在范围里，单独读
	o := manualEnv(t)
	scope := []uint{2}
	_, err := o.svc.SaveSettings(o.ctx, SettingsUpdate{PushDownloaderIDs: &scope})
	require.NoError(t, err)
	o.dls[1].add(o.hash, "Movie", onDisk("Movie"), 1, downloader.TorrentSeeding)
	o.dls[2].add("aaaa", "Movie", onDisk("Movie"), 1, downloader.TorrentSeeding)
	assert.Equal(t, ptinternal.PushReseedNone, o.check(o.modeQuery(ptinternal.ReseedCheckAsk)).Action, "范围外的目标里已有")
	assert.Equal(t, 1, o.dls[1].lists)
	// 目标读不了：按不知道算，照旧问
	o.dls[1].mu.Lock()
	o.dls[1].listErr = errors.New("连不上")
	o.dls[1].mu.Unlock()
	assert.Equal(t, ptinternal.PushReseedFound, o.check(o.modeQuery(ptinternal.ReseedCheckAsk)).Action, "读不了的目标")
}

// 先问、改为辅种现读种子列表：原种子在缓存期里下完了，马上再推就看得到、点得了改为辅种；读失败的那台照旧缓存期里不再等。
// 自动的入口照旧用缓存（#933 网页推送评审）。
func TestPushReseedAskForceReadFresh(t *testing.T) {
	finish := func(f *pushDLFake) {
		f.set("aaaa", func(t *downloader.Torrent, files []downloader.TorrentFile) {
			t.Progress, t.IsCompleted, t.State = 1, true, downloader.TorrentSeeding
			for i := range files {
				files[i].Progress = 1
			}
		})
	}
	p := manualEnv(t)
	p.dls[2].add("aaaa", "Movie", onDisk("Movie"), 0.95, downloader.TorrentDownloading)
	res := p.check(p.modeQuery(ptinternal.ReseedCheckAsk))
	require.Equal(t, ptinternal.PushReseedFound, res.Action)
	require.False(t, res.SourceComplete)
	finish(p.dls[2])
	res = p.check(p.modeQuery(ptinternal.ReseedCheckAsk))
	assert.True(t, res.SourceComplete, "缓存期里也现读")
	assert.Equal(t, "下载器 保种 里已有文件完全相同的种子「Movie」", res.Message)
	assert.Equal(t, 2, p.dls[2].lists)
	res = p.check(p.modeQuery(ptinternal.ReseedCheckForce))
	assert.Equal(t, ptinternal.PushReseedQueued, res.Action)
	assert.Equal(t, 3, p.dls[2].lists)

	// 读失败的那台：缓存期里不再读，过了缓存期再读
	f := manualEnv(t)
	f.dls[2].listErr = errors.New("连不上")
	assert.Equal(t, ptinternal.PushReseedNone, f.check(f.modeQuery(ptinternal.ReseedCheckAsk)).Action)
	f.dls[2].listErr = nil
	f.dls[2].add("aaaa", "Movie", onDisk("Movie"), 1, downloader.TorrentSeeding)
	assert.Equal(t, ptinternal.PushReseedNone, f.check(f.modeQuery(ptinternal.ReseedCheckAsk)).Action)
	assert.Equal(t, 1, f.dls[2].lists, "读失败的照旧缓存")
	f.expire()
	assert.Equal(t, ptinternal.PushReseedFound, f.check(f.modeQuery(ptinternal.ReseedCheckAsk)).Action)

	// 自动的入口（RSS）缓存期里用缓存：原种子下完了也还按在下、接着等
	a := manualEnv(t)
	a.dls[2].add("aaaa", "Movie", onDisk("Movie"), 0.95, downloader.TorrentDownloading)
	require.Equal(t, ptinternal.PushReseedWaiting, a.check(a.query()).Action)
	finish(a.dls[2])
	assert.Equal(t, ptinternal.PushReseedWaiting, a.check(a.query()).Action)
	assert.Equal(t, 1, a.dls[2].lists, "自动的入口不现读")
}
