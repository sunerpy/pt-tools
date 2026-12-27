<script setup lang="ts">
import {
  attendanceApi,
  chatopsApi,
  downloaderDirectoriesApi,
  type DownloaderDirectory,
  downloadersApi,
  type DownloaderSetting,
  type FilterRule,
  filterRulesApi,
  type NotificationConfig,
  type RSSConfig,
  type SiteAttendance,
  type SiteConfig,
  type SiteLoginState,
  sitesApi,
  type TaskItem,
  tasksApi,
  type UserInfoHistoryResponse,
  type UserInfoResponse,
  userInfoApi,
} from "@/api";
import DownloaderPathInput from "@/components/downloader/DownloaderPathInput.vue";
import PtIcon from "@/components/PtIcon";
import RatioGuardResumeDialog from "@/components/settings/RatioGuardResumeDialog.vue";
import PtBars from "@/components/ui/PtBars.vue";
import { dailyUploadSeries } from "@/utils/dailySeries";
import PtDataState from "@/components/ui/PtDataState.vue";
import PtHeadSub from "@/components/ui/PtHeadSub.vue";
import PtPanel from "@/components/ui/PtPanel.vue";
import PtStatusPill from "@/components/ui/PtStatusPill.vue";
import PtTag from "@/components/ui/PtTag.vue";
import { ElMessage, ElMessageBox } from "element-plus";
import { useDataState } from "@/composables/useDataState";
import { isProbeSuccess, probeStatusLabel } from "@/utils/probeStatus";
import { attendanceChallengeText, attendanceView } from "@/utils/attendanceStatus";
import { formatRatio, formatShortDateTime } from "@/utils/format";
import { isPlaceholderRssUrl, rssBelongsToSite, rssHost } from "@/utils/rss";
import { clearKeywordCache, updateCachedHRPolicy } from "@/utils/searchCache";
import { useIsMobile } from "@/composables/useIsMobile";
import {
  ratioGuardError,
  ratioGuardSite,
  ratioGuardStatus,
  refreshRatioGuardIfStale,
  setRatioGuardSiteDisabled,
} from "@/composables/useRatioGuard";
import {
  guardErrorText,
  pausedText,
  RATIO_GUARD_SETTINGS_PATH,
  stoppedText,
  tripReasonText,
} from "@/utils/ratioGuard";
import { computed, onMounted, reactive, ref, watch } from "vue";
import { useRoute, useRouter } from "vue-router";

const route = useRoute();
const router = useRouter();
/* ≤768 时外壳隐藏页头，页头动作得原地落回页面（Teleport 的 disabled） */
const isMobile = useIsMobile();

const siteName = computed(() => route.params.name as string);
const isColaPT = computed(() => siteName.value.toLowerCase() === "colapt");
/**
 * 六态（设计文档 §5）。这一页比列表页更要紧：加载失败时 form 停在默认值上，
 * 而「保存配置」会把这份默认值 PUT 回去，等于用空配置覆盖掉真实站点配置。
 * 所以失败时不渲染表单、也不允许保存。
 */
const { loading, state, errorText, run } = useDataState();
/** 加载失败（含无权限）时锁住表单与保存 */
const loadFailed = computed(() => state.value === "error" || state.value === "perm");
/**
 * 详情至少成功读回来过一次。在那之前 form 是默认空表单 —— 首次加载中、失败后点重试又在加载中，
 * 都不是 error / perm，只看 loadFailed 的话写操作照样放行，一点就用空配置覆盖站点、删光订阅。
 */
const loaded = ref(false);
/** 三处写操作（保存配置、添加 RSS、编辑 RSS）共用的锁：没加载成功过、正在加载、加载失败 */
const writeLocked = computed(() => !loaded.value || loading.value || loadFailed.value);
const saving = ref(false);
const addingRss = ref(false);
const rssDialogVisible = ref(false);
const downloaders = ref<DownloaderSetting[]>([]);
const filterRules = ref<FilterRule[]>([]);
/**
 * 全量规则（含停用的），只用于把 filter_rule_ids 翻成名字。
 * filterRules 里只留启用的（编辑弹窗的下拉不该给出停用项），拿它查名会把
 * 「关联着但已停用」的规则显示成「已删除」—— 两件事的处理方式完全不同。
 */
const allFilterRules = ref<FilterRule[]>([]);
const availableConfs = ref<NotificationConfig[]>([]);
const downloaderDirectories = ref<Record<number, DownloaderDirectory[]>>({});

/** 详情读回来之前的默认空表单（首次加载与切站时用） */
function emptySiteForm(): SiteConfig {
  return {
    enabled: false,
    auth_method: "cookie",
    cookie: "",
    api_key: "",
    api_url: "",
    passkey: "",
    upload_limit_kbs: 0,
    download_limit_kbs: 0,
    seeding_capacity_gb: 0,
    hr_mark_only: false,
    hr_seed_time_h: 0,
    hr_upload_ratio: 0,
    rss: [],
  };
}

const form = ref<SiteConfig>(emptySiteForm());
const savedCookieHidden = computed(() => form.value.has_cookie === true && !form.value.cookie);

// 示例 RSS 配置（不存入数据库，仅用于展示）
const exampleRssConfigs: Record<string, RSSConfig[]> = {
  springsunday: [
    {
      name: "SpringSunday 电视剧",
      url: "https://springxxx.xxx/torrentrss.php?passkey=xxx",
      category: "Tv",
      tag: "SpringSunday",
      interval_minutes: 5,
      is_example: true,
    },
  ],
  hdsky: [
    {
      name: "HDSky 电影",
      url: "https://hdsky.xxx/torrentrss.php?passkey=xxx",
      category: "Mv",
      tag: "HDSKY",
      interval_minutes: 5,
      is_example: true,
    },
  ],
  mteam: [
    {
      name: "M-Team 电视剧",
      url: "https://rss.m-team.xxx/api/rss/xxx",
      category: "Tv",
      tag: "MT",
      interval_minutes: 10,
      is_example: true,
    },
  ],
};

// 获取当前站点的示例 RSS
const exampleRss = computed(() => {
  const name = siteName.value.toLowerCase();
  return exampleRssConfigs[name] || [];
});

// 显示的 RSS 列表（真实数据 + 示例数据）
const displayRssList = computed(() => {
  const realRss = form.value.rss || [];
  // 如果有真实数据，只显示真实数据
  if (realRss.length > 0) {
    return realRss;
  }
  // 如果没有真实数据，显示示例数据
  return exampleRss.value;
});

// 是否显示的是示例数据
const showingExamples = computed(() => {
  return (form.value.rss || []).length === 0 && exampleRss.value.length > 0;
});

// API Key 输入框占位符（根据站点显示不同提示）
const apiKeyPlaceholder = computed(() => {
  const name = siteName.value.toLowerCase();
  if (name === "hddolby") {
    return "从站点 RSS 订阅页面获取 RSSKEY";
  }
  if (name === "colapt") {
    return "请填写 ColaPT API Key";
  }
  if (name === "piggo") {
    return "粘贴猪猪「个人中心 → 安全设定」建立的存取令牌";
  }
  return "从 M-Team 个人设置中获取";
});

/**
 * 「API URL」一栏与右栏摘要显示的接口地址：数据库里存的（M-Team 由启动时按站点定义写入）。
 * 猪猪的实验室接口就在站点地址下，数据库里不存，显示站点定义的地址，不留一栏空白。
 * 只是显示：保存时照旧发 form.api_url。
 */
const apiUrlShown = computed(() => {
  if (form.value.api_url) return form.value.api_url;
  if (siteName.value.toLowerCase() === "piggo") return form.value.urls?.[0] ?? "";
  return "";
});

/**
 * 站点定义里有多个地址时才能选首选地址（#1001）。另有网页地址（web_url）的站点（M-Team、猪猪）不能选：
 * 请求发到接口地址，几个地址里还有网页前端，选了它可能整个站点都用不了，服务端也不收。
 */
const hasUrlChoice = computed(() => (form.value.urls?.length ?? 0) > 1 && !form.value.web_url);

/**
 * 首选地址选择框的值：没选（空串）时显示第一个地址。选回第一个地址存空串，表示用默认，
 * 站点定义以后调整了地址顺序也跟着默认走。
 */
const preferredChoice = computed({
  get: () => form.value.preferred_url || form.value.urls?.[0] || "",
  set: (v: string) => {
    form.value.preferred_url = v === form.value.urls?.[0] ? "" : v;
  },
});

const newRss = reactive<RSSConfig>({
  name: "",
  url: "",
  category: "",
  tag: "",
  interval_minutes: 10,
  downloader_id: undefined,
  download_path: "",
  filter_rule_ids: [],
  pause_on_free_end: false,
  free_end_delete: false,
  filter_mode: "",
  notify_mode: "",
  notify_conf_ids: "[]",
  max_notifications_per_hour: 100,
});

const editRssDialogVisible = ref(false);
const editingRss = reactive<RSSConfig>({
  id: undefined,
  name: "",
  url: "",
  category: "",
  tag: "",
  interval_minutes: 10,
  downloader_id: undefined,
  download_path: "",
  filter_rule_ids: [],
  pause_on_free_end: false,
  free_end_delete: false,
  filter_mode: "",
  notify_mode: "",
  notify_conf_ids: "[]",
  max_notifications_per_hour: 100,
});
const editingRssIndex = ref(-1);

/** RSS 的「免费结束时没下完」：不处理、暂停、删除，存成 pause_on_free_end 与 free_end_delete 两项 */
type FreeEndAction = "none" | "pause" | "delete";

function freeEndActionOf(r: RSSConfig): FreeEndAction {
  if (!r.pause_on_free_end) return "none";
  return r.free_end_delete ? "delete" : "pause";
}

function setFreeEndAction(r: RSSConfig, v: FreeEndAction) {
  r.pause_on_free_end = v !== "none";
  r.free_end_delete = v === "delete";
}

type RadioValue = string | number | boolean | undefined;
const setNewFreeEnd = (v: RadioValue) => setFreeEndAction(newRss, v as FreeEndAction);
const setEditFreeEnd = (v: RadioValue) => setFreeEndAction(editingRss, v as FreeEndAction);
const updatingRss = ref(false);

/**
 * RSS 链接的提醒：示例里的占位地址（hdsky.xxx 这类）取不到任何种子，保存时拦下；
 * 域名不像是这个站点的只提醒（多半是贴错了站点的链接），不拦。
 */
function rssUrlProblem(raw: string): { block: boolean; text: string } | null {
  const url = raw.trim();
  if (!url) return null;
  if (isPlaceholderRssUrl(url)) {
    return {
      block: true,
      text: `这是示例里的占位地址（${rssHost(url)}），取不到任何种子：填站点 RSS 页上给你的链接`,
    };
  }
  const siteUrls = [...(form.value.urls || []), form.value.api_url];
  if (rssHost(url) && !rssBelongsToSite(url, siteUrls)) {
    const site = siteUrls.map((u) => (u ? rssHost(u.includes("://") ? u : `https://${u}`) : ""));
    const known = [...new Set(site.filter(Boolean))].join("、");
    return {
      block: false,
      text: `链接的域名 ${rssHost(url)} 不像是这个站点的${known ? `（${known}）` : ""}，确认没贴错站点`,
    };
  }
  return null;
}

const newRssProblem = computed(() => rssUrlProblem(newRss.url));
const editRssProblem = computed(() => rssUrlProblem(editingRss.url));

/** 「试一下」链接的结果：ok 时是取到几条，否则是说明哪一步出了问题；链接改了就清掉 */
const rssLinkTest = reactive({ loading: false, url: "", ok: false, text: "" });

async function testRssLink(raw: string) {
  const url = raw.trim();
  if (!url) {
    ElMessage.error("先填链接");
    return;
  }
  rssLinkTest.loading = true;
  rssLinkTest.url = url;
  rssLinkTest.text = "";
  try {
    // 带上当前站点：站点代理按 RSS 所属的站点判定走不走代理
    const res = await sitesApi.testRssLink(url, siteName.value);
    if (rssLinkTest.url !== url) return;
    rssLinkTest.ok = true;
    const latest = res.titles?.[0] ? `，最新一条「${res.titles[0]}」` : "";
    rssLinkTest.text = `能用：取到 ${res.count} 条${latest}`;
  } catch (e) {
    if (rssLinkTest.url !== url) return;
    rssLinkTest.ok = false;
    rssLinkTest.text = ((e as Error)?.message || "试的时候出错了").trim();
  } finally {
    if (rssLinkTest.url === url) rssLinkTest.loading = false;
  }
}

