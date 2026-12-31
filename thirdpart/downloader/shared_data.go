package downloader

import (
	"slices"
	"strings"
)

// DataSharing 判断下载器里的种子是不是共用同一份数据（辅种与原种子就是这样：文件完全一样，放在同一个位置）。
// 自动删种在删数据之前要先问它：有别的种子用着时只删种子、保留数据，否则另一个种子就坏了。
//
// 默认只检查数据路径（内容路径，没有时用保存路径 + 名称）相同的种子：
//   - 两个都有自己的文件夹或都是单文件：算共用。
//   - 有一个是 qBittorrent 不建子文件夹的多文件种子（内容路径就是保存路径）：同一目录下的种子不一定是同一份数据，
//     有文件重叠才算共用；读不到文件列表时当作共用（宁可留下数据）。
//
// 媒体删除使用 NewMediaDataSharing，另外按文件核对父子路径。
type DataSharing struct {
	all   []Torrent
	files func(Torrent) ([]TorrentFile, error)
	cache map[string]*fileSets // TorrentKey → 文件列表；nil 表示读不到
	// byPath 是数据路径 → all 里的下标（第一次用时建）：每次只看同一路径的那几个，不用每次扫一遍全部种子
	byPath map[string][]int
	// 仅媒体删除建立：每个祖先目录下面的种子下标。
	below map[string][]int
	// 缺少内容路径的任务只查一次文件列表，供共享判断和库文件比对复用。
	fallback map[string][]TorrentFile
}

// NewDataSharing 用下载器里的全部种子建一个 DataSharing。files 读一个种子的文件列表（见 FilesOf），
// 为 nil 时平铺的多文件种子与同目录同大小的种子一律当作共用。
func NewDataSharing(all []Torrent, files func(Torrent) ([]TorrentFile, error)) *DataSharing {
	return &DataSharing{all: all, files: files, cache: map[string]*fileSets{}}
}

// NewMediaDataSharing 用于媒体删除预览与执行，还核对内容路径嵌套的季包与单集。
func NewMediaDataSharing(all []Torrent, files func(Torrent) ([]TorrentFile, error)) *DataSharing {
	s := NewDataSharing(all, files)
	s.below = map[string][]int{}
	s.fallback = map[string][]TorrentFile{}
	return s
}

// MediaFileListLimit 是每轮核对因缺少内容路径等原因额外读取文件列表的上限。
const MediaFileListLimit = 256

// MediaFiles 读媒体删除用的文件列表（只读）。不给内容路径的任务可能共用同一保存目录，
// 逐个核对要限制请求总量。超出上限或读取失败返回 nil，由调用者保留相关数据。
func (s *DataSharing) MediaFiles(t Torrent) []TorrentFile {
	if s.files == nil {
		return nil
	}
	fallback := s.fallback != nil && strings.TrimSpace(t.ContentPath) == ""
	if fallback {
		if files, ok := s.fallback[TorrentKey(t)]; ok {
			return files
		}
		if len(s.fallback) >= MediaFileListLimit {
			return nil
		}
	}
	files, err := s.files(t)
	if err != nil {
		files = nil
	}
	if fallback {
		s.fallback[TorrentKey(t)] = files
	}
	return files
}

// WithTorrents 换用重新读到的种子列表。普通检查沿用文件列表，媒体删除重新核对当前路径。
func (s *DataSharing) WithTorrents(all []Torrent) *DataSharing {
	if s.below != nil {
		// 媒体删除还要按绝对文件名检查父子路径，换了保存目录以后不能沿用旧路径。
		return NewMediaDataSharing(all, s.files)
	}
	return &DataSharing{all: all, files: s.files, cache: s.cache}
}

// FilesOf 按下载器读种子的文件列表。
func FilesOf(dl Downloader) func(Torrent) ([]TorrentFile, error) {
	return func(t Torrent) ([]TorrentFile, error) { return dl.GetTorrentFiles(t.ID) }
}

// Shares 报告除了 deleting 里的（键见 TorrentKey：同一批一起删的，或者已经删掉的），还有没有别的种子用着 t 的数据。
func (s *DataSharing) Shares(t Torrent, deleting map[string]bool) bool {
	for _, o := range s.Sharers(t) {
		if !deleting[TorrentKey(o)] {
			return true
		}
	}
	return false
}

// Sharers 返回和 t 共用数据的种子（不含 t 自己，按下载器列出的顺序）：读不到文件列表、按共用算的也在里面。
func (s *DataSharing) Sharers(t Torrent) []Torrent {
	var out []Torrent
	for _, o := range s.candidates(t) {
		if s.compare(t, o) != dataDiffer {
			out = append(out, o)
		}
	}
	return out
}

