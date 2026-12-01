package transfer

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"github.com/sunerpy/pt-tools/internal/events"
	"github.com/sunerpy/pt-tools/models"
)

// ErrJobActive 表示这个 info hash 已经有进行中的任务。
var ErrJobActive = errors.New("这个种子已经有进行中的任务")

// ErrSourceTransferring 表示辅种要用的原种子正在转移（转移任务的源或目标是这台下载器）：转移途中拿它辅种，
// 新种子会和转走或撤回的那份跨下载器共用数据（#933）。
var ErrSourceTransferring = errors.New("原种子正在转移")

// CheckSourceNotTransferring 在建辅种任务的事务里（EnqueueReseed 的 link）确认原种子不在进行中的转移任务里，是就返回
// ErrSourceTransferring。建转移任务时也在同一个事务里查排队的辅种任务（create），两边的事务一个接一个提交，
// 不会一边查完、另一边才建。源或目标下载器已经删掉了的转移任务收不了尾，不算。
func CheckSourceNotTransferring(tx *gorm.DB, dlID uint, sourceHash string) error {
	var n int64
	if err := tx.Model(&models.TorrentTransferJob{}).
		Where("kind = ? AND state IN ? AND LOWER(info_hash) = ?", models.JobKindTransfer, models.TransferActiveStates,
			strings.ToLower(strings.TrimSpace(sourceHash))).
		Where("(source_downloader_id = ? OR target_downloader_id = ?)", dlID, dlID).
		Where("EXISTS (SELECT 1 FROM downloader_settings d WHERE d.id = torrent_transfer_jobs.source_downloader_id)").
		Where("EXISTS (SELECT 1 FROM downloader_settings d WHERE d.id = torrent_transfer_jobs.target_downloader_id)").
		Count(&n).Error; err != nil {
		return fmt.Errorf("检查进行中的转移任务失败: %w", err)
	}
	if n > 0 {
		return ErrSourceTransferring
	}
	return nil
}

// EnqueueReseed 建一个辅种任务：种子文件已经下好并核对过（TorrentData），直接从「等待加入」开始，
// 加入下载器时暂停、保存路径用原种子的路径，校验到 100% 才开始做种，不到就移除；不移除任何原有的种子。
// link 不为 nil 时在建任务的同一个事务里执行（任务已经有 ID、还没提交）：辅种在这里写尝试与记录，
// 出错时任务一起回滚，不会出现「任务建成了、记录没写上」。已有进行中的任务时不执行。
func (s *Service) EnqueueReseed(ctx context.Context, j *models.TorrentTransferJob, link func(tx *gorm.DB) error) error {
	j.InfoHash = strings.ToLower(strings.TrimSpace(j.InfoHash))
	switch {
	case j.InfoHash == "" || len(j.TorrentData) == 0:
		return fmt.Errorf("%w：辅种任务缺少 info hash 或种子文件", ErrInvalid)
	case j.TargetDownloaderID == 0:
		return fmt.Errorf("%w：辅种任务缺少下载器", ErrInvalid)
	}
	j.Kind = models.JobKindReseed
	j.SourceDownloaderID = j.TargetDownloaderID
	j.State = models.TransferExported
	if j.CreatedAt.IsZero() {
		j.CreatedAt = s.cfg.Now() // 加不进下载器时按它算等了多久（reseedStuck），和服务用同一个时钟
	}
	return s.cfg.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var n int64
		if err := tx.Model(&models.TorrentTransferJob{}).
			Where("info_hash = ? AND state IN ?", j.InfoHash, models.TransferActiveStates).Count(&n).Error; err != nil {
			return fmt.Errorf("检查进行中的任务失败: %w", err)
		}
		if n > 0 {
			return ErrJobActive
		}
		if err := tx.Create(j).Error; err != nil {
			return fmt.Errorf("保存辅种任务失败: %w", err)
		}
		if link != nil {
			if err := link(tx); err != nil {
				return fmt.Errorf("记录辅种任务失败: %w", err)
			}
		}
		return nil
	})
}

