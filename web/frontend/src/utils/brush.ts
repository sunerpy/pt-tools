import {
  ApiError,
  type BrushDeleteResult,
  type BrushDayType,
  type BrushDeleteTorrents,
  type BrushLowYieldRule,
  type BrushPauseRange,
  type BrushRun,
  type BrushRunResult,
  type BrushRunStep,
  type BrushRunWindow,
  type BrushTask,
  type BrushTaskConfig,
  type BrushWindowMode,
} from "@/api";

/** 刷流入场可选的优惠类型（与 site/v2 的 DiscountLevel 一致），按常用程度排 */
export const BRUSH_DISCOUNTS: readonly { value: string; label: string }[] = [
  { value: "FREE", label: "免费" },
  { value: "2XFREE", label: "2x 免费" },
  { value: "2X50", label: "2x 50%" },
  { value: "PERCENT_50", label: "50%" },
  { value: "PERCENT_30", label: "30%" },
  { value: "PERCENT_70", label: "70%" },
  { value: "2XUP", label: "2x 上传" },
  { value: "NONE", label: "无优惠" },
];

/** 免费的优惠类型；勾了别的类型（含「无优惠」）时推送不要求免费，下载量按种子的优惠计入账号 */
export const FREE_DISCOUNTS: readonly string[] = ["FREE", "2XFREE"];

/** 勾的优惠类型里有没有非免费的 */
export function allowsPaidDiscounts(discounts: readonly string[]): boolean {
  return discounts.some((d) => !FREE_DISCOUNTS.includes(d.toUpperCase()));
}

const DISCOUNT_LABEL = new Map(BRUSH_DISCOUNTS.map((d) => [d.value, d.label]));

/** M-Team 的分区：综合区和成人区是两张列表（与 scheduler.BrushSections 一致） */
export const BRUSH_SECTIONS: readonly { value: string; label: string }[] = [
  { value: "normal", label: "综合区" },
  { value: "adult", label: "成人区" },
  { value: "all", label: "两个都读" },
];

/** 只有 M-Team 分区读列表；别的站点不显示「分区」，保存为空 */
export function hasBrushSection(siteName: string): boolean {
  return siteName.toLowerCase() === "mteam";
}

/** 保存时的分区：M-Team 空值按综合区，别的站点一律为空 */
export function brushSectionFor(siteName: string, section: string): string {
  return hasBrushSection(siteName) ? section || "normal" : "";
}

/** 优惠类型的中文名；不认识的原样返回 */
export function discountLabel(value: string): string {
  return DISCOUNT_LABEL.get(value.toUpperCase()) ?? value;
}

/** 任务允许的优惠类型；空 = 只收免费（与后端一致） */
export function taskDiscounts(discounts: string): string[] {
  const list = discounts
    .split(",")
    .map((d) => d.trim().toUpperCase())
    .filter(Boolean);
  return list.length ? list : ["FREE", "2XFREE"];
}

/** 网页编辑用的配置：运行时段总是带上（整份保存时一起提交，没有时段时是空数组） */
export type BrushTaskForm = BrushTaskConfig &
  Required<
    Pick<
      BrushTaskConfig,
      "run_windows" | "run_window_mode" | "low_yield_rules" | "pause_dates" | "off_hours_incomplete"
    >
  >;

/** 新建任务的默认值：关闭、10 分钟一轮、同时下载 3 个、只收免费、排除 H&R、免费到期未完成就删、全天都能加种 */
export function defaultBrushConfig(): BrushTaskForm {
  return {
    name: "",
    enabled: false,
    site_name: "",
    downloader_id: 0,
    save_path: "",
    path_space: false,
    category: "",
    tags: "",
    interval_min: 10,
    section: "",
    discounts: "FREE,2XFREE",
    min_free_remain_min: 60,
    min_size_gb: 0,
    max_size_gb: 0,
    max_seeders: 0,
    min_leechers: 0,
    max_publish_age_min: 0,
    exclude_hr: true,
    include_keywords: "",
    exclude_keywords: "",
    max_downloading: 3,
    max_total_size_gb: 0,
    max_daily_download_gb: 0,
    remove_seed_time_h: 0,
    remove_ratio: 0,
    remove_low_speed_kbs: 0,
    remove_low_speed_window_min: 30,
    remove_inactive_h: 0,
    remove_free_expired_incomplete: true,
    remove_with_data: true,
    smart_replace: false,
    smart_min_keep_h: 24,
    smart_max_mb_per_gb_h: 50,
    run_windows: [],
    run_window_mode: "inside",
    low_yield_rules: [],
    pause_dates: [],
    off_hours_incomplete: "",
  };
}

