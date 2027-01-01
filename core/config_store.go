package core

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"gorm.io/gorm"

	"github.com/sunerpy/pt-tools/global"
	internalcrypto "github.com/sunerpy/pt-tools/internal/crypto"
	"github.com/sunerpy/pt-tools/internal/events"
	"github.com/sunerpy/pt-tools/models"
	v2 "github.com/sunerpy/pt-tools/site/v2"
	"github.com/sunerpy/pt-tools/utils"
)

var ErrKeyMissing = errors.New("AES secret key missing or corrupt")

type ConfigStore struct {
	db             *models.TorrentDB
	keyMissingWarn sync.Once
}

func NewConfigStore(db *models.TorrentDB) *ConfigStore {
	return &ConfigStore{db: db}
}

func (s *ConfigStore) EncryptCookie(plain string) (string, error) {
	if err := s.ensureCookieKeyAvailable(); err != nil {
		return "", err
	}
	cipherText, err := internalcrypto.Encrypt([]byte(plain))
	if err != nil {
		return "", fmt.Errorf("encrypt cookie failed: %w", err)
	}
	return cipherText, nil
}

// encryptSiteCookie 在加密前按站点定义校验、裁剪显式提交的 Cookie，失败时不改现有设置。
func (s *ConfigStore) encryptSiteCookie(site models.SiteGroup, raw string) (string, error) {
	cookie, err := v2.PrepareSiteCookie(string(site), raw)
	if err != nil {
		return "", err
	}
	return s.EncryptCookie(cookie)
}

func (s *ConfigStore) DecryptCookie(cipherText string) (string, error) {
	if err := s.ensureCookieKeyAvailable(); err != nil {
		return "", err
	}
	plainBytes, err := internalcrypto.Decrypt(cipherText)
	if err != nil {
		return "", fmt.Errorf("decrypt cookie failed: %w", err)
	}
	return string(plainBytes), nil
}

func (s *ConfigStore) ensureCookieKeyAvailable() error {
	if envKey := strings.TrimSpace(os.Getenv("PT_TOOLS_SECRET_KEY")); envKey != "" {
		keyBytes, err := internalcryptoKeyFromEnv(envKey)
		if err == nil && len(keyBytes) == 32 {
			return nil
		}
		return s.cookieKeyError()
	}

	keyFile, err := cookieSecretKeyFile()
	if err != nil {
		return s.cookieKeyError()
	}
	keyHex, err := os.ReadFile(keyFile)
	if err != nil {
		return s.cookieKeyError()
	}
	keyBytes, err := hex.DecodeString(string(bytes.TrimSpace(keyHex)))
	if err != nil || len(keyBytes) != 32 {
		return s.cookieKeyError()
	}
	return nil
}

func (s *ConfigStore) cookieKeyError() error {
	s.keyMissingWarn.Do(func() {
		if logger := global.GetSloggerSafe(); logger != nil {
			logger.Warn("AES secret.key missing or corrupt; 请运行 pt-tools secret import 或检查 ~/.pt-tools/secret.key")
		}
	})
	return fmt.Errorf("KEY_ERROR: %w", ErrKeyMissing)
}

func cookieSecretKeyFile() (string, error) {
	homeDir, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(homeDir, ".pt-tools", "secret.key"), nil
}

func internalcryptoKeyFromEnv(keyBase64 string) ([]byte, error) {
	return base64.StdEncoding.DecodeString(keyBase64)
}

// SyncSites 从注册的站点列表同步到数据库
// 应在应用启动时调用，确保内存中注册的站点都存在于数据库中
func (s *ConfigStore) SyncSites(registeredSites []models.RegisteredSite) error {
	return models.SyncSitesFromRegistry(s.db.DB, registeredSites)
}

// Load 将 SQLite 中的配置组装为运行时 Config
func (s *ConfigStore) Load() (*models.Config, error) {
	db := s.db.DB
	var out models.Config
	if err := db.Transaction(func(tx *gorm.DB) error {
		var gs models.SettingsGlobal
		if e := tx.First(&gs).Error; e == nil {
			out.Global.DefaultIntervalMinutes = gs.DefaultIntervalMinutes
			out.Global.DefaultEnabled = gs.DefaultEnabled
			out.Global.DownloadDir = gs.DownloadDir
			out.Global.DownloadLimitEnabled = gs.DownloadLimitEnabled
			out.Global.DownloadSpeedLimit = gs.DownloadSpeedLimit
			out.Global.TorrentSizeGB = gs.TorrentSizeGB
			out.Global.AutoStart = gs.AutoStart
		} else {
			out.Global.DefaultIntervalMinutes = durationToMinutes(20 * time.Minute)
			out.Global.DefaultEnabled = true
			out.Global.DownloadDir = "download"
			out.Global.DownloadLimitEnabled = false
			out.Global.DownloadSpeedLimit = 20
			out.Global.TorrentSizeGB = 200
			out.Global.AutoStart = false
			def := models.SettingsGlobal{DefaultIntervalMinutes: out.Global.DefaultIntervalMinutes, DefaultEnabled: out.Global.DefaultEnabled, DownloadDir: out.Global.DownloadDir, DownloadLimitEnabled: out.Global.DownloadLimitEnabled, DownloadSpeedLimit: out.Global.DownloadSpeedLimit, TorrentSizeGB: out.Global.TorrentSizeGB, AutoStart: false}
			if ce := tx.Create(&def).Error; ce != nil {
				return ce
			}
		}
		var qs models.QbitSettings
		if e := tx.First(&qs).Error; e == nil {
			out.Qbit.Enabled = qs.Enabled
			out.Qbit.URL = qs.URL
			out.Qbit.User = qs.User
			out.Qbit.Password = qs.Password
		}
		out.Sites = map[models.SiteGroup]models.SiteConfig{}
		var sites []models.SiteSetting
		if e := tx.Find(&sites).Error; e != nil {
			return e
		}
		for _, sitem := range sites {
			sg := models.SiteGroup(strings.ToLower(sitem.Name))
			cookie, e := s.cookiePlaintextForSite(sitem)
			if e != nil {
				return e
			}
			sc := siteConfigOf(sitem, cookie)
			var rss []models.RSSSubscription
			if e := tx.Where("site_id = ?", sitem.ID).Find(&rss).Error; e != nil {
				return e
			}
			for _, r := range rss {
				sc.RSS = append(sc.RSS, rssConfigOf(r))
			}
			out.Sites[sg] = sc
		}
		return nil
	}); err != nil {
		sLogger().Errorf("[配置加载失败] 错误=%v", err)
		return nil, err
	}
	sLogger().Debugf("[配置加载完成] 站点数=%d", len(out.Sites))
	return &out, nil
}

// validateTorrentSizeBounds 拒绝会把所有种子拦下的下界配置。
// 两侧 0 表示无对应限制；下界必须严格小于上界。
func validateTorrentSizeBounds(minGB, maxGB int) error {
	if minGB < 0 || maxGB < 0 {
		return errors.New("种子大小限制不能为负数")
	}
	if minGB > 0 && maxGB > 0 && minGB >= maxGB {
		return errors.New("最小种子大小必须小于最大种子大小")
	}
	return nil
}

