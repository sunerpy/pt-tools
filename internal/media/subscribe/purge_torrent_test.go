package subscribe

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/sunerpy/pt-tools/internal/media/organize"
	"github.com/sunerpy/pt-tools/thirdpart/downloader"
)

// 种子的查找范围只认 torrent|下载器编号|hash；别的写法（条目的查找、编号不对、没有 hash）都不是种子的查找。
func TestParseTorrentScanKey(t *testing.T) {
	dl, hash, ok := parseTorrentScanKey(torrentScanKey(3, "ABC"))
	assert.True(t, ok)
	assert.Equal(t, uint(3), dl)
	assert.Equal(t, "abc", hash)
	for _, bad := range []string{"", linkKey(DeleteSelector{MediaType: "tv", TMDBID: 1}, false), "torrent|x|abc", "torrent|0|abc", "torrent|1|", "torrent|1"} {
		_, _, ok = parseTorrentScanKey(bad)
		assert.False(t, ok, bad)
	}
}

// 彻底删除一个种子之前出的错：整理入库服务没启动、没在运行、下载器读不到、查找不在了、读不到整理记录，都直接回错误，什么都不删。
func TestTorrentPurgeErrors(t *testing.T) {
	e := newEnv(t)
	e.dl.setTorrents(downloader.Torrent{ID: "id-h1", InfoHash: "h1", Name: "h1", Progress: 1, IsCompleted: true, State: downloader.TorrentSeeding})
	target := TorrentPurgeTarget{DownloaderID: 1, TaskID: "id-h1"}

	_, err := e.svc.StartTorrentPurgeScan(e.ctx, target)
	require.ErrorIs(t, err, organize.ErrUnavailable, "整理入库没在运行")
	canceled, cancel := context.WithCancel(e.ctx)
	cancel()
	_, err = e.svc.StartTorrentPurgeScan(canceled, target)
	require.ErrorContains(t, err, "读取整理记录失败")
	_, err = e.svc.TorrentPurgeScan(e.ctx, "nope")
	require.ErrorIs(t, err, ErrNotFound)
	_, err = e.svc.PurgeTorrent(e.ctx, TorrentPurgeRequest{ScanID: "nope"})
	require.ErrorIs(t, err, ErrNotFound)

	e.dl.mu.Lock()
	e.dl.listErr = errors.New("connection refused")
	e.dl.mu.Unlock()
	_, err = e.svc.StartTorrentPurgeScan(e.ctx, target)
	require.ErrorContains(t, err, "读不到下载器「qb」里的种子")

	e.svc.cfg.Deleter = nil
	_, err = e.svc.StartTorrentPurgeScan(e.ctx, target)
	require.ErrorContains(t, err, "整理入库服务没有启动")
	_, err = e.svc.TorrentPurgeScan(e.ctx, "nope")
	require.ErrorContains(t, err, "整理入库服务没有启动")
	_, err = e.svc.PurgeTorrent(e.ctx, TorrentPurgeRequest{ScanID: "nope"})
	require.ErrorContains(t, err, "整理入库服务没有启动")
	assert.Empty(t, e.dl.removed)
}
