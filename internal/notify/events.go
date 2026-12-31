package notify

import (
	"time"

	"github.com/sunerpy/pt-tools/internal/notify/tmpl"
)

// 事件类型。生产者用这些常量经 NewEvent 建事件；消息模板按它们一种一套。
const (
	EventRSSNew              = "rss.new"
	EventRSSMatched          = "rss.matched"
	EventRSSDigest           = "rss.digest"
	EventSubscribeDownloaded = "subscribe.downloaded"
	EventDoubanFailed        = "subscribe.douban_failed"
	EventFollowFound         = "media.followshow.found"
	EventFollowWaiting       = "media.followshow.waiting"
	EventFollowMissing       = "media.followshow.missing"
	EventFollowFailed        = "media.followshow.failed"
	EventMediaOrganized      = "media.organized"
	EventCalendarToday       = "media.calendar.today"
	EventMediaPlayback       = "media.playback"
	EventLoginExpiring       = "site.login_expiring"
	EventProbeFailed         = "site.probe_failed"
	EventProbeRecovered      = "site.probe_recovered"
	EventLoginTest           = "site.login_test"
	EventAttendanceDaily     = "attendance.daily"
	EventReportDaily         = "report.daily"
	EventDeadTorrents        = "downloader.dead_torrents"
	EventFreeEndPauseFailed  = "downloader.free_end_pause_failed"
	EventReseedRound         = "reseed.round"
	EventRatioGuardTripped   = "ratio_guard.tripped"
	EventRatioGuardResumed   = "ratio_guard.resumed"
	EventRemotePaired        = "remote.paired"
	EventBackupFailed        = "system.backup_failed"
	EventFreeWatchPushed     = "torrent.free_watch.pushed"
	EventFreeWatchExpired    = "torrent.free_watch.expired"
	EventFreeWatchFailed     = "torrent.free_watch.failed"
	EventFreeWatchRound      = "torrent.free_watch.round"
	EventTest                = "test"
)

// VarType 是变量的种类。数字分整数与浮点数：规范化按声明转成 int64 或 float64，不看字面上有没有小数点。
type VarType string

const (
	VarString VarType = "string"
	VarInt    VarType = "int"
	VarFloat  VarType = "float"
	VarBool   VarType = "bool"
	VarList   VarType = "list"
)

// Var 是一个模板变量。列表的每一项是对象，字段在 Item 里。
type Var struct {
	Key    string  `json:"key"`
	Type   VarType `json:"type"`
	Desc   string  `json:"desc"`
	Sample any     `json:"sample,omitempty"`
	Item   []Var   `json:"item,omitempty"`
}

// EventSpec 是一种事件：所在的组、名称、说明、专有变量，以及界面上展示的内置标题与正文的示例（按 Sample 生成的样子）。
// NoTitle 的事件（ChatOps 命令回复、AI 助手回复）只有正文，没有标题模板。
type EventSpec struct {
	Type        string `json:"type"`
	Group       string `json:"group"`
	Name        string `json:"name"`
	Desc        string `json:"desc"`
	NoTitle     bool   `json:"no_title,omitempty"`
	Vars        []Var  `json:"vars"`
	SampleTitle string `json:"sample_title"`
	SampleText  string `json:"sample_text"`
}

// CommonVars 是每种事件都有的变量。
var CommonVars = []Var{
	{Key: "event", Type: VarString, Desc: "事件类型", Sample: EventRSSMatched},
	{Key: "event_name", Type: VarString, Desc: "事件名称", Sample: "RSS 命中过滤规则"},
	{Key: "time", Type: VarString, Desc: "发生时间（本地时间，2006-01-02 15:04:05）", Sample: "2026-10-12 08:00:00"},
	{Key: "timestamp", Type: VarInt, Desc: "发生时间（秒级时间戳）", Sample: int64(1791763200)},
	{Key: "title", Type: VarString, Desc: "内置的标题"},
	{Key: "text", Type: VarString, Desc: "内置的正文"},
}

// WebhookVars 是只有 Webhook 请求体与地址里才有的变量。
var WebhookVars = []Var{
	{Key: "channel", Type: VarString, Desc: "通知通道的名称", Sample: "我的 Webhook"},
}

func more(desc string) Var {
	return Var{Key: "items_more", Type: VarInt, Desc: desc + "（列表最多 100 项）", Sample: int64(0)}
}

// todayItem 是今日更新与 /today 回复里一项的变量。
var todayItem = []Var{
	{Key: "title", Type: VarString, Desc: "订阅（带年份与季）加集号与集名；电影写上映"},
	{Key: "media_type", Type: VarString, Desc: "movie 或 tv"},
	{Key: "season", Type: VarInt, Desc: "季（电影是 0）"},
	{Key: "episode", Type: VarInt, Desc: "集（电影是 0）"},
	{Key: "name", Type: VarString, Desc: "集名"},
	{Key: "air_time", Type: VarString, Desc: "播出时刻（按播出时间追剧的才有，例如 21:30）"},
	{Key: "state", Type: VarString, Desc: "状态（library、downloading、waiting_version、missing、upcoming、skipped）"},
	{Key: "state_label", Type: VarString, Desc: "状态说明（已入库、下载中、等版本、缺、还没播、不追）"},
}

