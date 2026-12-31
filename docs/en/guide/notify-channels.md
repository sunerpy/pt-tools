# More notification channels

Besides [QQ](chatops-qq-napcat.md), [Telegram](chatops-telegram.md) and the [Feishu app bot](chatops-feishu.md), which also take commands, pt-tools can push notifications to these outbound-only channels: WeCom group bots, DingTalk group bots, Feishu (Lark) group bots, Bark, ServerChan (Server 酱) and ntfy. They only send; you cannot send commands from them. A [WeCom self-built app](#wecom-self-built-app) only sends by default, and takes commands too once Receive messages is turned on; a [WeCom AI bot](#wecom-ai-bot) takes commands and sends notifications over a long connection, without a public address.

In ChatOps → Notifications (消息通知), click Add channel (添加通道), choose the type, and enter a name and the settings. If you host Bark or ntfy yourself, enter the server address and credentials now. The channel is enabled on creation, and leaving the address blank sends notifications to the default public server. pt-tools encrypts credentials and hides them in the channel list.

Test messages use the saved channel settings. After changing credentials or recipients, click Save credentials (保存凭证) before Send test message (发送测试消息). If delivery fails, follow the troubleshooting steps for that channel and error. For a new WeCom AI bot, [set the recipient](#linking-your-account-and-testing-the-bot) first.

Settings are checked when you save. If one is malformed (for example, a webhook address that is not the service's address, or an ntfy topic containing `.`), nothing is saved and the message names the setting.

When sending:

- A response that is not the service's success response (for example, when the address points to another site) counts as a failed delivery and is retried under the usual notification retry rules.
- Redirects are not followed: a redirect counts as a failed delivery, so enter the address it points to.
- Local and private addresses (`127.0.0.1`, `192.168.x.x` and so on) are not used unless you allow them, and link-local addresses (including the cloud metadata address `169.254.169.254`) are never used.
- Error messages leave out webhook addresses, keys, tokens and passwords.

The Recent delivery stats (最近投递统计) card on the Notifications page shows sent / total per channel over the last 7 days. RSS notifications and background notifications (keep-alive reminders, check-ins, daily reports, dead torrents, subscriptions and library imports, remote access) all count; channel tests and command replies do not. The small text under each channel gives the count per source and says whether the rest failed, are waiting (held for quiet hours or for a retry), were canceled or replaced (canceled in the RSS notification log, or replaced by a later notification for the same torrent), or went over the RSS hourly limit. An RSS notification that cannot be sent right away goes to the retry queue and still counts as sent; the small text gives how many went to the retry queue and how many of those were sent later, are still retrying, or were given up.

The Recent notifications (最近的通知) card on the same page lists the latest 8, RSS and background notifications alike: the channel, the source, the notification's title (the torrent name for RSS notifications, after the site), the result and the number of attempts. This is the built-in title: with a message template, the title you receive follows the template, and RSS notifications combined into one message are still listed one by one here. The full RSS list, retries and cancels are in the RSS notification log (RSS 通知日志); a background notification that fails is retried after 1, 5 and 30 minutes, then after 2 and 6 hours.

## WeCom group bot

| Setting     | Meaning                                                                                           |
| ----------- | ------------------------------------------------------------------------------------------------- |
| Webhook Key | The part after `key=` in the bot address `https://qyapi.weixin.qq.com/cgi-bin/webhook/send?key=…` |

Messages are sent as Markdown. Error codes from WeCom (an invalid key, too many messages and so on) count as failed deliveries and are retried under the usual notification retry rules.

A group bot only posts to a group and cannot receive commands. To send to individual members, or to send commands and talk to the AI assistant in WeCom, use the [WeCom self-built app](#wecom-self-built-app) or the [WeCom AI bot](#wecom-ai-bot) below.

## WeCom self-built app

Create a self-built app (自建应用) in the WeCom admin console, and pt-tools uses it to send notifications to members of your organisation. With Receive messages (接收消息) turned on, members can also send commands to the app in WeCom and talk to the AI assistant; binding, allow lists, permissions and the audit log work as for QQ, Telegram and the Feishu app bot, see [ChatOps quick start](chatops-quickstart.md). It is a different channel from the group bot above: the self-built app sends to individual members, the group bot posts to a group.

### Creating the app

1. Sign in to the WeCom admin console as an administrator and create a self-built app under App Management (应用管理). Give it a name and an icon, and put the members who should receive notifications or send commands in its visibility scope (可见范围); members outside the scope receive nothing and cannot message the app.
2. Open the app's details page and note the AgentId and the Secret (the Secret is shown in the WeCom client). The Corp ID is at the bottom of My Company → Company Info (我的企业 → 企业信息).
3. On the app's details page, add the public IPv4 address pt-tools sends from to Trusted IPs (企业可信IP), see [Trusted IPs and a fixed outbound address](#trusted-ips-and-a-fixed-outbound-address) below.
4. In pt-tools, add a WeCom self-built app (企业微信自建应用) channel under ChatOps → Notifications (消息通知), fill in the settings and click Send test message (发送测试消息).

| Setting                                                                      | Description                                                                                                                                                                         |
| ---------------------------------------------------------------------------- | ----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Corp ID (企业 ID)                                                            | At the bottom of My Company → Company Info; starts with `ww`                                                                                                                        |
| AgentId                                                                      | The number on the app's details page                                                                                                                                                |
| Secret                                                                       | The Secret on the app's details page; enter the new one after resetting it                                                                                                          |
| Default members (默认成员, optional)                                         | Who gets notifications that name no recipient (the daily report, sign-in, followed shows…): member accounts (UserID), separated by `\|`; `@all` is everyone in the visibility scope |
| Default department IDs, default tag IDs (默认部门 ID, 默认标签 ID, optional) | Departments or tags to send to, as numeric IDs separated by `\|`                                                                                                                    |
| Message format (消息格式)                                                    | Text (the default), Markdown or text card, see [Sending](#sending) below                                                                                                            |
| Proxy address (代理地址, optional)                                           | Starts with `http://`, `https://` or `socks5://`, with host and port; when empty, the `HTTPS_PROXY` and `NO_PROXY` environment variables apply                                      |

A member's UserID is the Account (账号) field when you open the member under Contacts (通讯录) in the admin console. UserIDs are case-insensitive; pt-tools stores and compares them in lower case.

Once saved, the Corp ID and AgentId are read-only. When switching organisations or apps, create a new channel, check the member list and link accounts again so that a matching UserID cannot inherit an old account's permissions. You can rotate the Secret, Token or EncodingAESKey on the existing channel without losing account links. If you changed the channel's identity before upgrading, review its accounts on the ChatOps binding page and unlink any that no longer belong there.

### Trusted IPs and a fixed outbound address

WeCom accepts calls to a self-built app's API only from the addresses in Trusted IPs: apps created after 20 June 2022 must have them configured, and only fixed public IPv4 addresses are accepted.

- When the outbound address is not on the list, sending fails with error code `60020`, and the error message shows the source address WeCom saw: add it to Trusted IPs, and it takes effect after about a minute.
- A home broadband connection's public IP changes, and notifications stop when it does. Then enter a proxy with a fixed outbound address (for example an HTTP or SOCKS5 proxy on a cloud server) in Proxy address, and add that server's public IP to Trusted IPs.
- Only this channel uses its Proxy address; other channels are not affected. When it is empty, the `HTTPS_PROXY` environment variable decides whether a proxy is used.

### Sending

- Recipients: ChatOps replies go to the member who wrote; background notifications go to the default members, departments and tags; when all three are empty, they go to the first admin UserID, and failing that to the first linked account.
- Text and Markdown messages carry at most 2048 bytes each; longer ones are split at line breaks into several messages, at most 8 per notification, and anything beyond that is cut off with a note. A text card needs a link, so a notification without one is sent as text; the card's description carries at most 512 characters.
- Buttons and images are not sent. `<a` and `](` in torrent titles are replaced with full-width characters, so a title cannot fake a link.
- WeCom allows an app at most 30 messages a minute and 1000 an hour to the same member, and silently drops the rest. pt-tools therefore limits each member to 15 messages a minute (up to 10 in a quick burst): a member who appears in several recipient lists still has only this one allowance, and a send to several members goes out only when every one of them has allowance left. Sends to a department, a tag or `@all` are limited per group, because pt-tools does not know who is in it. A send that cannot get through within the limit counts as failed and is retried under the usual notification retry rules.
- Background notifications turn on WeCom's duplicate check (10 minutes): when a notification split into several messages fails halfway, the retry does not deliver the parts that already arrived a second time. Command replies and test messages skip the check, so sending the same command twice gets two replies.
- When some recipients are invalid (outside the visibility scope, or missing), WeCom still delivers to the rest, and pt-tools logs the invalid ones.
- When the Secret is wrong, pt-tools does not use it to request credentials again for 30 seconds: requesting them repeatedly with a wrong Secret makes WeCom block that IP for an hour.

Common error codes:

| Error code       | Cause                                                                 |
| ---------------- | --------------------------------------------------------------------- |
| `60020`          | The outbound address is not in Trusted IPs                            |
| `40001`, `40091` | The Secret is wrong, or belongs to another organisation or app        |
| `40013`          | The Corp ID is wrong                                                  |
| `40056`          | The AgentId is wrong                                                  |
| `81013`, `60011` | No recipient is valid, or they are outside the app's visibility scope |
| `45009`          | Too many calls; WeCom is throttling them                              |

### Receiving notifications in WeChat

Once a member follows the organisation's WeChat plugin (微信插件) in WeChat, the app's messages also appear in WeChat.

- WeChat shows text only: Markdown messages do not appear there. If you read them in WeChat, keep Message format at Text.
- When the app is set to "always open the home page in the micro workbench" (在微工作台中始终进入主页), WeChat receives only text messages, cut off after 20 bytes; turn that setting off to read the full text in WeChat.

### Receiving messages: commands and the AI assistant

1. In the WeCom admin console, open Receive messages → Set up API receiving (接收消息 → 设置 API 接收) on the app's details page and click Random (随机获取) to generate a Token and an EncodingAESKey. Do not save yet.
2. In the pt-tools channel settings, turn on Receive messages, enter the same Token and EncodingAESKey, put your own UserID in Admin UserID (管理员 UserID) and click Save credentials (保存凭证). After saving, the Callback address (回调地址) field shows the full address, like `https://<your address>/api/notify/wecom/callback/<random part>`; click Copy (复制).
3. Make the address reachable from the internet, since WeCom calls it from there. When pt-tools runs at home or on a private network, forward a public domain to pt-tools with a reverse proxy (Nginx, Caddy, or the one built into your NAS); forwarding only the `/api/notify/wecom/callback/` prefix is recommended, so the rest of the web UI stays off the internet. The address shown on the page starts with the address you opened the page at; with a reverse proxy, replace that start with the public address. HTTPS is recommended.
4. Back in Set up API receiving in the WeCom admin console, enter the callback address as the URL, keep the Token and EncodingAESKey from step 1 and the default XML data format, and save. WeCom sends a verification request right away and saves only after pt-tools answers it correctly.
5. Open the app in WeCom and send `/help`. Anyone not on the allow lists gets a reply with their UserID; an administrator adds it to Admin UserID or Allowed member UserID (允许的成员 UserID).
6. Link the account: link members on the allow lists directly on the ChatOps binding (ChatOps 绑定) page, or send `/bind <code>` in the app. From then on, commands, AI assistant conversations and the audit log work as for the other channels.

### How the callback address keeps others out

The callback address is the only address in pt-tools that works without signing in: WeCom does not send pt-tools' sign-in information when it pushes messages. The rest of the web UI and every other API still require signing in.

- The random part of the address is generated (256 bits) when Receive messages is turned on, stored encrypted in the channel settings, shown only on the channel's details page and masked in the logs. A wrong random part, a disabled channel and Receive messages being off all return 404, the same as an address that does not exist.
- Every request has to carry a signature WeCom computes with the Token, and the message is encrypted with the EncodingAESKey; once decrypted, it must name your Corp ID and this app's AgentId. Requests with a wrong signature, that do not decrypt, whose Corp ID or AgentId does not match, whose time differs from pt-tools' clock by more than 5 minutes, or whose body is larger than 64 KiB all get 403. Only WeCom, which knows the Token and the EncodingAESKey, can make pt-tools process a message.
- The same message is processed only once within 10 minutes: WeCom resends when it gets no response within 5 seconds, up to 3 times, and a captured request replayed later is not run again.
- Requests are rate-limited by source IP and by channel; the logs leave out message contents, the verification string, keys and the random part.
- The Token, the EncodingAESKey, the Secret and the random part are all stored encrypted, and the AI assistant cannot read them when it changes settings through the configuration interface; only pt-tools generates the random part, and one sent in a request is ignored.
- The time in each request has to match the clock of the machine pt-tools runs on, so keep that clock accurate (turn on NTP).
- Saving changes that turn off receiving, disable the channel or delete it immediately withdraws the callback. A failed save leaves the current address active. Turning receiving back on restores the same address unless you regenerated it. New settings start receiving when the channel reloads.
- If the address has leaked, or you want a new one, click Regenerate (重新生成) next to the Callback address (回调地址) on the channel's details page: pt-tools picks a new random segment, and once it is saved the old address returns 404 at once. Then open Receive messages → Set up API receiving (接收消息 → 设置 API 接收) on the app's details page in the WeCom admin console, change the URL to the new address and save (WeCom verifies it again); until you do, messages from members do not arrive. The Token and EncodingAESKey stay the same. When the AI assistant changes settings through the configuration interface, setting `config.regenerate_callback` to `true` does the same, and it cannot read the new address either.

### Limitations

- Only text messages are handled: images, voice, files, locations and events (such as entering the app) are ignored. Messages go between a member and the app only, never into groups.
- pt-tools acknowledges receipt and processes each member's messages in order, separately for each channel and app. During a reload, only the same app can take over after it is ready to reply. It checks the member list again. Any message already being processed may be interrupted. Queued messages expire if the app does not return within 2 minutes.
- Receiving messages works only with the XML data format.
- The callback address has to be reachable from the internet; when that is not possible, use this channel for notifications only. For a way that needs no public address, see the [WeCom AI bot](#wecom-ai-bot) below.

## WeCom AI bot

pt-tools opens a long connection to WeCom itself and sends and receives messages through a WeCom AI bot (智能机器人): members message the bot in a one-to-one chat, or @ it in a group, to send commands and talk to the AI assistant, and notifications are pushed through the same bot. No public address and no Trusted IPs are needed, so it also works when pt-tools runs at home or on a private network. Binding, allow lists, permissions and the audit log work as for QQ, Telegram and the Feishu app bot, see [ChatOps quick start](chatops-quickstart.md).

### AI bot or self-built app

|                                | AI bot                                                     | Self-built app                                                                                    |
| ------------------------------ | ---------------------------------------------------------- | ------------------------------------------------------------------------------------------------- |
| Connection                     | pt-tools opens a long connection to WeCom                  | Notifications call WeCom's API; commands need WeCom to call pt-tools' callback address            |
| Public address                 | Not needed                                                 | Needed for commands, through a reverse proxy                                                      |
| Trusted IPs                    | Not needed                                                 | A fixed public outbound IPv4 address is required                                                  |
| Who notifications can go to    | One-to-one chats and groups that have messaged the bot     | Members, departments and tags in the visibility scope, without messaging first                    |
| Groups                         | @ the bot in a group to send commands; pushes reach groups | Only between members and the app                                                                  |
| Receiving in the WeChat plugin | Not verified                                               | Text messages arrive, see [Receiving notifications in WeChat](#receiving-notifications-in-wechat) |
| Message format                 | Markdown                                                   | Text, Markdown or text card                                                                       |

Use the AI bot when you have no public address or your outbound address is not fixed. Use the [WeCom self-built app](#wecom-self-built-app) to notify people who have not messaged the bot, or to receive notifications in WeChat.

### Creating the bot

Sign in to the pt-tools web interface, go to ChatOps → Notifications (消息通知), click Add channel (添加通道) and select WeCom AI bot (企业微信智能机器人).

#### Scan to create (recommended)

1. Leave Scan to create (扫码一键创建（推荐）) selected and click Generate QR code (生成二维码).
2. Scan the code with the WeCom mobile app within 5 minutes. Check the organisation and confirm. Only scan a code you generated in pt-tools yourself and do not share screenshots of it.
3. Once authorised, pt-tools saves the Bot ID and Secret in encrypted form, creates the channel and enables it. **Scanning the code does not automatically add you as an administrator.** Wait for Connected (已连接) in the notification channel list, then [set the recipient](#linking-your-account-and-testing-the-bot).

If the code expires, generate another one. If you already confirmed on your phone, check the channel list and your bots in WeCom first to avoid creating a duplicate.

#### Enter the Bot ID and Secret

If you already have a bot configured for a long connection, skip to step 5.

1. Open the WeCom client, go to Workbench → AI bots (工作台 → 智能机器人) and click Create bot → Create manually (创建机器人 → 手动创建).
2. Choose API mode (API 模式), and on the API settings page choose Use long connection (使用长连接) as the connection method. The page shows the Bot ID and the Secret; note them.
3. Set the bot's visibility scope so it includes every member who will use it, and leave the rest at the defaults. API mode has no preview or debugging, so save straight away.
4. If you cannot choose Use long connection, request the permission from the super administrator as the page suggests, or ask an administrator to grant it under Smart Zone → AI bots → Permissions (智能专区 → 智能机器人 → 权限管理), API mode management (API 模式管理), in the admin console.
5. Return to the Add channel dialog in pt-tools, select Enter the Bot ID and Secret (填写 Bot ID 与 Secret), enter both values and save. Wait for Connected (已连接) in the notification channel list.

### Linking your account and testing the bot

**Send a private message first, then set the recipient.** This applies to both setup methods. Opening the chat alone does not enable notifications.

1. Send `/help` as a text message in a private WeCom chat with the bot. If the channel has no administrator and you are outside its allow list, the bot replies with your UserID and a **six-digit verification code**.
2. Sign in to pt-tools and open the channel details. Within **5 minutes**, find the code that matches your private reply and click Set as administrator (设为管理员) next to it. pt-tools saves your UserID automatically and reconnects. Existing administrators and the default chat remain unchanged. Keep the code private. If it expires or a channel reload invalidates it, send `/help` again in the private chat.
3. Wait for Connected (已连接) in the Notifications (消息通知) list. Check the recipient before clicking Send test message (发送测试消息). **Default chat (默认会话) takes precedence over the administrator.** A group chat ID sends the test there. If the field is empty, the first administrator is the preferred recipient.

**For notifications only**, enter your UserID in Default chat (默认会话（可选）), then click Save credentials (保存凭证) and test. No administrator or account link is required.

**To set an administrator manually**, copy your UserID exactly into Admin UserID (管理员 UserID) and click Save credentials (保存凭证). Use this option if the channel already has an administrator, you are on its allow list or you have no verification code.

**To send commands**, go to ChatOps binding (ChatOps 绑定), check the channel and account, click Link (绑定) and confirm. You can also send `/bind <binding code>` privately. The verification code is for administrator setup only. Linking requires a separate binding code if you use `/bind`. Every linked account currently has admin rights, so only link accounts you trust. Send `/help` again privately to check that the command list appears.

#### If a test message fails

- If **the test button is disabled** or you see **No recipient available (无可用收件人)**, set an administrator or save a default chat. Click Save credentials (保存凭证) after editing the recipient manually. Adding an allowed member alone does not select a recipient.
- If **the chat has never messaged the bot**, send a private message from the recipient account or @ the bot in the target group before testing again.
- If **the long connection is down**, give the bot time to reconnect after saving credentials. If the channel still shows Error (异常), check the Bot ID and Secret and make sure no other program is connected to the same bot.

#### Channel settings

| Setting                  | Description                                                                                                                                                                                                                               |
| ------------------------ | ----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Bot ID                   | The bot's identifier, filled in automatically when you scan the code                                                                                                                                                                      |
| Secret                   | The long-connection Secret, filled in automatically when you scan the code. The callback Token and EncodingAESKey cannot be used for long connections                                                                                     |
| Default chat (optional)  | Where notifications without a recipient (daily report, sign-in, follow-show…) are pushed: a member's UserID for a one-to-one chat, or a group's chat ID; when empty, they go to the first administrator, then to the first linked account |
| Admin UserID             | Members eligible for linking. Copy each case-sensitive UserID from the bot's reply and separate multiple IDs with commas                                                                                                                  |
| Allowed member UserID    | These members can also link their accounts and run admin commands once linked                                                                                                                                                             |
| Proxy address (optional) | Starts with `http://` or `socks5://` and includes host and port; the long connection reaches WeCom through it. When empty, the `HTTPS_PROXY` and `NO_PROXY` environment variables decide                                                  |

When the bot's creator is a super administrator of the organisation, the UserID in the reply is the member's account; otherwise WeCom gives an encrypted UserID. Either way, enter it exactly as the bot's reply shows it.

Once saved, the Bot ID is read-only. To switch bots, create a new channel and link accounts again. You can rotate the Secret on the existing channel without losing account links. If you switched bots before upgrading, review the existing links. Complete multi-step commands in the chat where you started them, as described in [ChatOps quick start](chatops-quickstart.md).

### Pushing notifications

- WeCom lets the bot push only to chats in which someone has messaged the bot. pt-tools records the one-to-one chats and groups that have messaged the bot (in the database, so they survive restarts) and pushes only to those; when a chat has not messaged the bot, nothing is sent and the delivery result says why.
- When the default chat is a group, @ the bot in that group once first. The group's chat ID is in pt-tools' log: when someone @s the bot in the group, the "received message" (收到消息) line shows `chatid=…`.
- ChatOps replies use WeCom's reply message and go to the chat where the command came from (within 24 hours of receiving it); when WeCom does not accept the reply, pt-tools pushes it to the same chat instead.
- Messages are sent as Markdown, at most 20480 bytes each; longer ones are split at line breaks, up to 8 messages per notification, and the rest is cut off with a note. Buttons and images are not sent; the link goes on the last line. `](` and angle-bracket tags in torrent titles are replaced with full-width characters, so a title cannot fake a link or hide the text.
- WeCom allows 30 messages a minute and 1000 an hour per chat, replies and pushes together. pt-tools limits each chat to 15 messages a minute (up to 10 in a quick burst); a send that cannot get through within the limit counts as failed and is retried under the usual notification retry rules.

### Receiving messages and the connection

- Text messages, and the text in mixed text-and-image messages, go to ChatOps. WeCom turns voice messages in private chats into text before sending them to pt-tools, and they are handled like text (a message starting with `/` is a command, anything else goes to the AI assistant); when no text comes out, the bot replies that it did not catch it. Images, files and video get a reply saying only text and voice are handled. In groups, only messages that @ the bot reach pt-tools, and the leading "@bot name" is removed.
- People outside the allow lists receive their UserID in a private reply. The bot sends this standard reminder at most once every 10 minutes per person. To set the first administrator, send `/help` as a private text message to obtain a verification code. The bot does not reply to people outside the allow lists in groups.
- The first time each day that someone on the lists opens the private chat with the bot, it replies "pt-tools 已连接：发 /help 查看命令，也可以直接用文字或语音提问。" (pt-tools is connected: send /help for the commands, or ask directly in text or voice). This answers WeCom's enter-chat event, which can be answered only within 5 seconds; if that is missed nothing is sent. People not on the lists get no reply when they open the chat.
- Each channel, Bot ID, conversation and member has a separate queue. A reload can interrupt a message in progress. The same bot resumes queued messages once it can reply, checking the member list again. Its queue expires if the bot does not return within 2 minutes. Other bots keep their own queues.
- pt-tools sends a heartbeat every 30 seconds and reconnects when nothing arrives from WeCom for 75 seconds; after a disconnect it waits before connecting again, from about 2 seconds, doubling up to about 2 minutes.
- When the Bot ID or the Secret is wrong, WeCom refuses the connection and the channel shows Error (异常); pt-tools waits about 1 minute, doubling up to about 10 minutes, before trying again. After correcting them, clicking Save credentials reconnects at once.
- A bot can have only one long connection at a time: when something else (another pt-tools, or a program such as OpenClaw) connects with the same bot, WeCom drops pt-tools' connection. pt-tools then does not reconnect by itself (reconnecting would drop the other side, and the two would keep taking it from each other) and the channel shows Error; once nothing else uses the bot, click Save credentials in the channel settings to reconnect. When two channels in one pt-tools use the same bot, only the one that started first connects, and the other shows Error.
- The bot's API mode has a single connection method: switching it to the callback-address mode (设置接收消息回调地址) in WeCom stops the long connection.

### Limitations

- Whether the bot's messages arrive in the WeChat plugin has not been verified; to receive notifications in WeChat, use the [WeCom self-built app](#wecom-self-built-app).
- Only text and voice are handled (voice through the text WeCom transcribes; pt-tools does not download the audio): images, files and video are not, and neither are messages forwarded by the smart assistant (智能助理) or channels (频道).
- No template cards; AI assistant answers are sent in one piece when they are finished, not word by word.
- Pushes only reach chats that have messaged the bot.

## DingTalk group bot

| Setting                   | Meaning                                                                                                               |
| ------------------------- | --------------------------------------------------------------------------------------------------------------------- |
| Webhook address           | The full address copied from the bot settings; only `https://oapi.dingtalk.com/robot/send?access_token=…` is accepted |
| Signing secret (optional) | The secret starting with `SEC` when the security setting is signing (加签)                                            |
| Message format            | Markdown (default) or plain text                                                                                      |

DingTalk requires at least one security setting per bot: with signing, enter the secret here; with custom keywords, every message must contain one of the keywords (for example in the notification content), or DingTalk rejects it; with an IP allowlist, add the public IP pt-tools sends from.

## Feishu (Lark) group bot

| Setting                   | Meaning                                                                                                                                     |
| ------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------- |
| Webhook address           | The address copied from the bot settings; only `https://open.feishu.cn/open-apis/bot/v2/hook/…` is accepted (`open.larksuite.com` for Lark) |
| Signing secret (optional) | Enter it when signature verification (签名校验) is on                                                                                       |

The signature uses the current time; Feishu rejects messages when the clock of the machine running pt-tools is more than an hour off.

A group bot only sends notifications and cannot receive commands. To send commands and talk to the AI assistant from Feishu, use the [Feishu app bot](chatops-feishu.md): a custom app that you can [create by scanning a QR code](chatops-feishu.md#creating-the-bot-with-a-qr-code-recommended), which receives messages over a long connection and can also send background notifications.

## Bark

| Setting                                | Meaning                                                                                                            |
| -------------------------------------- | ------------------------------------------------------------------------------------------------------------------ |
| Device Key                             | The part of the push address in the Bark app, `https://api.day.app/<Device Key>/…`                                 |
| Server address (optional)              | `https://api.day.app` by default; your own address for a self-hosted bark-server                                   |
| Allow private addresses (允许内网地址) | Turn on when your server is on this machine or your LAN (such as `192.168.x.x` or Docker on a NAS); off by default |
| Group, sound (optional)                | The group and sound of the notification in Bark                                                                    |

## ServerChan

| Setting | Meaning                                                                                                      |
| ------- | ------------------------------------------------------------------------------------------------------------ |
| SendKey | Both the Turbo `SCT…` keys and the ServerChan³ `sctp…` keys work; pt-tools picks the address from the format |

ServerChan titles are limited to 32 characters; a longer title is shortened and the full title goes on the first line of the message.

## ntfy

| Setting                                          | Meaning                                                                 |
| ------------------------------------------------ | ----------------------------------------------------------------------- |
| Topic                                            | Letters, digits, `-` and `_`, up to 64 characters                       |
| Server address (optional)                        | `https://ntfy.sh` by default; your own address for a self-hosted ntfy   |
| Allow private addresses (允许内网地址)           | Turn on when your server is on this machine or your LAN; off by default |
| Access token / user name and password (optional) | One of them when the server has access control on                       |
| Priority (optional)                              | 1 lowest, 5 highest, 0 for the server default                           |

Topics on the public `ntfy.sh` server have no password, and anyone who knows the name can subscribe: pick a name that is hard to guess, or use your own server with access control.

## Message templates

You can write your own title and body for each kind of notification, and every notification channel (QQ, Telegram, the group bots, Bark and the others) sends it that way. In ChatOps → Message templates (消息模板), pick an event, fill in Title template (标题模板) or Body template (正文模板), and click Save (保存). A field left empty uses the built-in text; Restore default (恢复默认) goes back to the built-in wording. Replies to ChatOps commands and the messages the AI assistant sends in a channel can be changed too; see [Command and AI assistant replies](#command-and-ai-assistant-replies) below.

Templates use Go template syntax: a variable is written like `.site` inside two pairs of curly braces and is replaced by its value; `if` is a condition and `range` loops over a list. Variables (变量) on the page lists every variable the event has, and clicking one inserts it at the cursor; Preview (预览（示例数据）) renders the template with sample data as you type; Built-in (内置的样子) shows what is sent when you change nothing.

Examples: a single line for an RSS item that matches a filter rule, and an attendance summary that lists only the sites that failed.

```text
{{.site}} | {{.torrent_title}} | {{.size}}{{if .free}} | free, {{.free_remaining}} left{{end}}
```

```text
{{.day}} sign-in: {{.signed}} done, {{.failed}} failed
{{range .items}}{{if eq .status "failed"}}· {{.site}}: {{.message}}
{{end}}{{end}}
```

Every event has these variables: `event` (event type), `event_name` (event name), `time` (local time such as `2026-10-12 08:00:00`), `timestamp` (Unix seconds), `title` and `text` (the built-in title and body, which your template can reuse). The main variables of each event:

| Event                                                             | Main variables                                                                                                                                                                                                                                                                                                                                                                                                                                                          |
| ----------------------------------------------------------------- | ----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `rss.new` new RSS item                                            | `site`, `rss`, `torrent_title`, `torrent_id`, `link`, `published`                                                                                                                                                                                                                                                                                                                                                                                                       |
| `rss.matched` RSS item matched a filter rule                      | the same, plus `subtitle`, `size`, `size_bytes`, `free`, `free_end`, `free_remaining`, `rule`, `seeders`, `leechers`, `has_hr`                                                                                                                                                                                                                                                                                                                                          |
| `rss.digest` combined RSS notification                            | `count`, `items` (each with `title`, `site`, `torrent_title`, `torrent_id`)                                                                                                                                                                                                                                                                                                                                                                                             |
| `subscribe.downloaded` subscription download                      | `subscription`, `media_type`, `year`, `season`, `episodes`, `torrent_title`, `site`, `quality`, `poster`                                                                                                                                                                                                                                                                                                                                                                |
| `media.followshow.found` followed show updated                    | `subscription`, `season`, `episodes`, `torrent_title`, `site`, `quality`, `version`, `poster`                                                                                                                                                                                                                                                                                                                                                                           |
| `media.followshow.waiting` followed show waiting                  | `subscription`, `subscription_id`, `season`, `episodes`, `version`, `days`                                                                                                                                                                                                                                                                                                                                                                                              |
| `media.followshow.missing` missing episodes                       | `subscription`, `subscription_id`, `season`, `episodes`, `days`, `sites`                                                                                                                                                                                                                                                                                                                                                                                                |
| `media.followshow.failed` followed show failing                   | `subscription`, `season`, `fails`, `error`                                                                                                                                                                                                                                                                                                                                                                                                                              |
| `media.calendar.today` today's updates                            | `day`, `count` (entries), `in_library` (of them in the library), `items` (each with `title`, `media_type`, `season`, `episode`, `name`, `air_time`, `state`, `state_label`)                                                                                                                                                                                                                                                                                             |
| `subscribe.douban_failed` Douban wish list fetch failed           | `source`, `fails`, `error`                                                                                                                                                                                                                                                                                                                                                                                                                                              |
| `media.organized` organized into the library                      | `name`, `media_type`, `episodes`, `files`, `quality`, `library`, `torrent`, `poster`                                                                                                                                                                                                                                                                                                                                                                                    |
| `media.playback` media server playback                            | `server`, `user`, `action` (`start`, `stop`), `action_label`, `name` (the title; episodes include season, episode and episode title), `media_type`, `season`, `episode`, `device`, `client`                                                                                                                                                                                                                                                                             |
| `site.login_expiring` site account about to be disabled           | `site`, `tier`, `days_remaining`, `last_active`, `days_since_active`, `access_stale`                                                                                                                                                                                                                                                                                                                                                                                    |
| `site.probe_failed` site probe failed                             | `site`, `status`, `status_label`, `since`, `advice`, `diagnosis`                                                                                                                                                                                                                                                                                                                                                                                                        |
| `site.probe_recovered` site probe recovered                       | `site`, `probed_at`                                                                                                                                                                                                                                                                                                                                                                                                                                                     |
| `site.login_test` login reminder test                             | `site`, `tier`, `days_remaining`, `last_active`                                                                                                                                                                                                                                                                                                                                                                                                                         |
| `attendance.daily` sign-in results                                | `day`, `signed`, `failed`, `items` (each with `site`, `status`, `status_label`, `message`)                                                                                                                                                                                                                                                                                                                                                                              |
| `report.daily` daily report                                       | `day` (the day covered), `scope` (the period: `previous_day` or `today`), `uploaded`, `downloaded`, `uploaded_bytes`, `downloaded_bytes`, `bonus`, `items` (per site)                                                                                                                                                                                                                                                                                                   |
| `downloader.dead_torrents` dead torrents                          | `downloader`, `count`, `size`, `size_bytes`, `items` (each with `name`, `size`, `size_bytes`)                                                                                                                                                                                                                                                                                                                                                                           |
| `downloader.free_end_pause_failed` free-end pause failing         | `site`, `torrent_title`, `downloader`, `free_end`, `failures`, `error`                                                                                                                                                                                                                                                                                                                                                                                                  |
| `ratio_guard.tripped` ratio guard tripped                         | `site` (site ID), `site_name`, `signal` (`billable` or `ratio_drop`), `signal_label`, `reason`, `window_hours`, `billed`, `expected`, `unexplained` (with the byte counts `billed_bytes`, `expected_bytes`, `unexplained_bytes`), `threshold`, `ratio_before`, `ratio_now`, `ratio_adjusted`, `drop_pct`, `stopped_entrances`, `paused`, `pause_pending`, `missing_downloaders`, `tripped_at`, `resume_hint`; see [Ratio guard](ratio-guard.md#notifications-and-audit) |
| `ratio_guard.resumed` ratio guard resumed                         | `site`, `site_name`, `tripped_at`, `resumed_by`, `resume_torrents`, `resumed`, `resume_pending`, `gone`, `kept`                                                                                                                                                                                                                                                                                                                                                         |
| `torrent.free_watch.pushed` free now, pushed                      | `site`, `torrent_title`, `torrent_id`, `downloader`, `size`, `free_end`, `free_remaining` (these two are empty for permanent free, when the push became a cross-seed, or when `push_error` is true), `push_error` (push got an error but the torrent was added; may still be paused)                                                                                                                                                                                    |
| `torrent.free_watch.expired` wait for free ended                  | `site`, `torrent_title`, `torrent_id`, `days` (how many days it waited), `saw_free` (it was free at some point but never got pushed)                                                                                                                                                                                                                                                                                                                                    |
| `torrent.free_watch.failed` wait for free stopped                 | `site`, `torrent_title`, `torrent_id`, `fails`, `error` (the last reason)                                                                                                                                                                                                                                                                                                                                                                                               |
| `torrent.free_watch.round` waits that ended or stopped this round | `expired`, `failed`, `count`, `items` (each with `site`, `torrent_title`, `torrent_id`, `kind`, `kind_label`, `error`), `items_more`; only waits registered in bulk, through the API or by a search subscription are combined here                                                                                                                                                                                                                                      |
| `reseed.round` cross-seeding round result                         | `run_id`, `trigger`, `status`, `status_label`, `hashes`, `candidates`, `created`, `failed`, `gone`, `skipped`, `iyuu_calls`, `duration`, `stopped`, `summary`                                                                                                                                                                                                                                                                                                           |
| `remote.paired` new device paired                                 | `device`, `permission`                                                                                                                                                                                                                                                                                                                                                                                                                                                  |
| `system.backup_failed` backup failed                              | `dir`, `error`, `last_ok` (time of the last successful backup; empty if none succeeded)                                                                                                                                                                                                                                                                                                                                                                                 |
| `test` channel test                                               | `channel`                                                                                                                                                                                                                                                                                                                                                                                                                                                               |

The daily report's variables cover the totals and the per-site figures; the login problems, ratio guard, sign-in, brushing, cross-seeding and followed-show parts are only in `text`. For round results see [IYUU cross-seeding notifications](reseed.md#notifications). Lists hold at most 100 entries; the number left out is in `items_more`.

Functions: the comparisons `eq`, `ne`, `lt`, `le`, `gt` and `ge` (integers and decimals compare directly), `default` (a fallback for empty values), `truncate` (cuts to a number of characters and adds "…"), `contains`, `hasPrefix`, `hasSuffix`, `replace`, `upper`, `lower`, `trim`, `bytes` (writes a byte count as `15.00 GB`), `date` (formats a time with a Go layout), `printf` and `json` (writes a JSON literal). Examples:

```text
{{if gt .seeders 10}}popular{{end}}
{{.rule | default "none"}}
{{.text | truncate 100}}
{{if contains "2160p" .torrent_title}}4K{{end}}
{{bytes .size_bytes}}
{{date "01-02 15:04" .timestamp}}
{{printf "%.1f" .bonus}}
```

Saving renders the template once with sample data: a misspelled variable or a syntax error is not saved, and the message says which line is wrong. So that templates cannot slow notifications down, there are a few limits: `range` only loops over list variables, at most two levels deep, and a two-level loop can only hold a few simple actions; a template can declare up to 64 variables; a template can be up to 8 KB; a rendered title up to 1 KB and a body up to 16 KB; `printf` widths and precisions go up to 256, without the `*` and `[n]` forms; a function's arguments together, and its result, can be up to 64 KB, and all the function calls in one render can handle up to 4 MB in total. If rendering still fails when sending, or produces nothing, that notification goes out with the built-in text, so a broken template never stops notifications.

Telegram messages are sent as plain text, so HTML or Markdown in a template shows up as written.

### Command and AI assistant replies

What pt-tools replies when you send a command in Telegram, QQ and the other channels, and the messages the AI assistant sends there, can be rewritten with templates as well. They are in the ChatOps command replies (ChatOps 命令回复) and AI assistant replies (AI 助手回复) groups on the Message templates page and have a body template only. A reply goes back only to the channel the message came from, so a webhook never receives it; one template applies to every binding, whatever its reply language.

| Event                          | Used for                                                                                                                 | Main variables                                                                                                                                                                    |
| ------------------------------ | ------------------------------------------------------------------------------------------------------------------------ | --------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `reply.status` status overview | `/status`                                                                                                                | `tasks`, `running`, `items` (each downloader: `name`, `type`, `healthy`)                                                                                                          |
| `reply.torrents` torrent list  | `/torrents <downloader>`                                                                                                 | `downloader`, `total`, `items` (up to 20: `name`, `state`, `progress`, `size`, `size_bytes`), `items_more`                                                                        |
| `reply.sites` site list        | `/sites`                                                                                                                 | `count`, `items` (`name`, `status`, `enabled`)                                                                                                                                    |
| `reply.site_info` user info    | `/sites <site>`                                                                                                          | `site`, `user`, `uploaded`, `downloaded`, `uploaded_bytes`, `downloaded_bytes`, `ratio`, `bonus`, `class`                                                                         |
| `reply.tasks` RSS jobs         | `/tasks`                                                                                                                 | `count`, `running`, `items` (`site`, `rss`, `state`)                                                                                                                              |
| `reply.signin` sign-in         | `/signin`                                                                                                                | `signed`, `failed`, `items` (`site`, `status`, `status_label`, `message`)                                                                                                         |
| `reply.version` version        | `/version`                                                                                                               | `version`, `build`, `commit`, `update_checked`, `has_update`, `latest`                                                                                                            |
| `reply.help` command list      | `/help`                                                                                                                  | `items` (`name`, `description`, `admin`)                                                                                                                                          |
| `reply.subs` subscriptions     | `/subs`                                                                                                                  | `count`, `items` (up to 20: `id`, `title`, `status`, `progress`, `next_search`), `items_more`                                                                                     |
| `reply.today` today's updates  | `/today`                                                                                                                 | `day`, `count`, `in_library`, `items` (as in `media.calendar.today`; the reply text lists up to 30)                                                                               |
| `reply.other` other replies    | everything else: results of the other commands, failed commands, and the not bound / not allowed / unknown command hints | `command` (the command name without `/`), `ok` (whether it worked)                                                                                                                |
| `assistant.reply` AI assistant | messages from the AI assistant                                                                                           | `kind` (`answer`, `notice`, `confirm` for an action to confirm, `timeout` for a confirmation that timed out, `status` for the immediate reply to a message), `summary`, `expires` |

The common variable `text` is the built-in reply, and `event`, `time` and the rest work as usual; replies have no title, so `title` is empty. When a command does not work (bad arguments, a service that is not available, an error), the reply uses `reply.other` with `ok` set to false, including the query commands above.

Examples: mark the replies that did not work, list only the downloaders `/status` cannot reach, and put "🤖" in front of the assistant's answers while leaving its other messages alone.

```text
{{if not .ok}}❌ {{end}}{{.text}}
```

```text
{{.running}}/{{.tasks}} RSS jobs running{{range .items}}{{if not .healthy}}
⚠️ {{.name}} is unreachable{{end}}{{end}}
```

```text
{{if eq .kind "answer"}}🤖 {{end}}{{.text}}
```

A long reply is sent as several messages: up to 3,500 characters each and at most 4 of them, with a note when the rest is left out. The assistant's answer, too, goes through the template before it is split, so a header or footer the template adds appears once. The body of a command or assistant reply can be up to 64 KB; the other limits are the same as for notifications, and a reply whose template fails or renders empty is sent with the built-in text.

## Custom webhook

The generic Webhook channel sends notifications to your own services, such as n8n, Home Assistant, Discord, Slack, Gotify or PushPlus. In the channel's settings, the "Request" part lets you change:

- Method: POST (default), PUT, PATCH or GET. GET has no body.
- Body format: JSON (default), plain text, form, or custom (put `Content-Type` in the headers). When the headers contain `Content-Type`, the header wins.
- Body template: the same syntax and variables as [message templates](#message-templates), plus `channel` (the channel name). The title and text are the ones after message templates. To put text into JSON, use the `json` function, which adds the quotes and escapes:

  ```text
  {"content": {{json .title}}, "site": {{json .site}}}
  ```

- Presets: Discord, Slack, Gotify, PushPlus, Home Assistant, n8n (every variable flattened into one JSON object), plain text and form. A preset only fills in a starting point that you can edit, and shows what that service's address usually looks like. For PushPlus, replace "你的 token" in the body with your own token.
- Address: the path and query can contain a template too; the host name cannot, and the rendered address must keep the scheme and host written in the template. For example:

  ```text
  https://example.com/hook?site={{urlquery .site}}
  ```

With an empty body template, the channel sends the fixed JSON: `event_type` (always `notification`), `title`, `text`, `link`, `payload`, and `event` (the event `type`, its `time`, and all of its variables in `fields`). The fixed JSON sent by 0.48.0 has no `event`, and the other fields are the same: after upgrading from 0.48.0, receivers that read fields are not affected, and receivers that compare the whole body need updating.

A webhook receives every kind of notification, so saving renders the templates once with the sample data of each event: a misspelled variable, or a JSON body that does not render to valid JSON, is not saved, and the message names the event and the line. Variables that only some events have are empty or 0 in the others. "Preview with sample data" lets you pick an event and see the rendered request without sending it.

With an HMAC secret, the `X-PT-Signature` header is the Base64-encoded HMAC-SHA256 of the body actually sent. Only a 2xx response counts as delivered; any other status is retried under the notification retry rules. Redirects are not followed: a redirect counts as a failure, so enter the final address. At most the first 64 KB of a response is read.

Many services answer 200 even on errors and put the error in the response. For those, fill in the success condition: after a 2xx it is rendered against the response, and only the result `true` counts as delivered; `false` or an empty result is a failure, and any other text is used as the failure reason (tokens, header values and the HMAC secret we sent are replaced with `***` if the response echoes them). Variables: `status` (the status code), `body` (the raw response, up to the first 64 KB) and `json` (the parsed response when it is JSON; fields read as zero values otherwise). The PushPlus, Gotify and Slack presets include a success condition. The editor lets you paste a response to see whether it counts as success. Example:

```text
{{if eq .json.code 0}}true{{else}}{{.json.msg}}{{end}}
```

This channel is meant for your own services and may reach loopback and private addresses. Error messages and logs leave out the query part of the address and the body.
