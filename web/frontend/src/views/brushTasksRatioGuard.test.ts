// @vitest-environment happy-dom
/*
 * 钉子：刷流任务列表写明分享率保护停了加种。任务的站点处于触发状态（GET /api/ratio-guard 的一份）时，
 * 任务那一格多一行「分享率保护已停止加种」（危险色），别的站点的任务不变；任务开关不动。
 */
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import type { BrushTask, RatioGuardSiteStatus } from "@/api";
import { refreshRatioGuard, resetRatioGuardForTest } from "@/composables/useRatioGuard";
import { type MountedView, mountView } from "@/test-mount";
import { defaultBrushConfig } from "@/utils/brush";

const api = vi.hoisted(() => ({
  list: vi.fn(),
  get: vi.fn(),
  calendar: vi.fn(),
  stats: vi.fn(),
  guardStatus: vi.fn(),
}));

vi.mock("@/api", async (orig) => {
  const real = await orig<typeof import("@/api")>();
  return {
    ...real,
    brushApi: {
      ...real.brushApi,
      list: api.list,
      get: api.get,
      calendar: api.calendar,
      stats: api.stats,
    },
    sitesApi: {
      ...real.sitesApi,
      list: vi.fn(() =>
        Promise.resolve({
          hdsky: { enabled: true, is_builtin: true },
          mteam: { enabled: true, is_builtin: true },
        }),
      ),
    },
    downloaderDirectoriesApi: {
      ...real.downloaderDirectoriesApi,
      listAll: vi.fn(() => Promise.resolve({})),
    },
    downloadersApi: { ...real.downloadersApi, list: vi.fn(() => Promise.resolve([])) },
    ratioGuardApi: { ...real.ratioGuardApi, status: api.guardStatus },
  };
});

function task(over: Partial<BrushTask> = {}): BrushTask {
  return {
    ...defaultBrushConfig(),
    id: 1,
    name: "HDSky 刷流",
    site_name: "hdsky",
    downloader_id: 2,
    enabled: true,
    last_error: "",
    last_result: "分享率保护已停止加种，这一轮没读列表",
    last_run_at: "2026-12-18T10:00:00Z",
    created_at: "2026-12-01T09:00:00Z",
    updated_at: "2026-12-01T09:00:00Z",
    downloader_name: "qb-main",
    site_enabled: true,
    active_count: 3,
    downloading_count: 0,
    active_size_bytes: 0,
    today: { uploaded: 0, downloaded: 0, added: 0, removed: 0 },
    total: { uploaded: 0, downloaded: 0, added: 0, removed: 0 },
    ...over,
  };
}

const TRIPPED: RatioGuardSiteStatus = {
  site: "hdsky",
  name: "HDSky",
  state: "tripped",
  signal: "billable",
  signal_label: "计费下载异常",
  reason: "多出 1.4 TB",
  disabled: false,
  active: true,
  entrances: { brush: 1, rss: 0, free_watch: 0, subscriptions: 0 },
  paused: 0,
  pause_pending: 0,
  resume_pending: 0,
  samples: [],
};

let view: MountedView | null = null;

beforeEach(() => {
  resetRatioGuardForTest();
});

afterEach(() => {
  view?.unmount();
  view = null;
  vi.clearAllMocks();
  localStorage.clear();
});

describe("刷流任务列表：分享率保护", () => {
  it("站点已触发的任务写「分享率保护已停止加种」，别的站点的任务不写", async () => {
    api.guardStatus.mockResolvedValue({ settings: {}, tripped: 1, sites: [TRIPPED] });
    await refreshRatioGuard();
    const tasks = [
      task(),
      task({ id: 2, name: "馒头刷流", site_name: "mteam", last_result: "加入 1 个" }),
    ];
    api.list.mockResolvedValue(tasks);
    api.get.mockImplementation((id: number) => Promise.resolve(tasks.find((t) => t.id === id)));
    api.calendar.mockResolvedValue({ years: [2026], notices: [] });
    api.stats.mockResolvedValue({
      granularity: "day",
      periods: 30,
      days: 30,
      from: "",
      to: "",
      dates: [],
      tasks: [],
      totals: [],
    });
    view = mountView((await import("./BrushTasks.vue")).default);
    await vi.waitFor(() =>
      expect(document.querySelectorAll("[data-testid=brush-guard]").length).toBeGreaterThan(0),
    );
    const hits = [...document.querySelectorAll<HTMLElement>("[data-testid=brush-guard]")];
    // el-table 可能把固定列再画一份：只数不同的行
    const rows = new Set(
      hits.map((h) => h.closest("tr")?.querySelector(".brush-name")?.textContent),
    );
    expect([...rows]).toEqual(["HDSky 刷流"]);
    expect(hits[0]!.textContent?.trim()).toBe("分享率保护已停止加种");
    expect(hits[0]!.classList.contains("brush-guard")).toBe(true);
  });
});
