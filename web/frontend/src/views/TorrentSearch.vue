<script setup lang="ts">
import {
  downloadersApi,
  type DownloaderSetting,
  type ExploreItem,
  type FreeWatchSearchInput,
  freeWatchApi,
  type MediaKind,
  type MediaSearchMember,
  type MediaSearchResult,
  mediaApi,
  type MultiSiteSearchRequest,
  searchApi,
  type SearchErrorItem,
  type SearchTorrentItem,
  siteCategoriesApi,
  type SiteCategoriesConfig,
  type SiteSearchParams,
  subscribeApi,
  torrentPushApi,
  type TMDBItem,
  type TorrentPushItem,
  type TorrentPushReseed,
  type TorrentPushReseedMode,
} from "@/api";
import DownloaderPathInput from "@/components/downloader/DownloaderPathInput.vue";
import BatchWatchDialog from "@/components/search/BatchWatchDialog.vue";
import FreeWatchSearchEditor from "@/components/freewatch/FreeWatchSearchEditor.vue";
import PtIcon from "@/components/PtIcon";
import SubscribeDialog, {
  type FollowTorrent,
  type SubscribeTarget,
} from "@/components/media/SubscribeDialog.vue";
import BlockDialog, { type BlockChoice } from "@/components/search/BlockDialog.vue";
import PushReseedDialog, { type PushReseedChoice } from "@/components/search/PushReseedDialog.vue";
import EntryCandidates from "@/components/search/EntryCandidates.vue";
import EntryPoster from "@/components/search/EntryPoster.vue";
import EntrySearch, { type EntryRef } from "@/components/search/EntrySearch.vue";
import FacetChecklist from "@/components/search/FacetChecklist.vue";
import PtBreakdown, { type BreakdownRow } from "@/components/ui/PtBreakdown.vue";
import PtDataState from "@/components/ui/PtDataState.vue";
import PtPanel from "@/components/ui/PtPanel.vue";
import PtRowCard from "@/components/ui/PtRowCard.vue";
import PtStatusPill from "@/components/ui/PtStatusPill.vue";
import PtTag from "@/components/ui/PtTag.vue";
import PtToolbar from "@/components/ui/PtToolbar.vue";
import { useDataState } from "@/composables/useDataState";
import { useIsMobile } from "@/composables/useIsMobile";
import {
  bucketOf,
  CATEGORY_OPTIONS,
  type CategoryBucket,
  categoryLabel,
  matchesCategory,
  verdictOfItem,
} from "@/utils/category";
import { COLAPT_READ_ONLY_TIP, isReadOnlyColaPT, parsedTags } from "@/utils/entrySearch";
import { hasBrushSection } from "@/utils/brush";
import { formatShortDateTime } from "@/utils/format";
import { keywordHR, keywordHRLabel } from "@/utils/hr";
import { mediaKindLabel } from "@/utils/media";
import { SEARCH_CACHE_KEY } from "@/utils/searchCache";
import {
  loadSavedSearches,
  SAVED_MAX,
  type SavedSearch,
  writeSavedSearches,
} from "@/utils/savedSearch";
import {
  buildFacets,
  type FacetKey,
  type FacetRecord,
  type FacetSelection,
  MAIN_FACETS,
  matchesFacets,
  MORE_FACETS,
  selectedCount,
  toggleFacet,
} from "@/utils/searchFacets";
import {
  effectiveSiteFilters,
  selectionFromSaved,
  type SiteFilterSelection,
  visibleSiteCategories,
} from "@/utils/siteFilters";
import { ElMessage, ElMessageBox } from "element-plus";
import { computed, inject, onMounted, onUnmounted, ref, watch } from "vue";
import { routeLocationKey, routerKey } from "vue-router";

const isMobile = useIsMobile();
/* 测试里挂载这一页时没有路由：inject 带默认值，拿不到就是 null（不报警告） */
const router = inject(routerKey, null);
const route = inject(routeLocationKey, null);

// 搜索状态
const searchKeyword = ref("");
/**
 * 当前结果集对应的关键词。输入框里的 searchKeyword 随时在变，用它判断
 * 空结果是「还没搜过」还是「搜了没命中」，会在用户清空输入框时跳变。
 */
const searchedKeyword = ref("");
const selectedSites = ref<string[]>([]);
const availableSites = ref<string[]>([]);
/** M-Team 分区（#935）：选了 M-Team 时才显示与生效，默认综合区；只在明确选了成人区时才搜成人区 */
const mteamSection = ref<"normal" | "adult">("normal");
const mteamSelected = computed(() => selectedSites.value.some(hasBrushSection));

// 搜索结果
const searchResults = ref<SearchTorrentItem[]>([]);

// 缓存可能比单种优惠活得更久。就地更新同一行，让筛选、排序、勾选和计费共用状态。
// 只按单种期限处理。站点活动结束后，单种可能仍然免费。
watch(
  searchResults,
  (rows, _, onCleanup) => {
    let timer: ReturnType<typeof setTimeout> | undefined;
    function refresh() {
      clearTimeout(timer);
      const now = Date.now();
      let next = Infinity;
      for (const row of rows) {
        const end = (row.discountEndTime ?? 0) * 1000;
        if (!Number.isFinite(end) || end <= 0 || row.discountLevel === "UNKNOWN") continue;
        if (end > now) {
          next = Math.min(next, end);
          continue;
        }
        row.isFree = false;
        row.discountLevel = "NONE";
        delete row.promotionRatios;
        // 老缓存没有预估字段时继续留空，避免把缺失值当成零。
        if (row.estimatedUploadBytes != null) row.estimatedUploadBytes = row.sizeBytes;
        if (row.estimatedDownloadBytes != null) row.estimatedDownloadBytes = row.sizeBytes;
      }
      if (Number.isFinite(next)) {
        timer = setTimeout(refresh, Math.min(next - now, 2_147_483_647));
      }
    }
    refresh();
    if (timer === undefined) return;
    document.addEventListener("visibilitychange", refresh);
    onCleanup(() => {
      clearTimeout(timer);
      document.removeEventListener("visibilitychange", refresh);
    });
  },
  { flush: "sync" },
);

const siteResultCounts = ref<Record<string, number>>({});
const searchErrors = ref<SearchErrorItem[]>([]);
const searchTime = ref(0);
/** 这次搜索实际请求了多少个站点 —— 工具栏那行覆盖率的分母 */
const askedSiteCount = ref(0);
const totalResults = ref(0);

/**
 * 六态状态机（设计文档 §5）。
 *
 * 这页以前只有一个 loading ref：搜索请求整体失败时弹个 toast，两秒后 toast 没了，
 * 表格停在「先输入关键词」上 —— 用户看到的是「没搜到」，真相是请求根本没成功。
 * 401/403 还要单独画成「无权访问」，否则用户会一直点重试。
 *
 * 多站点搜索天生会部分失败，所以 failed 接的是失败站点数：
 * 还有结果时挂一条部分失败提示（hasPartialBanner），一条结果都没有时 partial 成为主状态。
 */
const { loading, state, errorText, run, isStale, hasPartialBanner } = useDataState({
  filtered: () => searchedKeyword.value !== "",
  failed: () => searchErrors.value.length,
});

/** 失败站点清单，partial 作为主状态时当副标题用 */
const failedSitesText = computed(() => {
  if (searchErrors.value.length === 0) return "";
  return `${searchErrors.value.length} 个站点没有返回结果：${searchErrors.value
    .map((e) => e.site)
    .join("、")}`;
});

/** 状态块的副标题：失败时给真实原因，空态时给下一步动作 */
/** 空态标题：「还没有数据」放在搜索页上不知所云 —— 没搜过和搜了没结果是两回事 */
const stateTitle = computed(() => {
  if (state.value !== "empty" && state.value !== "zero") return "";
  return searchedKeyword.value ? "没有搜到种子" : "还没有搜索";
});

const stateSub = computed(() => {
  if (state.value === "error" || state.value === "perm") return errorText.value;
  if (state.value === "partial") return failedSitesText.value;
  return searchedKeyword.value
    ? "换个关键词，或放开站点和分类筛选"
    : "先输入关键词，回车即可开始搜索";
});

// 分页
const currentPage = ref(1);
const pageSize = ref(50);
const pageSizeOptions = [20, 50, 100];

// 选中的种子（用于批量操作）
const selectedTorrents = ref<SearchTorrentItem[]>([]);

/**
 * 桌面表格的实例引用，只为了多选带上的「取消选择」能把 el-table 自己那份勾选状态也清掉：
 * 光清本页数组的话，表头复选框会停在半选态，行上的勾也还在。
 * 这里只声明用得到的那一个方法，省掉 element-plus 的类型导入。
 */
const tableRef = ref<{ clearSelection: () => void } | null>(null);

// 下载器相关
const downloaders = ref<DownloaderSetting[]>([]);

// 推送对话框
const pushDialogVisible = ref(false);
const batchPushDialogVisible = ref(false);
/** 批量等免费（#935）：选中的种子里有能等免费的站点时才能点 */
const batchWatchOpen = ref(false);
const canBatchWatch = computed(() => selectedTorrents.value.some((t) => canWatch(t)));
const pushLoading = ref(false);
const currentPushTorrent = ref<SearchTorrentItem | null>(null);
const pushForm = ref({
  downloaderIds: [] as number[],
  savePath: "",
  category: "",
  tags: "",
  autoStart: true,
  itemSubdir: false,
});
/** 按条目推送时「按条目建子目录」：默认跟订阅设置里的开关，用户动过开关以后不再改它；模板写在说明里 */
const subdirTouched = ref(false);
const subdirTemplate = ref("{title} ({year})");
/**
 * 推送弹窗的两种用法：直接推送；「等免费」（媒体中心 M2b）——免费了才推，下载器只选一个，
 * 不要「添加后立即开始」，加「等多久」。按条目搜索的成员还带上 H&R 要做种几小时（知道时）。
 */
const pushMode = ref<"push" | "watch">("push");
const watchForm = ref({ downloaderId: undefined as number | undefined, days: 7, hrHours: 0 });
/** 能等免费的站点（小写）：启用着、读得了种子详情；读不到时都当作不能 */
const watchSites = ref(new Set<string>());
/** 等免费最长能等几天、默认几天（#935 P2 起按设置） */
const watchMaxDays = ref(30);
const watchDefaultDays = ref(7);
const pushTargetIds = computed(() =>
  pushMode.value === "watch"
    ? watchForm.value.downloaderId
      ? [watchForm.value.downloaderId]
      : []
    : pushForm.value.downloaderIds,
);

// 站点分类配置
const siteCategories = ref<Record<string, SiteCategoriesConfig>>({});
/** 分类筛选：用户点过的选择（站点 → 筛选项 → 值）；生效的部分见 effectiveSiteFilters */
const selectedCategoryFilters = ref<SiteFilterSelection>({});

// 批量下载状态
const batchDownloading = ref(false);

/**
 * 搜索历史（画板 p-hist 1080）。
 *
 * 之前只有「上一次搜索的结果」缓存在 sessionStorage 里，关掉标签页就没了，
 * 也看不到搜过什么。画板给了一张历史卡，所以这里单独存一份**只有关键词与战果**
 * 的短列表：不存结果本体（一次多站点搜索的 items 可以有几百条，塞 localStorage
 * 会顶到配额），只存关键词、命中数、耗时、时间，够用来「再搜一次」。
 */
/**
 * 分类分段 —— 画板 bar-88 的 seg：全部 / 电影 / 剧集 / 动漫 / 音乐，档位写死，搜索前也在。
 *
 * 归桶规则与档位表在 `@/utils/category`，那里按各驱动**真实**会回的分类名写规则
 * （`影剧/综艺/HD`、`Animation`、`TV游戏` 这类），并有单测钉住漏收与误收两种情形 ——
 * 页内手写一版子串匹配已经错过一次。
 *
 * 筛选走 `matchesCategory` 的三态判定。三种待遇不同：命中的留，站点表过态但不在五桶的
 * （纪录片、TV游戏）丢，**站点根本没给分类的默认也丢，但要数出来并可一键请回**。
 *
 * 为什么不是「无条件留下」：Gazelle 的搜索响应没有分类字段，MooKo 的真实 tags 是题材词
 * （剧情/悬疑/传记），一个都归不进桶 —— 无条件留下就等于它在电影、剧集、动漫、音乐
 * 四个档位下全部出现，分段器对这类站点等于没有作用（评审原话：只是从「所有分类下消失」
 * 改成「所有分类下都出现」）。
 * 为什么不是「悄悄丢掉」：那样 MooKo 的结果一选档位就整片消失，而「站点命中」卡报的是
 * 未筛选的后端计数，画面会变成「MooKo 12 条」配一张空表格。
 * 所以：默认严格筛 + 明说「另有 N 条没有分类信息被筛掉」+ 一个把它们请回来的开关。
 */
const activeCategory = ref<CategoryBucket>("");

/**
 * 是否把「站点没提供分类」的行也列进来（只在选了具体档位时才有意义）。
 *
 * 默认关：档位要真的起作用。换档位时重置 —— 上一个档位下点开过，不该悄悄影响下一个。
 */
const includeUnknown = ref(false);

watch(activeCategory, () => {
  includeUnknown.value = false;
});

const categoryOptions = computed(() => CATEGORY_OPTIONS.map((o) => ({ ...o })));

/** 仅免费 —— 画板 facet-3。结果里带 discount 就是有优惠，FREE 是完全免费 */
const freeOnly = ref(false);

const HISTORY_KEY = "pt-tools-search-history-v1";
const HISTORY_MAX = 10;

interface SearchHistoryItem {
  keyword: string;
  hits: number;
  ms: number;
  at: number;
}

const searchHistory = ref<SearchHistoryItem[]>(loadHistory());

function loadHistory(): SearchHistoryItem[] {
  try {
    const raw = localStorage.getItem(HISTORY_KEY);
    if (!raw) return [];
    const parsed = JSON.parse(raw);
    return Array.isArray(parsed) ? parsed.slice(0, HISTORY_MAX) : [];
  } catch {
    return [];
  }
}

function rememberSearch(keyword: string, hits: number, ms: number) {
  const key = keyword.trim();
  if (!key) return;
  const next = [
    { keyword: key, hits, ms, at: Date.now() },
    ...searchHistory.value.filter((h) => h.keyword !== key),
  ].slice(0, HISTORY_MAX);
  searchHistory.value = next;
  try {
    localStorage.setItem(HISTORY_KEY, JSON.stringify(next));
  } catch {
    /* 隐私模式下写不进去，历史只在本次会话里有效，不影响搜索本身 */
  }
}

/**
 * 保存搜索 —— 画板 search-head 的 ha-1。
 * 存的是「关键词 + 站点 + 排序 + 方向 + 分类 + 仅免费 + M-Team 分区 + 分类筛选」这一组条件，不存结果本体；
 * 点一下就把条件恢复并重搜。同样只落 localStorage，后端没有这份数据。
 */
/**
 * 「保存搜索」的读写与 v1→v2 迁移都在 `@/utils/savedSearch` 里。
 *
 * 刻意不在这里写迁移：曾经写成 `ref(loadSaved())`，而 loadSaved 内部又去赋值那个
 * 还在 TDZ 的 ref —— 本地存着 v1 数据的用户一进这一页就 ReferenceError、整页白屏，
 * 而全新浏览器状态下这条路径根本不执行，验收也就照样全绿。
 * 现在初值是纯函数的返回值，写入是显式调用，没有自引用的机会。
 */
const savedSearches = ref<SavedSearch[]>(loadSavedSearches());

function persistSaved(list: SavedSearch[]) {
  savedSearches.value = list;
  writeSavedSearches(list);
}

function saveCurrentSearch() {
  const keyword = searchKeyword.value.trim();
  if (!keyword) {
    ElMessage.warning("先输入关键词再保存");
    return;
  }
  const entry: SavedSearch = {
    name: keyword,
    keyword,
    sites: [...selectedSites.value],
    sortBy: sortBy.value,
    orderDesc: orderDesc.value,
    category: activeCategory.value,
    freeOnly: freeOnly.value,
    ...sectionParam(),
  };
  const filters = siteParamsFor(selectedSites.value);
  if (filters) entry.siteFilters = filters;
  persistSaved(
    [entry, ...savedSearches.value.filter((x) => x.name !== entry.name)].slice(0, SAVED_MAX),
  );
  ElMessage.success("已保存这组搜索条件");
}

/*
 * 「定时登记等免费…」（#935 P3）：按现在的关键词、站点、M-Team 分区与这个站点生效的分类筛选建一条搜索订阅。
 * 一条订阅只搜一个站点，所以只选了一个能等免费的站点时才能点。
 */
