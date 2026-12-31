import type { CollectionSession } from "../../core/types";
import { dlPhpKeyValues } from "../collector/sanitizer";
import { type ExportFile, buildExportFiles } from "./zipper";

/**
 * 导出前的兜底检查：脱敏以后的文件里还像凭据的地方。脱敏规则认不出的写法（新站点、新页面）由这里拦下，
 * 列给用户看，用户确认不是凭据才导出。种子的 info hash、图片地址里的 md5 这类长串很常见，
 * 所以只看紧跟在 passkey、密钥这类词后面的长串、放在 /dl/ 路径里的长串，以及凭证参数里没清掉的值。
 */
export type LeakKind = "labelled" | "dl_path" | "param";

export interface LeakFinding {
  file: string;
  kind: LeakKind;
  /** 打了码的样子：只留前 4 个字符，不把整串显示出来 */
  masked: string;
  /** 整串有几个字符 */
  length: number;
}

/** 词和长串之间只隔着标点、空白、汉字和整个的标签（不隔着别的英文、数字）：「Passkey</td><td …>长串」也算 */
const LABELLED =
  /(?:passkey|pass_key|authkey|rsskey|torrent_?pass|密钥|秘钥)(?:[^A-Za-z0-9<]|<[^<>]{0,200}>){1,40}?([A-Za-z0-9]{16,128})(?![A-Za-z0-9])/gi;
