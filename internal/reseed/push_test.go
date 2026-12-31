package reseed

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	ptinternal "github.com/sunerpy/pt-tools/internal"
	"github.com/sunerpy/pt-tools/internal/transfer"
	"github.com/sunerpy/pt-tools/models"
	"github.com/sunerpy/pt-tools/thirdpart/downloader"
)

// ---------- 推送前辅种（#933）的测试环境 ----------

// pushDLFake 是推送前辅种用的假下载器：记读全部种子的次数，可以让读列表失败。
type pushDLFake struct {
	downloader.Downloader
	mu       sync.Mutex
	torrents []downloader.Torrent
	files    map[string][]downloader.TorrentFile
	kind     downloader.DownloaderType
	lists    int
	listErr  error
	// checks 是问「有没有这个种子」的次数，existsErr 不为空时问不了，existsBlock 不为空时要等它关上；
	// beforeExists 不为空时每次问以前用问的 hash 调用（不拿 mu）
	checks       int
	existsErr    error
	existsBlock  chan struct{}
	beforeExists func(hash string)
	// block 不为空时读全部种子要等它关上（测等下载器超时）；entered 不为空时开始读就报一声
	block   chan struct{}
	entered chan<- *pushDLFake
	// onFiles 在读文件列表时调用一次（测查完候选以后才有的变化）
	onFiles func()
}

func (f *pushDLFake) GetAllTorrents() ([]downloader.Torrent, error) {
	f.mu.Lock()
	block, entered := f.block, f.entered
	f.mu.Unlock()
	if entered != nil {
		entered <- f
	}
	if block != nil {
		<-block
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.lists++
	if f.listErr != nil {
		return nil, f.listErr
	}
	return append([]downloader.Torrent(nil), f.torrents...), nil
}

func (f *pushDLFake) CheckTorrentExists(hash string) (bool, error) {
	f.mu.Lock()
	block, hook := f.existsBlock, f.beforeExists
	f.checks++
	f.mu.Unlock()
	if hook != nil {
		hook(hash)
	}
	if block != nil {
		<-block
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.existsErr != nil {
		return false, f.existsErr
	}
	return slices.ContainsFunc(f.torrents, func(t downloader.Torrent) bool { return strings.EqualFold(t.InfoHash, hash) }), nil
}

func (f *pushDLFake) GetType() downloader.DownloaderType {
	if f.kind == "" {
		return downloader.DownloaderQBittorrent
	}
	return f.kind
}

func (f *pushDLFake) GetTorrentFiles(id string) ([]downloader.TorrentFile, error) {
	f.mu.Lock()
	hook := f.onFiles
	f.onFiles = nil
	f.mu.Unlock()
	if hook != nil {
		hook()
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if fs, ok := f.files[id]; ok {
		return fs, nil
	}
	return nil, errors.New("no files")
}

// add 放一个种子：files 是下载器里的文件（相对保存路径），progress 是每个文件的进度，state 是种子状态。
func (f *pushDLFake) add(hash, name string, files map[string]int64, progress float64, state downloader.TorrentState) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var total int64
	list := []downloader.TorrentFile{}
	for p, size := range files {
		total += size
		list = append(list, downloader.TorrentFile{Name: p, Size: size, Progress: progress, Priority: 1})
	}
	f.torrents = append(f.torrents, downloader.Torrent{
		ID: hash, InfoHash: hash, Name: name, SavePath: "/data/" + name, TotalSize: total, Progress: progress,
		IsCompleted: progress >= 1, State: state, Category: "movies", DateAdded: int64(len(f.torrents) + 1),
	})
	if f.files == nil {
		f.files = map[string][]downloader.TorrentFile{}
	}
	f.files[hash] = list
}

func (f *pushDLFake) set(hash string, fn func(t *downloader.Torrent, files []downloader.TorrentFile)) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for i := range f.torrents {
		if f.torrents[i].InfoHash == hash {
			fn(&f.torrents[i], f.files[hash])
		}
	}
}

type pushEnv struct {
	*env
	dls  map[uint]*pushDLFake
	svc  *Service
	data []byte // 新种子 B
	hash string
	ctx  context.Context
}

// 新种子 B 的文件：Movie/a.mkv 100 字节、Movie/sub/b.srt 1 字节。
var pushFiles = map[string]int64{"a.mkv": 100, "sub/b.srt": 1}

func onDisk(root string) map[string]int64 {
	out := map[string]int64{}
	for p, n := range pushFiles {
		if root == "" {
			out[p] = n
		} else {
			out[root+"/"+p] = n
		}
	}
	return out
}

// newPushEnv 建三台下载器：1 是这次推送的目标（qb），2 是保种机（qBittorrent），3 是 Transmission；推送前辅种开着，来源是 rss。
func newPushEnv(t *testing.T) *pushEnv {
	t.Helper()
	e := newEnv(t)
	require.NoError(t, e.db.Create(&models.DownloaderSetting{ID: 2, Name: "保种", Type: "qbittorrent", URL: "http://y", Enabled: true}).Error)
	require.NoError(t, e.db.Create(&models.DownloaderSetting{ID: 3, Name: "tr", Type: "transmission", URL: "http://z", Enabled: true}).Error)
	p := &pushEnv{env: e, dls: map[uint]*pushDLFake{1: {}, 2: {}, 3: {kind: downloader.DownloaderTransmission}}, ctx: context.Background()}
	names := map[uint]string{1: "qb", 2: "保种", 3: "tr"}
	dls := transfer.DownloadersFunc(func(_ context.Context, id uint) (downloader.Downloader, models.DownloaderSetting, error) {
		d, ok := p.dls[id]
		if !ok {
			return nil, models.DownloaderSetting{}, errors.New("下载器未启用")
		}
		return d, models.DownloaderSetting{ID: id, Name: names[id]}, nil
	})
	tr := transfer.New(transfer.Config{DB: e.db, Downloaders: dls, Now: func() time.Time { return e.now }})
	p.svc = New(Config{DB: e.db, Cipher: plainCipher{}, Transfer: tr, Downloaders: dls, Now: func() time.Time { return e.now }})
	p.data, p.hash = torrentWith(t, "Movie", pushFiles, "b")
	yes := true
	_, err := p.svc.SaveSettings(p.ctx, SettingsUpdate{PushEnabled: &yes})
	require.NoError(t, err)
	return p
}

func (p *pushEnv) query(targets ...uint) ptinternal.PushReseedQuery {
	if len(targets) == 0 {
		targets = []uint{1}
	}
	return ptinternal.PushReseedQuery{
		Mode: ptinternal.ReseedCheckAuto, Source: ptinternal.SourceKindRSS, SiteID: "HDSky", TorrentID: "guid-1", DetailID: "77",
		Title: "Movie B", Tags: "rss-tag", InfoHash: p.hash, TorrentData: p.data, TargetDownloaderIDs: targets, WaitHours: 24,
	}
}

func (p *pushEnv) check(q ptinternal.PushReseedQuery) ptinternal.PushReseedResult {
	p.t.Helper()
	res, err := p.svc.CheckPushReseed(p.ctx, q)
	require.NoError(p.t, err)
	return res
}

func (p *pushEnv) record() models.ReseedRecord {
	p.t.Helper()
	var rec models.ReseedRecord
	require.NoError(p.t, p.db.Where("info_hash = ? AND site_name = ?", p.hash, "hdsky").Limit(1).Find(&rec).Error)
	return rec
}

// expire 让列表缓存过期（换了种子以后要重新读）。
func (p *pushEnv) expire() { p.now = p.now.Add(pushListTTL + time.Second) }

// ---------- 测试 ----------

// 没开、入口不在参与的来源里：都不查，照常推送。
func TestPushReseedOffOrOtherSource(t *testing.T) {
	p := newPushEnv(t)
	p.dls[2].add("aaaa", "Movie", onDisk("Movie"), 1, downloader.TorrentSeeding)
	q := p.query()
	q.Source = ptinternal.SourceKindBrush
	assert.Equal(t, ptinternal.PushReseedNone, p.check(q).Action, "刷流不在默认的来源里")
	no := false
	_, err := p.svc.SaveSettings(p.ctx, SettingsUpdate{PushEnabled: &no})
	require.NoError(t, err)
	assert.Equal(t, ptinternal.PushReseedNone, p.check(p.query()).Action, "没开")
	assert.Zero(t, p.dls[2].lists, "没开时不读下载器")
	q = p.query()
	q.Mode = ptinternal.ReseedCheckOff
	assert.Equal(t, ptinternal.PushReseedNone, p.check(q).Action)
}

// 同一个种子已经在别的下载器里：不推；只在目标里时不算（推送那边判重）。
func TestPushReseedSameHashElsewhere(t *testing.T) {
	p := newPushEnv(t)
	p.dls[1].add(p.hash, "Movie", onDisk("Movie"), 1, downloader.TorrentSeeding)
	assert.Equal(t, ptinternal.PushReseedNone, p.check(p.query()).Action, "只在目标里")
	p.expire()
	p.dls[2].add(strings.ToUpper(p.hash), "Movie", onDisk("Movie"), 1, downloader.TorrentSeeding)
	res := p.check(p.query())
	assert.Equal(t, ptinternal.PushReseedElsewhere, res.Action)
	assert.Equal(t, uint(2), res.DownloaderID)
	assert.Equal(t, "同一个种子已经在下载器 保种 里，没有再推", res.Message)
	assert.Zero(t, p.record().ID, "不写辅种记录")
}

// 文件完全相同、已经下完的种子 A：在 A 所在的下载器里建辅种任务，同一个事务里写辅种记录；再查时不重复建。
func TestPushReseedRollsBackWithoutHRRecord(t *testing.T) {
	p := newPushEnv(t)
	p.dls[2].add("aaaa", "Movie", onDisk("Movie"), 1, downloader.TorrentSeeding)
	req := p.query()
	req.OnEnqueue = func(tx *gorm.DB) error {
		return errors.New("H&R 写入失败")
	}
	_, err := p.svc.CheckPushReseed(p.ctx, req)
	require.ErrorContains(t, err, "H&R 写入失败")
	for _, model := range []any{&models.TorrentTransferJob{}, &models.ReseedRecord{}} {
		var n int64
		require.NoError(t, p.db.Model(model).Count(&n).Error)
		assert.Zero(t, n)
	}
}

func TestPushReseedCreatesJob(t *testing.T) {
	p := newPushEnv(t)
	p.dls[2].add("aaaa", "Movie", onDisk("Movie"), 1, downloader.TorrentSeeding)
	res := p.check(p.query())
	require.Equal(t, ptinternal.PushReseedQueued, res.Action, res.Message)
	assert.True(t, res.Created)
	assert.Equal(t, uint(2), res.DownloaderID)
	assert.Equal(t, "保种", res.DownloaderName)
	assert.Contains(t, res.Message, "已改为辅种：下载器 保种 里有文件完全相同的种子「Movie」")
	var job models.TorrentTransferJob
	require.NoError(t, p.db.First(&job, res.JobID).Error)
	assert.Equal(t, models.JobKindReseed, job.Kind)
	assert.Equal(t, models.JobOriginPush, job.Origin)
	assert.Equal(t, uint(2), job.TargetDownloaderID)
	assert.Equal(t, uint(2), job.SourceDownloaderID)
	assert.Equal(t, models.TransferExported, job.State)
	assert.Equal(t, p.hash, job.InfoHash)
	assert.Equal(t, "/data/Movie", job.TargetSavePath, "保存路径用原种子的")
	assert.Equal(t, downloader.ContentLayoutOriginal, job.ContentLayout)
	assert.Equal(t, "hdsky", job.SiteName)
	assert.Equal(t, "guid-1", job.TorrentID, "收尾时改的是入口的种子记录")
	assert.Equal(t, "movies", job.Category, "入口没给分类时用原种子的")
	assert.Equal(t, "rss-tag,hdsky", job.Tags)
	assert.Equal(t, "Movie B", job.Name)
	rec := p.record()
	assert.Equal(t, models.ReseedQueued, rec.State)
	assert.Equal(t, "77", rec.TorrentID, "辅种记录写站内编号，手动重试按它下种子")
	assert.Equal(t, "aaaa", rec.SourceHash)
	assert.Equal(t, ptinternal.SourceKindRSS, rec.Origin)
	require.NotNil(t, rec.JobID)
	assert.Equal(t, job.ID, *rec.JobID)

	again := p.check(p.query())
	assert.Equal(t, ptinternal.PushReseedQueued, again.Action)
	assert.False(t, again.Created)
	assert.Equal(t, job.ID, again.JobID)
	assert.Contains(t, again.Message, "已在下载器 保种 里辅种（任务")
	var n int64
	require.NoError(t, p.db.Model(&models.TorrentTransferJob{}).Count(&n).Error)
	assert.EqualValues(t, 1, n)
}

// 对不上的都照常推送：差一个字节、根目录改了名、Transmission 里不是原始布局、有不下载的文件、文件没下完却不在下载；
// qBittorrent 里去掉了顶层文件夹的认得出来，照同样的布局辅种。
func TestPushReseedFileMatching(t *testing.T) {
	cases := []struct {
		name   string
		setup  func(p *pushEnv)
		action ptinternal.PushReseedAction
		layout string
	}{
		{"差一个字节", func(p *pushEnv) {
			p.dls[2].add("aaaa", "Movie", map[string]int64{"Movie/a.mkv": 99, "Movie/sub/b.srt": 2}, 1, downloader.TorrentSeeding)
		}, ptinternal.PushReseedNone, ""},
		{"根目录改了名", func(p *pushEnv) {
			p.dls[2].add("aaaa", "Movie.Other", onDisk("Movie.Other"), 1, downloader.TorrentSeeding)
		}, ptinternal.PushReseedNone, ""},
		{"Transmission 里去掉了顶层文件夹", func(p *pushEnv) {
			p.dls[3].add("aaaa", "Movie", onDisk(""), 1, downloader.TorrentSeeding)
		}, ptinternal.PushReseedNone, ""},
		{"有不下载的文件", func(p *pushEnv) {
			p.dls[2].add("aaaa", "Movie", onDisk("Movie"), 1, downloader.TorrentSeeding)
			p.dls[2].set("aaaa", func(_ *downloader.Torrent, files []downloader.TorrentFile) { files[0].Priority = 0 })
		}, ptinternal.PushReseedNone, ""},
		{"文件进度没到 1、种子说下完了、已暂停", func(p *pushEnv) {
			p.dls[3].add("aaaa", "Movie", onDisk("Movie"), 1, downloader.TorrentPaused)
			p.dls[3].set("aaaa", func(_ *downloader.Torrent, files []downloader.TorrentFile) { files[1].Progress = 0.4 })
		}, ptinternal.PushReseedNone, ""},
		{"qBittorrent 去掉了顶层文件夹", func(p *pushEnv) {
			p.dls[2].add("aaaa", "Movie", onDisk(""), 1, downloader.TorrentSeeding)
		}, ptinternal.PushReseedQueued, downloader.ContentLayoutNoSubfolder},
		{"Transmission 原始布局", func(p *pushEnv) {
			p.dls[3].add("aaaa", "Movie", onDisk("Movie"), 1, downloader.TorrentSeeding)
		}, ptinternal.PushReseedQueued, downloader.ContentLayoutOriginal},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			p := newPushEnv(t)
			c.setup(p)
			res := p.check(p.query())
			assert.Equal(t, c.action, res.Action, res.Message)
			if c.layout != "" {
				var job models.TorrentTransferJob
				require.NoError(t, p.db.First(&job, res.JobID).Error)
				assert.Equal(t, c.layout, job.ContentLayout)
			}
		})
	}
}

