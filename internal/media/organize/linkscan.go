package organize

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"maps"
	"os"
	"path"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/sunerpy/pt-tools/internal/media/hardlink"
	"github.com/sunerpy/pt-tools/internal/media/transfer"
	"github.com/sunerpy/pt-tools/models"
	"github.com/sunerpy/pt-tools/thirdpart/downloader"
)

// 「彻底删除」的硬链接查找（条目详情与 App 种子页用）：要删的整理记录在库里的文件与选中种子的数据文件是已知的路径，
// 在 pt-tools 看得到的目录里找它们的其他硬链接、找用着同一份文件的别的种子（关联种子），删的时候删掉找到的链接。
// 查找在后台进行（挂在整理入库服务的生命周期上，一次一个），结果在内存里留 30 分钟。

const (
	// linkKeep 是查找结果留多久（从最后一次看它算起）
	linkKeep = 30 * time.Minute
	// maxLinkScans 是最多留几个查找结果
	maxLinkScans = 20
	// linkQueueSize 是最多几个查找排着队
	linkQueueSize = 16
	// linkWait 是删完以后等下载器删掉数据的最长时间（下载器删数据是异步的）
	linkWait = 10 * time.Second
)

// 查找的状态（LinkScanView.Status）。
const (
	LinkQueued  = "queued"
	LinkRunning = "running"
	LinkDone    = "done"
	LinkFailed  = "failed"
)

var (
	// ErrStale 表示查找以后库或种子变了（重新算的指纹对不上），要重新查找。
	ErrStale = errors.New("查找以后库或种子变了：重新查找")
	// ErrUnavailable 表示整理入库服务没有在运行（查找挂在它的后台上）。
	ErrUnavailable = errors.New("整理入库服务没有在运行")
)

// LinkTorrent 认一个下载器里的种子。ByRecords 为真时（条目的彻底删除）先看它的正片（视频，不算样片）是不是都和范围里的整理记录
// 是同一个文件：都是的话整个种子都算（连说明、字幕、样片）；不是的话（整季包、多季包、合集里还有这次没选的）只算和范围里的
// 记录是同一个文件的那些，这个种子连数据删时只删种子、数据留着。
type LinkTorrent struct {
	DownloaderID uint   `json:"downloader_id"`
	Hash         string `json:"hash"`
	ByRecords    bool   `json:"by_records,omitempty"`
}

func (t LinkTorrent) key() string {
	return fmt.Sprintf("%d|%s", t.DownloaderID, strings.ToLower(strings.TrimSpace(t.Hash)))
}

// LinkScope 是一次查找的范围：Key 是范围的规范化写法（条目选择器或种子），Records 是要连文件删的整理记录，
// AllowExisting 为真时导入前就有的文件也算，Torrents 是选中的种子（它们的数据文件是已知路径，不算关联种子）。
type LinkScope struct {
	Key           string
	Records       []uint
	AllowExisting bool
	Torrents      []LinkTorrent
}

// KeptLink 是找到的一个整理记录在库里的文件（记录不在这次删除的范围里，例如辅种的原种子整理进库的、没勾删的导入前就有的）：
// 不当成其他位置的链接删，要删到那条记录的条目详情里删。Label 是那条记录给人看的写法（片名与季集）。
type KeptLink struct {
	Path     string `json:"path"`
	Root     string `json:"root"`
	RecordID uint   `json:"record_id"`
	Label    string `json:"label"`
}

// LinkedTorrent 是用着找到的文件的别的种子：Linked 里的是证明了（文件列表里有这个路径、文件编号相同）、文件都在这次范围里的，
// Partial 里的是用着一部分、还有 Other 个别的文件（OtherBytes 字节）的，Unknown 里的是读不到文件列表、数据目录里又有这些文件的，
// 或者路径换不成本地路径、文件名与大小对得上的（Reason 写明）。Paths 是它涉及的路径。
type LinkedTorrent struct {
	DownloaderID uint     `json:"downloader_id"`
	Downloader   string   `json:"downloader"`
	Hash         string   `json:"hash"`
	Name         string   `json:"name"`
	Paths        []string `json:"paths"`
	Reason       string   `json:"reason,omitempty"`
	Other        int      `json:"other,omitempty"`
	OtherBytes   int64    `json:"other_bytes,omitempty"`
	location     PurgeLocation
}

// RetainedPath 是本次查找已经承诺保留的实际位置。只给出涉及的文件，不会返回停用下载器的目录配置。
type RetainedPath struct {
	Path   string `json:"path"`
	Reason string `json:"reason"`
}

// LinkScanView 是一次查找的进度与结果。Targets 是要查找的文件（同一个 inode 一个），Problems 是没进查找的路径与碰到的问题。
type LinkScanView struct {
	ID          string             `json:"id"`
	Status      string             `json:"status"`
	Scanned     int                `json:"scanned"`
	Root        string             `json:"root,omitempty"`
	Incomplete  bool               `json:"incomplete"`
	Unsupported bool               `json:"unsupported"`
	Targets     []hardlink.Target  `json:"targets"`
	Linked      []LinkedTorrent    `json:"linked"`
	Unknown     []LinkedTorrent    `json:"unknown"`
	Problems    []hardlink.Problem `json:"problems"`
	Error       string             `json:"error,omitempty"`
	// Kept 是范围以外的整理记录在库里的文件（找到的链接，或者选中种子的数据文件就是它、软链接指向它）：彻底删除不删它们
	Kept []KeptLink `json:"kept"`
	// Partial 是用着这些文件、还有别的文件的种子：不删，它们用着的路径也不删
	Partial []LinkedTorrent `json:"partial"`
	// Unreachable 不为空时这次彻底删除做不了：有下载器读不到（判断不了它的种子在不在用这些文件），或者目录有重复挂载
	Unreachable []string `json:"unreachable"`
	// Notes 是要让人知道的判断方式（例如有下载器的种子路径换不成本地路径，只按文件名与大小判断）
	Notes []string `json:"notes"`
	// RetainedPaths 是本次查找或复查发现必须保留的路径。勾选种子只能进一步缩小可删范围。
	RetainedPaths []RetainedPath `json:"retained_paths,omitempty"`
	// ExtraLinks、ExtraBytes 是找到的其他位置的链接数与它们（去重后的文件）的大小（不算 Kept）
	ExtraLinks int        `json:"extra_links"`
	ExtraBytes int64      `json:"extra_bytes"`
	StartedAt  time.Time  `json:"started_at"`
	FinishedAt *time.Time `json:"finished_at,omitempty"`
	// Key 是查找的范围（LinkScope.Key），不放进接口：调用方按它认这次查找是谁的
	Key string `json:"-"`
	// RelatedFiles 是本轮查找时逐条核对的附属文件，只供主机生成脱敏后的 App 预览。
	RelatedFiles map[uint][]RelatedFile `json:"-"`
}

// linkPlan 是按范围算出的查找内容：已知的路径（带来源与预期编号）、根目录、没进查找的问题、选中的种子与指纹。
type linkPlan struct {
	sources   []hardlink.Source
	roots     []string
	problems  []hardlink.Problem
	own       map[string]bool
	locations map[string]PurgeLocation
	// removalKeys 包括不查找其他链接的记录，删记录时不可扩大到查找之后新增的文件。
	removalKeys  []string
	relatedFiles map[uint][]RelatedFile
	// records 是范围里的整理记录（删的时候按记录删它们的文件，不当成 Kept）
	records map[uint]bool
	// byRecords 是按记录认的种子（见 LinkTorrent.ByRecords）
	byRecords map[string]bool
	// stops 是全部根目录（整理以前，包括被别的根包含的）：清空目录时碰到它们就停
	stops       []string
	fingerprint string
}

type linkJob struct {
	view    LinkScanView
	key     string
	plan    linkPlan
	targets hardlink.Targets
	// blockers 是查找时发现的、这次不能删的原因（目录有重复挂载）
	blockers []string
	// restricted 是按记录认、种子里还有这次没选的内容的种子：只算和范围里的记录同一个文件的那些，连数据删时只删种子
	restricted map[string]bool
	// 仅种子页使用，随查找一起过期。保护决定取所有已发出预览的并集。
	preview map[string]PurgeTask
	seen    time.Time
}

// PurgeLocation 识别下载器里同一个 hash 的不同任务，避免任务重建、移动后继续套用旧确认。
type PurgeLocation struct {
	id, save, content string
	added             int64
}

func PurgeLocationOf(t downloader.Torrent) PurgeLocation {
	return PurgeLocation{id: t.ID, save: t.SavePath, content: t.ContentPath, added: t.DateAdded}
}

