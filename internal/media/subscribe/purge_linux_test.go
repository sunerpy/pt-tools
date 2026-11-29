//go:build linux

package subscribe

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/sunerpy/pt-tools/internal/media/hardlink"
	"github.com/sunerpy/pt-tools/internal/media/organize"
	"github.com/sunerpy/pt-tools/internal/media/transfer"
	"github.com/sunerpy/pt-tools/models"
	"github.com/sunerpy/pt-tools/thirdpart/downloader"
)

// orgDLs 把假的下载器们接成整理入库用的（彻底删除的查找要列出下载器、读种子的文件）。
type orgDLs struct{ fakeDLs }

func (o orgDLs) ByName(ctx context.Context, _ string) (downloader.Downloader, models.DownloaderSetting, error) {
	return o.Get(ctx, 1)
}

func (o orgDLs) List(context.Context) ([]models.DownloaderSetting, error) {
	out := []models.DownloaderSetting{{ID: 1, Name: "qb"}}
	for _, id := range slices.Sorted(maps.Keys(o.others)) {
		out = append(out, models.DownloaderSetting{ID: id, Name: fmt.Sprintf("qb%d", id)})
	}
	return out, nil
}

// purgeFixture 是彻底删除用的场景：最后生还者第 2 季在追，E01、E02 硬链接进了剧集库；种子 h1、h2 的数据在下载目录里
// （真的文件，保存目录就是本机路径）。E01 还有三个别的链接：下载目录 copies 里的是辅种 x9 的文件，backup 里的没有种子在用，
// hidden 里的在 pt-tools 看不到的地方。删掉的种子从下载器里消失，连数据删的同时删掉它的数据（同真的下载器）。
type purgeFixture struct {
	sub                        *models.MediaSubscription
	lib                        models.MediaLibrary
	e01, e02                   models.MediaTransferHistory
	dl, copies, backup, hidden string
	e01Size, e02Size           int64
}

func (e *env) purgeFixture() purgeFixture {
	e.t.Helper()
	require.NoError(e.t, e.db.AutoMigrate(&models.MediaPathMap{}, &models.MediaWatchDir{}, &models.MediaOrganizeSetting{},
		&models.MediaReplaceJournal{}, &models.AppMeta{}, &models.DownloaderDirectory{}))
	root := e.t.TempDir()
	f := purgeFixture{dl: filepath.Join(root, "dl"), e01Size: 4096, e02Size: 2048}
	f.lib = models.MediaLibrary{Name: "剧集库", Kind: models.MediaKindTV, Path: filepath.Join(root, "tv"), Enabled: true}
	require.NoError(e.t, e.db.Create(&f.lib).Error)
	f.sub = e.sub(SubscriptionInput{MediaType: models.MediaKindTV, TMDBID: 100088, Season: 2})
	link := func(src, dst string) {
		require.NoError(e.t, os.MkdirAll(filepath.Dir(dst), 0o755))
		require.NoError(e.t, os.Link(src, dst))
	}
	pushed := true
	row := func(ep int, hash string, size int64) models.MediaTransferHistory {
		src := filepath.Join(f.dl, hash, "e.mkv")
		target := filepath.Join(f.lib.Path, "最后生还者 (2023)", "Season 02", fmt.Sprintf("S02E%02d.mkv", ep))
		require.NoError(e.t, os.MkdirAll(filepath.Dir(src), 0o755))
		require.NoError(e.t, os.WriteFile(src, make([]byte, size), 0o644))
		link(src, target)
		id, err := transfer.FileID(target)
		require.NoError(e.t, err)
		title := fmt.Sprintf("The.Last.of.Us.S02E%02d.1080p-HHWEB", ep)
		r := models.MediaTransferHistory{
			SourcePath: src, TargetPath: target, TargetFileID: id, MediaType: models.MediaKindTV, TMDBID: 100088, Season: 2, Episode: ep,
			Status: models.MediaTransferDone, Mode: models.MediaModeHardlink, InfoHash: hash, DownloaderID: 1, LibraryID: f.lib.ID, Size: size,
			TorrentName: title, Title: "最后生还者",
		}
		require.NoError(e.t, e.db.Create(&r).Error)
		h := hash
		require.NoError(e.t, e.db.Create(&models.TorrentInfo{
			SiteName: "hdsky", TorrentID: fmt.Sprint(10 + ep), TorrentHash: &h, DownloaderID: ptrUint(1), Title: title, IsPushed: &pushed,
			MediaType: models.MediaKindTV, TMDBID: 100088, MediaSeason: 2,
		}).Error)
		return r
	}
	f.e01, f.e02 = row(1, "h1", f.e01Size), row(2, "h2", f.e02Size)
	f.copies = filepath.Join(f.dl, "copies", "e01.mkv")
	f.backup = filepath.Join(f.dl, "backup", "e01.mkv")
	f.hidden = filepath.Join(root, "hidden", "e01.mkv")
	for _, p := range []string{f.copies, f.backup, f.hidden} {
		link(f.e01.SourcePath, p)
	}
	old := time.Now().Add(-30 * 24 * time.Hour).Unix()
	content := map[string]string{}
	seeding := func(hash, save, name string, size int64) downloader.Torrent {
		t := downloader.Torrent{
			ID: "id-" + hash, InfoHash: hash, Name: name, Progress: 1, IsCompleted: true, State: downloader.TorrentSeeding, SeedingTime: 100 * 3600,
			DateAdded: old, SavePath: save, ContentPath: filepath.Join(save, name), Ratio: 1.5, TotalSize: size,
		}
		content[t.ID] = t.ContentPath
		return t
	}
	e.dl.setTorrents(seeding("h1", f.dl, "h1", f.e01Size), seeding("h2", f.dl, "h2", f.e02Size), seeding("x9", filepath.Dir(f.copies), "e01.mkv", f.e01Size))
	e.dl.setFiles("id-h1", downloader.TorrentFile{Name: "h1/e.mkv", Size: f.e01Size, Progress: 1})
	e.dl.setFiles("id-h2", downloader.TorrentFile{Name: "h2/e.mkv", Size: f.e02Size, Progress: 1})
	e.dl.setFiles("id-x9", downloader.TorrentFile{Name: "e01.mkv", Size: f.e01Size, Progress: 1})
	e.dl.mu.Lock()
	e.dl.drop = true
	e.dl.onRemove = func(id string, removeData bool) {
		if removeData {
			require.NoError(e.t, os.RemoveAll(content[id]))
		}
	}
	e.dl.mu.Unlock()
	org := organize.New(organize.Config{DB: e.db, Now: e.Now, Downloaders: orgDLs{fakeDLs{dl: e.dl}}})
	org.Start()
	e.t.Cleanup(org.Stop)
	e.svc.cfg.Deleter = org
	return f
}

