// @vitest-environment happy-dom
/*
 * 钉子：站点详情里的分享率保护。已触发时左栏顶上一条横条（原因、暂停了几个种子、停了哪些入口，带「恢复」）；
 * 站点配置里的「关闭分享率保护」开关显示读到的值，改了马上调 PUT /api/ratio-guard/{site}/disabled（用站点设置里的名字），
 * 不跟「保存配置」走；状态里没有这个站点（没启用）或读不到状态时开关灰着、写明原因。
 */
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { createMemoryHistory, createRouter, RouterView } from "vue-router";
import { defineComponent, h } from "vue";

import { ApiError, type RatioGuardSiteStatus, type RatioGuardStatus } from "@/api";
import { refreshRatioGuard, resetRatioGuardForTest } from "@/composables/useRatioGuard";
import { buttonByText, type MountedView, mountView } from "@/test-mount";

const api = vi.hoisted(() => ({
  getSite: vi.fn(),
  saveSite: vi.fn(),
  guardStatus: vi.fn(),
  guardDisabled: vi.fn(),
}));
const ui = vi.hoisted(() => ({
  success: vi.fn(),
  error: vi.fn(),
  warning: vi.fn(),
  info: vi.fn(),
}));

vi.mock("@/api", async (orig) => {
  const real = await orig<typeof import("@/api")>();
  return {
    ...real,
    sitesApi: {
      get: api.getSite,
      save: api.saveSite,
      listLoginStates: vi.fn(() => Promise.resolve([])),
      deleteRss: vi.fn(),
      delete: vi.fn(),
    },
    attendanceApi: { list: vi.fn(() => Promise.resolve([])), signNow: vi.fn() },
    downloadersApi: { list: vi.fn(() => Promise.resolve([])) },
    filterRulesApi: { list: vi.fn(() => Promise.resolve([])) },
    downloaderDirectoriesApi: { listAll: vi.fn(() => Promise.resolve({})) },
    chatopsApi: { notifications: { list: vi.fn(() => Promise.resolve([])) } },
    userInfoApi: {
      getSite: vi.fn(() => Promise.reject(new Error("no stats"))),
      getHistory: vi.fn(() => Promise.resolve({ points: [] })),
    },
    tasksApi: { list: vi.fn(() => Promise.resolve({ items: [], total: 0 })) },
    ratioGuardApi: {
      ...real.ratioGuardApi,
      status: api.guardStatus,
      setSiteDisabled: api.guardDisabled,
    },
  };
});

vi.mock("element-plus", async (orig) => {
  const real = await orig<typeof import("element-plus")>();
  return { ...real, ElMessage: Object.assign(vi.fn(), ui) };
});

function guardSite(over: Partial<RatioGuardSiteStatus> = {}): RatioGuardSiteStatus {
  return {
    site: "hdsky",
    name: "HDSky",
    state: "ok",
    disabled: false,
    active: true,
    entrances: { brush: 1, rss: 2, free_watch: 0, subscriptions: 0 },
    paused: 0,
    pause_pending: 0,
    resume_pending: 0,
    samples: [],
    ...over,
  };
}

function status(sites: RatioGuardSiteStatus[], enabled = true): RatioGuardStatus {
  return {
    settings: {
      enabled,
      billable_enabled: true,
      billable_gib: 50,
      ratio_drop_enabled: true,
      ratio_drop_pct: 15,
      window_hours: 24,
      interval_min: 60,
      channel_ids: [],
    },
    tripped: sites.filter((s) => s.state === "tripped").length,
    sites,
  };
}

let view: MountedView | null = null;

/** 站点设置里的名字是 HDSky（状态里的 ID 是小写的 hdsky） */
async function mountDetail(st: RatioGuardStatus | Error | null) {
  if (st instanceof Error) api.guardStatus.mockRejectedValue(st);
  else if (st) api.guardStatus.mockResolvedValue(st);
  if (st) await refreshRatioGuard();
  api.getSite.mockResolvedValue({
    enabled: true,
    auth_method: "cookie",
    cookie: "",
    has_cookie: true,
    api_key: "",
    api_url: "https://hdsky.example",
    passkey: "",
    upload_limit_kbs: 0,
    download_limit_kbs: 0,
    seeding_capacity_gb: 0,
    hr_seed_time_h: 0,
    hr_upload_ratio: 0,
    rss: [],
  });
  api.saveSite.mockResolvedValue(undefined);
  const SiteDetail = (await import("./SiteDetail.vue")).default;
  const router = createRouter({
    history: createMemoryHistory(),
    routes: [
      { path: "/sites/:name", name: "site-detail", component: SiteDetail },
      { path: "/:any(.*)*", component: { render: () => null } },
    ],
  });
  await router.push("/sites/HDSky");
  await router.isReady();
  view = mountView(defineComponent({ render: () => h(RouterView) }), { router });
  await vi.waitFor(() => expect(buttonByText("保存配置").disabled).toBe(false));
  return router;
}

