package subscribe

import (
	"context"
	"fmt"
	"strings"
	"time"

	ptinternal "github.com/sunerpy/pt-tools/internal"
	"github.com/sunerpy/pt-tools/internal/media/organize"
	"github.com/sunerpy/pt-tools/models"
	"github.com/sunerpy/pt-tools/thirdpart/downloader"
)

// 下完了、还没整理入库的订阅种子（#1046）。追剧只认整理入库的结果：种子下完以后要等整理入库整理出记录才算入库，可整理入库
// 只在几种情况下才整理它——自动整理开着、种子是打开以后下完的、在自动整理的范围里、下完时没被暂停，而且整理成了。
// 任何一条不满足，这几集就一直是「下载中」，7 天以后还变成「缺」（2026-12-19 在假 qB 上复现了自动整理关着、打开以前就下完、
// 不在范围里、下完被暂停、整理失败这几种）。
//
// 现在订阅自己看下载器：订阅推送的、认领的 pt-tools 推送过的、再推过的、推送前辅种成了的种子在下载器里下完了（进度 100%，暂停、停止了的也算），
// 还没有整理记录时，订阅按自己的条目与媒体库让整理入库整理一次（同「重新整理」，不看自动整理的开关与范围），每个种子每
// reorgEvery 最多一次（只记在内存里：重启以后最多多整理一次，整理同一个种子不会重复放文件、重复写记录）；整理不成时原因写进
// 种子行的说明（写了整理记录的，原因在每个文件的记录里），详情里有「整理入库」。下完了的种子不再按 7 天判失败。
// 这些集仍是「下载中」（集的状态不加新的取值），进度里另外数出下完、等整理的集。
// 认领的下载器里已有的种子（站点名 downloader:<编号>，不是 pt-tools 推送的）不自己整理：那是用户自己加的种子，媒体库用「移动」时
// 整理会把它移出下载目录、不能再做种；说明里写明，用户点「整理入库」或打开定期扫描。
//
// 和已经整理好的种子共用文件的（推送前辅种在等的原种子先整理了）：整理记录按文件记、记在原种子名下，这个种子自己永远不会有
// 记录。这些文件的记录都是订阅的这个条目时直接标成已入库（见 sharedDone），否则说明里写明。

// 下完了、等整理入库的种子在说明里写的。
const (
	noteDownloadedWait    = "已下完，订阅稍后交给整理入库整理"
	noteDownloadedQueued  = "已下完，整理入库在后台整理，稍后在整理历史里看结果"
	noteDownloadedPartly  = "已下完，有文件已经整理入库，其余的在自动重试"
	noteDownloadedFailed  = "已下完，整理入库没有成功："
	noteDownloadedNoOrgan = "已下完，整理入库没有启动"
	// 整理写了记录、都没整理成：原因在每个文件的整理记录里（详情里就列在种子的说明下面），不再写一遍
	noteDownloadedFiles      = "已下完，整理入库没有成功，原因见每个文件的说明"
	noteDownloadedFilesRetry = "已下完，整理入库没有成功，会自动重试，原因见每个文件的说明"
	// noteSharedDone 是和别的种子共用文件、那些文件已经整理进这个订阅的条目时种子标成已入库写的
	noteSharedDone = "已整理入库（文件已经在库里，整理记录不在这个种子名下，例如和别的种子共用文件）"
	// noteSharedUpgrade 是洗版的订阅遇到共用文件写的：标成已入库就不再做洗版替换、不改版本锁，旧版本会留在库里，所以不认
	noteSharedUpgrade = "已下完，文件已经由别的种子整理进这个条目；洗版订阅不按别的种子的整理记录认入库（不会换掉旧版本），在「整理历史」里确认后处理"
	// noteStuckUnknown 是推送满 7 天、这一拍看不出下没下完（下载器读不到、校验中、出错、推送前辅种还没成）时写的：先不判失败
	noteStuckUnknown = "7 天仍未整理入库，这次看不到下载器里这个种子的状态（下载器读不到、列表里暂时没有、校验中或出错），先不判失败"
	// noteDownloadedAdopted 是认领的下载器里已有的种子（不是 pt-tools 推送的）下完了写的：订阅不替用户整理它
	noteDownloadedAdopted = "已下完。这是认领的下载器里已有的种子，订阅不自己整理：点「整理入库」，或在整理入库里打开定期扫描"
	// noteDownloadedError 是下完以后在下载器里出错了的（文件不在了、磁盘没挂上）：不整理，也不按 7 天判失败，要用户处理
	noteDownloadedError = "已下完，下载器里这个种子出错了（例如文件不在了）：在下载器里重新校验，或者删掉它让订阅重新找"
)

