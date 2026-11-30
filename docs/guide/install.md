# 安装

本页介绍用 Docker、Linux 二进制和 Windows 二进制安装 pt-tools 的步骤，以及首次登录和数据目录的说明。

| 方式           | 适用系统                  | 说明                                                                     |
| -------------- | ------------------------- | ------------------------------------------------------------------------ |
| Docker Compose | 任何能运行 Docker 的系统  | 推荐。升级只需要拉取新镜像                                               |
| `docker run`   | 同上                      | 单条命令，适合临时试用                                                   |
| Linux 二进制   | Linux amd64、arm64        | 安装脚本会校验 SHA-256；可以注册为 systemd 服务                          |
| Windows 二进制 | Windows amd64、arm64      | PowerShell 安装脚本或手动解压                                            |
| NAS            | 1Panel、Unraid、飞牛 fnOS | 用 `deploy/` 里的应用定义安装；飞牛 fnOS 也可以装 Release 里的飞牛应用包 |

不提供 macOS 二进制，macOS 请使用 Docker。

## Docker Compose（推荐）

把下面的内容保存为 `compose.yml`：

```yaml
services:
  pt-tools:
    image: sunerpy/pt-tools:latest
    container_name: pt-tools
    environment:
      PT_HOST: "0.0.0.0"
      PT_PORT: "8080"
      TZ: "Asia/Shanghai"
      PUID: "1000"
      PGID: "1000"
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

然后启动：

```bash
docker compose up -d
```

> [!IMPORTANT]
> 必须持久化 `/app/.pt-tools`。这个目录包含数据库、配置和用于加密站点凭证的 `secret.key`；删除或丢失密钥后，已保存的 Cookie 无法恢复。

`logging` 一节限制容器标准输出日志的大小。不设置时，长时间运行会让 Docker 的日志文件持续增长，NAS 用户尤其需要注意，详见[配置说明](../configuration.md)。

镜像同时发布在 Docker Hub（`sunerpy/pt-tools`）和 GHCR（`ghcr.io/sunerpy/pt-tools`，附带构建证明），两者内容相同。国内拉取 Docker Hub 较慢时，可以在 Docker 的 `daemon.json` 里配置 `registry-mirrors`（镜像加速地址），镜像名不用改。

## docker run

```bash
docker run -d \
  --name pt-tools \
  -p 8080:8080 \
  -v ~/pt-data:/app/.pt-tools \
  -e TZ=Asia/Shanghai \
  sunerpy/pt-tools:latest
