// @vitest-environment happy-dom
/*
 * 钉子：只出站的通道（这里用钉钉）在详情页按 utils/notifyChannels 的字段渲染：读回来的值回显，
 * 保存凭证时连同新填的一起发出；必填项为空、格式不对时不保存；开关按布尔值发出。
 */
import { afterEach, describe, expect, it, vi } from "vitest";
import { createMemoryHistory, createRouter, RouterView } from "vue-router";
import { defineComponent, h, nextTick } from "vue";

import { ApiError } from "@/api";
import { buttonByText, type MountedView, mountView } from "@/test-mount";

const api = vi.hoisted(() => ({
  get: vi.fn(),
  update: vi.fn(),
  test: vi.fn(),
  setup: vi.fn(),
  confirm: vi.fn(),
}));

vi.mock("@/api", async (orig) => {
  const real = await orig<typeof import("@/api")>();
  return {
    ...real,
    chatopsApi: {
      wecomSetup: { status: api.setup, confirm: api.confirm },
      notifications: { get: api.get, update: api.update, test: api.test },
    },
  };
});

let view: MountedView | null = null;
afterEach(() => {
  view?.unmount();
  view = null;
  vi.useRealTimers();
  vi.resetAllMocks();
});

async function mountDetail() {
  const NotificationDetail = (await import("./NotificationDetail.vue")).default;
  const router = createRouter({
    history: createMemoryHistory(),
    routes: [
      { path: "/chatops/notifications/:id", component: NotificationDetail },
      { path: "/chatops/bindings", component: defineComponent({ render: () => null }) },
    ],
  });
  await router.push("/chatops/notifications/7");
  await router.isReady();
  view = mountView(defineComponent({ render: () => h(RouterView) }), { router });
  return router;
}

const input = (id: string) => {
  const el = document.querySelector<HTMLElement>(`[data-testid=${id}]`);
  if (!el) throw new Error(`找不到 ${id}`);
  return (el instanceof HTMLInputElement ? el : el.querySelector("input")) as HTMLInputElement;
};

