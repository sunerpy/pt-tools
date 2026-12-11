import { describe, expect, it } from "vitest";

import { ApiError, type BrushTask } from "@/api";

import {
  DAY_TYPES,
  DISABLED_STOP_REASON,
  brushDeletedText,
  calendarNote,
  brushDeleteFailure,
  brushPausedReason,
  brushRunDuration,
  brushRunStatus,
  brushRunTrigger,
  brushSectionFor,
  brushStepKind,
  configOf,
  dayPreviewText,
  defaultBrushConfig,
  defaultLowYieldRule,
  discountLabel,
  hasBrushSection,
  limitSummary,
  lowYieldProblem,
  lowYieldSummary,
  MAX_LOW_YIELD_RULES,
  MAX_PAUSE_DATES,
  MAX_RUN_WINDOWS,
  nextRunAt,
  pauseDatesProblem,
  pauseRangeText,
  removalSummary,
  runMessage,
  serializePauseDates,
  serializeWindows,
  taskDiscounts,
  usesCalendar,
  weekPreview,
  windowEndTag,
  windowModeOf,
  windowProblem,
  windowRows,
} from "./brush";

describe("brushSectionFor", () => {
  it("只有 M-Team 有分区：空值按综合区，别的站点一律为空", () => {
    expect(hasBrushSection("mteam")).toBe(true);
    expect(hasBrushSection("hdsky")).toBe(false);
    expect(brushSectionFor("mteam", "")).toBe("normal");
    expect(brushSectionFor("mteam", "all")).toBe("all");
    expect(brushSectionFor("hdsky", "adult")).toBe("");
  });
});

