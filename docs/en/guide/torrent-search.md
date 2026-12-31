# Torrent search

Download → Torrent search (下载 → 种子搜索) searches your sites for torrents and pushes the one you pick to a downloader. There are two ways to search:

- **Keyword search**: type a keyword and press Enter. The results are a table, as in 0.48.0.
- **Search by title**: while typing, pick a film or series from the drop-down. pt-tools searches every site for that title, scores each result against a quality profile, merges copies of the same release into one card and, for a series, says which episodes a release would fill in.

## Keyword search

Type a keyword and press Enter or click Search (搜索). With no sites selected every enabled site is searched; the row below the box narrows it to a few. With M-Team selected, a section menu appears next to the site selector: it searches the general section (M-Team 综合区) by default, and the adult section only when you choose M-Team 成人区; other sites are not affected. A search waits at most 30 seconds; sites that did not answer are listed under Sites without results (没返回的站点) and do not hold up the others.

Among the selected sites, HDSky, SpringSunday, HDDolby and M-Team each get a category filter button that filters by the site's own categories: the conditions you pick are sent to that site with the search and the site returns the filtered list; the number on the button is how many conditions apply to that site. With no sites selected, so that every site is searched, no category filters are sent. M-Team has separate categories for the general and adult sections, and the ones shown follow the section menu; HDDolby can only filter by category. When Show dead/alive (显示断种/活种) is left empty, your setting on the site applies, which on most sites shows alive torrents only. Every new set of conditions searches the site again: HDSky limits how often it can be visited (once per 60 seconds), so every search pt-tools makes on HDSky (torrent search, search by title, follows, brush list reads) queues and goes out one at a time, each at least 61 seconds after the previous one finished; a search that cannot wait that long sends nothing to the site, and HDSky's entry says "站点要求两次搜索至少隔 61 秒，还要等 N 秒才能再搜，这次没搜" (the site needs at least 61 seconds between searches, N more seconds to wait, not searched this time). HDDolby's API allows at most 50 requests an hour.

