package web

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"path"
	"regexp"
	"slices"
	"sort"
	"strings"

	"github.com/sunerpy/pt-tools/internal/media/hardlink"
	"github.com/sunerpy/pt-tools/internal/media/organize"
	"github.com/sunerpy/pt-tools/internal/media/subscribe"
)

// App API v1 的「彻底删除」一个种子（种子页）：查找它的其他硬链接与关联种子（后台进行），看结果，再按结果删。
// 路径只给文件名与所在根目录的名字，不给下载器与 NAS 上的完整路径；错误里的地址照样去掉。

// AppPurgeScanRequest 是 POST /torrents/purge/scan：要彻底删除的种子。
type AppPurgeScanRequest struct {
	DownloaderID uint   `json:"downloader_id"`
	TaskID       string `json:"task_id"`
}

// AppPurgeTorrent 是查找里的一个种子：要删的这个，或者用着同一份文件的关联种子（files 是它用着的文件名）。
// present 为假时已经不在下载器里了；deletable 为假时受保护，why 写原因（要删得在 confirm_protected 里确认）。
// 只用着一部分的种子（partial）的 other、other_bytes 是它另外还有几个文件、多大；可能在用的种子（unknown）的 why 写原因；
// keep_data 不为空时删的时候只删种子、数据留着（写原因，例如数据还有不删的种子在用）。
type AppPurgeTorrent struct {
	DownloaderID uint     `json:"downloader_id"`
	Downloader   string   `json:"downloader"`
	Hash         string   `json:"hash"`
	Name         string   `json:"name"`
	Present      bool     `json:"present"`
	Deletable    bool     `json:"deletable"`
	Why          string   `json:"why,omitempty"`
	Files        []string `json:"files"`
	Other        int      `json:"other,omitempty"`
	OtherBytes   int64    `json:"other_bytes,omitempty"`
	// KeepData 不为空时这个种子删的时候只删种子、数据留着（写原因）
	KeepData string `json:"keep_data,omitempty"`
	// 仅在本次查找内有效。用分组编号、同位置标志支持勾选联动，无需把路径发给 App。
	DataGroup       int  `json:"data_group,omitempty"`
	UsesLibraryPath bool `json:"uses_library_path,omitempty"`
}

// AppPurgeFile 是这个种子整理进库的一个文件（名字、所在的媒体库、整理方式、大小、季集）；deletable 为假时这次不删，note 写原因。
type AppPurgeFile struct {
	ID        uint   `json:"id"`
	Name      string `json:"name"`
	Library   string `json:"library,omitempty"`
	Mode      string `json:"mode"`
	Size      int64  `json:"size"`
	Season    int    `json:"season"`
	Episode   int    `json:"episode"`
	Deletable bool   `json:"deletable"`
	Note      string `json:"note,omitempty"`
}

// AppPurgeExtra 是找到的一个其他位置的链接：文件名与所在根目录的名字。used_by 是用着它的种子（关联种子、只用着一部分的种子、
// 可能在用的种子）：用着它的种子有不删的（只用着一部分的、可能在用的，以及受保护又没确认的关联种子）时，这个链接也不删。
type AppPurgeExtra struct {
	Name   string        `json:"name"`
	Root   string        `json:"root"`
	Size   int64         `json:"size"`
	UsedBy []AppPurgeKey `json:"used_by"`
}

// AppPurgeKept 是找到的一个别的整理记录在库里的文件（不删）：文件名、所在根目录的名字与那条记录（片名与季集）。
type AppPurgeKept struct {
	Name  string `json:"name"`
	Root  string `json:"root"`
	Label string `json:"label"`
}

// AppPurgeSubscription 是下载过这个种子的订阅（删的时候默认暂停）。
type AppPurgeSubscription struct {
	ID     uint   `json:"id"`
	Title  string `json:"title"`
	Status string `json:"status"`
}

