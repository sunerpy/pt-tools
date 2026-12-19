package reseed

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/sunerpy/pt-tools/models"
	"github.com/sunerpy/pt-tools/thirdpart/downloader"
)

// #933 P0：原种子在下载器里按哪种内容布局放的（qB 加入时按「Torrent 内容布局」改写过路径），辅种就照它放。
func TestMatchLayout(t *testing.T) {
	single := []FileEntry{{Path: "Demo.Movie.2026.mkv", Size: 100}}
	multi := []FileEntry{{Path: "Demo.Show/S01E01.mkv", Size: 100}, {Path: "Demo.Show/Subs/S01E01.srt", Size: 1}}
	cases := []struct {
		name    string
		torrent []FileEntry
		disk    []FileEntry
		layout  string
		ok      bool
	}{
		{"单文件按原样放", single, single, downloader.ContentLayoutOriginal, true},
		{"单文件被放进同名文件夹（创建子文件夹）", single, []FileEntry{{Path: "Demo.Movie.2026/Demo.Movie.2026.mkv", Size: 100}}, downloader.ContentLayoutSubfolder, true},
		{"多文件按原样放", multi, multi, downloader.ContentLayoutOriginal, true},
		{"多文件去掉了顶层文件夹（不创建子文件夹）", multi, []FileEntry{{Path: "S01E01.mkv", Size: 100}, {Path: "Subs/S01E01.srt", Size: 1}}, downloader.ContentLayoutNoSubfolder, true},
		{"大小不同", single, []FileEntry{{Path: "Demo.Movie.2026/Demo.Movie.2026.mkv", Size: 99}}, "", false},
		{"文件名不同", multi, []FileEntry{{Path: "Other/S01E01.mkv", Size: 100}, {Path: "Other/Subs/S01E01.srt", Size: 1}}, "", false},
		{"单文件套了别的文件夹名", single, []FileEntry{{Path: "Other/Demo.Movie.2026.mkv", Size: 100}}, "", false},
		// 常见的电影种子：多文件模式、文件夹里只有一个文件；「不创建子文件夹」时下载器列出的只有那个文件
		{"文件夹里只有一个文件、去掉了顶层文件夹", []FileEntry{{Path: "Demo.Movie.2026/Demo.Movie.2026.mkv", Size: 100}}, single, downloader.ContentLayoutNoSubfolder, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			layout, ok, why := MatchLayout(tc.torrent, tc.disk)
			assert.Equal(t, tc.ok, ok, why)
			assert.Equal(t, tc.layout, layout)
			if !ok {
				assert.NotEmpty(t, why, "对不上时写明第一处差别")
			}
		})
	}
}

// qB 设成「不创建子文件夹」时加入的原种子，文件路径里没有顶层文件夹：照样能辅种，任务记下这个布局，加入时照它放。
func TestRunDetectsContentLayout(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	e.enable(nil)
	e.dl.files[e.srcHash] = []downloader.TorrentFile{{Name: "a.mkv", Size: 100}, {Name: "sub\\b.srt", Size: 1}}
	good := e.candidate("21", map[string]int64{"a.mkv": 100, "sub/b.srt": 1})
	e.setResults(map[string]any{"sid": 1, "torrent_id": 21, "info_hash": good})

	res, err := e.svc.Run(ctx, RunOptions{})
	require.NoError(t, err)
	require.Equal(t, 1, res.Created, res.Summary())
	var job models.TorrentTransferJob
	require.NoError(t, e.db.First(&job).Error)
	assert.Equal(t, downloader.ContentLayoutNoSubfolder, job.ContentLayout)
}

// Transmission 不认内容布局（加入时一律按原样放）：原种子和候选的结构不同时照旧记为不一致，不建注定校验不过的任务
func TestRunLayoutOnlyForQBittorrent(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	e.enable(nil)
	e.dl.kind = downloader.DownloaderTransmission
	e.dl.files[e.srcHash] = []downloader.TorrentFile{{Name: "a.mkv", Size: 100}, {Name: "sub\\b.srt", Size: 1}}
	cand := e.candidate("21", map[string]int64{"a.mkv": 100, "sub/b.srt": 1})
	e.setResults(map[string]any{"sid": 1, "torrent_id": 21, "info_hash": cand})

	res, err := e.svc.Run(ctx, RunOptions{})
	require.NoError(t, err)
	assert.Equal(t, 0, res.Created, res.Summary())
	var n int64
	require.NoError(t, e.db.Model(&models.TorrentTransferJob{}).Count(&n).Error)
	assert.Zero(t, n, "Transmission 上不建任务")
	var rec models.ReseedRecord
	require.NoError(t, e.db.First(&rec).Error)
	assert.Equal(t, models.ReseedFailed, rec.State)
	assert.Contains(t, rec.Message, "文件列表与原种子不一致")

	// 结构相同时 Transmission 照常辅种
	e2 := newEnv(t)
	e2.enable(nil)
	e2.dl.kind = downloader.DownloaderTransmission
	same := e2.candidate("22", map[string]int64{"a.mkv": 100, "sub/b.srt": 1})
	e2.setResults(map[string]any{"sid": 1, "torrent_id": 22, "info_hash": same})
	res, err = e2.svc.Run(ctx, RunOptions{})
	require.NoError(t, err)
	assert.Equal(t, 1, res.Created, res.Summary())
	var job models.TorrentTransferJob
	require.NoError(t, e2.db.First(&job).Error)
	assert.Equal(t, downloader.ContentLayoutOriginal, job.ContentLayout)
}
