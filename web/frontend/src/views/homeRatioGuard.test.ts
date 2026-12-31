// @vitest-environment happy-dom
/*
 * 钉子：首页「待处理」里分享率保护这一类。/api/home 不给它，首页按 GET /api/ratio-guard 的一份补在最前面：
 * 一个站点写「HDSky 分享率保护已触发」，多个写个数；点 chip 去全局设置的分享率保护，抽屉里每个站点一行带原因；
 * 计数与页头摘要跟着加上；没有站点触发时首页不变。
 */
import { createPinia, setActivePinia } from "pinia";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { createMemoryHistory, createRouter, type Router } from "vue-router";

import type { HomeData, RatioGuardSiteStatus } from "@/api";
import { refreshRatioGuard, resetRatioGuardForTest } from "@/composables/useRatioGuard";
import { type MountedView, mountView } from "@/test-mount";

const home = vi.hoisted(() => ({ get: vi.fn() }));
const guard = vi.hoisted(() => ({ status: vi.fn() }));

vi.mock("@/api", async (orig) => {
  const real = await orig<typeof import("@/api")>();
  return {
    ...real,
    homeApi: home,
    nasApi: { ...real.nasApi, get: vi.fn(() => Promise.reject(new Error("NAS 监控没有启动"))) },
    mediaApi: { ...real.mediaApi, settings: vi.fn(async () => ({ image_base_url: "" })) },
    ratioGuardApi: { ...real.ratioGuardApi, status: guard.status },
  };
});

function data(): HomeData {
  const none = { data: null, error: "不在这个测试里" };
  return {
    at: "2026-12-18T10:00:00Z",
    calendar: none,
    todo: {
      data: {
        groups: [
          {
            kind: "backup",
            count: 1,
            label: "备份 3 天没成功",
            target: "/global?section=backup",
            tone: "warn",
          },
        ],
        items: [{ kind: "backup", title: "备份 3 天没成功", target: "/global?section=backup" }],
      },
    },
    resume: none,
    recent: none,
    downloaders: none,
    storage: none,
    status: none,
    nas: none,
  } as unknown as HomeData;
}

function tripped(over: Partial<RatioGuardSiteStatus> = {}): RatioGuardSiteStatus {
  return {
    site: "hdsky",
    name: "HDSky",
    state: "tripped",
    signal: "billable",
    signal_label: "计费下载异常",
    reason: "24 小时内多出 1.4 TB",
    tripped_at: "2026-12-18T02:00:00Z",
    disabled: false,
    active: true,
    entrances: { brush: 1, rss: 0, free_watch: 0, subscriptions: 0 },
    paused: 0,
    pause_pending: 0,
    resume_pending: 0,
    samples: [],
    ...over,
  };
}

let view: MountedView | null = null;
let router: Router;

async function mount(sites: RatioGuardSiteStatus[]) {
  guard.status.mockResolvedValue({
    settings: {
      enabled: true,
      billable_enabled: true,
      billable_gib: 50,
      ratio_drop_enabled: true,
      ratio_drop_pct: 15,
      window_hours: 24,
      interval_min: 60,
      channel_ids: [],
    },
    tripped: sites.length,
    sites,
  });
  await refreshRatioGuard();
  home.get.mockResolvedValue(data());
  const Page = (await import("./Home.vue")).default;
  router = createRouter({
    history: createMemoryHistory(),
    routes: [
      { path: "/home", component: Page },
      { path: "/:any(.*)*", component: { template: "<div />" } },
    ],
  });
  await router.push("/home");
  view = mountView(Page, { router });
  await vi.waitFor(() => expect(q("hm-chip-backup")).toBeTruthy());
}

const q = (id: string) => document.querySelector<HTMLElement>(`[data-testid="${id}"]`);

beforeEach(() => {
  setActivePinia(createPinia());
  resetRatioGuardForTest();
});

afterEach(() => {
  view?.unmount();
  view = null;
  vi.clearAllMocks();
});

describe("首页待处理：分享率保护", () => {
  it("一个站点触发：最前面一个 chip，计数与页头加上，点了去全局设置的分享率保护", async () => {
    await mount([tripped()]);
    const chips = [...document.querySelectorAll<HTMLElement>(".hm-chip")].map((c) =>
      (c.textContent ?? "").trim(),
    );
    expect(chips).toEqual(["HDSky 分享率保护已触发", "备份 3 天没成功"]);
    expect(q("hm-chip-ratio_guard")!.classList.contains("is-dang")).toBe(true);
    expect(q("hm-todo-count")?.textContent).toBe("2");
    expect(document.querySelector("#pt-head-sub")?.textContent).toContain("2 件事要处理");
    q("hm-chip-ratio_guard")!.click();
    await vi.waitFor(() =>
      expect(router.currentRoute.value.fullPath).toBe("/global?section=ratio-guard"),
    );
  });

  it("多个站点：chip 写个数；抽屉里每个站点一行，写原因，带「去处理」", async () => {
    await mount([
      tripped(),
      tripped({ site: "ssd", name: "SSD", signal_label: "分享率异常下降", reason: "降 20%" }),
    ]);
    expect(q("hm-chip-ratio_guard")?.textContent?.trim()).toBe("2 个站点分享率保护已触发");
    q("hm-todo-all")!.click();
    await vi.waitFor(() => expect(q("hm-row-ratio_guard-1")).toBeTruthy());
    expect(q("hm-row-ratio_guard-0")!.textContent).toContain("HDSky 分享率保护已触发");
    expect(q("hm-row-ratio_guard-1")!.textContent).toContain("分享率异常下降：降 20%");
    expect(q("hm-row-go-0")).toBeTruthy();
  });

  it("没有站点触发：待处理不变", async () => {
    await mount([]);
    expect(q("hm-chip-ratio_guard")).toBeNull();
    expect(q("hm-todo-count")?.textContent).toBe("1");
  });
});
