// @vitest-environment happy-dom
/*
 * 钉子：刷流任务页。列表按真实 DTO 画；新建时优惠类型合成逗号串、默认关闭；开关只翻 enabled；
 * 「立即运行」把结果说清楚；种子抽屉按标签取对应状态的种子，晚到的旧请求不覆盖新标签；
 * 运行记录抽屉列出每一轮（最新一条展开、可以接着往下读），「上次运行」那格点了也打开它。
 * 收益统计按日、周、月、季、年切换（2026-10-28 用户要的），KPI、任务表的「本期」列与收益图一起换。
 */
import { afterEach, describe, expect, it, onTestFinished, vi } from "vitest";

import type { BrushRun, BrushTask } from "@/api";
import { type MountedView, mountView } from "@/test-mount";
import { defaultBrushConfig } from "@/utils/brush";

const api = vi.hoisted(() => ({
  list: vi.fn(),
  get: vi.fn(),
  calendar: vi.fn(),
  pathSpace: vi.fn(),
  create: vi.fn(),
  update: vi.fn(),
  remove: vi.fn(),
  run: vi.fn(),
  runs: vi.fn(),
  torrents: vi.fn(),
  stats: vi.fn(),
}));
const ui = vi.hoisted(() => ({
  success: vi.fn(),
  error: vi.fn(),
  warning: vi.fn(),
  confirm: vi.fn(),
}));

vi.mock("@/api", async (orig) => {
  const real = await orig<typeof import("@/api")>();
  return {
    ...real,
    brushApi: api,
    sitesApi: {
      ...real.sitesApi,
      list: vi.fn(() =>
        Promise.resolve({
          hdsky: { enabled: true, is_builtin: true },
          mteam: { enabled: true, is_builtin: true },
          ourbits: { enabled: false, is_builtin: true },
        }),
      ),
    },
    downloaderDirectoriesApi: {
      ...real.downloaderDirectoriesApi,
      listAll: vi.fn(() =>
        Promise.resolve({
          2: [
            { id: 1, downloader_id: 2, path: "/downloads", alias: "", is_default: true },
            { id: 2, downloader_id: 2, path: "/downloads/brush", alias: "刷流", is_default: false },
          ],
        }),
      ),
    },
    downloadersApi: {
      ...real.downloadersApi,
      list: vi.fn(() =>
        Promise.resolve([
          {
            id: 2,
            name: "qb-main",
            type: "qbittorrent",
            url: "",
            username: "",
            is_default: true,
            enabled: true,
          },
          { id: 3, name: "tr", type: "transmission", enabled: true },
          { id: 4, name: "qb-other", type: "qbittorrent", enabled: true },
        ]),
      ),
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
      warning: ui.warning,
      info: vi.fn(),
    }),
    ElMessageBox: { ...real.ElMessageBox, confirm: ui.confirm },
  };
});

function task(over: Partial<BrushTask> = {}): BrushTask {
  return {
    ...defaultBrushConfig(),
    id: 1,
    name: "HDSky 刷流",
    site_name: "hdsky",
    downloader_id: 2,
    enabled: true,
    last_error: "",
    last_result: "列表 40 个、符合条件 3 个、加入 2 个",
    last_run_at: "2026-10-06T10:00:00Z",
    created_at: "2026-10-06T09:00:00Z",
    updated_at: "2026-10-06T09:00:00Z",
    downloader_name: "qb-main",
    site_enabled: true,
    active_count: 3,
    downloading_count: 1,
    active_size_bytes: 3 * 1024 ** 3,
    today: { uploaded: 5 * 1024 ** 3, downloaded: 1024 ** 3, added: 2, removed: 1 },
    total: { uploaded: 50 * 1024 ** 3, downloaded: 10 * 1024 ** 3, added: 9, removed: 6 },
    ...over,
  };
}

function brushRun(over: Partial<BrushRun> = {}): BrushRun {
  return {
    id: 1,
    task_id: 1,
    trigger: "schedule",
    started_at: "2026-10-06T10:00:00Z",
    finished_at: "2026-10-06T10:00:08Z",
    status: "ok",
    summary: "列表 40 个、符合条件 3 个、加入 2 个",
    error: "",
    listed: 40,
    eligible: 3,
    added: 2,
    removed: 0,
    gone: 0,
    steps: [],
    steps_truncated: false,
    ...over,
  };
}

const GB = 1024 ** 3;

/** 按日 30 段：只有最后一天（今天）有 5 GB 上传 */
const STATS = {
  granularity: "day",
  periods: 30,
  days: 30,
  from: "2026-09-07",
  to: "2026-10-06",
  dates: [],
  tasks: [],
  totals: Array.from({ length: 30 }, (_, i) => {
    const d = new Date(2026, 8, 7 + i);
    const day = `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, "0")}-${String(d.getDate()).padStart(2, "0")}`;
    return {
      date: day,
      end: day,
      uploaded: i === 29 ? 5 * GB : 0,
      downloaded: 0,
      added: i === 29 ? 2 : 0,
      removed: 0,
    };
  }),
};

/** 按周 12 段：上周 20 GB、本周 30 GB / 4 GB；任务 1 本周 7 GB / 2 GB */
function weekStats() {
  const mondays = Array.from({ length: 12 }, (_, i) => new Date(2026, 7, 17 + i * 7));
  const ymd = (d: Date) =>
    `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, "0")}-${String(d.getDate()).padStart(2, "0")}`;
  const point = (d: Date, i: number, up: number, down: number) => ({
    date: ymd(d),
    end: ymd(new Date(d.getFullYear(), d.getMonth(), d.getDate() + 6)),
    uploaded: up,
    downloaded: down,
    added: i,
    removed: 0,
  });
  return {
    granularity: "week",
    periods: 12,
    days: 80,
    from: ymd(mondays[0]!),
    to: "2026-11-04",
    dates: mondays.map(ymd),
    tasks: [
      {
        task_id: 1,
        name: "HDSky 刷流",
        series: mondays.map((d, i) => point(d, 0, i === 11 ? 7 * GB : 0, i === 11 ? 2 * GB : 0)),
      },
    ],
    totals: mondays.map((d, i) =>
      point(d, i, i === 11 ? 30 * GB : i === 10 ? 20 * GB : 0, i === 11 ? 4 * GB : 0),
    ),
  };
}

let view: MountedView | null = null;
afterEach(() => {
  view?.unmount();
  view = null;
  vi.clearAllMocks();
  localStorage.clear();
});

async function mountPage(tasks: BrushTask[]) {
  api.list.mockResolvedValue(tasks);
  api.get.mockImplementation((id: number) => Promise.resolve(tasks.find((t) => t.id === id)));
  api.calendar.mockResolvedValue({ years: [2025, 2026, 2027], notices: [] });
  api.stats.mockResolvedValue(STATS);
  const Page = (await import("./BrushTasks.vue")).default;
  view = mountView(Page);
  await vi.waitFor(() => expect(api.list).toHaveBeenCalled());
}

function button(text: string): HTMLButtonElement {
  const hit = [...document.querySelectorAll<HTMLButtonElement>("button")].find(
    (b) => (b.textContent ?? "").trim() === text && !b.disabled,
  );
  if (!hit) throw new Error(`找不到按钮「${text}」`);
  return hit;
}

const flush = () => new Promise((r) => setTimeout(r, 0));

/** 打开刷流任务对话框里的站点下拉框，给出它自己的选项文字 */
async function siteOptions(): Promise<string[]> {
  const sel = document.querySelector<HTMLElement>("[data-testid=brush-site]")!;
  (sel.querySelector<HTMLElement>(".el-select__wrapper") ?? sel).click();
  const listId = sel.querySelector("input")?.getAttribute("aria-controls");
  const read = () => [
    ...(document.getElementById(listId ?? "")?.querySelectorAll(".el-select-dropdown__item") ?? []),
  ];
  await vi.waitFor(() => expect(read().length).toBeGreaterThan(0));
  return read().map((o) => (o.textContent ?? "").trim());
}

