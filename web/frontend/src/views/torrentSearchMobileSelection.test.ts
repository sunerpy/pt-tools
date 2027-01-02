// @vitest-environment happy-dom
/*
 * 钉子：移动端切换分类分段或「仅免费」之后，被筛掉的勾选项不能留在已选列表里。
 *
 * 桌面 el-table 换数据时自己会清空勾选；手机上的行卡是页面自己维护 selectedTorrents，
 * 原来筛选一变，看不见的那几条还留在里面 —— 「已选 2 个」配一张只剩 1 张卡的列表，
 * 点「批量推送」会把用户已经看不见的种子一起推给下载器。
 */
import { afterEach, describe, expect, it, vi } from "vitest";

import { buttonByText, type MountedView, mountView } from "@/test-mount";

const api = vi.hoisted(() => ({ batchPush: vi.fn() }));
const ui = vi.hoisted(() => ({ confirm: vi.fn() }));

vi.mock("@/api", async (orig) => {
  const real = await orig<typeof import("@/api")>();
  return {
    ...real,
    // 推送弹窗的「等免费」先读能等免费的站点（媒体中心 M2b）
    freeWatchApi: { ...real.freeWatchApi, sites: vi.fn(() => Promise.resolve({ sites: [] })) },
    searchApi: {
      getSites: vi.fn(() => Promise.resolve(["mteam"])),
      multiSite: vi.fn(),
      clearCache: vi.fn(),
    },
    downloadersApi: {
      list: vi.fn(() =>
        Promise.resolve([
          { id: 1, name: "qb", type: "qbittorrent", is_default: true, enabled: true },
        ]),
      ),
    },
    downloaderDirectoriesApi: { listAll: vi.fn(() => Promise.resolve({})) },
    siteCategoriesApi: { getAll: vi.fn(() => Promise.resolve({})) },
    torrentPushApi: { push: vi.fn(), batchPush: api.batchPush },
  };
});

vi.mock("element-plus", async (orig) => {
  const real = await orig<typeof import("element-plus")>();
  return {
    ...real,
    ElMessageBox: { confirm: ui.confirm },
    ElMessage: Object.assign(vi.fn(), {
      success: vi.fn(),
      error: vi.fn(),
      warning: vi.fn(),
      info: vi.fn(),
    }),
  };
});

function item(id: string, title: string, category: string, isFree: boolean, hasHR = false) {
  return {
    id,
    title,
    category,
    isFree,
    ...(hasHR ? { hasHR } : {}),
    sizeBytes: 1024 ** 3,
    seeders: 5,
    leechers: 1,
    snatched: 10,
    sourceSite: "mteam",
    downloadUrl: `https://example.com/${id}.torrent`,
  };
}

let view: MountedView | null = null;

/** 手机视口：useIsMobile 读的是 matchMedia("(max-width: 768px)") */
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

/** 搜索页挂载时会从 sessionStorage 恢复上一次的结果，借它铺数据，不用真的去搜 */
async function mountWithResults(hrIds: string[] = [], readOnly = false) {
  mobileViewport();
  sessionStorage.setItem(
    "pt-tools-search-cache",
    JSON.stringify({
      keyword: "测试",
      results: [
        {
          ...item("1", "电影甲", "电影/HD", true, hrIds.includes("1")),
          ...(readOnly ? { sourceSite: "colapt", downloadUrl: undefined } : {}),
        },
        {
          ...item("2", "电影乙", "电影/HD", false, hrIds.includes("2")),
          promotionRatios: { upload: 2, download: 0.3 },
          estimatedUploadBytes: 2000,
          estimatedDownloadBytes: 300,
        },
        {
          ...item("3", "剧集丙", "影剧/综艺/HD", true, hrIds.includes("3")),
          promotionRatios: { upload: 2.33, download: 0 },
          estimatedUploadBytes: 2330,
          estimatedDownloadBytes: 0,
        },
      ],
      siteResultCounts: { mteam: 3 },
      errors: [],
      searchTime: 120,
      totalResults: 3,
      selectedSites: [],
      categoryFilters: {},
      timestamp: Date.now(),
    }),
  );
  const TorrentSearch = (await import("./TorrentSearch.vue")).default;
  view = mountView(TorrentSearch);
  await vi.waitFor(() => expect(checkbox("电影甲")).not.toBeNull());
}

function checkbox(title: string): HTMLInputElement | null {
  return document.querySelector<HTMLInputElement>(`[aria-label='选择 ${title}'] input`);
}

async function pick(...titles: string[]) {
  for (const t of titles) checkbox(t)!.click();
  await vi.waitFor(() =>
    expect(document.body.textContent).toContain(`已选 ${titles.length} 个种子`),
  );
}

