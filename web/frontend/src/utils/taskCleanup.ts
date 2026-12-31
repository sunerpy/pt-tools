/**
 * 任务记录清理（任务列表的勾选删除与「清理记录」弹窗）共用的文案。
 *
 * 留着没删的原因由后端给（internal/taskrecord 的 Reason），后端同时给一句完整说明；
 * 这里配一个短标签，放进一行提示里也读得完。
 */
import type {
  TaskCleanupAutoRun,
  TaskCleanupCounts,
  TaskCleanupResult,
  TaskDownloaderError,
  TaskKeptReason,
} from "@/api";
import { formatShortDateTime } from "@/utils/format";

const REASON_LABELS: Record<string, string> = {
  in_downloader: "种子还在下载器里",
  unverified: "下载器读不出种子列表",
  downloader_disabled: "下载器已停用",
  push_pending: "推送还在记账",
  reseed_hold: "推送前辅种在等结果",
  changed: "记录刚有变动",
};

/** 原因的短标签；不认识的原因用后端给的说明 */
export function keptLabel(k: TaskKeptReason): string {
  return REASON_LABELS[k.reason] ?? k.text ?? k.reason;
}

/** 「种子还在下载器里 3 条 · 下载器已停用 1 条」 */
export function keptSummary(kept: TaskKeptReason[] | undefined): string {
  return (kept ?? []).map((k) => `${keptLabel(k)} ${k.count} 条`).join(" · ");
}

/** 「没推送过的 12 条、种子已删的 3 条」；两项都是 0 时是「0 条」 */
export function countsText(c: TaskCleanupCounts): string {
  const parts: string[] = [];
  if (c.unpushed > 0) parts.push(`没推送过的 ${c.unpushed} 条`);
  if (c.gone > 0) parts.push(`种子已删的 ${c.gone} 条`);
  return parts.length ? parts.join("、") : "0 条";
}

/** 「下载器 qb1 读不出种子列表：connection refused」；没有名字时（下载器管理器没初始化）只写原因 */
export function downloaderErrorText(e: TaskDownloaderError): string {
  return e.name ? `下载器 ${e.name} 读不出种子列表：${e.error}` : e.error;
}

/** 勾选删除完以后的一句提示 */
export function deleteResultText(res: {
  success: number;
  failed: number;
  kept?: TaskKeptReason[];
}): string {
  if (res.failed <= 0) return `删掉 ${res.success} 条记录`;
  const why = keptSummary(res.kept);
  return `删掉 ${res.success} 条，留着 ${res.failed} 条${why ? `（${why}）` : ""}`;
}

/**
 * 按天数清理时不在范围里的记录：「另有 1076 条最近 30 天内有变动，不在这次范围内（任务列表 1000 条、归档 76 条）」。
 * 只有一张表有时写成「任务列表里另有 …」；都没有时返回空串。
 */
export function recentText(
  r: Pick<
    TaskCleanupResult,
    "older_than_days" | "include_archive" | "active_recent" | "archive_recent"
  >,
): string {
  const active = r.active_recent ?? 0;
  const archive = r.include_archive ? (r.archive_recent ?? 0) : 0;
  const tail = `最近 ${r.older_than_days} 天内有变动，不在这次范围内`;
  if (active > 0 && archive > 0) {
    return `另有 ${active + archive} 条${tail}（任务列表 ${active} 条、归档 ${archive} 条）`;
  }
  if (active > 0) return `任务列表里另有 ${active} 条${tail}`;
  if (archive > 0) return `归档里另有 ${archive} 条${tail}`;
  return "";
}

/**
 * 上次自动清理的一句话：
 * 「上次自动清理：12-04 15:37，删掉 1760 条（任务列表 452 条、归档 1308 条），留着 159 条（种子还在下载器里 159 条）」。
 * null 是这次启动以来还没跑过。
 */
export function autoRunText(run: TaskCleanupAutoRun | null, now = new Date()): string {
  if (!run) return "这次启动以来还没自动清理过；每 6 小时随归档清一次。";
  const at = formatShortDateTime(run.at, now);
  if (run.error) return `上次自动清理（${at}）没跑完：${run.error}`;
  const parts: string[] = [];
  const active = run.active.unpushed + run.active.gone;
  const archive = run.archive.unpushed + run.archive.gone;
  if (run.deleted > 0) {
    const where: string[] = [];
    if (active > 0) where.push(`任务列表 ${active} 条`);
    if (archive > 0) where.push(`归档 ${archive} 条`);
    parts.push(`删掉 ${run.deleted} 条（${where.join("、")}）`);
  } else {
    parts.push(`没有能删的记录（保留 ${run.older_than_days} 天）`);
  }
  if (run.kept_total > 0) {
    const why = keptSummary(run.kept);
    parts.push(`留着 ${run.kept_total} 条${why ? `（${why}）` : ""}`);
  }
  if (run.downloader_errors > 0) {
    parts.push(`有 ${run.downloader_errors} 台下载器读不出种子列表，已推送的记录那一轮都留着`);
  }
  return `上次自动清理：${at}，${parts.join("，")}`;
}
