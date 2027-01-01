// @vitest-environment happy-dom
/*
 * 钉子（媒体中心 M7）：删除弹窗（画板 03 的片段「删除这一季」）。打开时读预览；库里的文件、种子（受保护的要勾「仍然删除」才能勾）、
 * 订阅三块与跟着勾选变的摘要；共用数据的只删种子、不能改；导入前就有的文件另外勾；删完以后每一步写结果，页面重新读；
 * 预览读不到时能重试；「处理」打开时写明要处理的问题。
 */
import { afterEach, describe, expect, it, vi } from "vitest";
import { defineComponent, h, ref } from "vue";

import type { DeleteFile, DeletePreview, DeleteTorrent, LinkScan } from "@/api";
import { type MountedView, mountView } from "@/test-mount";
import type { DeleteTarget } from "@/utils/mediaDelete";

const api = vi.hoisted(() => ({
  deletePreview: vi.fn(),
  deleteItem: vi.fn(),
  startLinkScan: vi.fn(),
  linkScan: vi.fn(),
  remove: vi.fn(),
}));
const ui = vi.hoisted(() => ({ success: vi.fn(), warning: vi.fn(), error: vi.fn() }));

vi.mock("@/api", async (orig) => {
  const real = await orig<typeof import("@/api")>();
  return { ...real, subscribeApi: api };
});
vi.mock("element-plus", async (orig) => {
  const real = await orig<typeof import("element-plus")>();
  return { ...real, ElMessage: Object.assign(vi.fn(), ui) };
});

let view: MountedView | null = null;
afterEach(() => {
  view?.unmount();
  view = null;
  vi.resetAllMocks();
});

const flush = () => new Promise((r) => setTimeout(r, 0));
const q = (id: string) => document.querySelector<HTMLElement>(`[data-testid=${id}]`);
const qa = (id: string) => [...document.querySelectorAll<HTMLElement>(`[data-testid=${id}]`)];
const text = (id: string) => (q(id)?.textContent ?? "").replace(/\s+/g, " ").trim();
const box = (el: HTMLElement) => el.querySelector<HTMLInputElement>("input")!;

const GB = 1024 ** 3;
const file = (id: number, over: Partial<DeleteFile> = {}): DeleteFile => ({
  id,
  path: `/media/tv/长夜将尽 (2025)/Season 02/S02E0${id}.mkv`,
  library: "剧集库",
  mode: "hardlink",
  existing: false,
  size: (41.2 / 6) * GB,
  season: 2,
  episode: id,
  episode_end: 0,
  state: "ours",
  deletable: true,
  ...over,
});
const torrent = (over: Partial<DeleteTorrent>): DeleteTorrent => ({
  site: "OurBits",
  title: "The.Long.Night.S02E01-E04.2160p-HHWEB",
  season: 2,
  episodes: "E01–E04",
  version: "2160p HHWEB",
  size: 27.3 * GB,
  downloader_id: 1,
  downloader: "qb",
  hash: "aaa",
  state: "seeding",
  percent: 100,
  ratio: 1.31,
  seeding_seconds: 18 * 86400,
  hr: true,
  hr_hours: 72,
  deletable: true,
  reason: "H&R 已满足",
  covers_more: false,
  shares: [],
  ...over,
});
const board: DeletePreview = {
  files: [1, 2, 3, 4, 5, 6].map((n) => file(n)),
  torrents: [
    torrent({}),
    torrent({
      site: "HDSky",
      episodes: "E05–E06",
      downloader_id: 2,
      downloader: "tr",
      hash: "bbb",
      deletable: false,
      reason: "H&R 还差 2 天",
      rule: "hr",
      why: "H&R 要求做种 7 天，还差 2 天",
      protection: "H&R：要求做种 168 小时，已做 120.0 小时",
    }),
    torrent({
      site: "HDSky",
      episodes: "E07",
      hash: "ccc",
      state: "downloading",
      percent: 63,
      deletable: false,
      reason: "受保护：下载中",
      rule: "downloading",
      why: "还在下载（63%）",
    }),
  ],
  subscriptions: [{ id: 5, status: "active", season: 2, follow: true }],
  issues: [],
  errors: [],
};

const itemTarget = (over: Partial<DeleteTarget> = {}): DeleteTarget => ({
  selector: { media_type: "tv", tmdb_id: 100088, season: 2 },
  title: "长夜将尽",
  preset: { kind: "item" },
  ...over,
});

async function mountDialog(target: DeleteTarget, preview: DeletePreview = board) {
  api.deletePreview.mockResolvedValue(preview);
  const Dialog = (await import("./MediaDeleteDialog.vue")).default;
  const done = vi.fn();
  const open = ref(true);
  const Host = defineComponent({
    setup() {
      return () =>
        h(Dialog, {
          modelValue: open.value,
          "onUpdate:modelValue": (v: boolean) => (open.value = v),
          target,
          onDone: done,
        });
    },
  });
  view = mountView(Host);
  await vi.waitFor(() => expect(q("delete-torrents") ?? q("delete-error")).not.toBeNull());
  await flush();
  return { done, open };
}