/** 这个链接的试验结果（链接改了以后不显示旧结果） */
function rssLinkTestFor(raw: string) {
  return rssLinkTest.url && rssLinkTest.url === raw.trim() && !rssLinkTest.loading
    ? rssLinkTest
    : null;
}

function parseConfIDs(raw: string | undefined): number[] {
  if (!raw) return [];
  try {
    const parsed = JSON.parse(raw);
    return Array.isArray(parsed) ? parsed.filter((n) => typeof n === "number") : [];
  } catch {
    return [];
  }
}

const newRssConfIDs = computed<number[]>({
  get: () => parseConfIDs(newRss.notify_conf_ids),
  set: (v) => {
    newRss.notify_conf_ids = JSON.stringify(v || []);
  },
});

const editingRssConfIDs = computed<number[]>({
  get: () => parseConfIDs(editingRss.notify_conf_ids),
  set: (v) => {
    editingRss.notify_conf_ids = JSON.stringify(v || []);
  },
});

onMounted(loadDetail);

/*
 * 分享率保护（GET /api/ratio-guard 的一份，外壳在轮询）：已触发时左栏顶上一条横条（带「恢复」），
 * 站点配置里有「关闭分享率保护」开关，改了马上调 PUT /api/ratio-guard/{site}/disabled，不跟「保存配置」走。
 * 状态里只有启用的站点与已触发的站点；没有这个站点时开关灰着，写明原因。
 */
onMounted(() => refreshRatioGuardIfStale());

const guardSite = computed(() => ratioGuardSite(siteName.value));
const guardTripped = computed(() => guardSite.value?.state === "tripped");
const guardSwitchBusy = ref(false);
const guardResumeOpen = ref(false);

/** 开关为什么灰着；能用时为空串 */
const guardSwitchNote = computed(() => {
  if (!ratioGuardStatus.value) {
    return ratioGuardError.value
      ? `读不到分享率保护的状态（${ratioGuardError.value}），暂时不能修改`
      : "正在读取分享率保护的状态";
  }
  if (!guardSite.value) return "站点没有启用，分享率保护不检测它；启用站点以后再设置";
  return "";
});

async function onGuardDisabled(v: string | number | boolean) {
  const off = v === true;
  guardSwitchBusy.value = true;
  try {
    await setRatioGuardSiteDisabled(siteName.value, off);
    ElMessage.success(
      off ? "已关闭这个站点的分享率保护：不再检测，也不会触发" : "已打开这个站点的分享率保护",
    );
  } catch (e) {
    ElMessage.error(`没有保存：${guardErrorText(e, "请求失败")}`);
  } finally {
    guardSwitchBusy.value = false;
  }
}

/*
 * 只改路由参数（/sites/A → /sites/B）时 Vue Router 复用这个组件，onMounted 不会再跑。
 * 不重新加载的话页面上还是 A 的表单、loaded 仍为真，点「保存配置」就把 A 的整份配置写到 B。
 * 切站时先上锁、清空表单（A 的订阅行不能挂在 B 的页面上被删改）、关掉弹窗、清掉右栏 A 的数据，
 * 再加载 B；A 还没回来的请求由 run 的请求序号作废。
 */
watch(siteName, (name, prev) => {
  if (!name || name === prev) return;
  loaded.value = false;
  form.value = emptySiteForm();
  rssDialogVisible.value = false;
  editRssDialogVisible.value = false;
  loginState.value = null;
  siteAttendance.value = null;
  siteStats.value = null;
  siteHistory.value = null;
  siteTasks.value = [];
  sitePushed.value = [];
  void loadDetail();
});

async function loadDetail() {
  // 并行加载站点配置、下载器列表、过滤规则列表、下载器目录、通知通道列表
  const data = await run(() =>
    Promise.all([
      sitesApi.get(siteName.value),
      downloadersApi.list(),
      filterRulesApi.list(),
      downloaderDirectoriesApi.listAll(),
      chatopsApi.notifications.list().catch(() => [] as NotificationConfig[]),
    ]),
  );
  if (!data) return; // 失败：form 保持原样但被 writeLocked 锁住，绝不能拿默认值去覆盖
  const [siteData, downloaderList, filterRuleList, directoriesData, confList] = data;
  form.value = siteData;
  loaded.value = true;
  downloaders.value = downloaderList; // 显示所有下载器，不过滤
  allFilterRules.value = filterRuleList;
  filterRules.value = filterRuleList.filter((r) => r.enabled); // 下拉只给启用的
  downloaderDirectories.value = directoriesData;
  availableConfs.value = (confList || []).filter((c) => c.enabled);
  void loadSideCards();
}

// 获取指定下载器的目录列表
function getDirectoriesForDownloader(downloaderId: number | undefined): DownloaderDirectory[] {
  if (!downloaderId) {
    // 如果没有指定下载器，获取默认下载器的目录
    const defaultDownloader = downloaders.value.find((d) => d.is_default && d.enabled);
    if (defaultDownloader?.id) {
      return downloaderDirectories.value[defaultDownloader.id] || [];
    }
    return [];
  }
  return downloaderDirectories.value[downloaderId] || [];
}

// 获取路径的显示名称（优先显示别名）
function getPathDisplayName(path: string, downloaderId: number | undefined): string {
  const dirs = getDirectoriesForDownloader(downloaderId);
  const dir = dirs.find((d) => d.path === path);
  if (dir) {
    return dir.alias || path;
  }
  // 如果是自定义路径，只显示最后一级目录名
  const parts = path.split("/").filter(Boolean);
  return parts.length > 0 ? (parts[parts.length - 1] as string) : path;
}

/*
 * 这一页的三处写操作（保存配置、添加 RSS、编辑 RSS）都是把**整份** form 交给后端，
 * 而后端 UpsertSiteWithRSS 会先删光该站点的全部 RSS 再按提交内容重建。
 * 详情没加载成功时 form 是默认值 —— 这时放行任何一处写操作，都会用空列表把真实订阅整批删掉。
 * 之前只锁了「保存配置」一个按钮，「添加 RSS」照样能点。所以守卫下沉到函数里，三处共用；
 * 按钮也照同一个 writeLocked 禁用，守卫是按钮之外的最后一道。
 * 「没加载成功」包括还在加载：首次加载中、失败后重试中，form 同样是默认值。
 */
function blockedByLoadState(): boolean {
  if (!writeLocked.value) return false;
  ElMessage.warning(
    loading.value
      ? "站点详情还在加载，等加载完成再修改，避免用空表单覆盖现有配置"
      : "站点详情没有加载成功，先重试加载再修改，避免覆盖现有配置",
  );
  return true;
}

/**
 * RSS 写操作成功之后重新读一次详情，拿到数据库里的真实 ID。
 * 读取失败不等于写操作失败：不报「添加失败 / 删除失败」，只提示刷新，返回 false 让调用方把本地列表补成已生效的样子。
 * 读取期间切到了别的站点时丢弃结果（返回 true，没有本地列表需要补）。
 */
async function reloadSiteForm(): Promise<boolean> {
  const name = siteName.value;
  try {
    const data = await sitesApi.get(name);
    if (name !== siteName.value) return true;
    form.value = { ...data, rss: data.rss || [] };
    return true;
  } catch {
    if (name !== siteName.value) return true;
    ElMessage.warning("操作已生效，但重新读取站点详情失败，请刷新页面后再继续修改");
    return false;
  }
}

async function saveSite(data: SiteConfig) {
  // RSS 保存也会写整份站点配置，请求期间可能切站或再次修改表单。
  const name = siteName.value;
  const markOnly = data.hr_mark_only;
  const newSession = isColaPT.value && Boolean(data.cookie?.trim());
  await sitesApi.save(name, data);
  if (newSession) clearKeywordCache();
  else if (markOnly !== undefined) updateCachedHRPolicy(name, markOnly);
}

async function save() {
  if (blockedByLoadState()) return;
  saving.value = true;
  try {
    // 根据认证方式清空互斥字段，避免后端校验失败
    const current = form.value;
    const payload = { ...current };
    if (payload.auth_method === "api_key") {
      payload.cookie = "";
    } else if (payload.auth_method === "cookie") {
      payload.api_key = "";
    }
    // cookie_and_api_key: keep both fields
    await saveSite(payload);
    if (
      isColaPT.value &&
      current === form.value &&
      payload.cookie?.trim() &&
      current.cookie === payload.cookie
    ) {
      current.cookie = "";
      current.has_cookie = true;
    }
    ElMessage.success("保存成功");
  } catch (e: unknown) {
    ElMessage.error((e as Error).message || "保存失败");
  } finally {
    saving.value = false;
  }
}

async function clearColaSession() {
  const name = siteName.value;
  const current = form.value;
  if (!isColaPT.value || !savedCookieHidden.value || saving.value || blockedByLoadState()) return;
  try {
    await ElMessageBox.confirm(
      "这会立即清除已保存的 ColaPT Cookie，切回已保存的 API Key。其他设置和未保存的更改不受影响。确认清除？",
      "切回兼容接口",
      { type: "warning", confirmButtonText: "清除并切换", cancelButtonText: "取消" },
    );
  } catch {
    return;
  }
  if (
    name !== siteName.value ||
    current !== form.value ||
    !savedCookieHidden.value ||
    writeLocked.value ||
    saving.value
  )
    return;
  saving.value = true;
  try {
    await sitesApi.clearCookie(name);
    clearKeywordCache();
    if (current === form.value) current.has_cookie = false;
    ElMessage.success("已清除 ColaPT Cookie，切回兼容接口");
  } catch {
    ElMessage.error("清除 ColaPT Cookie 失败，请刷新后重试");
  } finally {
    saving.value = false;
  }
}

function openAddRssDialog() {
  Object.assign(newRss, {
    name: "",
    url: "",
    category: "",
    tag: "",
    interval_minutes: 10,
    downloader_id: undefined,
    download_path: "",
    filter_rule_ids: [],
    pause_on_free_end: true,
    free_end_delete: false,
    filter_mode: "",
    notify_mode: "",
    notify_conf_ids: "[]",
    max_notifications_per_hour: 100,
  });
  rssDialogVisible.value = true;
}

async function addRss() {
  if (blockedByLoadState()) return;
  if (!newRss.name || !newRss.url) {
    ElMessage.error("名称和链接为必填");
    return;
  }
  if (!newRss.url.startsWith("http://") && !newRss.url.startsWith("https://")) {
    ElMessage.error("链接必须以 http:// 或 https:// 开头");
    return;
  }
  if (newRssProblem.value?.block) {
    ElMessage.error(newRssProblem.value.text);
    return;
  }

  // 检查重复 RSS URL
  const normalizedUrl = newRss.url.trim().toLowerCase();
  const rssList = form.value.rss || [];
  const isDuplicate = rssList.some((r) => r.url.trim().toLowerCase() === normalizedUrl);
  if (isDuplicate) {
    ElMessage.error("该 RSS 链接已存在，请勿重复添加");
    return;
  }

  addingRss.value = true;
  // 只记名称：RSS 链接通常带 passkey，不能进控制台
  console.log("[RSS] 开始添加 RSS:", newRss.name);
  // 保存期间可能切到别的站点（form 会换成新站点的对象），失败回退只动这一站的表单
  const target = form.value;
  try {
    if (!target.rss) {
      target.rss = [];
    }
    target.rss.push({
      ...newRss,
      interval_minutes: Math.max(5, Math.min(1440, newRss.interval_minutes || 10)),
      downloader_id: newRss.downloader_id || undefined,
      download_path: newRss.download_path || "",
      filter_rule_ids: newRss.filter_rule_ids || [],
      pause_on_free_end: newRss.pause_on_free_end || false,
      free_end_delete: (newRss.pause_on_free_end && newRss.free_end_delete) || false,
      filter_mode: newRss.filter_mode || "",
      notify_mode: newRss.notify_mode || "",
      notify_conf_ids: newRss.notify_conf_ids || "[]",
      max_notifications_per_hour: newRss.max_notifications_per_hour ?? 100,
    });
    try {
      await saveSite(target);
    } catch (e: unknown) {
      // 添加失败时，移除刚添加的 RSS
      target.rss.pop();
      ElMessage.error((e as Error).message || "添加失败");
      return;
    }
    ElMessage.success("RSS 添加成功");
    rssDialogVisible.value = false;
    // 重新加载数据以获取数据库中的真实 ID；读取失败时本地列表里已经有这条，和库里一致
    await reloadSiteForm();
  } finally {
    addingRss.value = false;
  }
}

