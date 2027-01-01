# Auto-delete and disk protection

pt-tools can delete torrents automatically. This manages disk space over long periods of ratio building and following series, and keeps the disk from filling up.

## Overview

Auto-delete checks the torrents in your downloaders on a schedule and, following the rules you set, deletes the torrents that meet them, together with their data files, to free disk space.

Which automatic deletion handles which torrents:

- Torrents pt-tools pushed follow the auto-delete rules (with a tag or all-torrents scope, the torrents in that scope too).
- Torrents a brush task is managing follow the brush task's own rules; see [Brushing](./brush.md#relation-to-auto-cleanup).
- Torrents pt-tools added by cross-seeding follow their original torrent: they are not deleted on their own while the original is there, and are deleted together with it when auto-delete deletes the original; see [Cross-seeds follow the original torrent](#cross-seeds-follow-the-original-torrent).
- Torrents with `pt-tools-keep` or a protected tag, and torrents that have not met their H&R requirement, are not deleted by any automatic feature.

**Key features**:

- **Safety first**: by default only the torrents pt-tools pushed itself are managed; torrents you added by hand are left alone
- **H&R protection**: torrents with an H&R requirement are recognised and not deleted before they have seeded long enough
- **Keep with one click**: click Keep (保留) in the torrent list on the Downloader page and the torrent gets the `pt-tools-keep` tag, which every automatic feature leaves alone; see [Keeping torrents](#keeping-torrents)
- **Flexible conditions**: seeding time, ratio, inactivity and other conditions, combined with AND or OR
- **Seeding competition**: delete or only pause a torrent when far more people seed it than download it; see [Seeding competition](#seeding-competition)
- **A floor for disk space**: disk space protection (on by default) blocks new pushes when space runs low and clears existing torrents in order of priority
- **Push blocking**: RSS downloads and manual pushes stop automatically when free space falls below the threshold, so the disk does not fill up
- **Strict scope**: cleanup always respects the management scope; even an emergency cleanup never deletes torrents outside it
- **Safe with several downloaders**: each downloader is managed on its own, with torrents matched exactly through database records

## Settings

Configure it on the Rules → Auto cleanup (规则 → 自动清理) page of the web interface. The other options appear once you turn on Enable auto-delete (启用自动删种) in the Auto-delete (自动删种) card.

### Basic settings

| Setting                                                | Default    | Meaning                                                        |
| ------------------------------------------------------ | ---------- | -------------------------------------------------------------- |
| **Enable auto-delete (启用自动删种)**                  | Off        | The main switch                                                |
| **Check interval (检查间隔（分钟）)**                  | 30 minutes | How often the cleanup runs; at least 5 minutes                 |
| **Delete the data files too (删除时连数据文件一起删)** | On         | Whether a deleted torrent's downloaded data is deleted as well |

When another torrent in the downloader still uses the data (a torrent added by [IYUU cross-seeding](reseed.md) uses the same files as the original torrent, for example), only the torrent is deleted and the data stays, even with Delete the data files too turned on, so that the other torrent keeps its data. pt-tools compares the paths where the torrents keep their data: the same path counts as shared (for a qBittorrent multi-file torrent without a subfolder it compares the files, and only a common file counts). When all the torrents sharing the data are deleted together, the data is deleted as usual.

### Cross-seeds follow the original torrent

A torrent added by [IYUU cross-seeding](reseed.md) or [reseed before push](reseed.md#reseed-before-push) uses the same files as its original torrent. Deleting it alone frees no space, and deleting it right after its check means the disk was read for nothing. So auto-delete looks only at the original torrent:

- While the original torrent is in the same downloader, the deletion conditions (Delete other free torrents still unfinished after freeleech included), seeding competition and emergency cleanup never pick the cross-seed on its own.
- When auto-delete deletes the original torrent, the cross-seeds following it are deleted too (and their own cross-seeds), whatever their minimum keep time and even while they are downloading or being checked; when no other torrent uses the shared data, the data is deleted with them. To keep one cross-seed on its own, give it the keep tag or a protected tag.
- A cross-seed with the keep tag or a protected tag, or with its H&R requirement not met, is not deleted along, and neither is a cross-seed outside the managed scope (auto-delete never touches torrents outside it): the original torrent is then removed without its data. Emergency cleanup does not pick such an original, as deleting it would free no space.
- While the original torrent has a cross-seeding task in progress (the new torrent is still waiting to be added to the downloader, or being checked), that round does not delete the original; the preview lists it among the protected torrents and names the cross-seed. The rules apply again once the task ends. Deleting the original would leave the task without data, so the cross-seed would fail and [reseed before push](reseed.md#reseed-before-push) would then download everything in full.
- Once the original torrent is gone (deleted by hand in the downloader, by a brush task, or at the end of its free period), the cross-seed stays and the normal rules apply to it. While the original is outside the managed scope, auto-delete does not delete it, and the cross-seeds following it stay too.
- pt-tools recognises cross-seeds by its own cross-seeding records: the ones that succeeded and the ones whose task is still running, in the same downloader and at the same location as the original torrent (not when the data was moved, or when the same torrent was later downloaded separately). Torrents cross-seeded by other tools are not recognised and are handled as normal torrents. When the cross-seeding records cannot be read, that round deletes nothing.

### Management scope

Three modes decide which torrents auto-delete manages:

| Mode                                                                | Meaning                                                                                              | Safety                                                          |
| ------------------------------------------------------------------- | ---------------------------------------------------------------------------------------------------- | --------------------------------------------------------------- |
| **Torrents pushed by pt-tools only (仅本应用推送的种子)** (default) | Matched exactly through database records: only the torrents pt-tools pushed and recorded are managed | ⭐⭐⭐ Safest                                                   |
| **Match by tag (按标签匹配)**                                       | Every torrent in the downloader that has the given tags                                              | ⚠ Torrents you added by hand with the same tags are managed too |
| **All torrents in the downloader (下载器中所有种子)**               | Every torrent in the downloader                                                                      | ⚠⚠ Includes torrents pt-tools did not add                       |

> **Recommendation**: always use Torrents pushed by pt-tools only. Use the other modes only once you fully understand the risk.

**The scope guarantee**: whichever scope you choose, auto-delete, emergency cleanup included, **strictly respects** it and never deletes torrents outside it. With Torrents pushed by pt-tools only, for example, even an emergency cleanup triggered by a nearly full disk will never delete a torrent you added to the downloader by hand.

### Deletion conditions

A torrent that meets the configured conditions is marked for deletion.

| Condition                                                                                        | Meaning                                                                                                   | Example       |
| ------------------------------------------------------------------------------------------------ | --------------------------------------------------------------------------------------------------------- | ------------- |
| **Seeding time over (做种时间超过（小时）)**                                                     | Can be deleted after seeding for N hours                                                                  | 72 hours      |
| **Ratio reached (分享率达到)**                                                                   | Can be deleted once the ratio is ≥ N                                                                      | 2.0           |
| **Inactive for over (不活跃超过（小时）)**                                                       | Can be deleted once it is seeding and has not uploaded or downloaded anything for N hours                 | 48 hours      |
| **Low-efficiency seeding (低效做种)**                                                            | Can be deleted once it has finished, seeded for over N hours and its ratio is still below M               | 3 hours / 0.5 |
| **Delete other free torrents still unfinished after freeleech (其他免费种子免费过了没下完就删)** | Free torrents whose subscription did not choose Pause or Delete, still unfinished after their free period | On/Off        |
| **Act on high seeding competition (做种竞争度过高时处理)**                                       | Delete or pause when seeders per leecher (S/L) exceed the limit                                           | 30            |

Inactivity is judged by the time the downloader recorded for the torrent's last upload or download (qBittorrent and Transmission both record it), not by the speed at the moment of the check: a torrent that usually uploads but happens to be at 0 when checked is kept, and a torrent that has uploaded nothing since it finished is deleted N hours after it finished. When the downloader does not report that time, pt-tools uses the time the torrent finished, then the time it was added. A torrent that is uploading or downloading at the moment of the check is not inactive, and neither is a paused one. Low-efficiency seeding only applies when both of its values are filled in.

**Condition logic (条件关系)**:

- **OR mode (任一满足即删（OR）)**, the default: a torrent is deleted when any one condition is met. Good for freeing space quickly.
- **AND mode (全部满足才删（AND）)**: every configured condition has to be met at the same time. More conservative, for getting the most out of each torrent.

Delete other free torrents still unfinished after freeleech is checked on its own, whatever the condition logic: when it is on, a torrent whose free period has passed before it finished is deleted even in AND mode. It covers only free torrents pushed by pt-tools within the management scope whose RSS subscription has Unfinished when freeleech ends set to Do nothing, plus manually pushed ones; torrents set to Pause or Delete are handled at the end of freeleech instead (see [RSS subscriptions](rss-subscription.md#freeleech-eligibility-and-pausing)). Only the keep tag, the protected tags and H&R protection stop it: it does not wait for the minimum keep time and ignores Protect downloading torrents, because once freeleech is over, further downloading counts. The free period follows the site details the RSS subscription read most recently: if the site extends freeleech, pt-tools waits for the new end time; if freeleech is cancelled or ends early, it counts as ended once the subscription has read that.

> A condition set to 0 is ignored. With the seeding time at 72 hours and the ratio at 0, for example, only the seeding time counts.

### Seeding competition

A torrent with many seeders and few leechers rarely uploads much more. With Act on high seeding competition (做种竞争度过高时处理) ticked, every auto-delete run compares the number of seeders in the whole swarm with the number of leechers (S/L), and acts on a torrent once that exceeds the S/L limit (30 by default):

| Setting                    | Default    | Meaning                                                                                                                                                                                           |
| -------------------------- | ---------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| **S/L limit (S/L 上限)**   | 30         | Seeders ÷ leechers above this counts as high competition; with no leechers the seeder count is used. At least 1                                                                                   |
| **When exceeded (超标时)** | Pause only | Pause only (只暂停): the torrent is paused and can be resumed on the Paused torrents page. Delete (删除): the torrent is deleted, with or without its data according to Delete the data files too |

- Only torrents that are seeding, have finished, and were pushed to this downloader by pt-tools (they have a push record) count, and they must be within the management scope. Torrents added to the downloader by hand are never judged by competition, even when the scope is all torrents. A torrent with 0 seeders is not judged.
- Like the other deletion conditions it follows the [protection rules](#protection-rules): torrents with the keep tag or a protected tag, torrents that have not met their H&R requirement, downloading torrents (when Protect downloading torrents is on) and torrents added less than the minimum keep time ago are neither deleted nor paused. Torrents a brush task is managing follow the task's own rules.
- Like the free-period deletion it is checked on its own and ignores the condition logic, so it applies in AND mode too. A torrent that meets another deletion condition is deleted for that condition, and competition is not checked.
- Once you start a torrent that competition paused, in the downloader or on the Paused torrents page, competition no longer pauses it; the other deletion conditions still delete it when they match. Paused torrents are judged by the other deletion conditions as well.
- It runs at the auto-delete check interval (30 minutes by default) and is not checked while Enable auto-delete is off. qBittorrent reports the swarm counts in its torrent list; for Transmission pt-tools reads the tracker status of every torrent once per run and takes the highest counts reported by working trackers. A torrent whose counts cannot be read is not judged that run, and the preview says how many there were.

### Disk space protection

| Setting                                                               | Default | Meaning                                                                      |
| --------------------------------------------------------------------- | ------- | ---------------------------------------------------------------------------- |
| **Enable disk space protection (启用磁盘空间保护)**                   | On      |                                                                              |
| **Minimum free space (最低剩余空间（GB）)**                           | 50 GB   | New pushes stop when free space falls below this                             |
| **Extra space kept from brushing (刷流额外保留空间（GB）)**           | 30 GB   | Brush tasks add only while this much is free on top of the minimum; 0 off    |
| **Emergency cleanup when below the minimum (空间低于下限时紧急清理)** | On      | Below the minimum, delete extra torrents by priority and start a check early |

Brush tasks on qBittorrent 5.3 and later can [check space by save path](brush.md#check-space-by-save-path). With this option enabled, the task checks the disk holding that folder before adding torrents. Turning off global disk protection sets the threshold to zero for these tasks. Pending downloads and reservations still count.

**Emergency cleanup with multiple volumes** uses the minimum free space on the disk holding the client's default save folder. Low space on another brush volume stops additions there without triggering emergency cleanup. If the client has a volume group or any task with **Check space by save path** selected (even a disabled task), emergency cleanup can only add a completed torrent to its list when both the save folder and the content path match the default disk's group. Assign a group to the default save folder too. If its group cannot be determined, extra cleanup is skipped. Regular deletion rules still apply.

Disk space protection works in **two ways**:

1. **Push blocking** (at the entrance): when an RSS download or a manual push finds that the downloader's free space is below the threshold, the push is skipped and no more torrents are added to the downloader. As soon as a batch finds that space is short, it stops processing the remaining torrents. Free space is the downloader's reported free space, minus what unfinished torrents still have to download, minus the size of newly pushed torrents the downloader doesn't list yet (once listed they count by the downloader's remaining size, not twice; one never listed stops counting after 15 minutes).
2. **Emergency cleanup** (existing torrents, when Emergency cleanup when below the minimum is ticked): when the scheduled auto-delete check finds free space below the threshold, it force-deletes torrents within the management scope in order of a combined score, highest first, even if they do not meet the deletion conditions above; a push that runs short of space also makes auto-delete start a check early. With the box unticked, low space only blocks pushes: no extra torrents are deleted and no check starts early. Each of these raises the score:
   - paused
   - a high ratio
   - a long seeding time
   - inactive (not uploading at the moment)
   - a large size (frees the most space)

**Extra space kept from brushing** (刷流额外保留空间): brush tasks keep the space above the minimum full; each torrent a task removes is replaced in the next round, so new episodes of followed series, RSS downloads and manual pushes keep being stopped at the minimum. A brush push therefore needs free space, after the torrent, to stay at or above the minimum plus this amount, while followed series, RSS, manual pushes and free watches still check only the minimum. When free space falls inside that band, the brush round stops adding and the run history says why; space is not below the minimum, so this does not count as low space and does not start an emergency cleanup. When long-term seeding data fills most of the disk, brush tasks stay stopped until more space frees up. Set it to 0 to keep nothing extra, so brushing checks only the minimum like every other push.

With disk protection enabled, the extra reserve for brushing still applies if an existing configuration has a minimum of 0 GB. With 30 GB reserved and 20 GB available, a brush task cannot add a 1 GB torrent. This limit alone never starts emergency cleanup. Set the extra reserve to 0 to remove that limit.

> **Note**: emergency cleanup strictly respects the management scope. If the deletable torrents within the scope cannot free enough space, nothing outside the scope is deleted; push blocking then keeps new torrents out, so the disk fills no further.

Emergency cleanup deletes extra torrents only when deleting the data files is turned on: removing a task from the downloader alone frees no disk space. When working out how much space is still missing, it counts the torrents the deletion conditions already selected, so it does not delete more than needed. Deleting one of several torrents that share data frees no space: when all of them can be deleted, emergency cleanup picks them together and counts the space once; when one of them is protected or outside the managed scope, it picks none of them (a cross-seed following its original that only hits the minimum keep time or Protect downloading torrents does not count; see [Cross-seeds follow the original torrent](#cross-seeds-follow-the-original-torrent)).

### Protection rules

These torrents are not deleted, even when they meet the deletion conditions:

| Rule                                                | Default  | Meaning                                                                                                                |
| --------------------------------------------------- | -------- | ---------------------------------------------------------------------------------------------------------------------- |
| **Keep tag (保留标签)**                             | Built in | Torrents with the `pt-tools-keep` tag are not deleted; it cannot be removed. See [Keeping torrents](#keeping-torrents) |
| **Protect downloading torrents (保护下载中的种子)** | Off      | Torrents that are downloading or being checked are not deleted                                                         |
| **Protect H&R torrents (保护 H&R 种子)**            | On       | Torrents that have not yet met the site's H&R seeding time are not deleted                                             |
| **Minimum keep time (最短保种时间（小时）)**        | 24 hours | Torrents added to the downloader less than N hours ago are not deleted                                                 |
| **Protected tags (保护标签)**                       | Empty    | Torrents with these tags are not deleted (type a tag and press Enter; add as many as you like)                         |

The minimum keep time and Protect downloading torrents do not stop a cross-seed from being deleted together with its original torrent; see [Cross-seeds follow the original torrent](#cross-seeds-follow-the-original-torrent).

The keep tag, the protected tags and H&R (when Protect H&R torrents is on) are not only for the regular deletion conditions: emergency cleanup, seeding competition and the deletion when the free period ends (for subscriptions set to Delete) skip these torrents too, and a torrent the free-period end would have deleted is paused instead, with the reason shown on the Paused torrents page. Brush tasks skip torrents with the keep tag or a protected tag when deleting, and judge H&R by the task's own rules. When the H&R information cannot be read (a database error), pt-tools cannot tell which torrents are protected: that round deletes nothing, and a deletion at the end of the free period becomes a pause.

Title details use the same protection rules: whether a torrent in Torrents for this season can be deleted, and which torrents are protected when [deleting a title](media-detail.md#deleting-a-title), follow the settings here, so a change here applies there too. In the delete dialog each protected torrent needs its own Delete anyway (仍然删除) tick.

Protection rules win over the deletion conditions, and emergency cleanup does not delete protected torrents either; Delete other free torrents still unfinished after freeleech is the exception, stopped only by the keep tag, the protected tags and H&R protection, and so is a cross-seed deleted together with its original torrent. For example, with a minimum keep time of 24 hours and low-efficiency seeding set to 3 hours with a ratio below 0.5, a torrent added to the downloader less than 24 hours ago is kept however low its ratio is, and is deleted only once it has been there for 24 hours. To have such torrents deleted sooner, lower the minimum keep time. Preview what would be deleted (预览会删哪些) lists the protected torrents and the rule each one hits (for example how many hours of the minimum keep time are left).

### Keeping torrents

To hold on to a torrent (for example a free torrent an RSS feed pushed that you want to keep), select it in Downloads → Task list (下载 → 任务列表) and click Keep (保留) on the bulk bar, or right-click it and choose Keep. The torrent gets the `pt-tools-keep` tag, Keep shows in front of its title, and hovering over it lists the automatic features that skip it. When every selected torrent is already kept, the same bulk bar button becomes Unkeep (取消保留), and the right-click menu has Unkeep too; once the tag is removed, auto-delete handles the torrent by its rules as usual.

- Auto-delete (including emergency cleanup and seeding competition), the deletion at the end of a free period and brush task deletion do not delete torrents with this tag, and seeding competition does not pause them.
- Keeping a torrent a brush task is managing hands it over to you: the brush task stops managing it and never adds the same torrent again. If you unkeep it later, auto-delete handles it by its rules; it does not go back to the brush task.
- To keep every torrent one RSS feed pushes, set that subscription's Tag (标签) to `pt-tools-keep`. You can also put the tag on a torrent directly in the downloader.
- An automatic deletion reads the downloader's torrents again right before it runs and checks the latest tags, so a torrent kept a moment earlier is not deleted in that round either; when the torrent has already been deleted, Keep reports that it is no longer in the downloader.
- Transmission has no separate tags, so `pt-tools-keep` is a label. pt-tools reads the torrent's current labels, adds or removes it and writes the whole list back; if another program changes the same torrent's labels at the same moment, one of the two changes can be lost.
- Keep is only in the web torrent list; the mobile app and MCP do not have it.

## How it runs

### The RSS push flow (at the entrance)

```
1. The scheduled RSS task fires and reads the feed for its list of torrents
2. The .torrent files are downloaded to the local disk
3. For each torrent file waiting to be pushed:
   a. check whether it has expired, was already pushed or already exists
   b. check disk space (when protection is on):
      - enough space → push the torrent to the downloader
      - not enough space → skip this torrent and stop processing the rest
```

### The auto-delete flow (existing torrents)

```
1. Go through every configured downloader
2. Get the downloader's list of torrents
3. Keep the "manageable" torrents according to the management scope (strictly)
4. Leave out protected torrents (keep tag / protected tags / H&R / downloading / minimum keep time; for free torrents still unfinished after freeleech only the first three) and torrents whose data a cross-seeding task in progress needs, leave the torrents a brush task is managing to the brush task, and let the cross-seeds whose original torrent is there follow it instead of judging them
5. Evaluate the deletion conditions: free period ended → regular conditions (in AND or OR mode) → seeding competition; an original torrent to delete takes the cross-seeds following it along
6. Check disk space (when protection and emergency cleanup are on):
   - enough space → delete only the torrents that meet the conditions
   - not enough space → force-delete within the scope by score until space recovers (an original torrent and the cross-seeds following it are picked together)
7. Read the torrent list and the cross-seeding tasks in progress again; torrents that are gone, have just got the keep tag or a protected tag, or whose data a new cross-seeding task now needs are not deleted (nor the cross-seeds that were to follow them), and a torrent to pause that is no longer seeding is not paused
8. Delete and pause, update the database and write the log
```

### Preview and the last run

- Preview what would be deleted (预览会删哪些) runs the flow above with the rules on the page (unsaved ones too) without deleting anything. For each downloader it shows how many torrents the downloader has in total, how many are in scope, how many are protected, which ones would be deleted or paused, and why (the condition it meets, or low disk space and emergency cleanup; seeding competition shows the seeder and leecher counts). Torrents whose data other torrents still use are marked as deleting the torrent only and keeping the data, and torrents that competition would pause are marked as pause only. An actual run works with the torrents in the downloader at that time.
- The protected torrents this round keeps can be expanded in the preview, each with the protection rule it hits: the keep tag, the protected tag it carries, the H&R seeding time required and done so far (with H&R upload target (H&R 上传量达标) filled in, also the upload multiple required and uploaded so far; always protected when the site gives no requirement), downloading or being checked, how many hours of the minimum keep time are left, or that a cross-seeding task in progress needs its data (naming the cross-seed). Torrents a brush task is managing (recognised by the brush task's records, not by the `pt-tools-brush` tag) are deleted by the brush task's own rules; the preview shows how many there are. It also shows how many cross-seeds follow an original torrent that is still there; when the original is deleted this round, they are listed among the torrents to delete, with the reason that they follow the original.
- Below the card is the last run's result (how many each downloader deleted and paused, and why a downloader couldn't be checked or a deletion or pause failed) and roughly when the next run is. These start over when pt-tools restarts.

## H&R protection

H&R (Hit and Run) is a rule on some private trackers: after downloading a torrent you have to seed it for a certain time, or you are penalised.

**How it works**:

1. When pt-tools pushes a torrent, it records the H&R flag and the required seeding time the site gives: RSS, brush tasks, subscriptions and pushes from the search page record them (also when you choose Cross-seed (改为辅种) for a push from the search page); App and MCP pushes record them only if the torrent was searched within the hour before; IYUU cross-seeding and the qBittorrent-compatible entrance do not. See below for older records that need verification
2. By default, either a site-wide rule (for example, GGPT or TJUPT) or an individual torrent flag activates H&R protection. On sites such as OurBits that flag individual torrents, unmarked torrents have no site-wide requirement.
3. When the site's built-in rules have no seeding time, the H&R seeding requirement (hours) (H&R 做种要求（小时）) filled in the site's settings is used; once it is filled in, torrents pushed earlier use it too
4. When the site's rules say that uploading a multiple of the torrent's size also meets H&R, fill in H&R upload target (times) (H&R 上传量达标（倍）) in the site's settings (for example 0.9): once a torrent has finished downloading and its total upload reaches that multiple of its size, its H&R counts as met, even if it has not seeded long enough or the site gives no seeding time. Unfinished torrents are not judged by upload; the size is the one recorded when the torrent was pushed, or the downloader's when none was recorded. The default is 0 (not used), so only seeding time counts; once it is filled in, torrents pushed earlier use it too
5. A torrent with an H&R requirement that has not yet seeded long enough (and, with an upload target filled in, has not uploaded enough either) is protected and not deleted; when the required seeding time is unknown (no built-in rule and nothing filled in), the torrent is protected as well
6. Sites and torrents without an H&R requirement are not affected

**Use torrent flags only**

In the site settings, H&R policy (H&R 判定) shows whether the built-in definition applies H&R site-wide. Enable Use torrent flags only (只看单种标记) only if the site enforces H&R per torrent and flags can be detected reliably. A missed flag could cause early deletion. The switch is off by default.

Search results distinguish site-wide rules from individual flags. The task list and brush history retain the decision made when each record was created. Changing the setting preserves existing protections, and later checks can add newly detected H&R flags. Site rules and your fallback seeding hours still determine the required time. On a site with a site-wide rule, a push by ID without a verifiable search result keeps site-wide protection. Older records may show the individual flag as unknown.

**Existing OurBits records after an upgrade**

Older web pushes could miss an H&R flag. The upgrade to database version 18 marks existing OurBits records as pending verification (待核实) if they were pushed or have a hash and have no H&R flag. This includes archived records. With Protect H&R torrents enabled, auto-delete keeps these torrents even if they meet the seeding time or upload target. The migration leaves new unflagged torrents alone.

1. Check the protected torrents in Preview what would be deleted. Verify the torrent ID and H&R icon on the OurBits details page. Check that the original downloader still has the torrent.
2. On the web torrent search page, clear the search cache (清除搜索缓存) and search OurBits alone. If the flag matches the site, immediately push the same torrent to **the downloader that already has it**. If the task is gone, stop here. Pushing it would download it again.
3. When the downloader reports a duplicate and the server matches the site, torrent ID and torrent file hash, the search result resolves the pending flag. Marked torrents remain subject to their seeding requirement. Unmarked torrents lose the temporary protection. Run the preview again to check. A cache miss or hash mismatch keeps the pending flag. An unmarked result also preserves a previously confirmed H&R flag.

> **Note**: a wrong H&R upload target lets H&R torrents be deleted too early, and the site records an H&R. Leave it at 0 unless the site's rules say H&R can be met by upload.

> **Note**: not every site provides H&R information. When a site returns no H&R flag and its built-in definition has no H&R rules either, pt-tools cannot recognise H&R torrents. Set a reasonable minimum keep time as an extra safeguard. Cross-seeds deleted together with their original torrent are not protected by the minimum keep time: if a site counts cross-seeds towards H&R too, give those cross-seeds the keep tag or a protected tag.

## Several downloaders

With several downloaders configured:

- each downloader is **handled separately**, without affecting the others
- with Torrents pushed by pt-tools only, each torrent is matched to its downloader as recorded in the database (by downloader ID, so a renamed downloader is still recognised)
- a torrent of downloader A is never treated as one of downloader B

## Example configurations

Torrents of [brush tasks](brush.md) are removed by the task's own removal rules, and auto-delete's conditions leave them alone; the setups below cover torrents from RSS, following and manual pushes.

### Scenario 1: ratio building through RSS (recommended)

A conservative setup that suits most people:

| Setting                                                                                      | Value                            |
| -------------------------------------------------------------------------------------------- | -------------------------------- |
| Management scope (管理范围)                                                                  | Torrents pushed by pt-tools only |
| Condition logic (条件关系)                                                                   | OR                               |
| Seeding time (做种时间超过（小时）)                                                          | 72 hours                         |
| Ratio (分享率达到)                                                                           | 2.0                              |
| Delete other free torrents still unfinished after freeleech (其他免费种子免费过了没下完就删) | On                               |
| Protect H&R (保护 H&R 种子)                                                                  | On                               |
| Minimum keep time (最短保种时间（小时）)                                                     | 24 hours                         |
| Disk space protection (启用磁盘空间保护)                                                     | On, at least 50 GB               |

### Scenario 2: little disk space

Keeping the disk from filling up comes first:

| Setting                            | Value                            |
| ---------------------------------- | -------------------------------- |
| Management scope                   | Torrents pushed by pt-tools only |
| Condition logic                    | OR                               |
| Seeding time                       | 48 hours                         |
| Ratio                              | 1.0                              |
| Inactive time (不活跃超过（小时）) | 24 hours                         |
| Disk space protection              | On, at least 50 GB               |

### Scenario 3: aiming for a high ratio

Torrents are deleted only once they have been put to full use:

| Setting               | Value                            |
| --------------------- | -------------------------------- |
| Management scope      | Torrents pushed by pt-tools only |
| Condition logic       | AND                              |
| Seeding time          | 168 hours (7 days)               |
| Ratio                 | 3.0                              |
| Protect H&R           | On                               |
| Minimum keep time     | 48 hours                         |
| Disk space protection | On, at least 100 GB              |

> In AND mode, a torrent is deleted only when it has seeded for more than 7 days **and** reached a ratio of 3.0.
> Combine it with disk space protection and a generous free-space floor, so that a high ratio target does not let torrents pile up until the disk is full.

## Staged torrent file cleanup (intermediate .torrent files)

> **Not to be confused**: this section is about the intermediate `.torrent` files in pt-tools' local **staging folder**, **not** the seeding tasks in qBittorrent that auto-delete above manages. The two are completely separate cleanup mechanisms.

### What is cleaned

After RSS downloads a torrent, pt-tools first writes the `.torrent` file to a local staging folder (`{torrent file folder}/{tag}/`, with file names like `siteName-torrentID.torrent`), then pushes it to the downloader. Over a long run, when some torrents keep failing to push, are skipped, or belong to an RSS subscription that is no longer processed, these staged files pile up and take disk space ([issue #450](https://github.com/sunerpy/pt-tools/issues/450)).

The cleanup described here deals **only with these locally staged `.torrent` files** and never touches any data in the downloader.

### When it runs

It runs once at the end of every RSS push round for each site, and **does not need auto-delete's main switch**. It runs whether the round processed every torrent, stopped part-way because of disk protection, or skipped some torrents for being too large (a `defer` in the code guarantees this).

### How files are judged

Each of the site's `.torrent` files in the staging folder is checked in turn and deleted when any of these applies:

| Condition                                                                                                       | Meaning                                                                                                                                                                                                                                                |
| --------------------------------------------------------------------------------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ |
| No matching record in the database                                                                              | An orphaned file; deleted                                                                                                                                                                                                                              |
| Marked in the database as pushed successfully                                                                   | A leftover copy after the push; deleted                                                                                                                                                                                                                |
| The retry count has reached the maximum number of retries                                                       | Considered unrecoverable; deleted                                                                                                                                                                                                                      |
| Not pushed, and the file was last modified longer ago than the retention time                                   | Stuck waiting to be pushed; treated as stale and deleted                                                                                                                                                                                               |
| Not pushed, and the file is recent (still within the retention time)                                            | Still in the normal retry window; kept                                                                                                                                                                                                                 |
| Not pushed, while [reseed before push](reseed.md#reseed-before-push) is in progress or waiting for the original | Kept however old the file is (the unified cleanup too); once cross-seeding has a result, the rules above apply; a file whose wait has ended is left for the next push, and cleaned up only once another retention period has passed after the deadline |

**Why the file's mtime and not the last check time in the database**: every RSS round refreshes the torrents' last check time in the database. Judging staleness by that field would mean that a torrent which is "seen every round but never pushed" never goes stale, and that was the root cause of the files piling up. With the file system's modification time instead, old files that have been piling up for a long time are recognised and removed in the next round.

### Settings

It reuses the existing **Staged torrent retention in hours (暂存种子保留时长（小时）)** setting under Global settings → Staged torrent cleanup (全局设置 → 暂存种子清理) (`RetainHours`, 24 hours by default) as the threshold for stale files, so nothing else needs to be set.

- With the retention time at `0`, staged file cleanup is **off**, which keeps the behaviour of earlier versions.
- With any other value, a file last modified before "now minus the retention time" is treated as stale.

### Limits and safety

- Staged file cleanup **only deletes local intermediate `.torrent` files** and never deletes data that is downloaded or seeding in the downloader. Even when a file is marked as pushed in the database, only this local staged copy is deleted; the task in the downloader is not affected.
- **Known limitation**: staged file cleanup runs as part of the RSS push flow. When a site's RSS subscription has been deleted or disabled, no task triggers a cleanup of the `.torrent` files left in its folder any more. Delete them by hand, or add the subscription again to trigger one cleanup.

### Skipping oversized torrents

Issue #450 also fixed "an oversized torrent that trips disk protection blocks the pushes after it": an oversized torrent is now skipped and the remaining torrents are still processed (the reason is recorded in the torrent's `last_error`), so the whole round is no longer interrupted. The skipped torrent's `.torrent` stays in the staging folder to be retried once disk space recovers, and is eventually removed by the same mtime staleness rule.

## Cleaning the whole work folder (.pt-tools)

> **How this differs from the two sections above**: auto-delete above manages **seeding tasks** in the downloader; staged file cleanup runs in a single site's RSS push flow and only handles the tag folders of **current subscriptions**. The work folder cleanup in this section is a **separate, on-demand** mechanism: in one go it clears the **logs, staged torrents and old backups** that pile up in the whole `~/.pt-tools` work folder, and it scans **every** tag subfolder of `downloads`, whether or not an RSS subscription still uses it. That closes the gap where folders left behind by a deleted subscription could not be reached.

### What is cleaned

The work folder cleanup works only inside **three fixed allow-listed folders** of the `~/.pt-tools` work folder:

| Category  | Folder                  | What is cleaned                                                                                                                              |
| --------- | ----------------------- | -------------------------------------------------------------------------------------------------------------------------------------------- |
| `logs`    | `~/.pt-tools/logs`      | Rotated log **backups** (`all-*.log`, `debug-*.log.gz` and so on), with the same retention as log rotation (number of backups and days)      |
| `staging` | `~/.pt-tools/downloads` | `.torrent` files that are no longer needed, in **every** tag subfolder (pushed, orphaned, at the maximum retries or past the retention time) |
| `backups` | `~/.pt-tools/backups`   | Old configuration backups `*.json`: the **most recent N** by modification time are kept (5 by default) and the rest deleted                  |

The `staging` category judges files by the same rules as staged file cleanup (it reuses `RetainHours` and `MaxRetry`; with `RetainHours<=0` it uses the default of 24 hours instead, and the category stays on). The difference is that the work folder cleanup scans **every** tag subfolder under the allow-listed root `~/.pt-tools/downloads`, not only those of current RSS subscriptions.

### Red lines: files that are never deleted

These files are **hard-coded red lines**: whatever the category and whatever the options, they are **never** deleted:

- **The database**: `torrents.db` and its `torrents.db-wal` and `torrents.db-shm`
- **The encryption key**: `secret.key` (losing it makes every site cookie impossible to decrypt)
- **The log files being written**: `all.log`, `debug.log`, `info.log` and `error.log` (only the rotated backups are deleted, never the files being written)

There is also a **folder red line**: if you set Torrent file folder (种子下载目录, `DownloadDir`) in Global settings (全局设置) to an absolute path **outside** `~/.pt-tools` (a mounted data disk, for example), the work folder cleanup **never touches that folder**. The scan root of `staging` is **fixed** at `~/.pt-tools/downloads`; the `DownloadDir` setting is never read to widen the cleanup.

### Two ways to run it

#### Command line: `pt-tools clean`

| Option           | Default | Meaning                                                                                              |
| ---------------- | ------- | ---------------------------------------------------------------------------------------------------- |
| `--dry-run`      | `true`  | Preview mode: lists the files that **would be deleted** without deleting them                        |
| `--confirm`      | `false` | Confirms a real deletion (destructive; **without it the command only previews and deletes nothing**) |
| `--category`     | Empty   | Limits the cleanup to some of `logs,staging,backups`, separated by commas; empty means all three     |
| `--keep-backups` | `5`     | How many of the most recent backups the `backups` category keeps                                     |

```bash
# Preview what would be cleaned (the default; safe, deletes nothing)
pt-tools clean

# Preview the logs category only
pt-tools clean --category logs

# Delete for real (destructive; needs an explicit confirmation)
pt-tools clean --confirm

# Delete for real and keep the 10 most recent backups
pt-tools clean --confirm --keep-backups 10
```

> If you ask for a real deletion explicitly (`--dry-run=false`) **without** `--confirm`, the command refuses to run and asks for `--confirm`, so that nothing is deleted by mistake.

#### Web interface: Clean the work folder on `/cleanup`

Use the Clean the work folder (清理工作目录) card, marked `.pt-tools`, at the bottom of the Rules → Auto cleanup (规则 → 自动清理) page:

1. Tick the **items to clean (清理项)**: Log files (日志文件), Staged torrent files (暂存种子文件) and Old configuration backups (旧配置备份); all of them are ticked by default
2. Set Backups to keep (保留最近备份数量): 5 by default; `0` also keeps 5
3. Click **Preview (预览可清理项)** → a table shows how many files each category **could delete** and how much **space it would free**, and marks protected or skipped items (**nothing is deleted** at this point; the preview always covers all three categories and assumes that 5 backups are kept)
4. Click **Clean now (立即清理)** → a confirmation dialog appears, stating that protected items such as the database and the key are not deleted and that the operation cannot be undone → the files are deleted only after you confirm, and the result is shown

### Safety measures

The work folder cleanup runs in the safest way by default, and every deletion has to pass several checks:

- **Nothing is deleted by default**: the CLI defaults to `--dry-run` (preview only); the web interface puts the preview first: you can preview first, and a real deletion needs an explicit click on Clean now and a second confirmation.
- **Allow-list check**: every candidate path is first resolved with `EvalSymlinks`, then checked with `filepath.Rel` to make sure it is still inside one of the three allow-listed roots. Anything that escapes (through `..` or an absolute path) is refused and logged, never deleted.
- **Symlink protection for the roots themselves**: the three allow-listed roots are resolved first as well. If a root (such as `downloads`) is a symlink to an external disk and resolves outside `~/.pt-tools`, that **whole category is refused**, a warning is logged and nothing under it is deleted.
- **A second red-line check**: even if a candidate happens to land inside the allow-list, its file name is checked once more against the red lines (`torrents.db`/wal/shm, `secret.key`, the log files being written) and refused on a match.
- **One refused file does not stop the rest**: a file refused because of a red line or an escape is only recorded as skipped (跳过); the cleanup of the other files carries on.

## Cleaning task records (task list and archive)

> **How this differs from the sections above**: this section cleans the **task records** in the pt-tools database, that is, the rows of Downloads → Task list (下载 → 任务列表) and the records under History archive (历史归档) on the Paused tasks (暂停任务) page. It does not delete torrents or files in your downloaders, and it does not touch the staged `.torrent` files. Records keep piling up, and with very many of them the task list and its statistics slow down, so pt-tools cleans old records automatically by default.

### Which records can be deleted

| Record                                                                                                                                                                                       | What happens                                                                                                                                                                        |
| -------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | ----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Records that were never pushed (RSS judged the torrent but did not push it, the push failed, or the free period ended before a push)                                                         | Deleted                                                                                                                                                                             |
| Pushed records whose torrent is no longer in any enabled downloader                                                                                                                          | Deleted                                                                                                                                                                             |
| Pushed records whose torrent is still in a downloader                                                                                                                                        | Kept: pausing at the end of the free period, the auto-delete scope and H&R protection, following series and organizing all rely on the record to recognise the torrent as pt-tools' |
| Pushed records when an enabled downloader cannot list its torrents, or the downloader they were pushed to is disabled                                                                        | Kept: pt-tools cannot confirm that the torrent is gone; the records are cleaned once the downloader is back                                                                         |
| Records whose push is still being recorded (the torrent was added but the record was not written), or whose [reseed before push](reseed.md#reseed-before-push) is still waiting for a result | Kept                                                                                                                                                                                |

Each record is checked once more right before it is deleted: if it was pushed again or checked in the meantime, it is not deleted this time; while the same torrent is being pushed, the check waits until the push has been recorded.

After a record is deleted, the same torrent, if it still appears in an RSS feed, is judged as a new one in the next round and may be downloaded again when it qualifies. Automatic cleanup only handles records that have not changed for a long time, and such torrents have usually left the feed.

### Automatic cleanup

It is on by default and keeps 30 days, also after an upgrade from an older version. It runs every 6 hours together with archiving, and once when the program starts. It deletes the records whose last change is older than the number of days to keep and that the table above allows to delete, in the task list and the archive alike. The last change is the latest of the time the record was created, checked, pushed, finished downloading or paused.

Click the Clean records (清理记录) button on the right of the task list page header (on a phone it is the first item of the row below the filters) to turn automatic cleanup off or change the number of days to keep (1–3650). Below the setting you can see when automatic cleanup last ran, how many records it deleted, and how many it kept and why. That result lives in memory only; after a restart, the run at startup fills it in again.

### Manual cleanup

- **Delete selected records**: tick records in the task list (pushed records can be ticked too) and click Delete N (删除 N 条) on the selection bar. The records that can be deleted are deleted, and the kept ones are summed up by reason, for example 种子还在下载器里 3 条 (3 still in a downloader).
- **Clean by age**: in Clean records (清理记录), fill in Clean records older than (清理几天以前的记录) in days, choose whether to clean the archive records too, click Preview (预览) to see how many records can be deleted and which ones are kept and why, then click Clean (清理) and confirm. The rules are the same as for automatic cleanup, and this works with automatic cleanup turned off as well. The preview also tells you how many records changed within those days and are outside this run, for example 任务列表里另有 1076 条最近 30 天内有变动，不在这次范围内 (1076 more task list records changed in the last 30 days and are not in this run). When fewer records can be deleted than you expected, this is usually why; lower the number of days and preview again to see how many of them can go.

The matching endpoints all need a web login: `POST /api/tasks/batch-delete` (delete selected records), `POST /api/tasks/cleanup` (clean by age; only a preview when `dry_run` is `true`; `active_recent` and `archive_recent` count the records outside the run) and `GET`/`PUT /api/tasks/cleanup/settings` (the number of days that automatic cleanup keeps, where `0` turns it off; `last_auto_run` is the result of the last automatic cleanup, `null` when it has not run since startup).

---

Related pages:

- [Configuration](../configuration.md)
- [RSS subscriptions](rss-subscription.md)
- [Questions and troubleshooting](../faq.md)
