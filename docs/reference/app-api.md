# App API

App API 是给手机 App 和脚本用的接口，地址都以 `/api/app/v1` 开头。它只开放 App 要用的功能：回应里没有站点 Cookie、API Key、Passkey、密码、RSS 地址与下载链接，错误信息里的网址也去掉了查询串。[配置接口](#配置)是例外：字段名照网页的接口（会有 `password`、`cookie` 这些键），密钥的值换成 `<已设置>` 或空串，要另外的「配置」权限。

## 认证

每个请求带上 `Authorization: Bearer <令牌>`。令牌在「系统 → API 令牌」新建，见 [API 令牌](../guide/api-tokens.md)。浏览器里已经登录的网页会话也能调用这些接口，拥有全部权限。

```bash
curl -H "Authorization: Bearer $PTT_TOKEN" https://pt-tools.example.com/api/app/v1/overview
```

- 没带令牌，或者令牌不对、已过期、已撤销：回 401。
- 令牌没有接口要的权限：回 403。下文的「读取」是权限 `app:read`，「操作」是 `app:write`，「配置」是 `app:config`（配置接口另外要它）。
- 令牌只能调用 App API：网页的其他接口（设置、站点、下载器、通知通道、令牌管理等）不认令牌，没有登录时回 401。
- 经[远程访问](../guide/remote-access.md)配对的设备在加密的隧道里调用这些接口，不带令牌；权限是配对时选的「完全控制」（读取与操作）或「只读」（读取），都没有「配置」。隧道里只有 App API，网页的其他接口在那里不存在。

## 约定

- 请求体与回应都是 JSON。请求体最多 1 MiB；有接口不认识的字段时回 400，不会忽略。
- 不带请求体的写接口（签到、立即搜索、删除订阅）可以不带请求体，或者带 `{}`；带别的内容回 400。
- 时间是 Unix 时间戳（秒）。大小、上传量与下载量的单位是字节，速度的单位是字节每秒，进度是 0 到 100 的百分数。
- 分页的接口接受查询参数 `page`（从 1 开始）与 `page_size`（默认 20，上限见各接口），回应是 `{"items": [...], "total": 总数, "page": 页码, "page_size": 每页条数}`。
- 兼容性：`GET /meta` 返回的 `remote_api_level` 现在是 1，只在有不兼容的改动时加一。新增接口或字段不算不兼容，客户端应忽略不认识的字段。
- 契约：机器可读的描述是仓库里的 [app-api-v1.yaml](https://github.com/sunerpy/pt-tools/blob/main/docs/reference/app-api-v1.yaml)（OpenAPI 3.0）。pt-tools 的测试用它核对每个接口的真实回应，手机 App 的 Dart 模型也由它生成。

## 错误

出错时回应 `{"error": "代码", "message": "说明"}`。`message` 是写给人看的中文说明，客户端按 `error` 判断。

| `error`                                                         | 状态码   | 含义                                                                                     |
| --------------------------------------------------------------- | -------- | ---------------------------------------------------------------------------------------- |
| `invalid_body`                                                  | 400      | 请求体不是合法的 JSON，或者有不认识的字段                                                |
| `invalid_argument`                                              | 400      | 参数不对，`message` 写明是哪一个                                                         |
| `unauthorized`                                                  | 401      | 没有带有效的令牌                                                                         |
| `forbidden`                                                     | 403      | 令牌没有这个权限                                                                         |
| `not_found`                                                     | 404      | 接口、站点或订阅不存在                                                                   |
| `method_not_allowed`                                            | 405      | 接口存在，但不接受这个方法；`Allow` 头写明接受哪些                                       |
| `busy`                                                          | 409、503 | 同一件事正在进行（409，例如这个站点正在签到）；取图片的请求太多（503，带 `Retry-After`） |
| `conflict`                                                      | 409      | 改配置时保存它的接口回了冲突（例如刷流任务正在运行一轮），稍后再试                       |
| `rate_limited`                                                  | 429      | TMDB 限流，稍后再试                                                                      |
| `internal`                                                      | 500      | pt-tools 内部出错                                                                        |
| `search_failed`、`download_failed`、`attend_failed`、`upstream` | 502      | 搜索、下载种子文件、签到、访问 TMDB 或读下载器失败，或者改配置时保存它的接口出错         |
| `unavailable`                                                   | 503      | 对应的服务没有启动                                                                       |
| `timeout`                                                       | 504      | 在时限内没有做完（整理入库、读下载器的种子列表）                                         |
| `assistant_disabled`、`decided`                                 | 409      | AI 助手没有启用；这个待确认操作已经有了结论                                              |
| `too_many`                                                      | 429      | AI 助手同时在回答的问题太多                                                              |

## 接口一览

| 方法   | 路径                                          | 权限        | 用途                                         |
| ------ | --------------------------------------------- | ----------- | -------------------------------------------- |
| GET    | `/meta`                                       | 读取        | 版本、兼容级别、功能组与调用者自己的权限     |
| GET    | `/overview`                                   | 读取        | 已启用站点的合计与今天的增量                 |
| GET    | `/sites`                                      | 读取        | 站点、登录状态、今天的签到与站点上的用户数据 |
| POST   | `/sites/{site}/attend`                        | 操作        | 立即签到                                     |
| GET    | `/favicon/{site}`                             | 读取        | 站点图标                                     |
| GET    | `/torrents`                                   | 读取        | 下载器里的种子                               |
| GET    | `/downloaders`                                | 读取        | 下载器与它们现在的速度、剩余空间             |
| GET    | `/downloaders/seeding`                        | 读取        | 每台下载器正在做种的个数与体积               |
| GET    | `/downloaders/{id}/labels`                    | 读取        | 一台下载器现有的分类与标签（推送时选）       |
| POST   | `/torrents/actions`                           | 操作        | 暂停、继续、删除种子                         |
| POST   | `/torrents/purge/scan`                        | 操作        | 彻底删除一个种子前查找其他硬链接与关联种子   |
| GET    | `/torrents/purge/scans/{id}`                  | 读取        | 查找的进度与结果                             |
| POST   | `/torrents/purge`                             | 操作        | 按查找结果彻底删除一个种子                   |
| POST   | `/search`                                     | 读取        | 多站搜索                                     |
| POST   | `/push`                                       | 操作        | 把搜索到的种子推送到下载器                   |
| GET    | `/free-watches`                               | 读取        | 等免费的记录                                 |
| POST   | `/free-watches/batch`                         | 操作        | 批量登记等免费（`dry_run` 只算不写）         |
| POST   | `/free-watches/{id}/cancel`                   | 操作        | 取消一条在等的                               |
| GET    | `/guard`                                      | 读取        | 分享率保护：各站点的状态                     |
| POST   | `/guard/{site}/resume`                        | 操作        | 手动恢复一个已触发的站点                     |
| GET    | `/tasks`                                      | 读取        | 任务列表（推送记录）                         |
| GET    | `/brush/tasks`                                | 读取        | 刷流任务                                     |
| GET    | `/brush/stats`                                | 读取        | 刷流收益按日、周、月、季度或年分段           |
| GET    | `/media/history`                              | 读取        | 整理历史                                     |
| POST   | `/media/history/{id}/retry`                   | 操作        | 重新整理一条整理记录对应的种子               |
| POST   | `/media/history/{id}/scrape`                  | 操作        | 重新刮削一条整理记录所在的电影或剧集         |
| GET    | `/media/libraries`                            | 读取        | 媒体库                                       |
| GET    | `/media/libraries/{id}/items`                 | 读取        | 一个媒体库里整理好的电影与剧集               |
| POST   | `/media/recognize`                            | 读取        | 识别一个种子标题                             |
| POST   | `/media/organize/preview`                     | 读取        | 预览整理下载器里的一个种子                   |
| POST   | `/media/organize`                             | 操作        | 把下载器里的一个种子整理进媒体库             |
| GET    | `/subscriptions`                              | 读取        | 订阅列表                                     |
| GET    | `/subscriptions/{id}`                         | 读取        | 订阅详情：每一集与下载过的种子               |
| POST   | `/subscriptions`                              | 操作        | 新建订阅                                     |
| POST   | `/subscriptions/{id}/status`                  | 操作        | 暂停或恢复订阅                               |
| POST   | `/subscriptions/{id}/search`                  | 操作        | 立即搜索                                     |
| PUT    | `/subscriptions/{id}`                         | 操作        | 修改订阅的设置（追剧的定时、版本锁等）       |
| DELETE | `/subscriptions/{id}`                         | 操作        | 删除订阅                                     |
| GET    | `/subscriptions/{id}/episodes`                | 读取        | 追剧每一集的情况                             |
| POST   | `/subscriptions/{id}/episodes/{n}/skip`       | 操作        | 跳过一集，或重新要它                         |
| POST   | `/subscriptions/{id}/episodes/{n}/unlock`     | 操作        | 这一集换版本（不受版本锁限制）               |
| GET    | `/subscriptions/{id}/runs`                    | 读取        | 订阅的运行记录                               |
| POST   | `/subscriptions/{id}/torrents/{tid}/organize` | 操作        | 重新整理订阅下载的一个种子                   |
| POST   | `/subscriptions/{id}/torrents/{tid}/scrape`   | 操作        | 重新刮削订阅下载的一个种子                   |
| POST   | `/subscriptions/schedule/preview`             | 读取        | 定时接下来几次什么时候搜                     |
| GET    | `/subscriptions/{id}/episode-rules`           | 读取        | 追剧的集号规则                               |
| PUT    | `/subscriptions/{id}/episode-rules`           | 操作        | 设一个制作组的集号规则                       |
| DELETE | `/subscriptions/{id}/episode-rules`           | 操作        | 删掉一个制作组的集号规则                     |
| GET    | `/explore`                                    | 读取        | 探索：TMDB 的热门、流行与搜索                |
| GET    | `/images/tmdb/{size}/{file}`                  | 读取        | TMDB 图片（海报），由 pt-tools 去取          |
| GET    | `/updates`                                    | 读取        | 有没有新版本                                 |
| GET    | `/assistant/status`                           | 读取        | AI 助手启用没有、用的模型、能不能确认        |
| POST   | `/assistant/transcribe`                       | 读取        | 一段录音交给 Voltip 识别成文字               |
| GET    | `/assistant/conversations`                    | 读取        | AI 助手的会话                                |
| POST   | `/assistant/conversations`                    | 读取        | 新建会话，可以接着发第一条消息               |
| GET    | `/assistant/conversations/{id}`               | 读取        | 一个会话的消息与待确认操作                   |
| DELETE | `/assistant/conversations/{id}`               | 读取        | 删除会话                                     |
| POST   | `/assistant/conversations/{id}/messages`      | 读取        | 发消息，在后台开始回答                       |
| POST   | `/assistant/conversations/{id}/cancel`        | 读取        | 停止回答                                     |
| GET    | `/assistant/conversations/{id}/events`        | 读取        | 长轮询会话的进度                             |
| POST   | `/assistant/confirmations/{id}`               | 操作        | 确认或拒绝一个改动类操作                     |
| GET    | `/templates`                                  | 读取        | 消息模板：事件、变量与现在的模板             |
| POST   | `/templates/preview`                          | 读取        | 用示例数据渲染一份模板                       |
| PUT    | `/templates/{type}`                           | 操作        | 保存一种事件的模板                           |
| DELETE | `/templates/{type}`                           | 操作        | 恢复默认                                     |
| GET    | `/config`                                     | 配置 + 读取 | 配置目录：能读改的各类配置、操作与字段       |
| GET    | `/config/{resource}`                          | 配置 + 读取 | 一类配置的现状（密钥遮住）                   |
| POST   | `/config/{resource}/preview`                  | 配置 + 读取 | 预览一次改动：改以前、改以后与影响           |
| POST   | `/config/{resource}/changes`                  | 配置 + 操作 | 保存一次改动                                 |

路径都省略了 `/api/app/v1` 前缀。搜索、识别、整理预览、模板预览与配置预览用 POST 传内容，但只要「读取」权限。令牌调用「操作」接口（包括因为权限不够被拒的）都记在「ChatOps → 操作审计」里，通道是「API 令牌」；推送被拦下、批量动作有失败时，即使回应是 200 也记为出错；推送被分享率保护拦下记为拒绝（`denied:ratio_guard`）。

## 基本信息

### GET /meta

```json
{
  "name": "pt-tools",
  "version": "v1.0.0",
  "remote_api_level": 1,
  "features": [
    "overview",
    "sites",
    "torrents",
    "downloaders",
    "tasks",
    "search",
    "push",
    "attendance",
    "brush",
    "media",
    "subscriptions",
    "updates",
    "assistant",
    "templates"
  ],
  "principal": { "kind": "api_token", "name": "我的手机", "scopes": ["app:read", "app:write"] }
}
```

`principal.kind` 是 `api_token`（令牌）、`session`（网页登录）或 `remote_device`（经远程访问配对的设备）；`features` 是这个版本提供的功能组，较早的版本没有 `downloaders`、`updates`、`assistant` 与 `templates`；`scopes` 是调用者的权限，客户端可以据此决定显示哪些操作。

### GET /updates

有没有新版本：`current_version`、`has_update`、`new_releases`（每项有 `version`、`name`、`published_at`、`url`、`changelog`，预览版另有 `prerelease: true`）、`checked_at`。带 `include_prerelease=1` 时也报预览版。结果缓存一段时间，不会每次都去问 GitHub；只看不升级。查不了、又没有上次的结果时回 502（`upstream`）。

## 概览与站点

### GET /overview

- `totals` 是已启用站点的合计：`uploaded`、`downloaded`、`ratio`、`seeding`、`leeching`、`bonus`、`bonus_per_hour`、`seeding_size`、`site_count`、`unread_messages`。
- `today` 是今天的增量：`from`、`to`、`uploaded`、`downloaded`、`bonus`，`sites` 是各站点的增量。口径与[数据统计](../guide/user-stats.md)相同。增量算不出来时 `today.error` 写明原因，这时的 0 不代表今天没有流量。
- `updated_at` 是站点数据最近一次更新的时间。
- 这里的 `downloaded` 都是站点计费的下载量：站点按免费、折扣折算以后计入分享率的数，不是实际传输量。`today` 的增量来自每日快照，快照只存计费口径。见[下载量的两种口径](../guide/user-stats.md#下载量的两种口径)。

### GET /sites

回应是 `{"items": [...], "user_error": "…"}`：`items` 每个站点一项；站点上的用户数据没读到时 `user_error` 写明原因，各项都没有 `user`。

| 字段                              | 内容                                                                                                                                                                                                                   |
| --------------------------------- | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `name`、`display_name`、`enabled` | 站点标识、显示名与是否启用                                                                                                                                                                                             |
| `login`                           | 登录状态：`tier` 是提醒档位（`none`、`30d`、`14d`、`7d`、`3d`、`banned-imminent`，没有访问记录时是 `unknown`），`days_remaining` 是离封号阈值还剩几天，另有 `last_active_at`、`last_probe_at`、`last_probe_status`     |
| `attendance`                      | 今天的签到：`supported`、`enabled`、`day`、`status`（`pending`、`signed`、`already`、`failed`、`unsupported`）、`message`、`last_attempt_at`                                                                           |
| `user`                            | 站点上的用户数据，没有同步过时没有这一项：`username`、`level`、`uploaded`、`downloaded`、`ratio`、`bonus`、`bonus_per_hour`、`seeding`、`leeching`、`seeding_size`、`unread_messages`、`hnr_unsatisfied`、`updated_at` |

`user` 里的 `downloaded` 同样是计费下载量，不是实际传输量。

### POST /sites/{site}/attend

立即签到，回应与 `/sites` 里的 `attendance` 相同。这个站点正在签到时回 409。

### GET /favicon/{site}

站点图标，与网页里显示的相同。回应是图片，不是 JSON。

## 下载器

### GET /downloaders

启用的下载器：`id`、`name`、`type`（`qbittorrent` 或 `transmission`）、`default`、`reachable`（这一次读到了状态或剩余空间）、`error`（读不到时的原因）、`version`、`upload_speed`、`download_speed`、`uploaded`、`downloaded`（下载器自己记的累计量）、`free_space`。没有下载器的地址、账号与密码。

### GET /downloaders/seeding

每台启用的下载器正在做种的种子，和网页用户统计页的[下载器做种](../guide/user-stats.md#下载器做种)是同一份数。每项有 `id`、`name`、`type`、`reachable`（读到了种子列表）、`error`（读不到时的原因，去掉了地址）、`seeding_count` 与 `seeding_size`（状态是做种的种子个数与体积）、`idle_count` 与 `idle_size`（下载完了、但暂停、停止、排队、校验中或出错的）；`total_seeding_count`、`total_seeding_size` 是读到了的几台的合计。体积按种子大小相加，辅种和原种子各算一次，所以合计比硬盘上实际占用的多。要读每台下载器的整个种子列表，一共最多等 20 秒，没读完的那台写明没有在时限内读到。`GET /meta` 的 `features` 里有 `downloader_seeding` 时才有这个接口。

### GET /downloaders/{id}/labels

一台启用的下载器（`id` 取自 `GET /downloaders`）现有的分类与标签，App 推送时给用户选。读这台下载器的种子列表，汇总种子上用到的分类与标签，去掉空的与重复的，排好序；qBittorrent 里建好、没有种子用的分类也列出。回应有 `downloader_id`、`downloader`、`type`、`supports_category`、`categories`、`tags`。Transmission 没有分类：推送时给的分类会写成它的第一个 label，所以 `supports_category` 是 `false`、`categories` 是空的，种子上的 labels 都在 `tags` 里。下载器不存在或没有启用时回 404，取不到下载器或读不到种子列表时回 502（`upstream`，原因去掉了地址），15 秒内没有读完时回 504（`timeout`）。`GET /meta` 的 `features` 里有 `downloader_labels` 时才有这个接口。

### GET /torrents

| 参数                | 说明                                                                                                                                                                            |
| ------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `downloader_id`     | 只看这一台下载器                                                                                                                                                                |
| `state`             | `downloading`、`seeding`、`paused`、`stopped`、`queued`、`checking` 或 `error`                                                                                                  |
| `q`                 | 标题里的关键字                                                                                                                                                                  |
| `sort`、`order`     | 排序字段（`added_at`、`completed_at`、`title`、`progress`、`size`、`ratio`、`state`、`upload_speed`、`download_speed`、`eta`、`seeds`）与 `asc`、`desc`；默认按添加时间从新到旧 |
| `page`、`page_size` | `page_size` 最多 200                                                                                                                                                            |

每项有 `downloader_id`、`downloader`、`task_id`、`info_hash`、`title`、`progress`、`size`、`state`、`ratio`、`seeds`、`peers`、`upload_speed`、`download_speed`、`eta`（预计剩余秒数，-1 表示无法估计）、`added_at`、`completed_at`、`category`、`tags`、`save_path`。`failures` 列出没有取到种子的下载器（`downloader_id`、`downloader`、`error`）；它不为空时列表不完整。

### POST /torrents/actions

```json
{ "action": "pause", "targets": [{ "downloader_id": 1, "task_id": "取自 /torrents 的 task_id" }] }
```

`action` 是 `pause`（暂停）、`resume`（继续）、`delete`（删除种子，保留数据）或 `delete_with_files`（连数据一起删除；数据还被同一台下载器里这一批以外的种子用着，例如辅种，或者读不到文件列表没法确认时，只删种子、留下数据，结果的 `message` 写明；读不到下载器里的种子时不删，记为失败）；`targets` 有 1 到 100 个。回应有 `succeeded`、`failed` 与每个种子的 `results`（`downloader_id`、`task_id`、`success`、`message`）。

### 彻底删除一个种子

媒体库入库多是硬链接：连数据删了种子，库里的文件还在，空间腾不出来。彻底删除把这个种子连数据、它整理进库的文件、用着同一份文件的关联种子（辅种），以及在 pt-tools 看得到的目录（媒体库、目录监控、路径映射的本地目录、种子的保存目录）里找到的其他硬链接一起删，规则同网页条目详情的[彻底删除](../guide/media-detail.md#删除方式)。`GET /meta` 的 `features` 里有 `torrent_purge` 时才有这三个接口。回应里的路径只给文件名与所在根目录的名字，不给完整路径。

**`POST /torrents/purge/scan`** `{ "downloader_id": 1, "task_id": "取自 /torrents 的 task_id" }`：在后台开始查找，马上回查找的样子（同 `GET /torrents/purge/scans/{id}`）。同一个种子 30 分钟内再查回同一次查找。种子不在下载器里时回 404，整理入库服务没在运行、读不到种子所在的下载器时回 503。查找时有下载器读不到的结果不再沿用，再查是新的一次。

**`GET /torrents/purge/scans/{id}`**：`status` 是 `queued`、`running`、`done` 或 `failed`（`error` 写原因），`scanned` 是已经看了多少个文件。`torrent` 是这个种子（`present` 还在不在下载器里，`deletable` 为假时受保护、`why` 写原因，`keep_data` 不为空时删的时候只删种子、数据留着并写原因；关联种子也有这一项）；`files` 是它整理进库的文件（`name`、`library`、`mode`、`size`、`season`、`episode`；`deletable` 为假时这次不删，例如移动整理的文件是唯一的一份，`note` 写原因）；`subscriptions` 是下载过它的订阅。找完以后 `extras` 是其他位置的链接（`name`、`root`、`size`；`used_by` 是用着它的种子：关联种子、只用着一部分的种子与可能在用的种子，其中有这次不删的时候这个链接也不删），`kept` 是别的整理记录在用的文件（`name`、`root`、`label` 是那条记录的片名与季集，例如辅种的原种子整理进库的那一集：不删，删完还在），`related` 是用着同一份文件的关联种子（`files` 是它用着的文件名），`partial` 是只用着一部分、另外还有别的文件的种子（`other` 个文件、`other_bytes` 字节，例如季包：不删，它用着的链接也不删），`unknown` 是可能在用这些文件的种子（读不到文件列表，或路径换不成本地路径、文件名与大小对得上，`why` 写原因；不删，它们涉及的链接也不删）；`unreachable` 不为空时这次彻底删除做不了（有下载器读不到、目录有重复挂载；找完以后每次看都现读一遍下载器），`notes` 是判断方式的说明；`unseen` 是看不到的位置还有几个链接（`unseen_files` 个文件，这些文件删完也腾不出空间）；`incomplete` 为真时没找完，`unsupported` 为真时这个系统上找不了（只删记着的文件与种子）。查找结果只留 30 分钟，过期或不是种子的查找回 404。

主种和关联种子有两个可选的预览字段。同一次查找里，`data_group` 是相同正整数的任务共用数据，任一任务保留数据时整组都要保留。`uses_library_path` 为真表示任务直接使用要删的库文件路径，保留这份数据与删除该记录冲突。接口不返回完整路径。旧主机可能不提供这两个字段。

固定保留且无法用 `used_by` 表达的链接列在 `notes`，从 `extras` 排除。`extra_bytes` 按仍在 `extras` 中的文件去重，实际腾出的空间可能更少。显示将删除的链接时还要核对本次保护选项。无法核实影响范围或存在勾选也无法解决的冲突时，`unreachable` 会说明原因并阻止删除。

当视频已丢失时，字幕、NFO 和图片仍可能随记录删除。`notes` 按文件名列出附属文件及其处理方式，包括只在目录内不再有视频时删除的文件。提交前应向用户展示这些说明。

同一次查找会记住预览时的任务和保护状态。即使另一台设备重新查看，也不能替本机确认删除。预览后任务重建、路径改变，或者未确认删除的种子在执行前解除了保护时，旧请求会被拒绝。遇到 409（`stale`）请重新查找并确认。

**`POST /torrents/purge`**：

```json
{
  "scan_id": "取自查找",
  "confirm_protected": [{ "downloader_id": 1, "hash": "受保护、确认要删的种子" }],
  "subscription": "pause"
}
```

先现读各下载器复查：有下载器读不到、目录有重复挂载时回 503，什么都不删。然后暂停下载过它的订阅（`subscription` 是 `keep` 时不动，默认 `pause`），再删这个种子与查找时列出、现在仍用着这些文件的关联种子（都连数据；受保护的要在 `confirm_protected` 里；数据还有不删的种子用着同一个路径、或者是别的整理记录在用的，只删种子，数据留着），再连文件删它整理进库的记录（`deletable` 为假的不删），最后删找到的其他链接：每个链接删之前再核对还是当初找到的那个文件、不是软链接，删完顺带删掉变空的目录；那时还有种子在用的链接、别的整理记录在用的链接不删。查找没做完回 400，查找结果不在了回 404，查找以后这个种子整理出的文件、种子或路径映射变了，或者有查找时没列出的种子也用上了这些文件，回 409（`stale`），要重新查找（后一种情况这次查找作废，再查是新的一次）。回应有每一步 `steps`（`kind` 是 `subscription`、`torrent`、`file` 或 `links`，`target`、`ok`、`message`）与 `failed`，其他链接的 `extra_steps`（`name`、`root`、`ok`、`message`；`skipped` 为真时是有意不删的，例如还有种子在用，不算没做成），腾出的空间 `freed_bytes`，没腾出空间的文件 `left`（`name`、还在的路径数 `remaining`、看不到的链接数 `missing`，`null` 是不知道）。令牌与远程设备做的彻底删除记进操作审计。

## 搜索与推送

### POST /search

| 字段          | 说明                                                                        |
| ------------- | --------------------------------------------------------------------------- |
| `keyword`     | 必填，最多 100 个字                                                         |
| `sites`       | 只搜这些站点，最多 100 个；不填时搜所有启用的站点，列出的站点都没启用时不搜 |
| `category`    | 分类                                                                        |
| `free_only`   | 只要免费的                                                                  |
| `min_seeders` | 做种人数下限                                                                |
| `section`     | 只对 M-Team：`normal` 综合区、`adult` 成人区，不填等于综合区；别的站点忽略  |

回应：

- `items` 是结果，每项有 `site`、`torrent_id`、`title`、`subtitle`、`info_hash`、`size`、`seeders`、`leechers`、`snatched`、`uploaded_at`、`category`、`tags`、`discount`、`discount_end_at`、`free`、`has_hr`、`imdb_id`、`douban_id`。没有详情页与下载链接，推送用 `POST /push`。
- `sites` 是各站点的结果数，`errors` 是出错的站点（`site`、`error`），`duration_ms` 是耗时。一次搜索最多等 30 秒。

### POST /push

把一个种子推送到下载器：pt-tools 从站点下载种子文件，再和 RSS 推送一样经过磁盘空间保护与站点做种容量的检查。

| 字段                                     | 说明                                                                           |
| ---------------------------------------- | ------------------------------------------------------------------------------ |
| `site`、`torrent_id`                     | 必填，取自搜索结果                                                             |
| `downloader_id`                          | 推送到哪台下载器；不填时用默认下载器，没有默认下载器时用第一台启用的           |
| `title`、`category`、`tags`、`save_path` | 可选：记录里的标题（不填时用种子文件里的名字），下载器里的分类、标签与保存目录 |

`save_path` 是下载器里看到的目录，不填时用下载器自己的默认目录；网页「下载器设置」里给各下载器预设的目录在 [`GET /mobile/options`](#手机编辑与统计导出) 的 `directories` 里。`tags` 多个时用英文逗号隔开。下载器现有的分类与标签见 [`GET /downloaders/{id}/labels`](#get-downloadersidlabels)；推到 Transmission 时 `category` 会写成第一个 label。

回应有 `success`、`skipped`（下载器里已经有这个种子）、`message`、`info_hash`、`downloader_id`、`downloader`。被磁盘空间保护、站点做种容量或[分享率保护](#分享率保护)拦下时 `success` 是 `false`、`message` 写明原因，状态码仍是 200；种子文件下载失败时回 502。推送前搜索过这个种子时，搜索结果里的体积、H&R、免费与免费到期会一并记进任务记录（H&R 保护与免费到期清理要用）。

## 等免费

`/meta` 的 `features` 含 `free_watch` 时才有这几个接口。批量登记只写等免费的记录，从不推送：免费了以后由后台检查照常重读种子详情、过免费检查与推送闸门再推，规则见[等免费](../guide/torrent-search.md#等免费)。

### GET /free-watches

等免费的记录，新建的在前。查询参数：`status`（`watching`、`pushed`、`expired`、`canceled`、`failed`）、`source`（`manual` 网页单条、`batch` 网页多选、`app` App API、`search` 网页上的搜索订阅；`manual` 也包括以前没有来源的记录）、`site`（不分大小写）、`torrent_id`、`q`（在标题里找，最多 100 个字）、`page`、`page_size`（最多 100）。回应有 `items`、`total`、`page`、`page_size` 和 `counts`（各状态的条数，不受筛选影响）。每条有 `id`、`site`、`torrent_id`、`title`、`size`、`has_hr`、`downloader_id`、`downloader`、`status`、`source`、`message`（最近一次检查的结果）、`check_count`、`failures`、`next_check_at`、`last_check_at`、`expires_at`、`info_hash`（推送以后的哈希）等，时间是 Unix 秒。结束了的有 `end_reason`（`pushed` 等到免费推送了、`duplicate` 推送时下载器里已有、`elsewhere` 已经从别处下载、`expired` 到期、`failed` 连续读不到、`user` 用户取消、`blocked` 拉黑了、`replaced` 被同一搜索订阅的新版本换掉了）；读过优惠的有 `last_discount`（`NONE`、`FREE`、`2XFREE`、`PERCENT_50` 等）与 `last_discount_end_at`，读到过免费的有 `first_free_at`。

### POST /free-watches/batch

批量登记，一次最多 200 条。`dry_run` 为 `true` 时只算不写，回应和正式登记一样。

| 字段                            | 说明                                                                                     |
| ------------------------------- | ---------------------------------------------------------------------------------------- |
| `items`                         | 必填，每条 `site`、`torrent_id`，可选 `title`、`subtitle`、`size`、`has_hr`、`info_hash` |
| `downloader_id`                 | 推到哪台下载器；不填时用默认下载器（同 `POST /push`）                                    |
| `save_path`、`category`、`tags` | 推送时用的保存目录、分类与标签                                                           |
| `days`                          | 等多久，1 到设置里的最长天数（默认 30，最多 365），不填是设置里的默认等待天数（默认 7）  |
| `dry_run`                       | 只算不写                                                                                 |

最近搜索过的种子，标题、体积、H&R 按搜索结果补全；补不上标题的，推送时用种子文件里的名字。回应有 `created`（登记了几条，试算时是会登记几条）、`skipped`（按原因数）、`total_size`、`unknown_size`、`watching`、`limit`、`downloader_id`、`downloader`，以及逐条的 `items`：`result` 是 `created`、`would_create` 或 `skipped`，跳过时 `reason` 是下面之一，`message` 写明详情，`exists` 时 `id` 是已有那条。

| `reason`           | 什么时候跳过                                                      |
| ------------------ | ----------------------------------------------------------------- |
| `invalid`          | 站点没填，或编号不是字母、数字与 `._-`                            |
| `duplicate`        | 同一批里前面出现过                                                |
| `site_unsupported` | 站点没有启用，或者读不了种子详情                                  |
| `exists`           | 同一个种子已经有一条等免费的记录（不论状态）                      |
| `pushed`           | 种子记录里推送过（含 RSS 推送与已归档的记录），或同一个哈希推送过 |
| `blocked`          | 拉黑了（对所有条目生效的拉黑）                                    |
| `limit`            | 在等的已经满了（最多 200 条）                                     |

审计记一行，参数只有 `dry_run`、条数、`created` 与 `skipped`，不记标题。试算、或者只因去重（`exists`、`pushed`、`blocked`、`duplicate`）跳过时结果是 `success`；有条目因为 `limit`、`site_unsupported`、`invalid` 被跳过时，有登记的记 `error:partial`，一条都没登记的记 `error:none_created`。

### POST /free-watches/{id}/cancel

取消一条在等的。请求体可以不带，也可以带 `{"reason": "已入库"}`（最多 100 个字，写进说明，变成「取消了：已入库」）。回应是取消以后的记录；没有这条回 404，已经不在等了回 409 `conflict`。

脚本的常见用法：先 `dry_run` 看汇总，再正式登记；入库、云盘、演员这类过滤留在脚本里；要撤销某个种子，先 `GET /free-watches?site=mteam&torrent_id=912345&status=watching` 找到编号，再调 cancel 并写原因。

## 分享率保护

`/meta` 的 `features` 含 `ratio_guard` 时才有这两个接口。某个站点的计费下载量出现 pt-tools 无法解释的增长，或者分享率下降过快时，分享率保护停止这个站点的新增下载（刷流、RSS、等免费、订阅与各处的手动推送），暂停这个站点在下载器里还在下载的种子，并发通知；之后只能手动恢复。保护的设置只在网页的「全局设置 → 分享率保护」里改。

### GET /guard

回应有 `enabled`（保护的总开关）、`tripped`（已触发的站点数）和 `sites`：启用的站点与已触发的站点各一项，已触发的在前。每项的字段：

| 字段                                        | 说明                                                                                                                                                                                                                                                                                                                                                                                                                                                                                          |
| ------------------------------------------- | --------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `site`、`name`                              | 站点 ID 与显示名                                                                                                                                                                                                                                                                                                                                                                                                                                                                              |
| `state`                                     | `ok` 或 `tripped`（已触发）                                                                                                                                                                                                                                                                                                                                                                                                                                                                   |
| `signal`、`signal_label`                    | 触发的信号：`billable` 计费下载异常、`ratio_drop` 分享率异常下降；`signal_label` 是中文名                                                                                                                                                                                                                                                                                                                                                                                                     |
| `reason`、`tripped_at`                      | 触发的原因（一句中文，带窗口、增量与阈值）与触发时间                                                                                                                                                                                                                                                                                                                                                                                                                                          |
| `metrics`                                   | 触发时的数据：`billed_bytes`（窗口内站点计费下载的增量）、`expected_bytes`（pt-tools 预计的计费下载增量）、`unexplained_bytes`（两者之差）、`ratio_before`、`ratio_now`、`ratio_adjusted`（扣掉 pt-tools 可解释的下载以后的分享率；下载量为 0 时是 -1）、`drop_pct`、`threshold_bytes`、`threshold_pct`、`window_hours`、`baseline_at`、`at`。`ledger_partial` 为 `true` 时这次有下载器没读到（名字在 `missing`），`partial_judged` 为 `true` 时有下载器连续 6 小时没读到，已按读到的数据判断 |
| `paused`、`pause_pending`、`resume_pending` | 保护暂停着的种子数、尚未暂停成功的种子数、恢复以后尚未成功开始的种子数                                                                                                                                                                                                                                                                                                                                                                                                                        |
| `resumed_at`、`resumed_by`                  | 最近一次手动恢复的时间与通道：`web`、`api_token`、`remote_device`，或 ChatOps 的通道名（不含用户名与编号）                                                                                                                                                                                                                                                                                                                                                                                    |
| `disabled`、`active`                        | 站点设置里关掉了保护；站点有下载入口（启用的刷流、RSS、等免费或订阅），按检测间隔刷新并判断                                                                                                                                                                                                                                                                                                                                                                                                   |
| `last_sample_at`、`last_check`              | 最近一个样本的时间；最近一次检测：`at`、`evaluated`（判断了没有）、`skip`（没判断的原因，例如「数据不足 6 小时，还不判断」「有下载器没读到，这次不判断」）、`signal`、`reason`、`metrics`                                                                                                                                                                                                                                                                                                     |

72 小时的样本走势只在网页上显示。

### POST /guard/{site}/resume

手动恢复一个已触发的站点：这个站点重新可以新增下载，判断的基线从恢复时重新开始。`{site}` 是站点 ID，不分大小写。请求体可以不带，或者是 `{"resume_torrents": false}`：`resume_torrents` 不给时是 `true`，同时开始保护暂停的种子；为 `false` 时这些种子保持暂停，保护不再管它们。

回应有 `site`、`resume_torrents`、`resumed`（读回确认已开始的种子数）、`pending`（尚未成功开始的种子数，下载器连不上等，之后自动重试）、`gone`（已不在下载器里的种子数）、`kept`（保持暂停的种子数）和 `message`（一句话的结果）。站点没有触发时回 409 `conflict`。

令牌与远程设备的恢复记进操作审计（通道是「API 令牌」或「远程设备」），参数带站点、`resume_torrents` 与上面的种子数；分享率保护自己也记一行恢复，恢复人是 `api_token:令牌编号` 或 `remote_device:设备编号`。

## 任务列表

### GET /tasks

推送记录，按新到旧排列。

| 参数                | 说明                  |
| ------------------- | --------------------- |
| `site`              | 只看这个站点          |
| `q`                 | 标题里的关键字        |
| `pushed`            | 填 `1` 时只看已推送的 |
| `page`、`page_size` | `page_size` 最多 100  |

每项有 `id`、`site`、`torrent_id`、`title`、`size`、`category`、`tags`、`free`、`free_level`、`free_end_at`、`has_hr`、`pushed`、`pushed_at`、`downloader`、`progress`、`completed`、`completed_at`、`source`、`error`、`created_at`。`source` 是记录的来源：RSS 是 `free_download` 或 `filter_rule`，其余有 `manual_push`（网页推送）、`app_push`（App 推送）、`brush`（刷流）、`subscription`（订阅）、`transfer`（转移做种）、`reseed`（辅种）。

## 刷流

### GET /brush/tasks

每个刷流任务一项：`id`、`name`、`enabled`、`site`、`site_enabled`、`downloader`、`active`（在刷的种子数）、`downloading`（其中还在下载的）、`active_size`，以及 `today` 与 `total` 的收益（`uploaded`、`downloaded`、`added`、`removed`）。任务开着、[运行时段](../guide/brush.md#运行时段)让它现在暂停加种时多一项 `add_paused`，是给人看的说明（例如「暂停加种，17:30 起恢复」，按主机时区）；能加种、没有时段或任务关着时不给。

### GET /brush/stats

最近若干段全部刷流任务的合计与每个任务的收益，口径与网页的[收益与战报](../guide/brush.md#收益与战报)相同（主机时区，周从周一开始）。`GET /meta` 的 `features` 里有 `brush_stats` 时才有这个接口。

参数 `granularity` 是 `day`、`week`、`month`、`quarter`、`year`，默认 `day`；`periods` 默认 30、12、12、8、5 段，最多 366、104、60、40、20 段，超出范围回 400。不接受网页接口的 `days`。

回应有 `granularity`、`periods`、`from`、`to`，`totals` 是合计的每一段，`tasks` 是每个任务的 `id`、`name` 与 `periods`。每一段有 `start`、`end`（这一段的第一天与最后一天）和 `uploaded`、`downloaded`、`added`、`removed`。最后一段是当前这一段：`end` 是它自然的结束日，可能在今天以后，收益只算到今天。

## 媒体

这一组接口对应网页上的「媒体」，用法见[追剧与订阅](../guide/media-subscribe.md)与[整理入库](../guide/media-library.md)。新建订阅与探索要用到 TMDB，没有能用的 API Key 时回 400，见 [TMDB API Key](../guide/media-recognize.md#tmdb-api-key)。

### GET /media/history

整理历史，最近更新的在前。参数 `status`（`done`、`failed`、`skipped`、`removed`）、`q`（关键字）、`page`、`page_size`（最多 100）。每项有 `id`、`media_type`、`tmdb_id`、`title`、`year`、`season`、`episode`、`episode_end`、`torrent_name`、`library`、`target_path`、`mode`、`size`、`status`、`message`、`created_at`。

### POST /media/history/{id}/retry

重新整理这条记录对应的种子（多半是失败的那条）。手动指定过的条目与媒体库照旧；条目是自动识别来的、现在有了对得上的纠正时换成纠正的条目，同一个种子里自动识别来的已整理文件跟着换到新位置（换好的项在回应的 `plan` 里是 `done`，`changed` 是换了几个；想先看要换哪些，用 `POST /media/organize/preview`，这些项在预览里是 `change`）。回应同 `POST /media/organize`。记录不存在时回 404。

### POST /media/history/{id}/scrape

重新刮削这条记录所在的电影或剧集（同一部在这个媒体库里的整理记录都刮削），按媒体库现在的刮削设置写 NFO 与图片，锁定的字段不改。回应 `records`（刮削了几条整理记录）、`written`（写了几个文件）、`messages`、`queued`（还在后台进行，稍后看整理历史）。媒体库关着刮削或记录不是整理好的时回 400，记录不存在时回 404。

### GET /media/libraries

每个媒体库一项：`id`、`name`、`kind`（`movie` 或 `tv`）、`anime`（只收动画）、`path`（pt-tools 里看到的库目录）、`mode`（整理方式，空的是整理设置里的默认方式）、`scrape`（刮削）、`classify_dir`（按二级分类放进子目录）、`overwrite_mode`（空的不替换旧版本，`larger` 新文件更大时替换）、`enabled`，以及新建订阅时带出的下载设置 `download_downloader_id`（0 是不指定）、`download_save_path`、`download_category`、`download_tags`（空的是不指定），见[新建订阅时带出的下载设置](../guide/media-library.md#新建订阅时带出的下载设置)。

### GET /media/libraries/{id}/items

一个媒体库（`id` 取自 `GET /media/libraries`，停用的库也能看）里整理好的内容，按条目合并：电影一部一项，剧集一季一项；整理进库的和[导入的已有文件](../guide/media-library.md#导入已有的媒体库)都算，失败、跳过、已删除的记录与没认出条目的不算。最近入库的在前，分页同其他列表（`page`、`page_size` 最多 100）。每项有 `media_type`、`tmdb_id`、`title`（整理时记下的片名，没记下时用 TMDB 的）、`year`、`season`（电影是 0）、`episodes`（库里有的集号，升序、去重；电影是空数组）、`files`（整理进库的文件数）、`size`（这些文件的大小合计）、`poster_path`（TMDB 海报的相对路径，用 `GET /images/tmdb/{size}/{file}` 取图；取不到时没有）、`latest_at`（最近一次入库的时间）。不带路径与种子名。

`q` 按整理时记下的片名搜索：这一项里有一条记录的片名含它就列出，`files`、`size`、`episodes` 仍按整项算；只在显示时由 TMDB 补上的片名不参与搜索。海报从 TMDB 取（有缓存），一页最多等 8 秒，取不到的项没有 `poster_path`，不影响回应。媒体库不存在时回 404，编号、分页或 `q`（超过 200 字节）不对时回 400。`GET /meta` 的 `features` 里有 `media_library` 时才有这个接口。

### POST /media/recognize

`{"title": "…", "subtitle": "…", "imdb_id": "tt…"}`：种子标题与副标题至少给一个（各最多 512 个字），`imdb_id` 是站点给的 IMDb 编号，可选。按[媒体识别](../guide/media-recognize.md)的规则（手动纠正、识别词、IMDb 编号、按名字搜索）识别，不改动任何东西。回应：

- `summary`：给人看的一句话（名字、年份、季集）；`meta`：从标题解析出来的 `name_cn`、`name_en`、`year`、`type`、`season`、`episode`、`episode_end`、`resolution`、`source`、`video_codec`、`hdr`、`audio`、`group` 等；
- `match`：TMDB 上对应的条目（`id`、`media_type`、`title`、`original_title`、`year`、`overview`、`poster_path`、`vote_average`、`imdb_id`），没有可靠的匹配时没有；`source`：`override`（手动纠正过）、`imdb`、`search` 或 `none`；`score`；
- `candidates`：最多 5 个候选（带 `score`）；`message`：提示（例如没有能用的 TMDB API Key，只做了标题解析）；`error`：TMDB 出错的原因。

### POST /media/organize/preview

`{"downloader_id": 1, "hash": "…"}`：下载器里的一个种子，`hash` 用 `GET /torrents` 的 `info_hash`（没有时用 `task_id`）。可以加 `media_type` 与 `tmdb_id`（一起给）指定 TMDB 条目，加 `library_id` 指定媒体库；不给时自动识别、按类型选库。只算整理计划，不改动任何东西。回应：

- `downloader_id`、`downloader`、`hash`、`name`（种子名）、`match`（同上）、`library`（`id`、`name`）、`category`（二级分类）、`mode`；
- `items`：每个视频一项，`rel`（种子里的相对路径）、`size`、`target`（放进库里的位置）、`season`、`episode`、`episode_end`、`status`（`pending` 要整理、`done` 库里已经有了、`exists` 目标被别的文件占着、`replace` 换掉 pt-tools 之前放进库的旧版本、`change` 之前按别的条目整理过、这次换到新位置、`failed` 整理不了）、`message`；`change` 的项与条目变了但这个文件不换的 `done` 项还有之前整理时的 `prior_target`（位置，和 `target` 相同时只改整理记录、重新刮削）、`prior_media_type`、`prior_tmdb_id`、`prior_title`；
- `skipped`：不整理的文件（样片、太小的、不是视频的）有几个；`problem`：不为空时整个种子整理不了（例如找不到文件、要设路径映射）。

### POST /media/organize

参数同预览。按媒体库的方式（硬链接、复制或移动）整理，刮削，通知媒体服务器扫描，和网页上的手动整理一样。回应 `plan`（同预览）、`created`（这次整理出的文件数）、`done`、`skipped`、`failed`、`changed`（换了条目的文件数，不算在 `created` 里）、`messages`、`queued`（还在后台进行，稍后看整理历史）。全部失败时回应仍是 200，操作审计里记为出错。一次整理最多等 60 秒，超时回 504（`timeout`），整理照样在后台进行。

### GET /subscriptions

参数 `status`（`active`、`paused`、`pending`、`done`）与 `q`（关键字）。每项有：

- `id`、`media_type`（`movie` 或 `tv`）、`tmdb_id`、`season`、`title`、`original_title`、`year`、`total_episodes`；
- `poster_path`：TMDB 的海报路径，经 `GET /images/tmdb/w342/<去掉开头 / 的路径>` 取图（`w342` 也可以换成下文列出的其他尺寸），见下文；
- `status`、`upgrade`（是否洗版）、`source`（`manual`、`explore`、`douban`、`chatops`、`app`）、`message`、`last_search_at`、`next_search_at`、`created_at`；
- 在哪里找、推到哪里：`profile_id`（质量档案，0 用设置里的默认）、`sites`（只在这些站点找，空的是全部站点）、`downloader_id`（0 用设置里的）、`category`、`tags`（逗号分开）、`save_path`（空的按下载器的默认）；
- `progress`：`total`、`required`（要追的集数：起始集以后、没跳过的）、`aired`、`in_library`、`downloading`、`waiting`（在等锁住的版本的集数，也算在 `missing` 里）、`skipped`（不追的集数）与 `missing`（缺的集号）；
- 追剧（剧集）的设置：`schedule`（定时，见下文）、`lock_version`（版本锁）、`lock_group` 与 `lock_resolution`（锁住的制作组与分辨率，尚未定下时为空）、`start_episode`（从第几集开始追，0 与 1 是整季）、`follow_next_season`（追完以后自动追下一季）、`next_season_id`（自动建的下一季的订阅）、`library_id`（整理进哪个媒体库，0 按类型自动选）、`completed_at`（追完的时间）。

#### 定时

`schedule` 是主动搜索的定时：

| 字段               | 说明                                                                                                                                                                   |
| ------------------ | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `kind`             | 空的沿用全局的搜索间隔；`airtime` 按播出时间；`interval` 每隔一段时间；`daily` 每天；`every_days` 每隔几天；`weekly` 每周几；`monthly` 每月几号；`cron` 按 cron 表达式 |
| `at`               | 钟点 `HH:MM`（pt-tools 所在机器的时区）。按播出时间时是播出的时刻（TMDB 只有日期），空的按 20:00；其余的空的也按 20:00                                                 |
| `every`            | `every_days` 的天数，1 到 30                                                                                                                                           |
| `days`             | `weekly` 的星期几（0 到 6，0 是星期日），或 `monthly` 的几号（1 到 31，小月按月末）                                                                                    |
| `air_delay_hours`  | 按播出时间时，播出后几小时开始搜（0 到 72，0 是 2 小时）                                                                                                               |
| `air_retry_hours`  | 按播出时间时，没找到隔几小时再搜（0 到 48，0 是 6 小时）                                                                                                               |
| `air_window_days`  | 按播出时间时，播出后几天里按上面的间隔集中重试（0 到 60，0 是 7 天）；过了这几天仍未找到的，每天搜一次                                                                 |
| `interval_minutes` | `interval` 的分钟数，30 到 10080（7 天），从上次搜索算起                                                                                                               |
| `cron`             | `cron` 的表达式：5 段（分 时 日 月 星期），几条用分号分开，到点的取最早的；写法见[订阅与追剧](../guide/media-subscribe.md#什么时候搜索)。存的是规整后的写法            |

按播出时间只用于剧集。新建剧集时不指定定时就按播出时间。定时到点的搜索前后有几分钟的随机偏移，两次搜索至少隔 30 分钟。

### POST /subscriptions/schedule/preview

看一个定时接下来几次什么时候搜（只读，要「读取」）。请求 `{"schedule": {...}, "media_type": "tv", "subscription_id": 1, "count": 5}`：`schedule` 必填；`subscription_id` 给了时按那个订阅的类型与建立时间算（每隔几天从建立那天对齐）；`count` 是几次（1 到 10，默认 5）。回应 `{"next": [Unix 秒…], "note": "…"}`：时间不算随机偏移；按播出时间的不给时间，`note` 说明怎么算。定时写得不对时回 400，`message` 写明哪里不对（例如 cron 的第几段）。

### GET /subscriptions/{id}

订阅本身的字段，加上：

- `episodes`：剧集的每一集，`number`、`name`、`air_date`、`state`（`library`、`downloading`、`missing`、`waiting_version`（在等锁住的版本）、`upcoming` 或 `skipped`（不追））、`source`（状态从哪里来：`library` 媒体库、`subscription` 订阅推送的种子、`downloader` 下载器里已有的种子）、`version`（现在的版本：制作组与分辨率）、`manual_skip`（手动跳过的）、`manual_unlock`（这一集不受版本锁限制）；
- `torrents`：下载过的种子，`id`（下面两个接口里的 `tid`）、`site`、`torrent_id`、`title`、`status`（`downloading`、`done`、`failed`、`replaced`）、`episode`、`episode_end`、`complete`、`size`、`message`、`created_at`，以及：
  - `files`：这个种子整理进媒体库的情况，每个视频文件一项：`id`（整理记录，可以用于 `/media/history/{id}/…`）、`name`（文件名）、`episode`、`episode_end`、`status`（`done`、`failed`、`skipped`、`removed`）、`message`（没整理成的原因）、`scrape_status`（`ok`、`partial`、`failed`，空的是没刮削过）、`scrape_note`、`next_retry_at`（自动重试的时间）、`retrying`（整理队列正在重试它）；尚未整理过时是空数组；
  - `can_organize`：能重新整理（有没整理成、也不在自动重试的文件，或者种子标成了失败、尚无整理记录）；`can_rescrape`：能重新刮削（有整理好的文件）。洗版换掉的旧版本两个都是 `false`。

### POST /subscriptions

| 字段                            | 说明                                                                     |
| ------------------------------- | ------------------------------------------------------------------------ |
| `media_type`                    | 必填，`movie` 或 `tv`                                                    |
| `tmdb_id`                       | 必填，TMDB 编号                                                          |
| `season`                        | 剧集的季号；不填时订最新一季                                             |
| `profile_id`                    | 质量档案；不填时用设置里的默认质量档案                                   |
| `upgrade`                       | 是否洗版                                                                 |
| `sites`                         | 只在这些站点找；不填时全部站点。站点要是配置了、启用了的，不认识的回 400 |
| `downloader_id`                 | 推送到哪个下载器；不填时用设置里的。不存在时回 400                       |
| `category`、`tags`、`save_path` | 推送时的分类、标签（逗号分开）与保存目录；不填时按下载器的默认           |

剧集是追剧，还可以带：

| 字段                            | 说明                                                                                                                                                                                                                                              |
| ------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `schedule`                      | 定时（见上文）；不填时按播出时间                                                                                                                                                                                                                  |
| `lock_version`                  | 版本锁：第一集选定以后只要同一个制作组、同一个分辨率（等不到就等，不换别的版本）；不填时打开                                                                                                                                                      |
| `lock_group`、`lock_resolution` | 一开始就锁住的制作组与分辨率（`lock_version` 开着时才起作用；留空一项就不限这一项）；不填时第一个下载的版本成为锁。`lock_group` 最长 64 个字，`lock_resolution` 最长 16 字节                                                                      |
| `start_episode`                 | 从第几集开始追；之前的集不要                                                                                                                                                                                                                      |
| `follow_next_season`            | 追完以后自动追下一季                                                                                                                                                                                                                              |
| `library_id`                    | 整理进哪个媒体库；不填或 0 时按类型自动选                                                                                                                                                                                                         |
| `from_torrent`                  | 从站点上的一个种子开始追：`site`、`torrent_id`，可选 `title`（只在搜索结果的缓存里没有这个种子时，用作在这个站点上搜索的关键字）。起始集默认取这个种子的集号，建好以后马上推送它（不合质量档案或已经有这几集时不推，原因写在订阅的 `message` 里） |

回应是新建的订阅，来源记为 `app`。已经订阅过时回 400，TMDB 上找不到时回 404。带 `from_torrent` 时要从站点取种子并推送，回应会慢一些。

### PUT /subscriptions/{id}

修改订阅的设置，只改给了的字段（没给或给 `null` 的不变），条目与季不能改。可以给 `profile_id`、`upgrade`、`sites`（空数组是全部站点，`null` 是不改）、`downloader_id`、`category`、`tags`、`save_path`，以及追剧的 `schedule`、`lock_version`、`lock_group`、`lock_resolution`、`start_episode`、`follow_next_season`、`library_id`、`total_episodes`（这一季的集数：大于 0 时以它为准，0 改回按 TMDB）。`lock_group` 与 `lock_resolution` 都给空串是清掉锁住的版本，之后按下一个下载的版本重新定。

改了定时、版本锁、起始集或集数时，马上按新的设置重新算每一集、尽快搜索一次，运行记录里记一条。回应是更新后的订阅。

### GET /subscriptions/{id}/episodes

追剧每一集的情况（同订阅详情的 `episodes`）。电影没有分集，回 400。

### POST /subscriptions/{id}/episodes/{n}/skip

`{"skip": true}` 跳过第 n 集（不追：不算缺、不影响追完），`{"skip": false}` 重新要它。回应是改了以后每一集的情况。

### POST /subscriptions/{id}/episodes/{n}/unlock

`{"unlock": true}` 让第 n 集不受版本锁限制（锁住的版本久等不到时用，pt-tools 会马上搜一次），`{"unlock": false}` 恢复。回应是改了以后每一集的情况。

### GET /subscriptions/{id}/runs

订阅的运行记录，新的在前，参数 `page`、`page_size`（1 到 100）。每次主动搜索、RSS 命中、建立、手动操作各一条：`id`、`trigger`（`create`、`schedule`、`rss`、`manual`、`ai`）、`started_at`、`finished_at`、`status`（`ok`、`nothing`、`waiting`、`failed`、`partial`；手动改动的记录是 `changed`）、`summary`、`steps`（每一步的 `kind` 与 `text`：`kind` 是 `search`、`reject`、`lock`、`push`、`fail`、`adopt`、`wait` 或 `info`）与 `steps_truncated`（步骤太多，后面的没有记）。每个订阅保留最近 100 条、不超过 90 天。说明里下载器的地址会去掉。

### POST /subscriptions/{id}/torrents/{tid}/organize

重新整理订阅下载的一个种子（`tid` 是订阅详情 `torrents` 里的 `id`；整季包与单集一样，一个种子一次）：按订阅的条目与媒体库整理，不靠识别；已经整理好的文件不动。标成失败的种子改回等整理（7 天从现在重新算），整理成了马上标成已入库。回应同 `POST /media/organize`，运行记录里记一条。不是这个订阅的种子回 404，种子没有记下下载器或 info hash、或者是洗版换掉的旧版本（它的文件是特意从库里删掉的）时回 400。

### POST /subscriptions/{id}/torrents/{tid}/scrape

重新刮削这个种子整理进的电影或剧集，回应同 `POST /media/history/{id}/scrape`，运行记录里记一条。尚无整理好的文件时回 400（先重新整理），洗版换掉的旧版本也回 400。

### GET、PUT、DELETE /subscriptions/{id}/episode-rules

追剧的集号规则：种子标题里的集号怎么对到 TMDB 的集。每个制作组一条，`group` 为空的对所有组。`mode` 是 `tmdb`（按 TMDB 的集号）、`period_part`（按第几期与上下，例如综艺的「第 1 期下」是 TMDB 的第 2 集）、`date`（按播出日期）或 `offset`（TMDB 的集号 = 标题里的集号 + `offset`）。

- GET：全部规则，每条有 `group`、`mode`、`offset`、`cross_season`、`source`（`manual`、`ai` 或 `auto`）、`note`、`updated_at`；
- PUT：`{"group": "XX", "mode": "offset", "offset": 1, "note": "说明"}`，这个组已有规则时替换。`cross_season` 为 `true` 时这个组跨季接着编号（例如第 2 季第 1 集写成 S01E171）：标题写的是前面的季的种子按 `offset` 算作这一季的集，写成这一季的按正常编号。只和小于 0 的 `offset` 一起用，追第 1 季、选了剧集组的追剧回 400；不给是 `false`，别的 `mode` 不看它；
- DELETE：参数 `group`（不给是删对所有组的那条），没有这条时回 404。

三个都回应改了以后的全部规则。改了规则以后会尽快按新的规则搜索一次。

### POST /subscriptions/{id}/status

`{"status": "paused"}` 暂停，`{"status": "active"}` 恢复，恢复后会尽快搜索一次。回应是更新后的订阅。

### POST /subscriptions/{id}/search

立即搜索一次，回应 `{"message": "说明"}`。暂停的订阅回 400。

### DELETE /subscriptions/{id}

删除订阅，回应 `{"ok": true}`。下载器里的种子与媒体库里的文件不动。

### GET /explore

| 参数   | 说明                                                                  |
| ------ | --------------------------------------------------------------------- |
| `kind` | 必填，`movie` 或 `tv`                                                 |
| `list` | `trending`（热门，默认）、`popular`（流行）或 `search`（按 `q` 搜索） |
| `q`    | `list=search` 时的搜索词，最多 100 个字                               |
| `page` | 从 1 开始，热门与流行最多 20 页；搜索只有一页                         |

回应有 `items`、`page`、`total_pages`。每项有 `id`（TMDB 编号）、`media_type`、`title`、`original_title`、`year`、`overview`、`poster_path`、`vote_average`、`in_library`（已入库）、`subscribed` 与 `subscription_id`。

### GET /images/tmdb/{size}/{file}

TMDB 的图片：`file` 是 `poster_path` 去掉开头的 `/`，`size` 是海报尺寸 `w92`、`w154`、`w185`、`w342`、`w500`、`w780` 之一（不提供原图，原图可能有好几 MB）。pt-tools 按「媒体识别」里设置的图片地址与代理去取，回应是图片，带一天的缓存头；客户端因此不用直接连 TMDB（国内常常连不上）。取图片不需要 TMDB API Key。TMDB 上没有这张图时回 404，取不到时回 502（`upstream`）。pt-tools 同时最多取 4 张图，排队超过 10 秒回 503（`busy`，带 `Retry-After`）。

## AI 助手

这一组接口对应网页上的「AI 助手」，用法见 [AI 助手](../guide/assistant.md)。设置（接哪家大模型、API Key）只能在网页上改，这里没有。会话按调用者分开：每个令牌、每台配对的设备只看得到自己建的会话，网页登录看到的是网页上的会话。对话本身只要「读取」权限；模型要做改动类操作时，只有带「操作」权限的调用者能确认（只读的调用者，模型拿不到这些工具）。时间是 RFC 3339 格式的字符串。

### GET /assistant/status

回应 `enabled`（启用了，而且接口地址与模型都配好了）、`model`、`can_confirm`（调用者能不能确认改动类操作）、`chatops`，配了语音输入（Voltip 的地址与访问令牌都填了）时还有 `voice: true`。不含 API Key 与接口地址。主机的版本没有这一组接口时，`GET /meta` 的 `features` 里没有 `assistant`；版本还不支持 App 语音输入时没有 `voice`。

### POST /assistant/transcribe

请求体是一段录音，`Content-Type: audio/wav`，16 kHz 单声道 16 位，最多 20 MB（经远程中继时一次请求最多 16 MB；App 最长录 5 分钟，约 9.6 MB）。`?language=` 可以指定识别语言（`zh`、`en` 这样的代码，或者 `auto`），不给时用设置里的。pt-tools 把录音交给设置里的 Voltip，回 `{"text": "…"}`；录音里没有说话时 `text` 是空串。Voltip 的地址与访问令牌只在主机上。

出错时：没配语音输入回 409（`voice_disabled`）；不是 WAV、识别语言不对回 400（`invalid_argument`）；太大回 413（`too_large`）；Voltip 连不上、令牌不对、正忙回 502（`upstream`），`message` 写明原因。

### GET /assistant/conversations

调用者自己的会话，最近更新的在前，最多 100 个。每项有 `id`、`title`、`entry`（在哪里建的：`web`、`app`、`chatops`）、`running`、`created_at`、`updated_at`。

### POST /assistant/conversations

`{"title": "…", "message": "…"}`，两项都可选；带了 `message` 时还可以带 `model` 与 `effort`（同发消息）。只建会话时回 201；带了 `message` 时接着发这一条，回 202，`run` 里有这次运行的 `run_id` 与落库的用户消息。没有启用 AI 助手时回 409（`assistant_disabled`），这时也不留下空会话。

### GET /assistant/conversations/{id}

会话本身的字段，加上：

- `messages`：最近 200 条消息，按先后排。每条有 `id`、`run_id`、`role`（`user`、`assistant`、`tool`、`notice`）、`content`、`created_at`；助手的消息带 `tool_calls`（`id`、`name`、`arguments`、`write`），模型给了推理内容时带 `reasoning`（思考过程，脱敏以后的）；工具结果带 `tool_name`、`tool_call_id`、`is_error`。用户消息与助手消息带这一轮的 `model` 与 `effort`（没有时是设置里的模型、不指定推理等级）；在网页上发的、带了附件的用户消息有 `attachments`（`id`、`name`、`kind`（`image` 或 `text`）、`mime`、`size`，内容不经 App API 给）。`notice` 是 pt-tools 自己的提示（已停止、出错、到了步数上限、模型不认推理等级、前面的对话压缩成了摘要）。
- `confirmations`：待确认操作，`id`、`run_id`、`tool_call_id`、`tool`、`summary`（给人看的一句话）、`arguments`、`status`（`pending`、`approved`、`denied`、`expired`）、`decided_by`、`decided_at`、`expires_at`、`created_at`，以及写工具的预览：`changes`（每一项的 `label`、`before`、`after`，密钥 `secret` 为真、两边不写原文）与 `impact`（可能的影响）。按 `run_id` 与 `tool_call_id` 对上消息里的调用。
- `run_id`、`partial`、`partial_reasoning`：进行中的运行与它这一步到现在的回答文字、推理内容；`last_seq`：从这里接着读事件。
- `usage`：上下文用量，`context`（下一次请求大约要带的 token）、`estimated`（按字数估算的）、`window`（上下文窗口）、`window_source`（`setting`、`provider`、`table`、`default`）、`auto_compact`、`compact_percent`、`input` 与 `output`（本会话服务商报的输入、输出 token 合计）、`compacted`（压缩过）。见[上下文与压缩](../guide/assistant.md#上下文与压缩)。

### POST /assistant/conversations/{id}/messages

`{"text": "…"}`，最多 4000 个字。可选 `model`（这一轮用的模型，不能有空格，最长 128 个字符；不给时用设置里的模型）与 `effort`（推理等级 `none`、`minimal`、`low`、`medium`、`high`、`xhigh`，发给模型服务的是 `reasoning_effort`；不给时不指定）。模型服务因为推理等级拒绝请求时，pt-tools 去掉它重试一次，会话里多一条提示。回 202，带这次运行的 `run_id` 与落库的用户消息。同一个会话正在回答时回 409（`busy`）。App API 不收附件（附件只能在网页上发）。

### POST /assistant/conversations/{id}/cancel

停止会话进行中的回答，回应 `{"ok": true}`；没有在回答时什么也不做。正在等确认的操作作废，不执行。

### GET /assistant/conversations/{id}/events

长轮询：`after` 是上次读到的序号（会话详情的 `last_seq`，或者上一页的 `last`），`wait` 是没有事件时最多等几秒（默认与上限都是 25）。回应 `events`、`reset`、`last`、`running`。`reset` 为真时中间的事件丢了（或者 pt-tools 重启过），重新读会话，从它的 `last_seq` 接着读。

每个事件有 `seq`、`type`、`at`，按种类带：

| `type`         | 内容                                                       |
| -------------- | ---------------------------------------------------------- |
| `run_started`  | `run_id`                                                   |
| `delta`        | `text`：回答的一段文字；`replace` 为真时是到现在的全部文字 |
| `message`      | `message`：落库的一条消息（字段同会话详情）                |
| `tool_started` | `tool`：开始执行的工具调用                                 |
| `confirmation` | `confirmation`：建好的待确认操作，或者有了结论             |
| `run_finished` | `status`（`done`、`canceled`、`failed`），失败时带 `error` |

只有这几种。网页的事件流里还有推理内容的增量（`reasoning`）、用量（`usage`）与开始压缩（`compacting`），App API 不给（装着旧版本的 App 认不得新的种类）：跳过它们时 `last` 照样往后走，推理内容在回答落库以后见消息的 `reasoning`，用量见会话详情的 `usage`。

### POST /assistant/confirmations/{id}

`{"approve": true}` 确认执行，`{"approve": false}` 拒绝。要「操作」权限。回应是有了结论的待确认操作；已经有结论的（别处先点了、已经超时或作废）回 409（`decided`）。确认与拒绝都记在操作审计里；执行的操作另记一条，通道是「AI 助手」，触发用户是 `token:<令牌编号>` 或 `device:<设备编号>`。

## 消息模板

这一组接口对应网页上的「ChatOps → 消息模板」，写法见[消息模板](../guide/notify-channels.md#消息模板)。模板对所有通道生效，改了就影响之后发出的每一条通知与回复，所以保存与恢复默认要「操作」权限，模板的原文也只给有「操作」权限的调用者；令牌与设备的改动都记在操作审计里。示例值、内置文字的样子与预览的结果里像凭证的内容会被遮住。主机的版本没有这一组接口时，`GET /meta` 的 `features` 里没有 `templates`。

### GET /templates

回应 `groups`、`common_vars`、`events`：

- `groups`：事件的组，`key` 是 `notify`（通知）、`reply`（ChatOps 命令回复）或 `assistant`（AI 助手回复），另有 `name`、`desc`。
- `common_vars`：每种事件都有的变量。变量有 `key`、`type`（`string`、`int`、`float`、`bool`、`list`）、`desc`、`sample`（示例值写成的文字）；列表没有示例，每一项的字段在 `item` 里。
- `events`：每种事件一项，`type`、`group`、`name`、`desc`、`no_title`（只有正文）、`vars`、`sample_title` 与 `sample_text`（不改时发出去的样子）、`title` 与 `text`（现在的模板，空着的一项用内置文字；只给有「操作」权限的调用者，只读的调用者拿到的是空的，看 `customized` 知道有没有自定义）、`customized`、`updated_at`（自定义的时间，秒级时间戳）。

### POST /templates/preview

`{"type": "rss.matched", "title": "…", "text": "…"}`，用这种事件的示例数据渲染，不保存。回应 `{"title": "…", "text": "…"}`（只有正文的事件 `title` 是空的）。模板写得不对时回 400（`invalid_argument`），`message` 写明第几行哪里不对；没有这种事件时回 404。

### PUT /templates/{type}

`{"title": "…", "text": "…"}`，保存前按预览一样校验，不对时回 400；两项都空等于恢复默认。只有正文的事件填了标题也回 400。回应是保存以后的这种事件（字段同 `events` 的一项）。

### DELETE /templates/{type}

恢复成内置文字，回应 `{"ok": true}`；没有这种事件时回 404。

## 配置

这一组接口经配置网关读改 pt-tools 的配置，和 MCP 的 `get_config`、`change_config` 以及 AI 助手的[改配置](../guide/assistant.md#改配置)是同一套。改动交给网页上保存时用的同一个接口，校验、加密与热重载都一样。都要「配置」权限（`app:config`），另外读与预览要「读取」，保存要「操作」。网页登录有全部权限；配对的设备没有「配置」，调用回 403。

不能经这里改的：登录密码、API 令牌、远程访问、加密密钥、备份与恢复、AI 助手自己的设置（含语音输入）、ChatOps 绑定与管理员、qB 兼容入口。

### GET /config

配置目录：`resources` 是能读改的各类配置，每项有 `name`、`title`、`description`、`kind`（`object` 是一份设置，`list` 是一组）、`id_field`（列表项的编号字段）、`ops`、`fields`（能改的字段；`config.<键>` 表示以它开头的字段都能改）、`required`（新增时必填）、`secrets`（密钥字段）、`hints`（字段说明）。另有 `excluded`（不能经这里改的）与 `secret_placeholder`（`<已设置>`）。

### GET /config/{resource}

一类配置的现状：`resource`、`kind`；对象类是 `item`，列表类是 `items` 与 `id_field`。查询参数 `id` 只看列表里的一项（没有时回 404）。字段名与网页的接口一样；密钥的值是 `<已设置>`（有值）或空串，读出来就是原文的字段里地址的用户信息与查询串也遮掉了。

### POST /config/{resource}/preview

```json
{ "op": "update", "id": "2", "values": { "enabled": false } }
```

`op` 是 `set`（对象类）、`add`、`update` 或 `delete`（列表类，改与删要给 `id`）；`values` 只写要改的字段。数字、开关照现状的类型写；字符串写的数字按现状换成数字。密钥给新值才改，交回 `<已设置>` 表示不改，给空串表示清除。回应 `resource`、`op`、`id`、`summary`（一句话）、`changes`（每一项的 `label`、`field`、`before`、`after`、`secret`）、`impact`、`applied`（为假）。字段不认识、和现在一样、必填的没给时回 400（`invalid_argument`），`message` 写明能改的字段；资源或编号不存在时回 404。

### POST /config/{resource}/changes

同预览的请求体。按现状重新算一遍再保存（预览以后别处改过的照新的算），回应同预览，`applied` 为真，`item` 是改完的样子（删除时没有），新增出来的编号在 `id`。保存它的接口拒绝时照原样回原因：校验不过 400，冲突 409（`conflict`），服务没有启动 503。令牌与设备的保存记在操作审计里，参数记资源、操作、编号与改了哪些字段，不记值。

## 手机编辑与统计导出

`GET /meta` 的 `features` 增加 `mobile_editors`、`brush_manage`、`stats_export`；按周期分段的刷流收益（[`GET /brush/stats`](#get-brushstats)）是 `brush_stats`；新建订阅的草稿与试搜索（见下文[追剧助手](#追剧助手)）是 `subscription_assist`；下载器的分类与标签（[`GET /downloaders/{id}/labels`](#get-downloadersidlabels)）是 `downloader_labels`；[彻底删除一个种子](#彻底删除一个种子)是 `torrent_purge`；媒体库里整理好的内容（[`GET /media/libraries/{id}/items`](#get-medialibrariesiditems)）是 `media_library`。缺少能力时客户端提示升级，不尝试把请求转发到普通网页接口。App API 兼容级别保持 1。

| 方法   | 路径                            | 权限 | 用途                                                                                                                                                          |
| ------ | ------------------------------- | ---- | ------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| GET    | `/mobile/options`               | 读取 | 已启用站点、下载器（`enabled` 写明启用没有，停用的也列出）、下载器预设的保存目录（`directories`）、质量档案与媒体库的编号和名称；部分来源失败由 `errors` 报告 |
| GET    | `/subscriptions/draft`          | 读取 | 新建订阅以前读一个条目：一共几季、这一季几集、会整理进哪个媒体库、订阅过没有                                                                                  |
| POST   | `/subscriptions/search/preview` | 读取 | 试搜索：按尚未保存的表单搜一次，不推送、不写库                                                                                                                |
| GET    | `/brush/tasks/{id}`             | 读取 | 安全的刷流编辑配置                                                                                                                                            |
| POST   | `/brush/tasks/preview`          | 读取 | 预览刷流改动；请求为 `ConfigChange`，固定资源为刷流任务                                                                                                       |
| POST   | `/brush/tasks`                  | 操作 | 新建刷流任务                                                                                                                                                  |
| PUT    | `/brush/tasks/{id}`             | 操作 | 修改刷流任务                                                                                                                                                  |
| DELETE | `/brush/tasks/{id}`             | 操作 | 删除刷流任务；留下的种子交给自动删种                                                                                                                          |
| POST   | `/brush/tasks/{id}/status`      | 操作 | 启停任务，请求为 `{"enabled": true}` 或 `false`                                                                                                               |
| GET    | `/brush/tasks/{id}/runs`        | 读取 | 分页读取任务运行记录                                                                                                                                          |
| GET    | `/stats/aggregated`             | 读取 | 站点聚合统计，使用与网页统计相同的字段与计费下载口径                                                                                                          |
| GET    | `/stats/summary?range=today`    | 读取 | 周期增量，`range` 接受 `today`、`7d`、`30d`                                                                                                                   |

运行记录接口使用 `limit`（默认 20，上限 100）和 `offset` 分页，返回 `items` 与 `total`。

刷流新建、修改的请求字段与网页刷流配置一致，仅公开任务配置，包括运行时段 `run_windows`、`run_window_mode`、停刷日期 `pause_dates`、不加种的时段里没下完的种子 `off_hours_incomplete` 与低收益规则组 `low_yield_rules`（写法见[刷流任务的接口](../guide/brush.md#接口)）；修改时不带这几项就保留原来的。这些入口不会授予设备通用的 `app:config` 权限，也不能更改站点凭据或设备权限。写入沿用 App API 的审计。订阅的新建、修改和详情增加 `include_keywords`、`exclude_keywords`，语义与网页的标题包含、标题排除一致。

### 追剧助手

`GET /meta` 的 `features` 里有 `subscription_assist` 时才有这两个接口，都只要「读取」。

`GET /subscriptions/draft?media_type=tv&tmdb_id=1399&season=0`：新建订阅以前读一个条目，不改动任何东西。`season` 只对剧集，0 或不给是最新一季。回应 `media_type`、`tmdb_id`、`season`（剧集换成实际要追的那一季）、`seasons`（一共几季）、`total_episodes`（这一季几集）、`title`、`original_title`、`year`、`poster_path`、`anime`、`auto_library_id`（「按类型自动选」会整理进哪个库，0 是没有能用的库）、`subscription_id`（这一季或这部电影已经有的订阅，0 是没有）。TMDB 上没有这个条目或这一季时回 404。

`POST /subscriptions/search/preview`：按尚未保存的表单搜一次，和网页订阅弹窗里的[试搜索](../guide/media-subscribe.md#试搜索)一样，只读、不推送。请求：

| 字段                                   | 说明                                                                    |
| -------------------------------------- | ----------------------------------------------------------------------- |
| `media_type`、`tmdb_id`                | 必填                                                                    |
| `season`                               | 剧集的季，0 或不给是最新一季                                            |
| `profile_id`                           | 表单里的质量档案；0 或不给是设置里的默认档案（和保存以后一样）          |
| `sites`                                | 只在这些站点找；不给时是全部启用的站点。没启用的站点不搜，写进 `errors` |
| `include_keywords`、`exclude_keywords` | 表单里标题包含与排除的原样文字，写法同新建订阅，各最长 1024 字节        |
| `include_unmatched`                    | 也回对不上这个条目的种子（最多 50 个）                                  |

条目的别名、集号规则与剧集组照旧按库里这一季已有的订阅，没有订阅时按 TMDB。站点的搜索最多等 25 秒（含先读 TMDB 的时间），到点没回来的站点写进 `errors`，`timed_out` 为真；已经回来的站点照常出结果。站点的搜索结果缓存 10 分钟，只改标题包含、排除或质量档案再试会命中缓存；有站点出错的那次不缓存。

回应：`item`（条目，剧集还有 `seasons`、`total_episodes`）、`subscription`（这一季已有的订阅：`id`、`status`、`lock` 锁住的版本；没有时不给）、`profile`（这次打分用的档案，`id` 为 0 是没有质量档案、按分辨率与来源比）、`keywords`（这次搜的词）、`episodes`（每一集的情况：`number`、`state`，下载中的有 `site`）或 `movie`（电影的情况）、`groups`（同一个资源的几个站点的种子合成一组：`meta` 解析出的信息、`verdict` 打分与不符合的全部原因、`span` 覆盖的集、`covers` 能补上的集、`downloading`、`in_library`、`blocked`，以及 `members` 每个站点的种子：标题、副标题、体积、做种、优惠、H&R、拉黑没有与各自的 `verdict`）、`total`、`blocked_count`、`unmatched_count` 与 `unmatched`（对不上的种子与原因）、`errors`、`duration_ms`。回应里没有种子的链接、下载地址与 info hash。

同一个令牌或设备上一次试搜索尚未结束时回 409（`busy`）；全部调用者合计同时最多两次，满了等 2 秒还满时回 503（`busy`）并带 `Retry-After`。客户端取消请求（远程访问的取消、断开连接）时这次试搜索马上结束。
