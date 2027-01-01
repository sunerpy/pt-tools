//go:build linux

package organize

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"sort"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/sunerpy/pt-tools/internal/media/hardlink"
	"github.com/sunerpy/pt-tools/models"
	"github.com/sunerpy/pt-tools/thirdpart/downloader"
)

func TestUnmappedLinkScanChecksFilesAfterRename(t *testing.T) {
	for _, tc := range []struct {
		name, display string
		files         []downloader.TorrentFile
		hit, blocked  bool
	}{
		{"原名", "e01.mkv", []downloader.TorrentFile{{Name: "e01.mkv", Size: 2 << 20}}, true, false},
		{"改名", "改过显示名", []downloader.TorrentFile{{Name: "S01\\e01.mkv", Size: 2 << 20}}, true, false},
		{"同名不同大小", "改过显示名", []downloader.TorrentFile{{Name: "S01/e01.mkv", Size: 3 << 20}}, false, false},
		{"文件名不同", "改过显示名", []downloader.TorrentFile{{Name: "e02.mkv", Size: 2 << 20}}, false, false},
		{"空文件表", "改过显示名", nil, false, true},
		{"文件名缺失", "改过显示名", []downloader.TorrentFile{{Size: 2 << 20}}, false, true},
		{"同名缺大小", "改过显示名", []downloader.TorrentFile{{Name: "e01.mkv"}}, false, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := newEnv(t)
			e.addTorrent("aaaa", "A", map[string]int{"A/e01.mkv": 2}, nil)
			main := filepath.Join(e.dlDir, "A", "e01.mkv")
			copyPath := filepath.Join(e.dlDir, "other", "e01.mkv")
			e.link(main, copyPath)
			e.putTorrent(downloader.Torrent{ID: "xxxx", InfoHash: "xxxx", Name: tc.display, SavePath: filepath.Join(e.root, "unmounted")}, tc.files...)
			e.svc.Start()
			t.Cleanup(e.svc.Stop)
			scan, err := e.svc.StartLinkScan(e.ctx, LinkScope{Key: "test", Torrents: []LinkTorrent{{DownloaderID: 1, Hash: "aaaa"}}})
			require.NoError(t, err)
			v := e.waitLink(scan.ID)
			require.Equal(t, LinkDone, v.Status, v.Error)
			chk, err := e.svc.PurgeCheck(e.ctx, v.ID)
			require.NoError(t, err)
			notes := strings.Join(v.Notes, "")
			if tc.hit {
				require.Len(t, v.Unknown, 1)
				assert.ElementsMatch(t, []string{main, copyPath}, v.Unknown[0].Paths)
				assert.Equal(t, v.Unknown, chk.Unknown)
				assert.NotContains(t, notes, "不影响")
			} else {
				assert.Empty(t, v.Unknown)
			}
			if tc.blocked {
				assert.NotContains(t, notes, "不影响")
				assert.Contains(t, strings.Join(v.Unreachable, ""), "文件列表")
				assert.NotEmpty(t, chk.Unreachable)
			} else {
				assert.Empty(t, v.Unreachable)
				if !tc.hit {
					assert.Contains(t, notes, "不影响这次删除")
				}
			}
			e.dl.remove("aaaa")
			res, err := e.svc.PurgeLinks(e.ctx, v.ID, nil)
			require.NoError(t, err)
			if tc.hit || tc.blocked {
				assert.False(t, stepOf(res, copyPath).OK)
				assert.FileExists(t, copyPath)
			} else {
				assert.True(t, stepOf(res, copyPath).OK)
				assert.NoFileExists(t, copyPath)
			}
		})
	}
}