// 原种子还没下完：等它（第一次写最晚等到什么时候，再查不改）；下完了就建任务、清掉等待时间；等到期了照常推送。
// 暂停的不等；选了照常下载时不等。
func TestPushReseedWaitsForSource(t *testing.T) {
	p := newPushEnv(t)
	p.dls[2].add("aaaa", "Movie", onDisk("Movie"), 0.4, downloader.TorrentDownloading)
	res := p.check(p.query())
	require.Equal(t, ptinternal.PushReseedWaiting, res.Action)
	assert.Contains(t, res.Message, "下载器 保种 里有文件完全相同的种子「Movie」，还没下完（40%）")
	rec := p.record()
	assert.Equal(t, models.ReseedWaiting, rec.State)
	require.NotNil(t, rec.WaitUntil)
	until := *rec.WaitUntil
	assert.WithinDuration(t, p.now.Add(24*time.Hour), until, time.Second)

	p.now = p.now.Add(time.Hour)
	assert.Equal(t, ptinternal.PushReseedWaiting, p.check(p.query()).Action)
	assert.True(t, until.Equal(*p.record().WaitUntil), "再查不改最晚等到的时间")
	st := p.svc.PushReseedState(p.ctx, ptinternal.PushReseedKey{Site: "hdsky", Hash: p.hash})
	assert.Equal(t, "waiting", st.Result)
	assert.False(t, st.Ready)
	assert.True(t, st.Pending())

	// 下完了：可以再推；再推时建任务，清掉等待时间
	p.dls[2].set("aaaa", func(t *downloader.Torrent, files []downloader.TorrentFile) {
		t.Progress, t.IsCompleted, t.State = 1, true, downloader.TorrentSeeding
		for i := range files {
			files[i].Progress = 1
		}
	})
	p.expire()
	assert.True(t, p.svc.PushReseedState(p.ctx, ptinternal.PushReseedKey{Site: "hdsky", Hash: p.hash}).Ready)
	res = p.check(p.query())
	require.Equal(t, ptinternal.PushReseedQueued, res.Action)
	assert.Nil(t, p.record().WaitUntil)
	assert.Equal(t, models.ReseedQueued, p.record().State)

	// 等到期还没下完：改成没成（可以重试），照常推送
	q := newPushEnv(t)
	q.dls[2].add("aaaa", "Movie", onDisk("Movie"), 0.4, downloader.TorrentDownloading)
	require.Equal(t, ptinternal.PushReseedWaiting, q.check(q.query()).Action)
	q.now = q.now.Add(25 * time.Hour)
	assert.True(t, q.svc.PushReseedState(q.ctx, ptinternal.PushReseedKey{Site: "hdsky", Hash: q.hash}).Ready, "等到期了")
	assert.Equal(t, ptinternal.PushReseedNone, q.check(q.query()).Action)
	r := q.record()
	assert.Equal(t, models.ReseedFailed, r.State)
	assert.True(t, r.Retryable)
	assert.Contains(t, r.Message, "还没下完，照常推送")

	// 暂停的不等；选了照常下载时不等
	w := newPushEnv(t)
	w.dls[2].add("aaaa", "Movie", onDisk("Movie"), 0.4, downloader.TorrentPaused)
	assert.Equal(t, ptinternal.PushReseedNone, w.check(w.query()).Action)
	d := newPushEnv(t)
	dl := models.ReseedPushDownload
	_, err := d.svc.SaveSettings(d.ctx, SettingsUpdate{PushIncomplete: &dl})
	require.NoError(t, err)
	d.dls[2].add("aaaa", "Movie", onDisk("Movie"), 0.4, downloader.TorrentDownloading)
	assert.Equal(t, ptinternal.PushReseedNone, d.check(d.query()).Action)
}

