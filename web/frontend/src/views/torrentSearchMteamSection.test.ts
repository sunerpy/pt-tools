// @vitest-environment happy-dom
/*
 * 钉子：搜索页的 M-Team 分区（#935）。选了 M-Team 时才显示「M-Team 分区」，默认综合区；
 * 只在明确选了成人区时请求才带 section=adult，不选分区时请求和以前一样。保存的搜索也记住分区。
 */
import { afterEach, describe, expect, it, vi } from "vitest";

import { type MountedView, mountView } from "@/test-mount";

const api = vi.hoisted(() => ({ multiSite: vi.fn(), getSites: vi.fn() }));

vi.mock("@/api", async (orig) => {
  const real = await orig<typeof import("@/api")>();
  return {
    ...real,
    freeWatchApi: { ...real.freeWatchApi, sites: vi.fn(() => Promise.resolve({ sites: [] })) },
    searchApi: { getSites: api.getSites, multiSite: api.multiSite, clearCache: vi.fn() },
    downloadersApi: { list: vi.fn(() => Promise.resolve([])) },
    downloaderDirectoriesApi: { listAll: vi.fn(() => Promise.resolve({})) },
    siteCategoriesApi: { getAll: vi.fn(() => Promise.resolve({})) },
    torrentPushApi: { push: vi.fn(), batchPush: vi.fn() },
  };
});

let view: MountedView | null = null;

const empty = { items: [], totalResults: 0, siteResults: {}, errors: [], durationMs: 5 };
const SECTION = "[data-testid=search-mteam-section]";

/** 上一次搜索存在 sessionStorage 里的条件：页面打开时恢复选中的站点 */
function remember(selectedSites: string[], mteamSection?: string) {
  sessionStorage.setItem(
    "pt-tools-search-cache",
    JSON.stringify({
      keyword: "上一次",
      results: [],
      selectedSites,
      ...(mteamSection ? { mteamSection } : {}),
      timestamp: Date.now(),
    }),
  );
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

/** 打开分区下拉框，点写着 label 的那一项 */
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

afterEach(() => {
  view?.unmount();
  view = null;
  sessionStorage.clear();
  localStorage.clear();
  vi.clearAllMocks();
});

describe("种子搜索：M-Team 分区", () => {
  it("没选 M-Team：不显示分区，请求不带 section", async () => {
    api.getSites.mockResolvedValue(["hdsky", "mteam"]);
    api.multiSite.mockResolvedValue(empty);
    remember(["hdsky"]);
    const input = await mount();
    expect(document.querySelector(SECTION)).toBeNull();
    const req = await search(input, "天气之子");
    expect(req).not.toHaveProperty("section");
  });

  it("选了 M-Team：默认综合区，请求和以前一样；选成人区才带 section=adult", async () => {
    api.getSites.mockResolvedValue(["hdsky", "mteam"]);
    api.multiSite.mockResolvedValue(empty);
    remember(["mteam"]);
    const input = await mount();
    await vi.waitFor(() => expect(document.querySelector(SECTION)).not.toBeNull());
    expect(document.querySelector(SECTION)!.textContent).toContain("综合区");
    expect(await search(input, "天气之子")).not.toHaveProperty("section");

    await chooseSection("M-Team 成人区");
    expect((await search(input, "天气之子", 2)).section).toBe("adult");
  });

  it("选过成人区、后来没选 M-Team：分区不显示，请求也不带 section", async () => {
    api.getSites.mockResolvedValue(["hdsky", "mteam"]);
    api.multiSite.mockResolvedValue(empty);
    remember(["hdsky"], "adult");
    const input = await mount();
    expect(document.querySelector(SECTION)).toBeNull();
    expect(await search(input, "天气之子")).not.toHaveProperty("section");
  });

  it("页面缓存记住成人区：恢复后下拉框写成人区，搜索带 section=adult", async () => {
    api.getSites.mockResolvedValue(["mteam"]);
    api.multiSite.mockResolvedValue(empty);
    remember(["mteam"], "adult");
    const input = await mount();
    await vi.waitFor(() => expect(document.querySelector(SECTION)).not.toBeNull());
    expect(document.querySelector(SECTION)!.textContent).toContain("M-Team 成人区");
    expect((await search(input, "天气之子")).section).toBe("adult");
  });

  it("旧的保存项没有分区：点开按综合区，请求不带 section", async () => {
    api.getSites.mockResolvedValue(["mteam"]);
    api.multiSite.mockResolvedValue(empty);
    localStorage.setItem(
      "pt-tools-search-saved-v2",
      JSON.stringify([
        {
          name: "旧的",
          keyword: "旧的",
          sites: ["mteam"],
          sortBy: "seeders",
          orderDesc: true,
          category: "",
          freeOnly: false,
        },
      ]),
    );
    await mount();
    let row: HTMLElement | undefined;
    await vi.waitFor(() => {
      row = [...document.querySelectorAll<HTMLElement>(".hist__row")].find((r) =>
        (r.textContent ?? "").includes("旧的"),
      );
      expect(row).toBeTruthy();
    });
    expect(row!.textContent).not.toContain("成人区");
    row!.querySelector<HTMLButtonElement>("button")!.click();
    await vi.waitFor(() => expect(api.multiSite).toHaveBeenCalledTimes(1));
    expect(api.multiSite.mock.calls[0]![0]).not.toHaveProperty("section");
    expect(document.querySelector(SECTION)!.textContent).toContain("M-Team 综合区");
  });

  it("保存的搜索记住成人区", async () => {
    api.getSites.mockResolvedValue(["mteam"]);
    api.multiSite.mockResolvedValue(empty);
    remember(["mteam"]);
    const input = await mount();
    await vi.waitFor(() => expect(document.querySelector(SECTION)).not.toBeNull());
    await chooseSection("M-Team 成人区");
    input.value = "演示";
    input.dispatchEvent(new Event("input", { bubbles: true }));
    await Promise.resolve();
    const saved = () => JSON.parse(localStorage.getItem("pt-tools-search-saved-v2") ?? "[]");
    [...document.querySelectorAll<HTMLButtonElement>("button")]
      .find((b) => (b.textContent ?? "").includes("保存搜索"))!
      .click();
    await vi.waitFor(() => expect(saved()).toHaveLength(1));
    expect(saved()[0].section).toBe("adult");
  });

  it("点开保存的成人区搜索：恢复分区，请求带 section=adult，列表里写明成人区", async () => {
    api.getSites.mockResolvedValue(["mteam"]);
    api.multiSite.mockResolvedValue(empty);
    localStorage.setItem(
      "pt-tools-search-saved-v2",
      JSON.stringify([
        {
          name: "演示",
          keyword: "演示",
          sites: ["mteam"],
          sortBy: "seeders",
          orderDesc: true,
          category: "",
          freeOnly: false,
          section: "adult",
        },
      ]),
    );
    await mount();
    let row: HTMLElement | undefined;
    await vi.waitFor(() => {
      row = [...document.querySelectorAll<HTMLElement>(".hist__row")].find((r) =>
        (r.textContent ?? "").includes("演示"),
      );
      expect(row).toBeTruthy();
    });
    expect(row!.textContent).toContain("M-Team 成人区");
    row!.querySelector<HTMLButtonElement>("button")!.click();
    await vi.waitFor(() => expect(api.multiSite).toHaveBeenCalledTimes(1));
    expect(api.multiSite.mock.calls[0]![0].section).toBe("adult");
    expect(document.querySelector(SECTION)!.textContent).toContain("M-Team 成人区");
  });
});