// PurgeTask 是种子页查找在主机内保存的核对信息，不写进接口。
type PurgeTask struct {
	Location  PurgeLocation
	Protected bool
	KeepData  bool
}

// CheckPurgeTasks 在查找有效期内合并预览（confirmed 为 nil），或在执行前核对
// 这次要删的任务。复用同一编号的客户端不能替另一个客户端解除保护。
func (s *Service) CheckPurgeTasks(id string, tasks map[string]PurgeTask, confirmed map[string]bool) error {
	s.links.mu.Lock()
	defer s.links.mu.Unlock()
	j := s.links.jobs[id]
	if j == nil || j.view.Status != LinkDone {
		return ErrStale
	}
	for key, task := range tasks {
		if loc, ok := j.plan.locations[key]; !ok || loc != task.Location {
			return ErrStale
		}
		if j.preview == nil {
			if confirmed != nil {
				return ErrStale
			}
			continue
		}
		prev, ok := j.preview[key]
		if !ok {
			return ErrStale
		}
		if confirmed != nil {
			if (prev.Protected && !task.Protected && !confirmed[key]) || (prev.KeepData && !task.KeepData) {
				return ErrStale
			}
			continue
		}
		task.Protected = task.Protected || prev.Protected
		task.KeepData = task.KeepData || prev.KeepData
		tasks[key] = task
	}
	if confirmed == nil {
		// 新预览没列出的辅种即使又出现，也不再允许用这个编号删。
		j.preview = maps.Clone(tasks)
	}
	return nil
}

// linkState 是查找任务：jobs 按编号存，queue 是排队的任务（后台协程一个个做）。
type linkState struct {
	mu    sync.Mutex
	jobs  map[string]*linkJob
	queue chan *linkJob
}

func newLinkState() *linkState {
	return &linkState{jobs: map[string]*linkJob{}, queue: make(chan *linkJob, linkQueueSize)}
}

// linkWorker 是后台的查找协程（Start 起、Stop 停）：一次做一个。
func (s *Service) linkWorker(ctx context.Context) {
	for {
		select {
		case <-ctx.Done():
			s.failQueuedLinks("整理入库服务停了，查找没有做")
			return
		case j := <-s.links.queue:
			s.runLinkJob(ctx, j)
		}
	}
}

// failQueuedLinks 把还在排队的任务记成失败（服务停的时候）。
func (s *Service) failQueuedLinks(msg string) {
	for {
		select {
		case j := <-s.links.queue:
			s.links.mu.Lock()
			s.finishLinkJob(j, msg)
			s.links.mu.Unlock()
		default:
			return
		}
	}
}

// finishLinkJob 记下任务做完（msg 不为空时是失败）；调用方持有 links.mu。
func (s *Service) finishLinkJob(j *linkJob, msg string) {
	now := s.cfg.Now()
	j.view.FinishedAt = &now
	if msg != "" {
		j.view.Status, j.view.Error = LinkFailed, msg
		return
	}
	j.view.Status = LinkDone
}

// StartLinkScan 按范围开始查找（后台进行，马上回任务的样子，之后用 LinkScan 看进度）。同一个范围算出的指纹相同、
// 还在排队或进行、或 30 分钟内做完的，直接回那个任务。整理入库服务没有在运行时回 ErrUnavailable。
func (s *Service) StartLinkScan(ctx context.Context, scope LinkScope) (LinkScanView, error) {
	if !s.isRunning() {
		return LinkScanView{}, ErrUnavailable
	}
	plan, err := s.linkPlanFor(ctx, scope)
	if err != nil {
		return LinkScanView{}, err
	}
	s.links.mu.Lock()
	defer s.links.mu.Unlock()
	s.pruneLinkJobsLocked()
	now := s.cfg.Now()
	for _, j := range s.links.jobs {
		// 有下载器读不到的结果不再用：重新查找时重新判断
		if j.plan.fingerprint == plan.fingerprint && j.view.Status != LinkFailed && len(j.view.Unreachable) == 0 {
			j.seen = now
			return j.snapshot(), nil
		}
	}
	id, err := newScanID()
	if err != nil {
		return LinkScanView{}, err
	}
	j := &linkJob{
		view: LinkScanView{
			ID: id, Status: LinkQueued, StartedAt: now, Targets: []hardlink.Target{}, Linked: []LinkedTorrent{}, Unknown: []LinkedTorrent{},
			Problems: []hardlink.Problem{}, Kept: []KeptLink{}, Partial: []LinkedTorrent{}, Unreachable: []string{}, Notes: []string{},
		},
		key: scope.Key, plan: plan, seen: now,
	}
	select {
	case s.links.queue <- j:
	default:
		return LinkScanView{}, fmt.Errorf("%w: 排队的查找太多了，稍后再试", ErrInvalid)
	}
	s.links.jobs[id] = j
	return j.snapshot(), nil
}

// LinkScan 是一次查找的进度与结果（记下看它的时间）；不在了（过了 30 分钟或被挤掉）时回 ErrNotFound。
func (s *Service) LinkScan(id string) (LinkScanView, error) {
	s.links.mu.Lock()
	defer s.links.mu.Unlock()
	s.pruneLinkJobsLocked()
	j := s.links.jobs[id]
	if j == nil {
		return LinkScanView{}, errLinkGone
	}
	j.seen = s.cfg.Now()
	return j.snapshot(), nil
}

var errLinkGone = fmt.Errorf("%w: 查找结果不在了（只留 30 分钟）：重新查找", ErrNotFound)

// CheckLinkScan 核对查找结果还能不能用来删：做完了，并且按 scope 重新算的指纹和查找时一样（库、种子、路径映射都没变）。
// 没做完回 ErrInvalid，变了回 ErrStale。
func (s *Service) CheckLinkScan(ctx context.Context, id string, scope LinkScope) (LinkScanView, error) {
	view, err := s.LinkScan(id)
	if err != nil {
		return LinkScanView{}, err
	}
	if view.Status != LinkDone {
		return LinkScanView{}, fmt.Errorf("%w: 硬链接还没找完", ErrInvalid)
	}
	plan, err := s.linkPlanFor(ctx, scope)
	if err != nil {
		return LinkScanView{}, err
	}
	s.links.mu.Lock()
	j := s.links.jobs[id]
	same := j != nil && j.plan.fingerprint == plan.fingerprint && j.key == scope.Key
	s.links.mu.Unlock()
	if !same {
		return LinkScanView{}, ErrStale
	}
	return view, nil
}

// pruneLinkJobsLocked 丢掉过了保留时间的（不在排队、进行中的），再按最后一次看它的时间只留最近的 maxLinkScans 个。
func (s *Service) pruneLinkJobsLocked() {
	now := s.cfg.Now()
	var done []*linkJob
	for id, j := range s.links.jobs {
		if j.view.Status == LinkQueued || j.view.Status == LinkRunning {
			continue
		}
		if now.Sub(j.seen) > linkKeep {
			delete(s.links.jobs, id)
			continue
		}
		done = append(done, j)
	}
	if len(s.links.jobs) <= maxLinkScans {
		return
	}
	sort.Slice(done, func(a, b int) bool { return done[a].seen.Before(done[b].seen) })
	for _, j := range done {
		if len(s.links.jobs) <= maxLinkScans {
			return
		}
		delete(s.links.jobs, j.view.ID)
	}
}

// snapshot 是任务现在的样子（调用方持有 links.mu）。
func (j *linkJob) snapshot() LinkScanView {
	v := j.view
	v.Key = j.key
	v.RelatedFiles = maps.Clone(j.plan.relatedFiles)
	for id, files := range v.RelatedFiles {
		v.RelatedFiles[id] = slices.Clone(files)
	}
	v.Targets = slices.Clone(v.Targets)
	v.Linked = slices.Clone(v.Linked)
	v.Unknown = slices.Clone(v.Unknown)
	v.Problems = slices.Clone(v.Problems)
	v.Kept = slices.Clone(v.Kept)
	v.Partial = slices.Clone(v.Partial)
	v.Unreachable = slices.Clone(v.Unreachable)
	v.Notes = slices.Clone(v.Notes)
	v.RetainedPaths = slices.Clone(v.RetainedPaths)
	return v
}

