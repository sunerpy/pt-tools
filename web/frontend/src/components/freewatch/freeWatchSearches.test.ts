// @vitest-environment happy-dom
/*
 * 钉子：按搜索登记等免费（#935 P3）。
 * 列表：条件、登记到、运行与上次结果，出错标红；开关、立即运行发对的请求；删除的勾选框默认不勾；试运行按存着的条件；
 * 手机是行卡；没有订阅、读不到时写明原因。
 * 编辑弹窗：带进来的条件（站点、关键词、分区、分类）；关键词和本地匹配至少填一个；换站点清掉分区与分类；
 * 试运行发还没保存的表单、列出去向与原因、改了条件提示过期；保存的请求体只有表单字段、只带这个站点还生效的分类筛选。
 */
import { afterEach, describe, expect, it, vi } from "vitest";
import { defineComponent, h, ref } from "vue";

import type {
  FreeWatchSearch,
  FreeWatchSearchInput,
  FreeWatchSearchRun,
  SiteCategoriesConfig,
} from "@/api";
import { buttonByText, mountView, type MountedView } from "@/test-mount";

const search = vi.hoisted(() => ({
  list: vi.fn(),
  create: vi.fn(),
  update: vi.fn(),
  remove: vi.fn(),
  preview: vi.fn(),
  run: vi.fn(),
}));
const other = vi.hoisted(() => ({ sites: vi.fn(), downloaders: vi.fn(), categories: vi.fn() }));
const ui = vi.hoisted(() => ({ success: vi.fn(), error: vi.fn() }));

vi.mock("@/api", async (orig) => {
  const real = await orig<typeof import("@/api")>();
  return {
    ...real,
    freeWatchSearchApi: search,
    freeWatchApi: { ...real.freeWatchApi, sites: other.sites },
    downloadersApi: { list: other.downloaders },
    downloaderDirectoriesApi: { listAll: vi.fn(() => Promise.resolve({})) },
    siteCategoriesApi: { getAll: other.categories },
  };
});
vi.mock("element-plus", async (orig) => {
  const real = await orig<typeof import("element-plus")>();
  return { ...real, ElMessage: { ...real.ElMessage, success: ui.success, error: ui.error } };
});

const flush = () => new Promise((r) => setTimeout(r, 0));
const q = (id: string) => document.querySelector<HTMLElement>(`[data-testid=${id}]`);
const GIB = 1024 ** 3;

/** 表单字段（与后端 freewatch.SearchInput 加 site_filters 一致）：请求体多一个字段服务端就回 400 */
const INPUT_KEYS = [
  "name",
  "enabled",
  "site_name",
  "keyword",
  "section",
  "site_filters",
  "min_size_bytes",
  "max_size_bytes",
  "within_days",
  "match_type",
  "match_pattern",
  "match_field",
  "exclude_pattern",
  "work_key_pattern",
  "keep_policy",
  "max_per_run",
  "interval_minutes",
  "downloader_id",
  "save_path",
  "category",
  "tags",
  "days",
].sort();

const CONFIG: Record<string, SiteCategoriesConfig> = {
  hdtime: {
    site_id: "hdtime",
    site_name: "HDTime",
    categories: [
      {
        key: "cat",
        name: "类别",
        cross: true,
        options: [
          { value: 401, name: "电影" },
          { value: 402, name: "剧集" },
        ],
      },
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
    ],
  },
};

const DOWNLOADERS = [
  { id: 1, name: "备用", type: "qbittorrent", enabled: true, is_default: false },
  { id: 2, name: "家里的 qB", type: "qbittorrent", enabled: true, is_default: true },
];

function row(over: Partial<FreeWatchSearch> = {}): FreeWatchSearch {
  return {
    id: 5,
    name: "番号订阅",
    enabled: true,
    site_name: "hdtime",
    keyword: "FAKE",
    section: "",
    site_filters: { cat: ["401"] },
    min_size_bytes: 0,
    max_size_bytes: 20 * GIB + 123,
    within_days: 3,
    match_type: "regex",
    match_pattern: "^[A-Z]{2,6}-\\d{2,5}",
    match_field: "title",
    exclude_pattern: "VR",
    work_key_pattern: "(?P<key>[A-Z]{2,6}-?\\d{2,5})",
    keep_policy: "newest",
    max_per_run: 20,
    interval_minutes: 120,
    downloader_id: 1,
    save_path: "/data/watch",
    category: "",
    tags: "free-watch",
    days: 7,
    last_run_at: "2026-12-01T02:05:00Z",
    next_run_at: "2026-12-01T04:17:00Z",
    last_result: "搜到 50 条，本地对上 12 条，分成 8 个作品：新登记 3 条",
    failures: 0,
    last_error: "",
    watching: 2,
    pushed: 1,
    created_at: "2026-12-01T00:00:00Z",
    updated_at: "2026-12-01T02:05:00Z",
    ...over,
  };
}

