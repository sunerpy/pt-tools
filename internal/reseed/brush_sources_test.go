package reseed

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	ptinternal "github.com/sunerpy/pt-tools/internal"
	"github.com/sunerpy/pt-tools/models"
	"github.com/sunerpy/pt-tools/thirdpart/downloader"
)

func markBrush(t *testing.T, db *gorm.DB, dlID uint, hash, state string) *models.BrushTorrent {
	t.Helper()
	task := models.BrushTask{Name: "刷流", SiteName: "hdsky", DownloaderID: dlID}
	require.NoError(t, db.Create(&task).Error)
	// 老记录没有下载器 ID，沿用任务上的。
	row := &models.BrushTorrent{TaskID: task.ID, SiteName: task.SiteName, TorrentID: "42", InfoHash: strings.ToUpper(hash), State: state}
	require.NoError(t, db.Create(row).Error)
	return row
}

func TestRunExcludesBrushSources(t *testing.T) {
	e := newEnv(t)
	e.enable(nil)
	b := markBrush(t, e.db, 1, e.srcHash, models.BrushTorrentActive)
	res, err := e.svc.Run(t.Context(), RunOptions{})
	require.NoError(t, err)
	assert.Zero(t, res.Hashes)
	assert.Contains(t, strings.Join(stepsOf(res), "/"), "刷流")
	// 不从该种子出发查辅种，但它仍在下载器，不能当新种子重复添加。
	var result RunResult
	src, present := e.svc.collect(t.Context(), models.ReseedSetting{}, &result)
	assert.True(t, present[strings.ToLower(e.srcHash)])
	assert.Empty(t, src)
	require.NoError(t, e.db.Model(b).Update("state", models.BrushTorrentGone).Error)
	res, err = e.svc.Run(t.Context(), RunOptions{})
	require.NoError(t, err)
	assert.Equal(t, 1, res.Hashes, "交还用户的种子可以当原种子")
}

func TestRunExcludesFormerBrushReseeds(t *testing.T) {
	e := newEnv(t)
	e.enable(nil)
	markBrush(t, e.db, 1, "old", models.BrushTorrentRemoved)
	for _, r := range []models.ReseedRecord{
		{InfoHash: "first", SourceHash: "old", SiteName: "a", DownloaderID: 1, State: models.ReseedDone},
		{InfoHash: e.srcHash, SourceHash: "FIRST", SiteName: "b", DownloaderID: 1, State: models.ReseedDone},
		{InfoHash: "old", SourceHash: e.srcHash, SiteName: "c", DownloaderID: 1, State: models.ReseedDone},
	} {
		require.NoError(t, e.db.Create(&r).Error)
	}
	res, err := e.svc.Run(t.Context(), RunOptions{})
	require.NoError(t, err)
	assert.Zero(t, res.Hashes, "历史辅种不能循环当原种子")
	require.NoError(t, e.db.Model(&models.ReseedRecord{}).Where("site_name = ?", "a").Update("state", models.ReseedFailed).Error)
	res, err = e.svc.Run(t.Context(), RunOptions{})
	require.NoError(t, err)
	assert.Equal(t, 1, res.Hashes, "没成的辅种不算")
}

func TestBrushSourceRetryAndRace(t *testing.T) {
	e := newEnv(t)
	e.enable(nil)
	good := e.candidate("11", pushFiles)
	e.setResults(map[string]any{"sid": 1, "torrent_id": 11, "info_hash": good})
	e.site.onDownload = func(context.Context) error { markBrush(t, e.db, 1, e.srcHash, models.BrushTorrentActive); return nil }
	res, err := e.svc.Run(t.Context(), RunOptions{})
	require.NoError(t, err)
	require.Zero(t, res.Created)
	assert.Contains(t, strings.Join(stepsOf(res), "/"), "刷流")
	var jobs int64
	require.NoError(t, e.db.Model(&models.TorrentTransferJob{}).Count(&jobs).Error)
	assert.Zero(t, jobs)
	rec := models.ReseedRecord{InfoHash: good, SourceHash: e.srcHash, SiteName: "hdsky", TorrentID: "11", DownloaderID: 1, State: models.ReseedFailed}
	require.NoError(t, e.db.Create(&rec).Error)
	e.site.onDownload = func(context.Context) error { t.Error("不应再向站点下载种子"); return nil }
	res, err = e.svc.Retry(t.Context(), RunOptions{}, []uint{rec.ID})
	require.NoError(t, err)
	assert.Zero(t, res.Created)
	assert.Equal(t, 1, res.SkippedTotal())
	assert.Contains(t, strings.Join(stepsOf(res), "/"), "刷流")
}

