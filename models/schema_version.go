package models

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"gorm.io/gorm"
)

// SchemaVersion 数据库架构版本表
// 用于跟踪数据库迁移状态
type SchemaVersion struct {
	ID          uint      `gorm:"primaryKey" json:"id"`
	Version     int       `gorm:"uniqueIndex;not null" json:"version"` // 架构版本号
	Description string    `gorm:"size:255" json:"description"`         // 版本描述
	AppliedAt   time.Time `gorm:"not null" json:"applied_at"`          // 应用时间
	AppVersion  string    `gorm:"size:64" json:"app_version"`          // 应用版本
}

// 当前数据库架构版本
// 每次添加新的迁移时递增此值
const CurrentSchemaVersion = 18

// 架构版本历史：
// v1: 初始版本（无版本表的旧应用）
// v2: 添加 IsExample 字段到 RSS 订阅，添加 DefaultConcurrency 到全局设置
// v3: 添加 user_info 表用于存储用户统计信息
// v4: 添加免费结束管理功能 - TorrentInfo 新增下载器追踪字段，RSSSubscription 新增 PauseOnFreeEnd，添加 TorrentInfoArchive 归档表
// v5: 合并 DynamicSiteSetting 表到 SiteSetting，删除 dynamic_site_settings 表
// v6: RSS 上新通知子系统：rss_subscriptions 加 notify 字段 + 新建 rss_notification_log
// v7: FilterRule 增加 purpose 字段（download/notify/both），用于区分下载与通知规则
// v8: NotificationConf 增加 quiet_hours_start / quiet_hours_end 字段（HH:MM，支持跨日）
// v9: 加密存量站点 Cookie，新增 site_login_state 表
// v10: site_login_state 增加 API/Cookie 双时间戳、ProbeMode、一致性检查字段

// MigrationFunc 迁移函数类型
type MigrationFunc func(db *gorm.DB) error

// Migration 迁移定义
type Migration struct {
	Version     int
	Description string
	Up          MigrationFunc
}

// SchemaManager 架构版本管理器
type SchemaManager struct {
	db         *gorm.DB
	migrations []Migration
	appVersion string
	// BackupTable 在迁移改表前把整张表存一份；fromVer、toVer 是这一步迁移的版本，写进备份文件名
	BackupTable   func(db *gorm.DB, table string, fromVer, toVer int) (path string, err error)
	EncryptCookie func(plain string) (cipher string, err error)
	DecryptCookie func(cipher string) (plain string, err error)
}

// NewSchemaManager 创建架构版本管理器
func NewSchemaManager(db *gorm.DB, appVersion string) *SchemaManager {
	sm := &SchemaManager{
		db:         db,
		appVersion: appVersion,
		migrations: make([]Migration, 0),
	}
	sm.registerMigrations()
	return sm
}

func NewSchemaManagerWithHooks(
	db *gorm.DB,
	appVersion string,
	backupFn func(db *gorm.DB, table string, fromVer, toVer int) (path string, err error),
	encryptFn func(plain string) (cipher string, err error),
	decryptFn func(cipher string) (plain string, err error),
) *SchemaManager {
	sm := NewSchemaManager(db, appVersion)
	sm.BackupTable = backupFn
	sm.EncryptCookie = encryptFn
	sm.DecryptCookie = decryptFn
	return sm
}

