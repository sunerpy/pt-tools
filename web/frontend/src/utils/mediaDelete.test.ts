/*
 * 钉子（媒体中心 M7）：删除一部片的文字与勾选。标题；「处理」的范围；默认勾哪些（大图、种子行、处理三种打开方式）；
 * 库文件那一行的说明；种子行的标题与说明；共用数据只删种子；请求体（受保护的要确认、按下载器编号与 hash）；底部的摘要。
 */
import { describe, expect, it } from "vitest";

import type {
  DeleteFile,
  DeletePreview,
  DeleteTorrent,
  LinkedTorrentView,
  LinkScan,
  MediaIssue,
} from "@/api";

import {
  addLinked,
  canDelete,
  defaultChoice,
  deleteRequest,
  deleteLocations,
  deleteModes,
  deleteSummary,
  deleteTitle,
  deleteTorrentSub,
  deleteTorrentTitle,
  existingLine,
  fileGroups,
  fileMeta,
  filesView,
  heldLinks,
  initialMode,
  issueLine,
  issueSelector,
  linkedRows,
  linkedSub,
  linkedTitle,
  modeChoice,
  modeDesc,
  pausable,
  protectedText,
  purgeableLinks,
  purgeResult,
  resultFailed,
  resultText,
  scanBlocked,
  scanNotes,
  scanProgress,
  scopeText,
  sharedBy,
  sharedNote,
  stepKindLabel,
  subscriptionOptions,
  torrentKey,
} from "./mediaDelete";

const GB = 1024 ** 3;
const sel = { media_type: "tv" as const, tmdb_id: 100088, season: 2 };

