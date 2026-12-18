// @vitest-environment happy-dom
/*
 * 钉子：RSS 任务面板（状态栏浮层 / 手机抽屉）写明分享率保护停了哪个站点的 RSS
 * （GET /api/control/status 的 ratio_guard_blocked）；没有时不写。
 */
import { createPinia, setActivePinia } from "pinia";
import { afterEach, beforeEach, describe, expect, it } from "vitest";
import { nextTick } from "vue";

import type { RssTaskStatus } from "@/api";
import { useRuntimeStore } from "@/stores/runtime";
import { type MountedView, mountView } from "@/test-mount";

let view: MountedView | undefined;

async function mount(status: RssTaskStatus) {
  useRuntimeStore().rss = status;
  view = mountView((await import("./RssTaskPanel.vue")).default);
  await nextTick();
}

const lines = () =>
  [...document.querySelectorAll<HTMLElement>('[data-testid="rss-task-guard"]')].map((p) =>
    (p.textContent ?? "").trim(),
  );

beforeEach(() => setActivePinia(createPinia()));
afterEach(() => {
  view?.unmount();
  view = undefined;
});

describe("RSS 任务面板：分享率保护", () => {
  it("每个被停的站点一行，写明几个订阅每一轮都跳过；鼠标停上去是后端的完整说明", async () => {
    await mount({
      state: "running",
      jobs: 3,
      subscriptions: 3,
      auto_start: true,
      ratio_guard_blocked: [
        {
          site: "hdsky",
          name: "HDSky",
          jobs: 2,
          tripped_at: "2026-12-18T02:00:00Z",
          message:
            "站点 HDSky 的分享率保护已触发，已停止新增下载；确认原因后到「全局设置 → 分享率保护」恢复",
        },
      ],
    });
    expect(lines()).toEqual([
      "分享率保护已停止 HDSky 的 RSS：2 个订阅每一轮都跳过，恢复保护以后照常拉取",
    ]);
    expect(
      document.querySelector('[data-testid="rss-task-guard"]')?.getAttribute("title"),
    ).toContain("全局设置 → 分享率保护");
  });

  it("没有被停的站点：不写", async () => {
    await mount({ state: "running", jobs: 1, subscriptions: 1, auto_start: true });
    expect(lines()).toEqual([]);
  });
});