describe("删除弹窗", () => {
  it("大图打开：画板 03 的三块，默认勾库文件与能删的种子、暂停追剧；受保护的勾「仍然删除」才删；删完写每一步", async () => {
    const { done, open } = await mountDialog(itemTarget());
    expect(api.deletePreview).toHaveBeenCalledWith({
      media_type: "tv",
      tmdb_id: 100088,
      season: 2,
    });
    expect(document.querySelector(".md-dialog .el-dialog__title")!.textContent).toBe(
      "删除《长夜将尽》第 2 季",
    );
    expect(text("delete-files")).toContain("删除库里的文件");
    expect(text("delete-files")).toContain("6 个文件 · 41.2 GB · 都是硬链接，种子里的数据不受影响");
    expect(box(q("delete-files-check")!).checked).toBe(true);
    expect(q("delete-existing"), "没有导入前就有的文件").toBeNull();

    // 看文件：展开清单
    expect(q("delete-file-list")).toBeNull();
    q("delete-files-more")!.click();
    await flush();
    expect(q("delete-file-list")!.textContent).toContain("S02E01 · 剧集库 · 硬链接");
    expect(q("delete-files-more")!.textContent!.trim()).toBe("收起");

    expect(text("delete-torrents")).toContain("种子（每台下载器分开判断）");
    const rows = qa("delete-torrent");
    expect(rows.map((r) => r.querySelector(".md-row__title")!.textContent)).toEqual([
      "OurBits · S02E01–E04 · qb",
      "HDSky · S02E05–E06 · tr",
      "HDSky · S02E07 · qb",
    ]);
    expect(rows[0]!.textContent).toContain("分享率 1.31 · 做种 18 天 · H&R 已满足");
    expect(rows[1]!.textContent).toContain("受保护：H&R 要求做种 7 天，还差 2 天");
    expect(rows[2]!.textContent).toContain("受保护：还在下载（63%）");
    const checks = qa("delete-torrent-check").map(box);
    expect(checks.map((c) => c.checked)).toEqual([true, false, false]);
    expect(
      checks.map((c) => c.disabled),
      "受保护的不勾「仍然删除」不能勾",
    ).toEqual([false, true, true]);
    expect(qa("delete-torrent-how"), "能删的才有「连数据一起删」").toHaveLength(1);
    expect(rows[0]!.querySelector(".el-select")!.textContent).toContain("连数据一起删");

    expect(text("delete-subscription")).toContain("暂停追剧");
    expect(text("delete-subscription")).toContain(
      "推荐：不暂停的话，台账会把删掉的集当成缺的，再去下一遍",
    );
    expect(box(q("delete-sub-pause")!).checked).toBe(true);
    expect(text("delete-summary")).toBe("将删除 6 个库文件、1 个种子（连数据），暂停追剧");

    // 受保护的：勾「仍然删除」以后一并勾上，多出「连数据一起删」，摘要跟着变
    box(qa("delete-torrent-force")[0]!).click();
    await flush();
    expect(qa("delete-torrent-check").map(box)[1]!.checked).toBe(true);
    expect(qa("delete-torrent-check").map(box)[1]!.disabled).toBe(false);
    expect(qa("delete-torrent-how")).toHaveLength(2);
    expect(text("delete-summary")).toBe("将删除 6 个库文件、2 个种子（连数据），暂停追剧");

    // 订阅改成保留：摘要里不写订阅；点标题也能选
    q("delete-subscription")!.querySelectorAll<HTMLElement>(".md-sub__text")[2]!.click();
    await flush();
    expect(text("delete-summary")).toBe("将删除 6 个库文件、2 个种子（连数据）");

    api.deleteItem.mockResolvedValue({
      steps: [
        {
          kind: "torrent",
          target: "The.Long.Night.S02E01-E04",
          downloader_id: 1,
          hash: "aaa",
          ok: true,
          message: "连数据删了",
        },
        {
          kind: "torrent",
          target: "The.Long.Night.S02E05-E06",
          downloader_id: 2,
          hash: "bbb",
          ok: false,
          message: "删除失败：连不上",
        },
        {
          kind: "file",
          target: "/media/tv/E01.mkv",
          id: 1,
          ok: true,
          message: "删了库里的文件与整理记录",
        },
      ],
      failed: 1,
    });
    q("delete-run")!.click();
    await vi.waitFor(() => expect(q("delete-steps")).not.toBeNull());
    expect(api.deleteItem).toHaveBeenCalledWith({
      media_type: "tv",
      tmdb_id: 100088,
      season: 2,
      history_ids: [1, 2, 3, 4, 5, 6],
      expected_subscription_ids: [5],
      allow_existing: false,
      torrents: [
        { downloader_id: 1, hash: "aaa", delete_data: true },
        { downloader_id: 2, hash: "bbb", delete_data: true },
      ],
      confirm_protected: [{ downloader_id: 2, hash: "bbb" }],
      subscription: "keep",
    });
    expect(done).toHaveBeenCalledTimes(1);
    expect(text("delete-result")).toBe("1 步没做成，原因写在下面；做成了的不受影响");
    const steps = qa("delete-step");
    expect(steps).toHaveLength(3);
    expect(steps[0]!.textContent).toContain("种子");
    expect(steps[1]!.classList.contains("is-fail")).toBe(true);
    expect(steps[1]!.textContent).toContain("删除失败：连不上");
    expect(steps[2]!.textContent).toContain("库文件");
    expect(q("delete-run"), "删完只剩「关闭」").toBeNull();
    q("delete-close")!.click();
    await flush();
    expect(open.value).toBe(false);
  });

  it("「删除这个种子」：只勾那一个，库文件不勾、订阅保留；什么都不勾时不能删", async () => {
    await mountDialog(
      itemTarget({ preset: { kind: "torrent", key: { downloader_id: 1, hash: "AAA" } } }),
    );
    expect(box(q("delete-files-check")!).checked).toBe(false);
    expect(qa("delete-torrent-check").map((c) => box(c).checked)).toEqual([true, false, false]);
    expect(box(q("delete-sub-keep")!).checked).toBe(true);
    expect(text("delete-summary")).toBe("将删除 1 个种子（连数据）");

    // 改成只删种子
    q("delete-torrent-how")!.querySelector<HTMLElement>(".el-select__wrapper")!.click();
    await flush();
    const opt = [...document.querySelectorAll<HTMLElement>(".el-select-dropdown__item")].find(
      (el) => el.textContent?.trim() === "只删种子",
    )!;
    opt.click();
    await flush();
    expect(text("delete-summary")).toBe("将删除 1 个种子（只删种子）");

    box(qa("delete-torrent-check")[0]!).click();
    await flush();
    expect(text("delete-summary")).toBe("没有选要删的");
    expect((q("delete-run") as HTMLButtonElement).disabled).toBe(true);
  });

  it("共用数据的只删种子、不能改；种子里还有没选的集的默认不勾；导入前就有的另外勾；移动整理的写明不能删", async () => {
    const preview: DeletePreview = {
      ...board,
      files: [
        file(1),
        file(2, { mode: "move", deletable: false, note: "移动整理的文件是唯一的一份，不在这里删" }),
        file(3, { mode: "existing", existing: true }),
      ],
      torrents: [
        torrent({ shares: [{ hash: "ddd", name: "The.Long.Night.S02E01.Other" }] }),
        torrent({
          hash: "eee",
          episodes: "整季",
          covers_more: true,
          more: "整季包，还有这次没选的集",
        }),
      ],
      errors: ["读不到下载器「tr」里的种子：连不上"],
    };
    await mountDialog(
      itemTarget({ selector: { media_type: "tv", tmdb_id: 100088, season: 2, episodes: [1] } }),
      preview,
    );
    expect(document.querySelector(".md-dialog .el-dialog__title")!.textContent).toBe(
      "删除《长夜将尽》第 2 季 E01",
    );
    expect(text("delete-warn")).toContain("有几部分没读到：读不到下载器「tr」里的种子：连不上");
    expect(text("delete-files")).toContain("1 个是移动整理的，是唯一的一份，不在这里删");
    q("delete-files-more")!.click();
    await flush();
    expect(q("delete-file-list")!.querySelector(".is-warn")!.textContent).toContain(
      "移动整理的文件",
    );

    const rows = qa("delete-torrent");
    expect(q("delete-torrent-shared")!.textContent).toContain(
      "数据还有别的种子在用（The.Long.Night.S02E01.Other），只删种子",
    );
    const how = rows[0]!.querySelector(".el-select")!;
    expect(how.classList.contains("is-disabled") || how.querySelector(".is-disabled")).toBeTruthy();
    expect(how.textContent).toContain("只删种子");
    expect(text("delete-torrent-more")).toBe("整季包，还有这次没选的集，默认不勾");
    expect(qa("delete-torrent-check").map((c) => box(c).checked)).toEqual([true, false]);

    expect(text("delete-existing")).toContain("也删导入前就有的文件");
    expect(text("delete-existing")).toContain("1 个文件 · 6.87 GB · 导入前就在库里，删了就没有了");
    expect(box(q("delete-existing-check")!).checked).toBe(false);
    expect(text("delete-summary")).toBe("将删除 1 个库文件、1 个种子（只删种子），暂停追剧");
    box(q("delete-existing-check")!).click();
    await flush();
    expect(text("delete-summary")).toBe("将删除 2 个库文件、1 个种子（只删种子），暂停追剧");

    api.deleteItem.mockResolvedValue({ steps: [], failed: 0 });
    q("delete-run")!.click();
    await vi.waitFor(() => expect(api.deleteItem).toHaveBeenCalled());
    expect(api.deleteItem.mock.calls[0]![0]).toMatchObject({
      episodes: [1],
      history_ids: [1, 3],
      allow_existing: true,
      torrents: [{ downloader_id: 1, hash: "aaa", delete_data: false }],
    });
  });

  it("「处理」打开：最上面写要处理的问题；没有订阅时不显示订阅那一块；库里没有文件时不能勾", async () => {
    await mountDialog(
      itemTarget({
        selector: { media_type: "tv", tmdb_id: 100088, season: 2, episodes: [3] },
        preset: { kind: "issues" },
      }),
      {
        files: [],
        torrents: [],
        subscriptions: [],
        issues: [
          {
            id: 31,
            kind: "server_removed",
            status: "open",
            server_id: 1,
            server_name: "Jellyfin",
            server_item_id: "x",
            history_id: 0,
            media_type: "tv",
            tmdb_id: 100088,
            season: 2,
            episode: 3,
            title: "长夜将尽",
            detail: "",
            created_at: "",
            updated_at: "",
          },
        ],
        errors: [],
      },
    );
    expect(text("delete-issues")).toBe(
      "要处理的：S02E03 在 Jellyfin 里被删了。删掉库里的文件与整理记录以后，这些问题改成已处理。",
    );
    expect(q("delete-subscription")).toBeNull();
    expect(box(q("delete-files-check")!).disabled).toBe(true);
    expect(text("delete-files")).toContain("库里没有这几集的文件");
    expect(text("delete-torrents")).toContain("下载器里没有关联的种子");
    expect((q("delete-run") as HTMLButtonElement).disabled).toBe(true);
  });

  it("预览读不到：写明原因，能重试；删除失败时提示", async () => {
    api.deletePreview.mockRejectedValueOnce(new Error("整理入库服务没有启动"));
    const Dialog = (await import("./MediaDeleteDialog.vue")).default;
    view = mountView(
      defineComponent({ setup: () => () => h(Dialog, { modelValue: true, target: itemTarget() }) }),
    );
    await vi.waitFor(() => expect(q("delete-error")).not.toBeNull());
    expect(text("delete-error")).toContain("整理入库服务没有启动");
    api.deletePreview.mockResolvedValue(board);
    [...q("delete-error")!.querySelectorAll("button")]
      .find((b) => b.textContent === "重试")!
      .click();
    await vi.waitFor(() => expect(q("delete-torrents")).not.toBeNull());

    api.deleteItem.mockRejectedValueOnce(new Error("参数无效: 没有选要删的"));
    q("delete-run")!.click();
    await vi.waitFor(() => expect(ui.error).toHaveBeenCalledWith("参数无效: 没有选要删的"));
    expect(q("delete-steps")).toBeNull();
  });
});

