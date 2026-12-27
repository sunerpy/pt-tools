# 获取站点认证信息指南

本文档详细介绍了如何获取 PT 站点的认证信息（Cookie、API Key 或 Passkey），这是使用 pt-tools 的前提条件。

## 认证方式概述

pt-tools 支持三种站点认证方式：

| 认证方式    | 适用站点                                               | 特点                                                        | 推荐配置方式          |
| ----------- | ------------------------------------------------------ | ----------------------------------------------------------- | --------------------- |
| **Cookie**  | HDSky, SpringSunday, NovaHD                            | 传统方式，需定期更新                                        | ✅ 浏览器扩展自动同步 |
| **API Key** | M-Team、ColaPT、UHDDolby（RSS key）、PigGo（存取令牌） | M-Team 与 PigGo 长期有效；UHDDolby 的 RSS key 30–180 天到期 | 手动配置              |
| **Passkey** | Rousi Pro（填个人 API Key）                            | 长期有效                                                    | 手动配置              |

**Cookie 鉴权站点强烈推荐使用浏览器扩展**，可省去手动复制粘贴的繁琐操作，并在 Cookie 过期时自动更新。

---

## 方式一：使用浏览器扩展自动同步（推荐）

**PT Tools Helper** 浏览器扩展可在你登录 PT 站点后，一键将 Cookie 同步到 pt-tools，**无需打开开发者工具、无需手动复制粘贴**。

### 安装扩展

**Edge：从 Edge 扩展商店安装（推荐，支持自动更新，但每次发版约有 1 周的微软审核延迟）**