// recordReseed 为辅种成功的新种子写一条种子记录（站点 + 站内 ID），站点做种容量、免费到期与清理都按它认种子；
// 站点做种容量另按辅种记录认出原种子，原种子还在下载器里时这个新种子不重复计入（见 internal.siteSeedingUsage）。
// 写不进去时返回错误：任务留在 verified，下一轮再写，免得新种子没有记录、清理与容量都认不出它。
func (s *Service) recordReseed(ctx context.Context, j *models.TorrentTransferJob, target models.DownloaderSetting) error {
	if j.SiteName == "" || j.TorrentID == "" {
		return nil
	}
	now := s.cfg.Now()
	pushed := true
	hash := j.InfoHash
	dlID := target.ID
	if j.Origin == models.JobOriginPush {
		// 推送前辅种（#933）：改入口建的那条记录（RSS 的条目、等免费的种子），标题、来源、分类、标签、H&R、体积照入口写的；
		// 记录被删掉了时照 IYUU 辅种新建一条。辅种成了算这次下载完成：记下完成时间，任务做完时再发一次下载完成的事件
		// （见 publishReseedDone），整理入库照下载完成的种子整理，事件丢了有补查兜底。和已经整理过的原种子共用文件的辅种整理完
		// 也没有自己的整理记录，补查整理它一次以后退避（见 organize 的 idleRetry），不会每一轮都排
		res := s.cfg.DB.WithContext(context.WithoutCancel(ctx)).Model(&models.TorrentInfo{}).
			Where("site_name = ? AND torrent_id = ?", j.SiteName, j.TorrentID).
			Updates(map[string]any{
				"torrent_hash": hash, "is_downloaded": true, "is_pushed": true, "push_time": now, "last_check_time": now,
				"downloader_id": dlID, "downloader_name": target.Name, "downloader_task_id": hash,
				"is_completed": true, "completed_at": now, "progress": 100, "push_pending_at": nil, "last_error": "",
				"pushed_filter_rule_id": gorm.Expr("filter_rule_id"),
			})
		if res.Error != nil {
			return fmt.Errorf("写种子记录失败: %w", res.Error)
		}
		if res.RowsAffected > 0 {
			return nil
		}
	}
	row := models.TorrentInfo{
		SiteName: j.SiteName, TorrentID: j.TorrentID, TorrentHash: &hash, Title: j.Name, Category: j.Category, Tag: j.Tags,
		IsDownloaded: true, IsPushed: &pushed, PushTime: &now, LastCheckTime: &now, DownloadSource: ReseedSource,
		DownloaderID: &dlID, DownloaderName: target.Name, DownloaderTaskID: hash, TorrentSize: j.TotalSize,
		IsCompleted: true, Progress: 100,
	}
	cols := []string{
		"torrent_hash", "title", "is_downloaded", "is_pushed", "push_time", "last_check_time", "download_source",
		"downloader_id", "downloader_name", "downloader_task_id", "torrent_size", "is_completed", "progress",
	}
	if err := s.cfg.DB.WithContext(context.WithoutCancel(ctx)).Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "site_name"}, {Name: "torrent_id"}},
		DoUpdates: clause.AssignmentColumns(cols),
	}).Create(&row).Error; err != nil {
		return fmt.Errorf("写种子记录失败: %w", err)
	}
	return nil
}

// publishReseedDone 在推送前辅种的任务做完以后发一次下载完成的事件：入口本来要下载这个种子，下完时整理入库会按事件整理，
// 改为辅种以后照样马上整理（打开了自动整理、种子在范围里时；原种子已经整理过时文件都在库里，什么也不改）。IYUU 辅种不发。
func (s *Service) publishReseedDone(j *models.TorrentTransferJob, target models.DownloaderSetting) {
	if j.Origin != models.JobOriginPush {
		return
	}
	payload := events.TorrentCompletedPayload{
		TorrentID: j.TorrentID, SiteName: j.SiteName, Title: j.Name,
		DownloaderID: target.ID, DownloaderName: target.Name, TaskID: j.InfoHash, InfoHash: strings.ToLower(j.InfoHash),
	}
	if err := events.PublishWithPayload(events.EvtTorrentCompleted, payload); err != nil {
		s.cfg.Logger.Warnf("[辅种] 任务 %d 发布下载完成事件失败: %v", j.ID, err)
	}
}
