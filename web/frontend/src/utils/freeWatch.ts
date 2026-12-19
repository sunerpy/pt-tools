/*
 * 等免费（媒体中心 M2b）页面共用的文字与小函数：状态、筛选、到期时间能改到哪天。
 */
import type {
  FreeWatch,
  FreeWatchBatchResult,
  FreeWatchEndReason,
  FreeWatchKeepPolicy,
  FreeWatchMatchType,
  FreeWatchSearch,
  FreeWatchSearchInput,
  FreeWatchSearchRun,
  FreeWatchSearchRunItem,
  FreeWatchSearchRunReason,
  FreeWatchSkipReason,
  FreeWatchSource,
  FreeWatchStatus,
} from "@/api";

type Tone = "ok" | "warn" | "dang" | "info" | "primary" | "neutral";

const STATUS: Record<FreeWatchStatus, { label: string; tone: Tone }> = {
  watching: { label: "等免费中", tone: "info" },
  pushed: { label: "已推送", tone: "ok" },
  expired: { label: "到期了", tone: "neutral" },
  canceled: { label: "已取消", tone: "neutral" },
  failed: { label: "不再等", tone: "dang" },
};

export function freeWatchStatus(status: string): { label: string; tone: Tone } {
  return STATUS[status as FreeWatchStatus] ?? { label: status, tone: "neutral" };
}

export const FREE_WATCH_FILTERS: readonly { value: "" | FreeWatchStatus; label: string }[] = [
  { value: "", label: "全部" },
  { value: "watching", label: "等免费中" },
  { value: "pushed", label: "已推送" },
  { value: "expired", label: "到期了" },
  { value: "failed", label: "不再等" },
  { value: "canceled", label: "已取消" },
];

/** 筛选档位上的字：带条数（「等免费中 3」）；全部写总数 */
export function filterLabel(
  f: { value: "" | FreeWatchStatus; label: string },
  counts: Partial<Record<FreeWatchStatus, number>>,
): string {
  const n = f.value
    ? (counts[f.value] ?? 0)
    : Object.values(counts).reduce((a, b) => a + (b ?? 0), 0);
  return n > 0 ? `${f.label} ${n}` : f.label;
}

/** 最长等待天数的默认值（#935 P2 起在「设置」里可以改，以接口给的为准） */
export const MAX_DAYS = 30;

/** 日期选择器里哪些天不能选：今天以前、最长天数以后 */
export function expiryDisabled(d: Date, now = new Date(), maxDays = MAX_DAYS): boolean {
  const day = new Date(now.getFullYear(), now.getMonth(), now.getDate()).getTime();
  const last = day + maxDays * 86400_000;
  return d.getTime() < day || d.getTime() > last;
}

/** 改到期时间时选的时刻：要晚于现在、不晚于现在加最长天数，不行时说明原因 */
export function expiryProblem(at: Date | null, now = new Date(), maxDays = MAX_DAYS): string {
  if (!at || Number.isNaN(at.getTime())) return "选一个到期时间";
  if (at.getTime() <= now.getTime()) return "到期时间要晚于现在";
  if (at.getTime() > now.getTime() + maxDays * 86400_000) return `最多再等 ${maxDays} 天`;
  return "";
}

/* ------------------------------------------------------------------ 优惠、结束原因、来源（#935 P2） */

const DISCOUNTS: Record<string, string> = {
  FREE: "免费",
  "2XFREE": "2X 免费",
  PERCENT_50: "50%",
  PERCENT_30: "30%",
  PERCENT_70: "70%",
  "2XUP": "2X 上传",
  "2X50": "2X 50%",
  NONE: "无优惠",
};

/** 最近一次读到的优惠的写法；没读过时是「—」 */
export function discountText(level: string | undefined): string {
  if (!level) return "—";
  return DISCOUNTS[level] ?? level;
}

