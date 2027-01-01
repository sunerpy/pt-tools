<script setup lang="ts">
/*
 * 删除一部片（媒体中心 M7，画板 03 的片段「删除这一季」）：条目详情大图里的「删除」、种子行的「删除这个种子」、
 * 库里的文件不见了与媒体服务器里删了的「处理」都打开它。打开时读删除预览（库里的文件、关联的种子与能不能删、订阅），
 * 按勾选删，每一步单独写结果。服务端执行时不信预览：现读下载器、重新算保护，预览以后才变成受保护的照样不删。
 * 大图的「删除」顶上有三种删除方式：下载器删除、彻底删除（先在后台查找其他位置的硬链接与用着同一份文件的辅种，找完才能删）、
 * 自定义（逐项勾）。追剧与订阅（列表、订阅详情）的「删除」也打开它：最前面多一种「只删订阅」并默认选它，订阅默认删除；
 * 预览读不到时还能只删这个订阅。最下面写明会删掉哪些位置的内容（库里的目录、种子的数据路径、辅种与其他位置的链接）与这次留着的。
 * 桌面是 600 宽的弹窗，手机是全屏页。
 */
import {
  ApiError,
  type DeletePreview,
  type DeleteResult,
  type LinkScan,
  type TorrentKey,
  subscribeApi,
} from "@/api";
import PtIcon from "@/components/PtIcon";
import { useIsMobile } from "@/composables/useIsMobile";
import {
  type DeleteChoice,
  type DeleteMode,
  type DeleteTarget,
  type TorrentPick,
  addLinked,
  canDelete,
  deleteLocations,
  deleteModes,
  deleteRequest,
  deleteSummary,
  deleteTitle,
  deleteTorrentSub,
  deleteTorrentTitle,
  existingLine,
  extraPaths,
  scanBlocked,
  fileGroups,
  fileMeta,
  filesView,
  heldLinks,
  initialMode,
  issueLine,
  linkedRows,
  linkedSub,
  linkedTitle,
  modeChoice,
  modeDesc,
  protectedText,
  purgeableLinks,
  purgeResult,
  relatedFileNote,
  resultFailed,
  resultText,
  scanNotes,
  scanProgress,
  sharedNote,
  stepKindLabel,
  subscriptionOptions,
  torrentKey,
} from "@/utils/mediaDelete";
import { ElMessage } from "element-plus";
import { computed, onBeforeUnmount, ref, watch } from "vue";

const props = defineProps<{ modelValue: boolean; target: DeleteTarget | null }>();
const emit = defineEmits<{ "update:modelValue": [value: boolean]; done: [] }>();

const isMobile = useIsMobile();
const errText = (e: unknown, fallback: string) => (e as Error)?.message || fallback;
const visible = computed({
  get: () => props.modelValue,
  set: (v: boolean) => emit("update:modelValue", v),
});

const preview = ref<DeletePreview | null>(null);
const choice = ref<DeleteChoice | null>(null);
const loading = ref(false);
const error = ref("");
const staleSubscription = ref(false);
const showFiles = ref(false);
const running = ref(false);
const result = ref<DeleteResult | null>(null);
let seq = 0;

// ---- 删除方式与彻底删除的查找 ----
/** 每 2 秒看一次查找的进度 */
const SCAN_POLL_MS = 2000;
const mode = ref<DeleteMode>("custom");
const scan = ref<LinkScan | null>(null);
const scanError = ref("");
const showLinks = ref(false);
let scanSeq = 0;
let pollTimer: ReturnType<typeof setInterval> | null = null;
let polling = false;

/** 删除方式只在大图与追剧与订阅的「删除」里给（「删除这个种子」与「处理」照旧逐项勾） */
const showModes = computed(() => props.target?.preset.kind === "item");
const modes = computed(() => (props.target ? deleteModes(props.target.preset) : []));
/** 从追剧与订阅打开时是那个订阅的编号（预览读不到时能只删它） */
const subOnlyID = computed(() => {
  const p = props.target?.preset;
  return p?.kind === "item" ? (p.subscription ?? 0) : 0;
});
const purging = computed(() => mode.value === "purge");
const scanDone = computed(() => scan.value?.status === "done");
const blocked = computed(
  () => purging.value && (Boolean(scanError.value) || scanBlocked(scan.value)),
);
const linked = computed(() => (purging.value ? linkedRows(scan.value) : []));

function stopScan() {
  scanSeq++;
  if (pollTimer) clearInterval(pollTimer);
  pollTimer = null;
  polling = false;
  scan.value = null;
  scanError.value = "";
  showLinks.value = false;
}

function scanFinished(s: LinkScan) {
  if (pollTimer) clearInterval(pollTimer);
  pollTimer = null;
  if (s.status === "failed") {
    scanError.value = s.error || "查找其他位置的硬链接失败";
    return;
  }
  if (choice.value) addLinked(choice.value, linkedRows(s));
}