// registerMigrations 注册所有迁移
func (sm *SchemaManager) registerMigrations() {
	// v1 -> v2: 添加 IsExample 字段迁移
	sm.migrations = append(sm.migrations, Migration{
		Version:     2,
		Description: "添加 RSS IsExample 字段和全局 DefaultConcurrency 字段",
		Up:          migrateV1ToV2,
	})

	// v2 -> v3: 添加 user_info 表
	sm.migrations = append(sm.migrations, Migration{
		Version:     3,
		Description: "添加 user_info 表用于存储用户统计信息",
		Up:          migrateV2ToV3,
	})

	// v3 -> v4: 添加免费结束管理功能
	sm.migrations = append(sm.migrations, Migration{
		Version:     4,
		Description: "添加免费结束管理功能",
		Up:          migrateV3ToV4,
	})

	// v4 -> v5: 合并 DynamicSiteSetting 到 SiteSetting
	sm.migrations = append(sm.migrations, Migration{
		Version:     5,
		Description: "合并 DynamicSiteSetting 到 SiteSetting",
		Up:          migrateV4ToV5,
	})

	// v5 -> v6: RSS 上新通知子系统
	sm.migrations = append(sm.migrations, Migration{
		Version:     6,
		Description: "RSS 上新通知子系统：rss_subscriptions 加 notify 字段 + 新建 rss_notification_log",
		Up:          migrateV5ToV6,
	})

	// v6 -> v7: FilterRule 增加 purpose 字段
	sm.migrations = append(sm.migrations, Migration{
		Version:     7,
		Description: "FilterRule 增加 purpose 字段（download/notify/both），用于区分下载与通知规则",
		Up:          migrateV6ToV7,
	})

	// v7 -> v8: NotificationConf 增加 quiet_hours_start / quiet_hours_end
	sm.migrations = append(sm.migrations, Migration{
		Version:     8,
		Description: "NotificationConf 增加 quiet_hours_start / quiet_hours_end 字段（HH:MM，支持跨日）",
		Up:          migrateV7ToV8,
	})

	// v8 -> v9: 加密存量 cookie 并创建站点登录状态表
	sm.migrations = append(sm.migrations, Migration{
		Version:     9,
		Description: "encrypt cookies + add site_login_state",
		Up:          sm.migrateV8ToV9,
	})

	// v9 -> v10: site_login_state 增加双轨探测字段
	sm.migrations = append(sm.migrations, Migration{
		Version:     10,
		Description: "site_login_state: add 4 columns (ApiLastLoginAt, CookieLastLoginAt, ProbeMode, LastConsistencyCheck)",
		Up:          sm.migrateV9ToV10,
	})

	// v10 -> v11: 清除 site_settings.cookie 里的明文 Cookie，只保留密文
	sm.migrations = append(sm.migrations, Migration{
		Version:     11,
		Description: "site_settings: encrypt remaining plaintext cookies and clear the plaintext column",
		Up:          sm.migrateV10ToV11,
	})

	// v11 -> v12: torrent_infos 按旧的 is_free / free_end_time 回填免费状态与是否要求免费
	sm.migrations = append(sm.migrations, Migration{
		Version:     12,
		Description: "torrent_infos: backfill free_validity (no end time is unknown, never permanent) and require_free",
		Up:          sm.migrateV11ToV12,
	})

	// v12 -> v13: 没有下载器编号的旧种子记录按下载器名字补上编号（删种按编号认下载器）
	sm.migrations = append(sm.migrations, Migration{
		Version:     13,
		Description: "torrent_infos, torrent_info_archives: backfill downloader_id from downloader_name",
		Up:          sm.migrateV12ToV13,
	})

	// v13 -> v14: 已推送的种子记下把它推进下载器的规则（filter_rule_id 从此每轮刷新）
	sm.migrations = append(sm.migrations, Migration{
		Version:     14,
		Description: "torrent_infos, torrent_info_archives: backfill pushed_filter_rule_id from filter_rule_id for pushed rows",
		Up:          sm.migrateV13ToV14,
	})

	// v14 -> v15: 升级前的辅种记录补上尝试行（统计面板与每站每天的名额按尝试行算）
	sm.migrations = append(sm.migrations, Migration{
		Version:     15,
		Description: "reseed_attempts: backfill one attempt per existing reseed_records row",
		Up:          sm.migrateV14ToV15,
	})

	// v15 -> v16: 做种竞争度并进自动删种：只开了竞争度的安装打开自动删种，只按竞争度处理
	sm.migrations = append(sm.migrations, Migration{
		Version:     16,
		Description: "settings_globals: merge the peer ratio monitor into cleanup for installs that only enabled peer ratio",
		Up:          sm.migrateV15ToV16,
	})

	// v16 -> v17: 免费结束时删除还是暂停改成每条 RSS 自己选，沿用升级前的全局「免费结束自动删除」
	sm.migrations = append(sm.migrations, Migration{
		Version:     17,
		Description: "rss_subscriptions/torrent_infos: per-RSS free_end_delete carried over from the global auto_delete_on_free_end",
		Up:          sm.migrateV16ToV17,
	})

	sm.migrations = append(sm.migrations, Migration{
		Version:     18,
		Description: "torrent_infos/torrent_info_archives: protect legacy OurBits records with unknown H&R",
		Up:          sm.migrateV17ToV18,
	})
}

// v1.5.0 网页推送不记单种 H&R，OurBits 靠整站保护。只标记已有的未核实记录，
// 保留原标记与时长，升级后新增的无 H&R 记录不受影响。正常启动时 AutoMigrate 已经加好列。
func (sm *SchemaManager) migrateV17ToV18(db *gorm.DB) error {
	return db.Transaction(func(tx *gorm.DB) error {
		for _, model := range []any{&TorrentInfo{}, &TorrentInfoArchive{}} {
			m := tx.Migrator()
			if !m.HasTable(model) {
				continue
			}
			if !m.HasColumn(model, "HRUnverified") {
				if err := m.AddColumn(model, "HRUnverified"); err != nil {
					return fmt.Errorf("v17→v18: add hr_unverified: %w", err)
				}
			}
			if err := tx.Model(model).
				Where("lower(site_name) = 'ourbits' AND COALESCE(has_hr, 0) = 0").
				Where("is_pushed = ? OR torrent_hash <> ''", true).
				UpdateColumn("hr_unverified", true).Error; err != nil {
				return fmt.Errorf("v17→v18: protect legacy OurBits records: %w", err)
			}
		}
		return nil
	})
}

// GetCurrentVersion 获取当前数据库架构版本
func (sm *SchemaManager) GetCurrentVersion() (int, error) {
	// 检查版本表是否存在
	if !sm.db.Migrator().HasTable(&SchemaVersion{}) {
		return 0, nil // 版本表不存在，返回 0
	}

	var sv SchemaVersion
	err := sm.db.Order("version DESC").First(&sv).Error
	if err == gorm.ErrRecordNotFound {
		return 0, nil // 表存在但无记录
	}
	if err != nil {
		return 0, err
	}
	return sv.Version, nil
}

// EnsureSchemaVersionTable 确保版本表存在
func (sm *SchemaManager) EnsureSchemaVersionTable() error {
	return sm.db.AutoMigrate(&SchemaVersion{})
}

