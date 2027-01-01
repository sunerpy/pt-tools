package qbit

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/sunerpy/pt-tools/thirdpart/downloader"
)

var _ downloader.PathSpaceClient = (*QbitClient)(nil)

var errPathSpaceUnsupported = fmt.Errorf("%w：按目录检查空间需要 qBittorrent 5.3 或更新版本", downloader.ErrCapabilityUnsupported)

func (q *QbitClient) checkVolumePath(path string) error {
	if !downloader.ValidVolumePath(path) {
		return errors.New("请填写下载器内已经存在的绝对目录")
	}
	q.versionMu.RLock()
	version := q.appVersion
	q.versionMu.RUnlock()
	// 版本探测不到时仍可用实际接口判断。旧版的默认盘保护不受影响。
	if major, minor, _, ok := parseQBitVersion(version); ok && (major < 5 || major == 5 && minor < 3) {
		return errPathSpaceUnsupported
	}
	return nil
}

// volumeGET 保留 403 重新登录与取消语义。请求错误可能带完整 URL 和保存路径，不能回传给调用方。
func (q *QbitClient) volumeGET(ctx context.Context, endpoint string, query url.Values) (io.ReadCloser, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, q.baseURL+"/api/v2/"+endpoint, nil)
	if err != nil {
		return nil, errors.New("qBittorrent 地址无效")
	}
	req.URL.RawQuery = query.Encode()
	resp, err := q.doRequestWithRetry(req)
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, fmt.Errorf("请求 qBittorrent %s 失败，请检查连接及登录状态", endpoint)
	}
	if !q.isSuccessStatus(resp.StatusCode) {
		resp.Body.Close()
		if resp.StatusCode == http.StatusNotFound {
			switch endpoint {
			case "app/getFreeSpaceAtPath":
				return nil, errPathSpaceUnsupported
			case "app/getDirectoryContent":
				return nil, errors.New("请检查目录是否存在、挂载是否正确，确认 qBittorrent 为 5.3 或更新版本")
			}
		}
		return nil, fmt.Errorf("qBittorrent %s 返回 HTTP %d", endpoint, resp.StatusCode)
	}
	return resp.Body, nil
}

// volumeJSON 只接受一份完整 JSON，避免网关拼接的异常响应被误判为成功。
func volumeJSON(body io.Reader, dst any) bool {
	dec := json.NewDecoder(body)
	return dec.Decode(dst) == nil && dec.Decode(new(any)) == io.EOF
}

// GetFreeSpaceAtPath 读 qBittorrent 容器中已存在的目录的可用字节数。
// qB 的空间接口会为不存在的目录返回其父目录所在盘的空间，必须先用目录接口核实路径。
func (q *QbitClient) GetFreeSpaceAtPath(ctx context.Context, path string) (int64, error) {
	if err := q.checkVolumePath(path); err != nil {
		return 0, err
	}
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	dir, err := q.volumeGET(ctx, "app/getDirectoryContent", url.Values{"dirPath": {path}, "mode": {"dirs"}})
	if err != nil {
		return 0, err
	}
	var entries []string
	ok := volumeJSON(dir, &entries)
	dir.Close()
	if ctx.Err() != nil {
		return 0, ctx.Err()
	}
	if !ok || entries == nil {
		return 0, errors.New("无法确认 qBittorrent 保存目录，请检查下载器地址、版本和目录权限")
	}
	body, err := q.volumeGET(ctx, "app/getFreeSpaceAtPath", url.Values{"path": {path}})
	if err != nil {
		return 0, err
	}
	defer body.Close()
	// 空间是十进制字节文本。-1 代表无法读取；不接受空响应或被截断的超长文本。
	b, err := io.ReadAll(io.LimitReader(body, 65))
	if ctx.Err() != nil {
		return 0, ctx.Err()
	}
	if err != nil || len(b) > 64 {
		return 0, errors.New("读取 qBittorrent 目录可用空间失败")
	}
	free, err := strconv.ParseUint(string(bytes.TrimSpace(b)), 10, 63)
	if err != nil {
		return 0, errors.New("qBittorrent 未返回有效的目录可用空间")
	}
	return int64(free), nil
}

// PathPendingSnapshot 一次读全量列表，保留同一快照内所有 hash，避免分卷扣减与释放预留所用的列表不一致。
// 默认盘统计容忍单条异常；显式分卷时若无法判定待占用，拒绝本次操作，避免少扣或误算到其他磁盘。
func (q *QbitClient) PathPendingSnapshot(ctx context.Context) (downloader.PendingSnapshot, error) {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	body, err := q.volumeGET(ctx, "torrents/info", nil)
	if err != nil {
		return downloader.PendingSnapshot{}, err
	}
	defer body.Close()
	var list []struct {
		Hash         string  `json:"hash"`
		State        string  `json:"state"`
		SavePath     string  `json:"save_path"`
		DownloadPath *string `json:"download_path"`
		ContentPath  string  `json:"content_path"`
		Remaining    *int64  `json:"amount_left"`
		Size         int64   `json:"size"`
		TotalSize    int64   `json:"total_size"`
	}
	ok := volumeJSON(body, &list)
	if ctx.Err() != nil {
		return downloader.PendingSnapshot{}, ctx.Err()
	}
	if !ok || list == nil {
		return downloader.PendingSnapshot{}, errors.New("读取 qBittorrent 待占用空间失败，种子列表格式异常")
	}
	snap := downloader.PendingSnapshot{Hashes: make(map[string]struct{}, len(list))}
	for _, t := range list {
		hash := strings.ToLower(strings.TrimSpace(t.Hash))
		if hash == "" || q.mapQbitState(t.State) == downloader.TorrentUnknown {
			return downloader.PendingSnapshot{}, errors.New("qBittorrent 种子列表缺少编号或无法识别任务状态")
		}
		snap.Hashes[hash] = struct{}{}
		if _, active := qbitActiveDLStates[t.State]; !active {
			continue
		}
		if t.Remaining == nil || *t.Remaining < 0 || *t.Remaining > math.MaxInt64-snap.Bytes {
			return downloader.PendingSnapshot{}, errors.New("qBittorrent 待下载量无效")
		}
		moving := t.State == "moving"
		if *t.Remaining == 0 && !moving {
			continue
		}
		// size 是选中文件总大小；total_size 是全种体积，前者缺失时可用后者保守估算。
		size := t.Size
		if size == 0 {
			size = t.TotalSize
		}
		if size <= 0 || size < *t.Remaining || t.DownloadPath == nil || strings.TrimSpace(t.SavePath) == "" {
			return downloader.PendingSnapshot{}, errors.New("qBittorrent 未返回完整的下载路径和体积，无法按卷核算")
		}
		snap.Bytes += *t.Remaining
		snap.Items = append(snap.Items, downloader.PendingItem{
			SavePath: t.SavePath, DownloadPath: *t.DownloadPath, ContentPath: t.ContentPath,
			Remaining: *t.Remaining, Size: size, Moving: moving,
		})
	}
	return snap, nil
}
