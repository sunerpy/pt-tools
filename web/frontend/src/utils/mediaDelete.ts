/*
 * 删除一部片（媒体中心 M7，画板 03 的片段「删除这一季」）用到的纯函数：弹窗标题、库文件那一行的说明、种子行的文字、
 * 打开时默认勾哪些、请求体与底部的摘要。能不能删都由服务端判断（执行时还会现读下载器、重新判断一遍），这里只照预览拼。
 */
import type {
  DeleteFile,
  DeletePreview,
  DeleteRelatedFile,
  DeleteRequest,
  DeleteResult,
  DeleteSelector,
  DeleteStep,
  DeleteSubscriptionAction,
  DeleteTorrent,
  LinkedTorrentView,
  LinkPurge,
  LinkScan,
  LinkTarget,
  MediaIssue,
  MediaKind,
  Subscription,
  TorrentKey,
} from "@/api";
import { epCode, epList, shortSize } from "@/utils/entrySearch";
import { modeLabel } from "@/utils/media";
import { type IssueRef, itemTorrentSpan, torrentData } from "@/utils/mediaItem";

/**
 * 从哪里打开的：大图的「删除」、种子行的「删除这个种子」（只勾这一个）、问题的「处理」（只删有问题的集）。
 * 追剧与订阅（列表的「删除」、订阅详情的「删除」）打开时是 item，subscription 是那个订阅的编号：多一种删除方式「只删订阅」并默认选它，
 * 订阅默认删除；预览读不到时还能只删这个订阅。
 */
export type DeletePreset =
  | { kind: "item"; subscription?: number }
  | { kind: "torrent"; key: TorrentKey }
  | { kind: "issues" };

export interface DeleteTarget {
  selector: DeleteSelector;
  /** 条目名，写在标题的书名号里 */
  title: string;
  preset: DeletePreset;
}

/** 订阅列表与详情共用同一份订阅的编号、标题与范围，不能混入当前路由的其他条目。 */
export function subscriptionDeleteTarget(
  s: Pick<Subscription, "id" | "media_type" | "tmdb_id" | "season" | "title">,
): DeleteTarget {
  return {
    selector: {
      media_type: s.media_type,
      tmdb_id: s.tmdb_id,
      season: s.media_type === "tv" ? s.season : 0,
    },
    title: s.title,
    preset: { kind: "item", subscription: s.id },
  };
}

const pad = (n: number) => String(n).padStart(2, "0");

/**
 * 弹窗标题：「删除《长夜将尽》第 2 季」「删除《长夜将尽》第 2 季 E03」「删除《长夜将尽》特别篇」「删除《长夜将尽》整部剧」
 * 「删除《沙丘2》」
 */
export function deleteTitle(t: DeleteTarget): string {
  const sel = t.selector;
  const head = `删除《${t.title}》`;
  if (sel.media_type !== "tv") return head;
  if (sel.all_seasons) return `${head}整部剧`;
  const season = sel.season === 0 ? "特别篇" : `第 ${sel.season} 季`;
  return sel.episodes?.length ? `${head}${season} ${epList(sel.episodes)}` : `${head}${season}`;
}

/** 选的范围怎么说：「这部电影」「这部剧」（整部剧）「这一季」「这几集」 */
export function scopeText(sel: DeleteSelector): string {
  if (sel.media_type !== "tv") return "这部电影";
  if (sel.all_seasons) return "这部剧";
  return sel.episodes?.length ? "这几集" : "这一季";
}

/**
 * 「处理」要删的范围：电影是整部；剧集是第一个问题的那一季里有问题的集，其中有不知道是哪一集的就是整季。
 * 问题按季、集排好（服务端排的），别的季的问题处理完这一季以后再处理。
 */
export function issueSelector(
  kind: MediaKind,
  tmdbID: number,
  issues: readonly IssueRef[],
): DeleteSelector {
  if (kind !== "tv") return { media_type: kind, tmdb_id: tmdbID, season: 0 };
  const season = issues[0]?.season ?? 0;
  const eps = issues.filter((i) => (i.season ?? 0) === season).map((i) => i.episode ?? 0);
  const episodes = eps.some((n) => n <= 0) ? [] : [...new Set(eps)].sort((a, b) => a - b);
  return { media_type: "tv", tmdb_id: tmdbID, season, episodes };
}

/** 「处理」打开时写在最上面的问题：「S02E03 在 Jellyfin 里被删了」「S02E05 库里的文件不见了」（电影不写集） */
export function issueLine(is: MediaIssue): string {
  const where =
    is.media_type === "tv"
      ? is.episode > 0
        ? `S${pad(is.season)}${epCode(is.episode)} `
        : `S${pad(is.season)} `
      : "";
  if (is.kind === "server_removed") return `${where}在 ${is.server_name || "媒体服务器"} 里被删了`;
  return `${where}库里的文件不见了`;
}

/** 种子在弹窗里的键：下载器编号与小写 hash（同一个 hash 在两台下载器上是两个种子，各自判断） */
export function torrentKey(t: { downloader_id: number; hash: string }): string {
  return `${t.downloader_id}|${t.hash.toLowerCase()}`;
}

/** 一个种子在弹窗里怎么选：on 是删，force 是受保护的勾了「仍然删除」，data 是连数据一起删 */
export interface TorrentPick {
  on: boolean;
  force: boolean;
  data: boolean;
}

/** 弹窗里的勾选：库里的文件（pt-tools 放进去的）、导入前就有的文件、每个种子、订阅怎么办 */
export interface DeleteChoice {
  files: boolean;
  existing: boolean;
  torrents: Record<string, TorrentPick>;
  subscription: DeleteSubscriptionAction;
}