// settled 报告下载器里这个种子的进度能不能用：校验中的进度在变，出错的（文件丢了、磁盘满了）进度不可信，
// 认不出的状态（qBittorrent 移动文件中、分配空间中）也先不看。
func settled(dt downloader.Torrent) bool {
	return dt.State != downloader.TorrentChecking && dt.State != downloader.TorrentError && dt.State != downloader.TorrentUnknown
}

// reseedPending 报告推送前辅种（#933）记下的种子辅种还没成（校验中）：这时的进度是校验的进度，不算下完。
func reseedPending(ctx context.Context, t *models.MediaSubscriptionTorrent) bool {
	return t.Reseeded && t.RepushedAt == nil &&
		ptinternal.PushReseedStateOf(ctx, ptinternal.PushReseedKey{Site: t.SiteName, Hash: t.InfoHash, TorrentID: t.TorrentID}).Result != "done"
}

// watchDownloaded 看一个下载中的订阅种子在下载器里（dt）下完了没有：下完了的记下时间、让整理入库整理（见 organizeDownloaded），
// 说明写现在在等什么；又没下完了的清掉下完的时间。校验中、出错的这一拍不看，推送前辅种还没成的不看；记下下完以后出错了的
// 说明里写明（下完了的不按 7 天判失败，不写的话一直停在「已下完 · 等整理入库」、看不出原因）。
func (s *Service) watchDownloaded(ctx context.Context, t *models.MediaSubscriptionTorrent, dt downloader.Torrent, now time.Time) {
	if !settled(dt) {
		if dt.State == downloader.TorrentError && t.DownloadedAt != nil && t.Message != noteDownloadedError {
			s.noteDownloaded(ctx, t, noteDownloadedError)
		}
		return
	}
	if dt.Progress < 1 {
		if t.DownloadedAt != nil {
			s.markDownloaded(ctx, t, nil)
		}
		return
	}
	if reseedPending(ctx, t) {
		return
	}
	if t.DownloadedAt == nil {
		s.markDownloaded(ctx, t, &now)
	}
	note := s.organizeDownloaded(ctx, t, now)
	if note == "" && t.Message == noteDownloadedError {
		note = noteDownloadedWait // 出错的处理好了：一小时里已经交过一次整理的，到时再交
	}
	if note != "" && note != t.Message {
		s.noteDownloaded(ctx, t, note)
	}
}

// organizeDownloaded 让整理入库整理一个在下载器里下完了、还没有整理记录的订阅种子：推送（或再推）以后过了 vanishGrace，
// 离订阅上次让它整理也过了 reorgEvery。按订阅的条目与媒体库整理（和「重新整理」一样，Auto：已经整理好的文件不换条目），
// 整理出新的记录以后，刷新（或整理完成的回调）把这个种子标成已入库。已经有整理记录的不再整理（失败的由整理入库按自己的
// 规则重试，用户也能点「整理入库」）。返回这时种子的说明，为空时不改说明。
func (s *Service) organizeDownloaded(ctx context.Context, t *models.MediaSubscriptionTorrent, now time.Time) string {
	hist, err := s.historyFor(ctx, t)
	if err != nil {
		return ""
	}
	if len(hist) > 0 {
		return s.historyNote(hist)
	}
	if s.cfg.Organizer == nil {
		return noteDownloadedNoOrgan
	}
	if t.Adopted && strings.HasPrefix(t.SiteName, models.MediaAdoptedSitePrefix) {
		return noteDownloadedAdopted
	}
	since := t.CreatedAt
	if t.RepushedAt != nil {
		since = *t.RepushedAt
	}
	if now.Sub(since) < vanishGrace {
		// 刚推送的：整理入库自己（下载完成的事件）多半马上就整理，先等一会儿
		return noteDownloadedWait
	}
	s.goneMu.Lock()
	last, tried := s.reorg[t.ID]
	if tried && now.Sub(last) < reorgEvery {
		s.goneMu.Unlock()
		return ""
	}
	s.reorg[t.ID] = now
	s.goneMu.Unlock()
	sub, err := s.subRow(ctx, t.SubscriptionID)
	if err != nil {
		return ""
	}
	res, err := s.cfg.Organizer.Organize(ctx, organize.Request{
		DownloaderID: t.DownloaderID, Hash: t.InfoHash, MediaType: sub.MediaType, TMDBID: sub.TMDBID, LibraryID: sub.LibraryID, Auto: true,
	})
	if err != nil {
		s.cfg.Logger.Warnf("[订阅] 「%s」下完以后没有整理记录，让整理入库整理没有成功: %v", t.Title, err)
		return noteDownloadedFailed + err.Error()
	}
	s.cfg.Logger.Infof("[订阅] 「%s」下完以后没有整理记录，让整理入库整理了一次：%s", t.Title, organizeText(res))
	if res.Queued {
		return noteDownloadedQueued
	}
	// 写了整理记录的按记录写说明（整理好了的由刷新或整理完成的回调标成已入库）
	if hist, err = s.historyFor(ctx, t); err != nil {
		return ""
	}
	if len(hist) > 0 {
		return s.historyNote(hist)
	}
	if done, note := s.sharedDone(ctx, t, &sub, res); done {
		return ""
	} else if note != "" {
		return note
	}
	return noteDownloadedFailed + organizeReason(res)
}

