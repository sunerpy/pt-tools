package downloader

import (
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestMediaSharingNestedWindows(t *testing.T) {
	pack := Torrent{ID: "pack", SavePath: "D:/TV", ContentPath: "D:/TV/Show/"}
	ep := Torrent{ID: "ep", SavePath: `d:\tv\show\season 1`, Name: "EP.mkv"}
	unrelated := Torrent{ID: "unrelated", ContentPath: `D:\TV\Showcase\EP.mkv`}
	files := map[string][]TorrentFile{
		pack.ID: {{Name: `Show\Season 1\ep.MKV`}},
		ep.ID:   {{Name: "EP.mkv"}},
	}
	calls := map[string]int{}
	read := func(t Torrent) ([]TorrentFile, error) {
		calls[t.ID]++
		return files[t.ID], nil
	}
	all := []Torrent{unrelated, pack, ep}
	assert.Empty(t, NewDataSharing(all, read).Sharers(pack), "保留非媒体调用方原有语义")
	s := NewMediaDataSharing(all, read)
	assert.Equal(t, []Torrent{ep}, s.Sharers(pack))
	assert.Equal(t, []Torrent{pack}, s.Sharers(ep))
	assert.Equal(t, map[string]int{"pack": 1, "ep": 1}, calls, "只读相关文件列表一次")
	_, uncertain := NewMediaDataSharing(all, nil).Check(pack)
	assert.Equal(t, []Torrent{ep}, uncertain)
	assert.Empty(t, s.WithTorrents([]Torrent{pack}).Sharers(pack))
	assert.Equal(t, []Torrent{ep}, s.WithTorrents(all).Sharers(pack))
}

func TestMediaSharingNestedFiles(t *testing.T) {
	pack := Torrent{ID: "pack", SavePath: "/d", ContentPath: "/d/Show"}
	other := Torrent{ID: "other", SavePath: "/d", ContentPath: "/d/Show"}
	same := Torrent{ID: "same", SavePath: "/d/Show", ContentPath: "/d/Show/Season"}
	different := Torrent{ID: "different", SavePath: "/d/Show", ContentPath: "/d/Show/Season"}
	files := map[string][]TorrentFile{
		"pack":      {{Name: "Show/Season/E01.mkv"}},
		"same":      {{Name: "Season/E01.mkv"}},
		"different": {{Name: "Season/E02.mkv"}},
	}
	all := []Torrent{same, other, pack, different}
	calls := map[string]int{}
	s := NewMediaDataSharing(all, func(t Torrent) ([]TorrentFile, error) {
		calls[t.ID]++
		return files[t.ID], nil
	})
	shared, unsure := s.Check(pack)
	assert.Equal(t, []Torrent{same, other}, shared, "完全相同的内容路径照旧按共用处理，父子路径则看实际文件")
	assert.Empty(t, unsure)
	assert.Zero(t, calls[other.ID], "完全相同的非平铺路径不用读文件")
}

func TestMediaSharingNestedCandidates(t *testing.T) {
	// 一个平铺种子的内容路径恰好是所有种子的下载目录，不应逐个询问所有子种子的文件。
	pack := Torrent{ID: "pack", SavePath: "/d", ContentPath: "/d"}
	ep := Torrent{ID: "ep", SavePath: "/d", ContentPath: "/d/E01.mkv"}
	all := []Torrent{pack, ep}
	for i := range 2000 {
		name := fmt.Sprintf("Other%d", i)
		all = append(all, Torrent{ID: name, SavePath: "/d", ContentPath: "/d/" + name})
	}
	calls := map[string]int{}
	s := NewMediaDataSharing(all, func(q Torrent) ([]TorrentFile, error) {
		calls[q.ID]++
		if q.ID == pack.ID || q.ID == ep.ID {
			return []TorrentFile{{Name: "E01.mkv"}}, nil
		}
		return nil, nil
	})
	require.Equal(t, []Torrent{ep}, s.Sharers(pack))
	for _, other := range all[2:] {
		require.Empty(t, s.Sharers(other))
	}
	assert.Equal(t, map[string]int{"pack": 1, "ep": 1}, calls)
}

func TestMediaSharingNestedIncompleteList(t *testing.T) {
	pack := Torrent{ID: "pack", SavePath: "/d", ContentPath: "/d/Show"}
	ep := Torrent{ID: "ep", SavePath: "/d/Show", ContentPath: "/d/Show/E01.mkv"}
	s := NewMediaDataSharing([]Torrent{pack, ep}, func(q Torrent) ([]TorrentFile, error) {
		if q.ID == pack.ID {
			return []TorrentFile{{Name: "Show/E02.mkv"}, {Name: ""}}, nil
		}
		return []TorrentFile{{Name: "E01.mkv"}}, nil
	})
	_, unsure := s.Check(ep)
	assert.Equal(t, []Torrent{pack}, unsure, "缺少文件名时，不能通过其余文件排除重叠")
}

func TestMediaSharingRenamedNoContentPath(t *testing.T) {
	main := Torrent{ID: "main", SavePath: "/d", ContentPath: "/d/show"}
	missing := Torrent{ID: "renamed", Name: "改名", SavePath: "/d/show"}
	same := Torrent{ID: "flat", Name: "flat", SavePath: "/d"}
	unrelated := Torrent{ID: "unrelated", SavePath: "/d", ContentPath: "/d/other.mkv"}
	calls := map[string]int{}
	s := NewMediaDataSharing([]Torrent{main, missing, same, unrelated}, func(q Torrent) ([]TorrentFile, error) {
		calls[q.ID]++
		switch q.ID {
		case "main", "flat":
			return []TorrentFile{{Name: "show/e.mkv"}}, nil
		case "renamed":
			return []TorrentFile{{Name: "e.mkv"}}, nil
		default:
			return nil, nil
		}
	})
	assert.ElementsMatch(t, []Torrent{missing, same}, s.Sharers(main))
	assert.ElementsMatch(t, []Torrent{main, same}, s.Sharers(missing))
	assert.ElementsMatch(t, []Torrent{main, missing}, s.Sharers(same))
	assert.Empty(t, s.Sharers(unrelated))
	assert.Equal(t, map[string]int{"main": 1, "renamed": 1, "flat": 1}, calls)
	assert.Empty(t, NewDataSharing([]Torrent{main, missing}, nil).Sharers(main), "其他流程沿用原来的判定")
	_, unsure := NewMediaDataSharing([]Torrent{main, missing}, nil).Check(main)
	assert.Equal(t, []Torrent{missing}, unsure)
}

func TestMediaSharingMissingContentListBound(t *testing.T) {
	main := Torrent{ID: "main", SavePath: "/d", ContentPath: "/d/show"}
	all := []Torrent{main}
	for i := range 300 {
		all = append(all, Torrent{ID: fmt.Sprintf("task-%d", i), Name: "改名", SavePath: "/d"})
	}
	calls := 0
	s := NewMediaDataSharing(all, func(q Torrent) ([]TorrentFile, error) {
		if q.ID == "main" {
			return []TorrentFile{{Name: "show/e.mkv"}}, nil
		}
		calls++
		return []TorrentFile{{Name: "unrelated/" + q.ID}}, nil
	})
	shared, unsure := s.Check(main)
	assert.Empty(t, shared)
	assert.Equal(t, 256, calls)
	assert.Len(t, unsure, 44, "超过核对上限的任务不能当成不共用")
	_, _ = s.Check(main)
	assert.Equal(t, 256, calls, "本轮复用已读取的清单")
}
