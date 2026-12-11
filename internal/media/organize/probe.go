package organize

import (
	"context"
	"errors"
	"os"
	"time"

	"github.com/sunerpy/pt-tools/internal/media/probe"
	"github.com/sunerpy/pt-tools/models"
)

// Prober 实测一个视频文件的画面（probe.Runner 调本机的 mediainfo；测试里换成假的）。
type Prober interface {
	Available() bool
	Probe(ctx context.Context, file string) (probe.Result, error)
}

// 后台实测（见 probePending）：每 probeEvery 一轮，一轮最多 probeBatch 个文件、最多 probeBudget；没测成的 probeRetry 以后再试。
const (
	probeEvery  = 2 * time.Minute
	probeBatch  = 20
	probeBudget = 90 * time.Second
	probeRetry  = 24 * time.Hour
)

// probePending 实测还没测过的整理成的记录（新的先）：读库里的文件，库里没有时读源文件，都没有、读不了的写明原因，
// 过 probeRetry 再试。以前整理的记录也会一轮一轮测完。没装 mediainfo 时什么都不做。
func (s *Service) probePending(ctx context.Context) {
	p := s.cfg.Prober
	if p == nil || !p.Available() {
		return
	}
	now := s.cfg.Now()
	var rows []models.MediaTransferHistory
	if err := s.cfg.DB.WithContext(ctx).Select("id", "source_path", "target_path").
		Where("status = ? AND (probed_at IS NULL OR (probe_note <> '' AND julianday(probed_at) < julianday(?)))",
			models.MediaTransferDone, now.Add(-probeRetry)).
		Order("id DESC").Limit(probeBatch).Find(&rows).Error; err != nil {
		s.cfg.Logger.Warnf("[整理入库] 读取要实测的记录失败: %v", err)
		return
	}
	start := time.Now()
	probed := 0
	for _, row := range rows {
		if ctx.Err() != nil || time.Since(start) > probeBudget {
			break
		}
		cols := map[string]any{"probed_at": s.cfg.Now()}
		file := existingFile(row.TargetPath, row.SourcePath)
		if file == "" {
			cols["probe_note"] = "库里和下载目录里都没有这个文件"
		} else if res, err := p.Probe(ctx, file); err != nil {
			if errors.Is(err, probe.ErrUnavailable) || ctx.Err() != nil {
				return
			}
			cols["probe_note"] = truncate(err.Error(), 256)
		} else {
			probed++
			cols["probe_width"], cols["probe_height"], cols["probe_codec"] = res.Width, res.Height, truncate(res.Codec, 16)
			cols["probe_bit_depth"], cols["probe_hdr"], cols["probe_dv_profile"] = res.BitDepth, truncate(res.HDRText(), 64), truncate(res.DVProfile, 8)
			cols["probe_summary"], cols["probe_note"] = truncate(res.Summary(), 128), ""
		}
		if err := s.cfg.DB.WithContext(ctx).Model(&models.MediaTransferHistory{}).Where("id = ?", row.ID).Updates(cols).Error; err != nil {
			s.cfg.Logger.Warnf("[整理入库] 写实测结果失败 (%s): %v", row.TargetPath, err)
		}
	}
	if probed > 0 {
		s.cfg.Logger.Debugf("[整理入库] 实测了 %d 个文件的画面", probed)
	}
}

// existingFile 是 paths 里第一个还在的文件，都不在时为空串。
func existingFile(paths ...string) string {
	for _, p := range paths {
		if p == "" {
			continue
		}
		if fi, err := os.Stat(p); err == nil && fi.Mode().IsRegular() {
			return p
		}
	}
	return ""
}
