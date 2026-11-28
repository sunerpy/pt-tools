//go:build linux

package organize

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/sunerpy/pt-tools/internal/media/hardlink"
	"github.com/sunerpy/pt-tools/internal/media/transfer"
	"github.com/sunerpy/pt-tools/models"
	"github.com/sunerpy/pt-tools/thirdpart/downloader"
)

// link 建一个硬链接（建好上级目录）。
func (e *env) link(src, dst string) {
	e.t.Helper()
	require.NoError(e.t, os.MkdirAll(filepath.Dir(dst), 0o755))
	require.NoError(e.t, os.Link(src, dst))
}

// putTorrent 把一个种子放进假下载器（文件已经在磁盘上）。
func (e *env) putTorrent(t downloader.Torrent, files ...downloader.TorrentFile) {
	e.dl.mu.Lock()
	e.dl.torrents[t.InfoHash] = t
	e.dl.files[t.InfoHash] = files
	e.dl.mu.Unlock()
}

// 关联种子分三种：文件都在这次范围里的辅种是 linked（可以一起删）；季包只用着其中一集、还有别的集的是 partial（不删，
// 它用着的路径也不删）；路径换不成本地路径的种子，文件名与大小对得上的是 unknown（不删），并写一条说明。
func TestLinkDetectPartialAndUnmapped(t *testing.T) {
	e := newEnv(t)
	e.addTorrent("aaaa", "A", map[string]int{"A/e01.mkv": 2}, nil)
	a := filepath.Join(e.dlDir, "A", "e01.mkv")
	// 季包：e01 是 A 的硬链接，还有自己的 e02
	e.addTorrent("pppp", "P", map[string]int{"P/e02.mkv": 2}, nil)
	pack := filepath.Join(e.dlDir, "P", "e01.mkv")
	e.link(a, pack)
	e.dl.mu.Lock()
	e.dl.files["pppp"] = []downloader.TorrentFile{{Name: "P/e01.mkv", Size: 2 << 20, Progress: 1}, {Name: "P/e02.mkv", Size: 2 << 20, Progress: 1}}
	e.dl.mu.Unlock()
	// 辅种：单个文件，就是 A 的硬链接；种子里还有一个没下载的文件（本地没有，不算别的文件）
	cross := filepath.Join(e.dlDir, "C.e01.mkv")
	e.link(a, cross)
	e.putTorrent(downloader.Torrent{ID: "cccc", InfoHash: "cccc", Name: "C.e01.mkv", SavePath: "/downloads", ContentPath: "/downloads/C.e01.mkv", Progress: 1},
		downloader.TorrentFile{Name: "C.e01.mkv", Size: 2 << 20, Progress: 1}, downloader.TorrentFile{Name: "C.sample.mkv", Size: 1 << 20})
	// 路径换不成本地路径的种子：名字与大小对得上
	e.putTorrent(downloader.Torrent{ID: "uuuu", InfoHash: "uuuu", Name: "e01.mkv", SavePath: "/elsewhere", Progress: 1},
		downloader.TorrentFile{Name: "e01.mkv", Size: 2 << 20, Progress: 1})
	// 路径换不成、名字也对不上的：不管
	e.putTorrent(downloader.Torrent{ID: "zzzz", InfoHash: "zzzz", Name: "Other", SavePath: "/elsewhere", Progress: 1},
		downloader.TorrentFile{Name: "Other/x.mkv", Size: 2 << 20, Progress: 1})
	e.svc.Start()
	t.Cleanup(e.svc.Stop)

	v, err := e.svc.StartLinkScan(e.ctx, LinkScope{Key: "torrent|1|aaaa", Torrents: []LinkTorrent{{DownloaderID: 1, Hash: "aaaa"}}})
	require.NoError(t, err)
	v = e.waitLink(v.ID)
	require.Equal(t, LinkDone, v.Status, v.Error)
	require.Len(t, v.Linked, 1)
	assert.Equal(t, "cccc", v.Linked[0].Hash)
	assert.Equal(t, []string{cross}, v.Linked[0].Paths)
	require.Len(t, v.Partial, 1)
	assert.Equal(t, LinkedTorrent{DownloaderID: 1, Downloader: "qb", Hash: "pppp", Name: "P", Paths: []string{pack}, Other: 1, OtherBytes: 2 << 20}, v.Partial[0])
	require.Len(t, v.Unknown, 1)
	assert.Equal(t, "uuuu", v.Unknown[0].Hash)
	assert.Equal(t, []string{a, pack}, v.Unknown[0].Paths)
	assert.Equal(t, "路径换不成本地路径，文件名与大小对得上", v.Unknown[0].Reason)
	assert.Equal(t, []string{"下载器「qb」有 2 个种子的路径换不成本地路径（没有对应的路径映射）：只按文件名与大小判断它们在不在用这些文件"}, v.Notes)
	assert.Empty(t, v.Unreachable)

	chk, err := e.svc.PurgeCheck(e.ctx, v.ID)
	require.NoError(t, err)
	assert.Empty(t, chk.Unreachable)
	assert.Equal(t, []string{a}, chk.Uses[TorrentUseKey(1, "AAAA")])
	assert.Equal(t, []string{pack}, chk.Uses[TorrentUseKey(1, "pppp")])
	assert.Equal(t, []string{a, pack}, chk.Uses[TorrentUseKey(1, "uuuu")])

	// 删了 A 与辅种以后：季包用着的 e01 不删，季包自己的 e02 也在
	e.dl.remove("aaaa")
	e.dl.remove("cccc")
	require.NoError(t, os.RemoveAll(filepath.Join(e.dlDir, "A")))
	p, err := e.svc.PurgeLinks(e.ctx, v.ID, nil)
	require.NoError(t, err)
	assert.Equal(t, "种子「P」还在用它，没有删", stepOf(p, pack).Message)
	assert.True(t, stepOf(p, cross).OK, stepOf(p, cross).Message)
	assert.FileExists(t, pack)
	assert.FileExists(t, filepath.Join(e.dlDir, "P", "e02.mkv"))
	assert.Zero(t, p.FreedBytes)

	// 下载器读不到：复查写明，这次不该删
	e.dl.mu.Lock()
	e.dl.listErr = assert.AnError
	e.dl.mu.Unlock()
	chk, err = e.svc.PurgeCheck(e.ctx, v.ID)
	require.NoError(t, err)
	assert.Equal(t, []string{"读不到下载器「qb」的种子"}, chk.Unreachable)
}