// waitItemScan 等查找做完（或失败）。
func (e *env) waitItemScan(id string) *ItemLinkScan {
	e.t.Helper()
	var v *ItemLinkScan
	var err error
	require.Eventually(e.t, func() bool {
		v, err = e.svc.LinkScan(e.ctx, id)
		return err != nil || v.Status == organize.LinkDone || v.Status == organize.LinkFailed
	}, 10*time.Second, 10*time.Millisecond)
	require.NoError(e.t, err)
	require.Equal(e.t, organize.LinkDone, v.Status, v.Error)
	return v
}

// targetWith 是查找结果里包含路径 p 的文件。
func targetWith(v *ItemLinkScan, p string) *hardlink.Target {
	for i := range v.Targets {
		if slices.Contains(v.Targets[i].Known, p) {
			return &v.Targets[i]
		}
	}
	return nil
}

func linkStep(t *testing.T, res *DeleteResult, path string) organize.LinkStep {
	t.Helper()
	require.NotNil(t, res.Links)
	for _, st := range res.Links.Steps {
		if st.Path == path {
			return st
		}
	}
	require.FailNow(t, "没有这个链接", "%s %+v", path, res.Links.Steps)
	return organize.LinkStep{}
}

func leftOf(res *DeleteResult, key string) *organize.TargetLeft {
	for i := range res.Links.Left {
		if res.Links.Left[i].Key == key {
			return &res.Links.Left[i]
		}
	}
	return nil
}

func purgeTorrents(hashes ...string) []DeleteTorrentReq {
	out := make([]DeleteTorrentReq, 0, len(hashes))
	for _, h := range hashes {
		out = append(out, DeleteTorrentReq{TorrentKey: TorrentKey{1, h}, DeleteData: true})
	}
	return out
}

// 彻底删除：先查找（用着同一个文件的辅种、其他位置的链接、看不到的链接数），再按查找结果删：订阅暂停，种子与辅种连数据删，
// 库里的文件删，最后删其他位置的链接，写明还剩下的与腾出的空间。没查找、没选全库里的文件、查找以后范围变了的都不删。
func TestDeleteItemPurge(t *testing.T) {
	e := newEnv(t)
	f := e.purgeFixture()
	sel := season2()
	ids := []uint{f.e01.ID, f.e02.ID}
	_, err := e.svc.DeleteItem(e.ctx, DeleteRequest{DeleteSelector: sel, HistoryIDs: ids, Torrents: purgeTorrents("h1", "h2"), Purge: true})
	require.ErrorIs(t, err, ErrInvalid, "没有查找")

	scan, err := e.svc.StartItemLinkScan(e.ctx, ItemLinkScanRequest{DeleteSelector: sel})
	require.NoError(t, err)
	v := e.waitItemScan(scan.ID)
	assert.Equal(t, 2, v.ExtraLinks, "copies 与 backup")
	main := targetWith(v, f.e01.TargetPath)
	require.NotNil(t, main)
	assert.ElementsMatch(t, []string{f.e01.SourcePath, f.e01.TargetPath}, main.Known)
	require.NotNil(t, main.Missing)
	assert.Equal(t, 1, *main.Missing, "hidden 那个看不到")
	require.Len(t, v.LinkedTorrents, 1)
	x9 := v.LinkedTorrents[0]
	assert.Equal(t, "x9", x9.Hash)
	assert.True(t, x9.Present)
	assert.True(t, x9.Deletable, x9.Why)
	assert.Equal(t, []string{f.copies}, x9.Paths)
	again, err := e.svc.StartItemLinkScan(e.ctx, ItemLinkScanRequest{DeleteSelector: sel})
	require.NoError(t, err)
	assert.Equal(t, v.ID, again.ID, "同一个范围回同一次查找")
	require.Len(t, again.LinkedTorrents, 1, "回的是做完的那次时也带上关联种子（网页直接用开始查找的结果）")
	assert.True(t, again.LinkedTorrents[0].Deletable)
	other, err := e.svc.StartItemLinkScan(e.ctx, ItemLinkScanRequest{DeleteSelector: sel, AllowExisting: true})
	require.NoError(t, err)
	assert.NotEqual(t, v.ID, other.ID, "范围不同是另一次查找")

	_, err = e.svc.DeleteItem(e.ctx, DeleteRequest{DeleteSelector: sel, HistoryIDs: ids[:1], Torrents: purgeTorrents("h1"), Purge: true, LinkScanID: v.ID})
	require.ErrorIs(t, err, ErrInvalid, "没选全库里的文件")
	_, err = e.svc.DeleteItem(e.ctx, DeleteRequest{DeleteSelector: sel, HistoryIDs: ids, Torrents: purgeTorrents("h1"), Purge: true, LinkScanID: "nope"})
	require.ErrorIs(t, err, ErrNotFound)
	_, err = e.svc.LinkScan(e.ctx, "nope")
	require.ErrorIs(t, err, ErrNotFound)
	// 查找以后 h2 不在下载器里了：范围变了，要重新查找（什么都没删）
	e.dl.mu.Lock()
	all := slices.Clone(e.dl.torrents)
	e.dl.mu.Unlock()
	e.dl.setTorrents(all[0], all[2])
	_, err = e.svc.DeleteItem(e.ctx, DeleteRequest{DeleteSelector: sel, HistoryIDs: ids, Torrents: purgeTorrents("h1"), Purge: true, LinkScanID: v.ID})
	require.ErrorIs(t, err, organize.ErrStale)
	assert.Empty(t, e.dl.removed)
	e.dl.setTorrents(all...)

	res, err := e.svc.DeleteItem(e.ctx, DeleteRequest{DeleteSelector: sel, HistoryIDs: ids, Torrents: purgeTorrents("h1", "h2", "x9"), Purge: true, LinkScanID: v.ID})
	require.NoError(t, err)
	assert.Zero(t, res.Failed, "%+v", res.Steps)
	for _, h := range []string{"h1", "h2", "x9"} {
		assert.Equal(t, "连数据删了", torrentStep(t, res, 1, h).Message, h)
	}
	kinds := make([]string, 0, len(res.Steps))
	for _, st := range res.Steps {
		kinds = append(kinds, st.Kind)
	}
	assert.Equal(t, []string{DeleteStepSubscription, DeleteStepTorrent, DeleteStepTorrent, DeleteStepTorrent, DeleteStepFile, DeleteStepFile}, kinds)
	assert.Equal(t, models.MediaSubPaused, e.subRow(f.sub.ID).Status)
	assert.Equal(t, "已经不在了", linkStep(t, res, f.copies).Message, "辅种连数据删的时候没了")
	st := linkStep(t, res, f.backup)
	assert.True(t, st.OK, st.Message)
	assert.Equal(t, 1, st.RemovedDirs)
	for _, p := range []string{f.e01.TargetPath, f.e02.TargetPath, f.copies, f.backup, f.e01.SourcePath} {
		assert.NoFileExists(t, p)
	}
	assert.NoDirExists(t, filepath.Dir(f.backup))
	assert.DirExists(t, f.dl, "根目录不删")
	assert.FileExists(t, f.hidden, "看不到的地方不删")
	l1 := leftOf(res, main.Key)
	require.NotNil(t, l1)
	assert.Empty(t, l1.Remaining)
	assert.Equal(t, 1, *l1.Missing)
	assert.Equal(t, f.e02Size, res.Links.FreedBytes, "E01 还有一个链接在看不到的地方，腾不出来")
}

