package freewatch

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	ptinternal "github.com/sunerpy/pt-tools/internal"
	"github.com/sunerpy/pt-tools/models"
	v2 "github.com/sunerpy/pt-tools/site/v2"
	"github.com/sunerpy/pt-tools/thirdpart/downloader"
)

func intp(v int) *int { return &v }

// 设置（#935 P2）：没有改过时是默认值；越界回 ErrInvalid；只改带了的项；新建、批量登记、改到期都按设置判断；
// 最长天数小于 7 时默认天数用它。
func TestSettings(t *testing.T) {
	e := newEnv(t)
	assert.Equal(t, Settings{MaxWatching: 200, MaxDays: 30, DefaultWaitDays: 7, SiteHourlyRequests: 120, RecheckMinutes: 30}, e.svc.Settings(e.ctx))
	assert.Equal(t, 7, e.svc.Settings(e.ctx).DefaultDays())

	bad := map[string]SettingsUpdate{
		"在等 0 条":       {MaxWatching: intp(0)},
		"在等 2001 条":    {MaxWatching: intp(2001)},
		"等 366 天":      {MaxDays: intp(366)},
		"默认 0 天":       {DefaultDays: intp(0)},
		"默认比最长天数长":     {DefaultDays: intp(31)},
		"一起改、默认比最长天数长": {MaxDays: intp(10), DefaultDays: intp(11)},
		"每小时 9 次":      {SiteHourlyRequests: intp(9)},
		"每小时 601 次":    {SiteHourlyRequests: intp(601)},
		"复查 9 分钟":      {RecheckMinutes: intp(9)},
		"复查 1441 分钟":   {RecheckMinutes: intp(1441)},
	}
	for name, up := range bad {
		_, err := e.svc.SaveSettings(e.ctx, up)
		assert.ErrorIs(t, err, ErrInvalid, name)
	}
	st, err := e.svc.SaveSettings(e.ctx, SettingsUpdate{MaxWatching: intp(2)})
	require.NoError(t, err)
	assert.Equal(t, Settings{MaxWatching: 2, MaxDays: 30, DefaultWaitDays: 7, SiteHourlyRequests: 120, RecheckMinutes: 30}, st)
	st, err = e.svc.SaveSettings(e.ctx, SettingsUpdate{MaxDays: intp(5), RecheckMinutes: intp(60)})
	require.NoError(t, err)
	assert.Equal(t, Settings{MaxWatching: 2, MaxDays: 5, DefaultWaitDays: 5, SiteHourlyRequests: 120, RecheckMinutes: 60}, st, "没带的项保留")
	assert.Equal(t, st, e.svc.Settings(e.ctx))
	assert.Equal(t, 5, st.DefaultDays(), "最长天数小于 7 时默认用它")

	// 新建：默认 5 天、6 天越界、满 2 条以后不能再登记
	w := e.create("1", nil)
	sameInstant(t, e.Now().Add(5*24*time.Hour), w.ExpiresAt)
	_, err = e.svc.Create(e.ctx, CreateInput{Site: "hdtime", TorrentID: "x", DownloaderID: e.dlID, Days: 6})
	assert.ErrorIs(t, err, ErrInvalid)
	e.create("2", nil)
	_, err = e.svc.Create(e.ctx, CreateInput{Site: "hdtime", TorrentID: "3", DownloaderID: e.dlID})
	assert.ErrorIs(t, err, ErrInvalid, "在等的满了")
	// 批量登记同样按设置
	res, err := e.svc.CreateBatch(e.ctx, BatchInput{BatchTarget: BatchTarget{DownloaderID: e.dlID}, Items: items("4")})
	require.NoError(t, err)
	assert.Equal(t, SkipLimit, res.Items[0].Reason)
	assert.Equal(t, 2, res.Limit)
	_, err = e.svc.CreateBatch(e.ctx, BatchInput{BatchTarget: BatchTarget{DownloaderID: e.dlID, Days: 6}, Items: items("5")})
	assert.ErrorIs(t, err, ErrInvalid)
	// 改到期：最多 5 天以后
	_, err = e.svc.SetExpiry(e.ctx, w.ID, e.Now().Add(6*24*time.Hour))
	assert.ErrorIs(t, err, ErrInvalid)
	_, err = e.svc.SetExpiry(e.ctx, w.ID, e.Now().Add(4*24*time.Hour))
	require.NoError(t, err)

	// 每轮每站的切片：上限按 5 分钟一轮摊开，向上取整
	assert.Equal(t, 10, Settings{SiteHourlyRequests: 120}.RoundSlice(5*time.Minute))
	assert.Equal(t, 2, Settings{SiteHourlyRequests: 24}.RoundSlice(5*time.Minute))
	assert.Equal(t, 1, Settings{SiteHourlyRequests: 10}.RoundSlice(5*time.Minute))
	assert.Equal(t, 10, Settings{SiteHourlyRequests: 120}.RoundSlice(0), "没设间隔按 5 分钟")
}

// 默认等待天数与最长一年（馒头这类站点的站免一个月不一定能凑够）：登记时不填天数用设置里的默认天数，单条、批量一样；
// 最长天数可以改到 365 天，改到期时间也按它；只把最长天数改小时默认天数跟着变小（存下来，再改大不恢复）；以前的设置
// 没有这一项时按 7 天。
func TestDefaultWaitDays(t *testing.T) {
	e := newEnv(t)
	st, err := e.svc.SaveSettings(e.ctx, SettingsUpdate{MaxDays: intp(365), DefaultDays: intp(45)})
	require.NoError(t, err)
	assert.Equal(t, 45, st.DefaultWaitDays)
	assert.Equal(t, 45, e.svc.Settings(e.ctx).DefaultDays())
	w := e.create("1", nil)
	sameInstant(t, e.Now().Add(45*24*time.Hour), w.ExpiresAt, "不填天数按默认天数")
	res, err := e.svc.CreateBatch(e.ctx, BatchInput{BatchTarget: BatchTarget{DownloaderID: e.dlID}, Items: items("2")})
	require.NoError(t, err)
	require.Equal(t, 1, res.Created)
	var b models.FreeWatch
	require.NoError(t, e.db.Where("torrent_id = ?", "2").First(&b).Error)
	sameInstant(t, e.Now().Add(45*24*time.Hour), b.ExpiresAt, "批量同样")
	long := e.create("3", func(in *CreateInput) { in.Days = 365 })
	sameInstant(t, e.Now().Add(365*24*time.Hour), long.ExpiresAt)
	_, err = e.svc.SetExpiry(e.ctx, w.ID, e.Now().Add(300*24*time.Hour))
	require.NoError(t, err, "改到期也按最长天数")
	_, err = e.svc.Create(e.ctx, CreateInput{Site: "hdtime", TorrentID: "4", DownloaderID: e.dlID, Days: 366})
	assert.ErrorIs(t, err, ErrInvalid)

	st, err = e.svc.SaveSettings(e.ctx, SettingsUpdate{MaxDays: intp(20)})
	require.NoError(t, err)
	assert.Equal(t, 20, st.DefaultWaitDays, "最长天数改小，默认天数跟着变小")
	var row models.FreeWatchSetting
	require.NoError(t, e.db.First(&row, 1).Error)
	assert.Equal(t, 20, row.DefaultDays, "存下来")
	st, err = e.svc.SaveSettings(e.ctx, SettingsUpdate{MaxDays: intp(60)})
	require.NoError(t, err)
	assert.Equal(t, 20, st.DefaultWaitDays, "再改大不恢复")

	// 以前的设置没有默认天数：按 7 天；最长天数比 7 小时按最长天数
	require.NoError(t, e.db.Model(&models.FreeWatchSetting{}).Where("id = 1").Updates(map[string]any{"default_days": 0, "max_days": 30}).Error)
	assert.Equal(t, 7, e.svc.Settings(e.ctx).DefaultWaitDays)
	require.NoError(t, e.db.Model(&models.FreeWatchSetting{}).Where("id = 1").Update("max_days", 3).Error)
	assert.Equal(t, 3, e.svc.Settings(e.ctx).DefaultWaitDays)
}

// 重启以后接着等（等免费的记录都在数据库里）：新建的服务照常检查，到期时间不变，到点才到期。
func TestWaitSurvivesRestart(t *testing.T) {
	e := newEnv(t)
	_, err := e.svc.SaveSettings(e.ctx, SettingsUpdate{MaxDays: intp(365)})
	require.NoError(t, err)
	w := e.create("1", func(in *CreateInput) { in.Days = 200 })
	e.setSnap("1", v2.DiscountNone, v2.FreeNotFree, 0)
	e.svc.RunOnce(e.ctx)
	require.Equal(t, 1, e.reads)

	restarted := New(e.svc.cfg)
	e.advance(31 * time.Minute)
	restarted.RunOnce(e.ctx)
	assert.Equal(t, 2, e.reads, "重启以后照常检查")
	got := e.row(w.ID)
	assert.Equal(t, models.FreeWatchWatching, got.Status)
	sameInstant(t, w.ExpiresAt, got.ExpiresAt, "到期时间不变")

	e.advance(200 * 24 * time.Hour)
	restarted.RunOnce(e.ctx)
	assert.Equal(t, models.FreeWatchExpired, e.row(w.ID).Status)
}

