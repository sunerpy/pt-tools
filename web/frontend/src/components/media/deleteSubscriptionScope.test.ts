// @vitest-environment happy-dom
import { afterEach, describe, expect, it, vi } from "vitest";
import { h, ref } from "vue";
import { createMemoryHistory, createRouter, RouterView } from "vue-router";

import { ApiError, type DeletePreview } from "@/api";
import { type MountedView, mountView } from "@/test-mount";
import type { DeleteTarget } from "@/utils/mediaDelete";
import MediaDeleteDialog from "./MediaDeleteDialog.vue";

const api = vi.hoisted(() => ({
  deletePreview: vi.fn(),
  deleteItem: vi.fn(),
  remove: vi.fn(),
  item: vi.fn(),
  itemSeason: vi.fn(async () => ({ episodes: [] })),
  get: vi.fn(),
  runs: vi.fn(async () => ({ items: [], total: 0 })),
  episodeRules: vi.fn(async () => []),
}));

vi.mock("@/api", async (orig) => ({
  ...(await orig<typeof import("@/api")>()),
  subscribeApi: api,
  mediaApi: { settings: vi.fn(async () => ({ image_base_url: "" })) },
  downloadersApi: { list: vi.fn(async () => []) },
  sitesApi: { list: vi.fn(async () => ({})) },
  downloaderDirectoriesApi: { listAll: vi.fn(async () => ({})) },
}));
vi.mock("element-plus", async (orig) => ({
  ...(await orig<typeof import("element-plus")>()),
  ElMessage: Object.assign(vi.fn(), { error: vi.fn() }),
}));

let view: MountedView | null = null;
afterEach(() => {
  view?.unmount();
  view = null;
  vi.clearAllMocks();
});

const q = (id: string) => document.querySelector<HTMLElement>(`[data-testid="${id}"]`);
const flush = () => new Promise((resolve) => setTimeout(resolve, 0));
function deferred<T>() {
  let resolve!: (value: T) => void;
  const promise = new Promise<T>((r) => {
    resolve = r;
  });
  return { promise, resolve };
}
const target: DeleteTarget = {
  title: "原剧",
  selector: { media_type: "tv", tmdb_id: 101, season: 2 },
  preset: { kind: "item", subscription: 5 },
};
const preview: DeletePreview = {
  subscriptions: [{ id: 5, season: 2, status: "active", follow: true }],
  files: [
    {
      id: 42,
      path: "/tv/S02E01.mkv",
      mode: "hardlink",
      existing: false,
      size: 42,
      season: 2,
      episode: 1,
      episode_end: 0,
      state: "ours",
      deletable: true,
    },
  ],
  torrents: [
    {
      hash: "abc",
      site: "test",
      title: "Show.S02E01",
      season: 2,
      episodes: "E01",
      size: 42,
      downloader_id: 1,
      downloader: "qb",
      state: "seeding",
      percent: 100,
      ratio: 1,
      seeding_seconds: 100,
      hr: false,
      deletable: true,
      reason: "可以删",
      covers_more: false,
      shares: [],
    },
  ],
  issues: [],
  errors: [],
};

function openDialog() {
  const open = ref(true);
  const done = vi.fn();
  view = mountView({
    render: () => h(MediaDeleteDialog, { modelValue: open.value, target, onDone: done }),
  });
  return { open, done };
}