/** 优惠还剩多久（「剩 3 小时 20 分」）；没有结束时间或已经过了时为空 */
export function remainingText(endAt: string | undefined, now = new Date()): string {
  if (!endAt) return "";
  const ms = new Date(endAt).getTime() - now.getTime();
  if (!Number.isFinite(ms) || ms <= 0) return "";
  const minutes = Math.floor(ms / 60_000);
  const days = Math.floor(minutes / 1440);
  const hours = Math.floor((minutes % 1440) / 60);
  const mins = minutes % 60;
  if (days > 0) return `剩 ${days} 天 ${hours} 小时`;
  if (hours > 0) return `剩 ${hours} 小时 ${mins} 分`;
  return `剩 ${Math.max(mins, 1)} 分`;
}

const END_REASONS: Record<FreeWatchEndReason, string> = {
  pushed: "等到免费，已推送",
  duplicate: "下载器里已有",
  elsewhere: "已从别处下载",
  expired: "到期了",
  failed: "不再等",
  user: "取消了",
  blocked: "已拉黑",
  replaced: "换成了新版本",
};

/** 不再等的原因的写法；在等的为空 */
export function endReasonLabel(reason: string | undefined): string {
  if (!reason) return "";
  return END_REASONS[reason as FreeWatchEndReason] ?? reason;
}

const SOURCES: Record<FreeWatchSource, string> = {
  manual: "网页单条",
  batch: "网页批量",
  app: "App 接口",
  search: "搜索订阅",
};

/** 登记来源的写法（以前没有来源的按网页单条） */
export function sourceLabel(source: string | undefined): string {
  return SOURCES[(source || "manual") as FreeWatchSource] ?? source ?? "";
}

export const FREE_WATCH_SOURCES: readonly { value: "" | FreeWatchSource; label: string }[] = [
  { value: "", label: "全部来源" },
  { value: "manual", label: "网页单条" },
  { value: "batch", label: "网页批量" },
  { value: "app", label: "App 接口" },
  { value: "search", label: "搜索订阅" },
];

/** 页头那一句：按设置里的复查间隔写 */
export function freeWatchHeadText(recheckMinutes: number | undefined): string {
  const m = recheckMinutes && recheckMinutes > 0 ? recheckMinutes : 30;
  const gap = m % 60 === 0 ? `${m / 60} 小时` : `${m} 分钟`;
  return `免费了才推送：没免费时约每 ${gap}看一次，到期还没免费就不再等`;
}

/** 看过几次优惠 */
export function checkText(w: Pick<FreeWatch, "check_count">): string {
  return w.check_count > 0 ? `看过 ${w.check_count} 次` : "还没看过";
}

/* ------------------------------------------------------------------ 批量等免费（#935 P1） */

const SKIP_LABELS: Record<FreeWatchSkipReason, string> = {
  invalid: "站点或编号不对",
  duplicate: "同一批里重复",
  site_unsupported: "站点不能等免费",
  exists: "已经有记录",
  pushed: "种子记录里推送过",
  blocked: "已拉黑",
  limit: "在等的满了",
  run_limit: "这次登记满了",
  work_changed: "要换掉的那条已不在等",
};

/** 跳过原因的中文写法 */
export function skipReasonLabel(reason: string): string {
  return SKIP_LABELS[reason as FreeWatchSkipReason] ?? reason;
}

function gib(bytes: number): string {
  return `${(bytes / 1024 ** 3).toFixed(bytes >= 10 * 1024 ** 3 ? 0 : 1)} GiB`;
}

/**
 * 批量等免费的汇总：「会登记 3 条（合计 12.5 GiB，其中 1 条体积不明），跳过 2 条：已经有记录 1、已拉黑 1」。
 * 正式登记以后写「已登记」。
 */
export function batchSummaryText(r: FreeWatchBatchResult): string {
  const verb = r.dry_run ? "会登记" : "已登记";
  let text = `${verb} ${r.created} 条`;
  if (r.created > 0) {
    const size = r.total_size_bytes > 0 ? `合计 ${gib(r.total_size_bytes)}` : "";
    const unknown =
      r.unknown_size > 0 ? `${size ? "，其中" : ""} ${r.unknown_size} 条体积不明` : "";
    if (size || unknown) text += `（${(size + unknown).trim()}）`;
  }
  const reasons = Object.entries(r.skipped).filter(([, n]) => (n ?? 0) > 0);
  const skipped = reasons.reduce((sum, [, n]) => sum + (n ?? 0), 0);
  if (skipped > 0)
    text += `，跳过 ${skipped} 条：${reasons.map(([k, n]) => `${skipReasonLabel(k)} ${n}`).join("、")}`;
  return text;
}