// sharedDone 在整理入库说这个种子的视频文件都已经整理好、可这个种子自己没有整理记录时（和已经整理好的种子共用文件，
// 记录按文件记、记在那个种子名下），这些记录都是订阅的这个条目（剧集还要是这一季）就把种子标成已入库（条件更新）。
// 返回标成了没有；note 不为空时是不标的原因（要写进说明）。记录是别的条目的（文件当初整理进了别的剧）不标：说明里写明，
// 见 organizeReason。洗版的订阅不标（note 是 noteSharedUpgrade）：标成已入库以后刷新不再看这个种子，洗版替换旧版本、
// 改版本锁都不会做，旧版本留在库里；拿别的种子的记录去替换又会把这份文件当成旧版本退掉。
func (s *Service) sharedDone(ctx context.Context, t *models.MediaSubscriptionTorrent, sub *models.MediaSubscription, res *organize.Result) (done bool, note string) {
	if res == nil || res.Queued || res.Plan == nil || len(res.Plan.Items) == 0 || res.Created+res.Changed+res.Failed+res.Skipped > 0 {
		return false, ""
	}
	ids := make([]uint, 0, len(res.Plan.Items))
	for _, it := range res.Plan.Items {
		// 只认库里已经是这个文件、条目也没变的（换条目的、原盘不算）
		if it.Status != organize.ItemDone || it.HistoryID == 0 || it.PriorTMDBID != 0 || it.Disc != nil {
			return false, ""
		}
		ids = append(ids, it.HistoryID)
	}
	if hist, err := s.historyFor(ctx, t); err != nil || len(hist) > 0 {
		return false, ""
	}
	q := s.cfg.DB.WithContext(ctx).Model(&models.MediaTransferHistory{}).
		Where("id IN ? AND status = ? AND media_type = ? AND tmdb_id = ?", ids, models.MediaTransferDone, sub.MediaType, sub.TMDBID)
	if sub.MediaType == models.MediaKindTV {
		q = q.Where("season = ?", sub.Season)
	}
	var n int64
	if err := q.Count(&n).Error; err != nil || n != int64(len(ids)) {
		return false, ""
	}
	if sub.Upgrade {
		return false, noteSharedUpgrade
	}
	if !s.claimTorrent(ctx, t.ID, models.MediaSubTorrentDownloading, models.MediaSubTorrentDone, noteSharedDone) {
		return false, ""
	}
	s.cfg.Logger.Infof("[订阅] 「%s」的文件和别的种子共用，已经整理进这个订阅的条目：标成已入库", t.Title)
	return true, ""
}

// historyNote 是有了整理记录、还没标成已入库的下完了的种子的说明：整理好了的不改（刷新马上标成已入库），
// 有文件整理好、其余在重试的写明，都没整理成的写整理没有成功、会不会自动重试。原因在每个文件的记录里（详情里列在种子的
// 说明下面），不再写进种子的说明：以前写第一个文件的原因，详情里同一段话出现两次。
func (s *Service) historyNote(hist []models.MediaTransferHistory) string {
	done, retrying, other := false, false, false
	for i := range hist {
		h := &hist[i]
		if h.Status == models.MediaTransferDone {
			done = true
			continue
		}
		other = true
		if h.Status == models.MediaTransferFailed && (h.NextRetryAt != nil || (s.cfg.Organizer != nil && s.cfg.Organizer.Retrying(h.ID))) {
			retrying = true
		}
	}
	switch {
	case done && retrying:
		return noteDownloadedPartly
	case done || !other:
		return ""
	case retrying:
		return noteDownloadedFilesRetry
	}
	return noteDownloadedFiles
}

