package organize

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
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

// LinkTorrent 认一个下载器里的种子。
type LinkTorrent struct {
	DownloaderID uint   `json:"downloader_id"`
	Hash         string `json:"hash"`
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

// LinkedTorrent 是用着找到的文件的别的种子：Linked 里的是证明了（文件列表里有这个路径、文件编号相同）的，
// Unknown 里的是读不到文件列表、数据目录里又有这些文件的（Reason 写明）。Paths 是它涉及的路径。
type LinkedTorrent struct {
	DownloaderID uint     `json:"downloader_id"`
	Downloader   string   `json:"downloader"`
	Hash         string   `json:"hash"`
	Name         string   `json:"name"`
	Paths        []string `json:"paths"`
	Reason       string   `json:"reason,omitempty"`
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
	// Kept 是找到的链接里整理记录在库里的文件（不在这次删除的范围里）：彻底删除不删它们，删完它们还在
	Kept []KeptLink `json:"kept"`
	// ExtraLinks、ExtraBytes 是找到的其他位置的链接数与它们（去重后的文件）的大小（不算 Kept）
	ExtraLinks int        `json:"extra_links"`
	ExtraBytes int64      `json:"extra_bytes"`
	StartedAt  time.Time  `json:"started_at"`
	FinishedAt *time.Time `json:"finished_at,omitempty"`
}

// linkPlan 是按范围算出的查找内容：已知的路径（带来源与预期编号）、根目录、没进查找的问题、选中的种子与指纹。
type linkPlan struct {
	sources  []hardlink.Source
	roots    []string
	problems []hardlink.Problem
	own      map[string]bool
	// records 是范围里的整理记录（删的时候按记录删它们的文件，不当成 Kept）
	records     map[uint]bool
	fingerprint string
}

type linkJob struct {
	view    LinkScanView
	key     string
	plan    linkPlan
	targets hardlink.Targets
	seen    time.Time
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
		if j.plan.fingerprint == plan.fingerprint && j.view.Status != LinkFailed {
			j.seen = now
			return j.snapshot(), nil
		}
	}
	id, err := newScanID()
	if err != nil {
		return LinkScanView{}, err
	}
	j := &linkJob{
		view: LinkScanView{ID: id, Status: LinkQueued, StartedAt: now, Targets: []hardlink.Target{}, Linked: []LinkedTorrent{}, Unknown: []LinkedTorrent{}, Problems: []hardlink.Problem{}, Kept: []KeptLink{}},
		key:  scope.Key, plan: plan, seen: now,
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
	v.Targets = slices.Clone(v.Targets)
	v.Linked = slices.Clone(v.Linked)
	v.Unknown = slices.Clone(v.Unknown)
	v.Problems = slices.Clone(v.Problems)
	return v
}

// runLinkJob 做一次查找：读已知路径、在根目录里找其他链接、找关联种子。
func (s *Service) runLinkJob(ctx context.Context, j *linkJob) {
	s.links.mu.Lock()
	j.view.Status = LinkRunning
	s.links.mu.Unlock()
	targets, problems := hardlink.Inspect(j.plan.sources)
	res := hardlink.Find(ctx, j.plan.roots, targets, hardlink.Options{Progress: func(n int, root string) {
		s.links.mu.Lock()
		j.view.Scanned, j.view.Root = n, root
		s.links.mu.Unlock()
	}})
	kept, kerr := s.keepRecordLinks(ctx, targets, j.plan.records)
	if kerr != nil {
		s.links.mu.Lock()
		defer s.links.mu.Unlock()
		s.finishLinkJob(j, kerr.Error()+"：没法确认找到的链接是不是整理记录在库里的文件，这次不删")
		return
	}
	linked, unknown, unreachable := s.detectLinked(ctx, targets, j.plan.own)
	s.links.mu.Lock()
	defer s.links.mu.Unlock()
	j.targets = targets
	j.view.Kept = kept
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
	j.view.Linked, j.view.Unknown = linked, unknown
	j.view.Problems = append(append(append(append([]hardlink.Problem{}, j.plan.problems...), problems...), res.Problems...), unreachableProblems(unreachable)...)
	if ctx.Err() != nil {
		s.finishLinkJob(j, "整理入库服务停了，查找没有做完")
		return
	}
	s.finishLinkJob(j, "")
}

// keepRecordLinks 把找到的其他位置的链接里、范围以外的已整理记录（别的种子或别的条目整理进库的）在库里的文件
// （主文件与字幕、原盘等附带的文件，按路径认）挪进已知路径：彻底删除不删它们，删完它们还在，所以算不上腾出空间。
// 范围里的记录（scope）删的时候按记录删自己的文件，不在这里。按文件编号与路径从记录里找候选。
func (s *Service) keepRecordLinks(ctx context.Context, targets hardlink.Targets, scope map[uint]bool) ([]KeptLink, error) {
	kept := []KeptLink{}
	found := map[string]*hardlink.Target{}
	var paths, fids []string
	for _, t := range targets.Sorted() {
		if len(t.Extra) == 0 {
			continue
		}
		for _, l := range t.Extra {
			found[hardlink.Canon(l.Path)] = t
			paths = append(paths, l.Path)
		}
		if t.FileID != "" {
			fids = append(fids, t.FileID)
		}
	}
	if len(found) == 0 {
		return kept, nil
	}
	conds, args := []string{"target_path IN ?"}, []any{models.MediaTransferDone, paths}
	if len(fids) > 0 {
		conds = append(conds, "target_file_id IN ?")
		args = append(args, fids)
	}
	for _, f := range fids {
		// 文件编号只有十六进制数字与冒号，不会被当成 LIKE 的通配符；附带的文件记在 extras 里
		conds = append(conds, "extras LIKE ?")
		args = append(args, "%"+f+"%")
	}
	var rows []models.MediaTransferHistory
	if err := s.cfg.DB.WithContext(ctx).Where("status = ? AND ("+strings.Join(conds, " OR ")+")", args...).Order("id").Find(&rows).Error; err != nil {
		return nil, fmt.Errorf("读取整理记录失败: %w", err)
	}
	for i := range rows {
		if scope[rows[i].ID] {
			continue
		}
		for _, p := range recordLibraryPaths(&rows[i]) {
			cp := hardlink.Canon(p)
			t := found[cp]
			if t == nil {
				continue
			}
			delete(found, cp)
			for k, l := range t.Extra {
				if hardlink.Canon(l.Path) != cp {
					continue
				}
				t.Extra = append(t.Extra[:k], t.Extra[k+1:]...)
				t.Known = append(t.Known, cp)
				sort.Strings(t.Known)
				kept = append(kept, KeptLink{Path: l.Path, Root: l.Root, RecordID: rows[i].ID, Label: recordLabel(&rows[i])})
				break
			}
		}
	}
	sort.Slice(kept, func(a, b int) bool { return kept[a].Path < kept[b].Path })
	return kept, nil
}

// recordLibraryPaths 是整理记录在库里的文件：主文件（原盘的目标是目录，不算）与附带的文件。
func recordLibraryPaths(r *models.MediaTransferHistory) []string {
	var out []string
	if _, disc := discMain(r); r.TargetPath != "" && !disc {
		out = append(out, r.TargetPath)
	}
	for _, e := range decodeExtras(r.Extras) {
		if e.Target != "" {
			out = append(out, e.Target)
		}
	}
	return out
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
	plan := linkPlan{own: map[string]bool{}, records: map[uint]bool{}}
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
	plan.fingerprint = linkFingerprint(scope.Key, plan.sources, plan.roots)
	return plan, nil
}

// recordSource 按「彻底删除」的规则把一条整理记录加进已知路径，或者记成问题。
func (s *Service) recordSource(plan *linkPlan, r *models.MediaTransferHistory, allowExisting bool) {
	problem := func(reason string) {
		plan.problems = append(plan.problems, hardlink.Problem{Path: r.TargetPath, Reason: reason})
	}
	_, disc := discMain(r)
	switch {
	case r.Status != models.MediaTransferDone || !hasLibraryFiles(r):
		problem("不是整理好的记录，不查找")
	case r.Mode == models.MediaModeMove:
		problem("移动整理的文件是唯一的一份，不删也不查找")
	case r.Mode == models.MediaModeSymlink:
		problem("软链接整理的：链接本身不查找（它指向的种子文件照常查找）")
	case disc:
		problem("原盘不查找其他链接")
	case r.Mode == models.MediaModeExisting && !allowExisting:
		problem("导入前就有的文件没有勾删，不查找")
	case fileState(r) != FileOurs:
		problem("库里的文件不在了或换成了别的，不查找")
	default:
		plan.sources = append(plan.sources, hardlink.Source{
			Kind: hardlink.SourceRecord, RecordID: r.ID, Path: r.TargetPath, ExpectFileID: r.TargetFileID,
		})
		// 这条记录放进库的字幕与刮削文件也是已知的（删记录时一起删），不当成「其他位置的链接」
		for _, e := range decodeExtras(r.Extras) {
			if e.Kind == extraDisc || e.FileID == "" || e.Target == "" {
				continue
			}
			plan.sources = append(plan.sources, hardlink.Source{
				Kind: hardlink.SourceRecord, RecordID: r.ID, Path: e.Target, ExpectFileID: e.FileID,
			})
		}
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

// linkRoots 是查找的根目录：全部媒体库目录、目录监控目录、路径映射的本地目录，加上选中种子的保存目录。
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
	out := slices.Clone(extra)
	for _, l := range libs {
		out = append(out, l.Path)
	}
	for _, d := range dirs {
		out = append(out, d.Path)
	}
	for _, m := range maps {
		out = append(out, m.LocalPrefix)
	}
	return out, nil
}

// linkFingerprint 是范围、已知路径（来源、编号、路径、预期编号）与根目录的摘要：查找以后它们变了，就不能用这次的结果删。
func linkFingerprint(key string, sources []hardlink.Source, roots []string) string {
	lines := make([]string, 0, len(sources))
	for _, src := range sources {
		lines = append(lines, fmt.Sprintf("%s|%d|%d|%s|%s|%s", src.Kind, src.RecordID, src.DownloaderID, src.Hash, src.Path, src.ExpectFileID))
	}
	sort.Strings(lines)
	h := sha256.New()
	fmt.Fprintf(h, "%s\n%s\n%s", key, strings.Join(lines, "\n"), strings.Join(roots, "\n"))
	return hex.EncodeToString(h.Sum(nil))
}

// detectLinked 找用着这些文件的别的种子（skip 里的不算）：数据路径（映射后）等于或包含某个已知/找到的路径的种子是候选，
// 读它的文件列表，至少有一个文件的路径在里面、文件编号也相同的才算关联；读不到文件列表的记成 Unknown（数据路径下涉及的路径都算上）。
// 读不到的下载器写进 unreachable。
func (s *Service) detectLinked(ctx context.Context, targets hardlink.Targets, skip map[string]bool) (linked, unknown []LinkedTorrent, unreachable []string) {
	linked, unknown = []LinkedTorrent{}, []LinkedTorrent{}
	paths := map[string]string{}
	for _, t := range targets {
		for _, p := range t.Known {
			paths[p] = t.FileID
		}
		for _, l := range t.Extra {
			paths[l.Path] = t.FileID
		}
	}
	if len(paths) == 0 {
		return linked, unknown, nil
	}
	if s.cfg.Downloaders == nil {
		return linked, unknown, []string{"下载器服务没有启动，判断不了别的种子在不在用这些文件"}
	}
	settings, err := s.cfg.Downloaders.List(ctx)
	if err != nil {
		return linked, unknown, []string{"读不到下载器列表：" + err.Error()}
	}
	for _, setting := range settings {
		if ctx.Err() != nil {
			return linked, unknown, append(unreachable, "查找被取消了")
		}
		dl, _, gerr := s.cfg.Downloaders.Get(ctx, setting.ID)
		if gerr != nil {
			unreachable = append(unreachable, fmt.Sprintf("连不上下载器「%s」", setting.Name))
			continue
		}
		all, lerr := dl.GetAllTorrents()
		if lerr != nil {
			unreachable = append(unreachable, fmt.Sprintf("读不到下载器「%s」的种子", setting.Name))
			continue
		}
		maps, merr := s.pathMaps(ctx, setting.ID)
		if merr != nil {
			unreachable = append(unreachable, fmt.Sprintf("读不到下载器「%s」的路径映射", setting.Name))
			continue
		}
		for _, t := range all {
			key := LinkTorrent{DownloaderID: setting.ID, Hash: t.InfoHash}.key()
			if skip[key] {
				continue
			}
			data := downloader.DataPath(t)
			if data == "" {
				continue
			}
			local, _ := models.MapTransferPath(maps, data)
			dir := hardlink.Canon(local)
			var under []string
			for p := range paths {
				if hardlink.Within(dir, p) {
					under = append(under, p)
				}
			}
			if len(under) == 0 {
				continue
			}
			sort.Strings(under)
			ref := LinkedTorrent{DownloaderID: setting.ID, Downloader: setting.Name, Hash: strings.ToLower(t.InfoHash), Name: t.Name}
			files, ferr := dl.GetTorrentFiles(t.ID)
			if ferr != nil || len(files) == 0 {
				ref.Paths, ref.Reason = under, "读不到这个种子的文件列表，可能在用这些文件"
				unknown = append(unknown, ref)
				continue
			}
			for _, f := range files {
				fl, _ := models.MapTransferPath(maps, joinRemote(t.SavePath, f.Name))
				p := hardlink.Canon(fl)
				want, ok := paths[p]
				if !ok {
					continue
				}
				if cur, ierr := transfer.FileID(p); ierr == nil && cur == want && !slices.Contains(ref.Paths, p) {
					ref.Paths = append(ref.Paths, p)
				}
			}
			if len(ref.Paths) > 0 {
				sort.Strings(ref.Paths)
				linked = append(linked, ref)
			}
		}
	}
	return linked, unknown, unreachable
}

// LinkStep 是删一个找到的链接的结果。
type LinkStep struct {
	Path        string `json:"path"`
	OK          bool   `json:"ok"`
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
func (s *Service) PurgeLinks(ctx context.Context, id string, deleted []LinkTorrent) (*LinkPurge, error) {
	s.links.mu.Lock()
	j := s.links.jobs[id]
	var targets hardlink.Targets
	var view LinkScanView
	if j != nil {
		j.seen = s.cfg.Now()
		targets, view = j.targets, j.snapshot()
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
	linked, unknown, unreachable := s.detectLinked(ctx, targets, nil)
	protect := map[string]string{}
	for _, l := range linked {
		for _, p := range l.Paths {
			protect[p] = fmt.Sprintf("种子「%s」还在用它，没有删", l.Name)
		}
	}
	for _, u := range unknown {
		for _, p := range u.Paths {
			if protect[p] == "" {
				protect[p] = fmt.Sprintf("种子「%s」读不到文件列表、可能还在用它，没有删", u.Name)
			}
		}
	}
	for _, t := range targets.Sorted() {
		for _, l := range t.Extra {
			st := LinkStep{Path: l.Path}
			switch {
			case len(unreachable) > 0:
				st.Message = strings.Join(unreachable, "；") + "：这次不删其他位置的链接"
			case protect[l.Path] != "":
				st.Message = protect[l.Path]
			default:
				st = removeLink(l, t.FileID)
			}
			out.Steps = append(out.Steps, st)
		}
	}
	for _, t := range targets.Sorted() {
		left := TargetLeft{Key: t.Key, Size: t.Size, Remaining: []string{}, Missing: t.Missing}
		for _, p := range targetPaths(t) {
			if cur, err := transfer.FileID(p); err == nil && cur == t.FileID {
				left.Remaining = append(left.Remaining, p)
			}
		}
		if len(left.Remaining) == 0 && t.Missing != nil && *t.Missing == 0 {
			out.FreedBytes += t.Size
		}
		out.Left = append(out.Left, left)
	}
	s.cfg.Logger.Infof("[整理入库] 彻底删除：删了 %d 个其他位置的链接（共 %d 个），腾出 %d 字节", okSteps(out.Steps), len(out.Steps), out.FreedBytes)
	return out, nil
}

// removeLink 删一个找到的链接（见 hardlink.RemoveBeneath），写成一步的结果。
func removeLink(l hardlink.Link, fileID string) LinkStep {
	st := LinkStep{Path: l.Path}
	n, err := hardlink.RemoveBeneath(l.Root, l.Path, fileID)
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

// targetPaths 是一个文件的全部已知与找到的路径。
func targetPaths(t *hardlink.Target) []string {
	out := slices.Clone(t.Known)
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

// RelinkScan 按现在的下载器重新判断关联种子（规则同查找时：选中的种子不算）：删除前用它复查「仍在用这些文件」，
// 查找以后不再用的不再当关联种子删。读不到的下载器里的种子不算关联。
func (s *Service) RelinkScan(ctx context.Context, id string) ([]LinkedTorrent, error) {
	s.links.mu.Lock()
	j := s.links.jobs[id]
	var targets hardlink.Targets
	var own map[string]bool
	done := false
	if j != nil {
		j.seen = s.cfg.Now()
		targets, own, done = j.targets, j.plan.own, j.view.Status == LinkDone
	}
	s.links.mu.Unlock()
	if j == nil {
		return nil, errLinkGone
	}
	if !done || targets == nil {
		return nil, fmt.Errorf("%w: 硬链接还没找完", ErrInvalid)
	}
	linked, _, _ := s.detectLinked(ctx, targets, own)
	return linked, nil
}