const DL_PATH = /\/dl\/\d+\/([A-Za-z0-9]{16,})(?![A-Za-z0-9])/g;
const PARAM =
  /[?&](?:amp;)?(?:passkey|authkey|rsskey|torrent_pass|downhash|cuhash)=([^&#"'\s<>\\]{8,})/gi;

/**
 * DirectLink 的兜底：不管 dl.php 和 k= 怎么编码（&amp;amp;、两次编码的 %253D、%6B、&#46;），同一个地址里
 * dl.php 后面跟着 k 的长值就报出来。脱敏认得的写法已经换成 REMOVED，这里只拦脱敏认不出的写法，让用户确认。
 * 中间只认地址里会有的 ASCII 字符（不含引号、尖括号、空白），正文里的中文、空格隔开的不算同一个地址；# 只在 &#38; 这类
 * 实体里算，单独的 # 后面是片段（不发给站点），里面的 k 不报。
 */
const DL_PHP_LOOSE =
  /(?:(?<=%(?:25)?(?:2[0-9A-Ca-cFf]|3[A-Fa-f]|40|5[B-Eb-e]|60|7[B-Fb-f]))|(?<=\\u00(?:2[0-9A-Ca-cFf]|3[A-Fa-f]|40|5[B-Eb-e]|60|7[B-Fb-f]))|(?<=\\x(?:2[0-9A-Ca-cFf]|3[A-Fa-f]|40|5[B-Eb-e]|60|7[B-Fb-f]))|(?<![A-Za-z0-9_.-]))dl(?:\.|%(?:25)?2[Ee]|&#0*46;|&#[xX]0*2[Ee];)php(?:(?!&(?:quot|apos|#0*3[49]|#[xX]0*2[27]);)(?:&#[xX]?0*(?:[1-9A-Fa-f][0-9A-Fa-f]{0,6})?;|[!$-&(-;=?-~])){0,400}?(?:^|[?&;]|&#0*(?:63|38);|&#[xX]0*(?:3[Ff]|26);|%(?:25)?(?:3[Ff]|26)|\\u00(?:3[Ff]|26)|\\x(?:3[Ff]|26))(?:k|%(?:25)?6[Bb]|\\u006[Bb])(?:=|%(?:25)?3[Dd]|\\u003[Dd]|\\x3[Dd])([A-Za-z0-9_\-]{8,})/gi;

/**
 * 正文、说明里的 DirectLink：dl.php? 后面隔着空格、中文说明再接「&amp; k=长值」（PHP 会去掉名字前面的空格）。脱敏按地址的
 * 边界清，说明隔开、空行隔开的 k 可能认不出；这里不管边界，400 个字符以内（不越过尖括号、双引号、片段的 #，以及别的地址的 ?、
 * &#63;）dl.php 后面的 k 长值都报出来，让用户确认
 */
const DL_PHP_PROSE =
  /(?:(?<=%(?:25)?(?:2[0-9A-Ca-cFf]|3[A-Fa-f]|40|5[B-Eb-e]|60|7[B-Fb-f]))|(?<=\\u00(?:2[0-9A-Ca-cFf]|3[A-Fa-f]|40|5[B-Eb-e]|60|7[B-Fb-f]))|(?<=\\x(?:2[0-9A-Ca-cFf]|3[A-Fa-f]|40|5[B-Eb-e]|60|7[B-Fb-f]))|(?<![A-Za-z0-9_.-]))dl(?:\.|%(?:25)?2[Ee]|&#0*46;|&#[xX]0*2[Ee];)php(?:\/|\\\/|%(?:25)?2[Ff])?(?:\?|%(?:25)?3[Ff]|\\u003[Ff]|\\x3[Ff]|&#0*63;|&#[xX]0*3[Ff];)(?:(?!&(?:quot|#0*34|#[xX]0*22);)(?:&#(?!0*63;|[xX]0*3[Ff];)[xX]?0*(?:[1-9A-Fa-f][0-9A-Fa-f]{0,6})?;|[^<>#"?])){0,400}?(?:&(?:amp;)?|&#0*38;|&#[xX]0*26;|%(?:25)?26|\\u0026|\\x26)(?:\s|%20|\+|&nbsp;)*(?:k|%(?:25)?6[Bb]|\\u006[Bb]|\\x6[Bb]|&#0*107;?|&#[xX]0*6[Bb];?)(?:\[[^\]]{0,8}\])?(?:=|%(?:25)?3[Dd]|\\u003[Dd]|\\x3[Dd]|&#0*61;?|&#[xX]0*3[Dd];?|&equals;)([A-Za-z0-9_\-]{8,})/gi;

/**
 * 像真凭据的长 k（16 个字符以上）：dl.php? 后面 400 个字符以内、不越过尖括号和片段的 #，越过空行、引号和别的问号也报。脱敏在
 * 边界拿不准的地方按长 k 取舍，这里兜底，让用户确认。先解开数字实体和 &amp;（&#63; 是问号、&#107; 是 k，不再算片段的 #），
 * 再按原样的写法找，正则里没有会多种拆分的写法
 */
const DL_PHP_LONG =
  /(?<![A-Za-z0-9_.-])dl(?:\.|%(?:25)?2[Ee])php(?:\/|\\\/|%(?:25)?2[Ff])?(?:\?|%(?:25)?3[Ff]|\\u003[Ff]|\\x3[Ff])[^<>#]{0,400}?(?:&|%(?:25)?26|\\u0026|\\x26)(?:\s|%(?:25)?20|%(?:25)?2[Bb]|%(?:25)?09|\+|\\u0020|\\x20|&nbsp;)*(?:k|%(?:25)?6[Bb]|\\u006[Bb]|\\x6[Bb])(?:\[[^\]]{0,8}\]|%(?:25)?5[Bb][^&=]{0,8}%(?:25)?5[Dd])?(?:=|%(?:25)?3[Dd]|\\u003[Dd]|\\x3[Dd])["'\x60]?([A-Za-z0-9_\-]{16,})/gi;

/** 解开数字实体和 &amp;（只用来找 DL_PHP_LONG） */
function decodeEntities(text: string): string {
  // 先解开多套的 &amp;，&amp;#38k 才解得出 &k
  return text
    .replace(/&(?:amp;)+/gi, "&")
    .replace(
      /&#(?:[xX]0*([1-9A-Fa-f][0-9A-Fa-f]{0,5})|0*([1-9]\d{0,6}));?/g,
      (raw, hex?: string, dec?: string) => {
        const code = hex ? parseInt(hex, 16) : Number(dec);
        return code > 0 && code <= 0x10ffff ? String.fromCodePoint(code) : raw;
      },
    )
    .replace(/&quot;|&apos;/gi, '"')
    .replace(/&equals;/gi, "=");
}

/** 我们自己换上的占位值和测试夹具里的假值 */
const PLACEHOLDER = /^(?:REMOVED|FAKE[_A-Z0-9]*|x+)$/i;

/** 同一个文件里最多列几处：一页里同一个 passkey 常出现几十次 */
const MAX_PER_FILE = 5;

export function maskSecret(value: string): string {
  return `${value.slice(0, 4)}…`;
}

export function scanTextForLeaks(file: string, text: string): LeakFinding[] {
  const found: LeakFinding[] = [];
  const seen = new Set<string>();
  const add = (kind: LeakKind, value: string): void => {
    if (PLACEHOLDER.test(value) || /^\d+$/.test(value) || seen.has(value)) return;
    seen.add(value);
    found.push({ file, kind, masked: maskSecret(value), length: value.length });
  };
  for (const m of text.matchAll(LABELLED)) add("labelled", m[1]);
  for (const m of text.matchAll(DL_PATH)) add("dl_path", m[1]);
  for (const m of text.matchAll(PARAM)) add("param", m[1]);
  // HDCiTY 的 DirectLink：dl.php?k=… 的 k 是通行证数据，和脱敏用同一套匹配（见 sanitizer 的 dlPhpKeyValues）
  for (const value of dlPhpKeyValues(text)) if (value.length >= 8) add("param", value);
  for (const m of text.matchAll(DL_PHP_LOOSE)) add("param", m[1]);
  for (const m of text.matchAll(DL_PHP_PROSE)) add("param", m[1]);
  if (/dl(?:\.|%(?:25)?2[Ee]|&#0*46;|&#[xX]0*2[Ee];)php/i.test(text))
    for (const m of decodeEntities(text).matchAll(DL_PHP_LONG)) add("param", m[1]);
  return found.slice(0, MAX_PER_FILE);
}

export function scanFilesForLeaks(files: readonly ExportFile[]): LeakFinding[] {
  return files.flatMap((file) => scanTextForLeaks(file.name, file.content));
}

/** 这次导出（按 buildExportFiles 生成的内容）里还像凭据的地方；空数组表示没发现 */
export function scanExportForLeaks(session: CollectionSession): LeakFinding[] {
  return scanFilesForLeaks(buildExportFiles(session));
}
