/*
 * 钉子：刷流任务在分享率保护触发时的文案。
 * 后端这一轮的停止原因是 brushStopRatioGuard「分享率保护已停止加种」：「立即运行」的提示写明原因与怎么恢复（黄色），
 * 列表里任务的站点处于触发状态时写同一句。
 */
import { describe, expect, it } from "vitest";

import type { BrushRunResult } from "@/api";
import { brushGuardReason, RATIO_GUARD_STOP_REASON, runMessage } from "./brush";

function run(over: Partial<BrushRunResult> = {}): BrushRunResult {
  return {
    listed: 0,
    eligible: 0,
    added: 0,
    removed: 0,
    gone: 0,
    paused: 0,
    resumed: 0,
    list_read: true,
    ...over,
  } as BrushRunResult;
}

describe("分享率保护停了加种", () => {
  it("和后端的常量一致", () => {
    expect(RATIO_GUARD_STOP_REASON).toBe("分享率保护已停止加种");
  });

  it("一轮开头就停：写明没读列表、怎么恢复，黄色提示", () => {
    const m = runMessage(run({ list_read: false, stopped: RATIO_GUARD_STOP_REASON, removed: 1 }));
    expect(m.tone).toBe("warn");
    expect(m.text).toBe(
      "分享率保护已停止加种：这一轮只处理了已加入的种子，没读列表、不加种；删除 1 个。确认原因后到「全局设置 → 分享率保护」恢复",
    );
  });

  it("读完列表、加种时才触发：结果在前，停止原因在后，也是黄色", () => {
    const m = runMessage(
      run({ listed: 10, eligible: 3, added: 1, stopped: RATIO_GUARD_STOP_REASON }),
    );
    expect(m.tone).toBe("warn");
    expect(m.text).toBe(
      "列表 10 个，符合条件 3 个，加入 1 个；分享率保护已停止加种。确认原因后到「全局设置 → 分享率保护」恢复",
    );
  });

  it("别的停止原因不受影响", () => {
    const m = runMessage(run({ list_read: false, stopped: "不在运行时段" }));
    expect(m).toEqual({ tone: "ok", text: "不在运行时段；这一轮没读列表" });
  });

  it("列表里：任务的站点已触发时写停止原因（站点名不分大小写）", () => {
    const tripped = new Set(["hdsky"]);
    expect(brushGuardReason({ site_name: "HDSky" }, tripped)).toBe(RATIO_GUARD_STOP_REASON);
    expect(brushGuardReason({ site_name: "springsunday" }, tripped)).toBe("");
  });
});
