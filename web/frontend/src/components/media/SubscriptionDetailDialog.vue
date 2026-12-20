<script setup lang="ts">
/*
 * 订阅详情。剧集（追剧）：每一集的格子（已入库、下载中、缺、等版本、还没播、不追），点一集可以跳过或让它换版本；
 * 集号规则（标题里的集号对不上 TMDB 时）；运行记录（每次搜索找到了什么、为什么没要、推送了哪个），可以立即搜索
 * （推送失败、没找到时重试）；以及订阅下载过的种子（站点、集、分数、状态）与每个文件整理、刮削得怎样：
 * 整理没成的种子能「重新整理」，下完了、还没整理的能「整理入库」，整理好的能「重新刮削」（整季包与单集一样，一个种子一个按钮）；
 * 在下载器里下完、等整理入库的种子与集写「已下完 · 等整理入库」，格子和下载中同色、加斜纹；
 * 站点上下的种子能「不要这个种子」（拉黑，可顺手从下载器删掉、把制作组加进标题排除词）。
 * 底部的「删除」交给打开它的页面，打开条目的删除弹窗（只删订阅、下载器删除、彻底删除）。
 */
import {
  type DownloaderSetting,
  downloadersApi,
  downloaderTorrentsApi,
  type EpisodeRule,
  type EpisodeRuleInput,
  type SubscriptionDetail,
  type SubscriptionEpisode,
  type SubscriptionRun,
  type SubscriptionTorrent,
  type SubscriptionTorrentFile,
  subscribeApi,
} from "@/api";
import BlockDialog, { type BlockChoice } from "@/components/search/BlockDialog.vue";
import PtDataState from "@/components/ui/PtDataState.vue";
import PtStatusPill from "@/components/ui/PtStatusPill.vue";
import { useDataState } from "@/composables/useDataState";
import { useIsMobile } from "@/composables/useIsMobile";
import { formatShortDateTime } from "@/utils/format";
import {
  historyStatus,
  organizeOutcome,
  rescrapeOutcome,
  scrapeStatus,
  seasonEpisode,
} from "@/utils/media";
import {
  CROSS_SEASON_TIP,
  EPISODE_STATES,
  RULE_MODES,
  episodeLabel,
  episodeState,
  forecastText,
  isFollow,
  keywordLines,
  lockText,
  organizeLabel,
  progressText,
  ruleSource,
  ruleText,
  runStatus,
  runTrigger,
  scheduleText,
  sourceLabel,
  stepKind,
  subName,
  subStatus,
  subTorrentStatus,
  torrentSpan,
} from "@/utils/subscribe";
import { ElMessage, ElMessageBox } from "element-plus";
import { computed, ref, watch } from "vue";

const props = defineProps<{ modelValue: boolean; id: number | null }>();
const emit = defineEmits<{
  (e: "update:modelValue", v: boolean): void;
  /** 跳过、换版本、改集号规则以后：列表要重新读进度 */
  (e: "changed"): void;
  /** 点了底部的「删除」（详情已经关上）：页面打开删除弹窗 */
  (e: "delete", sub: SubscriptionDetail): void;
}>();

const RUN_PAGE = 20;

const isMobile = useIsMobile();
const visible = computed({
  get: () => props.modelValue,
  set: (v: boolean) => emit("update:modelValue", v),
});
const detail = ref<SubscriptionDetail | null>(null);
const ds = useDataState();
const isTV = computed(() => detail.value?.media_type === "tv");
const episodes = computed<SubscriptionEpisode[]>(() => detail.value?.progress?.episodes ?? []);
const legend = computed(() =>
  EPISODE_STATES.map((st) => ({
    state: st,
    label: episodeState(st).label,
    n: episodes.value.filter((e) => e.state === st).length,
  })).filter((l) => l.n > 0),
);
/** 下载中里种子已经下完、等整理入库的集数（图例里另外写一项） */
const downloadedCount = computed(
  () => episodes.value.filter((e) => e.state === "downloading" && e.downloaded).length,
);
const followLine = computed(() => {
  const d = detail.value;
  if (!d || d.media_type !== "tv") return [];
  const out: string[] = [];
  if (isFollow(d)) out.push(scheduleText(d.schedule));
  const lock = lockText(d);
  if (lock) out.push(lock);
  if (d.start_episode && d.start_episode > 1) out.push(`从第 ${d.start_episode} 集开始`);
  if (d.follow_next_season) out.push("追完以后追下一季");
  return out;
});
const keywordLine = computed(() => (detail.value ? keywordLines(detail.value) : []));

async function load() {
  if (!props.id) return;
  const pending = ds.run(() => subscribeApi.get(props.id as number));
  const got = await pending;
  if (ds.isStale(pending)) return;
  detail.value = got;
}

