//go:build linux

package organize

import (
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/sunerpy/pt-tools/internal/media/hardlink"
	"github.com/sunerpy/pt-tools/models"
	"github.com/sunerpy/pt-tools/thirdpart/downloader"
)

// waitLink 等查找做完（或失败）。
func (e *env) waitLink(id string) LinkScanView {
	e.t.Helper()
	var v LinkScanView
	var err error
	require.Eventually(e.t, func() bool {
		v, err = e.svc.LinkScan(id)
		return err != nil || v.Status == LinkDone || v.Status == LinkFailed
	}, 10*time.Second, 10*time.Millisecond)
	require.NoError(e.t, err)
	return v
}

// targetOf 是查找结果里包含路径 p 的目标。
func targetOf(v LinkScanView, p string) *hardlink.Target {
	for i := range v.Targets {
		for _, k := range v.Targets[i].Known {
			if k == p {
				return &v.Targets[i]
			}
		}
	}
	return nil
}

func stepOf(p *LinkPurge, path string) LinkStep {
	for _, st := range p.Steps {
		if st.Path == path {
			return st
		}
	}
	return LinkStep{}
}

// 彻底删除的查找与删除：找到别的工具放的链接与看不到的位置的链接数；用着同一个文件的别的种子算关联；
// 删的时候还在用的种子、读不到文件列表的种子涉及的路径不删，下载器读不到时一个都不删；删完写明还剩下的与腾出的空间。
func TestLinkScanAndPurge(t *testing.T) {
	e := newEnv(t)
	e.defaultLibraries()
	e.settings(SettingsInput{MinVideoMB: 1})
	e.oppenheimer()
	_, err := e.svc.Organize(e.ctx, Request{DownloaderID: 1, Hash: oppHash})
	require.NoError(t, err)
	rec := e.history()[0]
	src := filepath.Join(e.dlDir, oppName, oppName+".mkv")
	require.True(t, sameFile(t, src, rec.TargetPath))
	// 别的工具在下载目录里放的链接（在根目录里）与 pt-tools 看不到的位置的链接
	extra := filepath.Join(e.dlDir, "copies", "opp.mkv")
	require.NoError(t, os.MkdirAll(filepath.Dir(extra), 0o755))
	require.NoError(t, os.Link(src, extra))
	hidden := filepath.Join(e.root, "hidden", "opp.mkv")
	require.NoError(t, os.MkdirAll(filepath.Dir(hidden), 0o755))
	require.NoError(t, os.Link(src, hidden))
	// 辅种：别的目录里、文件就是 extra 那个链接
	e.dl.mu.Lock()
	e.dl.torrents["cccc"] = downloader.Torrent{ID: "cccc", InfoHash: "cccc", Name: "opp.mkv", SavePath: "/downloads/copies", ContentPath: "/downloads/copies/opp.mkv", Progress: 1}
	e.dl.files["cccc"] = []downloader.TorrentFile{{Name: "opp.mkv", Size: 5 << 20, Progress: 1}}
	e.dl.mu.Unlock()

	scope := LinkScope{Key: "movie:872585", Records: []uint{rec.ID}, Torrents: []LinkTorrent{{DownloaderID: 1, Hash: strings.ToUpper(oppHash)}}}
	_, err = e.svc.StartLinkScan(e.ctx, scope)
	require.ErrorIs(t, err, ErrUnavailable, "整理入库服务没在运行时不查找")
	e.svc.Start()
	t.Cleanup(e.svc.Stop)

	v, err := e.svc.StartLinkScan(e.ctx, scope)
	require.NoError(t, err)
	v = e.waitLink(v.ID)
	require.Equal(t, LinkDone, v.Status, v.Error)
	main := targetOf(v, src)
	require.NotNil(t, main)
	assert.Equal(t, []string{src, rec.TargetPath}, sortedCopy(main.Known), "种子的文件与库里的文件是同一个")
	require.Len(t, main.Extra, 1)
	assert.Equal(t, extra, main.Extra[0].Path)
	require.NotNil(t, main.Missing)
	assert.Equal(t, 1, *main.Missing, "hidden 那个看不到")
	assert.Equal(t, 1, v.ExtraLinks, "库里的字幕是记录自己的文件，不算其他位置的链接")
	require.Len(t, v.Linked, 1)
	assert.Equal(t, "cccc", v.Linked[0].Hash)
	assert.Equal(t, []string{extra}, v.Linked[0].Paths)
	assert.Empty(t, v.Unknown)

	// 同一个范围再查：回同一个任务；范围变了的不能拿来删
	again, err := e.svc.StartLinkScan(e.ctx, scope)
	require.NoError(t, err)
	assert.Equal(t, v.ID, again.ID)
	_, err = e.svc.CheckLinkScan(e.ctx, v.ID, scope)
	require.NoError(t, err)
	_, err = e.svc.CheckLinkScan(e.ctx, v.ID, LinkScope{Key: scope.Key, Torrents: scope.Torrents})
	require.ErrorIs(t, err, ErrStale)
	_, err = e.svc.CheckLinkScan(e.ctx, "nope", scope)
	require.ErrorIs(t, err, ErrNotFound)

	// 种子连数据删了、库里的文件删了；辅种还在：它用着的 extra 不删
	e.dl.remove(oppHash)
	require.NoError(t, os.RemoveAll(filepath.Join(e.dlDir, oppName)))
	_, err = e.svc.DeleteHistoryWith(e.ctx, rec.ID, DeleteOptions{Files: true})
	require.NoError(t, err)
	p, err := e.svc.PurgeLinks(e.ctx, v.ID, []LinkTorrent{{DownloaderID: 1, Hash: oppHash}})
	require.NoError(t, err)
	st := stepOf(p, extra)
	assert.False(t, st.OK)
	assert.True(t, st.Skipped, "还有种子在用：有意不删")
	assert.Contains(t, st.Message, "还在用它")
	assert.FileExists(t, extra)

	// 读不到文件列表、数据目录里有 extra 的种子：也不删
	e.dl.remove("cccc")
	e.dl.mu.Lock()
	e.dl.torrents["dddd"] = downloader.Torrent{ID: "dddd", InfoHash: "dddd", Name: "copies", SavePath: "/downloads", ContentPath: "/downloads/copies", Progress: 1}
	e.dl.mu.Unlock()
	p, err = e.svc.PurgeLinks(e.ctx, v.ID, nil)
	require.NoError(t, err)
	assert.Contains(t, stepOf(p, extra).Message, "读不到文件列表")
	assert.True(t, stepOf(p, extra).Skipped)
	assert.FileExists(t, extra)
	e.dl.remove("dddd")

	// 下载器读不到：一个都不删
	e.dl.mu.Lock()
	e.dl.listErr = assert.AnError
	e.dl.mu.Unlock()
	p, err = e.svc.PurgeLinks(e.ctx, v.ID, nil)
	require.NoError(t, err)
	assert.Contains(t, stepOf(p, extra).Message, "这次不删")
	assert.False(t, stepOf(p, extra).Skipped, "下载器读不到是没做成")
	assert.FileExists(t, extra)
	e.dl.mu.Lock()
	e.dl.listErr = nil
	e.dl.mu.Unlock()

	// 没人用了：删掉，顺带删掉空了的 copies；hidden 看不到，算没腾出来
	p, err = e.svc.PurgeLinks(e.ctx, v.ID, nil)
	require.NoError(t, err)
	st = stepOf(p, extra)
	assert.True(t, st.OK, st.Message)
	assert.Equal(t, 1, st.RemovedDirs)
	assert.NoFileExists(t, extra)
	assert.NoDirExists(t, filepath.Dir(extra))
	assert.DirExists(t, e.dlDir, "根目录不删")
	assert.FileExists(t, hidden)
	var left *TargetLeft
	for i := range p.Left {
		if p.Left[i].Key == main.Key {
			left = &p.Left[i]
		}
	}
	require.NotNil(t, left)
	assert.Empty(t, left.Remaining)
	assert.Equal(t, 1, *left.Missing)
	for _, l := range p.Left {
		if l.Key == main.Key {
			continue
		}
		assert.Empty(t, l.Remaining, "种子里别的文件随数据一起删了")
	}
	// 再删一次：已经不在了
	p, err = e.svc.PurgeLinks(e.ctx, v.ID, nil)
	require.NoError(t, err)
	assert.True(t, stepOf(p, extra).OK)
	assert.Equal(t, "已经不在了", stepOf(p, extra).Message)
	_, err = e.svc.PurgeLinks(e.ctx, "nope", nil)
	require.ErrorIs(t, err, ErrNotFound)
}