// 在等的原种子不在了：记录改成没成，照常推送。
func TestPushReseedWaitSourceGone(t *testing.T) {
	p := newPushEnv(t)
	p.dls[2].add("aaaa", "Movie", onDisk("Movie"), 0.4, downloader.TorrentDownloading)
	require.Equal(t, ptinternal.PushReseedWaiting, p.check(p.query()).Action)
	p.dls[2].mu.Lock()
	p.dls[2].torrents = nil
	p.dls[2].mu.Unlock()
	p.expire()
	assert.True(t, p.svc.PushReseedState(p.ctx, ptinternal.PushReseedKey{Site: "hdsky", Hash: p.hash}).Ready)
	assert.Equal(t, ptinternal.PushReseedNone, p.check(p.query()).Action)
	assert.Equal(t, models.ReseedFailed, p.record().State)
}

// 辅种没成以后（撤回、取消、核对没过）不再自动找原种子，照常推送：文件也相同的 A2 也不试（两份轮流试会一直建任务），
// 在下的原种子也不等；要再试在「记录」里手动重试。暂时的失败照常找。已有 IYUU 建的进行中的任务时不重复建。
func TestPushReseedBlockedAndActive(t *testing.T) {
	for _, tc := range []struct {
		name, state, jobState string
	}{
		{name: "撤回", state: models.ReseedRolledBack},
		{name: "取消", state: models.ReseedCanceled},
		{name: "核对没过", state: models.ReseedFailed},
		{name: "任务撤回了、记录还没清", state: models.ReseedQueued, jobState: models.TransferRolledBack},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := newPushEnv(t)
			p.dls[2].add("aaaa", "Movie", onDisk("Movie"), 1, downloader.TorrentSeeding)
			p.dls[2].add("bbbb", "Movie", onDisk("Movie"), 1, downloader.TorrentSeeding)
			p.dls[3].add("cccc", "Movie", onDisk("Movie"), 0.4, downloader.TorrentDownloading)
			rec := models.ReseedRecord{
				InfoHash: p.hash, SiteName: "hdsky", SourceHash: "aaaa", DownloaderID: 2, State: tc.state, Origin: "rss",
			}
			if tc.jobState != "" {
				job := models.TorrentTransferJob{
					Kind: models.JobKindReseed, InfoHash: p.hash, TargetDownloaderID: 2, SourceDownloaderID: 2, State: tc.jobState,
				}
				require.NoError(t, p.db.Create(&job).Error)
				rec.JobID = &job.ID
			}
			require.NoError(t, p.db.Create(&rec).Error)
			assert.Equal(t, ptinternal.PushReseedNone, p.check(p.query()).Action)
			assert.Equal(t, tc.state, p.record().State, "记录不动")
			var jobs int64
			require.NoError(t, p.db.Model(&models.TorrentTransferJob{}).Where("state <> ?", models.TransferRolledBack).Count(&jobs).Error)
			assert.Zero(t, jobs, "不建新任务")
		})
	}

	// 暂时的失败（站点不可用、等待结束）：照常找
	f := newPushEnv(t)
	f.dls[2].add("bbbb", "Movie", onDisk("Movie"), 1, downloader.TorrentSeeding)
	require.NoError(t, f.db.Create(&models.ReseedRecord{
		InfoHash: f.hash, SiteName: "hdsky", SourceHash: "aaaa", DownloaderID: 2, State: models.ReseedFailed, Retryable: true, Origin: "rss",
	}).Error)
	res := f.check(f.query())
	require.Equal(t, ptinternal.PushReseedQueued, res.Action)
	assert.Equal(t, "bbbb", f.record().SourceHash)

	// IYUU 建的进行中的任务
	q := newPushEnv(t)
	q.dls[2].add("aaaa", "Movie", onDisk("Movie"), 1, downloader.TorrentSeeding)
	job := models.TorrentTransferJob{Kind: models.JobKindReseed, InfoHash: q.hash, TargetDownloaderID: 2, SourceDownloaderID: 2, State: models.TransferChecking}
	require.NoError(t, q.db.Create(&job).Error)
	require.NoError(t, q.db.Create(&models.ReseedRecord{
		InfoHash: q.hash, SiteName: "hdsky", SourceHash: "aaaa", DownloaderID: 2, State: models.ReseedQueued, JobID: &job.ID,
	}).Error)
	res = q.check(q.query())
	assert.Equal(t, ptinternal.PushReseedQueued, res.Action)
	assert.False(t, res.Created)
	assert.Equal(t, job.ID, res.JobID)
}

// 等到期以后（后台已经把记录改成没成）再推：不再新开一段等待，照常推送；原种子这时下完了照样辅种。
func TestPushReseedNoNewWaitAfterExpiry(t *testing.T) {
	p := newPushEnv(t)
	p.dls[2].add("aaaa", "Movie", onDisk("Movie"), 0.4, downloader.TorrentDownloading)
	require.Equal(t, ptinternal.PushReseedWaiting, p.check(p.query()).Action)
	p.now = p.now.Add(25 * time.Hour)
	p.svc.ExpirePushWaits(p.ctx)
	require.Equal(t, models.ReseedFailed, p.record().State)
	assert.Equal(t, ptinternal.PushReseedNone, p.check(p.query()).Action, "不再等")
	assert.Equal(t, models.ReseedFailed, p.record().State)

	p.dls[2].set("aaaa", func(t *downloader.Torrent, files []downloader.TorrentFile) {
		t.Progress, t.IsCompleted, t.State = 1, true, downloader.TorrentSeeding
		for i := range files {
			files[i].Progress = 1
		}
	})
	p.expire()
	assert.Equal(t, ptinternal.PushReseedQueued, p.check(p.query()).Action, "下完了照样辅种")
}

// 在等的原种子不在了（照常推送）以后又找到一个在下的：最晚等到的时间还是第一次写的。
func TestPushReseedWaitDeadlineKept(t *testing.T) {
	p := newPushEnv(t)
	p.dls[2].add("aaaa", "Movie", onDisk("Movie"), 0.4, downloader.TorrentDownloading)
	require.Equal(t, ptinternal.PushReseedWaiting, p.check(p.query()).Action)
	until := *p.record().WaitUntil
	p.dls[2].mu.Lock()
	p.dls[2].torrents = nil
	p.dls[2].mu.Unlock()
	p.expire()
	require.Equal(t, ptinternal.PushReseedNone, p.check(p.query()).Action)
	require.Equal(t, models.ReseedFailed, p.record().State)

	p.dls[3].add("cccc", "Movie", onDisk("Movie"), 0.5, downloader.TorrentDownloading)
	p.now = p.now.Add(time.Hour)
	require.Equal(t, ptinternal.PushReseedWaiting, p.check(p.query()).Action)
	assert.True(t, until.Equal(*p.record().WaitUntil), "不重新算")
}