// seed 建 n 条在等、马上到点的记录（站点 site，编号前缀 prefix）。
func (e *env) seed(site, prefix string, n int, mod func(i int, w *models.FreeWatch)) []models.FreeWatch {
	e.t.Helper()
	now := e.Now()
	rows := make([]models.FreeWatch, n)
	for i := range rows {
		rows[i] = models.FreeWatch{
			SiteName: site, TorrentID: fmt.Sprintf("%s%d", prefix, i), Title: fmt.Sprintf("%s-%d", prefix, i), DownloaderID: e.dlID,
			Status: models.FreeWatchWatching, NextCheckAt: &now, ExpiresAt: now.Add(7 * 24 * time.Hour), Source: SourceBatch,
			CreatedAt: now, UpdatedAt: now,
		}
		if mod != nil {
			mod(i, &rows[i])
		}
	}
	require.NoError(e.t, e.db.CreateInBatches(rows, 100).Error)
	return rows
}

// 每站每小时上限（#935 P2）：上限 24 时每轮每站读 2 个；这一整点用完以后 Trigger 的轮不再读；重启（新建服务）以后照样
// 记得这一小时用了多少；下种子计数、不受限制；下一小时恢复；48 小时以前的用量被删掉。
func TestRoundHourlyLimit(t *testing.T) {
	e := newEnv(t)
	_, err := e.svc.SaveSettings(e.ctx, SettingsUpdate{SiteHourlyRequests: intp(24)})
	require.NoError(t, err)
	e.seed("hdtime", "h", 30, nil)
	e.seed("mteam", "m", 3, nil)
	e.setSnap("h0", v2.DiscountFree, v2.FreeUntil, 24*time.Hour)
	assert.Equal(t, 4, e.svc.RunOnce(e.ctx), "每站 2 个")
	assert.Len(t, e.pushes, 1, "免费的推了，下种子不花配额")

	var u models.FreeWatchUsage
	hour := e.Now().Truncate(time.Hour).Unix()
	require.NoError(t, e.db.Where("site_name = ? AND hour = ?", "hdtime", hour).First(&u).Error)
	assert.Equal(t, [2]int{2, 1}, [2]int{u.Reads, u.Downloads})

	// 同一小时里再跑 11 轮：hdtime 一共只能读 24 个
	for range 11 {
		e.advance(time.Minute)
		require.NoError(t, e.db.Model(&models.FreeWatch{}).Where("status = ?", models.FreeWatchWatching).Update("next_check_at", e.Now()).Error)
		e.svc.RunOnce(e.ctx)
	}
	require.NoError(t, e.db.Where("site_name = ? AND hour = ?", "hdtime", hour).First(&u).Error)
	assert.Equal(t, 24, u.Reads)
	before := e.reads
	// 重启：新建一个服务，用量还在
	svc2 := New(e.svc.cfg)
	require.NoError(t, e.db.Model(&models.FreeWatch{}).Where("status = ?", models.FreeWatchWatching).Update("next_check_at", e.Now()).Error)
	svc2.RunOnce(e.ctx)
	assert.Equal(t, before, e.reads, "hdtime 这一小时的额度用完了；mteam 的 3 条连续读不到，都不再等了")

	// 下一小时恢复；48 小时以前的用量删掉
	require.NoError(t, e.db.Create(&models.FreeWatchUsage{SiteName: "old", Hour: hour - 49*3600, Reads: 1}).Error)
	e.advance(time.Hour)
	require.NoError(t, e.db.Model(&models.FreeWatch{}).Where("status = ?", models.FreeWatchWatching).Update("next_check_at", e.Now()).Error)
	assert.Equal(t, 2, e.svc.RunOnce(e.ctx), "hdtime 又能读 2 个")
	var n int64
	require.NoError(t, e.db.Model(&models.FreeWatchUsage{}).Where("site_name = ?", "old").Count(&n).Error)
	assert.Zero(t, n)
}

// 站点之间轮流读；站点里先读搜索结果看到免费的，再读 24 小时内到期的（到期早的先），其余按下次检查时间。
func TestRoundOrderAndInterleave(t *testing.T) {
	e := newEnv(t)
	now := e.Now()
	e.seed("hdtime", "h", 3, func(i int, w *models.FreeWatch) {
		at := now.Add(-time.Duration(3-i) * time.Minute) // h0 最早到点
		w.NextCheckAt = &at
	})
	e.seed("mteam", "m", 2, nil)
	e.seed("ptsite", "p", 1, nil)
	e.sites["ptsite"] = &fakeSite{detail: true}
	e.svc.RunOnce(e.ctx)
	assert.Equal(t, []string{"hdtime/h0", "mteam/m0", "ptsite/p0", "hdtime/h1", "mteam/m1", "hdtime/h2"}, e.order)

	e2 := newEnv(t)
	now = e2.Now()
	hint := now.Add(-time.Minute)
	e2.seed("hdtime", "o", 4, func(i int, w *models.FreeWatch) {
		switch i {
		case 1: // 两天后到期
			w.ExpiresAt = now.Add(48 * time.Hour)
		case 2: // 20 小时后到期
			w.ExpiresAt = now.Add(20 * time.Hour)
		case 3: // 搜索结果看到免费了，比上次检查晚
			last := now.Add(-time.Hour)
			w.FreeHintAt, w.LastCheckAt = &hint, &last
		}
	})
	e2.seed("hdtime", "s", 1, func(_ int, w *models.FreeWatch) { w.ExpiresAt = now.Add(2 * time.Hour) })
	e2.svc.RunOnce(e2.ctx)
	assert.Equal(t, []string{"hdtime/o3", "hdtime/s0", "hdtime/o2", "hdtime/o0", "hdtime/o1"}, e2.order)
}

// 复查间隔加抖动：下次检查在间隔的 80%–120% 之间。
func TestRecheckJitterBounds(t *testing.T) {
	for _, c := range []struct {
		jitter func(time.Duration) time.Duration
		want   time.Duration
	}{
		{func(time.Duration) time.Duration { return 0 }, 24 * time.Minute},
		{func(l time.Duration) time.Duration { return l - time.Nanosecond }, 36*time.Minute - time.Nanosecond},
	} {
		e := newEnv(t)
		e.svc.cfg.Jitter = c.jitter
		w := e.create("1", nil)
		e.setSnap("1", v2.DiscountNone, v2.FreeNotFree, 0)
		e.svc.RunOnce(e.ctx)
		got := e.row(w.ID)
		require.NotNil(t, got.NextCheckAt)
		sameInstant(t, e.Now().Add(c.want), *got.NextCheckAt)
	}
}

