//go:build linux

package subscribe

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/sunerpy/pt-tools/internal/media/organize"
	"github.com/sunerpy/pt-tools/models"
	"github.com/sunerpy/pt-tools/thirdpart/downloader"
)

// 两台下载器的同一路径才合并保留决定。x9 用的是另一个硬链接，不跟着保留。
func TestPurgePreviewShowsSharedDataAndRechecks(t *testing.T) {
	e := newEnv(t)
	f := e.purgeFixture()
	other := &fakeDL{}
	other.setTorrents(downloader.Torrent{ID: "other", InfoHash: "Y1", Name: "跨下载器辅种", SavePath: f.dl, ContentPath: filepath.Join(f.dl, "h1"), Progress: 1, IsCompleted: true, State: downloader.TorrentSeeding, DateAdded: time.Now().Add(-30 * 24 * time.Hour).Unix(), Tags: "pt-tools-keep"})
	other.setFiles("other", downloader.TorrentFile{Name: "h1/e.mkv", Size: f.e01Size, Progress: 1})
	dls := fakeDLs{dl: e.dl, others: map[uint]*fakeDL{2: other}}
	e.svc.cfg.Downloaders = dls
	org := organize.New(organize.Config{DB: e.db, Now: e.Now, Downloaders: orgDLs{dls}})
	org.Start()
	t.Cleanup(org.Stop)
	e.svc.cfg.Deleter = org
	sel := season2()
	start, err := e.svc.StartItemLinkScan(e.ctx, ItemLinkScanRequest{DeleteSelector: sel})
	require.NoError(t, err)
	v := e.waitItemScan(start.ID)
	require.Len(t, v.LinkedTorrents, 2)
	var reply struct {
		Shared   [][]TorrentKey          `json:"shared_data"`
		Retained []organize.RetainedPath `json:"retained_paths"`
	}
	raw, err := json.Marshal(v)
	require.NoError(t, err)
	require.NoError(t, json.Unmarshal(raw, &reply))
	assert.Equal(t, [][]TorrentKey{{{1, "h1"}, {2, "y1"}}}, reply.Shared)
	assert.Empty(t, reply.Retained)
	// 同一个扫描重新取结果时也要反映其后停用的目录。
	require.NoError(t, e.db.Create(&models.MediaPathMap{DownloaderID: 9, DownloaderPrefix: "/x", LocalPrefix: filepath.Dir(f.backup)}).Error)
	v, err = e.svc.LinkScan(e.ctx, v.ID)
	require.NoError(t, err)
	raw, err = json.Marshal(v)
	require.NoError(t, err)
	require.NoError(t, json.Unmarshal(raw, &reply))
	require.Len(t, reply.Retained, 1)
	assert.Equal(t, f.backup, reply.Retained[0].Path)
	res, err := e.svc.DeleteItem(e.ctx, DeleteRequest{
		DeleteSelector: sel, HistoryIDs: []uint{f.e01.ID, f.e02.ID}, Torrents: purgeTorrents("h1", "h2", "x9"),
		Purge: true, LinkScanID: v.ID, Subscription: DeleteSubKeep,
	})
	require.NoError(t, err)
	assert.Zero(t, res.Failed)
	assert.FileExists(t, f.e01.SourcePath)
	assert.FileExists(t, f.backup)
	assert.NoFileExists(t, f.copies)
}

// 同一路径横跨不同下载器。B 的一个文件要留，因此 B 的所有数据都要留，A 也不能删它们共用的文件。
func TestPurgePreviewPropagatesSharedData(t *testing.T) {
	e := newEnv(t)
	f := e.purgeFixture()
	other := &fakeDL{}
	other.setTorrents(downloader.Torrent{ID: "other", InfoHash: "b", Name: "同路径", Progress: 1, IsCompleted: true, State: downloader.TorrentSeeding, DateAdded: time.Now().Add(-30 * 24 * time.Hour).Unix()})
	e.svc.cfg.Downloaders = fakeDLs{dl: e.dl, others: map[uint]*fakeDL{2: other}}
	chk := &organize.PurgeCheck{Uses: map[string][]string{"1|h1": {f.e01.SourcePath}, "2|b": {f.e01.SourcePath, f.e02.SourcePath}, "1|h2": {f.e02.SourcePath}}}
	refs := []*torrentRef{{downloaderID: 1, hash: "h1"}, {downloaderID: 2, hash: "b"}, {downloaderID: 1, hash: "h2"}}
	reqs := append(purgeTorrents("h1"), DeleteTorrentReq{TorrentKey: TorrentKey{2, "b"}, DeleteData: true})
	keep := e.svc.keepDataOf(e.ctx, chk, refs, reqs, nil)
	assert.NotEmpty(t, keep[TorrentKey{2, "b"}])
	assert.NotEmpty(t, keep[TorrentKey{1, "h1"}])
	reqs = append(reqs, purgeTorrents("h2")...)
	assert.Empty(t, e.svc.keepDataOf(e.ctx, chk, refs, reqs, nil))
	reqs[2].DeleteData = false
	keep = e.svc.keepDataOf(e.ctx, chk, refs, reqs, nil)
	assert.NotEmpty(t, keep[TorrentKey{1, "h1"}])
}