// AppPurgeScan 是一次查找：status 是 queued、running、done、failed；做完以前 extras（其他位置的链接）、related（关联种子）、
// partial（只用着一部分的种子，不删）、kept（别的整理记录在用的文件，不删）是空的。unreachable 不为空时这次彻底删除做不了
// （有下载器读不到、目录有重复挂载），notes 是判断方式的说明。
// unseen 是看不到的位置还有几个链接（unseen_files 个文件），这些文件删完也腾不出空间；unsupported 为真时这个系统查不了。
// 字段名不用 link：App API 的回应里这个词留给下载链接（不给 App）。
type AppPurgeScan struct {
	ID            string                 `json:"id"`
	Status        string                 `json:"status"`
	Scanned       int                    `json:"scanned"`
	Error         string                 `json:"error,omitempty"`
	Incomplete    bool                   `json:"incomplete"`
	Unsupported   bool                   `json:"unsupported"`
	Torrent       AppPurgeTorrent        `json:"torrent"`
	Related       []AppPurgeTorrent      `json:"related"`
	Partial       []AppPurgeTorrent      `json:"partial"`
	Unknown       []AppPurgeTorrent      `json:"unknown"`
	Files         []AppPurgeFile         `json:"files"`
	Extras        []AppPurgeExtra        `json:"extras"`
	Kept          []AppPurgeKept         `json:"kept"`
	ExtraBytes    int64                  `json:"extra_bytes"`
	Unseen        int                    `json:"unseen"`
	UnseenFiles   int                    `json:"unseen_files"`
	Subscriptions []AppPurgeSubscription `json:"subscriptions"`
	Unreachable   []string               `json:"unreachable"`
	Notes         []string               `json:"notes"`
}

// AppPurgeKey 认一个种子（下载器编号与 hash）：确认受保护的种子要删。
type AppPurgeKey struct {
	DownloaderID uint   `json:"downloader_id"`
	Hash         string `json:"hash"`
}

// AppPurgeRequest 是 POST /torrents/purge：做完的查找、受保护的种子里确认了要删的、订阅怎么办（pause 暂停，默认；keep 不动）。
type AppPurgeRequest struct {
	ScanID           string        `json:"scan_id"`
	ConfirmProtected []AppPurgeKey `json:"confirm_protected"`
	Subscription     string        `json:"subscription"`
}

// AppPurgeStep 是删除的一步：订阅、种子或库里的一个文件（target 是名字）。
type AppPurgeStep struct {
	Kind    string `json:"kind"`
	Target  string `json:"target"`
	OK      bool   `json:"ok"`
	Message string `json:"message"`
}

// AppPurgeExtraStep 是删一个其他位置的链接的结果。skipped 是有意不删的（还有种子在用、是整理记录在库里的文件、
// 在停用的下载器的目录里），不算没做成。
type AppPurgeExtraStep struct {
	Name    string `json:"name"`
	Root    string `json:"root"`
	OK      bool   `json:"ok"`
	Skipped bool   `json:"skipped,omitempty"`
	Message string `json:"message"`
}

// AppPurgeLeft 是没腾出空间的一个文件：还在的路径有几个、看不到的位置还有几个链接（null 是不知道）。
type AppPurgeLeft struct {
	Name      string `json:"name"`
	Remaining int    `json:"remaining"`
	Missing   *int   `json:"missing"`
}

// AppPurgeResult 是 POST /torrents/purge 的回应：每一步、其他位置的链接、腾出的空间与没腾出来的文件。
type AppPurgeResult struct {
	Steps       []AppPurgeStep      `json:"steps"`
	Failed      int                 `json:"failed"`
	ExtraSteps  []AppPurgeExtraStep `json:"extra_steps"`
	FreedBytes  int64               `json:"freed_bytes"`
	Left        []AppPurgeLeft      `json:"left"`
	Incomplete  bool                `json:"incomplete"`
	Unsupported bool                `json:"unsupported"`
}