describe("订阅删除的确认范围", () => {
  it.each([1, 2])("预览连续失败 %i 次，重试后仍然只删原订阅", async (failures) => {
    for (let i = 1; i <= failures; i++) {
      api.deletePreview.mockRejectedValueOnce(new Error(`读取失败 ${i}`));
    }
    api.deletePreview.mockResolvedValue(preview);
    api.deleteItem.mockResolvedValue({ steps: [], failed: 0 });
    openDialog();
    for (let i = 1; i <= failures; i++) {
      await vi.waitFor(() => expect(q("delete-error")?.textContent).toContain(`读取失败 ${i}`));
      q("delete-error")!.querySelector("button")!.click();
    }
    await vi.waitFor(() => expect(q("delete-mode")).not.toBeNull());
    expect(q("delete-summary")?.textContent).toBe("只删除订阅");
    for (const id of ["delete-files-check", "delete-torrent-check"]) {
      const checkbox = q(id)!.querySelector("input")!;
      expect(checkbox.checked).toBe(false);
      expect(checkbox.disabled).toBe(true);
    }
    q("delete-run")!.click();
    await vi.waitFor(() => expect(api.deleteItem).toHaveBeenCalledTimes(1));
    expect(api.deleteItem.mock.calls[0]![0]).toMatchObject({
      expected_subscription_ids: [5],
      history_ids: [],
      torrents: [],
      subscription: "delete",
    });
  });

  it("初次预览已换成同一季的另一条订阅时不允许确认", async () => {
    api.deletePreview.mockResolvedValue({
      ...preview,
      subscriptions: [{ ...preview.subscriptions[0], id: 6 }],
    });
    openDialog();
    await vi.waitFor(() => expect(q("delete-error") ?? q("delete-mode")).not.toBeNull());
    expect(q("delete-error")?.textContent).toContain("订阅已变化");
    expect(q("delete-sub-only")).toBeNull();
    q("delete-run")?.click();
    expect(api.deleteItem).not.toHaveBeenCalled();
    expect(api.remove).not.toHaveBeenCalled();
  });

  it("关闭后旧请求不能覆盖重新打开的确认框", async () => {
    const old = deferred<{ steps: never[]; failed: number }>();
    api.deletePreview.mockResolvedValue(preview);
    api.deleteItem.mockReturnValueOnce(old.promise);
    const { open, done } = openDialog();
    await vi.waitFor(() => expect(q("delete-summary")?.textContent).toBe("只删除订阅"));
    q("delete-run")!.click();
    await vi.waitFor(() => expect(api.deleteItem).toHaveBeenCalledTimes(1));
    open.value = false;
    await flush();
    open.value = true;
    await vi.waitFor(() => expect(api.deletePreview).toHaveBeenCalledTimes(2));
    old.resolve({ steps: [], failed: 0 });
    await flush();
    expect(done).not.toHaveBeenCalled();
    expect(q("delete-result")).toBeNull();
    expect(q("delete-summary")?.textContent).toBe("只删除订阅");
  });

  it("确认时服务端发现订阅已变化，停止提交旧预览并要求重新预览", async () => {
    api.deletePreview.mockResolvedValue(preview);
    api.deleteItem.mockRejectedValueOnce(new ApiError(409, "订阅已变化，请重新预览"));
    openDialog();
    await vi.waitFor(() => expect(q("delete-summary")?.textContent).toBe("只删除订阅"));
    q("delete-run")!.click();
    await flush();
    expect(q("delete-error")?.textContent).toContain("重新预览");
    expect(q("delete-sub-only")).toBeNull();
    q("delete-run")?.click();
    expect(api.deleteItem).toHaveBeenCalledTimes(1);
    expect(api.remove).not.toHaveBeenCalled();
  });
});

async function mountItem() {
  const page = (await import("@/views/MediaItem.vue")).default;
  const router = createRouter({
    history: createMemoryHistory(),
    routes: [{ path: "/media/item/:type/:id", name: "media-item", component: page }],
  });
  api.item.mockImplementation(async (_kind: string, id: number) => ({
    item: { media_type: "tv", tmdb_id: id, title: `条目${id}`, directors: [], cast: [] },
    seasons: [{ n: 2, name: "第 2 季", episode_count: 1, have: 0 }],
    nas: { library: { seasons: [], files: 0, missing: [] }, seeding: { count: 0 } },
    subscriptions: [{ id: id === 101 ? 5 : 6, season: 2, status: "active", follow: true }],
    torrents: [],
    errors: [],
    recommendations: [],
  }));
  api.get.mockResolvedValue({
    id: 5,
    media_type: "tv",
    tmdb_id: 101,
    season: 2,
    title: "订阅原名",
    status: "active",
    source: "manual",
    progress: { total: 0, aired: 0, in_library: 0, downloading: 0, missing: [] },
    torrent_list: [],
  });
  await router.push("/media/item/tv/202?season=2");
  view = mountView({ render: () => h(RouterView) }, { router });
  await vi.waitFor(() => expect(q("mi-title")?.textContent).toBe("条目202"));
  await router.push("/media/item/tv/101?season=2");
  await vi.waitFor(() => expect(q("mi-title")?.textContent).toBe("条目101"));
  q("mi-sub")!.click();
  await vi.waitFor(() => expect(q("mi-sub-open")).not.toBeNull());
  q("mi-sub-open")!.click();
  await vi.waitFor(() => expect(q("sub-detail-delete")).not.toBeNull());
  return router;
}

describe("条目路由变化", () => {
  it("返回上一部时关闭旧订阅详情", async () => {
    const router = await mountItem();
    router.back();
    await vi.waitFor(() => expect(q("mi-title")?.textContent).toBe("条目202"));
    expect(q("sub-detail-delete")).toBeNull();
    expect(api.deletePreview).not.toHaveBeenCalled();
  });

  it("确认对象和标题取同一条订阅，后退时关闭正在加载的确认框", async () => {
    const pending = deferred<DeletePreview>();
    api.deletePreview.mockReturnValueOnce(pending.promise);
    const router = await mountItem();
    q("sub-detail-delete")!.click();
    await vi.waitFor(() => expect(q("delete-loading")).not.toBeNull());
    expect(api.deletePreview).toHaveBeenCalledWith(target.selector);
    expect(document.querySelector(".md-dialog .el-dialog__title")?.textContent).toBe(
      "删除《订阅原名》第 2 季",
    );
    router.back();
    await vi.waitFor(() => expect(q("mi-title")?.textContent).toBe("条目202"));
    pending.resolve(preview);
    await flush();
    expect(q("delete-dialog")).toBeNull();
    expect(api.deleteItem).not.toHaveBeenCalled();
  });
});
