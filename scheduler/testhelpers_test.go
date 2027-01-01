// MIT License
// Copyright (c) 2025 pt-tools

package scheduler

import (
	"context"
	"slices"
	"sync"
	"testing"

	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	ptinternal "github.com/sunerpy/pt-tools/internal"
	"github.com/sunerpy/pt-tools/thirdpart/downloader"
)

// schedFakeDownloader is a configurable in-memory downloader.Downloader used by
// scheduler tests to drive processDownloader / runOnce / handleFreeEndedTorrent
// without a live client. Call counters and configurable errors let tests assert
// the exact side effects (removed IDs, pause calls, etc.).
type schedFakeDownloader struct {
	// 重启时进度检查和到期暂停会并行，列表快照也不能引用暂停时会改写的底层切片。
	torrentMu sync.Mutex
	name      string
	dlType    downloader.DownloaderType
	healthy   bool
	torrents  []downloader.Torrent
	trackers  map[string][]downloader.TorrentTracker
	diskInfo  downloader.DiskInfo

	getAllErr   error
	diskErr     error
	trackersErr error
	removeErr   error
	pauseErr    error
	resumeErr   error
	getErr      error
	// pauseNoop：暂停接口返回成功，但种子状态不变（模拟下载器没真的暂停）
	pauseNoop bool

	// per-torrent GetTorrent override keyed by id
	torrentByID map[string]downloader.Torrent
	// files 是 GetTorrentFiles 按任务编号返回的文件列表（没有时是空列表）；lockedFileCalls 是删除锁拿着时读文件列表的次数
	files           map[string][]downloader.TorrentFile
	lockedFileCalls int
	// beforeSecondList 在第二次读种子列表前调用一次（自动删种判断以后、删除锁里复查以前），模拟这期间种子变了
	beforeSecondList func()
	listCalls        int

	// recorded side effects
	removedBatch    [][]string
	removedSingle   []string
	pausedIDs       []string
	resumedIDs      []string
	removeDataFlags []bool
	closeCount      int
}

func newSchedFakeDownloader(name string) *schedFakeDownloader {
	return &schedFakeDownloader{
		name:        name,
		dlType:      downloader.DownloaderQBittorrent,
		healthy:     true,
		trackers:    map[string][]downloader.TorrentTracker{},
		torrentByID: map[string]downloader.Torrent{},
	}
}

func (f *schedFakeDownloader) Authenticate() error { return nil }

func (f *schedFakeDownloader) Ping() (bool, error) { return true, nil }

func (f *schedFakeDownloader) GetClientVersion() (string, error) { return "test", nil }

func (f *schedFakeDownloader) GetClientStatus() (downloader.ClientStatus, error) {
	return downloader.ClientStatus{}, nil
}

func (f *schedFakeDownloader) GetClientFreeSpace(_ context.Context) (int64, error) {
	return f.diskInfo.FreeSpace, nil
}

func (f *schedFakeDownloader) GetIncompletePendingBytes(_ context.Context) (int64, error) {
	return 0, nil
}

func (f *schedFakeDownloader) GetAllTorrents() ([]downloader.Torrent, error) {
	f.torrentMu.Lock()
	defer f.torrentMu.Unlock()
	f.listCalls++
	if f.listCalls == 2 && f.beforeSecondList != nil {
		f.beforeSecondList()
	}
	return slices.Clone(f.torrents), f.getAllErr
}

func (f *schedFakeDownloader) GetTorrentsBy(_ downloader.TorrentFilter) ([]downloader.Torrent, error) {
	f.torrentMu.Lock()
	defer f.torrentMu.Unlock()
	return slices.Clone(f.torrents), f.getAllErr
}

func (f *schedFakeDownloader) GetTorrent(id string) (downloader.Torrent, error) {
	f.torrentMu.Lock()
	defer f.torrentMu.Unlock()
	if f.getErr != nil {
		return downloader.Torrent{}, f.getErr
	}
	if t, ok := f.torrentByID[id]; ok {
		return t, nil
	}
	for _, t := range f.torrents {
		if t.ID == id || t.InfoHash == id {
			return t, nil
		}
	}
	return downloader.Torrent{}, downloader.ErrTorrentNotFound
}