describe("brush utils", () => {
  it("默认配置：关闭、只收免费、排除 H&R、免费到期未完成就删", () => {
    const c = defaultBrushConfig();
    expect(c.enabled).toBe(false);
    expect(taskDiscounts(c.discounts)).toEqual(["FREE", "2XFREE"]);
    expect(c.exclude_hr).toBe(true);
    expect(c.remove_free_expired_incomplete).toBe(true);
    expect(c.max_downloading).toBe(3);
  });

  it("优惠类型：空串按只收免费，大小写不敏感", () => {
    expect(taskDiscounts("")).toEqual(["FREE", "2XFREE"]);
    expect(taskDiscounts(" free, percent_50 ")).toEqual(["FREE", "PERCENT_50"]);
    expect(discountLabel("2xfree")).toBe("2x 免费");
    expect(discountLabel("WEIRD")).toBe("WEIRD");
    expect(discountLabel("none")).toBe("无优惠");
  });

  it("删种与限额的说明", () => {
    const c = defaultBrushConfig();
    expect(removalSummary(c)).toBe("免费到期时尚未下完");
    c.remove_free_expired_incomplete = false;
    expect(removalSummary(c)).toBe("不会自动删种");
    c.remove_ratio = 3;
    c.remove_low_speed_kbs = 50;
    expect(removalSummary(c)).toBe("分享率到 3、30 分钟平均上传低于 50 KB/s");
    c.max_total_size_gb = 500;
    expect(limitSummary(c)).toBe("同时下载 3 个 · 任务总体积 500 GB");
    c.smart_replace = true;
    expect(limitSummary(c)).toBe("同时下载 3 个 · 任务总体积 500 GB · 择优刷流");
    c.max_total_size_gb = 0;
    expect(limitSummary(c), "没有总体积上限时不会换").toBe("同时下载 3 个");
  });

  it("运行结果的提示：出错时优先报错误", () => {
    const r = {
      task_id: 1,
      sampled: 2,
      removed: 1,
      gone: 0,
      listed: 40,
      eligible: 3,
      added: 2,
      list_read: true,
      stopped: "同时下载已有 3 个，达到上限",
    };
    expect(runMessage(r)).toEqual({
      tone: "ok",
      text: "列表 40 个，符合条件 3 个，加入 2 个；删除 1 个；同时下载已有 3 个，达到上限",
    });
    expect(runMessage({ ...r, errors: ["下载失败"] }).tone).toBe("warn");
    expect(runMessage(r, "站点 502").tone).toBe("error");
  });

  it("没读列表的一轮不写「列表 0 个」；关闭的任务立即运行用黄色提示，告诉用户打开开关", () => {
    const r = {
      task_id: 1,
      sampled: 2,
      removed: 0,
      gone: 0,
      listed: 0,
      eligible: 0,
      added: 0,
      list_read: false,
    };
    const disabled = { ...r, stopped: DISABLED_STOP_REASON };
    expect(DISABLED_STOP_REASON).toBe("任务已关闭，不加种");
    expect(runMessage(disabled)).toEqual({
      tone: "warn",
      text: "任务没有开启：这一轮只处理了已加入的种子，没读列表、不加种。打开开关后才会加种",
    });
    expect(runMessage({ ...disabled, removed: 2 })).toEqual({
      tone: "warn",
      text: "任务没有开启：这一轮只处理了已加入的种子，没读列表、不加种；删除 2 个。打开开关后才会加种",
    });
    // 开着的任务开始时就到了限额：正常现象，照旧是成功提示
    expect(runMessage({ ...r, stopped: "同时下载已有 3 个，达到上限" })).toEqual({
      tone: "ok",
      text: "同时下载已有 3 个，达到上限；这一轮没读列表",
    });
    expect(runMessage({ ...r, errors: ["下载器不可用"] }).text).toBe(
      "这一轮没读列表；1 个错误：下载器不可用",
    );
    // 读完列表的一轮照常写计数，停止原因写在后面（只看这一轮读没读列表，不看原因的文字）
    expect(runMessage({ ...disabled, list_read: true, listed: 5 })).toEqual({
      tone: "ok",
      text: "列表 5 个，符合条件 0 个，加入 0 个；任务已关闭，不加种",
    });
  });

  it("一个都不符合时写出前两条原因，H&R 要求未知时提示去站点设置填写（#727）", () => {
    const r = {
      task_id: 1,
      sampled: 0,
      removed: 0,
      gone: 0,
      listed: 38,
      eligible: 0,
      added: 0,
      list_read: true,
      rejected: [
        { reason: "H&R 要求的做种时长未知", count: 36 },
        { reason: "优惠类型 50% 不在允许范围", count: 1 },
        { reason: "优惠已到期", count: 1 },
      ],
    };
    expect(runMessage(r).text).toBe(
      "列表 38 个，符合条件 0 个，加入 0 个；不符合的原因：H&R 要求的做种时长未知 36 个、优惠类型 50% 不在允许范围 1 个（可以在站点设置里填写 H&R 做种要求）",
    );
    expect(runMessage({ ...r, eligible: 2 }).text).toBe("列表 38 个，符合条件 2 个，加入 0 个");
    // #941：主要原因是普通种不在允许范围时，提示勾上「无优惠」
    const none = { ...r, rejected: [{ reason: "优惠类型 无优惠 不在允许范围", count: 37 }] };
    expect(runMessage(none).text).toBe(
      "列表 38 个，符合条件 0 个，加入 0 个；不符合的原因：优惠类型 无优惠 不在允许范围 37 个（要收没有优惠的普通种，把「无优惠」加进优惠类型，手机上填 NONE）",
    );
  });

  it("配置从任务里取回，下次运行时间按间隔算", () => {
    const task = {
      ...defaultBrushConfig(),
      id: 3,
      name: "x",
      last_run_at: "2026-10-06T10:00:00Z",
      interval_min: 10,
    } as BrushTask;
    expect(configOf(task).name).toBe("x");
    expect(configOf(task)).not.toHaveProperty("id");
    expect(nextRunAt(task)).toBe(Date.parse("2026-10-06T10:10:00Z"));
    expect(nextRunAt({ ...task, last_run_at: undefined })).toBeNull();
  });
});