/** 从任务里取出可编辑的配置（编辑对话框、列表开关用）；运行时段整份复制，改它不动列表里的任务 */
export function configOf(task: BrushTask): BrushTaskForm {
  const base = defaultBrushConfig();
  const out = { ...base };
  for (const key of Object.keys(base) as (keyof BrushTaskConfig)[]) {
    (out as Record<string, unknown>)[key] = task[key];
  }
  out.path_space = task.path_space === true;
  out.run_windows = copyWindows(task.run_windows ?? []);
  out.run_window_mode = windowModeOf(task.run_window_mode);
  out.low_yield_rules = (task.low_yield_rules ?? []).map((r) => ({ ...r }));
  out.pause_dates = (task.pause_dates ?? []).map((d) => ({ ...d }));
  out.off_hours_incomplete =
    task.off_hours_incomplete === "remove" || task.off_hours_incomplete === "pause"
      ? task.off_hours_incomplete
      : "";
  return out;
}

/* ------------------------------------------------------------------ 停刷日期（#932 P1） */

/** 停刷日期最多几段（与 schedule.MaxDateRanges 一致） */
export const MAX_PAUSE_DATES = 20;

const DATE_RE = /^\d{4}-\d{2}-\d{2}$/;

/** 停刷日期写得对不对（与后端同样的规则）：对时是空串 */
export function pauseDatesProblem(rows: readonly BrushPauseRange[]): string {
  if (rows.length > MAX_PAUSE_DATES) return `停刷日期最多 ${MAX_PAUSE_DATES} 段`;
  for (const [i, r] of rows.entries()) {
    const from = r.from.trim();
    const to = r.to.trim();
    if (
      !DATE_RE.test(from) ||
      !DATE_RE.test(to) ||
      Number.isNaN(Date.parse(from)) ||
      Number.isNaN(Date.parse(to))
    )
      return `停刷日期第 ${i + 1} 段要填开始和结束日期`;
    if (to < from) return `停刷日期第 ${i + 1} 段的结束日期早于开始日期`;
    if (to > LAST_PAUSE_DATE) return `停刷日期第 ${i + 1} 段的日期不能晚于 ${LAST_PAUSE_DATE}`;
  }
  return "";
}

/** 停刷日期能写的最后一天（与后端一致：再往后一天是五位数的年份） */
const LAST_PAUSE_DATE = "9999-12-30";

/** 保存用的停刷日期：去空白、按开始日期排（与后端规整的结果一致） */
export function serializePauseDates(rows: readonly BrushPauseRange[]): BrushPauseRange[] {
  return rows
    .map((r) => ({ from: r.from.trim(), to: r.to.trim() }))
    .sort((a, b) => a.from.localeCompare(b.from));
}

/** 一段停刷日期的说明：「12-24 至 12-26」，同一天写「12-24」，不是今年的带年份 */
export function pauseRangeText(r: BrushPauseRange, now = new Date()): string {
  const year = String(now.getFullYear());
  const short = (d: string) => (d.startsWith(year + "-") ? d.slice(5) : d);
  return r.from === r.to ? short(r.from) : `${short(r.from)} 至 ${short(r.to)}`;
}

/* ------------------------------------------------------------------ 低收益规则组（#934） */

/** 低收益规则组最多几组（与 models.MaxBrushLowYieldRules 一致） */
export const MAX_LOW_YIELD_RULES = 5;

/** 低收益规则组的进度选项 */
export const LOW_YIELD_PROGRESS: readonly {
  value: BrushLowYieldRule["progress"];
  label: string;
}[] = [
  { value: "", label: "不限" },
  { value: "downloading", label: "下载中" },
  { value: "completed", label: "已下完" },
];

/** 新加的一组：最近 30 分钟平均上传低于 50 KB/s，不看人数、体积，不限进度 */
export function defaultLowYieldRule(): BrushLowYieldRule {
  return {
    name: "",
    window_min: 30,
    max_upload_kbs: 50,
    min_seeds: 0,
    min_size_gb: 0,
    max_size_gb: 0,
    progress: "",
  };
}