// 检查前的本地判断：拉黑（对所有条目的、对这个条目的）记成取消；种子记录里登记以后推送过、现在还在下载器里的
// （同站同编号、按登记时的哈希），以及下载器里已经有的，记成已推送（已经从别处下载）；都不读详情、不通知。
// 推送过但后来删掉了的（免费期结束自动删除、归档了的）、登记以前推送过的不算，照常读详情。下载器查不了时照常读详情。
func TestPrecheck(t *testing.T) {
	e := newEnv(t)
	e.withKnownTables()
	hash := strings.Repeat("ab", 20)
	other := strings.Repeat("cd", 20)
	yes := true
	require.NoError(t, e.db.Create(&models.MediaTorrentBlock{SiteName: "HDTime", TorrentID: "b-all", Reason: "画质差"}).Error)
	require.NoError(t, e.db.Create(&models.MediaTorrentBlock{SiteName: "hdtime", TorrentID: "b-item", TMDBID: 603, MediaType: models.MediaKindMovie}).Error)
	require.NoError(t, e.db.Create(&models.MediaTorrentBlock{SiteName: "hdtime", TorrentID: "b-other", TMDBID: 604, MediaType: models.MediaKindMovie}).Error)
	later := e.Now().Add(time.Minute)
	earlier := e.Now().Add(-time.Hour)
	require.NoError(t, e.db.Create(&models.TorrentInfo{
		SiteName: "hdtime", TorrentID: "pushed", IsPushed: &yes, TorrentHash: &other, DownloadSource: "rss", DownloaderName: "家里的 qB",
		DownloaderTaskID: other, PushTime: &later,
	}).Error)
	require.NoError(t, e.db.Create(&models.TorrentInfo{SiteName: "mteam", TorrentID: "elsewhere", IsPushed: &yes, TorrentHash: &hash, DownloaderTaskID: hash, PushTime: &later}).Error)
	// 免费期结束自动删掉了（任务编号清空）、登记以前推送的、归档了的：都不算
	gone := strings.Repeat("01", 20)
	require.NoError(t, e.db.Create(&models.TorrentInfo{SiteName: "hdtime", TorrentID: "deleted", IsPushed: &yes, TorrentHash: &gone, PushTime: &later}).Error)
	before := strings.Repeat("02", 20)
	require.NoError(t, e.db.Create(&models.TorrentInfo{SiteName: "hdtime", TorrentID: "before", IsPushed: &yes, TorrentHash: &before, DownloaderTaskID: before, PushTime: &earlier}).Error)
	require.NoError(t, e.db.Create(&models.TorrentInfoArchive{SiteName: "hdtime", TorrentID: "archived", IsPushed: &yes, PushTime: &later}).Error)
	mk := func(id string, mod func(*models.FreeWatch)) models.FreeWatch {
		r := e.seed("hdtime", id, 1, func(_ int, w *models.FreeWatch) {
			w.TorrentID = id
			if mod != nil {
				mod(w)
			}
		})
		return r[0]
	}
	bAll := mk("b-all", nil)
	bItem := mk("b-item", func(w *models.FreeWatch) { w.MediaType, w.TMDBID = models.MediaKindMovie, 603 })
	bOther := mk("b-other", func(w *models.FreeWatch) { w.MediaType, w.TMDBID = models.MediaKindMovie, 603 })
	pushed := mk("pushed", nil)
	byHash := mk("by-hash", func(w *models.FreeWatch) { w.KnownHash = hash })
	inDL := mk("in-dl", func(w *models.FreeWatch) { w.KnownHash = strings.Repeat("ef", 20) })
	plain := mk("plain", nil)
	deleted := mk("deleted", nil)
	pushedBefore := mk("before", nil)
	archived := mk("archived", nil)
	var asked [][]string
	e.svc.cfg.Present = func(_ context.Context, id uint, hashes []string) (map[string]bool, error) {
		asked = append(asked, hashes)
		return map[string]bool{strings.Repeat("EF", 20): true}, nil
	}
	e.svc.RunOnce(e.ctx)

	check := func(w models.FreeWatch, status, reason, msg string) {
		t.Helper()
		got := e.row(w.ID)
		assert.Equal(t, status, got.Status, w.TorrentID)
		assert.Equal(t, reason, got.EndReason, w.TorrentID)
		assert.Contains(t, got.Message, msg, w.TorrentID)
	}
	check(bAll, models.FreeWatchCanceled, models.FreeWatchEndBlocked, "已拉黑（画质差），不再等")
	check(bItem, models.FreeWatchCanceled, models.FreeWatchEndBlocked, "已拉黑，不再等")
	check(pushed, models.FreeWatchPushed, models.FreeWatchEndElsewhere, "已经从别处推送过（来源 rss，推到 家里的 qB）")
	assert.Equal(t, other, e.row(pushed.ID).InfoHash, "用种子记录里的哈希")
	check(byHash, models.FreeWatchPushed, models.FreeWatchEndElsewhere, "已经从别处推送过")
	check(inDL, models.FreeWatchPushed, models.FreeWatchEndElsewhere, "下载器里已经有这个种子")
	assert.Equal(t, models.FreeWatchWatching, e.row(bOther.ID).Status, "对别的条目的拉黑不挡")
	assert.Equal(t, models.FreeWatchWatching, e.row(plain.ID).Status)
	for _, w := range []models.FreeWatch{deleted, pushedBefore, archived} {
		assert.Equal(t, models.FreeWatchWatching, e.row(w.ID).Status, "推送过但已经不在下载器里、或者登记以前推送的，照常读详情："+w.TorrentID)
	}
	assert.ElementsMatch(t, []string{"hdtime/b-other", "hdtime/plain", "hdtime/deleted", "hdtime/before", "hdtime/archived"}, e.order,
		"本地判断处理掉的不读详情")
	require.Len(t, asked, 1, "每个下载器问一次")
	assert.ElementsMatch(t, []string{hash, strings.Repeat("ef", 20)}, asked[0])
	assert.Empty(t, e.kinds(), "本地判断不通知")

	// 下载器查不了：照常读详情
	e2 := newEnv(t)
	w := e2.seed("hdtime", "x", 1, func(_ int, w *models.FreeWatch) { w.KnownHash = hash })[0]
	e2.svc.cfg.Present = func(context.Context, uint, []string) (map[string]bool, error) { return nil, errors.New("连不上") }
	assert.Equal(t, 1, e2.svc.RunOnce(e2.ctx))
	assert.Equal(t, models.FreeWatchWatching, e2.row(w.ID).Status)
}

// 记下的优惠：50% 带结束时间时两列都写；读到免费时记下第一次免费的时间，之后不改；免费但结束时间未知也算；
// 各条结束路径写对原因。
func TestDiscountFieldsAndEndReasons(t *testing.T) {
	e := newEnv(t)
	cst := time.FixedZone("CST", 8*3600)
	e.mu.Lock()
	e.now = e.now.In(cst)
	e.mu.Unlock()
	w := e.create("1", nil)
	e.setSnap("1", v2.DiscountPercent50, v2.FreeNotFree, 5*time.Hour)
	e.svc.RunOnce(e.ctx)
	got := e.row(w.ID)
	assert.Equal(t, string(v2.DiscountPercent50), got.LastDiscount)
	require.NotNil(t, got.LastDiscountEndAt)
	sameInstant(t, e.Now().Add(5*time.Hour), *got.LastDiscountEndAt)
	assert.Nil(t, got.FirstFreeAt)

	// 免费了但结束时间未知：算变免费，门禁不放行
	e.advance(31 * time.Minute)
	e.setSnap("1", v2.DiscountFree, v2.FreeUnknown, 0)
	e.svc.RunOnce(e.ctx)
	got = e.row(w.ID)
	require.NotNil(t, got.FirstFreeAt)
	first := *got.FirstFreeAt
	assert.Nil(t, got.LastDiscountEndAt)
	assert.Equal(t, models.FreeWatchWatching, got.Status)
	// 再读到免费：推送，第一次免费的时间不改
	e.advance(31 * time.Minute)
	e.setSnap("1", v2.DiscountFree, v2.FreeUntil, 24*time.Hour)
	e.svc.RunOnce(e.ctx)
	got = e.row(w.ID)
	assert.Equal(t, models.FreeWatchPushed, got.Status)
	assert.Equal(t, models.FreeWatchEndPushed, got.EndReason)
	sameInstant(t, first, *got.FirstFreeAt)

	// 下载器里已有：duplicate；取消：user；到期：expired；连续失败：failed
	dup := e.create("2", nil)
	e.setSnap("2", v2.DiscountFree, v2.FreeUntil, 24*time.Hour)
	e.pushRes = &ptinternalPushDuplicate
	e.svc.RunOnce(e.ctx)
	assert.Equal(t, models.FreeWatchEndDuplicate, e.row(dup.ID).EndReason)
	e.pushRes = nil
	c := e.create("3", nil)
	_, err := e.svc.Cancel(e.ctx, c.ID)
	require.NoError(t, err)
	assert.Equal(t, models.FreeWatchEndUser, e.row(c.ID).EndReason)
	x := e.create("4", func(in *CreateInput) { in.Days = 1 })
	e.advance(25 * time.Hour)
	e.svc.RunOnce(e.ctx)
	assert.Equal(t, models.FreeWatchEndExpired, e.row(x.ID).EndReason)
	f := e.create("5", nil)
	require.NoError(t, e.db.Model(&models.FreeWatch{}).Where("id = ?", f.ID).Update("failures", MaxFailures-1).Error)
	e.svc.RunOnce(e.ctx)
	assert.Equal(t, models.FreeWatchEndFailed, e.row(f.ID).EndReason)

	// 以前的记录没有写原因：按状态推断
	assert.Equal(t, models.FreeWatchEndPushed, EndReasonOf(models.FreeWatch{Status: models.FreeWatchPushed}))
	assert.Equal(t, models.FreeWatchEndUser, EndReasonOf(models.FreeWatch{Status: models.FreeWatchCanceled}))
	assert.Empty(t, EndReasonOf(models.FreeWatch{Status: models.FreeWatchWatching}))
}

// 批量、接口登记的到期与不再等这一轮合成一条；手动登记的仍然逐条通知；推送成功的照旧逐条。
func TestRoundNotice(t *testing.T) {
	e := newEnv(t)
	e.create("m1", func(in *CreateInput) { in.Days = 1 })
	_, err := e.svc.CreateBatch(e.ctx, BatchInput{BatchTarget: BatchTarget{DownloaderID: e.dlID, Days: 1}, Items: items("b1", "b2")})
	require.NoError(t, err)
	_, err = e.svc.CreateBatch(e.ctx, BatchInput{BatchTarget: BatchTarget{DownloaderID: e.dlID}, Items: items("f1"), Source: SourceApp})
	require.NoError(t, err)
	require.NoError(t, e.db.Model(&models.FreeWatch{}).Where("torrent_id = ?", "f1").Update("failures", MaxFailures-1).Error)
	e.advance(25 * time.Hour)
	e.svc.RunOnce(e.ctx)
	assert.Equal(t, []string{"expired:m1", "round:"}, e.kinds(), "手动登记的逐条，批量、接口登记的合成一条")
	var round *Round
	for _, m := range e.msgs {
		if m.Kind == KindRound {
			round = m.Round
		}
	}
	require.NotNil(t, round)
	assert.Len(t, round.Expired, 2)
	require.Len(t, round.Failed, 1)
	assert.Equal(t, "读不到种子现在的优惠", round.Failed[0].Error)

	title, text, ev := Notice(Message{Kind: KindRound, Round: round}, e.Now())
	assert.Equal(t, "等免费：这一轮 2 条到期、1 条不再等", title)
	assert.Contains(t, text, "这一轮有 3 条批量、接口或搜索订阅登记的等免费不再等了（2 条到期、1 条不再等）。")
	assert.Contains(t, text, "·「Fake.Movie.b1」（hdtime）到期了")
	assert.Contains(t, text, "·「Fake.Movie.f1」（hdtime）不再等：读不到种子现在的优惠")
	assert.EqualValues(t, 2, ev.Fields["expired"])
	assert.EqualValues(t, 1, ev.Fields["failed"])
	assert.EqualValues(t, 3, ev.Fields["count"])
	evItems, ok := ev.Fields["items"].([]any)
	require.True(t, ok, "items 是列表：%T", ev.Fields["items"])
	require.Len(t, evItems, 3)
	assert.Equal(t, map[string]any{
		"site": "hdtime", "torrent_title": "Fake.Movie.b1", "torrent_id": "b1", "kind": KindExpired, "kind_label": "到期了", "error": "",
	}, evItems[0])
	assert.Equal(t, map[string]any{
		"site": "hdtime", "torrent_title": "Fake.Movie.f1", "torrent_id": "f1", "kind": KindFailed, "kind_label": "不再等",
		"error": "读不到种子现在的优惠",
	}, evItems[2])
	assert.EqualValues(t, 0, ev.Fields["items_more"])

	// 超过 20 条：正文只列 20 条，写还有几条
	many := &Round{}
	for i := range 23 {
		many.Expired = append(many.Expired, models.FreeWatch{SiteName: "hdtime", Title: fmt.Sprintf("T%d", i)})
	}
	title, text, _ = Notice(Message{Kind: KindRound, Round: many}, e.Now())
	assert.Equal(t, "等免费：这一轮 23 条到期", title)
	assert.Equal(t, 22, strings.Count(text, "\n")+1, "一句总数、20 条、一句还有几条")
	assert.Contains(t, text, "还有 3 条，见「下载 → 等免费」")
}