func TestLinkScanShowsDisabledPaths(t *testing.T) {
	e := newEnv(t)
	e.addTorrent("aaaa", "A", map[string]int{"A/e01.mkv": 2}, nil)
	main := filepath.Join(e.dlDir, "A", "e01.mkv")
	zone := filepath.Join(e.dlDir, "qb9")
	held := filepath.Join(zone, "e01.mkv")
	other := filepath.Join(e.dlDir, "qb90", "e01.mkv")
	e.link(main, held)
	e.link(main, other)
	require.NoError(t, e.db.Create(&models.MediaPathMap{DownloaderID: 9, DownloaderPrefix: "/x", LocalPrefix: zone}).Error)
	require.NoError(t, e.db.Create(&models.DownloaderSetting{ID: 9, Name: "旧盒子", Type: "qbittorrent", Enabled: false}).Error)
	e.svc.Start()
	t.Cleanup(e.svc.Stop)
	scan, err := e.svc.StartLinkScan(e.ctx, LinkScope{Key: "test", Torrents: []LinkTorrent{{DownloaderID: 1, Hash: "aaaa"}}})
	require.NoError(t, err)
	v := e.waitLink(scan.ID)
	require.Equal(t, 2, v.ExtraLinks)
	var reply struct {
		Retained []RetainedPath `json:"retained_paths"`
	}
	raw, err := json.Marshal(v)
	require.NoError(t, err)
	require.NoError(t, json.Unmarshal(raw, &reply))
	require.Len(t, reply.Retained, 1)
	assert.Equal(t, held, reply.Retained[0].Path)
	assert.Contains(t, reply.Retained[0].Reason, "停用")
	e.dl.remove("aaaa")
	res, err := e.svc.PurgeLinks(e.ctx, v.ID, nil)
	require.NoError(t, err)
	assert.True(t, stepOf(res, held).Skipped)
	assert.True(t, stepOf(res, other).OK)
	assert.FileExists(t, held)
	assert.NoFileExists(t, other)
}

type unmappedDLProbe struct {
	downloader.Downloader
	reads atomic.Int32
	files func(id string) ([]downloader.TorrentFile, error)
}

func (d *unmappedDLProbe) GetAllTorrents() ([]downloader.Torrent, error) {
	all, err := d.Downloader.GetAllTorrents()
	sort.Slice(all, func(i, j int) bool { return all[i].ID < all[j].ID })
	return all, err
}

func (d *unmappedDLProbe) GetTorrentFiles(id string) ([]downloader.TorrentFile, error) {
	if id == "aaaa" {
		return d.Downloader.GetTorrentFiles(id)
	}
	d.reads.Add(1)
	if d.files != nil {
		return d.files(id)
	}
	return []downloader.TorrentFile{{Name: "different.mkv", Size: 2 << 20}}, nil
}

type unmappedClients struct {
	*fakeDLs
	probe *unmappedDLProbe
}

func (c unmappedClients) Get(context.Context, uint) (downloader.Downloader, models.DownloaderSetting, error) {
	return c.probe, c.setting, nil
}

type cancelOnConnect struct {
	*fakeDLs
	cancel context.CancelFunc
}

func (c cancelOnConnect) Get(ctx context.Context, id uint) (downloader.Downloader, models.DownloaderSetting, error) {
	c.cancel()
	return c.fakeDLs.Get(ctx, id)
}

func TestLinkDetectStopsBeforeListing(t *testing.T) {
	e := newEnv(t)
	e.addTorrent("aaaa", "A", map[string]int{"A/e01.mkv": 2}, nil)
	main := filepath.Join(e.dlDir, "A", "e01.mkv")
	targets, problems := hardlink.Inspect([]hardlink.Source{{Path: main, Kind: hardlink.SourceTorrent}})
	require.Empty(t, problems)
	ctx, cancel := context.WithCancel(e.ctx)
	defer cancel()
	e.svc.cfg.Downloaders = cancelOnConnect{e.dls, cancel}
	e.dl.listErr = errors.New("不该调用 GetAllTorrents")
	v := e.svc.detectLinked(ctx, targets, nil)
	assert.Contains(t, strings.Join(v.unreachable, ""), "取消")
	assert.NotContains(t, strings.Join(v.unreachable, ""), "读不到下载器")
}