/**
 * 库里的文件分三类：placed 是 pt-tools 放进去的（勾「删除库里的文件」就删）；existing 是导入前就有的（是唯一的一份，
 * 要另外勾）；locked 是不能在这里删的（移动整理的）。
 */
export function fileGroups(files: readonly DeleteFile[]): {
  placed: DeleteFile[];
  existing: DeleteFile[];
  locked: DeleteFile[];
} {
  const out = {
    placed: [] as DeleteFile[],
    existing: [] as DeleteFile[],
    locked: [] as DeleteFile[],
  };
  for (const f of files) {
    if (!f.deletable) out.locked.push(f);
    else if (f.existing) out.existing.push(f);
    else out.placed.push(f);
  }
  return out;
}

/**
 * 选「暂停」时真的会暂停的订阅有几个（同服务端）：在找的；剧集已经完成的也算（不暂停的话台账会把删掉的集当成缺的）。
 * 已经暂停的、还没确认的、完成了的电影订阅不动。
 */
export function pausable(p: DeletePreview, kind: MediaKind): number {
  return p.subscriptions.filter(
    (s) => s.status === "active" || (s.status === "done" && kind === "tv"),
  ).length;
}

/**
 * 打开时默认勾的：大图与「处理」打开的勾上库里的文件、能删的种子（种子里还有这次没选的集的不勾）、暂停订阅（没有要暂停的订阅时
 * 保留）；「删除这个种子」只勾那一个（受保护的也不勾，要先勾「仍然删除」），订阅保留。导入前就有的文件、受保护的种子一律不勾。
 */
export function defaultChoice(
  p: DeletePreview,
  preset: DeletePreset,
  kind: MediaKind,
): DeleteChoice {
  const one = preset.kind === "torrent" ? torrentKey(preset.key) : "";
  const torrents: Record<string, TorrentPick> = {};
  for (const t of p.torrents) {
    const k = torrentKey(t);
    const on = preset.kind === "torrent" ? k === one && t.deletable : t.deletable && !t.covers_more;
    torrents[k] = { on, force: false, data: true };
  }
  let subscription: DeleteSubscriptionAction =
    preset.kind !== "torrent" && pausable(p, kind) > 0 ? "pause" : "keep";
  if (fromSubscription(preset) && p.subscriptions.length) subscription = "delete";
  return {
    files: preset.kind !== "torrent" && fileGroups(p.files).placed.length > 0,
    existing: false,
    torrents,
    subscription,
  };
}

/** 从追剧与订阅打开的（见 DeletePreset） */
const fromSubscription = (preset: DeletePreset) =>
  preset.kind === "item" && Boolean(preset.subscription);

/** 连数据删时，同一台下载器里还用着这份数据、这次又不删的种子（名字）：有的话只删种子，保留数据 */
export function sharedBy(t: DeleteTorrent, c: DeleteChoice): string[] {
  return keptShares(t, c).map((s) => s.name || s.hash);
}

function keptShares(t: DeleteTorrent, c: DeleteChoice) {
  return t.shares.filter((s) => {
    const other = c.torrents[torrentKey({ downloader_id: t.downloader_id, hash: s.hash })];
    return !other?.on || !other.data;
  });
}

/**
 * 只删种子的原因（sharedBy 不为空时）：确实共用的写「数据还有别的种子在用」；只有读不到文件列表、没法确认的写没法确认
 * （照样只删种子，#933）。都没有时为空。
 */
export function sharedNote(t: DeleteTorrent, c: DeleteChoice): string {
  const kept = keptShares(t, c);
  const name = (s: { hash: string; name: string }) => s.name || s.hash;
  const sure = kept.filter((s) => !s.unsure).map(name);
  const unsure = kept.filter((s) => s.unsure).map(name);
  if (sure.length > 0) return `数据还有别的种子在用（${sure.join("、")}），只删种子`;
  if (unsure.length > 0)
    return `读不到文件列表，没法确认数据有没有别的种子（${unsure.join("、")}）在用，只删种子`;
  return "";
}

/** 彻底删除的请求要带的：做完的查找与查找到的关联种子 */
export interface PurgePlan {
  scanID: string;
  keepData?: readonly TorrentKey[];
  sharedData?: LinkScan["shared_data"];
  retainedPaths?: LinkScan["retained_paths"];
  linked: readonly LinkedTorrentView[];
}

/** 预览提供单台下载器的共用关系，彻底删除再合入各台下载器经路径映射核实的共用关系。
 * 从未选、只删任务和强制保留数据的种子开始传播，始终只缩小删除范围，不改原勾选。
 */
function keepSharedData(
  list: DeleteRequest["torrents"],
  rows: readonly DeleteTorrent[],
  purge?: PurgePlan,
) {
  const picked = new Map(list.map((t) => [torrentKey(t), t]));
  const others = new Map<string, string[]>();
  const queue = (purge?.keepData ?? []).map(torrentKey);
  const connect = (a: string, b: string) => {
    if (!others.has(a)) others.set(a, []);
    if (!others.has(b)) others.set(b, []);
    others.get(a)!.push(b);
    others.get(b)!.push(a);
  };
  for (const t of rows) {
    for (const share of t.shares) {
      connect(torrentKey(t), torrentKey({ downloader_id: t.downloader_id, hash: share.hash }));
    }
  }
  for (const [first, ...group] of purge?.sharedData ?? []) {
    if (first) for (const t of group) connect(torrentKey(first), torrentKey(t));
  }
  for (const k of others.keys()) if (!picked.get(k)?.delete_data) queue.push(k);
  const retained = new Set(purge?.retainedPaths?.map((item) => item.path));
  for (const l of purge?.linked ?? []) {
    if (l.paths.some((p) => retained.has(p))) queue.push(torrentKey(l));
  }
  const visited = new Set<string>();
  for (const key of queue) {
    if (visited.has(key)) continue;
    visited.add(key);
    const t = picked.get(key);
    if (t) t.delete_data = false;
    for (const o of others.get(key) ?? []) if (!visited.has(o)) queue.push(o);
  }
}

