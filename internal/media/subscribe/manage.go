package subscribe

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"unicode/utf8"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"github.com/sunerpy/pt-tools/internal/media/tmdb"
	"github.com/sunerpy/pt-tools/internal/schedule"
	"github.com/sunerpy/pt-tools/models"
)

// 设置的默认值与范围。
const (
	DefaultSearchIntervalHours = 12
	MinSearchIntervalHours     = 6
	maxSearchIntervalHours     = 168
	// maxUnlockAfterDays 是「等满几天改用别的版本」最多几天
	maxUnlockAfterDays = 90
)

// Settings 是订阅的设置。
type Settings struct {
	Enabled             bool     `json:"enabled"`
	SearchIntervalHours int      `json:"search_interval_hours"`
	SearchSkipSites     []string `json:"search_skip_sites"`
	DefaultProfileID    uint     `json:"default_profile_id"`
	DefaultDownloaderID uint     `json:"default_downloader_id"`
	NotifyChannels      []uint   `json:"notify_channels"`
	UpgradeOld          string   `json:"upgrade_old"`
	// TodayEnabled 为真时每天 TodayTime 把今天播出的集推送到 TodayChannels（空的用 NotifyChannels）
	TodayEnabled  bool   `json:"today_enabled"`
	TodayTime     string `json:"today_time"`
	TodayChannels []uint `json:"today_channels"`
	// SubdirEnabled 为真时下载时按条目建子目录：订阅推送的种子放进保存路径（没有时是下载器的默认保存路径）下按 SubdirTemplate
	// 起名的一级子目录（见 subdir.go）；SubdirTemplate 空着保存时按 DefaultSubdirTemplate
	SubdirEnabled  bool   `json:"subdir_enabled"`
	SubdirTemplate string `json:"subdir_template"`
	// AIReviewEnabled 为真时推送一个候选以前让 AI 助手的模型复核是不是要的条目（见 review.go）；AIReviewScope 是
	// ReviewByName（只复核按名字对上的，默认）或 ReviewAll
	AIReviewEnabled bool   `json:"ai_review_enabled"`
	AIReviewScope   string `json:"ai_review_scope"`
	// UnlockAfterDays 是追剧开着版本锁时，一集等锁住的版本满几天以后改用别的版本（见 autoUnlock）；0 是一直等
	UnlockAfterDays int `json:"unlock_after_days"`
}

func decodeIDs(raw string) []uint {
	var out []uint
	if raw != "" {
		_ = json.Unmarshal([]byte(raw), &out)
	}
	return out
}

func encodeIDs(v []uint) string {
	if len(v) == 0 {
		return ""
	}
	b, _ := json.Marshal(v)
	return string(b)
}

func (s *Service) loadSettings(ctx context.Context) (models.MediaSubscribeSetting, error) {
	var row models.MediaSubscribeSetting
	if err := s.cfg.DB.WithContext(ctx).Where("id = ?", 1).Limit(1).Find(&row).Error; err != nil {
		return row, fmt.Errorf("读取订阅设置失败: %w", err)
	}
	return row, nil
}

// Settings 读订阅设置（没有保存过时是默认值）。
func (s *Service) Settings(ctx context.Context) (Settings, error) {
	row, err := s.loadSettings(ctx)
	if err != nil {
		return Settings{}, err
	}
	out := Settings{
		Enabled: row.Enabled, SearchIntervalHours: row.SearchIntervalHours, SearchSkipSites: orEmpty(decodeList(row.SearchSkipSites)),
		DefaultProfileID: row.DefaultProfileID, DefaultDownloaderID: row.DefaultDownloaderID,
		NotifyChannels: orEmpty(decodeIDs(row.NotifyChannels)), UpgradeOld: row.UpgradeOld,
		TodayEnabled: row.TodayEnabled, TodayTime: row.TodayTime, TodayChannels: orEmpty(decodeIDs(row.TodayChannels)),
		SubdirEnabled: row.SubdirEnabled, SubdirTemplate: row.SubdirTemplate,
		AIReviewEnabled: row.AIReviewEnabled, AIReviewScope: row.AIReviewScope, UnlockAfterDays: row.UnlockAfterDays,
	}
	if out.AIReviewScope == "" {
		out.AIReviewScope = ReviewByName
	}
	if out.SubdirTemplate == "" {
		out.SubdirTemplate = DefaultSubdirTemplate
	}
	if out.TodayTime == "" {
		out.TodayTime = defaultTodayTime
	}
	if out.SearchIntervalHours <= 0 {
		out.SearchIntervalHours = DefaultSearchIntervalHours
	}
	if out.UpgradeOld == "" {
		out.UpgradeOld = models.MediaUpgradeKeep
	}
	return out, nil
}

