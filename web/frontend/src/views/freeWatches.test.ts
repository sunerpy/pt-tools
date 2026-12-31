// @vitest-environment happy-dom
/*
 * 钉子：等免费页（媒体中心 M2b）。列出每条在等的种子推到哪里、现在怎样、下次什么时候看；按状态筛选；
 * 取消先确认；改到期时间只能改到现在以后、设置的最长天数以内；手机是行卡；读不到时写明原因。
 * #935 P2：真分页、按来源与站点与标题筛、最近读到的优惠与不再等的原因、统计与设置两个标签页。
 * #935 P3：来源写搜索订阅的名字（删掉了的写已删除）；在「搜索订阅」点「在等 N」跳到列表、按订阅筛，去掉那一枚回到全部。
 */
import { afterEach, describe, expect, it, vi } from "vitest";
import { reactive } from "vue";

import { type MountedView, mountView } from "@/test-mount";

const api = vi.hoisted(() => ({
  list: vi.fn(),
  cancel: vi.fn(),
  setExpiry: vi.fn(),
  sites: vi.fn(),
  create: vi.fn(),
  settings: vi.fn(),
  saveSettings: vi.fn(),
  stats: vi.fn(),
}));
const searches = vi.hoisted(() => ({ list: vi.fn() }));
const nav = vi.hoisted(() => ({ query: {} as Record<string, unknown>, replace: vi.fn() }));
const dl = vi.hoisted(() => ({ list: vi.fn() }));
const ui = vi.hoisted(() => ({
  success: vi.fn(),
  error: vi.fn(),
  warning: vi.fn(),
  info: vi.fn(),
  confirm: vi.fn(),
}));

vi.mock("@/api", async (orig) => {
  const real = await orig<typeof import("@/api")>();
  return {
    ...real,
    freeWatchApi: api,
    downloadersApi: dl,
    freeWatchSearchApi: { ...real.freeWatchSearchApi, list: searches.list },
    downloaderDirectoriesApi: { listAll: vi.fn(() => Promise.resolve({})) },
  };
});

vi.mock("vue-router", async (orig) => {
  const real = await orig<typeof import("vue-router")>();
  const route = reactive({ query: nav.query });
  return {
    ...real,
    useRoute: () => {
      route.query = nav.query;
      return route;
    },
    useRouter: () => ({
      replace: (to: { query: Record<string, unknown> }) => {
        nav.replace(to);
        route.query = to.query;
        return Promise.resolve();
      },
    }),
  };
});

vi.mock("element-plus", async (orig) => {
  const real = await orig<typeof import("element-plus")>();
  return {
    ...real,
    ElMessage: Object.assign(vi.fn(), {
      success: ui.success,
      error: ui.error,
      warning: ui.warning,
      info: ui.info,
    }),
    ElMessageBox: { ...real.ElMessageBox, confirm: ui.confirm },
  };
});

let view: MountedView | null = null;
afterEach(() => {
  view?.unmount();
  view = null;
  vi.restoreAllMocks();
  vi.clearAllMocks();
  searches.list.mockReset();
  nav.query = {};
});

const SETTINGS = {
  max_watching: 200,
  max_days: 30,
  site_hourly_requests: 120,
  recheck_minutes: 30,
  default_days: 7,
  watching: 1,
  limits: {
    max_watching: [1, 2000],
    max_days: [1, 365],
    default_days: [1, 365],
    site_hourly_requests: [10, 600],
    recheck_minutes: [10, 1440],
  },
};

const flush = () => new Promise((r) => setTimeout(r, 0));
const q = (id: string) => document.querySelector<HTMLElement>(`[data-testid=${id}]`);