/**
 * 按勾选拼请求体：受保护的种子勾了「仍然删除」才删，并按（下载器编号, hash）写进确认；共用数据的只删种子。
 * 彻底删除时带上查找编号，勾了的关联种子（还在下载器里的）连数据删。
 */
export function deleteRequest(
  sel: DeleteSelector,
  p: DeletePreview,
  c: DeleteChoice,
  purge?: PurgePlan,
): DeleteRequest {
  const g = fileGroups(p.files);
  const files = [...(c.files ? g.placed : []), ...(c.existing ? g.existing : [])];
  const torrents: DeleteRequest["torrents"] = [];
  const confirm: TorrentKey[] = [];
  const seen = new Set<string>();
  for (const t of p.torrents) {
    const pick = c.torrents[torrentKey(t)];
    if (!pick?.on || (!t.deletable && !pick.force)) continue;
    const key = { downloader_id: t.downloader_id, hash: t.hash };
    seen.add(torrentKey(t));
    torrents.push({
      ...key,
      delete_data: pick.data && !sharedBy(t, c).length,
      ...(t.location_key && { location_key: t.location_key }),
    });
    if (!t.deletable) confirm.push(key);
  }
  for (const l of purge?.linked ?? []) {
    const pick = c.torrents[torrentKey(l)];
    if (!l.present || seen.has(torrentKey(l)) || !pick?.on || (!l.deletable && !pick.force))
      continue;
    const key = { downloader_id: l.downloader_id, hash: l.hash };
    torrents.push({
      ...key,
      delete_data: pick.data,
      ...(l.location_key && { location_key: l.location_key }),
    });
    if (!l.deletable) confirm.push(key);
  }
  keepSharedData(torrents, p.torrents, purge);
  const out: DeleteRequest = {
    ...sel,
    history_ids: files.map((f) => f.id),
    expected_subscription_ids: p.subscriptions.map((s) => s.id),
    allow_existing: c.existing && g.existing.length > 0,
    torrents,
    confirm_protected: confirm,
    subscription: p.subscriptions.length ? c.subscription : "keep",
  };
  // 空数组同样要回传，防止预览只有记录时把后来补进库的文件一起删掉。
  if (files.some((f) => f.removal_keys !== undefined)) {
    out.expected_removal_keys = [...new Set(files.flatMap((f) => f.removal_keys ?? []))];
  }
  if (purge) Object.assign(out, { purge: true, link_scan_id: purge.scanID });
  return out;
}

// 在库目录里直接做种时，对同一位置不能一边删、一边保留。冲突时让用户重新选择。
function pathConflict(req: DeleteRequest, p: DeletePreview, held?: ReadonlySet<string>) {
  const removing = new Set(req.history_ids);
  const data = new Set(req.torrents.filter((t) => t.delete_data).map(torrentKey));
  if (
    held?.size &&
    p.files.some(
      (f) =>
        removing.has(f.id) &&
        ((f.state === "ours" && held.has(f.path)) ||
          f.related_files?.some((e) => e.state === "ours" && held.has(e.path))),
    )
  )
    return true;
  return p.torrents.some((t) =>
    t.library_file_ids?.some((id) => removing.has(id) !== data.has(torrentKey(t))),
  );
}

/** 有没有要做的：删库文件、删种子，或者删除订阅、暂停在找的订阅 */
export function canDelete(
  req: DeleteRequest,
  p: DeletePreview,
  held?: ReadonlySet<string>,
): boolean {
  if (pathConflict(req, p, held)) return false;
  return (
    req.history_ids.length > 0 ||
    req.torrents.length > 0 ||
    (p.subscriptions.length > 0 && req.subscription === "delete") ||
    (req.subscription === "pause" && pausable(p, req.media_type) > 0)
  );
}

/** 订阅的叫法：追剧的写「追剧」，别的写「订阅」 */
const subNoun = (p: DeletePreview) => (p.subscriptions.some((s) => s.follow) ? "追剧" : "订阅");

export interface SubscriptionOption {
  value: DeleteSubscriptionAction;
  label: string;
  desc: string;
}

/** 没有要暂停的订阅时，「暂停」那一项写明为什么不用暂停 */
function noPauseWhy(p: DeletePreview): string {
  const status = new Set(p.subscriptions.map((s) => s.status));
  const only = status.size === 1 ? [...status][0] : "";
  if (only === "paused") return "不用暂停：已经暂停了";
  if (only === "pending") return "不用暂停：待确认的订阅不会去下";
  if (only === "done") return "不用暂停：已经完成了，不会再去下";
  return "不用暂停：现在不会去下";
}

/** 订阅的三个选项（画板 03 的片段）：暂停（推荐）、删除、保留；没有要暂停的订阅时「暂停」那一项写明不用暂停 */
export function subscriptionOptions(
  p: DeletePreview,
  kind: MediaKind,
  allSeasons = false,
): SubscriptionOption[] {
  const noun = subNoun(p);
  const tv = kind === "tv";
  let pauseDesc = tv
    ? "推荐：不暂停的话，台账会把删掉的集当成缺的，再去下一遍"
    : "推荐：不暂停的话，还在找的订阅会再去下一遍";
  if (!pausable(p, kind)) pauseDesc = noPauseWhy(p);
  return [
    { value: "pause", label: `暂停${noun}`, desc: pauseDesc },
    {
      value: "delete",
      label: "删除订阅",
      desc: tv ? (allSeasons ? "以后不再找这部剧" : "以后不再找这一季") : "以后不再找这部电影",
    },
    {
      value: "keep",
      label: noun === "追剧" ? "保留，继续追" : "保留订阅",
      desc: "只删这次选的文件和种子",
    },
  ];
}

