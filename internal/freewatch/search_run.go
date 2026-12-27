package freewatch

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"gorm.io/gorm"

	"github.com/sunerpy/pt-tools/internal/filter"
	"github.com/sunerpy/pt-tools/internal/redact"
	"github.com/sunerpy/pt-tools/models"
	v2 "github.com/sunerpy/pt-tools/site/v2"
)

// 搜索订阅每一轮怎么跑（#935 P3）。
const (
	// searchesPerRound 是每轮最多跑几条到点的搜索订阅（next_run_at 早的先）
	searchesPerRound = 4
	// searchTimeout 是一条搜索最多等多久
	searchTimeout = 30 * time.Second
	// maxRunItems 是一次运行的结果里最多列几条
	maxRunItems = 200
	// searchFailBase 是失败退避的起点（之后翻倍，不超过订阅的间隔）
	searchFailBase = 30 * time.Minute
)

// 一次运行里一条结果的去向（SearchRunItem.Result）与原因（Reason，除了下面这些还有批量登记的 Skip*）。
const (
	RunCreate   = "create"
	RunReplace  = "replace"
	RunSkip     = "skip"
	RunFiltered = "filtered"

	// 本地筛掉的
	RunTooOld   = "too_old"
	RunNoMatch  = "no_match"
	RunExcluded = "excluded"
	// 按作品去重跳过的
	RunNotChosen    = "not_chosen"
	RunWorkPushed   = "work_pushed"
	RunWorkCanceled = "work_canceled"
	RunWorkWatching = "work_watching"
	RunNotBetter    = "not_better"
)

// SearchRun 是一次搜索订阅的运行结果（试运行时返回，正式运行只存 last_result）。
type SearchRun struct {
	DryRun bool `json:"dry_run"`
	// Found 是搜到几条（这个站点的）；Matched 是本地对上几条；Groups 是分成几个作品（没有作品键的各算一个）
	Found   int `json:"found"`
	Matched int `json:"matched"`
	Groups  int `json:"groups"`
	// Created、Replaced 是新登记、替换了几条（试运行时是会）；Hinted 是在等的里提前检查的
	Created  int             `json:"created"`
	Replaced int             `json:"replaced"`
	Hinted   int             `json:"hinted"`
	Skipped  map[string]int  `json:"skipped"`
	Items    []SearchRunItem `json:"items"`
	Error    string          `json:"error,omitempty"`
}

// SearchRunItem 是一条搜索结果的去向。
type SearchRunItem struct {
	TorrentID   string `json:"torrent_id"`
	Title       string `json:"title"`
	SizeBytes   int64  `json:"size_bytes"`
	Discount    string `json:"discount"`
	Free        bool   `json:"free"`
	PublishedAt int64  `json:"published_at,omitempty"`
	WorkKey     string `json:"work_key,omitempty"`
	Result      string `json:"result"`
	Reason      string `json:"reason,omitempty"`
	Message     string `json:"message,omitempty"`
	ReplacesID  uint   `json:"replaces_id,omitempty"`
	// ID 是登记的新记录（正式运行时）
	ID uint `json:"id,omitempty"`
}

// Summary 是写进 last_result 的一句话：「跳过」只数对上了、没登记的，本地没对上的另写。按总数算（Items 最多列 200 条）：
// 每条结果不是本地没对上，就是对上了；对上的最后是新登记、替换或者跳过。
func (r *SearchRun) Summary() string {
	unmatched := max(r.Found-r.Matched, 0)
	skipped := max(r.Matched-r.Created-r.Replaced, 0)
	return fmt.Sprintf("搜到 %d 条，本地对上 %d 条（没对上 %d 条），分成 %d 个作品：新登记 %d 条，替换 %d 条，提前检查 %d 条，跳过 %d 条",
		r.Found, r.Matched, unmatched, r.Groups, r.Created, r.Replaced, r.Hinted, skipped)
}

// candidate 是一条参与登记的搜索结果。
type candidate struct {
	item v2.TorrentItem
	key  string
	run  int // 在 SearchRun.Items 里的下标
}