// RecordVersion 记录版本
func (sm *SchemaManager) RecordVersion(version int, description string) error {
	sv := SchemaVersion{
		Version:     version,
		Description: description,
		AppliedAt:   time.Now(),
		AppVersion:  sm.appVersion,
	}
	return sm.db.Create(&sv).Error
}

// RunMigrations 运行所有待执行的迁移
func (sm *SchemaManager) RunMigrations() error {
	// 确保版本表存在
	if err := sm.EnsureSchemaVersionTable(); err != nil {
		return err
	}

	// 获取当前版本
	currentVersion, err := sm.GetCurrentVersion()
	if err != nil {
		return err
	}

	// 检测是否为旧应用（无版本记录但有数据）
	if currentVersion == 0 {
		isLegacy, err := sm.isLegacyDatabase()
		if err != nil {
			return err
		}
		if isLegacy {
			// 旧应用，标记为 v1
			if err := sm.RecordVersion(1, "旧版本应用初始化"); err != nil {
				return err
			}
			currentVersion = 1
		} else {
			// 全新环境，直接标记为最新版本
			if err := sm.RecordVersion(CurrentSchemaVersion, "全新安装"); err != nil {
				return err
			}
			return nil // 无需迁移
		}
	}

	// 执行待执行的迁移
	for _, m := range sm.migrations {
		if m.Version > currentVersion {
			if err := m.Up(sm.db); err != nil {
				return err
			}
			if err := sm.RecordVersion(m.Version, m.Description); err != nil {
				return err
			}
		}
	}

	return nil
}

// isLegacyDatabase 检测是否为旧版本数据库（有数据但无版本表记录）
func (sm *SchemaManager) isLegacyDatabase() (bool, error) {
	// 检查是否有站点设置数据
	var siteCount int64
	if err := sm.db.Model(&SiteSetting{}).Count(&siteCount).Error; err != nil {
		return false, err
	}
	if siteCount > 0 {
		return true, nil
	}

	// 检查是否有全局设置数据
	var globalCount int64
	if err := sm.db.Model(&SettingsGlobal{}).Count(&globalCount).Error; err != nil {
		return false, err
	}
	if globalCount > 0 {
		return true, nil
	}

	// 检查是否有 RSS 订阅数据
	var rssCount int64
	if err := sm.db.Model(&RSSSubscription{}).Count(&rssCount).Error; err != nil {
		return false, err
	}
	if rssCount > 0 {
		return true, nil
	}

	return false, nil
}

// migrateV1ToV2 v1 到 v2 的迁移
func migrateV1ToV2(db *gorm.DB) error {
	// 1. 将示例 RSS URL 标记为 IsExample=true
	if err := MigrateExampleRSS(db); err != nil {
		return err
	}

	// 2. 确保全局设置有默认并发数（GORM AutoMigrate 会自动添加新字段）
	// 这里只需要确保已有记录有合理的默认值
	if err := db.Model(&SettingsGlobal{}).
		Where("default_concurrency = ? OR default_concurrency IS NULL", 0).
		Update("default_concurrency", DefaultConcurrency).Error; err != nil {
		return err
	}

	return nil
}

// migrateV2ToV3 v2 到 v3 的迁移 - 添加 user_info 表
func migrateV2ToV3(db *gorm.DB) error {
	// user_info 表会通过 GORM AutoMigrate 自动创建
	// 这里只需要确保表存在即可
	// 表结构定义在 site/v2/userinfo_db_repo.go 中的 UserInfoRecord

	// 检查表是否已存在
	if db.Migrator().HasTable("user_info") {
		return nil
	}

	// 创建 user_info 表
	type UserInfoRecord struct {
		ID         uint   `gorm:"primaryKey"`
		Site       string `gorm:"uniqueIndex;size:64;not null"`
		Username   string `gorm:"size:128"`
		UserID     string `gorm:"size:64"`
		Rank       string `gorm:"size:64"`
		Uploaded   int64
		Downloaded int64
		Ratio      float64
		Seeding    int
		Leeching   int
		Bonus      float64
		JoinDate   int64
		LastAccess int64
		LastUpdate int64
		CreatedAt  time.Time
		UpdatedAt  time.Time
	}

	return db.Migrator().CreateTable(&UserInfoRecord{})
}

func migrateV3ToV4(db *gorm.DB) error {
	return nil
}

