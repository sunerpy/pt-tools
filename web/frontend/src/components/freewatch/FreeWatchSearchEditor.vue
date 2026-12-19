<script setup lang="ts">
/*
 * 搜索订阅的编辑弹窗（#935 P3）：新建、修改，或从关键字搜索带着条件建（prefill）。
 * 分组：搜什么、本地筛选、按作品去重、登记到哪里、运行。「试运行」按还没保存的表单搜一次（不写库、不登记），
 * 结果列在弹窗底部，再决定保存。保存总是发整份表单；分类筛选只发这个站点、当前分区下还生效的那部分。
 */
import { computed, ref, watch } from "vue";
import { ElMessage } from "element-plus";

import {
  downloadersApi,
  freeWatchApi,
  freeWatchSearchApi,
  siteCategoriesApi,
  type DownloaderSetting,
  type FreeWatchSearch,
  type FreeWatchSearchInput,
  type FreeWatchSearchRun,
  type SiteCategoriesConfig,
  type SiteSearchParams,
} from "@/api";
import DownloaderPathInput from "@/components/downloader/DownloaderPathInput.vue";
import FreeWatchSearchPreview from "@/components/freewatch/FreeWatchSearchPreview.vue";
import PtIcon from "@/components/PtIcon";
import { useIsMobile } from "@/composables/useIsMobile";
import {
  KEEP_POLICIES,
  MATCH_FIELDS,
  MATCH_TYPES,
  MAX_DAYS,
  SEARCH_LIMITS,
  WORK_KEY_EXAMPLES,
  searchInputOf,
  searchProblem,
} from "@/utils/freeWatch";
import {
  effectiveSiteFilters,
  selectionFromSaved,
  visibleSiteCategories,
  type MteamSection,
} from "@/utils/siteFilters";

const props = defineProps<{
  modelValue: boolean;
  /** 改这一条；不传是新建 */
  search?: FreeWatchSearch | null;
  /** 新建时带上的条件（从关键字搜索建）：站点、关键词、分区、这个站点的分类筛选 */
  prefill?: Partial<FreeWatchSearchInput> | null;
}>();

const emit = defineEmits<{
  (e: "update:modelValue", v: boolean): void;
  (e: "saved", v: FreeWatchSearch): void;
}>();

const isMobile = useIsMobile();
const errText = (e: unknown, fallback: string) => (e as Error)?.message || fallback;

const open = computed({
  get: () => props.modelValue,
  set: (v: boolean) => emit("update:modelValue", v),
});
const editing = computed(() => Boolean(props.search));

/* ---- 选项：能等免费的站点、下载器、分类配置（每次打开时读） ---- */
const sites = ref<string[]>([]);
const maxDays = ref(MAX_DAYS);
const defaultDays = ref(7);
const downloaders = ref<DownloaderSetting[]>([]);
const categories = ref<Record<string, SiteCategoriesConfig>>({});
/** 分类配置读出来没有；没读出来时不画分类筛选，保存时沿用原来的 */
const categoriesOk = ref(true);

const enabledDownloaders = computed(() => downloaders.value.filter((d) => d.enabled));

interface Form {
  name: string;
  enabled: boolean;
  site: string;
  section: MteamSection;
  keyword: string;
  /** 这个站点的分类筛选：筛选项 → 选中的值（照配置里选项的原样） */
  filters: Record<string, string | number>;
  minGiB: number;
  maxGiB: number;
  withinDays: number;
  matchType: FreeWatchSearchInput["match_type"];
  matchPattern: string;
  matchField: "title" | "tag" | "both";
  exclude: string;
  workKey: string;
  keep: FreeWatchSearchInput["keep_policy"];
  downloaderId: number;
  savePath: string;
  category: string;
  tags: string;
  days: number;
  maxPerRun: number;
  interval: number;
}