describe("只出站通道的详情", () => {
  it("钉钉：回显并保存 Webhook 地址、加签密钥与消息格式", async () => {
    api.get.mockResolvedValue({
      id: 7,
      channel_type: "dingtalk",
      name: "钉钉群",
      enabled: true,
      webhook_url: "https://oapi.dingtalk.com/robot/send?access_token=abc",
      msg_type: "text",
    });
    api.update.mockResolvedValue({ status: "ok" });
    await mountDetail();
    await vi.waitFor(() => expect(document.body.textContent).toContain("钉钉群"));
    await vi.waitFor(() => expect(input("cred-webhook_url").value).toContain("access_token=abc"));
    expect(document.body.textContent).toContain("加签密钥");

    const secret = input("cred-secret");
    secret.value = "SECxyz";
    secret.dispatchEvent(new Event("input"));
    await vi.waitFor(() => expect(buttonByText("保存凭证").disabled).toBe(false));
    buttonByText("保存凭证").click();
    await vi.waitFor(() => expect(api.update).toHaveBeenCalledTimes(1));
    const [id, payload] = api.update.mock.calls[0]!;
    expect(id).toBe(7);
    expect(payload).toMatchObject({
      webhook_url: "https://oapi.dingtalk.com/robot/send?access_token=abc",
      secret: "SECxyz",
      msg_type: "text",
    });
  });

  it("必填的 Webhook 地址为空时不保存", async () => {
    api.get.mockResolvedValue({ id: 7, channel_type: "feishu", name: "飞书群", enabled: true });
    await mountDetail();
    await vi.waitFor(() => expect(document.body.textContent).toContain("飞书群"));
    await vi.waitFor(() => expect(buttonByText("保存凭证").disabled).toBe(false));
    buttonByText("保存凭证").click();
    await new Promise((r) => setTimeout(r, 50));
    expect(api.update).not.toHaveBeenCalled();
  });

  it("飞书：Webhook 地址不是飞书的地址时不保存，并写明原因", async () => {
    api.get.mockResolvedValue({
      id: 7,
      channel_type: "feishu",
      name: "飞书群",
      enabled: true,
      webhook_url: "https://oapi.dingtalk.com/robot/send?access_token=abc",
    });
    await mountDetail();
    await vi.waitFor(() => expect(input("cred-webhook_url").value).toContain("dingtalk"));
    await vi.waitFor(() => expect(buttonByText("保存凭证").disabled).toBe(false));
    buttonByText("保存凭证").click();
    await vi.waitFor(() =>
      expect(document.body.textContent).toContain("飞书 Webhook 地址要是 https://open.feishu.cn"),
    );
    expect(api.update).not.toHaveBeenCalled();
  });

  it("Bark：「允许内网地址」回显并按布尔值保存", async () => {
    api.get.mockResolvedValue({
      id: 7,
      channel_type: "bark",
      name: "Bark",
      enabled: true,
      device_key: "dev",
      server_url: "http://192.168.1.5:8080",
      allow_private: true,
    });
    api.update.mockResolvedValue({ status: "ok" });
    await mountDetail();
    await vi.waitFor(() => expect(input("cred-server_url").value).toBe("http://192.168.1.5:8080"));
    const sw = document.querySelector<HTMLElement>("[data-testid=cred-allow_private]")!;
    expect(sw.classList.contains("is-checked")).toBe(true);
    await vi.waitFor(() => expect(buttonByText("保存凭证").disabled).toBe(false));
    buttonByText("保存凭证").click();
    await vi.waitFor(() => expect(api.update).toHaveBeenCalledTimes(1));
    expect(api.update.mock.calls[0]![1]).toMatchObject({
      device_key: "dev",
      server_url: "http://192.168.1.5:8080",
      allow_private: true,
    });

    sw.click();
    await vi.waitFor(() => expect(sw.classList.contains("is-checked")).toBe(false));
    buttonByText("保存凭证").click();
    await vi.waitFor(() => expect(api.update).toHaveBeenCalledTimes(2));
    expect(api.update.mock.calls[1]![1]).toMatchObject({ allow_private: false });
  });

  it("企业微信自建应用：回调地址只读显示，不另外出一个能改随机段的输入框", async () => {
    const key = "Abcdefghijklmnopqrstuvwxyz0123456789_-ABCDE";
    api.get.mockResolvedValue({
      id: 7,
      channel_type: "wecom_app",
      name: "企业微信",
      enabled: true,
      corp_id: "ww0123456789abcdef",
      agent_id: 1000002,
      secret: "s",
      receive_enabled: true,
      token: "QDG6eK",
      encoding_aes_key: "jWmYm7qr5nMoAUwZRjGtBxmz3KA1tkAj3ykkR6q2B2C",
      callback_key: key,
    });
    await mountDetail();
    await vi.waitFor(() =>
      expect(document.querySelector("[data-testid=cred-callback-url]")?.textContent).toContain(
        "/api/notify/wecom/callback/" + key,
      ),
    );
    expect(document.querySelector("[data-testid=cred-callback_key]")).toBeNull();
    const values = [...document.querySelectorAll<HTMLInputElement>("input")].map((i) => i.value);
    expect(values).not.toContain(key);
  });

  it.each([
    {
      type: "wecom_app",
      config: { corp_id: "ww1", agent_id: 123 },
      fields: ["corp_id", "agent_id"],
    },
    { type: "wecom_aibot", config: { bot_id: "bot-1" }, fields: ["bot_id"] },
  ])("$type 已保存的身份不可改，仍可轮换 Secret", async ({ type, config, fields }) => {
    api.get.mockResolvedValue({
      id: 7,
      channel_type: type,
      name: "企业微信",
      enabled: true,
      config_json: { ...config, secret: "current" },
    });
    await mountDetail();
    await vi.waitFor(() => expect(input("cred-secret").value).toBe("current"));
    for (const field of fields) expect(input(`cred-${field}`).disabled).toBe(true);
    expect(input("cred-secret").disabled).toBe(false);
    expect(document.body.textContent).toContain("新建通道并重新绑定");
  });

  it("企业微信智能机器人：通道建好后提示私聊取得 UserID、保存凭证和绑定", async () => {
    api.get.mockResolvedValue({
      id: 7,
      channel_type: "wecom_aibot",
      name: "企业微信智能机器人",
      enabled: true,
      config_json: { bot_id: "bot-1", secret: "current", admin_users: [], allowed_users: [] },
    });
    await mountDetail();
    await vi.waitFor(() => expect(input("cred-bot_id").value).toBe("bot-1"));
    const guide = document.querySelector("[data-testid=wecom-bind-guide]");
    for (const text of [
      "/help",
      "管理员 UserID",
      "保存凭证",
      "ChatOps 绑定",
      "本人账号旁的「绑定」",
    ]) {
      expect(guide?.textContent).toContain(text);
    }
    expect(guide?.querySelector("a")?.getAttribute("href")).toContain("/chatops/bindings");
  });

  it("企业微信空配置允许首次填写身份", async () => {
    api.get.mockResolvedValue({
      id: 7,
      channel_type: "wecom_aibot",
      name: "企业微信",
      enabled: false,
      config_json: {},
    });
    await mountDetail();
    await vi.waitFor(() => expect(input("cred-bot_id").disabled).toBe(false));
    const botID = input("cred-bot_id");
    botID.value = "bot-1";
    botID.dispatchEvent(new Event("input"));
    await vi.waitFor(() => expect(input("cred-bot_id").value).toBe("bot-1"));
    expect(botID.disabled).toBe(false);
  });
});