/**
 * 底部的摘要，跟着勾选变：「将删除 6 个库文件、1 个种子（连数据），暂停追剧」；彻底删除时 extraLinks 是查找到的其他位置的链接数
 * （「将删除 6 个库文件、2 个种子（连数据）、其他位置的 3 个硬链接」）
 */
export function deleteSummary(
  req: DeleteRequest,
  p: DeletePreview,
  extraLinks = 0,
  held?: ReadonlySet<string>,
): string {
  if (pathConflict(req, p, held)) return "库文件与下载数据在同一位置，请统一选择删除或保留";
  const parts: string[] = [];
  if (req.history_ids.length) {
    const selected = new Set(req.history_ids);
    const files = p.files.filter((f) => selected.has(f.id));
    const videos = files.filter((f) => f.state === "ours" && !isDisc(f)).length;
    if (videos) parts.push(`${videos} 个库文件`);
    if (req.history_ids.length > videos)
      parts.push(`${req.history_ids.length - videos} 条整理记录`);
    const extras = relatedPaths(files);
    const known = extras.filter((f) => f.state === "ours" && !f.conditional);
    if (known.length) parts.push(`${known.length} 个附属文件`);
    if (extras.some((f) => f.conditional && f.state === "ours"))
      parts.push("目录无视频后清理共用文件");
  }
  const n = req.torrents.length;
  if (n) {
    const data = req.torrents.filter((t) => t.delete_data).length;
    const how = data === n ? "连数据" : data === 0 ? "只删种子" : `${data} 个连数据`;
    parts.push(`${n} 个种子（${how}）`);
  }
  if (req.purge && extraLinks > 0) parts.push(`其他位置的 ${extraLinks} 个硬链接`);
  let sub = "";
  if (req.subscription === "pause" && pausable(p, req.media_type)) sub = `暂停${subNoun(p)}`;
  else if (p.subscriptions.length && req.subscription === "delete") sub = "删除订阅";
  if (!parts.length) return sub ? `只${sub}` : "没有选要删的";
  return `将删除 ${parts.join("、")}${sub ? `，${sub}` : ""}`;
}

const MODE_ALL: Record<string, string> = {
  hardlink: "都是硬链接",
  symlink: "都是软链接",
  copy: "都是复制出来的",
};

/** 库里那些文件的总大小（不在了的不算） */
const sizeOf = (files: readonly DeleteFile[]) =>
  files.reduce((n, f) => n + (f.state === "missing" ? 0 : f.size), 0);

/**
 * 「删除库里的文件」那一行的说明：「6 个文件 · 41.2 GB · 都是硬链接，种子里的数据不受影响」；notes 是另起一行的补充
 * （换成了别的文件的只删记录、不在了的、移动整理的不在这里删）。没有能删的文件时写明为什么，勾选框不能勾。
 * 彻底删除时种子的数据也一起删，不写「种子里的数据不受影响」。
 */
export function filesView(
  files: readonly DeleteFile[],
  sel: DeleteSelector,
  purge = false,
): { line: string; notes: string[]; enabled: boolean } {
  const { placed, existing, locked } = fileGroups(files);
  const notes: string[] = [];
  if (locked.length) notes.push(`${locked.length} 个是移动整理的，是唯一的一份，不在这里删`);
  if (!placed.length) {
    const line =
      existing.length || locked.length
        ? "没有 pt-tools 放进去的文件"
        : `库里没有${scopeText(sel)}的文件`;
    return { line, notes, enabled: false };
  }
  const modes = [...new Set(placed.map((f) => f.mode))];
  const how =
    modes.length === 1
      ? (MODE_ALL[modes[0]!] ?? `都是${modeLabel(modes[0])}`)
      : modes
          .map((m) => `${modeLabel(m)} ${placed.filter((f) => f.mode === m).length} 个`)
          .join("、");
  const size = sizeOf(placed);
  const line = [
    `${placed.length} 个文件`,
    size > 0 ? shortSize(size) : "",
    purge ? how : `${how}，种子里的数据不受影响`,
  ]
    .filter(Boolean)
    .join(" · ");
  const changed = placed.filter((f) => f.state === "changed").length;
  const missing = placed.filter((f) => f.state === "missing").length;
  const checked = placed.some((f) => f.related_files !== undefined);
  if (changed)
    notes.unshift(
      checked
        ? `${changed} 个主文件已更换或无法确认归属，将保留`
        : `${changed} 个换成了别的文件，只删记录、留着文件`,
    );
  if (missing)
    notes.unshift(
      checked ? `${missing} 个主文件已不在库里` : `${missing} 个已经不在了，删的是记录`,
    );
  if (placed.some((f) => f.related_files?.length))
    notes.push("字幕、NFO、图片等逐个核对，主文件已缺失时也可能删除附属文件");
  return { line, notes, enabled: true };
}

/** 「也删导入前就有的文件」那一行的说明：「3 个文件 · 12.1 GB · 导入前就在库里，删了就没有了」 */
export function existingLine(files: readonly DeleteFile[]): string {
  const { existing } = fileGroups(files);
  const size = sizeOf(existing);
  return [
    `${existing.length} 个文件`,
    size > 0 ? shortSize(size) : "",
    "导入前就在库里，删了就没有了",
  ]
    .filter(Boolean)
    .join(" · ");
}