// 这一轮超时或停机（ctx 已经失效）：轮首已经结束的记录照样收到汇总通知（发通知用不会被取消的 ctx）。
func TestRoundNoticeAfterTimeout(t *testing.T) {
	e := newEnv(t)
	_, err := e.svc.CreateBatch(e.ctx, BatchInput{BatchTarget: BatchTarget{DownloaderID: e.dlID, Days: 1}, Items: items("b1")})
	require.NoError(t, err)
	e.advance(25 * time.Hour)
	e.seed("hdtime", "due", 1, nil) // 这一轮要读详情的一条：读的时候这一轮超时
	ctx, cancel := context.WithCancel(e.ctx)
	defer cancel()
	e.svc.cfg.Fresh = func(context.Context, v2.Site, string, string, time.Time) *v2.PromotionSnapshot {
		cancel()
		return nil
	}
	var errs []error
	e.svc.cfg.Notify = func(c context.Context, m Message) {
		if m.Kind == KindRound {
			errs = append(errs, c.Err())
		}
	}
	e.svc.RunOnce(ctx)
	require.Len(t, errs, 1, "到期的批量记录照样有汇总通知")
	assert.NoError(t, errs[0], "发通知的 ctx 没有跟着这一轮失效")
}

// 本地判断问下载器单独限时：下载器一直不回（在重连）时，按都没有算，照常读详情。
func TestPresentTimeout(t *testing.T) {
	old := presentTimeout
	presentTimeout = 20 * time.Millisecond
	t.Cleanup(func() { presentTimeout = old })
	e := newEnv(t)
	w := e.seed("hdtime", "x", 1, func(_ int, w *models.FreeWatch) { w.KnownHash = strings.Repeat("ab", 20) })[0]
	e.svc.cfg.Present = func(ctx context.Context, _ uint, _ []string) (map[string]bool, error) {
		<-ctx.Done()
		return nil, ctx.Err()
	}
	start := time.Now()
	assert.Equal(t, 1, e.svc.RunOnce(e.ctx), "照常读详情")
	assert.Less(t, time.Since(start), 5*time.Second)
	assert.Equal(t, models.FreeWatchWatching, e.row(w.ID).Status)
}

// 转化统计：按登记时间取最近几天；以前没有原因的按状态推断；按来源、站点分组；等到免费的中位数；最近 24 小时的用量。
func TestStats(t *testing.T) {
	e := newEnv(t)
	now := e.Now()
	old := now.Add(-40 * 24 * time.Hour)
	free := func(h int) *time.Time { t := now.Add(-48*time.Hour + time.Duration(h)*time.Hour); return &t }
	created := now.Add(-48 * time.Hour)
	rows := []models.FreeWatch{
		{SiteName: "hdtime", TorrentID: "1", Status: models.FreeWatchPushed, Source: "", FirstFreeAt: free(10), CreatedAt: created},
		{SiteName: "hdtime", TorrentID: "2", Status: models.FreeWatchPushed, EndReason: models.FreeWatchEndDuplicate, Source: SourceBatch, FirstFreeAt: free(20), CreatedAt: created},
		{SiteName: "mteam", TorrentID: "3", Status: models.FreeWatchExpired, Source: SourceApp, CreatedAt: created},
		{SiteName: "mteam", TorrentID: "4", Status: models.FreeWatchCanceled, Source: SourceBatch, CreatedAt: created},
		{SiteName: "mteam", TorrentID: "5", Status: models.FreeWatchWatching, Source: SourceBatch, FirstFreeAt: free(30), CreatedAt: created},
		{SiteName: "mteam", TorrentID: "6", Status: models.FreeWatchPushed, Source: SourceBatch, CreatedAt: old},
	}
	for i := range rows {
		rows[i].ExpiresAt, rows[i].UpdatedAt = now, now
	}
	require.NoError(t, e.db.Create(&rows).Error)
	hour := now.Truncate(time.Hour).Unix()
	require.NoError(t, e.db.Create(&[]models.FreeWatchUsage{
		{SiteName: "mteam", Hour: hour, Reads: 7, Downloads: 1, Searches: 2},
		{SiteName: "mteam", Hour: hour - 3600, Reads: 5},
		{SiteName: "mteam", Hour: hour - 30*3600, Reads: 99},
	}).Error)

	_, err := e.svc.Stats(e.ctx, 14)
	assert.ErrorIs(t, err, ErrInvalid)
	st, err := e.svc.Stats(e.ctx, 30)
	require.NoError(t, err)
	assert.Equal(t, FunnelCounts{Registered: 5, BecameFree: 3, Pushed: 1, Duplicate: 1, Expired: 1, Canceled: 1, Watching: 1}, st.Total)
	assert.Equal(t, []SourceStats{
		{Source: SourceManual, Registered: 1, BecameFree: 1, Pushed: 1},
		{Source: SourceBatch, Registered: 3, BecameFree: 2},
		{Source: SourceApp, Registered: 1},
	}, st.Sources)
	assert.Equal(t, []SiteStats{
		{Site: "hdtime", Registered: 2, BecameFree: 2, Pushed: 1},
		{Site: "mteam", Registered: 3, BecameFree: 1, RequestsThisHour: 9, Requests24h: 15},
	}, st.Sites)
	assert.InDelta(t, 20.0, st.WaitHoursMedian, 0.01)
	assert.Equal(t, 120, st.SiteHourlyRequests)
	assert.Len(t, st.Usage, 2, "30 小时以前的不列")
	st, err = e.svc.Stats(e.ctx, 90)
	require.NoError(t, err)
	assert.Equal(t, 6, st.Total.Registered)
}

// ptinternalPushDuplicate 是推送时下载器里已有的结果。
var ptinternalPushDuplicate = ptinternal.PushTorrentResult{Status: ptinternal.PushStatusDuplicate, TorrentHash: "ABC"}

// 本地判断的「从别处推送过」（#935 P2 评审）：刷流推的、自动删种删掉的不算；记录里有下载器时现查一次，不在了不算；
// 查不了时不算（照常读详情），这一轮同一台下载器只问一次。
func TestPrecheckPushedStillThere(t *testing.T) {
	e := newEnv(t)
	e.withKnownTables()
	yes := true
	later := e.Now().Add(time.Minute)
	dl5, dl6 := uint(5), uint(6)
	rec := func(id, source string, dl *uint, expired bool) string {
		h := strings.Repeat(id[:1], 40)
		require.NoError(t, e.db.Create(&models.TorrentInfo{
			SiteName: "hdtime", TorrentID: id, IsPushed: &yes, TorrentHash: &h, DownloadSource: source, DownloaderID: dl,
			DownloaderName: "qb", DownloaderTaskID: h, PushTime: &later, IsExpired: expired,
		}).Error)
		return h
	}
	rec("brush", models.DownloadSourceBrush, nil, false)
	rec("expired", "rss", nil, true)
	there := rec("there", "rss", &dl5, false)
	rec("gone", "rss", &dl5, false)
	rec("1-unreachable", "rss", &dl6, false)
	rec("2-unreachable", "rss", &dl6, false)
	asked := map[uint]int{}
	e.svc.cfg.Present = func(_ context.Context, id uint, hashes []string) (map[string]bool, error) {
		asked[id]++
		if id == dl6 {
			return nil, errors.New("连不上")
		}
		require.Len(t, hashes, 1)
		return map[string]bool{strings.ToUpper(there): true}, nil
	}
	ids := map[string]uint{}
	for _, id := range []string{"brush", "expired", "there", "gone", "1-unreachable", "2-unreachable"} {
		ids[id] = e.seed("hdtime", id, 1, func(_ int, w *models.FreeWatch) { w.TorrentID = id })[0].ID
	}
	e.svc.RunOnce(e.ctx)
	got := e.row(ids["there"])
	assert.Equal(t, models.FreeWatchEndElsewhere, got.EndReason)
	assert.Equal(t, there, got.InfoHash)
	for _, id := range []string{"brush", "expired", "gone", "1-unreachable", "2-unreachable"} {
		assert.Equal(t, models.FreeWatchWatching, e.row(ids[id]).Status, id)
	}
	assert.ElementsMatch(t, []string{"hdtime/brush", "hdtime/expired", "hdtime/gone", "hdtime/1-unreachable", "hdtime/2-unreachable"}, e.order,
		"不算的照常读详情")
	assert.Equal(t, 2, asked[dl5])
	assert.Equal(t, 1, asked[dl6], "查不了的下载器这一轮只问一次")
}

