import { describe, expect, it } from "vitest";
import type { DeleteFile, DeletePreview, DeleteTorrent } from "@/api";
import {
  addLinked,
  canDelete,
  defaultChoice,
  deleteRequest,
  deleteLocations,
  deleteSummary,
  filesView,
  sharedBy,
} from "./mediaDelete";

const sel = { media_type: "tv" as const, tmdb_id: 100088, season: 2 };
const file: DeleteFile = {
  id: 1,
  path: "/library/S02E01.mkv",
  mode: "hardlink",
  existing: false,
  size: 2048,
  season: 2,
  episode: 1,
  episode_end: 0,
  state: "missing",
  deletable: true,
};
const make = (files: DeleteFile[], torrents: DeleteTorrent[] = []): DeletePreview => ({
  files,
  torrents,
  subscriptions: [],
  issues: [],
  errors: [],
});
const choice = (p: DeletePreview) => defaultChoice(p, { kind: "item" }, "tv");

describe("删除预览核对实际路径", () => {
  it("主文件缺失时仍说明会删除字幕、NFO，保留换过的图片，目录海报有条件地清理", () => {
    const p = make([
      {
        ...file,
        related_files: [
          { path: "/library/S02E01.zh.ass", kind: "subtitle", state: "ours" },
          { path: "/library/S02E01.nfo", kind: "meta", state: "ours" },
          { path: "/library/S02E01-thumb.jpg", kind: "meta", state: "changed" },
          { path: "/library/poster.jpg", kind: "meta", state: "ours", conditional: true },
        ],
      },
    ]);
    const c = choice(p);
    const r = deleteRequest(sel, p, c);
    const w = deleteLocations(r, p, null, false);
    const del = JSON.stringify(w.del);
    expect(del).toContain("S02E01.zh.ass");
    expect(del).toContain("S02E01.nfo");
    expect(del).toContain("poster.jpg");
    expect(del).toContain("目录");
    expect(del).not.toContain("thumb.jpg");
    expect(JSON.stringify(w.keep)).toContain("thumb.jpg");
    expect(deleteSummary(r, p)).toContain("2 个附属文件");
    expect(deleteSummary(r, p)).not.toContain("1 个库文件");
    expect(filesView(p.files, sel).notes.join("")).not.toContain("删的是记录");
    c.files = false;
    const none = deleteRequest(sel, p, c);
    expect(deleteLocations(none, p, null, false).del).toEqual([]);
  });
  it("被替换的文件保留，只有记录时不再把它计作要删的视频", () => {
    const p = make([{ ...file, state: "changed", related_files: [] }]);
    const req = deleteRequest(sel, p, choice(p));
    const where = deleteLocations(req, p, null, false);
    expect(where.del).toEqual([]);
    expect(JSON.stringify(where.keep)).toContain(file.path);
    expect(deleteSummary(req, p)).toContain("整理记录");
    expect(deleteSummary(req, p)).not.toContain("库文件");
  });
  it("两项都删但仅一项勾选数据时，每个种子都保留共享路径", () => {
    const tor = (hash: string, other: string): DeleteTorrent => ({
      site: "site",
      title: hash,
      season: 2,
      size: 20,
      downloader_id: 1,
      downloader: "qb",
      hash,
      state: "seeding",
      percent: 100,
      ratio: 1,
      seeding_seconds: 120,
      hr: false,
      deletable: true,
      reason: "",
      covers_more: false,
      path: "/downloads/Show",
      shares: [{ hash: other, name: other }],
    });
    const a = tor("a", "b"),
      b = tor("b", "a");
    const p = make([], [a, b]);
    const c = choice(p);
    c.torrents["1|b"]!.data = false;
    expect(sharedBy(a, c)).toEqual(["b"]);
    const req = deleteRequest(sel, p, c);
    expect(req.torrents.map((t) => t.delete_data)).toEqual([false, false]);
    const where = deleteLocations(req, p, null, false);
    expect(where.del).toEqual([]);
    expect(where.keep.map((x) => x.path)).toContain("/downloads/Show");
    expect(deleteSummary(req, p)).toContain("只删种子");
    c.torrents["1|b"]!.data = true;
    expect(deleteRequest(sel, p, c).torrents.map((t) => t.delete_data)).toEqual([true, true]);
  });
});

it("相同位置的库文件和保留的数据有冲突时禁止直接提交", () => {
  const p = make(
    [{ ...file, state: "ours" }],
    [
      {
        site: "site",
        title: "same",
        season: 2,
        size: 20,
        downloader_id: 1,
        downloader: "qb",
        hash: "a",
        state: "seeding",
        percent: 100,
        ratio: 1,
        seeding_seconds: 120,
        hr: false,
        deletable: true,
        reason: "",
        covers_more: false,
        library_file_ids: [1],
        path: "/dl/E01.mkv",
        shares: [],
      },
    ],
  );
  const c = choice(p);
  c.torrents["1|a"]!.data = false;
  const req = deleteRequest(sel, p, c);
  expect(canDelete(req, p)).toBe(false);
  expect(deleteSummary(req, p)).toContain("同一位置");
  const w = deleteLocations(req, p, null, false);
  expect(w.del).toEqual([]);
  c.files = false;
  expect(canDelete(deleteRequest(sel, p, c), p)).toBe(true);
  c.files = true;
  c.torrents["1|a"]!.data = true;
  expect(canDelete(deleteRequest(sel, p, c), p)).toBe(true);
});

it("删除请求分别带回主任务和关联任务的位置编号，保护确认仍只含任务标识", () => {
  const p = make(
    [],
    [
      {
        site: "site",
        title: "E01",
        season: 2,
        size: 20,
        downloader_id: 1,
        downloader: "qb",
        hash: "A",
        state: "seeding",
        percent: 100,
        ratio: 1,
        seeding_seconds: 120,
        hr: false,
        deletable: true,
        reason: "",
        covers_more: false,
        shares: [],
        location_key: "main-v1",
      },
    ],
  );
  const linked = [
    {
      downloader_id: 2,
      downloader: "tr",
      hash: "A",
      name: "其他任务",
      present: true,
      deletable: false,
      paths: [],
      location_key: "other-v1",
    },
  ];
  const c = choice(p);
  addLinked(c, linked);
  c.torrents["2|a"] = { on: true, force: true, data: false };
  const req = deleteRequest(sel, p, c, { scanID: "scan1", linked });
  expect(req.torrents).toStrictEqual([
    { downloader_id: 1, hash: "A", delete_data: true, location_key: "main-v1" },
    { downloader_id: 2, hash: "A", delete_data: false, location_key: "other-v1" },
  ]);
  expect(req.confirm_protected).toStrictEqual([{ downloader_id: 2, hash: "A" }]);
  delete p.torrents[0]!.location_key;
  expect(deleteRequest(sel, p, c).torrents).toStrictEqual([
    { downloader_id: 1, hash: "A", delete_data: true },
  ]);
});
