#!/usr/bin/env node
/*
 * 画板 40「弹窗、抽屉与确认 · 总览」的可执行副本。
 *
 * 画板 40 是全站浮层的**清点**：15 个 el-dialog、3 个抽屉（其中 2 个标注「当前未实现」
 * 的是提案）、19 个 ElMessageBox 确认、以及右上角的消息堆叠。每块小图的说明里都写了
 * 它来自哪个 `.vue` 文件 —— 所以这份清点是可以逐条核对的。
 *
 * 为什么不用渲染验收逐个点开：39 块里 19 块是 ElMessageBox，点开要先造出「有选中行」
 * 之类的前置状态，而它们的规格（页头 42、双按钮页脚、文案）在 board-check 里已经抽查过
 * 两个代表。这份脚本要守的是另一件事：**清单本身不许漂移** ——
 *   · 画板列了的浮层，代码里必须还在（删掉一个就红）；
 *   · 代码里新加的 el-dialog / el-drawer，必须在画板清单里有一席（悄悄加一个也红）。
 * 少了哪一边，画板 40 就从「全站清点」退化成一张过期的图。
 *
 * 用法：node scripts/dialog-scan.mjs
 */
import { readdirSync, readFileSync, statSync } from "node:fs";
import { dirname, join, relative, resolve } from "node:path";
import { fileURLToPath } from "node:url";

const ROOT = resolve(dirname(fileURLToPath(import.meta.url)), "..");
const SRC = join(ROOT, "src");

/**
 * 画板 40 的清单。`tile` 是画板上的小图名，`file` 是画板说明里标的来源文件，
 * `needle` 是这块浮层在代码里的锚点（对话框标题，或确认框里那句文案的关键片段）。
 *
 * 只有 `proposal: true` 的两块允许在代码里不存在 —— 画板自己标了「当前未实现」。
 */