async function deleteRss(index: number) {
  const rss = form.value.rss[index];
  if (!rss) return;

  try {
    await ElMessageBox.confirm(`确定删除 RSS "${rss.name}"？`, "确认删除", {
      confirmButtonText: "删除",
      cancelButtonText: "取消",
      type: "warning",
    });

    console.log("[RSS] 开始删除 RSS:", rss.name, "id:", rss.id);
    if (rss.id) {
      const target = form.value;
      await sitesApi.deleteRss(siteName.value, rss.id);
      console.log("[RSS] 删除 RSS 成功:", rss.name);
      ElMessage.success("已删除");
      // 重新加载数据以确保数据一致性。读取失败时从本地列表移除这条：
      // 否则它还挂在表单里，之后点「保存配置」会把刚删掉的订阅重新建回去
      if (!(await reloadSiteForm())) {
        const i = target.rss.indexOf(rss);
        if (i >= 0) target.rss.splice(i, 1);
      }
    } else {
      // 没有 ID 的 RSS（未保存到数据库），直接从前端列表移除
      console.log("[RSS] RSS 无 ID，仅从前端移除:", rss.name);
      form.value.rss.splice(index, 1);
      ElMessage.success("已删除");
    }
  } catch (e: unknown) {
    if ((e as string) !== "cancel") {
      console.error("[RSS] 删除 RSS 失败:", e);
      ElMessage.error((e as Error).message || "删除失败");
    }
  }
}

function openEditRssDialog(index: number) {
  const rss = form.value.rss[index];
  if (!rss) return;

  editingRssIndex.value = index;
  Object.assign(editingRss, {
    id: rss.id,
    name: rss.name,
    url: rss.url,
    category: rss.category || "",
    tag: rss.tag || "",
    interval_minutes: rss.interval_minutes || 10,
    downloader_id: rss.downloader_id || undefined,
    download_path: rss.download_path || "",
    filter_rule_ids: rss.filter_rule_ids || [],
    pause_on_free_end: rss.pause_on_free_end || false,
    free_end_delete: rss.free_end_delete || false,
    filter_mode: rss.filter_mode || "",
    notify_mode: rss.notify_mode || "",
    notify_conf_ids: rss.notify_conf_ids || "[]",
    max_notifications_per_hour: rss.max_notifications_per_hour ?? 100,
  });
  editRssDialogVisible.value = true;
}

async function updateRss() {
  if (blockedByLoadState()) return;
  if (!editingRss.name || !editingRss.url) {
    ElMessage.error("名称和链接为必填");
    return;
  }
  if (!editingRss.url.startsWith("http://") && !editingRss.url.startsWith("https://")) {
    ElMessage.error("链接必须以 http:// 或 https:// 开头");
    return;
  }
  // 地址没改时不拦（升级前照着示例建的那条，改别的设置照样能存）；改了的才按占位地址拦
  const before = form.value.rss[editingRssIndex.value]?.url?.trim();
  if (editRssProblem.value?.block && before !== editingRss.url.trim()) {
    ElMessage.error(editRssProblem.value.text);
    return;
  }

  const normalizedUrl = editingRss.url.trim().toLowerCase();
  const rssList = form.value.rss || [];
  const isDuplicate = rssList.some(
    (r, idx) => idx !== editingRssIndex.value && r.url.trim().toLowerCase() === normalizedUrl,
  );
  if (isDuplicate) {
    ElMessage.error("该 RSS 链接已存在，请勿重复添加");
    return;
  }

  updatingRss.value = true;
  // 只记名称：RSS 链接通常带 passkey，不能进控制台
  console.log("[RSS] 开始更新 RSS:", editingRss.name);
  const target = form.value;
  const index = editingRssIndex.value;
  const previous = target.rss[index];

  try {
    // 更新本地数据
    target.rss[index] = {
      id: editingRss.id,
      name: editingRss.name,
      url: editingRss.url,
      category: editingRss.category,
      tag: editingRss.tag,
      interval_minutes: Math.max(5, Math.min(1440, editingRss.interval_minutes || 10)),
      downloader_id: editingRss.downloader_id || undefined,
      download_path: editingRss.download_path || "",
      filter_rule_ids: editingRss.filter_rule_ids || [],
      pause_on_free_end: editingRss.pause_on_free_end || false,
      free_end_delete: (editingRss.pause_on_free_end && editingRss.free_end_delete) || false,
      filter_mode: editingRss.filter_mode || "",
      notify_mode: editingRss.notify_mode || "",
      notify_conf_ids: editingRss.notify_conf_ids || "[]",
      max_notifications_per_hour: editingRss.max_notifications_per_hour ?? 100,
    };

    // 保存到服务器
    try {
      await saveSite(target);
    } catch (e: unknown) {
      console.error("[RSS] 更新 RSS 失败:", e);
      ElMessage.error((e as Error).message || "更新失败");
      // 没保存成功：本地也退回原值，免得之后点「保存配置」把这次没保存上的改动带上去
      if (previous) target.rss[index] = previous;
      return;
    }
    ElMessage.success("RSS 更新成功");
    editRssDialogVisible.value = false;
    // 重新加载数据以确保数据一致性；读取失败时本地已是保存成功的值
    await reloadSiteForm();
  } finally {
    // 读取失败也要复位，否则保存键一直转圈
    updatingRss.value = false;
  }
}

function goBack() {
  router.push("/sites");
}

/** Rousi Pro 的 Passkey 一栏填的是个人 API Key（站点 API Key 页的说明），表单里写明 */
const isRousi = computed(() => siteName.value.toLowerCase() === "rousipro");

const authMethodLabel = computed(() => {
  switch (form.value.auth_method) {
    case "api_key":
      return "API Key";
    case "cookie_and_api_key":
      return "Cookie + API Key";
    case "passkey":
      return "Passkey";
    default:
      return "Cookie";
  }
});

/**
 * 画板 head 88 的 sub（11.5/400 t3）。
 * 画板写的是「pterclub.com · Power User · 分享率 5.46 · 上传 14.2 TB · 做种 141」——
 * 那几项统计属于用户数据接口，不在站点配置里；这页能说清的是域名、认证方式与订阅条数。
 */
const headSub = computed(() => {
  const parts: string[] = [];
  const host = form.value.preferred_url || (form.value.urls || [])[0];
  if (host) {
    try {
      parts.push(new URL(host).host);
    } catch {
      parts.push(host);
    }
  }
  parts.push(`认证 ${authMethodLabel.value}`);
  parts.push(`RSS ${(form.value.rss || []).length} 条`);
  return parts.join(" · ");
});

/**
 * 画板 tabs 的六个分区。左栏内容随分区切换，右栏四张卡常驻
 * （画板 13 的激活分区是「RSS 订阅」，右栏那几张照样在）。
 *
 * 六项的内容都有真实来源，没有占位分区：
 *   概览     站点配置表单（基本信息 + 限速与容量）
 *   RSS 订阅 这个站点的订阅列表
 *   任务     /api/tasks?site=<name>
 *   推送记录 /api/tasks?site=<name>&pushed=1
 *
 * 「最近推送」与「任务」两张卡在 **RSS 分区下也显示** —— 画板 13 的激活分区是
 * RSS 订阅，而左栏那一列同时摆着 p-rss / p-push / p-tasks 三张。它们各自还有一个
 * 同名分区，点过去就是只看这一张。
 *   过滤规则 这个站点各条 RSS 关联到的规则（form.rss[].filter_rule_ids × filterRules）
 *   凭据     认证凭据表单（右栏那张只读摘要在这个分区下让位，不做两份同样的表单）
 */
const tab = ref<"overview" | "rss" | "tasks" | "push" | "rules" | "cred">("overview");

const TABS = computed(() => [
  { key: "overview" as const, label: "概览", n: 0 },
  { key: "rss" as const, label: "RSS 订阅", n: (form.value.rss || []).length },
  { key: "tasks" as const, label: "任务", n: siteTasks.value.length },
  { key: "push" as const, label: "推送记录", n: sitePushed.value.length },
  { key: "rules" as const, label: "过滤规则", n: siteRuleRows.value.length },
  { key: "cred" as const, label: "凭据", n: 0 },
]);

/**
 * 这个站点实际用到的过滤规则：从各条 RSS 的 filter_rule_ids 汇总，
 * 顺带记下是哪条订阅在用 —— 光列规则名看不出「这一站为什么会命中它」。
 */
const siteRuleRows = computed(() => {
  const used = new Map<number, string[]>();
  for (const rss of form.value.rss || []) {
    for (const id of rss.filter_rule_ids || []) {
      const list = used.get(id) ?? [];
      list.push(rss.name || `RSS #${rss.id ?? "?"}`);
      used.set(id, list);
    }
  }
  return [...used.entries()]
    .map(([id, sources]) => ({
      id,
      rule: allFilterRules.value.find((r) => r.id === id),
      sources,
    }))
    .sort((a, b) => (a.rule?.priority ?? 9999) - (b.rule?.priority ?? 9999));
});

/**
 * 画板 13 右栏是四张常驻卡（p-cred 凭据 / p-keep 保号规则 / p-stat 统计 / p-danger
 * 危险操作），左栏在 RSS 分区下是三张（p-rss 订阅 / p-push 最近推送 / p-tasks 任务）。
 * 这里补齐除凭据之外的五张，数据全部来自已有接口：
 *   保号规则  /api/sites/<name>/login-state（列表接口里筛这一站）
 *   统计      /api/v2/userinfo/sites/<name>
 *   任务/推送 /api/tasks?site=<name>[&pushed=1]
 *   危险操作  /api/sites?name=<name>（删除）
 */
/** probe_mode 的取值来自 SiteLoginState，三档：auto / manual / disabled */
const PROBE_LABEL: Record<string, string> = {
  auto: "自动探测",
  manual: "只手动探测",
  disabled: "不探测",
};

/** 判定活跃的依据，与站点列表的说明一致 */
const ACTIVE_SOURCE_LABEL: Record<string, string> = {
  last_access: "站点最近访问",
  api_last_login: "站点最近登录",
  cookie_last_login: "站点最近登录",
  last_login: "站点最近登录",
  last_visit: "浏览器访问",
  none: "-",
  unknown: "-",
};

const loginState = ref<SiteLoginState | null>(null);
const siteAttendance = ref<SiteAttendance | null>(null);
const attendanceShown = computed(() => attendanceView(siteAttendance.value ?? undefined));
/** 卡片里只放「状态（时间）」，整句提示放进 title，长句不会把行标签挤成两行 */
const attendanceToday = computed(() => {
  const a = siteAttendance.value;
  const v = attendanceShown.value;
  if (!a) return v.label;
  const when =
    a.status === "pending"
      ? (a.next_attempt_at ?? a.scheduled_at)
      : a.status === ""
        ? undefined
        : a.last_attempt_at;
  return when ? `${v.label}（${formatShortDateTime(when * 1000)}）` : v.label;
});
const signing = ref(false);
const siteStats = ref<UserInfoResponse | null>(null);
/** 最近 30 天每天的数据与增量（每日快照）；拿不到时为 null，卡片里就不画走势 */
const siteHistory = ref<UserInfoHistoryResponse | null>(null);
/** 30 天每天一格的上传增量：缺快照的日子补 0，柱子之间的间隔就是真实的天数 */
const uploadTrend = computed(() => {
  const h = siteHistory.value;
  return h ? dailyUploadSeries(h.points, h.from, h.to) : [];
});
/** 至少有一天算得出增量才画（只有一份快照时没有可比的基线） */
const hasUploadTrend = computed(() =>
  (siteHistory.value?.points ?? []).some((p) => p.spanDays > 0),
);
const uploadTrendTotal = computed(() => uploadTrend.value.reduce((n, v) => n + v, 0));
const siteTasks = ref<TaskItem[]>([]);
const sitePushed = ref<TaskItem[]>([]);
const deleting = ref(false);

async function loadSideCards() {
  const name = siteName.value;
  const [states, attendanceList, stats, history, tasks, pushed] = await Promise.all([
    sitesApi.listLoginStates().catch(() => [] as SiteLoginState[]),
    attendanceApi.list().catch(() => [] as SiteAttendance[]),
    userInfoApi.getSite(name).catch(() => null),
    userInfoApi.getHistory(name, 30).catch(() => null),
    tasksApi
      .list(new URLSearchParams({ site: name, page: "1", page_size: "20" }))
      .catch(() => null),
    tasksApi
      .list(new URLSearchParams({ site: name, pushed: "1", page: "1", page_size: "20" }))
      .catch(() => null),
  ]);
  // 请求期间已切到别的站点：这是上一站的数据，不能落到当前页面上
  if (name !== siteName.value) return;
  loginState.value = (states ?? []).find((st) => st.site_name === name) ?? null;
  siteAttendance.value = (attendanceList ?? []).find((a) => a.site_name === name) ?? null;
  siteStats.value = stats;
  siteHistory.value = history;
  siteTasks.value = tasks?.items ?? [];
  sitePushed.value = pushed?.items ?? [];
}

