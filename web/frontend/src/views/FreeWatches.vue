<script setup lang="ts">
/*
 * 等免费（媒体中心 M2b）：搜索结果里点了「等免费」的种子。后台按设置里的复查间隔看在等的种子的优惠，免费了（离免费结束还多于
 * 免费期结束前提前处理的分钟数）就推送到记下的下载器；到期还没免费就不再等。这一页能看每条在等的情况，取消，改到期时间。
 * #935 P2 起分三个标签：列表（真分页、按来源与站点筛、最近读到的优惠）、统计（转化与各站点的请求用量）、设置；
 * #935 P3 在列表后加「搜索订阅」：定时在一个站点上搜、命中的登记成等免费。
 * 画板没有这一页，沿用下载组列表页的样式：页头 + 筛选 + 表格，手机是行卡。
 */
import {
  type DownloaderSetting,
  downloadersApi,
  type FreeWatch,
  freeWatchApi,
  type FreeWatchSearch,
  freeWatchSearchApi,
  type FreeWatchSettings as Settings,
  type FreeWatchSource,
  type FreeWatchStatus,
} from "@/api";
import FreeWatchSearchList from "@/components/freewatch/FreeWatchSearchList.vue";
import FreeWatchSettings from "@/components/freewatch/FreeWatchSettings.vue";
import FreeWatchStats from "@/components/freewatch/FreeWatchStats.vue";
import PtIcon from "@/components/PtIcon";
import PtDataState from "@/components/ui/PtDataState.vue";
import PtHeadSub from "@/components/ui/PtHeadSub.vue";
import PtPanel from "@/components/ui/PtPanel.vue";
import PtRowCard from "@/components/ui/PtRowCard.vue";
import PtStatusPill from "@/components/ui/PtStatusPill.vue";
import PtToolbar from "@/components/ui/PtToolbar.vue";
import { useDataState } from "@/composables/useDataState";
import { useIsMobile } from "@/composables/useIsMobile";
import { formatBytes, formatShortDateTime } from "@/utils/format";
import {
  checkText,
  discountText,
  endReasonLabel,
  expiryDisabled,
  expiryProblem,
  FREE_WATCH_FILTERS,
  FREE_WATCH_SOURCES,
  filterLabel,
  freeWatchHeadText,
  freeWatchStatus,
  MAX_DAYS,
  remainingText,
  sourceLabel,
} from "@/utils/freeWatch";
import { recordHRLabel } from "@/utils/hr";
import { ElMessage, ElMessageBox } from "element-plus";
import { computed, onBeforeUnmount, onMounted, ref, watch } from "vue";
import { useRoute, useRouter } from "vue-router";

const isMobile = useIsMobile();
const route = useRoute();
const router = useRouter();
const errText = (e: unknown, fallback: string) => (e as Error)?.message || fallback;

type Tab = "list" | "searches" | "stats" | "settings";
const TABS: { label: string; value: Tab }[] = [
  { label: "列表", value: "list" },
  { label: "搜索订阅", value: "searches" },
  { label: "统计", value: "stats" },
  { label: "设置", value: "settings" },
];
const tabOf = (v: unknown): Tab => (TABS.some((t) => t.value === v) ? (v as Tab) : "list");
/** 选中的标签放在路由的 ?tab= 上，刷新、分享链接都还在这一页 */
const tab = ref<Tab>(tabOf(route.query.tab));
watch(tab, (t) => {
  if (t === "list") void loadSearchNames();
  if (tabOf(route.query.tab) === t) return;
  void router.replace({ query: { ...route.query, tab: t === "list" ? undefined : t } });
});
watch(
  () => route.query.tab,
  (v) => (tab.value = tabOf(v)),
);

