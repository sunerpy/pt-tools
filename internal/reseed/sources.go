package reseed

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"gorm.io/gorm"

	ptinternal "github.com/sunerpy/pt-tools/internal"
	"github.com/sunerpy/pt-tools/models"
)

const (
	skipBrush = "原种子由刷流管理或来自刷流辅种"
	skipPath  = "原种子的保存目录已排除"
)

var errExcluded = errors.New("原种子不参与辅种")

// sourceFilter 只决定能否借用这台下载器里的文件，不改变查重、转移或删种的归属判断。
type sourceFilter struct {
	brush map[string]bool
	paths []models.DownloaderPathMap
}

// 每台下载器读一次，建任务时在写入事务里再查。路径按下载器里的目录分段匹配。
func loadSourceFilter(db *gorm.DB, id uint) (sourceFilter, error) {
	var filter sourceFilter
	var cfg models.ReseedSetting
	if err := db.Select("excluded_paths").Where("id = 1").Find(&cfg).Error; err != nil {
		return filter, fmt.Errorf("读取辅种排除目录失败: %w", err)
	}
	if cfg.ExcludedPaths != "" {
		var dirs []string
		if err := json.Unmarshal([]byte(cfg.ExcludedPaths), &dirs); err != nil {
			return filter, fmt.Errorf("解析辅种排除目录失败: %w", err)
		}
		for _, dir := range dirs {
			filter.paths = append(filter.paths, models.DownloaderPathMap{SourcePrefix: dir})
		}
	}
	active, err := models.NewBrushRepository(db).ActiveHashesOn(id)
	if err != nil {
		return filter, err
	}
	filter.brush = active
	links, err := ptinternal.ReseedRelations(db, id)
	if err != nil || len(links) == 0 {
		return filter, err
	}

	// 刷流删了原种以后，借用它的文件的辅种可能还在，甚至又被其他辅种借用。
	// 只沿成功或仍在进行的辅种关系向下找。单独重新下载的同 hash 种子和交还给用户的种子不受影响。
	var removed []models.BrushTorrent
	if err = db.Table("brush_torrents b").Select("b.info_hash", "b.added_at", "b.removed_at").
		Joins("LEFT JOIN brush_tasks t ON t.id=b.task_id").
		Where("b.state = ? AND (b.downloader_id = ? OR (b.downloader_id=0 AND t.downloader_id=?))", models.BrushTorrentRemoved, id, id).
		Where("LOWER(b.info_hash) IN (?)", db.Model(&models.ReseedRecord{}).Select("LOWER(source_hash)").Where("downloader_id = ?", id)).
		Find(&removed).Error; err != nil {
		return filter, fmt.Errorf("读取刷流原种子失败: %w", err)
	}
	history := make(map[string][]models.BrushTorrent, len(removed))
	for _, bt := range removed {
		h := strings.ToLower(bt.InfoHash)
		history[h] = append(history[h], bt)
	}
	children := make(map[string][]string, len(links))
	for _, r := range links {
		parent, child := strings.ToLower(r.SourceHash), strings.ToLower(r.InfoHash)
		children[parent] = append(children[parent], child)
		// 同一个 hash 删除后可独立重下。用最后一次建辅种任务的时间核对原种当时是否由刷流管理。
		for _, bt := range history[parent] {
			if !r.UpdatedAt.Before(bt.AddedAt) && (bt.RemovedAt == nil || !r.UpdatedAt.After(*bt.RemovedAt)) {
				filter.brush[child] = true
				break
			}
		}
	}
	var queue []string
	for h := range active {
		queue = append(queue, h)
	}
	for i := 0; i < len(queue); i++ {
		for _, child := range children[queue[i]] {
			if !filter.brush[child] {
				filter.brush[child] = true
				queue = append(queue, child)
			}
		}
	}
	return filter, nil
}

func (f sourceFilter) reason(hash, savePath string) string {
	if f.brush[strings.ToLower(strings.TrimSpace(hash))] {
		return skipBrush
	}
	if len(f.paths) > 0 {
		if _, ok := models.MapTransferPath(f.paths, strings.TrimSpace(savePath)); ok {
			return skipPath
		}
	}
	return ""
}
