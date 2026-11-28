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

// TorrentPurgeRecord 是这个种子整理进库的一条记录。
type TorrentPurgeRecord struct {
	ID         uint   `json:"id"`
	TargetPath string `json:"target_path"`
	LibraryID  uint   `json:"library_id"`
	Mode       string `json:"mode"`
	Size       int64  `json:"size"`
	Season     int    `json:"season"`
	Episode    int    `json:"episode"`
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

// torrentScope 是一个种子的查找范围：它整理出的记录与它自己（数据文件是已知路径）。
func (s *Service) torrentScope(ctx context.Context, dl uint, hash string) (organize.LinkScope, []models.MediaTransferHistory, error) {
	scope := organize.LinkScope{Key: torrentScanKey(dl, hash), Torrents: []organize.LinkTorrent{{DownloaderID: dl, Hash: hash}}}
	rows, err := s.torrentRecords(ctx, dl, hash)
	if err != nil {
		return scope, nil, err
	}
	for _, r := range rows {
		scope.Records = append(scope.Records, r.ID)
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
		return nil, err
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
		ItemLinkScan:  ItemLinkScan{LinkScanView: v, LinkedTorrents: []LinkedView{}},
		Records:       []TorrentPurgeRecord{},
		Subscriptions: []TorrentPurgeSubscription{},
	}
	if v.Status == organize.LinkDone {
		out.LinkedTorrents = s.linkedViews(ctx, v.Linked)
	}
	main := s.linkedViews(ctx, []organize.LinkedTorrent{{DownloaderID: dl, Hash: hash}})[0]
	if live, err := s.freshTorrents(ctx, dl); err == nil {
		main.Downloader = live.name
		if t, found := live.byHash[hash]; found {
			main.Name = t.Name
		}
	}
	out.Torrent = main
	rows, err := s.torrentRecords(ctx, dl, hash)
	if err != nil {
		return nil, err
	}
	for _, r := range rows {
		out.Records = append(out.Records, TorrentPurgeRecord{
			ID: r.ID, TargetPath: r.TargetPath, LibraryID: r.LibraryID, Mode: r.Mode, Size: r.Size, Season: r.Season, Episode: r.Episode,
		})
	}
	subs, err := s.torrentSubscriptions(ctx, dl, hash)
	if err != nil {
		return nil, err
	}
	for i := range subs {
		out.Subscriptions = append(out.Subscriptions, TorrentPurgeSubscription{ID: subs[i].ID, Title: subscriptionTitle(&subs[i]), Status: subs[i].Status})
	}
	return out, nil
}

// PurgeTorrent 按做完的查找彻底删除一个种子：查找以后这个种子整理出的记录、种子还在不在或路径映射变了回 organize.ErrStale；
// 先（默认）暂停下载过它的订阅，再在删除锁里现读下载器删这个种子与现在仍用着这些文件的关联种子（都连数据，受保护的要确认），
// 再连文件删它整理出的记录，最后删找到的其他位置的链接（见 organize.PurgeLinks）。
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
	scope, rows, err := s.torrentScope(ctx, dl, hash)
	if err != nil {
		return nil, err
	}
	if _, err = s.cfg.Deleter.CheckLinkScan(ctx, req.ScanID, scope); err != nil {
		return nil, linkErr(err)
	}
	linked, err := s.cfg.Deleter.RelinkScan(ctx, req.ScanID)
	if err != nil {
		return nil, linkErr(err)
	}
	res := &DeleteResult{Steps: []DeleteStep{}}
	if action == DeleteSubPause {
		subs, serr := s.torrentSubscriptions(ctx, dl, hash)
		if serr != nil {
			return nil, serr
		}
		for i := range subs {
			res.add(s.deleteSubStep(ctx, &subs[i], DeleteSubPause))
		}
	}
	refs := []*torrentRef{{downloaderID: dl, hash: hash}}
	torrents := []DeleteTorrentReq{{TorrentKey: TorrentKey{DownloaderID: dl, Hash: hash}, DeleteData: true}}
	for _, l := range linked {
		k := TorrentKey{DownloaderID: l.DownloaderID, Hash: strings.ToLower(l.Hash)}
		refs = append(refs, &torrentRef{downloaderID: k.DownloaderID, hash: k.Hash, title: l.Name})
		torrents = append(torrents, DeleteTorrentReq{TorrentKey: k, DeleteData: true})
	}
	confirmed := map[TorrentKey]bool{}
	for _, k := range req.ConfirmProtected {
		confirmed[k.normalized()] = true
	}
	ids := make([]uint, 0, len(rows))
	for _, r := range rows {
		ids = append(ids, r.ID)
	}
	slices.Sort(ids)
	s.deleteTorrents(ctx, refs, torrents, confirmed, ids, res)
	ofTorrent := func(r models.MediaTransferHistory) bool {
		return r.DownloaderID == dl && strings.EqualFold(r.InfoHash, hash)
	}
	for _, id := range ids {
		res.add(s.deleteFileStep(ctx, ofTorrent, "不是这个种子整理出的记录，没有删", id, false))
	}
	s.purgeLinks(ctx, req.ScanID, res)
	s.cfg.Logger.Infof("[媒体库] 彻底删除种子 %d/%s：%s", dl, hash, stepsSummary(res))
	return res, nil
}
