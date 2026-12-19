//go:build linux

package subscribe

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/sunerpy/pt-tools/internal/media/organize"
	"github.com/sunerpy/pt-tools/models"
	"github.com/sunerpy/pt-tools/thirdpart/downloader"
)

// #1046 在假 qB 上复现的几种情形，这里接上真的整理入库（不启动后台、整理同步做完）：订阅推送的种子在下载器里下完以后，
// 订阅自己让整理入库整理，不看自动整理的开关与范围。

// realOrganize 是接了真的整理入库的环境：下载器看到的 /downloads 是 dlDir（mapped 为假时不配路径映射，像 Docker 里的 qB），
// 剧集库在 tvDir（硬链接、不刮削）。
type realOrganize struct {
	*env
	org          *organize.Service
	dlDir, tvDir string
}

func newRealOrganize(t *testing.T, mapped bool, set organize.SettingsInput) *realOrganize {
	t.Helper()
	e := newEnv(t)
	require.NoError(t, e.db.AutoMigrate(
		&models.MediaPathMap{}, &models.MediaOrganizeSetting{}, &models.MediaReplaceJournal{}, &models.MediaWatchDir{},
		&models.AppMeta{}, &models.DownloaderDirectory{},
	))
	root := t.TempDir()
	r := &realOrganize{env: e, dlDir: filepath.Join(root, "downloads"), tvDir: filepath.Join(root, "media", "tv")}
	for _, d := range []string{r.dlDir, r.tvDir} {
		require.NoError(t, os.MkdirAll(d, 0o755))
	}
	r.org = organize.New(organize.Config{DB: e.db, Cipher: fakeCipher{}, Recognizer: e.rec, Downloaders: orgDLs{fakeDLs{dl: e.dl}}, Now: e.Now})
	_, err := r.org.SaveLibrary(e.ctx, 0, organize.LibraryInput{Name: "剧集", Kind: models.MediaKindTV, Path: r.tvDir, Mode: models.MediaModeHardlink, Enabled: true})
	require.NoError(t, err)
	if mapped {
		_, err = r.org.SavePathMap(e.ctx, 0, organize.PathMapInput{DownloaderID: 1, DownloaderPrefix: "/downloads", LocalPrefix: r.dlDir})
		require.NoError(t, err)
	}
	_, err = r.org.SaveSettings(e.ctx, set)
	require.NoError(t, err)
	e.svc.cfg.Organizer = r.org
	e.enable(nil)
	return r
}

// downloaded 把订阅推送的种子在下载目录里放好文件（一个文件的种子），下载器里是下完了的这个种子。
func (r *realOrganize) downloaded(tor models.MediaSubscriptionTorrent, state downloader.TorrentState, mod func(*downloader.Torrent)) {
	r.t.Helper()
	name := tor.Title + ".mkv"
	f, err := os.Create(filepath.Join(r.dlDir, name))
	require.NoError(r.t, err)
	require.NoError(r.t, f.Truncate(200<<20))
	require.NoError(r.t, f.Close())
	dt := downloader.Torrent{
		ID: tor.InfoHash, InfoHash: tor.InfoHash, Name: name, Progress: 1, IsCompleted: state == downloader.TorrentSeeding,
		SavePath: "/downloads", ContentPath: "/downloads/" + name, State: state, TotalSize: 200 << 20,
	}
	if mod != nil {
		mod(&dt)
	}
	r.dl.setTorrents(otherTorrent, dt)
	r.dl.setFiles(dt.ID, downloader.TorrentFile{Name: name, Size: 200 << 20, Progress: 1, Priority: 1})
}

func (r *realOrganize) libraryFiles() []string {
	r.t.Helper()
	var out []string
	require.NoError(r.t, filepath.WalkDir(r.tvDir, func(p string, d os.DirEntry, err error) error {
		if err == nil && !d.IsDir() && strings.HasSuffix(p, ".mkv") {
			out = append(out, p)
		}
		return err
	}))
	return out
}

