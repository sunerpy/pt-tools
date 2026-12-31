// @vitest-environment happy-dom
/*
 * 钉子：关键字搜索的「定时登记等免费…」（#935 P3）。只选了一个能等免费的站点时能点；打开搜索订阅的编辑弹窗，
 * 带上关键词、站点、M-Team 分区与这个站点当前分区还生效的分类筛选；保存发的就是这些。
 */
import { afterEach, describe, expect, it, vi } from "vitest";

import type { FreeWatchSearchInput, SiteCategoriesConfig } from "@/api";
import { type MountedView, mountView } from "@/test-mount";

const api = vi.hoisted(() => ({ create: vi.fn(), sites: vi.fn() }));

const CONFIG: Record<string, SiteCategoriesConfig> = {
  mteam: {
    site_id: "mteam",
    site_name: "M-Team",
    categories: [
      {
        key: "categories",
        name: "类别（综合区）",
        cross: true,
        section: "normal",
        options: [{ value: "401", name: "电影/SD" }],
      },
      {
        key: "categories_adult",
        name: "类别（成人区）",
        cross: true,
        section: "adult",
        options: [{ value: "410", name: "AV(有码)/HD Censored" }],
      },
    ],
  },
};

vi.mock("@/api", async (orig) => {
  const real = await orig<typeof import("@/api")>();
  return {
    ...real,
    freeWatchApi: { ...real.freeWatchApi, sites: api.sites },
    freeWatchSearchApi: { ...real.freeWatchSearchApi, create: api.create },
    searchApi: {
      getSites: vi.fn(() => Promise.resolve(["mteam", "hdsky"])),
      multiSite: vi.fn(),
      clearCache: vi.fn(),
    },
    downloadersApi: {
      list: vi.fn(() =>
        Promise.resolve([
          { id: 3, name: "qb", type: "qbittorrent", is_default: true, enabled: true },
        ]),
      ),
    },
    downloaderDirectoriesApi: { listAll: vi.fn(() => Promise.resolve({})) },
    siteCategoriesApi: { getAll: vi.fn(() => Promise.resolve(CONFIG)) },
    torrentPushApi: { push: vi.fn(), batchPush: vi.fn() },
    mediaApi: { ...real.mediaApi, settings: vi.fn(() => Promise.resolve({ image_base_url: "" })) },
    subscribeApi: {
      ...real.subscribeApi,
      explore: vi.fn(() => Promise.resolve({ items: [], page: 1, total_pages: 1 })),
      profiles: vi.fn(() =>
        Promise.resolve({ items: [], resolutions: [], sources: [], codecs: [] }),
      ),
    },
  };
});

let view: MountedView | null = null;
afterEach(() => {
  view?.unmount();
  view = null;
  sessionStorage.clear();
  vi.clearAllMocks();
});

const q = (id: string) => document.querySelector<HTMLElement>(`[data-testid=${id}]`);

/** 上一次搜索存在 sessionStorage 里的条件：页面打开时恢复选中的站点、分区与分类筛选 */
function remember(selectedSites: string[]) {
  sessionStorage.setItem(
    "pt-tools-search-cache",
    JSON.stringify({
      keyword: "FAKE",
      results: [],
      selectedSites,
      categoryFilters: { mteam: { categories_adult: "410", categories: "401" } },
      mteamSection: "adult",
      timestamp: Date.now(),
    }),
  );
}

async function mount() {
  api.sites.mockResolvedValue({ sites: ["mteam", "hdsky"], max_days: 30, default_days: 7 });
  const TorrentSearch = (await import("./TorrentSearch.vue")).default;
  view = mountView(TorrentSearch);
  const sel = "input[placeholder='输入关键词，回车即搜']";
  await vi.waitFor(() => expect(document.querySelector<HTMLInputElement>(sel)?.value).toBe("FAKE"));
  await vi.waitFor(() => expect(api.sites).toHaveBeenCalled());
}

describe("定时登记等免费（#935 P3）", () => {
  it("选了两个站点时点不了", async () => {
    remember(["mteam", "hdsky"]);
    await mount();
    await vi.waitFor(() => expect(q("search-sub-btn")).not.toBeNull());
    expect(q("search-sub-btn")!.hasAttribute("disabled")).toBe(true);
  });

  it("只选一个能等免费的站点：带上关键词、站点、分区与当前分区生效的分类筛选", async () => {
    remember(["mteam"]);
    await mount();
    await vi.waitFor(() => expect(q("search-sub-btn")!.hasAttribute("disabled")).toBe(false));
    q("search-sub-btn")!.click();
    await vi.waitFor(() => expect(q("fws-save")).not.toBeNull());
    await vi.waitFor(() =>
      expect(q("fws-cat-categories_adult")?.textContent).toContain("AV(有码)/HD Censored"),
    );
    const name = q("fws-name")!;
    expect(
      ((name.tagName === "INPUT" ? name : name.querySelector("input")) as HTMLInputElement).value,
    ).toBe("mteam FAKE");
    api.create.mockResolvedValue({ id: 1, enabled: true });
    q("fws-save")!.click();
    await vi.waitFor(() => expect(api.create).toHaveBeenCalled());
    expect(api.create.mock.calls[0]![0] as FreeWatchSearchInput).toMatchObject({
      site_name: "mteam",
      keyword: "FAKE",
      section: "adult",
      site_filters: { categories_adult: ["410"] },
      downloader_id: 3,
    });
  });
});
