package subscribe

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/sunerpy/pt-tools/internal/media/organize"
	"github.com/sunerpy/pt-tools/models"
)

// 一个种子的「彻底删除」（App 的种子页）：这个种子连数据、它整理进库的文件、用着同一份文件的关联种子，以及在 pt-tools
// 看得到的目录里找到的其他硬链接一起删。和条目详情的彻底删除用同一个查找（organize 的后台任务），范围是这个种子：
// 要找的文件是它的数据文件与它整理出的记录；删的时候先（默认）暂停关联的订阅，再删种子与关联种子、库文件，最后删其他链接。

// TorrentPurgeTarget 认一个下载器里的种子：TaskID 是下载器里的编号（qBittorrent 是 hash）。
type TorrentPurgeTarget struct {
	DownloaderID uint   `json:"downloader_id"`
	TaskID       string `json:"task_id"`
}

// TorrentPurgeRecord 是这个种子整理进库的一条记录：Deletable 为假时这次不删（Note 写原因，例如移动整理的文件是唯一的一份）。
type TorrentPurgeRecord struct {
	ID           uint                   `json:"id"`
	TargetPath   string                 `json:"target_path"`
	LibraryID    uint                   `json:"library_id"`
	Mode         string                 `json:"mode"`
	Size         int64                  `json:"size"`
	Season       int                    `json:"season"`
	Episode      int                    `json:"episode"`
	Deletable    bool                   `json:"deletable"`
	Note         string                 `json:"note,omitempty"`
	RelatedFiles []organize.RelatedFile `json:"-"`
}

// recordNote 是这次不删一条记录的原因（能删时为空）：移动整理的文件是唯一的一份，导入前就有的要到条目详情里另外勾。
func recordNote(r *models.MediaTransferHistory) string {
	switch r.Mode {
	case models.MediaModeMove:
		return "移动整理的文件是唯一的一份，不在这里删"
	case models.MediaModeExisting:
		return "导入前就有的文件，要到条目详情里另外勾了才删"
	}
	return ""
}

// TorrentPurgeSubscription 是下载过这个种子的订阅（删的时候默认暂停）。
type TorrentPurgeSubscription struct {
	ID     uint   `json:"id"`
	Title  string `json:"title"`
	Status string `json:"status"`
}

// TorrentPurgeScan 是一次查找：查找的进度与结果，加上这个种子现在的样子（能不能删）、它整理进库的记录与下载过它的订阅。
type TorrentPurgeScan struct {
	ItemLinkScan
	Torrent       LinkedView                 `json:"torrent"`
	Records       []TorrentPurgeRecord       `json:"records"`
	Subscriptions []TorrentPurgeSubscription `json:"subscriptions"`
}

// TorrentPurgeRequest 是删除的请求：做完的查找、受保护的种子里确认了要删的、订阅怎么办（pause 暂停，默认；keep 不动）。
type TorrentPurgeRequest struct {
	ScanID           string       `json:"scan_id"`
	ConfirmProtected []TorrentKey `json:"confirm_protected"`
	Subscription     string       `json:"subscription"`
}

const torrentKeyPrefix = "torrent|"

func torrentScanKey(dl uint, hash string) string {
	return fmt.Sprintf("%s%d|%s", torrentKeyPrefix, dl, strings.ToLower(hash))
}

// parseTorrentScanKey 从查找的范围认出种子（不是种子的查找 ok 为假）。
func parseTorrentScanKey(key string) (uint, string, bool) {
	rest, ok := strings.CutPrefix(key, torrentKeyPrefix)
	if !ok {
		return 0, "", false
	}
	idText, hash, ok := strings.Cut(rest, "|")
	id, err := strconv.ParseUint(idText, 10, 64)
	if !ok || err != nil || id == 0 || hash == "" {
		return 0, "", false
	}
	return uint(id), hash, true
}

// torrentRecords 是这个种子整理出、还在的记录（不管整理方式：能不能查找、能不能删由整理入库判断）。
func (s *Service) torrentRecords(ctx context.Context, dl uint, hash string) ([]models.MediaTransferHistory, error) {
	var rows []models.MediaTransferHistory
	if err := s.cfg.DB.WithContext(ctx).
		Where("downloader_id = ? AND lower(info_hash) = ? AND status = ?", dl, hash, models.MediaTransferDone).
		Order("id").Find(&rows).Error; err != nil {
		return nil, fmt.Errorf("读取整理记录失败: %w", err)
	}
	return rows, nil
}

