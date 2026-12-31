package scheduler

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/sunerpy/pt-tools/models"
	v2 "github.com/sunerpy/pt-tools/site/v2"
	"github.com/sunerpy/pt-tools/thirdpart/downloader"
)

var brushNow = time.Date(2026, 10, 6, 12, 0, 0, 0, time.UTC)

func brushItem(mod func(*v2.TorrentItem)) v2.TorrentItem {
	it := v2.TorrentItem{
		ID: "100", Title: "Some.Movie.2026.1080p.WEB-DL", SizeBytes: 10 * gib,
		Seeders: 3, Leechers: 40, UploadedAt: brushNow.Add(-20 * time.Minute).Unix(),
		DiscountLevel: v2.DiscountFree, DiscountEndTime: brushNow.Add(10 * time.Hour),
	}
	if mod != nil {
		mod(&it)
	}
	return it
}

func TestAdmitBrushItem(t *testing.T) {
	base := models.BrushTask{ExcludeHR: true}
	cases := []struct {
		name   string
		task   func(*models.BrushTask)
		item   func(*v2.TorrentItem)
		siteHR bool
		hr     brushHR
		ok     bool
		reason string
	}{
		{name: "默认只收免费：FREE 通过", ok: true},
		{name: "2XFREE 也算免费", item: func(i *v2.TorrentItem) { i.DiscountLevel = v2.Discount2xFree }, ok: true},
		// M-Team 的搜索忽略 FreeOnly，列表里会混入非免费种：在客户端按优惠类型拦下
		{name: "M-Team 混入的普通种被拦", item: func(i *v2.TorrentItem) { i.DiscountLevel = v2.DiscountNone }, reason: "优惠类型 无优惠 不在允许范围"},
		// #941：勾了「无优惠」才收普通种；没写优惠的种子也按普通种算
		{
			name: "勾了无优惠时收普通种", task: func(t *models.BrushTask) { t.Discounts = "FREE,2XFREE,NONE" },
			item: func(i *v2.TorrentItem) { i.DiscountLevel = v2.DiscountNone; i.DiscountEndTime = time.Time{} }, ok: true,
		},
		{
			name: "勾了无优惠时没写优惠的种子也收", task: func(t *models.BrushTask) { t.Discounts = "NONE" },
			item: func(i *v2.TorrentItem) { i.DiscountLevel = ""; i.DiscountEndTime = time.Time{} }, ok: true,
		},
		// 有的驱动（如 Rousi）对映射成无优惠的促销也给结束时间：普通种没有优惠，不按它拒收
		{
			name: "普通种带着结束时间：不算优惠剩余不足", task: func(t *models.BrushTask) { t.Discounts = "FREE,2XFREE,NONE"; t.MinFreeRemainMin = 60 },
			item: func(i *v2.TorrentItem) {
				i.DiscountLevel = v2.DiscountNone
				i.DiscountEndTime = brushNow.Add(30 * time.Minute)
			}, ok: true,
		},
		{
			name: "普通种带着过去的结束时间：不算优惠已到期", task: func(t *models.BrushTask) { t.Discounts = "NONE" },
			item: func(i *v2.TorrentItem) { i.DiscountLevel = ""; i.DiscountEndTime = brushNow.Add(-time.Hour) }, ok: true,
		},
		{name: "空值仍只收免费：没写优惠的种子被拦", item: func(i *v2.TorrentItem) { i.DiscountLevel = "" }, reason: "优惠类型 无优惠 不在允许范围"},
		{name: "M-Team 混入的 50% 被拦", item: func(i *v2.TorrentItem) { i.DiscountLevel = v2.DiscountPercent50 }, reason: "不在允许范围"},
		{
			name: "配置了 50% 时放行", task: func(t *models.BrushTask) { t.Discounts = "FREE, percent_50" },
			item: func(i *v2.TorrentItem) { i.DiscountLevel = v2.DiscountPercent50 }, ok: true,
		},
		{name: "优惠已到期", item: func(i *v2.TorrentItem) { i.DiscountEndTime = brushNow.Add(-time.Minute) }, reason: "优惠已到期"},
		// 没有结束时间不等于长期免费：只收免费的任务不收；也收非免费优惠的任务不要求免费，剩余时间限制管不到它
		{name: "免费但没有结束时间：只收免费的任务不收", task: func(t *models.BrushTask) { t.MinFreeRemainMin = 600 }, item: func(i *v2.TorrentItem) { i.DiscountEndTime = time.Time{} }, reason: "免费结束时间未知"},
		{name: "免费但没有结束时间：也收半价的任务不受剩余时间限制", task: func(t *models.BrushTask) { t.MinFreeRemainMin = 600; t.Discounts = "FREE,PERCENT_50" }, item: func(i *v2.TorrentItem) { i.DiscountEndTime = time.Time{} }, ok: true},
		{name: "只收免费：驱动给出结束时间解析失败", item: func(i *v2.TorrentItem) { i.DiscountEndTime = time.Time{}; i.DiscountValidity = v2.FreeUnknown }, reason: "免费结束时间未知"},
		{name: "免费剩余不足", task: func(t *models.BrushTask) { t.MinFreeRemainMin = 11 * 60 }, reason: "优惠剩余不足 660 分钟"},
		{name: "体积下限", task: func(t *models.BrushTask) { t.MinSizeGB = 20 }, reason: "小于 20.00 GB"},
		{name: "体积上限", task: func(t *models.BrushTask) { t.MaxSizeGB = 5 }, reason: "大于 5.00 GB"},
		{name: "设了体积限制但体积未知", task: func(t *models.BrushTask) { t.MaxSizeGB = 50 }, item: func(i *v2.TorrentItem) { i.SizeBytes = 0 }, reason: "体积未知"},
		{name: "做种人数上限", task: func(t *models.BrushTask) { t.MaxSeeders = 2 }, reason: "做种 3 人多于 2"},
		{name: "下载人数下限", task: func(t *models.BrushTask) { t.MinLeechers = 50 }, reason: "下载 40 人少于 50"},
		{name: "发布时长上限", task: func(t *models.BrushTask) { t.MaxPublishAgeMin = 10 }, reason: "超过 10 分钟"},
		{name: "设了发布时长但时间未知", task: func(t *models.BrushTask) { t.MaxPublishAgeMin = 60 }, item: func(i *v2.TorrentItem) { i.UploadedAt = 0 }, reason: "发布时间未知"},
		{name: "种子带 H&R", item: func(i *v2.TorrentItem) { i.HasHR = true }, reason: "有 H&R"},
		// M-Team 列表不填 HasHR：站点级开启 H&R 时整站视为 H&R，与 RSS 路径同一规则
		{name: "HasHR 为空但站点级 H&R", siteHR: true, reason: "有 H&R"},
		{name: "不排除 H&R 时放行", task: func(t *models.BrushTask) { t.ExcludeHR = false }, siteHR: true, hr: brushHR{SeedTimeH: 20}, ok: true},
		// 要求时长算不出来（站点开了 H&R 却没有时长规则）：删种规则判断不了什么时候能删，宁可不收
		{name: "不排除 H&R 但要求时长未知：不收", task: func(t *models.BrushTask) { t.ExcludeHR = false }, siteHR: true, reason: "H&R 要求的做种时长未知"},
		// #542：站点设置里填了「H&R 上传量达标」时，时长未知的 H&R 种子按上传量判断什么时候能删，体积要已知
		{name: "时长未知但填了上传量达标、体积已知：收", task: func(t *models.BrushTask) { t.ExcludeHR = false }, siteHR: true, hr: brushHR{UploadRatio: 0.9}, ok: true},
		{
			name: "时长未知、填了上传量达标但体积未知：不收", task: func(t *models.BrushTask) { t.ExcludeHR = false }, siteHR: true, hr: brushHR{UploadRatio: 0.9},
			item: func(i *v2.TorrentItem) { i.SizeBytes = 0 }, reason: "H&R 做种时长未知，体积也未知，没法按上传量判断",
		},
		{name: "排除 H&R 时填了上传量达标也不收", siteHR: true, hr: brushHR{SeedTimeH: 72, UploadRatio: 0.9}, reason: "有 H&R"},
		{name: "包含词命中副标题（大小写不敏感）", task: func(t *models.BrushTask) { t.IncludeKeywords = "国语\nREMUX" }, item: func(i *v2.TorrentItem) { i.Subtitle = "国语中字" }, ok: true},
		{name: "包含词都不命中", task: func(t *models.BrushTask) { t.IncludeKeywords = "remux, 2160p" }, reason: "标题不含任何包含词"},
		{name: "排除词命中", task: func(t *models.BrushTask) { t.ExcludeKeywords = "web-dl" }, reason: "标题含排除词 web-dl"},
		{name: "没有种子 ID", item: func(i *v2.TorrentItem) { i.ID = "" }, reason: "没有种子 ID"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			task := base
			if tc.task != nil {
				tc.task(&task)
			}
			ok, reason := admitBrushItem(task, brushItem(tc.item), tc.siteHR, tc.hr, brushNow)
			assert.Equal(t, tc.ok, ok, reason)
			if !tc.ok {
				assert.Contains(t, reason, tc.reason)
			}
		})
	}
}

