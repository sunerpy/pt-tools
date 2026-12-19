// @vitest-environment happy-dom
/*
 * 钉子：站点详情的「首选地址」（#1001）。只有站点定义里有多个地址的站点显示选择框，选项只是这几个内置地址，
 * 第一个标「默认」；选了以后随站点配置一起保存，选回第一个时存空（用默认）。只有一个地址的站点、接口地址与网页地址分开的站点
 * （M-Team、猪猪：定义里有网页地址 web_url）不显示。
 */
import { afterEach, describe, expect, it, vi } from "vitest";
import { createMemoryHistory, createRouter, RouterView } from "vue-router";
import { defineComponent, h, nextTick } from "vue";

import { buttonByText, type MountedView, mountView } from "@/test-mount";

const api = vi.hoisted(() => ({ getSite: vi.fn(), saveSite: vi.fn() }));

vi.mock("@/api", async (orig) => {
  const real = await orig<typeof import("@/api")>();
  return {
    ...real,
    sitesApi: {
      get: api.getSite,
      save: api.saveSite,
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

const GTKPW_URLS = [
  "https://pt.gtkpw.xyz/",
  "https://pt.gtk.pw/",
  "https://pt.gtk.xyz/",
  "https://t.myaltbox.com/",
];

let view: MountedView | null = null;

async function mountDetail(urls: string[], preferred: string, extra: object = {}) {
  api.getSite.mockResolvedValue({
    enabled: true,
    auth_method: "cookie",
    cookie: "",
    has_cookie: true,
    api_key: "",
    api_url: "",
    passkey: "",
    upload_limit_kbs: 0,
    download_limit_kbs: 0,
    seeding_capacity_gb: 0,
    hr_seed_time_h: 0,
    hr_upload_ratio: 0,
    preferred_url: preferred,
    urls,
    is_builtin: true,
    rss: [],
    ...extra,
  });
  api.saveSite.mockResolvedValue(undefined);
  const SiteDetail = (await import("./SiteDetail.vue")).default;
  const router = createRouter({
    history: createMemoryHistory(),
    routes: [
      { path: "/sites/:name", name: "site-detail", component: SiteDetail },
      { path: "/sites", component: { render: () => null } },
    ],
  });
  await router.push("/sites/gtkpw");
  await router.isReady();
  view = mountView(defineComponent({ render: () => h(RouterView) }), { router });
  await vi.waitFor(() => expect(buttonByText("保存配置").disabled).toBe(false));
}

const field = () => document.querySelector<HTMLElement>("[data-testid=site-preferred-url]");

async function openOptions(): Promise<HTMLElement[]> {
  const f = field()!;
  (f.querySelector<HTMLElement>(".el-select__wrapper") ?? f).click();
  let options: HTMLElement[] = [];
  await vi.waitFor(() => {
    options = [...document.querySelectorAll<HTMLElement>(".el-select-dropdown__item")];
    expect(options.length).toBeGreaterThan(0);
  });
  return options;
}

async function pick(label: string) {
  const options = await openOptions();
  const opt = options.find((o) => (o.textContent ?? "").includes(label));
  expect(opt, label).toBeTruthy();
  opt!.click();
  await nextTick();
}

async function savedBody(): Promise<{ preferred_url?: string }> {
  buttonByText("保存配置").click();
  await vi.waitFor(() => expect(api.saveSite).toHaveBeenCalled());
  return api.saveSite.mock.calls.at(-1)!.at(-1) as { preferred_url?: string };
}

afterEach(() => {
  view?.unmount();
  view = null;
  document.body.innerHTML = "";
  vi.clearAllMocks();
});

describe("站点详情：首选地址", () => {
  it("多个内置地址时显示选择框，选项只有内置地址，第一个是默认", async () => {
    await mountDetail(GTKPW_URLS, "https://t.myaltbox.com/");
    await vi.waitFor(() => expect(field()).toBeTruthy());
    const item = field()!.closest(".el-form-item") as HTMLElement;
    expect(item.querySelector(".el-form-item__label")?.textContent).toContain("首选地址");
    expect(item.textContent).toContain("不会自动换用别的地址");
    expect(field()!.textContent).toContain("t.myaltbox.com");

    const labels = (await openOptions()).map((o) => (o.textContent ?? "").trim());
    expect(labels).toHaveLength(4);
    expect(labels[0]).toContain("https://pt.gtkpw.xyz/");
    expect(labels[0]).toContain("默认");
    expect(labels.slice(1)).toEqual([
      "https://pt.gtk.pw/",
      "https://pt.gtk.xyz/",
      "https://t.myaltbox.com/",
    ]);
  });

  it("选了别的地址随站点配置一起保存", async () => {
    await mountDetail(GTKPW_URLS, "");
    await vi.waitFor(() => expect(field()!.textContent).toContain("pt.gtkpw.xyz"));
    await pick("https://pt.gtk.pw/");
    expect((await savedBody()).preferred_url).toBe("https://pt.gtk.pw/");
  });

  it("选回第一个地址时存空，用默认", async () => {
    await mountDetail(GTKPW_URLS, "https://t.myaltbox.com/");
    await vi.waitFor(() => expect(field()).toBeTruthy());
    await pick("https://pt.gtkpw.xyz/");
    expect((await savedBody()).preferred_url).toBe("");
  });

  it("接口地址与网页地址分开的站点（M-Team）不显示：请求发到接口地址，不能选网页前端", async () => {
    await mountDetail(
      [
        "https://api.m-team.cc",
        "https://kp.m-team.cc",
        "https://zp.m-team.io",
        "https://xp.m-team.cc",
      ],
      "",
      { api_url: "https://api.m-team.cc", web_url: "https://kp.m-team.cc", auth_method: "api_key" },
    );
    await vi.waitFor(() => expect(document.body.textContent).toContain("api.m-team.cc"));
    expect(field()).toBeNull();
    expect(document.body.textContent).not.toContain("首选地址");
  });

  it("只有一个内置地址的站点不显示", async () => {
    await mountDetail(["https://hdsky.me/"], "");
    await vi.waitFor(() => expect(document.body.textContent).toContain("hdsky.me"));
    expect(field()).toBeNull();
  });
});
