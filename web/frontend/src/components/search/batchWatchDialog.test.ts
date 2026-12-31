// @vitest-environment happy-dom
import { afterEach, describe, expect, it, vi } from "vitest";
import { defineComponent, h, ref } from "vue";

import type { DownloaderSetting, FreeWatchBatchInput, SearchTorrentItem } from "@/api";
import { mountView, type MountedView } from "@/test-mount";

const api = vi.hoisted(() => ({ batch: vi.fn() }));
const ui = vi.hoisted(() => ({ success: vi.fn(), error: vi.fn() }));

vi.mock("@/api", async (orig) => {
  const real = await orig<typeof import("@/api")>();
  return { ...real, freeWatchApi: { ...real.freeWatchApi, batch: api.batch } };
});
vi.mock("element-plus", async (orig) => {
  const real = await orig<typeof import("element-plus")>();
  return { ...real, ElMessage: { ...real.ElMessage, success: ui.success, error: ui.error } };
});

const flush = () => new Promise((r) => setTimeout(r, 0));

function torrent(id: string, site: string, size = 1024 ** 3): SearchTorrentItem {
  return {
    id,
    title: `T-${id}`,
    sourceSite: site,
    sizeBytes: size,
    seeders: 1,
    leechers: 1,
    snatched: 0,
    isFree: false,
  };
}

const downloaders = [
  { id: 1, name: "备用", type: "qbittorrent", enabled: true, is_default: false },
  { id: 2, name: "家里的 qB", type: "qbittorrent", enabled: true, is_default: true },
  { id: 3, name: "关着的", type: "qbittorrent", enabled: false, is_default: false },
] as DownloaderSetting[];

let view: MountedView | null = null;
afterEach(() => {
  view?.unmount();
  view = null;
  vi.clearAllMocks();
});

async function mountDialog(
  torrents: SearchTorrentItem[],
  days: { maxDays?: number; defaultDays?: number } = {},
) {
  const done = vi.fn();
  const open = ref(false);
  const Dialog = (await import("./BatchWatchDialog.vue")).default;
  const Host = defineComponent({
    setup() {
      return () =>
        h(Dialog, {
          modelValue: open.value,
          "onUpdate:modelValue": (v: boolean) => (open.value = v),
          torrents,
          downloaders,
          watchSites: new Set(["hdtime"]),
          ...days,
          onDone: done,
        });
    },
  });
  view = mountView(Host);
  open.value = true;
  return { done, open };
}

describe("批量等免费的弹窗（#935）", () => {
  it("打开时只带能等免费的站点、用默认下载器试算；确认后正式登记、清空选择", async () => {
    api.batch.mockImplementation((body: FreeWatchBatchInput) =>
      Promise.resolve({
        dry_run: body.dry_run,
        total: body.items.length,
        created: 1,
        skipped: { exists: 1 },
        total_size_bytes: 1024 ** 3,
        unknown_size: 0,
        watching: 5,
        limit: 200,
        items: [
          {
            site: "hdtime",
            torrent_id: "1",
            title: "T-1",
            size_bytes: 1024 ** 3,
            result: body.dry_run ? "would_create" : "created",
          },
          {
            site: "hdtime",
            torrent_id: "2",
            title: "T-2",
            size_bytes: 0,
            result: "skipped",
            reason: "exists",
            message: "已经有一条（#8，到期了）",
          },
        ],
      }),
    );
    const { done, open } = await mountDialog([
      { ...torrent("1", "hdtime"), infoHash: "AB".repeat(20), isFree: true },
      torrent("2", "HDTime"),
      torrent("3", "unit3d"),
    ]);
    await vi.waitFor(() => expect(api.batch).toHaveBeenCalledTimes(1));
    const first = api.batch.mock.calls[0][0] as FreeWatchBatchInput;
    expect(first.dry_run).toBe(true);
    expect(first.downloader_id).toBe(2);
    expect(first.items.map((i) => i.torrent_id)).toEqual(["1", "2"]);
    expect(first.items.map((i) => i.info_hash)).toEqual(["AB".repeat(20), undefined]);
    expect(
      first.items.map((i) => i.free),
      "列表里看到免费的带上，先查",
    ).toEqual([true, undefined]);
    expect(first.days).toBe(7);
    expect(document.querySelector("[data-testid=batch-watch-unusable]")?.textContent).toContain(
      "1 个种子",
    );
    await vi.waitFor(() =>
      expect(document.querySelector("[data-testid=batch-watch-summary]")?.textContent).toContain(
        "会登记 1 条（合计 1.0 GiB），跳过 1 条：已经有记录 1",
      ),
    );
    const submit = document.querySelector<HTMLButtonElement>("[data-testid=batch-watch-submit]")!;
    expect(submit.textContent).toContain("登记 1 条");
    submit.click();
    await vi.waitFor(() => expect(api.batch).toHaveBeenCalledTimes(2));
    expect((api.batch.mock.calls[1][0] as FreeWatchBatchInput).dry_run).toBe(false);
    await vi.waitFor(() => expect(done).toHaveBeenCalledTimes(1));
    expect(ui.success.mock.calls[0][0]).toContain("已登记 1 条等免费");
    expect(open.value).toBe(false);
  });

  it("一条都登记不了时登记按钮不可点", async () => {
    api.batch.mockResolvedValue({
      dry_run: true,
      total: 1,
      created: 0,
      skipped: { pushed: 1 },
      total_size_bytes: 0,
      unknown_size: 0,
      watching: 0,
      limit: 200,
      items: [
        {
          site: "hdtime",
          torrent_id: "1",
          title: "T-1",
          size_bytes: 0,
          result: "skipped",
          reason: "pushed",
        },
      ],
    });
    await mountDialog([torrent("1", "hdtime")]);
    await vi.waitFor(() => expect(api.batch).toHaveBeenCalledTimes(1));
    await flush();
    const submit = document.querySelector<HTMLButtonElement>("[data-testid=batch-watch-submit]")!;
    await vi.waitFor(() => expect(submit.disabled).toBe(true));
  });

  it("天数按设置（#935 P2）：默认天数与上限来自 /sites", async () => {
    api.batch.mockResolvedValue({
      dry_run: true,
      total: 1,
      created: 1,
      skipped: {},
      total_size_bytes: 0,
      unknown_size: 1,
      watching: 0,
      limit: 200,
      items: [
        { site: "hdtime", torrent_id: "1", title: "T-1", size_bytes: 0, result: "would_create" },
      ],
    });
    await mountDialog([torrent("1", "hdtime")], { maxDays: 5, defaultDays: 5 });
    await vi.waitFor(() => expect(api.batch).toHaveBeenCalledTimes(1));
    expect((api.batch.mock.calls[0][0] as FreeWatchBatchInput).days).toBe(5);
    const days = document.querySelector<HTMLInputElement>("input[aria-label='最多等几天']")!;
    expect(days.getAttribute("aria-valuemax") ?? days.getAttribute("max")).toBe("5");
  });
});
