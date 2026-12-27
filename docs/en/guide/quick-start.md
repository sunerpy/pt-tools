# Quick start

This page walks through the first setup in order: sign in, add a downloader, sign in to your sites, create a brush task and confirm the first torrents. A brush task reads the site's torrent list with your site credentials and needs no RSS link; to download from RSS feeds as well, see section 6. If pt-tools is not installed yet, start with [Install](install.md).

## 1. Sign in and change the password

Open `http://your-server:8080`, sign in with the initial account (see "Signing in for the first time" in [Install](install.md)), then change the password under System → Change password (系统 → 修改密码).

## 2. Add a downloader

1. Open Downloads → Downloader settings (下载 → 下载器设置) and choose Add downloader (添加下载器).
2. Choose qBittorrent or Transmission and enter its web UI address, user name and password.
3. After saving, the Connectivity (连通性) column of the list shows whether pt-tools can reach it; the check button on the row runs the check again.
4. With more than one downloader, click the star to make your usual one the default.

Download folders, disk protection and the other options are described in [Configuration](../configuration.md).

## 3. Sign in to your sites

Open Sites → Site list (站点 → 站点列表), choose a site and fill in its credentials on the Credentials (凭据) tab. Sites sign in in different ways:

- **Cookie**: most NexusPHP sites. The [PT Tools Helper browser extension](browser-extension.md) syncs the cookie in one click once you are signed in to the site.
- **API key**: M-Team, for example.
- **Passkey**: Rousi Pro, for example (enter the site's personal API key; see [Cookies and API keys](get-cookie-apikey.md#getting-a-rousi-pro-personal-api-key)).

Where to find them is explained in [Cookies and API keys](get-cookie-apikey.md). When you fill in the credentials by hand, also turn on Enable site (启用站点) on the Overview (概览) tab of the site's page and click Save configuration (保存配置) at the top; syncing the cookie with the browser extension enables the site for you. After saving, the Status (状态) column of the site list shows whether the site can be reached.

When a site comes with several built-in addresses (GTKPW, for example), the Overview (概览) tab also has Preferred address (首选地址), which picks the address pt-tools uses for the site; the default is the first one. Only the site's built-in addresses can be chosen, and when the chosen address cannot be reached, pt-tools does not switch to another one. See [Supported sites](../sites.md#sites-with-several-addresses).

## 4. Create a brush task

A brush task picks fresh free torrents from a site's torrent list, pushes them to the downloader and removes them by rule once they have seeded enough. It needs no RSS link, so it also works while your account class cannot generate one yet. Before you turn it on, make sure the site's rules allow brushing, and check the site's requirements for H&R and seeding time.

1. Open Downloads → Brush tasks (下载 → 刷流任务), click New task (新建任务) and enter a Task name (任务名称).
2. Choose a site and a downloader. The Site (站点) drop-down lists enabled built-in sites only, so the site needs its credentials and Enable site (启用站点) turned on, as in the previous section.
3. The entry conditions take Free and 2x free torrents with at least 60 minutes of discount left and exclude H&R by default; they usually need no change.
4. Concurrent downloads (同时下载数) is 3 by default; adjust it to your downloader and bandwidth. Setting Total size (任务总体积) and Added per day (每天加入) as well (0, no limit, by default) keeps disk use and traffic under control.
5. Set the removal rules. A new task only removes torrents whose free period ends before the next check while they are still downloading; Seeded for N hours (做种满（小时）), Ratio reaches N (分享率达到), Average upload below N KB/s (平均上传低于（KB/s）) and No activity for N hours (没有活动（小时）) are 0, which means off. Fill in at least one, or finished torrents stay in the downloader.
6. Tick Enable after saving (保存后开启) and click Create (创建).

A brush task runs at its own check interval (10 minutes by default); it does not need RSS tasks (RSS 任务) in the status bar to be started. Every option is explained in [Seed boosting (brush tasks)](brush.md).

## 5. Confirm the first torrents

- In the task list on the brush tasks page, the Last run (上次运行) cell shows the round's result, such as "列表 50 个、符合条件 4 个、加入 2 个" (50 listed, 4 eligible, 2 added). Click it, or Run history (运行记录) in the actions, to see which list was read and which torrents were skipped and why.
- To skip the wait for the next round, click Run now (立即运行一轮) in the actions.
- Downloads → Downloader web UI (下载器 Web UI) shows each torrent's progress in the downloader itself.

## 6. Subscribe to RSS if you want to

RSS subscriptions are optional. Set them up when you want downloads that follow a feed, filter rules for particular releases, or prefer to brush through RSS.

1. On the site's page, open the RSS subscriptions (RSS 订阅) tab and add a feed.
2. Enter a name and the RSS link and choose a downloader; you can also choose a download folder, a check interval and filter rules.
3. Click RSS tasks (RSS 任务) at the left end of the status bar at the bottom (on a phone, the panel is under Me (我的) in the bottom tabs), click Start (启动) in the panel that opens, and turn on Start when the program starts (程序启动时自动运行) in the same panel. Auto-start is off by default; while it is off, RSS tasks have to be started by hand after every program start, including a container restart or an upgrade. While auto-start is off, feeds exist and RSS tasks are not running, a notice at the top of each page says RSS tasks are not running (RSS 任务没有运行).

> [!WARNING]
> A feed with no filter rules attached **downloads freeleech torrents only**. To follow a series or download torrents that are not free, create a filter rule under Rules → Filter rules (规则 → 过滤规则) first and turn off its Free only (仅免费) option if needed.

Every torrent pushed from RSS is listed under Downloads → Task list (任务列表) with its freeleech end time and push status; when a push fails, or nothing matched, System → Logs (运行日志) records the reason. How to find a site's RSS link and what each option does is covered in [RSS subscriptions](rss-subscription.md), the filter rule syntax and examples for TV series are in [Filter rules and TV series](filter-rules-tv-series.md), and what RSS tasks cover and when they do not run is explained in [Configuration](../configuration.md#starting-and-stopping-rss-tasks).

## 7. Back up the key

Copy `secret.key` from the data folder, together with the database, to another device. Without the key, saved cookies cannot be decrypted. Backing up and restoring are covered in [Upgrades and backups](upgrade.md).

## What next

- Subscribe to films and follow series, with finished downloads filed into your media library: under Media → Media library (媒体 → 媒体库), click Add (添加) next to Media library (媒体库) to create a library, and turn on Automatic organising (自动整理) under Organise settings (整理设置); turn on the Subscriptions (订阅) switch in Subscription settings (订阅设置) at the bottom of Media → Follow and subscribe (媒体 → 追剧与订阅); then, in Media → Explore (媒体 → 探索), click Subscribe (订阅) on a film or Follow (追剧) on a series. See [Follow and subscribe](media-subscribe.md) and [Media library organising](media-library.md).
- Seed the same data on several sites: [IYUU cross-seeding](reseed.md)
- Check and manage pt-tools from your phone: under System → Remote access (系统 → 远程访问), turn on Remote access (远程访问) and save, click Add device (添加设备) to show a QR code, and pair with Scan QR code in the app. See [Mobile app](mobile-app.md).
- Ask about your data and search for torrents in plain language: under System → AI assistant settings (系统 → AI 助手设置), pick a provider, enter the API key, pick a model, click Test connection (测试连接), turn on Enable AI assistant (启用 AI 助手) and save; then chat under Overview → AI assistant (概览 → AI 助手). See [AI assistant](assistant.md).
- See each day's state on one page: the home page you land on has the NAS overview, today's episodes and the things that need attention, and System → System check (系统 → 系统体检) checks the services and settings. See [Home page and system check](home-and-health.md).
- To get notifications and send commands from a chat app, go to ChatOps → Notifications (消息通知), click Add channel (添加通道) and choose [Feishu app bot](chatops-feishu.md#creating-the-bot-with-a-qr-code-recommended) (飞书应用机器人) or [WeCom AI bot](notify-channels.md#wecom-ai-bot) (企业微信智能机器人). Click Generate QR code (生成二维码), scan it with the corresponding mobile app and confirm. For initial WeCom setup, send `/help` as a private text message and [use the verification code to set an administrator](notify-channels.md#linking-your-account-and-testing-the-bot). To send commands, also link your account. For other options, see [WeCom self-built app](notify-channels.md#wecom-self-built-app) and the [ChatOps quick start](chatops-quickstart.md).
- Remove old torrents automatically when disk space runs low: [Auto-delete and disk protection](auto-cleanup.md)
- Get a reminder before an inactive account is disabled: [Login status and key backup](site-login-monitoring.md)
