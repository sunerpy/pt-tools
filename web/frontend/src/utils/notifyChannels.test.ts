import { describe, expect, it } from "vitest";

import {
  OUTBOUND_CHANNELS,
  WECOM_CALLBACK_PREFIX,
  apiErrorDetail,
  listText,
  outboundChannel,
  outboundFieldKeys,
  outboundFieldShown,
  outboundPayload,
  outboundProblem,
  splitList,
  wecomCallbackUrl,
} from "./notifyChannels";

describe("notifyChannels", () => {
  it("lists the outbound channels with one required field each", () => {
    expect(OUTBOUND_CHANNELS.map((c) => c.type)).toEqual([
      "bark",
      "serverchan",
      "ntfy",
      "dingtalk",
      "feishu",
      "wecom_app",
      "wecom_aibot",
    ]);
    for (const c of OUTBOUND_CHANNELS.filter((c) => !c.inbound)) {
      expect(c.fields.filter((f) => f.required).length).toBe(1);
    }
    expect(outboundChannel("telegram")).toBeUndefined();
  });

  it("自建服务器的通道有「允许内网地址」开关，其余没有", () => {
    expect(outboundFieldKeys("bark")).toContain("allow_private");
    expect(outboundFieldKeys("ntfy")).toContain("allow_private");
    expect(outboundFieldKeys("dingtalk")).not.toContain("allow_private");
    expect(outboundFieldKeys("telegram")).toEqual([]);
  });

  it("finds the first missing required field", () => {
    expect(outboundProblem("bark", {})).toBe("请填写Device Key");
    expect(outboundProblem("bark", { device_key: " " })).toBe("请填写Device Key");
    expect(outboundProblem("bark", { device_key: "k" })).toBeUndefined();
    expect(outboundProblem("ntfy", { topic: "t" })).toBeUndefined();
    expect(outboundProblem("telegram", {})).toBeUndefined();
  });

  it("按与后端相同的规则查格式", () => {
    expect(outboundProblem("ntfy", { topic: "a.b" })).toContain("Topic 只能是");
    expect(outboundProblem("ntfy", { topic: "t", server_url: "ftp://x" })).toContain("http://");
    expect(outboundProblem("ntfy", { topic: "t", server_url: "https://u:p@x" })).toContain(
      "用户名密码",
    );
    expect(outboundProblem("ntfy", { topic: "t", server_url: "http://192.168.1.2:8080/" })).toBe(
      undefined,
    );
    expect(outboundProblem("bark", { device_key: "k", server_url: "https://x/?a=1" })).toContain(
      "?",
    );
    expect(outboundProblem("serverchan", { send_key: "a/b" })).toBe("SendKey 格式不对");

    const ding = "https://oapi.dingtalk.com/robot/send?access_token=abc";
    expect(outboundProblem("dingtalk", { webhook_url: ding })).toBeUndefined();
    expect(
      outboundProblem("dingtalk", { webhook_url: "https://example.com/robot/send?access_token=a" }),
    ).toContain("oapi.dingtalk.com");
    expect(
      outboundProblem("dingtalk", { webhook_url: "https://oapi.dingtalk.com/robot/send" }),
    ).toContain("access_token");

    expect(
      outboundProblem("feishu", { webhook_url: "https://open.feishu.cn/open-apis/bot/v2/hook/x" }),
    ).toBe(undefined);
    expect(
      outboundProblem("feishu", {
        webhook_url: "https://open.larksuite.com/open-apis/bot/v2/hook/x",
      }),
    ).toBe(undefined);
    expect(outboundProblem("feishu", { webhook_url: ding })).toContain("open.feishu.cn");
  });

  it("接口错误取 detail，不是 JSON 时用原文", () => {
    const body = JSON.stringify({
      error: "invalid_argument",
      detail: "通道配置无效: ntfy topic …",
    });
    expect(apiErrorDetail(new Error(body), "添加失败")).toBe("通道配置无效: ntfy topic …");
    expect(apiErrorDetail(new Error(JSON.stringify({ error: "boom" })), "x")).toBe("boom");
    expect(apiErrorDetail(new Error("HTTP 502"), "x")).toBe("HTTP 502");
    expect(apiErrorDetail(new Error(""), "添加失败")).toBe("添加失败");
    expect(apiErrorDetail(undefined, "添加失败")).toBe("添加失败");
    expect(apiErrorDetail(new Error("null"), "x")).toBe("null");
  });

  describe("企业微信智能机器人", () => {
    const base = { bot_id: "aibBOT01", secret: "s" };

    it("字段名与后端 wecomaibot.parseConfig 一致，能收命令，必填 Bot ID 与 Secret", () => {
      const c = outboundChannel("wecom_aibot")!;
      expect(c.inbound).toBe(true);
      expect(outboundFieldKeys("wecom_aibot")).toEqual([
        "bot_id",
        "secret",
        "default_chat_id",
        "admin_users",
        "allowed_users",
        "proxy_url",
      ]);
      expect(c.fields.filter((f) => f.required).map((f) => f.key)).toEqual(["bot_id", "secret"]);
      expect(outboundProblem("wecom_aibot", {})).toBe("请填写Bot ID");
      expect(outboundProblem("wecom_aibot", { bot_id: "b" })).toBe("请填写Secret");
      expect(outboundProblem("wecom_aibot", base)).toBeUndefined();
      expect(outboundProblem("wecom_aibot", { ...base, bot_id: "a b" })).toContain("Bot ID");
    });

    it("默认会话只填一个 ID；名单区分大小写、按原样发出；代理只认 http 与 socks5", () => {
      expect(
        outboundProblem("wecom_aibot", { ...base, default_chat_id: "ZhangSan" }),
      ).toBeUndefined();
      expect(outboundProblem("wecom_aibot", { ...base, default_chat_id: "a|b" })).toContain(
        "默认会话",
      );
      expect(outboundProblem("wecom_aibot", { ...base, admin_users: "张三" })).toContain("张三");
      expect(
        outboundProblem("wecom_aibot", { ...base, proxy_url: "https://127.0.0.1:443" }),
      ).toContain("socks5://");
      expect(
        outboundProblem("wecom_aibot", { ...base, proxy_url: "socks5://u:p@127.0.0.1:1080" }),
      ).toBeUndefined();
      const out = outboundPayload("wecom_aibot", {
        ...base,
        default_chat_id: " wrkGROUP ",
        admin_users: "ZhangSan, zhangsan",
      });
      expect(out.admin_users).toEqual(["ZhangSan", "zhangsan"]);
      expect(out.default_chat_id).toBe("wrkGROUP");
      expect(out).not.toHaveProperty("callback_key");
    });
  });

  describe("企业微信自建应用", () => {
    const base = { corp_id: "ww0123456789abcdef", agent_id: 1000002, secret: "s" };

    it("字段名与后端 wecomapp.parseConfig 一致，第一个必填项是企业 ID", () => {
      const c = outboundChannel("wecom_app")!;
      expect(c.inbound).toBe(true);
      expect(outboundFieldKeys("wecom_app")).toEqual([
        "corp_id",
        "agent_id",
        "secret",
        "to_user",
        "to_party",
        "to_tag",
        "msg_type",
        "proxy_url",
        "receive_enabled",
        "token",
        "encoding_aes_key",
        "callback_key",
        "admin_users",
        "allowed_users",
      ]);
      expect(c.fields.find((f) => f.required)?.key).toBe("corp_id");
      expect(c.fields.find((f) => f.key === "msg_type")?.options?.[0]?.value).toBe("text");
    });

    it("必填项：企业 ID、AgentId（正整数）与 Secret", () => {
      expect(outboundProblem("wecom_app", {})).toBe("请填写企业 ID");
      expect(outboundProblem("wecom_app", { corp_id: "ww1" })).toBe("请填写AgentId");
      expect(outboundProblem("wecom_app", { corp_id: "ww1", agent_id: 0 })).toBe("请填写AgentId");
      expect(outboundProblem("wecom_app", { corp_id: "ww1", agent_id: 5 })).toBe("请填写Secret");
      expect(outboundProblem("wecom_app", base)).toBeUndefined();
      expect(outboundProblem("wecom_app", { ...base, corp_id: "ww/1" })).toContain("字母与数字");
      expect(outboundProblem("wecom_app", { ...base, to_user: "zhangsan|lisi" })).toBeUndefined();
      expect(outboundProblem("wecom_app", { ...base, to_user: "@all" })).toBeUndefined();
      expect(outboundProblem("wecom_app", { ...base, to_party: "研发" })).toContain("部门 ID");
      expect(outboundProblem("wecom_app", { ...base, proxy_url: "http://127.0.0.1" })).toContain(
        "端口",
      );
      expect(
        outboundProblem("wecom_app", { ...base, proxy_url: "socks5://u:p@127.0.0.1:1080" }),
      ).toBeUndefined();
    });

    it("接收消息关着时不查 Token 与 EncodingAESKey，打开以后要填对", () => {
      const token = outboundChannel("wecom_app")!.fields.find((f) => f.key === "token")!;
      expect(outboundFieldShown(token, base)).toBe(false);
      expect(outboundFieldShown(token, { ...base, receive_enabled: true })).toBe(true);
      const on = { ...base, receive_enabled: true };
      expect(outboundProblem("wecom_app", on)).toBe("请填写Token");
      expect(outboundProblem("wecom_app", { ...on, token: "a-b" })).toContain("英文字母与数字");
      expect(outboundProblem("wecom_app", { ...on, token: "QDG6eK" })).toBe("请填写EncodingAESKey");
      const key = "jWmYm7qr5nMoAUwZRjGtBxmz3KA1tkAj3ykkR6q2B2C";
      expect(
        outboundProblem("wecom_app", { ...on, token: "QDG6eK", encoding_aes_key: key.slice(1) }),
      ).toContain("43 个");
      const ok = { ...on, token: "QDG6eK", encoding_aes_key: key };
      expect(outboundProblem("wecom_app", ok)).toBeUndefined();
      expect(outboundProblem("wecom_app", { ...ok, admin_users: "zhangsan, a<b" })).toBe(
        "名单里要填成员账号（UserID），只能有字母、数字与 _ - @ .：a<b 不是",
      );
    });

    it("发出的配置：名单拆成数组，回调地址与关着的接收消息字段不发", () => {
      expect(
        outboundPayload("wecom_app", {
          ...base,
          secret: " s ",
          to_user: "zhangsan",
          receive_enabled: false,
          token: "old",
          admin_users: "a",
          callback_key: "x",
        }),
      ).toEqual({
        corp_id: "ww0123456789abcdef",
        agent_id: 1000002,
        secret: "s",
        to_user: "zhangsan",
        to_party: "",
        to_tag: "",
        msg_type: "",
        proxy_url: "",
        receive_enabled: false,
      });
      const on = outboundPayload("wecom_app", {
        ...base,
        receive_enabled: true,
        token: "t",
        encoding_aes_key: "k",
        admin_users: "Admin, bob；bob",
        allowed_users: ["carol", " "],
        callback_key: "x",
      });
      expect(on.admin_users).toEqual(["Admin", "bob"]);
      expect(on.allowed_users).toEqual(["carol"]);
      expect(on).not.toHaveProperty("callback_key");
      expect(on.token).toBe("t");
    });

    it("名单的写法与回调地址", () => {
      expect(splitList("a, b，c;d e|a")).toEqual(["a", "b", "c", "d", "e"]);
      expect(listText(["a", "b"])).toBe("a, b");
      expect(listText(undefined)).toBe("");
      const k = "AbCdEfGhIjKlMnOpQrStUvWxYz0123456789_-AbCdE";
      expect(wecomCallbackUrl("https://pt.example.com/", k)).toBe(
        `https://pt.example.com${WECOM_CALLBACK_PREFIX}${k}`,
      );
      expect(WECOM_CALLBACK_PREFIX).toBe("/api/notify/wecom/callback/");
      expect(wecomCallbackUrl("https://pt.example.com", "short")).toBe("");
      expect(wecomCallbackUrl("https://pt.example.com", undefined)).toBe("");
    });
  });
});
