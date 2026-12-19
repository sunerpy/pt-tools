// @vitest-environment happy-dom
/*
 * 钉子：顶部的「分享率保护已触发」提示条与恢复弹窗。
 * 有站点触发时出现，写明站点、信号与原因、暂停了几个种子；没有时不出现。「恢复」打开弹窗，默认同时开始保护暂停的种子，
 * 取消勾选就只恢复拦截（resume_torrents=false）；恢复后马上重读状态，提示条消失。别处刚恢复过（409）时说明已经恢复。
 * 关掉只对这几次触发有效：又有站点触发会再出现。
 */
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { nextTick } from "vue";
import { createMemoryHistory, createRouter } from "vue-router";

import { ApiError, type RatioGuardSiteStatus, type RatioGuardStatus } from "@/api";
import { refreshRatioGuard, resetRatioGuardForTest } from "@/composables/useRatioGuard";
import { buttonByText, type MountedView, mountView } from "@/test-mount";

const api = vi.hoisted(() => ({ status: vi.fn(), resume: vi.fn() }));
const ui = vi.hoisted(() => ({
  success: vi.fn(),
  error: vi.fn(),
  info: vi.fn(),
  warning: vi.fn(),
}));

vi.mock("@/api", async (orig) => {
  const real = await orig<typeof import("@/api")>();
  return { ...real, ratioGuardApi: { ...real.ratioGuardApi, ...api } };
});

vi.mock("element-plus", async (orig) => {
  const real = await orig<typeof import("element-plus")>();
  return { ...real, ElMessage: Object.assign(vi.fn(), ui) };
});

const SETTINGS = {
  enabled: true,
  billable_enabled: true,
  billable_gib: 50,
  ratio_drop_enabled: true,
  ratio_drop_pct: 15,
  window_hours: 24,
  interval_min: 60,
  channel_ids: [],
};

function site(over: Partial<RatioGuardSiteStatus> = {}): RatioGuardSiteStatus {
  return {
    site: "hdsky",
    name: "HDSky",
    state: "tripped",
    signal: "billable",
    signal_label: "计费下载异常",
    reason: "24 小时内站点计费下载增加 1.4 TB，pt-tools 预计 0 B，多出 1.4 TB（阈值 50 GB）",
    tripped_at: "2026-12-18T02:00:00Z",
    disabled: false,
    active: true,
    entrances: { brush: 1, rss: 2, free_watch: 0, subscriptions: 0 },
    paused: 3,
    pause_pending: 0,
    resume_pending: 0,
    samples: [],
    ...over,
  };
}

function status(sites: RatioGuardSiteStatus[]): RatioGuardStatus {
  return {
    settings: SETTINGS,
    tripped: sites.filter((s) => s.state === "tripped").length,
    sites,
  };
}

const OK = site({ state: "ok", signal: undefined, signal_label: undefined, reason: undefined });

let view: MountedView | undefined;

async function mount(st: RatioGuardStatus) {
  api.status.mockResolvedValue(st);
  await refreshRatioGuard();
  const Banner = (await import("./RatioGuardBanner.vue")).default;
  const router = createRouter({
    history: createMemoryHistory(),
    routes: [{ path: "/:p(.*)*", component: { template: "<div />" } }],
  });
  await router.push("/");
  view = mountView(Banner, { router });
  await nextTick();
  return router;
}

const banner = () => document.querySelector<HTMLElement>('[data-testid="ratio-guard-banner"]');
const q = (id: string) => document.querySelector<HTMLElement>(`[data-testid="${id}"]`);

beforeEach(() => {
  resetRatioGuardForTest();
  window.sessionStorage.clear();
});

afterEach(() => {
  view?.unmount();
  view = undefined;
  vi.clearAllMocks();
});

describe("提示条", () => {
  it("一个站点触发：写明站点、信号、原因与暂停了几个种子", async () => {
    await mount(status([site()]));
    const text = banner()?.textContent ?? "";
    expect(text).toContain("HDSky 的分享率保护已触发");
    expect(text).toContain("已停止新增下载");
    expect(text).toContain("计费下载异常：24 小时内站点计费下载增加 1.4 TB");
    expect(text).toContain("暂停了 3 个在下载的种子");
  });

  it("没有站点触发：不出现", async () => {
    await mount(status([OK]));
    expect(banner()).toBeNull();
  });

  it("两个站点：标题写个数，每个站点一行、各自一个「恢复」", async () => {
    await mount(
      status([
        site(),
        site({
          site: "springsunday",
          name: "SSD",
          signal: "ratio_drop",
          signal_label: "分享率异常下降",
        }),
      ]),
    );
    expect(banner()?.textContent).toContain("2 个站点的分享率保护已触发");
    expect(q("ratio-guard-banner-springsunday")?.textContent).toContain("SSD");
    expect(q("ratio-guard-banner-springsunday")?.textContent).toContain("分享率异常下降");
    expect(q("ratio-guard-resume-hdsky")).toBeTruthy();
    expect(q("ratio-guard-resume-springsunday")).toBeTruthy();
  });

  it("「查看各站点状态」去全局设置的分享率保护", async () => {
    const router = await mount(status([site()]));
    buttonByText("查看各站点状态").click();
    await vi.waitFor(() =>
      expect(router.currentRoute.value.fullPath).toBe("/global?section=ratio-guard"),
    );
  });

  it("关掉以后这几次触发不再提示；又有站点触发时再出现", async () => {
    await mount(status([site()]));
    q("ratio-guard-banner-dismiss")!.click();
    await nextTick();
    expect(banner()).toBeNull();

    api.status.mockResolvedValue(status([site(), site({ site: "ssd", name: "SSD" })]));
    await refreshRatioGuard();
    await nextTick();
    expect(banner()?.textContent).toContain("2 个站点的分享率保护已触发");
  });
});

