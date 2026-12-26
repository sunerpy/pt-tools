// @vitest-environment happy-dom
/*
 * 钉子：追剧与订阅页。列表写明进度与最近一次的结果，总开关关着时写明；追剧画每一集的格子、写明定时与版本锁；
 * 立即搜索、暂停、确认；删除（列表与详情）打开条目的删除弹窗，默认只删订阅，也能彻底删除；详情列出分集与种子，点一集可以跳过、换版本，集号规则与运行记录；修改追剧只发接口认的字段；
 * 设置、质量档案、豆瓣来源只发接口认的字段（严格解析）；豆瓣立即拉取写明建了几个订阅。
 */
import { afterEach, describe, expect, it, onTestFinished, vi } from "vitest";
import { createMemoryHistory, createRouter } from "vue-router";

import { type MountedView, mountView } from "@/test-mount";

const api = vi.hoisted(() => ({
  settings: vi.fn(),
  saveSettings: vi.fn(),
  profiles: vi.fn(),
  createProfile: vi.fn(),
  updateProfile: vi.fn(),
  deleteProfile: vi.fn(),
  list: vi.fn(),
  get: vi.fn(),
  create: vi.fn(),
  update: vi.fn(),
  remove: vi.fn(),
  setStatus: vi.fn(),
  search: vi.fn(),
  doubanSources: vi.fn(),
  createDouban: vi.fn(),
  updateDouban: vi.fn(),
  deleteDouban: vi.fn(),
  fetchDouban: vi.fn(),
  doubanItems: vi.fn(),
  episodes: vi.fn(),
  skipEpisode: vi.fn(),
  unlockEpisode: vi.fn(),
  runs: vi.fn(async (): Promise<{ items: unknown[]; total: number }> => ({ items: [], total: 0 })),
  episodeRules: vi.fn(async (): Promise<unknown[]> => []),
  saveEpisodeRule: vi.fn(),
  deleteEpisodeRule: vi.fn(),
  previewSchedule: vi.fn(async () => ({ next: [] as string[] })),
  episodeGroups: vi.fn(async () => ({ groups: [] as unknown[] })),
  organizeTorrent: vi.fn(),
  rescrapeTorrent: vi.fn(),
  blocks: vi.fn(async (): Promise<{ items: unknown[] }> => ({ items: [] })),
  removeBlock: vi.fn(),
  blockTorrent: vi.fn(),
  deletePreview: vi.fn(),
  deleteItem: vi.fn(),
  startLinkScan: vi.fn(),
  linkScan: vi.fn(),
}));
const dlt = vi.hoisted(() => ({ batchAction: vi.fn() }));
const organize = vi.hoisted(() => ({
  libraries: vi.fn(async () => [{ id: 4, name: "剧集库", kind: "tv" }]),
}));
const dl = vi.hoisted(() => ({ list: vi.fn() }));
const sites = vi.hoisted(() => ({ list: vi.fn() }));
const notifications = vi.hoisted(() => ({ list: vi.fn() }));
const ui = vi.hoisted(() => ({
  success: vi.fn(),
  error: vi.fn(),
  info: vi.fn(),
  warning: vi.fn(),
  confirm: vi.fn(),
}));

vi.mock("@/api", async (orig) => {
  const real = await orig<typeof import("@/api")>();
  return {
    ...real,
    subscribeApi: api,
    downloadersApi: dl,
    downloaderTorrentsApi: dlt,
    sitesApi: sites,
    chatopsApi: { ...real.chatopsApi, notifications },
    mediaApi: { ...real.mediaApi, settings: vi.fn(async () => ({ image_base_url: "" })) },
    organizeApi: organize,
    // 追剧对话框的保存目录会读下载器的预设目录
    downloaderDirectoriesApi: {
      ...real.downloaderDirectoriesApi,
      listAll: vi.fn(async () => ({})),
    },
  };
});

vi.mock("element-plus", async (orig) => {
  const real = await orig<typeof import("element-plus")>();
  return {
    ...real,
    ElMessage: Object.assign(vi.fn(), {
      success: ui.success,
      error: ui.error,
      info: ui.info,
      warning: ui.warning,
    }),
    ElMessageBox: { ...real.ElMessageBox, confirm: ui.confirm },
  };
});

let view: MountedView | null = null;
afterEach(() => {
  view?.unmount();
  view = null;
  vi.clearAllMocks();
});

const flush = () => new Promise((r) => setTimeout(r, 0));
const q = (id: string) => document.querySelector<HTMLElement>(`[data-testid=${id}]`);
function fill(id: string, v: string) {
  const el = q(id);
  if (!el) throw new Error(`找不到 ${id}`);
  const i = (el instanceof HTMLInputElement ? el : el.querySelector("input"))!;
  i.value = v;
  i.dispatchEvent(new Event("input"));
}

const settings = {
  enabled: false,
  search_interval_hours: 12,
  search_skip_sites: ["mteam"],
  default_profile_id: 0,
  default_downloader_id: 0,
  notify_channels: [],
  upgrade_old: "keep",
  today_enabled: false,
  today_time: "09:00",
  today_channels: [],
  subdir_enabled: false,
  subdir_template: "{title} ({year})",
  ai_review_enabled: false,
  ai_review_scope: "name",
  unlock_after_days: 0,
};

const base = {
  tmdb_id: 1,
  original_title: "",
  imdb_id: "",
  poster_path: "",
  profile_id: 0,
  sites: [],
  downloader_id: 0,
  category: "",
  tags: "",
  save_path: "",
  upgrade: false,
  douban_id: "",
  total_episodes: 0,
  created_at: "",
  updated_at: "",
  torrents: 0,
};
const movie = {
  ...base,
  id: 1,
  media_type: "movie",
  season: 0,
  title: "沙丘2",
  year: 2024,
  status: "active",
  source: "explore",
  message: "没有找到对得上的资源",
  next_search_at: "2026-10-08T20:00:00Z",
  progress: { total: 1, aired: 1, in_library: 0, downloading: 0, missing: [1] },
};
const tv = {
  ...base,
  id: 2,
  media_type: "tv",
  season: 2,
  title: "最后生还者",
  year: 2025,
  status: "pending",
  source: "douban",
  upgrade: true,
  message: "",
  progress: { total: 3, aired: 2, in_library: 1, downloading: 1, missing: [] },
};
const profile = {
  id: 3,
  name: "4K",
  resolutions: ["2160p"],
  sources: [],
  codecs: [],
  remux: "",
  hdr: "prefer",
  chinese_subs: "",
  free: "",
  dolby_vision: "",
  groups: [],
  min_size_gb: 0,
  max_size_gb: 0,
  min_seeders: 0,
  exclude_hr: false,
};
const source = {
  id: 5,
  user_id: "qa",
  name: "QA",
  enabled: true,
  confirm: true,
  profile_id: 0,
  failures: 3,
  last_error: "豆瓣返回 HTTP 503",
  abnormal: true,
  subscribed: 2,
  unmatched: 1,
};

// 追剧：按播出时间，锁住了 HHWEB 1080p，第 5 集在等这个版本
const follow = {
  ...base,
  id: 3,
  media_type: "tv",
  tmdb_id: 231620,
  season: 4,
  title: "现在就出发",
  year: 2023,
  status: "active",
  source: "manual",
  message: "推送了第 3 集",
  next_search_at: "2026-10-22T14:00:00Z",
  total_episodes: 6,
  schedule: { kind: "airtime", at: "20:00" },
  lock_version: true,
  lock_group: "HHWEB",
  lock_resolution: "1080p",
  start_episode: 0,
  follow_next_season: true,
  library_id: 4,
  progress: {
    total: 6,
    required: 6,
    aired: 5,
    in_library: 2,
    downloading: 1,
    waiting: 1,
    skipped: 0,
    missing: [4, 5],
    states: ["library", "library", "downloading", "missing", "waiting_version", "upcoming"],
  },
};

