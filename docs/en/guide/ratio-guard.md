# Ratio guard

The ratio guard checks each site's billed download: when the download the site records is far above what pt-tools can account for, or the ratio falls fast once the accounted part is taken out, it stops every new download for that site, pauses the site's torrents that are still downloading and notifies you at once. After it trips, you check the cause and resume by hand. It is on by default, for new installs and for upgraded ones.

## Why it is needed

Brush tasks, RSS and Wait for free (等免费) mostly download free torrents, and the download of a free torrent does not count towards the site's download. When a site bills you by mistake, that assumption no longer holds, while pt-tools keeps adding torrents and nothing looks wrong.

A case that did happen: a site took the IP address a user connected from for a seedbox, and billed free torrents at 100 %. Everything pt-tools downloaded was free, yet the account gained about 1.4 TiB of billed download a day, more than twenty TiB in two weeks. The user statistics page showed the download growing, but nothing warned about it, and by the time it was noticed the ratio had dropped a long way.

The ratio guard is meant for this: when the site's billed download and pt-tools' estimate disagree, it stops first and waits for you to check.

## How it decides

### The two sides

- **What the site records**: the upload and download in the site's user information. Each time the user information is refreshed and saved (login probes, manual syncs, the sync after a web login, and the guard's own refreshes described below), pt-tools keeps a sample. When the upload or download was carried over from the last time (not read this time), no sample is kept.
- **What pt-tools estimates**: pt-tools reads the downloaded bytes of every torrent in every enabled downloader, gives the new download in a period to the site the torrent belongs to, and splits it into billed and free by the torrent's discount at that moment:
  - permanently free, or free and before its end time: not billed;
  - free but expired, or not free: billed by the discount (half for 50 %, all of it once a free period has ended);
  - discount unknown, or no pt-tools push record (a torrent you added yourself in the downloader, or another program added): billed in full. Torrents pushed by hand from the web UI carry no discount information and are also billed in full; this only makes the guard less likely to trip, never more.
- Which site a torrent belongs to comes from pt-tools' push and brush records first, then the tracker, then a category or tag equal to a site name; a torrent that matches none of them counts for no site. Cross-seeds and transfers use data already on disk, download almost nothing and need no special case.

### The two signals

Each check compares the current sample with the sample at the start of the window (the baseline). The window is 24 hours by default: the baseline is the newest sample at least 24 hours old; with less than 24 hours of data it is the earliest sample, which must be at least 6 hours old, otherwise there is no decision this time.

- **Site billed increase** = the site's download now − the baseline's;
- **pt-tools estimate** = the billed download pt-tools estimated over the period;
- **Unexplained billed download** = site billed increase − pt-tools estimate.

Either signal trips the guard:

1. **Billed download anomaly (计费下载异常)**: the unexplained billed download reaches 50 GiB (default). In the seedbox case above the pt-tools estimate is about 0 and the site bills about 1.4 TiB more a day, so the first check trips. Paid torrents you download normally are part of the pt-tools estimate and cause no false alarm.
2. **Abnormal ratio drop (分享率异常下降)**: baseline ratio = baseline upload ÷ baseline download; the ratio with the accounted part taken out = upload now ÷ (download now − pt-tools estimate). It trips when the second is at least 15 % (default) below the first and there is some unexplained billed download. This signal is for small accounts, where 50 GiB is too much. For example, a baseline upload of 100 GiB and download of 40 GiB (ratio 2.50); in 24 hours the site's download grows by 10 GiB, of which pt-tools estimates 2 GiB, and the upload grows by 1 GiB. With the accounted part taken out the ratio is 101 ÷ 48 ≈ 2.10, a drop of about 15.8 %. The unexplained 8 GiB is below 50 GiB, so this signal is the one that trips.

### It watches how fast the ratio falls, not how low it is