var (
	// appPathRe 是消息里剩下的绝对路径（换成文件名）。
	appPathRe = regexp.MustCompile(`/[^\s：:，,；;、（）()「」]+`)
	// appWinPathRe 是消息里的 Windows 路径（盘符开头）。
	appWinPathRe = regexp.MustCompile(`\b[A-Za-z]:\\[^\s：:，,；;、（）()「」]*`)
)

// appScrubber 去掉消息里的完整路径与地址：先去地址与密钥（不然地址会被当成路径拆开），再把已知的完整路径（从长到短，
// 带空格、括号的也能整段换）换成文件名，最后把剩下的绝对路径与 Windows 路径换成文件名。
type appScrubber struct{ paths []string }

func newAppScrubber(paths ...string) appScrubber {
	seen := map[string]bool{}
	var list []string
	for _, p := range paths {
		if p = strings.TrimSpace(p); p != "" && p != "/" && !seen[p] {
			seen[p] = true
			list = append(list, p)
		}
	}
	sort.Slice(list, func(a, b int) bool { return len(list[a]) > len(list[b]) })
	return appScrubber{paths: list}
}

func (a appScrubber) scrub(msg string) string {
	if msg == "" {
		return ""
	}
	msg = appRedactAddr(msg)
	for _, p := range a.paths {
		msg = replacePath(msg, p, baseOf(p))
	}
	msg = appPathRe.ReplaceAllStringFunc(msg, path.Base)
	return appWinPathRe.ReplaceAllStringFunc(msg, baseOf)
}

// replacePath 把 msg 里整段的路径 p 换成 with：后面紧跟着 / 或 \ 的（是更长的路径的开头）不换，留给后面按格式换。
func replacePath(msg, p, with string) string {
	var b strings.Builder
	for {
		i := strings.Index(msg, p)
		if i < 0 {
			b.WriteString(msg)
			return b.String()
		}
		end := i + len(p)
		if end < len(msg) && (msg[end] == '/' || msg[end] == '\\') {
			b.WriteString(msg[:end])
		} else {
			b.WriteString(msg[:i])
			b.WriteString(with)
		}
		msg = msg[end:]
	}
}

// appBaseNames 把消息里的地址去掉、路径换成文件名（不知道有哪些完整路径时用，见 appScrubber）。
func appBaseNames(msg string) string {
	return newAppScrubber().scrub(msg)
}

func baseOf(p string) string {
	if p == "" {
		return ""
	}
	return path.Base(strings.ReplaceAll(p, "\\", "/"))
}

// appPurgeError 写彻底删除的错误：参数不对 400，找不到（种子不在下载器里、查找过期）404，查找以后变了 409，
// 整理入库没在运行、这次做不了（有下载器读不到等）503。
func appPurgeError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, organize.ErrStale):
		appError(w, http.StatusConflict, "stale", err.Error())
	case errors.Is(err, organize.ErrUnavailable), errors.Is(err, subscribe.ErrBlocked):
		appError(w, http.StatusServiceUnavailable, "unavailable", appBaseNames(err.Error()))
	case errors.Is(err, subscribe.ErrInvalid):
		appError(w, http.StatusBadRequest, "invalid_argument", appBaseNames(err.Error()))
	case errors.Is(err, subscribe.ErrNotFound):
		appError(w, http.StatusNotFound, "not_found", appBaseNames(err.Error()))
	default:
		appError(w, http.StatusInternalServerError, "internal", appBaseNames(err.Error()))
	}
}

func (s *Server) appPurgeScanStart(w http.ResponseWriter, r *http.Request) {
	svc, ok := s.appSubscribeService(w)
	if !ok {
		return
	}
	var req AppPurgeScanRequest
	if !appDecode(w, r, &req) {
		return
	}
	got, err := svc.StartTorrentPurgeScan(r.Context(), subscribe.TorrentPurgeTarget{DownloaderID: req.DownloaderID, TaskID: req.TaskID})
	if err != nil {
		appPurgeError(w, err)
		return
	}
	appJSON(w, s.appPurgeScanView(r.Context(), got))
}