// runSearch 跑一次搜索订阅：搜一页 → 在等的里看到免费的提前检查 → 本地筛 → 取作品键、同一作品这一页里只留一个 →
// 和已有的记录比（推送过、用户取消过、别人登记在等的同一作品不登记；自己登记在等的按保留策略决定换不换）→
// 交给批量登记（去重规则照用）。dryRun 时只算不写（不提前检查、不登记、不替换）。从不推送。
func (s *Service) runSearch(ctx context.Context, row models.FreeWatchSearch, dryRun bool) (*SearchRun, error) {
	run := &SearchRun{DryRun: dryRun, Skipped: map[string]int{}, Items: []SearchRunItem{}}
	if s.cfg.Search == nil {
		return run, fmt.Errorf("搜索没有接上")
	}
	// 站点停用以后搜索编排器里没有它，搜索回空结果、也不报错：按失败记，页面标红
	if !s.Supports(row.SiteName) {
		return run, fmt.Errorf("站点 %s 没有启用或读不了种子详情，搜不了", row.SiteName)
	}
	q := v2.MultiSiteSearchQuery{
		SearchQuery:  v2.SearchQuery{Keyword: row.Keyword, Section: row.Section},
		Sites:        []string{row.SiteName},
		Timeout:      searchTimeout,
		MinSizeBytes: row.MinSizeBytes, MaxSizeBytes: row.MaxSizeBytes,
		RawTitles: true, KeepDuplicates: true,
	}
	if f := SearchFiltersOf(row); len(f) > 0 {
		q.SiteFilters = map[string]v2.SearchFilters{row.SiteName: f}
	}
	sctx, cancel := context.WithTimeout(ctx, searchTimeout)
	defer cancel()
	res, err := s.cfg.Search(sctx, q)
	if err != nil {
		return run, err
	}
	if res == nil {
		return run, fmt.Errorf("搜索没有结果")
	}
	for _, e := range res.Errors {
		if strings.EqualFold(e.Site, row.SiteName) {
			return run, fmt.Errorf("%s 搜索出错：%s", row.SiteName, e.Error)
		}
	}
	var items []v2.TorrentItem
	for _, it := range res.Items {
		if strings.EqualFold(it.SourceSite, row.SiteName) && strings.TrimSpace(it.ID) != "" {
			items = append(items, it)
		}
	}
	run.Found = len(items)
	now := s.cfg.Now()
	run.Hinted = s.hintWatching(ctx, row.SiteName, items, now, dryRun)

	// 本地筛
	var matcher filter.PatternMatcher
	if row.MatchType != "" {
		m, merr := filter.NewMatcher(filter.PatternType(row.MatchType), row.MatchPattern)
		if merr != nil {
			return run, fmt.Errorf("本地匹配写得不对：%w", merr)
		}
		matcher = m
	}
	var exclude *regexp.Regexp
	if row.ExcludePattern != "" {
		re, rerr := regexp.Compile("(?i)" + row.ExcludePattern)
		if rerr != nil {
			return run, fmt.Errorf("排除的正则写得不对：%w", rerr)
		}
		exclude = re
	}
	keyRe, err := compileWorkKey(row.WorkKeyPattern)
	if err != nil {
		return run, fmt.Errorf("作品键的正则写得不对：%w", err)
	}
	var cands []candidate
	for _, it := range items {
		ri := runItemOf(it)
		switch {
		case row.WithinDays > 0 && it.UploadedAt > 0 && time.Unix(it.UploadedAt, 0).Before(now.Add(-time.Duration(row.WithinDays)*24*time.Hour)):
			ri.Result, ri.Reason, ri.Message = RunFiltered, RunTooOld, fmt.Sprintf("早于 %d 天以前发布", row.WithinDays)
		case matcher != nil && !filter.MatchFields(matcher, models.MatchField(row.MatchField), filter.MatchInput{Title: it.Title, Tag: it.Subtitle}):
			ri.Result, ri.Reason, ri.Message = RunFiltered, RunNoMatch, "本地匹配没对上"
		case exclude != nil && (exclude.MatchString(it.Title) || exclude.MatchString(it.Subtitle)):
			ri.Result, ri.Reason, ri.Message = RunFiltered, RunExcluded, "命中了排除的正则"
		default:
			ri.WorkKey = workKey(keyRe, it.Title, it.Subtitle)
			cands = append(cands, candidate{item: it, key: ri.WorkKey, run: len(run.Items)})
		}
		run.Items = append(run.Items, ri)
	}
	run.Matched = len(cands)

	// 同一作品这一页里只留一个
	groups := map[string][]int{}
	var order []string
	chosen := make([]candidate, 0, len(cands))
	for i, c := range cands {
		if c.key == "" {
			chosen = append(chosen, c)
			run.Groups++
			continue
		}
		if _, ok := groups[c.key]; !ok {
			order = append(order, c.key)
		}
		groups[c.key] = append(groups[c.key], i)
	}
	run.Groups += len(order)
	for _, k := range order {
		idx := groups[k]
		best := idx[0]
		for _, i := range idx[1:] {
			if better(row.KeepPolicy, cands[i].item, cands[best].item) {
				best = i
			}
		}
		for _, i := range idx {
			if i == best {
				chosen = append(chosen, cands[i])
				continue
			}
			ri := &run.Items[cands[i].run]
			ri.Result, ri.Reason, ri.Message = RunSkip, RunNotChosen, "同一作品这一页里留了另一个"
		}
	}

	// 和已有的记录比
	var batch []BatchItem
	var batchRun []int
	if keyRe != nil {
		known, err := s.knownWorks(ctx, row, keyRe)
		if err != nil {
			return run, err
		}
		kept := chosen[:0]
		for _, c := range chosen {
			ri := &run.Items[c.run]
			if c.key == "" {
				kept = append(kept, c)
				continue
			}
			w := known[c.key]
			switch {
			case w.pushed != "":
				ri.Result, ri.Reason, ri.Message = RunSkip, RunWorkPushed, "同一作品推送过（"+w.pushed+"）"
			case w.canceled:
				ri.Result, ri.Reason, ri.Message = RunSkip, RunWorkCanceled, "同一作品在这个订阅里取消过"
			case w.other != nil:
				ri.Result, ri.Reason, ri.Message = RunSkip, RunWorkWatching, fmt.Sprintf("同一作品已经在等（#%d，%s登记的）", w.other.ID, sourceText(*w.other))
			case w.mine != nil:
				old := w.mine
				switch {
				case strings.EqualFold(old.SiteName, c.item.SourceSite) && old.TorrentID == c.item.ID:
					ri.Result, ri.Reason, ri.Message = RunSkip, SkipExists, fmt.Sprintf("已经有一条（#%d，在等）", old.ID)
				case betterThanRecord(row.KeepPolicy, c.item, *old):
					ri.ReplacesID = old.ID
					kept = append(kept, c)
				default:
					ri.Result, ri.Reason, ri.Message = RunSkip, RunNotBetter, fmt.Sprintf("在等的 #%d 按保留策略更合适，不换", old.ID)
				}
			default:
				kept = append(kept, c)
			}
		}
		chosen = kept
	}
	// 发布时间从新到旧登记
	slices.SortStableFunc(chosen, func(a, b candidate) int { return cmp.Compare(b.item.UploadedAt, a.item.UploadedAt) })
	for _, c := range chosen {
		ri := run.Items[c.run]
		bi := BatchItem{
			Site: row.SiteName, TorrentID: c.item.ID, Title: c.item.Title, Subtitle: c.item.Subtitle, SizeBytes: c.item.SizeBytes,
			HRKnown: true, HasHR: c.item.HasHR, InfoHash: c.item.InfoHash, Free: c.item.IsFree(),
			searchID: row.ID, workKey: c.key, replaces: ri.ReplacesID,
		}
		if c.item.UploadedAt > 0 {
			t := time.Unix(c.item.UploadedAt, 0)
			bi.publishedAt = &t
		}
		batch = append(batch, bi)
		batchRun = append(batchRun, c.run)
	}
	if len(batch) > 0 {
		// 设置里的最长天数改小以后，保存时更大的天数按现在的上限算（不然每次都登记不了）
		days := row.Days
		if limit := s.Settings(ctx).MaxDays; days > limit {
			days = limit
		}
		in := BatchInput{
			BatchTarget: BatchTarget{DownloaderID: row.DownloaderID, SavePath: row.SavePath, Category: row.Category, Tags: row.Tags, Days: days},
			Items:       batch, DryRun: dryRun, Source: SourceSearch, maxCreate: row.MaxPerRun,
		}
		res, err := s.CreateBatch(ctx, in)
		if err != nil {
			return run, err
		}
		for i, br := range res.Items {
			ri := &run.Items[batchRun[i]]
			switch br.Result {
			case ResultCreated, ResultWouldCreate:
				ri.Result, ri.ID = RunCreate, br.ID
				if ri.ReplacesID != 0 {
					ri.Result = RunReplace
					run.Replaced++
				} else {
					run.Created++
				}
			default:
				ri.Result, ri.Reason, ri.Message, ri.ReplacesID = RunSkip, br.Reason, br.Message, 0
			}
		}
	}
	for i := range run.Items {
		if r := run.Items[i]; r.Result == RunSkip || r.Result == RunFiltered {
			run.Skipped[r.Reason]++
		}
	}
	if len(run.Items) > maxRunItems {
		run.Items = run.Items[:maxRunItems]
	}
	return run, nil
}