// ---- 一集 ----
const selected = ref<number | null>(null);
const current = computed(() => episodes.value.find((e) => e.number === selected.value) ?? null);
const acting = ref(false);
const canUnlock = computed(() => {
  const e = current.value;
  return Boolean(
    e &&
    detail.value?.lock_version &&
    !e.manual_unlock &&
    (e.state === "missing" || e.state === "waiting_version"),
  );
});

function epNo(n: number) {
  return `E${String(n).padStart(2, "0")}`;
}

function epTitle(e: SubscriptionEpisode) {
  return [epNo(e.number), e.name, e.air_date, episodeLabel(e)].filter(Boolean).join(" · ");
}

async function act(run: () => Promise<unknown>, ok: string) {
  acting.value = true;
  try {
    await run();
    ElMessage.success(ok);
    await load();
    emit("changed");
  } catch (e) {
    ElMessage.error((e as Error)?.message || "操作失败");
  } finally {
    acting.value = false;
  }
}

function skip(e: SubscriptionEpisode, on: boolean) {
  if (!props.id) return;
  const id = props.id;
  void act(
    () => subscribeApi.skipEpisode(id, e.number, on),
    on ? `已跳过第 ${e.number} 集` : `会接着找第 ${e.number} 集`,
  );
}

function unlock(e: SubscriptionEpisode, on: boolean) {
  if (!props.id) return;
  const id = props.id;
  void act(
    () => subscribeApi.unlockEpisode(id, e.number, on),
    on ? `第 ${e.number} 集不再受版本锁限制，会尽快搜一次` : `第 ${e.number} 集恢复版本锁`,
  );
}

// ---- 集号规则 ----
const rules = ref<EpisodeRule[]>([]);
const emptyRule = (): EpisodeRuleInput => ({
  group: "",
  mode: "period_part",
  offset: 1,
  cross_season: false,
  note: "",
});
const ruleForm = ref<EpisodeRuleInput>(emptyRule());
const savingRule = ref(false);
const ruleTip = computed(() => RULE_MODES.find((m) => m.value === ruleForm.value.mode)?.tip ?? "");
// 跨季接着编号：集号偏移、追第 2 季以后、没选剧集组（剧集组自己换算季集）才能勾
const canCross = computed(
  () =>
    ruleForm.value.mode === "offset" &&
    (detail.value?.season ?? 0) > 1 &&
    !detail.value?.episode_group_id,
);

async function loadRules() {
  if (!props.id) return;
  try {
    rules.value = (await subscribeApi.episodeRules(props.id)) ?? [];
  } catch {
    rules.value = [];
  }
}

async function saveRule() {
  if (!props.id) return;
  savingRule.value = true;
  try {
    const f = ruleForm.value;
    rules.value =
      (await subscribeApi.saveEpisodeRule(props.id, {
        group: f.group.trim(),
        mode: f.mode,
        offset: f.mode === "offset" ? f.offset : 0,
        cross_season: canCross.value && f.cross_season,
        note: f.note.trim(),
      })) ?? [];
    ElMessage.success("已保存集号规则，会尽快按它搜一次");
    ruleForm.value = emptyRule();
    await load();
    emit("changed");
  } catch (e) {
    ElMessage.error((e as Error)?.message || "保存失败");
  } finally {
    savingRule.value = false;
  }
}

async function removeRule(r: EpisodeRule) {
  if (!props.id) return;
  try {
    rules.value = (await subscribeApi.deleteEpisodeRule(props.id, r.group)) ?? [];
    ElMessage.success("已删除集号规则");
    await load();
    emit("changed");
  } catch (e) {
    ElMessage.error((e as Error)?.message || "删除失败");
  }
}

// ---- 运行记录 ----
const runs = ref<SubscriptionRun[]>([]);
const runTotal = ref(0);
const runsFailed = ref("");
const loadingRuns = ref(false);
const openRun = ref<number | null>(null);

async function loadRuns(more = false) {
  if (!props.id) return;
  loadingRuns.value = true;
  try {
    const page = await subscribeApi.runs(props.id, {
      limit: RUN_PAGE,
      offset: more ? runs.value.length : 0,
    });
    runs.value = more ? [...runs.value, ...(page?.items ?? [])] : (page?.items ?? []);
    runTotal.value = page?.total ?? 0;
    runsFailed.value = "";
  } catch (e) {
    runsFailed.value = (e as Error)?.message || "读取运行记录失败";
  } finally {
    loadingRuns.value = false;
  }
}

/** 底部的「删除」：关上详情，交给页面打开删除弹窗 */
function askDelete(d: SubscriptionDetail) {
  visible.value = false;
  emit("delete", d);
}

// ---- 立即搜索：推送失败、没找到时重试 ----
const searching = ref(false);
const canSearch = computed(() => detail.value?.status === "active");
/** 最近一次运行没成（失败或部分推送失败）：按钮写成「重新搜索」 */
const lastRunFailed = computed(() => ["failed", "partial"].includes(runs.value[0]?.status ?? ""));

