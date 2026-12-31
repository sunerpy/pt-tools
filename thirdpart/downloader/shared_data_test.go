package downloader

import (
	"errors"
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
)

// 辅种与原种子共用同一份数据：删其中一个时不能连数据一起删，否则另一个就坏了。
func TestDataSharing(t *testing.T) {
	orig := Torrent{InfoHash: "A", Name: "Movie", SavePath: "/data", ContentPath: "/data/Movie"}
	reseed := Torrent{InfoHash: "B", Name: "Movie", SavePath: "/data/", ContentPath: "/data/Movie/"}
	other := Torrent{InfoHash: "C", Name: "Other", SavePath: "/data", ContentPath: "/data/Other"}
	noPath := Torrent{InfoHash: "E", Name: "Show", SavePath: "/tv"}
	sameNoPath := Torrent{InfoHash: "F", Name: "Show", SavePath: "/tv/"}
	win := Torrent{InfoHash: "G", ContentPath: `D:\PT\Movie`}
	winSame := Torrent{InfoHash: "H", ContentPath: `d:/pt/movie`}
	s := NewDataSharing([]Torrent{orig, reseed, other, noPath, sameNoPath, win, winSame}, nil)

	assert.True(t, s.Shares(orig, nil), "同一个内容路径")
	assert.Equal(t, []Torrent{reseed}, s.Sharers(orig))
	assert.False(t, s.Shares(other, nil))
	assert.True(t, s.Shares(noPath, nil), "没有内容路径时按保存路径 + 名称")
	assert.True(t, s.Shares(win, nil), "Windows 路径分隔符、大小写不同")
	assert.False(t, s.Shares(orig, map[string]bool{"b": true}), "同一批一起删的不算")
	assert.False(t, NewDataSharing([]Torrent{orig, {InfoHash: "a", ContentPath: "/data/Movie"}}, nil).Shares(orig, nil), "只有自己（hash 大小写不同）")
	assert.False(t, s.Shares(Torrent{InfoHash: "Z"}, nil), "没有路径时说不清，不拦")

	// 没有 hash 时按 ID 认
	x := Torrent{ID: "1", ContentPath: "/m/X"}
	y := Torrent{ID: "2", ContentPath: "/m/X"}
	assert.True(t, NewDataSharing([]Torrent{x, y}, nil).Shares(x, nil))
	assert.False(t, NewDataSharing([]Torrent{x, y}, nil).Shares(x, map[string]bool{TorrentKey(y): true}))
	assert.Equal(t, "a", TorrentKey(Torrent{ID: "1", InfoHash: " A "}))
	assert.Equal(t, "id:1", TorrentKey(x))
}

// qBittorrent 不建子文件夹的多文件种子：内容路径就是保存路径，同一目录下的种子按文件判断。
func TestDataSharingFlat(t *testing.T) {
	pack := Torrent{ID: "p", InfoHash: "p", Name: "Pack", SavePath: "/data", ContentPath: "/data", TotalSize: 30}
	packReseed := Torrent{ID: "pr", InfoHash: "pr", Name: "Pack", SavePath: "/data/", ContentPath: "/data/", TotalSize: 30}
	unrelated := Torrent{ID: "u", InfoHash: "u", Name: "Other", SavePath: "/data", ContentPath: "/data", TotalSize: 30}
	partial := Torrent{ID: "b", InfoHash: "b", Name: "Part", SavePath: "/data", ContentPath: "/data", TotalSize: 20}
	single := Torrent{ID: "s", InfoHash: "s", Name: "a.mkv", SavePath: "/data", ContentPath: "/data/a.mkv", TotalSize: 20}
	files := map[string][]TorrentFile{
		"p":  {{Name: "a.mkv", Size: 20}, {Name: "a.srt", Size: 10}},
		"pr": {{Name: "a.mkv", Size: 20}, {Name: "a.srt", Size: 10}},
		"u":  {{Name: "x.mkv", Size: 30}},
		"b":  {{Name: "a.mkv", Size: 20}},
	}
	var calls []string
	lister := func(t Torrent) ([]TorrentFile, error) {
		calls = append(calls, t.ID)
		if fs, ok := files[t.ID]; ok {
			return fs, nil
		}
		return nil, errors.New("读不到")
	}
	s := NewDataSharing([]Torrent{pack, packReseed, unrelated, partial, single}, lister)
	assert.Equal(t, []Torrent{packReseed, partial}, s.Sharers(pack), "文件相同或有重叠的算；同目录文件不同的不算")
	assert.False(t, s.Shares(unrelated, nil), "同目录、文件不同")
	assert.True(t, s.Shares(partial, map[string]bool{"pr": true}), "只有部分文件相同也算共用")
	assert.False(t, s.Shares(single, nil), "单文件种子的数据路径不同")
	n := len(calls)
	s.Shares(pack, nil)
	assert.Len(t, calls, n, "文件列表读一次就记住")

	// 读不到文件列表：当作共用，宁可留下数据
	ghost := Torrent{ID: "g", InfoHash: "g", Name: "Ghost", SavePath: "/data", ContentPath: "/data", TotalSize: 30}
	s2 := NewDataSharing([]Torrent{pack, ghost}, lister)
	assert.True(t, s2.Shares(pack, nil))
	assert.True(t, NewDataSharing([]Torrent{pack, unrelated}, nil).Shares(pack, nil), "没有 files 时也当作共用")

	// Check 把读不到文件列表的分开：确认共用的、按共用算的；Sharers 两种都有，按下载器列出的顺序
	s3 := NewDataSharing([]Torrent{ghost, pack, unrelated, packReseed}, lister)
	shared, unsure := s3.Check(pack)
	assert.Equal(t, []Torrent{packReseed}, shared)
	assert.Equal(t, []Torrent{ghost}, unsure)
	assert.Equal(t, []Torrent{ghost, packReseed}, s3.Sharers(pack))
	shared, unsure = s3.Check(single)
	assert.Empty(t, shared)
	assert.Empty(t, unsure)
}