// 在等的原种子：这次没查完（下载器读不了、读不到候选的文件列表、等下载器超时、候选太多）时接着等，不当成原种子不在了；
// 读不了的下载器 90 秒内不再读。设置改成照常下载以后不再等。
func TestPushReseedWaitKeptWhenIncomplete(t *testing.T) {
	start := func(t *testing.T) *pushEnv {
		t.Helper()
		p := newPushEnv(t)
		p.dls[2].add("aaaa", "Movie", onDisk("Movie"), 0.4, downloader.TorrentDownloading)
		require.Equal(t, ptinternal.PushReseedWaiting, p.check(p.query()).Action)
		p.expire()
		return p
	}
	stillWaiting := func(t *testing.T, p *pushEnv, ctx context.Context) {
		t.Helper()
		res, err := p.svc.CheckPushReseed(ctx, p.query())
		require.NoError(t, err)
		assert.Equal(t, ptinternal.PushReseedWaiting, res.Action)
		assert.Contains(t, res.Message, "等它下完再辅种")
		assert.Equal(t, models.ReseedWaiting, p.record().State)
	}

	t.Run("下载器读不了", func(t *testing.T) {
		p := start(t)
		p.dls[2].listErr = errors.New("连不上")
		stillWaiting(t, p, p.ctx)
		n := p.dls[2].lists
		stillWaiting(t, p, p.ctx)
		assert.Equal(t, n, p.dls[2].lists, "读不了的 90 秒内不再读")

		dl := models.ReseedPushDownload
		_, err := p.svc.SaveSettings(p.ctx, SettingsUpdate{PushIncomplete: &dl})
		require.NoError(t, err)
		assert.Equal(t, ptinternal.PushReseedNone, p.check(p.query()).Action, "改成照常下载：不等")
		assert.Equal(t, models.ReseedFailed, p.record().State)
	})
	t.Run("读不到候选的文件列表", func(t *testing.T) {
		p := start(t)
		p.dls[2].mu.Lock()
		delete(p.dls[2].files, "aaaa")
		p.dls[2].mu.Unlock()
		stillWaiting(t, p, p.ctx)
	})
	t.Run("等下载器超时", func(t *testing.T) {
		p := start(t)
		release := make(chan struct{})
		t.Cleanup(func() { close(release) })
		p.dls[2].mu.Lock()
		p.dls[2].block = release
		p.dls[2].mu.Unlock()
		ctx, cancel := context.WithTimeout(p.ctx, 200*time.Millisecond)
		defer cancel()
		stillWaiting(t, p, ctx)
	})
	t.Run("候选太多", func(t *testing.T) {
		p := start(t)
		// 目标下载器里有 pushMaxCandidates 个总大小一样、文件不同的种子：在等的原种子照样最先比对，还在下，接着等
		for i := range pushMaxCandidates {
			p.dls[1].add(fmt.Sprintf("d%03d", i), fmt.Sprintf("Other%d", i), map[string]int64{"x.mkv": 101}, 1, downloader.TorrentSeeding)
		}
		stillWaiting(t, p, p.ctx)
	})
}

// 查找范围里有一台下载器卡住（读种子列表不回）：各台同时读，那台只等 pushListTimeout，别的下载器里的同一份数据照样找得到；
// 卡住的那台按读失败缓存，下一次检查不再等它（刷流、订阅每推一个种子都要查，#933 评审）。
func TestPushReseedStuckDownloader(t *testing.T) {
	old := pushListTimeout
	pushListTimeout = 100 * time.Millisecond
	t.Cleanup(func() { pushListTimeout = old })
	p := newPushEnv(t)
	release := make(chan struct{})
	t.Cleanup(func() { close(release) })
	p.dls[1].mu.Lock()
	p.dls[1].block = release
	p.dls[1].mu.Unlock()
	p.dls[3].add("aaaa", "Movie", onDisk("Movie"), 1, downloader.TorrentSeeding)

	// 这次检查自己的时限给足，看是不是等满
	ctx, cancel := context.WithTimeout(p.ctx, 5*time.Second)
	defer cancel()
	start := time.Now()
	res, err := p.svc.CheckPushReseed(ctx, p.query(2))
	require.NoError(t, err)
	assert.Less(t, time.Since(start), 2*time.Second, "不等满整次检查的时限")
	require.Equal(t, ptinternal.PushReseedQueued, res.Action, res.Message)
	assert.Equal(t, uint(3), res.DownloaderID, "排在卡住那台后面的下载器照样读")

	// 卡住的那台按读失败缓存：下一次检查不再等它
	q := p.query(2)
	q.TorrentID, q.DetailID = "guid-2", "78"
	q.InfoHash, q.TorrentData = "", nil
	q.TorrentData, q.InfoHash = torrentWith(t, "Other", map[string]int64{"z.mkv": 5}, "z")
	start = time.Now()
	res, err = p.svc.CheckPushReseed(ctx, q)
	require.NoError(t, err)
	assert.Less(t, time.Since(start), pushListTimeout/2, "卡住的那台不再等")
	assert.Equal(t, ptinternal.PushReseedNone, res.Action)
}

// 取下载器本身卡住（等重连）：也只等 pushListTimeout，别的下载器里的同一份数据照样找到；超时按读失败缓存，
// 下一次检查不再等它（#933 P1b 后续评审）。
func TestPushReseedStuckDownloaderLookup(t *testing.T) {
	old := pushListTimeout
	pushListTimeout = 100 * time.Millisecond
	t.Cleanup(func() { pushListTimeout = old })
	p := newPushEnv(t)
	p.dls[3].add("aaaa", "Movie", onDisk("Movie"), 1, downloader.TorrentSeeding)
	names := map[uint]string{1: "qb", 2: "保种", 3: "tr"}
	var lookups atomic.Int32
	dls := transfer.DownloadersFunc(func(ctx context.Context, id uint) (downloader.Downloader, models.DownloaderSetting, error) {
		if id == 1 {
			lookups.Add(1)
			<-ctx.Done() // 等重连，直到调用方的时限到了
			return nil, models.DownloaderSetting{}, ctx.Err()
		}
		return p.dls[id], models.DownloaderSetting{ID: id, Name: names[id]}, nil
	})
	tr := transfer.New(transfer.Config{DB: p.db, Downloaders: dls, Now: func() time.Time { return p.now }})
	p.svc = New(Config{DB: p.db, Cipher: plainCipher{}, Transfer: tr, Downloaders: dls, Now: func() time.Time { return p.now }})

	ctx, cancel := context.WithTimeout(p.ctx, 5*time.Second)
	defer cancel()
	start := time.Now()
	res, err := p.svc.CheckPushReseed(ctx, p.query(2))
	require.NoError(t, err)
	assert.Less(t, time.Since(start), 2*time.Second, "不等满整次检查的时限")
	require.Equal(t, ptinternal.PushReseedQueued, res.Action, res.Message)
	assert.Equal(t, uint(3), res.DownloaderID)

	q := p.query(2)
	q.TorrentID, q.DetailID = "guid-2", "78"
	q.TorrentData, q.InfoHash = torrentWith(t, "Other", map[string]int64{"z.mkv": 5}, "z")
	p.svc.ForgetPushList(1) // 推送往卡住的那台加了种子：等它超时的结果照样留着
	start = time.Now()
	_, err = p.svc.CheckPushReseed(ctx, q)
	require.NoError(t, err)
	assert.Less(t, time.Since(start), pushListTimeout/2, "卡住的那台不再等")
	assert.EqualValues(t, 1, lookups.Load(), "缓存期里不再取那台下载器")
}

