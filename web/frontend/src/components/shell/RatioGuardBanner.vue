<script setup lang="ts">
import { computed, ref } from "vue";
import { useRouter } from "vue-router";

import type { RatioGuardSiteStatus } from "@/api";
import RatioGuardResumeDialog from "@/components/settings/RatioGuardResumeDialog.vue";
import { ratioGuardTripped } from "@/composables/useRatioGuard";
import {
  pausedText,
  RATIO_GUARD_SETTINGS_PATH,
  tripReasonText,
  tripSignature,
} from "@/utils/ratioGuard";
import PtIcon from "../PtIcon";

/**
 * 「分享率保护已停止新增下载」提示条：有站点的分享率保护触发时出现在每页顶上（照 RssTaskBanner 的写法）。
 *
 * 每个已触发的站点一行，写明信号与原因、暂停了几个种子，带「恢复」（弹窗里选要不要同时开始保护暂停的种子）。
 * 关掉只对这个浏览器会话里的这几次触发有效：又有站点触发（或同一站点恢复后再次触发）会再出现。
 */
const DISMISS_KEY = "pt_tools_ratio_guard_banner_dismissed";

const router = useRouter();

function readDismissed(): string {
  try {
    return window.sessionStorage.getItem(DISMISS_KEY) ?? "";
  } catch {
    return "";
  }
}

const dismissed = ref(readDismissed());
const sites = computed(() => ratioGuardTripped.value);
const signature = computed(() => tripSignature(sites.value));
const visible = computed(() => sites.value.length > 0 && dismissed.value !== signature.value);

const title = computed(() =>
  sites.value.length === 1
    ? `${sites.value[0]!.name} 的分享率保护已触发`
    : `${sites.value.length} 个站点的分享率保护已触发`,
);

function dismiss() {
  dismissed.value = signature.value;
  try {
    window.sessionStorage.setItem(DISMISS_KEY, signature.value);
  } catch {
    // 无痕模式拿不到 sessionStorage：这次关掉，刷新后会再出现
  }
}

const resumeOpen = ref(false);
const resumeSite = ref<RatioGuardSiteStatus | null>(null);

function openResume(s: RatioGuardSiteStatus) {
  resumeSite.value = s;
  resumeOpen.value = true;
}
</script>

<template>
  <div
    v-if="visible"
    class="pt-note pt-note--dang rg-banner"
    role="status"
    aria-live="polite"
    data-testid="ratio-guard-banner">
    <PtIcon name="shield" :size="14" class="pt-note__icon" />
    <div class="rg-banner__body">
      <p class="rg-banner__head">
        <strong class="pt-note__title">{{ title }}</strong>
        <span class="rg-banner__sep">·</span>
        已停止新增下载，确认原因以后手动恢复
      </p>
      <ul class="rg-banner__sites">
        <li
          v-for="s in sites"
          :key="s.site"
          class="rg-banner__site"
          :data-testid="`ratio-guard-banner-${s.site}`">
          <p class="rg-banner__text">
            <b v-if="sites.length > 1" class="rg-banner__name">{{ s.name }}</b>
            {{ tripReasonText(s) }}<template v-if="pausedText(s)">；{{ pausedText(s) }}</template>
          </p>
          <el-button
            size="small"
            type="danger"
            :data-testid="`ratio-guard-resume-${s.site}`"
            @click="openResume(s)">
            恢复
          </el-button>
        </li>
      </ul>
      <div class="rg-banner__acts">
        <el-button size="small" link type="primary" @click="router.push(RATIO_GUARD_SETTINGS_PATH)">
          查看各站点状态
        </el-button>
      </div>
    </div>
    <button
      type="button"
      class="rg-banner__x"
      aria-label="暂时不提示"
      data-testid="ratio-guard-banner-dismiss"
      @click="dismiss">
      <PtIcon name="x" :size="14" />
    </button>
  </div>
  <!-- 弹窗放在提示条外面：恢复成功、提示条随即消失时弹窗不跟着被拆掉 -->
  <RatioGuardResumeDialog v-model="resumeOpen" :site="resumeSite" />
</template>

<style scoped>
.rg-banner {
  flex: 0 0 auto;
  align-items: flex-start;
  margin-bottom: var(--pt-space-4);
}

/*
 * 宽屏（≥1181）的内容列本身没有左右内边距：照 v2 升级横幅按卡片层处理，左右内缩 16，
 * 下面的页面自己留上边距。窄屏内容列已经内缩 16，就只留下边距。
 */
@media (min-width: 1181px) {
  .rg-banner {
    margin: var(--pt-pad) var(--pt-pad) 0;
  }
}

.rg-banner__body {
  display: flex;
  flex: 1 1 auto;
  flex-direction: column;
  gap: var(--pt-space-2);
  min-width: 0;
}

.rg-banner__head {
  margin: 0;
}

.rg-banner__sep {
  margin: 0 4px;
  color: var(--pt-t4);
}

.rg-banner__sites {
  display: flex;
  flex-direction: column;
  gap: var(--pt-space-2);
  margin: 0;
  padding: 0;
  list-style: none;
}

.rg-banner__site {
  display: flex;
  gap: var(--pt-space-2) var(--pt-space-3);
  align-items: center;
  min-width: 0;
}

.rg-banner__text {
  flex: 1 1 auto;
  min-width: 0;
  margin: 0;
  overflow-wrap: anywhere;
}

.rg-banner__name {
  margin-right: 4px;
  font-weight: 600;
  color: var(--pt-t1);
}

.rg-banner__site .el-button {
  flex: 0 0 auto;
  margin: 0;
}

.rg-banner__acts {
  display: flex;
  gap: var(--pt-space-2);
}

.rg-banner__acts .el-button {
  margin: 0;
}

/* 关闭钮与 RSS 任务提示条上的 × 同一套：24×24、hover 才显底 */
.rg-banner__x {
  display: inline-flex;
  flex: 0 0 auto;
  align-items: center;
  justify-content: center;
  width: 24px;
  height: 24px;
  padding: 0;
  color: var(--pt-t3);
  cursor: pointer;
  background: none;
  border: 0;
  border-radius: var(--pt-r-sm);
}

.rg-banner__x:hover {
  color: var(--pt-t1);
  background: var(--pt-hover);
}

/* 手机：原因在上、「恢复」在下占满一行，触控高度 */
@media (max-width: 768px) {
  .rg-banner__site {
    flex-wrap: wrap;
  }

  .rg-banner__site .el-button {
    flex: 1 0 100%;
    min-height: var(--pt-m-touch);
  }
}
</style>
