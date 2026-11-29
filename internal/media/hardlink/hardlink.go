// Package hardlink 找同一个文件在别的位置的硬链接，并在给定的根目录里安全地删掉它们（条目详情与 App 种子页的「彻底删除」用）。
//
// 只做文件系统的事，不读库：调用方给「已知的路径」（整理记录在库里的文件、种子的数据文件，各带预期的文件编号），
// Inspect 按 inode 合并成目标，Find 在根目录里找这些 inode 的其他路径，RemoveBeneath 在根目录里不跟随软链接地删掉一个路径。
package hardlink

import (
	"errors"
	"fmt"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// 来源的类型（Source.Kind）。
const (
	// SourceRecord 是整理记录在库里的文件
	SourceRecord = "record"
	// SourceTorrent 是种子的数据文件
	SourceTorrent = "torrent"
)

var (
	// ErrUnsupported 表示这个系统上做不了（Windows 读不到链接数，也不提供不跟随软链接的删除）。
	ErrUnsupported = errors.New("这个系统上不支持查找与删除其他硬链接")
	// ErrChanged 表示路径上的文件已经不是预期的那个（换成了别的、改过），没有删。
	ErrChanged = errors.New("已经不是原来的文件")
	// ErrOutside 表示路径不在根目录里，或者路径里有软链接、不是目录的一段，没有删。
	ErrOutside = errors.New("不在允许的目录里")
)

// Source 是一个已知的路径：从哪来（整理记录或种子）、本地路径与预期的文件编号（transfer.FileID 的格式）。
// ExpectFileID 为空时认路径上现在的文件（种子的数据就是种子现在的文件）。
type Source struct {
	Kind         string `json:"kind"`
	RecordID     uint   `json:"record_id,omitempty"`
	DownloaderID uint   `json:"downloader_id,omitempty"`
	Hash         string `json:"hash,omitempty"`
	Path         string `json:"path"`
	ExpectFileID string `json:"-"`
}

// Link 是找到的一个其他位置的硬链接：路径与它所在的根目录（删的时候从这个根往下走）。
type Link struct {
	Path string `json:"path"`
	Root string `json:"root"`
}

// Target 是一个要查找的文件（同一个 inode 合成一个）：Known 是已知的路径，Extra 是找到的其他路径，
// Missing 是还差几个链接（在根目录以外、找不到的位置），NlinkKnown 为假（Windows）时为 nil。
type Target struct {
	Key        string   `json:"key"`
	FileID     string   `json:"file_id"`
	Size       int64    `json:"size"`
	Nlink      uint64   `json:"nlink,omitempty"`
	NlinkKnown bool     `json:"nlink_known"`
	Sources    []Source `json:"sources"`
	Known      []string `json:"known"`
	Extra      []Link   `json:"extra"`
	// Kept 是找到的、但不删的链接（调用方从 Extra 挪过来的，例如别的整理记录在库里的文件）：不算其他位置的链接，删完它还在
	Kept    []string `json:"kept"`
	Missing *int     `json:"missing"`
	// dev 是文件所在的设备（查找时不进别的设备上的目录）
	dev uint64
}

// need 是还要找几个链接（链接数不知道时为 0）。
func (t *Target) need() int {
	if !t.NlinkKnown {
		return 0
	}
	n := int(t.Nlink) - len(t.Known) - len(t.Extra) - len(t.Kept)
	return max(n, 0)
}

// Problem 是一个没进目标或查找时碰到的问题：路径与原因。
type Problem struct {
	Path   string `json:"path"`
	Reason string `json:"reason"`
}

// Targets 是按 inode（Target.Key）合并的目标。
type Targets map[string]*Target

// Sorted 是按 Key 排好序的目标（输出、算指纹用）。
func (ts Targets) Sorted() []*Target {
	out := make([]*Target, 0, len(ts))
	for _, t := range ts {
		out = append(out, t)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Key < out[j].Key })
	return out
}

// Inspect 读每个已知路径（不跟随软链接），只收普通文件；预期的文件编号对不上的（换过、改过）不收，记成问题。
// 同一个 inode 的路径合成一个目标。链接数读不到（Windows）时 NlinkKnown 为假。
func Inspect(sources []Source) (Targets, []Problem) {
	out := Targets{}
	var problems []Problem
	for _, src := range sources {
		p := filepath.Clean(src.Path)
		if p == "" || p == "." || !filepath.IsAbs(p) {
			problems = append(problems, Problem{Path: src.Path, Reason: "不是绝对路径"})
			continue
		}
		id, err := identify(p)
		if err != nil {
			problems = append(problems, Problem{Path: p, Reason: err.Error()})
			continue
		}
		if src.ExpectFileID != "" && src.ExpectFileID != id.fileID {
			problems = append(problems, Problem{Path: p, Reason: "文件已经换成了别的或改过，不查找它的其他链接"})
			continue
		}
		t, ok := out[id.key]
		if !ok {
			t = &Target{
				Key: id.key, FileID: id.fileID, Size: id.size, Nlink: id.nlink, NlinkKnown: id.nlinkKnown, Known: []string{}, Extra: []Link{}, Kept: []string{},
				dev: id.dev,
			}
			out[id.key] = t
		}
		src.Path = p
		t.Sources = append(t.Sources, src)
		cp := canon(p)
		if !containsPath(t.Known, cp) {
			t.Known = append(t.Known, cp)
		}
	}
	for _, t := range out {
		sort.Strings(t.Known)
		t.fillMissing()
	}
	return out, problems
}

