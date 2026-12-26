package subscribe

import (
	"context"
	"fmt"
	"path/filepath"
	"slices"
	"strings"

	"github.com/sunerpy/pt-tools/internal/media/hardlink"
	"github.com/sunerpy/pt-tools/internal/media/organize"
	"github.com/sunerpy/pt-tools/models"
	"github.com/sunerpy/pt-tools/thirdpart/downloader"
)

// 库内做种时，下载数据和库里的文件可能是同一个目录项。比较映射后的实际路径，
// 不按文件编号比较，否则正常整理出的两个不同位置的硬链接也会被误判成冲突。
type libraryPaths struct {
	files map[string][]uint
	dirs  map[string][]uint
	maps  map[uint][]models.DownloaderPathMap
}

func (s *Service) libraryPaths(ctx context.Context, files []organize.LibraryFile) (*libraryPaths, error) {
	x := &libraryPaths{files: map[string][]uint{}, dirs: map[string][]uint{}, maps: map[uint][]models.DownloaderPathMap{}}
	add := func(p string, id uint) {
		if p == "" {
			return
		}
		p = hardlink.Canon(p)
		x.files[p] = append(x.files[p], id)
		for dir := filepath.Dir(p); dir != filepath.Dir(dir); dir = filepath.Dir(dir) {
			x.dirs[dir] = append(x.dirs[dir], id)
		}
	}
	for _, f := range files {
		if f.State == organize.FileOurs {
			add(f.Path, f.ID)
		}
		for _, e := range f.RelatedFiles {
			if e.State == organize.FileOurs {
				add(e.Path, f.ID)
			}
		}
	}
	if len(x.files) > 0 {
		var maps []models.MediaPathMap
		if err := s.cfg.DB.WithContext(ctx).Find(&maps).Error; err != nil {
			return nil, fmt.Errorf("核对下载位置时读取路径映射失败: %w", err)
		}
		for _, m := range maps {
			x.maps[m.DownloaderID] = append(x.maps[m.DownloaderID], models.DownloaderPathMap{SourcePrefix: m.DownloaderPrefix, TargetPrefix: m.LocalPrefix})
		}
	}
	return x, nil
}

// overlap 仅在数据目录包含库文件时读取文件列表。无法核实时保守保留该目录内的记录。
func (x *libraryPaths) overlap(id uint, t downloader.Torrent, sharing *downloader.DataSharing) []uint {
	if len(x.files) == 0 {
		return nil
	}
	local := func(p string) string {
		mapped, _ := models.MapTransferPath(x.maps[id], p)
		return hardlink.Canon(mapped)
	}
	root := strings.TrimSpace(t.ContentPath)
	if root == "" {
		// 名字可能已经更改，不能用 SavePath + 显示名排除可能在用的库文件。
		root = strings.TrimSpace(t.SavePath)
	}
	if root == "" {
		return nil
	}
	p := local(root)
	if ids := x.files[p]; len(ids) > 0 {
		return ids
	}
	maybe := slices.Clip(x.dirs[p])
	// 子目录可能有独立路径映射。最终仍以逐个文件的最长前缀匹配为准。
	parent := []models.DownloaderPathMap{{SourcePrefix: root}}
	for _, m := range x.maps[id] {
		if _, ok := models.MapTransferPath(parent, m.SourcePrefix); ok {
			dest := hardlink.Canon(m.TargetPrefix)
			maybe = append(maybe, x.dirs[dest]...)
			maybe = append(maybe, x.files[dest]...)
		}
	}
	if len(maybe) == 0 {
		return nil
	}
	files := sharing.MediaFiles(t)
	if len(files) == 0 || t.SavePath == "" || slices.ContainsFunc(files, func(f downloader.TorrentFile) bool { return strings.TrimSpace(f.Name) == "" }) {
		return slices.Compact(slices.Sorted(slices.Values(maybe)))
	}
	var out []uint
	for _, f := range files {
		path := strings.TrimRight(t.SavePath, "/\\") + "/" + f.Name
		out = append(out, x.files[local(path)]...)
	}
	slices.Sort(out)
	return slices.Compact(out)
}

