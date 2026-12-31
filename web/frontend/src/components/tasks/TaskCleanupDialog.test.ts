// @vitest-environment happy-dom
/*
 * 钉子：任务列表的「清理任务记录」弹窗。
 * 打开时读自动清理的保留天数；改了才能保存，关掉存 0；立即清理先预览（不删），预览以后才能清理，
 * 清理前要确认，清理完通知任务列表重新加载；换了天数，旧的预览作废；读不出种子列表的下载器写明；
 * 预览写明最近有变动、不在这次范围里的条数；自动清理下面写上次自动清理的结果。
 */
import { afterEach, describe, expect, it, vi } from "vitest";
import { defineComponent, h, ref } from "vue";

import type { TaskCleanupResult } from "@/api";
import { buttonByText, type MountedView, mountView } from "@/test-mount";

import TaskCleanupDialog from "./TaskCleanupDialog.vue";

const api = vi.hoisted(() => ({
  cleanupSettings: vi.fn(),
  saveCleanupSettings: vi.fn(),
  cleanup: vi.fn(),
}));
const ui = vi.hoisted(() => ({ success: vi.fn(), error: vi.fn(), confirm: vi.fn() }));

vi.mock("@/api", async (orig) => {
  const real = await orig<typeof import("@/api")>();
  return { ...real, tasksApi: { ...real.tasksApi, ...api } };
});

vi.mock("element-plus", async (orig) => {
  const real = await orig<typeof import("element-plus")>();
  return {
    ...real,
    ElMessage: Object.assign(vi.fn(), { success: ui.success, error: ui.error }),
    ElMessageBox: { ...real.ElMessageBox, confirm: ui.confirm },
  };
});

let view: MountedView | null = null;
afterEach(() => {
  view?.unmount();
  view = null;
  vi.resetAllMocks();
});

const flush = async () => {
  for (let i = 0; i < 5; i++) await new Promise((r) => setTimeout(r, 0));
};
const q = (id: string) => document.querySelector<HTMLElement>(`[data-testid=${id}]`);

const result = (over: Partial<TaskCleanupResult> = {}): TaskCleanupResult => ({
  dry_run: true,
  older_than_days: 30,
  include_archive: true,
  active: { unpushed: 12, gone: 3 },
  archive: { unpushed: 40, gone: 5 },
  deleted: 60,
  kept_total: 2,
  kept: [{ reason: "in_downloader", text: "种子还在下载器里，免费结束暂停……", count: 2 }],
  downloader_errors: [],
  active_recent: 0,
  archive_recent: 0,
  ...over,
});

function mountDialog() {
  const cleaned = vi.fn();
  const Host = defineComponent({
    setup() {
      const open = ref(true);
      return () =>
        h(TaskCleanupDialog, {
          modelValue: open.value,
          "onUpdate:modelValue": (v: boolean) => (open.value = v),
          onCleaned: cleaned,
        });
    },
  });
  view = mountView(Host);
  return { cleaned };
}

function setNumber(testid: string, value: number) {
  const input = q(testid)!.querySelector("input")!;
  input.value = String(value);
  input.dispatchEvent(new Event("input"));
  input.dispatchEvent(new Event("change"));
}

