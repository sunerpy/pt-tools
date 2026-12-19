package organize

import (
	"errors"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// 定期扫描按 info hash 排队：Transmission 的任务编号是会话里的数字，整理按 hash 找种子，按编号排的话永远找不到。
func TestScanQueuesByInfoHash(t *testing.T) {
	e := newEnv(t)
	e.defaultLibraries()
	set := e.settings(SettingsInput{ScanEnabled: true, MinVideoMB: 1})
	e.oppenheimer()
	e.dl.mu.Lock()
	e.dl.hashOnly = true
	tr := e.dl.torrents[oppHash]
	tr.ID = "7"
	e.dl.torrents[oppHash] = tr
	e.dl.mu.Unlock()

	e.svc.scan(e.ctx, set)
	assert.Equal(t, 1, e.drain())
	assert.Equal(t, int64(1), e.historyCount(oppHash), "按 hash 找到了种子、整理了")
	e.svc.scan(e.ctx, set)
	assert.Zero(t, e.drain(), "有整理记录的不再扫")
}

// 扫描排上的种子整理出错（还没写记录）时按 info hash 退避：退避期内扫描不再排它（任务编号和 hash 不一样时也认得出）。
func TestScanBacksOffByInfoHash(t *testing.T) {
	e := newEnv(t)
	e.defaultLibraries()
	set := e.settings(SettingsInput{ScanEnabled: true, MinVideoMB: 1})
	e.oppenheimer()
	setGetErr := func(err error) {
		e.dl.mu.Lock()
		e.dl.getErr = err
		e.dl.mu.Unlock()
	}
	e.dl.mu.Lock()
	e.dl.hashOnly = true
	tr := e.dl.torrents[oppHash]
	tr.ID = "7"
	e.dl.torrents[oppHash] = tr
	e.dl.mu.Unlock()

	e.svc.scan(e.ctx, set)
	setGetErr(errors.New("连不上"))
	assert.Equal(t, 1, e.drain())
	assert.Zero(t, e.historyCount(oppHash), "没整理")
	setGetErr(nil)

	e.svc.scan(e.ctx, set)
	assert.Zero(t, e.drain(), "退避期内不排")
	e.advance(25 * time.Minute)
	e.svc.scan(e.ctx, set)
	assert.Equal(t, 1, e.drain(), "退避过了再试")
	assert.Equal(t, int64(1), e.historyCount(oppHash))
}

// 和整理过的种子共用同一份数据的（辅种）不再排：它没有自己的整理记录，每一轮都会被排一次空跑。
// 同一份数据的几个种子都还没整理时，这一轮只排一个。
func TestScanSkipsTorrentSharingOrganizedData(t *testing.T) {
	e := newEnv(t)
	e.defaultLibraries()
	set := e.settings(SettingsInput{ScanEnabled: true, MinVideoMB: 1})
	e.oppenheimer()
	cross := "cccccccccccccccccccccccccccccccccccccccc"
	e.dl.mu.Lock()
	tr := e.dl.torrents[oppHash]
	tr.ID, tr.InfoHash = cross, cross
	e.dl.torrents[cross] = tr
	e.dl.files[cross] = e.dl.files[oppHash]
	e.dl.mu.Unlock()

	e.svc.scan(e.ctx, set)
	assert.Equal(t, 1, e.drain(), "同一份数据这一轮只排一个")
	assert.Equal(t, int64(1), e.historyCount(oppHash)+e.historyCount(cross))
	e.svc.scan(e.ctx, set)
	assert.Zero(t, e.drain(), "那份数据整理过了：共用它的种子不再排")
	e.svc.scan(e.ctx, set)
	assert.Zero(t, e.drain())

	// 数据不一样（别的位置）的照常排
	e.lastOfUs()
	e.svc.scan(e.ctx, set)
	assert.Equal(t, 1, e.drain())
}

// 和整理过的种子在同一位置、文件更多的种子（例如更新后的完整包）照常排：多出的文件要整理。
func TestScanQueuesSharerWithMoreFiles(t *testing.T) {
	e := newEnv(t)
	e.defaultLibraries()
	set := e.settings(SettingsInput{ScanEnabled: true, MinVideoMB: 1})
	e.oppenheimer()
	e.svc.scan(e.ctx, set)
	require.Equal(t, 1, e.drain())
	require.Positive(t, e.historyCount(oppHash))

	// 原种子的全部文件，再多一个视频
	more := "dddddddddddddddddddddddddddddddddddddddd"
	e.addTorrent(more, oppName, map[string]int{
		oppName + "/" + oppName + ".mkv":          5,
		oppName + "/" + oppName + ".chs.ass":      0,
		oppName + "/Sample/sample.mkv":            3,
		oppName + "/" + oppName + ".nfo":          0,
		oppName + "/Featurettes/Making Of.mkv":    4,
		oppName + "/" + oppName + ".Extended.mkv": 5,
	}, nil)
	e.svc.scan(e.ctx, set)
	assert.Equal(t, 1, e.drain(), "多出的文件要整理")
}

// 整理过的种子里没选、没下的文件，另一个种子下全了：照常排（不能拿没下的文件当原种子有）。
func TestScanQueuesSharerHoldingFilesTheOrganizedOneSkipped(t *testing.T) {
	e := newEnv(t)
	e.defaultLibraries()
	set := e.settings(SettingsInput{ScanEnabled: true, MinVideoMB: 1})
	files := map[string]int{
		oppName + "/" + oppName + ".mkv":          5,
		oppName + "/" + oppName + ".Extended.mkv": 5,
	}
	e.addTorrent(oppHash, oppName, files, nil)
	// 原种子只选了正片，Extended 没下（进度 0）
	e.dl.mu.Lock()
	for i, f := range e.dl.files[oppHash] {
		if strings.HasSuffix(f.Name, ".Extended.mkv") {
			e.dl.files[oppHash][i].Progress = 0
		}
	}
	e.dl.mu.Unlock()
	e.svc.scan(e.ctx, set)
	require.Equal(t, 1, e.drain())
	require.Positive(t, e.historyCount(oppHash))

	full := "eeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeee"
	e.addTorrent(full, oppName, files, nil)
	e.svc.scan(e.ctx, set)
	assert.Equal(t, 1, e.drain(), "Extended 只有它下了")
}

// 整理记录里的任务编号是下载器里的编号（Transmission 是会话里的数字）：重试、按路径认出的种子都按 info hash 找。
func TestOrganizeFindsTorrentByInfoHash(t *testing.T) {
	setup := func(t *testing.T) *env {
		e := newEnv(t)
		e.defaultLibraries()
		e.settings(SettingsInput{MinVideoMB: 1})
		e.oppenheimer()
		e.dl.mu.Lock()
		e.dl.hashOnly = true
		tr := e.dl.torrents[oppHash]
		tr.ID = "7"
		e.dl.torrents[oppHash] = tr
		e.dl.mu.Unlock()
		return e
	}
	t.Run("重试", func(t *testing.T) {
		e := setup(t)
		_, err := e.svc.Organize(e.ctx, Request{DownloaderID: 1, Hash: oppHash})
		require.NoError(t, err)
		rows := e.history()
		require.NotEmpty(t, rows)
		assert.Equal(t, "7", rows[0].TaskID)
		assert.Equal(t, oppHash, requestOf(rows[0]).Hash)
		_, err = e.svc.Retry(e.ctx, rows[0].ID)
		require.NoError(t, err, "按 hash 找到了种子")
	})
	t.Run("按路径认出的种子", func(t *testing.T) {
		e := setup(t)
		res, err := e.svc.Organize(e.ctx, Request{SourcePath: filepath.Join(e.dlDir, oppName)})
		require.NoError(t, err)
		assert.Equal(t, 1, res.Created)
		rows := e.history()
		require.Len(t, rows, 1)
		assert.Equal(t, oppHash, rows[0].InfoHash)
	})
}