/** 立即签到一次；结果写回卡片，不必重新加载整页 */
async function signNow() {
  if (signing.value) return;
  signing.value = true;
  try {
    const res = await attendanceApi.signNow(siteName.value);
    siteAttendance.value = res;
    const v = attendanceView(res);
    if (res.status === "signed" || res.status === "already") ElMessage.success(v.detail);
    else ElMessage.warning(`签到未成功：${res.last_error || v.detail}`);
  } catch (e: unknown) {
    ElMessage.error((e as Error).message || "签到失败");
  } finally {
    signing.value = false;
  }
}

/**
 * 内置站点不可删 —— 判定用接口回的 is_builtin（服务端由站点定义注册表给出）。
 * 服务端 `ConfigStore.DeleteSite` 也会自己拦一道；这里拦是为了不让按钮可点，
 * 让用户点下去再吃一个报错比一开始就禁用要糟。
 * 站点列表页原本就有这道拦截，详情页这个新入口当初漏了。
 */
const isBuiltinSite = computed(() => form.value.is_builtin === true);

/** 危险操作：删掉这个站点的配置。删完回列表页，别停在一个已经不存在的详情上 */
async function deleteSite() {
  if (isBuiltinSite.value) {
    ElMessage.warning("预置站点不可删除");
    return;
  }
  try {
    await ElMessageBox.confirm(
      `删除站点「${siteName.value}」的配置？它的 RSS 订阅、Cookie 与限速设置会一起删掉，` +
        `已经下载的种子不受影响。`,
      "确认删除",
      { type: "warning", confirmButtonText: "删除", cancelButtonText: "取消" },
    );
  } catch {
    return;
  }
  deleting.value = true;
  try {
    await sitesApi.delete(siteName.value);
    ElMessage.success("已删除");
    router.push("/sites");
  } catch (e: unknown) {
    ElMessage.error((e as Error).message || "删除失败");
  } finally {
    deleting.value = false;
  }
}

function formatWhen(unixSeconds?: number): string {
  if (typeof unixSeconds !== "number" || !Number.isFinite(unixSeconds) || unixSeconds <= 0) {
    return "-";
  }
  const d = new Date(unixSeconds * 1000);
  /* 拿到非法值时印「-」而不是 Invalid Date —— 后者看着像功能坏了 */
  return Number.isNaN(d.getTime()) ? "-" : d.toLocaleString("zh-CN", { hour12: false });
}

function formatTB(bytes?: number): string {
  if (!bytes) return "-";
  const tb = bytes / 1024 ** 4;
  if (tb >= 1) return `${tb.toFixed(2)} TB`;
  return `${(bytes / 1024 ** 3).toFixed(1)} GB`;
}

function downloaderNameOf(id: number | undefined): string {
  if (!id) return "默认";
  return downloaders.value.find((d) => d.id === id)?.name || "未知";
}

function ruleNameOf(id: number): string {
  return filterRules.value.find((r) => r.id === id)?.name || `规则 ${id}`;
}
</script>

