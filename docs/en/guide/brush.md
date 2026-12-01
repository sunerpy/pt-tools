# Seed boosting (brush tasks)

A brush task picks fresh free torrents (or the other discounts you allow) from one site's torrent list, pushes them to a downloader, and removes them by rule after they have seeded for a while, so you build up upload and bonus. It reads the torrent list and downloads torrents with the site credentials, so it needs no RSS link and does not need RSS tasks (RSS 任务) in the status bar to be started: once a downloader and the site credentials are set up, you can start. This is the way pt-tools recommends for brushing.

It runs separately from RSS subscriptions; turning a brush task on does not change how RSS works. You can still brush through RSS if you prefer: add an [RSS subscription](rss-subscription.md) with no filter rules, which downloads freeleech torrents only. An RSS subscription only downloads, though (and pauses or deletes torrents still downloading when freeleech ends); removing torrents once they have seeded enough is left to [auto-delete](auto-cleanup.md), and there are none of the brush task's entry conditions, limits or earnings statistics.

Brushing adds requests to the site and keeps torrents moving in and out of your downloader. Before you turn a task on, make sure the site's rules allow it, and check the site's requirements for new-torrent download speed, H&R, and seeding time.

## Create a task

Open **Download → Brush tasks** in the navigation and click **New task**. One task covers one site and one downloader:

| Setting             | Meaning                                                                                                                                                                                                                                                                                                    |
| ------------------- | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Site                | Built-in sites only, and the list shows enabled sites only: configure the site's credentials and enable it under **Sites** first. Brushing reads the torrent list and downloads torrents with the site credentials, so it needs no RSS link and works even when your account class cannot generate one yet |
| Section             | M-Team only. The general and adult sections are two separate lists: choose General (综合区), Adult (成人区), or Both (两个都读). General by default                                                                                                                                                        |
| Downloader          | Where torrents are pushed. The save path can be one of this downloader's preset folders or any path you type; an empty save path or category uses the downloader's default                                                                                                                                 |
| Extra tags          | Optional. The site name, `pt-tools-brush`, and the task tag `pt-brush-<task id>` are always added                                                                                                                                                                                                          |
| Check interval      | How often a round runs. At least 5 minutes, 10 by default                                                                                                                                                                                                                                                  |
| Enable after saving | New tasks are off by default; turn the task on once you have checked the settings                                                                                                                                                                                                                          |

Each round of an enabled task does three things in order: samples the task's torrents (records upload and download), removes torrents by the removal rules, and adds new torrents within the limits.

## Entry conditions

Each round reads the site's torrent lists (subject to the site's own rate limit) and checks every item locally. Which lists are read follows **Discount types**:

- **HDSky**: one list per checked discount type, that is the free list and the 2x free list (both are checked by default; the free list is read first). With any type checked besides these two, the unfiltered list is read instead and the discount types are applied locally. HDSky limits how often it can be visited (once per 60 seconds), so two list reads are at least 61 seconds apart, and a round takes one to three minutes longer.
- **Other sites**: with only "Free" checked it is the site's free-torrent list (the "free only" filter of NexusPHP sites, the free filter of Unit3D and Gazelle sites); with any other type checked ("2x free" is checked by default) it is the unfiltered list, and the discount types are applied locally, because the site's free filter misses the other discounts (the NexusPHP "free only" filter leaves out even 2x free). The first page of the unfiltered list can hold fewer free torrents than the free list.
- **M-Team**: always reads the full list and picks locally. A page holds 100 torrents, pinned ones first. With Both, the general and adult sections are requested once each, a torrent listed in both counts once, and when one section cannot be read the other is still used and the run result gives the reason; when the general section hits rate limiting, an expired login or a Cloudflare challenge, the adult section is not requested in that round.

Sites whose paging has been checked (HDSky and PTT for now) read a second page when there are not enough candidates: after the first page of every list, torrents added before, already in the downloader, or not meeting the conditions are set aside, and when fewer candidates remain than the downloads the task can still start, the second page of each list whose first page was not empty is read in order, counting again after every page and stopping once there are enough. Each list is read for at most 2 pages and a round reads lists at most 4 times; a second page identical to the first is not counted twice. Reading lists takes at most 3 minutes per round (waiting time not included), and no further page is read when the rest of the round cannot fit the wait, one more page, and 1 minute for adding torrents. Other sites read the first page only. The steps of each run record say which page of which list was read and how many torrents it had, plus the total after removing duplicates when more than one page was read.