/** 「看文件」里一个文件的第二行：「S02E01 · 剧集库 · 硬链接 · 6.8 GB」 */
export function fileMeta(f: DeleteFile): string {
  const parts: string[] = [];
  if (f.episode > 0) {
    const ep =
      f.episode_end > f.episode
        ? `${epCode(f.episode)}–${epCode(f.episode_end)}`
        : epCode(f.episode);
    parts.push(`S${pad(f.season)}${ep}`);
  }
  if (f.library) parts.push(f.library);
  parts.push(modeLabel(f.mode));
  if (f.size > 0) parts.push(shortSize(f.size));
  return parts.join(" · ");
}

/** 种子行的标题：「OurBits · S02E01–E04 · qb」（站点 · 集 · 下载器；电影写版本） */
export function deleteTorrentTitle(t: DeleteTorrent): string {
  return [t.site || "下载器里", itemTorrentSpan(t) || t.version || "", t.downloader]
    .filter(Boolean)
    .join(" · ");
}

/** 能删的种子的说明：「分享率 1.31 · 做种 18 天 · H&R 已满足」 */
export function deleteTorrentSub(t: DeleteTorrent): string {
  const parts = [torrentData(t)];
  if (t.reason === "H&R 已满足") parts.push(t.reason);
  return parts.join(" · ");
}

/** 受保护的种子的说明：「受保护：H&R 要求做种 7 天，还差 2 天」 */
export function protectedText(t: DeleteTorrent): string {
  return `受保护：${t.why || t.protection || t.reason.replace(/^受保护：/, "")}`;
}

const STEP_KIND: Record<DeleteStep["kind"], string> = {
  subscription: "订阅",
  torrent: "种子",
  file: "库文件",
  links: "硬链接",
};

export function stepKindLabel(kind: DeleteStep["kind"]): string {
  return STEP_KIND[kind] ?? kind;
}

/** 没做成的步数：彻底删除时其他位置的链接也一个算一步，有意不删的（skipped）不算 */
export function resultFailed(r: DeleteResult): number {
  return r.failed + (r.links?.steps ?? []).filter((st) => !st.ok && !st.skipped).length;
}

/** 删完以后的一句话：都成功了（有意不删的链接另说一句），或者几步没做成 */
export function resultText(r: DeleteResult): string {
  const links = r.links?.steps ?? [];
  const skipped = links.filter((st) => !st.ok && st.skipped).length;
  const n = r.steps.length + links.length - skipped;
  const failed = resultFailed(r);
  if (failed) return `${failed} 步没做成，原因写在下面；做成了的不受影响`;
  const rest = skipped ? `另外 ${skipped} 个链接没删，原因写在下面` : "";
  if (!n) return rest || "没有要做的";
  return `删完了，${n} 步都做成了${rest ? `；${rest}` : ""}`;
}

/** 删除方式（只在大图的「删除」里给）：下载器删除只删种子与数据，彻底删除连库里的文件与找到的其他硬链接一起删，自定义是逐项勾 */
export type DeleteMode = "subscription" | "downloader" | "purge" | "custom";

export const DELETE_MODES: { value: DeleteMode; label: string }[] = [
  { value: "downloader", label: "下载器删除" },
  { value: "purge", label: "彻底删除" },
  { value: "custom", label: "自定义" },
];

/** 弹窗顶上的删除方式：从追剧与订阅打开时最前面多一种「只删订阅」 */
export function deleteModes(preset: DeletePreset): { value: DeleteMode; label: string }[] {
  return fromSubscription(preset)
    ? [{ value: "subscription", label: "只删订阅" }, ...DELETE_MODES]
    : DELETE_MODES;
}

/** 打开时选哪种删除方式：从追剧与订阅打开的是「只删订阅」（同以前列表里的删除），别的是自定义 */
export function initialMode(preset: DeletePreset): DeleteMode {
  return fromSubscription(preset) ? "subscription" : "custom";
}

/** 每种删除方式的一句话说明 */
export function modeDesc(mode: DeleteMode): string {
  if (mode === "subscription") return "只删除订阅，以后不再找；下载器里的种子和库里的文件都留着";
  if (mode === "downloader")
    return "只删下载器里的种子与数据，库里的文件留着；库里是硬链接时，空间腾不出来";
  if (mode === "purge")
    return "核实后可一并删除库文件、种子及其数据、辅种和其他位置的硬链接。请在删除前核对清单。";
  return "逐项选要删的";
}

/**
 * 按删除方式重设勾选：自定义同打开时的默认；下载器删除只勾能删的种子（连数据，种子里还有这次没选的集的不勾），不动库里的文件；
 * 彻底删除再勾上库里的全部文件（导入前就有的也勾）与查找到的、能删的关联种子；只删订阅什么都不勾。订阅都是暂停（没有要暂停的订阅时
 * 保留），从追剧与订阅打开时是删除。
 */
export function modeChoice(
  p: DeletePreview,
  mode: DeleteMode,
  kind: MediaKind,
  linked: readonly LinkedTorrentView[] = [],
  preset: DeletePreset = { kind: "item" },
): DeleteChoice {
  const c = defaultChoice(p, preset, kind);
  if (mode === "custom") return c;
  if (mode === "subscription") {
    c.files = false;
    for (const t of Object.values(c.torrents)) t.on = false;
    return c;
  }
  const g = fileGroups(p.files);
  c.files = mode === "purge" && g.placed.length > 0;
  c.existing = mode === "purge" && g.existing.length > 0;
  if (mode === "purge") addLinked(c, linked);
  return c;
}

