<script setup lang="ts">
import { t, type MessageKey } from "../../core/i18n";
import type { LeakFinding, LeakKind } from "../../modules/export";

defineProps<{ findings: LeakFinding[] }>();
defineEmits<{ cancel: []; confirm: [] }>();

/** 弹窗里最多列几处，其余的只写个数 */
const MAX_SHOWN = 8;

const KIND_LABELS: Record<LeakKind, MessageKey> = {
  labelled: "leak.kindLabelled",
  dl_path: "leak.kindDlPath",
  param: "leak.kindParam",
};
</script>

<template>
  <div class="confirm-overlay" role="dialog" aria-modal="true" data-testid="leak-confirm">
    <div class="confirm-dialog">
      <p class="confirm-title">{{ t("leak.title") }}</p>
      <p class="confirm-text">{{ t("leak.desc") }}</p>
      <ul class="leak-list">
        <li v-for="(f, i) in findings.slice(0, MAX_SHOWN)" :key="i">
          <code>{{ f.file }}</code> · {{ t(KIND_LABELS[f.kind]) }} · <code>{{ f.masked }}</code>
          {{ t("leak.length", f.length) }}
        </li>
        <li v-if="findings.length > MAX_SHOWN">
          {{ t("leak.more", findings.length - MAX_SHOWN) }}
        </li>
      </ul>
      <div class="row-actions">
        <button type="button" class="btn primary" @click="$emit('cancel')">
          {{ t("leak.cancel") }}
        </button>
        <button
          type="button"
          class="btn ghost"
          data-testid="leak-confirm-export"
          @click="$emit('confirm')">
          {{ t("leak.exportAnyway") }}
        </button>
      </div>
    </div>
  </div>
</template>

<style scoped>
.confirm-overlay {
  position: fixed;
  inset: 0;
  background: rgba(0, 0, 0, 0.4);
  display: flex;
  align-items: center;
  justify-content: center;
  z-index: 1000;
}

.confirm-dialog {
  background: var(--surface, #fff);
  color: var(--text, #1a1a1a);
  padding: 16px;
  border-radius: 8px;
  max-width: 320px;
  max-height: 90vh;
  overflow-y: auto;
  box-shadow: 0 6px 24px rgba(0, 0, 0, 0.2);
}

.confirm-title {
  margin: 0 0 6px;
  font-size: 13px;
  font-weight: 600;
}

.confirm-text {
  margin: 0 0 8px;
  font-size: 12px;
  line-height: 1.5;
}

.leak-list {
  margin: 0 0 12px;
  padding-left: 16px;
  font-size: 12px;
  line-height: 1.5;
  word-break: break-all;
}
</style>