// 推送返回以后这一轮被取消（超时、停机）：照样按已推送结束、发通知，下一轮不会记成从别处下载。
func TestPushRecordedAfterCancel(t *testing.T) {
	e := newEnv(t)
	w := e.create("1", nil)
	e.setSnap("1", v2.DiscountFree, v2.FreeUntil, 24*time.Hour)
	ctx, cancel := context.WithCancel(e.ctx)
	defer cancel()
	push := e.svc.cfg.Push
	e.svc.cfg.Push = func(c context.Context, req ptinternal.PushTorrentRequest) (*ptinternal.PushTorrentResult, error) {
		res, err := push(c, req)
		cancel()
		return res, err
	}
	e.svc.RunOnce(ctx)
	row := e.row(w.ID)
	assert.Equal(t, models.FreeWatchPushed, row.Status)
	assert.Equal(t, models.FreeWatchEndPushed, row.EndReason)
	assert.Equal(t, []string{"pushed:1"}, e.kinds())
}

// 推送时这一轮被打断（停机、本轮超时）：推送出错、闸门因为读不到磁盘拒绝时，第一次只写说明、不加失败次数、不推迟，
// 下一轮马上再试；连着第二次被打断按失败退避（#935 P2 第三、四轮评审）。
func TestPushInterruptedNotCounted(t *testing.T) {
	for name, res := range map[string]*ptinternal.PushTorrentResult{
		"出错":    nil,
		"读不到磁盘": {Status: ptinternal.PushStatusRejectedDisk, Message: "无法读取磁盘空间，已拒绝推送: context canceled"},
	} {
		e := newEnv(t)
		w := e.create("1", nil)
		e.setSnap("1", v2.DiscountFree, v2.FreeUntil, 24*time.Hour)
		round := func() {
			ctx, cancel := context.WithCancel(e.ctx)
			defer cancel()
			e.svc.cfg.Push = func(c context.Context, _ ptinternal.PushTorrentRequest) (*ptinternal.PushTorrentResult, error) {
				cancel()
				if res == nil {
					return nil, fmt.Errorf("推送种子失败: %w", c.Err())
				}
				return res, nil
			}
			e.svc.RunOnce(ctx)
		}
		before := e.row(w.ID)
		round()
		got := e.row(w.ID)
		assert.Equal(t, models.FreeWatchWatching, got.Status, name)
		assert.Zero(t, got.Failures, name)
		assert.Equal(t, interruptedText, got.Message, name)
		assert.Equal(t, 1, got.CheckCount, name)
		require.NotNil(t, got.NextCheckAt)
		sameInstant(t, *before.NextCheckAt, *got.NextCheckAt, name)
		assert.Empty(t, e.kinds(), name)

		round()
		got = e.row(w.ID)
		assert.Equal(t, models.FreeWatchWatching, got.Status, name)
		assert.Equal(t, 1, got.Failures, name+"：连着两次按失败退避")
		assert.Contains(t, got.Message, "推送连着两次被这一轮打断", name)
		require.NotNil(t, got.NextCheckAt)
		assert.True(t, got.NextCheckAt.After(e.Now()), name)
	}
}

// 这一轮剩下的时间不够一次推送：这一条不开始（不读详情、不下种子文件），留到下一轮（#935 P2 第四轮评审）。
func TestCheckSkippedWhenRoundAlmostOver(t *testing.T) {
	e := newEnv(t)
	w := e.create("1", nil)
	e.setSnap("1", v2.DiscountFree, v2.FreeUntil, 24*time.Hour)
	ctx, cancel := context.WithTimeout(e.ctx, pushBudget/2)
	defer cancel()
	assert.Zero(t, e.svc.RunOnce(ctx))
	assert.Zero(t, e.reads)
	assert.Empty(t, e.pushes)
	assert.Equal(t, models.FreeWatchWatching, e.row(w.ID).Status)
	e.svc.RunOnce(e.ctx)
	assert.Equal(t, models.FreeWatchPushed, e.row(w.ID).Status)
}

// withBrush 建刷流的表，在选的下载器上记一个刷流正在管的种子（state 为 active），返回它的记录。
func (e *env) withBrush(hash string) models.BrushTorrent {
	e.t.Helper()
	require.NoError(e.t, e.db.AutoMigrate(&models.BrushTask{}, &models.BrushTorrent{}))
	task := models.BrushTask{Name: "刷流", SiteName: "hdtime", DownloaderID: e.dlID}
	require.NoError(e.t, e.db.Create(&task).Error)
	bt := models.BrushTorrent{
		TaskID: task.ID, InfoHash: hash, SiteName: "hdtime", TorrentID: "b1", DownloaderID: e.dlID,
		State: models.BrushTorrentActive, AddedAt: e.Now(),
	}
	require.NoError(e.t, e.db.Create(&bt).Error)
	return bt
}

// 选的下载器里那份是刷流正在管的（按刷流记录认，#935 P2 第三、四轮评审）：不结束，过一个复查间隔再看，不读详情；
// 登记时不知道哈希的，推送查到重复以后记下哈希，之后同样不读详情；刷流删掉以后照常推。
func TestBrushHeldInSelectedDownloader(t *testing.T) {
	e := newEnv(t)
	e.withKnownTables()
	h := strings.Repeat("ab", 20)
	e.withBrush(h)
	present := true
	e.svc.cfg.Present = func(_ context.Context, id uint, hashes []string) (map[string]bool, error) {
		out := map[string]bool{}
		for _, x := range hashes {
			out[x] = present && x == h && id == e.dlID
		}
		return out, nil
	}

	// 登记时知道哈希：本地判断就认出来
	known := e.seed("hdtime", "b1", 1, func(_ int, w *models.FreeWatch) { w.TorrentID, w.KnownHash = "b1", h })[0]
	e.svc.RunOnce(e.ctx)
	got := e.row(known.ID)
	assert.Equal(t, models.FreeWatchWatching, got.Status)
	assert.Equal(t, brushHeldText, got.Message)
	assert.Zero(t, got.CheckCount, "本地判断不算一次检查")
	require.NotNil(t, got.NextCheckAt)
	assert.True(t, got.NextCheckAt.After(e.Now()))
	assert.Empty(t, e.order, "不读详情")

	// 登记时不知道哈希：读详情、免费了去推，下载器里已有、是刷流在管的：照常等，记下哈希
	f := newEnv(t)
	f.withKnownTables()
	f.withBrush(strings.ToUpper(h))
	f.svc.cfg.Present = func(_ context.Context, id uint, hashes []string) (map[string]bool, error) {
		out := map[string]bool{}
		for _, x := range hashes {
			out[x] = present && x == h && id == f.dlID
		}
		return out, nil
	}
	w := f.create("1", nil)
	f.setSnap("1", v2.DiscountFree, v2.FreeUntil, 24*time.Hour)
	f.pushRes = &ptinternal.PushTorrentResult{Success: true, Skipped: true, Status: ptinternal.PushStatusDuplicate, TorrentHash: strings.ToUpper(h)}
	f.svc.RunOnce(f.ctx)
	got = f.row(w.ID)
	assert.Equal(t, models.FreeWatchWatching, got.Status)
	assert.Equal(t, "免费了，但"+brushHeldText, got.Message)
	assert.Equal(t, h, got.KnownHash, "记下哈希")
	assert.Empty(t, f.kinds())
	reads := f.reads
	f.advance(2 * time.Hour)
	f.svc.RunOnce(f.ctx)
	assert.Equal(t, reads, f.reads, "之后本地判断就认出来，不读详情")
	assert.Equal(t, models.FreeWatchWatching, f.row(w.ID).Status)

	// 刷流删掉了：照常读详情、推送
	present = false
	f.pushRes = nil
	f.advance(2 * time.Hour)
	f.svc.RunOnce(f.ctx)
	assert.Greater(t, f.reads, reads)
	assert.Equal(t, models.FreeWatchPushed, f.row(w.ID).Status)
	assert.Equal(t, models.FreeWatchEndPushed, f.row(w.ID).EndReason)
}