func (s *Server) appPurgeScanGet(w http.ResponseWriter, r *http.Request) {
	svc, ok := s.appSubscribeService(w)
	if !ok {
		return
	}
	id := strings.TrimSpace(r.PathValue("id"))
	if id == "" || len(id) > 64 {
		appError(w, http.StatusBadRequest, "invalid_argument", "查找编号不对")
		return
	}
	got, err := svc.TorrentPurgeScan(r.Context(), id)
	if err != nil {
		appPurgeError(w, err)
		return
	}
	appJSON(w, s.appPurgeScanView(r.Context(), got))
}

func (s *Server) appPurge(w http.ResponseWriter, r *http.Request) {
	svc, ok := s.appSubscribeService(w)
	if !ok {
		return
	}
	var req AppPurgeRequest
	if !appDecode(w, r, &req) {
		return
	}
	if len(req.ConfirmProtected) > appMaxTargets {
		appError(w, http.StatusBadRequest, "invalid_argument", "confirm_protected 最多 100 个")
		return
	}
	in := subscribe.TorrentPurgeRequest{ScanID: req.ScanID, Subscription: req.Subscription}
	for _, k := range req.ConfirmProtected {
		in.ConfirmProtected = append(in.ConfirmProtected, subscribe.TorrentKey{DownloaderID: k.DownloaderID, Hash: k.Hash})
	}
	appSetAuditArgs(r, map[string]any{"scan_id": req.ScanID, "subscription": req.Subscription, "confirm_protected": len(req.ConfirmProtected)})
	res, err := svc.PurgeTorrent(r.Context(), in)
	if err != nil {
		appPurgeError(w, err)
		return
	}
	names, roots, sc := s.appPurgeNames(r.Context(), req.ScanID, svc)
	for _, st := range res.Steps {
		sc.paths = append(sc.paths, st.Target)
	}
	sc = newAppScrubber(sc.paths...)
	out, outcome := appPurgeResultView(res, names, roots, sc)
	if outcome != "" {
		appSetOutcome(r, outcome)
	}
	appJSON(w, out)
}

// appPurgeResultView 把删除结果换成 App 的样子（只给文件名与根目录的名字；names、roots、sc 见 appPurgeNames），
// 并给出审计的结果：做了的每一步都失败是 error:all_failed，有失败的是 error:partial，都成功为空（有意不删的链接不算做了的）。
func appPurgeResultView(res *subscribe.DeleteResult, names, roots map[string]string, sc appScrubber) (AppPurgeResult, string) {
	out := AppPurgeResult{Steps: make([]AppPurgeStep, 0, len(res.Steps)), Failed: res.Failed, ExtraSteps: []AppPurgeExtraStep{}, Left: []AppPurgeLeft{}}
	for _, st := range res.Steps {
		target := st.Target
		if st.Kind == subscribe.DeleteStepFile {
			target = baseOf(target)
		}
		out.Steps = append(out.Steps, AppPurgeStep{Kind: st.Kind, Target: sc.scrub(target), OK: st.OK, Message: sc.scrub(st.Message)})
	}
	failed, skipped := res.Failed, 0
	if l := res.Links; l != nil {
		out.FreedBytes, out.Incomplete, out.Unsupported = l.FreedBytes, l.Incomplete, l.Unsupported
		for _, st := range l.Steps {
			root := roots[st.Path]
			if root == "" {
				root = path.Base(path.Dir(strings.ReplaceAll(st.Path, "\\", "/")))
			}
			out.ExtraSteps = append(out.ExtraSteps, AppPurgeExtraStep{
				Name: baseOf(st.Path), Root: root, OK: st.OK, Skipped: !st.OK && st.Skipped, Message: sc.scrub(st.Message),
			})
			switch {
			case st.OK:
			case st.Skipped:
				skipped++
			default:
				failed++
			}
		}
		for _, left := range l.Left {
			if len(left.Remaining) == 0 && (left.Missing == nil || *left.Missing == 0) {
				continue
			}
			name := names[left.Key]
			if name == "" {
				name = left.Key
			}
			out.Left = append(out.Left, AppPurgeLeft{Name: name, Remaining: len(left.Remaining), Missing: left.Missing})
		}
	}
	switch {
	case failed > 0 && failed == len(out.Steps)+len(out.ExtraSteps)-skipped:
		return out, "error:all_failed"
	case failed > 0:
		return out, "error:partial"
	}
	return out, ""
}