| Toolbar                                        | What it does                                                                                                                                                                           |
| ---------------------------------------------- | -------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| All, Films, Series, Anime, Music (全部、电影…) | Filters by the torrent's category; torrents whose site gives no category are counted separately and can be shown as well                                                               |
| Free only (仅免费)                             | Only free torrents                                                                                                                                                                     |
| Filters (筛选)                                 | Filters by the resolution, source, release group and so on parsed from the title, see [Filters](#filters)                                                                              |
| Sort (排序)                                    | By seeders, leechers, snatches, size, upload time or site                                                                                                                              |
| Columns (列设置)                               | Which columns the table shows                                                                                                                                                          |
| Save search (保存搜索)                         | Saves the keyword, sites, sort order, category, Free only, M-Team section and category filters; saved searches are listed under Saved searches (已保存的搜索), and one click reruns it |
| Recent searches (最近搜索)                     | The button to the right of the box lists the last 8 searches; click one to run it again                                                                                                |

Under each title the row shows what was parsed from it: resolution, source, platform, codec, HDR, release group and Chinese subtitles, next to the site's category and H&R. Push to downloader (推送到下载器) asks for the downloader, save path, category and tags; the push goes through the usual disk space protection and site seeding capacity checks. For a series torrent, Follow (追剧) starts following the show from that torrent (see [follow and subscribe](media-subscribe.md#starting-from-a-torrent)). The More (更多) menu at the end of each row has Wait for free (等免费) and Don't want (不要), see [waiting for free](#waiting-for-free) and [blocking](#blocking) below.

**Free only (仅免费) filters the search results.** Manual pushes and Batch push (批量推送) skip the discount check and do not automatically pause downloads when the free period ends. The site may count any further traffic towards your download total. On supported sites, use [Wait for free (等免费) or Wait for free in bulk (批量等免费)](#waiting-for-free) to have pt-tools check the discount before pushing and pause unfinished downloads when the free period ends.

For a manual or batch push, turn off Start immediately (添加后立即开始) to add new tasks paused. When it is on, the downloader’s own auto-start setting still applies. This switch controls only the initial state.

Avoid editing the database to schedule a pause. A time without a time zone is read as UTC. For example, if you enter 10:43 Beijing time without an offset, the scheduler reads it as 18:43 Beijing time. If the log warns about a missing time zone (缺少时区), pause any affected downloads in the client first. Then compare the site’s free period end time with the local time in the log.

## Search by title

### Picking a title

Type at least 2 characters and pause for half a second: the drop-down lists the matching series and films on TMDB (the first 5 of each), with the year, the type and whether you already subscribe to it or have it in the library. Click one, or select it with the arrow keys and press Enter: the title becomes a token in the box and the search by title starts. Pressing Enter without picking a suggestion runs a keyword search as before.

The Find releases (搜资源) button on a card in Media → Explore (媒体 → 探索) opens this page with that title. Search by title uses TMDB: released builds have a TMDB API key built in; builds from source need a key under [media recognition](media-recognize.md#tmdb-api-key) first.

The × on the token removes the title and returns to keyword search, with the box showing the keyword of the last keyword search. Typing in the box while a title is selected filters the results by torrent name; it does not search again.

### What is searched and what counts as a match

The search is the same as a subscription's active search: first the English or original name (films with the year, series with the season, such as `The Last of Us S02`), then the Chinese name; when you already subscribe to this season, the subscription's own name and aliases are used. Every enabled site is searched, waiting at most 60 seconds.

Torrents are matched to the title with the subscription rules (name or IMDb ID, year, season, see [finding releases](media-subscribe.md#finding-releases)). Torrents that do not match are hidden; the last line of the results says how many there are, and clicking it lists them with the reason. When the subscription has Title includes or Title excludes, torrents that fail them count as not fitting the profile.

Search by title only reads: it creates no subscription, pushes nothing, writes no run history and changes no subscription settings.

### The side panel

The side panel shows the title: poster, year and type, and for a subscription that it is being followed and the locked version; Title details › (条目详情 ›) opens the title's [details page](media-detail.md).

- **Season**: a series can switch season; the latest season is the default.
- **Episode cells**: one cell per episode, coloured by where the episode stands: in the library (green), downloading (blue), waiting for the locked version (primary colour), missing (orange), not aired yet (grey). The sentence below says which episodes are missing and which are downloading. Click a cell to show only results that contain that episode; click it again to clear.
- **Profile**: the quality profile of this season's subscription, or the default profile from the settings when there is no subscription or it has no profile. Pick another one or Ignore profile (不按档案); the choice only applies to this search and does not change the subscription.
- **Filters**: see [Filters](#filters).

In a window narrower than 1280 pixels the side panel folds into a row above the results with a Filters (筛选) button that opens the same content from the right.

### Result cards

Above the results: how many results there are, how many cards they were merged into and how many fit the profile; when sites did not answer, how many, with each site's reason on hover. Sort by profile score (the default), seeders, size or upload time; without a profile, the default is seeders.

One card is one release:

- **Profile score, top left**: the profile's score scaled to 0–100. A torrent whose resolution, source and codec are each the profile's first choice, with every preferred Remux, HDR, Chinese subtitles and preferred release group the profile asks for, scores 100. One that fails the profile shows Not a fit (不符合); without a profile it shows Ignore profile (不按档案).
- **Top right**: the episodes this release would fill in, for example "能补上 E08" (fills E08); "E07 正在下载（HDSky）" (E07 downloading from HDSky) when those episodes are already downloading; the reason when it does not fit the profile, for example "不符合：分辨率 1080p 不在档案里" (not a fit: resolution 1080p is not in the profile); for a film, whether it is already downloading or in the library. When the subscription has a version lock and this card is a different version, a second line says "不是锁定的版本（HHWEB）" (not the locked version).
- **Under the title**: the site's subtitle, size, upload time and the parsed tags.
- **Sites**: one row per site carrying this torrent, with seeders, the discount (time left for free torrents) and the H&R requirement. The first row is the preferred one, in the same order a subscription picks releases (see the scoring in [quality profiles](media-subscribe.md#quality-profiles)). Other sites are folded into "另有 N 个站点" (N more sites); open it to push from any of them.

Cards whose episodes are all in the library are folded; click one to open it.

Pushing opens the same push dialog as keyword search. The push carries the title, so when the download completes, library organising uses that title instead of recognising the torrent name (see [library organising](media-library.md#which-files-are-organised)). Torrents that do not fit the profile have a Push anyway (仍然推送) button and can be pushed as well. The dialog adds Create a folder per title (按条目建子目录), following the switch in the subscription settings by default: when on, the torrent goes into a folder named after the title under the save path (each downloader's default save path when none is given), see [per-title download folders](media-subscribe.md#per-title-download-folders); when a downloader's default save path cannot be read, the torrent is pushed to the original save path and the result says so.

The bottom right of each card has Wait for free (等免费) and Don't want (不要), see [waiting for free](#waiting-for-free) and [blocking](#blocking) below.

### Merging copies of a release

Merge same release (合并同一资源), at the right of the search bar, is on by default: the same release on different sites becomes one card. When sites give an InfoHash, torrents with the same InfoHash are merged; otherwise torrents with the same size (to the byte), resolution, release group and episode range are merged. A torrent without an InfoHash that looks like several releases with different InfoHashes gets a card of its own and is merged into none of them. With the switch off, each torrent on each site is its own card.

## Reseed before push

With [reseed before push](reseed.md#reseed-before-push) on and Manual push, asks first (手动推送（先问）) among its sources, pushing a torrent from keyword search or search by title first looks in the downloaders:

- A finished torrent has exactly the same files: you are asked whether to cross-seed instead, download as usual or cancel. Cross-seeding adds the new torrent only to the downloader that holds the data (whether or not you chose it), uses that data, starts seeding only after the check reaches 100% (no check with [Skip hash check](reseed.md#skipping-the-check) on and the data in qBittorrent) and downloads nothing; none of the other downloaders you chose get it. Choosing Cross-seed checks the torrent from the dialog once more (still there, finished, exactly the same files); if it no longer matches, nothing is pushed, the reason is shown, and you can push again to look afresh. If none of the downloaders you chose can be reached, cross-seeding fails too (one of them runs the pre-push checks). A torrent cross-seeded instead is not organised into the library when it finishes (for the periodic scan exception see [reseed before push](reseed.md#reseed-before-push)); to organise it, select it in the downloader web UI and click 整理入库.
- A torrent with exactly the same files is still downloading (downloading, queued or checking): Cross-seed (改为辅种) is disabled, and pushing again once that torrent has finished offers it (every push reads the downloaders again; a downloader whose torrent list is very slow to read, and whose read did not finish in time this time or last time, uses its latest read from the past 90 seconds, which may still show old progress, or is left out this time when there is none); you can download as usual. Paused or stopped copies do not count: the torrent is pushed as usual without asking.
- The same torrent is already in another downloader, or is already being cross-seeded: you can push as usual or cancel.
- None of these, or every downloader you chose already has the torrent: it pushes as usual without asking.

After you choose, the torrent file is downloaded from the site again. Batch pushes, the App and the AI assistant do not check.

## Filters

Filters (筛选) is in the toolbar for keyword search and in the side panel for search by title. Both filter on what was parsed from the torrent titles:

| Group                   | Options                                                             |
| ----------------------- | ------------------------------------------------------------------- |
| Resolution              | 2160p, 1080p…, highest first                                        |
| Source                  | WEB-DL, BluRay, Remux…                                              |
| Platform                | Streaming platforms such as Netflix or Tencent Video (腾讯视频)     |
| HDR                     | HDR10, Dolby Vision (杜比视界)…                                     |
| Release group           | Most torrents first                                                 |
| Subtitles and discounts | Chinese subtitles, free, no H&R                                     |
| Codec, episodes, site   | Under More filters (更多筛选) in the side panel for search by title |

Several options in one group are combined with "or", groups with "and". The number next to an option is how many results remain with the other groups as they are now selected: ticking an option does not turn the other options in its own group into 0. Options with 0 cannot be ticked. A group with no options (for example when no result names a platform) is not shown. In keyword search, Filters applies to the results left after the category and Free only filters, and a new search clears it.

## Blocking

Click Don't want (不要) to block a torrent you do not want (a fake, out-of-sync audio, poor picture), optionally with a reason. Subscriptions no longer pick a blocked torrent: both torrents from RSS and torrents found by active search skip it, and the run log says "已拉黑：原因" (blocked: reason). A block is keyed on the site and the torrent ID, so the same release uploaded again elsewhere is not blocked; deleting a subscription and creating it again keeps the block.

| Where you click                                                                        | What is blocked                                                        | Which subscriptions it affects                                                            |
| -------------------------------------------------------------------------------------- | ---------------------------------------------------------------------- | ----------------------------------------------------------------------------------------- |
| Don't want (不要) on a card in search by title                                         | Every torrent on the card (the same release on several sites together) | This title only (for a series, this season)                                               |
| More → Don't want (更多 → 不要) on a keyword search row                                | This torrent                                                           | Every subscription                                                                        |
| Don't want this torrent (不要这个种子) under Torrents downloaded in a follow's details | This torrent                                                           | The subscription's title, see [follow and subscribe](media-subscribe.md#blocked-torrents) |

With Don't want on a card in search by title, when this season has a subscription you can also tick Not this release group again (以后也不要这个制作组), which adds the preferred torrent's release group to the subscription's title exclusions. Blocked torrents are hidden by default and the last line of the results says "已拉黑 N 条" (N blocked), with the title and the reason when there is only one. Click "已拉黑 N 条" to show them greyed out at the end; each site row has Unblock (移出黑名单), and a card whose torrents are all blocked also has Unblock all (全部移出黑名单) at the bottom right.

Torrents blocked in keyword search stay in the results with Blocked (已拉黑) under the title, and the More menu offers Unblock (移出黑名单) instead. Every blocked torrent is listed under Blocked torrents (拉黑的种子) on the Follow and subscribe (追剧与订阅) page, with the title it applies to, the reason and the time; you can unblock it there too.

## Waiting for free

For a torrent that is not free yet that you want to download once it is: click Wait for free (等免费) at the bottom right of a card in search by title (it uses the card's first torrent on a site that supports waiting), or More → Wait for free (更多 → 等免费) on a keyword search row. This opens the push dialog in wait-for-free mode: pick one downloader, fill in the save path, category and tags (as for a push), and choose how long to wait (the default wait in Settings, 7 days; at most the longest wait, 30 days by default and up to 365). There is no Start after adding (添加后立即开始) switch.

Every 5 minutes, a background task looks at the torrents that are due. It first checks local records to see whether a wait is still needed, without reading the site: a blocked torrent is cancelled. A torrent that was pushed somewhere else after you registered it and is still in that downloader, or one already in the chosen downloader (when its hash is known: given at registration, or learned when the torrent file was downloaded or from a push), is marked as downloaded elsewhere. None of these send a notification. A torrent pushed before you registered it, one a brush task is managing (brush tasks remove torrents by their own rules at any time), and one removed after it was pushed keep waiting as usual; when a copy a brush task is managing is in the chosen downloader and its hash is known, the site is not read that round, and once the brush task has removed it the wait goes on and the torrent is pushed when it is free. A copy a brush task has handed back to you counts as yours: the wait is then marked as downloaded elsewhere (when the hash is not known, as already in the downloader at push time), with no push and no notification. When the wait's own push got an error from the downloader (or was cut off by the round) although the torrent was in fact added to the chosen downloader, seeing it there later (the torrent record was filled in as pushed, the downloader has its hash, or a new push is told it is already there) ends the wait as pushed, also when this happens at expiry or at the failure limit, with the usual "等到免费了，已推送" notification noting that the torrent may still be paused. This only applies when the last result was that push error or cut-off; after any other result (not admitted, a brush task managing it and so on), or when a push from elsewhere added the torrent, the wait is marked as downloaded elsewhere as above. For the rest it reads the current discount from the torrent's details page:

- Free, with more free time left than Act early, minutes before freeleech ends (免费期结束前提前处理, see [configuration](../configuration.md#when-freeleech-ends); at least 5 minutes; permanent free torrents skip this check): pushed to the chosen downloader, through the usual disk space protection and site seeding capacity checks, and paused if it has not finished when the free period ends. A "等到免费了，已推送" (free now, pushed) notification is sent. A torrent that is already free when you create the wait is pushed straight away.
- Not free yet, not enough free time left, no known end of the free period, or the push was stopped by disk space protection or site seeding capacity: checked again after the recheck interval (30 minutes by default; the actual interval varies between 80% and 120% so a batch of torrents does not hit the site at the same moment).
- The discount could not be read, the torrent file could not be downloaded or the push failed: retried after 1, 2, 4 and 4 hours; after 5 times in a row it stops waiting and sends a notification with the last reason.
- Not free by the time the wait ends: it stops waiting and sends a "等免费到期了" (wait for free ended) notification.
- With [reseed before push](reseed.md#reseed-before-push) on, a free torrent is first looked for in the downloaders before it is pushed: when the same torrent is in another downloader, the wait ends as downloaded elsewhere (a copy a brush task is managing does not count, and the torrent is pushed as usual); when a torrent with exactly the same files exists, it is cross-seeded instead. While cross-seeding (or waiting for the original to finish) the site is not read; once cross-seeding succeeds, the wait ends as pushed and the usual "等到免费了，已推送" notification is sent, naming the downloader that cross-seeds it. When cross-seeding fails, the torrent is pushed again as usual.

Only sites whose torrent details can be read support waiting; on other sites the button is greyed out. By default at most 200 torrents can be waiting at a time, and the same torrent can only have one wait. Notifications go to every enabled notification channel; for the events and their variables see [message templates](notify-channels.md#message-templates). Waits registered in bulk, through the API or by a search subscription that end or stop in a round are combined into one notification per round ("等免费：这一轮 N 条到期、N 条不再等"); waits registered one at a time still get one notification each, and so do pushes.

Requests per site are capped per hour (120 by default): detail reads are spread over the 5-minute rounds (at most 10 per round), and every search a [search subscription](#registering-from-a-search) runs counts as one request too. When a site has many waits due, what a round cannot read is read in the next one, and the sites take turns. Within a site, torrents seen free in search results come first, then those ending within 24 hours (the earliest first), then the rest by their next check time. Downloading the torrent file does not count against the cap: it only happens once a torrent is free and about to be pushed, and holding it back would miss the free period.

**Wait for free in bulk** (批量等免费): tick some rows in keyword search and click Wait for free in bulk on the selection bar. The dialog only takes torrents on sites that support waiting (it says how many were left out). After you pick the downloader, save path, category, tags and how long to wait, it first does a trial run and shows how many torrents would be registered (their total size, and how many have an unknown size) and how many are skipped and why; nothing is saved until you click Register N (登记 N 条). These torrents are skipped: the same torrent already has a wait record (waiting, pushed, ended, stopped or cancelled; to wait again, use Wait for free on that single torrent), the torrent records show it was pushed before (including RSS pushes and archived records), it is blocked, or the number of waits is at the limit. Registering in bulk only writes the records and never pushes; once a torrent is free the background check pushes it by the rules above. Up to 200 at a time.

### Registering from a search

To have pt-tools look on a site on a schedule and wait for free on what it finds: on Download → Wait for free → Search subscriptions (下载 → 等免费 → 搜索订阅) click New (新建), or in keyword search select exactly one site that supports waiting and click Register on a schedule… (定时登记等免费…) next to Save search. That carries over the current keyword, site, M-Team section and the site's category filters. A search subscription searches one page on **one site** at its interval and registers the matching torrents as waits (their source reads Search subscription, 搜索订阅). It never pushes anything itself: pushes still only happen in the later checks, which read the details and push once a torrent is free, by the rules above.

- **What to search** (搜什么): the site (only sites that support waiting are listed), the M-Team section, the keyword, the site's category filters, a size range, and only torrents published in the last N days. The keyword may be empty; then the subscription reads the site's latest page and local matching picks what you want.
- **Local filtering** (本地筛选): the results are filtered again locally, without a request to the site. Matching works as in [filter rules](filter-rules-tv-series.md#pattern-types), with keywords, wildcards or regular expressions, against the title, the subtitle or both; the exclusion is a regular expression, and a torrent whose title or subtitle matches it is dropped. Fill in at least one of the keyword and local matching.
- **One per title** (按作品去重): the work key is a regular expression that takes a title's name or catalogue number out of the torrent title (or the subtitle when the title does not match), and only one torrent is registered per work. A group named key is used when there is one; otherwise the groups are joined, and otherwise the whole match is used. Only letters and digits are kept, ignoring case (`ABC-123` and `abc123` are the same work). Examples: catalogue numbers `(?P<key>[A-Z]{2,6}-?\d{2,5})`, show names `^(?P<key>.+?)[. ]S\d{2}`. When a page has several releases of the same work, Which one to keep (同一作品留哪个) picks one: switch to the newer release (the default), switch to the larger one, or keep the first one registered.
- **Replacing** (替换): only the subscription's own wait that is still waiting is replaced. The old one ends as Replaced by a newer release (换成了新版本), without a notification, and its note names the new one. Waits registered by hand, in bulk, through the App API or by another subscription are left alone, but they block the same work from being registered; so do works that were pushed and works you cancelled in this subscription.
- **Where to register** (登记到哪里): downloader, save path, category, tags and the longest wait for each torrent, as for wait for free in bulk. When the longest wait in Settings is lowered, a subscription with a longer wait registers with the current limit, and the list says so.
- **Running** (运行): how often to search (60–1440 minutes, 120 by default), the most torrents to register per run (1–200, 20 by default), and the on/off switch. Each round runs at most 4 subscriptions that are due, so with many subscriptions the actual interval is longer than set. Every search counts against the site's hourly request cap; when the hour's requests are used up the search moves to the next hour. When a search fails, the next one waits 30 minutes, then 1 hour, 2 hours and so on (never longer than the interval), and the list shows the reason in red.

When a waiting torrent (registered anywhere) shows as free in the search results, it is checked first in that round; a torrent registered earlier in the same round that is already free can be pushed in that round too. Registering skips torrents the same way wait for free in bulk does: torrents that already have a record, were pushed or are blocked, and nothing more is registered once the number of waits is at the limit.

Trial run (试运行) searches once with the form as it is, even before saving, and lists the torrents that would be registered, replaced or skipped, with the reasons. It registers nothing and does not change existing waits; the search counts as a request. When a subscription is deleted or switched off while its search is running, that run registers nothing and records no result. The list shows each subscription's conditions, its last and next run and the last result; click Waiting N (在等 N) or Pushed N (已推送 N) to jump to the list filtered to its waits. Deleting a subscription keeps the waits it registered; tick "同时取消它登记、还在等的 N 条" to also cancel the ones still waiting.

Download → Wait for free (下载 → 等免费) has four tabs:

- **List** (列表): every wait with the downloader it goes to, the discount seen last (with the time left for a waiting one), its state (waiting, pushed, ended, stopped, cancelled; an ended one also says why: pushed once free, already in the downloader, downloaded elsewhere, ended, stopped, cancelled, blocked or replaced by a newer release), what the last check found, when it is checked next, how many times it was checked and where it was registered from (a search subscription's name, or "已删除", deleted, once the subscription is gone). Filter by state, source, site and title, and page through all the records. A waiting one can be given a new end time (改到期; later than now, at most the longest wait in Settings from now) or cancelled (取消).
- **Search subscriptions** (搜索订阅): see [registering from a search](#registering-from-a-search) above.
- **Statistics** (统计): what became of the waits registered in the last 7, 30 or 90 days: how many were registered, became free and were pushed, and where the rest went; the median time from registering to the first free reading; and one table by source and one by site. The site table shows the requests in the current hour (detail reads and subscription searches, against the hourly cap) and all requests in the last 24 hours. "Became free" is only recorded from this version on.
- **Settings** (设置): the most waits at a time (200 by default, 1–2000), the longest wait in days (30 by default, 1–365: a site-wide free on sites such as M-Team may take more than a month to come), the default wait in days (used when a wait is registered without a number of days; 7 by default, at most the longest wait, and lowered with it), the most requests per site per hour (detail reads and subscription searches; 120 by default, 10–600), and the recheck interval for torrents that are not free yet (30 minutes by default, 10–1440). Lowering the number of waits or the longest wait does not change waits that already exist. Waits are stored in the database, so they carry on after a restart or an upgrade with the same expiry; Stop RSS tasks (停止 RSS 任务) does not affect them either.

## Phone

On a phone, search by title puts the season, the profile and a Filters (筛选) button in a row under the box. The title card shows the poster and the episode cells (tap the name for the title details), and the result cards show the same content as on the desktop, stacked, with Wait for free (等免费) and Don't want (不要) as the two halves at the bottom of each card. Filters open from the bottom; the selection only applies after tapping "Show N results" (看 N 条结果), and closing the panel without it changes nothing. The discount group on the phone also has 50%. When sites did not answer, a line of its own under the summary says so; tap it for each site's reason.

## Troubleshooting

**No suggestions while typing**: when TMDB is not set up or cannot be reached, no drop-down opens and Enter runs a keyword search as usual. Builds from source need a TMDB API key under [media recognition](media-recognize.md#tmdb-api-key) first.

**Search by title finds few results**: the last line of the results, "对不上这个条目的 N 条" (N do not match this title), counts the torrents that did not match; open it for the reasons. When the torrent names differ from the names on TMDB, add a recognition word under [media recognition](media-recognize.md). A title you do not subscribe to is searched with the names on TMDB only; a keyword search shows how the sites name its torrents.

**The profile score is 0 or says Not a fit**: the top right of the card says why. Try another profile or Ignore profile; neither changes the subscription.

**A wait for free never pushes**: on Download → Wait for free, the wait's note says what the last check found (for example "还没免费（现在是 50%）", not free yet, 50% now) or why the push did not happen. When disk space protection stopped the push, it is pushed at the next check once there is space. When the next check time has passed but the wait is not checked and the note does not change, the site may have used up its requests for the hour: Statistics shows how many requests the site had this hour, and checking resumes in the next hour.

**A search subscription registers nothing**: run its Trial run (试运行). Every search result says why it was not registered: local matching did not match, published too long ago, the same work was pushed or is already waiting, the keep rule says not to switch, the torrent already has a record, and so on. Last result (上次结果) says how many torrents the last run found and registered; when it is red the search failed, and the reason is next to it.