// notifyEvents 是通知组的事件（发到所有通知通道，Webhook 收到的也是这些）。改这里要同时改对应生产者。
var notifyEvents = []EventSpec{
	{
		Type: EventRSSNew, Name: "RSS 新种子", Desc: "RSS 拉到新种子（通知方式选了「全部」）",
		Vars: []Var{
			{Key: "site", Type: VarString, Desc: "站点", Sample: "hdtime"},
			{Key: "rss", Type: VarString, Desc: "RSS 名称", Sample: "HDTime 电影"},
			{Key: "torrent_title", Type: VarString, Desc: "种子标题", Sample: "Fake.Movie.2026.1080p.WEB-DL.H.264-FAKE"},
			{Key: "torrent_id", Type: VarString, Desc: "种子编号", Sample: "300101"},
			{Key: "link", Type: VarString, Desc: "种子详情页（按站点与种子编号拼的，不是 RSS 里的下载地址；拼不出时是空）", Sample: "https://hdtime.org/details.php?id=300101"},
			{Key: "published", Type: VarString, Desc: "发布时间", Sample: "2026-10-12 08:00"},
		},
		SampleTitle: "Fake.Movie.2026.1080p.WEB-DL.H.264-FAKE",
		SampleText:  "🆕 [hdtime] Fake.Movie.2026.1080p.WEB-DL.H.264-FAKE\n\n📅 2026-10-12 08:00\n🔗 https://hdtime.org/details.php?id=300101",
	},
	{
		Type: EventRSSMatched, Name: "RSS 命中过滤规则", Desc: "RSS 的种子命中了过滤规则（通知方式选了「命中规则」）",
		Vars: []Var{
			{Key: "site", Type: VarString, Desc: "站点", Sample: "hdtime"},
			{Key: "rss", Type: VarString, Desc: "RSS 名称", Sample: "HDTime 电影"},
			{Key: "torrent_title", Type: VarString, Desc: "种子标题", Sample: "Fake.Movie.2026.1080p.WEB-DL.H.264-FAKE"},
			{Key: "torrent_id", Type: VarString, Desc: "种子编号", Sample: "300101"},
			{Key: "subtitle", Type: VarString, Desc: "副标题", Sample: "假电影 | 中字"},
			{Key: "size", Type: VarString, Desc: "大小", Sample: "15.00 GB"},
			{Key: "size_bytes", Type: VarInt, Desc: "大小（字节）", Sample: int64(16106127360)},
			{Key: "free", Type: VarBool, Desc: "是不是免费", Sample: true},
			{Key: "free_end", Type: VarString, Desc: "免费到什么时候（本地时间；没有就是空）", Sample: "2026-10-13 08:00:00"},
			{Key: "free_remaining", Type: VarString, Desc: "免费还剩多久", Sample: "23h59min"},
			{Key: "rule", Type: VarString, Desc: "命中的过滤规则", Sample: "只要免费"},
			{Key: "link", Type: VarString, Desc: "种子详情页", Sample: "https://hdtime.org/details.php?id=300101"},
			{Key: "seeders", Type: VarInt, Desc: "做种数", Sample: int64(12)},
			{Key: "leechers", Type: VarInt, Desc: "下载数", Sample: int64(3)},
			{Key: "has_hr", Type: VarBool, Desc: "有没有 H&R", Sample: false},
		},
		SampleTitle: "Fake.Movie.2026.1080p.WEB-DL.H.264-FAKE",
		SampleText:  "🎯 [hdtime] Fake.Movie.2026.1080p.WEB-DL.H.264-FAKE\n\n📦 15.00 GB\n🆓 免费 (剩余 23h59min)\n📌 匹配规则：只要免费\n🔗 https://hdtime.org/details.php?id=300101",
	},
	{
		Type: EventRSSDigest, Name: "RSS 合并通知", Desc: "短时间里来了多条 RSS 通知，合成一条发",
		Vars: []Var{
			{Key: "count", Type: VarInt, Desc: "一共几条", Sample: int64(2)},
			{Key: "items", Type: VarList, Desc: "各条通知", Item: []Var{
				{Key: "title", Type: VarString, Desc: "这一条的内置标题"},
				{Key: "site", Type: VarString, Desc: "站点"},
				{Key: "torrent_title", Type: VarString, Desc: "种子标题"},
				{Key: "torrent_id", Type: VarString, Desc: "种子编号"},
			}, Sample: []map[string]any{
				{"title": "Fake.Movie.A.2026.1080p", "site": "hdtime", "torrent_title": "Fake.Movie.A.2026.1080p", "torrent_id": "300101"},
				{"title": "Fake.Movie.B.2026.2160p", "site": "hdtime", "torrent_title": "Fake.Movie.B.2026.2160p", "torrent_id": "300102"},
			}},
			more("省略的条数"),
		},
		SampleTitle: "RSS 摘要 · 2 条",
		SampleText:  "📦 2 条新通知\n\n1. Fake.Movie.A.2026.1080p\n2. Fake.Movie.B.2026.2160p\n",
	},
	{
		Type: EventSubscribeDownloaded, Name: "订阅下载", Desc: "订阅找到了资源并推送到下载器",
		Vars: []Var{
			{Key: "subscription", Type: VarString, Desc: "订阅（带年份与季）", Sample: "沙丘 (2021)"},
			{Key: "media_type", Type: VarString, Desc: "movie 或 tv", Sample: "movie"},
			{Key: "year", Type: VarInt, Desc: "年份", Sample: int64(2021)},
			{Key: "season", Type: VarInt, Desc: "季（电影是 0）", Sample: int64(0)},
			{Key: "episodes", Type: VarString, Desc: "这次下的集数（整季、第 3–5 集；电影是空）", Sample: ""},
			{Key: "torrent_title", Type: VarString, Desc: "种子标题", Sample: "Dune.2021.2160p.BluRay.x265-FAKE"},
			{Key: "site", Type: VarString, Desc: "站点", Sample: "hdtime"},
			{Key: "quality", Type: VarString, Desc: "质量（分辨率、来源、编码）", Sample: "2160p BluRay x265"},
			{Key: "poster", Type: VarString, Desc: "海报地址", Sample: "https://image.tmdb.org/t/p/w500/d5NXSklXo0qyIYkgV94XAgMIckC.jpg"},
		},
		SampleTitle: "订阅下载：沙丘 (2021)",
		SampleText:  "种子：Dune.2021.2160p.BluRay.x265-FAKE\n站点：hdtime\n质量：2160p BluRay x265\nhttps://image.tmdb.org/t/p/w500/d5NXSklXo0qyIYkgV94XAgMIckC.jpg",
	},
	{
		Type: EventDoubanFailed, Name: "豆瓣想看拉取失败", Desc: "豆瓣想看连续几次没拉到",
		Vars: []Var{
			{Key: "source", Type: VarString, Desc: "豆瓣用户", Sample: "我的豆瓣"},
			{Key: "fails", Type: VarInt, Desc: "连续失败次数", Sample: int64(3)},
			{Key: "error", Type: VarString, Desc: "最近一次的原因", Sample: "豆瓣返回 403"},
		},
		SampleTitle: "豆瓣想看拉取失败",
		SampleText:  "我的豆瓣：连续 3 次没拉到（豆瓣返回 403），之后按退避继续重试",
	},
	{
		Type: EventFollowFound, Name: "追剧更新", Desc: "追剧找到了新的集并推送到下载器",
		Vars: []Var{
			{Key: "subscription", Type: VarString, Desc: "追剧（带年份与季）", Sample: "现在就出发 (2023) 第 4 季"},
			{Key: "season", Type: VarInt, Desc: "季", Sample: int64(4)},
			{Key: "episodes", Type: VarString, Desc: "这次下的集（第 3 集、第 3–5 集、整季）", Sample: "第 3 集"},
			{Key: "torrent_title", Type: VarString, Desc: "种子标题", Sample: "Natural.High.S04E03.2023.1080p.TX.WEB-DL.H.264.DDP2.0-HHWEB"},
			{Key: "site", Type: VarString, Desc: "站点", Sample: "mteam"},
			{Key: "quality", Type: VarString, Desc: "质量（分辨率、来源、编码）", Sample: "1080p WEB-DL H.264"},
			{Key: "version", Type: VarString, Desc: "锁住的版本（制作组与分辨率；没开版本锁时是空）", Sample: "HHWEB 1080p"},
			{Key: "poster", Type: VarString, Desc: "海报地址", Sample: "https://image.tmdb.org/t/p/w500/fake.jpg"},
		},
		SampleTitle: "追剧更新：现在就出发 (2023) 第 4 季",
		SampleText:  "第 3 集\n种子：Natural.High.S04E03.2023.1080p.TX.WEB-DL.H.264.DDP2.0-HHWEB\n站点：mteam\n质量：1080p WEB-DL H.264\n版本：HHWEB 1080p",
	},
	{
		Type: EventFollowWaiting, Name: "追剧等版本", Desc: "追剧锁住的版本，播出很久了还没有",
		Vars: []Var{
			{Key: "subscription", Type: VarString, Desc: "追剧（带年份与季）", Sample: "现在就出发 (2023) 第 4 季"},
			{Key: "subscription_id", Type: VarInt, Desc: "追剧的编号（ChatOps 的 /unlock 要用）", Sample: int64(12)},
			{Key: "season", Type: VarInt, Desc: "季", Sample: int64(4)},
			{Key: "episodes", Type: VarString, Desc: "在等的集", Sample: "E05"},
			{Key: "version", Type: VarString, Desc: "锁住的版本（制作组与分辨率）", Sample: "HHWEB 1080p"},
			{Key: "days", Type: VarInt, Desc: "最早的那一集播出几天了", Sample: int64(7)},
		},
		SampleTitle: "追剧等版本：现在就出发 (2023) 第 4 季",
		SampleText:  "E05 播出 7 天了，还没有 HHWEB 1080p 的版本，会接着等。要这一集换别的版本：/unlock 12 5",
	},
	{
		Type: EventFollowMissing, Name: "追剧缺集提醒", Desc: "追剧确认已播出的集连续缺少至少 14 天",
		Vars: []Var{
			{Key: "subscription", Type: VarString, Desc: "追剧（带年份与季）", Sample: "现在就出发 (2023) 第 4 季"},
			{Key: "subscription_id", Type: VarInt, Desc: "追剧的编号", Sample: int64(12)},
			{Key: "season", Type: VarInt, Desc: "季", Sample: int64(4)},
			{Key: "episodes", Type: VarString, Desc: "本次提醒的缺集", Sample: "E19、E20"},
			{Key: "days", Type: VarInt, Desc: "这批集连续缺少的最短天数", Sample: int64(14)},
			{Key: "sites", Type: VarString, Desc: "当前追剧限定的站点", Sample: "springsunday"},
		},
		SampleTitle: "追剧缺集提醒：现在就出发 (2023) 第 4 季",
		SampleText:  "E19、E20 已播出，连续缺少至少 14 天。\n订阅限定站点：springsunday。请检查站点选择、质量档案和关键词筛选。",
	},
	{
		Type: EventFollowFailed, Name: "追剧出错", Desc: "追剧连续几次没有搜成",
		Vars: []Var{
			{Key: "subscription", Type: VarString, Desc: "追剧（带年份与季）", Sample: "现在就出发 (2023) 第 4 季"},
			{Key: "season", Type: VarInt, Desc: "季", Sample: int64(4)},
			{Key: "fails", Type: VarInt, Desc: "连续失败次数", Sample: int64(3)},
			{Key: "error", Type: VarString, Desc: "最近一次的结果", Sample: "搜索「Natural High S04」失败：站点超时"},
		},
		SampleTitle: "追剧出错：现在就出发 (2023) 第 4 季",
		SampleText:  "连续 3 次没有搜成：搜索「Natural High S04」失败：站点超时",
	},
	{
		Type: EventMediaOrganized, Name: "入库", Desc: "下载完的电影或剧集整理进了媒体库",
		Vars: []Var{
			{Key: "name", Type: VarString, Desc: "片名（带年份）", Sample: "沙丘 (2021)"},
			{Key: "media_type", Type: VarString, Desc: "movie 或 tv", Sample: "movie"},
			{Key: "episodes", Type: VarString, Desc: "入库的集（剧集才有）", Sample: ""},
			{Key: "files", Type: VarInt, Desc: "入库的文件数", Sample: int64(1)},
			{Key: "quality", Type: VarString, Desc: "画质", Sample: "2160p BluRay"},
			{Key: "library", Type: VarString, Desc: "媒体库", Sample: "电影"},
			{Key: "torrent", Type: VarString, Desc: "种子名", Sample: "Dune.2021.2160p.BluRay.x265-FAKE"},
			{Key: "poster", Type: VarString, Desc: "海报地址", Sample: "https://image.tmdb.org/t/p/w500/d5NXSklXo0qyIYkgV94XAgMIckC.jpg"},
		},
		SampleTitle: "入库：沙丘 (2021)",
		SampleText:  "电影\n画质：2160p BluRay\n媒体库：电影\n种子：Dune.2021.2160p.BluRay.x265-FAKE\n海报：https://image.tmdb.org/t/p/w500/d5NXSklXo0qyIYkgV94XAgMIckC.jpg",
	},
	{
		Type: EventCalendarToday, Name: "今日更新", Desc: "订阅设置里开了每天推送今天的更新：今天播出的集与上映的电影（暂停的订阅不算，没有时不发）",
		Vars: []Var{
			{Key: "day", Type: VarString, Desc: "日期", Sample: "2026-11-03"},
			{Key: "count", Type: VarInt, Desc: "今天播出的集与上映的电影一共几项", Sample: int64(2)},
			{Key: "in_library", Type: VarInt, Desc: "其中已入库的", Sample: int64(0)},
			{Key: "items", Type: VarList, Desc: "各项（按播出时刻）", Item: todayItem, Sample: []map[string]any{
				{
					"title": "最后生还者 (2023) 第 2 季 E03「路」", "media_type": "tv", "season": int64(2), "episode": int64(3), "name": "路",
					"air_time": "21:30", "state": "upcoming", "state_label": "还没播",
				},
				{
					"title": "现在就出发 (2023) 第 4 季 E05「第 3 期上」", "media_type": "tv", "season": int64(4), "episode": int64(5), "name": "第 3 期上",
					"air_time": "", "state": "missing", "state_label": "缺",
				},
			}},
			more("省略的项数"),
		},
		SampleTitle: "📺 今日更新 2026-11-03",
		SampleText:  "今天播出 2 集：\n· 最后生还者 (2023) 第 2 季 E03「路」 21:30 · 还没播\n· 现在就出发 (2023) 第 4 季 E05「第 3 期上」 · 缺",
	},
	{
		Type: EventMediaPlayback, Name: "媒体服务器播放", Desc: "媒体服务器的 Webhook 报来开始播放或停止播放（每台服务器单独选通道，默认不发）",
		Vars: []Var{
			{Key: "server", Type: VarString, Desc: "媒体服务器的名字", Sample: "Jellyfin"},
			{Key: "user", Type: VarString, Desc: "谁在看", Sample: "admin"},
			{Key: "action", Type: VarString, Desc: "start（开始播放）或 stop（停止播放）", Sample: "start"},
			{Key: "action_label", Type: VarString, Desc: "开始播放或停止播放", Sample: "开始播放"},
			{Key: "name", Type: VarString, Desc: "片名（电影带年份，剧集带季集与集名）", Sample: "最后生还者 S01E01「当你迷失在黑暗中」"},
			{Key: "media_type", Type: VarString, Desc: "movie、tv，别的是空串", Sample: "tv"},
			{Key: "season", Type: VarInt, Desc: "季（电影是 0）", Sample: int64(1)},
			{Key: "episode", Type: VarInt, Desc: "集（电影是 0）", Sample: int64(1)},
			{Key: "device", Type: VarString, Desc: "设备", Sample: "Living Room TV"},
			{Key: "client", Type: VarString, Desc: "客户端", Sample: "Jellyfin Web"},
		},
		SampleTitle: "▶️ 开始播放：最后生还者 S01E01「当你迷失在黑暗中」",
		SampleText:  "Jellyfin · admin · Living Room TV（Jellyfin Web）",
	},
	{
		Type: EventLoginExpiring, Name: "站点即将被封号", Desc: "站点很久没有活跃，快到封号期限",
		Vars: []Var{
			{Key: "site", Type: VarString, Desc: "站点", Sample: "hdtime"},
			{Key: "tier", Type: VarString, Desc: "提醒档位", Sample: "d7"},
			{Key: "days_remaining", Type: VarInt, Desc: "还剩几天", Sample: int64(7)},
			{Key: "last_active", Type: VarString, Desc: "上次活跃（本地时间）", Sample: "2026-08-20 10:00:00"},
			{Key: "days_since_active", Type: VarInt, Desc: "距上次活跃几天", Sample: int64(53)},
			{Key: "access_stale", Type: VarBool, Desc: "自动访问刷新不了活跃时间、要手动登录", Sample: false},
		},
		SampleTitle: "[pt-tools] 站点 hdtime 即将被封号",
		SampleText:  "上次活跃 2026-08-20T02:00:00Z（53 天前，依据：站点用户信息）；建议访问站点并浏览页面以刷新活跃时间（多数站点仅靠登录不更新 last_access）。剩余 7 天 (tier=d7)。",
	},
	{
		Type: EventProbeFailed, Name: "站点探测失败", Desc: "站点的登录状态探测持续失败",
		Vars: []Var{
			{Key: "site", Type: VarString, Desc: "站点", Sample: "hdtime"},
			{Key: "status", Type: VarString, Desc: "状态", Sample: "cookie_expired"},
			{Key: "status_label", Type: VarString, Desc: "状态说明", Sample: "Cookie 失效"},
			{Key: "since", Type: VarString, Desc: "从什么时候开始失败（本地时间）", Sample: "2026-10-12 06:00:00"},
			{Key: "advice", Type: VarString, Desc: "建议", Sample: "请重新同步 Cookie，或检查 API Key / Passkey 是否仍然有效。"},
			{Key: "diagnosis", Type: VarString, Desc: "诊断信息（可能是空）", Sample: "跳转到了登录页"},
		},
		SampleTitle: "[pt-tools] 站点 hdtime 探测失败",
		SampleText:  "状态：Cookie 失效（cookie_expired），自 2026-10-11T22:00:00Z 起持续失败。请重新同步 Cookie，或检查 API Key / Passkey 是否仍然有效。\n诊断：跳转到了登录页",
	},
	{
		Type: EventProbeRecovered, Name: "站点探测恢复", Desc: "探测失败以后又成功了",
		Vars: []Var{
			{Key: "site", Type: VarString, Desc: "站点", Sample: "hdtime"},
			{Key: "probed_at", Type: VarString, Desc: "最近一次成功的探测（本地时间）", Sample: "2026-10-12 09:00:00"},
		},
		SampleTitle: "[pt-tools] 站点 hdtime 探测已恢复",
		SampleText:  "最近一次探测成功（2026-10-12T01:00:00Z），登录状态已恢复正常。",
	},
	{
		Type: EventLoginTest, Name: "登录提醒测试", Desc: "在站点的登录状态里点了「测试提醒」",
		Vars: []Var{
			{Key: "site", Type: VarString, Desc: "站点", Sample: "hdtime"},
			{Key: "tier", Type: VarString, Desc: "当前提醒档位", Sample: "ok"},
			{Key: "days_remaining", Type: VarInt, Desc: "还剩几天", Sample: int64(60)},
			{Key: "last_active", Type: VarString, Desc: "当前判定的活跃时间（本地时间；不知道就是空）", Sample: "2026-10-12 08:00:00"},
		},
		SampleTitle: "[pt-tools][测试] 站点 hdtime 登录提醒",
		SampleText:  "这是一条测试提醒。当前判定活跃 2026-10-12T00:00:00Z，剩余 60 天 (tier=ok)。若你收到此消息，说明该站点的通知通道配置正常。",
	},
	{
		Type: EventAttendanceDaily, Name: "签到结果", Desc: "当天开启签到的站点都有结果以后的汇总",
		Vars: []Var{
			{Key: "day", Type: VarString, Desc: "日期", Sample: "2026-10-12"},
			{Key: "signed", Type: VarInt, Desc: "签到成功或已签到的站点数", Sample: int64(1)},
			{Key: "failed", Type: VarInt, Desc: "签到失败的站点数", Sample: int64(1)},
			{Key: "items", Type: VarList, Desc: "各站点", Item: []Var{
				{Key: "site", Type: VarString, Desc: "站点"},
				{Key: "status", Type: VarString, Desc: "状态（signed、already、failed、unsupported、pending）"},
				{Key: "status_label", Type: VarString, Desc: "状态说明"},
				{Key: "message", Type: VarString, Desc: "站点返回的说明或失败原因"},
			}, Sample: []map[string]any{
				{"site": "hdtime", "status": "signed", "status_label": "签到成功", "message": "获得 10 魔力"},
				{"site": "hdsky", "status": "failed", "status_label": "签到失败", "message": "站点超时"},
			}},
			more("省略的站点数"),
		},
		SampleTitle: "[pt-tools] 2026-10-12 签到结果",
		SampleText:  "· hdtime：签到成功（获得 10 魔力）\n· hdsky：签到失败（站点超时）",
	},
	{
		Type: EventReportDaily, Name: "每日战报", Desc: "每天定时发的上传、下载（计费）与魔力统计（登录异常、分享率保护、签到、刷流、辅种几段只在 text 里）",
		Vars: []Var{
			{Key: "day", Type: VarString, Desc: "统计的日期（统计范围是前一天时是昨天）", Sample: "2026-10-12"},
			{Key: "scope", Type: VarString, Desc: "统计范围：previous_day（前一天整天）或 today（当天截至发送时刻）", Sample: "previous_day"},
			{Key: "uploaded", Type: VarString, Desc: "合计上传", Sample: "120.00 GB"},
			{Key: "downloaded", Type: VarString, Desc: "合计下载（计费）", Sample: "30.00 GB"},
			{Key: "uploaded_bytes", Type: VarInt, Desc: "合计上传（字节）", Sample: int64(128849018880)},
			{Key: "downloaded_bytes", Type: VarInt, Desc: "合计下载（计费，字节）", Sample: int64(32212254720)},
			{Key: "bonus", Type: VarFloat, Desc: "合计魔力", Sample: float64(1234.5)},
			{Key: "items", Type: VarList, Desc: "各站点（按上传从多到少）", Item: []Var{
				{Key: "site", Type: VarString, Desc: "站点"},
				{Key: "uploaded", Type: VarString, Desc: "上传"},
				{Key: "downloaded", Type: VarString, Desc: "下载（计费）"},
				{Key: "uploaded_bytes", Type: VarInt, Desc: "上传（字节）"},
				{Key: "downloaded_bytes", Type: VarInt, Desc: "下载（计费，字节）"},
				{Key: "bonus", Type: VarFloat, Desc: "魔力"},
			}, Sample: []map[string]any{
				{"site": "HDTime", "uploaded": "100.00 GB", "downloaded": "20.00 GB", "uploaded_bytes": int64(107374182400), "downloaded_bytes": int64(21474836480), "bonus": float64(1000)},
				{"site": "HDSky", "uploaded": "20.00 GB", "downloaded": "10.00 GB", "uploaded_bytes": int64(21474836480), "downloaded_bytes": int64(10737418240), "bonus": float64(234.5)},
			}},
			more("省略的站点数"),
		},
		SampleTitle: "📊 每日战报 2026-10-12（前一天）",
		SampleText:  "昨日合计：上传 120.00 GB · 下载（计费）30.00 GB · 魔力 1234.5\n· HDTime：上传 100.00 GB · 下载（计费）20.00 GB · 魔力 1000\n· HDSky：上传 20.00 GB · 下载（计费）10.00 GB · 魔力 234.5",
	},
	{
		Type: EventDeadTorrents, Name: "失效种子", Desc: "下载器助手扫到 tracker 报告未注册或不存在的种子",
		Vars: []Var{
			{Key: "downloader", Type: VarString, Desc: "下载器", Sample: "家里的 qB"},
			{Key: "count", Type: VarInt, Desc: "失效种子数", Sample: int64(2)},
			{Key: "size", Type: VarString, Desc: "合计大小", Sample: "30.0 GiB"},
			{Key: "size_bytes", Type: VarInt, Desc: "合计大小（字节）", Sample: int64(32212254720)},
			{Key: "items", Type: VarList, Desc: "各种子", Item: []Var{
				{Key: "name", Type: VarString, Desc: "种子名"},
				{Key: "size", Type: VarString, Desc: "大小"},
				{Key: "size_bytes", Type: VarInt, Desc: "大小（字节）"},
			}, Sample: []map[string]any{
				{"name": "Old.Movie.2019.1080p", "size": "20.0 GiB", "size_bytes": int64(21474836480)},
				{"name": "Old.Show.S01.720p", "size": "10.0 GiB", "size_bytes": int64(10737418240)},
			}},
			more("省略的种子数"),
		},
		SampleTitle: "下载器助手：发现失效种子",
		SampleText:  "家里的 qB 里有 2 个种子（共 30.0 GiB）的 tracker 报告未注册或不存在。到「下载器助手 → 失效种子」确认后再删除，这里不会自动删。\n· Old.Movie.2019.1080p\n· Old.Show.S01.720p",
	},
	{
		Type: EventFreeEndPauseFailed, Name: "免费结束暂停失败", Desc: "免费期结束时连续几次没能在下载器里暂停种子（每个免费期发一次）",
		Vars: []Var{
			{Key: "site", Type: VarString, Desc: "站点", Sample: "hdsky"},
			{Key: "torrent_title", Type: VarString, Desc: "种子标题", Sample: "Dune.Part.Two.2024.2160p"},
			{Key: "downloader", Type: VarString, Desc: "下载器", Sample: "家里的 qB"},
			{Key: "free_end", Type: VarString, Desc: "免费结束时间", Sample: "2026-10-16 20:00"},
			{Key: "failures", Type: VarInt, Desc: "连续失败次数", Sample: int64(3)},
			{Key: "error", Type: VarString, Desc: "最后一次失败的原因", Sample: "暂停接口返回成功，但下载器里的状态仍是 downloading"},
		},
		SampleTitle: "免费结束暂停失败",
		SampleText:  "「Dune.Part.Two.2024.2160p」（hdsky）的免费期在 2026-10-16 20:00 结束，已经连续 3 次没能在下载器 家里的 qB 里暂停：暂停接口返回成功，但下载器里的状态仍是 downloading。pt-tools 会继续重试；也请到下载器里手动暂停，避免产生计费下载量。",
	},
	{
		Type: EventRatioGuardTripped, Name: "分享率保护触发",
		Desc: "站点的计费下载量比 pt-tools 预计的多出阈值，或分享率异常下降：停止这个站点的新增下载并暂停它在下载的种子（不受静默时段限制）",
		Vars: []Var{
			{Key: "site", Type: VarString, Desc: "站点", Sample: "hdsky"},
			{Key: "site_name", Type: VarString, Desc: "站点名称", Sample: "HDSky"},
			{Key: "signal", Type: VarString, Desc: "信号：billable（计费下载异常）或 ratio_drop（分享率异常下降）", Sample: "billable"},
			{Key: "signal_label", Type: VarString, Desc: "信号的名称", Sample: "计费下载异常"},
			{Key: "reason", Type: VarString, Desc: "一句话原因", Sample: "24 小时内站点计费下载增加 1.40 TiB，pt-tools 预计 0 B，多出 1.40 TiB（阈值 50.00 GiB）"},
			{Key: "window_hours", Type: VarInt, Desc: "窗口（小时）", Sample: int64(24)},
			{Key: "billed", Type: VarString, Desc: "窗口内站点计费下载的增量（Δ计费）", Sample: "1.40 TiB"},
			{Key: "billed_bytes", Type: VarInt, Desc: "Δ计费（字节）", Sample: int64(1539316278886)},
			{Key: "expected", Type: VarString, Desc: "pt-tools 预计的计费下载（Δ预计）", Sample: "0 B"},
			{Key: "expected_bytes", Type: VarInt, Desc: "Δ预计（字节）", Sample: int64(0)},
			{Key: "unexplained", Type: VarString, Desc: "无法解释的计费下载（Δ计费 − Δ预计）", Sample: "1.40 TiB"},
			{Key: "unexplained_bytes", Type: VarInt, Desc: "无法解释的计费下载（字节）", Sample: int64(1539316278886)},
			{Key: "threshold", Type: VarString, Desc: "触发的信号的阈值", Sample: "50.00 GiB"},
			{Key: "ratio_before", Type: VarFloat, Desc: "基线分享率（下载量为 0 时是 -1）", Sample: float64(3.2)},
			{Key: "ratio_now", Type: VarFloat, Desc: "现在的分享率", Sample: float64(2.1)},
			{Key: "ratio_adjusted", Type: VarFloat, Desc: "扣掉 pt-tools 可解释的下载后的分享率", Sample: float64(2.1)},
			{Key: "drop_pct", Type: VarFloat, Desc: "扣掉可解释部分后分享率的降幅（%）", Sample: float64(34.4)},
			{Key: "stopped_entrances", Type: VarString, Desc: "停了哪些入口", Sample: "刷流（2 个任务）、RSS（1 条）、网页、App、MCP、AI 助手与 qB 兼容入口的推送、下载器页面添加"},
			{Key: "paused", Type: VarInt, Desc: "暂停了几个在下载的种子", Sample: int64(3)},
			{Key: "pause_pending", Type: VarInt, Desc: "还没暂停成的种子数（下载器连不上等，之后自动重试）", Sample: int64(0)},
			{Key: "missing_downloaders", Type: VarString, Desc: "没读到的下载器（空是都读到了）", Sample: ""},
			{Key: "tripped_at", Type: VarString, Desc: "触发时间", Sample: "2026-12-18 10:00:00"},
			{Key: "resume_hint", Type: VarString, Desc: "怎么恢复", Sample: "确认原因后到「全局设置 → 分享率保护」恢复，或发送 /guard resume hdsky"},
		},
		SampleTitle: "分享率保护：HDSky 已停止新增下载",
		SampleText: "HDSky 触发了分享率保护（计费下载异常）：24 小时内站点计费下载增加 1.40 TiB，pt-tools 预计 0 B，多出 1.40 TiB（阈值 50.00 GiB）。\n" +
			"· 窗口：2026-12-17 10:00 → 2026-12-18 10:00\n· 计费下载：站点增加 1.40 TiB，pt-tools 预计 0 B\n" +
			"· 分享率：3.20 → 2.10（扣掉 pt-tools 可解释的下载后 2.10）\n" +
			"· 已停止新增下载：刷流（2 个任务）、RSS（1 条）、网页、App、MCP、AI 助手与 qB 兼容入口的推送、下载器页面添加\n" +
			"· 已暂停这个站点在下载的 3 个种子\n确认原因后到「全局设置 → 分享率保护」恢复，或发送 /guard resume hdsky。",
	},
	{
		Type: EventRatioGuardResumed, Name: "分享率保护恢复", Desc: "用户手动恢复了一个触发了分享率保护的站点（网页、App 或 ChatOps）",
		Vars: []Var{
			{Key: "site", Type: VarString, Desc: "站点", Sample: "hdsky"},
			{Key: "site_name", Type: VarString, Desc: "站点名称", Sample: "HDSky"},
			{Key: "tripped_at", Type: VarString, Desc: "这次保护的触发时间", Sample: "2026-12-18 10:00:00"},
			{Key: "resumed_by", Type: VarString, Desc: "谁恢复的（通道:身份）", Sample: "web:admin"},
			{Key: "resume_torrents", Type: VarBool, Desc: "是否同时开始了保护暂停的种子", Sample: true},
			{Key: "resumed", Type: VarInt, Desc: "已开始的种子数", Sample: int64(3)},
			{Key: "resume_pending", Type: VarInt, Desc: "还没开始成的种子数（之后自动重试）", Sample: int64(0)},
			{Key: "gone", Type: VarInt, Desc: "已不在下载器里的种子数", Sample: int64(0)},
			{Key: "kept", Type: VarInt, Desc: "选了不恢复、保持暂停的种子数", Sample: int64(0)},
		},
		SampleTitle: "分享率保护：HDSky 已恢复",
		SampleText:  "HDSky 的分享率保护已恢复，可以新增下载了；已开始保护暂停的 3 个种子。\n· 恢复人：web:admin\n· 基线从现在重新开始，6 小时以后才会再判断",
	},
	{
		Type: EventReseedRound, Name: "辅种结果", Desc: "IYUU 辅种的一轮结束（辅种设置里开了每轮结果推送；pt-tools 退出时被打断的轮次不发）",
		Vars: []Var{
			{Key: "run_id", Type: VarInt, Desc: "轮次编号", Sample: int64(12)},
			{Key: "trigger", Type: VarString, Desc: "怎么开始的（schedule、manual、continue、retry）", Sample: "schedule"},
			{Key: "trigger_label", Type: VarString, Desc: "怎么开始的（定时、立即运行、继续、重试）", Sample: "定时"},
			{Key: "status", Type: VarString, Desc: "结果（ok、partial、limited、stopped、failed）", Sample: "ok"},
			{Key: "status_label", Type: VarString, Desc: "结果说明", Sample: "完成"},
			{Key: "hashes", Type: VarInt, Desc: "查询的种子数（重试轮次是选中的记录数）", Sample: int64(1200)},
			{Key: "candidates", Type: VarInt, Desc: "找到的可辅种数", Sample: int64(35)},
			{Key: "created", Type: VarInt, Desc: "加入的辅种（建成的任务）数", Sample: int64(3)},
			{Key: "failed", Type: VarInt, Desc: "下载或核对没通过的个数", Sample: int64(1)},
			{Key: "gone", Type: VarInt, Desc: "站点上已经删了的种子数", Sample: int64(0)},
			{Key: "skipped", Type: VarInt, Desc: "跳过的个数", Sample: int64(31)},
			{Key: "iyuu_calls", Type: VarInt, Desc: "这一轮请求 IYUU 的次数", Sample: int64(3)},
			{Key: "duration", Type: VarString, Desc: "用了多久（不含暂停的时间）", Sample: "4 分钟"},
			{Key: "duration_seconds", Type: VarInt, Desc: "用了多久（秒，不含暂停的时间）", Sample: int64(250)},
			{Key: "stopped", Type: VarString, Desc: "没跑完的原因（提前停下、被停止、未能开始时才有）", Sample: ""},
			{Key: "summary", Type: VarString, Desc: "一句话结果", Sample: "查询 1200 个种子，找到 35 个可辅种，加入 3 个，失败 1 个，跳过 31 个"},
		},
		SampleTitle: "辅种：第 12 轮完成（定时）",
		SampleText:  "查询 1200 个种子，找到 35 个可辅种，加入 3 个，失败 1 个，跳过 31 个。\n用时 4 分钟，请求 IYUU 3 次。",
	},
	{
		Type: EventRemotePaired, Name: "新设备配对", Desc: "手机 App 扫码配对成功",
		Vars: []Var{
			{Key: "device", Type: VarString, Desc: "设备名", Sample: "我的手机"},
			{Key: "permission", Type: VarString, Desc: "权限（完全控制或只读）", Sample: "完全控制"},
		},
		SampleTitle: "新设备已配对",
		SampleText:  "设备「我的手机」已经配对，权限：完全控制。如果不是你本人操作，请在「系统 → 远程访问」撤销这台设备。",
	},
	{
		Type: EventBackupFailed, Name: "备份失败", Desc: "定时备份没做成（每天最多发一次）",
		Vars: []Var{
			{Key: "dir", Type: VarString, Desc: "备份目录", Sample: "/mnt/backup/pt-tools"},
			{Key: "error", Type: VarString, Desc: "失败的原因", Sample: "创建备份目录失败: mkdir /mnt/backup/pt-tools: permission denied"},
			{Key: "last_ok", Type: VarString, Desc: "上一次备份成功的时间（本地时间；从没成功过时为空）", Sample: "2026-10-31 04:30"},
		},
		SampleTitle: "备份失败",
		SampleText:  "今天的定时备份没做成：创建备份目录失败: mkdir /mnt/backup/pt-tools: permission denied。\n备份目录：/mnt/backup/pt-tools\n上一次成功的备份：2026-10-31 04:30\n请到「全局设置 → 备份」检查备份目录，或者点「立即备份」再试一次。",
	},
	{
		Type: EventFreeWatchPushed, Name: "等到免费", Desc: "等免费的种子免费了，已推送到下载器",
		Vars: []Var{
			{Key: "site", Type: VarString, Desc: "站点", Sample: "hdtime"},
			{Key: "torrent_title", Type: VarString, Desc: "种子标题", Sample: "Fake.Movie.2026.2160p.WEB-DL.H.265-FAKE"},
			{Key: "torrent_id", Type: VarString, Desc: "种子编号", Sample: "300101"},
			{Key: "downloader", Type: VarString, Desc: "推送到的下载器", Sample: "家里的 qB"},
			{Key: "size", Type: VarString, Desc: "大小（不知道时为空）", Sample: "15.00 GiB"},
			{Key: "free_end", Type: VarString, Desc: "免费到什么时候（本地时间；长期免费、推送改为辅种、或 push_error 为真时为空）", Sample: "2026-11-05 08:00:00"},
			{Key: "free_remaining", Type: VarString, Desc: "免费还剩多久（长期免费、推送改为辅种、或 push_error 为真时为空）", Sample: "23h59min"},
			{Key: "push_error", Type: VarBool, Desc: "推送时下载器报了错，种子其实加进去了（可能还暂停着，需要时手动开始）", Sample: false},
		},
		SampleTitle: "等到免费了，已推送",
		SampleText:  "「Fake.Movie.2026.2160p.WEB-DL.H.265-FAKE」（hdtime）免费了，已推送到 家里的 qB。\n免费到 2026-11-05 08:00:00（还剩 23h59min），到时候没下完会暂停。",
	},
	{
		Type: EventFreeWatchExpired, Name: "等免费到期", Desc: "等免费的种子等到期了还没推送（一直没免费，或读到过免费但一直没推成），不再等",
		Vars: []Var{
			{Key: "site", Type: VarString, Desc: "站点", Sample: "hdtime"},
			{Key: "torrent_title", Type: VarString, Desc: "种子标题", Sample: "Fake.Movie.2026.2160p.WEB-DL.H.265-FAKE"},
			{Key: "torrent_id", Type: VarString, Desc: "种子编号", Sample: "300101"},
			{Key: "days", Type: VarInt, Desc: "等了几天", Sample: int64(7)},
			{Key: "saw_free", Type: VarBool, Desc: "读到过免费，只是一直没推成（刷流一直在管、磁盘或站点容量一直不放行）", Sample: false},
		},
		SampleTitle: "等免费到期了",
		SampleText:  "「Fake.Movie.2026.2160p.WEB-DL.H.265-FAKE」（hdtime）等了 7 天还没免费，不再等了。",
	},
	{
		Type: EventFreeWatchFailed, Name: "等免费不再等", Desc: "等免费的种子连续几次没成（读不到优惠、下载或推送失败），不再等",
		Vars: []Var{
			{Key: "site", Type: VarString, Desc: "站点", Sample: "hdtime"},
			{Key: "torrent_title", Type: VarString, Desc: "种子标题", Sample: "Fake.Movie.2026.2160p.WEB-DL.H.265-FAKE"},
			{Key: "torrent_id", Type: VarString, Desc: "种子编号", Sample: "300101"},
			{Key: "fails", Type: VarInt, Desc: "连续失败次数", Sample: int64(5)},
			{Key: "error", Type: VarString, Desc: "最近一次的原因", Sample: "读不到种子现在的优惠"},
		},
		SampleTitle: "等免费没成，不再等了",
		SampleText:  "「Fake.Movie.2026.2160p.WEB-DL.H.265-FAKE」（hdtime）连续 5 次没成，不再等了。最近一次：读不到种子现在的优惠。",
	},
	{
		Type: EventFreeWatchRound, Name: "等免费这一轮的到期与不再等", Desc: "批量、接口或搜索订阅登记的等免费这一轮里到期了、不再等的，合成一条（手动登记的仍然逐条通知）",
		Vars: []Var{
			{Key: "expired", Type: VarInt, Desc: "到期了几条", Sample: int64(2)},
			{Key: "failed", Type: VarInt, Desc: "不再等几条", Sample: int64(1)},
			{Key: "count", Type: VarInt, Desc: "合计几条", Sample: int64(3)},
			{Key: "items", Type: VarList, Desc: "各条", Item: []Var{
				{Key: "site", Type: VarString, Desc: "站点"},
				{Key: "torrent_title", Type: VarString, Desc: "种子标题"},
				{Key: "torrent_id", Type: VarString, Desc: "种子编号"},
				{Key: "kind", Type: VarString, Desc: "expired（到期了）或 failed（不再等）"},
				{Key: "kind_label", Type: VarString, Desc: "到期了（读到过免费但一直没推成时写明）、不再等"},
				{Key: "error", Type: VarString, Desc: "不再等时最近一次的原因（到期了时为空）"},
			}, Sample: []map[string]any{
				{"site": "hdtime", "torrent_title": "Fake.Movie.2026.2160p.WEB-DL.H.265-FAKE", "torrent_id": "300101", "kind": "expired", "kind_label": "到期了", "error": ""},
				{"site": "hdtime", "torrent_title": "Fake.Show.S01.1080p.WEB-DL-FAKE", "torrent_id": "300102", "kind": "expired", "kind_label": "到期了", "error": ""},
				{"site": "mteam", "torrent_title": "Fake.Docu.2025.1080p.BluRay-FAKE", "torrent_id": "912345", "kind": "failed", "kind_label": "不再等", "error": "读不到种子现在的优惠"},
			}},
			more("省略的条数"),
		},
		SampleTitle: "等免费：这一轮 2 条到期、1 条不再等",
		SampleText:  "这一轮有 3 条批量、接口或搜索订阅登记的等免费不再等了（2 条到期、1 条不再等）。\n·「Fake.Movie.2026.2160p.WEB-DL.H.265-FAKE」（hdtime）到期了\n·「Fake.Show.S01.1080p.WEB-DL-FAKE」（hdtime）到期了\n·「Fake.Docu.2025.1080p.BluRay-FAKE」（mteam）不再等：读不到种子现在的优惠",
	},
	{
		Type: EventTest, Name: "通道测试", Desc: "在通知通道里点了「发送测试」",
		Vars: []Var{
			{Key: "channel", Type: VarString, Desc: "通知通道的名称", Sample: "我的 Telegram"},
		},
		SampleTitle: "pt-tools 测试通知",
		SampleText:  "如果你看到此消息，说明通道配置正常。",
	},
}