The ratio guard never stops because a ratio is below some value. A low ratio is often exactly when you need brushing to bring it back up; during a site's low-ratio warning period, stopping the brush tasks only makes it harder to recover (for the site's low ratio notice, see the [research notes on the low ratio notice](https://github.com/sunerpy/pt-tools/blob/main/docs/design/low-ratio-notice.md), in Chinese). So both signals only look at billed download that appeared in the period and cannot be accounted for; an account whose ratio has always been low, with no unusual download, does not trip.

### When there is no decision

- Less than 6 hours of data: a newly added site, a fresh install of pt-tools, or a guard that was resumed recently.
- The site's figures went back: the download or the upload became smaller (the site corrected its data, bonus points were exchanged for download, and so on).
- The site's download is 0. When the baseline download is 0 the ratio is infinite; only the ratio signal is skipped, and the billed download anomaly is still checked.
- An enabled downloader could not be read this time: its download is added the next time it is read, so the pt-tools estimate may be too low, and there is no decision. When a site has had an unread downloader for 6 hours in a row, the check goes ahead with what was read, and a trip notification names the downloaders that were not read and says the estimate may be too low.
- The guard is turned off, or turned off for this site.

### How often it checks

Login probes run only every 6 hours; in the seedbox case about 350 GiB piles up between two of them, which is too slow. So while the guard is on, pt-tools also refreshes the user information of sites with a download entry (an enabled brush task, RSS, a Wait for free entry or a subscription being followed; a subscription not limited to some sites counts for every enabled site) at the check interval, every hour by default, through the site's own rate limit. Sites whose login probe is set to manual or disabled are refreshed too. Sites with no download entry are not refreshed separately, and are still checked when a login probe or manual sync refreshes them.

In the background, pt-tools looks every 5 minutes for sites that have reached their interval, the first time 90 seconds after it starts. A site that is being probed or signed in is left to the next look; a site whose refresh failed waits a full interval before the next try.

## What stops when it trips

Once a site trips, every entry that would start a new download from it stops; cross-seeding and transfers use existing data and go on as usual.

| Entry                                                         | After a trip                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                        |
| ------------------------------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| [Brush tasks](brush.md)                                       | Each round still takes samples and removes torrents by the removal rules, but reads no list, adds nothing and replaces nothing; the run record says 分享率保护已停止加种 (the ratio guard stopped adding). The task's switch is left as it is. Smart replacement checks before removing an old torrent and removes nothing after a trip. When an off-hours period ends, torrents the brush task paused stay paused until the round after the guard is resumed. Torrents of a brush task that the guard paused are not removed by the "no activity for N hours" rule |
| [RSS](rss-subscription.md)                                    | Every round of this site's RSS is skipped: the feed is not read and staged torrents are not pushed, and the RSS task status says so. Rules that only notify read no new torrents in that round either, so they send nothing. Staged torrent files are kept and pushed after the guard is resumed; those older than the staged torrent retention (暂存种子保留时长) are cleaned up as usual                                                                                                                                                                          |
| [Wait for free (等免费)](torrent-search.md#waiting-for-free)  | Does not read the site or push, keeps waiting at its recheck interval, and does not count a failure                                                                                                                                                                                                                                                                                                                                                                                                                                                                 |
| [Follow and subscribe](media-subscribe.md)                    | Searching goes on (a search downloads nothing); choosing leaves out this site's results and picks another site. When every matching result is on tripped sites, nothing is downloaded this round; it counts as waiting, not as a failure                                                                                                                                                                                                                                                                                                                            |
| Pushes from the web, the mobile app, MCP and the AI assistant | Refused, with the message that the site's ratio guard has tripped and new downloads are stopped, and how to resume. There is no "push anyway": resume the guard first. A push that finds the same data elsewhere and becomes a cross-seed goes ahead                                                                                                                                                                                                                                                                                                                |
| Push buttons in RSS notifications                             | Refused in the same way, with the reason                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                            |
| [qB-compatible entrance](qbit-compat.md)                      | This site's torrents are not added; when every torrent in a request is stopped, the answer is `Fails.`. When an outside program (Sonarr, MoviePilot and so on) starts torrents, the ones the guard is holding are skipped and the rest start, and the answer is still success, as qBittorrent's would be; when the guard's pause records cannot be read, none are started                                                                                                                                                                                           |
| Adding a torrent in the Downloader web UI (下载器 Web UI)     | With a torrent file, the site is found from the trackers in the file; with a torrent URL, from the URL's host name. A tripped site is refused and the page shows why. A magnet link does not name a site and is added as usual                                                                                                                                                                                                                                                                                                                                      |
| Torrents already in a downloader that would start             | When RSS finds a torrent already in the downloader and records the push, when a followed show takes over a torrent that a brush task paused during off-hours, and when a brush task hands such a torrent back to you because you removed its task tag or added a protection tag, the torrent stays paused, joins the torrents the guard paused, and starts when the guard is resumed                                                                                                                                                                                |
| Cross-seeding and seed transfer                               | Go on as usual                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                      |

Torrents you start by hand are not stopped: starting them in the Downloader web UI, on the Paused tasks (暂停任务) page or with the ChatOps `/resume` command, or resuming a brush task's paused torrents when you delete the task or click Keep (保留), all do what you asked. An outside program starting torrents through the qB-compatible entrance counts as automation, not as a manual start, and is skipped as in the table.

## Which torrents are paused

When a site trips, pt-tools pauses the site's torrents that are not finished and are downloading or queued; seeding torrents are left alone. Which site a torrent belongs to follows the same rules as the download estimate above, so torrents of the site that you added to the downloader yourself are paused too. Torrents pt-tools pushed also appear on the Paused tasks (暂停任务) page with the pause reason 分享率保护 (ratio guard).

- After pausing, pt-tools reads the downloader back to confirm. Torrents that could not be paused (the downloader was unreachable, for example) are retried later; a downloader that was unreachable at the trip is scanned once it can be reached.
- If you start a torrent the guard paused, pt-tools takes it that you meant to, and does not pause it again.
- Each downloader is scanned only once per trip. Torrents added to a downloader directly, outside pt-tools, after that are not paused by the guard.

## Resuming

Check the cause first: look at the figures in the notification or in the site's status, and compare the download on the site, for example whether your IP address was taken for a seedbox, or whether you downloaded the site's torrents in a client pt-tools does not manage. When it is dealt with, resume in any of these places:

- **Web**: click Resume (恢复) on the banner at the top of the page, on the banner in the site details, or under Global settings → Ratio guard · sites (全局设置 → 分享率保护 · 各站点). You can choose to start the torrents the guard paused at the same time (the default) or keep them paused.
- **Mobile app**: the Overview page lists the tripped sites and can resume them.
- **ChatOps**: send `/guard resume <site>` (admin only), with the site ID or the name `/guard` shows; the torrents the guard paused are started at the same time.

After resuming:

- Every entry of the site can add downloads again at once.
- When torrents are started, only those still paused are started; ones you started yourself or that are no longer in the downloader are left alone. Torrents that could not be started are retried later. Free-end monitoring takes these torrents back at once: those whose free period ended while the guard held them are paused or removed right away, as set.
- Torrents you chose to keep paused are no longer managed by the guard; start them yourself when you want them.
- The baseline starts again from the moment of resuming, and the next decision comes after 6 hours.

Turning the guard off, or off for the site, does not lift a trip; a tripped site can only be resumed by hand like this.

## Thresholds and turning it off for one site

The settings are under Global settings → Ratio guard (全局设置 → 分享率保护):

| Setting                 | Default                       | Range          | What it does                                                                                            |
| ----------------------- | ----------------------------- | -------------- | ------------------------------------------------------------------------------------------------------- |
| Switch                  | On                            | —              | When off, nothing is checked or tripped; a tripped site still has to be resumed by hand                 |
| Billed download anomaly | On, 50 GiB                    | 1–102400 GiB   | Trips when the unexplained billed download in the window reaches this amount                            |
| Abnormal ratio drop     | On, 15 %                      | 1 %–90 %       | Trips when the ratio with the accounted part taken out falls this much and some download is unexplained |
| Comparison window       | 24 hours                      | 6–72 hours     | How far back the comparison goes                                                                        |
| Check interval          | 60 minutes                    | 30–360 minutes | How often sites with a download entry have their user information refreshed and checked                 |
| Notification channels   | Empty (every enabled channel) | —              | Where trip and resume notifications go                                                                  |

With the switch on, at least one signal has to be on. While the guard is off, pt-tools keeps taking samples, so the baseline is continuous when it is turned back on and pt-tools' downloads in the meantime are not taken as unexplained.

Adjusting:

- A small account whose daily billed download is far below 50 GiB: lower the billed download anomaly threshold, or rely on the abnormal ratio drop.
- You often download a site's torrents in a client pt-tools does not manage: that download counts as unexplained, so raise the threshold or turn the guard off for the site.
- After a false trip, resuming takes one step; use the figures in the trip notification to decide whether to adjust.

Turning it off for one site: on the site's detail page, switch on Turn off ratio guard (关闭分享率保护) in the site configuration. It takes effect at once; you do not need to click Save configuration (保存配置). The site is then not checked and does not trip; if it has already tripped, it still has to be resumed by hand.

The [AI assistant](assistant.md#changing-the-configuration) and MCP's `change_config` can change these too: the guard's settings are the configuration resource `ratio_guard`, and the per-site switch is `ratio_guard_disabled` in the `sites` resource.

## Notifications and audit

- **Trip notification**: titled `分享率保护：<site> 已停止新增下载` (ratio guard: new downloads stopped), it gives the signal and reason, the window, the site's billed increase and the pt-tools estimate, the ratio before and after, which entries stopped, how many torrents were paused (and how many could not be paused and will be retried), and how to resume. It ignores quiet hours and goes out within about a minute.
- **Resume notification**: says who resumed and how many torrents were started.
- The two notifications are the events `ratio_guard.tripped` and `ratio_guard.resumed`; their titles and text can be rewritten with [message templates](notify-channels.md#message-templates).
- **Daily report**: while a site is tripped, the report has a line `🛡 分享率保护：<site> 已触发` (ratio guard: tripped), giving the state at sending time; see [the daily report](user-stats.md#daily-report).
- **ChatOps**: `/guard` (or `/分享率保护`) shows the switch, the thresholds, the tripped sites with their reasons and the sites that had an unread downloader this time, and any user can run it; `/guard resume <site>` resumes, see [ChatOps commands](chatops-quickstart.md#built-in-commands).
- **Audit log**: trips and resumes are recorded under ChatOps → Audit log (操作审计), with who resumed and from where. When a push through the qB-compatible entrance or the App API is stopped, its result is `denied:ratio_guard`, not a failure.

## Limitations

- **Downloads pt-tools does not manage count as unexplained**: downloading a site's torrents in a client not added to pt-tools (another computer, another downloader) is invisible to pt-tools and counts as unexplained billed download. The other way round, a free torrent you add yourself to a downloader pt-tools manages has no known discount, is counted as fully billed in the estimate, and makes a trip less likely.
- **No decision while a downloader is unread**: when a downloader cannot be reached, its download is added the next time it is read. When a site has had an unread downloader for 6 hours in a row, the check uses what was read; the pt-tools estimate may then be too low and a false trip is possible, which the notification says. `/guard` and the site's status show 有下载器没读到，这次不判断 (a downloader was not read; no decision this time).
- **Nothing is stopped between two checks**: by default it checks every hour, and trips at the first check after the excess reaches the threshold; at 1.4 TiB too much a day, that is about one to two hours. A newly added site, a fresh install or a recent resume gets no decision for 6 hours. A shorter check interval means more requests to the sites.
- **It relies on the download the site reports**: the check assumes the download in the site's user information is the billed download (free torrents not counted). For sites whose user information comes from an API, such as Gazelle sites, UHDDolby, Rousi Pro and PigGo, whether they report it that way has not been tested one by one.
- **Extra requests to sites**: sites with a download entry have their user information refreshed once more per check interval, through the site's own rate limit; on some sites one refresh reads several pages.
- **No protection after going back to 1.4.x**: the guard's tables and settings are only added, never changed; 1.4.x does not know them, so after going back nothing is checked or stopped. Upgrading again brings back the earlier state, tripped sites included.

## API

The web endpoints need a logged-in session (API tokens cannot use them):

| Endpoint                               | What it does                                                                                                                                                   |
| -------------------------------------- | -------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `GET /api/ratio-guard`                 | The settings, the number of tripped sites, and for each site its state, reason, figures, download entries, paused torrents, last check and samples of 72 hours |
| `GET`, `PUT /api/ratio-guard/settings` | Read or save the settings; only the fields given are changed, and unknown fields get 400                                                                       |
| `POST /api/ratio-guard/{site}/resume`  | Resume; the body may be `{"resume_torrents": false}` (default `true`: also start the torrents the guard paused); 409 when the site has not tripped             |
| `PUT /api/ratio-guard/{site}/disabled` | Turn the guard off or on for one site, with the body `{"disabled": true}`                                                                                      |

The settings fields are `enabled`, `billable_enabled`, `billable_gib`, `ratio_drop_enabled`, `ratio_drop_pct`, `window_hours`, `interval_min` and `channel_ids`.
