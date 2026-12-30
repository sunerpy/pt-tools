import { SENSITIVE_PATTERNS } from "../../core/constants";
import type { CollectedFacts, PageFormat, UserIdentity } from "../../core/types";

/**
 * 参数名、表单字段名、JSON 字段名等于这些时，值换成 REMOVED，名字本身留着（适配时要看结构）。
 * 地址里的凭证（RSS 的 passkey、HDDolby 的 downhash、Gazelle 的 torrent_pass、签名下载链接的 hash 等）都在这里。
 */
const SENSITIVE_NAME =
  /^(passkey|authkey|apikey|api_key|rsskey|key|token|access_token|refresh_token|auth|auth_token|secret|sign|signature|downhash|hash|cuhash|torrent_pass|tp|sid|sessionid|phpsessid|csrf|csrf_token|csrftoken|_csrf|xsrf|xsrf_token|_token|nonce|password|passwd|pwd)$/i;

/** 名字里出现这些词也算：csrf_hash、session_token 这类 */
const SENSITIVE_NAME_PART = /csrf|xsrf|passkey|password|passwd|token|secret|session/i;

/** 隐藏字段名里出现这些词就清空值：CSRF、一次性令牌、会话、签名等 */
const SECRET_FIELD_NAME = /csrf|xsrf|token|nonce|secret|pass|auth|session|sign|key/i;

/** meta 的 name / http-equiv / property 里出现这些词就清空 content */
const SECRET_META_NAME = /csrf|xsrf|token/i;

/**
 * 正文里地址的查询参数：? 或 &（含 &amp;、&#38;、JSON 转义的 &）后面的 名字=值。
 * 值到 &、#、空白、引号、尖括号或反斜杠为止，所以属性的引号、标签的 > 和 JSON 的转义都留着。
 */
