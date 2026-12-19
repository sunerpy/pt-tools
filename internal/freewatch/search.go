package freewatch

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"gorm.io/gorm"

	"github.com/sunerpy/pt-tools/internal/filter"
	"github.com/sunerpy/pt-tools/models"
	v2 "github.com/sunerpy/pt-tools/site/v2"
)

// 按搜索登记（#935 P3）：搜索订阅定时在一个站点上搜，命中的种子只登记成等免费（来源 search），从不自己推送；
// 推送仍然只在之后的检查里，照常重读详情、过免费门禁与推送闸门。

// SourceSearch 是搜索订阅登记的等免费。
const SourceSearch = "search"

// 搜索订阅的上限与默认值。
const (
	// MaxSearches 是最多几条搜索订阅
	MaxSearches = 50
	// DefaultMaxPerRun、MaxMaxPerRun 是每次最多登记几条的默认值与上限
	DefaultMaxPerRun = 20
	MaxMaxPerRun     = 200
	// DefaultSearchInterval、MinSearchInterval、MaxSearchInterval 是多久搜一次（分钟）
	DefaultSearchInterval = 120
	MinSearchInterval     = 60
	MaxSearchInterval     = 1440
	// MaxWithinDays 是「只看最近 N 天发布的」最多几天
	MaxWithinDays = 365
)

// 保留策略（同一作品留哪个）。
const (
	KeepNewest  = "newest"
	KeepLargest = "largest"
	KeepFirst   = "first"
)

// SearchInput 是新建或整份保存一条搜索订阅。SiteFilters 由接口层按站点的分类配置校验、规整，只属于这个站点。
type SearchInput struct {
	Name            string           `json:"name"`
	Enabled         bool             `json:"enabled"`
	SiteName        string           `json:"site_name"`
	Keyword         string           `json:"keyword"`
	Section         string           `json:"section"`
	SiteFilters     v2.SearchFilters `json:"-"`
	MinSizeBytes    int64            `json:"min_size_bytes"`
	MaxSizeBytes    int64            `json:"max_size_bytes"`
	WithinDays      int              `json:"within_days"`
	MatchType       string           `json:"match_type"`
	MatchPattern    string           `json:"match_pattern"`
	MatchField      string           `json:"match_field"`
	ExcludePattern  string           `json:"exclude_pattern"`
	WorkKeyPattern  string           `json:"work_key_pattern"`
	KeepPolicy      string           `json:"keep_policy"`
	MaxPerRun       int              `json:"max_per_run"`
	IntervalMinutes int              `json:"interval_minutes"`
	DownloaderID    uint             `json:"downloader_id"`
	SavePath        string           `json:"save_path"`
	Category        string           `json:"category"`
	Tags            string           `json:"tags"`
	Days            int              `json:"days"`
}

// SearchRow 是列表里的一条搜索订阅：表里的字段、这个站点的分类筛选与它登记的在等、已推送的条数。
type SearchRow struct {
	models.FreeWatchSearch
	SiteFilters v2.SearchFilters `json:"site_filters"`
	Watching    int64            `json:"watching"`
	Pushed      int64            `json:"pushed"`
}

func invalidf(format string, a ...any) error {
	return fmt.Errorf("%w: %s", ErrInvalid, fmt.Sprintf(format, a...))
}