func sortedCopy(in []string) []string {
	out := append([]string(nil), in...)
	for i := 1; i < len(out); i++ {
		for j := i; j > 0 && out[j] < out[j-1]; j-- {
			out[j], out[j-1] = out[j-1], out[j]
		}
	}
	return out
}

// 整理记录按「彻底删除」的规则筛：移动、软链接、换过的文件、没勾的导入文件、不是整理好的不查找；都找全了时不扫描，腾出的空间算上
func TestLinkPlanRecords(t *testing.T) {
	e := newEnv(t)
	e.defaultLibraries()
	e.settings(SettingsInput{MinVideoMB: 1})
	e.oppenheimer()
	_, err := e.svc.Organize(e.ctx, Request{DownloaderID: 1, Hash: oppHash})
	require.NoError(t, err)
	rec := e.history()[0]
	mk := func(name string) string {
		p := filepath.Join(e.movies, "x", name)
		require.NoError(t, os.MkdirAll(filepath.Dir(p), 0o755))
		require.NoError(t, os.WriteFile(p, []byte(name), 0o644))
		return p
	}
	existing := mk("existing.mkv")
	moved := mk("moved.mkv")
	changed := mk("changed.mkv")
	idOf := func(p string) string {
		id, ferr := fileIDOf(p)
		require.NoError(t, ferr)
		return id
	}
	rows := e.putRows(
		models.MediaTransferHistory{Status: models.MediaTransferDone, Mode: models.MediaModeExisting, TargetPath: existing, TargetFileID: idOf(existing), MediaType: "movie", TMDBID: 1},
		models.MediaTransferHistory{Status: models.MediaTransferDone, Mode: models.MediaModeMove, TargetPath: moved, TargetFileID: idOf(moved), MediaType: "movie", TMDBID: 1},
		models.MediaTransferHistory{Status: models.MediaTransferDone, Mode: models.MediaModeHardlink, TargetPath: changed, TargetFileID: "1:2:3:4", MediaType: "movie", TMDBID: 1},
		models.MediaTransferHistory{Status: models.MediaTransferFailed, Mode: models.MediaModeHardlink, TargetPath: changed, MediaType: "movie", TMDBID: 1},
	)
	ids := []uint{rec.ID}
	for _, r := range rows {
		ids = append(ids, r.ID)
	}
	plan, err := e.svc.linkPlanFor(e.ctx, LinkScope{Key: "k", Records: ids})
	require.NoError(t, err)
	recIDs := func(p linkPlan) map[uint]int {
		out := map[uint]int{}
		for _, src := range p.sources {
			out[src.RecordID]++
		}
		return out
	}
	got := recIDs(plan)
	require.Len(t, got, 1, "只有整理好的硬链接那一条")
	assert.Equal(t, rec.TargetPath, plan.sources[0].Path)
	assert.Equal(t, rec.TargetFileID, plan.sources[0].ExpectFileID)
	assert.Greater(t, got[rec.ID], 1, "这条记录放进库的字幕与刮削文件也算已知的")
	reasons := map[string]string{}
	for _, pr := range plan.problems {
		reasons[filepath.Base(pr.Path)] += pr.Reason + ";"
	}
	assert.Contains(t, reasons["existing.mkv"], "导入前就有")
	assert.Contains(t, reasons["moved.mkv"], "移动整理")
	assert.Contains(t, reasons["changed.mkv"], "换成了别的")
	assert.Contains(t, reasons["changed.mkv"], "不是整理好的记录")
	plan2, err := e.svc.linkPlanFor(e.ctx, LinkScope{Key: "k", Records: ids, AllowExisting: true})
	require.NoError(t, err)
	assert.Len(t, recIDs(plan2), 2, "勾了导入前就有的文件就算上")
	assert.NotEqual(t, plan.fingerprint, plan2.fingerprint)
	assert.Contains(t, plan.roots, e.movies)
	assert.Contains(t, plan.roots, e.dlDir, "路径映射的本地目录")

	// 只有库里这一个链接与种子文件：链接数凑齐了，不用扫描；删光以后腾出这个文件的大小
	e.svc.Start()
	t.Cleanup(e.svc.Stop)
	v, err := e.svc.StartLinkScan(e.ctx, LinkScope{Key: "k2", Records: []uint{rec.ID}, Torrents: []LinkTorrent{{DownloaderID: 1, Hash: oppHash}}})
	require.NoError(t, err)
	v = e.waitLink(v.ID)
	assert.Zero(t, v.Scanned, "链接数都凑齐了，不用扫描")
	assert.NotNil(t, v.Problems, "没有问题时给空数组（接口里是 []，不是 null）")
	assert.Zero(t, v.ExtraLinks)
	e.dl.remove(oppHash)
	require.NoError(t, os.RemoveAll(filepath.Join(e.dlDir, oppName)))
	_, err = e.svc.DeleteHistoryWith(e.ctx, rec.ID, DeleteOptions{Files: true})
	require.NoError(t, err)
	p, err := e.svc.PurgeLinks(e.ctx, v.ID, nil)
	require.NoError(t, err)
	assert.GreaterOrEqual(t, p.FreedBytes, rec.Size, "所有链接都删了的文件算腾出的空间")
}

