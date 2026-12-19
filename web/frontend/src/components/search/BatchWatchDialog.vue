<script setup lang="ts">
/**
 * 批量等免费（#935 P1）：关键字搜索里多选的种子一次登记成等免费。打开时先试算一次（只算不写），写出会登记几条、
 * 跳过几条和原因；「登记」才真的写。只登记，不推送：免费了由后台检查照常过免费门禁与推送闸门再推。
 * 只带能等免费的站点的种子，别的写一句说明。
 */
import { computed, ref, watch } from "vue";
import { ElMessage } from "element-plus";

import {
  freeWatchApi,
  type DownloaderSetting,
  type FreeWatchBatchInput,
  type FreeWatchBatchResult,
  type SearchTorrentItem,
} from "@/api";
import DownloaderPathInput from "@/components/downloader/DownloaderPathInput.vue";
import PtIcon from "@/components/PtIcon";
import { useIsMobile } from "@/composables/useIsMobile";
import { MAX_DAYS, batchSummaryText, skipReasonLabel } from "@/utils/freeWatch";

const props = defineProps<{
  modelValue: boolean;
  torrents: readonly SearchTorrentItem[];
  downloaders: readonly DownloaderSetting[];
  /** 能等免费的站点（小写） */
  watchSites: ReadonlySet<string>;
  /** 最长能等几天、不填时等几天（#935 P2 起按设置，取自 /api/free-watches/sites） */
  maxDays?: number;
  defaultDays?: number;
}>();

const emit = defineEmits<{
  (e: "update:modelValue", v: boolean): void;
  /** 登记成了：清空选择 */
  (e: "done"): void;
}>();

const isMobile = useIsMobile();

const open = computed({
  get: () => props.modelValue,
  set: (v: boolean) => emit("update:modelValue", v),
});

const usable = computed(() =>
  props.torrents.filter((t) => props.watchSites.has(t.sourceSite.toLowerCase())),
);
const unusable = computed(() => props.torrents.length - usable.value.length);
const enabledDownloaders = computed(() => props.downloaders.filter((d) => d.enabled));
const daysMax = computed(() => props.maxDays || MAX_DAYS);
const daysDefault = computed(() => Math.min(props.defaultDays || 7, daysMax.value));

const form = ref({ downloaderId: 0, savePath: "", category: "", tags: "", days: 7 });
const preview = ref<FreeWatchBatchResult | null>(null);
const previewError = ref("");
const loading = ref(false);
const saving = ref(false);
const showSkipped = ref(false);

function body(dryRun: boolean): FreeWatchBatchInput {
  return {
    downloader_id: form.value.downloaderId,
    save_path: form.value.savePath || undefined,
    category: form.value.category || undefined,
    tags: form.value.tags || undefined,
    days: form.value.days,
    dry_run: dryRun,
    items: usable.value.map((t) => ({
      site: t.sourceSite,
      torrent_id: t.id,
      title: t.title,
      subtitle: t.subtitle || undefined,
      size_bytes: t.sizeBytes || undefined,
      has_hr: t.hasHR || undefined,
      // 带上哈希：推送过的记录按哈希也认得出来（搜索结果没进缓存时服务端补不上）
      info_hash: t.infoHash || undefined,
      // 列表里看到免费的先查（只决定顺序，推送前照样重读详情）
      free: t.isFree || undefined,
    })),
  };
}

/* 试算：打开时（换掉整个表单）、换了下载器或天数时各算一次；后发的结果不被先发的盖掉 */
let asked = 0;
async function runPreview() {
  if (!open.value || !usable.value.length || !form.value.downloaderId) {
    preview.value = null;
    return;
  }
  const mine = ++asked;
  loading.value = true;
  previewError.value = "";
  try {
    const res = await freeWatchApi.batch(body(true));
    if (mine === asked) preview.value = res;
  } catch (e: unknown) {
    if (mine === asked) {
      preview.value = null;
      previewError.value = (e as Error).message || "试算失败";
    }
  } finally {
    if (mine === asked) loading.value = false;
  }
}