/** 查找做完以后补上关联种子的勾选（已经有的不动）：还在下载器里、能删的默认勾 */
export function addLinked(c: DeleteChoice, linked: readonly LinkedTorrentView[]): void {
  for (const l of linked) {
    const k = torrentKey(l);
    if (l.present && !c.torrents[k]) c.torrents[k] = { on: l.deletable, force: false, data: true };
  }
}

/** 还在下载器里的关联种子（不在了的不用删） */
export function linkedRows(s: LinkScan | null): LinkedTorrentView[] {
  return s?.status === "done" ? s.linked_torrents.filter((l) => l.present) : [];
}

const baseName = (p: string) => p.split(/[\\/]/).pop() || p;

/** 关联种子那一行：「辅种 · The.Long.Night.S02E01.Other · qb」与「用着同一份文件：S02E01.mkv」 */
export function linkedTitle(l: LinkedTorrentView): string {
  return ["辅种", l.name || l.hash, l.downloader].filter(Boolean).join(" · ");
}

export function linkedSub(l: LinkedTorrentView): string {
  const names = [...new Set(l.paths.map(baseName))];
  const shown = names.slice(0, 3).join("、");
  return `用着同一份文件：${shown}${names.length > 3 ? ` 等 ${names.length} 个` : ""}`;
}

/** 查找的进度：「正在查找其他位置的硬链接：已看 12345 个文件」 */
export function scanProgress(s: LinkScan | null): string {
  if (!s || s.status === "queued") return "正在排队查找其他位置的硬链接…";
  return s.scanned > 0
    ? `正在查找其他位置的硬链接：已看 ${s.scanned} 个文件…`
    : "正在查找其他位置的硬链接…";
}

/** 查找到的其他位置的链接（路径） */
export function extraPaths(s: LinkScan | null): string[] {
  return (s?.targets ?? []).flatMap((t) => t.extra.map((e) => e.path));
}

/**
 * 删的时候不删的路径：只用着一部分的种子与可能在用的种子用着的；给了这次的请求时，还有不在请求里的关联种子（这次不删）用着的。
 */
export function heldLinks(s: LinkScan | null, req?: DeleteRequest | null): Set<string> {
  const out = new Set(s?.retained_paths?.map((item) => item.path));
  if (!s) return out;
  for (const t of [...(s.partial ?? []), ...s.unknown]) for (const p of t.paths) out.add(p);
  if (req) {
    const del = new Set(req.torrents.filter((t) => t.delete_data).map(torrentKey));
    for (const target of s.targets) {
      for (const source of target.sources) {
        if (source.kind !== "torrent" || !source.downloader_id || !source.hash) continue;
        if (!del.has(torrentKey({ downloader_id: source.downloader_id, hash: source.hash })))
          out.add(source.path);
      }
    }
    for (const l of s.linked_torrents) {
      if (l.present && !del.has(torrentKey(l))) for (const p of l.paths) out.add(p);
    }
  }
  return out;
}

/** 这次会删的其他位置的链接数：找到的减去不删的（见 heldLinks） */
export function purgeableLinks(s: LinkScan | null, held: Set<string>): number {
  return extraPaths(s).filter((p) => !held.has(p)).length;
}

/** 找到的链接里有不删的时候怎么写 */
function foundHow(s: LinkScan, held: Set<string>): string {
  const keep = extraPaths(s).filter((p) => held.has(p)).length;
  if (scanBlocked(s)) return "暂不能删除";
  if (!keep) return "一起删";
  if (s.retained_paths?.length)
    return keep >= s.extra_links
      ? "全部保留"
      : `删其中 ${s.extra_links - keep} 个，保留 ${keep} 个`;
  if (keep >= s.extra_links) return "都还有种子在用，不删";
  return `删其中 ${s.extra_links - keep} 个，${keep} 个还有种子在用、不删`;
}

function scanFinding(s: LinkScan, held: Set<string>): string {
  if (s.extra_links)
    return `找到其他位置的 ${s.extra_links} 个硬链接（${shortSize(s.extra_bytes)}），${foundHow(s, held)}`;
  // 文件的链接数即使对得上，仍可能有其他种子共用同一路径。
  if (scanBlocked(s)) return "尚未确认是否有其他种子在用这些文件";
  if (s.unsupported) return "这个系统上找不了其他位置的硬链接";
  const where = onlyIn(s);
  return where
    ? `没有其他位置的硬链接：这些文件只在${where}（见下面「会删掉这些位置的内容」）`
    : "没有找到其他位置的硬链接";
}

/**
 * 查找结果的说明：找到了几个其他位置的链接、删其中几个（held 是不删的路径，见 heldLinks）；做不了的原因（有下载器读不到、
 * 目录有重复挂载）、别的整理记录在用的文件（不删）、只删种子、数据留着的种子（names 是种子的名字，按 torrentKey）、
 * 只用着一部分的种子与可能在用的种子（不删，它们用着的链接也不删）、看不到的位置还有链接的文件（删完也腾不出空间）、
 * 这个系统查不了、没找完与判断方式的说明写进 warn。
 */