const segment = (label: string) =>
  [...document.querySelectorAll<HTMLElement>("[data-testid=delete-mode] .el-segmented__item")].find(
    (e) => (e.textContent ?? "").trim() === label,
  )!;

const scanOf = (over: Partial<LinkScan> = {}): LinkScan => ({
  id: "s1",
  status: "done",
  scanned: 3200,
  incomplete: false,
  unsupported: false,
  targets: [
    {
      key: "803:1",
      file_id: "803:1:a:b",
      size: 6 * GB,
      nlink: 4,
      nlink_known: true,
      sources: [
        { kind: "torrent", downloader_id: 1, hash: "aaa", path: "/downloads/aaa/e01.mkv" },
        { kind: "record", record_id: 1, path: "/media/tv/长夜将尽 (2025)/Season 02/S02E01.mkv" },
      ],
      known: ["/downloads/aaa/e01.mkv", "/media/tv/长夜将尽 (2025)/Season 02/S02E01.mkv"],
      extra: [
        { path: "/downloads/copies/e01.mkv", root: "/downloads" },
        { path: "/media/backup/e01.mkv", root: "/media" },
      ],
      missing: 1,
    },
  ],
  linked: [],
  unknown: [],
  problems: [],
  kept: [],
  partial: [],
  unreachable: [],
  notes: [],
  extra_links: 2,
  extra_bytes: 6 * GB,
  linked_torrents: [
    {
      downloader_id: 1,
      downloader: "qb",
      hash: "x9",
      name: "The.Long.Night.S02E01.Other",
      paths: ["/downloads/copies/e01.mkv"],
      present: true,
      deletable: true,
    },
    {
      downloader_id: 1,
      downloader: "qb",
      hash: "gone",
      name: "已经删了的辅种",
      paths: ["/downloads/old/e01.mkv"],
      present: false,
      deletable: false,
    },
  ],
  ...over,
});