// 刷流已经交还给用户的（保留、摘标签、删任务以后刷流记录不再是 active）：算用户的，本地判断记成已从别处下载、推送查到重复记成
// 下载器里已有，不再当成刷流的一直等（#935 P2 第四轮评审）。种子记录的来源仍是刷流、推到别处还在的，同样算已从别处推送过。
func TestBrushHandedBackCountsAsUsers(t *testing.T) {
	e := newEnv(t)
	e.withKnownTables()
	h := strings.Repeat("ab", 20)
	bt := e.withBrush(h)
	require.NoError(t, e.db.Model(&bt).Update("state", models.BrushTorrentGone).Error)
	e.svc.cfg.Present = func(_ context.Context, id uint, hashes []string) (map[string]bool, error) {
		return map[string]bool{h: id == e.dlID}, nil
	}
	known := e.seed("hdtime", "b1", 1, func(_ int, w *models.FreeWatch) { w.TorrentID, w.KnownHash = "b1", h })[0]
	f := e.create("2", nil)
	e.setSnap("2", v2.DiscountFree, v2.FreeUntil, 24*time.Hour)
	e.pushRes = &ptinternal.PushTorrentResult{Success: true, Skipped: true, Status: ptinternal.PushStatusDuplicate, TorrentHash: h}
	e.svc.RunOnce(e.ctx)
	assert.Equal(t, models.FreeWatchEndElsewhere, e.row(known.ID).EndReason)
	assert.Equal(t, models.FreeWatchEndDuplicate, e.row(f.ID).EndReason)

	// 种子记录的来源是刷流、交还了、推到另一台还在：已从别处推送过
	g := newEnv(t)
	g.withKnownTables()
	gb := g.withBrush(h)
	other := uint(77)
	require.NoError(t, g.db.Model(&gb).Updates(map[string]any{"state": models.BrushTorrentGone, "downloader_id": other}).Error)
	yes := true
	later := g.Now().Add(time.Minute)
	require.NoError(t, g.db.Create(&models.TorrentInfo{
		SiteName: "hdtime", TorrentID: "x1", IsPushed: &yes, TorrentHash: &h, DownloadSource: models.DownloadSourceBrush,
		DownloaderID: &other, DownloaderName: "另一台", DownloaderTaskID: h, PushTime: &later,
	}).Error)
	g.svc.cfg.Present = func(_ context.Context, id uint, _ []string) (map[string]bool, error) {
		return map[string]bool{h: id == other}, nil
	}
	x := g.seed("hdtime", "x1", 1, func(_ int, w *models.FreeWatch) { w.TorrentID = "x1" })[0]
	g.svc.RunOnce(g.ctx)
	assert.Equal(t, models.FreeWatchEndElsewhere, g.row(x.ID).EndReason)
	assert.Contains(t, g.row(x.ID).Message, "来源 brush")
}

// 自动删种删过（is_expired）、登记以后又推到别的下载器、现在还在的：现查那台下载器，记成已从别处下载，不再推（#935 P2 第三轮评审）；
// 现查不了的（没有记下下载器）才按 is_expired 排除。
func TestPrecheckExpiredButPresent(t *testing.T) {
	e := newEnv(t)
	e.withKnownTables()
	yes := true
	later := e.Now().Add(time.Minute)
	h := strings.Repeat("cd", 20)
	other := uint(77)
	require.NoError(t, e.db.Create(&models.TorrentInfo{
		SiteName: "hdtime", TorrentID: "x1", IsPushed: &yes, TorrentHash: &h, DownloadSource: "manual_push", DownloaderID: &other,
		DownloaderName: "另一台", DownloaderTaskID: h, PushTime: &later, IsExpired: true,
	}).Error)
	h2 := strings.Repeat("ef", 20)
	require.NoError(t, e.db.Create(&models.TorrentInfo{
		SiteName: "hdtime", TorrentID: "x2", IsPushed: &yes, TorrentHash: &h2, DownloadSource: "manual_push",
		DownloaderTaskID: h2, PushTime: &later, IsExpired: true,
	}).Error)
	e.svc.cfg.Present = func(_ context.Context, id uint, hashes []string) (map[string]bool, error) {
		return map[string]bool{h: id == other}, nil
	}
	a := e.seed("hdtime", "x1", 1, func(_ int, w *models.FreeWatch) { w.TorrentID = "x1" })[0]
	b := e.seed("hdtime", "x2", 1, func(_ int, w *models.FreeWatch) { w.TorrentID = "x2" })[0]
	e.svc.RunOnce(e.ctx)
	got := e.row(a.ID)
	assert.Equal(t, models.FreeWatchPushed, got.Status)
	assert.Equal(t, models.FreeWatchEndElsewhere, got.EndReason)
	assert.Contains(t, got.Message, "推到 另一台")
	assert.Equal(t, models.FreeWatchWatching, e.row(b.ID).Status, "没有记下下载器、自动删种删过的照常等")
	assert.Equal(t, []string{"hdtime/x2"}, e.order)
}

// 等免费自己推送时下载器报了错、种子其实加进去了（免费结束监控补记成已推送：来源是等免费、下载器是选的那台）：下一轮按已推送
// 结束，发「已推送」的通知并写明可能还暂停着，不记成从别处下载（#973 第五轮评审）。只认上一次就是自己推送报错、被打断的：
// 来源是等免费却在别的下载器里的（被闸门挡下的推送也会改种子记录的来源）、上一次是别的结果的，记成从别处下载、不发通知；
// 别的来源照旧（#973 第六轮评审）。
func TestPrecheckOwnPushAfterError(t *testing.T) {
	e := newEnv(t)
	e.withKnownTables()
	yes := true
	later := e.Now().Add(time.Minute)
	rec := func(id, source string, dl uint, name string) string {
		h := strings.Repeat(id[:1], 40)
		require.NoError(t, e.db.Create(&models.TorrentInfo{
			SiteName: "hdtime", TorrentID: id, IsPushed: &yes, TorrentHash: &h, DownloadSource: source, DownloaderID: &dl,
			DownloaderName: name, DownloaderTaskID: h, PushTime: &later,
		}).Error)
		return h
	}
	own := rec("1own", ptinternal.SourceKindFreeWatch, e.dlID, "家里的 qB")
	rec("2rss", "rss", e.dlID, "家里的 qB")
	rec("3other", ptinternal.SourceKindFreeWatch, 77, "另一台")
	rec("4later", ptinternal.SourceKindFreeWatch, e.dlID, "家里的 qB")
	e.svc.cfg.Present = func(_ context.Context, _ uint, hashes []string) (map[string]bool, error) {
		return map[string]bool{hashes[0]: true}, nil
	}
	failed := pushFailedText + "context deadline exceeded，1 小时后再试"
	seed := func(id, msg string) uint {
		return e.seed("hdtime", id, 1, func(_ int, w *models.FreeWatch) { w.TorrentID, w.Message = id, msg })[0].ID
	}
	a := seed("1own", failed)
	b := seed("2rss", failed)
	c := seed("3other", failed)
	d := seed("4later", "免费了，但这次没推送：磁盘空间不够")
	e.svc.RunOnce(e.ctx)

	got := e.row(a)
	assert.Equal(t, models.FreeWatchPushed, got.Status)
	assert.Equal(t, models.FreeWatchEndPushed, got.EndReason)
	assert.Equal(t, own, got.InfoHash)
	assert.Contains(t, got.Message, "推送时下载器报了错，但种子已经在 家里的 qB 里了（可能还暂停着")
	assert.Equal(t, models.FreeWatchEndElsewhere, e.row(b).EndReason)
	assert.Equal(t, models.FreeWatchEndElsewhere, e.row(c).EndReason, "来源是等免费、在别的下载器里")
	assert.Contains(t, e.row(c).Message, "推到 另一台")
	assert.Equal(t, models.FreeWatchEndElsewhere, e.row(d).EndReason, "上一次不是推送报错")
	assert.Equal(t, []string{KindPushed + ":1own"}, e.kinds(), "只有自己推的发已推送")
	e.mu.Lock()
	m := e.msgs[0]
	e.mu.Unlock()
	assert.Equal(t, "家里的 qB", m.Downloader)
	assert.True(t, m.PushError)
	assert.Empty(t, e.order, "都不读详情")

	_, text, ev := Notice(m, e.Now())
	assert.Contains(t, text, "免费了，已推送到 家里的 qB。\n推送时下载器报了错，种子可能还暂停着，需要时请到下载器里手动开始。")
	assert.Equal(t, true, ev.Fields["push_error"])
	m.PushError = false
	_, text, ev = Notice(m, e.Now())
	assert.NotContains(t, text, "报了错", "普通推送的写法不变")
	assert.Equal(t, false, ev.Fields["push_error"])
}

// 推送报错、但确定没有加进下载器（预检查报错、下载器不可用、下载器明确说一个都没加）：照常记失败，不算自己推送报错。下一轮在
// 选的下载器里看到这个种子时是别处加的（用户自己加的那一份），记成下载器里已经有、不发「已推送」的通知（#986 第 6 轮评审）。
func TestNotAddedPushErrorIsNotOwnPush(t *testing.T) {
	file := []byte("d4:infod6:lengthi1048576e4:name14:Fake.Movie.mkv12:piece lengthi16384eee")
	parsed, err := v2.ParseTorrent(file)
	require.NoError(t, err)
	hash := strings.ToLower(parsed.InfoHash)
	e := newEnv(t)
	e.sites["hdtime"].file = file
	w := e.create("1", nil)
	e.setSnap("1", v2.DiscountFree, v2.FreePermanent, 0)
	e.pushErr = fmt.Errorf("推送种子失败: %w", downloader.AddRejected("add failed"))
	e.svc.RunOnce(e.ctx)
	got := e.row(w.ID)
	require.Equal(t, models.FreeWatchWatching, got.Status)
	assert.True(t, strings.HasPrefix(got.Message, pushNotAddedText), got.Message)
	assert.False(t, ownPushPending(got), "不算自己推送报错")
	assert.Equal(t, 1, got.Failures, "照常记失败")
	assert.Equal(t, hash, got.KnownHash)
	e.pushErr = nil

	e.svc.cfg.Present = func(_ context.Context, id uint, _ []string) (map[string]bool, error) {
		return map[string]bool{hash: id == e.dlID}, nil
	}
	e.advance(time.Hour + time.Minute)
	e.svc.RunOnce(e.ctx)
	got = e.row(w.ID)
	assert.Equal(t, models.FreeWatchEndElsewhere, got.EndReason, got.Message)
	assert.Empty(t, e.kinds(), "不发「已推送」的通知")
}

