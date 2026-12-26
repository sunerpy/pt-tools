package organize

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"os"
	"slices"

	"github.com/sunerpy/pt-tools/internal/media/serverindex"
	"github.com/sunerpy/pt-tools/internal/media/transfer"
	"github.com/sunerpy/pt-tools/models"
)

// 条目详情里的「删除一部片」（媒体中心 M7）要用的整理记录：预览列出库里的文件，删的时候逐条走 DeleteHistoryWith。

// FileQuery 选一个条目的整理记录：电影按 TMDB 编号；剧集还要季，Episodes 不为空时只要和这几集有交集的；
// AllSeasons 为真时是整部剧（所有季，Season 与 Episodes 不看）。
type FileQuery struct {
	MediaType  string
	TMDBID     int
	Season     int
	Episodes   []int
	AllSeasons bool
}

// 库里的文件现在的样子（LibraryFile.State）。
const (
	// FileOurs 是还是当初整理出的那个文件
	FileOurs = "ours"
	// FileMissing 是库里没有这个文件了（删记录照样可以）
	FileMissing = "missing"
	// FileChanged 是换成了别的文件或改过：删的时候留着
	FileChanged = "changed"
	// FileUnknown 表示无法检查文件（例如暂时无法访问的挂载点）。
	FileUnknown = "unknown"
)

// LibraryFile 是删除预览里的一条整理记录在库里的文件。Deletable 为假时不能在这里连文件删（Note 写明原因）；
// Existing 是导入的已有文件（导入时就在库里），要另外确认才删。
type LibraryFile struct {
	ID         uint   `json:"id"`
	Path       string `json:"path"`
	Library    string `json:"library,omitempty"`
	Mode       string `json:"mode"`
	Existing   bool   `json:"existing"`
	Size       int64  `json:"size"`
	Season     int    `json:"season"`
	Episode    int    `json:"episode"`
	EpisodeEnd int    `json:"episode_end"`
	State      string `json:"state"`
	Deletable  bool   `json:"deletable"`
	Note       string `json:"note,omitempty"`
	// RelatedFiles 只带库里的路径和状态，不返回下载源、文件编号或摘要。空数组表示已核对，无附属文件。
	RelatedFiles []RelatedFile `json:"related_files"`
	// RemovalKeys 仅包含本次确认可删的目标。即使没有可删文件也返回空数组。
	RemovalKeys []string `json:"removal_keys"`
	// DownloaderID、InfoHash 是整理的种子（目录监控与导入的没有下载器）
	DownloaderID uint   `json:"downloader_id,omitempty"`
	InfoHash     string `json:"info_hash,omitempty"`
}

// RelatedFile 是删除整理记录可能涉及的字幕、刮削产物或原盘文件。
// Conditional 是目录级的刮削文件，只有目录中不再有视频时才会清理。
type RelatedFile struct {
	Path        string `json:"path"`
	Kind        string `json:"kind"`
	State       string `json:"state"`
	Conditional bool   `json:"conditional,omitempty"`
}

func removalState(dst, mode, id, src string) string {
	err := transfer.CheckRemoval(dst, mode, id, src)
	switch {
	case err == nil:
		return FileOurs
	case errors.Is(err, os.ErrNotExist):
		return FileMissing
	case errors.Is(err, transfer.ErrNotOurs):
		return FileChanged
	default:
		return FileUnknown
	}
}

// removalKey 与 CheckRemoval 用同一种归属判断。只传短摘要，不暴露源路径或文件编号。
func removalKey(id uint, dst, mode, fileID, src string) string {
	if mode == models.MediaModeSymlink {
		fileID = src
	}
	sum := sha256.Sum256([]byte(fmt.Sprintf("%d|%q|%q|%q", id, dst, mode, fileID)))
	return base64.RawURLEncoding.EncodeToString(sum[:16])
}

// removalFiles 和 removeLibraryFiles 一样逐个检查。原盘的 TargetPath 指向目录，实际删除的是记录中的原盘文件。
func removalFiles(r *models.MediaTransferHistory) (string, []RelatedFile, []string) {
	_, disc := discMain(r)
	state := FileMissing
	keys := []string{}
	if !disc && r.TargetPath != "" {
		state = removalState(r.TargetPath, r.Mode, r.TargetFileID, r.SourcePath)
		if state == FileOurs {
			keys = append(keys, removalKey(r.ID, r.TargetPath, r.Mode, r.TargetFileID, r.SourcePath))
		}
	}
	extras := decodeExtras(r.Extras)
	out := make([]RelatedFile, 0, len(extras))
	for _, e := range extras {
		if e.Target == "" {
			continue
		}
		kind, mode := "subtitle", r.Mode
		switch e.Kind {
		case extraMeta:
			kind, mode = "meta", models.MediaModeCopy
		case extraSiteSub:
			mode = models.MediaModeCopy
		case extraDisc:
			kind = "disc"
		}
		v := RelatedFile{Path: e.Target, Kind: kind, State: removalState(e.Target, mode, e.FileID, e.Source), Conditional: dirShared(e, disc)}
		if v.State == FileOurs {
			id := r.ID
			if v.Conditional {
				// 同批删除时，共享海报或 NFO 会由先删的记录移交给下一条。
				id = 0
			}
			keys = append(keys, removalKey(id, e.Target, mode, e.FileID, e.Source))
		}
		if e.Kind == extraDisc && e.Main {
			state = v.State
		}
		out = append(out, v)
	}
	return state, out, keys
}

