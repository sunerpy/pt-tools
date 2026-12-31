// @vitest-environment happy-dom
/*
 * 站点列表「保号配置」里的「每日自动签到」开关：不支持签到的站点不能打开；以前就开着、后来改成不支持的站点
 * （例如 52PT、Audiences）可以关掉，不然每天的签到记录和汇总里都有一条「不支持」。
 */
import { createPinia, setActivePinia } from "pinia";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { createMemoryHistory, createRouter, RouterView } from "vue-router";
import { defineComponent, h } from "vue";

import type { SiteAttendance } from "@/api";
import { type MountedView, mountView } from "@/test-mount";

const api = vi.hoisted(() => ({
  setEnabled: vi.fn(),
  updateLoginConfig: vi.fn(),
}));

const site = () => ({
  enabled: true,
  auth_method: "cookie",
  cookie: "",
  api_key: "",
  api_url: "",
  passkey: "",
  rss: [],
});

function attendance(name: string, extra: Partial<SiteAttendance>): SiteAttendance {
  return {
    site_name: name,
    site_enabled: true,
    attendance_enabled: false,
    supported: true,
    day: "2026-11-30",
    status: "",
    attempts: 0,
    ...extra,
  };
}

const REASON = "签到页要过 Cloudflare 人机验证，pt-tools 不能自动签到";

vi.mock("@/api", async (orig) => {
  const real = await orig<typeof import("@/api")>();
  return {
    ...real,
    sitesApi: {
      ...real.sitesApi,
      list: vi.fn(() => Promise.resolve({ "52pt": site(), mteam: site() })),
      listLoginStates: vi.fn(() => Promise.resolve([])),
      updateLoginConfig: api.updateLoginConfig,
    },
    attendanceApi: {
      ...real.attendanceApi,
      list: vi.fn(() =>
        Promise.resolve([
          attendance("52pt", {
            supported: false,
            unsupported_reason: REASON,
            attendance_enabled: true,
            status: "unsupported",
          }),
          attendance("mteam", { supported: false, unsupported_reason: "M-Team 没有签到" }),
        ]),
      ),
      setEnabled: api.setEnabled,
    },
    chatopsApi: { ...real.chatopsApi, notifications: { list: vi.fn(() => Promise.resolve([])) } },
    userInfoApi: { ...real.userInfoApi, getTrends: vi.fn(() => Promise.reject(new Error("n/a"))) },
  };
});

let view: MountedView | null = null;

beforeEach(() => {
  setActivePinia(createPinia());
  vi.spyOn(window, "matchMedia").mockImplementation(
    (query: string) =>
      ({
        matches: false,
        media: query,
        onchange: null,
        addEventListener: () => {},
        removeEventListener: () => {},
        addListener: () => {},
        removeListener: () => {},
        dispatchEvent: () => false,
      }) as MediaQueryList,
  );
  api.updateLoginConfig.mockResolvedValue(undefined);
  api.setEnabled.mockResolvedValue(
    attendance("52pt", { supported: false, unsupported_reason: REASON, attendance_enabled: false }),
  );
});

afterEach(() => {
  view?.unmount();
  view = null;
  vi.restoreAllMocks();
  vi.clearAllMocks();
});

async function openConfig(name: string): Promise<HTMLElement> {
  const SiteList = (await import("./SiteList.vue")).default;
  const router = createRouter({
    history: createMemoryHistory(),
    routes: [
      { path: "/sites", component: SiteList },
      { path: "/:p(.*)*", component: { render: () => null } },
    ],
  });
  await router.push("/sites");
  await router.isReady();
  view = mountView(defineComponent({ render: () => h(RouterView) }), { router });
  await vi.waitFor(() =>
    expect(document.querySelector(`[data-testid=login-config-btn-${name}]`)).toBeTruthy(),
  );
  (document.querySelector(`[data-testid=login-config-btn-${name}]`) as HTMLElement).click();
  await vi.waitFor(() =>
    expect(document.querySelector("[data-testid=login-config-attendance]")).toBeTruthy(),
  );
  return document.querySelector("[data-testid=login-config-attendance]") as HTMLElement;
}

describe("站点列表「保号配置」的每日自动签到开关", () => {
  it("不支持签到、也没开着的站点：开关不可点", async () => {
    const toggle = await openConfig("mteam");
    expect(toggle.classList.contains("is-disabled")).toBe(true);
    expect(toggle.classList.contains("is-checked")).toBe(false);
  });

  it("不支持签到、但以前就开着的站点：开关可以关掉，保存时关闭自动签到", async () => {
    const toggle = await openConfig("52pt");
    expect(toggle.classList.contains("is-checked")).toBe(true);
    expect(toggle.classList.contains("is-disabled")).toBe(false);
    expect(document.querySelector("[data-testid=login-config-dialog]")?.textContent).toContain(
      REASON,
    );

    toggle.click();
    await vi.waitFor(() => expect(toggle.classList.contains("is-checked")).toBe(false));
    (document.querySelector("[data-testid=login-config-save]") as HTMLElement).click();
    await vi.waitFor(() => expect(api.setEnabled).toHaveBeenCalledWith("52pt", false));
    expect(api.updateLoginConfig).toHaveBeenCalledWith("52pt", expect.any(Object));
  });
});
