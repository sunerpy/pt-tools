import { SENSITIVE_PATTERNS } from "../../core/constants";
import type { CollectedFacts, PageFormat, UserIdentity } from "../../core/types";

/**
 * 参数名、表单字段名、JSON 字段名等于这些时，值换成 REMOVED，名字本身留着（适配时要看结构）。
 * 地址里的凭证（RSS 的 passkey、HDDolby 的 downhash、Gazelle 的 torrent_pass、签名下载链接的 hash 等）都在这里。
 */
const SENSITIVE_NAME =
  /^(passkey|authkey|apikey|api_key|rsskey|key|token|access_token|refresh_token|auth|auth_token|secret|sign|signature|downhash|hash|cuhash|torrent_pass|tp|sid|sessionid|phpsessid|csrf|csrf_token|csrftoken|_csrf|xsrf|xsrf_token|_token|nonce|password|passwd|pwd|c_secure_uid|c_secure_pass|c_secure_tracker_ssl|c_secure_login)$/i;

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
 * 地址清到哪里：先定下不能越过的地方——片段的 #（&#38;、&#38k 这类数字实体里的 # 不算，&#chapter 算，# 后面不发给站点）；
 * 编码的里层地址（%3F 开头）在外层的查询串里时，外层原样的 &（&#37; 这类别的实体不算）和里面原样嵌着的 dl.php?（它另算一段）。
 * 再从 dl.php 往左找（不越过空白、尖括号和上一个地址），看包着它的是什么：
 * - 引号（"、'、转义的 \" \'、&quot; 这类实体、JSON 的 \u0022）：清到同一种收尾为止，收尾本身留着；前面连着奇数个反斜杠的
 *   收尾是转义的，不算。紧挨在字母、/ 这类地址字符后面的引号（return"…"、/users'/）要后面是地址开头（协议、/、相对路径直到
 *   dl.php）、收尾在同一行里、收尾后面接着的不是查询串（"&k=…；&&、==、"…"? 的三元运算符不算）才算；单引号一类还要前面连着的
 *   地址字符里没有 /、
 *   收尾后面到空白之前没有「&名字=」（Players');&k=…），不然接着往左找。上一段截短在这对引号里时，这一段也算在里面。
 *   真的是标签属性（<标签 完整的属性… 名字="）的 href、src、data、xlink:href 这类值本身就是地址，清到收尾为止。别的引号里有空白时一串一串看（认之前先解开实体）：带分隔符的串、
 *   紧跟在分隔符或等号后面的串算地址里的，遇到另一个地址（https://…、//、www.、/路径?x、文件名.扩展名?x）就停，遇到另一个原样的
 *   dl.php 时清到它前面；清到最后一个算地址里的串为止，后面的说明文字和别的「名字=值」留着；
 * - 左括号（后面是地址开头、又没在路径里配对时，url(/dl.php…)、[x](https://…)）：清到配对的右括号为止，不越过空白和尖括号；
 *   等号后面引号包着的值（n=&quot;x)&quot;、n='a)'，最多 8 个）里的括号不算，别的双引号（字符串的收尾）处停；
 * - 找不到包着它的东西，或收尾找不到：清到原样的空白或尖括号为止，紧挨着的收尾单引号留着。不带引号的属性值（href=/dl.php…、
 *   href = /dl.php…，前面是完整的标签和属性）到此为止；正文里后面接着的不是查询串的双引号（"、\"、&quot;）也是结尾
 *   （n="x"&k=… 的引号在地址里，");ui.add(… 的不在；等号后面紧跟的引号是值的开头，n="电影 2024"&k=… 到下一个引号之前什么
 *   字符都可以；引号后面紧跟 ) ; , : } 这类、又正在收尾这一行前面开始的字符串时是结尾），
 *   空白后面接着清的有四种：
 *   前面是分隔符、后面是参数名加等号（&amp; k=…、&amp; kk=…）；前面是等号、后面是不带引号的值（k=\n值&d=…）；后面以分隔符开头、
 *   接着参数名加等号（\n&amp;u=…）；隔着最多 8 串说明，以分隔符结尾的一串后面是 DirectLink 自己的参数（k=K 说明 &amp; d=…，
 *   这一段已经有 k 或者接上的就是 k）。引号里一串一串看时，以分隔符结尾的说明后面的 DirectLink 参数也算。
 *   清到「&多个字母的名字=」为止时，名字留在段外交给按名字的规则。
 *   解出来的值（wholeValue）按一对引号里的内容算；页面地址先去掉 \t \n \r（浏览器解析地址时也去掉）；
 * - 清到了引号收尾、收尾前面是「名字=」：收尾后面紧跟着只有地址字符的值（…&c_secure_pass='值'）、下一个同类收尾在截断处之前时
 *   值也清掉；值清不到（.concat(、-1、in(o)?、值里有空格）时，多个字母的名字留在段外，交给按名字的规则。
 * 这样同一行里 DirectLink 后面的别的字段、别的链接都留着；按包着它的东西判断，也就不用分辨它在 HTML 属性、脚本还是 JSON 里。
 *
 * - dl.php 前面：不是字母数字、点、横线（xdl.php 不算），或是编码的非字母数字字符（%2F、%3D、\u0022、\x2f 这类；%78 不算）；
 *   后面可以带一个斜杠；问号：?、%3F、%253F、\u003f、\x3f、&#63;、&#x3f;
 * - k 参数（认之前先解开数字实体（分号可以没有）和 &amp;，去掉 \t \n \r 和 \\n 这类转义）：分隔符是查询串开头（可以多一个 ?）、&、&#38;、&#x26;、
 *   %26、%2526、\u0026、\x26，或嵌在值里的另一个 dl.php?；k 写成 k、%6B、\u006b、\x6b，前面可以有空格（%20、+、%2B、%2520，
 *   PHP 会去掉），后面可以跟 []（%5B%5D、%255B%255D）；等号写成 =、%3D、%253D、\u003d、\x3d、&equals;
 * - 只扫一遍：每种收尾、截断处下一次出现的位置记下来重复用，找收尾不越过截断处，很长的怪输入也是线性的
 */
const DL_PHP_ENC_NONWORD = String.raw`(?:2[0-9A-Ca-cFf]|3[A-Fa-f]|40|5[B-Eb-e]|60|7[B-Fb-f])`;
const DL_PHP_LEFT = String.raw`(?:(?<=%(?:25)?${DL_PHP_ENC_NONWORD})|(?<=\\u00${DL_PHP_ENC_NONWORD})|(?<=\\x${DL_PHP_ENC_NONWORD})|(?<![\w.-]))`;
const DL_PHP_NAME = String.raw`dl\.(?:<wbr\b[^<>]{0,64}>)?php(?:\/|\\\/|%2[Ff]|%252[Ff]|\\u002[Ff]|\\x2[Ff])?(?:<wbr\b[^<>]{0,64}>)?(?:\?|%3[Ff]|%253[Ff]|\\u003[Ff]|\\x3[Ff]|&#0*63;|&#[xX]0*3[Ff];)`;
const DL_PHP_START = new RegExp(DL_PHP_LEFT + DL_PHP_NAME, "gi");
const DL_PHP_ANY = new RegExp(DL_PHP_LEFT + DL_PHP_NAME, "i");
const DL_PHP_SEP = String.raw`(?:^\??|&(?:amp;)?|&#0*38;|&#[xX]0*26;|\\u0026|\\x26|%26|%2526|${DL_PHP_LEFT}${DL_PHP_NAME})`;
const DL_PHP_KEY_EQ = String.raw`(?:%20|%2520|%2[Bb]|%09|\+|\s|\\u0020|\\x20|&#0*32;|&nbsp;)*(?:k|%6[Bb]|\\u006[Bb]|\\x6[Bb])(?:(?:\[|%5[Bb]|%255[Bb])[^\]%&=]{0,8}(?:\]|%5[Dd]|%255[Dd]))?(?:=|%3[Dd]|%253[Dd]|\\u003[Dd]|\\x3[Dd]|&#0*61;|&#[xX]0*3[Dd];|&equals;)`;
const DL_PHP_KEY_PARAM = new RegExp(DL_PHP_SEP + DL_PHP_KEY_EQ, "i");
/** 以 k 参数开头（k=、%6B=、 k[]=） */
const DL_KEY_START = new RegExp(`^${DL_PHP_KEY_EQ}`, "i");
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
/** 以等号结尾：下一串是值（k=\n值、…&c_secure_pass='值'） */
const ENDS_WITH_EQ = /(?:=|%(?:25)?3[Dd]|\\u003[Dd]|\\x3[Dd]|&#0*61;|&#[xX]0*3[Dd];|&equals;)$/;
/** 正文里空白前面是分隔符时，后面这一串要像参数名加等号（k=、%6B=、k[]=、k%5B%5D=、kk=）才接着清 */
const PARAM_START = new RegExp(
  String.raw`^(?:%20|%2520|%2[Bb]|\+)*(?:[\w.~%+-]|\\u[0-9A-Fa-f]{4}|\\x[0-9A-Fa-f]{2}){1,64}?(?:(?:\[|%5[Bb]|%255[Bb])[^\]%&=]{0,8}(?:\]|%5[Dd]|%255[Dd]))?(?:=|%(?:25)?3[Dd]|\\u003[Dd]|\\x3[Dd]|&equals;)`,
);
/**
 * 片段的 #：&#38;、&#X26;、&#00000061; 这类实体里的 # 不算；&#38k 这种不带分号的数字实体浏览器也认，也不算。
 * &# 后面不是数字、也不是 x 加十六进制数字（&#&k=、&#chapter）时 # 是片段（截在 & 前面）
 */
const FRAGMENT = /(?<!&)#(?![xX]?[0-9A-Fa-f]+;)|&#(?!\d|[xX][0-9A-Fa-f])/g;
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
  { open: "`", close: "`" },
  // 括号只在后面紧跟着地址开头、又没在路径里配对时算（url(/dl.php…)、[x](https://…)）；/a(b)/dl.php 里的不算
  { open: "(", close: ")" },
];
/** 正文里地址的结尾：空白、尖括号；<wbr> 只是换行的机会，地址照样接着（…dl.php?k=…<wbr>&amp;d=…） */
const PLAIN_END = /[\s<>]/g;
/** <wbr>（可以带属性、里面可以换行）：只是换行的机会，正文里的地址照样接着 */
const WBR_TAG = /^<wbr\b[^<>]{0,256}>/i;
/**
 * 没有引号包着时，最后一个「&名字=」后面的双引号（或转义的 \"、&quot;）也是地址的结尾：「"复制 https://…dl.php?k=…";var b」。
 * 引号后面还有「&名字=」（d=&quot;x&quot;&amp;k=…）时引号在地址里
 */
const PLAIN_QUOTE = /\\?"|&quot;|&#0*34;|&#[xX]0*22;/g;
const PLAIN_QUOTE_ONE = new RegExp(PLAIN_QUOTE.source);

/** 解开实体以后的「&名字=」（%26、\u0026、\x26 也算分隔符，名字可以带 %XX、\uXXXX 和前面的空格） */
/** 原文里的「&名字=」：分隔符、名字、等号的各种写法（实体、%XX、\uXXXX、\xXX）都认 */
const RAW_PARAM = new RegExp(
  String.raw`(?:&(?:amp;)?|&#0*38(?!\d);?|&#[xX]0*26(?![0-9A-Fa-f]);?|%26|%2526|\\u0026|\\x26)(?:%20|%2520|\+|\s)*` +
    String.raw`(?:[\w.~-]|%[0-9A-Fa-f]{2}|\\u[0-9A-Fa-f]{4}|\\x[0-9A-Fa-f]{2}|&#0*[1-9]\d{0,6}(?!\d);?|&#[xX]0*[1-9A-Fa-f][0-9A-Fa-f]{0,5}(?![0-9A-Fa-f]);?){1,40}` +
    String.raw`(?:\[[^\]]{0,8}\]|%5[Bb][^&=]{0,8}%5[Dd])?(?:=|%(?:25)?3[Dd]|\\u003[Dd]|\\x3[Dd]|&#0*61;?|&#[xX]0*3[Dd];?|&(?:amp;)*equals;)`,
  "gi",
);
/**
 * 正文里双引号后面接着的还是查询串：值（地址里会有的字符、{}[]，可以再有一个收尾引号）后面紧跟「&名字=」
 */
const QUOTE_CONTINUES = new RegExp(
  String.raw`^(?:[\w%~.!*+,:@/$=[\]{}-]|"|&quot;|&#0*34;|&#[xX]0*22;|\\"){0,2048}` +
    `(?:${RAW_PARAM.source})`,
  "i",
);
/**
 * 等号后面紧跟的双引号是值的开头（n="电影"&k=…、n=&quot;a?b&quot;&amp;d=…、n="[HD]x"、n="电影 2024"）：到下一个双引号之前
 * 什么字符都可以（不越过换行和尖括号，可以有空格），那个引号后面紧跟「&名字=」就还在地址里；值不以空白开头（"…?id=" + b）
 */
const QUOTED_VALUE_CONTINUES = new RegExp(
  String.raw`^(?!\s)[^\n\r<>"]{0,2048}?(?:"|&quot;|&#0*34;|&#[xX]0*22;|\\")(?:${RAW_PARAM.source})`,
  "i",
);
/**
 * 引号后面紧跟这些字符时可能是字符串的收尾（");location…、",sort="&k=…、"},{s:"&k=…、"?a:"&k=…、"+b;c="&k=…、"===x[…、
 * "!==x）：这一行里这个引号正在收尾一个字符串时就不往后接
 */
const AFTER_CLOSING_QUOTE = /^[);,.:}\]?+|&=!]/;
/** 单引号一类收尾以后紧跟这些时是字符串的结尾（'…?id=1',{…、content:'…'}）；& = 不算（n='x'&k=… 是值） */
const AFTER_CLOSING_APOS = /^[);,.:}\]?+|!]/;
/** HTML 标签的开头（<p、</p、<!--）：数字符串时整个标签跳过，属性里的引号不算 */
const TAG_START = /^<\/?[A-Za-z!][\w:-]*(?=[\s/>])/;
/** DirectLink 自己的一个字母的参数名：k、d、u、v、c、t，也认 %64、%2564、\u0064、\x64 这类写法（PHP 会解开） */
const DL_LETTER = String.raw`(?:[kduvct]|%(?:25)?(?:6[34Bb]|7[4-6])|\\u00(?:6[34Bb]|7[4-6])|\\x(?:6[34Bb]|7[4-6]))`;
/** 括号里认的实体引号（只看开头） */
const PAREN_QUOTE_ENTITY = /^(?:&(?:quot|apos|#0*3[49]|#[xX]0*2[27]);|%(?:25)?2[27])/;
/**
 * 看起来是真凭据的 k 参数：分隔符（原样、实体、%26、\u0026）、k（也认 %6B、实体）、等号，再跟 16 个字符以上的长值。边界拿不准的
 * 地方（引号是不是字符串收尾、空行后面是不是另一段）用它取舍：后面有这样的长 k 就当成同一个地址一起清；k=sort、k=title 这类
 * 短词留着
 */
// 实体写法前面可以多套几层 &amp;（&amp;#38k=），分号可以没有
const LONG_ENT = (body: string): string => String.raw`&(?:amp;)*#${body}`;
const LONG_KEY_PARAM = new RegExp(
  String.raw`(?:\?|%(?:25)?3[Ff]|${LONG_ENT("0*63;?")}|${LONG_ENT("[xX]0*3[Ff];?")}|&(?:amp;)*(?!#|nbsp;|equals;)|${LONG_ENT("0*38;?")}|${LONG_ENT("[xX]0*26;?")}|%(?:25)?26|\\u0026|\\x26)` +
    String.raw`(?:\s|%(?:25)?20|%(?:25)?2[Bb]|%(?:25)?09|\+|\\u0020|\\x20|${LONG_ENT("0*32;?")}|&(?:amp;)*nbsp;)*` +
    String.raw`(?:k|%(?:25)?6[Bb]|\\u006[Bb]|\\x6[Bb]|${LONG_ENT("0*107;?")}|${LONG_ENT("[xX]0*6[Bb];?")})` +
    String.raw`(?:\[[^\]]{0,8}\]|%(?:25)?5[Bb][^&=]{0,8}%(?:25)?5[Dd])?` +
    String.raw`(?:=|%(?:25)?3[Dd]|\\u003[Dd]|\\x3[Dd]|${LONG_ENT("0*61;?")}|${LONG_ENT("[xX]0*3[Dd];?")}|&(?:amp;)*equals;)` +
    String.raw`(?:["'\x60]|\\["']|&(?:amp;)*(?:quot|apos);|${LONG_ENT("0*3[49];?")})?[\w%~.+/=-]{16}`,
  "gi",
);
const LONG_KEY_PARAM_ONE = new RegExp(LONG_KEY_PARAM.source, "i");
/** DirectLink 自己的参数（原文里的写法）：已经有长 k 的地址后面还有它们时，拿不准的引号不当收尾 */
const DL_LETTER_RAW =
  /(?:&(?:amp;)*|&#0*38;|&#[xX]0*26;|%(?:25)?26|\\u0026|\\x26)(?:\s|%20|\+)*(?:[kduvct]|%(?:25)?(?:6[34Bb]|7[4-6]))(?:\[[^\]]{0,8}\]|%5[Bb][^&=]{0,8}%5[Dd])?(?:=|%(?:25)?3[Dd]|&#0*61;)/gi;
/** 以 DirectLink 自己的一个字母的参数名加等号结尾（解开实体以后） */
const ENDS_WITH_DL_LETTER_EQ =
  /(?:^|[?&;])(?:[kduvct]|%(?:25)?(?:6[34Bb]|7[4-6]))(?:\[[^\]]{0,8}\]|%(?:25)?5[Bb][^&=]{0,8}%(?:25)?5[Dd])?(?:=|%(?:25)?3[Dd])$/i;
/** 最后一个参数的值包在引号里（…&k="长值"）：值后面紧跟引号，再后面是空白、尖括号或结尾 */
const QUOTED_LAST_VALUE =
  /^(?!\s)[^\s<>"]{1,2048}?(?:"|&quot;|&#0*34;|&#[xX]0*22;|\\")(?![\w%~+/=-])/;
/** 引号包着的长值到同一行里的收尾引号为止（值里可以有空格：&k="长值 说明"） */
const LONG_VALUE_TO_QUOTE = /^[^\n\r<>"]{1,2048}?(?:"|&quot;|&#0*34;|&#[xX]0*22;|\\")/;
/** 以 DirectLink 自己的参数开了一个引号值、还没收尾（解开实体以后：&k="长值、?d='值） */
const OPEN_QUOTED_DL_VALUE =
  /(?:^|[?&;])(?:[kduvct]|%(?:25)?(?:6[34Bb]|7[4-6]))(?:\[[^\]]{0,8}\])?="[^"]*$/i;
/** 正则字面量：/…/ 加标志，里面的 \/ 和 […] 里的 / 不算结尾 */
const REGEX_LITERAL = /^\/(?![*/])(?:\\.|\[(?:\\.|[^\]\\\n])*\]|[^/\\[\n])+\/[a-z]*/;
/** 尖括号：往后找长 k 时不越过它 */
const ANGLE = /[<>]/g;
/** 实体写的双引号（只看开头） */
const DQ_ENTITY = /^(?:&quot;|&#0*34;|&#[xX]0*22;)/;
/** 解开实体以后以 DirectLink 自己的参数名开头（k=、d=、u[]=） */
const DL_LETTER_START = new RegExp(
  String.raw`^(?:%20|\+)*${DL_LETTER}(?:\[[^\]]{0,8}\]|%5[Bb][^&=]{0,8}%5[Dd])?(?:=|%3[Dd]|\\u003[Dd]|\\x3[Dd])`,
  "i",
);
/** 解开实体以后的 DirectLink 自己的参数（k、d、u、v、c、t，前面是分隔符） */
const DL_LETTER_PARAM = new RegExp(
  String.raw`(?:&|%26|\\u0026|\\x26)(?:%(?:25)?20|%(?:25)?2[Bb]|%(?:25)?09|\+|\s|\\u0020|\\x20)*${DL_LETTER}(?:\[[^\]]{0,8}\]|%5[Bb][^&=]{0,8}%5[Dd])?(?:=|%3[Dd]|\\u003[Dd]|\\x3[Dd])`,
  "i",
);
/** 以分隔符开头、接着 DirectLink 自己的参数（&d=、& k=、%26%20u=）的一串 */
const SEP_THEN_DL_LETTER = new RegExp(`^${DL_LETTER_PARAM.source}`, "i");
const DECODED_PARAM =
  /(?:&|%26|\\u0026|\\x26)(?:%20|\+|\s)*(?:[A-Za-z0-9_.~-]|%[0-9A-Fa-f]{2}|\\u[0-9A-Fa-f]{4}|\\x[0-9A-Fa-f]{2}){1,40}(?:\[[^\]]{0,8}\]|%5[Bb][^&=]{0,8}%5[Dd])?(?:=|%3[Dd]|\\u003[Dd]|\\x3[Dd])/i;
/** 地址里不会有的：尖括号、换行。紧挨在地址字符后面的引号，收尾之前出现了这些就不算包着地址的 */
const QUOTE_BREAK = /[<>\n]/g;
/**
 * 地址里面会出现的字符：紧挨在这些字符后面的引号（return"…"、/users'/、it's）不一定包着地址。后面是地址开头
 * （协议、/、./、相对路径直到 dl.php）、收尾在同一行里、收尾后面不是字母数字、%、~、/ 时才算包着地址的；
 * 不是的话接着往左找（/it's/dl.php?n=it's… 的两个撇号不是一对）
 */
const URL_INNER = /[\w/.%~+-]/;
/** 单引号一类：路径里的撇号（/users'/、/it'/）常见，前面连着的地址字符里有 / 时不算包着地址的；双引号一类不会出现在路径里 */
const APOSTROPHES = new Set(["'", "\\'", "&apos;", "&#39;", "&#039;", "&#x27;"]);
/** 收尾后面紧跟着的还是查询串（it's&k=…、O'Brien&u=…、'/dl.php?）：这个收尾在地址里；'screen;、"in m 不算 */
const CLOSE_CONTINUES = /^[\w%~.\/-]*(?:&(?!&)|=(?!=)|\?|#|%26|%3[Dd]|%3[Ff]|\\u0026|\\x26)/;
/** 双引号一类的收尾后面接着查询串：只认分隔符和等号（"…"?a:b 的 ? 是三元运算符） */
const CLOSE_CONTINUES_DQ = /^[\w%~.\/-]*(?:&(?!&)|=(?!=)|%26|%3[Dd]|\\u0026|\\x26)/;
/** 单引号一类的收尾后面、到空白之前又出现了「&名字=」（n=Players');&k=…）：这个收尾也在地址里 */
const APOS_CONTINUES =
  /^[^\s<>"'{}]{0,96}?(?<!&)(?:&(?:amp;)?|&#0*38;?|&#[xX]0*26;?|%26|\\u0026|\\x26)(?!&)[A-Za-z][\w%[\]]{0,40}=(?!=)/i;
/** 地址开头：协议、/、\/、./、../、dl.php，或者从这里到 dl.php 都是路径字符（assets/dl.php） */
const ADDRESS_START = /(?:[a-z][a-z0-9+.-]{0,31}:|\/|\\\/|\.{1,2}\/|dl\.php)/iy;
const RELATIVE_PATH = /^[\w.~%/-]*$/;
/** 原样的 dl.php?（问号可以是 &#63;）：编码的里层地址里又原样嵌着一个时，到它为止，它自己另算一段 */
const RAW_DL_PHP = new RegExp(
  String.raw`${DL_PHP_LEFT}dl\.php\/?(?:\?|&#0*63;|&#[xX]0*3[Ff];)`,
  "gi",
);
/** 编码的里层地址外面的原样分隔符：&、&amp;、&#38;、&#x26;；别的实体（&#37;、&lt;）不算 */
const OUTER_AMP = /&(?:amp;|#0*38;|#x0*26;|(?!#|[a-z][a-z0-9]{0,31};))/gi;
/** 正文里空白后面的一串以分隔符开头、接着一个字母的参数名（d=1 &amp;k=…）：也接着清 */
const SEP_THEN_PARAM = new RegExp(
  String.raw`^(?:&(?:amp;)?|&#0*38;|&#[xX]0*26;|\\u0026|\\x26|%26|%2526)` +
    PARAM_START.source.slice(1),
);
/** 前缀的问号是编码的（%3F、%253F）：里面的地址的分隔符也是编码的，在外层的查询串里时原样的 & 是外层地址的，查询串到这里为止 */
const ENCODED_QUERY = /^(?:%3[Ff]|%253[Ff])$/;
/** 引号里的空白与空白之间的一串 */
const QUOTED_SPACE = /\s/;
const QUOTED_WORD = /\S+/g;
/** 地址里的字符：两边都是这些、中间只隔着 \t \n \r 时是同一串 */
const JOIN_CHAR = /[\w%~.+/=:@,;-]/;
/**
 * 不在分隔符、等号后面，又以协议、//、www.、/路径、文件名.扩展名开头、第一个分隔符之前有自己的 ? 的一串是另一个地址
 * （说明文字后面的别的链接），清到它前面为止；www.x&d=… 这种没有自己的 ? 的还算这个地址的
 */
const OTHER_LINK =
  /^(?:(?:[a-z][a-z0-9+.-]{0,31}:\/\/|\/\/|www\.)[^\s&?]*(?:\?|$)|\/[^\s?&]*\?|(?:[\w.~%-]*\/)*[\w~%-]+\.[A-Za-z]{2,5}\?)/i;
/**
 * 标签开头到某个属性名和等号为止（<a title="x" href=、<a href = ）：前面的属性都完整，等号后面才是这个属性的值。
 * 脚本里的 a<b、onclick='var data=' 里的 data 都不算
 */
const TAG_ATTR_PREFIX =
  /^<[A-Za-z][\w:-]*(?:\s+(?:[#*]?[A-Za-z_:@][-\w:.@]*|\[[\w.:@-]+\]|\([\w.:@-]+\))(?:\s*=\s*(?:"[^"]*"|'[^']*'|[^\s"'<>=`]+))?)*\s+([A-Za-z_:@][-\w:.@]*)\s*=\s*$/;
/** 值本身就是地址的属性（href、src、action 这类）：引号里的空白、别的网址样式文字都是地址的一部分 */
const URL_ATTR =
  /(?:^|[\s"'<\/])(?:href|src|action|formaction|poster|cite|background|data|codebase|longdesc|manifest|xlink:href|data-original|data-[\w-]*(?:url|href|src|link))\s*=\s*$/i;
/** 「名字=」后面引号外面的值：只认地址里会有的字符 */
const OUTSIDE_VALUE = /^[\w%~.+/-]{1,512}$/;
/** 「名字=」后面的值留在引号外面时，名字是 DirectLink 自己的一个字母的参数名就不往外清 */
const TRAILING_NAME = new RegExp(
  String.raw`(?:${DL_PHP_INNER_SEP_SRC})(?:amp;)*([^&=%\\;]{2,64})(?:=|%(?:25)?3[Dd]|\\u003[Dd]|\\x3[Dd]|&#0*61;|&#[xX]0*3[Dd];|&equals;)$`,
  "i",
);

type Segment = { start: number; queryStart: number; end: number };

/**
 * 标签开头到这里是「<标签 完整的属性… 名字=」时给出这个属性名：从后往前试最近的几个「<字母」（属性值里也可能有 <）
 */
function tagAttrName(before: string): string | undefined {
  let at = before.length;
  for (let tries = 0; tries < 8;) {
    // at 是 0 时 lastIndexOf("<", -1) 还会返回 0：到头了就停，不然开头的「</」会一直重试
    at = at > 0 ? before.lastIndexOf("<", at - 1) : -1;
    if (at === -1) return undefined;
    if (!/[A-Za-z]/.test(before[at + 1] ?? "")) continue;
    tries++;
    const m = TAG_ATTR_PREFIX.exec(before.slice(at));
    if (m) return m[1];
  }
  return undefined;
}

/** 「&名字=」里的名字是多个字母（c_secure_pass），不是 DirectLink 自己的一个字母（k、k[]、 u） */
function isMultiLetterName(name: string): boolean {
  return (
    decodeForKey(name)
      .trim()
      .replace(/\[[^\]]*\]$/, "").length >= 2
  );
}

/**
 * 文本里每个 dl.php 地址（从 dl.php 到收尾之前）；收尾见上面的说明。wholeValue：整段文字就是一个已经解出来的值
 * （JSON 里的字符串、页面地址），前面没有包着它的引号时按一对引号里的内容算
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
  // 从 from 往后第一个匹配的位置（-1：没有了）；记下上一次的结果，from 在上一次的起点和结果之间时重复用（from 往回走时重新找）
  const forward = (re: RegExp): ((from: number) => number) => {
    let cache = -2;
    let cachedFrom = 0;
    return (from) => {
      if (cache !== -2 && from >= cachedFrom && (cache === -1 || cache >= from)) return cache;
      re.lastIndex = from;
      const m = re.exec(text);
      cache = m ? m.index : -1;
      cachedFrom = from;
      return cache;
    };
  };
  const findPlainEnd = forward(PLAIN_END);
  const findFragment = forward(FRAGMENT);
  const findQuoteBreak = forward(QUOTE_BREAK);
  const findOuterAmp = forward(OUTER_AMP);
  const findLongKey = forward(LONG_KEY_PARAM);
  // 「这一段前面有没有长 k」单独一个缓存：和往后找的那个交替用会每次都重新扫到结尾
  const findLongKeyBehind = forward(new RegExp(LONG_KEY_PARAM.source, "gi"));
  const findLetterParam = forward(DL_LETTER_RAW);
  const findParenDl = forward(
    /\((?:[a-z][a-z0-9+.-]{0,31}:\/\/[^\s()<>]*?|[\w/.~%-]*?)dl\.php\/?(?:\?|%(?:25)?3[Ff]|&#0*63;|&#[xX]0*3[Ff];)/gi,
  );
  const findAngle = forward(ANGLE);
  // from 到 limit 之间有没有像真凭据的长 k（见 LONG_KEY_PARAM）
  const longKeyAhead = (from: number, limit: number): boolean => {
    const at = findLongKey(from);
    return at !== -1 && at < limit;
  };
  // 引号后面同一行、尖括号之前（最多 2048 个字符）有没有长 k
  const longKeyOnLine = (from: number, limit: number): boolean => {
    const brk = findQuoteBreak(from);
    return longKeyAhead(from, Math.min(limit, brk === -1 ? text.length : brk, from + 2048));
  };
  // 同一串里的下一个引号：只在这一串里找（找不到不往后扫）
  const nextQuoteIn = (from: number, limit: number): number => {
    const at = text.slice(from, limit).search(PLAIN_QUOTE_ONE);
    return at === -1 ? -1 : from + at;
  };
  // 这一行里某个位置之前还没收尾的字符串，按脚本的规矩算：在双引号字符串里只有双引号收尾，单引号、反引号同理（'"'、`"` 里的
  // 双引号不算）；转义的 \"、实体写的 &quot; 另算奇偶。换行处重新算；夹在两个字母数字中间的撇号（it's、André's、O'Brien）
  // 不算。HTML 标签整个跳过（属性里的引号不算）；要找的位置在标签里时，从那个属性值的开头重新算（onclick='…"…"…'）。
  // 从前往后算一遍，每 2048 个字符记一个位置，往回查时从最近记下的位置接着算；每个标签的结尾只找一次
  type QuoteState = {
    pos: number;
    str: string; // 正在哪一种字符串里（" ' `，或 ""）
    so: number; // 这个字符串从哪里开始（-1：不在字符串里）
    esc: number; // 转义的 \" 写的字符串从哪里开始（-1：没有）
    ent: number; // 实体 &quot; 写的字符串从哪里开始（-1：没有）
    tag: boolean; // 正在一个标签里一个字一个字地看（要找的位置在这个标签里）
    aq: string; // 标签里正在哪一种引号包着的属性值里
    tpl: number[]; // 模板字符串的 ${…} 里：每一层里还没配对的 { 个数
    tso: number[]; // 每一层 ${…} 外面那个模板字符串从哪里开始
  };
  const QUOTE_STEP = 2048;
  const marks: QuoteState[] = [
    { pos: 0, str: "", so: -1, esc: -1, ent: -1, tag: false, aq: "", tpl: [], tso: [] },
  ];
  let last = marks[0];
  const tagEnds = new Map<number, number>(); // 标签开头 → 它的 >（-1：不是标签）
  const tagEndAt = (at: number): number => {
    let end = tagEnds.get(at);
    if (end === undefined) {
      end = -1;
      const t = TAG_START.exec(text.slice(at, at + 64));
      if (t) {
        // 到这个标签的 > 为止（属性值里的 > 不算；中间又有 < 就不算标签）
        let quote = "";
        for (let k = at + t[0].length; k < text.length; k++) {
          const c = text[k];
          if (quote) {
            if (c === quote) quote = "";
          } else if (c === '"' || c === "'") quote = c;
          else if (c === ">") {
            end = k;
            break;
          } else if (c === "<") break;
        }
      }
      tagEnds.set(at, end);
    }
    return end;
  };
  const isWordChar = (c: string | undefined): boolean =>
    c !== undefined && /[\p{L}\p{N}_]/u.test(c);
  // 夹在两个字母数字中间的撇号（it's、O'Brien）；紧跟在等号后面的（n='x'、%3D'x'）是引号
  const isApostrophe = (at: number): boolean =>
    isWordChar(text[at - 1]) &&
    isWordChar(text[at + 1]) &&
    !/(?:=|%(?:25)?3[Dd])$/.test(text.slice(Math.max(0, at - 5), at));
  const stringStateAt = (pos: number): QuoteState => {
    let lo = 0;
    let hi = marks.length - 1;
    while (lo < hi) {
      const mid = (lo + hi + 1) >> 1;
      if (marks[mid].pos <= pos) lo = mid;
      else hi = mid - 1;
    }
    // 上一次算到的位置在最近的记号和 pos 之间时从那里接着算
    const from = last.pos <= pos && last.pos >= marks[lo].pos ? last : marks[lo];
    let { pos: i, str, so, esc, ent, tag, aq } = from;
    let tpl = from.tpl.slice();
    let tso = from.tso.slice();
    const recording = lo === marks.length - 1;
    while (i < pos) {
      if (recording && i >= marks[marks.length - 1].pos + QUOTE_STEP)
        marks.push({ pos: i, str, so, esc, ent, tag, aq, tpl: tpl.slice(), tso: tso.slice() });
      const c = text[i];
      if (tag && !aq) {
        // 标签里、属性值外面：等号后面的引号是属性值的开头，从那里重新算
        if (c === ">") tag = false;
        else if ((c === '"' || c === "'") && /=\s*$/.test(text.slice(Math.max(0, i - 8), i))) {
          aq = c;
          str = "";
          so = esc = ent = -1;
        }
        i++;
        continue;
      }
      if (tag && c === aq) {
        aq = "";
        i++;
        continue;
      }
      if (c === "\n") {
        str = "";
        so = esc = ent = -1;
        tpl = [];
        tso = [];
      } else if (str === "`" && c === "$" && text[i + 1] === "{") {
        // 模板字符串里的 ${：里面按脚本算，到配对的 } 回到模板字符串里
        if (tpl.length < 8) {
          tpl.push(0);
          tso.push(so);
        }
        str = "";
        so = -1;
        i += 2;
        continue;
      } else if (!str && tpl.length > 0 && (c === "{" || c === "}")) {
        const top = tpl.length - 1;
        if (c === "{") tpl[top]++;
        else if (tpl[top] > 0) tpl[top]--;
        else {
          tpl.pop();
          str = "`";
          so = tso.pop() ?? i;
        }
      } else if (c === "\\") {
        if (text[i + 1] === '"') esc = esc === -1 ? i : -1;
        i += 2;
        continue;
      } else if (c === "&") {
        const e = DQ_ENTITY.exec(text.slice(i, i + 12));
        if (e) {
          ent = ent === -1 ? i : -1;
          i += e[0].length;
          continue;
        }
      } else if (c === "<" && !tag && !isWordChar(text[i - 1])) {
        // 脚本里的 a<b 不是标签
        const end = tagEndAt(i);
        if (end !== -1) {
          if (end < pos) {
            i = end + 1;
            continue;
          }
          tag = true;
          aq = "";
          i++;
          continue;
        }
      } else if (
        !str &&
        c === "/" &&
        tpl.length > 0 &&
        /[(,=:[!&|?{};]\s*$|\$\{\s*$/.test(text.slice(Math.max(0, i - 8), i))
      ) {
        // 模板字符串 ${…} 里的正则字面量（/[}]/）：整个跳过，里面的 } " ' 不算（最多看 256 个字符）
        const lit = REGEX_LITERAL.exec(text.slice(i, i + 256));
        if (lit) {
          i += lit[0].length;
          continue;
        }
      } else if (str) {
        if (c === str) {
          str = "";
          so = -1;
        }
      } else if (c === '"' || c === "`") {
        str = c;
        so = i;
      } else if (c === "'" && !isApostrophe(i)) {
        str = c;
        so = i;
      }
      i++;
    }
    last = { pos: i, str, so, esc, ent, tag, aq, tpl, tso };
    return last;
  };
  // 这个引号（原样的 "、\"、实体、单引号、反引号）收尾的是这一行里从哪里开始的同一种字符串（-1：不是收尾）
  const openedAt = (q: number): number => {
    const state = stringStateAt(q);
    if (text[q] === "\\") return state.esc;
    if (text[q] === "&") return state.ent;
    if (text[q] === "'") return state.str === "'" ? state.so : -1;
    if (text[q] === "`") return state.str === "`" ? state.so : -1;
    return state.str === '"' ? state.so : -1;
  };
  const findNextDl = forward(new RegExp(DL_PHP_START.source, "gi"));
  const nextDlPhp = (from: number): number => {
    const at = findNextDl(from + 1);
    return at === -1 ? text.length : at;
  };
  const findRawDlPhp = forward(RAW_DL_PHP);
  const plainEnd = (from: number): number => {
    let at = findPlainEnd(from);
    // <wbr> 跳过去接着找（…dl.php?k=…<wbr\n   />&amp;d=…）
    while (at !== -1 && text[at] === "<") {
      const w = WBR_TAG.exec(text.slice(at, at + 260));
      if (!w) break;
      at = findPlainEnd(at + w[0].length);
    }
    return at === -1 ? text.length : at;
  };
  let floor = 0; // 往左找不越过上一段的结尾
  // 上一段是引号包着、清到收尾之前就截短了（片段、编码的里层地址）：这一段往左找到上一段的结尾还没找到开头时，
  // 还在那对引号里
  let enclosing: { opener: { open: string; close: string }; close: number } | undefined;
  const re = new RegExp(DL_PHP_START.source, "gi");
  for (let m = re.exec(text); m; m = re.exec(text)) {
    const queryStart = m.index + m[0].length;
    // 往左找地址的开头
    let i = m.index;
    let opener: { open: string; close: string } | undefined;
    let depth = 0; // 往左走过的、还没配对的右括号：路径里的 (a)、(/p) 不算包着地址的
    while (i > floor) {
      const ch = text[i - 1];
      if (/[\s<>]/.test(ch)) break;
      if (ch === ")") depth++;
      const found = OPENERS.find((o) => text.endsWith(o.open, i));
      if (found?.open === "(" && depth > 0) {
        depth--;
      } else if (found) {
        ADDRESS_START.lastIndex = i;
        const startsAddress = ADDRESS_START.test(text);
        const before = i - found.open.length > 0 ? text[i - found.open.length - 1] : "";
        if (found.open === "(") {
          if (startsAddress || RELATIVE_PATH.test(text.slice(i, m.index))) {
            opener = found;
            break;
          }
        } else if (!URL_INNER.test(before)) {
          opener = found;
          break;
        } else if (startsAddress || RELATIVE_PATH.test(text.slice(i, m.index))) {
          // 紧挨在地址字符后面：单引号一类前面连着的地址字符里没有 /（/users'/、/it'/ 是路径里的）、收尾在同一行里、尖括号之前，
          // 收尾后面紧跟着的不是查询串的接续（it's&k=…）
          let run = i - found.open.length;
          while (run > floor && URL_INNER.test(text[run - 1]) && text[run - 1] !== "/") run--;
          const close = findClose(found.close, queryStart);
          const brk = findQuoteBreak(queryStart);
          const apostrophe = APOSTROPHES.has(found.open);
          const after =
            close === -1
              ? ""
              : text.slice(close + found.close.length, close + found.close.length + 300);
          if (
            !(apostrophe && text[run - 1] === "/") &&
            close !== -1 &&
            (brk === -1 || close < brk) &&
            !(apostrophe
              ? CLOSE_CONTINUES.test(after) || APOS_CONTINUES.test(after)
              : CLOSE_CONTINUES_DQ.test(after))
          ) {
            opener = found;
            break;
          }
        }
      }
      i--;
    }
    // 没找到开头、上一段那对引号的收尾还在后面：还在那对引号里（上一段在片段的 #、嵌套的 dl.php 处截短了）
    if (!opener && enclosing && enclosing.close >= queryStart) opener = enclosing.opener;
    const addressStart = i;
    const openAt = opener ? i - opener.open.length : i;
    const tagBefore = text.slice(Math.max(0, openAt - 4096), openAt);
    // 脚本里拼的 HTML（<a href=\"…）、属性里嵌的 HTML（&lt;a href=&quot;…）也认：先把这几种写法换回原样再看
    // 先按原文认；认不出再把这几种写法换回原样认（原文里 title="&quot;x" 的实体是值的一部分，不能先换）
    const attrName =
      opener !== undefined && opener.close !== ")"
        ? (tagAttrName(tagBefore) ??
          tagAttrName(
            tagBefore
              .replace(/&lt;/gi, "<")
              .replace(/&gt;/gi, ">")
              .replace(/&quot;|&#0*34;|\\"/gi, '"')
              .replace(/&apos;|&#0*39;|\\'/gi, "'"),
          ) ??
          "")
        : "";
    const urlAttr = attrName !== "" && URL_ATTR.test(` ${attrName}=`);
    // 先找出不能越过的地方：片段的 #（后面不发给站点）；编码的里层地址在外层的查询串里（前面有原样的 ?，或者紧接着
    // 上一个地址）时外层的原样 &，以及 & 前面原样嵌着的另一个 dl.php?（它自己另算一段）。在外层的路径里
    // （/r/https%3A%2F%2F…dl.php%3Fk%3D…&d=…）时 & 还是里层的。后面找收尾都不越过这里，很长的怪输入也不会反复扫
    const fragment = findFragment(queryStart);
    let stop = fragment === -1 ? text.length : fragment;
    if (
      ENCODED_QUERY.test(m[0].slice(m[0].search(/%(?:25)?3[Ff]$/))) &&
      ((addressStart === floor && floor > 0) || text.slice(addressStart, m.index).includes("?"))
    ) {
      const outer = findOuterAmp(queryStart);
      const nested = findRawDlPhp(queryStart);
      const cut = nested !== -1 && (outer === -1 || nested < outer) ? nested : outer;
      if (cut !== -1 && cut < stop) stop = cut;
    }
    let end = -1;
    let quoted = false;
    let closeAt = -1;
    if (opener?.close === ")") {
      // 括号：到配对的右括号为止，不越过空白和尖括号（地址里的 a(1) 不算收尾）
      // 双引号（原样、实体）：等号后面紧跟的是值的开头，到下一个双引号为止都在值里（n=&quot;x&quot;&d=1)）；别的双引号是
      // 字符串的收尾（「"(/dl.php?…",」），配不上就停，很多这样的串不至于每个都扫到底
      const limit = Math.min(wholeValue ? text.length : plainEnd(queryStart), stop);
      // track：认引号包着的值；值的引号到 limit 都没配上时（n='abc)）不认值再扫一遍
      const scanParen = (track: boolean): number => {
        // 两遍都不越过下一个括号包着的 dl.php 地址（(/dl.php、(https://…/dl.php）：值里藏着的 ) 让深度回不到 0 时，很多这样的串
        // 连在一起也不至于每一段都扫到底；值里、参数里嵌着的 /dl.php（&next=/dl.php?…）不算
        const nextParen = findParenDl(queryStart);
        const until = Math.min(limit, nextParen === -1 ? text.length : nextParen);
        let inValue = ""; // 正在哪一种引号包着的值里（"、'）
        let values = 0; // 引号包着的值最多认 8 个：很多这样的串连在一起时不至于每一段都扫到底
        for (let d = 0, j = queryStart; j < until; j++) {
          const esc = text[j] === "\\" ? 1 : 0;
          const ent =
            text[j] === "&" || text[j] === "%"
              ? (PAREN_QUOTE_ENTITY.exec(text.slice(j, j + 12))?.[0] ?? "")
              : "";
          const ch = ent
            ? /^(?:&(?:quot|#0*34|#[xX]0*22);|%(?:25)?22)/.test(ent)
              ? '"'
              : "'"
            : text[j + esc];
          // 夹在字母数字中间的撇号（O'Brien）不是引号
          const apostrophe = ch === "'" && !ent && !esc && isApostrophe(j);
          if ((ch === '"' || ch === "'") && !apostrophe) {
            if (inValue === ch) inValue = "";
            else if (inValue) {
              // 另一种引号在值里
            } else if (
              track &&
              values < 8 &&
              ENDS_WITH_EQ.test(text.slice(Math.max(queryStart, j - 12), j))
            ) {
              inValue = ch;
              values++;
            } else if (ch === '"' && !ent.startsWith("%")) return -1;
            j += (ent ? ent.length : esc + 1) - 1;
          } else if (inValue) {
            // 值里的括号不算
          } else if (text[j] === "(") d++;
          else if (text[j] === ")") {
            if (d === 0) return j;
            d--;
          }
        }
        return -1;
      };
      end = scanParen(true);
      if (end === -1) end = scanParen(false);
    } else if (opener) {
      const close = findClose(opener.close, queryStart);
      if (close !== -1) {
        quoted = true;
        if (close <= stop) closeAt = end = close;
        else end = stop;
        enclosing = { opener, close };
      }
    }
    if (end === -1 && wholeValue) {
      // 解出来的值（JSON 里的地址、页面地址）就是一对引号里的内容
      end = stop;
      quoted = true;
    } else if (end === -1) {
      // 不带引号的属性值：标签开头到这里是「<标签 完整的属性… 名字=」，再接地址（href=/dl.php、href = /dl.php）
      const before = text.slice(Math.max(0, addressStart - 4096), addressStart);
      const lead = text.slice(addressStart, m.index);
      const eq = lead.indexOf("=");
      const inAttr =
        eq !== -1
          ? !/[\s"'<>]/.test(lead.slice(eq + 1)) &&
            tagAttrName(before + lead.slice(0, eq + 1)) !== undefined
          : tagAttrName(before) !== undefined;
      // 一串清到哪里：空白、尖括号为止；不在不带引号的属性里时，最后一个「&名字=」后面的双引号也是结尾
      // 这一段到 at 为止已经有像真凭据的长 k
      const segmentLongKey = (at: number): boolean => {
        const p = findLongKeyBehind(m.index);
        return p !== -1 && p < at;
      };
      // at 后面同一行、尖括号之前（最多 2048 个字符）还有 DirectLink 自己的参数
      const letterParamOnLine = (at: number, limit: number): boolean => {
        const brk = findQuoteBreak(at);
        const p = findLetterParam(at);
        return p !== -1 && p < Math.min(limit, brk === -1 ? text.length : brk, at + 2048);
      };
      // at 这个引号紧跟在 DirectLink 自己的参数的等号后面（&k='…、&d="…），而这一段有长 k、或者这个值本身就是长 k：
      // 是值的开头，不是字符串的收尾
      const opensLongValue = (at: number): boolean => {
        const start = Math.max(m.index, at - 24);
        return (
          ENDS_WITH_DL_LETTER_EQ.test(decodeForKey(text.slice(start, at))) &&
          (segmentLongKey(at) || longKeyAhead(start, at + 24))
        );
      };
      // 这个引号收尾的是这个地址前面就开始的字符串（"Download /dl.php?…"）；地址里开始的（n="a,"）是值的引号
      const closesOuter = (q: number): boolean => {
        const at = openedAt(q);
        return at !== -1 && at < m.index;
      };
      const wordEnd = (from: number): number => {
        let plainStop = Math.min(plainEnd(from), stop);
        if (inAttr) return plainStop;
        // 第一个后面不是查询串接续的双引号是结尾：n="x"&k=…、n=&quot;很长的值&amp;k=… 的引号在地址里，
        // ");ui.add(…)、";var b 的引号是字符串的收尾。只看到下一个 dl.php 为止，长输入不反复扫
        const dlNext = nextDlPhp(from);
        // 单引号、反引号收尾了这一行前面开始的字符串、后面紧跟 ) ; , } 这类（'…?id=1',{query:'…&k=…'}、content:'…'}、`…`;）：是结尾
        const aposLimit = Math.min(plainStop, dlNext);
        for (let a = from; a < aposLimit; a++) {
          if (
            (text[a] === "'" || text[a] === "`") &&
            AFTER_CLOSING_APOS.test(text[a + 1] ?? "") &&
            closesOuter(a) &&
            !longKeyOnLine(a, Math.min(stop, dlNext)) &&
            !opensLongValue(a)
          ) {
            plainStop = a;
            break;
          }
        }
        let scan = Math.min(plainStop, dlNext);
        for (let q = nextQuoteIn(from, scan); q !== -1;) {
          const len = (PLAIN_QUOTE_ONE.exec(text.slice(q, q + 12)) ?? [""])[0].length || 1;
          // <wbr class="x"> 里的引号是标签的属性，不是地址里的
          const inWbr = /<wbr\b[^<>]*$/i.exec(text.slice(Math.max(from, q - 260), q));
          if (inWbr) {
            const close = text.indexOf(">", q);
            q = close === -1 ? -1 : nextQuoteIn(close + 1, scan);
            continue;
          }
          // 引号后面紧跟 ) ; , 这类、又正在收尾前面开始的字符串：是结尾
          // 后面同一行里有像真凭据的长 k 时不当成收尾（宁可多清）
          const closing =
            closesOuter(q) && !longKeyOnLine(q, Math.min(stop, dlNext)) && !opensLongValue(q);
          if (closing && AFTER_CLOSING_QUOTE.test(text[q + len] ?? "")) return q;
          let cont = QUOTE_CONTINUES.exec(text.slice(q + len, Math.min(plainStop, q + len + 2048)));
          if (!cont && ENDS_WITH_EQ.test(text.slice(Math.max(0, q - 12), q))) {
            // 正在收尾前面开始的字符串时，值不越过空格（"…?id="in config ? "&k=…"）
            cont = QUOTED_VALUE_CONTINUES.exec(
              text.slice(q + len, Math.min(closing ? plainStop : stop, dlNext, q + len + 2048)),
            );
          }
          // DirectLink 自己的参数的值包在引号里、后面再没有参数（…&k="长值"）：到收尾的引号为止都在地址里
          if (
            !cont &&
            ENDS_WITH_DL_LETTER_EQ.test(
              decodeForKey(text.slice(Math.max(queryStart - 1, q - 24), q)),
            )
          ) {
            cont = QUOTED_LAST_VALUE.exec(
              text.slice(q + len, Math.min(stop, dlNext, q + len + 2048)),
            );
          }
          let after = cont ? q + len + cont[0].length : -1;
          // 紧跟在 DirectLink 参数等号后面的长值没有收尾的引号，或者值里有空格（&k="长值、&k="长值 说明"）：值清到它的结尾
          if (after === -1 && opensLongValue(q)) {
            const rest = text.slice(q + len, Math.min(stop, dlNext, q + len + 2048));
            const run = LONG_VALUE_TO_QUOTE.exec(rest) ?? /^[^\s<>"]+/.exec(rest);
            if (run) after = q + len + run[0].length;
          }
          // 这一段已经有长 k、后面同一行还有 DirectLink 自己的参数（&k=长值&n="Pilot")Part2&d=…）：引号不当收尾，接到那个参数
          if (
            after === -1 &&
            !closing &&
            segmentLongKey(q) &&
            letterParamOnLine(q + len, Math.min(stop, dlNext))
          ) {
            after = findLetterParam(q + len);
          }
          if (after === -1) return q;
          // 引号在地址里：一直到那个「&名字=」之前的引号也都在地址里，从它后面接着找（值里有空格时这一串也接到那里）
          if (after > plainStop) {
            plainStop = Math.min(plainEnd(after), stop);
            scan = Math.min(plainStop, dlNext);
          }
          q = nextQuoteIn(after, scan);
        }
        return plainStop;
      };
      end = wordEnd(queryStart);
      // 不带引号的属性值到空白为止；正文里空白后面接着清的三种：空白前面是分隔符（&amp; k=…、dl.php? k=…），后面那一串是一个字母的参数名
      // （PHP 会去掉参数名前面的空格）；空白前面是等号（k=\n值），后面那一串是值；后面那一串以分隔符开头、接着一个字母的
      // 参数名（d=1 &amp;k=…）。不带引号的属性后面紧跟的别的属性（c_secure_pass=、data-u=）不算
      let word = queryStart;
      let keySeen = false;
      let keyChecked = queryStart;
      // 这一段到 end 为止有没有 k 参数（有了就一直是有；只看上次之后新加的部分）
      const hasKeyNow = (): boolean => {
        if (!keySeen && end > keyChecked) {
          const from = Math.max(queryStart, keyChecked - 64);
          const part = decodeForKey(text.slice(from, end));
          // 接着看的部分前面补一个字符：DL_PHP_KEY_PARAM 的「^」只该认查询串真正的开头
          keySeen = DL_PHP_KEY_PARAM.test(from === queryStart ? part : `\u0000${part}`);
          keyChecked = end;
        }
        return keySeen;
      };
      // 往后看几串时用：到空白、尖括号为止，超过 2048 个字符不算（不用 wordEnd：往后看过的位置会留在共用的缓存里，
      // 后面的地址找结尾时会拿到太远的位置）
      // 空行后面往后找长 k 的范围：尖括号、下一个 dl.php、截断处之前，最多 2048 个字符
      const longKeyLimit = (from: number): number => {
        const angle = findAngle(from);
        return Math.min(stop, nextDlPhp(from), angle === -1 ? text.length : angle, from + 2048);
      };
      const probeEnd = (from: number): number => {
        const lim = Math.min(stop, from + 2048);
        let e = from;
        while (e < lim && !/[\s<>]/.test(text[e])) e++;
        return e === lim && lim < stop ? -1 : e;
      };
      // 跳过空白到下一串的开头；没有空白、空白里有空行（另一段）、到了截断处或尖括号时是 -1
      const skipGap = (from: number): number => {
        let n = from;
        while (n < stop && /\s/.test(text[n])) n++;
        if (n === from || n >= stop || text[n] === "<" || text[n] === ">") return -1;
        return /\n[^\S\n]*\n/.test(text.slice(from, n)) &&
          !hasKeyNow() &&
          !longKeyAhead(n, longKeyLimit(n))
          ? -1
          : n;
      };
      while (!inAttr && end < stop && /\s/.test(text[end])) {
        // 字符串里的续行（…dl.php?\⏎k=…）：反斜杠加换行在脚本里什么都不是，后面还是这一串
        if (text[end - 1] === "\\" && /^\r?\n/.test(text.slice(end, end + 2))) {
          const k2 = end + (text[end] === "\r" ? 2 : 1);
          const e2 = wordEnd(k2);
          if (e2 > k2) {
            end = e2;
            continue;
          }
        }
        const prev = decodeForKey(text.slice(word, end));
        const afterSep = /^\??$/.test(prev) || ENDS_WITH_SEP.test(prev);
        const afterEq = !afterSep && ENDS_WITH_EQ.test(prev);
        let j = end;
        while (j < stop && /\s/.test(text[j])) j++;
        if (j >= stop || text[j] === "<" || text[j] === ">") break;
        // 隔着空行的是另一段：这一段还没有 k 时，隔着说明往后接的几种都不越过它（已经有 k 时照旧往后清 d、u）
        const blankBefore =
          /\n[^\S\n]*\n/.test(text.slice(end, j)) &&
          !hasKeyNow() &&
          !longKeyAhead(j, longKeyLimit(j));
        const raw = text.slice(j, wordEnd(j));
        if (!raw) break;
        const next = decodeForKey(raw);
        // 等号后面的值：不带引号；里面再有等号时，等号前面要有分隔符（值&d=1）
        const eq = next.search(/=[^=]/);
        // 这一段已经有 k 时，分隔符后面是网址样式的串也接着清（k=K&amp; www.x/?y=1&amp;d=D）
        const goOn = afterSep
          ? PARAM_START.test(next) ||
            (DECODED_PARAM.test(next) &&
              (!OTHER_LINK.test(next) || (hasKeyNow() && DL_LETTER_PARAM.test(next))))
          : afterEq
            ? !/["']/.test(next) && (eq === -1 || DL_PHP_INNER_SEP.test(next.slice(0, eq)))
            : SEP_THEN_PARAM.test(next) ||
              SEP_THEN_DL_LETTER.test(next) ||
              // 说明后面紧贴着分隔符和 DirectLink 自己的参数（k=K 说明&amp;d=D）：这一段已经有 k 时也接着清；参数前面有自己的 ?
              // 的是另一个地址（search?view=list&d=desc）；Title?&d= 这种 ? 后面紧跟分隔符的不算
              (DL_LETTER_PARAM.test(next) &&
                !blankBefore &&
                (!/\?[^&]/.test(next.slice(0, next.search(DL_LETTER_PARAM))) ||
                  (segmentLongKey(j) &&
                    !/^(?:[a-z][a-z0-9+.-]{0,31}:\/\/|\/\/|www\.)/i.test(next))) &&
                hasKeyNow());
        // 分隔符后面先是一串说明（中文参数名 名字=x），再隔着空白是以分隔符开头的参数（&amp;k=…）：也接着清
        // 这一段已经有 k 时，中间可以隔着最多 8 串说明（&amp; 名字 说明 &amp;d=D），没有 k 时只隔一串
        let bridgeEnd = -1;
        if (!goOn && afterSep && !blankBefore) {
          let n2 = j + raw.length;
          for (let hop = 0; hop < (hasKeyNow() ? 8 : 1); hop++) {
            const gapStart = n2;
            const at = skipGap(n2);
            if (at === -1) break;
            const e2 = probeEnd(at);
            if (e2 === -1) break;
            const w2 = decodeForKey(text.slice(at, e2));
            // 隔着说明接上的只认 DirectLink 自己的参数（&amp;d=…）；&amp;sort=asc 这种是说明里的示例
            if (SEP_THEN_PARAM.test(w2) && DL_LETTER_PARAM.test(w2)) {
              bridgeEnd = gapStart;
              break;
            }
            n2 = e2;
          }
        }
        // 说明后面以分隔符结尾的一串再接 DirectLink 自己的参数（k=K 说明 &amp; d=D，PHP 会去掉名字前面的空格）：这一段已经
        // 有 k 时隔着最多 8 串，接上的是 k 时隔着最多 2 串，清到那个分隔符为止，下一圈从参数接着看。不越过另一个地址
        // （有自己的 ?，后面的参数是它的）和空行
        if (!goOn && bridgeEnd === -1 && !blankBefore) {
          let s2 = j;
          let e2 = j + raw.length;
          let w2 = next;
          const hops = hasKeyNow() || longKeyAhead(j, longKeyLimit(j)) ? 8 : 2;
          for (let hop = 0; hop < hops; hop++) {
            const lastEnd = e2; // 上一串的结尾
            if (hop > 0) {
              e2 = probeEnd(s2);
              if (e2 === -1) break;
              w2 = decodeForKey(text.slice(s2, e2));
            }
            // 分隔符贴在参数上的（说明 &amp;d=D）：清到它前面为止
            if (
              hop > 0 &&
              (SEP_THEN_PARAM.test(w2) || SEP_THEN_DL_LETTER.test(w2)) &&
              DL_LETTER_PARAM.test(w2) &&
              (hasKeyNow() || DL_PHP_KEY_PARAM.test(`\u0000${w2}`))
            ) {
              bridgeEnd = lastEnd;
              break;
            }
            if (OTHER_LINK.test(w2) && w2.includes("?")) break;
            const n3 = skipGap(e2);
            if (n3 === -1) break;
            if (ENDS_WITH_SEP.test(w2)) {
              const e3 = probeEnd(n3);
              const w3 = decodeForKey(text.slice(n3, e3 === -1 ? n3 + 64 : e3));
              if (DL_LETTER_START.test(w3) && (hasKeyNow() || DL_KEY_START.test(w3))) {
                bridgeEnd = e2;
                break;
              }
            }
            s2 = n3;
          }
        }
        if (!goOn && bridgeEnd === -1) break;
        if (bridgeEnd !== -1) {
          // 隔着的说明一起清，下一圈从以分隔符开头的那一串接着看
          word = j;
          end = bridgeEnd;
          continue;
        }
        word = j;
        end = j + raw.length;
      }
      // 清到了「&名字=」为止（值在空白、引号后面）：多个字母的名字留在段外，交给按名字的规则（c_secure_pass= "值"）
      const name = TRAILING_NAME.exec(text.slice(queryStart, end));
      if (name && isMultiLetterName(name[1])) end -= name[0].length;
      // 清到空白、尖括号为止时，紧挨着的收尾引号留着（属性、字符串不至于没了结尾）
      while (end > queryStart && (text[end - 1] === '"' || text[end - 1] === "'")) end--;
    }
    if (!quoted) enclosing = undefined;
    // 引号里有原样的空格：一串一串往后看，带分隔符的串、紧跟在分隔符或等号后面的串算地址里的，清到最后一个这样的串为止；
    // 遇到另一个地址（a?b、https://）就停。再后面的说明文字和 c_secure_pass='…' 这类名字留着。上面先截短，这里只扫这一段
    const region = quoted && !urlAttr ? text.slice(queryStart, end) : "";
    const space = region ? region.search(QUOTED_SPACE) : -1;
    if (space !== -1) {
      const first = decodeForKey(region.slice(0, space));
      // 上一串以分隔符结尾：这一串要是「名字=…」才算；上一串以等号结尾：这一串是值
      let afterSep = /^\??$/.test(first) || ENDS_WITH_SEP.test(first);
      let afterEq = ENDS_WITH_EQ.test(first);
      let keep = space;
      let prevEnd = space; // 上一串的结尾（相对 queryStart）
      let prevIn = true; // 上一串算不算地址里的（第一个空白前面那串算）
      let bareSepBefore = false; // 上一串不算地址里的、以分隔符结尾（说明 &amp;、说明&amp;）
      let regionKey: boolean | undefined; // 第一次隔着空行时这一段有没有 k（只算一次）
      let inQuotedValue = OPEN_QUOTED_DL_VALUE.test(first); // 正在 DirectLink 参数的引号值里（&k="…）
      // 这一段到 at 为止已经有像真凭据的长 k（共用往回找的缓存，每串不重新扫）
      const regionLongKeyBefore = (at: number): boolean => {
        const p = findLongKeyBehind(m.index);
        return p !== -1 && p < at;
      };
      for (const run of region.slice(space).matchAll(QUOTED_WORD)) {
        const at = space + run.index;
        // 只隔着 \t \n \r、两边都是地址字符：浏览器解析地址时去掉它们，前后是同一串（k=AAAA\nBBBB）
        const gap = region.slice(prevEnd, at);
        // 隔着空行时只认整串都是值里的字符的（k=AAAA\n\nBBBB）；Size: 12 MB 这种标题不算
        const joined =
          at > prevEnd &&
          /^[\t\r\n]*$/.test(gap) &&
          JOIN_CHAR.test(region[prevEnd - 1] ?? "") &&
          JOIN_CHAR.test(run[0][0]) &&
          (!/\n[\t\r]*\n/.test(gap) || /^[\w%~.+/=-]+$/.test(run[0]));
        // 隔着空行、又不是接着的值：这一段到这里还没有 k 时，后面是另一段文字（另一段里的 &k=… 不算这个地址的）
        if (!joined && /\n[^\S\n]*\n/.test(gap)) {
          regionKey ??= DL_PHP_KEY_PARAM.test(decodeForKey(region.slice(0, keep)));
          // 空行后面（这一对引号里）有像真凭据的长 k 时照样往后清
          if (!regionKey) {
            if (!longKeyAhead(queryStart + at, queryStart + region.length)) break;
            regionKey = true; // 后面那个长 k 会清进来
          }
        }
        prevEnd = at + run[0].length;
        const word = decodeForKey(run[0]);
        const sep = word.search(DL_PHP_INNER_SEP);
        // 另一个地址要有自己的参数（?x=1&…）；faq.php?&k=… 的 ? 后面紧跟着分隔符，还算这个地址的
        // 只隔着换行接在上一串后面的（d=D\nwww.x?y&k=…、htt\nps://…）还是同一个值，只有 http(s):// 开头才算另一个地址
        const after = afterSep || afterEq;
        const otherLink =
          !after &&
          (joined && !/\n[\t\r]*\n/.test(gap)
            ? /^(?:https?:\/\/|\/[^\s?&]*\?)/i.test(word)
            : OTHER_LINK.test(word)) &&
          (sep === -1 || /\?[^&]/.test(word.slice(0, sep)));
        // 没有自己的参数的链接（https://help.example/page）不截停：后面的 &d=、&k= 还可能是这个地址的（宁可多清）
        if (otherLink && word.includes("?")) break;
        // 相对链接有自己的查询串（search?view=list&k=sort）：也是另一个地址，里面有像真凭据的长 k 时除外
        if (
          !after &&
          !joined &&
          /^[\w.~%/-]+\?[^&\s]/.test(word) &&
          !LONG_KEY_PARAM_ONE.test(run[0]) &&
          !(regionLongKeyBefore(queryStart + at) && DL_LETTER_PARAM.test(word))
        )
          break;
        // 另一个 dl.php：它自己另算一段，这一段清到它前面为止（这一串里它前面的部分照样看）
        const nested = run[0].search(DL_PHP_ANY);
        if (nested !== -1) {
          const head = decodeForKey(run[0].slice(0, nested));
          if (
            afterEq ||
            (afterSep && PARAM_START.test(head)) ||
            (joined && prevIn) ||
            DECODED_PARAM.test(head)
          )
            keep = at + nested;
          break;
        }
        // 算地址里的：等号后面的值、分隔符后面的「名字=」、换行接上的、自己带「&名字=」的（Terms & Conditions 的 & 不算）
        // 说明后面单独的分隔符再接 DirectLink 自己的参数（说明 &amp; k=…，PHP 会去掉名字前面的空格）也算
        const isIn: boolean =
          inQuotedValue ||
          afterEq ||
          (afterSep && PARAM_START.test(word)) ||
          (bareSepBefore && DL_LETTER_START.test(word)) ||
          (joined && prevIn) ||
          DECODED_PARAM.test(word);
        if (isIn) keep = prevEnd;
        // DirectLink 自己的参数的值用引号包着、里面有空格（&k="长值 说明"）：到收尾的引号为止都是这个值
        if (inQuotedValue) {
          if (word.includes('"')) inQuotedValue = false;
        } else if (isIn && OPEN_QUOTED_DL_VALUE.test(word)) inQuotedValue = true;
        prevIn = isIn;
        bareSepBefore = !isIn && ENDS_WITH_SEP.test(word);
        afterSep = isIn && ENDS_WITH_SEP.test(word);
        afterEq = isIn && ENDS_WITH_EQ.test(word);
      }
      end = queryStart + keep;
    }
    // 清到了收尾，收尾前面是「名字=」：收尾后面紧跟着一串引号包着的值（…&c_secure_pass='值'、…&token=&quot;值&quot;）时
    // 值也清掉，到同一种收尾的下一次出现为止（不越过空白和尖括号）；值清不到（字符串拼接、方法调用、值里有空格）时，
    // 名字不清，留给后面按名字的规则
    if (end === closeAt && opener && ENDS_WITH_EQ.test(text.slice(queryStart, end))) {
      const after = end + opener.close.length;
      const next = findClose(opener.close, after);
      const limit = findPlainEnd(after);
      if (
        next > after &&
        next <= stop &&
        (limit === -1 || next < limit) &&
        /^[\w%~]/.test(text[after] ?? "") &&
        OUTSIDE_VALUE.test(text.slice(after, next))
      ) {
        end = next;
      } else {
        const name = TRAILING_NAME.exec(text.slice(queryStart, end));
        if (name && isMultiLetterName(name[1])) end -= name[0].length;
      }
    }
    // 引号收尾后面不隔空白就接着像真凭据的长 k（"…dl.php?d=D&n=x",&amp;k=长值）：拿不准时按长 k 取舍，一起清到这一串的结尾
    if (quoted && end === closeAt && !wholeValue) {
      const runEnd = Math.min(plainEnd(end), stop, nextDlPhp(end));
      if (longKeyAhead(end, runEnd)) {
        end = runEnd;
        // 延到的结尾是「&多个字母的名字=」（值在空白后面）：名字留在段外，交给按名字的规则
        const name = TRAILING_NAME.exec(text.slice(queryStart, end));
        if (name && isMultiLetterName(name[1])) end -= name[0].length;
      }
    }
    segments.push({ start: m.index, queryStart, end });
    floor = end;
    re.lastIndex = Math.max(end, queryStart);
  }
  return segments;
}

/**
 * 认 k 参数之前先解开 HTML 的数字实体和 &amp;（&amp;amp; 这种多套几层的也算一个 &；&#37;26 是 %26、&#107; 是 k），再去掉 \t \n \r 和脚本里的 \\n 这类转义
 * （浏览器解析地址时去掉它们）：分隔符、k、等号怎么写成实体都认得。只用来认，换掉的还是原文的那一段
 */
function decodeForKey(query: string): string {
  return query
    .replace(/&(?:amp;)+/gi, "&")
    .replace(
      /&#(?:[xX]0*([1-9A-Fa-f][0-9A-Fa-f]{0,5})|0*([1-9]\d{0,6}));?/g,
      (raw, hex?: string, dec?: string) => {
        const code = hex ? parseInt(hex, 16) : Number(dec);
        return code > 0 && code <= 0x10ffff ? String.fromCodePoint(code) : raw;
      },
    )
    .replace(/<wbr\b[^<>]*>/gi, "")
    .replace(/\\\r?\n/g, "")
    .replace(/&equals;/gi, "=")
    .replace(/[\t\n\r]|\\[ntr]/g, "");
}

/** 文本里带 k 参数的 dl.php 地址（HDCiTY 的 DirectLink）里 k 的值；脱敏以后应当一个都没有 */
export function dlPhpKeyValues(text: string, wholeValue = false): string[] {
  return dlPhpSegments(text, wholeValue).flatMap(({ queryStart, end }) =>
    [...decodeForKey(text.slice(queryStart, end)).matchAll(DL_PHP_KEY_VALUE)].map((k) => k[1]),
  );
}

function redactDlPhpQuery(text: string, wholeValue = false): string {
  let out = "";
  let last = 0;
  let prevEnd = -1; // 上一个换掉的段的结尾
  for (const { start, queryStart, end } of dlPhpSegments(text, wholeValue)) {
    if (start === prevEnd) {
      // 紧接着上一个换掉的段（那一段在这个嵌套的 dl.php 前面截短了）：是那个地址的后半段，一起去掉
      last = prevEnd = end;
      continue;
    }
    if (!DL_PHP_KEY_PARAM.test(decodeForKey(text.slice(queryStart, end)))) continue;
    out += text.slice(last, queryStart) + "REMOVED";
    last = prevEnd = end;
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
  // 浏览器解析地址时去掉 \t \n \r：先去掉，换行后面的文字和前面的值本来就是同一个参数
  const input = redactDlPhpQuery(raw.replace(/[\t\n\r]/g, ""), true);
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
