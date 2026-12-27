// @vitest-environment happy-dom
/*
 * 钉子：猪猪（PigGo）2026-11 换了站点自己写的程序，pt-tools 用实验室接口的存取令牌（个人中心 → 安全设定 → 存取令牌），
 * API Key 一栏照这个说法写；API URL 一栏显示站点定义的接口地址（数据库里不存）。别的 API Key 站点（M-Team）不变。
 */
import { afterEach, describe, expect, it, vi } from "vitest";
import { createMemoryHistory, createRouter, RouterView } from "vue-router";
import { defineComponent, h } from "vue";

import { sitesApi } from "@/api";
import { buttonByText, type MountedView, mountView } from "@/test-mount";

const confirm = vi.hoisted(() => vi.fn());
vi.mock("element-plus", async (orig) => {
  const real = await orig<typeof import("element-plus")>();
  return { ...real, ElMessageBox: { ...real.ElMessageBox, confirm } };
});

vi.mock("@/api", async (orig) => {
  const real = await orig<typeof import("@/api")>();
  return {
    ...real,
    sitesApi: {
      // 和后端一样：M-Team 的 api_url 是启动时按站点定义写进数据库的，猪猪的是空串；urls 是站点定义的地址
      get: vi.fn((name: string) =>
        Promise.resolve({
          enabled: true,
          auth_method: name === "colapt" ? "cookie_and_api_key" : "api_key",
          cookie: "",
          has_cookie: name === "colapt",
          api_key: "",
          api_url: name === "mteam" ? "https://api.m-team.cc/" : "",
          passkey: "",
          upload_limit_kbs: 0,
          download_limit_kbs: 0,
          seeding_capacity_gb: 0,
          rss: [],
          urls: name === "piggo" ? ["https://api.piggo.me/"] : ["https://api.m-team.cc/"],
        }),
      ),
      save: vi.fn(),
      clearCookie: vi.fn().mockResolvedValue({}),
      listLoginStates: vi.fn(() => Promise.resolve([])),
      deleteRss: vi.fn(),
      delete: vi.fn(),
    },
    attendanceApi: { list: vi.fn(() => Promise.resolve([])), signNow: vi.fn() },
    downloadersApi: { list: vi.fn(() => Promise.resolve([])) },
    filterRulesApi: { list: vi.fn(() => Promise.resolve([])) },
    downloaderDirectoriesApi: { listAll: vi.fn(() => Promise.resolve({})) },
    chatopsApi: { notifications: { list: vi.fn(() => Promise.resolve([])) } },
    userInfoApi: {
      getSite: vi.fn(() => Promise.reject(new Error("no stats"))),
      getHistory: vi.fn(() => Promise.resolve({ points: [] })),
    },
    tasksApi: { list: vi.fn(() => Promise.resolve({ items: [], total: 0 })) },
  };
});

let view: MountedView | null = null;

async function mountDetail(name: string) {
  const SiteDetail = (await import("./SiteDetail.vue")).default;
  const router = createRouter({
    history: createMemoryHistory(),
    routes: [
      { path: "/sites/:name", name: "site-detail", component: SiteDetail },
      { path: "/sites", component: { render: () => null } },
    ],
  });
  await router.push(`/sites/${name}`);
  await router.isReady();
  view = mountView(defineComponent({ render: () => h(RouterView) }), { router });
  await vi.waitFor(() => expect(document.querySelector("[data-testid=sd-api-key]")).not.toBeNull());
}

// el-input 把 data-testid 放在原生 input 上（与 Rousi 那条测试的 sd-passkey 一样）
function apiKeyInput(): HTMLInputElement {
  return document.querySelector("[data-testid=sd-api-key]") as HTMLInputElement;
}

function apiUrlInput(): HTMLInputElement {
  return document.querySelector("[data-testid=sd-api-url]") as HTMLInputElement;
}

afterEach(() => {
  view?.unmount();
  view = null;
  sessionStorage.clear();
  vi.clearAllMocks();
});

