import { describe, expect, it } from "vitest";

import {
  EXAMPLE_USERNAME,
  EXAMPLE_USER_ID,
  MAX_USERNAME_HITS_PER_PAGE,
  countUsername,
  isCommonUsername,
  planIdentity,
  redactIdentity,
  sanitizeContent,
  sanitizeHtml,
  sanitizeJsonText,
  sanitizeParams,
  sanitizeUrl,
} from "./sanitizer";
import { scanTextForLeaks } from "../export/leak-scan";

/**
 * Counts `<tr` start tags that a real HTML tokenizer would see, i.e. tags that are
 * NOT sitting inside an attribute value. Mirrors how a parser handles quoted
 * attributes: once a quote opens inside a tag, everything up to the matching quote
 * belongs to the attribute value, `<tr>` included.
 *
 * Used instead of DOMParser because this package's vitest environment is plain
 * node (no jsdom/happy-dom dependency). Sanitization must never change this count.
 */
function countRowsOutsideAttributes(html: string): number {
  let count = 0;
  let inTag = false;
  let quote: string | null = null;

  for (let i = 0; i < html.length; i++) {
    const ch = html[i];

    if (quote !== null) {
      if (ch === quote) {
        quote = null;
      }
      continue;
    }

    if (inTag) {
      if (ch === '"' || ch === "'") {
        quote = ch;
      } else if (ch === ">") {
        inTag = false;
      }
      continue;
    }

    if (ch === "<") {
      inTag = true;
      if (/^<tr[\s>]/i.test(html.slice(i, i + 4))) {
        count++;
      }
    }
  }

  return count;
}

type SanitizeCase = {
  name: string;
  html: string;
  /** Secret fragments that must not survive sanitization (privacy control). */
  mustNotContain: string[];
  /** Structural fragments that must survive sanitization (document integrity). */
  mustContain: string[];
};

const cases: SanitizeCase[] = [
  {
    name: "single-quoted attribute keeps its closing quote and bracket",
    html: `<a class="index" href='download.php?id=113372&passkey=abcdef0123456789'>torrent</a>`,
    mustNotContain: ["abcdef0123456789"],
    mustContain: ["'>", "torrent</a>"],
  },
  {
    name: "double-quoted attribute keeps its closing quote and bracket",
    html: `<a class="index" href="download.php?id=113372&passkey=abcdef0123456789">torrent</a>`,
    mustNotContain: ["abcdef0123456789"],
    mustContain: ['">', "torrent</a>"],
  },
  {
    name: "unquoted attribute keeps its closing bracket",
    html: `<a href=download.php?id=113372&passkey=abcdef0123456789>torrent</a>`,
    mustNotContain: ["abcdef0123456789"],
    mustContain: [">torrent</a>"],
  },
  {
    name: "json passkey keeps its surrounding quotes",
    html: `{"passkey":"abcdef0123456789","id":113372}`,
    mustNotContain: ["abcdef0123456789"],
    mustContain: [`"passkey":"REMOVED"`, `"id":113372`],
  },
  {
    name: "json passkey value containing an apostrophe is fully redacted",
    html: `{"passkey":"ab'cdef0123456789","id":113372}`,
    mustNotContain: ["ab'cdef0123456789", "cdef0123456789"],
    mustContain: [`"passkey":"REMOVED"`, `"id":113372`],
  },
  {
    name: "bare query string keeps the following parameters",
    html: `<a href='rss.php?passkey=abcdef0123456789&other=1'>rss</a>`,
    mustNotContain: ["abcdef0123456789"],
    mustContain: ["&other=1", "'>", "rss</a>"],
  },
  {
    name: "authkey in a single-quoted attribute keeps its closing quote",
    html: `<a href='download.php?id=1&authkey=deadbeefcafe1234'>dl</a>`,
    mustNotContain: ["deadbeefcafe1234"],
    mustContain: ["'>", "dl</a>"],
  },
  {
    name: "json authkey keeps its surrounding quotes",
    html: `{"authkey":"deadbeefcafe1234"}`,
    mustNotContain: ["deadbeefcafe1234"],
    mustContain: [`"authkey":"REMOVED"`],
  },
  {
    name: "apikey in a single-quoted attribute keeps its closing quote",
    html: `<a href='api.php?apikey=deadbeefcafe1234'>api</a>`,
    mustNotContain: ["deadbeefcafe1234"],
    mustContain: ["'>", "api</a>"],
  },
  {
    name: "json apikey keeps its surrounding quotes",
    html: `{"apikey":"deadbeefcafe1234"}`,
    mustNotContain: ["deadbeefcafe1234"],
    mustContain: [`"apikey":"REMOVED"`],
  },
  {
    name: "json token keeps its surrounding quotes",
    html: `{"token":"deadbeefcafe1234","id":1}`,
    mustNotContain: ["deadbeefcafe1234"],
    mustContain: [`"token":"REMOVED"`, `"id":1`],
  },
];

describe("sanitizeHtml", () => {
  it.each(cases)("$name", ({ html, mustNotContain, mustContain }) => {
    const sanitized = sanitizeHtml(html);

    for (const secret of mustNotContain) {
      expect(sanitized).not.toContain(secret);
    }
    expect(sanitized).toContain("REMOVED");
    for (const fragment of mustContain) {
      expect(sanitized).toContain(fragment);
    }
  });

  // Regression for the pt.eastgame.org capture (issue #502): the passkey regex
  // consumed the closing `'>` of the download link, so the parser absorbed the
  // rows that followed and 副标题 / 基本信息 / 行为 disappeared from the export.
  const detailPage = [
    `<table class="main">`,
    `<tr><td class="rowhead">下载直链</td><td class="rowfollow"><a class="index" href='download.php?id=113372&passkey=abcdef0123456789'>Witch.from.Nepal.1986.mkv.torrent</a></td></tr>`,
    `<tr><td class="rowhead">副标题</td><td class="rowfollow">奇缘</td></tr>`,
    `<tr><td class="rowhead">基本信息</td><td class="rowfollow"><b>大小：</b>1.95 GB</td></tr>`,
    `<tr><td class="rowhead">行为</td><td class="rowfollow"><input name="torrent_name" value="Witch.from.Nepal.1986.mkv" /></td></tr>`,
    `</table>`,
  ].join("\n");

  it("does not swallow the rows following a single-quoted passkey link", () => {
    const sanitized = sanitizeHtml(detailPage);

    expect(countRowsOutsideAttributes(sanitized)).toBe(countRowsOutsideAttributes(detailPage));
    expect(countRowsOutsideAttributes(sanitized)).toBe(4);
    expect(sanitized).toContain("副标题");
    expect(sanitized).toContain("基本信息");
    expect(sanitized).toContain(`<input name="torrent_name"`);
    expect(sanitized).not.toContain("abcdef0123456789");
  });
});

/*
 * 页面地址原样进 site-info.json 和 Issue 正文：详情、下载页的地址常带 passkey 等凭证。
 * HTML 原来只按固定的几种写法脱敏，密码框、CSRF 隐藏字段与 meta 里的值照样留着。
 */
describe("sanitizeUrl", () => {
  it("把查询参数里的凭证换成 REMOVED，其余参数保留", () => {
    const out = sanitizeUrl(
      "https://tracker.example/download.php?id=42&passkey=0123456789abcdef0123&token=t0k&downhash=dh",
    );
    expect(out).toContain("id=42");
    expect(out).not.toContain("0123456789abcdef0123");
    expect(out).not.toContain("t0k");
    expect(out).not.toContain("=dh");
    expect(out).toContain("passkey=REMOVED");
  });

  it("去掉地址里的用户名与密码", () => {
    expect(sanitizeUrl("https://alice:hunter2@tracker.example/index.php")).not.toContain("hunter2");
  });

  it("参数里套着的地址、IP 也脱敏，站点本身的主机与路径不动", () => {
    const out = sanitizeUrl(
      "http://198.51.100.7:8080/go.php?to=https%3A%2F%2Ft.example%2Fdl.php%3Fid%3D1%26torrent_pass%3DTP0021&from=203.0.113.9",
    );
    expect(out.startsWith("http://198.51.100.7:8080/go.php?")).toBe(true);
    expect(out).not.toContain("TP0021");
    expect(out).not.toContain("203.0.113.9");
  });

  it("解析不了的地址也做字符串脱敏", () => {
    expect(sanitizeUrl("not a url passkey=0123456789abcdef0123")).not.toContain(
      "0123456789abcdef0123",
    );
  });

  // 清空凭证参数时整串查询参数会重新编码，IPv6 的冒号、邮箱的 @ 变成 %3A、%40：要在编码前脱敏
  it("同一地址里有凭证参数时，别的参数里的 IPv6 与邮箱也脱敏", () => {
    const out = sanitizeUrl(
      "https://t.example/ajax.php?csrf=CSRF0201&ip=2001:db8:85a3::8a2e:370:7334&mail=qa@tester.example&ids[]=1&ids[]=2",
    );
    expect(out).not.toContain("CSRF0201");
    expect(out).not.toContain("8a2e");
    expect(out).not.toContain("tester.example");
    expect(out.startsWith("https://t.example/ajax.php?")).toBe(true);
    // 同名参数都留着
    expect(new URL(out).searchParams.getAll("ids[]")).toEqual(["1", "2"]);
  });
});

describe("sanitizeHtml: 表单与 meta 里的秘密", () => {
  it("清空密码框与可疑隐藏字段的值，普通隐藏字段保留", () => {
    const out = sanitizeHtml(
      '<form><input type="password" name="pw" value="hunter2">' +
        "<input type='hidden' name='csrf_token' value='abc123xyz'>" +
        '<input type="hidden" name="id" value="42"></form>',
    );
    expect(out).not.toContain("hunter2");
    expect(out).not.toContain("abc123xyz");
    expect(out).toContain('value="42"');
    expect(out).toContain("</form>");
  });

  it("清空 CSRF meta 的 content", () => {
    const out = sanitizeHtml(
      '<head><meta name="csrf-token" content="s3cr3tvalue"><title>x</title></head>',
    );
    expect(out).not.toContain("s3cr3tvalue");
    expect(out).toContain("<title>x</title>");
  });
});

/*
 * HDWinG（issue #910）的附件里漏了报告人的 IPv6 地址：原来只认 IPv4。
 * 时间（12:34:56）、CSS 伪元素（::before）、NexusPHP 标题里的「 :: 」不能被当成 IPv6 换掉。
 */
describe("sanitizeHtml: IPv6", () => {
  it.each([
    ["完整写法", "最近 IP：2001:0db8:85a3:0000:0000:8a2e:0370:7334 。", "2001:0db8"],
    ["简写", "<td>2001:db8:85a3::8a2e:370:7334</td>", "8a2e:370:7334"],
    ["只有后半段", "地址 ::ffff:c000:280 记下了", "c000:280"],
    ["链路本地带网卡名", "fe80::1ff:fe23:4567:890a%eth0", "fe23:4567"],
    ["带方括号和端口", "http://[2001:db8::42]:8080/announce", "2001:db8::42"],
    ["IPv4 映射", "来自 ::ffff:192.0.2.128 的访问", "192.0.2.128"],
    ["大写", "2001:DB8:0:0:8:800:200C:417A", "200C:417A"],
  ])("%s", (_name, html, secret) => {
    const out = sanitizeHtml(html);
    expect(out).not.toContain(secret);
    expect(out).toContain("::1");
  });

  it("带方括号的地址替换后方括号与端口还在", () => {
    expect(sanitizeHtml("http://[2001:db8::42]:8080/announce")).toBe("http://[::1]:8080/announce");
  });

  it.each([
    ["时间", "发布于 2026-11-21 12:34:56，剩余 01:02:03"],
    ["CSS 伪元素", "a.tag::before{content:''} p::after{color:red} li::marker{}"],
    ["NexusPHP 标题分隔符", "<title>HDWinG :: 首页 - Powered by NexusPHP</title>"],
    ["C++ 作用域", "std::string name; Foo::Bar();"],
    ["比例与端口", "分享率 1:2，端口 :8080"],
    ["长的冒号十六进制串", "fingerprint aa:bb:cc:dd:ee:ff:00:11:22:33:44:55"],
  ])("不误伤%s", (_name, html) => {
    expect(sanitizeHtml(html)).toBe(html);
  });
});

/*
 * 正文里出现的地址（RSS 的 link / enclosure、脚本里的字符串、JSON 转义过的地址）都按凭证参数名清空值，
 * 不只是 passkey：downhash、torrent_pass、tp、rsskey、sign、hash、csrf 等。
 */
describe("sanitizeHtml: 正文地址里的凭证参数", () => {
  it.each([
    [
      "RSS 的 enclosure",
      `<enclosure url="https://t.example/download.php?id=1&amp;downhash=DH0001&amp;foo=1" length="1" type="application/x-bittorrent" />`,
      "DH0001",
      ["&amp;foo=1", `type="application/x-bittorrent"`],
    ],
    [
      "RSS 的 link 带 rsskey",
      "<link>https://t.example/torrentrss.php?rows=10&amp;rsskey=RSSKEY0002&amp;linktype=dl</link>",
      "RSSKEY0002",
      ["linktype=dl", "</link>"],
    ],
    [
      "脚本字符串里的 torrent_pass 与 tp",
      `var u = "/download.php?id=1&torrent_pass=TP0003&tp=TP0004";`,
      "TP0003",
      ["id=1"],
    ],
    ["签到地址的 sign", `<a href="attendance.php?sign=SIGN0005">x</a>`, "SIGN0005", [`">x</a>`]],
    [
      "签名下载链接的 hash",
      `<a href='download.php?hash=HASH0006'>dl</a>`,
      "HASH0006",
      ["'>dl</a>"],
    ],
    ["csrf 参数", `fetch("/ajax.php?csrf=CSRF0007&x=1")`, "CSRF0007", ["&x=1"]],
    [
      "JSON 转义的 & ",
      `{"url":"https:\\/\\/t.example\\/dl.php?id=1\\u0026tp=TP0008"}`,
      "TP0008",
      [`"url":`],
    ],
    [
      "编码进另一个地址里的参数",
      "go.php?to=https%3A%2F%2Ft.example%2Fdl.php%3Fid%3D1%26torrent_pass%3DTP0009",
      "TP0009",
      ["go.php?to="],
    ],
  ])("%s", (_name, html, secret, keep) => {
    const out = sanitizeHtml(html);
    expect(out).not.toContain(secret);
    for (const fragment of keep) {
      expect(out).toContain(fragment);
    }
  });

  it("TP0003 与 TP0004 都清掉", () => {
    const out = sanitizeHtml(`var u = "/download.php?id=1&torrent_pass=TP0003&tp=TP0004";`);
    expect(out).not.toContain("TP0004");
  });

  it("普通参数和名字里带 key 的普通属性不动", () => {
    const html = `<a href="torrents.php?cat=401&amp;type=seeding&amp;id=42&amp;monkey=1" data-key="row-1" class="token-list">x</a>`;
    expect(sanitizeHtml(html)).toBe(html);
  });
});

describe("sanitizeHtml: 脚本里直接写的凭证", () => {
  it("清空 passkey、csrf 这类变量和对象字段的字符串值", () => {
    const out = sanitizeHtml(
      `<script>var passkey = "abcdef123456"; $.post("x.php", {csrf: 'CSRF0010', userid: 1});</script>`,
    );
    expect(out).not.toContain("abcdef123456");
    expect(out).not.toContain("CSRF0010");
    expect(out).toContain("userid: 1");
  });

  it("普通变量不动", () => {
    const html = `<script>var title = "hello"; var type = 'seeding';</script>`;
    expect(sanitizeHtml(html)).toBe(html);
  });

  /*
   * 键名带引号的写法：JSON 风格的对象字面量、jQuery 的 ajaxSetup 请求头，
   * 以及记录到的回应超过上限被截断、解析不了只能按正文脱敏的 JSON。
   */
  it.each([
    ["JSON 风格的对象", `<script>var cfg = {"csrf": "TOK0101"};</script>`],
    ["ajaxSetup 请求头", `<script>$.ajaxSetup({headers: {'X-CSRF-TOKEN': 'TOK0102'}});</script>`],
    ["带下划线的 _token", `<script>var data = {'_token': 'TOK0103'};</script>`],
    ["键名前后有空格", `<script>config = { 'csrf_token' : "TOK0104" }</script>`],
    ["请求头 X-CSRF", `<script>let headers = {"X-CSRF": "TOK0105"}</script>`],
    ["截断的 JSON", `{"status":1,"downhash":"TOK0106","id":101,"title":"A`],
  ])("键名带引号时也清空：%s", (_name, html) => {
    const out = sanitizeHtml(html);
    expect(out).not.toMatch(/TOK01\d\d/);
    expect(out).toContain("REMOVED");
  });

  it("键名带引号的普通字段不动", () => {
    const html = `<script>var row = {"title": "hello", 'type': 'seeding', "tokens": "a,b"};</script>`;
    expect(sanitizeHtml(html)).toBe(html);
  });
});

describe("sanitizeParams: 记录到的请求参数", () => {
  it("表单参数清空 csrf，其余保留", () => {
    const out = sanitizeParams("userid=4242&type=seeding&csrf=CSRF0011&ids%5B0%5D=7");
    expect(out).not.toContain("CSRF0011");
    expect(out).toContain("userid=4242");
    expect(out).toContain("type=seeding");
    expect(out).toContain("ids%5B0%5D=7");
  });

  it("JSON 参数清空凭证字段", () => {
    const out = sanitizeParams(`{"csrf":"CSRF0012","ids":[1,2],"passkey":"PK0013"}`);
    expect(out).not.toContain("CSRF0012");
    expect(out).not.toContain("PK0013");
    expect(JSON.parse(out).ids).toEqual([1, 2]);
  });

  it("空参数原样返回", () => {
    expect(sanitizeParams("")).toBe("");
  });
});

describe("sanitizeJsonText", () => {
  it("清空凭证字段，字符串里的 HTML 也脱敏，结果仍是 JSON", () => {
    const raw = JSON.stringify({
      status: 1,
      message: `<a href="download.php?id=1&passkey=PK0014">dl</a> 来自 203.0.113.9`,
      passkey: "PK0015",
      info: { downhash: "DH0016", size: 42 },
    });
    const out = sanitizeJsonText(raw);
    for (const secret of ["PK0014", "PK0015", "DH0016", "203.0.113.9"]) {
      expect(out).not.toContain(secret);
    }
    const parsed = JSON.parse(out);
    expect(parsed.status).toBe(1);
    expect(parsed.info.size).toBe(42);
  });

  it("不是 JSON 时按正文脱敏", () => {
    expect(sanitizeJsonText("oops passkey=0123456789abcdef0123")).not.toContain(
      "0123456789abcdef0123",
    );
  });
});

/*
 * 登录用户自己的用户名与用户 ID：导出的页面里换成固定的示例值。
 * 用户名只换文字和属性值（不碰标签名），ID 只在 userdetails.php?id=、userid=、uid= 这类上下文里换。
 */
describe("redactIdentity", () => {
  const identity = { username: "hdwing_tester", userId: "4242" };

  it("换掉首页 info_block、标题与列表请求里的用户名和 ID", () => {
    const html =
      `<title>hdwing_tester 的个人信息</title><div id="info_block">欢迎 ` +
      `<a href="userdetails.php?id=4242" class="User_Name" title="hdwing_tester"><b>hdwing_tester</b></a>` +
      ` <a href="javascript: getusertorrentlistajax('4242', 'seeding', 'ka1')">做种</a>` +
      ` <a href="getusertorrentlistajax.php?userid=4242&amp;type=seeding">x</a></div>`;
    const out = redactIdentity(html, identity, "html");
    expect(out).not.toContain("hdwing_tester");
    expect(out).not.toContain("4242");
    expect(out).toContain(`userdetails.php?id=${EXAMPLE_USER_ID}`);
    expect(out).toContain(`<b>${EXAMPLE_USERNAME}</b>`);
    expect(out).toContain(`title="${EXAMPLE_USERNAME}"`);
  });

  it.each([
    ["uid 参数", "announce.php?uid=4242&x=1", "uid=4242"],
    ["user_id 参数", "api.php?user_id=4242", "user_id=4242"],
    ["JSON 数字", `{"uid":4242,"size":1}`, `"uid":4242`],
    ["JSON 字符串", `{"userid":"4242"}`, `"userid":"4242"`],
    ["脚本变量", "var uid = 4242;", "uid = 4242"],
    ["属性", `<div data-uid="4242">`, `uid="4242"`],
  ])("ID 上下文：%s", (_name, text, gone) => {
    const out = redactIdentity(text, identity, "json");
    expect(out).not.toContain(gone);
    expect(out).toContain(EXAMPLE_USER_ID);
  });

  it("别人的 ID、更长的数字和别处的同样数字不动", () => {
    const html = `<a href="userdetails.php?id=42421">a</a><a href="userdetails.php?id=777">b</a> 大小 4242 MB uid=42420`;
    expect(redactIdentity(html, identity, "html")).toBe(html);
  });

  // 注释、脚本与样式的内容、CDATA 里没有标签，按文字换；不带引号的属性值也换
  it.each([
    ["HTML 注释", "<!-- logged in as hdwing_tester -->"],
    ["脚本里有小于号", `<script>for (var i=0;i<n;i++){} alert("hdwing_tester");</script>`],
    ["脚本里的对象字段", "<script>if (a<b) { CURUSER = {name: 'hdwing_tester'} }</script>"],
    ["不带引号的属性值", "<div title=hdwing_tester>x</div>"],
    ["RSS 的 CDATA", "<description><![CDATA[ hdwing_tester <b>发布</b> ]]></description>"],
  ])("用户名在%s里也换", (_name, html) => {
    const out = redactIdentity(html, identity, "html");
    expect(out).not.toContain("hdwing_tester");
    expect(out).toContain(EXAMPLE_USERNAME);
  });

  it("用户名正好是 script 时不碰脚本标签", () => {
    const out = redactIdentity(
      "<script>var who = 'script';</script>",
      { username: "script", userId: "1" },
      "html",
    );
    expect(out).toBe(`<script>var who = '${EXAMPLE_USERNAME}';</script>`);
  });

  it("用户名正好是标签名时不碰标签", () => {
    const out = redactIdentity(
      "<title>title 的个人信息</title>",
      { username: "title", userId: "1" },
      "html",
    );
    expect(out).toBe(`<title>${EXAMPLE_USERNAME} 的个人信息</title>`);
  });

  it("英文用户名不分大小写，只换整个词", () => {
    const out = redactIdentity(
      "Hdwing_Tester 和 hdwing_testers 以及 pre_hdwing_tester",
      identity,
      "html",
    );
    expect(out).toBe(`${EXAMPLE_USERNAME} 和 hdwing_testers 以及 pre_hdwing_tester`);
  });

  it("中文用户名连着别的字也换，地址里编码过的也换", () => {
    const out = redactIdentity(
      "张三丰的个人信息 search.php?user=%E5%BC%A0%E4%B8%89%E4%B8%B0",
      { username: "张三丰", userId: "9" },
      "html",
    );
    expect(out).not.toContain("张三丰");
    expect(out).not.toContain("%E5%BC%A0%E4%B8%89%E4%B8%B0");
  });

  it.each([
    ["太短", "ab"],
    ["纯数字", "12345"],
  ])("用户名%s时不换用户名", (_name, username) => {
    const text = `欢迎 ${username} 回来`;
    expect(redactIdentity(text, { username, userId: "4242" }, "html")).toBe(text);
  });
});

