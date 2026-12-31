// @vitest-environment happy-dom
/*
 * 钉子：全局设置里的「分享率保护」。设置走自己的接口（GET / PUT /api/ratio-guard/settings），和别的设置一起保存，
 * 保存时只发改了的字段；没改不写；两种信号都关时先拦住、什么都不保存；后端拒绝时一条提示写明原因、改动留着；
 * 读不回来时整段禁用、不参与保存。下面的「分享率保护 · 各站点」面板列出各站点状态与走势，已触发的带「恢复」。
 */
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { ApiError, type RatioGuardSettings, type RatioGuardSiteStatus } from "@/api";
import { resetRatioGuardForTest } from "@/composables/useRatioGuard";
import { type MountedView, mountView } from "@/test-mount";

const api = vi.hoisted(() => ({
  saveGlobal: vi.fn(),
  guardSettings: vi.fn(),
  guardSave: vi.fn(),
  guardStatus: vi.fn(),
  guardResume: vi.fn(),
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
    globalApi: {
      get: vi.fn(() =>
        Promise.resolve({
          default_interval_minutes: 10,
          download_dir: "/downloads",
          download_limit_enabled: false,
          download_speed_limit: 20,
          torrent_size_gb: 200,
          torrent_min_size_gb: 0,
          min_free_minutes: 30,
          auto_start: false,
          retain_hours: 24,
          max_retry: 3,
          default_concurrency: 3,
          default_enabled: false,
          free_end_advance_minutes: 5,
          default_filter_mode: "auto_free",
        }),
      ),
      save: api.saveGlobal,
    },
    chatopsApi: {
      notifications: {
        list: vi.fn(() =>
          Promise.resolve([
            { id: 7, name: "TG", channel_type: "telegram", enabled: true },
            { id: 9, name: "旧企业微信", channel_type: "wecom", enabled: false },
          ]),
        ),
      },
    },
    userInfoApi: {
      ...real.userInfoApi,
      getDailyReport: vi.fn(() =>
        Promise.resolve({ enabled: false, time: "22:00", channel_ids: [], scope: "previous_day" }),
      ),
      saveDailyReport: vi.fn(),
    },
    backupApi: {
      ...real.backupApi,
      get: vi.fn(() => Promise.reject(new Error("not in this test"))),
      saveSettings: vi.fn(),
    },
    siteProxyApi: {
      get: vi.fn(() =>
        Promise.resolve({
          enabled: false,
          proxy_url: "",
          mode: "all",
          sites: [],
          updated_at: null,
          site_options: [],
        }),
      ),
      save: vi.fn(),
    },
    ratioGuardApi: {
      ...real.ratioGuardApi,
      settings: api.guardSettings,
      saveSettings: api.guardSave,
      status: api.guardStatus,
      resume: api.guardResume,
    },
  };
});

vi.mock("element-plus", async (orig) => {
  const real = await orig<typeof import("element-plus")>();
  return {
    ...real,
    ElMessage: Object.assign(vi.fn(), ui),
  };
});

const GiB = 1024 ** 3;

function settings(over: Partial<RatioGuardSettings> = {}): RatioGuardSettings {
  return {
    enabled: true,
    billable_enabled: true,
    billable_gib: 50,
    ratio_drop_enabled: true,
    ratio_drop_pct: 15,
    window_hours: 24,
    interval_min: 60,
    channel_ids: [],
    ...over,
  };
}