const file = (id: number, over: Partial<DeleteFile> = {}): DeleteFile => ({
  id,
  path: `/media/tv/长夜将尽 (2025)/Season 02/E0${id}.mkv`,
  library: "剧集库",
  mode: "hardlink",
  existing: false,
  size: 6.8 * GB,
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
  hash: "AAA",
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

const ok = torrent({});
const hr = torrent({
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
});
const dl = torrent({
  site: "HDSky",
  episodes: "E07",
  hash: "ccc",
  state: "downloading",
  percent: 63,
  deletable: false,
  reason: "受保护：下载中",
  rule: "downloading",
  why: "还在下载（63%）",
});

const preview = (over: Partial<DeletePreview> = {}): DeletePreview => ({
  files: [1, 2, 3, 4, 5, 6].map((n) => file(n, { size: (41.2 / 6) * GB })),
  torrents: [ok, hr, dl],
  subscriptions: [{ id: 5, status: "active", season: 2, follow: true }],
  issues: [],
  errors: [],
  ...over,
});

describe("标题与范围", () => {
  it("标题写名字、季与集", () => {
    const t = (selector: typeof sel & { episodes?: number[]; all_seasons?: boolean }) =>
      deleteTitle({ selector, title: "长夜将尽", preset: { kind: "item" } });
    expect(t(sel)).toBe("删除《长夜将尽》第 2 季");
    expect(t({ ...sel, episodes: [3] })).toBe("删除《长夜将尽》第 2 季 E03");
    expect(t({ ...sel, episodes: [1, 2, 3, 5] })).toBe("删除《长夜将尽》第 2 季 E01–E03、E05");
    expect(t({ ...sel, season: 0 })).toBe("删除《长夜将尽》特别篇");
    expect(
      deleteTitle({
        selector: { media_type: "movie", tmdb_id: 693134, season: 0 },
        title: "沙丘2",
        preset: { kind: "item" },
      }),
    ).toBe("删除《沙丘2》");
    expect(scopeText(sel)).toBe("这一季");
    expect(scopeText({ ...sel, episodes: [3] })).toBe("这几集");
    expect(scopeText({ media_type: "movie", tmdb_id: 1, season: 0 })).toBe("这部电影");
    const whole = { media_type: "tv" as const, tmdb_id: 100088, season: 0, all_seasons: true };
    expect(t(whole)).toBe("删除《长夜将尽》整部剧");
    expect(scopeText(whole)).toBe("这部剧");
    expect(filesView([], whole).line).toBe("库里没有这部剧的文件");
  });

  it("「处理」的范围：第一个问题那一季里有问题的集；有不知道是哪一集的就整季；电影是整部", () => {
    expect(
      issueSelector("tv", 9, [
        { id: 1, season: 2, episode: 5 },
        { id: 2, season: 2, episode: 3 },
        { id: 3, season: 2, episode: 5 },
        { id: 4, season: 3, episode: 1 },
      ]),
    ).toEqual({ media_type: "tv", tmdb_id: 9, season: 2, episodes: [3, 5] });
    expect(issueSelector("tv", 9, [{ id: 1, season: 2 }])).toEqual({
      media_type: "tv",
      tmdb_id: 9,
      season: 2,
      episodes: [],
    });
    expect(issueSelector("movie", 9, [{ id: 1 }])).toEqual({
      media_type: "movie",
      tmdb_id: 9,
      season: 0,
    });
  });

  it("要处理的问题怎么写", () => {
    const is = (over: Partial<MediaIssue>): MediaIssue => ({
      id: 1,
      kind: "server_removed",
      status: "open",
      server_id: 1,
      server_name: "Jellyfin",
      server_item_id: "x",
      history_id: 0,
      media_type: "tv",
      tmdb_id: 9,
      season: 2,
      episode: 3,
      title: "",
      detail: "",
      created_at: "",
      updated_at: "",
      ...over,
    });
    expect(issueLine(is({}))).toBe("S02E03 在 Jellyfin 里被删了");
    expect(issueLine(is({ kind: "library_missing", episode: 5 }))).toBe("S02E05 库里的文件不见了");
    expect(issueLine(is({ episode: 0, server_name: "" }))).toBe("S02 在 媒体服务器 里被删了");
    expect(issueLine(is({ media_type: "movie", kind: "library_missing" }))).toBe(
      "库里的文件不见了",
    );
  });
});

describe("默认勾选", () => {
  it("大图打开：库里的文件、能删的种子、暂停订阅；受保护的与种子里还有没选的集的不勾", () => {
    const p = preview({ torrents: [ok, hr, dl, torrent({ hash: "ddd", covers_more: true })] });
    const c = defaultChoice(p, { kind: "item" }, "tv");
    expect(c.files).toBe(true);
    expect(c.existing).toBe(false);
    expect(c.subscription).toBe("pause");
    expect(Object.fromEntries(Object.entries(c.torrents).map(([k, v]) => [k, v.on]))).toEqual({
      "1|aaa": true,
      "2|bbb": false,
      "1|ccc": false,
      "1|ddd": false,
    });
    expect(Object.values(c.torrents).every((t) => t.data && !t.force)).toBe(true);
    expect(defaultChoice(p, { kind: "issues" }, "tv").files).toBe(true);
  });

  it("「删除这个种子」：只勾那一个（按下载器编号与 hash），不勾库文件，订阅保留；受保护的也不勾", () => {
    const p = preview({ torrents: [ok, torrent({ downloader_id: 2, hash: "aaa" }), hr] });
    const c = defaultChoice(p, { kind: "torrent", key: { downloader_id: 2, hash: "AAA" } }, "tv");
    expect(c.files).toBe(false);
    expect(c.subscription).toBe("keep");
    expect(c.torrents["1|aaa"]!.on, "另一台下载器上同一个 hash 的不勾").toBe(false);
    expect(c.torrents["2|aaa"]!.on).toBe(true);
    const guarded = defaultChoice(
      p,
      { kind: "torrent", key: { downloader_id: 2, hash: "bbb" } },
      "tv",
    );
    expect(guarded.torrents["2|bbb"]!.on).toBe(false);
  });

  it("没有 pt-tools 放进去的文件时不勾库文件", () => {
    const p = preview({ files: [file(1, { existing: true, mode: "existing" })] });
    expect(defaultChoice(p, { kind: "item" }, "tv").files).toBe(false);
  });
});

describe("库里的文件", () => {
  it("说明写个数、大小与方式；换了的、不在了的、移动整理的另起一行", () => {
    expect(filesView(preview().files, sel)).toEqual({
      line: "6 个文件 · 41.2 GB · 都是硬链接，种子里的数据不受影响",
      notes: [],
      enabled: true,
    });
    const mixed = [
      file(1),
      file(2, { mode: "copy", state: "changed" }),
      file(3, { mode: "copy", state: "missing" }),
      file(4, { mode: "move", deletable: false }),
      file(5, { mode: "existing", existing: true }),
    ];
    expect(filesView(mixed, sel)).toEqual({
      line: "3 个文件 · 13.6 GB · 硬链接 1 个、复制 2 个，种子里的数据不受影响",
      notes: [
        "1 个已经不在了，删的是记录",
        "1 个换成了别的文件，只删记录、留着文件",
        "1 个是移动整理的，是唯一的一份，不在这里删",
      ],
      enabled: true,
    });
    expect(filesView([file(1, { mode: "symlink" })], sel).line).toContain("都是软链接");
    expect(filesView([file(1, { mode: "copy" })], sel).line).toContain("都是复制出来的");
    expect(filesView([file(1)], sel, true).line, "彻底删除时种子的数据也删").toBe(
      "1 个文件 · 6.8 GB · 都是硬链接",
    );
    expect(filesView([], sel)).toEqual({ line: "库里没有这一季的文件", notes: [], enabled: false });
    expect(filesView([], { media_type: "movie", tmdb_id: 1, season: 0 }).line).toBe(
      "库里没有这部电影的文件",
    );
    expect(filesView([file(4, { mode: "move", deletable: false })], sel)).toEqual({
      line: "没有 pt-tools 放进去的文件",
      notes: ["1 个是移动整理的，是唯一的一份，不在这里删"],
      enabled: false,
    });
    expect(fileGroups(mixed)).toEqual({
      placed: [mixed[0], mixed[1], mixed[2]],
      existing: [mixed[4]],
      locked: [mixed[3]],
    });
    expect(existingLine(mixed)).toBe("1 个文件 · 6.8 GB · 导入前就在库里，删了就没有了");
    expect(fileMeta(file(1))).toBe("S02E01 · 剧集库 · 硬链接 · 6.8 GB");
    expect(fileMeta(file(3, { episode_end: 4, library: undefined, size: 0 }))).toBe(
      "S02E03–E04 · 硬链接",
    );
    expect(fileMeta(file(1, { episode: 0, mode: "existing" }))).toBe("剧集库 · 已有文件 · 6.8 GB");
  });
});

describe("种子行", () => {
  it("标题写站点、集与下载器；说明写分享率、做种与 H&R；受保护的写原因", () => {
    expect(deleteTorrentTitle(ok)).toBe("OurBits · S02E01–E04 · qb");
    expect(deleteTorrentTitle(hr)).toBe("HDSky · S02E05–E06 · tr");
    expect(
      deleteTorrentTitle(torrent({ site: "", season: 0, episodes: "", version: "2160p FRDS" })),
    ).toBe("下载器里 · 2160p FRDS · qb");
    expect(deleteTorrentSub(ok)).toBe("分享率 1.31 · 做种 18 天 · H&R 已满足");
    expect(deleteTorrentSub(torrent({ reason: "可以删" }))).toBe("分享率 1.31 · 做种 18 天");
    expect(protectedText(hr)).toBe("受保护：H&R 要求做种 7 天，还差 2 天");
    expect(protectedText(dl)).toBe("受保护：还在下载（63%）");
    expect(
      protectedText(torrent({ why: undefined, protection: "", reason: "受保护：标签 keep" })),
    ).toBe("受保护：标签 keep");
  });

  it("共用数据：同一台下载器里还用着这份数据、这次又不删的种子；一起删的不算", () => {
    const a = torrent({
      hash: "aaa",
      shares: [
        { hash: "eee", name: "别的种子" },
        { hash: "ccc", name: "E07" },
      ],
    });
    const p = preview({ torrents: [a, dl] });
    const c = defaultChoice(p, { kind: "item" }, "tv");
    expect(sharedBy(a, c)).toEqual(["别的种子", "E07"]);
    c.torrents["1|ccc"]!.on = true;
    expect(sharedBy(a, c), "E07 这次一起删").toEqual(["别的种子"]);
    expect(sharedBy(torrent({ shares: [{ hash: "fff", name: "" }] }), c)).toEqual(["fff"]);
  });

  it("只删种子的原因：确实共用的写共用；只剩读不到文件列表的写没法确认", () => {
    const a = torrent({
      hash: "aaa",
      shares: [
        { hash: "ccc", name: "E07" },
        { hash: "ddd", name: "整季包", unsure: true },
      ],
    });
    const p = preview({ torrents: [a, dl] });
    const c = defaultChoice(p, { kind: "item" }, "tv");
    expect(sharedNote(a, c)).toBe("数据还有别的种子在用（E07），只删种子");
    c.torrents["1|ccc"]!.on = true;
    expect(sharedNote(a, c), "E07 这次一起删").toBe(
      "读不到文件列表，没法确认数据有没有别的种子（整季包）在用，只删种子",
    );
    expect(sharedBy(a, c), "没法确认的照样只删种子").toEqual(["整季包"]);
    expect(sharedNote(torrent({ shares: [] }), c)).toBe("");
  });
});

describe("请求体与摘要", () => {
  it("默认：库文件、能删的种子连数据、暂停追剧", () => {
    const p = preview();
    const c = defaultChoice(p, { kind: "item" }, "tv");
    const req = deleteRequest(sel, p, c);
    expect(req).toEqual({
      ...sel,
      history_ids: [1, 2, 3, 4, 5, 6],
      expected_subscription_ids: [5],
      allow_existing: false,
      torrents: [{ downloader_id: 1, hash: "AAA", delete_data: true }],
      confirm_protected: [],
      subscription: "pause",
    });
    expect(deleteSummary(req, p)).toBe("将删除 6 个库文件、1 个种子（连数据），暂停追剧");
    expect(canDelete(req, p)).toBe(true);
  });

  it("受保护的勾了「仍然删除」才删，并按（下载器编号, hash）写进确认；只删种子、删除订阅", () => {
    const p = preview();
    const c = defaultChoice(p, { kind: "item" }, "tv");
    c.torrents["2|bbb"]!.on = true;
    expect(deleteRequest(sel, p, c).torrents, "没勾「仍然删除」不删").toHaveLength(1);
    c.torrents["2|bbb"]!.force = true;
    c.torrents["1|aaa"]!.data = false;
    c.subscription = "delete";
    const req = deleteRequest(sel, p, c);
    expect(req.torrents).toEqual([
      { downloader_id: 1, hash: "AAA", delete_data: false },
      { downloader_id: 2, hash: "bbb", delete_data: true },
    ]);
    expect(req.confirm_protected).toEqual([{ downloader_id: 2, hash: "bbb" }]);
    expect(deleteSummary(req, p)).toBe("将删除 6 个库文件、2 个种子（1 个连数据），删除订阅");
    c.torrents["2|bbb"]!.data = false;
    expect(deleteSummary(deleteRequest(sel, p, c), p)).toBe(
      "将删除 6 个库文件、2 个种子（只删种子），删除订阅",
    );
  });

  it("共用数据的只删种子；导入前就有的文件要另外勾", () => {
    const shared = torrent({ shares: [{ hash: "eee", name: "别的种子" }] });
    const p = preview({
      torrents: [shared],
      files: [file(1), file(2, { existing: true, mode: "existing" })],
    });
    const c = defaultChoice(p, { kind: "item" }, "tv");
    let req = deleteRequest(sel, p, c);
    expect(req.torrents[0]!.delete_data).toBe(false);
    expect(req.history_ids).toEqual([1]);
    expect(req.allow_existing).toBe(false);
    c.existing = true;
    req = deleteRequest(sel, p, c);
    expect(req.history_ids).toEqual([1, 2]);
    expect(req.allow_existing).toBe(true);
    c.files = false;
    expect(deleteRequest(sel, p, c).history_ids, "两个勾选框各管各的").toEqual([2]);
  });

  it("什么也没选：不能删；只处理订阅时写「只暂停追剧」；没有订阅时订阅发 keep", () => {
    const p = preview();
    const c = defaultChoice(p, { kind: "torrent", key: { downloader_id: 9, hash: "zzz" } }, "tv");
    let req = deleteRequest(sel, p, c);
    expect(deleteSummary(req, p)).toBe("没有选要删的");
    expect(canDelete(req, p)).toBe(false);
    c.subscription = "pause";
    req = deleteRequest(sel, p, c);
    expect(deleteSummary(req, p)).toBe("只暂停追剧");
    expect(canDelete(req, p)).toBe(true);
    const none = preview({ subscriptions: [] });
    const r2 = deleteRequest(sel, none, defaultChoice(none, { kind: "item" }, "tv"));
    expect(r2.subscription).toBe("keep");
    const pickedPause = {
      ...defaultChoice(none, { kind: "item" }, "tv"),
      subscription: "pause" as const,
    };
    expect(
      deleteRequest(sel, none, pickedPause).subscription,
      "没有订阅时不管选了什么都发 keep",
    ).toBe("keep");
    expect(deleteSummary(r2, none)).toBe("将删除 6 个库文件、1 个种子（连数据）");
    const movieSub = preview({
      subscriptions: [{ id: 9, status: "active", season: 0, follow: false }],
    });
    expect(
      deleteSummary(
        deleteRequest(sel, movieSub, defaultChoice(movieSub, { kind: "item" }, "tv")),
        movieSub,
      ),
    ).toBe("将删除 6 个库文件、1 个种子（连数据），暂停订阅");
  });

  it("订阅的三个选项：追剧与电影的叫法", () => {
    expect(subscriptionOptions(preview(), "tv")).toEqual([
      {
        value: "pause",
        label: "暂停追剧",
        desc: "推荐：不暂停的话，台账会把删掉的集当成缺的，再去下一遍",
      },
      { value: "delete", label: "删除订阅", desc: "以后不再找这一季" },
      { value: "keep", label: "保留，继续追", desc: "只删这次选的文件和种子" },
    ]);
    const movie = subscriptionOptions(
      preview({ subscriptions: [{ id: 9, status: "active", season: 0, follow: false }] }),
      "movie",
    );
    expect(movie.map((o) => o.label)).toEqual(["暂停订阅", "删除订阅", "保留订阅"]);
    expect(movie[0]!.desc).toBe("推荐：不暂停的话，还在找的订阅会再去下一遍");
    expect(movie[1]!.desc).toBe("以后不再找这部电影");
  });

  it("没有要暂停的订阅：暂停那一项写明为什么，默认保留，摘要不写暂停", () => {
    const sub = (status: "active" | "paused" | "pending" | "done") => ({
      id: 9,
      status,
      season: 2,
      follow: false,
    });
    const pauseDesc = (p: DeletePreview, kind: "tv" | "movie") =>
      subscriptionOptions(p, kind)[0]!.desc;
    const paused = preview({ subscriptions: [sub("paused")] });
    expect(pausable(paused, "tv")).toBe(0);
    expect(pauseDesc(paused, "tv")).toBe("不用暂停：已经暂停了");
    expect(pauseDesc(preview({ subscriptions: [sub("pending")] }), "tv")).toBe(
      "不用暂停：待确认的订阅不会去下",
    );
    const doneMovie = preview({ subscriptions: [sub("done")] });
    expect(pausable(doneMovie, "movie")).toBe(0);
    expect(pauseDesc(doneMovie, "movie")).toBe("不用暂停：已经完成了，不会再去下");
    expect(pausable(doneMovie, "tv"), "完成了的剧集也要暂停：台账会把删掉的集当成缺的").toBe(1);
    expect(pauseDesc(preview({ subscriptions: [sub("paused"), sub("pending")] }), "tv")).toBe(
      "不用暂停：现在不会去下",
    );

    const c = defaultChoice(paused, { kind: "item" }, "tv");
    expect(c.subscription).toBe("keep");
    let req = deleteRequest(sel, paused, c);
    expect(deleteSummary(req, paused)).toBe("将删除 6 个库文件、1 个种子（连数据）");
    // 只选了暂停一个已经暂停的订阅：没有要做的
    const nothing = defaultChoice(
      paused,
      { kind: "torrent", key: { downloader_id: 9, hash: "zzz" } },
      "tv",
    );
    nothing.subscription = "pause";
    req = deleteRequest(sel, paused, nothing);
    expect(deleteSummary(req, paused)).toBe("没有选要删的");
    expect(canDelete(req, paused)).toBe(false);
    nothing.subscription = "delete";
    req = deleteRequest(sel, paused, nothing);
    expect(deleteSummary(req, paused)).toBe("只删除订阅");
    expect(canDelete(req, paused)).toBe(true);
  });

  it("结果：每一步的类别与一句话", () => {
    expect(stepKindLabel("subscription")).toBe("订阅");
    expect(stepKindLabel("torrent")).toBe("种子");
    expect(stepKindLabel("file")).toBe("库文件");
    const step = { kind: "file" as const, target: "/x", ok: true, message: "删了" };
    expect(resultText({ steps: [step, step], failed: 0 })).toBe("删完了，2 步都做成了");
    expect(resultText({ steps: [step, { ...step, ok: false }], failed: 1 })).toBe(
      "1 步没做成，原因写在下面；做成了的不受影响",
    );
    expect(resultText({ steps: [], failed: 0 })).toBe("没有要做的");
    expect(torrentKey({ downloader_id: 3, hash: "ABC" })).toBe("3|abc");
  });
});

const linkedView = (over: Partial<LinkedTorrentView> = {}): LinkedTorrentView => ({
  downloader_id: 1,
  downloader: "qb",
  hash: "x9",
  name: "The.Long.Night.S02E01.Other",
  paths: ["/downloads/copies/e01.mkv"],
  present: true,
  deletable: true,
  ...over,
});

const scan = (over: Partial<LinkScan> = {}): LinkScan => ({
  id: "s1",
  status: "done",
  scanned: 10,
  incomplete: false,
  unsupported: false,
  targets: [],
  linked: [],
  unknown: [],
  problems: [],
  kept: [],
  partial: [],
  unreachable: [],
  notes: [],
  extra_links: 0,
  extra_bytes: 0,
  linked_torrents: [],
  ...over,
});

describe("删除方式与彻底删除", () => {
  it("会删掉的位置：库里的文件按目录、种子的数据按路径；不删的库文件与只删种子的数据写进留着", () => {
    const withPath = torrent({ path: "/downloads/The.Long.Night.S02E01-E04" });
    const p = preview({ torrents: [withPath, hr, dl] });
    const dir = "/media/tv/长夜将尽 (2025)/Season 02";
    const lib = {
      label: "库里的文件（连字幕、NFO 与图片）",
      path: dir,
      meta: "6 个文件 · 41.2 GB",
    };
    const data = {
      label: "种子的数据 · OurBits · qb",
      path: "/downloads/The.Long.Night.S02E01-E04",
      meta: "27.3 GB",
    };

    const custom = deleteRequest(sel, p, defaultChoice(p, { kind: "item" }, "tv"));
    expect(deleteLocations(custom, p, null, false)).toEqual({
      del: [lib, data],
      keep: [],
      pending: false,
    });

    // 下载器删除：库里的文件留着
    const down = deleteRequest(sel, p, modeChoice(p, "downloader", "tv"));
    expect(deleteLocations(down, p, null, false)).toEqual({
      del: [data],
      keep: [{ label: "库里的文件", path: dir, meta: "6 个文件 · 41.2 GB" }],
      pending: false,
    });

    // 只删订阅：什么都不删，库里的文件留着
    const only = deleteRequest(
      sel,
      p,
      modeChoice(p, "subscription", "tv", [], { kind: "item", subscription: 5 }),
    );
    expect(deleteLocations(only, p, null, false).del).toEqual([]);

    // 还有别的种子用着这份数据：只删种子，数据留着
    const shared = preview({
      torrents: [torrent({ path: "/downloads/A", shares: [{ hash: "zz", name: "Other" }] })],
    });
    const sreq = deleteRequest(sel, shared, defaultChoice(shared, { kind: "item" }, "tv"));
    expect(deleteLocations(sreq, shared, null, false).keep).toEqual([
      { label: "种子的数据 · OurBits · qb", path: "/downloads/A", meta: "只删种子、数据留着" },
    ]);
  });

  it("彻底删除会删掉的位置：加上辅种的数据与其他位置的链接（不删的不算）；查找完以前写明还要等；复查出只删种子的写进留着", () => {
    const p = preview({ torrents: [torrent({ path: "/downloads/The.Long.Night.S02E01-E04" })] });
    const target = {
      key: "k",
      file_id: "k:1:2",
      size: GB,
      nlink_known: true,
      sources: [{ kind: "record" as const, record_id: 1, path: "/media/tv/S02E01.mkv" }],
      known: ["/downloads/a.mkv", "/media/tv/S02E01.mkv"],
      extra: [
        { path: "/downloads/copies/e01.mkv", root: "/downloads" },
        { path: "/other/a.mkv", root: "/other" },
        { path: "/other/b.mkv", root: "/other" },
        { path: "/held/c.mkv", root: "/held" },
      ],
      missing: 0,
    };
    const s = scan({
      targets: [target],
      extra_links: 4,
      extra_bytes: GB,
      linked_torrents: [linkedView()],
      unknown: [{ ...linkedView({ hash: "u1", name: "可能在用" }), paths: ["/held/c.mkv"] }],
    });
    const linked = linkedRows(s);
    const req = deleteRequest(sel, p, modeChoice(p, "purge", "tv", linked), {
      scanID: "s1",
      linked,
    });
    const w = deleteLocations(req, p, s, true, heldLinks(s, req));
    expect(w.pending).toBe(false);
    expect(w.del.map((l) => [l.label, l.path, l.meta])).toEqual([
      [
        "库里的文件（连字幕、NFO 与图片）",
        "/media/tv/长夜将尽 (2025)/Season 02",
        "6 个文件 · 41.2 GB",
      ],
      ["种子的数据 · OurBits · qb", "/downloads/The.Long.Night.S02E01-E04", "27.3 GB"],
      ["辅种的数据 · The.Long.Night.S02E01.Other · qb", "/downloads/copies", "1 个文件"],
      ["其他位置的硬链接", "/other", "2 个链接"],
    ]);

    expect(deleteLocations(req, p, scan({ status: "running" }), true).pending).toBe(true);
    expect(deleteLocations(req, p, null, true).pending).toBe(true);

    const keepData = scan({ ...s, keep_data: [{ downloader_id: 1, hash: "aaa", reason: "x" }] });
    const k = deleteLocations(req, p, keepData, true, heldLinks(keepData, req));
    expect(k.keep).toEqual([
      {
        label: "种子的数据 · OurBits · qb",
        path: "/downloads/The.Long.Night.S02E01-E04",
        meta: "只删种子、数据留着",
      },
    ]);
  });

  it("从追剧与订阅打开：多一种「只删订阅」并默认选它，订阅默认删除；别处打开时没有这一种", () => {
    const fromSub = { kind: "item" as const, subscription: 5 };
    expect(deleteModes(fromSub).map((m) => m.label)).toEqual([
      "只删订阅",
      "下载器删除",
      "彻底删除",
      "自定义",
    ]);
    expect(deleteModes({ kind: "item" }).map((m) => m.value)).toEqual([
      "downloader",
      "purge",
      "custom",
    ]);
    expect(initialMode(fromSub)).toBe("subscription");
    expect(initialMode({ kind: "item" })).toBe("custom");
    expect(modeDesc("subscription")).toBe(
      "只删除订阅，以后不再找；下载器里的种子和库里的文件都留着",
    );

    const p = preview({ files: [file(1), file(2, { mode: "existing", existing: true })] });
    const only = modeChoice(p, "subscription", "tv", [], fromSub);
    expect([only.files, only.existing]).toEqual([false, false]);
    expect(
      Object.values(only.torrents).some((t) => t.on),
      "种子一个都不勾",
    ).toBe(false);
    expect(only.subscription).toBe("delete");
    const req = deleteRequest(sel, p, only);
    expect(req).toMatchObject({ history_ids: [], torrents: [], subscription: "delete" });
    expect(canDelete(req, p)).toBe(true);
    expect(deleteSummary(req, p)).toBe("只删除订阅");

    // 换成别的方式时订阅照样默认删除（是从删除订阅进来的），勾选同那种方式
    const purge = modeChoice(p, "purge", "tv", [], fromSub);
    expect([purge.files, purge.existing, purge.subscription]).toEqual([true, true, "delete"]);
    expect(modeChoice(p, "downloader", "tv", [], fromSub).subscription).toBe("delete");
    expect(defaultChoice(p, fromSub, "tv").subscription).toBe("delete");
    expect(
      defaultChoice(preview({ subscriptions: [] }), fromSub, "tv").subscription,
      "订阅已经不在了：保留",
    ).toBe("keep");
  });

  it("下载器删除：只勾能删的种子，不动库里的文件；彻底删除：库里的全部文件与能删的关联种子；自定义同打开时", () => {
    const p = preview({ files: [file(1), file(2, { mode: "existing", existing: true })] });
    const down = modeChoice(p, "downloader", "tv");
    expect([down.files, down.existing]).toEqual([false, false]);
    expect(down.torrents[torrentKey(ok)]!.on).toBe(true);
    expect(down.torrents[torrentKey(hr)]!.on).toBe(false);
    expect(down.subscription).toBe("pause");
    const purge = modeChoice(p, "purge", "tv", [
      linkedView(),
      linkedView({ hash: "gone", present: false }),
    ]);
    expect([purge.files, purge.existing]).toEqual([true, true]);
    expect(purge.torrents["1|x9"]).toEqual({ on: true, force: false, data: true });
    expect(purge.torrents["1|gone"], "不在下载器里的不用删").toBeUndefined();
    expect(modeChoice(p, "custom", "tv")).toEqual(defaultChoice(p, { kind: "item" }, "tv"));

    // 查找做完以后补上：已经有的勾选不动
    const c = modeChoice(p, "purge", "tv");
    c.torrents["1|x9"] = { on: false, force: false, data: true };
    addLinked(c, [linkedView(), linkedView({ hash: "x10", deletable: false })]);
    expect(c.torrents["1|x9"]!.on).toBe(false);
    expect(c.torrents["1|x10"]).toEqual({ on: false, force: false, data: true });
  });

  it("彻底删除的请求：带查找编号，勾了的关联种子连数据删、受保护的要确认；摘要写其他位置的链接", () => {
    const p = preview({ torrents: [ok] });
    const linked = [linkedView(), linkedView({ hash: "x10", deletable: false })];
    const c = modeChoice(p, "purge", "tv", linked);
    c.torrents["1|x10"] = { on: true, force: true, data: true };
    const req = deleteRequest(sel, p, c, { scanID: "s1", linked });
    expect(req).toMatchObject({
      purge: true,
      link_scan_id: "s1",
      history_ids: [1, 2, 3, 4, 5, 6],
      torrents: [
        { downloader_id: 1, hash: "AAA", delete_data: true },
        { downloader_id: 1, hash: "x9", delete_data: true },
        { downloader_id: 1, hash: "x10", delete_data: true },
      ],
      confirm_protected: [{ downloader_id: 1, hash: "x10" }],
    });
    expect(deleteSummary(req, p, 3)).toBe(
      "将删除 6 个库文件、3 个种子（连数据）、其他位置的 3 个硬链接，暂停追剧",
    );
    expect(deleteRequest(sel, p, c)).not.toHaveProperty("purge");
    expect(deleteSummary(deleteRequest(sel, p, c), p, 3), "不是彻底删除时不写链接").toBe(
      "将删除 6 个库文件、1 个种子（连数据），暂停追剧",
    );
    expect(linkedTitle(linkedView())).toBe("辅种 · The.Long.Night.S02E01.Other · qb");
    expect(linkedSub(linkedView({ paths: ["/a/1.mkv", "/b/2.mkv", "/c/3.mkv", "/d/4.mkv"] }))).toBe(
      "用着同一份文件：1.mkv、2.mkv、3.mkv 等 4 个",
    );
    expect(
      linkedRows(scan({ status: "running", linked_torrents: [linkedView()] })),
      "没找完不列",
    ).toEqual([]);
    expect(
      linkedRows(scan({ linked_torrents: [linkedView(), linkedView({ present: false })] })),
    ).toHaveLength(1);
  });

  it("不删的链接：只用着一部分的、可能在用的种子与这次不删的关联种子用着的；查找结果与摘要只算会删的", () => {
    const target = {
      key: "k",
      file_id: "k:1:2",
      size: GB,
      nlink_known: true,
      sources: [{ kind: "record" as const, record_id: 1, path: "/media/tv/S02E01.mkv" }],
      known: ["/downloads/a.mkv", "/media/tv/S02E01.mkv"],
      extra: [
        { path: "/downloads/P/e01.mkv", root: "/downloads" },
        { path: "/downloads/copies/e01.mkv", root: "/downloads" },
        { path: "/other/a.mkv", root: "/other" },
      ],
      missing: 0,
    };
    const pack = {
      downloader_id: 1,
      downloader: "qb",
      hash: "p1",
      name: "整季包",
      paths: ["/downloads/P/e01.mkv"],
      other: 1,
      other_bytes: GB,
    };
    const s = scan({
      targets: [target],
      extra_links: 3,
      extra_bytes: GB,
      partial: [pack],
      linked_torrents: [
        linkedView(),
        linkedView({ hash: "gone", present: false, paths: ["/other/a.mkv"] }),
      ],
    });
    expect([...heldLinks(s)]).toEqual(["/downloads/P/e01.mkv"]);
    expect(scanNotes(s).found).toBe(
      "找到其他位置的 3 个硬链接（1 GB），删其中 2 个，1 个还有种子在用、不删",
    );
    const req = deleteRequest(
      sel,
      preview({ torrents: [ok] }),
      modeChoice(preview({ torrents: [ok] }), "purge", "tv"),
      {
        scanID: "s1",
        linked: [],
      },
    );
    const stays = heldLinks(s, req);
    expect([...stays].sort(), "没勾的辅种用着的也不删；不在下载器里的不占着").toEqual([
      "/downloads/P/e01.mkv",
      "/downloads/copies/e01.mkv",
    ]);
    expect(purgeableLinks(s, stays)).toBe(1);
    expect(scanNotes(s, new Map(), stays).found).toBe(
      "找到其他位置的 3 个硬链接（1 GB），删其中 1 个，2 个还有种子在用、不删",
    );
    expect(deleteSummary(req, preview({ torrents: [ok] }), purgeableLinks(s, stays))).toBe(
      "将删除 6 个库文件、1 个种子（连数据）、其他位置的 1 个硬链接，暂停追剧",
    );
    const withX9 = {
      ...req,
      torrents: [...req.torrents, { downloader_id: 1, hash: "x9", delete_data: true }],
    };
    expect(purgeableLinks(s, heldLinks(s, withX9)), "勾了的辅种用着的照删").toBe(2);
    expect(scanNotes(s, new Map(), new Set(target.extra.map((e) => e.path))).found).toBe(
      "找到其他位置的 3 个硬链接（1 GB），都还有种子在用，不删",
    );
    expect(heldLinks(null).size).toBe(0);
    expect(purgeableLinks(null, new Set())).toBe(0);
  });

  it("删完以后：有意不删的链接（还有种子在用）不算没做成，另说一句", () => {
    const links = (steps: { path: string; ok: boolean; skipped?: boolean; message: string }[]) => ({
      steps,
      left: [],
      freed_bytes: 0,
      incomplete: false,
      unsupported: false,
    });
    const done = {
      kind: "file" as const,
      target: "S02E01.mkv",
      ok: true,
      message: "删了库里的文件与整理记录",
    };
    const held = {
      path: "/downloads/P/e01.mkv",
      ok: false,
      skipped: true,
      message: "种子「整季包」还在用它，没有删",
    };
    const r = {
      steps: [done],
      failed: 0,
      links: links([{ path: "/a", ok: true, message: "删了" }, held]),
    };
    expect(resultFailed(r)).toBe(0);
    expect(resultText(r)).toBe("删完了，2 步都做成了；另外 1 个链接没删，原因写在下面");
    const bad = {
      ...r,
      links: links([held, { path: "/b", ok: false, message: "换成了别的文件或改过，没有删" }]),
    };
    expect(resultFailed(bad)).toBe(1);
    expect(resultText(bad)).toBe("1 步没做成，原因写在下面；做成了的不受影响");
    expect(resultText({ steps: [], failed: 0, links: links([held]) })).toBe(
      "另外 1 个链接没删，原因写在下面",
    );
    expect(resultText({ steps: [], failed: 0 })).toBe("没有要做的");
  });

  it("查找的进度与结果、删完以后腾出多少", () => {
    expect(scanProgress(null)).toBe("正在排队查找其他位置的硬链接…");
    expect(scanProgress(scan({ status: "running", scanned: 0 }))).toBe("正在查找其他位置的硬链接…");
    expect(scanProgress(scan({ status: "running", scanned: 42 }))).toBe(
      "正在查找其他位置的硬链接：已看 42 个文件…",
    );
    expect(scanNotes(scan())).toEqual({ found: "没有找到其他位置的硬链接", warn: [] });
    // 每个文件的链接都对得上（种子的数据与库里的文件）：写明只在这几处
    const whole = {
      key: "k",
      file_id: "k:1:2",
      size: GB,
      nlink: 2,
      nlink_known: true,
      sources: [
        { kind: "record" as const, record_id: 1, path: "/media/tv/S02E01.mkv" },
        { kind: "torrent" as const, downloader_id: 1, hash: "aaa", path: "/downloads/a.mkv" },
      ],
      known: ["/downloads/a.mkv", "/media/tv/S02E01.mkv"],
      extra: [],
      missing: 0,
    };
    expect(scanNotes(scan({ targets: [whole] })).found).toBe(
      "没有其他位置的硬链接：这些文件只在种子的数据和库里（见下面「会删掉这些位置的内容」）",
    );
    expect(
      scanNotes(scan({ targets: [{ ...whole, sources: [whole.sources[0]!] }] })).found,
      "只有库里的文件",
    ).toBe("没有其他位置的硬链接：这些文件只在库里（见下面「会删掉这些位置的内容」）");
    expect(
      scanNotes(scan({ targets: [{ ...whole, missing: null }] })).found,
      "链接数不知道时不这么写",
    ).toBe("没有找到其他位置的硬链接");
    const target = {
      key: "k",
      file_id: "k:1:2",
      size: GB,
      nlink_known: true,
      sources: [{ kind: "record" as const, record_id: 1, path: "/media/tv/S02E01.mkv" }],
      known: ["/downloads/a.mkv", "/media/tv/S02E01.mkv"],
      extra: [{ path: "/other/a.mkv", root: "/other" }],
      missing: 2,
    };
    expect(scanNotes(scan({ targets: [target], extra_links: 1, extra_bytes: GB }))).toEqual({
      found: "找到其他位置的 1 个硬链接（1 GB），一起删",
      warn: ["1 个文件还有 2 个链接在 pt-tools 看不到的地方，删完也腾不出这些文件的空间"],
    });
    const kept = (path: string, label: string) => ({
      path,
      root: "/media/tv",
      record_id: 9,
      label,
    });
    expect(
      scanNotes(
        scan({
          kept: [
            kept("/media/tv/Show/S01E01.mkv", "《最后生还者》S01E01"),
            kept("/media/tv/Show/S01E01.chs.ass", "《最后生还者》S01E01"),
          ],
        }),
      ),
    ).toEqual({
      found: "没有找到其他位置的硬链接",
      warn: [
        "2 个文件是别的整理记录在用的（《最后生还者》S01E01），不删、空间也腾不出来：要删到它的条目详情里删",
      ],
    });
    const blocked = scan({
      unreachable: ["读不到下载器「tr」的种子"],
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
      notes: [
        "下载器「tr」有 2 个种子的路径换不成本地路径（没有对应的路径映射）：只按文件名与大小判断它们在不在用这些文件",
      ],
    });
    expect(scanNotes(blocked).warn).toEqual([
      "这次彻底删除做不了：读不到下载器「tr」的种子。恢复以后重新查找",
      "种子「整季包」还用着这些文件，另外还有 9 个别的文件（9 GB）：不删，它用着的链接也不删",
      "下载器「tr」有 2 个种子的路径换不成本地路径（没有对应的路径映射）：只按文件名与大小判断它们在不在用这些文件",
    ]);
    expect(scanBlocked(blocked)).toBe(true);
    const keep = scan({
      keep_data: [
        { downloader_id: 1, hash: "aaa", reason: "种子里还有这次没选的内容" },
        { downloader_id: 2, hash: "zz", reason: "数据还有种子「辅种」在用" },
      ],
    });
    expect(scanNotes(keep, new Map([["1|aaa", "整季包"]])).warn).toEqual([
      "种子「整季包」只删种子、数据留着：种子里还有这次没选的内容",
      "种子「zz」只删种子、数据留着：数据还有种子「辅种」在用",
    ]);
    expect(scanBlocked(scan())).toBe(false);
    expect(scanBlocked(null)).toBe(false);
    const freed = purgeResult(
      {
        steps: [],
        left: [{ key: "k", size: GB, remaining: [], missing: 0 }],
        freed_bytes: GB,
        incomplete: false,
        unsupported: false,
      },
      scan({ targets: [target] }),
    );
    expect(freed).toEqual({ freed: "腾出了 1 GB", left: [] });
    const left = purgeResult(
      {
        steps: [],
        left: [{ key: "k", size: GB, remaining: [], missing: 2 }],
        freed_bytes: 0,
        incomplete: true,
        unsupported: true,
      },
      scan({ targets: [target] }),
    );
    expect(left).toEqual({
      freed: "没有腾出空间",
      left: [
        "S02E01.mkv：还有 2 个链接在看不到的地方，空间没腾出来",
        "这个系统上找不了其他位置的硬链接，空间腾没腾出来不知道",
        "查找没做完，没找到的链接还在",
      ],
    });
    expect(stepKindLabel("links")).toBe("硬链接");
    expect(
      resultText({
        steps: [],
        failed: 0,
        links: {
          steps: [{ path: "/x", ok: false, message: "没有删" }],
          left: [],
          freed_bytes: 0,
          incomplete: false,
          unsupported: false,
        },
      }),
    ).toBe("1 步没做成，原因写在下面；做成了的不受影响");
  });

  it("整部剧：删除订阅写「以后不再找这部剧」", () => {
    expect(subscriptionOptions(preview(), "tv", true)[1]!.desc).toBe("以后不再找这部剧");
    expect(subscriptionOptions(preview(), "tv")[1]!.desc).toBe("以后不再找这一季");
  });
});