// FileSharers 返回和 t 用着同一个文件的种子（不含 t 自己，按下载器列出的顺序）：数据路径相同、文件列表里有完整路径相同的文件，
// 读不到哪一个的文件列表时也算。改 t 的保存路径会把它的文件挪走，这些种子就坏了。和 Sharers 不同，这里总要读文件列表：
// 分集种子都放在同名的整季文件夹里时，数据路径相同、文件各是各的，挪一个不碍别的。
func (s *DataSharing) FileSharers(t Torrent) []Torrent {
	cands := s.candidates(t)
	if len(cands) == 0 {
		return nil
	}
	ft := s.fileSet(t)
	var out []Torrent
	for _, o := range cands {
		fo := s.fileSet(o)
		if ft == nil || fo == nil || overlaps(ft, fo) {
			out = append(out, o)
		}
	}
	return out
}

// overlaps 报告两组文件里有没有同一个文件。
func overlaps(a, b map[string]bool) bool {
	for f := range a {
		if b[f] {
			return true
		}
	}
	return false
}

// Check 和 Sharers 一样，只是分成确认共用的（shared）与读不到文件列表、按共用算的（unsure）：
// 要写明原因的地方（转移做种）据此区分「确实共用」和「这次没能确认」。
func (s *DataSharing) Check(t Torrent) (shared, unsure []Torrent) {
	for _, o := range s.candidates(t) {
		switch s.compare(t, o) {
		case dataSame:
			shared = append(shared, o)
		case dataUnknown:
			unsure = append(unsure, o)
		}
	}
	return shared, unsure
}

// Covers 报告 t 下完了的文件（进度到 100%）o 也都下完了（完整路径相同）：o 没选、没下完的文件不算 o 有。
// 读不到哪一个的文件列表时为 false。和 Shares 不同，这里总要读文件列表：数据路径相同、都有自己文件夹的两个种子
// 也可能一个文件多、一个文件少。
func (s *DataSharing) Covers(o, t Torrent) bool {
	fo, ft := s.sets(o), s.sets(t)
	if fo == nil || ft == nil {
		return false
	}
	for f := range ft.done {
		if !fo.done[f] {
			return false
		}
	}
	return true
}

// parents 逐级看规范化路径的父目录。只在完整的目录分隔符处切分，Show 和 Showcase 互不包含。
func parents(p string, visit func(string)) {
	for {
		i := strings.LastIndexByte(p, '/')
		if i <= 0 {
			if i == 0 && len(p) > 1 {
				visit("/")
			}
			return
		}
		p = p[:i]
		visit(p)
	}
}

func (s *DataSharing) contentPath(t Torrent) string {
	if s.below != nil {
		// 显示名称可单独改名。缺少内容路径时先用保存目录筛选，再按文件列表确认。
		p := t.ContentPath
		if strings.TrimSpace(p) == "" {
			p = t.SavePath
		}
		if p == "/" {
			return "/"
		}
		return normPath(p)
	}
	return DataPath(t)
}

// candidates 按下载器列出的顺序返回同路径的其他种子，媒体删除时还包括祖先或后代路径。
func (s *DataSharing) candidates(t Torrent) []Torrent {
	p := s.contentPath(t)
	if p == "" {
		return nil
	}
	if s.byPath == nil {
		s.byPath = make(map[string][]int, len(s.all))
		for i, o := range s.all {
			if op := s.contentPath(o); op != "" {
				s.byPath[op] = append(s.byPath[op], i)
				if s.below != nil {
					parents(op, func(dir string) { s.below[dir] = append(s.below[dir], i) })
				}
			}
		}
	}
	self := TorrentKey(t)
	var out []Torrent
	indices := s.byPath[p]
	if s.below != nil {
		indices = append(slices.Clone(indices), s.below[p]...)
		parents(p, func(dir string) { indices = append(indices, s.byPath[dir]...) })
		slices.Sort(indices)
	}
	for _, i := range indices {
		if TorrentKey(s.all[i]) != self {
			out = append(out, s.all[i])
		}
	}
	return out
}

// 两个数据路径相同的种子的比较结果。
const (
	dataDiffer = iota
	dataSame
	// dataUnknown 是读不到文件列表：当作共用，宁可留下数据
	dataUnknown
)

// compare 保留同路径种子的原有判定，父子路径必须核对实际文件。
func (s *DataSharing) compare(a, b Torrent) int {
	if s.below != nil {
		pa, pb := s.contentPath(a), s.contentPath(b)
		if pa != pb {
			if len(pa) > len(pb) {
				return s.compareNested(b, pb, a, pa)
			}
			return s.compareNested(a, pa, b, pb)
		}
	}
	hasPaths := s.below == nil || (strings.TrimSpace(a.ContentPath) != "" && strings.TrimSpace(b.ContentPath) != "")
	if hasPaths && !flat(a) && !flat(b) {
		return dataSame
	}
	fa, fb := s.fileSet(a), s.fileSet(b)
	switch {
	case fa == nil || fb == nil:
		return dataUnknown
	case overlaps(fa, fb):
		return dataSame
	}
	return dataDiffer
}