// 读得慢的下载器缓存过期以后重读，读到一半推送往它里面加了种子（缓存失效、代数变了）：这次读超时的结果照样存，下一次检查
// 不再等满时限（以前代数一变就不存，两个入口交替往它里面推时每次检查都等满，#933 刷流评审）。
func TestPushReseedTimeoutStoredAcrossForget(t *testing.T) {
	old := pushListTimeout
	pushListTimeout = 100 * time.Millisecond
	t.Cleanup(func() { pushListTimeout = old })
	p := brushEnv(t)
	entered := make(chan *pushDLFake, 1)
	release := make(chan struct{})
	t.Cleanup(func() { close(release) })
	p.dls[2].mu.Lock()
	p.dls[2].block, p.dls[2].entered = release, entered
	p.dls[2].mu.Unlock()
	done := make(chan struct{})
	go func() {
		defer close(done)
		_, _ = p.svc.CheckPushReseed(p.ctx, p.skipQuery())
	}()
	<-entered
	p.svc.ForgetPushList(2)
	<-done
	l, ok := p.svc.cachedPushList(2)
	require.True(t, ok, "超时的结果存下了")
	assert.True(t, l.timedOut)
	start := time.Now()
	assert.Equal(t, ptinternal.PushReseedNone, p.check(p.skipQuery()).Action)
	assert.Less(t, time.Since(start), pushListTimeout, "不再等满时限")
}

// 读种子列表比 pushListTimeout 慢、但读得完的下载器：这次超时，读完以后结果存进缓存，下一次检查用它找到数据
// （以前晚到的结果丢掉，这样的下载器永远不参与，#933 P1b 后续评审）。
func TestPushReseedSlowListCachedLate(t *testing.T) {
	old := pushListTimeout
	pushListTimeout = 100 * time.Millisecond
	t.Cleanup(func() { pushListTimeout = old })
	p := newPushEnv(t)
	p.dls[2].add("aaaa", "Movie", onDisk("Movie"), 1, downloader.TorrentSeeding)
	release := make(chan struct{})
	p.dls[2].mu.Lock()
	p.dls[2].block = release
	p.dls[2].mu.Unlock()

	res := p.check(p.query(1))
	assert.Equal(t, ptinternal.PushReseedNone, res.Action, "这次没等到 2 号的列表")
	close(release)
	require.Eventually(t, func() bool {
		l, ok := p.svc.cachedPushList(2)
		return ok && l.err == nil && len(l.torrents) == 1
	}, 5*time.Second, 5*time.Millisecond, "读完的列表存进缓存")
	res = p.check(p.query(1))
	require.Equal(t, ptinternal.PushReseedQueued, res.Action, res.Message)
	assert.Equal(t, uint(2), res.DownloaderID)
	assert.Equal(t, 1, p.dls[2].lists, "用的是晚到的那次，不重读")
}

// 读得慢的下载器这次超时以后，推送往它里面加了种子：超时的结果不丢，下一次检查不再等它；那次读晚到的列表照旧存、照旧用
// （以前推送一加种子就丢掉，每次检查都要等满时限、这台一直查不到，#933 刷流评审）。
func TestPushReseedSlowListSurvivesForget(t *testing.T) {
	old := pushListTimeout
	pushListTimeout = 100 * time.Millisecond
	t.Cleanup(func() { pushListTimeout = old })
	p := newPushEnv(t)
	p.dls[2].add("aaaa", "Movie", onDisk("Movie"), 1, downloader.TorrentSeeding)
	release := make(chan struct{})
	p.dls[2].mu.Lock()
	p.dls[2].block = release
	p.dls[2].mu.Unlock()

	require.Equal(t, ptinternal.PushReseedNone, p.check(p.query(1)).Action, "这次没等到 2 号的列表")
	p.svc.ForgetPushList(2) // 推送往 2 号里加了别的种子
	start := time.Now()
	assert.Equal(t, ptinternal.PushReseedNone, p.check(p.query(1)).Action)
	assert.Less(t, time.Since(start), pushListTimeout, "缓存期里不再等它")
	close(release)
	require.Eventually(t, func() bool {
		l, ok := p.svc.cachedPushList(2)
		return ok && l.err == nil && len(l.torrents) == 1
	}, 5*time.Second, 5*time.Millisecond, "晚到的列表存进缓存")
	p.svc.ForgetPushList(2) // 又往 2 号里加了一个：晚到的列表留着
	res := p.check(p.query(1))
	require.Equal(t, ptinternal.PushReseedQueued, res.Action, res.Message)
	assert.Equal(t, 1, p.dls[2].lists, "用的是晚到的那次")
}

// 按时读完的列表：推送往这台加了种子以后丢掉，下一次检查重读、看得到刚加的（只查不辅种不收）。调用方自己结束了（取消）
// 才读完的列表不算晚到，加了种子以后照常丢（#933 刷流评审）。
func TestPushReseedForgetDropsOnTimeList(t *testing.T) {
	p := brushEnv(t)
	require.Equal(t, ptinternal.PushReseedNone, p.check(p.skipQuery()).Action)
	p.dls[2].add("aaaa", "Movie", onDisk("Movie"), 0.5, downloader.TorrentDownloading)
	p.svc.ForgetPushList(2)
	assert.Equal(t, ptinternal.PushReseedSameData, p.check(p.skipQuery()).Action)
	assert.Equal(t, 2, p.dls[2].lists)

	old := pushListTimeout
	pushListTimeout = 5 * time.Second
	t.Cleanup(func() { pushListTimeout = old })
	c := brushEnv(t)
	entered := make(chan *pushDLFake, 1)
	release := make(chan struct{})
	c.dls[2].mu.Lock()
	c.dls[2].block, c.dls[2].entered = release, entered
	c.dls[2].mu.Unlock()
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		_, _ = c.svc.CheckPushReseed(ctx, c.skipQuery())
	}()
	<-entered
	cancel()
	<-done
	close(release)
	require.Eventually(t, func() bool {
		l, ok := c.svc.cachedPushList(2)
		return ok && l.err == nil
	}, 5*time.Second, 5*time.Millisecond)
	l, _ := c.svc.cachedPushList(2)
	assert.False(t, l.late, "调用方取消的不算晚到")
	c.dls[2].mu.Lock()
	c.dls[2].block, c.dls[2].entered = nil, nil
	c.dls[2].mu.Unlock()
	c.dls[2].add("aaaa", "Movie", onDisk("Movie"), 0.5, downloader.TorrentDownloading)
	c.svc.ForgetPushList(2)
	assert.Equal(t, ptinternal.PushReseedSameData, c.check(c.skipQuery()).Action, "加了种子以后重读")
}

// PushReseedEnabled：设置开着、来源里选了这个入口才算查（刷流用它决定记下的「别处已有相同数据」还用不用）。
func TestPushReseedEnabled(t *testing.T) {
	p := newPushEnv(t)
	assert.True(t, p.svc.PushReseedEnabled(p.ctx, ptinternal.SourceKindRSS), "默认的来源里有 RSS")
	assert.False(t, p.svc.PushReseedEnabled(p.ctx, ptinternal.SourceKindBrush), "默认不选刷流")
	_, err := p.svc.SaveSettings(p.ctx, SettingsUpdate{PushSources: &[]string{ptinternal.SourceKindBrush}})
	require.NoError(t, err)
	assert.True(t, p.svc.PushReseedEnabled(p.ctx, ptinternal.SourceKindBrush))
	off := false
	_, err = p.svc.SaveSettings(p.ctx, SettingsUpdate{PushEnabled: &off})
	require.NoError(t, err)
	assert.False(t, p.svc.PushReseedEnabled(p.ctx, ptinternal.SourceKindBrush), "关掉推送前辅种")
}