// 服务停了：排队的查找记成失败；没做完的查找不能拿来删
func TestLinkScanStopFailsQueued(t *testing.T) {
	e := newEnv(t)
	e.svc.Start()
	e.svc.links.mu.Lock()
	j := &linkJob{view: LinkScanView{ID: "q", Status: LinkQueued}, seen: e.Now()}
	e.svc.links.jobs["q"] = j
	e.svc.links.mu.Unlock()
	_, err := e.svc.CheckLinkScan(e.ctx, "q", LinkScope{Key: "k"})
	require.ErrorIs(t, err, ErrInvalid)
	_, err = e.svc.PurgeCheck(e.ctx, "q")
	require.ErrorIs(t, err, ErrInvalid)
	_, err = e.svc.PurgeCheck(e.ctx, "nope")
	require.ErrorIs(t, err, ErrNotFound)
	_, err = e.svc.PurgeLinks(e.ctx, "q", nil)
	require.ErrorIs(t, err, ErrInvalid)
	e.svc.Stop()
	e.svc.links.queue <- j
	e.svc.failQueuedLinks("停了")
	v, err := e.svc.LinkScan("q")
	require.NoError(t, err)
	assert.Equal(t, LinkFailed, v.Status)
	assert.Equal(t, "停了", v.Error)
}