/* ------------------------------------------------------------------ 按搜索登记（#935 P3） */

/** 搜索订阅的上限与默认值（与后端 freewatch.* 一致；保存时服务端还会再校验） */
export const SEARCH_LIMITS = {
  maxPerRun: [1, 200] as const,
  interval: [60, 1440] as const,
  withinDays: [0, 365] as const,
  defaultMaxPerRun: 20,
  defaultInterval: 120,
};

export const MATCH_TYPES: readonly { value: FreeWatchMatchType; label: string }[] = [
  { value: "", label: "不筛" },
  { value: "keyword", label: "关键词" },
  { value: "wildcard", label: "通配符" },
  { value: "regex", label: "正则" },
];

export const MATCH_FIELDS: readonly { value: "title" | "tag" | "both"; label: string }[] = [
  { value: "both", label: "标题和副标题" },
  { value: "title", label: "只看标题" },
  { value: "tag", label: "只看副标题" },
];

export const KEEP_POLICIES: readonly { value: FreeWatchKeepPolicy; label: string; tip: string }[] =
  [
    {
      value: "newest",
      label: "换成新发布的",
      tip: "同一作品出了更新发布的版本，就换掉这个订阅里还在等的那条",
    },
    { value: "largest", label: "换成体积大的", tip: "同一作品出了体积更大的版本才换" },
    { value: "first", label: "留着先登记的", tip: "同一作品登记过一条就不再换" },
  ];

/** 作品键正则输入框下的两个例子 */
export const WORK_KEY_EXAMPLES: readonly { label: string; pattern: string }[] = [
  { label: "番号", pattern: "(?P<key>[A-Z]{2,6}-?\\d{2,5})" },
  { label: "剧名（到 S01 之前）", pattern: "^(?P<key>.+?)[. ]S\\d{2}" },
];

/** 一条搜索订阅存的表单（开关、编辑、试运行都发整份） */
export function searchInputOf(row: FreeWatchSearch): FreeWatchSearchInput {
  return {
    name: row.name,
    enabled: row.enabled,
    site_name: row.site_name,
    keyword: row.keyword,
    section: row.section,
    site_filters: row.site_filters ?? {},
    min_size_bytes: row.min_size_bytes,
    max_size_bytes: row.max_size_bytes,
    within_days: row.within_days,
    match_type: row.match_type,
    match_pattern: row.match_pattern,
    match_field: row.match_field,
    exclude_pattern: row.exclude_pattern,
    work_key_pattern: row.work_key_pattern,
    keep_policy: row.keep_policy,
    max_per_run: row.max_per_run,
    interval_minutes: row.interval_minutes,
    downloader_id: row.downloader_id,
    save_path: row.save_path,
    category: row.category,
    tags: row.tags,
    days: row.days,
  };
}

/** 表单里还缺什么（空串是可以保存）；服务端还会再校验 */
export function searchProblem(f: FreeWatchSearchInput): string {
  const name = f.name.trim();
  if (!name) return "写一个名字";
  if ([...name].length > 64) return "名字最多 64 个字";
  if (!f.site_name) return "选一个站点";
  if (!f.keyword.trim() && !f.match_type) return "关键词和本地匹配至少填一个";
  if (f.match_type && !f.match_pattern.trim()) return "写上本地匹配的内容";
  if (f.max_size_bytes > 0 && f.min_size_bytes > f.max_size_bytes) return "体积下限不能大于上限";
  if (!f.downloader_id) return "选一个下载器";
  const [lo, hi] = SEARCH_LIMITS.interval;
  if (f.interval_minutes < lo || f.interval_minutes > hi) return `间隔要在 ${lo} 到 ${hi} 分钟之间`;
  return "";
}