const searchSubOpen = ref(false);
const searchSubInit = ref<Partial<FreeWatchSearchInput> | null>(null);
const searchSubSite = computed(() =>
  selectedSites.value.length === 1 && watchSites.value.has(selectedSites.value[0].toLowerCase())
    ? selectedSites.value[0]
    : "",
);
function openSearchSub() {
  const siteId = searchSubSite.value;
  if (!siteId) return;
  const site = siteId.toLowerCase();
  searchSubInit.value = {
    site_name: site,
    keyword: searchKeyword.value.trim(),
    section: site === "mteam" ? mteamSection.value : "",
    site_filters:
      effectiveSiteFilters(
        selectedCategoryFilters.value,
        siteCategories.value,
        [siteId],
        filterSection(),
      )[siteId] ?? {},
  };
  searchSubOpen.value = true;
}

async function applySaved(item: SavedSearch) {
  /* 存的分类筛选要按配置换回选项原样（选择框才认得出），配置还在加载就等它；加载失败时说一声，不悄悄丢掉 */
  if (item.siteFilters && Object.keys(item.siteFilters).length > 0) {
    await ensureSiteCategories();
    if (Object.keys(siteCategories.value).length === 0) {
      ElMessage.warning("分类筛选的配置没读出来，这次搜索没带保存的分类筛选");
    }
  }
  searchKeyword.value = item.keyword;
  selectedSites.value = [...item.sites];
  sortBy.value = item.sortBy as typeof sortBy.value;
  orderDesc.value = item.orderDesc;
  /* 再过一次 bucketOf：v2 存的已经是桶 ID，但桶 ID 本身也能被规则认回同一个桶，
     所以这一行对 v1 迁移过来的值和 v2 的值都成立 */
  activeCategory.value = bucketOf(item.category);
  freeOnly.value = item.freeOnly;
  mteamSection.value = item.section === "adult" ? "adult" : "normal";
  /* 分类筛选换成这一条存的（没存就清空）：留着页面里的，点同一条保存的搜索会搜出不同的结果 */
  selectedCategoryFilters.value = selectionFromSaved(item.siteFilters, siteCategories.value);
  doSearch();
}

/** 请求里的分区：选了 M-Team、选的是成人区时才带上，不选时请求和以前一样 */
function sectionParam(): { section?: "adult" } {
  return !entry.value && mteamSelected.value && mteamSection.value === "adult"
    ? { section: "adult" }
    : {};
}

/**
 * 分类筛选按请求实际带的分区取 M-Team 的类别：按条目搜索时点「最近搜索」不带 section，
 * 再按页面上选的成人区发成人区的类别，后端会回 400
 */
function filterSection(): "normal" | "adult" {
  return sectionParam().section ?? "normal";
}

function removeSaved(name: string) {
  persistSaved(savedSearches.value.filter((x) => x.name !== name));
}

function clearHistory() {
  searchHistory.value = [];
  try {
    localStorage.removeItem(HISTORY_KEY);
  } catch {
    /* 同上 */
  }
}

function replaySearch(keyword: string) {
  searchKeyword.value = keyword;
  doSearch();
}

// 获取指定站点的分类配置
function getSiteCategoriesConfig(siteId: string): SiteCategoriesConfig | null {
  return siteCategories.value[siteId] || null;
}

// 判断站点是否有分类筛选
function siteHasCategories(siteId: string): boolean {
  const config = siteCategories.value[siteId];
  return config !== null && config !== undefined && config.categories.length > 0;
}

/** 这个站点在当前 M-Team 分区下显示的筛选项 */
function siteFilterGroups(siteId: string) {
  return visibleSiteCategories(getSiteCategoriesConfig(siteId), mteamSection.value);
}

// 站点按钮上的条数：只数会发出去的筛选（与请求同一个算法）
function getSiteFilterCount(siteId: string): number {
  const filters = effectiveSiteFilters(
    selectedCategoryFilters.value,
    siteCategories.value,
    [siteId],
    filterSection(),
  )[siteId];
  return filters ? Object.keys(filters).length : 0;
}

// 更新指定站点的分类筛选值
function updateSiteCategoryFilter(siteId: string, key: string, value: string | number | undefined) {
  if (!selectedCategoryFilters.value[siteId]) {
    selectedCategoryFilters.value[siteId] = {};
  }
  if (value === "" || value === undefined) {
    delete selectedCategoryFilters.value[siteId][key];
  } else {
    selectedCategoryFilters.value[siteId][key] = value;
  }
}

// 清除指定站点的分类筛选
function clearSiteCategoryFilters(siteId: string) {
  selectedCategoryFilters.value[siteId] = {};
}

/**
 * 请求里的 siteParams：只给明确选中的站点（sites），不选站点、搜全部时不带；
 * 一项都没有时返回 undefined，请求和以前一样
 */
function siteParamsFor(sites: string[]): Record<string, SiteSearchParams> | undefined {
  const params = effectiveSiteFilters(
    selectedCategoryFilters.value,
    siteCategories.value,
    sites,
    filterSection(),
  );
  return Object.keys(params).length > 0 ? params : undefined;
}

// 排序
/*
 * 画板 15 的 bar-88 上还有一枚 chip-0「做种数 ↓」（排序）与右端两枚图标钮
 * （bi-columns-3 列设置、bi-refresh-cw 刷新）。排序原来只能点表头，
 * 手机上没有表头（行卡），等于没有排序入口 —— 画板把它画成 chip 是有道理的。
 */
const SORT_OPTIONS = [
  { label: "做种数", value: "seeders" },
  { label: "下载数", value: "leechers" },
  { label: "完成数", value: "snatched" },
  { label: "大小", value: "size" },
  { label: "计费上传", value: "estimatedUploadBytes" },
  { label: "计费下载", value: "estimatedDownloadBytes" },
  { label: "发布时间", value: "publishTime" },
  { label: "站点", value: "sourceSite" },
] as const;

const SEARCH_COLS_KEY = "pt-tools-search-cols-v1";

const OPTIONAL_SEARCH_COLS = [
  { key: "up", label: "上传" },
  { key: "down", label: "下载" },
  { key: "done", label: "完成" },
  { key: "published", label: "发布时间" },
] as const;

type OptionalSearchCol = (typeof OPTIONAL_SEARCH_COLS)[number]["key"];

function loadHiddenSearchCols(): Set<OptionalSearchCol> {
  try {
    const raw = window.localStorage.getItem(SEARCH_COLS_KEY);
    if (!raw) return new Set();
    const parsed = JSON.parse(raw);
    if (!Array.isArray(parsed)) return new Set();
    const known = new Set(OPTIONAL_SEARCH_COLS.map((c) => c.key as string));
    return new Set(parsed.filter((k): k is OptionalSearchCol => known.has(k)));
  } catch {
    return new Set();
  }
}

const hiddenSearchCols = ref<Set<OptionalSearchCol>>(loadHiddenSearchCols());

function toggleSearchCol(key: OptionalSearchCol) {
  const next = new Set(hiddenSearchCols.value);
  if (next.has(key)) next.delete(key);
  else next.add(key);
  hiddenSearchCols.value = next;
  try {
    window.localStorage.setItem(SEARCH_COLS_KEY, JSON.stringify([...next]));
  } catch {
    /* 存不下就只在本次会话里生效 */
  }
}

const searchColShown = (key: OptionalSearchCol) => !hiddenSearchCols.value.has(key);

const sortBy = ref<(typeof SORT_OPTIONS)[number]["value"]>("sourceSite");
const sortingTraffic = computed(
  () => sortBy.value === "estimatedUploadBytes" || sortBy.value === "estimatedDownloadBytes",
);

const orderDesc = ref(false);

// 合并所有站点的种子列表（已排序）
const sortedResults = computed(() => {
  return [...searchResults.value].sort((a, b) => {
    let cmp = 0;
    switch (sortBy.value) {
      case "sourceSite":
        cmp = (a.sourceSite || "").localeCompare(b.sourceSite || "");
        break;
      case "publishTime":
        cmp = (a.uploadedAt || 0) - (b.uploadedAt || 0);
        break;
      case "estimatedUploadBytes":
      case "estimatedDownloadBytes": {
        const left = a[sortBy.value];
        const right = b[sortBy.value];
        // Older session caches have no estimate. Keep them last in either direction.
        if (left == null || right == null) return Number(left == null) - Number(right == null);
        cmp = left - right;
        break;
      }
      case "size":
        cmp = a.sizeBytes - b.sizeBytes;
        break;
      case "seeders":
        cmp = a.seeders - b.seeders;
        break;
      case "leechers":
        cmp = a.leechers - b.leechers;
        break;
      case "snatched":
        cmp = a.snatched - b.snatched;
        break;
    }
    return orderDesc.value ? -cmp : cmp;
  });
});

/**
 * 本地筛选：分类分段与「仅免费」都作用在已经拿到的结果上，不重新请求 ——
 * 一次多站点搜索要十几秒，为了换个分类再等一遍不合理。
 *
 * 分成两步是为了让「另有 N 条没有分类信息」这句话与表格**数的是同一批行**：
 * 先过「仅免费」得到 freeFiltered，分类筛与那句说明都从它出发。
 * 直接拿全量结果去数 unknown 会说谎 —— 开着「仅免费」时它报的条数里包含不免费的行，
 * 点「一并显示」之后表格根本不会多出那么多（评审查出的就是这个）。
 */
const freeFilteredResults = computed(() =>
  freeOnly.value ? sortedResults.value.filter((r) => r.isFree) : sortedResults.value,
);

const categoryResults = computed(() => {
  if (!activeCategory.value) return freeFilteredResults.value;
  return freeFilteredResults.value.filter((r) =>
    matchesCategory(r, activeCategory.value, { includeUnknown: includeUnknown.value }),
  );
});

/**
 * 「筛选」浮层（画板 06 的筛选组，关键字搜索也用）：在分类与「仅免费」之后再按解析信息筛。
 * 计数也从这一批算，所以浮层里的数与表格真会剩下的行数一致。
 */
const facetSel = ref<FacetSelection>({});
const facetRecord = (r: SearchTorrentItem): FacetRecord => ({
  meta: r.meta,
  free: r.isFree,
  hr: keywordHR(r),
  discount: r.discountLevel,
  site: r.sourceSite,
});
const keywordFacets = computed(() =>
  buildFacets(categoryResults.value.map(facetRecord), facetSel.value, [
    ...MAIN_FACETS,
    ...MORE_FACETS,
  ]),
);
const facetChosen = computed(() => selectedCount(facetSel.value));
function toggleKeywordFacet(key: FacetKey, value: string) {
  facetSel.value = toggleFacet(facetSel.value, key, value);
}

const filteredResults = computed(() =>
  facetChosen.value === 0
    ? categoryResults.value
    : categoryResults.value.filter((r) => matchesFacets(facetRecord(r), facetSel.value)),
);

/*
 * 这两个 watch 必须排在 filteredResults **之后**：watch 的 getter 在 setup 里会立刻
 * 跑一次来建立依赖，放在 computed 之前会撞 TDZ（const 还没初始化）。
 */
/**
 * 筛选变了就把页码收回来。
 *
 * 不收会出真 bug：在第 3 页开启「仅免费」后总数只剩 1 页，currentPage 还停在 3，
 * 于是页面显示一片空白，而命中数明明不是 0。所以这里在筛选集变化时把页码夹到
 * 合法范围内 —— 页脚文案、分页总数与表格必须用同一份集合，这是同一件事的三个出口。
 */
watch([activeCategory, freeOnly, facetSel], () => {
  currentPage.value = 1;
});

watch(
  () => filteredResults.value.length,
  (total) => {
    const maxPage = Math.max(1, Math.ceil(total / pageSize.value));
    if (currentPage.value > maxPage) currentPage.value = maxPage;
  },
);

/**
 * 筛选变了就按新的筛选结果修剪已选。
 *
 * 桌面 el-table 换数据时自己会清空勾选；手机上的行卡是这一页自己维护 selectedTorrents，
 * 切换分类分段、「仅免费」或「一并显示」之后，被筛掉的那几条还留在里面 ——
 * 「已选 2 个」配一张只剩 1 张卡的列表，批量推送 / 打包下载会把看不见的种子一起发出去。
 * 只剪不补：放宽筛选后重新露出来的行不会自己勾回去。按对象身份比对，理由同 isSelected。
 */
watch(filteredResults, (rows) => {
  if (selectedTorrents.value.length === 0) return;
  const visible = new Set(rows);
  const kept = selectedTorrents.value.filter((t) => visible.has(t));
  if (kept.length !== selectedTorrents.value.length) selectedTorrents.value = kept;
});

// 当前页的种子列表
const pagedTorrents = computed(() => {
  const start = (currentPage.value - 1) * pageSize.value;
  const end = start + pageSize.value;
  return filteredResults.value.slice(start, end);
});

// 获取默认下载器
const defaultDownloader = computed(() => {
  return downloaders.value.find((d) => d.is_default && d.enabled);
});

// 保存搜索结果到缓存
function saveToCache() {
  const cacheData = {
    keyword: searchKeyword.value,
    results: searchResults.value,
    siteResultCounts: siteResultCounts.value,
    errors: searchErrors.value,
    searchTime: searchTime.value,
    totalResults: totalResults.value,
    selectedSites: selectedSites.value,
    categoryFilters: selectedCategoryFilters.value,
    mteamSection: mteamSection.value,
    timestamp: Date.now(),
  };
  try {
    sessionStorage.setItem(SEARCH_CACHE_KEY, JSON.stringify(cacheData));
  } catch {
    console.warn("Failed to save search cache");
  }
}

// 从缓存加载搜索结果
function loadFromCache() {
  try {
    const cached = sessionStorage.getItem(SEARCH_CACHE_KEY);
    if (!cached) return false;

    const data = JSON.parse(cached);
    // 检查缓存是否过期（5分钟）
    if (Date.now() - data.timestamp > 5 * 60 * 1000) {
      sessionStorage.removeItem(SEARCH_CACHE_KEY);
      return false;
    }

    /*
     * 从探索页带着条目进来时，按条目搜已经开始了，输入框只用来在条目的结果里按标题筛：
     * 缓存的关键词不写进去（写进去结果就被筛成 0 条），去掉条目时 clearEntry 再写回
     */
    if (!entry.value) searchKeyword.value = data.keyword || "";
    // 缓存里的结果集就是这个关键词搜出来的，一起恢复，空结果才能正确画成 zero
    searchedKeyword.value = data.keyword || "";
    searchResults.value = data.results || [];
    siteResultCounts.value = data.siteResultCounts || {};
    searchErrors.value = data.errors || [];
    searchTime.value = data.searchTime || 0;
    totalResults.value = data.totalResults || 0;
    selectedSites.value = data.selectedSites || [];
    selectedCategoryFilters.value = data.categoryFilters || {};
    mteamSection.value = data.mteamSection === "adult" ? "adult" : "normal";
    return true;
  } catch {
    return false;
  }
}

/**
 * 查询框 —— ⌘K / Ctrl+K 聚焦。
 * 画板 15 的查询框里画了一枚 34×20 的 `⌘K` 键帽，页头下方还写着「⌘K 聚焦」，
 * 那就得真的能聚焦：印一个按了没反应的快捷键比不印更糟。
 */
const queryRef = ref<{ focus: () => void } | null>(null);

function onHotkey(e: KeyboardEvent) {
  /* Chrome 选自动填充建议时派发的 keydown 没有 key，直接 toLowerCase 会抛 TypeError */
  if (e.key?.toLowerCase() !== "k" || !(e.metaKey || e.ctrlKey)) return;
  /* preventDefault 同时是给外壳的信号：App.vue 见到 defaultPrevented 就不去聚焦导航跳转框 */
  e.preventDefault();
  queryRef.value?.focus();
}

/*
 * 外壳 App.vue 也在 window 上听 ⌘K（聚焦导航跳转框）。两边都挂冒泡阶段时谁后执行谁赢，
 * 而外壳在 nextTick 之后才送焦点，永远是它赢。所以这里挂**捕获**阶段：window 的捕获监听
 * 先于任何冒泡监听执行，与两边谁先注册无关。摘监听时也必须带同样的 capture，否则摘不掉。
 */
const HOTKEY_OPTS = { capture: true } as const;

onMounted(async () => {
  window.addEventListener("keydown", onHotkey, HOTKEY_OPTS);
  await Promise.all([
    loadAvailableSites(),
    loadDownloaders(),
    ensureSiteCategories(),
    loadWatchSites(),
  ]);
  // 尝试从缓存加载
  loadFromCache();
});

onUnmounted(() => window.removeEventListener("keydown", onHotkey, HOTKEY_OPTS));