// runItemOf 是一条搜索结果在运行结果里的样子（去向待定）。
func runItemOf(it v2.TorrentItem) SearchRunItem {
	return SearchRunItem{
		TorrentID: it.ID, Title: it.Title, SizeBytes: it.SizeBytes, Discount: string(it.DiscountLevel), Free: it.IsFree(),
		PublishedAt: it.UploadedAt,
	}
}

// better 报告按保留策略 a 是不是比 b 更合适：newest 发布晚的（没有发布时间时比编号，都是数字时大的新），
// largest 体积大的，first 发布早的。
func better(policy string, a, b v2.TorrentItem) bool {
	switch policy {
	case KeepLargest:
		return a.SizeBytes > b.SizeBytes
	case KeepFirst:
		return newer(b.UploadedAt, b.ID, a.UploadedAt, a.ID)
	}
	return newer(a.UploadedAt, a.ID, b.UploadedAt, b.ID)
}

// betterThanRecord 报告新的搜索结果按保留策略是不是比自己登记、还在等的记录更合适：first 从不换。
func betterThanRecord(policy string, it v2.TorrentItem, w models.FreeWatch) bool {
	switch policy {
	case KeepLargest:
		return it.SizeBytes > w.SizeBytes
	case KeepFirst:
		return false
	}
	var at int64
	if w.PublishedAt != nil {
		at = w.PublishedAt.Unix()
	}
	return newer(it.UploadedAt, it.ID, at, w.TorrentID)
}

