package web

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/sunerpy/pt-tools/global"
	"github.com/sunerpy/pt-tools/models"
	v2 "github.com/sunerpy/pt-tools/site/v2"
)

// userInfoSiteTimeout 是同步一个站点的用户信息最多多久：一页一页地取（定义里写了 RequestDelay 的站点）、一时的网络错误
// 与 Cloudflare 质询要重试，30 秒不够（2026-10-21 生产上 HDSky、SSD 一半的同步失败在这里）；线路慢时一页就要二三十秒，
// 60 秒也取不完 SSD 的几页（2026-10-22 生产上的登录探测）。到时候还没取完的页算没取到，用户名到手了照样保存取到的部分。
const userInfoSiteTimeout = 90 * time.Second

// UserInfoResponse represents user info API response
type UserInfoResponse struct {
	Site       string  `json:"site"`
	Username   string  `json:"username"`
	UserID     string  `json:"userId"`
	Uploaded   int64   `json:"uploaded"`
	Downloaded int64   `json:"downloaded"`
	Ratio      float64 `json:"ratio"`
	Bonus      float64 `json:"bonus"`
	Seeding    int     `json:"seeding"`
	Leeching   int     `json:"leeching"`
	Rank       string  `json:"rank"`
	JoinDate   int64   `json:"joinDate,omitempty"`
	LastAccess int64   `json:"lastAccess,omitempty"`
	LastUpdate int64   `json:"lastUpdate"`
	// Extended fields
	LevelName           string  `json:"levelName,omitempty"`
	LevelID             int     `json:"levelId,omitempty"`
	BonusPerHour        float64 `json:"bonusPerHour,omitempty"`
	SeedingBonus        float64 `json:"seedingBonus,omitempty"`
	SeedingBonusPerHour float64 `json:"seedingBonusPerHour,omitempty"`
	UnreadMessageCount  int     `json:"unreadMessageCount,omitempty"`
	TotalMessageCount   int     `json:"totalMessageCount,omitempty"`
	SeederCount         int     `json:"seederCount,omitempty"`
	SeederSize          int64   `json:"seederSize,omitempty"`
	LeecherCount        int     `json:"leecherCount,omitempty"`
	LeecherSize         int64   `json:"leecherSize,omitempty"`
	HnRUnsatisfied      int     `json:"hnrUnsatisfied,omitempty"`
	HnRPreWarning       int     `json:"hnrPreWarning,omitempty"`
	TrueUploaded        int64   `json:"trueUploaded,omitempty"`
	TrueDownloaded      int64   `json:"trueDownloaded,omitempty"`
	Uploads             int     `json:"uploads,omitempty"`
}

// AggregatedStatsResponse represents aggregated stats API response
type AggregatedStatsResponse struct {
	TotalUploaded   int64              `json:"totalUploaded"`
	TotalDownloaded int64              `json:"totalDownloaded"`
	AverageRatio    float64            `json:"averageRatio"`
	TotalSeeding    int                `json:"totalSeeding"`
	TotalLeeching   int                `json:"totalLeeching"`
	TotalBonus      float64            `json:"totalBonus"`
	SiteCount       int                `json:"siteCount"`
	LastUpdate      int64              `json:"lastUpdate"`
	PerSiteStats    []UserInfoResponse `json:"perSiteStats"`
	// Extended aggregated fields
	TotalBonusPerHour   float64 `json:"totalBonusPerHour,omitempty"`
	TotalSeedingBonus   float64 `json:"totalSeedingBonus,omitempty"`
	TotalUnreadMessages int     `json:"totalUnreadMessages,omitempty"`
	TotalSeederSize     int64   `json:"totalSeederSize,omitempty"`
	TotalLeecherSize    int64   `json:"totalLeecherSize,omitempty"`
}

// SyncRequest represents a sync request
type SyncRequest struct {
	Sites []string `json:"sites,omitempty"` // Empty means sync all
}

// SyncResponse represents a sync response
type SyncResponse struct {
	Success []string          `json:"success"`
	Failed  []SyncFailedEntry `json:"failed,omitempty"`
}

// SyncFailedEntry represents a failed sync entry
type SyncFailedEntry struct {
	Site  string `json:"site"`
	Error string `json:"error"`
}

// userInfoService is the global user info service instance
var userInfoService *v2.UserInfoService

// siteRegistry is the global site registry for creating site instances
var siteRegistry *v2.SiteRegistry