async function searchNow() {
  if (!props.id) return;
  searching.value = true;
  try {
    const res = await subscribeApi.search(props.id);
    ElMessage.success(res?.message || "搜索完了");
    await Promise.all([load(), loadRuns()]);
    emit("changed");
  } catch (e) {
    ElMessage.error((e as Error)?.message || "搜索失败");
  } finally {
    searching.value = false;
  }
}

// ---- 下载过的种子：重新整理、重新刮削 ----
const torrentBusy = ref("");

function fileEpisode(f: SubscriptionTorrentFile) {
  return f.episode ? seasonEpisode(detail.value?.season, f.episode, f.episode_end) : "";
}

/** 整理好的文件上一次刮削得怎样（没刮削过时为 null） */
function fileScrape(f: SubscriptionTorrentFile) {
  return f.status === "done" ? scrapeStatus(f.scrape_status ?? "") : null;
}

async function torrentAct(key: string, run: () => Promise<void>, fallback: string) {
  torrentBusy.value = key;
  try {
    await run();
    await Promise.all([load(), loadRuns()]);
    emit("changed");
  } catch (e) {
    ElMessage.error((e as Error)?.message || fallback);
  } finally {
    torrentBusy.value = "";
  }
}

function organizeTorrent(t: SubscriptionTorrent) {
  if (!props.id) return;
  const id = props.id;
  void torrentAct(
    `organize-${t.id}`,
    async () => {
      const out = organizeOutcome(await subscribeApi.organizeTorrent(id, t.id));
      ElMessage[out.level](out.text);
    },
    `${organizeLabel(t)}失败`,
  );
}

async function rescrapeTorrent(t: SubscriptionTorrent) {
  if (!props.id || !detail.value) return;
  const id = props.id;
  const what = isTV.value
    ? `「${subName(detail.value)}」（这部剧在媒体库里整理好的每一集）`
    : `「${subName(detail.value)}」`;
  try {
    await ElMessageBox.confirm(
      `按媒体库现在的刮削设置重写${what}的 NFO 与图片：pt-tools 写的、之后没被改过的文件换成新的，自己放的文件只在媒体库开着覆盖时换，媒体服务器里锁定了的 NFO 不动。`,
      "重新刮削",
      { confirmButtonText: "重新刮削", cancelButtonText: "取消" },
    );
  } catch {
    return;
  }
  void torrentAct(
    `scrape-${t.id}`,
    async () => {
      const out = rescrapeOutcome(await subscribeApi.rescrapeTorrent(id, t.id));
      ElMessage[out.level](out.text);
    },
    "重新刮削失败",
  );
}

// ---- 不要这个种子 ----
const blockOpen = ref(false);
const blockBusy = ref(false);
const blockRow = ref<SubscriptionTorrent | null>(null);
const downloaders = ref<DownloaderSetting[]>([]);

/** 能顺手删掉时写下载器的名字：要记下了下载器与哈希，下载器还在 */
const blockDeleteFrom = computed(() => {
  const t = blockRow.value;
  if (!t?.info_hash || !t.downloader_id) return undefined;
  return downloaders.value.find((d) => d.id === t.downloader_id)?.name;
});

async function openBlock(t: SubscriptionTorrent) {
  blockRow.value = t;
  blockOpen.value = true;
  if (!downloaders.value.length) {
    try {
      downloaders.value = await downloadersApi.list();
    } catch {
      downloaders.value = [];
    }
  }
}

/** 删种前再确认一次（同下载器页的删除确认）；返回 false 是用户取消 */
async function confirmDelete(withFiles: boolean, title: string): Promise<boolean> {
  try {
    await ElMessageBox.confirm(
      withFiles
        ? `将从下载器删除 1 个任务「${title}」，并删除已下载到磁盘上的文件。文件删除后无法恢复，确认删除？`
        : `将从下载器删除 1 个任务「${title}」，已下载的文件留在磁盘上。确认删除？`,
      withFiles ? "删除任务和文件" : "删除任务",
      {
        type: withFiles ? "error" : "warning",
        confirmButtonText: withFiles ? "删除任务和文件" : "删除任务",
        cancelButtonText: "取消",
        confirmButtonClass: "el-button--danger",
      },
    );
    return true;
  } catch {
    return false;
  }
}