/** 打开批量推送对话框并确认，返回推给后端的标题 */
async function batchPushTitles(): Promise<string[]> {
  ui.confirm.mockResolvedValue("confirm");
  api.batchPush.mockResolvedValue({
    successCount: 1,
    skippedCount: 0,
    failedCount: 0,
    results: [],
  });
  buttonByText("批量推送").click();
  await vi.waitFor(() => expect(document.querySelector(".el-dialog")).not.toBeNull());
  buttonByText("批量推送", document.querySelector(".el-dialog")!).click();
  await vi.waitFor(() => expect(api.batchPush).toHaveBeenCalledTimes(1));
  return api.batchPush.mock.calls[0]![0].torrents.map(
    (t: { torrentTitle: string }) => t.torrentTitle,
  );
}

afterEach(() => {
  view?.unmount();
  view = null;
  sessionStorage.clear();
  vi.restoreAllMocks();
  vi.clearAllMocks();
});

it.each([true, false])("详情优惠未知保留大小并独立标记 (mobile=%s)", async (mobile) => {
  if (mobile) mobileViewport();
  const rows = [
    { ...item("1", "待核对", "HD", false), discountLevel: "UNKNOWN" },
    { ...item("2", "已核对", "HD", false), discountLevel: "NONE" },
    { ...item("3", "已减免", "HD", true), discountLevel: "FREE" },
  ].map((row) => ({ ...row, sourceSite: "kelu" }));
  sessionStorage.setItem(
    "pt-tools-search-cache",
    JSON.stringify({
      keyword: "测试",
      results: rows,
      siteResultCounts: { kelu: 3 },
      errors: [],
      searchTime: 120,
      totalResults: 3,
      selectedSites: [],
      categoryFilters: {},
      timestamp: Date.now(),
    }),
  );
  view = mountView((await import("./TorrentSearch.vue")).default);
  const row = (title: string) =>
    [...document.querySelectorAll(mobile ? ".pt-rowcard" : ".el-table__row")].find((el) =>
      el.textContent?.includes(title),
    )?.textContent;
  await vi.waitFor(() => expect(row("待核对")).toContain("优惠未知"));
  expect(row("待核对")).not.toMatch(/普通|Free|预计计费/);
  expect(row("已核对")).toContain("普通");
  expect(row("已减免")).toContain("Free");
});

describe("移动端：筛选之后按当前结果修剪已选", () => {
  it("只读 ColaPT 不可单推和批推，其他站点仍可批推", async () => {
    await mountWithResults([], true);
    const box = checkbox("电影甲")!;
    expect(box.disabled).toBe(true);
    const card = box.closest(".pt-rowcard")!;
    expect(card.textContent).toContain("只读");
    expect(buttonByText("推送", card).disabled).toBe(true);
    box.click();
    await pick("电影乙");
    expect(await batchPushTitles()).toEqual(["电影乙"]);
  });

  it("打开「仅免费」：不免费的那条从已选里剪掉，批量推送只推看得见的", async () => {
    await mountWithResults();
    await pick("电影甲", "电影乙");

    buttonByText("仅免费").click();
    await vi.waitFor(() => expect(checkbox("电影乙")).toBeNull());
    expect(document.body.textContent).toContain("已选 1 个种子");

    expect(await batchPushTitles()).toEqual(["电影甲"]);
  });

  it("切换分类分段：归不进这一档的勾选项剪掉", async () => {
    await mountWithResults();
    await pick("电影甲", "剧集丙");

    const movieSeg = [...document.querySelectorAll<HTMLElement>(".el-segmented__item")].find(
      (el) => (el.textContent ?? "").trim() === "电影",
    )!;
    movieSeg.click();
    await vi.waitFor(() => expect(checkbox("剧集丙")).toBeNull());
    expect(document.body.textContent).toContain("已选 1 个种子");

    expect(await batchPushTitles()).toEqual(["电影甲"]);
  });

  it("筛选放宽回来之后不会自己把剪掉的再勾回去，留下的照旧保留", async () => {
    await mountWithResults();
    await pick("电影甲", "电影乙");
    buttonByText("仅免费").click();
    await vi.waitFor(() => expect(document.body.textContent).toContain("已选 1 个种子"));

    buttonByText("仅免费").click();
    await vi.waitFor(() => expect(checkbox("电影乙")).not.toBeNull());
    expect(document.body.textContent).toContain("已选 1 个种子");
    expect(checkbox("电影甲")!.checked).toBe(true);
    expect(checkbox("电影乙")!.checked).toBe(false);
  });
});

describe("批量推送的免费期提示（#1062）", () => {
  it("只选免费种子也要在确认前提示到期风险，并指出批量等免费入口", async () => {
    await mountWithResults();
    await pick("电影甲", "剧集丙");
    buttonByText("批量推送").click();
    await vi.waitFor(() => expect(document.querySelector(".el-dialog")).not.toBeNull());
    const text = document.querySelector(".el-dialog")!.textContent;
    expect(text).toContain("不会在免费期结束时自动暂停");
    expect(text).toContain("批量等免费");
    expect(api.batchPush).not.toHaveBeenCalled();
  });
});

describe("批量推送带上 H&R 标记（#936）", () => {
  it("每个种子带自己的 H&R 标记，没标的不带", async () => {
    await mountWithResults(["1"]);
    await pick("电影甲", "剧集丙");
    await batchPushTitles();
    const torrents = api.batchPush.mock.calls[0]![0].torrents as {
      torrentTitle: string;
      hasHR?: boolean;
    }[];
    expect(torrents.map((t) => [t.torrentTitle, t.hasHR])).toEqual([
      ["电影甲", true],
      ["剧集丙", undefined],
    ]);
  });
});