describe("删除方式", () => {
  it("下载器删除只勾种子、不动库里的文件；彻底删除先查找，找完前不能删，找到的辅种与其他位置的链接一起删，删完写腾出多少", async () => {
    vi.useFakeTimers({ toFake: ["setInterval", "clearInterval"] });
    try {
      const preview: DeletePreview = {
        ...board,
        files: [...board.files, file(7, { mode: "existing", existing: true })],
      };
      await mountDialog(itemTarget(), preview);
      expect(text("delete-mode-desc")).toBe("逐项选要删的");
      expect(segment("自定义").classList.contains("is-selected")).toBe(true);

      segment("下载器删除").click();
      await flush();
      expect(text("delete-mode-desc")).toContain("库里是硬链接时，空间腾不出来");
      expect(box(q("delete-files-check")!).checked).toBe(false);
      expect(box(q("delete-files-check")!).disabled).toBe(true);
      expect(box(q("delete-existing-check")!).disabled).toBe(true);
      expect(text("delete-files-kept")).toBe(
        "下载器删除不动库里的文件：要腾出空间，用「彻底删除」",
      );
      expect(qa("delete-torrent-check").map((c) => box(c).checked)).toEqual([true, false, false]);
      expect(text("delete-summary")).toBe("将删除 1 个种子（连数据），暂停追剧");
      expect(q("delete-links")).toBeNull();

      // 彻底删除：库里的文件（导入前就有的也勾，红字）、种子，开始查找；查找中不能删
      api.startLinkScan.mockResolvedValue(scanOf({ status: "running", scanned: 120, targets: [] }));
      api.linkScan.mockResolvedValue(scanOf());
      segment("彻底删除").click();
      await vi.waitFor(() => expect(api.startLinkScan).toHaveBeenCalled());
      expect(api.startLinkScan).toHaveBeenCalledWith({
        media_type: "tv",
        tmdb_id: 100088,
        season: 2,
        allow_existing: true,
      });
      await flush();
      expect(box(q("delete-files-check")!).checked).toBe(true);
      expect(box(q("delete-files-check")!).disabled).toBe(true);
      expect(box(q("delete-existing-check")!).checked).toBe(true);
      expect(q("delete-existing")!.querySelector(".is-danger")!.textContent).toContain(
        "导入前就在库里，删了就没有了",
      );
      expect(text("delete-links-progress")).toBe("正在查找其他位置的硬链接：已看 120 个文件…");
      expect((q("delete-run") as HTMLButtonElement).disabled).toBe(true);
      expect(qa("delete-torrent-how").every((el) => el.querySelector(".is-disabled"))).toBe(true);

      // 每 2 秒看一次：找完了
      await vi.advanceTimersByTimeAsync(2000);
      await vi.waitFor(() => expect(q("delete-links-found")).not.toBeNull());
      expect(api.linkScan).toHaveBeenCalledWith("s1");
      expect(text("delete-links-found")).toBe("找到其他位置的 2 个硬链接（6 GB），一起删");
      expect(qa("delete-links-warn").map((el) => el.textContent!.trim())).toEqual([
        "1 个文件还有 1 个链接在 pt-tools 看不到的地方，删完也腾不出这些文件的空间",
      ]);
      q("delete-links-more")!.click();
      await flush();
      expect(q("delete-link-list")!.textContent).toContain("/media/backup/e01.mkv");
      const linked = qa("delete-linked");
      expect(linked, "不在下载器里的辅种不列").toHaveLength(1);
      expect(linked[0]!.textContent).toContain("辅种 · The.Long.Night.S02E01.Other · qb");
      expect(linked[0]!.textContent).toContain("用着同一份文件：e01.mkv");
      expect(linked[0]!.textContent).toContain("连数据一起删");
      expect(box(q("delete-linked-check")!).checked).toBe(true);
      expect(text("delete-summary")).toBe(
        "将删除 7 个库文件、2 个种子（连数据）、其他位置的 2 个硬链接，暂停追剧",
      );
      expect((q("delete-run") as HTMLButtonElement).disabled).toBe(false);

      api.deleteItem.mockResolvedValue({
        steps: [
          {
            kind: "torrent",
            target: "aaa",
            downloader_id: 1,
            hash: "aaa",
            ok: true,
            message: "连数据删了",
          },
        ],
        failed: 0,
        links: {
          steps: [
            { path: "/downloads/copies/e01.mkv", ok: true, message: "已经不在了" },
            { path: "/media/backup/e01.mkv", ok: false, message: "换成了别的文件或改过，没有删" },
            {
              path: "/downloads/P/e01.mkv",
              ok: false,
              skipped: true,
              message: "种子「整季包」还在用它，没有删",
            },
          ],
          left: [{ key: "803:1", size: 6 * GB, remaining: ["/media/backup/e01.mkv"], missing: 1 }],
          freed_bytes: 0,
          incomplete: false,
          unsupported: false,
        },
      });
      q("delete-run")!.click();
      await vi.waitFor(() => expect(q("delete-purged")).not.toBeNull());
      expect(api.deleteItem.mock.calls[0]![0]).toEqual({
        media_type: "tv",
        tmdb_id: 100088,
        season: 2,
        history_ids: [1, 2, 3, 4, 5, 6, 7],
        expected_subscription_ids: [5],
        allow_existing: true,
        torrents: [
          { downloader_id: 1, hash: "aaa", delete_data: true },
          { downloader_id: 1, hash: "x9", delete_data: true },
        ],
        confirm_protected: [],
        subscription: "pause",
        purge: true,
        link_scan_id: "s1",
      });
      expect(text("delete-result")).toBe("1 步没做成，原因写在下面；做成了的不受影响");
      expect(q("delete-result")!.classList.contains("pt-note--warn"), "链接没删成也算没做成").toBe(
        true,
      );
      const steps = qa("delete-link-step");
      expect(steps).toHaveLength(3);
      expect(steps[1]!.classList.contains("is-fail")).toBe(true);
      expect(steps[2]!.classList.contains("is-fail"), "有意不删的不算没做成").toBe(false);
      expect(steps[2]!.classList.contains("is-skip")).toBe(true);
      expect(text("delete-freed")).toBe("没有腾出空间");
      expect(qa("delete-left").map((el) => el.textContent!.trim())).toEqual([
        "S02E01.mkv：还在：/media/backup/e01.mkv；还有 1 个链接在看不到的地方，空间没腾出来",
      ]);
    } finally {
      vi.useRealTimers();
    }
  });

  it("彻底删除：受保护的辅种要勾「仍然删除」；查找失败能重新查找；删除被拒时重新读预览、再查找一遍", async () => {
    api.startLinkScan.mockResolvedValueOnce({
      ...scanOf(),
      status: "failed",
      error: "整理入库服务停了",
    });
    await mountDialog(itemTarget());
    segment("彻底删除").click();
    await vi.waitFor(() => expect(q("delete-links-error")).not.toBeNull());
    expect(text("delete-links-error")).toContain("整理入库服务停了");
    expect((q("delete-run") as HTMLButtonElement).disabled).toBe(true);
    expect(text("delete-summary")).not.toContain("将删除");
    expect(q("delete-where")).toBeNull();

    api.startLinkScan.mockResolvedValue(
      scanOf({
        unsupported: true,
        incomplete: true,
        extra_links: 0,
        extra_bytes: 0,
        targets: [],
        unknown: [
          {
            downloader_id: 2,
            downloader: "tr",
            hash: "u1",
            name: "读不到的种子",
            paths: ["/x"],
            reason: "读不到文件列表",
          },
        ],
        linked_torrents: [
          {
            downloader_id: 1,
            downloader: "qb",
            hash: "x9",
            name: "The.Long.Night.S02E01.Other",
            paths: ["/downloads/copies/e01.mkv"],
            present: true,
            deletable: false,
            rule: "keep_tag",
            why: "带保留标签 pt-tools-keep",
          },
        ],
      }),
    );
    [...q("delete-links-error")!.querySelectorAll("button")]
      .find((b) => b.textContent === "重新查找")!
      .click();
    await vi.waitFor(() => expect(q("delete-links-found")).not.toBeNull());
    expect(text("delete-links-found")).toBe("这个系统上找不了其他位置的硬链接");
    expect(qa("delete-links-warn").map((el) => el.textContent!.trim())).toEqual([
      "可能在用这些文件的种子（读不到的种子：读不到文件列表）不删，它们涉及的链接也不删",
      "只删库里的文件与种子：别处还有硬链接的话，空间腾不出来",
      "没找完（文件太多或用时太长）：没找到的链接不会删",
    ]);
    expect(q("delete-linked")!.textContent).toContain("受保护：带保留标签 pt-tools-keep");
    expect(box(q("delete-linked-check")!).checked).toBe(false);
    expect(box(q("delete-linked-check")!).disabled).toBe(true);
    box(q("delete-linked-force")!).click();
    await flush();
    expect(box(q("delete-linked-check")!).checked).toBe(true);
    expect(text("delete-summary")).toBe("将删除 6 个库文件、2 个种子（连数据），暂停追剧");

    api.deleteItem.mockRejectedValueOnce(new Error("查找以后库或种子变了：重新查找"));
    const before = api.deletePreview.mock.calls.length;
    q("delete-run")!.click();
    await vi.waitFor(() => expect(ui.error).toHaveBeenCalledWith("查找以后库或种子变了：重新查找"));
    expect(api.deleteItem.mock.calls[0]![0]).toMatchObject({
      purge: true,
      link_scan_id: "s1",
      confirm_protected: [{ downloader_id: 1, hash: "x9" }],
    });
    await vi.waitFor(() => expect(api.deletePreview.mock.calls.length).toBe(before + 1));
    await vi.waitFor(() => expect(api.startLinkScan).toHaveBeenCalledTimes(3));
    expect(segment("彻底删除").classList.contains("is-selected"), "留在彻底删除").toBe(true);
  });

  it("彻底删除：有下载器读不到时写明这次做不了，删除不能点", async () => {
    api.startLinkScan.mockResolvedValue(scanOf({ unreachable: ["读不到下载器「tr」的种子"] }));
    await mountDialog(itemTarget());
    segment("彻底删除").click();
    await vi.waitFor(() => expect(q("delete-links-found")).not.toBeNull());
    expect(qa("delete-links-warn").map((el) => el.textContent!.trim())).toContain(
      "这次彻底删除做不了：读不到下载器「tr」的种子。恢复以后重新查找",
    );
    expect((q("delete-run") as HTMLButtonElement).disabled).toBe(true);
  });

  it("彻底删除：开始查找回的是做完的那次时直接用；只用着一部分的种子与没勾的辅种用着的链接不算进要删的", async () => {
    api.startLinkScan.mockResolvedValue(
      scanOf({
        targets: [
          {
            ...scanOf().targets[0]!,
            extra: [
              ...scanOf().targets[0]!.extra,
              { path: "/downloads/P/e01.mkv", root: "/downloads" },
            ],
          },
        ],
        extra_links: 3,
        partial: [
          {
            downloader_id: 1,
            downloader: "qb",
            hash: "p1",
            name: "整季包",
            paths: ["/downloads/P/e01.mkv"],
            other: 9,
            other_bytes: 9 * GB,
          },
        ],
      }),
    );
    await mountDialog(itemTarget());
    segment("彻底删除").click();
    await vi.waitFor(() => expect(q("delete-links-found")).not.toBeNull());
    expect(api.linkScan, "做完了，不用再看进度").not.toHaveBeenCalled();
    expect(qa("delete-linked"), "辅种照样列出、默认勾上").toHaveLength(1);
    expect(box(q("delete-linked-check")!).checked).toBe(true);
    expect(text("delete-links-found")).toBe(
      "找到其他位置的 3 个硬链接（6 GB），删其中 2 个，1 个还有种子在用、不删",
    );
    expect(text("delete-summary")).toBe(
      "将删除 6 个库文件、2 个种子（连数据）、其他位置的 2 个硬链接，暂停追剧",
    );
    // 不勾辅种：它用着的链接也不删
    box(q("delete-linked-check")!).click();
    await flush();
    expect(text("delete-links-found")).toBe(
      "找到其他位置的 3 个硬链接（6 GB），删其中 1 个，2 个还有种子在用、不删",
    );
    expect(text("delete-summary")).toBe(
      "将删除 6 个库文件、1 个种子（连数据）、其他位置的 1 个硬链接，暂停追剧",
    );
  });

  it("从追剧与订阅打开：默认「只删订阅」，什么都不勾、种子不能勾，只删订阅；换成彻底删除照样查找，订阅仍是删除", async () => {
    vi.useFakeTimers({ toFake: ["setInterval", "clearInterval"] });
    try {
      const { done } = await mountDialog(itemTarget({ preset: { kind: "item", subscription: 5 } }));
      expect(
        qa("delete-mode")[0]!.querySelectorAll(".el-segmented__item").item(0).textContent?.trim(),
      ).toBe("只删订阅");
      expect(segment("只删订阅").classList.contains("is-selected")).toBe(true);
      expect(text("delete-mode-desc")).toBe(
        "只删除订阅，以后不再找；下载器里的种子和库里的文件都留着",
      );
      expect(box(q("delete-files-check")!).checked).toBe(false);
      expect(box(q("delete-files-check")!).disabled).toBe(true);
      expect(text("delete-files-kept")).toBe("只删订阅不动库里的文件：要腾出空间，用「彻底删除」");
      const checks = qa("delete-torrent-check").map(box);
      expect(checks.map((c) => c.checked)).toEqual([false, false, false]);
      expect(
        checks.every((c) => c.disabled),
        "只删订阅时种子不能勾",
      ).toBe(true);
      expect(q("delete-torrent-force"), "也没有「仍然删除」").toBeNull();
      expect(q("delete-torrent-how")).toBeNull();
      expect(box(q("delete-sub-delete")!).checked).toBe(true);
      expect(text("delete-summary")).toBe("只删除订阅");

      // 换成彻底删除：库里的文件与能删的种子都勾上，开始查找，订阅仍是删除
      api.startLinkScan.mockResolvedValue(scanOf({ status: "running" }));
      segment("彻底删除").click();
      await flush();
      expect(api.startLinkScan).toHaveBeenCalledTimes(1);
      expect(box(q("delete-files-check")!).checked).toBe(true);
      expect(box(q("delete-sub-delete")!).checked).toBe(true);
      expect(box(qa("delete-torrent-check")[0]!).disabled).toBe(false);

      segment("只删订阅").click();
      await flush();
      api.deleteItem.mockResolvedValue({
        steps: [
          {
            kind: "subscription",
            target: "长夜将尽 第 2 季",
            id: 5,
            ok: true,
            message: "删除了订阅",
          },
        ],
        failed: 0,
      });
      q("delete-run")!.click();
      await vi.waitFor(() => expect(q("delete-steps")).not.toBeNull());
      expect(api.deleteItem).toHaveBeenCalledWith({
        media_type: "tv",
        tmdb_id: 100088,
        season: 2,
        history_ids: [],
        expected_subscription_ids: [5],
        allow_existing: false,
        torrents: [],
        confirm_protected: [],
        subscription: "delete",
      });
      expect(done).toHaveBeenCalledTimes(1);
    } finally {
      vi.useRealTimers();
    }
  });

  it("从追剧与订阅打开、预览读不到时：还能只删这个订阅", async () => {
    api.deletePreview.mockRejectedValue(new Error("整理入库服务没有启动"));
    api.remove.mockResolvedValue({ ok: true });
    const Dialog = (await import("./MediaDeleteDialog.vue")).default;
    const done = vi.fn();
    const open = ref(true);
    view = mountView(
      defineComponent({
        setup: () => () =>
          h(Dialog, {
            modelValue: open.value,
            "onUpdate:modelValue": (v: boolean) => (open.value = v),
            target: itemTarget({ preset: { kind: "item", subscription: 5 } }),
            onDone: done,
          }),
      }),
    );
    await vi.waitFor(() => expect(q("delete-error")).not.toBeNull());
    q("delete-sub-only")!.click();
    await vi.waitFor(() => expect(api.remove).toHaveBeenCalledWith(5));
    await vi.waitFor(() => expect(done).toHaveBeenCalledTimes(1));
    expect(ui.success).toHaveBeenCalledWith("已删除订阅");
    expect(open.value).toBe(false);
  });

  it("别处打开、预览读不到时没有「只删除订阅」", async () => {
    api.deletePreview.mockRejectedValue(new Error("整理入库服务没有启动"));
    const Dialog = (await import("./MediaDeleteDialog.vue")).default;
    view = mountView(
      defineComponent({ setup: () => () => h(Dialog, { modelValue: true, target: itemTarget() }) }),
    );
    await vi.waitFor(() => expect(q("delete-error")).not.toBeNull());
    expect(q("delete-sub-only")).toBeNull();
  });

  it("会删掉这些位置的内容：跟着删除方式写库里的目录、种子的数据路径、辅种与其他位置的链接；不删的写进这次留着", async () => {
    vi.useFakeTimers({ toFake: ["setInterval", "clearInterval"] });
    try {
      const preview: DeletePreview = {
        ...board,
        torrents: board.torrents.map((t, i) => ({ ...t, path: `/downloads/t${i}` })),
      };
      const rows = (id: string) =>
        qa(id).map((el) =>
          [".md-row__title", ".md-file__meta", ".md-file__path"]
            .map((c) => (el.querySelector(c)?.textContent ?? "").trim())
            .join(" "),
        );
      await mountDialog(itemTarget({ preset: { kind: "item", subscription: 5 } }), preview);
      // 只删订阅：不删文件，库里的文件留着
      expect(text("delete-where-none")).toBe("不删任何文件");
      expect(rows("delete-where-keep")).toEqual([
        "库里的文件 6 个文件 · 41.2 GB /media/tv/长夜将尽 (2025)/Season 02",
      ]);

      segment("下载器删除").click();
      await flush();
      expect(rows("delete-where-row")).toEqual(["种子的数据 · OurBits · qb 27.3 GB /downloads/t0"]);
      expect(rows("delete-where-keep")).toHaveLength(1);

      segment("自定义").click();
      await flush();
      expect(rows("delete-where-row")).toEqual([
        "库里的文件（连字幕、NFO 与图片） 6 个文件 · 41.2 GB /media/tv/长夜将尽 (2025)/Season 02",
        "种子的数据 · OurBits · qb 27.3 GB /downloads/t0",
      ]);
      expect(q("delete-where-keep")).toBeNull();

      // 彻底删除：查找完以前写明还要等，找完以后加上辅种的数据与其他位置的链接
      api.startLinkScan.mockResolvedValue(scanOf({ status: "running", targets: [] }));
      api.linkScan.mockResolvedValue(scanOf());
      segment("彻底删除").click();
      await vi.waitFor(() => expect(api.startLinkScan).toHaveBeenCalled());
      await flush();
      expect(text("delete-where-pending")).toBe("其他位置的硬链接：查找完才知道");
      await vi.advanceTimersByTimeAsync(2000);
      await vi.waitFor(() => expect(q("delete-links-found")).not.toBeNull());
      await flush();
      expect(q("delete-where-pending")).toBeNull();
      expect(rows("delete-where-row")).toEqual([
        "库里的文件（连字幕、NFO 与图片） 6 个文件 · 41.2 GB /media/tv/长夜将尽 (2025)/Season 02",
        "种子的数据 · OurBits · qb 27.3 GB /downloads/t0",
        "辅种的数据 · The.Long.Night.S02E01.Other · qb 1 个文件 /downloads/copies",
        "其他位置的硬链接 1 个链接 /media/backup",
      ]);
    } finally {
      vi.useRealTimers();
    }
  });

  it("「删除这个种子」与「处理」打开时没有删除方式", async () => {
    await mountDialog(
      itemTarget({ preset: { kind: "torrent", key: { downloader_id: 1, hash: "aaa" } } }),
    );
    expect(q("delete-modes")).toBeNull();
  });
});