// torrentScope 是一个种子的查找范围：它整理出的、这次要删的记录与它自己（数据文件是已知路径）；rows 是它整理出的全部记录。
func (s *Service) torrentScope(ctx context.Context, dl uint, hash string) (organize.LinkScope, []models.MediaTransferHistory, error) {
	scope := organize.LinkScope{Key: torrentScanKey(dl, hash), Torrents: []organize.LinkTorrent{{DownloaderID: dl, Hash: hash}}}
	rows, err := s.torrentRecords(ctx, dl, hash)
	if err != nil {
		return scope, nil, err
	}
	for i := range rows {
		// 这次不删的记录（移动整理的、导入前就有的）不算进范围：它们在库里的文件找到了也不删
		if recordNote(&rows[i]) == "" {
			scope.Records = append(scope.Records, rows[i].ID)
		}
	}
	return scope, rows, nil
}

// torrentSubscriptions 是下载过这个种子的订阅（按订阅编号）。
func (s *Service) torrentSubscriptions(ctx context.Context, dl uint, hash string) ([]models.MediaSubscription, error) {
	var ids []uint
	if err := s.cfg.DB.WithContext(ctx).Model(&models.MediaSubscriptionTorrent{}).
		Where("downloader_id = ? AND lower(info_hash) = ?", dl, hash).Distinct().Pluck("subscription_id", &ids).Error; err != nil {
		return nil, fmt.Errorf("读取订阅的种子失败: %w", err)
	}
	subs := []models.MediaSubscription{}
	if len(ids) == 0 {
		return subs, nil
	}
	if err := s.cfg.DB.WithContext(ctx).Where("id IN ?", ids).Order("id").Find(&subs).Error; err != nil {
		return nil, fmt.Errorf("读取订阅失败: %w", err)
	}
	return subs, nil
}

// StartTorrentPurgeScan 开始查找一个种子的其他硬链接与关联种子（后台进行，见 organize.StartLinkScan）：现读下载器认出这个种子。
func (s *Service) StartTorrentPurgeScan(ctx context.Context, in TorrentPurgeTarget) (*TorrentPurgeScan, error) {
	in.TaskID = strings.TrimSpace(in.TaskID)
	if in.DownloaderID == 0 || in.TaskID == "" || len(in.TaskID) > 128 {
		return nil, fmt.Errorf("%w: 要写下载器编号与种子编号", ErrInvalid)
	}
	if s.cfg.Deleter == nil {
		return nil, errors.New("整理入库服务没有启动")
	}
	live, err := s.freshTorrents(ctx, in.DownloaderID)
	if err != nil {
		return nil, fmt.Errorf("%w：%s", ErrBlocked, err.Error())
	}
	hash := ""
	for h, t := range live.byHash {
		if t.ID == in.TaskID || h == strings.ToLower(in.TaskID) {
			hash = h
			break
		}
	}
	if hash == "" {
		return nil, fmt.Errorf("%w: 下载器里没有这个种子", ErrNotFound)
	}
	scope, _, err := s.torrentScope(ctx, in.DownloaderID, hash)
	if err != nil {
		return nil, err
	}
	v, err := s.cfg.Deleter.StartLinkScan(ctx, scope)
	if err != nil {
		return nil, linkErr(err)
	}
	return s.torrentPurgeView(ctx, v)
}

// TorrentPurgeScan 是一个种子的查找的进度与结果（不是种子的查找回 ErrNotFound）。
func (s *Service) TorrentPurgeScan(ctx context.Context, id string) (*TorrentPurgeScan, error) {
	if s.cfg.Deleter == nil {
		return nil, errors.New("整理入库服务没有启动")
	}
	v, err := s.cfg.Deleter.LinkScan(id)
	if err != nil {
		return nil, linkErr(err)
	}
	return s.torrentPurgeView(ctx, v)
}