// SaveSettings 保存订阅设置。
func (s *Service) SaveSettings(ctx context.Context, in Settings) (Settings, error) {
	if in.SearchIntervalHours == 0 {
		in.SearchIntervalHours = DefaultSearchIntervalHours
	}
	if in.SearchIntervalHours < MinSearchIntervalHours || in.SearchIntervalHours > maxSearchIntervalHours {
		return Settings{}, fmt.Errorf("%w: 主动搜索的间隔要在 %d 到 %d 小时之间", ErrInvalid, MinSearchIntervalHours, maxSearchIntervalHours)
	}
	switch in.UpgradeOld {
	case "", models.MediaUpgradeKeep, models.MediaUpgradeDelete:
	default:
		return Settings{}, fmt.Errorf("%w: 洗版以后的旧种子要选继续做种或删除", ErrInvalid)
	}
	sites, err := cleanSites(in.SearchSkipSites)
	if err != nil {
		return Settings{}, err
	}
	if in.DefaultProfileID != 0 {
		if _, perr := s.profileRow(ctx, in.DefaultProfileID); perr != nil {
			return Settings{}, fmt.Errorf("%w: 默认的质量档案不存在", ErrInvalid)
		}
	}
	if in.UnlockAfterDays < 0 || in.UnlockAfterDays > maxUnlockAfterDays {
		return Settings{}, fmt.Errorf("%w: 等满几天改用别的版本要在 0 到 %d 天之间（0 是一直等）", ErrInvalid, maxUnlockAfterDays)
	}
	if len(in.NotifyChannels) > 20 || len(in.TodayChannels) > 20 {
		return Settings{}, fmt.Errorf("%w: 通知通道最多 20 个", ErrInvalid)
	}
	if in.TodayTime == "" {
		in.TodayTime = defaultTodayTime
	}
	h, m, cerr := schedule.Clock(in.TodayTime)
	if cerr != nil {
		return Settings{}, fmt.Errorf("%w: 今日更新的推送时刻要写成 HH:MM（例如 09:00）", ErrInvalid)
	}
	tpl, err := cleanSubdirTemplate(in.SubdirTemplate)
	if err != nil {
		return Settings{}, err
	}
	switch in.AIReviewScope {
	case "":
		in.AIReviewScope = ReviewByName
	case ReviewByName, ReviewAll:
	default:
		return Settings{}, fmt.Errorf("%w: AI 复核的范围要选只复核按名字对上的或全部", ErrInvalid)
	}
	row := models.MediaSubscribeSetting{
		ID: 1, Enabled: in.Enabled, SearchIntervalHours: in.SearchIntervalHours, SearchSkipSites: encodeList(sites),
		DefaultProfileID: in.DefaultProfileID, DefaultDownloaderID: in.DefaultDownloaderID,
		NotifyChannels: encodeIDs(in.NotifyChannels), UpgradeOld: in.UpgradeOld,
		TodayEnabled: in.TodayEnabled, TodayTime: fmt.Sprintf("%02d:%02d", h, m), TodayChannels: encodeIDs(in.TodayChannels),
		SubdirEnabled: in.SubdirEnabled, SubdirTemplate: tpl,
		AIReviewEnabled: in.AIReviewEnabled, AIReviewScope: in.AIReviewScope, UnlockAfterDays: in.UnlockAfterDays,
		UpdatedAt: s.cfg.Now(),
	}
	save := clause.OnConflict{
		Columns: []clause.Column{{Name: "id"}},
		DoUpdates: clause.AssignmentColumns([]string{
			"enabled", "search_interval_hours", "search_skip_sites", "default_profile_id", "default_downloader_id", "notify_channels", "upgrade_old",
			"today_enabled", "today_time", "today_channels", "subdir_enabled", "subdir_template", "ai_review_enabled", "ai_review_scope",
			"unlock_after_days", "updated_at",
		}),
	}
	if err := s.cfg.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Clauses(save).Create(&row).Error; err != nil {
			return err
		}
		if !in.Enabled {
			return resetMissing(tx, 0)
		}
		return nil
	}); err != nil {
		return Settings{}, fmt.Errorf("保存订阅设置失败: %w", err)
	}
	return s.Settings(ctx)
}

// cleanSites 规整站点名列表：去空白、去重，最多 200 个。
func cleanSites(in []string) ([]string, error) {
	var out []string
	for _, v := range in {
		v = strings.TrimSpace(v)
		if v == "" || slices.Contains(out, v) {
			continue
		}
		if len(v) > 64 {
			return nil, fmt.Errorf("%w: 站点名太长", ErrInvalid)
		}
		out = append(out, v)
	}
	if len(out) > 200 {
		return nil, fmt.Errorf("%w: 站点最多 200 个", ErrInvalid)
	}
	return out, nil
}

// ---- 质量档案 ----

// ProfileInput 是新建或修改质量档案的内容。
type ProfileInput struct {
	Name        string   `json:"name"`
	Resolutions []string `json:"resolutions"`
	Sources     []string `json:"sources"`
	Codecs      []string `json:"codecs"`
	Remux       string   `json:"remux"`
	HDR         string   `json:"hdr"`
	ChineseSubs string   `json:"chinese_subs"`
	Free        string   `json:"free"`
	DolbyVision string   `json:"dolby_vision"`
	Groups      []string `json:"groups"`
	MinSizeGB   float64  `json:"min_size_gb"`
	MaxSizeGB   float64  `json:"max_size_gb"`
	MinSeeders  int      `json:"min_seeders"`
	ExcludeHR   bool     `json:"exclude_hr"`
}

// pick 检查列表里的值都在可选值里，按给的顺序去重。
func pick(name string, in, allowed []string) ([]string, error) {
	var out []string
	for _, v := range in {
		i := slices.IndexFunc(allowed, func(a string) bool { return strings.EqualFold(a, strings.TrimSpace(v)) })
		if i < 0 {
			return nil, fmt.Errorf("%w: %s里没有 %q", ErrInvalid, name, v)
		}
		if !slices.Contains(out, allowed[i]) {
			out = append(out, allowed[i])
		}
	}
	return out, nil
}

func checkPref(name, v string, avoid bool) error {
	switch v {
	case "", models.MediaPrefPrefer, models.MediaPrefRequire:
		return nil
	case models.MediaPrefAvoid:
		if avoid {
			return nil
		}
	}
	return fmt.Errorf("%w: %s要选不限、优先或必须有%s", ErrInvalid, name, map[bool]string{true: "、不要", false: ""}[avoid])
}

