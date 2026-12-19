/*
 * 钉子：订阅页共用的文字。订阅的名字带年份与季；进度写成一句话（剧集写还没播的集）；种子里的集；质量档案的一句话说明。
 */
import { describe, expect, it } from "vitest";

import {
  DOLBY_VISION_OPTIONS,
  episodeLabel,
  episodeState,
  forecastText,
  keywordLines,
  organizeLabel,
  prefOptions,
  profileSummary,
  progressText,
  sourceLabel,
  stripCells,
  subName,
  subStatus,
  subTorrentStatus,
  torrentSpan,
  torrentStatus,
} from "./subscribe";

describe("订阅的文字", () => {
  it("名字、状态与来源", () => {
    expect(subName({ title: "沙丘2", year: 2024, media_type: "movie", season: 0 })).toBe(
      "沙丘2 (2024)",
    );
    expect(subName({ title: "最后生还者", year: 0, media_type: "tv", season: 2 })).toBe(
      "最后生还者 第 2 季",
    );
    expect(subStatus("pending")).toEqual({ label: "待确认", tone: "warn" });
    expect(subStatus("weird").label).toBe("weird");
    expect(sourceLabel("douban")).toBe("豆瓣想看");
    expect(sourceLabel("servarr")).toBe("Seerr");
    expect(sourceLabel("other")).toBe("other");
    expect(episodeState("missing").label).toBe("缺");
    expect(torrentStatus("replaced").label).toBe("已替换");
  });

  it("进度", () => {
    expect(progressText("movie", { total: 1, aired: 1, in_library: 1, downloading: 0 })).toBe(
      "已入库",
    );
    expect(progressText("movie", { total: 1, aired: 1, in_library: 0, downloading: 1 })).toBe(
      "下载中",
    );
    expect(progressText("movie", undefined)).toBe("");
    expect(
      progressText("tv", { total: 10, aired: 6, in_library: 3, downloading: 1, missing: [5, 6] }),
    ).toBe("已入库 3/10 · 下载中 1 · 缺 2 · 4 集还没播");
    // 跳过的集不在要追的里：还没播的按要追的数（6 集跳过 1 集，已播 3 集，还没播 2 集）
    expect(
      progressText("tv", {
        total: 6,
        required: 5,
        aired: 3,
        in_library: 0,
        downloading: 3,
        skipped: 1,
      }),
    ).toBe("已入库 0/6 · 下载中 3 · 不追 1 · 2 集还没播");
  });

  // #1046：种子在下载器里下完了、还没整理入库。集的状态仍是下载中，进度与格子另外写明
  it("下完、等整理入库", () => {
    expect(
      progressText("movie", { total: 1, aired: 1, in_library: 0, downloading: 1, downloaded: 1 }),
    ).toBe("已下完，等整理入库");
    expect(
      progressText("tv", { total: 6, aired: 4, in_library: 0, downloading: 4, downloaded: 4 }),
    ).toBe("已入库 0/6 · 下载中 4（已下完 4，等整理入库） · 2 集还没播");
    expect(
      progressText("tv", { total: 6, aired: 6, in_library: 2, downloading: 4, downloaded: 1 }),
    ).toBe("已入库 2/6 · 下载中 4（已下完 1，等整理入库）");
    expect(episodeLabel({ number: 1, state: "downloading", downloaded: true })).toBe(
      "已下完 · 等整理入库",
    );
    expect(episodeLabel({ number: 1, state: "downloading" })).toBe("下载中");
    expect(episodeLabel({ number: 1, state: "library", downloaded: true })).toBe("已入库");
    expect(
      subTorrentStatus({ status: "downloading", downloaded_at: "2026-12-19T10:00:00Z" }),
    ).toEqual({ label: "已下完 · 等整理入库", tone: "info" });
    expect(subTorrentStatus({ status: "downloading" }).label).toBe("下载中");
    expect(subTorrentStatus({ status: "done", downloaded_at: "2026-12-19T10:00:00Z" }).label).toBe(
      "已入库",
    );
    expect(organizeLabel({ status: "downloading", files: [] }), "还没有整理记录").toBe("整理入库");
    expect(organizeLabel({ status: "downloading" })).toBe("整理入库");
    expect(
      organizeLabel({
        status: "downloading",
        files: [{ id: 1, name: "E01.mkv", status: "failed" }],
      }),
      "有整理没成的文件",
    ).toBe("重新整理");
    expect(organizeLabel({ status: "failed", files: [] }), "7 天没下完标成了失败").toBe("重新整理");
    expect(
      stripCells({
        total: 3,
        aired: 3,
        in_library: 1,
        downloading: 2,
        downloaded: 1,
        downloaded_episodes: [3],
        states: ["library", "downloading", "downloading"],
      }),
    ).toEqual([
      { state: "library", downloaded: false, title: "第 1 集 · 已入库" },
      { state: "downloading", downloaded: false, title: "第 2 集 · 下载中" },
      { state: "downloading", downloaded: true, title: "第 3 集 · 已下完 · 等整理入库" },
    ]);
    expect(stripCells(undefined)).toEqual([]);
  });

  it("种子里的集", () => {
    expect(torrentSpan({ complete: true, episode: 0, episode_end: 0 })).toBe("整季");
    expect(torrentSpan({ complete: false, episode: 1, episode_end: 4 })).toBe("第 1–4 集");
    expect(torrentSpan({ complete: false, episode: 3, episode_end: 0 })).toBe("第 3 集");
    expect(torrentSpan({ complete: false, episode: 0, episode_end: 0 })).toBe("");
  });

  it("质量档案", () => {
    expect(prefOptions(false).map((o) => o.value)).toEqual(["", "prefer", "require"]);
    expect(prefOptions(true).map((o) => o.label)).toContain("不要");
    expect(
      profileSummary({
        resolutions: ["2160p", "1080p"],
        sources: ["UHD BluRay"],
        codecs: [],
        remux: "prefer",
        hdr: "avoid",
        chinese_subs: "",
        free: "require",
        min_size_gb: 0,
        max_size_gb: 60,
        exclude_hr: true,
      }),
    ).toBe("2160p > 1080p · UHD BluRay · Remux优先 · HDR不要 · 免费必须有 · 0–60 GB · 不要 H&R");
    expect(DOLBY_VISION_OPTIONS.map((o) => o.value)).toEqual(["", "no_p5", "avoid"]);
    const dv = {
      resolutions: ["2160p"],
      sources: [],
      codecs: [],
      remux: "",
      hdr: "",
      chinese_subs: "",
      free: "",
      min_size_gb: 0,
      max_size_gb: 0,
      exclude_hr: false,
    };
    expect(profileSummary({ ...dv, dolby_vision: "no_p5" })).toBe("2160p · 不要 P5 杜比视界");
    expect(profileSummary({ ...dv, dolby_vision: "avoid" })).toBe("2160p · 不要杜比视界");
    expect(profileSummary({ ...dv, dolby_vision: "" })).toBe("2160p");
    expect(
      profileSummary({
        resolutions: [],
        sources: [],
        codecs: [],
        remux: "",
        hdr: "",
        chinese_subs: "",
        free: "",
        min_size_gb: 0,
        max_size_gb: 0,
        exclude_hr: false,
      }),
    ).toBe("分辨率不限");
  });
});