export function scanNotes(
  s: LinkScan,
  names: Map<string, string> = new Map(),
  held: Set<string> = heldLinks(s),
  req?: DeleteRequest | null,
): { found: string; warn: string[] } {
  const found = scanFinding(s, held);
  const warn: string[] = [];
  const blocked = s.unreachable ?? [];
  if (blocked.length) {
    warn.push(`这次彻底删除做不了：${blocked.join("；")}。恢复以后重新查找`);
  }
  const kept = s.kept ?? [];
  if (kept.length) {
    const labels = [...new Set(kept.map((k) => k.label))].join("、");
    warn.push(
      `${kept.length} 个文件是别的整理记录在用的（${labels}），不删、空间也腾不出来：要删到它的条目详情里删`,
    );
  }
  const picked = req && new Set(req.torrents.map(torrentKey));
  for (const k of s.keep_data ?? []) {
    const key = torrentKey(k);
    if (picked && !picked.has(key)) continue;
    const name =
      names.get(key) ?? s.linked_torrents.find((l) => torrentKey(l) === key)?.name ?? k.hash;
    warn.push(`种子「${name}」只删种子、数据留着：${k.reason}`);
  }
  for (const p of s.partial ?? []) {
    warn.push(
      `种子「${p.name || p.hash}」还用着这些文件，另外还有 ${p.other ?? 0} 个别的文件（${shortSize(p.other_bytes ?? 0)}）：不删，它用着的链接也不删`,
    );
  }
  if (s.unknown.length) {
    const names = s.unknown
      .map((u) => `${u.name || u.hash}${u.reason ? `：${u.reason}` : ""}`)
      .join("、");
    warn.push(`可能在用这些文件的种子（${names}）不删，它们涉及的链接也不删`);
  }
  const hidden = s.targets.filter((t) => (t.missing ?? 0) > 0);
  if (hidden.length) {
    const links = hidden.reduce((n, t) => n + (t.missing ?? 0), 0);
    warn.push(
      `${hidden.length} 个文件还有 ${links} 个链接在 pt-tools 看不到的地方，删完也腾不出这些文件的空间`,
    );
  }
  if (s.unsupported) warn.push("只删库里的文件与种子：别处还有硬链接的话，空间腾不出来");
  if (s.incomplete) warn.push("没找完（文件太多或用时太长）：没找到的链接不会删");
  warn.push(...(s.notes ?? []));
  return { found, warn };
}

/**
 * 每个文件的链接数都知道、都对得上记着的路径（没有看不到的、没有别的整理记录在用的）时，这些文件只在哪里：「种子的数据和库里」
 * 「库里」「种子的数据里」；对不全时为空。
 */
function onlyIn(s: LinkScan): string {
  if (!s.targets.length || (s.kept ?? []).length) return "";
  const kinds = new Set<string>();
  for (const t of s.targets) {
    if (!t.nlink_known || t.missing !== 0 || (t.kept ?? []).length) return "";
    for (const src of t.sources ?? []) kinds.add(src.kind);
  }
  if (kinds.has("record") && kinds.has("torrent")) return "种子的数据和库里";
  if (kinds.has("record")) return "库里";
  return kinds.has("torrent") ? "种子的数据里" : "";
}

/** 会删掉（或这次留着）的一处：label 是什么，path 是目录或路径，meta 是几个文件、多大 */
export interface DeleteLocation {
  label: string;
  path: string;
  meta: string;
}

/** 一组里最多列几个目录，多的并成一行「另外 N 个目录」 */
const MAX_DIRS = 5;

const dirOf = (p: string) => p.replace(/[\\/][^\\/]*$/, "") || p;

/** 按目录归并：每个目录一行（目录按字母排），meta 由那几个路径算 */
function byDir(
  label: string,
  paths: readonly string[],
  meta: (ps: string[]) => string,
): DeleteLocation[] {
  const dirs = new Map<string, string[]>();
  for (const p of paths) dirs.set(dirOf(p), [...(dirs.get(dirOf(p)) ?? []), p]);
  const keys = [...dirs.keys()].sort();
  const out = keys.slice(0, MAX_DIRS).map((d) => ({ label, path: d, meta: meta(dirs.get(d)!) }));
  if (keys.length > MAX_DIRS) {
    const rest = keys.slice(MAX_DIRS).flatMap((d) => dirs.get(d)!);
    out.push({ label, path: `另外 ${keys.length - MAX_DIRS} 个目录`, meta: meta(rest) });
  }
  return out;
}

const isDisc = (f: DeleteFile) => f.related_files?.some((e) => e.kind === "disc");

/** 同一目录级元数据可能由多条记录持有，当前文件编号仍匹配的那条才有删除资格。 */
function relatedPaths(files: readonly DeleteFile[]) {
  const paths = new Map<string, DeleteRelatedFile>();
  for (const f of files) {
    for (const e of f.related_files ?? []) {
      if (e.state !== "missing" && paths.get(e.path)?.state !== "ours") paths.set(e.path, e);
    }
  }
  return [...paths.values()];
}

export function relatedFileNote(f: DeleteRelatedFile) {
  if (f.state === "missing") return "已不存在";
  if (f.state === "changed") return "已更换或归属不明，保留";
  if (f.state === "unknown") return "暂时无法核实，执行时复查";
  if (f.conditional) return "目录中不再有视频时才删除";
  return f.kind === "subtitle" ? "字幕" : f.kind === "disc" ? "原盘文件" : "NFO 或图片";
}

/**
 * 这次删除会删掉哪些位置的内容（del）与这次留着的（keep）：库里的文件按目录（连整理时放进去的字幕、NFO 与图片），没勾的写进留着；
 * 连数据删的种子写它的数据在下载器里的路径，只删种子、数据留着的（共用数据、彻底删除复查出要留着的）写进留着；彻底删除再加上
 * 查找到的辅种的数据与其他位置的硬链接（不删的、算在辅种里的不重复列）。彻底删除还没查找完时 pending 为真。
 */
