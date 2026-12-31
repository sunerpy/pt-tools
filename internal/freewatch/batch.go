package freewatch

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"

	"gorm.io/gorm"

	ptinternal "github.com/sunerpy/pt-tools/internal"
	"github.com/sunerpy/pt-tools/models"
	v2 "github.com/sunerpy/pt-tools/site/v2"
)

// 批量登记等免费（#935 P1）：网页多选与 App API 用同一份实现。只写 free_watches，从不推送：
// 推送只在检查时（check）发生，照常重读详情、过免费门禁与推送闸门。

// MaxBatchItems 是一次批量登记最多几条。
const MaxBatchItems = 200

// 登记来源（FreeWatch.Source）。
const (
	SourceManual = "manual"
	SourceBatch  = "batch"
	SourceApp    = "app"
)

// 批量登记的结果（BatchItemResult.Result）。
const (
	ResultCreated     = "created"
	ResultWouldCreate = "would_create"
	ResultSkipped     = "skipped"
)

// 跳过的原因（BatchItemResult.Reason，脚本按它判断，写法固定）。
const (
	// SkipInvalid 是站点或编号写得不对
	SkipInvalid = "invalid"
	// SkipDuplicate 是同一批里前面出现过
	SkipDuplicate = "duplicate"
	// SkipSiteUnsupported 是站点没有启用或读不了种子详情
	SkipSiteUnsupported = "site_unsupported"
	// SkipExists 是同站同编号已经有一条等免费的记录（不论状态：到期、取消的要重新等，单个点「等免费」）
	SkipExists = "exists"
	// SkipPushed 是种子记录里推送过（含已归档的）
	SkipPushed = "pushed"
	// SkipBlocked 是拉黑了（对所有条目生效的拉黑）
	SkipBlocked = "blocked"
	// SkipLimit 是在等的满了
	SkipLimit = "limit"
	// SkipRunLimit 是搜索订阅这一次登记的条数到了上限（#935 P3）
	SkipRunLimit = "run_limit"
	// SkipWorkChanged 是要替换的旧记录这期间被取消或已经结束了（#935 P3）
	SkipWorkChanged = "work_changed"
)

// ErrNotWatching 是「这一条已经不在等了」。包着 ErrInvalid：网页仍回 400，App 回 409。
var ErrNotWatching = fmt.Errorf("%w: 这一条已经不在等了", ErrInvalid)

// batchTorrentIDRe 是批量登记接受的种子编号（与 App 推送同一条规则：有的站点驱动把它直接拼进下载地址）。
var batchTorrentIDRe = regexp.MustCompile(`^[A-Za-z0-9._-]{1,128}$`)

// hashRe 是 info hash（v1 的 40 位、v2 的 64 位十六进制）。
var hashRe = regexp.MustCompile(`^(?:[0-9a-f]{40}|[0-9a-f]{64})$`)

// BatchTarget 是一批种子推到哪里、等多久（同单条登记）。
type BatchTarget struct {
	DownloaderID uint   `json:"downloader_id"`
	SavePath     string `json:"save_path"`
	Category     string `json:"category"`
	Tags         string `json:"tags"`
	// Days 是等多久（1 到设置里的最长天数，默认 30；0 是 7 天，最长天数小于 7 时是最长天数）
	Days int `json:"days"`
}

// BatchItem 是一批里的一个种子。标题、体积、H&R、哈希都是可选的（搜索结果里有就带上）。
type BatchItem struct {
	HRKnown     bool   `json:"-"` // 只由服务端搜索结果设置，缺少单种依据时保留整站保护
	Site        string `json:"site"`
	TorrentID   string `json:"torrent_id"`
	Title       string `json:"title"`
	Subtitle    string `json:"subtitle"`
	SizeBytes   int64  `json:"size_bytes"`
	HasHR       bool   `json:"has_hr"`
	HRSeedTimeH int    `json:"hr_seed_time_h"`
	InfoHash    string `json:"info_hash"`
	// Free 是搜索结果里看到它免费：只决定先查谁（记成 free_hint_at），推送前照样重读详情
	Free bool `json:"free"`

	// 下面几项只给搜索订阅用（#935 P3），接口带不进来
	searchID    uint
	workKey     string
	publishedAt *time.Time
	// replaces 是要换掉的、同一订阅登记还在等的同一作品的记录
	replaces uint
}