function site(over: Partial<RatioGuardSiteStatus> = {}): RatioGuardSiteStatus {
  return {
    site: "hdsky",
    name: "HDSky",
    state: "ok",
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

const TRIPPED = site({
  state: "tripped",
  signal: "billable",
  signal_label: "计费下载异常",
  reason: "24 小时内站点计费下载增加 1.4 TB，pt-tools 预计 0 B，多出 1.4 TB（阈值 50 GB）",
  tripped_at: "2026-12-18T02:00:00Z",
  paused: 2,
  samples: [
    {
      at: new Date(Date.now() - 6 * 3_600_000).toISOString(),
      site_uploaded: 900 * GiB,
      site_downloaded: 300 * GiB,
      pt_billable: 0,
      pt_free: 0,
    },
    {
      at: new Date(Date.now() - 3_600_000).toISOString(),
      site_uploaded: 900 * GiB,
      site_downloaded: 1724 * GiB,
      pt_billable: 0,
      pt_free: 0,
    },
  ],
});

let view: MountedView | null = null;

beforeEach(() => {
  resetRatioGuardForTest();
  api.saveGlobal.mockResolvedValue(undefined);
  api.guardSettings.mockResolvedValue(settings());
  api.guardSave.mockImplementation((patch: Partial<RatioGuardSettings>) =>
    Promise.resolve(settings(patch)),
  );
  api.guardStatus.mockResolvedValue({
    settings: settings(),
    tripped: 1,
    sites: [TRIPPED, site({ site: "springsunday", name: "SSD", active: false })],
  });
});

afterEach(() => {
  view?.unmount();
  view = null;
  vi.clearAllMocks();
});

const q = <T extends HTMLElement = HTMLElement>(id: string) =>
  document.querySelector<T>(`[data-testid="${id}"]`);
const tick = () => new Promise((r) => setTimeout(r, 0));

function saveButton(): HTMLButtonElement {
  const btn = [...document.querySelectorAll<HTMLButtonElement>("button")].find(
    (b) => (b.textContent ?? "").trim() === "保存设置" && !b.disabled,
  );
  if (!btn) throw new Error("找不到可点的「保存设置」");
  return btn;
}

function disabled(id: string): boolean {
  const el = q(id)!;
  return (
    el.classList.contains("is-disabled") ||
    el.querySelector(".is-disabled") !== null ||
    (el as HTMLInputElement).disabled === true
  );
}

async function mountPage() {
  const Page = (await import("./GlobalSettings.vue")).default;
  view = mountView(Page);
  await vi.waitFor(() => expect(api.guardSettings).toHaveBeenCalled());
  await vi.waitFor(() => saveButton());
  await tick();
}

async function toggle(id: string) {
  q(id)!.click();
  await tick();
}

/** 改一个数字框：el-input-number 每敲一个字都更新，失焦时发 change */
async function setNumber(id: string, value: number) {
  const input = q(id)!.querySelector<HTMLInputElement>("input")!;
  input.value = String(value);
  input.dispatchEvent(new Event("input", { bubbles: true }));
  input.dispatchEvent(new Event("change", { bubbles: true }));
  await tick();
}

async function pickChannel(label: string) {
  const field = q("ratio-guard-channels")!;
  (field.querySelector<HTMLElement>(".el-select__wrapper") ?? field).click();
  await vi.waitFor(() => {
    const opt = [...document.querySelectorAll<HTMLElement>(".el-select-dropdown__item")].find(
      (o) => (o.textContent ?? "").trim() === label,
    );
    expect(opt).toBeTruthy();
    opt!.click();
  });
  await tick();
}

async function save() {
  saveButton().click();
  await vi.waitFor(() => expect(api.saveGlobal).toHaveBeenCalled());
  await tick();
  await tick();
}

describe("全局设置：分享率保护的设置", () => {
  it("读回设置；总开关关着时下面几项不可改，页头写「分享率保护已关闭」", async () => {
    api.guardSettings.mockResolvedValue(settings({ enabled: false, billable_gib: 80 }));
    await mountPage();
    expect(q("ratio-guard-enabled")!.classList.contains("is-checked")).toBe(false);
    expect(q("ratio-guard-billable-gib")!.querySelector("input")!.value).toBe("80");
    expect(disabled("ratio-guard-billable-gib")).toBe(true);
    expect(disabled("ratio-guard-window")).toBe(true);
    expect(disabled("ratio-guard-channels")).toBe(true);
    await vi.waitFor(() =>
      expect(document.querySelector("#pt-head-sub")?.textContent).toContain("分享率保护已关闭"),
    );
    expect(q("ratio-guard-load-failed")).toBeNull();
  });

  it("只发改了的字段：改了阈值、间隔和通知通道，PUT 里只有这三项", async () => {
    await mountPage();
    await setNumber("ratio-guard-billable-gib", 20);
    await setNumber("ratio-guard-interval", 120);
    await pickChannel("TG");
    await save();
    await vi.waitFor(() => expect(api.guardSave).toHaveBeenCalledTimes(1));
    expect(api.guardSave).toHaveBeenCalledWith({
      billable_gib: 20,
      interval_min: 120,
      channel_ids: [7],
    });
    expect(ui.success).toHaveBeenCalledWith("保存成功");
  });

  it("关掉一种信号：只发这一个开关", async () => {
    await mountPage();
    await toggle("ratio-guard-drop-enabled");
    await save();
    await vi.waitFor(() =>
      expect(api.guardSave).toHaveBeenCalledWith({ ratio_drop_enabled: false }),
    );
  });

  it("没改分享率保护：只存全局配置，不发 PUT", async () => {
    await mountPage();
    await save();
    expect(api.guardSave).not.toHaveBeenCalled();
    expect(ui.success).toHaveBeenCalledWith("保存成功");
  });

  it("总开关开着、两种信号都关：先拦住，什么都不保存", async () => {
    await mountPage();
    await toggle("ratio-guard-billable-enabled");
    await toggle("ratio-guard-drop-enabled");
    saveButton().click();
    await vi.waitFor(() =>
      expect(ui.error).toHaveBeenCalledWith("开启分享率保护时至少要看一种信号"),
    );
    expect(api.saveGlobal).not.toHaveBeenCalled();
    expect(api.guardSave).not.toHaveBeenCalled();
  });

  it("后端拒绝：一条提示写明原因（取出 error 那句），改动留着，下次保存再发", async () => {
    api.guardSave.mockRejectedValueOnce(
      new ApiError(400, '{"success":false,"error":"分享率保护设置有误：窗口应为 6–72 小时"}'),
    );
    await mountPage();
    await setNumber("ratio-guard-window", 48);
    await save();
    await vi.waitFor(() =>
      expect(ui.warning).toHaveBeenCalledWith(
        "全局配置已保存，分享率保护设置没有保存：分享率保护设置有误：窗口应为 6–72 小时",
      ),
    );
    expect(q("ratio-guard-window")!.querySelector("input")!.value).toBe("48");

    api.saveGlobal.mockClear();
    await save();
    await vi.waitFor(() => expect(api.guardSave).toHaveBeenLastCalledWith({ window_hours: 48 }));
  });

  it("读不回来：整段禁用，写明原因，不参与保存", async () => {
    api.guardSettings.mockRejectedValue(new Error("boom"));
    await mountPage();
    expect(q("ratio-guard-load-failed")?.textContent).toContain("分享率保护设置读取失败");
    expect(disabled("ratio-guard-enabled")).toBe(true);
    await save();
    expect(api.guardSave).not.toHaveBeenCalled();
  });

  it("已经选了、后来停用的通道也列出来，标「未启用」", async () => {
    api.guardSettings.mockResolvedValue(settings({ channel_ids: [9] }));
    await mountPage();
    expect(q("ratio-guard-channels")!.textContent).toContain("旧企业微信（未启用）");
  });
});

describe("全局设置：分享率保护 · 各站点", () => {
  it("已触发的在前：写原因、暂停了几个种子与走势的合计，带「恢复」；其余写检测方式", async () => {
    await mountPage();
    await vi.waitFor(() => expect(q("rg-table")).toBeTruthy());
    const table = q("rg-table")!;
    expect(table.textContent).toContain("HDSky");
    expect(table.textContent).toContain("已触发");
    expect(table.textContent).toContain("计费下载异常：24 小时内站点计费下载增加 1.4 TB");
    expect(table.textContent).toContain("暂停了 2 个在下载的种子");
    expect(table.textContent).toContain("+1.39 TB");
    expect(table.textContent).toContain("SSD");
    expect(table.textContent).toContain("检测中");
    expect(table.textContent).toContain("没有下载入口：站点数据同步时检测");
    expect(q("rg-resume-hdsky")).toBeTruthy();
    expect(q("rg-resume-springsunday")).toBeNull();
  });

  it("读不到状态：写明原因、给重试，不当成「没有启用的站点」", async () => {
    api.guardStatus.mockRejectedValue(
      new ApiError(503, '{"success":false,"error":"分享率保护未初始化"}'),
    );
    await mountPage();
    await vi.waitFor(() => expect(q("rg-state")?.textContent).toContain("分享率保护未初始化"));
    expect(q("rg-empty")).toBeNull();
  });
});
