//go:build linux

package web

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/sunerpy/pt-tools/global"
	"github.com/sunerpy/pt-tools/internal/media/organize"
	"github.com/sunerpy/pt-tools/internal/media/subscribe"
	"github.com/sunerpy/pt-tools/internal/media/transfer"
	"github.com/sunerpy/pt-tools/models"
	"github.com/sunerpy/pt-tools/thirdpart/downloader"
)

// purgeDLs 是只有一台假下载器的下载器们（订阅与整理入库都用它）。
type purgeDLs struct{ dl *fakeDownloader }

func (p purgeDLs) Get(context.Context, uint) (downloader.Downloader, models.DownloaderSetting, error) {
	return p.dl, models.DownloaderSetting{ID: 1, Name: "qb"}, nil
}

func (p purgeDLs) ByName(ctx context.Context, _ string) (downloader.Downloader, models.DownloaderSetting, error) {
	return p.Get(ctx, 1)
}

func (p purgeDLs) List(context.Context) ([]models.DownloaderSetting, error) {
	return []models.DownloaderSetting{{ID: 1, Name: "qb"}}, nil
}

// App 的彻底删除：开始查找、看结果（只给文件名与根目录的名字，合契约、没有敏感字段）、按结果删；种子不在、参数不对、范围变了分别回 404、400、409。
func TestAppTorrentPurge(t *testing.T) {
	root := t.TempDir()
	dlDir, libDir := filepath.Join(root, "dl"), filepath.Join(root, "tv")
	data := filepath.Join(dlDir, "Show.S01E01", "Show.S01E01.mkv")
	lib := filepath.Join(libDir, "Show", "Season 1", "S01E01.mkv")
	extra := filepath.Join(dlDir, "backup", "S01E01.mkv")
	require.NoError(t, os.MkdirAll(filepath.Dir(data), 0o755))
	require.NoError(t, os.WriteFile(data, make([]byte, 2048), 0o644))
	for _, p := range []string{lib, extra} {
		require.NoError(t, os.MkdirAll(filepath.Dir(p), 0o755))
		require.NoError(t, os.Link(data, p))
	}
	fake := &fakeDownloader{
		name: "qb",
		torrents: []downloader.Torrent{{
			ID: "abc", InfoHash: "abc", Name: "Show.S01E01", SavePath: dlDir, ContentPath: filepath.Dir(data), Progress: 1, IsCompleted: true,
			State: downloader.TorrentSeeding, SeedingTime: 100 * 3600, DateAdded: time.Now().Add(-30 * 24 * time.Hour).Unix(),
		}},
		files: []downloader.TorrentFile{{Name: "Show.S01E01/Show.S01E01.mkv", Size: 2048, Progress: 1}},
	}
	fake.onRemove = func(id string, removeData bool) {
		fake.torrents = nil
		if removeData {
			require.NoError(t, os.RemoveAll(filepath.Dir(data)))
		}
	}
	dls := purgeDLs{fake}
	var org *organize.Service
	srv, _ := newSubscribeEnv(t, func(c *subscribe.Config) {
		org = organize.New(organize.Config{DB: c.DB, Downloaders: dls})
		c.Deleter, c.Downloaders = org, dls
		c.Guard = func(context.Context) (subscribe.Guard, error) { return noGuard{}, nil }
	})
	db := global.GlobalDB.DB
	require.NoError(t, db.AutoMigrate(&models.TorrentInfoArchive{}, &models.MediaPathMap{}, &models.MediaWatchDir{}, &models.MediaOrganizeSetting{},
		&models.MediaReplaceJournal{}, &models.DownloaderDirectory{}))
	srv.SetOrganizeService(org)
	library := models.MediaLibrary{Name: "剧集", Kind: models.MediaKindTV, Path: libDir, Enabled: true}
	require.NoError(t, db.Create(&library).Error)
	id, err := transfer.FileID(lib)
	require.NoError(t, err)
	rec := models.MediaTransferHistory{
		SourcePath: data, TargetPath: lib, TargetFileID: id, Mode: models.MediaModeHardlink, MediaType: models.MediaKindTV, TMDBID: 1001,
		Season: 1, Episode: 1, Status: models.MediaTransferDone, InfoHash: "abc", DownloaderID: 1, LibraryID: library.ID, Size: 2048,
	}
	require.NoError(t, db.Create(&rec).Error)

	start := func(body string) (*AppPurgeScan, int) {
		w := appAsWith(t, srv.appPurgeScanStart, http.MethodPost, "/api/app/v1/torrents/purge/scan", body, "app:write")
		if w.Code != http.StatusOK {
			return nil, w.Code
		}
		var v AppPurgeScan
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &v))
		return &v, w.Code
	}
	_, code := start(`{"downloader_id":1,"task_id":"abc"}`)
	assert.Equal(t, http.StatusServiceUnavailable, code, "整理入库没在运行")
	org.Start()
	t.Cleanup(org.Stop)
	fake.listErr = errors.New("connection refused")
	_, code = start(`{"downloader_id":1,"task_id":"abc"}`)
	assert.Equal(t, http.StatusServiceUnavailable, code, "读不到下载器：这次做不了")
	fake.listErr = nil
	_, code = start(`{"downloader_id":1,"task_id":"nope"}`)
	assert.Equal(t, http.StatusNotFound, code)
	for _, bad := range []string{`{"downloader_id":0,"task_id":"abc"}`, `{"downloader_id":1}`, `{"downloader_id":1,"task_id":"abc","x":1}`} {
		_, code = start(bad)
		assert.Equal(t, http.StatusBadRequest, code, bad)
	}
	scan, code := start(`{"downloader_id":1,"task_id":"abc"}`)
	require.Equal(t, http.StatusOK, code)
	var raw []byte
	require.Eventually(t, func() bool {
		w := appWithID(t, srv.appPurgeScanGet, http.MethodGet, "/api/app/v1/torrents/purge/scans/"+scan.ID, scan.ID, "")
		if w.Code != http.StatusOK {
			return true
		}
		raw = w.Body.Bytes()
		return json.Unmarshal(raw, scan) != nil || scan.Status == "done" || scan.Status == "failed"
	}, 10*time.Second, 20*time.Millisecond)
	require.Equal(t, "done", scan.Status, string(raw))
	assertNoSecrets(t, raw)
	assert.NotContains(t, string(raw), root, "不给完整路径")
	assert.Equal(t, AppPurgeTorrent{DownloaderID: 1, Downloader: "qb", Hash: "abc", Name: "Show.S01E01", Present: true, Deletable: true, Files: []string{}}, scan.Torrent)
	assert.Equal(t, []AppPurgeFile{{ID: rec.ID, Name: "S01E01.mkv", Library: "剧集", Mode: models.MediaModeHardlink, Size: 2048, Season: 1, Episode: 1, Deletable: true}}, scan.Files)
	assert.Equal(t, []AppPurgeExtra{{Name: "S01E01.mkv", Root: "dl", Size: 2048, UsedBy: []AppPurgeKey{}}}, scan.Extras)
	assert.Contains(t, string(raw), `"used_by":[]`)
	assert.Zero(t, scan.Unseen)
	assert.Empty(t, scan.Related)
	assert.Contains(t, string(raw), `"kept":[]`)

	w := appWithID(t, srv.appPurgeScanGet, http.MethodGet, "/api/app/v1/torrents/purge/scans/nope", "nope", "")
	assert.Equal(t, http.StatusNotFound, w.Code)
	long := strings.Repeat("a", 65)
	w = appWithID(t, srv.appPurgeScanGet, http.MethodGet, "/api/app/v1/torrents/purge/scans/"+long, long, "")
	assert.Equal(t, http.StatusBadRequest, w.Code)
	purge := func(body string) *httptest.ResponseRecorder {
		return appAsWith(t, srv.appPurge, http.MethodPost, "/api/app/v1/torrents/purge", body, "app:write")
	}
	assert.Equal(t, http.StatusBadRequest, purge(`{"scan_id":"`+scan.ID+`","subscription":"delete"}`).Code)
	assert.Equal(t, http.StatusBadRequest, purge(`{}`).Code)
	assert.Equal(t, http.StatusBadRequest, purge(`{"scan_id":"`+scan.ID+`","x":1}`).Code)
	many := make([]AppPurgeKey, 101)
	body, err := json.Marshal(AppPurgeRequest{ScanID: scan.ID, ConfirmProtected: many})
	require.NoError(t, err)
	assert.Equal(t, http.StatusBadRequest, purge(string(body)).Code, "confirm_protected 最多 100 个")

	// 查找以后种子又整理出一个文件：409，要重新查找
	sub := lib + ".ass"
	require.NoError(t, os.WriteFile(sub, []byte("x"), 0o644))
	subID, err := transfer.FileID(sub)
	require.NoError(t, err)
	more := models.MediaTransferHistory{
		SourcePath: data + ".ass", TargetPath: sub, TargetFileID: subID, Mode: models.MediaModeCopy, MediaType: models.MediaKindTV, TMDBID: 1001,
		Status: models.MediaTransferDone, InfoHash: "abc", DownloaderID: 1, LibraryID: library.ID,
	}
	require.NoError(t, db.Create(&more).Error)
	w = purge(`{"scan_id":"` + scan.ID + `"}`)
	assert.Equal(t, http.StatusConflict, w.Code, w.Body.String())
	require.NoError(t, db.Delete(&more).Error)
	require.NoError(t, os.Remove(sub))
	assert.FileExists(t, data)

	w = purge(`{"scan_id":"` + scan.ID + `","subscription":"keep","confirm_protected":[{"downloader_id":1,"hash":"other"}]}`)
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	assertNoSecrets(t, w.Body.Bytes())
	assert.NotContains(t, w.Body.String(), root, "不给完整路径")
	var res AppPurgeResult
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &res))
	assert.Zero(t, res.Failed, w.Body.String())
	kinds := make([]string, 0, len(res.Steps))
	for _, st := range res.Steps {
		kinds = append(kinds, st.Kind+":"+st.Target)
	}
	assert.Equal(t, []string{"torrent:Show.S01E01", "file:S01E01.mkv"}, kinds)
	require.Len(t, res.ExtraSteps, 1)
	assert.Equal(t, AppPurgeExtraStep{Name: "S01E01.mkv", Root: "dl", OK: true, Message: "删了，顺带删了 1 个空目录"}, res.ExtraSteps[0], "根目录的名字，同查找结果")
	assert.Equal(t, int64(2048), res.FreedBytes)
	assert.Empty(t, res.Left)
	for _, p := range []string{data, lib, extra} {
		assert.NoFileExists(t, p)
	}
	assert.DirExists(t, dlDir)
	assert.True(t, strings.HasPrefix(appBaseNames("删除 /a/b/c.mkv 失败：权限不够"), "删除 c.mkv 失败"))
}