// migrateV4ToV5 v4 到 v5 的迁移 - 合并 DynamicSiteSetting 到 SiteSetting
func migrateV4ToV5(db *gorm.DB) error {
	// 如果 dynamic_site_settings 表不存在，无需迁移
	if !db.Migrator().HasTable("dynamic_site_settings") {
		// 仍需设置默认值
		return setDefaultsForSiteSetting(db)
	}

	// 定义旧表结构用于读取
	type DynamicSiteSettingLegacy struct {
		ID           uint   `gorm:"primaryKey"`
		Name         string `gorm:"uniqueIndex;size:64;not null"`
		DisplayName  string `gorm:"size:128"`
		BaseURL      string `gorm:"size:512"`
		Enabled      bool
		AuthMethod   string `gorm:"size:16;not null"`
		Cookie       string `gorm:"size:2048"`
		APIKey       string `gorm:"size:512"`
		APIURL       string `gorm:"size:512"`
		DownloaderID *uint  `gorm:"index"`
		ParserConfig string `gorm:"type:text"`
		IsBuiltin    bool
		TemplateID   *uint `gorm:"index"`
	}

	// 读取旧表数据
	var dynamics []DynamicSiteSettingLegacy
	if err := db.Table("dynamic_site_settings").Find(&dynamics).Error; err != nil {
		return err
	}

	// 如果旧表为空，直接删除并设置默认值
	if len(dynamics) == 0 {
		if err := db.Migrator().DropTable("dynamic_site_settings"); err != nil {
			// 忽略删除失败，不影响迁移
			_ = err
		}
		return setDefaultsForSiteSetting(db)
	}

	err := db.Transaction(func(tx *gorm.DB) error {
		for _, d := range dynamics {
			var site SiteSetting
			switch findErr := tx.Where("name = ?", d.Name).First(&site).Error; findErr {
			case gorm.ErrRecordNotFound:
				site = SiteSetting{
					Name:         d.Name,
					DisplayName:  d.DisplayName,
					BaseURL:      d.BaseURL,
					Enabled:      d.Enabled,
					AuthMethod:   d.AuthMethod,
					Cookie:       d.Cookie,
					APIKey:       d.APIKey,
					APIUrl:       d.APIURL,
					DownloaderID: d.DownloaderID,
					ParserConfig: d.ParserConfig,
					IsBuiltin:    d.IsBuiltin,
					TemplateID:   d.TemplateID,
				}
				if createErr := tx.Create(&site).Error; createErr != nil {
					return createErr
				}
			case nil:
				updates := map[string]any{}
				if site.DisplayName == "" && d.DisplayName != "" {
					updates["display_name"] = d.DisplayName
				}
				if site.BaseURL == "" && d.BaseURL != "" {
					updates["base_url"] = d.BaseURL
				}
				if site.DownloaderID == nil && d.DownloaderID != nil {
					updates["downloader_id"] = d.DownloaderID
				}
				if site.ParserConfig == "" && d.ParserConfig != "" {
					updates["parser_config"] = d.ParserConfig
				}
				if site.TemplateID == nil && d.TemplateID != nil {
					updates["template_id"] = d.TemplateID
				}
				if site.Cookie == "" && d.Cookie != "" {
					updates["cookie"] = d.Cookie
				}
				if site.APIKey == "" && d.APIKey != "" {
					updates["api_key"] = d.APIKey
				}
				if site.APIUrl == "" && d.APIURL != "" {
					updates["api_url"] = d.APIURL
				}
				if !site.IsBuiltin && d.IsBuiltin {
					updates["is_builtin"] = true
				}

				if len(updates) > 0 {
					if updateErr := tx.Model(&site).Updates(updates).Error; updateErr != nil {
						return updateErr
					}
				}
			default:
				return findErr
			}
		}
		return nil
	})
	if err != nil {
		return err
	}

	// 删除旧表
	if err := db.Migrator().DropTable("dynamic_site_settings"); err != nil {
		// 忽略删除失败
		_ = err
	}

	// 设置默认值
	return setDefaultsForSiteSetting(db)
}

// setDefaultsForSiteSetting 为 SiteSetting 设置默认值
func setDefaultsForSiteSetting(db *gorm.DB) error {
	// 为 DisplayName 为空的站点设置默认值（使用 Name）
	if err := db.Model(&SiteSetting{}).
		Where("display_name = '' OR display_name IS NULL").
		Update("display_name", gorm.Expr("name")).Error; err != nil {
		return err
	}

	// 为现有站点设置 IsBuiltin 默认值
	// 注：这里将所有 IsBuiltin=false 的设置为 true，因为迁移前所有站点都是内置的
	if err := db.Model(&SiteSetting{}).
		Where("is_builtin = ?", false).
		Update("is_builtin", true).Error; err != nil {
		return err
	}

	return nil
}

func migrateV5ToV6(db *gorm.DB) error {
	if !db.Migrator().HasColumn(&RSSSubscription{}, "NotifyMode") {
		if err := db.Exec("ALTER TABLE rss_subscriptions ADD COLUMN notify_mode TEXT DEFAULT ''").Error; err != nil {
			return fmt.Errorf("v5→v6: add notify_mode: %w", err)
		}
	}
	if !db.Migrator().HasColumn(&RSSSubscription{}, "NotifyConfIDs") {
		if err := db.Exec("ALTER TABLE rss_subscriptions ADD COLUMN notify_conf_ids TEXT DEFAULT '[]'").Error; err != nil {
			return fmt.Errorf("v5→v6: add notify_conf_ids: %w", err)
		}
	}
	if !db.Migrator().HasColumn(&RSSSubscription{}, "MaxNotificationsPerHour") {
		if err := db.Exec("ALTER TABLE rss_subscriptions ADD COLUMN max_notifications_per_hour INTEGER DEFAULT 100").Error; err != nil {
			return fmt.Errorf("v5→v6: add max_notifications_per_hour: %w", err)
		}
	}
	if err := db.AutoMigrate(&RSSNotificationLog{}); err != nil {
		return fmt.Errorf("v5→v6: create rss_notification_log: %w", err)
	}
	return nil
}

