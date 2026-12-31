// @vitest-environment happy-dom
/*
 * 钉子：搜索页的「分类筛选」真的发给站点。只给明确选中的站点发、只发配置里还有的筛选项和选项，
 * M-Team 的类别跟着分区走；没有筛选时请求和以前一样不带 siteParams。保存的搜索记住筛选，点开时换成它存的。
 */
import { afterEach, describe, expect, it, vi } from "vitest";
import { createMemoryHistory, createRouter } from "vue-router";

import type { SiteCategoriesConfig } from "@/api";
import { type MountedView, mountView } from "@/test-mount";

const api = vi.hoisted(() => ({
  multiSite: vi.fn(),
  getSites: vi.fn(),
  categories: vi.fn(),
  searchMedia: vi.fn(),
}));

vi.mock("@/api", async (orig) => {
  const real = await orig<typeof import("@/api")>();
  return {
    ...real,
    freeWatchApi: { ...real.freeWatchApi, sites: vi.fn(() => Promise.resolve({ sites: [] })) },
    searchApi: { getSites: api.getSites, multiSite: api.multiSite, clearCache: vi.fn() },
    downloadersApi: { list: vi.fn(() => Promise.resolve([])) },
    downloaderDirectoriesApi: { listAll: vi.fn(() => Promise.resolve({})) },
    siteCategoriesApi: { getAll: api.categories },
    torrentPushApi: { push: vi.fn(), batchPush: vi.fn() },
    // 按条目搜索（EntrySearch）用到的：只给空的结果
    mediaApi: { ...real.mediaApi, settings: vi.fn(() => Promise.resolve({ image_base_url: "" })) },
    subscribeApi: {
      ...real.subscribeApi,
      searchMedia: api.searchMedia,
      explore: vi.fn(() => Promise.resolve({ items: [], page: 1, total_pages: 1 })),
      profiles: vi.fn(() =>
        Promise.resolve({ items: [], resolutions: [], sources: [], codecs: [] }),
      ),
      settings: vi.fn(() => Promise.resolve({ subdir_enabled: false, subdir_template: "" })),
    },
  };
});

const CONFIG: Record<string, SiteCategoriesConfig> = {
  hdsky: {
    site_id: "hdsky",
    site_name: "HDSky",
    categories: [
      {
        key: "cat",
        name: "类别",
        cross: true,
        options: [
          { value: 401, name: "Movies/电影" },
          { value: 402, name: "TV Series/剧集(分集)" },
        ],
      },
      {
        key: "incldead",
        name: "显示断种/活种",
        cross: false,
        notes: "不选时按你在站点上的设置，多数站点默认只看活种",
        placeholder: "按站点设置",
        options: [{ value: 1, name: "仅活种" }],
      },
      { key: "spstate", name: "促销种子", cross: false, options: [{ value: 2, name: "免费" }] },
    ],
  },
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
      { key: "standards", name: "分辨率", cross: true, options: [{ value: "6", name: "4K" }] },
    ],
  },
};

let view: MountedView | null = null;

const empty = { items: [], totalResults: 0, siteResults: {}, errors: [], durationMs: 5 };
const SECTION = "[data-testid=search-mteam-section]";

/** 上一次搜索存在 sessionStorage 里的条件：页面打开时恢复选中的站点与分类筛选 */
function remember(
  selectedSites: string[],
  categoryFilters?: Record<string, Record<string, string | number>>,
) {
  sessionStorage.setItem(
    "pt-tools-search-cache",
    JSON.stringify({
      keyword: "上一次",
      results: [],
      selectedSites,
      ...(categoryFilters ? { categoryFilters } : {}),
      timestamp: Date.now(),
    }),
  );
}

/** 带路由打开这一页（关键字模式），等它恢复上一次的选择；返回路由，用来切到按条目搜索 */
async function mountWithRouter() {
  const TorrentSearch = (await import("./TorrentSearch.vue")).default;
  const router = createRouter({
    history: createMemoryHistory(),
    routes: [{ path: "/:p(.*)*", component: { render: () => null } }],
  });
  await router.push("/search");
  await router.isReady();
  view = mountView(TorrentSearch, { router });
  const sel = "input[placeholder='输入关键词，回车即搜']";
  await vi.waitFor(() =>
    expect(document.querySelector<HTMLInputElement>(sel)?.value).toBe("上一次"),
  );
  return router;
}

async function mount() {
  const TorrentSearch = (await import("./TorrentSearch.vue")).default;
  view = mountView(TorrentSearch);
  const sel = "input[placeholder='输入关键词，回车即搜']";
  await vi.waitFor(() => expect(document.querySelector(sel)).not.toBeNull());
  const input = document.querySelector<HTMLInputElement>(sel)!;
  if (sessionStorage.getItem("pt-tools-search-cache")) {
    await vi.waitFor(() => expect(input.value).toBe("上一次"));
  }
  return input;
}