func (s *ConfigStore) SaveGlobal(gl models.SettingsGlobal) error {
	db := s.db.DB
	var gs models.SettingsGlobal
	if err := db.First(&gs).Error; err != nil {
		gs = models.SettingsGlobal{}
	}
	if gl.DefaultIntervalMinutes < models.MinIntervalMinutes {
		gl.DefaultIntervalMinutes = models.MinIntervalMinutes
	}
	gs.DefaultIntervalMinutes = gl.DefaultIntervalMinutes
	gs.DefaultEnabled = gl.DefaultEnabled
	gs.DownloadDir = gl.DownloadDir
	gs.DownloadLimitEnabled = gl.DownloadLimitEnabled
	gs.DownloadSpeedLimit = gl.DownloadSpeedLimit
	gs.TorrentSizeGB = gl.TorrentSizeGB
	gs.TorrentMinSizeGB = gl.TorrentMinSizeGB
	gs.AutoStart = gl.AutoStart
	if strings.TrimSpace(gs.DownloadDir) == "" {
		return errors.New("下载目录不能为空")
	}
	if err := validateTorrentSizeBounds(gs.TorrentMinSizeGB, gs.TorrentSizeGB); err != nil {
		return err
	}
	if home, herr := os.UserHomeDir(); herr == nil {
		if _, rerr := utils.ResolveDownloadBase(home, models.WorkDir, gs.DownloadDir); rerr != nil {
			return rerr
		}
	}
	if err := db.Save(&gs).Error; err != nil {
		return err
	}
	sLogger().Infof("[全局配置已更新] 下载目录=%s, 自动启动=%v", gs.DownloadDir, gs.AutoStart)
	events.Publish(events.Event{Type: events.ConfigChanged, Version: time.Now().UnixNano(), Source: "global", At: time.Now()})
	return nil
}

// DiskProtectionSettings 仅在没有配置行时用默认值，数据库读取失败不能静默降低保护线。
func (s *ConfigStore) DiskProtectionSettings(ctx context.Context) (models.SettingsGlobal, error) {
	var g models.SettingsGlobal
	err := s.db.DB.WithContext(ctx).Select("cleanup_disk_protect", "cleanup_min_disk_space_gb", "brush_disk_headroom_gb").First(&g).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return models.SettingsGlobal{CleanupDiskProtect: true, CleanupMinDiskSpaceGB: 50, BrushDiskHeadroomGB: models.DefaultBrushDiskHeadroomGB}, nil
	}
	return g, err
}

func (s *ConfigStore) GetGlobalOnly() (models.SettingsGlobal, error) {
	db := s.db.DB
	var gs models.SettingsGlobal
	var out models.SettingsGlobal
	if err := db.First(&gs).Error; err == nil {
		return gs, nil
	}
	out.DefaultIntervalMinutes = durationToMinutes(20 * time.Minute)
	out.DefaultEnabled = true
	out.DownloadDir = "download"
	out.DownloadLimitEnabled = false
	out.DownloadSpeedLimit = 20
	out.TorrentSizeGB = 200
	out.AutoStart = false
	out.CleanupDiskProtect = true
	out.CleanupEmergency = true
	out.CleanupMinDiskSpaceGB = 50
	out.BrushDiskHeadroomGB = models.DefaultBrushDiskHeadroomGB
	return out, nil
}

// SetAutoStart 只改全局设置里的「自动启动 RSS 任务」，其余设置不动；值没变时什么也不做。
// 改了就发布配置变更，和在全局设置页保存一样：RSS 任务没在运行、也没被手动停止时，打开它会马上按配置启动。
func (s *ConfigStore) SetAutoStart(enabled bool) error {
	db := s.db.DB
	var cur models.SettingsGlobal
	if err := db.First(&cur).Error; err != nil {
		return fmt.Errorf("读取全局设置失败: %w", err)
	}
	if cur.AutoStart == enabled {
		return nil
	}
	if err := db.Model(&models.SettingsGlobal{}).Where("id = ?", cur.ID).Update("auto_start", enabled).Error; err != nil {
		return fmt.Errorf("保存自动启动失败: %w", err)
	}
	sLogger().Infof("[全局配置已更新] 自动启动=%v", enabled)
	events.Publish(events.Event{Type: events.ConfigChanged, Version: time.Now().UnixNano(), Source: "global", At: time.Now()})
	return nil
}

// EnabledRSS 返回已启用站点下的全部 RSS 订阅（含示例订阅，由调用方按 ShouldSkip 剔除）。
// 只读站点的 id、enabled 与订阅表，不经过 Load：不解密 Cookie，密钥缺失时 RSS 任务的状态查询照样能用。
func (s *ConfigStore) EnabledRSS() ([]models.RSSConfig, error) {
	var siteIDs []uint
	if err := s.db.DB.Model(&models.SiteSetting{}).Where("enabled = ?", true).Pluck("id", &siteIDs).Error; err != nil {
		return nil, fmt.Errorf("读取已启用站点失败: %w", err)
	}
	if len(siteIDs) == 0 {
		return nil, nil
	}
	var rows []models.RSSSubscription
	if err := s.db.DB.Where("site_id IN ?", siteIDs).Find(&rows).Error; err != nil {
		return nil, fmt.Errorf("读取 RSS 订阅失败: %w", err)
	}
	out := make([]models.RSSConfig, 0, len(rows))
	for _, r := range rows {
		out = append(out, models.RSSConfig{ID: r.ID, Name: r.Name, URL: r.URL, IsExample: r.IsExample})
	}
	return out, nil
}

// Unified API structures: use models.SettingsGlobal for external I/O
func (s *ConfigStore) GetGlobalSettings() (models.SettingsGlobal, error) {
	var gs models.SettingsGlobal
	if err := s.db.DB.First(&gs).Error; err != nil {
		// provide defaults
		gs.DefaultIntervalMinutes = durationToMinutes(20 * time.Minute)
		gs.DefaultEnabled = true
		gs.DownloadDir = "download"
		gs.DownloadLimitEnabled = false
		gs.DownloadSpeedLimit = 20
		gs.TorrentSizeGB = 200
		gs.AutoStart = false
		gs.CleanupDiskProtect = true
		gs.CleanupEmergency = true
		gs.CleanupMinDiskSpaceGB = 50
		gs.BrushDiskHeadroomGB = models.DefaultBrushDiskHeadroomGB
		return gs, nil
	}
	return gs, nil
}

// GlobalSettingsPatch 表达全局设置的“部分更新”语义（方式 ii）。
// 这些字段在 Web API 中通过指针区分“未提供”（nil → 保留 DB 现值）与
// “显式提供（含 0）”（非 nil → 写入）。仅用于阻止 apiGlobal 漏传导致的静默清零，
// 不改变 SaveGlobalSettings 对其余字段的全量赋值语义。
type GlobalSettingsPatch struct {
	DefaultEnabled     *bool
	RetainHours        *int
	MaxRetry           *int
	DefaultConcurrency *int32
	// BrushDiskHeadroomGB 是刷流额外保留空间：只经这里改，没带时不动库里的值（patch 为 nil 时也不动）；
	// 空库第一次保存没带时用 models.DefaultBrushDiskHeadroomGB
	BrushDiskHeadroomGB *float64
}

func (s *ConfigStore) SaveGlobalSettings(gs models.SettingsGlobal) error {
	return s.SaveGlobalSettingsWithPatch(gs, nil)
}

