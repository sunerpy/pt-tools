/*
 * 钉子：分享率保护在网页上的文案与计算（utils/ratioGuard.ts）。
 * 保存只发改了的字段、两种信号都关时先拦住、走势按时间分格、首页待处理补上这一类、检测结果与 RSS 面板的那一句。
 */
import { describe, expect, it } from "vitest";

import { ApiError, type RatioGuardSettings, type RatioGuardSiteStatus } from "@/api";
import {
  guardErrorText,
  guardSettingsError,
  guardSettingsPatch,
  guardTrend,
  isNotTripped,
  lastCheckText,
  pausedText,
  RATIO_GUARD_SETTINGS_PATH,
  rssGuardText,
  siteGuardState,
  SKIP_LEDGER_PARTIAL,
  stoppedText,
  tripSignature,
  withGuardTodo,
} from "./ratioGuard";

const GiB = 1024 ** 3;

function settings(over: Partial<RatioGuardSettings> = {}): RatioGuardSettings {
  return {
    enabled: true,
    billable_enabled: true,
    billable_gib: 50,
    ratio_drop_enabled: true,
    ratio_drop_pct: 15,
    window_hours: 24,
    interval_min: 60,
    channel_ids: [],
    ...over,
  };
}

function site(over: Partial<RatioGuardSiteStatus> = {}): RatioGuardSiteStatus {
  return {
    site: "hdsky",
    name: "HDSky",
    state: "ok",
    disabled: false,
    active: true,
    entrances: { brush: 0, rss: 0, free_watch: 0, subscriptions: 0 },
    paused: 0,
    pause_pending: 0,
    resume_pending: 0,
    samples: [],
    ...over,
  };
}

describe("保存只发改了的字段", () => {
  it("没改时是空对象；改了哪几项就只发哪几项", () => {
    expect(guardSettingsPatch(settings(), settings())).toEqual({});
    expect(
      guardSettingsPatch(settings(), settings({ billable_gib: 20, interval_min: 30 })),
    ).toEqual({ billable_gib: 20, interval_min: 30 });
    expect(guardSettingsPatch(settings(), settings({ enabled: false }))).toEqual({
      enabled: false,
    });
  });

  it("通知通道按集合比：只换了顺序不算改；改了就发去重后的整份", () => {
    expect(
      guardSettingsPatch(settings({ channel_ids: [3, 1] }), settings({ channel_ids: [1, 3] })),
    ).toEqual({});
    expect(
      guardSettingsPatch(settings({ channel_ids: [1] }), settings({ channel_ids: [1, 2, 2] })),
    ).toEqual({ channel_ids: [1, 2] });
    expect(guardSettingsPatch(settings({ channel_ids: [1] }), settings())).toEqual({
      channel_ids: [],
    });
  });

  it("总开关开着、两种信号都关：先拦住（后端会回 400）；总开关关着时不拦", () => {
    const both = { billable_enabled: false, ratio_drop_enabled: false };
    expect(guardSettingsError(settings(both))).toBe("开启分享率保护时至少要看一种信号");
    expect(guardSettingsError(settings({ ...both, enabled: false }))).toBe("");
    expect(guardSettingsError(settings({ billable_enabled: false }))).toBe("");
  });
});

describe("接口错误", () => {
  it("取出 {error} 里的那句；不是 JSON 时原样用；409 是已经恢复了", () => {
    const e = new ApiError(
      400,
      '{"success":false,"error":"分享率保护设置有误：窗口应为 6–72 小时"}',
    );
    expect(guardErrorText(e, "x")).toBe("分享率保护设置有误：窗口应为 6–72 小时");
    expect(guardErrorText(new Error("boom"), "x")).toBe("boom");
    expect(guardErrorText(null, "请求失败")).toBe("请求失败");
    expect(isNotTripped(new ApiError(409, "{}"))).toBe(true);
    expect(isNotTripped(new ApiError(500, "{}"))).toBe(false);
  });
});

describe("站点状态", () => {
  it("已触发在先，其次是总开关、单站开关", () => {
    const on = { enabled: true };
    expect(siteGuardState(site({ state: "tripped" }), { enabled: false })).toEqual({
      label: "已触发",
      tone: "dang",
    });
    expect(siteGuardState(site(), { enabled: false }).label).toBe("保护已关闭");
    expect(siteGuardState(site({ disabled: true }), on).label).toBe("本站已关闭");
    expect(siteGuardState(site(), on)).toEqual({ label: "检测中", tone: "ok" });
  });

  it("暂停了几个种子、停了哪些入口", () => {
    expect(pausedText(site())).toBe("");
    expect(pausedText(site({ paused: 3, pause_pending: 1 }))).toBe(
      "暂停了 3 个在下载的种子，1 个还没暂停成，之后自动重试",
    );
    expect(stoppedText({ brush: 1, rss: 2, free_watch: 0, subscriptions: 0 })).toBe(
      "刷流（1 个任务）、RSS（2 条）、网页、App、MCP、AI 助手与 qB 兼容入口的推送、下载器页面添加",
    );
  });

  it("最近一次检测：正常、没判断（没读到的下载器去重）、触发、还没检测", () => {
    const at = "2026-12-18T02:00:00Z";
    const metrics = {
      window_hours: 24,
      baseline_at: at,
      at,
      billed_bytes: 3 * GiB,
      expected_bytes: 2 * GiB,
      unexplained_bytes: GiB,
      ratio_before: 2,
      ratio_now: 2,
      ratio_adjusted: 2,
      drop_pct: 0,
      threshold_bytes: 50 * GiB,
      threshold_pct: 15,
      ledger_partial: false,
    };
    expect(lastCheckText(site({ last_check: { at, evaluated: true, metrics } }))).toContain(
      "正常：24 小时内站点计费下载 3 GB，pt-tools 预计 2 GB",
    );
    const partial = lastCheckText(
      site({
        last_check: {
          at,
          evaluated: false,
          skip: SKIP_LEDGER_PARTIAL,
          metrics: { ...metrics, ledger_partial: true, missing: ["tr", "tr"] },
        },
      }),
    );
    expect(partial).toContain("有下载器没读到，这次不判断（没读到：tr）");
    expect(
      lastCheckText(
        site({ last_check: { at, evaluated: true, signal: "billable", reason: "多出 1.4 TB" } }),
      ),
    ).toContain("触发：多出 1.4 TB");
    expect(lastCheckText(site())).toBe("还没有样本：站点数据同步一次以后开始记");
    expect(lastCheckText(site({ last_sample_at: at }))).toContain("还没有检测，最近的样本在");
  });
});

