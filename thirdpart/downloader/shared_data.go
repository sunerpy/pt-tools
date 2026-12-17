package downloader

import "strings"

// DataSharing 判断下载器里的种子是不是共用同一份数据（辅种与原种子就是这样：文件完全一样，放在同一个位置）。
// 自动删种在删数据之前要先问它：有别的种子用着时只删种子、保留数据，否则另一个种子就坏了。
//
// 数据路径（内容路径，没有时用保存路径 + 名称）不同的不算共用。路径相同时：
//   - 两个都有自己的文件夹或都是单文件：算共用。
//   - 有一个是 qBittorrent 不建子文件夹的多文件种子（内容路径就是保存路径）：同一目录下的种子不一定是同一份数据，
//     有文件重叠才算共用；读不到文件列表时当作共用（宁可留下数据）。
//
// 只认数据路径相同的种子：一个种子的文件放在另一个种子的目录里（例如单集种子放在季包的目录里）的情况认不出来。
type DataSharing struct {
	all   []Torrent
	files func(Torrent) ([]TorrentFile, error)
	cache map[string]*fileSets // TorrentKey → 文件列表；nil 表示读不到
	// byPath 是数据路径 → all 里的下标（第一次用时建）：每次只看同一路径的那几个，不用每次扫一遍全部种子
	byPath map[string][]int
}

// NewDataSharing 用下载器里的全部种子建一个 DataSharing。files 读一个种子的文件列表（见 FilesOf），
// 为 nil 时平铺的多文件种子与同目录同大小的种子一律当作共用。
func NewDataSharing(all []Torrent, files func(Torrent) ([]TorrentFile, error)) *DataSharing {
	return &DataSharing{all: all, files: files, cache: map[string]*fileSets{}}
}

// WithTorrents 返回按 all（重新读到的全部种子）判断、沿用已经读到的文件列表的 DataSharing：同一个种子的文件不会变，
// 删除前在锁里复查时不用把同一目录的种子再读一遍，只读后来才加进来的。
func (s *DataSharing) WithTorrents(all []Torrent) *DataSharing {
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

// candidates 是和 t 数据路径相同的别的种子（按下载器列出的顺序）。
func (s *DataSharing) candidates(t Torrent) []Torrent {
	p := DataPath(t)
	if p == "" {
		return nil
	}
	if s.byPath == nil {
		s.byPath = make(map[string][]int, len(s.all))
		for i, o := range s.all {
			if op := DataPath(o); op != "" {
				s.byPath[op] = append(s.byPath[op], i)
			}
		}
	}
	self := TorrentKey(t)
	var out []Torrent
	for _, i := range s.byPath[p] {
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

// compare 判断数据路径相同的两个种子是不是同一份数据。
func (s *DataSharing) compare(a, b Torrent) int {
	if !flat(a) && !flat(b) {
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

// fileSets 是一个种子的文件（规范化后的完整路径）：all 是全部文件，done 是下完了的（进度到 100%）。
type fileSets struct {
	all, done map[string]bool
}

// sets 读一个种子的文件列表（读过的记住）；读不到时返回 nil。
func (s *DataSharing) sets(t Torrent) *fileSets {
	k := TorrentKey(t)
	if fs, ok := s.cache[k]; ok {
		return fs
	}
	var out *fileSets
	if s.files != nil {
		if fs, err := s.files(t); err == nil && len(fs) > 0 {
			out = &fileSets{all: make(map[string]bool, len(fs)), done: map[string]bool{}}
			for _, f := range fs {
				p := normPath(strings.TrimRight(t.SavePath, "/\\") + "/" + f.Name)
				out.all[p] = true
				if f.Progress >= 1 {
					out.done[p] = true
				}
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