// SaveGlobalSettingsWithPatch 在 SaveGlobalSettings 基础上增加部分更新通道。
//   - patch == nil：与旧 SaveGlobalSettings 完全一致（4 字段从 gs 全量赋值），保持所有既有调用方语义。
//   - patch != nil：DefaultEnabled/RetainHours/MaxRetry/DefaultConcurrency 仅在对应指针非 nil 时写入，
//     nil 时保留 DB 现值（更新分支）或落合理默认（INSERT 分支）。
func (s *ConfigStore) SaveGlobalSettingsWithPatch(gs models.SettingsGlobal, patch *GlobalSettingsPatch) error {
	if strings.TrimSpace(gs.DownloadDir) == "" {
		return errors.New("下载目录不能为空")
	}
	if err := validateTorrentSizeBounds(gs.TorrentMinSizeGB, gs.TorrentSizeGB); err != nil {
		return err
	}
	if gs.DefaultIntervalMinutes < models.MinIntervalMinutes {
		gs.DefaultIntervalMinutes = models.MinIntervalMinutes
	}
	if home, herr := os.UserHomeDir(); herr == nil {
		if _, rerr := utils.ResolveDownloadBase(home, models.WorkDir, gs.DownloadDir); rerr != nil {
			return rerr
		}
	}
	// upsert single row
	var cur models.SettingsGlobal
	db := s.db.DB
	if err := db.First(&cur).Error; err == nil {
		cur.DefaultIntervalMinutes = gs.DefaultIntervalMinutes
		cur.DownloadDir = gs.DownloadDir
		cur.DownloadLimitEnabled = gs.DownloadLimitEnabled
		cur.DownloadSpeedLimit = gs.DownloadSpeedLimit
		cur.TorrentSizeGB = gs.TorrentSizeGB
		cur.TorrentMinSizeGB = gs.TorrentMinSizeGB
		cur.MinFreeMinutes = gs.MinFreeMinutes
		cur.AutoStart = gs.AutoStart
		// 以下 4 字段：patch 优先（区分 omitted/explicit），否则维持旧全量赋值语义。
		if patch != nil {
			if patch.DefaultEnabled != nil {
				cur.DefaultEnabled = *patch.DefaultEnabled
			}
			if patch.RetainHours != nil {
				cur.RetainHours = *patch.RetainHours
			}
			if patch.MaxRetry != nil {
				cur.MaxRetry = *patch.MaxRetry
			}
			if patch.DefaultConcurrency != nil {
				cur.DefaultConcurrency = *patch.DefaultConcurrency
			}
			if patch.BrushDiskHeadroomGB != nil {
				cur.BrushDiskHeadroomGB = *patch.BrushDiskHeadroomGB
			}
		} else {
			cur.DefaultEnabled = gs.DefaultEnabled
			cur.RetainHours = gs.RetainHours
			cur.MaxRetry = gs.MaxRetry
			cur.DefaultConcurrency = gs.DefaultConcurrency
		}
		cur.CleanupEnabled = gs.CleanupEnabled
		cur.CleanupIntervalMin = gs.CleanupIntervalMin
		cur.CleanupScope = gs.CleanupScope
		cur.CleanupScopeTags = gs.CleanupScopeTags
		cur.CleanupRemoveData = gs.CleanupRemoveData
		cur.CleanupConditionMode = gs.CleanupConditionMode
		cur.CleanupMaxSeedTimeH = gs.CleanupMaxSeedTimeH
		cur.CleanupMinRatio = gs.CleanupMinRatio
		cur.CleanupMaxInactiveH = gs.CleanupMaxInactiveH
		cur.CleanupSlowSeedTimeH = gs.CleanupSlowSeedTimeH
		cur.CleanupSlowMaxRatio = gs.CleanupSlowMaxRatio
		cur.CleanupDelFreeExpired = gs.CleanupDelFreeExpired
		cur.CleanupDiskProtect = gs.CleanupDiskProtect
		cur.CleanupEmergency = gs.CleanupEmergency
		cur.CleanupMinDiskSpaceGB = gs.CleanupMinDiskSpaceGB
		cur.CleanupProtectDL = gs.CleanupProtectDL
		cur.CleanupProtectHR = gs.CleanupProtectHR
		cur.CleanupMinRetainH = gs.CleanupMinRetainH
		cur.CleanupProtectTags = gs.CleanupProtectTags
		// AutoDeleteOnFreeEnd 不再改：免费结束时删除还是暂停每条 RSS 自己选（v17），它留着升级前的值给旧版
		cur.FreeEndAdvanceMinutes = gs.FreeEndAdvanceMinutes
		cur.PeerRatioEnabled = gs.PeerRatioEnabled
		cur.PeerRatioMaxSL = gs.PeerRatioMaxSL
		// PeerRatioIntervalMin 不再改：竞争度跟着自动删种的检查间隔（v16）
		cur.PeerRatioRemoveData = gs.PeerRatioRemoveData
		cur.DefaultFilterMode = models.NormalizeFilterMode(gs.DefaultFilterMode)
		if err := db.Save(&cur).Error; err != nil {
			return err
		}
	} else {
		if patch != nil {
			applyGlobalPatchOnInsert(&gs, patch)
		}
		// 刷流额外保留空间只经 patch 写：gs 里带的值不算（和更新分支一致）
		headroom := models.DefaultBrushDiskHeadroomGB
		if patch != nil && patch.BrushDiskHeadroomGB != nil {
			headroom = *patch.BrushDiskHeadroomGB
		}
		gs.BrushDiskHeadroomGB = headroom
		if err := db.Create(&gs).Error; err != nil {
			return err
		}
		// 列有默认值 30：GORM 建行时零值会换成默认值，显式的 0 要再写一次
		if headroom == 0 {
			if err := db.Model(&gs).Update("brush_disk_headroom_gb", 0).Error; err != nil {
				return err
			}
		}
	}
	events.Publish(events.Event{Type: events.ConfigChanged, Version: time.Now().UnixNano(), Source: "global", At: time.Now()})
	return nil
}

// applyGlobalPatchOnInsert 在空 DB 首次保存（INSERT）时确保 4 个字段落合理默认：
// patch 显式提供（含 0）→ 用之；否则 → 用 models 默认（retain=24/maxRetry=3/concurrency=3），
// 避免 apiGlobal 漏传时把新行写成全 0（PA1）。
func applyGlobalPatchOnInsert(gs *models.SettingsGlobal, patch *GlobalSettingsPatch) {
	if patch.DefaultEnabled != nil {
		gs.DefaultEnabled = *patch.DefaultEnabled
	}
	if patch.RetainHours != nil {
		gs.RetainHours = *patch.RetainHours
	} else {
		gs.RetainHours = 24
	}
	if patch.MaxRetry != nil {
		gs.MaxRetry = *patch.MaxRetry
	} else {
		gs.MaxRetry = 3
	}
	if patch.DefaultConcurrency != nil {
		gs.DefaultConcurrency = *patch.DefaultConcurrency
	} else {
		gs.DefaultConcurrency = models.DefaultConcurrency
	}
}

func (s *ConfigStore) SaveQbit(qb models.QbitSettings) error {
	db := s.db.DB
	var q models.QbitSettings
	if err := db.First(&q).Error; err != nil {
		q = models.QbitSettings{}
	}
	q.Enabled = qb.Enabled
	q.URL = qb.URL
	q.User = qb.User
	q.Password = qb.Password
	if strings.TrimSpace(q.URL) == "" || strings.TrimSpace(q.User) == "" || strings.TrimSpace(q.Password) == "" {
		return errors.New("qBittorrent URL、用户名、密码均为必填")
	}
	if err := db.Save(&q).Error; err != nil {
		return err
	}
	events.Publish(events.Event{Type: events.ConfigChanged, Version: time.Now().UnixNano(), Source: "qbit", At: time.Now()})
	return nil
}