<template>
  <!--
    画板 13：head 88（面包屑 + 标题 + 状态 pill + 架构 tag + 摘要，外壳给）
    → tabs 40（分区带）→ 700 + 16 + 364 的两列卡片。
    画板的 6 个分区里，任务 / 推送记录 / 过滤规则 在本项目是独立路由（/tasks、
    /filter-rules），这一页只给有本地内容的两个分区，见设计文档 §5 的偏离记录。
  -->
  <div class="site-detail-page">
    <PtHeadSub>{{ headSub }}</PtHeadSub>
    <Teleport to="#pt-head-acts" :disabled="isMobile">
      <PtStatusPill :tone="form.enabled ? 'ok' : 'neutral'" dot size="sm">
        {{ form.enabled ? "已启用" : "未启用" }}
      </PtStatusPill>
      <el-button @click="goBack">
        <PtIcon name="arrow-left" :size="15" /><span>站点列表</span>
      </el-button>
      <!-- 没加载成功（含还在加载）就不给保存：那会把默认值写回去，覆盖掉真实配置 -->
      <el-button type="primary" :loading="saving" :disabled="writeLocked" @click="save">
        <PtIcon name="save" :size="15" /><span>保存配置</span>
      </el-button>
    </Teleport>

    <!-- 画板 tabs 344,88 1080×40：激活项 13/600 + 2px 指示条 -->
    <nav class="pt-band--tabs" aria-label="站点详情分区">
      <button
        v-for="t in TABS"
        :key="t.key"
        type="button"
        class="pt-band__tab"
        :class="{ 'is-on': tab === t.key }"
        :aria-current="tab === t.key ? 'page' : undefined"
        @click="tab = t.key">
        <span>{{ t.label }}</span>
        <span v-if="t.n" class="pt-band__tab-n">{{ t.n }}</span>
      </button>
    </nav>

    <!--
      画板 13 的卡片层是 700 + 16 + 364 两栏，两栏各自纵向堆卡。
      必须分成两个容器：直接把 7 张卡丢进两栏栅格，右栏每张卡会去跟左栏那张高卡对行，
      中间留出大片空白（实测右栏第 2 张卡被推到 680 以下）。
    -->
    <div class="pt-cards pt-cards--main">
      <div class="sd-col">
        <!-- 画板 bn 344,144 700×58：登录状态失效一类的当前告警，压在左栏顶上 -->
        <div v-if="form.unavailable" class="pt-note pt-note--warn site-bn" data-card="bn">
          <PtIcon name="triangle-alert" :size="14" class="pt-note__icon" />
          <span>{{ form.unavailable_reason || "该站点暂时不可用" }}</span>
        </div>
        <!-- 分享率保护已触发：同一种横条，写明原因、暂停了几个种子、停了哪些入口，带「恢复」 -->
        <div
          v-if="guardTripped && guardSite"
          class="pt-note pt-note--dang site-bn site-guard-bn"
          data-card="bn"
          data-testid="site-guard-bn">
          <PtIcon name="shield" :size="14" class="pt-note__icon" />
          <div class="site-guard-bn__body">
            <p class="site-guard-bn__text">
              <strong class="pt-note__title">分享率保护已停止新增下载</strong>
              <span class="site-guard-bn__sep">·</span>
              {{ tripReasonText(guardSite)
              }}<template v-if="pausedText(guardSite)">；{{ pausedText(guardSite) }}</template>
            </p>
            <p class="site-guard-bn__sub">停止的有：{{ stoppedText(guardSite.entrances) }}</p>
          </div>
          <div class="site-guard-bn__acts">
            <el-button
              size="small"
              type="danger"
              data-testid="site-guard-resume"
              @click="guardResumeOpen = true"
              >恢复</el-button
            >
            <el-button
              size="small"
              link
              type="primary"
              @click="router.push(RATIO_GUARD_SETTINGS_PATH)"
              >各站点状态</el-button
            >
          </div>
        </div>

        <PtPanel
          v-show="tab === 'overview'"
          v-loading="loading"
          title="站点配置"
          icon="sliders-horizontal"
          padding="none">
          <PtDataState v-if="loadFailed" :state="state" :sub="errorText">
            <template v-if="state === 'error'" #action>
              <el-button size="small" @click="loadDetail">
                <PtIcon name="refresh-cw" :size="14" /><span>重试</span>
              </el-button>
            </template>
          </PtDataState>

          <el-form v-else :model="form" label-position="top" class="pt-form settings-form">
            <div class="pt-strip">
              <PtIcon name="globe" :size="13" />
              <span>基本信息</span>
              <span class="pt-strip__end">{{ authMethodLabel }}</span>
            </div>
            <div class="settings-body">
              <el-form-item label="启用站点">
                <el-tooltip
                  :content="form.unavailable ? form.unavailable_reason : ''"
                  :disabled="!form.unavailable"
                  placement="top">
                  <span class="sw">
                    <el-switch v-model="form.enabled" :disabled="form.unavailable" />
                  </span>
                </el-tooltip>
                <div class="field-tip">
                  停用后，这个站点的 RSS 订阅与登录探测都不会运行，刷流任务也不再加新种
                </div>
              </el-form-item>

              <el-form-item v-if="form.urls && form.urls.length > 0" label="站点地址">
                <div class="urls">
                  <a v-for="url in form.urls" :key="url" :href="url" target="_blank" rel="noopener">
                    <PtIcon name="external-link" :size="12" />
                    <span>{{ url }}</span>
                  </a>
                </div>
                <div class="field-tip">
                  地址由内置站点定义提供{{
                    hasUrlChoice ? "，pt-tools 用哪一个在下面的「首选地址」里选" : ""
                  }}
                </div>
              </el-form-item>

              <el-form-item v-if="hasUrlChoice" label="首选地址">
                <el-select
                  v-model="preferredChoice"
                  style="width: 100%"
                  aria-label="首选地址"
                  data-testid="site-preferred-url">
                  <el-option
                    v-for="(url, i) in form.urls"
                    :key="url"
                    :value="url"
                    :label="i === 0 ? `${url}（默认）` : url" />
                </el-select>
                <div class="field-tip">
                  pt-tools
                  取用户信息、搜索、下载、签到都访问这个地址，生成的种子链接也用它；只能选站点内置的地址。这个地址打不开时不会自动换用别的地址，请回到这里换一个。建议在这个地址登录后再同步
                  Cookie
                </div>
              </el-form-item>
            </div>

            <div class="pt-strip">
              <PtIcon name="gauge" :size="13" />
              <span>限速与容量</span>
              <span class="pt-strip__end">0 = 不限制</span>
            </div>
            <div class="settings-body">
              <div class="field-row">
                <el-form-item label="上传限速（KB/s）">
                  <el-input-number
                    v-model="form.upload_limit_kbs"
                    :min="0"
                    :max="1048576"
                    :step="128"
                    controls-position="right"
                    style="width: 100%" />
                  <div class="field-tip">推送到下载器的每个种子都会套上这个上传上限</div>
                </el-form-item>
                <el-form-item label="下载限速（KB/s）">
                  <el-input-number
                    v-model="form.download_limit_kbs"
                    :min="0"
                    :max="1048576"
                    :step="128"
                    controls-position="right"
                    style="width: 100%" />
                  <div class="field-tip">同上，0 表示沿用下载器的全局设置</div>
                </el-form-item>
              </div>
              <el-form-item label="刷流容量上限（GB）">
                <el-input-number
                  v-model="form.seeding_capacity_gb"
                  :min="0"
                  :step="10"
                  controls-position="right"
                  style="width: 100%" />
                <div class="field-tip">
                  该站点做种总量到顶后就不再推新种，避免把盘塞满；辅种的种子和原种子共用文件，原种子还在时不重复计入
                </div>
              </el-form-item>
            </div>
            <div class="pt-strip">
              <PtIcon name="shield" :size="13" />
              <span>H&amp;R</span>
              <span class="pt-strip__end">0 = 不知道</span>
            </div>
            <div class="settings-body">
              <el-form-item label="H&R 判定">
                <el-switch
                  v-model="form.hr_mark_only"
                  active-text="只看单种标记"
                  aria-label="只看单种标记"
                  data-testid="site-hr-mark-only" />
                <div class="field-tip">
                  <template v-if="form.hr_site != null">
                    {{ form.hr_site ? "站点定义启用了整站 H&R。" : "站点定义未启用整站 H&R。" }}
                  </template>
                  默认整站规则或单种标记任一命中就按 H&amp;R
                  处理。更改只对新记录生效，已有记录的保护不变。
                </div>
                <div v-if="form.hr_mark_only" class="field-tip field-tip--warn" role="alert">
                  请先核对站规。开启后忽略整站要求，漏标可能导致提前删种。做种时长仍按站点规则或下方设置计算。
                </div>
              </el-form-item>
              <el-form-item label="H&R 做种要求（小时）">
                <el-input-number
                  v-model="form.hr_seed_time_h"
                  :min="0"
                  :max="8760"
                  :step="24"
                  :disabled="form.hr_rule_builtin"
                  controls-position="right"
                  style="width: 100%"
                  data-testid="site-hr-seed-time" />
                <div v-if="form.hr_rule_builtin" class="field-tip">
                  站点规则里已经写了 H&amp;R 做种要求，按站点规则算，这里不用填
                </div>
                <div v-else class="field-tip">
                  站点有 H&amp;R、但 pt-tools
                  不知道要做种多久时，填站点要求的做种时长：刷流按它决定收不收 H&amp;R
                  种子、什么时候能删，自动删种在做满之前不删。保持 0 时，刷流不收 H&amp;R
                  种子，自动删种也不删它们。
                </div>
              </el-form-item>
              <el-form-item label="H&R 上传量达标（倍）">
                <el-input-number
                  v-model="form.hr_upload_ratio"
                  :min="0"
                  :max="10"
                  :step="0.1"
                  controls-position="right"
                  style="width: 100%"
                  data-testid="site-hr-upload-ratio" />
                <div class="field-tip">
                  上传量达到种子体积的几倍也算 H&amp;R 达标（如 0.9），0
                  是不用；只在站点规则写明可以这样达标时填。只算下完的种子
                </div>
              </el-form-item>
            </div>
            <div class="pt-strip">
              <PtIcon name="shield" :size="13" />
              <span>分享率保护</span>
              <span class="pt-strip__end">改了马上生效</span>
            </div>
            <div class="settings-body">
              <el-form-item label="关闭分享率保护">
                <el-switch
                  :model-value="guardSite?.disabled ?? false"
                  :loading="guardSwitchBusy"
                  :disabled="!!guardSwitchNote"
                  aria-label="关闭这个站点的分享率保护"
                  data-testid="site-guard-disabled"
                  @change="onGuardDisabled" />
                <div v-if="guardSwitchNote" class="field-tip" data-testid="site-guard-note">
                  {{ guardSwitchNote }}
                </div>
                <div class="field-tip">
                  打开后不再检测这个站点，也不会因为它触发；已经触发的仍要手动恢复。别的客户端在这个站点的下载会被算成解释不了的计费下载，经常这样时可以关掉，或者到<router-link
                    :to="RATIO_GUARD_SETTINGS_PATH"
                    >全局设置</router-link
                  >里调高阈值
                </div>
                <div
                  v-if="ratioGuardStatus && !ratioGuardStatus.settings.enabled"
                  class="field-tip"
                  data-testid="site-guard-global-off">
                  全局设置里的分享率保护现在是关着的，所有站点都不检测
                </div>
              </el-form-item>
            </div>
          </el-form>
        </PtPanel>

        <PtPanel
          v-show="tab === 'rss'"
          class="rss-card"
          title="RSS 订阅"
          icon="rss"
          :count="`${(form.rss || []).length} 条`">
          <template #actions>
            <el-button
              type="primary"
              size="small"
              :disabled="writeLocked"
              @click="openAddRssDialog">
              <PtIcon name="plus" :size="14" /><span>添加 RSS</span>
            </el-button>
          </template>

          <div class="pt-note pt-note--warn">
            <PtIcon name="triangle-alert" :size="14" class="pt-note__icon" />
            <span>
              没挂过滤规则时，RSS 订阅<strong>只会自动下载免费种子</strong>。
              单纯刷流不用配规则；要追剧或抓非免费资源，才需要建规则并关掉「仅免费」。
            </span>
          </div>

          <div v-if="showingExamples" class="pt-note">
            <PtIcon name="info" :size="14" class="pt-note__icon" />
            <span>下面是示例配置，只作参考、不会被执行。点「添加 RSS」建自己的订阅。</span>
          </div>

          <div v-if="displayRssList.length > 0" class="rss-grid">
            <article
              v-for="(row, $index) in displayRssList"
              :key="row.id || `${row.url}-${$index}`"
              class="rss"
              :class="{ 'is-example': row.is_example }">
              <header class="rss__head">
                <span class="rss__name">{{ row.name }}</span>
                <PtTag v-if="row.is_example">示例</PtTag>
                <PtStatusPill
                  v-else-if="isPlaceholderRssUrl(row.url)"
                  tone="warn"
                  size="sm"
                  :data-testid="`rss-placeholder-${row.id}`"
                  title="地址还是示例里的占位地址，RSS 任务不会去拉它：点编辑换成站点 RSS 页上给你的链接"
                  >占位地址，不会去拉</PtStatusPill
                >
                <span class="rss__int">
                  <PtIcon name="timer" :size="12" />
                  {{ row.interval_minutes }} 分钟
                </span>
              </header>

              <el-tooltip :content="row.url" placement="top">
                <p class="rss__url">{{ row.url }}</p>
              </el-tooltip>

              <div v-if="row.category || row.tag || row.pause_on_free_end" class="rss__tags">
                <PtTag v-if="row.category">{{ row.category }}</PtTag>
                <PtTag v-if="row.tag">{{ row.tag }}</PtTag>
                <PtStatusPill
                  v-if="row.pause_on_free_end"
                  :tone="row.free_end_delete ? 'dang' : 'warn'"
                  size="sm">
                  {{ row.free_end_delete ? "免费结束删除" : "免费结束暂停" }}
                </PtStatusPill>
              </div>

              <dl class="rss__facts">
                <div class="fact">
                  <dt>下载器</dt>
                  <dd>{{ row.is_example ? "默认" : downloaderNameOf(row.downloader_id) }}</dd>
                </div>
                <div class="fact">
                  <dt>下载路径</dt>
                  <dd>
                    <el-tooltip
                      v-if="!row.is_example && row.download_path"
                      :content="row.download_path"
                      placement="top">
                      <span>{{ getPathDisplayName(row.download_path, row.downloader_id) }}</span>
                    </el-tooltip>
                    <span v-else>默认</span>
                  </dd>
                </div>
                <div class="fact fact--wide">
                  <dt>过滤规则</dt>
                  <dd>
                    <template
                      v-if="
                        !row.is_example && row.filter_rule_ids && row.filter_rule_ids.length > 0
                      ">
                      <span class="rules">
                        <PtTag v-for="ruleId in row.filter_rule_ids.slice(0, 3)" :key="ruleId">
                          {{ ruleNameOf(ruleId) }}
                        </PtTag>
                        <PtTag v-if="row.filter_rule_ids.length > 3">
                          +{{ row.filter_rule_ids.length - 3 }}
                        </PtTag>
                      </span>
                    </template>
                    <span v-else-if="row.is_example">无</span>
                    <span v-else class="only-free">仅免费</span>
                  </dd>
                </div>
              </dl>

              <footer class="rss__acts">
                <span v-if="row.is_example" class="rss__hint">示例配置不可编辑</span>
                <template v-else>
                  <el-button
                    link
                    type="primary"
                    size="small"
                    :disabled="writeLocked"
                    @click="openEditRssDialog($index)">
                    <PtIcon name="pencil" :size="14" /><span>编辑</span>
                  </el-button>
                  <el-button link type="danger" size="small" @click="deleteRss($index)">
                    <PtIcon name="trash-2" :size="14" /><span>删除</span>
                  </el-button>
                </template>
              </footer>
            </article>
          </div>

          <PtDataState
            v-else
            state="empty"
            title="没有 RSS 订阅"
            sub="要按订阅条件自动下载时在这里加一条 RSS 链接；只是刷流不需要 RSS，在「下载 → 刷流任务」新建任务" />
        </PtPanel>

        <!-- 画板 p-push 700「最近推送」：这个站点已推送的任务 -->
        <PtPanel
          v-show="tab === 'rss' || tab === 'push'"
          class="rss-card"
          title="最近推送"
          icon="send"
          :count="`${sitePushed.length} 条`">
          <ul v-if="sitePushed.length > 0" class="sd-list">
            <li v-for="t in sitePushed.slice(0, 6)" :key="t.id" class="sd-list__row">
              <span class="sd-list__t">{{ t.title }}</span>
              <!-- 这张卡叫「最近推送」，时间就该是推送时间；之前显示的是任务的创建时间 -->
              <span class="sd-list__m">
                {{ (t.pushTime || t.createdAt)?.slice(0, 16).replace("T", " ") }}
              </span>
            </li>
          </ul>
          <p v-else class="sd-empty">这个站点还没有推送成功的任务。</p>
          <p class="sd-foot">口径是 <code>/api/tasks?site=…&amp;pushed=1</code> 的前 20 条。</p>
        </PtPanel>

        <!-- 画板 p-tasks 700「任务」：这个站点的全部 RSS 任务 -->
        <PtPanel
          v-show="tab === 'rss' || tab === 'tasks'"
          class="rss-card"
          title="任务"
          icon="list-checks"
          :count="`${siteTasks.length} 个`">
          <ul v-if="siteTasks.length > 0" class="sd-list">
            <li v-for="t in siteTasks.slice(0, 6)" :key="t.id" class="sd-list__row">
              <PtStatusPill :tone="t.isPushed ? 'ok' : t.isExpired ? 'neutral' : 'warn'" size="sm">
                {{ t.isPushed ? "已推送" : t.isExpired ? "已过期" : "待处理" }}
              </PtStatusPill>
              <span class="sd-list__t">{{ t.title }}</span>
            </li>
          </ul>
          <p v-else class="sd-empty">这个站点还没有任务记录。</p>
          <p class="sd-foot">
            完整列表、批量删除在
            <el-button link type="primary" @click="router.push('/tasks')">任务列表</el-button>
            里。
          </p>
        </PtPanel>

        <!-- 画板分区「过滤规则」：这个站点的订阅实际关联到哪些规则 -->
        <PtPanel
          v-show="tab === 'rules'"
          class="rss-card"
          title="过滤规则"
          icon="list-filter"
          :count="`${siteRuleRows.length} 条`">
          <ul v-if="siteRuleRows.length > 0" class="sd-list">
            <li v-for="row in siteRuleRows" :key="row.id" class="sd-list__row">
              <PtStatusPill :tone="row.rule?.enabled ? 'ok' : 'neutral'" size="sm">
                {{ row.rule?.enabled ? "启用" : "停用" }}
              </PtStatusPill>
              <span class="sd-list__t">
                {{ row.rule?.name ?? `规则 #${row.id}（已删除）` }}
              </span>
              <span class="sd-list__m">{{ row.sources.join("、") }}</span>
            </li>
          </ul>
          <p v-else class="sd-empty">
            这个站点的订阅没有关联过滤规则 —— 它们按「免费种子自动下载」走。
          </p>
          <p class="sd-foot">
            关联在每条 RSS 的编辑弹窗里改；规则本身在
            <el-button link type="primary" @click="router.push('/filter-rules')">
              过滤规则
            </el-button>
            页维护。一旦某条 RSS 关联了规则，它就只下命中的种子。
          </p>
        </PtPanel>

        <!-- 画板分区「凭据」：可编辑的那一份认证凭据表单，700 宽 -->
        <PtPanel v-show="tab === 'cred'" class="rss-card" title="认证凭据" icon="key-round">
          <el-form :model="form" label-position="top" class="pt-form">
            <div class="cred-kv">
              <span class="cred-kv__k">认证方式</span>
              <span class="cred-kv__v">{{ authMethodLabel }}</span>
            </div>
            <el-form-item v-if="form.auth_method === 'cookie'" label="Cookie">
              <div v-if="savedCookieHidden" class="pt-note pt-note--ok cred-note">
                <PtIcon name="shield" :size="14" class="pt-note__icon" />
                <span>Cookie 已保存，出于安全原因不会回显；留空保存不会覆盖已存的值</span>
              </div>
              <el-input
                v-model="form.cookie"
                type="textarea"
                :rows="3"
                placeholder="从浏览器开发者工具中获取；已保存 Cookie 时可留空" />
            </el-form-item>

            <template v-if="form.auth_method === 'api_key'">
              <el-form-item label="API Key">
                <el-input
                  v-model="form.api_key"
                  type="password"
                  show-password
                  :placeholder="apiKeyPlaceholder"
                  data-testid="sd-api-key" />
                <!-- 猪猪 2026-11 换了站点自己写的程序：pt-tools 用实验室接口的存取令牌，原来的 Cookie 用不了 -->
                <div
                  v-if="siteName.toLowerCase() === 'piggo'"
                  class="field-tip"
                  data-testid="sd-api-key-tip">
                  填猪猪「<a
                    href="https://piggo.me/usercp?tab=security"
                    target="_blank"
                    rel="noopener"
                    >个人中心 → 安全设定</a
                  >」建立的存取令牌（32 位）。猪猪换了新程序，原来的 Cookie
                  用不了；令牌不会过期，等同账号密码。
                </div>
                <div v-if="siteName.toLowerCase() === 'hddolby'" class="field-tip">
                  前往站点「<a
                    href="https://www.uhddolby.com/getrss.php"
                    target="_blank"
                    rel="noopener">
                    控制面板 - RSS 订阅 </a
                  >」页面生成 RSS 链接，复制其中的 RSSKEY。RSS 链接默认 90 天有效（最长 180
                  天），过期后要重新生成并填到这里
                </div>
              </el-form-item>
              <el-form-item label="API URL">
                <el-input :model-value="apiUrlShown" disabled data-testid="sd-api-url" />
                <div class="field-tip">由站点定义提供，不可修改</div>
              </el-form-item>
            </template>

            <template v-if="form.auth_method === 'cookie_and_api_key'">
              <el-form-item label="Cookie（可选）">
                <div v-if="savedCookieHidden" class="pt-note pt-note--ok cred-note">
                  <PtIcon name="shield" :size="14" class="pt-note__icon" />
                  <span>Cookie 已保存，出于安全原因不会回显；留空保存不会覆盖已存的值</span>
                </div>
                <el-input
                  v-model="form.cookie"
                  type="textarea"
                  :rows="3"
                  :placeholder="
                    isColaPT
                      ? '可选，填入登录后的 reelcore_session Cookie 启用只读模式'
                      : '时魔、签到，以及辅种、转种这类只知道种子编号的下载用它，搜索与用户数据走 API Key；已保存 Cookie 时可留空'
                  " />
                <div v-if="isColaPT" class="field-tip" data-testid="sd-colapt-tip">
                  仅填 API Key 时使用兼容接口，需要站点授权。保存含 reelcore_session 的 Cookie
                  后切到原生只读模式，可搜索和查看统计，不能下载。两种模式都要填 API Key。
                </div>
                <el-button
                  v-if="isColaPT && savedCookieHidden"
                  :disabled="writeLocked || saving"
                  data-testid="sd-colapt-clear"
                  @click="clearColaSession"
                  >清除 Cookie 并切回兼容接口</el-button
                >
              </el-form-item>
              <el-form-item label="API Key / RSS Key">
                <el-input
                  v-model="form.api_key"
                  type="password"
                  show-password
                  :placeholder="apiKeyPlaceholder"
                  data-testid="sd-api-key" />
                <div v-if="siteName.toLowerCase() === 'hddolby'" class="field-tip">
                  前往站点「<a
                    href="https://www.uhddolby.com/getrss.php"
                    target="_blank"
                    rel="noopener">
                    控制面板 - RSS 订阅 </a
                  >」页面生成 RSS 链接，复制其中的 RSSKEY。RSS 链接默认 90 天有效（最长 180
                  天），过期后要重新生成并填到这里
                </div>
              </el-form-item>
              <el-form-item label="API URL">
                <el-input :model-value="form.api_url" disabled />
                <div class="field-tip">由站点定义提供，不可修改</div>
              </el-form-item>
            </template>

            <el-form-item
              v-if="form.auth_method === 'passkey'"
              :label="isRousi ? 'Passkey（个人 API Key）' : 'Passkey'">
              <el-input
                v-model="form.passkey"
                type="password"
                show-password
                :placeholder="
                  isRousi
                    ? '粘贴 Rousi「账户 → API Key」页创建的 Key'
                    : '从站点个人设置中获取 Passkey'
                "
                data-testid="sd-passkey" />
              <!-- Rousi 的 API Key 页写明：外部工具填这把个人 API Key，不要填 Tracker Passkey；每个工具只能用授予的权限 -->
              <div v-if="isRousi" class="field-tip" data-testid="sd-passkey-tip">
                填 Rousi「<a href="https://rousi.pro/account/api-key" target="_blank" rel="noopener"
                  >账户 → API Key</a
                >」页创建的个人 API Key，不是 Tracker
                Passkey。权限勾选读取账户资料、读取与搜索种子、下载种子； 要自动签到再勾选执行签到。
              </div>
              <div v-else class="field-tip">Passkey 用于 RSS 订阅认证，从站点个人设置页面获取</div>
            </el-form-item>
          </el-form>
          <!--
            之前这里笼统地写「留空保存不会覆盖已存的值」—— 只对 Cookie 成立（core/config_store.go 里未携带 cookie 就保留已存的）。
            API Key 与 Passkey 会回显当前值，清空再保存会被后端以「不能为空」拒掉，并不是「保持不变」。
          -->
          <p class="sd-foot">
            改完要点页头的「保存配置」才会落库。Cookie
            不回显：留空保存会原样保留已存的那份（也照样算通过非空校验）。 API Key 与 Passkey
            会回显当前值，清空后保存会被拒绝 —— 这两项不能为空。要换就直接填新值；
            不想让这个站点参与任务，关掉「启用站点」。
          </p>
        </PtPanel>
      </div>

      <div class="sd-col">
        <!--
        画板 p-cred 1060,144 364×210「站点凭据」—— 凭据是这一页风险最高的一块，
        画板把它单独放在右栏而不是混在配置表里。它在两个分区下都在（画板 13 的
        激活分区是 RSS 订阅，右栏照样是这张卡）。
      -->
        <!--
          右栏这张是**只读摘要**：认证方式与各凭据存了没。
          可编辑的那份在「凭据」分区的左栏 —— 同一份表单不做两个副本，
          否则两处各填一半、保存哪一份都说不清。
        -->
        <PtPanel v-show="tab !== 'cred'" class="cred-card" title="站点凭据" icon="key-round">
          <ul class="sd-kv">
            <li class="sd-kv__row">
              <span class="sd-kv__k">认证方式</span>
              <span class="sd-kv__v">{{ authMethodLabel }}</span>
            </li>
            <li class="sd-kv__row">
              <span class="sd-kv__k">Cookie</span>
              <span class="sd-kv__v">{{ form.has_cookie ? "已保存" : "未设置" }}</span>
            </li>
            <li v-if="apiUrlShown" class="sd-kv__row" data-testid="sd-api-url-summary">
              <span class="sd-kv__k">API 地址</span>
              <span class="sd-kv__v sd-kv__v--wrap">{{ apiUrlShown }}</span>
            </li>
          </ul>
          <p class="sd-foot">
            凭据在本机数据库里以 AES-GCM 加密存放，页面不回显已存的值。要改就去
            <el-button link type="primary" @click="tab = 'cred'">凭据分区</el-button>。
          </p>
        </PtPanel>

        <!-- 画板 p-keep 364「保号规则」：探测模式与提醒阈值，来自 login-state -->
        <PtPanel class="cred-card" title="保号规则" icon="bell-ring">
          <ul v-if="loginState" class="sd-kv">
            <li class="sd-kv__row">
              <span class="sd-kv__k">探测模式</span>
              <span class="sd-kv__v">{{
                PROBE_LABEL[loginState.probe_mode] ?? loginState.probe_mode
              }}</span>
            </li>
            <li class="sd-kv__row">
              <span class="sd-kv__k">封号阈值</span>
              <span class="sd-kv__v">
                {{
                  loginState.ban_threshold_days ? `${loginState.ban_threshold_days} 天不活跃` : "-"
                }}
              </span>
            </li>
            <li class="sd-kv__row">
              <span class="sd-kv__k">提前提醒</span>
              <span class="sd-kv__v">
                {{ loginState.remind_before_days ? `${loginState.remind_before_days} 天` : "-" }}
              </span>
            </li>
            <li class="sd-kv__row">
              <span class="sd-kv__k">剩余天数</span>
              <span class="sd-kv__v" :class="{ 'is-warn': (loginState.days_remaining ?? 99) <= 7 }">
                {{
                  loginState.days_remaining === undefined ? "-" : `${loginState.days_remaining} 天`
                }}
              </span>
            </li>
            <li class="sd-kv__row">
              <span class="sd-kv__k">最近探测</span>
              <span class="sd-kv__v">{{ formatWhen(loginState.last_probe_at) }}</span>
            </li>
            <li v-if="loginState.last_probe_status" class="sd-kv__row">
              <span class="sd-kv__k">探测结果</span>
              <span
                class="sd-kv__v"
                :class="{ 'is-warn': !isProbeSuccess(loginState.last_probe_status) }"
                data-testid="sd-probe-status">
                {{ probeStatusLabel(loginState.last_probe_status) }}
              </span>
            </li>
            <!-- 探测没通过时写明原因：只写「解析失败 (PARSE_ERROR)」看不出是 Cookie 失效、站点改版还是别的 -->
            <li
              v-if="
                loginState.last_probe_status &&
                !isProbeSuccess(loginState.last_probe_status) &&
                loginState.last_probe_error?.trim()
              "
              class="sd-kv__note"
              data-testid="sd-probe-error">
              {{ loginState.last_probe_error?.trim() }}
            </li>
            <li class="sd-kv__row">
              <span class="sd-kv__k">判定依据</span>
              <span class="sd-kv__v" data-testid="sd-active-source">
                {{ ACTIVE_SOURCE_LABEL[loginState.effective_source ?? "none"] ?? "-" }}
              </span>
            </li>
            <li v-if="loginState.probe_mode === 'auto'" class="sd-kv__row">
              <span class="sd-kv__k">下次探测</span>
              <span class="sd-kv__v" data-testid="sd-next-probe">{{
                formatWhen(loginState.next_probe_at)
              }}</span>
            </li>
            <li v-if="(loginState.first_failure_at ?? 0) > 0" class="sd-kv__row">
              <span class="sd-kv__k">连续失败自</span>
              <span class="sd-kv__v is-warn" data-testid="sd-failing-since">{{
                formatWhen(loginState.first_failure_at)
              }}</span>
            </li>
            <li v-if="(loginState.access_stale_since ?? 0) > 0" class="sd-kv__row">
              <span class="sd-kv__k">访问状态</span>
              <span class="sd-kv__v is-warn" data-testid="sd-access-stale">
                访问未生效，需要手动登录
              </span>
            </li>
            <li v-if="siteAttendance" class="sd-kv__row">
              <span class="sd-kv__k">每日签到</span>
              <span
                class="sd-kv__v"
                :title="attendanceChallengeText(siteAttendance.challenge)"
                data-testid="sd-attendance-enabled">
                {{
                  !siteAttendance.supported
                    ? "不支持"
                    : siteAttendance.attendance_enabled
                      ? "已开启"
                      : "未开启"
                }}{{ siteAttendance.challenge && siteAttendance.supported ? "（用 AI）" : "" }}
              </span>
            </li>
            <li v-if="siteAttendance" class="sd-kv__row">
              <span class="sd-kv__k">今日签到</span>
              <span
                class="sd-kv__v"
                :class="{
                  'is-warn': attendanceShown.tone === 'dang' || attendanceShown.tone === 'warn',
                }"
                :title="attendanceShown.detail"
                data-testid="sd-attendance-today">
                {{ attendanceToday }}
              </span>
            </li>
          </ul>
          <p v-else class="sd-empty">还没有这个站点的探测记录。</p>
          <p class="sd-foot">
            阈值与提醒在站点列表页按站点配置；这里只回显，避免同一份配置两个写入口。
            <el-button
              v-if="attendanceShown.canSign"
              link
              type="primary"
              :loading="signing"
              data-testid="sd-attend-now"
              @click="signNow">
              立即签到
            </el-button>
          </p>
        </PtPanel>

        <!-- 画板 p-stat 364「统计」：这个站点的用户数据 -->
        <PtPanel class="cred-card" title="站点统计" icon="gauge">
          <ul v-if="siteStats" class="sd-kv">
            <li class="sd-kv__row">
              <span class="sd-kv__k">等级</span>
              <span class="sd-kv__v">{{ siteStats.levelName || siteStats.rank || "-" }}</span>
            </li>
            <!-- 下载量是站点计费的口径；站点另外报了实际传输量（没按优惠折算）时多一行 -->
            <li class="sd-kv__row">
              <span class="sd-kv__k">上传 / 下载（计费）</span>
              <span class="sd-kv__v">
                {{ formatTB(siteStats.uploaded) }} / {{ formatTB(siteStats.downloaded) }}
              </span>
            </li>
            <li
              v-if="(siteStats.trueUploaded ?? 0) > 0 || (siteStats.trueDownloaded ?? 0) > 0"
              class="sd-kv__row"
              data-testid="site-true-transfer">
              <span class="sd-kv__k">实际上传 / 下载</span>
              <span class="sd-kv__v">
                {{ formatTB(siteStats.trueUploaded) }} / {{ formatTB(siteStats.trueDownloaded) }}
              </span>
            </li>
            <li class="sd-kv__row">
              <span class="sd-kv__k">分享率</span>
              <span
                class="sd-kv__v"
                :class="{ 'is-warn': (siteStats.ratio ?? 0) > 0 && (siteStats.ratio ?? 0) < 1 }">
                {{ formatRatio(siteStats.ratio ?? 0) }}
              </span>
            </li>
            <li class="sd-kv__row">
              <span class="sd-kv__k">做种</span>
              <span class="sd-kv__v">{{ siteStats.seeding }}</span>
            </li>
            <li class="sd-kv__row">
              <span class="sd-kv__k">更新于</span>
              <span class="sd-kv__v">{{ formatWhen(siteStats.lastUpdate) }}</span>
            </li>
            <li v-if="hasUploadTrend" class="sd-kv__row sd-trend" data-testid="site-upload-trend">
              <span class="sd-kv__k">30 天上传 +{{ formatTB(uploadTrendTotal) }}</span>
              <PtBars
                v-if="uploadTrend.some((v) => v > 0)"
                :values="uploadTrend"
                baseline="zero"
                :count="30"
                :bar-width="4"
                :gap="2"
                :height="22"
                hue="var(--pt-kpi-1)" />
            </li>
          </ul>
          <p v-else class="sd-empty">还没有同步过这个站点的用户数据。</p>
        </PtPanel>

        <!-- 画板 p-danger 364「危险操作」 -->
        <PtPanel class="cred-card" title="危险操作" icon="triangle-alert">
          <p class="sd-danger__p">
            删除这个站点的配置：它的 RSS 订阅、Cookie / API Key 与限速设置会一起删掉。
            <strong>已经下载的种子和下载器里的任务不受影响。</strong>
          </p>
          <p v-if="isBuiltinSite" class="sd-danger__p">
            这是内置站点（站点定义由程序自带），<strong>不能删除</strong>。
            不想让它参与任务，把「基本信息」里的「启用站点」关掉就行。
          </p>
          <el-tooltip :disabled="!isBuiltinSite" content="预置站点不可删除" placement="top">
            <span class="sd-danger__btn">
              <el-button
                type="danger"
                plain
                :disabled="isBuiltinSite"
                :loading="deleting"
                @click="deleteSite">
                <PtIcon name="trash-2" :size="15" /><span>删除站点配置</span>
              </el-button>
            </span>
          </el-tooltip>
        </PtPanel>
      </div>
    </div>

    <el-dialog
      v-model="rssDialogVisible"
      class="pt-dialog"
      title="添加 RSS 订阅"
      width="580px"
      align-center>
      <el-form :model="newRss" label-position="top" class="pt-form" @submit.prevent>
        <div class="field-head">基础</div>
        <div class="field-row">
          <el-form-item label="名称" required>
            <el-input v-model="newRss.name" placeholder="如：CMCT 电视剧" />
          </el-form-item>
          <el-form-item label="检查间隔（分钟）">
            <el-input-number
              v-model="newRss.interval_minutes"
              :min="5"
              :max="1440"
              controls-position="right"
              style="width: 100%" />
          </el-form-item>
        </div>
        <el-form-item label="链接" required>
          <div class="rss-link">
            <el-input v-model="newRss.url" placeholder="https://..." data-testid="rss-new-url" />
            <!-- 占位地址取不到任何种子（下面已经写明），试也没用 -->
            <el-button
              :loading="rssLinkTest.loading && rssLinkTest.url === newRss.url.trim()"
              :disabled="newRssProblem?.block"
              data-testid="rss-new-test"
              @click="testRssLink(newRss.url)"
              >试一下</el-button
            >
          </div>
          <div
            v-if="newRssProblem"
            class="field-tip"
            :class="newRssProblem.block ? 'field-tip--dang' : 'field-tip--warn'"
            data-testid="rss-new-problem">
            {{ newRssProblem.text }}
          </div>
          <div
            v-if="rssLinkTestFor(newRss.url)"
            class="field-tip"
            :class="rssLinkTestFor(newRss.url)!.ok ? 'field-tip--ok' : 'field-tip--dang'"
            data-testid="rss-new-test-result">
            {{ rssLinkTestFor(newRss.url)!.text }}
          </div>
        </el-form-item>
        <div class="field-row">
          <el-form-item label="分类">
            <el-input v-model="newRss.category" placeholder="Tv" />
          </el-form-item>
          <el-form-item label="标签">
            <el-input v-model="newRss.tag" placeholder="CMCT" />
          </el-form-item>
        </div>

        <div class="field-head">下载去向</div>
        <el-form-item label="下载器">
          <el-select
            v-model="newRss.downloader_id"
            placeholder="使用默认下载器"
            clearable
            style="width: 100%">
            <el-option
              v-for="dl in downloaders"
              :key="dl.id"
              :label="
                dl.name + (dl.is_default ? '（默认）' : '') + (!dl.enabled ? '（未启用）' : '')
              "
              :value="dl.id"
              :disabled="!dl.enabled" />
          </el-select>
          <div class="field-tip">留空用默认下载器；灰色项表示该下载器未启用</div>
        </el-form-item>
        <el-form-item label="下载路径">
          <DownloaderPathInput
            v-model="newRss.download_path"
            :downloader-ids="newRss.downloader_id"
            placeholder="留空用下载器的默认路径"
            data-testid="rss-new-path" />
          <div class="field-tip">点开可以选下载器里预设的目录，也可以直接输入路径</div>
        </el-form-item>

        <div class="field-head">过滤与暂停</div>
        <el-form-item label="过滤规则">
          <el-select
            v-model="newRss.filter_rule_ids"
            multiple
            placeholder="不选则不做规则过滤"
            style="width: 100%">
            <el-option
              v-for="rule in filterRules"
              :key="rule.id"
              :label="rule.name"
              :value="rule.id" />
          </el-select>
        </el-form-item>
        <el-form-item label="下载模式">
          <el-radio-group v-model="newRss.filter_mode" size="small">
            <el-radio-button value="">跟随全局</el-radio-button>
            <el-radio-button value="auto_free">智能（推荐）</el-radio-button>
            <el-radio-button value="filter_only">仅过滤规则</el-radio-button>
            <el-radio-button value="free_only">仅免费</el-radio-button>
          </el-radio-group>
          <div class="field-tip">
            <strong>智能</strong>：没规则就只下免费种，有规则就只下命中的。全局大小上限始终生效。
            免费种要在推送前读到结束时间：站点没给结束时间的不当长期免费，等下一轮重新读取；确实要下载就用「不要求免费」的过滤规则。
          </div>
        </el-form-item>
        <el-form-item label="免费结束时没下完">
          <el-radio-group
            :model-value="freeEndActionOf(newRss)"
            size="small"
            data-testid="rss-free-end"
            @update:model-value="setNewFreeEnd">
            <el-radio-button value="none">不处理</el-radio-button>
            <el-radio-button value="pause">暂停</el-radio-button>
            <el-radio-button value="delete">删除</el-radio-button>
          </el-radio-group>
          <div class="field-tip">
            选暂停或删除的种子先暂停加入，登记好到期处理才开始；站点没有给出免费结束时间的只暂停加入、不自动开始。
            删除连数据一起删（数据还被别的种子用着时只删种子），带保留标签、保护标签或 H&R
            没做满的种子不删、改成暂停。
            改了只对之后推送的种子生效。选不处理时，自动删种打开了「其他免费种子免费过了没下完就删」的按它处理。
            通知里的「立即下载」也按这条 RSS 的设置。
          </div>
        </el-form-item>

        <div class="field-head">通知</div>
        <el-form-item label="通知模式">
          <el-radio-group v-model="newRss.notify_mode" size="small">
            <el-radio-button value="">不通知</el-radio-button>
            <el-radio-button value="all">全部新种（简略）</el-radio-button>
            <el-radio-button value="filtered">只通知匹配的（详细）</el-radio-button>
            <el-radio-button value="both">都通知 + 匹配的给详细</el-radio-button>
          </el-radio-group>
          <div class="field-tip">
            「简略」只用 RSS 标题和链接，不额外拉站点详情；「详细」拉详情后按
            <code>filter_rules.purpose IN ('notify','both')</code> 匹配，命中才发；
            两路都开时同一种子会合并成详细版，不会重复通知。
          </div>
        </el-form-item>
        <template v-if="newRss.notify_mode">
          <el-form-item label="通知通道">
            <el-select
              v-model="newRssConfIDs"
              multiple
              collapse-tags
              collapse-tags-tooltip
              style="width: 100%"
              placeholder="选择推送的 ChatOps 通道（空 = 不通知）">
              <el-option
                v-for="c in availableConfs"
                :key="c.id"
                :label="`${c.name}（${c.channel_type}）`"
                :value="c.id" />
            </el-select>
          </el-form-item>
          <el-form-item label="每小时最多">
            <el-input-number
              v-model="newRss.max_notifications_per_hour"
              :min="0"
              :max="10000"
              controls-position="right"
              style="width: 100%" />
            <div class="field-tip">超出后余下的通知标记为 throttled 直接丢弃；0 = 不限制</div>
          </el-form-item>
        </template>
      </el-form>

      <template #footer>
        <el-button @click="rssDialogVisible = false">取消</el-button>
        <el-button type="primary" :loading="addingRss" :disabled="writeLocked" @click="addRss">
          添加
        </el-button>
      </template>
    </el-dialog>

    <el-dialog
      v-model="editRssDialogVisible"
      class="pt-dialog"
      title="编辑 RSS 订阅"
      width="580px"
      align-center>
      <el-form :model="editingRss" label-position="top" class="pt-form" @submit.prevent>
        <div class="field-head">基础</div>
        <div class="field-row">
          <el-form-item label="名称" required>
            <el-input v-model="editingRss.name" placeholder="如：CMCT 电视剧" />
          </el-form-item>
          <el-form-item label="检查间隔（分钟）">
            <el-input-number
              v-model="editingRss.interval_minutes"
              :min="5"
              :max="1440"
              controls-position="right"
              style="width: 100%" />
          </el-form-item>
        </div>
        <el-form-item label="链接" required>
          <div class="rss-link">
            <el-input
              v-model="editingRss.url"
              placeholder="https://..."
              data-testid="rss-edit-url" />
            <el-button
              :loading="rssLinkTest.loading && rssLinkTest.url === editingRss.url.trim()"
              :disabled="editRssProblem?.block"
              data-testid="rss-edit-test"
              @click="testRssLink(editingRss.url)"
              >试一下</el-button
            >
          </div>
          <div
            v-if="editRssProblem"
            class="field-tip"
            :class="editRssProblem.block ? 'field-tip--dang' : 'field-tip--warn'"
            data-testid="rss-edit-problem">
            {{ editRssProblem.text }}
          </div>
          <div
            v-if="rssLinkTestFor(editingRss.url)"
            class="field-tip"
            :class="rssLinkTestFor(editingRss.url)!.ok ? 'field-tip--ok' : 'field-tip--dang'"
            data-testid="rss-edit-test-result">
            {{ rssLinkTestFor(editingRss.url)!.text }}
          </div>
        </el-form-item>
        <div class="field-row">
          <el-form-item label="分类">
            <el-input v-model="editingRss.category" placeholder="Tv" />
          </el-form-item>
          <el-form-item label="标签">
            <el-input v-model="editingRss.tag" placeholder="CMCT" />
          </el-form-item>
        </div>

        <div class="field-head">下载去向</div>
        <el-form-item label="下载器">
          <el-select
            v-model="editingRss.downloader_id"
            placeholder="使用默认下载器"
            clearable
            style="width: 100%">
            <el-option
              v-for="dl in downloaders"
              :key="dl.id"
              :label="
                dl.name + (dl.is_default ? '（默认）' : '') + (!dl.enabled ? '（未启用）' : '')
              "
              :value="dl.id"
              :disabled="!dl.enabled" />
          </el-select>
          <div class="field-tip">留空用默认下载器；灰色项表示该下载器未启用</div>
        </el-form-item>
        <el-form-item label="下载路径">
          <DownloaderPathInput
            v-model="editingRss.download_path"
            :downloader-ids="editingRss.downloader_id"
            placeholder="留空用下载器的默认路径"
            data-testid="rss-edit-path" />
          <div class="field-tip">点开可以选下载器里预设的目录，也可以直接输入路径</div>
        </el-form-item>

        <div class="field-head">过滤与暂停</div>
        <el-form-item label="过滤规则">
          <el-select
            v-model="editingRss.filter_rule_ids"
            multiple
            placeholder="不选则不做规则过滤"
            style="width: 100%">
            <el-option
              v-for="rule in filterRules"
              :key="rule.id"
              :label="rule.name"
              :value="rule.id" />
          </el-select>
        </el-form-item>
        <el-form-item label="下载模式">
          <el-radio-group v-model="editingRss.filter_mode" size="small">
            <el-radio-button value="">跟随全局</el-radio-button>
            <el-radio-button value="auto_free">智能（推荐）</el-radio-button>
            <el-radio-button value="filter_only">仅过滤规则</el-radio-button>
            <el-radio-button value="free_only">仅免费</el-radio-button>
          </el-radio-group>
          <div class="field-tip">
            <strong>智能</strong>：没规则就只下免费种，有规则就只下命中的。全局大小上限始终生效。
            免费种要在推送前读到结束时间：站点没给结束时间的不当长期免费，等下一轮重新读取；确实要下载就用「不要求免费」的过滤规则。
          </div>
        </el-form-item>
        <el-form-item label="免费结束时没下完">
          <el-radio-group
            :model-value="freeEndActionOf(editingRss)"
            size="small"
            data-testid="rss-free-end"
            @update:model-value="setEditFreeEnd">
            <el-radio-button value="none">不处理</el-radio-button>
            <el-radio-button value="pause">暂停</el-radio-button>
            <el-radio-button value="delete">删除</el-radio-button>
          </el-radio-group>
          <div class="field-tip">
            选暂停或删除的种子先暂停加入，登记好到期处理才开始；站点没有给出免费结束时间的只暂停加入、不自动开始。
            删除连数据一起删（数据还被别的种子用着时只删种子），带保留标签、保护标签或 H&R
            没做满的种子不删、改成暂停。
            改了只对之后推送的种子生效。选不处理时，自动删种打开了「其他免费种子免费过了没下完就删」的按它处理。
            通知里的「立即下载」也按这条 RSS 的设置。
          </div>
        </el-form-item>

        <div class="field-head">通知</div>
        <el-form-item label="通知模式">
          <el-radio-group v-model="editingRss.notify_mode" size="small">
            <el-radio-button value="">不通知</el-radio-button>
            <el-radio-button value="all">全部新种（简略）</el-radio-button>
            <el-radio-button value="filtered">只通知匹配的（详细）</el-radio-button>
            <el-radio-button value="both">都通知 + 匹配的给详细</el-radio-button>
          </el-radio-group>
          <div class="field-tip">
            「简略」只用 RSS 标题和链接，不额外拉站点详情；「详细」拉详情后按
            <code>filter_rules.purpose IN ('notify','both')</code> 匹配，命中才发；
            两路都开时同一种子会合并成详细版，不会重复通知。
          </div>
        </el-form-item>
        <template v-if="editingRss.notify_mode">
          <el-form-item label="通知通道">
            <el-select
              v-model="editingRssConfIDs"
              multiple
              collapse-tags
              collapse-tags-tooltip
              style="width: 100%"
              placeholder="选择推送的 ChatOps 通道（空 = 不通知）">
              <el-option
                v-for="c in availableConfs"
                :key="c.id"
                :label="`${c.name}（${c.channel_type}）`"
                :value="c.id" />
            </el-select>
          </el-form-item>
          <el-form-item label="每小时最多">
            <el-input-number
              v-model="editingRss.max_notifications_per_hour"
              :min="0"
              :max="10000"
              controls-position="right"
              style="width: 100%" />
            <div class="field-tip">超出后余下的通知标记为 throttled 直接丢弃；0 = 不限制</div>
          </el-form-item>
        </template>
      </el-form>

      <template #footer>
        <el-button @click="editRssDialogVisible = false">取消</el-button>
        <el-button type="primary" :loading="updatingRss" :disabled="writeLocked" @click="updateRss">
          保存
        </el-button>
      </template>
    </el-dialog>

    <RatioGuardResumeDialog v-model="guardResumeOpen" :site="guardSite ?? null" />
  </div>