// runLinkJob 做一次查找：读已知路径、在根目录里找其他链接、找关联种子。
func (s *Service) runLinkJob(ctx context.Context, j *linkJob) {
	s.links.mu.Lock()
	j.view.Status = LinkRunning
	s.links.mu.Unlock()
	targets, problems := hardlink.Inspect(j.plan.sources)
	restricted := s.restrictTorrents(ctx, targets, j.plan.byRecords)
	dropRestricted(targets, restricted)
	aliases := hardlink.MountProblems(j.plan.roots)
	res := hardlink.Find(ctx, j.plan.roots, targets, hardlink.Options{Progress: func(n int, root string) {
		s.links.mu.Lock()
		j.view.Scanned, j.view.Root = n, root
		s.links.mu.Unlock()
	}})
	keptLinks, pinned, kerr := s.recordLinks(ctx, targets, j.plan.records)
	if kerr != nil {
		s.links.mu.Lock()
		defer s.links.mu.Unlock()
		s.finishLinkJob(j, kerr.Error()+"：没法确认找到的链接是不是整理记录在库里的文件，这次不删")
		return
	}
	kept := keepLinks(targets, keptLinks, pinned)
	det := s.detectLinked(ctx, targets, j.plan.own)
	_, retained := s.linkProtection(ctx, targets, &det)
	blockers := aliasBlockers(aliases)
	s.links.mu.Lock()
	defer s.links.mu.Unlock()
	j.targets, j.blockers, j.restricted = targets, blockers, restricted
	j.view.Kept, j.view.Partial, j.view.Notes = kept, det.partial, det.notes
	j.view.RetainedPaths = retainedList(retained)
	j.view.Unreachable = append(slices.Clone(det.unreachable), blockers...)
	j.view.Scanned, j.view.Root = res.Scanned, ""
	j.view.Incomplete, j.view.Unsupported = res.Incomplete, res.Unsupported
	j.view.Targets = j.view.Targets[:0]
	seen := map[string]bool{}
	for _, t := range targets.Sorted() {
		j.view.Targets = append(j.view.Targets, *t)
		for range t.Extra {
			j.view.ExtraLinks++
			if !seen[t.Key] {
				seen[t.Key] = true
				j.view.ExtraBytes += t.Size
			}
		}
	}
	j.view.Linked, j.view.Unknown = det.linked, det.unknown
	for _, l := range det.linked {
		j.plan.locations[TorrentUseKey(l.DownloaderID, l.Hash)] = l.location
	}
	j.view.Problems = append([]hardlink.Problem{}, slices.Concat(j.plan.problems, problems, res.Problems, aliases, unreachableProblems(det.unreachable))...)
	if ctx.Err() != nil {
		s.finishLinkJob(j, "整理入库服务停了，查找没有做完")
		return
	}
	s.finishLinkJob(j, "")
}

// recordLinks 找出范围以外的整理记录（别的种子或别的条目整理进库的，范围里不删的记录也算）用着的这些文件的路径：
// 在库里的文件（主文件与字幕、原盘等附带的文件）与软链接整理的记录指向的源文件（它没了库里的链接就失效），按路径认。
// kept 是其中找到的其他位置的链接（不删，挪进 Kept），pinned 是其中的已知路径（选中种子的数据文件就是它：种子只删种子，数据留着）；
// 键都是规范化的路径。范围里的记录（scope）删的时候按记录删自己的文件，不在这里。
func (s *Service) recordLinks(ctx context.Context, targets hardlink.Targets, scope map[uint]bool) (kept, pinned map[string]KeptLink, err error) {
	kept, pinned = map[string]KeptLink{}, map[string]KeptLink{}
	extra, known := map[string]hardlink.Link{}, map[string]bool{}
	var paths, fids []string
	for _, t := range targets.Sorted() {
		for _, l := range t.Extra {
			extra[hardlink.Canon(l.Path)] = l
			paths = append(paths, l.Path)
		}
		for _, p := range t.Known {
			known[p] = true
			paths = append(paths, p)
		}
		// 记录里存的是原样的路径（没有解开软链接），也拿它查
		for _, src := range t.Sources {
			paths = append(paths, src.Path)
		}
		if t.FileID != "" {
			fids = append(fids, t.FileID)
		}
	}
	if len(paths) == 0 {
		return kept, pinned, nil
	}
	rows, err := s.recordsUsing(ctx, paths, fids)
	if err != nil {
		return nil, nil, err
	}
	for i := range rows {
		r := &rows[i]
		if scope[r.ID] || !hasLibraryFiles(r) {
			continue
		}
		for _, p := range recordKeepPaths(r) {
			cp := hardlink.Canon(p)
			if l, ok := extra[cp]; ok {
				if _, dup := kept[cp]; !dup {
					kept[cp] = KeptLink{Path: l.Path, Root: l.Root, RecordID: r.ID, Label: recordLabel(r)}
				}
			} else if known[cp] {
				if _, dup := pinned[cp]; !dup {
					pinned[cp] = KeptLink{Path: cp, RecordID: r.ID, Label: recordLabel(r)}
				}
			}
		}
	}
	return kept, pinned, nil
}

// recordsUsing 读路径或文件编号对得上的、没有删的整理记录（库里的文件、源文件是这些路径，或者主文件、附带的文件是这些编号）。
// 分批查：一条查询里的条件太多时 SQLite 报「Expression tree is too large」。
func (s *Service) recordsUsing(ctx context.Context, paths, fids []string) ([]models.MediaTransferHistory, error) {
	const pathBatch, fidBatch = 400, 200
	seen := map[uint]bool{}
	var out []models.MediaTransferHistory
	add := func(where string, args ...any) error {
		var rows []models.MediaTransferHistory
		if err := s.cfg.DB.WithContext(ctx).Where("status <> ? AND ("+where+")", append([]any{models.MediaTransferRemoved}, args...)...).Find(&rows).Error; err != nil {
			return fmt.Errorf("读取整理记录失败: %w", err)
		}
		for _, r := range rows {
			if !seen[r.ID] {
				seen[r.ID] = true
				out = append(out, r)
			}
		}
		return nil
	}
	paths = slices.Compact(slices.Sorted(slices.Values(paths)))
	for chunk := range slices.Chunk(paths, pathBatch) {
		if err := add("target_path IN ? OR source_path IN ?", chunk, chunk); err != nil {
			return nil, err
		}
	}
	for chunk := range slices.Chunk(fids, fidBatch) {
		conds, args := []string{"target_file_id IN ?"}, []any{chunk}
		for _, f := range chunk {
			// 文件编号只有十六进制数字与冒号，不会被当成 LIKE 的通配符；附带的文件记在 extras 里
			conds = append(conds, "extras LIKE ?")
			args = append(args, "%"+f+"%")
		}
		if err := add(strings.Join(conds, " OR "), args...); err != nil {
			return nil, err
		}
	}
	sort.Slice(out, func(a, b int) bool { return out[a].ID < out[b].ID })
	return out, nil
}

// recordKeepPaths 是整理记录用着的文件：库里的主文件（原盘的目标是目录，不算）与附带的文件；软链接整理的，再加上链接指向的源文件。
func recordKeepPaths(r *models.MediaTransferHistory) []string {
	var out []string
	if _, disc := discMain(r); r.TargetPath != "" && !disc {
		out = append(out, r.TargetPath)
	}
	symlink := r.Mode == models.MediaModeSymlink
	if symlink && r.SourcePath != "" {
		out = append(out, r.SourcePath)
	}
	for _, e := range decodeExtras(r.Extras) {
		if e.Target != "" {
			out = append(out, e.Target)
		}
		if symlink && e.Source != "" {
			out = append(out, e.Source)
		}
	}
	return out
}

// keepLinks 把 recordLinks 找出的其他位置的链接从 Extra 挪进 Kept，连同选中种子的数据文件里用着的（pinned）一起回排好序的清单。
func keepLinks(targets hardlink.Targets, kept, pinned map[string]KeptLink) []KeptLink {
	out := []KeptLink{}
	for _, t := range targets {
		rest := []hardlink.Link{}
		for _, l := range t.Extra {
			if k, ok := kept[hardlink.Canon(l.Path)]; ok {
				t.Kept = append(t.Kept, l.Path)
				out = append(out, k)
				continue
			}
			rest = append(rest, l)
		}
		t.Extra = rest
		sort.Strings(t.Kept)
	}
	for _, k := range pinned {
		out = append(out, k)
	}
	sort.Slice(out, func(a, b int) bool { return out[a].Path < out[b].Path })
	return out
}