/*
 * 用户名是常见词时，按整词连属性值一起换会把页面换坏：叫 free 的用户导出的列表里 class="free"、alt="Free"
 * 都成了 ExampleUser，优惠认不出来。这种用户名不换，提示用户提交前自己检查。
 */
describe("常见词用户名", () => {
  const listing = `<tr><td><img class="pro_free" alt="Free" /><span class="free">免费</span></td>
<td><a href="userdetails.php?id=4242"><b>free</b></a></td></tr>`;

  it.each(["free", "movie", "user", "admin", "test", "guest", "vip", "seed", "torrent"])(
    "%s 是常见词：不换用户名，用户 ID 照换，并要提示",
    (username) => {
      const plan = planIdentity({ username, userId: "4242" }, [listing]);
      expect(plan.usernameKept).toBe(true);
      expect(plan.identity).toEqual({ username: null, userId: "4242" });
    },
  );

  it("不分大小写", () => {
    expect(isCommonUsername("Free")).toBe(true);
    expect(isCommonUsername("ADMIN")).toBe(true);
    expect(planIdentity({ username: "Torrent", userId: "1" }, []).usernameKept).toBe(true);
  });

  it("直接调 redactIdentity 时常见词也不换：class 与 alt 留着，ID 照换", () => {
    const out = redactIdentity(listing, { username: "free", userId: "4242" }, "html");
    expect(out).toContain('class="free"');
    expect(out).toContain('alt="Free"');
    expect(out).toContain("<b>free</b>");
    expect(out).not.toContain("4242");
    expect(out).toContain(`userdetails.php?id=${EXAMPLE_USER_ID}`);
  });

  it("在一页里作为整词出现太多次的不换，并要提示", () => {
    const page = `<span class="zebra">x</span>`.repeat(MAX_USERNAME_HITS_PER_PAGE + 1);
    const plan = planIdentity({ username: "zebra", userId: "7" }, ["<b>zebra</b>", page]);
    expect(plan.usernameKept).toBe(true);
    expect(plan.identity?.username).toBeNull();
  });

  it("每页都没超过上限的照换：自己发布的种子占满一页列表（100 行），几页合起来再多也照换", () => {
    const fullListing = `<tr><td><a href="userdetails.php?id=7"><b>zebra</b></a></td></tr>`.repeat(
      100,
    );
    const texts = [fullListing, fullListing, fullListing, `<title>zebra 的个人信息</title>`];
    const plan = planIdentity({ username: "zebra", userId: "7" }, texts);
    expect(plan.usernameKept).toBe(false);
    expect(plan.identity).toEqual({ username: "zebra", userId: "7" });
    expect(redactIdentity(fullListing, plan.identity, "html")).not.toContain("zebra");
  });

  it("正好等于上限的还算用户名", () => {
    const page = "zebra ".repeat(MAX_USERNAME_HITS_PER_PAGE);
    expect(planIdentity({ username: "zebra", userId: "7" }, [page]).usernameKept).toBe(false);
  });

  it("正常用户名照旧替换，不提示", () => {
    const identity = { username: "hdwing_tester", userId: "4242" };
    const html = `<a href="userdetails.php?id=4242"><b>hdwing_tester</b></a> free movie`;
    const plan = planIdentity(identity, [html]);
    expect(plan).toEqual({ identity, usernameKept: false });
    const out = redactIdentity(html, plan.identity, "html");
    expect(out).not.toContain("hdwing_tester");
    expect(out).toContain(EXAMPLE_USERNAME);
    expect(out).toContain("free movie");
  });

  it("用户名里含常见词、但本身不是常见词的照换", () => {
    for (const username of ["free_rider", "admin2", "movielover"]) {
      expect(isCommonUsername(username)).toBe(false);
      expect(planIdentity({ username, userId: "1" }, [`<b>${username}</b>`]).usernameKept).toBe(
        false,
      );
    }
  });

  it("太短、纯数字的用户名本来就不换，也不提示（和以前一样）", () => {
    expect(planIdentity({ username: "ab", userId: "1" }, []).usernameKept).toBe(false);
    expect(planIdentity({ username: "12345", userId: "1" }, []).usernameKept).toBe(false);
    expect(planIdentity(null, []).identity).toBeNull();
  });

  it("countUsername 和替换时一样认：英文按整词不分大小写，中文按原样，编码过的也算", () => {
    expect(countUsername("Zebra zebra zebras pre_zebra zebra_x ZEBRA", "zebra")).toBe(3);
    expect(
      countUsername("张三丰来了，张三丰的种子 user=%E5%BC%A0%E4%B8%89%E4%B8%B0", "张三丰"),
    ).toBe(3);
  });
});

// TTG 的采集包（2026-12）里 my.php 的「Passkey」一格、种子页「种子链接」的 /dl/{编号}/{passkey} 都没有脱敏
describe("sanitizeHtml: 标签格里的 passkey 与路径里的 passkey", () => {
  const KEY = "0123456789abcdef0123456789abcdef";

  it("TTG my.php：Passkey 一格的值换掉，「重置 Passkey」那一行不动", () => {
    const html =
      `<tr><td class="heading" valign="top" align="right" nowrap="">Passkey</td><td valign="top" align="left">${KEY}</td></tr>` +
      `<tr><td class="heading" valign="top" align="right" nowrap="">重置 Passkey</td><td valign="top" align="left"><input type="submit" value="重置"></td></tr>`;
    const out = sanitizeHtml(html);
    expect(out).not.toContain(KEY);
    expect(out).toContain('align="left">REMOVED</td>');
    expect(out).toContain('<input type="submit" value="重置">');
  });

  it("NexusPHP usercp.php：「密钥」一格的值换掉（值包在 span 里也算）", () => {
    const html = `<tr><td class="rowhead nowrap" valign="top" align="right"><b>密钥</b></td><td class="rowfollow" valign="top" align="left"><span class="passkey">${KEY}</span></td></tr>`;
    const out = sanitizeHtml(html);
    expect(out).not.toContain(KEY);
    expect(out).toContain('<span class="passkey">REMOVED</span>');
  });

  it("同一格里写成「Passkey: 值」的也换", () => {
    expect(sanitizeHtml(`<p>Passkey: ${KEY}</p>`)).toBe("<p>Passkey: REMOVED</p>");
    expect(sanitizeHtml(`<p>RSS Key：${KEY}</p>`)).toBe("<p>RSS Key：REMOVED</p>");
  });

  it("标签不是凭据的格子不动：大小、info hash", () => {
    const hash = "a".repeat(40);
    const html = `<tr><td>Info Hash</td><td>${hash}</td></tr><tr><td>大小</td><td>1234567890123456</td></tr>`;
    expect(sanitizeHtml(html)).toBe(html);
  });

  it("名字像 passkey 的文本框清空值", () => {
    const out = sanitizeHtml(`<input type="text" readonly name="passkey" value="${KEY}">`);
    expect(out).not.toContain(KEY);
    expect(sanitizeHtml(`<input type="text" id="rsskey" value="${KEY}">`)).not.toContain(KEY);
  });

  it("/dl/{编号}/{passkey}：编号留着、passkey 换掉，正文和页面地址都算", () => {
    const html = `<a href="https://totheglory.im/dl/843981/${KEY}">点击复制到剪切板</a><a href="/dl/843981/zip/x.torrent">zip</a>`;
    const out = sanitizeHtml(html);
    expect(out).toContain("/dl/843981/REMOVED");
    expect(out).toContain("/dl/843981/zip/x.torrent");
    expect(sanitizeUrl(`https://totheglory.im/dl/843981/${KEY}`)).toBe(
      "https://totheglory.im/dl/843981/REMOVED",
    );
  });

  it("脱敏两遍结果一样", () => {
    const html = `<tr><td>Passkey</td><td>${KEY}</td></tr><a href="/dl/1/${KEY}">dl</a>`;
    const once = sanitizeHtml(html);
    expect(sanitizeHtml(once)).toBe(once);
  });
});

describe("redactIdentity: 导航里更多的本人 ID", () => {
  const identity = { userId: "1234", username: null };

  it("invite.php、user_traffic.php、userhistory.php 的 id= 换成示例 ID", () => {
    const html =
      '<a href="invite.php?id=1234">邀请</a><a href="user_traffic.php?id=1234">流量</a>' +
      '<a href="userhistory.php?action=viewposts&amp;id=1234">帖子</a>';
    const out = redactIdentity(html, identity);
    expect(out).not.toMatch(/id=1234(?!\d)/);
    expect(out.split(`id=${EXAMPLE_USER_ID}`).length - 1).toBe(3);
  });

  it("种子 ID 不换：details.php?id= 一样的数字、invite.php?id= 更长的数字", () => {
    const html = '<a href="details.php?id=1234">种子</a><a href="invite.php?id=12345">别人</a>';
    expect(redactIdentity(html, identity)).toBe(html);
  });
});

/*
 * HDCiTY（issue #1078）：下载地址 download?id=…&cuhash=… 的 cuhash 是按用户签的下载凭证；详情页的 DirectLink
 * dl.php?k=…&d=…&u=… 参数名都是单个字母，按名字认不出，整个查询串清掉。
 */
describe("sanitizeHtml: HDCiTY 的 cuhash 与 DirectLink", () => {
  it("清掉 cuhash 的值，留着种子编号", () => {
    const out = sanitizeHtml(
      `<a href="download?id=69357&amp;cuhash=CUHASH0001abcdef">下载种子</a>`,
    );
    expect(out).not.toContain("CUHASH0001abcdef");
    expect(out).toContain("download?id=69357");
    expect(out).toContain(">下载种子</a>");
  });

  it("DirectLink 的整个查询串换成 REMOVED，链接的引号和标签留着", () => {
    const raw = `<a href="https://hctres.example/dl.php?k=KKK0001&amp;d=DDD0002&amp;u=UUU0003&amp;v=1&amp;c=12345&amp;t=69357" class="faqlink">DirectLink</a>`;
    const out = sanitizeHtml(raw);
    for (const v of ["KKK0001", "DDD0002", "UUU0003"]) expect(out).not.toContain(v);
    expect(out).toContain(`/dl.php?REMOVED" class="faqlink">DirectLink</a>`);
  });

  it("相对地址 dl.php?k= 与 JSON 里转义的 \\u0026 也清掉", () => {
    const rel = sanitizeHtml(`<a href='dl.php?k=KKK0004&d=DDD0005'>DirectLink</a>`);
    expect(rel).toContain(`href='dl.php?REMOVED'>DirectLink</a>`);
    const json = sanitizeHtml(
      `{"u":"https:\\/\\/hctres.example\\/dl.php?k=KKK0006\\u0026d=DDD0007","n":1}`,
    );
    for (const v of ["KKK0006", "DDD0007"]) expect(json).not.toContain(v);
    // 第十一轮：按包着地址的引号找收尾，JSON 后面的字段留着
    expect(json).toContain(String.raw`{"u":"https:\/\/hctres.example\/dl.php?REMOVED","n":1}`);
  });

  it("别的站点的 dl.php?id= 不整串清掉，只按参数名清凭证", () => {
    const out = sanitizeHtml(
      `<a href="https://t.example/dl.php?id=42&amp;passkey=PK0001abcdef&amp;name=x">dl</a>`,
    );
    expect(out).toContain("dl.php?id=42&amp;passkey=REMOVED&amp;name=x");
    expect(sanitizeHtml(`<a href="xdl.php?k=KEEP0001">x</a>`)).toContain("xdl.php?k=KEEP0001");
  });

  // 第八轮评审：属性值里的 &quot; 是值的一部分，不算结尾（不然 k 在 &quot; 后面时清不掉、检查也不报）。
  // 属性里的 JSON 从 DirectLink 起到属性结束一起换掉，属性的引号和标签留着
  it("属性里 &quot; 包着的 JSON：清到属性结尾，属性的引号留着", () => {
    const raw = `<div data-x="{&quot;u&quot;:&quot;/dl.php?k=KKK0008&amp;d=1&quot;,&quot;n&quot;:2}">x</div>`;
    const out = sanitizeHtml(raw);
    expect(out).not.toContain("KKK0008");
    expect(out).toContain(`/dl.php?REMOVED&quot;,&quot;n&quot;:2}">x</div>`);
  });

  it("属性里 k 在 &quot; 后面也清掉", () => {
    const raw = `<a href="/dl.php?d=&quot;x&quot;&amp;k=KKK0009abcd&amp;u=UUU0010">x</a>`;
    expect(scanTextForLeaks("page.html", raw).length).toBeGreaterThan(0);
    const out = sanitizeHtml(raw);
    expect(out).not.toMatch(/KKK0009|UUU0010/);
    expect(out).toContain(`/dl.php?REMOVED">x</a>`);
  });
});

describe("sanitizeUrl: HDCiTY 的 DirectLink 页面地址", () => {
  it("dl.php?k= 的整个查询串换掉，主机与路径留着", () => {
    const out = sanitizeUrl(
      "https://hctres.example/dl.php?k=KKK0009&d=DDD0010&u=UUU0011&t=69357#top",
    );
    for (const v of ["KKK0009", "DDD0010", "UUU0011"]) expect(out).not.toContain(v);
    expect(out).toBe("https://hctres.example/dl.php?REMOVED#top");
  });

  it("别的站点的 dl.php 地址照旧按参数名脱敏", () => {
    const out = sanitizeUrl("https://t.example/dl.php?id=42&passkey=PK0002abcdef");
    expect(out).toContain("dl.php?id=42");
    expect(out).not.toContain("PK0002abcdef");
  });
});

/*
 * DirectLink 的各种写法（1.7.0 发布前评审第三轮）：脱敏与导出前的检查用同一套匹配。每种写法都要满足两条：
 * 原文能被检查报出来，脱敏以后 k 和其余参数都不在、检查也不再报。
 */
describe("DirectLink 的编码与实体写法", () => {
  const cases: [string, string, string[]][] = [
    [
      "编码进跳转地址",
      "go.php?to=https%3A%2F%2Fhctres.example%2Fdl.php%3Fk%3DKKK0101abcd%26d%3DDDD0102",
      ["KKK0101abcd", "DDD0102"],
    ],
    [
      "&#38; 分隔、k 在后",
      `<a href="/dl.php?d=DDD0103&#38;k=KKK0104abcd">x</a>`,
      ["KKK0104abcd", "DDD0103"],
    ],
    [
      "&#38; 分隔、k 在前",
      `<a href="/dl.php?k=KKK0105abcd&#038;d=DDD0106&#38;u=UUU0107">x</a>`,
      ["KKK0105abcd", "DDD0106", "UUU0107"],
    ],
    [
      "&#x26; 分隔",
      `<a href="/dl.php?d=DDD0108&#x26;k=KKK0109abcd">x</a>`,
      ["KKK0109abcd", "DDD0108"],
    ],
    [
      "JSON 的 \\u002f 与 \\u003f",
      String.raw`{"u":"https:\/\/hctres.example\u002fdl.php\u003fk\u003dKKK0110abcd\u0026d=DDD0111"}`,
      ["KKK0110abcd", "DDD0111"],
    ],
    [
      "k 的值里带 JSON 转义的 \\/",
      String.raw`{"u":"\/dl.php?k=KKK0112\/abcd\u0026d=DDD0113"}`,
      ["KKK0112", "abcd", "DDD0113"],
    ],
    [
      "k 前面的参数值里有编码的撇号 %27",
      `<a href="/dl.php?n=it%27s&amp;k=KKK0118abcd&amp;d=DDD0119">x</a>`,
      ["KKK0118abcd", "DDD0119"],
    ],
    [
      "JSON 里带尾斜杠的 dl.php\\/",
      String.raw`{"u":"https:\/\/hctres.example\/dl.php\/?k=KKK0120abcd\u0026d=DDD0121"}`,
      ["KKK0120abcd", "DDD0121"],
    ],
  ];
  it.each(cases)("%s", (_name, raw, secrets) => {
    expect(scanTextForLeaks("page.html", raw).length).toBeGreaterThan(0);
    const out = sanitizeHtml(raw);
    for (const s of secrets) expect(out).not.toContain(s);
    expect(out).toContain("REMOVED");
    expect(scanTextForLeaks("page.html", out)).toEqual([]);
  });

  it("&quot; 后面无关的 k= 不误报，也不改", () => {
    const raw = `<div data-x="{&quot;u&quot;:&quot;/dl.php?id=1&quot;,&quot;t&quot;:&quot;k=abcdefgh1234&quot;}">x</div>`;
    expect(scanTextForLeaks("page.html", raw)).toEqual([]);
    expect(sanitizeHtml(raw)).toBe(raw);
  });

  it("页面地址：路径带尾斜杠、参数名大写的 K 也整串换掉", () => {
    expect(sanitizeUrl("https://hctres.example/dl.php/?k=KKK0114&d=DDD0115")).toBe(
      "https://hctres.example/dl.php/?REMOVED",
    );
    expect(sanitizeUrl("https://hctres.example/dl.php?K=KKK0116&d=DDD0117")).toBe(
      "https://hctres.example/dl.php?REMOVED",
    );
  });
});

// 第四轮评审：k 的值里有 %zz、\x、%22 时整段清掉，不在 REMOVED 后面留下后半段
describe("DirectLink：值里的怪写法整段清掉", () => {
  it.each([
    ["%zz", `<a href="/dl.php?k=KKK0201%zzTAIL0202&amp;d=DDD0203">x</a>`],
    ["反斜杠转义", String.raw`{"u":"\/dl.php?k=KKK0204\xTAIL0205\u0026d=DDD0206"}`],
    ["成对的反斜杠", String.raw`{"u":"\/dl.php?k=KKK0207\\TAIL0208&d=DDD0209"}`],
  ])("%s", (_name, raw) => {
    const out = sanitizeHtml(raw);
    expect(out).not.toMatch(/KKK02|TAIL02|DDD02/);
    expect(out).toContain("dl.php?REMOVED");
  });
});

// 导出前检查的兜底：脱敏认不出的编码写法也报出来，让用户确认后才导出
describe("DirectLink：导出前检查的兜底", () => {
  it.each([
    ["多编码一次的 &amp;amp;", `<a href="/dl.php?d=1&amp;amp;k=KKK0301abcd">x</a>`],
    ["两次编码", "go.php?to=https%253A%252F%252Fh.example%252Fdl.php%253Fk%253DKKK0302abcd"],
    ["参数名编码成 %6B", "https://h.example/dl.php?%6B=KKK0303abcd"],
    ["点写成 %2E", "https://h.example/dl%2Ephp?k=KKK0304abcd"],
  ])("%s", (_name, raw) => {
    // 要么脱敏清掉了 k 的值，要么导出前检查报出来：不会悄悄带进导出文件
    const secret = /KKK030\dabcd/.exec(raw)?.[0] ?? "";
    expect(secret).not.toBe("");
    const out = sanitizeHtml(raw);
    expect(!out.includes(secret) || scanTextForLeaks("page.html", out).length > 0).toBe(true);
  });

  it("已经脱敏的地址不报", () => {
    const out = sanitizeHtml(`<a href="/dl.php?k=KKK0305abcd&amp;d=DDD0306">x</a>`);
    expect(scanTextForLeaks("page.html", out)).toEqual([]);
  });
});

// 第六轮评审：普通链接里 %22 可以是参数值的一部分，按它截断会留下尾巴；所以清到真正的边界为止。整段百分号编码的
// JSON 里后面的字段会一起换掉（样本的结构坏了），换来的是凭据一个都不留；导出前的宽松兜底不把 xdl.php 当成 dl.php
describe("DirectLink：编码的 JSON 与兜底的边界", () => {
  it("整段百分号编码的 JSON：凭据与后面的字段一起清掉，属性的引号留着", () => {
    const json = JSON.stringify({
      u: "https://h.example/dl.php?k=KKK0401abcd&d=DDD0402",
      caption: "it's ok",
    });
    const out = sanitizeHtml(`<div data-x="${encodeURIComponent(json)}">x</div>`);
    expect(out).not.toMatch(/KKK0401|DDD0402/);
    expect(out).toMatch(/data-x="[^"]*dl\.php%3FREMOVED[^"]*">x<\/div>/);
  });

  it("普通链接的参数值里有 %22：整段清掉，不留尾巴", () => {
    const out = sanitizeHtml(`<a href="/dl.php?k=KKK0403abcd&amp;n=a%22b&amp;d=DDD0404">x</a>`);
    expect(out).not.toMatch(/KKK0403|DDD0404/);
    expect(out).toContain(`/dl.php?REMOVED">x</a>`);
  });

  it("值里有别的 dl.php 文件名：整段清掉", () => {
    const out = sanitizeHtml(
      `<a href="/dl.php?k=KKK0405abcd&amp;f=readme-dl.php&amp;d=DDD0406">x</a>`,
    );
    expect(out).not.toMatch(/KKK0405|DDD0406/);
  });

  it("内联 JSON：\\u002f 斜杠与编码的参数名 %6B 一起出现也认", () => {
    const raw = String.raw`<script>var a = {"u":"https:\/\/h\u002fdl.php\u003f%6B=KKK0407abcd\u0026d=DDD0408"};</script>`;
    expect(scanTextForLeaks("page.html", raw).length).toBeGreaterThan(0);
    expect(sanitizeHtml(raw)).not.toMatch(/KKK0407|DDD0408/);
  });

  it("xdl.php 不报", () => {
    expect(scanTextForLeaks("page.html", `<a href="xdl.php?k=KEEP0001abcd">x</a>`)).toEqual([]);
  });
});

