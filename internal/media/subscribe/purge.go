package subscribe

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/sunerpy/pt-tools/internal/media/organize"
)

// 「彻底删除」（条目详情）：删除一部片的范围里，库里的全部文件、种子连数据、用着同一份文件的关联种子，以及在 pt-tools 看得到的
// 目录里找到的其他硬链接。先查找（organize 的后台任务），再按查找结果删；查找以后库或种子变了的要重新查找。

// ItemLinkScanRequest 是开始查找的请求：删除的选择器与是不是连导入前就有的文件一起删。
type ItemLinkScanRequest struct {
	DeleteSelector
	AllowExisting bool `json:"allow_existing"`
}

// LinkedView 是查找到的关联种子现在的样子：能不能删按保护规则（读不到保护规则时一律受保护）；不在下载器里了的 Present 为假。
type LinkedView struct {
	organize.LinkedTorrent
	Present    bool   `json:"present"`
	Deletable  bool   `json:"deletable"`
	Rule       string `json:"rule,omitempty"`
	Why        string `json:"why,omitempty"`
	Protection string `json:"protection,omitempty"`
}

// ItemLinkScan 是一次查找：查找的进度与结果，做完以后带上关联种子能不能删。
type ItemLinkScan struct {
	organize.LinkScanView
	LinkedTorrents []LinkedView `json:"linked_torrents"`
}

// linkErr 把整理入库的错误换成订阅的（参数不对、找不到）；指纹对不上与服务没运行原样回（接口按它们回 409 与 503）。
func linkErr(err error) error {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, organize.ErrInvalid):
		return fmt.Errorf("%w: %s", ErrInvalid, strings.TrimPrefix(err.Error(), organize.ErrInvalid.Error()+": "))
	case errors.Is(err, organize.ErrNotFound):
		return fmt.Errorf("%w: %s", ErrNotFound, strings.TrimPrefix(err.Error(), organize.ErrNotFound.Error()+": "))
	}
	return err
}

// linkKey 是删除范围的规范化写法（查找结果按它与指纹认）。
func linkKey(sel DeleteSelector, allowExisting bool) string {
	return fmt.Sprintf("item|%s|%d|%d|%t|%v|%t", sel.MediaType, sel.TMDBID, sel.Season, sel.AllSeasons, sel.Episodes, allowExisting)
}

// itemLinkScope 是删除范围的查找内容：库里能删的全部文件（导入前就有的要 allowExisting），范围里还在下载器里的关联种子。
func (s *Service) itemLinkScope(ctx context.Context, sel DeleteSelector, allowExisting bool) (organize.LinkScope, error) {
	scope := organize.LinkScope{Key: linkKey(sel, allowExisting), AllowExisting: allowExisting}
	files, err := s.cfg.Deleter.LibraryFiles(ctx, sel.files())
	if err != nil {
		return scope, err
	}
	for _, f := range files {
		if f.Deletable && (allowExisting || !f.Existing) {
			scope.Records = append(scope.Records, f.ID)
		}
	}
	_, refs, err := s.deleteScope(ctx, sel)
	if err != nil {
		return scope, err
	}
	byDL, order := refsByDownloader(refs)
	for _, id := range order {
		live, lerr := s.freshTorrents(ctx, id)
		if lerr != nil {
			// 读不到的下载器：它的种子不算进查找（删的时候照样会因为读不到而不删）
			continue
		}
		for _, r := range byDL[id] {
			if _, ok := live.byHash[r.hash]; ok {
				// 种子里还有这次没选的集（整季包、合集）：只查找和范围里的记录是同一个文件的那些
				more, _ := sel.coversMore(r)
				scope.Torrents = append(scope.Torrents, organize.LinkTorrent{DownloaderID: id, Hash: r.hash, OnlyRecords: more})
			}
		}
	}
	return scope, nil
}