/** 规则组有没有写对（与后端 models.NormalizeLowYieldRules 一致）；对时为空串 */
export function lowYieldProblem(rules: readonly BrushLowYieldRule[]): string {
  if (rules.length > MAX_LOW_YIELD_RULES) return `低收益规则组最多 ${MAX_LOW_YIELD_RULES} 组`;
  for (const [i, r] of rules.entries()) {
    const n = `低收益规则组第 ${i + 1} 组`;
    if ([...r.name.trim()].length > 20) return `${n}的名称不能超过 20 个字`;
    if (!(Number.isInteger(r.window_min) && r.window_min >= 5 && r.window_min <= 1440))
      return `${n}的时间窗应为 5–1440 的整数分钟`;
    if (!(r.max_upload_kbs > 0)) return `${n}要填平均上传低于多少 KB/s`;
    if (!Number.isInteger(r.min_seeds)) return `${n}的做种人数要是整数`;
    if (r.min_seeds < 0 || r.min_size_gb < 0 || r.max_size_gb < 0)
      return `${n}的体积和做种人数不能是负数`;
    if (r.max_size_gb > 0 && r.min_size_gb > r.max_size_gb) return `${n}的最小体积不能大于最大体积`;
  }
  return "";
}

/** 一组规则的一句话说明（列表与摘要用）：「最近 30 分钟平均上传低于 50 KB/s，做种人数不少于 10，40 GB 以上，下载中」 */
export function lowYieldSummary(r: BrushLowYieldRule): string {
  const parts = [`最近 ${r.window_min} 分钟平均上传低于 ${r.max_upload_kbs} KB/s`];
  if (r.min_seeds > 0) parts.push(`做种人数不少于 ${r.min_seeds}`);
  if (r.min_size_gb > 0 && r.max_size_gb > 0) parts.push(`${r.min_size_gb}–${r.max_size_gb} GB`);
  else if (r.min_size_gb > 0) parts.push(`${r.min_size_gb} GB 以上`);
  else if (r.max_size_gb > 0) parts.push(`${r.max_size_gb} GB 以下`);
  const progress = LOW_YIELD_PROGRESS.find((p) => p.value === r.progress);
  if (r.progress && progress) parts.push(progress.label);
  return parts.join("，");
}

/* ------------------------------------------------------------------ 运行时段（#932） */

/** 运行时段最多几段（与 schedule.MaxWindows 一致） */
export const MAX_RUN_WINDOWS = 14;

/** 星期的按钮，从周一排到周日；值与后端一致（0 是星期日） */
export const WEEKDAYS: readonly { value: number; label: string }[] = [
  { value: 1, label: "一" },
  { value: 2, label: "二" },
  { value: 3, label: "三" },
  { value: 4, label: "四" },
  { value: 5, label: "五" },
  { value: 6, label: "六" },
  { value: 0, label: "日" },
];

/** 星期的快捷选择 */
export const WEEKDAY_PRESETS: readonly { label: string; days: readonly number[] }[] = [
  { label: "每天", days: [0, 1, 2, 3, 4, 5, 6] },
  { label: "工作日", days: [1, 2, 3, 4, 5] },
  { label: "周末", days: [0, 6] },
];

/**
 * 一段按什么选日子（#932 P2）：weekday 是按星期（存成没有 day_type），其余按内置的节假日日历。
 * 落在周末的法定假日算周末，调休上班的周末算工作日。
 */
export const DAY_TYPES: readonly { value: "weekday" | BrushDayType; label: string }[] = [
  { value: "weekday", label: "按星期" },
  { value: "workday", label: "工作日（含调休上班）" },
  { value: "weekend", label: "周末" },
  { value: "holiday", label: "工作日里的法定假日" },
];

/** 预览按没有节假日的一周画：工作日是周一到周五，周末是周六周日，工作日里的法定假日不画 */
const TYPICAL_DAYS: Record<BrushDayType, number[]> = {
  workday: [1, 2, 3, 4, 5],
  weekend: [0, 6],
  holiday: [],
};

const ALL_DAYS = [0, 1, 2, 3, 4, 5, 6];
const DAY_MIN = 24 * 60;

function dayTypeOf(w: Pick<BrushRunWindow, "day_type">): BrushDayType | undefined {
  return w.day_type && w.day_type in TYPICAL_DAYS ? w.day_type : undefined;
}

