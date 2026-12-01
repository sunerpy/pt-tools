<script setup lang="ts">
/*
 * 搜索订阅列表（#935 P3）：等免费页的「搜索订阅」标签。桌面是表格、手机是行卡，六种数据状态。
 * 开关发整份表单；立即运行只是让后台这一轮就搜；试运行按存着的条件搜一次（不写库）；删除时可以勾选一起取消
 * 它登记、还在等的。点「在等 N」「已推送 N」跳到列表、按这条订阅筛。
 */
import { computed, onMounted, ref } from "vue";
import { ElMessage } from "element-plus";

import {
  downloadersApi,
  freeWatchSearchApi,
  type DownloaderSetting,
  type FreeWatchSearch,
  type FreeWatchSearchInput,
  type FreeWatchSearchRun,
  type FreeWatchStatus,
} from "@/api";
import FreeWatchSearchEditor from "@/components/freewatch/FreeWatchSearchEditor.vue";
import FreeWatchSearchPreview from "@/components/freewatch/FreeWatchSearchPreview.vue";
import PtIcon from "@/components/PtIcon";
import PtDataState from "@/components/ui/PtDataState.vue";
import PtPanel from "@/components/ui/PtPanel.vue";
import PtRowCard from "@/components/ui/PtRowCard.vue";
import PtStatusPill from "@/components/ui/PtStatusPill.vue";
import { useDataState } from "@/composables/useDataState";
import { useIsMobile } from "@/composables/useIsMobile";
import { formatShortDateTime } from "@/utils/format";
import { intervalText, searchConditionText, searchInputOf } from "@/utils/freeWatch";

const props = defineProps<{
  /** 设置里现在的最长天数：存着的天数比它大时按它登记 */
  maxDays?: number;
}>();

const emit = defineEmits<{
  /** 跳到列表、按这条订阅登记的筛（status 为空是全部） */
  (e: "show", v: { search: FreeWatchSearch; status: "" | FreeWatchStatus }): void;
}>();

const isMobile = useIsMobile();
/** 等几天：存着的天数超过设置里现在的最长天数时按上限登记，写明 */
const daysText = (row: FreeWatchSearch) =>
  props.maxDays && row.days > props.maxDays
    ? `等 ${props.maxDays} 天（按现在的上限，存的是 ${row.days} 天）`
    : `等 ${row.days} 天`;
const errText = (e: unknown, fallback: string) => (e as Error)?.message || fallback;

const items = ref<FreeWatchSearch[]>([]);
const downloaders = ref<DownloaderSetting[]>([]);
const ds = useDataState();

/** 读一遍列表；有行时刷新失败只挂一条提示，不顶掉表格 */
async function reload() {
  const pending = ds.run(() => freeWatchSearchApi.list());
  const got = await pending;
  if (ds.isStale(pending) || !got) return;
  items.value = got.items ?? [];
}

async function loadDownloaders() {
  try {
    downloaders.value = await downloadersApi.list();
  } catch {
    downloaders.value = [];
  }
}

const downloaderName = (id: number) =>
  downloaders.value.find((d) => d.id === id)?.name ?? `下载器 ${id}`;

function siteText(row: FreeWatchSearch): string {
  if (row.site_name !== "mteam") return row.site_name;
  return `${row.site_name} · ${row.section === "adult" ? "成人区" : "综合区"}`;
}

/** 运行一列：上次什么时候跑的、下次什么时候跑 */
function runText(row: FreeWatchSearch): string {
  const last = row.last_run_at ? `上次 ${formatShortDateTime(row.last_run_at)}` : "还没跑过";
  if (!row.enabled) return `${last} · 关着`;
  return `${last} · 下次 ${row.next_run_at ? formatShortDateTime(row.next_run_at) : "马上"}`;
}

function statusOf(row: FreeWatchSearch): { label: string; tone: "ok" | "dang" | "neutral" } {
  if (!row.enabled) return { label: "关着", tone: "neutral" };
  if (row.failures > 0) return { label: `出错 ${row.failures} 次`, tone: "dang" };
  return { label: "启用", tone: "ok" };
}