// ---- 设置（页头那一句、改到期的上限都按它） ----
const settings = ref<Settings | null>(null);
const maxDays = computed(() => settings.value?.max_days ?? MAX_DAYS);
/** 工具条上「在等 N 条」：跟着列表刷新（取消一条以后马上变），列表还没读出来时用设置里的 */
const listLoaded = ref(false);
const watchingNow = computed(() =>
  listLoaded.value ? (counts.value.watching ?? 0) : (settings.value?.watching ?? 0),
);
async function loadSettings() {
  try {
    settings.value = await freeWatchApi.settings();
  } catch {
    settings.value = null;
  }
}

// ---- 列表 ----
const PAGE_SIZES = [20, 50, 100, 200];
const status = ref<"" | FreeWatchStatus>("");
const source = ref<"" | FreeWatchSource>("");
/** 只列这条搜索订阅登记的（从「搜索订阅」点「在等 N」过来）；0 是不按订阅筛 */
const searchId = ref(0);
const site = ref("");
const keyword = ref("");
const page = ref(1);
const pageSize = ref(50);
const items = ref<FreeWatch[]>([]);
const total = ref(0);
const counts = ref<Partial<Record<FreeWatchStatus, number>>>({});
const sites = ref<string[]>([]);
const downloaders = ref<DownloaderSetting[]>([]);
const ds = useDataState({
  filtered: () =>
    Boolean(status.value || source.value || searchId.value || site.value || keyword.value.trim()),
});

async function load() {
  const pending = ds.run(() =>
    freeWatchApi.list({
      page: page.value,
      page_size: pageSize.value,
      status: status.value || undefined,
      source: source.value || undefined,
      search_id: searchId.value || undefined,
      site: site.value || undefined,
      q: keyword.value.trim() || undefined,
    }),
  );
  const got = await pending;
  if (ds.isStale(pending) || !got) return;
  items.value = got.items ?? [];
  total.value = got.total ?? 0;
  counts.value = got.counts ?? {};
  listLoaded.value = true;
  // 删掉、筛掉以后这一页空了：退回最后一页
  const last = Math.max(1, Math.ceil(total.value / pageSize.value));
  if (page.value > last) {
    page.value = last;
    void load();
  }
}

/** 换了筛选：回到第一页 */
function refilter() {
  page.value = 1;
  void load();
}

let typing: ReturnType<typeof setTimeout> | undefined;
function onKeyword() {
  clearTimeout(typing);
  typing = setTimeout(refilter, 300);
}

async function loadDownloaders() {
  try {
    downloaders.value = await downloadersApi.list();
  } catch {
    downloaders.value = [];
  }
}

async function loadSites() {
  try {
    sites.value = (await freeWatchApi.sites()).sites ?? [];
  } catch {
    sites.value = [];
  }
}

/* ---- 搜索订阅的名字（来源一列写「搜索订阅「名字」」，删掉了的写「已删除」） ---- */
const searchNames = ref<Map<number, string> | null>(null);
async function loadSearchNames() {
  try {
    const got = await freeWatchSearchApi.list();
    searchNames.value = new Map((got.items ?? []).map((x) => [x.id, x.name]));
  } catch {
    searchNames.value = null;
  }
}

/** 来源的写法；搜索订阅登记的带上订阅的名字 */
function sourceText(w: FreeWatch): string {
  if (w.source !== "search") return sourceLabel(w.source);
  if (!searchNames.value || !w.search_id) return sourceLabel(w.source);
  const name = searchNames.value.get(w.search_id);
  return name ? `搜索订阅「${name}」` : "搜索订阅（已删除）";
}

/** 按订阅筛时筛选条上的那一枚 */
const searchFilterName = computed(() =>
  searchId.value ? (searchNames.value?.get(searchId.value) ?? `#${searchId.value}`) : "",
);
/** 来源换成别的：按订阅筛的那一枚一起去掉（别的来源里没有它登记的） */
function onSourceChange() {
  if (source.value !== "search") searchId.value = 0;
  refilter();
}

function clearSearchFilter() {
  searchId.value = 0;
  refilter();
}

