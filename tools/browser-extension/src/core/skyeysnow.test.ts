import { expect, it } from "vitest";

import { KNOWN_SITES } from "./constants";
import { isPtSiteDomain, lookupPtDomain } from "./pt-sites";

it("SkyeySnow 使用独立站点定义", () => {
  const site = KNOWN_SITES.find((entry) => entry.id === "skyeysnow");
  const alt = KNOWN_SITES.find((entry) => entry.id === "skyeysnowalt");
  expect(site?.domains).toEqual(["www.skyey2.com"]);
  expect(alt?.domains).toEqual(["skyeysnow.com"]);
  for (const host of [...site!.domains, ...alt!.domains]) {
    expect(lookupPtDomain(host)).toBe("SkyeySnow");
    expect(isPtSiteDomain(host)).toBe(true);
  }
});