describe("恢复", () => {
  async function openResume() {
    q("ratio-guard-resume-hdsky")!.click();
    await vi.waitFor(() => expect(q("rg-resume-dialog")).toBeTruthy());
    await nextTick();
  }

  it("默认同时开始保护暂停的种子；恢复后重读状态，提示条消失", async () => {
    await mount(status([site()]));
    await openResume();
    const dialog = q("rg-resume-dialog")!;
    expect(dialog.textContent).toContain("计费下载异常：24 小时内站点计费下载增加 1.4 TB");
    expect(dialog.textContent).toContain("刷流（1 个任务）、RSS（2 条）");
    const box = q("rg-resume-torrents")!;
    expect(box.textContent).toContain("同时开始保护暂停的 3 个种子");
    expect(box.classList.contains("is-checked")).toBe(true);

    api.resume.mockResolvedValue({
      site: "hdsky",
      resume_torrents: true,
      resumed: 3,
      pending: 0,
      gone: 0,
      kept: 0,
      message: "HDSky 的分享率保护已恢复，可以新增下载了；已开始保护暂停的 3 个种子",
    });
    api.status.mockResolvedValue(status([OK]));
    q("rg-resume-confirm")!.click();
    await vi.waitFor(() => expect(api.resume).toHaveBeenCalledWith("hdsky", true));
    await vi.waitFor(() =>
      expect(ui.success).toHaveBeenCalledWith(
        "HDSky 的分享率保护已恢复，可以新增下载了；已开始保护暂停的 3 个种子",
      ),
    );
    await vi.waitFor(() => expect(banner()).toBeNull());
  });

  it("取消勾选：只恢复拦截，种子保持暂停（resume_torrents=false），写明保持暂停", async () => {
    await mount(status([site()]));
    await openResume();
    q("rg-resume-torrents")!.querySelector<HTMLInputElement>("input")!.click();
    await nextTick();
    expect(q("rg-resume-keep-tip")?.textContent).toContain("这些种子保持暂停");
    api.resume.mockResolvedValue({
      site: "hdsky",
      resume_torrents: false,
      resumed: 0,
      pending: 0,
      gone: 0,
      kept: 3,
      message: "HDSky 的分享率保护已恢复，可以新增下载了；保护暂停的 3 个种子保持暂停",
    });
    api.status.mockResolvedValue(status([OK]));
    q("rg-resume-confirm")!.click();
    await vi.waitFor(() => expect(api.resume).toHaveBeenCalledWith("hdsky", false));
  });

  it("保护没有暂停种子：不给勾选", async () => {
    await mount(status([site({ paused: 0 })]));
    await openResume();
    expect(q("rg-resume-torrents")).toBeNull();
    expect(q("rg-resume-dialog")!.textContent).toContain("保护没有暂停这个站点的种子");
  });

  it("别处刚恢复过（409）：说明已经恢复，重读状态，不报错", async () => {
    await mount(status([site()]));
    await openResume();
    api.resume.mockRejectedValue(
      new ApiError(409, '{"success":false,"error":"这个站点的分享率保护没有触发"}'),
    );
    api.status.mockResolvedValue(status([OK]));
    q("rg-resume-confirm")!.click();
    await vi.waitFor(() => expect(ui.info).toHaveBeenCalledWith("HDSky 的分享率保护已经恢复了"));
    expect(ui.error).not.toHaveBeenCalled();
    await vi.waitFor(() => expect(banner()).toBeNull());
  });

  it("恢复失败：写明原因，提示条还在", async () => {
    await mount(status([site()]));
    await openResume();
    api.resume.mockRejectedValue(
      new ApiError(500, '{"success":false,"error":"写入恢复状态失败: database is locked"}'),
    );
    q("rg-resume-confirm")!.click();
    await vi.waitFor(() =>
      expect(ui.error).toHaveBeenCalledWith("没有恢复：写入恢复状态失败: database is locked"),
    );
    expect(banner()).toBeTruthy();
  });
});