export function copyWindows(ws: readonly BrushRunWindow[]): BrushRunWindow[] {
  return ws.map((w) => {
    const t = dayTypeOf(w);
    return t
      ? { days: [], day_type: t, start: w.start, end: w.end }
      : { days: [...(w.days ?? [])], start: w.start, end: w.end };
  });
}

/** 有没有按节假日日历选日子的段 */
export function usesCalendar(ws: readonly BrushRunWindow[]): boolean {
  return ws.some((w) => dayTypeOf(w) !== undefined);
}

/** 节假日日历的说明：内置了哪几年、没有数据时怎么算、预览怎么画。years 为空（还没读到）时不写年份 */
export function calendarNote(years: readonly number[]): string {
  const span = years.length
    ? `${years[0]}${years.length > 1 ? `–${years[years.length - 1]}` : ""} 年，`
    : "";
  return `工作日、周末、工作日里的法定假日按内置的放假安排（${span}国务院办公厅每年的通知）算，没有数据的年份按周一到周五是工作日、没有工作日里的法定假日；上面的预览按没有节假日的一周画`;
}

/** 运行时段的模式；空值（老任务）按「时段内加种」 */
export function windowModeOf(mode: string | undefined): BrushWindowMode {
  return mode === "outside" ? "outside" : "inside";
}

/** 编辑框里的时段：「每天」（空数组）展开成 7 天都选中，星期按周一到周日排；按日子类型的段星期留空 */
export function windowRows(ws: readonly BrushRunWindow[]): BrushRunWindow[] {
  return copyWindows(ws).map((w) =>
    w.day_type ? w : { ...w, days: w.days.length ? w.days : [...ALL_DAYS] },
  );
}

/** 保存的时段：星期从小到大，7 天都选了写成空数组（每天）；按日子类型的段写 day_type、星期留空 */
export function serializeWindows(rows: readonly BrushRunWindow[]): BrushRunWindow[] {
  return rows.map((w) => {
    const t = dayTypeOf(w);
    if (t) return { days: [], day_type: t, start: w.start, end: w.end };
    const days = [...new Set(w.days)].sort((a, b) => a - b);
    return { days: days.length === 7 ? [] : days, start: w.start, end: w.end };
  });
}

/** HH:MM 换成一天里的分钟；写得不对时为 null */
export function clockMinutes(v: string): number | null {
  const m = /^(\d{1,2}):(\d{2})$/.exec(v.trim());
  if (!m) return null;
  const h = Number(m[1]);
  const min = Number(m[2]);
  if (h > 23 || min > 59) return null;
  return h * 60 + min;
}

/** 结束时间旁边的标记：结束早于开始是「次日」，相等是整整「24 小时」 */
export function windowEndTag(w: Pick<BrushRunWindow, "start" | "end">): string {
  const s = clockMinutes(w.start);
  const e = clockMinutes(w.end);
  if (s === null || e === null) return "";
  if (e < s) return "次日";
  if (e === s) return "24 小时";
  return "";
}

/** 时段有没有写对；对时为空串，不对时是给用户看的说明（第几段、哪里不对） */
export function windowProblem(rows: readonly BrushRunWindow[]): string {
  if (rows.length > MAX_RUN_WINDOWS) return `运行时段最多 ${MAX_RUN_WINDOWS} 段`;
  for (const [i, w] of rows.entries()) {
    if (!dayTypeOf(w) && !w.days.length) return `运行时段第 ${i + 1} 段至少选一天`;
    if (clockMinutes(w.start) === null || clockMinutes(w.end) === null)
      return `运行时段第 ${i + 1} 段要填开始和结束时间`;
  }
  return "";
}

/** 一天里的一段 [from, to)，单位分钟 */
export interface DaySpan {
  from: number;
  to: number;
}

function mergeSpans(spans: DaySpan[]): DaySpan[] {
  const sorted = spans.filter((x) => x.to > x.from).sort((a, b) => a.from - b.from);
  const out: DaySpan[] = [];
  for (const x of sorted) {
    const last = out.at(-1);
    if (last && x.from <= last.to) last.to = Math.max(last.to, x.to);
    else out.push({ ...x });
  }
  return out;
}