// 种子里还有这次没选的内容（OnlyRecords）：只查找和范围里的记录是同一个文件的数据文件，别的集不算；指纹和不限的不同。
func TestLinkScanOnlyRecords(t *testing.T) {
	e := newEnv(t)
	e.addTorrent("pppp", "P", map[string]int{"P/S01E01.mkv": 2, "P/S02E01.mkv": 3}, nil)
	s1, s2 := filepath.Join(e.dlDir, "P", "S01E01.mkv"), filepath.Join(e.dlDir, "P", "S02E01.mkv")
	lib := filepath.Join(e.tv, "Show", "Season 01", "S01E01.mkv")
	e.link(s1, lib)
	id, err := transfer.FileID(lib)
	require.NoError(t, err)
	rec := models.MediaTransferHistory{
		SourcePath: s1, TargetPath: lib, TargetFileID: id, Mode: models.MediaModeHardlink, Status: models.MediaTransferDone, MediaType: models.MediaKindTV,
		TMDBID: 1, Season: 1, Episode: 1, Title: "Show", InfoHash: "pppp", DownloaderID: 1, Size: 2 << 20,
	}
	require.NoError(t, e.db.Create(&rec).Error)
	e.link(s1, filepath.Join(e.dlDir, "copies", "S01E01.mkv"))
	e.link(s2, filepath.Join(e.dlDir, "copies", "S02E01.mkv"))
	e.svc.Start()
	t.Cleanup(e.svc.Stop)

	scope := LinkScope{Key: "item|tv|1|1", Records: []uint{rec.ID}, Torrents: []LinkTorrent{{DownloaderID: 1, Hash: "pppp", OnlyRecords: true}}}
	v, err := e.svc.StartLinkScan(e.ctx, scope)
	require.NoError(t, err)
	v = e.waitLink(v.ID)
	require.Equal(t, LinkDone, v.Status, v.Error)
	require.Len(t, v.Targets, 1, "第 2 季的文件不算")
	assert.Equal(t, []string{s1, lib}, sortedCopy(v.Targets[0].Known))
	require.Len(t, v.Targets[0].Extra, 1)
	assert.Equal(t, filepath.Join(e.dlDir, "copies", "S01E01.mkv"), v.Targets[0].Extra[0].Path)
	assert.Nil(t, targetOf(v, s2))

	plain, err := e.svc.linkPlanFor(e.ctx, LinkScope{Key: scope.Key, Records: scope.Records, Torrents: []LinkTorrent{{DownloaderID: 1, Hash: "pppp"}}})
	require.NoError(t, err)
	only, err := e.svc.linkPlanFor(e.ctx, scope)
	require.NoError(t, err)
	assert.NotEqual(t, plain.fingerprint, only.fingerprint)
}