// 只删种子（范围里没有它整理出的记录）：找到的链接里，整理记录在库里的文件（主文件与硬链接整理的字幕）挪进 Kept，
// 不算其他位置的链接，删的时候不删，删完还在；别的工具放的链接照常删。
func TestLinkScanKeepsRecordFiles(t *testing.T) {
	e := newEnv(t)
	e.defaultLibraries()
	e.settings(SettingsInput{MinVideoMB: 1})
	e.oppenheimer()
	_, err := e.svc.Organize(e.ctx, Request{DownloaderID: 1, Hash: oppHash})
	require.NoError(t, err)
	rec := e.history()[0]
	src := filepath.Join(e.dlDir, oppName, oppName+".mkv")
	sub := filepath.Join(e.dlDir, oppName, oppName+".chs.ass")
	var libSub string
	for _, x := range decodeExtras(rec.Extras) {
		if x.Source == sub {
			libSub = x.Target
		}
	}
	require.NotEmpty(t, libSub, "字幕按硬链接整理进库")
	require.True(t, sameFile(t, sub, libSub))
	extra := filepath.Join(e.dlDir, "copies", "opp.mkv")
	require.NoError(t, os.MkdirAll(filepath.Dir(extra), 0o755))
	require.NoError(t, os.Link(src, extra))
	e.svc.Start()
	t.Cleanup(e.svc.Stop)

	scope := LinkScope{Key: "torrent|1|" + oppHash, Torrents: []LinkTorrent{{DownloaderID: 1, Hash: oppHash}}}
	v, err := e.svc.StartLinkScan(e.ctx, scope)
	require.NoError(t, err)
	v = e.waitLink(v.ID)
	require.Equal(t, LinkDone, v.Status, v.Error)
	label := recordLabel(&rec)
	assert.Equal(t, []KeptLink{
		{Path: rec.TargetPath, Root: filepath.Join(e.root, "media", "movies"), RecordID: rec.ID, Label: label},
		{Path: libSub, Root: filepath.Join(e.root, "media", "movies"), RecordID: rec.ID, Label: label},
	}, sortedKept(v.Kept))
	main := targetOf(v, src)
	require.NotNil(t, main)
	assert.Equal(t, []string{src}, main.Known)
	assert.Equal(t, []string{rec.TargetPath}, main.Kept, "库里的文件挪进 Kept")
	require.Len(t, main.Extra, 1)
	assert.Equal(t, extra, main.Extra[0].Path)
	assert.Equal(t, 1, v.ExtraLinks, "只算 copies 那个")
	assert.Empty(t, targetOf(v, sub).Extra)

	e.dl.remove(oppHash)
	require.NoError(t, os.RemoveAll(filepath.Join(e.dlDir, oppName)))
	p, err := e.svc.PurgeLinks(e.ctx, v.ID, nil)
	require.NoError(t, err)
	require.Len(t, p.Steps, 1)
	assert.True(t, stepOf(p, extra).OK)
	assert.NoFileExists(t, extra)
	assert.FileExists(t, rec.TargetPath)
	assert.FileExists(t, libSub)
	assert.Equal(t, int64(7<<20), p.FreedBytes, "样片与花絮随种子删了；正片在库里还在，不算腾出来")
	for _, l := range p.Left {
		if l.Key == main.Key {
			assert.Equal(t, []string{rec.TargetPath}, l.Remaining)
		}
	}
	assert.Equal(t, models.MediaTransferDone, e.history()[0].Status, "整理记录不动")

	// 范围里的记录按记录删自己的文件，不当成 Kept（原盘、换过的文件也一样）
	kept, pinned, err := e.svc.recordLinks(e.ctx, hardlink.Targets{"k": {Key: "k", FileID: rec.TargetFileID, Extra: []hardlink.Link{{Path: rec.TargetPath, Root: e.root}}}},
		map[uint]bool{rec.ID: true})
	require.NoError(t, err)
	assert.Empty(t, kept)
	assert.Empty(t, pinned)
}

func sortedKept(in []KeptLink) []KeptLink {
	out := append([]KeptLink(nil), in...)
	sort.Slice(out, func(a, b int) bool { return out[a].Path < out[b].Path })
	return out
}

// 整理记录给人看的写法：剧集带季集，电影只有片名，没有片名时用编号。
func TestRecordLabel(t *testing.T) {
	assert.Equal(t, "《最后生还者》S02E01", recordLabel(&models.MediaTransferHistory{Title: "最后生还者", MediaType: models.MediaKindTV, Season: 2, Episode: 1}))
	assert.Equal(t, "《奥本海默》", recordLabel(&models.MediaTransferHistory{Title: "奥本海默", MediaType: models.MediaKindMovie}))
	assert.Equal(t, "整理记录 7", recordLabel(&models.MediaTransferHistory{ID: 7}))
}
