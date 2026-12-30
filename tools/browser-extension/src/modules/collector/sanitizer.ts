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

/**
 * 预处理用的 LABELLED_TEXT：值后面紧跟着 = 或 : 的不算（「密钥：…api_key=值」里值连着别的参数名），留给后面按原来的
 * 顺序清（先按参数名清掉 api_key 的值）
 */
const LABELLED_TEXT_FIRST = new RegExp(
  String.raw`(${CREDENTIAL_LABEL}\s*[:：]\s*)([A-Za-z0-9_-]{16,128})(?![A-Za-z0-9_=:-])`,
  "gi",
);

/** 下载地址把 passkey 放在路径里：TTG 的 /dl/{种子编号}/{passkey}。种子编号留着，后面那段换掉 */
const DL_PATH_SECRET = /(\/dl\/\d+\/)([A-Za-z0-9]{16,})(?![A-Za-z0-9])/g;

/**
 * HDCiTY 详情页的 DirectLink（hctres.leniter.org/dl.php?k=…&d=…&u=…&v=…&c=…&t=…）：参数名都是单个字母，按名字认不出，
 * 页面自己写着「种子和链接包含通行证数据」（issue #1078 的附件里它没有打码）。带 k 参数的 dl.php 地址，查询串整个换成 REMOVED。
 *
 * 地址清到哪里：从 dl.php 往左找（不越过空白、尖括号和上一个地址），看包着它的是什么——
 * - 引号（"、'、转义的 \" \'、&quot; 这类实体、JSON 的 \u0022）：清到同一种收尾为止，收尾本身留着。紧挨在字母、/ 这类
 *   地址字符后面、后面又不是地址开头的引号是地址里的（/it's/dl.php），接着往左找；前面连着奇数个反斜杠的收尾是转义的，不算。
 *   引号里有原样的空白时，空白后面一串一串看：带分隔符（&、&amp;、%26 这类）的串、紧跟在分隔符后面的串（&amp; k=…）算地址里的，
 *   清到最后一个这样的串为止，再后面的说明文字和别的「名字=值」留着，按各自的规则清；
 * - 左括号（后面紧跟着地址开头时，url(/dl.php…)、[x](https://…)）：清到配对的右括号为止，不越过空白和尖括号；
 * - 找不到包着它的东西，或收尾找不到：清到原样的空白或尖括号为止（空白前面是分隔符时，后面那一串是参数名，接着清），紧挨着的
 *   收尾引号留着；解出来的值（wholeValue）按一对引号里的内容算；
 * - 清到了引号收尾、收尾前面是「名字=」、后面紧跟着值（…&c_secure_pass='值'）时，值也清掉，到同一种收尾的下一次出现为止；
 * - 编码的里层地址（%3F 开头）在外层的查询串里时到外层原样的 & 为止，里面原样嵌着的 dl.php? 另算一段；
 * - 不管哪种，都到片段的 # 为止（&#38; 这类实体里的 # 不算），# 后面不发给站点，接着往后找别的 dl.php。
 * 这样同一行里 DirectLink 后面的别的字段、别的链接都留着；按包着它的东西判断，也就不用分辨它在 HTML 属性、脚本还是 JSON 里。
 *
 * - dl.php 前面：不是字母数字、点、横线（xdl.php 不算），或是编码的字符（%2F、%3D、\u0022、\x2f 这类）；后面可以带一个斜杠；
 *   问号：?、%3F、%253F、\u003f、\x3f、&#63;、&#x3f;
 * - k 参数（只看 # 前面的部分）：分隔符是查询串开头（可以多一个 ?）、&、&amp;、&#38;、&#x26;、%26、%2526、\u0026、\x26，
 *   或嵌在值里的另一个 dl.php?；k 写成 k、%6B、\u006b、\x6b，前面可以有空格（%20、+、%2B、%2520，PHP 会去掉），
 *   后面可以跟 []（%5B%5D、%255B%255D）；等号写成 =、%3D、%253D、\u003d、\x3d、&#61;、&#x3d;、&equals;
 * - 只扫一遍：每种收尾下一次出现的位置记下来重复用，很长的怪输入也是线性的
 */
