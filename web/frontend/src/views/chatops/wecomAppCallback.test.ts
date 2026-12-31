// @vitest-environment happy-dom
/*
 * 钉子：企业微信自建应用详情页的「重新生成」回调地址。确认以后只发 regenerate_callback 标记（随机段由后端生成，
 * 前端不发任何随机段），再读回新的地址显示出来；取消时什么都不发。
 */
import { afterEach, describe, expect, it, vi } from "vitest";
import { createMemoryHistory, createRouter, RouterView } from "vue-router";
import { defineComponent, h } from "vue";

import { type MountedView, mountView } from "@/test-mount";

const api = vi.hoisted(() => ({ get: vi.fn(), update: vi.fn(), test: vi.fn() }));
const ui = vi.hoisted(() => ({ confirm: vi.fn(), success: vi.fn(), error: vi.fn() }));

vi.mock("@/api", async (orig) => {
  const real = await orig<typeof import("@/api")>();
  return {
    ...real,
    chatopsApi: { notifications: { get: api.get, update: api.update, test: api.test } },
  };
});

vi.mock("element-plus", async (orig) => {
  const real = await orig<typeof import("element-plus")>();
  return {
    ...real,
    ElMessageBox: { confirm: ui.confirm },
    ElMessage: Object.assign(vi.fn(), {
      success: ui.success,
      error: ui.error,
      warning: vi.fn(),
      info: vi.fn(),
    }),
  };
});

const OLD_KEY = "Abcdefghijklmnopqrstuvwxyz0123456789_-ABCDE";
const NEW_KEY = "Zyxwvutsrqponmlkjihgfedcba9876543210-_ZYXWV";

function detail(key: string) {
  return {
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
  };
}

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

const callbackText = () =>
  document.querySelector("[data-testid=cred-callback-url]")?.textContent ?? "";
const regenerateButton = () => {
  const el = document.querySelector<HTMLButtonElement>("[data-testid=cred-callback-regenerate]");
  if (!el) throw new Error("找不到「重新生成」");
  return el;
};

describe("企业微信自建应用的回调地址", () => {
  it("确认以后只发重新生成的标记，再显示读回来的新地址", async () => {
    api.get.mockResolvedValueOnce(detail(OLD_KEY)).mockResolvedValueOnce(detail(NEW_KEY));
    api.update.mockResolvedValue({ status: "ok" });
    ui.confirm.mockResolvedValue("confirm");
    await mountDetail();
    await vi.waitFor(() => expect(callbackText()).toContain(OLD_KEY));
    await vi.waitFor(() => expect(regenerateButton().disabled).toBe(false));

    regenerateButton().click();
    await vi.waitFor(() => expect(api.update).toHaveBeenCalledTimes(1));
    expect(ui.confirm).toHaveBeenCalledTimes(1);
    expect(String(ui.confirm.mock.calls[0]![0])).toContain("旧地址马上失效");
    expect(api.update.mock.calls[0]).toEqual([7, { regenerate_callback: true }]);
    await vi.waitFor(() => expect(callbackText()).toContain(NEW_KEY));
    expect(callbackText()).not.toContain(OLD_KEY);
    expect(ui.success).toHaveBeenCalledWith(
      "已换成新的回调地址，请到企业微信后台把 URL 改成新地址",
    );
  });

  it("取消时什么都不发，地址不变", async () => {
    api.get.mockResolvedValue(detail(OLD_KEY));
    ui.confirm.mockRejectedValue("cancel");
    await mountDetail();
    await vi.waitFor(() => expect(callbackText()).toContain(OLD_KEY));
    await vi.waitFor(() => expect(regenerateButton().disabled).toBe(false));

    regenerateButton().click();
    await vi.waitFor(() => expect(ui.confirm).toHaveBeenCalledTimes(1));
    await Promise.resolve();
    expect(api.update).not.toHaveBeenCalled();
    expect(callbackText()).toContain(OLD_KEY);
  });

  it("后端报错时提示失败，地址不变", async () => {
    api.get.mockResolvedValue(detail(OLD_KEY));
    api.update.mockRejectedValue(new Error("boom"));
    ui.confirm.mockResolvedValue("confirm");
    await mountDetail();
    await vi.waitFor(() => expect(regenerateButton().disabled).toBe(false));

    regenerateButton().click();
    await vi.waitFor(() => expect(ui.error).toHaveBeenCalledTimes(1));
    expect(api.get).toHaveBeenCalledTimes(1);
    expect(callbackText()).toContain(OLD_KEY);
  });
});
