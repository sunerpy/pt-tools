//go:build linux

package subscribe

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/sunerpy/pt-tools/internal/media/organize"
	"github.com/sunerpy/pt-tools/internal/media/transfer"
	"github.com/sunerpy/pt-tools/models"
	"github.com/sunerpy/pt-tools/thirdpart/downloader"
)

// 旧页面也要保护没有勾删的那一方。单独删库文件或者种子时，另一边可能指向同一个目录项。
func TestDeleteItemUnselectedLocation(t *testing.T) {
	for _, mode := range []string{"改名", "嵌套映射", "旧页面确认前移动", "未勾选种子"} {
		t.Run(mode, func(t *testing.T) {
			e := newEnv(t)
			f := e.purgeFixture()
			sel := season2(1)
			a := e.dl.torrents[0]
			a.Name = "更名"
			a.SavePath = filepath.Dir(f.e01.TargetPath)
			a.ContentPath = ""
			rel := filepath.Base(f.e01.TargetPath)
			if mode == "嵌套映射" {
				a.SavePath = "/remote"
				rel = "series/" + rel
				require.NoError(t, e.db.Create(&models.MediaPathMap{DownloaderID: 1, DownloaderPrefix: "/remote/series", LocalPrefix: filepath.Dir(f.e01.TargetPath)}).Error)
			}
			if mode == "旧页面确认前移动" {
				a.ContentPath = f.e01.TargetPath
				a.DateAdded++
				a.ID = "replacement"
			} else {
				e.dl.setTorrents(a)
				e.dl.setFiles(a.ID, downloader.TorrentFile{Name: rel, Size: f.e01Size, Progress: 1})
			}
			prev, err := e.svc.PreviewDelete(e.ctx, sel)
			require.NoError(t, err)
			require.Len(t, prev.Files, 1)
			require.Len(t, prev.Torrents, 1)
			if mode == "旧页面确认前移动" {
				e.dl.setTorrents(a)
				e.dl.setFiles(a.ID, downloader.TorrentFile{Name: rel, Size: f.e01Size, Progress: 1})
			} else {
				assert.Equal(t, []uint{f.e01.ID}, prev.Torrents[0].LibraryFileIDs)
			}
			e.dl.onRemove = func(_ string, removeData bool) {
				if removeData {
					require.NoError(t, os.Remove(f.e01.TargetPath))
				}
			}
			req := DeleteRequest{DeleteSelector: sel, ExpectedSubscriptionIDs: []uint{f.sub.ID}, Subscription: DeleteSubPause, RequireSubscriptionIDs: true}
			if mode == "未勾选种子" {
				req.HistoryIDs = []uint{f.e01.ID}
				req.ExpectedRemovalKeys = prev.Files[0].RemovalKeys
			} else {
				req.Torrents = purgeTorrents("h1")
			}
			_, err = e.svc.DeleteItem(e.ctx, req)
			assert.ErrorIs(t, err, ErrBlocked)
			assert.FileExists(t, f.e01.TargetPath)
			assert.Empty(t, e.dl.removed)
			assert.Equal(t, models.MediaSubActive, e.subRow(f.sub.ID).Status)
		})
	}
}

// Web 用预览的任务摘要确认。普通删除和彻底删除都不能把同哈希旧确认套用到新任务上。
func TestDeleteItemLocationChanged(t *testing.T) {
	for _, mode := range []string{"预览后重建", "预览后移动", "锁内变更", "辅种重建", "正常删除"} {
		t.Run(mode, func(t *testing.T) {
			e := newEnv(t)
			f := e.purgeFixture()
			sel := season2(1)
			prev, err := e.svc.PreviewDelete(e.ctx, sel)
			require.NoError(t, err)
			req := DeleteRequest{DeleteSelector: sel, ExpectedSubscriptionIDs: []uint{f.sub.ID}, Subscription: DeleteSubPause, RequireSubscriptionIDs: true}
			var task any = torrentsOf(prev)[TorrentKey{1, "h1"}]
			hash := "h1"
			if mode == "辅种重建" {
				scan, serr := e.svc.StartItemLinkScan(e.ctx, ItemLinkScanRequest{DeleteSelector: sel})
				require.NoError(t, serr)
				v := e.waitItemScan(scan.ID)
				require.Len(t, v.LinkedTorrents, 1)
				task = v.LinkedTorrents[0]
				hash = "x9"
				req.HistoryIDs = []uint{f.e01.ID}
				req.Purge, req.LinkScanID = true, v.ID
			}
			b, err := json.Marshal(task)
			require.NoError(t, err)
			var snapshot struct {
				Key string `json:"location_key"`
			}
			require.NoError(t, json.Unmarshal(b, &snapshot))
			assert.NotEmpty(t, snapshot.Key)
			assert.NotContains(t, snapshot.Key, f.dl)
			require.NoError(t, json.Unmarshal([]byte(`[{"downloader_id":1,"hash":"`+hash+`","delete_data":true,"location_key":"`+snapshot.Key+`"}]`), &req.Torrents))
			replace := func() {
				changePurgeTask(t, e, hash, func(a *downloader.Torrent) {
					if mode == "预览后移动" {
						a.ContentPath = f.backup
						a.SavePath = filepath.Dir(f.backup)
					} else {
						a.DateAdded++
					}
				})
			}
			switch mode {
			case "锁内变更":
				// 预检查已经读到原任务，进删除锁时读到的是新任务。
				e.dl.listHook = func(int) {
					e.dl.mu.Lock()
					e.dl.listHook = nil
					e.dl.mu.Unlock()
					replace()
				}
			case "正常删除":
			default:
				replace()
			}
			res, err := e.svc.DeleteItem(e.ctx, req)
			switch mode {
			case "正常删除":
				require.NoError(t, err)
				assert.Equal(t, []string{"id-h1:true"}, e.dl.removed)
			case "锁内变更":
				require.NoError(t, err)
				assert.Positive(t, res.Failed)
				assert.Contains(t, torrentStep(t, res, 1, "h1").Message, "任务已变化")
				assert.Empty(t, e.dl.removed)
			default:
				assert.ErrorIs(t, err, organize.ErrStale)
				assert.Empty(t, e.dl.removed)
				assert.Equal(t, models.MediaSubActive, e.subRow(f.sub.ID).Status)
			}
			assert.FileExists(t, f.e01.TargetPath)
		})
	}
}