const RUN: FreeWatchSearchRun = {
  dry_run: true,
  found: 3,
  matched: 2,
  groups: 2,
  created: 1,
  replaced: 1,
  hinted: 0,
  skipped: { work_pushed: 1 },
  items: [
    {
      torrent_id: "11",
      title: "FAKE-001 新的",
      size_bytes: 2 * GIB,
      discount: "FREE",
      free: true,
      work_key: "FAKE001",
      result: "replace",
      replaces_id: 8,
    },
    {
      torrent_id: "12",
      title: "FAKE-002",
      size_bytes: GIB,
      discount: "NONE",
      free: false,
      work_key: "FAKE002",
      result: "create",
    },
    {
      torrent_id: "13",
      title: "FAKE-003",
      size_bytes: GIB,
      discount: "NONE",
      free: false,
      work_key: "FAKE003",
      result: "skip",
      reason: "work_pushed",
      message: "同一作品推送过（#3，hdtime）",
    },
  ],
};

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

function options() {
  other.sites.mockResolvedValue({ sites: ["hdtime", "mteam"], max_days: 30, default_days: 7 });
  other.downloaders.mockResolvedValue(DOWNLOADERS);
  other.categories.mockResolvedValue(CONFIG);
}

let view: MountedView | null = null;
afterEach(() => {
  view?.unmount();
  view = null;
  vi.restoreAllMocks();
  vi.clearAllMocks();
});

/** 打开下拉框 id，点文字是 label 的选项 */
async function pick(id: string, label: string) {
  q(id)!.click();
  await flush();
  const opt = [...document.querySelectorAll<HTMLElement>(".el-select-dropdown__item")].find(
    (el) => el.textContent?.trim() === label,
  );
  if (!opt) throw new Error(`下拉框 ${id} 里没有「${label}」`);
  opt.click();
  await flush();
}

function inputOf(id: string): HTMLInputElement {
  const box = q(id)!;
  return (box.tagName === "INPUT" ? box : box.querySelector("input")) as HTMLInputElement;
}

async function type(id: string, value: string) {
  const input = inputOf(id);
  input.value = value;
  input.dispatchEvent(new Event("input", { bubbles: true }));
  input.dispatchEvent(new Event("change", { bubbles: true }));
  await flush();
}

/* ------------------------------------------------------------------ 列表 */

async function mountList(
  opts: { mobile?: boolean; items?: FreeWatchSearch[]; fail?: boolean; maxDays?: number } = {},
) {
  viewport(Boolean(opts.mobile));
  options();
  if (opts.fail) search.list.mockRejectedValue(new Error("读取搜索订阅失败"));
  else search.list.mockResolvedValue({ items: opts.items ?? [row()] });
  const show = vi.fn();
  const List = (await import("./FreeWatchSearchList.vue")).default;
  const Host = defineComponent({
    setup: () => () => h(List, { onShow: show, maxDays: opts.maxDays }),
  });
  view = mountView(Host);
  await vi.waitFor(() => expect(search.list).toHaveBeenCalled());
  await flush();
  await flush();
  return { show };
}