export function deleteLocations(
  req: DeleteRequest,
  p: DeletePreview,
  s: LinkScan | null,
  purge: boolean,
  held: Set<string> = heldLinks(s, req),
): { del: DeleteLocation[]; keep: DeleteLocation[]; pending: boolean; conflict?: boolean } {
  if (pathConflict(req, p, held)) return { del: [], keep: [], pending: false, conflict: true };
  const ids = new Set(req.history_ids);
  const filesMeta = (files: DeleteFile[]) => (ps: string[]) => {
    const picked = files.filter((f) => ps.includes(f.path));
    return `${picked.length} 个文件 · ${shortSize(sizeOf(picked))}`;
  };
  const shown = p.files.filter((f) => f.deletable && f.state === "ours" && !isDisc(f));
  const chosen = p.files.filter((f) => f.deletable && ids.has(f.id));
  const delFiles = shown.filter((f) => ids.has(f.id));
  const keepFiles = shown.filter((f) => !ids.has(f.id));
  const del = byDir(
    delFiles.some((f) => f.related_files !== undefined)
      ? "库里的主文件"
      : "库里的文件（连字幕、NFO 与图片）",
    delFiles.map((f) => f.path),
    filesMeta(delFiles),
  );
  const keep = byDir(
    "库里的文件",
    keepFiles.map((f) => f.path),
    filesMeta(keepFiles),
  );
  for (const f of chosen) {
    if (isDisc(f)) continue;
    if (f.state === "changed")
      keep.push({ label: "库里的主文件", path: f.path, meta: "已更换或归属不明，保留" });
    if (f.state === "unknown")
      del.push({ label: "待核实的主文件", path: f.path, meta: "执行时复查，只有归属匹配才删除" });
    if (!f.related_files && f.state !== "ours")
      del.push({
        label: "附属文件",
        path: dirOf(f.path),
        meta: "旧版预览未列出，仍可能删除字幕、NFO 和图片",
      });
  }
  for (const f of relatedPaths(chosen)) {
    const row = {
      label: f.kind === "disc" ? "原盘文件" : "附属文件",
      path: f.path,
      meta: relatedFileNote(f),
    };
    if (f.state === "changed") keep.push(row);
    else del.push(row);
  }
  const done = s?.status === "done";
  const keepData = new Set((done ? (s?.keep_data ?? []) : []).map(torrentKey));
  const picked = new Map(req.torrents.map((t) => [torrentKey(t), t]));
  for (const t of p.torrents) {
    const r = picked.get(torrentKey(t));
    if (!r) continue;
    const row = {
      label: ["种子的数据", t.site, t.downloader].filter(Boolean).join(" · "),
      path: t.path || t.title,
    };
    if (r.delete_data && !keepData.has(torrentKey(t)))
      del.push({ ...row, meta: shortSize(t.size) });
    else keep.push({ ...row, meta: "只删种子、数据留着" });
  }
  if (purge && done && s) {
    const covered = new Set<string>();
    for (const l of s.linked_torrents) {
      const k = torrentKey(l);
      if (!l.present || !picked.has(k)) continue;
      for (const path of l.paths) covered.add(path);
      const label = ["辅种的数据", l.name || l.hash, l.downloader].filter(Boolean).join(" · ");
      if (keepData.has(k) || !picked.get(k)?.delete_data)
        keep.push(...byDir(label, l.paths, () => "只删种子、数据留着"));
      else del.push(...byDir(label, l.paths, (ps) => `${ps.length} 个文件`));
    }
    // 没有勾选的辅种只保留数据，不应写成「只删种子」。已在上面列过的实际路径不再重复展示。
    for (const l of s.linked_torrents) {
      if (!l.present || picked.has(torrentKey(l))) continue;
      const paths = l.paths.filter((p) => !covered.has(p));
      keep.push(...byDir("辅种的数据", paths, () => "保留种子与数据"));
      for (const p of paths) covered.add(p);
    }
    const retained = new Map(s.retained_paths?.map((r) => [r.path, r.reason]));
    const extras = extraPaths(s).filter((path) => !covered.has(path));
    const protectedLinks = extras.filter((p) => retained.has(p));
    keep.push(
      ...byDir("其他位置的硬链接", protectedLinks, (ps) =>
        ps.length === 1 ? retained.get(ps[0]!)! : `保留 ${ps.length} 个链接`,
      ),
    );
    const links = extras.filter((path) => !held.has(path));
    del.push(...byDir("其他位置的硬链接", links, (ps) => `${ps.length} 个链接`));
  }
  return { del, keep, pending: purge && !done };
}

/** 查找结果里有做不了的原因时，彻底删除不能点 */
export function scanBlocked(s: LinkScan | null): boolean {
  return (s?.unreachable ?? []).length > 0;
}

/** 一个文件叫什么：库里的文件名（整理记录的路径），没有时用记着的第一个路径 */
const targetName = (t: LinkTarget) =>
  baseName(t.sources?.find((src) => src.kind === "record")?.path ?? t.known[0] ?? t.key);

/** 彻底删除的结果：腾出了多少，以及没腾出来的文件（还在的路径、看不到的位置的链接） */
export function purgeResult(l: LinkPurge, s: LinkScan | null): { freed: string; left: string[] } {
  const names = new Map((s?.targets ?? []).map((t) => [t.key, targetName(t)]));
  const left: string[] = [];
  for (const t of l.left) {
    const parts: string[] = [];
    if (t.remaining.length) parts.push(`还在：${t.remaining.join("、")}`);
    if ((t.missing ?? 0) > 0) parts.push(`还有 ${t.missing} 个链接在看不到的地方`);
    if (parts.length) left.push(`${names.get(t.key) ?? t.key}：${parts.join("；")}，空间没腾出来`);
  }
  if (l.unsupported) left.push("这个系统上找不了其他位置的硬链接，空间腾没腾出来不知道");
  if (l.incomplete) left.push("查找没做完，没找到的链接还在");
  return { freed: l.freed_bytes > 0 ? `腾出了 ${shortSize(l.freed_bytes)}` : "没有腾出空间", left };
}