const inTwoDays = new Date(Date.now() + 2 * 86400_000).toISOString();
const watch = (over: Record<string, unknown>) => ({
  id: 1,
  site_name: "hdtime",
  torrent_id: "300101",
  title: "Fake.Movie.2026.2160p.WEB-DL-FAKE",
  subtitle: "",
  size_bytes: 15 * 1024 ** 3,
  has_hr: true,
  hr_seed_time_h: 72,
  downloader_id: 1,
  save_path: "/data/movies",
  category: "movie",
  tags: "",
  media_type: "",
  tmdb_id: 0,
  season: 0,
  status: "watching",
  next_check_at: "2026-11-03T12:30:00Z",
  check_count: 2,
  failures: 0,
  expires_at: inTwoDays,
  info_hash: "",
  message: "还没免费（现在是 50%）",
  created_at: "2026-11-03T08:00:00Z",
  updated_at: "2026-11-03T12:00:00Z",
  ...over,
});

function viewport(mobile: boolean) {
  vi.spyOn(window, "matchMedia").mockImplementation(
    (query: string) =>
      ({
        matches: mobile && query.includes("max-width: 768px"),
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

async function mountPage(opts: { fail?: boolean; mobile?: boolean } = {}) {
  viewport(Boolean(opts.mobile));
  api.settings.mockResolvedValue(SETTINGS);
  api.sites.mockResolvedValue({ sites: ["hdtime", "mteam"], max_days: 30, default_days: 7 });
  if (!searches.list.getMockImplementation()) searches.list.mockResolvedValue({ items: [] });
  if (opts.fail) api.list.mockRejectedValue(new Error("读取等免费失败"));
  else
    api.list.mockResolvedValue({
      total: 3,
      page: 1,
      page_size: 50,
      items: [
        watch({}),
        watch({
          id: 2,
          title: "Other.Show.S01",
          status: "pushed",
          has_hr: false,
          save_path: "",
          downloader_id: 9,
          message: "免费了，已推送",
          check_count: 5,
        }),
        watch({ id: 3, status: "failed", message: "读不到种子现在的优惠（连续 5 次，不再等）" }),
      ],
      counts: { watching: 1, pushed: 1, failed: 1 },
    });
  dl.list.mockResolvedValue([{ id: 1, name: "qb", type: "qbittorrent", enabled: true }]);
  const Page = (await import("./FreeWatches.vue")).default;
  view = mountView(Page);
  await vi.waitFor(() => expect(api.list).toHaveBeenCalled());
  await flush();
  await flush();
}

describe("等免费", () => {
  it("保留登记时的整站和单种来源及做种时长", async () => {
    api.list.mockResolvedValueOnce({
      total: 1,
      page: 1,
      page_size: 50,
      items: [watch({ hr_site: true, hr_marked: false })],
      counts: { watching: 1 },
    });
    await mountPage();
    expect(q("fw-table")!.textContent).toContain("整站 H&R 72 时 · 单种未标");
  });

  it("列表：推到哪里、现在怎样、下次什么时候看；只有在等的能改到期、取消", async () => {
    await mountPage();
    expect(api.list).toHaveBeenCalledWith({ page: 1, page_size: 50 });
    const text = q("fw-table")!.textContent ?? "";
    expect(text).toContain("Fake.Movie.2026.2160p.WEB-DL-FAKE");
    expect(text).toContain("hdtime · 15 GB · H&R 72 时");
    expect(text).toContain("qb");
    expect(text).toContain("/data/movies · movie");
    expect(text).toContain("默认路径");
    expect(text).toContain("下载器 9");
    expect(text).toContain("等免费中");
    expect(text).toContain("还没免费（现在是 50%）");
    expect(text).toContain("下次");
    expect(text).toContain("看过 2 次");
    expect(text).toContain("结束于");
    expect(text).toContain("不再等");
    expect(q("fw-cancel-1")).not.toBeNull();
    expect(q("fw-expiry-1")).not.toBeNull();
    expect(q("fw-cancel-2"), "推送了的不能取消").toBeNull();
    const labels = [...q("fw-status")!.querySelectorAll("label")].map((l) => l.textContent?.trim());
    expect(labels).toEqual(["全部 3", "等免费中 1", "已推送 1", "到期了", "不再等 1", "已取消"]);
  });

  it("筛选：按状态重新读", async () => {
    await mountPage();
    const pushed = [...q("fw-status")!.querySelectorAll("label")].find((l) =>
      l.textContent?.includes("已推送"),
    )!;
    pushed.querySelector("input")!.click();
    await vi.waitFor(() => expect(api.list).toHaveBeenCalledTimes(2));
    expect(api.list.mock.calls[1]![0]).toMatchObject({ page: 1, status: "pushed" });
  });

  it("取消：先确认，取消对话框就不发", async () => {
    await mountPage();
    ui.confirm.mockRejectedValueOnce("cancel");
    q("fw-cancel-1")!.click();
    await flush();
    expect(api.cancel).not.toHaveBeenCalled();
    ui.confirm.mockResolvedValue("confirm");
    api.cancel.mockResolvedValue({});
    q("fw-cancel-1")!.click();
    await vi.waitFor(() => expect(api.cancel).toHaveBeenCalledWith(1));
    await vi.waitFor(() => expect(ui.success).toHaveBeenCalledWith("已取消"));
    expect(api.list).toHaveBeenCalledTimes(2);
  });

  it("改到期时间：默认是现在的到期时间，保存发 ISO 时间；出错时写明原因", async () => {
    await mountPage();
    q("fw-expiry-1")!.click();
    await vi.waitFor(() => expect(q("fw-expiry-save")).not.toBeNull());
    expect(document.body.textContent).toContain("最多从现在起再等 30 天");
    api.setExpiry.mockResolvedValue({});
    q("fw-expiry-save")!.click();
    await vi.waitFor(() => expect(api.setExpiry).toHaveBeenCalledWith(1, inTwoDays));
    await vi.waitFor(() => expect(api.list).toHaveBeenCalledTimes(2));
    // 刷新完、按钮退出加载态以后才能再点
    await vi.waitFor(() =>
      expect(q("fw-expiry-save")!.classList.contains("is-loading")).toBe(false),
    );

    api.setExpiry.mockRejectedValue(new Error("参数不对: 到期时间要晚于现在"));
    q("fw-expiry-1")!.click();
    await vi.waitFor(() => expect(q("fw-expiry-save")).not.toBeNull());
    q("fw-expiry-save")!.click();
    await vi.waitFor(() => expect(ui.error).toHaveBeenCalledWith("参数不对: 到期时间要晚于现在"));
  });

  it("到期时间已经过了（后台还没来得及处理）：保存点不了，写明原因", async () => {
    viewport(false);
    api.settings.mockResolvedValue(SETTINGS);
    api.sites.mockResolvedValue({ sites: [] });
    searches.list.mockResolvedValue({ items: [] });
    api.list.mockResolvedValue({
      items: [watch({ expires_at: "2026-01-01T00:00:00Z" })],
      total: 1,
      counts: { watching: 1 },
    });
    dl.list.mockResolvedValue([]);
    const Page = (await import("./FreeWatches.vue")).default;
    view = mountView(Page);
    await vi.waitFor(() => expect(q("fw-expiry-1")).not.toBeNull());
    q("fw-expiry-1")!.click();
    await vi.waitFor(() => expect(q("fw-expiry-save")).not.toBeNull());
    expect(q("fw-expiry-save")!.hasAttribute("disabled")).toBe(true);
    expect(document.body.textContent).toContain("到期时间要晚于现在");
  });

  it("手机是行卡：在等的带改到期、取消", async () => {
    await mountPage({ mobile: true });
    expect(q("fw-table")).toBeNull();
    const cards = [...document.querySelectorAll(".pt-rowcard")];
    expect(cards).toHaveLength(3);
    expect(cards[0]!.textContent).toContain("推到 qb");
    expect(cards[0]!.textContent).toContain("改到期");
    expect(cards[1]!.textContent).not.toContain("取消");
  });

  it("读不到时写明原因", async () => {
    await mountPage({ fail: true });
    expect(q("fw-state")!.textContent).toContain("读取等免费失败");
  });

  it("优惠与不再等的原因（#935 P2）：在等的写最近读到的优惠和还剩多久，结束的写原因；页头按复查间隔写", async () => {
    await mountPage();
    api.list.mockResolvedValue({
      total: 2,
      items: [
        watch({
          last_discount: "PERCENT_50",
          last_discount_end_at: new Date(
            Date.now() + (3 * 60 + 20) * 60_000 + 30_000,
          ).toISOString(),
        }),
        watch({ id: 2, status: "pushed", end_reason: "elsewhere", last_discount: "" }),
      ],
      counts: { watching: 1, pushed: 1 },
    });
    q("fw-refresh")!.click();
    await vi.waitFor(() => expect(q("fw-discount-1")?.textContent).toContain("50%"));
    const text = q("fw-table")!.textContent ?? "";
    expect(text).toContain("剩 3 小时 20 分");
    expect(text).toContain("已从别处下载");
    expect(q("fw-discount-2")?.textContent).toContain("—");
    expect(document.body.textContent).toContain("没免费时约每 30 分钟看一次");
  });

  it("分页与筛选（#935 P2）：换页按页读，换来源、站点、标题回到第一页", async () => {
    await mountPage();
    api.list.mockResolvedValue({
      total: 120,
      page: 2,
      page_size: 50,
      items: [watch({})],
      counts: {},
    });
    q("fw-refresh")!.click();
    await vi.waitFor(() => expect(q("fw-foot")?.textContent).toContain("共 120 条"));
    const next = q("fw-foot")!.querySelector<HTMLButtonElement>(".btn-next")!;
    next.click();
    await vi.waitFor(() =>
      expect(api.list.mock.lastCall![0]).toMatchObject({ page: 2, page_size: 50 }),
    );
    const box = q("fw-keyword")!;
    const input = (box.tagName === "INPUT" ? box : box.querySelector("input")) as HTMLInputElement;
    input.value = "Fake";
    input.dispatchEvent(new Event("input", { bubbles: true }));
    await vi.waitFor(
      () => expect(api.list.mock.lastCall![0]).toMatchObject({ page: 1, q: "Fake" }),
      {
        timeout: 2000,
      },
    );
  });

  it("设置（#935 P2）：标签在路由上；只发改过的项，保存后页头跟着改", async () => {
    await mountPage();
    const tabs = q("fw-tabs")!;
    const settingsTab = [...tabs.querySelectorAll<HTMLElement>(".el-segmented__item")].find((el) =>
      el.textContent?.includes("设置"),
    )!;
    settingsTab.querySelector("input")!.click();
    await vi.waitFor(() => expect(q("fw-settings-save")).not.toBeNull());
    expect(nav.replace).toHaveBeenCalledWith({ query: { tab: "settings" } });
    expect(q("fw-settings-save")!.hasAttribute("disabled"), "没改过不能保存").toBe(true);
    const recheck = q("fw-set-recheck")!.querySelector("input")!;
    recheck.value = "60";
    recheck.dispatchEvent(new Event("input", { bubbles: true }));
    recheck.dispatchEvent(new Event("change", { bubbles: true }));
    api.saveSettings.mockResolvedValue({ ...SETTINGS, recheck_minutes: 60 });
    await vi.waitFor(() => expect(q("fw-settings-save")!.hasAttribute("disabled")).toBe(false));
    q("fw-settings-save")!.click();
    await vi.waitFor(() => expect(api.saveSettings).toHaveBeenCalledWith({ recheck_minutes: 60 }));
    await vi.waitFor(() =>
      expect(document.body.textContent).toContain("没免费时约每 1 小时看一次"),
    );
  });

  it("统计（#935 P2）：漏斗一行、来源与站点表，站点写这一小时用了多少", async () => {
    nav.query = { tab: "stats" };
    api.stats.mockResolvedValue({
      days: 30,
      total: {
        registered: 12,
        became_free: 5,
        pushed: 4,
        duplicate: 0,
        elsewhere: 1,
        expired: 3,
        canceled: 0,
        blocked: 0,
        failed: 0,
        replaced: 2,
        watching: 4,
      },
      sources: [{ source: "batch", registered: 12, became_free: 5, pushed: 4 }],
      sites: [
        {
          site: "mteam",
          registered: 12,
          became_free: 5,
          pushed: 4,
          requests_this_hour: 37,
          requests_24h: 610,
        },
      ],
      wait_hours_median: 31.5,
      site_hourly_requests: 120,
      usage: [],
    });
    await mountPage();
    await vi.waitFor(() =>
      expect(q("fw-stats-funnel")?.textContent).toContain("登记 12 → 变免费 5 → 推送 4"),
    );
    expect(q("fw-stats-funnel")!.textContent).toContain(
      "已从别处下载 1 · 到期 3 · 换成新版本 2 · 还在等 4",
    );
    expect(document.body.textContent).toContain("中位数 31.5 小时");
    expect(q("fw-stats-sources")!.textContent).toContain("网页批量");
    expect(q("fw-stats-sites")!.textContent).toContain("37 / 120 次");
    expect(api.stats).toHaveBeenCalledWith(30);
  });

  it("搜索订阅（#935 P3）：来源写订阅的名字，删掉了的写已删除；点「在等 N」跳到列表按订阅筛，去掉那一枚回到全部", async () => {
    const sub = {
      id: 5,
      name: "番号订阅",
      enabled: true,
      site_name: "hdtime",
      keyword: "FAKE",
      section: "",
      site_filters: null,
      min_size_bytes: 0,
      max_size_bytes: 0,
      within_days: 0,
      match_type: "",
      match_pattern: "",
      match_field: "",
      exclude_pattern: "",
      work_key_pattern: "",
      keep_policy: "newest",
      max_per_run: 20,
      interval_minutes: 120,
      downloader_id: 1,
      save_path: "",
      category: "",
      tags: "",
      days: 7,
      last_result: "",
      failures: 0,
      last_error: "",
      watching: 2,
      pushed: 0,
      created_at: "2026-12-01T00:00:00Z",
      updated_at: "2026-12-01T00:00:00Z",
    };
    searches.list.mockResolvedValue({ items: [sub] });
    await mountPage();
    api.list.mockResolvedValue({
      total: 3,
      items: [
        watch({ source: "search", search_id: 5 }),
        watch({ id: 2, source: "search", search_id: 9 }),
        watch({ id: 3, source: "batch", search_id: 0 }),
      ],
      counts: { watching: 3 },
    });
    q("fw-refresh")!.click();
    await vi.waitFor(() => expect(q("fw-source-1")?.textContent).toContain("搜索订阅「番号订阅」"));
    expect(q("fw-source-2")!.textContent).toContain("搜索订阅（已删除）");
    expect(q("fw-source-3")!.textContent).toContain("网页批量");

    const tab = [...q("fw-tabs")!.querySelectorAll<HTMLElement>(".el-segmented__item")].find((el) =>
      el.textContent?.includes("搜索订阅"),
    )!;
    tab.querySelector("input")!.click();
    await vi.waitFor(() => expect(q("fws-watching-5")).not.toBeNull());
    expect(nav.replace).toHaveBeenCalledWith({ query: { tab: "searches" } });
    q("fws-watching-5")!.click();
    await vi.waitFor(() =>
      expect(api.list.mock.lastCall![0]).toMatchObject({
        page: 1,
        source: "search",
        search_id: 5,
        status: "watching",
      }),
    );
    await vi.waitFor(() =>
      expect(q("fw-search-filter")?.textContent).toContain("搜索订阅「番号订阅」"),
    );
    q("fw-search-filter")!.querySelector<HTMLElement>(".el-tag__close")!.click();
    await vi.waitFor(() => expect(api.list.mock.lastCall![0].search_id).toBeUndefined());
    await vi.waitFor(() => expect(q("fw-search-filter")).toBeNull());
  });

  it("评审修复（#973 第五轮）：变免费的都在登记后几分钟内读到时，中位数写「不到 0.1 小时」，不写没有读到免费的", async () => {
    nav.query = { tab: "stats" };
    api.stats.mockResolvedValue({
      days: 30,
      total: {
        registered: 3,
        became_free: 3,
        pushed: 3,
        duplicate: 0,
        elsewhere: 0,
        expired: 0,
        canceled: 0,
        blocked: 0,
        failed: 0,
        watching: 0,
      },
      sources: [],
      sites: [],
      wait_hours_median: 0,
      site_hourly_requests: 120,
      usage: [],
    });
    await mountPage();
    await vi.waitFor(() => expect(q("fw-stats-funnel")?.textContent).toContain("变免费 3"));
    expect(document.body.textContent).toContain("从登记到第一次读到免费，中位数不到 0.1 小时");
    expect(document.body.textContent).not.toContain("这段时间还没有读到免费的");
  });

  it("评审修复（#935 P2）：来源下拉框选着全部时写「全部来源」；工具条的在等条数跟着列表刷新", async () => {
    await mountPage();
    expect(q("fw-source")!.textContent, "空串也是一个选项，不是没选").toContain("全部来源");
    expect(document.body.textContent).toContain("在等 1 / 200 条");
    api.list.mockResolvedValue({ total: 0, items: [], counts: {} });
    q("fw-refresh")!.click();
    await vi.waitFor(() => expect(document.body.textContent).toContain("在等 0 / 200 条"));
  });

  it("统计（#935 P2）：换天数先画加载中、不留上一个窗口的数字；刷新失败写明原因、留着上次的；手机上没有记录时写明", async () => {
    nav.query = { tab: "stats" };
    const stats = (days: number, registered: number) => ({
      days,
      total: {
        registered,
        became_free: 0,
        pushed: 0,
        duplicate: 0,
        elsewhere: 0,
        expired: 0,
        canceled: 0,
        blocked: 0,
        failed: 0,
        watching: registered,
      },
      sources: [],
      sites: [],
      wait_hours_median: 0,
      site_hourly_requests: 120,
      usage: [],
    });
    api.stats.mockResolvedValueOnce(stats(30, 12));
    await mountPage({ mobile: true });
    await vi.waitFor(() => expect(q("fw-stats-funnel")?.textContent).toContain("登记 12"));
    expect(document.body.textContent, "手机上没有记录时写明").toContain("没有记录");
    expect(document.body.textContent).toContain("这段时间还没有读到免费的");

    let resolve: (v: unknown) => void = () => {};
    api.stats.mockReturnValueOnce(new Promise((r) => (resolve = r)));
    const seven = [
      ...q("fw-stats-days")!.querySelectorAll<HTMLElement>(".el-segmented__item"),
    ].find((el) => el.textContent?.includes("7 天"))!;
    seven.querySelector("input")!.click();
    await vi.waitFor(() => expect(api.stats).toHaveBeenLastCalledWith(7));
    await vi.waitFor(() => expect(q("fw-stats-funnel")).toBeNull());
    resolve(stats(7, 3));
    await vi.waitFor(() => expect(q("fw-stats-funnel")?.textContent).toContain("登记 3"));

    api.stats.mockRejectedValueOnce(new Error("读取统计失败了"));
    q("fw-refresh")!.click();
    await vi.waitFor(() => expect(q("fw-stats-stale")?.textContent).toContain("读取统计失败了"));
    expect(q("fw-stats-funnel")!.textContent, "留着上次读到的").toContain("登记 3");
  });

  it("设置：默认等待天数（馒头这类站点要等很久）；不超过最长天数，最长天数改小时跟着改小、一起发", async () => {
    nav.query = { tab: "settings" };
    await mountPage();
    await vi.waitFor(() => expect(q("fw-settings-save")).not.toBeNull());
    const setValue = (id: string, v: string) => {
      const input = q(id)!.querySelector("input")!;
      input.value = v;
      input.dispatchEvent(new Event("input", { bubbles: true }));
      input.dispatchEvent(new Event("change", { bubbles: true }));
      return input;
    };
    const defaults = q("fw-set-default-days")!.querySelector("input")!;
    expect(defaults.value).toBe("7");
    setValue("fw-set-max-days", "365");
    // 默认天数的上限跟着最长天数变大以后才能填 60
    await vi.waitFor(() => expect(defaults.getAttribute("aria-valuemax")).toBe("365"));
    setValue("fw-set-default-days", "60");
    api.saveSettings.mockResolvedValue({ ...SETTINGS, max_days: 365, default_days: 60 });
    await vi.waitFor(() => expect(q("fw-settings-save")!.hasAttribute("disabled")).toBe(false));
    q("fw-settings-save")!.click();
    await vi.waitFor(() =>
      expect(api.saveSettings).toHaveBeenCalledWith({ max_days: 365, default_days: 60 }),
    );
    await vi.waitFor(() => expect(defaults.value).toBe("60"));

    // 一个字一个字地把 365 改成 20：打字的中间值（2）不动默认天数；改完（失焦）以后默认天数跟着变成 20，一起发
    const maxInput = q("fw-set-max-days")!.querySelector("input")!;
    for (const v of ["2", "20"]) {
      maxInput.value = v;
      maxInput.dispatchEvent(new Event("input", { bubbles: true }));
      await Promise.resolve();
    }
    await new Promise((r) => setTimeout(r, 0));
    expect(defaults.value, "还在打字：默认天数不动").toBe("60");
    maxInput.dispatchEvent(new Event("change", { bubbles: true }));
    await vi.waitFor(() => expect(defaults.value).toBe("20"));
    api.saveSettings.mockResolvedValue({ ...SETTINGS, max_days: 20, default_days: 20 });
    q("fw-settings-save")!.click();
    await vi.waitFor(() =>
      expect(api.saveSettings).toHaveBeenLastCalledWith({ max_days: 20, default_days: 20 }),
    );

    // 一个字一个字地把 20 改成 365：中间的 3、36 不动默认天数，只发最长天数
    for (const v of ["3", "36", "365"]) {
      maxInput.value = v;
      maxInput.dispatchEvent(new Event("input", { bubbles: true }));
      await Promise.resolve();
    }
    maxInput.dispatchEvent(new Event("change", { bubbles: true }));
    await new Promise((r) => setTimeout(r, 0));
    expect(defaults.value).toBe("20");
    api.saveSettings.mockResolvedValue({ ...SETTINGS, max_days: 365, default_days: 20 });
    await vi.waitFor(() => expect(q("fw-settings-save")!.hasAttribute("disabled")).toBe(false));
    q("fw-settings-save")!.click();
    await vi.waitFor(() => expect(api.saveSettings).toHaveBeenLastCalledWith({ max_days: 365 }));
  });

  it("设置（#935 P2）：清空一个数字框不能保存，不发 null；刷新失败写明原因", async () => {
    nav.query = { tab: "settings" };
    await mountPage();
    await vi.waitFor(() => expect(q("fw-settings-save")).not.toBeNull());
    const input = q("fw-set-max-days")!.querySelector("input")!;
    input.value = "";
    input.dispatchEvent(new Event("input", { bubbles: true }));
    input.dispatchEvent(new Event("change", { bubbles: true }));
    await vi.waitFor(() => expect(q("fw-settings-blank")).not.toBeNull());
    expect(q("fw-settings-save")!.hasAttribute("disabled")).toBe(true);
    q("fw-settings-save")!.click();
    expect(api.saveSettings).not.toHaveBeenCalled();

    api.settings.mockRejectedValueOnce(new Error("读取设置失败了"));
    q("fw-refresh")!.click();
    await vi.waitFor(() => expect(q("fw-settings-stale")?.textContent).toContain("读取设置失败了"));
    expect(q("fw-settings-save"), "留着上次读到的").not.toBeNull();

    // 保存成了：表单是服务端刚回的设置，「刷新失败」的提示去掉
    input.value = "20";
    input.dispatchEvent(new Event("input", { bubbles: true }));
    input.dispatchEvent(new Event("change", { bubbles: true }));
    await vi.waitFor(() => expect(q("fw-settings-save")!.hasAttribute("disabled")).toBe(false));
    q("fw-settings-save")!.click();
    await vi.waitFor(() => expect(api.saveSettings).toHaveBeenCalledWith({ max_days: 20 }));
    await vi.waitFor(() => expect(q("fw-settings-stale")).toBeNull());
  });
});