watch(open, (v) => {
  if (!v) return;
  const def = enabledDownloaders.value.find((d) => d.is_default) ?? enabledDownloaders.value[0];
  form.value = {
    downloaderId: def?.id ?? 0,
    savePath: "",
    category: "",
    tags: "",
    days: daysDefault.value,
  };
  preview.value = null;
  showSkipped.value = false;
});
watch(
  () => [form.value.downloaderId, form.value.days],
  () => void runPreview(),
);

const skippedItems = computed(() =>
  (preview.value?.items ?? []).filter((it) => it.result === "skipped"),
);

async function submit() {
  if (!preview.value?.created || saving.value) return;
  saving.value = true;
  try {
    const res = await freeWatchApi.batch(body(false));
    ElMessage.success(`已登记 ${res.created} 条等免费：免费了就推送，最多等 ${form.value.days} 天`);
    emit("done");
    open.value = false;
  } catch (e: unknown) {
    ElMessage.error((e as Error).message || "批量等免费没有登记成");
  } finally {
    saving.value = false;
  }
}
</script>

<template>
  <el-dialog
    v-model="open"
    class="pt-dialog"
    title="批量等免费"
    :width="isMobile ? '94%' : '560px'"
    align-center
    data-testid="batch-watch-dialog">
    <el-form label-position="top" class="pt-form">
      <div class="pt-note">
        <PtIcon name="hourglass" :size="14" class="pt-note__icon" />
        <span>
          把选中的种子登记成等免费：现在不推送，后台按间隔读它的优惠，免费了才推到下面的下载器，到期还没免费就放弃。
        </span>
      </div>
      <p v-if="unusable" class="bw-sub" data-testid="batch-watch-unusable">
        {{ unusable }} 个种子所在的站点不能等免费（没有启用，或者读不了种子详情），没有带上。
      </p>

      <el-form-item label="下载器" required>
        <el-select v-model="form.downloaderId" placeholder="选择下载器" style="width: 100%">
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
      <el-form-item label="最多等几天">
        <el-input-number
          v-model="form.days"
          :min="1"
          :max="daysMax"
          :precision="0"
          aria-label="最多等几天" />
      </el-form-item>

      <div v-loading="loading" class="bw-preview" data-testid="batch-watch-summary">
        <p v-if="previewError" class="bw-error">{{ previewError }}</p>
        <template v-else-if="preview">
          <p>{{ batchSummaryText(preview) }}</p>
          <el-button
            v-if="skippedItems.length"
            link
            type="primary"
            @click="showSkipped = !showSkipped">
            {{ showSkipped ? "收起跳过的" : "看跳过的原因" }}
          </el-button>
          <ul v-if="showSkipped" class="bw-skipped" data-testid="batch-watch-skipped">
            <li v-for="it in skippedItems" :key="`${it.site}-${it.torrent_id}`">
              {{ it.title || it.torrent_id }}（{{ it.site }}）：{{ skipReasonLabel(it.reason ?? "")
              }}{{ it.message ? `，${it.message}` : "" }}
            </li>
          </ul>
        </template>
        <p v-else-if="!usable.length" class="bw-sub">选中的种子都不能等免费。</p>
      </div>
    </el-form>
    <template #footer>
      <el-button @click="open = false">取消</el-button>
      <el-button
        type="primary"
        :loading="saving"
        :disabled="!preview?.created || loading"
        data-testid="batch-watch-submit"
        @click="submit"
        >登记 {{ preview?.created ?? 0 }} 条</el-button
      >
    </template>
  </el-dialog>
</template>

<style scoped>
.bw-sub {
  margin: 0 0 var(--pt-space-3);
  color: var(--pt-t3);
  font-size: var(--pt-fz-label);
}

.bw-preview {
  min-height: 40px;
  padding: var(--pt-space-3);
  border-radius: var(--pt-r-md);
  background: var(--pt-bg-surface-muted);
}

.bw-preview p {
  margin: 0;
}

.bw-error {
  color: var(--pt-dang);
}

.bw-skipped {
  margin: var(--pt-space-2) 0 0;
  padding-left: 18px;
  max-height: 180px;
  overflow: auto;
  color: var(--pt-t3);
  font-size: var(--pt-fz-label);
}
</style>