/** 从「搜索订阅」跳过来：列表按这条订阅登记的筛 */
function showSearch(v: { search: FreeWatchSearch; status: "" | FreeWatchStatus }) {
  searchNames.value = new Map(searchNames.value ?? []).set(v.search.id, v.search.name);
  searchId.value = v.search.id;
  source.value = "search";
  status.value = v.status;
  site.value = "";
  keyword.value = "";
  page.value = 1;
  tab.value = "list";
  void load();
}

const downloaderName = (id: number) =>
  downloaders.value.find((d) => d.id === id)?.name ?? `下载器 ${id}`;

/** 种子下面那一行：站点、体积、H&R */
function metaText(w: FreeWatch): string {
  return [
    w.site_name,
    w.size_bytes > 0 ? formatBytes(w.size_bytes) : "",
    recordHRLabel(w, w.has_hr, w.hr_seed_time_h),
  ]
    .filter(Boolean)
    .join(" · ");
}

/** 推到哪里：路径没填时用下载器的默认路径 */
function targetText(w: FreeWatch): string {
  return [w.save_path || "默认路径", w.category, w.tags].filter(Boolean).join(" · ");
}

/** 在等的写下次什么时候看；别的写结束的时间 */
function timeText(w: FreeWatch): string {
  if (w.status === "watching")
    return w.next_check_at ? `下次 ${formatShortDateTime(w.next_check_at)}` : "马上看";
  return `结束于 ${formatShortDateTime(w.updated_at)}`;
}

/** 优惠一列的第二行：还剩多久（在等的才写） */
function discountSub(w: FreeWatch): string {
  return w.status === "watching" ? remainingText(w.last_discount_end_at) : "";
}

const rangeText = computed(() => {
  if (!total.value) return "";
  const from = (page.value - 1) * pageSize.value + 1;
  const to = Math.min(page.value * pageSize.value, total.value);
  return `第 ${from}–${to} 条，共 ${total.value} 条`;
});

// ---- 取消 ----
const cancelling = ref<number | null>(null);
async function cancel(w: FreeWatch) {
  try {
    await ElMessageBox.confirm(`不再等「${w.title || w.torrent_id}」免费了？`, "取消等免费", {
      type: "warning",
      confirmButtonText: "取消等免费",
      cancelButtonText: "接着等",
    });
  } catch {
    return;
  }
  cancelling.value = w.id;
  try {
    await freeWatchApi.cancel(w.id);
    ElMessage.success("已取消");
    await load();
  } catch (e) {
    ElMessage.error(errText(e, "取消失败"));
  } finally {
    cancelling.value = null;
  }
}

// ---- 改到期时间 ----
const expiryDialog = ref(false);
const expiryTarget = ref<FreeWatch | null>(null);
const expiryAt = ref<Date | null>(null);
const savingExpiry = ref(false);
const expiryError = computed(() =>
  expiryDialog.value ? expiryProblem(expiryAt.value, new Date(), maxDays.value) : "",
);

function openExpiry(w: FreeWatch) {
  expiryTarget.value = w;
  expiryAt.value = new Date(w.expires_at);
  expiryDialog.value = true;
}

async function saveExpiry() {
  const w = expiryTarget.value;
  if (!w || !expiryAt.value || expiryError.value) return;
  savingExpiry.value = true;
  try {
    await freeWatchApi.setExpiry(w.id, expiryAt.value.toISOString());
    ElMessage.success(`改好了：等到 ${formatShortDateTime(expiryAt.value)}`);
    expiryDialog.value = false;
    await load();
  } catch (e) {
    ElMessage.error(errText(e, "改到期时间失败"));
  } finally {
    savingExpiry.value = false;
  }
}

function onSettingsSaved(st: Settings) {
  settings.value = st;
}

