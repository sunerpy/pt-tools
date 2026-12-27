import { describe, expect, it } from "vitest";

import { matchKnownSite } from "../utils/url";
import { KNOWN_SITES } from "./constants";
import { isPtSiteDomain, lookupPtDomain } from "./pt-sites";

const TL = KNOWN_SITES.find((site) => site.id === "torrentleech");
const TL_DOMAINS = TL?.domains ?? [];

describe("TorrentLeech 站点识别", () => {
  it("扩展登记了裸域名、www 与镜像地址", () => {
    expect(TL?.schema).toBe("TorrentLeech");
    expect(TL_DOMAINS).toEqual(
      expect.arrayContaining([
        "torrentleech.me",
        "www.torrentleech.me",
        "torrentleech.org",
        "www.torrentleech.org",
        "torrentleech.cc",
        "www.torrentleech.cc",
        "tleechreload.org",
        "www.tleechreload.org",
        "tlgetin.cc",
        "www.tlgetin.cc",
      ]),
    );
    expect(TL_DOMAINS).toHaveLength(10);
  });

  it.each(TL_DOMAINS)("%s 归类为 TorrentLeech，不是 NexusPHP", (host) => {
    expect(lookupPtDomain(host)).toBe("TorrentLeech");
    expect(lookupPtDomain(host.toUpperCase())).toBe("TorrentLeech");
    expect(isPtSiteDomain(host)).toBe(true);
  });

  it.each(TL_DOMAINS)("%s 匹配到 torrentleech 站点，不再落到别的站点", (host) => {
    expect(matchKnownSite(`https://${host}/`)).toBe(TL);
  });

  it("普通 NexusPHP 站点照旧归类为 NexusPHP", () => {
    expect(lookupPtDomain("hdsky.me")).toBe("NexusPHP");
    expect(isPtSiteDomain("hdsky.me")).toBe(true);
  });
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