// 缓存不被更早开始的那次读盖掉：一次读超时记下的失败（时间是开始读的时候）晚于另一次读完的列表写进来时，留着列表。
func TestStorePushListKeepsNewer(t *testing.T) {
	p := newPushEnv(t)
	list := pushList{at: p.now, torrents: []downloader.Torrent{{InfoHash: "aaaa"}}}
	p.svc.storePushList(2, list, 0)
	p.svc.storePushList(2, pushList{at: p.now.Add(-time.Second), err: errors.New("等下载器超时")}, 0)
	got, ok := p.svc.cachedPushList(2)
	require.True(t, ok)
	assert.NoError(t, got.err)
	assert.Len(t, got.torrents, 1)
	p.svc.storePushList(2, pushList{at: p.now, err: errors.New("读不了")}, 0)
	got, _ = p.svc.cachedPushList(2)
	assert.Error(t, got.err, "一样新的照常盖")

	// 读开始以后缓存被丢掉过（推送刚加了种子）：这次读的结果不存，下一次现读
	p.svc.dropPushList(2)
	p.svc.storePushList(2, list, p.svc.pushListGen(2))
	gen := p.svc.pushListGen(2)
	p.svc.ForgetPushList(2)
	_, ok = p.svc.cachedPushList(2)
	assert.False(t, ok, "推送加了种子：丢掉缓存的列表")
	p.svc.storePushList(2, list, gen)
	_, ok = p.svc.cachedPushList(2)
	assert.False(t, ok, "丢掉以前开始的读不存")
	p.svc.storePushList(2, list, p.svc.pushListGen(2))
	_, ok = p.svc.cachedPushList(2)
	assert.True(t, ok)

	// 缓存的是等这台超时：推送加了种子也不动（那台读得慢，丢掉的话下一次又要等满时限），以前开始的读晚到的列表照旧存
	p.svc.storePushList(2, pushList{at: p.now, err: errors.New("等下载器超时"), timedOut: true}, p.svc.pushListGen(2))
	gen = p.svc.pushListGen(2)
	p.svc.ForgetPushList(2)
	got, ok = p.svc.cachedPushList(2)
	require.True(t, ok, "读失败的结果留着")
	assert.Error(t, got.err)
	p.svc.storePushList(2, pushList{at: p.now, torrents: list.torrents, late: true}, gen)
	got, ok = p.svc.cachedPushList(2)
	require.True(t, ok)
	assert.NoError(t, got.err, "晚到的列表照旧存")
	p.svc.ForgetPushList(2)
	_, ok = p.svc.cachedPushList(2)
	assert.True(t, ok, "晚到的列表也不丢")

	// 很快就报错的失败（连不上等）照常丢：加得进种子说明好了，下一次检查重读
	p.svc.storePushList(2, pushList{at: p.now, err: errors.New("connection refused")}, p.svc.pushListGen(2))
	got, ok = p.svc.cachedPushList(2)
	require.True(t, ok)
	require.Error(t, got.err)
	p.svc.ForgetPushList(2)
	_, ok = p.svc.cachedPushList(2)
	assert.False(t, ok, "很快报错的失败照常丢")

	// 过了缓存期的超时、晚到的照常丢，加代数：这时正在读的那次按时读完也不存（读开始时还没有刚加的种子）
	p.svc.storePushList(2, pushList{at: p.now, torrents: list.torrents, late: true}, p.svc.pushListGen(2))
	p.now = p.now.Add(pushListTTL + time.Second)
	gen = p.svc.pushListGen(2)
	p.svc.ForgetPushList(2)
	p.svc.storePushList(2, pushList{at: p.now, torrents: list.torrents}, gen)
	_, ok = p.svc.cachedPushList(2)
	assert.False(t, ok, "过期的晚到列表不挡失效")
}

// 各台下载器同时读：两台都卡住时同时在等，不是一台等完再读下一台（一台卡住会把整次检查的时限用完）。
func TestPushReseedReadsDownloadersConcurrently(t *testing.T) {
	old := pushListTimeout
	pushListTimeout = 3 * time.Second
	t.Cleanup(func() { pushListTimeout = old })
	p := newPushEnv(t)
	release := make(chan struct{})
	entered := make(chan *pushDLFake, 3)
	for _, id := range []uint{1, 2} {
		d := p.dls[id]
		d.mu.Lock()
		d.block, d.entered = release, entered
		d.mu.Unlock()
	}
	done := make(chan struct{})
	go func() {
		_, _ = p.svc.CheckPushReseed(p.ctx, p.query(2))
		close(done)
	}()
	got := map[*pushDLFake]bool{}
	deadline := time.After(time.Second)
	for len(got) < 2 {
		select {
		case d := <-entered:
			got[d] = true
		case <-deadline:
			close(release)
			<-done
			t.Fatalf("两台下载器没有同时读：只有 %d 台开始了", len(got))
		}
	}
	close(release)
	<-done
}

// 目标下载器里有相同数据时优先它；一台下载器读不到时照样在别的下载器里找；列表缓存 90 秒，建了任务以后那台重读。
func TestPushReseedScopeAndCache(t *testing.T) {
	p := newPushEnv(t)
	p.dls[2].add("aaaa", "Movie", onDisk("Movie"), 1, downloader.TorrentSeeding)
	p.dls[1].add("cccc", "Movie", onDisk("Movie"), 1, downloader.TorrentSeeding)
	res := p.check(p.query())
	require.Equal(t, ptinternal.PushReseedQueued, res.Action)
	assert.Equal(t, uint(1), res.DownloaderID, "目标下载器里的优先")

	q := newPushEnv(t)
	q.dls[1].listErr = errors.New("连不上")
	q.dls[3].add("aaaa", "Movie", onDisk("Movie"), 1, downloader.TorrentSeeding)
	res = q.check(q.query())
	require.Equal(t, ptinternal.PushReseedQueued, res.Action, res.Message)
	assert.Equal(t, uint(3), res.DownloaderID)

	// 缓存：没找到时 90 秒内不重读；过了重读
	c := newPushEnv(t)
	c.check(c.query())
	c.check(c.query())
	assert.Equal(t, 1, c.dls[2].lists, "90 秒内不重读")
	c.expire()
	c.check(c.query())
	assert.Equal(t, 2, c.dls[2].lists)
	// 只查选中的下载器
	ids := []uint{2}
	_, err := c.svc.SaveSettings(c.ctx, SettingsUpdate{PushDownloaderIDs: &ids})
	require.NoError(t, err)
	c.expire()
	c.check(c.query())
	assert.Equal(t, 2, c.dls[3].lists, "范围外的下载器不读")
	// 建了任务以后那台重读
	c.dls[2].add("aaaa", "Movie", onDisk("Movie"), 1, downloader.TorrentSeeding)
	c.expire()
	require.Equal(t, ptinternal.PushReseedQueued, c.check(c.query()).Action)
	before := c.dls[2].lists
	_, _ = c.svc.pushTorrents(c.ctx, c.ctx, 2, c.dls[2], false)
	assert.Equal(t, before+1, c.dls[2].lists, "建了任务以后那台的缓存清掉")
}

// PushReseedState：进行中、成了、没成、没有记录；ExpirePushWaits 把到期的等待改成没成。
func TestPushReseedStateAndExpire(t *testing.T) {
	p := newPushEnv(t)
	key := ptinternal.PushReseedKey{Site: "HDSky", Hash: strings.ToUpper(p.hash)}
	assert.Equal(t, "", p.svc.PushReseedState(p.ctx, key).Result)
	p.dls[2].add("aaaa", "Movie", onDisk("Movie"), 1, downloader.TorrentSeeding)
	res := p.check(p.query())
	require.Equal(t, ptinternal.PushReseedQueued, res.Action)
	st := p.svc.PushReseedState(p.ctx, key)
	assert.Equal(t, "active", st.Result)
	assert.Equal(t, "保种", st.DownloaderName)
	assert.Equal(t, ptinternal.SourceKindRSS, st.Origin, "记下是哪个入口推的")
	assert.True(t, st.Pending())
	assert.Equal(t, "active", p.svc.PushReseedState(p.ctx, ptinternal.PushReseedKey{Site: "hdsky", TorrentID: "77"}).Result, "按站内编号也找得到")
	require.NoError(t, p.db.Model(&models.TorrentTransferJob{}).Where("id = ?", res.JobID).Update("state", models.TransferDone).Error)
	assert.Equal(t, "done", p.svc.PushReseedState(p.ctx, key).Result)
	require.NoError(t, p.db.Model(&models.TorrentTransferJob{}).Where("id = ?", res.JobID).Update("state", models.TransferRolledBack).Error)
	st = p.svc.PushReseedState(p.ctx, key)
	assert.Equal(t, "failed", st.Result)
	assert.False(t, st.Pending())

	q := newPushEnv(t)
	q.dls[2].add("aaaa", "Movie", onDisk("Movie"), 0.4, downloader.TorrentDownloading)
	require.Equal(t, ptinternal.PushReseedWaiting, q.check(q.query()).Action)
	q.svc.ExpirePushWaits(q.ctx)
	assert.Equal(t, models.ReseedWaiting, q.record().State, "还没到期")
	q.now = q.now.Add(25 * time.Hour)
	q.svc.ExpirePushWaits(q.ctx)
	r := q.record()
	assert.Equal(t, models.ReseedFailed, r.State)
	assert.True(t, r.Retryable)
}

