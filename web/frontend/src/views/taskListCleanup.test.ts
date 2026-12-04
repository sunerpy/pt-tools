// @vitest-environment happy-dom
/*
 * 钉子：任务列表的勾选删除与「清理记录」入口。
 * 已推送的记录也能勾（删除时服务端看种子还在不在下载器里）；删除先确认，确认框写明只删记录；
 * 删完按原因汇总留着的条数（例如「种子还在下载器里」）；「清理记录」是带文字的按钮（电脑上在页头，
 * 手机上在工具栏那一行的最前面），点了打开清理弹窗。
 */
import { afterEach, describe, expect, it, vi } from "vitest";

import type { TaskItem } from "@/api";
import { type MountedView, mountView } from "@/test-mount";

import TaskList from "./TaskList.vue";

const api = vi.hoisted(() => ({
  list: vi.fn(),
  stats: vi.fn(),
  batchDelete: vi.fn(),
  cleanupSettings: vi.fn(),
  saveCleanupSettings: vi.fn(),
  cleanup: vi.fn(),
}));
const ui = vi.hoisted(() => ({
  message: vi.fn(),
  success: vi.fn(),
  error: vi.fn(),
  warning: vi.fn(),
  confirm: vi.fn(),
}));

vi.mock("@/api", async (orig) => {
  const real = await orig<typeof import("@/api")>();
  return { ...real, tasksApi: api };
});