// A 自动整理关着（默认）、A2 下完以后才打开自动整理（补查只查打开以后下完的）、D 不在自动整理的范围里（范围外的不整理也不写记录）、
// E 下完马上被暂停（进度检查不记完成）：订阅自己让整理入库整理，文件进了库，种子标成已入库，这一集已入库。
func TestDownloadedOrganizedWithRealOrganizer(t *testing.T) {
	for _, tc := range []struct {
		name  string
		set   organize.SettingsInput
		state downloader.TorrentState
	}{
		{"A 自动整理关着", organize.SettingsInput{}, downloader.TorrentSeeding},
		{"A2 下完以后才打开自动整理", organize.SettingsInput{AutoEnabled: true}, downloader.TorrentSeeding},
		{"D 不在自动整理的范围里", organize.SettingsInput{AutoEnabled: true, Categories: []string{"tv"}}, downloader.TorrentSeeding},
		{"E 下完被暂停", organize.SettingsInput{AutoEnabled: true}, downloader.TorrentPaused},
		{"E 下完被停止", organize.SettingsInput{AutoEnabled: true}, downloader.TorrentStopped},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := newRealOrganize(t, true, tc.set)
			tv, tor := followOneEpisode(t, r.env)
			r.downloaded(tor, tc.state, nil)
			r.advance(11 * time.Minute)
			r.svc.refresh(r.ctx)
			require.Len(t, r.libraryFiles(), 1, "整理进了剧集库")
			var hist []models.MediaTransferHistory
			require.NoError(t, r.db.Where("info_hash = ?", tor.InfoHash).Find(&hist).Error)
			require.Len(t, hist, 1)
			assert.Equal(t, models.MediaTransferDone, hist[0].Status)
			assert.Equal(t, 100088, hist[0].TMDBID, "按订阅的条目")
			r.svc.refresh(r.ctx)
			assert.Equal(t, models.MediaSubTorrentDone, r.linked(tv.ID)[0].Status)
			assert.Equal(t, models.MediaEpisodeLibrary, epState(r.env, tv.ID, 1))
		})
	}
}

// C 整理失败（下载器与 pt-tools 看到的路径不同、没配路径映射）：失败的原因写进种子的说明，能「整理入库」，
// 8 天以后这一集还是下载中（不变成缺的）；配好路径映射以后点「整理入库」整理进库。
func TestDownloadedOrganizeFailsWithRealOrganizer(t *testing.T) {
	r := newRealOrganize(t, false, organize.SettingsInput{})
	tv, tor := followOneEpisode(t, r.env)
	r.downloaded(tor, downloader.TorrentSeeding, nil)
	r.advance(11 * time.Minute)
	r.svc.refresh(r.ctx)
	row := r.linked(tv.ID)[0]
	assert.Equal(t, models.MediaSubTorrentDownloading, row.Status)
	assert.True(t, strings.HasPrefix(row.Message, "已下完，整理入库没有成功："), row.Message)
	assert.Contains(t, row.Message, "路径映射")
	d := r.detail(tv.ID)
	require.Len(t, d.TorrentList, 1)
	assert.True(t, d.TorrentList[0].CanOrganize)
	assert.Equal(t, 1, d.Progress.Downloaded)

	r.advance(8 * 24 * time.Hour)
	r.svc.refresh(r.ctx)
	assert.Equal(t, models.MediaSubTorrentDownloading, r.linked(tv.ID)[0].Status)
	assert.Equal(t, models.MediaEpisodeDownloading, epState(r.env, tv.ID, 1))

	_, err := r.org.SavePathMap(r.ctx, 0, organize.PathMapInput{DownloaderID: 1, DownloaderPrefix: "/downloads", LocalPrefix: r.dlDir})
	require.NoError(t, err)
	_, err = r.svc.OrganizeTorrent(r.ctx, tv.ID, row.ID)
	require.NoError(t, err)
	assert.Len(t, r.libraryFiles(), 1)
	assert.Equal(t, models.MediaSubTorrentDone, r.linked(tv.ID)[0].Status)
	assert.Equal(t, models.MediaEpisodeLibrary, epState(r.env, tv.ID, 1))
}