// 现场有 448 个路径不可见的候选。最后一个种子如果在第二批里才发现，三次核对都要看到它当时的文件列表。
func TestLinkScanRechecksAll448Candidates(t *testing.T) {
	e := newEnv(t)
	e.addTorrent("aaaa", "A", map[string]int{"A/e01.mkv": 2}, nil)
	main := filepath.Join(e.dlDir, "A", "e01.mkv")
	extra := filepath.Join(e.dlDir, "copy", "e01.mkv")
	e.link(main, extra)
	for i := range 448 {
		id := fmt.Sprintf("u%03d", i)
		e.putTorrent(downloader.Torrent{ID: id, InfoHash: id, Name: "改名", SavePath: "/outside", ContentPath: filepath.Join(e.root, "unmounted", id)})
	}
	probe := &unmappedDLProbe{Downloader: e.dl}
	e.svc.cfg.Downloaders = unmappedClients{e.dls, probe}
	e.svc.Start()
	t.Cleanup(e.svc.Stop)
	scan, err := e.svc.StartLinkScan(e.ctx, LinkScope{Key: "test", Torrents: []LinkTorrent{{DownloaderID: 1, Hash: "aaaa"}}})
	require.NoError(t, err)
	v := e.waitLink(scan.ID)
	require.Equal(t, LinkDone, v.Status, v.Error)
	require.Empty(t, v.Unreachable)
	require.Empty(t, v.Unknown)
	assert.Contains(t, strings.Join(v.Notes, ""), "448 个")
	assert.EqualValues(t, 448, probe.reads.Load())

	// 查找后才出现的同名同大小种子要保留。使用顺序固定的下载器，保证命中在第二批。
	probe.files = func(id string) ([]downloader.TorrentFile, error) {
		name := "different.mkv"
		if id == "u447" {
			name = "S01/e01.mkv"
		}
		return []downloader.TorrentFile{{Name: name, Size: 2 << 20}}, nil
	}
	check, err := e.svc.PurgeCheck(e.ctx, v.ID)
	require.NoError(t, err)
	require.Empty(t, check.Unreachable)
	require.Len(t, check.Unknown, 1)
	assert.ElementsMatch(t, []string{main, extra}, check.Unknown[0].Paths)
	assert.EqualValues(t, 2*448, probe.reads.Load())

	// 下载器删除后再读不到最后一个种子的文件表时，其他位置的链接也不能删。
	e.dl.remove("aaaa")
	probe.files = func(id string) ([]downloader.TorrentFile, error) {
		if id == "u447" {
			return nil, errors.New("private-path")
		}
		return []downloader.TorrentFile{{Name: "different.mkv", Size: 2 << 20}}, nil
	}
	res, err := e.svc.PurgeLinks(e.ctx, v.ID, nil)
	require.NoError(t, err)
	assert.EqualValues(t, 3*448, probe.reads.Load())
	assert.Contains(t, stepOf(res, extra).Message, "读取失败 1 个")
	assert.NotContains(t, stepOf(res, extra).Message, "private-path")
	assert.FileExists(t, extra)
}

