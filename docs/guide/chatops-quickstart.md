# ChatOps 快速开始

pt-tools 内置了一套 ChatOps 层，让你可以通过 **QQ**、**Telegram**、**飞书**或**企业微信**的私聊随时查看下载状态、控制任务、接收事件通知，不需要打开浏览器。

---

## 简介

在常用的聊天软件里给机器人发一条命令，机器人就会调用 pt-tools 内部服务并回复结果。可以用私聊，也可以在支持群聊的通道里 @ 机器人。

功能亮点：

- **内置命令**覆盖状态查询、种子控制、任务管理和站点签到
- **绑定后才能使用**，只有完成绑定的账号（用绑定码，在「ChatOps 绑定」页直接绑定，或扫码一键创建飞书应用机器人时的扫码人）才能执行命令；QQ、Telegram、飞书应用机器人、企业微信自建应用和企业微信智能机器人通道还会先按通道里的名单过滤发送者
- **绑定码机制**，8 字符一次性码，默认 5 分钟有效（可选 1 小时到永久），通过 Web UI 生成再发给需要绑定的用户
- **操作审计**，每条命令的执行结果、延迟、触发用户全部记录到 `action_audit` 表
- **AES-GCM 加密落库**，Bot Token / Access Token 等凭证加密存储，截图不泄漏明文
- **出站推送**，除命令回复外，还能把系统事件（种子推送成功、磁盘告警等）主动推送到 IM

---

## 支持的通道

