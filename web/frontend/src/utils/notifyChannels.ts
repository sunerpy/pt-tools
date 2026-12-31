import type { LucideIconName } from "@/icons/lucide";

/**
 * 按字段渲染的通知通道（路线图 M8 的只出站通道，以及企业微信自建应用与智能机器人）：类型名与后端适配器的注册名一致
 * （internal/notify/adapter/<type>），字段名与适配器解析的 ConfigJSON 一致。新建对话框与详情页都填全部字段：
 * 自建服务器的地址与鉴权要在创建时就填好，不然通道一创建就会先连默认的公共服务器。
 *
 * pattern 是页面上的即时提示，与适配器的检查同一套规则；后端保存前还会再查一遍（CheckConfig）。
 *
 * kind 的几种特别的：
 *   - list：编辑框里用逗号分开，保存时拆成字符串数组（名单）；pattern 按每一项查；
 *   - callback：只读，显示回调地址并可复制（值是后端生成的随机段，不随表单发出）。
 * showWhen 是开关字段的键：那个开关打开时才显示、才查必填与格式，关着时也不发出（后端保留原值）。
 */
export interface OutboundField {
  key: OutboundFieldKey;
  label: string;
  kind?: "text" | "password" | "number" | "select" | "switch" | "list" | "callback";
  placeholder?: string;
  tip?: string;
  required?: boolean;
  options?: { label: string; value: string }[];
  min?: number;
  max?: number;
  pattern?: RegExp;
  patternMessage?: string;
  showWhen?: OutboundFieldKey;
}

export type OutboundFieldKey =
  | "server_url"
  | "device_key"
  | "group"
  | "sound"
  | "send_key"
  | "topic"
  | "token"
  | "username"
  | "password"
  | "priority"
  | "webhook_url"
  | "secret"
  | "msg_type"
  | "allow_private"
  | "corp_id"
  | "agent_id"
  | "to_user"
  | "to_party"
  | "to_tag"
  | "proxy_url"
  | "admin_users"
  | "allowed_users"
  | "receive_enabled"
  | "encoding_aes_key"
  | "callback_key"
  | "bot_id"
  | "default_chat_id";

