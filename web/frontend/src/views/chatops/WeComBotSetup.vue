<script setup lang="ts">
import { ApiError, chatopsApi, type WeComSetup } from "@/api";
import PtIcon from "@/components/PtIcon";
import { apiErrorDetail } from "@/utils/notifyChannels";
import { onBeforeUnmount, ref, watch } from "vue";

const props = defineProps<{
  channelId: number;
  enabled: boolean;
  hasRecipient: boolean;
  busy: boolean;
  dirty: boolean;
}>();
const emit = defineEmits<{
  status: [state: WeComSetup["runtime_state"], hasRecipient: boolean];
  pending: [busy: boolean];
  configured: [source: "local" | "external" | "unknown"];
  manual: [];
}>();

type Candidate = WeComSetup["candidates"][number];
const candidates = ref<Candidate[]>([]);
const polling = ref(false);
const posting = ref(false);
const paused = ref(false);
const problem = ref("");
const pollFor = 5 * 60_000;
let until = 0;
let timer: ReturnType<typeof setTimeout> | undefined;
let pending: AbortController | undefined;
let disposed = false;

function stop() {
  clearTimeout(timer);
  pending?.abort();
  pending = undefined;
  polling.value = false;
  candidates.value = [];
}

function refresh() {
  if (posting.value || polling.value || disposed) return;
  paused.value = false;
  problem.value = "";
  until = Date.now() + pollFor;
  void poll();
}

async function poll() {
  if (!props.enabled || disposed || posting.value || polling.value) return;
  if (Date.now() >= until) {
    stop();
    paused.value = true;
    return;
  }
  const request = new AbortController();
  pending = request;
  polling.value = true;
  clearTimeout(timer);
  const timeout = setTimeout(() => request.abort(), 10_000);
  try {
    const info = await chatopsApi.wecomSetup.status(props.channelId, request.signal);
    if (pending !== request) return;
    emit("status", info.runtime_state, info.has_recipient);
    if (info.has_admin) {
      candidates.value = [];
      emit("configured", "external");
      return;
    }
    candidates.value = (info.candidates ?? []).filter(
      (item) => Date.parse(item.expires_at) > Date.now(),
    );
    timer = setTimeout(poll, 3000);
  } catch (e: unknown) {
    if (pending !== request) return;
    stop();
    problem.value =
      e instanceof ApiError && (e.status === 401 || e.status === 403)
        ? "请重新登录后查看管理员设置。"
        : "未能获取核对码，请刷新重试或手动填写 UserID。";
  } finally {
    clearTimeout(timeout);
    if (pending === request) {
      pending = undefined;
      polling.value = false;
    }
  }
}

// 核对码只给人辨认。点击时始终提交对应按钮自己的票据，不按轮询列表中的序号选人。
async function confirm(candidate: Candidate) {
  if (
    disposed ||
    props.dirty ||
    props.busy ||
    posting.value ||
    !props.enabled ||
    !candidates.value.includes(candidate)
  )
    return;
  stop();
  if (Date.parse(candidate.expires_at) <= Date.now()) {
    problem.value = "核对码已过期，请重新私聊机器人发送 /help，再刷新。";
    return;
  }
  posting.value = true;
  emit("pending", true);
  try {
    await chatopsApi.wecomSetup.confirm(props.channelId, candidate.ticket);
    if (!disposed) emit("configured", "local");
  } catch (e: unknown) {
    if (disposed) return;
    if (e instanceof ApiError && e.status === 409) {
      try {
        if (JSON.parse(e.message).error === "setup_expired") {
          problem.value = apiErrorDetail(e, "核对码已过期，请重新私聊机器人发送 /help。");
          return;
        }
      } catch {
        /* 结果不明确时先同步通道 */
      }
    }
    emit("configured", "unknown");
  } finally {
    posting.value = false;
    if (!disposed) emit("pending", false);
  }
}

watch(
  () => props.enabled,
  (enabled) => (enabled ? refresh() : stop()),
  { immediate: true },
);
onBeforeUnmount(() => {
  disposed = true;
  stop();
});
</script>