func TestSortBrushCandidates(t *testing.T) {
	items := []v2.TorrentItem{
		{ID: "a", Leechers: 5, Seeders: 1},
		{ID: "b", Leechers: 50, Seeders: 9},
		{ID: "c", Leechers: 50, Seeders: 2, UploadedAt: 1},
		{ID: "d", Leechers: 50, Seeders: 2, UploadedAt: 9},
	}
	sortBrushCandidates(items)
	got := []string{}
	for _, it := range items {
		got = append(got, it.ID)
	}
	assert.Equal(t, []string{"d", "c", "b", "a"}, got)
}

func TestBrushRemoval(t *testing.T) {
	freeEnd := brushNow.Add(5 * time.Minute)
	later := brushNow.Add(5 * time.Hour)
	idle := brushNow.Add(-7 * time.Hour)
	task := models.BrushTask{IntervalMin: 10, RemoveFreeExpiredIncomplete: true}
	cases := []struct {
		name    string
		task    func(*models.BrushTask)
		bt      models.BrushTorrent
		tor     downloader.Torrent
		samples []models.BrushTorrentSample
		hrRatio float64
		remove  bool
		reason  string
	}{
		{name: "免费在下一轮之前到期且没下完：删", bt: models.BrushTorrent{FreeEndAt: &freeEnd}, tor: downloader.Torrent{Progress: 0.4}, remove: true, reason: "免费即将到期"},
		{name: "免费还早：不删", bt: models.BrushTorrent{FreeEndAt: &later}, tor: downloader.Torrent{Progress: 0.4}},
		{name: "下完了就不按免费到期删", bt: models.BrushTorrent{FreeEndAt: &freeEnd}, tor: downloader.Torrent{Progress: 1}},
		{name: "关掉免费到期规则", task: func(t *models.BrushTask) { t.RemoveFreeExpiredIncomplete = false }, bt: models.BrushTorrent{FreeEndAt: &freeEnd}, tor: downloader.Torrent{Progress: 0.4}},
		{
			name: "H&R 未满做种时长：免费到期也不删", bt: models.BrushTorrent{FreeEndAt: &freeEnd, HasHR: true, HRSeedTimeH: 72},
			tor: downloader.Torrent{Progress: 0.4},
		},
		{
			name: "H&R 满了做种时长之后照常按规则删", task: func(t *models.BrushTask) { t.RemoveRatio = 1 },
			bt: models.BrushTorrent{HasHR: true, HRSeedTimeH: 1}, tor: downloader.Torrent{Progress: 1, SeedingTime: 7200, Ratio: 1.5}, remove: true, reason: "分享率 1.50，达到 1.00",
		},
		{name: "做种时长", task: func(t *models.BrushTask) { t.RemoveSeedTimeH = 2 }, tor: downloader.Torrent{Progress: 1, SeedingTime: 7300}, remove: true, reason: "做种 2.0 小时，达到 2.0 小时"},
		{name: "做种时长没到", task: func(t *models.BrushTask) { t.RemoveSeedTimeH = 2 }, tor: downloader.Torrent{Progress: 1, SeedingTime: 3600}},
		{name: "分享率", task: func(t *models.BrushTask) { t.RemoveRatio = 3 }, tor: downloader.Torrent{Progress: 1, Ratio: 3.2}, remove: true, reason: "分享率 3.20"},
		{
			name: "最近 30 分钟平均上传太慢", task: func(t *models.BrushTask) { t.RemoveLowSpeedKBs = 100; t.RemoveLowSpeedWindowMin = 30 },
			tor:     downloader.Torrent{Progress: 1, SeedingTime: 3600, TotalUploaded: 1024 * 1024 * 60},
			samples: lySamples(1024 * 1024 * 50),
			remove:  true, reason: "最近 30 分钟平均上传",
		},
		{
			// 速度往下取到一位小数：0.96 不写成「1.0 KB/s，低于 1.0 KB/s」
			name: "删除原因里的速度往下取整", task: func(t *models.BrushTask) { t.RemoveLowSpeedKBs = 1; t.RemoveLowSpeedWindowMin = 30 },
			tor:     downloader.Torrent{Progress: 1, SeedingTime: 3600, TotalUploaded: 1828454},
			samples: lySamples(0),
			remove:  true, reason: "最近 30 分钟平均上传 0.9 KB/s，低于 1.0 KB/s",
		},
		{
			// 排队、暂停时上传不涨：这段时间算进平均会把刚开始传的种子删掉（#967 评审）
			name: "窗口里有一次采样时在排队：不判", task: func(t *models.BrushTask) { t.RemoveLowSpeedKBs = 100; t.RemoveLowSpeedWindowMin = 30 },
			tor: downloader.Torrent{Progress: 1, SeedingTime: 3600, TotalUploaded: 1024 * 1024 * 60},
			samples: func() []models.BrushTorrentSample {
				out := lySamples(1024 * 1024 * 50)
				out[2].Active = activePtr(false)
				return out
			}(),
		},
		{
			name: "升级前的采样不知道在不在传：不判", task: func(t *models.BrushTask) { t.RemoveLowSpeedKBs = 100; t.RemoveLowSpeedWindowMin = 30 },
			tor: downloader.Torrent{Progress: 1, SeedingTime: 3600, TotalUploaded: 1024 * 1024 * 60},
			samples: func() []models.BrushTorrentSample {
				out := lySamples(1024 * 1024 * 50)
				out[0].Active = nil
				return out
			}(),
		},
		{
			// 下载器连不上的那段没有采样：按整段算平均会偏低
			name: "中间隔了很久没采到：不判", task: func(t *models.BrushTask) { t.RemoveLowSpeedKBs = 100; t.RemoveLowSpeedWindowMin = 30 },
			tor: downloader.Torrent{Progress: 1, SeedingTime: 3 * 3600, TotalUploaded: 1024 * 1024 * 60},
			samples: []models.BrushTorrentSample{
				{At: brushNow.Add(-3 * time.Hour), Uploaded: 1024 * 1024 * 50, Active: activePtr(true)},
				{At: brushNow.Add(-1 * time.Minute), Uploaded: 1024 * 1024 * 59, Active: activePtr(true)},
			},
		},
		{
			name: "最后一次采样离现在太久：不判", task: func(t *models.BrushTask) { t.RemoveLowSpeedKBs = 100; t.RemoveLowSpeedWindowMin = 30 },
			tor: downloader.Torrent{Progress: 1, SeedingTime: 3 * 3600, TotalUploaded: 1024 * 1024 * 60},
			samples: func() []models.BrushTorrentSample {
				out := lySamples(1024 * 1024 * 50)
				for i := range out {
					out[i].At = out[i].At.Add(-30 * time.Minute)
				}
				return out
			}(),
		},
		{
			// 下载器非正常退出后计数退回上次保存的值，又涨回起点以上：退掉的那段会被当成没上传
			// 实际约 2 MiB/s；只拿起点和现在比是 (1080-600) MiB / 31 分钟 ≈ 264 KB/s，低于 300 就会被误删
			name: "窗口中间累计上传退回去：不判", task: func(t *models.BrushTask) { t.RemoveLowSpeedKBs = 300; t.RemoveLowSpeedWindowMin = 30 },
			tor: downloader.Torrent{Progress: 1, SeedingTime: 3600, TotalUploaded: 1024 * 1024 * 1080},
			samples: func() []models.BrushTorrentSample {
				out := lySamples(1024 * 1024 * 600)
				out[1].Uploaded = 1024 * 1024 * 1800
				out[2].Uploaded = 1024 * 1024 * 3000
				out[3].Uploaded = 1024 * 1024 * 480
				return out
			}(),
		},
		{
			name: "上传够快", task: func(t *models.BrushTask) { t.RemoveLowSpeedKBs = 100; t.RemoveLowSpeedWindowMin = 30 },
			tor:     downloader.Torrent{Progress: 1, SeedingTime: 3600, TotalUploaded: 1024 * 1024 * 500},
			samples: lySamples(0),
		},
		{
			name: "采样还没覆盖整个窗口：不判", task: func(t *models.BrushTask) { t.RemoveLowSpeedKBs = 100; t.RemoveLowSpeedWindowMin = 30 },
			tor:     downloader.Torrent{Progress: 1, SeedingTime: 3600, TotalUploaded: 1},
			samples: []models.BrushTorrentSample{{At: brushNow.Add(-10 * time.Minute)}},
		},
		{
			name: "刚下完、做种时长不足一个窗口：不判", task: func(t *models.BrushTask) { t.RemoveLowSpeedKBs = 100; t.RemoveLowSpeedWindowMin = 30 },
			tor:     downloader.Torrent{Progress: 1, SeedingTime: 600, TotalUploaded: 1},
			samples: []models.BrushTorrentSample{{At: brushNow.Add(-40 * time.Minute)}},
		},
		{
			name: "还在下载：低速规则不管", task: func(t *models.BrushTask) { t.RemoveLowSpeedKBs = 100; t.RemoveLowSpeedWindowMin = 30 },
			tor:     downloader.Torrent{Progress: 0.5, SeedingTime: 0, TotalUploaded: 1},
			samples: []models.BrushTorrentSample{{At: brushNow.Add(-40 * time.Minute)}},
		},
		{name: "长时间没有活动", task: func(t *models.BrushTask) { t.RemoveInactiveH = 6 }, bt: models.BrushTorrent{LastActivityAt: &idle}, tor: downloader.Torrent{Progress: 1}, remove: true, reason: "已 7.0 小时没有上传或下载"},
		{name: "没开任何规则：不删", tor: downloader.Torrent{Progress: 1, Ratio: 99, SeedingTime: 1 << 30}},
		{
			name: "H&R 要求时长未知（0）：一律不删", task: func(t *models.BrushTask) { t.RemoveRatio = 1 },
			bt: models.BrushTorrent{HasHR: true}, tor: downloader.Torrent{Progress: 1, Ratio: 5, SeedingTime: 1 << 30},
		},
		// #542：站点设置里填了「H&R 上传量达标」：下完、上传达到体积的这么多倍也算 H&R 做满，照常按删除条件判
		{
			name: "H&R 时长没满、下完以后上传够了：照常按规则删", task: func(t *models.BrushTask) { t.RemoveRatio = 1 },
			bt:  models.BrushTorrent{HasHR: true, HRSeedTimeH: 72, SizeBytes: 10 * gib},
			tor: downloader.Torrent{Progress: 1, SeedingTime: 3600, Ratio: 1.5, TotalUploaded: 15 * gib}, hrRatio: 0.9,
			remove: true, reason: "分享率 1.50",
		},
		{
			name: "H&R 上传够了但没下完：免费到期也不删", bt: models.BrushTorrent{FreeEndAt: &freeEnd, HasHR: true, HRSeedTimeH: 72, SizeBytes: 10 * gib},
			tor: downloader.Torrent{Progress: 0.4, TotalUploaded: 20 * gib}, hrRatio: 0.9,
		},
		{
			name: "H&R 时长未知、上传够了：照常按规则删", task: func(t *models.BrushTask) { t.RemoveRatio = 1 },
			bt: models.BrushTorrent{HasHR: true, SizeBytes: 10 * gib}, tor: downloader.Torrent{Progress: 1, Ratio: 1.5, TotalUploaded: 15 * gib}, hrRatio: 0.9,
			remove: true, reason: "分享率 1.50",
		},
		{
			name: "H&R 时长未知、上传不够：不删", task: func(t *models.BrushTask) { t.RemoveSeedTimeH = 1 },
			bt: models.BrushTorrent{HasHR: true, SizeBytes: 10 * gib}, tor: downloader.Torrent{Progress: 1, SeedingTime: 1 << 30, TotalUploaded: 5 * gib}, hrRatio: 0.9,
		},
		{
			name: "H&R 记录里没有体积：按下载器给的体积算", task: func(t *models.BrushTask) { t.RemoveRatio = 1 },
			bt: models.BrushTorrent{HasHR: true}, tor: downloader.Torrent{Progress: 1, Ratio: 1.5, TotalSize: 10 * gib, TotalUploaded: 15 * gib}, hrRatio: 0.9,
			remove: true, reason: "分享率 1.50",
		},
		{
			name: "没填上传量达标：上传再多也要做满时长", task: func(t *models.BrushTask) { t.RemoveRatio = 1 },
			bt: models.BrushTorrent{HasHR: true, HRSeedTimeH: 72, SizeBytes: 10 * gib}, tor: downloader.Torrent{Progress: 1, Ratio: 5, SeedingTime: 3600, TotalUploaded: 50 * gib},
		},
		{
			name: "累计上传比窗口起点小（计数清零）：这一轮不按低速删", task: func(t *models.BrushTask) { t.RemoveLowSpeedKBs = 100; t.RemoveLowSpeedWindowMin = 30 },
			tor:     downloader.Torrent{Progress: 1, SeedingTime: 3600, TotalUploaded: 10},
			samples: lySamples(1 << 30),
		},
		{
			name: "进度 100% 但还在校验：不当成已完成，免费到期照样删", bt: models.BrushTorrent{FreeEndAt: &freeEnd},
			tor: downloader.Torrent{Progress: 1, State: downloader.TorrentChecking}, remove: true, reason: "免费即将到期",
		},
		{
			name: "进度 100% 但出错（文件丢失）：做种时长规则不判", task: func(t *models.BrushTask) { t.RemoveSeedTimeH = 1 },
			tor: downloader.Torrent{Progress: 1, State: downloader.TorrentError, SeedingTime: 7200},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			tk := task
			if tc.task != nil {
				tc.task(&tk)
			}
			remove, reason := brushRemoval(tk, tc.bt, tc.tor, tc.samples, tc.hrRatio, false, brushNow)
			assert.Equal(t, tc.remove, remove, reason)
			if tc.remove {
				assert.Contains(t, reason, tc.reason)
			}
		})
	}
}