async function loadAvailableSites() {
  try {
    availableSites.value = await searchApi.getSites();
  } catch (e: unknown) {
    ElMessage.error((e as Error).message || "加载站点列表失败");
  }
}

async function loadDownloaders() {
  try {
    downloaders.value = await downloadersApi.list();
    if (defaultDownloader.value && pushForm.value.downloaderIds.length === 0) {
      pushForm.value.downloaderIds = [defaultDownloader.value.id!];
    }
  } catch (e: unknown) {
    ElMessage.error((e as Error).message || "加载下载器列表失败");
  }
}

async function loadSiteCategories() {
  try {
    siteCategories.value = await siteCategoriesApi.getAll();
  } catch (e: unknown) {
    console.error("加载站点分类配置失败:", e);
  }
}

/** 正在进行的分类配置加载（页面打开时与点开保存的搜索时共用一次请求）；没读到时下次再读 */
let categoriesLoading: Promise<void> | null = null;
function ensureSiteCategories(): Promise<void> {
  if (Object.keys(siteCategories.value).length > 0) return Promise.resolve();
  categoriesLoading ??= loadSiteCategories().finally(() => {
    categoriesLoading = null;
  });
  return categoriesLoading;
}

async function doSearch() {
  if (!searchKeyword.value.trim()) {
    ElMessage.warning("请输入搜索关键词");
    return;
  }

  clearSelection();
  closeCandidates();
  currentPage.value = 1;
  facetSel.value = {};
  searchedKeyword.value = searchKeyword.value.trim();

  // 站点列表也套在 run 里：它在请求之前，不然这段时间面板上没有加载态
  const pending = run(async () => {
    await loadAvailableSites();
    const validSelected = selectedSites.value.filter((s) => availableSites.value.includes(s));
    selectedSites.value = validSelected;
    const sitesToSearch = validSelected.length > 0 ? validSelected : availableSites.value;
    // 画板 bar-88 的 note 是「8 / 14 站点已返回」，分母得是这次真的问了多少站，
    // 不能拿当前选择去算 —— 搜完再改选择那行字就会跟着变。
    askedSiteCount.value = sitesToSearch.length;
    /* 分类筛选只发明确选中的站点：不选站点时搜的是全部，页面上也没有筛选按钮 */
    const siteParams = siteParamsFor(validSelected);
    const req: MultiSiteSearchRequest = {
      keyword: searchKeyword.value.trim(),
      sites: sitesToSearch,
      // Estimated traffic is sorted locally after all sites have responded.
      ...(sortBy.value === "estimatedUploadBytes" || sortBy.value === "estimatedDownloadBytes"
        ? {}
        : { sortBy: sortBy.value, orderDesc: orderDesc.value }),
      ...(siteParams ? { siteParams } : {}),
      ...sectionParam(),
      timeoutSecs: 30, // Set 30 second timeout for search
    };
    return await searchApi.multiSite(req);
  });
  const resp = await pending;

  /*
   * 上一次搜索还没回来就又搜了一次：晚到的这一份已经过期。不 return 的话，
   * 它会走下面的失败分支，把新搜索的结果清空，再弹一条「搜索失败」。
   */
  if (isStale(pending)) return;

  if (!resp) {
    // 失败时清空：留着上一次的结果配一个「加载失败」的状态块更让人误解
    searchResults.value = [];
    siteResultCounts.value = {};
    searchErrors.value = [];
    searchTime.value = 0;
    totalResults.value = 0;
    ElMessage.error(errorText.value || "搜索失败");
    return;
  }

  searchResults.value = resp.items || [];
  siteResultCounts.value = resp.siteResults || {};
  searchErrors.value = resp.errors || [];
  searchTime.value = resp.durationMs;
  totalResults.value = resp.totalResults;

  // 保存到缓存
  saveToCache();
  rememberSearch(searchedKeyword.value, totalResults.value, searchTime.value);

  // toast 照旧弹，但它只是提醒；失败清单同时留在结果上方的提示条（或 partial 状态块）里
  if (searchErrors.value.length > 0) {
    const failedNames = searchErrors.value.map((e) => `${e.site}: ${e.error}`).join("\n");
    ElMessage.warning({
      message: `部分站点搜索失败:\n${failedNames}`,
      duration: 5000,
    });
  }
}

function canSelect(torrent: SearchTorrentItem) {
  return !isReadOnlyColaPT(torrent);
}

function handleSelectionChange(selection: SearchTorrentItem[]) {
  selectedTorrents.value = selection.filter(canSelect);
}

/**
 * 移动端行卡上的勾选。el-table 的多选是它自己管的，卡片这边自己维护同一份选中列表。
 * 按对象身份比对而不是 id：同一个种子 id 在不同站点会撞，而 pagedTorrents 里的对象
 * 就是 searchResults 里的那几个（sortedResults 只是浅拷贝后排序）。
 */
function isSelected(torrent: SearchTorrentItem): boolean {
  return selectedTorrents.value.includes(torrent);
}

function toggleSelect(torrent: SearchTorrentItem) {
  if (!canSelect(torrent)) return;
  const i = selectedTorrents.value.indexOf(torrent);
  if (i === -1) selectedTorrents.value.push(torrent);
  else selectedTorrents.value.splice(i, 1);
}

/** 多选带上的「取消选择」：两套视图各自的选中态都要清 */
function clearSelection() {
  selectedTorrents.value = [];
  tableRef.value?.clearSelection();
}

/** 行卡的 key：搜索结果跨站点聚合，单靠站内 id 不唯一 */
function rowKey(torrent: SearchTorrentItem): string {
  return `${torrent.sourceSite}:${torrent.id}`;
}

function handlePageChange(page: number) {
  currentPage.value = page;
}

function handleSizeChange(size: number) {
  pageSize.value = size;
  currentPage.value = 1;
}

// Handle table column sort change
function handleSortChange({ prop, order }: { prop: string | null; order: string | null }) {
  if (!prop || !order) {
    // Reset to default sort
    sortBy.value = "sourceSite";
    orderDesc.value = false;
    return;
  }

  // Map prop to sortBy value
  const propToSortBy: Record<string, typeof sortBy.value> = {
    sourceSite: "sourceSite",
    sizeBytes: "size",
    seeders: "seeders",
    leechers: "leechers",
    snatched: "snatched",
    uploadedAt: "publishTime",
  };

  if (propToSortBy[prop]) {
    sortBy.value = propToSortBy[prop];
    orderDesc.value = order === "descending";
  }
}

function trafficEstimate(item: SearchTorrentItem): string {
  if (item.estimatedUploadBytes == null || item.estimatedDownloadBytes == null) return "";
  return `预计计费（按上传、下载各一份） ↑${formatSize(item.estimatedUploadBytes)} ↓${formatSize(item.estimatedDownloadBytes)}`;
}

function formatSize(bytes: number): string {
  if (bytes === 0) return "0 B";
  const units = ["B", "KB", "MB", "GB", "TB"];
  const i = Math.floor(Math.log(bytes) / Math.log(1024));
  return (bytes / Math.pow(1024, i)).toFixed(2) + " " + units[i];
}

/** 发布时间：全站统一的短格式（今年省掉年份、不带秒），与任务列表、暂停任务这些页一致 */
function formatTime(timestamp?: number): string {
  if (!timestamp) return "-";
  return formatShortDateTime(timestamp * 1000);
}

const discountColumnWidth = computed(() =>
  searchResults.value.some((item) => item.promotionRatios) ? 166 : 82,
);

function getDiscountTag(torrent: SearchTorrentItem): {
  text: string;
  type: "success" | "warning" | "danger" | "info";
} {
  const level = (torrent.discountLevel || "").toUpperCase();

  if (torrent.promotionRatios) {
    const { upload, download } = torrent.promotionRatios;
    return {
      text: `↑${upload.toFixed(2)}× ↓${download.toFixed(2)}×`,
      type: download === 0 ? "success" : download < 1 ? "warning" : "info",
    };
  }

  // Handle specific discount levels
  switch (level) {
    case "UNKNOWN":
      return { text: "优惠未知", type: "warning" };
    case "2XFREE":
    case "_2X_FREE":
      return { text: "2xFree", type: "success" };
    case "FREE":
      return { text: "Free", type: "success" };
    case "PERCENT_50":
    case "50%":
      return { text: "50%", type: "warning" };
    case "PERCENT_30":
    case "30%":
      return { text: "30%", type: "warning" };
    case "PERCENT_70":
    case "70%":
      return { text: "70%", type: "warning" };
    case "2XUP":
    case "_2X_UP":
      return { text: "2xUp", type: "info" };
    case "2X50":
    case "_2X_PERCENT_50":
      return { text: "2x50%", type: "warning" };
    case "NONE":
    case "":
      return { text: "普通", type: "info" };
    default:
      // Fallback for unknown discount levels
      if (torrent.isFree) {
        return { text: "Free", type: "success" };
      }
      // Show the original discount level if not recognized
      if (level && level !== "NONE") {
        return { text: level, type: "warning" };
      }
      return { text: "普通", type: "info" };
  }
}

