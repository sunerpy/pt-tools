// @vitest-environment happy-dom
/*
 * 钉子：只出站的通道（这里用钉钉）在详情页按 utils/notifyChannels 的字段渲染：读回来的值回显，
 * 保存凭证时连同新填的一起发出；必填项为空、格式不对时不保存；开关按布尔值发出。
 */
import { afterEach, describe, expect, it, vi } from "vitest";
import { createMemoryHistory, createRouter, RouterView } from "vue-router";
import { defineComponent, h } from "vue";

import { buttonByText, type MountedView, mountView } from "@/test-mount";

const api = vi.hoisted(() => ({ get: vi.fn(), update: vi.fn(), test: vi.fn() }));

vi.mock("@/api", async (orig) => {
  const real = await orig<typeof import("@/api")>();
  return {
    ...real,
    chatopsApi: { notifications: { get: api.get, update: api.update, test: api.test } },
  };
});

let view: MountedView | null = null;
afterEach(() => {
  view?.unmount();
  view = null;
  vi.clearAllMocks();
});

async function mountDetail() {
  const NotificationDetail = (await import("./NotificationDetail.vue")).default;
  const router = createRouter({
    history: createMemoryHistory(),
    routes: [{ path: "/chatops/notifications/:id", component: NotificationDetail }],
  });
  await router.push("/chatops/notifications/7");
  await router.isReady();
  view = mountView(defineComponent({ render: () => h(RouterView) }), { router });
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
