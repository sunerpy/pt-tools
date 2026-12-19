package reseed

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	ptinternal "github.com/sunerpy/pt-tools/internal"
	"github.com/sunerpy/pt-tools/models"
	"github.com/sunerpy/pt-tools/thirdpart/downloader"
)

// #1033 辅种跳过校验：默认关；保存以后读回；旧页面不带这一项保存时保留。
func TestSkipHashCheckSetting(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	got, err := e.svc.Settings(ctx)
	require.NoError(t, err)
	assert.False(t, got.SkipHashCheck, "默认关")

	yes, no := true, false
	got, err = e.svc.SaveSettings(ctx, SettingsUpdate{SkipHashCheck: &yes})
	require.NoError(t, err)
	assert.True(t, got.SkipHashCheck)
	got, err = e.svc.SaveSettings(ctx, SettingsUpdate{IntervalHours: 6})
	require.NoError(t, err)
	assert.True(t, got.SkipHashCheck, "旧页面不带这一项：保留")
	got, err = e.svc.SaveSettings(ctx, SettingsUpdate{SkipHashCheck: &no})
	require.NoError(t, err)
	assert.False(t, got.SkipHashCheck)
}

// IYUU 辅种建任务时定下跳不跳过校验：设置开着、下载器是 qBittorrent、原种子每个文件都要下载而且都下完了才跳过。
// 种子整体的进度看不出有没有不下载的文件（qBittorrent 只按要下载的文件算），所以逐个文件看。
func TestRunSkipCheckDecision(t *testing.T) {
	done := func() []downloader.TorrentFile {
		// 原始布局（带种子名那一层文件夹）：Transmission 也认
		return []downloader.TorrentFile{{Name: "Movie/a.mkv", Size: 100, Priority: 1, Progress: 1}, {Name: "Movie/b.srt", Size: 1, Priority: 1, Progress: 1}}
	}
	cases := []struct {
		name  string
		on    bool
		kind  downloader.DownloaderType
		files func() []downloader.TorrentFile
		want  bool
	}{
		{"开着、qBittorrent、文件都下完：跳过", true, "", done, true},
		{"设置关着：照常校验", false, "", done, false},
		{"Transmission：照常校验", true, downloader.DownloaderTransmission, done, false},
		{"有不下载的文件：照常校验", true, "", func() []downloader.TorrentFile {
			fs := done()
			fs[1].Priority = 0
			return fs
		}, false},
		{"有没下完的文件：照常校验", true, "", func() []downloader.TorrentFile {
			fs := done()
			fs[0].Progress = 0.99
			return fs
		}, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			e := newEnv(t)
			ctx := context.Background()
			e.enable(nil)
			require.NoError(t, e.db.Model(&models.ReseedSetting{}).Where("id = ?", 1).Update("skip_hash_check", tc.on).Error)
			e.dl.kind = tc.kind
			e.dl.files[e.srcHash] = tc.files()
			cand := e.candidate("31", map[string]int64{"a.mkv": 100, "b.srt": 1})
			e.setResults(map[string]any{"sid": 1, "torrent_id": 31, "info_hash": cand})

			res, err := e.svc.Run(ctx, RunOptions{})
			require.NoError(t, err)
			require.Equal(t, 1, res.Created, res.Summary())
			var job models.TorrentTransferJob
			require.NoError(t, e.db.First(&job).Error)
			assert.Equal(t, tc.want, job.SkipCheck)
		})
	}
}

// 推送前辅种建的任务同样按设置定下跳过校验，结果消息写明不校验；没开时消息照旧。
func TestPushReseedSkipCheck(t *testing.T) {
	for _, on := range []bool{false, true} {
		p := newPushEnv(t)
		_, err := p.svc.SaveSettings(p.ctx, SettingsUpdate{SkipHashCheck: &on})
		require.NoError(t, err)
		p.dls[2].add("aaaa", "Movie", onDisk("Movie"), 1, downloader.TorrentSeeding)
		res := p.check(p.query())
		require.Equal(t, ptinternal.PushReseedQueued, res.Action, res.Message)
		var job models.TorrentTransferJob
		require.NoError(t, p.db.First(&job, res.JobID).Error)
		assert.Equal(t, on, job.SkipCheck, "on=%v", on)
		if on {
			assert.Contains(t, res.Message, "不校验、马上开始做种")
		} else {
			assert.Contains(t, res.Message, "校验到 100% 才开始做种")
		}
	}
}

// 推送前辅种建任务前按下载器里现在的文件列表再核对一次：挑完原种子以后有文件被设成不下载、或者读不到文件列表，就不跳过校验。
func TestPushReseedSkipCheckRechecksFiles(t *testing.T) {
	yes := true
	for name, second := range map[string]func(p *pushEnv){
		"有文件被设成不下载": func(p *pushEnv) {
			p.dls[2].set("aaaa", func(_ *downloader.Torrent, files []downloader.TorrentFile) { files[0].Priority = 0 })
		},
		"读不到文件列表": func(p *pushEnv) {
			p.dls[2].mu.Lock()
			delete(p.dls[2].files, "aaaa")
			p.dls[2].mu.Unlock()
		},
	} {
		t.Run(name, func(t *testing.T) {
			p := newPushEnv(t)
			_, err := p.svc.SaveSettings(p.ctx, SettingsUpdate{SkipHashCheck: &yes})
			require.NoError(t, err)
			p.dls[2].add("aaaa", "Movie", onDisk("Movie"), 1, downloader.TorrentSeeding)
			d := p.dls[2]
			d.onFiles = func() { // 第一次读（挑原种子）照旧；第二次读（建任务前）之前改掉
				d.mu.Lock()
				d.onFiles = func() { second(p) }
				d.mu.Unlock()
			}
			res := p.check(p.query())
			require.Equal(t, ptinternal.PushReseedQueued, res.Action, res.Message)
			var job models.TorrentTransferJob
			require.NoError(t, p.db.First(&job, res.JobID).Error)
			assert.False(t, job.SkipCheck)
			assert.Contains(t, res.Message, "校验到 100% 才开始做种")
		})
	}
}