describe("TaskCleanupDialog", () => {
  it("读出自动清理的天数；改了才能保存，关掉存 0", async () => {
    api.cleanupSettings.mockResolvedValue({ retention_days: 30 });
    api.saveCleanupSettings.mockResolvedValue({ retention_days: 0 });
    mountDialog();
    await flush();

    expect(api.cleanupSettings).toHaveBeenCalledTimes(1);
    expect(q("tc-last-auto")!.textContent).toContain("这次启动以来还没自动清理过");
    const save = q("tc-save") as HTMLButtonElement;
    expect(save.disabled).toBe(true);
    expect((q("tc-days")!.querySelector("input") as HTMLInputElement).value).toBe("30");

    (q("tc-auto") as HTMLElement).click();
    await flush();
    expect(q("tc-auto-days")).toBeNull();
    expect(save.disabled).toBe(false);
    save.click();
    await flush();
    expect(api.saveCleanupSettings).toHaveBeenCalledWith({ retention_days: 0 });
    expect(ui.success).toHaveBeenCalledWith("已关闭自动清理");
    expect(save.disabled).toBe(true);
    expect(q("tc-last-auto"), "关着、也没跑过：不写").toBeNull();
  });

  it("预览写明不在范围里的；上次自动清理写在自动清理下面", async () => {
    api.cleanupSettings.mockResolvedValue({
      retention_days: 30,
      last_auto_run: {
        at: new Date().toISOString(),
        older_than_days: 30,
        active: { unpushed: 452, gone: 0 },
        archive: { unpushed: 584, gone: 724 },
        deleted: 1760,
        kept_total: 159,
        kept: [{ reason: "in_downloader", text: "…", count: 159 }],
        downloader_errors: 0,
      },
    });
    api.cleanup.mockResolvedValue(
      result({
        active: { unpushed: 0, gone: 0 },
        archive: { unpushed: 0, gone: 1 },
        deleted: 1,
        kept_total: 159,
        kept: [{ reason: "in_downloader", text: "…", count: 159 }],
        active_recent: 1076,
        archive_recent: 778,
      }),
    );
    mountDialog();
    await flush();
    expect(q("tc-last-auto")!.textContent).toContain(
      "删掉 1760 条（任务列表 452 条、归档 1308 条），留着 159 条（种子还在下载器里 159 条）",
    );

    (q("tc-preview") as HTMLElement).click();
    await flush();
    expect(q("tc-recent")!.textContent).toContain(
      "另有 1854 条最近 30 天内有变动，不在这次范围内（任务列表 1076 条、归档 778 条）。把天数调小再预览",
    );
  });

  it("上次自动清理没跑完时写明原因", async () => {
    api.cleanupSettings.mockResolvedValue({
      retention_days: 30,
      last_auto_run: {
        at: new Date().toISOString(),
        older_than_days: 30,
        active: { unpushed: 0, gone: 0 },
        archive: { unpushed: 0, gone: 0 },
        deleted: 0,
        kept_total: 0,
        kept: [],
        downloader_errors: 0,
        error: "读取任务记录失败: database is locked",
      },
    });
    api.cleanup.mockResolvedValue(result({ older_than_days: 1, active_recent: 3 }));
    mountDialog();
    await flush();
    const last = q("tc-last-auto")!;
    expect(last.className).toContain("is-error");
    expect(last.textContent).toContain("没跑完：读取任务记录失败: database is locked");

    setNumber("tc-days", 1);
    await flush();
    (q("tc-preview") as HTMLElement).click();
    await flush();
    const recent = q("tc-recent")!.textContent ?? "";
    expect(recent).toContain("任务列表里另有 3 条最近 1 天内有变动");
    expect(recent, "已经是 1 天了，不再叫人调小").not.toContain("调小");
  });

  it("先预览再清理：预览不删，清理前确认，清理完通知列表", async () => {
    api.cleanupSettings.mockResolvedValue({ retention_days: 30 });
    api.cleanup
      .mockResolvedValueOnce(result())
      .mockResolvedValueOnce(result({ dry_run: false, deleted: 59 }));
    ui.confirm.mockResolvedValue("confirm");
    const { cleaned } = mountDialog();
    await flush();

    expect((q("tc-run") as HTMLButtonElement).disabled).toBe(true);
    (q("tc-preview") as HTMLElement).click();
    await flush();
    expect(api.cleanup).toHaveBeenLastCalledWith({
      older_than_days: 30,
      include_archive: true,
      dry_run: true,
    });
    const report = q("tc-report")!.textContent ?? "";
    expect(report).toContain("能删 60 条");
    expect(report).toContain("没推送过的 12 条、种子已删的 3 条");
    expect(report).toContain("归档 没推送过的 40 条、种子已删的 5 条");
    expect(q("tc-kept")!.textContent).toContain("种子还在下载器里 2 条");

    const run = buttonByText("清理 60 条");
    expect(run.disabled).toBe(false);
    run.click();
    await flush();
    expect(ui.confirm).toHaveBeenCalledTimes(1);
    expect(String(ui.confirm.mock.calls[0]?.[0])).toContain("不动下载器里的种子和文件");
    expect(api.cleanup).toHaveBeenLastCalledWith({
      older_than_days: 30,
      include_archive: true,
      dry_run: false,
    });
    expect(cleaned).toHaveBeenCalledTimes(1);
    expect(q("tc-report")!.textContent).toContain("删掉了 59 条");
    expect((q("tc-run") as HTMLButtonElement).disabled, "清理完要重新预览才能再清").toBe(true);
  });

  it("取消确认不清理；换了天数，旧的预览作废", async () => {
    api.cleanupSettings.mockResolvedValue({ retention_days: 30 });
    api.cleanup.mockResolvedValue(result());
    ui.confirm.mockRejectedValue("cancel");
    const { cleaned } = mountDialog();
    await flush();

    (q("tc-preview") as HTMLElement).click();
    await flush();
    buttonByText("清理 60 条").click();
    await flush();
    expect(api.cleanup).toHaveBeenCalledTimes(1);
    expect(cleaned).not.toHaveBeenCalled();

    setNumber("tc-days", 90);
    await flush();
    expect(q("tc-report")).toBeNull();
    expect((q("tc-run") as HTMLButtonElement).disabled).toBe(true);
    (q("tc-preview") as HTMLElement).click();
    await flush();
    expect(api.cleanup).toHaveBeenLastCalledWith({
      older_than_days: 90,
      include_archive: true,
      dry_run: true,
    });
  });

  it("读不出种子列表的下载器写明；预览失败留在弹窗里", async () => {
    api.cleanupSettings.mockResolvedValue({ retention_days: 7 });
    api.cleanup
      .mockResolvedValueOnce(
        result({
          older_than_days: 7,
          kept: [{ reason: "unverified", text: "…", count: 4 }],
          kept_total: 4,
          downloader_errors: [{ id: 1, name: "qb1", error: "connection refused" }],
        }),
      )
      .mockRejectedValueOnce(new Error("清理任务记录失败: database is locked"));
    mountDialog();
    await flush();

    (q("tc-preview") as HTMLElement).click();
    await flush();
    expect(q("tc-dl-error")!.textContent).toContain(
      "下载器 qb1 读不出种子列表：connection refused",
    );
    expect(q("tc-kept")!.textContent).toContain("下载器读不出种子列表 4 条");

    (q("tc-preview") as HTMLElement).click();
    await flush();
    expect(q("tc-error")!.textContent).toContain("database is locked");
    expect(q("tc-report")).toBeNull();
  });

  it("读不出设置时写明原因，开关与保存都不能用", async () => {
    api.cleanupSettings.mockRejectedValue(new Error("读取任务记录清理设置失败"));
    mountDialog();
    await flush();
    expect(q("tc-settings-error")!.textContent).toContain("读取任务记录清理设置失败");
    expect((q("tc-save") as HTMLButtonElement).disabled).toBe(true);
  });
});