// newer 报告 (aAt, aID) 是不是比 (bAt, bID) 新：都有发布时间时比时间，否则编号都是数字时大的新。
func newer(aAt int64, aID string, bAt int64, bID string) bool {
	if aAt > 0 && bAt > 0 && aAt != bAt {
		return aAt > bAt
	}
	an, aerr := strconv.ParseInt(aID, 10, 64)
	bn, berr := strconv.ParseInt(bID, 10, 64)
	if aerr == nil && berr == nil {
		return an > bn
	}
	return false
}

// workState 是一个作品在已有记录里的情况。
type workState struct {
	pushed   string            // 推送过时的说明
	canceled bool              // 这个订阅里用户取消过
	mine     *models.FreeWatch // 这个订阅登记、还在等的
	other    *models.FreeWatch // 别处（手动、接口、别的订阅）登记、还在等的
}

// knownWorks 按这个订阅现在的作品键正则，从所有在等的、所有已推送的和这个订阅里用户取消过的记录的标题重算作品键。
func (s *Service) knownWorks(ctx context.Context, row models.FreeWatchSearch, re *regexp.Regexp) (map[string]workState, error) {
	var rows []models.FreeWatch
	q := s.cfg.DB.WithContext(ctx).
		Select("id", "site_name", "torrent_id", "title", "subtitle", "status", "end_reason", "source", "search_id", "size_bytes", "published_at")
	if row.ID != 0 {
		q = q.Where("status IN ? OR (search_id = ? AND status = ? AND end_reason = ?)",
			[]string{models.FreeWatchWatching, models.FreeWatchPushed}, row.ID, models.FreeWatchCanceled, models.FreeWatchEndUser)
	} else {
		// 新建时的试运行：还没有编号，没有「这个订阅里取消过」（search_id 为 0 的是手动、批量、接口登记的）
		q = q.Where("status IN ?", []string{models.FreeWatchWatching, models.FreeWatchPushed})
	}
	err := q.Order("id").Find(&rows).Error
	if err != nil {
		return nil, fmt.Errorf("读取等免费失败: %w", err)
	}
	out := map[string]workState{}
	for i := range rows {
		w := &rows[i]
		k := workKey(re, w.Title, w.Subtitle)
		if k == "" {
			continue
		}
		st := out[k]
		switch {
		case w.Status == models.FreeWatchPushed:
			st.pushed = fmt.Sprintf("#%d，%s", w.ID, w.SiteName)
		case w.Status == models.FreeWatchCanceled:
			if row.ID == 0 || w.SearchID != row.ID {
				continue
			}
			st.canceled = true
		case w.SearchID == row.ID && row.ID != 0 && SourceOf(*w) == SourceSearch:
			st.mine = w
		default:
			st.other = w
		}
		out[k] = st
	}
	return out, nil
}

