<script setup lang="ts">
/*
 * 搜索订阅一次运行的结果（#935 P3）：试运行时写「会登记、会替换」，列出每条搜索结果的去向与原因。
 * 只是展示，不发请求；编辑弹窗和列表的「试运行」都用它。
 */
import { computed, ref } from "vue";

import type { FreeWatchSearchRun, FreeWatchSearchRunItem } from "@/api";
import PtStatusPill from "@/components/ui/PtStatusPill.vue";
import { formatBytes, formatShortDateTime } from "@/utils/format";
import {
  discountText,
  searchRunReasonLabel,
  searchRunResult,
  searchRunSkippedText,
  searchRunSummaryText,
} from "@/utils/freeWatch";

const props = defineProps<{ run: FreeWatchSearchRun }>();

type Show = "chosen" | "all";
/** 默认只列会登记、会替换的；「全部」连跳过和没对上的一起列 */
const show = ref<Show>("chosen");

const chosen = computed(() =>
  props.run.items.filter((it) => it.result === "create" || it.result === "replace"),
);
const rows = computed(() => (show.value === "chosen" ? chosen.value : props.run.items));
const skippedText = computed(() => searchRunSkippedText(props.run));

function metaText(it: FreeWatchSearchRunItem): string {
  return [
    it.size_bytes > 0 ? formatBytes(it.size_bytes) : "",
    it.discount ? discountText(it.discount) : "",
    it.published_at ? `发布于 ${formatShortDateTime(new Date(it.published_at * 1000))}` : "",
    it.work_key ? `作品 ${it.work_key}` : "",
  ]
    .filter(Boolean)
    .join(" · ");
}

function whyText(it: FreeWatchSearchRunItem): string {
  if (it.result === "replace" && it.replaces_id) return `换掉在等的 #${it.replaces_id}`;
  if (it.result === "create") return "";
  return it.message || searchRunReasonLabel(it.reason);
}
</script>

<template>
  <div class="fsp" data-testid="fw-search-run">
    <p v-if="run.error" class="fsp__error" data-testid="fw-search-run-error">
      没搜成：{{ run.error }}
    </p>
    <template v-else>
      <p class="fsp__sum" data-testid="fw-search-run-summary">{{ searchRunSummaryText(run) }}</p>
      <p v-if="skippedText" class="fsp__sub">原因：{{ skippedText }}</p>
      <el-radio-group
        v-if="run.items.length"
        v-model="show"
        size="small"
        class="fsp__show"
        data-testid="fw-search-run-show">
        <el-radio-button value="chosen">会登记的 {{ chosen.length }}</el-radio-button>
        <el-radio-button value="all">全部 {{ run.items.length }}</el-radio-button>
      </el-radio-group>
      <p v-if="!rows.length" class="fsp__sub">
        {{ run.items.length ? "这次没有会登记的种子，切到「全部」看原因" : "这次没有搜到种子" }}
      </p>
      <ul v-else class="fsp__list">
        <li v-for="it in rows" :key="it.torrent_id" class="fsp__row">
          <PtStatusPill :tone="searchRunResult(it, run.dry_run).tone" size="sm">{{
            searchRunResult(it, run.dry_run).label
          }}</PtStatusPill>
          <div class="fsp__body">
            <div class="fsp__title" :title="it.title">{{ it.title || it.torrent_id }}</div>
            <div class="fsp__sub">{{ metaText(it) }}</div>
            <div v-if="whyText(it)" class="fsp__sub">{{ whyText(it) }}</div>
          </div>
        </li>
      </ul>
    </template>
  </div>
</template>

<style scoped>
.fsp p {
  margin: 0;
}

.fsp__sum {
  color: var(--pt-t1);
}

.fsp__error {
  color: var(--pt-dang);
  word-break: break-all;
}

.fsp__sub {
  font-size: var(--pt-fz-label);
  color: var(--pt-t3);
  word-break: break-all;
}

.fsp__show {
  margin: var(--pt-space-2) 0;
}

.fsp__list {
  display: flex;
  flex-direction: column;
  gap: var(--pt-space-2);
  max-height: 280px;
  margin: 0;
  padding: 0;
  overflow: auto;
  list-style: none;
}

.fsp__row {
  display: flex;
  gap: var(--pt-space-2);
  align-items: flex-start;
}

.fsp__body {
  min-width: 0;
}

.fsp__title {
  overflow: hidden;
  font-weight: 600;
  color: var(--pt-t1);
  text-overflow: ellipsis;
  white-space: nowrap;
}
</style>
