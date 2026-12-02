package reseed

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"gorm.io/gorm"

	ptinternal "github.com/sunerpy/pt-tools/internal"
	"github.com/sunerpy/pt-tools/models"
	"github.com/sunerpy/pt-tools/thirdpart/downloader"
)

// errSourceGone 是建辅种任务以前，在删除锁里确认原种子时它已经不在下载器里了（刚被删掉）。
var errSourceGone = errors.New("原种子已经不在下载器里了")

// enqueueHeld 在删除锁（internal.RemovalMutex）里确认原种子还在下载器 dl 里，再建辅种任务（见 transfer 的 EnqueueReseed）。
// 自动删种在这把锁里重读进行中的辅种任务、复查以后才删，建任务也拿这把锁，两边一个接一个：不会删掉刚建的任务要用的原种子，
// 也不会给刚删掉的原种子建任务（任务会校验不过、撤回，推送前辅种的入口接着整份下载）。确认不了时返回错误，这次不建。
func (s *Service) enqueueHeld(ctx context.Context, dl downloader.Downloader, srcHash string, job *models.TorrentTransferJob,
	link func(tx *gorm.DB) error,
) error {
	mu := ptinternal.RemovalMutex()
	mu.Lock()
	defer mu.Unlock()
	ok, err := dl.CheckTorrentExists(strings.ToLower(strings.TrimSpace(srcHash)))
	switch {
	case err != nil:
		return fmt.Errorf("确认原种子还在下载器里失败: %w", err)
	case !ok:
		return errSourceGone
	}
	return s.cfg.Transfer.EnqueueReseed(ctx, job, link)
}
