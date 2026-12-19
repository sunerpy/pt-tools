import {
  ApiError,
  type HomeBlock,
  type HomeTodo,
  type HomeTodoGroup,
  type HomeTodoItem,
  type RatioGuardEntrances,
  type RatioGuardSample,
  type RatioGuardSettings,
  type RatioGuardSiteStatus,
  type RatioGuardStatus,
  type RssGuardBlocked,
} from "@/api";
import { formatBytes, formatShortDateTime } from "./format";

/**
 * 分享率保护（ratio guard）在网页上的文案与计算。
 *
 * 某个站点的计费下载量出现 pt-tools 解释不了的增长时，后端停止这个站点的新增下载、暂停它在下载的种子并通知，
 * 只能手动恢复。这里不做判断，只把 GET /api/ratio-guard 给的状态说成人话：提示条、首页待处理、站点详情、
 * 全局设置里的站点状态表都用这一份。
 */

/** 全局设置里分享率保护那一段（提示条、首页待处理、站点详情都引到这里） */
export const RATIO_GUARD_SETTINGS_PATH = "/global?section=ratio-guard";

/** 各项设置的范围（与后端 core/ratio_guard_settings.go 一致） */
export const RATIO_GUARD_LIMITS = {
  billable_gib: { min: 1, max: 102400 },
  ratio_drop_pct: { min: 1, max: 90 },
  window_hours: { min: 6, max: 72 },
  interval_min: { min: 30, max: 360 },
} as const;

/** 后端「有下载器没读到，这次不判断」的原文（internal/guard SkipLedgerPartial） */
export const SKIP_LEDGER_PARTIAL = "有下载器没读到，这次不判断";

export function cloneGuardSettings(s: RatioGuardSettings): RatioGuardSettings {
  return { ...s, channel_ids: [...(s.channel_ids ?? [])] };
}

const SCALAR_FIELDS = [
  "enabled",
  "billable_enabled",
  "billable_gib",
  "ratio_drop_enabled",
  "ratio_drop_pct",
  "window_hours",
  "interval_min",
] as const;

function sameIds(a: readonly number[], b: readonly number[]): boolean {
  const norm = (x: readonly number[]) => [...new Set(x)].sort((p, q) => p - q).join(",");
  return norm(a) === norm(b);
}

/**
 * 保存时只发改了的字段：后端把请求叠在现在的设置上，没给的字段不变。
 * 通知通道按集合比（顺序不同、重复的不算改了）。一个都没改时返回空对象。
 */
export function guardSettingsPatch(
  saved: RatioGuardSettings,
  form: RatioGuardSettings,
): Partial<RatioGuardSettings> {
  const out: Record<string, unknown> = {};
  for (const k of SCALAR_FIELDS) {
    if (form[k] !== saved[k]) out[k] = form[k];
  }
  if (!sameIds(saved.channel_ids ?? [], form.channel_ids ?? [])) {
    out.channel_ids = [...new Set(form.channel_ids ?? [])];
  }
  return out as Partial<RatioGuardSettings>;
}

/** 前端先拦一次后端会回 400 的组合：总开关开着而两种信号都关 */
export function guardSettingsError(s: RatioGuardSettings): string {
  if (s.enabled && !s.billable_enabled && !s.ratio_drop_enabled) {
    return "开启分享率保护时至少要看一种信号";
  }
  return "";
}

/**
 * 接口错误给人看的那一句。后端的错误正文是 {"success":false,"error":"…"}，
 * 前端的 ApiError 把整段正文当成 message，这里取出 error。
 */
export function guardErrorText(e: unknown, fallback: string): string {
  const raw = e instanceof Error ? e.message : "";
  if (!raw) return fallback;
  try {
    const v = JSON.parse(raw) as { error?: unknown } | null;
    if (v && typeof v.error === "string" && v.error) return v.error;
  } catch {
    // 不是 JSON：原样用
  }
  return raw;
}

/** 恢复时站点已经不在触发状态（别处刚恢复过）：接口回 409 */
export function isNotTripped(e: unknown): boolean {
  return e instanceof ApiError && e.status === 409;
}

export function trippedSites(st: RatioGuardStatus | null | undefined): RatioGuardSiteStatus[] {
  return st?.sites.filter((s) => s.state === "tripped") ?? [];
}