describe("运行时段（#932）", () => {
  const brushTask = (over: Partial<BrushTask> = {}) =>
    ({ ...defaultBrushConfig(), id: 3, name: "x", ...over }) as BrushTask;

  it("默认没有时段、按「时段内加种」；老任务的空模式也按时段内加种", () => {
    const c = defaultBrushConfig();
    expect(c.run_windows).toEqual([]);
    expect(c.run_window_mode).toBe("inside");
    expect(windowModeOf("")).toBe("inside");
    expect(windowModeOf(undefined)).toBe("inside");
    expect(windowModeOf("outside")).toBe("outside");
    expect(configOf(brushTask({ run_window_mode: "" })).run_window_mode).toBe("inside");
  });

  it("取回配置时时段整份复制：改编辑框里的不动列表里的任务", () => {
    const t = brushTask({ run_windows: [{ days: [1, 2], start: "17:30", end: "02:00" }] });
    const c = configOf(t);
    expect(c.run_windows).toEqual(t.run_windows);
    c.run_windows[0]!.days.push(3);
    c.run_windows[0]!.start = "09:00";
    expect(t.run_windows).toEqual([{ days: [1, 2], start: "17:30", end: "02:00" }]);
  });

  it("编辑框里「每天」是 7 天都选中，保存时写回空数组；星期从小到大、去重", () => {
    const rows = windowRows([
      { days: [], start: "00:00", end: "08:00" },
      { days: [6, 0], start: "17:00", end: "01:00" },
    ]);
    expect(rows[0]!.days).toHaveLength(7);
    expect(serializeWindows(rows)).toEqual([
      { days: [], start: "00:00", end: "08:00" },
      { days: [0, 6], start: "17:00", end: "01:00" },
    ]);
    expect(serializeWindows([{ days: [5, 1, 1], start: "09:00", end: "10:00" }])).toEqual([
      { days: [1, 5], start: "09:00", end: "10:00" },
    ]);
  });

  it("结束早于开始标「次日」，相等标「24 小时」", () => {
    expect(windowEndTag({ start: "17:30", end: "02:00" })).toBe("次日");
    expect(windowEndTag({ start: "08:00", end: "08:00" })).toBe("24 小时");
    expect(windowEndTag({ start: "09:00", end: "18:00" })).toBe("");
    expect(windowEndTag({ start: "", end: "18:00" })).toBe("");
  });

  it("写得不对时说明第几段哪里不对", () => {
    expect(windowProblem([])).toBe("");
    expect(windowProblem([{ days: [1], start: "17:30", end: "02:00" }])).toBe("");
    expect(
      windowProblem([
        { days: [1], start: "17:30", end: "02:00" },
        { days: [], start: "1", end: "2" },
      ]),
    ).toBe("运行时段第 2 段至少选一天");
    expect(windowProblem([{ days: [1], start: "", end: "02:00" }])).toBe(
      "运行时段第 1 段要填开始和结束时间",
    );
    expect(windowProblem([{ days: [1], start: "24:00", end: "02:00" }])).toBe(
      "运行时段第 1 段要填开始和结束时间",
    );
    const many = Array.from({ length: MAX_RUN_WINDOWS + 1 }, () => ({
      days: [1],
      start: "01:00",
      end: "02:00",
    }));
    expect(windowProblem(many)).toBe(`运行时段最多 ${MAX_RUN_WINDOWS} 段`);
  });

  /** 预览里某一天（按周一到周日排）的段，写成 [开始分钟, 结束分钟] */
  const day = (p: ReturnType<typeof weekPreview>, label: string) =>
    p.find((r) => r.label === label)!.spans.map((x) => [x.from, x.to]);

  it("预览：跨零点的部分落到第二天，周日的落到周一；多段取并集", () => {
    const p = weekPreview(
      [
        { days: [5], start: "17:30", end: "02:00" },
        { days: [0], start: "23:00", end: "01:00" },
        { days: [5], start: "16:00", end: "18:00" },
      ],
      "inside",
    );
    expect(p.map((r) => r.label)).toEqual(["一", "二", "三", "四", "五", "六", "日"]);
    expect(day(p, "五")).toEqual([[960, 1440]]);
    expect(day(p, "六")).toEqual([[0, 120]]);
    expect(day(p, "日")).toEqual([[1380, 1440]]);
    expect(day(p, "一")).toEqual([[0, 60]]);
    expect(day(p, "三")).toEqual([]);
  });

  it("预览：「时段内不加种」取反；开始等于结束是整天；没有时段时全天都能加种", () => {
    const off = weekPreview([{ days: [1, 2, 3, 4, 5], start: "17:30", end: "02:00" }], "outside");
    expect(day(off, "一")).toEqual([[0, 1050]]);
    expect(day(off, "二")).toEqual([[120, 1050]]);
    expect(day(off, "六")).toEqual([[120, 1440]]);
    expect(day(off, "日")).toEqual([[0, 1440]]);
    const whole = weekPreview([{ days: [3], start: "08:00", end: "08:00" }], "inside");
    expect(day(whole, "三")).toEqual([[480, 1440]]);
    expect(day(whole, "四")).toEqual([[0, 480]]);
    expect(day(weekPreview([], "outside"), "四")).toEqual([[0, 1440]]);
    // 编辑框里一天都没选的段不画（保存时会被拦下；「每天」在编辑框里是 7 天都选中）
    expect(day(weekPreview([{ days: [], start: "01:00", end: "02:00" }], "inside"), "日")).toEqual(
      [],
    );
  });

  it("预览一天的文字（读屏用）", () => {
    expect(
      dayPreviewText("一", [
        { from: 0, to: 60 },
        { from: 1050, to: 1440 },
      ]),
    ).toBe("周一能加种：00:00–01:00、17:30–24:00");
    expect(dayPreviewText("日", [])).toBe("周日不能加种");
  });

  it("下次运行：过了时段边界也会跑一轮，边界早于间隔到点时取边界", () => {
    const base = { last_run_at: "2026-12-07T09:05:00Z", interval_min: 60 };
    expect(nextRunAt(base)).toBe(Date.parse("2026-12-07T10:05:00Z"));
    const paused = {
      can_add: false,
      reason: "暂停加种，17:30 起恢复",
      next_change: "2026-12-07T09:30:00Z",
    };
    expect(nextRunAt({ ...base, run_window_state: paused })).toBe(
      Date.parse("2026-12-07T09:30:00Z"),
    );
    const later = { can_add: true, next_change: "2026-12-07T18:00:00Z" };
    expect(nextRunAt({ ...base, run_window_state: later })).toBe(
      Date.parse("2026-12-07T10:05:00Z"),
    );
    expect(nextRunAt({ ...base, run_window_state: { can_add: true } })).toBe(
      Date.parse("2026-12-07T10:05:00Z"),
    );
  });

  it("列表里的「暂停加种」只给开着、现在不能加种的任务", () => {
    const paused = { can_add: false, reason: "暂停加种，17:30 起恢复" };
    expect(brushPausedReason({ enabled: true, run_window_state: paused })).toBe(
      "暂停加种，17:30 起恢复",
    );
    expect(brushPausedReason({ enabled: false, run_window_state: paused })).toBe("");
    expect(brushPausedReason({ enabled: true, run_window_state: { can_add: true } })).toBe("");
    expect(brushPausedReason({ enabled: true })).toBe("");
    expect(brushPausedReason({ enabled: true, run_window_state: { can_add: false } })).toBe(
      "暂停加种",
    );
  });
});