func TestPushExcludesBrushButKeepsDuplicateDetection(t *testing.T) {
	p := brushEnv(t)
	p.dls[2].add("aaaa", "Movie", onDisk("Movie"), 1, downloader.TorrentSeeding)
	markBrush(t, p.db, 2, "aaaa", models.BrushTorrentActive)
	assert.Equal(t, ptinternal.PushReseedSameData, p.check(p.skipQuery()).Action)
	assert.Equal(t, ptinternal.PushReseedNone, p.check(p.query()).Action)
	assert.Zero(t, p.record().ID)
	p.dls[3].add("aaaa", "Movie", onDisk("Movie"), 1, downloader.TorrentSeeding)
	p.svc.ForgetPushList(3)
	res := p.check(p.query())
	assert.Equal(t, ptinternal.PushReseedQueued, res.Action)
	assert.Equal(t, uint(3), res.DownloaderID, "不同下载器里的同一 hash 仍可用")
}

func TestPushRejectsNewBrushAtEnqueue(t *testing.T) {
	p := manualEnv(t)
	p.dls[2].add("aaaa", "Movie", onDisk("Movie"), 1, downloader.TorrentSeeding)
	require.Equal(t, ptinternal.PushReseedFound, p.check(p.modeQuery(ptinternal.ReseedCheckAsk)).Action)
	p.dls[2].onFiles = func() { markBrush(t, p.db, 2, "aaaa", models.BrushTorrentActive) }
	q := p.modeQuery(ptinternal.ReseedCheckForce)
	q.Chosen = &ptinternal.PushReseedSource{DownloaderID: 2, Hash: "aaaa"}
	res := p.check(q)
	assert.Equal(t, ptinternal.PushReseedNone, res.Action)
	assert.Contains(t, res.Message, "刷流")
	assert.Zero(t, p.record().ID)
}

func TestExcludedSourcePaths(t *testing.T) {
	e := newEnv(t)
	e.enable(nil)
	var req SettingsUpdate
	require.NoError(t, json.Unmarshal([]byte(`{"enabled":true,"excluded_paths":[" /data/movies/ ","/data/movies/","D:\\Tmp"]}`), &req))
	_, err := e.svc.SaveSettings(t.Context(), req)
	require.NoError(t, err)
	cfg, err := e.svc.SaveSettings(t.Context(), SettingsUpdate{Enabled: true})
	require.NoError(t, err)
	enc, err := json.Marshal(cfg)
	require.NoError(t, err)
	assert.Contains(t, string(enc), `"excluded_paths":["/data/movies/","D:\\Tmp"]`)
	for _, tc := range []struct {
		path string
		want int
	}{
		{"/data/movies", 0}, {"/data/movies/sub", 0}, {"/data/movies-other", 1}, {"/data/MOVIES", 1}, {`d:/tmp/tv`, 0},
	} {
		e.dl.torrents[0].SavePath = tc.path
		res, runErr := e.svc.Run(t.Context(), RunOptions{})
		require.NoError(t, runErr)
		assert.Equal(t, tc.want, res.Hashes, tc.path)
	}
	require.NoError(t, json.Unmarshal([]byte(`{"enabled":true,"excluded_paths":[]}`), &req))
	_, err = e.svc.SaveSettings(t.Context(), req)
	require.NoError(t, err)
	res, err := e.svc.Run(t.Context(), RunOptions{})
	require.NoError(t, err)
	assert.Equal(t, 1, res.Hashes)
}

func TestExcludedWhileCheckingFiles(t *testing.T) {
	for _, finished := range []bool{true, false} {
		p := newPushEnv(t)
		d := p.dls[2]
		d.add("aaaa", "Movie", onDisk("Movie"), 0.4, downloader.TorrentDownloading)
		if finished {
			require.Equal(t, ptinternal.PushReseedWaiting, p.check(p.query()).Action)
			d.set("aaaa", func(t *downloader.Torrent, ff []downloader.TorrentFile) {
				t.IsCompleted, t.Progress, t.State = true, 1, downloader.TorrentSeeding
				for i := range ff {
					ff[i].Progress = 1
				}
			})
			p.expire()
		}
		d.onFiles = func() { markBrush(t, p.db, 2, "aaaa", models.BrushTorrentActive) }
		assert.Equal(t, ptinternal.PushReseedNone, p.check(p.query()).Action)
		if finished {
			assert.Equal(t, models.ReseedFailed, p.record().State)
		} else {
			assert.Zero(t, p.record().ID)
		}
	}
}