// restrictTorrents 判断按记录认的种子里哪些还有这次没选的内容：它的正片（视频，不小于整理设置里的样片大小）里有和范围里的记录
// 不是同一个文件的。
func (s *Service) restrictTorrents(ctx context.Context, targets hardlink.Targets, byRecords map[string]bool) map[string]bool {
	out := map[string]bool{}
	if len(byRecords) == 0 {
		return out
	}
	minVideo := int64(DefaultMinVideoMB) << 20
	if set, err := s.Settings(ctx); err == nil && set.MinVideoMB > 0 {
		minVideo = int64(set.MinVideoMB) << 20
	}
	for _, t := range targets {
		inScope := false
		for _, src := range t.Sources {
			if src.Kind == hardlink.SourceRecord {
				inScope = true
				break
			}
		}
		for _, src := range t.Sources {
			key := LinkTorrent{DownloaderID: src.DownloaderID, Hash: src.Hash}.key()
			if src.Kind == hardlink.SourceTorrent && byRecords[key] && !inScope && transfer.IsVideo(src.Path) && t.Size >= minVideo {
				out[key] = true
			}
		}
	}
	return out
}

// dropRestricted 去掉只来自还有没选内容的种子的文件（不是范围里的记录在库里的文件）：这次彻底删除不管它们。
func dropRestricted(targets hardlink.Targets, restricted map[string]bool) {
	if len(restricted) == 0 {
		return
	}
	for key, t := range targets {
		only := true
		for _, src := range t.Sources {
			if src.Kind != hardlink.SourceTorrent || !restricted[LinkTorrent{DownloaderID: src.DownloaderID, Hash: src.Hash}.key()] {
				only = false
				break
			}
		}
		if only {
			delete(targets, key)
		}
	}
}

// linkProtection 记录本次查找不能删除的位置。按路径核对，另一个目录里的同一 inode 可单独处理。
func (s *Service) linkProtection(ctx context.Context, targets hardlink.Targets, det *linkDetect) (zones, retained map[string]string) {
	retained = map[string]string{}
	for _, l := range slices.Concat(det.partial, det.unknown) {
		for _, p := range l.Paths {
			retained[p] = "种子「" + l.Name + "」可能还在用，保留文件"
		}
	}
	if len(targets) == 0 || len(det.unreachable) > 0 {
		return nil, retained
	}
	zones, err := s.disabledZones(ctx)
	if err != nil {
		det.unreachable = append(det.unreachable, err.Error())
		return nil, retained
	}
	if len(zones) == 0 {
		return zones, retained
	}
	hit := map[string]bool{}
	for _, t := range targets {
		for _, p := range targetPaths(t) {
			if name := zoneOf(zones, p); name != "" {
				hit[name] = true
				retained[p] = fmt.Sprintf("在停用的下载器「%s」的目录里，判断不了它的种子在不在用，没有删", name)
			}
		}
	}
	for _, name := range slices.Sorted(maps.Keys(hit)) {
		det.notes = append(det.notes, fmt.Sprintf("停用的下载器「%s」的目录里有这些文件：判断不了它的种子在不在用，里面的链接不删，数据在里面的种子只删种子", name))
	}
	return zones, retained
}

func retainedList(paths map[string]string) []RetainedPath {
	out := make([]RetainedPath, 0, len(paths))
	for _, p := range slices.Sorted(maps.Keys(paths)) {
		out = append(out, RetainedPath{Path: p, Reason: paths[p]})
	}
	return out
}

// aliasBlockers 把重复挂载写成一条「这次做不了」的原因。
func aliasBlockers(problems []hardlink.Problem) []string {
	if len(problems) == 0 {
		return []string{}
	}
	paths := make([]string, 0, len(problems))
	for _, p := range problems {
		paths = append(paths, p.Path)
	}
	return []string{fmt.Sprintf("查找的目录里有同一块盘的重复挂载（%s）：同一个文件有两个路径、认不准，这次彻底删除做不了；请让容器只挂载一次这块盘", strings.Join(paths, "、"))}
}

// recordLabel 是整理记录给人看的写法：《片名》，剧集带上季集；没有片名时用记录编号。
func recordLabel(r *models.MediaTransferHistory) string {
	if r.Title == "" {
		return fmt.Sprintf("整理记录 %d", r.ID)
	}
	if r.MediaType == models.MediaKindTV && r.Episode > 0 {
		return fmt.Sprintf("《%s》S%02dE%02d", r.Title, r.Season, r.Episode)
	}
	return "《" + r.Title + "》"
}

func unreachableProblems(names []string) []hardlink.Problem {
	out := make([]hardlink.Problem, 0, len(names))
	for _, n := range names {
		out = append(out, hardlink.Problem{Reason: n})
	}
	return out
}

// linkPlanFor 按范围算出已知的路径、根目录与指纹（见 linkPlan）。整理记录按「彻底删除」的规则筛：整理好的、硬链接或复制的
// （导入前就有的要 AllowExisting）、库里还是当初整理出的那个文件；别的记成问题，不查找。选中种子的数据文件读下载器的文件列表、
// 按路径映射换成本地路径；读不到的记成问题。
func (s *Service) linkPlanFor(ctx context.Context, scope LinkScope) (linkPlan, error) {
	plan := linkPlan{own: map[string]bool{}, records: map[uint]bool{}, byRecords: map[string]bool{}, locations: map[string]PurgeLocation{}}
	ids := slices.Clone(scope.Records)
	slices.Sort(ids)
	ids = slices.Compact(ids)
	for _, id := range ids {
		plan.records[id] = true
	}
	if len(ids) > 0 {
		var rows []models.MediaTransferHistory
		if err := s.cfg.DB.WithContext(ctx).Where("id IN ?", ids).Order("id").Find(&rows).Error; err != nil {
			return plan, fmt.Errorf("读取整理记录失败: %w", err)
		}
		plan.relatedFiles = make(map[uint][]RelatedFile, len(rows))
		for i := range rows {
			s.recordSource(&plan, &rows[i], scope.AllowExisting)
		}
	}
	var extraRoots []string
	torrents := slices.Clone(scope.Torrents)
	sort.Slice(torrents, func(a, b int) bool { return torrents[a].key() < torrents[b].key() })
	byDL := map[uint][]LinkTorrent{}
	var order []uint
	for _, t := range torrents {
		if plan.own[t.key()] {
			continue
		}
		plan.own[t.key()] = true
		if t.ByRecords {
			plan.byRecords[t.key()] = true
		}
		if _, ok := byDL[t.DownloaderID]; !ok {
			order = append(order, t.DownloaderID)
		}
		byDL[t.DownloaderID] = append(byDL[t.DownloaderID], t)
	}
	for _, id := range order {
		extraRoots = append(extraRoots, s.torrentSources(ctx, &plan, id, byDL[id])...)
	}
	roots, err := s.linkRoots(ctx, extraRoots)
	if err != nil {
		return plan, err
	}
	var rootProblems []hardlink.Problem
	plan.roots, rootProblems = hardlink.NormalizeRoots(roots)
	plan.problems = append(plan.problems, rootProblems...)
	for _, r := range roots {
		if strings.TrimSpace(r) != "" {
			plan.stops = append(plan.stops, r)
		}
	}
	plan.fingerprint = linkFingerprint(scope.Key, plan.sources, plan.roots, plan.byRecords, plan.removalKeys)
	return plan, nil
}

// recordSource 按「彻底删除」的规则把一条整理记录加进已知路径，或者记成问题。
func (s *Service) recordSource(plan *linkPlan, r *models.MediaTransferHistory, allowExisting bool) {
	problem := func(reason string) {
		plan.problems = append(plan.problems, hardlink.Problem{Path: r.TargetPath, Reason: reason})
	}
	switch {
	case r.Status != models.MediaTransferDone || !hasLibraryFiles(r):
		problem("不是整理好的记录，不查找")
		return
	case r.Mode == models.MediaModeMove:
		problem("移动整理的文件是唯一的一份，不删也不查找")
		return
	case r.Mode == models.MediaModeExisting && !allowExisting:
		problem("导入前就有的文件没有勾删，不查找")
		return
	}
	state, related, keys := removalFiles(r)
	plan.removalKeys = append(plan.removalKeys, keys...)
	if len(related) > 0 {
		plan.relatedFiles[r.ID] = related
	}
	_, disc := discMain(r)
	switch {
	case r.Mode == models.MediaModeSymlink:
		problem("软链接整理的：链接本身不查找（它指向的种子文件照常查找）")
	case disc:
		problem("原盘不查找其他链接")
	case state != FileOurs:
		problem("库里的文件不在了或换成了别的，不查找")
	default:
		plan.sources = append(plan.sources, hardlink.Source{
			Kind: hardlink.SourceRecord, RecordID: r.ID, Path: r.TargetPath, ExpectFileID: r.TargetFileID,
		})
	}
	// 主视频不在或已更换时，记录里的字幕和刮削文件仍可能被删，须独立核对它们的共享关系。
	for _, e := range decodeExtras(r.Extras) {
		if e.Kind == extraDisc || e.FileID == "" || e.Target == "" {
			continue
		}
		if r.Mode == models.MediaModeSymlink && e.Kind != extraMeta && e.Kind != extraSiteSub {
			continue
		}
		plan.sources = append(plan.sources, hardlink.Source{
			Kind: hardlink.SourceRecord, RecordID: r.ID, Path: e.Target, ExpectFileID: e.FileID,
		})
	}
}