// 「没有活动」先看下载器记的最后一次上传或下载的时间（qB 的 last_activity、Transmission 的 activityDate，
// 与自动删种的「不活跃」同一个来源）；下载器没给（0）时，退回刷流自己采样记下的最后活动时间。
func TestBrushRemoval_InactiveUsesDownloaderLastActivity(t *testing.T) {
	task := models.BrushTask{IntervalMin: 10, RemoveInactiveH: 6}
	sampledLongAgo := brushNow.Add(-7 * time.Hour)
	sampledJustNow := brushNow.Add(-10 * time.Minute)
	cases := []struct {
		name   string
		bt     models.BrushTorrent
		last   int64
		remove bool
	}{
		{name: "下载器记的 7 小时前：删，采样刚记过活动也不算", bt: models.BrushTorrent{LastActivityAt: &sampledJustNow}, last: brushNow.Add(-7 * time.Hour).Unix(), remove: true},
		{name: "下载器记的 1 小时前：不删，采样 7 小时没涨也不算", bt: models.BrushTorrent{LastActivityAt: &sampledLongAgo}, last: brushNow.Add(-time.Hour).Unix()},
		{name: "还没采样过、下载器记的 7 小时前：删", last: brushNow.Add(-7 * time.Hour).Unix(), remove: true},
		{name: "下载器没给：按采样，7 小时没涨就删", bt: models.BrushTorrent{LastActivityAt: &sampledLongAgo}, remove: true},
		{name: "下载器没给：按采样，刚有活动不删", bt: models.BrushTorrent{LastActivityAt: &sampledJustNow}},
		{name: "两边都不知道：不删", bt: models.BrushTorrent{}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			remove, reason := brushRemoval(task, tc.bt, downloader.Torrent{Progress: 1, LastActivity: tc.last}, nil, 0, false, brushNow)
			assert.Equal(t, tc.remove, remove, reason)
			if tc.remove {
				assert.Equal(t, "已 7.0 小时没有上传或下载", reason, "文案不变")
			}
		})
	}
}

