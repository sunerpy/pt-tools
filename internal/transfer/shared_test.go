package transfer

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/sunerpy/pt-tools/models"
	"github.com/sunerpy/pt-tools/thirdpart/downloader"
)

// flatIn 把种子改成 qBittorrent 不建子文件夹的多文件种子（内容路径就是保存路径），文件列表是 files。
func (e *env) flatIn(dl *fakeDL, h, dir string, files ...string) {
	e.t.Helper()
	dl.set(h, func(t *downloader.Torrent) { t.SavePath, t.ContentPath = dir, dir })
	list := []downloader.TorrentFile{}
	for _, f := range files {
		list = append(list, downloader.TorrentFile{Name: f, Size: 1, Progress: 1, Priority: 1})
	}
	dl.mu.Lock()
	if dl.fileList == nil {
		dl.fileList = map[string][]downloader.TorrentFile{}
	}
	dl.fileList[h] = list
	dl.mu.Unlock()
}

// pendingReseed 在源下载器上建一个进行中的辅种任务（在校验、新种子还没列出来：后台每一轮都留着不动），要用 sourceHash 的数据；返回任务。
func (e *env) pendingReseed(sourceHash, name string) models.TorrentTransferJob {
	e.t.Helper()
	require.NoError(e.t, e.db.AutoMigrate(&models.ReseedRecord{}))
	j := models.TorrentTransferJob{
		Kind: models.JobKindReseed, SourceDownloaderID: srcID, TargetDownloaderID: srcID, InfoHash: "re" + sourceHash[:10], Name: name,
		State: models.TransferChecking,
	}
	require.NoError(e.t, e.db.Create(&j).Error)
	require.NoError(e.t, e.db.Create(&models.ReseedRecord{
		InfoHash: j.InfoHash, SiteName: "hdsky", SourceHash: sourceHash, DownloaderID: srcID, Name: name, State: models.ReseedQueued, JobID: &j.ID,
	}).Error)
	return j
}

func (e *env) toVerified(h string) uint {
	e.t.Helper()
	id := e.create(Item{srcID, h})[0].ID
	ctx := context.Background()
	for range 3 {
		e.svc.RunOnce(ctx)
	}
	e.dst.finishCheck(h)
	e.svc.RunOnce(ctx)
	require.Equal(e.t, models.TransferVerified, e.job(id).State, e.job(id).Message)
	return id
}

// 进行中的辅种任务要用它的数据（新种子还没加进下载器）：不转；任务结束以后照常转（#974 评审）。
func TestPreviewPendingReseed(t *testing.T) {
	e := newEnv(t)
	x := e.seed(e.src.fakeDL, "Movie.X", 1<<30, true)
	j := e.pendingReseed(x, "Movie.X.other")
	rows, err := e.svc.Preview(context.Background(), dstID, []Item{{srcID, x}})
	require.NoError(t, err)
	assert.False(t, rows[0].OK)
	assert.Equal(t, "这台下载器里有进行中的辅种任务（「Movie.X.other」）要用它的数据：单独转走以后两台下载器用同一份文件，"+
		"一边删种会删掉另一边的数据，没有转", rows[0].Reason)

	require.NoError(t, e.db.Model(&j).Update("state", models.TransferDone).Error)
	rows, err = e.svc.Preview(context.Background(), dstID, []Item{{srcID, x}})
	require.NoError(t, err)
	assert.True(t, rows[0].OK, rows[0].Reason)
}

// 读不到同目录种子的文件列表：没法确认，写明是读不到，不说成共用数据。
func TestPreviewUnreadableFiles(t *testing.T) {
	e := newEnv(t)
	a := e.seed(e.src.fakeDL, "Flat.A", 1<<30, true)
	b := e.seed(e.src.fakeDL, "Flat.B", 1<<30, true)
	e.flatIn(e.src.fakeDL, a, "/downloads/flat", "a.mkv")
	e.flatIn(e.src.fakeDL, b, "/downloads/flat", "b.mkv")
	e.src.filesErr = map[string]error{b: errors.New("timeout")}
	rows, err := e.svc.Preview(context.Background(), dstID, []Item{{srcID, a}})
	require.NoError(t, err)
	assert.False(t, rows[0].OK)
	assert.Equal(t, "读不到文件列表，没法确认是不是和同目录的 1 个种子（「Flat.B」）共用数据，这次没有转，稍后再试", rows[0].Reason)
	e.src.filesErr = nil
	rows, err = e.svc.Preview(context.Background(), dstID, []Item{{srcID, a}})
	require.NoError(t, err)
	assert.True(t, rows[0].OK, rows[0].Reason)
}