async function confirmBlock(choice: BlockChoice) {
  const t = blockRow.value;
  if (!props.id || !t) return;
  const id = props.id;
  blockBusy.value = true;
  let done = false;
  try {
    const res = await subscribeApi.blockTorrent(id, t.id, {
      reason: choice.reason || undefined,
      exclude_group: choice.excludeGroup || undefined,
    });
    done = true;
    blockOpen.value = false;
    ElMessage.success(
      res.excluded_group
        ? `已拉黑，制作组 ${res.excluded_group} 也加进了标题排除词`
        : "已拉黑，以后不选它",
    );
  } catch (e) {
    ElMessage.error((e as Error)?.message || "拉黑失败");
  } finally {
    blockBusy.value = false;
  }
  if (!done) return;
  if (choice.deleteTorrent && t.info_hash && t.downloader_id) {
    if (await confirmDelete(choice.deleteFiles, t.title)) {
      try {
        const resp = await downloaderTorrentsApi.batchAction({
          action: choice.deleteFiles ? "delete_with_files" : "delete",
          targets: [{ downloader_id: t.downloader_id, task_id: t.info_hash }],
        });
        const failed = (resp.results ?? []).find((r) => !r.success);
        // 数据还被别的种子用着（例如改为辅种的种子和它的原种子）：后端只删种子、留下数据，说明里写明
        const note = (resp.results ?? []).find((r) => r.success && r.message)?.message;
        if (resp.failed_count > 0)
          ElMessage.warning(`种子没有删掉${failed?.message ? `：${failed.message}` : ""}`);
        else ElMessage.success(note ? `已从下载器删掉这个种子：${note}` : "已从下载器删掉这个种子");
      } catch (e) {
        ElMessage.error((e as Error)?.message || "从下载器删除失败");
      }
    }
  }
  await Promise.all([load(), loadRuns()]);
  emit("changed");
}

watch(
  () => [props.modelValue, props.id] as const,
  ([open]) => {
    if (open) {
      detail.value = null;
      selected.value = null;
      rules.value = [];
      runs.value = [];
      runTotal.value = 0;
      openRun.value = null;
      void load().then(() => {
        if (isTV.value) void loadRules();
      });
      void loadRuns();
    }
  },
  { immediate: true },
);
</script>