// 第五轮评审（Claude）：前一个不带 k 的 dl.php 地址不吞掉后面的 DirectLink；宽松兜底不把正文里的中文当成同一个地址
describe("DirectLink：相邻的地址与正文", () => {
  it.each([
    [
      "JSON 里 \\n 隔开",
      String.raw`{"a":"\/dl.php?id=1\nhttps:\/\/h\/dl.php?k=KKK0501abcd\u0026d=DDD0502"}`,
    ],
    [
      "JSON 里 \\t 隔开",
      String.raw`{"a":"\/dl.php?id=1\thttps:\/\/h\/dl.php?k=KKK0503abcd\u0026d=DDD0504"}`,
    ],
    [
      "编码的属性里套着",
      "go.php?u=https%3A%2F%2Fh%2Fdl.php%3Fid%3D1%22%3E%3Ca%20href%3D%22https%3A%2F%2Fh%2Fdl.php%3Fk%3DKKK0505abcd%26d%3DDDD0506",
    ],
  ])("%s", (_name, raw) => {
    const out = sanitizeHtml(raw);
    expect(out).not.toMatch(/KKK05|DDD05/);
    expect(scanTextForLeaks("page.html", out)).toEqual([]);
  });

  it("正文里的中文不当成同一个地址", () => {
    expect(scanTextForLeaks("page.html", "dl.php说明：在&k=abcdefghijk里")).toEqual([]);
    expect(
      scanTextForLeaks("page.html", `<a href="rssdl.php?id=1&amp;k=abcdefgh123">x</a>`),
    ).toEqual([]);
  });
});

// 第七轮：k 前面放很长的参数也认（整段只扫一遍、没有上限）；脱敏后导出前检查不报
describe("DirectLink：k 前面很长", () => {
  it("k 之前 5000 个字符的参数", () => {
    const raw = `<a href="/dl.php?pad=${"a".repeat(5000)}&amp;k=KKK0601abcd&amp;d=DDD0602">x</a>`;
    expect(scanTextForLeaks("page.html", raw).length).toBeGreaterThan(0);
    const out = sanitizeHtml(raw);
    expect(out).not.toMatch(/KKK0601|DDD0602/);
    expect(scanTextForLeaks("page.html", out)).toEqual([]);
  });
});

// 第七轮评审：属性值、脚本与 JSON 字符串里另一种引号是值的一部分；JS 的 \x 转义；DirectLink 嵌在 token=、sign= 的值里；
// 别的站点 dl.php 的值里写着 FAQ?k= 不算 DirectLink
describe("DirectLink：引号所在处与别的写法", () => {
  it.each([
    ["双引号属性里 k 前面有撇号", `<a href="/dl.php?d=it's&amp;k=KKK0801abcd&amp;u=UUU0802">x</a>`],
    [
      "双引号属性里 k 前面有 &#039;",
      `<a href="/dl.php?d=it&#039;s&amp;k=KKK0803abcd&amp;u=UUU0804">x</a>`,
    ],
    ["单引号属性里 k 前面有双引号", `<a href='/dl.php?d=a"b&k=KKK0805abcd&u=UUU0806'>x</a>`],
    [
      "JSON 字符串里 k 前面有撇号",
      String.raw`{"u":"https:\/\/h\/dl.php?d=it's\u0026k=KKK0807abcd\u0026u=UUU0808"}`,
    ],
    [
      "JS 的 \\x 转义",
      String.raw`<script>var u = "https://h/dl.php\x3fk\x3dKKK0809abcd\x26u\x3dUUU0810";</script>`,
    ],
    [
      "嵌在 token= 的值里",
      String.raw`<a href="/go.php?token=dl.php\u003fk=KKK0811abcd&amp;u=UUU0812">x</a>`,
    ],
    [
      "编码后嵌在 sign= 的值里",
      "go.php?to=x%26sign%3Dhttps%3A%2F%2Fh%2Fdl.php%3Fk%3DKKK0813abcd%26u%3DUUU0814",
    ],
  ])("%s", (_name, raw) => {
    expect(scanTextForLeaks("page.html", raw).length).toBeGreaterThan(0);
    const out = sanitizeHtml(raw);
    expect(out).not.toMatch(/KKK08|UUU08/);
    expect(scanTextForLeaks("page.html", out)).toEqual([]);
  });

  it("属性的引号与后面的标签留着", () => {
    const out = sanitizeHtml(
      `<a href="/dl.php?d=it's&amp;k=KKK0815abcd" class="faqlink">DirectLink</a>`,
    );
    expect(out).toContain(`href="/dl.php?REMOVED" class="faqlink">DirectLink</a>`);
  });

  it("别的站点 dl.php 的值里写着 FAQ?k= 不算", () => {
    const raw = `<a href="/dl.php?id=42&amp;title=FAQ?k=public&amp;page=2">x</a>`;
    expect(sanitizeHtml(raw)).toContain("dl.php?id=42&amp;title=FAQ?k=public&amp;page=2");
  });
});

// 第八轮评审：JSON 导出（值已解出来）、HTML 属性里的反斜杠不是转义、嵌在 passkey= 的值里、\x6b 与文件名后的转义斜杠；
// 别的站点 token 的值里写着 readme-dl.php 不算 DirectLink
describe("DirectLink：JSON 导出与别的写法", () => {
  it.each([
    ["对象字段", { u: "https://h/dl.php?d=it's&k=KKK0901abcd&u=UUU0902" }],
    ["数组元素", ["https://h/dl.php?d=it's&k=KKK0903abcd&u=UUU0904"]],
    ["顶层字符串", "https://h/dl.php?d=it's&k=KKK0905abcd&u=UUU0906"],
  ])("JSON：%s", (_name, value) => {
    const out = sanitizeJsonText(JSON.stringify(value));
    expect(out).not.toMatch(/KKK09|UUU09/);
    expect(scanTextForLeaks("api.json", out)).toEqual([]);
    expect(() => JSON.parse(out)).not.toThrow();
  });

  it.each([
    [
      "HTML 属性末尾的反斜杠",
      String.raw`<a title="a\" href="/dl.php?k=KKK0907abcd&amp;u=UUU0908">x</a>`,
    ],
    [
      "嵌在 passkey= 的值里",
      String.raw`<a href="/go.php?passkey=https://h/dl.php?k=KKK0909abcd&amp;u=UUU0910">x</a>`,
    ],
    [
      "k 写成 \\x6b",
      String.raw`<script>var u = "https://h/dl.php?\x6b=KKK0911abcd&u=UUU0912";</script>`,
    ],
    [
      "文件名后的 \\u002f",
      String.raw`{"u":"https:\/\/h\/dl.php\u002f?k=KKK0913abcd\u0026u=UUU0914"}`,
    ],
  ])("%s", (_name, raw) => {
    expect(scanTextForLeaks("page.html", raw).length).toBeGreaterThan(0);
    const out = sanitizeHtml(raw);
    expect(out).not.toMatch(/KKK09|UUU09/);
    expect(scanTextForLeaks("page.html", out)).toEqual([]);
  });

  it("别的站点 token 的值里写着 readme-dl.php，不整串清掉", () => {
    const raw = `<a href="/dl.php?id=42&amp;token=TOK0915abcdef&amp;help=readme-dl.php?k=x&amp;page=2">x</a>`;
    const out = sanitizeHtml(raw);
    expect(out).toContain("dl.php?id=42&amp;token=REMOVED");
    expect(out).toContain("page=2");
  });
});

// 第八轮评审（Claude）：查询串开头多一个 ?（dl.php??k=）也认
it("DirectLink：dl.php??k= 也清掉", () => {
  const out = sanitizeHtml(`<a href="/dl.php??k=KKK1001abcd&amp;u=UUU1002">x</a>`);
  expect(out).not.toMatch(/KKK1001|UUU1002/);
  expect(scanTextForLeaks("page.html", out)).toEqual([]);
});

// 第九轮评审：脚本（独立的 .js 与 HTML 里的 <script>）按 JS 字符串认，不套 HTML 属性的规则；正文里的 &quot; 是结尾；
// JSON 字段里存的 HTML 片段，属性的引号留着；页面地址 dl.php??k= 也清掉
describe("DirectLink：脚本、正文实体、JSON 里的 HTML、页面地址", () => {
  const js = String.raw`var a = "x"; var u = 'https://h/dl.php?k=KKK1101abcd&n=it\'s&u=UUU1102';`;
  it("独立的 .js 文件", () => {
    expect(scanTextForLeaks("app.js", js).length).toBeGreaterThan(0);
    const out = sanitizeContent(js, "js");
    expect(out).not.toMatch(/KKK1101|UUU1102/);
    expect(out).toContain(String.raw`var a = "x"; var u = 'https://h/dl.php?REMOVED';`);
    expect(scanTextForLeaks("app.js", out)).toEqual([]);
  });

  it("HTML 里的 <script>", () => {
    const raw = `<p>x</p><script>${js}</script><a href="/a">y</a>`;
    const out = sanitizeHtml(raw);
    expect(out).not.toMatch(/KKK1101|UUU1102/);
    expect(out).toContain(`</script><a href="/a">y</a>`);
    expect(scanTextForLeaks("page.html", out)).toEqual([]);
  });

  it("正文里的 &quot; 是结尾，后面的说明留着", () => {
    const out = sanitizeHtml(`<p>dl.php?k=KKK1103abcd&quot; 公开说明</p>`);
    expect(out).not.toContain("KKK1103");
    // 前面没有包着它的引号：清到 &quot; 为止（第十五轮起 &quot; 本身留着），后面的说明留着
    expect(out).toContain("dl.php?REMOVED&quot; 公开说明</p>");
  });

  it("JSON 字段里的 HTML 片段：属性的引号留着", () => {
    const html = `<a href="https://h/dl.php?k=KKK1104abcd&amp;u=UUU1105">x</a>`;
    const out = sanitizeJsonText(JSON.stringify({ html, other: "keep" }));
    const parsed = JSON.parse(out) as { html: string; other: string };
    expect(parsed.html).not.toMatch(/KKK1104|UUU1105/);
    expect(parsed.html).toBe(`<a href="https://h/dl.php?REMOVED">x</a>`);
    expect(parsed.other).toBe("keep");
  });

  it("页面地址 dl.php??k=", () => {
    expect(sanitizeUrl("https://h.example/dl.php??k=KKK1106&u=UUU1107")).toBe(
      "https://h.example/dl.php?REMOVED",
    );
  });
});

// 第九轮评审（Claude）：属性名前面没有空白也认（写法不规范的 HTML）
it.each([
  ["紧挨着上一个属性", `<a class="x"href="/dl.php?d='x'&amp;k=KKK1201abcd&amp;u=UUU1202">x</a>`],
  ["斜杠后面", `<a/href="/dl.php?d='x'&amp;k=KKK1203abcd&amp;u=UUU1204">x</a>`],
  ["@ 开头的名字", `<a @href="/dl.php?d='x'&amp;k=KKK1205abcd&amp;u=UUU1206">x</a>`],
  ["单引号版本", `<a class='x'href='/dl.php?d="x"&k=KKK1207abcd&u=UUU1208'>x</a>`],
])("DirectLink：属性名前面没有空白（%s）", (_name, raw) => {
  expect(scanTextForLeaks("page.html", raw).length).toBeGreaterThan(0);
  const out = sanitizeHtml(raw);
  expect(out).not.toMatch(/KKK12|UUU12/);
  expect(scanTextForLeaks("page.html", out)).toEqual([]);
});

// 第十轮评审：不再分辨引号所在处，从 dl.php 清到空白或尖括号为止。下面这些是上一版分错引号边界、留下参数的写法
describe("DirectLink：清到空白或尖括号为止", () => {
  it.each([
    [
      "JSON 里普通的地址字段",
      "json",
      JSON.stringify({ u: "https://h/dl.php?d=it's&k=KKK1301abcd&u=UUU1302", n: 1 }),
    ],
    [
      "<script src> 起始标签",
      "html",
      `<script src="https://h/dl.php?d='x'&amp;k=KKK1303abcd&amp;u=UUU1304"></script>`,
    ],
    [
      "属性值里写着 <script",
      "html",
      `<a title="<script" href="/dl.php?d='x'&amp;k=KKK1305abcd&amp;u=UUU1306">x</a>`,
    ],
    [
      "正则字面量后面的字符串",
      "html",
      String.raw`<script>var r = /"/; var u = "https://h/dl.php?d=1&k=KKK1307abcd&u=UUU1308";</script>`,
    ],
    ["值里的引号实体", "html", `<p>/dl.php?d=&quot;x&quot;&amp;k=KKK1309abcd&amp;u=UUU1310</p>`],
    ["点开头的属性名", "html", `<a .href="/dl.php?d='x'&amp;k=KKK1311abcd&amp;u=UUU1312">x</a>`],
    [
      "模板字符串",
      "html",
      "<script>var u = `https://h/dl.php?d=it's&k=KKK1313abcd&u=UUU1314`;</script>",
    ],
  ])("%s", (_name, format, raw) => {
    const out = format === "json" ? sanitizeJsonText(raw) : sanitizeHtml(raw);
    expect(out).not.toMatch(/KKK13|UUU13/);
    expect(scanTextForLeaks(format === "json" ? "api.json" : "page.html", out)).toEqual([]);
  });

  it("JSON 地址字段清掉以后还是合法的 JSON", () => {
    const out = sanitizeJsonText(
      JSON.stringify({ u: "https://h/dl.php?k=KKK1315abcd&u=UUU1316", n: 1 }),
    );
    expect(JSON.parse(out)).toEqual({ u: "https://h/dl.php?REMOVED", n: 1 });
  });

  it("页面地址：只有第一个参数名是 ?k 才算（id 之后的 %3Fk 是公开参数）", () => {
    expect(sanitizeUrl("https://h.example/dl.php?id=1&%3Fk=public")).toContain("id=1");
  });
});

// 第十轮评审（Claude）：PHP 会去掉参数名前面的空格、把 k[] 读成 k
it.each([
  ["%20k=", "/dl.php?%20k=KKK1401abcd&u=UUU1402"],
  ["+k=", "/dl.php?d=1&+k=KKK1403abcd&u=UUU1404"],
  ["k[]=", "/dl.php?k[]=KKK1405abcd&u=UUU1406"],
])("DirectLink：%s 也算 k", (_name, path) => {
  const out = sanitizeHtml(`<a href="${path}">x</a>`);
  expect(out).not.toMatch(/KKK14|UUU14/);
  expect(sanitizeUrl(`https://h.example${path}`)).not.toMatch(/KKK14|UUU14/);
});

// 第十一轮评审：按包着地址的引号找收尾。DirectLink 后面的字段、别的链接留着（照常按参数名脱敏）；引号里的空格、尖括号、
// 续行不是地址的结尾；嵌套编码的 %20k、k[]、&#61;；没有 DirectLink 时别的链接不动
describe("DirectLink：按包着它的引号找收尾", () => {
  const cfg = `var cfg = { dl: "https://h/dl.php?k=KKK1501abcd&u=UUU1502", token: "TOK1503abcdef" };`;
  it.each([
    ["独立的 .js", "js", cfg],
    ["内联 <script>", "html", `<script>${cfg}</script>`],
  ])("后面紧跟的 token 字段照常清掉：%s", (_name, format, raw) => {
    const out = sanitizeContent(raw, format as "js" | "html");
    expect(out).not.toMatch(/KKK1501|UUU1502|TOK1503/);
    expect(out).toContain(`dl: "https://h/dl.php?REMOVED", token: "REMOVED"`);
  });

  it.each([
    ["引号里 k 前面有空格", `<a href="/dl.php?n=a b&amp;k=KKK1504abcd&amp;u=UUU1505">x</a>`],
    ["引号里 k 前面有尖括号", `<a href="/dl.php?n=a<b>&amp;k=KKK1506abcd&amp;u=UUU1507">x</a>`],
    ["k 后面的值里有空格", `<a href="/dl.php?k=KKK1508abcd&amp;n=a b&amp;u=UUU1509">x</a>`],
    [
      "JS 字符串续行",
      '<script>var u = "https://h/dl.php?d=1\\\n&k=KKK1510abcd&u=UUU1511";</script>',
    ],
    [
      "嵌套编码的 %20k",
      `<a href="/go.php?to=${encodeURIComponent("https://h/dl.php?%20k=KKK1512abcd&u=UUU1513")}">x</a>`,
    ],
    [
      "嵌套编码的 k[]",
      `<a href="/go.php?to=${encodeURIComponent("https://h/dl.php?k[]=KKK1514abcd&u=UUU1515")}">x</a>`,
    ],
    ["括号只编码一侧", `<a href="/dl.php?k%5B]=KKK1516abcd&amp;u=UUU1517">x</a>`],
    ["等号写成 &#61;", `<a href="/dl.php?k&#61;KKK1518abcd&amp;u=UUU1519">x</a>`],
  ])("%s", (_name, raw) => {
    const out = sanitizeHtml(raw);
    expect(out).not.toMatch(/KKK15|UUU15/);
    expect(scanTextForLeaks("page.html", out)).toEqual([]);
  });

  it("JSON 地址里 k 前面的值有空格（解出来的值）", () => {
    const out = sanitizeJsonText(
      JSON.stringify({ u: "https://h/dl.php?n=a b&k=KKK1520abcd&u=UUU1521", n: 1 }),
    );
    expect(out).not.toMatch(/KKK1520|UUU1521/);
    expect(JSON.parse(out)).toEqual({ u: "https://h/dl.php?REMOVED", n: 1 });
  });

  it("值全是标点也整段清掉", () => {
    const out = sanitizeJsonText(JSON.stringify({ u: "https://h/dl.php?k=;,)]}PUNCT", n: 1 }));
    expect(out).not.toContain("PUNCT");
    expect(JSON.parse(out)).toEqual({ u: "https://h/dl.php?REMOVED", n: 1 });
  });

  it("没有 DirectLink 时别的链接不动（紧凑的 JS 数组、片段里的 k）", () => {
    const arr = `var a = ["/dl.php?id=1","/search.php?k=public"];`;
    expect(sanitizeHtml(arr)).toBe(arr);
    const frag = `<a href="/dl.php?id=1#k=public">x</a>`;
    expect(sanitizeHtml(frag)).toBe(frag);
  });
});

