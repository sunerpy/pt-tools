# 更多通知通道

除了能收发命令的 [QQ](chatops-qq-napcat.md)、[Telegram](chatops-telegram.md) 与[飞书应用机器人](chatops-feishu.md)，pt-tools 还能把通知推送到下面这些只出站的通道：企业微信群机器人、钉钉群机器人、飞书群机器人、Bark、Server 酱和 ntfy。它们只发不收，不能在里面发命令。[企业微信自建应用](#企业微信自建应用)默认只发通知，打开「接收消息」以后也能收命令。

在「ChatOps → 消息通知」里点「添加通道」，选类型、填名称和各项设置。用自建服务器的 Bark、ntfy 要在这一步就填好服务器地址和鉴权：通道创建后立即启用，留空就会先发到默认的公共服务器。创建后点「发送测试消息」确认能收到，之后可以在通道的「设置」里修改。凭据和其他通道一样加密保存，列表里不显示。

保存时会检查各项设置，格式不对（比如 Webhook 地址不是对应服务的地址、ntfy 的 topic 含有 `.`）时不会保存，并写明哪一项不对。

发送时：

- 服务器返回的不是对应服务的成功响应（比如地址填成了别的网站）时算发送失败，按通知的重试规则再试。
- 不跟随跳转：服务器要求跳转时算发送失败，请填写跳转后的地址。
- 默认不连本机和内网地址（`127.0.0.1`、`192.168.x.x` 等），链路本地地址（含云服务器的元数据地址 `169.254.169.254`）一律不连。
- 错误信息里不带 Webhook 地址、Key、Token 和密码。

「消息通知」页的「最近投递统计」按通道写近 7 天的「已发出 / 总条数」：RSS 通知和保号提醒、签到、每日战报、失效种子、订阅与入库、远程访问这些后台通知都算，通道测试和命令回复不算。每个通道下面的小字写各来源的条数，以及没发出的是失败、等待发送（安静时段挂起或等重试）、取消或被取代（在 RSS 通知日志里取消的，或被同一种子后来的通知取代的），还是超出 RSS 的每小时上限。RSS 通知实时发不出去时会转入重发队列，这些也算已发出，小字另写转入重发的条数，以及其中多少已补发、多少还在重试、多少已放弃。

同一页的「最近的通知」列出最近 8 条，RSS 通知和后台通知都在里面：每条写通道、来源、通知的标题（RSS 通知是种子名，前面加站点）、结果与尝试次数。这里的标题是内置的：配了消息模板时，实际收到的标题按模板；几条 RSS 通知合并成一条发出时，这里仍逐条列出。RSS 通知的完整清单、重试与取消在「RSS 通知日志」里；后台通知发送失败会在 1 分钟、5 分钟、30 分钟、2 小时、6 小时后各重试一次。

## 企业微信群机器人

| 项目        | 说明                                                                                       |
| ----------- | ------------------------------------------------------------------------------------------ |
| Webhook Key | 群机器人地址 `https://qyapi.weixin.qq.com/cgi-bin/webhook/send?key=…` 里 `key=` 后面那一段 |

消息按 Markdown 发送。企业微信返回的错误码（key 无效、发送太频繁等）会记为发送失败，按通知的重试规则再试。

群机器人只发到群里、收不到命令。要发给成员个人，或者在企业微信里发命令、和 AI 助手对话，用下面的[企业微信自建应用](#企业微信自建应用)。

## 企业微信自建应用

在企业微信管理后台创建一个自建应用，pt-tools 用它把通知发给企业里的成员。打开「接收消息」以后，成员还能在企业微信里给这个应用发命令、和 AI 助手对话，绑定、名单、权限与操作审计和 QQ、Telegram、飞书应用机器人一样，见 [ChatOps 快速开始](chatops-quickstart.md)。它和上面的群机器人是两种通道：自建应用发给成员个人，群机器人发到群里。

### 创建应用

1. 用管理员账号登录企业微信管理后台，在「应用管理」里创建一个自建应用，填名称、上传图标，可见范围选上要收通知、发命令的成员（不在可见范围里的人收不到消息，也不能给应用发消息）。
2. 打开这个应用的详情页，记下 AgentId 与 Secret（Secret 要在企业微信客户端里查看）。企业 ID 在「我的企业 → 企业信息」最下面。
3. 在应用详情页的「企业可信IP」里填 pt-tools 发请求用的公网 IPv4，见下面的[企业可信IP 与固定出口](#企业可信ip-与固定出口)。
4. 在 pt-tools 的「ChatOps → 消息通知」里添加「企业微信自建应用」通道，填好以后点「发送测试消息」。

| 项目                             | 说明                                                                                                                     |
| -------------------------------- | ------------------------------------------------------------------------------------------------------------------------ |
| 企业 ID                          | 「我的企业 → 企业信息」最下面，`ww` 开头                                                                                 |
| AgentId                          | 应用详情页里的数字                                                                                                       |
| Secret                           | 应用详情页里的 Secret，重置以后要填新的                                                                                  |
| 默认成员（可选）                 | 没有指定收件人的通知（每日战报、签到、追剧…）发给谁：成员账号（UserID），多个用 `\|` 分开；`@all` 是可见范围里的全部成员 |
| 默认部门 ID、默认标签 ID（可选） | 也可以发给部门或标签，填数字 ID，多个用 `\|` 分开                                                                        |
| 消息格式                         | 文本（默认）、Markdown 或文本卡片，见下面的[发送](#发送)                                                                 |
| 代理地址（可选）                 | `http://`、`https://` 或 `socks5://` 开头，带主机与端口；留空时跟环境变量 `HTTPS_PROXY`、`NO_PROXY`                      |

成员的 UserID 在管理后台「通讯录」里点开成员，「账号」那一栏就是。UserID 不分大小写，pt-tools 一律按小写保存与比对。

### 企业可信IP 与固定出口

企业微信只接受「企业可信IP」里的来源调用自建应用的接口：2022 年 6 月 20 日以后新建的自建应用必须配置，只能填固定的公网 IPv4。

- 出口 IP 不在里面时，发送失败、错误码是 `60020`，错误信息里写着企业微信看到的来源 IP：把它加进「企业可信IP」，约 1 分钟后生效。
- 家庭宽带的公网 IP 会变，变了以后通知就发不出去。这时在「代理地址」里填一个出口固定的代理（比如云服务器上的 HTTP 或 SOCKS5 代理），把那台服务器的公网 IP 加进「企业可信IP」。
- 只有这个通道走「代理地址」，其余通道不受影响；留空时按环境变量 `HTTPS_PROXY` 决定走不走代理。

### 发送

- 收件人：ChatOps 的回复发给说话的成员；后台通知发给「默认成员」「默认部门 ID」「默认标签 ID」；三项都没填时发给第一个管理员 UserID，再没有时发给第一个完成绑定的账号。
- 文本与 Markdown 每条最多 2048 字节，更长的在换行处分成几条发，一条通知最多分 8 条，再多的截断并注明。文本卡片要有链接，没有链接的通知按文本发；卡片的描述最多 512 个字。
- 按钮和图片不发。种子标题里的 `<a` 与 `](` 换成全角字符，标题里不能伪造链接。
- 企业微信规定每个应用给同一个成员每分钟最多发 30 条、每小时最多 1000 条，超出的直接丢掉、不报错。pt-tools 对每个成员限速为每分钟 15 条（短时间内最多连发 10 条）：同一个成员出现在几组收件人里也只有这一份额度，一次发给几个成员时要每个人都有额度才发。发给部门、标签或 `@all` 时按整组限速（pt-tools 不知道里面有哪些成员）。等不到额度的那一次算发送失败，按通知的重试规则再试。
- 后台通知打开了企业微信的重复消息检查（10 分钟）：一条通知分几条发、发到一半失败时，重试时已经收到的那几条不会再收到一遍。命令回复与测试消息不检查重复，同样的命令连发两次也能收到两次回复。
- 部分收件人无效（不在可见范围、不存在）时企业微信照常发给其余的人，pt-tools 在日志里记下无效的那几个。
- Secret 不对时，30 秒内不再用它向企业微信换凭证：用错误的 Secret 反复去换，企业微信会把这个 IP 禁用一小时。

常见的错误码：

| 错误码           | 原因                                             |
| ---------------- | ------------------------------------------------ |
| `60020`          | 出口 IP 不在「企业可信IP」里                     |
| `40001`、`40091` | Secret 不对，或者填了别的企业、别的应用的 Secret |
| `40013`          | 企业 ID 不对                                     |
| `40056`          | AgentId 不对                                     |
| `81013`、`60011` | 收件人全部无效，或者不在应用的可见范围里         |
| `45009`          | 调用太频繁，被企业微信限制了                     |

### 在微信里收消息

成员在微信里关注了企业的微信插件以后，应用发的消息也会出现在微信里。

- 微信里只显示文本：Markdown 消息在微信里看不到。要在微信里看，「消息格式」保持「文本」。
- 应用设置了「在微工作台中始终进入主页」时，微信里只收到文本消息，而且最多 20 个字节，超出的部分被截断；要在微信里看全文，把这一项关掉。

### 接收消息：发命令与和 AI 助手对话

1. 在企业微信管理后台打开应用详情页的「接收消息 → 设置 API 接收」，点「随机获取」生成 Token 与 EncodingAESKey，先不要保存。
2. 在 pt-tools 的通道设置里打开「接收消息」，填同样的 Token 与 EncodingAESKey，在「管理员 UserID」里填自己的 UserID，点「保存凭证」。保存以后「回调地址」一栏显示完整的地址，形如 `https://<你的地址>/api/notify/wecom/callback/<随机段>`，点「复制」。
3. 让企业微信从公网访问到这个地址：pt-tools 在家里或内网时，用反向代理（Nginx、Caddy，或者 NAS 自带的反向代理）把一个公网域名转发到 pt-tools，建议只转发 `/api/notify/wecom/callback/` 这一个前缀，网页的其余部分不放到公网上。网页上显示的地址开头是你打开网页时用的地址，经反向代理时把开头换成公网地址再填。建议用 HTTPS。
4. 回到企业微信后台的「设置 API 接收」，URL 填回调地址，Token、EncodingAESKey 保持第 1 步生成的，数据格式保持默认的 XML，点保存。企业微信马上发一次验证请求，pt-tools 回答正确以后才能保存。
5. 在企业微信里打开这个应用，发一条 `/help`。不在名单里的人会收到一句回复，里面写着他的 UserID，管理员把它填进「管理员 UserID」或「允许的成员 UserID」即可。
6. 完成绑定：在「ChatOps 绑定」页直接绑定名单里的成员，或者在应用里发 `/bind <绑定码>`。之后命令、AI 助手对话与操作审计和其他通道一样。

### 回调地址怎么防止别人调用

回调地址是 pt-tools 里唯一不经登录的地址：企业微信推消息时不会带 pt-tools 的登录信息。网页的其余部分和其余接口照旧要登录。

- 地址里的随机段在打开接收消息时随机生成（256 位），加密保存在通道配置里，只在通道详情页显示，日志里打码。随机段不对、通道停用、没开接收消息时一律回 404，和不存在的地址一样。
- 每个请求都要带企业微信用 Token 算出的签名，消息用 EncodingAESKey 加密，解开以后里面要是本企业的企业 ID 和这个应用的 AgentId。签名不对、解不开、企业 ID 或 AgentId 对不上、请求里的时间与 pt-tools 的时间相差超过 5 分钟、请求体超过 64 KiB 的请求一律回 403。只有知道 Token 与 EncodingAESKey 的企业微信能让 pt-tools 处理消息。
- 同一条消息 10 分钟内只处理一次：企业微信 5 秒内收不到响应会重发，最多重发 3 次；被截下来重放的请求也不会再执行。
- 按来源 IP 与通道限流；日志里不写消息内容、验证字符串、密钥和随机段。
- Token、EncodingAESKey、Secret 与随机段都加密保存，AI 助手经配置接口改设置时读不到它们；随机段只由 pt-tools 生成，请求里带来的不认。
- 请求里的时间要和 pt-tools 所在机器的时间对得上，机器的时间要准（开启 NTP 校时）。
- 关掉接收消息以后地址回 404，再打开时还是原来的地址。
- 地址泄露了、或者想换一个时，在通道详情页「回调地址」一栏点「重新生成」：pt-tools 换一个新的随机段，保存以后旧地址马上回 404。再到企业微信后台「接收消息 → 设置 API 接收」把 URL 改成新地址并保存（企业微信会重新验证一次）；改好之前成员发来的消息收不到。Token 与 EncodingAESKey 不变。AI 助手经配置接口改设置时，给 `config.regenerate_callback` 填 `true` 也是同样的效果，新地址同样读不到。

### 限制

- 只处理文字消息：图片、语音、文件、位置与事件（进入应用等）都忽略。只在成员与应用之间收发，不进群。
- 收到的消息先回复企业微信，再按成员排队处理，同一个成员的消息一条处理完才处理下一条。改任何一条通知设置时通道会重建：正在处理的那一条中止，排着队的交给重建的通道接着处理（发送人已经不在新名单里的不处理），2 分钟内没有接手（比如通道停用了、关掉了接收消息）就丢掉。
- 接收消息的数据格式只认 XML。
- 回调地址要能从公网访问；放不到公网时这个通道只用来发通知。企业微信「智能机器人」的长连接方式（不需要公网地址）这一版不支持。

## 钉钉群机器人

| 项目             | 说明                                                                                            |
| ---------------- | ----------------------------------------------------------------------------------------------- |
| Webhook 地址     | 机器人设置里复制的完整地址，只能是 `https://oapi.dingtalk.com/robot/send?access_token=…` 的形式 |
| 加签密钥（可选） | 安全设置选了「加签」时填 `SEC` 开头的密钥                                                       |
| 消息格式         | Markdown（默认）或纯文本                                                                        |

钉钉要求每个机器人至少开一种安全设置：选「加签」时把密钥填进来；选「自定义关键词」时，消息里要含有其中一个关键词（可以把通道名称或关键词写进通知内容），否则钉钉会拒收；选「IP 地址（段）」时填 pt-tools 出口的公网 IP。

## 飞书群机器人

| 项目             | 说明                                                                                                            |
| ---------------- | --------------------------------------------------------------------------------------------------------------- |
| Webhook 地址     | 机器人设置里复制的地址，只能是 `https://open.feishu.cn/open-apis/bot/v2/hook/…`（Lark 是 `open.larksuite.com`） |
| 签名密钥（可选） | 安全设置开了「签名校验」时填                                                                                    |

签名用到当前时间，pt-tools 所在机器的时间差超过一小时时飞书会拒收。

群机器人只发通知、收不到命令。要在飞书里发命令、和 AI 助手对话，用[飞书应用机器人](chatops-feishu.md)：它是企业自建应用，可以[扫码一键创建](chatops-feishu.md#扫码一键创建推荐)，经长连接收消息，同样能发后台通知。

## Bark

| 项目               | 说明                                                                      |
| ------------------ | ------------------------------------------------------------------------- |
| Device Key         | Bark App 里推送地址 `https://api.day.app/<Device Key>/…` 中的那一段       |
| 服务器地址（可选） | 默认 `https://api.day.app`；自建 bark-server 时填自己的地址               |
| 允许内网地址       | 自建服务器在本机或内网（如 `192.168.x.x`、NAS 上的 Docker）时打开，默认关 |
| 分组、铃声（可选） | 通知在 Bark 里的分组与铃声                                                |

## Server 酱

| 项目    | 说明                                                                         |
| ------- | ---------------------------------------------------------------------------- |
| SendKey | Turbo 版的 `SCT…` 与 Server 酱³ 的 `sctp…` 都可以，pt-tools 按格式选发送地址 |

Server 酱的标题最多 32 个字，超出时截短，完整标题放在正文第一行。

## ntfy

| 项目                              | 说明                                             |
| --------------------------------- | ------------------------------------------------ |
| Topic                             | 字母、数字、`-` 和 `_`，最多 64 个字符           |
| 服务器地址（可选）                | 默认 `https://ntfy.sh`；自建 ntfy 时填自己的地址 |
| 允许内网地址                      | 自建服务器在本机或内网时打开，默认关             |
| Access Token / 用户名密码（可选） | 服务器开了访问控制时填其中一种                   |
| 优先级（可选）                    | 1 最低、5 最高，0 用服务器的默认值               |

公共服务器 `ntfy.sh` 上的 topic 没有密码，知道名字的人都能订阅：起一个不好猜的名字，或者用自建服务器并开启访问控制。

## 消息模板

每种通知的标题和正文都可以改成自己的写法，所有通知通道（QQ、Telegram、群机器人、Bark 等）都按它发。在「ChatOps → 消息模板」里选一种事件，填「标题模板」或「正文模板」，点「保存」。空着的一项用内置文字；点「恢复默认」回到内置的写法。ChatOps 命令的回复和 AI 助手在通道里发的消息也能改，见下面的[命令回复与 AI 助手回复](#命令回复与-ai-助手回复)。

模板用 Go 模板的写法：变量写成 `.site` 这样，放在两对花括号里，换成变量的值；`if` 是条件，`range` 遍历列表。页面上的「变量」列出这种事件能用的全部变量，点一下插到光标处；「预览（示例数据）」按示例数据实时渲染；「内置的样子」是不改时发出去的内容。

例：RSS 命中过滤规则时只发一行；签到结果只列没签上的站点。

```text
{{.site}}｜{{.torrent_title}}｜{{.size}}{{if .free}}｜免费，还剩 {{.free_remaining}}{{end}}
```

```text
{{.day}} 签到：成功 {{.signed}}，失败 {{.failed}}
{{range .items}}{{if eq .status "failed"}}· {{.site}}：{{.message}}
{{end}}{{end}}
```

每种事件都有的变量：`event`（事件类型）、`event_name`（事件名称）、`time`（本地时间，形如 `2026-10-12 08:00:00`）、`timestamp`（秒级时间戳）、`title`、`text`（内置的标题与正文，可以在自己的模板里接着用）。各事件的主要变量：

| 事件                                                  | 主要变量                                                                                                                                                                                                                                                                                                                                                                                                                                         |
| ----------------------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ |
| `rss.new` RSS 新种子                                  | `site`、`rss`、`torrent_title`、`torrent_id`、`link`、`published`                                                                                                                                                                                                                                                                                                                                                                                |
| `rss.matched` RSS 命中过滤规则                        | 同上，再加 `subtitle`、`size`、`size_bytes`、`free`、`free_end`、`free_remaining`、`rule`、`seeders`、`leechers`、`has_hr`                                                                                                                                                                                                                                                                                                                       |
| `rss.digest` RSS 合并通知                             | `count`，`items`（每项 `title`、`site`、`torrent_title`、`torrent_id`）                                                                                                                                                                                                                                                                                                                                                                          |
| `subscribe.downloaded` 订阅下载                       | `subscription`、`media_type`、`year`、`season`、`episodes`、`torrent_title`、`site`、`quality`、`poster`                                                                                                                                                                                                                                                                                                                                         |
| `media.followshow.found` 追剧更新                     | `subscription`、`season`、`episodes`、`torrent_title`、`site`、`quality`、`version`、`poster`                                                                                                                                                                                                                                                                                                                                                    |
| `media.followshow.waiting` 追剧等版本                 | `subscription`、`subscription_id`、`season`、`episodes`、`version`、`days`                                                                                                                                                                                                                                                                                                                                                                       |
| `media.followshow.failed` 追剧出错                    | `subscription`、`season`、`fails`、`error`                                                                                                                                                                                                                                                                                                                                                                                                       |
| `media.calendar.today` 今日更新                       | `day`、`count`（几项）、`in_library`（其中已入库的），`items`（每项 `title`、`media_type`、`season`、`episode`、`name`、`air_time`、`state`、`state_label`）                                                                                                                                                                                                                                                                                     |
| `subscribe.douban_failed` 豆瓣想看拉取失败            | `source`、`fails`、`error`                                                                                                                                                                                                                                                                                                                                                                                                                       |
| `media.organized` 入库                                | `name`、`media_type`、`episodes`、`files`、`quality`、`library`、`torrent`、`poster`                                                                                                                                                                                                                                                                                                                                                             |
| `media.playback` 媒体服务器播放                       | `server`、`user`、`action`（`start`、`stop`）、`action_label`、`name`（片名，剧集带季集与集名）、`media_type`、`season`、`episode`、`device`、`client`                                                                                                                                                                                                                                                                                           |
| `site.login_expiring` 站点即将被封号                  | `site`、`tier`、`days_remaining`、`last_active`、`days_since_active`、`access_stale`                                                                                                                                                                                                                                                                                                                                                             |
| `site.probe_failed` 站点探测失败                      | `site`、`status`、`status_label`、`since`、`advice`、`diagnosis`                                                                                                                                                                                                                                                                                                                                                                                 |
| `site.probe_recovered` 站点探测恢复                   | `site`、`probed_at`                                                                                                                                                                                                                                                                                                                                                                                                                              |
| `site.login_test` 登录提醒测试                        | `site`、`tier`、`days_remaining`、`last_active`                                                                                                                                                                                                                                                                                                                                                                                                  |
| `attendance.daily` 签到结果                           | `day`、`signed`、`failed`，`items`（每项 `site`、`status`、`status_label`、`message`）                                                                                                                                                                                                                                                                                                                                                           |
| `report.daily` 每日战报                               | `day`（统计的日期）、`scope`（统计范围：`previous_day` 或 `today`）、`uploaded`、`downloaded`、`uploaded_bytes`、`downloaded_bytes`、`bonus`，`items`（各站点）                                                                                                                                                                                                                                                                                  |
| `downloader.dead_torrents` 失效种子                   | `downloader`、`count`、`size`、`size_bytes`，`items`（每项 `name`、`size`、`size_bytes`）                                                                                                                                                                                                                                                                                                                                                        |
| `downloader.free_end_pause_failed` 免费结束暂停失败   | `site`、`torrent_title`、`downloader`、`free_end`、`failures`、`error`                                                                                                                                                                                                                                                                                                                                                                           |
| `ratio_guard.tripped` 分享率保护触发                  | `site`（站点 ID）、`site_name`、`signal`（`billable` 或 `ratio_drop`）、`signal_label`、`reason`、`window_hours`、`billed`、`expected`、`unexplained`（各有字节数 `billed_bytes`、`expected_bytes`、`unexplained_bytes`）、`threshold`、`ratio_before`、`ratio_now`、`ratio_adjusted`、`drop_pct`、`stopped_entrances`、`paused`、`pause_pending`、`missing_downloaders`、`tripped_at`、`resume_hint`，见[分享率保护](ratio-guard.md#通知与审计) |
| `ratio_guard.resumed` 分享率保护恢复                  | `site`、`site_name`、`tripped_at`、`resumed_by`、`resume_torrents`、`resumed`、`resume_pending`、`gone`、`kept`                                                                                                                                                                                                                                                                                                                                  |
| `torrent.free_watch.pushed` 等到免费                  | `site`、`torrent_title`、`torrent_id`、`downloader`、`size`、`free_end`、`free_remaining`（长期免费、推送改为辅种、或 `push_error` 为真时这两个为空）、`push_error`（推送报了错但已加进去，可能还暂停着）                                                                                                                                                                                                                                        |
| `torrent.free_watch.expired` 等免费到期               | `site`、`torrent_title`、`torrent_id`、`days`（等了几天）、`saw_free`（读到过免费，只是一直没推成）                                                                                                                                                                                                                                                                                                                                              |
| `torrent.free_watch.failed` 等免费不再等              | `site`、`torrent_title`、`torrent_id`、`fails`、`error`（最近一次的原因）                                                                                                                                                                                                                                                                                                                                                                        |
| `torrent.free_watch.round` 等免费这一轮的到期与不再等 | `expired`、`failed`、`count`、`items`（每项 `site`、`torrent_title`、`torrent_id`、`kind`、`kind_label`、`error`）、`items_more`；批量、接口与搜索订阅登记的才合进这一条                                                                                                                                                                                                                                                                         |
| `reseed.round` 辅种结果                               | `run_id`、`trigger`、`status`、`status_label`、`hashes`、`candidates`、`created`、`failed`、`gone`、`skipped`、`iyuu_calls`、`duration`、`stopped`、`summary`                                                                                                                                                                                                                                                                                    |
| `remote.paired` 新设备配对                            | `device`、`permission`                                                                                                                                                                                                                                                                                                                                                                                                                           |
| `system.backup_failed` 备份失败                       | `dir`、`error`、`last_ok`（上一次成功的时间，从没成功过时为空）                                                                                                                                                                                                                                                                                                                                                                                  |
| `test` 通道测试                                       | `channel`                                                                                                                                                                                                                                                                                                                                                                                                                                        |

每日战报的变量只有合计与各站点；登录异常、分享率保护、签到、刷流、辅种、追剧几段在 `text` 里。辅种结果见 [IYUU 辅种的通知](reseed.md#通知)。列表最多 100 项，省略的条数在 `items_more` 里。

能用的函数：比较 `eq`、`ne`、`lt`、`le`、`gt`、`ge`（整数与小数可以直接比），`default`（为空时用默认值），`truncate`（按字符截断，截掉了补「…」），`contains`、`hasPrefix`、`hasSuffix`，`replace`、`upper`、`lower`、`trim`，`bytes`（字节数写成 `15.00 GB`），`date`（按 Go 的版式写时间），`printf`，`json`（写成 JSON 字面量）。写法举例：

```text
{{if gt .seeders 10}}热门{{end}}
{{.rule | default "无"}}
{{.text | truncate 100}}
{{if contains "2160p" .torrent_title}}4K{{end}}
{{bytes .size_bytes}}
{{date "01-02 15:04" .timestamp}}
{{printf "%.1f" .bonus}}
```

保存时会用示例数据渲染一遍：变量名写错、模板语法不对时不会保存，并写明第几行哪里不对。为了不拖慢通知，有几条限制：`range` 只能遍历列表变量，最多嵌套两层，两层循环里只能放几个简单的动作；一份模板最多声明 64 个变量；模板最长 8 KB；渲染出来的标题最长 1 KB、正文最长 16 KB；`printf` 的宽度与精度最大 256，不支持 `*` 与 `[n]` 的写法；一个函数的参数合计与结果都最长 64 KB，一次渲染里所有函数处理的内容合计最多 4 MB。发送时万一渲染出错或结果是空的，这条通知照内置文字发，不会因为模板写坏而发不出去。

Telegram 按纯文本发，模板里写的 HTML、Markdown 标记会原样显示。

### 命令回复与 AI 助手回复

在 Telegram、QQ 等通道里发命令时 pt-tools 的回复，以及 AI 助手在这些通道里发的消息，也能用模板改写。它们在消息模板页的「ChatOps 命令回复」「AI 助手回复」两组里，只有正文模板。回复只发回说话的那个通道，Webhook 收不到；模板对所有绑定都一样，不分绑定的回复语言。

| 事件                       | 什么时候用                                                               | 主要变量                                                                                                                                |
| -------------------------- | ------------------------------------------------------------------------ | --------------------------------------------------------------------------------------------------------------------------------------- |
| `reply.status` 状态概览    | `/status`                                                                | `tasks`、`running`，`items`（各下载器：`name`、`type`、`healthy`）                                                                      |
| `reply.torrents` 种子列表  | `/torrents <下载器>`                                                     | `downloader`、`total`，`items`（最多 20 个：`name`、`state`、`progress`、`size`、`size_bytes`），`items_more`                           |
| `reply.sites` 站点列表     | `/sites`                                                                 | `count`，`items`（`name`、`status`、`enabled`）                                                                                         |
| `reply.site_info` 用户信息 | `/sites <站点>`                                                          | `site`、`user`、`uploaded`、`downloaded`、`uploaded_bytes`、`downloaded_bytes`、`ratio`、`bonus`、`class`                               |
| `reply.tasks` RSS 任务     | `/tasks`                                                                 | `count`、`running`，`items`（`site`、`rss`、`state`）                                                                                   |
| `reply.signin` 签到        | `/signin`                                                                | `signed`、`failed`，`items`（`site`、`status`、`status_label`、`message`）                                                              |
| `reply.version` 版本       | `/version`                                                               | `version`、`build`、`commit`、`update_checked`、`has_update`、`latest`                                                                  |
| `reply.help` 命令列表      | `/help`                                                                  | `items`（`name`、`description`、`admin`）                                                                                               |
| `reply.subs` 订阅列表      | `/subs`                                                                  | `count`，`items`（最多 20 个：`id`、`title`、`status`、`progress`、`next_search`），`items_more`                                        |
| `reply.today` 今日更新     | `/today`                                                                 | `day`、`count`、`in_library`，`items`（同 `media.calendar.today`，回复的文字最多列 30 项）                                              |
| `reply.other` 其他回复     | 其余的回复：别的命令的结果、命令出错，没绑定、权限不够、命令不认识的提示 | `command`（命令名，不带 `/`）、`ok`（做成了没有）                                                                                       |
| `assistant.reply` AI 助手  | AI 助手发的消息                                                          | `kind`（`answer` 回答、`notice` 提示、`confirm` 要确认的操作、`timeout` 确认超时、`status` 收到消息时的即时答复）、`summary`、`expires` |

公共变量里的 `text` 是内置的回复文字，`event`、`time` 等照常能用；回复没有标题，`title` 是空的。命令没做成时（参数不对、服务不可用、出错），回复按 `reply.other` 套用，`ok` 是 false，上面几个查询命令出错时也一样。

例：没做成的回复前面加个标记；`/status` 只列连不上的下载器；AI 助手的回答前加「🤖」，其余消息照旧。

```text
{{if not .ok}}❌ {{end}}{{.text}}
```

```text
{{.running}}/{{.tasks}} 个 RSS 任务在跑{{range .items}}{{if not .healthy}}
⚠️ {{.name}} 连不上{{end}}{{end}}
```

```text
{{if eq .kind "answer"}}🤖 {{end}}{{.text}}
```

回复太长时分几条发：每条最多 3500 个字，最多 4 条，再多的省略并注明。AI 助手的回答也是先套模板再分条，模板加的开头和结尾只出现一次。命令回复与助手回复的正文最长 64 KB，其余限制和通知一样；渲染出错或结果是空的时候发内置文字。

## 自定义 Webhook

通用 Webhook 通道把通知发给你自己的服务，比如 n8n、Home Assistant、Discord、Slack、Gotify、PushPlus。在通道的「设置」里，「请求」一节可以改这几项：

- 请求方法：POST（默认）、PUT、PATCH、GET。GET 不带请求体。
- 请求体格式：JSON（默认）、纯文本、表单，或者自定义（在请求头里写 `Content-Type`）。请求头里写了 `Content-Type` 时以请求头为准。
- 请求体模板：写法和变量与[消息模板](#消息模板)一样，另外多一个 `channel`（通道名称）。标题、正文用的是套过消息模板以后的。文字放进 JSON 时用 `json` 函数，它会加上引号并转义：

  ```text
  {"content": {{json .title}}, "site": {{json .site}}}
  ```

- 套用预设：Discord、Slack、Gotify、PushPlus、Home Assistant、n8n（所有变量拍平成一个 JSON 对象）、纯文本、表单。预设只是填进编辑框的起始内容，可以接着改；选了以后会提示这类服务的地址一般长什么样。PushPlus 要把请求体里的「你的 token」换成自己的。
- 地址：路径和查询里也可以写模板；主机名不能写模板，渲染出来的地址协议和主机名要和模板里写的一样。例如：

  ```text
  https://example.com/hook?site={{urlquery .site}}
  ```

请求体模板留空时发固定的 JSON：`event_type`（固定是 `notification`）、`title`、`text`、`link`、`payload`，以及 `event`（事件类型 `type`、时间 `time` 与这种事件的全部变量 `fields`）。0.48.0 发的固定 JSON 里没有 `event`，其余字段相同：从 0.48.0 升级以后，按字段读取的接收方不受影响，按整段内容比对的要跟着改。

Webhook 会收到所有种类的通知，所以保存时用每种事件的示例数据各渲染一遍：变量名写错、JSON 格式渲染出来不是合法的 JSON 时不会保存，并写明是哪种事件、第几行。只在某些事件里有的变量，在别的事件里是空值或 0。「按示例数据预览」可以选一种事件，看渲染出来的请求，不会真的发出去。

填了 HMAC Secret 时，`X-PT-Signature` 请求头是用它对实际发出的请求体做 HMAC-SHA256 再 Base64 编码的结果。只有 2xx 算发送成功，其他状态按通知的重试规则再试；不跟随跳转，服务器要求跳转时算发送失败，请填写跳转后的地址。响应最多读前 64 KB。

很多服务出错也回 200，错误写在响应里。这时可以填「成功条件」：2xx 以后再按响应算一遍，结果是 `true` 才算送到；结果是 `false` 或空的算失败；结果是别的文字时，这段文字就是失败原因（里面出现的我们发过去的 token、请求头的值、HMAC Secret 会换成 `***`）。能用的变量：`status`（状态码）、`body`（响应原文，最多看前 64 KB）、`json`（响应是 JSON 时解出来的值，不是 JSON 时取字段得零值）。PushPlus、Gotify、Slack 的预设已经带了成功条件。编辑页可以贴一份响应试试，看会算成成功还是失败。例：

```text
{{if eq .json.code 0}}true{{else}}{{.json.msg}}{{end}}
```

这个通道是给你自己的服务用的，可以发到本机和内网地址。错误信息和日志里不带地址的查询部分和请求体。