func (in ProfileInput) row() (models.MediaQualityProfile, error) {
	name := strings.TrimSpace(in.Name)
	if name == "" || utf8.RuneCountInString(name) > 64 {
		return models.MediaQualityProfile{}, fmt.Errorf("%w: 名字要填，最多 64 个字", ErrInvalid)
	}
	res, err := pick("分辨率", in.Resolutions, Resolutions)
	if err != nil {
		return models.MediaQualityProfile{}, err
	}
	src, err := pick("来源", in.Sources, Sources)
	if err != nil {
		return models.MediaQualityProfile{}, err
	}
	codecs, err := pick("编码", in.Codecs, Codecs)
	if err != nil {
		return models.MediaQualityProfile{}, err
	}
	for _, c := range []struct {
		name, v string
		avoid   bool
	}{{"Remux", in.Remux, true}, {"HDR", in.HDR, true}, {"中字", in.ChineseSubs, false}, {"免费", in.Free, false}} {
		if err := checkPref(c.name, c.v, c.avoid); err != nil {
			return models.MediaQualityProfile{}, err
		}
	}
	switch in.DolbyVision {
	case "", models.MediaDVNoP5, models.MediaPrefAvoid:
	default:
		return models.MediaQualityProfile{}, fmt.Errorf("%w: 杜比视界要选不限、不要只有杜比视界的（P5）或不要杜比视界", ErrInvalid)
	}
	var groups []string
	for _, g := range in.Groups {
		g = strings.TrimSpace(g)
		if g == "" || slices.ContainsFunc(groups, func(x string) bool { return strings.EqualFold(x, g) }) {
			continue
		}
		if utf8.RuneCountInString(g) > 64 {
			return models.MediaQualityProfile{}, fmt.Errorf("%w: 制作组名字太长", ErrInvalid)
		}
		groups = append(groups, g)
	}
	if len(groups) > 50 {
		return models.MediaQualityProfile{}, fmt.Errorf("%w: 制作组最多 50 个", ErrInvalid)
	}
	if in.MinSizeGB < 0 || in.MaxSizeGB < 0 || in.MaxSizeGB > 10000 || (in.MaxSizeGB > 0 && in.MinSizeGB > in.MaxSizeGB) {
		return models.MediaQualityProfile{}, fmt.Errorf("%w: 体积区间不对", ErrInvalid)
	}
	if in.MinSeeders < 0 || in.MinSeeders > 100000 {
		return models.MediaQualityProfile{}, fmt.Errorf("%w: 最少做种数不对", ErrInvalid)
	}
	return models.MediaQualityProfile{
		Name: name, Resolutions: encodeList(res), Sources: encodeList(src), Codecs: encodeList(codecs),
		Remux: in.Remux, HDR: in.HDR, ChineseSubs: in.ChineseSubs, Free: in.Free, DolbyVision: in.DolbyVision, Groups: encodeList(groups),
		MinSizeGB: in.MinSizeGB, MaxSizeGB: in.MaxSizeGB, MinSeeders: in.MinSeeders, ExcludeHR: in.ExcludeHR,
	}, nil
}

func (s *Service) profileRow(ctx context.Context, id uint) (models.MediaQualityProfile, error) {
	var row models.MediaQualityProfile
	if err := s.cfg.DB.WithContext(ctx).Where("id = ?", id).Limit(1).Find(&row).Error; err != nil {
		return row, fmt.Errorf("读取质量档案失败: %w", err)
	}
	if row.ID == 0 {
		return row, ErrNotFound
	}
	return row, nil
}

// Profiles 列出质量档案。
func (s *Service) Profiles(ctx context.Context) ([]Profile, error) {
	var rows []models.MediaQualityProfile
	if err := s.cfg.DB.WithContext(ctx).Order("id").Find(&rows).Error; err != nil {
		return nil, fmt.Errorf("读取质量档案失败: %w", err)
	}
	out := make([]Profile, 0, len(rows))
	for _, r := range rows {
		out = append(out, profileOf(r))
	}
	return out, nil
}

// SaveProfile 新建（id 为 0）或修改质量档案。
func (s *Service) SaveProfile(ctx context.Context, id uint, in ProfileInput) (Profile, error) {
	row, err := in.row()
	if err != nil {
		return Profile{}, err
	}
	var dup int64
	if err = s.cfg.DB.WithContext(ctx).Model(&models.MediaQualityProfile{}).Where("name = ? AND id <> ?", row.Name, id).Count(&dup).Error; err != nil {
		return Profile{}, fmt.Errorf("读取质量档案失败: %w", err)
	}
	if dup > 0 {
		return Profile{}, fmt.Errorf("%w: 已经有叫「%s」的质量档案", ErrInvalid, row.Name)
	}
	now := s.cfg.Now()
	row.UpdatedAt = now
	if id == 0 {
		row.CreatedAt = now
		if err = s.cfg.DB.WithContext(ctx).Create(&row).Error; err != nil {
			return Profile{}, fmt.Errorf("保存质量档案失败: %w", err)
		}
		return profileOf(row), nil
	}
	old, err := s.profileRow(ctx, id)
	if err != nil {
		return Profile{}, err
	}
	row.ID, row.CreatedAt = old.ID, old.CreatedAt
	if err := s.cfg.DB.WithContext(ctx).Select("*").Omit("created_at").Save(&row).Error; err != nil {
		return Profile{}, fmt.Errorf("保存质量档案失败: %w", err)
	}
	return profileOf(row), nil
}

// DeleteProfile 删除质量档案：还有订阅、豆瓣来源在用或是默认档案时不删。
func (s *Service) DeleteProfile(ctx context.Context, id uint) error {
	if _, err := s.profileRow(ctx, id); err != nil {
		return err
	}
	var subs, sources int64
	if err := s.cfg.DB.WithContext(ctx).Model(&models.MediaSubscription{}).Where("profile_id = ?", id).Count(&subs).Error; err != nil {
		return fmt.Errorf("读取订阅失败: %w", err)
	}
	if err := s.cfg.DB.WithContext(ctx).Model(&models.MediaDoubanSource{}).Where("profile_id = ?", id).Count(&sources).Error; err != nil {
		return fmt.Errorf("读取豆瓣来源失败: %w", err)
	}
	set, err := s.Settings(ctx)
	if err != nil {
		return err
	}
	switch {
	case subs > 0:
		return fmt.Errorf("%w: 还有 %d 个订阅在用这个档案", ErrInvalid, subs)
	case sources > 0:
		return fmt.Errorf("%w: 还有 %d 个豆瓣来源在用这个档案", ErrInvalid, sources)
	case set.DefaultProfileID == id:
		return fmt.Errorf("%w: 这是默认的质量档案，先在设置里换一个", ErrInvalid)
	}
	if err := s.cfg.DB.WithContext(ctx).Delete(&models.MediaQualityProfile{}, id).Error; err != nil {
		return fmt.Errorf("删除质量档案失败: %w", err)
	}
	return nil
}