When a list or a page cannot be read, the round goes on with what was read, the run result names the list and page, and the round counts as partly failed; when nothing can be read, the round fails. When the site limits the request rate (such as HDSky's 请求过于频繁 page), the login has expired, or a Cloudflare challenge appears, the round reads no further lists from that site. After a temporary network error (connection reset, timeout) or a server error (5xx), the request is retried twice with exponential backoff (about 2 and then 4 seconds, each plus a little random time, each retry first waiting for the site's rate limit); rate limiting, an expired login and a Cloudflare challenge are not retried. When the site returns something other than a torrent list (a block, maintenance or verification page), that page counts as not read and the error gives the page's title and its first words.

- **Discount types**: "Free" and "2x free" by default; you can add 50%, 2x 50%, and others. Tick No discount (无优惠) to take normal torrents without any discount as well; ticking all eight means torrents are not filtered by discount type. Once a non-free type is ticked, pushes no longer require the torrent to be free, and the download counts against your account at the torrent's own rate (in full for normal torrents). Discount remaining and Free period ending before download completes still apply to discounted torrents that have an end time: to let such torrents carry on as normal torrents after the discount ends, set Discount remaining to 0 and turn the other option off. Some sites (such as M-Team) mix normal torrents into the list; they are filtered out here as well. M-Team single-torrent free (单种免费) and promotions that cover the torrent also count as free: such a torrent's own discount in the list can be 50%, so pt-tools judges it by the start and end time of the single-torrent free or the promotion instead of asking the site to filter by discount (filtering by the torrent's own discount would miss them).
- **Discount remaining**: How long the discount must still last, at least 60 minutes by default. Permanent free torrents without an end time are not limited.
- **Size**: Minimum and maximum size in GB; 0 means no limit. When a size limit is set, torrents whose size the list does not show are skipped.
- **At most N seeders** and **at least N leechers**: pick busy torrents with little competition.
- **Published within**: only take recent torrents; 0 means no limit.
- **Title includes / excludes**: one per line or comma separated, case-insensitive, matched against the title and subtitle.
- **Exclude H&R**: on by default. When the site has site-wide H&R enabled, every torrent from it counts as H&R (the same rule RSS downloads use). With the option off, only H&R torrents whose required seeding time is known are taken: when the site's built-in rules have no seeding time, fill in H&R seeding requirement (hours) (H&R 做种要求（小时）) in the site's settings. Until it is filled in, such torrents are not taken (the removal rules cannot tell when a torrent may go), and the run result says how many were skipped because the H&R seeding time is unknown (H&R 要求的做种时长未知). When the site's rules say that uploading a multiple of the size also meets H&R, you can fill in H&R upload target (times) (H&R 上传量达标（倍）) instead: H&R torrents with an unknown seeding time are then taken too, except those whose size the list does not show (the run result says H&R 做种时长未知，体积也未知，没法按上传量判断).

On sites with site-wide H&R and few discounts, a free-only task often takes nothing in a round (TJUPT has only 2x upload and no free torrents, so it takes nothing at all), and the run result says 优惠类型 无优惠 不在允许范围 (discount type "no discount" not allowed). To brush on such a site:

1. Tick No discount (无优惠) under discount types (and 2x upload too if the site has it).
2. Turn off Exclude H&R and make sure the site's rules or the site settings give an H&R seeding requirement; otherwise these torrents are skipped because the H&R seeding time is unknown.
3. Set the daily and total size limits: on sites that count downloads, a normal torrent's download counts in full against your account (TJUPT does not count downloads, but downloading more than 10% of a torrent's size puts it under H&R), and the removal rules do not remove it until H&R is met, so it holds disk space and the site's seeding capacity for longer.
4. TJUPT requires you to register the program on its forum first; see [Supported sites](../sites.md).