// normalize 校验并规整一条搜索订阅（见设计 4.2），写进 row（不动编号与运行状态）。strict 为假时不看会随环境变的几项
// （站点现在能不能等免费、下载器有没有启用、天数有没有超过现在的最长天数）：关掉的订阅不运行，站点或下载器停用、
// 最长天数改小以后也要能关掉它；再打开时照常全部校验。
func (s *Service) normalizeSearch(ctx context.Context, in SearchInput, row *models.FreeWatchSearch, strict bool) error {
	in.Name = strings.TrimSpace(in.Name)
	if n := utf8.RuneCountInString(in.Name); n < 1 || n > 64 {
		return invalidf("名字要有 1 到 64 个字")
	}
	in.SiteName = strings.ToLower(strings.TrimSpace(in.SiteName))
	if in.SiteName == "" {
		return invalidf("要选一个站点")
	}
	if strict && !s.Supports(in.SiteName) {
		return invalidf("站点 %s 没有启用或读不了种子详情，不能等免费", in.SiteName)
	}
	in.Keyword = strings.TrimSpace(in.Keyword)
	if utf8.RuneCountInString(in.Keyword) > 100 {
		return invalidf("关键词最多 100 个字")
	}
	in.Section = strings.ToLower(strings.TrimSpace(in.Section))
	if in.SiteName != "mteam" {
		in.Section = ""
	}
	switch in.Section {
	case "", v2.MTeamSectionNormal, v2.MTeamSectionAdult:
	default:
		return invalidf("分区只能是 normal（综合区）或 adult（成人区）")
	}
	if in.MinSizeBytes < 0 || in.MaxSizeBytes < 0 {
		return invalidf("体积不能是负的")
	}
	if in.MinSizeBytes > 0 && in.MaxSizeBytes > 0 && in.MinSizeBytes > in.MaxSizeBytes {
		return invalidf("体积下限不能大于上限")
	}
	if in.WithinDays < 0 || in.WithinDays > MaxWithinDays {
		return invalidf("只看最近几天要在 0 到 %d 之间", MaxWithinDays)
	}
	in.MatchType = strings.ToLower(strings.TrimSpace(in.MatchType))
	in.MatchField = strings.ToLower(strings.TrimSpace(in.MatchField))
	switch in.MatchType {
	case "":
		in.MatchPattern, in.MatchField = "", ""
	case string(filter.PatternKeyword), string(filter.PatternWildcard), string(filter.PatternRegex):
		if _, err := filter.NewMatcher(filter.PatternType(in.MatchType), in.MatchPattern); err != nil {
			return invalidf("本地匹配写得不对：%v", err)
		}
		switch models.MatchField(in.MatchField) {
		case "":
			in.MatchField = string(models.MatchFieldBoth)
		case models.MatchFieldTitle, models.MatchFieldTag, models.MatchFieldBoth:
		default:
			return invalidf("本地匹配看标题（title）、副标题（tag）还是都看（both）")
		}
	default:
		return invalidf("匹配方式只能是 keyword、wildcard、regex，或者不筛")
	}
	if in.Keyword == "" && in.MatchType == "" {
		return invalidf("关键词和本地匹配至少填一个（关键词为空时读站点最新的一页，要靠本地匹配挑）")
	}
	in.ExcludePattern = strings.TrimSpace(in.ExcludePattern)
	if in.ExcludePattern != "" {
		if err := filter.ValidateRegexPattern(in.ExcludePattern); err != nil {
			return invalidf("排除的正则写得不对：%v", err)
		}
	}
	in.WorkKeyPattern = strings.TrimSpace(in.WorkKeyPattern)
	if len(in.WorkKeyPattern) > 255 {
		return invalidf("作品键的正则最长 255 个字符")
	}
	if _, err := compileWorkKey(in.WorkKeyPattern); err != nil {
		return invalidf("作品键的正则写得不对：%v", err)
	}
	in.KeepPolicy = strings.ToLower(strings.TrimSpace(in.KeepPolicy))
	switch in.KeepPolicy {
	case "":
		in.KeepPolicy = KeepNewest
	case KeepNewest, KeepLargest, KeepFirst:
	default:
		return invalidf("保留策略只能是 newest、largest 或 first")
	}
	if in.MaxPerRun == 0 {
		in.MaxPerRun = DefaultMaxPerRun
	}
	if in.MaxPerRun < 1 || in.MaxPerRun > MaxMaxPerRun {
		return invalidf("每次最多登记要在 1 到 %d 条之间", MaxMaxPerRun)
	}
	if in.IntervalMinutes == 0 {
		in.IntervalMinutes = DefaultSearchInterval
	}
	if in.IntervalMinutes < MinSearchInterval || in.IntervalMinutes > MaxSearchInterval {
		return invalidf("间隔要在 %d 到 %d 分钟之间", MinSearchInterval, MaxSearchInterval)
	}
	st := s.Settings(ctx)
	target := BatchTarget{DownloaderID: in.DownloaderID, SavePath: in.SavePath, Category: in.Category, Tags: in.Tags, Days: in.Days}
	target.normalize(st)
	if target.Days < 1 || (strict && target.Days > st.MaxDays) {
		return invalidf("等多久要在 1 到 %d 天之间", st.MaxDays)
	}
	if hi := SettingLimits.MaxDays[1]; target.Days > hi {
		return invalidf("等多久最多 %d 天", hi)
	}
	if strict {
		if _, err := s.enabledDownloader(ctx, target.DownloaderID); err != nil {
			return err
		}
	} else if target.DownloaderID == 0 {
		return invalidf("要选下载器")
	}
	filters := ""
	if len(in.SiteFilters) > 0 {
		b, err := json.Marshal(in.SiteFilters)
		if err != nil {
			return invalidf("分类筛选写得不对：%v", err)
		}
		filters = string(b)
	}
	row.Name, row.Enabled, row.SiteName, row.Keyword, row.Section, row.SiteFilters = in.Name, in.Enabled, in.SiteName, in.Keyword, in.Section, filters
	row.MinSizeBytes, row.MaxSizeBytes, row.WithinDays = in.MinSizeBytes, in.MaxSizeBytes, in.WithinDays
	row.MatchType, row.MatchPattern, row.MatchField, row.ExcludePattern = in.MatchType, in.MatchPattern, in.MatchField, in.ExcludePattern
	row.WorkKeyPattern, row.KeepPolicy, row.MaxPerRun, row.IntervalMinutes = in.WorkKeyPattern, in.KeepPolicy, in.MaxPerRun, in.IntervalMinutes
	row.DownloaderID, row.SavePath, row.Category, row.Tags, row.Days = target.DownloaderID, target.SavePath, target.Category, target.Tags, target.Days
	return nil
}

