import { describe, expect, it } from "vitest";

import type { CollectionSession } from "../../core/types";
import { sanitizeHtml } from "../collector/sanitizer";
import { scanExportForLeaks, scanTextForLeaks } from "./leak-scan";

const KEY = "0123456789abcdef0123456789abcdef";

describe("scanTextForLeaks", () => {
  it("没脱敏的 passkey 格子、/dl/ 路径、passkey= 参数都列出来，只显示前 4 个字符", () => {
    const raw =
      `<tr><td class="heading">Passkey</td><td align="left">${KEY}</td></tr>` +
      `<a href="/dl/1/${KEY.toUpperCase()}">dl</a><a href="rss.php?passkey=abcdefgh1234">rss</a>`;
    const found = scanTextForLeaks("unknown.html", raw);
    expect(found.map((f) => f.kind)).toEqual(["labelled", "dl_path", "param"]);
    expect(found[0]).toEqual({
      file: "unknown.html",
      kind: "labelled",
      masked: "0123…",
      length: 32,
    });
    expect(JSON.stringify(found)).not.toContain(KEY);
  });

  it("HDCiTY 的 cuhash= 参数与 DirectLink 的 dl.php?k= 也列出来（issue #1078）", () => {
    const raw =
      `<a href="download?id=69357&amp;cuhash=cuhash0001abcdef">dl</a>` +
      `<a href="https://hctres.example/dl.php?k=k0001abcdef&amp;d=x&amp;c=12345">DirectLink</a>`;
    const found = scanTextForLeaks("detail.html", raw);
    expect(found.map((f) => f.kind)).toEqual(["param", "param"]);
    expect(found.map((f) => f.masked)).toEqual(["cuha…", "k000…"]);
    expect(scanTextForLeaks("detail.html", sanitizeHtml(raw))).toEqual([]);
  });

  it("相对地址与 JSON 转义的 dl.php?k= 也列出来，脱敏以后没有", () => {
    const raw =
      `<a href='dl.php?k=k0002abcdef&d=x'>DirectLink</a>` +
      `{"u":"https:\\/\\/hctres.example\\/dl.php?d=x\\u0026k=k0003abcdef"}`;
    expect(scanTextForLeaks("detail.html", raw).map((f) => f.masked)).toEqual(["k000…", "k000…"]);
    expect(scanTextForLeaks("detail.html", sanitizeHtml(raw))).toEqual([]);
  });

  it("脱敏以后的页面没有发现", () => {
    const raw = `<tr><td>Passkey</td><td>${KEY}</td></tr><a href="/dl/1/${KEY}">dl</a><a href="rss.php?passkey=${KEY}">rss</a>`;
    expect(scanTextForLeaks("x.html", sanitizeHtml(raw))).toEqual([]);
  });

  it("常见的长串不算：info hash、图片地址里的 md5、种子编号、提示文字", () => {
    const html =
      `<td>Info Hash</td><td>${"b".repeat(40)}</td>` +
      `<img src="https://img.example/${"c".repeat(32)}.jpg">` +
      `<b>此链接包含个人passkey，请勿泄露。</b></span></td></tr><tr><td class="heading">种子信息</td>` +
      `<a href="/dl/12345678901234567/">dl</a>`;
    expect(scanTextForLeaks("detail.html", html)).toEqual([]);
  });

  it("一个文件里同一个值只列一次，最多 5 处", () => {
    const many = Array.from({ length: 10 }, (_, i) => `passkey: ${KEY.slice(0, 30)}${i}0`).join(
      " ",
    );
    const repeated = `Passkey: ${KEY} Passkey: ${KEY}`;
    expect(scanTextForLeaks("a", many)).toHaveLength(5);
    expect(scanTextForLeaks("b", repeated)).toHaveLength(1);
  });
});

describe("scanExportForLeaks", () => {
  function session(html: string): CollectionSession {
    return {
      id: "s1",
      site: {
        name: "tracker.example",
        url: "https://tracker.example",
        schema: "NexusPHP",
        authMethod: "cookie",
      },
      pages: [
        {
          pageType: "userinfo",
          url: "https://tracker.example/usercp.php",
          html,
          capturedAt: "2026-12-18T00:00:00Z",
          detectedSchema: "NexusPHP",
        },
      ],
      createdAt: "2026-12-18T00:00:00Z",
      status: "complete",
    } as CollectionSession;
  }

  it("看的是导出时脱敏以后的内容：规则认得出的不拦", () => {
    expect(scanExportForLeaks(session(`<tr><td>密钥</td><td>${KEY}</td></tr>`))).toEqual([]);
  });

  it("规则认不出的写法拦下来，写明文件名", () => {
    const html = `<div class="row"><div class="label">Passkey</div><div class="value">${KEY}</div></div>`;
    const found = scanExportForLeaks(session(html));
    expect(found).toHaveLength(1);
    expect(found[0].file).toBe("userinfo.html");
  });
});