func TestPushWaitReleasedByExcludedPath(t *testing.T) {
	p := newPushEnv(t)
	p.dls[2].add("aaaa", "Movie", onDisk("Movie"), 0.4, downloader.TorrentDownloading)
	require.Equal(t, ptinternal.PushReseedWaiting, p.check(p.query()).Action)
	dirs := []string{"/data"}
	_, err := p.svc.SaveSettings(p.ctx, SettingsUpdate{ExcludedPaths: &dirs})
	require.NoError(t, err)
	assert.True(t, p.svc.waitReady(p.ctx, p.record()))
	assert.Equal(t, ptinternal.PushReseedNone, p.check(p.query()).Action)
	assert.Equal(t, models.ReseedFailed, p.record().State)
}

func TestRemovedBeforeReseedingIsNotBrushSource(t *testing.T) {
	e := newEnv(t)
	e.enable(nil)
	bt := markBrush(t, e.db, 1, "old", models.BrushTorrentRemoved)
	require.NoError(t, e.db.Model(bt).Update("removed_at", e.now).Error)
	require.NoError(t, e.db.Create(&models.ReseedRecord{
		InfoHash: e.srcHash, SourceHash: "old", SiteName: "a", DownloaderID: 1, State: models.ReseedDone,
		CreatedAt: e.now.Add(1), UpdatedAt: e.now.Add(time.Hour),
	}).Error)
	res, err := e.svc.Run(t.Context(), RunOptions{})
	require.NoError(t, err)
	assert.Equal(t, 1, res.Hashes, "旧种早已删除，重新下载同一 hash 后建立的关系不受影响")
}

func TestMovedIntoExcludedDirectoryAtEnqueue(t *testing.T) {
	p := newPushEnv(t)
	dirs := []string{"/tmpdir/SSDTMP"}
	_, err := p.svc.SaveSettings(t.Context(), SettingsUpdate{ExcludedPaths: &dirs})
	require.NoError(t, err)
	d := p.dls[2]
	d.add("aaaa", "Movie", onDisk("Movie"), 1, downloader.TorrentSeeding)
	d.onFiles = func() {
		d.set("aaaa", func(t *downloader.Torrent, _ []downloader.TorrentFile) { t.SavePath = dirs[0] })
	}
	res := p.check(p.query())
	assert.Equal(t, ptinternal.PushReseedNone, res.Action)
	assert.Zero(t, p.record().ID)
}

func TestSourcePathSettingsValidation(t *testing.T) {
	e := newEnv(t)
	for _, invalid := range []string{"subdir", "a:b", "/a\nb", "/a\x00", "1:/wrong"} {
		_, err := e.svc.SaveSettings(t.Context(), SettingsUpdate{ExcludedPaths: &[]string{invalid}})
		require.ErrorIs(t, err, ErrInvalid)
	}
	p := newPushEnv(t)
	p.dls[2].add("aaaa", "Movie", onDisk("Movie"), 1, downloader.TorrentSeeding)
	dirs := []string{"/data/Movie"}
	_, err := p.svc.SaveSettings(p.ctx, SettingsUpdate{ExcludedPaths: &dirs})
	require.NoError(t, err)
	assert.Equal(t, ptinternal.PushReseedNone, p.check(p.query()).Action)
	assert.Zero(t, p.record().ID)
	dirs = []string{"/data/Movie2"}
	_, err = p.svc.SaveSettings(p.ctx, SettingsUpdate{ExcludedPaths: &dirs})
	require.NoError(t, err)
	assert.Equal(t, ptinternal.PushReseedQueued, p.check(p.query()).Action)
}

func TestBrushSourceLookupErrorNeverEnqueues(t *testing.T) {
	e := newEnv(t)
	e.enable(nil)
	require.NoError(t, e.db.Migrator().DropTable(&models.BrushTorrent{}))
	res, err := e.svc.Run(t.Context(), RunOptions{})
	require.NoError(t, err)
	assert.Zero(t, res.Hashes)
	assert.NotEmpty(t, res.Errors)
}