func (s *ConfigStore) GetQbitOnly() (models.QbitSettings, error) {
	db := s.db.DB
	var q models.QbitSettings
	if err := db.First(&q).Error; err == nil {
		return q, nil
	}
	return q, nil
}

func (s *ConfigStore) GetQbitSettings() (models.QbitSettings, error) {
	var q models.QbitSettings
	if err := s.db.DB.First(&q).Error; err != nil {
		return q, nil
	}
	return q, nil
}

func (s *ConfigStore) SaveQbitSettings(q models.QbitSettings) error {
	if strings.TrimSpace(q.URL) == "" || strings.TrimSpace(q.User) == "" || strings.TrimSpace(q.Password) == "" {
		return errors.New("qBittorrent URL、用户名、密码均为必填")
	}
	var cur models.QbitSettings
	db := s.db.DB
	if err := db.First(&cur).Error; err == nil {
		cur.Enabled = q.Enabled
		cur.URL = q.URL
		cur.User = q.User
		cur.Password = q.Password
		if err := db.Save(&cur).Error; err != nil {
			return err
		}
	} else {
		if err := db.Create(&q).Error; err != nil {
			return err
		}
	}
	events.Publish(events.Event{Type: events.ConfigChanged, Version: time.Now().UnixNano(), Source: "qbit", At: time.Now()})
	return nil
}

// SetSiteEnabled 只改站点的启用开关，认证方式、凭证、地址、限速和 RSS 都不动。
func (s *ConfigStore) SetSiteEnabled(site models.SiteGroup, enabled bool) error {
	var count int64
	if err := s.db.DB.Model(&models.SiteSetting{}).Where("name = ?", string(site)).Count(&count).Error; err != nil {
		return err
	}
	if count == 0 {
		return fmt.Errorf("站点 %s 不存在", site)
	}
	if err := s.db.DB.Model(&models.SiteSetting{}).Where("name = ?", string(site)).Update("enabled", enabled).Error; err != nil {
		return err
	}
	events.Publish(events.Event{Type: events.ConfigChanged, Version: time.Now().UnixNano(), Source: "sites", At: time.Now()})
	return nil
}

// UpsertSite 整体覆盖站点的认证信息：sc 里为空的认证方式、Cookie、API Key、地址和 Passkey 会清掉已存的值。
// 只想改启用开关时用 SetSiteEnabled。
func (s *ConfigStore) UpsertSite(site models.SiteGroup, sc models.SiteConfig) (uint, error) {
	db := s.db.DB
	var row models.SiteSetting
	if err := db.Where("name = ?", string(site)).First(&row).Error; err != nil {
		row = models.SiteSetting{Name: string(site)}
	}
	if sc.Enabled != nil {
		row.Enabled = *sc.Enabled
	}
	row.AuthMethod = sc.AuthMethod
	// Cookie 只以密文落库；旧的明文列不再写入，存量明文由 v11 迁移清除。
	row.Cookie = ""
	if strings.TrimSpace(sc.Cookie) == "" {
		row.CookieEncrypted = ""
	} else {
		cookieCipherText, err := s.encryptSiteCookie(site, sc.Cookie)
		if err != nil {
			return 0, err
		}
		row.CookieEncrypted = cookieCipherText
	}
	row.APIKey = sc.APIKey
	row.APIUrl = sc.APIUrl
	row.Passkey = sc.Passkey
	if err := db.Save(&row).Error; err != nil {
		return 0, err
	}
	return row.ID, nil
}

func (s *ConfigStore) ReplaceSiteRSS(siteID uint, rss []models.RSSConfig) error {
	db := s.db.DB
	if err := db.Where("site_id = ?", siteID).Delete(&models.RSSSubscription{}).Error; err != nil {
		return err
	}
	for _, r := range rss {
		row := models.RSSSubscription{
			SiteID:                  siteID,
			Name:                    r.Name,
			URL:                     r.URL,
			Category:                r.Category,
			Tag:                     r.Tag,
			IntervalMinutes:         r.IntervalMinutes,
			DownloaderID:            r.DownloaderID,
			FilterMode:              r.FilterMode,
			NotifyMode:              r.NotifyMode,
			NotifyConfIDs:           r.NotifyConfIDs,
			MaxNotificationsPerHour: r.MaxNotificationsPerHour,
		}
		if err := db.Create(&row).Error; err != nil {
			return err
		}
	}
	return nil
}

func (s *ConfigStore) EnsureAdmin(username, passwordHash string) error {
	db := s.db.DB
	var u models.AdminUser
	uname := strings.TrimSpace(username)
	if err := db.Where("username = ?", uname).First(&u).Error; err == nil {
		return nil
	}
	u.Username = uname
	u.PasswordHash = passwordHash
	return db.Create(&u).Error
}

func (s *ConfigStore) GetAdmin(username string) (*models.AdminUser, error) {
	var u models.AdminUser
	uname := strings.TrimSpace(username)
	if err := s.db.DB.Where("username = ?", uname).First(&u).Error; err != nil {
		return nil, err
	}
	return &u, nil
}

func (s *ConfigStore) UpdateAdmin(u *models.AdminUser) error {
	return s.db.DB.Save(u).Error
}

func (s *ConfigStore) UpdateAdminPassword(username, newHash string) error {
	var u models.AdminUser
	if err := s.db.DB.Where("username = ?", strings.TrimSpace(username)).First(&u).Error; err != nil {
		return err
	}
	u.PasswordHash = newHash
	return s.db.DB.Save(&u).Error
}

func (s *ConfigStore) AdminCount() (int64, error) {
	var users []models.AdminUser
	_ = s.db.DB.Select("username").Find(&users).Error
	names := make([]string, 0, len(users))
	for _, u := range users {
		names = append(names, u.Username)
	}
	sLogger().Infof("admin_users users=%v count=%d", names, len(users))
	var cnt int64
	err := s.db.DB.Model(&models.AdminUser{}).Count(&cnt).Error
	return cnt, err
}

