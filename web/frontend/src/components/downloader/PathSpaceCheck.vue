<script setup lang="ts">
import { brushApi, type BrushPathSpace } from "@/api";
import { formatBytes } from "@/utils/format";
import { validVolumePath } from "@/utils/volumePath";
import { computed, onBeforeUnmount, ref, watch } from "vue";

const props = defineProps<{
  downloaderId: number;
  savePath: string;
  compact?: boolean;
}>();

const valid = computed(() => validVolumePath(props.savePath));
const result = ref<BrushPathSpace>();
const error = ref("");
const busy = ref(false);
let current: AbortController | undefined;

function reset() {
  current?.abort();
  current = undefined;
  busy.value = false;
  error.value = "";
  result.value = undefined;
}

watch([() => props.downloaderId, () => props.savePath], reset, { flush: "sync" });
onBeforeUnmount(reset);

async function check() {
  if (busy.value || !valid.value) return;
  reset();
  const controller = new AbortController();
  current = controller;
  busy.value = true;
  try {
    const data = await brushApi.pathSpace(
      props.downloaderId,
      props.savePath.trim(),
      controller.signal,
    );
    if (controller.signal.aborted) return;
    if (
      !data ||
      typeof data.volume_group !== "string" ||
      ![
        data.free_bytes,
        data.pending_bytes,
        data.reserved_bytes,
        data.floor_bytes,
        data.available_bytes,
      ].every((n) => Number.isInteger(n) && n >= 0)
    ) {
      error.value = "空间数据不完整，请重新检测";
      return;
    }
    result.value = data;
  } catch (e) {
    if (!controller.signal.aborted) {
      error.value = (e instanceof Error && e.message.trim()) || "未能读取空间，请检查下载器和目录";
    }
  } finally {
    if (current === controller) {
      busy.value = false;
      current = undefined;
    }
  }
}
</script>

<template>
  <div class="path-check" :class="{ 'is-compact': compact }" aria-live="polite">
    <el-button
      size="small"
      type="primary"
      :link="compact"
      :plain="!compact"
      :loading="busy"
      :disabled="!valid"
      :aria-label="`检测空间 ${savePath}`"
      data-testid="path-space-check"
      @click="check">
      {{ busy ? "检测中" : result || error ? "重新检测" : "检测空间" }}
    </el-button>
    <span v-if="!valid" class="path-check__note">请填已有目录的绝对路径，最多 500 个字</span>
    <span v-else-if="error" class="path-check__error" data-testid="path-space-error">{{
      error
    }}</span>
    <template v-else-if="result">
      <div class="path-check__summary" data-testid="path-space-info">
        <strong :class="{ 'is-low': !result.available_bytes }"
          >可刷流 {{ formatBytes(result.available_bytes) }}</strong
        >
        <span>磁盘可用 {{ formatBytes(result.free_bytes) }}</span>
        <template v-if="!compact">
          <span>下载待占用 {{ formatBytes(result.pending_bytes) }}</span>
          <span>已预留 {{ formatBytes(result.reserved_bytes) }}</span>
          <span>保护线 {{ formatBytes(result.floor_bytes) }}</span>
        </template>
      </div>
      <span v-if="compact && result.volume_group" class="path-check__note"
        >按卷组 {{ result.volume_group }} 计算</span
      >
      <span v-if="!compact" class="path-check__note">
        {{
          result.volume_group
            ? "卷组 " + result.volume_group
            : "未分组，已扣减这台下载器的全部未完成下载"
        }}。加种前将重新检查。
      </span>
    </template>
  </div>
</template>

<style scoped>
.path-check {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: var(--pt-space-2);
  width: 100%;
  margin-top: var(--pt-space-2);
  font-size: var(--pt-fz-sm);
  line-height: var(--pt-lh-body);
  color: var(--pt-t2);
  overflow-wrap: anywhere;
}

.path-check__summary {
  display: flex;
  flex-wrap: wrap;
  gap: var(--pt-space-1) var(--pt-space-4);
  width: 100%;
  padding: var(--pt-space-2) var(--pt-space-3);
  font-variant-numeric: tabular-nums;
  background: var(--pt-hover);
  border-radius: var(--pt-r-sm);
}

.path-check__summary strong {
  color: var(--pt-t1);
}
.path-check__summary strong.is-low {
  color: var(--pt-warn);
}

.path-check__note {
  color: var(--pt-t3);
}

.path-check__error {
  color: var(--pt-dang);
}

.path-check.is-compact {
  gap: 0;
  margin-top: 0;
  padding-block: var(--pt-space-1);
}

.is-compact .path-check__summary {
  gap: 0 var(--pt-space-3);
  padding: 0;
  background: transparent;
}

@media (max-width: 768px) {
  .path-check .el-button {
    min-height: var(--pt-m-touch);
  }
}
</style>