describe("低收益规则组（#934）", () => {
  it("默认没有组；取回配置时整份复制，改编辑框里的不动列表里的任务", () => {
    expect(defaultBrushConfig().low_yield_rules).toEqual([]);
    const rule = { ...defaultLowYieldRule(), name: "慢种" };
    const task = { ...defaultBrushConfig(), id: 1, low_yield_rules: [rule] } as BrushTask;
    const c = configOf(task);
    expect(c.low_yield_rules).toEqual([rule]);
    c.low_yield_rules[0]!.window_min = 99;
    expect(task.low_yield_rules[0]!.window_min).toBe(30);
    expect(
      configOf({ ...task, low_yield_rules: undefined } as unknown as BrushTask).low_yield_rules,
    ).toEqual([]);
  });

  it("写得不对时说明第几组哪里不对（与后端一致）", () => {
    const ok = defaultLowYieldRule();
    expect(lowYieldProblem([ok])).toBe("");
    expect(lowYieldProblem([ok, { ...ok, max_upload_kbs: 0 }])).toBe(
      "低收益规则组第 2 组要填平均上传低于多少 KB/s",
    );
    expect(lowYieldProblem([{ ...ok, window_min: 4 }])).toContain("5–1440");
    // 后端按整数解析：小数会让整份请求 400，还说不清是第几组
    expect(lowYieldProblem([ok, { ...ok, window_min: 7.5 }])).toBe(
      "低收益规则组第 2 组的时间窗应为 5–1440 的整数分钟",
    );
    expect(lowYieldProblem([{ ...ok, min_seeds: 2.5 }])).toBe(
      "低收益规则组第 1 组的做种人数要是整数",
    );
    expect(lowYieldProblem([{ ...ok, max_upload_kbs: 0.3 }]), "平均上传可以是小数").toBe("");
    expect(lowYieldProblem([{ ...ok, min_size_gb: 50, max_size_gb: 40 }])).toContain("最小体积");
    expect(lowYieldProblem([{ ...ok, min_seeds: -1 }])).toContain("负数");
    expect(lowYieldProblem([{ ...ok, name: "长".repeat(21) }])).toContain("名称不能超过 20 个字");
    expect(lowYieldProblem(Array.from({ length: MAX_LOW_YIELD_RULES + 1 }, () => ok))).toBe(
      "低收益规则组最多 5 组",
    );
  });

  it("一句话说明与删种摘要", () => {
    const r = {
      ...defaultLowYieldRule(),
      min_seeds: 10,
      min_size_gb: 40,
      progress: "downloading" as const,
    };
    expect(lowYieldSummary(r)).toBe(
      "最近 30 分钟平均上传低于 50 KB/s，做种人数不少于 10，40 GB 以上，下载中",
    );
    expect(lowYieldSummary({ ...r, min_size_gb: 0, max_size_gb: 20, progress: "" })).toBe(
      "最近 30 分钟平均上传低于 50 KB/s，做种人数不少于 10，20 GB 以下",
    );
    const c = {
      ...defaultBrushConfig(),
      remove_free_expired_incomplete: false,
      low_yield_rules: [r, r],
    };
    expect(removalSummary(c)).toBe("2 组低收益规则");
  });
});