// torrentSources 读一台下载器里选中种子的数据文件，加进已知路径；回它们映射后的保存目录（加进根目录）。
func (s *Service) torrentSources(ctx context.Context, plan *linkPlan, id uint, list []LinkTorrent) []string {
	problem := func(t LinkTorrent, reason string) {
		plan.problems = append(plan.problems, hardlink.Problem{Path: t.Hash, Reason: reason})
	}
	if s.cfg.Downloaders == nil {
		for _, t := range list {
			problem(t, "下载器服务没有启动，不查找这个种子的文件")
		}
		return nil
	}
	dl, setting, err := s.cfg.Downloaders.Get(ctx, id)
	if err != nil {
		for _, t := range list {
			problem(t, fmt.Sprintf("连不上下载器（编号 %d），不查找这个种子的文件", id))
		}
		return nil
	}
	all, err := dl.GetAllTorrents()
	if err != nil {
		for _, t := range list {
			problem(t, fmt.Sprintf("读不到下载器「%s」的种子，不查找这个种子的文件", setting.Name))
		}
		return nil
	}
	maps, err := s.pathMaps(ctx, id)
	if err != nil {
		for _, t := range list {
			problem(t, "读不到路径映射，不查找这个种子的文件")
		}
		return nil
	}
	byHash := make(map[string]downloader.Torrent, len(all))
	for _, t := range all {
		byHash[strings.ToLower(t.InfoHash)] = t
	}
	var roots []string
	for _, want := range list {
		t, ok := byHash[strings.ToLower(want.Hash)]
		if !ok {
			problem(want, "下载器里已经没有这个种子了")
			continue
		}
		plan.locations[want.key()] = PurgeLocationOf(t)
		files, ferr := dl.GetTorrentFiles(t.ID)
		if ferr != nil || len(files) == 0 {
			problem(want, fmt.Sprintf("读不到种子「%s」的文件列表，不查找它的其他链接（种子照常可以删）", t.Name))
			continue
		}
		save, _ := models.MapTransferPath(maps, t.SavePath)
		roots = append(roots, save)
		for _, f := range files {
			local, _ := models.MapTransferPath(maps, joinRemote(t.SavePath, f.Name))
			plan.sources = append(plan.sources, hardlink.Source{
				Kind: hardlink.SourceTorrent, DownloaderID: id, Hash: strings.ToLower(want.Hash), Path: local,
			})
		}
	}
	return roots
}

// joinRemote 拼下载器里的路径（同 DataSharing：保存路径 + / + 文件名）。
func joinRemote(dir, name string) string {
	return strings.TrimRight(dir, "/\\") + "/" + name
}

// linkRoots 是查找的根目录：全部媒体库目录、目录监控目录、启用的下载器的路径映射的本地目录，加上选中种子的保存目录。
// 停用的下载器读不到，判断不了它的种子在不在用找到的文件，它的路径映射不当根目录。
func (s *Service) linkRoots(ctx context.Context, extra []string) ([]string, error) {
	db := s.cfg.DB.WithContext(ctx)
	var libs []models.MediaLibrary
	if err := db.Find(&libs).Error; err != nil {
		return nil, fmt.Errorf("读取媒体库失败: %w", err)
	}
	var dirs []models.MediaWatchDir
	if err := db.Find(&dirs).Error; err != nil {
		return nil, fmt.Errorf("读取目录监控失败: %w", err)
	}
	var maps []models.MediaPathMap
	if err := db.Find(&maps).Error; err != nil {
		return nil, fmt.Errorf("读取路径映射失败: %w", err)
	}
	enabled := map[uint]bool{}
	if s.cfg.Downloaders != nil {
		if list, err := s.cfg.Downloaders.List(ctx); err == nil {
			for _, d := range list {
				enabled[d.ID] = true
			}
		}
	}
	out := slices.Clone(extra)
	for _, l := range libs {
		out = append(out, l.Path)
	}
	for _, d := range dirs {
		out = append(out, d.Path)
	}
	for _, m := range maps {
		if enabled[m.DownloaderID] {
			out = append(out, m.LocalPrefix)
		}
	}
	return out, nil
}

// disabledZones 是停用的下载器的路径映射的本地目录（规范化的路径 → 下载器名字）：pt-tools 读不到这些下载器，判断不了它们的种子
// 在不在用里面的文件。无法确定范围时停止彻底删除，不能把读取失败当成没有受保护的目录。
func (s *Service) disabledZones(ctx context.Context) (map[string]string, error) {
	out := map[string]string{}
	if s.cfg.Downloaders == nil {
		return nil, errors.New("无法核对停用目录，下载器服务没有启动")
	}
	list, err := s.cfg.Downloaders.List(ctx)
	if err != nil {
		return nil, fmt.Errorf("核对停用目录时读取下载器列表失败: %w", err)
	}
	enabled := map[uint]bool{}
	for _, d := range list {
		enabled[d.ID] = true
	}
	var maps []models.MediaPathMap
	if err := s.cfg.DB.WithContext(ctx).Find(&maps).Error; err != nil {
		return nil, fmt.Errorf("核对停用目录时读取路径映射失败: %w", err)
	}
	names := map[uint]string{}
	var ids []uint
	for _, m := range maps {
		if !enabled[m.DownloaderID] && strings.TrimSpace(m.LocalPrefix) != "" {
			ids = append(ids, m.DownloaderID)
		}
	}
	if len(ids) > 0 {
		var settings []models.DownloaderSetting
		if err := s.cfg.DB.WithContext(ctx).Where("id IN ?", ids).Find(&settings).Error; err == nil {
			for _, d := range settings {
				names[d.ID] = d.Name
			}
		}
	}
	for _, m := range maps {
		if enabled[m.DownloaderID] || strings.TrimSpace(m.LocalPrefix) == "" {
			continue
		}
		name := names[m.DownloaderID]
		if name == "" {
			name = fmt.Sprintf("编号 %d", m.DownloaderID)
		}
		out[hardlink.Canon(m.LocalPrefix)] = name
	}
	return out, nil
}

// linkFingerprint 是范围、已知路径（来源、编号、路径、预期编号）与根目录的摘要：查找以后它们变了，就不能用这次的结果删。
func linkFingerprint(key string, sources []hardlink.Source, roots []string, byRecords map[string]bool, removalKeys []string) string {
	lines := make([]string, 0, len(sources)+len(byRecords)+len(removalKeys))
	for _, k := range removalKeys {
		lines = append(lines, "removal|"+k)
	}
	for _, src := range sources {
		lines = append(lines, fmt.Sprintf("%s|%d|%d|%s|%s|%s", src.Kind, src.RecordID, src.DownloaderID, src.Hash, src.Path, src.ExpectFileID))
	}
	for k := range byRecords {
		lines = append(lines, "by-records|"+k)
	}
	sort.Strings(lines)
	h := sha256.New()
	fmt.Fprintf(h, "%s\n%s\n%s", key, strings.Join(lines, "\n"), strings.Join(roots, "\n"))
	return hex.EncodeToString(h.Sum(nil))
}

// linkDetect 是一次关联种子的判断（见 detectLinked）。
type linkDetect struct {
	linked, partial, unknown []LinkedTorrent
	unreachable, notes       []string
}

