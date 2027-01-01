package organize

import (
	"context"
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

const (
	// 一次核对共用这个预算，包括所有下载器。上层请求取消或更早到期时立即停止发新请求。
	linkCheckTimeout = 30 * time.Second
	linkQbitWorkers  = 4
)

func linkCheckStopped(err error) string {
	if errors.Is(err, context.DeadlineExceeded) {
		return "核对文件列表超时，请检查下载器连接、目录挂载和路径映射"
	}
	return "核对文件列表已取消"
}

type linkCandidate struct {
	torrent *downloader.Torrent
	scope   linkScopePaths
}

type linkFileStatus uint8

const (
	linkUnread linkFileStatus = iota
	linkReadFailed
	linkMissingInfo
	linkChecked
)

type linkFileResult struct {
	status linkFileStatus
	ref    LinkedTorrent
}

// checkFiles 在同一次查找中逐批核对所有候选。只保留一批的判断结果，文件表比对完即丢弃。
// 路径不可见且文件表无法核实时，整次删除已经不能进行，不再向该下载器发起下一批请求。
func (out *linkDetect) checkFiles(stopErr func() error, setting models.DownloaderSetting, dl downloader.Downloader, maps []models.DownloaderPathMap, idx pathIndex, candidates []linkCandidate) {
	unread := len(candidates)
	var unmapped, guessed, failed, incomplete int
	for batch := range slices.Chunk(candidates, downloader.MediaFileListLimit) {
		results := idx.checkBatch(stopErr, setting, dl, maps, batch)
		for i, r := range results {
			if r.status == linkUnread {
				continue
			}
			unread--
			switch r.status {
			case linkReadFailed:
				failed++
				continue
			case linkMissingInfo:
				incomplete++
				continue
			}
			if !batch[i].scope.visible {
				unmapped++
				if len(r.ref.Paths) > 0 {
					guessed++
				}
			}
			switch {
			case len(r.ref.Paths) == 0:
				continue
			case r.ref.Reason != "":
				out.unknown = append(out.unknown, r.ref)
			case r.ref.Other > 0:
				out.partial = append(out.partial, r.ref)
			default:
				out.linked = append(out.linked, r.ref)
			}
		}
		if stopErr() != nil || failed+incomplete > 0 {
			break
		}
	}
	// 未读完或失败时不报告“均未匹配”。给网页和 App 同一份计数，不回传文件路径、种子名或下载器的错误原文。
	switch {
	case unread+failed+incomplete > 0:
		var reasons []string
		if failed > 0 {
			reasons = append(reasons, fmt.Sprintf("读取失败 %d 个", failed))
		}
		if incomplete > 0 {
			reasons = append(reasons, fmt.Sprintf("信息不完整 %d 个", incomplete))
		}
		if unread > 0 {
			reasons = append(reasons, fmt.Sprintf("未读取 %d 个", unread))
		}
		out.unreachable = append(out.unreachable, fmt.Sprintf("下载器「%s」有 %d 个种子的文件列表未核实（%s），请检查下载器连接、目录挂载和路径映射", setting.Name, unread+failed+incomplete, strings.Join(reasons, "、")))
	case stopErr() != nil:
		return
	case unmapped > 0 && guessed == 0:
		out.notes = append(out.notes, fmt.Sprintf("下载器「%s」有 %d 个种子在 pt-tools 看不到的目录里（没挂进 pt-tools，或者没配路径映射）：逐个核对文件名和大小后均未匹配，不影响这次删除", setting.Name, unmapped))
	case unmapped > 0:
		out.notes = append(out.notes, fmt.Sprintf("下载器「%s」有 %d 个种子的路径换不成本地路径（没有对应的路径映射）：逐个核对文件名和大小后，其中 %d 个可能在用这些文件，配上路径映射才能确认", setting.Name, unmapped, guessed))
	}
}

// qB 可以并发取不同种子的文件表，Transmission 的 RPC 是串行的。每个协程只写自己的结果，按快照的顺序汇总。
// GetTorrentFiles 不接收 context，取消后不再发请求，等在途的请求返回或下载器自身超时。
func (idx pathIndex) checkBatch(stopErr func() error, setting models.DownloaderSetting, dl downloader.Downloader, maps []models.DownloaderPathMap, batch []linkCandidate) []linkFileResult {
	results := make([]linkFileResult, len(batch))
	workers := 1
	if setting.Type == string(downloader.DownloaderQBittorrent) {
		workers = min(linkQbitWorkers, len(batch))
	}
	var wg sync.WaitGroup
	for worker := range workers {
		wg.Go(func() {
			for i := worker; i < len(batch) && stopErr() == nil; i += workers {
				files, err := dl.GetTorrentFiles(batch[i].torrent.ID)
				results[i] = idx.checkFilesOf(setting, maps, batch[i], files, err)
			}
		})
	}
	wg.Wait()
	return results
}

func (idx pathIndex) checkFilesOf(setting models.DownloaderSetting, maps []models.DownloaderPathMap, c linkCandidate, files []downloader.TorrentFile, ferr error) linkFileResult {
	t := c.torrent
	ref := LinkedTorrent{DownloaderID: setting.ID, Downloader: setting.Name, Hash: strings.ToLower(t.InfoHash), Name: t.Name}
	if !c.scope.visible {
		if ferr != nil {
			return linkFileResult{status: linkReadFailed}
		}
		paths, checked := idx.possiblePaths(files)
		if !checked {
			return linkFileResult{status: linkMissingInfo}
		}
		if len(paths) > 0 {
			ref.Paths, ref.Reason = paths, "路径换不成本地路径，文件名与大小对得上"
		}
		return linkFileResult{status: linkChecked, ref: ref}
	}
	// 可见路径下无法精确确认时，保留整个候选范围。
	if ferr != nil || len(files) == 0 || strings.TrimSpace(t.SavePath) == "" || slices.ContainsFunc(files, func(f downloader.TorrentFile) bool { return strings.TrimSpace(f.Name) == "" }) {
		ref.Paths, ref.Reason = c.scope.under, "读不到文件列表或缺少路径信息"
		return linkFileResult{status: linkChecked, ref: ref}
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
	sort.Strings(ref.Paths)
	if len(ref.Paths) > 0 && ref.Other == 0 {
		ref.location = PurgeLocationOf(*t)
	}
	return linkFileResult{status: linkChecked, ref: ref}
}