func TestUnmappedLinkScanChecksLimits(t *testing.T) {
	e := newEnv(t)
	e.addTorrent("aaaa", "A", map[string]int{"A/e01.mkv": 2}, nil)
	main := filepath.Join(e.dlDir, "A", "e01.mkv")
	targets, problems := hardlink.Inspect([]hardlink.Source{{Path: main, Kind: hardlink.SourceTorrent}})
	require.Empty(t, problems)
	unmounted := filepath.Join(e.root, "unmounted")
	for i := range 300 {
		id := fmt.Sprintf("u%d", i)
		e.putTorrent(downloader.Torrent{ID: id, InfoHash: id, Name: "改名", SavePath: unmounted})
	}
	probe := &unmappedDLProbe{Downloader: e.dl, files: func(id string) ([]downloader.TorrentFile, error) {
		switch id {
		case "u0":
			return nil, errors.New("private-path")
		case "u1":
			return nil, nil
		}
		return []downloader.TorrentFile{{Name: "different.mkv", Size: 2 << 20}}, nil
	}}
	e.svc.cfg.Downloaders = unmappedClients{e.dls, probe}
	skip := map[string]bool{TorrentUseKey(1, "aaaa"): true}
	v := e.svc.detectLinked(e.ctx, targets, skip)
	assert.EqualValues(t, 256, probe.reads.Load(), "未映射的文件表无法核对时，不再启动下一批")
	msg := strings.Join(v.unreachable, "")
	for _, part := range []string{"46 个种子的文件列表未核实", "读取失败 1 个", "信息不完整 1 个", "未读取 44 个", "目录挂载", "路径映射"} {
		assert.Contains(t, msg, part)
	}
	assert.NotContains(t, msg, "private-path")
	assert.NotContains(t, strings.Join(v.notes, ""), "不影响")
	// 串行下载器取消时不能再发第二个请求。
	e.dls.setting.Type = "transmission"
	ctx, cancel := context.WithCancel(e.ctx)
	defer cancel()
	probe.reads.Store(0)
	probe.files = func(string) ([]downloader.TorrentFile, error) {
		cancel()
		return nil, ctx.Err()
	}
	v = e.svc.detectLinked(ctx, targets, skip)
	assert.EqualValues(t, 1, probe.reads.Load())
	assert.Contains(t, strings.Join(v.unreachable, ""), "取消")
}

// 关联种子扫描读到下载器，后面的停用目录核对读不到时不能当作没有停用目录。
type failingZoneLookup struct {
	*fakeDLs
	reads int
}

func (d *failingZoneLookup) List(ctx context.Context) ([]models.DownloaderSetting, error) {
	d.reads++
	if d.reads%2 == 0 {
		return nil, assert.AnError
	}
	return d.fakeDLs.List(ctx)
}

func TestLinkScanZoneReadFailureBlocksPurge(t *testing.T) {
	e := newEnv(t)
	e.addTorrent("aaaa", "A", map[string]int{"A/e01.mkv": 2}, nil)
	main := filepath.Join(e.dlDir, "A", "e01.mkv")
	extra := filepath.Join(e.dlDir, "extra", "e01.mkv")
	e.link(main, extra)
	e.svc.Start()
	t.Cleanup(e.svc.Stop)
	scan, err := e.svc.StartLinkScan(e.ctx, LinkScope{Key: "test", Torrents: []LinkTorrent{{DownloaderID: 1, Hash: "aaaa"}}})
	require.NoError(t, err)
	v := e.waitLink(scan.ID)
	e.svc.cfg.Downloaders = &failingZoneLookup{fakeDLs: e.dls}
	chk, err := e.svc.PurgeCheck(e.ctx, v.ID)
	require.NoError(t, err)
	assert.NotEmpty(t, chk.Unreachable)
	res, err := e.svc.PurgeLinks(e.ctx, v.ID, nil)
	require.NoError(t, err)
	assert.False(t, stepOf(res, extra).OK)
	assert.FileExists(t, extra)
}