describe("追剧定时的说法（每隔一段时间、cron）", () => {
  it("间隔：整天写天、整小时写小时，其余写分钟", async () => {
    const { intervalText, scheduleText } = await import("./subscribe");
    expect(intervalText(30)).toBe("30 分钟");
    expect(intervalText(90)).toBe("90 分钟");
    expect(intervalText(120)).toBe("2 小时");
    expect(intervalText(2880)).toBe("2 天");
    expect(scheduleText({ kind: "interval", interval_minutes: 360 })).toBe("每隔 6 小时");
    expect(scheduleText({ kind: "cron", cron: "0 22 * * 5; 0 9 * * 6" })).toBe(
      "cron「0 22 * * 5; 0 9 * * 6」",
    );
  });

  it("预览里的时间带星期，不是今年的带年份", async () => {
    const { previewTime } = await import("./subscribe");
    const now = new Date(2026, 9, 22, 10, 0);
    expect(previewTime(new Date(2026, 9, 23, 22, 0).toISOString(), now)).toBe("10-23 周五 22:00");
    expect(previewTime(new Date(2027, 0, 1, 0, 5).toISOString(), now)).toBe(
      "2027-01-01 周五 00:05",
    );
  });
});

describe("标题包含与排除的说法", () => {
  it("按行或逗号拆开；都没填时没有", () => {
    expect(
      keywordLines({ include_keywords: "CHDWEB\nHHWEB", exclude_keywords: "DV，60fps" }),
    ).toEqual(["标题包含 CHDWEB 或 HHWEB", "标题排除 DV、60fps"]);
    expect(keywordLines({ include_keywords: " , ", exclude_keywords: "" })).toEqual([]);
    expect(keywordLines({})).toEqual([]);
  });
});

describe("剧集组的说法", () => {
  it("名字、类型、几组几集与平台；不认识的类型写编号", async () => {
    const { episodeGroupLabel } = await import("./subscribe");
    expect(
      episodeGroupLabel({
        id: "5b11ba820e0a265a53000ce9",
        name: "Absolute Order",
        type: 2,
        group_count: 1,
        episode_count: 1100,
      }),
    ).toBe("Absolute Order · 绝对集号 · 1 组 1100 集");
    expect(
      episodeGroupLabel({
        id: "5c8a1ef80e0a2625f5a4f1b0",
        name: "",
        type: 9,
        group_count: 2,
        episode_count: 26,
        network: "Netflix",
      }),
    ).toBe("（没有名字） · 类型 9 · 2 组 26 集 · Netflix");
  });
});

describe("集号规则的说法", () => {
  it("集号偏移带正负号，跨季接着编号写明；别的方式写名字", async () => {
    const { ruleText } = await import("./subscribe");
    expect(ruleText({ mode: "offset", offset: 1 })).toBe("集号偏移 +1");
    expect(ruleText({ mode: "offset", offset: -170, cross_season: false })).toBe("集号偏移 -170");
    expect(ruleText({ mode: "offset", offset: -170, cross_season: true })).toBe(
      "集号偏移 -170（跨季接着编号）",
    );
    expect(ruleText({ mode: "tmdb", offset: 0, cross_season: true })).toBe("按 TMDB 的集号");
  });
});

describe("发布时间预测", () => {
  it("写明窗口、样本数与窗口里多久搜一次", () => {
    const f = { day_index: 0, from_minutes: 40, to_minutes: 70, samples: 4, probe_minutes: 10 };
    expect(forecastText(f)).toBe(
      "前几集一般在播出后 40 分钟到 1 小时 10 分钟出现（4 集），那段时间每 10 分钟搜一次",
    );
    expect(forecastText({ ...f, day_index: 1, from_minutes: 120, to_minutes: 180 })).toBe(
      "当天第 2 集一般在播出后 2 小时到 3 小时出现（4 集），那段时间每 10 分钟搜一次",
    );
    expect(forecastText({ ...f, from_minutes: -20, to_minutes: 40 })).toContain(
      "播出前 20 分钟到播出后 40 分钟",
    );
    expect(forecastText({ ...f, from_minutes: -120, to_minutes: -90 })).toContain(
      "播出前 2 小时到 1 小时 30 分钟",
    );
  });
});