// StartItemLinkScan 开始查找删除范围的其他硬链接与关联种子（后台进行，见 organize.StartLinkScan）。
func (s *Service) StartItemLinkScan(ctx context.Context, in ItemLinkScanRequest) (*ItemLinkScan, error) {
	sel, err := in.normalized()
	if err != nil {
		return nil, err
	}
	if s.cfg.Deleter == nil {
		return nil, errors.New("整理入库服务没有启动")
	}
	scope, err := s.itemLinkScope(ctx, sel, in.AllowExisting)
	if err != nil {
		return nil, err
	}
	v, err := s.cfg.Deleter.StartLinkScan(ctx, scope)
	if err != nil {
		return nil, linkErr(err)
	}
	return &ItemLinkScan{LinkScanView: v, LinkedTorrents: []LinkedView{}}, nil
}

// LinkScan 是查找的进度与结果；做完以后现读关联种子所在的下载器，按保护规则写能不能删。
func (s *Service) LinkScan(ctx context.Context, id string) (*ItemLinkScan, error) {
	if s.cfg.Deleter == nil {
		return nil, errors.New("整理入库服务没有启动")
	}
	v, err := s.cfg.Deleter.LinkScan(id)
	if err != nil {
		return nil, linkErr(err)
	}
	out := &ItemLinkScan{LinkScanView: v, LinkedTorrents: []LinkedView{}}
	if v.Status == organize.LinkDone {
		out.LinkedTorrents = s.linkedViews(ctx, v.Linked)
	}
	return out, nil
}

// linkedViews 现读这些种子所在的下载器，写上还在不在、按保护规则能不能删（读不到保护规则时一律受保护）。
func (s *Service) linkedViews(ctx context.Context, list []organize.LinkedTorrent) []LinkedView {
	out := make([]LinkedView, 0, len(list))
	if len(list) == 0 {
		return out
	}
	g, gerr := s.guard(ctx)
	lives := map[uint]*liveList{}
	for _, l := range list {
		lv := LinkedView{LinkedTorrent: l}
		live, ok := lives[l.DownloaderID]
		if !ok {
			live, _ = s.freshTorrents(ctx, l.DownloaderID)
			lives[l.DownloaderID] = live
		}
		if live != nil {
			if t, found := live.byHash[strings.ToLower(l.Hash)]; found {
				lv.Present = true
				if g == nil {
					lv.Rule, lv.Why = "unknown", "读不到删种的保护规则"
					if gerr != nil {
						lv.Protection = gerr.Error()
					}
				} else {
					p := g.Check(t)
					lv.Deletable, lv.Rule, lv.Why, lv.Protection = p.Rule == "", p.Rule, protectWhy(p, t), p.Text
				}
			}
		}
		out = append(out, lv)
	}
	return out
}

// checkPurge 核对彻底删除的请求：查找做完了、范围没变（指纹相同）、库里能删的文件全选了；回现在仍在用这些文件的关联种子
// （当作这一部的种子，可以在这次删；受保护的照旧要确认）。
func (s *Service) checkPurge(ctx context.Context, sel DeleteSelector, req DeleteRequest, ids []uint) (*organize.PurgeCheck, []*torrentRef, error) {
	if strings.TrimSpace(req.LinkScanID) == "" {
		return nil, nil, fmt.Errorf("%w: 彻底删除要先查找硬链接", ErrInvalid)
	}
	scope, err := s.itemLinkScope(ctx, sel, req.AllowExisting)
	if err != nil {
		return nil, nil, err
	}
	if _, err = s.cfg.Deleter.CheckLinkScan(ctx, req.LinkScanID, scope); err != nil {
		return nil, nil, linkErr(err)
	}
	want := slices.Clone(scope.Records)
	slices.Sort(want)
	if !slices.Equal(want, ids) {
		return nil, nil, fmt.Errorf("%w: 彻底删除要删这一部在库里的全部文件", ErrInvalid)
	}
	chk, err := s.purgeCheck(ctx, req.LinkScanID)
	if err != nil {
		return nil, nil, err
	}
	out := make([]*torrentRef, 0, len(chk.Linked))
	for _, l := range chk.Linked {
		out = append(out, &torrentRef{downloaderID: l.DownloaderID, hash: strings.ToLower(l.Hash), title: l.Name})
	}
	return chk, out, nil
}

// ErrBlocked 表示这次彻底删除做不了（有下载器读不到、目录有重复挂载、读不到整理记录）：什么都没删，原因写在错误里。
var ErrBlocked = errors.New("这次彻底删除做不了，什么都没删")