func migrateV6ToV7(db *gorm.DB) error {
	// 旧库可能没有 filter_rules 表（v3 之前的部署或仅启用部分功能时）。
	// AutoMigrate 会在迁移流程之外另行创建，这里直接跳过即可。
	if !db.Migrator().HasTable(&FilterRule{}) {
		return nil
	}
	if !db.Migrator().HasColumn(&FilterRule{}, "Purpose") {
		if err := db.Exec(
			"ALTER TABLE filter_rules ADD COLUMN purpose TEXT NOT NULL DEFAULT 'download'",
		).Error; err != nil {
			return fmt.Errorf("v6→v7: add purpose: %w", err)
		}
	}
	if err := db.Exec(
		"UPDATE filter_rules SET purpose = 'download' WHERE purpose IS NULL OR purpose = ''",
	).Error; err != nil {
		return fmt.Errorf("v6→v7: backfill purpose: %w", err)
	}
	return nil
}

func migrateV7ToV8(db *gorm.DB) error {
	if !db.Migrator().HasTable(&NotificationConf{}) {
		return nil
	}
	if !db.Migrator().HasColumn(&NotificationConf{}, "QuietHoursStart") {
		if err := db.Exec(
			"ALTER TABLE notification_conf ADD COLUMN quiet_hours_start TEXT DEFAULT ''",
		).Error; err != nil {
			return fmt.Errorf("v7→v8: add quiet_hours_start: %w", err)
		}
	}
	if !db.Migrator().HasColumn(&NotificationConf{}, "QuietHoursEnd") {
		if err := db.Exec(
			"ALTER TABLE notification_conf ADD COLUMN quiet_hours_end TEXT DEFAULT ''",
		).Error; err != nil {
			return fmt.Errorf("v7→v8: add quiet_hours_end: %w", err)
		}
	}
	return nil
}

func (sm *SchemaManager) migrateV8ToV9(db *gorm.DB) error {
	if sm.BackupTable == nil {
		return fmt.Errorf("v9 migration requires backup hook")
	}
	if sm.EncryptCookie == nil || sm.DecryptCookie == nil {
		return fmt.Errorf("v9 migration requires crypto hooks")
	}

	if _, err := sm.BackupTable(db, "site_settings", 8, 9); err != nil {
		return fmt.Errorf("v8→v9: backup site_settings: %w", err)
	}

	if !db.Migrator().HasColumn(&SiteSetting{}, "CookieEncrypted") {
		if err := db.Exec("ALTER TABLE site_settings ADD COLUMN cookie_encrypted TEXT").Error; err != nil {
			return fmt.Errorf("v8→v9: add cookie_encrypted: %w", err)
		}
	}
	if err := db.AutoMigrate(&SiteLoginState{}); err != nil {
		return fmt.Errorf("v8→v9: create site_login_state: %w", err)
	}

	type cookieRow struct {
		ID     uint
		Name   string
		Cookie string
	}

	if err := db.Transaction(func(tx *gorm.DB) error {
		var rows []cookieRow
		if err := tx.Raw(
			"SELECT id, name, cookie FROM site_settings WHERE cookie != '' AND (cookie_encrypted IS NULL OR cookie_encrypted = '')",
		).Scan(&rows).Error; err != nil {
			return fmt.Errorf("v8→v9: query plaintext cookies: %w", err)
		}

		sanityChecks := 0
		for _, row := range rows {
			cipherText, err := sm.EncryptCookie(row.Cookie)
			if err != nil {
				return fmt.Errorf("v8→v9: encrypt cookie for site %s: %w", row.Name, err)
			}
			if err := tx.Model(&SiteSetting{}).
				Where("id = ?", row.ID).
				Update("cookie_encrypted", cipherText).Error; err != nil {
				return fmt.Errorf("v8→v9: update encrypted cookie for site %s: %w", row.Name, err)
			}

			if sanityChecks < 3 {
				plain, err := sm.DecryptCookie(cipherText)
				if err != nil {
					return fmt.Errorf("v8→v9: decrypt sanity check for site %s: %w", row.Name, err)
				}
				if plain != row.Cookie {
					return fmt.Errorf("v8→v9: decrypt sanity check mismatch for site %s", row.Name)
				}
				sanityChecks++
			}
		}
		return nil
	}); err != nil {
		return err
	}

	var siteNames []string
	if err := db.Model(&SiteSetting{}).Order("id ASC").Pluck("name", &siteNames).Error; err != nil {
		return fmt.Errorf("v8→v9: query site names for login state seed: %w", err)
	}
	repo := NewSiteLoginStateRepository(db)
	for _, siteName := range siteNames {
		banThresholdDays, remindBeforeDays, _ := ApplyPresetIfMissing(siteName)
		if err := repo.UpsertLoginState(siteName, map[string]any{
			"BanThresholdDays": banThresholdDays,
			"RemindBeforeDays": remindBeforeDays,
		}); err != nil {
			return fmt.Errorf("v8→v9: seed login state for site %s: %w", siteName, err)
		}
	}

	return nil
}