// 收尾以前再看一次源下载器（#974 评审）：建任务以后才加进来、和它共用数据的种子，或者排队的辅种任务要用它的数据：
// 不收尾、回滚（目标里的种子移除、数据保留，源不动）。读不到文件列表时留在已校验，下一轮再收尾。
func TestTransferFinishChecksSharedAgain(t *testing.T) {
	ctx := context.Background()
	e := newEnv(t)
	x := e.seed(e.src.fakeDL, "Movie.X", 1<<30, true)
	e.src.set(x, func(t *downloader.Torrent) { t.ContentPath = "/downloads/movies/Movie.X" })
	id := e.toVerified(x)
	y := e.seed(e.src.fakeDL, "Movie.Y", 1<<30, true)
	e.src.set(y, func(t *downloader.Torrent) { t.ContentPath = "/downloads/movies/Movie.X" })
	e.svc.RunOnce(ctx)
	got := e.job(id)
	assert.Equal(t, models.TransferRolledBack, got.State)
	assert.Equal(t, "收尾前发现和这台下载器里的 1 个种子（「Movie.Y」）共用数据：单独转走以后两台下载器用同一份文件，"+
		"一边删种会删掉另一边的数据（建任务以后才有的），不转了；已从目标移除（数据保留），源下载器里的种子没动", got.Message)
	assert.Equal(t, []string{x + ":keep"}, e.dst.removed)
	assert.Empty(t, e.dst.resumed, "目标里的种子不开始")
	assert.Empty(t, e.src.removed, "源不动")

	// 排队的辅种任务要用它的数据
	e2 := newEnv(t)
	x2 := e2.seed(e2.src.fakeDL, "Movie.X", 1<<30, true)
	id2 := e2.toVerified(x2)
	e2.pendingReseed(x2, "Movie.X.other")
	e2.svc.RunOnce(ctx)
	got = e2.job(id2)
	assert.Equal(t, models.TransferRolledBack, got.State)
	assert.Contains(t, got.Message, "收尾前发现这台下载器里有进行中的辅种任务（「Movie.X.other」）要用它的数据")
	assert.Empty(t, e2.src.removed)

	// 读不到同目录种子的文件列表：不收尾，下一轮再看；读得到、文件不重叠时照常完成
	e3 := newEnv(t)
	x3 := e3.seed(e3.src.fakeDL, "Flat.X", 1<<30, true)
	e3.flatIn(e3.src.fakeDL, x3, "/downloads/flat", "x.mkv")
	id3 := e3.toVerified(x3)
	z := e3.seed(e3.src.fakeDL, "Flat.Z", 1<<30, true)
	e3.flatIn(e3.src.fakeDL, z, "/downloads/flat", "z.mkv")
	e3.src.filesErr = map[string]error{z: errors.New("timeout")}
	e3.svc.RunOnce(ctx)
	got = e3.job(id3)
	assert.Equal(t, models.TransferVerified, got.State)
	assert.Equal(t, "收尾前读不到文件列表，没法确认是不是和同目录的 1 个种子（「Flat.Z」）共用数据，下一轮再收尾", got.Message)
	assert.Empty(t, e3.dst.resumed)
	e3.src.filesErr = nil
	e3.svc.RunOnce(ctx)
	assert.Equal(t, models.TransferDone, e3.job(id3).State, e3.job(id3).Message)
	assert.Equal(t, []string{x3 + ":keep"}, e3.src.removed)

	// 源下载器读不了：不收尾，目标里的种子也不开始
	e4 := newEnv(t)
	x4 := e4.seed(e4.src.fakeDL, "Movie.W", 1<<30, true)
	id4 := e4.toVerified(x4)
	e4.src.listErr = errors.New("busy")
	e4.svc.RunOnce(ctx)
	got = e4.job(id4)
	assert.Equal(t, models.TransferVerified, got.State)
	assert.Contains(t, got.Message, "读取源下载器的种子失败，下一轮再收尾")
	assert.Empty(t, e4.dst.resumed)
}

