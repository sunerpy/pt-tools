package transfer

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"

	"gorm.io/gorm"

	"github.com/sunerpy/pt-tools/models"
	"github.com/sunerpy/pt-tools/thirdpart/downloader"
)

// 共用数据（#933）：和别的种子共用数据的种子单独转走以后，两台下载器用同一份文件，而删种时共用数据的保护只看一台下载器：
// 一边删种连数据删，另一边的种子就坏了。预览、定时规则不转这样的种子，收尾（从源移除）以前再看一次。

// fileLists 记下读过的种子文件列表（平铺的 qBittorrent 种子要读同目录每个种子的列表）：定时规则一轮里的筛选与建任务共用，
// 同一个种子只读一次。ctx 结束以后不再读，按读不到算。
type fileLists struct {
	mu   sync.Mutex
	got  map[string][]downloader.TorrentFile
	errs map[string]error
}

func newFileLists() *fileLists {
	return &fileLists{got: map[string][]downloader.TorrentFile{}, errs: map[string]error{}}
}

var errNoFiles = errors.New("文件列表是空的")

// reader 是给 downloader.NewDataSharing 的读文件列表函数。
func (f *fileLists) reader(ctx context.Context, dl downloader.Downloader) func(downloader.Torrent) ([]downloader.TorrentFile, error) {
	return func(t downloader.Torrent) ([]downloader.TorrentFile, error) {
		k := downloader.TorrentKey(t)
		f.mu.Lock()
		list, ok := f.got[k]
		err := f.errs[k]
		f.mu.Unlock()
		switch {
		case ok:
			return list, nil
		case err != nil:
			return nil, err
		}
		if cerr := ctx.Err(); cerr != nil {
			return nil, cerr
		}
		list, err = dl.GetTorrentFiles(t.ID)
		if err == nil && len(list) == 0 {
			err = errNoFiles
		}
		f.mu.Lock()
		if err != nil {
			f.errs[k] = err
		} else {
			f.got[k] = list
		}
		f.mu.Unlock()
		return list, err
	}
}

// activeReseedsOn 查这台下载器上进行中的辅种任务（r 是辅种记录，j 是任务）。先按任务状态筛：进行中的任务很少，
// kind、target_downloader_id 前面的 + 让 SQLite 不用这两列的索引。项目不跑 ANALYZE，没有统计信息时它会选
// target_downloader_id 的索引，把这台下载器历来的辅种任务逐条过一遍；结束了的辅种任务只在手动清除时删，
// 几万条时一次要十几毫秒（#974 第六轮评审）。
func activeReseedsOn(db *gorm.DB, dlID uint) *gorm.DB {
	return db.Table("reseed_records AS r").
		Joins("JOIN torrent_transfer_jobs AS j ON j.id = r.job_id").
		Where("j.state IN ? AND +j.kind = ? AND +j.target_downloader_id = ?", models.TransferActiveStates, models.JobKindReseed, dlID)
}

// noReseedTable 报告 err 是没有辅种记录表（只在测试库里）。
func noReseedTable(err error) bool {
	return err != nil && strings.Contains(err.Error(), "no such table")
}

// pendingReseeds 是这台下载器里进行中的辅种任务要用到数据的原种子（小写 hash → 辅种的名字）：
// 辅种任务排队时新种子还没加进下载器，下载器里看不出它们共用数据。读不了时返回错误（调用方按不转处理）；
// 没有辅种记录表（只在测试库里）时按没有算。
func (s *Service) pendingReseeds(ctx context.Context, dlID uint) (map[string]string, error) {
	if err := ctx.Err(); err != nil {
		return nil, fmt.Errorf("读取进行中的辅种任务失败: %w", err)
	}
	return pendingReseedsIn(s.cfg.DB.WithContext(ctx), dlID)
}

