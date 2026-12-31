package guard

import (
	"context"
	"fmt"
	"math"
	"strings"
	"time"

	"gorm.io/gorm"

	"github.com/sunerpy/pt-tools/models"
	v2 "github.com/sunerpy/pt-tools/site/v2"
	"github.com/sunerpy/pt-tools/thirdpart/downloader"
)

// 单站归属与计费分类（B2）。下载器里每个种子只算给一个站点（暂停也按同一个规则）：
//  1. pt-tools 的记录（torrent_infos、torrent_info_archives、刷流记录）里有这个哈希的站点只有一个 → 就是它；
//  2. 有多个站点 → tracker 解析出的站点（在这几个之中时）；解析不出或不在其中 → 最近一次推送的那条记录的站点；
//  3. 没有记录 → tracker 解析出的站点；
//  4. 再没有 → 分类或标签等于某个站点名；
//  5. 都没有 → 不归属，不计入任何站点。
//
// 计费分类按这一刻的优惠事实，不看入场时是否要求免费（require_free 只是入场条件，免费到期后不会清零，不能当免费的证据）。

// recordKind 是 pt-tools 记录的来源。
type recordKind int

const (
	kindInfo recordKind = iota
	kindArchive
	kindBrush
)

// record 是 pt-tools 推送过的一条记录里归属与计费要用的几项。
type record struct {
	kind      recordKind
	site      string
	torrentID string
	at        time.Time
	// torrent_infos 与归档的优惠
	freeLevel    string
	freeValidity string
	freeEnd      *time.Time
	// 刷流记录自己的优惠
	discount  string
	freeEndAt *time.Time
}

// infoKey 是 (站点, 种子编号)。
func infoKey(site, torrentID string) string { return site + "|" + torrentID }

// recordSet 是一批哈希的全部记录，加上刷流记录对应的 torrent_infos 行（按站点与种子编号）。
type recordSet struct {
	byHash map[string][]record
	infoBy map[string]record
}

const queryChunk = 400

func chunks(list []string, n int) [][]string {
	var out [][]string
	for len(list) > 0 {
		k := min(n, len(list))
		out = append(out, list[:k])
		list = list[k:]
	}
	return out
}

type infoRow struct {
	SiteName     string
	TorrentID    string
	TorrentHash  *string
	FreeLevel    string
	FreeValidity string
	FreeEndTime  *time.Time
	PushTime     *time.Time
	CreatedAt    time.Time
}

type archiveRow struct {
	SiteName          string
	TorrentID         string
	TorrentHash       *string
	FreeLevel         string
	FreeValidity      string
	FreeEndTime       *time.Time
	PushTime          *time.Time
	OriginalCreatedAt time.Time
}

func (r infoRow) record(kind recordKind, created time.Time) record {
	at := created
	if r.PushTime != nil {
		at = *r.PushTime
	}
	return record{
		kind: kind, site: normSite(r.SiteName), torrentID: r.TorrentID, at: at.UTC(),
		freeLevel: r.FreeLevel, freeValidity: r.FreeValidity, freeEnd: r.FreeEndTime,
	}
}