describe("搜索订阅列表（#935 P3）", () => {
  it("一行写条件、登记到、运行与上次结果；出错时标红写原因；点在等、已推送跳到列表", async () => {
    const { show } = await mountList({
      items: [
        row(),
        row({ id: 6, name: "出错的", failures: 2, last_error: "hdtime 搜索出错：超时" }),
      ],
    });
    const text = q("fws-table")!.textContent ?? "";
    expect(text).toContain("番号订阅");
    expect(text).toContain("hdtime · 每 2 小时");
    expect(text).toContain("关键词「FAKE」");
    expect(text).toContain("本地正则「^[A-Z]{2,6}-\\d{2,5}」");
    expect(text).toContain("排除「VR」");
    expect(text).toContain("按作品去重，换成新发布的");
    expect(text).toContain("备用");
    expect(text).toContain("等 7 天 · 每次最多 20 条");
    expect(text).toContain("上次");
    expect(text).toContain("下次");
    expect(text).toContain("新登记 3 条");
    expect(q("fws-error-6")!.textContent).toContain("没搜成（2 次）：hdtime 搜索出错：超时");
    q("fws-watching-5")!.click();
    expect(show).toHaveBeenLastCalledWith({
      search: expect.objectContaining({ id: 5 }),
      status: "watching",
    });
    q("fws-pushed-5")!.click();
    expect(show).toHaveBeenLastCalledWith({
      search: expect.objectContaining({ id: 5 }),
      status: "pushed",
    });
  });

  it("评审修复（#935 P3 第二轮）：设置里的最长天数改小以后，天数更大的订阅写按上限登记", async () => {
    await mountList({
      items: [row({ days: 30 }), row({ id: 6, name: "短的", days: 7 })],
      maxDays: 14,
    });
    const text = q("fws-table")!.textContent ?? "";
    expect(text).toContain("等 14 天（按现在的上限，存的是 30 天） · 每次最多 20 条");
    expect(text).toContain("等 7 天 · 每次最多 20 条");
  });

  it("开关发整份表单；立即运行排上一轮；关着的不能立即运行", async () => {
    await mountList({
      items: [
        row(),
        row({ id: 7, name: "关着的", enabled: false }),
        row({ id: 8, name: "另一条" }),
      ],
    });
    search.update.mockResolvedValue(row({ enabled: false }));
    q("fws-switch-5")!.click();
    await vi.waitFor(() => expect(search.update).toHaveBeenCalled());
    const [id, body] = search.update.mock.calls[0]! as [number, FreeWatchSearchInput];
    expect(id).toBe(5);
    expect(Object.keys(body).sort(), "只发表单字段").toEqual(INPUT_KEYS);
    expect(body).toMatchObject({ enabled: false, site_filters: { cat: ["401"] }, keyword: "FAKE" });
    await vi.waitFor(() => expect(ui.success).toHaveBeenCalledWith("已关掉"));
    await vi.waitFor(() =>
      expect(q("fws-run-5")!.hasAttribute("disabled"), "关掉以后不能立即运行").toBe(true),
    );

    expect(q("fws-run-7")!.hasAttribute("disabled"), "关着的不能立即运行").toBe(true);
    search.run.mockResolvedValue({ ok: true, next_run_at: "2026-12-01T03:00:00Z" });
    q("fws-run-8")!.click();
    await vi.waitFor(() => expect(search.run).toHaveBeenCalledWith(8));
    await vi.waitFor(() =>
      expect(ui.success).toHaveBeenLastCalledWith(expect.stringContaining("已排上")),
    );
  });

  it("删除：勾选框默认不勾，勾上才一起取消在等的", async () => {
    await mountList();
    search.remove.mockResolvedValue({ ok: true, canceled: 0 });
    q("fws-delete-5")!.click();
    await vi.waitFor(() => expect(q("fws-delete-confirm")).not.toBeNull());
    expect(q("fws-delete-dialog")!.textContent).toContain("删除「番号订阅」？");
    const box = q("fws-delete-cancel")!;
    expect(box.textContent).toContain("同时取消它登记、还在等的 2 条");
    expect(box.querySelector("input")!.checked, "默认不勾").toBe(false);
    q("fws-delete-confirm")!.click();
    await vi.waitFor(() => expect(search.remove).toHaveBeenCalledWith(5, false));
    await vi.waitFor(() => expect(ui.success).toHaveBeenCalledWith("已删除"));

    search.remove.mockResolvedValue({ ok: true, canceled: 2 });
    q("fws-delete-5")!.click();
    await vi.waitFor(() => expect(q("fws-delete-cancel")).not.toBeNull());
    q("fws-delete-cancel")!.querySelector("input")!.click();
    await flush();
    q("fws-delete-confirm")!.click();
    await vi.waitFor(() => expect(search.remove).toHaveBeenLastCalledWith(5, true));
    await vi.waitFor(() =>
      expect(ui.success).toHaveBeenLastCalledWith("已删除，取消了 2 条在等的"),
    );
  });

  it("试运行：按存着的条件（带 id）搜一次，结果在弹窗里", async () => {
    await mountList();
    search.preview.mockResolvedValue(RUN);
    q("fws-preview-5")!.click();
    await vi.waitFor(() => expect(search.preview).toHaveBeenCalled());
    const [body, id] = search.preview.mock.calls[0]! as [FreeWatchSearchInput, number];
    expect(id).toBe(5);
    expect(Object.keys(body).sort()).toEqual(INPUT_KEYS);
    await vi.waitFor(() =>
      expect(q("fw-search-run-summary")?.textContent).toContain(
        "搜到 3 条，本地对上 2 条，分成 2 个作品：会登记 1 条、会替换 1 条，跳过或没对上 1 条",
      ),
    );
  });

  it("手机是行卡：写在等与已推送、开关换成按钮", async () => {
    await mountList({ mobile: true });
    expect(q("fws-table")).toBeNull();
    const cards = [...document.querySelectorAll(".pt-rowcard")];
    expect(cards).toHaveLength(1);
    expect(cards[0]!.textContent).toContain("在等 2");
    expect(cards[0]!.textContent).toContain("已推送 1");
    expect(cards[0]!.textContent).toContain("推到 备用");
    expect(q("fws-toggle-5")!.textContent).toContain("关掉");
  });

  it("没有订阅、读不到时写明原因", async () => {
    await mountList({ items: [] });
    expect(q("fws-state")!.textContent).toContain("还没有搜索订阅");
    expect(q("fws-state")!.textContent).toContain("定时登记等免费…");
    view?.unmount();
    await mountList({ fail: true });
    expect(q("fws-state")!.textContent).toContain("读取搜索订阅失败");
  });
});