const GIB = 1024 ** 3;
const toGiB = (bytes: number) => (bytes > 0 ? Math.round((bytes / GIB) * 10) / 10 : 0);
/** 体积：没改过时发原来的字节数（换算成 GiB 再换回来会差一点） */
const sizeOrig = ref({ min: 0, max: 0 });
const bytesOf = (gib: number, orig: number) =>
  gib > 0 ? (toGiB(orig) === gib ? orig : Math.round(gib * GIB)) : 0;

function blankForm(): Form {
  return {
    name: "",
    enabled: true,
    site: "",
    section: "normal",
    keyword: "",
    filters: {},
    minGiB: 0,
    maxGiB: 0,
    withinDays: 0,
    matchType: "",
    matchPattern: "",
    matchField: "both",
    exclude: "",
    workKey: "",
    keep: "newest",
    downloaderId: 0,
    savePath: "",
    category: "",
    tags: "",
    days: defaultDays.value,
    maxPerRun: SEARCH_LIMITS.defaultMaxPerRun,
    interval: SEARCH_LIMITS.defaultInterval,
  };
}

const form = ref<Form>(blankForm());
/** 打开时带进来的分类筛选（字符串）：分类配置读出来以后换成选项原样，选择框才认得出 */
let savedFilters: SiteSearchParams = {};

function formOf(src: Partial<FreeWatchSearchInput>): Form {
  const f = blankForm();
  const site = (src.site_name ?? "").toLowerCase();
  sizeOrig.value = { min: src.min_size_bytes ?? 0, max: src.max_size_bytes ?? 0 };
  return {
    ...f,
    name: src.name ?? "",
    enabled: src.enabled ?? true,
    site,
    section: src.section === "adult" ? "adult" : "normal",
    keyword: src.keyword ?? "",
    minGiB: toGiB(sizeOrig.value.min),
    maxGiB: toGiB(sizeOrig.value.max),
    withinDays: src.within_days ?? 0,
    matchType: src.match_type ?? "",
    matchPattern: src.match_pattern ?? "",
    matchField: (src.match_field || "both") as Form["matchField"],
    exclude: src.exclude_pattern ?? "",
    workKey: src.work_key_pattern ?? "",
    keep: src.keep_policy || "newest",
    downloaderId: src.downloader_id ?? 0,
    savePath: src.save_path ?? "",
    category: src.category ?? "",
    tags: src.tags ?? "",
    days: src.days || f.days,
    maxPerRun: src.max_per_run || f.maxPerRun,
    interval: src.interval_minutes || f.interval,
  };
}

function applySavedFilters() {
  const site = form.value.site;
  form.value.filters = site
    ? (selectionFromSaved({ [site]: savedFilters }, categories.value)[site] ?? {})
    : {};
}

/** 新建时的名字：站点加关键词 */
function defaultName(src: Partial<FreeWatchSearchInput>): string {
  return [src.site_name, src.keyword].filter(Boolean).join(" ").slice(0, 64);
}

async function loadOptions() {
  const [s, d, c] = await Promise.allSettled([
    freeWatchApi.sites(),
    downloadersApi.list(),
    siteCategoriesApi.getAll(),
  ]);
  if (s.status === "fulfilled") {
    sites.value = (s.value.sites ?? []).map((x) => x.toLowerCase());
    maxDays.value = s.value.max_days || MAX_DAYS;
    defaultDays.value = Math.min(s.value.default_days || 7, maxDays.value);
  }
  downloaders.value = d.status === "fulfilled" ? d.value : [];
  categoriesOk.value = c.status === "fulfilled";
  categories.value = c.status === "fulfilled" ? c.value : {};
  if (!open.value) return;
  applySavedFilters();
  if (!editing.value) {
    if (!form.value.downloaderId) {
      const def = enabledDownloaders.value.find((x) => x.is_default) ?? enabledDownloaders.value[0];
      form.value.downloaderId = def?.id ?? 0;
    }
    if (!props.prefill?.days) form.value.days = defaultDays.value;
  }
}