/** 间隔的写法：「每 2 小时」「每 90 分钟」 */
export function intervalText(minutes: number): string {
  const m = minutes > 0 ? minutes : SEARCH_LIMITS.defaultInterval;
  return m % 60 === 0 ? `每 ${m / 60} 小时` : `每 ${m} 分钟`;
}

/** 列表里「条件」一列：关键词（没有时写读最新一页）、本地匹配、排除、作品键 */
export function searchConditionText(
  row: Pick<
    FreeWatchSearchInput,
    | "keyword"
    | "match_type"
    | "match_pattern"
    | "exclude_pattern"
    | "work_key_pattern"
    | "keep_policy"
  >,
): string[] {
  const out = [row.keyword ? `关键词「${row.keyword}」` : "读站点最新的一页"];
  if (row.match_type) {
    const how = MATCH_TYPES.find((m) => m.value === row.match_type)?.label ?? row.match_type;
    out.push(`本地${how}「${row.match_pattern}」`);
  }
  if (row.exclude_pattern) out.push(`排除「${row.exclude_pattern}」`);
  if (row.work_key_pattern) {
    const keep = KEEP_POLICIES.find((k) => k.value === row.keep_policy)?.label ?? "";
    out.push(`按作品去重${keep ? `，${keep}` : ""}`);
  }
  return out;
}

const RUN_REASONS: Record<FreeWatchSearchRunReason, string> = {
  too_old: "发布太早",
  no_match: "本地匹配没对上",
  excluded: "命中排除",
  not_chosen: "同一作品留了另一个",
  work_pushed: "同一作品推送过",
  work_canceled: "同一作品取消过",
  work_watching: "同一作品已经在等",
  not_better: "按保留策略不换",
};

/** 一条搜索结果没登记的原因（搜索订阅自己的，或批量登记的跳过原因） */
export function searchRunReasonLabel(reason: string | undefined): string {
  if (!reason) return "";
  return RUN_REASONS[reason as FreeWatchSearchRunReason] ?? skipReasonLabel(reason);
}

/** 一条搜索结果的去向：试运行写「会」，正式运行写「已」 */
export function searchRunResult(
  it: Pick<FreeWatchSearchRunItem, "result">,
  dryRun: boolean,
): { label: string; tone: Tone } {
  switch (it.result) {
    case "create":
      return { label: dryRun ? "会登记" : "已登记", tone: "ok" };
    case "replace":
      return { label: dryRun ? "会替换" : "已替换", tone: "primary" };
    case "filtered":
      return { label: "没对上", tone: "neutral" };
    default:
      return { label: "跳过", tone: "neutral" };
  }
}

/** 试运行的汇总：「搜到 50 条，本地对上 12 条，分成 8 个作品：会登记 5 条、会替换 1 条，跳过 6 条」 */
export function searchRunSummaryText(run: FreeWatchSearchRun): string {
  const verb = run.dry_run ? "会" : "已";
  const skipped = Object.values(run.skipped).reduce((a, b) => a + (b ?? 0), 0);
  let text = `搜到 ${run.found} 条，本地对上 ${run.matched} 条，分成 ${run.groups} 个作品：${verb}登记 ${run.created} 条`;
  if (run.replaced > 0) text += `、${verb}替换 ${run.replaced} 条`;
  if (skipped > 0) text += `，跳过或没对上 ${skipped} 条`;
  if (run.hinted > 0)
    text += `；在等的里有 ${run.hinted} 条显示免费，${run.dry_run ? "正式运行时会" : "已"}提前检查`;
  return text;
}

/** 跳过与没对上的原因汇总：「同一作品推送过 2、发布太早 3」 */
export function searchRunSkippedText(run: FreeWatchSearchRun): string {
  return Object.entries(run.skipped)
    .filter(([, n]) => (n ?? 0) > 0)
    .map(([k, n]) => `${searchRunReasonLabel(k)} ${n}`)
    .join("、");
}
