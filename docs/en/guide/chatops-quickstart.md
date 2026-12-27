# ChatOps quick start

pt-tools has a built-in ChatOps layer: from a private chat in **QQ**, **Telegram**, **Feishu** or **WeCom** you can check download status, control tasks and receive event notifications at any time, without opening a browser.

---

## Overview

Send a command to the bot in your chat app. It calls pt-tools' services and replies with the result. Use a private chat or mention the bot in a group on channels that support group chats.

Highlights:

- **Built-in commands** covering status queries, torrent control, task management and site sign-in
- **Linked accounts only**: only linked accounts (with a binding code, with Link (绑定) on the ChatOps binding (ChatOps 绑定) page, or the person who scanned when the Feishu app bot was created with a QR code) can run commands; QQ, Telegram, Feishu app bot, WeCom self-built app and WeCom AI bot channels also check the sender against the channel's allow lists first
- **Binding codes**: an 8-character one-time code, valid for 5 minutes by default (from 1 hour up to no expiry if you choose), generated in the web UI and sent to the person whose account you want to link
- **An audit trail**: the result, latency and sender of every command are recorded in the `action_audit` table
- **Encryption at rest**: credentials such as the bot token and the access token are stored encrypted with AES-GCM, so a screenshot never shows them in plain text
- **Outbound notifications**: besides replying to commands, pt-tools can push system events (a torrent pushed, a disk space warning and so on) to the chat app

---

## Supported channels