// 平铺种子的内容路径可能就是整个下载目录。先用父种子的文件范围排除无关子路径，
// 避免逐个向下载器索取该目录下所有单集的文件清单。清单缺失或与内容路径不符时保守处理。
func (s *DataSharing) compareNested(a Torrent, pa string, b Torrent, pb string) int {
	parent := s.sets(a)
	if parent == nil || !parent.contains(pa) {
		return dataUnknown
	}
	if !parent.contains(pb) {
		return dataDiffer
	}
	child := s.sets(b)
	if child == nil || !child.contains(pb) {
		return dataUnknown
	}
	if overlaps(child.all, parent.all) {
		return dataSame
	}
	return dataDiffer
}

// fileSets 是一个种子的文件（规范化后的完整路径）：all 是全部文件，done 是下完了的（进度到 100%）。
type fileSets struct {
	all, done map[string]bool
	dirs      map[string]bool
}

// contains 判断是否含有这个文件或目录下的文件，目录索引只在比较父子路径时建立一次。
func (fs *fileSets) contains(p string) bool {
	if fs.all[p] {
		return true
	}
	if fs.dirs == nil {
		fs.dirs = map[string]bool{}
		for name := range fs.all {
			parents(name, func(dir string) { fs.dirs[dir] = true })
		}
	}
	return fs.dirs[p]
}

// sets 读一个种子的文件列表（读过的记住）；读不到时返回 nil。
func (s *DataSharing) sets(t Torrent) *fileSets {
	k := TorrentKey(t)
	if fs, ok := s.cache[k]; ok {
		return fs
	}
	var out *fileSets
	if fs := s.MediaFiles(t); len(fs) > 0 {
		out = &fileSets{all: make(map[string]bool, len(fs)), done: map[string]bool{}}
		for _, f := range fs {
			if s.below != nil && (strings.TrimSpace(t.SavePath) == "" || strings.TrimSpace(f.Name) == "") {
				// 文件列表不完整，不能靠其余文件推断没有重叠。
				out = nil
				break
			}
			p := normPath(strings.TrimRight(t.SavePath, "/\\") + "/" + f.Name)
			out.all[p] = true
			if f.Progress >= 1 {
				out.done[p] = true
			}
		}
	}
	s.cache[k] = out
	return out
}

// fileSet 是种子文件的完整路径（规范化后），读不到时返回 nil。
func (s *DataSharing) fileSet(t Torrent) map[string]bool {
	if fs := s.sets(t); fs != nil {
		return fs.all
	}
	return nil
}

// flat 报告是不是 qBittorrent 不建子文件夹的多文件种子：内容路径就是保存路径。
func flat(t Torrent) bool {
	return strings.TrimSpace(t.ContentPath) != "" && strings.TrimSpace(t.SavePath) != "" &&
		normPath(t.ContentPath) == normPath(t.SavePath)
}

// TorrentKey 是认种子用的键：小写 info hash，没有 hash 时用 ID。
func TorrentKey(t Torrent) string {
	if h := strings.ToLower(strings.TrimSpace(t.InfoHash)); h != "" {
		return h
	}
	return "id:" + t.ID
}

// DataPath 是种子数据的路径（见 normPath）。没有内容路径时用保存路径 + 名称。
func DataPath(t Torrent) string {
	p := t.ContentPath
	if strings.TrimSpace(p) == "" {
		if strings.TrimSpace(t.SavePath) == "" || t.Name == "" {
			return ""
		}
		p = strings.TrimRight(t.SavePath, "/\\") + "/" + t.Name
	}
	return normPath(p)
}

// normPath 统一成 / 分隔、去掉末尾的 /；Windows 路径不区分大小写。
func normPath(p string) string {
	win := strings.Contains(p, "\\") || (len(p) >= 2 && p[1] == ':')
	p = strings.TrimRight(strings.ReplaceAll(p, "\\", "/"), "/")
	if win {
		p = strings.ToLower(p)
	}
	return p
}

// KeepSharedData 把要删的种子分成两组：没有别的种子用着数据的（可以连数据删），和数据还被别的种子用着的（只删种子）。
func (s *DataSharing) KeepSharedData(toDelete []Torrent) (withData, keepData []Torrent) {
	deleting := make(map[string]bool, len(toDelete))
	for _, t := range toDelete {
		deleting[TorrentKey(t)] = true
	}
	for _, t := range toDelete {
		if s.Shares(t, deleting) {
			keepData = append(keepData, t)
		} else {
			withData = append(withData, t)
		}
	}
	return withData, keepData
}