/** 开始查找（同一个范围服务端回同一次查找），每 2 秒看一次进度，找完以后补上关联种子的勾选 */
async function startScan() {
  const t = props.target;
  const p = preview.value;
  if (!t || !p) return;
  stopScan();
  const my = scanSeq;
  try {
    const allow = fileGroups(p.files).existing.length > 0;
    const s = await subscribeApi.startLinkScan({ ...t.selector, allow_existing: allow });
    if (my !== scanSeq) return;
    scan.value = s;
    if (s.status === "done" || s.status === "failed") {
      scanFinished(s);
      return;
    }
    pollTimer = setInterval(() => void poll(my, s.id), SCAN_POLL_MS);
  } catch (e) {
    if (my === scanSeq) scanError.value = errText(e, "查找其他位置的硬链接失败");
  }
}

async function poll(my: number, id: string) {
  if (polling) return;
  polling = true;
  try {
    const s = await subscribeApi.linkScan(id);
    if (my !== scanSeq) return;
    scan.value = s;
    if (s.status === "done" || s.status === "failed") scanFinished(s);
  } catch (e) {
    if (my !== scanSeq) return;
    if (pollTimer) clearInterval(pollTimer);
    pollTimer = null;
    scanError.value = errText(e, "读取查找进度失败");
  } finally {
    if (my === scanSeq) polling = false;
  }
}

/** 换删除方式：按这种方式重设勾选；彻底删除开始查找 */
function setMode(m: DeleteMode) {
  const t = props.target;
  const p = preview.value;
  mode.value = m;
  if (!t || !p) return;
  choice.value = modeChoice(p, m, t.selector.media_type, linkedRows(scan.value), t.preset);
  if (m === "purge") void startScan();
  else stopScan();
}

// 关闭或换目标时丢弃旧请求的响应。已提交的删除可能在服务端执行，不能把结果显示在下一次确认里。
function invalidate() {
  seq++;
  running.value = false;
  stopScan();
}
onBeforeUnmount(invalidate);

async function load() {
  const t = props.target;
  if (!t || !visible.value) return;
  const my = ++seq;
  // 预览失败重试也要保留期望方式，不能在请求期间重置为会勾选文件的自定义。
  const wanted = mode.value;
  stopScan();
  loading.value = true;
  error.value = "";
  staleSubscription.value = false;
  preview.value = null;
  choice.value = null;
  result.value = null;
  showFiles.value = false;
  try {
    const got = await subscribeApi.deletePreview(t.selector);
    if (my !== seq) return;
    if (
      subOnlyID.value &&
      (got.subscriptions.length !== 1 || got.subscriptions[0]?.id !== subOnlyID.value)
    ) {
      staleSubscription.value = true;
      error.value = "订阅已变化，请刷新列表后重新预览";
      return;
    }
    preview.value = got;
    setMode(wanted);
  } catch (e) {
    if (my !== seq) return;
    error.value = errText(e, "读取删除预览失败");
  } finally {
    if (my === seq) loading.value = false;
  }
}

// 每次打开（父组件每次给一个新的 target）都重新读：预览以后下载器里的种子、保护可能变了；关上时停掉查找
watch(
  () => (props.modelValue ? props.target : null),
  (t) => {
    invalidate();
    if (t) {
      mode.value = initialMode(t.preset);
      void load();
    }
  },
  { immediate: true },
);

const title = computed(() => (props.target ? deleteTitle(props.target) : "删除"));
const req = computed(() => {
  if (!props.target || !preview.value || !choice.value) return null;
  const plan =
    purging.value && scan.value && scanDone.value
      ? {
          scanID: scan.value.id,
          linked: linked.value,
          keepData: scan.value.keep_data,
          sharedData: scan.value.shared_data,
          retainedPaths: scan.value.retained_paths,
        }
      : undefined;
  return deleteRequest(props.target.selector, preview.value, choice.value, plan);
});
/** 这次不删的链接（只用着一部分的、可能在用的、没勾的关联种子用着的）：查找结果与摘要只算会删的 */
const held = computed(() => heldLinks(scan.value, req.value));
/** 彻底删除要等查找做完 */
const ready = computed(() =>
  Boolean(
    req.value &&
    preview.value &&
    canDelete(req.value, preview.value, held.value) &&
    (!purging.value || (scanDone.value && !blocked.value)),
  ),
);
const summary = computed(() =>
  blocked.value
    ? "删除范围未核实，暂不能彻底删除"
    : req.value && preview.value
      ? deleteSummary(
          req.value,
          preview.value,
          purging.value ? purgeableLinks(scan.value, held.value) : 0,
          held.value,
        )
      : "",
);
const notes = computed(() =>
  scan.value && scanDone.value
    ? scanNotes(
        scan.value,
        new Map((preview.value?.torrents ?? []).map((t) => [torrentKey(t), t.title])),
        held.value,
        req.value,
      )
    : null,
);
const links = computed(() => extraPaths(scan.value));
/** 会删掉这些位置的内容与这次留着的（见 deleteLocations） */
const where = computed(() =>
  !blocked.value && req.value && preview.value
    ? deleteLocations(
        req.value,
        preview.value,
        purging.value ? scan.value : null,
        purging.value,
        held.value,
      )
    : null,
);
const purged = computed(() =>
  result.value?.links ? purgeResult(result.value.links, scan.value) : null,
);
const files = computed(() =>
  props.target && preview.value
    ? filesView(preview.value.files, props.target.selector, purging.value)
    : null,
);
const existing = computed(() => fileGroups(preview.value?.files ?? []).existing);
const subOptions = computed(() =>
  props.target && preview.value
    ? subscriptionOptions(
        preview.value,
        props.target.selector.media_type,
        Boolean(props.target.selector.all_seasons),
      )
    : [],
);
/** 每一行都展示最终提交的动作。切换勾选时保留原始偏好，共用限制解除后可以恢复。 */
const actions = computed(
  () => new Map(req.value?.torrents.map((t) => [torrentKey(t), t.delete_data])),
);
const sharedNotes = computed<Record<string, string>>(() => {
  const c = choice.value;
  if (!preview.value || !c) return {};
  const reasons = new Map(scan.value?.keep_data?.map((t) => [torrentKey(t), t.reason]));
  return Object.fromEntries(
    preview.value.torrents.map((t) => {
      const k = torrentKey(t);
      let note = c.torrents[k]?.on ? sharedNote(t, c) : "";
      if (!note && c.torrents[k]?.data && actions.value.get(k) === false)
        note = (reasons.get(k) ?? "共用数据需要保留") + "，只删种子";
      return [k, note];
    }),
  );
});
/** 「处理」打开的：最上面写要处理的问题 */
const issuesText = computed(() => {
  const p = preview.value;
  if (props.target?.preset.kind !== "issues" || !p?.issues.length) return "";
  return `要处理的：${p.issues.map(issueLine).join("；")}。删掉库里的文件与整理记录以后，这些问题改成已处理。`;
});