const BOARD_40 = [
  // --- el-dialog（画板 00–15）
  { tile: "00 添加站点", file: "views/SiteList.vue", needle: 'title="添加站点"' },
  { tile: "01 保号配置", file: "views/SiteList.vue", needle: "保号配置 · ${configSiteName}" },
  { tile: "02 添加 RSS 订阅", file: "views/SiteDetail.vue", needle: 'title="添加 RSS 订阅"' },
  { tile: "03 编辑过滤规则", file: "views/FilterRules.vue", needle: "'编辑过滤规则'" },
  { tile: "04 匹配测试结果", file: "views/FilterRules.vue", needle: 'title="匹配测试结果"' },
  { tile: "05 推送到下载器", file: "views/TorrentSearch.vue", needle: 'title="推送到下载器"' },
  {
    tile: "06 批量推送到下载器",
    file: "views/TorrentSearch.vue",
    needle: 'title="批量推送到下载器"',
  },
  { tile: "07 编辑下载器", file: "views/DownloaderSettings.vue", needle: "'编辑下载器'" },
  {
    tile: "08 目录管理",
    file: "views/DownloaderSettings.vue",
    needle: "保存目录 · ${currentDownloader?.name",
  },
  {
    tile: "09 同步站点下载器",
    file: "views/DownloaderSettings.vue",
    needle: 'title="同步站点下载器"',
  },
  {
    tile: "10 添加通知通道",
    file: "views/chatops/Notifications.vue",
    needle: 'title="添加通知通道"',
  },
  { tile: "11 生成绑定码", file: "views/chatops/Bindings.vue", needle: 'title="生成绑定码"' },
  {
    tile: "12 批量修改存储路径",
    file: "views/DownloaderHub.vue",
    needle: 'title="批量修改存储路径"',
  },
  {
    tile: "13 添加种子到下载器",
    file: "views/DownloaderHub.vue",
    needle: 'title="添加种子到下载器"',
  },
  { tile: "14 添加目录 · 二层弹窗", file: "views/DownloaderSettings.vue", needle: "'添加目录'" },
  {
    tile: "15 删除确认 · 双动作页脚",
    file: "views/PausedTorrents.vue",
    needle: 'title="删除确认"',
  },

  // --- 抽屉（画板 16–18；17/18 画板自己标了「当前未实现」，是提案）
  { tile: "16 抽屉 · 任务详情", file: "views/DownloaderHub.vue", needle: "<el-drawer" },
  { tile: "17 抽屉 · 筛选", file: "views/SiteList.vue", needle: "<el-drawer", proposal: true },
  {
    tile: "18 抽屉 · 通道调试",
    file: "views/chatops/Notifications.vue",
    needle: "<el-drawer",
    proposal: true,
  },

  // --- ElMessageBox 确认（画板 19–37）
  // 2026-10「调度器」改名「RSS 任务」，确认文案跟着改；小图名照画板原样
  { tile: "19 确认 · 停止所有任务", file: "stores/runtime.ts", needle: "确定停止 RSS 任务吗" },
  {
    tile: "20 确认 · 启动所有任务",
    file: "stores/runtime.ts",
    needle: "按当前配置启动 RSS 任务吗",
  },
  { tile: "21 确认 · 批量删除记录", file: "views/TaskList.vue", needle: "ElMessageBox.confirm" },
  { tile: "22 确认 · 删除站点", file: "views/SiteList.vue", needle: "ElMessageBox.confirm" },
  { tile: "23 确认 · 删除 RSS", file: "views/SiteDetail.vue", needle: "ElMessageBox.confirm" },
  { tile: "24 确认 · 删除过滤规则", file: "views/FilterRules.vue", needle: "ElMessageBox.confirm" },
  {
    tile: "25 确认 · 删除下载器",
    file: "views/DownloaderSettings.vue",
    needle: "ElMessageBox.confirm",
  },
  { tile: "26 确认 · 删除保存目录", file: "views/DownloaderSettings.vue", needle: "删除目录" },
  { tile: "27 确认 · 恢复暂停任务", file: "views/PausedTorrents.vue", needle: "ElMessageBox" },
  { tile: "28 确认 · 批量删除暂停任务", file: "views/PausedTorrents.vue", needle: "批量" },
  { tile: "29 确认 · 清理工作目录", file: "views/AutoCleanup.vue", needle: "ElMessageBox" },
  { tile: "30 确认 · 批量下载", file: "views/TorrentSearch.vue", needle: "ElMessageBox" },
  { tile: "31 确认 · 批量推送", file: "views/TorrentSearch.vue", needle: "批量推送" },
  { tile: "32 确认 · 复制链接", file: "views/TorrentSearch.vue", needle: "复制" },
  {
    tile: "33 确认 · 删除通知通道",
    file: "views/chatops/Notifications.vue",
    needle: "ElMessageBox",
  },
  {
    tile: "34 确认 · 停用状态下测试",
    file: "views/chatops/NotificationDetail.vue",
    needle: "ElMessageBox",
  },
  {
    tile: "35 确认 · 取消 RSS 通知",
    file: "views/chatops/RSSNotifications.vue",
    needle: "ElMessageBox",
  },
  {
    tile: "36 确认 · 撤销 ChatOps 绑定",
    file: "views/chatops/Bindings.vue",
    needle: "ElMessageBox",
  },
  { tile: "37 确认 · 升级到预发版", file: "components/VersionChecker.vue", needle: "ElMessageBox" },

  // --- 消息堆叠（画板 38）
  { tile: "38 消息堆叠 · 右上角", file: "views/SiteList.vue", needle: "ElMessage" },
];

/**
 * 画板清单之外、但代码里确实存在的弹窗 —— 每条都要写清为什么画板上没有它。
 * 这不是豁免：它同样会被打印出来给 owner 看。
 */