func (sm *SchemaManager) migrateV9ToV10(db *gorm.DB) error {
	if sm.BackupTable == nil {
		return errors.New("v10 migration requires backup hook")
	}
	if db.Migrator().HasColumn(&SiteLoginState{}, "ApiLastLoginAt") {
		return sm.recordV10MigrationState(db)
	}

	if _, err := sm.BackupTable(db, "site_login_states", 9, 10); err != nil {
		return fmt.Errorf("v9→v10: backup site_login_states: %w", err)
	}

	if err := db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Migrator().AddColumn(&SiteLoginState{}, "ApiLastLoginAt"); err != nil {
			return fmt.Errorf("v9→v10: add api_last_login_at: %w", err)
		}
		if err := tx.Migrator().AddColumn(&SiteLoginState{}, "CookieLastLoginAt"); err != nil {
			return fmt.Errorf("v9→v10: add cookie_last_login_at: %w", err)
		}
		if err := tx.Migrator().AddColumn(&SiteLoginState{}, "ProbeMode"); err != nil {
			return fmt.Errorf("v9→v10: add probe_mode: %w", err)
		}
		if err := tx.Migrator().AddColumn(&SiteLoginState{}, "LastConsistencyCheck"); err != nil {
			return fmt.Errorf("v9→v10: add last_consistency_check: %w", err)
		}
		if err := tx.Exec("UPDATE site_login_states SET api_last_login_at = last_login_at WHERE last_login_at IS NOT NULL").Error; err != nil {
			return fmt.Errorf("v9→v10: backfill api_last_login_at: %w", err)
		}
		return nil
	}); err != nil {
		return err
	}

	return sm.recordV10MigrationState(db)
}

// recordV10MigrationState writes the post-v10 MigrationState row used by
// LoginReminderMonitor (24h silence window) and core.InitRuntime
// (one-time v2 broadcast). Idempotent: re-running updates CompletedAt
// without resetting BroadcastSent.
func (sm *SchemaManager) recordV10MigrationState(db *gorm.DB) error {
	if !db.Migrator().HasTable(&MigrationState{}) {
		if err := db.AutoMigrate(&MigrationState{}); err != nil {
			return fmt.Errorf("v9→v10: ensure migration_states table: %w", err)
		}
	}
	if err := UpsertMigrationState(db, 10, time.Now().UTC()); err != nil {
		return fmt.Errorf("v9→v10: record migration state: %w", err)
	}
	return nil
}

// migrateV10ToV11 清除 site_settings.cookie 里的明文 Cookie：v9 加密存量 Cookie 时没有清掉明文列，
// 之后的保存入口也一直把明文写在密文旁边。没有密文、或密文解不开的行先用明文重新加密，
// 避免丢掉唯一能用的副本；已有可用密文的行只清明文。整批在一个事务里，任何一行失败都回滚。
//
// 这一步不做表备份：备份文件会把要清除的明文再写一份到磁盘。每行清除前都已确认密文能解出可用的 Cookie，
// 运行时本来就优先读密文，所以清掉明文不改变任何站点实际使用的 Cookie。
func (sm *SchemaManager) migrateV10ToV11(db *gorm.DB) error {
	if !db.Migrator().HasTable(&SiteSetting{}) {
		return nil
	}
	type cookieRow struct {
		ID              uint
		Name            string
		Cookie          string
		CookieEncrypted string
	}
	var rows []cookieRow
	if err := db.Raw(
		"SELECT id, name, cookie, cookie_encrypted FROM site_settings WHERE cookie IS NOT NULL AND cookie != ''",
	).Scan(&rows).Error; err != nil {
		return fmt.Errorf("v10→v11: query plaintext cookies: %w", err)
	}
	if len(rows) == 0 {
		return nil
	}
	if sm.EncryptCookie == nil || sm.DecryptCookie == nil {
		return errors.New("v11 migration requires crypto hooks")
	}

	return db.Transaction(func(tx *gorm.DB) error {
		for _, row := range rows {
			updates := map[string]any{"cookie": ""}
			usable := strings.TrimSpace(row.CookieEncrypted) != ""
			if usable {
				if _, err := sm.DecryptCookie(row.CookieEncrypted); err != nil {
					usable = false
				}
			}
			if !usable {
				cipherText, err := sm.EncryptCookie(row.Cookie)
				if err != nil {
					return fmt.Errorf("v10→v11: encrypt cookie for site %s: %w", row.Name, err)
				}
				plain, err := sm.DecryptCookie(cipherText)
				if err != nil || plain != row.Cookie {
					return fmt.Errorf("v10→v11: decrypt check failed for site %s", row.Name)
				}
				updates["cookie_encrypted"] = cipherText
			}
			if err := tx.Model(&SiteSetting{}).Where("id = ?", row.ID).Updates(updates).Error; err != nil {
				return fmt.Errorf("v10→v11: clear plaintext cookie for site %s: %w", row.Name, err)
			}
		}
		return nil
	})
}

// migrateV11ToV12 回填旧记录的免费状态（docs/design/free-expiry-safety.md §9）。只写还没有状态的行：
// 免费且有结束时间是 free_until；免费但没有结束时间是 unknown，不推断成永久；其余是 not_free。来源记成 legacy，
// 验证时间留空（旧数据不算验证过，要求免费的暂存项推送前会重新取详情）。要求免费只回填 RSS 的免费通道
// 与要求免费的过滤规则。不动推送、暂停、下载器字段：不自动删除、暂停或恢复任何任务。
func (sm *SchemaManager) migrateV11ToV12(db *gorm.DB) error {
	if !db.Migrator().HasTable(&TorrentInfo{}) {
		return nil
	}
	return db.Transaction(func(tx *gorm.DB) error {
		pending := "(free_validity = '' OR free_validity IS NULL)"
		strictRule := "0"
		if tx.Migrator().HasTable(&FilterRule{}) {
			strictRule = "filter_rule_id IN (SELECT id FROM filter_rules WHERE require_free = 1)"
		}
		if err := tx.Exec(`UPDATE torrent_infos SET
			require_free = CASE
				WHEN download_source = 'free_download' OR download_source = '' OR download_source IS NULL THEN 1
				WHEN download_source = 'filter_rule' AND ` + strictRule + ` THEN 1
				ELSE 0 END
			WHERE ` + pending).Error; err != nil {
			return fmt.Errorf("v11→v12: backfill require_free: %w", err)
		}
		if err := tx.Exec(`UPDATE torrent_infos SET
			free_validity = CASE
				WHEN is_free = 1 AND free_end_time IS NOT NULL THEN 'free_until'
				WHEN is_free = 1 THEN 'unknown'
				ELSE 'not_free' END,
			free_status_source = 'legacy'
			WHERE ` + pending).Error; err != nil {
			return fmt.Errorf("v11→v12: backfill free_validity: %w", err)
		}
		return nil
	})
}