// 下载单个种子到本地
async function downloadTorrent(torrent: SearchTorrentItem) {
  if (!torrent.downloadUrl) {
    ElMessage.warning("该种子没有下载链接");
    return;
  }
  try {
    // Build download URL with title parameter for better filename
    let downloadUrl = torrent.downloadUrl;
    if (torrent.title) {
      // Add title parameter to the URL for filename generation
      const separator = downloadUrl.includes("?") ? "&" : "?";
      downloadUrl = `${downloadUrl}${separator}title=${encodeURIComponent(torrent.title)}`;
    }

    // Use fetch to download the file as blob to avoid browser security warnings
    const response = await fetch(downloadUrl);
    if (!response.ok) {
      throw new Error(`HTTP ${response.status}: ${response.statusText}`);
    }

    // Get filename from Content-Disposition header or use default
    const contentDisposition = response.headers.get("Content-Disposition");
    let filename = `${torrent.title}.torrent`;
    if (contentDisposition) {
      const filenameMatch = contentDisposition.match(/filename[^;=\n]*=((['"]).*?\2|[^;\n]*)/);
      if (filenameMatch && filenameMatch[1]) {
        filename = filenameMatch[1].replace(/['"]/g, "");
        // Decode URI encoded filename
        try {
          filename = decodeURIComponent(filename);
        } catch {
          // Keep original if decode fails
        }
      }
    }

    // Create blob and trigger download
    const blob = await response.blob();
    const blobUrl = URL.createObjectURL(blob);
    const link = document.createElement("a");
    link.href = blobUrl;
    link.download = filename;
    document.body.appendChild(link);
    link.click();
    document.body.removeChild(link);
    URL.revokeObjectURL(blobUrl);

    ElMessage.success("种子文件下载成功");
  } catch (error) {
    console.error("Download failed:", error);
    ElMessage.error("下载失败: " + (error instanceof Error ? error.message : "未知错误"));
  }
}

// 复制下载链接
async function copyDownloadLink(torrent: SearchTorrentItem) {
  const link = torrent.downloadUrl || torrent.magnetLink;
  if (!link) {
    ElMessage.warning("没有可复制的链接");
    return;
  }

  // Build full URL for relative paths
  let fullLink = link;
  if (link.startsWith("/")) {
    fullLink = `${window.location.origin}${link}`;
  }

  // Add title parameter if it's a download URL
  if (torrent.downloadUrl && torrent.title && fullLink.includes("/api/site/")) {
    const separator = fullLink.includes("?") ? "&" : "?";
    fullLink = `${fullLink}${separator}title=${encodeURIComponent(torrent.title)}`;
  }

  try {
    // Try modern clipboard API first
    if (navigator.clipboard && window.isSecureContext) {
      await navigator.clipboard.writeText(fullLink);
    } else {
      // Fallback for non-HTTPS environments
      const textArea = document.createElement("textarea");
      textArea.value = fullLink;
      textArea.style.position = "fixed";
      textArea.style.left = "-9999px";
      textArea.style.top = "-9999px";
      document.body.appendChild(textArea);
      textArea.focus();
      textArea.select();
      const successful = document.execCommand("copy");
      document.body.removeChild(textArea);
      if (!successful) {
        throw new Error("execCommand copy failed");
      }
    }
    ElMessage.success("链接已复制到剪贴板");
  } catch (error) {
    console.error("Copy failed:", error);
    // Show link in a dialog as last resort
    ElMessageBox.alert(`请手动复制以下链接：\n\n${fullLink}`, "复制链接", {
      confirmButtonText: "确定",
      customClass: "copy-link-dialog",
    });
  }
}

// 批量下载种子为 tar 包
async function batchDownloadTorrents() {
  if (selectedTorrents.value.length === 0) {
    ElMessage.warning("请先选择要下载的种子");
    return;
  }

  try {
    await ElMessageBox.confirm(
      `确定要批量下载选中的 ${selectedTorrents.value.length} 个种子吗？\n将打包为 tar.gz 文件下载。`,
      "批量下载确认",
      {
        confirmButtonText: "下载",
        cancelButtonText: "取消",
        type: "info",
      },
    );
  } catch {
    return;
  }

  batchDownloading.value = true;
  try {
    // Build request body with torrent info
    const torrents = selectedTorrents.value.map((t) => ({
      siteId: t.sourceSite,
      torrentId: t.id,
      title: t.title,
    }));

    // Use fetch to POST and download the response as blob
    const response = await fetch("/api/v2/torrents/batch-download", {
      method: "POST",
      headers: {
        "Content-Type": "application/json",
      },
      body: JSON.stringify({ torrents }),
    });

    if (!response.ok) {
      const errorText = await response.text();
      throw new Error(errorText || `HTTP ${response.status}`);
    }

    // Get filename from Content-Disposition header or use default
    const contentDisposition = response.headers.get("Content-Disposition");
    let filename = `torrents_${new Date().toISOString().slice(0, 10)}.tar.gz`;
    if (contentDisposition) {
      const filenameMatch = contentDisposition.match(/filename[^;=\n]*=((['"]).*?\2|[^;\n]*)/);
      if (filenameMatch && filenameMatch[1]) {
        filename = filenameMatch[1].replace(/['"]/g, "");
      }
    }

    // Create blob and trigger download
    const blob = await response.blob();
    const blobUrl = URL.createObjectURL(blob);
    const link = document.createElement("a");
    link.href = blobUrl;
    link.download = filename;
    document.body.appendChild(link);
    link.click();
    document.body.removeChild(link);
    URL.revokeObjectURL(blobUrl);

    ElMessage.success("开始下载种子包");
  } catch (e: unknown) {
    ElMessage.error((e as Error).message || "批量下载失败");
  } finally {
    batchDownloading.value = false;
  }
}

// ---- 一键追剧：先认出这个种子是哪部剧、哪一季，再打开追剧弹窗（带着这个种子） ----
const followDialog = ref(false);
const followTarget = ref<SubscribeTarget | null>(null);
const followCandidates = ref<SubscribeTarget[]>([]);
const followTorrent = ref<FollowTorrent | null>(null);
const followSeason = ref<number | undefined>(undefined);
const recognizing = ref<string | null>(null);

const toTarget = (m: TMDBItem): SubscribeTarget => ({
  kind: m.media_type,
  tmdb_id: m.id,
  title: m.title,
  year: m.year,
  poster_path: m.poster_path,
});

async function followShow(torrent: SearchTorrentItem) {
  recognizing.value = rowKey(torrent);
  try {
    const res = await mediaApi.recognize({ title: torrent.title, subtitle: torrent.subtitle });
    // 认出的条目在前，其余候选可以改选；只要剧集
    const seen = new Set<number>();
    const shows = [res.match, ...(res.candidates ?? [])].filter(
      (m): m is TMDBItem =>
        Boolean(m) && m!.media_type === "tv" && !seen.has(m!.id) && Boolean(seen.add(m!.id)),
    );
    if (!shows.length) {
      ElMessage.warning(
        res.error
          ? `认不出这个种子：${res.error}`
          : "认不出这个种子是哪部剧：可以先在「媒体识别」里纠正，或者去「探索」搜这部剧",
      );
      return;
    }
    followTarget.value = toTarget(shows[0]!);
    followCandidates.value = shows.map(toTarget);
    followTorrent.value = {
      site: torrent.sourceSite,
      torrent_id: torrent.id,
      title: torrent.title,
    };
    followSeason.value = res.meta?.season || undefined;
    followDialog.value = true;
  } catch (e: unknown) {
    ElMessage.error((e as Error).message || "识别失败");
  } finally {
    recognizing.value = null;
  }
}

// 打开推送对话框（单个）；mode 为 watch 时是「等免费」
function openPushDialog(torrent: SearchTorrentItem, mode: "push" | "watch" = "push") {
  if (isReadOnlyColaPT(torrent)) {
    ElMessage.warning(COLAPT_READ_ONLY_TIP);
    return;
  }
  currentPushTorrent.value = torrent;
  pushMedia.value = null;
  pushMode.value = mode;
  pushForm.value = {
    downloaderIds: defaultDownloader.value ? [defaultDownloader.value.id!] : [],
    savePath: "",
    category: "",
    tags: "",
    autoStart: true,
    itemSubdir: false,
  };
  subdirTouched.value = false;
  watchForm.value = {
    downloaderId: defaultDownloader.value?.id,
    days: Math.min(watchDefaultDays.value, watchMaxDays.value),
    hrHours: 0,
  };
  pushDialogVisible.value = true;
}

/** 按条目推送：「按条目建子目录」默认跟订阅设置（读不到时关着）；读回来时弹窗换了或用户动过开关就不改 */
async function applySubdirDefault() {
  const opened = currentPushTorrent.value;
  let enabled = false;
  try {
    const s = await subscribeApi.settings();
    enabled = Boolean(s?.subdir_enabled);
    subdirTemplate.value = s?.subdir_template || "{title} ({year})";
  } catch {
    // 读不到设置：关着，用户可以自己打开
  }
  if (currentPushTorrent.value === opened && !subdirTouched.value) {
    pushForm.value.itemSubdir = enabled;
  }
}

async function loadWatchSites() {
  try {
    const got = await freeWatchApi.sites();
    watchSites.value = new Set((got.sites ?? []).map((s) => s.toLowerCase()));
    if (got.max_days) watchMaxDays.value = got.max_days;
    if (got.default_days) watchDefaultDays.value = got.default_days;
  } catch {
    watchSites.value = new Set();
  }
}

function canWatch(torrent: SearchTorrentItem): boolean {
  return !isReadOnlyColaPT(torrent) && watchSites.value.has(torrent.sourceSite.toLowerCase());
}

/** 等免费：建一条等免费，免费了由后台推送到选的下载器 */
async function doWatch() {
  const t = currentPushTorrent.value;
  if (!t) return;
  const downloaderId = watchForm.value.downloaderId;
  if (!downloaderId) {
    ElMessage.warning("请选择下载器");
    return;
  }
  const days = watchForm.value.days;
  pushLoading.value = true;
  try {
    await freeWatchApi.create({
      site: t.sourceSite,
      torrent_id: t.id,
      title: t.title,
      subtitle: t.subtitle || undefined,
      size_bytes: t.sizeBytes || undefined,
      has_hr: t.hasHR,
      hr_seed_time_h: watchForm.value.hrHours || undefined,
      downloader_id: downloaderId,
      save_path: pushForm.value.savePath || undefined,
      category: pushForm.value.category || undefined,
      tags: pushForm.value.tags || undefined,
      ...(pushMedia.value
        ? {
            media_type: pushMedia.value.media_type,
            tmdb_id: pushMedia.value.tmdb_id,
            season: pushMedia.value.season || undefined,
          }
        : {}),
      days,
    });
    ElMessage.success(`已加进「等免费」：免费了就推送，最多等 ${days} 天`);
    pushDialogVisible.value = false;
  } catch (e: unknown) {
    ElMessage.error((e as Error).message || "等免费没有建成");
  } finally {
    pushLoading.value = false;
  }
}

/* ---- 不要（关键字搜索里拉黑，对所有条目） ---- */

const blockOpen = ref(false);
const blockBusy = ref(false);
const blockRow = ref<SearchTorrentItem | null>(null);

function openBlock(torrent: SearchTorrentItem) {
  blockRow.value = torrent;
  blockOpen.value = true;
}

async function confirmBlock(choice: BlockChoice) {
  const t = blockRow.value;
  if (!t) return;
  blockBusy.value = true;
  try {
    const res = await subscribeApi.addBlocks({
      reason: choice.reason || undefined,
      items: [{ site: t.sourceSite, torrent_id: t.id, title: t.title }],
    });
    const b = res.blocks[0];
    if (b) t.block = { id: b.id, ...(b.reason ? { reason: b.reason } : {}) };
    blockOpen.value = false;
    ElMessage.success("已拉黑，哪个订阅都不再选它");
  } catch (e: unknown) {
    ElMessage.error((e as Error).message || "拉黑失败");
  } finally {
    blockBusy.value = false;
  }
}

async function unblockRow(torrent: SearchTorrentItem) {
  const id = torrent.block?.id;
  if (!id) return;
  try {
    await subscribeApi.removeBlock(id);
    torrent.block = undefined;
    ElMessage.success("已移出黑名单");
  } catch (e: unknown) {
    ElMessage.error((e as Error).message || "移出黑名单失败");
  }
}

/** 每行「更多」里的三项 */
function onRowCommand(cmd: "watch" | "block" | "unblock", torrent: SearchTorrentItem) {
  if (cmd === "watch") openPushDialog(torrent, "watch");
  else if (cmd === "block") openBlock(torrent);
  else void unblockRow(torrent);
}

// 打开批量推送对话框
function openBatchPushDialog() {
  if (selectedTorrents.value.length === 0) {
    ElMessage.warning("请先选择要推送的种子");
    return;
  }
  pushForm.value = {
    downloaderIds: defaultDownloader.value ? [defaultDownloader.value.id!] : [],
    savePath: "",
    category: "",
    tags: "",
    autoStart: true,
    itemSubdir: false,
  };
  batchPushDialogVisible.value = true;
}

/** 推送前辅种（#933）找到的：下载器里已有同一个种子、文件完全相同的种子，或者已在辅种，等用户选 */
const reseedFound = ref<TorrentPushReseed | null>(null);
const reseedOpen = ref(false);

// 执行单个推送：先问推送前辅种（没开、没找到时服务端照常推送）
function doPush() {
  void pushWith("ask");
}

function onReseedChoice(choice: PushReseedChoice) {
  void pushWith(choice);
}

async function pushWith(mode: TorrentPushReseedMode) {
  if (!currentPushTorrent.value) return;
  if (pushForm.value.downloaderIds.length === 0) {
    ElMessage.warning("请选择下载器");
    return;
  }

  pushLoading.value = true;
  try {
    // 改为辅种：带回弹窗里的原种子，服务端只核对它（加进的就是弹窗里说的那台）
    const chosen =
      mode === "reseed" && reseedFound.value?.sourceHash
        ? {
            reseedDownloaderId: reseedFound.value.downloaderId,
            reseedSourceHash: reseedFound.value.sourceHash,
          }
        : {};
    const resp = await torrentPushApi.push({
      reseed: mode,
      ...chosen,
      downloadUrl: currentPushTorrent.value.downloadUrl,
      magnetLink: currentPushTorrent.value.magnetLink,
      downloaderIds: pushForm.value.downloaderIds,
      savePath: pushForm.value.savePath || undefined,
      category: pushForm.value.category || undefined,
      tags: pushForm.value.tags || undefined,
      autoStart: pushForm.value.autoStart,
      torrentTitle: currentPushTorrent.value.title,
      sourceSite: currentPushTorrent.value.sourceSite,
      sizeBytes: currentPushTorrent.value.sizeBytes,
      // 搜索结果里标了 H&R 的种子：加进下载器以后记进种子记录，自动删种按它保护（#936）
      hasHR: currentPushTorrent.value.hasHR,
      // 按条目搜索的结果带上条目：写进种子记录，整理入库按它整理；选了时按条目建子目录
      ...(pushMedia.value
        ? {
            mediaType: pushMedia.value.media_type,
            tmdbId: pushMedia.value.tmdb_id,
            season: pushMedia.value.season || undefined,
            itemSubdir: pushForm.value.itemSubdir || undefined,
          }
        : {}),
    });

    if (resp.reseed) {
      // 找到了：这次没有推送，让用户选改为辅种、照常下载或者取消
      reseedFound.value = resp.reseed;
      reseedOpen.value = true;
      return;
    }
    reseedOpen.value = false;
    if (mode === "reseed") {
      const first = resp.results[0];
      const msg = first?.message || resp.message || "";
      if (!resp.success) ElMessage.error(msg || "没有改为辅种");
      else if (first?.skipped) ElMessage.warning(msg);
      else ElMessage.success(msg || "已改为辅种");
      if (resp.success) pushDialogVisible.value = false;
      return;
    }

    if (resp.success) {
      // 检查是否所有结果都是跳过的
      const allSkipped = resp.results.every((r) => r.skipped);
      const skippedCount = resp.results.filter((r) => r.skipped).length;
      const newPushCount = resp.results.filter((r) => r.success && !r.skipped).length;

      if (allSkipped) {
        ElMessage.warning("种子已存在于所有下载器中，已跳过");
      } else if (skippedCount > 0) {
        ElMessage.success(`推送成功 ${newPushCount} 个，跳过 ${skippedCount} 个（已存在）`);
      } else {
        ElMessage.success("推送成功");
      }
      // 按条目建子目录没建成的写明（照原来的保存路径推送了）
      const subdirNotes = resp.results
        .map((r) => (r.message ?? "").split("；").find((m) => m.startsWith("没有建子目录")))
        .filter(Boolean);
      if (subdirNotes.length) ElMessage.warning([...new Set(subdirNotes)].join("\n"));
      pushDialogVisible.value = false;
    } else {
      const failedResults = resp.results.filter((r) => !r.success);
      const failedMsg = failedResults.map((r) => `${r.downloaderName}: ${r.message}`).join("\n");
      ElMessage.error(`部分推送失败:\n${failedMsg}`);
    }
  } catch (e: unknown) {
    ElMessage.error((e as Error).message || "推送失败");
  } finally {
    pushLoading.value = false;
  }
}

// 执行批量推送
async function doBatchPush() {
  if (selectedTorrents.value.length === 0) return;
  if (pushForm.value.downloaderIds.length === 0) {
    ElMessage.warning("请选择下载器");
    return;
  }

  try {
    await ElMessageBox.confirm(
      `确定要推送选中的 ${selectedTorrents.value.length} 个种子吗？`,
      "批量推送确认",
      {
        confirmButtonText: "推送",
        cancelButtonText: "取消",
        type: "info",
      },
    );
  } catch {
    return;
  }

  pushLoading.value = true;
  try {
    const torrents: TorrentPushItem[] = selectedTorrents.value.map((t) => ({
      downloadUrl: t.downloadUrl,
      magnetLink: t.magnetLink,
      torrentTitle: t.title,
      sourceSite: t.sourceSite,
      sizeBytes: t.sizeBytes,
      hasHR: t.hasHR,
    }));

    const resp = await torrentPushApi.batchPush({
      torrents,
      downloaderIds: pushForm.value.downloaderIds,
      savePath: pushForm.value.savePath || undefined,
      category: pushForm.value.category || undefined,
      tags: pushForm.value.tags || undefined,
      autoStart: pushForm.value.autoStart,
    });

    // 构建更详细的消息
    const parts: string[] = [];
    if (resp.successCount > 0) parts.push(`成功 ${resp.successCount}`);
    if (resp.skippedCount > 0) parts.push(`跳过 ${resp.skippedCount}`);
    if (resp.failedCount > 0) parts.push(`失败 ${resp.failedCount}`);
    const summary = parts.join("，");

    if (resp.success) {
      if (resp.skippedCount > 0 && resp.successCount === 0) {
        // 全部跳过
        ElMessage.warning(`批量推送完成: ${summary}（种子已存在）`);
      } else if (resp.skippedCount > 0) {
        // 部分跳过
        ElMessage.success(`批量推送完成: ${summary}`);
      } else {
        // 全部成功
        ElMessage.success(`批量推送完成: ${summary}`);
      }
      batchPushDialogVisible.value = false;
      selectedTorrents.value = [];
    } else {
      ElMessage.warning(`批量推送部分失败: ${summary}`);
    }
  } catch (e: unknown) {
    ElMessage.error((e as Error).message || "批量推送失败");
  } finally {
    pushLoading.value = false;
  }
}

// 清除搜索缓存
async function clearCache() {
  try {
    await searchApi.clearCache();
    sessionStorage.removeItem(SEARCH_CACHE_KEY);
    ElMessage.success("缓存已清除");
  } catch (e: unknown) {
    ElMessage.error((e as Error).message || "清除缓存失败");
  }
}

// 选择/取消全部站点
function toggleAllSites() {
  if (selectedSites.value.length === availableSites.value.length) {
    selectedSites.value = [];
  } else {
    selectedSites.value = [...availableSites.value];
  }
}

/* 优惠是种子的状态而不是分类，所以走胶囊；这里把 el-tag 的类型名折到胶囊的语气上 */
function discountTone(torrent: SearchTorrentItem): "ok" | "warn" | "dang" | "neutral" {
  switch (getDiscountTag(torrent).type) {
    case "success":
      return "ok";
    case "warning":
      return "warn";
    case "danger":
      return "dang";
    default:
      return "neutral";
  }
}

/**
 * 画板 bar-88 右端那行 note（11/400 t3）：「8 / 14 站点已返回 · 2 站超时」。
 *
 * 多站点聚合搜索里最该先说的不是命中多少条（gfoot 已经在说），而是**这份结果有多全**：
 * 14 个站问了 8 个回来，剩下 6 个是超时还是失败，直接决定用户要不要重搜。
 * 还没搜过时返回空串，不摆占位文案。
 */
/**
 * 卡片层要不要出现。
 * 三样任一有内容就出现 —— 漏掉「已保存的搜索」会让它在没搜过的情况下永远看不见，
 * 而那正是用户打开这一页想先看一眼的东西（实测：铺了保存项、不搜索，卡片层是空的）。
 */
const hasResultCards = computed(
  () =>
    Object.keys(siteResultCounts.value).length > 0 ||
    searchHistory.value.length > 0 ||
    savedSearches.value.length > 0,
);

/** p-sites：各站点命中多少条 */
const siteHitRows = computed<BreakdownRow[]>(() =>
  Object.entries(siteResultCounts.value)
    .sort((a, b) => b[1] - a[1])
    .map(([site, n]) => ({ key: site, label: site, value: n, tone: "primary" as const })),
);

/**
 * 这张卡的行值来自后端回的 siteResults（search_orchestrator.go 按结果集逐条累加的），
 * 而分类分段与「仅免费」都是本地筛选，不会回到后端重算 —— 两者本来就不是同一个口径。
 * 不说清楚就成了「某站 12 条」配一张只剩几行的表格，看起来像哪一边算错了。
 */
const siteHitFoot = computed(() => {
  const base = "柱长是该站点命中数占总命中数的比例。";
  const local = [activeCategory.value ? "分类分段" : "", freeOnly.value ? "「仅免费」" : ""].filter(
    Boolean,
  );
  if (local.length === 0) return base;
  return `${base}这里是各站点返回的条数，${local.join("与")}是本地筛选，不改变这份计数。`;
});

/** p-alt：这次没返回结果的站点，附上真实原因 */
const failedSiteRows = computed<BreakdownRow[]>(() =>
  searchErrors.value.map((e) => ({
    key: e.site,
    label: e.site,
    value: "失败",
    weight: 1,
    tone: "dang" as const,
    hint: e.error,
  })),
);

const barNote = computed(() => {
  if (!searchedKeyword.value) return "";
  if (loading.value) return `正在搜索「${searchedKeyword.value}」`;
  const asked = askedSiteCount.value;
  if (asked === 0) return "";
  const parts = [`${asked - searchErrors.value.length} / ${asked} 站点已返回`];
  if (searchErrors.value.length > 0) parts.push(`${searchErrors.value.length} 站失败`);
  return parts.join(" · ");
});

/**
 * 选中具体档位时，那些「站点根本没给分类」的行要有人交代。
 *
 * 数的是**分类筛之前、但「仅免费」之后**的那一批，所以开关开着关着都报同一个数：
 * 关着时它说明「被筛掉了几条」，开着时它说明「多列出来的是哪几条」，
 * 而这个数恰好等于点开开关后表格真会多出来的行数。两种情形都不让信息悄悄消失。
 * 站点名取自表格「站点」列的值，用户能核对；没有分类的行在标题下方也看不到分类标签。
 */
const unknownRows = computed(() => {
  if (!activeCategory.value) return [];
  /* 与表格同源：从「仅免费」之后的那一批里数，否则报的数和点开之后多出来的行数不一致 */
  return freeFilteredResults.value.filter((r) => verdictOfItem(r) === "unknown");
});

const unknownNote = computed(() => {
  const rows = unknownRows.value;
  if (rows.length === 0) return "";
  const sites = [...new Set(rows.map((r) => r.sourceSite).filter(Boolean))];
  /* 站点多了不铺满一行：列三个，剩下的只报个数 */
  const who =
    sites.length > 3
      ? `${sites.slice(0, 3).join("、")} 等 ${sites.length} 个站点`
      : sites.join("、");
  const from = who ? `（${who}）` : "";
  return includeUnknown.value
    ? `已一并列出 ${rows.length} 条没有分类信息的结果${from}，它们不属于任何档位。`
    : `另有 ${rows.length} 条结果没有分类信息${from}，按档位筛不进来，已不在下表中。`;
});

/**
 * 画板 gfoot 的左侧说明（11.5/400 t3）：命中口径 + 当前页区间 + 每页条数，
 * 例「命中 128 条 · 显示 1–50 · 每页 50 · 耗时 1240 ms」。
 * 摘要行在手机上被外壳藏了页头，这行就是唯一能看到命中与耗时的地方，所以耗时也留着。
 */
const footNote = computed(() => {
  const total = filteredResults.value.length;
  if (total === 0) return "";
  const from = (currentPage.value - 1) * pageSize.value + 1;
  const to = Math.min(currentPage.value * pageSize.value, total);
  const parts = [`命中 ${total} 条`, `显示 ${from}–${to}`, `每页 ${pageSize.value}`];
  if (searchTime.value > 0) parts.push(`耗时 ${searchTime.value} ms`);
  if (searchErrors.value.length > 0) parts.push(`${searchErrors.value.length} 个站点失败`);
  return parts.join(" · ");
});

// ---------------------------------------------------------------- 按条目搜索（媒体中心 M2a）

/**
 * 搜索框里选了一个条目时按条目搜（画板 06）：输入框里是条目标记，再写的字只按标题筛；
 * 去掉标记回到关键字搜索。条目也可以从探索页带进来（/search?media_type=tv&tmdb_id=…&season=…）。
 */
const entry = ref<EntryRef | null>(null);
const entryInfo = ref<{
  title: string;
  year?: number;
  poster_path?: string;
  media_type: MediaKind;
} | null>(null);
const mergeSame = ref(true);
const entryBusy = ref(false);
const entryView = ref<InstanceType<typeof EntrySearch> | null>(null);
/** 从按条目搜索的结果推送时带上的条目 */
const pushMedia = ref<{ media_type: MediaKind; tmdb_id: number; season: number } | null>(null);

const entryToken = computed(() => {
  const info = entryInfo.value;
  if (!info) return "…";
  const parts = [info.title];
  if (info.year && !isMobile.value) parts.push(String(info.year));
  parts.push(mediaKindLabel(info.media_type));
  return parts.join(" · ");
});

/** 手机顶栏的副标题：「按条目 · 长夜将尽 第 2 季」 */
const entrySub = ref("");

function syncQuery(e: EntryRef | null) {
  if (!router) return;
  const query: Record<string, string> = {};
  if (e) {
    query.media_type = e.media_type;
    query.tmdb_id = String(e.tmdb_id);
    if (e.season) query.season = String(e.season);
  }
  void router.replace({ query });
}

function entryFromQuery(): EntryRef | null {
  const q = route?.query ?? {};
  const kind = typeof q.media_type === "string" ? q.media_type : "";
  const id = Number(typeof q.tmdb_id === "string" ? q.tmdb_id : NaN);
  if ((kind !== "movie" && kind !== "tv") || !Number.isInteger(id) || id <= 0) return null;
  const season = Number(typeof q.season === "string" ? q.season : NaN);
  return {
    media_type: kind,
    tmdb_id: id,
    season: Number.isInteger(season) && season > 0 ? season : undefined,
  };
}

function sameEntry(a: EntryRef | null, b: EntryRef | null): boolean {
  return (
    a?.media_type === b?.media_type &&
    a?.tmdb_id === b?.tmdb_id &&
    (a?.season ?? 0) === (b?.season ?? 0)
  );
}

function setEntry(e: EntryRef | null, info?: ExploreItem) {
  const same =
    e !== null && entry.value?.media_type === e.media_type && entry.value?.tmdb_id === e.tmdb_id;
  if (e && info) {
    entryInfo.value = {
      title: info.title,
      year: info.year,
      poster_path: info.poster_path,
      media_type: e.media_type,
    };
  } else if (!same) {
    // 从地址带进来的条目：名字等搜完了从结果里补上
    entryInfo.value = null;
  }
  /*
   * 换成另一个条目时清掉输入框。从探索页带着条目进来时，页面刚从缓存恢复了上一次的关键词，
   * 按条目搜时输入框里的字会按标题再筛一遍，留着它结果就只剩 0 条
   */
  if (e && !same) searchKeyword.value = "";
  entry.value = e;
  if (!e) entrySub.value = "";
}

function pickCandidate(it: ExploreItem) {
  const e: EntryRef = { media_type: it.media_type, tmdb_id: it.id };
  closeCandidates();
  searchKeyword.value = "";
  setEntry(e, it);
  syncQuery(e);
}

function clearEntry() {
  setEntry(null);
  syncQuery(null);
  // 回到关键字模式：输入框写回下面那张表的关键词（没搜过就是空的）
  searchKeyword.value = searchedKeyword.value;
}

function onEntryLoaded(item: MediaSearchResult["item"]) {
  if (!entry.value) return;
  entryInfo.value = {
    title: item.title,
    year: item.year,
    poster_path: item.poster_path,
    media_type: item.media_type,
  };
  entrySub.value = `按条目 · ${item.media_type === "tv" && item.season ? `${item.title} 第 ${item.season} 季` : item.title}`;
}

function onEntrySeason(n: number) {
  if (!entry.value) return;
  const e = { ...entry.value, season: n };
  entry.value = e;
  syncQuery(e);
}

function onEntryKeyword(kw: string) {
  clearEntry();
  searchKeyword.value = kw;
  void doSearch();
}

/** 按条目搜索的成员换成推送弹窗用的种子 */
function entryTorrent(m: MediaSearchMember): SearchTorrentItem {
  return {
    id: m.torrent_id,
    title: m.title,
    subtitle: m.subtitle,
    url: m.url,
    downloadUrl: m.download_url,
    sizeBytes: m.size_bytes,
    seeders: m.seeders,
    leechers: m.leechers,
    snatched: m.snatched ?? 0,
    isFree: m.free,
    discountLevel: m.discount,
    // 条目里的 hr 含整站策略，只有旧接口没提供原始标记时才回退。
    hasHR: m.hr_marked ?? m.hr,
    sourceSite: m.site,
    meta: m.meta,
  };
}

function onEntryPush(
  m: MediaSearchMember,
  media: { media_type: MediaKind; tmdb_id: number; season: number },
) {
  openPushDialog(entryTorrent(m));
  pushMedia.value = media;
  void applySubdirDefault();
}

function onEntryWatch(
  m: MediaSearchMember,
  media: { media_type: MediaKind; tmdb_id: number; season: number },
) {
  openPushDialog(entryTorrent(m), "watch");
  pushMedia.value = media;
  watchForm.value.hrHours = m.hr_hours ?? 0;
}

/** 搜索按钮：按条目时重新搜这个条目，否则按关键字搜 */
function onSearchClick() {
  if (entry.value) void entryView.value?.run();
  else void doSearch();
}

watch(
  () => route?.query,
  () => {
    const e = entryFromQuery();
    if (!sameEntry(e, entry.value)) setEntry(e);
  },
);

// ---------------------------------------------------------------- 打字时的 TMDB 候选（画板 05 的片段）

const candOpen = ref(false);
const candTV = ref<ExploreItem[]>([]);
const candMovies = ref<ExploreItem[]>([]);
const candActive = ref(-1);
const candLoading = ref(false);
const candFor = ref("");
let candTimer: ReturnType<typeof setTimeout> | undefined;
let candSeq = 0;

function closeCandidates() {
  if (candTimer) clearTimeout(candTimer);
  candTimer = undefined;
  candSeq++;
  candOpen.value = false;
  candActive.value = -1;
  candLoading.value = false;
}

/**
 * 停 500 ms、至少 2 个字才问 TMDB；电影、剧集各取前 5 个。按条目搜时输入框只用来筛标题，不给候选。
 * 只跟用户打的字（el-input 的 input 事件）：恢复上一次的关键词、点历史、去掉条目时写回关键词这些程序里改的不算
 */
function onQueryInput(v: string) {
  if (candTimer) clearTimeout(candTimer);
  candTimer = undefined;
  const q = v.trim();
  if (entry.value || [...q].length < 2) {
    closeCandidates();
    return;
  }
  candTimer = setTimeout(() => void fetchCandidates(q), 500);
}

async function fetchCandidates(q: string) {
  const my = ++candSeq;
  candLoading.value = true;
  candFor.value = q;
  const [tv, movie] = await Promise.allSettled([
    subscribeApi.explore({ kind: "tv", list: "search", q }),
    subscribeApi.explore({ kind: "movie", list: "search", q }),
  ]);
  if (my !== candSeq) return;
  candLoading.value = false;
  candTV.value = tv.status === "fulfilled" ? tv.value.items.slice(0, 5) : [];
  candMovies.value = movie.status === "fulfilled" ? movie.value.items.slice(0, 5) : [];
  candActive.value = -1;
  // TMDB 没配好或出错时不弹空下拉：照旧按关键字搜
  candOpen.value =
    candTV.value.length + candMovies.value.length > 0 ||
    (tv.status === "fulfilled" && movie.status === "fulfilled");
}

function onQueryKeydown(e: KeyboardEvent) {
  if (!candOpen.value) return;
  const total = candTV.value.length + candMovies.value.length;
  if (e.key === "ArrowDown" && total > 0) {
    e.preventDefault();
    candActive.value = (candActive.value + 1) % total;
  } else if (e.key === "ArrowUp" && total > 0) {
    e.preventDefault();
    candActive.value = candActive.value <= 0 ? total - 1 : candActive.value - 1;
  } else if (e.key === "Escape") {
    closeCandidates();
  }
}

/** 回车：上下键选中了候选时按条目搜，否则和现在一样按关键字搜 */
function onQueryEnter() {
  if (entry.value) return;
  if (candOpen.value && candActive.value >= 0) {
    const all = [...candTV.value, ...candMovies.value];
    const it = all[candActive.value];
    if (it) {
      pickCandidate(it);
      return;
    }
  }
  closeCandidates();
  void doSearch();
}

function onQueryBlur() {
  // 点候选时 mousedown 已经 preventDefault，焦点不会走；这里只处理点到别处
  window.setTimeout(() => (candOpen.value = false), 120);
}

onMounted(() => {
  const e = entryFromQuery();
  if (e) setEntry(e);
});

onUnmounted(() => {
  if (candTimer) clearTimeout(candTimer);
});
</script>

<template>
  <div class="search-page">
    <!--
      画板 15 的主区顶上是 search-head（328,0 1112×88），装的不是标题加摘要，
      而是这一页自己的主控件：上排 38 高的查询框（720 宽）+ 74 宽的搜索按钮，
      下排 24 高的筛选 chip 加一行提示。App.vue 的 OWN_TOP_ROUTES 已经让外壳
      对本路由不画 .pt-head，所以页头由页面自己出。
    -->
    <header
      class="pt-band--head"
      :class="{ 'is-entry': entry }"
      :data-testid="entry ? 'es-head' : undefined">
      <div class="pt-band__row pt-band__row--query">
        <!--
          按条目搜（画板 06）：输入框里是条目标记，再写的字只按标题筛；打字时（没有条目）
          在下面给 TMDB 候选（画板 05 的片段），直接回车仍按关键字搜。
        -->
        <div class="es-q" :class="{ 'is-entry': entry }">
          <el-input
            ref="queryRef"
            v-model="searchKeyword"
            :placeholder="entry ? '再输入关键字可以缩小范围' : '输入关键词，回车即搜'"
            clearable
            @keydown="onQueryKeydown"
            @keyup.enter="onQueryEnter"
            @input="onQueryInput"
            @blur="onQueryBlur">
            <template #prefix>
              <PtIcon name="search" :size="15" />
              <span v-if="entry" class="es-token" data-testid="es-token">
                <EntryPoster
                  :path="entryInfo?.poster_path"
                  size="w92"
                  :width="14"
                  :height="20"
                  :radius="2" />
                <span class="es-token__label" :title="entryToken">{{ entryToken }}</span>
                <button
                  type="button"
                  class="es-token__x"
                  aria-label="去掉条目，回到关键字搜索"
                  data-testid="es-token-x"
                  @mousedown.prevent
                  @click.stop="clearEntry">
                  <PtIcon name="x" :size="12" />
                </button>
              </span>
            </template>
            <!-- 画板 kbd 34×20：快捷键提示紧贴在框内右侧 -->
            <template v-if="!isMobile" #suffix>
              <span class="pt-kbd">⌘K</span>
            </template>
          </el-input>
          <EntryCandidates
            v-if="candOpen && !entry"
            class="es-q__drop"
            :tv="candTV"
            :movies="candMovies"
            :keyword="candFor"
            :active="candActive"
            :loading="candLoading"
            @pick="pickCandidate"
            @hover="candActive = $event"
            @keyword="
              candActive = -1;
              onQueryEnter();
            " />
        </div>
        <el-button
          v-if="!(entry && isMobile)"
          type="primary"
          :loading="entry ? entryBusy : loading"
          @click="onSearchClick">
          <PtIcon v-if="!(entry ? entryBusy : loading)" name="search" :size="15" /><span>搜索</span>
        </el-button>

        <!--
          画板 search-head 的两枚页头动作：ha-0 是 32×32 的 history 图标钮，
          ha-1 是 101×32 的「保存搜索」。历史这枚做成下拉，点一条就恢复关键词重搜 ——
          底下那张历史卡是全量清单，这里是搜索框旁边的快捷入口。
        -->
        <el-dropdown
          v-if="!(entry && isMobile)"
          trigger="click"
          :disabled="searchHistory.length === 0">
          <el-tooltip
            :content="searchHistory.length > 0 ? '最近搜索' : '还没有搜索记录'"
            placement="bottom">
            <span class="hsearch__ico-host">
              <button
                type="button"
                class="pt-band__iconbtn hsearch__ico"
                aria-label="最近搜索"
                :disabled="searchHistory.length === 0">
                <PtIcon name="history" :size="16" />
              </button>
            </span>
          </el-tooltip>
          <template #dropdown>
            <el-dropdown-menu>
              <el-dropdown-item
                v-for="item in searchHistory.slice(0, 8)"
                :key="item.keyword"
                @click="replaySearch(item.keyword)">
                {{ item.keyword }} · 命中 {{ item.hits }}
              </el-dropdown-item>
            </el-dropdown-menu>
          </template>
        </el-dropdown>

        <el-button v-if="!entry" :disabled="!searchKeyword.trim()" @click="saveCurrentSearch">
          <PtIcon name="bookmark" :size="15" /><span>保存搜索</span>
        </el-button>
        <el-tooltip
          v-if="!entry"
          :content="
            searchSubSite
              ? '按这组条件定时搜这个站点，命中的登记成等免费'
              : '先只选一个能等免费的站点（一条搜索订阅只搜一个站点）'
          "
          placement="top">
          <span class="pt-tip-anchor">
            <el-button
              :disabled="!searchSubSite"
              data-testid="search-sub-btn"
              @click="openSearchSub">
              <PtIcon name="calendar-clock" :size="15" /><span>定时登记等免费…</span>
            </el-button>
          </span>
        </el-tooltip>
        <template v-if="entry && !isMobile">
          <span class="pt-band__spacer" />
          <!-- 画板 merge：开关 28×16 在字左 8，默认开 -->
          <label class="es-merge">
            <el-switch v-model="mergeSame" size="small" data-testid="es-merge" />
            <span>合并同一资源</span>
          </label>
        </template>
      </div>

      <!--
        画板 facet-0..3：站点 / 类型 / 排序 / 仅免费。本项目没有跨站统一的「类型」
        与「仅免费」口径（分类是各站自己的，见工具栏里的分类 chip），所以这一排落的是
        站点、排序、方向三个真的有数据支撑的筛选。
      -->
      <div v-if="!entry" class="pt-band__row pt-band__row--facet">
        <!-- 站点多选：不选 = 搜全部，占位符直接把「全部 N 个站点」说出来，省掉一个标签 -->
        <el-tooltip
          :content="
            selectedSites.length === 0
              ? '未选择站点，将搜索所有可用站点'
              : `已选择 ${selectedSites.length} 个站点`
          "
          placement="bottom">
          <el-select
            v-model="selectedSites"
            class="tb__ctl tb__ctl--sites"
            multiple
            collapse-tags
            collapse-tags-tooltip
            :placeholder="
              availableSites.length > 0 ? `全部 ${availableSites.length} 个站点` : '加载中...'
            ">
            <template #header>
              <div class="site-head">
                <el-checkbox
                  :model-value="selectedSites.length === availableSites.length"
                  :indeterminate="
                    selectedSites.length > 0 && selectedSites.length < availableSites.length
                  "
                  @change="toggleAllSites">
                  全选
                </el-checkbox>
                <span class="site-head__hint">
                  {{ selectedSites.length === 0 ? "不选 = 搜全部" : "" }}
                </span>
              </div>
            </template>
            <el-option v-for="site in availableSites" :key="site" :label="site" :value="site">
              <div class="site-opt">
                <span>{{ site }}</span>
                <PtTag v-if="siteHasCategories(site)">可筛选</PtTag>
              </div>
            </el-option>
          </el-select>
        </el-tooltip>
        <!-- M-Team 的综合区与成人区是两张列表（#935）：选了 M-Team 才有，别的站点不受影响 -->
        <el-select
          v-if="mteamSelected"
          v-model="mteamSection"
          class="tb__ctl tb__ctl--section"
          aria-label="M-Team 分区"
          data-testid="search-mteam-section">
          <el-option label="M-Team 综合区" value="normal" />
          <el-option label="M-Team 成人区" value="adult" />
        </el-select>

        <!--
          这一排以前还有一组「按站点 + 升序」，和下面工具栏带上的「排序: 站点 + ↑」绑的是同一份状态，
          两组一模一样的控件上下摆着。排序留在工具栏带（画板 bar-88 的 chip-0），这里只管搜哪些站点。
        -->
        <!-- 画板 hint 11/400 t4：把这一页的两条操作前提说清楚 -->
        <span class="pt-band__hint">⌘K 聚焦 · Enter 搜索 · 站点超时不阻塞其余结果</span>
      </div>
    </header>

    <!-- 手机顶栏的副标题（画板 09「按条目 · 长夜将尽 第 2 季」）；桌面这一页没有外壳页头 -->
    <Teleport v-if="isMobile && entry && entrySub" to="#pt-mhead-sub">{{ entrySub }}</Teleport>

    <EntrySearch
      v-if="entry"
      ref="entryView"
      :entry="entry"
      :text="searchKeyword"
      :merge="mergeSame"
      @push="onEntryPush"
      @watch="onEntryWatch"
      @season="onEntrySeason"
      @loaded="onEntryLoaded"
      @keyword="onEntryKeyword"
      @busy="entryBusy = $event" />

    <template v-else>
      <!--
        工具栏带 —— 画板 bar-88（40 高）。它是表格带的**兄弟**，不能套在 .pt-band--grid
        里面：套进去就变成表格内部的一行，和画板上那条独立的带不是一回事。
      -->
      <PtToolbar band>
        <!--
          画板 bar-88 的 seg：分类分段，档位写死成画板那五个，搜索前也在。
          各站分类名不统一，靠 bucketOf 的关键词映射归桶。
        -->
        <el-segmented
          v-model="activeCategory"
          class="pt-seg"
          :options="categoryOptions"
          :props="{ label: 'label', value: 'value' }" />

        <!--
          画板 chip-0「做种数 ↓」：排序。原来只能点表头排 —— 手机上是行卡、没有表头，
          等于没有排序入口，所以这枚 chip 不是装饰。
        -->
        <el-select
          v-model="sortBy"
          class="sc-chip-sel"
          size="small"
          data-testid="search-sort-select">
          <el-option
            v-for="o in SORT_OPTIONS"
            :key="o.value"
            :label="`排序: ${o.label}`"
            :value="o.value" />
        </el-select>
        <el-tooltip
          :content="orderDesc ? '当前降序，点一下改升序' : '当前升序，点一下改降序'"
          placement="top">
          <el-button
            class="sc-chip"
            :aria-label="orderDesc ? '改为升序' : '改为降序'"
            data-testid="search-order-toggle"
            @click="orderDesc = !orderDesc">
            <span>{{ orderDesc ? "↓" : "↑" }}</span>
          </el-button>
        </el-tooltip>

        <!-- 画板 chip-1「仅免费」 -->
        <el-button
          class="sc-chip"
          :type="freeOnly ? 'primary' : 'default'"
          :plain="freeOnly"
          :aria-pressed="freeOnly"
          @click="freeOnly = !freeOnly">
          <span>仅免费</span>
        </el-button>
        <!-- 按解析信息筛（同按条目搜索的左栏）：计数是其他组的筛选下还有几条 -->
        <el-popover placement="bottom-start" trigger="click" :width="280">
          <template #reference>
            <el-button
              class="sc-chip"
              :type="facetChosen > 0 ? 'primary' : 'default'"
              :plain="facetChosen > 0"
              data-testid="search-facets-btn">
              <PtIcon name="list-filter" :size="14" />
              <span>{{ facetChosen > 0 ? `筛选 · ${facetChosen}` : "筛选" }}</span>
            </el-button>
          </template>
          <div class="sc-facets">
            <p v-if="keywordFacets.length === 0" class="sc-facets__empty">
              搜了以后按分辨率、来源、制作组等筛选
            </p>
            <FacetChecklist :groups="keywordFacets" :sel="facetSel" @toggle="toggleKeywordFacet" />
            <el-button
              v-if="facetChosen > 0"
              link
              type="primary"
              size="small"
              @click="facetSel = {}">
              清空筛选
            </el-button>
          </div>
        </el-popover>

        <!-- 支持分类的站点各给一枚 chip（画板 chip 24 高），按钮上带已选条数 -->
        <template v-for="siteId in selectedSites" :key="siteId">
          <el-popover
            v-if="siteHasCategories(siteId)"
            placement="bottom-start"
            :width="400"
            trigger="click">
            <template #reference>
              <el-button
                size="small"
                :type="getSiteFilterCount(siteId) > 0 ? 'primary' : 'default'">
                <PtIcon name="list-filter" :size="14" />
                <span>{{ siteId }}</span>
                <span v-if="getSiteFilterCount(siteId) > 0" class="cats__n">
                  {{ getSiteFilterCount(siteId) }}
                </span>
              </el-button>
            </template>
            <div class="cat">
              <div class="cat__head">
                <span class="cat__title">
                  {{ getSiteCategoriesConfig(siteId)?.site_name || siteId }} 分类筛选
                </span>
                <el-button
                  v-if="getSiteFilterCount(siteId) > 0"
                  link
                  type="danger"
                  size="small"
                  @click="clearSiteCategoryFilters(siteId)">
                  <PtIcon name="x" :size="13" /><span>清除</span>
                </el-button>
              </div>
              <el-form label-position="top" class="pt-form">
                <el-form-item
                  v-for="category in siteFilterGroups(siteId)"
                  :key="category.key"
                  :label="category.name">
                  <el-select
                    :model-value="selectedCategoryFilters[siteId]?.[category.key]"
                    :placeholder="category.placeholder || '全部'"
                    clearable
                    style="width: 100%"
                    :aria-label="`${getSiteCategoriesConfig(siteId)?.site_name || siteId} ${category.name}`"
                    @update:model-value="updateSiteCategoryFilter(siteId, category.key, $event)">
                    <el-option
                      v-for="opt in category.options"
                      :key="opt.value"
                      :label="opt.name"
                      :value="opt.value" />
                  </el-select>
                  <p v-if="category.notes" class="cat__note">{{ category.notes }}</p>
                </el-form-item>
              </el-form>
            </div>
          </el-popover>
        </template>

        <template #right>
          <!-- 画板 bar-88 右端的 bi-columns-3 -->
          <el-tooltip content="列设置" placement="top">
            <span class="pt-tip-anchor">
              <el-popover placement="bottom-end" trigger="click" :width="170">
                <template #reference>
                  <button
                    type="button"
                    class="pt-band__iconbtn"
                    aria-label="列设置"
                    data-testid="search-cols-btn">
                    <PtIcon name="columns-3" :size="15" />
                  </button>
                </template>
                <div class="sc-cols">
                  <label v-for="c in OPTIONAL_SEARCH_COLS" :key="c.key" class="sc-cols__row">
                    <el-checkbox
                      :model-value="searchColShown(c.key)"
                      @change="toggleSearchCol(c.key)" />
                    <span>{{ c.label }}</span>
                  </label>
                </div>
              </el-popover>
            </span>
          </el-tooltip>

          <!-- 画板 bar-88 右端的 bi-refresh-cw：按当前条件重搜一次 -->
          <el-tooltip content="按当前条件重新搜索" placement="top">
            <button
              type="button"
              class="pt-band__iconbtn"
              :disabled="loading || !searchKeyword.trim()"
              aria-label="刷新"
              data-testid="search-refresh-btn"
              @click="doSearch">
              <PtIcon
                :name="loading ? 'loader-circle' : 'refresh-cw'"
                :size="15"
                :class="loading ? 'pt-spin' : undefined" />
            </button>
          </el-tooltip>

          <!-- 画板 note：这份结果有多全，比命中多少条更该先说 -->
          <span v-if="barNote" class="pt-band__note">{{ barNote }}</span>
          <el-tooltip content="丢掉服务端的搜索缓存，下次搜索重新请求各站点" placement="bottom">
            <button
              type="button"
              class="pt-band__iconbtn"
              aria-label="清除搜索缓存"
              @click="clearCache">
              <PtIcon name="rotate-ccw" :size="15" />
            </button>
          </el-tooltip>
        </template>
      </PtToolbar>

      <!-- 表格带：画板 grid 是全宽平铺的带，不是圆角描边卡片 -->
      <div
        v-loading="loading"
        class="pt-band--grid"
        element-loading-text="正在聚合多站点搜索结果...">
        <!--
          部分失败（§5 的 partial）：还有结果可看时不能用一整块状态图顶掉列表 ——
          那等于把已经拿到的数据也藏了。所以有结果时在结果上方挂这条提示，
          一条结果都没有时才让 partial 成为主状态（见下面的 PtDataState）。
        -->
        <div v-if="hasPartialBanner(filteredResults.length)" class="pt-note pt-note--warn partial">
          <PtIcon name="triangle-alert" :size="14" class="pt-note__icon" />
          <div class="partial__body">
            <p class="partial__t">
              {{ searchErrors.length }} 个站点没有返回结果，下面只是其余站点的命中
            </p>
            <p v-for="err in searchErrors" :key="err.site" class="partial__l">
              {{ err.site }}：{{ err.error }}
            </p>
          </div>
          <el-button size="small" :loading="loading" @click="doSearch">
            <PtIcon name="refresh-cw" :size="14" /><span>重试</span>
          </el-button>
        </div>

        <!--
          选中具体档位时，交代那些「站点根本没给分类」的行。默认它们被筛掉了（否则档位对
          Gazelle 那类站点等于没作用），所以必须在这里报出条数，并给一个请回来的开关 ——
          不说的话「站点命中 12 条」配一张少几行的表格就成了自相矛盾的画面。
        -->
        <div v-if="unknownNote" class="pt-note nocat">
          <PtIcon name="info" :size="14" class="pt-note__icon" />
          <span>{{ unknownNote }}</span>
          <el-button size="small" text @click="includeUnknown = !includeUnknown">
            {{ includeUnknown ? "只看有分类的" : "一并显示" }}
          </el-button>
        </div>

        <el-table
          v-if="!isMobile"
          ref="tableRef"
          :data="pagedTorrents"
          class="pt-grid"
          :default-sort="{ prop: 'sourceSite', order: 'ascending' }"
          @selection-change="handleSelectionChange"
          @sort-change="handleSortChange">
          <template #empty>
            <PtDataState :state="state" dense :title="stateTitle" :sub="stateSub">
              <!-- perm 不给重试：没权限点重试没有意义，只会让用户一直点 -->
              <template v-if="state === 'error' || state === 'partial'" #action>
                <el-button size="small" @click="doSearch">
                  <PtIcon name="refresh-cw" :size="14" /><span>重试</span>
                </el-button>
              </template>
            </PtDataState>
          </template>

          <el-table-column type="selection" width="45" align="center" :selectable="canSelect" />

          <el-table-column
            label="站点"
            prop="sourceSite"
            width="90"
            align="center"
            sortable="custom">
            <template #default="{ row }">
              <span class="pt-cell-site">{{ row.sourceSite }}</span>
            </template>
          </el-table-column>

          <!--
            列宽按 1440 展开侧栏时的主区（1176）排：以前九列加起来 1256，表格右边越出视口，
            「发布时间」被固定的操作列压住。标题列是弹性的，剩下的宽度都给它。
            上传 / 下载 / 完成三列不能再窄：76 时表头的排序箭头被挤到第二行。
          -->
          <el-table-column label="标题" min-width="296">
            <template #default="{ row }">
              <div class="ti">
                <el-tooltip :content="row.title" placement="top" :show-after="500">
                  <a v-if="row.url" :href="row.url" target="_blank" rel="noopener" class="ti__t">
                    {{ row.title }}
                  </a>
                  <span v-else class="ti__t ti__t--plain">{{ row.title }}</span>
                </el-tooltip>
                <p v-if="row.subtitle" class="ti__sub">{{ row.subtitle }}</p>
                <div v-if="row.promotionRatios || sortingTraffic" class="traffic-estimate">
                  {{ trafficEstimate(row) }}
                </div>
                <div
                  v-if="
                    row.block ||
                    row.category ||
                    isReadOnlyColaPT(row) ||
                    keywordHRLabel(row) ||
                    (row.tags && row.tags.length > 0) ||
                    parsedTags(row.meta).length > 0
                  "
                  class="ti__tags">
                  <PtStatusPill
                    v-if="isReadOnlyColaPT(row)"
                    tone="warn"
                    size="sm"
                    :title="COLAPT_READ_ONLY_TIP">
                    会话只读，不能下载或推送
                  </PtStatusPill>
                  <PtStatusPill
                    v-if="row.block"
                    tone="neutral"
                    size="sm"
                    :title="row.block.reason ? `不要这个种子：${row.block.reason}` : '不要这个种子'"
                    :data-testid="`ts-blocked-${rowKey(row)}`"
                    >已拉黑</PtStatusPill
                  >
                  <PtTag v-for="t in parsedTags(row.meta)" :key="`m-${t.label}`" :tone="t.tone">
                    {{ t.label }}
                  </PtTag>
                  <PtTag v-if="row.category">{{ row.category }}</PtTag>
                  <PtTag v-for="tag in row.tags || []" :key="tag">{{ tag }}</PtTag>
                  <PtStatusPill
                    v-if="keywordHRLabel(row)"
                    :tone="keywordHR(row) ? 'dang' : 'neutral'"
                    size="sm">
                    {{ keywordHRLabel(row) }}
                  </PtStatusPill>
                </div>
              </div>
            </template>
          </el-table-column>

          <el-table-column
            label="大小"
            prop="sizeBytes"
            width="95"
            align="center"
            sortable="custom"
            class-name="pt-cell-num"
            label-class-name="pt-cell-num">
            <template #default="{ row }">{{ formatSize(row.sizeBytes) }}</template>
          </el-table-column>

          <el-table-column label="优惠" :width="discountColumnWidth" align="center">
            <template #default="{ row }">
              <PtStatusPill :tone="discountTone(row)" size="sm">
                {{ getDiscountTag(row).text }}
              </PtStatusPill>
            </template>
          </el-table-column>

          <el-table-column
            v-if="searchColShown('up')"
            label="上传"
            prop="seeders"
            width="84"
            align="center"
            sortable="custom"
            class-name="pt-cell-num"
            label-class-name="pt-cell-num">
            <template #default="{ row }">
              <span class="peers peers--up">{{ row.seeders }}</span>
            </template>
          </el-table-column>

          <el-table-column
            v-if="searchColShown('down')"
            label="下载"
            prop="leechers"
            width="84"
            align="center"
            sortable="custom"
            class-name="pt-cell-num"
            label-class-name="pt-cell-num">
            <template #default="{ row }">
              <span class="peers peers--down">{{ row.leechers }}</span>
            </template>
          </el-table-column>

          <el-table-column
            v-if="searchColShown('done')"
            label="完成"
            prop="snatched"
            width="84"
            align="center"
            sortable="custom"
            class-name="pt-cell-num"
            label-class-name="pt-cell-num">
            <template #default="{ row }">{{ row.snatched }}</template>
          </el-table-column>

          <el-table-column
            v-if="searchColShown('published')"
            label="发布时间"
            prop="uploadedAt"
            width="136"
            sortable="custom"
            class-name="pt-cell-muted">
            <template #default="{ row }">
              <span class="ts">{{ formatTime(row.uploadedAt) }}</span>
            </template>
          </el-table-column>

          <!-- 画板 15 是 140 宽、四个图标；M2b 加了第五个「更多」（等免费、不要），放宽到 172 -->
          <el-table-column
            label="操作"
            width="172"
            align="center"
            fixed="right"
            class-name="pt-cell-act">
            <template #default="{ row }">
              <el-tooltip content="下载种子文件" placement="top">
                <span class="act">
                  <el-button
                    link
                    type="primary"
                    size="small"
                    aria-label="下载种子文件"
                    :disabled="!row.downloadUrl"
                    @click="downloadTorrent(row)">
                    <PtIcon name="download" :size="15" />
                  </el-button>
                </span>
              </el-tooltip>
              <el-tooltip content="复制下载链接" placement="top">
                <span class="act">
                  <el-button
                    link
                    type="primary"
                    size="small"
                    aria-label="复制下载链接"
                    :disabled="!row.downloadUrl && !row.magnetLink"
                    @click="copyDownloadLink(row)">
                    <PtIcon name="copy" :size="15" />
                  </el-button>
                </span>
              </el-tooltip>
              <el-tooltip
                :content="isReadOnlyColaPT(row) ? COLAPT_READ_ONLY_TIP : '推送到下载器'"
                placement="top">
                <el-button
                  link
                  type="primary"
                  size="small"
                  aria-label="推送到下载器"
                  :disabled="isReadOnlyColaPT(row)"
                  @click="openPushDialog(row)">
                  <PtIcon name="upload" :size="15" />
                </el-button>
              </el-tooltip>
              <el-tooltip content="追剧：从这个种子开始追这部剧" placement="top">
                <span class="act">
                  <el-button
                    link
                    type="primary"
                    size="small"
                    aria-label="追剧"
                    :loading="recognizing === rowKey(row)"
                    :data-testid="`ts-follow-${rowKey(row)}`"
                    @click="followShow(row)">
                    <PtIcon v-if="recognizing !== rowKey(row)" name="bookmark" :size="15" />
                  </el-button>
                </span>
              </el-tooltip>
              <!-- 更多：等免费（免费了才推）、不要（对所有条目拉黑） -->
              <el-dropdown
                trigger="click"
                @command="(c: 'watch' | 'block' | 'unblock') => onRowCommand(c, row)">
                <el-button
                  link
                  type="primary"
                  size="small"
                  aria-label="更多操作"
                  :data-testid="`ts-more-${rowKey(row)}`">
                  <PtIcon name="ellipsis" :size="15" />
                </el-button>
                <template #dropdown>
                  <el-dropdown-menu>
                    <el-dropdown-item
                      command="watch"
                      :disabled="!canWatch(row)"
                      :data-testid="`ts-watch-${rowKey(row)}`">
                      <PtIcon name="hourglass" :size="14" class="dd-ico" /><span>{{
                        canWatch(row) ? "等免费" : "等免费（这个站点读不了种子详情）"
                      }}</span>
                    </el-dropdown-item>
                    <el-dropdown-item
                      v-if="row.block"
                      command="unblock"
                      :data-testid="`ts-unblock-${rowKey(row)}`">
                      <PtIcon name="rotate-ccw" :size="14" class="dd-ico" /><span>移出黑名单</span>
                    </el-dropdown-item>
                    <el-dropdown-item
                      v-else
                      command="block"
                      :data-testid="`ts-block-${rowKey(row)}`">
                      <PtIcon name="eye-off" :size="14" class="dd-ico" /><span>不要</span>
                    </el-dropdown-item>
                  </el-dropdown-menu>
                </template>
              </el-dropdown>
            </template>
          </el-table-column>
        </el-table>

        <!--
          移动端行卡（§9：桌面表格一律降级成行卡，不做横向滚动表格）。
          这张表桌面有 10 列，手机上横着滚既看不到列头也和页面纵向滚动打架。
          卡上留的是判断一个种子够不够抢真正要看的：标题（+副标题）、站点/分类/大小/
          做种下载完成/发布时间与 H&R 来源、右上角优惠，底下三个操作。
          排序仍然走上面搜索条里的「排序 / 方向」，所以表头的 sortable 不算丢功能。
        -->
        <div v-else class="cards">
          <PtDataState
            v-if="!pagedTorrents.length"
            :state="state"
            :title="stateTitle"
            :sub="stateSub">
            <template v-if="state === 'error' || state === 'partial'" #action>
              <el-button size="small" @click="doSearch">
                <PtIcon name="refresh-cw" :size="14" /><span>重试</span>
              </el-button>
            </template>
          </PtDataState>

          <PtRowCard v-for="torrent in pagedTorrents" :key="rowKey(torrent)">
            <template #lead>
              <el-checkbox
                :model-value="isSelected(torrent)"
                :disabled="!canSelect(torrent)"
                :aria-label="`选择 ${torrent.title}`"
                @update:model-value="toggleSelect(torrent)" />
            </template>

            <template #title>
              <a
                v-if="torrent.url"
                :href="torrent.url"
                target="_blank"
                rel="noopener"
                class="card-link">
                {{ torrent.title }}
              </a>
              <template v-else>{{ torrent.title }}</template>
            </template>

            <template #meta>
              <span v-if="torrent.subtitle" class="card-sub">{{ torrent.subtitle }}</span>
              <PtTag>{{ torrent.sourceSite }}</PtTag>
              <PtStatusPill
                v-if="isReadOnlyColaPT(torrent)"
                tone="warn"
                size="sm"
                :title="COLAPT_READ_ONLY_TIP">
                会话只读，不能下载或推送
              </PtStatusPill>
              <PtStatusPill
                v-if="keywordHRLabel(torrent)"
                :tone="keywordHR(torrent) ? 'dang' : 'neutral'"
                size="sm">
                {{ keywordHRLabel(torrent) }}
              </PtStatusPill>
              <PtTag v-for="t in parsedTags(torrent.meta)" :key="`m-${t.label}`" :tone="t.tone">
                {{ t.label }}
              </PtTag>
              <PtTag v-if="torrent.category">{{ torrent.category }}</PtTag>
              <span>{{ formatSize(torrent.sizeBytes) }}</span>
              <span v-if="torrent.promotionRatios || sortingTraffic" class="traffic-estimate">{{
                trafficEstimate(torrent)
              }}</span>
              <span class="card-peers">
                <span class="peers peers--up">做种 {{ torrent.seeders }}</span>
                <span class="peers peers--down">下载 {{ torrent.leechers }}</span>
                <span>完成 {{ torrent.snatched }}</span>
              </span>
              <span>
                <PtIcon name="clock" :size="11" />
                {{ formatTime(torrent.uploadedAt) }}
              </span>
            </template>

            <template #status>
              <span class="card-status">
                <PtStatusPill :tone="discountTone(torrent)" size="sm">
                  {{ getDiscountTag(torrent).text }}
                </PtStatusPill>
                <PtStatusPill v-if="torrent.block" tone="neutral" size="sm">已拉黑</PtStatusPill>
              </span>
            </template>

            <template #actions>
              <el-button
                size="small"
                :disabled="!torrent.downloadUrl"
                @click="downloadTorrent(torrent)">
                <PtIcon name="download" :size="14" /><span>下载</span>
              </el-button>
              <el-button
                size="small"
                :disabled="!torrent.downloadUrl && !torrent.magnetLink"
                @click="copyDownloadLink(torrent)">
                <PtIcon name="copy" :size="14" /><span>复制</span>
              </el-button>
              <el-button
                type="primary"
                size="small"
                :disabled="isReadOnlyColaPT(torrent)"
                @click="openPushDialog(torrent)">
                <PtIcon name="upload" :size="14" /><span>推送</span>
              </el-button>
              <el-button
                size="small"
                :loading="recognizing === rowKey(torrent)"
                @click="followShow(torrent)">
                <PtIcon v-if="recognizing !== rowKey(torrent)" name="bookmark" :size="14" /><span
                  >追剧</span
                >
              </el-button>
              <el-dropdown
                class="card-more"
                trigger="click"
                @command="(c: 'watch' | 'block' | 'unblock') => onRowCommand(c, torrent)">
                <el-button size="small">
                  <PtIcon name="ellipsis" :size="14" /><span>更多</span>
                </el-button>
                <template #dropdown>
                  <el-dropdown-menu>
                    <el-dropdown-item command="watch" :disabled="!canWatch(torrent)">
                      <PtIcon name="hourglass" :size="14" class="dd-ico" /><span>{{
                        canWatch(torrent) ? "等免费" : "等免费（这个站点读不了种子详情）"
                      }}</span>
                    </el-dropdown-item>
                    <el-dropdown-item v-if="torrent.block" command="unblock">
                      <PtIcon name="rotate-ccw" :size="14" class="dd-ico" /><span>移出黑名单</span>
                    </el-dropdown-item>
                    <el-dropdown-item v-else command="block">
                      <PtIcon name="eye-off" :size="14" class="dd-ico" /><span>不要</span>
                    </el-dropdown-item>
                  </el-dropdown-menu>
                </template>
              </el-dropdown>
            </template>
          </PtRowCard>
        </div>
      </div>

      <!--
        画板 gfoot 34：左说明 + 右分页。板 15 的带序是 grid 128..430 → gfoot 430..464
        → selband 464..508，所以页脚在多选带之前，和任务列表页正好相反。
      -->
      <div v-if="filteredResults.length > 0" class="pt-band--foot">
        <span>{{ footNote }}</span>
        <span class="pt-band__spacer" />
        <el-pagination
          v-model:current-page="currentPage"
          v-model:page-size="pageSize"
          class="pt-pager"
          :page-sizes="pageSizeOptions"
          :total="filteredResults.length"
          layout="sizes, prev, pager, next, jumper"
          @current-change="handlePageChange"
          @size-change="handleSizeChange" />
      </div>

      <!-- 画板 selband 44（cyan@0.06）：批量操作从原来的面板头部挪到这条带上 -->
      <div v-if="selectedTorrents.length > 0" class="pt-band--sel">
        <PtIcon name="square-check" :size="15" />
        <span>已选 {{ selectedTorrents.length }} 个种子</span>
        <span class="pt-band__spacer" />
        <el-button :loading="batchDownloading" @click="batchDownloadTorrents">
          <PtIcon v-if="!batchDownloading" name="file-down" :size="15" /><span>打包下载</span>
        </el-button>
        <el-button
          :disabled="!canBatchWatch"
          data-testid="batch-watch-open"
          :title="canBatchWatch ? '' : '选中的种子所在的站点都不能等免费'"
          @click="batchWatchOpen = true">
          <PtIcon name="hourglass" :size="15" /><span>批量等免费</span>
        </el-button>
        <el-button type="primary" @click="openBatchPushDialog">
          <PtIcon name="upload" :size="15" /><span>批量推送</span>
        </el-button>
        <el-button link @click="clearSelection">取消选择</el-button>
      </div>

      <!--
        画板 p-sites 344,524：各站点的命中数属于表格下方的分析卡片，
        不是工具栏上的一排 chip —— 站点一多，那排 chip 会把 40 高的带挤爆。
      -->
      <!--
        画板 15 的分析卡：p-sites 548（站点命中）/ p-alt 516（没返回的站点）两栏
        + p-hist 1080（搜索历史）通栏。三张都用已经在手的数据，不额外请求。
      -->
      <div v-if="hasResultCards" class="pt-cards pt-cards--2">
        <PtPanel
          title="站点命中"
          icon="layers"
          :count="`${Object.keys(siteResultCounts).length} 个站点`">
          <PtBreakdown :rows="siteHitRows" :total="totalResults" :foot="siteHitFoot" />
        </PtPanel>

        <PtPanel
          v-if="Object.keys(siteResultCounts).length > 0"
          title="没返回的站点"
          icon="signal"
          :count="searchErrors.length > 0 ? `${searchErrors.length} 个` : '全部返回'">
          <PtBreakdown
            v-if="searchErrors.length > 0"
            :rows="failedSiteRows"
            foot="这些站点超时或报错，结果里不含它们的种子；重搜一次通常就能补上。" />
          <p v-else class="search-ok">这次问到的站点全都返回了结果。</p>
        </PtPanel>

        <PtPanel
          v-if="searchHistory.length > 0"
          class="pt-cards__full"
          title="搜索历史"
          icon="history"
          :count="`${searchHistory.length} 条`"
          action="清空"
          @action="clearHistory">
          <ul class="hist">
            <li v-for="item in searchHistory" :key="item.keyword" class="hist__row">
              <el-button link type="primary" @click="replaySearch(item.keyword)">
                {{ item.keyword }}
              </el-button>
              <span class="hist__meta">
                命中 {{ item.hits }} 条 · 耗时 {{ item.ms }} ms ·
                {{ new Date(item.at).toLocaleString("zh-CN", { hour12: false }) }}
              </span>
            </li>
          </ul>
          <p class="hist__foot">
            只记关键词与战果，不存结果本体 —— 一次多站点搜索的条目太多，塞不进本地存储。
          </p>
        </PtPanel>

        <!-- 「保存搜索」存下来的条件组，点一下恢复条件并重搜 -->
        <PtPanel
          v-if="savedSearches.length > 0"
          class="pt-cards__full"
          title="已保存的搜索"
          icon="bookmark"
          :count="`${savedSearches.length} 组`">
          <ul class="hist">
            <li v-for="item in savedSearches" :key="item.name" class="hist__row">
              <el-button link type="primary" @click="applySaved(item)">{{ item.name }}</el-button>
              <span class="hist__meta">
                {{ item.sites.length > 0 ? `${item.sites.length} 个站点` : "全部站点" }} ·
                {{ categoryLabel(item.category) }}{{ item.freeOnly ? " · 仅免费" : ""
                }}{{ item.section === "adult" ? " · M-Team 成人区" : "" }}
              </span>
              <el-button
                link
                type="danger"
                :aria-label="`删除已保存的搜索「${item.name}」`"
                @click="removeSaved(item.name)">
                <PtIcon name="x" :size="13" />
              </el-button>
            </li>
          </ul>
          <p class="hist__foot">
            存的是搜索条件（关键词、站点、排序、分类、仅免费、M-Team 分区、分类筛选），不含结果。
          </p>
        </PtPanel>
      </div>
    </template>

    <!-- 一键追剧：认出的剧集与季预先填好，带着选中的种子 -->
    <SubscribeDialog
      v-model="followDialog"
      :target="followTarget"
      :candidates="followCandidates"
      :from-torrent="followTorrent"
      :season="followSeason" />

    <!-- 单个推送对话框 -->
    <el-dialog
      v-model="pushDialogVisible"
      class="pt-dialog"
      title="推送到下载器"
      width="560px"
      align-center>
      <!-- 等免费模式换标题；标题仍是「推送到下载器」这一个弹窗（画板 40 的 05） -->
      <template v-if="pushMode === 'watch'" #header="{ titleId, titleClass }">
        <span :id="titleId" :class="titleClass" role="heading" aria-level="2">等免费再下载</span>
      </template>
      <el-form :model="pushForm" label-position="top" class="pt-form">
        <div v-if="pushMode === 'watch'" class="pt-note" data-testid="watch-note">
          <PtIcon name="hourglass" :size="14" class="pt-note__icon" />
          <span>
            每 5
            分钟看一次这个种子的优惠，免费了（离免费结束还多于「免费期结束前提前处理」的分钟数）就推送到下面的下载器，
            免费结束时没下完会暂停；到期还没免费就不再等。
          </span>
        </div>
        <div class="field-head">种子</div>
        <p class="push-title">{{ currentPushTorrent?.title }}</p>
        <div class="push-meta">
          <PtTag>{{ currentPushTorrent?.sourceSite }}</PtTag>
          <span>{{ formatSize(currentPushTorrent?.sizeBytes || 0) }}</span>
        </div>

        <div class="field-head">推送目标</div>
        <el-form-item v-if="pushMode === 'watch'" label="下载器" required>
          <el-select
            v-model="watchForm.downloaderId"
            placeholder="选择下载器"
            style="width: 100%"
            data-testid="watch-downloader">
            <el-option
              v-for="d in downloaders.filter((d) => d.enabled)"
              :key="d.id"
              :label="`${d.name} (${d.type})${d.is_default ? ' [默认]' : ''}`"
              :value="d.id!" />
          </el-select>
        </el-form-item>
        <el-form-item v-else label="下载器" required>
          <el-select
            v-model="pushForm.downloaderIds"
            multiple
            placeholder="选择下载器"
            style="width: 100%">
            <el-option
              v-for="d in downloaders.filter((d) => d.enabled)"
              :key="d.id"
              :label="`${d.name} (${d.type})${d.is_default ? ' [默认]' : ''}`"
              :value="d.id!" />
          </el-select>
        </el-form-item>
        <el-form-item label="保存路径">
          <DownloaderPathInput
            v-model="pushForm.savePath"
            :downloader-ids="pushTargetIds"
            placeholder="使用默认路径"
            data-testid="push-save-path" />
        </el-form-item>
        <el-form-item v-if="pushMedia && pushMode === 'push'" label="按条目建子目录">
          <span class="sw"
            ><el-switch
              v-model="pushForm.itemSubdir"
              data-testid="push-item-subdir"
              @change="subdirTouched = true"
          /></span>
          <div class="field-tip">
            保存路径（没填时是每台下载器的默认保存路径）下按订阅设置里的子目录名「{{
              subdirTemplate
            }}」建一级子目录
          </div>
        </el-form-item>
        <div class="field-row">
          <el-form-item label="分类">
            <el-input v-model="pushForm.category" placeholder="可选" />
          </el-form-item>
          <el-form-item label="标签">
            <el-input v-model="pushForm.tags" placeholder="多个标签用逗号分隔" />
          </el-form-item>
        </div>
        <el-form-item v-if="pushMode === 'watch'" label="等多久">
          <span class="watch-days">
            <el-input-number
              v-model="watchForm.days"
              :min="1"
              :max="watchMaxDays"
              :step="1"
              step-strictly
              controls-position="right"
              data-testid="watch-days" />
            <span>天</span>
          </span>
          <div class="field-tip">
            1–{{ watchMaxDays }}
            天；在「等免费」页可以改到期时间或取消，最长天数在那里的「设置」里改
          </div>
        </el-form-item>
        <el-form-item v-else label="添加后立即开始">
          <span class="sw"><el-switch v-model="pushForm.autoStart" /></span>
          <div class="field-tip">关掉则种子以暂停状态入队，适合先排队再统一开始</div>
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="pushDialogVisible = false">取消</el-button>
        <el-button
          v-if="pushMode === 'watch'"
          type="primary"
          :loading="pushLoading"
          data-testid="watch-confirm"
          @click="doWatch"
          >开始等</el-button
        >
        <el-button v-else type="primary" :loading="pushLoading" @click="doPush">推送</el-button>
      </template>
    </el-dialog>

    <!-- 关键字搜索里的「不要」：对所有条目 -->
    <PushReseedDialog
      v-model="reseedOpen"
      :found="reseedFound"
      :torrent-title="currentPushTorrent?.title ?? ''"
      :selected-ids="pushForm.downloaderIds"
      :busy="pushLoading"
      @choose="onReseedChoice" />

    <BlockDialog
      v-model="blockOpen"
      :torrent-title="blockRow?.title ?? ''"
      :sites="blockRow ? [blockRow.sourceSite] : []"
      scope="对所有条目生效：哪个订阅都不再选它，关键字搜索里标成已拉黑。"
      :busy="blockBusy"
      @confirm="confirmBlock" />

    <FreeWatchSearchEditor v-model="searchSubOpen" :prefill="searchSubInit" />

    <BatchWatchDialog
      v-model="batchWatchOpen"
      :torrents="selectedTorrents"
      :downloaders="downloaders"
      :watch-sites="watchSites"
      :max-days="watchMaxDays"
      :default-days="watchDefaultDays"
      @done="clearSelection" />

    <!-- 批量推送对话框 -->
    <el-dialog
      v-model="batchPushDialogVisible"
      class="pt-dialog"
      title="批量推送到下载器"
      width="560px"
      align-center>
      <el-form :model="pushForm" label-position="top" class="pt-form">
        <div class="pt-note pt-note--warn">
          <PtIcon name="triangle-alert" :size="14" class="pt-note__icon" />
          <span>
            将按以下设置推送选中的 <strong>{{ selectedTorrents.length }}</strong> 个种子。
            批量推送不检查是否免费，也不会在免费期结束时自动暂停，继续下载可能计入下载量。
            如需到期暂停，请在支持的站点使用「批量等免费」。
          </span>
        </div>

        <div class="field-head">推送目标</div>
        <el-form-item label="下载器" required>
          <el-select
            v-model="pushForm.downloaderIds"
            multiple
            placeholder="选择下载器"
            style="width: 100%">
            <el-option
              v-for="d in downloaders.filter((d) => d.enabled)"
              :key="d.id"
              :label="`${d.name} (${d.type})${d.is_default ? ' [默认]' : ''}`"
              :value="d.id!" />
          </el-select>
        </el-form-item>
        <el-form-item label="保存路径">
          <DownloaderPathInput
            v-model="pushForm.savePath"
            :downloader-ids="pushForm.downloaderIds"
            placeholder="使用默认路径"
            data-testid="push-save-path" />
        </el-form-item>
        <div class="field-row">
          <el-form-item label="分类">
            <el-input v-model="pushForm.category" placeholder="可选" />
          </el-form-item>
          <el-form-item label="标签">
            <el-input v-model="pushForm.tags" placeholder="多个标签用逗号分隔" />
          </el-form-item>
        </div>
        <el-form-item label="添加后立即开始">
          <span class="sw"><el-switch v-model="pushForm.autoStart" /></span>
          <div class="field-tip">关掉则种子以暂停状态入队，适合先排队再统一开始</div>
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="batchPushDialogVisible = false">取消</el-button>
        <el-button type="primary" :loading="pushLoading" @click="doBatchPush">批量推送</el-button>
      </template>
    </el-dialog>
  </div>
</template>

<style scoped>
/*
 * 画板主区是一串全宽横向带（工具栏 40 → 表格 → 页脚带 34 → 多选带 44 → 分析卡片），
 * 带与带之间没有间距，所以这里不给 gap；需要内缩的东西（提示条、卡片、移动端行卡）
 * 自己带 16 的留白。
 */
.search-page {
  display: flex;
  flex-direction: column;
}

/*
 * 页头下排的站点筛选（画板 facet 是 24 高）。高度与底色由 atoms.css 的
 * `.pt-band__row--facet` 统管，这里只定宽度：站点是多选，收窄了会只剩一个 +N。
 */
.tb__ctl {
  flex: 0 0 auto;
}

.tb__ctl--sites {
  width: 208px;
}

/* M-Team 分区：两个选项，放得下「M-Team 成人区」就够 */
.tb__ctl--section {
  width: 150px;
}

.site-head {
  display: flex;
  gap: var(--pt-space-2);
  align-items: center;
  justify-content: space-between;
  padding: 0 var(--pt-space-2);
}

.site-head__hint {
  font-size: var(--pt-fz-label);
  color: var(--pt-t3);
}

.site-opt {
  display: flex;
  gap: var(--pt-space-2);
  align-items: center;
  justify-content: space-between;
}

/* 筛选按钮上的计数：原来用 el-badge 悬在角上，会被相邻按钮压住 */
.cats__n {
  padding: 0 5px;
  margin-left: 2px;
  font-size: 10px;
  font-weight: 600;
  line-height: 15px;
  color: var(--pt-p);
  background: var(--pt-p-soft);
  border-radius: 999px;
}

.cat {
  display: flex;
  flex-direction: column;
  gap: var(--pt-space-2);
}

.cat__head {
  display: flex;
  align-items: center;
  justify-content: space-between;
}

.cat__title {
  font-size: var(--pt-fz-sm);
  font-weight: 600;
  color: var(--pt-t1);
}

/* 选择框下面的说明（如「显示断种/活种」不选时按站点设置） */
.cat__note {
  margin: 4px 0 0;
  font-size: var(--pt-fz-label);
  line-height: 1.4;
  color: var(--pt-t3);
}

/* 画板 ha-0：页头那枚 32×32 的历史图标钮（disabled 时 tooltip 需要一个能接事件的宿主） */
.hsearch__ico-host {
  display: inline-flex;
}

.hsearch__ico {
  width: 32px;
  height: 32px;
}

/* 画板 chip-1「仅免费」：工具栏里的 24 高 chip */
.sc-chip-sel {
  flex: 0 0 auto;
  width: 148px;
}

.sc-chip-sel :deep(.el-select__wrapper) {
  min-height: 24px;
  padding: 0 8px;
  font-size: var(--pt-fz-label);
}

.sc-cols {
  display: flex;
  flex-direction: column;
  gap: 6px;
}

.sc-cols__row {
  display: flex;
  gap: var(--pt-space-2);
  align-items: center;
  font-size: var(--pt-fz-sm);
  cursor: pointer;
}

.sc-chip {
  height: 24px;
  padding: 0 10px;
  margin: 0;
  font-size: var(--pt-fz-label);
}

/* 搜索历史卡：一行「关键词按钮 + 战果」，关键词可点，点了就再搜一次 */
.hist {
  display: flex;
  flex-direction: column;
  gap: var(--pt-space-2);
  margin: 0;
  padding: 0;
  list-style: none;
}

.hist__row {
  display: flex;
  flex-wrap: wrap;
  gap: var(--pt-space-2) var(--pt-space-3);
  align-items: baseline;
}

.hist__row :deep(.el-button) {
  height: auto;
  padding: 0;
  font-size: var(--pt-fz-sm);
  font-weight: 500;
}

.hist__meta {
  font-size: var(--pt-fz-label);
  color: var(--pt-t3);
}

.hist__foot {
  margin: var(--pt-space-3) 0 0;
  font-size: var(--pt-fz-foot);
  line-height: 1.5;
  color: var(--pt-t3);
}

.search-ok {
  margin: 0;
  font-size: var(--pt-fz-sm);
  color: var(--pt-t2);
}

/* 部分失败提示条：.pt-note 自带色条和底色，这里只补带内的留白与右侧按钮 */
.partial {
  align-items: flex-start;
  margin: var(--pt-space-3) var(--pt-pad);
}

.partial__body {
  flex: 1;
  min-width: 0;
}

.partial__t {
  margin: 0;
  font-weight: 500;
  color: var(--pt-t1);
}

.partial__l {
  margin: 2px 0 0;
  font-size: var(--pt-fz-label);
  color: var(--pt-t3);
  overflow-wrap: anywhere;
}

/* 无分类提示条：与部分失败条同一套留白，落在表格带内 */
.nocat {
  align-items: flex-start;
  margin: var(--pt-space-3) var(--pt-pad);
}

/* 标题列是这张表的重心：标题一行、副标题一行、标签一行，其余列都只放一个数 */
.ti {
  display: flex;
  flex-direction: column;
  gap: 4px;
  padding: 2px 0;
}

.ti__t {
  font-size: var(--pt-fz-body);
  font-weight: 500;
  color: var(--pt-p);
  text-decoration: none;
  overflow-wrap: anywhere;
}

.ti__t:hover {
  text-decoration: underline;
}

.ti__t--plain {
  color: var(--pt-t1);
}

.traffic-estimate {
  font-size: var(--pt-fz-label);
  font-variant-numeric: tabular-nums;
  overflow-wrap: anywhere;
}

.ti__sub {
  margin: 0;
  font-size: var(--pt-fz-label);
  line-height: var(--pt-lh-body);
  color: var(--pt-t3);
}

.ti__tags {
  display: flex;
  flex-wrap: wrap;
  gap: 4px;
  align-items: center;
}

/* 做种/下载两列上色：一眼看出这个种子是好抢还是难抢 */
.peers {
  font-weight: 600;
}

.peers--up {
  color: var(--pt-ok);
}

.peers--down {
  color: var(--pt-warn);
}

.ts {
  font-size: var(--pt-fz-sm);
  font-variant-numeric: tabular-nums;
}

/* el-tooltip 要一个能接事件的宿主，disabled 的按钮自己不派发 mouseenter */
.act,
.sw {
  display: inline-flex;
}

.push-title {
  margin: 0 0 var(--pt-space-2);
  font-size: var(--pt-fz-sm);
  line-height: var(--pt-lh-body);
  color: var(--pt-t1);
  overflow-wrap: anywhere;
}

.watch-days {
  display: inline-flex;
  gap: var(--pt-space-2);
  align-items: center;
  font-size: var(--pt-fz-sm);
  color: var(--pt-t2);
}

/* 下拉项的图标与文字间距。菜单被 teleport 到 body，但 scoped 是属性选择器，照样生效 */
.dd-ico {
  margin-right: 6px;
}

/* 行卡里的「更多」：el-dropdown 自己包了一层，照 PtRowCard 直接塞的按钮那样等分（flex 1、最小 96、高 44） */
.card-more {
  flex: 1;
  min-width: 96px;
}

.card-more :deep(.el-button) {
  width: 100%;
  min-height: var(--pt-m-touch);
}

.push-meta {
  display: flex;
  gap: var(--pt-space-2);
  align-items: center;
  font-size: var(--pt-fz-label);
  color: var(--pt-t3);
}

/* 移动端行卡列表：表格带是贴边的，行卡这一支自己留 16 内边距（同样板 .cards） */
.cards {
  display: flex;
  flex-direction: column;
  gap: var(--pt-space-2);
  padding: var(--pt-pad) 0;
}

.card-link {
  color: var(--pt-p);
  text-decoration: none;
}

/* 副标题独占 meta 的第一行，别和站点、大小挤在一起 */
.card-sub {
  flex: 0 0 100%;
  overflow-wrap: anywhere;
}

/* 做种/下载/完成三个数算一组，不占三个 meta 位；
   组内间距靠 margin 而不是覆写 gap —— gap 是 PtRowCard 给每个 meta 子项定的 */
.card-peers span + span {
  margin-left: 4px;
}

/* 优惠和拉黑状态在右上角，较长的 H&R 来源与站点一起显示 */
.card-status {
  display: inline-flex;
  flex-direction: column;
  gap: 4px;
  align-items: flex-end;
}

@media (max-width: 768px) {
  /* 页头带在手机上照样在（它是页面自己的，不是被外壳藏掉的那条），只是要换行 */
  .tb__ctl--sites {
    width: 140px;
  }
}
/*
 * 查询框外面这一层：候选下拉挂在它下面，宽度跟输入框（关键字模式 720，按条目 640，画板 05、06）。
 */
.es-q {
  position: relative;
  flex: 1 1 auto;
  min-width: 0;
  max-width: 720px;
}

.es-q .el-input {
  max-width: none;
}

.es-q.is-entry {
  max-width: 640px;
}

.es-q__drop {
  position: absolute;
  top: calc(100% + 4px);
  right: 0;
  left: 0;
  z-index: 30;
}

/* 按条目搜：带只有一排，64 高（13 + 38 + 12 + 1px 下沿），顶在内容区最上面不动 */
.pt-band--head.is-entry {
  position: sticky;
  top: 0;
  z-index: 20;
  padding: 13px var(--pt-pad) 12px;
}

/* 条目标记：主色 10% 底、r4、26 高；小海报 14×20、字 12/500 主色、右边 x */
.es-token {
  display: inline-flex;
  gap: 6px;
  align-items: center;
  height: 26px;
  max-width: 260px;
  padding: 0 4px;
  margin-left: 6px;
  color: var(--pt-p);
  background: var(--pt-p-soft);
  border-radius: var(--pt-r-sm);
}

.es-token__label {
  overflow: hidden;
  font-size: var(--pt-fz-sm);
  font-weight: 500;
  line-height: 1;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.es-token__x {
  display: inline-flex;
  flex: 0 0 auto;
  align-items: center;
  justify-content: center;
  width: 16px;
  height: 16px;
  padding: 0;
  color: inherit;
  cursor: pointer;
  background: transparent;
  border: 0;
  border-radius: var(--pt-r-sm);
}

.es-token__x:hover {
  background: var(--pt-p-soft-strong);
}

.es-merge {
  display: inline-flex;
  flex: 0 0 auto;
  gap: 8px;
  align-items: center;
  font-size: var(--pt-fz-sm);
  color: var(--pt-t2);
  cursor: pointer;
}

/* 关键字搜索的「筛选」浮层 */
.sc-facets {
  display: flex;
  flex-direction: column;
  gap: 8px;
  max-height: 60vh;
  overflow-y: auto;
}

.sc-facets__empty {
  margin: 0;
  font-size: var(--pt-fz-sm);
  color: var(--pt-t3);
}

@media (max-width: 768px) {
  .es-q,
  .es-q.is-entry {
    max-width: none;
  }

  /*
   * 画板 09：输入框直接放在灰底上（16,64 343×44、r8），没有白底的带；左右与顶上的空白是外壳内容列给的
   * （顶栏 52 + 12）。手机上不贴顶：带是透明的，贴顶以后下面的卡会从输入框后面透出来
   */
  .pt-band--head.is-entry {
    position: static;
    padding: 0;
    background: transparent;
    border-bottom: 0;
  }

  /* el-input 的根节点带着本组件的 scoped 标记，里面的 __wrapper 没有，要用 :deep */
  .pt-band--head.is-entry .pt-band__row--query .el-input {
    --el-component-size: 44px;

    height: 44px;
  }

  .pt-band--head.is-entry .pt-band__row--query :deep(.el-input__wrapper) {
    height: 44px;
    min-height: 44px;
    border-radius: var(--pt-r-lg);
  }
}
</style>