describe("走势", () => {
  it("按 3 小时一格：相邻样本的增量记到后一个样本的格子，负增量按 0，分享率沿用上一格", () => {
    const now = Date.parse("2026-12-18T12:00:00Z");
    const at = (h: number) => new Date(now - h * 3_600_000).toISOString();
    const t = guardTrend(
      [
        { at: at(10), site_uploaded: 200, site_downloaded: 100, pt_billable: 0, pt_free: 0 },
        { at: at(7), site_uploaded: 200, site_downloaded: 150, pt_billable: 20, pt_free: 0 },
        // 站点改数：下载量回退，不算负增量
        { at: at(4), site_uploaded: 200, site_downloaded: 140, pt_billable: 20, pt_free: 0 },
        { at: at(1), site_uploaded: 300, site_downloaded: 200, pt_billable: 30, pt_free: 0 },
      ],
      now,
    );
    expect(t.billed).toHaveLength(24);
    expect(t.billed.slice(-4)).toEqual([0, 50, 0, 60]);
    expect(t.expected.slice(-4)).toEqual([0, 20, 0, 10]);
    expect(t.billedTotal).toBe(110);
    expect(t.expectedTotal).toBe(30);
    // 第一个样本以前的格子不画分享率
    expect(t.ratio).toHaveLength(4);
    expect(t.ratio[t.ratio.length - 1]).toBe(1.5);
    expect(t.ratioNow).toBe(1.5);
  });

  it("没有样本：都是 0，分享率为空", () => {
    const t = guardTrend([], Date.now());
    expect(t.billedTotal).toBe(0);
    expect(t.ratio).toEqual([]);
    expect(t.ratioNow).toBeNull();
  });
});

describe("首页待处理", () => {
  const tripped = site({
    state: "tripped",
    signal: "billable",
    signal_label: "计费下载异常",
    reason: "24 小时内多出 1.4 TB",
  });

  it("在最前面补一个 chip，每个站点一行，去全局设置的分享率保护", () => {
    const block = {
      data: {
        groups: [
          {
            kind: "backup" as const,
            count: 1,
            label: "备份 3 天没成功",
            target: "/global",
            tone: "warn" as const,
          },
        ],
        items: [],
      },
    };
    const out = withGuardTodo(block, [tripped])!;
    expect(out.data!.groups.map((g) => g.label)).toEqual([
      "HDSky 分享率保护已触发",
      "备份 3 天没成功",
    ]);
    expect(out.data!.groups[0]).toMatchObject({
      kind: "ratio_guard",
      count: 1,
      tone: "dang",
      target: RATIO_GUARD_SETTINGS_PATH,
    });
    expect(out.data!.items[0]).toMatchObject({
      kind: "ratio_guard",
      title: "HDSky 分享率保护已触发",
      detail: "计费下载异常：24 小时内多出 1.4 TB",
    });
    const two = withGuardTodo(block, [
      tripped,
      site({ site: "ssd", name: "SSD", state: "tripped" }),
    ]);
    expect(two!.data!.groups[0]!.label).toBe("2 个站点分享率保护已触发");
  });

  it("首页的数据还没到、没有触发的站点：原样返回；/api/home 的待处理取不到时仍补上", () => {
    expect(withGuardTodo(null, [tripped])).toBeNull();
    const block = { data: { groups: [], items: [] } };
    expect(withGuardTodo(block, [])).toBe(block);
    const failed = withGuardTodo({ data: null, error: "数据库忙" }, [tripped])!;
    expect(failed.error).toBe("数据库忙");
    expect(failed.data!.groups).toHaveLength(1);
  });
});

describe("其他", () => {
  it("提示条关掉记住的是站点与触发时间", () => {
    const a = site({ site: "b", tripped_at: "2026-12-18T01:00:00Z" });
    const b = site({ site: "a", tripped_at: "2026-12-18T02:00:00Z" });
    expect(tripSignature([a, b])).toBe("a@2026-12-18T02:00:00Z,b@2026-12-18T01:00:00Z");
  });

  it("RSS 任务面板那一句", () => {
    expect(
      rssGuardText({ site: "hdsky", name: "HDSky", jobs: 2, tripped_at: "", message: "" }),
    ).toBe("分享率保护已停止 HDSky 的 RSS：2 个订阅每一轮都跳过，恢复保护以后照常拉取");
  });
});