// loadRecords 读出这些哈希（小写）在 pt-tools 里的全部记录。db 可以是事务。
func loadRecords(ctx context.Context, db *gorm.DB, hashes []string) (recordSet, error) {
	set := recordSet{byHash: map[string][]record{}, infoBy: map[string]record{}}
	if len(hashes) == 0 {
		return set, nil
	}
	db = db.WithContext(ctx)
	add := func(hash *string, r record) {
		if hash == nil {
			return
		}
		h := strings.ToLower(strings.TrimSpace(*hash))
		if h != "" && r.site != "" {
			set.byHash[h] = append(set.byHash[h], r)
		}
	}
	type brushRow struct {
		SiteName  string
		TorrentID string
		InfoHash  string
		Discount  string
		FreeEndAt *time.Time
		AddedAt   time.Time
	}
	var brushes []brushRow
	for _, part := range chunks(hashes, queryChunk) {
		var infos []infoRow
		if err := db.Model(&models.TorrentInfo{}).
			Select("site_name", "torrent_id", "torrent_hash", "free_level", "free_validity", "free_end_time", "push_time", "created_at").
			Where("LOWER(torrent_hash) IN ?", part).Find(&infos).Error; err != nil {
			return set, fmt.Errorf("读取种子记录失败: %w", err)
		}
		for _, r := range infos {
			rec := r.record(kindInfo, r.CreatedAt)
			add(r.TorrentHash, rec)
			set.infoBy[infoKey(rec.site, rec.torrentID)] = rec
		}
		var archived []archiveRow
		if err := db.Model(&models.TorrentInfoArchive{}).
			Select("site_name", "torrent_id", "torrent_hash", "free_level", "free_validity", "free_end_time", "push_time", "original_created_at").
			Where("LOWER(torrent_hash) IN ?", part).Find(&archived).Error; err != nil {
			return set, fmt.Errorf("读取归档的种子记录失败: %w", err)
		}
		for _, r := range archived {
			info := infoRow{
				SiteName: r.SiteName, TorrentID: r.TorrentID, FreeLevel: r.FreeLevel, FreeValidity: r.FreeValidity,
				FreeEndTime: r.FreeEndTime, PushTime: r.PushTime,
			}
			rec := info.record(kindArchive, r.OriginalCreatedAt)
			add(r.TorrentHash, rec)
			if _, ok := set.infoBy[infoKey(rec.site, rec.torrentID)]; !ok {
				set.infoBy[infoKey(rec.site, rec.torrentID)] = rec
			}
		}
		var bs []brushRow
		if err := db.Model(&models.BrushTorrent{}).
			Select("site_name", "torrent_id", "info_hash", "discount", "free_end_at", "added_at").
			Where("LOWER(info_hash) IN ?", part).Find(&bs).Error; err != nil {
			return set, fmt.Errorf("读取刷流记录失败: %w", err)
		}
		brushes = append(brushes, bs...)
	}
	// 刷流种子按同站点同种子编号的 torrent_infos 行分类（刷流推送时写进去的优惠快照）：哈希没记上的那一行另外按编号读
	missing := map[string][]string{}
	for _, b := range brushes {
		site := normSite(b.SiteName)
		h := b.InfoHash
		add(&h, record{kind: kindBrush, site: site, torrentID: b.TorrentID, at: b.AddedAt.UTC(), discount: b.Discount, freeEndAt: b.FreeEndAt})
		if _, ok := set.infoBy[infoKey(site, b.TorrentID)]; !ok && b.TorrentID != "" {
			missing[b.SiteName] = append(missing[b.SiteName], b.TorrentID)
		}
	}
	for site, ids := range missing {
		for _, part := range chunks(ids, queryChunk) {
			var infos []infoRow
			if err := db.Model(&models.TorrentInfo{}).
				Select("site_name", "torrent_id", "torrent_hash", "free_level", "free_validity", "free_end_time", "push_time", "created_at").
				Where("site_name = ? AND torrent_id IN ?", site, part).Find(&infos).Error; err != nil {
				return set, fmt.Errorf("读取刷流种子的记录失败: %w", err)
			}
			for _, r := range infos {
				rec := r.record(kindInfo, r.CreatedAt)
				set.infoBy[infoKey(rec.site, rec.torrentID)] = rec
			}
		}
	}
	return set, nil
}

// attribute 按单站归属规则找出种子归哪个站点；不归属任何站点时返回空串。
func attribute(t downloader.Torrent, recs []record, resolver *v2.TrackerResolver) string {
	sites := map[string]bool{}
	for _, r := range recs {
		sites[r.site] = true
	}
	trackerSite := ""
	if id, ok := resolver.Resolve(t.Tracker); ok {
		trackerSite = normSite(id)
	}
	switch {
	case len(sites) == 1:
		for s := range sites {
			return s
		}
	case len(sites) > 1:
		if trackerSite != "" && sites[trackerSite] {
			return trackerSite
		}
		latest := recs[0]
		for _, r := range recs[1:] {
			if r.at.After(latest.at) {
				latest = r
			}
		}
		return latest.site
	}
	if trackerSite != "" {
		return trackerSite
	}
	for _, name := range labelsOf(t) {
		if def, ok := resolver.Definition(name); ok {
			return normSite(def.ID)
		}
	}
	return ""
}

