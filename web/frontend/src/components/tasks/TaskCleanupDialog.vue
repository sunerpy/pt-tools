<script setup lang="ts">
/*
 * 任务列表的「清理记录」：自动清理的保留天数，和按天数立即清理（先预览，再确认清理）。
 *
 * 规则在后端（internal/taskrecord）：只删 pt-tools 里的记录（任务列表与暂停任务页的归档），不碰下载器里的种子和文件；
 * 能删的是没推送过的记录，和种子已经不在任何启用的下载器里的记录。种子还在下载器里、下载器读不出来或停用了、
 * 推送还在记账的记录留着，结果里按原因写明。
 */
import { ElMessage, ElMessageBox } from "element-plus";
import { computed, ref, watch } from "vue";

import { type TaskCleanupAutoRun, type TaskCleanupResult, tasksApi } from "@/api";
import PtIcon from "@/components/PtIcon";
import { useIsMobile } from "@/composables/useIsMobile";
import {
  autoRunText,
  countsText,
  downloaderErrorText,
  keptLabel,
  recentText,
} from "@/utils/taskCleanup";

const props = defineProps<{ modelValue: boolean }>();
const emit = defineEmits<{
  "update:modelValue": [open: boolean];
  /** 真删过一次（不管删了几条）：任务列表要重新加载 */
  cleaned: [result: TaskCleanupResult];
}>();

const DEFAULT_DAYS = 30;
const MAX_DAYS = 3650;

const isMobile = useIsMobile();
const visible = computed({
  get: () => props.modelValue,
  set: (v: boolean) => emit("update:modelValue", v),
});

/* ---- 自动清理 ---- */
const loadingSettings = ref(false);
const settingsError = ref("");
/** 库里存着的保留天数（0 = 不自动清理）；null = 还没读到 */
const savedDays = ref<number | null>(null);
const autoOn = ref(true);
const autoDays = ref(DEFAULT_DAYS);
const saving = ref(false);
/** 上次自动清理的结果；null 是这次启动以来还没跑过 */
const lastAutoRun = ref<TaskCleanupAutoRun | null>(null);
/* 读到设置以后才写：开着自动清理，或者关掉以前跑过一轮 */
const showLastAuto = computed(
  () => savedDays.value !== null && (savedDays.value > 0 || lastAutoRun.value !== null),
);
const wantedDays = computed(() => (autoOn.value ? autoDays.value || DEFAULT_DAYS : 0));
const settingsDirty = computed(
  () => savedDays.value !== null && wantedDays.value !== savedDays.value,
);

/* ---- 立即清理 ---- */
const olderThanDays = ref(DEFAULT_DAYS);
const includeArchive = ref(true);
const previewing = ref(false);
const cleaning = ref(false);
/** 最近一次预览（dry_run）或清理的结果 */
const report = ref<TaskCleanupResult | null>(null);
const reportError = ref("");

const canClean = computed(() => Boolean(report.value?.dry_run && report.value.deleted > 0));
/** 不在这次范围里的条数（最近有变动的）；天数还能调小时提示一句 */
const recentLine = computed(() => {
  const r = report.value;
  const text = r ? recentText(r) : "";
  if (!text) return "";
  return r && r.older_than_days > 1
    ? `${text}。把天数调小再预览，能看到其中有多少能删。`
    : `${text}。`;
});
const cleanLabel = computed(() =>
  report.value?.dry_run && report.value.deleted > 0 ? `清理 ${report.value.deleted} 条` : "清理",
);

watch(
  () => props.modelValue,
  (open) => {
    if (open) void loadSettings();
  },
  { immediate: true },
);

/* 换了天数或是否清归档，旧的预览就对不上了：作废，要清理得重新预览 */
watch([olderThanDays, includeArchive], () => {
  report.value = null;
  reportError.value = "";
});

async function loadSettings() {
  loadingSettings.value = true;
  settingsError.value = "";
  try {
    const s = await tasksApi.cleanupSettings();
    savedDays.value = s.retention_days;
    lastAutoRun.value = s.last_auto_run ?? null;
    autoOn.value = s.retention_days > 0;
    autoDays.value = s.retention_days > 0 ? s.retention_days : DEFAULT_DAYS;
    olderThanDays.value = autoDays.value;
  } catch (e) {
    savedDays.value = null;
    settingsError.value = (e as Error).message || "读取自动清理设置失败";
  } finally {
    loadingSettings.value = false;
    // 打开弹窗时清掉上一次的结果（上面改 olderThanDays 也会清，但天数没变时不触发）
    report.value = null;
    reportError.value = "";
  }
}