describe("刷流任务页", () => {
  it("列表按 DTO 画出站点、在做数、今日收益与上次运行结果；KPI 与 30 天收益来自统计接口", async () => {
    await mountPage([task()]);
    await vi.waitFor(() => expect(document.body.textContent).toContain("HDSky 刷流"));
    expect(api.stats).toHaveBeenCalledWith("day", 30);
    const text = document.body.textContent ?? "";
    expect(text).toContain("1 / 3");
    expect(text).toContain("5 GB / 1 GB");
    expect(text).toContain("列表 40 个、符合条件 3 个、加入 2 个");
    expect(text).toContain("今日上传");
    expect(text).toContain("最近 30 天收益");
    // 读数默认是当前这一段（今天）
    await vi.waitFor(() =>
      expect(document.querySelector("[data-testid=brush-trend-readout]")?.textContent).toContain(
        "上传 5 GB",
      ),
    );
    expect(document.querySelector("[data-testid=brush-trend-readout]")?.textContent).toContain(
      "10月6日（今日）",
    );
    expect(document.querySelectorAll("[data-testid=brush-trend] .btc__col")).toHaveLength(30);
  });

  /** 点统计周期里的一档 */
  async function pickPeriod(label: string) {
    await vi.waitFor(() =>
      expect(document.querySelector("[data-testid=brush-period]")).not.toBeNull(),
    );
    const item = [
      ...document.querySelectorAll<HTMLElement>("[data-testid=brush-period] .el-segmented__item"),
    ].find((e) => (e.textContent ?? "").trim() === label);
    if (!item) throw new Error(`找不到周期「${label}」`);
    item.click();
  }

  it("换成按周：重新读统计，KPI、任务表的本期列与收益图一起换，记住选的周期", async () => {
    await mountPage([task()]);
    await vi.waitFor(() => expect(document.body.textContent).toContain("最近 30 天收益"));
    api.stats.mockResolvedValue(weekStats());
    await pickPeriod("周");
    await vi.waitFor(() => expect(api.stats).toHaveBeenLastCalledWith("week", 12));
    await vi.waitFor(() => expect(document.body.textContent).toContain("最近 12 周收益"));
    const text = document.body.textContent ?? "";
    expect(text).toContain("本周上传");
    expect(text).toContain("30 GB");
    expect(text).toContain("上周 20 GB");
    expect(text).toContain("本周 上传 / 下载");
    // 任务这一列是它本周的收益，不再是今天的
    expect(text).toContain("7 GB / 2 GB");
    expect(text).not.toContain("5 GB / 1 GB");
    expect(text).toContain("周从周一开始");
    expect(document.querySelector("[data-testid=brush-trend-readout]")?.textContent).toContain(
      "11月2日–11月8日（本周）",
    );
    expect(localStorage.getItem("pt-brush-period")).toBe("week");

    // 重新打开这一页还是按周
    view?.unmount();
    api.stats.mockClear();
    api.stats.mockResolvedValue(weekStats());
    const Page = (await import("./BrushTasks.vue")).default;
    view = mountView(Page);
    await vi.waitFor(() => expect(api.stats).toHaveBeenCalledWith("week", 12));
  });

  it("新周期的统计还在路上：数字与叫法都还是上一份的，统计图标在转", async () => {
    await mountPage([task()]);
    await vi.waitFor(() => expect(document.body.textContent).toContain("最近 30 天收益"));
    let release!: (v: unknown) => void;
    api.stats.mockImplementation(
      () =>
        new Promise((resolve) => {
          release = resolve;
        }),
    );
    await pickPeriod("周");
    await vi.waitFor(() => expect(api.stats).toHaveBeenLastCalledWith("week", 12));
    await vi.waitFor(() => expect(document.querySelector(".brush-spin")).not.toBeNull());
    const text = document.body.textContent ?? "";
    expect(text).toContain("今日上传");
    expect(text).not.toContain("本周上传");
    expect(text).toContain("最近 30 天收益");
    release(weekStats());
    await vi.waitFor(() => expect(document.body.textContent).toContain("本周上传"));
    expect(document.querySelector(".brush-spin")).toBeNull();
  });

  it("换了周期统计没读到：本期数字写「—」，不拿今天的冒充本周", async () => {
    await mountPage([task()]);
    await vi.waitFor(() => expect(document.body.textContent).toContain("最近 30 天收益"));
    api.stats.mockRejectedValue(new Error("boom"));
    await pickPeriod("月");
    await vi.waitFor(() => expect(api.stats).toHaveBeenLastCalledWith("month", 12));
    await vi.waitFor(() =>
      expect(document.body.textContent).toContain("收益统计没有读到，点刷新可重试"),
    );
    const text = document.body.textContent ?? "";
    expect(text).toContain("本月 上传 / 下载");
    expect(text).not.toContain("5 GB / 1 GB");
    expect(text).toContain("站点、下载器或收益统计有没读到的");
  });

  it("快速连点两个周期：先发的请求晚到不覆盖后选的", async () => {
    await mountPage([task()]);
    await vi.waitFor(() => expect(document.body.textContent).toContain("最近 30 天收益"));
    let releaseWeek!: (v: unknown) => void;
    api.stats.mockImplementation((gran: string) =>
      gran === "week"
        ? new Promise((resolve) => {
            releaseWeek = resolve;
          })
        : Promise.resolve({
            ...weekStats(),
            granularity: "year",
            periods: 5,
            totals: weekStats()
              .totals.slice(-5)
              .map((p, i) => ({
                ...p,
                date: `${2022 + i}-01-01`,
                end: `${2022 + i}-12-31`,
              })),
          }),
    );
    await pickPeriod("周");
    await vi.waitFor(() => expect(api.stats).toHaveBeenLastCalledWith("week", 12));
    await pickPeriod("年");
    await vi.waitFor(() => expect(document.body.textContent).toContain("最近 5 年收益"));
    await vi.waitFor(() =>
      expect(document.querySelector("[data-testid=brush-trend-readout]")?.textContent).toContain(
        "2026年（今年）",
      ),
    );
    releaseWeek(weekStats());
    await flush();
    expect(document.body.textContent).toContain("最近 5 年收益");
    expect(document.querySelector("[data-testid=brush-trend-readout]")?.textContent).toContain(
      "2026年（今年）",
    );
    expect(document.querySelectorAll("[data-testid=brush-trend] .btc__col")).toHaveLength(5);
  });

  it("收益明细：表里每一段的数字都有，新的在前", async () => {
    await mountPage([task()]);
    api.stats.mockResolvedValue(weekStats());
    await pickPeriod("周");
    await vi.waitFor(() => expect(document.body.textContent).toContain("最近 12 周收益"));
    document.querySelector<HTMLButtonElement>("[data-testid=brush-trend-detail-toggle]")!.click();
    await vi.waitFor(() =>
      expect(document.querySelector("[data-testid=brush-trend-table]")).not.toBeNull(),
    );
    const rows = [...document.querySelectorAll("[data-testid=brush-trend-table] tbody tr")].map(
      (r) => [...r.children].map((c) => (c.textContent ?? "").trim()),
    );
    expect(rows).toHaveLength(12);
    expect(rows[0]).toEqual(["11月2日–11月8日（本周）", "30 GB", "4 GB", "11", "0"]);
    expect(rows[1]).toEqual(["10月26日–11月1日", "20 GB", "0 B", "10", "0"]);
  });

  it("没有任务时给出新建入口", async () => {
    await mountPage([]);
    await vi.waitFor(() => expect(document.body.textContent).toContain("任务默认关闭"));
  });

  // 2026-10-26 用户：「刷流任务的站点下拉框中，不应展示未启用的站点」
  it("站点下拉框只列启用的站点", async () => {
    await mountPage([]);
    await vi.waitFor(() => expect(document.body.textContent).toContain("任务默认关闭"));
    await flush();
    button("新建任务").click();
    await vi.waitFor(() =>
      expect(document.querySelector("[data-testid=brush-site]")).not.toBeNull(),
    );
    expect(await siteOptions()).toEqual(["hdsky", "mteam"]);
  });

  it("编辑的任务的站点后来停用了：仍列出它并标未启用，别的未启用站点不列", async () => {
    await mountPage([task({ id: 4, name: "OB 刷流", site_name: "ourbits", site_enabled: false })]);
    await vi.waitFor(() =>
      expect(document.querySelector("[aria-label='编辑 OB 刷流']")).not.toBeNull(),
    );
    await flush();
    document.querySelector<HTMLButtonElement>("[aria-label='编辑 OB 刷流']")!.click();
    await vi.waitFor(() =>
      expect(document.querySelector("[data-testid=brush-site]")).not.toBeNull(),
    );
    expect(await siteOptions()).toEqual(["hdsky", "mteam", "ourbits（未启用）"]);
  });

  // 2026-10-26 用户：「下载器设置了下载目录，就可以直接选择而不是必须要输入」
  it("保存路径：列出所选下载器预设的目录，也能直接输入", async () => {
    await mountPage([]);
    api.create.mockResolvedValue(task({ id: 9, enabled: false }));
    await vi.waitFor(() => expect(document.body.textContent).toContain("任务默认关闭"));
    await flush();
    button("新建任务").click();
    const field = () => {
      const el = document.querySelector<HTMLElement>("[data-testid=brush-save-path]")!;
      return (el instanceof HTMLInputElement ? el : el.querySelector("input")) as HTMLInputElement;
    };
    await vi.waitFor(() =>
      expect(document.querySelector("[data-testid=brush-save-path]")).not.toBeNull(),
    );
    field().focus();
    field().dispatchEvent(new Event("focus"));
    let items: HTMLElement[] = [];
    await vi.waitFor(() => {
      items = [...document.querySelectorAll<HTMLElement>(".pt-path-input__popper li")];
      expect(items).toHaveLength(2);
    });
    items.find((li) => (li.textContent ?? "").includes("刷流"))!.click();
    document.querySelector<HTMLButtonElement>("[data-testid=brush-save]")!.click();
    await vi.waitFor(() => expect(api.create).toHaveBeenCalledTimes(1));
    expect(api.create.mock.calls[0][0].save_path).toBe("/downloads/brush");
  });

  it("保存路径：列表里没有的路径直接输入", async () => {
    await mountPage([]);
    api.create.mockResolvedValue(task({ id: 9, enabled: false }));
    await vi.waitFor(() => expect(document.body.textContent).toContain("任务默认关闭"));
    await flush();
    button("新建任务").click();
    await vi.waitFor(() =>
      expect(document.querySelector("[data-testid=brush-save-path]")).not.toBeNull(),
    );
    const el = document.querySelector<HTMLElement>("[data-testid=brush-save-path]")!;
    const input = (
      el instanceof HTMLInputElement ? el : el.querySelector("input")
    ) as HTMLInputElement;
    input.value = "/mnt/brush-other";
    input.dispatchEvent(new Event("input"));
    await flush();
    document.querySelector<HTMLButtonElement>("[data-testid=brush-save]")!.click();
    await vi.waitFor(() => expect(api.create).toHaveBeenCalledTimes(1));
    expect(api.create.mock.calls[0][0].save_path).toBe("/mnt/brush-other");
  });

  it("优惠类型能勾「无优惠」：勾了非免费类型时提示下载量计入账号（#941）", async () => {
    await mountPage([]);
    api.create.mockResolvedValue(task({ id: 9, enabled: false }));
    await vi.waitFor(() => expect(document.body.textContent).toContain("任务默认关闭"));
    await flush();
    button("新建任务").click();
    await vi.waitFor(() =>
      expect(document.querySelector("[data-testid=brush-save]")).not.toBeNull(),
    );
    expect(document.querySelector("[data-testid=brush-paid-tip]")).toBeNull();
    const none = [
      ...document.querySelectorAll<HTMLElement>("[data-testid=brush-discounts] .el-checkbox"),
    ].find((el) => el.textContent?.trim() === "无优惠");
    expect(none).toBeTruthy();
    none!.querySelector<HTMLInputElement>("input")!.click();
    await flush();
    const tip = document.querySelector("[data-testid=brush-paid-tip]")?.textContent ?? "";
    expect(tip).toContain("下载量按种子的优惠计入账号（普通种全额计入）");
    expect(tip).toContain("仍对带结束时间的优惠种起作用");
    document.querySelector<HTMLButtonElement>("[data-testid=brush-save]")!.click();
    await vi.waitFor(() => expect(api.create).toHaveBeenCalledTimes(1));
    expect(api.create.mock.calls[0][0].discounts).toBe("FREE,2XFREE,NONE");
  });

  it("8 种优惠全勾的任务：打开时 8 个都勾着，保存后仍是这 8 种（#941）", async () => {
    const all = "FREE,2XFREE,2X50,PERCENT_50,PERCENT_30,PERCENT_70,2XUP,NONE";
    await mountPage([task({ discounts: all })]);
    api.update.mockImplementation((_id: number, body: unknown) =>
      Promise.resolve({ ...task(), ...(body as object) }),
    );
    await vi.waitFor(() =>
      expect(document.querySelector("[aria-label='编辑 HDSky 刷流']")).not.toBeNull(),
    );
    document.querySelector<HTMLButtonElement>("[aria-label='编辑 HDSky 刷流']")!.click();
    await vi.waitFor(() =>
      expect(document.querySelector("[data-testid=brush-save]")).not.toBeNull(),
    );
    await flush();
    const boxes = [
      ...document.querySelectorAll<HTMLInputElement>("[data-testid=brush-discounts] input"),
    ];
    expect(boxes).toHaveLength(8);
    expect(boxes.every((b) => b.checked)).toBe(true);
    document.querySelector<HTMLButtonElement>("[data-testid=brush-save]")!.click();
    await vi.waitFor(() => expect(api.update).toHaveBeenCalledTimes(1));
    expect(api.update.mock.calls[0][1].discounts).toBe(all);
  });

  it("新建：默认关闭，优惠类型合成逗号串，站点与下载器预选", async () => {
    await mountPage([]);
    api.create.mockResolvedValue(task({ id: 9, enabled: false }));
    // 站点与下载器和任务表一起取，等页面画完再点，预选才有值
    await vi.waitFor(() => expect(document.body.textContent).toContain("任务默认关闭"));
    await flush();
    button("新建任务").click();
    await vi.waitFor(() =>
      expect(document.querySelector("[data-testid=brush-save]")).not.toBeNull(),
    );
    document.querySelector<HTMLButtonElement>("[data-testid=brush-save]")!.click();
    await vi.waitFor(() => expect(api.create).toHaveBeenCalledTimes(1));
    const body = api.create.mock.calls[0][0];
    expect(body.enabled).toBe(false);
    expect(body.site_name).toBe("hdsky");
    expect(body.downloader_id).toBe(2);
    expect(body.discounts).toBe("FREE,2XFREE");
    expect(body.name).toBe("hdsky 刷流");
    expect(body).not.toHaveProperty("id");
    expect(body.smart_replace, "择优刷流默认关").toBe(false);
    expect(body.path_space).toBe(false);
  });

  it("择优刷流：没设任务总体积时不能勾；勾上以后多两个数，随任务保存", async () => {
    await mountPage([]);
    api.create.mockResolvedValue(task({ id: 9, enabled: false }));
    await vi.waitFor(() => expect(document.body.textContent).toContain("任务默认关闭"));
    await flush();
    button("新建任务").click();
    await vi.waitFor(() =>
      expect(document.querySelector("[data-testid=brush-smart]")).not.toBeNull(),
    );
    const box = () => document.querySelector<HTMLElement>("[data-testid=brush-smart]")!;
    expect(box().classList.contains("is-disabled")).toBe(true);
    expect(document.body.textContent).toContain("要先设上面的「任务总体积」");
    const total = [...document.querySelectorAll<HTMLElement>(".el-form-item")].find((el) =>
      (el.textContent ?? "").includes("任务总体积（GB）"),
    )!;
    const input = total.querySelector<HTMLInputElement>("input")!;
    input.value = "500";
    input.dispatchEvent(new Event("input"));
    input.dispatchEvent(new Event("change"));
    await flush();
    expect(box().classList.contains("is-disabled")).toBe(false);
    box().querySelector<HTMLInputElement>("input")!.click();
    await flush();
    expect(document.querySelector("[data-testid=brush-smart-fields]")).not.toBeNull();
    document.querySelector<HTMLButtonElement>("[data-testid=brush-save]")!.click();
    await vi.waitFor(() => expect(api.create).toHaveBeenCalledTimes(1));
    const body = api.create.mock.calls[0][0];
    expect(body.max_total_size_gb).toBe(500);
    expect(body.smart_replace).toBe(true);
    expect(body.smart_min_keep_h).toBe(24);
    expect(body.smart_max_mb_per_gb_h).toBe(50);
  });

  it("新建成功的提示按「保存后开启」区分：勾了写已开启，没勾写怎么打开", async () => {
    await mountPage([]);
    api.create.mockResolvedValue(task({ id: 9, enabled: false }));
    await vi.waitFor(() => expect(document.body.textContent).toContain("任务默认关闭"));
    await flush();
    button("新建任务").click();
    await vi.waitFor(() =>
      expect(document.querySelector("[data-testid=brush-save]")).not.toBeNull(),
    );
    document.querySelector<HTMLButtonElement>("[data-testid=brush-save]")!.click();
    await vi.waitFor(() => expect(api.create).toHaveBeenCalledTimes(1));
    await vi.waitFor(() =>
      expect(ui.success).toHaveBeenCalledWith("已创建，任务没有开启，在列表里打开开关后开始运行"),
    );

    ui.success.mockClear();
    api.create.mockResolvedValue(task({ id: 10, enabled: true }));
    button("新建任务").click();
    await vi.waitFor(() =>
      expect(document.querySelector("[data-testid=brush-save]")).not.toBeNull(),
    );
    const enable = [...document.querySelectorAll<HTMLElement>(".el-checkbox")].find((el) =>
      el.textContent?.includes("保存后开启"),
    );
    expect(enable).toBeTruthy();
    enable!.querySelector<HTMLInputElement>("input")!.click();
    await flush();
    document.querySelector<HTMLButtonElement>("[data-testid=brush-save]")!.click();
    await vi.waitFor(() => expect(api.create).toHaveBeenCalledTimes(2));
    expect(api.create.mock.calls[1][0].enabled).toBe(true);
    await vi.waitFor(() => expect(ui.success).toHaveBeenCalledWith("已创建并开启"));
  });

  it("分区只对 M-Team：别的站点不显示、保存为空；M-Team 老任务的空值按综合区显示与保存", async () => {
    await mountPage([
      task(),
      task({ id: 2, name: "MT 成人区", site_name: "mteam", section: "adult" }),
      task({ id: 3, name: "MT 老任务", site_name: "mteam", section: "" }),
    ]);
    api.update.mockImplementation((_id: number, body: unknown) =>
      Promise.resolve({ ...task(), ...(body as object) }),
    );
    const save = async (name: string) => {
      await vi.waitFor(() =>
        expect(document.querySelector(`[aria-label='编辑 ${name}']`)).not.toBeNull(),
      );
      document.querySelector<HTMLButtonElement>(`[aria-label='编辑 ${name}']`)!.click();
      await vi.waitFor(() =>
        expect(document.querySelector("[data-testid=brush-save]")).not.toBeNull(),
      );
      await flush();
      const shown = document.querySelector("[data-testid=brush-section]") !== null;
      const text = document.querySelector("[data-testid=brush-section]")?.textContent ?? "";
      document.querySelector<HTMLButtonElement>("[data-testid=brush-save]")!.click();
      await vi.waitFor(() => expect(api.update).toHaveBeenCalled());
      const body = api.update.mock.calls.at(-1)![1];
      api.update.mockClear();
      // 对话框关上时内容还留在页面里：等保存走完（提示「已保存」）再开下一个
      await vi.waitFor(() => expect(ui.success).toHaveBeenCalledWith("已保存"));
      ui.success.mockClear();
      return { shown, text, section: body.section };
    };

    expect(await save("HDSky 刷流")).toEqual({ shown: false, text: "", section: "" });
    const adult = await save("MT 成人区");
    expect(adult.shown).toBe(true);
    expect(adult.section).toBe("adult");
    const old = await save("MT 老任务");
    expect(old.text).toContain("综合区");
    expect(old.section).toBe("normal");
  });

  it("开关只翻 enabled，其余配置原样带回", async () => {
    const t = task({ remove_ratio: 3, path_space: true, save_path: "/data/brush" });
    await mountPage([t]);
    api.update.mockImplementation((_id: number, body: unknown) =>
      Promise.resolve({ ...t, ...(body as object) }),
    );
    await vi.waitFor(() => expect(document.querySelector(".el-switch")).not.toBeNull());
    document.querySelector<HTMLElement>(".el-switch")!.click();
    await vi.waitFor(() => expect(api.update).toHaveBeenCalledTimes(1));
    const [id, body] = api.update.mock.calls[0];
    expect(id).toBe(1);
    expect(body.enabled).toBe(false);
    expect(body.remove_ratio).toBe(3);
    expect(body.path_space).toBe(true);
    await vi.waitFor(() =>
      expect(ui.success).toHaveBeenCalledWith(
        expect.stringContaining("已加入的种子继续按规则删除"),
      ),
    );
  });

  it("立即运行：成功、带错误、失败三种提示", async () => {
    await mountPage([task()]);
    await vi.waitFor(() =>
      expect(document.querySelector("[aria-label='立即运行 HDSky 刷流']")).not.toBeNull(),
    );
    const runBtn = () =>
      document.querySelector<HTMLButtonElement>("[aria-label='立即运行 HDSky 刷流']")!;

    api.run.mockResolvedValueOnce({
      result: {
        task_id: 1,
        sampled: 3,
        removed: 0,
        gone: 0,
        listed: 10,
        eligible: 2,
        added: 1,
        list_read: true,
      },
    });
    runBtn().click();
    await vi.waitFor(() =>
      expect(ui.success).toHaveBeenCalledWith(expect.stringContaining("加入 1 个")),
    );

    api.run.mockRejectedValueOnce(new Error("读取 hdsky 的种子列表失败: 站点 502"));
    await flush();
    runBtn().click();
    await vi.waitFor(() =>
      expect(ui.error).toHaveBeenCalledWith(expect.stringContaining("站点 502")),
    );
  });

  it("立即运行：关闭的任务只处理已加入的种子，用黄色提示告诉用户打开开关", async () => {
    await mountPage([task({ enabled: false })]);
    await vi.waitFor(() =>
      expect(document.querySelector("[aria-label='立即运行 HDSky 刷流']")).not.toBeNull(),
    );
    api.run.mockResolvedValueOnce({
      result: {
        task_id: 1,
        sampled: 1,
        removed: 1,
        gone: 0,
        listed: 0,
        eligible: 0,
        added: 0,
        list_read: false,
        stopped: "任务已关闭，不加种",
      },
    });
    document.querySelector<HTMLButtonElement>("[aria-label='立即运行 HDSky 刷流']")!.click();
    await vi.waitFor(() =>
      expect(ui.warning).toHaveBeenCalledWith(
        "HDSky 刷流：任务没有开启：这一轮只处理了已加入的种子，没读列表、不加种；删除 1 个。打开开关后才会加种",
      ),
    );
    expect(ui.success).not.toHaveBeenCalledWith(expect.stringContaining("列表 0 个"));
  });

  it("立即运行：按这一轮的结果判断任务开没开，不看页面上还没刷新的开关", async () => {
    // 列表里还是开着的（别的页面或 App 刚把它关掉）：这一轮因为任务关闭停下，照样是黄色提示
    await mountPage([task()]);
    await vi.waitFor(() =>
      expect(document.querySelector("[aria-label='立即运行 HDSky 刷流']")).not.toBeNull(),
    );
    const notRead = {
      task_id: 1,
      sampled: 0,
      removed: 0,
      gone: 0,
      listed: 0,
      eligible: 0,
      added: 0,
      list_read: false,
    };
    api.run.mockResolvedValueOnce({ result: { ...notRead, stopped: "任务已关闭，不加种" } });
    // 跑完以后列表重新读到的是关着的
    api.list.mockResolvedValue([task({ enabled: false })]);
    const runBtn = () =>
      document.querySelector<HTMLButtonElement>("[aria-label='立即运行 HDSky 刷流']")!;
    runBtn().click();
    await vi.waitFor(() =>
      expect(ui.warning).toHaveBeenCalledWith(
        "HDSky 刷流：任务没有开启：这一轮只处理了已加入的种子，没读列表、不加种。打开开关后才会加种",
      ),
    );
    await vi.waitFor(() => expect(api.list).toHaveBeenCalledTimes(2));
    await flush();

    // 反过来，列表里是关着的、其实刚被打开：开始时就到了限额是正常现象，照旧是成功提示
    api.run.mockResolvedValueOnce({
      result: { ...notRead, stopped: "同时下载已有 3 个，达到上限" },
    });
    runBtn().click();
    await vi.waitFor(() =>
      expect(ui.success).toHaveBeenCalledWith(
        "HDSky 刷流：同时下载已有 3 个，达到上限；这一轮没读列表",
      ),
    );
    expect(ui.warning).toHaveBeenCalledTimes(1);
  });

  it("运行记录：按钮打开抽屉，最新一条展开、错误与步骤都在；再看 N 条接着往下读", async () => {
    await mountPage([task()]);
    api.runs
      .mockResolvedValueOnce({
        items: [
          brushRun({
            id: 3,
            trigger: "manual",
            status: "failed",
            summary: "这一轮没读列表",
            error: "读取 hdsky 的种子列表失败: authentication failed",
            steps: [
              {
                kind: "info",
                text: "任务名下在做 1 个种子（下载中 0 个，共 4.00 GB），今天已加入 0.00 GB",
              },
              { kind: "error", text: "读取 hdsky 的种子列表失败: authentication failed" },
            ],
          }),
          brushRun({
            id: 2,
            status: "partial",
            steps: [{ kind: "add", text: "Demo.One（免费，4.00 GB）" }],
            steps_truncated: true,
          }),
        ],
        total: 3,
      })
      .mockResolvedValueOnce({ items: [brushRun({ id: 1 })], total: 3 });
    await vi.waitFor(() =>
      expect(document.querySelector("[aria-label='HDSky 刷流 的运行记录']")).not.toBeNull(),
    );
    document.querySelector<HTMLButtonElement>("[aria-label='HDSky 刷流 的运行记录']")!.click();
    await vi.waitFor(() => expect(api.runs).toHaveBeenCalledWith(1, { limit: 20, offset: 0 }));
    await vi.waitFor(() =>
      expect(document.querySelector("[data-testid=brush-runs]")).not.toBeNull(),
    );

    const drawer = () => document.querySelector("[data-testid=brush-runs]")!.textContent ?? "";
    expect(drawer()).toContain("手动");
    expect(drawer()).toContain("失败");
    expect(drawer()).toContain("部分失败");
    expect(drawer()).toContain("用时 8 秒");
    expect(drawer()).toContain("authentication failed");
    // 最新一条展开，第二条收着
    expect(document.querySelector("[data-testid=brush-run-steps-3]")?.textContent).toContain(
      "今天已加入 0.00 GB",
    );
    expect(document.querySelector("[data-testid=brush-run-steps-2]")).toBeNull();

    document.querySelector<HTMLButtonElement>("[data-testid=brush-run-2]")!.click();
    await vi.waitFor(() =>
      expect(document.querySelector("[data-testid=brush-run-steps-2]")?.textContent).toContain(
        "Demo.One（免费，4.00 GB）",
      ),
    );
    expect(document.querySelector("[data-testid=brush-run-steps-2]")?.textContent).toContain(
      "步骤太多",
    );

    const more = document.querySelector<HTMLButtonElement>("[data-testid=brush-runs-more]")!;
    expect(more.textContent).toContain("再看 1 条");
    more.click();
    await vi.waitFor(() => expect(api.runs).toHaveBeenLastCalledWith(1, { limit: 20, offset: 2 }));
    await vi.waitFor(() =>
      expect(document.querySelector("[data-testid=brush-run-1]")).not.toBeNull(),
    );
    expect(document.querySelector("[data-testid=brush-runs-more]")).toBeNull();
  });

  it("「上次运行」的摘要点了也打开运行记录；立即运行之后开着的记录重新读", async () => {
    await mountPage([task()]);
    api.runs.mockResolvedValue({ items: [brushRun()], total: 1 });
    await vi.waitFor(() => expect(document.querySelector(".brush-lastrun")).not.toBeNull());
    document.querySelector<HTMLButtonElement>(".brush-lastrun")!.click();
    await vi.waitFor(() => expect(api.runs).toHaveBeenCalledTimes(1));
    await vi.waitFor(() =>
      expect(document.querySelector("[data-testid=brush-run-1]")).not.toBeNull(),
    );

    api.run.mockResolvedValueOnce({
      result: {
        task_id: 1,
        sampled: 0,
        removed: 0,
        gone: 0,
        listed: 10,
        eligible: 0,
        added: 0,
        list_read: true,
      },
    });
    document.querySelector<HTMLButtonElement>("[aria-label='立即运行 HDSky 刷流']")!.click();
    await vi.waitFor(() => expect(api.runs).toHaveBeenCalledTimes(2));
  });

  it("运行记录：换了任务时旧请求晚到不覆盖", async () => {
    await mountPage([task(), task({ id: 2, name: "MT 刷流", site_name: "mteam" })]);
    let releaseFirst!: (v: unknown) => void;
    api.runs.mockImplementation((id: number) =>
      id === 1
        ? new Promise((resolve) => {
            releaseFirst = resolve;
          })
        : Promise.resolve({
            items: [brushRun({ id: 20, task_id: 2, summary: "MT 的一轮" })],
            total: 1,
          }),
    );
    await vi.waitFor(() =>
      expect(document.querySelector("[aria-label='MT 刷流 的运行记录']")).not.toBeNull(),
    );
    document.querySelector<HTMLButtonElement>("[aria-label='HDSky 刷流 的运行记录']")!.click();
    await vi.waitFor(() => expect(api.runs).toHaveBeenCalledWith(1, { limit: 20, offset: 0 }));
    document.querySelector<HTMLButtonElement>("[aria-label='MT 刷流 的运行记录']")!.click();
    await vi.waitFor(() => expect(document.body.textContent).toContain("MT 的一轮"));

    releaseFirst({ items: [brushRun({ id: 10, summary: "HDSky 的旧一轮" })], total: 1 });
    await flush();
    expect(document.body.textContent).not.toContain("HDSky 的旧一轮");
    expect(document.body.textContent).toContain("MT 的一轮");
  });

  it("种子抽屉按标签取数据；切标签时旧请求晚到不覆盖", async () => {
    await mountPage([task()]);
    let releaseActive!: (v: unknown) => void;
    api.torrents.mockImplementation((_id: number, state: string) =>
      state === "active"
        ? new Promise((resolve) => {
            releaseActive = resolve;
          })
        : Promise.resolve({
            items: [
              {
                id: 5,
                title: "Removed.One",
                state: "removed",
                remove_reason: "分享率 3.10，达到 3.00",
                size_bytes: 1,
                discount: "FREE",
                progress: 1,
                ratio: 3.1,
                uploaded: 1,
                added_at: "2026-10-06T08:00:00Z",
                removed_at: "2026-10-06T09:00:00Z",
                has_hr: false,
              },
            ],
            total: 1,
          }),
    );
    await vi.waitFor(() =>
      expect(document.querySelector("[aria-label='HDSky 刷流 的种子']")).not.toBeNull(),
    );
    document.querySelector<HTMLButtonElement>("[aria-label='HDSky 刷流 的种子']")!.click();
    await vi.waitFor(() => expect(api.torrents).toHaveBeenCalledWith(1, "active", 1, 100));

    const tab = [...document.querySelectorAll<HTMLElement>(".el-segmented__item")].find((e) =>
      e.textContent?.includes("已删除"),
    );
    tab!.click();
    await vi.waitFor(() => expect(api.torrents).toHaveBeenCalledWith(1, "removed", 1, 100));
    await vi.waitFor(() => expect(document.body.textContent).toContain("分享率 3.10，达到 3.00"));

    releaseActive({
      items: [
        {
          id: 6,
          title: "Stale.Active",
          state: "active",
          size_bytes: 1,
          discount: "FREE",
          progress: 0.5,
          ratio: 0,
          uploaded: 0,
          added_at: "2026-10-06T08:00:00Z",
          remove_reason: "",
          has_hr: false,
        },
      ],
      total: 1,
    });
    await flush();
    expect(document.body.textContent).not.toContain("Stale.Active");
  });

  it("种子抽屉按入场记录区分单种、整站和旧记录，单种策略下仍显示整站事实", async () => {
    await mountPage([task()]);
    const items = [
      { has_hr: true, hr_site: false, hr_marked: true },
      { has_hr: false, hr_site: true, hr_marked: false },
      { has_hr: true, hr_site: false, hr_marked: null },
    ].map((source, i) => ({
      ...source,
      id: i + 1,
      title: `Show.${i}`,
      state: "active",
      size_bytes: 1,
      discount: "FREE",
      progress: 0.4,
      ratio: 0,
      uploaded: 0,
      added_at: "2026-10-06T08:00:00Z",
    }));
    api.torrents.mockResolvedValue({ items, total: items.length });
    await vi.waitFor(() =>
      expect(document.querySelector("[aria-label='HDSky 刷流 的种子']")).not.toBeNull(),
    );
    document.querySelector<HTMLButtonElement>("[aria-label='HDSky 刷流 的种子']")!.click();
    await vi.waitFor(() => expect(document.querySelectorAll(".brush-titem")).toHaveLength(3));
    const rows = [...document.querySelectorAll(".brush-titem")].map((row) => row.textContent);
    expect(rows[0]).toContain("单种 H&R");
    expect(rows[1]).toContain("整站有 · 单种未标 · 无 H&R");
    expect(rows[2]).toContain("H&R · 单种未知");
  });

  it("种子抽屉：刷流暂停着的种子写出暂停时刻（#932 P3）", async () => {
    await mountPage([task()]);
    api.torrents.mockResolvedValue({
      items: [
        {
          id: 7,
          title: "Paused.One",
          state: "active",
          remove_reason: "",
          size_bytes: 1,
          discount: "FREE",
          progress: 0.4,
          ratio: 0,
          uploaded: 0,
          added_at: "2026-10-06T08:00:00Z",
          paused_at: "2026-10-06T09:30:00Z",
          has_hr: false,
        },
        {
          id: 8,
          title: "Running.One",
          state: "active",
          remove_reason: "",
          size_bytes: 1,
          discount: "FREE",
          progress: 0.2,
          ratio: 0,
          uploaded: 0,
          added_at: "2026-10-06T08:00:00Z",
          has_hr: false,
        },
      ],
      total: 2,
    });
    await vi.waitFor(() =>
      expect(document.querySelector("[aria-label='HDSky 刷流 的种子']")).not.toBeNull(),
    );
    document.querySelector<HTMLButtonElement>("[aria-label='HDSky 刷流 的种子']")!.click();
    await vi.waitFor(() =>
      expect(document.querySelectorAll("[data-testid=brush-torrent-paused]")).toHaveLength(1),
    );
    const marker = document.querySelector("[data-testid=brush-torrent-paused]")!;
    expect(marker.textContent).toContain("刷流暂停于");
    expect(marker.textContent).toContain("可以加种时恢复");
    expect(marker.closest(".brush-titem")!.textContent).toContain("Paused.One");
  });

  it("种子抽屉：旧请求晚到的失败也不覆盖新标签的列表与 loading", async () => {
    await mountPage([task()]);
    let failActive!: (e: unknown) => void;
    api.torrents.mockImplementation((_id: number, state: string) =>
      state === "active"
        ? new Promise((_resolve, reject) => {
            failActive = reject;
          })
        : Promise.resolve({
            items: [
              {
                id: 7,
                title: "Gone.One",
                state: "gone",
                remove_reason: "下载器里已经没有这个种子",
                size_bytes: 1,
                discount: "FREE",
                progress: 1,
                ratio: 1,
                uploaded: 1,
                added_at: "2026-10-06T08:00:00Z",
                removed_at: "2026-10-06T09:00:00Z",
                has_hr: false,
              },
            ],
            total: 1,
          }),
    );
    await vi.waitFor(() =>
      expect(document.querySelector("[aria-label='HDSky 刷流 的种子']")).not.toBeNull(),
    );
    document.querySelector<HTMLButtonElement>("[aria-label='HDSky 刷流 的种子']")!.click();
    await vi.waitFor(() => expect(api.torrents).toHaveBeenCalledWith(1, "active", 1, 100));
    const tab = [...document.querySelectorAll<HTMLElement>(".el-segmented__item")].find((e) =>
      e.textContent?.includes("已不在下载器"),
    );
    tab!.click();
    await vi.waitFor(() => expect(document.body.textContent).toContain("Gone.One"));

    failActive(new Error("旧请求失败"));
    await flush();
    expect(document.body.textContent).toContain("Gone.One");
    expect(document.body.textContent).not.toContain("旧请求失败");
  });
});