// 下载器没有给出内容路径时，保存目录是实际定位依据，显示名称可能改成任意文字。
func TestLinkDetectRenamedWithoutContentPath(t *testing.T) {
	for _, mode := range []string{"路径映射", "同机可见", "同机已存在重名目录", "无关路径同名文件"} {
		t.Run(mode, func(t *testing.T) {
			e := newEnv(t)
			e.addTorrent("aaaa", "A", map[string]int{"A/e01.mkv": 2}, nil)
			main := filepath.Join(e.dlDir, "A", "e01.mkv")
			other := filepath.Join(e.dlDir, "copy", "e01.mkv")
			e.link(main, other)
			save, name := "/downloads", "改名"
			if mode != "路径映射" {
				save = e.dlDir
			}
			if mode == "同机已存在重名目录" {
				name = "copy"
			}
			rel := "A/e01.mkv"
			if mode == "无关路径同名文件" {
				rel = "B/e01.mkv"
				e.addTorrent("bbbb", "B", map[string]int{rel: 2}, nil)
				e.dl.remove("bbbb")
			}
			e.putTorrent(downloader.Torrent{ID: "use", InfoHash: "use", Name: name, SavePath: save}, downloader.TorrentFile{Name: rel, Size: 2 << 20})
			e.svc.Start()
			t.Cleanup(e.svc.Stop)
			scan, err := e.svc.StartLinkScan(e.ctx, LinkScope{Key: "test", Torrents: []LinkTorrent{{DownloaderID: 1, Hash: "aaaa"}}})
			require.NoError(t, err)
			view := e.waitLink(scan.ID)
			require.Equal(t, LinkDone, view.Status)
			assert.Empty(t, view.Unknown)
			assert.Empty(t, view.Unreachable)
			if mode == "无关路径同名文件" {
				assert.Empty(t, view.Linked)
				return
			}
			require.Len(t, view.Linked, 1)
			assert.Equal(t, []string{main}, view.Linked[0].Paths, "同名硬链接是独立的目录项")
			check, err := e.svc.PurgeCheck(e.ctx, view.ID)
			require.NoError(t, err)
			assert.Equal(t, []string{main}, check.Uses[TorrentUseKey(1, "use")])
			assert.Empty(t, check.Retained[other])
		})
	}
}

func TestLinkDetectMissingContentPathBounded(t *testing.T) {
	e := newEnv(t)
	e.addTorrent("aaaa", "A", map[string]int{"A/e01.mkv": 2}, nil)
	main := filepath.Join(e.dlDir, "A", "e01.mkv")
	targets, problems := hardlink.Inspect([]hardlink.Source{{Path: main, Kind: hardlink.SourceTorrent}})
	require.Empty(t, problems)
	probe := &unmappedDLProbe{Downloader: e.dl}
	e.svc.cfg.Downloaders = unmappedClients{e.dls, probe}
	skip := map[string]bool{TorrentUseKey(1, "aaaa"): true}
	for i := range 300 {
		id := fmt.Sprintf("out%d", i)
		e.putTorrent(downloader.Torrent{ID: id, InfoHash: id, Name: "改名", SavePath: "/downloads/unrelated"})
		id = fmt.Sprintf("explicit%d", i)
		e.putTorrent(downloader.Torrent{ID: id, InfoHash: id, Name: id, SavePath: "/downloads", ContentPath: "/downloads/unrelated/" + id})
	}
	v := e.svc.detectLinked(e.ctx, targets, skip)
	assert.Empty(t, v.unreachable)
	assert.Zero(t, probe.reads.Load(), "保存目录不相交或已有独立内容路径时不用列文件")
	for i := range 300 {
		id := fmt.Sprintf("candidate%d", i)
		e.putTorrent(downloader.Torrent{ID: id, InfoHash: id, Name: "改名", SavePath: "/downloads"})
	}
	v = e.svc.detectLinked(e.ctx, targets, skip)
	assert.EqualValues(t, 300, probe.reads.Load())
	assert.Empty(t, v.unreachable)
	// qB 同时最多四个请求。全部在途时取消，必须等已发出的请求结束，不能再发新的。
	ctx, cancel := context.WithTimeout(e.ctx, 2*time.Second)
	defer cancel()
	probe.reads.Store(0)
	var active atomic.Int32
	probe.files = func(string) ([]downloader.TorrentFile, error) {
		if active.Add(1) == 4 {
			cancel()
		}
		defer active.Add(-1)
		<-ctx.Done()
		return nil, ctx.Err()
	}
	v = e.svc.detectLinked(ctx, targets, skip)
	assert.EqualValues(t, 4, probe.reads.Load())
	assert.Zero(t, active.Load())
	assert.Contains(t, strings.Join(v.unreachable, ""), "取消")
	assert.NotContains(t, strings.Join(v.notes, ""), "不影响")

	// 请求已经超时，连第一批也不能再发。
	probe.reads.Store(0)
	expired, stop := context.WithDeadline(e.ctx, time.Unix(0, 0))
	defer stop()
	v = e.svc.detectLinked(expired, targets, skip)
	assert.Zero(t, probe.reads.Load())
	assert.Contains(t, strings.Join(v.unreachable, ""), "超时")
}