For M-Team tasks, the run result starts with the sections that were read, for example "M-Team 综合区、成人区第 1 页：列表 200 个、符合条件 3 个、加入 2 个" (general and adult sections, page 1: 200 listed, 3 eligible, 2 added). It sums up both lists; it is not the verdict on any single torrent.

Matching torrents are added in order of most leechers, then fewest seeders. A torrent any brush task has pushed from this site before (including ones already removed) is never added again, so two tasks never add the same torrent; torrents already in the downloader are skipped too.

## Limits

| Limit                | Meaning                                                                 |
| -------------------- | ----------------------------------------------------------------------- |
| Concurrent downloads | Maximum number of the task's torrents still downloading, 1–50, required |
| Total size           | Maximum combined size of the task's active torrents; 0 means no limit   |
| Added per day        | Maximum combined size of torrents added today; 0 means no limit         |

Pushes go through the same entry point as RSS downloads, so the disk-space protection and per-site seeding capacity checks still apply. When a single torrent does not fit (adding it would take free space below the minimum), it is skipped and the next torrents are tried; torrents at least as large are not downloaded again in that round. When free space is already at the minimum, free space cannot be read, or the site's seeding capacity is full, the round stops adding and tries again next round. The round also stops when three torrent files in a row fail to download, or when a torrent reaches the downloader but its local record cannot be written (that torrent is removed again).

## Run windows

Run windows decide when a task may add new torrents, for example only at night, away from the hours you use the network. They only control adding: outside the allowed time, sampling and removal carry on and unfinished torrents keep downloading by default (you can have them paused or removed instead, see below). The task switch is never changed, so a task you turned off is not turned back on when a window starts.