function refresh() {
  if (tab.value === "list") {
    void load();
    void loadSearchNames();
  }
  if (tab.value === "searches") void searchView.value?.reload();
  if (tab.value === "stats") void statsView.value?.reload();
  if (tab.value === "settings") void settingsView.value?.reload();
}
const statsView = ref<InstanceType<typeof FreeWatchStats> | null>(null);
const searchView = ref<InstanceType<typeof FreeWatchSearchList> | null>(null);
const settingsView = ref<InstanceType<typeof FreeWatchSettings> | null>(null);

// 后台按间隔看一轮：列表开着时每分钟静默刷新一次，切到别的标签页、开着弹窗、上一次还没回来时这一拍不刷
const AUTO_REFRESH_MS = 60_000;
let timer: ReturnType<typeof setInterval> | undefined;

onMounted(() => {
  void load();
  void loadDownloaders();
  void loadSettings();
  void loadSites();
  void loadSearchNames();
  timer = setInterval(() => {
    if (document.hidden) return;
    if (tab.value === "searches" && searchView.value && !searchView.value.busy)
      void searchView.value.reload();
    if (tab.value !== "list" || expiryDialog.value || ds.loading.value) return;
    void load();
  }, AUTO_REFRESH_MS);
});
onBeforeUnmount(() => {
  clearInterval(timer);
  clearTimeout(typing);
});
</script>