// UpsertSiteWithRSS 原子性保存站点与 RSS，并进行严格校验。
// sc.RSS 是这个站点保存以后的全部 RSS：带着这个站点编号的原地更新（编号不变），编号为 0 或不是这个站点的新建，
// 库里有、sc.RSS 里没有的连同过滤规则关联一起删掉；同一个编号出现两次时报错，什么都不保存。
func (s *ConfigStore) UpsertSiteWithRSS(site models.SiteGroup, sc models.SiteConfig) error {
	// 严格校验：
	// 1) 认证方式必填且合法；
	// 2) 根据认证方式二选一且对应字段不为空（api_key 或 cookie），另一项必须为空；
	//    特殊：cookie_and_api_key 要 API Key，Cookie 可选（时魔、签到与只知道种子编号的下载用它）
	// 3) 对于非预置站点，API URL 必填；预置站点使用常量
	// 4) RSS 列表可以为空，但如果有则各项字段需合法。
	// 5) 首选地址为空或是站点定义里的地址之一（NormalizePreferredURL），整份覆盖：不带就回到默认。
	am := strings.ToLower(strings.TrimSpace(sc.AuthMethod))
	if am != "cookie" && am != "api_key" && am != "cookie_and_api_key" && am != "passkey" {
		return errors.New("认证方式必须为 'cookie'、'api_key'、'cookie_and_api_key' 或 'passkey'")
	}
	if err := validateHRUploadRatio(sc.HRUploadRatio); err != nil {
		return err
	}
	preferredURL, err := NormalizePreferredURL(string(site), sc.PreferredURL)
	if err != nil {
		return err
	}

	// 检查站点是否在注册表中（有默认 URL），注册表中的站点不需要用户提供 API URL
	registry := v2.GetGlobalSiteRegistry()
	meta, isRegistered := registry.Get(string(site))
	hasDefaultURL := isRegistered && meta.DefaultBaseURL != ""
	if !hasDefaultURL && strings.TrimSpace(sc.APIUrl) == "" {
		return errors.New("API 地址不能为空")
	}
	var existingSite models.SiteSetting
	hasStoredCookie := false
	if err := s.db.DB.Where("name = ?", string(site)).First(&existingSite).Error; err != nil {
		if !errors.Is(err, gorm.ErrRecordNotFound) {
			return err
		}
	} else {
		hasStoredCookie = strings.TrimSpace(existingSite.CookieEncrypted) != "" || strings.TrimSpace(existingSite.Cookie) != ""
		// 内置站点的地址由站点定义管理：界面只读，启动时 SyncSitesFromRegistry 按定义对齐。
		// 改成别的地址直接拒绝，免得写进去之后下次启动又悄悄恢复。
		if isRegistered && strings.TrimSpace(sc.APIUrl) != strings.TrimSpace(existingSite.APIUrl) {
			return errors.New("内置站点的地址由站点定义管理，不能修改")
		}
	}

	apiKeyEmpty := strings.TrimSpace(sc.APIKey) == ""
	cookieEmpty := strings.TrimSpace(sc.Cookie) == "" && !hasStoredCookie
	passkeyEmpty := strings.TrimSpace(sc.Passkey) == ""
	switch am {
	case "api_key":
		if apiKeyEmpty {
			return errors.New("API Key 不能为空")
		}
	case "cookie_and_api_key":
		if apiKeyEmpty {
			return errors.New("API Key 不能为空")
		}
	case "cookie":
		if cookieEmpty {
			return errors.New("Cookie 不能为空")
		}
		if !apiKeyEmpty {
			return errors.New("认证方式为 cookie 时 API Key 必须留空")
		}
	case "passkey":
		if passkeyEmpty {
			return errors.New("Passkey 不能为空")
		}
	}
	// RSS 列表允许为空，只在有内容时进行校验
	if len(sc.RSS) > 0 {
		// 已经存着的占位地址照样能保存（只改站点的别的设置时不卡住），新填的或改过的不行
		storedURL := map[uint]string{}
		if existingSite.ID != 0 {
			var rows []models.RSSSubscription
			if err := s.db.DB.Where("site_id = ?", existingSite.ID).Find(&rows).Error; err != nil {
				return err
			}
			for _, row := range rows {
				storedURL[row.ID] = row.URL
			}
		}
		for i, r := range sc.RSS {
			if stored, ok := storedURL[r.ID]; ok && r.ID != 0 && strings.TrimSpace(stored) == strings.TrimSpace(r.URL) {
				continue
			}
			if err := rssPlaceholderError(r.URL); err != nil {
				return fmt.Errorf("第 %d 条 RSS「%s」：%w", i+1, r.Name, err)
			}
		}
		// 检查重复 RSS URL
		urlSet := make(map[string]bool)
		for i, r := range sc.RSS {
			normalizedURL := strings.TrimSpace(strings.ToLower(r.URL))
			if urlSet[normalizedURL] {
				return fmt.Errorf("第 %d 条 RSS 的 URL 与之前的重复: %s", i+1, utils.SanitizeURL(r.URL))
			}
			urlSet[normalizedURL] = true
		}
		for i, r := range sc.RSS {
			if strings.TrimSpace(r.Name) == "" {
				return errors.New("第 " + fmt.Sprint(i+1) + " 条 RSS 的 name 不能为空")
			}
			if strings.TrimSpace(r.URL) == "" {
				return errors.New("第 " + fmt.Sprint(i+1) + " 条 RSS 的 url 不能为空")
			}
			// category 允许为空
			// Tag 允许为空，后端将使用父目录作为下载子路径
			if r.IntervalMinutes < models.MinIntervalMinutes {
				r.IntervalMinutes = models.MinIntervalMinutes
			}
			// DownloadSubPath 前端已移除，后端使用 Tag 作为子目录；允许为空
		}
	}
	// 事务保存站点与 RSS
	return s.db.WithTransaction(func(tx *gorm.DB) error {
		var row models.SiteSetting
		if err := tx.Where("name = ?", string(site)).First(&row).Error; err != nil {
			row = models.SiteSetting{Name: string(site), DisplayName: string(site), IsBuiltin: true}
		}
		if sc.Enabled != nil {
			row.Enabled = *sc.Enabled
		}
		row.AuthMethod = sc.AuthMethod
		// Cookie 只以密文落库；旧的明文列不再写入，存量明文由 v11 迁移清除。
		row.Cookie = ""
		if strings.TrimSpace(sc.Cookie) != "" {
			cookieCipherText, err := s.encryptSiteCookie(site, sc.Cookie)
			if err != nil {
				return err
			}
			row.CookieEncrypted = cookieCipherText
		}
		// 本次保存未携带 cookie：保留已存储的密文 cookie（含 api_key/passkey 站点），不因 auth_method 清除。
		row.APIKey = sc.APIKey
		row.APIUrl = sc.APIUrl
		row.Passkey = sc.Passkey
		row.UploadLimitKBs = sc.UploadLimitKBs
		row.DownloadLimitKBs = sc.DownloadLimitKBs
		row.SeedingCapacityGB = sc.SeedingCapacityGB
		// 旧客户端与仅保存凭据的调用不传判定方式，保留已有选择。
		if sc.HRMarkOnly != nil {
			row.HRMarkOnly = *sc.HRMarkOnly
		}
		row.HRSeedTimeH = max(sc.HRSeedTimeH, 0)
		row.HRUploadRatio = sc.HRUploadRatio
		row.PreferredURL = preferredURL
		if err := tx.Save(&row).Error; err != nil {
			return err
		}

		// 按编号原地更新 RSS，不删掉重建：暂存记录的所有者、通知里的按钮都按编号认 RSS，保存以后编号不能变。
		// 编号为 0 或不是这个站点的新建一行；库里有、这次没传的连同它的过滤规则关联一起删掉。
		var stored []models.RSSSubscription
		if err := tx.Where("site_id = ?", row.ID).Find(&stored).Error; err != nil {
			return err
		}
		storedByID := make(map[uint]*models.RSSSubscription, len(stored))
		for i := range stored {
			storedByID[stored[i].ID] = &stored[i]
		}
		passed := make(map[uint]bool, len(sc.RSS))
		for i, r := range sc.RSS {
			if r.ID == 0 {
				continue
			}
			if passed[r.ID] {
				return fmt.Errorf("第 %d 条 RSS 的编号与之前的重复: %d", i+1, r.ID)
			}
			passed[r.ID] = true
		}

		assocDB := models.NewRSSFilterAssociationDB(tx)

		for _, cur := range stored {
			if passed[cur.ID] {
				continue
			}
			if err := assocDB.DeleteByRSSID(cur.ID); err != nil {
				return err
			}
			if err := tx.Where("site_id = ? AND id = ?", row.ID, cur.ID).Delete(&models.RSSSubscription{}).Error; err != nil {
				return err
			}
		}

		for _, r := range sc.RSS {
			if r.IntervalMinutes < models.MinIntervalMinutes {
				r.IntervalMinutes = models.MinIntervalMinutes
			}
			// 免费结束时删除只在开着免费结束处理时有意义
			r.FreeEndDelete = r.PauseOnFreeEnd && r.FreeEndDelete
			if cur, ok := storedByID[r.ID]; ok {
				// 改的字段与新建时写的相同；示例标记沿用库里的
				cur.Name, cur.URL, cur.Category, cur.Tag = r.Name, r.URL, r.Category, r.Tag
				cur.IntervalMinutes, cur.DownloaderID, cur.DownloadPath = r.IntervalMinutes, r.DownloaderID, r.DownloadPath
				cur.PauseOnFreeEnd, cur.FreeEndDelete, cur.FilterMode = r.PauseOnFreeEnd, r.FreeEndDelete, r.FilterMode
				cur.NotifyMode, cur.NotifyConfIDs, cur.MaxNotificationsPerHour = r.NotifyMode, r.NotifyConfIDs, r.MaxNotificationsPerHour
				if err := tx.Save(cur).Error; err != nil {
					return err
				}
				// 过滤规则关联整体换成这次传的，空列表就清空
				if err := assocDB.SetFilterRulesForRSS(cur.ID, r.FilterRuleIDs); err != nil {
					return err
				}
				continue
			}
			rr := models.RSSSubscription{
				SiteID:                  row.ID,
				Name:                    r.Name,
				URL:                     r.URL,
				Category:                r.Category,
				Tag:                     r.Tag,
				IntervalMinutes:         r.IntervalMinutes,
				DownloaderID:            r.DownloaderID,
				DownloadPath:            r.DownloadPath,
				PauseOnFreeEnd:          r.PauseOnFreeEnd,
				FreeEndDelete:           r.FreeEndDelete,
				FilterMode:              r.FilterMode,
				NotifyMode:              r.NotifyMode,
				NotifyConfIDs:           r.NotifyConfIDs,
				MaxNotificationsPerHour: r.MaxNotificationsPerHour,
			}
			if err := tx.Create(&rr).Error; err != nil {
				return err
			}

			// 保存 RSS-Filter 关联
			if len(r.FilterRuleIDs) > 0 {
				if err := assocDB.SetFilterRulesForRSS(rr.ID, r.FilterRuleIDs); err != nil {
					return err
				}
			}
		}
		events.Publish(events.Event{Type: events.ConfigChanged, Version: time.Now().UnixNano(), Source: "sites", At: time.Now()})
		sLogger().Infof("[站点配置已更新] 站点=%s, 启用=%v, RSS数量=%d", site, row.Enabled, len(sc.RSS))
		return nil
	})
}