// purgeCheck 是删除前的复查（见 organize.PurgeCheck）：有判断不了的（Unreachable）时回 ErrBlocked，在任何删除以前。
func (s *Service) purgeCheck(ctx context.Context, id string) (*organize.PurgeCheck, error) {
	chk, err := s.cfg.Deleter.PurgeCheck(ctx, id)
	if err != nil {
		return nil, linkErr(err)
	}
	if len(chk.Unreachable) > 0 {
		return nil, fmt.Errorf("%w：%s", ErrBlocked, strings.Join(chk.Unreachable, "；"))
	}
	return chk, nil
}

// keepDataOf 算出连数据删会删到别人数据的种子：要连数据删的种子的数据文件里，有路径是范围以外的整理记录用着的（Pinned），
// 或者还有这次不会删的种子用着同一个路径（没选的、只删种子的、受保护没确认的、不是这一部的、只用着一部分的、可能在用的）。
// 这些种子只删种子、数据留着；值是原因。allowed 是这次能删的种子（这一部的与关联种子）。
func (s *Service) keepDataOf(ctx context.Context, chk *organize.PurgeCheck, allowed []*torrentRef, torrents []DeleteTorrentReq, confirmed map[TorrentKey]bool) map[TorrentKey]string {
	out := map[TorrentKey]string{}
	if chk == nil {
		return out
	}
	ok := map[TorrentKey]bool{}
	for _, r := range allowed {
		ok[TorrentKey{DownloaderID: r.downloaderID, Hash: strings.ToLower(r.hash)}] = true
	}
	var list []organize.LinkedTorrent
	for _, t := range torrents {
		if t.DeleteData && ok[t.TorrentKey] {
			list = append(list, organize.LinkedTorrent{DownloaderID: t.DownloaderID, Hash: t.Hash})
		}
	}
	// 会连数据删的：请求里连数据删的、能删的、现在还在、不受保护或确认了的
	will := map[string]bool{}
	for _, v := range s.linkedViews(ctx, list) {
		k := TorrentKey{DownloaderID: v.DownloaderID, Hash: strings.ToLower(v.Hash)}
		if v.Present && (v.Deletable || confirmed[k]) {
			will[organize.TorrentUseKey(v.DownloaderID, v.Hash)] = true
		}
	}
	users := map[string][]string{}
	for k, paths := range chk.Uses {
		for _, p := range paths {
			users[p] = append(users[p], k)
		}
	}
	names := map[string]string{}
	for _, l := range slices.Concat(chk.Linked, chk.Partial, chk.Unknown) {
		names[organize.TorrentUseKey(l.DownloaderID, l.Hash)] = l.Name
	}
	for _, r := range allowed {
		if r.title != "" {
			names[organize.TorrentUseKey(r.downloaderID, r.hash)] = r.title
		}
	}
	for _, t := range torrents {
		if !t.DeleteData {
			continue
		}
		k := organize.TorrentUseKey(t.DownloaderID, t.Hash)
		for _, p := range chk.Uses[k] {
			if pin, found := chk.Pinned[p]; found {
				out[t.TorrentKey] = "数据文件是整理记录" + pin.Label + "在用的"
				break
			}
			for _, u := range users[p] {
				if u == k || will[u] {
					continue
				}
				name := names[u]
				if name == "" {
					name = u
				}
				out[t.TorrentKey] = "数据还有种子「" + name + "」在用"
				break
			}
			if out[t.TorrentKey] != "" {
				break
			}
		}
	}
	return out
}

// purgeLinks 在种子与库文件删完以后删查找到的其他位置的链接，结果写进 res.Links；出错时写一步失败。
func (s *Service) purgeLinks(ctx context.Context, id string, res *DeleteResult) {
	var deleted []organize.LinkTorrent
	for _, st := range res.Steps {
		if st.Kind == DeleteStepTorrent && st.OK && st.dataDeleted {
			deleted = append(deleted, organize.LinkTorrent{DownloaderID: st.DownloaderID, Hash: st.Hash})
		}
	}
	p, err := s.cfg.Deleter.PurgeLinks(ctx, id, deleted)
	if err != nil {
		res.add(DeleteStep{Kind: DeleteStepLinks, Target: "其他位置的硬链接", Message: err.Error()})
		return
	}
	res.Links = p
}