// enabledDownloader 读一台存在并启用的下载器，不对时返回 ErrInvalid。
func (s *Service) enabledDownloader(ctx context.Context, id uint) (models.DownloaderSetting, error) {
	var dl models.DownloaderSetting
	if id == 0 {
		return dl, invalidf("要选下载器")
	}
	if err := s.cfg.DB.WithContext(ctx).Where("id = ?", id).Limit(1).Find(&dl).Error; err != nil {
		return dl, fmt.Errorf("读取下载器失败: %w", err)
	}
	if dl.ID == 0 {
		return dl, invalidf("下载器不存在")
	}
	if !dl.Enabled {
		return dl, invalidf("下载器 %s 没有启用", dl.Name)
	}
	return dl, nil
}

// SearchFiltersOf 是一条搜索订阅存的分类筛选（读不出来时为空）。
func SearchFiltersOf(row models.FreeWatchSearch) v2.SearchFilters {
	if row.SiteFilters == "" {
		return nil
	}
	var f v2.SearchFilters
	if json.Unmarshal([]byte(row.SiteFilters), &f) != nil {
		return nil
	}
	return f
}

// ListSearches 列出全部搜索订阅（新建的在前），带每条登记的在等、已推送的条数。
func (s *Service) ListSearches(ctx context.Context) ([]SearchRow, error) {
	db := s.cfg.DB.WithContext(ctx)
	var rows []models.FreeWatchSearch
	if err := db.Order("id DESC").Find(&rows).Error; err != nil {
		return nil, fmt.Errorf("读取搜索订阅失败: %w", err)
	}
	var counts []struct {
		SearchID uint
		Status   string
		N        int64
	}
	if err := db.Model(&models.FreeWatch{}).Select("search_id, status, count(*) AS n").Where("search_id > 0").
		Group("search_id, status").Scan(&counts).Error; err != nil {
		return nil, fmt.Errorf("读取等免费失败: %w", err)
	}
	type wp struct{ watching, pushed int64 }
	by := map[uint]wp{}
	for _, c := range counts {
		v := by[c.SearchID]
		switch c.Status {
		case models.FreeWatchWatching:
			v.watching += c.N
		case models.FreeWatchPushed:
			v.pushed += c.N
		}
		by[c.SearchID] = v
	}
	out := make([]SearchRow, 0, len(rows))
	for _, r := range rows {
		out = append(out, SearchRow{FreeWatchSearch: r, SiteFilters: SearchFiltersOf(r), Watching: by[r.ID].watching, Pushed: by[r.ID].pushed})
	}
	return out, nil
}

// GetSearch 读一条搜索订阅。
func (s *Service) GetSearch(ctx context.Context, id uint) (*models.FreeWatchSearch, error) {
	var row models.FreeWatchSearch
	if err := s.cfg.DB.WithContext(ctx).Where("id = ?", id).Limit(1).Find(&row).Error; err != nil {
		return nil, fmt.Errorf("读取搜索订阅失败: %w", err)
	}
	if row.ID == 0 {
		return nil, ErrNotFound
	}
	return &row, nil
}

// CreateSearch 新建一条搜索订阅；启用着的下一轮就跑。最多 MaxSearches 条。
func (s *Service) CreateSearch(ctx context.Context, in SearchInput) (*models.FreeWatchSearch, error) {
	var row models.FreeWatchSearch
	if err := s.normalizeSearch(ctx, in, &row, true); err != nil {
		return nil, err
	}
	s.createMu.Lock()
	defer s.createMu.Unlock()
	db := s.cfg.DB.WithContext(ctx)
	var n int64
	if err := db.Model(&models.FreeWatchSearch{}).Count(&n).Error; err != nil {
		return nil, fmt.Errorf("读取搜索订阅失败: %w", err)
	}
	if n >= MaxSearches {
		return nil, invalidf("搜索订阅最多 %d 条", MaxSearches)
	}
	now := s.cfg.Now()
	row.CreatedAt, row.UpdatedAt = now, now
	if row.Enabled {
		row.NextRunAt = &now
	}
	if err := db.Create(&row).Error; err != nil {
		return nil, fmt.Errorf("保存搜索订阅失败: %w", err)
	}
	return &row, nil
}