const NOT_ON_BOARD = {
  "views/ApiTokens.vue":
    "API 令牌页（路线图 M12）晚于画板 40 定稿：新建令牌与只显示一次明文的弹窗不在那张清点图里",
  "views/RemoteAccess.vue":
    "远程访问页（路线图 M15）晚于画板 40 定稿：添加设备（二维码与倒计时）的弹窗不在那张清点图里",
  "views/BrushTasks.vue":
    "刷流任务页（路线图 M3）晚于画板 40 定稿：任务编辑弹窗、删除任务的弹窗（选留下的种子交给自动删种还是保留）与种子抽屉都不在那张清点图里",
  "components/brush/BrushRunsDrawer.vue":
    "刷流任务的运行记录抽屉（2026-10-27）晚于画板 40 定稿：每一轮的状态与步骤，与种子抽屉同一种样式",
  "components/reseed/ReseedRunDrawer.vue":
    "辅种轮次的详情抽屉（2026-10-30）晚于画板 40 定稿：每一轮的计数、步骤与尝试，与刷流运行记录抽屉同一种样式",
  "views/Reseed.vue":
    "IYUU 辅种页（路线图 M6）晚于画板 40 定稿：停止一轮的确认弹窗（可勾选一起取消等待中的任务）不在那张清点图里",
  "views/TorrentTransfer.vue":
    "转移做种页（路线图 M5）晚于画板 40 定稿：定时规则的编辑弹窗不在那张清点图里",
  "views/MediaRecognize.vue":
    "媒体识别页（路线图 M9）晚于画板 40 定稿：识别词的添加 / 编辑弹窗不在那张清点图里",
  "views/MediaLibrary.vue":
    "媒体库页（路线图 M10、M23）晚于画板 40 定稿：媒体库、二级分类、路径映射、媒体服务器的编辑弹窗不在那张清点图里",
  "views/MediaHistory.vue":
    "整理历史页（路线图 M10）晚于画板 40 定稿：删除记录（可连库里的文件一起删）的确认弹窗不在那张清点图里",
  "components/media/OrganizeDialog.vue":
    "「整理入库」（路线图 M10）晚于画板 40 定稿：任务列表与下载器 Web UI 共用这个弹窗；整理历史与媒体库页用它手动整理一个文件或目录（标题是「手动整理」）",
  "views/MediaSubscriptions.vue":
    "订阅页（路线图 M11）晚于画板 40 定稿：豆瓣想看的条目弹窗不在那张清点图里",
  "components/media/SubscribeDialog.vue":
    "「订阅」（路线图 M11）晚于画板 40 定稿：探索页与订阅页共用这个弹窗",
  "components/media/SubscriptionDetailDialog.vue":
    "订阅详情（路线图 M11）晚于画板 40 定稿：分集与下载过的种子",
  "components/media/QualityProfileDialog.vue": "质量档案的添加与修改（路线图 M11）晚于画板 40 定稿",
  "components/media/DoubanSourceDialog.vue":
    "豆瓣想看来源的添加与修改（路线图 M11）晚于画板 40 定稿",
  "components/downloader/TransferDialog.vue":
    "「转移到其他下载器」（路线图 M5）晚于画板 40 定稿：下载器 Web UI 与任务列表的批量操作共用这个弹窗",
  "components/tasks/TaskCleanupDialog.vue":
    "任务列表的「清理任务记录」（2026-12-04）晚于画板 40 定稿：自动清理的保留天数，与按天数预览、确认后清理任务记录；" +
    "样式沿用自动删种页的「清理工作目录」，规则见 docs/guide/auto-cleanup.md 的「任务记录清理」",
  "views/DynamicSiteSettings.vue":
    "动态站点两个弹窗：路由在 router/index.ts 里已注释掉，画板刻意不画（design-system.md 的说明）",
  "views/AutoCleanup.vue#cpTitle":
    "自动删种的「预览会删哪些」（路线图 M23）晚于画板 40 定稿：只读的结果弹窗，不在那张清点图里",
  "views/SiteList.vue#导入站点模板":
    "「导入站点模板」弹窗晚于画板 40 定稿，功能已上线但没进那张清点图",
  "views/SiteDetail.vue#编辑 RSS 订阅":
    "「编辑 RSS 订阅」与「添加 RSS 订阅」除 v-model 目标外逐字相同，画板只出一个规格",
  "views/chatops/Notifications.vue#通知详情":
    "列表页的只读详情弹窗，画板把通道详情画成了独立路由（板 23/37）",
  "components/shell/MobileChrome.vue":
    "底栏「我的」的上拉面板 —— 它的规格在画板 34（移动 · 我的），不在这张清点图里",
  "components/search/EntrySearch.vue#筛选":
    "按条目搜索（媒体中心 M2a）晚于画板 40 定稿：视口窄于 1280 时左栏收进这个抽屉，内容就是画板 06 的左栏",
  "components/search/BlockDialog.vue":
    "「不要这个种子」（媒体中心 M2b）晚于画板 40 定稿：按条目搜索、关键字搜索与订阅详情共用，写原因、作用范围，订阅详情里还能顺手删种",
  "views/FreeWatches.vue":
    "等免费页（媒体中心 M2b）晚于画板 40 定稿：改到期时间的弹窗不在那张清点图里",
  "components/search/BatchWatchDialog.vue":
    "「批量等免费」（#935）晚于画板 40 定稿：关键字搜索多选后一次登记等免费，先试算会登记几条、跳过几条；表单沿用推送弹窗，见 docs/guide/torrent-search.md",
  "components/freewatch/FreeWatchSearchEditor.vue":
    "「新建 / 编辑搜索订阅」（#935 P3）晚于画板 40 定稿：等免费页的搜索订阅与关键字搜索的「定时登记等免费…」共用，" +
    "底部「试运行」按还没保存的表单搜一次；表单沿用批量等免费弹窗，见 docs/guide/torrent-search.md",
  "components/search/PushReseedDialog.vue":
    "「推送前辅种」（#933 P2）晚于画板 40 定稿：关键字搜索推送一个种子时，下载器里已有同一个种子或文件完全相同的种子，" +
    "先问改为辅种、照常下载还是取消；样式沿用「不要这个种子」弹窗，见 docs/guide/torrent-search.md",
  "components/freewatch/FreeWatchSearchList.vue":
    "搜索订阅列表（#935 P3）晚于画板 40 定稿：按存着的条件试运行的结果弹窗，与删除订阅的弹窗（可勾选一起取消它登记、还在等的）",
  "components/media/ImportLibraryDialog.vue":
    "「导入已有文件」（媒体中心 M5）晚于画板 40 定稿：媒体库页每个库的导入弹窗，以及它里面在库目录里浏览的「选一个文件夹」",
  "components/media/MediaDeleteDialog.vue":
    "「删除一部片」（媒体中心 M7）晚于画板 40 定稿：条目详情的删除弹窗，规格是画板 03 的片段「删除这一季」（docs/design/media-hub-board-spec.md）",
  "components/nas/NasSourceDialog.vue":
    "「添加 / 编辑来源」（首页 NAS 概览 H2）晚于画板 40 定稿：NAS 监控页接入一个来源的弹窗，测试连接、信任自签证书与验证码都在里面；画板与 docs/design/home-nas-spec.md 都没画这一页，样式沿用远程访问页，字段与行为见 docs/guide/nas-monitor.md",
  "components/media/SubscribePreview.vue":
    "订阅弹窗的「试搜索」抽屉（追剧方案 F2）晚于画板 40 定稿：按还没保存的表单搜一次，三栏结果与结果上的操作见 docs/guide/media-subscribe.md；卡片沿用按条目搜索（画板 06）的写法",
  "mobile/SubscriptionPreview.vue":
    "手机 App 追剧编辑页的「试搜索」（追剧方案 F3）晚于画板 40 定稿：占满屏的结果弹层与点一组弹出的操作列表，" +
    "只在 App 内嵌的编辑页里出现；三栏与操作同网页的试搜索抽屉，见 docs/guide/mobile-app.md",
  "components/settings/RatioGuardResumeDialog.vue":
    "「恢复分享率保护」（1.5.0）晚于画板 40 定稿：顶部提示条、站点详情横条与全局设置的各站点状态共用，" +
    "写明触发原因与停了哪些入口，可选是否同时开始保护暂停的种子；样式沿用「推送前辅种」弹窗",
  "components/home/HomeTodo.vue#drawerTitle":
    "首页「待处理」的抽屉（媒体中心 M8）晚于画板 40 定稿：「全部」与抽屉类的标签打开它，一件事一行；规格在画板 02、07（docs/design/media-hub-board-spec.md）",
  "components/search/EntrySearch.vue#(drawer 无 title)":
    "按条目搜索（媒体中心 M2a）在手机上的筛选面板：规格在画板 10（媒体中心那一组），不在画板 40 的清点图里",
  "views/MediaItem.vue#(drawer 无 title)":
    "条目详情（媒体中心 M3）在手机上点一行种子从底部弹出的操作（在下载器里打开、删除这个种子、不要这个种子）：画板 08 写了「点一行打开底部菜单」，不在画板 40 的清点图里",
  "views/chatops/RSSNotifications.vue#通知详情":
    "移动端专用：行卡替代了桌面表格的展开行，详情只能放弹窗。画板 26 画的是桌面展开行，" +
    "画板 40 定稿时移动端行卡还没落地，所以两张图上都没有它。桌面走展开行，不会用到这个弹窗。",
};

