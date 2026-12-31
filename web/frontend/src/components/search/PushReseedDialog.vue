<script setup lang="ts">
/*
 * 推送前辅种（#933）：网页里推送一个种子时，下载器里已经有同一个种子、文件完全相同的种子，或者这个种子已经在辅种，
 * 先问一下：改为辅种（只在文件完全相同、已经下完时能选）、照常下载，或者取消。
 */
import { computed } from "vue";

import type { TorrentPushReseed } from "@/api";
import { useIsMobile } from "@/composables/useIsMobile";

export type PushReseedChoice = "reseed" | "download";

const props = defineProps<{
  modelValue: boolean;
  found: TorrentPushReseed | null;
  torrentTitle: string;
  /** 你选的下载器：数据所在的下载器在不在里面，提示的说法不同 */
  selectedIds?: number[];
  busy?: boolean;
}>();

const emit = defineEmits<{
  "update:modelValue": [open: boolean];
  choose: [choice: PushReseedChoice];
}>();

const isMobile = useIsMobile();
const visible = computed({
  get: () => props.modelValue,
  set: (v: boolean) => emit("update:modelValue", v),
});

/** 文件完全相同：能改为辅种（没下完时按钮灰着） */
const sameFiles = computed(() => props.found?.kind === "same_files");
const canReseed = computed(() => sameFiles.value && !!props.found?.sourceComplete);

/** 改为辅种时你选的下载器里哪些不加：数据所在的那台在你选的里面时只说其他的，只选了它时不说 */
const notAdded = computed(() => {
  const ids = props.selectedIds ?? [];
  const at = props.found?.downloaderId;
  if (at == null || !ids.includes(at)) return "，也不加进你选的下载器";
  return ids.some((id) => id !== at) ? "，也不加进你选的其他下载器" : "";
});

const hint = computed(() => {
  const f = props.found;
  if (!f) return "";
  switch (f.kind) {
    case "same_files":
      return f.sourceComplete
        ? `改为辅种：新种子加进 ${f.downloaderName}，用那份数据，校验到 100% 才开始做种（开了「辅种跳过校验」、数据在 qBittorrent 里时不校验），不再下载${notAdded.value}。照常下载：推送到你选的下载器，再下一份。`
        : "那个种子下完以后再推一次就能改为辅种。照常下载：推送到你选的下载器，再下一份。";
    case "same_hash":
      return "照常推送会把它再加进你选的下载器，两台下载器各下一份。";
    default:
      return "照常推送会把它再加进你选的下载器，再下一份。";
  }
});

const downloadLabel = computed(() => (sameFiles.value ? "照常下载" : "照常推送"));
</script>

<template>
  <el-dialog
    v-model="visible"
    class="pt-dialog"
    title="推送前辅种"
    :width="isMobile ? '94%' : '480px'"
    append-to-body
    align-center
    data-testid="push-reseed-dialog">
    <p class="pr-title" :title="torrentTitle">{{ torrentTitle }}</p>
    <p class="pr-message" data-testid="push-reseed-message">{{ found?.message }}</p>
    <p class="pr-hint" data-testid="push-reseed-hint">{{ hint }}</p>
    <template #footer>
      <el-button data-testid="push-reseed-cancel" @click="visible = false">取消</el-button>
      <el-button
        :loading="busy"
        data-testid="push-reseed-download"
        @click="emit('choose', 'download')"
        >{{ downloadLabel }}</el-button
      >
      <el-button
        v-if="sameFiles"
        type="primary"
        :disabled="!canReseed"
        :loading="busy"
        data-testid="push-reseed-as-reseed"
        @click="emit('choose', 'reseed')"
        >改为辅种</el-button
      >
    </template>
  </el-dialog>
</template>

<style scoped>
.pr-title {
  margin: 0 0 6px;
  overflow: hidden;
  font-size: var(--pt-fz-body);
  font-weight: 600;
  color: var(--pt-t1);
  text-overflow: ellipsis;
  white-space: nowrap;
}

.pr-message {
  margin: 0 0 8px;
  font-size: var(--pt-fz-body);
  line-height: var(--pt-lh-row);
  color: var(--pt-t2);
}

.pr-hint {
  margin: 0;
  font-size: var(--pt-fz-label);
  line-height: var(--pt-lh-row);
  color: var(--pt-t3);
}
</style>
