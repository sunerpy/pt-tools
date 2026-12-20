# pt-tools 文档

[返回项目首页](../README.md) · 文档站：[firlab.app/pt-tools](https://firlab.app/pt-tools/)（中文）· [English](https://firlab.app/pt-tools/en/)

本目录是文档站的内容源：中文页在 `docs/`，英文页在 `docs/en/` 的同一路径下，同一份文件在 GitHub 上也能直接阅读。这个文件本身是 GitHub 上的目录索引，不发布到文档站。

## 开始使用

- [pt-tools 是什么](guide/what-is-pt-tools.md)：工作方式、界面各页的用途与适用场景。
- [1.0 新功能](guide/whats-new-1.0.md)：1.0 相对 0.48.0 加入的功能与重要修复。
- [安装](guide/install.md)：Docker、Linux 与 Windows 的安装方式、环境变量和首次登录。
- [快速开始](guide/quick-start.md)：添加下载器和站点，新建第一个刷流任务（不用配置 RSS），需要时再添加 RSS 订阅。
- [首页与系统体检](guide/home-and-health.md)：打开网页先到的首页：NAS 概览、今天播出、待处理、继续观看、最近入库、这周还要播，以及下载器、存储与状态；系统体检一次检查 TMDB、站点、下载器、媒体库、磁盘、NAS、时间、备份与密钥，写明怎么修。
- [NAS 监控](guide/nas-monitor.md)：首页 NAS 概览的数据从哪来：本机来源读 pt-tools 所在主机的 CPU、内存与负载，TrueNAS 用只读 API Key 读主机、存储池、硬盘、告警与应用，群晖、飞牛等 NAS 上用 Docker 跑的 Glances 读主机、网络、存储、硬盘温度与容器，实验性的群晖、飞牛来源用 DSM 或飞牛的账号读主机、存储空间与硬盘（支持两步验证），选首页显示哪个来源，各来源的状态与重试。
- [配置说明](configuration.md)：环境变量、代理、全局设置、下载器、持久化、日志和备份。
- [升级与备份](guide/upgrade.md)：各安装方式的升级、备份与恢复。
- [Docker 运行示例](../examples/docker-run.md)、[Docker Compose 示例](../examples/docker-compose.yml)、[二进制运行示例](../examples/binary-run.md)。

## 站点与下载

### 站点与认证

- [支持站点](sites.md)：当前 78 个内置站点、认证方式与适配备注。
- [获取 Cookie / API Key](guide/get-cookie-apikey.md)：浏览器扩展同步与手动获取认证信息。
- [浏览器扩展](guide/browser-extension.md)：PT Tools Helper 的安装、Cookie 同步与站点采集。
- [站点登录状态与密钥备份](guide/site-login-monitoring.md)：登录状态监控、提醒策略、`secret.key` 备份与合规边界。
- [CookieCloud 导入](guide/cookiecloud.md)：从自建的 CookieCloud 服务取回 Cookie，在本机解密后写进站点，可选定时同步。
- [请求新增站点](guide/request-new-site.md)：采集、脱敏并提交新站点适配资料。

### 刷流与下载

- [刷流任务](guide/brush.md)：不需要 RSS 链接，从站点的种子列表里按条件挑免费的新种做种、按规则删种，限额与收益统计，以及从 Vertex 迁移。
- [种子搜索](guide/torrent-search.md)：关键字搜索与按条目搜索：选一部电影或剧集搜各站点，按质量档案打分、合并同一资源、写明能补上哪几集，按解析信息筛选。
- [RSS 订阅配置](guide/rss-subscription.md)：可选。订阅地址、选项、下载模式与故障排查，也可以用 RSS 刷流。
- [过滤规则与追剧](guide/filter-rules-tv-series.md)：关键词、通配符、正则和组合规则。
- [自动删种与磁盘保护](guide/auto-cleanup.md)：清理范围、H&R 保护、磁盘门禁、工作目录清理和任务记录清理。
- [分享率保护](guide/ratio-guard.md)：站点的计费下载量比 pt-tools 预计的多出很多、或分享率异常下降时，停止这个站点的新增下载并暂停它在下载的种子：两种信号与默认阈值、停了哪些入口、怎么恢复、怎么调与限制。
- [数据统计与每日战报](guide/user-stats.md)：每日快照、增量口径、走势图与每日战报。
- [下载器助手](guide/downloader-assistant.md)：失效种子、补站点标签、替换 tracker 与失效种子定时扫描。
- [转移做种](guide/torrent-transfer.md)：把种子搬到另一台下载器继续做种，路径映射与定时规则。
- [IYUU 辅种](guide/reseed.md)：用 IYUU 找出其他站点上数据相同的种子，核对后加进同一台下载器。

## 媒体

- [追剧与订阅](guide/media-subscribe.md)：订阅电影、追剧集的一季，主动搜索与 RSS 找资源，追剧的定时、版本锁、综艺集号与运行记录，质量档案、洗版、豆瓣想看与探索页。
- [条目详情与订阅日历](guide/media-detail.md)：一部电影或剧集的资料、库里与做种的情况、每一集入库了没有与下载过的种子；订阅日历按天列出订阅的集哪天播出，每天推送今天的更新，`/today` 与每日战报里的追剧一行。
- [整理入库](guide/media-library.md)：把下载完的电影与剧集按模板放进媒体库，刮削 NFO 与海报，通知 Emby、Jellyfin、Plex。
- [媒体识别](guide/media-recognize.md)：解析种子标题、到 TMDB 找对应的电影或剧集，手动纠正与识别词。

## 通知与 AI

- [ChatOps 快速开始](guide/chatops-quickstart.md)：通道选择、命令清单与配置入口。
- [QQ OneBot（NapCat）](guide/chatops-qq-napcat.md)：反向 WebSocket、绑定与排障。
- [Telegram Bot](guide/chatops-telegram.md)：BotFather、代理、绑定与排障。
- [飞书应用机器人](guide/chatops-feishu.md)：扫码一键创建，或者手动创建企业自建应用（权限、长连接订阅、发布版本）；open_id 名单、绑定、群里 @ 机器人与排障。
- [RSS 上新通知](guide/chatops-rss-notify.md)：通知模式、静默时段、digest、重试和配额。
- [更多通知通道](guide/notify-channels.md)：企业微信自建应用（发通知，打开接收消息以后也能收命令）、企业微信智能机器人（经长连接收命令、发通知，不需要公网地址），企业微信、钉钉、飞书群机器人，以及 Bark、Server 酱、ntfy；按事件自定义通知的标题与正文，以及 ChatOps 命令回复与 AI 助手回复的文字（消息模板）；通用 Webhook 的请求方法、请求体与预设（自定义 Webhook）。
- [AI 助手](guide/assistant.md)：pt-tools 内置的 AI 助手：接哪家大模型、怎么对话、改动类操作怎么确认、数据会发给谁。

## App 与接口

- [手机 App](guide/mobile-app.md)：配对、连接方式、各页能做什么、隐私与常见问题。
- [远程访问](guide/remote-access.md)：手机 App 扫码配对，经直连或 relay 连回 pt-tools：权限、设备管理、relay 能看到什么与审计。
- [MCP](guide/mcp.md)：让 Claude、Cursor、Cherry Studio 这类 AI 助手调用 pt-tools：令牌、客户端怎么填、工具清单与审计。
- [API 令牌](guide/api-tokens.md)：给手机 App 与脚本用的令牌：权限、有效期、撤销与审计。
- [App API](reference/app-api.md)：令牌能调用的接口：认证、约定、错误码与接口清单。
- [qB 兼容入口](guide/qbit-compat.md)：让 MoviePilot、IYUU、autobrr、Sonarr/Radarr 把 pt-tools 当成 qBittorrent：开启、客户端怎么填、能做什么。
- [Servarr 兼容入口](guide/servarr.md)：让 Seerr 把 pt-tools 当成 Radarr、Sonarr：Seerr 里怎么填、请求以后建什么订阅、不支持的与审计。

## 参考

- [常见问题](faq.md)：下载器、认证、RSS、免费暂停与数据库排障。
- [命令行](reference/cli.md)：`web`、`secret`、`clean` 等子命令与参数。
- [数据与安全](reference/security.md)：数据位置、加密范围、外连、监听端口与部署建议。
- [参与开发](reference/developers.md)：从源码构建、提交改动与维护本文档站。

## 开发与设计（仅中文）

- [开发指南](development.md)：固定工具链、构建门禁、代码规范、站点定义与 fixture 测试。
- [品牌标识](brand.md)：标志文件、变体选择、最小尺寸与留白规则。
- [ChatOps / MCP / Agent 架构](design/chatops-mcp-agent.md)：能力分层、权限模型与当前实现边界。
- [MCP Server 设计](design/phase4-mcp.md)：MCP 工具、传输与安全边界的设计记录（用法见 [MCP](guide/mcp.md)）。
- [远程访问协议](design/remote-access.md)：App 与 pt-tools 之间的配对链接、Noise 握手、隧道帧与 relay 的 v1 规范（用法见[远程访问](guide/remote-access.md)）。
- [AI Agent 设计](design/phase5-agent.md)：内置 AI 助手实现以前的 Agent 设计草稿，写了 Agent 模式、接入路径与非目标；1.0.0 的做法见 [AI 助手](guide/assistant.md)。
- [免费资格与到期处理全局安全方案](design/free-expiry-safety.md)：免费资格、延迟重推、到期暂停与多 RSS 归属的方案与实施记录，已随 1.0.0 发布。
- [低分享率提示自动确认](design/low-ratio-notice.md)：NexusPHP 低分享率提示页的调研结论与按站点自动确认的设计，未实施。

> [!NOTE]
> `docs/design/` 记录设计契约和设计时的取舍：有的已经实现（例如 MCP Server、远程访问协议），有的没有按原设计实施（例如 AI Agent 设计）。当前用户可用能力以文档站、Web UI 与 Release 说明为准。

---

## 维护文档站

文档站的文字都在本目录；VitePress 配置、主题、组件和部署在 [sunerpy/firlab](https://github.com/sunerpy/firlab) 的 `pt-tools/` 下（那里的 `README.md` 说明归属与一次性配置）。站点没有单独的域名，随 firlab.app 一起由 GitHub Pages 发布在 `/pt-tools/` 路径下。

### 目录与站点路径

下表的站点路径都相对于 `https://firlab.app/pt-tools/`，例如 `/en/` 就是 `https://firlab.app/pt-tools/en/`。

| 本目录中的路径                                                                                                                                                                                                                                              | 站点路径                      | 说明                                                                                 |
| ----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | ----------------------------- | ------------------------------------------------------------------------------------ |
| `index.md`、`en/index.md`                                                                                                                                                                                                                                   | `/`、`/en/`                   | 首页，文字在 frontmatter 里，见下文「首页数据」                                      |
| `guide/`、`reference/`、`configuration.md`、`faq.md`、`sites.md`                                                                                                                                                                                            | `/guide/*`、`/reference/*` 等 | 用户文档；`en/` 下同一路径是英文版，两种语言必须同时存在                             |
| `development.md`、`design/chatops-mcp-agent.md`、`design/phase4-mcp.md`、`design/phase5-agent.md`                                                                                                                                                           | `/development`、`/design/*`   | 只有中文；英文站同一路径是同步脚本生成的指引页（不收录）                             |
| `public/screens/`                                                                                                                                                                                                                                           | `/screens/*.webp`             | 首页与 README 的截图，见下文「截图」                                                 |
| `guide/images/`                                                                                                                                                                                                                                             | 随页面发布                    | 页面引用的图片                                                                       |
| `README.md`、`brand.md`、`design/webui-board-spec.md`、`design/media-hub-board-spec.md`、`design/home-nas-spec.md`、`design/remote-access.md`、`design/free-expiry-safety.md`、`design/low-ratio-notice.md`、`guide/chatops-mcp-agent-design.md`、`readme/` | 不发布                        | 仓库内资料；`readme/` 是根目录 README 的英文版；协议规范从用户文档以 GitHub 链接引用 |

`web/frontend/public/logo.svg` 与 `web/frontend/public/logo-dark.svg` 也会同步过去：`logo.svg` 是站点图标和浅色主题导航栏里的标志，`logo-dark.svg` 是深色主题导航栏里的标志。只改这两个文件的 PR 同样会触发下面的检查与发布。

### 一次修改怎么上线

1. 改动本目录的 PR 会触发 `.github/workflows/docs-site.yml`：检出公开的 firlab 仓库，把本目录同步进去，构建一次站点并运行 firlab 的 `pt-tools/scripts/check-dist.sh`。死链、未注册的组件、只有一种语言的页面、禁用词、不合格的首页数据，或指向 `/pt-tools/` 以外的站内链接都会让这一步失败。它不读取任何密钥，fork 的 PR 也能运行。
2. 合并到 `main` 后，`.github/workflows/publish-docs-site.yml` 运行 firlab 的 `pt-tools/scripts/sync-pt-tools-docs.sh`，把结果以 `docs(pt-tools): sync from pt-tools@<sha>` 提交到 firlab 的 `main`。这一步需要仓库密钥 `FIRLAB_DOCS_TOKEN`（见 `.github/README-secrets.md`）。
3. firlab 的 `deploy.yml` 构建主站和本站点，检查后把本站点放进主站的 `pt-tools/` 目录，一起部署到 GitHub Pages。

每个页面的页脚都写着内容来自 pt-tools 的哪个提交。

### 本地预览

```bash
git clone https://github.com/sunerpy/firlab ../firlab    # 只需一次
../firlab/pt-tools/scripts/sync-pt-tools-docs.sh "$PWD"
cd ../firlab/pt-tools && pnpm install --frozen-lockfile && pnpm dev    # http://localhost:5173/pt-tools/
```

每次修改后重新运行同步脚本。它会在页面缺少另一种语言的版本、使用了站点未注册的组件或使用了禁用词时停下并给出原因；从未提交的工作区同步时，页脚的提交号带 `-dirty`。提交前另外运行 `make docs-check`，它检查本目录内所有相对链接和锚点。

### 写作约定

- **两种语言同时更新**：中文页与英文页章节相同、顺序相同。只有中文的页面仅限开发指南和设计文档。
- **链接用相对路径**：页面之间写 `../faq.md` 这样的 `.md` 相对链接，GitHub 和文档站都能打开；英文页链接只有中文的页面时，要跳出 `en/`（如 `../../development.md`）。
- **界面文字以 Web UI 为准**：写之前对照 `web/frontend/src/config/navigation.ts`、路由和页面里的实际文字，不凭记忆写。Web UI 只有中文，英文页写成「English name (中文)」，如 `Downloader settings (下载器设置)`。
- **行为以代码为准**：默认值、选项和限制要能在代码里找到出处；与代码不符时改文档，不要沿用旧说法。
- **开头一段要能单独读懂**：文档站用标题和第一个小节标题之间的正文生成页面描述，也就是搜索结果和分享卡片里的摘要，中文取约 120 字、英文约 160 个字符的整句。开头只写「有两种做法：」这类引出列表的话，摘要就只剩这一句。
- **规范书面语**：中文页不用口语（还没、没能、免得、搭的、咋、啥、搞定、折腾），英文页不用 just、gonna、stuff。中文与英文、数字之间留空格。
- **用户页不写内部实现**：不出现 `UnifiedPTSite`、`ConfigStore`、`DiskBudget`、`MessageChain` 之类的代码名和 `§` 符号；`reference/developers.md` 例外。同步脚本会拒绝这些词。
- **未发布的能力单独说明**：实验性、开发中和计划中的功能用 `<StatusTag>` 标出，不能写成已经可用。
- **只在预览版里的能力要标出来**：预览版是版本号带 `-rc.N`、在 GitHub Releases 里标为 Pre-release 的版本。只在预览版里、正式版里没有的功能：首页条目用 `status: preview`；整页都是这类功能的页面在标题后加 `<Badge type="tip" text="X.Y 预览版" />`（英文页 `text="X.Y preview"`，X.Y 是将要包含这些功能的正式版）；只有一部分是这类功能的页面，在开头或对应小节写明哪些只在预览版里。这些功能都列进 X.Y 的新功能页（如 [1.0 新功能](guide/whats-new-1.0.md)）。X.Y 正式版发布以后去掉这些标记：首页条目改成 `status: available`，删掉 Badge 和页面里的预览版说明（整句删掉，不改写成「X.Y 加入的」）。
- **不出现真实凭证**：文字和截图里不能有真实域名下的 Cookie、Passkey、Token 或下载器地址。

### 可用组件

页面只能使用下面这些组件，其他标签会让同步失败：

| 组件                                                                                 | 用途                                                                                           |
| ------------------------------------------------------------------------------------ | ---------------------------------------------------------------------------------------------- |
| `<StatusTag status="available \| preview \| experimental \| building \| planned" />` | 发布状态，以文字显示                                                                           |
| `<ScreenFigure src dark? width height alt caption? />`                               | 截图；`dark` 是同一画面的深色主题版本                                                          |
| `<QrCode src alt caption? size? />`                                                  | 二维码图片，首页收尾用它放微信公众号的二维码                                                   |
| `<Badge>`                                                                            | VitePress 自带的标记                                                                           |
| `HomeCapabilities`、`HomeShowcases`、`HomePrivacy`、`HomeFaq`                        | 仅用于首页，各自渲染 `home:` 里的一段                                                          |
| `<HomeDeploy>`、`<HomeCloser>`                                                       | 仅用于首页，渲染 `home.deploy`、`home.closer`；标签之间写页面自己的 Markdown（安装命令；社区） |

### 首页数据

两个首页的文字都在 frontmatter 里：VitePress 的 `hero:`（名称、标题、副标题、按钮）和一段由组件渲染的 `home:`。构建时会按 firlab 中的 `pt-tools/src/.vitepress/theme/data/home-schema.ts` 检查 `home:`，缺少字段或多出未知字段都会失败。页面从上到下依次是 hero、两步演示（`stages`）、能做什么、展示、部署、数据去向、常见问题与收尾；hero 和两步演示由主题直接渲染，后面几段对应正文里的组件，顺序以正文为准。

| 键             | 内容                                                                                                                                                                 |
| -------------- | -------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `facts`        | hero 按钮下的事实行：`term`、`text`（2 到 4 条）                                                                                                                     |
| `stages`       | hero 下的两步演示：`steps`（两句话）、`screens`（两张截图，每张有 `src`、可选 `dark`、`width`、`height`、`alt`）、`caption`                                          |
| `capabilities` | 能做什么：`title`、可选 `intro`、`items[]`（至少 6 张卡：`icon`、`title`、`status`、`body`、`evidence`、`link`，可选 `wide` 占两列）                                 |
| `showcases`    | 带截图的展示（至少两段）：`title`、`intro`、`screen`（同 `stages.screens`）、可选 `caption`、`points[]`（2 到 4 条 `title`、`body`）、可选 `guide`（`text`、`link`） |
| `deploy`       | 部署方式表：`title`、可选 `intro`、`columns`、`rows[]`（`name`、`status`、`cells`，比 `columns` 少一项）、可选 `note`、可选 `guide`                                  |
| `privacy`      | 数据去向：`title`、可选 `intro`、`sendsLabel`、`modes[]`（`name`、`sends`、`detail`）                                                                                |
| `faq`          | 常见问题：`title`、可选 `intro`、`items[]`（至少 4 条：`q`、`a`，可选 `guide`）                                                                                      |
| `closer`       | 收尾：`title`、`body`、`actions[]`（`text`、`link`、`theme` 为 `brand` 或 `alt`，可选 `icon`）                                                                       |

- `status` 取值为 `available`、`preview`（只在预览版里，正式版里没有）、`experimental`、`building` 或 `planned`。
- `evidence` 是卡片上的一行证据：界面里真实出现的一行文字（`kind: code`、`text`），或一组名称（`kind: chips`、`items`）。
- `icon` 只能用 `home-schema.ts` 里 `ICON_NAMES` 列出的图标名。
- `link`、`guide.link` 写站内路径，可以带 `#锚点`；构建时检查页面和锚点都存在。文字里只能放网址链接，站内页面放进这两个字段。

### 截图

截图是 `public/screens/` 和 `guide/images/chatops/` 下的 WebP 文件。网页的截图来自真实的 Web UI 加载验收假数据（`web/frontend/scripts/board-fixtures.mjs`）后的画面，不会出现真实账号或地址：

```bash
make build-frontend
go build -o /tmp/pt-tools .
HOME=$(mktemp -d) /tmp/pt-tools web --host 127.0.0.1 --port 18310 &
node web/frontend/scripts/docs-screens.mjs http://127.0.0.1:18310
```

脚本用 Chrome 的 CDP 截图，明暗主题各一张，写回 `public/screens/`：`home` 是桌面 1440 × 900 的用户统计页，仓库根目录的 README 与 `readme/README.en.md` 顶部用的就是它；`home-mobile` 是同一页的手机布局（375 × 812），firlab 的 `pt-tools/src/public/og.svg` 用这两张画分享链接时显示的预览图 `og.png`；首页用的 `media-follow`、`media-history`、`brush`、`assistant` 只截页面的一块，按 2 倍或 1.5 倍像素截，每张截哪里、多大写在脚本开头，实际的宽高每次运行都会打印出来。两步演示里的剧「长夜将尽」是编的，海报和背景图在 `web/frontend/scripts/docs-media/`，那里的 README 写明了它们是怎么生成的。之后再用明亮主题截取 ChatOps 指南的 8 张配图（通道列表、添加通道、Telegram 与 QQ 的凭证、绑定列表与生成绑定码、操作审计、RSS 通知日志），写回 `guide/images/chatops/`。凭证里的 Token 和用户 ID 是脚本里的示例值；截图里的版本号取 `.release-please-manifest.json` 的当前版本。只重拍其中几张时用 `PT_SHOTS=media-follow,media-history`（按文件名前缀）；Chrome 路径可用 `PT_CHROME` 指定。

首页的 `app-overview-*` 是手机 App 的概览页：中文页用 `app-overview-{light,dark}`，英文页用 App 英文界面的 `app-overview-en-{light,dark}`。它们是 Flutter 测试里用 `apps/mobile/test/app/app_test.dart` 的假主机与假数据渲染出来的画面，仓库里尚无重拍脚本，App 的概览页改了以后要另外重拍。

改了截图尺寸要同步修改两个首页中的 `width` 和 `height`；提交前逐张检查图片。界面的文字或布局变化后重新截图。