// migrateV12ToV13 给没有下载器编号的旧种子记录（2026-01 以前推送的）按现在的下载器名字补上编号：下载器可以改名、名字也可能
// 被后建的下载器复用，删种从此只按编号认下载器。名字对不上任何下载器的留空（认不出是哪个下载器的），已有编号的不动。
// 叫这个名字的下载器是在推送以后才建的，说明名字被复用过（原来的下载器改了名），记录不是它的，也留空；
// 没有推送时间时按记录的创建时间比，两样都没有的留空。时间按时刻比较（julianday）。
func (sm *SchemaManager) migrateV12ToV13(db *gorm.DB) error {
	if !db.Migrator().HasTable(&DownloaderSetting{}) {
		return nil
	}
	return db.Transaction(func(tx *gorm.DB) error {
		for table, recordTime := range map[string]string{
			"torrent_infos":         "COALESCE(torrent_infos.push_time, torrent_infos.created_at)",
			"torrent_info_archives": "COALESCE(torrent_info_archives.push_time, torrent_info_archives.original_created_at)",
		} {
			if !tx.Migrator().HasTable(table) || !tx.Migrator().HasColumn(table, "downloader_id") {
				continue
			}
			owner := `FROM downloader_settings ds WHERE ds.name = ` + table + `.downloader_name
				AND julianday(ds.created_at) <= julianday(` + recordTime + `)`
			if err := tx.Exec(`UPDATE ` + table + ` SET downloader_id = (SELECT ds.id ` + owner + `)
				WHERE downloader_id IS NULL AND downloader_name != '' AND EXISTS (SELECT 1 ` + owner + `)`).Error; err != nil {
				return fmt.Errorf("v12→v13: backfill %s.downloader_id: %w", table, err)
			}
		}
		return nil
	})
}

// migrateV13ToV14 给已推送的种子记下「把它推进下载器的规则」（pushed_filter_rule_id）：RSS 从此每轮按这一轮的判断刷新
// filter_rule_id，规则命中数要按推送时的规则统计。升级前 RSS 不刷新已推送的记录，filter_rule_id 就是推送时的值，照抄；
// 没推送的不填，已经填了的不动。
func (sm *SchemaManager) migrateV13ToV14(db *gorm.DB) error {
	return db.Transaction(func(tx *gorm.DB) error {
		for _, table := range []string{"torrent_infos", "torrent_info_archives"} {
			if !tx.Migrator().HasTable(table) || !tx.Migrator().HasColumn(table, "pushed_filter_rule_id") {
				continue
			}
			if err := tx.Exec(`UPDATE ` + table + ` SET pushed_filter_rule_id = filter_rule_id
				WHERE is_pushed = 1 AND pushed_filter_rule_id IS NULL AND filter_rule_id IS NOT NULL`).Error; err != nil {
				return fmt.Errorf("v13→v14: backfill %s.pushed_filter_rule_id: %w", table, err)
			}
		}
		return nil
	})
}

// migrateV14ToV15 给升级前的每条辅种记录补一行尝试（backfilled = 1，没有轮次，开始与结束时间取记录的更新时间）：
// 统计面板按尝试行与任务结果算，每站每天的名额也按尝试行算，补上以后升级当天已经试过的个数不变。
// 失败、站点已删除照抄；有任务的记为建成、任务编号照抄（任务还在时结果从任务表读）；任务已经清除、记录写着
// 已辅种、已撤回、已取消的记为建成，任务结果按记录，完成时间取记录的更新时间（真正的完成时间已经不知道，近似）。
// 整个回填在一个事务里，事务开头先查有没有回填行，有就什么都不做：执行器先提交 Up 再另写版本号，
// 两步之间退出时下次会再跑一次 v15，回填全有或全无，所以有回填行就说明已经做完。
func (sm *SchemaManager) migrateV14ToV15(db *gorm.DB) error {
	if !db.Migrator().HasTable(&ReseedRecord{}) || !db.Migrator().HasTable(&ReseedAttempt{}) {
		return nil
	}
	return db.Transaction(func(tx *gorm.DB) error {
		var done int64
		if err := tx.Model(&ReseedAttempt{}).Where("backfilled = ?", true).Count(&done).Error; err != nil {
			return fmt.Errorf("v14→v15: check reseed_attempts: %w", err)
		}
		if done > 0 {
			return nil
		}
		if err := tx.Exec(`INSERT INTO reseed_attempts
			(run_id, started_at, finished_at, site_name, info_hash, torrent_id, name, downloader_id,
			 outcome, message, job_id, job_state, job_finished_at, backfilled)
			SELECT NULL, updated_at, updated_at, site_name, info_hash, torrent_id, name, downloader_id,
				CASE state WHEN 'failed' THEN 'failed' WHEN 'gone' THEN 'gone' ELSE 'created' END,
				CASE WHEN state IN ('failed', 'gone') THEN message ELSE '' END,
				job_id,
				CASE state WHEN 'done' THEN 'source_removed' WHEN 'rolled_back' THEN 'rolled_back'
					WHEN 'canceled' THEN 'canceled' ELSE '' END,
				CASE WHEN state IN ('done', 'rolled_back', 'canceled') THEN updated_at ELSE NULL END,
				1
			FROM reseed_records ORDER BY id`).Error; err != nil {
			return fmt.Errorf("v14→v15: backfill reseed_attempts: %w", err)
		}
		return nil
	})
}

