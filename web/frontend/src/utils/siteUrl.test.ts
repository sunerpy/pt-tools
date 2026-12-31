import { describe, expect, it } from "vitest";
import { siteHomeUrl } from "./siteUrl";

describe("siteHomeUrl", () => {
  const urls = ["https://pt.gtkpw.xyz/", "https://t.myaltbox.com/"];

  it("选了首选地址时打开首选地址，没选时打开第一个地址", () => {
    expect(siteHomeUrl({ urls, preferred_url: "https://t.myaltbox.com/" })).toBe(
      "https://t.myaltbox.com/",
    );
    expect(siteHomeUrl({ urls, preferred_url: "" })).toBe("https://pt.gtkpw.xyz/");
    expect(siteHomeUrl({ urls })).toBe("https://pt.gtkpw.xyz/");
  });

  it("有网页地址时用网页地址（M-Team 的站点地址是接口地址）", () => {
    expect(
      siteHomeUrl({
        urls: ["https://api.m-team.cc"],
        preferred_url: "https://api.m-team.cc",
        web_url: "https://kp.m-team.cc",
      }),
    ).toBe("https://kp.m-team.cc");
  });

  it("什么都没有时为 undefined", () => {
    expect(siteHomeUrl(undefined)).toBeUndefined();
    expect(siteHomeUrl({ urls: [] })).toBeUndefined();
  });
});