const DL_PHP_LEFT = String.raw`(?:(?<=%(?:25)?[0-9A-Fa-f]{2})|(?<=\\u00[0-9A-Fa-f]{2})|(?<=\\x[0-9A-Fa-f]{2})|(?<![\w.-]))`;
const DL_PHP_NAME = String.raw`dl\.php(?:\/|\\\/|%2[Ff]|%252[Ff]|\\u002[Ff]|\\x2[Ff])?(?:\?|%3[Ff]|%253[Ff]|\\u003[Ff]|\\x3[Ff]|&#0*63;|&#[xX]0*3[Ff];)`;
const DL_PHP_START = new RegExp(DL_PHP_LEFT + DL_PHP_NAME, "gi");
const DL_PHP_SEP = String.raw`(?:^\??|&(?:amp;)?|&#0*38;|&#[xX]0*26;|\\u0026|\\x26|%26|%2526|${DL_PHP_LEFT}${DL_PHP_NAME})`;
const DL_PHP_KEY_EQ = String.raw`(?:%20|%2520|%2[Bb]|%09|\+|\s|\\u0020|\\x20|&#0*32;|&nbsp;)*(?:k|%6[Bb]|\\u006[Bb]|\\x6[Bb])(?:(?:\[|%5[Bb]|%255[Bb])[^\]%&=]{0,8}(?:\]|%5[Dd]|%255[Dd]))?(?:=|%3[Dd]|%253[Dd]|\\u003[Dd]|\\x3[Dd]|&#0*61;|&#[xX]0*3[Dd];|&equals;)`;
const DL_PHP_KEY_PARAM = new RegExp(DL_PHP_SEP + DL_PHP_KEY_EQ, "i");
const DL_PHP_KEY_VALUE = new RegExp(
  DL_PHP_SEP +
    DL_PHP_KEY_EQ +
    String.raw`((?:\\\/|%(?!26|3[Ff])[0-9A-Fa-f]{2}|\\u(?!00(?:26|3[Ff]))[0-9A-Fa-f]{4}|\\x(?!26|3[Ff])[0-9A-Fa-f]{2}|[^&?%\\"'\s<>#])+)`,
  "gi",
);
/** 查询串里的分隔符（不含开头）：引号里有原样空白时，空白后面清到最后一个带分隔符的那一串为止 */
const DL_PHP_INNER_SEP_SRC = String.raw`(?:&(?:amp;)?|&#0*38;|&#[xX]0*26;|\\u0026|\\x26|%26|%2526|${DL_PHP_LEFT}${DL_PHP_NAME})`;
const DL_PHP_INNER_SEP = new RegExp(DL_PHP_INNER_SEP_SRC, "i");
/** 以分隔符（后面可以跟 %20、+ 这类空格）结尾：下一串是参数名（PHP 会去掉参数名前面的空格，`&amp; k=` 也是 k） */
const ENDS_WITH_SEP = new RegExp(
  DL_PHP_INNER_SEP_SRC + String.raw`(?:%20|%2520|%2[Bb]|%09|\+|\\u0020|\\x20|&#0*32;|&nbsp;)*$`,
  "i",
);
/** 片段的 #：&#38;、&#X26;、&#00000061; 这类实体里的 # 不算 */
const FRAGMENT = /#(?![xX]?[0-9A-Fa-f]+;)/g;
/** 往左找地址开头时遇到这些就停：它们（或它们前面的）就是包着地址的东西 */
const OPENERS: readonly { open: string; close: string }[] = [
  { open: "&quot;", close: "&quot;" },
  { open: "&#34;", close: "&#34;" },
  { open: "&#034;", close: "&#034;" },
  { open: "&#x22;", close: "&#x22;" },
  { open: "&apos;", close: "&apos;" },
  { open: "&#39;", close: "&#39;" },
  { open: "&#039;", close: "&#039;" },
  { open: "&#x27;", close: "&#x27;" },
  { open: "\\u0022", close: "\\u0022" },
  { open: '\\"', close: '\\"' },
  { open: "\\'", close: "\\'" },
  { open: '"', close: '"' },
  { open: "'", close: "'" },
  // 括号只在后面紧跟着地址开头时算（url(/dl.php…)、[x](https://…)）；/a(b)/dl.php 里的不算
  { open: "(", close: ")" },
];
const PLAIN_END = /[\s<>]/g;
/**
 * 地址里面会出现的字符：紧挨在这些字符后面的引号，后面又不是地址开头时，是地址里的（/it's/、a'b），不是包着地址的；
 * 后面是地址开头（return"/dl.php…"、+"https://…"）时照样算包着地址的
 */