func (f *schedFakeDownloader) AddTorrentEx(_ string, _ downloader.AddTorrentOptions) (downloader.AddTorrentResult, error) {
	return downloader.AddTorrentResult{}, nil
}

func (f *schedFakeDownloader) AddTorrentFileEx(_ []byte, _ downloader.AddTorrentOptions) (downloader.AddTorrentResult, error) {
	return downloader.AddTorrentResult{}, nil
}

func (f *schedFakeDownloader) PauseTorrent(id string) error {
	f.torrentMu.Lock()
	defer f.torrentMu.Unlock()
	if f.pauseErr != nil {
		return f.pauseErr
	}
	f.pausedIDs = append(f.pausedIDs, id)
	if f.pauseNoop {
		return nil
	}
	// 和真的下载器一样：暂停以后再读，状态是暂停
	if t, ok := f.torrentByID[id]; ok {
		t.State = downloader.TorrentPaused
		f.torrentByID[id] = t
	}
	for i := range f.torrents {
		if f.torrents[i].ID == id || f.torrents[i].InfoHash == id {
			f.torrents[i].State = downloader.TorrentPaused
		}
	}
	return nil
}

func (f *schedFakeDownloader) ResumeTorrent(id string) error {
	if f.resumeErr != nil {
		return f.resumeErr
	}
	f.resumedIDs = append(f.resumedIDs, id)
	return nil
}

func (f *schedFakeDownloader) RemoveTorrent(id string, removeData bool) error {
	if f.removeErr != nil {
		return f.removeErr
	}
	f.removedSingle = append(f.removedSingle, id)
	f.removeDataFlags = append(f.removeDataFlags, removeData)
	return nil
}

func (f *schedFakeDownloader) PauseTorrents(ids []string) error {
	if f.pauseErr != nil {
		return f.pauseErr
	}
	for _, id := range ids {
		if err := f.PauseTorrent(id); err != nil {
			return err
		}
	}
	return nil
}

func (f *schedFakeDownloader) ResumeTorrents(_ []string) error {
	return nil
}

func (f *schedFakeDownloader) RemoveTorrents(ids []string, removeData bool) error {
	if f.removeErr != nil {
		return f.removeErr
	}
	f.removedBatch = append(f.removedBatch, ids)
	f.removeDataFlags = append(f.removeDataFlags, removeData)
	return nil
}

func (f *schedFakeDownloader) SetTorrentCategory(_, _ string) error { return nil }

func (f *schedFakeDownloader) SetTorrentTags(_, _ string) error { return nil }

func (f *schedFakeDownloader) SetTorrentSavePath(_, _ string) error { return nil }

func (f *schedFakeDownloader) RecheckTorrent(_ string) error { return nil }

func (f *schedFakeDownloader) GetTorrentFiles(id string) ([]downloader.TorrentFile, error) {
	if mu := ptinternal.RemovalMutex(); mu.TryLock() {
		mu.Unlock()
	} else {
		f.lockedFileCalls++
	}
	return f.files[id], nil
}

func (f *schedFakeDownloader) GetTorrentTrackers(id string) ([]downloader.TorrentTracker, error) {
	if f.trackersErr != nil {
		return nil, f.trackersErr
	}
	return f.trackers[id], nil
}

func (f *schedFakeDownloader) GetDiskInfo() (downloader.DiskInfo, error) {
	return f.diskInfo, f.diskErr
}

func (f *schedFakeDownloader) GetSpeedLimit() (downloader.SpeedLimit, error) {
	return downloader.SpeedLimit{}, nil
}

func (f *schedFakeDownloader) SetSpeedLimit(_ downloader.SpeedLimit) error { return nil }

