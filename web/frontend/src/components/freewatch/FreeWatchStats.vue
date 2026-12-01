<script setup lang="ts">
/*
 * 等免费的转化统计（#935 P2）：最近 7、30、90 天登记的后来怎样了（变免费、推送、到期……），按来源、按站点各一张表，
 * 站点表写出这一小时已经请求了几次（读详情与搜索订阅的搜索，对比每小时上限）和最近 24 小时的全部请求。
 */
import { freeWatchApi, type FreeWatchStats } from "@/api";
import PtIcon from "@/components/PtIcon";
import PtDataState from "@/components/ui/PtDataState.vue";
import PtPanel from "@/components/ui/PtPanel.vue";
import PtRowCard from "@/components/ui/PtRowCard.vue";
import { useIsMobile } from "@/composables/useIsMobile";
import { sourceLabel } from "@/utils/freeWatch";
import { computed, onMounted, ref } from "vue";

const isMobile = useIsMobile();
const DAYS = [
  { label: "7 天", value: 7 },
  { label: "30 天", value: 30 },
  { label: "90 天", value: 90 },
] as const;
const days = ref<7 | 30 | 90>(30);
const stats = ref<FreeWatchStats | null>(null);
const loading = ref(false);
const error = ref("");
let asked = 0;

async function reload() {
  const mine = ++asked;
  // 换了天数：上一个窗口的数字不能留在新选的天数下面，先画加载中
  if (stats.value && stats.value.days !== days.value) stats.value = null;
  loading.value = true;
  error.value = "";
  try {
    const got = await freeWatchApi.stats(days.value);
    if (mine === asked) stats.value = got;
  } catch (e) {
    if (mine === asked) error.value = (e as Error)?.message || "读取统计失败";
  } finally {
    if (mine === asked) loading.value = false;
  }
}

/** 一行漏斗：登记 → 变免费 → 推送，后面写其余的去向（为 0 的不写） */
const funnel = computed(() => {
  const t = stats.value?.total;
  if (!t) return "";
  const rest = [
    ["下载器里已有", t.duplicate],
    ["已从别处下载", t.elsewhere],
    ["到期", t.expired],
    ["取消", t.canceled],
    ["拉黑", t.blocked],
    ["不再等", t.failed],
    ["换成新版本", t.replaced],
    ["还在等", t.watching],
  ]
    .filter(([, n]) => Number(n) > 0)
    .map(([k, n]) => `${k} ${n}`);
  return [`登记 ${t.registered} → 变免费 ${t.became_free} → 推送 ${t.pushed}`, ...rest].join(" · ");
});

const waitText = computed(() => {
  if (!Number(stats.value?.total?.became_free ?? 0)) return "这段时间还没有读到免费的";
  const h = stats.value?.wait_hours_median ?? 0;
  // 中位数保留一位小数：登记后几分钟内就读到免费的取成 0
  return `从登记到第一次读到免费，中位数${h > 0 ? ` ${h} ` : "不到 0.1 "}小时`;
});

const hourText = (n: number) => `${n} / ${stats.value?.site_hourly_requests ?? 0} 次`;

defineExpose({ reload });
onMounted(reload);
</script>

<template>
  <PtPanel title="转化统计" icon="chart-column">
    <div class="fws-bar">
      <el-segmented
        v-model="days"
        class="pt-seg"
        :options="DAYS"
        :props="{ label: 'label', value: 'value' }"
        data-testid="fw-stats-days"
        @change="reload" />
    </div>
    <PtDataState
      v-if="!stats"
      :state="loading ? 'loading' : 'error'"
      :sub="error"
      data-testid="fw-stats-state" />
    <template v-else>
      <div v-if="error" class="pt-note pt-note--warn fws-note" data-testid="fw-stats-stale">
        <PtIcon name="triangle-alert" :size="14" class="pt-note__icon" />
        <span>刷新失败：{{ error }}。下面是上次读到的。</span>
      </div>
      <p class="fws-funnel" data-testid="fw-stats-funnel">{{ funnel }}</p>
      <p class="fws-sub">
        {{ waitText }}。按登记时间取最近
        {{ stats.days }} 天；升级到这一版以前登记的记录没有记下第一次免费的时间，
        「变免费」从升级以后才完整。
      </p>

      <h4 class="fws-h">按来源</h4>
      <el-table
        v-if="!isMobile"
        :data="stats.sources"
        class="pt-grid"
        empty-text="没有记录"
        data-testid="fw-stats-sources">
        <el-table-column label="来源" min-width="140">
          <template #default="{ row }">{{ sourceLabel(row.source) }}</template>
        </el-table-column>
        <el-table-column label="登记" prop="registered" width="100" />
        <el-table-column label="变免费" prop="became_free" width="100" />
        <el-table-column label="推送" prop="pushed" width="100" />
      </el-table>
      <p v-else-if="!stats.sources.length" class="fws-sub">没有记录</p>
      <div v-else class="fws-cards">
        <PtRowCard v-for="s in stats.sources" :key="s.source">
          <template #title>{{ sourceLabel(s.source) }}</template>
          <template #meta>
            <span>登记 {{ s.registered }} · 变免费 {{ s.became_free }} · 推送 {{ s.pushed }}</span>
          </template>
        </PtRowCard>
      </div>

      <h4 class="fws-h">按站点</h4>
      <el-table
        v-if="!isMobile"
        :data="stats.sites"
        class="pt-grid"
        empty-text="没有记录"
        data-testid="fw-stats-sites">
        <el-table-column label="站点" prop="site" min-width="120" />
        <el-table-column label="登记" prop="registered" width="90" />
        <el-table-column label="变免费" prop="became_free" width="90" />
        <el-table-column label="推送" prop="pushed" width="90" />
        <el-table-column label="这一小时请求" min-width="140">
          <template #default="{ row }">{{ hourText(row.requests_this_hour) }}</template>
        </el-table-column>
        <el-table-column label="24 小时请求" prop="requests_24h" width="110" />
      </el-table>
      <p v-else-if="!stats.sites.length" class="fws-sub">没有记录</p>
      <div v-else class="fws-cards">
        <PtRowCard v-for="s in stats.sites" :key="s.site">
          <template #title>{{ s.site }}</template>
          <template #meta>
            <span>登记 {{ s.registered }} · 变免费 {{ s.became_free }} · 推送 {{ s.pushed }}</span>
            <span
              >这一小时请求 {{ hourText(s.requests_this_hour) }} · 24 小时请求
              {{ s.requests_24h }}</span
            >
          </template>
        </PtRowCard>
      </div>
    </template>
  </PtPanel>
</template>

<style scoped>
.fws-bar {
  margin-bottom: 12px;
}

.fws-note {
  margin-bottom: 12px;
}

.fws-funnel {
  margin: 0 0 6px;
  font-weight: 600;
  color: var(--pt-t1);
}

.fws-sub {
  margin: 0 0 12px;
  font-size: var(--pt-fz-sm);
  color: var(--pt-t3);
}

.fws-h {
  margin: 16px 0 8px;
  font-size: var(--pt-fz-body);
  color: var(--pt-t2);
}

.fws-cards {
  display: flex;
  flex-direction: column;
  gap: 8px;
}
</style>