async function saveSettings() {
  saving.value = true;
  try {
    const s = await tasksApi.saveCleanupSettings({ retention_days: wantedDays.value });
    savedDays.value = s.retention_days;
    lastAutoRun.value = s.last_auto_run ?? null;
    ElMessage.success(
      s.retention_days > 0 ? `已开启自动清理，保留 ${s.retention_days} 天` : "已关闭自动清理",
    );
  } catch (e) {
    ElMessage.error((e as Error).message || "保存自动清理设置失败");
  } finally {
    saving.value = false;
  }
}

async function runPreview() {
  previewing.value = true;
  reportError.value = "";
  try {
    report.value = await tasksApi.cleanup({
      older_than_days: olderThanDays.value || DEFAULT_DAYS,
      include_archive: includeArchive.value,
      dry_run: true,
    });
  } catch (e) {
    report.value = null;
    reportError.value = (e as Error).message || "预览失败";
  } finally {
    previewing.value = false;
  }
}

async function runClean() {
  const p = report.value;
  if (!p?.dry_run || p.deleted <= 0) return;
  try {
    await ElMessageBox.confirm(
      `删掉最后一次变动在 ${p.older_than_days} 天以前的 ${p.deleted} 条记录（清理时按当时的情况再判断一次，条数可能略有出入）。` +
        "只删 pt-tools 里的记录，不动下载器里的种子和文件；删了不能恢复。",
      "确认清理任务记录",
      { type: "warning", confirmButtonText: "清理", cancelButtonText: "取消" },
    );
  } catch {
    return;
  }
  cleaning.value = true;
  reportError.value = "";
  try {
    const res = await tasksApi.cleanup({
      older_than_days: p.older_than_days,
      include_archive: p.include_archive,
      dry_run: false,
    });
    report.value = res;
    ElMessage.success(
      `清理完成，删掉 ${res.deleted} 条记录${res.kept_total > 0 ? `，留着 ${res.kept_total} 条` : ""}`,
    );
    emit("cleaned", res);
  } catch (e) {
    reportError.value = (e as Error).message || "清理失败";
  } finally {
    cleaning.value = false;
  }
}
</script>