func (s *Service) torrentPurgeView(ctx context.Context, v organize.LinkScanView) (*TorrentPurgeScan, error) {
	dl, hash, ok := parseTorrentScanKey(v.Key)
	if !ok {
		return nil, fmt.Errorf("%w: 不是种子的查找", ErrNotFound)
	}
	out := &TorrentPurgeScan{
		ItemLinkScan:  ItemLinkScan{LinkScanView: v, LinkedTorrents: []LinkedView{}, KeepData: []KeepDataNote{}},
		Records:       []TorrentPurgeRecord{},
		Subscriptions: []TorrentPurgeSubscription{},
	}
	tasks := map[string]organize.PurgeTask{}
	s.withRecheck(ctx, &out.ItemLinkScan, tasks)
	main := LinkedView{LinkedTorrent: organize.LinkedTorrent{DownloaderID: dl, Hash: hash}}
	if live, err := s.freshTorrents(ctx, dl); err == nil {
		main.Downloader = live.name
		if t, found := live.byHash[hash]; found {
			main.Name = t.Name
			g, gerr := s.guard(ctx)
			main.inspect(t, g, gerr, tasks)
		}
	} else {
		// 下载器读不到：看不出种子还在不在，按在、受保护显示（删的时候照样现读）
		main.Present, main.Deletable, main.Why = true, false, "读不到下载器："+err.Error()
	}
	out.Torrent = main
	rows, err := s.torrentRecords(ctx, dl, hash)
	if err != nil {
		return nil, err
	}
	for i := range rows {
		r := &rows[i]
		note := recordNote(r)
		out.Records = append(out.Records, TorrentPurgeRecord{
			ID: r.ID, TargetPath: r.TargetPath, LibraryID: r.LibraryID, Mode: r.Mode, Size: r.Size, Season: r.Season, Episode: r.Episode,
			Deletable: note == "", Note: note, RelatedFiles: v.RelatedFiles[r.ID],
		})
	}
	subs, err := s.torrentSubscriptions(ctx, dl, hash)
	if err != nil {
		return nil, err
	}
	for i := range subs {
		out.Subscriptions = append(out.Subscriptions, TorrentPurgeSubscription{ID: subs[i].ID, Title: subscriptionTitle(&subs[i]), Status: subs[i].Status})
	}
	if v.Status == organize.LinkDone && len(out.Unreachable) == 0 {
		for _, k := range out.KeepData {
			key := organize.TorrentUseKey(k.DownloaderID, k.Hash)
			if task, ok := tasks[key]; ok {
				task.KeepData = true
				tasks[key] = task
			}
		}
		// 查找列出了这个任务，现读下载器却看不到时，不能略过它并开放确认。
		if len(tasks) != 1+len(out.LinkedTorrents) || s.cfg.Deleter.CheckPurgeTasks(v.ID, tasks, nil) != nil {
			out.Unreachable = append(out.Unreachable, "任务状态已变化或无法核实，请重新查找")
			s.cfg.Deleter.ForgetLinkScan(v.ID)
		}
	}
	return out, nil
}