async function chooseSort(label: string) {
  const sel = document.querySelector<HTMLElement>('[data-testid="search-sort-select"]')!;
  (sel.querySelector<HTMLElement>(".el-select__wrapper") ?? sel).click();
  const id = sel.querySelector("input")?.getAttribute("aria-controls");
  const option = () =>
    [
      ...(document
        .getElementById(id ?? "")
        ?.querySelectorAll<HTMLElement>(".el-select-dropdown__item") ?? []),
    ].find((el) => el.textContent?.includes(label));
  await vi.waitFor(() => expect(option()).toBeDefined());
  option()!.click();
}

it("计费排序使用数值，保留零值并将缺少预估的旧缓存排在最后", async () => {
  await mountWithResults();
  const cards = () => [...document.querySelectorAll(".pt-rowcard")].map((el) => el.textContent);
  await chooseSort("计费下载");
  await vi.waitFor(() => expect(cards()[0]).toContain("剧集丙"));
  expect(cards()[0]).toContain("↓0 B");
  expect(cards()[2]).toContain("电影甲");
  await chooseSort("计费上传");
  await vi.waitFor(() => expect(cards()[0]).toContain("电影乙"));
  document.querySelector<HTMLElement>('[aria-label="改为降序"]')!.click();
  await vi.waitFor(() => expect(cards()[0]).toContain("剧集丙"));
  expect(cards()[2]).toContain("电影甲");
});

it.each([true, false])(
  "缓存恢复和停留期间单种优惠到期，同步更新计费及仅免费 (mobile=%s)",
  async (mobile) => {
    if (mobile) mobileViewport();
    const TorrentSearch = (await import("./TorrentSearch.vue")).default;
    vi.useFakeTimers({ toFake: ["Date", "setTimeout", "clearTimeout"] });
    try {
      const now = Math.floor(Date.now() / 1000);
      const results = [
        {
          ...item("1", "已过期", "HD", true),
          discountLevel: "FREE",
          discountEndTime: now - 10,
          promotionRatios: { upload: 2, download: 0 },
          estimatedUploadBytes: 2 * 1024 ** 3,
          estimatedDownloadBytes: 0,
        },
        {
          ...item("2", "即将结束", "HD", true),
          discountLevel: "FREE",
          discountEndTime: now + 30,
          estimatedUploadBytes: 1024 ** 3,
          estimatedDownloadBytes: 0,
        },
        { ...item("3", "未标时限", "HD", true), discountLevel: "FREE" },
        { ...item("4", "后续到期", "HD", true), discountLevel: "FREE", discountEndTime: now + 60 },
        {
          ...item("5", "无法核实", "HD", false),
          discountLevel: "UNKNOWN",
          discountEndTime: now - 10,
        },
      ].map((row) => ({ ...row, sourceSite: "u2dmhy" }));
      sessionStorage.setItem(
        "pt-tools-search-cache",
        JSON.stringify({
          keyword: "测试",
          results,
          siteResultCounts: { u2dmhy: results.length },
          errors: [],
          searchTime: 120,
          totalResults: results.length,
          selectedSites: [],
          categoryFilters: {},
          timestamp: Date.now() - 60000,
        }),
      );
      view = mountView(TorrentSearch);
      const row = (title: string) =>
        [...document.querySelectorAll(mobile ? ".pt-rowcard" : ".el-table__row")].find((el) =>
          el.textContent?.includes(title),
        )?.textContent;
      await vi.waitFor(() => expect(row("已过期")).toContain("普通"));
      expect(row("已过期")).not.toMatch(/↓0 B|×|Free/);
      expect(row("无法核实")).toContain("优惠未知");
      await chooseSort("计费下载");
      await vi.waitFor(() => expect(row("已过期")).toContain("↑1.00 GB ↓1.00 GB"));
      expect(row("即将结束")).toContain("↓0 B");
      expect(row("未标时限")).not.toContain("预计计费");
      buttonByText("仅免费").click();
      await vi.waitFor(() => expect(row("已过期")).toBeUndefined());
      expect(row("即将结束")).toContain("Free");
      if (mobile) await pick("即将结束");
      await vi.advanceTimersByTimeAsync(31_000);
      expect(row("即将结束")).toBeUndefined();
      if (mobile) expect(document.body.textContent).not.toContain("已选 1 个种子");
      expect(row("后续到期")).toContain("Free");
      await vi.advanceTimersByTimeAsync(30_000);
      expect(row("后续到期")).toBeUndefined();
      expect(row("未标时限")).toContain("Free");
      buttonByText("仅免费").click();
      await vi.waitFor(() => expect(row("即将结束")).toContain("↑1.00 GB ↓1.00 GB"));
      expect(api.batchPush).not.toHaveBeenCalled();
    } finally {
      vi.useRealTimers();
    }
  },
);
