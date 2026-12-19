package transfer

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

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
	return e.pendingReseedIn(sourceHash, name, models.TransferChecking)
}

// pendingReseedIn 同 pendingReseed，任务在 state（exported 是还没加入下载器）。
func (e *env) pendingReseedIn(sourceHash, name, state string) models.TorrentTransferJob {
	e.t.Helper()
	require.NoError(e.t, e.db.AutoMigrate(&models.ReseedRecord{}))
	j := models.TorrentTransferJob{
		Kind: models.JobKindReseed, SourceDownloaderID: srcID, TargetDownloaderID: srcID, InfoHash: "re" + sourceHash[:10] + state, Name: name,
		State: state,
	}
	require.NoError(e.t, e.db.Create(&j).Error)
	require.NoError(e.t, e.db.Create(&models.ReseedRecord{
		InfoHash: j.InfoHash, SiteName: "hdsky", SourceHash: sourceHash, DownloaderID: srcID, Name: name, State: models.ReseedQueued, JobID: &j.ID,
	}).Error)
	return j
}

// reseedRecordDL 是这个辅种任务的记录现在记在哪台下载器上。
func (e *env) reseedRecordDL(jobID uint) uint {
	e.t.Helper()
	var r models.ReseedRecord
	require.NoError(e.t, e.db.Where("job_id = ?", jobID).First(&r).Error)
	return r.DownloaderID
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

// 源里已经没有这个种子（上一轮移除了、只是没记下，或者被别处移除了）时不看同目录的种子（#974 第四轮评审：按「保存路径/名称」
// 拼的位置会认错，平铺的种子还会一直读不到文件列表），也不回滚（两台下载器里都会没有它），照常收尾；还要用它数据的辅种任务
// 撤掉，写明原因：没加进下载器的取消，已经加进去的从下载器移除（数据保留），不留下跨下载器共用数据的辅种（#974 第六轮评审）。
func TestTransferFinishSourceGone(t *testing.T) {
	ctx := context.Background()
	setup := func(t *testing.T) (*env, string, uint) {
		t.Helper()
		e := newEnv(t)
		x := e.seed(e.src.fakeDL, "Movie.X", 1<<30, true)
		id := e.toVerified(x)
		require.NoError(t, e.src.RemoveTorrent(x, false))
		e.src.removed = nil
		w := e.seed(e.src.fakeDL, "Movie.W", 1<<30, true)
		e.src.set(w, func(t *downloader.Torrent) { t.ContentPath = "/downloads/movies/Movie.X" })
		return e, x, id
	}
	t.Run("没有辅种任务：直接收尾", func(t *testing.T) {
		e, x, id := setup(t)
		e.svc.RunOnce(ctx)
		got := e.job(id)
		assert.Equal(t, models.TransferDone, got.State, got.Message)
		assert.Equal(t, []string{x}, e.dst.resumed)
	})
	t.Run("没加进下载器的辅种任务：取消，照常收尾", func(t *testing.T) {
		e, x, id := setup(t)
		rj := e.pendingReseedIn(x, "Movie.X.other", models.TransferExported)
		e.svc.RunOnce(ctx)
		got := e.job(id)
		assert.Equal(t, models.TransferDone, got.State, got.Message)
		r := e.job(rj.ID)
		assert.Equal(t, models.TransferCanceled, r.State)
		assert.Equal(t, "原种子已经转移到别的下载器，取消了这次辅种", r.Message)
		assert.Nil(t, r.TorrentData)
		assert.Equal(t, uint(dstID), e.reseedRecordDL(rj.ID), "记录跟着原种子改到目标下载器，可以重试")
	})
	// addedReseed 在源下载器里放上辅种任务加进去的种子（带它的标签，tagged 为 false 时不带）
	addedReseed := func(e *env, rj models.TorrentTransferJob, tagged bool) {
		tags := "hdsky"
		if tagged {
			tag := models.JobTag(models.JobKindReseed, rj.ID)
			require.NoError(t, e.db.Model(&models.TorrentTransferJob{}).Where("id = ?", rj.ID).Update("owner_tag", tag).Error)
			tags += "," + models.ReseedTag + "," + tag
		}
		e.src.put(downloader.Torrent{InfoHash: rj.InfoHash, Name: rj.Name, State: downloader.TorrentPaused, Progress: 1, Tags: tags})
	}
	for _, st := range []string{models.TransferAdding, models.TransferChecking, models.TransferVerified} {
		t.Run("已经加进下载器的辅种任务（"+st+"）：撤回辅种（数据保留），转移照常收尾", func(t *testing.T) {
			e, x, id := setup(t)
			rj := e.pendingReseedIn(x, "Movie.X.other", st)
			addedReseed(e, rj, true)
			e.svc.RunOnce(ctx)
			got := e.job(id)
			assert.Equal(t, models.TransferDone, got.State, got.Message)
			assert.Equal(t, []string{x}, e.dst.resumed)
			assert.Empty(t, e.dst.removed, "转移不回滚")
			assert.Equal(t, []string{rj.InfoHash + ":keep"}, e.src.removed, "辅种的种子从源下载器移除，数据保留")
			r := e.job(rj.ID)
			assert.Equal(t, models.TransferRolledBack, r.State)
			assert.Equal(t, "原种子已经转移到别的下载器，撤回了这次辅种：已从下载器移除（数据保留）", r.Message)
			assert.Equal(t, uint(dstID), e.reseedRecordDL(rj.ID), "记录跟着原种子改到目标下载器")
		})
	}
	t.Run("改不了辅种记录：下一轮再收尾", func(t *testing.T) {
		e, x, id := setup(t)
		rj := e.pendingReseedIn(x, "Movie.X.other", models.TransferChecking)
		require.NoError(t, e.db.Migrator().DropColumn(&models.ReseedRecord{}, "downloader_id"))
		e.svc.RunOnce(ctx)
		got := e.job(id)
		assert.Equal(t, models.TransferVerified, got.State)
		assert.Contains(t, got.Message, "改辅种记录的下载器失败")
		assert.Contains(t, got.Message, "下一轮再收尾")
		assert.Equal(t, models.TransferChecking, e.job(rj.ID).State, "记录改不了时任务也不改，下一轮还查得到")
		assert.Empty(t, e.dst.resumed)
	})
	t.Run("下载器里同一个种子不是辅种任务加的：不动它，辅种任务记为失败，转移照常收尾", func(t *testing.T) {
		e, x, id := setup(t)
		rj := e.pendingReseedIn(x, "Movie.X.other", models.TransferChecking)
		addedReseed(e, rj, false)
		e.svc.RunOnce(ctx)
		got := e.job(id)
		assert.Equal(t, models.TransferDone, got.State, got.Message)
		assert.Empty(t, e.src.removed)
		r := e.job(rj.ID)
		assert.Equal(t, models.TransferFailed, r.State)
		assert.Contains(t, r.Message, "不是这个辅种任务加的")
		// 记录留在原来那台（那个种子还在那里）：改到目标的话重试会在目标里再加一份同一个种子（#974 第八轮评审）
		assert.Equal(t, uint(srcID), e.reseedRecordDL(rj.ID))
	})
	t.Run("改记录的下载器不改它的更新时间", func(t *testing.T) {
		e, x, id := setup(t)
		rj := e.pendingReseedIn(x, "Movie.X.other", models.TransferExported)
		old := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
		require.NoError(t, e.db.Model(&models.ReseedRecord{}).Where("job_id = ?", rj.ID).UpdateColumn("updated_at", old).Error)
		e.svc.RunOnce(ctx)
		require.Equal(t, models.TransferDone, e.job(id).State)
		var r models.ReseedRecord
		require.NoError(t, e.db.Where("job_id = ?", rj.ID).First(&r).Error)
		assert.Equal(t, uint(dstID), r.DownloaderID)
		assert.True(t, old.Equal(r.UpdatedAt), "记录页按最后一次尝试排：%s", r.UpdatedAt)
	})
	t.Run("下载器里还没有辅种任务加的种子：取消；刚加入的等下载器列出来", func(t *testing.T) {
		e, x, id := setup(t)
		rj := e.pendingReseedIn(x, "Movie.X.other", models.TransferChecking)
		started := e.now.Add(-time.Minute)
		require.NoError(t, e.db.Model(&models.TorrentTransferJob{}).Where("id = ?", rj.ID).Update("check_started_at", started).Error)
		e.svc.RunOnce(ctx)
		got := e.job(id)
		assert.Equal(t, models.TransferVerified, got.State)
		assert.Contains(t, got.Message, "辅种的种子刚加入，下载器里还没列出来，下一轮再收尾")
		assert.Equal(t, models.TransferChecking, e.job(rj.ID).State)
		assert.Empty(t, e.dst.resumed)

		e.now = e.now.Add(2 * time.Minute)
		e.svc.RunOnce(ctx)
		got = e.job(id)
		assert.Equal(t, models.TransferDone, got.State, got.Message)
		r := e.job(rj.ID)
		assert.Equal(t, models.TransferCanceled, r.State)
		assert.Equal(t, "原种子已经转移到别的下载器，取消了这次辅种", r.Message)
		assert.Empty(t, e.src.removed)
	})
	t.Run("撤回辅种时下载器出错：下一轮再收尾", func(t *testing.T) {
		e, x, id := setup(t)
		rj := e.pendingReseedIn(x, "Movie.X.other", models.TransferChecking)
		addedReseed(e, rj, true)
		e.src.removeErr = errors.New("busy")
		e.svc.RunOnce(ctx)
		got := e.job(id)
		assert.Equal(t, models.TransferVerified, got.State)
		assert.Contains(t, got.Message, "从下载器移除辅种的种子失败: busy，下一轮再收尾")
		assert.Equal(t, models.TransferChecking, e.job(rj.ID).State)
		assert.Empty(t, e.dst.resumed)
		e.src.removeErr = nil
		e.svc.RunOnce(ctx)
		assert.Equal(t, models.TransferDone, e.job(id).State)
		assert.Equal(t, models.TransferRolledBack, e.job(rj.ID).State)
	})
	t.Run("读不了辅种任务：下一轮再收尾", func(t *testing.T) {
		e, x, id := setup(t)
		e.pendingReseedIn(x, "Movie.X.other", models.TransferChecking)
		require.NoError(t, e.db.Migrator().DropColumn(&models.ReseedRecord{}, "source_hash"))
		e.svc.RunOnce(ctx)
		got := e.job(id)
		assert.Equal(t, models.TransferVerified, got.State)
		assert.Contains(t, got.Message, "读取进行中的辅种任务失败，下一轮再收尾")
		assert.Empty(t, e.dst.resumed)
	})
}

// 撤辅种任务时，读出来以后它的状态变了（#974 第六轮评审）：按新的状态处理。被用户取消了的不当成已经加入、不改说明；
// 加进了下载器的照样撤回。
func TestWithdrawReseedStateChangedMeanwhile(t *testing.T) {
	// meanwhile 让读出辅种任务以后、取消以前，任务改成 state、说明改成 msg
	meanwhile := func(t *testing.T, e *env, id uint, state, msg string) *bool {
		armed := true
		require.NoError(t, e.db.Callback().Query().After("gorm:query").Register("test:meanwhile", func(db *gorm.DB) {
			if armed && db.Statement.Table == "torrent_transfer_jobs" {
				armed = false
				require.NoError(t, db.Session(&gorm.Session{NewDB: true}).Exec(
					"UPDATE torrent_transfer_jobs SET state = ?, message = ? WHERE id = ?", state, msg, id,
				).Error)
			}
		}))
		return &armed
	}
	t.Run("用户取消了", func(t *testing.T) {
		e := newEnv(t)
		x := e.seed(e.src.fakeDL, "Movie.X", 1<<30, true)
		rj := e.pendingReseedIn(x, "Movie.X.other", models.TransferExported)
		armed := meanwhile(t, e, rj.ID, models.TransferCanceled, "已取消")
		require.NoError(t, e.svc.withdrawReseed(context.Background(), rj.ID, e.src, dstID))
		assert.False(t, *armed)
		got := e.job(rj.ID)
		assert.Equal(t, models.TransferCanceled, got.State)
		assert.Equal(t, "已取消", got.Message)
		assert.Empty(t, e.src.removed)
	})
	t.Run("加进了下载器", func(t *testing.T) {
		e := newEnv(t)
		x := e.seed(e.src.fakeDL, "Movie.X", 1<<30, true)
		rj := e.pendingReseedIn(x, "Movie.X.other", models.TransferExported)
		e.src.put(downloader.Torrent{InfoHash: rj.InfoHash, Name: rj.Name, State: downloader.TorrentChecking, Tags: models.ReseedTag})
		armed := meanwhile(t, e, rj.ID, models.TransferChecking, "正在校验")
		require.NoError(t, e.svc.withdrawReseed(context.Background(), rj.ID, e.src, dstID))
		assert.False(t, *armed)
		got := e.job(rj.ID)
		assert.Equal(t, models.TransferRolledBack, got.State)
		assert.Equal(t, []string{rj.InfoHash + ":keep"}, e.src.removed)
	})
	t.Run("撤回途中有了结果", func(t *testing.T) {
		e := newEnv(t)
		x := e.seed(e.src.fakeDL, "Movie.X", 1<<30, true)
		rj := e.pendingReseedIn(x, "Movie.X.other", models.TransferChecking)
		e.src.put(downloader.Torrent{InfoHash: rj.InfoHash, Name: rj.Name, State: downloader.TorrentChecking, Tags: models.ReseedTag})
		armed := meanwhile(t, e, rj.ID, models.TransferFailed, "校验超过时限")
		require.NoError(t, e.svc.withdrawReseed(context.Background(), rj.ID, e.src, dstID))
		assert.False(t, *armed)
		got := e.job(rj.ID)
		assert.Equal(t, models.TransferFailed, got.State)
		assert.Equal(t, "校验超过时限", got.Message)
	})
}

// 查进行中的辅种任务先按任务状态筛（#974 第六轮评审）：结束了的辅种任务只在手动清除时删，按下载器的索引查会把
// 这台下载器历来的辅种任务逐条过一遍。
func TestActiveReseedsUseStateIndex(t *testing.T) {
	e := newEnv(t)
	require.NoError(t, e.db.AutoMigrate(&models.ReseedRecord{}))
	for name, q := range map[string]func(tx *gorm.DB) *gorm.DB{
		"pendingReseedsIn": func(tx *gorm.DB) *gorm.DB {
			var rows []struct{ SourceHash, Name string }
			return activeReseedsOn(tx, srcID).Select("r.source_hash, r.name").Where("r.source_hash <> ''").Scan(&rows)
		},
		"reseedsAtFinish": func(tx *gorm.DB) *gorm.DB {
			var ids []uint
			return activeReseedsOn(tx, srcID).Where("LOWER(r.source_hash) = ?", "abc").Pluck("j.id", &ids)
		},
	} {
		sql := e.db.ToSQL(q)
		var plan []struct{ Detail string }
		require.NoError(t, e.db.Raw("EXPLAIN QUERY PLAN "+sql).Scan(&plan).Error, sql)
		var details []string
		for _, p := range plan {
			details = append(details, p.Detail)
		}
		got := strings.Join(details, "; ")
		assert.Contains(t, got, "idx_torrent_transfer_jobs_state", name)
		assert.NotContains(t, got, "idx_torrent_transfer_jobs_target_downloader_id", name)
		assert.NotContains(t, got, "idx_torrent_transfer_jobs_kind", name)
	}
}

// 收尾前的共用数据检查不看目标里那份的状态（#974 第五轮评审）：用户手动开始了它、排队、出错，或者上一轮已经恢复了
// （之后从源移除失败），源里出现了和它共用数据的种子都回滚：只移除目标、源不动，不留下跨下载器共用的数据。
func TestTransferFinishSharedWhateverTargetState(t *testing.T) {
	ctx := context.Background()
	for _, st := range []downloader.TorrentState{downloader.TorrentQueued, downloader.TorrentSeeding, downloader.TorrentError} {
		t.Run(string(st), func(t *testing.T) {
			e := newEnv(t)
			x := e.seed(e.src.fakeDL, "Movie.X", 1<<30, true)
			e.src.set(x, func(t *downloader.Torrent) { t.ContentPath = "/downloads/movies/Movie.X" })
			id := e.toVerified(x)
			e.dst.set(x, func(t *downloader.Torrent) { t.State = st })
			y := e.seed(e.src.fakeDL, "Movie.Y", 1<<30, true)
			e.src.set(y, func(t *downloader.Torrent) { t.ContentPath = "/downloads/movies/Movie.X" })
			e.svc.RunOnce(ctx)
			got := e.job(id)
			assert.Equal(t, models.TransferRolledBack, got.State, got.Message)
			assert.Equal(t, []string{x + ":keep"}, e.dst.removed)
			assert.Empty(t, e.src.removed, "源不动")
		})
	}

	// 上一轮已经恢复了目标（从源移除失败）：照样回滚，源里两个都在，不跨下载器共用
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
	assert.Equal(t, models.TransferRolledBack, got.State, got.Message)
	assert.Equal(t, []string{x + ":keep"}, e.dst.removed)
	assert.Empty(t, e.src.removed)
}

// 预览之后、建任务以前排进了要用它数据的辅种任务：建任务的事务里再查一次，不建（#974 第五轮评审）。
func TestCreateRechecksPendingReseed(t *testing.T) {
	e := newEnv(t)
	x := e.seed(e.src.fakeDL, "Movie.X", 1<<30, true)
	require.NoError(t, e.db.AutoMigrate(&models.ReseedRecord{}))
	once := false
	e.dst.onExists = func() {
		if !once {
			once = true
			e.pendingReseedIn(x, "Movie.X.other", models.TransferExported)
		}
	}
	jobs, skipped, err := e.svc.Create(context.Background(), dstID, []Item{{srcID, x}}, nil)
	require.NoError(t, err)
	assert.Empty(t, jobs)
	require.Len(t, skipped, 1)
	assert.Contains(t, skipped[0].Reason, "这台下载器里有进行中的辅种任务（「Movie.X.other」）要用它的数据")

	// 没有辅种记录表（测试库）时按没有算；读不了时整次报错
	f := newEnv(t)
	fx := f.seed(f.src.fakeDL, "Movie.X", 1<<30, true)
	jobs, _, err = f.svc.Create(context.Background(), dstID, []Item{{srcID, fx}}, nil)
	require.NoError(t, err)
	assert.Len(t, jobs, 1)
	g := newEnv(t)
	gx := g.seed(g.src.fakeDL, "Movie.X", 1<<30, true)
	require.NoError(t, g.db.AutoMigrate(&models.ReseedRecord{}))
	g.dst.onExists = func() { _ = g.db.Migrator().DropColumn(&models.ReseedRecord{}, "source_hash") }
	_, _, err = g.svc.Create(context.Background(), dstID, []Item{{srcID, gx}}, nil)
	assert.ErrorContains(t, err, "读取进行中的辅种任务失败")
}

// 建辅种任务的事务里查原种子是不是正在转移（源或目标是这台下载器；下载器删掉了的不算）。
func TestCheckSourceNotTransferring(t *testing.T) {
	e := newEnv(t)
	require.NoError(t, e.db.AutoMigrate(&models.DownloaderSetting{}))
	for _, id := range []uint{srcID, dstID} {
		require.NoError(t, e.db.Create(&models.DownloaderSetting{ID: id, Name: fmt.Sprint(id), Type: "qbittorrent", URL: "http://x", Enabled: true}).Error)
	}
	require.NoError(t, CheckSourceNotTransferring(e.db, srcID, "ABC"))
	require.NoError(t, e.db.Create(&models.TorrentTransferJob{InfoHash: "abc", State: models.TransferPending, SourceDownloaderID: srcID, TargetDownloaderID: dstID}).Error)
	assert.ErrorIs(t, CheckSourceNotTransferring(e.db, srcID, "ABC"), ErrSourceTransferring, "源")
	assert.ErrorIs(t, CheckSourceNotTransferring(e.db, dstID, "abc"), ErrSourceTransferring, "目标")
	assert.NoError(t, CheckSourceNotTransferring(e.db, 77, "abc"), "别的下载器")
	assert.NoError(t, CheckSourceNotTransferring(e.db, srcID, "def"), "别的种子")
	require.NoError(t, e.db.Create(&models.TorrentTransferJob{InfoHash: "gone", State: models.TransferPending, SourceDownloaderID: srcID, TargetDownloaderID: 42}).Error)
	assert.NoError(t, CheckSourceNotTransferring(e.db, srcID, "gone"), "目标下载器删掉了")
	require.NoError(t, e.db.Create(&models.TorrentTransferJob{Kind: models.JobKindReseed, InfoHash: "re", State: models.TransferPending, SourceDownloaderID: srcID, TargetDownloaderID: srcID}).Error)
	assert.NoError(t, CheckSourceNotTransferring(e.db, srcID, "re"), "辅种任务不算")
	require.NoError(t, e.db.Migrator().DropTable(&models.TorrentTransferJob{}))
	assert.ErrorContains(t, CheckSourceNotTransferring(e.db, srcID, "abc"), "检查进行中的转移任务失败")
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