// Covers：t 下完了的文件 o 也都下完了才算；文件多的、少的、o 没选的、读不到的都不算。
func TestDataSharingCovers(t *testing.T) {
	small := Torrent{ID: "s", InfoHash: "s", SavePath: "/data", ContentPath: "/data/Show"}
	big := Torrent{ID: "b", InfoHash: "b", SavePath: "/data", ContentPath: "/data/Show"}
	same := Torrent{ID: "m", InfoHash: "m", SavePath: "/data/", ContentPath: "/data/Show"}
	ghost := Torrent{ID: "g", InfoHash: "g", SavePath: "/data", ContentPath: "/data/Show"}
	picked := Torrent{ID: "p", InfoHash: "p", SavePath: "/data", ContentPath: "/data/Show"}
	files := map[string][]TorrentFile{
		"s": {{Name: "Show/E01.mkv", Progress: 1}},
		"b": {{Name: "Show/E01.mkv", Progress: 1}, {Name: "Show/E02.mkv", Progress: 1}},
		"m": {{Name: "Show/E01.mkv", Progress: 1}},
		// 季包只选了 E01，E02 没下（进度 0）
		"p": {{Name: "Show/E01.mkv", Progress: 1}, {Name: "Show/E02.mkv"}},
	}
	s := NewDataSharing([]Torrent{small, big, same, ghost}, func(t Torrent) ([]TorrentFile, error) {
		if fs, ok := files[t.ID]; ok {
			return fs, nil
		}
		return nil, errors.New("读不到")
	})
	assert.True(t, s.Covers(big, small), "大的包含小的")
	assert.False(t, s.Covers(small, big), "小的不包含大的：E02 不在里面")
	assert.True(t, s.Covers(same, small), "文件一样（保存路径末尾的斜杠不同）")
	assert.False(t, s.Covers(ghost, small), "读不到文件列表")
	assert.False(t, s.Covers(small, ghost))
	assert.False(t, s.Covers(picked, big), "E02 在 picked 的列表里，但它没下")
	assert.True(t, s.Covers(big, picked), "picked 没下的文件不算它有")
	assert.True(t, s.Covers(picked, small))
	assert.True(t, s.Covers(small, picked), "picked 自己没下的文件不用别人有")
}

// 按数据路径建索引：每次只比同一路径的种子，路径不同的不读文件列表（#974 评审：全部种子两两比较太慢）。
func TestDataSharingIndex(t *testing.T) {
	var all []Torrent
	for i := range 2000 {
		all = append(all, Torrent{InfoHash: fmt.Sprintf("%040d", i), Name: "M", ContentPath: fmt.Sprintf("/d/M%d", i/2)})
	}
	calls := 0
	s := NewDataSharing(all, func(Torrent) ([]TorrentFile, error) { calls++; return nil, nil })
	for _, tt := range all {
		got := s.Sharers(tt)
		if assert.Len(t, got, 1) {
			assert.Equal(t, DataPath(tt), DataPath(got[0]))
		}
	}
	assert.Zero(t, calls, "都有自己的文件夹：不读文件列表")
}

// WithTorrents 换成重新读到的种子列表，沿用已经读到的文件列表：后来加进来的种子照样算，读过的不再读。
func TestDataSharingWithTorrents(t *testing.T) {
	pack := Torrent{ID: "p", InfoHash: "p", SavePath: "/data", ContentPath: "/data"}
	unrelated := Torrent{ID: "u", InfoHash: "u", SavePath: "/data", ContentPath: "/data"}
	late := Torrent{ID: "l", InfoHash: "l", SavePath: "/data", ContentPath: "/data"}
	files := map[string][]TorrentFile{
		"p": {{Name: "a.mkv"}}, "u": {{Name: "x.mkv"}}, "l": {{Name: "a.mkv"}},
	}
	calls := map[string]int{}
	lister := func(t Torrent) ([]TorrentFile, error) { calls[t.ID]++; return files[t.ID], nil }
	s := NewDataSharing([]Torrent{pack, unrelated}, lister)
	assert.False(t, s.Shares(pack, nil))

	again := s.WithTorrents([]Torrent{pack, unrelated, late})
	assert.Equal(t, []Torrent{late}, again.Sharers(pack), "后来加进来的种子也算")
	assert.Equal(t, map[string]int{"p": 1, "u": 1, "l": 1}, calls, "读过的不再读")
	assert.False(t, s.WithTorrents([]Torrent{pack}).Shares(pack, nil), "别的种子不在了就不算")
}