const BODY_PARAM = /(\?|&amp;|&#0*38;|&|\\u0026)([A-Za-z_][\w.\-[\]%]{0,40})=([^&#\s"'<>\\]*)/g;

/** 编码进另一个地址里的参数（%3F、%26 分隔，%3D 是等号），比如跳转地址里套着的下载地址 */
const ENCODED_PARAM =
  /(%3F|%26)([A-Za-z_][\w.-]{0,40})%3D((?:[^&%\s"'<>\\]|%(?!26)(?!3[Ff])[0-9A-Fa-f]{2})*)/gi;

/**
 * 脚本里直接写的凭证：var passkey = "…"、{csrf: '…'}、data-token="…"，
 * 键名带引号的也算：{"csrf": "…"}、{'X-CSRF-TOKEN': '…'}、截断后解析不了的 JSON 里的 "downhash":"…"
 */
const SCRIPT_SECRET =
  /((?:pass|auth|api|rss)key|api_key|torrent_pass|downhash|csrf(?:[_-]?token)?|xsrf(?:[_-]?token)?|_token|token|secret)(["']?\s*[:=]\s*)(["'])([^"'\n]{1,512})\3/gi;

/**
 * 表格里一格写着 Passkey、密钥、RSS Key 这类标签，紧挨着的下一格就是值：NexusPHP 的 usercp.php「密钥」、
 * TTG 的 my.php「Passkey」。标签格里只能是这个词（可以包着 b、span 这类标签），「重置 Passkey」这种不算。
 */
const CREDENTIAL_LABEL = String.raw`(?:passkey|pass\s*key|密钥|秘钥|rss\s*key|api\s*key|auth\s*key|torrent[_\s]?pass)`;
const LABELLED_CELL = new RegExp(
  String.raw`(<t[dh]\b[^>]*>\s*(?:<(?!\/?t[dhr]\b)[^>]+>\s*)*${CREDENTIAL_LABEL}\s*[:：]?\s*(?:<\/(?!t[dhr]\b)[^>]+>\s*)*<\/t[dh]>\s*<t[dh]\b[^>]*>\s*(?:<(?!\/?t[dhr]\b|input\b)[^>]+>\s*)*)([A-Za-z0-9_-]{16,128})(?![A-Za-z0-9_-])`,
  "gi",
);

/** 同一格里写成「Passkey: 值」「密钥：值」的（值没加引号；带引号的归 SCRIPT_SECRET） */
const LABELLED_TEXT = new RegExp(
  String.raw`(${CREDENTIAL_LABEL}\s*[:：]\s*)([A-Za-z0-9_-]{16,128})(?![A-Za-z0-9_-])`,
  "gi",
);

/** 下载地址把 passkey 放在路径里：TTG 的 /dl/{种子编号}/{passkey}。种子编号留着，后面那段换掉 */
const DL_PATH_SECRET = /(\/dl\/\d+\/)([A-Za-z0-9]{16,})(?![A-Za-z0-9])/g;

/**
 * HDCiTY 详情页的 DirectLink（hctres.leniter.org/dl.php?k=…&d=…&u=…&v=…&c=…&t=…）：参数名都是单个字母，按名字认不出，
 * 页面自己写着「种子和链接包含通行证数据」。带 k 参数的 dl.php 地址整个查询串换成 REMOVED（issue #1078 的附件里它没有打码）；
 * 别的站点的 dl.php?id= 不动，交给按参数名的规则。导出前的检查（leak-scan）用同一套匹配，另有一条宽松兜底。
 *
 * - dl.php 前面：不是字母数字、点、横线（xdl.php 不算），或是编码的斜杠 %2F、\u002f、\x2f；后面可以带一个斜杠（/、\/、%2F、
 *   \u002f、\x2f）；问号：?、%3F、\u003f、\x3f
 * - 从 dl.php 一直认到真正的边界，只扫一遍：原样的空白、尖括号、#，加上这段文字所在处的引号：
 *   - HTML 属性值（空白 + 名字 + = 后面的 "…" 或 '…'，没有反斜杠转义）：只有包着它的那种原样引号算结尾，另一种引号、
 *     引号的实体（&quot;、&#039;）都是值的一部分
 *   - 脚本、JSON 里 : , [ ( 后面的字符串（认反斜杠转义）：只有包着它的那种引号算结尾
 *   - 已经解出来的字符串（JSON 里的值，见 sanitizeJsonValue）：两种引号都是值的一部分
 *   - 别处（正文等）：两种引号、&quot; 这类实体与 \" 都算结尾
 * - 这一段里有 k 参数就整段换成 REMOVED。分隔符是 ^、&、&amp;、&#38;、%26、\u0026、\x26，或嵌在值里的另一个 dl.php?
 *   （名字的边界和外面一样：xdl.php、readme-dl.php 不算；值里写着 FAQ?k= 也不算）；k 写成 k、%6B、\u006b、\x6b，
 *   等号写成 =、%3D、\u003d、\x3d
 * - 宁可多清：前一个不带 k 的地址里嵌着 DirectLink、整段编码的 JSON、属性里的 JSON，后面的部分会一起换掉
 */
const DL_PHP_LEFT = String.raw`(?:(?<=%2[Ff])|(?<=\\u002[Ff])|(?<=\\x2[Ff])|(?<![\w.-]))`;
const DL_PHP_NAME = String.raw`dl\.php(?:\/|\\\/|%2[Ff]|\\u002[Ff]|\\x2[Ff])?(?:\?|%3[Ff]|\\u003[Ff]|\\x3[Ff])`;
const DL_PHP_PREFIX = `(${DL_PHP_LEFT}${DL_PHP_NAME})`;
const QUOTE_ENTITIES = String.raw`&(?:quot|apos|#0*3[49]|#[xX]0*2[27]);`;
const ENTITY_UNIT = String.raw`&(?:#[0-9]{1,7}|#[xX][0-9A-Fa-f]{1,6}|[A-Za-z][A-Za-z0-9]{1,31});`;
type DlPhpContext = "text" | "attr-dq" | "attr-sq" | "str-dq" | "str-sq" | "value";
/** 查询串里的一个单元：按这段文字所在处决定哪些引号算结尾（见上面的说明） */
function dlPhpUnit(ctx: DlPhpContext): string {
  const stopQuotes = {
    text: `"'`,
    "attr-dq": '"',
    "attr-sq": "'",
    "str-dq": '"',
    "str-sq": "'",
    value: "",
  }[ctx];
  const entity = ctx === "text" ? String.raw`(?!${QUOTE_ENTITIES})${ENTITY_UNIT}` : ENTITY_UNIT;
  // 反斜杠：HTML 属性与解出来的值里是普通字符；脚本字符串里 \" \' 是转义（包着它的引号的转义不算结尾）；正文里 \" \' 算结尾
  const backslash =
    ctx === "text"
      ? String.raw`\\(?!["'])`
      : ctx === "str-dq" || ctx === "str-sq"
        ? String.raw`\\[\s\S]`
        : String.raw`\\`;
  // 正文里 &quot; 这类引号实体算结尾：普通字符那一支也不能从它的 & 开始吃
  const plain =
    ctx === "text"
      ? String.raw`(?!${QUOTE_ENTITIES})[^${stopQuotes}\s<>#\\]`
      : String.raw`[^${stopQuotes}\s<>#\\]`;
  return String.raw`(?:${entity}|${backslash}|${plain})`;
}
const DL_PHP_SEP = String.raw`(?:^\??|&(?:amp;)?|&#0*38;|&#[xX]0*26;|\\u0026|\\x26|%26|${DL_PHP_LEFT}${DL_PHP_NAME})`;
const DL_PHP_KEY_EQ = String.raw`(?:k|%6[Bb]|\\u006[Bb]|\\x6[Bb])(?:=|%3[Dd]|\\u003[Dd]|\\x3[Dd])`;
const DL_PHP_KEY_PARAM = new RegExp(DL_PHP_SEP + DL_PHP_KEY_EQ, "i");
const DL_PHP_KEY_VALUE = new RegExp(
  DL_PHP_SEP +
    DL_PHP_KEY_EQ +
    String.raw`((?:\\\/|%(?!26|3[Ff])[0-9A-Fa-f]{2}|\\u(?!00(?:26|3[Ff]))[0-9A-Fa-f]{4}|\\x(?!26|3[Ff])[0-9A-Fa-f]{2}|[^&?%\\])+)`,
  "gi",
);
const DL_PHP_URL = Object.fromEntries(
  (["text", "attr-dq", "attr-sq", "str-dq", "str-sq", "value"] as const).map((ctx) => [
    ctx,
    new RegExp(DL_PHP_PREFIX + `(${dlPhpUnit(ctx)}+)`, "gi"),
  ]),
) as Record<DlPhpContext, RegExp>;
/**
 * HTML 属性值：名字 + = 后面的 "…" 或 '…'（HTML 里没有反斜杠转义）。名字前面不要求空白（class="x"href=、<a/href=、
 * @href=、[href]= 也认），只要不是接在另一个名字字符后面
 */
const ATTR_VALUE = /((?<![\w:.@[\]-])[A-Za-z_:@[][\w:.@[\]-]*\s*=\s*)(?:"([^"]*)"|'([^']*)')/g;
/** HTML 里（脚本以外）JSON 一类的字符串：: , [ ( 后面的 "…" 或 '…'（认反斜杠转义，不跨行） */
const STRING_VALUE = /([:,[(]\s*)(?:"((?:[^"\\\n]|\\.)*)"|'((?:[^'\\\n]|\\.)*)')/g;
/**
 * 脚本里的字符串（"…" 或 '…'，认反斜杠转义，不跨行）：从左往右只扫一遍，没收尾的从它后面接着找，不回头重扫
 * （用正则的话，一长串 \" 会让每个引号都重扫到行尾）。HTML 属性的规则不用在脚本里（JS 的 = "…" 不是属性）
 */
function jsStringPass(text: string, onString: (body: string, quote: '"' | "'") => string): string {
  let out = "";
  let last = 0;
  let i = 0;
  while (i < text.length) {
    const quote = text[i];
    if (quote !== '"' && quote !== "'") {
      i++;
      continue;
    }
    let j = i + 1;
    while (j < text.length && text[j] !== quote && text[j] !== "\n") j += text[j] === "\\" ? 2 : 1;
    if (j < text.length && text[j] === quote) {
      out += text.slice(last, i + 1) + onString(text.slice(i + 1, j), quote) + quote;
      last = j + 1;
    }
    i = Math.max(j, i + 1) + (j < text.length && text[j] === quote ? 1 : 0);
  }
  return out + text.slice(last);
}
/** HTML 里的 <script …>（属性最多认 1000 个字符）与 </script>：中间按脚本处理 */
const SCRIPT_OPEN = /<script\b[^>]{0,1000}>/gi;
const SCRIPT_CLOSE = /<\/script\s*>/gi;

function redactDlPhpIn(text: string, ctx: DlPhpContext): string {
  return text.replace(DL_PHP_URL[ctx], (match, prefix: string, query: string) =>
    DL_PHP_KEY_PARAM.test(query) ? `${prefix}REMOVED` : match,
  );
}

function keyValuesIn(text: string, ctx: DlPhpContext): string[] {
  return [...text.matchAll(DL_PHP_URL[ctx])].flatMap((m) =>
    [...m[2].matchAll(DL_PHP_KEY_VALUE)].map((k) => k[1]),
  );
}

function quotedPass(text: string, re: RegExp, dq: DlPhpContext, sq: DlPhpContext): string {
  return text.replace(re, (_m, lead: string, d?: string, s?: string) =>
    d !== undefined ? `${lead}"${redactDlPhpIn(d, dq)}"` : `${lead}'${redactDlPhpIn(s ?? "", sq)}'`,
  );
}

function quotedValues(text: string, re: RegExp, dq: DlPhpContext, sq: DlPhpContext): string[] {
  return [...text.matchAll(re)].flatMap((m) =>
    m[2] !== undefined ? keyValuesIn(m[2], dq) : keyValuesIn(m[3], sq),
  );
}

/**
 * 把 HTML 分成脚本里与脚本外两种片段（脚本里的不含 <script> 标签本身），按顺序交给 fn。从左往右只扫一遍：
 * 没有 </script> 的话，后面整段都算脚本（截断的页面）
 */
function splitScripts(text: string, fn: (part: string, inScript: boolean) => string): string {
  let out = "";
  let last = 0;
  const open = new RegExp(SCRIPT_OPEN.source, "gi");
  const close = new RegExp(SCRIPT_CLOSE.source, "gi");
  for (let m = open.exec(text); m; m = open.exec(text)) {
    const start = m.index + m[0].length;
    close.lastIndex = start;
    const c = close.exec(text);
    const end = c ? c.index : text.length;
    out += fn(text.slice(last, m.index), false) + m[0] + fn(text.slice(start, end), true);
    if (!c) return out;
    out += c[0];
    last = c.index + c[0].length;
    open.lastIndex = last;
  }
  return out + fn(text.slice(last), false);
}

/** 文本里带 k 参数的 dl.php 地址（HDCiTY 的 DirectLink）里 k 的值；脱敏以后应当一个都没有。js：整段是脚本 */
export function dlPhpKeyValues(text: string, mode: "html" | "js" = "html"): string[] {
  const values: string[] = [];
  const collect = (part: string, inScript: boolean): string => {
    if (inScript) {
      jsStringPass(part, (body, quote) => {
        values.push(...keyValuesIn(body, quote === '"' ? "str-dq" : "str-sq"));
        return body;
      });
    } else {
      values.push(...quotedValues(part, ATTR_VALUE, "attr-dq", "attr-sq"));
      values.push(...quotedValues(part, STRING_VALUE, "str-dq", "str-sq"));
    }
    values.push(...keyValuesIn(part, "text"));
    return part;
  };
  if (mode === "js") collect(text, true);
  else splitScripts(text, collect);
  return values;
}

function redactDlPhpQuery(text: string, mode: "html" | "js" = "html"): string {
  const redact = (part: string, inScript: boolean): string => {
    const quoted = inScript
      ? jsStringPass(part, (body, quote) =>
          redactDlPhpIn(body, quote === '"' ? "str-dq" : "str-sq"),
        )
      : quotedPass(
          quotedPass(part, ATTR_VALUE, "attr-dq", "attr-sq"),
          STRING_VALUE,
          "str-dq",
          "str-sq",
        );
    return redactDlPhpIn(quoted, "text");
  };
  return mode === "js" ? redact(text, true) : splitScripts(text, redact);
}

/** 已经解出来的字符串（JSON 里的值）：两种引号都是值的一部分 */
export function redactDlPhpValue(value: string): string {
  return redactDlPhpIn(value, "value");
}

/** 名字像 passkey 的输入框：不管什么类型都清空值（有的站点把 passkey 放在只读文本框里给人复制） */
const CREDENTIAL_INPUT_NAME = /passkey|rsskey|apikey|api_key|authkey|torrent_pass/i;

export function isSensitiveName(name: string): boolean {
  const bare = name.replace(/\[.*$/, "");
  return SENSITIVE_NAME.test(bare) || SENSITIVE_NAME_PART.test(bare);
}

function safeDecode(value: string): string {
  try {
    return decodeURIComponent(value.replace(/\+/g, " "));
  } catch {
    return value;
  }
}

/** 把标签里某个属性的值换成 "REMOVED"；值可以带双引号、单引号或不带引号 */
function redactAttr(tag: string, attr: string): string {
  const re = new RegExp(`(\\s${attr}\\s*=\\s*)("[^"]*"|'[^']*'|[^\\s"'>]+)`, "i");
  return tag.replace(re, '$1"REMOVED"');
}

function attrValue(tag: string, attr: string): string {
  const m = new RegExp(`\\s${attr}\\s*=\\s*(?:"([^"]*)"|'([^']*)'|([^\\s"'>]+))`, "i").exec(tag);
  return (m?.[1] ?? m?.[2] ?? m?.[3] ?? "").trim();
}

export function sanitizeHtml(html: string, mode: "html" | "js" = "html"): string {
  // HDCiTY 的 DirectLink 最先清：DirectLink 嵌在 passkey=、token=、sign= 这类参数值里时，按参数名的规则先换掉了
  // dl.php 前缀，k 的值就留下了
  let sanitized = redactDlPhpQuery(html, mode);

  for (const { pattern, replacement } of SENSITIVE_PATTERNS) {
    sanitized = sanitized.replace(pattern, replacement);
  }

  // Two value terminators, one per form. `key=value`: any quote, `&`, whitespace, `<`
  // or `>` ends it, so the tag's closing `'>` / `">` / `>` survives (swallowing it left
  // the attribute open and the parser absorbed the following rows). `"key":"value"`:
  // only the closing double quote ends it, so `'` and `&` inside JSON are redacted too.
  sanitized = sanitized.replace(
    /(passkey|authkey|apikey)(?:(=)[^"'&\s<>]+|("\s*:\s*")[^"<>]*("))/gi,
    "$1$2$3REMOVED$4",
  );
  sanitized = sanitized.replace(/("token"\s*:\s*")([^"]+)(")/gi, "$1REMOVED$3");

  // 正文里出现的地址：按参数名清空凭证的值（RSS 的 link / enclosure、脚本里的字符串、JSON 里的地址）
  sanitized = sanitized.replace(BODY_PARAM, (match, sep: string, name: string, value: string) =>
    value && value !== "REMOVED" && isSensitiveName(safeDecode(name))
      ? `${sep}${name}=REMOVED`
      : match,
  );
  sanitized = sanitized.replace(ENCODED_PARAM, (match, sep: string, name: string, value: string) =>
    value && value !== "REMOVED" && isSensitiveName(name) ? `${sep}${name}%3DREMOVED` : match,
  );
  sanitized = sanitized.replace(SCRIPT_SECRET, "$1$2$3REMOVED$3");
  sanitized = sanitized.replace(LABELLED_CELL, "$1REMOVED");
  sanitized = sanitized.replace(LABELLED_TEXT, "$1REMOVED");
  sanitized = sanitized.replace(DL_PATH_SECRET, "$1REMOVED");

  // 服务端回填进表单的秘密：密码框的值，以及名字像 CSRF / 令牌 / 会话的隐藏字段。
  // 普通隐藏字段（如种子 id）保留，适配站点时要用。
  sanitized = sanitized.replace(/<input\b[^>]*>/gi, (tag) => {
    const type = attrValue(tag, "type").toLowerCase();
    const name = attrValue(tag, "name");
    const credential =
      CREDENTIAL_INPUT_NAME.test(name) || CREDENTIAL_INPUT_NAME.test(attrValue(tag, "id"));
    if (type === "password" || credential || (type === "hidden" && SECRET_FIELD_NAME.test(name))) {
      return redactAttr(tag, "value");
    }
    return tag;
  });
  sanitized = sanitized.replace(/<meta\b[^>]*>/gi, (tag) => {
    const name =
      attrValue(tag, "name") || attrValue(tag, "http-equiv") || attrValue(tag, "property");
    return SECRET_META_NAME.test(name) ? redactAttr(tag, "content") : tag;
  });

  return sanitized;
}

/**
 * 页面地址进 site-info.json 和 Issue 正文之前脱敏：详情、下载页的地址常带 passkey、token 等凭证。
 * 解析不了的地址退回字符串脱敏。
 */
export function sanitizeUrl(raw: string): string {
  let url: URL;
  try {
    url = new URL(raw);
  } catch {
    return sanitizeHtml(raw);
  }
  url.username = "";
  url.password = "";
  // 凭证参数清空，其余参数的值解码后按正文脱敏：有参数要改时整串会重新编码，
  // IPv6 的冒号、邮箱的 @ 编成 %3A、%40 以后正文规则就认不出了。同名参数逐个保留
  const params = [...url.searchParams];
  const cleaned = params.map(([name, value]): [string, string] => [
    name,
    isSensitiveName(name) ? "REMOVED" : sanitizeHtml(value),
  ]);
  if (cleaned.some(([, value], index) => value !== params[index][1])) {
    url.search = new URLSearchParams(cleaned).toString();
  }
  if (url.protocol !== "http:" && url.protocol !== "https:") {
    return sanitizeHtml(url.toString());
  }
  // 查询参数与 # 后面再按正文脱敏（套在参数里的地址、IP、邮箱）；协议、主机原样留着：站点用 IP 访问时主机不能换成 127.0.0.1。
  // 路径只换放在路径里的 passkey（/dl/{编号}/{passkey}）。页面本身就是 HDCiTY 的 DirectLink（…/dl.php?k=…）时整个查询串换掉
  const path = url.pathname.replace(DL_PATH_SECRET, "$1REMOVED");
  if (
    /(?:^|\/)dl\.php\/?$/i.test(url.pathname) &&
    [...url.searchParams.keys()].some((name) => name.replace(/^\?+/, "").toLowerCase() === "k")
  ) {
    return `${url.origin}${path}?REMOVED${sanitizeHtml(url.hash)}`;
  }
  return `${url.origin}${path}${sanitizeHtml(url.search + url.hash)}`;
}

function sanitizeJsonValue(value: unknown): unknown {
  if (Array.isArray(value)) {
    return value.map((item) => sanitizeJsonValue(item));
  }
  if (value !== null && typeof value === "object") {
    const out: Record<string, unknown> = {};
    for (const [key, item] of Object.entries(value as Record<string, unknown>)) {
      out[key] =
        isSensitiveName(key) && (typeof item === "string" || typeof item === "number")
          ? "REMOVED"
          : sanitizeJsonValue(item);
    }
    return out;
  }
  if (typeof value === "string") {
    // 解出来的字符串可能是 HTML 片段，也可能就是一个地址：先按 HTML 清（属性的引号留着），剩下的再按值清
    // （值里两种引号都是值的一部分，按正文清的话会被当成结尾）
    return sanitizeHtml(redactDlPhpValue(redactDlPhpQuery(value)));
  }
  return value;
}

/**
 * JSON 正文（接口回应、记录到的请求）：凭证字段清空，字符串里的 HTML 与地址照正文脱敏，结果仍是 JSON。
 * 解析不了时按正文脱敏。
 */
export function sanitizeJsonText(text: string): string {
  let data: unknown;
  try {
    data = JSON.parse(text);
  } catch {
    return sanitizeHtml(text);
  }
  return JSON.stringify(sanitizeJsonValue(data), null, 2);
}

/** 记录到的请求参数：表单参数按名字清空凭证，JSON 参数同 sanitizeJsonText，其余按正文脱敏 */
export function sanitizeParams(body: string): string {
  const trimmed = body.trim();
  if (!trimmed) {
    return body;
  }
  if (/^[{[]/.test(trimmed)) {
    try {
      JSON.parse(trimmed);
      return sanitizeJsonText(trimmed);
    } catch {
      // 不是 JSON，往下按表单或正文处理
    }
  }
  if (/^[^=&\s]+=[^&\s]*(?:&[^=&\s]+=[^&\s]*)*$/.test(trimmed)) {
    const pairs = trimmed.split("&").map((pair) => {
      const eq = pair.indexOf("=");
      const name = pair.slice(0, eq);
      return isSensitiveName(safeDecode(name)) && eq < pair.length - 1 ? `${name}=REMOVED` : pair;
    });
    return sanitizeHtml(pairs.join("&"));
  }
  return sanitizeHtml(body);
}

/**
 * site-info.json 里的站点信息再脱敏一次：签到入口的文字与代码、脚本与未登录首页的地址、提示文字。
 * Cookie 名、tracker 主机名、接口路径与参数名本身不含凭证，原样保留（tracker 是 IP 时不能换成 127.0.0.1）。
 */
export function sanitizeFacts(
  facts: CollectedFacts,
  identity: UserIdentity | null | undefined,
): CollectedFacts {
  const clean = (value: string): string => redactIdentity(sanitizeHtml(value), identity, "json");
  const cleanUrl = (value: string): string => redactIdentity(sanitizeUrl(value), identity, "json");
  const out: CollectedFacts = { ...facts };
  if (facts.signinEntries) {
    out.signinEntries = facts.signinEntries.map((entry) => ({
      ...entry,
      text: clean(entry.text),
      ...(entry.href !== undefined ? { href: clean(entry.href) } : {}),
      ...(entry.onclick !== undefined ? { onclick: clean(entry.onclick) } : {}),
    }));
  }
  if (facts.scripts) {
    out.scripts = facts.scripts.map((script) => ({ ...script, url: cleanUrl(script.url) }));
  }
  if (facts.loggedOut) {
    out.loggedOut = {
      ...facts.loggedOut,
      requestedUrl: cleanUrl(facts.loggedOut.requestedUrl),
      finalUrl: cleanUrl(facts.loggedOut.finalUrl),
    };
  }
  if (facts.warnings) {
    out.warnings = facts.warnings.map(clean);
  }
  return out;
}

/** 按格式脱敏：JSON 走 sanitizeJsonText，HTML、脚本、RSS 走 sanitizeHtml */
export function sanitizeContent(text: string, format: PageFormat = "html"): string {
  if (format === "json") return sanitizeJsonText(text);
  return sanitizeHtml(text, format === "js" ? "js" : "html");
}

/** 导出页面里代替登录用户的用户名与用户 ID 的示例值 */
export const EXAMPLE_USERNAME = "ExampleUser";
export const EXAMPLE_USER_ID = "123456";

function escapeRegExp(value: string): string {
  return value.replace(/[.*+?^${}()|[\]\\]/g, "\\$&");
}

/** 用户名够长（不少于 3 个字符）、不是纯数字才换：太短或纯数字的会误伤正文 */
export function isReplaceableUsername(name: string | null | undefined): name is string {
  const trimmed = (name ?? "").trim();
  return trimmed.length >= 3 && !/^\d+$/.test(trimmed);
}

/**
 * 用户名等于这些词（不分大小写）时不自动替换。英文用户名按整词换、连属性值和脚本一起换：
 * 叫 free 会把 class="free"、alt="Free" 换掉，叫 seed、torrent 会把表头、脚本里的变量和接口字段换掉，
 * 导出的样本就不能拿来适配了。收的是 PT 站点页面里常见的词（优惠、做种、分类、导航）、常见的账号名、
 * 脚本与接口回应里常见的字段名，以及 requests_*.json 自己的字段名；不到 3 个字符的本来就不换，不用收。
 * 没收进来的常用词靠出现次数认（MAX_USERNAME_HITS_PER_PAGE）。
 */
const COMMON_USERNAMES: ReadonlySet<string> = new Set([
  // 优惠与置顶
  "free",
  "freeleech",
  "twoup",
  "twoupfree",
  "halfdown",
  "twouphalfdown",
  "thirtypercent",
  "promotion",
  "sticky",
  "hot",
  "new",
  "top",
  // 做种与种子
  "seed",
  "seeds",
  "seeder",
  "seeders",
  "seeding",
  "leech",
  "leecher",
  "leechers",
  "leeching",
  "peer",
  "peers",
  "snatch",
  "snatched",
  "torrent",
  "torrents",
  "download",
  "downloads",
  "downloaded",
  "upload",
  "uploads",
  "uploaded",
  "uploader",
  "ratio",
  "bonus",
  "invite",
  "complete",
  "completed",
  // 分类
  "movie",
  "movies",
  "film",
  "films",
  "series",
  "anime",
  "music",
  "documentary",
  "sports",
  "game",
  "games",
  "software",
  "ebook",
  "other",
  // 账号与角色
  "user",
  "users",
  "member",
  "members",
  "admin",
  "administrator",
  "sysop",
  "staff",
  "moderator",
  "vip",
  "guest",
  "test",
  "tester",
  "testing",
  "demo",
  "anonymous",
  "system",
  "root",
  "bot",
  // 导航与页面
  "index",
  "home",
  "login",
  "logout",
  "signup",
  "forum",
  "forums",
  "rules",
  "faq",
  "help",
  "news",
  "search",
  "browse",
  "details",
  "detail",
  "profile",
  "messages",
  "rss",
  // 脚本与接口回应里常见的字段名，requests_*.json 的字段名
  "data",
  "type",
  "name",
  "value",
  "text",
  "code",
  "status",
  "message",
  "result",
  "success",
  "error",
  "list",
  "info",
  "size",
  "time",
  "date",
  "link",
  "url",
  "method",
  "kind",
  "params",
  "response",
  "page",
  "click",
  "clicked",
  "requests",
  "omitted",
  // 中文用户名连着别的字也换；两个字的本来就不换，这里只收几个三个字以上、站点页面里常见的词
  "管理员",
  "电视剧",
  "纪录片",
]);

/** 用户名是常见词（不分大小写）：见 COMMON_USERNAMES */
export function isCommonUsername(name: string | null | undefined): boolean {
  return COMMON_USERNAMES.has((name ?? "").trim().toLowerCase());
}

/**
 * 一个页面里用户名出现超过这么多次，就不像用户名，按常见词处理、不替换。
 * 真实用户名在一页里最多一百来次：NexusPHP 的种子列表一页最多 100 行（usercp.php 里 min(100, …)），
 * 列表里全是自己发布的种子时发布者一栏每行一次，再加页头几处。HTML、CSS、脚本里的常用词
 * （span、center、rowfollow 这类）在列表页一页就有几百上千次。取 200，比一页的行数上限多一倍。
 */
export const MAX_USERNAME_HITS_PER_PAGE = 200;

/** 英文用户名只认整个词，不分大小写：hdwing_testers、pre_hdwing_tester 不算 */
function wordPattern(name: string): RegExp {
  return new RegExp(`(?<![A-Za-z0-9_])${escapeRegExp(name)}(?![A-Za-z0-9_])`, "gi");
}

function isAsciiName(name: string): boolean {
  return /^[\x20-\x7e]+$/.test(name);
}

function occurrences(text: string, needle: string): number {
  return needle ? text.split(needle).length - 1 : 0;
}

/** 用户名在这段文字里出现几次，按替换时的认法数：英文按整词、不分大小写，中文等按原样，地址里编码过的也算 */
export function countUsername(text: string, name: string): number {
  let count = isAsciiName(name)
    ? (text.match(wordPattern(name)) ?? []).length
    : occurrences(text, name);
  const encoded = encodeURIComponent(name);
  if (encoded !== name) {
    count += occurrences(text, encoded);
    if (encoded.toLowerCase() !== encoded) {
      count += occurrences(text, encoded.toLowerCase());
    }
  }
  return count;
}

/** 一次导出（或一次采集）怎么换登录用户的身份 */
export interface IdentityPlan {
  /** 交给 redactIdentity 的身份：用户名不宜替换时去掉了用户名，用户 ID 照换 */
  identity: UserIdentity | null;
  /** 用户名是常见词、或在某一页里出现次数多得不像用户名，没有自动替换：要提示用户提交前自己检查 */
  usernameKept: boolean;
}

/**
 * 按全部页面决定换不换用户名：用户名是常见词（COMMON_USERNAMES），或在任何一页里作为整词出现超过
 * MAX_USERNAME_HITS_PER_PAGE 次，就不换用户名（整次采集一个决定，不会这页换那页不换），并给出提示。
 * 太短、纯数字的用户名本来就不换，不提示（和以前一样）。
 */
export function planIdentity(
  identity: UserIdentity | null | undefined,
  texts: readonly string[],
): IdentityPlan {
  const name = identity?.username?.trim();
  if (!identity || !isReplaceableUsername(name)) {
    return { identity: identity ?? null, usernameKept: false };
  }
  const common =
    isCommonUsername(name) ||
    texts.some((text) => countUsername(text, name) > MAX_USERNAME_HITS_PER_PAGE);
  return common
    ? { identity: { ...identity, username: null }, usernameKept: true }
    : { identity, usernameKept: false };
}

function replaceUsername(text: string, name: string): string {
  let out = text;
  if (isAsciiName(name)) {
    // 英文用户名只换整个词，不分大小写：hdwing_testers、pre_hdwing_tester 不动
    out = out.replace(wordPattern(name), EXAMPLE_USERNAME);
  } else {
    // 中文等用户名没有词边界，连着别的字也换
    out = out.split(name).join(EXAMPLE_USERNAME);
  }
  const encoded = encodeURIComponent(name);
  if (encoded !== name) {
    out = out.split(encoded).join(EXAMPLE_USERNAME);
    out = out.split(encoded.toLowerCase()).join(EXAMPLE_USERNAME);
  }
  return out;
}

/** 标签里只换属性值（带不带引号都算），标签名、属性名不碰 */
function replaceUsernameInTag(tag: string, name: string): string {
  return tag.replace(
    /(=\s*)("[^"]*"|'[^']*'|[^\s"'>]+)/g,
    (_attr, eq: string, value: string) => `${eq}${replaceUsername(value, name)}`,
  );
}

/**
 * HTML 里只换文字和属性值，标签名、属性名不碰（用户名正好叫 title、span 时不把标签换坏）。
 * 注释、CDATA 和 script / style 的内容里没有标签，整段按文字换：脚本里的 a<b 不能被当成标签开头。
 */
function replaceUsernameInMarkup(html: string, name: string): string {
  return html.replace(
    /(<!--[\s\S]*?(?:-->|$)|<!\[CDATA\[[\s\S]*?(?:\]\]>|$))|(<(script|style)\b[^>]*>)([\s\S]*?)(<\/\3\s*>|$)|(<\/?[A-Za-z!?][^>]*>)|([^<]+|<)/gi,
    (
      _match,
      raw?: string,
      open?: string,
      _rawTag?: string,
      body?: string,
      close?: string,
      tag?: string,
      text?: string,
    ) => {
      if (raw) {
        return replaceUsername(raw, name);
      }
      if (open) {
        return `${replaceUsernameInTag(open, name)}${replaceUsername(body ?? "", name)}${close ?? ""}`;
      }
      if (tag) {
        return replaceUsernameInTag(tag, name);
      }
      return replaceUsername(text ?? "", name);
    },
  );
}

function replaceUserId(text: string, uid: string): string {
  const id = escapeRegExp(uid);
  const end = "(?!\\d)";
  const sample = `$1${EXAMPLE_USER_ID}`;
  return text
    .replace(
      new RegExp(
        `((?:userdetails|invite|user_traffic|userhistory)\\.php\\?(?:[^"'\\s<>]*?&(?:amp;)?)?id=)${id}${end}`,
        "gi",
      ),
      sample,
    )
    .replace(new RegExp(`(\\b(?:userid|uid|user_id)\\s*[=:]\\s*["']?)${id}${end}`, "gi"), sample)
    .replace(new RegExp(`(\\b(?:userid|uid|user_id)%3D)${id}${end}`, "gi"), sample)
    .replace(new RegExp(`(["'](?:userid|uid|user_id)["']\\s*:\\s*["']?)${id}${end}`, "gi"), sample)
    .replace(new RegExp(`(getusertorrentlist\\w*\\(\\s*["']?)${id}${end}`, "gi"), sample);
}

/**
 * 把登录用户自己的用户名换成 EXAMPLE_USERNAME、用户 ID 换成 EXAMPLE_USER_ID（用户名是常见词时不换，见 planIdentity）。
 * ID 只在 userdetails.php?id=（invite.php、user_traffic.php、userhistory.php 的 id= 也是本人的）、
 * userid= / uid= / user_id=（脚本里的 uid = 、属性 data-uid= 也算）、
 * JSON 同名字段与 getusertorrentlistajax('…') 这类上下文里换：
 * 正文里别处一样的数字（大小、别人的 ID）不动。
 */
export function redactIdentity(
  text: string,
  identity: UserIdentity | null | undefined,
  format: PageFormat = "html",
): string {
  if (!identity || !text) {
    return text;
  }
  let out = text;
  const uid = identity.userId?.trim();
  if (uid && /^\d+$/.test(uid)) {
    out = replaceUserId(out, uid);
  }
  const name = identity.username?.trim();
  // 常见词不换（换了会把 class="free" 这类一起换掉）；调用方用 planIdentity 决定并提示用户
  if (isReplaceableUsername(name) && !isCommonUsername(name)) {
    out =
      format === "html" || format === "xml"
        ? replaceUsernameInMarkup(out, name)
        : replaceUsername(out, name);
  }
  return out;
}