<template>
  <section
    class="setup"
    :class="{ 'setup--needed': !hasRecipient }"
    data-testid="wecom-bind-guide"
    aria-label="设置企业微信管理员">
    <div class="setup__top">
      <h3>
        <PtIcon name="shield-check" :size="16" />{{
          hasRecipient ? "已配置收件人，可添加管理员" : "发送通知前，请先设置管理员或收件人"
        }}
      </h3>
      <el-button
        v-if="enabled"
        size="small"
        :loading="polling"
        :disabled="posting"
        data-testid="wecom-setup-refresh"
        @click="refresh">
        <PtIcon name="refresh-cw" :size="14" /><span>刷新核对码</span>
      </el-button>
    </div>
    <p v-if="!enabled">请先启用通道。</p>
    <p v-else>
      用自己的企业微信私聊机器人发送 <code>/help</code>，再点与本人私聊回复一致的
      <strong>6 位核对码</strong>。核对码 5 分钟内有效，确认后会立即保存并重连。
    </p>
    <div v-if="candidates.length" class="setup__options" aria-live="polite">
      <el-button
        v-for="item of candidates"
        :key="item.ticket"
        type="primary"
        :disabled="busy || dirty || posting"
        data-testid="wecom-admin-confirm"
        @click="confirm(item)">
        <span class="setup__code">{{ item.code }}</span><span>确认是我，设为管理员</span>
      </el-button>
    </div>
    <p v-if="problem" class="setup__problem" role="alert">{{ problem }}</p>
    <p v-else-if="dirty">凭证修改尚未保存。请先点「保存凭证」或撤销修改。</p>
    <p v-else-if="posting" role="status">正在核对并保存管理员…</p>
    <p v-else-if="paused">已停止自动刷新。取得新核对码后，请点「刷新核对码」。</p>
    <p class="setup__manual">
      已在「允许的成员」中或未收到核对码时，请
      <button type="button" data-testid="wecom-manual" @click="emit('manual')">手动填写</button>。
      将本人 UserID 填入「管理员 UserID」，只收通知可填「默认会话」，再点「保存凭证」。
    </p>
    <p v-if="hasRecipient">设置管理员后，通知优先发到「默认会话」，留空时发给第一位管理员。</p>
    <p>
      要使用命令，请到
      <router-link to="/chatops/bindings">ChatOps 绑定</router-link> 点本人账号旁的「绑定」并确认。
    </p>
  </section>
</template>

<style scoped>
.setup {
  display: grid;
  gap: var(--pt-space-2);
  padding: var(--pt-pad);
  border: 1px solid var(--pt-border);
  border-radius: var(--pt-r-lg);
  font-size: var(--pt-fz-sm);
  color: var(--pt-t2);
  background: var(--pt-surface);
  line-height: 1.65;
  overflow-wrap: anywhere;
}
.setup--needed {
  border-color: color-mix(in srgb, var(--pt-warn) 45%, var(--pt-border));
  background: color-mix(in srgb, var(--pt-warn) 6%, var(--pt-surface));
}
.setup h3,
.setup p {
  margin: 0;
}
.setup h3,
.setup__top,
.setup__options {
  display: flex;
  align-items: center;
  gap: var(--pt-space-2);
  flex-wrap: wrap;
}
.setup h3 {
  font-size: var(--pt-fz-body-lg);
  color: var(--pt-t1);
}
.setup__top {
  justify-content: space-between;
}
.setup__options .el-button {
  margin: 0;
}
.setup__code {
  font: 700 var(--pt-fz-body-lg) var(--pt-font-mono);
  letter-spacing: 0.08em;
  margin-right: var(--pt-space-2);
}
.setup__manual button {
  padding: 0;
  font: inherit;
  background: none;
  border: none;
  cursor: pointer;
}
.setup a,
.setup__manual button {
  color: var(--pt-p);
  text-decoration: underline;
}
.setup__problem {
  color: var(--pt-dang);
}
@media (max-width: 768px) {
  .setup button,
  .setup a {
    display: inline-flex;
    align-items: center;
    min-height: 44px;
  }
}
</style>