// profileFor 是订阅用的档案：订阅自己的，没有时用设置里的默认档案，都没有时不限（按分辨率与来源从好到差比）。
func (s *Service) profileFor(ctx context.Context, sub *models.MediaSubscription, set Settings) Profile {
	for _, id := range []uint{sub.ProfileID, set.DefaultProfileID} {
		if id == 0 {
			continue
		}
		if row, err := s.profileRow(ctx, id); err == nil {
			return profileOf(row)
		}
	}
	return Profile{}
}

// ---- 订阅 ----

// SubscriptionInput 是新建或修改订阅的内容。新建时要条目（类型、TMDB 编号；剧集的季可以省略或为 0，取最新一季）；
// 修改时这几项不能改。
type SubscriptionInput struct {
	MediaType    string   `json:"media_type"`
	TMDBID       int      `json:"tmdb_id"`
	Season       int      `json:"season"`
	ProfileID    uint     `json:"profile_id"`
	Sites        []string `json:"sites"`
	DownloaderID uint     `json:"downloader_id"`
	Category     string   `json:"category"`
	Tags         string   `json:"tags"`
	SavePath     string   `json:"save_path"`
	Upgrade      bool     `json:"upgrade"`
	// Pending 为真时建成待确认
	Pending bool `json:"pending"`
	// Paused 为真时建成暂停（Servarr 兼容入口：Seerr 加了不监控的条目）；只在新建时用，接口不收
	Paused bool `json:"-"`
	// Deferred 为真时建好以后不马上搜，下次搜索按定时排（Servarr 兼容入口：Seerr 设了不自动搜索）；只在新建时用，接口不收
	Deferred bool `json:"-"`
	// IncludeKeywords、ExcludeKeywords 是标题的包含词与排除词（见 models.MediaSubscription）：不传时新建为空、修改时不变
	IncludeKeywords *string `json:"include_keywords,omitempty"`
	ExcludeKeywords *string `json:"exclude_keywords,omitempty"`

	// 以下是追剧的设置：不传时新建用默认值（见 FollowDefaults），修改时不变。

	// Schedule 是主动搜索的定时（kind 为空沿用全局间隔）
	Schedule *Schedule `json:"schedule,omitempty"`
	// LockVersion 是版本锁；LockGroup、LockResolution 改锁住的版本（改完都是空串是清掉：不再按库里已有的文件定，
	// 下一个推送成功的版本成为新锁）
	LockVersion    *bool   `json:"lock_version,omitempty"`
	LockGroup      *string `json:"lock_group,omitempty"`
	LockResolution *string `json:"lock_resolution,omitempty"`
	// StartEpisode 是从第几集开始追（0 与 1 是整季）
	StartEpisode     *int  `json:"start_episode,omitempty"`
	FollowNextSeason *bool `json:"follow_next_season,omitempty"`
	// LibraryID 是整理进哪个媒体库（0 按类型自动选）
	LibraryID *uint `json:"library_id,omitempty"`
	// TotalEpisodes 是手动填的这一季的集数：大于 0 时以它为准，0 改回按 TMDB
	TotalEpisodes *int `json:"total_episodes,omitempty"`
	// EpisodeGroupID 是种子按 TMDB 的哪个剧集组写季集（见 models.MediaSubscription）：空串是不用剧集组，要是这部剧的剧集组
	EpisodeGroupID *string `json:"episode_group_id,omitempty"`
	// FromTorrent 是「从这个种子开始追」：只在新建时用
	FromTorrent *FromTorrent `json:"from_torrent,omitempty"`
}

// FromTorrent 是一键追剧时选中的站点上的种子。Title 可选，只在搜索缓存里找不到这个种子时用作在这个站点搜索的关键字，
// 不参与任何判断（编号要完全相同）。
type FromTorrent struct {
	Site      string `json:"site"`
	TorrentID string `json:"torrent_id"`
	Title     string `json:"title,omitempty"`
}

// FollowDefaults 是新建追剧的默认设置：剧集没有指定时按播出时间搜索、开着版本锁（同组同分辨率）。电影不变。
// 网页、App API 与 ChatOps 的 /follow 新建时用它；豆瓣想看与 /sub 建的保持原来的行为。
func FollowDefaults(in *SubscriptionInput) {
	if in.MediaType != models.MediaKindTV {
		return
	}
	if in.Schedule == nil {
		in.Schedule = &Schedule{Kind: models.MediaScheduleAirtime}
	}
	if in.LockVersion == nil {
		on := true
		in.LockVersion = &on
	}
}

// maxEpisodes 是一季最多几集（起始集与手动集数的上限）。
const maxEpisodes = 2000

// SubscriptionView 是订阅加上进度与已下载的种子数。
type SubscriptionView struct {
	models.MediaSubscription
	Sites    []string  `json:"sites"`
	Schedule Schedule  `json:"schedule"`
	Progress *Progress `json:"progress,omitempty"`
	Torrents int       `json:"torrents"`
	// SeenVersions 是最近一次搜索找到的、能补上缺的集的版本（剧集；没搜过时没有）
	SeenVersions *SeenVersions `json:"seen_versions,omitempty"`
}

func viewOf(row models.MediaSubscription) SubscriptionView {
	return SubscriptionView{
		MediaSubscription: row, Sites: orEmpty(decodeList(row.Sites)), Schedule: scheduleOf(&row),
		SeenVersions: seenVersionsView(&row),
	}
}

// SubscriptionDetail 是订阅详情：订阅、进度与下载过的种子。
type SubscriptionDetail struct {
	SubscriptionView
	// TorrentList 是下载过的种子，带上每个文件整理、刮削得怎样（见 torrents.go）
	TorrentList []TorrentView `json:"torrent_list"`
	// Forecast 是按前几集的发布时间算的预测（按播出时间搜索的追剧，攒够了样本时才有，见 forecast.go）
	Forecast []ForecastView `json:"forecast,omitempty"`
}