// 记录：按来源筛（iyuu、push，别的报错）；在等的结果是 waiting，能筛、不能重试、能删。
func TestPushReseedRecords(t *testing.T) {
	p := newPushEnv(t)
	p.dls[2].add("aaaa", "Movie", onDisk("Movie"), 0.4, downloader.TorrentDownloading)
	require.Equal(t, ptinternal.PushReseedWaiting, p.check(p.query()).Action)
	require.NoError(t, p.db.Create(&models.ReseedRecord{InfoHash: "iyuu1", SiteName: "hdsky", State: models.ReseedFailed}).Error)
	push := p.records(RecordFilter{Origin: OriginPush})
	require.Len(t, push, 1)
	assert.Equal(t, RecordWaiting, push[0].Result)
	assert.Equal(t, ptinternal.SourceKindRSS, push[0].Origin)
	iy := p.records(RecordFilter{Origin: OriginIYUU})
	require.Len(t, iy, 1)
	assert.Equal(t, "iyuu1", iy[0].InfoHash)
	require.Len(t, p.records(RecordFilter{Result: RecordWaiting}), 1)
	_, err := p.svc.Records(p.ctx, RecordFilter{Origin: "bogus"}, 1, 10)
	assert.ErrorIs(t, err, ErrInvalid)
	assert.False(t, RecordRetryable(RecordWaiting))
	assert.ErrorIs(t, p.svc.CheckRetry(p.ctx, []uint{push[0].ID}), ErrNothingToRetry)
	del, err := p.svc.DeleteRecords(p.ctx, []uint{push[0].ID})
	require.NoError(t, err)
	assert.EqualValues(t, 1, del.Deleted)
}

// 设置：默认的来源与做法；旧页面不带推送项保存时保留；来源与做法不对报错；开着却没有来源报错；不要 token 也能开。
func TestPushReseedSettings(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	got, err := e.svc.Settings(ctx)
	require.NoError(t, err)
	assert.False(t, got.PushEnabled)
	assert.Equal(t, models.ReseedPushDefaultSources, got.PushSources)
	assert.Empty(t, got.PushDownloaderIDs)
	assert.Equal(t, models.ReseedPushWait, got.PushIncomplete)

	yes := true
	srcs := []string{"free_watch", "free_watch"}
	ids := []uint{2, 0, 2, 1}
	dl := models.ReseedPushDownload
	got, err = e.svc.SaveSettings(ctx, SettingsUpdate{PushEnabled: &yes, PushSources: &srcs, PushDownloaderIDs: &ids, PushIncomplete: &dl})
	require.NoError(t, err, "不要 token 也能开推送前辅种")
	assert.True(t, got.PushEnabled)
	assert.Equal(t, []string{"free_watch"}, got.PushSources)
	assert.Equal(t, []uint{2, 1}, got.PushDownloaderIDs)
	assert.Equal(t, models.ReseedPushDownload, got.PushIncomplete)

	got, err = e.svc.SaveSettings(ctx, SettingsUpdate{IntervalHours: 6})
	require.NoError(t, err)
	assert.True(t, got.PushEnabled, "旧页面不带推送项：保留")
	assert.Equal(t, []string{"free_watch"}, got.PushSources)
	assert.Equal(t, []uint{2, 1}, got.PushDownloaderIDs)

	bad := []string{"bogus"}
	_, err = e.svc.SaveSettings(ctx, SettingsUpdate{PushSources: &bad})
	assert.ErrorIs(t, err, ErrInvalid)
	all := []string{"rss", "free_watch", "subscribe", "brush"}
	got, err = e.svc.SaveSettings(ctx, SettingsUpdate{PushSources: &all})
	require.NoError(t, err, "订阅、刷流也能选")
	assert.Equal(t, all, got.PushSources)
	empty := []string{}
	_, err = e.svc.SaveSettings(ctx, SettingsUpdate{PushSources: &empty})
	assert.ErrorIs(t, err, ErrInvalid, "开着时至少一个来源")
	no := false
	_, err = e.svc.SaveSettings(ctx, SettingsUpdate{PushEnabled: &no, PushSources: &empty})
	assert.NoError(t, err, "关着时可以不选")
	odd := "later"
	_, err = e.svc.SaveSettings(ctx, SettingsUpdate{PushIncomplete: &odd})
	assert.ErrorIs(t, err, ErrInvalid)
}

// 重试推送前辅种的记录：照 IYUU 重试从站点下种子，任务的来源是 push，种子记录的编号是入口那条的。
func TestPushReseedRetry(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	data, hash := torrentWith(t, "Movie", map[string]int64{"a.mkv": 100, "sub/b.srt": 1}, "retry")
	e.site.data["77"] = data
	e.dl.files[e.srcHash] = []downloader.TorrentFile{{Name: "Movie/a.mkv", Size: 100, Progress: 1, Priority: 1}, {Name: "Movie/sub/b.srt", Size: 1, Progress: 1, Priority: 1}}
	require.NoError(t, e.db.Create(&models.TorrentInfo{SiteName: "hdsky", TorrentID: "guid-1", TorrentHash: &hash}).Error)
	rec := models.ReseedRecord{
		InfoHash: hash, SiteName: "hdsky", TorrentID: "77", SourceHash: e.srcHash, DownloaderID: 1, Name: "Movie",
		State: models.ReseedFailed, Retryable: true, Origin: ptinternal.SourceKindFreeWatch,
	}
	require.NoError(t, e.db.Create(&rec).Error)
	res, err := e.svc.Retry(ctx, RunOptions{}, []uint{rec.ID})
	require.NoError(t, err)
	require.Equal(t, 1, res.Created, res.Summary())
	var job models.TorrentTransferJob
	require.NoError(t, e.db.Where("info_hash = ?", hash).First(&job).Error)
	assert.Equal(t, models.JobOriginPush, job.Origin)
	assert.Equal(t, "guid-1", job.TorrentID)
	var after models.ReseedRecord
	require.NoError(t, e.db.First(&after, rec.ID).Error)
	assert.Equal(t, ptinternal.SourceKindFreeWatch, after.Origin, "IYUU 的写法不改来源")
}

// 别的下载器里同一个种子是刷流任务正在管的（按刷流记录认，同自动删种）：不算已经有了，刷流按自己的规则随时会删。
// 交还了的（记录已经不是 active，或者没有记录、只剩标签）算已有，不再下一份（#933 评审）。
func TestPushReseedElsewhereIgnoresBrush(t *testing.T) {
	p := newPushEnv(t)
	p.dls[2].add(p.hash, "Movie", onDisk("Movie"), 1, downloader.TorrentSeeding)
	p.dls[2].set(p.hash, func(t *downloader.Torrent, _ []downloader.TorrentFile) { t.Tags = "hdsky,pt-tools-brush" })
	assert.Equal(t, ptinternal.PushReseedElsewhere, p.check(p.query()).Action, "没有刷流记录表：只看标签不算")

	require.NoError(t, p.db.AutoMigrate(&models.BrushTask{}, &models.BrushTorrent{}))
	p.expire()
	assert.Equal(t, ptinternal.PushReseedElsewhere, p.check(p.query()).Action, "只有标签、没有刷流记录：算已有")
	task := models.BrushTask{Name: "刷流", SiteName: "hdsky", DownloaderID: 2, Enabled: true}
	require.NoError(t, p.db.Create(&task).Error)
	bt := models.BrushTorrent{TaskID: task.ID, SiteName: "hdsky", TorrentID: "1", InfoHash: strings.ToUpper(p.hash), State: models.BrushTorrentActive}
	require.NoError(t, p.db.Create(&bt).Error)
	p.expire()
	assert.NotEqual(t, ptinternal.PushReseedElsewhere, p.check(p.query()).Action, "刷流正在管：不算已有")
	require.NoError(t, p.db.Model(&bt).Update("state", models.BrushTorrentGone).Error)
	p.expire()
	assert.Equal(t, ptinternal.PushReseedElsewhere, p.check(p.query()).Action, "交还了：算已有")
}

// 已经有这个种子的下载器里不挑原种子（辅种加不进去，建了任务也只会失败、改写那条辅种记录，#933 后续评审）：
// 刷流在管的同一个种子所在的那台里有文件相同的种子时，挑别的下载器里的；没有别的就照常推送。
func TestPushReseedSkipsDownloaderHoldingTorrent(t *testing.T) {
	p := newPushEnv(t)
	require.NoError(t, p.db.AutoMigrate(&models.BrushTask{}, &models.BrushTorrent{}))
	task := models.BrushTask{Name: "刷流", SiteName: "hdsky", DownloaderID: 2, Enabled: true}
	require.NoError(t, p.db.Create(&task).Error)
	require.NoError(t, p.db.Create(&models.BrushTorrent{TaskID: task.ID, SiteName: "hdsky", TorrentID: "1", InfoHash: p.hash, State: models.BrushTorrentActive}).Error)
	p.dls[2].add(p.hash, "Movie", onDisk("Movie"), 1, downloader.TorrentSeeding)
	p.dls[2].add("aaaa", "Movie", onDisk("Movie"), 1, downloader.TorrentSeeding)
	res := p.check(p.query())
	assert.Equal(t, ptinternal.PushReseedNone, res.Action, "只有那台里有文件相同的：照常推送 %+v", res)

	p.dls[3].add("cccc", "Movie", onDisk("Movie"), 1, downloader.TorrentSeeding)
	p.expire()
	res = p.check(p.query())
	require.Equal(t, ptinternal.PushReseedQueued, res.Action, res.Message)
	assert.Equal(t, uint(3), res.DownloaderID, "挑没有这个种子的下载器")
}