// appPurgeNames 读查找结果：每个文件（按 inode）给人看的名字（库里的文件名，没有时用记着的第一个路径的文件名），
// 每个找到的链接所在根目录的名字（同查找时给 App 的 extras），与去掉这些完整路径的 appScrubber。
func (s *Server) appPurgeNames(ctx context.Context, scanID string, svc *subscribe.Service) (names, roots map[string]string, sc appScrubber) {
	names, roots = map[string]string{}, map[string]string{}
	v, err := svc.TorrentPurgeScan(ctx, scanID)
	if err != nil {
		return names, roots, newAppScrubber()
	}
	for _, t := range v.Targets {
		names[t.Key] = targetName(t)
		for _, l := range t.Extra {
			roots[l.Path] = baseOf(l.Root)
		}
	}
	return names, roots, scrubberOf(v)
}

// scrubberOf 是去掉一次查找里出现的完整路径的 appScrubber：已知、找到与不删的路径，它们所在的根目录，库里的文件，种子用着的路径。
func scrubberOf(v *subscribe.TorrentPurgeScan) appScrubber {
	var paths []string
	for _, t := range v.Targets {
		paths = append(paths, t.Known...)
		paths = append(paths, t.Kept...)
		for _, l := range t.Extra {
			paths = append(paths, l.Path, l.Root)
		}
		for _, src := range t.Sources {
			paths = append(paths, src.Path)
		}
	}
	for _, held := range v.RetainedPaths {
		paths = append(paths, held.Path)
	}
	for _, k := range v.Kept {
		paths = append(paths, k.Path, k.Root)
	}
	for _, r := range v.Records {
		paths = append(paths, r.TargetPath)
		for _, f := range r.RelatedFiles {
			paths = append(paths, f.Path)
		}
	}
	for _, p := range v.Problems {
		paths = append(paths, p.Path)
	}
	for _, l := range slices.Concat(v.Linked, v.Partial, v.Unknown) {
		paths = append(paths, l.Paths...)
	}
	for _, l := range slices.Concat(v.LinkedTorrents, []subscribe.LinkedView{v.Torrent}) {
		paths = append(paths, l.Paths...)
	}
	return newAppScrubber(paths...)
}

func targetName(t hardlink.Target) string {
	for _, src := range t.Sources {
		if src.Kind == hardlink.SourceRecord {
			return baseOf(src.Path)
		}
	}
	if len(t.Known) > 0 {
		return baseOf(t.Known[0])
	}
	return t.Key
}

// appPurgeChoices 只复用主机复查过的路径和任务关系。App 不需要自己通过文件名猜测同一位置。
type appPurgeChoices struct {
	groups   map[string]int
	keep     map[string]string
	retained map[string]string
	blocked  bool
}