// 范围以外的软链接整理记录指向选中种子的数据文件：写进 Kept 并在复查的 Pinned 里（种子只删种子，数据留着）；
// 停用的下载器的路径映射不当根目录。
func TestLinkScanPinnedAndRoots(t *testing.T) {
	e := newEnv(t)
	e.addTorrent("aaaa", "A", map[string]int{"A/e01.mkv": 2}, nil)
	a := filepath.Join(e.dlDir, "A", "e01.mkv")
	sym := filepath.Join(e.tv, "Show", "S01E01.mkv")
	require.NoError(t, os.MkdirAll(filepath.Dir(sym), 0o755))
	require.NoError(t, os.Symlink(a, sym))
	symID, err := transfer.FileID(sym)
	require.NoError(t, err)
	rec := models.MediaTransferHistory{
		SourcePath: a, TargetPath: sym, TargetFileID: symID, Mode: models.MediaModeSymlink, Status: models.MediaTransferDone, MediaType: models.MediaKindTV,
		TMDBID: 2, Season: 1, Episode: 1, Title: "别的剧", InfoHash: "bbbb", DownloaderID: 1,
	}
	require.NoError(t, e.db.Create(&rec).Error)
	other := filepath.Join(e.root, "other-dl")
	require.NoError(t, e.db.Create(&models.MediaPathMap{DownloaderID: 9, DownloaderPrefix: "/x", LocalPrefix: other}).Error)
	e.svc.Start()
	t.Cleanup(e.svc.Stop)

	scope := LinkScope{Key: "torrent|1|aaaa", Torrents: []LinkTorrent{{DownloaderID: 1, Hash: "aaaa"}}}
	plan, err := e.svc.linkPlanFor(e.ctx, scope)
	require.NoError(t, err)
	assert.NotContains(t, plan.roots, other, "停用的下载器的路径映射")
	assert.NotContains(t, plan.stops, other)
	assert.Contains(t, plan.stops, e.dlDir)

	v, err := e.svc.StartLinkScan(e.ctx, scope)
	require.NoError(t, err)
	v = e.waitLink(v.ID)
	require.Equal(t, LinkDone, v.Status, v.Error)
	assert.Equal(t, []KeptLink{{Path: a, RecordID: rec.ID, Label: "《别的剧》S01E01"}}, v.Kept)
	chk, err := e.svc.PurgeCheck(e.ctx, v.ID)
	require.NoError(t, err)
	assert.Equal(t, map[string]KeptLink{a: {Path: a, RecordID: rec.ID, Label: "《别的剧》S01E01"}}, chk.Pinned)
}

// 删的时候：查找以后才有整理记录用着的链接不删；清空目录碰到嵌在根里的媒体库目录就停；文件改过没删的链接还算剩下的（按 inode 认）。
func TestPurgeLinksRecheckStopsAndLeft(t *testing.T) {
	e := newEnv(t)
	e.addTorrent("aaaa", "A", map[string]int{"A/e01.mkv": 2, "A/e02.mkv": 2}, nil)
	a1, a2 := filepath.Join(e.dlDir, "A", "e01.mkv"), filepath.Join(e.dlDir, "A", "e02.mkv")
	nested := filepath.Join(e.dlDir, "lib")
	e.library(LibraryInput{Name: "下载目录里的库", Kind: models.MediaKindTV, Path: nested})
	inLib := filepath.Join(nested, "Show", "S01E01.mkv")
	e.link(a1, inLib)
	later := filepath.Join(e.dlDir, "later", "e01.mkv")
	e.link(a1, later)
	touched := filepath.Join(e.dlDir, "touched", "e02.mkv")
	e.link(a2, touched)
	e.svc.Start()
	t.Cleanup(e.svc.Stop)

	v, err := e.svc.StartLinkScan(e.ctx, LinkScope{Key: "torrent|1|aaaa", Torrents: []LinkTorrent{{DownloaderID: 1, Hash: "aaaa"}}})
	require.NoError(t, err)
	v = e.waitLink(v.ID)
	require.Equal(t, LinkDone, v.Status, v.Error)
	assert.Equal(t, 3, v.ExtraLinks)
	// 查找以后：later 整理成了一条记录；e02 改了修改时间
	id, err := transfer.FileID(later)
	require.NoError(t, err)
	rec := models.MediaTransferHistory{
		SourcePath: a1, TargetPath: later, TargetFileID: id, Mode: models.MediaModeHardlink, Status: models.MediaTransferDone,
		MediaType: models.MediaKindMovie, TMDBID: 3, Title: "后来的片子", InfoHash: "zzzz", DownloaderID: 1,
	}
	require.NoError(t, e.db.Create(&rec).Error)
	future := time.Now().Add(time.Hour)
	require.NoError(t, os.Chtimes(a2, future, future))

	e.dl.remove("aaaa")
	require.NoError(t, os.RemoveAll(filepath.Join(e.dlDir, "A")))
	p, err := e.svc.PurgeLinks(e.ctx, v.ID, nil)
	require.NoError(t, err)
	assert.Equal(t, "是整理记录《后来的片子》在库里的文件，没有删", stepOf(p, later).Message)
	assert.FileExists(t, later)
	st := stepOf(p, inLib)
	assert.True(t, st.OK, st.Message)
	assert.Equal(t, 1, st.RemovedDirs, "只删 Show，库目录留着")
	assert.DirExists(t, nested)
	assert.Equal(t, "换成了别的文件或改过，没有删", stepOf(p, touched).Message)
	assert.FileExists(t, touched)
	var remaining []string
	for _, l := range p.Left {
		remaining = append(remaining, l.Remaining...)
	}
	assert.ElementsMatch(t, []string{later, touched}, remaining)
	assert.Zero(t, p.FreedBytes)
}