// BatchInput 是一次批量登记。DryRun 为真时只算不写；Source 由接口层填，用户填不了。
type BatchInput struct {
	BatchTarget
	Items  []BatchItem `json:"items"`
	DryRun bool        `json:"dry_run"`
	Source string      `json:"-"`
	// maxCreate 不为 0 时，新登记加替换的条数到了它就停（搜索订阅的每次上限，#935 P3）
	maxCreate int
}

// BatchItemResult 是一条的结果：created（登记了）、would_create（试算：会登记）或 skipped（跳过，Reason 写原因）。
type BatchItemResult struct {
	Site      string `json:"site"`
	TorrentID string `json:"torrent_id"`
	Title     string `json:"title"`
	SizeBytes int64  `json:"size_bytes"`
	Result    string `json:"result"`
	Reason    string `json:"reason,omitempty"`
	Message   string `json:"message,omitempty"`
	// ID 是新记录的编号；exists 时是已有的那条
	ID uint `json:"id,omitempty"`
	// Replaces 是这一条要换掉的旧记录（只有搜索订阅会有，#935 P3）
	Replaces uint `json:"replaces,omitempty"`
}

// BatchResult 是一次批量登记的汇总。试算与正式登记用同一段判断：没有并发改动时两次的汇总相同。
type BatchResult struct {
	DryRun bool `json:"dry_run"`
	Total  int  `json:"total"`
	// Created 是登记了几条（试算时是会登记几条）
	Created int            `json:"created"`
	Skipped map[string]int `json:"skipped"`
	// TotalSizeBytes 是登记（或会登记）的合计体积；UnknownSize 是其中体积不明的个数
	TotalSizeBytes int64 `json:"total_size_bytes"`
	UnknownSize    int   `json:"unknown_size"`
	// Watching 是登记以后在等的条数（试算时是登记以前）；Limit 是最多同时在等几条
	Watching int64             `json:"watching"`
	Limit    int               `json:"limit"`
	Items    []BatchItemResult `json:"items"`
}

// HRFunc 给出站点级的 H&R：站点定义开了 H&R 时为真，hours 是这个体积的做种要求（未知时为 0）。
type HRFunc func(site string, sizeBytes int64) (siteHR bool, hours int)

// 单条与批量登记都保存当时的两种来源。站点时长是标记种子的兜底，不决定有没有标记。
func (s *Service) watchHR(site string, size int64, marked, known bool, hours int) (models.HRSource, bool, int) {
	def, _ := v2.GetDefinitionRegistry().Get(site)
	if def == nil && s.cfg.HR == nil {
		return models.HRSource{}, marked, hours
	}
	p := ptinternal.HRPolicyFor(s.cfg.DB, site, def)
	if s.cfg.HR != nil {
		wide, h := s.cfg.HR(site, size)
		p.SiteWide = wide
		if hours == 0 {
			hours = h
		}
	}
	src := p.Source(marked)
	if !known && !marked {
		src.HRMarked = nil
	}
	hasHR := marked || p.SiteApplies() || (p.SiteWide && !known)
	if !hasHR {
		hours = 0
	} else if s.cfg.HR == nil {
		// 客户端传入的时长只能加强保护。
		hours = max(hours, ptinternal.HRSeedTimeH(site, def, size))
	}
	return src, hasHR, hours
}

func (t *BatchTarget) normalize(st Settings) {
	t.SavePath, t.Category, t.Tags = clip(t.SavePath, 1024), clip(t.Category, 128), clip(t.Tags, 255)
	if t.Days == 0 {
		t.Days = st.DefaultDays()
	}
}