/* ---- 开关：发整份表单 ---- */
const toggling = ref<number | null>(null);
async function toggle(row: FreeWatchSearch, enabled: boolean) {
  toggling.value = row.id;
  try {
    const body: FreeWatchSearchInput = { ...searchInputOf(row), enabled };
    const next = await freeWatchSearchApi.update(row.id, body);
    Object.assign(row, next);
    ElMessage.success(enabled ? "已打开：后台下一轮就搜" : "已关掉");
  } catch (e) {
    ElMessage.error(errText(e, enabled ? "打开失败" : "关掉失败"));
  } finally {
    toggling.value = null;
  }
}

/* ---- 立即运行 ---- */
const runningNow = ref<number | null>(null);
async function runNow(row: FreeWatchSearch) {
  runningNow.value = row.id;
  try {
    await freeWatchSearchApi.run(row.id);
    ElMessage.success("已排上：后台这一轮就搜，结果稍后写在「上次结果」里");
    await reload();
  } catch (e) {
    ElMessage.error(errText(e, "没排上"));
  } finally {
    runningNow.value = null;
  }
}

/* ---- 试运行（按存着的条件） ---- */
const previewOpen = ref(false);
const previewFor = ref<FreeWatchSearch | null>(null);
const previewRun = ref<FreeWatchSearchRun | null>(null);
const previewError = ref("");
const previewing = ref(false);
let asked = 0;
async function preview(row: FreeWatchSearch) {
  const mine = ++asked;
  previewFor.value = row;
  previewRun.value = null;
  previewError.value = "";
  previewOpen.value = true;
  previewing.value = true;
  try {
    const res = await freeWatchSearchApi.preview(searchInputOf(row), row.id);
    if (mine === asked) previewRun.value = res;
  } catch (e) {
    if (mine === asked) previewError.value = errText(e, "试运行失败");
  } finally {
    if (mine === asked) previewing.value = false;
  }
}

/* ---- 新建、编辑 ---- */
const editorOpen = ref(false);
const editing = ref<FreeWatchSearch | null>(null);
const createFrom = ref<Partial<FreeWatchSearchInput> | null>(null);
/** 新建；from 是从关键字搜索带过来的条件 */
function create(from: Partial<FreeWatchSearchInput> | null = null) {
  editing.value = null;
  createFrom.value = from;
  editorOpen.value = true;
}
function edit(row: FreeWatchSearch) {
  editing.value = row;
  createFrom.value = null;
  editorOpen.value = true;
}
function onSaved() {
  void reload();
}

/* ---- 删除 ---- */
const deleteOpen = ref(false);
const deleteFor = ref<FreeWatchSearch | null>(null);
const deleteCancel = ref(false);
const deleting = ref(false);
function askDelete(row: FreeWatchSearch) {
  deleteFor.value = row;
  deleteCancel.value = false;
  deleteOpen.value = true;
}
async function confirmDelete() {
  const row = deleteFor.value;
  if (!row || deleting.value) return;
  deleting.value = true;
  try {
    const res = await freeWatchSearchApi.remove(row.id, deleteCancel.value);
    ElMessage.success(res.canceled > 0 ? `已删除，取消了 ${res.canceled} 条在等的` : "已删除");
    deleteOpen.value = false;
    await reload();
  } catch (e) {
    ElMessage.error(errText(e, "删除失败"));
  } finally {
    deleting.value = false;
  }
}

const busy = computed(() => editorOpen.value || previewOpen.value || deleteOpen.value);

defineExpose({ reload, create, busy });
onMounted(() => {
  void reload();
  void loadDownloaders();
});
</script>

