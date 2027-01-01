import { expect, it } from "vitest";

import { KNOWN_SITES } from "./constants";
import { isPtSiteDomain, lookupPtDomain } from "./pt-sites";

it("SkyeySnow 使用独立站点定义", () => {
  const site = KNOWN_SITES.find((entry) => entry.id === "skyeysnow");
  expect(site?.domains).toEqual(["www.skyey2.com", "skyeysnow.com"]);
  for (const host of site!.domains) {
    expect(lookupPtDomain(host)).toBe("SkyeySnow");
    expect(isPtSiteDomain(host)).toBe(true);
  }
});