it("主视频已缺失仍会清理字幕，确认区列出字幕，不承诺不删文件", async () => {
  await mountDialog(itemTarget(), {
    ...board,
    torrents: [],
    subscriptions: [],
    files: [
      file(1, {
        state: "missing",
        related_files: [{ path: "/library/episode.zh.ass", kind: "subtitle", state: "ours" }],
      }),
    ],
  });
  expect(q("delete-where-none")).toBeNull();
  expect(text("delete-where")).toContain("/library/episode.zh.ass");
  expect(text("delete-summary")).toContain("1 个附属文件");
});

describe("彻底删除按实际可删路径预览", () => {
  it("停用目录里的额外链接不计入待删清单，展开后单独标明保留", async () => {
    api.startLinkScan.mockResolvedValue(
      scanOf({
        retained_paths: [{ path: "/media/backup/e01.mkv", reason: "停用的下载器目录，保留" }],
        notes: ["停用的下载器目录里的链接不删"],
      }),
    );
    await mountDialog(itemTarget());
    segment("彻底删除").click();
    await vi.waitFor(() => expect(q("delete-links-found")).not.toBeNull());
    expect(text("delete-links-found")).toContain("删其中 1 个");
    expect(text("delete-summary")).toContain("其他位置的 1 个硬链接");
    expect(
      qa("delete-where-row")
        .map((el) => el.textContent)
        .join(""),
    ).not.toContain("/media/backup");
    expect(text("delete-where-keep")).toContain("/media/backup");
    q("delete-links-more")!.click();
    await flush();
    expect(text("delete-link-list")).toContain("保留");
  });

  it("跨下载器同一路径的受保护辅种，逐次勾选后主种子和其他辅种的去留、摘要、请求同步", async () => {
    const protectedSeed = {
      ...scanOf().linked_torrents[0]!,
      downloader_id: 2,
      hash: "y1",
      deletable: false,
      why: "受保护",
    };
    const own = { downloader_id: 1, hash: "aaa" };
    const sibling = { downloader_id: 1, hash: "x9" };
    api.startLinkScan.mockResolvedValue(
      scanOf({
        linked_torrents: [scanOf().linked_torrents[0]!, protectedSeed],
        shared_data: [[own, sibling, { downloader_id: 2, hash: "y1" }]],
      }),
    );
    const p = { ...board, torrents: [torrent({ path: "/downloads/aaa" })] };
    await mountDialog(itemTarget(), p);
    segment("彻底删除").click();
    await vi.waitFor(() => expect(q("delete-links-found")).not.toBeNull());
    const assertHeld = () => {
      expect(text("delete-torrent-how")).toContain("只删种子");
      expect(qa("delete-linked")[0]!.textContent).toContain("只删种子");
      expect(text("delete-summary")).toContain("2 个种子（只删种子）");
      expect(text("delete-summary")).toContain("其他位置的 1 个硬链接");
      const removing = qa("delete-where-row")
        .map((el) => el.textContent)
        .join("");
      expect(removing).not.toContain("/downloads/aaa");
      expect(removing).not.toContain("/downloads/copies");
      const keeping = qa("delete-where-keep")
        .map((el) => el.textContent)
        .join("");
      expect(keeping).toContain("/downloads/aaa");
      expect(keeping).toContain("/downloads/copies");
    };
    assertHeld();
    box(q("delete-linked-force")!).click();
    await flush();
    expect(text("delete-summary")).toContain("3 个种子（连数据）");
    expect(text("delete-summary")).toContain("其他位置的 2 个硬链接");
    expect(text("delete-torrent-how")).toContain("连数据一起删");
    expect(qa("delete-linked")[0]!.textContent).toContain("连数据一起删");
    box(q("delete-linked-force")!).click();
    await flush();
    assertHeld();
    api.deleteItem.mockResolvedValue({ steps: [], failed: 0 });
    q("delete-run")!.click();
    await vi.waitFor(() => expect(api.deleteItem).toHaveBeenCalled());
    expect(api.deleteItem.mock.calls[0]![0].torrents).toEqual([
      { ...own, delete_data: false },
      { ...sibling, delete_data: false },
    ]);
  });

  it("只删任务的辅种不再显示连数据删除，取消勾选时也不声称会删任务", async () => {
    api.startLinkScan.mockResolvedValue(
      scanOf({
        keep_data: [{ downloader_id: 1, hash: "x9", reason: "数据在停用下载器目录里" }],
      }),
    );
    await mountDialog(itemTarget());
    segment("彻底删除").click();
    await vi.waitFor(() => expect(q("delete-links-found")).not.toBeNull());
    expect(text("delete-linked")).toContain("只删种子");
    expect(text("delete-linked")).not.toContain("连数据一起删");
    expect(text("delete-summary")).toContain("其他位置的 1 个硬链接");
    box(q("delete-linked-check")!).click();
    await flush();
    expect(text("delete-linked")).not.toContain("只删种子");
    expect(text("delete-links")).not.toContain("只删种子、数据留着");
    expect(text("delete-where-keep")).toContain("/downloads/copies");
  });
});