function walk(dir) {
  const out = [];
  for (const name of readdirSync(dir)) {
    const p = join(dir, name);
    if (statSync(p).isDirectory()) out.push(...walk(p));
    else out.push(p);
  }
  return out;
}

const files = walk(SRC).filter((f) => f.endsWith(".vue") || f.endsWith(".ts"));
const body = new Map(files.map((f) => [relative(SRC, f), readFileSync(f, "utf8")]));

const problems = [];
let proposals = 0;

/* ① 画板列了的，代码里必须还在 */
for (const row of BOARD_40) {
  const src = body.get(row.file);
  if (src === undefined) {
    problems.push(`画板「${row.tile}」标的来源文件不存在：${row.file}`);
    continue;
  }
  if (src.includes(row.needle)) continue;
  if (row.proposal) {
    proposals += 1;
    continue;
  }
  problems.push(`画板「${row.tile}」在 ${row.file} 里找不到锚点「${row.needle}」`);
}

/*
 * ② 代码里的每一个 el-dialog / el-drawer **实例**都要有归属。
 *
 * 这里原来是按**文件**判的：只要某个文件因为任意一条（哪怕是一条 ElMessageBox）
 * 进了 claimedFiles，整个文件的弹窗反扫就被跳过 —— 于是
 * `RSSNotifications.vue` 的移动端「通知详情」弹窗既不在清单里、也没有说明，脚本照样报
 * 「清点一致」。评审指着这一点说「这不能证明浮层数量按稿」，判得对。
 *
 * 改成按实例判：把每个弹窗开标签里的 title 抓出来当身份，
 * 逐个要求它被 BOARD_40 的某条认领，或在 NOT_ON_BOARD 里写明为什么不在画板上。
 */