// 彻底删除时辅种受保护又没确认：辅种不删，它在用的那个链接也不删；结果写明这个文件还剩下哪些路径。
func TestDeleteItemPurgeKeepsUsedLinks(t *testing.T) {
	e := newEnv(t)
	f := e.purgeFixture()
	sel := season2()
	scan, err := e.svc.StartItemLinkScan(e.ctx, ItemLinkScanRequest{DeleteSelector: sel})
	require.NoError(t, err)
	e.waitItemScan(scan.ID)
	// 查找以后辅种带上了保留标签
	e.dl.mu.Lock()
	for i := range e.dl.torrents {
		if e.dl.torrents[i].InfoHash == "x9" {
			e.dl.torrents[i].Tags = "pt-tools-keep"
		}
	}
	e.dl.mu.Unlock()
	v, err := e.svc.LinkScan(e.ctx, scan.ID)
	require.NoError(t, err)
	require.Len(t, v.LinkedTorrents, 1)
	assert.False(t, v.LinkedTorrents[0].Deletable)
	assert.Equal(t, "带保留标签 pt-tools-keep", v.LinkedTorrents[0].Why)

	res, err := e.svc.DeleteItem(e.ctx, DeleteRequest{
		DeleteSelector: sel, HistoryIDs: []uint{f.e01.ID, f.e02.ID}, Torrents: purgeTorrents("h1", "h2", "x9"), Purge: true, LinkScanID: scan.ID,
		Subscription: DeleteSubKeep,
	})
	require.NoError(t, err)
	st := torrentStep(t, res, 1, "x9")
	assert.False(t, st.OK)
	assert.Equal(t, "受保护，没有删：带保留标签 pt-tools-keep", st.Message)
	assert.Equal(t, 1, res.Failed)
	cp := linkStep(t, res, f.copies)
	assert.False(t, cp.OK)
	assert.Equal(t, "种子「e01.mkv」还在用它，没有删", cp.Message)
	assert.True(t, cp.Skipped, "有意不删，不算没做成")
	assert.FileExists(t, f.copies)
	assert.True(t, linkStep(t, res, f.backup).OK)
	assert.NoFileExists(t, f.backup)
	main := leftOf(res, keyOfFile(t, f.copies))
	require.NotNil(t, main)
	assert.Equal(t, []string{f.copies}, main.Remaining)
	assert.Equal(t, f.e02Size, res.Links.FreedBytes)
	assert.Equal(t, models.MediaSubActive, e.subRow(f.sub.ID).Status, "选了保留，订阅不动")
}

// 彻底删除前复查：有下载器读不到时整次不做（什么都不删）；另一台下载器上受保护、没确认的种子用着同一个路径时，
// 这个种子只删种子、数据留着（不然下载器连数据删会删掉它在做种的文件）。
func TestDeleteItemPurgeSafety(t *testing.T) {
	e := newEnv(t)
	f := e.purgeFixture()
	other := &fakeDL{}
	old := time.Now().Add(-30 * 24 * time.Hour).Unix()
	// 另一台下载器上和 h1 同一个路径、受保护的辅种 y1；和 h2 同一个路径、不受保护的辅种 z2（这次一起删，h2 照样连数据删）
	other.setTorrents(downloader.Torrent{
		ID: "id-y1", InfoHash: "y1", Name: "跨下载器辅种", Progress: 1, IsCompleted: true, State: downloader.TorrentSeeding, SeedingTime: 100 * 3600,
		DateAdded: old, SavePath: f.dl, ContentPath: filepath.Join(f.dl, "h1"), Tags: "pt-tools-keep",
	}, downloader.Torrent{
		ID: "id-z2", InfoHash: "z2", Name: "h2", Progress: 1, IsCompleted: true, State: downloader.TorrentSeeding, SeedingTime: 100 * 3600,
		DateAdded: old, SavePath: f.dl, ContentPath: filepath.Join(f.dl, "h2"),
	})
	other.setFiles("id-y1", downloader.TorrentFile{Name: "h1/e.mkv", Size: f.e01Size, Progress: 1})
	other.setFiles("id-z2", downloader.TorrentFile{Name: "h2/e.mkv", Size: f.e02Size, Progress: 1})
	dls := fakeDLs{dl: e.dl, others: map[uint]*fakeDL{2: other}}
	e.svc.cfg.Downloaders = dls
	org := organize.New(organize.Config{DB: e.db, Now: e.Now, Downloaders: orgDLs{dls}})
	org.Start()
	t.Cleanup(org.Stop)
	e.svc.cfg.Deleter = org
	sel := season2()
	scan, err := e.svc.StartItemLinkScan(e.ctx, ItemLinkScanRequest{DeleteSelector: sel})
	require.NoError(t, err)
	v := e.waitItemScan(scan.ID)
	var keys []string
	for _, l := range v.LinkedTorrents {
		keys = append(keys, fmt.Sprintf("%d|%s|%v", l.DownloaderID, l.Hash, l.Deletable))
	}
	assert.ElementsMatch(t, []string{"1|x9|true", "2|y1|false", "2|z2|true"}, keys)
	torrents := append(purgeTorrents("h1", "h2", "x9"), DeleteTorrentReq{TorrentKey: TorrentKey{DownloaderID: 2, Hash: "z2"}, DeleteData: true})
	req := DeleteRequest{
		DeleteSelector: sel, HistoryIDs: []uint{f.e01.ID, f.e02.ID}, Torrents: torrents, Purge: true, LinkScanID: scan.ID,
		Subscription: DeleteSubKeep,
	}

	other.mu.Lock()
	other.listErr = errors.New("connection refused")
	other.mu.Unlock()
	_, err = e.svc.DeleteItem(e.ctx, req)
	require.ErrorIs(t, err, ErrBlocked)
	assert.Contains(t, err.Error(), "读不到下载器「qb2」的种子")
	assert.Empty(t, e.dl.removed, "什么都没删")
	assert.FileExists(t, f.e01.TargetPath)
	other.mu.Lock()
	other.listErr = nil
	other.mu.Unlock()

	res, err := e.svc.DeleteItem(e.ctx, req)
	require.NoError(t, err)
	assert.Equal(t, "只删了种子：数据还有种子「跨下载器辅种」在用，数据留着", torrentStep(t, res, 1, "h1").Message)
	assert.Equal(t, "连数据删了", torrentStep(t, res, 1, "h2").Message, "同一个路径的 z2 也一起删")
	assert.Equal(t, "连数据删了", torrentStep(t, res, 2, "z2").Message)
	assert.ElementsMatch(t, []string{"id-h1:false", "id-h2:true", "id-x9:true"}, e.dl.removed)
	assert.FileExists(t, f.e01.SourcePath, "y1 在做种的文件留着")
	assert.NoFileExists(t, f.e01.TargetPath, "库里的文件照样删")
}