</template>

<style scoped>
/* RSS 链接：输入框占满，「试一下」跟在右边 */
.rss-link {
  display: flex;
  gap: var(--pt-space-2);
  width: 100%;
}

.rss-link .el-input {
  flex: 1 1 auto;
  min-width: 0;
}

/* 站点统计卡里 30 天上传走势：标签在左、柱在右，与上面几行同一个 kv 节奏 */
.sd-trend {
  align-items: flex-end;
}

/* 带与卡片层各自管留白，这一层只负责纵向堆叠 */
.site-detail-page {
  display: flex;
  flex-direction: column;
}

/*
 * 画板 bn 与 RSS 卡都在左栏（700），凭据卡在右栏（364）。
 * bn 是横幅不是卡，跨满两栏；两张主卡各占一栏，靠 grid-column 显式指定 ——
 * 分区切换时 v-show 会让其中一张不占格，不指定的话另一张会跳到左栏。
 */
.site-bn {
  grid-column: 1 / -1;
}

/* 分享率保护的横条：两行文字在左，「恢复」与去各站点状态的链接在右；手机上按钮落到下面 */
.site-guard-bn {
  align-items: flex-start;
}

.site-guard-bn__body {
  flex: 1 1 auto;
  min-width: 0;
}

.site-guard-bn__text,
.site-guard-bn__sub {
  margin: 0;
  overflow-wrap: anywhere;
}

