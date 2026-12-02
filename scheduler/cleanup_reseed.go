package scheduler

import (
	"fmt"

	ptinternal "github.com/sunerpy/pt-tools/internal"
	"github.com/sunerpy/pt-tools/internal/transfer"
	"github.com/sunerpy/pt-tools/thirdpart/downloader"
)

// 自动删种里的辅种跟着原种子：IYUU 辅种和推送前辅种加进来的种子与原种子共用同一份数据，单独删它腾不出空间，
// 刚校验完就被删掉等于白读一遍硬盘。所以原种子还在这台下载器里时，删种条件、做种竞争度和紧急清理都不单独挑它，
// 最短保种时间、保护下载中这两条 soft 保护对它也不起作用；自动删种删原种子的时候连它一起删（带 hard 保护的不删）。
// 原种子有进行中的辅种任务（新种子还没加进下载器，或者在校验）时这一轮不删原种子：删了任务就没有数据，
// 校验不过会撤回，推送前辅种的入口接着整份下载。原种子不在了（手动删的、刷流删的、免费结束时删的）的辅种按普通种子管。

// pendingReseedSources 读一台下载器里进行中的辅种任务要用到数据的原种子（小写 hash → 辅种的名字）；测试替换它模拟读库出错。
var pendingReseedSources = transfer.PendingReseedSources

// busySourcesOn 是这台下载器里有进行中的辅种任务要用它数据的种子（见 pendingReseedSources）；设置里查不到这台下载器时没有。
func (c *CleanupMonitor) busySourcesOn(dlName string) (map[string]string, error) {
	dlID := c.downloaderID(dlName)
	if dlID == nil {
		return nil, nil
	}
	return pendingReseedSources(c.db, *dlID)
}

// isBusy 报告有进行中的辅种任务要用 t 的数据（busy 见 busySourcesOn，辅种的名字为空也算）。
func isBusy(busy map[string]string, t downloader.Torrent) bool {
	_, ok := busy[downloader.TorrentKey(t)]
	return ok
}

// busyWhy 是有进行中的辅种任务要用它的数据、这一轮不删的原因（name 是辅种的名字，可以为空）。
func busyWhy(name string) string {
	if name == "" {
		return "有进行中的辅种任务要用它的数据，任务结束以后再判断"
	}
	return fmt.Sprintf("有进行中的辅种任务（「%s」）要用它的数据，任务结束以后再判断", name)
}

// holdBusy 把有进行中的辅种任务要用它数据的种子（busy 见 busySourcesOn）留在受保护里，也不跟着它的原种子删：
// 候选里的挪进受保护，只命中 soft 保护的改成这个原因；hard 保护的原因照旧（本来就挡得住）。
func holdBusy(busy map[string]string, protected *[]protectedTorrent, candidates *[]downloader.Torrent) {
	if len(busy) == 0 {
		return
	}
	for i, p := range *protected {
		if name, ok := busy[downloader.TorrentKey(p.t)]; ok && !p.firm {
			(*protected)[i] = protectedTorrent{t: p.t, why: busyWhy(name), firm: true}
		}
	}
	rest := (*candidates)[:0:0]
	for _, t := range *candidates {
		if name, ok := busy[downloader.TorrentKey(t)]; ok {
			*protected = append(*protected, protectedTorrent{t: t, why: busyWhy(name), firm: true})
			continue
		}
		rest = append(rest, t)
	}
	*candidates = rest
}

// reseedFollowers 是一台下载器这一轮跟着原种子的辅种。
type reseedFollowers struct {
	// of 是辅种 → 它跟着的原种子（键见 downloader.TorrentKey），只有管理范围里、受保护的原因挡不住它跟着删（见 protectedTorrent.firm）、
	// 不归刷流任务管的辅种
	of map[string]string
	// list 是 of 里的辅种，按下载器列出的顺序
	list []downloader.Torrent
	// byKey 是下载器里的全部种子
	byKey map[string]downloader.Torrent
}

// reseedLinksOn 是加进这台下载器的辅种记录（见 internal.ReseedLinks）；设置里查不到这台下载器时没有（都按普通种子管）。
func (c *CleanupMonitor) reseedLinksOn(dlName string) (map[string]string, error) {
	dlID := c.downloaderID(dlName)
	if dlID == nil {
		return nil, nil
	}
	return ptinternal.ReseedLinks(c.db, *dlID)
}

// reseedFollows 是下载器里跟着原种子的辅种：辅种 → 原种子（键见 downloader.TorrentKey）。links 是辅种记录，
// 要原种子还在 all 里、两个确实共用数据（见 DataSharing：记录过时了、数据挪走了的不算）。
// 辅种连成环时（原种子删了以后又被辅种加回来），环里最早加进下载器的那个当原种子，不再跟别的种子。
func reseedFollows(all []downloader.Torrent, links map[string]string, sharing *downloader.DataSharing) map[string]string {
	if len(links) == 0 {
		return nil
	}
	byKey := make(map[string]downloader.Torrent, len(all))
	for _, t := range all {
		byKey[downloader.TorrentKey(t)] = t
	}
	next := map[string]string{}
	for _, t := range all {
		k := downloader.TorrentKey(t)
		src := links[k]
		if src == "" || src == k {
			continue
		}
		if _, ok := byKey[src]; !ok {
			continue
		}
		for _, o := range sharing.Sharers(t) {
			if downloader.TorrentKey(o) == src {
				next[k] = src
				break
			}
		}
	}
	// 每个辅种只跟一个原种子：顺着走，走回这一趟走过的就是环
	done := map[string]bool{}
	for k := range next {
		var path []string
		at := map[string]int{}
		for cur := k; !done[cur]; {
			if i, seen := at[cur]; seen {
				root := path[i]
				for _, c := range path[i+1:] {
					if addedBefore(byKey[c], byKey[root]) {
						root = c
					}
				}
				delete(next, root)
				break
			}
			at[cur] = len(path)
			path = append(path, cur)
			n, ok := next[cur]
			if !ok {
				break
			}
			cur = n
		}
		for _, p := range path {
			done[p] = true
		}
	}
	return next
}