// detectLinked 找用着这些文件（已知与找到的路径，不算 Kept）的别的种子（skip 里的不算）：数据路径（按路径映射换成本地路径，
// 不改大小写）等于或包含某个路径的种子是候选，读它的文件列表，有文件的路径在里面、文件编号也相同的算用着；它的文件都在这些路径里
// （本地不存在的文件不算）的是 linked，还有别的文件的是 partial。读不到文件列表的记成 unknown（数据路径下涉及的路径都算上）。
// 无法映射到本地时，显示名可能改过，按文件列表的文件名和大小判断。无法完成核对时不能声称这些文件没人用。
// 读不到的下载器写进 unreachable。
func (s *Service) detectLinked(ctx context.Context, targets hardlink.Targets, skip map[string]bool) linkDetect {
	out := linkDetect{linked: []LinkedTorrent{}, partial: []LinkedTorrent{}, unknown: []LinkedTorrent{}, unreachable: []string{}, notes: []string{}}
	idx := newPathIndex(targets)
	if len(idx.fileID) == 0 {
		return out
	}
	if s.cfg.Downloaders == nil {
		out.unreachable = append(out.unreachable, "下载器服务没有启动，判断不了别的种子在不在用这些文件")
		return out
	}
	settings, err := s.cfg.Downloaders.List(ctx)
	if err != nil {
		out.unreachable = append(out.unreachable, "读不到下载器列表："+err.Error())
		return out
	}
	left := downloader.MediaFileListLimit
	for _, setting := range settings {
		if ctx.Err() != nil {
			out.unreachable = append(out.unreachable, "查找被取消了")
			return out
		}
		dl, _, gerr := s.cfg.Downloaders.Get(ctx, setting.ID)
		if gerr != nil {
			out.unreachable = append(out.unreachable, fmt.Sprintf("连不上下载器「%s」", setting.Name))
			continue
		}
		all, lerr := dl.GetAllTorrents()
		if lerr != nil {
			out.unreachable = append(out.unreachable, fmt.Sprintf("读不到下载器「%s」的种子", setting.Name))
			continue
		}
		maps, merr := s.pathMaps(ctx, setting.ID)
		if merr != nil {
			out.unreachable = append(out.unreachable, fmt.Sprintf("读不到下载器「%s」的路径映射", setting.Name))
			continue
		}
		// 没有内容路径时，只能按保存目录过滤候选。共用一个保存目录的任务只核对一次目录范围。
		saveDirs := map[string]linkScopePaths{}
		unmapped, guessed, unchecked := 0, 0, 0
		for _, t := range all {
			if ctx.Err() != nil {
				out.unreachable = append(out.unreachable, "查找被取消了")
				return out
			}
			if skip[LinkTorrent{DownloaderID: setting.ID, Hash: t.InfoHash}.key()] {
				continue
			}
			content := strings.TrimSpace(t.ContentPath)
			var scope linkScopePaths
			if content == "" {
				save := strings.TrimSpace(t.SavePath)
				var ok bool
				if scope, ok = saveDirs[save]; !ok {
					scope = idx.scopePaths(save, maps, true)
					saveDirs[save] = scope
				}
			} else {
				scope = idx.scopePaths(content, maps, false)
			}
			if scope.visible && len(scope.under) == 0 {
				continue
			}
			if content == "" || !scope.visible {
				if left == 0 {
					unchecked++
					continue
				}
				left--
			}
			files, ferr := dl.GetTorrentFiles(t.ID)
			if ctx.Err() != nil {
				out.unreachable = append(out.unreachable, "查找被取消了")
				return out
			}
			ref := LinkedTorrent{DownloaderID: setting.ID, Downloader: setting.Name, Hash: strings.ToLower(t.InfoHash), Name: t.Name}
			if !scope.visible {
				unmapped++
				paths, checked := idx.possiblePaths(files)
				if ferr != nil || !checked {
					unchecked++
				} else if len(paths) > 0 {
					ref.Paths, ref.Reason = paths, "路径换不成本地路径，文件名与大小对得上"
					out.unknown = append(out.unknown, ref)
					guessed++
				}
				continue
			}
			if ferr != nil || len(files) == 0 || strings.TrimSpace(t.SavePath) == "" || slices.ContainsFunc(files, func(f downloader.TorrentFile) bool { return strings.TrimSpace(f.Name) == "" }) {
				ref.Paths, ref.Reason = scope.under, "读不到文件列表或缺少路径信息"
				out.unknown = append(out.unknown, ref)
				continue
			}
			for _, f := range files {
				fl, _ := models.MapTransferPath(maps, joinRemote(t.SavePath, f.Name))
				p := hardlink.Canon(fl)
				if want, ok := idx.fileID[p]; ok {
					if cur, ierr := transfer.FileID(p); ierr == nil && cur == want {
						if !slices.Contains(ref.Paths, p) {
							ref.Paths = append(ref.Paths, p)
						}
						continue
					}
				}
				if info, serr := os.Lstat(p); serr == nil && info.Mode().IsRegular() {
					ref.Other++
					ref.OtherBytes += f.Size
				}
			}
			if len(ref.Paths) == 0 {
				continue
			}
			sort.Strings(ref.Paths)
			if ref.Other > 0 {
				out.partial = append(out.partial, ref)
			} else {
				ref.location = PurgeLocationOf(t)
				out.linked = append(out.linked, ref)
			}
		}
		// 只有每个文件列表都已读到并比对过，才能报告没有匹配。范围不明时沿用彻底删除的阻止机制。
		switch {
		case unchecked > 0:
			out.unreachable = append(out.unreachable, fmt.Sprintf("下载器「%s」有 %d 个种子的文件列表未核实（读取失败、信息不全或超过每轮 %d 个的核对上限），请检查下载器和路径映射", setting.Name, unchecked, downloader.MediaFileListLimit))
		case unmapped > 0 && guessed == 0:
			out.notes = append(out.notes, fmt.Sprintf("下载器「%s」有 %d 个种子在 pt-tools 看不到的目录里（没挂进 pt-tools，或者没配路径映射）：逐个核对文件名和大小后均未匹配，不影响这次删除", setting.Name, unmapped))
		case unmapped > 0:
			out.notes = append(out.notes, fmt.Sprintf("下载器「%s」有 %d 个种子的路径换不成本地路径（没有对应的路径映射）：逐个核对文件名和大小后，其中 %d 个可能在用这些文件，配上路径映射才能确认", setting.Name, unmapped, guessed))
		}
	}
	return out
}

// 没有内容路径时，显示名不能作为实际文件名使用。用保存目录确定可能涉及的路径，
// 只对范围内的任务读取文件列表，再用保存目录和列表里的真实相对路径逐项核对。
type linkScopePaths struct {
	visible bool
	under   []string
}

func (idx pathIndex) scopePaths(raw string, maps []models.DownloaderPathMap, saveDir bool) linkScopePaths {
	if raw == "" {
		return linkScopePaths{}
	}
	local, mapped := models.MapTransferPath(maps, raw)
	if saveDir {
		// 保存目录自身也可能是软链接，子文件的规范路径会解开它。
		if real, err := filepath.EvalSymlinks(local); err == nil {
			local = real
		} else if !mapped {
			return linkScopePaths{}
		}
	} else if !mapped {
		if _, err := os.Lstat(local); err != nil {
			return linkScopePaths{}
		}
	}
	under := idx.under(hardlink.Canon(local))
	if saveDir {
		// 文件列表中的子目录可能命中比保存目录更长的映射，沿用 MapTransferPath 的整段前缀匹配。
		parent := []models.DownloaderPathMap{{SourcePrefix: raw}}
		for _, m := range maps {
			if _, inside := models.MapTransferPath(parent, m.SourcePrefix); !inside || m.TargetPrefix == local {
				continue
			}
			under = append(under, idx.under(hardlink.Canon(m.TargetPrefix))...)
		}
		slices.Sort(under)
		under = slices.Compact(under)
	}
	return linkScopePaths{visible: true, under: under}
}

// pathIndex 是关联种子判断用的路径：每个路径的文件编号与大小，按文件名找路径。
type pathIndex struct {
	fileID map[string]string
	size   map[string]int64
	byName map[string][]string
}

func newPathIndex(targets hardlink.Targets) pathIndex {
	idx := pathIndex{fileID: map[string]string{}, size: map[string]int64{}, byName: map[string][]string{}}
	add := func(t *hardlink.Target, p string) {
		if _, ok := idx.fileID[p]; ok {
			return
		}
		idx.fileID[p], idx.size[p] = t.FileID, t.Size
		idx.byName[filepath.Base(p)] = append(idx.byName[filepath.Base(p)], p)
	}
	for _, t := range targets.Sorted() {
		for _, p := range t.Known {
			add(t, p)
		}
		for _, l := range t.Extra {
			add(t, l.Path)
		}
	}
	return idx
}

// under 是在 dir 里面（或就是 dir）的路径，排好序。
func (idx pathIndex) under(dir string) []string {
	var out []string
	for p := range idx.fileID {
		if hardlink.Within(dir, p) {
			out = append(out, p)
		}
	}
	sort.Strings(out)
	return out
}

