import { describe, expect, it } from "vitest";

import { keywordHR, keywordHRLabel, recordHRLabel } from "./hr";
import { applyFacets } from "./searchFacets";

describe("H&R 的来源与判定", () => {
  it("关键字筛选按站点策略判定，单种标记始终优先，未知不算无", () => {
    const results = [
      { hr_site: true, hasHR: false },
      { hr_site: true, hasHR: false, hr_mark_only: true },
      { hr_site: true, hasHR: true, hr_mark_only: true },
      { hr_site: false, hasHR: true },
      { hr_site: false, hasHR: false },
      { hr_site: false },
    ];
    const rows = results.map((t, i) => ({ site: String(i), free: true, hr: keywordHR(t) }));
    expect(applyFacets(rows, { flags: ["nohr"] }).map((r) => r.site)).toEqual(["1", "4"]);
    expect(results.map(keywordHRLabel)).toEqual([
      "整站 H&R · 单种未标",
      "整站有 · 单种未标 · 无 H&R",
      "整站及单种 H&R",
      "单种 H&R",
      "无 H&R",
      "H&R 标记未知",
    ]);
  });

  it("历史记录保留原判定，不把缺失的单种来源当成未标", () => {
    expect(recordHRLabel({ hr_site: false, hr_marked: null }, true)).toBe("H&R · 单种未知");
    expect(recordHRLabel({ hr_site: true, hr_marked: null }, true)).toBe("整站 H&R · 单种未知");
    expect(recordHRLabel({ hr_site: false, hr_marked: null }, false)).toBe("H&R 标记未知");
    expect(recordHRLabel({ hr_site: false, hr_marked: true }, true, 50)).toBe("单种 H&R 50 时");
    expect(recordHRLabel({}, true, 72)).toBe("H&R 72 时");
  });
});
