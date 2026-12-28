// @vitest-environment happy-dom
/*
 * 钉子（issue #1079）：恢复免费结束暂停的种子以后，免费结束的处理不再暂停它，之后下载的部分要计入下载量。
 * 恢复前的确认要写明这一点；竞争度这类别的原因暂停的照旧只问「确定恢复下载」。
 */
import { afterEach, describe, expect, it, vi } from "vitest";

import { type MountedView, mountView } from "@/test-mount";

const ui = vi.hoisted(() => ({ confirm: vi.fn(), success: vi.fn() }));

vi.mock("element-plus", async (orig) => {
  const real = await orig<typeof import("element-plus")>();
  return {
    ...real,
    ElMessageBox: { ...real.ElMessageBox, confirm: ui.confirm },
    ElMessage: Object.assign(vi.fn(), { ...real.ElMessage, success: ui.success, error: vi.fn() }),
  };
});

vi.mock("@/api", async (orig) => {
  const real = await orig<typeof import("@/api")>();
  const at = new Date(2026, 11, 28, 14, 14).toISOString();
  const paused = (id: number, title: string, reason: string) => ({
    id,
    site_name: "ttg",
    title,
    progress: 68.4,
    torrent_size: 1024 ** 3,
    downloader_name: "tr",
    downloader_task_id: `h${id}`,
    paused_at: at,
    pause_reason: reason,
    created_at: at,
  });
  return {
    ...real,
    pausedTorrentsApi: {
      list: vi.fn(() =>
        Promise.resolve({
          items: [
            paused(1, "免费结束的种子", "免费期结束，下载未完成"),
            paused(2, "提前暂停的种子", "免费期临近结束，已暂停（未完成）"),
            paused(3, "竞争度暂停的种子", "做种竞争度过高"),
          ],
          total: 3,
          page: 1,
          page_size: 20,
        }),
      ),
      listArchive: vi.fn(() => Promise.resolve({ items: [], total: 0, page: 1, page_size: 20 })),
      delete: vi.fn(),
      resume: vi.fn(() => Promise.resolve({ success: true })),
    },
  };
});

let view: MountedView | null = null;

afterEach(() => {
  view?.unmount();
  view = null;
  ui.confirm.mockReset();
  ui.success.mockReset();
});

async function resume(title: string): Promise<[string, Record<string, unknown>]> {
  const PausedTorrents = (await import("./PausedTorrents.vue")).default;
  view = mountView(PausedTorrents);
  const button = await vi.waitFor(() => {
    const b = document.querySelector<HTMLButtonElement>(`button[aria-label="恢复 ${title}"]`);
    expect(b).not.toBeNull();
    return b as HTMLButtonElement;
  });
  ui.confirm.mockResolvedValue("confirm");
  button.click();
  await vi.waitFor(() => expect(ui.success).toHaveBeenCalledTimes(1));
  const [msg, , opts] = ui.confirm.mock.calls[0] as [string, string, Record<string, unknown>];
  return [msg, opts];
}

describe("暂停任务：恢复免费结束暂停的种子", () => {
  it("免费期结束暂停的：写明之后计入下载量、免费结束的处理不再暂停它", async () => {
    const [msg, opts] = await resume("免费结束的种子");
    expect(msg).toContain("计入下载量");
    expect(msg).toContain("免费结束的处理不再暂停它");
    expect(opts.type).toBe("warning");
    expect(ui.success).toHaveBeenCalledWith("已恢复下载，免费结束的处理不再暂停它");
  });

  it("免费期临近结束提前暂停的：同样写明", async () => {
    const [msg] = await resume("提前暂停的种子");
    expect(msg).toContain("免费结束的处理不再暂停它");
  });

  it("别的原因暂停的：照旧只问确定恢复", async () => {
    const [msg, opts] = await resume("竞争度暂停的种子");
    expect(msg).toBe('确定恢复下载 "竞争度暂停的种子"？');
    expect(opts.type).toBe("info");
    expect(ui.success).toHaveBeenCalledWith("已恢复下载");
  });
});