const q = (id: string) => document.querySelector<HTMLElement>(`[data-testid="${id}"]`);
const sw = () => q("site-guard-disabled")!;

beforeEach(() => {
  resetRatioGuardForTest();
});

afterEach(() => {
  view?.unmount();
  view = null;
  document.body.innerHTML = "";
  vi.clearAllMocks();
});

describe("站点详情：分享率保护横条", () => {
  it("已触发：写原因、暂停了几个种子、停了哪些入口，「恢复」打开恢复弹窗", async () => {
    await mountDetail(
      status([
        guardSite({
          state: "tripped",
          signal: "billable",
          signal_label: "计费下载异常",
          reason: "24 小时内多出 1.4 TB",
          tripped_at: "2026-12-18T02:00:00Z",
          paused: 2,
        }),
      ]),
    );
    const bn = q("site-guard-bn")!;
    expect(bn.textContent).toContain("分享率保护已停止新增下载");
    expect(bn.textContent).toContain("计费下载异常：24 小时内多出 1.4 TB");
    expect(bn.textContent).toContain("暂停了 2 个在下载的种子");
    expect(bn.textContent).toContain("刷流（1 个任务）、RSS（2 条）");
    q("site-guard-resume")!.click();
    await vi.waitFor(() => expect(q("rg-resume-dialog")?.textContent).toContain("HDSky"));
  });

  it("没触发：没有横条", async () => {
    await mountDetail(status([guardSite()]));
    expect(q("site-guard-bn")).toBeNull();
  });
});

describe("站点详情：关闭分享率保护", () => {
  it("显示读到的值；打开开关马上用站点设置里的名字保存，不跟「保存配置」走", async () => {
    await mountDetail(status([guardSite()]));
    expect(sw().classList.contains("is-checked")).toBe(false);
    expect(sw().classList.contains("is-disabled")).toBe(false);
    api.guardDisabled.mockResolvedValue({ site: "HDSky", disabled: true });
    api.guardStatus.mockResolvedValue(status([guardSite({ disabled: true })]));
    sw().click();
    await vi.waitFor(() => expect(api.guardDisabled).toHaveBeenCalledWith("HDSky", true));
    await vi.waitFor(() => expect(sw().classList.contains("is-checked")).toBe(true));
    expect(ui.success).toHaveBeenCalledWith("已关闭这个站点的分享率保护：不再检测，也不会触发");
    expect(api.saveSite).not.toHaveBeenCalled();
  });

  it("已经关着的：再点一下重新打开", async () => {
    await mountDetail(status([guardSite({ disabled: true })]));
    expect(sw().classList.contains("is-checked")).toBe(true);
    api.guardDisabled.mockResolvedValue({ site: "HDSky", disabled: false });
    sw().click();
    await vi.waitFor(() => expect(api.guardDisabled).toHaveBeenCalledWith("HDSky", false));
    await vi.waitFor(() => expect(ui.success).toHaveBeenCalledWith("已打开这个站点的分享率保护"));
  });

  it("保存失败：写明原因，开关回到原来的值", async () => {
    await mountDetail(status([guardSite()]));
    api.guardDisabled.mockRejectedValue(
      new ApiError(404, '{"success":false,"error":"分享率保护设置有误：站点不存在: HDSky"}'),
    );
    sw().click();
    await vi.waitFor(() =>
      expect(ui.error).toHaveBeenCalledWith("没有保存：分享率保护设置有误：站点不存在: HDSky"),
    );
    expect(sw().classList.contains("is-checked")).toBe(false);
  });

  it("状态里没有这个站点（没启用）：开关灰着，写明原因", async () => {
    await mountDetail(status([guardSite({ site: "springsunday", name: "SSD" })]));
    expect(sw().classList.contains("is-disabled")).toBe(true);
    expect(q("site-guard-note")?.textContent).toContain("站点没有启用");
  });

  it("读不到状态：开关灰着，写明读不到；全局关着时另写一句", async () => {
    await mountDetail(new ApiError(503, '{"success":false,"error":"分享率保护未初始化"}'));
    expect(sw().classList.contains("is-disabled")).toBe(true);
    expect(q("site-guard-note")?.textContent).toContain(
      "读不到分享率保护的状态（分享率保护未初始化）",
    );

    view?.unmount();
    resetRatioGuardForTest();
    await mountDetail(status([guardSite()], false));
    expect(q("site-guard-global-off")?.textContent).toContain("全局设置里的分享率保护现在是关着的");
  });
});