const bot = (id = 7, details: Record<string, unknown> = {}) => ({
  id,
  channel_type: "wecom_aibot",
  name: "企业微信智能机器人",
  enabled: true,
  config_json: {
    bot_id: "aib" + id,
    secret: "fake",
    admin_users: [],
    allowed_users: [],
    ...details,
  },
});
const candidate = (code: string, ticket: string, offset = 300000) => ({
  code,
  ticket,
  expires_at: new Date(Date.now() + offset).toISOString(),
});
const status = (options = {}) => ({
  has_admin: false,
  has_recipient: false,
  runtime_state: "connected",
  candidates: [],
  ...options,
});
const q = (id: string) => document.querySelector<HTMLElement>(`[data-testid="${id}"]`);
const button = (id: string) => q(id) as HTMLButtonElement;
const confirms = () => [
  ...document.querySelectorAll<HTMLButtonElement>("[data-testid=wecom-admin-confirm]"),
];
async function edit(id: string, value: string) {
  const field = input(id);
  field.value = value;
  field.dispatchEvent(new Event("input"));
  await nextTick();
}
describe("企业微信管理员设置", () => {
  it("没有收件人时突出提示，手动配置或单聊核对后再测试", async () => {
    api.get.mockResolvedValue(bot());
    api.setup.mockResolvedValue(status());
    await mountDetail();
    await vi.waitFor(() => expect(q("wecom-bind-guide")?.textContent).toContain("核对码"));
    expect(q("wecom-bind-guide")?.textContent).toContain("默认会话");
    expect(document.querySelector(".hero__meta")?.textContent).toContain("已连接");
    expect(q("wecom-bind-guide")?.textContent).toContain("管理员 UserID");
    expect(
      q("wecom-bind-guide")!.compareDocumentPosition(q("name-input")!) &
        Node.DOCUMENT_POSITION_FOLLOWING,
    ).toBeTruthy();
    expect(button("run-test-btn").disabled).toBe(true);
    button("wecom-manual").click();
    await nextTick();
    expect(document.activeElement).toBe(input("cred-admin_users"));
    expect(api.test).not.toHaveBeenCalled();
    expect(api.confirm).not.toHaveBeenCalled();
  });
  it("只确认本人核对码，保留默认会话并单独引导 ChatOps 绑定", async () => {
    api.get
      .mockResolvedValueOnce(bot(7, { default_chat_id: "group" }))
      .mockResolvedValue({ ...bot(7, { default_chat_id: "group" }), admin_users: ["Owner"] });
    api.setup.mockResolvedValue(
      status({
        has_recipient: true,
        candidates: [
          candidate("012034", "private-ticket-1"),
          candidate("873100", "private-ticket-2"),
          candidate("999111", "expired", -10),
        ],
      }),
    );
    api.confirm.mockResolvedValue({ status: "ok" });
    await mountDetail();
    await vi.waitFor(() => expect(confirms()).toHaveLength(2));
    expect(api.confirm).not.toHaveBeenCalled();
    expect(document.body.innerHTML).not.toContain("private-ticket");
    expect(document.body.textContent).not.toContain("999111");
    expect(confirms()[0]!.textContent).toContain("012034");
    const selected = confirms().find((b) => b.textContent?.includes("873100"))!;
    selected.click();
    selected.click();
    await vi.waitFor(() => expect(q("wecom-admin-ready")?.textContent).toContain("ChatOps 绑定"));
    expect(api.confirm.mock.calls).toEqual([[7, "private-ticket-2"]]);
    expect(input("cred-admin_users").value).toBe("Owner");
    expect(button("save-cred-btn").disabled).toBe(false);
    expect(button("run-test-btn").disabled).toBe(false);
    expect(input("cred-default_chat_id").value).toBe("group");
    expect(confirms()).toHaveLength(0);
    expect(api.update).not.toHaveBeenCalled();
    expect(api.test).not.toHaveBeenCalled();
  });
  it("修改收件人未保存时不沿用原配置发测试，也不覆盖刚输入的管理员", async () => {
    api.get.mockResolvedValue(bot(7, { default_chat_id: "old" }));
    api.setup.mockResolvedValue(
      status({ has_recipient: true, candidates: [candidate("386125", "short-lived")] }),
    );
    await mountDetail();
    await vi.waitFor(() => expect(confirms()).toHaveLength(1));
    expect(button("run-test-btn").disabled).toBe(false);
    await edit("cred-admin_users", "NewAdmin");
    await edit("cred-default_chat_id", "new");
    expect(button("run-test-btn").disabled).toBe(true);
    button("run-test-btn").click();
    expect(confirms()[0]!.disabled).toBe(true);
    confirms()[0]!.click();
    expect(input("cred-admin_users").value).toBe("NewAdmin");
    expect(api.confirm).not.toHaveBeenCalled();
    expect(api.test).not.toHaveBeenCalled();
    expect(document.body.textContent).toContain("未保存");
  });
  it("只收通知已有绑定时不强制设置管理员，测试错误只展示 detail", async () => {
    api.get.mockResolvedValue(bot());
    api.setup.mockResolvedValue(status({ has_recipient: true }));
    api.test.mockRejectedValue(
      new Error(JSON.stringify({ error: "send_failed", detail: "请先向机器人发一条消息。" })),
    );
    await mountDetail();
    await vi.waitFor(() => expect(q("wecom-bind-guide")?.textContent).toContain("已配置收件人"));
    expect(button("run-test-btn").disabled).toBe(false);
    button("run-test-btn").click();
    await vi.waitFor(() =>
      expect(document.querySelector(".test__result-body")?.textContent).toContain(
        "请先向机器人发一条消息",
      ),
    );
    expect(document.body.textContent).not.toContain("send_failed");
  });
  it("已有管理员时不显示初次核对按钮，也不启动轮询", async () => {
    api.get.mockResolvedValue(bot(7, { admin_users: ["Existing"] }));
    await mountDetail();
    await vi.waitFor(() => expect(q("wecom-admin-ready")).not.toBeNull());
    expect(confirms()).toHaveLength(0);
    expect(api.setup).not.toHaveBeenCalled();
    expect(button("run-test-btn").disabled).toBe(false);
  });
  it("核对码过期后移除旧选择，不提交未确认的账号，仍可手动刷新", async () => {
    api.get.mockResolvedValue(bot());
    api.setup
      .mockResolvedValueOnce(status({ candidates: [candidate("186125", "old")] }))
      .mockResolvedValue(status());
    api.confirm.mockRejectedValue(
      new ApiError(
        409,
        JSON.stringify({ error: "setup_expired", detail: "核对码已失效，请再次私聊。" }),
      ),
    );
    await mountDetail();
    await vi.waitFor(() => expect(confirms()).toHaveLength(1));
    confirms()[0]!.click();
    await vi.waitFor(() => expect(q("wecom-bind-guide")?.textContent).toContain("核对码已失效"));
    expect(confirms()).toHaveLength(0);
    expect(api.update).not.toHaveBeenCalled();
    api.setup.mockResolvedValue(status({ candidates: [candidate("217852", "new")] }));
    button("wecom-setup-refresh").click();
    await vi.waitFor(() => expect(confirms()[0]?.textContent).toContain("217852"));
  });
  it("切换通道后迟到的结果不会把旧候选带到新通道", async () => {
    let release!: (v: unknown) => void;
    api.get.mockImplementation((id: number) => bot(id));
    api.setup
      .mockReturnValueOnce(new Promise((resolve) => (release = resolve)))
      .mockResolvedValue(status({ candidates: [candidate("328888", "another")] }));
    const router = await mountDetail();
    await vi.waitFor(() => expect(api.setup).toHaveBeenCalledTimes(1));
    await router.push("/chatops/notifications/8");
    await vi.waitFor(() => expect(api.setup).toHaveBeenCalledTimes(2));
    release(status({ candidates: [candidate("432210", "old")] }));
    await nextTick();
    await nextTick();
    expect(confirms()).toHaveLength(1);
    expect(confirms()[0]?.textContent).toContain("328888");
    expect(document.body.textContent).not.toContain("432210");
  });

  it("另一页已确认管理员时保留名称草稿，回填新管理员，旧确认不会发出", async () => {
    api.get
      .mockResolvedValueOnce(bot())
      .mockResolvedValue({ ...bot(), admin_users: ["VerifiedOwner"] });
    api.setup
      .mockResolvedValueOnce(status({ candidates: [candidate("187061", "wrong")] }))
      .mockResolvedValue(status({ has_admin: true, has_recipient: true }));
    await mountDetail();
    await vi.waitFor(() => expect(confirms()).toHaveLength(1));
    await edit("name-input", "留住的名称");
    button("wecom-setup-refresh").click();
    await vi.waitFor(() => expect(q("wecom-reload")).not.toBeNull());
    expect(button("run-test-btn").disabled).toBe(true);
    expect(input("name-input").value).toBe("留住的名称");
    expect(input("cred-admin_users").value).toBe("VerifiedOwner");
    expect(confirms()).toHaveLength(0);
    expect(api.confirm).not.toHaveBeenCalled();
  });
  it("其他页新增群接收人、管理员、成员及轮换凭证时，必须先重新核对", async () => {
    const fresh = bot(7, {
      admin_users: ["Owner"],
      secret: "new-secret",
      allowed_users: ["NewMember"],
      default_chat_id: "group",
    });
    api.get.mockResolvedValueOnce(bot()).mockResolvedValue(fresh);
    api.setup.mockResolvedValue(status({ has_admin: true, has_recipient: true }));
    await mountDetail();
    await vi.waitFor(() => expect(q("wecom-reload")).not.toBeNull());
    expect(button("save-cred-btn").disabled).toBe(true);
    expect(button("run-test-btn").disabled).toBe(true);
    expect(input("cred-default_chat_id").value).toBe("group");
    expect(input("cred-secret").value).toBe("new-secret");
    expect(input("cred-admin_users").value).toBe("Owner");
    expect(input("cred-allowed_users").value).toBe("NewMember");
    expect(document.body.textContent).not.toContain("通知默认发给第一位管理员");
    button("wecom-reload").click();
    await vi.waitFor(() => expect(button("run-test-btn").disabled).toBe(false));
    expect(q("wecom-admin-ready")?.textContent).toContain("默认会话");
  });
  it("本地在改密钥时不会被另一页的管理员确认覆盖，保存与测试均等候重载", async () => {
    api.get.mockResolvedValueOnce(bot()).mockResolvedValue(bot(7, { admin_users: ["Someone"] }));
    api.setup
      .mockResolvedValueOnce(status({ candidates: [candidate("953497", "proof")] }))
      .mockResolvedValue(status({ has_admin: true, has_recipient: true }));
    await mountDetail();
    await vi.waitFor(() => expect(confirms()).toHaveLength(1));
    await edit("cred-secret", "local-draft");
    expect(confirms()[0]!.disabled).toBe(true);
    button("wecom-setup-refresh").click();
    await vi.waitFor(() => expect(q("wecom-reload")).not.toBeNull());
    expect(input("cred-secret").value).toBe("local-draft");
    expect(button("save-cred-btn").disabled).toBe(true);
    expect(button("run-test-btn").disabled).toBe(true);
    expect(api.update).not.toHaveBeenCalled();
  });
  it.each([true, false])(
    "核对完成后读详情失败应阻止沿用旧凭证，允许重载（本页确认 %s）",
    async (local) => {
      api.get
        .mockResolvedValueOnce(bot())
        .mockRejectedValueOnce(new DOMException("timeout", "TimeoutError"))
        .mockResolvedValue(bot(7, { admin_users: ["Verified"] }));
      api.setup.mockResolvedValue(
        local
          ? status({ candidates: [candidate("123456", "test")] })
          : status({ has_admin: true, has_recipient: true }),
      );
      api.confirm.mockResolvedValue({ status: "ok" });
      await mountDetail();
      if (local) {
        await vi.waitFor(() => expect(confirms()).toHaveLength(1));
        confirms()[0]!.click();
      }
      await vi.waitFor(() => expect(q("wecom-reload")).not.toBeNull());
      expect(api.get.mock.calls[1]![1]).toBeInstanceOf(AbortSignal);
      expect(button("save-cred-btn").disabled).toBe(true);
      expect(button("run-test-btn").disabled).toBe(true);
      button("wecom-reload").click();
      await vi.waitFor(() => expect(button("run-test-btn").disabled).toBe(false));
      expect(input("cred-admin_users").value).toBe("Verified");
    },
  );
  it("轮询发现核对码，过期停下，手动刷新能恢复，卸载后不再查", async () => {
    vi.useFakeTimers({ toFake: ["Date", "setTimeout", "clearTimeout"] });
    api.get.mockResolvedValue(bot());
    api.setup
      .mockResolvedValueOnce(status())
      .mockImplementation(() => status({ candidates: [candidate("457623", "active")] }));
    await mountDetail();
    await vi.advanceTimersByTimeAsync(100);
    expect(api.setup).toHaveBeenCalledTimes(1);
    expect(confirms()).toHaveLength(0);
    await vi.advanceTimersByTimeAsync(3100);
    expect(confirms()).toHaveLength(1);
    await vi.advanceTimersByTimeAsync(300_000);
    expect(confirms()).toHaveLength(0);
    const count = api.setup.mock.calls.length;
    await vi.advanceTimersByTimeAsync(4000);
    expect(api.setup).toHaveBeenCalledTimes(count);
    button("wecom-setup-refresh").click();
    await vi.advanceTimersByTimeAsync(50);
    expect(api.setup).toHaveBeenCalledTimes(count + 1);
    view!.unmount();
    view = null;
    await vi.advanceTimersByTimeAsync(6000);
    expect(api.setup).toHaveBeenCalledTimes(count + 1);
  });

  it("已设管理员后另一页切换到群，旧页测试前校验目标，未确认就不发", async () => {
    api.get
      .mockResolvedValueOnce(bot(7, { admin_users: ["Owner"] }))
      .mockResolvedValue(bot(7, { admin_users: ["Owner"], default_chat_id: "group" }));
    await mountDetail();
    await vi.waitFor(() => expect(q("wecom-admin-ready")).not.toBeNull());
    button("run-test-btn").click();
    await vi.waitFor(() => expect(q("wecom-reload")).not.toBeNull());
    expect(api.test).not.toHaveBeenCalled();
    expect(button("save-cred-btn").disabled).toBe(true);
  });
  it("手动设置管理员只更新刚编辑的字段和机器人标识，保留其它已保存值", async () => {
    const data = bot(7, { allowed_users: ["Another"], default_chat_id: "group" });
    api.get
      .mockResolvedValueOnce(data)
      .mockResolvedValueOnce(data)
      .mockResolvedValue(
        bot(7, { admin_users: ["Owner"], default_chat_id: "group", allowed_users: ["Another"] }),
      );
    api.setup.mockResolvedValue(status({ has_recipient: true }));
    api.update.mockResolvedValue({ status: "ok" });
    await mountDetail();
    await vi.waitFor(() => expect(q("wecom-manual")).not.toBeNull());
    await edit("cred-admin_users", "Owner");
    button("save-cred-btn").click();
    await vi.waitFor(() =>
      expect(api.update).toHaveBeenCalledWith(7, { bot_id: "aib7", admin_users: ["Owner"] }),
    );
    expect(input("cred-default_chat_id").value).toBe("group");
  });
});