// 复用查找时，同一个辅种改到看不到的下载路径，不能再在界面按能删列出来。
func TestPurgePreviewRefreshesUnmappedUse(t *testing.T) {
	e := newEnv(t)
	f := e.purgeFixture()
	sel := season2()
	start, err := e.svc.StartItemLinkScan(e.ctx, ItemLinkScanRequest{DeleteSelector: sel})
	require.NoError(t, err)
	v := e.waitItemScan(start.ID)
	require.Len(t, v.LinkedTorrents, 1)
	e.dl.mu.Lock()
	for i, torrent := range e.dl.torrents {
		if torrent.InfoHash == "x9" {
			e.dl.torrents[i].SavePath = filepath.Join(f.dl, "not-mounted")
			e.dl.torrents[i].ContentPath = ""
			e.dl.torrents[i].Name = "改名"
		}
	}
	e.dl.mu.Unlock()
	v, err = e.svc.LinkScan(e.ctx, v.ID)
	require.NoError(t, err)
	require.Len(t, v.Unknown, 1)
	assert.Empty(t, v.LinkedTorrents)
	assert.Contains(t, v.Unknown[0].Paths, f.copies)
	e.dl.setFiles("id-x9")
	v, err = e.svc.LinkScan(e.ctx, v.ID)
	require.NoError(t, err)
	assert.NotEmpty(t, v.Unreachable)
	_, err = e.svc.DeleteItem(e.ctx, DeleteRequest{
		DeleteSelector: sel, HistoryIDs: []uint{f.e01.ID, f.e02.ID}, Torrents: purgeTorrents("h1", "h2"),
		Purge: true, LinkScanID: v.ID, Subscription: DeleteSubPause,
	})
	require.ErrorIs(t, err, ErrBlocked)
	assert.Empty(t, e.dl.removed)
	assert.FileExists(t, f.copies)
	assert.FileExists(t, f.e01.TargetPath)
	assert.Equal(t, models.MediaSubActive, e.subRow(f.sub.ID).Status)

	// 普通预览、只删任务、只删订阅不依赖硬链接扫描。
	_, err = e.svc.PreviewDelete(e.ctx, sel)
	require.NoError(t, err)
	res, err := e.svc.DeleteItem(e.ctx, DeleteRequest{
		DeleteSelector: sel, Torrents: []DeleteTorrentReq{{TorrentKey: TorrentKey{1, "h1"}}}, Subscription: DeleteSubKeep,
	})
	require.NoError(t, err)
	assert.Zero(t, res.Failed)
	assert.Equal(t, []string{"id-h1:false"}, e.dl.removed)
	res, err = e.svc.DeleteItem(e.ctx, DeleteRequest{DeleteSelector: sel, Subscription: DeleteSubDelete, ExpectedSubscriptionIDs: []uint{f.sub.ID}})
	require.NoError(t, err)
	assert.Zero(t, res.Failed)
	assert.FileExists(t, f.e01.SourcePath)
	assert.FileExists(t, f.e01.TargetPath)
}