// errDLs 是读不到的下载器们：列不出来，或者列得出来、连不上。
type errDLs struct {
	listErr, getErr error
}

func (d errDLs) Get(context.Context, uint) (downloader.Downloader, models.DownloaderSetting, error) {
	return nil, models.DownloaderSetting{}, d.getErr
}

func (d errDLs) ByName(ctx context.Context, _ string) (downloader.Downloader, models.DownloaderSetting, error) {
	return d.Get(ctx, 1)
}

func (d errDLs) List(context.Context) ([]models.DownloaderSetting, error) {
	return []models.DownloaderSetting{{ID: 1, Name: "qb"}}, d.listErr
}

// 判断不了别的种子在不在用这些文件时写明原因：没有下载器服务、列不出下载器、连不上；重复挂载写成一条做不了的原因；
// 软链接整理的记录用着链接指向的源文件（字幕也一样）。
func TestLinkDetectUnreachable(t *testing.T) {
	e := newEnv(t)
	targets := hardlink.Targets{"k": {Key: "k", FileID: "f", Known: []string{filepath.Join(e.dlDir, "x.mkv")}}}
	e.svc.cfg.Downloaders = nil
	assert.Equal(t, []string{"下载器服务没有启动，判断不了别的种子在不在用这些文件"}, e.svc.detectLinked(e.ctx, targets, nil).unreachable)
	e.svc.cfg.Downloaders = errDLs{listErr: assert.AnError}
	assert.Equal(t, []string{"读不到下载器列表：" + assert.AnError.Error()}, e.svc.detectLinked(e.ctx, targets, nil).unreachable)
	e.svc.cfg.Downloaders = errDLs{getErr: assert.AnError}
	assert.Equal(t, []string{"连不上下载器「qb」"}, e.svc.detectLinked(e.ctx, targets, nil).unreachable)
	assert.Empty(t, e.svc.detectLinked(e.ctx, hardlink.Targets{}, nil).unreachable, "没有要判断的路径")

	assert.Empty(t, aliasBlockers(nil))
	assert.Equal(t, []string{"查找的目录里有同一块盘的重复挂载（/media、/data/watch）：同一个文件有两个路径、认不准，这次彻底删除做不了；请让容器只挂载一次这块盘"},
		aliasBlockers([]hardlink.Problem{{Path: "/media"}, {Path: "/data/watch"}}))

	extras := `[{"source":"/dl/x.ass","target":"/lib/x.ass","kind":"sub"}]`
	assert.Equal(t, []string{"/lib/x.mkv", "/dl/x.mkv", "/lib/x.ass", "/dl/x.ass"},
		recordKeepPaths(&models.MediaTransferHistory{Mode: models.MediaModeSymlink, TargetPath: "/lib/x.mkv", SourcePath: "/dl/x.mkv", Extras: extras}))
	assert.Equal(t, []string{"/lib/x.mkv", "/lib/x.ass"},
		recordKeepPaths(&models.MediaTransferHistory{Mode: models.MediaModeHardlink, TargetPath: "/lib/x.mkv", SourcePath: "/dl/x.mkv", Extras: extras}))
}