func (s *ConfigStore) AppendRSSToSite(siteName string, entry models.RSSConfig) (models.RSSConfig, error) {
	var created models.RSSConfig
	err := s.db.WithTransaction(func(tx *gorm.DB) error {
		var site models.SiteSetting
		if err := tx.Where("name = ?", siteName).First(&site).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return fmt.Errorf("站点不存在: %s", siteName)
			}
			return err
		}

		var rows []models.RSSSubscription
		if err := tx.Where("site_id = ?", site.ID).Find(&rows).Error; err != nil {
			return err
		}
		existing := make([]models.RSSConfig, 0, len(rows))
		for _, r := range rows {
			existing = append(existing, rssConfigOf(r))
		}

		normalized, err := validateAndNormalizeRSS(existing, entry)
		if err != nil {
			return err
		}
		if err := rssPlaceholderError(normalized.URL); err != nil {
			return err
		}
		if normalized.DownloaderID != nil {
			var downloader models.DownloaderSetting
			if err := tx.First(&downloader, *normalized.DownloaderID).Error; err != nil {
				if errors.Is(err, gorm.ErrRecordNotFound) {
					return fmt.Errorf("下载器不存在: %d", *normalized.DownloaderID)
				}
				return err
			}
		}

		rss := models.RSSSubscription{
			SiteID:                  site.ID,
			Name:                    normalized.Name,
			URL:                     normalized.URL,
			Category:                normalized.Category,
			Tag:                     normalized.Tag,
			IntervalMinutes:         normalized.IntervalMinutes,
			DownloaderID:            normalized.DownloaderID,
			DownloadPath:            normalized.DownloadPath,
			PauseOnFreeEnd:          normalized.PauseOnFreeEnd,
			FreeEndDelete:           normalized.FreeEndDelete,
			FilterMode:              normalized.FilterMode,
			NotifyMode:              normalized.NotifyMode,
			NotifyConfIDs:           normalized.NotifyConfIDs,
			MaxNotificationsPerHour: normalized.MaxNotificationsPerHour,
		}
		if err := tx.Create(&rss).Error; err != nil {
			return err
		}

		if len(normalized.FilterRuleIDs) > 0 {
			assocDB := models.NewRSSFilterAssociationDB(tx)
			if err := assocDB.SetFilterRulesForRSS(rss.ID, normalized.FilterRuleIDs); err != nil {
				return err
			}
		}

		created = normalized
		created.ID = rss.ID
		return nil
	})
	if err != nil {
		return models.RSSConfig{}, err
	}
	events.Publish(events.Event{Type: events.ConfigChanged, Version: time.Now().UnixNano(), Source: "sites", At: time.Now()})
	sLogger().Infof("[RSS订阅已追加] 站点=%s, RSS=%s", siteName, created.Name)
	return created, nil
}

// DeleteRSSFromSite 原子删除指定站点下的单条 RSS 订阅，并清理其过滤规则关联。
func (s *ConfigStore) DeleteRSSFromSite(siteName string, rssID uint) (models.RSSConfig, error) {
	var deleted models.RSSConfig
	err := s.db.WithTransaction(func(tx *gorm.DB) error {
		var site models.SiteSetting
		if err := tx.Where("name = ?", siteName).First(&site).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return fmt.Errorf("站点不存在: %s", siteName)
			}
			return err
		}

		var row models.RSSSubscription
		if err := tx.Where("site_id = ? AND id = ?", site.ID, rssID).First(&row).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return fmt.Errorf("RSS 订阅不存在: %d", rssID)
			}
			return err
		}

		assocDB := models.NewRSSFilterAssociationDB(tx)
		if err := assocDB.DeleteByRSSID(row.ID); err != nil {
			return err
		}
		if err := tx.Where("site_id = ? AND id = ?", site.ID, rssID).Delete(&models.RSSSubscription{}).Error; err != nil {
			return err
		}

		deleted = models.RSSConfig{ID: row.ID, Name: row.Name, URL: row.URL}
		return nil
	})
	if err != nil {
		return models.RSSConfig{}, err
	}
	events.Publish(events.Event{Type: events.ConfigChanged, Version: time.Now().UnixNano(), Source: "sites", At: time.Now()})
	sLogger().Infof("[RSS订阅已删除] 站点=%s, RSS=%s(ID=%d)", siteName, deleted.Name, deleted.ID)
	return deleted, nil
}

// ListRSSForSite 返回指定站点的所有 RSS 订阅。
func (s *ConfigStore) ListRSSForSite(siteName string) ([]models.RSSConfig, error) {
	sc, err := s.GetSiteConf(models.SiteGroup(siteName))
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, fmt.Errorf("站点不存在: %s", siteName)
		}
		return nil, err
	}
	return sc.RSS, nil
}