<template>
  <el-dialog
    v-model="visible"
    class="pt-dialog"
    :title="isTV ? '追剧详情' : '订阅详情'"
    :width="isMobile ? '94%' : '760px'"
    append-to-body
    align-center
    data-testid="sub-detail">
    <PtDataState
      v-if="!detail"
      :state="ds.state.value"
      :sub="ds.errorText.value"
      data-testid="sub-detail-state" />
    <div v-else class="sdd">
      <div class="sdd__head">
        <div class="sdd__name" data-testid="sub-detail-name">{{ subName(detail) }}</div>
        <div class="sdd__sub">
          <PtStatusPill :tone="subStatus(detail.status).tone" size="sm">{{
            subStatus(detail.status).label
          }}</PtStatusPill>
          <span>{{ sourceLabel(detail.source) }}</span>
          <span v-if="detail.upgrade">洗版</span>
          <span>{{ progressText(detail.media_type, detail.progress) }}</span>
        </div>
        <div v-if="followLine.length" class="sdd__sub" data-testid="sub-detail-follow">
          <span v-for="t in followLine" :key="t">{{ t }}</span>
        </div>
        <div
          v-for="f in detail.forecast ?? []"
          :key="f.day_index"
          class="sdd__sub"
          :data-testid="`sub-detail-forecast-${f.day_index}`">
          {{ forecastText(f) }}
        </div>
        <div v-if="keywordLine.length" class="sdd__sub" data-testid="sub-detail-keywords">
          <span v-for="t in keywordLine" :key="t">{{ t }}</span>
        </div>
        <div v-if="detail.message" class="sdd__sub" data-testid="sub-detail-message">
          {{ detail.message }}
        </div>
        <div class="sdd__sub">
          <template v-if="detail.last_search_at"
            >上次搜索 {{ formatShortDateTime(detail.last_search_at) }}</template
          >
          <template v-if="detail.next_search_at && detail.status === 'active'">
            · 下次 {{ formatShortDateTime(detail.next_search_at) }}</template
          >
        </div>
      </div>

      <div v-if="episodes.length" class="sdd__section">
        <div class="sdd__label">第 {{ detail.season }} 季的分集（点一集看详情）</div>
        <div class="sdd__grid" data-testid="sub-detail-episodes">
          <div class="sdd__cells">
            <button
              v-for="e in episodes"
              :key="e.number"
              type="button"
              class="sdd__cell"
              :class="[
                `sdd__cell--${e.state}`,
                {
                  'is-selected': selected === e.number,
                  'is-downloaded': e.state === 'downloading' && e.downloaded,
                },
              ]"
              :title="epTitle(e)"
              :aria-label="epTitle(e)"
              :aria-pressed="selected === e.number"
              :data-testid="`sub-ep-${e.number}`"
              @click="selected = selected === e.number ? null : e.number">
              {{ e.number }}
            </button>
          </div>
          <div class="sdd__legend">
            <span v-for="l in legend" :key="l.state" class="sdd__legend-item">
              <i class="sdd__dot" :class="`sdd__cell--${l.state}`" />{{ l.label }} {{ l.n }}
            </span>
            <span v-if="downloadedCount" class="sdd__legend-item">
              <i class="sdd__dot sdd__cell--downloading is-downloaded" />已下完、等整理入库
              {{ downloadedCount }}
            </span>
          </div>
        </div>
        <div v-if="current" class="sdd__ep" data-testid="sub-ep-detail">
          <div class="sdd__ep-title">
            <span class="sdd__epno">{{ epNo(current.number) }}</span>
            <span v-if="current.name">{{ current.name }}</span>
            <PtStatusPill :tone="episodeState(current.state).tone" size="sm">{{
              episodeLabel(current)
            }}</PtStatusPill>
          </div>
          <div class="sdd__sub">
            <span v-if="current.air_date">{{ current.air_date }} 播出</span>
            <span v-if="current.version">版本 {{ current.version }}</span>
            <span v-if="current.source === 'downloader'">下载器里已有的种子</span>
            <span v-else-if="current.source === 'server'">媒体服务器里有（算作已入库）</span>
            <span v-if="current.manual_unlock">这一集不受版本锁限制</span>
          </div>
          <div class="sdd__ep-acts">
            <el-button
              v-if="current.manual_skip"
              size="small"
              :loading="acting"
              data-testid="sub-ep-unskip"
              @click="skip(current, false)"
              >重新要这一集</el-button
            >
            <el-button
              v-else-if="current.state !== 'library'"
              size="small"
              :loading="acting"
              data-testid="sub-ep-skip"
              @click="skip(current, true)"
              >跳过这一集</el-button
            >
            <el-button
              v-if="canUnlock"
              size="small"
              type="primary"
              plain
              :loading="acting"
              data-testid="sub-ep-unlock"
              @click="unlock(current, true)"
              >这一集换版本</el-button
            >
            <el-button
              v-if="current.manual_unlock"
              size="small"
              :loading="acting"
              data-testid="sub-ep-relock"
              @click="unlock(current, false)"
              >恢复版本锁</el-button
            >
          </div>
        </div>
      </div>

      <div v-if="isTV" class="sdd__section" data-testid="sub-detail-rules">
        <div class="sdd__label">集号规则</div>
        <p class="sdd__sub">
          种子标题里的集号对不上 TMDB
          时用（比如综艺按期号分上下）：每个制作组一条，组名不填的对所有组
        </p>
        <div v-for="r in rules" :key="r.id" class="sdd__rule">
          <span class="sdd__rule-group">{{ r.group || "所有制作组" }}</span>
          <span>{{ ruleText(r) }}</span>
          <span class="sdd__muted">{{ ruleSource(r.source) }}</span>
          <span v-if="r.note" class="sdd__muted">{{ r.note }}</span>
          <el-button
            link
            type="danger"
            size="small"
            :data-testid="`sub-rule-del-${r.id}`"
            @click="removeRule(r)"
            >删除</el-button
          >
        </div>
        <div class="sdd__rule-form">
          <el-input
            v-model="ruleForm.group"
            size="small"
            placeholder="制作组（不填是所有组）"
            data-testid="sub-rule-group" />
          <el-select v-model="ruleForm.mode" size="small" data-testid="sub-rule-mode">
            <el-option v-for="m in RULE_MODES" :key="m.value" :value="m.value" :label="m.label" />
          </el-select>
          <!-- 偏移与跨季的勾选项在同一格里：表单的列数不变 -->
          <div v-if="ruleForm.mode === 'offset'" class="sdd__rule-offset">
            <el-input-number
              v-model="ruleForm.offset"
              size="small"
              :min="-2000"
              :max="2000"
              controls-position="right"
              data-testid="sub-rule-offset" />
            <el-checkbox
              v-if="canCross"
              v-model="ruleForm.cross_season"
              size="small"
              data-testid="sub-rule-cross"
              >跨季接着编号</el-checkbox
            >
          </div>
          <el-input
            v-model="ruleForm.note"
            size="small"
            placeholder="说明（可以不填）"
            data-testid="sub-rule-note" />
          <el-button
            size="small"
            type="primary"
            :loading="savingRule"
            data-testid="sub-rule-save"
            @click="saveRule"
            >保存规则</el-button
          >
        </div>
        <div class="field-tip">{{ ruleTip }}</div>
        <div v-if="canCross" class="field-tip">{{ CROSS_SEASON_TIP }}</div>
      </div>

      <div class="sdd__section">
        <div class="sdd__label-row">
          <div class="sdd__label">运行记录</div>
          <el-button
            v-if="canSearch"
            size="small"
            :type="lastRunFailed ? 'warning' : 'default'"
            plain
            :loading="searching"
            data-testid="sub-search-now"
            @click="searchNow"
            >{{ lastRunFailed ? "重新搜索" : "立即搜索" }}</el-button
          >
        </div>
        <p
          v-if="lastRunFailed && canSearch"
          class="field-tip field-tip--warn"
          data-testid="sub-run-failed-tip">
          上次没有成功（看下面第一条的步骤）：推送失败的种子会在重新搜索时再推一次
        </p>
        <p v-if="runsFailed" class="sdd__sub">{{ runsFailed }}</p>
        <p v-else-if="!runs.length && !loadingRuns" class="sdd__sub">还没有运行记录</p>
        <div v-else class="sdd__runs" data-testid="sub-detail-runs">
          <div v-for="r in runs" :key="r.id" class="sdd__run">
            <button
              type="button"
              class="sdd__run-head"
              :aria-expanded="openRun === r.id"
              :data-testid="`sub-run-${r.id}`"
              @click="openRun = openRun === r.id ? null : r.id">
              <span class="sdd__run-time">{{ formatShortDateTime(r.started_at) }}</span>
              <span class="sdd__muted">{{ runTrigger(r.trigger) }}</span>
              <PtStatusPill :tone="runStatus(r.status).tone" size="sm">{{
                runStatus(r.status).label
              }}</PtStatusPill>
              <span class="sdd__run-summary">{{ r.summary }}</span>
            </button>
            <ul v-if="openRun === r.id" class="sdd__steps">
              <li v-for="(st, i) in r.steps" :key="i">
                <span class="sdd__step-kind">{{ stepKind(st.kind) }}</span>
                <span>{{ st.text }}</span>
              </li>
              <li v-if="!r.steps.length" class="sdd__muted">没有记下步骤</li>
              <li v-if="r.steps_truncated" class="sdd__muted">步骤太多，后面的没有记</li>
            </ul>
          </div>
          <el-button
            v-if="runs.length < runTotal"
            link
            :loading="loadingRuns"
            data-testid="sub-runs-more"
            @click="loadRuns(true)"
            >再看 {{ Math.min(RUN_PAGE, runTotal - runs.length) }} 条</el-button
          >
        </div>
      </div>

      <div class="sdd__section">
        <div class="sdd__label">下载过的种子</div>
        <p v-if="!detail.torrent_list.length" class="sdd__sub">还没有下载过</p>
        <div v-else class="sdd__torrents" data-testid="sub-detail-torrents">
          <div v-for="t in detail.torrent_list" :key="t.id" class="sdd__torrent">
            <div class="sdd__ttitle">{{ t.title }}</div>
            <div class="sdd__sub">
              <PtStatusPill
                :tone="subTorrentStatus(t).tone"
                size="sm"
                :data-testid="`sub-torrent-status-${t.id}`"
                >{{ subTorrentStatus(t).label }}</PtStatusPill
              >
              <PtStatusPill v-if="t.blocked" tone="neutral" size="sm">已拉黑</PtStatusPill>
              <span>{{ t.adopted ? "下载器里已有的" : t.site_name }}</span>
              <span v-if="torrentSpan(t)">{{ torrentSpan(t) }}</span>
              <span v-if="!t.adopted">{{ t.score }} 分</span>
              <span>{{ formatShortDateTime(t.created_at) }}</span>
            </div>
            <div v-if="t.message" class="sdd__sub">{{ t.message }}</div>
            <div
              v-if="t.status === 'downloading' && t.slow_note"
              class="sdd__sub sdd__slow"
              :data-testid="`sub-torrent-slow-${t.id}`">
              {{ t.slow_note }}
            </div>
            <ul
              v-if="t.files?.length"
              class="sdd__files"
              :data-testid="`sub-torrent-files-${t.id}`">
              <li v-for="f in t.files" :key="f.id" class="sdd__file">
                <span class="sdd__fname" :title="f.name">{{ f.name }}</span>
                <span v-if="fileEpisode(f)" class="sdd__muted">{{ fileEpisode(f) }}</span>
                <PtStatusPill :tone="historyStatus(f.status).tone" size="sm">{{
                  historyStatus(f.status).label
                }}</PtStatusPill>
                <PtStatusPill
                  v-if="fileScrape(f)"
                  :tone="fileScrape(f)?.tone ?? 'neutral'"
                  size="sm"
                  >{{ fileScrape(f)?.label }}</PtStatusPill
                >
                <span v-if="f.probe" class="sdd__muted" :data-testid="`sub-file-probe-${f.id}`">{{
                  f.probe
                }}</span>
                <span v-if="f.retrying" class="sdd__muted">正在自动重试</span>
                <span v-else-if="f.next_retry_at && f.status === 'failed'" class="sdd__muted"
                  >{{ formatShortDateTime(f.next_retry_at) }} 自动重试</span
                >
                <span v-if="f.message" class="sdd__fmsg">{{ f.message }}</span>
                <span v-if="f.status === 'done' && f.scrape_note" class="sdd__fmsg">{{
                  f.scrape_note
                }}</span>
              </li>
            </ul>
            <div
              v-if="t.can_organize || t.can_rescrape || (!t.adopted && !t.blocked)"
              class="sdd__tacts">
              <el-button
                v-if="t.can_organize"
                size="small"
                type="primary"
                plain
                :loading="torrentBusy === `organize-${t.id}`"
                :disabled="Boolean(torrentBusy) && torrentBusy !== `organize-${t.id}`"
                :data-testid="`sub-torrent-organize-${t.id}`"
                @click="organizeTorrent(t)"
                >{{ organizeLabel(t) }}</el-button
              >
              <el-button
                v-if="t.can_rescrape"
                size="small"
                :loading="torrentBusy === `scrape-${t.id}`"
                :disabled="Boolean(torrentBusy) && torrentBusy !== `scrape-${t.id}`"
                :data-testid="`sub-torrent-scrape-${t.id}`"
                @click="rescrapeTorrent(t)"
                >重新刮削</el-button
              >
              <el-button
                v-if="!t.adopted && !t.blocked"
                size="small"
                :disabled="Boolean(torrentBusy)"
                :data-testid="`sub-torrent-block-${t.id}`"
                @click="openBlock(t)"
                >不要这个种子</el-button
              >
            </div>
          </div>
        </div>
      </div>
    </div>
    <!-- 不要这个种子（append-to-body，放在这里只是让组件只有一个根） -->
    <BlockDialog
      v-model="blockOpen"
      :torrent-title="blockRow?.title ?? ''"
      :sites="blockRow ? [blockRow.site_name] : []"
      :scope="`只对「${detail ? subName(detail) : ''}」生效：以后不选它${blockRow?.status === 'downloading' ? '，这几集重新找资源' : ''}。已经整理进库的文件不动。`"
      :exclude-group="true"
      :delete-from="blockDeleteFrom"
      :busy="blockBusy"
      @confirm="confirmBlock" />
    <template #footer>
      <div class="sdd__foot">
        <el-button
          v-if="detail"
          type="danger"
          plain
          data-testid="sub-detail-delete"
          @click="askDelete(detail)"
          >删除</el-button
        >
        <el-button class="sdd__close" @click="visible = false">关闭</el-button>
      </div>
    </template>
  </el-dialog>