var (
	specByType = map[string]*EventSpec{}
	// listVars 是可以 range 的变量名（目录里声明为列表的）
	listVars = map[string]bool{}
	// zeroData 按组放这一组所有事件的全部变量的零值，加上公共变量（通知组还有 Webhook 的变量）
	zeroData = map[string]map[string]any{}
)

func init() {
	for i := range Events {
		spec := &Events[i]
		specByType[spec.Type] = spec
		z := zeroData[spec.Group]
		if z == nil {
			z = map[string]any{}
			zeroData[spec.Group] = z
		}
		for _, v := range spec.Vars {
			if v.Type == VarList {
				listVars[v.Key] = true
			}
			z[v.Key] = zeroOf(v.Type)
		}
	}
	for _, z := range zeroData {
		for _, v := range CommonVars {
			z[v.Key] = zeroOf(v.Type)
		}
	}
	for _, v := range WebhookVars {
		zeroData[GroupNotify][v.Key] = zeroOf(v.Type)
	}
}

func zeroOf(t VarType) any {
	switch t {
	case VarInt:
		return int64(0)
	case VarFloat:
		return float64(0)
	case VarBool:
		return false
	case VarList:
		return []any{}
	}
	return ""
}

// Spec 是事件类型的说明，不认识的类型返回 nil。
func Spec(typ string) *EventSpec { return specByType[typ] }

