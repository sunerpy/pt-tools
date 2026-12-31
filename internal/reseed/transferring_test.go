package reseed

import (
	"context"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/sunerpy/pt-tools/models"
)

// 转移途中的种子（源下载器、目标下载器里的都算）这一轮不拿来辅种：辅种的新种子会和转走或撤回的那份跨下载器共用数据（#974 评审）。
// 转移结束以后照常辅种；辅种任务自己不算。
func TestRunSkipsTransferringSources(t *testing.T) {
	for _, side := range []string{"source", "target"} {
		e := newEnv(t)
		ctx := context.Background()
		require.NoError(t, e.db.Create(&models.DownloaderSetting{ID: 9, Name: "nas", Type: "transmission", URL: "http://n", Enabled: true}).Error)
		e.enable(nil)
		good := e.candidate("11", map[string]int64{"a.mkv": 100, "sub/b.srt": 1})
		e.setResults(map[string]any{"sid": 1, "torrent_id": 11, "info_hash": good})
		job := models.TorrentTransferJob{InfoHash: strings.ToLower(e.srcHash), State: models.TransferVerified, SourceDownloaderID: 1, TargetDownloaderID: 9}
		if side == "target" {
			job.SourceDownloaderID, job.TargetDownloaderID = 9, 1
		}
		require.NoError(t, e.db.Create(&job).Error)
		res, err := e.svc.Run(ctx, RunOptions{})
		require.NoError(t, err)
		assert.Zero(t, res.Hashes, side)
		assert.Zero(t, res.Created, side)
		assert.Contains(t, stepsOf(res), "读取下载器 qb：2 个种子，1 个已经下完（其中 1 个在转移，这一轮不拿来辅种）", side)

		require.NoError(t, e.db.Model(&job).Update("state", models.TransferDone).Error)
		res, err = e.svc.Run(ctx, RunOptions{})
		require.NoError(t, err)
		assert.Equal(t, 1, res.Hashes, side+"：转移结束以后照常辅种")
		assert.Equal(t, 1, res.Created, side)
	}

	// 另一台下载器已经删掉了的转移任务推进不了：不挡
	g := newEnv(t)
	g.enable(nil)
	gc := g.candidate("11", map[string]int64{"a.mkv": 100, "sub/b.srt": 1})
	g.setResults(map[string]any{"sid": 1, "torrent_id": 11, "info_hash": gc})
	require.NoError(t, g.db.Create(&models.TorrentTransferJob{InfoHash: strings.ToLower(g.srcHash), State: models.TransferChecking, SourceDownloaderID: 1, TargetDownloaderID: 42}).Error)
	gres, err := g.svc.Run(context.Background(), RunOptions{})
	require.NoError(t, err)
	assert.Equal(t, 1, gres.Hashes, "目标下载器删掉了")

	// 别的种子的辅种任务不挡
	e := newEnv(t)
	e.enable(nil)
	good := e.candidate("11", map[string]int64{"a.mkv": 100, "sub/b.srt": 1})
	e.setResults(map[string]any{"sid": 1, "torrent_id": 11, "info_hash": good})
	require.NoError(t, e.db.Create(&models.TorrentTransferJob{
		Kind: models.JobKindReseed, InfoHash: strings.ToLower(e.srcHash), State: models.TransferChecking, SourceDownloaderID: 1, TargetDownloaderID: 1,
	}).Error)
	res, err := e.svc.Run(context.Background(), RunOptions{})
	require.NoError(t, err)
	assert.Equal(t, 1, res.Hashes)
}

// stepsOf 是一轮记下的步骤文字。
func stepsOf(res RunResult) []string {
	if res.log == nil {
		return nil
	}
	out := make([]string, 0, len(res.log.steps))
	for _, st := range res.log.steps {
		out = append(out, st.Text)
	}
	return out
}

// 重试时原种子正在转移：跳过原因写明在转移，不说成原种子不在下载器里（#974 第四轮评审）。
func TestRetrySkipsTransferringSource(t *testing.T) {
	e := newEnv(t)
	e.enable(nil)
	require.NoError(t, e.db.Create(&models.DownloaderSetting{ID: 9, Name: "nas", Type: "transmission", URL: "http://n", Enabled: true}).Error)
	good := e.candidate("31", map[string]int64{"a.mkv": 100, "sub/b.srt": 1})
	rec := models.ReseedRecord{
		InfoHash: good, SiteName: "hdsky", TorrentID: "31", SourceHash: strings.ToLower(e.srcHash), DownloaderID: 1,
		Name: "Movie", State: models.ReseedFailed, Retryable: true,
	}
	require.NoError(t, e.db.Create(&rec).Error)
	require.NoError(t, e.db.Create(&models.TorrentTransferJob{InfoHash: strings.ToLower(e.srcHash), State: models.TransferChecking, SourceDownloaderID: 1, TargetDownloaderID: 9}).Error)
	res, err := e.svc.Retry(context.Background(), RunOptions{}, []uint{rec.ID})
	require.NoError(t, err)
	assert.Equal(t, 1, res.Skipped[SkipTransferring])
	assert.Zero(t, res.Skipped[SkipNoSource])
}

// 一轮读完下载器以后原种子才开始转移：建辅种任务的事务里再查一次，跳过（不写记录，转移结束以后的轮次再试；
// 名额照占：种子已经下载了）（#974 第五轮评审）。
func TestRunSkipsSourceTransferStartedMidRound(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	require.NoError(t, e.db.Create(&models.DownloaderSetting{ID: 9, Name: "nas", Type: "transmission", URL: "http://n", Enabled: true}).Error)
	e.enable(nil)
	good := e.candidate("11", map[string]int64{"a.mkv": 100, "sub/b.srt": 1})
	e.setResults(map[string]any{"sid": 1, "torrent_id": 11, "info_hash": good})
	job := models.TorrentTransferJob{InfoHash: strings.ToLower(e.srcHash), State: models.TransferPending, SourceDownloaderID: 1, TargetDownloaderID: 9}
	e.site.onDownload = func(context.Context) error {
		if job.ID == 0 {
			require.NoError(t, e.db.Create(&job).Error)
		}
		return nil
	}
	res, err := e.svc.Run(ctx, RunOptions{})
	require.NoError(t, err)
	assert.Equal(t, 1, res.Hashes)
	assert.Zero(t, res.Created)
	assert.Contains(t, stepsOf(res), "Movie（hdsky 11）："+SkipTransferring)
	var recs int64
	require.NoError(t, e.db.Model(&models.ReseedRecord{}).Count(&recs).Error)
	assert.Zero(t, recs, "不写记录")
	var att models.ReseedAttempt
	require.NoError(t, e.db.Order("id DESC").First(&att).Error)
	assert.Equal(t, models.ReseedAttemptActive, att.Outcome)
	assert.Equal(t, SkipTransferring, att.Message)
	var reseedJobs int64
	require.NoError(t, e.db.Model(&models.TorrentTransferJob{}).Where("kind = ?", models.JobKindReseed).Count(&reseedJobs).Error)
	assert.Zero(t, reseedJobs, "没建辅种任务")

	e.site.onDownload = nil
	require.NoError(t, e.db.Model(&job).Update("state", models.TransferDone).Error)
	res, err = e.svc.Run(ctx, RunOptions{})
	require.NoError(t, err)
	assert.Equal(t, 1, res.Created, "转移结束以后照常辅种")
}
