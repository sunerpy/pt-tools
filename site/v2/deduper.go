package v2

import (
	"slices"
	"time"
)

// Deduper removes duplicate torrents based on InfoHash
type Deduper struct{}

// NewDeduper creates a new Deduper
func NewDeduper() *Deduper {
	return &Deduper{}
}

// Deduplicate removes duplicate torrents, keeping the best version of each
func (d *Deduper) Deduplicate(items []TorrentItem) []TorrentItem {
	if len(items) == 0 {
		return items
	}

	// Group by InfoHash
	byHash := make(map[string][]TorrentItem)
	noHash := make([]TorrentItem, 0)

	for _, item := range items {
		if item.InfoHash == "" {
			noHash = append(noHash, item)
			continue
		}
		byHash[item.InfoHash] = append(byHash[item.InfoHash], item)
	}

	// Merge duplicates
	result := make([]TorrentItem, 0, len(byHash)+len(noHash))

	for _, group := range byHash {
		merged := d.mergeDuplicates(group)
		result = append(result, merged)
	}

	// Add items without InfoHash (can't deduplicate these)
	result = append(result, noHash...)

	return result
}

// mergeDuplicates merges a group of duplicate torrents into one
func (d *Deduper) mergeDuplicates(items []TorrentItem) TorrentItem {
	if len(items) == 1 {
		return items[0]
	}

	// Custom ratios belong to a particular site. Keep its identity and
	// links together with the winning offer instead of copying it to another site.
	winner := 0
	custom := slices.ContainsFunc(items, func(item TorrentItem) bool { return item.PromotionRatios != nil })
	if custom {
		now := time.Now()
		for i := 1; i < len(items); i++ {
			a, b := items[i].BillingRatios(now), items[winner].BillingRatios(now)
			if a.Download < 0 {
				continue
			}
			if b.Download < 0 || a.Download < b.Download || (a.Download == b.Download && a.Upload > b.Upload) {
				winner = i
			}
		}
	}
	best := items[winner]
	for i, item := range items {
		if i == winner {
			continue
		}

		// Keep the one with more seeders
		if item.Seeders > best.Seeders {
			best.Seeders = item.Seeders
		}

		// Keep the one with more leechers
		if item.Leechers > best.Leechers {
			best.Leechers = item.Leechers
		}

		// Keep the one with more snatched
		if item.Snatched > best.Snatched {
			best.Snatched = item.Snatched
		}

		// Keep the most recent upload time
		if item.UploadedAt > best.UploadedAt {
			best.UploadedAt = item.UploadedAt
		}

		best.Tags = d.mergeTags(best.Tags, item.Tags)
		if custom {
			continue
		}
		// Prefer free torrents
		if item.IsFree() && !best.IsFree() {
			copyDiscount(&best, item)
		}

		// Prefer better discount
		if DiscountPriority(item.DiscountLevel) > DiscountPriority(best.DiscountLevel) {
			copyDiscount(&best, item)
		}

		// Keep download URL if missing
		if best.DownloadURL == "" && item.DownloadURL != "" {
			best.DownloadURL = item.DownloadURL
		}

		// Keep magnet if missing
		if best.Magnet == "" && item.Magnet != "" {
			best.Magnet = item.Magnet
		}
	}

	return best
}

// copyDiscount 把 src 的优惠整体换到 dst：级别、结束时间、有效性、来源、诊断说明与取得时间一起换，
// 只换前两项会把 src 的 unknown 变成 free_until（或把 dst 旧的 unknown 留在新优惠上）。
func copyDiscount(dst *TorrentItem, src TorrentItem) {
	dst.DiscountLevel = src.DiscountLevel
	dst.PromotionRatios = src.PromotionRatios
	dst.DiscountEndTime = src.DiscountEndTime
	dst.DiscountValidity = src.DiscountValidity
	dst.DiscountSource = src.DiscountSource
	dst.DiscountErr = src.DiscountErr
	dst.FetchedAt = src.FetchedAt
}

// mergeTags merges two tag lists, removing duplicates
func (d *Deduper) mergeTags(tags1, tags2 []string) []string {
	seen := make(map[string]bool)
	result := make([]string, 0, len(tags1)+len(tags2))

	for _, tag := range tags1 {
		if !seen[tag] {
			seen[tag] = true
			result = append(result, tag)
		}
	}

	for _, tag := range tags2 {
		if !seen[tag] {
			seen[tag] = true
			result = append(result, tag)
		}
	}

	return result
}

// DeduplicateByTitle removes duplicates based on normalized title
// This is useful when InfoHash is not available
func (d *Deduper) DeduplicateByTitle(items []TorrentItem, normalizer *Normalizer) []TorrentItem {
	if len(items) == 0 {
		return items
	}

	// Group by normalized title
	byTitle := make(map[string][]TorrentItem)

	for _, item := range items {
		normalizedTitle := normalizer.NormalizeTitle(item.Title)
		byTitle[normalizedTitle] = append(byTitle[normalizedTitle], item)
	}

	// Merge duplicates
	result := make([]TorrentItem, 0, len(byTitle))

	for _, group := range byTitle {
		merged := d.mergeDuplicates(group)
		result = append(result, merged)
	}

	return result
}
