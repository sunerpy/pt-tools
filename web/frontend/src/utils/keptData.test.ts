import { describe, expect, it } from "vitest";

import { keptDataSummary } from "./keptData";

describe("keptDataSummary", () => {
  it("只删了种子、留下数据的分两种写：确实共用、没法确认", () => {
    expect(keptDataSummary([])).toBe("");
    expect(keptDataSummary([{ success: true }, { success: false, message: "留下数据" }])).toBe("");
    expect(
      keptDataSummary([
        {
          success: true,
          message: "数据还被这台下载器里别的种子用着（例如辅种），只删了种子、留下数据",
        },
        { success: true },
      ]),
    ).toBe("；1 个的数据还被别的种子用着，只删了种子、留下数据");
    expect(
      keptDataSummary([
        {
          success: true,
          message: "数据还被这台下载器里别的种子用着（例如辅种），只删了种子、留下数据",
        },
        {
          success: true,
          message:
            "读不到文件列表，没法确认数据有没有被这台下载器里别的种子用着，只删了种子、留下数据",
        },
        {
          success: true,
          message:
            "读不到文件列表，没法确认数据有没有被这台下载器里别的种子用着，只删了种子、留下数据",
        },
      ]),
    ).toBe(
      "；1 个的数据还被别的种子用着，2 个读不到文件列表、没法确认有没有别的种子用着，只删了种子、留下数据",
    );
    expect(
      keptDataSummary([
        {
          success: true,
          message:
            "读不到文件列表，没法确认数据有没有被这台下载器里别的种子用着，只删了种子、留下数据",
        },
      ]),
    ).toBe("；1 个读不到文件列表、没法确认有没有别的种子用着，只删了种子、留下数据");
  });
});