// 定时规则一轮里每个种子的文件列表只读一次（筛选与建任务共用）；这一轮被取消时不再读（#974 评审）。
func TestRunRuleReadsFilesOnce(t *testing.T) {
	e := newEnv(t)
	for i, name := range []string{"Flat.A", "Flat.B", "Flat.C"} {
		h := e.seed(e.src.fakeDL, name, 1<<30, true)
		e.flatIn(e.src.fakeDL, h, "/downloads/flat", name+".mkv")
		e.src.set(h, func(t *downloader.Torrent) { t.DateAdded, t.SeedingTime = int64(i), 100*3600 })
	}
	rule := models.TransferRule{ID: 3, Name: "r", Enabled: true, SourceDownloaderID: srcID, TargetDownloaderID: dstID, MaxPerRun: 10}
	res, err := e.svc.RunRule(context.Background(), rule)
	require.NoError(t, err)
	assert.Equal(t, 3, res.Created, res.Summary())
	assert.Equal(t, 3, e.src.fileCalls, "每个种子读一次")

	f := newEnv(t)
	h := f.seed(f.src.fakeDL, "Flat.A", 1<<30, true)
	f.flatIn(f.src.fakeDL, h, "/downloads/flat", "a.mkv")
	h2 := f.seed(f.src.fakeDL, "Flat.B", 1<<30, true)
	f.flatIn(f.src.fakeDL, h2, "/downloads/flat", "b.mkv")
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err = f.svc.RunRule(ctx, rule)
	assert.ErrorIs(t, err, context.Canceled)
	assert.Zero(t, f.src.fileCalls, "取消了不再读")
}

// 定时规则：共用数据的（含排队的辅种任务要用的）只计数，摘要先写建任务时跳过的原因（#974 评审）；读不到文件列表的写进跳过。
func TestRunRuleSharedSummary(t *testing.T) {
	e := newEnv(t)
	mk := func(name string, added int64, content string) string {
		h := e.seed(e.srcTR, name, 1<<30, true)
		e.srcTR.set(h, func(t *downloader.Torrent) { t.DateAdded, t.SeedingTime, t.ContentPath = added, 100*3600, content })
		return h
	}
	mk("A.orig", 1, "/downloads/movies/A")
	mk("A.reseed", 2, "/downloads/movies/A")
	mk("B.alone", 3, "")
	rule := models.TransferRule{ID: 4, Name: "r", Enabled: true, SourceDownloaderID: srcTRID, TargetDownloaderID: dstID, MaxPerRun: 10}
	res, err := e.svc.RunRule(context.Background(), rule)
	require.NoError(t, err)
	assert.Equal(t, 2, res.Shared)
	require.Len(t, res.Skipped, 1)
	assert.Equal(t, "符合条件 3 个，建了 0 个任务，跳过 1 个（B.alone：拿不到种子文件：这台下载器不能导出种子，pt-tools 也没有它可用的站点记录），"+
		"另有 2 个和别的种子共用数据，不单独转", res.Summary())
}

// fileLists：同一个种子只读一次（读不到的也记下）；ctx 结束以后不再读。
func TestFileListsReader(t *testing.T) {
	dl := newFakeDL()
	dl.fileList = map[string][]downloader.TorrentFile{"a": {{Name: "a.mkv"}}}
	dl.filesErr = map[string]error{"b": errors.New("timeout")}
	f := newFileLists()
	read := f.reader(context.Background(), dl)
	for range 2 {
		got, err := read(downloader.Torrent{ID: "a", InfoHash: "a"})
		require.NoError(t, err)
		assert.Len(t, got, 1)
		_, err = read(downloader.Torrent{ID: "b", InfoHash: "b"})
		assert.EqualError(t, err, "timeout")
		_, err = read(downloader.Torrent{ID: "c", InfoHash: "c"})
		assert.ErrorIs(t, err, errNoFiles, "空列表按读不到算")
	}
	assert.Equal(t, 3, dl.fileCalls)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err := f.reader(ctx, dl)(downloader.Torrent{ID: "d", InfoHash: "d"})
	assert.ErrorIs(t, err, context.Canceled)
	assert.Equal(t, 3, dl.fileCalls, "取消了不再读")
}