// organizeReason 是一次整理没有整理出文件的原因。
func organizeReason(r *organize.Result) string {
	switch {
	case r.Plan != nil && r.Plan.Problem != "":
		return r.Plan.Problem
	case len(r.Messages) > 0:
		return r.Messages[0]
	case r.Failed > 0:
		return fmt.Sprintf("%d 个文件整理失败", r.Failed)
	case r.Skipped > 0:
		return fmt.Sprintf("%d 个文件跳过了", r.Skipped)
	case r.Done > 0:
		// 库里已经有这些文件、可这个种子没有记录（见 sharedDone）：多半是和别的种子共用文件，那个种子整理进了别的条目
		return "这些文件已经整理进别的条目（整理记录不在这个种子名下），在「整理历史」里查看"
	}
	return "没有整理出文件"
}

// markDownloaded 记下（at 为空时清掉）种子下完的时间。只改还在下载中的（条件更新），不改更新时间：7 天从推送算起。
func (s *Service) markDownloaded(ctx context.Context, t *models.MediaSubscriptionTorrent, at *time.Time) {
	var v any
	if at != nil {
		v = *at
	}
	if err := s.cfg.DB.WithContext(ctx).Model(&models.MediaSubscriptionTorrent{}).
		Where("id = ? AND status = ?", t.ID, models.MediaSubTorrentDownloading).UpdateColumn("downloaded_at", v).Error; err != nil {
		s.cfg.Logger.Warnf("[订阅] 记下「%s」下完了没有失败: %v", t.Title, err)
		return
	}
	t.DownloadedAt = at
}

// noteDownloaded 把下完了的种子现在在等什么写进说明。只改还在下载中的，不改更新时间。
func (s *Service) noteDownloaded(ctx context.Context, t *models.MediaSubscriptionTorrent, note string) {
	note = truncate(note, 1024)
	if err := s.cfg.DB.WithContext(ctx).Model(&models.MediaSubscriptionTorrent{}).
		Where("id = ? AND status = ?", t.ID, models.MediaSubTorrentDownloading).UpdateColumn("message", note).Error; err != nil {
		s.cfg.Logger.Warnf("[订阅] 写「%s」的说明失败: %v", t.Title, err)
		return
	}
	t.Message = note
}

// finishedState 报告下载器里这个种子现在下完了没有（7 天的规则用）：known 为假时这一拍看不出来（下载器列不出来、校验中、
// 出错、推送前辅种还没成，或者没记下下载器与 info hash），调用方先不判失败。missing 为真是列表读得出来、里面没有这个种子
// （包括列表是空的）：下载器刚重启时会暂时这样，调用方要连着 vanishGrace 都看不到才判失败（同 dropVanished）。
func (s *Service) finishedState(ctx context.Context, t *models.MediaSubscriptionTorrent) (finished, known, missing bool) {
	if s.cfg.Downloaders == nil || t.InfoHash == "" || t.DownloaderID == 0 {
		return false, false, false
	}
	list, err := s.downloaderTorrents(ctx, t.DownloaderID)
	if err != nil {
		return false, false, false
	}
	for _, dt := range list {
		if !strings.EqualFold(dt.InfoHash, t.InfoHash) {
			continue
		}
		if !settled(dt) || reseedPending(ctx, t) {
			return false, false, false
		}
		return dt.Progress >= 1, true, false
	}
	// 推送前辅种（#933）往这台下载器加它的辅种任务还在排队、校验，下载器里还没有这个种子：看不出来（同 dropVanished）
	if st := ptinternal.PushReseedStateOf(ctx, ptinternal.PushReseedKey{Site: t.SiteName, Hash: t.InfoHash}); st.Result == "active" && st.DownloaderID == t.DownloaderID {
		return false, false, false
	}
	return false, false, true
}

// displayTorrentIDs 一次读出进度、日历要区分的订阅种子编号：已下完的与还不能确认集数的包。
func (s *Service) displayTorrentIDs(ctx context.Context, subIDs []uint) (downloaded, unconfirmed map[uint]bool, err error) {
	var rows []models.MediaSubscriptionTorrent
	if err := s.cfg.DB.WithContext(ctx).Select("id", "downloaded_at", "complete", "covered_episodes", "title", "subtitle").
		Where("subscription_id IN ? AND status = ? AND (downloaded_at IS NOT NULL OR complete = ?)", subIDs, models.MediaSubTorrentDownloading, true).
		Find(&rows).Error; err != nil {
		return nil, nil, fmt.Errorf("读取订阅的种子失败: %w", err)
	}
	downloaded, unconfirmed = map[uint]bool{}, map[uint]bool{}
	for _, t := range rows {
		if t.DownloadedAt != nil {
			downloaded[t.ID] = true
		}
		if unconfirmedPack(t) {
			unconfirmed[t.ID] = true
		}
	}
	return downloaded, unconfirmed, nil
}