<template>
  <PtPanel
    title="搜索订阅"
    icon="calendar-clock"
    :count="items.length"
    action="新建"
    action-icon="plus"
    data-testid="fws-panel"
    @action="create()">
    <p class="fsl-intro">
      按间隔在一个站点上搜一次，命中的种子登记成等免费（来源「搜索订阅」），免费了才推送。每轮最多跑
      4 条到点的订阅，每次搜索算进这个站点每小时的请求次数。
    </p>

    <div
      v-if="items.length && ds.error.value"
      class="pt-note pt-note--warn fsl-note"
      data-testid="fws-stale">
      <PtIcon name="triangle-alert" :size="14" class="pt-note__icon" />
      <span>刷新失败：{{ ds.errorText.value }}。下面是上次读到的。</span>
    </div>
    <PtDataState
      v-if="!items.length"
      :state="ds.state.value"
      :title="ds.state.value === 'empty' ? '还没有搜索订阅' : ''"
      :sub="
        ds.errorText.value ||
        (ds.state.value === 'empty'
          ? '点「新建」，或者在关键字搜索里选一个站点、点「定时登记等免费…」'
          : '')
      "
      data-testid="fws-state" />
    <el-table
      v-else-if="!isMobile"
      :data="items"
      row-key="id"
      class="pt-grid"
      data-testid="fws-table">
      <el-table-column label="名字" min-width="180" class-name="pt-cell-1line">
        <template #default="{ row }">
          <div class="fsl-strong" :title="row.name">{{ row.name }}</div>
          <div class="fsl-sub">{{ siteText(row) }} · {{ intervalText(row.interval_minutes) }}</div>
        </template>
      </el-table-column>
      <el-table-column label="条件" min-width="220">
        <template #default="{ row }">
          <div v-for="(c, i) in searchConditionText(row)" :key="i" class="fsl-cond">{{ c }}</div>
        </template>
      </el-table-column>
      <el-table-column label="登记到" min-width="130" class-name="pt-cell-1line">
        <template #default="{ row }">
          <div>{{ downloaderName(row.downloader_id) }}</div>
          <div class="fsl-sub">{{ daysText(row) }} · 每次最多 {{ row.max_per_run }} 条</div>
        </template>
      </el-table-column>
      <el-table-column label="运行" min-width="240">
        <template #default="{ row }">
          <div>{{ runText(row) }}</div>
          <div
            v-if="row.failures > 0 && row.last_error"
            class="fsl-err"
            :data-testid="`fws-error-${row.id}`">
            没搜成（{{ row.failures }} 次）：{{ row.last_error }}
          </div>
          <div v-else-if="row.last_result" class="fsl-sub">{{ row.last_result }}</div>
        </template>
      </el-table-column>
      <el-table-column label="登记的" width="110">
        <template #default="{ row }">
          <el-button
            link
            type="primary"
            :data-testid="`fws-watching-${row.id}`"
            @click="emit('show', { search: row, status: 'watching' })"
            >在等 {{ row.watching }}</el-button
          >
          <div>
            <el-button
              link
              :data-testid="`fws-pushed-${row.id}`"
              @click="emit('show', { search: row, status: 'pushed' })"
              >已推送 {{ row.pushed }}</el-button
            >
          </div>
        </template>
      </el-table-column>
      <el-table-column label="启用" width="72">
        <template #default="{ row }">
          <el-switch
            :model-value="row.enabled"
            :loading="toggling === row.id"
            :aria-label="`启用 ${row.name}`"
            :data-testid="`fws-switch-${row.id}`"
            @update:model-value="toggle(row, Boolean($event))" />
        </template>
      </el-table-column>
      <el-table-column label="" width="220" align="right">
        <template #default="{ row }">
          <el-button
            link
            :disabled="!row.enabled"
            :loading="runningNow === row.id"
            :data-testid="`fws-run-${row.id}`"
            @click="runNow(row)"
            >立即运行</el-button
          >
          <el-button link :data-testid="`fws-preview-${row.id}`" @click="preview(row)"
            >试运行</el-button
          >
          <el-button link :data-testid="`fws-edit-${row.id}`" @click="edit(row)">编辑</el-button>
          <el-button
            link
            type="danger"
            :data-testid="`fws-delete-${row.id}`"
            @click="askDelete(row)"
            >删除</el-button
          >
        </template>
      </el-table-column>
    </el-table>
    <div v-else class="fsl-cards" data-testid="fws-cards">
      <PtRowCard v-for="row in items" :key="row.id">
        <template #title>{{ row.name }}</template>
        <template #meta>
          <span>{{ siteText(row) }} · {{ intervalText(row.interval_minutes) }}</span>
          <span class="fsl-full">{{ searchConditionText(row).join("；") }}</span>
          <span>推到 {{ downloaderName(row.downloader_id) }}</span>
          <span class="fsl-full">{{ runText(row) }}</span>
          <span v-if="row.failures > 0 && row.last_error" class="fsl-full fsl-err"
            >没搜成（{{ row.failures }} 次）：{{ row.last_error }}</span
          >
          <span v-else-if="row.last_result" class="fsl-full">{{ row.last_result }}</span>
          <span>
            <el-button
              link
              type="primary"
              @click="emit('show', { search: row, status: 'watching' })"
              >在等 {{ row.watching }}</el-button
            >
            ·
            <el-button link @click="emit('show', { search: row, status: 'pushed' })"
              >已推送 {{ row.pushed }}</el-button
            >
          </span>
        </template>
        <template #status>
          <PtStatusPill dot :tone="statusOf(row).tone" size="sm">{{
            statusOf(row).label
          }}</PtStatusPill>
        </template>
        <template #actions>
          <el-button
            size="small"
            :loading="toggling === row.id"
            :data-testid="`fws-toggle-${row.id}`"
            @click="toggle(row, !row.enabled)"
            >{{ row.enabled ? "关掉" : "打开" }}</el-button
          >
          <el-button
            size="small"
            :disabled="!row.enabled"
            :loading="runningNow === row.id"
            @click="runNow(row)"
            >立即运行</el-button
          >
          <el-button size="small" @click="preview(row)">试运行</el-button>
          <el-button size="small" @click="edit(row)">编辑</el-button>
          <el-button size="small" type="danger" plain @click="askDelete(row)">删除</el-button>
        </template>
      </PtRowCard>
    </div>

    <FreeWatchSearchEditor
      v-model="editorOpen"
      :search="editing"
      :prefill="createFrom"
      @saved="onSaved" />

    <el-dialog
      v-model="previewOpen"
      class="pt-dialog"
      :title="`试运行 · ${previewFor?.name ?? ''}`"
      :width="isMobile ? '94%' : '560px'"
      align-center
      data-testid="fws-preview-dialog">
      <div v-loading="previewing" class="fsl-preview">
        <p v-if="previewError" class="fsl-err">{{ previewError }}</p>
        <FreeWatchSearchPreview v-else-if="previewRun" :run="previewRun" />
        <p v-else class="fsl-sub">正在按存着的条件搜一次……</p>
      </div>
      <template #footer>
        <el-button @click="previewOpen = false">关闭</el-button>
      </template>
    </el-dialog>

    <el-dialog
      v-model="deleteOpen"
      class="pt-dialog"
      title="删除搜索订阅"
      :width="isMobile ? '94%' : '420px'"
      align-center
      data-testid="fws-delete-dialog">
      <p class="fsl-dtitle">删除「{{ deleteFor?.name }}」？</p>
      <p class="fsl-sub">它登记过的等免费记录都留着；以后不再按它搜。</p>
      <el-checkbox
        v-if="(deleteFor?.watching ?? 0) > 0"
        v-model="deleteCancel"
        data-testid="fws-delete-cancel"
        >同时取消它登记、还在等的 {{ deleteFor?.watching }} 条</el-checkbox
      >
      <template #footer>
        <el-button @click="deleteOpen = false">取消</el-button>
        <el-button
          type="danger"
          :loading="deleting"
          data-testid="fws-delete-confirm"
          @click="confirmDelete"
          >删除</el-button
        >
      </template>
    </el-dialog>
  </PtPanel>
</template>

<style scoped>
.fsl-intro {
  margin: 0 0 12px;
  font-size: var(--pt-fz-label);
  color: var(--pt-t3);
}

.fsl-note {
  margin-bottom: 12px;
}

.fsl-strong {
  overflow: hidden;
  font-weight: 600;
  color: var(--pt-t1);
  text-overflow: ellipsis;
  white-space: nowrap;
}

.fsl-sub {
  margin: 0;
  font-size: var(--pt-fz-sm);
  color: var(--pt-t3);
  word-break: break-all;
}

.fsl-cond {
  font-size: var(--pt-fz-sm);
  word-break: break-all;
}

.fsl-err {
  margin: 0;
  font-size: var(--pt-fz-sm);
  color: var(--pt-dang);
  word-break: break-all;
}

.fsl-cards {
  display: flex;
  flex-direction: column;
  gap: 8px;
}

.fsl-full {
  flex-basis: 100%;
  word-break: break-all;
}

.fsl-preview {
  min-height: 60px;
}

.fsl-dtitle {
  margin: 0 0 8px;
  font-weight: 600;
  color: var(--pt-t1);
  word-break: break-all;
}
</style>