func TestKeepSharedData(t *testing.T) {
	a := Torrent{InfoHash: "A", ContentPath: "/d/Movie"}
	b := Torrent{InfoHash: "B", ContentPath: "/d/Movie"}
	c := Torrent{InfoHash: "C", ContentPath: "/d/Other"}
	s := NewDataSharing([]Torrent{a, b, c}, nil)
	withData, keep := s.KeepSharedData([]Torrent{a, c})
	assert.Equal(t, []Torrent{c}, withData)
	assert.Equal(t, []Torrent{a}, keep, "b 还用着 a 的数据")
	withData, keep = s.KeepSharedData([]Torrent{a, b})
	assert.Len(t, withData, 2, "两个一起删：数据可以一起删")
	assert.Empty(t, keep)
}

// 改一个种子的保存路径会把它的文件挪走：只有用着同一个文件的种子会坏。分集种子都放在同名的整季文件夹里时，数据路径相同、
// 文件各是各的，挪一个不碍别的；辅种与原种子文件相同，挪了就坏。读不到文件列表时按会坏算。
func TestDataSharingFileSharers(t *testing.T) {
	ep1 := Torrent{ID: "e1", InfoHash: "e1", Name: "Show.S01", SavePath: "/tmp/brush", ContentPath: "/tmp/brush/Show.S01"}
	ep2 := Torrent{ID: "e2", InfoHash: "e2", Name: "Show.S01", SavePath: "/tmp/brush", ContentPath: "/tmp/brush/Show.S01"}
	reseed := Torrent{ID: "r1", InfoHash: "r1", Name: "Show.S01", SavePath: "/tmp/brush/", ContentPath: "/tmp/brush/Show.S01/"}
	ghost := Torrent{ID: "g", InfoHash: "g", Name: "Show.S01", SavePath: "/tmp/brush", ContentPath: "/tmp/brush/Show.S01"}
	elsewhere := Torrent{ID: "x", InfoHash: "x", Name: "Show.S01", SavePath: "/tv", ContentPath: "/tv/Show.S01"}
	files := map[string][]TorrentFile{
		"e1": {{Name: "Show.S01/Show.S01E01.mkv"}},
		"e2": {{Name: "Show.S01/Show.S01E02.mkv"}},
		"r1": {{Name: "Show.S01/Show.S01E01.mkv"}},
		"x":  {{Name: "Show.S01/Show.S01E01.mkv"}},
	}
	lister := func(t Torrent) ([]TorrentFile, error) {
		if fs, ok := files[t.ID]; ok {
			return fs, nil
		}
		return nil, errors.New("读不到")
	}

	s := NewDataSharing([]Torrent{ep1, ep2, elsewhere}, lister)
	assert.Equal(t, []Torrent{ep2}, s.Sharers(ep1), "Sharers 按数据路径算：同一个整季文件夹就算共用")
	assert.Empty(t, s.FileSharers(ep1), "文件各是各的：挪 E01 不碍 E02；别的目录里文件同名的不算")

	s = NewDataSharing([]Torrent{ep1, ep2, reseed}, lister)
	assert.Equal(t, []Torrent{reseed}, s.FileSharers(ep1), "辅种用着同一个文件")

	s = NewDataSharing([]Torrent{ep1, ghost}, lister)
	assert.Equal(t, []Torrent{ghost}, s.FileSharers(ep1), "读不到文件列表：按会坏算")
	assert.Equal(t, []Torrent{ep1}, NewDataSharing([]Torrent{ghost, ep1}, lister).FileSharers(ghost), "自己的文件列表读不到也一样")
	assert.Empty(t, NewDataSharing([]Torrent{ep1}, lister).FileSharers(ep1), "只有自己")
}

// 明确在跑的是下载、做种、排队；停着的与校验、出错、移动这些盖住暂停的状态都不算。
func TestRunning(t *testing.T) {
	for state, want := range map[TorrentState]bool{
		TorrentDownloading: true, TorrentSeeding: true, TorrentQueued: true,
		TorrentPaused: false, TorrentStopped: false, TorrentChecking: false, TorrentError: false, TorrentUnknown: false,
	} {
		assert.Equal(t, want, Running(Torrent{State: state}), string(state))
	}
}