describe("运行时段（#932）", () => {
  /** 填一个原生输入框（时间框按 aria-label 找） */
  function setInput(label: string, value: string) {
    const input = document.querySelector<HTMLInputElement>(`input[aria-label='${label}']`);
    if (!input) throw new Error(`找不到输入框「${label}」`);
    input.value = value;
    input.dispatchEvent(new Event("input", { bubbles: true }));
  }

  const windowRowsEl = () => [
    ...document.querySelectorAll<HTMLElement>("[data-testid=brush-window]"),
  ];

  function rowButton(row: HTMLElement, text: string): HTMLButtonElement {
    const hit = [...row.querySelectorAll<HTMLButtonElement>("button")].find(
      (b) => (b.textContent ?? "").trim() === text,
    );
    if (!hit) throw new Error(`找不到按钮「${text}」`);
    return hit;
  }

  /** 某一段选中的星期（按钮上的字） */
  const checkedDays = (row: HTMLElement) =>
    [...row.querySelectorAll<HTMLElement>(".el-checkbox-button.is-checked")].map((e) =>
      (e.textContent ?? "").trim(),
    );

  async function openDialog(open: () => void) {
    open();
    await vi.waitFor(() =>
      expect(document.querySelector("[data-testid=brush-save]")).not.toBeNull(),
    );
    await flush();
  }

  async function openEditOf(name: string) {
    await vi.waitFor(() =>
      expect(document.querySelector(`[aria-label='编辑 ${name}']`)).not.toBeNull(),
    );
    await openDialog(() =>
      document.querySelector<HTMLButtonElement>(`[aria-label='编辑 ${name}']`)!.click(),
    );
  }

  function pickMode(text: string) {
    const radio = [
      ...document.querySelectorAll<HTMLElement>("[data-testid=brush-window-mode] .el-radio"),
    ].find((el) => el.textContent?.trim() === text);
    if (!radio) throw new Error(`找不到模式「${text}」`);
    radio.querySelector<HTMLInputElement>("input")!.click();
  }

  const WEEKDAY_WINDOWS = [{ days: [1, 2, 3, 4, 5], start: "17:30", end: "02:00" }];

  it("新建：加两段、改星期与时间、选模式，保存时写进请求（每天写成空数组）；预览画出能加种的时间", async () => {
    await mountPage([]);
    api.create.mockResolvedValue(task({ id: 9, enabled: false }));
    await vi.waitFor(() => expect(document.body.textContent).toContain("任务默认关闭"));
    await flush();
    await openDialog(() => button("新建任务").click());
    // 没有时段：全天都能加种，不画预览
    expect(windowRowsEl()).toHaveLength(0);
    expect(document.querySelector("[data-testid=brush-week]")).toBeNull();
    expect(document.body.textContent).toContain("按服务器时区");

    document.querySelector<HTMLButtonElement>("[data-testid=brush-window-add]")!.click();
    document.querySelector<HTMLButtonElement>("[data-testid=brush-window-add]")!.click();
    await flush();
    expect(windowRowsEl()).toHaveLength(2);
    // 新加的一段默认每天
    expect(checkedDays(windowRowsEl()[0]!)).toEqual(["一", "二", "三", "四", "五", "六", "日"]);

    setInput("第 1 段的开始时间", "17:30");
    setInput("第 1 段的结束时间", "02:00");
    rowButton(windowRowsEl()[1]!, "周末").click();
    setInput("第 2 段的开始时间", "09:00");
    setInput("第 2 段的结束时间", "12:00");
    await flush();
    expect(checkedDays(windowRowsEl()[1]!)).toEqual(["六", "日"]);
    expect(windowRowsEl()[0]!.querySelector("[data-testid=brush-window-tag]")?.textContent).toBe(
      "次日",
    );
    expect(windowRowsEl()[1]!.querySelector("[data-testid=brush-window-tag]")).toBeNull();

    // 预览：一行一天；周六 00:00–02:00 来自周五那段，09:00–12:00 是周末那段，17:30 以后是周六自己的
    const week = document.querySelector<HTMLElement>("[data-testid=brush-week]")!;
    expect(week.querySelectorAll(".brush-week__row")).toHaveLength(7);
    const spansOf = (label: string) =>
      [...week.querySelectorAll<HTMLElement>(".brush-week__row")]
        .find((r) => r.textContent?.includes(label))!
        .querySelectorAll<HTMLElement>(".brush-week__on");
    expect([...spansOf("周六")].map((e) => e.dataset.span)).toEqual([
      "0-120",
      "540-720",
      "1050-1440",
    ]);
    expect(spansOf("周三")[0]!.style.left).toBe("0%");

    pickMode("时段内不加种");
    await flush();
    // 取反：周六能加种的是 02:00–09:00 与 12:00–17:30
    expect([...spansOf("周六")].map((e) => e.dataset.span)).toEqual(["120-540", "720-1050"]);

    document.querySelector<HTMLButtonElement>("[data-testid=brush-save]")!.click();
    await vi.waitFor(() => expect(api.create).toHaveBeenCalledTimes(1));
    const body = api.create.mock.calls[0][0];
    expect(body.run_windows).toEqual([
      { days: [], start: "17:30", end: "02:00" },
      { days: [0, 6], start: "09:00", end: "12:00" },
    ]);
    expect(body.run_window_mode).toBe("outside");
  });

  it("一段一天都没选、或者时间没填：不保存，说明第几段不对；最多 14 段", async () => {
    await mountPage([]);
    await vi.waitFor(() => expect(document.body.textContent).toContain("任务默认关闭"));
    await flush();
    await openDialog(() => button("新建任务").click());
    document.querySelector<HTMLButtonElement>("[data-testid=brush-window-add]")!.click();
    await flush();
    // 一个一个点：同一拍里连点时，每次都按上一拍的选择算
    for (const box of windowRowsEl()[0]!.querySelectorAll<HTMLInputElement>(
      ".el-checkbox-button input",
    )) {
      box.click();
      await flush();
    }
    expect(checkedDays(windowRowsEl()[0]!)).toEqual([]);
    document.querySelector<HTMLButtonElement>("[data-testid=brush-save]")!.click();
    await vi.waitFor(() => expect(ui.warning).toHaveBeenCalledWith("运行时段第 1 段至少选一天"));

    rowButton(windowRowsEl()[0]!, "工作日").click();
    setInput("第 1 段的开始时间", "");
    await flush();
    document.querySelector<HTMLButtonElement>("[data-testid=brush-save]")!.click();
    await vi.waitFor(() =>
      expect(ui.warning).toHaveBeenCalledWith("运行时段第 1 段要填开始和结束时间"),
    );
    expect(api.create).not.toHaveBeenCalled();

    const add = document.querySelector<HTMLButtonElement>("[data-testid=brush-window-add]")!;
    for (let i = 0; i < 20; i++) add.click();
    await flush();
    expect(windowRowsEl()).toHaveLength(14);
    expect(add.disabled).toBe(true);
    expect(document.querySelector("[data-testid=brush-windows]")?.textContent).toContain(
      "最多 14 段",
    );
  });

  it("编辑：按任务的时段与模式显示，删一段后保存；老任务的空模式按时段内加种", async () => {
    await mountPage([
      task({
        run_windows: [...WEEKDAY_WINDOWS, { days: [], start: "08:00", end: "08:00" }],
        run_window_mode: "outside",
      }),
      task({ id: 2, name: "老任务", run_windows: [], run_window_mode: "" }),
    ]);
    api.update.mockImplementation((_id: number, body: unknown) =>
      Promise.resolve({ ...task(), ...(body as object) }),
    );
    await openEditOf("HDSky 刷流");
    expect(windowRowsEl()).toHaveLength(2);
    expect(checkedDays(windowRowsEl()[0]!)).toEqual(["一", "二", "三", "四", "五"]);
    expect(checkedDays(windowRowsEl()[1]!)).toHaveLength(7);
    expect(windowRowsEl()[1]!.querySelector("[data-testid=brush-window-tag]")?.textContent).toBe(
      "24 小时",
    );
    const checkedMode = () =>
      document
        .querySelector("[data-testid=brush-window-mode] .el-radio.is-checked")
        ?.textContent?.trim();
    expect(checkedMode()).toBe("时段内不加种");
    document.querySelector<HTMLButtonElement>("[aria-label='删除第 2 段']")!.click();
    await flush();
    document.querySelector<HTMLButtonElement>("[data-testid=brush-save]")!.click();
    await vi.waitFor(() => expect(api.update).toHaveBeenCalledTimes(1));
    expect(api.update.mock.calls[0][1].run_windows).toEqual(WEEKDAY_WINDOWS);
    expect(api.update.mock.calls[0][1].run_window_mode).toBe("outside");
    await vi.waitFor(() => expect(ui.success).toHaveBeenCalledWith("已保存"));

    await openEditOf("老任务");
    expect(windowRowsEl()).toHaveLength(0);
    expect(checkedMode()).toBe("时段内加种");
    document.querySelector<HTMLButtonElement>("[data-testid=brush-save]")!.click();
    await vi.waitFor(() => expect(api.update).toHaveBeenCalledTimes(2));
    expect(api.update.mock.calls[1][1].run_windows).toEqual([]);
    expect(api.update.mock.calls[1][1].run_window_mode).toBe("inside");
  });

  it("按节假日日历选日子（#932 P2）：选了工作日就不选星期，保存写 day_type；预览按普通的一周画，写明内置的年份", async () => {
    await mountPage([task()]);
    api.update.mockImplementation((_id: number, body: unknown) =>
      Promise.resolve({ ...task(), ...(body as object) }),
    );
    await openEditOf("HDSky 刷流");
    document.querySelector<HTMLButtonElement>("[data-testid=brush-window-add]")!.click();
    await vi.waitFor(() => expect(windowRowsEl()).toHaveLength(1));
    const sel = windowRowsEl()[0]!.querySelector<HTMLElement>(
      "[data-testid=brush-window-daytype]",
    )!;
    (sel.querySelector<HTMLElement>(".el-select__wrapper") ?? sel).click();
    const listId = sel.querySelector("input")?.getAttribute("aria-controls");
    const items = () => [
      ...(document
        .getElementById(listId ?? "")
        ?.querySelectorAll<HTMLElement>(".el-select-dropdown__item") ?? []),
    ];
    await vi.waitFor(() => expect(items().length).toBe(4));
    expect(items().map((o) => (o.textContent ?? "").trim())).toEqual([
      "按星期",
      "工作日（含调休上班）",
      "周末",
      "工作日里的法定假日",
    ]);
    items()[1]!.click();
    await vi.waitFor(() =>
      expect(
        windowRowsEl()[0]!.querySelector(".el-checkbox-group"),
        "选了工作日不再选星期",
      ).toBeNull(),
    );
    await vi.waitFor(() =>
      expect(document.querySelector("[data-testid=brush-calendar-note]")?.textContent).toContain(
        "2025–2027 年",
      ),
    );
    expect(api.calendar).toHaveBeenCalledTimes(1);
    // 预览：周一到周五 00:00–08:00 能加种，周末不能
    const bars = [...document.querySelectorAll<HTMLElement>(".brush-week__bar")];
    expect(bars.map((b) => b.getAttribute("aria-label"))).toEqual([
      "周一能加种：00:00–08:00",
      "周二能加种：00:00–08:00",
      "周三能加种：00:00–08:00",
      "周四能加种：00:00–08:00",
      "周五能加种：00:00–08:00",
      "周六不能加种",
      "周日不能加种",
    ]);
    document.querySelector<HTMLButtonElement>("[data-testid=brush-save]")!.click();
    await vi.waitFor(() => expect(api.update).toHaveBeenCalledTimes(1));
    expect(api.update.mock.calls[0][1].run_windows).toEqual([
      { days: [], day_type: "workday", start: "00:00", end: "08:00" },
    ]);
  });

  it("先选日子类型再切回「按星期」（#932 P2）：还是原来选的星期，保存原样", async () => {
    await mountPage([task({ run_windows: WEEKDAY_WINDOWS })]);
    api.update.mockImplementation((_id: number, body: unknown) =>
      Promise.resolve({ ...task(), ...(body as object) }),
    );
    await openEditOf("HDSky 刷流");
    await vi.waitFor(() => expect(windowRowsEl()).toHaveLength(1));
    const sel = windowRowsEl()[0]!.querySelector<HTMLElement>(
      "[data-testid=brush-window-daytype]",
    )!;
    const listId = () => sel.querySelector("input")?.getAttribute("aria-controls") ?? "";
    const pick = async (label: string) => {
      (sel.querySelector<HTMLElement>(".el-select__wrapper") ?? sel).click();
      await vi.waitFor(() =>
        expect(
          document.getElementById(listId())?.querySelectorAll(".el-select-dropdown__item").length,
        ).toBe(4),
      );
      const hit = [
        ...(document
          .getElementById(listId())
          ?.querySelectorAll<HTMLElement>(".el-select-dropdown__item") ?? []),
      ].find((o) => (o.textContent ?? "").trim() === label);
      hit!.click();
      await flush();
    };
    await pick("周末");
    await vi.waitFor(() =>
      expect(windowRowsEl()[0]!.querySelector(".el-checkbox-group")).toBeNull(),
    );
    await pick("按星期");
    await vi.waitFor(() =>
      expect(checkedDays(windowRowsEl()[0]!)).toEqual(["一", "二", "三", "四", "五"]),
    );
    document.querySelector<HTMLButtonElement>("[data-testid=brush-save]")!.click();
    await vi.waitFor(() => expect(api.update).toHaveBeenCalledTimes(1));
    expect(api.update.mock.calls[0][1].run_windows).toEqual(WEEKDAY_WINDOWS);
  });

  it("从别的任务复制运行时段：只列别的、有时段的任务，复制时段和模式", async () => {
    await mountPage([
      task({ run_windows: WEEKDAY_WINDOWS, run_window_mode: "outside" }),
      task({ id: 2, name: "MT 刷流", site_name: "mteam" }),
      task({ id: 3, name: "没有时段", run_windows: [] }),
    ]);
    api.update.mockImplementation((_id: number, body: unknown) =>
      Promise.resolve({ ...task(), ...(body as object) }),
    );
    await openEditOf("MT 刷流");
    expect(windowRowsEl()).toHaveLength(0);
    const sel = document.querySelector<HTMLElement>("[data-testid=brush-window-copy]")!;
    (sel.querySelector<HTMLElement>(".el-select__wrapper") ?? sel).click();
    const listId = sel.querySelector("input")?.getAttribute("aria-controls");
    const items = () => [
      ...(document
        .getElementById(listId ?? "")
        ?.querySelectorAll<HTMLElement>(".el-select-dropdown__item") ?? []),
    ];
    await vi.waitFor(() => expect(items().length).toBeGreaterThan(0));
    expect(items().map((o) => (o.textContent ?? "").trim())).toEqual(["HDSky 刷流"]);
    items()[0]!.click();
    await vi.waitFor(() => expect(windowRowsEl()).toHaveLength(1));
    expect(ui.success).toHaveBeenCalledWith("已复制「HDSky 刷流」的运行时段");
    expect(checkedDays(windowRowsEl()[0]!)).toEqual(["一", "二", "三", "四", "五"]);
    document.querySelector<HTMLButtonElement>("[data-testid=brush-save]")!.click();
    await vi.waitFor(() => expect(api.update).toHaveBeenCalledTimes(1));
    expect(api.update.mock.calls[0][0]).toBe(2);
    expect(api.update.mock.calls[0][1].run_windows).toEqual(WEEKDAY_WINDOWS);
    expect(api.update.mock.calls[0][1].run_window_mode).toBe("outside");
  });

  it("列表：开着、现在不能加种的任务写原因；关着的不写；开关时时段原样带回", async () => {
    const paused = { can_add: false, reason: "暂停加种，17:30 起恢复" };
    const t = task({
      run_windows: WEEKDAY_WINDOWS,
      run_window_mode: "inside",
      run_window_state: paused,
    });
    await mountPage([
      t,
      task({
        id: 2,
        name: "关着的",
        enabled: false,
        run_windows: WEEKDAY_WINDOWS,
        run_window_state: paused,
      }),
    ]);
    api.update.mockImplementation((_id: number, body: unknown) =>
      Promise.resolve({ ...t, ...(body as object) }),
    );
    await vi.waitFor(() =>
      expect(document.querySelectorAll("[data-testid=brush-paused]")).toHaveLength(1),
    );
    const note = document.querySelector<HTMLElement>("[data-testid=brush-paused]")!;
    expect(note.textContent?.trim()).toBe("暂停加种，17:30 起恢复");
    // 窄的时候省略，悬停看全文
    expect(note.title).toBe("暂停加种，17:30 起恢复");
    document.querySelector<HTMLElement>(".el-switch")!.click();
    await vi.waitFor(() => expect(api.update).toHaveBeenCalledTimes(1));
    const body = api.update.mock.calls[0][1];
    expect(body.enabled).toBe(false);
    expect(body.run_windows).toEqual(WEEKDAY_WINDOWS);
    expect(body.run_window_mode).toBe("inside");
  });

  it("编辑过有时段的任务再新建：新建框里没有时段、模式回到时段内加种；复制列表不列正在编辑的任务", async () => {
    await mountPage([
      task({ run_windows: WEEKDAY_WINDOWS, run_window_mode: "outside" }),
      task({ id: 2, name: "MT 刷流", site_name: "mteam", run_windows: WEEKDAY_WINDOWS }),
    ]);
    await openEditOf("HDSky 刷流");
    expect(windowRowsEl()).toHaveLength(1);
    const sel = document.querySelector<HTMLElement>("[data-testid=brush-window-copy]")!;
    (sel.querySelector<HTMLElement>(".el-select__wrapper") ?? sel).click();
    const listId = sel.querySelector("input")?.getAttribute("aria-controls");
    const items = () => [
      ...(document
        .getElementById(listId ?? "")
        ?.querySelectorAll<HTMLElement>(".el-select-dropdown__item") ?? []),
    ];
    await vi.waitFor(() => expect(items().length).toBeGreaterThan(0));
    expect(items().map((o) => (o.textContent ?? "").trim())).toEqual(["MT 刷流"]);
    expect(sel.querySelector("input")?.getAttribute("aria-label")).toBe("从别的任务复制运行时段");
    // 预览每天一行，读屏读得到能加种的时间
    const rows = [
      ...document.querySelectorAll<HTMLElement>("[data-testid=brush-week] .brush-week__bar"),
    ];
    expect(rows[0]!.getAttribute("role")).toBe("img");
    expect(rows[0]!.getAttribute("aria-label")).toBe("周一能加种：00:00–17:30");

    button("取消").click();
    await flush();
    await openDialog(() => button("新建任务").click());
    expect(windowRowsEl()).toHaveLength(0);
    expect(
      document
        .querySelector("[data-testid=brush-window-mode] .el-radio.is-checked")
        ?.textContent?.trim(),
    ).toBe("时段内加种");
  });

  it("一段的星期全点掉：预览里不画这一段", async () => {
    await mountPage([]);
    await vi.waitFor(() => expect(document.body.textContent).toContain("任务默认关闭"));
    await flush();
    await openDialog(() => button("新建任务").click());
    document.querySelector<HTMLButtonElement>("[data-testid=brush-window-add]")!.click();
    await flush();
    for (const box of windowRowsEl()[0]!.querySelectorAll<HTMLInputElement>(
      ".el-checkbox-button input",
    )) {
      box.click();
      await flush();
    }
    const spans = document.querySelectorAll("[data-testid=brush-week] .brush-week__on");
    expect(spans).toHaveLength(0);
  });

  it("手机卡片：开着、不能加种时状态写「暂停加种」并写出原因", async () => {
    // 用例失败时也要还原，不然后面的用例都按手机画
    const spy = vi.spyOn(window, "matchMedia").mockImplementation(
      (query: string) =>
        ({
          matches: true,
          media: query,
          onchange: null,
          addEventListener: () => {},
          removeEventListener: () => {},
          addListener: () => {},
          removeListener: () => {},
          dispatchEvent: () => false,
        }) as MediaQueryList,
    );
    onTestFinished(() => spy.mockRestore());
    await mountPage([
      task({
        run_windows: WEEKDAY_WINDOWS,
        run_window_state: { can_add: false, reason: "暂停加种，明天 02:00 起恢复" },
      }),
      task({
        id: 2,
        name: "能加种的",
        run_windows: WEEKDAY_WINDOWS,
        run_window_state: { can_add: true },
      }),
    ]);
    await vi.waitFor(() => expect(document.body.textContent).toContain("能加种的"));
    const text = document.body.textContent ?? "";
    expect(text).toContain("暂停加种，明天 02:00 起恢复");
    const pills = [...document.querySelectorAll<HTMLElement>(".brush-cards .pt-pill")].map((e) =>
      (e.textContent ?? "").trim(),
    );
    expect(pills).toEqual(["暂停加种", "已开启"]);
  });
  it("停刷日期：加两段、保存时排好序写进请求；结束早于开始时不保存", async () => {
    await mountPage([]);
    api.create.mockResolvedValue(task({ id: 9, enabled: false }));
    await vi.waitFor(() => expect(document.body.textContent).toContain("任务默认关闭"));
    await flush();
    await openDialog(() => button("新建任务").click());
    expect(
      document.querySelector("[data-testid=brush-offhours]"),
      "没有时段与停刷日期时不问",
    ).toBeNull();
    document.querySelector<HTMLButtonElement>("[data-testid=brush-pause-add]")!.click();
    document.querySelector<HTMLButtonElement>("[data-testid=brush-pause-add]")!.click();
    await flush();
    expect(document.querySelectorAll("[data-testid=brush-pause-row]")).toHaveLength(2);
    expect(
      document.querySelector("[data-testid=brush-offhours]"),
      "有停刷日期以后问",
    ).not.toBeNull();
    setInput("第 1 段停刷日期的开始", "2027-02-10");
    setInput("第 1 段停刷日期的结束", "2027-02-12");
    setInput("第 2 段停刷日期的开始", "2026-12-24");
    setInput("第 2 段停刷日期的结束", "2026-12-20");
    await flush();
    document.querySelector<HTMLButtonElement>("[data-testid=brush-save]")!.click();
    await vi.waitFor(() =>
      expect(ui.warning).toHaveBeenCalledWith("停刷日期第 2 段的结束日期早于开始日期"),
    );
    expect(api.create).not.toHaveBeenCalled();

    setInput("第 2 段停刷日期的结束", "2026-12-26");
    await flush();
    document.querySelector<HTMLButtonElement>("[data-testid=brush-save]")!.click();
    await vi.waitFor(() => expect(api.create).toHaveBeenCalledTimes(1));
    const body = api.create.mock.calls[0][0];
    expect(body.pause_dates).toEqual([
      { from: "2026-12-24", to: "2026-12-26" },
      { from: "2027-02-10", to: "2027-02-12" },
    ]);
    expect(body.off_hours_incomplete, "默认继续下载").toBe("");
  });

  it("不加种的时段里没下完的种子：改成删除要确认（写明在下载的个数），取消不保存；本来就是删除的不再问", async () => {
    const t = task({ run_windows: WEEKDAY_WINDOWS, downloading_count: 3 });
    await mountPage([t]);
    api.update.mockImplementation((_id: number, body: unknown) =>
      Promise.resolve({ ...t, ...(body as object) }),
    );
    await openEditOf("HDSky 刷流");
    const pick = (text: string) => {
      const radio = [
        ...document.querySelectorAll<HTMLElement>("[data-testid=brush-offhours] .el-radio"),
      ].find((el) => el.textContent?.trim() === text);
      if (!radio) throw new Error(`找不到「${text}」`);
      radio.querySelector<HTMLInputElement>("input")!.click();
    };
    pick("删除");
    await flush();
    ui.confirm.mockRejectedValueOnce("cancel");
    document.querySelector<HTMLButtonElement>("[data-testid=brush-save]")!.click();
    await vi.waitFor(() => expect(ui.confirm).toHaveBeenCalledTimes(1));
    expect(ui.confirm.mock.calls[0][0]).toContain("现在有 3 个在下载");
    await flush();
    expect(api.update, "取消了不保存").not.toHaveBeenCalled();

    ui.confirm.mockResolvedValueOnce("confirm");
    document.querySelector<HTMLButtonElement>("[data-testid=brush-save]")!.click();
    await vi.waitFor(() => expect(api.update).toHaveBeenCalledTimes(1));
    expect(api.update.mock.calls[0][1].off_hours_incomplete).toBe("remove");

    // 已经是删除的任务再保存：不再问
    const removing = task({
      id: 2,
      name: "已选删除",
      run_windows: WEEKDAY_WINDOWS,
      off_hours_incomplete: "remove",
    });
    await mountPage([removing]);
    api.update.mockClear();
    ui.confirm.mockClear();
    await openEditOf("已选删除");
    document.querySelector<HTMLButtonElement>("[data-testid=brush-save]")!.click();
    await vi.waitFor(() => expect(api.update).toHaveBeenCalledTimes(1));
    expect(ui.confirm).not.toHaveBeenCalled();
    expect(api.update.mock.calls[0][1].off_hours_incomplete).toBe("remove");
  });

  it("暂停，可以加种时恢复（#932 P3）：存成 pause，不弹确认；说明写明只恢复刷流暂停过的；再打开时仍选着", async () => {
    const t = task({ run_windows: WEEKDAY_WINDOWS, downloading_count: 3 });
    await mountPage([t]);
    api.update.mockImplementation((_id: number, body: unknown) =>
      Promise.resolve({ ...t, ...(body as object) }),
    );
    await openEditOf("HDSky 刷流");
    const radios = () => [
      ...document.querySelectorAll<HTMLElement>("[data-testid=brush-offhours] .el-radio"),
    ];
    expect(radios().map((el) => el.textContent?.trim())).toEqual([
      "继续下载",
      "暂停，可以加种时恢复",
      "删除",
    ]);
    radios()[1].querySelector<HTMLInputElement>("input")!.click();
    await flush();
    const tip =
      document.querySelector("[data-testid=brush-offhours]")!.parentElement!.textContent ?? "";
    expect(tip).toContain("只恢复刷流暂停过的");
    expect(tip).toContain("点「保留」交还给自己");
    document.querySelector<HTMLButtonElement>("[data-testid=brush-save]")!.click();
    await vi.waitFor(() => expect(api.update).toHaveBeenCalledTimes(1));
    expect(ui.confirm).not.toHaveBeenCalled();
    expect(api.update.mock.calls[0][1].off_hours_incomplete).toBe("pause");

    await mountPage([task({ run_windows: WEEKDAY_WINDOWS, off_hours_incomplete: "pause" })]);
    await openEditOf("HDSky 刷流");
    const checked = radios().find((el) => el.querySelector<HTMLInputElement>("input")!.checked);
    expect(checked?.textContent?.trim()).toBe("暂停，可以加种时恢复");
  });

  it("复制到其他任务：选中的任务的停刷日期换成这里的，别的配置原样带回", async () => {
    const a = task({ pause_dates: [{ from: "2026-12-24", to: "2026-12-26" }] });
    const b = task({
      id: 2,
      name: "M-Team 刷流",
      site_name: "mteam",
      interval_min: 30,
      pause_dates: [],
    });
    await mountPage([a, b]);
    api.update.mockImplementation((id: number, body: unknown) =>
      Promise.resolve({ ...(id === 1 ? a : b), ...(body as object) }),
    );
    // 打开页面以后，B 在手机上被关掉、间隔改成了 45：复制按最新的写，不拿列表里的旧值盖回去
    api.get.mockImplementation((id: number) =>
      Promise.resolve(id === 2 ? { ...b, enabled: false, interval_min: 45 } : a),
    );
    await openEditOf("HDSky 刷流");
    document.querySelector<HTMLButtonElement>("[data-testid=brush-pause-copy]")!.click();
    await vi.waitFor(() =>
      expect(document.querySelector("[data-testid=brush-pause-copy-panel]")).not.toBeNull(),
    );
    const panel = document.querySelector<HTMLElement>("[data-testid=brush-pause-copy-panel]")!;
    const boxes = [...panel.querySelectorAll<HTMLElement>(".el-checkbox")];
    expect(
      boxes.map((x) => x.textContent?.trim()),
      "只列别的任务",
    ).toEqual(["M-Team 刷流"]);
    boxes[0]!.querySelector<HTMLInputElement>("input")!.click();
    await flush();
    panel.querySelector<HTMLButtonElement>("[data-testid=brush-pause-copy-go]")!.click();
    await vi.waitFor(() => expect(api.update).toHaveBeenCalledTimes(1));
    const [id, body] = api.update.mock.calls[0];
    expect(id).toBe(2);
    expect(body.pause_dates).toEqual([{ from: "2026-12-24", to: "2026-12-26" }]);
    expect(body.name).toBe("M-Team 刷流");
    expect(body.interval_min).toBe(45);
    expect(body.enabled).toBe(false);
    expect(api.get).toHaveBeenCalledWith(2);
    expect(ui.confirm, "目标没选删除：不用确认").not.toHaveBeenCalled();
    await vi.waitFor(() => expect(ui.success).toHaveBeenCalledWith("已把停刷日期复制到 1 个任务"));
  });

  it("复制到选了「删除」的任务：先确认（写出在下载的个数），取消不写", async () => {
    const a = task({ pause_dates: [{ from: "2026-12-24", to: "2026-12-26" }] });
    const b = task({
      id: 2,
      name: "M-Team 刷流",
      site_name: "mteam",
      off_hours_incomplete: "remove",
      downloading_count: 2,
    });
    await mountPage([a, b]);
    api.update.mockImplementation((id: number, body: unknown) =>
      Promise.resolve({ ...(id === 1 ? a : b), ...(body as object) }),
    );
    await openEditOf("HDSky 刷流");
    document.querySelector<HTMLButtonElement>("[data-testid=brush-pause-copy]")!.click();
    await vi.waitFor(() =>
      expect(document.querySelector("[data-testid=brush-pause-copy-panel]")).not.toBeNull(),
    );
    const panel = document.querySelector<HTMLElement>("[data-testid=brush-pause-copy-panel]")!;
    panel.querySelector<HTMLInputElement>(".el-checkbox input")!.click();
    await flush();
    ui.confirm.mockRejectedValueOnce("cancel");
    panel.querySelector<HTMLButtonElement>("[data-testid=brush-pause-copy-go]")!.click();
    await vi.waitFor(() => expect(ui.confirm).toHaveBeenCalledTimes(1));
    expect(ui.confirm.mock.calls[0][0]).toContain("M-Team 刷流（现在有 2 个在下载）");
    await flush();
    expect(api.update).not.toHaveBeenCalled();

    ui.confirm.mockResolvedValueOnce("confirm");
    panel.querySelector<HTMLButtonElement>("[data-testid=brush-pause-copy-go]")!.click();
    await vi.waitFor(() => expect(api.update).toHaveBeenCalledTimes(1));
    expect(api.update.mock.calls[0][1].off_hours_incomplete).toBe("remove");
  });

  it("编辑中加了时段、选了删除：底部的删种摘要马上写上（不等保存）", async () => {
    await mountPage([task()]);
    await openEditOf("HDSky 刷流");
    document.querySelector<HTMLButtonElement>("[data-testid=brush-window-add]")!.click();
    await flush();
    const radio = [
      ...document.querySelectorAll<HTMLElement>("[data-testid=brush-offhours] .el-radio"),
    ].find((el) => el.textContent?.trim() === "删除")!;
    radio.querySelector<HTMLInputElement>("input")!.click();
    await vi.waitFor(() => expect(document.body.textContent).toContain("不加种的时段里没下完"));
  });
});