// 跳转参数里嵌着编码的 DirectLink：属性的引号与标签留着
it("DirectLink：跳转参数里嵌着编码的 DirectLink，属性结构留着", () => {
  const raw = `<a href="/go.php?to=${encodeURIComponent("https://h/dl.php?k=KKK1601abcd&u=UUU1602")}" class="x">y</a>`;
  const out = sanitizeHtml(raw);
  expect(out).not.toMatch(/KKK1601|UUU1602/);
  expect(out).toMatch(/dl\.php%3FREMOVED" class="x">y<\/a>$/);
});

// 第十一轮评审（Claude）：凭据名紧跟在 DirectLink 后面也清掉；参数名前的原样空白、k[0]；页面地址里嵌着没编码的 DirectLink
describe("DirectLink：凭据名紧跟在后面、空白与下标、嵌套的页面地址", () => {
  it.each([
    [
      "JSON 风格的脚本对象",
      `<script>var c = {"url":"/dl.php?k=KKK1701abcd","passkey": "PK1702abcdefghijklmnop"};</script>`,
    ],
    [
      "属性后面紧跟 title",
      `<a href="/dl.php?k=KKK1703abcd"title="Passkey: PK1704abcdefghijklmnop">x</a>`,
    ],
    [
      "分号后的赋值",
      `<script>var u="/dl.php?k=KKK1705abcd";passkey = "PK1706abcdefghijklmnop"</script>`,
    ],
    ["截断的 JSON", `{"url":"/dl.php?k=KKK1707abcd","passkey": "PK1708abcdefghijklmnop"`],
  ])("%s", (_name, raw) => {
    const out = sanitizeHtml(raw);
    expect(out).not.toMatch(/KKK17|PK17/);
    expect(scanTextForLeaks("page.html", out)).toEqual([]);
  });

  it.each([
    ["&amp; 后面有空格", `<a href="/dl.php?d=1&amp; k=KKK1709abcd&amp;u=UUU1710">x</a>`],
    ["k[0]=", `<a href="/dl.php?k[0]=KKK1711abcd&amp;u=UUU1712">x</a>`],
  ])("%s", (_name, raw) => {
    expect(sanitizeHtml(raw)).not.toMatch(/KKK17|UUU17/);
  });

  it("页面地址里嵌着没编码的 DirectLink", () => {
    const out = sanitizeUrl(
      "https://h.example/go.php?url=https://h/dl.php?k=KKK1713abcd&d=DDD1714&u=UUU1715",
    );
    expect(out).not.toMatch(/KKK17|DDD17|UUU17/);
    expect(out).toContain("go.php?url=https://h/dl.php?REMOVED");
  });
});

// 第十二轮评审（Codex）：认错包着地址的引号、括号；实体大小写；页面地址照常清用户名、密码与外层参数；说明文字里的链接；
// 转义的反斜杠；解出来的值末尾的引号；片段里的 k
describe("DirectLink：包着地址的东西与边界", () => {
  it.each([
    ["路径里有括号", `<a href="/a(b)/dl.php?k=KKK1801abcd&amp;d=DDD1802&amp;u=UUU1803">x</a>`],
    ["路径里有撇号", `<a href="/it's/dl.php?k=KKK1804abcd&amp;d=DDD1805&amp;u=UUU1806">x</a>`],
    [
      "两层序列化",
      JSON.stringify(JSON.stringify({ u: 'https://h/dl.php?n="q"&k=KKK1807abcd&d=DDD1808' })),
    ],
    [
      "引号离得很远",
      `<a href="${"/p".repeat(2100)}/dl.php?k=KKK1809abcd&amp;${"x=1&amp;".repeat(300)}d=DDD1810">x</a>`,
    ],
    ["大写的 &#X26;", `<a href="/dl.php?d=1&#X26;k=KKK1811abcd&#X26;u=UUU1812">x</a>`],
  ])("%s", (_name, raw) => {
    const out = sanitizeHtml(raw);
    expect(out).not.toMatch(/KKK18|DDD18|UUU18/);
  });

  it("页面地址：命中 DirectLink 也照常清用户名、密码，主机不动", () => {
    const out = sanitizeUrl(
      "https://user:secretpw@192.0.2.34/go.php?url=https://h/dl.php?k=KKK1813abcd&d=DDD1814",
    );
    expect(out).not.toMatch(/user|secretpw|KKK1813|DDD1814/);
    expect(out.startsWith("https://192.0.2.34/go.php?")).toBe(true);
  });

  it("编码的里层地址：外层的参数留着", () => {
    const inner = encodeURIComponent("https://h/dl.php?k=KKK1815abcd&u=UUU1816");
    const out = sanitizeHtml(`<a href="/go.php?to=${inner}&amp;lang=zh&amp;page=2">x</a>`);
    expect(out).not.toMatch(/KKK1815|UUU1816/);
    expect(out).toContain("&amp;lang=zh&amp;page=2");
  });

  it("JSON 说明文字里的链接：不带 k 的 dl.php 与后面的链接、文字都留着", () => {
    const text = "下载 /dl.php?id=7 搜索 https://h/search.php?q=a 说明";
    expect(JSON.parse(sanitizeJsonText(JSON.stringify({ note: text })))).toEqual({ note: text });
  });

  it("JS 字符串以转义的反斜杠结尾：收尾认得对，后面的脚本留着", () => {
    const js = String.raw`var a = "https://h/dl.php?k=KKK1817abcd\\"; var b = "keep";`;
    const out = sanitizeContent(js, "js");
    expect(out).not.toContain("KKK1817");
    expect(out).toContain(String.raw`var a = "https://h/dl.php?REMOVED"; var b = "keep";`);
  });

  it("解出来的值末尾的引号也是值的一部分", () => {
    const out = sanitizeJsonText(JSON.stringify({ u: `https://h/dl.php?k=QQQ1818'"` }));
    expect(JSON.parse(out)).toEqual({ u: "https://h/dl.php?REMOVED" });
  });

  it("不带 k 的 dl.php 片段里的参数不报", () => {
    const raw = `<a href="/dl.php?id=42#view&amp;k=keyboardview">x</a>`;
    expect(sanitizeHtml(raw)).toBe(raw);
    expect(scanTextForLeaks("page.html", raw)).toEqual([]);
  });
});

// 第十二轮评审（Claude）：位数很多的实体、实体收尾前的反斜杠、片段后面的另一个 DirectLink、引号里空白后面的凭据名、
// 标签值连着参数名、编码的里层地址不越过空白
describe("DirectLink：片段、空白后面的名字与实体", () => {
  it.each([
    ["8 位数字的 &#38;", `<a href="/dl.php?d=1&#00000038;k=KKK1901abcd&amp;u=UUU1902">x</a>`],
    ["8 位数字的 &#61;", `<a href="/dl.php?k&#00000061;KKK1903abcd&amp;u=UUU1904">x</a>`],
    [
      "&quot; 收尾前有反斜杠",
      `<div data-x="&quot;https://h/dl.php?k=KKK1905abcd&n=\\&quot;&u=UUU1906&quot;">x</div>`,
    ],
    [
      "同一对引号里前一个 dl.php 带片段",
      `<a title="/dl.php?id=1#a and https://h/dl.php?k=KKK1907abcd+/=&u=UUU1908">x</a>`,
    ],
    [
      "前一个 DirectLink 的片段后面还有一个",
      `<a title="https://h/dl.php?k=KKK1909abcd#x https://h/dl.php?k=KKK1910abcd&u=UUU1911">x</a>`,
    ],
  ])("%s", (_name, raw) => {
    const out = sanitizeHtml(raw);
    expect(out).not.toMatch(/KKK19|UUU19/);
    expect(scanTextForLeaks("page.html", out)).toEqual([]);
  });

  it("引号里空白后面的 c_secure_pass 名字留着，值照常清掉", () => {
    const raw = `<p>说明'https://h/dl.php?k=KKK1912abcd 另 c_secure_pass='CSP1913abcdef; path=/'</p>`;
    const out = sanitizeHtml(raw);
    expect(out).not.toMatch(/KKK1912|CSP1913/);
    expect(out).toContain("dl.php?REMOVED 另 c_secure_pass=REMOVED; path=/'</p>");
  });

  it("引号里空白后面还有参数时清到最后一个参数，后面的说明留着", () => {
    const raw = `<a title="/dl.php?k=KKK1914abcd x&amp;u=UUU1915 说明文字">y</a>`;
    const out = sanitizeHtml(raw);
    expect(out).not.toMatch(/KKK1914|UUU1915/);
    expect(out).toContain(`dl.php?REMOVED 说明文字">y</a>`);
  });

  it("标签值连着别的参数名：两个值都清掉", () => {
    const out = sanitizeHtml(`<p>密钥：abcdefghijklmnop1234api_key=APK1916abcdef</p>`);
    expect(out).not.toMatch(/abcdefghijklmnop1234|APK1916/);
  });

  it("没有引号包着的编码里层地址：不越过空白去找外层的 &", () => {
    const inner = encodeURIComponent("https://h/dl.php?k=KKK1917abcd");
    const out = sanitizeHtml(`go.php?u=${inner} 后面的说明 c_secure_pass=CSP1918abcdef & 别的`);
    expect(out).not.toMatch(/KKK1917|CSP1918/);
    expect(out).toContain("dl.php%3FREMOVED 后面的说明 c_secure_pass=REMOVED");
  });

  it("片段里的 k 与片段后面不带 k 的内容都留着", () => {
    const raw = `<a href="/dl.php?k=KKK1919abcd#k=public&amp;n=1">x</a>`;
    expect(sanitizeHtml(raw)).toBe(`<a href="/dl.php?REMOVED#k=public&amp;n=1">x</a>`);
  });
});

// 第十三轮评审（Codex）：引号里最后一个参数前面有空格；编码的里层地址在外层路径里；JSON 里查询值带空格的地址；
// 紧凑脚本里 return"…"、+"…" 的引号；片段前面的空参数；CSS 的 url(…)；位数很多的实体问号
describe("DirectLink：空格后的末参数、紧凑脚本与括号", () => {
  it.each([
    ["&amp; 后面隔着空格的 k 是最后一个参数", `<a href="/dl.php?d=1&amp; k=KKK2101abcd">x</a>`],
    ["原样 & 后面隔着空格的 k", `<a title="/dl.php?d=1& k=KKK2102abcd">x</a>`],
    ["& 后面是 + 再隔着空格", `<a title="/dl.php?d=1&+ k=KKK2103abcd">x</a>`],
    ["问号后面直接是空格", `<a title="/dl.php? k=KKK2104abcd">x</a>`],
    [
      "编码的里层地址：%26 后面隔着空格",
      `<a href="/go.php?u=https%3A%2F%2Fh%2Fdl.php%3Fd%3D1%26 k%3DKKK2105abcd">x</a>`,
    ],
    ["问号写成 &#63;", `<a href="/dl.php&#63;k=KKK2106abcd&amp;u=UUU2107">x</a>`],
    ["问号写成 8 位数字的实体", `<a href="/dl.php&#00000063;k=KKK2108abcd">x</a>`],
  ])("%s", (_name, raw) => {
    const out = sanitizeHtml(raw);
    expect(out).not.toMatch(/KKK21|UUU21/);
    expect(scanTextForLeaks("page.html", out)).toEqual([]);
  });

  it("编码的里层地址在外层的路径里：后面原样的 & 还是里层的参数", () => {
    const out = sanitizeUrl(
      "https://x.example/r/https%3A%2F%2Fh%2Fdl.php%3Fk%3DKKK2109abcd&d=DDD2110&u=UUU2111",
    );
    expect(out).not.toMatch(/KKK2109|DDD2110|UUU2111/);
  });

  it("JSON 里的地址查询值带几个空格：后面的参数照样清掉", () => {
    const out = sanitizeJsonText(
      JSON.stringify({ u: "https://h/dl.php?k=KKK2112abcd&q=hello big world&u=UUU2113", n: 1 }),
    );
    expect(out).not.toMatch(/KKK2112|UUU2113/);
    expect(JSON.parse(out)).toEqual({ u: "https://h/dl.php?REMOVED", n: 1 });
  });

  it("JSON 里以地址开头的说明：地址后面不带分隔符的说明文字留着", () => {
    const out = sanitizeJsonText(JSON.stringify({ u: "https://h/dl.php?k=KKK2114abcd 下载说明" }));
    expect(JSON.parse(out)).toEqual({ u: "https://h/dl.php?REMOVED 下载说明" });
  });

  it.each([
    [
      "两个 return 字符串",
      `function a(){return"/dl.php?id=1"}function b(){return"/search.php?q=a&k=b"}`,
    ],
    ["拼接后面的字段", `var u=cfg.base+"/dl.php?id=1",p={};prefs.layout="grid";q="/s?a=1&k=2"`],
  ])("紧凑脚本里不带 k 的 dl.php 原样留着：%s", (_name, js) => {
    expect(sanitizeContent(js, "js")).toBe(js);
  });

  it("紧凑脚本里的 DirectLink 只清它自己的字符串", () => {
    const js = `x=function(){return"/dl.php?k=KKK2115abcd&n=1"};prefs.layout="grid";y=1`;
    expect(sanitizeContent(js, "js")).toBe(
      `x=function(){return"/dl.php?REMOVED"};prefs.layout="grid";y=1`,
    );
  });

  it("片段前面有空参数：片段里的 k 不算，页面地址留着", () => {
    const page = "https://example.test/dl.php?id=1&#&k=public";
    expect(sanitizeUrl(page)).toBe(page);
  });

  it.each([
    [
      "CSS 的 url(…)",
      `<style>.a{background:url(/dl.php?k=KKK2116abcd);color:red}</style>`,
      `url(/dl.php?REMOVED);color:red}`,
    ],
    [
      "Markdown 链接",
      `[下载](https://h/dl.php?k=KKK2117abcd&u=UUU2118) 说明`,
      `(https://h/dl.php?REMOVED) 说明`,
    ],
    [
      "查询值里有配对的括号",
      `(https://h/dl.php?k=KKK2119abcd&n=a(1)&u=UUU2120) 后面`,
      `dl.php?REMOVED) 后面`,
    ],
  ])("括号包着的地址清到配对的右括号：%s", (_name, raw, kept) => {
    const out = sanitizeHtml(raw);
    expect(out).not.toMatch(/KKK21|UUU21/);
    expect(out).toContain(kept);
  });

  it("路径里的括号不算包着地址的", () => {
    const out = sanitizeHtml(`<a href="/a(b)/dl.php?k=KKK2121abcd&amp;u=UUU2122">x</a>`);
    expect(out).toBe(`<a href="/a(b)/dl.php?REMOVED">x</a>`);
  });
});

// 第十三轮评审（Claude）：分隔符后面紧跟换行；正文里 &amp; 后面隔着空格；编码的里层地址里原样嵌着 dl.php；
// 收尾前面是「名字=」、值在引号外面；编码字符后面的相对 dl.php
describe("DirectLink：换行、正文空格、嵌套与引号外的值", () => {
  it.each([
    [
      "属性里 &amp; 后面换行缩进",
      `<a href="https://h/dl.php?d=DDD2301&amp;u=UUU2302&amp;\n    k=KKK2303abcd">x</a>`,
    ],
    [
      "脚本字符串里 &amp; 后面隔着空格",
      `<script>var u="https://h/dl.php?d=DDD2304&amp; k=KKK2305abcd"</script>`,
    ],
    ["正文里 &amp; 后面隔着空格", `<p>复制 https://h/dl.php?d=DDD2306&amp; k=KKK2307abcd 使用</p>`],
    [
      "编码的里层地址里原样嵌着 dl.php",
      `go.php?u=https%3A%2F%2Fh%2Fdl.php%3Fr%3Dhttps://h/dl.php?d=DDD2308&amp;k=KKK2309abcd`,
    ],
    ["\\u0022 后面的相对 dl.php", `{"a":"\\u0022dl.php?k=KKK2310abcd&d=DDD2311\\u0022"}`],
    ["%3D 后面的相对 dl.php", `go.php?u%3Ddl.php%3Fk%3DKKK2312abcd%26d%3DDDD2313`],
  ])("%s", (_name, raw) => {
    const out = sanitizeHtml(raw);
    expect(out).not.toMatch(/KKK23|DDD23|UUU23/);
    expect(scanTextForLeaks("page.html", out)).toEqual([]);
  });

  it.each([
    ["c_secure_pass='值'", `'https://h/dl.php?k=KKK2314abcd&amp;c_secure_pass='CSP2315abcdef'`],
    [
      "空白后面的 &c_secure_pass='值'",
      `'https://h/dl.php?k=KKK2316abcd 另 &amp;c_secure_pass='CSP2317abcdef'`,
    ],
    [
      "token=&quot;值&quot;",
      `<div data-x="&quot;https://h/dl.php?k=KKK2318abcd&amp;token=&quot;TOK2319abcdef&quot;">x</div>`,
    ],
  ])("收尾前面是「名字=」，引号外面的值也清掉：%s", (_name, raw) => {
    expect(sanitizeHtml(raw)).not.toMatch(/KKK23|CSP23|TOK23/);
  });

  it("字符串拼接与属性收尾不受影响", () => {
    expect(sanitizeHtml(`u="/dl.php?k="+k+"&d=1";`)).toBe(`u="/dl.php?REMOVED"+k+"&d=1";`);
    expect(sanitizeHtml(`<a href="/dl.php?k=KKK2320abcd&n=">x</a><b title="y">z</b>`)).toBe(
      `<a href="/dl.php?REMOVED">x</a><b title="y">z</b>`,
    );
  });

  it("JSON 里说明文字中的地址：&amp; 后面隔着空格的 k 照样清掉，后面的说明留着", () => {
    const out = sanitizeJsonText(
      JSON.stringify({ u: "复制 https://h/dl.php?d=DDD2321&amp; k=KKK2322abcd 使用" }),
    );
    expect(JSON.parse(out)).toEqual({ u: "复制 https://h/dl.php?REMOVED 使用" });
  });
});

// 第十四轮评审（Codex）：路径里的撇号；值开头的换行；不带引号的地址后面紧跟别的属性；外层查询里的实体；
// 路径里已经配对的括号；值在引号外面但清不到；相对路径；编码的普通文件名
describe("DirectLink：撇号、换行、括号配对与实体", () => {
  it.each([
    [
      "路径里的撇号和查询值里的撇号不是一对",
      `<a href="https://h/users'/dl.php?n=it's&amp;k=KKK2501abcd&amp;u=UUU2502">x</a>`,
    ],
    ["值开头的换行", `<a href="https://h/dl.php?k=\nKKK2503abcd">x</a>`],
    [
      "外层查询里的 &#37;26",
      `<a href="/go.php?u=https%3A%2F%2Fh%2Fdl.php%3Fd%3DDDD2504&#37;26k%3DKKK2505abcd%26u%3DUUU2506">x</a>`,
    ],
    ["k 写成 &#107;", `<a href="/dl.php?d=1&amp;&#107;=KKK2507abcd">x</a>`],
    ["路径里已经配对的括号", `[a](/p)/dl.php?k=KKK2508abcd&amp;n=x)y&amp;u=UUU2509 后`],
  ])("%s", (_name, raw) => {
    const out = sanitizeHtml(raw);
    expect(out).not.toMatch(/KKK25|UUU25|DDD25/);
    expect(scanTextForLeaks("page.html", out)).toEqual([]);
  });

  it("页面地址与 JSON 里值开头的换行", () => {
    expect(sanitizeUrl("https://h/dl.php?k=\nKKK2510abcd")).toBe("https://h/dl.php?REMOVED");
    const out = sanitizeJsonText(JSON.stringify({ u: "https://h/dl.php?k=\nKKK2511abcd" }));
    expect(JSON.parse(out)).toEqual({ u: "https://h/dl.php?REMOVED" });
  });

  it("不带引号的地址后面紧跟别的属性：名字留着，值按名字清掉", () => {
    const out = sanitizeHtml(
      `<a href=https://h/dl.php?k=KKK2512abcd&amp; c_secure_pass= "CSP2513abcdef">x</a>`,
    );
    expect(out).not.toMatch(/KKK2512|CSP2513/);
    expect(out).toContain("c_secure_pass=");
  });

  it("「名字=」后面的值带空格：名字留着，值按名字清掉", () => {
    const out = sanitizeHtml(`'https://h/dl.php?k=KKK2514abcd&amp;c_secure_pass='CSP2515 abcdef'`);
    expect(out).not.toMatch(/KKK2514|CSP2515/);
  });

  it("以等号结尾的地址后面是方法调用：脚本结构留着", () => {
    const js = `u="/dl.php?k=KKK2516abcd&lang=".concat("zh");`;
    expect(sanitizeContent(js, "js")).toBe(`u="/dl.php?REMOVED&lang=".concat("zh");`);
  });

  it("不带 k 的 dl.php：后面紧跟的别的属性里的 k 不动", () => {
    const raw = `<a href=/dl.php?id=1&amp; data-u="/s?q=1&amp;k=publicvalue">x</a>`;
    expect(sanitizeHtml(raw)).toBe(raw);
  });

  it("JSON 说明文字以不带 k 的 dl.php 开头：后面的别的链接留着", () => {
    const note = "/dl.php?id=1 说明 https://h/s?q=a&k=b";
    expect(JSON.parse(sanitizeJsonText(JSON.stringify({ u: note })))).toEqual({ u: note });
  });

  it.each([
    [
      "CSS",
      `<style>.a{background:url(assets/dl.php?k=KKK2517abcd);color:red}.b{x:1}</style>`,
      "url(assets/dl.php?REMOVED);color:red}.b{x:1}",
    ],
    [
      "紧凑脚本",
      `function a(){return"assets/dl.php?k=KKK2518abcd"}function b(){return"/s?q=a&k=b"}`,
      `return"assets/dl.php?REMOVED"}function b(){return"/s?q=a&k=b"}`,
    ],
  ])("相对路径的 dl.php：%s 的结构留着", (_name, raw, kept) => {
    const out = sanitizeHtml(raw);
    expect(out).not.toContain("KKK25");
    expect(out).toContain(kept);
  });

  it("编码的普通文件名（%78dl.php）不当成 DirectLink，也不报", () => {
    const raw = `<a href="/files/%78dl.php?id=1&amp;k=publicvalue">x</a>`;
    expect(sanitizeHtml(raw)).toBe(raw);
    expect(scanTextForLeaks("page.html", raw)).toEqual([]);
  });

  it("兜底检查遇到 dl.php 后面一串带前导零的实体不卡住（上一版 12 个就要 30 秒）", () => {
    const raw = `dl.php${"&#00000065;".repeat(40)} `.repeat(200);
    const t0 = performance.now();
    scanTextForLeaks("page.html", raw);
    expect(performance.now() - t0).toBeLessThan(500);
  });
});

// 第十四轮评审（Claude）：路径里的撇号、查询值里又有撇号；以等号结尾的字符串后面是方法调用、减号、属性；
// 嵌套的 dl.php 问号写成实体、前面是 %2F；截短后丢了外层引号；实体写的换行与 k；正文换行后的参数；长输入不平方
describe("DirectLink：撇号、等号结尾、嵌套与实体（第十四轮 Claude）", () => {
  it.each([
    ["属性", `<a href="/it'/dl.php?d=O'Brien&amp;k=KKK2701abcd&amp;u=UUU2702">x</a>`],
    ["脚本里转义的撇号", `var a='/it\\'/dl.php?d=O\\'B&k=KKK2703abcd';`],
    [
      "嵌套的 dl.php 问号写成 &#63;",
      `go.php?u=https%3A%2F%2Fh%2Fdl.php%3Fr%3Dhttps://h/dl.php&#63;d=D&amp;k[]=KKK2704abcd`,
    ],
    [
      "嵌套的 dl.php 前面是 %2F",
      `go.php?u=https%3A%2F%2Fh%2Fdl.php%3Fr%3D%2Fdl.php?d=D&amp;%20k=KKK2705abcd`,
    ],
    ["截短后还在外层引号里", `"(/dl.php?id=1)/dl.php?d=D &amp;k=KKK2706abcd"`],
    ["&#10; 夹在分隔符和 k 之间", `<a href="/dl.php?d=1&amp;&#10;k=KKK2707abcd">x</a>`],
    [
      "脚本里转义的 \\n 在 k 前面",
      `<script>var j="{\\"u\\":\\"/dl.php?d=1&\\nk=KKK2708abcd\\"}"</script>`,
    ],
    ["k= 后面换行再缩进", `<p>/dl.php?k=\n    KKK2709abcd</p>`],
    ["正文里换行后接 &amp;u=", `<p>/dl.php?k=KKK2710abcd\n&amp;u=UUU2711</p>`],
  ])("%s", (_name, raw) => {
    const out = sanitizeHtml(raw);
    expect(out).not.toMatch(/KKK27|UUU27/);
    expect(scanTextForLeaks("page.html", out)).toEqual([]);
  });

  it("JSON 里路径和查询值都有撇号", () => {
    const out = sanitizeJsonText(
      JSON.stringify({ u: "/users'/dl.php?d=O'B&k=KKK2712abcd&u=UUU2713" }),
    );
    expect(out).not.toMatch(/KKK2712|UUU2713/);
  });

  it.each([
    [
      ".concat(…)",
      `u="/dl.php?k=KKK2714abcd&n=".concat(a,"b")`,
      `u="/dl.php?REMOVED".concat(a,"b")`,
    ],
    [
      ".replace(…)",
      `u='/dl.php?k=KKK2715abcd&n='.replace(/a/,'b')`,
      `u='/dl.php?REMOVED'.replace(/a/,'b')`,
    ],
    ["减号", `u="/dl.php?k=KKK2716abcd&n="-1;b="c d"`, `u="/dl.php?REMOVED"-1;b="c d"`],
    [
      "紧跟的属性",
      `<a href="/dl.php?k=KKK2717abcd&n="title="x">y</a>`,
      `<a href="/dl.php?REMOVED"title="x">y</a>`,
    ],
  ])("以等号结尾的字符串后面是%s：结构留着", (_name, raw, expected) => {
    expect(sanitizeHtml(raw)).toBe(expected);
  });

  it("以等号结尾的字符串后面是 .length 再接 c_secure_pass：值照样清掉", () => {
    const out = sanitizeHtml(`x="/dl.php?k=KKK2718abcd&n=".length;c_secure_pass="CSP2719abcdef"`);
    expect(out).not.toMatch(/KKK2718|CSP2719/);
    expect(out).toContain(`x="/dl.php?REMOVED".length;c_secure_pass=`);
  });

  it("JSON 里以地址开头的说明：后面别的链接留着", () => {
    const out = sanitizeJsonText(
      JSON.stringify({
        u: "https://h/dl.php?k=KKK2720abcd 请复制 另见 https://o.example/x?a=1&b=2 结束",
      }),
    );
    expect(JSON.parse(out)).toEqual({
      u: "https://h/dl.php?REMOVED 请复制 另见 https://o.example/x?a=1&b=2 结束",
    });
  });

  it.each([
    ["(/dl.php?# 重复", "(/dl.php?#"],
    ["/dl.php?#&amp; 重复", "/dl.php?#&amp; "],
  ])("很长的怪输入不按平方增长：%s", (_name, unit) => {
    const raw = unit.repeat(Math.ceil(200_000 / unit.length));
    const t0 = performance.now();
    sanitizeHtml(raw);
    scanTextForLeaks("page.html", raw);
    sanitizeJsonText(JSON.stringify({ u: `https://h/${raw}` }));
    expect(performance.now() - t0).toBeLessThan(1500);
  });
});

// 第十五轮评审（Codex）：查询值里有 ?；正文里实体写的 k；等号后的值里还有参数；紧凑脚本的 in、CSS 的 @import；
// 引号外的值越过截断处；不带引号的属性后面的布尔属性；&AMP;；JSON 说明的下一行；片段后面同一对引号里的下一个
describe("DirectLink：查询值里的 ?、实体、in 与布尔属性（第十五轮 Codex）", () => {
  it.each([
    [
      "查询值里有 ? 和空格",
      `<a href="https://h/dl.php?k=KKK2901abcd&n=a b?c&d=DDD2902&u=UUU2903">x</a>`,
    ],
    ["正文里 &amp; 后面是实体写的 k", `<p>https://h/dl.php?d=1&amp; &#107;=KKK2904abcd</p>`],
    ["正文里等号后换行、值里还有参数", `<p>https://h/dl.php?k=\nKKK2905abcd&d=DDD2906</p>`],
    [
      "片段后面同一对引号里的下一个",
      `<a title="https://h/dl.php?id=1#x https://h/dl.php?d=DDD2907 x&k=KKK2908abcd">y</a>`,
    ],
  ])("%s", (_name, raw) => {
    const out = sanitizeHtml(raw);
    expect(out).not.toMatch(/KKK29|UUU29|DDD29/);
    expect(scanTextForLeaks("page.html", out)).toEqual([]);
  });

  it.each([
    ["紧凑脚本的 in", `function ok(m){return"/dl.php?id=1"in m||"/s?q=1&k=sort"in m}`],
    ["CSS 的 @import 后紧跟媒体类型", `@import'/dl.php?id=1'screen;.a{x:1}.b{y:"/s?q=1&k=sort"}`],
    ["外层的 &AMP;", `<a href="/go.php?u=%2Fdl.php%3Fid%3D7&AMP;k=sort">x</a>`],
  ])("不带 k 的 dl.php 原样留着：%s", (_name, raw) => {
    expect(sanitizeHtml(raw)).toBe(raw);
  });

  it("引号外的值越过片段时不往外清", () => {
    expect(sanitizeHtml(`x="/dl.php?k="in(o)?this.#x:"y"`)).toBe(
      `x="/dl.php?REMOVED"in(o)?this.#x:"y"`,
    );
  });

  it("不带引号的属性值后面的布尔属性留着", () => {
    expect(sanitizeHtml(`<a href=/dl.php?k= download>x</a><button disabled>b</button>`)).toBe(
      `<a href=/dl.php?REMOVED download>x</a><button disabled>b</button>`,
    );
  });

  it("双引号前面连着的地址字符里有 / 时照样算包着地址的（路径里不会有双引号）", () => {
    expect(sanitizeHtml(`x/return"https://h/dl.php?k=KKK2910abcd"}y`)).toBe(
      `x/return"https://h/dl.php?REMOVED"}y`,
    );
  });

  it("JSON 里地址后面另起一行的说明留着", () => {
    const out = sanitizeJsonText(
      JSON.stringify({ u: "https://h/dl.php?k=KKK2909abcd\n下载说明：保留本段" }),
    );
    expect(JSON.parse(out)).toEqual({ u: "https://h/dl.php?REMOVED\n下载说明：保留本段" });
  });
});

// 第十五轮评审（Claude）：撇号收尾后面隔几个字符又是「&名字=」；正文里 k= 后面换行再接参数；编码的括号；
// 引号里的说明文字后面没有收尾的地址；多字母参数名；不带分号的数字实体；不带引号的地址后面空格前的「名字=」
describe("DirectLink：撇号、编码括号、正文引号与无分号实体（第十五轮 Claude）", () => {
  it.each([
    [
      "撇号收尾后面是 ');&",
      `<a href="Players'/dl.php?n=Players');&amp;k=KKK3101abcd&amp;u=UUU3102">x</a>`,
    ],
    [
      "路径中间的撇号",
      `<a href="https://h/Ocean's.Eleven/dl.php?d=Players'&amp;k=KKK3103abcd&amp;u=UUU3104">x</a>`,
    ],
    [
      "正文里 k= 后面换行再接参数",
      `<p>https://h/dl.php?k=\nKKK3105abcd&amp;d=DDD3106&amp;u=UUU3107</p>`,
    ],
    ["正文里换行后的 k%5B%5D=", `<p>https://h/dl.php?d=1&amp;\nk%5B%5D=KKK3108abcd</p>`],
    ["正文里 &amp; 后面先是多字母参数", `<p>/dl.php?d=1&amp; kk=1&amp;k=KKK3109abcd</p>`],
    ["不带分号的数字实体 &#38k", `<a href="/dl.php?d=DDD3110&#38k=KKK3111abcd">x</a>`],
  ])("%s", (_name, raw) => {
    const out = sanitizeHtml(raw);
    expect(out).not.toMatch(/KKK31|UUU31|DDD31/);
    expect(scanTextForLeaks("page.html", out)).toEqual([]);
  });

  it("路径里有撇号：属性的收尾引号与后面的属性留着", () => {
    expect(
      sanitizeHtml(`<a href="/Ocean's/dl.php?k=KKK3112abcd&amp;u=UUU3113" alt='-'>x</a>`),
    ).toBe(`<a href="/Ocean's/dl.php?REMOVED" alt='-'>x</a>`);
  });

  it("字符串里的说明文字后面接地址：字符串的收尾引号和后面的脚本留着", () => {
    const js = `var a="复制 https://h/dl.php?k=KKK3114abcd";var b=1;`;
    expect(sanitizeContent(js, "js")).toBe(`var a="复制 https://h/dl.php?REMOVED";var b=1;`);
  });

  it("不带引号的地址：等号后面隔着空格的值，名字留着交给按名字的规则", () => {
    const out = sanitizeHtml(
      `<a href=https://h/dl.php?k=KKK3115abcd&amp;c_secure_pass= "CSP3116abcdef">x</a>`,
    );
    expect(out).not.toMatch(/KKK3115|CSP3116/);
    expect(out).toContain("dl.php?REMOVED&amp;c_secure_pass=");
  });
});

// 第十六轮评审（Codex）：页面地址里的换行；href 引号里的网址样式文字；正文里的 k[]= 与 \u006b=；
// 比较表达式、@import 后的 url()、正文接着清的串里的双引号；相对的帮助链接；&#chapter；等号两边有空格的属性
describe("DirectLink：页面地址换行、地址属性、空数组与片段（第十六轮 Codex）", () => {
  it("页面地址里换行后面的文字是同一个参数：一起清掉", () => {
    expect(sanitizeUrl("https://h/dl.php?k=KKK3301abcd\n下载说明：保留本段")).toBe(
      "https://h/dl.php?REMOVED",
    );
  });

  it.each([
    [
      "href 引号里的网址样式文字",
      `<a href="/dl.php?k=KKK3302abcd&n=see https://x&d=DDD3303">x</a>`,
    ],
    ["不带引号的 href 里的 &quot;", `<a href=/dl.php?k=KKK3304abcd&d=&quot;DDD3305&quot;>x</a>`],
    ["正文里的 \\u006b=", `<p>/dl.php?d=1&amp; \\u006b=KKK3306abcd</p>`],
  ])("%s", (_name, raw) => {
    const out = sanitizeHtml(raw);
    expect(out).not.toMatch(/KKK33|DDD33/);
    expect(scanTextForLeaks("page.html", out)).toEqual([]);
  });

  it("正文里空数组的 k[]=：查询串照样换掉", () => {
    expect(sanitizeHtml(`<p>/dl.php?d=DDD3308&amp;k[]=</p>`)).toBe(`<p>/dl.php?REMOVED</p>`);
  });

  it.each([
    ["比较表达式", `x=function(){return"/dl.php?id=1"===x?"/s?q=1&k=sort":b};var c=1;`],
    ["@import 后面的 url()", `@import'/dl.php?id=1'screen;.badge{background:url(x?a=1&k=sort)}`],
    ["title 里相对的帮助链接", `<a title="/dl.php?id=1 说明 help.php?x=1&k=sort">t</a>`],
    ["&#chapter 是片段", `<a href="/dl.php?id=1&#chapter&k=public">x</a>`],
  ])("不带 k 的 dl.php 原样留着：%s", (_name, raw) => {
    expect(sanitizeHtml(raw)).toBe(raw);
  });

  it("JSON 说明里相对的帮助链接留着", () => {
    const note = "/dl.php?id=1 说明 help.php?x=1&k=sort";
    expect(JSON.parse(sanitizeJsonText(JSON.stringify({ u: note })))).toEqual({ u: note });
  });

  it("正文接着清的串里的双引号是结尾：后面的脚本留着", () => {
    const js = `复制 /dl.php?k=KKK3309abcd&amp; kk=1";var z="/s?q=1&k=sort";`;
    const out = sanitizeContent(js, "js");
    expect(out).not.toContain("KKK3309");
    expect(out).toContain(`";var z="/s?q=1&k=sort";`);
  });

  it("等号两边有空格的不带引号的属性：后面的布尔属性留着", () => {
    expect(sanitizeHtml(`<a href = /dl.php?k= download>x</a>`)).toBe(
      `<a href = /dl.php?REMOVED download>x</a>`,
    );
  });
});

// 第十六轮评审（Claude）：引号里值被换行隔开；正文引号后面的实体参数与 \u0026；正文里 url= 开头；
// 紧凑脚本的 &&t==；值里的 www.；中文的「说明=」；引号里解码以后才不是 dl.php 的串、正文里很多引号不按平方增长
describe("DirectLink：换行隔开的值、正文引号后的参数与平方耗时（第十六轮 Claude）", () => {
  it.each([
    [
      "title 里值被换行隔开",
      `<a title="https://h/dl.php?d=D&amp;u=U&amp;k=AAAA3501\nBBBB3502">x</a>`,
    ],
    ["正文引号后面是实体写的 k", `<p>https://h/dl.php?n=&quot;x&quot;&amp;&#107;=KKK3503abcd</p>`],
    [
      "正文引号后面是 \\u0026k=",
      `<script>var a="复制 https://h/dl.php?n=\\"x\\"\\u0026k=KKK3504abcd\\u0026u=UUU3505";</script>`,
    ],
    ["正文里 url= 开头", `<p>url=https://h/dl.php?d=1&amp; k=KKK3506abcd</p>`],
    ["紧凑脚本的 &&t==", `return'/dl.php?k=KKK3507abcd&n=a b&d=DDD3508'+e+(e&&t==1)`],
    ["值里的 www.", `<a title="/dl.php?k=KKK3509abcd&n=a www.x.example&d=DDD3510">x</a>`],
  ])("%s", (_name, raw) => {
    const out = sanitizeHtml(raw);
    expect(out).not.toMatch(/KKK35|UUU35|DDD35|BBBB3502/);
    expect(scanTextForLeaks("page.html", out)).toEqual([]);
  });

  it("JSON 地址里值被换行隔开", () => {
    const out = sanitizeJsonText(
      JSON.stringify({ u: "https://h/dl.php?d=D&u=U&k=AAAA3511\nBBBB3512" }),
    );
    expect(JSON.parse(out)).toEqual({ u: "https://h/dl.php?REMOVED" });
  });

  it("不带 k 的 dl.php 后面是 &&k==：原样留着", () => {
    const js = `return'/dl.php?id='+e+(t&&k==1?1:0)}var z=1`;
    expect(sanitizeContent(js, "js")).toBe(js);
  });

  it("正文里分隔符后面的中文「说明=」不当成参数", () => {
    expect(sanitizeHtml(`<p>https://h/dl.php?k=KKK3513abcd&amp; 说明=公开文字 后面</p>`)).toBe(
      `<p>https://h/dl.php?REMOVED 说明=公开文字 后面</p>`,
    );
  });

  it.each([
    [
      "引号里解码以后才不是 dl.php 的串",
      (n: number) => `<a title="${"dl.php?a=1 &#120;".repeat(n / 17)}">x</a>`,
    ],
    ["正文里很多引号", (n: number) => `'dl.php?a=1"'`.repeat(n / 13)],
  ])("很长的怪输入不按平方增长：%s", (_name, build) => {
    const raw = build(200_000);
    const t0 = performance.now();
    sanitizeHtml(raw);
    scanTextForLeaks("page.html", raw);
    expect(performance.now() - t0).toBeLessThan(1500);
  });
});

// 第十七轮评审（两路）：引号后面参数超过 256 个字符；&equals;；c_secure_pass= 后面空格加引号；路径和查询值里都有双引号；
// 中文参数名后面还有 k；查询串里嵌着不带 k 的 dl.php；引号里一串中间的 dl.php；object data；值里的 faq.php?；
// title 里的「Link =」；末尾的 &amp;k=；单引号收尾后的 ===；ping 列表；脚本里叫 src 的变量；JSON 冒号旁的换行
describe("DirectLink：第十七轮（两路）", () => {
  it.each([
    [
      "引号后面参数超过 256 个字符",
      `<p>https://h/dl.php?n=&quot;${"x".repeat(300)}&amp;k=KKK3801abcd&amp;d=DDD3802</p>`,
    ],
    ["&equals;", `<p>https://h/dl.php?n=&quot;x&quot;&amp;k&equals;KKK3803abcd</p>`],
    ["路径和查询值里都有双引号", `<a href='/p"q/dl.php?n=a"b&k=KKK3804abcd&d=DDD3805'>x</a>`],
    [
      "路径和查询值里都有 &quot;",
      `<a href="/p&quot;q/dl.php?n=a&quot;b&amp;k=KKK3806abcd&amp;d=DDD3807">x</a>`,
    ],
    ["中文参数名后面还有 k", `<p>https://h/dl.php?d=DDD3808&amp; 说明=x&amp;k=KKK3809abcd</p>`],
    [
      "查询串里嵌着编码的 dl.php",
      `<td>https://hctres.x/dl.php?k=KKK3810abcd&amp;r=%2Fdl.php%3Fid%3D1&amp;d=DDD3811&amp;u=UUU3812</td>`,
    ],
    [
      "查询串里嵌着原样的 dl.php",
      `<p>https://h/dl.php?k=KKK3813abcd&r=/dl.php?id=1&d=DDD3814&u=UUU3815</p>`,
    ],
    [
      "引号里一串中间的 dl.php",
      `<a title="https://h/dl.php?d=DDD3816 &amp;k=KKK3817abcd&amp;r=/dl.php?x=1">x</a>`,
    ],
    ["object 的 data", `<object data="/dl.php?k=KKK3818abcd&n=a b.php?c=1&d=DDD3819"></object>`],
    ["值里的 faq.php?", `<a title="/dl.php?d=DDD3820&amp;r=x faq.php?&amp;k=KKK3821abcd">x</a>`],
    [
      "title 里的「Link =」",
      `<a title="Link = https://h/dl.php?d=DDD3822&amp; k=KKK3823abcd">x</a>`,
    ],
  ])("%s", (_name, raw) => {
    const out = sanitizeHtml(raw);
    expect(out).not.toMatch(/KKK38|DDD38|UUU38/);
    expect(scanTextForLeaks("page.html", out)).toEqual([]);
  });

  it("c_secure_pass= 后面隔着空格的引号值：值照样清掉", () => {
    const out = sanitizeHtml(
      `<p>https://h/dl.php?k=KKK3824abcd&amp; c_secure_pass= "CSP3825abcdef"</p>`,
    );
    expect(out).not.toMatch(/KKK3824|CSP3825/);
  });

  it("末尾的 &amp;k=：前面的参数照样清掉", () => {
    expect(sanitizeHtml(`<p>https://h/dl.php?d=DDD3826&amp;k=</p>`)).toBe(
      `<p>https://h/dl.php?REMOVED</p>`,
    );
  });

  it("JSON 地址里冒号旁边的换行：后面的部分一起清掉", () => {
    const out = sanitizeJsonText(
      JSON.stringify({ u: "https://h/dl.php?k=KKK3827abcd&d=DDD:\nX3828" }),
    );
    expect(JSON.parse(out)).toEqual({ u: "https://h/dl.php?REMOVED" });
  });

  it.each([
    ["单引号收尾后的 ===", `x=function(e){return'/dl.php?id=1'===e?1:0};var y="/s?q=1&k=sort";`],
    ["ping 是空白分开的地址列表", `<a ping="/dl.php?id=1 /s?q=1&k=sort" href="/a">x</a>`],
    ["脚本里叫 src 的变量", `var src = "/dl.php?id=1 公开说明 /s?q=1&k=sort";`],
  ])("不带 k 的 dl.php 原样留着：%s", (_name, raw) => {
    expect(sanitizeHtml(raw)).toBe(raw);
  });

  // 第十九轮起改了取舍：没有自己参数的链接不再截停（d=D https://help.example/p &k=K 的 k 是这个地址的），
  // 说明后面紧跟的公开 a&k=… 会一起清掉（多清，不漏）
  it("JSON 说明里没有查询串的帮助链接后面带 k 的参数：一起清掉", () => {
    const note = "/dl.php?id=1 说明 https://help.example/page 后面 a&k=sortvalue";
    expect(JSON.parse(sanitizeJsonText(JSON.stringify({ u: note })))).toEqual({
      u: "/dl.php?REMOVED",
    });
  });

  it("紧凑脚本里很多带括号的字符串不按平方增长", () => {
    const raw = `[${Array.from({ length: 12_000 }, (_, i) => `"(/dl.php?id=${i}"`).join(",")}]`;
    const t0 = performance.now();
    sanitizeHtml(raw);
    scanTextForLeaks("page.html", raw);
    expect(performance.now() - t0).toBeLessThan(1500);
  });
});

// 第十八轮评审（Codex）：不带 k 的 dl.php 删坏公开内容——三元运算符、提示字符串后面的脚本、CSS 与 Markdown 里嵌套的
// dl.php、title 里有自己查询串的第二个链接、正文里空格后的另一个站点链接、脚本里叫 data 的变量、前一个属性里的撇号、
// JSON 说明里空行后的标题
describe("DirectLink：不带 k 的 dl.php 不删公开内容（第十八轮 Codex）", () => {
  it.each([
    ["三元运算符", `go=url===base+"/dl.php?id=1"?"/browse?q=1&k=sort":"/home";var z=1;`],
    [
      "提示字符串后面的脚本",
      `alert("Download /dl.php?id=1");ui.add(1);ui.add(2);b.href="/s?q=1&k=title";`,
    ],
    [
      "CSS 里嵌套的 dl.php",
      `.card{background:url(/dl.php?id=1&return=/dl.php?id=2)}.y{background:url(/s?q=1&k=sort)}`,
    ],
    [
      "Markdown 里嵌套的 dl.php",
      `[下载](/dl.php?id=1&return=/dl.php?id=2) [帮助](/help?q=1&k=sort)`,
    ],
    [
      "title 里有自己查询串的第二个链接",
      `<a title="/dl.php?id=1 帮助 /browse?sort=1&k=x&return=/dl.php?id=2">t</a>`,
    ],
    [
      "正文里空格后的另一个站点链接",
      `<p>/dl.php?id=1&amp; https://help.example/x?sort=1&amp;k=y</p>`,
    ],
    [
      "脚本里叫 data 的变量",
      `<script>if(a<b){var data="/dl.php?id=1 帮助 /browse?q=1&k=sort";}</script>`,
    ],
    [
      "onclick 里叫 data 的变量",
      `<button onclick='var data="/dl.php?id=1 帮助 /browse?q=1&k=sort";go(data)'>b</button>`,
    ],
  ])("%s", (_name, raw) => {
    expect(sanitizeHtml(raw)).toBe(raw);
  });

  it("前一个属性里有撇号：后面的布尔属性留着", () => {
    expect(sanitizeHtml(`<a title="What's new" href=/dl.php?k= download>x</a>`)).toBe(
      `<a title="What's new" href=/dl.php?REMOVED download>x</a>`,
    );
  });

  it("JSON 说明里空行后的标题留着", () => {
    const out = sanitizeJsonText(
      JSON.stringify({ u: "https://h/dl.php?k=KKK3901abcd\n\n*FAQ* See help" }),
    );
    expect(JSON.parse(out)).toEqual({ u: "https://h/dl.php?REMOVED\n\n*FAQ* See help" });
  });

  it("JSON 说明里有自己查询串的第二个链接留着", () => {
    const note = "/dl.php?id=1 帮助 /browse?sort=1&k=x&return=/dl.php?id=2";
    expect(JSON.parse(sanitizeJsonText(JSON.stringify({ u: note })))).toEqual({ u: note });
  });
});

// 第十八轮评审（Claude）：实体写的参数名里指数回溯；属性值里有 < 时的标签判断；换行接着的 www.、htt\nps；没有参数的帮助链接
// 后面的 d；&amp;amp;c_secure_pass、c_secure_pass= &quot;值&quot;；引号里嵌着不带 k 的 dl.php 后面的外层参数；中文名字隔着空格
describe("DirectLink：指数回溯、换行接续与 c_secure（第十八轮 Claude）", () => {
  it.each([
    ["&#x2626 连续", (n: number) => `<p>/dl.php?id=1${"&#x2626".repeat(n)}</p>`],
    ["引号后面 &#x2626 连续", (n: number) => `<p>/dl.php?id=1"${"&#x2626".repeat(n)}</p>`],
    ["引号后面 &#38 连续", (n: number) => `<p>/dl.php?id=1"${"&#38".repeat(n)}</p>`],
  ])("实体写的参数名不指数回溯：%s", (_name, build) => {
    for (const n of [16, 40, 10_000]) {
      const raw = build(n);
      const t0 = performance.now();
      sanitizeHtml(raw);
      scanTextForLeaks("page.html", raw);
      expect(performance.now() - t0).toBeLessThan(1000);
    }
  });

  it.each([
    [
      "属性值里有 <",
      `<a title="a<b" href="https://h/dl.php?d=DDD4101 faq.php?x=1&amp;k=KKK4102abcd">x</a>`,
    ],
    [
      "换行接着的 www.",
      `<a title="https://h/dl.php?d=DDD4103\nwww.x.com?y=1&amp;k=KKK4104abcd">x</a>`,
    ],
    [
      "换行接着的 htt\\nps",
      `<a title="https://h/dl.php?k=KKK4105abcd&amp;r=htt\nps://x/?a=1&amp;d=DDD4106">x</a>`,
    ],
    [
      "没有参数的帮助链接后面的 d",
      `<a title="https://h/dl.php?k=KKK4107abcd https://help.example/page &amp;d=DDD4108">x</a>`,
    ],
    [
      "引号里嵌着不带 k 的 dl.php",
      `var s="https://h/dl.php?k=KKK4109abcd 说明&r=/dl.php?id=1&d=DDD4110";`,
    ],
    ["中文名字隔着空格", `<p>https://h/dl.php?d=DDD4111&amp; 名字=x &amp;k=KKK4112abcd</p>`],
  ])("%s", (_name, raw) => {
    const out = sanitizeHtml(raw);
    expect(out).not.toMatch(/KKK41|DDD41/);
    expect(scanTextForLeaks("page.html", out)).toEqual([]);
  });

  it.each([
    [
      "&amp;amp;c_secure_pass",
      `<p>https://h/dl.php?k=KKK4113abcd&amp;amp;c_secure_pass="CSP4114abcdef"</p>`,
    ],
    [
      "c_secure_pass= &quot;值&quot;",
      `<p>https://h/dl.php?k=KKK4115abcd&amp; c_secure_pass= &quot;CSP4116abcdef&quot;</p>`,
    ],
  ])("%s：值照样清掉", (_name, raw) => {
    expect(sanitizeHtml(raw)).not.toMatch(/KKK41|CSP41/);
  });

  it("JSON 地址里没有参数的帮助链接后面的 d 照样清掉", () => {
    const out = sanitizeJsonText(
      JSON.stringify({ u: "https://h/dl.php?k=KKK4117abcd https://help.example/p &d=DDD4118" }),
    );
    expect(out).not.toMatch(/KKK4117|DDD4118/);
  });
});

// 第十九轮评审（Codex）：c_secure 的实体引号值在导出时再脱敏一次；两行里的公开链接；帮助链接后面的「Terms & Conditions」；
// 说明里的 [Q&A](/dl.php?…)；超过 1024 个字符才配上的右括号；alert 后面的脚本；脚本里 a<b 之后的 data=
describe("DirectLink：再脱敏一次、两行链接与超长括号（第十九轮 Codex）", () => {
  it("c_secure 的实体引号值：脱敏两次后面的内容也留着", () => {
    const raw = `<code>c_secure_uid=&quot;12345&quot;</code><h2>FAQ</h2><p>Help</p>`;
    const once = sanitizeHtml(raw);
    expect(once).toBe(`<code>c_secure_uid=REMOVED</code><h2>FAQ</h2><p>Help</p>`);
    expect(sanitizeHtml(once)).toBe(once);
  });

  it("c_secure 的引号值不越过别的元素", () => {
    const raw = `<p>c_secure_pass=&quot;</p><h2>T</h2><p>&quot;</p>`;
    // 值里可以有 &（合法 Cookie 值），但 &quot; 这类引号实体是收尾，不当成值
    expect(sanitizeHtml(raw)).toBe(raw);
  });

  it.each([["两行里的公开链接", "/dl.php?id=1\n/browse?q=recent&k=title"]])(
    "JSON 说明里不带 k 的 dl.php 原样留着：%s",
    (_name, note) => {
      expect(JSON.parse(sanitizeJsonText(JSON.stringify({ u: note })))).toEqual({ u: note });
    },
  );

  it.each([
    [
      "帮助链接后面的 Terms & Conditions",
      "https://h/dl.php?k=KKK4401abcd 帮助 https://help.example/page Terms & Conditions",
      "https://h/dl.php?REMOVED 帮助 https://help.example/page Terms & Conditions",
    ],
    [
      "后面的 [Q&A](/dl.php?id=2)",
      "https://h/dl.php?k=KKK4402abcd [Q&A](/dl.php?id=2)",
      "https://h/dl.php?REMOVED [Q&A](/dl.php?id=2)",
    ],
  ])("JSON 说明里 DirectLink 后面的公开内容留着：%s", (_name, note, expected) => {
    expect(JSON.parse(sanitizeJsonText(JSON.stringify({ u: note })))).toEqual({ u: expected });
  });

  it.each([
    [
      "超过 1024 个字符才配上的右括号",
      `.first{background:url(/dl.php?id=1&x=${"a".repeat(1100)})}.second{background:url(/s?q=1&k=sort)}`,
    ],
    ["alert 后面的脚本", `alert("Download /dl.php?id=1");location.search+="&k=sort";`],
    [
      "脚本里 a<b 之后的 data=",
      `<script>if(a<b && ready) data="/dl.php?id=1 帮助 /browse?q=1&k=sort";</script>`,
    ],
  ])("不带 k 的 dl.php 原样留着：%s", (_name, raw) => {
    expect(sanitizeHtml(raw)).toBe(raw);
  });

  it("文字开头就是 </span> 时不卡住", () => {
    const raw = `</span><span style="color:# "https://h/dl.php?k=KKK4403abcd&d=1&u=2" 999">x</span>`;
    expect(sanitizeHtml(raw)).not.toContain("KKK4403");
  });

  it("引号里很长的制表符不卡住", () => {
    const raw = `"/dl.php?k=a b${"\t".repeat(100_000)} c"`;
    const t0 = performance.now();
    sanitizeHtml(raw);
    expect(performance.now() - t0).toBeLessThan(1000);
  });
});

// 第十九轮评审（Claude）：正文引号判断的 &AMP;、值里多个引号、很长的值；引号里空行和逗号旁的换行；脚本和属性里嵌的 HTML 的
// href；分隔符后面是网址样式的串；c_secure 的 &#039;；k 前面的帮助链接；隔着几串说明；不带引号的 href=/r?u=/dl.php
describe("DirectLink：第十九轮 Claude", () => {
  it.each([
    ["&AMP;", `<p>https://h/dl.php?n="x"&AMP;k=KKK4601abcd&AMP;d=DDD4602</p>`],
    ["值里两个引号", `<p>https://h/dl.php?k=KKK4603abcd"x"y&amp;d=DDD4604</p>`],
    ["值是 JSON", `<p>https://h/dl.php?j={"a":"b"}&amp;k=KKK4605abcd&amp;d=DDD4606</p>`],
    ["引号后面 600 个字符", `<p>https://h/dl.php?n="${"x".repeat(600)}"&amp;k=KKK4607abcd</p>`],
    [
      "title 里空行隔开的值",
      `<a title="https://h/dl.php?d=DDD4608&amp;k=KKK4609\n\nKKK4610">x</a>`,
    ],
    ["逗号旁的换行", `<a title="https://h/dl.php?k=KKK4611abcd&amp;d=DDD4612,\nDDD4613">x</a>`],
    [
      "脚本里拼的 HTML",
      `h='<a href=\\"https://h/dl.php?k=KKK4614abcd https://x/?a=1&d=DDD4615\\">';`,
    ],
    [
      "属性里嵌的 HTML",
      `<div data-html="&lt;a href=&quot;https://h/dl.php?k=KKK4616abcd https://x/?a=1&amp;d=DDD4617&quot;&gt;"></div>`,
    ],
    [
      "分隔符后面是网址样式的串",
      `<p>https://h/dl.php?k=KKK4618abcd&amp; www.x.com/?y=1&amp;d=DDD4619</p>`,
    ],
    [
      "k 前面的帮助链接",
      `<a title="https://h/dl.php?d=DDD4620 https://help.example/p &amp;k=KKK4621abcd">x</a>`,
    ],
    ["隔着几串说明", `<p>https://h/dl.php?k=KKK4622abcd&amp; 名字 说明 &amp;d=DDD4623</p>`],
  ])("%s", (_name, raw) => {
    const out = sanitizeHtml(raw);
    expect(out).not.toMatch(/KKK46|DDD46/);
    expect(scanTextForLeaks("page.html", out)).toEqual([]);
  });

  it.each([
    ["&#039;", `<code>c_secure_pass=&#039;CSP4624abcdef&#039;</code>`],
    ["&apos;", `<code>c_secure_pass=&apos;CSP4625abcdef&apos;</code>`],
    ["&#x22;", `<code>c_secure_pass=&#x22;CSP4626abcdef&#x22;</code>`],
  ])("c_secure 的值认 %s 引号", (_name, raw) => {
    expect(sanitizeHtml(raw)).toBe(`<code>c_secure_pass=REMOVED</code>`);
  });

  it("不带引号的 href=/r?u=/dl.php：后面的布尔属性留着", () => {
    expect(sanitizeHtml(`<a href=/r?u=/dl.php?k= download>x</a>`)).toBe(
      `<a href=/r?u=/dl.php?REMOVED download>x</a>`,
    );
  });
});

// 第二十轮评审（Codex）：紧凑脚本里相邻对象的字符串；空行隔开的两个公开链接；k 后面有自己查询串的帮助链接和说明里的示例参数；
// Base64 值的等号；文件名里有配对括号的长 Markdown 链接；c_secure 值里的 &；title 里的 &quot; 与 [class.active] 属性
describe("DirectLink：第二十轮 Codex", () => {
  it.each([
    ["紧凑脚本里相邻对象的字符串", `const items=[{t:"Download /dl.php?id=1"},{s:"&k=sort"}];`],
  ])("不带 k 的 dl.php 原样留着：%s", (_name, raw) => {
    expect(sanitizeHtml(raw)).toBe(raw);
  });

  it.each([
    ["空行隔开的 browse.php", "/dl.php?id=1\n\nbrowse.php?q=1&k=sort"],
    ["空行隔开的 www.", "/dl.php?id=1\n\nwww.x.com/?q=1&k=sort"],
  ])("JSON 说明里空行隔开的公开链接留着：%s", (_name, note) => {
    expect(JSON.parse(sanitizeJsonText(JSON.stringify({ u: note })))).toEqual({ u: note });
  });

  it.each([
    [
      "有自己查询串的帮助链接",
      `<p>https://h/dl.php?k=KKK4801abcd&amp; https://help.example/x?sort=1&amp;page=2</p>`,
      `https://help.example/x?sort=1&amp;page=2</p>`,
    ],
    [
      "说明里的示例参数",
      `<p>https://h/dl.php?k=KKK4802abcd&amp; Read the guide below for more &amp;sort=asc</p>`,
      `Read the guide below for more &amp;sort=asc</p>`,
    ],
  ])("DirectLink 后面的公开内容留着：%s", (_name, raw, kept) => {
    const out = sanitizeHtml(raw);
    expect(out).not.toMatch(/KKK48/);
    expect(out).toContain(kept);
  });

  it.each([
    ["Base64 值的等号", `<p>https://h/dl.php?n="YWJj=="&amp;k=KKK4803abcd&amp;d=DDD4804</p>`],
    [
      "title 里的 &quot;",
      `<a title="&quot;x" href="https://h/dl.php?k=KKK4805abcd https://x/?a=1&d=DDD4806">x</a>`,
    ],
    [
      "[class.active] 属性",
      `<a [class.active]="x" href="https://h/dl.php?k=KKK4807abcd https://x/?a=1&d=DDD4808">x</a>`,
    ],
  ])("%s", (_name, raw) => {
    const out = sanitizeHtml(raw);
    expect(out).not.toMatch(/KKK48|DDD48/);
    expect(scanTextForLeaks("page.html", out)).toEqual([]);
  });

  it("文件名里有配对括号的长 Markdown 链接：后面的链接留着", () => {
    const raw = `[x](/dl.php?id=1&f=a(b)${"c".repeat(1100)}) 后面 [y](/s?q=1&k=sort)`;
    expect(sanitizeHtml(raw)).toBe(raw);
  });

  it("c_secure 值里的 &：整个值清掉", () => {
    expect(sanitizeHtml(`Cookie: c_secure_pass=ab&CSP4809cd; x=1`)).toBe(
      `Cookie: c_secure_pass=REMOVED; x=1`,
    );
  });
});

// 第二十轮评审（Claude）：正文里等号后面引号包着的值（n="电影"、n="a?b"、&quot;电影&quot;、\"电影\"）；说明后面单独的分隔符再接
// DirectLink 的参数（说明 &amp; k=…）；c_secure 的转义引号、行内标签、引号里的空格和字符串拼接；正文里隔着说明的 k 由导出前检查报出来
describe("DirectLink：第二十轮 Claude", () => {
  const H = "https://hctres.leniter.org";
  it.each([
    ["值是中文", `<p>${H}/dl.php?n="电影"&amp;k=KKK4901abcd&amp;d=DDD4902</p>`],
    ["值里有问号", `<p>${H}/dl.php?n="a?b"&amp;k=KKK4903abcd&amp;d=DDD4904</p>`],
    ["值里有括号", `<p>${H}/dl.php?n="(x)"&amp;k=KKK4905abcd&amp;d=DDD4906</p>`],
    ["值里有撇号", `<p>${H}/dl.php?n="it's"&amp;k=KKK4907abcd&amp;d=DDD4908</p>`],
    ["值里有分号", `<p>${H}/dl.php?n="a;b"&amp;k=KKK4909abcd&amp;d=DDD4910</p>`],
    ["实体引号", `<p>${H}/dl.php?n=&quot;电影&quot;&amp;k=KKK4911abcd&amp;d=DDD4912</p>`],
    ["k 在前面", `<p>${H}/dl.php?k=KKK4913abcd&amp;n="电影"&amp;d=DDD4914&amp;u=UUU4915</p>`],
    ["表格", `<td>${H}/dl.php?k=KKK4916abcd&n="x(1)"&d=DDD4917&u=UUU4918</td>`],
    ["textarea", `<textarea>${H}/dl.php?k=KKK4919abcd&amp;n="电影"&amp;d=DDD4920</textarea>`],
    [
      '脚本注释里的 \\"',
      `<script>// ${H}/dl.php?k=KKK4921abcd&n=\\"电影\\"&d=DDD4922&u=UUU4923\nvar a=1;</script>`,
    ],
  ])("等号后面引号包着的值：%s", (_name, raw) => {
    const out = sanitizeHtml(raw);
    expect(out).not.toMatch(/KKK49|DDD49|UUU49/);
    expect(scanTextForLeaks("page.html", out)).toEqual([]);
  });

  it("JSON 说明里等号后面转义引号包着的值", () => {
    const raw = JSON.stringify({ note: `复制 ${H}/dl.php?k=KKK4924abcd&n="电影"&d=DDD4925 使用` });
    const out = sanitizeJsonText(raw);
    expect(out).not.toMatch(/KKK49|DDD49/);
    expect(JSON.parse(out).note).toMatch(/ 使用$/);
  });

  it.each([
    ["字符串收尾后面的脚本", `alert("Download /dl.php?id=");location.search+="&k=sort";`],
    ["字符串收尾后面的方法调用", `x="Download /dl.php?id=".concat("&k=sort");`],
    ["紧凑脚本里相邻对象的字符串", `const items=[{t:"Download /dl.php?id="},{s:"&k=sort"}];`],
    ["说明里的 Q & A", `<p>/dl.php?id=1 说明 Q &amp; A</p>`],
  ])("不带 k 的 dl.php 原样留着：%s", (_name, raw) => {
    expect(sanitizeHtml(raw)).toBe(raw);
  });

  it.each([
    ["title 里 d 在前", `<a title="${H}/dl.php?d=DDD4926 说明 &amp; k=KKK4927abcd">t</a>`],
    ["title 里 k 在前", `<a title="${H}/dl.php?k=KKK4928abcd 说明 &amp; d=DDD4929">t</a>`],
    ["正文里 d 在前", `<p>${H}/dl.php?d=DDD4930 说明 &amp; k=KKK4931abcd</p>`],
    ["正文里 k 在前", `<p>${H}/dl.php?k=KKK4932abcd 说明 &amp; d=DDD4933</p>`],
  ])("说明后面单独的分隔符再接 DirectLink 的参数：%s", (_name, raw) => {
    const out = sanitizeHtml(raw);
    expect(out).not.toMatch(/KKK49|DDD49/);
    expect(scanTextForLeaks("page.html", out)).toEqual([]);
  });

  it("JSON 里说明后面单独的分隔符再接 k", () => {
    const raw = JSON.stringify({ u: `${H}/dl.php?d=DDD4934 说明 & k=KKK4935abcd` });
    expect(sanitizeJsonText(raw)).not.toMatch(/KKK49|DDD49/);
  });

  it.each([
    [
      "转义的双引号",
      `document.cookie = "c_secure_pass=\\"CSP4936abcdef\\"; path=/";`,
      `document.cookie = "c_secure_pass=REMOVED; path=/";`,
    ],
    [
      "转义的单引号",
      `document.cookie = 'c_secure_pass=\\'CSP4937abcdef\\'; path=/';`,
      `document.cookie = 'c_secure_pass=REMOVED; path=/';`,
    ],
    [
      "行内标签",
      `<p>c_secure_pass=<b>CSP4938abcdef</b></p>`,
      `<p>c_secure_pass=<b>REMOVED</b></p>`,
    ],
    ["引号里的空格", `c_secure_pass=" CSP4939abcdef"`, `c_secure_pass=REMOVED`],
    ["实体引号里的空格", `c_secure_pass=&quot; CSP4940abcdef&quot;`, `c_secure_pass=REMOVED`],
    ["模板字符串拼接", "x=`c_secure_pass=`+'CSP4941abcdef';", "x=`c_secure_pass=`+'REMOVED';"],
    ["字符串拼接", `x="c_secure_uid="+"4942";`, `x="c_secure_uid="+"REMOVED";`],
  ])("c_secure 的值：%s", (_name, raw, expected) => {
    expect(sanitizeHtml(raw)).toBe(expected);
  });

  it("正文里隔着说明的 k：导出前检查报出来", () => {
    expect(
      scanTextForLeaks(
        "page.html",
        `<p>/dl.php?id=1 说明 &amp;sort=asc 搜索 &amp; k=abcdefgh4943</p>`,
      ),
    ).toHaveLength(1);
    expect(
      scanTextForLeaks("page.html", `<p>/dl.php?id=1</p><p>说明 &amp;k=abcdefgh4944</p>`),
    ).toEqual([]);
  });
});

// 第二十一轮评审（Codex）：脚本里另一个变量的字符串；Cookie 拼接脚本；地址里 c_secure_uid 后面的参数；往后看的位置弄乱共用的缓存；
// 隔着空行的说明；括号里实体引号包着的值；<br> 后面的文字；空行后面的标题；导出前检查跨空行、跨别的地址；[HD] 标题；值里的 &amp;
describe("DirectLink：第二十一轮 Codex", () => {
  it.each([
    ["脚本里另一个变量的字符串", `const label="Download /dl.php?id=1",sort="&k=sort";`],
    [
      "Cookie 拼接脚本",
      `document.cookie = "c_secure_pass=" + encodeURIComponent(value) + "; path=/";`,
    ],
    ["<br> 后面的文字", `<p>Empty value: c_secure_pass=<br>Instructions for setup</p>`],
    ["隔着空行的说明", `<pre>GET /dl.php?id=1\n\nSearch options: q=title &amp; k=sort</pre>`],
  ])("原样留着：%s", (_name, raw) => {
    expect(sanitizeHtml(raw)).toBe(raw);
  });

  it("JSON 说明里隔着空行的说明原样留着", () => {
    const note = "GET /dl.php?id=1\n\nSearch options: q=title & k=sort";
    expect(JSON.parse(sanitizeJsonText(JSON.stringify({ note }))).note).toBe(note);
  });

  it("地址里 c_secure_uid 后面的参数留着", () => {
    expect(sanitizeUrl("https://t.example/prefs?c_secure_uid=42&sort=title&page=2")).toBe(
      "https://t.example/prefs?c_secure_uid=REMOVED&sort=title&page=2",
    );
    expect(sanitizeHtml(`<a href="/prefs?c_secure_uid=42&amp;sort=title&amp;page=2">x</a>`)).toBe(
      `<a href="/prefs?c_secure_uid=REMOVED&amp;sort=title&amp;page=2">x</a>`,
    );
  });

  it("c_secure 值里的 &amp; 一起清掉", () => {
    expect(sanitizeHtml(`<p>c_secure_pass=ab&amp;CSP5001cd; x</p>`)).toBe(
      `<p>c_secure_pass=REMOVED; x</p>`,
    );
  });

  it("往后看过的位置不影响后面的地址", () => {
    const raw = `<p>First /dl.php?id=1 then /dl.php?k=REMOVED read the public manual today</p>`;
    expect(sanitizeHtml(raw)).toBe(
      `<p>First /dl.php?id=1 then /dl.php?REMOVED read the public manual today</p>`,
    );
  });

  it.each([
    [
      "CSS",
      `<style>.i{background:url(/dl.php?k=KKK5002abcd&n=&quot;x&quot;&d=DDD5003);color:red}</style>`,
      `<style>.i{background:url(/dl.php?REMOVED);color:red}</style>`,
    ],
    [
      "Markdown",
      `[Download](/dl.php?k=KKK5004abcd&n=&quot;x&quot;&d=DDD5005)[Help](/docs)`,
      `[Download](/dl.php?REMOVED)[Help](/docs)`,
    ],
    [
      "值里的右括号",
      `[x](/dl.php?k=KKK5006abcd&n="a)"&d=DDD5007) 后面`,
      `[x](/dl.php?REMOVED) 后面`,
    ],
  ])("括号里引号包着的值：%s", (_name, raw, expected) => {
    expect(sanitizeHtml(raw)).toBe(expected);
  });

  it("JSON 说明里空行后面的标题留着", () => {
    const u = "https://h/dl.php?k=KKK5008abcd\n\nSize: 12 MB";
    expect(JSON.parse(sanitizeJsonText(JSON.stringify({ u }))).u).toBe(
      "https://h/dl.php?REMOVED\n\nSize: 12 MB",
    );
  });

  it("[HD] 标题后面的参数清掉", () => {
    const out = sanitizeHtml(
      `<p>https://h/dl.php?k=KKK5009abcd&amp;n="[HD]Movie"&amp;d=DDD5010</p>`,
    );
    expect(out).not.toMatch(/KKK50|DDD50/);
    expect(scanTextForLeaks("page.html", out)).toEqual([]);
  });

  it("导出前检查不越过空行和别的地址", () => {
    expect(
      scanTextForLeaks(
        "faq.html",
        `<pre>/dl.php?id=1\n\nGET /search?q=books&amp;k=published</pre>`,
      ),
    ).toEqual([]);
    expect(
      scanTextForLeaks("faq.html", `<p>/dl.php?id=1 搜索 /search?q=books &amp; k=published</p>`),
    ).toEqual([]);
  });
});

// 第二十一轮评审（Claude）：引号值里的 []{}、嵌套 JSON 值；c_secure 值后面的 &amp;名字=、\u0022 \x22 和反引号引号、JSON 的 \/；
// %64、\u0064 写的 d；实体写的 k；分隔符贴在参数上；三元运算符和另一句里的字符串
describe("DirectLink：第二十一轮 Claude", () => {
  const H = "https://hctres.leniter.org";
  it.each([
    ["引号值里的方括号", `<p>${H}/dl.php?n="[x]"&amp;k=KKK5101abcd&amp;d=DDD5102</p>`],
    ["引号值里的花括号", `<p>${H}/dl.php?n="{x}"&amp;k=KKK5103abcd&amp;d=DDD5104</p>`],
    ["嵌套 JSON 值", `<p>${H}/dl.php?n={"a":{"b":1}}&amp;k=KKK5105abcd&amp;d=DDD5106</p>`],
    ["数组 JSON 值", `<p>${H}/dl.php?n=[{"a":1},{"b":2}]&amp;k=KKK5107abcd&amp;d=DDD5108</p>`],
    [
      "k 在前、值里有方括号",
      `<p>${H}/dl.php?k=KKK5109abcd&amp;n="[x]"&amp;d=DDD5110&amp;u=UUU5111</p>`,
    ],
    ["说明后面 %64 写的 d", `<p>${H}/dl.php?k=KKK5112abcd&amp; 说明 &amp;%64=DDD5113</p>`],
    [
      "帮助链接后面 %64 写的 d",
      `<p>${H}/dl.php?k=KKK5114abcd&amp; https://help.example/x?a=1&amp;%64=DDD5115</p>`,
    ],
    [
      "单独的分隔符后面 \\u0064 写的 d",
      `<p>${H}/dl.php?k=KKK5116abcd 说明 &amp; \\u0064=DDD5117</p>`,
    ],
    ["说明后面实体写的 k", `<p>${H}/dl.php?d=DDD5118 说明 &amp;&#107;=KKK5119abcd</p>`],
    ["分隔符贴在参数上", `<p>${H}/dl.php?k=KKK5120abcd 说明 &amp;d=DDD5121</p>`],
  ])("%s", (_name, raw) => {
    const out = sanitizeHtml(raw);
    expect(out).not.toMatch(/KKK51|DDD51|UUU51/);
    expect(scanTextForLeaks("page.html", out)).toEqual([]);
  });

  it.each([
    [
      "值后面的 &amp;torrent_pass=",
      `<p>c_secure_pass=V&amp;torrent_pass=TTT5122abcdefgh</p>`,
      `<p>c_secure_pass=REMOVED&amp;torrent_pass=REMOVED</p>`,
    ],
    [
      "\\u0022 引号",
      `"c_secure_pass=\\u0022CSP5123abcd\\u0022; path=/"`,
      `"c_secure_pass=REMOVED; path=/"`,
    ],
    ["\\x22 引号", `x='c_secure_pass=\\x22CSP5124abcd\\x22';`, `x='c_secure_pass=REMOVED';`],
    ["反引号", "说明 c_secure_pass=`CSP5125abcd` 结束", "说明 c_secure_pass=REMOVED 结束"],
    ["JSON 的 \\/", `"c_secure_uid=MTIz\\/CSP5126; x"`, `"c_secure_uid=REMOVED; x"`],
    [
      "行内标签里的实体引号",
      `<p>c_secure_pass=<b>&quot;CSP5127abcd&quot;</b></p>`,
      `<p>c_secure_pass=<b>&quot;REMOVED&quot;</b></p>`,
    ],
  ])("c_secure 的值：%s", (_name, raw, expected) => {
    expect(sanitizeHtml(raw)).toBe(expected);
  });

  it.each([
    ["三元运算符", `x="Download /dl.php?id="?a:"&amp;k=sort";`],
    ["另一句里的字符串", `a="Download /dl.php?id="+b;c="&amp;k=sort";`],
    ["数组里相邻的字符串", `f(["Download /dl.php?id=1","&k=sort"]);`],
    ["Cookie 拼接变量", `document.cookie = "c_secure_pass=" + pass + "; path=/";`],
  ])("不带 k 的内容原样留着：%s", (_name, raw) => {
    expect(sanitizeHtml(raw)).toBe(raw);
  });
});

// 第二十二轮评审（Codex）：紧凑脚本里下一个对象字符串中的 &k=；正文、JSON 说明里隔着空行的另一段；导出前检查不越过 &#63;；
// 以及按引号前面的标点判断「另一个字符串的开头」带来的漏清（值以 : , ; 结尾）
describe("DirectLink：第二十二轮 Codex", () => {
  it.each([
    ["下一个对象的字符串", `const menu=["Download /dl.php?id=1",{query:"view=list&k=sort"}];`],
    ["对象的键", `const m={"Download /dl.php?id=1":{query:"view=list&k=sort"}};`],
    ["隔着空行的另一段", `<pre>GET /dl.php?id=1\n\nSort: &amp;k=title</pre>`],
  ])("原样留着：%s", (_name, raw) => {
    expect(sanitizeHtml(raw)).toBe(raw);
  });

  it.each([
    ["GET 开头", "GET /dl.php?id=1\n\nSort: &k=title"],
    ["Download: 开头", "Download: /dl.php?id=1\n\nSort: &k=title"],
  ])("JSON 说明里隔着空行的另一段原样留着：%s", (_name, note) => {
    expect(JSON.parse(sanitizeJsonText(JSON.stringify({ note }))).note).toBe(note);
  });

  it("JSON 地址里隔着空行的 k 照样清掉", () => {
    const u = "https://h/dl.php?d=DDD5201\n\n&k=KKK5202abcd";
    expect(sanitizeJsonText(JSON.stringify({ u }))).not.toMatch(/KKK52|DDD52/);
  });

  it("导出前检查不越过别的地址的 &#63;", () => {
    const raw = `<p>下载 dl.php?id=42 搜索 /search&#63;q=1&amp;&#107;&#61;published</p>`;
    expect(scanTextForLeaks("faq.html", raw)).toEqual([]);
  });

  it.each([
    ["值以冒号结尾", `<p>https://h/dl.php?n="a:"&amp;k=KKK5203abcd&amp;d=DDD5204</p>`],
    ["值以逗号结尾", `<p>https://h/dl.php?n="a,"&amp;k=KKK5205abcd&amp;d=DDD5206</p>`],
    ["值像另一句", `<p>https://h/dl.php?n="a;b="&amp;k=KKK5207abcd&amp;d=DDD5208</p>`],
    ["k 后面的引号值", `<p>https://h/dl.php?k=KKK5209abcd"x:"&amp;d=DDD5210</p>`],
  ])("引号值后面的参数清掉：%s", (_name, raw) => {
    const out = sanitizeHtml(raw);
    expect(out).not.toMatch(/KKK52|DDD52/);
    expect(scanTextForLeaks("page.html", out)).toEqual([]);
  });

  it("c_secure 的值和说明在同一个行内标签里：只换值", () => {
    expect(sanitizeHtml(`<p>c_secure_pass=<b>CSP5211abcd 说明</b></p>`)).toBe(
      `<p>c_secure_pass=<b>REMOVED 说明</b></p>`,
    );
  });
});

// 第二十二轮评审（Claude）：引号值以 + : ( ; 结尾或以 ) ; + : 开头、值里有空格和反引号；c_secure 包在别的标签里、后面是 <br>；
// 说明后面紧贴着的分隔符；多套几层的 &amp;；括号里单引号包着的值；"c_secure_pass=",b="x"；紧凑函数里另一个 return 的字符串
describe("DirectLink：第二十二轮 Claude", () => {
  const H = "https://hctres.leniter.org";
  it.each([
    ["值是 C++", `<p>${H}/dl.php?n="C++"&amp;k=KKK5301abcd&amp;d=DDD5302&amp;u=UUU5303</p>`],
    [
      "k 在前、值以冒号结尾",
      `<p>${H}/dl.php?k=KKK5304abcd&amp;n="a:"&amp;d=DDD5305&amp;u=UUU5306</p>`,
    ],
    ["值里有空格", `<p>${H}/dl.php?n="电影 2024"&amp;k=KKK5307abcd&amp;d=DDD5308</p>`],
    ["值以右括号开头", `<p>${H}/dl.php?n=")x"&amp;k=KKK5309abcd&amp;d=DDD5310</p>`],
    ["值以分号开头", `<p>${H}/dl.php?n=";x"&amp;k=KKK5311abcd&amp;d=DDD5312</p>`],
    ["值以加号开头", `<p>${H}/dl.php?n="+1"&amp;k=KKK5313abcd&amp;d=DDD5314</p>`],
    ["值里有反引号", `<p>${H}/dl.php?n="a\`b"&amp;k=KKK5315abcd&amp;d=DDD5316</p>`],
    ["说明后面紧贴着分隔符", `<p>${H}/dl.php?k=KKK5317abcd 说明&amp;d=DDD5318</p>`],
    ["多套几层的 &amp;", `<p>${H}/dl.php?d=DDD5319 说明 &amp;amp;amp;k=KKK5320abcd</p>`],
    ["括号里单引号包着的值", `[x](${H}/dl.php?k=KKK5321abcd&n='a)'&d=DDD5322)`],
  ])("%s", (_name, raw) => {
    const out = sanitizeHtml(raw);
    expect(out).not.toMatch(/KKK53|DDD53|UUU53/);
    expect(scanTextForLeaks("page.html", out)).toEqual([]);
  });

  it("JSON 说明里值是 C++", () => {
    const note = `复制 ${H}/dl.php?n="C++"&k=KKK5323abcd&d=DDD5324 使用`;
    const out = JSON.parse(sanitizeJsonText(JSON.stringify({ note }))).note;
    expect(out).toBe(`复制 ${H}/dl.php?REMOVED 使用`);
  });

  it("括号里单引号没配上：还是按右括号收尾", () => {
    expect(sanitizeHtml(`.a{background:url(/dl.php?k=KKK5325abcd&n='x);color:red}`)).toBe(
      `.a{background:url(/dl.php?REMOVED);color:red}`,
    );
  });

  it.each([
    [
      "<a>",
      `<p>c_secure_pass=<a href="#">CSP5326abcd</a></p>`,
      `<p>c_secure_pass=<a href="#">REMOVED</a></p>`,
    ],
    [
      "<td>",
      `<tr><td>c_secure_pass=<td>CSP5327abcd</td></tr>`,
      `<tr><td>c_secure_pass=<td>REMOVED</td></tr>`,
    ],
    [
      "<label>",
      `<p>c_secure_pass=<label>CSP5328abcd</label></p>`,
      `<p>c_secure_pass=<label>REMOVED</label></p>`,
    ],
    [
      "后面是 <br>",
      `<p>c_secure_pass=<b>CSP5329abcd<br></b></p>`,
      `<p>c_secure_pass=<b>REMOVED<br></b></p>`,
    ],
  ])("c_secure 的值包在 %s 里", (_name, raw, expected) => {
    expect(sanitizeHtml(raw)).toBe(expected);
  });

  it.each([
    ["字符串收尾后面的另一个变量", `a="c_secure_pass=",b="x";`],
    [
      "紧凑函数里另一个 return 的字符串",
      `function f(a){if(a){return"Download /dl.php?id=1"}return"&amp;k=sort"}`,
    ],
    [
      "else 里的字符串",
      `function f(a){if(a){return"Download /dl.php?id=1"}else{return"&amp;k=sort"}}`,
    ],
    ["拼接后面的字符串", `x="Download /dl.php?id=" + y + "&k=sort";`],
  ])("原样留着：%s", (_name, raw) => {
    expect(sanitizeHtml(raw)).toBe(raw);
  });
});

// 第二十三轮评审（Codex）：字符串收尾后面的 === !== in；跨行模板、跨行属性、André's 这类外围文字；Markdown 里 '90s 和 O'Brien；
// 紧贴分隔符前面有自己 ? 的相对链接；单引号的紧凑脚本和 CSS content；c_secure 值以 + : 开头、空 Cookie 后面的按钮
describe("DirectLink：第二十三轮 Codex", () => {
  const menu = `const menu=["Download /dl.php?id=1",{query:"&k=sort"}];`;
  it.each([
    ["===", `const selected="Download /dl.php?id=1"===labels["&k=sort"];`],
    ["!== 和三元运算符", `const mode="Download /dl.php?id="!== label ? "&k=sort" : "";`],
    ["in 和三元运算符", `const q="Download /dl.php?id="in config ? "&k=sort" : "";`],
    [
      "跨行模板里的 ${}",
      'const menu=`items:\n${render(["Download /dl.php?id=1",{query:"&k=sort"}])}`;',
    ],
    ["前面有跨行的属性", `<div title="one\ntwo"></div><script>${menu}</script>`],
    ["前面有 André's", `<p>André's picks</p><script>${menu}</script>`],
    [
      "Markdown 里的 '90s 和 O'Brien",
      "[下载](/dl.php?id=1&era='90s)[作者](/search?name=O'Brien&k=title)",
    ],
    ["单引号的紧凑脚本", `const menu=['Download /dl.php?id=1',{query:'view=list&k=sort'}];`],
    [
      "CSS content",
      `.a:before{content:'Download /dl.php?id=1'}.b:before{content:'view=list&k=sort'}`,
    ],
    [
      "空 Cookie 后面的按钮",
      `<p>可选 Cookie：c_secure_pass=<button type="button">复制</button></p>`,
    ],
  ])("原样留着：%s", (_name, raw) => {
    expect(sanitizeHtml(raw)).toBe(raw);
  });

  it("JSON 说明里的 '90s 和 O'Brien", () => {
    const note = "Links: [下载](/dl.php?id=1&era='90s)\n\n[作者](/search?name=O'Brien&k=title)";
    expect(JSON.parse(sanitizeJsonText(JSON.stringify({ note }))).note).toBe(note);
  });

  it.each([
    [
      "相对链接",
      "<p>下载 /dl.php?k=KKK5401abcd search?view=list&d=desc</p>",
      "search?view=list&d=desc</p>",
    ],
    [
      "Markdown 链接",
      "<p>下载 /dl.php?k=KKK5402abcd [文档](search?view=list&d=desc)</p>",
      "[文档](search?view=list&d=desc)</p>",
    ],
  ])("DirectLink 后面有自己 ? 的%s留着", (_name, raw, kept) => {
    const out = sanitizeHtml(raw);
    expect(out).not.toMatch(/KKK54/);
    expect(out).toContain(kept);
  });

  it.each([
    ["+", `<p>c_secure_pass=+abcDEF5403=; x</p>`],
    [":", `<p>c_secure_pass=:abcDEF5404; x</p>`],
  ])("c_secure 的值以 %s 开头也清掉", (_name, raw) => {
    expect(sanitizeHtml(raw)).toBe(`<p>c_secure_pass=REMOVED; x</p>`);
  });
});

// 第二十三轮评审（Claude）：括号里单引号值藏着 ) 的串连在一起时两遍扫描是平方耗时；这一段已经有 k 时空行后面的 d 照样清
describe("DirectLink：第二十三轮 Claude", () => {
  it.each([
    ["正文", () => sanitizeHtml("(/dl.php?n='a)'&amp;".repeat(10_000))],
    [
      "JSON 地址",
      () =>
        sanitizeJsonText(JSON.stringify({ u: `https://h/x?${"(/dl.php?n='a)'&".repeat(12_500)}` })),
    ],
    ["页面地址", () => sanitizeUrl(`https://h/x?${"(/dl.php?n='a)'&".repeat(12_500)}`)],
  ])("括号里单引号值藏着 ) 的很多串不卡住：%s", (_name, run) => {
    const t0 = performance.now();
    run();
    expect(performance.now() - t0).toBeLessThan(1000);
  });

  it.each([["<pre>", `<pre>https://h/dl.php?k=KKK5501abcd\n\n说明 &amp;d=DDD5502</pre>`]])(
    "已经有 k 时空行后面的 d 照样清：%s",
    (_name, raw) => {
      expect(sanitizeHtml(raw)).not.toMatch(/KKK55|DDD55/);
    },
  );

  it("JSON 说明里已经有 k 时空行后面的 d 照样清", () => {
    const note = "复制 https://h/dl.php?k=KKK5503abcd\n\n说明 &d=DDD5504";
    expect(sanitizeJsonText(JSON.stringify({ note }))).not.toMatch(/KKK55|DDD55/);
  });
});

// 用户 2026-12-31 选「按值的样子取舍」：边界拿不准的地方（引号是不是字符串收尾、空行后面是不是另一段、散落的引号）看 k 的值，
// 16 个字符以上的长串当同一个地址一起清，k=sort、k=title 这类短词留着
describe("DirectLink：边界拿不准时按 k 的值取舍", () => {
  const H = "https://hctres.leniter.org";
  const L = "KKK5601abcdefghijklm";
  it.each([
    ["空行后面的说明里有问号", `<pre>${H}/dl.php?d=DDD5602\n\n说明? &amp;k=${L}</pre>`],
    ["title 里空行后面的长 k", `<a title="${H}/dl.php?d=DDD5603 说明?\n\n&amp;k=${L}">x</a>`],
    ["单引号 title 里的引号和空行", `<a title='${H}/dl.php?d=DDD5604 "x"\n\n&amp;k=${L}'>x</a>`],
    ["前面有散落的双引号", `<p>27" ${H}/dl.php?n=",x"&amp;k=${L}&amp;d=DDD5605</p>`],
    ["前面有散落的双引号、值里有引号", `<p>5" ${H}/dl.php?n=27"&amp;k=${L}</p>`],
    ["引号后面的长 k", `<p>He said "visit ${H}/dl.php?d=DDD5606"&amp;k=${L}</p>`],
    ["前面有散落的撇号", `<p>'90s ${H}/dl.php?n='x',&amp;k=${L}&amp;d=DDD5607</p>`],
  ])("长 k 一起清：%s", (_name, raw) => {
    const out = sanitizeHtml(raw);
    expect(out).not.toMatch(/KKK56|DDD56/);
    expect(scanTextForLeaks("page.html", out)).toEqual([]);
  });

  it("JSON 说明里空行后面的长 k 一起清", () => {
    const note = `${H}/dl.php?d=DDD5608\n\n说明? &k=${L}`;
    expect(sanitizeJsonText(JSON.stringify({ note }))).not.toMatch(/KKK56|DDD56/);
  });

  it.each([
    ["三元运算符", `x="Download /dl.php?id="?a:"&amp;k=sort";`],
    ["下一个对象的字符串", `const menu=["Download /dl.php?id=1",{query:"view=list&k=sort"}];`],
    ["空行后面的另一段", `<pre>GET /dl.php?id=1\n\nSort: &amp;k=title</pre>`],
    ["单引号的紧凑脚本", `const menu=['Download /dl.php?id=1',{query:'view=list&k=sort'}];`],
  ])("短 k 留着：%s", (_name, raw) => {
    expect(sanitizeHtml(raw)).toBe(raw);
  });

  it("导出前检查：dl.php 后面隔着问号、引号、空行的长 k 也报出来", () => {
    const raw = `<pre>/dl.php?id=1 "说明?"\n\n&amp;k=${L}</pre>`;
    expect(scanTextForLeaks("page.html", raw)).toHaveLength(1);
    expect(
      scanTextForLeaks("page.html", `<pre>/dl.php?id=1\n\nGET /s?q=1&amp;k=published</pre>`),
    ).toEqual([]);
  });
});

// 第二十四轮评审（两路）：只读复制框；<wbr> 断开的链接文字；引号里以 + 开头的 Cookie 值；值以 + 开头的长 k；长 k 后面单引号值
// 收尾以后的 d、u；Title?&d=；括号里嵌着第二个 dl.php；JSON 里第二个空行；字符串里只有一个双引号、反引号；onclick 属性；
// 三元运算符和 || 后面的 Cookie 名；最后一个参数的值包在引号里；k%5B%5D；&#63; 写的问号；JSON 说明里的相对链接；长 k 的各种写法；
// 标签跳过、括号两遍扫描的平方耗时
describe("DirectLink：第二十四轮", () => {
  const H = "https://tracker.example";
  const K = "SampleKey24680ACEGIKMOQ";
  const D = "SampleData4821";
  const U = "SampleUser7451";
  const C = "SampleCookie13579AB";
  const leaks = (out: string): boolean => [K, D, U, C].some((v) => out.includes(v));
  it.each([
    ["只读复制框", `<label>c_secure_pass=<textarea readonly>${C}</textarea></label>`],
    [
      "<wbr> 在 k 后面",
      `<p><a href="${H}/dl.php?k=${K}&amp;d=${D}">${H}/dl.php?k=${K}<wbr>&amp;d=${D}&amp;u=${U}</a></p>`,
    ],
    [
      "<wbr> 在 k 前面",
      `<p><a href="${H}/dl.php?k=${K}&amp;d=${D}">${H}/dl.php?d=${D}&amp;<wbr>k=${K}</a></p>`,
    ],
    ["引号里以 + 开头的 Cookie 值", `<pre>Cookie: c_secure_pass="+${C}"; theme=dark</pre>`],
    ["值以 + 开头的长 k", `<p>5' ${H}/dl.php?d=${D}&amp;k='+${K}'</p>`],
    ["长 k 后面值以 + 开头的 d", `<p>5' ${H}/dl.php?k=${K}&amp;d='+${D}'</p>`],
    [
      "长 k 后面单引号值收尾",
      `<p>${H}/dl.php?k=${K}&amp;n='Pilot',Part2&amp;d=${D}&amp;u=${U}</p>`,
    ],
    ["Title?&d=", `<p>${H}/dl.php?k=${K}&amp;n=Movie Title?&amp;d=${D}&amp;u=${U}</p>`],
    [
      "括号里嵌着第二个 dl.php",
      `[link](${H}/dl.php?k=${K}&n='a)'&next=/dl.php?id=7&d=${D}&u=${U})`,
    ],
    ["括号里值嵌着 dl.php", `[x](${H}/dl.php?k=${K}&amp;n='a/dl.php?b)'&amp;d=${D})`],
    ["最后一个参数的值包在引号里", `<pre>DirectLink: ${H}/dl.php?d=${D}&amp;k="${K}"</pre>`],
    ["最后一个参数是引号里的 d", `<pre>DirectLink: ${H}/dl.php?k=${K}&amp;d="${D}"</pre>`],
    ["实体引号里的最后一个参数", `<p>${H}/dl.php?d=${D}&amp;k=&quot;${K}&quot;</p>`],
    ["k%5B%5D", `<p>27" ${H}/dl.php?n=27"&amp;k%5B%5D=${K}&amp;d=${D}</p>`],
    ["&#63; 写的问号", `<pre>${H}/dl.php?d=${D}\n\n说明&#63; 示例 &amp;k=${K}</pre>`],
    ["长 k 写成 %2Bk", `<p>${H}/dl.php?n='x',&amp;%2Bk=${K}&amp;d=${D}</p>`],
    ["长 k 写成 \\u0020k", `<p>27" ${H}/dl.php?n=27"&amp;\\u0020k=${K}&amp;d=${D}</p>`],
  ])("%s", (_name, raw) => {
    const out = sanitizeHtml(raw);
    expect(leaks(out)).toBe(false);
    expect(scanTextForLeaks("page.html", out)).toEqual([]);
  });

  it("JSON 里两个空行之间隔着长 k", () => {
    const u = `${H}/dl.php?d=${D}\n\n说明 &k=${K}\n\n说明 &u=${U}`;
    expect(leaks(sanitizeJsonText(JSON.stringify({ u })))).toBe(false);
  });

  it("页面地址里编码的括号链接", () => {
    const inner = `[link](${H}/dl.php?k=${K}&n='a)'&next=/dl.php?id=7&d=${D}&u=${U})`;
    expect(leaks(sanitizeUrl(`${H}/detail?r=${encodeURIComponent(inner)}`))).toBe(false);
  });

  it.each([
    [
      "字符串里只有一个双引号",
      `const inch='"';const menu=["Download /dl.php?id=1",{query:"view=list&k=sort"}];`,
    ],
    [
      "反引号字符串里的双引号",
      'const inch=`"`;const menu=["Download /dl.php?id=1",{query:"view=list&k=sort"}];',
    ],
    [
      "双引号字符串里的撇号",
      `const suffix="'";const menu=['Download /dl.php?id=1',{query:'view=list&k=sort'}];`,
    ],
    [
      "onclick 里的脚本",
      `<button onclick='render(["Download /dl.php?id=1",{query:"view=list&k=sort"}])'>Menu</button>`,
    ],
    [
      "onclick 里实体写的引号",
      `<button onclick="render([&quot;Download /dl.php?id=1&quot;,{query:&quot;view=list&amp;k=sort&quot;}])">Menu</button>`,
    ],
    ["三元运算符后面的 Cookie 名", `const name=member?"c_secure_pass=":"guest";`],
    ["|| 前面的 Cookie 名", `const x="c_secure_pass="||defaultName;`],
  ])("原样留着：%s", (_name, raw) => {
    expect(sanitizeHtml(raw)).toBe(raw);
  });

  it("JSON 说明里的相对链接留着", () => {
    const note = "/dl.php?id=1 search?view=list&k=sort";
    expect(JSON.parse(sanitizeJsonText(JSON.stringify({ note }))).note).toBe(note);
  });

  it.each([
    [
      "属性里很多下载地址",
      () => sanitizeHtml(`<div data-options='[${'"Get /dl.php?id=1",'.repeat(10_000)}"x"]'></div>`),
    ],
    [
      "标签属性里很多单引号",
      () => sanitizeHtml(`<a title='${"' /dl.php?n=\"x\",'".repeat(11_000)}'>`),
    ],
    ["括号里很多单引号收尾", () => sanitizeHtml("(/dl.php?n='x',(".repeat(12_500))],
    ["页面地址里很多括号", () => sanitizeUrl(`https://h/x?${"(/dl.php?n='x',(".repeat(12_500)}`)],
  ])("不卡住：%s", (_name, run) => {
    const t0 = performance.now();
    run();
    expect(performance.now() - t0).toBeLessThan(1000);
  });
});

// 第二十五轮评审（Codex）：dl.php 和 ? 之间、&amp; 和 k 之间的 <wbr />；引号里以 &amp; 开头、以 : 开头带括号、以 + 开头带空格的
// Cookie 值；长 k 后面值里的 Who?Part2；收尾引号后面紧跟句号、k%5B%5D 的最后一个引号值；&#63; 写的问号；&equals;；单行模板里的
// ${…}；Cookie 字符串拼变量；括号里表示英寸的 %22、文件名里的 (dl.php)
describe("DirectLink：第二十五轮 Codex", () => {
  const H = "https://tracker.example";
  const K = "SampleKey24680ACEGIKMOQ";
  const D = "SampleData4821";
  const U = "SampleUser7451";
  const C = "SampleCookie13579AB";
  const leaks = (out: string): boolean => [K, D, U, C].some((v) => out.includes(v));
  it.each([
    [
      "dl.php 和 ? 之间的 <wbr>",
      `<a href="/dl.php?k=${K}&amp;d=${D}">/dl.php<wbr>?k=${K}&amp;d=${D}</a>`,
    ],
    ["k 后面的 <wbr />", `<p>DirectLink: ${H}/dl.php?k=${K}<wbr />&amp;d=${D}&amp;u=${U}</p>`],
    ["k 前面的 <wbr />", `<p>DirectLink: ${H}/dl.php?d=${D}&amp;<wbr />k=${K}</p>`],
    ["Cookie 值以 &amp; 开头", `<pre>Cookie: c_secure_pass="&amp;${C}"; path=/</pre>`],
    ["Cookie 值以 : 开头、带括号", `<pre>Cookie: c_secure_pass=":${C}(v2)"; path=/</pre>`],
    ["Cookie 值以 + 开头、后面有空格", `<pre>Cookie: c_secure_pass="+${C} "; theme=dark</pre>`],
    [
      "长 k 后面值里的 Who?Part2",
      `<p>${H}/dl.php?k=${K}&amp;n=Movie Who?Part2&amp;d=${D}&amp;u=${U}</p>`,
    ],
    ["收尾引号后面紧跟句号", `<pre>DirectLink: ${H}/dl.php?d=${D}&amp;k="${K}".</pre>`],
    ["k%5B%5D 的最后一个引号值", `<pre>${H}/dl.php?d=${D}&amp;k%5B%5D="${K}"</pre>`],
    ["&#63; 写的问号", `<p>${H}/dl.php&#63;k=${K}&amp;n='Pilot',Part2&amp;d=${D}&amp;u=${U}</p>`],
    ["&equals;", `<pre>${H}/dl.php?d=${D}\n\n说明? &amp;k&equals;${K}</pre>`],
  ])("%s", (_name, raw) => {
    const out = sanitizeHtml(raw);
    expect(leaks(out)).toBe(false);
    expect(scanTextForLeaks("page.html", out)).toEqual([]);
  });

  it.each([
    [
      "JSON",
      () =>
        sanitizeJsonText(
          JSON.stringify({ sample: `/dl.php?k=${K}&n=Movie Who?Part2&d=${D}&u=${U}` }),
        ),
    ],
    ["页面地址", () => sanitizeUrl(`${H}/dl.php?k=${K}&n=Movie Who?Part2&d=${D}&u=${U}`)],
  ])("长 k 后面值里的 Who?Part2：%s", (_name, run) => {
    expect(leaks(run())).toBe(false);
  });

  it("导出前检查认 &equals; 写的长 k", () => {
    expect(
      scanTextForLeaks("page.html", `<pre>/dl.php?d=1\n\n说明? &amp;k&equals;${K}</pre>`),
    ).toHaveLength(1);
  });

  it.each([
    [
      "单行模板里的 ${}",
      'const row = `entry: ${render(["Download /dl.php?id=1",{query:"view=list&k=sort"}])}`;',
    ],
    ["Cookie 字符串拼变量", `const line="c_secure_pass="+user.pass+"; path=/";`],
    [
      "CSS 里表示英寸的 %22",
      `.thumb{background:url(/dl.php?id=1&label=24%22),url(/image?size=1&k=sort)}`,
    ],
    ["Markdown 里表示英寸的 %22", `[LCD](/dl.php?id=1&label=24%22)[sort](/browse?x=1&k=sort)`],
    [
      "文件名里的 (dl.php)",
      `[source](/dl.php?id=1&name=copy(dl.php).txt)[sort](/browse?x=1&k=sort)`,
    ],
    [
      "文件名里的 (dl.php.txt)",
      `[source](/dl.php?id=1&name=copy(dl.php.txt))[sort](/browse?x=1&k=sort)`,
    ],
  ])("原样留着：%s", (_name, raw) => {
    expect(sanitizeHtml(raw)).toBe(raw);
  });
});

// 第二十五轮评审（Claude）：收尾引号后面紧跟中文标点、没有收尾引号、值里有空格的最后一个长 k；dl.<wbr>php；双引号值收尾后面紧跟
// ) ; 的长 k 地址；引号收尾后面不隔空白接着的长 k（含 &amp;equals;）；反引号字符串的收尾
describe("DirectLink：第二十五轮 Claude", () => {
  const H = "https://h";
  const K = "LongKey0123456789abcdefg";
  const D = "DDDD5678";
  const U = "UUUU5678";
  const leaks = (out: string): boolean => [K, D, U].some((v) => out.includes(v));
  it.each([
    ["收尾引号后面紧跟句号", `<pre>${H}/dl.php?d=${D}&amp;k="${K}"。</pre>`],
    ["收尾引号后面紧跟逗号", `<pre>${H}/dl.php?d=${D}&amp;k="${K}"，说明</pre>`],
    ["没有收尾引号", `<pre>${H}/dl.php?d=${D}&amp;k="${K}</pre>`],
    ["值里有空格", `<pre>${H}/dl.php?d=${D}&amp;k="${K} x"</pre>`],
    ["dl.<wbr>php", `<p>${H}/dl.<wbr>php?d=${D}&amp;k=${K}</p>`],
    [
      "双引号值收尾后面紧跟 )",
      `<p>${H}/dl.php?k=${K}&amp;n="Pilot")Part2&amp;d=${D}&amp;u=${U}</p>`,
    ],
    [
      "双引号值收尾后面紧跟 ;",
      `<p>${H}/dl.php?k=${K}&amp;n="Pilot";Part2&amp;d=${D}&amp;u=${U}</p>`,
    ],
    [
      "实体引号值收尾后面紧跟 ;",
      `<p>${H}/dl.php?k=${K}&amp;n=&quot;Pilot&quot;;Part2&amp;d=${D}&amp;u=${U}</p>`,
    ],
    [
      "引号收尾后面接着 &amp;equals; 的长 k",
      `<p>say "${H}/dl.php?d=${D}&amp;n=x",&amp;k&amp;equals;${K}&amp;u=${U}</p>`,
    ],
  ])("%s", (_name, raw) => {
    const out = sanitizeHtml(raw);
    expect(leaks(out)).toBe(false);
    expect(scanTextForLeaks("page.html", out)).toEqual([]);
  });

  it("JSON 说明里收尾引号后面紧跟句号", () => {
    const note = `复制 ${H}/dl.php?d=${D}&k="${K}"。`;
    expect(leaks(sanitizeJsonText(JSON.stringify({ note })))).toBe(false);
  });

  it("反引号字符串的收尾留着", () => {
    expect(sanitizeHtml("x=`Get /dl.php?id=1&amp;k=title`;y=2;")).toBe(
      "x=`Get /dl.php?REMOVED`;y=2;",
    );
  });

  it.each([
    ["变量拼接", `document.cookie="c_secure_login="+login+";path=/"`],
    ["单双引号混用的拼接", `document.cookie='c_secure_pass='+value+"; path=/";`],
  ])("Cookie 拼接原样留着：%s", (_name, raw) => {
    expect(sanitizeHtml(raw)).toBe(raw);
  });
});

// 第二十六轮评审（Codex）：带引号的 Base64 Cookie 值以 + 开头、中间也有 +；Cookie 拼接调用和下标；值里有空格的长 k 的尾巴；延伸以后
// 段尾的 c_secure 名字；紧凑脚本下一条语句里的公开地址；长 k 后面不同主机的帮助链接、JSON 说明里的相对帮助链接；模板 ${} 里的正则字面量；
// 缩进的 <wbr />、JSON 说明里很多相对链接的耗时
describe("DirectLink：第二十六轮 Codex", () => {
  const K = "SampleKey24680ACEGIKMOQ";
  const D = "SampleData4821";
  const L = `https://tracker.example/dl.php?k=${K}&d=${D}`;
  it("带引号的 Base64 Cookie 值以 + 开头、中间也有 +", () => {
    const v = "+abc+DEFghij/klmnOPQR+stuvWXYZ0123456789ab=";
    expect(sanitizeHtml(`<pre>Cookie: c_secure_pass="${v}"; path=/</pre>`)).toBe(
      `<pre>Cookie: c_secure_pass=REMOVED; path=/</pre>`,
    );
  });

  it.each([
    ["String(user.id)"],
    ["String(user.id ?? 0)"],
    ["id.toString(16)"],
    ["encodeURIComponent(values[i])"],
    ["(state.id||0)"],
    ['session["user"]'],
  ])("Cookie 拼接原样留着：%s", (expr) => {
    const raw = `document.cookie="c_secure_uid="+${expr}+";path=/";`;
    expect(sanitizeHtml(raw)).toBe(raw);
  });

  it.each([
    ["正文", () => sanitizeHtml(`<pre>https://h/dl.php?d=${D}&amp;k="${K} x"</pre>`)],
    [
      "JSON",
      () => sanitizeJsonText(JSON.stringify({ note: `https://h/dl.php?d=${D}&k="${K} x"` })),
    ],
    ["页面地址", () => sanitizeUrl(`https://h/dl.php?d=${D}&k="${K} x"`)],
  ])("值里有空格的长 k 连尾巴一起清：%s", (_name, run) => {
    const out = run();
    expect(out).not.toMatch(/SampleKey|SampleData| x"|%20x/);
  });

  it("延伸以后段尾的 c_secure 名字留在段外，值照样清", () => {
    const out = sanitizeHtml(
      `<p>"https://h/dl.php?d=${D}&amp;n=x",&amp;k=${K}&amp;c_secure_pass= "CSPV123456789"</p>`,
    );
    expect(out).not.toMatch(/SampleKey|SampleData|CSPV/);
    expect(out).toContain("c_secure_pass=REMOVED");
  });

  it.each([
    [
      "紧凑脚本下一条语句里的公开地址",
      `show("Download ${L}");render("/catalog?view=public&d=desc");`,
      `show("Download https://tracker.example/dl.php?REMOVED");render("/catalog?view=public&d=desc");`,
    ],
    [
      "长 k 后面不同主机的帮助链接",
      `<p>${L} https://help.example/catalog?topic=download&d=desc</p>`,
      `<p>https://tracker.example/dl.php?REMOVED https://help.example/catalog?topic=download&d=desc</p>`,
    ],
    [
      "模板 ${} 里的正则字面量",
      'const row = `entry: ${/[}]/.test(title) ? render(["Download /dl.php?id=1",{query:"view=list&k=sort"}]) : title}`;',
      'const row = `entry: ${/[}]/.test(title) ? render(["Download /dl.php?id=1",{query:"view=list&k=sort"}]) : title}`;',
    ],
  ])("%s", (_name, raw, expected) => {
    expect(sanitizeHtml(raw)).toBe(expected);
  });

  it("JSON 说明里长 k 后面的相对帮助链接留着", () => {
    const note = `${L} 使用说明另见 help?topic=display&lang=zh`;
    expect(JSON.parse(sanitizeJsonText(JSON.stringify({ note }))).note).toBe(
      "https://tracker.example/dl.php?REMOVED 使用说明另见 help?topic=display&lang=zh",
    );
  });

  it.each([
    [
      "缩进的 <wbr />",
      () =>
        sanitizeHtml(
          "<div>" +
            Array.from(
              { length: 3000 },
              (_, i) =>
                `\n${" ".repeat(i % 40)}<p>Download /dl.php?id=1<wbr\n${" ".repeat(i % 40)}/>&amp;view=title</p>`,
            ).join(""),
        ),
    ],
    [
      "JSON 说明里很多相对链接",
      () =>
        sanitizeJsonText(JSON.stringify({ note: `${L} ${"help?topic=x&lang=y ".repeat(10_000)}` })),
    ],
  ])("不卡住：%s", (_name, run) => {
    const t0 = performance.now();
    run();
    expect(performance.now() - t0).toBeLessThan(1000);
  });
});

// 第二十七轮（最后一轮）评审（Codex）的高：<wbr> 里换行缩进很长、带属性；模板 ${id} 以后的收尾反引号；脚本字符串里的续行；
// JSON 里以 c_secure 名字作字段的值；另外 &d='80s 这类撇号不再当成引号值的开头
describe("DirectLink：第二十七轮 Codex", () => {
  const K = "SampleKey24680ACEGIKMOQ";
  const D = "SampleData4821";
  const U = "SampleUser7451";
  const C = "SampleCookie13579ABCDEFGHIJKLMNO";
  const leaks = (out: string): boolean => [K, D, U, C].some((v) => out.includes(v));
  it.each([
    [
      "<wbr> 里换行缩进很长",
      `<pre>https://h/dl.php?k=${K}<wbr\n${" ".repeat(40)}/>&amp;d=${D}&amp;u=${U}</pre>`,
    ],
    ["带属性的 <wbr>", `<pre>https://h/dl.php?k=${K}<wbr class="x">&amp;d=${D}</pre>`],
    ["脚本字符串里的续行", `var u = "Download https://h/dl.php?\\\nk=${K}&d=${D}&u=${U}";`],
  ])("%s", (_name, raw) => {
    const out = sanitizeHtml(raw);
    expect(leaks(out)).toBe(false);
    expect(scanTextForLeaks("page.html", out)).toEqual([]);
  });

  it("模板 ${id} 以后的收尾反引号：后面的 Cookie 赋值照样认得", () => {
    const raw =
      "const a=`Download https://h/dl.php?k=" +
      K +
      "&d=" +
      D +
      '&t=${id}`;document.cookie="c_secure_pass=\\"' +
      C +
      '\\"";';
    expect(sanitizeHtml(raw)).toBe(
      'const a=`Download https://h/dl.php?REMOVED`;document.cookie="c_secure_pass=REMOVED";',
    );
  });

  it("JSON 里以 c_secure 名字作字段的值", () => {
    expect(JSON.parse(sanitizeJsonText(JSON.stringify({ cookies: { c_secure_pass: C } })))).toEqual(
      {
        cookies: { c_secure_pass: "REMOVED" },
      },
    );
  });

  it("&d='80s 的撇号不当成引号值的开头", () => {
    const u = `https://h/dl.php?k=x&d='80s Cookie: c_secure_pass=" ${C}"`;
    expect(sanitizeJsonText(JSON.stringify({ u }))).not.toContain(C);
  });
});