// Matches 报告整理记录是不是这个条目（剧集是这一季、选了集时和这几集有交集）的。
func (q FileQuery) Matches(r models.MediaTransferHistory) bool {
	if r.MediaType != q.MediaType || r.TMDBID != q.TMDBID || q.TMDBID <= 0 {
		return false
	}
	if q.MediaType != models.MediaKindTV || q.AllSeasons {
		return true
	}
	if r.Season != q.Season {
		return false
	}
	if len(q.Episodes) == 0 {
		return true
	}
	if r.Episode <= 0 {
		return false
	}
	return slices.ContainsFunc(q.Episodes, func(n int) bool { return n >= r.Episode && n <= max(r.EpisodeEnd, r.Episode) })
}

// LibraryFiles 是这个条目在库里有文件的整理记录（见 hasLibraryFiles），按季、集、编号排。
func (s *Service) LibraryFiles(ctx context.Context, q FileQuery) ([]LibraryFile, error) {
	out := []LibraryFile{}
	if q.TMDBID <= 0 {
		return out, nil
	}
	db := s.cfg.DB.WithContext(ctx).Where("media_type = ? AND tmdb_id = ? AND status <> ?", q.MediaType, q.TMDBID, models.MediaTransferRemoved)
	if q.MediaType == models.MediaKindTV && !q.AllSeasons {
		db = db.Where("season = ?", q.Season)
	}
	var rows []models.MediaTransferHistory
	if err := db.Order("season, episode, id").Find(&rows).Error; err != nil {
		return nil, fmt.Errorf("读取整理记录失败: %w", err)
	}
	var libs []models.MediaLibrary
	if err := s.cfg.DB.WithContext(ctx).Find(&libs).Error; err != nil {
		return nil, fmt.Errorf("读取媒体库失败: %w", err)
	}
	names := map[uint]string{}
	for _, l := range libs {
		names[l.ID] = l.Name
	}
	for i := range rows {
		r := &rows[i]
		if !hasLibraryFiles(r) || !q.Matches(*r) {
			continue
		}
		state, related, keys := removalFiles(r)
		f := LibraryFile{
			ID: r.ID, Path: r.TargetPath, Library: names[r.LibraryID], Mode: r.Mode, Existing: r.Mode == models.MediaModeExisting,
			Size: r.Size, Season: r.Season, Episode: r.Episode, EpisodeEnd: r.EpisodeEnd, State: state, Deletable: true, RelatedFiles: related,
			DownloaderID: r.DownloaderID, InfoHash: r.InfoHash, RemovalKeys: keys,
		}
		switch {
		case r.Mode == models.MediaModeMove:
			f.Deletable, f.Note = false, "移动整理的文件是唯一的一份，不在这里删"
		case f.State == FileChanged:
			f.Note = "主文件已更换或无法确认归属，留着主文件，附属文件单独核对"
		case f.State == FileMissing:
			f.Note = "主文件已不在库里，附属文件单独核对"
		case f.State == FileUnknown:
			f.Note = "无法核实主文件，执行时将重新检查"
		}
		out = append(out, f)
	}
	return out, nil
}

// libraryFilePresent 报告记录在库里的文件还在不在：原盘看主文件，软链接要指向的文件也在，别的看文件本身。
func libraryFilePresent(r *models.MediaTransferHistory) bool {
	if main, ok := discMain(r); ok {
		_, err := os.Stat(main.Target)
		return err == nil
	}
	if r.Mode == models.MediaModeSymlink {
		_, err := os.Stat(r.TargetPath)
		return err == nil
	}
	_, err := os.Lstat(r.TargetPath)
	return err == nil
}

// KeepLinks 标上这几条记录留着库里的文件（在条目详情里连数据删种子、没选删库文件时）：打开了「删种时一并删除入库链接」
// 也不删它们的硬链接。只标已整理的硬链接记录：复制、移动、导入的文件本来就不跟着删，软链接在数据删了以后打不开。
func (s *Service) KeepLinks(ctx context.Context, ids []uint) error {
	if len(ids) == 0 {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.cfg.DB.WithContext(ctx).Model(&models.MediaTransferHistory{}).
		Where("id IN ? AND status = ? AND mode = ?", ids, models.MediaTransferDone, models.MediaModeHardlink).
		UpdateColumn("keep_links", true).Error; err != nil {
		return fmt.Errorf("更新整理记录失败: %w", err)
	}
	return nil
}

// recordGone 在整理记录删了或改成已删除以后收拾它的问题：这条记录的 library_missing 改成解决了；这一部还开着的
// server_removed 对不上任何已整理记录的也改成解决了。出错只记日志：记录与文件已经处理完了。
func (s *Service) recordGone(ctx context.Context, row models.MediaTransferHistory, detail string) {
	now := s.cfg.Now()
	db := s.cfg.DB.WithContext(ctx)
	err := serverindex.Clear(db, serverindex.MissingKey(row.ID), detail, now)
	if err == nil && row.TMDBID > 0 {
		err = serverindex.ClearUnmatched(db, row.MediaType, row.TMDBID, detail, now)
	}
	if err != nil && !errors.Is(err, context.Canceled) {
		s.cfg.Logger.Warnf("[整理入库] 收拾整理记录 %d 的问题失败: %v", row.ID, err)
	}
}