在 Microsoft Edge 中前往 [Edge Add-ons 商店](https://microsoftedge.microsoft.com/addons/detail/pt-tools-helper/pgicnjkmgenmjfhlclodbpbedjmojbea)，搜索 "PT Tools Helper" 直接安装。这个商店只面向 Edge，Chrome 无法从这里安装。

**Chrome 或 Edge：手动安装（不自动更新，需手动更新）**

Firefox 只能临时载入，步骤见[浏览器扩展](browser-extension.md)。

1. 从 [GitHub Releases](https://github.com/sunerpy/pt-tools/releases) 下载最新的 `pt-tools-helper.zip`
2. 解压到一个固定目录（不要解压后删除，浏览器需要持续读取）
3. 打开浏览器扩展管理页面：
   - Chrome → `chrome://extensions`
   - Edge → `edge://extensions`
4. 开启右上角「**开发者模式**」
5. 点击「**加载已解压的扩展程序**」，选择解压后的目录
6. 扩展图标出现在浏览器工具栏（与 pt-tools 相同的图标：深色圆角方块上一枚白色种子，种子里镂空出字母 p）
7. 首次点击扩展图标，点击「**🔓 授权并启用**」授予所需权限

### 连接到 pt-tools

扩展需要知道 pt-tools 的地址才能同步 Cookie：

1. 点击浏览器工具栏的扩展图标
2. 在底部「**全局设置**」区域填写：
   - **pt-tools 地址**：你的 pt-tools 服务地址（如 `http://localhost:8080` 或 `http://192.168.1.100:8080`）
   - **用户名**（可选）：pt-tools 登录用户名
   - **密码**（可选）：pt-tools 登录密码
3. 点击「**🔗 连接测试**」确认连接成功
4. 连接成功后会显示「pt-tools 连接成功，设置已保存」

> 如果 pt-tools 运行在其他机器或 Docker 中，请确保填写的地址从当前浏览器可以访问。

### 同步单个站点 Cookie

1. 在浏览器中**正常登录** PT 站点（如 HDSky）
2. 点击扩展图标 → 会显示「**✅ HDSky (NexusPHP)**」
3. 确认 Cookie 状态显示「**有效**」
4. 点击「**🔄 同步 Cookie 到 pt-tools**」
5. 同步成功后显示确认消息

同步完成后，pt-tools 中该站点的 Cookie 配置会自动更新，无需在 pt-tools Web 界面手动填写。

### 批量同步所有站点 Cookie

如果你登录了多个 PT 站点，可以一次性同步所有站点的 Cookie：

1. 点击扩展图标，主页面就是「**我的站点**」：浏览器里有 Cookie、或者 pt-tools 里启用了的站点都在这里（其余内置站点点「显示全部」才列出来）
2. 每个站点显示 Cookie 状态（有效 / 即将过期 / 已过期 / 缺失）和 pt-tools 里的保号状态
3. 点列表上方的「**同步全部**」，同步所有 Cookie 有效的站点；只同步一个就点那一行的「同步」

> **注意**：使用 API Key 或 Passkey 的站点（如 M-Team、Rousi Pro）没有「同步」，这些站点需要在 pt-tools 中手动配置认证信息。

### 开启自动同步

开启自动同步后，当你在浏览器中访问 PT 站点时，Cookie 变更会自动推送到 pt-tools：

1. 访问一个 PT 站点
2. 点击扩展图标
3. 打开「**自动同步 Cookie**」开关

开启后，每次 Cookie 更新（如重新登录、Cookie 刷新）都会自动同步到 pt-tools，同一站点两次同步至少间隔 30 秒，结果会以浏览器通知提示。

---

## 方式二：手动获取认证信息

如果你不想安装浏览器扩展，或需要配置 API Key / Passkey 类型的站点，可以参考以下手动方法。

### Cookie 认证

#### 什么是 Cookie

Cookie 是网站存储在浏览器中的小段数据，用于维持用户的登录状态。PT 站点通过 Cookie 来识别已登录的用户身份。

**适用站点**：HDSky, SpringSunday, NovaHD 等基于 NexusPHP 架构的站点。

### Chrome / Edge 浏览器手动获取方法

**步骤 1：登录站点**

首先确保你已经登录目标 PT 站点，并且可以正常浏览页面。

**步骤 2：打开开发者工具**

使用以下任一方式打开开发者工具：

- 按键盘快捷键 `F12`
- 按 `Ctrl + Shift + I` (Windows/Linux) 或 `Cmd + Option + I` (Mac)
- 右键页面空白处，选择「检查」或「Inspect」

**步骤 3：切换到网络标签**

在开发者工具中，点击顶部的「Network」或「网络」标签。

**步骤 4：刷新页面**

按 `F5` 或点击浏览器刷新按钮，让开发者工具捕获网络请求。

**步骤 5：选择请求并复制 Cookie**

1. 在请求列表中，点击第一个请求（通常是页面本身）
2. 在右侧面板中，找到「Headers」或「标头」选项卡
3. 向下滚动找到「Request Headers」或「请求标头」
4. 找到 `Cookie` 字段
5. 复制整个 Cookie 值（通常很长，包含多个键值对）

**Cookie 示例格式**：

```
c_secure_uid=xxxxx; c_secure_pass=xxxxx; c_secure_ssl=xxxxx; c_secure_tracker_ssl=xxxxx
```

### Firefox 浏览器手动获取方法

**步骤 1-2**：与 Chrome 相同，登录站点后按 `F12` 打开开发者工具。

**步骤 3**：点击「网络」或「Network」标签。

**步骤 4**：刷新页面。

**步骤 5**：

1. 点击任意请求
2. 在右侧「消息头」中找到「请求头」
3. 复制 `Cookie` 字段的完整值

### Cookie 常见问题

**Q: Cookie 多久会失效？**

A: 大多数 PT 站点的 Cookie 有效期为 1-4 周不等。使用浏览器扩展并开启自动同步后，Cookie 更新会自动推送到 pt-tools，无需手动处理。

**Q: 如何延长 Cookie 有效期？**

A: 定期访问站点可以刷新 Cookie 有效期。部分站点的「记住我」选项可以延长有效期。配合扩展的自动同步功能，访问站点时 Cookie 会自动更新到 pt-tools。

**Q: Cookie 失效后怎么办？**

A:

- 使用扩展：重新登录站点，扩展自动检测并同步新 Cookie
- 手动方式：重新从浏览器获取新的 Cookie，在 pt-tools 中更新配置

**Q: 复制 Cookie 时需要注意什么？**

A:

- 确保复制完整的 Cookie 字符串，不要遗漏
- 不要包含 `Cookie:` 前缀，只复制值部分
- 避免复制时引入额外的空格或换行符

## API Key 认证

### 什么是 API Key

API Key 是站点为用户生成的专用访问令牌，相比 Cookie 具有以下优势：

- **长期有效**：不会像 Cookie 那样频繁过期
- **可随时撤销**：发现泄露后可以立即重新生成

**适用站点**：M-Team、ColaPT、UHDDolby（RSS key）、PigGo（存取令牌）

### M-Team API Key 获取方法

**步骤 1：登录 M-Team**

使用浏览器登录 M-Team 站点。

**步骤 2：进入安全设置**

1. 点击右上角用户头像或用户名
2. 选择「控制面板」或「Settings」
3. 在左侧菜单找到「实验室」
4. 点击「存取令牌」

**步骤 3：生成 API Key**

1. 如果没有现成的 API Key，点击「生成新令牌」或「Create Token」
2. 为令牌设置一个名称（如 `pt-tools`），方便识别用途
3. 点击确认生成

**步骤 4：复制 API Key**

生成后，API Key 只会显示一次。请立即复制并妥善保存。

**API Key 示例格式**：

```
xxxxxxxx-xxxx-xxxx-xxxx-xxxxxxxxxxxx
```

### ColaPT

在「API Key / RSS Key」填自己的 ColaPT API Key。ColaPT 的 Cookie 只能手动配置，浏览器扩展和 CookieCloud 不会为它同步 Cookie。只填 Key 时走 mTorrent 兼容接口。[issue #1066](https://github.com/sunerpy/pt-tools/issues/1066) 反馈，勾选 read 和 download 仍可能返回 `403 api_key_scope_denied`，遇到时请向站点确认权限。

只需要搜索和查看统计时，可先在浏览器登录，再在「Cookie（可选）」填入 `reelcore_session` 这一项。保存时会检查它是否唯一且非空，只加密保存这一项。设置里仍要填写 API Key。此模式只发送会话凭据，不会代你登录或在失败后改用另一套凭据。Cookie 留空保存会保留已有会话。要切回兼容接口，点击「清除 Cookie 并切回兼容接口」并确认。这会立即清除 pt-tools 保存的这组 Cookie，其他设置不变。

### Rousi Pro 个人 API Key 获取方法

Rousi Pro 在 pt-tools 里是 Passkey 认证，但这一栏要填站点的个人 API Key，不是 Tracker Passkey：

1. 用浏览器登录 Rousi Pro，打开「账户 → API Key」（`https://rousi.pro/account/api-key`）。
2. 授予权限：「读取账户资料」「读取与搜索种子」「下载种子」；要自动签到再勾选「执行签到」。
3. 点「创建 API Key」，原文只显示这一次，复制下来。
4. 填到 pt-tools 站点详情里 Rousi Pro 的 Passkey 一栏。

每个账户只有一把个人 API Key，MoviePilot 等别的工具共用它。轮换会让所有工具里的旧 Key 立即失效，要在 pt-tools 里换成新 Key；已有的 Key 改权限，要轮换以后才生效。

### UHDDolby RSS key 获取方法

UHDDolby（高清杜比，现在的域名是 `www.uhddolby.com`）的搜索、下载和用户数据走站点的 API，API Key 就是 RSS 页给的 RSSKEY：

1. 用浏览器登录 UHDDolby，打开「控制面板 → RSS 订阅」（`https://www.uhddolby.com/getrss.php`）。
2. 选好「RSS链接有效期」（默认 90 天，最长 180 天），生成 RSS 链接。
3. 复制页面给出的 RSSKEY，填到 pt-tools 站点详情里 UHDDolby 的「API Key / RSS Key」一栏。

- RSS 链接到期后 RSSKEY 跟着失效，pt-tools 的搜索、下载会报「API Key（RSS key）不对或已过期」，到期前在 RSS 页生成新的换上。
- Cookie 可选，用于时魔、签到，以及辅种、转种这类只知道种子编号的下载：站点 API 给的下载地址只在搜索结果里，只知道编号时 pt-tools 用 Cookie 下载（和在网页上点「下载」一样）。没填 Cookie 时没有时魔和签到，按编号只能下载最近搜索结果里的种子，辅种的老种子下载不了；其余照常。浏览器扩展同步来的就是这份 Cookie。
- 站点强制两步验证。Cookie 第一次在 pt-tools 所在的网络上用时，站点可能先要输两步验证码，这时时魔、签到和按编号的下载会失败、原因里写明；搜索、用户数据和从搜索结果、RSS 下载种子走 API，不受影响。
- 站点的 API 每小时最多 50 次请求，超了要等 4 小时，pt-tools 已按这个限速；每小时最多下载 60 个种子（VIP 100 个），超了会被暂时拉黑 4 小时。

### PigGo 存取令牌获取方法

猪猪（PigGo）2026-11 换了站点自己写的程序，pt-tools 用站点「实验室接口」的存取令牌访问，原来的 Cookie 用不了：

1. 用浏览器登录猪猪，打开「个人中心 → 安全设定」（`https://piggo.me/usercp?tab=security`）。
2. 在「存取令牌」一行点「建立存取令牌」。
3. 复制令牌（32 位小写十六进制），填到 pt-tools 站点详情里 PigGo 的 API Key 一栏，保存后启用站点。

- 令牌不会过期，泄漏等同账号密码，不用时在同一页删除。站点关了存取令牌时，pt-tools 报「猪猪不认这个存取令牌」。
- 同一页的「在线调试」打开站点的接口文档（`https://piggo.me/lab-api`），可以先在那里试一下令牌能不能用。
- 站点有必读公告未读时接口一律拒绝，到网页上读完公告即可。
- 实验室接口不返回种子的优惠、H&R 与价格（2026-11-30 实测），pt-tools 把猪猪的种子都当普通种；升级以后原来的 RSS 订阅地址也要换成网页「订阅管理」页新建的，见[支持站点](../sites.md)里猪猪的说明。

### API Key 安全注意事项

1. **不要分享 API Key**：API Key 等同于你的账户密码
2. **及时撤销泄露的 Key**：如果怀疑 API Key 已泄露，立即在站点后台撤销并重新生成
3. **定期轮换**：建议每隔几个月更换一次 API Key
4. **不要提交到代码仓库**：使用环境变量或独立的配置文件存储

## 在 pt-tools 中配置认证信息

### 方式 A：通过浏览器扩展自动配置（Cookie 站点推荐）

使用浏览器扩展同步 Cookie 后，pt-tools 中对应站点的认证信息会**自动更新**，无需在 Web 界面手动操作。只需确保：

1. 扩展已连接到 pt-tools（参见上方[连接到 pt-tools](#连接到-pt-tools)）
2. 在扩展中点击「同步 Cookie」或已开启自动同步
3. pt-tools 站点列表中该站点已启用

### 方式 B：通过 Web 界面手动配置

1. 登录 pt-tools Web 管理界面
2. 打开 站点 → 站点列表，点击目标站点所在行的「站点配置与 RSS 订阅」按钮
3. 在「概览」标签打开「启用站点」
4. 切换到「凭据」标签，填入 Cookie、API Key 或 Passkey
5. 点击页头的「保存配置」

> [!NOTE]
> 已保存的 Cookie 出于安全原因不会回显，留空保存会保留原来的值。API Key 和 Passkey 会回显当前值，不能清空保存；要更换时直接填入新值。

### 配置验证

保存后，站点列表的「状态」列显示站点当前的情况：

| 状态       | 说明                                                                |
| ---------- | ------------------------------------------------------------------- |
| **正常**   | 站点可用，最近一次登录探测成功                                      |
| **未探测** | 尚无探测结果：从未探测过，或探测对这个站点不适用                    |
| **异常**   | 站点不可用，或最近一次登录探测失败                                  |
| **不支持** | pt-tools 没有这个站点的内置定义，探测不了登录状态，也取不到用户信息 |
| **已禁用** | 站点未启用                                                          |

站点定义标为暂不可用的站点会被自动停用。已保存的 Cookie、API Key 和其他配置都会保留，站点恢复可用后重新启用即可。

点击行内的「立即探测」可以马上检查一次登录状态，见 [站点登录状态与密钥备份](site-login-monitoring.md)。

## 认证方式对比

| 特性     | Cookie（扩展同步）  | Cookie（手动）       | API Key                         |
| -------- | ------------------- | -------------------- | ------------------------------- |
| 获取难度 | ⭐ 极低（一键同步） | 较复杂（开发者工具） | 简单（站点后台生成）            |
| 有效期   | 自动续期            | 1-4 周               | 长期有效                        |
| 配置方式 | 扩展自动推送        | 手动粘贴             | 手动粘贴                        |
| 安全性   | 一般                | 一般                 | 较高                            |
| 适用站点 | NexusPHP 架构       | NexusPHP 架构        | M-Team、ColaPT、UHDDolby、PigGo |

## 常见问题排查

### 1. 认证失败

**可能原因**：

- Cookie/API Key 已过期或失效
- 复制时遗漏了部分内容
- 站点账号状态异常（如被封禁）

**解决方法**：

1. 重新登录站点，确认账号正常
2. 重新获取 Cookie 或 API Key
3. 确保复制完整，无多余空格

### 2. 连接超时

**可能原因**：

- 网络问题
- 站点维护或宕机
- 被防火墙拦截

**解决方法**：

1. 检查网络连接
2. 尝试用浏览器访问站点
3. 检查是否需要代理访问

### 3. Cookie 频繁失效

**推荐方案**：安装浏览器扩展并开启自动同步，Cookie 更新时自动推送到 pt-tools。

**手动处理时常见原因**：

- 站点安全策略较严格
- 长时间未访问站点
- 在其他设备登录导致被踢出

**解决方法**：

1. 定期访问站点保持活跃
2. 登录时勾选「记住我」选项
3. 避免同时在多设备登录

### 4. API Key 无法使用

**可能原因**：

- Key 已被撤销
- 权限不足
- 站点 API 服务异常

**解决方法**：

1. 检查站点后台，确认 Key 状态
2. 尝试重新生成新的 Key
3. 确认站点支持 API 访问

---

配置好认证信息后，下一步可以新建[刷流任务](./brush.md)（不需要 RSS 链接）；要按 RSS 订阅下载时，见 [RSS 订阅配置指南](./rss-subscription.md)。