// addedBefore 报告 a 是不是比 b 先加进下载器；一样时按 info hash（结果和遍历顺序无关）。
func addedBefore(a, b downloader.Torrent) bool {
	if a.DateAdded != b.DateAdded {
		return a.DateAdded < b.DateAdded
	}
	return downloader.TorrentKey(a) < downloader.TorrentKey(b)
}

// followReason 是辅种跟着原种子 src 删的原因。
func followReason(src downloader.Torrent) []string {
	return []string{fmt.Sprintf("辅种：原种子「%s」这一轮删除，跟着一起删", src.Name)}
}

// withFollowers 把跟着要删的种子的辅种加进 toDelete（辅种的辅种也一层层跟上），写上原因。
func (f reseedFollowers) withFollowers(toDelete []downloader.Torrent, reasons map[string][]string) []downloader.Torrent {
	if len(f.list) == 0 || len(toDelete) == 0 {
		return toDelete
	}
	deleting := make(map[string]bool, len(toDelete))
	for _, t := range toDelete {
		deleting[downloader.TorrentKey(t)] = true
	}
	for changed := true; changed; {
		changed = false
		for _, t := range f.list {
			k := downloader.TorrentKey(t)
			if deleting[k] || !deleting[f.of[k]] {
				continue
			}
			deleting[k], changed = true, true
			toDelete = append(toDelete, t)
			reasons[t.ID] = followReason(f.byKey[f.of[k]])
		}
	}
	return toDelete
}

// sources 是 toDelete 里跟着原种子删的辅种 → 原种子（都是任务编号）：删除前复查拿掉了原种子时，辅种也不删。
func (f reseedFollowers) sources(toDelete []downloader.Torrent) map[string]string {
	if len(f.of) == 0 {
		return nil
	}
	out := map[string]string{}
	for _, t := range toDelete {
		if src, ok := f.of[downloader.TorrentKey(t)]; ok {
			out[t.ID] = f.byKey[src].ID
		}
	}
	return out
}

// splitFollowers 从受保护的与候选里拿出跟着原种子的辅种（follows 见 reseedFollows）：管理范围里、不归刷流任务管的辅种，
// 带 hard 保护的、有进行中的辅种任务要用它数据的（见 holdBusy）留在受保护里（原种子删了它也不删），
// 只命中 soft 保护的与候选里的都拿出来，不再单独判断。
func splitFollowers(all, managed []downloader.Torrent, follows map[string]string, protected *[]protectedTorrent,
	candidates *[]downloader.Torrent, brushOwned map[string]bool,
) reseedFollowers {
	f := reseedFollowers{of: map[string]string{}}
	if len(follows) == 0 {
		return f
	}
	eligible := func(t downloader.Torrent) bool {
		k := downloader.TorrentKey(t)
		_, ok := follows[k]
		return ok && !brushOwned[k]
	}
	take := map[string]bool{}
	kept := (*protected)[:0:0]
	for _, p := range *protected {
		if !p.firm && eligible(p.t) {
			take[downloader.TorrentKey(p.t)] = true
			continue
		}
		kept = append(kept, p)
	}
	rest := (*candidates)[:0:0]
	for _, t := range *candidates {
		if eligible(t) {
			take[downloader.TorrentKey(t)] = true
			continue
		}
		rest = append(rest, t)
	}
	*protected, *candidates = kept, rest
	if len(take) == 0 {
		return f
	}
	for _, t := range managed {
		if k := downloader.TorrentKey(t); take[k] {
			f.of[k] = follows[k]
			f.list = append(f.list, t)
		}
	}
	f.byKey = make(map[string]downloader.Torrent, len(all))
	for _, t := range all {
		f.byKey[downloader.TorrentKey(t)] = t
	}
	return f
}

// limitTo 是只剩 list 里这些辅种的 f（紧急清理不挑已经硬链接进媒体库的种子，见 withoutLinked）。
func (f reseedFollowers) limitTo(list []downloader.Torrent) reseedFollowers {
	out := reseedFollowers{of: make(map[string]string, len(list)), list: list, byKey: f.byKey}
	for _, t := range list {
		k := downloader.TorrentKey(t)
		out.of[k] = f.of[k]
	}
	return out
}

// together 报告紧急清理挑的这一组里，跟着原种子的辅种都和原种子一起删：原种子在组里，或者已经要删。
func (f reseedFollowers) together(group []downloader.Torrent, deleting map[string]bool) bool {
	if len(f.of) == 0 {
		return true
	}
	in := make(map[string]bool, len(group))
	for _, g := range group {
		in[downloader.TorrentKey(g)] = true
	}
	for _, g := range group {
		if src, ok := f.of[downloader.TorrentKey(g)]; ok && !in[src] && !deleting[src] {
			return false
		}
	}
	return true
}