</template>

<style scoped>
.sdd__foot {
  display: flex;
  gap: 8px;
  align-items: center;
}

.sdd__close {
  margin-left: auto;
}

.sdd {
  display: flex;
  flex-direction: column;
  gap: 16px;
  min-width: 0;
}

.sdd__head {
  display: flex;
  flex-direction: column;
  gap: 4px;
}

.sdd__name {
  font-size: 15px;
  font-weight: 600;
  color: var(--pt-t1);
}

.sdd__sub {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 4px 10px;
  margin: 0;
  font-size: 12px;
  color: var(--pt-t3);
  word-break: break-all;
}

.sdd__muted {
  color: var(--pt-t3);
}

/* 下载停了、很慢：用提醒色，和别的说明分开 */
.sdd__slow {
  color: var(--pt-warn);
}

.sdd__section {
  display: flex;
  flex-direction: column;
  gap: 8px;
}

.sdd__label {
  font-size: 12px;
  font-weight: 600;
  color: var(--pt-t2);
}

.sdd__label-row {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
}

.sdd__grid {
  display: flex;
  flex-direction: column;
  gap: 8px;
}

.sdd__cells {
  display: flex;
  flex-wrap: wrap;
  gap: 4px;
}

/* 一集一格：底色是状态色的淡染，字是同一个颜色 */
.sdd__cell {
  --c: var(--pt-t3);

  width: 34px;
  height: 28px;
  padding: 0;
  border: 1px solid color-mix(in srgb, var(--c) 40%, transparent);
  border-radius: 4px;
  background: color-mix(in srgb, var(--c) 14%, transparent);
  color: var(--c);
  font-size: 12px;
  font-variant-numeric: tabular-nums;
  cursor: pointer;
}

