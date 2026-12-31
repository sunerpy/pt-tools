import type { SearchTorrentItem } from "@/api";

export const SEARCH_CACHE_KEY = "pt-tools-search-cache";

/** ColaPT 原生会话和兼容接口返回不同的编号，切换后必须重新搜索。 */
export function clearKeywordCache() {
  try {
    sessionStorage.removeItem(SEARCH_CACHE_KEY);
  } catch {
    // 浏览器禁用存储时不影响保存站点设置。
  }
}

/** 从站点设置回到搜索页时，缓存仍保留原始标记和最初的搜索时间，只更新判定策略。 */
export function updateCachedHRPolicy(site: string, markOnly: boolean) {
  try {
    const raw = sessionStorage.getItem(SEARCH_CACHE_KEY);
    if (!raw) return;
    const cache = JSON.parse(raw) as { results?: SearchTorrentItem[] };
    const rows = cache.results?.filter(
      (row) => row.sourceSite.toLowerCase() === site.toLowerCase() && row.hr_mark_only !== markOnly,
    );
    if (!rows?.length) return;
    for (const row of rows) row.hr_mark_only = markOnly;
    sessionStorage.setItem(SEARCH_CACHE_KEY, JSON.stringify(cache));
  } catch {
    // 浏览器禁止存储或缓存已损坏时，不能把已保存成功的站点配置报成失败。
  }
}