```

### 常用环境变量

| 变量             | 说明                                    | 默认值          |
| ---------------- | --------------------------------------- | --------------- |
| `PT_HOST`        | 监听地址                                | `0.0.0.0`       |
| `PT_PORT`        | 监听端口                                | `8080`          |
| `TZ`             | 时区                                    | `Asia/Shanghai` |
| `PUID`、`PGID`   | 容器内运行程序的用户 ID 和组 ID         | `1000`          |
| `PT_ADMIN_USER`  | 初始管理员用户名                        | `admin`         |
| `PT_ADMIN_PASS`  | 初始管理员密码                          | `adminadmin`    |
| `PT_ADMIN_RESET` | 设为 `1` 时按上面两个变量重置管理员密码 | 未设置          |
| `HTTP_PROXY` 等  | 代理，见[配置说明](../configuration.md) | 未设置          |

## NAS

仓库的 `deploy/` 目录里有 1Panel、Unraid 和飞牛 fnOS 的 Docker 应用定义，下面是不经应用商店、直接用这些文件安装的方法。这些定义都把数据目录映射到容器的 `/app/.pt-tools`，升级、重装时保留这个目录并备份其中的 `secret.key`。飞牛 fnOS 还可以装不用 Docker 的飞牛应用，见下文。

容器以 `PUID`、`PGID` 指定的用户运行，启动时把 `/app` 下的文件交给这个用户。NAS 上常用的组 ID 100 在镜像里已经存在（`users` 组），直接沿用。这需要 1.0.0 或更新的镜像：0.48.0 及更早的版本在 `PGID` 是镜像里已有的组时启动失败（日志里是 `addgroup: gid in use`）。

### 1Panel

把 `deploy/1panel/pt-tools` 整个目录复制到服务器的 `/opt/1panel/resource/apps/local/pt-tools`，在 1Panel 的应用商店里刷新本地应用列表，找到 pt-tools 安装，填写网页端口和时区。数据在应用目录下的 `data/` 里。

### Unraid

把 `deploy/unraid/pt-tools.xml` 下载到 U 盘的 `/boot/config/plugins/dockerMan/templates-user/my-pt-tools.xml`，在 Docker 页面点 **Add Container**，从 Template 下拉框里选 pt-tools。模板默认 `PUID=99`、`PGID=100`（Unraid 的 nobody 与 users），数据目录是 `/mnt/user/appdata/pt-tools`。

### 飞牛 fnOS

飞牛上有两种装法：飞牛应用（不用 Docker）和 Docker Compose，任选一种。

#### 飞牛应用

从 1.2.0 起，每个 [Release](https://github.com/sunerpy/pt-tools/releases/latest) 都附带飞牛应用包：x86 设备下载 `pt-tools-fnos-x86.fpk`，ARM 设备下载 `pt-tools-fnos-arm.fpk`（ARM 包没有在真机上验证过）。

1. 打开「应用中心」，点左下角的「手动安装」，选存储空间，再点「从电脑上传」，选下载的 fpk。
2. 包没有飞牛的签名，会弹出「未经验证应用的安全提示」，点「同意」继续。
3. 安装向导里是几条提示，点「下一步」装好。桌面上会出现 pt-tools 的图标，点开就是网页 `http://<NAS 地址>:8080`。
4. 到「系统设置 → 应用 → pt-tools → 可访问的文件」，点「添加」，选下载目录和媒体库所在的文件夹（例如 `video`），权限选「读写」。pt-tools 以自己的应用账号运行，不授权就读写不了这些文件夹，整理入库会失败。

飞牛应用看到的是 NAS 上的真实路径（例如 `/vol1/1000/video/downloads`），不用挂载目录。qBittorrent 也是这台飞牛上的飞牛应用时，两边看到的路径相同，不用加路径映射；想用媒体库的「检查」试一下硬链接，可以在「媒体 → 媒体库」的「路径映射」里加一条两边相同的映射。qBittorrent 跑在 Docker 里时，它给出的是容器里的路径，要在「路径映射」里按它的挂载加一条：例如挂载是 `/vol1/1000/video/downloads:/downloads`，「下载器里的路径」填 `/downloads`，「pt-tools 里的路径」填 `/vol1/1000/video/downloads`。

