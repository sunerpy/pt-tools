# IYUU cross-seeding

IYUU cross-seeding (IYUU 辅种), under Download (下载), uses [IYUU](https://doc.iyuu.cn/) to find torrents on other sites that carry the same data, and adds them to the same downloader: the data is stored once and seeds on several sites. It is off by default. The page has five tabs, Statistics (统计), Settings (设置), Sites (站点), Rounds (轮次) and Records (记录); once a token is set it opens on Statistics.

## Before you turn it on

- You need an IYUU token: on the IYUU site [iyuu.cn](https://iyuu.cn/), click 开始使用 and sign in by scanning the code with WeChat to get one; see [IYUU's documentation](https://doc.iyuu.cn/) for details.
- The token has to be [bound to a partner site](#binding-a-partner-site) before it can cross-seed. Until then the site list loads, but a round fails with 向 IYUU 报告站点失败: IYUU 返回错误 401: token未注册，请先绑定推荐站点 (reporting sites to IYUU failed: token not registered, bind a recommended site first).
- When enabled, pt-tools sends the info hashes of finished [eligible originals](#eligible-originals) in the participating downloaders to IYUU (`2025.iyuu.cn`).
- The token is stored on this machine, encrypted with the same key as the site cookies; the page and the API never show it, only whether it is set.

## Binding a partner site

IYUU needs each token to be activated once with your account on one of its partner sites (the sites IYUU recommends) before it can report sites and query for cross-seeds. pt-tools can't bind a token for you yet, so bind it in [IYUUPlus](https://github.com/ledccn/iyuuplus-dev), IYUU's own client:

1. Enter the same token in IYUUPlus, open 管理中心 → 站点 (Admin → Sites) and click 绑定合作站点 (Bind a partner site)
2. Pick a partner site you have an account on, and fill in your numeric user ID there (click your user name on that site; it is the number after `userdetails.php?id=` in the address, not your user name) and the binding key (your passkey on that site; IYUUPlus sends IYUU only its SHA-1)
3. Once it says 绑定成功 (bound), go back to pt-tools and click Run now (立即运行)

The binding belongs to the token, so each token is bound only once; if you have cross-seeded with this token in IYUUPlus or another client before, it is already bound.

## Settings

| Setting                               | Meaning                                                                                                                                                                                |
| ------------------------------------- | -------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Turn on (开启辅种)                    | Runs at the interval when on; when off, only Run now (立即运行) runs it                                                                                                                |
| IYUU token                            | Left empty, the saved token stays; Clear (清除) deletes it and turns cross-seeding off                                                                                                 |
| Interval (运行间隔)                   | 1 to 168 hours, 12 by default                                                                                                                                                          |
| Per site per day (每站每天最多)       | Attempts per site per day, 20 by default, up to 500. It counts attempts: failed downloads, failed checks and manual retries all count, and deleting a record does not give one back    |
| Downloaders (参与的下载器)            | None selected means every enabled downloader                                                                                                                                           |
| Excluded folders (排除的保存目录)     | Enter one absolute downloader path per line. Includes subfolders. Empty by default. See [Eligible originals](#eligible-originals).                                                     |
| Gap between requests (两次请求至少隔) | Seconds between two IYUU requests, 3 by default, 0 for no gap, up to 300                                                                                                               |
| Requests per day (每天最多请求)       | IYUU requests per day, 0 (no limit) by default, up to 10000; at the limit the round stops early and the next day carries on from there                                                 |
| Round results (每轮结果)              | Send a notification when a round ends: never (不推送, the default), every round (每一轮都推送), or only when something changed (只在有变化时推送); see [Notifications](#notifications) |
| Channels (接收通道)                   | The notification channels for round results; at least one while notifications are on                                                                                                   |
| In the daily report (写进每日战报)    | Add a line about cross-seeding on the day the report covers; off by default                                                                                                            |
| Skip hash check (辅种跳过校验)        | Off by default; when on, cross-seeds in qBittorrent start seeding without a check, see [Skipping the check](#skipping-the-check)                                                       |

Choose the participating sites on the Sites (站点) tab. [Reseed before push](#reseed-before-push) has its own switch on the Settings (设置) tab and needs no IYUU token.

### Eligible originals

An original is a torrent whose files another torrent can use. The rules below apply to scheduled runs, Run now (立即运行), continued runs, retries and reseeding before a push. They also apply to originals suggested for manual pushes on the web.

- The Excluded folders (排除的保存目录) setting applies to all participating downloaders. Enter the save path shown by the downloader. Matching uses whole path segments, so `/downloads/brush` excludes that folder and `/downloads/brush/tv` while leaving `/downloads/brush-old` eligible. Unix paths are case-sensitive. Windows paths are case-insensitive.
- Even with an empty list, pt-tools skips torrents still managed by a [brush task](brush.md). It also skips cross-seeds that can be traced back to a brush original through successful or ongoing cross-seeding records on the same downloader. After brushing removes that original, the exclusion still covers cross-seeds made from it while it was managed and any further cross-seeds made from them. Torrents handed back to you by a brush task follow the usual rules.
- Saving these settings leaves existing cross-seeds and files in place. Open a round on the Rounds (轮次) tab for separate counts of originals skipped due to brushing and excluded folders.

## Sites

The Sites (站点) tab lists the sites IYUU supports and their state in pt-tools: taking part, not configured (pt-tools knows the site but it has no cookie or other credentials yet), not selected, or not supported by pt-tools. pt-tools matches a site by the host name and registrable domain of its address; see [Recognising sites by tracker](downloader-assistant.md#recognising-sites-by-tracker).

Each configured site has a switch on its row, with Turn all on (全部开启) and Turn all off (全部关闭) above the list:

- By default all are on: every site that is configured and supported by IYUU takes part, including sites configured later.
- Once you turn a site off, only the sites whose switch is on take part, and sites configured later are off until you turn them on here. Turn all on goes back to every site.
- After Turn all off no site takes part, and a round stops with no sites to cross-seed (没有可以辅种的站点).
- A site that is not configured cannot be turned on; configure it in the site list first.

## What a run does

1. Reads finished [eligible originals](#eligible-originals) in the participating downloaders (except those in error, being checked, or being [transferred](torrent-transfer.md)) and sends their info hashes to IYUU in batches of 200. A torrent being transferred is cross-seeded in a run after the transfer ends: cross-seeding it mid-transfer would leave the new torrent sharing data with the copy that is moved away or withdrawn. A transfer that starts during a run is checked again when the cross-seeding job is created and skipped the same way. Transfer jobs whose source or target downloader has been deleted cannot finish and do not count.
2. For each torrent IYUU finds, skips it when its site is not taking part, the downloader already has it, this torrent on this site was tried before, or the site has reached today's limit. "Already has it" covers every enabled downloader, not only the participating ones: pt-tools reads which torrents the other downloaders hold without using them as originals, and a downloader it cannot read is noted in the run's steps without counting as an error.
3. Downloads the torrent file from the site (with the site's rate limit), checks that its info hash matches IYUU's, and checks that its file list is exactly the same as the original torrent's in the downloader (every file with the same path and size). qBittorrent may have rewritten the original torrent's paths when it was added, following its Torrent content layout (Torrent 内容布局) setting: a single-file torrent put into a folder named after the file without its extension (Create subfolder, 创建子文件夹), or a multi-file torrent without its top-level folder (Don't create subfolder, 不创建子文件夹). These count as the same too, and the cross-seed is added with the same layout. Only qBittorrent has this setting: Transmission always places a torrent as it is, so when the original torrent is in Transmission the file lists have to be exactly the same. A mismatch is recorded as failed and not tried again; a torrent that cannot be downloaded (the site is unavailable, for example), or whose original torrent's file list cannot be read (the downloader is briefly unreachable, for example), is also recorded as failed and tried again after 7 days; a response that is not a torrent file (a login page, a two-step verification page, a download notice page and so on) also counts as not downloaded, and the reason names the page. When a NexusPHP site is downloaded with a cookie and the account still shows the first-time download notice (第一次下载提示), pt-tools does what the notice page's Download The Torrent (下载种子文件) button does: it downloads again with `letdown=1` added to the download URL, without changing the account's setting. With this parameter NexusPHP shows none of its three download notices, so when the account is also in a low-ratio warning period, or has been caught using a client the site bans, this download does not stop at the low ratio notice (低分享率提示) or the client banned notice (被禁止客户端提示) either, the same as clicking that button on the site's web page. When the account has turned the first-time notice off and only the low ratio notice or the client banned notice appears, pt-tools does not confirm it for you: the reason names the page, and it has to be handled on the site's web page. A torrent the site has deleted (IYUU's index still lists it; on download M-Team answers 種子未找到, or a NexusPHP site's details page says No torrent with this ID) is recorded as Deleted on site (站点已删除), does not count as failed, and is not tried again.
4. For a torrent that passes the checks, first confirms under the removal lock that the original torrent is still in the downloader (auto-delete re-reads the cross-seeding jobs in progress under the same lock, so it does not delete an original a job needs), then adds it to the same downloader, paused, with the original torrent's save path. When the original was deleted right after the checks, or the downloader cannot be asked (pt-tools waits at most 10 seconds), nothing is added and nothing is recorded as failed (the statistics count it as skipped after the checks); later runs try again as usual and use another torrent with the same files if there is one. In qBittorrent it is placed at that path with Automatic Torrent Management off (qBittorrent 4.5 and earlier ignore the save path when Default Torrent Management Mode is Automatic), and with the content layout found in step 3 for the original torrent rather than the current Torrent content layout setting. The tags are site ID, `pt-tools-reseed` and `pt-tools-reseed-<job number>`, which belongs to this job only (when the job ends qBittorrent deletes it; in Transmission it stays on the torrent).
5. Once the downloader checks it at 100%, the torrent starts seeding (with Skip hash check on there is no check, see [Skipping the check](#skipping-the-check)) and pt-tools records it (auto-delete lets it follow the original torrent, see [below](#deleting-torrents-and-shared-data); for site seeding capacity see [below](#site-seeding-capacity)); below 100% it is removed from the downloader with the data kept, and the original torrent is not affected.

Steps 4 and 5 use the same jobs as [Torrent transfer](torrent-transfer.md): each downloader checks one torrent at a time, and after pt-tools restarts a job continues from the step where it stopped. Cross-seeding never removes an existing torrent.

### Skipping the check

The data is already on disk, and the check in step 5 reads all of it, which takes a long time for a torrent of tens of GB. With Skip hash check (辅种跳过校验, at the bottom of the Settings tab, off by default) turned on, a cross-seed that meets all three conditions below is added without a check, as complete data, and starts seeding shortly after (about half a minute):

- The downloader is qBittorrent. Transmission has no such option and checks as usual.
- Every file of the original torrent is wanted and finished. The torrent's overall progress is not enough: qBittorrent counts progress over the wanted files only, so it shows 100% even when some files are not downloaded.
- It is a cross-seed (scheduled cross-seeding, reseed before push and retries from the records all count). [Torrent transfer](torrent-transfer.md) places the torrent at a path worked out by the path mapping and needs the check to confirm the data is there, so it checks as usual.

Whether a job skips the check is decided when the job is created: jobs queued before the setting was turned on still check, and turning it off later does not affect a job already created. qBittorrent 5.2 and earlier call the parameter `skip_checking` and 5.3 renamed it `seedMode`; pt-tools sends both, whatever the version. If the torrent is not at 100% after it is added (the downloader did not skip the check), pt-tools checks as usual, and the job message says 下载器没有按跳过校验加入 (the downloader did not skip the check) while it checks.

Even with the same paths and sizes as the original torrent, the data can differ (a file changed by another program, a bad sector). With the check skipped, qBittorrent finds this only when it reads a bad piece while seeding; it then checks again and downloads the missing parts, and that download counts by the site's rules. So turn it on only when you are sure the data is intact. In the API it is `skip_hash_check` on `PUT /api/reseed/settings`; left out, the saved value stays.

When step 5 records the new torrent (jobs of reseed before push too) and a torrent with the same torrent ID was pushed to another downloader and is unfinished there (downloading, paused, added with its bookkeeping still being completed, or waiting for the free-period end handling; not one the system paused at the end of its free period), that record is left alone: the other downloader still needs it for progress tracking and free-period monitoring, and moving it would let that copy keep downloading after the free period. The cross-seed then gets no record; with the default auto-delete scope (only torrents pushed by this app) auto-delete leaves it alone (never deletes it), while a tag or all-torrents scope manages it as usual (it follows the original torrent while that one is still there). Records on a downloader that has been deleted (one added again under the same name does not count as deleted), and records the system paused or deleted at the end of the free period, are moved to the cross-seed; once moved they no longer count as paused by the system, so the Paused torrents page no longer lists them.

A round runs for at most 30 minutes (time spent paused does not count) and stops early when the time is up. When the token is cleared or replaced during a run, the run stops before it queries the next batch and does not send info hashes with the old token.

## Reseed before push

Before RSS, wait for free or a subscription pushes a new torrent, pt-tools first looks in the downloaders:

- The same torrent (the same info hash) is already in another downloader: it does not push. A copy a brush task is managing does not count (recognised from the brush records; brush tasks remove torrents by their own rules at any time), so the torrent is pushed as usual; a copy a brush task has handed back counts.
- A finished torrent has exactly the same files as the new one: instead of downloading, the new torrent is added to the downloader that holds that data and cross-seeded as in steps 4 and 5 above: added paused, it starts seeding only after the check reaches 100%, and it is removed otherwise (with [Skip hash check](#skipping-the-check) on there is no check). The save path and content layout follow that original torrent; the category is the one the source chose, or the original torrent's when there is none; the tags are the source's tags plus the site ID. The torrent goes to the downloader that holds the data, not to the downloader the RSS feed, the wait or the subscription chose.
- Neither: it pushes as usual.

Reseed before push (推送前辅种) on the Settings tab has four settings:

| Setting                                            | Description                                                                                                                                                                                                                                                                                      |
| -------------------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ |
| Reseed before push (推送前辅种)                    | Off by default; needs no IYUU token                                                                                                                                                                                                                                                              |
| Sources (参与的来源)                               | RSS feeds, wait for free, subscriptions, brushing (checks only, never cross-seeds) and manual pushes (asks first); RSS feeds and wait for free are selected by default                                                                                                                           |
| Downloaders to search (查找的下载器)               | Which downloaders to look in; none selected means every enabled downloader                                                                                                                                                                                                                       |
| When the original is not finished (原种子没下完时) | Wait for it (the default) or download as usual. A wait lasts at most the staged torrent retention in the global settings (24 hours when it is not set, at most 7 days); if the original has not finished by then, the torrent downloads as usual. A paused or stopped original is not waited for |

pt-tools skips excluded originals even when they are still downloading. If an original becomes excluded during a wait, the next check skips it. If no other eligible original is available, the wait ends and the usual push process resumes. Folder exclusions leave duplicate info hash checks in place. Brushing (刷流) only checks for duplicates and still compares identical files in excluded folders.

The deadline is set by the first wait and never changes: if the original disappears and another copy still downloading is found later, the wait still ends at that time; after the deadline a push does not wait again, and an original that has finished by then is still cross-seeded. While waiting, only the original being waited for matters: when its downloader cannot be read, a read times out, or its file list cannot be read, the wait goes on instead of counting it as gone (a downloader whose read timed out is not read again for 90 seconds); other downloaders that cannot be read make no difference. When the original is paused, stopped or removed, or its downloader is deleted or disabled, the torrent is pushed as usual.

Before the cross-seeding job is created, pt-tools likewise confirms under the removal lock that the original torrent is still there: when it was deleted right after the search, another finished torrent with the same files is used, and when there is none the torrent is pushed as usual; when the downloader cannot be asked, the torrent is also pushed as usual.

When a cross-seeding job cannot be added to the downloader that holds the data: if that downloader is deleted or disabled, the cross-seed fails at once; if it stays unreachable, the cross-seed fails once the job has gone 24 hours without being added. The torrent is then pushed as usual.

"Exactly the same files" is checked as in step 3: every file has the same path and size, and the two layouts qBittorrent can rewrite are recognised; every file of the original must be selected for download and at 100%. When a site renamed the root folder or the files, they do not match and the torrent downloads as usual.

Once a new torrent has failed to cross-seed (withdrawn because the check stopped short of 100%, cancelled, or a check failed), later pushes of it no longer look for an original and push as usual: another copy of the same data would most likely not match either, and trying copies in turn would keep creating jobs. To cross-seed it again, retry it on the Records tab. Reseed before push downloads no extra torrent file (it uses the one the source already has), does not use the per site per day allowance and does not count in the statistics; a manual retry works like an IYUU retry: it downloads the torrent from the site and uses the allowance.

The RSS staged file stays while cross-seeding is in progress or waiting for the original; once it succeeds, the record becomes pushed to that downloader and the next round deletes the file. A wait for free does not read the site while cross-seeding; once it succeeds, the wait ends as pushed and the usual notification is sent, see [waiting for free](torrent-search.md#waiting-for-free). Like IYUU cross-seeds, a torrent cross-seeded instead is not organised into the library when it finishes (a subscription organises its own, see below): it uses the original's data, which is already in the library if the original was organised; to organise it, select it in the downloader web UI and click 整理入库. With the [periodic scan](media-library.md#when-organising-runs) on and the torrent in scope, the scan still organises it (it does not tell cross-seeds apart); once the original has records (failed and skipped ones count too) and holds all of the cross-seed's files, the scan no longer picks the cross-seed: organising it again would go over the same files, and a failed original is retried or corrected from the organise history instead. When a subscription's torrent is cross-seeded instead, it is recorded and counts as downloaded as usual (in the downloader that holds the data, with every episode in the torrent, not only the missing ones) and the notification is sent; once the cross-seed succeeds, the subscription asks library organizing to organise it; if the cross-seed fails, the row is removed, those episodes count as missing again, the reason goes into the run, and the next search pushes as usual; while waiting for the original, the push counts as a wait and the next search looks again, see [Downloaded torrents](media-subscribe.md#downloaded-torrents). Brushing only checks: it skips a torrent whose data is already elsewhere, see [brush entry conditions](brush.md#entry-conditions). Pushing a torrent on the web asks you first, see [reseed before push](torrent-search.md#reseed-before-push); batch pushes and App API pushes do not check.

## Rounds

The Rounds (轮次) tab keeps one entry per round (scheduled, Run now, continued or retry) with how it started, its result, how long it took and its counts; it keeps the latest 500, for at most 180 days. Open a round to see each step (the downloaders read, the batches queried, what was added, failed, skipped, and why it stopped) and every attempt in it. A round left unfinished when pt-tools exited is marked interrupted (被打断) at the next start.

While a round runs, the page header has Pause (暂停) and Stop (停止):

- Pause: the round stops after the torrent it is downloading and waits until you click Continue (继续); time spent paused does not count towards the 30 minutes. A pause longer than 24 hours stops the round, so a forgotten pause does not hold up the scheduled rounds.
- Stop: the torrent being downloaded is interrupted, is not recorded as failed, and is tried again as usual later; cross-seeding jobs already created are added and checked as usual. With Also cancel the jobs this round created that are not in the downloader yet (同时取消这一轮建的、尚未加入下载器的任务) ticked, those jobs are cancelled when the round ends.
- Continue: a round that stopped early (stopped, out of time, rate-limited by IYUU, or unfinished when pt-tools exited) can be continued from the Rounds tab, which queries only the part it had not finished; only the latest round can be continued. The next scheduled round also carries on from there, and the round after it reaches the end starts from the beginning again.

## IYUU requests and rate limits

IYUU recommends cross-seeding once a day and rejects several runs in a short time (辅种太频繁). Every IYUU request (reading the site list, reporting sites and queries, including the site list read by the Sites tab) follows these rules:

- Two requests are at least the gap between requests apart (3 seconds by default).
- Once today's requests reach the requests per day, no more are sent; the round stops early and the next day carries on from there.
- When IYUU answers too many requests (HTTP 429), pt-tools cools down until the later of its `Retry-After` and `X-RateLimit-Reset`, for at most 24 hours. A cooldown of up to a minute is waited out before querying again; a longer one stops the round. During a cooldown no scheduled round runs, and Run now and Continue are refused with the time the cooldown ends; replacing the token ends the cooldown.

The run status on the Settings tab shows how many requests each endpoint got today, until when the cooldown lasts and the last rate limit; each round on the Rounds tab shows its own request count.

## Deleting torrents and shared data

Auto-delete looks only at the original torrent: while the original is in the same downloader, the cross-seed is not deleted on its own, and when auto-delete deletes the original it deletes the cross-seed too (not a cross-seed with the keep tag, a protected tag or its H&R requirement not met, nor one outside the managed scope); while the original has a cross-seeding task in progress, auto-delete waits for the task to end before judging the original; once the original is gone (deleted by hand, by brushing, or at the end of its free period), the normal rules apply to the cross-seed. See [Auto-delete](auto-cleanup.md#cross-seeds-follow-the-original-torrent). Torrents added by reseed before push work the same way.

A cross-seed and its original torrent use the same files. When auto-delete (emergency cleanup, seeding competition and Delete other free torrents still unfinished after freeleech included), brushing removal or Delete dead torrents (删除失效种子) in the downloader assistant is about to delete data, pt-tools first checks whether another torrent in the downloader still uses the same data: if one does, only the torrent is removed and the data stays; when all the torrents sharing the data are deleted together, the data is deleted as usual. pt-tools compares the paths where the torrents keep their data: the same path counts as shared (for a qBittorrent multi-file torrent without a subfolder it compares the files).

Deleting a torrent with its data in a pt-tools torrent list (the downloader page, 不要这个种子 in a followed show's details, the app and the AI assistant) removes only the torrent and keeps the data when another torrent in that downloader still uses it, and also when the file list cannot be read to confirm it, and the result says which; deleting with data in the downloader's own interface deletes the files, and the torrents sharing them lose their data too. [Transfers](torrent-transfer.md) do not move torrents that share data with another torrent.

## Site seeding capacity

A cross-seed and its original torrent use the same files, stored once on disk, so the site seeding capacity (刷流容量上限 in the site details) counts that data once:

- While the original torrent is still in the same downloader, the cross-seed does not count towards its site's seeding total, and cross-seeding does not check that limit: a cross-seed is added even when the site is already at its limit.
- Once the original torrent is removed (deleted by hand or by brushing, or deleted by auto-delete without its data because the cross-seed has the keep tag or an unmet H&R requirement, or is outside auto-delete's managed scope), the data is held by the cross-seed alone and counts towards the cross-seed's site from then on.
- When several torrents share one copy of the data, only one of them counts: the one that was there first; if all of them were added by cross-seeding, the one added to the downloader earliest.
- When cross-seeding was withdrawn, failed or was cancelled and the same torrent was later downloaded as usual, it holds its own copy of the data and counts as usual.

pt-tools recognises shared data from its own cross-seeding records. Cross-seeds added by other tools, such as the IYUU client or MoviePilot plugins, are not recognised and still count.

Older versions failed to cross-seed when a site's seeding total had reached its limit, with the reason 站点容量已满 (site capacity full). Those records are not retried automatically; filter [Records](#records) by Failed (失败) and retry the ones you select.

## Records

The Records (记录) tab lists every record by the time of its last attempt, newest first, 20 per page: torrent, site and torrent ID, source (IYUU, or the reseed before push source), result, reason and time (a retry after 7 days updates the original record). Filter by result, site or source, or search by torrent name or info hash.

The result is the progress of the job (waiting to add, checking and so on), or cross-seeded (已辅种), withdrawn (已撤回, the check stopped short of 100%, or the original torrent was transferred to another downloader, and the torrent was removed), failed (失败, the download or a check failed), cancelled (已取消), deleted on site (站点已删除, the site no longer has the torrent), or job deleted (任务已删除, the record's job was deleted some other way). Clearing finished cross-seeding jobs writes each job's result into its record first, so the result in the record stays. Reseed before push has one more result, waiting for the original (等原种子下完), whose reason says how long it waits at most; it cannot be retried but can be deleted.

- Retry (重试): records that failed, were deleted on site, withdrawn, cancelled or whose job was deleted can be retried, up to 100 at a time. A retry runs a round in the background (shown as a retry on the Rounds tab) that does not query IYUU: it downloads and checks again with the site, torrent ID and info hash in the record. It ignores the site switches and whether the torrent was tried before, but it uses the per site per day allowance and skips a torrent once the allowance is used up; it also skips a torrent whose original torrent is no longer in the downloader or is being transferred (try again after the transfer ends), and, as in scheduled runs, a torrent that any enabled downloader already has. Retry rounds do not change Last run (上次运行) or the scheduled interval.
- Delete (删除): records whose job has not finished cannot be deleted; up to 500 at a time. After deleting, those torrents are tried again in a later round; today's used allowance and the statistics stay as they are.
- Cancel (取消): a job still waiting to be added to the downloader can be cancelled; one already added cannot.

The summary of each round also shows as Last run (上次运行) on the Settings tab, next to Next run (下次运行), roughly when the next round is (with cross-seeding on and a token set, by the interval; once it's due, it runs at the next check).

## Statistics

The Statistics (统计) tab covers a day, week, month, quarter or year range, or a custom one:

| Range   | Covers                                                                                           |
| ------- | ------------------------------------------------------------------------------------------------ |
| Day     | Last 30 days                                                                                     |
| Week    | Last 12 weeks                                                                                    |
| Month   | Last 12 months                                                                                   |
| Quarter | Last 8 quarters                                                                                  |
| Year    | Last 5 years                                                                                     |
| Custom  | A start and end date, up to 5 years: by day up to 62 days, by week up to a year, by month beyond |

- The number band at the top: succeeded, failed (withdrawn included), deleted on site, jobs created, skipped and IYUU requests; the small bars in each cell are the last 7 periods.
- The bar chart draws the cross-seeds that succeeded in each period, and its readout shows the period's created, failed, deleted on site, skipped and IYUU requests; Details (明细) lists every period as a table, newest first.
- By site (按站点) lists each site's created, succeeded, failed, deleted on site and skipped; Why skipped (跳过的原因) separates already in the downloader, tried before, the site's limit reached today, the site not taking part, and skipped after the checks (核对以后跳过; found only after downloading and checking: a job already in progress, or an original torrent being transferred, deleted right after the checks, or not confirmed to be there); IYUU requests (IYUU 请求) shows today's, the range's and the latest request.

Created, failed, deleted on site and skipped count on the day the attempt started; succeeded and withdrawn count on the day the job finished. Periods follow the server's time zone and weeks start on Monday. Every round checks again, so the same torrent counts as skipped once in every round. When upgrading from 1.0.0-rc.45 or an earlier preview, earlier cross-seeding records are added to the statistics approximately, by the time of the record; skips and IYUU requests are counted from the upgrade on. The attempt details are kept for 5 years.

## Notifications

With Round results set to every round or only when something changed, a notification goes to the chosen channels when each round ends. The title names the round, its result and how it started (for example 辅种：第 12 轮完成（定时）), and the body gives the numbers queried, found, added, failed, deleted on site and skipped, the time taken and the IYUU request count; a round that stopped early also says it can be continued. The body has only counts and status, never torrent names.

- Something changed means the round added cross-seeds, had failures, or did not finish (partly failed, stopped early, stopped, or could not start).
- A round interrupted because pt-tools exited sends nothing. Retry rounds follow the same setting.
- Each round sends once; a channel in its quiet hours gets it when they end; every delivery is recorded in the [audit log](chatops-quickstart.md#viewing-the-audit-log) (辅种结果).
- When a chosen channel is disabled or deleted, the notification is not redirected to another channel; on save, every chosen channel must still exist.

In message templates and custom webhooks this event is `reseed.round` (辅种结果); see [Message templates](notify-channels.md#message-templates) for its variables.

With In the daily report on, the [daily report](user-stats.md) gets the line 🌱 昨日辅种：建成 x · 成功 y · 失败 z · 站点已删除 w (created, succeeded, failed, deleted on site; 今日辅种 when the report covers today), counted for the day the report covers and the same way as the statistics (failed includes withdrawn; skips are left out); the line is left out on days without these. The daily report itself has to be turned on in Global settings (全局设置) first.

## Upgrading and rolling back

0.48.0 has no IYUU cross-seeding, so nothing is cross-seeded after going back to 0.48.0; the steps for going back are in [Upgrades and backups](upgrade.md#without-the-restore-feature).

When upgrading from 1.0.0-rc.45 or an earlier preview, a few things behave differently: the sites taking part are set with the switches on the Sites tab; the daily allowance counts attempts (deleting records no longer frees allowance); a torrent being downloaded when a round is stopped, runs out of time or pt-tools exits is no longer recorded as failed; a round that stopped early is carried on by the next round; during an IYUU cooldown no scheduled round runs and manual runs are refused. Rolling back to one of those previews removes these features, and cross-seeding runs the old way (by the list of site names); those previews treat an empty site list as every site, so rolling back after Turn all off would cross-seed every site: before rolling back, turn on the sites you want on the Sites tab.

Skip hash check (辅种跳过校验) came after 1.4.0. After rolling back to 1.4.0 or earlier it has no effect and cross-seeds are checked as usual; upgrading again brings the setting back.

When upgrading from 1.2.0 or earlier: if qBittorrent had rewritten the original torrent's paths following its Torrent content layout setting, the attempt was recorded as a file list mismatch (文件列表与原种子不一致), or as withdrawn (已撤回) when the setting had changed since and the check did not reach 100%. These records are not retried automatically; filter [Records](#records) by Failed (失败) or withdrawn (已撤回) and retry the ones you select.

## API

For `PUT /api/reseed/settings`, `excluded_paths` is an array of absolute path strings. Omit it to keep the current list or send `[]` to clear it.

| Method and path                              | Purpose                                                                                                                                                                                                                                                                                                                                     |
| -------------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `GET`, `PUT /api/reseed/settings`            | Read or save the settings; unknown fields are rejected. Without `token` the saved one stays and `""` clears it; without `site_names`, `iyuu_min_interval_seconds`, `notify_mode`, `notify_channel_ids`, `daily_report`, `push_enabled`, `push_sources`, `push_downloader_ids`, `push_incomplete` or `skip_hash_check` the saved value stays |
| `GET /api/reseed/sites`                      | IYUU sites and the matching pt-tools sites                                                                                                                                                                                                                                                                                                  |
| `PUT /api/reseed/sites`                      | `{"selected": true}` turns every site on, `false` turns every site off                                                                                                                                                                                                                                                                      |
| `PUT /api/reseed/sites/{site}`               | `{"selected": true}` turns one site on, `false` turns it off                                                                                                                                                                                                                                                                                |
| `POST /api/reseed/run`                       | Start a round from the beginning in the background: 202 with the round number; 409 while a round is in progress; 429 during an IYUU cooldown or at the daily request limit                                                                                                                                                                  |
| `GET /api/reseed/runs`                       | Rounds, newest first (`page`, `page_size`)                                                                                                                                                                                                                                                                                                  |
| `GET /api/reseed/runs/{id}`                  | A round with its steps; `GET …/attempts` lists its attempts                                                                                                                                                                                                                                                                                 |
| `POST /api/reseed/runs/{id}/pause`, `resume` | Pause or continue the round in progress                                                                                                                                                                                                                                                                                                     |
| `POST /api/reseed/runs/{id}/stop`            | Stop the round in progress; with `{"cancel_pending": true}` its jobs not yet in the downloader are cancelled too                                                                                                                                                                                                                            |
| `POST /api/reseed/runs/{id}/continue`        | Carry on from the latest round that stopped early: 202 with the new round number                                                                                                                                                                                                                                                            |
| `GET /api/reseed/records`                    | Records (by the time of the last attempt, newest first) with their job states; `result`, `site`, `q`, `page`, `page_size`                                                                                                                                                                                                                   |
| `POST /api/reseed/records/retry`, `delete`   | `{"ids": [...]}` retries the chosen records in the background (202 with the round number) or deletes them                                                                                                                                                                                                                                   |
| `POST /api/reseed/records/{id}/cancel`       | Cancel the record's job while it is still waiting to be added to the downloader                                                                                                                                                                                                                                                             |
| `GET /api/reseed/stats`                      | Statistics: `granularity` (day, week, month, quarter, year) with `periods`, or a custom `from` and `to` (YYYY-MM-DD, both included)                                                                                                                                                                                                         |
| `GET`, `DELETE /api/reseed/jobs`             | Cross-seeding jobs; DELETE clears finished jobs after writing their results into the records                                                                                                                                                                                                                                                |

All of them require a signed-in session.