// PurgeTorrent 按做完的查找彻底删除一个种子：查找以后这个种子整理出的记录、种子还在不在或路径映射变了，或者有查找时没列出的种子
// 也用上了这些文件，回 organize.ErrStale；有判断不了的（下载器读不到等）回 ErrBlocked，都在任何删除以前。
// 先（默认）暂停下载过它的订阅，再在删除锁里现读下载器删这个种子与查找时列出、现在仍用着这些文件的关联种子（都连数据，受保护的
// 要确认；数据还有不删的种子或别的整理记录在用时只删种子），再连文件删它整理出的记录（移动整理的不删），最后删找到的其他位置的链接
// （见 organize.PurgeLinks）。
func (s *Service) PurgeTorrent(ctx context.Context, req TorrentPurgeRequest) (*DeleteResult, error) {
	req.ScanID = strings.TrimSpace(req.ScanID)
	if req.ScanID == "" || len(req.ScanID) > 64 {
		return nil, fmt.Errorf("%w: 要写查找编号", ErrInvalid)
	}
	action := req.Subscription
	if action == "" {
		action = DeleteSubPause
	}
	if action != DeleteSubPause && action != DeleteSubKeep {
		return nil, fmt.Errorf("%w: 订阅要选 pause 或 keep", ErrInvalid)
	}
	if s.cfg.Deleter == nil {
		return nil, errors.New("整理入库服务没有启动")
	}
	v, err := s.cfg.Deleter.LinkScan(req.ScanID)
	if err != nil {
		return nil, linkErr(err)
	}
	dl, hash, ok := parseTorrentScanKey(v.Key)
	if !ok {
		return nil, fmt.Errorf("%w: 不是种子的查找", ErrInvalid)
	}
	// 种子所在的下载器读不到：判断不了（不当成查找以后变了）
	if _, lerr := s.freshTorrents(ctx, dl); lerr != nil {
		return nil, fmt.Errorf("%w：%s", ErrBlocked, lerr.Error())
	}
	scope, rows, err := s.torrentScope(ctx, dl, hash)
	if err != nil {
		return nil, err
	}
	if _, err = s.cfg.Deleter.CheckLinkScan(ctx, req.ScanID, scope); err != nil {
		return nil, linkErr(err)
	}
	chk, err := s.purgeCheck(ctx, req.ScanID)
	if err != nil {
		return nil, err
	}
	shown := map[string][]string{}
	for _, l := range v.Linked {
		shown[organize.TorrentUseKey(l.DownloaderID, l.Hash)] = l.Paths
	}
	for _, l := range chk.Linked {
		paths, found := shown[organize.TorrentUseKey(l.DownloaderID, l.Hash)]
		if !found {
			// 这次查找已经过时：丢掉它，重新查找才是新的一次
			s.cfg.Deleter.ForgetLinkScan(req.ScanID)
			return nil, fmt.Errorf("%w（种子「%s」查找以后也用上了这些文件）", organize.ErrStale, l.Name)
		}
		if !slices.Equal(paths, l.Paths) {
			s.cfg.Deleter.ForgetLinkScan(req.ScanID)
			return nil, organize.ErrStale
		}
	}
	linked := chk.Linked
	refs := []*torrentRef{{downloaderID: dl, hash: hash}}
	torrents := []DeleteTorrentReq{{TorrentKey: TorrentKey{DownloaderID: dl, Hash: hash}, DeleteData: true}}
	for _, l := range linked {
		k := TorrentKey{DownloaderID: l.DownloaderID, Hash: strings.ToLower(l.Hash)}
		refs = append(refs, &torrentRef{downloaderID: k.DownloaderID, hash: k.Hash, title: l.Name})
		torrents = append(torrents, DeleteTorrentReq{TorrentKey: k, DeleteData: true})
	}
	confirmed := map[TorrentKey]bool{}
	confirmedKeys := map[string]bool{}
	for _, k := range req.ConfirmProtected {
		confirmed[k.normalized()] = true
		confirmedKeys[organize.TorrentUseKey(k.DownloaderID, k.Hash)] = true
	}
	ids := make([]uint, 0, len(rows))
	for i := range rows {
		if recordNote(&rows[i]) == "" {
			ids = append(ids, rows[i].ID)
		}
	}
	slices.Sort(ids)
	tasks := map[string]organize.PurgeTask{}
	list := append([]organize.LinkedTorrent{{DownloaderID: dl, Hash: hash}}, linked...)
	views := s.linkedViews(ctx, list, tasks)
	if len(tasks) != len(list) {
		s.cfg.Deleter.ForgetLinkScan(req.ScanID)
		return nil, organize.ErrStale
	}
	keep := keepDataForViews(chk, refs, torrents, confirmed, views)
	for k := range keep {
		key := organize.TorrentUseKey(k.DownloaderID, k.Hash)
		task := tasks[key]
		task.KeepData = true
		tasks[key] = task
	}
	overlap, err := purgeRecordUses(chk, torrents, keep)
	if err != nil {
		return nil, err
	}
	var subs []models.MediaSubscription
	if action == DeleteSubPause {
		subs, err = s.torrentSubscriptions(ctx, dl, hash)
		if err != nil {
			return nil, err
		}
	}
	if err := s.cfg.Deleter.CheckPurgeTasks(req.ScanID, tasks, confirmedKeys); err != nil {
		s.cfg.Deleter.ForgetLinkScan(req.ScanID)
		return nil, err
	}
	for i, t := range torrents {
		task := tasks[organize.TorrentUseKey(t.DownloaderID, t.Hash)]
		torrents[i].checked = &task
	}
	res := &DeleteResult{Steps: []DeleteStep{}}
	for i := range subs {
		res.add(s.deleteSubStep(ctx, &subs[i], DeleteSubPause))
	}
	s.deleteTorrents(ctx, refs, torrents, confirmed, ids, keep, res)
	retained := retainedRecordIDs(res.Steps, overlap)
	ofTorrent := func(r models.MediaTransferHistory) bool {
		return r.DownloaderID == dl && strings.EqualFold(r.InfoHash, hash)
	}
	opt := organize.DeleteOptions{Files: true, ExpectedRemovalKeys: chk.RemovalKeys}
	for _, id := range ids {
		if retained[id] {
			res.add(retainedRecordStep(id))
			continue
		}
		res.add(s.deleteFileWith(ctx, ofTorrent, "不是这个种子整理出的记录，没有删", id, opt))
	}
	s.purgeLinks(ctx, req.ScanID, res, chk.Uses)
	s.cfg.Logger.Infof("[媒体库] 彻底删除种子 %d/%s：%s", dl, hash, stepsSummary(res))
	return res, nil
}