describe("站点详情：API Key 一栏", () => {
  it("猪猪写明填存取令牌，并链到个人中心的安全设定", async () => {
    await mountDetail("piggo");
    expect(apiKeyInput().getAttribute("placeholder")).toContain("存取令牌");
    const tip = document.querySelector("[data-testid=sd-api-key-tip]");
    expect(tip?.textContent).toContain("存取令牌");
    expect(tip?.textContent).toContain("原来的 Cookie 用不了");
    expect(tip?.querySelector("a")?.getAttribute("href")).toBe(
      "https://piggo.me/usercp?tab=security",
    );
  });

  it("猪猪的 API URL 显示站点定义的接口地址，不是空白", async () => {
    await mountDetail("piggo");
    await vi.waitFor(() => expect(apiUrlInput().value).toBe("https://api.piggo.me/"));
    expect(document.querySelector("[data-testid=sd-api-url-summary]")?.textContent).toContain(
      "https://api.piggo.me/",
    );
  });

  it("可乐 PT 明确 Cookie 会切换为只读模式，不能混用其他站点的提示", async () => {
    await mountDetail("colapt");
    expect(apiKeyInput().getAttribute("placeholder")).toContain("ColaPT");
    const tip = document.querySelector("[data-testid=sd-colapt-tip]");
    expect(tip?.textContent).toContain("reelcore_session");
    expect(tip?.textContent).toContain("只读");
    expect(tip?.textContent).toContain("下载");
  });

  it("回到兼容模式须确认，只清已保存的 Cookie，不提交表单", async () => {
    await mountDetail("colapt");
    sessionStorage.setItem("pt-tools-search-cache", "previous");
    confirm.mockRejectedValueOnce("cancel").mockResolvedValueOnce("confirm");
    const button = document.querySelector<HTMLButtonElement>("[data-testid=sd-colapt-clear]");
    expect(button).not.toBeNull();
    button!.click();
    await vi.waitFor(() => expect(confirm).toHaveBeenCalledTimes(1));
    expect(sitesApi.clearCookie).not.toHaveBeenCalled();
    expect(sessionStorage.getItem("pt-tools-search-cache")).toBe("previous");
    button!.click();
    await vi.waitFor(() => expect(sitesApi.clearCookie).toHaveBeenCalledWith("colapt"));
    expect(sitesApi.save).not.toHaveBeenCalled();
    expect(sessionStorage.getItem("pt-tools-search-cache")).toBeNull();
    expect(document.querySelector("[data-testid=sd-colapt-clear]")).toBeNull();
  });

  it("保存 ColaPT 会话成功后清掉旧关键词结果，失败不清", async () => {
    await mountDetail("colapt");
    const key = "pt-tools-search-cache";
    sessionStorage.setItem(key, "previous");
    const cookie = document.querySelector<HTMLTextAreaElement>(
      "textarea[placeholder*=reelcore_session]",
    )!;
    cookie.value = "reelcore_session=fake";
    cookie.dispatchEvent(new Event("input", { bubbles: true }));
    vi.mocked(sitesApi.save).mockRejectedValueOnce(new Error("保存失败"));
    buttonByText("保存配置").click();
    await vi.waitFor(() => expect(sitesApi.save).toHaveBeenCalledTimes(1));
    await vi.waitFor(() => expect(buttonByText("保存配置").disabled).toBe(false));
    expect(sessionStorage.getItem(key)).toBe("previous");
    buttonByText("保存配置").click();
    await vi.waitFor(() => expect(sessionStorage.getItem(key)).toBeNull());
  });

  it("M-Team 照旧", async () => {
    await mountDetail("mteam");
    expect(apiKeyInput().getAttribute("placeholder")).toBe("从 M-Team 个人设置中获取");
    expect(document.querySelector("[data-testid=sd-api-key-tip]")).toBeNull();
    await vi.waitFor(() => expect(apiUrlInput().value).toBe("https://api.m-team.cc/"));
  });
});