- 网页固定用 8080 端口。8080 被占用时（例如 Docker 里也跑着 pt-tools，或者 qBittorrent 用了 8080），应用中心提示「无法启用 pt-tools：端口被占用」：先停掉占用的程序；要换端口，就用下面的 Docker 方式。
- 数据在应用自己的目录里，位于安装时选的存储空间（例如 `/vol1/@appdata/pt-tools/.pt-tools`）。备份在「全局设置 → 备份」里下载，默认带上 `secret.key`。
- 卸载时选「保留数据」，以后重新安装数据都在；选「清除所有数据」会删掉数据库和 `secret.key`。
- 从 Docker 版换过来：在 Docker 版的「全局设置 → 备份」里点「立即备份」并下载，停掉 Docker 版的容器，在飞牛应用的「备份与恢复」里点「上传备份恢复」，再到应用中心停用、启用一次 pt-tools，数据就换过来了。备份里的路径和地址是 Docker 版的，恢复以后要改：媒体库目录、路径映射、目录监控、媒体服务器的路径映射和自定义的备份目录改成 NAS 上的真实路径，不再需要的路径映射删掉；用容器名填的下载器地址改成 NAS 的地址。改完在[系统体检](home-and-health.md#系统体检)里看一遍。

升级见[升级与备份](upgrade.md#飞牛应用)。

#### Docker Compose

在 fnOS 的 Docker 应用里新建一个 Compose 项目，内容用[上面的 Compose 文件](#docker-compose推荐)，把 `./data` 换成共享文件夹里的一个目录（例如 `/vol1/1000/docker/pt-tools`），再按这个目录所属用户设置 `PUID`、`PGID`（用 `ls -n` 查看）。`deploy/fnos/apps` 是提交给第三方应用中心 fnos-apps 的 Docker 版打包配置，上面的飞牛应用包在 `deploy/fnos/native`。

## Linux 二进制

### 用安装脚本

```bash
curl -fsSL https://raw.githubusercontent.com/sunerpy/pt-tools/main/scripts/install.sh | sh
```

脚本会下载最新版本的压缩包和同一版本的 `checksums.txt`，SHA-256 不一致时拒绝安装。默认装到 `~/.local/bin`，可以用环境变量调整：

- `TOOL_VERSION`：安装指定版本，例如 `TOOL_VERSION=v1.0.0`。
- `TOOL_INSTALL_DIR`：安装目录。

每个版本的发布说明里都有固定到该版本的安装命令，可以直接复制使用。

### 手动下载

从[发布页面](https://github.com/sunerpy/pt-tools/releases)下载对应架构的压缩包和 `checksums.txt`，先校验再解压：

```bash
sha256sum -c checksums.txt --ignore-missing
tar -xzf pt-tools-linux-amd64.tar.gz
chmod +x pt-tools
./pt-tools web --host 0.0.0.0 --port 8080
```

如果需要确认压缩包由本项目的发布流水线构建，可以用 GitHub CLI 校验构建证明：

```bash
gh attestation verify pt-tools-linux-amd64.tar.gz --repo sunerpy/pt-tools \
  --signer-workflow sunerpy/pt-tools/.github/workflows/release.yml \
  --deny-self-hosted-runners
```

### 注册为 systemd 服务

创建 `/etc/systemd/system/pt-tools.service`，把 `User` 和路径换成你自己的：

```ini
[Unit]
Description=pt-tools
After=network.target

[Service]
Type=simple
User=your_username
WorkingDirectory=/home/your_username
ExecStart=/usr/local/bin/pt-tools web --host 0.0.0.0 --port 8080
Restart=on-failure
RestartSec=10

[Install]
WantedBy=multi-user.target
```

```bash
sudo systemctl daemon-reload
sudo systemctl enable --now pt-tools
sudo journalctl -u pt-tools -f
```

数据保存在运行用户的 `~/.pt-tools` 目录下。

## Windows 二进制

在 PowerShell 中运行：

```powershell
irm https://raw.githubusercontent.com/sunerpy/pt-tools/main/scripts/install.ps1 | iex
```

需要安装指定版本时，先设置 `$env:TOOL_VERSION = "v1.0.0"` 再运行。也可以从[发布页面](https://github.com/sunerpy/pt-tools/releases)下载 `pt-tools-windows-amd64.exe.zip`，解压后运行：

```powershell
.\pt-tools.exe web --host 0.0.0.0 --port 8080
```

数据保存在用户目录下的 `.pt-tools` 文件夹中。

## 首次登录

打开 `http://服务器地址:8080`，使用初始账号登录：用户名 `admin`，密码 `adminadmin`。如果启动时设置了 `PT_ADMIN_USER` 和 `PT_ADMIN_PASS`，以这两个变量为准。

登录后请立即在「修改密码」中更换密码。忘记密码时，按[配置说明](../configuration.md)中「重置管理员密码」一节操作。

> [!WARNING]
> 不要把 pt-tools 直接暴露在公网上。需要远程访问时，请放在启用 HTTPS 的反向代理之后，或者通过 VPN 访问。

## 数据目录

所有方式的数据目录结构相同：

```text
.pt-tools/
├── secret.key     # 凭证加密密钥，必须与数据库一起备份
├── torrents.db    # SQLite 数据库：配置、任务记录和用户数据缓存
├── downloads/     # 暂存的 .torrent 文件
├── backups/       # 自动生成的历史配置备份
└── logs/          # 轮转日志
```

备份和恢复的方法见[升级与备份](upgrade.md)。

## 下一步

安装完成后，按[快速开始](quick-start.md)添加下载器和站点，再新建第一个刷流任务（不用配置 RSS）；要按 RSS 订阅下载时，那一页也写了怎么添加订阅。