// UpdateSearch 整份保存一条搜索订阅。从关到开时下一轮就跑；关掉时不再排下次运行。运行状态（上次结果、失败次数）保留。
func (s *Service) UpdateSearch(ctx context.Context, id uint, in SearchInput) (*models.FreeWatchSearch, error) {
	row, err := s.GetSearch(ctx, id)
	if err != nil {
		return nil, err
	}
	wasEnabled := row.Enabled
	if err := s.normalizeSearch(ctx, in, row, in.Enabled); err != nil {
		return nil, err
	}
	now := s.cfg.Now()
	switch {
	case row.Enabled && (!wasEnabled || row.NextRunAt == nil):
		row.NextRunAt = &now
	case !row.Enabled:
		row.NextRunAt = nil
	}
	row.UpdatedAt = now
	// 只改表单里的项（不用 Save：同时删掉时 Save 会把它重新建出来，也会拿旧值盖掉后台刚写的运行结果）
	res := s.cfg.DB.WithContext(ctx).Model(&models.FreeWatchSearch{}).Where("id = ?", id).Select(searchFormColumns).Updates(row)
	if res.Error != nil {
		return nil, fmt.Errorf("保存搜索订阅失败: %w", res.Error)
	}
	if res.RowsAffected == 0 {
		return nil, ErrNotFound
	}
	return s.GetSearch(ctx, id)
}

// searchFormColumns 是改搜索订阅时写的列：表单里的项、开关带出来的下次运行，和更新时间。
var searchFormColumns = []string{
	"name", "enabled", "site_name", "keyword", "section", "site_filters", "min_size_bytes", "max_size_bytes", "within_days",
	"match_type", "match_pattern", "match_field", "exclude_pattern", "work_key_pattern", "keep_policy", "max_per_run",
	"interval_minutes", "downloader_id", "save_path", "category", "tags", "days", "next_run_at", "updated_at",
}

// DeleteSearch 删除一条搜索订阅；cancelWatching 为真时一起取消它登记、还在等的记录（原因写「搜索订阅删掉了」），返回取消了几条。
// 它登记的记录都留着（来源仍是 search），以后再搜到同一个种子也不重新登记。
func (s *Service) DeleteSearch(ctx context.Context, id uint, cancelWatching bool) (int64, error) {
	if _, err := s.GetSearch(ctx, id); err != nil {
		return 0, err
	}
	s.createMu.Lock()
	defer s.createMu.Unlock()
	s.mu.Lock()
	defer s.mu.Unlock()
	var canceled int64
	now := s.cfg.Now()
	err := s.cfg.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if cancelWatching {
			res := tx.Model(&models.FreeWatch{}).Where("search_id = ? AND status = ?", id, models.FreeWatchWatching).Updates(map[string]any{
				"status": models.FreeWatchCanceled, "end_reason": models.FreeWatchEndUser, "next_check_at": nil,
				"message": "取消了：搜索订阅删掉了", "updated_at": now,
			})
			if res.Error != nil {
				return res.Error
			}
			canceled = res.RowsAffected
		}
		return tx.Delete(&models.FreeWatchSearch{}, id).Error
	})
	if err != nil {
		return 0, fmt.Errorf("删除搜索订阅失败: %w", err)
	}
	return canceled, nil
}

// RunSearchNow 让一条启用着的搜索订阅在下一轮就跑（调用方随后让后台马上跑一轮），返回排上的时间。
func (s *Service) RunSearchNow(ctx context.Context, id uint) (time.Time, error) {
	row, err := s.GetSearch(ctx, id)
	if err != nil {
		return time.Time{}, err
	}
	if !row.Enabled {
		return time.Time{}, invalidf("这条搜索订阅关着，先打开")
	}
	now := s.cfg.Now()
	if err := s.cfg.DB.WithContext(ctx).Model(&models.FreeWatchSearch{}).Where("id = ?", id).
		Updates(map[string]any{"next_run_at": now, "updated_at": now}).Error; err != nil {
		return time.Time{}, fmt.Errorf("保存搜索订阅失败: %w", err)
	}
	return now, nil
}