const SERVER_URL = /^https?:\/\/[^\s/?#@]+(\/[^\s?#]*)?$/i;
const SERVER_URL_MESSAGE = "服务器地址要以 http:// 或 https:// 开头，不能带用户名密码、? 或 #";

/** 自建服务器在本机或内网时要打开的开关（后端连接前按解析出的 IP 检查） */
const ALLOW_PRIVATE: OutboundField = {
  key: "allow_private",
  label: "允许内网地址",
  kind: "switch",
  tip: "服务器在本机或内网（如 192.168.x.x、NAS 上的 Docker）时打开；用官方或公网服务器时保持关闭",
};

export interface OutboundChannel {
  type: string;
  label: string;
  icon: LucideIconName;
  color: string;
  fields: OutboundField[];
  /** 能收命令（要绑定、有名单）：企业微信自建应用打开接收消息以后 */
  inbound?: boolean;
}

/** 企业微信自建应用的回调地址前缀，与后端 wecomapp.CallbackPrefix 相同 */
export const WECOM_CALLBACK_PREFIX = "/api/notify/wecom/callback/";

/* 与后端 wecomapp.parseConfig 同一套规则 */
const WECOM_USER_ID = /^[A-Za-z0-9_.@-]{1,64}$/;
const WECOM_IDS = /^\s*[A-Za-z0-9_.@-]+(\s*[|,，;；\s]\s*[A-Za-z0-9_.@-]+)*\s*$/;
const WECOM_NUM_IDS = /^\s*[0-9]+(\s*[|,，;；\s]\s*[0-9]+)*\s*$/;

const WECOM_APP: OutboundChannel = {
  type: "wecom_app",
  label: "企业微信自建应用",
  icon: "building-2",
  color: "var(--pt-ok)",
  inbound: true,
  fields: [
    {
      key: "corp_id",
      label: "企业 ID",
      required: true,
      placeholder: "ww 开头的 18 位",
      tip: "管理后台「我的企业 → 企业信息」最下面",
      pattern: /^\s*[A-Za-z0-9]{1,64}\s*$/,
      patternMessage: "企业 ID 只能是字母与数字",
    },
    {
      key: "agent_id",
      label: "AgentId",
      kind: "number",
      required: true,
      min: 1,
      tip: "管理后台「应用管理 → 这个应用」的详情页",
    },
    {
      key: "secret",
      label: "Secret",
      kind: "password",
      required: true,
      tip: "应用详情页的 Secret，要在企业微信里查看；重置以后要填新的",
      pattern: /^\s*\S+\s*$/,
      patternMessage: "Secret 中间不能有空白",
    },
    {
      key: "to_user",
      label: "默认成员（可选）",
      placeholder: "zhangsan|lisi，或 @all",
      tip: "没有指定收件人的通知（每日战报、签到…）发给谁；填成员账号（UserID），多个用 | 分开；@all 是应用可见范围里的全部成员",
      pattern: WECOM_IDS,
      patternMessage: "默认成员要填成员账号（UserID），多个用 | 分开",
    },
    {
      key: "to_party",
      label: "默认部门 ID（可选）",
      placeholder: "2|3",
      pattern: WECOM_NUM_IDS,
      patternMessage: "部门 ID 是数字，多个用 | 分开",
    },
    {
      key: "to_tag",
      label: "默认标签 ID（可选）",
      placeholder: "1",
      pattern: WECOM_NUM_IDS,
      patternMessage: "标签 ID 是数字，多个用 | 分开",
    },
    {
      key: "msg_type",
      label: "消息格式",
      kind: "select",
      tip: "微信插件里只显示文本；只在企业微信里看时可以选 Markdown 或文本卡片（有链接的通知才用卡片）",
      options: [
        { label: "文本", value: "text" },
        { label: "Markdown", value: "markdown" },
        { label: "文本卡片", value: "textcard" },
      ],
    },
    {
      key: "proxy_url",
      label: "代理地址（可选）",
      kind: "password",
      placeholder: "http://127.0.0.1:7890 或 socks5://…",
      tip: "企业微信只认「企业可信IP」里的出口 IP：出口不固定时经一个出口固定的代理发；留空时跟环境变量 HTTPS_PROXY",
      pattern: /^\s*(https?|socks5h?):\/\/[^\s/?#]+:\d+\/?\s*$/i,
      patternMessage: "代理地址要以 http://、https:// 或 socks5:// 开头，并带上主机与端口",
    },
    {
      key: "receive_enabled",
      label: "接收消息",
      kind: "switch",
      tip: "打开以后成员可以给应用发命令、和 AI 助手对话；要把下面的回调地址经反向代理放到公网上",
    },
    {
      key: "token",
      label: "Token",
      kind: "password",
      required: true,
      showWhen: "receive_enabled",
      tip: "和企业微信后台「接收消息 → 设置 API 接收」里填的一样",
      pattern: /^\s*[A-Za-z0-9]{1,32}\s*$/,
      patternMessage: "Token 只能是英文字母与数字，不超过 32 位",
    },
    {
      key: "encoding_aes_key",
      label: "EncodingAESKey",
      kind: "password",
      required: true,
      showWhen: "receive_enabled",
      tip: "和企业微信后台「接收消息 → 设置 API 接收」里填的一样",
      pattern: /^\s*[A-Za-z0-9]{43}\s*$/,
      patternMessage: "EncodingAESKey 要是 43 个英文字母或数字",
    },
    {
      key: "callback_key",
      label: "回调地址",
      kind: "callback",
      showWhen: "receive_enabled",
      tip: "填进企业微信后台「接收消息 → 设置 API 接收」的 URL；企业微信经公网访问，用反向代理时把前面换成公网地址。地址泄露时到通道详情里点「重新生成」，旧地址马上失效",
    },
    {
      key: "admin_users",
      label: "管理员 UserID",
      kind: "list",
      showWhen: "receive_enabled",
      placeholder: "zhangsan, lisi",
      tip: "能发命令的成员；名单外的人发消息时应用会回他的 UserID。用逗号分开",
      pattern: WECOM_USER_ID,
      patternMessage: "名单里要填成员账号（UserID），只能有字母、数字与 _ - @ .",
    },
    {
      key: "allowed_users",
      label: "允许的成员 UserID",
      kind: "list",
      showWhen: "receive_enabled",
      placeholder: "wangwu",
      tip: "也能发命令，权限与绑定时的设置有关。用逗号分开",
      pattern: WECOM_USER_ID,
      patternMessage: "名单里要填成员账号（UserID），只能有字母、数字与 _ - @ .",
    },
  ],
};

/*
 * 与后端 wecomaibot.validID 同一套规则：1 到 128 个可见的 ASCII 字符，不含名单的分隔符（逗号、分号、|）。
 * 官方文档没有写 BotID、UserID 与会话 ID 的字符集；机器人的创建者不是企业超级管理员时 userid 是加密过的，区分大小写。
 */
const AIBOT_ID = /^[\x21-\x2b\x2d-\x3a\x3c-\x7b\x7d\x7e]{1,128}$/;

const WECOM_AIBOT: OutboundChannel = {
  type: "wecom_aibot",
  label: "企业微信智能机器人",
  icon: "bot",
  color: "var(--pt-ok)",
  inbound: true,
  fields: [
    {
      key: "bot_id",
      label: "Bot ID",
      required: true,
      tip: "企业微信客户端「工作台 → 智能机器人」里创建机器人，选「API 模式」与「使用长连接」以后页面上显示的 Bot ID",
      pattern: /^\s*[\x21-\x2b\x2d-\x3a\x3c-\x7b\x7d\x7e]{1,128}\s*$/,
      patternMessage: "Bot ID 格式不对：只能是英文字母、数字与符号，中间不能有空白",
    },
    {
      key: "secret",
      label: "Secret",
      kind: "password",
      required: true,
      tip: "和 Bot ID 一起显示的长连接专用 Secret",
      pattern: /^\s*\S+\s*$/,
      patternMessage: "Secret 中间不能有空白",
    },
    {
      key: "default_chat_id",
      label: "默认会话（可选）",
      placeholder: "成员的 UserID，或群的会话 ID",
      tip: "没有指定收件人的通知（每日战报、签到…）推送到哪：单聊填成员的 UserID，群聊填群的会话 ID（日志「收到消息」那一行的 chatid）。只能推送到给机器人发过消息的会话；留空时发给第一个管理员",
      pattern: /^\s*[\x21-\x2b\x2d-\x3a\x3c-\x7b\x7d\x7e]{1,128}\s*$/,
      patternMessage: "默认会话只填一个：成员的 UserID 或群的会话 ID",
    },
    {
      key: "admin_users",
      label: "管理员 UserID",
      kind: "list",
      placeholder: "ZhangSan, lisi",
      tip: "能发命令的成员；名单外的人单聊机器人时会收到他的 UserID，原样填进来（区分大小写）。用逗号分开",
      pattern: AIBOT_ID,
      patternMessage: "名单里要填成员的 UserID（英文字母、数字与符号）",
    },
    {
      key: "allowed_users",
      label: "允许的成员 UserID",
      kind: "list",
      placeholder: "wangwu",
      tip: "也能发命令，权限与绑定时的设置有关。用逗号分开",
      pattern: AIBOT_ID,
      patternMessage: "名单里要填成员的 UserID（英文字母、数字与符号）",
    },
    {
      key: "proxy_url",
      label: "代理地址（可选）",
      kind: "password",
      placeholder: "http://127.0.0.1:7890 或 socks5://…",
      tip: "长连接经这个代理连企业微信；留空时跟环境变量 HTTPS_PROXY",
      pattern: /^\s*(http|socks5h?):\/\/[^\s/?#]+:\d+\/?\s*$/i,
      patternMessage: "代理地址要以 http:// 或 socks5:// 开头，并带上主机与端口",
    },
  ],
};

export const OUTBOUND_CHANNELS: readonly OutboundChannel[] = [
  {
    type: "bark",
    label: "Bark",
    icon: "smartphone",
    color: "var(--pt-info)",
    fields: [
      {
        key: "device_key",
        label: "Device Key",
        kind: "password",
        required: true,
        placeholder: "Bark App 里推送地址中的那一段",
        tip: "Bark App 首页的推送地址形如 https://api.day.app/<Device Key>/…",
      },
      {
        key: "server_url",
        label: "服务器地址（可选）",
        placeholder: "https://api.day.app",
        tip: "自建 bark-server 时填自己的地址；留空用官方服务器",
        pattern: SERVER_URL,
        patternMessage: SERVER_URL_MESSAGE,
      },
      ALLOW_PRIVATE,
      { key: "group", label: "分组（可选）", placeholder: "pt-tools" },
      { key: "sound", label: "铃声（可选）", placeholder: "minuet" },
    ],
  },
  {
    type: "serverchan",
    label: "Server 酱",
    icon: "bell-ring",
    color: "var(--pt-ok)",
    fields: [
      {
        key: "send_key",
        label: "SendKey",
        kind: "password",
        required: true,
        placeholder: "SCT… 或 sctp…",
        tip: "Turbo 版的 SCT… 与 Server 酱³ 的 sctp… 都可以",
        pattern: /^\s*[^\s/?#%]+\s*$/,
        patternMessage: "SendKey 格式不对",
      },
    ],
  },
  {
    type: "ntfy",
    label: "ntfy",
    icon: "bell-dot",
    color: "var(--pt-p)",
    fields: [
      {
        key: "topic",
        label: "Topic",
        required: true,
        placeholder: "pt-tools-xxxx",
        tip: "字母、数字、- 和 _，最多 64 个字符；公共服务器上的 topic 谁知道名字都能订阅，起一个不好猜的",
        pattern: /^\s*[-_A-Za-z0-9]{1,64}\s*$/,
        patternMessage: "Topic 只能是字母、数字、- 和 _，最多 64 个字符",
      },
      {
        key: "server_url",
        label: "服务器地址（可选）",
        placeholder: "https://ntfy.sh",
        tip: "自建 ntfy 时填自己的地址；留空用公共服务器",
        pattern: SERVER_URL,
        patternMessage: SERVER_URL_MESSAGE,
      },
      ALLOW_PRIVATE,
      { key: "token", label: "Access Token（可选）", kind: "password", placeholder: "tk_…" },
      { key: "username", label: "用户名（可选）" },
      { key: "password", label: "密码（可选）", kind: "password" },
      {
        key: "priority",
        label: "优先级（可选）",
        kind: "number",
        min: 0,
        max: 5,
        tip: "1 最低、5 最高，0 用服务器的默认值",
      },
    ],
  },
  {
    type: "dingtalk",
    label: "钉钉群机器人",
    icon: "message-square-text",
    color: "var(--pt-info)",
    fields: [
      {
        key: "webhook_url",
        label: "Webhook 地址",
        kind: "password",
        required: true,
        placeholder: "https://oapi.dingtalk.com/robot/send?access_token=…",
        pattern: /^\s*https:\/\/oapi\.dingtalk\.com\/robot\/send\?(.*&)?access_token=[^&#\s]+/i,
        patternMessage:
          "钉钉 Webhook 地址要是 https://oapi.dingtalk.com/robot/send?access_token=… 的形式",
      },
      {
        key: "secret",
        label: "加签密钥（可选）",
        kind: "password",
        placeholder: "SEC…",
        tip: "机器人安全设置选了「加签」时填 SEC 开头的密钥；选「自定义关键词」时消息里要含有关键词",
      },
      {
        key: "msg_type",
        label: "消息格式",
        kind: "select",
        options: [
          { label: "Markdown", value: "markdown" },
          { label: "纯文本", value: "text" },
        ],
      },
    ],
  },
  {
    type: "feishu",
    label: "飞书群机器人",
    icon: "send-horizontal",
    color: "var(--pt-warn)",
    fields: [
      {
        key: "webhook_url",
        label: "Webhook 地址",
        kind: "password",
        required: true,
        placeholder: "https://open.feishu.cn/open-apis/bot/v2/hook/…",
        tip: "Lark 国际版的地址是 https://open.larksuite.com/open-apis/bot/v2/hook/…",
        pattern:
          /^\s*https:\/\/open\.(feishu\.cn|larksuite\.com)\/open-apis\/bot\/v2\/hook\/[^/?#\s]+\s*$/i,
        patternMessage:
          "飞书 Webhook 地址要是 https://open.feishu.cn/open-apis/bot/v2/hook/… 的形式",
      },
      {
        key: "secret",
        label: "签名密钥（可选）",
        kind: "password",
        tip: "机器人安全设置开了「签名校验」时填",
      },
    ],
  },
  WECOM_APP,
  WECOM_AIBOT,
];

/** 按类型取按字段渲染的通道的定义；不是这几种时返回 undefined */
export function outboundChannel(type: string | undefined): OutboundChannel | undefined {
  return OUTBOUND_CHANNELS.find((c) => c.type === type);
}

/** 该类型的字段名：新建与保存时只发这些字段，换类型后上一个类型填的值不会跟着发出去 */
export function outboundFieldKeys(type: string | undefined): OutboundFieldKey[] {
  return outboundChannel(type)?.fields.map((f) => f.key) ?? [];
}

/** 字段现在显不显示：有 showWhen 的，那个开关打开时才显示 */
export function outboundFieldShown(f: OutboundField, values: Record<string, unknown>): boolean {
  return !f.showWhen || values[f.showWhen] === true;
}

/** 名单的写法：逗号、分号、| 与空白都算分隔，去掉空项与重复 */
export function splitList(raw: unknown): string[] {
  const items = Array.isArray(raw)
    ? raw.map((x) => String(x ?? ""))
    : String(raw ?? "").split(/[,，;；|\s]+/);
  const out: string[] = [];
  for (const item of items) {
    const v = item.trim();
    if (v && !out.includes(v)) out.push(v);
  }
  return out;
}

/** 名单在编辑框里的样子：数组用逗号连起来 */
export function listText(raw: unknown): string {
  return splitList(raw).join(", ");
}

/**
 * 要发出的字段与值：开关是布尔、数字是数字、名单是数组，其余去掉首尾空白的文字；
 * 回调地址（后端生成）与没显示的字段（开关关着）不发，后端保留原值。
 */
export function outboundPayload(
  type: string | undefined,
  values: Record<string, unknown>,
): Record<string, unknown> {
  const out: Record<string, unknown> = {};
  for (const f of outboundChannel(type)?.fields ?? []) {
    if (f.kind === "callback" || !outboundFieldShown(f, values)) continue;
    const v = values[f.key];
    if (f.kind === "switch") out[f.key] = v === true;
    else if (f.kind === "number") out[f.key] = typeof v === "number" ? v : Number(v ?? 0) || 0;
    else if (f.kind === "list") out[f.key] = splitList(v);
    else out[f.key] = String(v ?? "").trim();
  }
  return out;
}

/** 企业微信自建应用的回调地址：origin 是 pt-tools 网页的地址；还没生成随机段时为空串 */
export function wecomCallbackUrl(origin: string, key: unknown): string {
  const k = typeof key === "string" ? key.trim() : "";
  if (!/^[A-Za-z0-9_-]{43}$/.test(k)) return "";
  return origin.replace(/\/+$/, "") + WECOM_CALLBACK_PREFIX + k;
}

/** 第一个没填的必填项或格式不对的字段的提示；都没问题时返回 undefined */
export function outboundProblem(
  type: string | undefined,
  values: Record<string, unknown>,
): string | undefined {
  for (const f of outboundChannel(type)?.fields ?? []) {
    if (!outboundFieldShown(f, values)) continue;
    const v = values[f.key];
    if (f.kind === "switch" || f.kind === "callback") continue;
    if (f.kind === "number") {
      const n = typeof v === "number" ? v : Number(v);
      if (f.required && !(Number.isFinite(n) && n >= (f.min ?? 1))) return `请填写${f.label}`;
      continue;
    }
    if (f.kind === "list") {
      const bad = splitList(v).find((item) => f.pattern && !f.pattern.test(item));
      if (bad !== undefined) return `${f.patternMessage}：${bad} 不是`;
      continue;
    }
    const text = String(v ?? "").trim();
    if (f.required && text === "") return `请填写${f.label}`;
    if (text !== "" && f.pattern && !f.pattern.test(text)) return f.patternMessage;
  }
  return undefined;
}

/** 接口错误的原因：ChatOps 接口回 {"error": "…", "detail": "…"}，取 detail；不是这个格式时用原文 */
export function apiErrorDetail(e: unknown, fallback: string): string {
  const raw = (e as Error | undefined)?.message || "";
  if (!raw) return fallback;
  try {
    const parsed = JSON.parse(raw) as { detail?: unknown; error?: unknown } | null;
    if (parsed && typeof parsed === "object") {
      if (typeof parsed.detail === "string" && parsed.detail) return parsed.detail;
      if (typeof parsed.error === "string" && parsed.error) return parsed.error;
    }
  } catch {
    /* 不是 JSON：用原文 */
  }
  return raw;
}