describe("低收益规则组（#934）", () => {
  async function openDialog(open: () => void) {
    open();
    await vi.waitFor(() =>
      expect(document.querySelector("[data-testid=brush-save]")).not.toBeNull(),
    );
    await flush();
  }

  /** 改一个数字框（el-input-number 按 aria-label 找内层的 input） */
  async function setNumber(label: string, value: number) {
    const input = document.querySelector<HTMLInputElement>(`input[aria-label='${label}']`);
    if (!input) throw new Error(`找不到数字框「${label}」`);
    input.value = String(value);
    input.dispatchEvent(new Event("input", { bubbles: true }));
    input.dispatchEvent(new Event("change", { bubbles: true }));
    await flush();
  }

  const rulesEl = () => [...document.querySelectorAll<HTMLElement>("[data-testid=brush-ly-rule]")];
  const RULE = {
    name: "大包慢种",
    window_min: 20,
    max_upload_kbs: 1024,
    min_seeds: 0,
    min_size_gb: 40,
    max_size_gb: 0,
    progress: "downloading" as const,
  };

  it("默认收起；展开后加一组、改名称与数字，保存时写进请求；最多 5 组", async () => {
    await mountPage([]);
    api.create.mockResolvedValue(task({ id: 9, enabled: false }));
    await vi.waitFor(() => expect(document.body.textContent).toContain("任务默认关闭"));
    await flush();
    await openDialog(() => button("新建任务").click());
    const toggle = document.querySelector<HTMLButtonElement>("[data-testid=brush-ly-toggle]")!;
    expect(toggle.getAttribute("aria-expanded")).toBe("false");
    expect(toggle.textContent).toContain("没有设");
    expect(document.querySelector("[data-testid=brush-ly-add]")).toBeNull();

    toggle.click();
    await flush();
    const add = document.querySelector<HTMLButtonElement>("[data-testid=brush-ly-add]")!;
    add.click();
    await flush();
    expect(rulesEl()).toHaveLength(1);
    const name = document.querySelector<HTMLInputElement>("input[aria-label='第 1 组的名称']")!;
    name.value = "慢种";
    name.dispatchEvent(new Event("input", { bubbles: true }));
    await setNumber("第 1 组：时间窗（分钟）", 45);
    await setNumber("第 1 组：做种人数不少于", 10);
    // 进度：「不限」存成空串，下拉框照样显示「不限」；选「已下完」存 completed
    const progress = rulesEl()[0]!.querySelectorAll<HTMLElement>(".el-select")[0]!;
    expect(progress.textContent).toContain("不限");
    const listId = progress.querySelector("input")?.getAttribute("aria-controls");
    const options = () => [
      ...(document
        .getElementById(listId ?? "")
        ?.querySelectorAll<HTMLElement>(".el-select-dropdown__item") ?? []),
    ];
    const pick = async (label: string) => {
      (progress.querySelector<HTMLElement>(".el-select__wrapper") ?? progress).click();
      await vi.waitFor(() => expect(options().length).toBe(3));
      options()
        .find((o) => o.textContent?.trim() === label)!
        .click();
      await flush();
    };
    await pick("已下完");
    expect(progress.textContent).toContain("已下完");
    // 收起时的说明按存下的值写：已下完
    toggle.click();
    await flush();
    expect(document.querySelector("[data-testid=brush-ly-list]")?.textContent).toContain("已下完");
    toggle.click();
    await flush();
    // 换回「不限」：存回空串，不是 any（请求里看）
    const progress2 = rulesEl()[0]!.querySelectorAll<HTMLElement>(".el-select")[0]!;
    (progress2.querySelector<HTMLElement>(".el-select__wrapper") ?? progress2).click();
    const listId2 = progress2.querySelector("input")?.getAttribute("aria-controls");
    await vi.waitFor(() => expect(document.getElementById(listId2 ?? "")).not.toBeNull());
    [
      ...document
        .getElementById(listId2 ?? "")!
        .querySelectorAll<HTMLElement>(".el-select-dropdown__item"),
    ]
      .find((o) => o.textContent?.trim() === "不限")!
      .click();
    await flush();
    expect(toggle.textContent).toContain("已设 1 组");
    expect(document.querySelector(".brush-summary")?.textContent).toContain("1 组低收益规则");

    document.querySelector<HTMLButtonElement>("[data-testid=brush-save]")!.click();
    await vi.waitFor(() => expect(api.create).toHaveBeenCalledTimes(1));
    expect(api.create.mock.calls[0][0].low_yield_rules).toEqual([
      {
        name: "慢种",
        window_min: 45,
        max_upload_kbs: 50,
        min_seeds: 10,
        min_size_gb: 0,
        max_size_gb: 0,
        progress: "",
      },
    ]);

    // 收起再展开过，按钮是新的一个
    const add2 = document.querySelector<HTMLButtonElement>("[data-testid=brush-ly-add]")!;
    for (let i = 0; i < 10; i++) add2.click();
    await flush();
    expect(rulesEl()).toHaveLength(5);
    expect(add2.disabled).toBe(true);
  });

  it("最小体积大于最大体积：不保存，展开并说明第几组", async () => {
    await mountPage([task({ low_yield_rules: [RULE] })]);
    await vi.waitFor(() =>
      expect(document.querySelector("[aria-label='编辑 HDSky 刷流']")).not.toBeNull(),
    );
    await openDialog(() =>
      document.querySelector<HTMLButtonElement>("[aria-label='编辑 HDSky 刷流']")!.click(),
    );
    document.querySelector<HTMLButtonElement>("[data-testid=brush-ly-toggle]")!.click();
    await flush();
    await setNumber("第 1 组：最大体积（GB）", 20);
    document.querySelector<HTMLButtonElement>("[data-testid=brush-ly-toggle]")!.click();
    await flush();
    expect(rulesEl()).toHaveLength(0);
    document.querySelector<HTMLButtonElement>("[data-testid=brush-save]")!.click();
    await vi.waitFor(() =>
      expect(ui.warning).toHaveBeenCalledWith("低收益规则组第 1 组的最小体积不能大于最大体积"),
    );
    expect(api.update).not.toHaveBeenCalled();
    expect(rulesEl()).toHaveLength(1);
  });

  it("编辑：收起时列出每组的说明；保存与开关都把规则组原样带回，改编辑框不动列表里的任务", async () => {
    const t = task({
      low_yield_rules: [RULE, { ...RULE, name: "", min_size_gb: 0, progress: "" }],
    });
    await mountPage([t]);
    api.update.mockImplementation((_id: number, body: unknown) =>
      Promise.resolve({ ...t, ...(body as object) }),
    );
    await vi.waitFor(() =>
      expect(document.querySelector("[aria-label='编辑 HDSky 刷流']")).not.toBeNull(),
    );
    await openDialog(() =>
      document.querySelector<HTMLButtonElement>("[aria-label='编辑 HDSky 刷流']")!.click(),
    );
    const list = document.querySelector("[data-testid=brush-ly-list]")?.textContent ?? "";
    expect(list).toContain("大包慢种：最近 20 分钟平均上传低于 1024 KB/s，40 GB 以上，下载中");
    expect(list).toContain("第 2 组：最近 20 分钟平均上传低于 1024 KB/s");
    document.querySelector<HTMLButtonElement>("[data-testid=brush-ly-toggle]")!.click();
    await flush();
    await setNumber("第 1 组：时间窗（分钟）", 60);
    expect(t.low_yield_rules[0]!.window_min, "编辑框里改的是复制出来的").toBe(20);
    document.querySelector<HTMLButtonElement>("[data-testid=brush-save]")!.click();
    await vi.waitFor(() => expect(api.update).toHaveBeenCalledTimes(1));
    expect(api.update.mock.calls[0][1].low_yield_rules[0].window_min).toBe(60);
    expect(api.update.mock.calls[0][1].low_yield_rules).toHaveLength(2);
    await vi.waitFor(() => expect(ui.success).toHaveBeenCalledWith("已保存"));
  });

  it("别的入口存的小数阈值：展开编辑框不改它，保存原样带回", async () => {
    // 接口只要求平均上传大于 0；输入框以前写着 min 1、取整，一展开就把 0.3 改成 1（删得更多）
    const t = task({ low_yield_rules: [{ ...RULE, max_upload_kbs: 0.3 }] });
    await mountPage([t]);
    api.update.mockImplementation((_id: number, body: unknown) =>
      Promise.resolve({ ...t, ...(body as object) }),
    );
    await vi.waitFor(() =>
      expect(document.querySelector("[aria-label='编辑 HDSky 刷流']")).not.toBeNull(),
    );
    await openDialog(() =>
      document.querySelector<HTMLButtonElement>("[aria-label='编辑 HDSky 刷流']")!.click(),
    );
    document.querySelector<HTMLButtonElement>("[data-testid=brush-ly-toggle]")!.click();
    await flush();
    const box = document.querySelector<HTMLInputElement>(
      "input[aria-label='第 1 组：平均上传低于（KB/s）']",
    );
    expect(box?.value).toBe("0.3");
    document.querySelector<HTMLButtonElement>("[data-testid=brush-save]")!.click();
    await vi.waitFor(() => expect(api.update).toHaveBeenCalledTimes(1));
    expect(api.update.mock.calls[0][1].low_yield_rules[0].max_upload_kbs).toBe(0.3);
  });

  it("开关只翻 enabled：规则组原样带回", async () => {
    const t = task({ low_yield_rules: [RULE] });
    await mountPage([t]);
    api.update.mockImplementation((_id: number, body: unknown) =>
      Promise.resolve({ ...t, ...(body as object) }),
    );
    await vi.waitFor(() => expect(document.querySelector(".el-switch")).not.toBeNull());
    document.querySelector<HTMLElement>(".el-switch")!.click();
    await vi.waitFor(() => expect(api.update).toHaveBeenCalledTimes(1));
    expect(api.update.mock.calls[0][1].low_yield_rules).toEqual([RULE]);
  });
});