func TestPurgeTorrentRelatedRemoval(t *testing.T) {
	for _, mode := range []string{"主文件丢失", "主文件替换", "受保护的字幕", "新增字幕", "执行时新增字幕"} {
		t.Run(mode, func(t *testing.T) {
			e, f := appPurgeFixture(t)
			require.NoError(t, os.Remove(f.e01.TargetPath))
			if mode == "主文件替换" {
				require.NoError(t, os.WriteFile(f.e01.TargetPath, []byte("new"), 0o600))
			}
			p := f.e01.TargetPath + ".zh.ass"
			addSubtitle := func() {
				require.NoError(t, os.WriteFile(p, []byte("sub"), 0o600))
				id, err := transfer.FileID(p)
				require.NoError(t, err)
				raw, err := json.Marshal([]map[string]string{{"target": p, "file_id": id}})
				require.NoError(t, err)
				require.NoError(t, e.db.Model(&f.e01).Update("extras", string(raw)).Error)
			}
			if mode != "新增字幕" && mode != "执行时新增字幕" {
				addSubtitle()
			}
			if mode == "受保护的字幕" {
				dl := e.dl.torrents[0]
				dl.ID = "id-use"
				dl.InfoHash = "use"
				dl.Name = filepath.Base(p)
				dl.SavePath = filepath.Dir(p)
				dl.ContentPath = p
				dl.Tags = "pt-tools-keep"
				e.dl.setTorrents(append(e.dl.torrents, dl)...)
				e.dl.setFiles(dl.ID, downloader.TorrentFile{Name: dl.Name, Size: 3, Progress: 1})
			}
			v := appPurgePreview(t, e)
			switch mode {
			case "新增字幕":
				addSubtitle()
			case "执行时新增字幕":
				remove := e.dl.onRemove
				e.dl.onRemove = func(id string, data bool) {
					if id == "id-h1" {
						addSubtitle()
					}
					remove(id, data)
				}
			default:
				assert.NotNil(t, targetWith(&v.ItemLinkScan, p))
				require.Len(t, v.Records, 1)
				assert.Equal(t, []organize.RelatedFile{{Path: p, Kind: "subtitle", State: organize.FileOurs}}, v.Records[0].RelatedFiles)
			}
			res, err := e.svc.PurgeTorrent(e.ctx, TorrentPurgeRequest{ScanID: v.ID})
			switch mode {
			case "新增字幕", "受保护的字幕":
				if mode == "新增字幕" {
					assert.ErrorIs(t, err, organize.ErrStale)
				} else {
					assert.ErrorIs(t, err, ErrBlocked)
				}
				assert.FileExists(t, p)
				assert.Empty(t, e.dl.removed)
				assert.Equal(t, models.MediaSubActive, e.subRow(f.sub.ID).Status)
			case "执行时新增字幕":
				require.NoError(t, err)
				assert.Positive(t, res.Failed)
				assert.FileExists(t, p)
				var h models.MediaTransferHistory
				assert.NoError(t, e.db.First(&h, f.e01.ID).Error)
			default:
				require.NoError(t, err)
				assert.Zero(t, res.Failed)
				assert.NoFileExists(t, p)
				if mode == "主文件替换" {
					assert.FileExists(t, f.e01.TargetPath)
				}
			}
		})
	}
}

// 用户取消勾选库内种子后，下载器暂时断开。旧版没有传位置键，更不能假定库内位置可以删除。
func TestDeleteItemUnselectedTaskOffline(t *testing.T) {
	e := newEnv(t)
	f := e.purgeFixture()
	changePurgeTask(t, e, "h1", func(a *downloader.Torrent) {
		a.SavePath = filepath.Dir(f.e01.TargetPath)
		a.ContentPath = f.e01.TargetPath
	})
	sel := season2(1)
	view, err := e.svc.PreviewDelete(e.ctx, sel)
	require.NoError(t, err)
	require.Len(t, view.Torrents, 1)
	require.Equal(t, []uint{f.e01.ID}, view.Torrents[0].LibraryFileIDs)
	e.dl.listErr = os.ErrClosed
	_, err = e.svc.DeleteItem(e.ctx, DeleteRequest{DeleteSelector: sel, HistoryIDs: []uint{f.e01.ID}, ExpectedSubscriptionIDs: []uint{f.sub.ID}, Subscription: DeleteSubPause})
	assert.ErrorIs(t, err, ErrBlocked)
	assert.FileExists(t, f.e01.TargetPath)
	assert.Equal(t, models.MediaSubActive, e.subRow(f.sub.ID).Status)
}