// InitUserInfoService initializes the global user info service
func InitUserInfoService(service *v2.UserInfoService) {
	userInfoService = service
}

// InitSiteRegistry initializes the global site registry
func InitSiteRegistry(registry *v2.SiteRegistry) {
	siteRegistry = registry
}

// GetUserInfoService returns the global user info service
func GetUserInfoService() *v2.UserInfoService {
	return userInfoService
}

// GetSiteRegistry returns the global site registry
func GetSiteRegistry() *v2.SiteRegistry {
	return siteRegistry
}

// 站点保存、凭据同步与用户信息刷新可能同时读到不同的配置。读库前取序号，
// 注册时忽略已被更新配置取代的结果。单站切换不必等另一次全量读取及 RSS 查询。
var siteRefresh = struct {
	sync.Mutex
	next   atomic.Uint64
	all    uint64
	single map[string]uint64
}{single: make(map[string]uint64)}

// refreshPreferredAddress 在响应前切换或注销站点，注册时不发站点请求。
// 并发保存的回调可能倒序到达，submitted 只用来选择先查哪些列，发布以库里为准。
func (s *Server) refreshPreferredAddress(group models.SiteGroup, submitted *string) {
	if userInfoService == nil || siteRegistry == nil {
		return
	}
	id := strings.ToLower(string(group))
	def, ok := v2.GetDefinitionRegistry().Get(id)
	if !ok || !def.AllowsPreferredURL() || len(def.URLs) < 2 {
		return
	}
	seq := siteRefresh.next.Add(1)
	// 预计地址不变时先核对已保存的开关和地址，避免每次编辑 RSS 都读取并解密凭据。
	current, _ := userInfoService.GetSite(id)
	if submitted == nil || siteRegistry.UsesBaseURL(current, *submitted) {
		address, enabled, err := s.store.SiteRegistrationAddress(group)
		if err != nil {
			global.GetSlogger().Warnf("[Site] 读取已保存的站点 %s 失败: %v", id, err)
			return
		}
		if applySiteRegistration(id, seq, address, enabled, nil) {
			return
		}
	}
	cfg, err := s.store.GetSiteForRegistration(group)
	if err != nil {
		global.GetSlogger().Warnf("[Site] 读取已保存的站点 %s 失败: %v", id, err)
		return
	}
	applySiteRegistration(id, seq, cfg.RequestBaseURL(), cfg.Enabled != nil && *cfg.Enabled, &cfg)
}

// applySiteRegistration 返回 false 时才需要读回凭据。地址未变也须记录序号，
// 以免切回 A 后仍有较早的 B 读回结果覆盖它。查库期间不持注册锁。
func applySiteRegistration(id string, seq uint64, address string, enabled bool, cfg *models.SiteConfig) bool {
	siteRefresh.Lock()
	defer siteRefresh.Unlock()
	if seq < siteRefresh.all || seq < siteRefresh.single[id] {
		return true
	}
	old, _ := userInfoService.GetSite(id)
	if !enabled {
		if old != nil || (searchOrchestrator != nil && searchOrchestrator.GetSite(id) != nil) {
			unregisterSite(id)
		}
	} else if !siteRegistry.UsesBaseURL(old, address) || (searchOrchestrator != nil && !siteRegistry.UsesBaseURL(searchOrchestrator.GetSite(id), address)) {
		if cfg == nil {
			return false
		}
		registerSite(id, *cfg)
	}
	siteRefresh.single[id] = seq
	return true
}

// RefreshSiteRegistrations refreshes site registrations based on current enabled sites.
// This should be called when site configurations change.
func RefreshSiteRegistrations(store interface {
	ListSites() (map[models.SiteGroup]models.SiteConfig, error)
},
) error {
	if userInfoService == nil || siteRegistry == nil {
		return nil
	}
	seq := siteRefresh.next.Add(1)
	sites, err := store.ListSites()
	if err != nil {
		return err
	}

	siteRefresh.Lock()
	defer siteRefresh.Unlock()
	if seq < siteRefresh.all {
		return nil
	}
	siteRefresh.all = seq
	// 两处注册都看。停用或已经从配置移除的站点，从两处一起注销。
	previous := map[string]bool{}
	for _, id := range userInfoService.ListSites() {
		previous[id] = true
	}
	if searchOrchestrator != nil {
		for _, id := range searchOrchestrator.ListSites() {
			previous[id] = true
		}
	}
	for group, cfg := range sites {
		id := string(group)
		if cfg.Enabled == nil || !*cfg.Enabled {
			continue
		}
		delete(previous, id)
		if siteRefresh.single[id] <= seq {
			registerSite(id, cfg)
		}
	}
	for id := range previous {
		if siteRefresh.single[id] <= seq {
			unregisterSite(id)
		}
	}
	return nil
}

