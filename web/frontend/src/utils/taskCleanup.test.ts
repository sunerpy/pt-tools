import { describe, expect, it } from "vitest";

import type { TaskCleanupAutoRun } from "@/api";

import {
  autoRunText,
  countsText,
  deleteResultText,
  downloaderErrorText,
  keptLabel,
  keptSummary,
  recentText,
} from "./taskCleanup";

describe("taskCleanup 文案", () => {
  it("原因用短标签，不认识的用后端的说明", () => {
    expect(keptLabel({ reason: "in_downloader", text: "长说明", count: 1 })).toBe(
      "种子还在下载器里",
    );
    expect(keptLabel({ reason: "future", text: "新原因的说明", count: 1 })).toBe("新原因的说明");
    expect(
      keptSummary([
        { reason: "in_downloader", text: "", count: 3 },
        { reason: "downloader_disabled", text: "", count: 1 },
      ]),
    ).toBe("种子还在下载器里 3 条 · 下载器已停用 1 条");
    expect(keptSummary(undefined)).toBe("");
  });

  it("条数只写不是 0 的", () => {
    expect(countsText({ unpushed: 12, gone: 3 })).toBe("没推送过的 12 条、种子已删的 3 条");
    expect(countsText({ unpushed: 0, gone: 2 })).toBe("种子已删的 2 条");
    expect(countsText({ unpushed: 0, gone: 0 })).toBe("0 条");
  });

  it("勾选删除的结果：全删了只写条数，留着的写原因", () => {
    expect(deleteResultText({ success: 4, failed: 0 })).toBe("删掉 4 条记录");
    expect(
      deleteResultText({
        success: 1,
        failed: 2,
        kept: [{ reason: "unverified", text: "", count: 2 }],
      }),
    ).toBe("删掉 1 条，留着 2 条（下载器读不出种子列表 2 条）");
    expect(deleteResultText({ success: 0, failed: 1 })).toBe("删掉 0 条，留着 1 条");
  });

  it("下载器错误带名字", () => {
    expect(downloaderErrorText({ id: 1, name: "qb1", error: "connection refused" })).toBe(
      "下载器 qb1 读不出种子列表：connection refused",
    );
    expect(downloaderErrorText({ id: 0, name: "", error: "下载器管理器还没初始化" })).toBe(
      "下载器管理器还没初始化",
    );
  });

  it("不在范围里的：两张表都有时合计加明细，只有一张表时点名", () => {
    const base = {
      older_than_days: 30,
      include_archive: true,
      active_recent: 0,
      archive_recent: 0,
    };
    expect(recentText({ ...base, active_recent: 1076, archive_recent: 778 })).toBe(
      "另有 1854 条最近 30 天内有变动，不在这次范围内（任务列表 1076 条、归档 778 条）",
    );
    expect(recentText({ ...base, active_recent: 5 })).toBe(
      "任务列表里另有 5 条最近 30 天内有变动，不在这次范围内",
    );
    expect(recentText({ ...base, archive_recent: 2 })).toBe(
      "归档里另有 2 条最近 30 天内有变动，不在这次范围内",
    );
    expect(
      recentText({ ...base, include_archive: false, active_recent: 0, archive_recent: 9 }),
      "没勾归档时不算归档",
    ).toBe("");
    expect(recentText(base)).toBe("");
  });

  it("上次自动清理：时间、删掉多少、留着多少与原因", () => {
    const now = new Date(2026, 11, 5, 9, 0);
    const run: TaskCleanupAutoRun = {
      at: new Date(2026, 11, 4, 15, 37).toISOString(),
      older_than_days: 30,
      active: { unpushed: 452, gone: 0 },
      archive: { unpushed: 584, gone: 724 },
      deleted: 1760,
      kept_total: 159,
      kept: [{ reason: "in_downloader", text: "", count: 159 }],
      downloader_errors: 0,
    };
    expect(autoRunText(run, now)).toBe(
      "上次自动清理：12-04 15:37，删掉 1760 条（任务列表 452 条、归档 1308 条），留着 159 条（种子还在下载器里 159 条）",
    );
    expect(
      autoRunText(
        {
          ...run,
          active: { unpushed: 0, gone: 0 },
          archive: { unpushed: 0, gone: 0 },
          deleted: 0,
          kept_total: 0,
          kept: [],
          downloader_errors: 1,
        },
        now,
      ),
    ).toBe(
      "上次自动清理：12-04 15:37，没有能删的记录（保留 30 天），有 1 台下载器读不出种子列表，已推送的记录那一轮都留着",
    );
    expect(autoRunText({ ...run, error: "读取任务记录失败" }, now)).toBe(
      "上次自动清理（12-04 15:37）没跑完：读取任务记录失败",
    );
    expect(autoRunText(null)).toBe("这次启动以来还没自动清理过；每 6 小时随归档清一次。");
  });
});