// PendingReseedSources 是 pendingReseedsIn 给别的包用的版本：自动删种在辅种任务结束以前不删这些原种子
// （删了任务就没有数据，校验不过会撤回，推送前辅种的入口接着整份下载）。
func PendingReseedSources(db *gorm.DB, dlID uint) (map[string]string, error) {
	return pendingReseedsIn(db, dlID)
}

// pendingReseedsIn 是 pendingReseeds 可以在事务里用的版本（db 可以是事务）。
func pendingReseedsIn(db *gorm.DB, dlID uint) (map[string]string, error) {
	var rows []struct {
		SourceHash string
		Name       string
	}
	err := activeReseedsOn(db, dlID).Select("r.source_hash, r.name").Where("r.source_hash <> ''").Scan(&rows).Error
	switch {
	case noReseedTable(err):
		return nil, nil
	case err != nil:
		return nil, fmt.Errorf("读取进行中的辅种任务失败: %w", err)
	}
	out := make(map[string]string, len(rows))
	for _, r := range rows {
		out[strings.ToLower(r.SourceHash)] = r.Name
	}
	return out, nil
}

// sharedTail 是不能单独转时原因的后半句。
const sharedTail = "：单独转走以后两台下载器用同一份文件，一边删种会删掉另一边的数据，没有转"

// pendingReason 是有进行中的辅种任务要用它的数据时的原因。
func pendingReason(name string) string {
	return fmt.Sprintf("这台下载器里有进行中的辅种任务（「%s」）要用它的数据", name) + sharedTail
}

// 原种子转移走了、撤掉要用它数据的辅种任务时的说明（见 reseedsAtFinish）。
const (
	reseedCanceledMoved  = "原种子已经转移到别的下载器，取消了这次辅种"
	reseedWithdrawnMoved = "原种子已经转移到别的下载器，撤回了这次辅种：已从下载器移除（数据保留）"
)

// reseedsAtFinish 是源里已经没有这个种子时的收尾检查：还有辅种任务要用它的数据时（升级以前留下的；现在建辅种任务、
// 建转移任务时互相在事务里查，不会再有），撤掉这些辅种任务（它们的记录改到转移的目标下载器，可以重试），转移照常收尾。不回滚转移：源里已经没有这个种子，
// 回滚会让两台下载器里都没有它（#974 第六轮评审）；辅种任务在收尾以前一直暂停，撤掉它代价小得多。
// src 是源下载器（也是这些辅种任务的下载器）。读不了任务、下载器时返回错误，下一轮再收尾。
func (s *Service) reseedsAtFinish(ctx context.Context, j *models.TorrentTransferJob, src downloader.Downloader) error {
	var ids []uint
	err := activeReseedsOn(s.cfg.DB.WithContext(ctx), j.SourceDownloaderID).
		Where("LOWER(r.source_hash) = ?", strings.ToLower(j.InfoHash)).Pluck("j.id", &ids).Error
	switch {
	case noReseedTable(err):
		return nil
	case err != nil:
		return fmt.Errorf("读取进行中的辅种任务失败，下一轮再收尾: %w", err)
	}
	for _, id := range ids {
		if wErr := s.withdrawReseed(ctx, id, src, j.TargetDownloaderID); wErr != nil {
			return fmt.Errorf("%w，下一轮再收尾", wErr)
		}
	}
	return nil
}