// 种子的数据文件是范围以外的整理记录在用的（那条记录在库里的文件就是它，例如种子直接下载在别的库的目录里）：
// 只删种子，数据留着，写明是哪条记录。
func TestDeleteItemPurgeKeepsPinnedData(t *testing.T) {
	e := newEnv(t)
	f := e.purgeFixture()
	id, err := transfer.FileID(f.e02.SourcePath)
	require.NoError(t, err)
	require.NoError(t, e.db.Create(&models.MediaTransferHistory{
		SourcePath: "/elsewhere/other.mkv", TargetPath: f.e02.SourcePath, TargetFileID: id, Mode: models.MediaModeExisting, Status: models.MediaTransferDone,
		MediaType: models.MediaKindTV, TMDBID: 7, Season: 1, Episode: 1, Title: "别的剧", LibraryID: f.lib.ID,
	}).Error)
	sel := season2()
	scan, err := e.svc.StartItemLinkScan(e.ctx, ItemLinkScanRequest{DeleteSelector: sel})
	require.NoError(t, err)
	v := e.waitItemScan(scan.ID)
	var labels []string
	for _, k := range v.Kept {
		labels = append(labels, k.Label)
	}
	assert.Contains(t, labels, "《别的剧》S01E01")
	assert.Contains(t, v.KeepData, KeepDataNote{DownloaderID: 1, Hash: "h2", Reason: "数据文件是整理记录《别的剧》S01E01在用的"}, "预览写明只删种子")
	res, err := e.svc.DeleteItem(e.ctx, DeleteRequest{
		DeleteSelector: sel, HistoryIDs: []uint{f.e01.ID, f.e02.ID}, Torrents: purgeTorrents("h1", "h2", "x9"), Purge: true, LinkScanID: scan.ID,
		Subscription: DeleteSubKeep,
	})
	require.NoError(t, err)
	assert.Equal(t, "只删了种子：数据文件是整理记录《别的剧》S01E01在用的，数据留着", torrentStep(t, res, 1, "h2").Message)
	assert.FileExists(t, f.e02.SourcePath, "别的记录在库里的文件留着")
	assert.Contains(t, e.dl.removed, "id-h2:false")
}

// 整季包里还有这次没选的集（正片不都在范围里）：只查找和范围里的记录是同一个文件的那些，预览写明只删种子；勾上它删时只删种子，
// 没选的集留着。
func TestDeleteItemPurgeRestrictedPack(t *testing.T) {
	e := newEnv(t)
	f := e.purgeFixture()
	org := e.svc.cfg.Deleter.(*organize.Service)
	_, err := org.SaveSettings(e.ctx, organize.SettingsInput{MinVideoMB: 1})
	require.NoError(t, err)
	pack := filepath.Join(f.dl, "pk")
	require.NoError(t, os.MkdirAll(pack, 0o755))
	require.NoError(t, os.Link(f.e01.SourcePath, filepath.Join(pack, "e01.mkv")))
	other := filepath.Join(pack, "s03e01.mkv")
	require.NoError(t, os.WriteFile(other, make([]byte, 2<<20), 0o644))
	e.dl.mu.Lock()
	list := append([]downloader.Torrent(nil), e.dl.torrents...)
	e.dl.mu.Unlock()
	e.dl.setTorrents(append(list, downloader.Torrent{
		ID: "id-pk", InfoHash: "pk", Name: "pk", Progress: 1, IsCompleted: true, State: downloader.TorrentSeeding, SeedingTime: 100 * 3600,
		DateAdded: time.Now().Add(-30 * 24 * time.Hour).Unix(), SavePath: f.dl, ContentPath: pack,
	})...)
	e.dl.setFiles("id-pk", downloader.TorrentFile{Name: "pk/e01.mkv", Size: f.e01Size, Progress: 1}, downloader.TorrentFile{Name: "pk/s03e01.mkv", Size: 2 << 20, Progress: 1})
	pushed, h := true, "pk"
	require.NoError(t, e.db.Create(&models.TorrentInfo{
		SiteName: "hdsky", TorrentID: "99", TorrentHash: &h, DownloaderID: ptrUint(1), Title: "The.Last.of.Us.S02.Complete", IsPushed: &pushed,
		MediaType: models.MediaKindTV, TMDBID: 100088, MediaSeason: 2,
	}).Error)
	sel := season2()
	scan, err := e.svc.StartItemLinkScan(e.ctx, ItemLinkScanRequest{DeleteSelector: sel})
	require.NoError(t, err)
	v := e.waitItemScan(scan.ID)
	assert.Nil(t, targetWith(v, other), "没选的那一集不算")
	assert.Contains(t, v.KeepData, KeepDataNote{DownloaderID: 1, Hash: "pk", Reason: "种子里还有这次没选的内容"})
	res, err := e.svc.DeleteItem(e.ctx, DeleteRequest{
		DeleteSelector: sel, HistoryIDs: []uint{f.e01.ID, f.e02.ID}, Torrents: purgeTorrents("h1", "h2", "x9", "pk"), Purge: true, LinkScanID: scan.ID,
		Subscription: DeleteSubKeep,
	})
	require.NoError(t, err)
	assert.Equal(t, "只删了种子：种子里还有这次没选的内容，数据留着", torrentStep(t, res, 1, "pk").Message)
	assert.FileExists(t, other)
	assert.Contains(t, e.dl.removed, "id-pk:false")
}

