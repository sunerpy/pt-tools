import { describe, expect, it } from "vitest";

import {
  batchSummaryText,
  checkText,
  discountText,
  endReasonLabel,
  expiryDisabled,
  expiryProblem,
  FREE_WATCH_FILTERS,
  filterLabel,
  freeWatchHeadText,
  freeWatchStatus,
  remainingText,
  skipReasonLabel,
  sourceLabel,
} from "./freeWatch";

describe("等免费", () => {
  it("状态的叫法与颜色；不认识的原样写", () => {
    expect(freeWatchStatus("watching")).toEqual({ label: "等免费中", tone: "info" });
    expect(freeWatchStatus("pushed")).toEqual({ label: "已推送", tone: "ok" });
    expect(freeWatchStatus("failed")).toEqual({ label: "不再等", tone: "dang" });
    expect(freeWatchStatus("bogus")).toEqual({ label: "bogus", tone: "neutral" });
  });

  it("筛选档位带条数，全部写总数，没有时不写数", () => {
    const counts = { watching: 2, pushed: 3 };
    const label = (v: string) =>
      filterLabel(
        FREE_WATCH_FILTERS.find((f) => f.value === v)!,
        counts,
      );
    expect(label("")).toBe("全部 5");
    expect(label("watching")).toBe("等免费中 2");
    expect(label("expired")).toBe("到期了");
  });

  it("到期时间：今天以前、30 天以后不能选；要晚于现在、不晚于 30 天", () => {
    const now = new Date(2026, 10, 3, 12, 0);
    expect(expiryDisabled(new Date(2026, 10, 2), now)).toBe(true);
    expect(expiryDisabled(new Date(2026, 10, 3), now)).toBe(false);
    expect(expiryDisabled(new Date(2026, 11, 3), now)).toBe(false);
    expect(expiryDisabled(new Date(2026, 11, 4), now)).toBe(true);
    expect(expiryProblem(null, now)).toBe("选一个到期时间");
    expect(expiryProblem(new Date(2026, 10, 3, 11, 0), now)).toBe("到期时间要晚于现在");
    expect(expiryProblem(new Date(2026, 11, 3, 12, 1), now)).toBe("最多再等 30 天");
    expect(expiryProblem(new Date(2026, 10, 10, 12, 0), now)).toBe("");
  });

  it("看过几次", () => {
    expect(checkText({ check_count: 0 })).toBe("还没看过");
    expect(checkText({ check_count: 4 })).toBe("看过 4 次");
  });
});

describe("批量等免费（#935）", () => {
  const base = {
    dry_run: true,
    total: 5,
    created: 3,
    skipped: {},
    total_size_bytes: 12.5 * 1024 ** 3,
    unknown_size: 1,
    watching: 10,
    limit: 200,
    items: [],
  };
  it("汇总：会登记几条、合计体积、体积不明的个数、跳过的原因", () => {
    expect(batchSummaryText({ ...base, skipped: { exists: 1, blocked: 1 } })).toBe(
      "会登记 3 条（合计 13 GiB，其中 1 条体积不明），跳过 2 条：已经有记录 1、已拉黑 1",
    );
    expect(
      batchSummaryText({
        ...base,
        dry_run: false,
        unknown_size: 0,
        total_size_bytes: 1.5 * 1024 ** 3,
      }),
    ).toBe("已登记 3 条（合计 1.5 GiB）");
    expect(batchSummaryText({ ...base, total_size_bytes: 0, unknown_size: 3 })).toBe(
      "会登记 3 条（3 条体积不明）",
    );
    expect(batchSummaryText({ ...base, created: 0, skipped: { limit: 2 } })).toBe(
      "会登记 0 条，跳过 2 条：在等的满了 2",
    );
  });
  it("跳过原因的写法；不认识的原样写", () => {
    expect(skipReasonLabel("pushed")).toBe("种子记录里推送过");
    expect(skipReasonLabel("site_unsupported")).toBe("站点不能等免费");
    expect(skipReasonLabel("other")).toBe("other");
  });

  it("最长天数按设置（#935 P2）：日期选择与校验跟着改", () => {
    const now = new Date(2026, 10, 3, 12, 0);
    expect(expiryDisabled(new Date(2027, 0, 30), now, 90)).toBe(false);
    expect(expiryDisabled(new Date(2026, 10, 10), now, 5)).toBe(true);
    expect(expiryProblem(new Date(2026, 10, 9, 12, 0), now, 5)).toBe("最多再等 5 天");
    expect(expiryProblem(new Date(2026, 10, 8, 11, 0), now, 5)).toBe("");
  });

  it("优惠、还剩多久、不再等的原因、来源、页头（#935 P2）", () => {
    expect(discountText("PERCENT_50")).toBe("50%");
    expect(discountText("2XFREE")).toBe("2X 免费");
    expect(discountText("NONE")).toBe("无优惠");
    expect(discountText("")).toBe("—");
    expect(discountText("WEIRD")).toBe("WEIRD");
    const now = new Date(2026, 10, 3, 12, 0);
    expect(remainingText(new Date(2026, 10, 3, 15, 20, 30).toISOString(), now)).toBe(
      "剩 3 小时 20 分",
    );
    expect(remainingText(new Date(2026, 10, 5, 13, 0).toISOString(), now)).toBe("剩 2 天 1 小时");
    expect(remainingText(new Date(2026, 10, 3, 12, 0, 20).toISOString(), now)).toBe("剩 1 分");
    expect(remainingText(new Date(2026, 10, 3, 11, 0).toISOString(), now)).toBe("");
    expect(remainingText(undefined, now)).toBe("");
    expect(endReasonLabel("elsewhere")).toBe("已从别处下载");
    expect(endReasonLabel("user")).toBe("取消了");
    expect(endReasonLabel("")).toBe("");
    expect(sourceLabel("")).toBe("网页单条");
    expect(sourceLabel("app")).toBe("App 接口");
    expect(freeWatchHeadText(30)).toBe(
      "免费了才推送：没免费时约每 30 分钟看一次，到期还没免费就不再等",
    );
    expect(freeWatchHeadText(120)).toContain("约每 2 小时看一次");
    expect(freeWatchHeadText(undefined)).toContain("约每 30 分钟看一次");
  });
});