function pick(t: TorrentKey): TorrentPick {
  return choice.value!.torrents[torrentKey(t)]!;
}

/** 受保护的种子：勾「仍然删除」时一并勾上删，取消时一并取消 */
function setForce(t: TorrentKey, v: boolean) {
  const p = pick(t);
  p.force = v;
  p.on = v;
}

/** 预览读不到时只删订阅（同以前追剧与订阅列表里的删除） */
async function removeSubOnly() {
  const id = subOnlyID.value;
  if (!id || running.value || !visible.value || staleSubscription.value) return;
  const my = seq;
  running.value = true;
  try {
    await subscribeApi.remove(id);
    if (my !== seq) return;
    ElMessage.success("已删除订阅");
    emit("done");
    visible.value = false;
  } catch (e) {
    if (my === seq) ElMessage.error(errText(e, "删除失败"));
  } finally {
    if (my === seq) running.value = false;
  }
}

async function run() {
  const r = req.value;
  if (!r || !ready.value || running.value || !visible.value) return;
  const my = seq;
  running.value = true;
  try {
    const got = await subscribeApi.deleteItem(r);
    if (my !== seq) return;
    result.value = got;
    if (pollTimer) clearInterval(pollTimer);
    pollTimer = null;
    // 删完就让页面重新读，结果留在弹窗里看
    emit("done");
  } catch (e) {
    if (my !== seq) return;
    // 普通删除的冲突表示确认的订阅范围已失效，禁止再次提交旧清单。
    if (!purging.value && e instanceof ApiError && e.status === 409) {
      staleSubscription.value = true;
      error.value = e.message;
      preview.value = null;
      choice.value = null;
      return;
    }
    ElMessage.error(errText(e, "删除失败"));
    // 彻底删除被拒（查找以后库或种子变了、查找结果过期）：重新读预览，再查找一遍
    if (purging.value) {
      running.value = false;
      void load();
    }
  } finally {
    if (my === seq) running.value = false;
  }
}
</script>