// 整部剧的查找：所有季的库文件都是要找的文件；只选一季时别的季的不算。
func TestItemLinkScanAllSeasons(t *testing.T) {
	e := newEnv(t)
	f := e.purgeFixture()
	s1 := filepath.Join(f.lib.Path, "最后生还者 (2023)", "Season 01", "S01E01.mkv")
	require.NoError(t, os.MkdirAll(filepath.Dir(s1), 0o755))
	require.NoError(t, os.WriteFile(s1, []byte("s1"), 0o644))
	id, err := transfer.FileID(s1)
	require.NoError(t, err)
	require.NoError(t, e.db.Create(&models.MediaTransferHistory{
		SourcePath: "/elsewhere/s1.mkv", TargetPath: s1, TargetFileID: id, MediaType: models.MediaKindTV, TMDBID: 100088, Season: 1, Episode: 1,
		Status: models.MediaTransferDone, Mode: models.MediaModeCopy, LibraryID: f.lib.ID, Size: 2,
	}).Error)
	whole, err := e.svc.StartItemLinkScan(e.ctx, ItemLinkScanRequest{DeleteSelector: DeleteSelector{MediaType: models.MediaKindTV, TMDBID: 100088, AllSeasons: true}})
	require.NoError(t, err)
	wv := e.waitItemScan(whole.ID)
	assert.NotNil(t, targetWith(wv, s1))
	assert.NotNil(t, targetWith(wv, f.e02.TargetPath))
	one, err := e.svc.StartItemLinkScan(e.ctx, ItemLinkScanRequest{DeleteSelector: season2()})
	require.NoError(t, err)
	ov := e.waitItemScan(one.ID)
	assert.Nil(t, targetWith(ov, s1))
	assert.NotNil(t, targetWith(ov, f.e02.TargetPath))
	_, err = e.svc.StartItemLinkScan(e.ctx, ItemLinkScanRequest{DeleteSelector: DeleteSelector{MediaType: models.MediaKindTV, TMDBID: 100088, Season: 1, AllSeasons: true}})
	require.ErrorIs(t, err, ErrInvalid)
}

// keyOfFile 是一个文件在查找结果里的编号（设备与 inode）。
func keyOfFile(t *testing.T, p string) string {
	t.Helper()
	id, err := transfer.FileID(p)
	require.NoError(t, err)
	n := 0
	for i, c := range id {
		if c == ':' {
			n++
			if n == 2 {
				return id[:i]
			}
		}
	}
	return id
}