| Channel                          | Protocol                              | Inbound commands | Outbound notifications | Recommended for                                                                                                                                                                      |
| -------------------------------- | ------------------------------------- | :--------------: | :--------------------: | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ |
| **QQ OneBot**                    | OneBot v11 reverse WebSocket          |        ✅        |           ✅           | People whose everyday chat app is QQ                                                                                                                                                 |
| **Telegram**                     | Bot API long polling                  |        ✅        |           ✅           | People outside mainland China, or who need notifications over the open internet                                                                                                      |
| **Feishu app bot**               | Long connection (official SDK)        |        ✅        |           ✅           | People who use Feishu; it can be created by scanning a QR code; see [Feishu app bot](chatops-feishu.md)                                                                              |
| **WeCom self-built app**         | Server API + message callback         |        ✅        |           ✅           | People who use WeCom; receiving commands needs the callback address on the internet through a reverse proxy, see [WeCom self-built app](notify-channels.md#wecom-self-built-app)     |
| **WeCom AI bot**                 | Long connection (WebSocket)           |        ✅        |           ✅           | People who use WeCom without a public address or a fixed outbound IP; notifications only reach chats that have messaged the bot, see [WeCom AI bot](notify-channels.md#wecom-ai-bot) |
| **WeCom group bot**              | WeCom webhook                         |        ❌        |           ✅           | Outbound notifications (alerts in a group); see [More notification channels](notify-channels.md)                                                                                     |
| **DingTalk / Feishu group bots** | Webhook (optional signing)            |        ❌        |           ✅           | Outbound notifications; see [More notification channels](notify-channels.md)                                                                                                         |
| **Bark / ServerChan / ntfy**     | Their push APIs                       |        ❌        |           ✅           | Notifications on your phone; see [More notification channels](notify-channels.md)                                                                                                    |
| **Generic webhook**              | HTTP (optional HMAC-SHA256 signature) |        ❌        |           ✅           | Your own services, such as n8n, Home Assistant, Discord or Slack; see [More notification channels](notify-channels.md#custom-webhook)                                                |

> Inbound commands (chat app → pt-tools) need a two-way connection; the webhook channels only push outbound. For the WeCom self-built app, inbound means WeCom calling an address on pt-tools, which has to be reachable from the internet; for the WeCom AI bot, pt-tools connects to WeCom itself and needs no public address.

---

## Which channel?

You can scan a QR code to create a [Feishu app bot](chatops-feishu.md#creating-the-bot-with-a-qr-code-recommended) or a [WeCom AI bot](notify-channels.md#wecom-ai-bot). When Feishu returns the scanner's open_id, pt-tools links that account automatically. For initial WeCom setup, wait for Connected (已连接) and send `/help` as a private text message. In the channel details, find the six-digit code from your private reply and click Set as administrator (设为管理员). To send commands, also link your account on the ChatOps binding (ChatOps 绑定) page. If you have no code or only need notifications, see [Linking your account and testing the bot](notify-channels.md#linking-your-account-and-testing-the-bot).

QQ needs NapCat running separately, signed in to a QQ account for the bot (a spare account is recommended). Telegram needs a bot created with BotFather and, from mainland China, a proxy. For both, add your account to the channel's allow list and link it after creating the channel.

```
Do you want to send commands to pt-tools from a chat app?
│
├── Yes → Is QQ your main chat app?
│        ├── Yes → QQ OneBot (NapCat)  →  docs/en/guide/chatops-qq-napcat.md
│        └── No → Do you use Feishu?
│                  ├── Yes → Feishu app bot  →  docs/en/guide/chatops-feishu.md
│                  └── No → Do you use WeCom?
│                            ├── Yes → Can you put one address on the internet through a reverse proxy, with a fixed outbound IP?
│                            │         ├── Yes → WeCom self-built app (the AI bot works too)  →  docs/en/guide/notify-channels.md
│                            │         └── No → WeCom AI bot  →  docs/en/guide/notify-channels.md
│                            └── No → Can you reach Telegram?
│                                      ├── Yes → Telegram bot  →  docs/en/guide/chatops-telegram.md
│                                      └── No → Use Telegram through a proxy
│
└── Only outbound notifications (events pushed to a group)?
     ├── A WeCom, DingTalk or Feishu group → the matching group bot (docs/en/guide/notify-channels.md)
     ├── Individual members in WeCom → the WeCom self-built app (docs/en/guide/notify-channels.md)
     ├── Your phone → Bark, ServerChan or ntfy (docs/en/guide/notify-channels.md)
     └── Your own service (n8n, Home Assistant and the like) → the generic webhook (docs/en/guide/notify-channels.md)
```

---

## Built-in commands

Every command starts with `/` and is sent in the private chat. Commands are case-insensitive.

| Command                  | What it does                                                                                                                                                                                       | Permission |
| ------------------------ | -------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | ---------- |
| `/help`                  | Lists every available command and how to use it                                                                                                                                                    | User       |
| `/status`                | System status: speeds, disk space and the number of active tasks                                                                                                                                   | User       |
| `/version`               | The current version and the latest available one                                                                                                                                                   | User       |
| `/tasks`                 | The RSS tasks and whether they are running                                                                                                                                                         | User       |
| `/sites`                 | A summary of the configured sites (name, type)                                                                                                                                                     | User       |
| `/torrents`              | Lists the torrents of each downloader, a page at a time                                                                                                                                            | User       |
| `/pause <hash>`          | Pauses a torrent (a prefix of the hash is enough)                                                                                                                                                  | Admin      |
| `/resume <hash>`         | Resumes a torrent                                                                                                                                                                                  | Admin      |
| `/delete <hash>`         | Deletes a torrent, after a confirmation                                                                                                                                                            | Admin      |
| `/signin [site]`         | Signs in now; without a site, signs in every site with automatic sign-in enabled that has no result today                                                                                          | Admin      |
| `/guard`                 | Ratio guard status and the tripped sites; `/分享率保护` works too, see [Ratio guard](ratio-guard.md)                                                                                               | User       |
| `/guard resume <site>`   | Resumes a site whose ratio guard has tripped and starts the torrents the guard paused; give the site ID or name                                                                                    | Admin      |
| `/bind <code>`           | Links the current account to pt-tools with an 8-character binding code                                                                                                                             | Anyone     |
| `/unbind`                | Unlinks the current account                                                                                                                                                                        | Admin      |
| `/addrss`                | Adds an RSS subscription interactively (a text wizard, or one line: `/addrss site \| name \| URL \| downloader`)                                                                                   | Admin      |
| `/delrss`                | Deletes an RSS subscription interactively (lists them first, then you choose one by name, ID or number)                                                                                            | Admin      |
| `/sub <title>`           | Searches TMDB for a film or series; reply with a number to subscribe (add a season for series), see [follow and subscribe](media-subscribe.md)                                                     | Admin      |
| `/follow <show>`         | Searches TMDB for a series; reply with a number to follow it (add a season if you like). It follows the air time with the version lock on; `/追剧` works too                                       | Admin      |
| `/subs`                  | Lists your subscriptions: ID, progress (missing episodes, those waiting for the locked version) and the next search                                                                                | User       |
| `/runs <id>`             | The last 5 runs of a subscription: what it found, why it skipped a torrent, what it pushed; the ID comes from `/subs`                                                                              | User       |
| `/today`                 | Episodes of your subscriptions airing today and films released today, and whether each is in the library; `/今日` works too, see [the subscription calendar](media-detail.md#bot-and-daily-report) | User       |
| `/unlock <id> <episode>` | Lets one episode of a followed show use another version (outside the version lock) and searches right away                                                                                         | Admin      |
| `/newchat`               | Starts a new AI assistant conversation; later messages carry no earlier context, see [AI assistant](assistant.md)                                                                                  | User       |

> **Multi-step commands** require the same linked account and chat throughout. For example, if you start `/delete` in a private chat, send `YES` there within five minutes. A message in a group cannot confirm or cancel that deletion. Each group has its own pending commands. Start over after linking your account again. You still need admin permission to confirm an admin command.

> **Rate limit**: by default each user can send at most 10 commands a minute. Further commands are silently dropped, with no error reply, so nothing is revealed to the sender.

> **AI assistant**: with **Notification channels (ChatOps)** turned on in **System → AI assistant settings**, messages that do not start with `/` go to the AI assistant, and actions run only after you reply "yes", see [AI assistant](assistant.md#in-notification-channels). Otherwise such messages only get the "commands only" hint.

> [!IMPORTANT]
> At present **every linked account has admin rights**: the commands marked Admin in the table are available to every linked account. Give binding codes only to accounts you trust, and revoke a binding under ChatOps → ChatOps binding (ChatOps 绑定) when it is no longer needed.

---

## Setting it up

Continue with the guide for the channel you chose:

- **QQ (NapCat)** → [QQ through OneBot (NapCat)](chatops-qq-napcat.md)
- **Telegram** → [Telegram bot](chatops-telegram.md)
- **Feishu app bot** → [Feishu app bot](chatops-feishu.md)
- **WeCom self-built app** → [WeCom self-built app](notify-channels.md#wecom-self-built-app)
- **WeCom AI bot** → [WeCom AI bot](notify-channels.md#wecom-ai-bot)

Once it is set up, open the audit log page of the web UI (`/chatops/audit`) to confirm that commands run and are recorded.

![The notification channel list in the web UI](../../guide/images/chatops/chatops-notifications-list.webp)

> Web UI → ChatOps → Notifications (消息通知) shows the QQ and Telegram channels you have configured.

![The ChatOps audit log](../../guide/images/chatops/chatops-audit-stats.webp)

> Web UI → ChatOps → Audit log (操作审计) shows today's command count, the success rate and the latest records.

### Viewing the audit log

Besides commands and write operations from the app and MCP, the audit log records every delivery of a background notification: the daily report, sign-in, followed shows and subscriptions, login reminders, dead torrents, remote access and so on, with the channel, whether it was delivered, and why it failed (for example "QQ 通道无可用收件人", no recipient on the QQ channel, or a Telegram network timeout). A failed notification is retried with backoff; every attempt gets its own record and the last one says that it will not be retried. Credentials in the reason, such as a bot token or a cookie, are masked.

- The **Type** filter in the toolbar (类型) shows only notifications (消息通知) or only commands and API calls (命令与接口); the command column of a notification shows its source, such as daily report (每日战报), sign-in (签到) or followed show (追剧).
- The **Recent notifications** panel (最近的通知) on the Notifications page also shows why the undelivered ones failed.
- API: `GET /api/chatops/audit?category=notify|action` (`notify` returns only notification deliveries, `action` everything else).

---

## Notifications for new RSS items

Once a channel is set up, pt-tools can also tell you when an RSS feed brings in a new torrent:

- **all mode**: every new item (only the feed's own fields are used, with no extra request to the site)
- **filtered mode**: only when a filter rule matches (good for following a series or picking Blu-ray releases)
- **both mode**: both at once; when a filtered match arrives, it supersedes the all-mode notification for the same torrent

Quiet hours (HH:MM, which may span midnight), a 30-second digest that combines notifications, retries with exponential backoff and inline Telegram buttons (download now / ignore) are all supported.

Details → **[New-torrent notifications](chatops-rss-notify.md)**
