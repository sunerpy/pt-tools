package reseed

import (
	"errors"
	"strings"
	"testing"
	"time"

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
// 改为辅种推到没有的那台。不在查找范围里的目标只问这一个种子（不读全部种子），问不了的按不知道算、照旧问。辅种任务正往
// 选的下载器里加时同样不问；没加进选的下载器时照旧报进行中（#933 网页推送评审）。
func TestPushReseedAskTargetsHold(t *testing.T) {
	p := manualEnv(t)
	p.dls[1].add(p.hash, "Movie", onDisk("Movie"), 1, downloader.TorrentSeeding)
	p.dls[2].add("aaaa", "Movie", onDisk("Movie"), 1, downloader.TorrentSeeding)
	assert.Equal(t, ptinternal.PushReseedNone, p.check(p.modeQuery(ptinternal.ReseedCheckAsk)).Action, "目标里已有，文件相同的在别处")
	p.dls[2].add(p.hash, "Movie", onDisk("Movie"), 1, downloader.TorrentSeeding)
	assert.Equal(t, ptinternal.PushReseedNone, p.check(p.modeQuery(ptinternal.ReseedCheckAsk)).Action, "同一个种子也在别处")
	h := manualEnv(t)
	h.dls[1].add(h.hash, "Movie", onDisk("Movie"), 1, downloader.TorrentSeeding)
	h.dls[2].add("aaaa", "Movie", onDisk("Movie"), 0.4, downloader.TorrentDownloading)
	assert.Equal(t, ptinternal.PushReseedNone, h.check(h.modeQuery(ptinternal.ReseedCheckAsk)).Action, "文件相同的还在下载")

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
	assert.Zero(t, o.dls[1].lists, "范围外的目标不读全部种子")
	assert.Equal(t, 1, o.dls[1].checks)
	// 目标问不了：按不知道算，照旧问
	o.dls[1].mu.Lock()
	o.dls[1].existsErr = errors.New("连不上")
	o.dls[1].mu.Unlock()
	assert.Equal(t, ptinternal.PushReseedFound, o.check(o.modeQuery(ptinternal.ReseedCheckAsk)).Action, "问不了的目标")

	// 辅种任务正把它加进选的 qb（已经在列表里、在校验）：不问；任务在保种、选的 qb 里没有时照旧报进行中
	a := manualEnv(t)
	a.dls[2].add("aaaa", "Movie", onDisk("Movie"), 1, downloader.TorrentSeeding)
	require.Equal(t, ptinternal.PushReseedQueued, a.check(a.query()).Action)
	a.dls[2].add(a.hash, "Movie", onDisk("Movie"), 0, downloader.TorrentChecking)
	q = a.modeQuery(ptinternal.ReseedCheckAsk)
	q.TargetDownloaderIDs = []uint{2}
	assert.Equal(t, ptinternal.PushReseedNone, a.check(q).Action, "选的下载器里辅种任务已经加进去了")
	assert.Equal(t, ptinternal.PushReseedQueued, a.check(a.modeQuery(ptinternal.ReseedCheckAsk)).Action, "选的 qb 里没有")
}

// 先问现读种子列表：原种子在缓存期里下完了，马上再推就看得到、点得了改为辅种；改为辅种用先问时刚读的这份（挑到的和弹窗里
// 说的是同一个，选的下载器里那份这几秒里下完了也不换）；读失败的那台照旧缓存期里不再等。自动的入口照旧用缓存（#933 网页推送评审）。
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
	assert.Equal(t, 2, p.dls[2].lists, "改为辅种不再读一遍")

	// 弹窗说的是保种；点改为辅种以前，选的 qb 里那份也下完了：照旧加进保种
	c := manualEnv(t)
	c.dls[1].add("cccc", "Movie", onDisk("Movie"), 0.5, downloader.TorrentDownloading)
	c.dls[2].add("aaaa", "Movie", onDisk("Movie"), 1, downloader.TorrentSeeding)
	res = c.check(c.modeQuery(ptinternal.ReseedCheckAsk))
	require.Equal(t, ptinternal.PushReseedFound, res.Action)
	require.Equal(t, uint(2), res.DownloaderID)
	finishOn := func(f *pushDLFake, h string) {
		f.set(h, func(t *downloader.Torrent, files []downloader.TorrentFile) {
			t.Progress, t.IsCompleted, t.State = 1, true, downloader.TorrentSeeding
			for i := range files {
				files[i].Progress = 1
			}
		})
	}
	finishOn(c.dls[1], "cccc")
	res = c.check(c.modeQuery(ptinternal.ReseedCheckForce))
	require.Equal(t, ptinternal.PushReseedQueued, res.Action)
	assert.Equal(t, uint(2), res.DownloaderID, "和弹窗里说的是同一台")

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

// 读得慢的下载器（列表超时以后才读完）：先问、改为辅种用晚到的那份，不再现读、不再等满时限；按时读完的列表在现读超时时照用，
// 不被超时盖掉。刷流（只查不辅种）照旧用缓存（#933 网页推送评审）。
func TestPushReseedFreshReadSlowDownloader(t *testing.T) {
	old := pushListTimeout
	pushListTimeout = 100 * time.Millisecond
	t.Cleanup(func() { pushListTimeout = old })

	p := manualEnv(t)
	p.dls[2].add("aaaa", "Movie", onDisk("Movie"), 1, downloader.TorrentSeeding)
	release := make(chan struct{})
	p.dls[2].mu.Lock()
	p.dls[2].block = release
	p.dls[2].mu.Unlock()
	require.Equal(t, ptinternal.PushReseedNone, p.check(p.query()).Action, "这次没等到 2 号的列表")
	close(release)
	require.Eventually(t, func() bool {
		l, ok := p.svc.cachedPushList(2)
		return ok && l.err == nil && l.late
	}, 5*time.Second, 5*time.Millisecond, "晚到的列表存进缓存")
	start := time.Now()
	res := p.check(p.modeQuery(ptinternal.ReseedCheckAsk))
	assert.Equal(t, ptinternal.PushReseedFound, res.Action, "用晚到的那份")
	assert.Less(t, time.Since(start), pushListTimeout, "不再等满时限")
	assert.Equal(t, 1, p.dls[2].lists, "不再现读")

	// 按时读完的列表：现读这次卡住了，用缓存里的，缓存不被超时盖掉
	f := manualEnv(t)
	f.dls[2].add("aaaa", "Movie", onDisk("Movie"), 1, downloader.TorrentSeeding)
	require.Equal(t, ptinternal.PushReseedFound, f.check(f.modeQuery(ptinternal.ReseedCheckAsk)).Action)
	hold := make(chan struct{})
	f.dls[2].mu.Lock()
	f.dls[2].block = hold
	f.dls[2].mu.Unlock()
	assert.Equal(t, ptinternal.PushReseedFound, f.check(f.modeQuery(ptinternal.ReseedCheckAsk)).Action, "现读超时用缓存里的")
	l, ok := f.svc.cachedPushList(2)
	require.True(t, ok)
	assert.NoError(t, l.err, "缓存里还是那份列表")
	close(hold)
	require.Eventually(t, func() bool {
		l, ok := f.svc.cachedPushList(2)
		return ok && l.late
	}, 5*time.Second, 5*time.Millisecond, "这次读完的算晚到（这台自己超时了）")

	// 刷流（只查不辅种）缓存期里用缓存
	b := brushEnv(t)
	b.dls[2].add("aaaa", "Movie", onDisk("Movie"), 1, downloader.TorrentSeeding)
	require.Equal(t, ptinternal.PushReseedSameData, b.check(b.skipQuery()).Action)
	require.Equal(t, ptinternal.PushReseedSameData, b.check(b.skipQuery()).Action)
	assert.Equal(t, 1, b.dls[2].lists, "刷流不现读")
}

// 改为辅种带回了弹窗里的原种子：只核对它，不重新挑。缓存在先问以后变了（选的 qb 里也有了一份、qb 的缓存失效重读）也加进
// 弹窗里那台；它不在了、没下完、文件对不上、那台里已经有新种子、下载器停用了、不在查找范围里时不推，写明原因
// （#933 网页推送评审）。
func TestPushReseedForceChosen(t *testing.T) {
	chosen := func(p *pushEnv, dl uint, h string) ptinternal.PushReseedQuery {
		q := p.modeQuery(ptinternal.ReseedCheckForce)
		q.Chosen = &ptinternal.PushReseedSource{DownloaderID: dl, Hash: h}
		return q
	}
	// 弹窗说保种；之后选的 qb 里也有了一份下完的（qb 的缓存失效、重读看得到），照样加进保种，保种用先问时读的那份
	p := manualEnv(t)
	p.dls[2].add("aaaa", "Movie", onDisk("Movie"), 1, downloader.TorrentSeeding)
	found := p.check(p.modeQuery(ptinternal.ReseedCheckAsk))
	require.Equal(t, ptinternal.PushReseedFound, found.Action)
	require.Equal(t, uint(2), found.DownloaderID)
	p.dls[1].add("cccc", "Movie", onDisk("Movie"), 1, downloader.TorrentSeeding)
	p.svc.ForgetPushList(1)
	lists := p.dls[2].lists
	res := p.check(chosen(p, 2, strings.ToUpper(found.SourceHash)))
	require.Equal(t, ptinternal.PushReseedQueued, res.Action, res.Message)
	assert.Equal(t, uint(2), res.DownloaderID, "和弹窗里说的是同一台")
	assert.Equal(t, "aaaa", p.record().SourceHash)
	assert.Equal(t, lists, p.dls[2].lists, "用先问时读的那份，不再读一遍")

	assert.Equal(t, "aaaa", found.SourceHash, "先问报出的原种子带着它的 info hash")

	for name, tc := range map[string]struct {
		mod  func(p *pushEnv)
		dl   uint
		want string
	}{
		"不在了": {func(*pushEnv) {}, 2, "下载器 保种 里已经没有弹窗里的那个种子"},
		"没下完": {func(p *pushEnv) { p.dls[2].add("aaaa", "Movie", onDisk("Movie"), 0.5, downloader.TorrentDownloading) }, 2, "现在不是下完的状态"},
		"在校验": {func(p *pushEnv) { p.dls[2].add("aaaa", "Movie", onDisk("Movie"), 1, downloader.TorrentChecking) }, 2, "现在不是下完的状态"},
		"文件对不上": {func(p *pushEnv) {
			p.dls[2].add("aaaa", "Movie", map[string]int64{"Movie/x.mkv": 101}, 1, downloader.TorrentSeeding)
		}, 2, "文件对不上"},
		"停用了": {func(p *pushEnv) {
			p.dls[2].add("aaaa", "Movie", onDisk("Movie"), 1, downloader.TorrentSeeding)
			require.NoError(t, p.db.Model(&models.DownloaderSetting{}).Where("id = ?", 2).Update("enabled", false).Error)
		}, 2, "已经停用，或者不在推送前辅种的查找范围里了"},
		"不在查找范围里": {func(p *pushEnv) {
			p.dls[2].add("aaaa", "Movie", onDisk("Movie"), 1, downloader.TorrentSeeding)
			scope := []uint{3}
			_, err := p.svc.SaveSettings(p.ctx, SettingsUpdate{PushDownloaderIDs: &scope})
			require.NoError(t, err)
		}, 2, "不在推送前辅种的查找范围里了"},
	} {
		c := manualEnv(t)
		tc.mod(c)
		res := c.check(chosen(c, tc.dl, "aaaa"))
		assert.Equal(t, ptinternal.PushReseedNone, res.Action, name)
		assert.Contains(t, res.Message, tc.want, name)
		assert.Contains(t, res.Message, "这次没有推送；可以再推一次重新找", name)
		assert.Zero(t, c.jobs(), name)
	}

	// 那台里已经有新种子：同一个种子已经在那台里
	e := manualEnv(t)
	e.dls[2].add("aaaa", "Movie", onDisk("Movie"), 1, downloader.TorrentSeeding)
	e.dls[2].add(e.hash, "Movie", onDisk("Movie"), 1, downloader.TorrentSeeding)
	assert.Equal(t, ptinternal.PushReseedElsewhere, e.check(chosen(e, 2, "aaaa")).Action)

	// 没带原种子（旧页面）：照旧自己挑
	n := manualEnv(t)
	n.dls[2].add("aaaa", "Movie", onDisk("Movie"), 1, downloader.TorrentSeeding)
	assert.Equal(t, ptinternal.PushReseedQueued, n.check(n.modeQuery(ptinternal.ReseedCheckForce)).Action)
}

// 只看时「选的下载器里都已经有了」的核对：要报结果时才问（没东西可报时不问）；范围外的目标取不到、卡住时按不知道算、照旧问，
// 卡住的最多等 targetCheckTimeout；辅种任务在没选的那台、选的都已经有这个种子时同样不问（#933 网页推送评审）。
func TestPushReseedAskTargetsHoldEdges(t *testing.T) {
	old := targetCheckTimeout
	targetCheckTimeout = 100 * time.Millisecond
	t.Cleanup(func() { targetCheckTimeout = old })
	scoped := func(t *testing.T) *pushEnv {
		p := manualEnv(t)
		scope := []uint{2}
		_, err := p.svc.SaveSettings(p.ctx, SettingsUpdate{PushDownloaderIDs: &scope})
		require.NoError(t, err)
		return p
	}

	// 没东西可报：不问范围外的目标
	z := scoped(t)
	assert.Equal(t, ptinternal.PushReseedNone, z.check(z.modeQuery(ptinternal.ReseedCheckAsk)).Action)
	assert.Zero(t, z.dls[1].checks, "没东西可报时不问")

	// 范围外的目标取不到（编号 9 没有这台）：照旧问
	u := scoped(t)
	u.dls[2].add("aaaa", "Movie", onDisk("Movie"), 1, downloader.TorrentSeeding)
	q := u.modeQuery(ptinternal.ReseedCheckAsk)
	q.TargetDownloaderIDs = []uint{9}
	assert.Equal(t, ptinternal.PushReseedFound, u.check(q).Action, "取不到的目标")

	// 范围外的目标卡住：最多等 targetCheckTimeout，照旧问
	b := scoped(t)
	b.dls[1].add(b.hash, "Movie", onDisk("Movie"), 1, downloader.TorrentSeeding)
	b.dls[2].add("aaaa", "Movie", onDisk("Movie"), 1, downloader.TorrentSeeding)
	hold := make(chan struct{})
	t.Cleanup(func() { close(hold) })
	b.dls[1].mu.Lock()
	b.dls[1].existsBlock = hold
	b.dls[1].mu.Unlock()
	start := time.Now()
	assert.Equal(t, ptinternal.PushReseedFound, b.check(b.modeQuery(ptinternal.ReseedCheckAsk)).Action, "卡住的目标")
	assert.Less(t, time.Since(start), pushCheckTimeout/2, "只等 targetCheckTimeout")

	// 辅种任务在保种（没选），选的 qb 里已经有这个种子：不问
	a := manualEnv(t)
	a.dls[2].add("aaaa", "Movie", onDisk("Movie"), 1, downloader.TorrentSeeding)
	require.Equal(t, ptinternal.PushReseedQueued, a.check(a.query(3)).Action)
	a.dls[1].add(a.hash, "Movie", onDisk("Movie"), 1, downloader.TorrentSeeding)
	assert.Equal(t, ptinternal.PushReseedNone, a.check(a.modeQuery(ptinternal.ReseedCheckAsk)).Action, "任务在没选的那台")
}

// 改为辅种只核对弹窗里的原种子时的其余情况：读得慢的那台用先问时晚到的那份、不再等；点之前同一个种子进了别的下载器时不推；
// 问不清那台里有没有新种子时不推；原种子出错、有进行中的任务、有文件没选下载、Transmission 里布局改过时不推（#933 网页推送评审）。
func TestPushReseedForceChosenMore(t *testing.T) {
	chosen := func(p *pushEnv, dl uint, h string) ptinternal.PushReseedQuery {
		q := p.modeQuery(ptinternal.ReseedCheckForce)
		q.Chosen = &ptinternal.PushReseedSource{DownloaderID: dl, Hash: h}
		return q
	}

	// 读得慢的保种：先问用晚到的那份报出原种子，改为辅种也用它，不再读、不等
	old := pushListTimeout
	pushListTimeout = 100 * time.Millisecond
	t.Cleanup(func() { pushListTimeout = old })
	s := manualEnv(t)
	s.dls[2].add("aaaa", "Movie", onDisk("Movie"), 1, downloader.TorrentSeeding)
	release := make(chan struct{})
	s.dls[2].mu.Lock()
	s.dls[2].block = release
	s.dls[2].mu.Unlock()
	require.Equal(t, ptinternal.PushReseedNone, s.check(s.query()).Action, "这次没等到 2 号的列表")
	close(release)
	require.Eventually(t, func() bool {
		l, ok := s.svc.cachedPushList(2)
		return ok && l.late
	}, 5*time.Second, 5*time.Millisecond)
	stuck := make(chan struct{}) // 之后再读就卡住
	t.Cleanup(func() { close(stuck) })
	s.dls[2].mu.Lock()
	s.dls[2].block = stuck
	s.dls[2].mu.Unlock()
	found := s.check(s.modeQuery(ptinternal.ReseedCheckAsk))
	require.Equal(t, ptinternal.PushReseedFound, found.Action)
	start := time.Now()
	res := s.check(chosen(s, 2, found.SourceHash))
	require.Equal(t, ptinternal.PushReseedQueued, res.Action, res.Message)
	assert.Less(t, time.Since(start), pushListTimeout, "不再等那台的列表")
	pushListTimeout = old

	// 点之前同一个种子进了 tr：不推
	e := manualEnv(t)
	e.dls[2].add("aaaa", "Movie", onDisk("Movie"), 1, downloader.TorrentSeeding)
	require.Equal(t, ptinternal.PushReseedFound, e.check(e.modeQuery(ptinternal.ReseedCheckAsk)).Action)
	e.dls[3].add(e.hash, "Movie", onDisk("Movie"), 0.2, downloader.TorrentDownloading)
	e.svc.ForgetPushList(3)
	res = e.check(chosen(e, 2, "aaaa"))
	assert.Equal(t, ptinternal.PushReseedElsewhere, res.Action)
	assert.Equal(t, uint(3), res.DownloaderID)
	assert.Zero(t, e.jobs())

	// 问不清保种里有没有新种子：不推
	x := manualEnv(t)
	x.dls[2].add("aaaa", "Movie", onDisk("Movie"), 1, downloader.TorrentSeeding)
	x.dls[2].existsErr = errors.New("503")
	res = x.check(chosen(x, 2, "aaaa"))
	assert.Equal(t, ptinternal.PushReseedNone, res.Action)
	assert.Contains(t, res.Message, "问不了下载器 保种 里有没有这个种子")
	assert.Zero(t, x.jobs())

	for name, tc := range map[string]struct {
		dl   uint
		mod  func(p *pushEnv)
		want string
	}{
		"出错": {2, func(p *pushEnv) { p.dls[2].add("aaaa", "Movie", onDisk("Movie"), 1, downloader.TorrentError) }, "现在不是下完的状态"},
		"有进行中的任务": {2, func(p *pushEnv) {
			p.dls[2].add("aaaa", "Movie", onDisk("Movie"), 1, downloader.TorrentSeeding)
			require.NoError(t, p.db.Create(&models.TorrentTransferJob{InfoHash: "aaaa", State: models.TransferActiveStates[0], TargetDownloaderID: 2}).Error)
		}, "正在转移或辅种"},
		"有文件没选下载": {2, func(p *pushEnv) {
			p.dls[2].add("aaaa", "Movie", onDisk("Movie"), 1, downloader.TorrentSeeding)
			p.dls[2].files["aaaa"][0].Priority = 0
		}, "没有下全"},
		"Transmission 里布局改过": {3, func(p *pushEnv) { p.dls[3].add("aaaa", "Movie", onDisk(""), 1, downloader.TorrentSeeding) }, "文件对不上"},
	} {
		c := manualEnv(t)
		tc.mod(c)
		res := c.check(chosen(c, tc.dl, "aaaa"))
		assert.Equal(t, ptinternal.PushReseedNone, res.Action, name)
		assert.Contains(t, res.Message, tc.want, name)
		assert.Zero(t, c.jobs()-boolCount(name == "有进行中的任务"), name)
	}
	// qBittorrent 里布局改过（没有根目录）照样辅种
	l := manualEnv(t)
	l.dls[2].add("aaaa", "Movie", onDisk(""), 1, downloader.TorrentSeeding)
	assert.Equal(t, ptinternal.PushReseedQueued, l.check(chosen(l, 2, "aaaa")).Action)
}

func boolCount(b bool) int64 {
	if b {
		return 1
	}
	return 0
}

// 改为辅种只核对弹窗里的原种子时：读得慢的那台列表过期以后重读读不到，这次不推、写明读不了；列表因为在那台建了别的辅种任务而
// 失效时，读得慢的那台照样留着晚到的那份。先问以后新种子进了弹窗那台（列表里还没有，现问才知道），或者那台本来就是选的下载器、
// 列表里已经有新种子时，不推（#933 网页推送评审）。
func TestPushReseedForceChosenEdges(t *testing.T) {
	chosen := func(p *pushEnv, dl uint, h string, targets ...uint) ptinternal.PushReseedQuery {
		q := p.modeQuery(ptinternal.ReseedCheckForce)
		if len(targets) > 0 {
			q.TargetDownloaderIDs = targets
		}
		q.Chosen = &ptinternal.PushReseedSource{DownloaderID: dl, Hash: h}
		return q
	}
	old := pushListTimeout
	pushListTimeout = 100 * time.Millisecond
	t.Cleanup(func() { pushListTimeout = old })
	slow := func(t *testing.T) *pushEnv {
		p := manualEnv(t)
		p.dls[2].add("aaaa", "Movie", onDisk("Movie"), 1, downloader.TorrentSeeding)
		release := make(chan struct{})
		p.dls[2].mu.Lock()
		p.dls[2].block = release
		p.dls[2].mu.Unlock()
		require.Equal(t, ptinternal.PushReseedNone, p.check(p.query()).Action)
		close(release)
		require.Eventually(t, func() bool {
			l, ok := p.svc.cachedPushList(2)
			return ok && l.late
		}, 5*time.Second, 5*time.Millisecond)
		stuck := make(chan struct{})
		t.Cleanup(func() { close(stuck) })
		p.dls[2].mu.Lock()
		p.dls[2].block = stuck
		p.dls[2].mu.Unlock()
		require.Equal(t, ptinternal.PushReseedFound, p.check(p.modeQuery(ptinternal.ReseedCheckAsk)).Action)
		return p
	}

	// 读得慢的那台列表过期：重读读不到，不推
	x := slow(t)
	x.expire()
	res := x.check(chosen(x, 2, "aaaa"))
	assert.Equal(t, ptinternal.PushReseedNone, res.Action)
	assert.Contains(t, res.Message, "读不了下载器 保种 的种子列表")
	assert.Zero(t, x.jobs())

	// 别的入口在读得慢的那台建了辅种任务：晚到的那份留着，改为辅种照样核对得上
	d := slow(t)
	yData, yHash := torrentWith(t, "Movie", pushFiles, "y")
	qy := d.query()
	qy.TorrentID, qy.DetailID, qy.TorrentData, qy.InfoHash = "guid-y", "88", yData, yHash
	require.Equal(t, ptinternal.PushReseedQueued, d.check(qy).Action, "RSS 的另一个种子在保种建了辅种任务")
	l, ok := d.svc.cachedPushList(2)
	require.True(t, ok)
	assert.True(t, l.late, "晚到的那份留着")
	assert.Equal(t, ptinternal.PushReseedQueued, d.check(chosen(d, 2, "aaaa")).Action)
	pushListTimeout = old

	// 先问以后新种子进了保种（列表里还没有）：现问知道了，不推
	h := manualEnv(t)
	h.dls[2].add("aaaa", "Movie", onDisk("Movie"), 1, downloader.TorrentSeeding)
	require.Equal(t, ptinternal.PushReseedFound, h.check(h.modeQuery(ptinternal.ReseedCheckAsk)).Action)
	h.dls[2].add(h.hash, "Movie", onDisk("Movie"), 0.1, downloader.TorrentDownloading)
	res = h.check(chosen(h, 2, "aaaa"))
	assert.Equal(t, ptinternal.PushReseedElsewhere, res.Action)
	assert.Equal(t, uint(2), res.DownloaderID)
	assert.Zero(t, h.jobs())

	// 保种也是选的下载器，列表里已经有新种子（问不了也不要紧）：不推
	g := manualEnv(t)
	g.dls[2].add("aaaa", "Movie", onDisk("Movie"), 1, downloader.TorrentSeeding)
	g.dls[2].add(g.hash, "Movie", onDisk("Movie"), 0.1, downloader.TorrentDownloading)
	g.dls[2].existsErr = errors.New("503")
	res = g.check(chosen(g, 2, "aaaa", 1, 2))
	assert.Equal(t, ptinternal.PushReseedElsewhere, res.Action)
	assert.Equal(t, uint(2), res.DownloaderID)
	assert.Zero(t, g.jobs())
}
