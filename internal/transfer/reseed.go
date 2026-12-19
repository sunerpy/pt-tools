package transfer

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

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
// 加入下载器时暂停、保存路径用原种子的路径，校验到 100% 才开始做种，不到就移除（SkipCheck 为真时让 qBittorrent 跳过校验，见 check）；
// 不移除任何原有的种子。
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
	db := s.cfg.DB.WithContext(context.WithoutCancel(ctx))
	switch cur, err := liveElsewhere(db, j, target); {
	case err != nil:
		return err
	case cur != nil:
		s.cfg.Logger.Infof("[辅种] 任务 %d：%s 站内编号 %s 的种子记录还在下载器 %s 用着（没下完），没有改到 %s；这个辅种不写种子记录",
			j.ID, j.SiteName, j.TorrentID, cur.DownloaderName, target.Name)
		return nil
	}
	now := s.cfg.Now()
	pushed := true
	hash := j.InfoHash
	dlID := target.ID
	if j.Origin == models.JobOriginPush {
		// 推送前辅种（#933）：改入口建的那条记录（RSS 的条目、等免费的种子），标题、来源、分类、标签、H&R、体积照入口写的；
		// 记录被删掉了时照 IYUU 辅种新建一条。和 IYUU 辅种一样没有完成时间（以前推过、下完过的旧时间清掉）、不发下载完成的
		// 事件，整理入库的补查不排它：
		// 整理记录按文件记，和原种子共用文件的辅种整理完也没有自己的记录，补查与扫描按种子认，会反复重排它或者原种子
		// （#933 评审，见 docs 的 reseed.md）
		res := db.Model(&models.TorrentInfo{}).
			Where("site_name = ? AND torrent_id = ?", j.SiteName, j.TorrentID).
			Updates(map[string]any{
				"torrent_hash": hash, "is_downloaded": true, "is_pushed": true, "push_time": now, "last_check_time": now,
				"downloader_id": dlID, "downloader_name": target.Name, "downloader_task_id": hash,
				"is_completed": true, "completed_at": nil, "progress": 100, "push_pending_at": nil, "last_error": "",
				"pushed_filter_rule_id": gorm.Expr("filter_rule_id"),
				// 记录说的是这个刚开始做种的辅种：以前那份的系统暂停（免费结束时暂停、删掉）清掉，见下面新建那条
				"is_paused_by_system": false, "paused_at": nil, "pause_reason": "",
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
	// completed_at 也覆盖（新建的这条没有）：同一个种子以前推过、下完过时留着旧的完成时间，整理入库的补查会按它反复排这个辅种。
	// 系统暂停的三列也覆盖成没暂停：以前那份在免费结束时被暂停、删掉的，记录留着标记的话暂停任务页会列出这个辅种，
	// 在那里连数据删就删掉了原种子在用的文件。推送标记也清掉（同推送前辅种那条）：留着的话对账会把这个做种的辅种
	// 当成刚暂停加入的推送，写上「保持暂停」、改回没下完
	cols := []string{
		"torrent_hash", "title", "is_downloaded", "is_pushed", "push_time", "last_check_time", "download_source",
		"downloader_id", "downloader_name", "downloader_task_id", "torrent_size", "is_completed", "progress", "completed_at",
		"is_paused_by_system", "paused_at", "pause_reason", "push_pending_at",
	}
	if err := db.Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "site_name"}, {Name: "torrent_id"}},
		DoUpdates: clause.AssignmentColumns(cols),
	}).Create(&row).Error; err != nil {
		return fmt.Errorf("写种子记录失败: %w", err)
	}
	return nil
}

// liveElsewhere 是同一个站内编号推到别的下载器、那边还没下完的种子记录（已推送、没完成、有任务编号：下载中、暂停着、
// 在等免费结束处理；还有推到了某台下载器、记账等对账补上的推送，同推送的放置闸门）；没有时为 nil。
// 接管它的话那边就没了进度跟踪与免费结束的监控，过了免费期接着下（计费），所以辅种不改它、自己不写记录。会走到这里的：IYUU 辅种查重时读不到那台下载器（或者它停用了）、在「记录」里重试、建任务以后才推到别处的。
// 免费结束时被系统暂停的不算：进度跟踪与免费结束的监控本来就不看它，用户在下载器里删掉以后它还一直是这个样子；那边真还暂停着时
// （读不到那台下载器才会走到这里）暂停着的不会自己接着下，接管以后只是暂停任务页不再列出那一份。那台下载器已经删掉了的也不算
// （没有谁再跟它的进度；编号和名字都对不上现有的下载器才算删掉：同名重新添加的，监控按名字照样找得到它）。
// 这两种留着只会让辅种一直没有记录。停用的还算，可能再启用。
func liveElsewhere(db *gorm.DB, j *models.TorrentTransferJob, target models.DownloaderSetting) (*models.TorrentInfo, error) {
	var cur models.TorrentInfo
	if err := db.Select("id", "downloader_id", "downloader_name").
		Where("site_name = ? AND torrent_id = ?", j.SiteName, j.TorrentID).
		Where("((is_pushed = ? AND is_completed = ? AND is_paused_by_system = ? AND downloader_task_id != '') OR (push_pending_at IS NOT NULL AND downloader_id IS NOT NULL))",
			true, false, false).
		Limit(1).Find(&cur).Error; err != nil {
		return nil, fmt.Errorf("写种子记录失败: %w", err)
	}
	if cur.ID == 0 || recordOn(cur, target) {
		return nil, nil
	}
	q := db.Model(&models.DownloaderSetting{})
	if cur.DownloaderID != nil {
		q = q.Where("id = ? OR name = ?", *cur.DownloaderID, cur.DownloaderName)
	} else {
		q = q.Where("name = ?", cur.DownloaderName)
	}
	var n int64
	if err := q.Count(&n).Error; err != nil {
		return nil, fmt.Errorf("写种子记录失败: %w", err)
	}
	if n == 0 {
		return nil, nil
	}
	return &cur, nil
}

// recordOn 报告种子记录是不是推到这台下载器的：编号相同，或者名字相同（没有编号的旧记录；下载器删掉以后同名重新添加、
// 编号变了的，免费结束的监控与进度跟踪也按名字找下载器）。
func recordOn(r models.TorrentInfo, target models.DownloaderSetting) bool {
	if r.DownloaderID != nil && *r.DownloaderID == target.ID {
		return true
	}
	return r.DownloaderName == target.Name
}
