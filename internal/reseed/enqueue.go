package reseed

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"gorm.io/gorm"

	ptinternal "github.com/sunerpy/pt-tools/internal"
	"github.com/sunerpy/pt-tools/models"
	"github.com/sunerpy/pt-tools/thirdpart/downloader"
)

var (
	// errSourceGone 是建辅种任务以前，在删除锁里确认原种子时它已经不在下载器里了（刚被删掉）。
	errSourceGone = errors.New("原种子已经不在下载器里了")
	// errSourceUnknown 是建辅种任务以前确认不了原种子还在：等删除锁等到了时限，或者问不了下载器。
	errSourceUnknown = errors.New("确认不了原种子还在下载器里")
)

// unknownCause 是 errSourceUnknown 后面的那半句原因（给人看的提示里不再重复「确认不了」）。
func unknownCause(err error) string {
	return strings.TrimPrefix(err.Error(), errSourceUnknown.Error()+": ")
}

// sourceCheckTimeout 是建辅种任务以前问下载器「原种子还在不在」最多等多久：拿着删除锁问，别的删除都在等。测试里改小。
var sourceCheckTimeout = 10 * time.Second

// enqueueHeld 在删除锁（internal.RemovalMutex）里确认原种子还在下载器 dl 里，再建辅种任务（见 transfer 的 EnqueueReseed）。
// 自动删种在这把锁里重读进行中的辅种任务、复查以后才删，建任务也拿这把锁，两边一个接一个：不会删掉刚建的任务要用的原种子，
// 也不会给刚删掉的原种子建任务（任务会校验不过、撤回，推送前辅种的入口接着整份下载）。
// 等锁、问下载器都看 ctx，问下载器最多等 sourceCheckTimeout：等不到、问不了时返回 errSourceUnknown，原种子不在了返回
// errSourceGone，这两种都不建任务。
func (s *Service) enqueueHeld(ctx context.Context, dl downloader.Downloader, srcHash string, job *models.TorrentTransferJob,
	link func(tx *gorm.DB) error,
) error {
	unlock, err := ptinternal.LockRemoval(ctx)
	if err != nil {
		return fmt.Errorf("%w: 等删除锁超时（%w）", errSourceUnknown, err)
	}
	defer unlock()
	dctx, cancel := context.WithTimeout(ctx, sourceCheckTimeout)
	defer cancel()
	hash := strings.ToLower(strings.TrimSpace(srcHash))
	// 配了排除目录时还要核实保存位置。推送前查找可能读了 90 秒前的缓存，不能在移动前的位置建任务。
	cfg, err := s.row(dctx)
	if err != nil {
		return fmt.Errorf("%w: %w", errSourceUnknown, err)
	}
	checkPath := len(decodeStrings(cfg.ExcludedPaths)) > 0
	ok, err := withCtx(dctx, func() (bool, error) {
		if !checkPath {
			return dl.CheckTorrentExists(hash)
		}
		torrents, listErr := dl.GetAllTorrents()
		if listErr != nil {
			return false, listErr
		}
		for _, t := range torrents {
			if strings.EqualFold(t.InfoHash, hash) {
				if t.SavePath == "" || t.SavePath != job.SourceSavePath {
					return false, errors.New("原种子保存目录不明或已变化")
				}
				return true, nil
			}
		}
		return false, nil
	})
	switch {
	case err != nil:
		if checkPath {
			s.ForgetPushList(job.TargetDownloaderID)
		}
		return fmt.Errorf("%w: %w", errSourceUnknown, err)
	case !ok:
		return errSourceGone
	}
	if err := ctx.Err(); err != nil {
		return fmt.Errorf("%w: %w", errSourceUnknown, err)
	}
	return s.cfg.Transfer.EnqueueReseed(ctx, job, func(tx *gorm.DB) error {
		filter, err := loadSourceFilter(tx, job.TargetDownloaderID)
		if err != nil {
			return fmt.Errorf("%w: %w", errSourceUnknown, err)
		}
		if !checkPath && len(filter.paths) > 0 {
			return fmt.Errorf("%w: 排除目录已变化", errSourceUnknown)
		}
		if why := filter.reason(hash, job.SourceSavePath); why != "" {
			return fmt.Errorf("%w：%s", errExcluded, why)
		}
		if link != nil {
			return link(tx)
		}
		return nil
	})
}