// DeleteSite 删除站点（预置站点禁止删除）。
//
// 判定看的是这一行的 IsBuiltin —— SyncSites 会把站点定义注册表里的每个站点都标上它
// （models/presets.go），所以这一条覆盖全部内置站点。原来只硬编码了三个名字
// （springsunday / hdsky / mteam），别的内置站点从任何入口调进来都会被真删掉，
// 连带它的 RSS 订阅一起没。前端各页的 is_builtin 拦截只是提示，服务端必须自己挡住。
func (s *ConfigStore) DeleteSite(name string) error {
	lower := strings.ToLower(name)
	// 这三个名字留着：SyncSites 还没跑过的库里 IsBuiltin 可能是 false，
	// 而它们无论如何都不能删。行上的 IsBuiltin 负责覆盖其余内置站点。
	if lower == "springsunday" || lower == "hdsky" || lower == "mteam" {
		return errors.New("预置站点不可删除")
	}
	err := s.db.WithTransaction(func(tx *gorm.DB) error {
		var site models.SiteSetting
		if err := tx.Where("name = ?", lower).First(&site).Error; err != nil {
			return err
		}
		if site.IsBuiltin {
			return errors.New("预置站点不可删除")
		}
		if err := tx.Where("site_id = ?", site.ID).Delete(&models.RSSSubscription{}).Error; err != nil {
			return err
		}
		if err := tx.Delete(&site).Error; err != nil {
			return err
		}
		return nil
	})
	if err != nil {
		return err
	}
	events.Publish(events.Event{Type: events.ConfigChanged, Version: time.Now().UnixNano(), Source: "sites", At: time.Now()})
	return nil
}

// 工具函数
// func minutesToDuration(m int32) (d time.Duration) { return time.Duration(m) * time.Minute }
func durationToMinutes(d time.Duration) int32 { return int32(d / time.Minute) }
func boolPtr(b bool) *bool                    { return &b }

// ReloadGlobal 从 DB 加载并刷新全局配置与目录缓存
// 已弃用：由各业务按需读取 DB 并更新目录缓存
// ListSites 从 DB 读取站点与 RSS 配置（不依赖 global.GlobalCfg）
// EnabledSiteNames 返回已启用站点名（小写）的集合。用户数据的增量、走势与每日战报只算这些站点，
// 与 /api/v2/userinfo/aggregated 口径一致。只读 name 与 enabled 两列：不经过 ListSites，
// 密钥缺失或 Cookie 解不开时照样能用。
func (s *ConfigStore) EnabledSiteNames() (map[string]bool, error) {
	var names []string
	if err := s.db.DB.Model(&models.SiteSetting{}).Where("enabled = ?", true).Pluck("name", &names).Error; err != nil {
		return nil, fmt.Errorf("读取已启用站点失败: %w", err)
	}
	out := make(map[string]bool, len(names))
	for _, n := range names {
		out[strings.ToLower(n)] = true
	}
	return out, nil
}

func (s *ConfigStore) ListSites() (map[models.SiteGroup]models.SiteConfig, error) {
	out := map[models.SiteGroup]models.SiteConfig{}
	var sites []models.SiteSetting
	if err := s.db.DB.Find(&sites).Error; err != nil {
		return nil, err
	}
	// 读不出过滤规则关联时照样列出站点（与 GetSiteConf 一样），只是 RSS 不带过滤规则编号：
	// 列表用在搜索、统计等很多地方，不能因为这一项整个读不出来
	rules, err := models.NewRSSFilterAssociationDB(s.db.DB).FilterRuleIDsByRSS()
	if err != nil {
		sLogger().Warnf("[站点列表] 读取 RSS 的过滤规则关联失败: %v", err)
	}
	for _, ss := range sites {
		sg := models.SiteGroup(strings.ToLower(ss.Name))
		cookie, err := s.cookiePlaintextForSite(ss)
		if err != nil {
			return nil, err
		}
		sc := siteConfigOf(ss, cookie)
		var rss []models.RSSSubscription
		if err := s.db.DB.Where("site_id = ?", ss.ID).Find(&rss).Error; err != nil {
			return nil, err
		}
		for _, r := range rss {
			cfg := rssConfigOf(r)
			// 带上过滤规则编号：站点列表上的启用开关把列表里的配置整站存回去，不带就会把关联清掉
			cfg.FilterRuleIDs = rules[r.ID]
			if cfg.FilterRuleIDs == nil {
				cfg.FilterRuleIDs = []uint{}
			}
			sc.RSS = append(sc.RSS, cfg)
		}
		// 注意：AuthMethod 和 APIUrl 已从数据库读取（由 SyncSites 初始化）
		out[sg] = sc
	}
	return out, nil
}