// withdrawReseed 撤掉一个进行中的辅种任务，按库里现在的状态处理：没加进下载器的（等待加入、已导出）取消；
// 加入中、校验中、校验完的从下载器里移除它加的种子（数据保留），记为已撤回；下载器里还没有它加的种子时取消
// （刚加入、下载器还没列出来时下一轮再看）；同一个种子不是它加的时不动那个种子，任务记为失败。已经结束的不管：
// 读出来以后状态变了（例如用户在页面上取消了它）时再读一次，不当成已经加入。取消、撤回了的，记录改到原种子现在所在的
// 下载器 to（见 retireReseed）；记为失败的不改。
func (s *Service) withdrawReseed(ctx context.Context, id uint, dl downloader.Downloader, to uint) error {
	for range 2 {
		var rj models.TorrentTransferJob
		err := s.cfg.DB.WithContext(ctx).First(&rj, id).Error
		switch {
		case errors.Is(err, gorm.ErrRecordNotFound):
			return nil
		case err != nil:
			return fmt.Errorf("读取辅种任务失败: %w", err)
		}
		switch rj.State {
		case models.TransferPending, models.TransferExported:
			rErr := s.retireReseed(ctx, &rj, models.TransferCanceled, reseedCanceledMoved, to)
			if !errors.Is(rErr, errSuperseded) {
				return rErr
			}
		case models.TransferAdding, models.TransferChecking, models.TransferVerified:
			rErr := s.removeReseed(ctx, &rj, dl, to)
			if !errors.Is(rErr, errSuperseded) {
				return rErr
			}
		default:
			return nil
		}
	}
	return fmt.Errorf("辅种任务（%d）的状态一直在变", id)
}

// removeReseed 是 withdrawReseed 里已经开始加入下载器的那几种。
func (s *Service) removeReseed(ctx context.Context, rj *models.TorrentTransferJob, dl downloader.Downloader, to uint) error {
	t, found, err := findTorrent(dl, rj.InfoHash)
	if err != nil {
		return fmt.Errorf("读取辅种任务的下载器失败: %w", err)
	}
	switch {
	case found && !owned(rj, t):
		return s.fail(ctx, rj, notOurs(rj))
	case found:
		if rErr := dl.RemoveTorrent(t.ID, false); rErr != nil && !errors.Is(rErr, downloader.ErrTorrentNotFound) {
			return fmt.Errorf("从下载器移除辅种的种子失败: %w", rErr)
		}
		return s.retireReseed(ctx, rj, models.TransferRolledBack, reseedWithdrawnMoved, to)
	case rj.State == models.TransferChecking && rj.CheckStartedAt != nil && s.cfg.Now().Sub(*rj.CheckStartedAt) < s.cfg.CheckGrace:
		return errors.New("辅种的种子刚加入，下载器里还没列出来")
	}
	return s.retireReseed(ctx, rj, models.TransferCanceled, reseedCanceledMoved, to)
}

// retireReseed 把撤掉的辅种任务改成 state（取消或撤回），在同一个事务里把它的辅种记录改到原种子现在所在的下载器 to：
// 在「记录」里重试时到那台找原种子，不然重试只会在原来那台找、一直跳过「原种子不在下载器里」（#974 第七轮评审）。
// 改记录失败时任务也不改，下一轮还查得到它；不改记录的更新时间（记录页按最后一次尝试排）。任务已经不是读出来的状态
// （期间被改了）时返回 errSuperseded，什么都不改。
func (s *Service) retireReseed(ctx context.Context, rj *models.TorrentTransferJob, state, msg string, to uint) error {
	from, now := rj.State, s.cfg.Now()
	err := s.cfg.DB.WithContext(context.WithoutCancel(ctx)).Transaction(func(tx *gorm.DB) error {
		res := tx.Model(&models.TorrentTransferJob{}).Where("id = ? AND state = ?", rj.ID, from).
			Updates(map[string]any{"state": state, "message": msg, "finished_at": now, "torrent_data": nil})
		switch {
		case res.Error != nil:
			return fmt.Errorf("保存任务状态失败: %w", res.Error)
		case res.RowsAffected == 0:
			return errSuperseded
		}
		uErr := tx.Model(&models.ReseedRecord{}).Where("job_id = ?", rj.ID).UpdateColumn("downloader_id", to).Error
		if uErr != nil && !noReseedTable(uErr) {
			return fmt.Errorf("改辅种记录的下载器失败: %w", uErr)
		}
		return nil
	})
	if err != nil {
		return err
	}
	rj.State, rj.Message, rj.FinishedAt, rj.TorrentData = state, msg, &now, nil
	if rj.OwnerTag != "" {
		s.dropOwnerTag(ctx, rj)
	}
	return nil
}