<template>
  <el-dialog
    v-model="visible"
    class="pt-dialog md-dialog"
    :title="title"
    :width="isMobile ? '100%' : '600px'"
    :fullscreen="isMobile"
    align-center
    data-testid="delete-dialog">
    <div v-if="loading" class="md-state" data-testid="delete-loading">
      <PtIcon name="loader-circle" :size="16" class="pt-spin" />
      <span>正在读取库里的文件、关联的种子与订阅…</span>
    </div>
    <div v-else-if="error" class="pt-note pt-note--warn md-note" data-testid="delete-error">
      <PtIcon name="triangle-alert" :size="14" class="pt-note__icon" />
      <span>{{ error }}</span>
      <button type="button" class="md-link" :disabled="running" @click="load">重试</button>
      <button
        v-if="subOnlyID && !staleSubscription"
        type="button"
        class="md-link"
        :disabled="running"
        data-testid="delete-sub-only"
        @click="removeSubOnly">
        只删除订阅
      </button>
    </div>

    <template v-else-if="result">
      <div
        class="pt-note md-note"
        :class="resultFailed(result) ? 'pt-note--warn' : 'pt-note--ok'"
        data-testid="delete-result">
        <PtIcon
          :name="resultFailed(result) ? 'triangle-alert' : 'circle-check'"
          :size="14"
          class="pt-note__icon" />
        <span>{{ resultText(result) }}</span>
      </div>
      <ul class="md-steps" data-testid="delete-steps">
        <li
          v-for="(st, i) in result.steps"
          :key="i"
          class="md-step"
          :class="{ 'is-fail': !st.ok }"
          data-testid="delete-step">
          <PtIcon :name="st.ok ? 'circle-check' : 'circle-x'" :size="14" class="md-step__icon" />
          <span class="md-step__kind">{{ stepKindLabel(st.kind) }}</span>
          <span class="md-step__body">
            <span class="md-step__target">{{ st.target }}</span>
            <span class="md-step__msg">{{ st.message }}</span>
          </span>
        </li>
        <li
          v-for="st in result.links?.steps ?? []"
          :key="`link-${st.path}`"
          class="md-step"
          :class="{ 'is-fail': !st.ok && !st.skipped, 'is-skip': !st.ok && st.skipped }"
          data-testid="delete-link-step">
          <PtIcon
            :name="st.ok ? 'circle-check' : st.skipped ? 'shield' : 'circle-x'"
            :size="14"
            class="md-step__icon" />
          <span class="md-step__kind">硬链接</span>
          <span class="md-step__body">
            <span class="md-step__target">{{ st.path }}</span>
            <span class="md-step__msg">{{ st.message }}</span>
          </span>
        </li>
      </ul>
      <div v-if="purged" class="md-purged" data-testid="delete-purged">
        <div class="md-row__title" data-testid="delete-freed">{{ purged.freed }}</div>
        <div
          v-for="l in purged.left"
          :key="l"
          class="md-row__sub is-warn"
          data-testid="delete-left">
          {{ l }}
        </div>
      </div>
    </template>

    <template v-else-if="preview && choice && files">
      <div v-if="showModes" class="md-modes" data-testid="delete-modes">
        <el-segmented
          :model-value="mode"
          :options="modes"
          block
          aria-label="删除方式"
          data-testid="delete-mode"
          @change="(v: string | number | boolean) => setMode(v as DeleteMode)" />
        <div class="md-row__sub md-modes__desc" data-testid="delete-mode-desc">
          {{ modeDesc(mode) }}
        </div>
      </div>
      <div
        v-if="preview.errors.length"
        class="pt-note pt-note--warn md-note"
        data-testid="delete-warn">
        <PtIcon name="triangle-alert" :size="14" class="pt-note__icon" />
        <span>有几部分没读到：{{ preview.errors.join("；") }}</span>
      </div>
      <div v-if="issuesText" class="pt-note md-note" data-testid="delete-issues">
        <PtIcon name="info" :size="14" class="pt-note__icon" />
        <span>{{ issuesText }}</span>
      </div>

      <!-- 库里的文件：勾选框、说明、「看文件」展开清单；导入前就有的文件另外勾 -->
      <section class="md-sec md-sec--files" data-testid="delete-files">
        <div class="md-row">
          <el-checkbox
            v-model="choice.files"
            class="md-check"
            :disabled="!files.enabled || mode !== 'custom'"
            aria-label="删除库里的文件"
            data-testid="delete-files-check" />
          <div class="md-row__text">
            <div class="md-row__title">删除库里的文件</div>
            <div class="md-row__sub">{{ files.line }}</div>
            <div v-for="n in files.notes" :key="n" class="md-row__sub">{{ n }}</div>
            <div
              v-if="(mode === 'downloader' || mode === 'subscription') && preview.files.length"
              class="md-row__sub"
              data-testid="delete-files-kept">
              {{
                mode === "downloader" ? "下载器删除" : "只删订阅"
              }}不动库里的文件：要腾出空间，用「彻底删除」
            </div>
          </div>
          <button
            v-if="preview.files.length"
            type="button"
            class="md-link md-row__more"
            :aria-expanded="showFiles"
            data-testid="delete-files-more"
            @click="showFiles = !showFiles">
            {{ showFiles ? "收起" : "看文件" }}
          </button>
        </div>
        <div v-if="existing.length" class="md-row md-row--sub" data-testid="delete-existing">
          <el-checkbox
            v-model="choice.existing"
            class="md-check"
            :disabled="mode !== 'custom'"
            aria-label="也删导入前就有的文件"
            data-testid="delete-existing-check" />
          <div class="md-row__text">
            <div class="md-row__title">也删导入前就有的文件</div>
            <div class="md-row__sub" :class="{ 'is-danger': purging }">
              {{ existingLine(preview.files) }}
            </div>
          </div>
        </div>
        <ul v-if="showFiles" class="md-files" data-testid="delete-file-list">
          <li v-for="f in preview.files" :key="f.id" class="md-file">
            <span class="md-file__path">{{ f.path }}</span>
            <span class="md-file__meta">{{ fileMeta(f) }}</span>
            <span v-for="(extra, i) in f.related_files" :key="i" class="md-file__meta">
              {{ extra.path }} · {{ relatedFileNote(extra) }}
            </span>
            <span v-if="f.note" class="md-file__meta" :class="{ 'is-warn': !f.deletable }">{{
              f.note
            }}</span>
          </li>
        </ul>
      </section>

      <!-- 彻底删除：其他位置的硬链接（后台查找，找完才能删） -->
      <section v-if="purging" class="md-sec md-sec--links" data-testid="delete-links">
        <div class="md-sec__title">其他位置的硬链接</div>
        <div
          v-if="scanError"
          class="md-row__sub is-danger md-links__line"
          data-testid="delete-links-error">
          <span>{{ scanError }}</span>
          <button type="button" class="md-link" :disabled="running" @click="load">重新查找</button>
        </div>
        <div
          v-else-if="!scanDone"
          class="md-row__sub md-links__line"
          data-testid="delete-links-progress">
          <PtIcon name="loader-circle" :size="12" class="pt-spin" />
          <span>{{ scanProgress(scan) }}</span>
        </div>
        <template v-else-if="notes">
          <div class="md-row">
            <div class="md-row__text">
              <div class="md-row__sub md-row__sub--t2" data-testid="delete-links-found">
                {{ notes.found }}
              </div>
              <div
                v-for="w in notes.warn"
                :key="w"
                class="md-row__sub is-warn"
                data-testid="delete-links-warn">
                {{ w }}
              </div>
            </div>
            <button
              v-if="links.length"
              type="button"
              class="md-link md-row__more"
              :aria-expanded="showLinks"
              data-testid="delete-links-more"
              @click="showLinks = !showLinks">
              {{ showLinks ? "收起" : "看路径" }}
            </button>
          </div>
          <div v-if="blocked" class="md-links__line">
            <button
              type="button"
              class="md-link"
              :disabled="running"
              data-testid="delete-links-retry"
              @click="load">
              重新查找
            </button>
            <span class="md-row__sub">
              重新查找会重置勾选。<template v-if="subOnlyID"
                >如需保留种子和文件，可选「只删订阅」。</template
              >
            </span>
          </div>
          <ul v-if="showLinks" class="md-files" data-testid="delete-link-list">
            <li v-for="l in links" :key="l" class="md-file">
              <span class="md-file__path">{{ l }}</span>
              <span class="md-file__meta">{{ blocked || held.has(l) ? "保留" : "删除" }}</span>
            </li>
          </ul>
        </template>
      </section>

      <!-- 种子：每台下载器上的每个种子一行，各自判断能不能删 -->
      <section class="md-sec md-sec--torrents" data-testid="delete-torrents">
        <div class="md-sec__title">种子（每台下载器分开判断）</div>
        <div v-if="!preview.torrents.length && !linked.length" class="md-row__sub md-empty">
          {{ purging && (!scanDone || blocked) ? "关联种子尚未核实" : "下载器里没有关联的种子" }}
        </div>
        <div
          v-for="t in preview.torrents"
          :key="torrentKey(t)"
          class="md-tor"
          data-testid="delete-torrent">
          <el-checkbox
            :model-value="pick(t).on"
            class="md-check"
            :disabled="mode === 'subscription' || (!t.deletable && !pick(t).force)"
            :aria-label="`删除种子 ${t.title}`"
            data-testid="delete-torrent-check"
            @update:model-value="(v: string | number | boolean) => (pick(t).on = Boolean(v))" />
          <div class="md-tor__main">
            <div class="md-row__text">
              <div class="md-row__title" :title="t.title">{{ deleteTorrentTitle(t) }}</div>
              <div v-if="t.deletable" class="md-row__sub">{{ deleteTorrentSub(t) }}</div>
              <div v-else class="md-row__sub md-guard" :title="t.protection">
                <PtIcon name="shield" :size="12" class="md-guard__icon" />
                <span>{{ protectedText(t) }}</span>
              </div>
              <div
                v-if="t.covers_more && t.more"
                class="md-row__sub"
                data-testid="delete-torrent-more">
                {{ t.more }}，默认不勾
              </div>
              <div v-if="t.library_file_ids?.length" class="md-row__sub md-guard">
                下载数据也在库里，涉及 {{ t.library_file_ids.length }} 条记录 · {{ t.path }}
              </div>
              <div
                v-if="sharedNotes[torrentKey(t)]"
                class="md-row__sub"
                data-testid="delete-torrent-shared">
                {{ sharedNotes[torrentKey(t)] }}
              </div>
            </div>
            <!-- 只删订阅时种子都不删：不给连不连数据与「仍然删除」 -->
            <div v-if="mode !== 'subscription'" class="md-tor__acts">
              <span v-if="purging && !pick(t).on" class="md-how-fixed">保留</span>
              <el-select
                v-else-if="t.deletable || pick(t).force"
                class="md-how"
                :model-value="
                  actions.get(torrentKey(t)) ?? (sharedNotes[torrentKey(t)] ? false : pick(t).data)
                "
                :disabled="Boolean(sharedNotes[torrentKey(t)]) || purging"
                aria-label="连数据一起删还是只删种子"
                data-testid="delete-torrent-how"
                @update:model-value="(v: boolean) => (pick(t).data = v)">
                <el-option :value="true" label="连数据一起删" />
                <el-option :value="false" label="只删种子" />
              </el-select>
              <el-checkbox
                v-if="!t.deletable"
                class="md-force"
                :model-value="pick(t).force"
                data-testid="delete-torrent-force"
                @update:model-value="(v: string | number | boolean) => setForce(t, Boolean(v))"
                >仍然删除</el-checkbox
              >
            </div>
          </div>
        </div>
        <!-- 彻底删除：查找到的、用着同一份文件的辅种（连数据删） -->
        <div v-for="l in linked" :key="torrentKey(l)" class="md-tor" data-testid="delete-linked">
          <el-checkbox
            :model-value="pick(l).on"
            class="md-check"
            :disabled="!l.deletable && !pick(l).force"
            :aria-label="`删除种子 ${l.name}`"
            data-testid="delete-linked-check"
            @update:model-value="(v: string | number | boolean) => (pick(l).on = Boolean(v))" />
          <div class="md-tor__main">
            <div class="md-row__text">
              <div class="md-row__title" :title="l.name">{{ linkedTitle(l) }}</div>
              <div class="md-row__sub">{{ linkedSub(l) }}</div>
              <div v-if="!l.deletable" class="md-row__sub md-guard" :title="l.protection">
                <PtIcon name="shield" :size="12" class="md-guard__icon" />
                <span>受保护：{{ l.why || l.protection || "读不到保护规则" }}</span>
              </div>
            </div>
            <div class="md-tor__acts">
              <span class="md-how-fixed">{{
                !pick(l).on ? "保留" : actions.get(torrentKey(l)) ? "连数据一起删" : "只删种子"
              }}</span>
              <el-checkbox
                v-if="!l.deletable"
                class="md-force"
                :model-value="pick(l).force"
                data-testid="delete-linked-force"
                @update:model-value="(v: string | number | boolean) => setForce(l, Boolean(v))"
                >仍然删除</el-checkbox
              >
            </div>
          </div>
        </div>
      </section>

      <!-- 订阅：暂停（默认）、删除、保留；没有订阅时不显示 -->
      <section
        v-if="preview.subscriptions.length"
        class="md-sec md-sec--subs"
        data-testid="delete-subscription">
        <div class="md-sec__title">订阅</div>
        <el-radio-group v-model="choice.subscription" class="md-subs">
          <div v-for="o in subOptions" :key="o.value" class="md-row md-sub">
            <el-radio
              :value="o.value"
              class="md-check"
              :aria-label="o.label"
              :data-testid="`delete-sub-${o.value}`" />
            <div class="md-row__text md-sub__text" @click="choice.subscription = o.value">
              <div class="md-row__title" :class="{ 'is-on': choice.subscription === o.value }">
                {{ o.label }}
              </div>
              <div class="md-row__sub">{{ o.desc }}</div>
            </div>
          </div>
        </el-radio-group>
      </section>

      <!-- 会删掉这些位置的内容：库里的目录、种子的数据、辅种与其他位置的链接；不删的另写「这次留着」 -->
      <section v-if="where" class="md-sec md-sec--where" data-testid="delete-where">
        <div class="md-sec__title">会删掉这些位置的内容</div>
        <div v-if="where.conflict" class="md-row__sub is-danger" data-testid="delete-path-conflict">
          选中的库文件与下载数据在同一位置。请核对「看文件」和种子选项，不能同时删除和保留该位置。
        </div>
        <div
          v-else-if="!where.del.length && !where.pending"
          class="md-row__sub md-empty"
          data-testid="delete-where-none">
          不删任何文件
        </div>
        <div
          v-for="(l, i) in where.del"
          :key="`del-${i}`"
          class="md-where"
          data-testid="delete-where-row">
          <div class="md-where__head">
            <span class="md-row__title">{{ l.label }}</span>
            <span class="md-file__meta">{{ l.meta }}</span>
          </div>
          <div class="md-file__path">{{ l.path }}</div>
        </div>
        <div v-if="where.pending" class="md-row__sub md-empty" data-testid="delete-where-pending">
          其他位置的硬链接：查找完才知道
        </div>
        <template v-if="where.keep.length">
          <div class="md-sec__title md-where__keep">这次留着</div>
          <div
            v-for="(l, i) in where.keep"
            :key="`keep-${i}`"
            class="md-where"
            data-testid="delete-where-keep">
            <div class="md-where__head">
              <span class="md-row__title">{{ l.label }}</span>
              <span class="md-file__meta">{{ l.meta }}</span>
            </div>
            <div class="md-file__path">{{ l.path }}</div>
          </div>
        </template>
      </section>
    </template>

    <template #footer>
      <span v-if="!result && summary" class="md-summary" data-testid="delete-summary">{{
        summary
      }}</span>
      <span v-else class="md-summary" />
      <el-button v-if="result" type="primary" data-testid="delete-close" @click="visible = false"
        >关闭</el-button
      >
      <template v-else>
        <el-button @click="visible = false">取消</el-button>
        <el-button
          type="danger"
          :loading="running"
          :disabled="!ready"
          data-testid="delete-run"
          @click="run"
          >删除</el-button
        >
      </template>
    </template>
  </el-dialog>