| 通道                        | 协议                          | 入站命令 | 出站推送 | 推荐场景                                                                                                                                   |
| --------------------------- | ----------------------------- | :------: | :------: | ------------------------------------------------------------------------------------------------------------------------------------------ |
| **QQ OneBot**               | OneBot v11 反向 WebSocket     |    ✅    |    ✅    | 国内用户、日常 QQ 就是主要 IM                                                                                                              |
| **Telegram**                | Bot API 长轮询                |    ✅    |    ✅    | 海外用户、需要对接外网通知                                                                                                                 |
| **飞书应用机器人**          | 长连接（官方 SDK）            |    ✅    |    ✅    | 用飞书；可以扫码一键创建，见[飞书应用机器人](chatops-feishu.md)                                                                            |
| **企业微信自建应用**        | 服务端 API + 接收消息回调     |    ✅    |    ✅    | 用企业微信；收命令要把回调地址经反向代理放到公网，见[企业微信自建应用](notify-channels.md#企业微信自建应用)                                |
| **企业微信智能机器人**      | 长连接（WebSocket）           |    ✅    |    ✅    | 用企业微信、没有公网地址或固定出口 IP；通知只能推送到给机器人发过消息的会话，见[企业微信智能机器人](notify-channels.md#企业微信智能机器人) |
| **企业微信群机器人**        | 企业微信 Webhook              |    ❌    |    ✅    | 出站推送（群内告警），见[更多通知通道](notify-channels.md)                                                                                 |
| **钉钉 / 飞书群机器人**     | Webhook（可加签）             |    ❌    |    ✅    | 出站推送，见[更多通知通道](notify-channels.md)                                                                                             |
| **Bark / Server 酱 / ntfy** | 各自的推送接口                |    ❌    |    ✅    | 推到手机，见[更多通知通道](notify-channels.md)                                                                                             |
| **通用 Webhook**            | HTTP（可选 HMAC-SHA256 签名） |    ❌    |    ✅    | 发给自己的服务，例如 n8n、Home Assistant、Discord、Slack，见[更多通知通道](notify-channels.md#自定义-webhook)                              |

> 入站命令（IM→pt-tools）需要双向连接，Webhook 类通道只支持单向出站推送。企业微信自建应用的入站是企业微信回调 pt-tools 的地址，这个地址要能从公网访问；企业微信智能机器人由 pt-tools 主动连企业微信，不需要公网地址。

---

## 选择哪个通道？

[飞书应用机器人](chatops-feishu.md#扫码一键创建推荐)和[企业微信智能机器人](notify-channels.md#企业微信智能机器人)都可以扫码创建。飞书返回扫码人的 open_id 时，pt-tools 会自动绑定该账号。企业微信首次设置时，等通道显示「已连接」后单聊发送文字 `/help`。在通道详情核对本人收到的 6 位核对码，点「设为管理员」。要发送命令，还需到「ChatOps 绑定」页绑定账号。没有核对码或只收通知时，见[绑定账号并测试](notify-channels.md#绑定账号并测试)。

QQ 需要另外部署 NapCat，登录一个给机器人用的 QQ 号（建议用小号）。Telegram 需要先在 BotFather 建机器人，国内网络要经代理。这两种通道建好以后，还要把自己的账号填进名单并完成绑定。

```
需要在 IM 里发命令控制 pt-tools？
│
├── 是 → 国内用 QQ 作为主要 IM？
│        ├── 是 → QQ OneBot (NapCat)  →  docs/guide/chatops-qq-napcat.md
│        └── 否 → 用飞书？
│                  ├── 是 → 飞书应用机器人  →  docs/guide/chatops-feishu.md
│                  └── 否 → 用企业微信？
│                            ├── 是 → 能把一个地址经反向代理放到公网，出口 IP 也固定？
│                            │         ├── 是 → 企业微信自建应用（也可以用智能机器人）  →  docs/guide/notify-channels.md
│                            │         └── 否 → 企业微信智能机器人  →  docs/guide/notify-channels.md
│                            └── 否 → 能访问 Telegram？
│                                      ├── 是 → Telegram Bot  →  docs/guide/chatops-telegram.md
│                                      └── 否 → 挂代理后再用 Telegram
│
└── 只需要出站通知（事件推送到群）？
     ├── 企业微信、钉钉、飞书群 → 对应的群机器人（docs/guide/notify-channels.md）
     ├── 发给企业微信里的成员个人 → 企业微信自建应用（docs/guide/notify-channels.md）
     ├── 推到手机 → Bark、Server 酱或 ntfy（docs/guide/notify-channels.md）
     └── 自己的服务（n8n、Home Assistant 等）→ 通用 Webhook（docs/guide/notify-channels.md）
```

---

## 内置命令清单

所有命令均以 `/` 开头，在私聊窗口发送。命令不区分大小写。

| 命令                    | Command (EN)             | 说明                                                                                                             | 权限   |
| ----------------------- | ------------------------ | ---------------------------------------------------------------------------------------------------------------- | ------ |
| `/help`                 | `/help`                  | 列出所有可用命令及用法                                                                                           | 普通   |
| `/status`               | `/status`                | 系统运行状态：速度、磁盘、活跃任务数                                                                             | 普通   |
| `/version`              | `/version`               | 当前版本及最新可用版本                                                                                           | 普通   |
| `/tasks`                | `/tasks`                 | RSS 任务列表及运行状态                                                                                           | 普通   |
| `/sites`                | `/sites`                 | 已配置站点摘要（名称、类型）                                                                                     | 普通   |
| `/torrents`             | `/torrents`              | 按下载器分页列出种子                                                                                             | 普通   |
| `/pause <hash>`         | `/pause <hash>`          | 暂停指定种子（支持 hash 前缀）                                                                                   | 管理员 |
| `/resume <hash>`        | `/resume <hash>`         | 恢复指定种子                                                                                                     | 管理员 |
| `/delete <hash>`        | `/delete <hash>`         | 删除种子（带二次确认）                                                                                           | 管理员 |
| `/signin [站点]`        | `/signin [site]`         | 立即签到；不带站点时签到所有开启了自动签到、当天尚无结果的站点                                                   | 管理员 |
| `/guard`                | `/guard`                 | 分享率保护的状态与已触发的站点；也可以写 `/分享率保护`，见[分享率保护](ratio-guard.md)                           | 普通   |
| `/guard resume <站点>`  | `/guard resume <site>`   | 恢复已触发分享率保护的站点，同时开始保护暂停的种子；站点写 ID 或名称                                             | 管理员 |
| `/bind <code>`          | `/bind <code>`           | 凭 8 字符绑定码将当前账号绑定到 pt-tools                                                                         | 任何人 |
| `/unbind`               | `/unbind`                | 解除当前账号的绑定                                                                                               | 管理员 |
| `/addrss`               | `/addrss`                | 互动添加 RSS 订阅（文本向导，或单行 `/addrss 站点 \| 名 \| URL \| 下载器`）                                      | 管理员 |
| `/delrss`               | `/delrss`                | 互动删除 RSS 订阅（先列出，再按名称/ID/序号选择删除）                                                            | 管理员 |
| `/sub <关键词>`         | `/sub <title>`           | 在 TMDB 上搜电影或剧集，回复编号订阅（剧集可加季号），见[追剧与订阅](media-subscribe.md)                         | 管理员 |
| `/follow <剧名>`        | `/follow <show>`         | 在 TMDB 上搜剧集，回复编号开始追（可加季号），按播出时间搜索、开着版本锁；也可以写 `/追剧`                       | 管理员 |
| `/subs`                 | `/subs`                  | 列出订阅：编号、进度（缺几集、在等版本的）、下次搜索的时间                                                       | 普通   |
| `/runs <编号>`          | `/runs <id>`             | 一个订阅最近 5 次运行：找到了什么、为什么没要、推送了哪个；编号见 `/subs`                                        | 普通   |
| `/today`                | `/today`                 | 今天订阅里播出的集与上映的电影，各自入库了没有；也可以写 `/今日`，见[订阅日历](media-detail.md#机器人与每日战报) | 普通   |
| `/unlock <编号> <集号>` | `/unlock <id> <episode>` | 追剧的这一集换版本（不受版本锁限制），马上搜一次                                                                 | 管理员 |
| `/newchat`              | `/newchat`               | AI 助手开一个新对话，之后的消息不带以前的上下文，见 [AI 助手](assistant.md)                                      | 普通   |

> **多步命令**需要由同一绑定账号在原聊天中回复。例如，私聊发起 `/delete` 后，请在 5 分钟内回到该私聊发送 `YES`。发到群里的消息不会确认或取消这次删除。不同群里的操作彼此独立，重新绑定后要重新发起命令。确认时仍需具备相应的管理员权限。

> **速率限制**：默认每用户每分钟最多 10 条命令，超出后静默丢弃（不回复错误，防止信息泄露）。

> **AI 助手**：在「系统 → AI 助手设置」打开「通知渠道（ChatOps）」以后，不以 `/` 开头的消息交给 AI 助手回答，改动类操作回复「确认」才执行，见 [AI 助手](assistant.md#在通知渠道里用)。没打开时这类消息只收到「只识别命令」的提示。

> [!IMPORTANT]
> 目前**每个完成绑定的账号都拥有管理员权限**，表中标为「管理员」的命令对所有已绑定账号可用。请只把绑定码发给你信任的账号，不再需要时在 ChatOps → ChatOps 绑定 中撤销。

---

## 开始配置

根据你选择的通道，继续阅读对应的详细指南：

- **QQ (NapCat)** → [chatops-qq-napcat.md](chatops-qq-napcat.md)
- **Telegram** → [chatops-telegram.md](chatops-telegram.md)
- **飞书应用机器人** → [chatops-feishu.md](chatops-feishu.md)
- **企业微信自建应用** → [notify-channels.md#企业微信自建应用](notify-channels.md#企业微信自建应用)
- **企业微信智能机器人** → [notify-channels.md#企业微信智能机器人](notify-channels.md#企业微信智能机器人)

配置完成后，建议打开 Web UI 的操作审计页面（`/chatops/audit`），确认命令正常执行并被记录。

![ChatOps 通知通道列表](images/chatops/chatops-notifications-list.webp)

> Web UI → ChatOps → 消息通知，可以看到已配置的 QQ 和 Telegram 通道

![ChatOps 审计日志](images/chatops/chatops-audit-stats.webp)

> Web UI → ChatOps → 操作审计，展示今日命令数、成功率和最近记录

### 查看审计日志

操作审计除了命令、App 与 MCP 的写操作，还记下每一次后台通知的投递：每日战报、签到、追剧与订阅、保号提醒、失效种子、远程访问等通知发给哪个通道、成功还是失败、失败的原因（例如「QQ 通道无可用收件人」「Telegram 网络超时」）。通知失败会按退避重试，每一次尝试各记一条，最后一次标明不再重试；原因里的 bot token、Cookie 之类的凭据会被遮住。

- 工具栏的「类型」可以只看「消息通知」或只看「命令与接口」；通知的「命令」列写成「每日战报」「签到」「追剧」这样的来源名。
- 「消息通知」页的「最近的通知」也写着没发出去的那几条的原因。
- 接口：`GET /api/chatops/audit?category=notify|action`（`notify` 只要通知投递，`action` 是其余的记录）。

---

## RSS 上新通知

通道配好后，你还可以让 pt-tools 在 RSS 拉到新种时主动推送给你：

- **all 模式**：任何上新都告诉你（仅用 feed 字段，无额外站点请求）
- **filtered 模式**：仅在过滤规则命中时通知（适合追剧 / 挑蓝光）
- **both 模式**：两路都开，filtered 命中时自动 supersede 同种子的 all 通知

支持静默时段（HH:MM 跨午夜）、30s digest 合并、指数退避重试、Telegram 内联按钮（立即下载 / 忽略）等。

详见 → **[RSS 上新通知](chatops-rss-notify.md)**
