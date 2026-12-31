package v2

import (
	"context"
	"fmt"
	"sync"
	"time"

	"golang.org/x/sync/singleflight"
)

// 详情页只写「免费」、不写结束时间的站点（PT@KEEPFRDS，#989）：结束时间只在种子列表免费图标的提示里。
// 站点定义写了 DetailFreeEndFromList 时，取详情得到「免费、没有结束时间」的种子，到免费列表的第一页（PrepareSearch 的
// FreeOnly，NexusPHP 是 torrents.php?spstate=2）按种子 ID 找结束时间。列表读不到、第一页上没有这个种子、优惠等级对不上、
// 列表里也没写结束时间或者已经过了，都不补，仍是结束时间未知（不当成免费放行）。

// freeEndListTTL 是免费列表第一页的缓存时间：同一轮 RSS 里几个免费种子只读一次列表。站点会改优惠（延长、提前取消），
// 所以只留几分钟；读失败不缓存。
const freeEndListTTL = 3 * time.Minute

// freeEndSource 是从免费列表补上结束时间的种子的 DiscountSource
const freeEndSource = "free_list"

type freeEndEntry struct {
	level DiscountLevel
	end   time.Time
}

type freeEndList struct {
	at      time.Time
	entries map[string]freeEndEntry
}

var (
	freeEndMu    sync.Mutex
	freeEndCache = map[string]freeEndList{}
	freeEndGroup singleflight.Group
	// freeEndNow 是判断缓存新不新、结束时间过没过的时钟；测试里换掉
	freeEndNow = time.Now
)

// resetFreeEndCache 清空免费列表缓存（测试用）
func resetFreeEndCache() {
	freeEndMu.Lock()
	defer freeEndMu.Unlock()
	freeEndCache = map[string]freeEndList{}
}

func (d *NexusPHPDriver) freeEndFromListEnabled() bool {
	def := d.GetSiteDefinition()
	return def != nil && def.DetailFreeEndFromList
}

// fillFreeEndFromList 给详情页「免费、没有结束时间」的种子从免费列表第一页补结束时间（见文件开头）。
// 详情页写了结束时间、结束时间解析不了（DiscountErr）、驱动已经给了有效性的，都不动。
func (d *NexusPHPDriver) fillFreeEndFromList(ctx context.Context, item *TorrentItem) {
	if item == nil || item.ID == "" || !IsFreeTorrent(item.DiscountLevel) || !item.DiscountEndTime.IsZero() ||
		item.DiscountValidity != "" || item.DiscountErr != "" {
		return
	}
	entries, err := d.freeEndEntries(ctx)
	if err != nil {
		return
	}
	e, ok := entries[item.ID]
	if !ok || e.level != item.DiscountLevel || e.end.IsZero() || !e.end.After(freeEndNow()) {
		return
	}
	item.DiscountEndTime = e.end.UTC()
	item.DiscountSource = freeEndSource
}

// freeEndEntries 是免费列表第一页上每个种子的优惠等级与结束时间，按站点与地址缓存 freeEndListTTL；
// 同时取的只发一次请求。
func (d *NexusPHPDriver) freeEndEntries(ctx context.Context) (map[string]freeEndEntry, error) {
	key := d.getSiteID() + "|" + d.BaseURL
	fresh := func() (map[string]freeEndEntry, bool) {
		freeEndMu.Lock()
		defer freeEndMu.Unlock()
		cached, ok := freeEndCache[key]
		return cached.entries, ok && freeEndNow().Sub(cached.at) < freeEndListTTL
	}
	if entries, ok := fresh(); ok {
		return entries, nil
	}
	v, err, _ := freeEndGroup.Do(key, func() (any, error) {
		// 等着进来的时候别人可能刚读完
		if entries, ok := fresh(); ok {
			return entries, nil
		}
		entries, err := d.readFreeEndList(ctx)
		if err != nil {
			return nil, err
		}
		freeEndMu.Lock()
		freeEndCache[key] = freeEndList{at: freeEndNow(), entries: entries}
		freeEndMu.Unlock()
		return entries, nil
	})
	if err != nil {
		return nil, err
	}
	return v.(map[string]freeEndEntry), nil
}

func (d *NexusPHPDriver) readFreeEndList(ctx context.Context) (map[string]freeEndEntry, error) {
	req, err := d.PrepareSearch(SearchQuery{FreeOnly: true})
	if err != nil {
		return nil, fmt.Errorf("prepare free list: %w", err)
	}
	res, err := d.Execute(ctx, req)
	if err != nil {
		return nil, fmt.Errorf("read free list: %w", err)
	}
	items, err := d.ParseSearch(res)
	if err != nil {
		return nil, fmt.Errorf("parse free list: %w", err)
	}
	entries := make(map[string]freeEndEntry, len(items))
	for _, it := range items {
		// 列表上的结束时间解析不了的不收：它不可信
		if it.ID == "" || it.DiscountErr != "" {
			continue
		}
		entries[it.ID] = freeEndEntry{level: it.DiscountLevel, end: it.DiscountEndTime}
	}
	return entries, nil
}
