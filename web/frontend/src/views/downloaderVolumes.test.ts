// @vitest-environment happy-dom
import { afterEach, describe, expect, it, vi } from "vitest";
import { type MountedView, buttonByText, mountView } from "@/test-mount";

const dirs = vi.hoisted(() => ({ list: vi.fn(), update: vi.fn(), create: vi.fn() }));
vi.mock("@/api", async (orig) => {
  const real = await orig<typeof import("@/api")>();
  return {
    ...real,
    downloadersApi: {
      list: vi.fn(async () => [
        { id: 1, name: "qb", type: "qbittorrent", is_default: true, enabled: true },
        { id: 2, name: "tr", type: "transmission", enabled: true },
      ]),
    },
    downloaderDirectoriesApi: { ...dirs, listAll: vi.fn(async () => ({})) },
    dynamicSitesApi: { getDownloaderSummary: vi.fn(async () => ({ sites: [] })) },
    globalApi: { get: vi.fn(async () => null) },
  };
});
const mock = vi.fn();
let view: MountedView | null = null;
afterEach(() => {
  view?.unmount();
  view = null;
  vi.unstubAllGlobals();
  vi.clearAllMocks();
  vi.restoreAllMocks();
});
async function open(dl = "qb", mobile = false) {
  if (mobile)
    vi.spyOn(window, "matchMedia").mockImplementation(
      (query) =>
        ({
          matches: query.includes("max-width: 768px"),
          media: query,
          onchange: null,
          addEventListener: () => {},
          removeEventListener: () => {},
          addListener: () => {},
          removeListener: () => {},
          dispatchEvent: () => false,
        }) as MediaQueryList,
    );
  const qb = dl === "qb";
  dirs.list.mockResolvedValue([
    {
      id: 12,
      downloader_id: qb ? 1 : 2,
      path: "/download/animation",
      alias: "预设一",
      is_default: true,
      volume_group: qb ? "my-pool" : "",
    },
  ]);
  vi.stubGlobal(
    "fetch",
    mock.mockImplementation(async () => Response.json({ is_healthy: true })),
  );
  view = mountView((await import("./DownloaderSettings.vue")).default);
  await vi.waitFor(() => expect(document.body.textContent).toContain("还没配预设目录"));
  const action = () =>
    mobile
      ? buttonByText("目录")
      : document.querySelector<HTMLButtonElement>(`[aria-label="${dl} 的下载目录"]`);
  await vi.waitFor(() => expect(action()).toBeTruthy());
  action()!.click();
  await vi.waitFor(() => expect(document.body.textContent).toContain("预设一"));
}
function fill(el: HTMLInputElement, text: string) {
  el.value = text;
  el.dispatchEvent(new Event("input"));
}
describe("下载器预设目录与卷组", () => {
  it.each([false, true])("显示卷组，按该行目录检测空间。手机 %s", async (mobile) => {
    await open("qb", mobile);
    expect(document.body.textContent).toContain("my-pool");
    mock.mockResolvedValueOnce(
      Response.json({
        free_bytes: 2 ** 30,
        pending_bytes: 0,
        reserved_bytes: 0,
        floor_bytes: 0,
        available_bytes: 2 ** 30,
        volume_group: "my-pool",
      }),
    );
    buttonByText("检测空间").click();
    await vi.waitFor(() => expect(document.body.textContent).toContain("1 GB"));
    const [url, init] = mock.mock.calls.at(-1)!;
    expect(url).toBe("/api/brush/path-space");
    expect(init.method).toBe("POST");
    expect(JSON.parse(init.body)).toEqual({ downloader_id: 1, save_path: "/download/animation" });
    mock.mockResolvedValueOnce(new Response("目录不可读", { status: 400 }));
    document.querySelector<HTMLButtonElement>("[data-testid=path-space-check]")!.click();
    await vi.waitFor(() => expect(document.body.textContent).toContain("目录不可读"));
    expect(document.querySelector("[data-testid=path-space-info]")).toBeNull();
    mock.mockResolvedValueOnce(Response.json({ available_bytes: 12 }));
    document.querySelector<HTMLButtonElement>("[data-testid=path-space-check]")!.click();
    await vi.waitFor(() =>
      expect(document.querySelector("[data-testid=path-space-error]")?.textContent).toContain(
        "不完整",
      ),
    );
    expect(document.body.textContent).not.toContain("NaN");
  });
  it("新增与编辑可设置、清空卷组，路径和名称去掉两端空格", async () => {
    await open();
    const group = () =>
      document.querySelector<HTMLInputElement>("input[data-testid=dir-volume-group]")!;
    buttonByText("添加目录").click();
    await vi.waitFor(() => expect(group()).toBeTruthy());
    fill(
      document.querySelector<HTMLInputElement>("[placeholder='/downloads/movies']")!,
      " /share/tv ",
    );
    fill(group(), " Disk B ");
    buttonByText("添加").click();
    await vi.waitFor(() =>
      expect(dirs.create).toHaveBeenCalledWith(
        1,
        expect.objectContaining({ path: "/share/tv", volume_group: "Disk B" }),
      ),
    );
    document.querySelector<HTMLButtonElement>("[aria-label='编辑目录 预设一']")!.click();
    await vi.waitFor(() => expect(group()?.value).toBe("my-pool"));
    fill(group(), "");
    buttonByText("保存").click();
    await vi.waitFor(() =>
      expect(dirs.update).toHaveBeenCalledWith(
        1,
        12,
        expect.objectContaining({ volume_group: "" }),
      ),
    );
  });
  it("修改已有目录的路径后需要重新指定卷组，避免误用原来的磁盘", async () => {
    await open();
    document.querySelector<HTMLButtonElement>("[aria-label='编辑目录 预设一']")!.click();
    const group = () =>
      document.querySelector<HTMLInputElement>("input[data-testid=dir-volume-group]")!;
    await vi.waitFor(() => expect(group()?.value).toBe("my-pool"));
    fill(document.querySelector<HTMLInputElement>("[placeholder='/downloads/movies']")!, "/other");
    await vi.waitFor(() => expect(group().value).toBe(""));
    fill(group(), "other-pool");
    buttonByText("保存").click();
    await vi.waitFor(() =>
      expect(dirs.update).toHaveBeenCalledWith(
        1,
        12,
        expect.objectContaining({ path: "/other", volume_group: "other-pool" }),
      ),
    );
  });
  it("Transmission 不显示卷组与检测入口", async () => {
    await open("tr");
    buttonByText("添加目录").click();
    await vi.waitFor(() =>
      expect(document.querySelector("[placeholder='/downloads/movies']")).toBeTruthy(),
    );
    expect(document.querySelector("[data-testid=path-space-check]")).toBeNull();
    expect(document.querySelector("[data-testid=dir-volume-group]")).toBeNull();
  });
});
