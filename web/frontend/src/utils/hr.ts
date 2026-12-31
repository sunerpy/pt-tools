import type { HRSource, SearchTorrentItem, TaskItem } from "@/api";

type KeywordHR = Pick<SearchTorrentItem, "hasHR" | "hr_site" | "hr_mark_only">;

/** 只有关键字搜索返回的是原始单种标记。筛选看判定结果，推送仍传原始值。 */
export function keywordHR(item: KeywordHR): boolean | undefined {
  if (item.hr_site && !item.hr_mark_only) return true;
  return item.hasHR;
}

/** 台账和按条目搜索以服务端的判定为准，不能套用今天的配置重算。 */
export function recordHRLabel(facts: HRSource, required?: boolean, hours = 0): string {
  const { hr_site: site, hr_marked: marked } = facts;
  const label = hours > 0 ? `H&R ${hours} 时` : "H&R";
  // 老接口只返回结果，仍显示原来的文案。
  if (site === undefined && marked === undefined) return required ? label : "";
  if (marked == null) {
    if (required) return `${site ? "整站 " : ""}${label} · 单种未知`;
    return site ? "整站有 · 单种未知" : "H&R 标记未知";
  }
  if (!required) return site ? "整站有 · 单种未标 · 无 H&R" : "无 H&R";
  if (site) return marked ? `整站及单种 ${label}` : `整站 ${label} · 单种未标`;
  return marked ? `单种 ${label}` : label;
}

export function keywordHRLabel(item: KeywordHR): string {
  return recordHRLabel({ hr_site: item.hr_site, hr_marked: item.hasHR }, keywordHR(item));
}

export function taskHRLabel(task: TaskItem): string {
  return task.hr_unverified ? "H&R 待核实" : recordHRLabel(task, task.hasHR);
}