const URL_INNER = /[\w/.%~+-]/;
/** 地址开头：协议、/、\/、./、../、dl.php */
const ADDRESS_START = /(?:[a-z][a-z0-9+.-]{0,31}:|\/|\\\/|\.{1,2}\/|dl\.php)/iy;
/** 原样的 dl.php?：编码的里层地址里又原样嵌着一个时，到它为止，它自己另算一段 */
const RAW_DL_PHP = /(?<![\w.-])dl\.php\/?\?/;
/** 以等号结尾（参数名后面紧跟着收尾的引号，值在引号外面：…&c_secure_pass='值'） */
const ENDS_WITH_EQ = /(?:=|%3[Dd]|&#0*61;|&#[xX]0*3[Dd];|&equals;)$/;
/** 前缀的问号是编码的（%3F、%253F）：里面的地址的分隔符也是编码的，在外层的查询串里时原样的 & 是外层地址的，查询串到这里为止 */
const ENCODED_QUERY = /^(?:%3[Ff]|%253[Ff])$/;

type Segment = { start: number; queryStart: number; end: number };

/**
 * 文本里每个 dl.php 地址（从 dl.php 到收尾之前）；收尾见上面的说明。wholeValue：整段文字就是一个已经解出来的值
 * （JSON 里的字符串），前面没有包着它的引号时清到值的结尾，不在空白处停
 */
function dlPhpSegments(text: string, wholeValue = false): Segment[] {
  const segments: Segment[] = [];
  const nextClose = new Map<string, number>(); // 收尾 → 下一次出现的位置（-1：后面没有了）
  const findClose = (close: string, from: number): number => {
    const cached = nextClose.get(close);
    if (cached !== undefined && (cached === -1 || cached >= from)) return cached;
    let at = text.indexOf(close, from);
    // 引号前面连着的反斜杠个数决定它是不是真的收尾：原样的 "、&quot; 这类实体、\u0022 要偶数个（\\" 是转义的反斜杠加
    // 收尾，\&quot; 解出来是转义的引号）；转义的 \" 是再里一层的字符串的收尾，反斜杠（连同它自己的那个）要 1、5、9……个，
    // 3、7……个是那一层里转义的引号
    const isReal = (pos: number): boolean => {
      const escaped = close === '\\"' || close === "\\'";
      const q = escaped ? pos + 1 : pos;
      let n = 0;
      while (q - 1 - n >= 0 && text[q - 1 - n] === "\\") n++;
      return escaped ? n % 4 === 1 : n % 2 === 0;
    };
    while (at > 0 && !isReal(at)) at = text.indexOf(close, at + 1);
    nextClose.set(close, at);
    return at;
  };
  let plainCache = -2;
  const findPlainEnd = (from: number): number => {
    if (plainCache !== -2 && (plainCache === -1 || plainCache >= from)) return plainCache;
    PLAIN_END.lastIndex = from;
    const m = PLAIN_END.exec(text);
    plainCache = m ? m.index : -1;
    return plainCache;
  };
  let fragmentCache = -2;
  const findFragment = (from: number): number => {
    if (fragmentCache !== -2 && (fragmentCache === -1 || fragmentCache >= from))
      return fragmentCache;
    FRAGMENT.lastIndex = from;
    const m = FRAGMENT.exec(text);
    fragmentCache = m ? m.index : -1;
    return fragmentCache;
  };
  let floor = 0; // 往左找不越过上一段的结尾
  const re = new RegExp(DL_PHP_START.source, "gi");
  for (let m = re.exec(text); m; m = re.exec(text)) {
    const queryStart = m.index + m[0].length;
    // 往左找地址的开头
    let i = m.index;
    let opener: { open: string; close: string } | undefined;
    while (i > floor) {
      const ch = text[i - 1];
      if (/[\s<>]/.test(ch)) break;
      const found = OPENERS.find((o) => text.endsWith(o.open, i));
      if (found) {
        ADDRESS_START.lastIndex = i;
        const startsAddress = ADDRESS_START.test(text);
        const before = i - found.open.length > 0 ? text[i - found.open.length - 1] : "";
        if (found.open === "(" ? startsAddress : startsAddress || !URL_INNER.test(before)) {
          opener = found;
          break;
        }
      }
      i--;
    }
    const addressStart = i;
    let end = -1;
    let quoted = false;
    if (opener?.close === ")") {
      // 括号：到配对的右括号为止，不越过空白和尖括号（地址里的 a(1) 不算收尾）
      const limit = wholeValue ? -1 : findPlainEnd(queryStart);
      for (let depth = 0, j = queryStart; j < (limit === -1 ? text.length : limit); j++) {
        if (text[j] === "(") depth++;
        else if (text[j] === ")") {
          if (depth === 0) {
            end = j;
            break;
          }
          depth--;
        }
      }
    } else if (opener) {
      end = findClose(opener.close, queryStart);
      quoted = end !== -1;
    }
    const closeAt = quoted ? end : -1;
    if (end === -1 && wholeValue) {
      // 解出来的值（JSON 里的地址、页面地址）就是一对引号里的内容
      end = text.length;
      quoted = true;
    } else if (end === -1) {
      const plain = findPlainEnd(queryStart);
      end = plain === -1 ? text.length : plain;
      // 空白前面是分隔符（&amp; k=…、dl.php? k=…）：后面那一串是参数名（PHP 会去掉参数名前面的空格），接着清
      let word = queryStart;
      while (
        end < text.length &&
        /\s/.test(text[end]) &&
        (/^\??$/.test(text.slice(word, end)) || ENDS_WITH_SEP.test(text.slice(word, end)))
      ) {
        let j = end;
        while (j < text.length && /\s/.test(text[j])) j++;
        if (j === text.length || text[j] === "<" || text[j] === ">") break;
        const next = findPlainEnd(j);
        word = j;
        end = next === -1 ? text.length : next;
      }
      // 清到空白、尖括号为止时，紧挨着的收尾引号留着（属性、字符串不至于没了结尾）
      while (end > queryStart && (text[end - 1] === '"' || text[end - 1] === "'")) end--;
    }
    // 片段的 # 后面不发给站点：到这里为止，后面接着找别的 dl.php
    const fragment = findFragment(queryStart);
    if (fragment !== -1 && fragment < end) end = fragment;
    // 编码的里层地址在外层的查询串里（前面有原样的 ?，或者紧接着上一个地址）：到外层的原样 & 为止。
    // 在外层的路径里（/r/https%3A%2F%2F…dl.php%3Fk%3D…&d=…）时 & 还是里层的
    if (
      ENCODED_QUERY.test(m[0].slice(m[0].search(/%(?:25)?3[Ff]$/))) &&
      ((addressStart === floor && floor > 0) || text.slice(addressStart, m.index).includes("?"))
    ) {
      const query = text.slice(queryStart, end);
      const outer = query.indexOf("&");
      // 外层的 & 前面原样嵌着另一个 dl.php?：到它为止，它自己另算一段（它的参数是原样的）
      const nested = query.search(RAW_DL_PHP);
      if (nested !== -1 && (outer === -1 || nested < outer)) end = queryStart + nested;
      else if (outer !== -1) end = queryStart + outer;
    }
    // 引号里有原样的空白：空白后面一串一串往后看，带分隔符的串、紧跟在分隔符后面的串（参数名）算地址里的，
    // 清到最后一个这样的串为止；再后面的说明文字和 c_secure_pass='…' 这类名字留着。上面先截短，这里只扫这一段
    const ws = quoted ? text.slice(queryStart, end).search(/\s/) : -1;
    if (ws !== -1) {
      const first = text.slice(queryStart, queryStart + ws);
      let afterSep = /^\??$/.test(first) || ENDS_WITH_SEP.test(first);
      let keep = queryStart + ws;
      for (const run of text.slice(queryStart + ws, end).matchAll(/\s+(\S+)/g)) {
        if (afterSep || DL_PHP_INNER_SEP.test(run[1]))
          keep = queryStart + ws + run.index + run[0].length;
        afterSep = ENDS_WITH_SEP.test(run[1]);
      }
      end = keep;
    }
    // 清到了收尾，收尾前面是「名字=」、收尾后面紧跟着一串引号包着的值（…&c_secure_pass='值'、…&token=&quot;值&quot;）：
    // 值也清掉，到同一种收尾的下一次出现为止（不越过空白和尖括号）。收尾后面是 +、, 这类运算符时是字符串拼接，不动
    if (
      end === closeAt &&
      opener &&
      ENDS_WITH_EQ.test(text.slice(queryStart, end)) &&
      /[\w%~.-]/.test(text[end + opener.close.length] ?? "")
    ) {
      const after = end + opener.close.length;
      const next = findClose(opener.close, after);
      const limit = findPlainEnd(after);
      if (next > after && (limit === -1 || next < limit)) end = next;
    }
    segments.push({ start: m.index, queryStart, end });
    floor = end;
    re.lastIndex = Math.max(end, queryStart);
  }
  return segments;
}

/** 文本里带 k 参数的 dl.php 地址（HDCiTY 的 DirectLink）里 k 的值；脱敏以后应当一个都没有 */
export function dlPhpKeyValues(text: string, wholeValue = false): string[] {
  return dlPhpSegments(text, wholeValue).flatMap(({ queryStart, end }) =>
    [...text.slice(queryStart, end).matchAll(DL_PHP_KEY_VALUE)].map((k) => k[1]),
  );
}

function redactDlPhpQuery(text: string, wholeValue = false): string {
  let out = "";
  let last = 0;
  for (const { queryStart, end } of dlPhpSegments(text, wholeValue)) {
    if (!DL_PHP_KEY_PARAM.test(text.slice(queryStart, end))) continue;
    out += text.slice(last, queryStart) + "REMOVED";
    last = end;
  }
  return out + text.slice(last);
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

export function sanitizeHtml(html: string): string {
  // 带引号的凭据值（var passkey = "…"、{"token": "…"}、Passkey: 值）先按名字清：DirectLink 那一遍万一把名字吞掉，
  // 值也不会留下（后面照常再清一遍）
  let sanitized = html
    .replace(SCRIPT_SECRET, "$1$2$3REMOVED$3")
    .replace(LABELLED_TEXT_FIRST, "$1REMOVED");
  // HDCiTY 的 DirectLink 接着清：DirectLink 嵌在 passkey=、token=、sign= 这类参数值里时，按参数名的规则先换掉了
  // dl.php 前缀，k 的值就留下了
  sanitized = redactDlPhpQuery(sanitized);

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
  // 地址里嵌着没编码的 DirectLink（go.php?url=https://h/dl.php?k=…&d=…）：先整串清，不然 d、u 会被当成外层地址的参数留下。
  // 清完照常走下面的步骤（用户名、密码、外层参数照样清）
  const input = redactDlPhpQuery(raw, true);
  let url: URL;
  try {
    url = new URL(input);
  } catch {
    return sanitizeHtml(input);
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
    [...url.searchParams.keys()].some((name, index) => {
      // PHP 会去掉参数名前面的空格、把 k[] 读成 k；第一个参数名可以多一个 ?（dl.php??k=）
      const bare = name.replace(/^\s+/, "").replace(/\[\]$/, "").toLowerCase();
      return bare === "k" || (index === 0 && bare === "?k");
    })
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
    // 解出来的字符串以地址开头、不含尖括号时，整个值就是一对引号里的内容：值里的空格后面带分隔符的参数照样清掉，
    // 后面的说明文字留着；是 HTML 片段或一段说明文字时照正文清（空白、尖括号处停，后面别的链接、文字留着）
    const isAddress =
      /^(?:[a-z][a-z0-9+.-]*:|\/|\.{1,2}\/|dl\.php)/i.test(value) && !/[<>]/.test(value);
    return sanitizeHtml(redactDlPhpQuery(value, isAddress));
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
  return format === "json" ? sanitizeJsonText(text) : sanitizeHtml(text);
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
