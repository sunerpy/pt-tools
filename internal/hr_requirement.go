package internal

import (
	"fmt"
	"strings"

	"gorm.io/gorm"

	"github.com/sunerpy/pt-tools/global"
	"github.com/sunerpy/pt-tools/models"
	v2 "github.com/sunerpy/pt-tools/site/v2"
)

// ManualPushHR 只传手动推送的 H&R。nil 是没有信息；HasHR 为假只用于服务端核实旧记录。
type ManualPushHR struct {
	HasHR     bool
	SeedTimeH int
}

// 重新推送时站点设置可能改小或清空，已知的做种时长仍取较严的值。
func (hr ManualPushHR) hours() any {
	return gorm.Expr("CASE WHEN has_hr AND hr_seed_time_h > ? THEN hr_seed_time_h ELSE ? END", hr.SeedTimeH, hr.SeedTimeH)
}

// verifyExistingHR 只补下载器里已有种子的记录，不为未经 pt-tools 推送的种子新建记录。
// 解除待核实必须同时对上站点、编号和种子文件哈希，搜索时没看到标记也不抹掉已知有 H&R 的事实。
func (req PushTorrentRequest) verifyExistingHR(hash string) error {
	hr := req.ManualHR
	if hr == nil || hash == "" || req.ReuseExistingData {
		return nil
	}
	return global.GlobalDB.WithTransaction(func(tx *gorm.DB) error {
		tables := []any{&models.TorrentInfo{}}
		if tx.Migrator().HasTable(&models.TorrentInfoArchive{}) {
			tables = append(tables, &models.TorrentInfoArchive{})
		}
		cols := map[string]any{"hr_unverified": false}
		if hr.HasHR {
			cols["has_hr"], cols["hr_seed_time_h"] = true, hr.hours()
		}
		site := strings.ToLower(req.SiteID)
		matched := false
		for _, table := range tables {
			q := tx.Model(table).Where("lower(site_name) = ? AND torrent_id = ? AND lower(torrent_hash) = ?", site, req.TorrentID, strings.ToLower(hash))
			if !hr.HasHR {
				q = q.Where("hr_unverified = ?", true)
			}
			res := q.UpdateColumns(cols)
			if res.Error != nil {
				return fmt.Errorf("核实 H&R 记录失败: %w", res.Error)
			}
			matched = matched || res.RowsAffected > 0
		}
		// 哈希缺失或不可靠的旧活动记录：两表都没有精确匹配时，只能给同站同编号补上保护，
		// 不能覆盖已知 H&R 或解除待核实。归档可能有多份旧种，始终严格匹配哈希。
		if hr.HasHR && !matched {
			if err := tx.Model(&models.TorrentInfo{}).
				Where("lower(site_name) = ? AND torrent_id = ? AND hr_unverified = 0 AND COALESCE(has_hr, 0) = 0", site, req.TorrentID).
				UpdateColumns(cols).Error; err != nil {
				return fmt.Errorf("补记 H&R 失败: %w", err)
			}
		}
		return nil
	})
}

// HRSeedTimeH 是一个种子的 H&R 做种要求（小时）：按站点定义算，定义里没有时用站点设置里填的「H&R 做种要求」，
// 都没有时为 0（要求未知），见 v2.ResolveHRSeedTimeH。def 可以为 nil。
func HRSeedTimeH(siteName string, def *v2.SiteDefinition, sizeBytes int64) int {
	return v2.ResolveHRSeedTimeH(def, sizeBytes, SiteHRSeedTimeH(siteName))
}

// SiteHRSeedTimeH 读站点设置里用户填的 H&R 做种要求（小时）；没填、查不到、库不可用时为 0。
func SiteHRSeedTimeH(siteName string) int {
	if global.GlobalDB == nil || siteName == "" {
		return 0
	}
	var site models.SiteSetting
	if err := global.GlobalDB.DB.Select("hr_seed_time_h").Where("name = ?", siteName).Take(&site).Error; err != nil {
		return 0
	}
	return max(site.HRSeedTimeH, 0)
}

// SiteHRUploadRatio 读站点设置里用户填的「H&R 上传量达标」（#542）：种子下完以后上传量达到体积的这么多倍也算 H&R 达标。
// 没填、查不到、库不可用、值不在 0.1 到 10 倍之间时为 0（不按上传量判断）。
func SiteHRUploadRatio(siteName string) float64 {
	if global.GlobalDB == nil || siteName == "" {
		return 0
	}
	var site models.SiteSetting
	if err := global.GlobalDB.DB.Select("hr_upload_ratio").Where("name = ?", siteName).Take(&site).Error; err != nil {
		return 0
	}
	return UsableHRUploadRatio(site.HRUploadRatio)
}

// UsableHRUploadRatio 是能用的「H&R 上传量达标」：在 0.1 到 10 倍之间时原样返回，别的值（0、越界、NaN）都是 0，不按上传量判断。
func UsableHRUploadRatio(v float64) float64 {
	if v >= 0.1 && v <= 10 {
		return v
	}
	return 0
}