// labelsOf 是种子的分类与各个标签（小写）。
func labelsOf(t downloader.Torrent) []string {
	var out []string
	for _, raw := range append([]string{t.Category, t.Label}, strings.Split(t.Tags, ",")...) {
		if v := normSite(raw); v != "" {
			out = append(out, v)
		}
	}
	return out
}

// billingRate 是归属于 site 的这个种子此刻每下载一个字节站点计几个字节（0–1）：没有这个站点的 pt-tools 记录时按 1。
func billingRate(site string, recs []record, set recordSet, now time.Time) float64 {
	var brush, latest *record
	for i := range recs {
		r := &recs[i]
		if r.site != site {
			continue
		}
		if r.kind == kindBrush {
			if brush == nil || r.at.After(brush.at) {
				brush = r
			}
			continue
		}
		if latest == nil || r.at.After(latest.at) {
			latest = r
		}
	}
	if brush != nil {
		// 刷流推送经过 pushTorrent，优惠快照写进了同站点同种子编号的 torrent_infos；找不到那一行才看刷流记录自己的
		if info, ok := set.infoBy[infoKey(site, brush.torrentID)]; ok {
			return infoRate(info.freeLevel, info.freeValidity, info.freeEnd, now)
		}
		return brushRate(brush.discount, brush.freeEndAt, now)
	}
	if latest != nil {
		return infoRate(latest.freeLevel, latest.freeValidity, latest.freeEnd, now)
	}
	return 1
}

// infoRate 是 torrent_infos（与归档）一行的计费比例：长期免费，或免费到结束时间以前且是免费一级 → 0；
// 不免费或免费已到期 → 按优惠一级的比例（免费一级到期后按 1）；有效性未知（含没按新规则验证过的旧记录）→ 1。
func infoRate(level, validity string, end *time.Time, now time.Time) float64 {
	canon := models.CanonicalFreeLevel(level)
	free := v2.IsFreeTorrent(v2.DiscountLevel(canon))
	switch v2.FreeValidity(validity) {
	case v2.FreePermanent:
		if free {
			return 0
		}
		return levelRate(canon)
	case v2.FreeUntil:
		if free {
			if end != nil && now.Before(*end) {
				return 0
			}
			return 1
		}
		return levelRate(canon)
	case v2.FreeNotFree:
		if free {
			return 1
		}
		return levelRate(canon)
	}
	return 1
}

// brushRate 是只有刷流记录时的计费比例：免费且现在早于结束时间 → 0；免费但没有结束时间 → 结束时间未知，按 1
// （任务不要求只收免费时准入会放行结束时间未知的免费种，不能推断成永久免费）；免费已到期 → 1；不是免费 → 按优惠比例。
func brushRate(discount string, end *time.Time, now time.Time) float64 {
	canon := models.CanonicalFreeLevel(discount)
	if v2.IsFreeTorrent(v2.DiscountLevel(canon)) {
		if end != nil && now.Before(*end) {
			return 0
		}
		return 1
	}
	return levelRate(canon)
}

// levelRate 按规范优惠档算下载的计费比例；新旧两套写法先经 CanonicalFreeLevel 换算，认不出的按 1。
func levelRate(canon string) float64 {
	if _, known := models.FreeLevelAliases[canon]; !known {
		return 1
	}
	return v2.DiscountLevel(canon).GetDownloadRatio()
}

// splitBillable 按比例把下载字节分成计费与不计费两份。
func splitBillable(delta int64, rate float64) (billable, free int64) {
	rate = min(max(rate, 0), 1)
	billable = int64(math.Round(float64(delta) * rate))
	return billable, delta - billable
}