vi.mock("element-plus", async (orig) => {
  const real = await orig<typeof import("element-plus")>();
  return {
    ...real,
    ElMessage: Object.assign(ui.message, {
      success: ui.success,
      error: ui.error,
      warning: ui.warning,
    }),
    ElMessageBox: { ...real.ElMessageBox, confirm: ui.confirm },
  };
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
const q = (id: string) => document.querySelector<HTMLElement>(`[data-testid=${id}]`);

/** 手机视口：行卡上的勾选框比 el-table 的多选好驱动；useIsMobile 读的是 matchMedia */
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

const task = (over: Partial<TaskItem>): TaskItem =>
  ({
    id: 1,
    siteName: "hdsky",
    torrentId: "1",
    torrentHash: "",
    isFree: false,
    isDownloaded: true,
    isPushed: false,
    isExpired: false,
    freeLevel: "FREE",
    title: "任务",
    category: "",
    tag: "",
    createdAt: "2026-12-01T10:00:00+08:00",
    updatedAt: "2026-12-01T10:00:00+08:00",
    retryCount: 0,
    lastError: "",
    progress: 0,
    torrentSize: 0,
    ...over,
  }) as TaskItem;

async function mountList(items: TaskItem[], { mobile = true } = {}) {
  if (mobile) mobileViewport();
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
}

function checkboxOf(title: string): HTMLInputElement {
  const box = document.querySelector<HTMLInputElement>(
    `[aria-label="选择 ${title}"] input, input[aria-label="选择 ${title}"]`,
  );
  if (!box) throw new Error(`没找到 ${title} 的勾选框`);
  return box;
}

describe("任务列表的勾选删除", () => {
  it("已推送的也能勾；删除先确认只删记录，删完按原因汇总留着的", async () => {
    await mountList([
      task({ id: 7, title: "已推送的", isPushed: true, torrentHash: "abc", downloaderId: 1 }),
      task({ id: 8, title: "没推送的" }),
    ]);
    const pushedBox = checkboxOf("已推送的");
    expect(pushedBox.disabled).toBe(false);
    pushedBox.click();
    checkboxOf("没推送的").click();
    await flush();
    expect(document.querySelector(".pt-band--sel")?.textContent).toContain("已选 2 条");

    ui.confirm.mockResolvedValue("confirm");
    api.batchDelete.mockResolvedValue({
      success: 1,
      failed: 1,
      failed_ids: [7],
      failed_errors: ["已推送的: 种子还在下载器里，……"],
      kept: [{ reason: "in_downloader", text: "种子还在下载器里，……", count: 1 }],
      downloader_errors: [],
    });
    api.list.mockResolvedValue({ items: [], total: 0, page: 1, page_size: 20 });
    q("tl-batch-delete")!.click();
    await flush();

    expect(ui.confirm).toHaveBeenCalledTimes(1);
    const [msg, title] = ui.confirm.mock.calls[0] as [string, string];
    expect(title).toBe("删除任务记录");
    expect(msg).toContain("只删 pt-tools 里的记录，不动下载器里的种子和文件");
    expect(msg).toContain("已推送的种子还在下载器里时记录会留着");
    expect(api.batchDelete).toHaveBeenCalledWith([7, 8]);
    expect(ui.message).toHaveBeenCalledWith(
      expect.objectContaining({
        type: "warning",
        message: "删掉 1 条，留着 1 条（种子还在下载器里 1 条）",
      }),
    );
    expect(api.list).toHaveBeenCalledTimes(2);
    expect(api.stats).toHaveBeenCalledTimes(2);
  });

  it("全删了只报条数；下载器读不出时把原因带上；取消确认不删", async () => {
    await mountList([task({ id: 9, title: "一条" })]);
    checkboxOf("一条").click();
    await flush();

    ui.confirm.mockRejectedValueOnce("cancel");
    q("tl-batch-delete")!.click();
    await flush();
    expect(api.batchDelete).not.toHaveBeenCalled();

    ui.confirm.mockResolvedValue("confirm");
    api.batchDelete.mockResolvedValueOnce({
      success: 1,
      failed: 0,
      failed_ids: null,
      failed_errors: null,
      kept: [],
    });
    q("tl-batch-delete")!.click();
    await flush();
    expect(ui.success).toHaveBeenCalledWith("删掉 1 条记录");

    checkboxOf("一条").click();
    await flush();
    api.batchDelete.mockResolvedValueOnce({
      success: 0,
      failed: 1,
      failed_ids: [9],
      failed_errors: ["一条: 有下载器读不出种子列表"],
      kept: [{ reason: "unverified", text: "…", count: 1 }],
      downloader_errors: [{ id: 1, name: "qb1", error: "connection refused" }],
    });
    q("tl-batch-delete")!.click();
    await flush();
    expect(ui.message).toHaveBeenLastCalledWith(
      expect.objectContaining({
        message:
          "删掉 0 条，留着 1 条（下载器读不出种子列表 1 条）。下载器 qb1 读不出种子列表：connection refused",
      }),
    );
  });

  it("手机上「清理记录」是工具栏里带文字的按钮，点了打开清理弹窗", async () => {
    api.cleanupSettings.mockResolvedValue({ retention_days: 30, last_auto_run: null });
    await mountList([task({ id: 1 })]);
    const btn = q("tasks-cleanup-btn")!;
    expect(btn.textContent?.trim()).toBe("清理记录");
    expect(btn.closest(".pt-toolbar")).not.toBeNull();
    expect(q("task-cleanup-dialog")).toBeNull();
    btn.click();
    await flush();
    expect(q("task-cleanup-dialog")).not.toBeNull();
    expect(api.cleanupSettings).toHaveBeenCalledTimes(1);
  });

  it("电脑上「清理记录」在页头，挨着刷新", async () => {
    api.cleanupSettings.mockResolvedValue({ retention_days: 30, last_auto_run: null });
    await mountList([task({ id: 1 })], { mobile: false });
    const buttons = document.querySelectorAll('[data-testid="tasks-cleanup-btn"]');
    expect(buttons).toHaveLength(1);
    const btn = buttons[0] as HTMLElement;
    expect(btn.closest("#pt-head-acts")).not.toBeNull();
    expect(btn.textContent?.trim()).toBe("清理记录");
    expect(document.querySelector('#pt-head-acts [aria-label="刷新任务列表"]')).not.toBeNull();
    btn.click();
    await flush();
    expect(q("task-cleanup-dialog")).not.toBeNull();
  });
});