it("文件列表未核实时不报会删除的位置，仍能切回只删订阅", async () => {
  api.startLinkScan.mockResolvedValue(scanOf({ unreachable: ["文件列表未核实"] }));
  await mountDialog(itemTarget({ preset: { kind: "item", subscription: 5 } }));
  segment("彻底删除").click();
  await vi.waitFor(() => expect(q("delete-links-found")).not.toBeNull());
  expect(text("delete-links")).toContain("文件列表未核实");
  expect(text("delete-summary")).not.toContain("将删除");
  expect(qa("delete-where-row")).toHaveLength(0);
  expect((q("delete-run") as HTMLButtonElement).disabled).toBe(true);
  segment("只删订阅").click();
  await flush();
  expect(text("delete-summary")).toBe("只删除订阅");
  expect((q("delete-run") as HTMLButtonElement).disabled).toBe(false);
});

it("硬链接数量对得上但种子未核实时不下结论，重新查找只更新预览并重新核对保护", async () => {
  const reason =
    "下载器「qb」有 3 个种子的文件列表未核实（读取失败 2 个、信息不完整 1 个），请检查下载器连接、目录挂载和路径映射";
  api.startLinkScan
    .mockResolvedValueOnce(
      scanOf({
        targets: [{ ...scanOf().targets[0]!, nlink: 2, extra: [], missing: 0 }],
        extra_links: 0,
        extra_bytes: 0,
        linked_torrents: [],
        unreachable: [reason],
      }),
    )
    .mockResolvedValueOnce(scanOf({ id: "s2" }));
  await mountDialog(itemTarget({ preset: { kind: "item", subscription: 5 } }), {
    ...board,
    torrents: [],
  });
  segment("彻底删除").click();
  await vi.waitFor(() => expect(q("delete-links-found")).not.toBeNull());
  expect(text("delete-links")).toContain(reason);
  expect(text("delete-links-found")).toContain("尚未确认是否有其他种子在用这些文件");
  expect(text("delete-links")).not.toContain("没有其他位置的硬链接");
  expect(text("delete-links")).not.toContain("会删掉这些位置的内容");
  expect(text("delete-torrents")).not.toContain("没有关联的种子");
  expect(text("delete-links")).toContain("只删订阅");
  expect((q("delete-run") as HTMLButtonElement).disabled).toBe(true);

  api.deletePreview.mockResolvedValue(board);
  q("delete-links-retry")!.click();
  await vi.waitFor(() => expect(api.startLinkScan).toHaveBeenCalledTimes(2));
  await vi.waitFor(() => expect(q("delete-linked")).not.toBeNull());
  expect(api.deletePreview).toHaveBeenCalledTimes(2);
  expect(q("delete-links-retry")).toBeNull();
  expect(text("delete-links")).not.toContain(reason);
  expect(box(qa("delete-torrent-check")[1]!).disabled).toBe(true);
  expect((q("delete-run") as HTMLButtonElement).disabled).toBe(false);
  expect(api.deleteItem).not.toHaveBeenCalled();
  expect(api.remove).not.toHaveBeenCalled();
});

