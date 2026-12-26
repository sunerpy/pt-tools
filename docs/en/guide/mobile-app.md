# Mobile app

The pt-tools mobile app shows the overview, torrents, sites and subscriptions when you are away from home, and lets you pause, delete or send torrents and manage subscriptions within the permissions chosen when pairing. The app reaches pt-tools through [remote access](remote-access.md): scan the QR code in the web UI to pair, and the app then tries the direct address first and falls back to a relay. Connections are end-to-end encrypted; a relay only forwards traffic and cannot read it.

The app runs on Android (no App Store release for iOS yet). The interface is in Chinese and English and follows the phone's language.

## Install

Android packages are published in the same [GitHub Release](https://github.com/sunerpy/pt-tools/releases) as pt-tools, and the app has the same version number as the server. There is one package per CPU architecture: most phones need `pt-tools-app-arm64-v8a.apk`, older 32-bit phones `pt-tools-app-armeabi-v7a.apk`. Open the downloaded file on the phone to install it; the first time, allow the browser or file manager to install unknown apps in the system settings. The `checksums.txt` in the same release lists the SHA-256 of each file so you can check the download. The first version, `1.0.0-rc.1`, was published on its own as `mobile-v1.0.0-rc.1`; every later version installs over it.

Versions with `-rc` are previews and are marked Pre-release. Previews and stable versions are signed with the same key, so a newer version installs over the old one and keeps the paired hosts. If you installed a test build from CI, uninstall it first.

## Pairing

1. In the pt-tools web UI, open System → Remote access, make sure remote access is on and a direct address or a relay is set, see [Turn on remote access](remote-access.md#turn-it-on).
2. Click Add device, choose the permissions (full control or read-only) and generate the QR code. The QR code is valid for 10 minutes and works once.
3. Open the app and tap Scan QR code, or copy the link from the web UI to the phone and paste it into Pairing link. Scan with the app itself, not the phone's camera or another scanner app: the QR code carries the pairing secret, and whoever reads it can pair.
4. Enter a device name (shown in the web UI's device list) and tap Pair.

After pairing, the window in the web UI shows that the device is paired and the app opens the overview. If the pairing window has expired, was used, or had too many wrong attempts, the app asks you to generate a new QR code in the web UI.

## Connection

- The app tries the direct address from the pairing link first (on the same network, or when it is reachable from outside), then the relays in order. The current method and address are under More → Connection & device.
- The app keeps the connection only in the foreground: it disconnects in the background and reconnects when you come back. It also reconnects when the connection drops.
- When the device's permissions change (for example from full control to read-only), the app reconnects at once and shows the new permissions.
- When the device is revoked in the web UI, or the host's keys change, the app shows Pair again, which takes you back to the pairing page.
- When remote access is turned off in the web UI, the app says so and tries again a little later.

## What you can do

| Page                       | Content                                                                                                                                                                                                              |
| -------------------------- | -------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Overview                   | Uploaded, billed download, ratio, bonus, seeding and unread messages across enabled sites, today's numbers, downloader speeds and free space, and how many torrents each downloader is seeding and their size        |
| Torrents                   | Torrents in your downloaders, filtered by state or title, in the sort order you choose; pause, resume, delete (with a confirmation, see [Deleting a torrent](#deleting-a-torrent) below)                             |
| Search                     | Search all enabled sites and re-sort the results; when sending one, choose the downloader, save directory, category and tags (with the usual disk-space and seeding-capacity checks)                                 |
| Media                      | Subscriptions (progress, missing episodes, search now, pause, delete), Library (the movies and shows organised into each library), recently added items, and Explore (trending, popular, search, subscribe directly) |
| More → AI assistant        | Chat with the AI assistant built into pt-tools; devices with full control can confirm actions, see [AI assistant](assistant.md#in-the-app)                                                                           |
| More → Sites               | Login status (days left before the inactivity limit), today's check-in, user data and unread messages; check in now                                                                                                  |
| More → Tasks, Brush        | Send history, and brush tasks with their active torrents and totals                                                                                                                                                  |
| More → Downloaders         | Downloader speeds, free space and versions                                                                                                                                                                           |
| More → Appearance          | Four themes (Light, Dark, Warm, Graphite) or follow the system (Light when it is light, Dark when it is dark); saved on this phone only                                                                              |
| More → Connection & device | Connection method and address, host, this device's name and permissions; reconnect, forget this host                                                                                                                 |

The download figures on Overview and under More → Sites are the billed download (what the sites count toward your ratio after free and discount promotions), not the amount actually transferred. See [Two kinds of download figures](user-stats.md#two-kinds-of-download-figures).

Downloader seeding at the bottom of Overview shows the same figures as the card of that name on the User Stats page of the web UI; see [Downloader seeding](user-stats.md#downloader-seeding) for how they are counted. There is one row per downloader, and a downloader that cannot be reached shows Unreachable with the reason, cut to at most two lines. It reads the full torrent list of every downloader, so it is read when Overview opens and when you pull to refresh, not on the timed refresh. The card is absent when the host runs an older version.

Pull down on Explore to refresh it. It also reloads when you come back to it from another page, so a subscription you deleted in the web UI no longer shows as Subscribed.

Library lists what has been organised into a library: one item per movie and one per season of a show, [imported existing files](media-library.md#importing-an-existing-library) included. Pick a library in the row at the top (only enabled libraries are listed; swipe sideways when there are many). Each item shows the year, how many episodes are in the library and which ones (for shows), the size and when the latest file was added. You can search by title (the title recorded when organising), pull down to refresh, and scroll to the bottom to load more. The page is absent when the host runs an older version.

Read-only devices don't see write actions (pause, delete, send, check in, subscribe).

### Deleting a torrent

Delete on a torrent row first asks how:

- **Torrent only (keep the data)**: the data stays in the downloader.
- **Downloader delete (with the data)**: the downloader's data is deleted too. When the library files are hard links, they stay and the space does not come back.
- **Delete completely**: also deletes the files this torrent organised into the library, seeding copies that use the same files, and the other hard links found in the folders pt-tools can see, with the same rules as [Delete completely](media-detail.md#ways-to-delete) on the web title page. Older hosts do not offer it.

After you select **Delete completely**, the host looks for other hard links. The app refreshes progress every 2 seconds. Check the torrents, library files and links before confirming. The host pauses subscriptions that downloaded this torrent by default. You can turn that off.

- Each torrent row shows whether the task and its data will be kept, removed together or removed with the data left in place. Use **Delete anyway** separately for each protected torrent you intend to remove. The app updates the list of hard links as you change these choices.
- Tasks can share a path across downloaders. Keeping the data for one keeps it for the whole group. If that path is also a library file selected for deletion, resolve the conflict before continuing. A separate hard link at a different path can be removed independently.
- Links in a disabled downloader's mapped folders appear in the retention notes. Files used by other organise records are listed separately. If the host cannot verify the files, it blocks deletion. Check your downloader and path mappings before scanning again.
- Check the file names in the notes. Removing a record can also remove its subtitles, NFO files and images even if the video is missing. Shared artwork is removed only when no video remains in that folder.
- Review the list again if a download task was recreated or its path or protection changed. If the scan has expired or the host reports a change, the app scans again and clears previous confirmations. After deletion, check each step and the space freed. A shield marks a link kept on purpose. Links outside the host's view can prevent space from being reclaimed.

Update both the host and app to see shared paths and the effect of the checkboxes. An older app can still read the scan. The host checks the files and protection rules again before deletion.

## Sorting and push options

- The first chip in the filter row of Torrents is the sort order (Date added with a down arrow by default). Tap it to choose the field (date added, date completed, title, size, progress, ratio, upload speed, download speed, time left, seeders, state) and Descending or Ascending. Tapping a field sorts by it and closes the panel; changing the direction applies at once. The host sorts the list before sending it, and the order stays when you change the state filter, filter by title, pull to refresh or the list refreshes on its timer.
- Next to Free only on Search is the order of the results: Default order is the order the host returned, or sort by published time, seeders, leechers, snatched or size. The results are sorted on the phone without searching again; results without a published time stay at the end in both directions.
- Both choices are saved on this phone and kept when you open the app again.

The download button on a search result opens the push panel. The torrent is sent only when you tap Send; closing the panel sends nothing:

| Item           | Contents                                                                                                                                                                                                                                                                                                               |
| -------------- | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Downloader     | The default downloader is selected first; each one shows its free space, or Unreachable                                                                                                                                                                                                                                |
| Save directory | Downloader default is selected first, which uses the downloader's own default directory (the same as the push dialog in the web UI); you can also pick one of the directories preset for the selected downloader under Downloader settings in the web UI (the one marked Default is listed first) or type another path |
| Category       | The categories used by torrents in the downloader (plus categories created in qBittorrent that no torrent uses yet); tap one to select it and tap again to clear it, or type a new one. Transmission has no categories, so this item only says so                                                                      |
| Tags           | The tags used by torrents in the downloader, several can be selected; type new tags in the field (separated by commas) and tap + to add them                                                                                                                                                                           |

When you switch downloaders, the save directory goes back to Downloader default and tags picked from the previous downloader's list are dropped, while tags you typed stay. If the categories and tags can't be read, the panel says why and offers Retry; you can still send. When the host runs an older version there are no preset directories or existing categories and tags, and you type them yourself.

## Following shows, brush tasks and statistics sharing

Subscription lists and details use the app interface. Creating or editing opens an editor bundled with the app. A series' details show its version lock: Version lock CHDWEB 1080p when locked, or Version lock (set by the first download) when it is on and nothing has been downloaded yet. Saving refreshes the original page; leaving an unsaved form asks whether to discard changes. In the editor, the back key or the back arrow at the top left first closes an open dropdown, the search preview results and the actions on a result; it leaves the editor only when none of them is open.

The editor has four blocks from top to bottom, with Save fixed at the bottom:

| Block                   | Contents                                                                                                                                                                                                                                                                                                                                                                                                                                   |
| ----------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ |
| Item                    | When creating: the title, year and season; tap Season 1, Season 2 and so on to switch seasons (the latest season by default, a drop-down when there are many). From the + at the top right of the Media page, enter the type and TMDB ID first and tap Look up. When you already follow this season it says so, and Edit it instead switches to that subscription. When editing, only the title and season are shown and cannot be changed |
| Organizing and download | Only enabled libraries of the same type are listed; Automatic says which library organizing will use, or that organizing will fail when no library fits. Below it a line sums up the downloader, save folder, category and tags and says which library they came from; Change opens the four fields. The save folder suggests the selected downloader's preset folders, or all of them when the downloader is Default                      |
| How to search           | Each word of Title includes and Title excludes is a tag: tap × to remove it, and add words in the field below. Quality profile, sites, and Search preview                                                                                                                                                                                                                                                                                  |
| When to search          | Series: the search schedule (one summary line; tap it to change), the start episode, Lock release version (when locked it shows Locked: CHDWEB 1080p; Clear lets the next downloaded version set the lock), Follow next season and Allow quality upgrades. Films only have Allow quality upgrades                                                                                                                                          |

When creating, the downloader, save folder, category and tags are filled in from the chosen library, with the same rules as the web, see [download settings for new subscriptions](media-library.md#download-settings-for-new-subscriptions): fields you changed yourself stay when you switch libraries, and Use library "X" next to them restores the library's value; when the library's downloader is disabled or deleted the default downloader is used and the summary says so. Editing fills nothing in: after you switch libraries a Use line appears, and the fields change only when you tap it.

Search preview searches the sites once with the season, sites, quality profile, title includes and excludes the form has now; nothing is pushed and the subscription is not saved. The results fill the screen in three tabs, Matching, Rejected and Not this season, as in the web's [trial search](media-subscribe.md#trial-search).

- It waits at most 25 seconds. Cancel stops only this search, and you can try again right away; on a timeout it asks you to choose fewer sites.
- Tap a group for its actions: Copy title, Copy subtitle, Only or Not this release group, Pick part of the title to add to Title includes or Title excludes, Lock this version, and Start from this torrent when saving (new series only). After copying, the page says Title copied; on Android 13 and later the system shows its own notice and the page does not repeat it.
- The actions only change the form and take effect when you tap Save. After you change the form, the results say the conditions changed; tap Try again with the new conditions. The line next to Search preview shows the last result.

On a read-only device the editor can only be viewed, without Search preview or Save. When the host is an older version without these features, the editor works as before: you enter the type, TMDB ID and season yourself, the download settings are not filled in, and there is no Search preview.

More → Brush supports creating, editing, enabling, disabling and deleting tasks, and viewing run records. Deleting requires confirmation. These editors can manage brush tasks without opening the full web administration interface.

The top of the brush page shows earnings by day, week, month, quarter, or year: the current and previous period's upload and download, a chart with one bar per period (tap or drag across it to see that period's upload, download, added and removed counts), and each task's earnings in the current period. The figures are the same as on the web page; see [Earnings and the daily report](brush.md#earnings-and-the-daily-report). On older hosts without period statistics this section is hidden and tasks keep showing today's earnings.

When a task has [run windows](brush.md#run-windows) and is pausing adding right now, its row shows the reason and when adding resumes (for example 暂停加种，17:30 起恢复). Run windows and [low-yield rule groups](brush.md#low-yield-rule-groups) are set in the web UI; editing a task in the app keeps them unchanged.

More → Sites provides statistics and period deltas, with an entry to statistics posters. Posters reuse the web styles, palettes and site selection. Usernames, site names and logos are masked by default, and masking resets whenever the editor opens. Export a PNG to storage or open the Android system share sheet; cancelling sharing does not automatically send or save the image.

Vue editors and poster resources ship inside the APK. Business data still comes from the host through the encrypted connection. The app does not require a browser login or pass device private keys to the page. Unsupported features prompt an upgrade on older hosts while existing features remain available. Read-only devices may view data and export posters, but cannot save subscription or brush configuration.

The built-in assistant uses the model configured on the host. Changes require an explicit confirmation card before execution; cancellation and repeated confirmations do not repeat the action. Configure and enable the assistant in the web UI first.

## Privacy

- The app only talks to your pt-tools: site icons and TMDB posters are fetched by pt-tools and sent to the phone over the encrypted connection, so the phone never contacts the sites or TMDB.
- This device's private key stays in the phone's secure storage (Android Keystore). Forget this host only removes the record on the phone; the device record stays in the web UI, where you can revoke it.
- A relay only sees connection metadata (hostId, IP addresses, times and traffic sizes), see [remote access](remote-access.md#audit-and-security).

## FAQ

**Pairing says the host has no pairing window open**: the QR code expired or was already used. Click Add device in the web UI again.

**The app keeps showing Connecting**: the phone can't reach the direct address or any relay. Check in the web UI under System → Remote access that the relay shows as connected. When you are away from home, the direct address must be reachable from outside, or set up a relay, see [Run your own relay](remote-access.md#run-your-own-relay).

**The app says the host uses a different App API level**: pt-tools changed the App API in an incompatible way. Install the new version of the app.
