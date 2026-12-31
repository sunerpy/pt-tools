import { describe, expect, it } from "vitest";

import type { SiteCategoriesConfig } from "@/api";

import { effectiveSiteFilters, selectionFromSaved, visibleSiteCategories } from "./siteFilters";

const config: Record<string, SiteCategoriesConfig> = {
  hdsky: {
    site_id: "hdsky",
    site_name: "HDSky",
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
      { key: "spstate", name: "促销种子", cross: false, options: [{ value: 2, name: "免费" }] },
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
        options: [{ value: "410", name: "AV" }],
      },
      { key: "standards", name: "分辨率", cross: true, options: [{ value: "6", name: "4K" }] },
    ],
  },
};

describe("分类筛选：生效的部分", () => {
  it("只发明确选中的站点，值是字符串数组", () => {
    const sel = { hdsky: { cat: 401, spstate: 2 }, mteam: { standards: "6" } };
    expect(effectiveSiteFilters(sel, config, ["hdsky"], "normal")).toEqual({
      hdsky: { cat: ["401"], spstate: ["2"] },
    });
    expect(effectiveSiteFilters(sel, config, [], "normal"), "不选站点时不带").toEqual({});
  });

  it("配置里没有的站点、筛选项、选项都不发", () => {
    const sel = { hdsky: { cat: 999, foo: 1, spstate: 2 }, nosuch: { cat: 1 } };
    expect(effectiveSiteFilters(sel, config, ["hdsky", "nosuch"], "normal")).toEqual({
      hdsky: { spstate: ["2"] },
    });
  });

  it("M-Team 的类别跟着分区：另一个分区选过的留着、不发", () => {
    const sel = { mteam: { categories: "401", categories_adult: "410", standards: "6" } };
    expect(effectiveSiteFilters(sel, config, ["mteam"], "normal")).toEqual({
      mteam: { categories: ["401"], standards: ["6"] },
    });
    expect(effectiveSiteFilters(sel, config, ["mteam"], "adult")).toEqual({
      mteam: { categories_adult: ["410"], standards: ["6"] },
    });
    expect(visibleSiteCategories(config.mteam, "adult").map((g) => g.key)).toEqual([
      "categories_adult",
      "standards",
    ]);
  });

  it("清空的项不算", () => {
    expect(effectiveSiteFilters({ hdsky: { cat: "" } }, config, ["hdsky"], "normal")).toEqual({});
  });
});

describe("分类筛选：保存的搜索换回页面里的选择", () => {
  it("值换回选项的原样（数字），选择框才认得出", () => {
    expect(
      selectionFromSaved({ hdsky: { cat: ["401"] }, mteam: { standards: ["6"] } }, config),
    ).toEqual({ hdsky: { cat: 401 }, mteam: { standards: "6" } });
  });

  it("没存筛选是空的；配置里没有的原样留着（发请求时会丢掉）", () => {
    expect(selectionFromSaved(undefined, config)).toEqual({});
    expect(selectionFromSaved({ hdsky: { cat: ["999"], spstate: [] } }, config)).toEqual({
      hdsky: { cat: "999" },
    });
  });
});