// 一个种子能不能单独转的判断结果。
const (
	shareNone = iota
	// shareYes 是确实共用：和下载器里别的种子共用数据，或者有进行中的辅种任务要用它的数据
	shareYes
	// shareUnsure 是读不到文件列表，没法确认（按共用算，不转）
	shareUnsure
)

// sharedReason 是 t 不能单独转的原因与种类，能转时为 shareNone、原因为空。
func sharedReason(ds *downloader.DataSharing, pending map[string]string, t downloader.Torrent) (string, int) {
	shared, unsure := ds.Check(t)
	switch {
	case len(shared) > 0:
		return fmt.Sprintf("和这台下载器里的 %d 个种子（「%s」%s）共用数据", len(shared), shared[0].Name, etc(len(shared))) + sharedTail, shareYes
	case hasPending(pending, t.InfoHash):
		return pendingReason(pending[strings.ToLower(t.InfoHash)]), shareYes
	case len(unsure) > 0:
		return fmt.Sprintf("读不到文件列表，没法确认是不是和同目录的 %d 个种子（「%s」%s）共用数据，这次没有转，稍后再试",
			len(unsure), unsure[0].Name, etc(len(unsure))), shareUnsure
	}
	return "", shareNone
}

// hasPending 报告有进行中的辅种任务要用这个种子的数据（名字为空也算）。
func hasPending(pending map[string]string, hash string) bool {
	_, ok := pending[strings.ToLower(hash)]
	return ok
}

func etc(n int) string {
	if n > 1 {
		return "等"
	}
	return ""
}

// sharedAtFinish 在收尾（从源移除）以前再看一次源下载器：建任务以后才加进来、和它共用数据的种子，或者要用它的数据、
// 还在排队的辅种任务。有的话返回原因（不收尾，回滚）。源下载器读不了、读不到文件列表时返回错误，下一轮再收尾。
// 源里已经没有这个种子时（上一轮移除了、只是没记下，或者被别处移除了）不回滚（回滚会让两台下载器里都没有它），
// 也不看同目录的种子，只撤掉还要用它数据的辅种任务（reseedsAtFinish），照常收尾。pt-tools 自己的辅种不会和转移重叠：建辅种任务时
// 在同一个事务里查进行中的转移任务（CheckSourceNotTransferring），建转移任务时也在同一个事务里查排队的辅种任务
// （create），两边的事务一个接一个提交。
func (s *Service) sharedAtFinish(ctx context.Context, j *models.TorrentTransferJob) (string, error) {
	src, _, err := s.cfg.Downloaders.TransferDownloader(ctx, j.SourceDownloaderID)
	if err != nil {
		return "", fmt.Errorf("源下载器不可用，下一轮再收尾: %w", err)
	}
	all, err := src.GetAllTorrents()
	if err != nil {
		return "", fmt.Errorf("读取源下载器的种子失败，下一轮再收尾: %w", err)
	}
	var st *downloader.Torrent
	for i := range all {
		if strings.EqualFold(all[i].InfoHash, j.InfoHash) {
			st = &all[i]
			break
		}
	}
	if st == nil {
		return "", s.reseedsAtFinish(ctx, j, src)
	}
	pending, err := s.pendingReseeds(ctx, j.SourceDownloaderID)
	if err != nil {
		return "", fmt.Errorf("%w，下一轮再收尾", err)
	}
	why, kind := sharedReason(downloader.NewDataSharing(all, newFileLists().reader(ctx, src)), pending, *st)
	switch kind {
	case shareYes:
		return "收尾前发现" + strings.TrimSuffix(why, "，没有转") + "（建任务以后才有的），不转了", nil
	case shareUnsure:
		return "", errors.New("收尾前" + strings.TrimSuffix(why, "，这次没有转，稍后再试") + "，下一轮再收尾")
	}
	return "", nil
}