/** 站点设置里的名字与状态里的站点 ID 对上（ID 是小写的） */
export function sameSite(a: string, b: string): boolean {
  return a.trim().toLowerCase() === b.trim().toLowerCase();
}

/** 「计费下载异常：24 小时内站点计费下载增加 …」：信号名 + 后端写的原因 */
export function tripReasonText(s: Pick<RatioGuardSiteStatus, "signal_label" | "reason">): string {
  const label = s.signal_label || "已触发";
  return s.reason ? `${label}：${s.reason}` : label;
}

/** 保护暂停了几个种子；没有暂停时为空串 */
export function pausedText(s: Pick<RatioGuardSiteStatus, "paused" | "pause_pending">): string {
  const parts: string[] = [];
  if (s.paused > 0) parts.push(`暂停了 ${s.paused} 个在下载的种子`);
  if (s.pause_pending > 0) parts.push(`${s.pause_pending} 个还没暂停成，之后自动重试`);
  return parts.join("，");
}

/** 停了哪些下载入口（与后端通知里那一句同一个口径） */
export function stoppedText(e: RatioGuardEntrances | undefined): string {
  const parts: string[] = [];
  if (e?.brush) parts.push(`刷流（${e.brush} 个任务）`);
  if (e?.rss) parts.push(`RSS（${e.rss} 条）`);
  if (e?.free_watch) parts.push(`等免费（${e.free_watch} 条）`);
  if (e?.subscriptions) parts.push(`订阅（${e.subscriptions} 个）`);
  parts.push("网页、App、MCP、AI 助手与 qB 兼容入口的推送、下载器页面添加");
  return parts.join("、");
}

/** 提示条「关掉」记住的是哪几次触发：站点或触发时间变了会再出现 */
export function tripSignature(sites: readonly RatioGuardSiteStatus[]): string {
  return sites
    .map((s) => `${s.site}@${s.tripped_at ?? ""}`)
    .sort()
    .join(",");
}

export type GuardTone = "ok" | "warn" | "dang" | "neutral";

/** 状态表里一个站点的状态胶囊 */
export function siteGuardState(
  s: RatioGuardSiteStatus,
  settings: Pick<RatioGuardSettings, "enabled">,
): { label: string; tone: GuardTone } {
  if (s.state === "tripped") return { label: "已触发", tone: "dang" };
  if (!settings.enabled) return { label: "保护已关闭", tone: "neutral" };
  if (s.disabled) return { label: "本站已关闭", tone: "neutral" };
  return { label: "检测中", tone: "ok" };
}

/** 多久检测一次：有下载入口的按间隔刷新用户信息，其余跟着站点数据同步时检测 */
export function guardCadenceText(
  s: RatioGuardSiteStatus,
  settings: Pick<RatioGuardSettings, "enabled" | "interval_min">,
): string {
  if (s.state === "tripped") return "已停止新增下载，等待手动恢复";
  if (!settings.enabled) return "全局设置里关掉了分享率保护，不检测";
  if (s.disabled) return "站点设置里关掉了分享率保护，不检测";
  if (s.active) return `有下载入口，每 ${settings.interval_min} 分钟刷新用户信息并检测`;
  return "没有下载入口：站点数据同步时检测";
}

/** 最近一次检测的结果；还没检测过时说明有没有样本 */
export function lastCheckText(s: RatioGuardSiteStatus): string {
  const c = s.last_check;
  if (!c) {
    return s.last_sample_at
      ? `还没有检测，最近的样本在 ${formatShortDateTime(s.last_sample_at)}`
      : "还没有样本：站点数据同步一次以后开始记";
  }
  const when = formatShortDateTime(c.at);
  if (c.signal) return `${when} 触发：${c.reason ?? ""}`;
  if (!c.evaluated) {
    let t = c.skip || "这次没有判断";
    const missing = [...new Set(c.metrics?.missing ?? [])];
    if (c.skip === SKIP_LEDGER_PARTIAL && missing.length) t += `（没读到：${missing.join("、")}）`;
    return `${when} ${t}`;
  }
  const m = c.metrics;
  if (!m) return `${when} 正常`;
  return `${when} 正常：${m.window_hours} 小时内站点计费下载 ${formatBytes(m.billed_bytes)}，pt-tools 预计 ${formatBytes(m.expected_bytes)}`;
}

