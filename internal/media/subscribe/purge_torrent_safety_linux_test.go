//go:build linux

package subscribe

import (
	"encoding/json"
	"errors"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/sunerpy/pt-tools/internal/media/organize"
	"github.com/sunerpy/pt-tools/internal/media/transfer"
	"github.com/sunerpy/pt-tools/models"
	"github.com/sunerpy/pt-tools/thirdpart/downloader"
)

var appPurgeTarget = TorrentPurgeTarget{DownloaderID: 1, TaskID: "id-h1"}

func appPurgeFixture(t *testing.T) (*env, purgeFixture) {
	t.Helper()
	e := newEnv(t)
	f := e.purgeFixture()
	require.NoError(t, e.db.Create(&models.MediaSubscriptionTorrent{
		SubscriptionID: f.sub.ID, SiteName: "hdsky", TorrentID: "11", InfoHash: "h1", DownloaderID: 1, Status: models.MediaSubTorrentDone,
	}).Error)
	return e, f
}

func changePurgeTask(t *testing.T, e *env, hash string, edit func(*downloader.Torrent)) {
	t.Helper()
	e.dl.mu.Lock()
	defer e.dl.mu.Unlock()
	for i := range e.dl.torrents {
		if e.dl.torrents[i].InfoHash == hash {
			edit(&e.dl.torrents[i])
			return
		}
	}
	t.Fatalf("下载器没有种子 %s", hash)
}

func appPurgePreview(t *testing.T, e *env) *TorrentPurgeScan {
	t.Helper()
	scan, err := e.svc.StartTorrentPurgeScan(e.ctx, appPurgeTarget)
	require.NoError(t, err)
	e.waitItemScan(scan.ID)
	v, err := e.svc.TorrentPurgeScan(e.ctx, scan.ID)
	require.NoError(t, err)
	require.Empty(t, v.Unreachable)
	return v
}

func assertNoAppPurge(t *testing.T, e *env, f purgeFixture) {
	t.Helper()
	assert.Empty(t, e.dl.removed)
	assert.Equal(t, models.MediaSubActive, e.subRow(f.sub.ID).Status)
	for _, p := range []string{f.e01.TargetPath, f.e01.SourcePath, f.copies, f.backup} {
		assert.FileExists(t, p)
	}
}

// App 请求只传查找编号和明确确认的任务。旧页面没勾选的受保护种子不能
// 因为时间过去、标签取消、另一个客户端复用查找就转成连数据删。
func TestPurgeTorrentPreviewProtection(t *testing.T) {
	for _, hash := range []string{"h1", "x9"} {
		for _, mode := range []string{"noConfirmation", "secondClient", "confirmed"} {
			t.Run(hash+"/"+mode, func(t *testing.T) {
				e, f := appPurgeFixture(t)
				changePurgeTask(t, e, hash, func(task *downloader.Torrent) { task.Tags = "pt-tools-keep" })
				v := appPurgePreview(t, e)
				require.Len(t, v.LinkedTorrents, 1)
				require.Equal(t, hash != "h1", v.Torrent.Deletable)
				require.Equal(t, hash != "x9", v.LinkedTorrents[0].Deletable)
				changePurgeTask(t, e, hash, func(task *downloader.Torrent) { task.Tags = "" })
				if mode == "secondClient" {
					_, err := e.svc.StartTorrentPurgeScan(e.ctx, appPurgeTarget)
					require.NoError(t, err)
				}
				req := TorrentPurgeRequest{ScanID: v.ID}
				if mode == "confirmed" {
					req.ConfirmProtected = []TorrentKey{{1, hash}}
				}
				res, err := e.svc.PurgeTorrent(e.ctx, req)
				if mode == "confirmed" {
					require.NoError(t, err)
					assert.Zero(t, res.Failed)
					assert.Equal(t, []string{"id-h1:true", "id-x9:true"}, e.dl.removed)
					return
				}
				assert.ErrorIs(t, err, organize.ErrStale)
				assert.Nil(t, res)
				assertNoAppPurge(t, e, f)
				fresh := appPurgePreview(t, e)
				assert.NotEqual(t, v.ID, fresh.ID)
				assert.True(t, fresh.Torrent.Deletable)
				assert.True(t, fresh.LinkedTorrents[0].Deletable)
			})
		}
	}
}

// 复查列举的任务在查保护规则时又读不到，不能隐藏后仍允许点确认。
func TestPurgeTorrentPreviewInconsistentList(t *testing.T) {
	for _, tc := range []struct {
		name   string
		failAt int
	}{
		{"linked", 2}, {"main", 3},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e, f := appPurgeFixture(t)
			scan, err := e.svc.StartTorrentPurgeScan(e.ctx, appPurgeTarget)
			require.NoError(t, err)
			e.waitItemScan(scan.ID)
			e.dl.mu.Lock()
			bad := e.dl.lists + tc.failAt
			e.dl.listHook = func(n int) {
				e.dl.mu.Lock()
				defer e.dl.mu.Unlock()
				switch n {
				case bad - 1:
					e.dl.listErr = errors.New("temporary failure")
				case bad:
					e.dl.listHook, e.dl.listErr = nil, nil
				}
			}
			e.dl.mu.Unlock()
			v, err := e.svc.TorrentPurgeScan(e.ctx, scan.ID)
			require.NoError(t, err)
			assert.NotEmpty(t, v.Unreachable)
			_, err = e.svc.PurgeTorrent(e.ctx, TorrentPurgeRequest{ScanID: scan.ID})
			assert.Error(t, err)
			assertNoAppPurge(t, e, f)
		})
	}
}