</template>

<style scoped>
.md-state {
  display: flex;
  gap: 8px;
  align-items: center;
  padding: 24px 0;
  font-size: var(--pt-fz-body);
  color: var(--pt-t2);
}

.md-note {
  margin-top: 13px;
}

.md-link {
  padding: 0;
  font: inherit;
  font-size: var(--pt-fz-sm);
  font-weight: 500;
  line-height: 1.3;
  color: var(--pt-p);
  white-space: nowrap;
  cursor: pointer;
  background: none;
  border: 0;
}

.md-link:hover {
  text-decoration: underline;
}

/* 一块（库里的文件、种子、订阅）之间是 552 宽的分隔；块的标题 11/700 t3（画板 03 的片段） */
.md-sec {
  padding-top: 11px;
  border-bottom: 1px solid var(--pt-border);
}

.md-sec:last-child {
  border-bottom: 0;
}

.md-sec--files {
  padding: 13px 0 15px;
}

.md-sec--torrents {
  padding-bottom: 7px;
}

.md-sec--subs {
  padding-bottom: 25px;
}

.md-sec--where {
  padding-bottom: 13px;
}

.md-where {
  display: flex;
  flex-direction: column;
  gap: 2px;
  min-width: 0;
  padding: 4px 0;
}

.md-where__head {
  display: flex;
  flex-wrap: wrap;
  gap: 4px 8px;
  align-items: baseline;
}