// 另一个任务直接使用库文件，与库里是下载源的另一条硬链接不同。
func TestPurgeRetainedLibraryData(t *testing.T) {
	for _, mode := range []string{"未勾", "未确认", "只删种子", "部分使用", "未映射", "停用目录", "App 受保护", "已确认", "不同路径"} {
		t.Run(mode, func(t *testing.T) {
			e := newEnv(t)
			f := e.purgeFixture()
			p := f.e01.TargetPath
			if mode == "不同路径" {
				p = f.e01.SourcePath
			}
			seed := downloader.Torrent{ID: "id-use", InfoHash: "use", Name: filepath.Base(p), Progress: 1, IsCompleted: true, State: downloader.TorrentSeeding, SeedingTime: 100 * 3600, DateAdded: 1, SavePath: filepath.Dir(p), ContentPath: p, Tags: "pt-tools-keep"}
			files := []downloader.TorrentFile{{Name: filepath.Base(p), Size: f.e01Size, Progress: 1}}
			switch mode {
			case "部分使用":
				seed.ContentPath = seed.SavePath
				outside := filepath.Join(seed.SavePath, "unrelated")
				require.NoError(t, os.WriteFile(outside, []byte("another"), 0o600))
				files = append(files, downloader.TorrentFile{Name: "unrelated", Size: 7})
			case "未映射":
				seed.Name, seed.ContentPath, seed.SavePath = "改名", "", filepath.Join(f.dl, "not-mounted")
			case "停用目录":
				require.NoError(t, e.db.Create(&models.MediaPathMap{DownloaderID: 9, DownloaderPrefix: "/x", LocalPrefix: filepath.Dir(p)}).Error)
			case "未勾", "只删种子":
				seed.Tags = ""
			}
			if mode != "停用目录" {
				e.dl.mu.Lock()
				e.dl.torrents = append(e.dl.torrents, seed)
				e.dl.mu.Unlock()
				e.dl.setFiles(seed.ID, files...)
			}
			if mode == "App 受保护" {
				scan, err := e.svc.StartTorrentPurgeScan(e.ctx, TorrentPurgeTarget{DownloaderID: 1, TaskID: "id-h1"})
				require.NoError(t, err)
				e.waitItemScan(scan.ID)
				_, err = e.svc.PurgeTorrent(e.ctx, TorrentPurgeRequest{ScanID: scan.ID})
				assert.ErrorIs(t, err, ErrBlocked)
				assert.FileExists(t, f.e01.TargetPath)
				assert.Empty(t, e.dl.removed)
				return
			}
			sel := season2()
			scan, err := e.svc.StartItemLinkScan(e.ctx, ItemLinkScanRequest{DeleteSelector: sel})
			require.NoError(t, err)
			v := e.waitItemScan(scan.ID)
			require.Empty(t, v.Unreachable)
			req := DeleteRequest{DeleteSelector: sel, HistoryIDs: []uint{f.e01.ID, f.e02.ID}, Subscription: DeleteSubPause, Purge: true, LinkScanID: v.ID}
			if mode == "已确认" || mode == "只删种子" || mode == "未确认" {
				req.Torrents = purgeTorrents("use")
				req.Torrents[0].DeleteData = mode != "只删种子"
				if mode == "已确认" {
					req.ConfirmProtected = []TorrentKey{{1, "use"}}
				}
			}
			res, err := e.svc.DeleteItem(e.ctx, req)
			if mode == "已确认" || mode == "不同路径" {
				require.NoError(t, err)
				assert.Zero(t, res.Failed)
				assert.NoFileExists(t, f.e01.TargetPath)
				assert.FileExists(t, f.e01.SourcePath)
				return
			}
			assert.ErrorIs(t, err, ErrBlocked)
			assert.Empty(t, e.dl.removed)
			assert.Equal(t, models.MediaSubActive, e.subRow(f.sub.ID).Status)
			assert.FileExists(t, f.e01.TargetPath)
			assert.FileExists(t, f.e02.TargetPath)
		})
	}
}

// 查找时承诺保留的链接不会因为任务消失、下载器重新启用就变成可删。
func TestPurgePreservesEarlierHeldPaths(t *testing.T) {
	for _, mode := range []string{"未勾的辅种已移除", "扫描时停用", "复查时停用", "后加辅种又移除"} {
		t.Run(mode, func(t *testing.T) {
			e := newEnv(t)
			f := e.purgeFixture()
			sel := season2()
			zone := models.MediaPathMap{DownloaderID: 9, DownloaderPrefix: "/x", LocalPrefix: filepath.Dir(f.backup)}
			if mode == "扫描时停用" {
				require.NoError(t, e.db.Create(&zone).Error)
			}
			start, err := e.svc.StartItemLinkScan(e.ctx, ItemLinkScanRequest{DeleteSelector: sel})
			require.NoError(t, err)
			v := e.waitItemScan(start.ID)
			if mode == "复查时停用" {
				require.NoError(t, e.db.Create(&zone).Error)
				_, err = e.svc.LinkScan(e.ctx, v.ID)
				require.NoError(t, err)
			}
			switch mode {
			case "未勾的辅种已移除":
				require.NoError(t, e.dl.RemoveTorrent("id-x9", false))
			case "后加辅种又移除":
				e.dl.mu.Lock()
				e.dl.torrents = append(e.dl.torrents, downloader.Torrent{ID: "new", InfoHash: "new", Name: "e01.mkv", SavePath: filepath.Dir(f.backup), ContentPath: f.backup})
				e.dl.mu.Unlock()
				e.dl.setFiles("new", downloader.TorrentFile{Name: "e01.mkv", Size: f.e01Size})
				v, err = e.svc.LinkScan(e.ctx, v.ID)
				require.NoError(t, err)
				require.Len(t, v.Unknown, 1)
				require.NoError(t, e.dl.RemoveTorrent("new", false))
			default:
				require.NoError(t, e.db.Delete(&zone).Error)
			}
			res, err := e.svc.DeleteItem(e.ctx, DeleteRequest{DeleteSelector: sel, HistoryIDs: []uint{f.e01.ID, f.e02.ID}, Purge: true, LinkScanID: v.ID, Subscription: DeleteSubKeep})
			require.NoError(t, err)
			assert.FileExists(t, f.copies)
			assert.True(t, linkStep(t, res, f.copies).Skipped)
			if mode == "未勾的辅种已移除" {
				assert.NoFileExists(t, f.backup)
			} else {
				assert.FileExists(t, f.backup)
				assert.True(t, linkStep(t, res, f.backup).Skipped)
			}
		})
	}
}