func (in SubscriptionInput) check(s *Service, ctx context.Context) error {
	if in.ProfileID != 0 {
		if _, err := s.profileRow(ctx, in.ProfileID); err != nil {
			return fmt.Errorf("%w: 质量档案不存在", ErrInvalid)
		}
	}
	for _, v := range []struct{ name, v string }{{"分类", in.Category}, {"标签", in.Tags}} {
		if utf8.RuneCountInString(v.v) > 128 {
			return fmt.Errorf("%w: %s太长", ErrInvalid, v.name)
		}
	}
	if len(in.SavePath) > 1024 {
		return fmt.Errorf("%w: 保存目录太长", ErrInvalid)
	}
	for _, v := range []struct {
		name string
		v    *string
	}{{"标题包含", in.IncludeKeywords}, {"标题排除", in.ExcludeKeywords}} {
		if v.v != nil && len(strings.TrimSpace(*v.v)) > maxKeywordsLen {
			return fmt.Errorf("%w: %s的关键词太长", ErrInvalid, v.name)
		}
	}
	if in.StartEpisode != nil && (*in.StartEpisode < 0 || *in.StartEpisode > maxEpisodes) {
		return fmt.Errorf("%w: 起始集要在 0 到 %d 之间", ErrInvalid, maxEpisodes)
	}
	if in.TotalEpisodes != nil && (*in.TotalEpisodes < 0 || *in.TotalEpisodes > maxEpisodes) {
		return fmt.Errorf("%w: 集数要在 0 到 %d 之间", ErrInvalid, maxEpisodes)
	}
	if (in.LockGroup != nil && utf8.RuneCountInString(*in.LockGroup) > 64) || (in.LockResolution != nil && len(*in.LockResolution) > 16) {
		return fmt.Errorf("%w: 锁住的版本太长", ErrInvalid)
	}
	if in.EpisodeGroupID != nil && strings.TrimSpace(*in.EpisodeGroupID) != "" && in.MediaType == models.MediaKindMovie {
		return fmt.Errorf("%w: 电影没有剧集组", ErrInvalid)
	}
	if in.FromTorrent != nil {
		f := in.FromTorrent
		if strings.TrimSpace(f.Site) == "" || strings.TrimSpace(f.TorrentID) == "" || len(f.Site) > 64 || len(f.TorrentID) > 128 || utf8.RuneCountInString(f.Title) > 512 {
			return fmt.Errorf("%w: from_torrent 要有站点与种子编号", ErrInvalid)
		}
	}
	return nil
}

// checkLibrary 检查指定的媒体库：要存在、启用、类型与条目相同。
func (s *Service) checkLibrary(ctx context.Context, kind string, id uint) error {
	if id == 0 {
		return nil
	}
	var lib models.MediaLibrary
	if err := s.cfg.DB.WithContext(ctx).Where("id = ?", id).Limit(1).Find(&lib).Error; err != nil {
		return fmt.Errorf("读取媒体库失败: %w", err)
	}
	if lib.ID == 0 || !lib.Enabled || lib.Kind != kind {
		return fmt.Errorf("%w: 指定的媒体库不存在、没有启用，或类型与条目不同", ErrInvalid)
	}
	return nil
}

func (s *Service) subRow(ctx context.Context, id uint) (models.MediaSubscription, error) {
	var row models.MediaSubscription
	if err := s.cfg.DB.WithContext(ctx).Where("id = ?", id).Limit(1).Find(&row).Error; err != nil {
		return row, fmt.Errorf("读取订阅失败: %w", err)
	}
	if row.ID == 0 {
		return row, ErrNotFound
	}
	return row, nil
}