// CreateBatch 批量登记等免费：逐条判断能不能登记（见 Skip* 的顺序），试算时只给结果，正式登记在一个事务里写入
// （出错整批都不写）。整个请求不对（没有条目、超过 MaxBatchItems 条、下载器不对、天数越界）时返回 ErrInvalid。
func (s *Service) CreateBatch(ctx context.Context, in BatchInput) (*BatchResult, error) {
	if len(in.Items) == 0 {
		return nil, fmt.Errorf("%w: 要带上种子", ErrInvalid)
	}
	// 条数上限只管网页、接口的批量请求；搜索订阅一页的结果可能更多（Gazelle 站点按种子展开），由每次最多登记几条限住
	if in.maxCreate == 0 && len(in.Items) > MaxBatchItems {
		return nil, fmt.Errorf("%w: 一次最多 %d 条", ErrInvalid, MaxBatchItems)
	}
	st := s.Settings(ctx)
	in.normalize(st)
	if in.Days < 1 || in.Days > st.MaxDays {
		return nil, fmt.Errorf("%w: 等多久要在 1 到 %d 天之间", ErrInvalid, st.MaxDays)
	}
	if in.DownloaderID == 0 {
		return nil, fmt.Errorf("%w: 要选下载器", ErrInvalid)
	}
	db := s.cfg.DB.WithContext(ctx)
	var dl models.DownloaderSetting
	if err := db.Where("id = ?", in.DownloaderID).Limit(1).Find(&dl).Error; err != nil {
		return nil, fmt.Errorf("读取下载器失败: %w", err)
	}
	if dl.ID == 0 {
		return nil, fmt.Errorf("%w: 下载器不存在", ErrInvalid)
	}
	if !dl.Enabled {
		return nil, fmt.Errorf("%w: 下载器 %s 没有启用", ErrInvalid, dl.Name)
	}
	source := in.Source
	if source == "" {
		source = SourceBatch
	}
	s.createMu.Lock()
	defer s.createMu.Unlock()
	if err := s.searchStillOn(ctx, in); err != nil {
		return nil, err
	}
	var watching int64
	if err := db.Model(&models.FreeWatch{}).Where("status = ?", models.FreeWatchWatching).Count(&watching).Error; err != nil {
		return nil, fmt.Errorf("读取等免费失败: %w", err)
	}
	known, err := s.batchKnown(ctx, in.Items)
	if err != nil {
		return nil, err
	}

	now := s.cfg.Now()
	res := &BatchResult{DryRun: in.DryRun, Total: len(in.Items), Skipped: map[string]int{}, Limit: st.MaxWatching, Watching: watching}
	seen := map[string]bool{}
	// 同一批里每个站点只问一次能不能等免费（生产的 Site 每次都读站点表）
	supported := map[string]bool{}
	siteOK := func(site string) bool {
		if v, ok := supported[site]; ok {
			return v
		}
		v := s.Supports(site)
		supported[site] = v
		return v
	}
	var rows []*models.FreeWatch
	var rowItems []int  // rows[i] 对应 res.Items 的下标
	var replaces []uint // rows[i] 要换掉的旧记录（0 是不换）
	adding := int64(0)  // 新增的（不含替换：替换不占在等的名额）
	for _, raw := range in.Items {
		it := raw
		// 站点按小写认（站点定义的编号都是小写）：判断能不能等、查重与写进记录用同一个写法，后台检查才找得到站点
		it.Site, it.TorrentID = strings.ToLower(strings.TrimSpace(it.Site)), strings.TrimSpace(it.TorrentID)
		it.Title, it.Subtitle = clip(it.Title, 512), clip(it.Subtitle, 512)
		it.SizeBytes, it.HRSeedTimeH = max(it.SizeBytes, 0), max(it.HRSeedTimeH, 0)
		r := BatchItemResult{Site: it.Site, TorrentID: it.TorrentID, Title: it.Title, SizeBytes: it.SizeBytes, Result: ResultSkipped}
		key := it.Site + "|" + it.TorrentID
		hash := strings.ToLower(strings.TrimSpace(it.InfoHash))
		if !hashRe.MatchString(hash) {
			hash = ""
		}
		skip := func(reason, msg string, id uint) {
			r.Reason, r.Message, r.ID = reason, msg, id
			res.Skipped[reason]++
		}
		valid := it.Site != "" && len(it.Site) <= 64 && batchTorrentIDRe.MatchString(it.TorrentID)
		dup := valid && seen[key]
		if valid {
			seen[key] = true
		}
		switch {
		case !valid:
			skip(SkipInvalid, "站点要填；编号只能是字母、数字与 ._-", 0)
		case dup:
			skip(SkipDuplicate, "这一批里前面已经有这个种子", 0)
		case !siteOK(it.Site):
			skip(SkipSiteUnsupported, "站点没有启用或读不了种子详情，不能等免费", 0)
		case known.watch[key] != nil:
			w := known.watch[key]
			skip(SkipExists, fmt.Sprintf("已经有一条（#%d，%s）", w.ID, statusText(w.Status)), w.ID)
		case known.pushed[key] != "":
			skip(SkipPushed, known.pushed[key], 0)
		case hash != "" && known.pushedHash[hash] != "":
			skip(SkipPushed, known.pushedHash[hash], 0)
		case known.blocked[key] != "":
			skip(SkipBlocked, known.blocked[key], 0)
		case in.maxCreate > 0 && len(rows) >= in.maxCreate:
			skip(SkipRunLimit, fmt.Sprintf("这一次已经登记了 %d 条，到了每次的上限", in.maxCreate), 0)
		case it.replaces == 0 && watching+adding >= int64(st.MaxWatching):
			skip(SkipLimit, fmt.Sprintf("在等的已经有 %d 条了，先取消一些", st.MaxWatching), 0)
		default:
			src, hasHR, hours := s.watchHR(it.Site, it.SizeBytes, it.HasHR, it.HRKnown, it.HRSeedTimeH)
			next := now
			var hint *time.Time
			if it.Free {
				hint = &now
			}
			rows = append(rows, &models.FreeWatch{
				SiteName: it.Site, TorrentID: it.TorrentID, Title: it.Title, Subtitle: it.Subtitle, SizeBytes: it.SizeBytes,
				HRSource: src, HasHR: hasHR, HRSeedTimeH: hours, DownloaderID: in.DownloaderID, SavePath: in.SavePath,
				Category: in.Category, Tags: in.Tags, Status: models.FreeWatchWatching, NextCheckAt: &next,
				ExpiresAt: now.Add(time.Duration(in.Days) * 24 * time.Hour), Message: "等第一次检查",
				Source: source, KnownHash: hash, FreeHintAt: hint, CreatedAt: now, UpdatedAt: now,
				SearchID: it.searchID, WorkKey: it.workKey, PublishedAt: it.publishedAt,
			})
			rowItems = append(rowItems, len(res.Items))
			replaces = append(replaces, it.replaces)
			if it.replaces == 0 {
				adding++
			}
			r.Replaces = it.replaces
			r.Result = ResultWouldCreate
			res.Created++
			res.TotalSizeBytes += it.SizeBytes
			if it.SizeBytes <= 0 {
				res.UnknownSize++
			}
		}
		res.Items = append(res.Items, r)
	}
	if in.DryRun || len(rows) == 0 {
		return res, nil
	}
	changed, err := s.saveBatch(ctx, rows, replaces, now)
	if err != nil {
		return nil, fmt.Errorf("保存等免费失败: %w", err)
	}
	for i, row := range rows {
		it := &res.Items[rowItems[i]]
		if changed[i] {
			// 要换掉的旧记录这期间被取消或已经结束：这一条不登记
			it.Result, it.Reason, it.Message, it.ID = ResultSkipped, SkipWorkChanged, "要换掉的那条已经不在等了，这次不登记", 0
			res.Created--
			res.Skipped[SkipWorkChanged]++
			res.TotalSizeBytes -= row.SizeBytes
			if row.SizeBytes <= 0 {
				res.UnknownSize--
			}
			continue
		}
		it.Result, it.ID = ResultCreated, row.ID
		if replaces[i] == 0 {
			res.Watching++
		}
	}
	return res, nil
}

