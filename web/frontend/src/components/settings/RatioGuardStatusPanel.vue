<script setup lang="ts">
/*
 * 全局设置页的「分享率保护 · 各站点」面板：每个启用的站点（以及已触发的站点）现在的保护状态、最近一次检测的结果，
 * 和最近 72 小时样本的走势（站点计费下载、pt-tools 预计的计费下载、分享率，各一种颜色）。已触发的站点在前，带「恢复」。
 * 设置在上面「全局配置」表单里的「分享率保护」一节；这里打开时读一次 GET /api/ratio-guard，之后跟着外壳的轮询更新。
 * 画板没有这一块，沿用备份面板的样式：面板 + 表格，手机上是行卡。
 */
import { computed, onMounted, ref } from "vue";

import type { RatioGuardSiteStatus } from "@/api";
import PtIcon from "@/components/PtIcon";
import RatioGuardResumeDialog from "@/components/settings/RatioGuardResumeDialog.vue";
import PtBars from "@/components/ui/PtBars.vue";
import PtDataState from "@/components/ui/PtDataState.vue";
import PtPanel from "@/components/ui/PtPanel.vue";
import PtRowCard from "@/components/ui/PtRowCard.vue";
import PtStatusPill from "@/components/ui/PtStatusPill.vue";
import { useIsMobile } from "@/composables/useIsMobile";
import {
  ratioGuardError,
  ratioGuardErrorCode,
  ratioGuardStatus,
  refreshRatioGuard,
} from "@/composables/useRatioGuard";
import { formatBytes, formatRatio, formatShortDateTime } from "@/utils/format";
import {
  guardCadenceText,
  guardTrend,
  lastCheckText,
  pausedText,
  siteGuardState,
  tripReasonText,
} from "@/utils/ratioGuard";

const isMobile = useIsMobile();
const loading = ref(false);

const status = computed(() => ratioGuardStatus.value);
const sites = computed(() => status.value?.sites ?? []);
const settings = computed(
  () => status.value?.settings ?? { enabled: true, interval_min: 60, window_hours: 24 },
);

/** 读不回来：401/403 是没有权限（不给重试），其余是加载失败 */
const failState = computed(() =>
  ratioGuardErrorCode.value === 401 || ratioGuardErrorCode.value === 403 ? "perm" : "error",
);

async function reload() {
  loading.value = true;
  try {
    await refreshRatioGuard();
  } finally {
    loading.value = false;
  }
}

onMounted(() => void reload());

/** 每个站点的走势只算一次（行卡与表格共用） */
const trends = computed(() => {
  const now = Date.now();
  return new Map(sites.value.map((s) => [s.site, guardTrend(s.samples ?? [], now)]));
});

function trendOf(s: RatioGuardSiteStatus) {
  return trends.value.get(s.site)!;
}

/** 检测那一栏：已触发的写触发时间、原因与暂停了几个种子，其余写最近一次检测 */
function detailText(s: RatioGuardSiteStatus): string {
  if (s.state !== "tripped") return lastCheckText(s);
  const when = s.tripped_at ? `${formatShortDateTime(s.tripped_at)} 触发，` : "";
  const paused = pausedText(s);
  return `${when}${tripReasonText(s)}${paused ? `；${paused}` : ""}`;
}

function ratioText(v: number | null): string {
  return v === null ? "—" : formatRatio(v);
}

const resumeOpen = ref(false);
const resumeSite = ref<RatioGuardSiteStatus | null>(null);

function openResume(s: RatioGuardSiteStatus) {
  resumeSite.value = s;
  resumeOpen.value = true;
}
</script>

