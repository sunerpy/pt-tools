import {
  ApiError,
  type BrushDeleteResult,
  type BrushDeleteTorrents,
  type BrushRun,
  type BrushRunResult,
  type BrushRunStep,
  type BrushTask,
  type BrushTaskConfig,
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

/** 新建任务的默认值：关闭、10 分钟一轮、同时下载 3 个、只收免费、排除 H&R、免费到期未完成就删 */
export function defaultBrushConfig(): BrushTaskConfig {
  return {
    name: "",
    enabled: false,
    site_name: "",
    downloader_id: 0,
    save_path: "",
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
  };
}

/** 从任务里取出可编辑的配置（编辑对话框用） */
export function configOf(task: BrushTask): BrushTaskConfig {
  const base = defaultBrushConfig();
  const out = { ...base };
  for (const key of Object.keys(base) as (keyof BrushTaskConfig)[]) {
    (out as Record<string, unknown>)[key] = task[key];
  }
  return out;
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
  if (!parts.length) return "不会自动删种";
  return parts.join("、");
}

/** 限额的一句话说明 */
export function limitSummary(c: BrushTaskConfig): string {
  const parts = [`同时下载 ${c.max_downloading} 个`];
  if (c.max_total_size_gb > 0) parts.push(`任务总体积 ${c.max_total_size_gb} GB`);
  if (c.max_daily_download_gb > 0) parts.push(`每天加入 ${c.max_daily_download_gb} GB`);
  return parts.join(" · ");
}

/** 有 H&R、做种要求未知时的拒收原因（与后端 brushRejectHRUnknown 一致） */
export const HR_UNKNOWN_REASON = "H&R 要求的做种时长未知";

/** 普通种不在允许范围时的拒收原因（与后端 brushRejectDiscount(NONE) 一致） */
export const NONE_REJECT_REASON = "优惠类型 无优惠 不在允许范围";

/** 「立即运行」之后弹的提示：结论在前，原因在后 */
export function runMessage(
  r: BrushRunResult,
  error?: string,
): { tone: "ok" | "warn" | "error"; text: string } {
  if (error) return { tone: "error", text: `运行失败：${error}` };
  const parts = [`列表 ${r.listed} 个，符合条件 ${r.eligible} 个，加入 ${r.added} 个`];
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
  if (r.removed) parts.push(`删除 ${r.removed} 个`);
  if (r.gone) parts.push(`${r.gone} 个已不在下载器里`);
  if (r.stopped) parts.push(r.stopped);
  const errs = r.errors ?? [];
  if (errs.length) parts.push(`${errs.length} 个错误：${errs[0]}`);
  return { tone: errs.length ? "warn" : "ok", text: parts.join("；") };
}

/**
 * 删除任务时选了保留、有种子保留失败：接口回 502，正文是 BrushDeleteResult（带 failed）。
 * 是这种情况时返回它，别的错误（任务正在运行一轮、任务不存在、回的不是 JSON）返回 null。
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

/** 下次运行时间（毫秒）；从没运行过时为 null（启动后一分钟内会跑） */
export function nextRunAt(task: Pick<BrushTask, "last_run_at" | "interval_min">): number | null {
  if (!task.last_run_at) return null;
  const t = Date.parse(task.last_run_at);
  if (Number.isNaN(t)) return null;
  return t + task.interval_min * 60_000;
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