// fillMissing 按链接数算还差几个（不知道链接数时为 nil）。
func (t *Target) fillMissing() {
	if !t.NlinkKnown {
		t.Missing = nil
		return
	}
	n := t.need()
	t.Missing = &n
}

func containsPath(list []string, p string) bool {
	for _, q := range list {
		if q == p {
			return true
		}
	}
	return false
}

// canon 是路径的规范写法：上级目录解开软链接（文件本身不解），解不开时用 Clean 的结果。
// 同一个位置经软链接与不经软链接的两种写法比较时用它。
func canon(p string) string {
	p = filepath.Clean(p)
	dir, err := filepath.EvalSymlinks(filepath.Dir(p))
	if err != nil {
		return p
	}
	return filepath.Join(dir, filepath.Base(p))
}

// NormalizeRoots 整理根目录：只留绝对路径、Clean、解开软链接（解不开的记成问题），去重，去掉被别的根包含的。
func NormalizeRoots(roots []string) ([]string, []Problem) {
	var problems []Problem
	seen := map[string]bool{}
	var list []string
	for _, r := range roots {
		r = strings.TrimSpace(r)
		if r == "" {
			continue
		}
		c := filepath.Clean(r)
		if !filepath.IsAbs(c) {
			problems = append(problems, Problem{Path: r, Reason: "不是绝对路径"})
			continue
		}
		real, err := filepath.EvalSymlinks(c)
		if err != nil {
			problems = append(problems, Problem{Path: c, Reason: "pt-tools 里看不到这个目录"})
			continue
		}
		if !seen[real] {
			seen[real] = true
			list = append(list, real)
		}
	}
	sort.Strings(list)
	var out []string
	for _, r := range list {
		inner := false
		for _, o := range out {
			if within(o, r) {
				inner = true
				break
			}
		}
		if !inner {
			out = append(out, r)
		}
	}
	return out, problems
}

// within 报告 p 是不是 root 本身或在 root 里面（按路径字面比较，调用方先规范化）。
func within(root, p string) bool {
	if root == p {
		return true
	}
	rel, err := filepath.Rel(root, p)
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) && !filepath.IsAbs(rel)
}

// RootOf 是包含 p 的根目录（最长的那个），没有时为空串。p 先规范化（见 canon）。
func RootOf(roots []string, p string) string {
	cp := canon(p)
	best := ""
	for _, r := range roots {
		if within(r, cp) && cp != r && len(r) > len(best) {
			best = r
		}
	}
	return best
}

// identity 是一个路径上的文件：inode 键、文件编号、大小与链接数。
type identity struct {
	key        string
	fileID     string
	size       int64
	nlink      uint64
	nlinkKnown bool
	dev        uint64
}

// Options 是查找的限制：Budget 是最多找多久（默认 10 分钟），MaxFiles 是最多看几个文件（默认 200 万），
// Progress 在开始一个根目录时与每看 1000 个文件时调用。
type Options struct {
	Budget   time.Duration
	MaxFiles int
	Progress func(scanned int, root string)
}

const (
	defaultBudget   = 10 * time.Minute
	defaultMaxFiles = 2_000_000
	progressEvery   = 1000
)

// Result 是一次查找：看了几个文件、有没有没找完（到了时限或上限）、这个系统查不了（Unsupported）与碰到的问题。
// 找到的路径写进各个目标的 Extra，Missing 跟着更新。
type Result struct {
	Scanned     int       `json:"scanned"`
	Incomplete  bool      `json:"incomplete"`
	Unsupported bool      `json:"unsupported"`
	Problems    []Problem `json:"problems"`
}

// fileIDFrom 是文件编号（同 transfer.FileID 的格式：设备、inode、大小、修改时间，十六进制）。
func fileIDFrom(dev, ino uint64, size, mtimeNano int64) string {
	return fmt.Sprintf("%x:%x:%x:%x", dev, ino, size, mtimeNano)
}

// keyOf 是文件编号里的 inode 键（前两段：设备与 inode，Windows 是卷序列号与文件索引）。
func keyOf(fileID string) string {
	parts := strings.SplitN(fileID, ":", 3)
	if len(parts) < 2 {
		return fileID
	}
	return parts[0] + ":" + parts[1]
}

// Canon 是路径的规范写法（上级目录解开软链接，见 Inspect 的 Known）：拿别处来的路径和查找结果比较前先换成它。
func Canon(p string) string { return canon(p) }

// Stat 现读一个路径上的文件（不跟随软链接、只认普通文件）：key 同 Target.Key（同一个 inode 相同），
// nlink 是链接数（nlinkKnown 为假时读不到）。
func Stat(p string) (key string, nlink uint64, nlinkKnown bool, err error) {
	id, err := identify(filepath.Clean(p))
	if err != nil {
		return "", 0, false, err
	}
	return id.key, id.nlink, id.nlinkKnown, nil
}

// Within 报告 p 是不是 root 本身或在 root 里面（两者都先用 Canon 规范化）。
func Within(root, p string) bool { return within(root, p) }