// possiblePaths 用文件名和大小比对未映射种子。第二个返回值区分已核对未命中与缺少可靠的文件信息。
func (idx pathIndex) possiblePaths(files []downloader.TorrentFile) ([]string, bool) {
	var hit []string
	for _, f := range files {
		base := path.Base(strings.ReplaceAll(f.Name, "\\", "/"))
		if strings.TrimSpace(base) == "" || base == "." || base == ".." || base == "/" || f.Size < 0 {
			return nil, false
		}
		for _, p := range idx.byName[base] {
			// 下载器未给大小时字段也是 0，不能据此排除同名的非空目标。
			if f.Size == 0 && idx.size[p] > 0 {
				return nil, false
			}
			if idx.size[p] == f.Size {
				hit = append(hit, p)
			}
		}
	}
	slices.Sort(hit)
	return slices.Compact(hit), len(files) > 0
}

// LinkStep 是删一个找到的链接的结果。Skipped 是有意不删的（还有种子在用或可能在用、是整理记录在库里的文件、在停用的下载器的目录里），
// 不算没做成；下载器读不到、文件换了、删不掉的是没做成。
type LinkStep struct {
	Path        string `json:"path"`
	OK          bool   `json:"ok"`
	Skipped     bool   `json:"skipped,omitempty"`
	Message     string `json:"message"`
	RemovedDirs int    `json:"removed_dirs,omitempty"`
}

// TargetLeft 是删完以后一个文件还剩下的：还在的路径（文件编号相同才算）与看不到的位置的链接数（Missing 为 nil 是不知道）。
type TargetLeft struct {
	Key       string   `json:"key"`
	Size      int64    `json:"size"`
	Remaining []string `json:"remaining"`
	Missing   *int     `json:"missing"`
}

// LinkPurge 是删除找到的链接的结果：每一步、每个文件还剩下的与腾出的空间（所有链接都删掉了的文件的大小之和）。
type LinkPurge struct {
	Steps       []LinkStep   `json:"steps"`
	Left        []TargetLeft `json:"left"`
	FreedBytes  int64        `json:"freed_bytes"`
	Incomplete  bool         `json:"incomplete"`
	Unsupported bool         `json:"unsupported"`
}