export interface GuardTrend {
  /** 每一格里站点计费下载的增量（字节） */
  billed: number[];
  /** 每一格里 pt-tools 预计的计费下载增量（字节） */
  expected: number[];
  /** 每一格最后的分享率（上传 / 下载）；还没有样本的格子不给 */
  ratio: number[];
  billedTotal: number;
  expectedTotal: number;
  /** 最新一个样本的分享率；下载量为 0 或没有样本时为 null */
  ratioNow: number | null;
}

/**
 * 最近 hours 小时的走势，切成 buckets 格（默认 72 小时 24 格，一格 3 小时）。
 *
 * 样本是每次保存用户信息时记的，间隔不均匀（按间隔刷新、登录探测、手动同步都会记），所以按时间分格，
 * 相邻两个样本之间的增量记到后一个样本所在的格子。增量为负（站点改数、魔力兑换）按 0。
 */
export function guardTrend(
  samples: readonly RatioGuardSample[],
  now: number = Date.now(),
  hours = 72,
  buckets = 24,
): GuardTrend {
  const size = (hours * 3_600_000) / buckets;
  const start = now - hours * 3_600_000;
  const billed = Array.from({ length: buckets }, () => 0);
  const expected = Array.from({ length: buckets }, () => 0);
  const lastRatio: (number | null)[] = Array.from({ length: buckets }, () => null);
  const pts = samples
    .map((s) => ({ ...s, t: Date.parse(s.at) }))
    .filter((s) => Number.isFinite(s.t))
    .sort((a, b) => a.t - b.t);
  const slot = (t: number) => Math.min(buckets - 1, Math.floor((t - start) / size));
  let billedTotal = 0;
  let expectedTotal = 0;
  for (let i = 0; i < pts.length; i++) {
    const p = pts[i]!;
    const k = slot(p.t);
    if (k < 0) continue;
    if (p.site_downloaded > 0) lastRatio[k] = p.site_uploaded / p.site_downloaded;
    const prev = pts[i - 1];
    if (!prev) continue;
    const db = Math.max(0, p.site_downloaded - prev.site_downloaded);
    const de = Math.max(0, p.pt_billable - prev.pt_billable);
    billed[k]! += db;
    expected[k]! += de;
    billedTotal += db;
    expectedTotal += de;
  }
  // 分享率按格子沿用上一格的值；第一个样本以前的格子不画
  const ratio: number[] = [];
  let carry: number | null = null;
  for (const r of lastRatio) {
    if (r !== null) carry = r;
    if (carry !== null) ratio.push(carry);
  }
  const last = pts[pts.length - 1];
  const ratioNow =
    last && last.site_downloaded > 0 ? last.site_uploaded / last.site_downloaded : null;
  return { billed, expected, ratio, billedTotal, expectedTotal, ratioNow };
}

/**
 * 首页「待处理」补上分享率保护这一类：/api/home 不给它，按 GET /api/ratio-guard 在最前面加一个 chip，
 * 抽屉里每个已触发的站点一行，点了去全局设置里的分享率保护。首页的数据还没到（null）时不加。
 */
export function withGuardTodo(
  block: HomeBlock<HomeTodo> | null,
  tripped: readonly RatioGuardSiteStatus[],
): HomeBlock<HomeTodo> | null {
  if (!block || tripped.length === 0) return block;
  const items: HomeTodoItem[] = tripped.map((s) => ({
    kind: "ratio_guard",
    title: `${s.name} 分享率保护已触发`,
    detail: tripReasonText(s),
    target: RATIO_GUARD_SETTINGS_PATH,
  }));
  const group: HomeTodoGroup = {
    kind: "ratio_guard",
    count: tripped.length,
    label:
      tripped.length === 1
        ? `${tripped[0]!.name} 分享率保护已触发`
        : `${tripped.length} 个站点分享率保护已触发`,
    target: RATIO_GUARD_SETTINGS_PATH,
    tone: "dang",
  };
  return {
    ...block,
    data: {
      groups: [group, ...(block.data?.groups ?? [])],
      items: [...items, ...(block.data?.items ?? [])],
    },
  };
}

/** RSS 任务面板里那一行：哪个站点的 RSS 被分享率保护停了 */
export function rssGuardText(b: RssGuardBlocked): string {
  return `分享率保护已停止 ${b.name || b.site} 的 RSS：${b.jobs} 个订阅每一轮都跳过，恢复保护以后照常拉取`;
}