// registerSite 重建实例以应用新的地址或凭据。新旧实例沿用同一搜索间隔，
// 不先注销，避免搜索排队中断、刚查过的站点立即再次发请求。
func registerSite(id string, cfg models.SiteConfig) {
	site, err := siteRegistry.CreateSite(id, v2.SiteCredentials{
		Cookie: cfg.Cookie, APIKey: cfg.APIKey, Passkey: cfg.Passkey,
	}, cfg.RequestBaseURL())
	if err != nil {
		global.GetSlogger().Warnf("[Site] 创建站点 %s 失败: %v", id, err)
		return
	}
	if old, ok := userInfoService.GetSite(id); ok {
		v2.CarrySearchPacing(old, site)
	} else {
		global.GetSlogger().Infof("[UserInfo] 站点 %s 已动态注册到 UserInfoService", id)
	}
	userInfoService.RegisterSite(site)
	if searchOrchestrator != nil {
		searchOrchestrator.RegisterSite(site)
	}
}

func unregisterSite(id string) {
	userInfoService.UnregisterSite(id)
	if searchOrchestrator != nil {
		searchOrchestrator.UnregisterSite(id)
	}
	global.GetSlogger().Infof("[Site] 站点 %s 已注销（停用或移除）", id)
}

// apiUserInfoAggregated handles GET /api/v2/userinfo/aggregated
func (s *Server) apiUserInfoAggregated(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}

	if userInfoService == nil {
		http.Error(w, "User info service not initialized", http.StatusServiceUnavailable)
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()

	stats, err := userInfoService.GetAggregated(ctx)
	if err != nil {
		global.GetSlogger().Errorf("[UserInfo] Failed to get aggregated stats: %v", err)
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	// 获取已启用的站点列表，只返回已启用站点的统计数据
	enabledSites := make(map[string]bool)
	if s.store != nil {
		sites, err := s.store.ListSites()
		if err == nil {
			for siteGroup, siteConfig := range sites {
				if siteConfig.Enabled != nil && *siteConfig.Enabled {
					enabledSites[strings.ToLower(string(siteGroup))] = true
				}
			}
		}
	}

	// 过滤只保留已启用站点的数据
	filteredStats := filterStatsByEnabledSites(stats, enabledSites)

	response := toAggregatedStatsResponse(filteredStats)
	writeJSON(w, response)
}

// apiUserInfoSites handles GET /api/v2/userinfo/sites
func (s *Server) apiUserInfoSites(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}

	if userInfoService == nil {
		http.Error(w, "User info service not initialized", http.StatusServiceUnavailable)
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()

	infos, err := userInfoService.GetAllUserInfo(ctx)
	if err != nil {
		global.GetSlogger().Errorf("[UserInfo] Failed to get all user info: %v", err)
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	responses := make([]UserInfoResponse, len(infos))
	for i, info := range infos {
		responses[i] = toUserInfoResponse(info)
	}

	writeJSON(w, responses)
}

// apiUserInfoSiteDetail handles GET/POST /api/v2/userinfo/sites/:site
func (s *Server) apiUserInfoSiteDetail(w http.ResponseWriter, r *http.Request) {
	// Extract site ID from path
	path := strings.TrimPrefix(r.URL.Path, "/api/v2/userinfo/sites/")
	siteID := strings.TrimSuffix(path, "/")

	if siteID == "" {
		http.Error(w, "Site ID required", http.StatusBadRequest)
		return
	}

	if userInfoService == nil {
		http.Error(w, "User info service not initialized", http.StatusServiceUnavailable)
		return
	}

	// 读缓存或库 30 秒足够；同步要去站点取，和同步全部一样是站点时限（userInfoSiteTimeout）
	timeout := 30 * time.Second
	if r.Method == http.MethodPost {
		timeout = userInfoSiteTimeout
	}
	ctx, cancel := context.WithTimeout(r.Context(), timeout)
	defer cancel()

	switch r.Method {
	case http.MethodGet:
		// Get user info for specific site
		info, err := userInfoService.GetUserInfo(ctx, siteID)
		if err != nil {
			global.GetSlogger().Errorf("[UserInfo] Failed to get user info for site %s: %v", siteID, err)
			http.Error(w, err.Error(), http.StatusNotFound)
			return
		}
		writeJSON(w, toUserInfoResponse(info))

	case http.MethodPost:
		// Refresh site registrations to ensure we have the latest credentials from database
		if s.store != nil {
			if err := RefreshSiteRegistrations(s.store); err != nil {
				global.GetSlogger().Warnf("[UserInfo] 刷新站点注册失败: %v", err)
			}
		}
		// Sync (fetch and save) user info for specific site
		info, err := userInfoService.FetchAndSave(ctx, siteID)
		if err != nil {
			global.GetSlogger().Errorf("[UserInfo] Failed to sync user info for site %s（%s）: %v", siteID, v2.FetchFailureReason(err), err)
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		global.GetSlogger().Infof("[UserInfo] Synced user info for site %s", siteID)
		writeJSON(w, toUserInfoResponse(info))

	case http.MethodDelete:
		// Delete user info for specific site
		if err := userInfoService.DeleteUserInfo(ctx, siteID); err != nil {
			global.GetSlogger().Errorf("[UserInfo] Failed to delete user info for site %s: %v", siteID, err)
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		global.GetSlogger().Infof("[UserInfo] Deleted user info for site %s", siteID)
		writeJSON(w, map[string]string{"status": "deleted"})

	default:
		w.WriteHeader(http.StatusMethodNotAllowed)
	}
}

// apiUserInfoSync handles POST /api/v2/userinfo/sync
func (s *Server) apiUserInfoSync(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}

	if userInfoService == nil {
		http.Error(w, "User info service not initialized", http.StatusServiceUnavailable)
		return
	}

	var req SyncRequest
	if r.ContentLength > 0 {
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
	}

	// Refresh site registrations to ensure we have the latest credentials from database
	if s.store != nil {
		if err := RefreshSiteRegistrations(s.store); err != nil {
			global.GetSlogger().Warnf("[UserInfo] 刷新站点注册失败: %v", err)
		}
	}

	ctx, cancel := context.WithTimeout(r.Context(), 4*time.Minute)
	defer cancel()

	var response SyncResponse

	if len(req.Sites) == 0 {
		// Sync all sites with concurrency control
		results, errors := userInfoService.FetchAndSaveAllWithConcurrency(ctx, 3, userInfoSiteTimeout)
		for _, info := range results {
			response.Success = append(response.Success, info.Site)
		}
		for _, syncErr := range errors {
			response.Failed = append(response.Failed, SyncFailedEntry{
				Site:  syncErr.Site,
				Error: syncErr.Error.Error(),
			})
		}
	} else {
		// Sync specific sites（每个站点的时限和同步全部时一样；失败一站一行，带原因分类）
		for _, siteID := range req.Sites {
			siteCtx, cancel := context.WithTimeout(ctx, userInfoSiteTimeout)
			_, err := userInfoService.FetchAndSave(siteCtx, siteID)
			cancel()
			if err != nil {
				global.GetSlogger().Warnf("[UserInfo] 同步 %s 的用户信息失败（%s）: %v", siteID, v2.FetchFailureReason(err), err)
				response.Failed = append(response.Failed, SyncFailedEntry{
					Site:  siteID,
					Error: err.Error(),
				})
			} else {
				response.Success = append(response.Success, siteID)
			}
		}
	}

	global.GetSlogger().Infof("[UserInfo] Sync completed: %d success, %d failed",
		len(response.Success), len(response.Failed))

	writeJSON(w, response)
}

// apiUserInfoRegisteredSites handles GET /api/v2/userinfo/registered
func (s *Server) apiUserInfoRegisteredSites(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}

	if userInfoService == nil {
		http.Error(w, "User info service not initialized", http.StatusServiceUnavailable)
		return
	}

	sites := userInfoService.ListSites()
	writeJSON(w, map[string][]string{"sites": sites})
}

// apiUserInfoClearCache handles POST /api/v2/userinfo/cache/clear
func (s *Server) apiUserInfoClearCache(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}

	if userInfoService == nil {
		http.Error(w, "User info service not initialized", http.StatusServiceUnavailable)
		return
	}

	userInfoService.ClearCache()
	global.GetSlogger().Info("[UserInfo] Cache cleared")
	writeJSON(w, map[string]string{"status": "ok"})
}

// Helper functions

func toUserInfoResponse(info v2.UserInfo) UserInfoResponse {
	return UserInfoResponse{
		Site:                info.Site,
		Username:            info.Username,
		UserID:              info.UserID,
		Uploaded:            info.Uploaded,
		Downloaded:          info.Downloaded,
		Ratio:               info.Ratio,
		Bonus:               info.Bonus,
		Seeding:             info.Seeding,
		Leeching:            info.Leeching,
		Rank:                info.Rank,
		JoinDate:            info.JoinDate,
		LastAccess:          info.LastAccess,
		LastUpdate:          info.LastUpdate,
		LevelName:           info.LevelName,
		LevelID:             info.LevelID,
		BonusPerHour:        info.BonusPerHour,
		SeedingBonus:        info.SeedingBonus,
		SeedingBonusPerHour: info.SeedingBonusPerHour,
		UnreadMessageCount:  info.UnreadMessageCount,
		TotalMessageCount:   info.TotalMessageCount,
		SeederCount:         info.SeederCount,
		SeederSize:          info.SeederSize,
		LeecherCount:        info.LeecherCount,
		LeecherSize:         info.LeecherSize,
		HnRUnsatisfied:      info.HnRUnsatisfied,
		HnRPreWarning:       info.HnRPreWarning,
		TrueUploaded:        info.TrueUploaded,
		TrueDownloaded:      info.TrueDownloaded,
		Uploads:             info.Uploads,
	}
}

func toAggregatedStatsResponse(stats v2.AggregatedStats) AggregatedStatsResponse {
	perSite := make([]UserInfoResponse, len(stats.PerSiteStats))
	for i, info := range stats.PerSiteStats {
		perSite[i] = toUserInfoResponse(info)
	}

	return AggregatedStatsResponse{
		TotalUploaded:       stats.TotalUploaded,
		TotalDownloaded:     stats.TotalDownloaded,
		AverageRatio:        stats.AverageRatio,
		TotalSeeding:        stats.TotalSeeding,
		TotalLeeching:       stats.TotalLeeching,
		TotalBonus:          stats.TotalBonus,
		SiteCount:           stats.SiteCount,
		LastUpdate:          stats.LastUpdate,
		PerSiteStats:        perSite,
		TotalBonusPerHour:   stats.TotalBonusPerHour,
		TotalSeedingBonus:   stats.TotalSeedingBonus,
		TotalUnreadMessages: stats.TotalUnreadMessages,
		TotalSeederSize:     stats.TotalSeederSize,
		TotalLeecherSize:    stats.TotalLeecherSize,
	}
}

// filterStatsByEnabledSites 过滤统计数据，只保留已启用站点的数据
func filterStatsByEnabledSites(stats v2.AggregatedStats, enabledSites map[string]bool) v2.AggregatedStats {
	// 过滤 PerSiteStats，只保留已启用的站点
	var filteredPerSite []v2.UserInfo
	for _, info := range stats.PerSiteStats {
		siteLower := strings.ToLower(info.Site)
		if enabledSites[siteLower] {
			filteredPerSite = append(filteredPerSite, info)
		}
	}

	// 重新计算聚合数据
	filtered := v2.AggregatedStats{
		LastUpdate:   stats.LastUpdate,
		PerSiteStats: filteredPerSite,
		SiteCount:    len(filteredPerSite),
	}

	var totalRatio float64
	var ratioCount int

	for _, info := range filteredPerSite {
		filtered.TotalUploaded += info.Uploaded
		filtered.TotalDownloaded += info.Downloaded
		filtered.TotalSeeding += info.Seeding
		filtered.TotalLeeching += info.Leeching
		filtered.TotalBonus += info.Bonus

		// Aggregate extended fields
		filtered.TotalBonusPerHour += info.BonusPerHour
		filtered.TotalSeedingBonus += info.SeedingBonus
		filtered.TotalUnreadMessages += info.UnreadMessageCount
		filtered.TotalSeederSize += info.SeederSize
		filtered.TotalLeecherSize += info.LeecherSize

		// Only count valid ratios for average
		if info.Ratio > 0 && info.Ratio < 1000 {
			totalRatio += info.Ratio
			ratioCount++
		}
	}

	if ratioCount > 0 {
		filtered.AverageRatio = totalRatio / float64(ratioCount)
	}

	return filtered
}