func appPurgeChoicesFor(v *subscribe.TorrentPurgeScan) appPurgeChoices {
	plan := appPurgeChoices{groups: map[string]int{}, keep: map[string]string{}, retained: map[string]string{}}
	for _, h := range v.RetainedPaths {
		plan.retained[h.Path] = h.Reason
		if v.LibraryPaths[h.Path] {
			plan.blocked = true
		}
	}
	for _, k := range v.KeepData {
		plan.keep[organize.TorrentUseKey(k.DownloaderID, k.Hash)] = k.Reason
	}
	for _, l := range v.LinkedTorrents {
		if !l.Present {
			plan.keep[organize.TorrentUseKey(l.DownloaderID, l.Hash)] = "任务已经变化，本次保留原文件"
		}
	}
	for i, group := range v.SharedData {
		fixed := false
		for _, t := range group {
			key := organize.TorrentUseKey(t.DownloaderID, t.Hash)
			plan.groups[key] = i + 1
			fixed = fixed || plan.keep[key] != ""
		}
		// 同一组内有确定保留数据的任务，所有成员都只能删种子。
		if fixed {
			for _, t := range group {
				k := organize.TorrentUseKey(t.DownloaderID, t.Hash)
				if plan.keep[k] == "" {
					plan.keep[k] = "共用文件的其他任务需要保留数据"
				}
			}
		}
	}
	for k := range plan.keep {
		if v.UsesLibraryPath[k] {
			plan.blocked = true
		}
	}
	for _, l := range v.LinkedTorrents {
		if reason := plan.keep[organize.TorrentUseKey(l.DownloaderID, l.Hash)]; reason != "" {
			for _, p := range l.Paths {
				if plan.retained[p] == "" {
					plan.retained[p] = reason
				}
			}
		}
	}
	// 已有 used_by 和 partial/unknown 能让旧客户端直接识别这些链接，保留这部分列表。
	for _, l := range slices.Concat(v.Partial, v.Unknown) {
		for _, p := range l.Paths {
			delete(plan.retained, p)
		}
	}
	return plan
}

// appPurgeFileNotes 只展示文件名。共享的海报可能记在多条整理记录里，按完整路径只列一次。
func appPurgeFileNotes(records []subscribe.TorrentPurgeRecord) []string {
	var notes []string
	seen := make(map[string]bool)
	for _, r := range records {
		if !r.Deletable {
			continue
		}
		for _, f := range r.RelatedFiles {
			if f.Path == "" || seen[f.Path] {
				continue
			}
			seen[f.Path] = true
			action := "无法核实，保留"
			switch f.State {
			case organize.FileOurs:
				action = "随库记录删除"
				if f.Conditional {
					action = "目录中没有视频时才删除"
				}
			case organize.FileChanged:
				action = "文件已更换，保留"
			case organize.FileMissing:
				action = "文件已不存在"
			}
			notes = append(notes, action+" "+appRedactAddr(baseOf(f.Path)))
		}
	}
	return notes
}