// 同一个 hash 的辅种改用了另一个硬链接，或者下载器销毁后重建了任务。
func TestPurgeTorrentChangedTask(t *testing.T) {
	for _, mode := range []string{"path", "mainID", "linkedID", "partialThenLinked"} {
		t.Run(mode, func(t *testing.T) {
			e, f := appPurgeFixture(t)
			v := appPurgePreview(t, e)
			switch mode {
			case "path":
				changePurgeTask(t, e, "x9", func(task *downloader.Torrent) {
					task.ContentPath, task.SavePath = f.backup, filepath.Dir(f.backup)
				})
			case "mainID", "linkedID":
				hash := "x9"
				if mode == "mainID" {
					hash = "h1"
				}
				files, err := e.dl.GetTorrentFiles("id-" + hash)
				require.NoError(t, err)
				e.dl.setFiles("new", files...)
				changePurgeTask(t, e, hash, func(task *downloader.Torrent) { task.ID = "new" })
			case "partialThenLinked":
				e.dl.setFiles("id-x9", downloader.TorrentFile{Name: "e01.mkv", Size: f.e01Size}, downloader.TorrentFile{Name: "../h2/e.mkv", Size: f.e02Size})
				second, err := e.svc.TorrentPurgeScan(e.ctx, v.ID)
				require.NoError(t, err)
				require.Len(t, second.Partial, 1)
				e.dl.setFiles("id-x9", downloader.TorrentFile{Name: "e01.mkv", Size: f.e01Size})
			}
			_, err := e.svc.PurgeTorrent(e.ctx, TorrentPurgeRequest{ScanID: v.ID})
			assert.ErrorIs(t, err, organize.ErrStale)
			assertNoAppPurge(t, e, f)
		})
	}
}

// 开始查找的任务在返回第一份可确认的预览之前就已被重建，不能绑定到替代者。
func TestPurgeTorrentChangedDuringPreview(t *testing.T) {
	for _, hash := range []string{"h1", "x9"} {
		t.Run(hash, func(t *testing.T) {
			e, f := appPurgeFixture(t)
			scan, err := e.svc.StartTorrentPurgeScan(e.ctx, appPurgeTarget)
			require.NoError(t, err)
			e.waitItemScan(scan.ID)
			e.dl.mu.Lock()
			e.dl.listHook = func(_ int) {
				e.dl.mu.Lock()
				e.dl.listHook = nil
				e.dl.mu.Unlock()
				changePurgeTask(t, e, hash, func(task *downloader.Torrent) { task.DateAdded++ })
			}
			e.dl.mu.Unlock()
			v, err := e.svc.TorrentPurgeScan(e.ctx, scan.ID)
			require.NoError(t, err)
			assert.NotEmpty(t, v.Unreachable)
			assertNoAppPurge(t, e, f)
			fresh := appPurgePreview(t, e)
			assert.NotEqual(t, v.ID, fresh.ID)
		})
	}
}

func TestPurgeTorrentPreviewKeepsPinned(t *testing.T) {
	for _, unpin := range []bool{false, true} {
		e, f := appPurgeFixture(t)
		id, err := transfer.FileID(f.e01.SourcePath)
		require.NoError(t, err)
		other := models.MediaTransferHistory{
			SourcePath: "/test/other.mkv", TargetPath: f.e01.SourcePath, TargetFileID: id, Mode: models.MediaModeExisting, Status: models.MediaTransferDone,
			MediaType: models.MediaKindTV, TMDBID: 7, Season: 1, Episode: 1, Title: "另一部", LibraryID: f.lib.ID,
		}
		require.NoError(t, e.db.Create(&other).Error)
		v := appPurgePreview(t, e)
		require.NotEmpty(t, v.KeepData)
		assert.True(t, v.LibraryPaths[f.e01.TargetPath])
		assert.Empty(t, v.UsesLibraryPath, "不同目录的硬链接独立判断")
		raw, err := json.Marshal(v)
		require.NoError(t, err)
		assert.NotContains(t, string(raw), "LibraryPath")
		if unpin {
			require.NoError(t, e.db.Delete(&other).Error)
		}
		res, err := e.svc.PurgeTorrent(e.ctx, TorrentPurgeRequest{ScanID: v.ID})
		if unpin {
			assert.ErrorIs(t, err, organize.ErrStale, "预览明示只删任务，不能扩大为连数据删")
			assertNoAppPurge(t, e, f)
		} else {
			require.NoError(t, err)
			assert.Zero(t, res.Failed)
			assert.Contains(t, e.dl.removed, "id-h1:false")
			assert.FileExists(t, f.e01.SourcePath)
		}
	}
}
