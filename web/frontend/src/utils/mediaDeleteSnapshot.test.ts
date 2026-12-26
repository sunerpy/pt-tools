import { describe, expect, it } from "vitest";
import type { DeleteFile, DeletePreview } from "@/api";
import { deleteRequest, modeChoice } from "./mediaDelete";

describe("删除前核对库文件", () => {
  const sel = { media_type: "tv" as const, tmdb_id: 1, season: 1 };
  const file = (id: number, keys?: string[], existing = false): DeleteFile => ({
    id,
    path: "/tv/E01.mkv",
    season: 1,
    episode: 1,
    episode_end: 0,
    size: 10,
    state: "missing",
    deletable: true,
    mode: "hardlink",
    existing,
    ...(keys ? { removal_keys: keys } : {}),
  });
  function request(files: DeleteFile[]) {
    const p: DeletePreview = { files, torrents: [], subscriptions: [], issues: [], errors: [] };
    return deleteRequest(sel, p, modeChoice(p, "custom", "tv"));
  }
  it("没有可删文件时也明确传回空数组", () => {
    expect(request([file(1, [])])).toHaveProperty("expected_removal_keys", []);
  });
  it("只回传已勾选记录的文件，旧预览保持兼容", () => {
    expect(request([file(1, ["subtitle"]), file(2, ["other"], true)])).toHaveProperty(
      "expected_removal_keys",
      ["subtitle"],
    );
    expect(request([file(1)])).not.toHaveProperty("expected_removal_keys");
  });
});