// IsNotifyEvent 报告这种事件是不是通知（Webhook 只会收到通知）。
func IsNotifyEvent(typ string) bool {
	spec := specByType[typ]
	return spec != nil && spec.Group == GroupNotify
}

// TextKind 是这种事件的正文模板的种类：ChatOps 命令回复与 AI 助手回复的正文可能很长（助手的回答最多分 4 条发），
// 输出上限比通知的正文大。
func TextKind(typ string) tmpl.Kind {
	if spec := specByType[typ]; spec != nil && spec.Group != GroupNotify {
		return tmpl.Reply
	}
	return tmpl.Text
}

// ListVars 是可以 range 的变量名。
func ListVars() map[string]bool { return listVars }

// SampleEvent 是这种事件的示例（按目录里各变量的 Sample），与内置标题、正文的示例：预览与保存前的校验用。
func SampleEvent(typ string) (ev *Event, title, text string) {
	spec := specByType[typ]
	if spec == nil {
		return nil, "", ""
	}
	fields := make(map[string]any, len(spec.Vars))
	for _, v := range spec.Vars {
		if v.Sample != nil {
			fields[v.Key] = v.Sample
		}
	}
	return NewEvent(typ, time.Date(2026, 10, 12, 8, 0, 0, 0, time.Local), fields), spec.SampleTitle, spec.SampleText
}