// CreateSubscription 按 TMDB 条目建订阅：取详情（名字、年份、IMDb、海报、别名），剧集取这一季的集数。
// 同一个条目的同一季已经订阅过时返回 ErrInvalid。
func (s *Service) CreateSubscription(ctx context.Context, in SubscriptionInput, source string) (*models.MediaSubscription, error) {
	if in.MediaType != models.MediaKindMovie && in.MediaType != models.MediaKindTV {
		return nil, fmt.Errorf("%w: 类型要选电影或剧集", ErrInvalid)
	}
	if in.TMDBID <= 0 {
		return nil, fmt.Errorf("%w: 要指定 TMDB 编号", ErrInvalid)
	}
	if in.MediaType == models.MediaKindMovie {
		in.Season = 0
	} else if in.Season < 0 || in.Season > 200 {
		return nil, fmt.Errorf("%w: 季号不对", ErrInvalid)
	}
	if err := in.check(s, ctx); err != nil {
		return nil, err
	}
	sites, err := cleanSites(in.Sites)
	if err != nil {
		return nil, err
	}
	var exist int64
	if err = s.cfg.DB.WithContext(ctx).Model(&models.MediaSubscription{}).
		Where("media_type = ? AND tmdb_id = ? AND season = ?", in.MediaType, in.TMDBID, in.Season).Count(&exist).Error; err != nil {
		return nil, fmt.Errorf("读取订阅失败: %w", err)
	}
	if exist > 0 {
		return nil, fmt.Errorf("%w: 已经订阅过了", ErrInvalid)
	}
	row, err := s.draft(ctx, in.MediaType, in.TMDBID, in.Season)
	if err != nil {
		return nil, err
	}
	in.Season = row.Season
	row.ProfileID, row.Sites, row.DownloaderID = in.ProfileID, encodeList(sites), in.DownloaderID
	row.Category, row.Tags, row.SavePath = strings.TrimSpace(in.Category), strings.TrimSpace(in.Tags), strings.TrimSpace(in.SavePath)
	row.Status, row.Upgrade, row.Source = models.MediaSubActive, in.Upgrade, source
	switch {
	case in.Pending:
		row.Status = models.MediaSubPending
	case in.Paused:
		row.Status = models.MediaSubPaused
	}
	if in.IncludeKeywords != nil {
		row.IncludeKeywords = strings.TrimSpace(*in.IncludeKeywords)
	}
	if in.ExcludeKeywords != nil {
		row.ExcludeKeywords = strings.TrimSpace(*in.ExcludeKeywords)
	}
	if in.Schedule != nil {
		sc, serr := in.Schedule.normalize(in.MediaType)
		if serr != nil {
			return nil, serr
		}
		sc.apply(row)
	}
	if in.MediaType == models.MediaKindTV {
		if in.LockVersion != nil {
			row.LockVersion = *in.LockVersion
		}
		if in.LockGroup != nil {
			row.LockGroup = strings.TrimSpace(*in.LockGroup)
		}
		if in.LockResolution != nil {
			row.LockResolution = strings.TrimSpace(*in.LockResolution)
		}
		if in.StartEpisode != nil {
			row.StartEpisode = *in.StartEpisode
		}
		if in.FollowNextSeason != nil {
			row.FollowNextSeason = *in.FollowNextSeason
		}
		if in.TotalEpisodes != nil && *in.TotalEpisodes > 0 {
			row.TotalEpisodes, row.TotalEpisodesManual = *in.TotalEpisodes, true
		}
		if in.EpisodeGroupID != nil {
			if row.EpisodeGroupID, err = s.cleanEpisodeGroup(ctx, in.TMDBID, *in.EpisodeGroupID); err != nil {
				return nil, err
			}
		}
	}
	if in.LibraryID != nil {
		if err := s.checkLibrary(ctx, in.MediaType, *in.LibraryID); err != nil {
			return nil, err
		}
		row.LibraryID = *in.LibraryID
	}
	now := s.cfg.Now()
	row.CreatedAt, row.UpdatedAt, row.NextSearchAt = now, now, &now
	if in.Deferred {
		// 还没有台账：按播出时间的追剧排到一天以后，第一次搜完再按台账排
		set, serr := s.Settings(ctx)
		if serr != nil {
			set.SearchIntervalHours = DefaultSearchIntervalHours
		}
		next := s.nextSearch(row, set, nil, now)
		row.NextSearchAt = &next
	}
	if err := s.cfg.DB.WithContext(ctx).Create(row).Error; err != nil {
		if errors.Is(err, gorm.ErrDuplicatedKey) || strings.Contains(err.Error(), "UNIQUE") {
			return nil, fmt.Errorf("%w: 已经订阅过了", ErrInvalid)
		}
		return nil, fmt.Errorf("保存订阅失败: %w", err)
	}
	s.afterCreate(ctx, row, in)
	return row, nil
}

// draft 按 TMDB 条目拼一份订阅，不写库：名字、原名、年份、IMDb、海报与别名；剧集再取这一季的集数，年份换成这一季的
// （种子标题里写的多半是它）。剧集的 season 为 0 时取最新的一季。新建订阅与按条目搜索（没有订阅时）共用。
func (s *Service) draft(ctx context.Context, kind string, id, season int) (*models.MediaSubscription, error) {
	row, _, err := s.draftWith(ctx, kind, id, season)
	return row, err
}

// draftWith 同 draft，另外交出取到的 TMDB 详情：Draft 用它补一共几季与是不是动画，不再多查一次 TMDB。
func (s *Service) draftWith(ctx context.Context, kind string, id, season int) (*models.MediaSubscription, *tmdb.Result, error) {
	c, err := s.cfg.Recognizer.TMDB(ctx)
	if err != nil {
		return nil, nil, err
	}
	d, err := c.Details(ctx, kind, id)
	if err != nil {
		return nil, nil, fmt.Errorf("取 TMDB 条目失败: %w", err)
	}
	row := &models.MediaSubscription{
		MediaType: kind, TMDBID: id, Season: season, Title: d.Title, OriginalTitle: d.OriginalTitle, Year: d.Year,
		IMDbID: d.IMDbID, PosterPath: d.PosterPath,
	}
	// 别名取不到时照样建：只少几个用来对种子名字的写法
	if titles, terr := c.Titles(ctx, kind, id); terr == nil {
		row.Aliases = encodeList(titles)
	}
	if kind != models.MediaKindTV {
		row.Season = 0
		return row, d, nil
	}
	if row.Season == 0 {
		row.Season = max(d.Seasons, 1)
	}
	se, err := c.Season(ctx, id, row.Season)
	if err != nil {
		if errors.Is(err, tmdb.ErrNotFound) {
			return nil, nil, fmt.Errorf("%w: TMDB 上「%s」没有第 %d 季", ErrInvalid, d.Title, row.Season)
		}
		return nil, nil, fmt.Errorf("取 TMDB 季详情失败: %w", err)
	}
	row.TotalEpisodes = len(se.Episodes)
	if y := yearOf(se.AirDate); y > 0 {
		row.Year = y
	}
	return row, d, nil
}