async function mountPage(
  opts: {
    listFail?: boolean;
    settingsFail?: boolean;
    keepSettings?: boolean;
    subs?: unknown[];
    profiles?: unknown[];
    path?: string;
  } = {},
) {
  if (opts.settingsFail) api.settings.mockRejectedValue(new Error("读取设置失败"));
  else if (!opts.keepSettings) api.settings.mockResolvedValue(settings);
  if (opts.listFail) api.list.mockRejectedValue(new Error("读取订阅失败"));
  else api.list.mockResolvedValue(opts.subs ?? [movie, tv]);
  api.profiles.mockResolvedValue({
    items: opts.profiles ?? [profile],
    resolutions: ["2160p", "1080p"],
    sources: ["BluRay"],
    codecs: ["H.265"],
  });
  api.doubanSources.mockResolvedValue([source]);
  dl.list.mockResolvedValue([{ id: 1, name: "qb", enabled: true }]);
  sites.list.mockResolvedValue({ hdsky: { enabled: true }, mteam: { enabled: true } });
  notifications.list.mockResolvedValue([
    { id: 2, channel_type: "telegram", name: "TG", enabled: true },
  ]);
  const Page = (await import("./MediaSubscriptions.vue")).default;
  const router = createRouter({
    history: createMemoryHistory(),
    routes: [{ path: "/:p(.*)*", component: { render: () => null } }],
  });
  await router.push(opts.path ?? "/");
  view = mountView(Page, { router });
  await vi.waitFor(() => expect(api.list).toHaveBeenCalled());
  await flush();
  await flush();
}