async function search(input: HTMLInputElement, keyword: string, nth = 1) {
  input.value = keyword;
  input.dispatchEvent(new Event("input", { bubbles: true }));
  await Promise.resolve();
  input.dispatchEvent(new KeyboardEvent("keyup", { key: "Enter", bubbles: true }));
  await vi.waitFor(() => expect(api.multiSite).toHaveBeenCalledTimes(nth));
  return api.multiSite.mock.calls[nth - 1]![0];
}

async function chooseSection(label: string) {
  const sel = document.querySelector<HTMLElement>(SECTION)!;
  (sel.querySelector<HTMLElement>(".el-select__wrapper") ?? sel).click();
  const listId = sel.querySelector("input")?.getAttribute("aria-controls");
  const options = () => [
    ...(document
      .getElementById(listId ?? "")
      ?.querySelectorAll<HTMLElement>(".el-select-dropdown__item") ?? []),
  ];
  await vi.waitFor(() => expect(options().length).toBe(2));
  options()
    .find((o) => (o.textContent ?? "").trim() === label)!
    .click();
  await vi.waitFor(() => expect(sel.textContent).toContain(label));
}

/** 站点筛选按钮上的条数（没有条数时是空串） */
function badge(siteId: string) {
  const btn = [...document.querySelectorAll<HTMLButtonElement>("button")].find((b) =>
    (b.textContent ?? "").trim().startsWith(siteId),
  );
  return btn?.querySelector(".cats__n")?.textContent?.trim() ?? "";
}

function savedRow(name: string) {
  return [...document.querySelectorAll<HTMLElement>(".hist__row")].find((r) =>
    (r.textContent ?? "").includes(name),
  );
}

afterEach(() => {
  view?.unmount();
  view = null;
  sessionStorage.clear();
  localStorage.clear();
  vi.clearAllMocks();
});