<template>
  <PtPanel
    title="分享率保护 · 各站点"
    icon="shield"
    :count="status ? sites.length : undefined"
    data-testid="ratio-guard-panel">
    <template #actions>
      <el-button link type="primary" :loading="loading" data-testid="rg-reload" @click="reload">
        <PtIcon v-if="!loading" name="refresh-cw" :size="14" /><span>刷新</span>
      </el-button>
    </template>

    <!-- 读不回来：状态块顶掉内容（读取失败不当成「没有站点」） -->
    <PtDataState
      v-if="!status"
      :state="ratioGuardError ? failState : 'loading'"
      :sub="ratioGuardError"
      data-testid="rg-state">
      <template v-if="ratioGuardError && failState === 'error'" #action>
        <el-button size="small" @click="reload">
          <PtIcon name="refresh-cw" :size="14" /><span>重试</span>
        </el-button>
      </template>
    </PtDataState>

    <template v-else>
      <div v-if="ratioGuardError" class="pt-note pt-note--warn rg-note" data-testid="rg-stale">
        <PtIcon name="triangle-alert" :size="14" class="pt-note__icon" />
        <span>这次没有读到最新状态（{{ ratioGuardError }}），下面是上一次读到的</span>
      </div>
      <div v-if="!settings.enabled" class="pt-note rg-note" data-testid="rg-off">
        <PtIcon name="info" :size="14" class="pt-note__icon" />
        <span>分享率保护已关闭：不检测任何站点；已经触发的站点仍要手动恢复</span>
      </div>

      <PtDataState
        v-if="!sites.length"
        state="empty"
        title="没有启用的站点"
        sub="启用站点以后，每次同步站点数据都会记一个样本"
        data-testid="rg-empty" />

      <el-table
        v-else-if="!isMobile"
        :data="sites"
        row-key="site"
        class="pt-grid"
        data-testid="rg-table">
        <el-table-column label="站点" width="140" class-name="pt-cell-strong">
          <template #default="{ row }">
            <div class="rg-name">{{ row.name }}</div>
            <div v-if="row.name.toLowerCase() !== row.site" class="rg-sub">{{ row.site }}</div>
          </template>
        </el-table-column>
        <el-table-column label="状态" width="96">
          <template #default="{ row }">
            <PtStatusPill dot size="sm" :tone="siteGuardState(row, settings).tone">{{
              siteGuardState(row, settings).label
            }}</PtStatusPill>
          </template>
        </el-table-column>
        <el-table-column label="站点计费下载" width="128">
          <template #default="{ row }">
            <div class="rg-metric">
              <span class="rg-metric__v">+{{ formatBytes(trendOf(row).billedTotal) }}</span>
              <PtBars
                :values="trendOf(row).billed"
                baseline="zero"
                :count="24"
                :bar-width="3"
                :gap="1"
                :height="18"
                hue="var(--pt-kpi-1)" />
            </div>
          </template>
        </el-table-column>
        <el-table-column label="pt-tools 预计" width="128">
          <template #default="{ row }">
            <div class="rg-metric">
              <span class="rg-metric__v">+{{ formatBytes(trendOf(row).expectedTotal) }}</span>
              <PtBars
                :values="trendOf(row).expected"
                baseline="zero"
                :count="24"
                :bar-width="3"
                :gap="1"
                :height="18"
                hue="var(--pt-kpi-2)" />
            </div>
          </template>
        </el-table-column>
        <el-table-column label="分享率" width="128">
          <template #default="{ row }">
            <div class="rg-metric">
              <span class="rg-metric__v">{{ ratioText(trendOf(row).ratioNow) }}</span>
              <PtBars
                v-if="trendOf(row).ratio.length > 1"
                :values="trendOf(row).ratio"
                :count="24"
                :bar-width="3"
                :gap="1"
                :height="18"
                hue="var(--pt-kpi-3)" />
            </div>
          </template>
        </el-table-column>
        <el-table-column label="检测" min-width="220">
          <template #default="{ row }">
            <div class="rg-detail" :class="{ 'is-dang': row.state === 'tripped' }">
              {{ detailText(row) }}
            </div>
            <div class="rg-sub">{{ guardCadenceText(row, settings) }}</div>
          </template>
        </el-table-column>
        <el-table-column label="" width="80" align="right">
          <template #default="{ row }">
            <el-button
              v-if="row.state === 'tripped'"
              size="small"
              type="danger"
              :data-testid="`rg-resume-${row.site}`"
              @click="openResume(row)"
              >恢复</el-button
            >
          </template>
        </el-table-column>
      </el-table>

      <div v-else class="rg-cards">
        <PtRowCard v-for="s in sites" :key="s.site">
          <template #title>{{ s.name }}</template>
          <template #meta>
            <span class="rg-detail rg-row-full" :class="{ 'is-dang': s.state === 'tripped' }">{{
              detailText(s)
            }}</span>
            <span class="rg-row-full">{{ guardCadenceText(s, settings) }}</span>
            <span class="rg-mini">
              <span class="rg-mini__k">计费下载 +{{ formatBytes(trendOf(s).billedTotal) }}</span>
              <PtBars
                :values="trendOf(s).billed"
                baseline="zero"
                :count="24"
                :bar-width="3"
                :gap="1"
                :height="16"
                hue="var(--pt-kpi-1)" />
            </span>
            <span class="rg-mini">
              <span class="rg-mini__k">预计 +{{ formatBytes(trendOf(s).expectedTotal) }}</span>
              <PtBars
                :values="trendOf(s).expected"
                baseline="zero"
                :count="24"
                :bar-width="3"
                :gap="1"
                :height="16"
                hue="var(--pt-kpi-2)" />
            </span>
            <span class="rg-mini">
              <span class="rg-mini__k">分享率 {{ ratioText(trendOf(s).ratioNow) }}</span>
              <PtBars
                v-if="trendOf(s).ratio.length > 1"
                :values="trendOf(s).ratio"
                :count="24"
                :bar-width="3"
                :gap="1"
                :height="16"
                hue="var(--pt-kpi-3)" />
            </span>
          </template>
          <template #status>
            <PtStatusPill dot size="sm" :tone="siteGuardState(s, settings).tone">{{
              siteGuardState(s, settings).label
            }}</PtStatusPill>
          </template>
          <template v-if="s.state === 'tripped'" #actions>
            <el-button size="small" type="danger" @click="openResume(s)">恢复</el-button>
          </template>
        </PtRowCard>
      </div>
    </template>

    <template #footer>
      <span class="pt-foot-note"
        >走势是最近 72 小时的样本，3 小时一格；每次刷新站点用户信息记一个样本<template v-if="status"
          >，比较窗口 {{ settings.window_hours }} 小时</template
        ></span
      >
    </template>
  </PtPanel>
  <RatioGuardResumeDialog v-model="resumeOpen" :site="resumeSite" />
</template>

<style scoped>
.rg-note {
  margin-bottom: 12px;
}

.rg-name {
  font-weight: 600;
  color: var(--pt-t1);
}

.rg-sub {
  font-size: 12px;
  color: var(--pt-t3);
}

/* 指标格：数值在上、走势在下，柱子左对齐数值 */
.rg-metric {
  display: flex;
  flex-direction: column;
  gap: 4px;
  align-items: flex-start;
}

.rg-metric__v {
  font-variant-numeric: tabular-nums;
  color: var(--pt-t1);
}

.rg-detail {
  overflow-wrap: anywhere;
  color: var(--pt-t2);
}

.rg-detail.is-dang {
  color: var(--pt-dang);
}

.rg-cards {
  display: flex;
  flex-direction: column;
  gap: 8px;
}

/* 行卡的 meta 是一行流式排的小字：原因和检测方式各占一整行 */
.rg-row-full {
  flex: 1 1 100%;
  white-space: normal;
}

/* 行卡里的三个小指标：文字在左、柱子在右，一行放不下就换行 */
.rg-mini {
  display: inline-flex;
  gap: 6px;
  align-items: flex-end;
}

.rg-mini__k {
  font-variant-numeric: tabular-nums;
  white-space: nowrap;
}
</style>