.site-guard-bn__sub {
  margin-top: 2px;
  font-size: var(--pt-fz-label);
  color: var(--pt-t3);
}

.site-guard-bn__sep {
  margin: 0 4px;
  color: var(--pt-t4);
}

.site-guard-bn__acts {
  display: flex;
  flex: 0 0 auto;
  gap: var(--pt-space-2);
  align-items: center;
}

.site-guard-bn__acts .el-button {
  margin: 0;
}

@media (max-width: 768px) {
  .site-guard-bn {
    flex-wrap: wrap;
  }

  .site-guard-bn__body {
    flex: 1 1 0;
  }

  .site-guard-bn__acts {
    flex: 1 0 100%;
  }

  .site-guard-bn__acts .el-button--danger {
    flex: 1;
    min-height: var(--pt-m-touch);
  }
}

/*
 * 卡的宽度由所在栏容器给。这里刻意**不**写 align-self: start ——
 * 在 flex 列里那句的意思是「按内容收缩」（交叉轴是横向），
 * 内容短的那张卡（站点统计）会缩成 217 宽而不是跟着栏走 364。
 */

/* 两栏各自纵向堆卡 */
.sd-col {
  display: flex;
  flex-direction: column;
  gap: var(--pt-pad);
  align-self: start;
  min-width: 0;
}