// checkLibraryChoices 在删除任何内容前拒绝对同一位置同时要求删除和保留的组合请求。
// 返回关联关系供删种后的最终保护复查使用。
func (s *Service) checkLibraryChoices(ctx context.Context, files []organize.LibraryFile, ids []uint, reqs []DeleteTorrentReq, keep map[TorrentKey]string, refs []*torrentRef) (map[TorrentKey][]uint, error) {
	if len(reqs) == 0 && (len(ids) == 0 || len(refs) == 0) {
		return nil, nil
	}
	x, err := s.libraryPaths(ctx, files)
	if err != nil {
		return nil, err
	}
	live := map[uint]*liveList{}
	overlap := map[TorrentKey][]uint{}
	// 也核对本条目里未勾选的下载任务，避免从库记录删除保留的数据。
	check := reqs
	if len(ids) > 0 {
		seen := make(map[TorrentKey]bool, len(reqs))
		for _, t := range reqs {
			seen[t.TorrentKey] = true
		}
		check = slices.Clone(reqs)
		for _, r := range refs {
			k := TorrentKey{DownloaderID: r.downloaderID, Hash: r.hash}.normalized()
			if !seen[k] {
				check = append(check, DeleteTorrentReq{TorrentKey: k})
				seen[k] = true
			}
		}
	}
	for index, req := range check {
		id := req.DownloaderID
		if _, ok := live[id]; !ok {
			// 下载器不可达时仍由逐步删除报告错误，其他下载器的独立库文件可以按原规则处理。
			cur, err := s.freshTorrents(ctx, id)
			if err != nil {
				live[id] = nil
			} else {
				live[id] = cur
			}
		}
		if live[id] == nil {
			if req.LocationKey != "" {
				return nil, organize.ErrStale
			}
			for _, f := range files {
				if f.DownloaderID == id || f.Existing {
					if _, selected := slices.BinarySearch(ids, f.ID); selected && index >= len(reqs) {
						return nil, fmt.Errorf("%w：无法核对未选种子的下载位置，请检查下载器并重新预览", ErrBlocked)
					}
					overlap[req.TorrentKey] = append(overlap[req.TorrentKey], f.ID)
				}
			}
			continue
		}
		t, ok := live[id].byHash[req.Hash]
		if req.LocationKey != "" && (!ok || req.LocationKey != torrentLocationKey(t)) {
			return nil, organize.ErrStale
		}
		if !ok {
			continue
		}
		if index < len(reqs) {
			// 即使旧页面没有位置摘要，删除锁内也不能操作此后发生变化的任务。
			reqs[index].LocationKey = torrentLocationKey(t)
		}
		for _, fid := range x.overlap(id, t, live[id].sharing) {
			_, selected := slices.BinarySearch(ids, fid)
			if selected != (req.DeleteData && keep[req.TorrentKey] == "") {
				return nil, fmt.Errorf("%w：库文件和下载数据是同一位置，不能同时删除和保留，请重新选择", ErrBlocked)
			}
			overlap[req.TorrentKey] = append(overlap[req.TorrentKey], fid)
		}
	}
	return overlap, nil
}

// purgeRecordUses 检查整个查找范围，含用户没勾的辅种、只用着一部分的种子和无法精确映射的任务。
// 彻底删除会删范围内全部可删记录，不能由记录删除本次承诺保留的同一路径。
func purgeRecordUses(chk *organize.PurgeCheck, torrents []DeleteTorrentReq, keep map[TorrentKey]string) (map[TorrentKey][]uint, error) {
	deleting := map[TorrentKey]bool{}
	for _, t := range torrents {
		deleting[t.TorrentKey] = t.DeleteData && keep[t.TorrentKey] == ""
	}
	for p, reason := range chk.Retained {
		if len(chk.RecordIDs[p]) > 0 {
			return nil, fmt.Errorf("%w：库文件与要保留的文件是同一位置（%s）", ErrBlocked, reason)
		}
	}
	overlap := map[TorrentKey][]uint{}
	for k, paths := range chk.Uses {
		key := useKey(k)
		for _, p := range paths {
			if ids := chk.RecordIDs[p]; len(ids) > 0 {
				if !deleting[key] {
					return nil, fmt.Errorf("%w：库文件与下载数据是同一位置，不能同时删除和保留，请重新选择", ErrBlocked)
				}
				overlap[key] = append(overlap[key], ids...)
			}
		}
	}
	return overlap, nil
}

// 下载器锁内复查后可能改成只删种子，不能再从库记录删掉同一位置。
func retainedRecordIDs(steps []DeleteStep, overlap map[TorrentKey][]uint) map[uint]bool {
	retained := map[uint]bool{}
	for _, st := range steps {
		if st.Kind == DeleteStepTorrent && !st.dataDeleted {
			for _, fid := range overlap[TorrentKey{DownloaderID: st.DownloaderID, Hash: st.Hash}] {
				retained[fid] = true
			}
		}
	}
	return retained
}

func retainedRecordStep(id uint) DeleteStep {
	return DeleteStep{Kind: DeleteStepFile, ID: id, Target: fmt.Sprintf("整理记录 %d", id), Message: "下载数据与库文件是同一位置，本次保留下载数据，已跳过该记录"}
}
