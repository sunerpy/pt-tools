// @vitest-environment happy-dom
/*
 * 钉子：任务列表「优惠」一栏认库里存过的几代拼法（与后端 models.FreeLevelAliases 一致）。
 * 建表默认值 normal 是「没有优惠」：显示「普通」（记录标着免费时仍显示 Free），不再原样印成橙色的「NORMAL」；
 * 旧拼法 2X FREE / 2X / 2X50% 显示成规范的名字；认不出来的仍原样显示。
 */
import { afterEach, describe, expect, it, vi } from "vitest";

import type { TaskItem } from "@/api";
import { type MountedView, mountView } from "@/test-mount";

import TaskList from "./TaskList.vue";

const api = vi.hoisted(() => ({ list: vi.fn(), stats: vi.fn() }));
vi.mock("@/api", async (orig) => {
  const real = await orig<typeof import("@/api")>();
  return { ...real, tasksApi: { ...real.tasksApi, ...api } };
});

let view: MountedView | null = null;
afterEach(() => {
  view?.unmount();
  view = null;
  vi.restoreAllMocks();
  vi.resetAllMocks();
});

const flush = async () => {
  for (let i = 0; i < 6; i++) await new Promise((r) => setTimeout(r, 0));
};

/** 手机视口：行卡里的优惠是一枚胶囊，比桌面表格好取 */
function mobileViewport() {
  vi.spyOn(window, "matchMedia").mockImplementation(
    (query: string) =>
      ({
        matches: query.includes("max-width: 768px"),
        media: query,
        onchange: null,
        addEventListener: () => {},
        removeEventListener: () => {},
        addListener: () => {},
        removeListener: () => {},
        dispatchEvent: () => false,
      }) as MediaQueryList,
  );
}

const task = (id: number, freeLevel: string, isFree = false): TaskItem => ({
  id,
  siteName: "hdsky",
  torrentHash: "",
  isFree,
  isDownloaded: true,
  isPushed: true,
  isExpired: false,
  freeLevel,
  freeEndTime: "",
  title: `T${id}`,
  category: "",
  tag: "",
  createdAt: "2026-12-01T10:00:00+08:00",
  lastCheckTime: "",
  pushTime: "",
  retryCount: 0,
  lastError: "",
  progress: 0,
  torrentSize: 0,
});

describe("任务列表的优惠一栏", () => {
  it("任务卡沿用当时的 H&R 判定，单种来源未知或待核实不显示成无 H&R", async () => {
    mobileViewport();
    const items = [
      { ...task(1, "FREE"), hasHR: true, hr_site: true, hr_marked: false },
      { ...task(2, "FREE"), hasHR: true, hr_site: false, hr_marked: null },
      { ...task(3, "FREE"), hasHR: false, hr_unverified: true },
    ];
    api.list.mockResolvedValue({ items, total: items.length, page: 1, page_size: 20 });
    api.stats.mockResolvedValue({
      total: items.length,
      active: 0,
      pushedToday: 0,
      free: 0,
      daily: [],
    });
    view = mountView(TaskList);
    await flush();
    const text = document.querySelector(".cards")?.textContent;
    expect(text).toContain("整站 H&R · 单种未标");
    expect(text).toContain("H&R · 单种未知");
    expect(text).toContain("H&R 待核实");
    expect(text).not.toContain("无 H&R");
  });

  it("建表默认值 normal 显示普通，旧拼法显示规范名", async () => {
    mobileViewport();
    const items = [
      task(1, "normal"),
      task(2, "normal", true),
      task(3, "2X FREE"),
      task(4, "2X"),
      task(5, "2X50%"),
      task(6, "weird"),
      task(7, "FREE"),
    ];
    api.list.mockResolvedValue({ items, total: items.length, page: 1, page_size: 20 });
    api.stats.mockResolvedValue({
      total: items.length,
      active: 0,
      pushedToday: 0,
      free: 0,
      daily: [],
    });
    view = mountView(TaskList);
    await flush();

    const discountOf = (title: string) => {
      const card = [...document.querySelectorAll(".cards > *")].find((c) =>
        (c.textContent ?? "").includes(title),
      );
      if (!card) throw new Error(`没找到 ${title} 的行卡`);
      // 行卡里 meta 在状态之前：第一枚胶囊是优惠，后面那枚是状态（已推送）
      return card.querySelectorAll(".pt-pill")[0]?.textContent?.trim();
    };
    expect(discountOf("T1")).toBe("普通");
    expect(discountOf("T2")).toBe("Free");
    expect(discountOf("T3")).toBe("2xFree");
    expect(discountOf("T4")).toBe("2xUp");
    expect(discountOf("T5")).toBe("2x50%");
    expect(discountOf("T6")).toBe("WEIRD");
    expect(discountOf("T7")).toBe("Free");
  });
});