// 一个种子的彻底删除（App 的种子页）：查找它的数据文件与整理出的记录的其他链接、关联的辅种；删的时候暂停下载过它的订阅，
// 删它与辅种（连数据）、它整理出的库文件，再删其他位置的链接；别的种子与它们的库文件不动。范围变了、不是种子的查找、参数不对的都不删。
func TestPurgeTorrent(t *testing.T) {
	e := newEnv(t)
	f := e.purgeFixture()
	require.NoError(t, e.db.Create(&models.MediaSubscriptionTorrent{
		SubscriptionID: f.sub.ID, SiteName: "hdsky", TorrentID: "11", InfoHash: "H1", DownloaderID: 1, Status: models.MediaSubTorrentDone,
	}).Error)

	for _, bad := range []TorrentPurgeTarget{{}, {DownloaderID: 1}, {TaskID: "id-h1"}} {
		_, err := e.svc.StartTorrentPurgeScan(e.ctx, bad)
		require.ErrorIs(t, err, ErrInvalid, "%+v", bad)
	}
	_, err := e.svc.StartTorrentPurgeScan(e.ctx, TorrentPurgeTarget{DownloaderID: 1, TaskID: "nope"})
	require.ErrorIs(t, err, ErrNotFound)

	scan, err := e.svc.StartTorrentPurgeScan(e.ctx, TorrentPurgeTarget{DownloaderID: 1, TaskID: "id-h1"})
	require.NoError(t, err)
	var v *TorrentPurgeScan
	require.Eventually(t, func() bool {
		v, err = e.svc.TorrentPurgeScan(e.ctx, scan.ID)
		return err != nil || v.Status == organize.LinkDone || v.Status == organize.LinkFailed
	}, 10*time.Second, 10*time.Millisecond)
	require.NoError(t, err)
	require.Equal(t, organize.LinkDone, v.Status, v.Error)
	assert.Equal(t, LinkedView{
		LinkedTorrent: organize.LinkedTorrent{DownloaderID: 1, Downloader: "qb", Hash: "h1", Name: "h1"}, Present: true, Deletable: true,
	}, v.Torrent)
	require.Len(t, v.Records, 1)
	assert.Equal(t, f.e01.ID, v.Records[0].ID)
	assert.Equal(t, []TorrentPurgeSubscription{{ID: f.sub.ID, Title: "最后生还者 第 2 季", Status: models.MediaSubActive}}, v.Subscriptions)
	require.Len(t, v.LinkedTorrents, 1)
	assert.Equal(t, "x9", v.LinkedTorrents[0].Hash)
	assert.Equal(t, 2, v.ExtraLinks, "copies 与 backup")
	again, err := e.svc.StartTorrentPurgeScan(e.ctx, TorrentPurgeTarget{DownloaderID: 1, TaskID: "H1"})
	require.NoError(t, err)
	assert.Equal(t, scan.ID, again.ID, "按 hash 认也是同一个种子、同一次查找")

	// 条目详情的查找不能拿来删一个种子；种子的查找也不当条目的看
	item, err := e.svc.StartItemLinkScan(e.ctx, ItemLinkScanRequest{DeleteSelector: season2()})
	require.NoError(t, err)
	e.waitItemScan(item.ID)
	_, err = e.svc.PurgeTorrent(e.ctx, TorrentPurgeRequest{ScanID: item.ID})
	require.ErrorIs(t, err, ErrInvalid)
	_, err = e.svc.TorrentPurgeScan(e.ctx, item.ID)
	require.ErrorIs(t, err, ErrNotFound)
	for _, bad := range []TorrentPurgeRequest{{}, {ScanID: scan.ID, Subscription: DeleteSubDelete}} {
		_, err = e.svc.PurgeTorrent(e.ctx, bad)
		require.ErrorIs(t, err, ErrInvalid, "%+v", bad)
	}

	// 查找以后这个种子又整理出一个文件：要重新查找
	sub := f.e01.TargetPath + ".ass"
	require.NoError(t, os.WriteFile(sub, []byte("字幕"), 0o644))
	subID, err := transfer.FileID(sub)
	require.NoError(t, err)
	extra := models.MediaTransferHistory{
		SourcePath: f.e01.SourcePath + ".ass", TargetPath: sub, TargetFileID: subID, MediaType: models.MediaKindTV, TMDBID: 100088, Season: 2, Episode: 1,
		Status: models.MediaTransferDone, Mode: models.MediaModeCopy, InfoHash: "h1", DownloaderID: 1, LibraryID: f.lib.ID,
	}
	require.NoError(t, e.db.Create(&extra).Error)
	_, err = e.svc.PurgeTorrent(e.ctx, TorrentPurgeRequest{ScanID: scan.ID})
	require.ErrorIs(t, err, organize.ErrStale)
	require.NoError(t, e.db.Delete(&extra).Error)
	require.NoError(t, os.Remove(sub))
	assert.Empty(t, e.dl.removed)

	res, err := e.svc.PurgeTorrent(e.ctx, TorrentPurgeRequest{ScanID: scan.ID})
	require.NoError(t, err)
	assert.Zero(t, res.Failed, "%+v", res.Steps)
	assert.Equal(t, "暂停了", stepOf(t, res, DeleteStepSubscription, func(DeleteStep) bool { return true }).Message)
	assert.Equal(t, models.MediaSubPaused, e.subRow(f.sub.ID).Status)
	assert.Equal(t, "连数据删了", torrentStep(t, res, 1, "h1").Message)
	assert.Equal(t, "连数据删了", torrentStep(t, res, 1, "x9").Message)
	assert.True(t, stepOf(t, res, DeleteStepFile, func(st DeleteStep) bool { return st.ID == f.e01.ID }).OK)
	assert.Equal(t, []string{"id-h1:true", "id-x9:true"}, e.dl.removed, "别的种子不动")
	assert.Equal(t, "已经不在了", linkStep(t, res, f.copies).Message)
	assert.True(t, linkStep(t, res, f.backup).OK)
	for _, p := range []string{f.e01.TargetPath, f.e01.SourcePath, f.copies, f.backup} {
		assert.NoFileExists(t, p)
	}
	assert.FileExists(t, f.hidden)
	assert.FileExists(t, f.e02.TargetPath, "E02 的库文件不动")
	assert.FileExists(t, f.e02.SourcePath)
	assert.Zero(t, res.Links.FreedBytes, "E01 还有一个链接在看不到的地方")
}

// 种子受保护又没确认：种子留着，它整理出的库文件与没人用的其他链接照样删；订阅选了不动就不动。
func TestPurgeTorrentProtected(t *testing.T) {
	e := newEnv(t)
	f := e.purgeFixture()
	require.NoError(t, e.db.Create(&models.MediaSubscriptionTorrent{
		SubscriptionID: f.sub.ID, SiteName: "hdsky", TorrentID: "12", InfoHash: "h2", DownloaderID: 1, Status: models.MediaSubTorrentDone,
	}).Error)
	e.dl.mu.Lock()
	for i := range e.dl.torrents {
		if e.dl.torrents[i].InfoHash == "h2" {
			e.dl.torrents[i].Tags = "pt-tools-keep"
		}
	}
	e.dl.mu.Unlock()
	scan, err := e.svc.StartTorrentPurgeScan(e.ctx, TorrentPurgeTarget{DownloaderID: 1, TaskID: "id-h2"})
	require.NoError(t, err)
	require.Eventually(t, func() bool {
		v, verr := e.svc.TorrentPurgeScan(e.ctx, scan.ID)
		return verr == nil && v.Status == organize.LinkDone
	}, 10*time.Second, 10*time.Millisecond)
	v, err := e.svc.TorrentPurgeScan(e.ctx, scan.ID)
	require.NoError(t, err)
	assert.False(t, v.Torrent.Deletable)
	assert.Equal(t, "带保留标签 pt-tools-keep", v.Torrent.Why)
	assert.Empty(t, v.LinkedTorrents)

	res, err := e.svc.PurgeTorrent(e.ctx, TorrentPurgeRequest{ScanID: scan.ID, Subscription: DeleteSubKeep})
	require.NoError(t, err)
	assert.Equal(t, "受保护，没有删：带保留标签 pt-tools-keep", torrentStep(t, res, 1, "h2").Message)
	assert.Equal(t, models.MediaSubActive, e.subRow(f.sub.ID).Status, "选了不动")
	assert.NoFileExists(t, f.e02.TargetPath, "库文件照样删")
	assert.FileExists(t, f.e02.SourcePath, "种子的数据留着")
	require.NotNil(t, res.Links)
	assert.Empty(t, res.Links.Steps, "E02 没有其他位置的链接")
	assert.Empty(t, e.dl.removed)
}