.md-where__keep {
  margin-top: 10px;
}

.md-sec__title {
  margin-bottom: 8px;
  font-size: var(--pt-fz-label);
  font-weight: 700;
  line-height: 1.3;
  color: var(--pt-t3);
}

/* 勾选框 14 在左，文字从 x 46 起（框 14 加 8） */
.md-row {
  display: flex;
  gap: 8px;
  align-items: flex-start;
  min-width: 0;
}

.md-row--sub {
  margin: 10px 0 0 22px;
}

.md-check.el-checkbox,
.md-check.el-radio {
  flex: none;
  height: 14px;
  margin: 4px 0 0;
}

/* 单选没有自己的字（标题在右边的文字块里）：空的 label 不占位 */
.md-check.el-radio :deep(.el-radio__label) {
  display: none;
}

.md-row__text {
  display: flex;
  flex: 1 1 auto;
  flex-direction: column;
  min-width: 0;
}

/* 标题 19 高、说明在 y + 20、15 高：一行 35（画板 03 的片段的行高；手机字号大一档时改回按比例） */
.md-row__title {
  font-size: var(--pt-fz-body);
  font-weight: 500;
  line-height: 19px;
  color: var(--pt-t1);
  overflow-wrap: anywhere;
}

.md-row__sub {
  margin-top: 1px;
  font-size: var(--pt-fz-label);
  line-height: 15px;
  color: var(--pt-t3);
  overflow-wrap: anywhere;
}