// migrateV15ToV16 把做种竞争度监控并进自动删种：竞争度从此是自动删种的一条删除条件，跟着自动删种的检查间隔，
// 自动删种关着时不判断。升级前只开了竞争度、没开自动删种的安装打开自动删种、只管 pt-tools 推送的种子，
// 检查间隔沿用竞争度原来的（小于 5 分钟时按 10 分钟，与原来的竞争度监控一样），常规删除条件全部清零，
// 不删免费到期没下完的、不做紧急清理：升级前后都只按竞争度处理。其他安装不改设置（cleanup_emergency 是加列时的默认值 1，
// 与升级前一样做紧急清理）。有要改的行时先备份 settings_globals（要求备份钩子，同 v9）；改过的行自动删种已经开着，重跑不再命中。
func (sm *SchemaManager) migrateV15ToV16(db *gorm.DB) error {
	if !db.Migrator().HasTable(&SettingsGlobal{}) {
		return nil
	}
	if !db.Migrator().HasColumn(&SettingsGlobal{}, "CleanupEmergency") {
		if err := db.Migrator().AddColumn(&SettingsGlobal{}, "CleanupEmergency"); err != nil {
			return fmt.Errorf("v15→v16: add cleanup_emergency: %w", err)
		}
	}
	peerOnly := func(tx *gorm.DB) *gorm.DB {
		return tx.Model(&SettingsGlobal{}).Where("peer_ratio_enabled = ? AND cleanup_enabled = ?", true, false)
	}
	var n int64
	if err := peerOnly(db).Count(&n).Error; err != nil {
		return fmt.Errorf("v15→v16: query settings_globals: %w", err)
	}
	if n == 0 {
		return nil
	}
	if sm.BackupTable == nil {
		return errors.New("v16 migration requires backup hook")
	}
	if _, err := sm.BackupTable(db, "settings_globals", 15, 16); err != nil {
		return fmt.Errorf("v15→v16: backup settings_globals: %w", err)
	}
	if err := peerOnly(db).Updates(map[string]any{
		"cleanup_enabled": true,
		"cleanup_scope":   "database",
		"cleanup_interval_min": gorm.Expr("CASE WHEN peer_ratio_interval_min IS NULL OR peer_ratio_interval_min < ? THEN ? ELSE peer_ratio_interval_min END",
			MinPeerRatioIntervalMin, DefaultPeerRatioIntervalMin),
		"cleanup_max_seed_time_h":  0,
		"cleanup_min_ratio":        0,
		"cleanup_max_inactive_h":   0,
		"cleanup_slow_seed_time_h": 0,
		"cleanup_slow_max_ratio":   0,
		"cleanup_del_free_expired": false,
		"cleanup_emergency":        false,
	}).Error; err != nil {
		return fmt.Errorf("v15→v16: merge peer ratio into cleanup: %w", err)
	}
	return nil
}

// migrateV16ToV17 把免费结束时的处理从全局开关改成每条 RSS 自己选（free_end_delete，只在 pause_on_free_end 开着时有意义）：
// 升级前开着全局「免费结束自动删除」时，开着免费结束处理的 RSS 与已推送的种子记录都记成删除，升级前已经在等到期处理的种子
// 处理方式不变；没开时都是暂停（新列的默认值）。只写新加的列，原有的列（含全局 auto_delete_on_free_end）不动，回退到旧版时
// 旧版读到的仍是升级前的值，所以不用备份。重跑结果一样。
func (sm *SchemaManager) migrateV16ToV17(db *gorm.DB) error {
	mig := db.Migrator()
	tables := []any{&RSSSubscription{}, &TorrentInfo{}}
	for _, model := range tables {
		if mig.HasTable(model) && !mig.HasColumn(model, "FreeEndDelete") {
			if err := mig.AddColumn(model, "FreeEndDelete"); err != nil {
				return fmt.Errorf("v16→v17: add free_end_delete: %w", err)
			}
		}
	}
	if !mig.HasTable(&SettingsGlobal{}) {
		return nil
	}
	var n int64
	if err := db.Model(&SettingsGlobal{}).Where("auto_delete_on_free_end = ?", true).Count(&n).Error; err != nil {
		return fmt.Errorf("v16→v17: query settings_globals: %w", err)
	}
	if n == 0 {
		return nil
	}
	for _, model := range tables {
		if !mig.HasTable(model) {
			continue
		}
		if err := db.Model(model).Where("pause_on_free_end = ?", true).Update("free_end_delete", true).Error; err != nil {
			return fmt.Errorf("v16→v17: carry over free_end_delete: %w", err)
		}
	}
	return nil
}