.sdd__cell.is-selected {
  outline: 2px solid var(--c);
  outline-offset: 1px;
}

.sdd__cell--library {
  --c: var(--pt-ok);
}

.sdd__cell--downloading {
  --c: var(--pt-info);
}

/* 下完、等整理入库：和下载中同色，加斜纹 */
.sdd__cell.is-downloaded {
  background: repeating-linear-gradient(
    -45deg,
    color-mix(in srgb, var(--c) 30%, transparent) 0 4px,
    color-mix(in srgb, var(--c) 10%, transparent) 4px 8px
  );
}

.sdd__dot.is-downloaded {
  background: repeating-linear-gradient(
    -45deg,
    var(--c) 0 2px,
    color-mix(in srgb, var(--c) 35%, transparent) 2px 4px
  );
}

.sdd__cell--missing {
  --c: var(--pt-warn);
}

.sdd__cell--waiting_version {
  --c: var(--pt-p);
}

.sdd__cell--upcoming {
  --c: var(--pt-t3);
}

.sdd__cell--skipped {
  --c: var(--pt-t4, var(--pt-t3));

  border-style: dashed;
  background: transparent;
  text-decoration: line-through;
}

.sdd__legend {
  display: flex;
  flex-wrap: wrap;
  gap: 4px 12px;
  font-size: 12px;
  color: var(--pt-t2);
}