.md-row__more {
  flex: none;
  margin-top: 2px;
}

.md-empty {
  margin: 0 0 7px;
}

.md-files {
  display: flex;
  flex-direction: column;
  gap: 6px;
  margin: 10px 0 0 22px;
  padding: 8px 0 0;
  list-style: none;
  border-top: 1px dashed var(--pt-border);
}

.md-file {
  display: flex;
  flex-direction: column;
  gap: 1px;
  min-width: 0;
}

.md-file__path {
  font-size: var(--pt-fz-sm);
  color: var(--pt-t1);
  word-break: break-all;
}

.md-file__meta {
  font-size: var(--pt-fz-label);
  color: var(--pt-t3);
}

.md-file__meta.is-warn {
  color: var(--pt-warn);
}

/* 种子：一行 54（标题、说明 35，下 11 是从 x 46 起的分隔，再 7 到下一行），最后一行没有分隔 */
.md-tor {
  display: flex;
  gap: 8px;
  align-items: flex-start;
  margin-bottom: 7px;
}

.md-tor__main {
  display: flex;
  flex: 1 1 auto;
  gap: 12px;
  align-items: flex-start;
  min-width: 0;
  padding-bottom: 11px;
  border-bottom: 1px solid var(--pt-border);
}

.md-tor:last-child .md-tor__main {
  border-bottom: 0;
}

.md-guard {
  display: flex;
  gap: 4px;
  align-items: center;
  color: var(--pt-warn);
}

.md-guard__icon {
  flex: none;
}

.md-tor__acts {
  display: flex;
  flex: none;
  gap: 8px;
  align-items: center;
  margin-top: 2px;
}

/* 「连数据一起删 / 只删种子」：120×28，字 12、左右 10（画板 03 的片段） */
.md-how {
  width: 120px;
}

.md-how :deep(.el-select__wrapper) {
  min-height: 28px;
  padding: 0 10px;
  font-size: var(--pt-fz-sm);
  line-height: 20px;
}

/* 「仍然删除」：框在 492、字在 512，字的右边离内容边 16（画板 03 的片段） */
.md-force.el-checkbox {
  --el-checkbox-font-size: var(--pt-fz-sm);
  --el-checkbox-text-color: var(--pt-t2);

  height: 28px;
  margin-right: 16px;
}

.md-force :deep(.el-checkbox__label) {
  padding-left: 6px;
}

/* 订阅：三个单选，一行 46（标题 13、说明 11.5），选中的标题 500 */
.md-subs {
  display: flex;
  flex-direction: column;
  gap: 11px;
  align-items: stretch;
}

.md-sub__text {
  cursor: pointer;
}