<template>
  <el-dialog
    v-model="visible"
    class="pt-dialog"
    title="清理任务记录"
    :width="isMobile ? '94%' : '560px'"
    append-to-body
    align-center
    data-testid="task-cleanup-dialog">
    <div v-loading="loadingSettings" class="tc">
      <div class="pt-note">
        <PtIcon name="info" :size="14" class="pt-note__icon" />
        <span>
          只删 pt-tools
          里的记录（任务列表与暂停任务页的归档），不动下载器里的种子和文件。能删的是没推送过的记录，和种子已经不在任何启用的下载器里的记录；种子还在下载器里的记录留着，免费结束暂停、自动删种和
          H&amp;R 保护要靠它认出种子。
        </span>
      </div>

      <div v-if="settingsError" class="pt-note pt-note--dang" data-testid="tc-settings-error">
        <PtIcon name="triangle-alert" :size="14" class="pt-note__icon" />
        <span>{{ settingsError }}</span>
        <el-button link type="primary" @click="loadSettings">重试</el-button>
      </div>

      <el-form class="pt-form tc__form" label-position="top" @submit.prevent>
        <div class="field-head">自动清理</div>
        <el-form-item label="自动清理旧记录">
          <el-switch v-model="autoOn" :disabled="savedDays === null" data-testid="tc-auto" />
          <div class="field-tip">
            {{
              autoOn
                ? "每 6 小时随归档清一次（程序启动时也清一次），规则同下面的「立即清理」，归档一起清。"
                : "关着：记录一直留着，只能在这里手动清理。"
            }}
          </div>
        </el-form-item>
        <el-form-item v-if="autoOn" label="保留天数">
          <el-input-number
            v-model="autoDays"
            :min="1"
            :max="MAX_DAYS"
            :step="1"
            step-strictly
            :value-on-clear="DEFAULT_DAYS"
            :disabled="savedDays === null"
            data-testid="tc-auto-days" />
          <div class="field-tip">最后一次变动早于这么多天的记录才清。</div>
        </el-form-item>
        <el-button
          type="primary"
          :disabled="!settingsDirty"
          :loading="saving"
          data-testid="tc-save"
          @click="saveSettings">
          保存自动清理设置
        </el-button>
        <div
          v-if="showLastAuto"
          class="tc__last"
          :class="{ 'is-error': lastAutoRun?.error }"
          data-testid="tc-last-auto">
          <PtIcon name="history" :size="14" />
          <span>{{ autoRunText(lastAutoRun) }}</span>
        </div>

        <div class="field-head">立即清理</div>
        <el-form-item label="清理几天以前的记录">
          <el-input-number
            v-model="olderThanDays"
            :min="1"
            :max="MAX_DAYS"
            :step="1"
            step-strictly
            :value-on-clear="DEFAULT_DAYS"
            data-testid="tc-days" />
          <div class="field-tip">按最后一次变动算：入库、检查、推送、下载完成里最晚的那个。</div>
        </el-form-item>
        <el-checkbox v-model="includeArchive" class="tc__archive" data-testid="tc-archive">
          同时清理归档记录（暂停任务页的「历史归档」）
        </el-checkbox>
      </el-form>

      <div class="tc__acts">
        <el-button
          :loading="previewing"
          :disabled="cleaning"
          data-testid="tc-preview"
          @click="runPreview">
          <PtIcon name="eye" :size="14" /><span>预览</span>
        </el-button>
        <el-button
          type="danger"
          :disabled="!canClean || previewing"
          :loading="cleaning"
          data-testid="tc-run"
          @click="runClean">
          <PtIcon name="trash-2" :size="14" /><span>{{ cleanLabel }}</span>
        </el-button>
        <span v-if="!report && !reportError" class="tc__hint">先预览，看清会删哪些再清理</span>
      </div>

      <div v-if="reportError" class="pt-note pt-note--dang" data-testid="tc-error">
        <PtIcon name="triangle-alert" :size="14" class="pt-note__icon" />
        <span>{{ reportError }}</span>
      </div>

      <div v-if="report" class="tc__report" data-testid="tc-report">
        <div class="tc__line">
          <strong>{{ report.dry_run ? "能删" : "删掉了" }} {{ report.deleted }} 条</strong>
          <span>：任务列表 {{ countsText(report.active) }}</span>
          <span v-if="report.include_archive">；归档 {{ countsText(report.archive) }}</span>
        </div>
        <div v-if="recentLine" class="tc__line" data-testid="tc-recent">{{ recentLine }}</div>
        <div v-if="report.kept_total > 0" class="tc__line" data-testid="tc-kept">
          <span>留着 {{ report.kept_total }} 条：</span>
          <span v-for="(k, i) in report.kept" :key="k.reason" :title="k.text">
            {{ i > 0 ? " · " : "" }}{{ keptLabel(k) }} {{ k.count }} 条
          </span>
        </div>
        <div
          v-for="e in report.downloader_errors"
          :key="`${e.id}-${e.name}`"
          class="pt-note pt-note--warn"
          data-testid="tc-dl-error">
          <PtIcon name="triangle-alert" :size="14" class="pt-note__icon" />
          <span>{{ downloaderErrorText(e) }}。已推送的记录这次都留着，下载器恢复以后再清。</span>
        </div>
      </div>
    </div>
    <template #footer>
      <el-button @click="visible = false">关闭</el-button>
    </template>
  </el-dialog>
</template>

<style scoped>
.tc {
  display: flex;
  flex-direction: column;
  gap: 12px;
}

.tc__form .el-form-item {
  margin-bottom: var(--pt-space-3);
}

/* 复选框的文字长：el-checkbox 默认不换行，手机上会冲出弹窗、弹窗里出横向滚动条 */
.tc__archive {
  height: auto;
  margin-right: 0;
  white-space: normal;
}

.tc__archive :deep(.el-checkbox__label) {
  line-height: 20px;
}

.tc__acts {
  display: flex;
  flex-wrap: wrap;
  gap: 8px;
  align-items: center;
}

.tc__hint {
  font-size: var(--pt-fz-sm);
  color: var(--pt-t3);
}

.tc__last {
  display: flex;
  gap: 6px;
  align-items: flex-start;
  /* 下面紧跟「立即清理」的分隔线：留出和字段之间一样的距离 */
  margin: var(--pt-space-2) 0 var(--pt-space-3);
  font-size: var(--pt-fz-sm);
  line-height: var(--pt-lh-body);
  color: var(--pt-t3);
}

.tc__last .pt-icon {
  flex: none;
  margin-top: 3px;
}

.tc__last.is-error {
  color: var(--pt-dang);
}

.tc__report {
  display: flex;
  flex-direction: column;
  gap: 8px;
  padding: 10px 12px;
  font-size: var(--pt-fz-sm);
  line-height: var(--pt-lh-body);
  color: var(--pt-t2);
  background: var(--pt-hover);
  border-radius: var(--pt-r-lg);
}

.tc__line strong {
  font-weight: 600;
  color: var(--pt-t1);
}
</style>