// 主种和辅种直接使用同一库文件。确认前，手机只需知道任务属于同一组及是否直接使用库路径。
func TestAppPurgePreviewSharedLibraryAndDisabledDirectory(t *testing.T) {
	root := t.TempDir()
	lib := filepath.Join(root, "media")
	data := filepath.Join(lib, "E01.mkv")
	disabled := filepath.Join(lib, "offline")
	require.NoError(t, os.MkdirAll(disabled, 0o755))
	require.NoError(t, os.WriteFile(data, make([]byte, 4096), 0o600))
	held := filepath.Join(disabled, "E01-copy.mkv")
	require.NoError(t, os.Link(data, held))
	fake := &fakeDownloader{name: "qb", files: []downloader.TorrentFile{{Name: "E01.mkv", Size: 4096, Progress: 1}}}
	for _, name := range []string{"main", "cross"} {
		fake.torrents = append(fake.torrents, downloader.Torrent{
			ID: name, InfoHash: name, Name: name, SavePath: lib, ContentPath: data, Progress: 1, IsCompleted: true, State: downloader.TorrentSeeding,
		})
	}
	dls := purgeDLs{fake}
	var org *organize.Service
	srv, _ := newSubscribeEnv(t, func(c *subscribe.Config) {
		org = organize.New(organize.Config{DB: c.DB, Downloaders: dls})
		c.Deleter, c.Downloaders = org, dls
		c.Guard = func(context.Context) (subscribe.Guard, error) { return noGuard{}, nil }
	})
	db := global.GlobalDB.DB
	require.NoError(t, db.AutoMigrate(&models.MediaPathMap{}, &models.MediaWatchDir{}, &models.MediaOrganizeSetting{}, &models.MediaReplaceJournal{}, &models.DownloaderSetting{}))
	require.NoError(t, db.Create(&models.MediaPathMap{DownloaderID: 7, DownloaderPrefix: "/external", LocalPrefix: disabled}).Error)
	library := models.MediaLibrary{Name: "测试剧集", Kind: models.MediaKindTV, Path: lib, Enabled: true}
	require.NoError(t, db.Create(&library).Error)
	fid, err := transfer.FileID(data)
	require.NoError(t, err)
	row := models.MediaTransferHistory{
		SourcePath: filepath.Join(root, "download.mkv"), TargetPath: data, TargetFileID: fid, Mode: models.MediaModeHardlink,
		MediaType: models.MediaKindTV, TMDBID: 1001, Season: 1, Episode: 1, Status: models.MediaTransferDone, InfoHash: "main", DownloaderID: 1, LibraryID: library.ID, Size: 4096,
	}
	require.NoError(t, db.Create(&row).Error)
	srv.SetOrganizeService(org)
	org.Start()
	t.Cleanup(org.Stop)
	w := appAsWith(t, srv.appPurgeScanStart, http.MethodPost, "/api/app/v1/torrents/purge/scan", `{"downloader_id":1,"task_id":"main"}`, "app:write")
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	var start AppPurgeScan
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &start))
	var v AppPurgeScan
	var response []byte
	require.Eventually(t, func() bool {
		reply := appWithID(t, srv.appPurgeScanGet, http.MethodGet, "/api/app/v1/torrents/purge/scans/"+start.ID, start.ID, "")
		response = reply.Body.Bytes()
		return reply.Code != http.StatusOK || json.Unmarshal(response, &v) != nil || v.Status == "done" || v.Status == "failed"
	}, 10*time.Second, 10*time.Millisecond)
	require.Equal(t, "done", v.Status, string(response))
	assertNoSecrets(t, response)
	assert.NotContains(t, string(response), root)
	assert.NotContains(t, string(response), disabled)
	require.Empty(t, v.Unreachable)
	require.Len(t, v.Related, 1)
	assert.Positive(t, v.Torrent.DataGroup)
	assert.Equal(t, v.Torrent.DataGroup, v.Related[0].DataGroup)
	assert.True(t, v.Torrent.UsesLibraryPath)
	assert.True(t, v.Related[0].UsesLibraryPath)
	assert.Empty(t, v.Extras)
	assert.Empty(t, v.Kept)
	assert.Zero(t, v.ExtraBytes)
	assert.Contains(t, strings.Join(v.Notes, " "), "E01-copy.mkv")
	assert.FileExists(t, held)
	assert.FileExists(t, data)
}