// 查找做完以后读不到整理记录、订阅或订阅的种子：看结果与删都回错误，什么都不删；没有整理记录、没有订阅的种子（辅种）照常能查。
func TestPurgeTorrentReadFailures(t *testing.T) {
	e := newEnv(t)
	f := e.purgeFixture()
	require.NoError(t, e.db.Create(&models.MediaSubscriptionTorrent{
		SubscriptionID: f.sub.ID, SiteName: "hdsky", TorrentID: "11", InfoHash: "h1", DownloaderID: 1, Status: models.MediaSubTorrentDone,
	}).Error)
	wait := func(id string) *TorrentPurgeScan {
		var v *TorrentPurgeScan
		var err error
		require.Eventually(t, func() bool {
			v, err = e.svc.TorrentPurgeScan(e.ctx, id)
			return err != nil || v.Status == organize.LinkDone || v.Status == organize.LinkFailed
		}, 10*time.Second, 10*time.Millisecond)
		require.NoError(t, err)
		require.Equal(t, organize.LinkDone, v.Status, v.Error)
		return v
	}
	cross, err := e.svc.StartTorrentPurgeScan(e.ctx, TorrentPurgeTarget{DownloaderID: 1, TaskID: "id-x9"})
	require.NoError(t, err)
	v := wait(cross.ID)
	assert.Empty(t, v.Records, "辅种没有整理记录")
	assert.Empty(t, v.Subscriptions)

	scan, err := e.svc.StartTorrentPurgeScan(e.ctx, TorrentPurgeTarget{DownloaderID: 1, TaskID: "id-h1"})
	require.NoError(t, err)
	wait(scan.ID)
	canceled, cancel := context.WithCancel(e.ctx)
	cancel()
	_, err = e.svc.TorrentPurgeScan(canceled, scan.ID)
	require.ErrorContains(t, err, "读取整理记录失败")
	_, err = e.svc.PurgeTorrent(canceled, TorrentPurgeRequest{ScanID: scan.ID})
	require.ErrorContains(t, err, "读取整理记录失败")

	require.NoError(t, e.db.Migrator().DropTable(&models.MediaSubscription{}))
	_, err = e.svc.TorrentPurgeScan(e.ctx, scan.ID)
	require.ErrorContains(t, err, "读取订阅失败")
	_, err = e.svc.PurgeTorrent(e.ctx, TorrentPurgeRequest{ScanID: scan.ID})
	require.ErrorContains(t, err, "读取订阅失败", "暂停不了订阅就不删")
	require.NoError(t, e.db.Migrator().DropTable(&models.MediaSubscriptionTorrent{}))
	_, err = e.svc.TorrentPurgeScan(e.ctx, scan.ID)
	require.ErrorContains(t, err, "读取订阅的种子失败")

	assert.Empty(t, e.dl.removed)
	for _, p := range []string{f.e01.TargetPath, f.e01.SourcePath, f.copies, f.backup} {
		assert.FileExists(t, p)
	}
}

// 受保护的种子在 confirm_protected 里确认了就删（hash 不分大小写）。
func TestPurgeTorrentConfirmProtected(t *testing.T) {
	e := newEnv(t)
	f := e.purgeFixture()
	e.dl.mu.Lock()
	for i := range e.dl.torrents {
		if e.dl.torrents[i].InfoHash == "h2" {
			e.dl.torrents[i].Tags = "pt-tools-keep"
		}
	}
	e.dl.mu.Unlock()
	scan, err := e.svc.StartTorrentPurgeScan(e.ctx, TorrentPurgeTarget{DownloaderID: 1, TaskID: "id-h2"})
	require.NoError(t, err)
	require.Eventually(t, func() bool {
		v, verr := e.svc.TorrentPurgeScan(e.ctx, scan.ID)
		return verr == nil && v.Status == organize.LinkDone
	}, 10*time.Second, 10*time.Millisecond)

	res, err := e.svc.PurgeTorrent(e.ctx, TorrentPurgeRequest{ScanID: scan.ID, ConfirmProtected: []TorrentKey{{DownloaderID: 1, Hash: "H2"}}})
	require.NoError(t, err)
	assert.Zero(t, res.Failed, "%+v", res.Steps)
	assert.Equal(t, "连数据删了；受保护（带保留标签 pt-tools-keep），确认了删除", torrentStep(t, res, 1, "h2").Message)
	assert.Equal(t, []string{"id-h2:true"}, e.dl.removed)
	assert.NoFileExists(t, f.e02.TargetPath)
	assert.NoFileExists(t, f.e02.SourcePath)
	assert.Equal(t, f.e02Size, res.Links.FreedBytes, "E02 没有别的链接，删完就腾出来了")
}

// 彻底删除辅种（它没有整理记录）：找到的链接里原种子整理进库的那一集是别的整理记录的文件，写进 Kept、不删，记录还是已整理；
// 辅种连数据删了，空间没腾出来（库里的文件还在）。
func TestPurgeTorrentKeepsOtherRecords(t *testing.T) {
	e := newEnv(t)
	f := e.purgeFixture()
	scan, err := e.svc.StartTorrentPurgeScan(e.ctx, TorrentPurgeTarget{DownloaderID: 1, TaskID: "id-x9"})
	require.NoError(t, err)
	var v *TorrentPurgeScan
	require.Eventually(t, func() bool {
		v, err = e.svc.TorrentPurgeScan(e.ctx, scan.ID)
		return err != nil || v.Status == organize.LinkDone || v.Status == organize.LinkFailed
	}, 10*time.Second, 10*time.Millisecond)
	require.NoError(t, err)
	require.Equal(t, organize.LinkDone, v.Status, v.Error)
	assert.Empty(t, v.Records)
	require.Len(t, v.Kept, 1)
	assert.Equal(t, organize.KeptLink{Path: f.e01.TargetPath, Root: f.lib.Path, RecordID: f.e01.ID, Label: "《最后生还者》S02E01"}, v.Kept[0])
	assert.Zero(t, v.ExtraLinks, "库里的那一集不算其他位置的链接")

	res, err := e.svc.PurgeTorrent(e.ctx, TorrentPurgeRequest{ScanID: scan.ID})
	require.NoError(t, err)
	assert.Zero(t, res.Failed, "%+v", res.Steps)
	assert.Equal(t, []string{"id-x9:true"}, e.dl.removed)
	assert.NoFileExists(t, f.copies)
	assert.FileExists(t, f.e01.TargetPath)
	var row models.MediaTransferHistory
	require.NoError(t, e.db.First(&row, f.e01.ID).Error)
	assert.Equal(t, models.MediaTransferDone, row.Status)
	require.NotNil(t, res.Links)
	assert.Empty(t, res.Links.Steps)
	assert.Zero(t, res.Links.FreedBytes)
	var left []string
	for _, l := range res.Links.Left {
		left = append(left, l.Remaining...)
	}
	assert.Equal(t, []string{f.e01.TargetPath}, left)
}