// appPurgeScanView 把查找换成 App 的样子：只给文件名与根目录的名字。
func (s *Server) appPurgeScanView(ctx context.Context, v *subscribe.TorrentPurgeScan) AppPurgeScan {
	sc := scrubberOf(v)
	out := AppPurgeScan{
		ID: v.ID, Status: v.Status, Scanned: v.Scanned, Error: sc.scrub(v.Error), Incomplete: v.Incomplete, Unsupported: v.Unsupported,
		Related: []AppPurgeTorrent{}, Partial: []AppPurgeTorrent{}, Unknown: []AppPurgeTorrent{}, Files: []AppPurgeFile{}, Extras: []AppPurgeExtra{},
		Kept: []AppPurgeKept{}, Subscriptions: []AppPurgeSubscription{}, Unreachable: []string{}, Notes: []string{},
	}
	plan := appPurgeChoicesFor(v)
	if plan.blocked {
		out.Unreachable = append(out.Unreachable, "库文件与必须保留的数据在同一位置，请检查下载器和路径映射")
	}
	view := func(l subscribe.LinkedView) AppPurgeTorrent {
		key := organize.TorrentUseKey(l.DownloaderID, l.Hash)
		t := AppPurgeTorrent{
			DownloaderID: l.DownloaderID, Downloader: l.Downloader, Hash: l.Hash, Name: l.Name, Present: l.Present, Deletable: l.Deletable,
			Why: sc.scrub(l.Why), Files: []string{}, Other: l.Other, OtherBytes: l.OtherBytes,
			KeepData: sc.scrub(plan.keep[key]), DataGroup: plan.groups[key], UsesLibraryPath: v.UsesLibraryPath[key],
		}
		for _, p := range l.Paths {
			t.Files = append(t.Files, baseOf(p))
		}
		return t
	}
	out.Torrent = view(v.Torrent)
	for _, l := range v.LinkedTorrents {
		if l.Present {
			out.Related = append(out.Related, view(l))
		}
	}
	for _, p := range v.Partial {
		out.Partial = append(out.Partial, view(subscribe.LinkedView{LinkedTorrent: p, Present: true}))
	}
	for _, u := range v.Unknown {
		// 可能在用的种子都在下载器里（读不到的是文件列表或路径），why 写原因
		out.Unknown = append(out.Unknown, view(subscribe.LinkedView{LinkedTorrent: u, Present: true, Why: u.Reason}))
	}
	libs := map[uint]string{}
	if s.organizer != nil {
		if list, err := s.organizer.Libraries(ctx); err == nil {
			for _, l := range list {
				libs[l.ID] = l.Name
			}
		}
	}
	for _, f := range v.Records {
		out.Files = append(out.Files, AppPurgeFile{
			ID: f.ID, Name: baseOf(f.TargetPath), Library: libs[f.LibraryID], Mode: f.Mode, Size: f.Size, Season: f.Season, Episode: f.Episode,
			Deletable: f.Deletable, Note: f.Note,
		})
	}
	// 每个路径有哪些种子在用（关联种子、只用着一部分的、可能在用的）
	users := map[string][]AppPurgeKey{}
	use := func(l organize.LinkedTorrent) {
		k := AppPurgeKey{DownloaderID: l.DownloaderID, Hash: l.Hash}
		for _, p := range l.Paths {
			if !slices.Contains(users[p], k) {
				users[p] = append(users[p], k)
			}
		}
	}
	for _, l := range v.LinkedTorrents {
		use(l.LinkedTorrent)
	}
	for _, l := range slices.Concat(v.Partial, v.Unknown) {
		use(l)
	}
	for _, t := range v.Targets {
		counted := false
		for _, l := range t.Extra {
			// 旧客户端会把没有使用者的链接算作一起删除。固定保留的单列在说明里。
			if why := plan.retained[l.Path]; why != "" {
				out.Notes = append(out.Notes, fmt.Sprintf("本次保留 %s/%s（%s）", baseOf(l.Root), baseOf(l.Path), sc.scrub(why)))
				continue
			}
			if !counted {
				out.ExtraBytes += t.Size
				counted = true
			}
			used := append([]AppPurgeKey{}, users[l.Path]...)
			out.Extras = append(out.Extras, AppPurgeExtra{Name: baseOf(l.Path), Root: baseOf(l.Root), Size: t.Size, UsedBy: used})
		}
		if t.Missing != nil && *t.Missing > 0 {
			out.Unseen += *t.Missing
			out.UnseenFiles++
		}
	}
	for _, k := range v.Kept {
		out.Kept = append(out.Kept, AppPurgeKept{Name: baseOf(k.Path), Root: baseOf(k.Root), Label: k.Label})
	}
	for _, sub := range v.Subscriptions {
		out.Subscriptions = append(out.Subscriptions, AppPurgeSubscription{ID: sub.ID, Title: sub.Title, Status: sub.Status})
	}
	for _, u := range v.Unreachable {
		out.Unreachable = append(out.Unreachable, sc.scrub(u))
	}
	out.Notes = append(out.Notes, appPurgeFileNotes(v.Records)...)
	for _, n := range v.Notes {
		out.Notes = append(out.Notes, sc.scrub(n))
	}
	return out
}