/*
 * 删除任务时选留下的种子怎么办（2026-11-01 用户决定）：交给自动删种（默认），或者保留（加 pt-tools-keep）。
 * 保留时有种子保留失败，接口回 502 和保留失败的种子：对话框不关，列出是哪几个。
 */
describe("删除刷流任务", () => {
  const dialog = () => document.querySelector<HTMLElement>("[data-testid=brush-delete-dialog]");
  const choice = (value: string) =>
    dialog()!.querySelector<HTMLInputElement>(`input[type=radio][value=${value}]`);
  const confirmBtn = () =>
    document.querySelector<HTMLButtonElement>("[data-testid=brush-delete-confirm]")!;
  /** 对话框开着：它的遮罩没有被 v-show 藏起来 */
  const dialogOpen = () => {
    const overlay = dialog()?.closest<HTMLElement>(".el-overlay");
    return Boolean(overlay) && overlay!.style.display !== "none";
  };

  async function openDelete(name = "HDSky 刷流") {
    const sel = `[aria-label='删除 ${name}']`;
    await vi.waitFor(() => expect(document.querySelector(sel)).not.toBeNull());
    await flush();
    document.querySelector<HTMLButtonElement>(sel)!.click();
    await vi.waitFor(() => expect(dialog()).not.toBeNull());
    await vi.waitFor(() => expect(dialogOpen()).toBe(true));
  }

  it("两个选项写明后果，默认交给自动删种：发出 torrents=handover", async () => {
    await mountPage([task()]);
    api.remove.mockResolvedValue({ success: true });
    await openDelete();
    const text = dialog()!.textContent ?? "";
    expect(text).toContain("名下 3 个在做的种子");
    expect(text).toContain("交给自动删种");
    expect(text).toContain("按自动删种的规则处理");
    expect(text).toContain("保留这些种子（加 pt-tools-keep，自动删除都跳过它们）");
    expect(text).toContain("任务不删");
    expect(choice("handover")!.checked).toBe(true);
    expect(choice("keep")!.checked).toBe(false);

    confirmBtn().click();
    await vi.waitFor(() => expect(api.remove).toHaveBeenCalledWith(1, "handover"));
    await vi.waitFor(() =>
      expect(ui.success).toHaveBeenCalledWith("已删除，留下的 3 个种子交给自动删种"),
    );
    await vi.waitFor(() => expect(api.list).toHaveBeenCalledTimes(2));
    await vi.waitFor(() => expect(dialogOpen()).toBe(false));
  });

  it("选保留：发出 torrents=keep，成功后写明保留了几个", async () => {
    await mountPage([task()]);
    api.remove.mockResolvedValue({ success: true, kept: 2, missing: 1 });
    await openDelete();
    choice("keep")!.click();
    await vi.waitFor(() => expect(choice("keep")!.checked).toBe(true));
    confirmBtn().click();
    await vi.waitFor(() => expect(api.remove).toHaveBeenCalledWith(1, "keep"));
    await vi.waitFor(() =>
      expect(ui.success).toHaveBeenCalledWith("已删除，2 个种子已保留，1 个已不在下载器里"),
    );
  });

  it("保留时有种子保留失败：对话框不关，列出是哪几个，任务列表刷新", async () => {
    const { ApiError } = await import("@/api");
    await mountPage([task()]);
    api.remove.mockRejectedValue(
      new ApiError(
        502,
        JSON.stringify({
          success: false,
          error: "有 1 个种子保留失败，任务没有删除",
          kept: 2,
          failed: [
            {
              title: "Fake.Movie.2026",
              info_hash: "abc",
              downloader_id: 2,
              downloader_name: "qb-main",
              message: "加保留标签失败: boom",
            },
          ],
        }),
      ),
    );
    await openDelete();
    choice("keep")!.click();
    await vi.waitFor(() => expect(choice("keep")!.checked).toBe(true));
    confirmBtn().click();
    await vi.waitFor(() =>
      expect(document.querySelector("[data-testid=brush-delete-failed]")).not.toBeNull(),
    );
    const failed = document.querySelector("[data-testid=brush-delete-failed]")!.textContent ?? "";
    expect(failed).toContain("有 1 个种子保留失败，任务没有删除");
    expect(failed).toContain("已经加上保留标签的 2 个保持保留");
    expect(failed).toContain("改选「交给自动删种」");
    expect(failed).toContain("Fake.Movie.2026（qb-main）：加保留标签失败: boom");
    expect(ui.error).not.toHaveBeenCalled();
    expect(ui.success).not.toHaveBeenCalled();
    expect(dialogOpen()).toBe(true);
    await vi.waitFor(() => expect(api.list).toHaveBeenCalledTimes(2));

    // 改选交给自动删种：删掉，失败列表不再留着
    api.remove.mockResolvedValue({ success: true });
    choice("handover")!.click();
    await vi.waitFor(() => expect(choice("handover")!.checked).toBe(true));
    confirmBtn().click();
    await vi.waitFor(() => expect(api.remove).toHaveBeenLastCalledWith(1, "handover"));
    await vi.waitFor(() => expect(dialogOpen()).toBe(false));
  });

  it("交给自动删种时恢复不了刷流暂停的种子（#932 P3）：对话框不关，写明是恢复失败", async () => {
    const { ApiError } = await import("@/api");
    await mountPage([task()]);
    api.remove.mockRejectedValue(
      new ApiError(
        502,
        JSON.stringify({
          success: false,
          error: "有 1 个刷流暂停的种子没能恢复下载，任务没有删除",
          failed: [
            {
              title: "Fake.Movie.2026",
              info_hash: "abc",
              downloader_id: 2,
              downloader_name: "qb-main",
              message: "没能恢复下载：下载器不可用",
            },
          ],
        }),
      ),
    );
    await openDelete();
    confirmBtn().click();
    await vi.waitFor(() =>
      expect(document.querySelector("[data-testid=brush-delete-failed]")).not.toBeNull(),
    );
    const failed = document.querySelector("[data-testid=brush-delete-failed]")!.textContent ?? "";
    expect(failed).toContain("1 个刷流暂停的种子没能恢复下载，任务没有删除");
    expect(failed).not.toContain("保留失败");
    expect(failed).toContain("Fake.Movie.2026（qb-main）：没能恢复下载：下载器不可用");
    expect(dialogOpen()).toBe(true);
  });

  it("等回应时关掉对话框、打开了另一个任务的：晚到的保留失败不落到另一个任务的对话框里", async () => {
    const { ApiError } = await import("@/api");
    await mountPage([task(), task({ id: 2, name: "MT 刷流", site_name: "mteam" })]);
    let reject!: (e: unknown) => void;
    api.remove.mockImplementation(
      () =>
        new Promise((_resolve, rej) => {
          reject = rej;
        }),
    );
    await openDelete();
    choice("keep")!.click();
    await vi.waitFor(() => expect(choice("keep")!.checked).toBe(true));
    confirmBtn().click();
    await vi.waitFor(() => expect(api.remove).toHaveBeenCalledWith(1, "keep"));
    [...dialog()!.querySelectorAll("button")]
      .find((b) => b.textContent?.trim() === "取消")!
      .click();
    await vi.waitFor(() => expect(dialogOpen()).toBe(false));
    await openDelete("MT 刷流");
    expect(dialog()!.textContent).toContain("删除任务「MT 刷流」");

    reject(
      new ApiError(
        502,
        JSON.stringify({
          success: false,
          kept: 0,
          failed: [{ title: "x", info_hash: "x", downloader_id: 2, message: "boom" }],
        }),
      ),
    );
    await vi.waitFor(() => expect(api.list).toHaveBeenCalledTimes(2));
    await flush();
    expect(document.querySelector("[data-testid=brush-delete-failed]")).toBeNull();
    expect(dialogOpen()).toBe(true);
    expect(dialog()!.textContent).toContain("删除任务「MT 刷流」");
  });

  it("别的错误（例如任务正在运行一轮）：照接口的话提示", async () => {
    const { ApiError } = await import("@/api");
    await mountPage([task()]);
    api.remove.mockRejectedValue(new ApiError(409, "刷流任务正在运行，请稍后再试"));
    await openDelete();
    confirmBtn().click();
    await vi.waitFor(() => expect(ui.error).toHaveBeenCalledWith("刷流任务正在运行，请稍后再试"));
    expect(document.querySelector("[data-testid=brush-delete-failed]")).toBeNull();
  });

  it("名下没有在做的种子：不给选项，直接删", async () => {
    await mountPage([task({ active_count: 0, downloading_count: 0, active_size_bytes: 0 })]);
    api.remove.mockResolvedValue({ success: true });
    await openDelete();
    expect(dialog()!.querySelector("input[type=radio]")).toBeNull();
    expect(dialog()!.textContent).toContain("名下现在没有在做的种子");
    confirmBtn().click();
    await vi.waitFor(() => expect(api.remove).toHaveBeenCalledWith(1, "handover"));
    await vi.waitFor(() => expect(ui.success).toHaveBeenCalledWith("已删除"));
  });
});