describe("运行记录", () => {
  it("状态、触发方式与步骤种类的中文名；不认识的原样显示", () => {
    expect(brushRunStatus("ok")).toEqual({ label: "成功", tone: "ok" });
    expect(brushRunStatus("partial").label).toBe("部分失败");
    expect(brushRunStatus("failed").tone).toBe("dang");
    expect(brushRunStatus("interrupted").label).toBe("没跑完");
    expect(brushRunStatus("running").label).toBe("进行中");
    expect(brushRunStatus("weird")).toEqual({ label: "weird", tone: "neutral" });
    expect(brushRunTrigger("manual")).toBe("手动");
    expect(brushRunTrigger("schedule")).toBe("定时");
    expect(brushStepKind("reject")).toBe("不符合");
    expect(brushStepKind("gone")).toBe("已不在");
    expect(brushStepKind("other")).toBe("other");
  });

  it("用时：秒、分秒、整分；没跑完或时间不对时为空", () => {
    const at = (s: number) => new Date(Date.UTC(2026, 9, 6, 10, 0, s)).toISOString();
    expect(brushRunDuration({ started_at: at(0), finished_at: at(8) })).toBe("8 秒");
    expect(brushRunDuration({ started_at: at(0), finished_at: at(125) })).toBe("2 分 5 秒");
    expect(brushRunDuration({ started_at: at(0), finished_at: at(180) })).toBe("3 分");
    expect(brushRunDuration({ started_at: at(0) })).toBe("");
    expect(brushRunDuration({ started_at: at(9), finished_at: at(0) })).toBe("");
    // 没跑完的一轮：结束时间是下次启动补记的，不算用时
    expect(
      brushRunDuration({ started_at: at(0), finished_at: at(1251), status: "interrupted" }),
    ).toBe("");
  });
});