describe("种子搜索：分类筛选发给站点", () => {
  it("只发明确选中的站点；值是字符串数组", async () => {
    api.getSites.mockResolvedValue(["hdsky", "springsunday"]);
    api.categories.mockResolvedValue(CONFIG);
    api.multiSite.mockResolvedValue(empty);
    remember(["hdsky"], { hdsky: { cat: 401, spstate: 2 }, springsunday: { cat: 501 } });
    const input = await mount();
    const req = await search(input, "天气之子");
    expect(req.siteParams).toEqual({ hdsky: { cat: ["401"], spstate: ["2"] } });
    expect(badge("hdsky")).toBe("2");
  });

  it("不选站点时搜全部，不带分类筛选", async () => {
    api.getSites.mockResolvedValue(["hdsky", "mteam"]);
    api.categories.mockResolvedValue(CONFIG);
    api.multiSite.mockResolvedValue(empty);
    remember([], { hdsky: { cat: 401 } });
    const input = await mount();
    const req = await search(input, "天气之子");
    expect(req.sites).toEqual(["hdsky", "mteam"]);
    expect(req).not.toHaveProperty("siteParams");
  });

  it("没有筛选时请求不带 siteParams", async () => {
    api.getSites.mockResolvedValue(["hdsky"]);
    api.categories.mockResolvedValue(CONFIG);
    api.multiSite.mockResolvedValue(empty);
    remember(["hdsky"]);
    const input = await mount();
    expect(await search(input, "天气之子")).not.toHaveProperty("siteParams");
  });

  it("恢复的选择里配置已经没有的筛选项和选项不发", async () => {
    api.getSites.mockResolvedValue(["hdsky"]);
    api.categories.mockResolvedValue(CONFIG);
    api.multiSite.mockResolvedValue(empty);
    remember(["hdsky"], { hdsky: { cat: 999, medium: 1, spstate: 2 } });
    const input = await mount();
    expect((await search(input, "天气之子")).siteParams).toEqual({ hdsky: { spstate: ["2"] } });
    expect(badge("hdsky")).toBe("1");
  });

  it("M-Team 的类别跟着分区：综合区发综合区的，成人区发成人区的", async () => {
    api.getSites.mockResolvedValue(["mteam"]);
    api.categories.mockResolvedValue(CONFIG);
    api.multiSite.mockResolvedValue(empty);
    remember(["mteam"], { mteam: { categories: "401", standards: "6" } });
    const input = await mount();
    await vi.waitFor(() => expect(document.querySelector(SECTION)).not.toBeNull());
    expect((await search(input, "天气之子")).siteParams).toEqual({
      mteam: { categories: ["401"], standards: ["6"] },
    });
    expect(badge("mteam")).toBe("2");

    await chooseSection("M-Team 成人区");
    await vi.waitFor(() => expect(badge("mteam")).toBe("1"));
    const req = await search(input, "天气之子", 2);
    expect(req.section).toBe("adult");
    expect(req.siteParams, "综合区的类别留在页面里、不发").toEqual({ mteam: { standards: ["6"] } });
  });

  it("保存搜索记下生效的筛选", async () => {
    api.getSites.mockResolvedValue(["hdsky"]);
    api.categories.mockResolvedValue(CONFIG);
    api.multiSite.mockResolvedValue(empty);
    remember(["hdsky"], { hdsky: { cat: 401, medium: 1 } });
    const input = await mount();
    input.value = "演示";
    input.dispatchEvent(new Event("input", { bubbles: true }));
    await Promise.resolve();
    const saved = () => JSON.parse(localStorage.getItem("pt-tools-search-saved-v2") ?? "[]");
    [...document.querySelectorAll<HTMLButtonElement>("button")]
      .find((b) => (b.textContent ?? "").includes("保存搜索"))!
      .click();
    await vi.waitFor(() => expect(saved()).toHaveLength(1));
    expect(saved()[0].siteFilters).toEqual({ hdsky: { cat: ["401"] } });
  });

  it("点开保存的搜索：筛选换成它存的，没存的清空", async () => {
    api.getSites.mockResolvedValue(["hdsky"]);
    api.categories.mockResolvedValue(CONFIG);
    api.multiSite.mockResolvedValue(empty);
    const base = {
      sites: ["hdsky"],
      sortBy: "seeders",
      orderDesc: true,
      category: "",
      freeOnly: false,
    };
    localStorage.setItem(
      "pt-tools-search-saved-v2",
      JSON.stringify([
        { ...base, name: "剧集", keyword: "剧集", siteFilters: { hdsky: { cat: ["402"] } } },
        { ...base, name: "不筛", keyword: "不筛" },
      ]),
    );
    remember(["hdsky"], { hdsky: { cat: 401, spstate: 2 } });
    await mount();
    await vi.waitFor(() => expect(savedRow("剧集")).toBeTruthy());

    savedRow("剧集")!.querySelector<HTMLButtonElement>("button")!.click();
    await vi.waitFor(() => expect(api.multiSite).toHaveBeenCalledTimes(1));
    expect(api.multiSite.mock.calls[0]![0].siteParams).toEqual({ hdsky: { cat: ["402"] } });
    expect(badge("hdsky")).toBe("1");

    savedRow("不筛")!.querySelector<HTMLButtonElement>("button")!.click();
    await vi.waitFor(() => expect(api.multiSite).toHaveBeenCalledTimes(2));
    expect(api.multiSite.mock.calls[1]![0]).not.toHaveProperty("siteParams");
    expect(badge("hdsky")).toBe("");
  });
  it("按条目搜索时点「最近搜索」：请求不带分区，也不带成人区的类别（不然接口回 400）", async () => {
    api.getSites.mockResolvedValue(["mteam"]);
    api.categories.mockResolvedValue(CONFIG);
    api.multiSite.mockResolvedValue(empty);
    api.searchMedia.mockResolvedValue({
      item: { media_type: "tv", tmdb_id: 1, title: "演示", year: 2025 },
      keywords: ["演示"],
      groups: [],
      episodes: [],
    });
    remember(["mteam"], { mteam: { categories_adult: "410", standards: "6" } });
    const cache = JSON.parse(sessionStorage.getItem("pt-tools-search-cache")!);
    sessionStorage.setItem(
      "pt-tools-search-cache",
      JSON.stringify({ ...cache, mteamSection: "adult" }),
    );
    localStorage.setItem(
      "pt-tools-search-history-v1",
      JSON.stringify([{ keyword: "以前搜过", hits: 3, ms: 10, at: Date.now() }]),
    );
    const router = await mountWithRouter();
    expect(document.querySelector(SECTION)!.textContent).toContain("M-Team 成人区");
    // 选一个条目，转成按条目搜索
    await router.push("/search?media_type=tv&tmdb_id=1");
    await vi.waitFor(() => expect(document.querySelector(".es-q input")).not.toBeNull());
    document.querySelector<HTMLButtonElement>("button[aria-label='最近搜索']")!.click();
    let item: HTMLElement | undefined;
    await vi.waitFor(() => {
      item = [...document.querySelectorAll<HTMLElement>(".el-dropdown-menu__item")].find((e) =>
        (e.textContent ?? "").includes("以前搜过"),
      );
      expect(item).toBeTruthy();
    });
    item!.click();
    await vi.waitFor(() => expect(api.multiSite).toHaveBeenCalledTimes(1));
    const req = api.multiSite.mock.calls[0]![0];
    expect(req).not.toHaveProperty("section");
    expect(req.siteParams).toEqual({ mteam: { standards: ["6"] } });
  });

  it("分类配置还在加载时点开保存的搜索：等配置回来，筛选换回选项原样", async () => {
    api.getSites.mockResolvedValue(["hdsky"]);
    let resolveConfig: (v: Record<string, SiteCategoriesConfig>) => void = () => {};
    api.categories.mockImplementation(
      () => new Promise<Record<string, SiteCategoriesConfig>>((r) => (resolveConfig = r)),
    );
    api.multiSite.mockResolvedValue(empty);
    localStorage.setItem(
      "pt-tools-search-saved-v2",
      JSON.stringify([
        {
          name: "剧集",
          keyword: "剧集",
          sites: ["hdsky"],
          sortBy: "seeders",
          orderDesc: true,
          category: "",
          freeOnly: false,
          siteFilters: { hdsky: { cat: ["402"] } },
        },
      ]),
    );
    await mount();
    await vi.waitFor(() => expect(savedRow("剧集")).toBeTruthy());
    savedRow("剧集")!.querySelector<HTMLButtonElement>("button")!.click();
    await Promise.resolve();
    expect(api.multiSite, "配置没回来以前不搜").not.toHaveBeenCalled();
    resolveConfig(CONFIG);
    await vi.waitFor(() => expect(api.multiSite).toHaveBeenCalledTimes(1));
    expect(api.multiSite.mock.calls[0]![0].siteParams).toEqual({ hdsky: { cat: ["402"] } });
    expect(api.categories, "和页面打开时共用一次请求").toHaveBeenCalledTimes(1);
    await vi.waitFor(() =>
      expect(
        JSON.parse(sessionStorage.getItem("pt-tools-search-cache") ?? "{}").categoryFilters,
      ).toEqual({
        hdsky: { cat: 402 },
      }),
    );
  });

  it("分类配置读不出来时点开保存的搜索：说明这次没带分类筛选", async () => {
    api.getSites.mockResolvedValue(["hdsky"]);
    api.categories.mockRejectedValue(new Error("boom"));
    api.multiSite.mockResolvedValue(empty);
    const err = vi.spyOn(console, "error").mockImplementation(() => {});
    localStorage.setItem(
      "pt-tools-search-saved-v2",
      JSON.stringify([
        {
          name: "剧集",
          keyword: "剧集",
          sites: ["hdsky"],
          sortBy: "seeders",
          orderDesc: true,
          category: "",
          freeOnly: false,
          siteFilters: { hdsky: { cat: ["402"] } },
        },
      ]),
    );
    await mount();
    await vi.waitFor(() => expect(savedRow("剧集")).toBeTruthy());
    savedRow("剧集")!.querySelector<HTMLButtonElement>("button")!.click();
    await vi.waitFor(() => expect(api.multiSite).toHaveBeenCalledTimes(1));
    expect(api.categories, "点开时又读了一次").toHaveBeenCalledTimes(2);
    await vi.waitFor(() =>
      expect(document.body.textContent).toContain(
        "分类筛选的配置没读出来，这次搜索没带保存的分类筛选",
      ),
    );
    err.mockRestore();
  });

  it("「显示断种/活种」没选时写「按站点设置」，不是「全部」", async () => {
    api.getSites.mockResolvedValue(["hdsky"]);
    api.categories.mockResolvedValue(CONFIG);
    api.multiSite.mockResolvedValue(empty);
    remember(["hdsky"]);
    await mount();
    const btn = await vi.waitFor(() => {
      const b = [...document.querySelectorAll<HTMLButtonElement>("button")].find((x) =>
        (x.textContent ?? "").trim().startsWith("hdsky"),
      );
      expect(b).toBeTruthy();
      return b!;
    });
    btn.click();
    await vi.waitFor(() =>
      expect(document.querySelector("[aria-label='HDSky 显示断种/活种']")).not.toBeNull(),
    );
    const item = document
      .querySelector("[aria-label='HDSky 显示断种/活种']")!
      .closest(".el-form-item")!;
    expect(item.querySelector(".el-select__placeholder")?.textContent).toContain("按站点设置");
    const cat = document.querySelector("[aria-label='HDSky 类别']")!.closest(".el-form-item")!;
    expect(cat.querySelector(".el-select__placeholder")?.textContent).toContain("全部");
  });
});