// UpdateSubscription 修改订阅（条目与季不能改）。
func (s *Service) UpdateSubscription(ctx context.Context, id uint, in SubscriptionInput) (*models.MediaSubscription, error) {
	row, err := s.subRow(ctx, id)
	if err != nil {
		return nil, err
	}
	if err = in.check(s, ctx); err != nil {
		return nil, err
	}
	sites, err := cleanSites(in.Sites)
	if err != nil {
		return nil, err
	}
	if in.FromTorrent != nil {
		return nil, fmt.Errorf("%w: from_torrent 只在新建时用", ErrInvalid)
	}
	upd := map[string]any{
		"profile_id": in.ProfileID, "sites": encodeList(sites), "downloader_id": in.DownloaderID,
		"category": strings.TrimSpace(in.Category), "tags": strings.TrimSpace(in.Tags), "save_path": strings.TrimSpace(in.SavePath),
		"upgrade": in.Upgrade, "updated_at": s.cfg.Now(),
	}
	// 打开洗版的已完成订阅重新开始找；关掉洗版的不变
	if in.Upgrade && !row.Upgrade && row.Status == models.MediaSubDone {
		upd["status"] = models.MediaSubActive
		upd["next_search_at"] = s.cfg.Now()
	}
	// 只看真的改了的：改了版本锁、起始集或集数时重建台账、尽快搜一次（新的条件可能对得上了）；
	// 只改了定时时重建台账、按新的定时排下次搜索
	searchSoon, rescheduled := false, false
	if in.Schedule != nil {
		var sc Schedule
		if sc, err = in.Schedule.normalize(row.MediaType); err != nil {
			return nil, err
		}
		maps.Copy(upd, sc.columns())
		rescheduled = !sameSchedule(sc, scheduleOf(&row))
	}
	if in.LibraryID != nil {
		if err = s.checkLibrary(ctx, row.MediaType, *in.LibraryID); err != nil {
			return nil, err
		}
		upd["library_id"] = *in.LibraryID
	}
	// 改了标题的包含词、排除词时尽快搜一次：以前不要的种子可能对得上了
	if in.IncludeKeywords != nil {
		v := strings.TrimSpace(*in.IncludeKeywords)
		upd["include_keywords"] = v
		searchSoon = searchSoon || v != row.IncludeKeywords
	}
	if in.ExcludeKeywords != nil {
		v := strings.TrimSpace(*in.ExcludeKeywords)
		upd["exclude_keywords"] = v
		searchSoon = searchSoon || v != row.ExcludeKeywords
	}
	if row.MediaType == models.MediaKindTV {
		if in.LockVersion != nil {
			upd["lock_version"] = *in.LockVersion
			searchSoon = searchSoon || *in.LockVersion != row.LockVersion
		}
		if in.LockGroup != nil || in.LockResolution != nil {
			g, r := row.LockGroup, row.LockResolution
			if in.LockGroup != nil {
				g = strings.TrimSpace(*in.LockGroup)
				upd["lock_group"] = g
			}
			if in.LockResolution != nil {
				r = strings.TrimSpace(*in.LockResolution)
				upd["lock_resolution"] = r
			}
			searchSoon = searchSoon || g != row.LockGroup || r != row.LockResolution
			// 改完锁是空的（清掉）：不再按库里已有的文件定（前几集多半就是要换掉的那个版本），下一个推送成功的版本成为新锁
			upd["lock_from_next"] = g == "" && r == ""
		}
		if in.StartEpisode != nil {
			upd["start_episode"] = *in.StartEpisode
			// 0 与 1 都是整季
			searchSoon = searchSoon || max(*in.StartEpisode, 1) != max(row.StartEpisode, 1)
		}
		if in.FollowNextSeason != nil {
			upd["follow_next_season"] = *in.FollowNextSeason
		}
		if in.TotalEpisodes != nil {
			if *in.TotalEpisodes > 0 {
				upd["total_episodes"], upd["total_episodes_manual"] = *in.TotalEpisodes, true
				searchSoon = searchSoon || !row.TotalEpisodesManual || *in.TotalEpisodes != row.TotalEpisodes
			} else {
				upd["total_episodes_manual"] = false
				searchSoon = searchSoon || row.TotalEpisodesManual
			}
		}
		// 换了剧集组：种子对上的集不一样了，尽快搜一次
		if in.EpisodeGroupID != nil && strings.TrimSpace(*in.EpisodeGroupID) != row.EpisodeGroupID {
			var g string
			if g, err = s.cleanEpisodeGroup(ctx, row.TMDBID, *in.EpisodeGroupID); err != nil {
				return nil, err
			}
			upd["episode_group_id"] = g
			searchSoon = true
		}
	}
	followChanged := searchSoon || rescheduled
	if searchSoon && row.Status == models.MediaSubActive {
		upd["next_search_at"] = s.cfg.Now()
	}
	if err = s.cfg.DB.WithContext(ctx).Model(&models.MediaSubscription{}).Where("id = ?", id).Updates(upd).Error; err != nil {
		return nil, fmt.Errorf("保存订阅失败: %w", err)
	}
	// 选了剧集组：不再跨季接着编号（剧集组自己换算季集），集号规则上的勾去掉，照普通的集号偏移算（没去掉时也一样算，见 mapEpisodes）
	crossCleared := false
	if g, _ := upd["episode_group_id"].(string); g != "" {
		res := s.cfg.DB.WithContext(ctx).Model(&models.MediaEpisodeRule{}).Where("subscription_id = ? AND cross_season = ?", id, true).
			Update("cross_season", false)
		if res.Error != nil {
			s.cfg.Logger.Warnf("[订阅] 「%s」选了剧集组，去掉集号规则的跨季接着编号失败: %v", row.Title, res.Error)
		}
		crossCleared = res.Error == nil && res.RowsAffected > 0
	}
	if row, err = s.subRow(ctx, id); err != nil || !followChanged {
		return &row, err
	}
	set, _ := s.Settings(ctx)
	var lg *ledger
	if row.MediaType == models.MediaKindTV {
		s.mu.Lock()
		lg, _ = s.rebuildLedger(ctx, &row, rebuildOpts{set: set})
		s.mu.Unlock()
	}
	if !searchSoon && row.Status == models.MediaSubActive {
		now := s.cfg.Now()
		plan := map[string]any{"next_search_at": s.nextSearch(&row, set, s.withForecast(ctx, &row, lg), now)}
		if row.ScheduleKind == models.MediaScheduleAirtime {
			plan["airtime_plan_at"] = now
		}
		if err = s.currentSearchPlan(ctx, &row).Updates(plan).Error; err != nil {
			return nil, fmt.Errorf("保存订阅排期失败: %w", err)
		}
	}
	if row, err = s.subRow(ctx, id); err != nil {
		return &row, err
	}
	// 运行记录里看得到什么时候改了怎么搜
	msg := "改了设置：" + describe(&row)
	if crossCleared {
		msg += "；选了剧集组，集号规则不再跨季接着编号（照普通的集号偏移算）"
	}
	s.manualRun(ctx, &row, msg)
	row, err = s.subRow(ctx, id)
	return &row, err
}

