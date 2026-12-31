<script setup lang="ts">
/*
 * 恢复分享率保护：顶部提示条、站点详情横条与全局设置里的站点状态表共用。
 * 写明这个站点为什么触发、恢复以后会怎样，可选是否同时开始保护暂停的种子（默认开始，与接口的默认一致）。
 * 恢复调 POST /api/ratio-guard/{site}/resume；别处刚恢复过（409）时说明已经恢复，不算失败。
 */
import { computed, ref, watch } from "vue";
import { ElMessage } from "element-plus";

import type { RatioGuardResumeResult, RatioGuardSiteStatus } from "@/api";
import { useIsMobile } from "@/composables/useIsMobile";
import { refreshRatioGuard, resumeRatioGuard } from "@/composables/useRatioGuard";
import { formatShortDateTime } from "@/utils/format";
import { guardErrorText, isNotTripped, stoppedText, tripReasonText } from "@/utils/ratioGuard";

const props = defineProps<{
  modelValue: boolean;
  site: RatioGuardSiteStatus | null;
}>();

const emit = defineEmits<{
  "update:modelValue": [open: boolean];
  done: [result: RatioGuardResumeResult | null];
}>();

const isMobile = useIsMobile();
const visible = computed({
  get: () => props.modelValue,
  set: (v: boolean) => emit("update:modelValue", v),
});

const resumeTorrents = ref(true);
const busy = ref(false);

/** 恢复以后会怎样、恢复以前先确认什么（拼成一句，模板里不折行，免得中文里多出空格） */
const hint = computed(() =>
  props.site
    ? `已经停止新增下载的有：${stoppedText(props.site.entrances)}。恢复以后这些可以再新增下载，之后的检测从恢复的时刻开始比较。` +
      "请先确认多出的计费下载是怎么来的（例如站点的盒子规则、别的客户端在下载），处理好再恢复；原因还在的话，之后会再次触发。"
    : "",
);

/** 保护暂停着的种子：确认暂停的加上还没暂停成的（恢复时一起处理） */
const held = computed(() => (props.site ? props.site.paused + props.site.pause_pending : 0));

// 每次打开都回到默认：同时开始保护暂停的种子
watch(
  () => props.modelValue,
  (open) => {
    if (open) resumeTorrents.value = true;
  },
);

async function confirm() {
  const s = props.site;
  if (!s || busy.value) return;
  busy.value = true;
  try {
    const res = await resumeRatioGuard(s.site, held.value > 0 ? resumeTorrents.value : true);
    ElMessage.success(res.message || `${s.name} 的分享率保护已恢复`);
    visible.value = false;
    emit("done", res);
  } catch (e) {
    if (isNotTripped(e)) {
      ElMessage.info(`${s.name} 的分享率保护已经恢复了`);
      visible.value = false;
      void refreshRatioGuard();
      emit("done", null);
    } else {
      ElMessage.error(`没有恢复：${guardErrorText(e, "请求失败")}`);
    }
  } finally {
    busy.value = false;
  }
}
</script>

<template>
  <el-dialog
    v-model="visible"
    class="pt-dialog"
    title="恢复分享率保护"
    :width="isMobile ? '94%' : '480px'"
    append-to-body
    align-center
    data-testid="rg-resume-dialog">
    <template v-if="site">
      <p class="rg-resume__title">{{ site.name }}</p>
      <p class="rg-resume__reason" data-testid="rg-resume-reason">
        {{ site.tripped_at ? `${formatShortDateTime(site.tripped_at)} 触发，` : ""
        }}{{ tripReasonText(site) }}
      </p>
      <p class="rg-resume__hint">{{ hint }}</p>
      <template v-if="held > 0">
        <el-checkbox v-model="resumeTorrents" data-testid="rg-resume-torrents">
          同时开始保护暂停的 {{ held }} 个种子
        </el-checkbox>
        <p v-if="!resumeTorrents" class="rg-resume__tip" data-testid="rg-resume-keep-tip">
          这些种子保持暂停，保护不再管它们；要下载时到下载器里手动开始
        </p>
      </template>
      <p v-else class="rg-resume__tip">保护没有暂停这个站点的种子</p>
    </template>
    <template #footer>
      <el-button data-testid="rg-resume-cancel" @click="visible = false">取消</el-button>
      <el-button
        type="primary"
        :loading="busy"
        :disabled="!site"
        data-testid="rg-resume-confirm"
        @click="confirm"
        >恢复</el-button
      >
    </template>
  </el-dialog>
</template>

<style scoped>
.rg-resume__title {
  margin: 0 0 6px;
  font-size: var(--pt-fz-body);
  font-weight: 600;
  color: var(--pt-t1);
}

.rg-resume__reason {
  margin: 0 0 8px;
  font-size: var(--pt-fz-body);
  line-height: var(--pt-lh-row);
  color: var(--pt-dang);
  overflow-wrap: anywhere;
}

.rg-resume__hint {
  margin: 0 0 12px;
  font-size: var(--pt-fz-label);
  line-height: var(--pt-lh-row);
  color: var(--pt-t2);
}

.rg-resume__tip {
  margin: 4px 0 0;
  font-size: var(--pt-fz-label);
  line-height: var(--pt-lh-row);
  color: var(--pt-t3);
}
</style>