describe("订阅", () => {
  it("首页的「等版本」带着 ?state=waiting_version 进来：只看在找的、有集在等锁住的版本的订阅", async () => {
    await mountPage({
      subs: [movie, tv, follow],
      path: "/media/subscriptions?state=waiting_version",
    });
    expect(api.list).toHaveBeenCalledWith({ status: "active", q: "" });
    const tag = q("ms-waiting")!;
    expect(tag.classList.contains("is-checked")).toBe(true);
    expect(q("ms-table")!.textContent).toContain("现在就出发");
    expect(q("ms-table")!.textContent).not.toContain("沙丘2");
    tag.click();
    await flush();
    expect(q("ms-waiting")!.classList.contains("is-checked")).toBe(false);
    expect(q("ms-table")!.textContent).toContain("沙丘2");
  });

  it("不带筛选进来时「等版本」没勾", async () => {
    await mountPage({ subs: [movie, follow] });
    expect(q("ms-waiting")!.classList.contains("is-checked")).toBe(false);
    q("ms-waiting")!.click();
    await flush();
    expect(q("ms-table")!.textContent).not.toContain("沙丘2");
    expect(q("ms-table")!.textContent).toContain("现在就出发");
  });

  it("列表：进度、来源与最近一次的结果；总开关关着时写明", async () => {
    await mountPage();
    expect(q("ms-disabled")).not.toBeNull();
    const table = q("ms-table")!.textContent ?? "";
    expect(table).toContain("沙丘2 (2024)");
    expect(table).toContain("最后生还者 (2025) 第 2 季");
    expect(table).toContain("还没下载");
    expect(table).toContain("已入库 1/3 · 下载中 1 · 1 集还没播");
    expect(table).toContain("豆瓣想看");
    expect(table).toContain("洗版");
    expect(table).toContain("待确认");
    expect(table).toContain("没有找到对得上的资源");
    expect(table).toContain("下次搜索");
    expect(api.list).toHaveBeenCalledWith({ status: "", q: "" });
    // 名字链到条目详情：剧集打开订阅的那一季
    expect(q("ms-item-1")!.getAttribute("href")).toBe("/media/item/movie/1?from=subscriptions");
    expect(q("ms-item-2")!.getAttribute("href")).toBe(
      "/media/item/tv/1?from=subscriptions&season=2",
    );
  });

  it("手机：行卡的名字也链到条目详情（剧集带季）", async () => {
    onTestFinished(() => {
      vi.restoreAllMocks();
    });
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
        }) as unknown as MediaQueryList,
    );
    await mountPage();
    const hrefs = [...document.querySelectorAll(".ms-cards a.ms-link")].map((a) =>
      a.getAttribute("href"),
    );
    expect(hrefs).toEqual([
      "/media/item/movie/1?from=subscriptions",
      "/media/item/tv/1?from=subscriptions&season=2",
    ]);
  });

  it("立即搜索、暂停、确认", async () => {
    await mountPage();
    api.search.mockResolvedValue({ message: "下载了 Dune.Part.Two.2024.2160p" });
    q("ms-search-1")!.click();
    await vi.waitFor(() =>
      expect(ui.success).toHaveBeenCalledWith("下载了 Dune.Part.Two.2024.2160p"),
    );
    api.search.mockResolvedValue({ message: "没有找到对得上的资源" });
    q("ms-search-1")!.click();
    await vi.waitFor(() => expect(ui.info).toHaveBeenCalledWith("没有找到对得上的资源"));

    api.setStatus.mockResolvedValue({ ...movie, status: "paused" });
    q("ms-pause-1")!.click();
    await vi.waitFor(() => expect(api.setStatus).toHaveBeenCalledWith(1, "paused"));
    q("ms-confirm-2")!.click();
    await vi.waitFor(() => expect(api.setStatus).toHaveBeenCalledWith(2, "active"));
    await vi.waitFor(() => expect(ui.success).toHaveBeenCalledWith("已确认，开始找资源"));
  });

  // 以前列表的「删除」只删订阅（确认框写「库里的文件不动」），要删文件与硬链接得去条目详情。现在打开条目的删除弹窗：
  // 范围是这部电影（剧集是这一季），默认「只删订阅」，也能选下载器删除、彻底删除
  it("删除：打开删除弹窗，默认只删订阅；删完重新读列表", async () => {
    await mountPage();
    api.deletePreview.mockResolvedValue({
      files: [],
      torrents: [],
      subscriptions: [{ id: 1, status: "active", season: 0, follow: false }],
      issues: [],
      errors: [],
    });
    q("ms-del-1")!.click();
    await vi.waitFor(() =>
      expect(api.deletePreview).toHaveBeenCalledWith({
        media_type: "movie",
        tmdb_id: 1,
        season: 0,
      }),
    );
    expect(ui.confirm, "不再是只删订阅的确认框").not.toHaveBeenCalled();
    await vi.waitFor(() => expect(q("delete-summary")?.textContent).toBe("只删除订阅"));
    expect(q("delete-modes")!.textContent).toContain("彻底删除");

    const before = api.list.mock.calls.length;
    api.deleteItem.mockResolvedValue({
      steps: [{ kind: "subscription", target: "沙丘2", id: 1, ok: true, message: "删除了订阅" }],
      failed: 0,
    });
    q("delete-run")!.click();
    await vi.waitFor(() =>
      expect(api.deleteItem).toHaveBeenCalledWith(
        expect.objectContaining({
          subscription: "delete",
          expected_subscription_ids: [1],
          history_ids: [],
          torrents: [],
        }),
      ),
    );
    await vi.waitFor(() => expect(api.list.mock.calls.length).toBeGreaterThan(before));
    expect(api.remove).not.toHaveBeenCalled();
  });

  it("详情：「删除」关掉详情、打开这一季的删除弹窗", async () => {
    await mountPage();
    api.get.mockResolvedValue({ ...tv, torrent_list: [] });
    api.deletePreview.mockResolvedValue({
      files: [],
      torrents: [],
      subscriptions: [{ id: 2, status: "pending", season: 2, follow: false }],
      issues: [],
      errors: [],
    });
    q("ms-detail-2")!.click();
    await vi.waitFor(() => expect(q("sub-detail-delete")).not.toBeNull());
    q("sub-detail-delete")!.click();
    await vi.waitFor(() =>
      expect(api.deletePreview).toHaveBeenCalledWith({ media_type: "tv", tmdb_id: 1, season: 2 }),
    );
    await vi.waitFor(() => expect(q("delete-summary")?.textContent).toBe("只删除订阅"));
    expect(document.querySelector("[data-testid=delete-dialog]")!.textContent).toContain(
      "删除《最后生还者》第 2 季",
    );
  });

  it("详情：分集与下载过的种子", async () => {
    await mountPage();
    api.get.mockResolvedValue({
      ...tv,
      last_search_at: "2026-10-08T10:00:00Z",
      progress: {
        ...tv.progress,
        episodes: [
          { number: 1, name: "未来", air_date: "2025-04-13", state: "library" },
          { number: 2, name: "穿越", air_date: "2025-04-20", state: "downloading" },
          { number: 3, name: "路", air_date: "2026-12-01", state: "upcoming" },
        ],
      },
      torrent_list: [
        {
          id: 7,
          subscription_id: 2,
          site_name: "hdsky",
          torrent_id: "9",
          info_hash: "h",
          title: "The.Last.of.Us.S02E02.2160p",
          subtitle: "",
          score: 5300,
          episode: 2,
          episode_end: 2,
          complete: false,
          size_bytes: 1,
          downloader_id: 1,
          has_hr: false,
          adopted: false,
          status: "downloading",
          message: "",
          slow_note: "下载停了 32 分钟",
          created_at: "2026-10-08T10:00:00Z",
        },
      ],
    });
    q("ms-detail-2")!.click();
    await vi.waitFor(() => expect(q("sub-detail-episodes")).not.toBeNull());
    expect(q("sub-torrent-slow-7")!.textContent).toContain("下载停了 32 分钟");
    const eps = q("sub-detail-episodes")!.textContent ?? "";
    expect(eps, "图例写明各种状态的集数").toContain("已入库 1");
    expect(eps).toContain("还没播 1");
    expect(q("sub-ep-1")!.getAttribute("aria-label")).toBe("E01 · 未来 · 2025-04-13 · 已入库");
    const ts = q("sub-detail-torrents")!.textContent ?? "";
    expect(ts).toContain("The.Last.of.Us.S02E02.2160p");
    expect(ts).toContain("第 2 集");
    expect(ts).toContain("5300 分");
  });

  // #1046：种子在下载器里下完了、还没整理入库。列表写「下载中 n（已下完 m，等整理入库）」、格子同色加标记；
  // 详情的种子写「已下完 · 等整理入库」与原因，有「整理入库」按钮；这一集的格子与标签写明
  it("下完、等整理入库：列表的进度与格子，详情的种子、按钮与这一集", async () => {
    const waiting = {
      ...follow,
      message: "缺的集都在下载",
      progress: {
        ...follow.progress,
        downloading: 2,
        downloaded: 1,
        downloaded_episodes: [4],
        missing: [5],
        states: ["library", "library", "downloading", "downloading", "waiting_version", "upcoming"],
      },
    };
    await mountPage({ subs: [waiting] });
    const table = q("ms-table")!.textContent ?? "";
    expect(table).toContain("已入库 2/6 · 下载中 2（已下完 1，等整理入库） · 缺 1（等版本 1）");
    const cells = q("ms-strip-3")!.querySelectorAll<HTMLElement>(".ms-strip__cell");
    expect(cells).toHaveLength(6);
    expect(cells[2]!.classList.contains("ms-strip__cell--downloading")).toBe(true);
    expect(cells[2]!.classList.contains("is-downloaded"), "只下载中的不加标记").toBe(false);
    expect(cells[3]!.classList.contains("ms-strip__cell--downloading"), "同一个颜色").toBe(true);
    expect(cells[3]!.classList.contains("is-downloaded")).toBe(true);
    expect(cells[3]!.getAttribute("title")).toBe("第 4 集 · 已下完 · 等整理入库");

    api.get.mockResolvedValue({
      ...waiting,
      progress: {
        ...waiting.progress,
        episodes: [
          { number: 3, name: "第2期上", air_date: "2026-10-08", state: "downloading" },
          {
            number: 4,
            name: "第2期下",
            air_date: "2026-10-08",
            state: "downloading",
            downloaded: true,
          },
        ],
      },
      torrent_list: [
        {
          id: 9,
          subscription_id: 3,
          site_name: "hdsky",
          torrent_id: "9",
          info_hash: "h9",
          title: "Natural.High.S04E04.1080p.WEB-DL-HHWEB",
          subtitle: "",
          score: 5000,
          episode: 4,
          episode_end: 4,
          complete: false,
          size_bytes: 1,
          downloader_id: 1,
          has_hr: false,
          adopted: false,
          status: "downloading",
          message: "已下完，整理入库没有成功：没有启用的剧集媒体库：先在「媒体库」里添加",
          downloaded_at: "2026-10-20T11:00:00Z",
          created_at: "2026-10-20T10:00:00Z",
          files: [],
          can_organize: true,
          can_rescrape: false,
        },
      ],
    });
    api.organizeTorrent.mockResolvedValue({
      created: 1,
      done: 0,
      skipped: 0,
      failed: 0,
      changed: 0,
    });
    q("ms-detail-3")!.click();
    await vi.waitFor(() => expect(q("sub-detail-torrents")).not.toBeNull());
    const ts = q("sub-detail-torrents")!.textContent ?? "";
    expect(ts).toContain("已下完 · 等整理入库");
    expect(ts).toContain("没有启用的剧集媒体库");
    const btn = q("sub-torrent-organize-9")!;
    expect(btn.textContent?.trim(), "还没有整理记录：按钮写「整理入库」").toBe("整理入库");
    expect(q("sub-ep-3")!.classList.contains("is-downloaded")).toBe(false);
    expect(q("sub-ep-4")!.classList.contains("sdd__cell--downloading")).toBe(true);
    expect(q("sub-ep-4")!.classList.contains("is-downloaded")).toBe(true);
    expect(q("sub-ep-4")!.getAttribute("aria-label")).toBe(
      "E04 · 第2期下 · 2026-10-08 · 已下完 · 等整理入库",
    );
    expect(q("sub-detail-episodes")!.textContent, "图例数出下完、等整理的集").toContain(
      "已下完、等整理入库 1",
    );
    q("sub-ep-4")!.click();
    await flush();
    expect(q("sub-ep-detail")!.textContent).toContain("已下完 · 等整理入库");
    btn.click();
    await vi.waitFor(() => expect(api.organizeTorrent).toHaveBeenCalledWith(3, 9));
  });

  it("详情：整理没成的种子重新整理、整理好的重新刮削，上次没成时重新搜索", async () => {
    await mountPage({ subs: [follow] });
    const torrent = (id: number, title: string, extra: Record<string, unknown>) => ({
      id,
      subscription_id: 3,
      site_name: "hdsky",
      torrent_id: String(id),
      info_hash: `h${id}`,
      title,
      subtitle: "",
      score: 5000,
      episode: 0,
      episode_end: 0,
      complete: true,
      size_bytes: 1,
      downloader_id: 1,
      has_hr: false,
      adopted: false,
      status: "downloading",
      message: "",
      created_at: "2026-10-20T10:00:00Z",
      files: [],
      can_organize: false,
      can_rescrape: false,
      ...extra,
    });
    const detail = {
      ...follow,
      progress: { ...follow.progress, episodes: [] },
      torrent_list: [
        // 整季包：一个文件整理好了（部分刮削），一个失败、一个在自动重试
        torrent(8, "Show.S04.Complete.1080p.WEB-DL-HHWEB", {
          status: "done",
          files: [
            {
              id: 31,
              name: "E01.mkv",
              probe: "2160p · HEVC · HDR Vivid",
              episode: 1,
              status: "done",
              scrape_status: "partial",
              scrape_note: "豆瓣没取到",
            },
            { id: 32, name: "E02.mkv", episode: 2, status: "failed", message: "目标已有同名文件" },
            { id: 33, name: "E03.mkv", episode: 3, status: "failed", retrying: true },
          ],
          can_organize: true,
          can_rescrape: true,
        }),
        // 单集：7 天没入库标成失败，还没有整理记录
        torrent(9, "Show.S04E05.1080p.WEB-DL-HHWEB", {
          status: "failed",
          episode: 5,
          episode_end: 5,
          message: "7 天没入库",
          can_organize: true,
        }),
        // 洗版换掉的旧版本：两个按钮都没有
        torrent(10, "Show.S04E04.720p", {
          status: "replaced",
          files: [{ id: 34, name: "E04.mkv", status: "removed" }],
        }),
      ],
    };
    api.get.mockResolvedValue(detail);
    api.runs.mockResolvedValue({
      items: [
        {
          id: 21,
          subscription_id: 3,
          trigger: "schedule",
          started_at: "2026-10-21T12:05:00Z",
          status: "partial",
          summary: "推送了第 6 集，1 个推送失败",
          steps: [{ kind: "fail", text: "下载种子文件失败：HTTP 502" }],
          steps_truncated: false,
        },
      ],
      total: 1,
    });
    q("ms-detail-3")!.click();
    await vi.waitFor(() => expect(q("sub-detail-torrents")).not.toBeNull());

    const files = q("sub-torrent-files-8")!.textContent ?? "";
    expect(files).toContain("E01.mkv");
    expect(files).toContain("S04E01");
    expect(files).toContain("部分刮削");
    expect(files).toContain("2160p · HEVC · HDR Vivid");
    expect(files).toContain("豆瓣没取到");
    expect(files).toContain("目标已有同名文件");
    expect(files).toContain("正在自动重试");
    expect(q("sub-torrent-organize-8")).not.toBeNull();
    expect(q("sub-torrent-scrape-8")).not.toBeNull();
    expect(q("sub-torrent-organize-9")).not.toBeNull();
    expect(q("sub-torrent-scrape-9"), "还没有整理好的文件").toBeNull();
    expect(q("sub-torrent-organize-10")).toBeNull();
    expect(q("sub-torrent-scrape-10")).toBeNull();

    // 重新整理：提示结果，重新读详情与运行记录，列表重新读进度
    api.organizeTorrent.mockResolvedValue({ created: 1, done: 1, skipped: 0, failed: 0 });
    q("sub-torrent-organize-9")!.click();
    await vi.waitFor(() => expect(api.organizeTorrent).toHaveBeenCalledWith(3, 9));
    await vi.waitFor(() => expect(ui.success).toHaveBeenCalledWith("新入库 1 个，已在库里 1 个"));
    await vi.waitFor(() => expect(api.get).toHaveBeenCalledTimes(2));
    await vi.waitFor(() => expect(api.list).toHaveBeenCalledTimes(2));

    // 整理不了的原因写在提示里
    api.organizeTorrent.mockResolvedValue({
      created: 0,
      done: 0,
      skipped: 0,
      failed: 0,
      plan: { problem: "找不到文件，要设路径映射" },
    });
    q("sub-torrent-organize-8")!.click();
    await vi.waitFor(() => expect(ui.warning).toHaveBeenCalledWith("找不到文件，要设路径映射"));

    // 重新刮削：先确认，取消就不发
    ui.confirm.mockRejectedValueOnce("cancel");
    q("sub-torrent-scrape-8")!.click();
    await flush();
    expect(api.rescrapeTorrent).not.toHaveBeenCalled();
    ui.confirm.mockResolvedValue("confirm");
    api.rescrapeTorrent.mockResolvedValue({ records: 3, written: 4 });
    q("sub-torrent-scrape-8")!.click();
    await vi.waitFor(() => expect(api.rescrapeTorrent).toHaveBeenCalledWith(3, 8));
    expect(ui.confirm.mock.calls.at(-1)![0]).toContain("这部剧在媒体库里整理好的每一集");
    await vi.waitFor(() =>
      expect(ui.success).toHaveBeenCalledWith("刮削了 3 条记录，写了 4 个文件"),
    );

    // 出错时写明原因
    api.organizeTorrent.mockRejectedValue(new Error("整理入库没有启动"));
    q("sub-torrent-organize-9")!.click();
    await vi.waitFor(() => expect(ui.error).toHaveBeenCalledWith("整理入库没有启动"));

    // 上次部分推送失败：按钮写成「重新搜索」，并写明会再推一次
    expect(q("sub-run-failed-tip")).not.toBeNull();
    expect(q("sub-search-now")!.textContent).toContain("重新搜索");
    api.search.mockResolvedValue({ message: "推送了 1 个" });
    q("sub-search-now")!.click();
    await vi.waitFor(() => expect(api.search).toHaveBeenCalledWith(3));
    await vi.waitFor(() => expect(ui.success).toHaveBeenCalledWith("推送了 1 个"));
  });

  it("详情：不要这个种子，写原因、可以顺手从下载器删掉（再确认一次）；认领的种子没有这一项", async () => {
    await mountPage({ subs: [follow] });
    const torrent = (id: number, extra: Record<string, unknown>) => ({
      id,
      subscription_id: 3,
      site_name: "hdsky",
      torrent_id: String(id),
      info_hash: `h${id}`,
      title: `Show.S04E0${id}.1080p.WEB-DL-HHWEB`,
      subtitle: "",
      score: 5000,
      episode: id,
      episode_end: id,
      complete: false,
      size_bytes: 1,
      downloader_id: 1,
      has_hr: false,
      adopted: false,
      status: "downloading",
      message: "",
      created_at: "2026-10-20T10:00:00Z",
      files: [],
      ...extra,
    });
    api.get.mockResolvedValue({
      ...follow,
      progress: { ...follow.progress, episodes: [] },
      torrent_list: [torrent(5, {}), torrent(6, { adopted: true, site_name: "" })],
    });
    q("ms-detail-3")!.click();
    await vi.waitFor(() => expect(q("sub-detail-torrents")).not.toBeNull());
    expect(q("sub-torrent-block-6"), "下载器里认领的不是站点上的种子").toBeNull();
    q("sub-torrent-block-5")!.click();
    await vi.waitFor(() => expect(q("block-dialog")).not.toBeNull());
    await vi.waitFor(() =>
      expect(document.body.textContent).toContain("同时从下载器 qb 删掉这个种子"),
    );
    expect(q("block-scope")!.textContent).toContain("只对「现在就出发 (2023) 第 4 季」生效");
    expect(q("block-scope")!.textContent).toContain("这几集重新找资源");
    fill("block-reason", "假种");
    q("block-exclude-group")!.click();
    q("block-delete")!.click();
    await vi.waitFor(() => expect(q("block-delete-files")).not.toBeNull());
    q("block-delete-files")!.click();
    api.blockTorrent.mockResolvedValue({ blocks: [{ id: 41 }], excluded_group: "HHWEB" });
    ui.confirm.mockResolvedValue("confirm");
    dlt.batchAction.mockResolvedValue({ success_count: 1, failed_count: 0 });
    q("block-confirm")!.click();
    await vi.waitFor(() =>
      expect(api.blockTorrent).toHaveBeenCalledWith(3, 5, { reason: "假种", exclude_group: true }),
    );
    await vi.waitFor(() =>
      expect(ui.success).toHaveBeenCalledWith("已拉黑，制作组 HHWEB 也加进了标题排除词"),
    );
    await vi.waitFor(() => expect(dlt.batchAction).toHaveBeenCalledTimes(1));
    expect(ui.confirm.mock.calls.at(-1)![0]).toContain("并删除已下载到磁盘上的文件");
    expect(dlt.batchAction).toHaveBeenCalledWith({
      action: "delete_with_files",
      targets: [{ downloader_id: 1, task_id: "h5" }],
    });
    await vi.waitFor(() => expect(ui.success).toHaveBeenCalledWith("已从下载器删掉这个种子"));
    await vi.waitFor(() => expect(api.get).toHaveBeenCalledTimes(2));
    // 拉黑的种子面板跟着重读
    await vi.waitFor(() => expect(api.blocks).toHaveBeenCalledTimes(2));

    // 删种时取消：拉黑照样算，不发删除
    q("sub-torrent-block-5")!.click();
    await vi.waitFor(() => expect(q("block-delete")).not.toBeNull());
    q("block-delete")!.click();
    ui.confirm.mockRejectedValueOnce("cancel");
    q("block-confirm")!.click();
    await vi.waitFor(() => expect(api.blockTorrent).toHaveBeenCalledTimes(2));
    await flush();
    expect(dlt.batchAction).toHaveBeenCalledTimes(1);
  });

  it("详情：拉黑了的种子标「已拉黑」，没有「不要这个种子」", async () => {
    await mountPage({ subs: [follow] });
    api.get.mockResolvedValue({
      ...follow,
      progress: { ...follow.progress, episodes: [] },
      torrent_list: [
        {
          id: 7,
          subscription_id: 3,
          site_name: "hdsky",
          torrent_id: "7",
          info_hash: "h7",
          title: "Show.S04E07.1080p",
          subtitle: "",
          score: 1,
          episode: 7,
          episode_end: 7,
          complete: false,
          size_bytes: 1,
          downloader_id: 1,
          has_hr: false,
          adopted: false,
          status: "failed",
          message: "不要这个种子：假种",
          created_at: "2026-10-20T10:00:00Z",
          files: [],
          blocked: true,
        },
      ],
    });
    q("ms-detail-3")!.click();
    await vi.waitFor(() => expect(q("sub-detail-torrents")).not.toBeNull());
    expect(q("sub-detail-torrents")!.textContent).toContain("已拉黑");
    expect(q("sub-torrent-block-7")).toBeNull();
    expect(
      q("sub-torrent-organize-7"),
      "拉黑了的不给重新整理（服务端 can_organize 为假）",
    ).toBeNull();
  });

  it("拉黑的种子：写作用于哪个条目与原因，移出以后重读", async () => {
    api.blocks.mockResolvedValue({
      items: [
        {
          id: 11,
          site_name: "hdsky",
          torrent_id: "12",
          media_type: "tv",
          tmdb_id: 231620,
          season: 2,
          media_title: "长夜将尽 第 2 季",
          title: "Chang.Ye.S02E08.2160p",
          reason: "音画不同步",
          created_at: "2026-11-03T08:00:00Z",
        },
        {
          id: 12,
          site_name: "ourbits",
          torrent_id: "7",
          media_type: "",
          tmdb_id: 0,
          season: 0,
          media_title: "",
          title: "Fake.Show",
          reason: "",
          created_at: "2026-11-03T08:00:00Z",
        },
      ],
    });
    await mountPage();
    await vi.waitFor(() => expect(q("ms-blocks")).not.toBeNull());
    const text = q("ms-blocks")!.textContent ?? "";
    expect(text).toContain("Chang.Ye.S02E08.2160p");
    expect(text).toContain("hdsky · 12");
    expect(text).toContain("长夜将尽 第 2 季");
    expect(text).toContain("所有条目");
    expect(text).toContain("音画不同步");
    expect(text).toContain("没写");
    api.removeBlock.mockResolvedValue({ ok: true });
    api.blocks.mockResolvedValue({ items: [] });
    q("ms-block-del-11")!.click();
    await vi.waitFor(() => expect(api.removeBlock).toHaveBeenCalledWith(11));
    await vi.waitFor(() => expect(q("ms-blocks-state")).not.toBeNull());
    expect(ui.success).toHaveBeenCalledWith("已移出黑名单");
  });

  it("详情：暂停的订阅没有立即搜索；上次成功时写「立即搜索」", async () => {
    await mountPage({ subs: [follow, tv] });
    api.get.mockResolvedValue({ ...tv, status: "paused", torrent_list: [] });
    q("ms-detail-2")!.click();
    await vi.waitFor(() => expect(q("sub-detail-name")).not.toBeNull());
    expect(q("sub-search-now")).toBeNull();
    view?.unmount();
    view = null;
    document.body.innerHTML = "";
    await mountPage({ subs: [follow] });
    api.get.mockResolvedValue({
      ...follow,
      progress: { ...follow.progress, episodes: [] },
      torrent_list: [],
    });
    api.runs.mockResolvedValue({
      items: [
        {
          id: 1,
          subscription_id: 3,
          trigger: "schedule",
          started_at: "2026-10-21T12:05:00Z",
          status: "ok",
          summary: "没有新的",
          steps: [],
          steps_truncated: false,
        },
      ],
      total: 1,
    });
    q("ms-detail-3")!.click();
    await vi.waitFor(() => expect(q("sub-search-now")).not.toBeNull());
    expect(q("sub-search-now")!.textContent).toContain("立即搜索");
    expect(q("sub-run-failed-tip")).toBeNull();
  });

  it("设置：只发接口认的字段", async () => {
    await mountPage();
    api.saveSettings.mockResolvedValue({ ...settings, enabled: true });
    (q("ms-enabled")!.querySelector("input") ?? q("ms-enabled"))!.click();
    await flush();
    q("ms-save-settings")!.click();
    await vi.waitFor(() => expect(api.saveSettings).toHaveBeenCalledTimes(1));
    expect(api.saveSettings.mock.calls[0]![0]).toEqual({ ...settings, enabled: true });
    expect(ui.success).toHaveBeenCalledWith("已保存订阅设置");
  });

  it("设置：每天推送今天的更新，打开以后才有时刻与通道", async () => {
    await mountPage();
    expect(q("ms-today-time"), "没开时不显示").toBeNull();
    (q("ms-today")!.querySelector("input") ?? q("ms-today"))!.click();
    await vi.waitFor(() => expect(q("ms-today-time")).not.toBeNull());
    expect(q("ms-today-channels")).not.toBeNull();
    api.saveSettings.mockResolvedValue({ ...settings, today_enabled: true });
    q("ms-save-settings")!.click();
    await vi.waitFor(() => expect(api.saveSettings).toHaveBeenCalledTimes(1));
    expect(api.saveSettings.mock.calls[0]![0]).toEqual({ ...settings, today_enabled: true });
  });

  it("设置：下载时按条目建子目录，打开以后才有子目录名", async () => {
    await mountPage();
    expect(q("ms-subdir-template"), "没开时不显示").toBeNull();
    (q("ms-subdir")!.querySelector("input") ?? q("ms-subdir"))!.click();
    await vi.waitFor(() => expect(q("ms-subdir-template")).not.toBeNull());
    const input = (q("ms-subdir-template")!.querySelector("input") ??
      q("ms-subdir-template")) as HTMLInputElement;
    expect(input.value).toBe("{title} ({year})");
    input.value = "{original_title} [{tmdb_id}]";
    input.dispatchEvent(new Event("input"));
    api.saveSettings.mockResolvedValue({ ...settings, subdir_enabled: true });
    q("ms-save-settings")!.click();
    await vi.waitFor(() => expect(api.saveSettings).toHaveBeenCalledTimes(1));
    expect(api.saveSettings.mock.calls[0]![0]).toEqual({
      ...settings,
      subdir_enabled: true,
      subdir_template: "{original_title} [{tmdb_id}]",
    });
  });

  it("设置：下载前让 AI 复核，打开以后才选范围（默认只复核按名字对上的）", async () => {
    await mountPage();
    expect(q("ms-ai-review-scope"), "没开时不显示").toBeNull();
    (q("ms-ai-review")!.querySelector("input") ?? q("ms-ai-review"))!.click();
    await vi.waitFor(() => expect(q("ms-ai-review-scope")).not.toBeNull());
    expect(q("ms-ai-review-scope")!.textContent).toContain("只复核按名字对上的");
    api.saveSettings.mockResolvedValue({ ...settings, ai_review_enabled: true });
    q("ms-save-settings")!.click();
    await vi.waitFor(() => expect(api.saveSettings).toHaveBeenCalledTimes(1));
    expect(api.saveSettings.mock.calls[0]![0]).toEqual({ ...settings, ai_review_enabled: true });
  });

  it("设置：读到的 AI 复核范围照样显示", async () => {
    api.settings.mockResolvedValue({
      ...settings,
      ai_review_enabled: true,
      ai_review_scope: "all",
    });
    await mountPage({ keepSettings: true });
    expect(q("ms-ai-review-scope")!.textContent).toContain("全部");
    expect(q("ms-ai-review-link")!.getAttribute("href"), "说明里链到 AI 助手设置").toBe(
      "/assistant/settings",
    );
  });

  it("设置：读到的今日更新照样显示、照样存回去", async () => {
    api.settings.mockResolvedValue({
      ...settings,
      today_enabled: true,
      today_time: "21:15",
      today_channels: [2],
    });
    await mountPage({ keepSettings: true });
    expect(q("ms-today-time")!.textContent).toContain("21:15");
    expect(q("ms-today-channels")!.textContent).toContain("TG");
    api.saveSettings.mockResolvedValue({ ...settings, today_enabled: true });
    q("ms-save-settings")!.click();
    await vi.waitFor(() => expect(api.saveSettings).toHaveBeenCalledTimes(1));
    expect(api.saveSettings.mock.calls[0]![0]).toEqual({
      ...settings,
      today_enabled: true,
      today_time: "21:15",
      today_channels: [2],
    });
  });

  it("设置：版本锁等满几天改用别的版本，默认 0 是一直等；改了以后随设置一起保存", async () => {
    await mountPage();
    const field = q("ms-unlock-after-days")!;
    const input = (field.querySelector("input") ?? field) as HTMLInputElement;
    expect(input.value).toBe("0");
    const item = field.closest(".el-form-item") as HTMLElement;
    expect(item.textContent).toContain("这一集换别的版本");
    expect(item.textContent).toContain("0 是一直等");
    input.value = "7";
    input.dispatchEvent(new Event("input", { bubbles: true }));
    input.dispatchEvent(new Event("change", { bubbles: true }));
    api.saveSettings.mockResolvedValue({ ...settings, unlock_after_days: 7 });
    q("ms-save-settings")!.click();
    await vi.waitFor(() => expect(api.saveSettings).toHaveBeenCalledTimes(1));
    expect(api.saveSettings.mock.calls[0]![0]).toEqual({ ...settings, unlock_after_days: 7 });
  });

  it("设置：读到的等满几天照样显示", async () => {
    api.settings.mockResolvedValue({ ...settings, unlock_after_days: 5 });
    await mountPage({ keepSettings: true });
    const field = q("ms-unlock-after-days")!;
    expect((field.querySelector("input") ?? field) as HTMLInputElement).toHaveProperty(
      "value",
      "5",
    );
  });

  it("设置没读到时不能保存，避免用默认值盖掉真正的设置", async () => {
    await mountPage({ settingsFail: true });
    expect(document.body.textContent).toContain("设置没读到");
    const save = q("ms-save-settings") as HTMLButtonElement;
    expect(save.disabled).toBe(true);
    save.click();
    await flush();
    expect(api.saveSettings).not.toHaveBeenCalled();
  });

  it("质量档案：添加只发输入字段", async () => {
    await mountPage();
    expect(q("ms-profiles")!.textContent).toContain("2160p · HDR优先");
    api.createProfile.mockResolvedValue({ ...profile, id: 4, name: "原盘" });
    const add = [...document.querySelectorAll<HTMLButtonElement>("button")].filter((b) =>
      (b.textContent ?? "").includes("添加"),
    );
    add[0]!.click();
    await vi.waitFor(() => expect(q("profile-dialog")).not.toBeNull());
    fill("qp-name", "原盘");
    await flush();
    q("qp-save")!.click();
    await vi.waitFor(() => expect(api.createProfile).toHaveBeenCalledTimes(1));
    expect(api.createProfile.mock.calls[0]![0]).toEqual({
      name: "原盘",
      resolutions: [],
      sources: [],
      codecs: [],
      remux: "",
      hdr: "",
      chinese_subs: "",
      free: "",
      dolby_vision: "",
      groups: [],
      min_size_gb: 0,
      max_size_gb: 0,
      min_seeders: 0,
      exclude_hr: false,
    });
  });

  it("质量档案的杜比视界：列表写明不要 P5，修改时原样带回去", async () => {
    await mountPage({ profiles: [{ ...profile, dolby_vision: "no_p5" }] });
    expect(q("ms-profiles")!.textContent).toContain("2160p · HDR优先 · 不要 P5 杜比视界");
    api.updateProfile.mockResolvedValue({ ...profile, dolby_vision: "no_p5" });
    q("ms-profile-edit-3")!.click();
    await vi.waitFor(() => expect(q("profile-dialog")).not.toBeNull());
    expect(q("profile-dialog")!.textContent).toContain("P5 只有杜比视界、没有 HDR10");
    q("qp-save")!.click();
    await vi.waitFor(() => expect(api.updateProfile).toHaveBeenCalledTimes(1));
    expect(api.updateProfile.mock.calls[0]![1]).toMatchObject({ dolby_vision: "no_p5" });
  });

  it("豆瓣想看：异常写明原因，立即拉取写明建了几个订阅，条目列表", async () => {
    await mountPage();
    const table = q("ms-douban")!.textContent ?? "";
    expect(table).toContain("异常");
    expect(table).toContain("豆瓣返回 HTTP 503");
    expect(table).toContain("2 个 · 1 个没找到条目");
    api.fetchDouban.mockResolvedValue({ created: 2 });
    q("ms-douban-fetch-5")!.click();
    await vi.waitFor(() => expect(ui.success).toHaveBeenCalledWith("建了 2 个订阅"));
    api.doubanItems.mockResolvedValue([
      {
        id: 1,
        source_id: 5,
        douban_id: "1",
        title: "沙丘2",
        year: 2024,
        media_type: "movie",
        tmdb_id: 1,
        subscription_id: 1,
        status: "subscribed",
        created_at: "",
      },
      {
        id: 3,
        source_id: 5,
        douban_id: "3",
        title: "奥本海默",
        year: 2023,
        media_type: "movie",
        tmdb_id: 872585,
        subscription_id: 0,
        status: "removed",
        created_at: "",
      },
      {
        id: 2,
        source_id: 5,
        douban_id: "2",
        title: "不存在的电影",
        year: 0,
        media_type: "",
        tmdb_id: 0,
        subscription_id: 0,
        status: "unmatched",
        created_at: "",
      },
    ]);
    q("ms-douban-items-5")!.click();
    await vi.waitFor(() => expect(q("douban-items")!.textContent).toContain("没找到条目"));
    expect(q("douban-items")!.textContent).toContain("沙丘2 (2024)");
    expect(q("douban-items")!.textContent).toContain("订阅已删除");
  });

  it("追剧设置说明缺集提醒和缺少日期时的搜索方式", async () => {
    await mountPage({ subs: [follow] });
    expect(document.body.textContent).toContain("连续缺集 14 天");
    q("ms-edit-3")!.click();
    await vi.waitFor(() => expect(q("subscribe-dialog")).not.toBeNull());
    expect(q("subscribe-dialog")!.textContent).toContain("没有播出日期");
    expect(q("subscribe-dialog")!.textContent).toContain("发布预测");
  });

  it("追剧：列表画每一集的格子，写明定时与版本锁", async () => {
    await mountPage({ subs: [follow, movie] });
    const strip = q("ms-strip-3")!;
    expect(strip.querySelectorAll(".ms-strip__cell")).toHaveLength(6);
    expect(strip.querySelector(".ms-strip__cell--waiting_version")).not.toBeNull();
    expect(q("ms-strip-1"), "电影没有格子").toBeNull();
    const table = q("ms-table")!.textContent ?? "";
    expect(table).toContain("已入库 2/6 · 下载中 1 · 缺 2（等版本 1） · 1 集还没播");
    expect(q("ms-follow-3")!.textContent).toContain(
      "按播出时间（20:00 播出，2 小时后开始搜） · 版本锁 HHWEB 1080p",
    );
    expect(q("ms-follow-1"), "电影没有追剧的设置").toBeNull();
  });

  it("追剧详情：点一集跳过、换版本；集号规则；运行记录", async () => {
    await mountPage({ subs: [follow] });
    api.get.mockResolvedValue({
      ...follow,
      progress: {
        ...follow.progress,
        episodes: [
          {
            number: 1,
            name: "第1期上",
            air_date: "2026-10-01",
            state: "library",
            source: "subscription",
            version: "HHWEB 1080p",
          },
          { number: 4, name: "第2期下", air_date: "2026-10-08", state: "missing" },
          { number: 5, name: "第3期上", air_date: "2026-10-15", state: "waiting_version" },
        ],
      },
      torrent_list: [],
      forecast: [{ day_index: 0, from_minutes: 40, to_minutes: 70, samples: 4, probe_minutes: 10 }],
    });
    api.episodeRules.mockResolvedValue([
      {
        id: 1,
        subscription_id: 3,
        group: "PTerWEB",
        mode: "period_part",
        offset: 0,
        source: "manual",
        note: "",
        created_at: "",
        updated_at: "",
      },
    ]);
    const run = (id: number, summary: string) => ({
      id,
      subscription_id: 3,
      trigger: "schedule",
      started_at: "2026-10-21T12:05:00Z",
      status: "ok",
      summary,
      steps: [
        { kind: "search", text: "在 2 个站点搜到 5 个" },
        { kind: "reject", text: "Natural.High.S04E05.2160p：不是锁住的版本" },
      ],
      steps_truncated: false,
    });
    api.runs
      .mockResolvedValueOnce({ items: [run(11, "推送了第 3 集")], total: 21 })
      .mockResolvedValueOnce({ items: [run(10, "没有新的")], total: 21 });
    q("ms-detail-3")!.click();
    await vi.waitFor(() => expect(q("sub-ep-5")).not.toBeNull());
    expect(q("sub-detail-follow")!.textContent).toContain("版本锁 HHWEB 1080p");
    expect(q("sub-detail-follow")!.textContent).toContain("追完以后追下一季");
    expect(q("sub-detail-forecast-0")!.textContent).toContain(
      "前几集一般在播出后 40 分钟到 1 小时 10 分钟出现（4 集），那段时间每 10 分钟搜一次",
    );

    // 在等锁住的版本的那一集：可以跳过，也可以换版本
    q("sub-ep-5")!.click();
    await flush();
    expect(q("sub-ep-detail")!.textContent).toContain("等版本");
    api.unlockEpisode.mockResolvedValue([]);
    q("sub-ep-unlock")!.click();
    await vi.waitFor(() => expect(api.unlockEpisode).toHaveBeenCalledWith(3, 5, true));
    await vi.waitFor(() =>
      expect(ui.success).toHaveBeenCalledWith("第 5 集不再受版本锁限制，会尽快搜一次"),
    );
    // 列表重新读进度
    await vi.waitFor(() => expect(api.list).toHaveBeenCalledTimes(2));
    q("sub-ep-4")!.click();
    await flush();
    api.skipEpisode.mockResolvedValue([]);
    q("sub-ep-skip")!.click();
    await vi.waitFor(() => expect(api.skipEpisode).toHaveBeenCalledWith(3, 4, true));
    // 已入库的那一集不能跳过
    q("sub-ep-1")!.click();
    await flush();
    expect(q("sub-ep-skip")).toBeNull();
    expect(q("sub-ep-detail")!.textContent).toContain("版本 HHWEB 1080p");

    // 集号规则：删一条、加一条
    await vi.waitFor(() => expect(q("sub-detail-rules")!.textContent).toContain("PTerWEB"));
    expect(q("sub-detail-rules")!.textContent).toContain("按第几期与上下");
    api.deleteEpisodeRule.mockResolvedValue([]);
    q("sub-rule-del-1")!.click();
    await vi.waitFor(() => expect(api.deleteEpisodeRule).toHaveBeenCalledWith(3, "PTerWEB"));
    fill("sub-rule-group", " XX ");
    fill("sub-rule-note", "第几期分上下");
    await flush();
    api.saveEpisodeRule.mockResolvedValue([]);
    q("sub-rule-save")!.click();
    await vi.waitFor(() =>
      expect(api.saveEpisodeRule).toHaveBeenCalledWith(3, {
        group: "XX",
        mode: "period_part",
        offset: 0,
        cross_season: false,
        note: "第几期分上下",
      }),
    );
    expect(q("sub-rule-cross"), "不是集号偏移时没有跨季").toBeNull();
    // 集号偏移（追第 4 季）：可以勾跨季接着编号
    (
      q("sub-rule-mode")!.querySelector<HTMLElement>(".el-select__wrapper") ?? q("sub-rule-mode")!
    ).click();
    await flush();
    const offsetItem = [
      ...document.querySelectorAll<HTMLElement>(".el-select-dropdown__item"),
    ].find((el) => el.textContent?.trim() === "集号偏移");
    expect(offsetItem).toBeTruthy();
    offsetItem!.click();
    await flush();
    expect(q("sub-detail-rules")!.textContent).toContain(
      "跨季接着编号：有的组把这一季接着前面的季往下编",
    );
    const offsetInput = q("sub-rule-offset")!.querySelector("input")!;
    offsetInput.value = "-170";
    offsetInput.dispatchEvent(new Event("input"));
    offsetInput.dispatchEvent(new Event("change"));
    q("sub-rule-cross")!.querySelector("input")!.click();
    fill("sub-rule-group", "GRP");
    await flush();
    q("sub-rule-save")!.click();
    await vi.waitFor(() =>
      expect(api.saveEpisodeRule).toHaveBeenLastCalledWith(3, {
        group: "GRP",
        mode: "offset",
        offset: -170,
        cross_season: true,
        note: "",
      }),
    );

    // 运行记录：点开看经过，再看后面的
    expect(q("sub-detail-runs")!.textContent).toContain("推送了第 3 集");
    expect(q("sub-detail-runs")!.textContent).not.toContain("不是锁住的版本");
    q("sub-run-11")!.click();
    await flush();
    expect(q("sub-detail-runs")!.textContent).toContain("不是锁住的版本");
    expect(q("sub-runs-more")!.textContent).toContain("再看 20 条");
    q("sub-runs-more")!.click();
    await vi.waitFor(() => expect(api.runs).toHaveBeenLastCalledWith(3, { limit: 20, offset: 1 }));
    await vi.waitFor(() => expect(q("sub-detail-runs")!.textContent).toContain("没有新的"));
  });

  it("选了剧集组的追剧：集号偏移没有跨季接着编号的勾选项", async () => {
    await mountPage({ subs: [follow] });
    api.get.mockResolvedValue({
      ...follow,
      episode_group_id: "5b11ba820e0a265a53000ce9",
      progress: { ...follow.progress, episodes: [] },
      torrent_list: [],
    });
    api.episodeRules.mockResolvedValue([]);
    api.runs.mockResolvedValue({ items: [], total: 0 });
    q("ms-detail-3")!.click();
    await vi.waitFor(() => expect(q("sub-detail-rules")).not.toBeNull());
    (
      q("sub-rule-mode")!.querySelector<HTMLElement>(".el-select__wrapper") ?? q("sub-rule-mode")!
    ).click();
    await flush();
    [...document.querySelectorAll<HTMLElement>(".el-select-dropdown__item")]
      .find((el) => el.textContent?.trim() === "集号偏移")!
      .click();
    await flush();
    expect(q("sub-rule-offset")).not.toBeNull();
    expect(q("sub-rule-cross")).toBeNull();
    expect(q("sub-detail-rules")!.textContent).not.toContain("跨季接着编号：");
    const offsetInput = q("sub-rule-offset")!.querySelector("input")!;
    offsetInput.value = "-1";
    offsetInput.dispatchEvent(new Event("input"));
    offsetInput.dispatchEvent(new Event("change"));
    fill("sub-rule-group", "GRP");
    await flush();
    api.saveEpisodeRule.mockResolvedValue([]);
    q("sub-rule-save")!.click();
    await vi.waitFor(() =>
      expect(api.saveEpisodeRule).toHaveBeenCalledWith(3, {
        group: "GRP",
        mode: "offset",
        offset: -1,
        cross_season: false,
        note: "",
      }),
    );
  });

  it("修改追剧：只发接口认的字段；清掉锁住的版本", async () => {
    await mountPage({ subs: [follow] });
    api.update.mockResolvedValue(follow);
    q("ms-edit-3")!.click();
    await vi.waitFor(() => expect(q("subscribe-dialog")).not.toBeNull());
    await vi.waitFor(() => expect(organize.libraries).toHaveBeenCalled());
    expect(q("sd-locked")!.textContent).toContain("HHWEB 1080p");
    expect(q("sd-lock-edit")!.textContent).toContain("改成");
    expect(q("subscribe-dialog")!.textContent).toContain("原来的制作组不更新了");
    // 还没搜过：没有可点的版本，提示里不说「点上面搜到的版本」，写明搜索一次以后才有
    expect(q("sd-seen-versions")).toBeNull();
    expect(q("sd-lock-tip")!.textContent).not.toContain("点上面搜到的版本");
    expect(q("sd-lock-tip")!.textContent).toContain("立即搜索");
    expect(q("sd-lock-cleared")).toBeNull();
    q("sd-clear-lock")!.click();
    await flush();
    // 清空以后写明保存后会怎样：已入库的集不动，也不再按它们定锁
    expect(q("sd-lock-cleared")!.textContent).toContain("下一个下载成功的版本成为新的锁");
    expect(q("sd-lock-cleared")!.textContent).toContain("已入库的集不动");
    q("sd-save")!.click();
    await vi.waitFor(() => expect(api.update).toHaveBeenCalledTimes(1));
    expect(api.update.mock.calls[0]).toEqual([
      3,
      {
        profile_id: 0,
        sites: [],
        downloader_id: 0,
        category: "",
        tags: "",
        save_path: "",
        upgrade: false,
        include_keywords: "",
        exclude_keywords: "",
        schedule: {
          kind: "airtime",
          at: "20:00",
          air_delay_hours: 0,
          air_retry_hours: 0,
          air_window_days: 0,
        },
        lock_version: true,
        follow_next_season: true,
        // 没改媒体库时不带 library_id（服务器不带就不改）：订阅选的库后来停用了也照样能保存
        start_episode: 0,
        lock_group: "",
        lock_resolution: "",
      },
    ]);
    expect(ui.success).toHaveBeenCalledWith("已保存追剧");
  });

  it("修改追剧：点最近一次搜索找到的版本改锁，只发改了的锁", async () => {
    const seen = {
      ...follow,
      seen_versions: {
        at: new Date(Date.now() - 2 * 3600 * 1000).toISOString(),
        versions: [
          { group: "MWeb", resolution: "2160p", episodes: [4, 5], sites: ["mteam"] },
          { group: "ADWeb", resolution: "1080p", episodes: [4], sites: ["hdsky", "mteam"] },
        ],
      },
    };
    await mountPage({ subs: [seen] });
    api.update.mockResolvedValue(seen);
    q("ms-edit-3")!.click();
    await vi.waitFor(() => expect(q("sd-seen-versions")).not.toBeNull());
    await vi.waitFor(() => expect(organize.libraries).toHaveBeenCalled());
    expect(q("sd-seen-versions")!.textContent).toContain("2小时前");
    expect(q("sd-seen-0")!.textContent).toContain("MWeb 2160p");
    expect(q("sd-seen-0")!.textContent).toContain("第 4、5 集");
    expect(q("sd-seen-1")!.getAttribute("title")).toBe("hdsky、mteam");
    expect(q("sd-lock-tip")!.textContent).toContain("点上面搜到的版本");
    expect(q("sd-seen-none")).toBeNull();
    q("sd-seen-0")!.click();
    await flush();
    expect(q("sd-lock-cleared")).toBeNull();
    q("sd-save")!.click();
    await vi.waitFor(() => expect(api.update).toHaveBeenCalledTimes(1));
    expect(api.update.mock.calls[0]![1]).toMatchObject({
      lock_group: "MWeb",
      lock_resolution: "2160p",
    });
  });

  it("修改追剧：最近一次搜索没有找到能补上缺集的版本时写明", async () => {
    const none = {
      ...follow,
      seen_versions: { at: new Date(Date.now() - 2 * 3600 * 1000).toISOString(), versions: [] },
    };
    await mountPage({ subs: [none] });
    q("ms-edit-3")!.click();
    await vi.waitFor(() => expect(q("sd-seen-none")).not.toBeNull());
    expect(q("sd-seen-none")!.textContent).toContain("最近一次搜索（2小时前）没有找到");
    expect(q("sd-seen-versions")).toBeNull();
    expect(q("sd-lock-tip")!.textContent).not.toContain("点上面搜到的版本");
    expect(q("sd-lock-tip")!.textContent).not.toContain("立即搜索");
  });

  it("修改追剧：没改锁时不发锁的字段", async () => {
    await mountPage({ subs: [follow] });
    api.update.mockResolvedValue(follow);
    q("ms-edit-3")!.click();
    await vi.waitFor(() => expect(q("subscribe-dialog")).not.toBeNull());
    await vi.waitFor(() => expect(organize.libraries).toHaveBeenCalled());
    expect(q("sd-seen-versions")).toBeNull();
    q("sd-save")!.click();
    await vi.waitFor(() => expect(api.update).toHaveBeenCalledTimes(1));
    expect(api.update.mock.calls[0]![1]).not.toHaveProperty("lock_group");
    expect(api.update.mock.calls[0]![1]).not.toHaveProperty("lock_resolution");
  });

  it("修改追剧：每周没选星期几时不保存", async () => {
    await mountPage({ subs: [{ ...follow, schedule: { kind: "weekly", at: "21:00", days: [] } }] });
    q("ms-edit-3")!.click();
    await vi.waitFor(() => expect(q("sd-weekdays")).not.toBeNull());
    q("sd-save")!.click();
    await flush();
    expect(ui.warning).toHaveBeenCalledWith("选一下星期几");
    expect(api.update).not.toHaveBeenCalled();
    (q("sd-weekdays")!.querySelectorAll("input")[6] as HTMLInputElement).click();
    await flush();
    api.update.mockResolvedValue(follow);
    q("sd-save")!.click();
    await vi.waitFor(() => expect(api.update).toHaveBeenCalledTimes(1));
    expect(api.update.mock.calls[0]![1].schedule).toEqual({
      kind: "weekly",
      at: "21:00",
      days: [6],
    });
  });

  it("读不到时写明原因", async () => {
    await mountPage({ listFail: true });
    expect(q("ms-state")!.textContent).toContain("读取订阅失败");
  });

  it("页面开着时每分钟静默刷新列表；切到别的标签页、开着弹窗时不刷", async () => {
    vi.useFakeTimers({ toFake: ["setInterval", "clearInterval"] });
    try {
      await mountPage();
      const n = api.list.mock.calls.length;
      await vi.advanceTimersByTimeAsync(60_000);
      expect(api.list.mock.calls.length, "一分钟刷新一次").toBe(n + 1);

      Object.defineProperty(document, "hidden", { configurable: true, get: () => true });
      try {
        await vi.advanceTimersByTimeAsync(60_000);
        expect(api.list.mock.calls.length, "切走了不刷").toBe(n + 1);
      } finally {
        delete (document as unknown as { hidden?: boolean }).hidden;
      }

      api.get.mockResolvedValue({
        ...tv,
        progress: { ...tv.progress, episodes: [] },
        torrent_list: [],
      });
      q("ms-detail-2")!.click();
      await vi.advanceTimersByTimeAsync(60_000);
      expect(api.list.mock.calls.length, "开着详情不刷").toBe(n + 1);
    } finally {
      vi.useRealTimers();
    }
  });
});
