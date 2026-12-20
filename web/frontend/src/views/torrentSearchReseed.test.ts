// @vitest-environment happy-dom
/*
 * 钉子：关键字搜索推送一个种子时的推送前辅种（#933 P2）。推送先带 reseed=ask；服务端找到了（下载器里有文件完全相同的种子、
 * 同一个种子、已在辅种）时不推，弹窗问改为辅种（只在那个种子下完了时能点）、照常下载还是取消，选了以后带上选择再推一次。
 */
import { afterEach, describe, expect, it, vi } from "vitest";

import type { TorrentPushReseed } from "@/api";
import { buttonByText, type MountedView, mountView } from "@/test-mount";

const api = vi.hoisted(() => ({ multiSite: vi.fn(), getSites: vi.fn(), push: vi.fn() }));

vi.mock("@/api", async (orig) => {
  const real = await orig<typeof import("@/api")>();
  return {
    ...real,
    freeWatchApi: { ...real.freeWatchApi, sites: vi.fn(() => Promise.resolve({ sites: [] })) },
    searchApi: { getSites: api.getSites, multiSite: api.multiSite, clearCache: vi.fn() },
    downloadersApi: {
      list: vi.fn(() =>
        Promise.resolve([
          {
            id: 1,
            name: "qb",
            type: "qbittorrent",
            url: "",
            username: "",
            is_default: true,
            enabled: true,
          },
        ]),
      ),
    },
    downloaderDirectoriesApi: { listAll: vi.fn(() => Promise.resolve({})) },
    siteCategoriesApi: { getAll: vi.fn(() => Promise.resolve({})) },
    torrentPushApi: { push: api.push, batchPush: vi.fn() },
  };
});

let view: MountedView | null = null;

const result = {
  items: [
    {
      id: "98525",
      title: "Weathering.With.You.2019.2160p",
      sizeBytes: 20 * 1024 ** 3,
      seeders: 10,
      leechers: 0,
      sourceSite: "xingyunge",
      discountLevel: "FREE",
      downloadUrl: "/api/site/xingyunge/torrent/98525/download",
    },
  ],
  totalResults: 1,
  siteResults: { xingyunge: 1 },
  errors: [],
  durationMs: 5,
};

afterEach(() => {
  view?.unmount();
  view = null;
  sessionStorage.clear();
  vi.clearAllMocks();
});

const q = (id: string) => document.querySelector<HTMLElement>(`[data-testid=${id}]`);

function found(over: Partial<TorrentPushReseed>): TorrentPushReseed {
  return {
    kind: "same_files",
    downloaderId: 2,
    downloaderName: "保种",
    sourceName: "Weathering.With.You.2019.2160p.Other",
    sourceHash: "aaaa",
    sourceComplete: true,
    sourceProgress: 1,
    message: "下载器 保种 里已有文件完全相同的种子「Weathering.With.You.2019.2160p.Other」",
    ...over,
  };
}

/** 搜索、打开推送弹窗、点推送：第一次推送回 first；item 改搜索结果里的这个种子 */
async function pushOnce(first: object, item: object = {}) {
  api.getSites.mockResolvedValue(["xingyunge"]);
  api.multiSite.mockResolvedValue({ ...result, items: [{ ...result.items[0], ...item }] });
  api.push.mockResolvedValueOnce(first);
  const TorrentSearch = (await import("./TorrentSearch.vue")).default;
  view = mountView(TorrentSearch);
  const sel = "input[placeholder='输入关键词，回车即搜']";
  await vi.waitFor(() => expect(document.querySelector(sel)).not.toBeNull());
  const input = document.querySelector<HTMLInputElement>(sel)!;
  input.value = "天气之子";
  input.dispatchEvent(new Event("input", { bubbles: true }));
  await Promise.resolve();
  input.dispatchEvent(new KeyboardEvent("keyup", { key: "Enter", bubbles: true }));
  const btn = "button[aria-label='推送到下载器']:not([disabled])";
  await vi.waitFor(() => expect(document.querySelector(btn)).not.toBeNull());
  document.querySelector<HTMLButtonElement>(btn)!.click();
  await vi.waitFor(() => expect(q("push-save-path")).not.toBeNull());
  buttonByText("推送").click();
  await vi.waitFor(() => expect(api.push).toHaveBeenCalledTimes(1));
  expect(api.push.mock.calls[0]![0].reseed).toBe("ask");
}