// 上一次自己推送报错（种子其实可能加进去了），这一次下载器不可用、推送报「确定没加进去」：照旧按推送报错记，这一次没加进去
// 说明不了上一次。下载器恢复以后在里面看到上一次加进去的那一份，按自己推的结束、发「已推送」的通知（#986 第 7 轮评审）。
func TestNotAddedAfterOwnPushErrorKeepsOwnState(t *testing.T) {
	file := []byte("d4:infod6:lengthi1048576e4:name14:Fake.Movie.mkv12:piece lengthi16384eee")
	parsed, err := v2.ParseTorrent(file)
	require.NoError(t, err)
	hash := strings.ToLower(parsed.InfoHash)
	e := newEnv(t)
	e.sites["hdtime"].file = file
	w := e.create("1", nil)
	e.setSnap("1", v2.DiscountFree, v2.FreePermanent, 0)
	e.pushErr = errors.New("context deadline exceeded")
	e.svc.RunOnce(e.ctx)
	require.True(t, ownPushPending(e.row(w.ID)))

	e.svc.cfg.Present = func(context.Context, uint, []string) (map[string]bool, error) {
		return nil, errors.New("下载器连不上")
	}
	e.pushErr = fmt.Errorf("推送种子失败: %w", downloader.AddRejected("add failed"))
	e.advance(time.Hour + time.Minute)
	e.svc.RunOnce(e.ctx)
	got := e.row(w.ID)
	require.Equal(t, models.FreeWatchWatching, got.Status)
	assert.True(t, ownPushPending(got), "照旧按推送报错记：%s", got.Message)
	e.pushErr = nil

	e.svc.cfg.Present = func(_ context.Context, id uint, _ []string) (map[string]bool, error) {
		return map[string]bool{hash: id == e.dlID}, nil
	}
	e.advance(2*time.Hour + time.Minute)
	e.svc.RunOnce(e.ctx)
	got = e.row(w.ID)
	assert.Equal(t, models.FreeWatchEndPushed, got.EndReason, got.Message)
	assert.Equal(t, []string{KindPushed + ":1"}, e.kinds())
}

// 推送报「确定没加进去」时这一轮恰好到时限或停机：照常记失败，不当成被打断（被打断算自己推送报错，下一轮会把下载器里
// 本来就有的那一份当成自己推的，#986 第 7 轮评审）。
func TestNotAddedPushErrorWhenRoundEnds(t *testing.T) {
	e := newEnv(t)
	w := e.create("1", nil)
	e.setSnap("1", v2.DiscountFree, v2.FreePermanent, 0)
	ctx, cancel := context.WithCancel(e.ctx)
	defer cancel()
	e.svc.cfg.Push = func(context.Context, ptinternal.PushTorrentRequest) (*ptinternal.PushTorrentResult, error) {
		cancel()
		return nil, fmt.Errorf("推送种子失败: %w", downloader.AddRejected("add failed"))
	}
	e.svc.RunOnce(ctx)
	got := e.row(w.ID)
	assert.True(t, strings.HasPrefix(got.Message, pushNotAddedText), got.Message)
	assert.False(t, ownPushPending(got))
	assert.Equal(t, 1, got.Failures)
}

// qBittorrent 5.2 起下载器回一个都没加是推送结果（PushStatusFailed）不是报错：这一轮恰好到时限时不当成被打断；上一次是自己
// 推送报错的照旧按推送报错记（#986 第 8 轮评审）。
func TestAddRejectedResultKeepsOwnState(t *testing.T) {
	rejected := &ptinternal.PushTorrentResult{Status: ptinternal.PushStatusFailed, Message: "种子已存在或添加失败 (409 Conflict)"}
	t.Run("这一轮恰好到时限", func(t *testing.T) {
		e := newEnv(t)
		w := e.create("1", nil)
		e.setSnap("1", v2.DiscountFree, v2.FreePermanent, 0)
		ctx, cancel := context.WithCancel(e.ctx)
		defer cancel()
		e.svc.cfg.Push = func(context.Context, ptinternal.PushTorrentRequest) (*ptinternal.PushTorrentResult, error) {
			cancel()
			return rejected, nil
		}
		e.svc.RunOnce(ctx)
		got := e.row(w.ID)
		assert.False(t, ownPushPending(got), "不当成被打断：%s", got.Message)
		assert.Contains(t, got.Message, "409")
	})
	t.Run("上一次是自己推送报错", func(t *testing.T) {
		e := newEnv(t)
		w := e.create("1", nil)
		e.setSnap("1", v2.DiscountFree, v2.FreePermanent, 0)
		e.pushErr = errors.New("context deadline exceeded")
		e.svc.RunOnce(e.ctx)
		require.True(t, ownPushPending(e.row(w.ID)))
		e.pushErr, e.pushRes = nil, rejected
		e.advance(time.Hour + time.Minute)
		e.svc.RunOnce(e.ctx)
		got := e.row(w.ID)
		assert.True(t, ownPushPending(got), "照旧按推送报错记：%s", got.Message)
		assert.Equal(t, 2, got.Failures)
	})
}

// 只有上一次就是自己推送报错、被打断的才可能是自己推的（说明还是那一次写的）。
func TestOwnPushPending(t *testing.T) {
	for msg, want := range map[string]bool{
		interruptedText: true,
		pushFailedText + "context deadline exceeded，1 小时后再试":    true,
		pushNoResultText + "，1 小时后再试":                           true,
		pushTwiceText + "：context canceled，2 小时后再试":             true,
		"免费了，但" + brushHeldText:                                 false,
		"免费了，但这次没推送：磁盘空间不够":                                     false,
		pushNotAddedText + "检查种子存在失败: connection reset，1 小时后再试": false,
		"免费了，但下载种子文件失败：timeout，1 小时后再试":                         false,
		"": false,
	} {
		assert.Equal(t, want, ownPushPending(models.FreeWatch{Message: msg}), msg)
	}
}

