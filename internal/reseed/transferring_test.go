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
		assert.Contains(t, strings.Join(stepsOf(res), "\n"), "其中 1 个在转移，这一轮不拿来辅种", side)

		require.NoError(t, e.db.Model(&job).Update("state", models.TransferDone).Error)
		res, err = e.svc.Run(ctx, RunOptions{})
		require.NoError(t, err)
		assert.Equal(t, 1, res.Hashes, side+"：转移结束以后照常辅种")
		assert.Equal(t, 1, res.Created, side)
	}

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
