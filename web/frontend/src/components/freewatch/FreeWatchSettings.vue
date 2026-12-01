<script setup lang="ts">
/*
 * 等免费的设置（#935 P2）：最多同时在等几条、最长等几天、登记时默认等几天、每个站点每小时最多请求几次（读详情与
 * 搜索订阅的搜索）、还没免费时隔多久再看。
 * 只发改过的项；范围来自接口的 limits。
 */
import { freeWatchApi, type FreeWatchSettings, type FreeWatchSettingsUpdate } from "@/api";
import PtIcon from "@/components/PtIcon";
import PtDataState from "@/components/ui/PtDataState.vue";
import PtPanel from "@/components/ui/PtPanel.vue";
import { ElMessage } from "element-plus";
import { computed, onMounted, ref } from "vue";

const emit = defineEmits<{ (e: "saved", v: FreeWatchSettings): void }>();

type Key =
  | "max_watching"
  | "max_days"
  | "default_days"
  | "site_hourly_requests"
  | "recheck_minutes";
const KEYS: Key[] = [
  "max_watching",
  "max_days",
  "default_days",
  "site_hourly_requests",
  "recheck_minutes",
];

const current = ref<FreeWatchSettings | null>(null);
/** 清空一个数字框时 el-input-number 给 null */
const form = ref<Record<Key, number | null>>({
  max_watching: 200,
  max_days: 30,
  default_days: 7,
  site_hourly_requests: 120,
  recheck_minutes: 30,
});
const loading = ref(false);
const error = ref("");
const saving = ref(false);

function fill(st: FreeWatchSettings) {
  current.value = st;
  form.value = {
    max_watching: st.max_watching,
    max_days: st.max_days,
    default_days: st.default_days,
    site_hourly_requests: st.site_hourly_requests,
    recheck_minutes: st.recheck_minutes,
  };
}

async function reload() {
  loading.value = true;
  error.value = "";
  try {
    fill(await freeWatchApi.settings());
  } catch (e) {
    error.value = (e as Error)?.message || "读取设置失败";
  } finally {
    loading.value = false;
  }
}

const limit = (k: Key): [number, number] => current.value?.limits?.[k] ?? [1, 100000];

/** 默认等待天数不超过最长等待天数（服务端同样不收） */
const defaultDaysMax = computed(() => {
  const hi = limit("default_days")[1];
  const most = form.value.max_days;
  return most !== null && Number.isFinite(most) ? Math.min(hi, most) : hi;
});
/**
 * 最长天数改完（失焦、回车、点上下箭头）以后，默认天数比它大时跟着改小。不跟着 v-model 改：el-input-number 每敲一个字
 * 都更新 v-model，把 30 改成 20 时中间的 2 会把默认天数改成 2。
 */
function clampDefaultDays() {
  const most = form.value.max_days;
  const d = form.value.default_days;
  if (most !== null && Number.isFinite(most) && d !== null && d > most)
    form.value.default_days = most;
}

/** 清空了的数字框（el-input-number 清空以后是 null）：不能保存，不然发出去的 null 服务端当作没带 */
const blank = computed(() =>
  KEYS.some((k) => {
    const v = form.value[k];
    return v === null || !Number.isFinite(v);
  }),
);

/** 改过的项（只发这些） */
const changed = computed<FreeWatchSettingsUpdate>(() => {
  const out: FreeWatchSettingsUpdate = {};
  if (!current.value) return out;
  for (const k of KEYS) {
    const v = form.value[k];
    if (v === null || !Number.isFinite(v)) continue;
    if (v !== current.value[k]) out[k] = v;
  }
  return out;
});
const dirty = computed(() => Object.keys(changed.value).length > 0);

async function save() {
  if (!dirty.value || blank.value || saving.value) return;
  saving.value = true;
  try {
    const st = await freeWatchApi.saveSettings(changed.value);
    fill(st);
    // 表单已经是服务端刚回的设置：「刷新失败，下面是上次读到的」不再成立
    error.value = "";
    emit("saved", st);
    ElMessage.success("设置已保存");
  } catch (e) {
    ElMessage.error((e as Error)?.message || "保存设置失败");
  } finally {
    saving.value = false;
  }
}

defineExpose({ reload });
onMounted(reload);
</script>