/** 站点下拉框：能等免费的站点；改的那条的站点不在里面时（没启用了）也列出来 */
const siteOptions = computed(() => {
  const list = [...sites.value];
  if (form.value.site && !list.includes(form.value.site)) list.unshift(form.value.site);
  return list.map((s) => ({ value: s, label: categories.value[s]?.site_name || s }));
});
const siteUnsupported = computed(
  () =>
    Boolean(form.value.site) && sites.value.length > 0 && !sites.value.includes(form.value.site),
);

/** 换了站点：分区与分类筛选清掉（只属于原来的站点） */
function onSiteChange() {
  form.value.section = "normal";
  form.value.filters = {};
  savedFilters = {};
}

const isMteam = computed(() => form.value.site === "mteam");
const filterGroups = computed(() =>
  visibleSiteCategories(categories.value[form.value.site], form.value.section),
);

function setFilter(key: string, value: string | number | undefined) {
  const next = { ...form.value.filters };
  if (value === undefined || value === "") delete next[key];
  else next[key] = value;
  form.value.filters = next;
}

/** 发给服务端的整份表单 */
function body(): FreeWatchSearchInput {
  const f = form.value;
  const section = isMteam.value ? f.section : "";
  let filters: SiteSearchParams = {};
  if (categoriesOk.value) {
    filters =
      effectiveSiteFilters({ [f.site]: f.filters }, categories.value, [f.site], f.section)[
        f.site
      ] ?? {};
  } else if (props.search && props.search.site_name === f.site) {
    // 分类配置没读出来：沿用原来的，不悄悄丢掉
    filters = props.search.site_filters ?? {};
  }
  return {
    name: f.name.trim(),
    enabled: f.enabled,
    site_name: f.site,
    keyword: f.keyword.trim(),
    section,
    site_filters: filters,
    min_size_bytes: bytesOf(f.minGiB, sizeOrig.value.min),
    max_size_bytes: bytesOf(f.maxGiB, sizeOrig.value.max),
    within_days: f.withinDays,
    match_type: f.matchType,
    match_pattern: f.matchType ? f.matchPattern : "",
    match_field: f.matchType ? f.matchField : "",
    exclude_pattern: f.exclude.trim(),
    work_key_pattern: f.workKey.trim(),
    keep_policy: f.keep,
    max_per_run: f.maxPerRun,
    interval_minutes: f.interval,
    downloader_id: f.downloaderId,
    save_path: f.savePath,
    category: f.category,
    tags: f.tags,
    days: f.days,
  };
}

const problem = computed(() => searchProblem(body()));

/* ---- 试运行 ---- */
const run = ref<FreeWatchSearchRun | null>(null);
const runError = ref("");
const running = ref(false);
/** 试运行时的表单（JSON）：之后改过条件就提示结果是改之前的 */
const ranFor = ref("");
const stale = computed(() => Boolean(run.value) && ranFor.value !== JSON.stringify(body()));
let asked = 0;

async function preview() {
  if (problem.value || running.value) return;
  const mine = ++asked;
  const input = body();
  running.value = true;
  runError.value = "";
  try {
    const res = await freeWatchSearchApi.preview(input, props.search?.id);
    if (mine !== asked) return;
    run.value = res;
    ranFor.value = JSON.stringify(input);
  } catch (e) {
    if (mine !== asked) return;
    run.value = null;
    runError.value = errText(e, "试运行失败");
  } finally {
    if (mine === asked) running.value = false;
  }
}

/* ---- 保存 ---- */
const saving = ref(false);
async function save() {
  if (problem.value || saving.value) return;
  saving.value = true;
  try {
    const row = props.search
      ? await freeWatchSearchApi.update(props.search.id, body())
      : await freeWatchSearchApi.create(body());
    ElMessage.success(
      props.search ? "已保存" : row.enabled ? "已新建：后台下一轮就搜" : "已新建，打开以后才搜",
    );
    emit("saved", row);
    open.value = false;
  } catch (e) {
    ElMessage.error(errText(e, "保存失败"));
  } finally {
    saving.value = false;
  }
}

