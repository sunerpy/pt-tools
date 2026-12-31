package reseed

import (
	"bytes"
	"errors"
	"fmt"
	"path"
	"sort"
	"strings"

	"github.com/zeebo/bencode"

	"github.com/sunerpy/pt-tools/thirdpart/downloader"
	"github.com/sunerpy/pt-tools/utils"
)

// FileEntry 是种子里的一个文件：相对保存路径的路径（用 / 分隔）与大小。
type FileEntry struct {
	Path string
	Size int64
}

type torrentInfo struct {
	Name   string `bencode:"name"`
	Length int64  `bencode:"length"`
	Files  []struct {
		Length int64    `bencode:"length"`
		Path   []string `bencode:"path"`
	} `bencode:"files"`
}

// TorrentFiles 列出 .torrent 文件里的文件：单文件种子是 name；多文件种子是 name/path...（与下载器的文件列表同一写法）。
func TorrentFiles(data []byte) ([]FileEntry, error) {
	var meta struct {
		Info torrentInfo `bencode:"info"`
	}
	if err := bencode.NewDecoder(bytes.NewReader(data)).Decode(&meta); err != nil {
		return nil, fmt.Errorf("解析种子文件失败: %w", err)
	}
	info := meta.Info
	if info.Name == "" {
		return nil, errors.New("种子文件缺少 name")
	}
	if len(info.Files) == 0 {
		return []FileEntry{{Path: info.Name, Size: info.Length}}, nil
	}
	out := make([]FileEntry, 0, len(info.Files))
	for _, f := range info.Files {
		parts := append([]string{info.Name}, f.Path...)
		out = append(out, FileEntry{Path: path.Join(parts...), Size: f.Length})
	}
	return out, nil
}

// DownloaderFiles 把下载器的文件列表换成 FileEntry（分隔符统一成 /）。
func DownloaderFiles(files []downloader.TorrentFile) []FileEntry {
	out := make([]FileEntry, 0, len(files))
	for _, f := range files {
		out = append(out, FileEntry{Path: path.Clean(strings.ReplaceAll(f.Name, "\\", "/")), Size: f.Size})
	}
	return out
}

// MatchLayout 比较种子里的文件与下载器里原种子的文件，认出原种子是按哪种内容布局放的（#933）：
// 完全一样是原始；单文件种子被放进与文件同名（去掉扩展名）的文件夹是创建子文件夹；多文件种子的顶层文件夹被去掉是不创建子文件夹。
// qBittorrent 加入种子时按「Torrent 内容布局」改写路径，下载器给的文件列表是改写以后的。都对不上时第三个返回值写明按原样比的第一处差别。
// 去扩展名按最后一个点算：qBittorrent 对 .tar.gz 这类多段扩展名会去掉整段（文件夹叫 foo，不是 foo.tar），
// 这种单文件种子认不出来，照旧记为不一致（PT 站的单文件种子基本是视频，没有这种扩展名）。
func MatchLayout(torrent, onDisk []FileEntry) (layout string, ok bool, why string) {
	same, why := SameFiles(torrent, onDisk)
	if same {
		return downloader.ContentLayoutOriginal, true, ""
	}
	if len(torrent) == 1 && !strings.Contains(torrent[0].Path, "/") {
		name := torrent[0].Path
		folder := strings.TrimSuffix(name, path.Ext(name))
		if ok, _ := SameFiles([]FileEntry{{Path: folder + "/" + name, Size: torrent[0].Size}}, onDisk); ok {
			return downloader.ContentLayoutSubfolder, true, ""
		}
		return "", false, why
	}
	stripped := make([]FileEntry, 0, len(torrent))
	for _, f := range torrent {
		_, rest, found := strings.Cut(f.Path, "/")
		if !found {
			return "", false, why
		}
		stripped = append(stripped, FileEntry{Path: rest, Size: f.Size})
	}
	if ok, _ := SameFiles(stripped, onDisk); ok {
		return downloader.ContentLayoutNoSubfolder, true, ""
	}
	return "", false, why
}

// SameFiles 报告两份文件列表是否完全一样（路径与大小逐个相同，顺序无关）。不一样时第二个返回值写明第一处差别。
// 辅种只有在文件完全一样时才加：同一份数据才能被新种子校验到 100%。
func SameFiles(a, b []FileEntry) (bool, string) {
	if len(a) != len(b) {
		return false, fmt.Sprintf("文件数不同（%d 与 %d）", len(a), len(b))
	}
	x, y := sorted(a), sorted(b)
	for i := range x {
		if x[i].Path != y[i].Path {
			return false, fmt.Sprintf("文件不同（%s 与 %s）", x[i].Path, y[i].Path)
		}
		if x[i].Size != y[i].Size {
			return false, fmt.Sprintf("%s 的大小不同（%s 与 %s）", x[i].Path, readableSize(x[i].Size), readableSize(y[i].Size))
		}
	}
	return true, ""
}

// readableSize 写成 GiB/MiB 这样的大小，后面带上字节数，差一点的也看得出来。
func readableSize(n int64) string {
	return fmt.Sprintf("%s，%d 字节", utils.FormatBytes(n), n)
}

func sorted(in []FileEntry) []FileEntry {
	out := append([]FileEntry(nil), in...)
	sort.Slice(out, func(i, j int) bool { return out[i].Path < out[j].Path })
	return out
}