func (f *schedFakeDownloader) GetClientPaths() ([]string, error) { return nil, nil }

func (f *schedFakeDownloader) GetClientLabels() ([]string, error) { return nil, nil }

func (f *schedFakeDownloader) GetType() downloader.DownloaderType { return f.dlType }

func (f *schedFakeDownloader) GetName() string { return f.name }

func (f *schedFakeDownloader) IsHealthy() bool { return f.healthy }

func (f *schedFakeDownloader) Close() error { f.closeCount++; return nil }

func (f *schedFakeDownloader) AddTorrent(_ []byte, _, _ string) error { return nil }

func (f *schedFakeDownloader) AddTorrentWithPath(_ []byte, _, _, _ string) error {
	return nil
}

func (f *schedFakeDownloader) CheckTorrentExists(_ string) (bool, error) { return false, nil }

func (f *schedFakeDownloader) GetDiskSpace(_ context.Context) (int64, error) {
	return f.diskInfo.FreeSpace, nil
}

func (f *schedFakeDownloader) CanAddTorrent(_ context.Context, _ int64) (bool, error) {
	return true, nil
}

func (f *schedFakeDownloader) ProcessSingleTorrentFile(_ context.Context, _, _, _ string) error {
	return nil
}

// registerFakeDownloader wires a fake into a DownloaderManager through the real
// factory/config path so ListDownloaders()/GetDownloader() return it, mirroring
// production usage. isDefault makes it the default downloader.
func registerFakeDownloader(t *testing.T, dm *downloader.DownloaderManager, fake *schedFakeDownloader, isDefault bool) {
	t.Helper()
	dm.RegisterFactory(downloader.DownloaderQBittorrent, func(_ downloader.DownloaderConfig, name string) (downloader.Downloader, error) {
		fake.name = name
		return fake, nil
	})
	require.NoError(t, dm.RegisterConfig(fake.name, downloader.NewGenericConfig(
		downloader.DownloaderQBittorrent, "http://localhost:8080", "u", "p", true,
	), isDefault))
}

// newTestFreeEndMonitor 建测试用的免费结束监控器，测试结束时停掉它预约的计时器、等已经开始的处理做完（比关库的 Cleanup 先执行）。
// 不停的话，预约在几分钟后的计时器会在后面的测试里触发：读已经关掉的库，和那个测试同时改全局的日志、数据库（#1083 CI 的 DATA RACE）。
func newTestFreeEndMonitor(t *testing.T, db *gorm.DB, dm *downloader.DownloaderManager) *FreeEndMonitor {
	t.Helper()
	m := NewFreeEndMonitor(db, dm)
	t.Cleanup(func() {
		m.stopTimers()
		m.wg.Wait()
	})
	return m
}

// 模拟重启时的到期暂停、进度查询同时访问同一台下载器。快照在暂停以后仍应保持读取时的状态。
func TestSchedFakeDownloaderConcurrentPause(t *testing.T) {
	dl := newSchedFakeDownloader("qb")
	task := downloader.Torrent{ID: "due", InfoHash: "hash", State: downloader.TorrentDownloading}
	dl.torrentByID[task.ID] = task
	dl.torrents = []downloader.Torrent{task}
	all, err := dl.GetAllTorrents()
	require.NoError(t, err)
	by, err := dl.GetTorrentsBy(downloader.TorrentFilter{})
	require.NoError(t, err)
	start := make(chan struct{})
	paused := make(chan error, 1)
	go func() { <-start; paused <- dl.PauseTorrent(task.ID) }()
	close(start)
	_, err = dl.GetTorrent(task.ID)
	require.NoError(t, err)
	require.NoError(t, <-paused)
	after, err := dl.GetTorrent(task.ID)
	require.NoError(t, err)
	require.Equal(t, downloader.TorrentPaused, after.State)
	require.Equal(t, downloader.TorrentDownloading, all[0].State)
	require.Equal(t, downloader.TorrentDownloading, by[0].State)
}