describe("删除任务", () => {
  it("选了保留、有种子保留失败：502 且正文带 failed 才算，别的错误不算", () => {
    const body = {
      success: false,
      error: "有 1 个种子保留失败，任务没有删除",
      kept: 1,
      failed: [],
    };
    expect(brushDeleteFailure(new ApiError(502, JSON.stringify(body)))).toEqual(body);
    expect(brushDeleteFailure(new ApiError(502, "Bad Gateway"))).toBeNull();
    expect(brushDeleteFailure(new ApiError(502, "null"))).toBeNull();
    expect(brushDeleteFailure(new ApiError(502, JSON.stringify({ success: false })))).toBeNull();
    expect(brushDeleteFailure(new ApiError(409, JSON.stringify(body)))).toBeNull();
    expect(brushDeleteFailure(new Error(JSON.stringify(body)))).toBeNull();
  });

  it("删掉以后的提示：交给自动删种写个数，保留写保留了几个、几个已不在下载器里", () => {
    expect(brushDeletedText("handover", { success: true }, 3)).toBe(
      "已删除，留下的 3 个种子交给自动删种",
    );
    expect(brushDeletedText("handover", { success: true }, 0)).toBe("已删除");
    expect(brushDeletedText("keep", { success: true, kept: 2, missing: 1 }, 3)).toBe(
      "已删除，2 个种子已保留，1 个已不在下载器里",
    );
    expect(brushDeletedText("keep", { success: true, kept: 3 }, 3)).toBe("已删除，3 个种子已保留");
    expect(brushDeletedText("keep", undefined, 0)).toBe("已删除");
  });
});

describe("停刷日期（#932 P1）", () => {
  it("写错时说明第几段；最多 20 段", () => {
    expect(pauseDatesProblem([{ from: "2026-12-24", to: "2026-12-24" }])).toBe("");
    expect(pauseDatesProblem([{ from: "2026-12-24", to: "" }])).toBe(
      "停刷日期第 1 段要填开始和结束日期",
    );
    expect(
      pauseDatesProblem([
        { from: "2026-12-24", to: "2026-12-26" },
        { from: "2026-12-26", to: "2026-12-24" },
      ]),
    ).toBe("停刷日期第 2 段的结束日期早于开始日期");
    const many = Array.from({ length: MAX_PAUSE_DATES + 1 }, () => ({
      from: "2026-12-24",
      to: "2026-12-24",
    }));
    expect(pauseDatesProblem(many)).toBe("停刷日期最多 20 段");
    expect(pauseDatesProblem([{ from: "2026-12-24", to: "9999-12-31" }])).toBe(
      "停刷日期第 1 段的日期不能晚于 9999-12-30",
    );
    expect(pauseDatesProblem([{ from: "2026-12-24", to: "9999-12-30" }])).toBe("");
  });

  it("保存时去空白、按开始日期排；说明里今年的不写年份", () => {
    expect(
      serializePauseDates([
        { from: " 2027-02-10", to: "2027-02-12 " },
        { from: "2026-12-24", to: "2026-12-26" },
      ]),
    ).toEqual([
      { from: "2026-12-24", to: "2026-12-26" },
      { from: "2027-02-10", to: "2027-02-12" },
    ]);
    const now = new Date(2026, 11, 1);
    expect(pauseRangeText({ from: "2026-12-24", to: "2026-12-26" }, now)).toBe("12-24 至 12-26");
    expect(pauseRangeText({ from: "2026-12-24", to: "2026-12-24" }, now)).toBe("12-24");
    expect(pauseRangeText({ from: "2027-02-10", to: "2027-02-12" }, now)).toBe(
      "2027-02-10 至 2027-02-12",
    );
  });

  it("删种摘要：有时段或停刷日期、选了删除时写上", () => {
    const base = { ...defaultBrushConfig(), remove_free_expired_incomplete: false };
    expect(removalSummary({ ...base, off_hours_incomplete: "remove" }), "没有时段时不生效").toBe(
      "不会自动删种",
    );
    expect(
      removalSummary({
        ...base,
        off_hours_incomplete: "remove",
        pause_dates: [{ from: "2026-12-24", to: "2026-12-24" }],
      }),
    ).toBe("不加种的时段里没下完");
  });
});