it("重新查找时订阅已更换，停止查找且不允许用旧预览删除", async () => {
  api.startLinkScan.mockResolvedValue(scanOf({ unreachable: ["文件列表未核实"] }));
  await mountDialog(itemTarget({ preset: { kind: "item", subscription: 5 } }));
  segment("彻底删除").click();
  await vi.waitFor(() => expect(q("delete-links-retry")).not.toBeNull());
  api.deletePreview.mockResolvedValue({
    ...board,
    subscriptions: [{ ...board.subscriptions[0]!, id: 6 }],
  });
  q("delete-links-retry")!.click();
  await vi.waitFor(() => expect(text("delete-error")).toContain("订阅已变化"));
  expect(api.startLinkScan).toHaveBeenCalledTimes(1);
  expect(q("delete-sub-only")).toBeNull();
  expect((q("delete-run") as HTMLButtonElement).disabled).toBe(true);
  expect(api.deleteItem).not.toHaveBeenCalled();
});

it("库内做种的辅种必须与同一位置的库文件同时确认，不同路径的硬链接仍能独立删除", async () => {
  const location = file(1).path;
  const linked = {
    ...scanOf().linked_torrents[0]!,
    paths: [location],
    deletable: false,
    why: "受保护",
  };
  api.startLinkScan.mockResolvedValue(scanOf({ linked_torrents: [linked] }));
  await mountDialog(itemTarget(), { ...board, torrents: [] });
  segment("彻底删除").click();
  await vi.waitFor(() => expect(q("delete-links-found")).not.toBeNull());
  expect(text("delete-summary")).toContain("同一位置");
  expect(q("delete-path-conflict")).not.toBeNull();
  expect((q("delete-run") as HTMLButtonElement).disabled).toBe(true);
  box(q("delete-linked-force")!).click();
  await flush();
  expect(q("delete-path-conflict")).toBeNull();
  expect((q("delete-run") as HTMLButtonElement).disabled).toBe(false);
  box(q("delete-linked-check")!).click();
  await flush();
  expect(q("delete-path-conflict")).not.toBeNull();
  expect((q("delete-run") as HTMLButtonElement).disabled).toBe(true);
});

it("停用目录里直接在用的库文件也受保护", async () => {
  api.startLinkScan.mockResolvedValue(
    scanOf({ retained_paths: [{ path: file(1).path, reason: "停用的下载器目录" }] }),
  );
  await mountDialog(itemTarget(), { ...board, torrents: [] });
  segment("彻底删除").click();
  await vi.waitFor(() => expect(q("delete-links-found")).not.toBeNull());
  expect(q("delete-path-conflict")).not.toBeNull();
  expect((q("delete-run") as HTMLButtonElement).disabled).toBe(true);
});