describe("按保存目录检查空间", () => {
  const inspect = () =>
    document.querySelector<HTMLButtonElement>("[data-testid=path-space-check]")!;
  const save = () => document.querySelector<HTMLButtonElement>("[data-testid=brush-save]")!.click();
  const snapshot = {
    free_bytes: 200 * GB,
    pending_bytes: 30 * GB,
    reserved_bytes: 5 * GB,
    floor_bytes: 80 * GB,
    available_bytes: 85 * GB,
    volume_group: "group-a",
  };
  async function open() {
    await mountPage([task({ save_path: "/one", path_space: true })]);
    const edit = () => document.querySelector<HTMLButtonElement>("[aria-label='编辑 HDSky 刷流']");
    await vi.waitFor(() => expect(edit()).toBeTruthy());
    edit()!.click();
    await vi.waitFor(() => expect(inspect()).toBeTruthy());
  }
  async function path(value: string) {
    const el = document.querySelector<HTMLInputElement>(
      "[data-testid=brush-save-path] input, input[data-testid=brush-save-path]",
    )!;
    el.value = value;
    el.dispatchEvent(new Event("input"));
    await flush();
  }
  async function select(name: string) {
    const el = document.querySelector<HTMLElement>("[data-testid=brush-downloader]")!;
    (el.querySelector<HTMLElement>(".el-select__wrapper") ?? el).click();
    const id = el.querySelector("input")!.getAttribute("aria-controls")!;
    const item = () =>
      [
        ...(document
          .getElementById(id)
          ?.querySelectorAll<HTMLElement>(".el-select-dropdown__item") ?? []),
      ].find((el) => el.textContent?.trim() === name);
    await vi.waitFor(() => expect(item()).toBeTruthy());
    item()!.click();
    await flush();
  }
  it("新任务打开按目录模式后提交已有路径，不点检测也可先保存关闭的任务", async () => {
    await mountPage([]);
    api.create.mockResolvedValue(task({ id: 9, enabled: false }));
    await vi.waitFor(() => expect(document.body.textContent).toContain("任务默认关闭"));
    await flush();
    button("新建任务").click();
    const box = () => document.querySelector<HTMLElement>("[data-testid=brush-path-space]");
    await vi.waitFor(() => expect(box()).toBeTruthy());
    box()!.querySelector<HTMLInputElement>("input")!.click();
    await path(" /data/brush ");
    expect(inspect()).toBeTruthy();
    save();
    await vi.waitFor(() =>
      expect(api.create).toHaveBeenCalledWith(
        expect.objectContaining({ save_path: "/data/brush", path_space: true, enabled: false }),
      ),
    );
    expect(api.pathSpace).not.toHaveBeenCalled();
  });
  it("检查显示卷组、可用、下载待占用、预留、保护线与可刷量，切换目录即清除旧值", async () => {
    await open();
    api.pathSpace.mockResolvedValueOnce(snapshot);
    inspect().click();
    await vi.waitFor(() => expect(document.body.textContent).toContain("group-a"));
    expect(api.pathSpace.mock.calls[0].slice(0, 2)).toEqual([2, "/one"]);
    const panel = document.querySelector("[data-testid=path-space-info]")!;
    for (const n of [200, 30, 5, 80, 85]) expect(panel.textContent).toContain(n + " GB");
    await path("/second");
    expect(document.body.textContent).not.toContain("group-a");
    api.pathSpace.mockRejectedValueOnce(new Error("需要 qBittorrent 5.3"));
    inspect().click();
    await vi.waitFor(() =>
      expect(document.querySelector("[data-testid=path-space-error]")?.textContent).toContain(
        "需要 qBittorrent 5.3",
      ),
    );
    expect(document.querySelector("[data-testid=path-space-info]")).toBeNull();
    api.pathSpace.mockResolvedValueOnce({ ...snapshot, available_bytes: 0, volume_group: "" });
    inspect().click();
    await vi.waitFor(() =>
      expect(document.querySelector("[data-testid=path-space-info]")?.textContent).toContain("0 B"),
    );
    expect(document.body.textContent).toContain("未分组");
    api.update.mockResolvedValueOnce(task());
    save();
    await vi.waitFor(() => expect(api.update).toHaveBeenCalled());
    expect(api.update.mock.calls[0][1]).toMatchObject({ path_space: true, save_path: "/second" });
  });
  it("空目录、相对路径和上级引用均不能检测和保存", async () => {
    await open();
    for (const value of [
      "",
      "folder",
      "/path/../other",
      "//media",
      "D:folder",
      "/" + "a".repeat(500),
    ]) {
      await path(value);
      expect(inspect().disabled).toBe(true);
      save();
      expect(ui.warning).toHaveBeenCalledWith(expect.stringContaining("绝对路径"));
      expect(api.update).not.toHaveBeenCalled();
      ui.warning.mockClear();
    }
    for (const value of ["/home/dl", "C:\\Download", "\\\\nas\\media"]) {
      await path(value);
      expect(inspect().disabled).toBe(false);
    }
  });
  it("换到另一个下载器，晚到的探测结果不覆盖新选择，Transmission 不保留按路径选项", async () => {
    await open();
    let complete!: (data: typeof snapshot) => void;
    api.pathSpace.mockReturnValueOnce(
      new Promise((r) => {
        complete = r;
      }),
    );
    inspect().click();
    await flush();
    await select("qb-other");
    complete(snapshot);
    await flush();
    expect(document.body.textContent).not.toContain("group-a");
    await select("tr");
    expect(document.querySelector("[data-testid=brush-path-space]")).toBeNull();
    api.update.mockResolvedValueOnce(task());
    save();
    await vi.waitFor(() => expect(api.update).toHaveBeenCalled());
    expect(api.update.mock.calls[0][1]).toMatchObject({ downloader_id: 3, path_space: false });
  });
});