describe("不加种的时段里暂停（#932 P3）", () => {
  const brushTask = (over: Partial<BrushTask> = {}) =>
    ({ ...defaultBrushConfig(), id: 3, name: "x", ...over }) as BrushTask;

  it("取回配置时认 pause，别的值按继续下载", () => {
    expect(configOf(brushTask({ off_hours_incomplete: "pause" })).off_hours_incomplete).toBe(
      "pause",
    );
    expect(configOf(brushTask({ off_hours_incomplete: "remove" })).off_hours_incomplete).toBe(
      "remove",
    );
    expect(
      configOf(brushTask({ off_hours_incomplete: "later" as never })).off_hours_incomplete,
    ).toBe("");
  });

  it("暂停不算删种规则；运行结果与步骤写出暂停、恢复了几个", () => {
    const c = configOf(
      brushTask({
        run_windows: [{ days: [], start: "01:00", end: "07:00" }],
        off_hours_incomplete: "pause",
      }),
    );
    expect(removalSummary(c)).not.toContain("不加种的时段");
    const r = {
      task_id: 1,
      sampled: 2,
      removed: 0,
      gone: 0,
      listed: 0,
      eligible: 0,
      added: 0,
      list_read: false,
    };
    // 不加种的时段里不读列表：停止原因在前，写明没读列表，不写「列表 0 个」
    expect(runMessage({ ...r, paused: 2, stopped: "暂停加种，07:00 起恢复" }).text).toBe(
      "暂停加种，07:00 起恢复；这一轮没读列表；暂停 2 个没下完的",
    );
    expect(runMessage({ ...r, resumed: 3 }).text).toContain("恢复 3 个");
    expect(brushStepKind("pause")).toBe("暂停");
    expect(brushStepKind("resume")).toBe("恢复");
  });
});

describe("按节假日日历选日子（#932 P2）", () => {
  it("取回、保存：按日子类型的段星期留空、写 day_type；按星期的不写；不认识的类型按星期", () => {
    const ws = [
      { days: [], day_type: "holiday" as const, start: "00:00", end: "00:00" },
      { days: [], start: "17:30", end: "02:00" },
    ];
    const rows = windowRows(ws);
    expect(rows[0]).toEqual({ days: [], day_type: "holiday", start: "00:00", end: "00:00" });
    expect(rows[1]!.days).toEqual([0, 1, 2, 3, 4, 5, 6]);
    expect(serializeWindows(rows)).toEqual(ws);
    expect(windowProblem(rows), "按日子类型的段不用选星期").toBe("");
    expect(
      serializeWindows([
        { days: [1], day_type: "festival" as never, start: "08:00", end: "09:00" },
      ]),
    ).toEqual([{ days: [1], start: "08:00", end: "09:00" }]);
    expect(usesCalendar(ws)).toBe(true);
    expect(usesCalendar([{ days: [1], start: "08:00", end: "09:00" }])).toBe(false);
    expect(DAY_TYPES.map((o) => o.value)).toEqual(["weekday", "workday", "weekend", "holiday"]);
  });

  it("预览按没有节假日的一周画：工作日是周一到周五、周末是周六周日，工作日里的法定假日不画", () => {
    const week = weekPreview(
      [
        { days: [], day_type: "workday", start: "18:00", end: "20:00" },
        { days: [], day_type: "weekend", start: "10:00", end: "12:00" },
        { days: [], day_type: "holiday", start: "00:00", end: "00:00" },
      ],
      "inside",
    );
    const byLabel = Object.fromEntries(week.map((d) => [d.label, d.spans]));
    expect(byLabel["一"]).toEqual([{ from: 18 * 60, to: 20 * 60 }]);
    expect(byLabel["五"]).toEqual([{ from: 18 * 60, to: 20 * 60 }]);
    expect(byLabel["六"]).toEqual([{ from: 10 * 60, to: 12 * 60 }]);
    expect(byLabel["日"]).toEqual([{ from: 10 * 60, to: 12 * 60 }]);
  });

  it("说明写出内置的年份；还没读到时不写", () => {
    expect(calendarNote([2025, 2026, 2027])).toContain("（2025–2027 年，国务院办公厅每年的通知）");
    expect(calendarNote([2026])).toContain("（2026 年，国务院办公厅每年的通知）");
    expect(calendarNote([])).toContain("（国务院办公厅每年的通知）");
    expect(calendarNote([])).toContain("没有数据的年份按周一到周五是工作日");
  });
});
