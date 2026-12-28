package web

import (
	"context"
	"fmt"
	"strings"

	"github.com/sunerpy/pt-tools/thirdpart/downloader"
)

// fakeDownloader is a full in-memory implementation of downloader.Downloader
// used by web tests to exercise handlers that iterate real torrents without a
// live client. Behaviour is configurable via the exported fields.
type fakeDownloader struct {
	name     string
	dlType   downloader.DownloaderType
	torrents []downloader.Torrent
	status   downloader.ClientStatus
	freSpace int64
	files    []downloader.TorrentFile
	trackers []downloader.TorrentTracker

	version      string
	versionErr   error
	versionCalls int

	statusErr      error
	freeSpaceErr   error
	listErr        error
	getErr         error
	pauseErr       error
	resumeErr      error
	onResume       func(id string) // 恢复成功前调用（测试在这里改记录，模拟恢复期间别处的写入）
	paused         []string        // PauseTorrent 收到的任务编号
	removeErr      error
	batchPauseErr  error
	batchResumeErr error
	batchRemoveErr error
	filesErr       error
	trackerErr     error
	addResult      downloader.AddTorrentResult
	addErr         error
	// statusBlock 不为空时 GetClientStatus 等它关掉才回（测请求结束时不再等）
	statusBlock chan struct{}
	// listBlock 不为空时 GetAllTorrents 等它关掉才回
	listBlock chan struct{}
	// removed 记下删种子的调用（"编号,编号 data=true"）
	removed []string
	// paths、pathsErr 是 GetClientPaths 回的（默认保存路径）
	paths    []string
	pathsErr error
	// labels、labelsErr 是 GetClientLabels 回的（qBittorrent 建好的分类）；labelsCalls 是调了几次
	labels      []string
	labelsErr   error
	labelsCalls int
	// onRemove 不为空时 RemoveTorrent 在回 removeErr 以前调它（模拟下载器删掉种子与数据）
	onRemove func(id string, removeData bool)
	// onAdd 不为空时 AddTorrentEx、AddTorrentFileEx 在回 addResult、addErr 以前调它
	onAdd func()
}

func (f *fakeDownloader) Authenticate() error { return nil }
func (f *fakeDownloader) Ping() (bool, error) { return true, nil }
func (f *fakeDownloader) GetClientVersion() (string, error) {
	f.versionCalls++
	if f.version == "" && f.versionErr == nil {
		return "test", nil
	}
	return f.version, f.versionErr
}

func (f *fakeDownloader) GetClientStatus() (downloader.ClientStatus, error) {
	if f.statusBlock != nil {
		<-f.statusBlock
	}
	return f.status, f.statusErr
}

func (f *fakeDownloader) GetClientFreeSpace(_ context.Context) (int64, error) {
	return f.freSpace, f.freeSpaceErr
}

func (f *fakeDownloader) GetIncompletePendingBytes(_ context.Context) (int64, error) {
	return 0, nil
}

func (f *fakeDownloader) GetAllTorrents() ([]downloader.Torrent, error) {
	if f.listBlock != nil {
		<-f.listBlock
	}
	return f.torrents, f.listErr
}

func (f *fakeDownloader) GetTorrentsBy(_ downloader.TorrentFilter) ([]downloader.Torrent, error) {
	return f.torrents, f.listErr
}

func (f *fakeDownloader) GetTorrent(id string) (downloader.Torrent, error) {
	if f.getErr != nil {
		return downloader.Torrent{}, f.getErr
	}
	for _, t := range f.torrents {
		if t.ID == id {
			return t, nil
		}
	}
	return downloader.Torrent{ID: id, Name: "fake"}, nil
}

func (f *fakeDownloader) AddTorrentEx(_ string, _ downloader.AddTorrentOptions) (downloader.AddTorrentResult, error) {
	if f.onAdd != nil {
		f.onAdd()
	}
	return f.addResult, f.addErr
}

func (f *fakeDownloader) AddTorrentFileEx(_ []byte, _ downloader.AddTorrentOptions) (downloader.AddTorrentResult, error) {
	if f.onAdd != nil {
		f.onAdd()
	}
	return f.addResult, f.addErr
}

func (f *fakeDownloader) PauseTorrent(id string) error {
	f.paused = append(f.paused, id)
	return f.pauseErr
}

func (f *fakeDownloader) ResumeTorrent(id string) error {
	if f.onResume != nil && f.resumeErr == nil {
		f.onResume(id)
	}
	return f.resumeErr
}

func (f *fakeDownloader) RemoveTorrent(id string, removeData bool) error {
	if f.onRemove != nil && f.removeErr == nil {
		f.onRemove(id, removeData)
	}
	return f.removeErr
}

func (f *fakeDownloader) PauseTorrents(_ []string) error {
	if f.batchPauseErr != nil {
		return f.batchPauseErr
	}
	return f.pauseErr
}

func (f *fakeDownloader) ResumeTorrents(_ []string) error {
	if f.batchResumeErr != nil {
		return f.batchResumeErr
	}
	return f.resumeErr
}

func (f *fakeDownloader) RemoveTorrents(ids []string, data bool) error {
	if f.batchRemoveErr != nil {
		return f.batchRemoveErr
	}
	if f.removeErr == nil {
		f.removed = append(f.removed, fmt.Sprintf("%s data=%t", strings.Join(ids, ","), data))
	}
	return f.removeErr
}
func (f *fakeDownloader) SetTorrentCategory(_, _ string) error { return nil }
func (f *fakeDownloader) SetTorrentTags(_, _ string) error     { return nil }
func (f *fakeDownloader) SetTorrentSavePath(_, _ string) error { return nil }
func (f *fakeDownloader) RecheckTorrent(_ string) error        { return nil }

func (f *fakeDownloader) GetTorrentFiles(_ string) ([]downloader.TorrentFile, error) {
	return f.files, f.filesErr
}

func (f *fakeDownloader) GetTorrentTrackers(_ string) ([]downloader.TorrentTracker, error) {
	return f.trackers, f.trackerErr
}

func (f *fakeDownloader) GetDiskInfo() (downloader.DiskInfo, error) {
	return downloader.DiskInfo{}, nil
}

func (f *fakeDownloader) GetSpeedLimit() (downloader.SpeedLimit, error) {
	return downloader.SpeedLimit{}, nil
}
func (f *fakeDownloader) SetSpeedLimit(_ downloader.SpeedLimit) error { return nil }
func (f *fakeDownloader) GetClientPaths() ([]string, error)           { return f.paths, f.pathsErr }
func (f *fakeDownloader) GetClientLabels() ([]string, error) {
	f.labelsCalls++
	return f.labels, f.labelsErr
}
func (f *fakeDownloader) GetType() downloader.DownloaderType     { return f.dlType }
func (f *fakeDownloader) GetName() string                        { return f.name }
func (f *fakeDownloader) IsHealthy() bool                        { return true }
func (f *fakeDownloader) Close() error                           { return nil }
func (f *fakeDownloader) AddTorrent(_ []byte, _, _ string) error { return nil }
func (f *fakeDownloader) AddTorrentWithPath(_ []byte, _, _, _ string) error {
	return nil
}
func (f *fakeDownloader) CheckTorrentExists(_ string) (bool, error) { return false, nil }
func (f *fakeDownloader) GetDiskSpace(_ context.Context) (int64, error) {
	return f.freSpace, nil
}

func (f *fakeDownloader) CanAddTorrent(_ context.Context, _ int64) (bool, error) {
	return true, nil
}

func (f *fakeDownloader) ProcessSingleTorrentFile(_ context.Context, _, _, _ string) error {
	return nil
}