/* 每次打开都按要改的那条（或带进来的条件）重填表单、清掉上次的试运行，再读一遍选项 */
watch(
  open,
  (v) => {
    if (!v) return;
    const src: Partial<FreeWatchSearchInput> = props.search
      ? searchInputOf(props.search)
      : {
          ...props.prefill,
          name: props.prefill?.name || defaultName(props.prefill ?? {}),
        };
    form.value = formOf(src);
    savedFilters = { ...(props.search?.site_filters ?? props.prefill?.site_filters) };
    asked++;
    run.value = null;
    runError.value = "";
    running.value = false;
    ranFor.value = "";
    void loadOptions();
  },
  { immediate: true },
);
</script>

<template>
  <el-dialog
    v-model="open"
    class="pt-dialog"
    :title="editing ? '编辑搜索订阅' : '新建搜索订阅'"
    :width="isMobile ? '94%' : '640px'"
    align-center
    data-testid="fw-search-editor">
    <el-form class="pt-form" label-position="top" @submit.prevent>
      <div class="pt-note">
        <PtIcon name="hourglass" :size="14" class="pt-note__icon" />
        <span
          >按间隔在一个站点上搜一次，命中的种子只登记成等免费：现在不推送，免费了才由后台推到下面的下载器。</span
        >
      </div>
      <el-form-item label="名字" required>
        <el-input
          v-model="form.name"
          maxlength="64"
          placeholder="比如：HDSky 某剧集"
          data-testid="fws-name" />
      </el-form-item>

      <div class="field-head">搜什么</div>
      <div class="field-row">
        <el-form-item label="站点" required>
          <el-select
            v-model="form.site"
            placeholder="选择站点"
            filterable
            style="width: 100%"
            aria-label="站点"
            data-testid="fws-site"
            @change="onSiteChange">
            <el-option v-for="o in siteOptions" :key="o.value" :label="o.label" :value="o.value" />
          </el-select>
          <div class="field-tip" :class="{ 'field-tip--warn': siteUnsupported }">
            {{
              siteUnsupported
                ? "这个站点现在不能等免费（没有启用，或者读不了种子详情）"
                : "只列能等免费的站点；一条订阅只搜一个站点"
            }}
          </div>
        </el-form-item>
        <el-form-item v-if="isMteam" label="分区">
          <el-radio-group v-model="form.section" data-testid="fws-section">
            <el-radio-button value="normal">综合区</el-radio-button>
            <el-radio-button value="adult">成人区</el-radio-button>
          </el-radio-group>
        </el-form-item>
      </div>
      <el-form-item label="关键词">
        <el-input
          v-model="form.keyword"
          maxlength="100"
          clearable
          placeholder="可以不填：不填时读站点最新的一页，靠下面的本地匹配挑"
          data-testid="fws-keyword" />
      </el-form-item>
      <template v-if="form.site">
        <p v-if="!categoriesOk" class="fws-warn" data-testid="fws-cat-error">
          分类筛选的配置没读出来{{ editing ? "，保存时沿用原来的分类筛选" : "" }}。
        </p>
        <div v-else-if="filterGroups.length" class="field-row">
          <el-form-item v-for="g in filterGroups" :key="g.key" :label="g.name">
            <el-select
              :model-value="form.filters[g.key]"
              :placeholder="g.placeholder || '全部'"
              clearable
              style="width: 100%"
              :aria-label="g.name"
              :data-testid="`fws-cat-${g.key}`"
              @update:model-value="setFilter(g.key, $event)">
              <el-option v-for="o in g.options" :key="o.value" :label="o.name" :value="o.value" />
            </el-select>
            <div v-if="g.notes" class="field-tip">{{ g.notes }}</div>
          </el-form-item>
        </div>
      </template>
      <div class="field-row">
        <el-form-item label="体积不小于">
          <span class="fws-num">
            <el-input-number
              v-model="form.minGiB"
              :min="0"
              :precision="1"
              :step="1"
              controls-position="right"
              aria-label="体积不小于" />
            <span>GiB</span>
          </span>
        </el-form-item>
        <el-form-item label="体积不大于">
          <span class="fws-num">
            <el-input-number
              v-model="form.maxGiB"
              :min="0"
              :precision="1"
              :step="1"
              controls-position="right"
              aria-label="体积不大于" />
            <span>GiB</span>
          </span>
        </el-form-item>
      </div>
      <el-form-item label="只看最近几天发布的">
        <span class="fws-num">
          <el-input-number
            v-model="form.withinDays"
            :min="SEARCH_LIMITS.withinDays[0]"
            :max="SEARCH_LIMITS.withinDays[1]"
            :precision="0"
            controls-position="right"
            aria-label="只看最近几天发布的" />
          <span>天</span>
        </span>
        <div class="field-tip">0 是不限；体积填 0 也是不限</div>
      </el-form-item>

      <div class="field-head">本地筛选（搜到以后再筛，不发站点请求）</div>
      <div class="field-row">
        <el-form-item label="匹配方式">
          <el-select
            v-model="form.matchType"
            style="width: 100%"
            aria-label="匹配方式"
            data-testid="fws-match-type">
            <el-option v-for="m in MATCH_TYPES" :key="m.value" :label="m.label" :value="m.value" />
          </el-select>
        </el-form-item>
        <el-form-item v-if="form.matchType" label="看哪里">
          <el-select v-model="form.matchField" style="width: 100%" aria-label="看哪里">
            <el-option v-for="m in MATCH_FIELDS" :key="m.value" :label="m.label" :value="m.value" />
          </el-select>
        </el-form-item>
      </div>
      <el-form-item v-if="form.matchType" label="匹配内容" required>
        <el-input
          v-model="form.matchPattern"
          maxlength="512"
          :placeholder="form.matchType === 'regex' ? '正则，不分大小写' : '和过滤规则的写法一样'"
          data-testid="fws-match-pattern" />
      </el-form-item>
      <el-form-item label="排除">
        <el-input
          v-model="form.exclude"
          maxlength="512"
          clearable
          placeholder="正则，标题或副标题命中就不要，比如 VR|预告"
          data-testid="fws-exclude" />
      </el-form-item>

      <div class="field-head">按作品去重</div>
      <el-form-item label="作品键（正则）">
        <el-input
          v-model="form.workKey"
          maxlength="255"
          clearable
          placeholder="不填就不按作品去重"
          data-testid="fws-work-key" />
        <div class="field-tip">
          从标题（没对上时看副标题）取出作品键，同一作品只登记一个。有名为 key
          的组取它，否则把各组连起来，再否则取整个匹配；只留字母和数字，不分大小写。例子：
          <template v-for="(ex, i) in WORK_KEY_EXAMPLES" :key="ex.label">
            {{ i ? "；" : "" }}{{ ex.label }} <code>{{ ex.pattern }}</code>
          </template>
        </div>
      </el-form-item>
      <el-form-item v-if="form.workKey.trim()" label="同一作品留哪个">
        <el-radio-group v-model="form.keep" data-testid="fws-keep">
          <el-radio v-for="k in KEEP_POLICIES" :key="k.value" :value="k.value">{{
            k.label
          }}</el-radio>
        </el-radio-group>
        <div class="field-tip">
          {{ KEEP_POLICIES.find((k) => k.value === form.keep)?.tip }}。只换这个订阅登记、还在等的；
          推送过、在这个订阅里取消过，或者别处已经在等的作品不再登记。
        </div>
      </el-form-item>

      <div class="field-head">登记到哪里</div>
      <el-form-item label="下载器" required>
        <el-select
          v-model="form.downloaderId"
          placeholder="选择下载器"
          style="width: 100%"
          aria-label="下载器"
          data-testid="fws-downloader">
          <el-option
            v-for="d in enabledDownloaders"
            :key="d.id"
            :label="`${d.name} (${d.type})${d.is_default ? ' [默认]' : ''}`"
            :value="d.id!" />
        </el-select>
      </el-form-item>
      <el-form-item label="保存路径">
        <DownloaderPathInput
          v-model="form.savePath"
          :downloader-ids="form.downloaderId || null"
          placeholder="使用默认路径" />
      </el-form-item>
      <div class="field-row">
        <el-form-item label="分类">
          <el-input v-model="form.category" placeholder="可选" />
        </el-form-item>
        <el-form-item label="标签">
          <el-input v-model="form.tags" placeholder="多个标签用逗号分隔" />
        </el-form-item>
      </div>
      <el-form-item label="每条最多等几天">
        <span class="fws-num">
          <el-input-number
            v-model="form.days"
            :min="1"
            :max="maxDays"
            :precision="0"
            controls-position="right"
            aria-label="每条最多等几天" />
          <span>天</span>
        </span>
      </el-form-item>

      <div class="field-head">运行</div>
      <div class="field-row">
        <el-form-item label="多久搜一次">
          <span class="fws-num">
            <el-input-number
              v-model="form.interval"
              :min="SEARCH_LIMITS.interval[0]"
              :max="SEARCH_LIMITS.interval[1]"
              :step="30"
              :precision="0"
              controls-position="right"
              aria-label="多久搜一次"
              data-testid="fws-interval" />
            <span>分钟</span>
          </span>
        </el-form-item>
        <el-form-item label="每次最多登记">
          <span class="fws-num">
            <el-input-number
              v-model="form.maxPerRun"
              :min="SEARCH_LIMITS.maxPerRun[0]"
              :max="SEARCH_LIMITS.maxPerRun[1]"
              :precision="0"
              controls-position="right"
              aria-label="每次最多登记" />
            <span>条</span>
          </span>
        </el-form-item>
      </div>
      <el-form-item label="启用">
        <el-switch v-model="form.enabled" data-testid="fws-enabled" />
        <div class="field-tip">
          每次搜索都算进这个站点每小时的请求次数（等免费设置里的上限），用完时推到下一小时再搜。
        </div>
      </el-form-item>

      <p v-if="problem" class="fws-problem" data-testid="fws-problem">还差一步：{{ problem }}</p>
      <div v-loading="running" class="fws-run" data-testid="fws-run">
        <p v-if="runError" class="fws-error">{{ runError }}</p>
        <template v-else-if="run">
          <p v-if="stale" class="fws-warn" data-testid="fws-run-stale">
            条件改过了，下面是改之前的结果，再试运行一次看新的。
          </p>
          <FreeWatchSearchPreview :run="run" />
        </template>
        <p v-else class="fws-sub">
          「试运行」按现在的表单搜一次，列出会登记、会替换和跳过的种子；不登记，也不改在等的记录。
        </p>
      </div>
    </el-form>
    <template #footer>
      <el-button @click="open = false">取消</el-button>
      <el-button
        :loading="running"
        :disabled="Boolean(problem)"
        data-testid="fws-preview"
        @click="preview"
        >试运行</el-button
      >
      <el-button
        type="primary"
        :loading="saving"
        :disabled="Boolean(problem)"
        data-testid="fws-save"
        @click="save"
        >保存</el-button
      >
    </template>
  </el-dialog>
</template>

<style scoped>
.fws-num {
  display: inline-flex;
  gap: 8px;
  align-items: center;
}

.fws-run {
  min-height: 40px;
  margin-top: var(--pt-space-3);
  padding: var(--pt-space-3);
  border-radius: var(--pt-r-md);
  background: var(--pt-bg-surface-muted);
}

.fws-run p {
  margin: 0;
}

.fws-sub {
  font-size: var(--pt-fz-label);
  color: var(--pt-t3);
}

.fws-warn {
  margin: 0 0 var(--pt-space-2);
  font-size: var(--pt-fz-label);
  color: var(--pt-warn);
}

.fws-error {
  color: var(--pt-dang);
  word-break: break-all;
}

.fws-problem {
  margin: var(--pt-space-3) 0 0;
  font-size: var(--pt-fz-label);
  color: var(--pt-warn);
}
</style>
