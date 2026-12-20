<div align="center">

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="./web/frontend/public/logo-dark.svg" />
  <img src="./web/frontend/public/logo.svg" alt="pt-tools" width="128" />
</picture>

# pt-tools

### PT 站点自动化：刷流辅种、追剧入库、RSS 下载、签到保号与数据统计

[![CI](https://github.com/sunerpy/pt-tools/actions/workflows/ci.yml/badge.svg?branch=main)](https://github.com/sunerpy/pt-tools/actions/workflows/ci.yml)
[![Release](https://img.shields.io/github/v/release/sunerpy/pt-tools)](https://github.com/sunerpy/pt-tools/releases)
[![Docker Pulls](https://img.shields.io/docker/pulls/sunerpy/pt-tools)](https://hub.docker.com/r/sunerpy/pt-tools)
[![Codecov](https://codecov.io/gh/sunerpy/pt-tools/branch/main/graph/badge.svg)](https://codecov.io/gh/sunerpy/pt-tools)
[![License](https://img.shields.io/badge/license-MIT-green)](./LICENSE)

[文档站](https://firlab.app/pt-tools/) · [1.0 亮点](#10-亮点) · [基础功能](#基础功能) · [安装](#安装) · [快速开始](#快速开始) · [用法](#用法) · [文档](#文档) · [开发](#开发)

[**简体中文**](./README.md) · [English](./docs/readme/README.en.md)

</div>

---

pt-tools（也写作 PTTools）是自托管的 PT 站点管理工具：刷流任务直接读站点的种子列表、挑新的免费种做种，不用配置 RSS；还能按 RSS 自动下载、IYUU 辅种，订阅电影、追剧并整理进媒体库，每天签到、在封号前提醒，汇总各站点的数据，统一管理 qBittorrent 和 Transmission；手机 App、QQ、Telegram、飞书、企业微信与内置的 AI 助手都能查看和操作。内置 79 个站点，支持 Docker、Linux 和 Windows。完整文档在 **[firlab.app/pt-tools](https://firlab.app/pt-tools/)**。

> [!TIP]
> **不会配置，或者懒得一项项填？交给 AI。** 在「AI 助手」里填一个大模型的 API Key，直接告诉它要加哪个下载器、站点、刷流任务、RSS 订阅或通知通道，它列出改以前、改以后，你点确认才保存。也可以打开 [MCP](https://firlab.app/pt-tools/guide/mcp)，给令牌勾上「配置」，让你自己的 Agent（WorkBuddy、Qwen Code、Codex、Claude Code、Cursor 等）帮你读改 pt-tools 的配置。见[让助手改配置](https://firlab.app/pt-tools/guide/assistant#改配置)。

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="./docs/public/screens/home-dark.webp" />
  <img src="./docs/public/screens/home-light.webp" alt="pt-tools 的用户统计页：各站点的上传量、分享率、做种数、积分和等级" width="1440" />
</picture>

<details open>
<summary>首页、系统体检、追剧、刷流、AI 助手与手机 App 的截图（演示数据）</summary>

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="./docs/guide/images/home/home-page-dark.webp" />
  <img src="./docs/guide/images/home/home-page-light.webp" alt="首页：TrueNAS 的 NAS 概览（CPU、内存、网络、存储，存储池、硬盘温度与告警）和今天播出的集" width="1440" />
</picture>

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="./docs/guide/images/home/system-check-dark.webp" />
  <img src="./docs/guide/images/home/system-check-light.webp" alt="系统体检：4 项要处理，列出连不上的下载器、过期的 Cookie、媒体库路径与备份失败，每项带「去处理」" width="1440" />
</picture>

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="./docs/public/screens/media-follow-dark.webp" />
  <img src="./docs/public/screens/media-follow-light.webp" alt="剧集「长夜将尽」的条目详情页：追剧中 · 第 2 季，库里第 1 季 12 集、第 2 季 6 集，版本锁 HHWEB 2160p" width="640" />
</picture>

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="./docs/public/screens/brush-dark.webp" />
  <img src="./docs/public/screens/brush-light.webp" alt="刷流任务页：在做种子、今日上传与下载、累计分享率，两个刷流任务和最近 30 天的收益" width="1440" />
</picture>

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="./docs/public/screens/assistant-dark.webp" />
  <img src="./docs/public/screens/assistant-light.webp" alt="AI 助手回答追剧进度：第 7 集已经下好并硬链接进剧集库" width="960" />
</picture>

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="./docs/public/screens/app-overview-dark.webp" />
  <img src="./docs/public/screens/app-overview-light.webp" alt="手机 App 的概览页：上传、下载、分享率、魔力与下载器做种" width="300" />
</picture>

「长夜将尽」是编的剧，海报与背景图是生成的。

</details>

## 1.0 亮点

- **[AI 助手](https://firlab.app/pt-tools/guide/assistant)与 [MCP](https://firlab.app/pt-tools/guide/mcp)**：接上 OpenAI 兼容的大模型（DeepSeek、通义千问、Kimi、硅基流动、OpenRouter、Ollama 等），在网页、App、Telegram、QQ 或飞书里用自然语言查数据、搜索与推送种子、追剧和管理订阅、整理媒体库，还能[帮你改配置](https://firlab.app/pt-tools/guide/assistant#改配置)（下载器、站点、RSS、通知通道等，密钥只写不读）；改动类操作每次都先列出改以前、改以后，你确认了才执行。打开 MCP 以后，WorkBuddy、Qwen Code、Codex、Claude Code、Cursor 这类支持 MCP 的 Agent 也能调用同一套工具。
- **[扫码一键创建飞书应用机器人](https://firlab.app/pt-tools/guide/chatops-feishu#扫码一键创建-推荐)**：在网页上生成二维码，用飞书扫码并确认，pt-tools 就在扫码人所在的企业里建好应用，预填收发消息要的权限与事件，随后建好并启用通道、连上飞书，扫码的人成为管理员并直接绑定。不用去飞书开发者后台开启机器人能力、开通权限、改订阅方式、发布版本；pt-tools 主动连出到飞书，不需要公网地址。
- **[追剧与媒体库](https://firlab.app/pt-tools/guide/media-subscribe)**：订阅电影、追剧集的一季，pt-tools 到各站点搜索并按质量档案挑资源，下载完按命名模板[整理进媒体库](https://firlab.app/pt-tools/guide/media-library)、刮削 NFO 与海报、通知 Emby、Jellyfin 或 Plex，每部片的[详情页与订阅日历](https://firlab.app/pt-tools/guide/media-detail)写明每一集入库了没有。
- **[刷流](https://firlab.app/pt-tools/guide/brush)与 [IYUU 辅种](https://firlab.app/pt-tools/guide/reseed)**：从站点的种子列表里按条件挑免费的新种做种、按规则删种，不需要 RSS 链接，收益按天统计；IYUU 找出其他站点上数据相同的种子，校验到 100% 才开始做种，数据只存一份。
- **[手机 App](https://firlab.app/pt-tools/guide/mobile-app)与[远程访问](https://firlab.app/pt-tools/guide/remote-access)**：Android App 扫网页上的二维码配对，先试直连、连不上再经 relay 连回 pt-tools，连接端到端加密，在外面也能看概览、管理种子与订阅。
- **[首页、NAS 监控与系统体检](https://firlab.app/pt-tools/guide/home-and-health)**：打开网页先到首页，上面是 NAS 的 CPU、内存、网络与存储（数据来自本机、TrueNAS、Glances 等[来源](https://firlab.app/pt-tools/guide/nas-monitor)）、今天播出的集与待处理的事；系统体检一次检查 TMDB、站点、下载器、媒体库、磁盘与备份，写明怎么修。
- **[通知通道与消息模板](https://firlab.app/pt-tools/guide/notify-channels)**：除了 QQ、Telegram、[飞书应用机器人](https://firlab.app/pt-tools/guide/chatops-feishu)、[企业微信自建应用](https://firlab.app/pt-tools/guide/notify-channels#企业微信自建应用)和[企业微信智能机器人](https://firlab.app/pt-tools/guide/notify-channels#企业微信智能机器人)，通知还能发到企业微信群机器人、钉钉、飞书群机器人、Bark、Server 酱、ntfy 与自定义 Webhook，每类事件的标题与正文都可以用模板改写。
- **[签到与封号提醒](https://firlab.app/pt-tools/guide/site-login-monitoring)**：按站点开启每日签到，验证码与签到题可以交给 AI；长期未登录、快要封号之前提醒你去登录。
- **[数据统计与分享图](https://firlab.app/pt-tools/guide/user-stats)**：每天存一份各站点的数据快照，按日、周、月看增量与走势，每日战报发到通知通道，统计可以[导出成分享图](https://firlab.app/pt-tools/guide/user-stats#导出分享图)（五种样式）。
- **[qB 兼容](https://firlab.app/pt-tools/guide/qbit-compat)与 [Servarr 兼容入口](https://firlab.app/pt-tools/guide/servarr)**：MoviePilot、IYUU、Sonarr 这类工具可以把 pt-tools 当成 qBittorrent（加的种子照常经过磁盘空间与做种容量的检查），Seerr 可以把它当成 Radarr 与 Sonarr，请求的电影与剧集建成订阅。

完整的变更见 [1.0 新功能](https://firlab.app/pt-tools/guide/whats-new-1.0)。

## 基础功能

- **站点与搜索**：79 个内置站点，覆盖 NexusPHP、mTorrent、Gazelle、HDDolby 和 Rousi 等架构，支持 Cookie、API Key 和 Passkey；在一个页面查看所有站点的上传量、分享率、做种、积分和等级进度；跨站点搜索的结果可以直接推送到下载器，也可以选一部电影或剧集按条目搜索。
- **[刷流任务](https://firlab.app/pt-tools/guide/brush)**：选一个站点和一台下载器就能开始，用站点凭证读种子列表，按优惠、剩余时间、体积和人数挑新种，按做种时长、分享率和平均上传速度删种，不需要 RSS 链接；同时下载数、任务总体积、每天加入的体积都可以限额。
- **RSS 自动下载（可选）**：定时拉取订阅，用关键词、通配符或正则过滤标题，也可以用来刷流；免费期结束时没下完的种子按每条订阅的设置暂停或删除。
- **下载器**：可以添加多个 qBittorrent 和 Transmission，按 RSS 订阅、站点、默认下载器的顺序决定推送到哪一个；推送前检查剩余空间和站点做种容量，按做种时长、分享率等条件清理旧种子，并保护 H&R 种子；种子可以[转移](https://firlab.app/pt-tools/guide/torrent-transfer)到另一台下载器继续做种。
- **[分享率保护](https://firlab.app/pt-tools/guide/ratio-guard)**：站点记下的计费下载量比 pt-tools 推算的多出很多（例如站点把出口 IP 认成盒子、免费种按 100% 计下载），或者分享率异常下降时，停止这个站点的刷流、RSS、等免费、订阅与手动推送等全部新增下载，暂停它在下载的种子并马上通知；确认原因后在网页、App 或 ChatOps 里恢复。默认开启，只看下降速度，分享率低但没有异常下载时不会停刷流。
- **ChatOps**：在 QQ（OneBot）、Telegram、[飞书应用机器人](https://firlab.app/pt-tools/guide/chatops-feishu)（扫码就能建好机器人）、[企业微信自建应用](https://firlab.app/pt-tools/guide/notify-channels#企业微信自建应用)（回调地址要能从公网访问）和[企业微信智能机器人](https://firlab.app/pt-tools/guide/notify-channels#企业微信智能机器人)（长连接，不需要公网地址）里查看状态、暂停或删除种子、增删 RSS 订阅、追剧，每条命令都记入操作审计；RSS 上新通知支持静默时段、合并摘要、失败重试和每小时配额。
- **浏览器扩展**：[PT Tools Helper](tools/browser-extension/README.md) 一键或定时同步站点 Cookie，并采集脱敏后的页面数据，用于申请新增站点。
- **部署与维护**：Docker 镜像（amd64、arm64）、Linux 与 Windows 二进制和飞牛 fnOS 应用包，1Panel、Unraid、飞牛 fnOS 上有 Docker 应用定义；二进制部署可以在 Web 界面升级；每天定时备份数据库，可以在网页上恢复；访问站点和下载器可以走 HTTP、HTTPS 或 SOCKS5 代理，也可以只让选中的站点走代理。

> [!WARNING]
> RSS 未关联任何过滤规则时，pt-tools **只会下载免费种子**。追剧或下载特定的非免费资源时，请创建过滤规则并按需关闭「仅免费」。

## 安装

### Docker Compose（推荐）

```yaml
services:
  pt-tools:
    image: sunerpy/pt-tools:latest
    container_name: pt-tools
    environment:
      PT_HOST: "0.0.0.0"
      PT_PORT: "8080"
      TZ: "Asia/Shanghai"
    ports:
      - "8080:8080"
    volumes:
      - ./data:/app/.pt-tools
    restart: unless-stopped
    logging:
      driver: json-file
      options:
        max-size: "10m"
        max-file: "3"
```

保存为 `compose.yml` 后运行 `docker compose up -d`。镜像同时发布在 Docker Hub（`sunerpy/pt-tools`）和 GHCR（`ghcr.io/sunerpy/pt-tools`），都包含 amd64 与 arm64。1Panel、Unraid 与飞牛 fnOS 的安装方法见[安装](https://firlab.app/pt-tools/guide/install#nas)；飞牛 fnOS 也可以在应用中心手动安装 Release 里的飞牛应用包（`pt-tools-fnos-x86.fpk`），见[安装：飞牛 fnOS](https://firlab.app/pt-tools/guide/install#飞牛-fnos)。

> [!IMPORTANT]
> 必须持久化 `/app/.pt-tools`。这个目录里有数据库、配置和用来加密站点凭证的 `secret.key`；密钥丢失后，已保存的 Cookie 无法恢复。

### 安装脚本

```bash
# Linux
curl -fsSL https://raw.githubusercontent.com/sunerpy/pt-tools/main/scripts/install.sh | sh
```

```powershell
# Windows PowerShell
irm https://raw.githubusercontent.com/sunerpy/pt-tools/main/scripts/install.ps1 | iex
```

脚本会下载最新版本的压缩包和同一版本的 `checksums.txt`，SHA-256 不一致时拒绝安装。用 `TOOL_VERSION` 指定版本（例如 `TOOL_VERSION=v1.0.0`），Linux 上用 `TOOL_INSTALL_DIR` 指定安装目录（默认 `~/.local/bin`）。

### 预编译二进制

从 [Releases](https://github.com/sunerpy/pt-tools/releases) 下载。每个版本都附带 `checksums.txt` 和构建来源证明，`gh attestation verify` 的用法写在每个 Release 的说明里：

| 系统    | 架构  | 文件                             |
| ------- | ----- | -------------------------------- |
| Linux   | amd64 | `pt-tools-linux-amd64.tar.gz`    |
| Linux   | arm64 | `pt-tools-linux-arm64.tar.gz`    |
| Windows | amd64 | `pt-tools-windows-amd64.exe.zip` |
| Windows | arm64 | `pt-tools-windows-arm64.exe.zip` |

解压后运行 `pt-tools web --host 0.0.0.0 --port 8080`。没有 macOS 二进制，macOS 请使用 Docker。systemd 服务、Windows 与更多 Docker 示例见[安装](https://firlab.app/pt-tools/guide/install)、[二进制运行指南](examples/binary-run.md)和[Docker 示例](examples/docker-run.md)。

Android App 的安装包（大多数手机用 `pt-tools-app-arm64-v8a.apk`）在同一个 Release 里，版本号与服务端相同，见[手机 App](https://firlab.app/pt-tools/guide/mobile-app)。

### 从 0.48 升级

换成新的镜像或二进制，照常启动即可：数据库结构在启动时自动迁移，迁移以前会先自动备份一次。要回到 0.48.0，用这份升级前备份恢复，步骤见[升级与备份](https://firlab.app/pt-tools/guide/upgrade)。

### 从源码构建

需要 Go `1.26.12`、Node.js `25.2.0` 和 pnpm `10.25.0`，运行 `make build-local`，详见[开发指南](docs/development.md)。

## 快速开始

1. 打开 <http://localhost:8080>，用初始账号 `admin` / `adminadmin` 登录，并立即在「系统 → 修改密码」中修改密码。
2. 在「下载 → 下载器设置」中添加 qBittorrent 或 Transmission，并检查连通性。
3. 在「站点 → 站点列表」中添加站点认证：Cookie 站点用 [PT Tools Helper](tools/browser-extension/README.md) 同步（会自动启用站点），API Key 和 Passkey 站点按[获取 Cookie 与 API Key](https://firlab.app/pt-tools/guide/get-cookie-apikey) 填写，并在站点详情打开「启用站点」、点「保存配置」。
4. 在「下载 → 刷流任务」点「新建任务」，填任务名称，选站点和下载器，至少设一条删种规则（新任务默认只删免费到期时尚未下完的种子），勾上「保存后开启」，点「创建」。刷流任务不需要 RSS 链接，也不用启动「RSS 任务」。开启前请确认站点规则允许刷流。
5. 想按 RSS 下载时（追特定资源，或者用 RSS 刷流），再在站点的「RSS 订阅」分页中添加订阅，点底部状态栏的「RSS 任务」启动，并在同一个面板里打开「程序启动时自动运行」。没有关联过滤规则时只下载免费种子。
6. 备份 `secret.key`，并确认数据目录已有外部备份。

逐步说明见文档站的[快速开始](https://firlab.app/pt-tools/guide/quick-start)，那里还写了追剧、手机 App 与 AI 助手的第一步。

## 用法

- **Web 界面**：站点、刷流任务、RSS、过滤规则、下载器、媒体库、自动清理和通知都在 Web 界面里配置；手机浏览器里同样的页面以卡片显示。
- **ChatOps**：QQ、Telegram、飞书应用机器人、企业微信自建应用和企业微信智能机器人支持 `/help`、`/status`、`/version`、`/tasks`、`/sites`、`/torrents`、`/pause`、`/resume`、`/delete`、`/signin`、`/addrss`、`/delrss`，分享率保护的 `/guard`，订阅与追剧的 `/sub`、`/follow`、`/subs`、`/runs`、`/today`、`/unlock`，AI 助手的 `/newchat`，以及 `/bind` 和 `/unbind`。通道的两栏名单决定谁能与机器人对话；名单里的账号可以用绑定码绑定，也可以在「ChatOps 绑定」页直接绑定，扫码一键创建飞书应用机器人时扫码的人会被直接绑定。完成绑定的账号都能执行管理命令，所以绑定码只发给信任的人。见 [ChatOps 快速开始](https://firlab.app/pt-tools/guide/chatops-quickstart)。
- **命令行**：`pt-tools web` 启动服务，`pt-tools db backup`、`pt-tools db restore` 备份与恢复数据，`pt-tools secret` 导出、导入加密密钥，`pt-tools clean` 预览并清理已轮转的日志、暂存种子和旧备份，`pt-tools mcp` 把 MCP 工具接给只支持 stdio 的客户端，`pt-tools relay serve` 自己运行远程访问的 relay，见[命令行](https://firlab.app/pt-tools/reference/cli)。

## 文档

文档站 **[firlab.app/pt-tools](https://firlab.app/pt-tools/)**（中文，[English](https://firlab.app/pt-tools/en/)）的内容来自本仓库的 `docs/` 目录，在 GitHub 上也可以从[文档中心](docs/README.md)按主题浏览。

| 文档                                                                          | 内容                                              |
| ----------------------------------------------------------------------------- | ------------------------------------------------- |
| [pt-tools 是什么](https://firlab.app/pt-tools/guide/what-is-pt-tools)         | 工作方式与界面各页的用途                          |
| [1.0 新功能](https://firlab.app/pt-tools/guide/whats-new-1.0)                 | 1.0 加入的功能与重要修复                          |
| [安装](https://firlab.app/pt-tools/guide/install)                             | Docker、NAS、二进制、systemd 与首次登录           |
| [配置说明](https://firlab.app/pt-tools/configuration)                         | 环境变量、代理、下载器、持久化与日志              |
| [刷流任务](https://firlab.app/pt-tools/guide/brush)                           | 不需要 RSS 的刷流：入场条件、限额与删种           |
| [RSS 订阅](https://firlab.app/pt-tools/guide/rss-subscription)                | 订阅、下载器选择、免费结束策略                    |
| [过滤规则与追剧](https://firlab.app/pt-tools/guide/filter-rules-tv-series)    | 关键词、通配符与正则规则                          |
| [自动删种与磁盘保护](https://firlab.app/pt-tools/guide/auto-cleanup)          | 清理条件、H&R 保护与剩余空间检查                  |
| [分享率保护](https://firlab.app/pt-tools/guide/ratio-guard)                   | 计费下载异常时停止新增下载与恢复                  |
| [登录状态与密钥备份](https://firlab.app/pt-tools/guide/site-login-monitoring) | 登录探测、封号提醒、每日签到与密钥备份            |
| [ChatOps](https://firlab.app/pt-tools/guide/chatops-quickstart)               | QQ、Telegram、飞书、企业微信、绑定与 RSS 上新通知 |
| [升级与备份](https://firlab.app/pt-tools/guide/upgrade)                       | 各安装方式的升级、备份与恢复                      |
| [数据与安全](https://firlab.app/pt-tools/reference/security)                  | 数据位置、加密范围、外连与部署建议                |
| [支持站点](https://firlab.app/pt-tools/sites)                                 | 79 个内置站点及认证方式                           |
| [请求新增站点](https://firlab.app/pt-tools/guide/request-new-site)            | 用扩展采集并脱敏提交站点数据                      |
| [常见问题](https://firlab.app/pt-tools/faq)                                   | 认证、RSS、下载器与数据库排障                     |

每个版本的功能、修复和升级说明见 [Releases](https://github.com/sunerpy/pt-tools/releases) 与 [CHANGELOG](CHANGELOG.md)。

## 开发

仓库固定使用 Go `1.26.12`、Node.js `25.2.0` 和 pnpm `10.25.0`。克隆后运行完整的本地门禁：

```bash
make check
```

常用目标：

```bash
make fmt             # Go 与前端格式化
make lint            # Go、前端 lint 与类型检查
make test            # 前端构建与单测，Go race 测试
make docs-check      # 仓库内 Markdown 的相对链接与锚点
make build-local     # 构建前端和当前平台的二进制
make build-extension # 校验站点并打包浏览器扩展
```

贡献前请阅读[开发指南](docs/development.md)和仓库根目录的 `AGENTS.md`。提交与 PR 标题遵循 Conventional Commits；新增站点只在 `site/v2/definitions/` 添加定义，并补齐 fixture 测试。文档站的写作约定与上线流程见 [docs/README.md](docs/README.md)。

## 社区

- [GitHub Issues](https://github.com/sunerpy/pt-tools/issues)
- [GitHub Discussions](https://github.com/sunerpy/pt-tools/discussions)
- [Telegram](https://t.me/+7YK2kmWIX0s1Nzdl)
- QQ 群：`274984594`
- 微信公众号：六月水蓝，微信扫描下方二维码关注

<img src="docs/public/community/wechat-official-account.jpg" alt="微信公众号「六月水蓝」的二维码" width="160">

## 许可证

[MIT License](LICENSE)

---

**免责声明**：本工具仅供学习和研究使用。请遵守各 PT 站点的规则，并自行评估自动化访问的风险。