<template>
  <PtPanel title="等免费设置" icon="settings">
    <PtDataState
      v-if="!current"
      :state="loading ? 'loading' : 'error'"
      :sub="error"
      data-testid="fw-settings-state" />
    <div
      v-if="current && error"
      class="pt-note pt-note--warn fw-note"
      data-testid="fw-settings-stale">
      <PtIcon name="triangle-alert" :size="14" class="pt-note__icon" />
      <span>刷新失败：{{ error }}。下面是上次读到的。</span>
    </div>
    <el-form v-if="current" class="pt-form fw-settings" label-position="top" @submit.prevent>
      <el-form-item label="最多同时在等">
        <span class="fw-num">
          <el-input-number
            v-model="form.max_watching"
            :min="limit('max_watching')[0]"
            :max="limit('max_watching')[1]"
            :step="10"
            :precision="0"
            controls-position="right"
            aria-label="最多同时在等"
            data-testid="fw-set-max-watching" />
          <span>条</span>
        </span>
        <div class="field-tip">
          现在在等 {{ current.watching }} 条。改小不影响已经在等的，只是满了不能再登记。
        </div>
      </el-form-item>
      <el-form-item label="最长等待天数">
        <span class="fw-num">
          <el-input-number
            v-model="form.max_days"
            :min="limit('max_days')[0]"
            :max="limit('max_days')[1]"
            :precision="0"
            controls-position="right"
            aria-label="最长等待天数"
            data-testid="fw-set-max-days"
            @change="clampDefaultDays" />
          <span>天</span>
        </span>
        <div class="field-tip">
          一条最多等多久（最多一年）：馒头这类站点的站免可能一个月都凑不够。改小不缩短已有记录的到期时间。
        </div>
      </el-form-item>
      <el-form-item label="默认等待天数">
        <span class="fw-num">
          <el-input-number
            v-model="form.default_days"
            :min="limit('default_days')[0]"
            :max="defaultDaysMax"
            :precision="0"
            controls-position="right"
            aria-label="默认等待天数"
            data-testid="fw-set-default-days" />
          <span>天</span>
        </span>
        <div class="field-tip">
          登记时不另外选天数就等这么久，不超过最长等待天数。等免费存在数据库里，重启、升级以后照常接着等。
        </div>
      </el-form-item>
      <el-form-item label="每个站点每小时最多请求几次">
        <span class="fw-num">
          <el-input-number
            v-model="form.site_hourly_requests"
            :min="limit('site_hourly_requests')[0]"
            :max="limit('site_hourly_requests')[1]"
            :precision="0"
            controls-position="right"
            aria-label="每个站点每小时最多请求几次"
            data-testid="fw-set-hourly" />
          <span>次</span>
        </span>
        <div class="field-tip">
          检查一条等免费读一次种子详情，搜索订阅每搜一次也算一次；这里限制每个站点每小时的总数，读详情平均分到每
          5 分钟一轮。下种子文件不算在里面：它只在已经免费、要推送时发生。
        </div>
      </el-form-item>
      <el-form-item label="还没免费时隔多久再看">
        <span class="fw-num">
          <el-input-number
            v-model="form.recheck_minutes"
            :min="limit('recheck_minutes')[0]"
            :max="limit('recheck_minutes')[1]"
            :precision="0"
            controls-position="right"
            aria-label="还没免费时隔多久再看"
            data-testid="fw-set-recheck" />
          <span>分钟</span>
        </span>
        <div class="field-tip">
          实际间隔在设定值的 80%–120% 之间随机，一批种子不会总在同一时刻读站点。
        </div>
      </el-form-item>
      <p v-if="blank" class="fw-blank" data-testid="fw-settings-blank">
        有一项清空了，填上数字才能保存
      </p>
      <el-button
        type="primary"
        :loading="saving"
        :disabled="!dirty || blank"
        data-testid="fw-settings-save"
        @click="save"
        >保存</el-button
      >
    </el-form>
  </PtPanel>
</template>

<style scoped>
.fw-settings {
  max-width: 560px;
}

.fw-note {
  margin-bottom: 12px;
}

.fw-blank {
  margin: 0 0 8px;
  font-size: var(--pt-fz-label);
  color: var(--pt-warn);
}

.fw-num {
  display: inline-flex;
  gap: 8px;
  align-items: center;
}
</style>