describe("种子搜索：推送前辅种", () => {
  it("文件完全相同、已经下完：问一下，选改为辅种再推一次", async () => {
    await pushOnce({ success: false, results: [], message: "x", reseed: found({}) });
    await vi.waitFor(() => expect(q("push-reseed-dialog")).not.toBeNull());
    expect(q("push-reseed-message")!.textContent).toContain("下载器 保种 里已有文件完全相同的种子");
    expect(q("push-reseed-hint")!.textContent).toContain("改为辅种：新种子加进 保种");
    api.push.mockResolvedValueOnce({
      success: true,
      results: [
        { downloaderId: 2, downloaderName: "保种", success: true, message: "已改为辅种：……" },
      ],
    });
    const reseed = q("push-reseed-as-reseed")!;
    expect(reseed.hasAttribute("disabled")).toBe(false);
    reseed.click();
    await vi.waitFor(() => expect(api.push).toHaveBeenCalledTimes(2));
    const second = api.push.mock.calls[1]![0];
    expect(second.reseed).toBe("reseed");
    expect(second.downloaderIds).toEqual([1]);
    expect(second.downloadUrl).toBe("/api/site/xingyunge/torrent/98525/download");
    // 带回弹窗里的原种子：服务端只核对它
    expect(second.reseedDownloaderId).toBe(2);
    expect(second.reseedSourceHash).toBe("aaaa");
  });

  it("搜索结果标了 H&R 的种子：改为辅种再推一次时也带 hasHR，后端给辅种的记录记上 H&R", async () => {
    await pushOnce(
      { success: false, results: [], message: "x", reseed: found({}) },
      { hasHR: true },
    );
    expect(api.push.mock.calls[0]![0].hasHR).toBe(true);
    await vi.waitFor(() => expect(q("push-reseed-dialog")).not.toBeNull());
    api.push.mockResolvedValueOnce({ success: true, results: [] });
    q("push-reseed-as-reseed")!.click();
    await vi.waitFor(() => expect(api.push).toHaveBeenCalledTimes(2));
    const second = api.push.mock.calls[1]![0];
    expect(second.reseed).toBe("reseed");
    expect(second.hasHR).toBe(true);
  });

  it("那个种子还没下完：改为辅种点不了，照常下载带 download 再推一次", async () => {
    await pushOnce({
      success: false,
      results: [],
      reseed: found({ sourceComplete: false, sourceProgress: 0.4, message: "还没下完（40%）" }),
    });
    await vi.waitFor(() => expect(q("push-reseed-dialog")).not.toBeNull());
    expect(q("push-reseed-as-reseed")!.hasAttribute("disabled")).toBe(true);
    expect(q("push-reseed-hint")!.textContent).toContain("那个种子下完以后再推一次就能改为辅种");
    api.push.mockResolvedValueOnce({
      success: true,
      results: [{ downloaderId: 1, downloaderName: "qb", success: true, message: "推送成功" }],
    });
    expect(q("push-reseed-download")!.textContent).toContain("照常下载");
    q("push-reseed-download")!.click();
    await vi.waitFor(() => expect(api.push).toHaveBeenCalledTimes(2));
    expect(api.push.mock.calls[1]![0].reseed).toBe("download");
    expect(api.push.mock.calls[1]![0].reseedSourceHash).toBeUndefined();
  });

  it("同一个种子在别的下载器里：只有照常推送与取消", async () => {
    await pushOnce({
      success: false,
      results: [],
      reseed: found({ kind: "same_hash", message: "同一个种子已经在下载器 保种 里，没有再推" }),
    });
    await vi.waitFor(() => expect(q("push-reseed-dialog")).not.toBeNull());
    expect(q("push-reseed-as-reseed")).toBeNull();
    expect(q("push-reseed-download")!.textContent).toContain("照常推送");
    q("push-reseed-cancel")!.click();
    await new Promise((r) => setTimeout(r, 0));
    expect(api.push).toHaveBeenCalledTimes(1);
  });

  it("没找到（或者没开）：照常推送，只推一次", async () => {
    await pushOnce({
      success: true,
      results: [{ downloaderId: 1, downloaderName: "qb", success: true, message: "推送成功" }],
    });
    await new Promise((r) => setTimeout(r, 0));
    expect(q("push-reseed-dialog")).toBeNull();
    expect(api.push).toHaveBeenCalledTimes(1);
  });
});
