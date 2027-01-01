package scheduler

import (
	"errors"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/sunerpy/pt-tools/models"
	"github.com/sunerpy/pt-tools/thirdpart/downloader"
)

func volumeCleanupRig(t *testing.T) (*CleanupMonitor, *schedFakeDownloader, uint, *models.SettingsGlobal) {
	t.Helper()
	cm, dl, id := newReseedCleanupRig(t)
	require.NoError(t, cm.db.AutoMigrate(&models.DownloaderDirectory{}))
	require.NoError(t, cm.db.Create(&[]models.DownloaderDirectory{
		{DownloaderID: id, Path: "/tmpdir", VolumeGroup: "SSD"},
		{DownloaderID: id, Path: "/data", VolumeGroup: "HDD"},
		{DownloaderID: id, Path: "/tmpdir/archive", VolumeGroup: "HDD"},
	}).Error)
	cfg := baseCfg()
	cfg.CleanupDiskProtect = true
	cfg.CleanupMinDiskSpaceGB = 100
	cfg.CleanupProtectDL = false
	cfg.CleanupProtectHR = false
	dl.diskInfo = downloader.DiskInfo{Path: "/tmpdir/temp", FreeSpace: 10 * oneGB}
	return cm, dl, id, cfg
}

func volumeTorrent(id, dir string) downloader.Torrent {
	d := seedingTorrent(id, "hash-"+id, id, 12, 1)
	d.TotalSize = oneGB
	d.SavePath = dir
	d.ContentPath = dir + "/" + id
	d.IsCompleted, d.Progress = true, 1
	return d
}

func TestCleanupVolumeOnlyDefaultGroup(t *testing.T) {
	cm, dl, _, cfg := volumeCleanupRig(t)
	cfg.CleanupMinRatio = 3
	regular := volumeTorrent("regular", "/data")
	regular.Ratio = 4
	// 别的卷按常规条件删掉的大种子不能抵消默认卷的缺口。
	regular.TotalSize = 200 * oneGB
	incomplete := volumeTorrent("incomplete", "/tmpdir")
	incomplete.IsCompleted, incomplete.Progress, incomplete.State = false, 0.8, downloader.TorrentDownloading
	moving := volumeTorrent("moving", "/tmpdir")
	moving.State = downloader.TorrentChecking
	mixed := volumeTorrent("mixed", "/tmpdir")
	mixed.ContentPath = "/data/mixed"
	dl.torrents = []downloader.Torrent{
		volumeTorrent("same", "/tmpdir/brush"), volumeTorrent("other", "/data/tv"), volumeTorrent("unknown", "/other"),
		volumeTorrent("nested", "/tmpdir/archive"), volumeTorrent("similar", "/tmpdir-old"), regular, incomplete, moving, mixed,
	}
	r := cm.Preview(t.Context(), cfg)[0]
	assert.True(t, r.Emergency)
	var selected []string
	for _, item := range r.Items {
		selected = append(selected, item.Name)
	}
	assert.ElementsMatch(t, []string{"regular", "same"}, selected)
	assert.Contains(t, strings.Join(r.Notes, " "), "默认")
	assert.Empty(t, removed(dl))
	res := cm.processDownloader(cfg, dl, dl.name)
	assert.Empty(t, res.Error)
	assert.ElementsMatch(t, []string{"same", "regular"}, removed(dl))
}

func TestCleanupVolumeUnknownDefault(t *testing.T) {
	for _, mode := range []string{"missing-path", "unknown-group", "brush-only", "dir-error", "negative"} {
		t.Run(mode, func(t *testing.T) {
			cm, dl, id, cfg := volumeCleanupRig(t)
			dl.torrents = []downloader.Torrent{volumeTorrent("same", "/tmpdir/brush")}
			switch mode {
			case "missing-path":
				dl.diskInfo.Path = ""
			case "unknown-group":
				dl.diskInfo.Path = "/unmapped"
			case "brush-only":
				require.NoError(t, cm.db.Where("downloader_id = ?", id).Delete(&models.DownloaderDirectory{}).Error)
				require.NoError(t, cm.db.Create(&models.BrushTask{Name: "old", SiteName: "hdsky", DownloaderID: id, PathSpace: true}).Error)
			case "dir-error":
				require.NoError(t, cm.db.Migrator().DropTable(&models.DownloaderDirectory{}))
			case "negative":
				dl.diskInfo.FreeSpace = -1
			}
			r := cm.processDownloader(cfg, dl, dl.name)
			assert.Empty(t, removed(dl))
			assert.NotEmpty(t, r.Notes)
		})
	}
}

func TestCleanupVolumeSharedRecheck(t *testing.T) {
	for _, mode := range []string{"same", "other-follower", "moved-source", "moved-follower", "changed-group", "blocked", "new-sharer", "recovered", "offline"} {
		t.Run(mode, func(t *testing.T) {
			cm, dl, id, cfg := volumeCleanupRig(t)
			source := volumeTorrent("parent", "/tmpdir")
			follower := volumeTorrent("child", "/tmpdir")
			follower.ContentPath = source.ContentPath
			if mode == "other-follower" {
				follower.SavePath = "/data"
			}
			addReseed(t, cm.db, id, follower.InfoHash, source.InfoHash, models.ReseedDone, "")
			dl.torrents = []downloader.Torrent{source, follower}
			dl.beforeSecondList = func() {
				fresh := append([]downloader.Torrent{}, dl.torrents...)
				switch mode {
				case "moved-source":
					fresh[0] = volumeTorrent("parent", "/data")
				case "moved-follower":
					fresh[1] = volumeTorrent("child", "/data")
				case "changed-group":
					require.NoError(t, cm.db.Model(&models.DownloaderDirectory{}).Where("downloader_id = ?", id).Update("volume_group", "").Error)
				case "blocked":
					fresh[1].Tags = models.KeepTag
				case "new-sharer":
					extra := volumeTorrent("extra", "/tmpdir")
					extra.ContentPath = source.ContentPath
					fresh = append(fresh, extra)
				case "recovered":
					dl.diskInfo.FreeSpace = 200 * oneGB
				case "offline":
					dl.diskErr = errors.New("offline")
				}
				dl.torrents = fresh
			}
			r := cm.processDownloader(cfg, dl, dl.name)
			if mode == "same" {
				assert.ElementsMatch(t, []string{"parent", "child"}, removed(dl))
				return
			}
			assert.Empty(t, removed(dl))
			assert.Empty(t, r.Items)
			assert.NotEmpty(t, r.Notes)
		})
	}
}

// 配置热更新时，清理监控可能尚持有重命名前的旧实例。找不到 ID 不应误判成从未配置过卷组。
func TestCleanupVolumeRenamedDownloader(t *testing.T) {
	cm, dl, id, cfg := volumeCleanupRig(t)
	require.NoError(t, cm.db.Model(&models.DownloaderSetting{}).Where("id = ?", id).Update("name", "renamed").Error)
	dl.torrents = []downloader.Torrent{volumeTorrent("other", "/data/tv")}
	res := cm.processDownloader(cfg, dl, dl.name)
	assert.Empty(t, removed(dl))
	assert.Contains(t, strings.Join(res.Notes, "/"), "跳过")
}
