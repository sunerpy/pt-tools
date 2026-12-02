package reseed

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/sunerpy/pt-tools/models"
	"github.com/sunerpy/pt-tools/thirdpart/downloader"
)

// 范围外、启用着的下载器里已经有同一个种子时也不辅种：辅种收尾时按站点与站内编号写种子记录，会接管那边推送的记录
// （那边还没下完时就没了免费结束的监控，过了免费期接着下）。范围外的下载器只看里面有哪些种子，不拿来当原种子；
// 读不到的写进这一轮的步骤，不算出错；停用的不读。
func TestRunSkipsTorrentInOutOfScopeDownloader(t *testing.T) {
	setup := func(t *testing.T, other *fakeDL, enabled bool) (*env, string) {
		t.Helper()
		e := newEnv(t)
		require.NoError(t, e.db.Create(&models.DownloaderSetting{ID: 2, Name: "dl2", Type: "qbittorrent", URL: "http://y", Enabled: true}).Error)
		if !enabled {
			require.NoError(t, e.db.Model(&models.DownloaderSetting{}).Where("id = ?", 2).Update("enabled", false).Error)
		}
		e.others = map[uint]*fakeDL{2: other}
		e.enable(func(u *SettingsUpdate) { u.DownloaderIDs = []uint{1} })
		good := e.candidate("11", map[string]int64{"a.mkv": 100, "sub/b.srt": 1})
		e.setResults(map[string]any{"sid": 1, "torrent_id": 11, "info_hash": good})
		return e, good
	}
	jobs := func(e *env) int64 {
		var n int64
		require.NoError(t, e.db.Model(&models.TorrentTransferJob{}).Count(&n).Error)
		return n
	}

	t.Run("范围外的下载器里已经有", func(t *testing.T) {
		other := &fakeDL{}
		e, good := setup(t, other, true)
		other.torrents = []downloader.Torrent{{ID: good, InfoHash: good, Progress: 0.3, State: downloader.TorrentDownloading}}
		res, err := e.svc.Run(context.Background(), RunOptions{})
		require.NoError(t, err)
		assert.Equal(t, 1, res.Skipped[SkipExists])
		assert.Zero(t, res.Created)
		assert.Zero(t, jobs(e))
		assert.Equal(t, 1, res.Downloaders, "范围外的不算参与辅种的下载器")
		assert.Contains(t, stepsOf(res), "读取下载器 dl2（不在辅种范围里，只看里面已经有哪些种子）：1 个种子")
		outside := 0
		for _, st := range stepsOf(res) {
			if strings.Contains(st, "不在辅种范围里") {
				outside++
			}
		}
		assert.Equal(t, 1, outside, "范围里的下载器不再读一遍")
		assert.Zero(t, e.site.downloads["11"], "不下种子文件")
	})

	t.Run("范围外的下载器里下完的种子不当原种子", func(t *testing.T) {
		other := &fakeDL{}
		e, _ := setup(t, other, true)
		_, h := torrentWith(t, "Other", map[string]int64{"x.mkv": 5}, "x")
		other.torrents = []downloader.Torrent{{ID: h, InfoHash: h, Progress: 1, IsCompleted: true, State: downloader.TorrentSeeding}}
		res, err := e.svc.Run(context.Background(), RunOptions{})
		require.NoError(t, err)
		assert.Equal(t, 1, res.Hashes, "只查范围里的原种子")
	})

	t.Run("范围外的下载器读不到", func(t *testing.T) {
		e, _ := setup(t, &fakeDL{listErr: errors.New("boom")}, true)
		res, err := e.svc.Run(context.Background(), RunOptions{})
		require.NoError(t, err)
		assert.Equal(t, 1, res.Created, "照常辅种")
		assert.Empty(t, res.Errors, "不算出错")
		assert.Contains(t, stepsOf(res), "读不到下载器 dl2 的种子（不在辅种范围里，只看里面已经有哪些种子），这一轮不知道它里面有什么: boom")
	})

	t.Run("停用的下载器不读", func(t *testing.T) {
		other := &fakeDL{}
		e, good := setup(t, other, false)
		other.torrents = []downloader.Torrent{{ID: good, InfoHash: good}}
		res, err := e.svc.Run(context.Background(), RunOptions{})
		require.NoError(t, err)
		assert.Equal(t, 1, res.Created)
		for _, s := range stepsOf(res) {
			assert.NotContains(t, s, "dl2")
		}
	})
}