- **Mode**: **Add during the windows** (时段内加种, the default) adds only inside the listed windows; **Pause during the windows** (时段内不加种) pauses adding inside the listed windows and adds at all other times. Without any window the task may add all day, so existing tasks behave as before.
- **Windows**: each window has days of the week (the **Every day** (每天), **Weekdays** (工作日) and **Weekend** (周末) buttons pick them quickly) and a start and end time; up to 14 windows, combined as a union. An end that is not later than the start means the next day, for example weekdays 17:30 to 02:00 the next day. The part after midnight belongs to the day the window starts, so Friday 17:30 to 02:00 also covers Saturday 00:00–02:00. A start equal to the end is a full 24 hours.
- **Days by the holiday calendar**: a window's **By weekday** (按星期) can be switched to a kind of day from the Chinese public holiday calendar, and then no weekdays are picked. **Workdays (incl. adjusted workdays)** (工作日（含调休上班）) are Monday to Friday except public days off, plus the Saturdays and Sundays that are adjusted working days; **Weekend** (周末) is every other Saturday and Sunday, including public days off that fall on a weekend; **Public holidays on workdays** (工作日里的法定假日) are the public days off that fall on Monday to Friday. The part after midnight still belongs to the kind of the day the window starts. The holiday arrangements ship with pt-tools, taken from the State Council General Office's yearly notice on public holiday arrangements; 2025–2027 are built in now. For a year without data, Monday to Friday count as workdays and Saturday and Sunday as weekend, and there are no public holidays on workdays. pt-tools never asks an outside calendar at runtime.
- **Time zone**: the server's time zone (the machine or container running pt-tools). The Docker image defaults to `Asia/Shanghai`; change it with the `TZ` environment variable.
- The week preview below the windows draws the allowed time (green) for Monday to Sunday; windows that pick days by the holiday calendar are drawn for a week without holidays (workdays on Monday to Friday, weekend on Saturday and Sunday, public holidays on workdays not drawn). **Copy from another task** (从别的任务复制) copies another task's windows and mode.
- **Pause dates** (停刷日期): no adding at all on the listed days (both ends included, in the server's time zone); they take priority over the windows above, for example for a trip or a holiday. Up to 20 ranges. **Copy to other tasks** (复制到其他任务) replaces the pause dates of the tasks you pick with these ones (including unsaved edits), and each of them is saved right away; if a picked task is set to **Remove**, you are asked to confirm first.
- **Unfinished torrents while adding is paused** (不加种的时段里没下完的种子): offered once there are windows or pause dates. **Keep downloading** (继续下载, the default) lets them finish; **Pause** (暂停，可以加种时恢复) is described in the next item; **Remove** (删除) removes this task's unfinished torrents while adding is paused. H&R torrents that have not met the requirement, torrents with the keep tag or a protected tag, and torrents being checked or in an error state are not removed, and when another torrent uses the data only the torrent is removed. What a removed torrent has downloaded is wasted, and when the task allows non-free discounts that download still counts against your account; switching to Remove asks for confirmation before saving and says how many torrents are downloading. Nothing is removed while the task is off or when the windows or pause dates cannot be read. The run history says 不加种的时段，删除没下完的种子.
- **Pause, resume when adding is allowed** (暂停，可以加种时恢复): while adding is paused, every round pauses this task's unfinished torrents that are downloading or queued (seeding torrents are left alone; run windows do not limit seeding uploads). Once adding is allowed again, only the torrents that brush paused and that are not downloading or seeding (including ones being checked, in an error state or being moved) are resumed; torrents you paused yourself are left alone. The task's torrent list says 刷流暂停于… (paused by brush at …). Paused torrents still count towards **Concurrent downloads** and the disk reservation. **No activity for N hours** is not checked while they are paused and restarts from the resume time, so a torrent stopped overnight is not removed as inactive right after it resumes; **Free period ending before download completes** still removes them as usual. A torrent you resume by hand is paused again in the next round; to let it download during that time, click **Keep** (保留) in the torrent list on the Downloader page to take it back. H&R torrents are paused too: with long pause dates they may run past the site's deadline. When the task is turned off or switched to Keep downloading, paused torrents are resumed in the next round; switching to Remove while adding is paused removes them instead (H&R torrents that have not met the requirement are resumed, and ones with the keep tag or a protected tag are resumed and handed back to you); when the windows or pause dates cannot be read they stay as they are until you set them again. They are resumed before they are handed back to you (clicking Keep, removing the task tag, adding a protected tag) and before the task is deleted; if deleting the task cannot resume them (the downloader is unreachable or disabled), the task is not deleted and the dialog lists them. The run history says 暂停下载 and 恢复下载.

When adding is not allowed, a round stops adding after sampling and removal, and the run result says 暂停加种，17:30 起恢复 (adding paused, resumes at 17:30; 明天 02:00 for tomorrow, a date for later days; during pause dates 暂停加种（停刷日期），12-27 00:00 起恢复). Enabled tasks show the same note in the task list. When a round crosses a window boundary halfway through, the remaining torrents are not added. **Run now** follows the run windows too. Once a window boundary has passed, the next check (once a minute) runs a round instead of waiting for the full check interval, and the task list's next run shows that time; after changing the windows, click **Run now** to add by the new windows straight away.

Run windows do not limit seeding uploads. To cap upload during busy hours, also use qBittorrent's alternative speed limit schedule or Transmission's alternative speed schedule.

The brush page of the [mobile app](mobile-app.md) shows when a task is pausing adding and when it resumes; run windows are set in the web UI.

## Removal rules

A torrent is removed as soon as any rule matches. By default its data is deleted too (you can switch to removing the torrent from the downloader only); when another torrent still uses the data (a [cross-seed](reseed.md) of it, for example), only the torrent is removed and the data stays:

- **Seeded for N hours**: counted only for completed torrents.
- **Ratio reaches N**.
- **Average upload below N KB/s**: measured over the last M minutes (30 by default), and only for torrents that are complete, have seeded for at least M minutes, and were sampled without a break during that period. When the torrent was queued, paused or being checked at any sample in the window, when a stretch has no samples (the downloader was unreachable, the task was off, pt-tools was stopped), or when the upload counter went back (the downloader restarted), the round does not judge it and waits for a fresh full window. After upgrading from an earlier version, judging by average upload starts once a fresh window has been sampled (earlier samples did not record whether the torrent was transferring).
- **No activity for N hours**: measured from the last time the downloader recorded an upload or download of data for the torrent (qBittorrent and Transmission both record it), the same time auto-delete uses for inactivity. When the downloader does not report that time, brushing uses its own samples and removes the torrent when neither upload nor download grew in that time.
- **Free period ending before download completes**: on by default. If the discount ends before the next check, the torrent is removed in this round, so nothing is downloaded after the free period at the normal rate.

H&R torrents are never removed before they reach the site's required seeding time, including when the free period ends before they finish downloading. With H&R upload target (H&R 上传量达标) filled in the site's settings, a finished torrent that has uploaded enough also counts as met, and the removal rules apply to it as usual; unfinished torrents are not judged by upload.

A download counts as complete when it is at 100% and not in a checking or error state; torrents being checked or with missing files are not complete.

Brushing only touches torrents that carry the task's tag and were added by the task. If you remove the task tag from a torrent, or give it the keep tag (click Keep (保留) in the torrent list on the Downloader page; see [Keeping torrents](./auto-cleanup.md#keeping-torrents)) or one of the auto cleanup protected tags, it is handed back to you: brushing stops removing it and never adds the same torrent again, and auto-delete handles it by its rules from then on (it is not deleted while it has the keep tag or a protected tag). Torrents removed by hand or by other means are marked "no longer in the downloader". After you switch a task to another downloader, the torrents it already added are still sampled and removed in their original downloader; if that downloader is temporarily unreachable, those torrents are left alone for the round.

### Low-yield rule groups

**Low-yield rule groups (advanced)** (低收益规则组（高级）), collapsed by default in the editor, combine several conditions into a group: a torrent is removed when every condition of a group matches, and any matching group or single rule above is enough. There are none by default, and up to 5 groups. Each group has:

- **Window** (5–1440 minutes) and **average upload below** (KB/s): required; the average speed is worked out from the upload during that time. A group judged only by size or seeders would remove a whole class of torrents, so these two cannot be left out.
- **Seeders at least**: the highest swarm seeder count sampled in the window (qBittorrent uses the larger of the swarm count and the connected seeds, Transmission reads the trackers); 0 ignores seeders. When a group uses seeders, each round's sampling also reads them.
- **Minimum and maximum size** (GB, both inclusive, 0 means no limit) and **progress** (any, downloading, finished).

Only torrents that are downloading or seeding are judged; paused, stopped, queued, checking and errored ones are not. As with average upload below above, the samples in the window must be unbroken and taken while the torrent was downloading or seeding. A finished torrent is judged once it has seeded for a full window; a downloading torrent once it has been in the downloader for a full window. Removing a downloading torrent wastes what it has downloaded, and when the task allows non-free discounts that download still counts against your account. The run history names the group and the actual average upload, seeders and size, for example 低收益「大包慢种」：最近 20 分钟平均上传 312.5 KB/s，低于 1024 KB/s；体积 45.2 GB. Sampling happens only when a round runs, so the effective window is at least one check interval.

## Run history

Each task's actions include **Run history** (运行记录; **History** (记录) on phones), and clicking the result or error in the **Last run** (上次运行) cell opens it too. Every round, scheduled or started with **Run now**, adds one entry; the newest is at the top and expanded:

- Start time, scheduled or manual, duration, and status: Succeeded (成功); Partly failed (部分失败: the round finished but some torrents failed to download, push, remove, or record); Failed (失败: for example the site's torrent list could not be read or the downloader was unreachable); Not finished (没跑完: pt-tools exited in the middle of the round, recorded at the next start); Running (进行中).
- The round's summary and errors, the same as the task list's **Last run**.
- Expand an entry for its steps: how many torrents the task had and how much it had added today; which page of which list was read and how many torrents each had (plus the total after removing duplicates when more than one page was read), and how long the round waited for the site's interval between list reads; how many were added before, already in the downloader, or did not meet the conditions, with the reasons summarized and the first 30 of those torrents listed with their reason; which torrents were added (discount, size, when the discount ends, H&R seeding requirement); which were removed and why; which were no longer in the downloader; and why the round stopped adding (for example the concurrent download limit was reached or disk protection rejected a push).

Each task keeps its latest 500 entries from the last 14 days, and they are deleted with the task. When a round has a very long list of steps, the rest is not recorded and the entry says so.

## Relation to auto cleanup

The torrents a brush task is managing are handled by the task's own removal rules; the auto-delete deletion conditions (seeding time, ratio, seeding competition, and so on) skip them, so the two sets of rules never compete. Ownership is recognised by the brush task's records, not by the `pt-tools-brush` tag: once the task is deleted or a torrent is handed back to you (task tag removed, or kept), auto-delete handles it by its rules even if it still carries `pt-tools-brush`. The emergency cleanup that runs when free disk space drops below the minimum still covers every torrent, brush torrents included, except those with the keep tag or a protected tag.

## Turning off and deleting a task

- **Turn off**: no new torrents are added. Torrents already added keep being handled by the removal rules until they are all gone.
- **Delete**: the task, its statistics, its torrent records, and its run history are deleted. The torrents stay in the downloader and are no longer managed by brushing. When you delete a task, you choose what happens to them:
  - **Hand over to auto-delete** (交给自动删种, the default): auto-delete handles them by its rules, and its protection rules still apply. If auto-delete is off, they stay in the downloader.
  - **Keep these torrents** (保留这些种子): every torrent gets the `pt-tools-keep` tag (see [Keeping torrents](./auto-cleanup.md#keeping-torrents)), so auto-delete (including emergency cleanup), seeding competition and the deletion at the end of a free period leave them alone. If a downloader cannot be reached or a tag cannot be added, the task is not deleted and the dialog lists those torrents; the torrents already tagged stay kept and no longer belong to the task. Try again later, or hand them over to auto-delete instead. Torrents that are no longer in the downloader do not block the deletion.
- A task cannot be deleted or edited while a round is running; try again shortly (a round uses the settings read when it started).

Deleting a task in the [mobile app](mobile-app.md), through MCP or with the AI assistant hands its torrents over to auto-delete.

## Earnings and the daily report

The page header of the brush page has a **Statistics** switch with five steps: day, week, month, quarter, and year. It controls every earnings figure on the page, and the choice is remembered in the browser.

| Step    | Range           | Current period |
| ------- | --------------- | -------------- |
| Day     | Last 30 days    | Today          |
| Week    | Last 12 weeks   | This week      |
| Month   | Last 12 months  | This month     |
| Quarter | Last 8 quarters | This quarter   |
| Year    | Last 5 years    | This year      |

- The number band at the top shows active torrents, the current period's upload and download (with the previous period next to it, for example **last week 77.14 GB**), and the overall ratio; the small bars in each cell are the last 7 periods.
- The task table's **current period upload / download** column (**today** when the step is day) is each task's earnings in the current period.
- The earnings card (for example **earnings over the last 12 weeks**) draws one bar per period for the upload. The readout above it shows the selected period's upload, download, added, and removed counts, and starts on the current period; hover a bar, or click the chart and use the left and right arrow keys, to see another period. **Details** lists every period as a table, newest first.

Earnings are the difference between two consecutive samples of each brush torrent's total upload and download in the downloader, grouped by day in the server time zone; when two samples straddle midnight, the increment is split between the two days by duration. Weeks start on Monday and quarters in January, April, July, and October. The current period only counts up to today, so this week or this month is usually lower than the previous one.

The brush page of the [mobile app](mobile-app.md) has the same five steps; tap or drag across the bars there.

With the [daily report](user-stats.md#daily-report) on, a report sent on a day with brush earnings gains a "Brush today" section: total upload, download, added, and removed, plus one line per task when there is more than one.

## Migrating from Vertex

pt-tools brushing follows the common Vertex setups. The concepts map roughly like this:

| Vertex                                   | pt-tools                                                                                                                                                                                                                                            |
| ---------------------------------------- | --------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Brush task (RSS task)                    | Brush task: one task covers one site and one downloader; torrents come from the site's torrent list rather than an RSS link                                                                                                                         |
| Selection rules                          | Entry conditions: discount type, discount remaining, size, seeders / leechers, age, title includes and excludes, exclude H&R                                                                                                                        |
| Removal rules                            | Removal rules: seeding time, ratio, average upload speed, inactivity, free period ending before completion; any one rule removes; [low-yield rule groups](#low-yield-rule-groups) combine several conditions and remove only when all of them match |
| Downloader limits (max downloads, space) | Limits: concurrent downloads, total size, added per day; disk protection and site seeding capacity come from the global settings                                                                                                                    |
| Tags / category                          | Extra tags and category; `pt-tools-brush` and the task tag are added automatically                                                                                                                                                                  |

pt-tools does not support Vertex's custom script rules. To combine several removal conditions, use low-yield rule groups; for more complex selection conditions, split them into several tasks with different conditions.

## API

| Endpoint                                                         | Purpose                                                                                                              |
| ---------------------------------------------------------------- | -------------------------------------------------------------------------------------------------------------------- |
| `GET` / `POST /api/brush/tasks`                                  | List tasks (with active torrents and earnings) / create a task                                                       |
| `GET` / `PUT` / `DELETE /api/brush/tasks/<id>`                   | Read, update, or delete a task; see below for `torrents` when deleting                                               |
| `POST /api/brush/tasks/<id>/run`                                 | Run one round now and return its result; returns 502 when the site or downloader failed and the round did not finish |
| `GET /api/brush/tasks/<id>/runs?limit=<1–100>&offset=`           | Run history, newest first, with each round's steps                                                                   |
| `GET /api/brush/tasks/<id>/torrents?state=active\|removed\|gone` | The task's torrents                                                                                                  |
| `GET /api/brush/stats?granularity=<period>&periods=<count>`      | Earnings per task and in total, grouped by period; see below                                                         |

All of these require a logged-in session.

A task's pause dates are `pause_dates`, an array of ranges written as `{"from": "2026-12-24", "to": "2026-12-26"}` (both days included); `off_hours_incomplete` says what happens to unfinished torrents while adding is paused: empty keeps downloading them, `remove` removes them, `pause` pauses them and resumes them when adding is allowed. In a task's torrent list, a torrent paused by brush has `paused_at` (when it was paused), and one that brush resumed has `resumed_at`. Leaving these out of an update keeps the current values; only an empty `pause_dates` array clears the dates. A task's run windows are `run_windows` and `run_window_mode`. `run_windows` is an array of windows written as `{"days": [1, 2, 3, 4, 5], "start": "17:30", "end": "02:00"}`: `days` are days of the week (0 is Sunday) and an empty array means every day; `start` and `end` are `HH:MM`. To pick days by the holiday calendar, set `day_type` (`workday`, `weekend` or `holiday`) and leave `days` empty. `GET /api/brush/calendar` returns the built-in years (`years`) and the notice each year comes from (`notices`). `run_window_mode` is `inside` (add during the windows; an empty value means the same) or `outside` (pause during the windows). When updating a task, leaving out these two keeps the current values; only an empty `run_windows` array clears the windows. In the task list, a task with windows or pause dates has a read-only `run_window_state`: `can_add` (whether it may add now), `reason` (the note when it may not) and `next_change` (when the allowed state next changes, in UTC).

A task's low-yield rule groups are `low_yield_rules`, an array of groups written as `{"name": "大包慢种", "window_min": 20, "max_upload_kbs": 1024, "min_seeds": 0, "min_size_gb": 40, "max_size_gb": 0, "progress": "downloading"}`: `progress` is empty for any, `downloading` or `completed`. When updating a task, leaving it out keeps the current groups; only an empty array clears them. Up to 5 groups, each with a `window_min` and a `max_upload_kbs` above 0.

When deleting a task, `torrents` says what happens to the torrents it leaves behind: `handover` (the default, hand them over to auto-delete) or `keep` (keep them with `pt-tools-keep`); any other value returns 400. With `keep`, success returns `{"success": true, "kept": <torrents kept>, "missing": <torrents no longer in the downloader>}`. When some torrents could not be kept, the task is not deleted and the response is 502, with `failed` listing the `title`, `info_hash`, `downloader_id`, `downloader_name`, and `message` of each one.

`granularity` is `day`, `week`, `month`, `quarter`, or `year` (default `day`); `periods` defaults to 30, 12, 12, 8, and 5 and is capped at 366, 104, 60, 40, and 20. Every period has its first day in `date` and its last day in `end`; the last period is the current one (`end` is its natural end date, while earnings only count up to today). The old `?days=<1–90>` still works and equals that many day periods.
