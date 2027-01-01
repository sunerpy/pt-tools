import { expect, it } from "vitest";

import { KNOWN_SITES } from "./constants";
import { isPtSiteDomain, lookupPtDomain } from "./pt-sites";

it("GayTorrent.ru 使用独立站点定义", () => {
  const site = KNOWN_SITES.find((entry) => entry.id === "gtru");
  expect(site?.domains).toEqual(["www.gaytor.rent"]);
  for (const host of site!.domains) {
    expect(lookupPtDomain(host)).toBe("GayTorrent");
    expect(isPtSiteDomain(host)).toBe(true);
  }
});

it("ColaPT 识别网页和兼容接口，凭据由用户手动配置，避免自动同步 Cookie 时切换模式", () => {
  const site = KNOWN_SITES.find((entry) => entry.id === "colapt");
  expect(site?.syncField).toBe("api_key");
  expect(site?.authMethod).toBe("cookie_and_api_key");
  expect(site?.cookieNames).toEqual([]);
  for (const domain of ["www.colapt.com", "api.colapt.com"]) {
    expect(site?.domains).toContain(domain);
    expect(lookupPtDomain(domain)).toBe("mTorrent");
    expect(isPtSiteDomain(domain)).toBe(true);
  }
});
