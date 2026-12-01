package transfer

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"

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

// pendingReseeds 是这台下载器里进行中的辅种任务要用到数据的原种子（小写 hash → 辅种的名字）：
// 辅种任务排队时新种子还没加进下载器，下载器里看不出它们共用数据。读不了时返回错误（调用方按不转处理）；
// 没有辅种记录表（只在测试库里）时按没有算。
func (s *Service) pendingReseeds(ctx context.Context, dlID uint) (map[string]string, error) {
	if err := ctx.Err(); err != nil {
		return nil, fmt.Errorf("读取进行中的辅种任务失败: %w", err)
	}
	var rows []struct {
		SourceHash string
		Name       string
	}
	err := s.cfg.DB.WithContext(ctx).Table("reseed_records AS r").Select("r.source_hash, r.name").
		Joins("JOIN torrent_transfer_jobs AS j ON j.id = r.job_id").
		Where("j.kind = ? AND j.target_downloader_id = ? AND j.state IN ? AND r.source_hash <> ''",
			models.JobKindReseed, dlID, models.TransferActiveStates).
		Scan(&rows).Error
	switch {
	case err != nil && strings.Contains(err.Error(), "no such table"):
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
	const tail = "：单独转走以后两台下载器用同一份文件，一边删种会删掉另一边的数据，没有转"
	switch {
	case len(shared) > 0:
		return fmt.Sprintf("和这台下载器里的 %d 个种子（「%s」%s）共用数据", len(shared), shared[0].Name, etc(len(shared))) + tail, shareYes
	case hasPending(pending, t.InfoHash):
		return fmt.Sprintf("这台下载器里有进行中的辅种任务（「%s」）要用它的数据", pending[strings.ToLower(t.InfoHash)]) + tail, shareYes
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
// 源里已经没有这个种子时（上一轮移除了、只是没记下，或者被别处移除了、数据还在）按任务记下的保存路径与名字拼一个替身照样看：
// 数据还在源下载器的位置上，辅种照样会把新种子加回那里。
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
		st = &downloader.Torrent{InfoHash: j.InfoHash, Name: j.Name, SavePath: j.SourceSavePath}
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