/* ------------------------------------------------------------------ 编辑弹窗 */

async function mountEditor(props: {
  search?: FreeWatchSearch;
  prefill?: Partial<FreeWatchSearchInput>;
}) {
  viewport(false);
  options();
  const saved = vi.fn();
  const open = ref(false);
  const Editor = (await import("./FreeWatchSearchEditor.vue")).default;
  const Host = defineComponent({
    setup: () => () =>
      h(Editor, {
        modelValue: open.value,
        "onUpdate:modelValue": (v: boolean) => (open.value = v),
        ...props,
        onSaved: saved,
      }),
  });
  view = mountView(Host);
  open.value = true;
  await vi.waitFor(() => expect(other.categories).toHaveBeenCalled());
  await vi.waitFor(() => expect(q("fws-save")).not.toBeNull());
  await flush();
  await flush();
  return { saved, open };
}

describe("搜索订阅的编辑弹窗（#935 P3）", () => {
  it("从关键字搜索带过来的条件；保存只发表单字段、只带这个站点当前分区还生效的分类筛选", async () => {
    const { saved, open } = await mountEditor({
      prefill: {
        site_name: "mteam",
        keyword: "FAKE",
        section: "adult",
        site_filters: { categories_adult: ["410"], categories: ["401"] },
      },
    });
    expect(inputOf("fws-name").value).toBe("mteam FAKE");
    expect(inputOf("fws-keyword").value).toBe("FAKE");
    const adult = [...q("fws-section")!.querySelectorAll("label")].find((l) =>
      l.textContent?.includes("成人区"),
    )!;
    expect(adult.classList.contains("is-active"), "带进来的是成人区").toBe(true);
    expect(q("fws-cat-categories_adult")!.textContent).toContain("AV(有码)/HD Censored");
    expect(q("fws-cat-categories"), "综合区的类别在成人区不显示").toBeNull();

    search.create.mockResolvedValue(row({ id: 9, site_name: "mteam" }));
    q("fws-save")!.click();
    await vi.waitFor(() => expect(search.create).toHaveBeenCalled());
    const body = search.create.mock.calls[0]![0] as FreeWatchSearchInput;
    expect(Object.keys(body).sort()).toEqual(INPUT_KEYS);
    expect(body).toMatchObject({
      name: "mteam FAKE",
      enabled: true,
      site_name: "mteam",
      keyword: "FAKE",
      section: "adult",
      site_filters: { categories_adult: ["410"] },
      match_type: "",
      match_pattern: "",
      match_field: "",
      keep_policy: "newest",
      max_per_run: 20,
      interval_minutes: 120,
      downloader_id: 2,
      days: 7,
    });
    await vi.waitFor(() => expect(saved).toHaveBeenCalled());
    expect(open.value, "保存后关掉").toBe(false);
    expect(ui.success).toHaveBeenCalledWith("已新建：后台下一轮就搜");
  });

  it("关键词和本地匹配至少填一个；选了匹配方式要写内容；间隔不少于 60 分钟", async () => {
    await mountEditor({ prefill: { site_name: "hdtime", keyword: "" } });
    expect(q("fws-problem")!.textContent).toContain("关键词和本地匹配至少填一个");
    expect(q("fws-save")!.hasAttribute("disabled")).toBe(true);
    expect(q("fws-preview")!.hasAttribute("disabled")).toBe(true);
    await pick("fws-match-type", "正则");
    expect(q("fws-problem")!.textContent).toContain("写上本地匹配的内容");
    await type("fws-match-pattern", "^FAKE-\\d+");
    await vi.waitFor(() => expect(q("fws-problem")).toBeNull());
    expect(q("fws-save")!.hasAttribute("disabled")).toBe(false);

    await type("fws-interval", "30");
    await vi.waitFor(() => expect(inputOf("fws-interval").value).toBe("60"));
    search.create.mockResolvedValue(row());
    q("fws-save")!.click();
    await vi.waitFor(() => expect(search.create).toHaveBeenCalled());
    expect(search.create.mock.calls[0]![0]).toMatchObject({
      keyword: "",
      match_type: "regex",
      match_pattern: "^FAKE-\\d+",
      match_field: "both",
      interval_minutes: 60,
      section: "",
    });
  });

  it("换站点：分区与分类筛选清掉", async () => {
    await mountEditor({
      prefill: {
        site_name: "mteam",
        keyword: "FAKE",
        section: "adult",
        site_filters: { categories_adult: ["410"] },
      },
    });
    await pick("fws-site", "HDTime");
    expect(q("fws-section"), "不是 M-Team 不显示分区").toBeNull();
    expect(q("fws-cat-cat")!.textContent, "新站点的分类没选").not.toContain("电影");
    search.create.mockResolvedValue(row());
    q("fws-save")!.click();
    await vi.waitFor(() => expect(search.create).toHaveBeenCalled());
    expect(search.create.mock.calls[0]![0]).toMatchObject({
      site_name: "hdtime",
      section: "",
      site_filters: {},
    });
  });

  it("编辑：试运行发还没保存的表单（带 id），列出去向与原因，改了条件提示结果过期；保存发整份、体积没改时发原来的字节数", async () => {
    const { saved } = await mountEditor({ search: row() });
    expect(inputOf("fws-name").value).toBe("番号订阅");
    expect(q("fws-cat-cat")!.textContent, "存的 401 换回选项原样").toContain("电影");
    search.preview.mockResolvedValue(RUN);
    q("fws-preview")!.click();
    await vi.waitFor(() => expect(search.preview).toHaveBeenCalled());
    const [body, id] = search.preview.mock.calls[0]! as [FreeWatchSearchInput, number];
    expect(id).toBe(5);
    expect(body.site_filters).toEqual({ cat: ["401"] });
    await vi.waitFor(() => expect(q("fw-search-run-summary")).not.toBeNull());
    const run = q("fw-search-run")!;
    expect(run.textContent).toContain("原因：同一作品推送过 1");
    expect(run.textContent).toContain("会替换");
    expect(run.textContent).toContain("换掉在等的 #8");
    expect(run.textContent).toContain("会登记");
    expect(run.textContent, "默认只列会登记的").not.toContain("FAKE-003");
    const all = [...q("fw-search-run-show")!.querySelectorAll("label")].find((l) =>
      l.textContent?.includes("全部"),
    )!;
    all.querySelector("input")!.click();
    await vi.waitFor(() => expect(q("fw-search-run")!.textContent).toContain("FAKE-003"));
    expect(q("fw-search-run")!.textContent).toContain("同一作品推送过（#3，hdtime）");
    expect(q("fws-run-stale")).toBeNull();

    await type("fws-keyword", "FAKE2");
    await vi.waitFor(() => expect(q("fws-run-stale")).not.toBeNull());

    search.update.mockResolvedValue(row({ keyword: "FAKE2" }));
    q("fws-save")!.click();
    await vi.waitFor(() => expect(search.update).toHaveBeenCalled());
    const [uid, ubody] = search.update.mock.calls[0]! as [number, FreeWatchSearchInput];
    expect(uid).toBe(5);
    expect(Object.keys(ubody).sort()).toEqual(INPUT_KEYS);
    expect(ubody).toMatchObject({
      keyword: "FAKE2",
      max_size_bytes: 20 * GIB + 123,
      site_filters: { cat: ["401"] },
      work_key_pattern: "(?P<key>[A-Z]{2,6}-?\\d{2,5})",
    });
    await vi.waitFor(() => expect(saved).toHaveBeenCalled());
    expect(ui.success).toHaveBeenCalledWith("已保存");
  });

  it("试运行没搜成、保存被服务端拒绝时写明原因", async () => {
    await mountEditor({ search: row() });
    search.preview.mockResolvedValue({ ...RUN, items: [], error: "hdtime 搜索出错：超时" });
    q("fws-preview")!.click();
    await vi.waitFor(() =>
      expect(q("fw-search-run-error")?.textContent).toContain("没搜成：hdtime 搜索出错：超时"),
    );
    search.update.mockRejectedValue(new Error("参数不对: 作品键的正则写得不对"));
    q("fws-save")!.click();
    await vi.waitFor(() => expect(ui.error).toHaveBeenCalledWith("参数不对: 作品键的正则写得不对"));
    expect(buttonByText("保存")).not.toBeNull();
  });
});