// errSearchGone 是搜索订阅在这次运行当中被删掉或者关掉了：这一批不登记。
var errSearchGone = errors.New("搜索订阅已经删掉或者关掉了")

// searchStillOn 在 createMu 里确认这一批所属的搜索订阅还在、还开着（DeleteSearch 也持着 createMu，两者互斥）：
// 搜索当中删掉订阅并取消它在等的，这次运行就不会再登记。试运行不查。
func (s *Service) searchStillOn(ctx context.Context, in BatchInput) error {
	if in.DryRun {
		return nil
	}
	var id uint
	for _, it := range in.Items {
		if it.searchID != 0 {
			id = it.searchID
			break
		}
	}
	if id == 0 {
		return nil
	}
	var n int64
	if err := s.cfg.DB.WithContext(ctx).Model(&models.FreeWatchSearch{}).Where("id = ? AND enabled = ?", id, true).Count(&n).Error; err != nil {
		return fmt.Errorf("读取搜索订阅失败: %w", err)
	}
	if n == 0 {
		return errSearchGone
	}
	return nil
}

// saveBatch 在一个事务里写一批记录（出错整批都不写）。要替换旧记录的（搜索订阅，#935 P3）先把旧的记成被换掉
// （只改仍在等的），再插入新的，再在旧的说明里写上新记录的编号；旧的已经不在等时这一条不插入，changed[i] 为真。
// 有替换时同时拿 mu（调用方持着 createMu，顺序固定先 createMu 后 mu），和检查、取消串行。
func (s *Service) saveBatch(ctx context.Context, rows []*models.FreeWatch, replaces []uint, now time.Time) ([]bool, error) {
	changed := make([]bool, len(rows))
	var plain []*models.FreeWatch
	hasReplace := false
	for i, row := range rows {
		if replaces[i] == 0 {
			plain = append(plain, row)
		} else {
			hasReplace = true
		}
	}
	if hasReplace {
		s.mu.Lock()
		defer s.mu.Unlock()
	}
	err := s.cfg.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if len(plain) > 0 {
			if err := tx.CreateInBatches(plain, 100).Error; err != nil {
				return err
			}
		}
		for i, row := range rows {
			old := replaces[i]
			if old == 0 {
				continue
			}
			res := tx.Model(&models.FreeWatch{}).Where("id = ? AND status = ?", old, models.FreeWatchWatching).Updates(map[string]any{
				"status": models.FreeWatchCanceled, "end_reason": models.FreeWatchEndReplaced, "next_check_at": nil, "updated_at": now,
			})
			if res.Error != nil {
				return res.Error
			}
			if res.RowsAffected == 0 {
				changed[i] = true
				continue
			}
			if err := tx.Create(row).Error; err != nil {
				return err
			}
			msg := clip(fmt.Sprintf("换成同一作品的新版本「%s」（#%d）", row.Title, row.ID), 1024)
			if err := tx.Model(&models.FreeWatch{}).Where("id = ?", old).Update("message", msg).Error; err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return changed, nil
}

// batchKnown 是一批种子在库里已有的情况：等免费的记录（任何状态，取最新的一条）、推送过的种子记录（含已归档的）、
// 对所有条目生效的拉黑。三张表各查一次，再按小写站点名对。
type batchKnownSet struct {
	watch      map[string]*models.FreeWatch
	pushed     map[string]string // 键是「站点|编号」，值是说明
	pushedHash map[string]string // 键是小写哈希（搜索结果给了哈希时按它认）
	blocked    map[string]string
}

func (s *Service) batchKnown(ctx context.Context, items []BatchItem) (batchKnownSet, error) {
	out := batchKnownSet{watch: map[string]*models.FreeWatch{}, pushed: map[string]string{}, pushedHash: map[string]string{}, blocked: map[string]string{}}
	ids := make([]string, 0, len(items))
	var hashes []string
	for _, it := range items {
		if id := strings.TrimSpace(it.TorrentID); id != "" {
			ids = append(ids, id)
		}
		if h := strings.ToLower(strings.TrimSpace(it.InfoHash)); hashRe.MatchString(h) {
			hashes = append(hashes, h)
		}
	}
	if len(ids) == 0 {
		return out, nil
	}
	db := s.cfg.DB.WithContext(ctx)
	var watches []models.FreeWatch
	if err := db.Where("torrent_id IN ?", ids).Order("id").Find(&watches).Error; err != nil {
		return out, fmt.Errorf("读取等免费失败: %w", err)
	}
	for i := range watches {
		w := &watches[i]
		out.watch[strings.ToLower(w.SiteName)+"|"+w.TorrentID] = w // 按编号从小到大：最后留下最新的一条
	}
	// 推送过的种子记录：RSS 建的记录 torrent_id 可能是 RSS 条目的 GUID（NexusPHP 是 40 位哈希），站内编号在 detail_id；
	// 下完 14 天以后记录搬进归档表。两张表都按 torrent_id、detail_id 查，有哈希时再按哈希查
	type pushedRow struct {
		SiteName       string
		TorrentID      string
		DetailID       string
		TorrentHash    *string
		DownloadSource string
		DownloaderName string
	}
	collect := func(rows []pushedRow) {
		for _, p := range rows {
			msg := pushedText(p.DownloadSource, p.DownloaderName)
			site := strings.ToLower(p.SiteName)
			for _, id := range []string{p.TorrentID, p.DetailID} {
				if id != "" {
					out.pushed[site+"|"+id] = msg
				}
			}
			if p.TorrentHash != nil && *p.TorrentHash != "" {
				out.pushedHash[strings.ToLower(*p.TorrentHash)] = msg
			}
		}
	}
	for _, table := range []string{"torrent_infos", "torrent_info_archives"} {
		if !db.Migrator().HasTable(table) {
			continue
		}
		var rows []pushedRow
		q := db.Table(table).Select("site_name, torrent_id, detail_id, torrent_hash, download_source, downloader_name").
			Where("is_pushed = ?", true)
		if len(hashes) > 0 {
			q = q.Where("torrent_id IN ? OR detail_id IN ? OR lower(torrent_hash) IN ?", ids, ids, hashes)
		} else {
			q = q.Where("torrent_id IN ? OR detail_id IN ?", ids, ids)
		}
		if err := q.Scan(&rows).Error; err != nil {
			return out, fmt.Errorf("读取种子记录失败: %w", err)
		}
		collect(rows)
	}
	if db.Migrator().HasTable(&models.MediaTorrentBlock{}) {
		var blocks []models.MediaTorrentBlock
		if err := db.Where("torrent_id IN ? AND tmdb_id = 0", ids).Find(&blocks).Error; err != nil {
			return out, fmt.Errorf("读取拉黑记录失败: %w", err)
		}
		for _, b := range blocks {
			msg := "拉黑了"
			if b.Reason != "" {
				msg += "：" + b.Reason
			}
			out.blocked[strings.ToLower(b.SiteName)+"|"+b.TorrentID] = msg
		}
	}
	return out, nil
}

// pushedText 是「推送过」的说明：经哪里推的、推到了哪台下载器。
func pushedText(source, downloader string) string {
	msg := "种子记录里推送过"
	var parts []string
	if source != "" {
		parts = append(parts, "来源 "+source)
	}
	if downloader != "" {
		parts = append(parts, "下载器 "+downloader)
	}
	if len(parts) > 0 {
		msg += "（" + strings.Join(parts, "，") + "）"
	}
	return msg
}

// statusText 是记录状态的中文写法。
func statusText(status string) string {
	switch status {
	case models.FreeWatchWatching:
		return "在等"
	case models.FreeWatchPushed:
		return "已推送"
	case models.FreeWatchExpired:
		return "到期了"
	case models.FreeWatchCanceled:
		return "取消了"
	case models.FreeWatchFailed:
		return "不再等"
	}
	return status
}

// SourceOf 是记录的来源：以前的记录是空串，按 manual 算。
func SourceOf(w models.FreeWatch) string {
	if w.Source == "" {
		return SourceManual
	}
	return w.Source
}

// CancelWithReason 取消一条在等的；reason 最多 100 个字，写进说明（「取消了：已入库」）。没有这条返回 ErrNotFound，
// 已经不在等了返回 ErrNotWatching。
func (s *Service) CancelWithReason(ctx context.Context, id uint, reason string) (*models.FreeWatch, error) {
	reason = strings.TrimSpace(reason)
	if n := []rune(reason); len(n) > 100 {
		return nil, fmt.Errorf("%w: 原因最多 100 个字", ErrInvalid)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	row, err := s.watching(ctx, id)
	if err != nil {
		return nil, err
	}
	msg := "取消了"
	if reason != "" {
		msg += "：" + reason
	}
	return s.finish(ctx, row, models.FreeWatchCanceled, models.FreeWatchEndUser, msg, "", false)
}

// Query 是分页列出等免费的条件。Status、Source 为空时不筛；Source 是 manual 时也认以前空串的记录；
// Site 不分大小写；Keyword 在标题里找（最多 100 个字）。
type Query struct {
	Status, Source, Site, TorrentID, Keyword string
	// SearchID 不为 0 时只列这条搜索订阅登记的（#935 P3）
	SearchID      uint
	Limit, Offset int
}

// PageResult 是一页记录、合计条数与各状态的条数（各状态的条数不受筛选影响）。
type PageResult struct {
	Items  []models.FreeWatch
	Total  int64
	Counts Counts
}

// Page 分页列出等免费的记录，新建的在前。
func (s *Service) Page(ctx context.Context, q Query) (*PageResult, error) {
	db := s.cfg.DB.WithContext(ctx)
	tx := db.Model(&models.FreeWatch{})
	if q.Status != "" {
		tx = tx.Where("status = ?", q.Status)
	}
	switch q.Source {
	case "":
	case SourceManual:
		tx = tx.Where("source IN ?", []string{"", SourceManual})
	default:
		tx = tx.Where("source = ?", q.Source)
	}
	if q.Site != "" {
		tx = tx.Where("lower(site_name) = ?", strings.ToLower(q.Site))
	}
	if q.TorrentID != "" {
		tx = tx.Where("torrent_id = ?", q.TorrentID)
	}
	if q.SearchID > 0 {
		tx = tx.Where("search_id = ?", q.SearchID)
	}
	if kw := strings.TrimSpace(q.Keyword); kw != "" {
		if len([]rune(kw)) > 100 {
			return nil, fmt.Errorf("%w: 关键词最多 100 个字", ErrInvalid)
		}
		esc := strings.NewReplacer(`\`, `\\`, "%", `\%`, "_", `\_`).Replace(kw)
		tx = tx.Where(`title LIKE ? ESCAPE '\'`, "%"+esc+"%")
	}
	var total int64
	if err := tx.Count(&total).Error; err != nil {
		return nil, fmt.Errorf("读取等免费失败: %w", err)
	}
	limit := q.Limit
	if limit <= 0 {
		limit = 20
	}
	var rows []models.FreeWatch
	if err := tx.Order("created_at DESC, id DESC").Limit(limit).Offset(max(q.Offset, 0)).Find(&rows).Error; err != nil {
		return nil, fmt.Errorf("读取等免费失败: %w", err)
	}
	if rows == nil {
		rows = []models.FreeWatch{}
	}
	counts, err := s.counts(ctx)
	if err != nil {
		return nil, err
	}
	return &PageResult{Items: rows, Total: total, Counts: counts}, nil
}

// StatusCounts 是各状态的条数。
func (s *Service) StatusCounts(ctx context.Context) (Counts, error) { return s.counts(ctx) }

// counts 是各状态的条数。
func (s *Service) counts(ctx context.Context) (Counts, error) {
	var groups []struct {
		Status string
		N      int64
	}
	if err := s.cfg.DB.WithContext(ctx).Model(&models.FreeWatch{}).Select("status, count(*) AS n").Group("status").Scan(&groups).Error; err != nil {
		return nil, fmt.Errorf("读取等免费失败: %w", err)
	}
	counts := Counts{}
	for _, g := range groups {
		counts[g.Status] = g.N
	}
	return counts, nil
}