// PurgeLinks 删查找到的其他位置的链接（种子与整理记录已经删完以后调用；deleted 是这次连数据删掉的种子，等它们的数据消失）。
// 删之前现读各下载器重新判断：还在用某个路径的种子（包括没删成的、查找以后才出现的）与读不到文件列表、数据目录里有这个路径的种子，
// 它们涉及的路径不删；有下载器读不到时这次一个都不删。每个路径用 hardlink.RemoveBeneath 核对后删（不跟随软链接、文件编号要相同），
// 顺带删掉变空的目录。最后核对每个文件还剩下的。
func (s *Service) PurgeLinks(ctx context.Context, id string, deleted []LinkTorrent, retained ...string) (*LinkPurge, error) {
	s.links.mu.Lock()
	j := s.links.jobs[id]
	var targets hardlink.Targets
	var view LinkScanView
	var records map[uint]bool
	var blockers, stops []string
	if j != nil {
		j.seen = s.cfg.Now()
		targets, view, records, blockers, stops = j.targets, j.snapshot(), j.plan.records, slices.Clone(j.blockers), j.plan.stops
	}
	s.links.mu.Unlock()
	if j == nil {
		return nil, errLinkGone
	}
	if view.Status != LinkDone || targets == nil {
		return nil, fmt.Errorf("%w: 硬链接还没找完", ErrInvalid)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	out := &LinkPurge{Steps: []LinkStep{}, Left: []TargetLeft{}, Incomplete: view.Incomplete, Unsupported: view.Unsupported}
	s.waitDeleted(ctx, targets, deleted)
	det := s.detectLinked(ctx, targets, nil)
	blocked := append(slices.Clone(det.unreachable), blockers...)
	// 现在的整理记录：查找以后才整理进库、正好用着某个链接的，也不删
	kept, _, kerr := s.recordLinks(ctx, targets, records)
	if kerr != nil {
		blocked = append(blocked, kerr.Error())
	}
	protect := map[string]string{}
	for _, h := range view.RetainedPaths {
		protect[h.Path] = h.Reason
	}
	for _, p := range retained {
		protect[hardlink.Canon(p)] = "按本次选择保留下载数据"
	}
	for _, l := range slices.Concat(det.linked, det.partial) {
		for _, p := range l.Paths {
			protect[p] = fmt.Sprintf("种子「%s」还在用它，没有删", l.Name)
		}
	}
	for _, u := range det.unknown {
		for _, p := range u.Paths {
			if protect[p] == "" {
				protect[p] = fmt.Sprintf("种子「%s」可能还在用它（%s），没有删", u.Name, u.Reason)
			}
		}
	}
	for p, k := range kept {
		protect[p] = fmt.Sprintf("是整理记录%s在库里的文件，没有删", k.Label)
	}
	zones, zerr := s.disabledZones(ctx)
	if zerr != nil {
		blocked = append(blocked, zerr.Error())
	}
	for _, t := range targets.Sorted() {
		for _, l := range t.Extra {
			st := LinkStep{Path: l.Path}
			switch {
			case len(blocked) > 0:
				st.Message = strings.Join(blocked, "；") + "：这次不删其他位置的链接"
			case protect[hardlink.Canon(l.Path)] != "":
				st.Skipped, st.Message = true, protect[hardlink.Canon(l.Path)]
			case zoneOf(zones, l.Path) != "":
				st.Skipped, st.Message = true, fmt.Sprintf("在停用的下载器「%s」的目录里，判断不了它的种子在不在用，没有删", zoneOf(zones, l.Path))
			default:
				st = removeLink(l, t.FileID, stops)
			}
			out.Steps = append(out.Steps, st)
		}
	}
	for _, t := range targets.Sorted() {
		left := targetLeft(t)
		if len(left.Remaining) == 0 && left.Missing != nil && *left.Missing == 0 {
			out.FreedBytes += t.Size
		}
		out.Left = append(out.Left, left)
	}
	s.cfg.Logger.Infof("[整理入库] 彻底删除：删了 %d 个其他位置的链接（共 %d 个，有意不删 %d 个），腾出 %d 字节",
		okSteps(out.Steps), len(out.Steps), skippedSteps(out.Steps), out.FreedBytes)
	return out, nil
}

// targetLeft 是删完以后一个文件还剩下的：已知、找到与不删的路径里还是这个文件（同一个 inode）的，看不到的位置的链接数
// （还有路径在时按现在的链接数算，都不在了时用查找时的）。
func targetLeft(t *hardlink.Target) TargetLeft {
	left := TargetLeft{Key: t.Key, Size: t.Size, Remaining: []string{}, Missing: t.Missing}
	var nlink uint64
	nlinkKnown := false
	for _, p := range targetPaths(t) {
		if key, n, known, err := hardlink.Stat(p); err == nil && key == t.Key {
			left.Remaining = append(left.Remaining, p)
			nlink, nlinkKnown = n, known
		}
	}
	if len(left.Remaining) > 0 && nlinkKnown {
		missing := max(int(nlink)-len(left.Remaining), 0)
		left.Missing = &missing
	}
	return left
}

// removeLink 删一个找到的链接（见 hardlink.RemoveBeneath，清空目录时碰到 stops 里的根目录就停），写成一步的结果。
func removeLink(l hardlink.Link, fileID string, stops []string) LinkStep {
	st := LinkStep{Path: l.Path}
	n, err := hardlink.RemoveBeneath(l.Root, l.Path, fileID, stops...)
	switch {
	case err == nil:
		st.OK, st.Message, st.RemovedDirs = true, "删了", n
		if n > 0 {
			st.Message = fmt.Sprintf("删了，顺带删了 %d 个空目录", n)
		}
	case errors.Is(err, os.ErrNotExist):
		st.OK, st.Message = true, "已经不在了"
	case errors.Is(err, hardlink.ErrChanged):
		st.Message = "换成了别的文件或改过，没有删"
	case errors.Is(err, hardlink.ErrOutside):
		st.Message = "不在允许的目录里，或者路径里有软链接，没有删"
	case errors.Is(err, hardlink.ErrUnsupported):
		st.Message = "这个系统上删不了其他位置的链接"
	default:
		st.Message = err.Error()
	}
	return st
}

func okSteps(steps []LinkStep) int {
	n := 0
	for _, st := range steps {
		if st.OK {
			n++
		}
	}
	return n
}

func skippedSteps(steps []LinkStep) int {
	n := 0
	for _, st := range steps {
		if st.Skipped {
			n++
		}
	}
	return n
}

// targetPaths 是一个文件的全部已知、找到与不删的路径。
func targetPaths(t *hardlink.Target) []string {
	out := slices.Concat(t.Known, t.Kept)
	for _, l := range t.Extra {
		out = append(out, l.Path)
	}
	return out
}

// waitDeleted 等连数据删掉的种子的数据文件消失（下载器删数据是异步的），最多 linkWait。
func (s *Service) waitDeleted(ctx context.Context, targets hardlink.Targets, deleted []LinkTorrent) {
	if len(deleted) == 0 {
		return
	}
	gone := map[string]bool{}
	for _, d := range deleted {
		gone[d.key()] = true
	}
	var watch []string
	for _, t := range targets {
		for _, src := range t.Sources {
			if src.Kind == hardlink.SourceTorrent && gone[LinkTorrent{DownloaderID: src.DownloaderID, Hash: src.Hash}.key()] {
				watch = append(watch, src.Path)
			}
		}
	}
	deadline := time.Now().Add(linkWait)
	for {
		still := false
		for _, p := range watch {
			if _, err := os.Lstat(p); err == nil {
				still = true
				break
			}
		}
		if !still || time.Now().After(deadline) {
			return
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(time.Second):
		}
	}
}

// PurgeCheck 是删除前现读的复查（规则同查找时，选中的种子不算）：Linked 是现在仍在用这些文件、文件都在这次范围里的种子
// （可以当成这次的种子一起删），Partial 是用着一部分、还有别的文件的种子，Unknown 是读不到文件列表或路径换不成本地路径、
// 可能在用的种子（这两种不删，它们用着的路径也不删）。Unreachable 不为空时（有下载器读不到、目录有重复挂载、读不到整理记录）
// 这次不该删。Uses 是每个种子（下载器编号|hash，hash 小写）用着的路径：选中的种子是它的数据文件，别的是查到的；
// Pinned 是选中种子的数据文件里、范围以外的整理记录用着的（在库里就是它，或者软链接指向它）：这些种子只删种子，数据留着。
// Restricted 是按记录认、种子里还有这次没选的内容的种子（连数据删时只删种子）；Zones 是停用的下载器的目录（路径 → 下载器名字）：
// 判断不了它的种子在不在用，数据在里面的种子只删种子。
type PurgeCheck struct {
	Linked      []LinkedTorrent
	Partial     []LinkedTorrent
	Unknown     []LinkedTorrent
	Unreachable []string
	Uses        map[string][]string
	Pinned      map[string]KeptLink
	Restricted  map[string]bool
	Zones       map[string]string
	// Retained 只增加，不随任务移除、目录重新启用而撤销。RecordIDs 用来在删记录前查同一位置的冲突。
	Retained  map[string]string
	RecordIDs map[string][]uint
	// RemovalKeys 供调用方在删除锁内再次检查整理记录，空表表示没有确认可删的库文件。
	RemovalKeys map[string]bool
	Notes       []string
}

// ZoneOf 是路径所在的停用的下载器的名字（不在时为空）。
func (c *PurgeCheck) ZoneOf(p string) string {
	return zoneOf(c.Zones, p)
}

func zoneOf(zones map[string]string, p string) string {
	for dir, name := range zones {
		if hardlink.Within(dir, p) {
			return name
		}
	}
	return ""
}

// ForgetLinkScan 丢掉一次查找（删除时发现它已经过时）：之后同一个范围再查是新的一次。
func (s *Service) ForgetLinkScan(id string) {
	s.links.mu.Lock()
	defer s.links.mu.Unlock()
	if j := s.links.jobs[id]; j != nil && j.view.Status != LinkQueued && j.view.Status != LinkRunning {
		delete(s.links.jobs, id)
	}
}

// TorrentUseKey 是 PurgeCheck.Uses 的键。
func TorrentUseKey(downloaderID uint, hash string) string {
	return LinkTorrent{DownloaderID: downloaderID, Hash: hash}.key()
}

// PurgeCheck 按现在的下载器与整理记录复查一次做完的查找（见 PurgeCheck 类型）。
func (s *Service) PurgeCheck(ctx context.Context, id string) (*PurgeCheck, error) {
	s.links.mu.Lock()
	j := s.links.jobs[id]
	var targets hardlink.Targets
	var own, restricted map[string]bool
	var listed []LinkedTorrent
	var records map[uint]bool
	var blockers []string
	done := false
	if j != nil {
		j.seen = s.cfg.Now()
		targets, own, records, blockers, done = j.targets, j.plan.own, j.plan.records, slices.Clone(j.blockers), j.view.Status == LinkDone
		restricted = maps.Clone(j.restricted)
		listed = slices.Clone(j.view.Linked)
	}
	s.links.mu.Unlock()
	if j == nil {
		return nil, errLinkGone
	}
	if !done || targets == nil {
		return nil, fmt.Errorf("%w: 硬链接还没找完", ErrInvalid)
	}
	det := s.detectLinked(ctx, targets, own)
	zones, retained := s.linkProtection(ctx, targets, &det)
	out := &PurgeCheck{
		Linked: det.linked, Partial: det.partial, Unknown: det.unknown, Unreachable: append(slices.Clone(det.unreachable), blockers...),
		Uses: map[string][]string{}, Pinned: map[string]KeptLink{}, Restricted: restricted, Zones: zones,
		Retained: retained, RecordIDs: map[string][]uint{}, Notes: det.notes,
	}
	out.RemovalKeys = make(map[string]bool, len(j.plan.removalKeys))
	for _, k := range j.plan.removalKeys {
		out.RemovalKeys[k] = true
	}
	if out.Restricted == nil {
		out.Restricted = map[string]bool{}
	}
	for _, t := range targets {
		for _, src := range t.Sources {
			p := hardlink.Canon(src.Path)
			switch src.Kind {
			case hardlink.SourceTorrent:
				k := TorrentUseKey(src.DownloaderID, src.Hash)
				out.Uses[k] = append(out.Uses[k], p)
			case hardlink.SourceRecord:
				out.RecordIDs[p] = append(out.RecordIDs[p], src.RecordID)
			}
		}
	}
	for _, l := range slices.Concat(det.linked, det.partial, det.unknown) {
		k := TorrentUseKey(l.DownloaderID, l.Hash)
		out.Uses[k] = append(out.Uses[k], l.Paths...)
	}
	kept, pinned, err := s.recordLinks(ctx, targets, records)
	for p, record := range kept {
		out.Retained[p] = "是整理记录" + record.Label + "在库里的文件，没有删"
	}
	if err != nil {
		out.Unreachable = append(out.Unreachable, err.Error()+"：判断不了这些文件是不是别的整理记录在用")
	}
	if pinned != nil {
		out.Pinned = pinned
	}
	if len(out.Unreachable) == 0 {
		out.holdChangedLinks(listed)
		s.links.mu.Lock()
		defer s.links.mu.Unlock()
		if s.links.jobs[id] != j {
			return nil, errLinkGone
		}
		for _, h := range j.view.RetainedPaths {
			out.Retained[h.Path] = h.Reason
		}
		j.view.RetainedPaths = retainedList(out.Retained)
	}
	return out, nil
}

// holdChangedLinks 保护查找后才出现的辅种和原有辅种消失或改位置后留下的文件。
// 同一次查找再次复查时，即使任务已经不在下载器里，也不能放开这些位置。
func (c *PurgeCheck) holdChangedLinks(listed []LinkedTorrent) {
	type use struct{ key, path string }
	before := map[use]bool{}
	for _, l := range listed {
		k := TorrentUseKey(l.DownloaderID, l.Hash)
		for _, p := range l.Paths {
			before[use{k, p}] = true
		}
	}
	for _, l := range c.Linked {
		k := TorrentUseKey(l.DownloaderID, l.Hash)
		for _, p := range l.Paths {
			u := use{k, p}
			if !before[u] {
				c.Retained[p] = "查找后才有辅种用到这个位置，本次保留"
			}
			delete(before, u)
		}
	}
	for u := range before {
		c.Retained[u.path] = "查找时有辅种在用，任务或路径已变化，保留原文件"
	}
}

// RetainedPaths 返回本次查找累计需要保留的路径。
func (c *PurgeCheck) RetainedPaths() []RetainedPath { return retainedList(c.Retained) }