// 网页推送选了几台下载器（推送前辅种按选的全部挑），同一个种子已经在选的另一台里、那台里也有文件相同的种子：
// 改为辅种不在那台里建任务（加不进去），也不改写那条已经成了的辅种记录（#933 手动推送第二轮复核）。
func TestPushReseedForceSkipsSelectedDownloaderHoldingTorrent(t *testing.T) {
	p := newPushEnv(t)
	_, err := p.svc.SaveSettings(p.ctx, SettingsUpdate{PushSources: &[]string{ptinternal.SourceKindManual}})
	require.NoError(t, err)
	p.dls[2].add(p.hash, "Movie", onDisk("Movie"), 1, downloader.TorrentSeeding)
	p.dls[2].add("aaaa", "Movie", onDisk("Movie"), 1, downloader.TorrentSeeding)
	done := models.ReseedRecord{InfoHash: p.hash, SiteName: "hdsky", TorrentID: "77", SourceHash: "aaaa", DownloaderID: 2, State: models.ReseedDone}
	require.NoError(t, p.db.Create(&done).Error)
	q := p.query(1, 2)
	q.Source = ptinternal.SourceKindManual
	for _, mode := range []ptinternal.ReseedCheckMode{ptinternal.ReseedCheckAsk, ptinternal.ReseedCheckForce} {
		q.Mode = mode
		res := p.check(q)
		assert.NotEqual(t, ptinternal.PushReseedQueued, res.Action, "%s: %+v", mode, res)
		assert.NotEqual(t, ptinternal.PushReseedFound, res.Action, "%s：先问也不报能改为辅种", mode)
		p.expire()
	}
	var n int64
	require.NoError(t, p.db.Model(&models.TorrentTransferJob{}).Count(&n).Error)
	assert.Zero(t, n, "不建任务")
	var got models.ReseedRecord
	require.NoError(t, p.db.First(&got, done.ID).Error)
	assert.Equal(t, models.ReseedDone, got.State, "已经成了的记录不改")
	assert.Empty(t, got.Origin)
}

// 「没看清接着等」只看在等的那个原种子（#933 第二轮评审）：别的下载器读不了时，原种子暂停、停止、删掉照样结束等待、
// 照常推送；原种子所在的下载器读不了才接着等。候选再多，在等的那个原种子也最先比对：下完了照样辅种。
// PushReseedState 的「可以再推」同一个规则：暂停、停止的原种子、删掉或停用的下载器都算可以再推。
func TestPushReseedWaitOnlyForItsSource(t *testing.T) {
	start := func(t *testing.T) *pushEnv {
		t.Helper()
		p := newPushEnv(t)
		p.dls[2].add("aaaa", "Movie", onDisk("Movie"), 0.4, downloader.TorrentDownloading)
		require.Equal(t, ptinternal.PushReseedWaiting, p.check(p.query()).Action)
		p.dls[3].listErr = errors.New("连不上") // 不相干的下载器
		p.expire()
		return p
	}
	ready := func(p *pushEnv) bool {
		return p.svc.PushReseedState(p.ctx, ptinternal.PushReseedKey{Site: "hdsky", Hash: p.hash}).Ready
	}
	for name, change := range map[string]func(p *pushEnv){
		"暂停": func(p *pushEnv) {
			p.dls[2].set("aaaa", func(t *downloader.Torrent, _ []downloader.TorrentFile) { t.State = downloader.TorrentPaused })
		},
		"停止": func(p *pushEnv) {
			p.dls[2].set("aaaa", func(t *downloader.Torrent, _ []downloader.TorrentFile) { t.State = downloader.TorrentStopped })
		},
		"删掉": func(p *pushEnv) {
			p.dls[2].mu.Lock()
			p.dls[2].torrents = nil
			p.dls[2].mu.Unlock()
		},
	} {
		t.Run(name, func(t *testing.T) {
			p := start(t)
			change(p)
			assert.True(t, ready(p), "可以再推")
			assert.Equal(t, ptinternal.PushReseedNone, p.check(p.query()).Action)
			assert.Equal(t, models.ReseedFailed, p.record().State)
		})
	}
	t.Run("还在下：接着等", func(t *testing.T) {
		p := start(t)
		assert.False(t, ready(p))
		assert.Equal(t, ptinternal.PushReseedWaiting, p.check(p.query()).Action)
	})
	t.Run("下载器删掉或者停用了：可以再推", func(t *testing.T) {
		p := start(t)
		require.NoError(t, p.db.Model(&models.DownloaderSetting{}).Where("id = ?", 2).Update("enabled", false).Error)
		delete(p.dls, 2)
		assert.True(t, ready(p))
		assert.Equal(t, ptinternal.PushReseedNone, p.check(p.query()).Action)
	})
	t.Run("下载器暂时读不了：接着等", func(t *testing.T) {
		p := start(t)
		delete(p.dls, 2) // 设置里还开着，只是连不上
		assert.False(t, ready(p))
		assert.Equal(t, ptinternal.PushReseedWaiting, p.check(p.query()).Action)
	})
	t.Run("候选很多：在等的原种子最先比对，下完了照样辅种", func(t *testing.T) {
		p := start(t)
		for i := range pushMaxCandidates + 2 {
			p.dls[1].add(fmt.Sprintf("d%03d", i), fmt.Sprintf("Other%d", i), map[string]int64{"x.mkv": 101}, 1, downloader.TorrentSeeding)
		}
		p.dls[2].set("aaaa", func(t *downloader.Torrent, files []downloader.TorrentFile) {
			t.Progress, t.IsCompleted, t.State = 1, true, downloader.TorrentSeeding
			for i := range files {
				files[i].Progress = 1
			}
		})
		assert.True(t, ready(p))
		res := p.check(p.query())
		require.Equal(t, ptinternal.PushReseedQueued, res.Action, res.Message)
		assert.Equal(t, uint(2), res.DownloaderID)
	})
}

// 查完候选以后原种子才开始转移：建任务的事务里再挡一次，不建、不写记录，照常推送（同 IYUU 辅种，#974 第五轮）。
func TestPushReseedSourceTransferStartedAfterSearch(t *testing.T) {
	p := newPushEnv(t)
	p.dls[2].add("aaaa", "Movie", onDisk("Movie"), 1, downloader.TorrentSeeding)
	files := p.dls[2].files["aaaa"]
	p.dls[2].mu.Lock()
	p.dls[2].files = nil // 读文件列表时插进一个转移任务
	p.dls[2].mu.Unlock()
	p.dls[2].onFiles = func() {
		require.NoError(t, p.db.Create(&models.TorrentTransferJob{InfoHash: "aaaa", State: models.TransferPending, SourceDownloaderID: 2, TargetDownloaderID: 3}).Error)
	}
	p.dls[2].mu.Lock()
	p.dls[2].files = map[string][]downloader.TorrentFile{"aaaa": files}
	p.dls[2].mu.Unlock()
	res := p.check(p.query())
	assert.Equal(t, ptinternal.PushReseedNone, res.Action, res.Message)
	assert.Zero(t, p.record().ID, "不写记录")
	var n int64
	require.NoError(t, p.db.Model(&models.TorrentTransferJob{}).Where("kind = ?", models.JobKindReseed).Count(&n).Error)
	assert.Zero(t, n, "不建辅种任务")
}

// 辅种没成时 PushReseedState 写的是任务上的原因（校验没到 100% 等），不是建任务时的「已改为辅种……」（#933 订阅评审）。
func TestPushReseedStateFailureReason(t *testing.T) {
	p := newPushEnv(t)
	p.dls[2].add("aaaa", "Movie", onDisk("Movie"), 1, downloader.TorrentSeeding)
	res := p.check(p.query())
	require.Equal(t, ptinternal.PushReseedQueued, res.Action)
	key := ptinternal.PushReseedKey{Site: "hdsky", Hash: p.hash}
	assert.Contains(t, p.svc.PushReseedState(p.ctx, key).Message, "已改为辅种")
	require.NoError(t, p.db.Model(&models.TorrentTransferJob{}).Where("id = ?", res.JobID).
		Updates(map[string]any{"state": models.TransferRolledBack, "message": "校验只到 93%，撤回了这次加的种子"}).Error)
	st := p.svc.PushReseedState(p.ctx, key)
	assert.Equal(t, "failed", st.Result)
	assert.Equal(t, "校验只到 93%，撤回了这次加的种子", st.Message)
}