<template>
  <div class="pt-cards pt-cards--wide">
    <PtHeadSub>{{ freeWatchHeadText(settings?.recheck_minutes) }}</PtHeadSub>
    <Teleport to="#pt-head-acts" :disabled="isMobile">
      <el-button data-testid="fw-refresh" @click="refresh">
        <PtIcon name="refresh-cw" :size="15" /><span>刷新</span>
      </el-button>
    </Teleport>

    <PtToolbar band>
      <el-segmented
        v-model="tab"
        class="pt-seg"
        :options="TABS"
        :props="{ label: 'label', value: 'value' }"
        data-testid="fw-tabs" />
      <template v-if="settings && tab === 'list' && !isMobile" #note
        >在等 {{ watchingNow }} / {{ settings.max_watching }} 条</template
      >
    </PtToolbar>

    <FreeWatchSearchList
      v-if="tab === 'searches'"
      ref="searchView"
      :max-days="settings?.max_days"
      @show="showSearch" />
    <FreeWatchStats v-else-if="tab === 'stats'" ref="statsView" />
    <FreeWatchSettings v-else-if="tab === 'settings'" ref="settingsView" @saved="onSettingsSaved" />

    <PtPanel v-else title="等免费" icon="hourglass" :count="total">
      <div class="fw-bar">
        <el-radio-group v-model="status" size="small" data-testid="fw-status" @change="refilter">
          <el-radio-button
            v-for="f in FREE_WATCH_FILTERS"
            :key="f.value || 'all'"
            :value="f.value"
            >{{ filterLabel(f, counts) }}</el-radio-button
          >
        </el-radio-group>
        <el-select
          v-model="source"
          size="small"
          class="fw-select"
          :empty-values="[null, undefined]"
          aria-label="登记来源"
          data-testid="fw-source"
          @change="onSourceChange">
          <el-option
            v-for="o in FREE_WATCH_SOURCES"
            :key="o.value || 'all'"
            :label="o.label"
            :value="o.value" />
        </el-select>
        <el-select
          v-model="site"
          size="small"
          class="fw-select"
          clearable
          placeholder="全部站点"
          aria-label="站点"
          data-testid="fw-site"
          @change="refilter">
          <el-option v-for="s in sites" :key="s" :label="s" :value="s" />
        </el-select>
        <el-tag
          v-if="searchId"
          closable
          class="fw-chip"
          data-testid="fw-search-filter"
          @close="clearSearchFilter"
          >搜索订阅「{{ searchFilterName }}」</el-tag
        >
        <el-input
          v-model="keyword"
          size="small"
          class="fw-search"
          clearable
          placeholder="按标题找"
          aria-label="按标题找"
          data-testid="fw-keyword"
          @input="onKeyword"
          @clear="refilter" />
      </div>

      <div
        v-if="items.length && ds.error.value"
        class="pt-note pt-note--warn fw-note"
        data-testid="fw-stale">
        <PtIcon name="triangle-alert" :size="14" class="pt-note__icon" />
        <span>刷新失败：{{ ds.errorText.value }}。下面是上次读到的。</span>
      </div>
      <PtDataState
        v-if="!items.length"
        :state="ds.state.value"
        :title="ds.state.value === 'empty' ? '没有在等免费的种子' : ''"
        :sub="
          ds.errorText.value ||
          (ds.state.value === 'empty' ? '在种子搜索的结果里点「等免费」：免费了才推送到下载器' : '')
        "
        data-testid="fw-state" />
      <el-table
        v-else-if="!isMobile"
        :data="items"
        row-key="id"
        class="pt-grid"
        data-testid="fw-table">
        <el-table-column label="种子" min-width="260" class-name="pt-cell-1line">
          <template #default="{ row }">
            <div class="fw-strong" :title="row.title">{{ row.title || row.torrent_id }}</div>
            <div class="fw-sub">{{ metaText(row) }}</div>
          </template>
        </el-table-column>
        <el-table-column label="推到" min-width="150" class-name="pt-cell-1line">
          <template #default="{ row }">
            <div>{{ downloaderName(row.downloader_id) }}</div>
            <div class="fw-sub">{{ targetText(row) }}</div>
          </template>
        </el-table-column>
        <el-table-column label="优惠" width="120">
          <template #default="{ row }">
            <div :data-testid="`fw-discount-${row.id}`">{{ discountText(row.last_discount) }}</div>
            <div v-if="discountSub(row)" class="fw-sub">{{ discountSub(row) }}</div>
          </template>
        </el-table-column>
        <el-table-column label="状态" min-width="210">
          <template #default="{ row }">
            <PtStatusPill :tone="freeWatchStatus(row.status).tone" size="sm">{{
              freeWatchStatus(row.status).label
            }}</PtStatusPill>
            <div v-if="row.status !== 'watching' && endReasonLabel(row.end_reason)" class="fw-sub">
              {{ endReasonLabel(row.end_reason) }}
            </div>
            <div v-if="row.message" class="fw-sub">{{ row.message }}</div>
          </template>
        </el-table-column>
        <el-table-column label="检查" width="160">
          <template #default="{ row }">
            <div>{{ timeText(row) }}</div>
            <div class="fw-sub" :data-testid="`fw-source-${row.id}`">
              {{ checkText(row) }} · {{ sourceText(row) }}
            </div>
          </template>
        </el-table-column>
        <el-table-column label="到期" width="116">
          <template #default="{ row }">
            <span v-if="row.status === 'watching'">{{ formatShortDateTime(row.expires_at) }}</span>
            <span v-else class="fw-sub">—</span>
          </template>
        </el-table-column>
        <el-table-column label="" width="140" align="right">
          <template #default="{ row }">
            <template v-if="row.status === 'watching'">
              <el-button link :data-testid="`fw-expiry-${row.id}`" @click="openExpiry(row)"
                >改到期</el-button
              >
              <el-button
                link
                type="danger"
                :loading="cancelling === row.id"
                :data-testid="`fw-cancel-${row.id}`"
                @click="cancel(row)"
                >取消</el-button
              >
            </template>
          </template>
        </el-table-column>
      </el-table>
      <div v-else class="fw-cards">
        <PtRowCard v-for="w in items" :key="w.id">
          <template #title>{{ w.title || w.torrent_id }}</template>
          <template #meta>
            <span>{{ metaText(w) }}</span>
            <span>推到 {{ downloaderName(w.downloader_id) }}</span>
            <span
              >优惠 {{ discountText(w.last_discount)
              }}{{ discountSub(w) ? `（${discountSub(w)}）` : "" }}</span
            >
            <span v-if="w.status !== 'watching' && endReasonLabel(w.end_reason)" class="fw-full">{{
              endReasonLabel(w.end_reason)
            }}</span>
            <span v-if="w.message" class="fw-full">{{ w.message }}</span>
            <span>{{ timeText(w) }} · {{ checkText(w) }}</span>
            <span class="fw-full">{{ sourceText(w) }}</span>
            <span v-if="w.status === 'watching'">等到 {{ formatShortDateTime(w.expires_at) }}</span>
          </template>
          <template #status>
            <PtStatusPill dot :tone="freeWatchStatus(w.status).tone" size="sm">{{
              freeWatchStatus(w.status).label
            }}</PtStatusPill>
          </template>
          <template v-if="w.status === 'watching'" #actions>
            <el-button size="small" @click="openExpiry(w)">改到期</el-button>
            <el-button
              size="small"
              type="danger"
              plain
              :loading="cancelling === w.id"
              @click="cancel(w)"
              >取消</el-button
            >
          </template>
        </PtRowCard>
      </div>
      <div v-if="total > 0" class="pt-band--foot fw-foot" data-testid="fw-foot">
        <span>{{ rangeText }}</span>
        <span class="pt-band__spacer" />
        <el-pagination
          v-model:current-page="page"
          v-model:page-size="pageSize"
          class="pt-pager"
          :page-sizes="PAGE_SIZES"
          :total="total"
          :pager-count="5"
          :layout="isMobile ? 'prev, pager, next' : 'sizes, prev, pager, next'"
          @size-change="refilter"
          @current-change="load" />
      </div>
    </PtPanel>

    <el-dialog
      v-model="expiryDialog"
      class="pt-dialog"
      title="改到期时间"
      :width="isMobile ? '94%' : '420px'"
      align-center>
      <el-form class="pt-form" label-position="top" @submit.prevent>
        <p class="fw-dtitle">{{ expiryTarget?.title || expiryTarget?.torrent_id }}</p>
        <el-form-item label="等到">
          <el-date-picker
            v-model="expiryAt"
            type="datetime"
            format="YYYY-MM-DD HH:mm"
            :disabled-date="(d: Date) => expiryDisabled(d, new Date(), maxDays)"
            :clearable="false"
            style="width: 100%"
            data-testid="fw-expiry-at" />
          <div class="field-tip" :class="{ 'field-tip--warn': expiryError }">
            {{ expiryError || `最多从现在起再等 ${maxDays} 天；到点还没免费就不再等` }}
          </div>
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="expiryDialog = false">取消</el-button>
        <el-button
          type="primary"
          :loading="savingExpiry"
          :disabled="Boolean(expiryError)"
          data-testid="fw-expiry-save"
          @click="saveExpiry"
          >保存</el-button
        >
      </template>
    </el-dialog>
  </div>
</template>

<style scoped>
.fw-bar {
  display: flex;
  flex-wrap: wrap;
  gap: 10px;
  align-items: center;
  margin-bottom: 12px;
}

.fw-select {
  width: 128px;
}

.fw-search {
  width: 180px;
}

.fw-chip {
  max-width: 220px;
  overflow: hidden;
  text-overflow: ellipsis;
}

.fw-note {
  margin-bottom: 12px;
}

.fw-strong {
  overflow: hidden;
  font-weight: 600;
  color: var(--pt-t1);
  text-overflow: ellipsis;
  white-space: nowrap;
}

.fw-sub {
  font-size: var(--pt-fz-sm);
  color: var(--pt-t3);
}

.fw-cards {
  display: flex;
  flex-direction: column;
  gap: 8px;
}

.fw-full {
  flex-basis: 100%;
  word-break: break-all;
}

.fw-foot {
  margin-top: 12px;
}

.fw-dtitle {
  margin: 0 0 12px;
  font-size: var(--pt-fz-body);
  font-weight: 600;
  color: var(--pt-t1);
  word-break: break-all;
}
</style>