/**
 * 一周预览：周一到周日每天能加种的时间段（与 schedule.InWindows 同一个算法：
 * 跨零点的部分算在开始那天、落到第二天的日历上；多段取并集；「时段内不加种」取反）。没有时段时全天都能加种。
 * rows 是编辑框里的行：「每天」是 7 天都选中，一天都没选的段不画（保存时会被拦下）。
 * 按日子类型的段按没有节假日的一周画：工作日画周一到周五，周末画周六周日，工作日里的法定假日不画。
 */
export function weekPreview(
  rows: readonly BrushRunWindow[],
  mode: BrushWindowMode,
): { day: number; label: string; spans: DaySpan[] }[] {
  const covered = new Map<number, DaySpan[]>(ALL_DAYS.map((d) => [d, []]));
  for (const w of rows) {
    const s = clockMinutes(w.start);
    const e = clockMinutes(w.end);
    if (s === null || e === null) continue;
    const t = dayTypeOf(w);
    for (const d of t ? TYPICAL_DAYS[t] : w.days) {
      if (e > s) {
        covered.get(d)?.push({ from: s, to: e });
        continue;
      }
      covered.get(d)?.push({ from: s, to: DAY_MIN });
      covered.get((d + 1) % 7)?.push({ from: 0, to: e });
    }
  }
  return WEEKDAYS.map(({ value, label }) => {
    const on = mergeSpans(covered.get(value) ?? []);
    if (!rows.length) return { day: value, label, spans: [{ from: 0, to: DAY_MIN }] };
    if (mode === "inside") return { day: value, label, spans: on };
    const off: DaySpan[] = [];
    let at = 0;
    for (const x of on) {
      if (x.from > at) off.push({ from: at, to: x.from });
      at = Math.max(at, x.to);
    }
    if (at < DAY_MIN) off.push({ from: at, to: DAY_MIN });
    return { day: value, label, spans: off };
  });
}

function clockText(minutes: number): string {
  return `${String(Math.floor(minutes / 60)).padStart(2, "0")}:${String(minutes % 60).padStart(2, "0")}`;
}

/** 预览里一天的文字（给读屏用）：「周一能加种：00:00–01:00、17:30–24:00」，一段都没有时「周一不能加种」 */
export function dayPreviewText(label: string, spans: readonly DaySpan[]): string {
  if (!spans.length) return `周${label}不能加种`;
  return `周${label}能加种：${spans.map((x) => `${clockText(x.from)}–${clockText(x.to)}`).join("、")}`;
}

/** 列表里的「暂停加种」：任务开着、有运行时段、现在不能加种时给出原因，否则为空 */
export function brushPausedReason(task: Pick<BrushTask, "enabled" | "run_window_state">): string {
  const st = task.run_window_state;
  if (!task.enabled || !st || st.can_add) return "";
  return st.reason || "暂停加种";
}

/** 删种规则的一句话说明；一条都没开时提醒「只在免费到期时删」或「不会自动删」 */
export function removalSummary(c: BrushTaskConfig): string {
  const parts: string[] = [];
  if (c.remove_seed_time_h > 0) parts.push(`做种满 ${c.remove_seed_time_h} 小时`);
  if (c.remove_ratio > 0) parts.push(`分享率到 ${c.remove_ratio}`);
  if (c.remove_low_speed_kbs > 0)
    parts.push(`${c.remove_low_speed_window_min} 分钟平均上传低于 ${c.remove_low_speed_kbs} KB/s`);
  if (c.remove_inactive_h > 0) parts.push(`${c.remove_inactive_h} 小时没有活动`);
  if (c.remove_free_expired_incomplete) parts.push("免费到期时尚未下完");
  const groups = c.low_yield_rules?.length ?? 0;
  if (groups) parts.push(`${groups} 组低收益规则`);
  const scheduled = (c.run_windows?.length ?? 0) + (c.pause_dates?.length ?? 0) > 0;
  if (scheduled && c.off_hours_incomplete === "remove") parts.push("不加种的时段里没下完");
  if (!parts.length) return "不会自动删种";
  return parts.join("、");
}

/** 限额的一句话说明 */
export function limitSummary(c: BrushTaskConfig): string {
  const parts = [`同时下载 ${c.max_downloading} 个`];
  if (c.max_total_size_gb > 0) parts.push(`任务总体积 ${c.max_total_size_gb} GB`);
  if (c.max_daily_download_gb > 0) parts.push(`每天加入 ${c.max_daily_download_gb} GB`);
  if (c.smart_replace && c.max_total_size_gb > 0) parts.push("择优刷流");
  return parts.join(" · ");
}

