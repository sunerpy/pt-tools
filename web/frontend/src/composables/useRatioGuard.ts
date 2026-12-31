import { computed, ref } from "vue";
import {
  ApiError,
  ratioGuardApi,
  type RatioGuardResumeResult,
  type RatioGuardSiteStatus,
  type RatioGuardStatus,
} from "../api";
import { guardErrorText, sameSite, trippedSites } from "../utils/ratioGuard";

/**
 * 分享率保护的状态（GET /api/ratio-guard），整个页面共用一份：顶部提示条、首页待处理、站点详情、
 * 刷流任务列表与全局设置里的站点状态表都看它。
 *
 * 外壳挂载时开始轮询（每 2 分钟，标签页隐藏时不读），恢复、单站开关以后马上再读一次。状态里带着每站 72 小时的样本，
 * 比状态栏那几个请求大得多，所以不跟着 30 秒一拍的状态栏走。读失败时保留上一次的结果（网络抖一下提示条不会闪没）。
 *
 * 写成模块级的 ref 而不是 Pinia store：站点详情、刷流任务、全局设置的测试没有装 Pinia（同 useAssistantStatus）。
 */
const POLL_MS = 120_000;
const REQUEST_TIMEOUT_MS = 8_000;

const status = ref<RatioGuardStatus | null>(null);
/** 最近一次读取失败的原因，读成功后清空；errorCode 是 HTTP 状态码（503 = 保护没有初始化） */
const error = ref("");
const errorCode = ref(0);
let fetchedAt = 0;
let seq = 0;
let timer: number | null = null;

export const ratioGuardStatus = computed(() => status.value);
export const ratioGuardError = computed(() => error.value);
export const ratioGuardErrorCode = computed(() => errorCode.value);
export const ratioGuardTripped = computed(() => trippedSites(status.value));
/** 已触发的站点 ID（小写） */
export const ratioGuardTrippedIds = computed(
  () => new Set(ratioGuardTripped.value.map((s) => s.site.toLowerCase())),
);

/** 按站点设置里的名字找这个站点的保护状态（不分大小写）；状态里没有它（站点没启用、还没读到）时为 undefined */
export function ratioGuardSite(name: string): RatioGuardSiteStatus | undefined {
  return status.value?.sites.find((s) => sameSite(s.site, name));
}

export async function refreshRatioGuard(): Promise<void> {
  const my = ++seq;
  try {
    const st = await ratioGuardApi.status(AbortSignal.timeout(REQUEST_TIMEOUT_MS));
    if (my !== seq) return;
    status.value = st;
    error.value = "";
    errorCode.value = 0;
    fetchedAt = Date.now();
  } catch (e) {
    if (my !== seq) return;
    error.value = guardErrorText(e, "读取分享率保护状态失败");
    errorCode.value = e instanceof ApiError ? e.status : 0;
  }
}

function onVisible() {
  if (!document.hidden && Date.now() - fetchedAt > 30_000) void refreshRatioGuard();
}

export function startRatioGuardPolling(): void {
  if (timer !== null) return;
  void refreshRatioGuard();
  timer = window.setInterval(() => {
    if (!document.hidden) void refreshRatioGuard();
  }, POLL_MS);
  document.addEventListener("visibilitychange", onVisible);
}

export function stopRatioGuardPolling(): void {
  if (timer !== null) {
    window.clearInterval(timer);
    timer = null;
  }
  document.removeEventListener("visibilitychange", onVisible);
}

/**
 * 页面打开时要一份较新的状态：外壳在轮询、且上一次读到的超过 maxAgeMs 才再读一次。
 * 外壳没在轮询（没挂外壳、单独挂载的页面）时不发请求。
 */
export function refreshRatioGuardIfStale(maxAgeMs = 15_000): void {
  if (timer === null) return;
  if (Date.now() - fetchedAt > maxAgeMs) void refreshRatioGuard();
}

/** 手动恢复一个已触发的站点，成功后马上再读一次状态 */
export async function resumeRatioGuard(
  site: string,
  resumeTorrents: boolean,
): Promise<RatioGuardResumeResult> {
  const res = await ratioGuardApi.resume(site, resumeTorrents);
  await refreshRatioGuard();
  return res;
}

/** 对单个站点关掉或重新打开保护（name 是站点设置里的名字）；成功后先改本地的一份，再读一次状态 */
export async function setRatioGuardSiteDisabled(name: string, disabled: boolean): Promise<void> {
  await ratioGuardApi.setSiteDisabled(name, disabled);
  const hit = ratioGuardSite(name);
  if (hit) hit.disabled = disabled;
  void refreshRatioGuard();
}

/** 只给测试用：回到没读过的状态 */
export function resetRatioGuardForTest(): void {
  stopRatioGuardPolling();
  seq++;
  status.value = null;
  error.value = "";
  errorCode.value = 0;
  fetchedAt = 0;
}