.md-sub .md-row__title {
  font-weight: 400;
}

.md-sub .md-row__title.is-on {
  font-weight: 500;
}

/* 删除方式：三段（下载器删除 / 彻底删除 / 自定义）占满一行，下面一句说明 */
.md-modes {
  padding-top: 13px;
}

.md-modes__desc {
  margin-top: 6px;
}

.md-row__sub.is-warn {
  color: var(--pt-warn);
}

.md-row__sub.is-danger {
  color: var(--pt-dang);
}

.md-row__sub--t2 {
  color: var(--pt-t2);
}

/* 其他位置的硬链接：查找中一行进度，找完一行结果，下面是看不到的、没找完的提醒 */
.md-sec--links {
  padding-bottom: 13px;
}

.md-links__line {
  display: flex;
  gap: 6px;
  align-items: center;
}

/* 关联种子固定连数据删：和「连数据一起删」的下拉一样宽，字 12 */
.md-how-fixed {
  width: 120px;
  font-size: var(--pt-fz-sm);
  line-height: 28px;
  color: var(--pt-t2);
  text-align: center;
}

/* 彻底删除的结果：腾出了多少，没腾出来的写明 */
.md-purged {
  display: flex;
  flex-direction: column;
  gap: 4px;
  margin: 0 0 13px;
}

/* 页脚：摘要在左，跟着勾选变 */
.md-summary {
  flex: 1 1 auto;
  min-width: 0;
  margin-right: auto;
  font-size: var(--pt-fz-sm);
  line-height: 1.4;
  color: var(--pt-t2);
  /* el-dialog 的页脚默认右对齐：摘要从左边写起 */
  text-align: left;
}

/* 删完以后的每一步 */
.md-steps {
  display: flex;
  flex-direction: column;
  margin: 12px 0 13px;
  padding: 0;
  list-style: none;
}

.md-step {
  display: flex;
  gap: 8px;
  align-items: flex-start;
  min-width: 0;
  padding: 8px 0;
  border-bottom: 1px solid var(--pt-border);
}

.md-step:last-child {
  border-bottom: 0;
}

.md-step__icon {
  flex: none;
  margin-top: 2px;
  color: var(--pt-ok);
}

.md-step.is-fail .md-step__icon {
  color: var(--pt-dang);
}

/* 有意不删的链接（还有种子在用等）：不算没做成，用中性色 */
.md-step.is-skip .md-step__icon {
  color: var(--pt-t3);
}

.md-step__kind {
  flex: none;
  width: 44px;
  font-size: var(--pt-fz-sm);
  line-height: 1.5;
  color: var(--pt-t3);
}

.md-step__body {
  display: flex;
  flex: 1 1 auto;
  flex-direction: column;
  min-width: 0;
}

.md-step__target {
  font-size: var(--pt-fz-body);
  line-height: 1.4;
  color: var(--pt-t1);
  word-break: break-all;
}

.md-step__msg {
  font-size: var(--pt-fz-label);
  line-height: 1.3;
  color: var(--pt-t3);
}

.md-step.is-fail .md-step__msg {
  color: var(--pt-dang);
}

@media (max-width: 768px) {
  .md-links__line .md-link {
    min-height: 44px;
  }

  .md-summary {
    flex-basis: 100%;
  }

  .md-row__title {
    line-height: 1.4;
  }

  .md-row__sub {
    margin-top: 2px;
    line-height: 1.3;
  }
}
</style>

<style>
/*
 * 删除弹窗的外框（画板 03 的片段）：页头 56（标题 16/700，关闭在右边 24 以内）、正文左右 24、页脚 60。
 * el-dialog 会 teleport 到 body，挂在全局层；只改这一个弹窗，别的弹窗还是 atoms.css 的 42 高页头。
 */
.md-dialog.el-dialog .el-dialog__header {
  height: 57px;
  padding: 0 24px;
}

.md-dialog.el-dialog .el-dialog__title {
  font-size: var(--pt-fz-h2);
  font-weight: 700;
  line-height: 1.3;
}

.md-dialog.el-dialog .el-dialog__headerbtn {
  width: 64px;
  height: 56px;
}

.md-dialog.el-dialog .el-dialog__body {
  padding: 0 24px;
}

.md-dialog.el-dialog .el-dialog__footer {
  height: 60px;
  padding: 0 24px;
}

.md-dialog.el-dialog .el-dialog__footer .el-button {
  min-width: 72px;
  margin-left: 0;
}

/* 手机是全屏页：不留边、不要圆角；左右 16（375 − 32），页脚能放两行（摘要一行、按钮一行） */
.md-dialog.el-dialog.is-fullscreen {
  max-height: none;
  height: 100%;
  border: 0;
  border-radius: 0;
}

@media (max-width: 768px) {
  .md-dialog.el-dialog .el-dialog__header,
  .md-dialog.el-dialog .el-dialog__body {
    padding-right: 16px;
    padding-left: 16px;
  }

  .md-dialog.el-dialog .el-dialog__footer {
    flex-wrap: wrap;
    height: auto;
    padding: 10px 16px calc(10px + env(safe-area-inset-bottom));
  }
}
</style>