/** 有 H&R、做种要求未知时的拒收原因（与后端 brushRejectHRUnknown 一致） */
export const HR_UNKNOWN_REASON = "H&R 要求的做种时长未知";

/** 普通种不在允许范围时的拒收原因（与后端 brushRejectDiscount(NONE) 一致） */
export const NONE_REJECT_REASON = "优惠类型 无优惠 不在允许范围";

/** 任务关闭时这一轮的停止原因（与后端 brushStopDisabled 一致） */
export const DISABLED_STOP_REASON = "任务已关闭，不加种";

/**
 * 站点的分享率保护已触发时这一轮的停止原因（与后端 brushStopRatioGuard 一致）：不加种、不换种，
 * 采样与删种照常，任务开关不动。恢复在「全局设置 → 分享率保护」。
 */
export const RATIO_GUARD_STOP_REASON = "分享率保护已停止加种";

/** 列表里那一行：任务的站点现在处于分享率保护触发状态时写停止原因，否则为空（trippedIds 是已触发的站点 ID，小写） */
export function brushGuardReason(
  task: Pick<BrushTask, "site_name">,
  trippedIds: ReadonlySet<string>,
): string {
  return trippedIds.has(task.site_name.trim().toLowerCase()) ? RATIO_GUARD_STOP_REASON : "";
}

/**
 * 「立即运行」之后弹的提示：结论在前，原因在后。没读列表的一轮（任务关闭、不在运行时段、开始时就到了限额）不写
 * 「列表 0 个」：停止原因在前，写明这一轮没读列表（不然看起来像站点返回了空列表）。因为任务关闭停下的一轮只处理了
 * 已加入的种子，用黄色提示告诉用户打开开关才会加种；按这一轮的停止原因判断，不看页面上的开关（别的页面或 App
 * 可能刚改过它，页面还没刷新）。
 */
export function runMessage(
  r: BrushRunResult,
  error?: string,
): { tone: "ok" | "warn" | "error"; text: string } {
  if (error) return { tone: "error", text: `运行失败：${error}` };
  const off = !r.list_read && r.stopped === DISABLED_STOP_REASON;
  const guarded = r.stopped === RATIO_GUARD_STOP_REASON;
  const parts: string[] = [];
  if (off) {
    parts.push("任务没有开启：这一轮只处理了已加入的种子，没读列表、不加种");
  } else if (guarded && !r.list_read) {
    parts.push(`${RATIO_GUARD_STOP_REASON}：这一轮只处理了已加入的种子，没读列表、不加种`);
  } else if (!r.list_read) {
    if (r.stopped) parts.push(r.stopped);
    parts.push("这一轮没读列表");
  } else {
    parts.push(`列表 ${r.listed} 个，符合条件 ${r.eligible} 个，加入 ${r.added} 个`);
    const rejected = r.rejected ?? [];
    if (!r.eligible && rejected.length) {
      const top = rejected.slice(0, 2);
      let why = `不符合的原因：${top.map((x) => `${x.reason} ${x.count} 个`).join("、")}`;
      if (top.some((x) => x.reason === HR_UNKNOWN_REASON))
        why += "（可以在站点设置里填写 H&R 做种要求）";
      if (top.some((x) => x.reason === NONE_REJECT_REASON))
        why += "（要收没有优惠的普通种，把「无优惠」加进优惠类型，手机上填 NONE）";
      parts.push(why);
    }
  }
  if (r.removed) parts.push(`删除 ${r.removed} 个`);
  if (r.gone) parts.push(`${r.gone} 个已不在下载器里`);
  if (r.paused) parts.push(`暂停 ${r.paused} 个没下完的`);
  if (r.resumed) parts.push(`恢复 ${r.resumed} 个`);
  if (r.list_read && r.stopped) parts.push(r.stopped);
  const errs = r.errors ?? [];
  if (errs.length) parts.push(`${errs.length} 个错误：${errs[0]}`);
  const tail = off
    ? "。打开开关后才会加种"
    : guarded
      ? "。确认原因后到「全局设置 → 分享率保护」恢复"
      : "";
  const text = parts.join("；") + tail;
  return { tone: off || guarded || errs.length ? "warn" : "ok", text };
}