/* 画板 13 右栏三张卡与左栏两张列表卡的共用样式 */
.sd-kv {
  display: flex;
  flex-direction: column;
  gap: var(--pt-space-2);
  margin: 0;
  padding: 0;
  list-style: none;
}

.sd-kv__row {
  display: flex;
  gap: var(--pt-space-3);
  align-items: baseline;
  justify-content: space-between;
  font-size: var(--pt-fz-sm);
}

.sd-kv__k {
  color: var(--pt-t3);
}

.sd-kv__v {
  font-variant-numeric: tabular-nums;
  font-weight: 500;
  color: var(--pt-t1);
  text-align: right;
}

/* API 地址这类长值允许折行，别把卡顶宽 */
.sd-kv__v--wrap {
  text-align: left;
  word-break: break-all;
}

.sd-kv__v.is-warn {
  color: var(--pt-warn);
}

/* 探测失败的原因：一整行、可以折行，跟在「探测结果」下面 */
.sd-kv__note {
  font-size: var(--pt-fz-label);
  line-height: var(--pt-lh-body);
  color: var(--pt-t2);
  word-break: break-word;
}

.sd-list {
  display: flex;
  flex-direction: column;
  gap: var(--pt-space-2);
  margin: 0;
  padding: 0;
  list-style: none;
}

.sd-list__row {
  display: flex;
  gap: var(--pt-space-2);
  align-items: center;
  min-width: 0;
  font-size: var(--pt-fz-sm);
}

.sd-list__t {
  flex: 1;
  overflow: hidden;
  color: var(--pt-t2);
  text-overflow: ellipsis;
  white-space: nowrap;
}

.sd-list__m {
  flex: 0 0 auto;
  font-size: var(--pt-fz-label);
  color: var(--pt-t3);
}

.sd-empty {
  margin: 0;
  font-size: var(--pt-fz-sm);
  color: var(--pt-t2);
}

/* disabled 的按钮自己不派发 mouseenter，el-tooltip 需要一个能接事件的宿主 */
.sd-danger__btn {
  display: inline-flex;
}

.sd-danger__p {
  margin: 0 0 var(--pt-space-3);
  font-size: var(--pt-fz-sm);
  line-height: var(--pt-lh-body);
  color: var(--pt-t2);
}

.sd-foot {
  margin: var(--pt-space-3) 0 0;
  font-size: var(--pt-fz-foot);
  line-height: 1.5;
  color: var(--pt-t3);
}

.sd-foot code {
  padding: 1px 4px;
  font-family: var(--pt-font-mono);
  background: var(--pt-hover);
  border-radius: var(--pt-r-sm);
}

.sd-foot :deep(.el-button) {
  height: auto;
  padding: 0;
  font-size: inherit;
  vertical-align: baseline;
}

/* 凭据卡顶上的「认证方式」是只读事实，不用做成表单项 */
.cred-kv {
  display: flex;
  gap: var(--pt-space-3);
  align-items: baseline;
  justify-content: space-between;
  margin-bottom: var(--pt-space-4);
  padding-bottom: var(--pt-space-3);
  font-size: var(--pt-fz-sm);
  border-bottom: 1px solid var(--pt-border);
}

.cred-kv__k {
  color: var(--pt-t3);
}

.cred-kv__v {
  font-weight: 500;
  color: var(--pt-t1);
}

/* 第一条区块条紧贴面板页头，两条发丝线会叠成 2px */
.settings-form > .pt-strip:first-child {
  border-top: 0;
}

.settings-body {
  padding: var(--pt-pad) var(--pt-pad) 0;
}

/* el-tooltip 要一个能接事件的宿主，disabled 的开关自己不派发 mouseenter */
.sw {
  display: inline-flex;
}

.cred-note {
  margin-bottom: var(--pt-space-2);
}

.urls {
  display: flex;
  flex-direction: column;
  gap: 4px;
}

.urls a {
  display: inline-flex;
  gap: 5px;
  align-items: center;
  font-family: var(--pt-font-mono);
  font-size: var(--pt-fz-sm);
  color: var(--pt-p);
  text-decoration: none;
}

.urls a:hover {
  text-decoration: underline;
}

/*
 * RSS 用卡片而不是表格：一条订阅要同时交代链接、去向、规则和间隔，
 * 摊成表格会有一半列常年是「默认」，卡片能把这些折进两行事实里。
 */
.rss-grid {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(320px, 1fr));
  gap: var(--pt-space-3);
}

.rss {
  display: flex;
  flex-direction: column;
  gap: var(--pt-space-2);
  padding: var(--pt-space-3);
  background: var(--pt-surface);
  border: 1px solid var(--pt-border);
  border-radius: var(--pt-r-md);
  transition: border-color var(--pt-transition-fast);
}

.rss:hover {
  border-color: var(--pt-p);
}

/*
 * 示例卡换成虚线框、标题旁挂「示例」标签：一眼看出它不参与调度。
 * 之前还整体压 opacity 0.72，卡里的 t2 / t3 字合成后只有 2.9–4.8:1，承载信息的字不能这样压。
 */
.rss.is-example {
  border-style: dashed;
}

.rss.is-example:hover {
  border-color: var(--pt-border);
}

.rss__head {
  display: flex;
  gap: var(--pt-space-2);
  align-items: center;
}

.rss__name {
  overflow: hidden;
  font-size: var(--pt-fz-body);
  font-weight: 600;
  color: var(--pt-t1);
  text-overflow: ellipsis;
  white-space: nowrap;
}

.rss__int {
  display: inline-flex;
  gap: 4px;
  align-items: center;
  margin-left: auto;
  font-size: var(--pt-fz-label);
  color: var(--pt-t3);
  white-space: nowrap;
  font-variant-numeric: tabular-nums;
}

.rss__url {
  margin: 0;
  overflow: hidden;
  font-family: var(--pt-font-mono);
  font-size: var(--pt-fz-label);
  color: var(--pt-t3);
  text-overflow: ellipsis;
  white-space: nowrap;
}

.rss__tags {
  display: flex;
  flex-wrap: wrap;
  gap: 6px;
  align-items: center;
}

.rss__facts {
  display: grid;
  grid-template-columns: 1fr 1fr;
  gap: var(--pt-space-2);
  margin: 0;
  padding-top: var(--pt-space-2);
  border-top: 1px solid var(--pt-border);
}

.fact--wide {
  grid-column: 1 / -1;
}

.fact dt {
  margin-bottom: 2px;
  font-size: var(--pt-fz-label);
  color: var(--pt-t3);
}

.fact dd {
  margin: 0;
  overflow: hidden;
  font-size: var(--pt-fz-sm);
  color: var(--pt-t1);
  text-overflow: ellipsis;
  white-space: nowrap;
}

.rules {
  display: flex;
  flex-wrap: wrap;
  gap: 4px;
}

/* 「仅免费」是默认落点而不是用户选的规则，用 warn 色提示它是兜底行为 */
.only-free {
  color: var(--pt-warn);
}

.rss__acts {
  display: flex;
  gap: var(--pt-space-2);
  justify-content: flex-end;
  padding-top: var(--pt-space-2);
  border-top: 1px solid var(--pt-border);
}

.rss__hint {
  font-size: var(--pt-fz-label);
  color: var(--pt-t3);
}
</style>
