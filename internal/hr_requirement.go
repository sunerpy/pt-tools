package internal

import (
	"context"
	"fmt"
	"strings"

	"gorm.io/gorm"

	"github.com/sunerpy/pt-tools/global"
	"github.com/sunerpy/pt-tools/models"
	v2 "github.com/sunerpy/pt-tools/site/v2"
)

// HRPolicy 保留站点定义原值。只在显式选择「只看单种标记」时忽略整站规则，
// 设置不可读时沿用整站保护。做种时长仍按定义和站点设置单独计算。
type HRPolicy struct {
	SiteWide bool
	MarkOnly bool
}

func HRPolicyFor(db *gorm.DB, site string, def *v2.SiteDefinition) HRPolicy {
	if def == nil || !def.HREnabled {
		return HRPolicy{}
	}
	p := HRPolicy{SiteWide: true}
	if db == nil && global.GlobalDB != nil {
		db = global.GlobalDB.DB
	}
	if db != nil {
		var row models.SiteSetting
		if err := db.Select("hr_mark_only").Where("name = ?", site).Limit(1).Find(&row).Error; err == nil {
			p.MarkOnly = row.HRMarkOnly
		}
	}
	return p
}

// HRPolicies 在同一次搜索内复用站点设置，不跨请求缓存。
func HRPolicies(db *gorm.DB) func(string) HRPolicy {
	seen := make(map[string]HRPolicy)
	return func(site string) HRPolicy {
		if p, ok := seen[site]; ok {
			return p
		}
		def, _ := v2.GetDefinitionRegistry().Get(site)
		p := HRPolicyFor(db, site, def)
		seen[site] = p
		return p
	}
}

func (p HRPolicy) SiteApplies() bool { return p.SiteWide && !p.MarkOnly }

func (p HRPolicy) Source(marked bool) models.HRSource {
	return models.NewHRSource(p.SiteWide, marked)
}

// ManualPushHR 只传手动推送的 H&R。nil 是没有信息，未标记的结果必须有服务端依据。
type ManualPushHR struct {
	Source    models.HRSource
	HasHR     bool
	SeedTimeH int
}

// 重新推送时站点设置可能改小或清空，已知的做种时长仍取较严的值。
func (hr ManualPushHR) hours() any {
	return gorm.Expr("CASE WHEN has_hr AND hr_seed_time_h > ? THEN hr_seed_time_h ELSE ? END", hr.SeedTimeH, hr.SeedTimeH)
}

// 加强保护时不能把先前看到的单种标记覆盖成没有，不能缩短做种时长。
func (hr ManualPushHR) columns() map[string]any {
	cols := map[string]any{}
	if hr.Source.HRSite {
		cols["hr_site"] = true
	}
	if marked := hr.Source.HRMarked; marked != nil {
		cols["hr_marked"] = gorm.Expr("CASE WHEN hr_marked THEN hr_marked ELSE ? END", *marked)
	}
	if hr.HasHR {
		cols["has_hr"], cols["hr_seed_time_h"] = true, hr.hours()
	}
	return cols
}

// verifyExistingHR 只补下载器里已有种子的记录，不为未经 pt-tools 推送的种子新建记录。
// 解除待核实必须同时对上站点、编号和种子文件哈希，搜索时没看到标记也不抹掉已知有 H&R 的事实。
func (req PushTorrentRequest) verifyExistingHR(ctx context.Context, hash string) error {
	hr := req.ManualHR
	// App、MCP 等重推下载器里已有的种子时也会带新的正向证据。只加强同一哈希的保护，
	// 不用搜索结果替旧记录解除待核实，也不为不受管理的种子建账。
	fromMeta := hr == nil && req.Meta != nil && req.Meta.HasHR
	if fromMeta {
		hr = &ManualPushHR{Source: req.Meta.HRSource, HasHR: true, SeedTimeH: req.Meta.HRSeedTimeH}
	}
	if hr == nil || hash == "" || req.ReuseExistingData || (!hr.HasHR && req.SiteID != "ourbits") {
		return nil
	}
	// 刷流在删除锁内复核同一哈希。调用方在获取推送锁之前或释放它以后才到这里。
	unlock, err := LockRemoval(ctx)
	if err != nil {
		return err
	}
	defer unlock()
	return global.GlobalDB.WithTransaction(func(tx *gorm.DB) error {
		tables := []any{&models.TorrentInfo{}}
		if tx.Migrator().HasTable(&models.TorrentInfoArchive{}) {
			tables = append(tables, &models.TorrentInfoArchive{})
		}
		cols := hr.columns()
		if !fromMeta {
			cols["hr_unverified"] = false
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
		if !fromMeta && hr.HasHR && !matched {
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