// 源里已经没有这个种子（上一轮移除了、只是没记下，或者被别处移除了）时直接收尾，不拿替身猜共用数据（#974 第四轮评审：
// 按「保存路径/名称」拼的位置会认错，平铺的种子还会一直读不到文件列表）。
func TestTransferFinishSourceGone(t *testing.T) {
	ctx := context.Background()
	e := newEnv(t)
	x := e.seed(e.src.fakeDL, "Movie.X", 1<<30, true)
	id := e.toVerified(x)
	require.NoError(t, e.src.RemoveTorrent(x, false))
	e.src.removed = nil
	w := e.seed(e.src.fakeDL, "Movie.W", 1<<30, true)
	e.src.set(w, func(t *downloader.Torrent) { t.ContentPath = "/downloads/movies/Movie.X" })
	e.pendingReseed(x, "Movie.X.other")
	e.svc.RunOnce(ctx)
	got := e.job(id)
	assert.Equal(t, models.TransferDone, got.State, got.Message)
	assert.Equal(t, []string{x}, e.dst.resumed)
}

// 上一轮已经恢复了目标里的种子（之后从源移除失败）：这一轮不再看共用数据、不回滚，接着从源移除（#974 第四轮评审）。
func TestTransferFinishAfterResumeNoRollback(t *testing.T) {
	ctx := context.Background()
	e := newEnv(t)
	x := e.seed(e.src.fakeDL, "Movie.X", 1<<30, true)
	e.src.set(x, func(t *downloader.Torrent) { t.ContentPath = "/downloads/movies/Movie.X" })
	id := e.toVerified(x)
	e.src.removeErr = errors.New("timeout")
	e.svc.RunOnce(ctx)
	require.Equal(t, models.TransferVerified, e.job(id).State)
	require.Equal(t, []string{x}, e.dst.resumed, "上一轮恢复了目标")
	e.dst.set(x, func(t *downloader.Torrent) { t.State = downloader.TorrentSeeding })
	e.src.removeErr = nil
	y := e.seed(e.src.fakeDL, "Movie.Y", 1<<30, true)
	e.src.set(y, func(t *downloader.Torrent) { t.ContentPath = "/downloads/movies/Movie.X" })
	e.svc.RunOnce(ctx)
	got := e.job(id)
	assert.Equal(t, models.TransferDone, got.State, got.Message)
	assert.Equal(t, []string{x + ":keep"}, e.src.removed)
	assert.Empty(t, e.dst.removed, "不回滚正在做种的那份")
}

// 读进行中的辅种任务失败时报错（调用方按不转处理），不当成没有；没有辅种记录表时按没有算。
func TestPendingReseedsFailClosed(t *testing.T) {
	e := newEnv(t)
	got, err := e.svc.pendingReseeds(context.Background(), srcID)
	require.NoError(t, err, "没有表")
	assert.Empty(t, got)
	x := e.seed(e.src.fakeDL, "Movie.X", 1<<30, true)
	e.pendingReseed(x, "Movie.X.other")
	got, err = e.svc.pendingReseeds(context.Background(), srcID)
	require.NoError(t, err)
	assert.Equal(t, map[string]string{x: "Movie.X.other"}, got)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err = e.svc.pendingReseeds(ctx, srcID)
	assert.ErrorIs(t, err, context.Canceled)
	rows, err := e.svc.Preview(ctx, dstID, []Item{{srcID, x}})
	if err == nil {
		require.Len(t, rows, 1)
		assert.False(t, rows[0].OK, "读不了时不转")
	}
}