function dialogInstances(src) {
  const out = [];
  const re = /<el-(dialog|drawer)\b/g;
  let m;
  while ((m = re.exec(src)) !== null) {
    /* 开标签可能跨多行，取到第一个 '>' 为止 */
    const close = src.indexOf(">", m.index);
    const tag = src.slice(m.index, close < 0 ? m.index + 400 : close);
    const title = /:?title="([^"]*)"/.exec(tag)?.[1] ?? "";
    out.push({ kind: m[1], title });
  }
  return out;
}

for (const [rel, src] of body) {
  if (!rel.endsWith(".vue")) continue;
  for (const inst of dialogInstances(src)) {
    const id = `${rel}#${inst.title || `(${inst.kind} 无 title)`}`;
    /* 画板清单认领：同文件的某条锚点出现在这个实例的 title 里，或它就是抽屉那条 */
    const claimed = BOARD_40.some((r) => {
      if (r.file !== rel) return false;
      if (r.needle === "<el-drawer") return inst.kind === "drawer";
      const needle = r.needle.replace(/^title="|"$/g, "").replace(/^'|'$/g, "");
      return inst.title !== "" && (inst.title.includes(needle) || needle.includes(inst.title));
    });
    if (claimed) continue;
    if (NOT_ON_BOARD[id] || NOT_ON_BOARD[rel]) continue;
    problems.push(`${id} 这个弹窗/抽屉画板 40 的清单里没有，也没写为什么`);
  }
}

for (const p of problems) console.log(`✗ ${p}`);
for (const [k, why] of Object.entries(NOT_ON_BOARD)) {
  console.log(`· 画板清单之外 ${k} —— ${why}`);
}
console.log(
  problems.length === 0
    ? `画板 40 清点一致：${BOARD_40.length - proposals} 处浮层在位，${proposals} 处是画板标注的未实现提案`
    : `画板 40 清点不一致：${problems.length} 处`,
);
process.exit(problems.length === 0 ? 0 : 1);