/**
 * 删除任务没删成、接口回 502，正文是 BrushDeleteResult（带 failed）：选了保留、有种子保留失败，或者交给自动删种时
 * 有刷流暂停的种子没能恢复下载（#932 P3）。是这种情况时返回它，别的错误（任务正在运行一轮、任务不存在、回的不是 JSON）
 * 返回 null。
 */
export function brushDeleteFailure(e: unknown): BrushDeleteResult | null {
  if (!(e instanceof ApiError) || e.status !== 502) return null;
  try {
    const body = JSON.parse(e.message) as BrushDeleteResult | null;
    return body && Array.isArray(body.failed) ? body : null;
  } catch {
    return null;
  }
}

/** 删掉任务以后的提示：count 是删除前任务名下在做的种子数 */
export function brushDeletedText(
  choice: BrushDeleteTorrents,
  res: BrushDeleteResult | undefined,
  count: number,
): string {
  if (choice === "handover") {
    return count > 0 ? `已删除，留下的 ${count} 个种子交给自动删种` : "已删除";
  }
  const parts = ["已删除"];
  if (res?.kept) parts.push(`${res.kept} 个种子已保留`);
  if (res?.missing) parts.push(`${res.missing} 个已不在下载器里`);
  return parts.join("，");
}

/**
 * 下次运行时间（毫秒）；从没运行过时为 null（启动后一分钟内会跑）。按间隔到点；有运行时段时，
 * 能否加种的状态先变（过了时段的边界）也会跑一轮（与后端 scheduler.brushDue 一致），取早的那个。
 */
export function nextRunAt(
  task: Pick<BrushTask, "last_run_at" | "interval_min"> &
    Partial<Pick<BrushTask, "run_window_state">>,
): number | null {
  if (!task.last_run_at) return null;
  const t = Date.parse(task.last_run_at);
  if (Number.isNaN(t)) return null;
  const byInterval = t + task.interval_min * 60_000;
  const edge = Date.parse(task.run_window_state?.next_change ?? "");
  return Number.isNaN(edge) ? byInterval : Math.min(byInterval, edge);
}

type Tone = "ok" | "warn" | "dang" | "info" | "primary" | "neutral";

const RUN_STATUS: Record<BrushRun["status"], { label: string; tone: Tone }> = {
  running: { label: "进行中", tone: "primary" },
  ok: { label: "成功", tone: "ok" },
  partial: { label: "部分失败", tone: "warn" },
  failed: { label: "失败", tone: "dang" },
  interrupted: { label: "没跑完", tone: "warn" },
};

/** 运行记录的状态与颜色；不认识的原样显示 */
export function brushRunStatus(status: string): { label: string; tone: Tone } {
  return RUN_STATUS[status as BrushRun["status"]] ?? { label: status, tone: "neutral" };
}

export function brushRunTrigger(trigger: string): string {
  if (trigger === "manual") return "手动";
  if (trigger === "schedule") return "定时";
  return trigger;
}

const STEP_KIND: Record<BrushRunStep["kind"], string> = {
  list: "列表",
  reject: "不符合",
  add: "加入",
  remove: "删除",
  gone: "已不在",
  skip: "跳过",
  stop: "停下",
  error: "出错",
  info: "说明",
  pause: "暂停",
  resume: "恢复",
};

export function brushStepKind(kind: string): string {
  return STEP_KIND[kind as BrushRunStep["kind"]] ?? kind;
}

/**
 * 这一轮用了多久：「8 秒」「2 分 5 秒」；还在跑、没记下结束时间时为空。
 * 没跑完的一轮也为空：它的结束时间是下次启动补记的时刻，不是这一轮真的停下的时刻。
 */
export function brushRunDuration(
  run: Pick<BrushRun, "started_at" | "finished_at"> & { status?: BrushRun["status"] },
): string {
  if (!run.finished_at || run.status === "interrupted") return "";
  const ms = Date.parse(run.finished_at) - Date.parse(run.started_at);
  if (!Number.isFinite(ms) || ms < 0) return "";
  const sec = Math.round(ms / 1000);
  if (sec < 60) return `${sec} 秒`;
  const min = Math.floor(sec / 60);
  return sec % 60 ? `${min} 分 ${sec % 60} 秒` : `${min} 分`;
}