// GetSiteConf 获取指定站点配置
// SetSiteCookies 批量把 Cookie 写进站点并启用（CookieCloud 导入用），只改 Cookie 与启用两列，不动 RSS 等其他设置。
// 站点必须已经存在、用 Cookie 登录；同时要 API Key 的站点必须已经填了 API Key。在一个事务里写完，写进去了就只发布一次配置变更。
// 返回写不进去的站点和原因；数据库出错时返回错误，一个都不写。
func (s *ConfigStore) SetSiteCookies(ctx context.Context, cookies map[models.SiteGroup]string) (map[models.SiteGroup]error, error) {
	names := make([]string, 0, len(cookies))
	for sg := range cookies {
		names = append(names, string(sg))
	}
	sort.Strings(names)
	failed := map[models.SiteGroup]error{}
	written := 0
	err := s.db.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		for _, n := range names {
			sg := models.SiteGroup(n)
			if !v2.AllowsCookieSync(n) {
				failed[sg] = errors.New("这个站点的 Cookie 只能在站点设置中手动填写")
				continue
			}
			cookie := strings.TrimSpace(cookies[sg])
			if cookie == "" {
				failed[sg] = errors.New("Cookie 为空")
				continue
			}
			var row models.SiteSetting
			if err := tx.Where("name = ?", n).First(&row).Error; err != nil {
				if errors.Is(err, gorm.ErrRecordNotFound) {
					failed[sg] = errors.New("pt-tools 里没有这个站点")
					continue
				}
				return err
			}
			switch strings.ToLower(strings.TrimSpace(row.AuthMethod)) {
			case "cookie":
			case "cookie_and_api_key":
				if strings.TrimSpace(row.APIKey) == "" {
					failed[sg] = errors.New("这个站点还要 API Key，先在站点设置里填写")
					continue
				}
			default:
				failed[sg] = errors.New("这个站点不用 Cookie 登录")
				continue
			}
			enc, err := s.EncryptCookie(cookie)
			if err != nil {
				return fmt.Errorf("加密 Cookie 失败: %w", err)
			}
			if err := tx.Model(&models.SiteSetting{}).Where("id = ?", row.ID).
				Updates(map[string]any{"cookie_encrypted": enc, "cookie": "", "enabled": true}).Error; err != nil {
				return err
			}
			written++
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	if written > 0 {
		events.Publish(events.Event{Type: events.ConfigChanged, Version: time.Now().UnixNano(), Source: "sites", At: time.Now()})
		sLogger().Infof("[站点配置已更新] 批量写入 %d 个站点的 Cookie", written)
	}
	return failed, nil
}

// rssConfigOf 是库里一条 RSS 订阅的运行时配置（不含过滤规则关联，要的调用方自己读）。读站点配置的几处都用它，
// 整站保存把读出来的配置原样存回去时不会少字段。
func rssConfigOf(r models.RSSSubscription) models.RSSConfig {
	return models.RSSConfig{
		ID: r.ID, Name: r.Name, URL: r.URL, Category: r.Category, Tag: r.Tag, IntervalMinutes: r.IntervalMinutes,
		DownloaderID: r.DownloaderID, DownloadPath: r.DownloadPath, IsExample: r.IsExample,
		PauseOnFreeEnd: r.PauseOnFreeEnd, FreeEndDelete: r.FreeEndDelete, FilterMode: r.FilterMode,
		NotifyMode: r.NotifyMode, NotifyConfIDs: r.NotifyConfIDs, MaxNotificationsPerHour: r.MaxNotificationsPerHour,
	}
}

func (s *ConfigStore) GetSiteConf(name models.SiteGroup) (models.SiteConfig, error) {
	var ss models.SiteSetting
	if err := s.db.DB.Where("name = ?", string(name)).First(&ss).Error; err != nil {
		return models.SiteConfig{}, err
	}
	// 初始化 RSS 为空数组，确保 JSON 序列化时返回 [] 而不是 null
	cookie, err := s.cookiePlaintextForSite(ss)
	if err != nil {
		return models.SiteConfig{}, err
	}
	sc := siteConfigOf(ss, cookie)
	var rss []models.RSSSubscription
	if err := s.db.DB.Where("site_id = ?", ss.ID).Find(&rss).Error; err != nil {
		return models.SiteConfig{}, err
	}

	// 获取 RSS-Filter 关联
	assocDB := models.NewRSSFilterAssociationDB(s.db.DB)

	for _, r := range rss {
		rssCfg := rssConfigOf(r)

		// 获取关联的过滤规则 ID
		ruleIDs, err := assocDB.GetFilterRuleIDsForRSS(r.ID)
		if err == nil {
			rssCfg.FilterRuleIDs = ruleIDs
		}

		sc.RSS = append(sc.RSS, rssCfg)
	}
	// 注意：AuthMethod 和 APIUrl 已从数据库读取（由 SyncSites 初始化）
	return sc, nil
}

// SiteCookiePlaintext 按 ListSites 的同一规则取站点 Cookie 明文：有密文时解密，否则用旧版明文列。
// 只给可信边界（CloakBrowser 后备注入浏览器）用，不要写进响应或日志。
func (s *ConfigStore) SiteCookiePlaintext(site models.SiteSetting) (string, error) {
	return s.cookiePlaintextForSite(site)
}

func (s *ConfigStore) cookiePlaintextForSite(site models.SiteSetting) (string, error) {
	if strings.TrimSpace(site.CookieEncrypted) == "" {
		return site.Cookie, nil
	}
	plainCookie, err := s.DecryptCookie(site.CookieEncrypted)
	if err != nil {
		return "", err
	}
	return plainCookie, nil
}

// CloakConfigSnapshot is the in-memory view of CloakBrowser-Manager接入配置。
// 仅在 ConfigStore 内部及调用方使用；HTTP 层通过 web.api_cloak.go 暴露的响应类型
// 控制对外字段，token 永远不会以明文出现在 API 响应里。
type CloakConfigSnapshot struct {
	Endpoint  string
	HasToken  bool
	ProfileID string
}

// GetCloakConfig 返回 endpoint + 是否已设置 token。永远不返回 token 明文。
func (s *ConfigStore) GetCloakConfig() (CloakConfigSnapshot, error) {
	var row models.CloakSettings
	err := s.db.DB.First(&row).Error
	if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
		return CloakConfigSnapshot{}, err
	}
	return CloakConfigSnapshot{
		Endpoint:  row.Endpoint,
		HasToken:  strings.TrimSpace(row.TokenEncrypted) != "",
		ProfileID: row.ProfileID,
	}, nil
}

// GetCloakEndpoint 返回当前持久化的 endpoint，记录不存在时返回空字符串。
func (s *ConfigStore) GetCloakEndpoint() (string, error) {
	cfg, err := s.GetCloakConfig()
	if err != nil {
		return "", err
	}
	return cfg.Endpoint, nil
}

// GetCloakToken 解密并返回 token 明文。
// 仅 test-connection / driver 内部调用，绝不能写到任何 HTTP 响应或日志。
func (s *ConfigStore) GetCloakToken() (string, error) {
	var row models.CloakSettings
	if err := s.db.DB.First(&row).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return "", nil
		}
		return "", err
	}
	if strings.TrimSpace(row.TokenEncrypted) == "" {
		return "", nil
	}
	plain, err := s.DecryptCookie(row.TokenEncrypted)
	if err != nil {
		return "", err
	}
	return plain, nil
}

// SetCloakEndpoint 仅更新 endpoint 字段，不影响已存 token。
func (s *ConfigStore) SetCloakEndpoint(endpoint string) error {
	endpoint = strings.TrimSpace(endpoint)
	db := s.db.DB
	var row models.CloakSettings
	if err := db.First(&row).Error; err != nil {
		if !errors.Is(err, gorm.ErrRecordNotFound) {
			return err
		}
		row = models.CloakSettings{Endpoint: endpoint}
		return db.Create(&row).Error
	}
	row.Endpoint = endpoint
	return db.Save(&row).Error
}

// SetCloakToken 加密后落库；空字符串表示清除 token。
func (s *ConfigStore) SetCloakToken(plaintext string) error {
	db := s.db.DB
	var row models.CloakSettings
	if err := db.First(&row).Error; err != nil {
		if !errors.Is(err, gorm.ErrRecordNotFound) {
			return err
		}
		row = models.CloakSettings{}
		if strings.TrimSpace(plaintext) != "" {
			cipherText, encErr := s.EncryptCookie(plaintext)
			if encErr != nil {
				return encErr
			}
			row.TokenEncrypted = cipherText
		}
		return db.Create(&row).Error
	}
	if strings.TrimSpace(plaintext) == "" {
		row.TokenEncrypted = ""
	} else {
		cipherText, encErr := s.EncryptCookie(plaintext)
		if encErr != nil {
			return encErr
		}
		row.TokenEncrypted = cipherText
	}
	return db.Save(&row).Error
}

// SaveCloakConfig 在单次事务里同时更新 endpoint + token + profile ID；
// emptyToken=true 时显式清空 token，否则 plaintextToken=="" 表示保持不变（部分更新）。
// profileID 为 nil 表示保持不变，指向空串表示清除。
func (s *ConfigStore) SaveCloakConfig(endpoint, plaintextToken string, clearToken bool, profileID *string) error {
	endpoint = strings.TrimSpace(endpoint)
	return s.db.WithTransaction(func(tx *gorm.DB) error {
		var row models.CloakSettings
		err := tx.First(&row).Error
		isNew := false
		if err != nil {
			if !errors.Is(err, gorm.ErrRecordNotFound) {
				return err
			}
			isNew = true
			row = models.CloakSettings{}
		}
		row.Endpoint = endpoint
		switch {
		case clearToken:
			row.TokenEncrypted = ""
		case strings.TrimSpace(plaintextToken) != "":
			cipherText, encErr := s.EncryptCookie(plaintextToken)
			if encErr != nil {
				return encErr
			}
			row.TokenEncrypted = cipherText
		}
		if profileID != nil {
			row.ProfileID = strings.TrimSpace(*profileID)
		}
		if isNew {
			return tx.Create(&row).Error
		}
		return tx.Save(&row).Error
	})
}
