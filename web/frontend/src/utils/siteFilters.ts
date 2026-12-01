/*
 * 种子搜索的「分类筛选」：每个站点按它自己的分类筛（配置来自 /api/v2/sites/categories）。
 *
 * 页面里存的是用户点过的选择（站点 → 筛选项 → 值，每项单选）；真正发给后端的只是其中「生效」的那部分：
 * 明确选中的站点、配置里还有的筛选项和选项、M-Team 当前分区的类别。请求、按钮上的条数和保存搜索都用
 * effectiveSiteFilters 算，三处才不会对不上。
 */
import type { SiteCategoriesConfig, SiteCategory, SiteSearchParams } from "@/api";

/** 页面里的选择：站点 → 筛选项 key → 选中的值（照配置里选项的原样，数字或字符串） */
export type SiteFilterSelection = Record<string, Record<string, string | number>>;

/** M-Team 的分区：normal 综合区、adult 成人区 */
export type MteamSection = "normal" | "adult";

/** 这个站点在当前分区下要显示的筛选项：带 section 的组只在 M-Team 的那个分区显示 */
export function visibleSiteCategories(
  config: SiteCategoriesConfig | null | undefined,
  section: MteamSection,
): SiteCategory[] {
  return (config?.categories ?? []).filter((g) => !g.section || g.section === section);
}

/**
 * 生效的分类筛选。只留：sites 里的站点（明确选中的；不选站点、搜全部时传空数组）、配置里有的站点、
 * 当前分区显示的筛选项、配置里还有的选项（按字符串比，升级后选项变了的不发）。
 */
export function effectiveSiteFilters(
  selection: SiteFilterSelection,
  config: Record<string, SiteCategoriesConfig>,
  sites: string[],
  section: MteamSection,
): Record<string, SiteSearchParams> {
  const out: Record<string, SiteSearchParams> = {};
  for (const site of sites) {
    const chosen = selection[site];
    if (!chosen) continue;
    const groups: SiteSearchParams = {};
    for (const group of visibleSiteCategories(config[site], section)) {
      const v = chosen[group.key];
      if (v === undefined || v === null || v === "") continue;
      const value = String(v);
      if (group.options.some((o) => String(o.value) === value)) groups[group.key] = [value];
    }
    if (Object.keys(groups).length > 0) out[site] = groups;
  }
  return out;
}

/**
 * 把保存的筛选（全是字符串）换回页面里的选择：值换成配置里那个选项的原样，选择框才认得出来
 * （HDSky 的选项是数字 401，"401" 对不上）。配置里没有的原样留着，发请求时 effectiveSiteFilters 会丢掉。
 */
export function selectionFromSaved(
  saved: Record<string, SiteSearchParams> | undefined,
  config: Record<string, SiteCategoriesConfig>,
): SiteFilterSelection {
  const out: SiteFilterSelection = {};
  for (const [site, groups] of Object.entries(saved ?? {})) {
    const picked: Record<string, string | number> = {};
    for (const [key, values] of Object.entries(groups ?? {})) {
      const first = Array.isArray(values) ? values[0] : undefined;
      if (first === undefined || first === "") continue;
      const opt = config[site]?.categories
        .find((g) => g.key === key)
        ?.options.find((o) => String(o.value) === String(first));
      picked[key] = opt ? opt.value : String(first);
    }
    if (Object.keys(picked).length > 0) out[site] = picked;
  }
  return out;
}