func TestBrushCompleted(t *testing.T) {
	assert.True(t, brushCompleted(downloader.Torrent{Progress: 1, State: downloader.TorrentSeeding}))
	assert.True(t, brushCompleted(downloader.Torrent{Progress: 1, State: downloader.TorrentPaused}), "暂停的已完成种子算完成")
	assert.False(t, brushCompleted(downloader.Torrent{Progress: 1, State: downloader.TorrentChecking}))
	assert.False(t, brushCompleted(downloader.Torrent{Progress: 1, State: downloader.TorrentError}))
	assert.False(t, brushCompleted(downloader.Torrent{Progress: 0.99, State: downloader.TorrentSeeding}))
}

func TestHasTag(t *testing.T) {
	assert.True(t, hasTag(downloader.Torrent{Tags: "hdsky, PT-Brush-3"}, "pt-brush-3"))
	assert.True(t, hasTag(downloader.Torrent{Label: "pt-brush-3"}, "pt-brush-3"))
	assert.False(t, hasTag(downloader.Torrent{Tags: "pt-brush-30"}, "pt-brush-3"), "不能前缀匹配")
}

// #941：允许集合里有「无优惠」时推送不要求免费；空值和只勾免费类型时要求免费。
func TestBrushRequiresFreeWithNone(t *testing.T) {
	assert.True(t, brushRequiresFree(models.BrushTask{}), "空值只收免费")
	assert.True(t, brushRequiresFree(models.BrushTask{Discounts: "FREE,2XFREE"}))
	assert.False(t, brushRequiresFree(models.BrushTask{Discounts: "FREE,2XFREE,NONE"}))
	assert.False(t, brushRequiresFree(models.BrushTask{Discounts: "NONE"}))
}
