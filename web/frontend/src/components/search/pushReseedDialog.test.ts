// @vitest-environment happy-dom
/*
 * 推送前辅种的弹窗（#933）：改为辅种的提示按数据所在的下载器在不在你选的下载器里来写，
 * 在里面时不说「也不加进你选的下载器」（手动推送第二轮评审）。
 */
import { afterEach, describe, expect, it, vi } from "vitest";
import { defineComponent, h } from "vue";

import type { TorrentPushReseed } from "@/api";
import { mountView, type MountedView } from "@/test-mount";

let view: MountedView | null = null;
afterEach(() => {
  view?.unmount();
  view = null;
});

const found: TorrentPushReseed = {
  kind: "same_files",
  downloaderId: 2,
  downloaderName: "保种",
  sourceName: "Movie.Other",
  sourceComplete: true,
  sourceProgress: 1,
  message: "下载器 保种 里已有文件完全相同的种子「Movie.Other」",
};

async function hintFor(selectedIds: number[]): Promise<string> {
  const Dialog = (await import("./PushReseedDialog.vue")).default;
  const Host = defineComponent({
    setup: () => () => h(Dialog, { modelValue: true, found, torrentTitle: "Movie", selectedIds }),
  });
  view = mountView(Host);
  const sel = "[data-testid=push-reseed-hint]";
  await vi.waitFor(() => expect(document.querySelector(sel)).not.toBeNull());
  const text = document.querySelector(sel)!.textContent ?? "";
  view.unmount();
  view = null;
  return text;
}

describe("推送前辅种弹窗：改为辅种的提示", () => {
  it("数据所在的下载器不在你选的里面：也不加进你选的下载器", async () => {
    expect(await hintFor([1])).toContain(
      "改为辅种：新种子加进 保种，用那份数据，校验到 100% 才开始做种（开了「辅种跳过校验」、数据在 qBittorrent 里时不校验），不再下载，也不加进你选的下载器。",
    );
  });

  it("在你选的里面、还选了别的：只说其他的不加", async () => {
    expect(await hintFor([1, 2])).toContain("不再下载，也不加进你选的其他下载器。");
  });

  it("只选了数据所在的那台：不说不加", async () => {
    const text = await hintFor([2]);
    expect(text).toContain("不再下载。照常下载：推送到你选的下载器，再下一份。");
    expect(text).not.toContain("也不加进");
  });
});