.sdd__legend-item {
  display: inline-flex;
  align-items: center;
  gap: 5px;
}

.sdd__dot {
  --c: var(--pt-t3);

  width: 8px;
  height: 8px;
  border-radius: 2px;
  background: var(--c);
}

.sdd__ep {
  display: flex;
  flex-direction: column;
  gap: 6px;
  padding: 10px 12px;
  border: 1px solid var(--pt-border);
  border-radius: 6px;
}

.sdd__ep-title {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 6px 10px;
  font-size: 13px;
  color: var(--pt-t1);
}

.sdd__epno {
  font-weight: 600;
  font-variant-numeric: tabular-nums;
}

.sdd__ep-acts {
  display: flex;
  flex-wrap: wrap;
  gap: 8px;
}

.sdd__ep-acts .el-button + .el-button {
  margin-left: 0;
}

.sdd__rule {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 4px 10px;
  font-size: 13px;
  color: var(--pt-t2);
}

.sdd__rule-group {
  font-weight: 600;
  color: var(--pt-t1);
}

.sdd__rule-form {
  display: grid;
  grid-template-columns: minmax(0, 1.2fr) minmax(0, 1fr) auto minmax(0, 1fr) auto;
  align-items: center;
  gap: 8px;
}

.sdd__rule-offset {
  display: flex;
  align-items: center;
  gap: 8px;
}

.sdd__runs {
  display: flex;
  flex-direction: column;
  align-items: flex-start;
  border: 1px solid var(--pt-border);
  border-radius: 6px;
}

.sdd__run {
  width: 100%;
}

.sdd__run + .sdd__run {
  border-top: 1px solid var(--pt-border);
}

.sdd__run-head {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 4px 10px;
  width: 100%;
  padding: 7px 10px;
  border: 0;
  background: transparent;
  font-size: 13px;
  color: var(--pt-t2);
  text-align: left;
  cursor: pointer;
}

.sdd__run-head:hover {
  background: var(--pt-hover);
}

.sdd__run-time {
  font-size: 12px;
  font-variant-numeric: tabular-nums;
  color: var(--pt-t3);
}

.sdd__run-summary {
  flex: 1 1 240px;
  min-width: 0;
  color: var(--pt-t1);
  word-break: break-all;
}

.sdd__steps {
  display: flex;
  flex-direction: column;
  gap: 3px;
  margin: 0;
  padding: 0 10px 8px 22px;
  font-size: 12px;
  color: var(--pt-t2);
  /* 种子名这类连着的长串放不下时才断开，「127 tokens」这样的词不从中间断 */
  overflow-wrap: anywhere;
}

.sdd__step-kind {
  display: inline-block;
  min-width: 44px;
  margin-right: 6px;
  color: var(--pt-t3);
}

.sdd__torrents {
  display: flex;
  flex-direction: column;
  gap: 10px;
}

.sdd__torrent {
  display: flex;
  flex-direction: column;
  gap: 3px;
}

.sdd__ttitle {
  font-size: 13px;
  color: var(--pt-t1);
  word-break: break-all;
}

/* 种子里每个视频文件一行：文件名、集、整理与刮削的状态、原因 */
.sdd__files {
  display: flex;
  flex-direction: column;
  gap: 4px;
  margin: 2px 0 0;
  padding: 6px 10px;
  border-radius: 6px;
  background: var(--pt-hover);
  list-style: none;
}

.sdd__file {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 2px 8px;
  font-size: 12px;
  color: var(--pt-t2);
}

.sdd__fname {
  min-width: 0;
  max-width: 100%;
  overflow: hidden;
  color: var(--pt-t1);
  text-overflow: ellipsis;
  white-space: nowrap;
}

.sdd__fmsg {
  flex-basis: 100%;
  color: var(--pt-t3);
  word-break: break-all;
}

.sdd__tacts {
  display: flex;
  flex-wrap: wrap;
  gap: 8px;
  margin-top: 4px;
}

.sdd__tacts .el-button + .el-button {
  margin-left: 0;
}

@media (max-width: 767px) {
  .sdd__rule-form {
    grid-template-columns: minmax(0, 1fr) minmax(0, 1fr);
  }
}
</style>
