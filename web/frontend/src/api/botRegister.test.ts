// @vitest-environment happy-dom
import { afterEach, describe, expect, it, vi } from "vitest";
import { chatopsApi } from "@/api";

afterEach(() => vi.unstubAllGlobals());

describe("机器人扫码创建接口", () => {
  it.each([
    ["wecom-aibot", chatopsApi.wecomRegister],
    ["feishu-app", chatopsApi.feishuRegister],
  ] as const)("%s 向自己的接口提交名称，按编号查状态和取消", async (channel, register) => {
    const fetchMock = vi.fn(async () => Response.json({ state: "pending" }));
    vi.stubGlobal("fetch", fetchMock);
    await register.start("通知");
    await register.status("one/two");
    await register.cancel("one/two");
    const base = `/api/chatops/${channel}/register`;
    const root = `${base}/one%2Ftwo`;
    const calls = fetchMock.mock.calls as unknown as [string, RequestInit][];
    expect(calls.map(([url, init]) => [url, init.method ?? "GET", init.body])).toEqual([
      [base, "POST", JSON.stringify({ name: "通知" })],
      [root, "GET", undefined],
      [`${root}/cancel`, "POST", undefined],
    ]);
    expect(calls[1]![1].signal, "轮询请求带超时信号").toBeInstanceOf(AbortSignal);
  });

  it("轮询请求挂起时会中止，下一次轮询可以继续", async () => {
    const controller = new AbortController();
    const timeout = vi.spyOn(AbortSignal, "timeout").mockReturnValueOnce(controller.signal);
    try {
      const fetchMock = vi
        .fn()
        .mockImplementationOnce(
          (_url, init: RequestInit) =>
            new Promise((_, reject) => {
              init.signal?.addEventListener("abort", () => reject(init.signal!.reason));
            }),
        )
        .mockResolvedValueOnce(Response.json({ state: "done" }));
      vi.stubGlobal("fetch", fetchMock);
      const pending = expect(chatopsApi.wecomRegister.status("id")).rejects.toMatchObject({
        name: "TimeoutError",
      });
      expect(timeout).toHaveBeenCalledWith(10_000);
      controller.abort(new DOMException("timeout", "TimeoutError"));
      await pending;
      await expect(chatopsApi.wecomRegister.status("id")).resolves.toMatchObject({ state: "done" });
    } finally {
      timeout.mockRestore();
    }
  });
});

describe("企业微信智能机器人管理员", () => {
  it("按通道读取核对码，提交的只有选中的票据", async () => {
    const fetchMock = vi.fn(async () => Response.json({ status: "ok" }));
    vi.stubGlobal("fetch", fetchMock);
    const signal = new AbortController().signal;
    await chatopsApi.wecomSetup.status(27, signal);
    await chatopsApi.wecomSetup.confirm(27, "temporary-proof");
    const endpoint = "/api/chatops/notifications/27/wecom-setup";
    const calls = fetchMock.mock.calls as unknown as [string, RequestInit][];
    expect(calls.map(([url, init]) => [url, init.method ?? "GET", init.body])).toEqual([
      [endpoint, "GET", undefined],
      [endpoint, "POST", JSON.stringify({ ticket: "temporary-proof" })],
    ]);
    expect(calls[0]![1].signal).toBeInstanceOf(AbortSignal);
  });
});