// sourceText 是记录的来源的写法（登记的那一方）。
func sourceText(w models.FreeWatch) string {
	switch SourceOf(w) {
	case SourceBatch:
		return "网页批量"
	case SourceApp:
		return "App 接口"
	case SourceSearch:
		return "别的搜索订阅"
	}
	return "手动"
}

// hintWatching 是提前检查：搜索结果里显示免费、同站同编号有在等的记录（任何来源）的，记下看到免费的时间，下次检查不晚于现在
// （这一轮的检查先查它们）。dryRun 时只数，不写。返回有几条。
func (s *Service) hintWatching(ctx context.Context, site string, items []v2.TorrentItem, now time.Time, dryRun bool) int {
	var ids []string
	for _, it := range items {
		if it.IsFree() {
			ids = append(ids, it.ID)
		}
	}
	if len(ids) == 0 {
		return 0
	}
	db := s.cfg.DB.WithContext(ctx).Model(&models.FreeWatch{}).
		Where("status = ? AND lower(site_name) = ? AND torrent_id IN ?", models.FreeWatchWatching, strings.ToLower(site), ids)
	if dryRun {
		var n int64
		if err := db.Count(&n).Error; err != nil {
			s.cfg.Logger.Warnf("[等免费] 读取等免费失败: %v", err)
			return 0
		}
		return int(n)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	res := db.Updates(map[string]any{
		"free_hint_at":  now,
		"next_check_at": gorm.Expr("CASE WHEN next_check_at IS NULL OR julianday(next_check_at) > julianday(?) THEN ? ELSE next_check_at END", now, now),
	})
	if res.Error != nil {
		s.cfg.Logger.Warnf("[等免费] 记下 %s 看到免费的种子失败: %v", site, res.Error)
		return 0
	}
	return int(res.RowsAffected)
}

// runDueSearches 跑到点的搜索订阅：每轮最多 searchesPerRound 条（next_run_at 早的先），在每轮检查以前，
// 这样这一轮新登记的、已经免费的种子在同一轮里就能被检查。这个站点这一小时的请求用完时推到下一个整点。
func (s *Service) runDueSearches(ctx context.Context, r *roundState) {
	now := s.cfg.Now()
	var due []models.FreeWatchSearch
	if err := s.cfg.DB.WithContext(ctx).Where("enabled = ? AND next_run_at IS NOT NULL AND julianday(next_run_at) <= julianday(?)", true, now).
		Order("julianday(next_run_at), id").Limit(searchesPerRound).Find(&due).Error; err != nil {
		s.cfg.Logger.Warnf("[等免费] 读取搜索订阅失败: %v", err)
		return
	}
	for _, row := range due {
		if ctx.Err() != nil {
			return
		}
		// 前面几条搜着的时候可能删掉、关掉或者改了：按现在的样子跑
		var cur models.FreeWatchSearch
		if err := s.cfg.DB.WithContext(ctx).Where("id = ? AND enabled = ?", row.ID, true).Limit(1).Find(&cur).Error; err != nil {
			s.cfg.Logger.Warnf("[等免费] 读取搜索订阅失败: %v", err)
			continue
		}
		if cur.ID == 0 {
			continue
		}
		row = cur
		if r.usage.limited(row.SiteName) >= r.st.SiteHourlyRequests {
			next := now.Truncate(time.Hour).Add(time.Hour + s.cfg.Jitter(5*time.Minute))
			s.saveSearchRun(ctx, row.ID, map[string]any{"next_run_at": next, "last_result": "这一小时的请求用完了，下一小时再搜"})
			continue
		}
		r.usage.add(row.SiteName, 0, 0, 1)
		run, err := s.runSearch(ctx, row, false)
		if errors.Is(err, errSearchGone) {
			continue // 搜着的时候删掉或者关掉了：这次的结果不登记，也不记运行结果
		}
		at := s.cfg.Now()
		gap := time.Duration(row.IntervalMinutes) * time.Minute
		if gap <= 0 {
			gap = DefaultSearchInterval * time.Minute
		}
		if err != nil {
			fails := row.Failures + 1
			// 30 分钟、1 小时、2 小时……翻倍，不超过订阅的间隔
			wait := min(gap, searchFailBase<<min(fails-1, 6))
			s.saveSearchRun(ctx, row.ID, map[string]any{
				"last_run_at": at, "next_run_at": at.Add(wait), "failures": fails,
				"last_error": clip(redact.Secrets(err.Error()), 1024),
			})
			s.cfg.Logger.Warnf("[等免费] 搜索订阅「%s」没搜成: %s", row.Name, redact.Secrets(err.Error()))
			continue
		}
		s.saveSearchRun(ctx, row.ID, map[string]any{
			"last_run_at": at, "next_run_at": at.Add(gap + s.cfg.Jitter(gap/5)), "failures": 0, "last_error": "",
			"last_result": clip(run.Summary(), 1024),
		})
	}
}

// 只写还开着的：搜着的时候关掉了的不写运行结果、不排下次运行（关掉时 next_run_at 已清空，再打开时重排）。
func (s *Service) saveSearchRun(ctx context.Context, id uint, fields map[string]any) {
	fields["updated_at"] = s.cfg.Now()
	if err := s.cfg.DB.WithContext(context.WithoutCancel(ctx)).Model(&models.FreeWatchSearch{}).Where("id = ? AND enabled = ?", id, true).
		Updates(fields).Error; err != nil {
		s.cfg.Logger.Warnf("[等免费] 保存搜索订阅的运行结果失败: %v", err)
	}
}

// PreviewSearch 按还没保存的表单试运行一次（不写库、不提前检查）。id 是编辑的那条（新建时为 0）：带上才能算出「替换」。
// 这次搜索计入用量，但不受每小时上限限制（同网页搜索）。
func (s *Service) PreviewSearch(ctx context.Context, in SearchInput, id uint) (*SearchRun, error) {
	var row models.FreeWatchSearch
	if id != 0 {
		// 已有的订阅照正式运行的规则：最长天数改小以后，更大的天数按现在的上限算（列表上的试运行发的是存着的天数）
		in.Days = min(in.Days, s.Settings(ctx).MaxDays)
	}
	if err := s.normalizeSearch(ctx, in, &row, true); err != nil {
		return nil, err
	}
	if id != 0 {
		if _, err := s.GetSearch(ctx, id); err != nil {
			return nil, err
		}
		row.ID = id
	}
	u := &roundUsage{hour: usageHour(s.cfg.Now()), used: map[string]usageCount{}, added: map[string]usageCount{}}
	u.add(row.SiteName, 0, 0, 1)
	defer s.saveUsage(ctx, u, s.cfg.Now())
	run, err := s.runSearch(ctx, row, true)
	if err != nil {
		run.Error = redact.Secrets(err.Error())
	}
	return run, nil
}