// 自己推送报错、种子其实加进去了，种子记录又没补记（例如长期免费的推送不登记免费结束监控，没有对账）：下好种子文件时记下了哈希，
// 下一轮在选的下载器里看到它就按已推送结束、发通知，不读详情；没记下哈希的，再推送时下载器说已经有了也一样；下一次检查以前
// 就到期的也一样，不按到期结束（#973 第六轮评审）。
func TestOwnPushErrorSeenLater(t *testing.T) {
	file := []byte("d4:infod6:lengthi1048576e4:name14:Fake.Movie.mkv12:piece lengthi16384eee")
	parsed, err := v2.ParseTorrent(file)
	require.NoError(t, err)
	hash := strings.ToLower(parsed.InfoHash)
	// failOnce 登记一条、读到长期免费、推送报错，返回这一条
	failOnce := func(t *testing.T, e *env) models.FreeWatch {
		t.Helper()
		w := e.create("1", nil)
		e.setSnap("1", v2.DiscountFree, v2.FreePermanent, 0)
		e.pushErr = errors.New("context deadline exceeded")
		e.svc.RunOnce(e.ctx)
		got := e.row(w.ID)
		require.Equal(t, models.FreeWatchWatching, got.Status)
		require.True(t, ownPushPending(got), got.Message)
		e.pushErr = nil
		return got
	}
	present := func(e *env, yes bool) {
		e.svc.cfg.Present = func(_ context.Context, id uint, _ []string) (map[string]bool, error) {
			return map[string]bool{hash: yes && id == e.dlID}, nil
		}
	}
	pushedWithError := func(t *testing.T, e *env, id uint) {
		t.Helper()
		got := e.row(id)
		assert.Equal(t, models.FreeWatchPushed, got.Status, got.Message)
		assert.Equal(t, models.FreeWatchEndPushed, got.EndReason)
		assert.Contains(t, got.Message, "推送时下载器报了错，但种子已经在 家里的 qB 里了")
		require.Equal(t, []string{KindPushed + ":1"}, e.kinds())
		e.mu.Lock()
		assert.True(t, e.msgs[0].PushError)
		e.mu.Unlock()
	}

	t.Run("记下了哈希：下一轮在下载器里看到", func(t *testing.T) {
		e := newEnv(t)
		e.sites["hdtime"].file = file
		w := failOnce(t, e)
		assert.Equal(t, hash, w.KnownHash, "下好种子文件时记下了哈希")
		present(e, true)
		e.advance(time.Hour + time.Minute)
		reads := e.reads
		e.svc.RunOnce(e.ctx)
		pushedWithError(t, e, w.ID)
		assert.Equal(t, reads, e.reads, "不读详情")
		assert.Len(t, e.pushes, 1, "不再推")
	})
	t.Run("没记下哈希：再推送时下载器说已经有了", func(t *testing.T) {
		e := newEnv(t)
		w := failOnce(t, e)
		assert.Empty(t, w.KnownHash, "不是种子文件，算不出哈希")
		e.pushRes = &ptinternal.PushTorrentResult{Success: true, Skipped: true, TorrentHash: hash, Status: ptinternal.PushStatusDuplicate}
		e.advance(time.Hour + time.Minute)
		e.svc.RunOnce(e.ctx)
		pushedWithError(t, e, w.ID)
		assert.Equal(t, hash, e.row(w.ID).InfoHash)

		// 上一次不是推送报错的：照旧记成下载器里已有、不发通知
		f := newEnv(t)
		x := f.create("1", nil)
		f.setSnap("1", v2.DiscountFree, v2.FreePermanent, 0)
		f.pushRes = &ptinternal.PushTorrentResult{Success: true, Skipped: true, TorrentHash: hash, Status: ptinternal.PushStatusDuplicate}
		f.svc.RunOnce(f.ctx)
		assert.Equal(t, models.FreeWatchEndDuplicate, f.row(x.ID).EndReason)
		assert.Empty(t, f.kinds())
	})
	t.Run("下一次检查以前就到期了", func(t *testing.T) {
		e := newEnv(t)
		e.sites["hdtime"].file = file
		w := failOnce(t, e)
		soon := e.Now().Add(30 * time.Minute)
		require.NoError(t, e.db.Model(&models.FreeWatch{}).Where("id = ?", w.ID).Update("expires_at", soon).Error)
		present(e, true)
		e.advance(31 * time.Minute)
		e.svc.RunOnce(e.ctx)
		pushedWithError(t, e, w.ID)

		// 下载器里没有：照常到期
		f := newEnv(t)
		f.sites["hdtime"].file = file
		x := failOnce(t, f)
		require.NoError(t, f.db.Model(&models.FreeWatch{}).Where("id = ?", x.ID).Update("expires_at", soon).Error)
		present(f, false)
		f.advance(31 * time.Minute)
		f.svc.RunOnce(f.ctx)
		got := f.row(x.ID)
		assert.Equal(t, models.FreeWatchExpired, got.Status)
		assert.Contains(t, got.Message, "等到期了：读到过免费，但一直没推成（最近一次：免费了，但推送失败：")

		// 上一次不是推送报错的：下载器里有也照常到期（不是这一条推的）
		g := newEnv(t)
		g.sites["hdtime"].file = file
		y := failOnce(t, g)
		require.NoError(t, g.db.Model(&models.FreeWatch{}).Where("id = ?", y.ID).
			Updates(map[string]any{"expires_at": soon, "message": "免费了，但这次没推送：磁盘空间不够"}).Error)
		present(g, true)
		g.advance(31 * time.Minute)
		g.svc.RunOnce(g.ctx)
		assert.Equal(t, models.FreeWatchExpired, g.row(y.ID).Status)
		assert.Equal(t, []string{KindExpired + ":1"}, g.kinds())
	})
	t.Run("到期时是别处推送加进去的：记成从别处下载、不发通知", func(t *testing.T) {
		e := newEnv(t)
		e.withKnownTables()
		e.sites["hdtime"].file = file
		w := failOnce(t, e)
		soon := e.Now().Add(30 * time.Minute)
		require.NoError(t, e.db.Model(&models.FreeWatch{}).Where("id = ?", w.ID).Update("expires_at", soon).Error)
		yes, dl, pushed := true, e.dlID, e.Now().Add(time.Minute)
		require.NoError(t, e.db.Create(&models.TorrentInfo{
			SiteName: "hdtime", TorrentID: "1", IsPushed: &yes, TorrentHash: &hash, DownloadSource: "manual_push",
			DownloaderID: &dl, DownloaderName: "家里的 qB", DownloaderTaskID: hash, PushTime: &pushed,
		}).Error)
		present(e, true)
		e.advance(31 * time.Minute)
		e.svc.RunOnce(e.ctx)
		got := e.row(w.ID)
		assert.Equal(t, models.FreeWatchPushed, got.Status)
		assert.Equal(t, models.FreeWatchEndElsewhere, got.EndReason)
		assert.Contains(t, got.Message, "已经从别处推送过（来源 manual_push")
		assert.Empty(t, e.kinds(), "不发通知")
	})
	t.Run("连续失败到了上限：最后一次是推送报错的先看加进去了没有", func(t *testing.T) {
		// atLimit 登记一条已经失败 MaxFailures-1 次、读到长期免费的，这一次推送报错（dlErr 不为空时是下种子文件失败）。
		// knownAtStart 为真时登记时就知道哈希；presentFrom 是第几次问下载器起回答「在」（0 是一直不在）
		atLimit := func(t *testing.T, knownAtStart bool, presentFrom int, dlErr error) (*env, uint) {
			t.Helper()
			e := newEnv(t)
			e.sites["hdtime"].file = file
			e.sites["hdtime"].dlErr = dlErr
			w := e.create("1", nil)
			known := ""
			if knownAtStart {
				known = hash
			}
			require.NoError(t, e.db.Model(&models.FreeWatch{}).Where("id = ?", w.ID).
				Updates(map[string]any{"failures": MaxFailures - 1, "known_hash": known}).Error)
			e.setSnap("1", v2.DiscountFree, v2.FreePermanent, 0)
			e.pushErr = errors.New("context deadline exceeded")
			calls := 0
			e.svc.cfg.Present = func(_ context.Context, id uint, _ []string) (map[string]bool, error) {
				calls++
				return map[string]bool{hash: presentFrom > 0 && calls >= presentFrom && id == e.dlID}, nil
			}
			e.svc.RunOnce(e.ctx)
			return e, w.ID
		}
		e, id := atLimit(t, false, 1, nil)
		pushedWithError(t, e, id)
		assert.Equal(t, 1, e.row(id).CheckCount, "算一次检查")

		f, id := atLimit(t, false, 0, nil)
		got := f.row(id)
		assert.Equal(t, models.FreeWatchFailed, got.Status, "下载器里没有：照常不再等")
		assert.Contains(t, got.Message, "免费了，但推送失败：context deadline exceeded（连续 5 次，不再等）")
		assert.Equal(t, []string{KindFailed + ":1"}, f.kinds())

		// 登记时知道哈希、这一轮开始时下载器里还没有；最后一次是下种子文件失败：不再看下载器，照常不再等
		g, id := atLimit(t, true, 2, errors.New("timeout"))
		got = g.row(id)
		assert.Equal(t, models.FreeWatchFailed, got.Status, "最后一次不是推送报错")
		assert.Contains(t, got.Message, "免费了，但下载种子文件失败：timeout")
	})
	t.Run("到期时种子记录补记成了已推送", func(t *testing.T) {
		e := newEnv(t)
		e.withKnownTables()
		w := failOnce(t, e)
		require.Empty(t, w.KnownHash)
		soon := e.Now().Add(30 * time.Minute)
		require.NoError(t, e.db.Model(&models.FreeWatch{}).Where("id = ?", w.ID).Update("expires_at", soon).Error)
		yes, dl, pushed := true, e.dlID, e.Now().Add(time.Minute)
		require.NoError(t, e.db.Create(&models.TorrentInfo{
			SiteName: "hdtime", TorrentID: "1", IsPushed: &yes, TorrentHash: &hash, DownloadSource: ptinternal.SourceKindFreeWatch,
			DownloaderID: &dl, DownloaderName: "家里的 qB", DownloaderTaskID: hash, PushTime: &pushed,
		}).Error)
		present(e, true)
		e.advance(31 * time.Minute)
		e.svc.RunOnce(e.ctx)
		pushedWithError(t, e, w.ID)
	})
}

// 读到过免费、一直没推成就到期了（刷流一直在管、闸门一直不放行）：说明与通知不写「还没免费」（#973 第五轮评审）。
func TestExpireAfterSeenFree(t *testing.T) {
	e := newEnv(t)
	w := e.create("1", func(in *CreateInput) { in.Days = 1 })
	seen := e.Now()
	require.NoError(t, e.db.Model(&models.FreeWatch{}).Where("id = ?", w.ID).
		Updates(map[string]any{"first_free_at": seen, "message": "免费了，但这次没推送：磁盘空间不够"}).Error)
	plain := e.create("2", func(in *CreateInput) { in.Days = 1 })
	e.advance(25 * time.Hour)
	e.svc.RunOnce(e.ctx)

	got := e.row(w.ID)
	assert.Equal(t, models.FreeWatchExpired, got.Status)
	assert.Equal(t, "等到期了：读到过免费，但一直没推成（最近一次：免费了，但这次没推送：磁盘空间不够）", got.Message)
	assert.Equal(t, "等到期了还没免费", e.row(plain.ID).Message)

	_, text, ev := Notice(Message{Kind: KindExpired, Watch: got}, e.Now())
	assert.Contains(t, text, "等了 1 天，读到过免费但一直没推成，不再等了。")
	assert.Equal(t, true, ev.Fields["saw_free"])
	_, text, ev = Notice(Message{Kind: KindExpired, Watch: e.row(plain.ID)}, e.Now())
	assert.Contains(t, text, "等了 1 天还没免费，不再等了。", "以前的写法不变")
	assert.Equal(t, false, ev.Fields["saw_free"])

	_, text, ev = Notice(Message{Kind: KindRound, Round: &Round{Expired: []models.FreeWatch{got, e.row(plain.ID)}}}, e.Now())
	assert.Contains(t, text, "到期了（读到过免费但一直没推成）")
	items, _ := ev.Fields["items"].([]any)
	require.Len(t, items, 2)
	assert.Equal(t, "到期了（读到过免费但一直没推成）", items[0].(map[string]any)["kind_label"])
	assert.Equal(t, "到期了", items[1].(map[string]any)["kind_label"])
}