// App 的彻底删除：查找以后才用上这些文件的种子（预览里没有）要重新查找；有下载器读不到时整次不做；
// 移动整理的记录列出来、写明不删，它在库里的文件也不删；看结果时下载器读不到，种子按在、受保护显示。
func TestPurgeTorrentSafety(t *testing.T) {
	e := newEnv(t)
	f := e.purgeFixture()
	other := &fakeDL{}
	dls := fakeDLs{dl: e.dl, others: map[uint]*fakeDL{2: other}}
	e.svc.cfg.Downloaders = dls
	org := organize.New(organize.Config{DB: e.db, Now: e.Now, Downloaders: orgDLs{dls}})
	org.Start()
	t.Cleanup(org.Stop)
	e.svc.cfg.Deleter = org
	move := filepath.Join(f.lib.Path, "移动整理", "e01.mkv")
	require.NoError(t, os.MkdirAll(filepath.Dir(move), 0o755))
	require.NoError(t, os.Link(f.e01.SourcePath, move))
	moveID, err := transfer.FileID(move)
	require.NoError(t, err)
	moved := models.MediaTransferHistory{
		SourcePath: "/elsewhere/moved.mkv", TargetPath: move, TargetFileID: moveID, Mode: models.MediaModeMove, Status: models.MediaTransferDone,
		MediaType: models.MediaKindTV, TMDBID: 100088, Season: 2, Episode: 1, InfoHash: "h1", DownloaderID: 1, LibraryID: f.lib.ID,
	}
	require.NoError(t, e.db.Create(&moved).Error)
	scan, err := e.svc.StartTorrentPurgeScan(e.ctx, TorrentPurgeTarget{DownloaderID: 1, TaskID: "id-h1"})
	require.NoError(t, err)
	var v *TorrentPurgeScan
	require.Eventually(t, func() bool {
		v, err = e.svc.TorrentPurgeScan(e.ctx, scan.ID)
		return err != nil || v.Status == organize.LinkDone || v.Status == organize.LinkFailed
	}, 10*time.Second, 10*time.Millisecond)
	require.NoError(t, err)
	require.Equal(t, organize.LinkDone, v.Status, v.Error)
	require.Len(t, v.Records, 2)
	assert.True(t, v.Records[0].Deletable)
	assert.Equal(t, TorrentPurgeRecord{
		ID: moved.ID, TargetPath: move, LibraryID: f.lib.ID, Mode: models.MediaModeMove, Season: 2, Episode: 1,
		Note: "移动整理的文件是唯一的一份，不在这里删",
	}, v.Records[1])
	var kept []string
	for _, k := range v.Kept {
		kept = append(kept, k.Path)
	}
	assert.Contains(t, kept, move, "移动整理的库文件不当成其他位置的链接")

	// 查找以后又加了一个和 x9 同一个路径的辅种：要重新查找
	e.dl.mu.Lock()
	extra := e.dl.torrents[len(e.dl.torrents)-1]
	extra.ID, extra.InfoHash, extra.Name = "id-q1", "q1", "新辅种"
	e.dl.torrents = append(e.dl.torrents, extra)
	e.dl.mu.Unlock()
	e.dl.setFiles("id-q1", downloader.TorrentFile{Name: "e01.mkv", Size: f.e01Size, Progress: 1})
	_, err = e.svc.PurgeTorrent(e.ctx, TorrentPurgeRequest{ScanID: scan.ID})
	require.ErrorIs(t, err, organize.ErrStale)
	assert.Contains(t, err.Error(), "种子「新辅种」查找以后也用上了这些文件")
	assert.Empty(t, e.dl.removed)
	_, err = e.svc.TorrentPurgeScan(e.ctx, scan.ID)
	require.ErrorIs(t, err, ErrNotFound, "过时的查找丢掉了，重新查找是新的一次")

	e.dl.mu.Lock()
	e.dl.torrents = e.dl.torrents[:len(e.dl.torrents)-1]
	e.dl.mu.Unlock()
	again, err := e.svc.StartTorrentPurgeScan(e.ctx, TorrentPurgeTarget{DownloaderID: 1, TaskID: "id-h1"})
	require.NoError(t, err)
	assert.NotEqual(t, scan.ID, again.ID)
	scan = again
	require.Eventually(t, func() bool {
		v, err = e.svc.TorrentPurgeScan(e.ctx, scan.ID)
		return err != nil || v.Status == organize.LinkDone
	}, 10*time.Second, 10*time.Millisecond)
	require.NoError(t, err)

	// 另一台下载器读不到：判断不了它的种子在不在用这些文件，删的时候整次不做
	other.mu.Lock()
	other.listErr = errors.New("connection refused")
	other.mu.Unlock()
	_, err = e.svc.PurgeTorrent(e.ctx, TorrentPurgeRequest{ScanID: scan.ID})
	require.ErrorIs(t, err, ErrBlocked)
	assert.Contains(t, err.Error(), "读不到下载器「qb2」的种子")
	assert.Empty(t, e.dl.removed)

	// 看结果时另一台下载器读不到：写进 unreachable（删除按钮不能点）
	v, err = e.svc.TorrentPurgeScan(e.ctx, scan.ID)
	require.NoError(t, err)
	assert.Contains(t, v.Unreachable, "读不到下载器「qb2」的种子")
	other.mu.Lock()
	other.listErr = nil
	other.mu.Unlock()

	// 种子所在的下载器读不到：看结果时种子按在、受保护显示；删的时候整次不做（不当成查找以后变了）
	e.dl.mu.Lock()
	e.dl.listErr = errors.New("connection refused")
	e.dl.mu.Unlock()
	v, err = e.svc.TorrentPurgeScan(e.ctx, scan.ID)
	require.NoError(t, err)
	assert.True(t, v.Torrent.Present)
	assert.False(t, v.Torrent.Deletable)
	assert.Contains(t, v.Torrent.Why, "读不到下载器")
	assert.Contains(t, v.Unreachable, "读不到下载器「qb」的种子")
	_, err = e.svc.PurgeTorrent(e.ctx, TorrentPurgeRequest{ScanID: scan.ID})
	require.ErrorIs(t, err, ErrBlocked)
	_, err = e.svc.StartTorrentPurgeScan(e.ctx, TorrentPurgeTarget{DownloaderID: 1, TaskID: "id-h1"})
	require.ErrorIs(t, err, ErrBlocked)
	assert.Empty(t, e.dl.removed)
	assert.FileExists(t, move)
}