// sameSchedule 报告两个定时是不是一样（星期几、几号按集合比）。
func sameSchedule(a, b Schedule) bool {
	return a.Kind == b.Kind && a.At == b.At && a.Every == b.Every && slices.Equal(a.Days, b.Days) &&
		a.AirDelayHours == b.AirDelayHours && a.AirRetryHours == b.AirRetryHours && a.AirWindowDays == b.AirWindowDays &&
		a.IntervalMinutes == b.IntervalMinutes && a.Cron == b.Cron
}

// SetStatus 暂停、恢复或确认订阅：status 要是 active 或 paused。
func (s *Service) SetStatus(ctx context.Context, id uint, status string) (*models.MediaSubscription, error) {
	if status != models.MediaSubActive && status != models.MediaSubPaused {
		return nil, fmt.Errorf("%w: 状态要选 active 或 paused", ErrInvalid)
	}
	row, err := s.subRow(ctx, id)
	if err != nil {
		return nil, err
	}
	upd := map[string]any{"status": status, "updated_at": s.cfg.Now()}
	if status == models.MediaSubActive && row.Status != models.MediaSubActive {
		upd["next_search_at"] = s.cfg.Now()
	}
	if err = s.saveStatus(ctx, id, upd); err != nil {
		return nil, fmt.Errorf("保存订阅失败: %w", err)
	}
	row, err = s.subRow(ctx, id)
	return &row, err
}

// DeleteSubscription 删除订阅与它下载过的种子记录（下载器里的种子与库里的文件不动）。
func (s *Service) DeleteSubscription(ctx context.Context, id uint) error {
	if _, err := s.subRow(ctx, id); err != nil {
		return err
	}
	return s.cfg.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("subscription_id = ?", id).Delete(&models.MediaSubscriptionTorrent{}).Error; err != nil {
			return fmt.Errorf("删除订阅的种子记录失败: %w", err)
		}
		for _, m := range []any{&models.MediaSubscriptionEpisode{}, &models.MediaEpisodeRule{}, &models.MediaSubscriptionRun{}, &models.MediaReleaseSample{}} {
			if err := tx.Where("subscription_id = ?", id).Delete(m).Error; err != nil {
				return fmt.Errorf("删除追剧的台账与记录失败: %w", err)
			}
		}
		// 豆瓣想看建的订阅：条目改成「订阅已删除」（之后拉取也不会再建）
		if err := tx.Model(&models.MediaDoubanItem{}).Where("subscription_id = ?", id).
			Updates(map[string]any{"status": models.MediaDoubanRemoved, "subscription_id": 0}).Error; err != nil {
			return fmt.Errorf("更新豆瓣条目失败: %w", err)
		}
		if err := tx.Delete(&models.MediaSubscription{}, id).Error; err != nil {
			return fmt.Errorf("删除订阅失败: %w", err)
		}
		return nil
	})
}

// SubscriptionQuery 是订阅列表的筛选。
type SubscriptionQuery struct {
	Status  string
	Keyword string
}

// Subscriptions 列出订阅（新的在前），带进度。
func (s *Service) Subscriptions(ctx context.Context, q SubscriptionQuery) ([]SubscriptionView, error) {
	db := s.cfg.DB.WithContext(ctx).Model(&models.MediaSubscription{})
	switch q.Status {
	case "":
	case models.MediaSubActive, models.MediaSubPaused, models.MediaSubPending, models.MediaSubDone:
		db = db.Where("status = ?", q.Status)
	default:
		return nil, fmt.Errorf("%w: 状态要选 active、paused、pending 或 done", ErrInvalid)
	}
	if kw := strings.TrimSpace(q.Keyword); kw != "" {
		if len(kw) > 200 {
			return nil, fmt.Errorf("%w: 关键字太长", ErrInvalid)
		}
		like := "%" + strings.NewReplacer(`\`, `\\`, "%", `\%`, "_", `\_`).Replace(kw) + "%"
		db = db.Where(`title LIKE ? ESCAPE '\' OR original_title LIKE ? ESCAPE '\'`, like, like)
	}
	var rows []models.MediaSubscription
	if err := db.Order("id DESC").Limit(500).Find(&rows).Error; err != nil {
		return nil, fmt.Errorf("读取订阅失败: %w", err)
	}
	counts := map[uint]int{}
	var pairs []struct {
		SubscriptionID uint
		N              int
	}
	if err := s.cfg.DB.WithContext(ctx).Model(&models.MediaSubscriptionTorrent{}).Select("subscription_id, COUNT(*) AS n").Group("subscription_id").Scan(&pairs).Error; err == nil {
		for _, p := range pairs {
			counts[p.SubscriptionID] = p.N
		}
	}
	out := make([]SubscriptionView, 0, len(rows))
	for i := range rows {
		v := viewOf(rows[i])
		v.Torrents = counts[rows[i].ID]
		if p, err := s.progress(ctx, &rows[i], false); err == nil {
			v.Progress = p
		}
		out = append(out, v)
	}
	return out, nil
}

// Subscription 是一个订阅的详情。
func (s *Service) Subscription(ctx context.Context, id uint) (*SubscriptionDetail, error) {
	row, err := s.subRow(ctx, id)
	if err != nil {
		return nil, err
	}
	var torrents []models.MediaSubscriptionTorrent
	if err = s.cfg.DB.WithContext(ctx).Where("subscription_id = ?", id).Order("id DESC").Find(&torrents).Error; err != nil {
		return nil, fmt.Errorf("读取订阅的种子失败: %w", err)
	}
	v := viewOf(row)
	v.Torrents = len(torrents)
	blocked, err := s.blocksFor(ctx, row.MediaType, row.TMDBID, row.Season)
	if err != nil {
		return nil, err
	}
	views, err := s.torrentViews(ctx, torrents, blocked)
	if err != nil {
		return nil, err
	}
	d := &SubscriptionDetail{SubscriptionView: v, TorrentList: views}
	if p, err := s.progress(ctx, &row, true); err == nil {
		d.Progress = p
	}
	if fc := s.forecastFor(ctx, &row); len(fc) > 0 {
		d.Forecast = forecastViews(fc)
	}
	return d, nil
}