func TestLinkDetectWithoutContentPathBoundaries(t *testing.T) {
	e := newEnv(t)
	e.addTorrent("aaaa", "A", map[string]int{"A/e01.mkv": 2}, nil)
	main := filepath.Join(e.dlDir, "A", "e01.mkv")
	targets, problems := hardlink.Inspect([]hardlink.Source{{Path: main, Kind: hardlink.SourceTorrent}})
	require.Empty(t, problems)
	skip := map[string]bool{TorrentUseKey(1, "aaaa"): true}
	add := func(save, name string) linkDetect {
		e.putTorrent(downloader.Torrent{ID: "use", InfoHash: "use", SavePath: save, Name: "改名"}, downloader.TorrentFile{Name: name, Size: 2 << 20})
		return e.svc.detectLinked(e.ctx, targets, skip)
	}
	assert.Len(t, add("", "A/e01.mkv").unknown, 1, "保存目录也没有时只能按文件名和大小判断")
	assert.Len(t, add("/downloads", "").unknown, 1, "文件名缺失时保留目录里的候选路径")
	// 下载目录和子目录有不同映射，子目录的映射更具体。
	require.NoError(t, e.db.Create(&models.MediaPathMap{DownloaderID: 1, DownloaderPrefix: "/base", LocalPrefix: e.tv}).Error)
	require.NoError(t, e.db.Create(&models.MediaPathMap{DownloaderID: 1, DownloaderPrefix: "/base/A", LocalPrefix: filepath.Dir(main)}).Error)
	assert.Len(t, add("/base", "A/e01.mkv").linked, 1)
}

// 调用者的 Done 已关闭，但内部超时 context 还没收到取消信号。
// 用 AfterFunc 推迟传播，稳定覆盖这个窗口，不靠调度器碰巧交错。
type delayedLinkCancel struct {
	context.Context
	release chan struct{}
}

func (delayedLinkCancel) Value(any) any { return nil }
func (c delayedLinkCancel) AfterFunc(f func()) func() bool {
	return context.AfterFunc(c.Context, func() { <-c.release; f() })
}

func TestLinkDetectCancelBeforeTimeoutChild(t *testing.T) {
	e := newEnv(t)
	e.addTorrent("aaaa", "A", map[string]int{"A/e01.mkv": 2}, nil)
	targets, problems := hardlink.Inspect([]hardlink.Source{{Path: filepath.Join(e.dlDir, "A", "e01.mkv"), Kind: hardlink.SourceTorrent}})
	require.Empty(t, problems)
	probe := &unmappedDLProbe{Downloader: e.dl}
	e.svc.cfg.Downloaders = unmappedClients{e.dls, probe}
	for i := range 12 {
		id := fmt.Sprint(i)
		e.putTorrent(downloader.Torrent{ID: id, InfoHash: id, SavePath: "/downloads"})
	}
	parent, cancel := context.WithTimeout(e.ctx, 5*time.Second)
	defer cancel()
	ctx := delayedLinkCancel{Context: parent, release: make(chan struct{})}
	defer close(ctx.release)
	var active atomic.Int32
	probe.files = func(string) ([]downloader.TorrentFile, error) {
		if active.Add(1) == linkQbitWorkers {
			cancel()
		}
		defer active.Add(-1)
		<-parent.Done()
		return nil, parent.Err()
	}
	got := e.svc.detectLinked(ctx, targets, map[string]bool{TorrentUseKey(1, "aaaa"): true})
	assert.EqualValues(t, linkQbitWorkers, probe.reads.Load())
	assert.Zero(t, active.Load())
	assert.Contains(t, strings.Join(got.unreachable, ""), "取消")
	assert.NotContains(t, strings.Join(got.notes, ""), "不影响")
}
