package internal

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/sunerpy/pt-tools/models"
	v2 "github.com/sunerpy/pt-tools/site/v2"
	"github.com/sunerpy/pt-tools/thirdpart/downloader"
)

// seedLiveUnmonitored 记一条下载器 qb 里已有、不受到期监控、免费期已经过了的种子记录（例如 App 按缓存里免费的搜索结果推的）。
// 要求免费与推进下载器的规则和下面的推送不同：写回时能看出来。
func seedLiveUnmonitored(t *testing.T, r *rssRig, id, hash string) models.TorrentInfo {
	t.Helper()
	pushed := true
	dlID := r.dlID("qb")
	rule := uint(5)
	ended := time.Now().Add(-2 * time.Hour).Truncate(time.Second)
	rec := models.TorrentInfo{
		SiteName: "springsunday", TorrentID: id, TorrentHash: &hash, IsPushed: &pushed,
		DownloaderID: &dlID, DownloaderName: "qb", DownloaderTaskID: hash, RequireFree: true, PushedFilterRuleID: &rule,
		IsFree: true, FreeLevel: "free", FreeValidity: string(v2.FreeUntil), FreeEndTime: &ended,
	}
	require.NoError(t, r.db.DB.Create(&rec).Error)
	return rec
}

// keepPausedNotify 是 RSS 通知里「立即下载」那样的推送：免费结束时暂停并删除，详情没读到（保持暂停）。
func keepPausedNotify(r *rssRig, id string, data []byte, target string) PushTorrentRequest {
	rssID := uint(9)
	return PushTorrentRequest{
		SiteID: "springsunday", TorrentID: id, TorrentData: data, DownloaderID: r.dlID(target),
		Policy: AdmissionPolicy{PauseOnFreeEnd: true, FreeEndDelete: true, SourceKind: SourceKindRSSNotify, SourceRSSID: &rssID, AttemptStart: time.Now()},
	}
}

// assertMarkerUndone 断言记录照旧是 seedLiveUnmonitored 写下的样子：推送标记改过的列都写回去了。
func assertMarkerUndone(t *testing.T, r *rssRig, id string, before models.TorrentInfo) models.TorrentInfo {
	t.Helper()
	ti := r.record(id)
	assert.Nil(t, ti.PushPendingAt)
	assert.False(t, ti.PauseOnFreeEnd, "原来不受到期监控：照旧")
	assert.False(t, ti.FreeEndDelete)
	assert.True(t, ti.RequireFree, "要求免费照旧")
	require.NotNil(t, ti.PushedFilterRuleID, "推进下载器的规则照旧")
	assert.Equal(t, *before.PushedFilterRuleID, *ti.PushedFilterRuleID)
	assert.Nil(t, ti.SourceRSSID, "所有者 RSS 照旧（没有）")
	require.NotNil(t, ti.DownloaderID)
	assert.Equal(t, *before.DownloaderID, *ti.DownloaderID, "记录照旧指着原来那一台")
	assert.Equal(t, "qb", ti.DownloaderName)
	assert.Equal(t, before.FreeValidity, ti.FreeValidity, "资格照旧")
	assert.True(t, ti.IsFree)
	require.NotNil(t, ti.FreeEndTime)
	assert.True(t, before.FreeEndTime.Equal(*ti.FreeEndTime))
	assert.Empty(t, ti.FreeStatusSource)
	var monitored int64
	require.NoError(t, r.db.DB.Model(&models.TorrentInfo{}).Where("id = ? AND pause_on_free_end = ?", ti.ID, true).Count(&monitored).Error)
	assert.Zero(t, monitored, "免费结束的监控不看它")
	return ti
}

// 预检查没查到、加入时下载器才说原来就有（Transmission 的 torrent-duplicate），或者加入失败（qBittorrent 5.2 起重复加入回 409）：
// 推送标记改过的到期策略、下载器、所有者 RSS 与资格列写回去，和预检查到时一样不改那一份的记录。不然原来不受到期监控、
// 免费期已过的那一份带着这一次的「免费结束时删除」，马上被免费结束的监控删掉；推到另一台没加进去的，记录指着那一台，
// 进度监控在那里找不到任务（#986 第 5 轮评审）。
func TestPush_NotAddedRestoresMarkerColumns(t *testing.T) {
	for _, tc := range []struct {
		name   string
		snap   bool
		reject bool
		target string
	}{
		{name: "加入时说原来就有", target: "qb"},
		{name: "加入时说原来就有，带资格快照", snap: true, target: "qb"},
		{name: "加入失败", reject: true, target: "qb"},
		{name: "推到另一台、加入失败", reject: true, target: "qb2"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := pushRig(t, "qb", "qb2")
			data := roundTorrentBytes("live-restore")
			h := hashOfBytes(t, data)
			before := seedLiveUnmonitored(t, r, "live", h)
			if tc.reject {
				r.dls[tc.target].rejectOnAdd = map[string]bool{h: true}
			} else {
				r.dls[tc.target].dupOnAdd = map[string]bool{h: true}
			}
			req := keepPausedNotify(r, "live", data, tc.target)
			if tc.snap {
				req.Snapshot = &v2.PromotionSnapshot{Level: v2.DiscountFree, Validity: v2.FreeUnknown, VerifiedAt: time.Now(), Source: "base"}
			}

			res, err := PushTorrentToDownloader(context.Background(), req)
			require.NoError(t, err)
			if tc.reject {
				assert.Equal(t, PushStatusFailed, res.Status)
			} else {
				assert.Equal(t, PushStatusDuplicate, res.Status)
			}
			require.Len(t, r.dls[tc.target].addCalls(), 1, "预检查没查到，照常加入")

			ti := assertMarkerUndone(t, r, "live", before)
			if tc.reject {
				assert.Contains(t, ti.LastError, "409", "加入失败的原因照常记下")
			}
		})
	}
}

// 加入报错时：下载器明确说一个都没加（qBittorrent 5.2 以前重复加入回 Fails.，按报错返回）同加入失败，标记改过的列写回去，
// 不留给对账（不然对账把下载器里本来就有的那一份按这一次的策略管，免费期已过的马上被删掉）；错误说明这次确定没有加进去。
// 分不清加没加的（响应超时）标记照旧留着，对账按哈希找回（#986 第 6 轮评审）。
func TestPush_AddErrorRestoresMarkerOnlyWhenRejected(t *testing.T) {
	for _, target := range []string{"qb", "qb2"} {
		t.Run("下载器说一个都没加/"+target, func(t *testing.T) {
			r := pushRig(t, "qb", "qb2")
			data := roundTorrentBytes("add-rejected")
			h := hashOfBytes(t, data)
			before := seedLiveUnmonitored(t, r, "rj", h)
			r.dls[target].errOnAdd = map[string]error{h: downloader.AddRejected("add failed")}

			_, err := PushTorrentToDownloader(context.Background(), keepPausedNotify(r, "rj", data, target))
			require.Error(t, err)
			assert.True(t, IsPushNotAdded(err), "确定没有加进去")
			ti := assertMarkerUndone(t, r, "rj", before)
			assert.Contains(t, ti.LastError, "add failed")
		})
	}

	t.Run("分不清加没加", func(t *testing.T) {
		r := pushRig(t)
		data := roundTorrentBytes("add-timeout")
		h := hashOfBytes(t, data)
		seedLiveUnmonitored(t, r, "to", h)
		r.dls["qb"].errOnAdd = map[string]error{h: errors.New("context deadline exceeded")}

		_, err := PushTorrentToDownloader(context.Background(), keepPausedNotify(r, "to", data, "qb"))
		require.Error(t, err)
		assert.False(t, IsPushNotAdded(err), "可能其实加进去了")
		ti := r.record("to")
		assert.NotNil(t, ti.PushPendingAt, "标记留给对账")
		assert.True(t, ti.PauseOnFreeEnd, "对账按这一次的策略补记账")
	})
}

// 加入请求进行时 RSS 刷新读到不免费：按标记写下的资格（原来免费）记下了免费结束。加入时下载器说原来就有、或者加入失败，资格
// 写回以前的，「免费期过了」也写回去：不然原来那一份（推的时候就不免费）被「免费到期没下完就删」删掉（#986 第 6 轮评审）。
func TestPush_NotAddedUndoesFreeEndedDuringAdd(t *testing.T) {
	for name, reject := range map[string]bool{"加入时说原来就有": false, "加入失败": true} {
		t.Run(name, func(t *testing.T) {
			r := pushRig(t)
			data := roundTorrentBytes("refresh-during-add")
			h := hashOfBytes(t, data)
			pushed := true
			dlID := r.dlID("qb")
			require.NoError(t, r.db.DB.Create(&models.TorrentInfo{
				SiteName: "springsunday", TorrentID: "rd", TorrentHash: &h, IsPushed: &pushed,
				DownloaderID: &dlID, DownloaderName: "qb", DownloaderTaskID: h,
			}).Error)
			stale := r.record("rd")
			if reject {
				r.dls["qb"].rejectOnAdd = map[string]bool{h: true}
			} else {
				r.dls["qb"].dupOnAdd = map[string]bool{h: true}
			}
			r.dls["qb"].onAdd = func(string) {
				notFree := v2.PromotionSnapshot{Level: v2.DiscountNone, Validity: v2.FreeNotFree, VerifiedAt: time.Now()}
				_, err := refreshPushedRecord(&stale, notFree, time.Now())
				require.NoError(t, err)
				require.NotNil(t, r.record("rd").FreeEndedAt, "加入期间按标记写下的资格记下了免费结束")
			}
			req := keepPausedNotify(r, "rd", data, "qb")
			now := time.Now()
			req.Snapshot = untilSnap(now.Add(-time.Second), now.Add(6*time.Hour))

			_, err := PushTorrentToDownloader(context.Background(), req)
			require.NoError(t, err)
			ti := r.record("rd")
			assert.False(t, ti.IsFree, "资格照旧（推的时候就不免费）")
			assert.Nil(t, ti.FreeEndedAt, "不记免费结束：原来那一份不会被「免费到期没下完就删」删掉")
			assert.False(t, ti.PauseOnFreeEnd)
		})
	}
}

// 加入请求进行时 RSS 刷新写下了更新的读取：没加进去时留着它，不写回以前的资格（#986 第 7 轮评审）。站点又给了免费的，
// 写回旧的「不免费、免费期已过」会让原来那一份被「免费到期没下完就删」删掉；站点取消了免费的，原来是免费的那一份照常记下
// 免费结束。
func TestPush_NotAddedKeepsNewerReadingDuringAdd(t *testing.T) {
	for _, tc := range []struct {
		name    string
		wasFree bool
		reading func(now time.Time) v2.PromotionSnapshot
	}{
		{"又给了免费", false, func(now time.Time) v2.PromotionSnapshot { return *untilSnap(now, now.Add(5*time.Hour)) }},
		{"取消了免费", true, func(now time.Time) v2.PromotionSnapshot {
			return v2.PromotionSnapshot{Level: v2.DiscountNone, Validity: v2.FreeNotFree, VerifiedAt: now}
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := pushRig(t, "qb", "qb2")
			data := roundTorrentBytes("newer-reading")
			h := hashOfBytes(t, data)
			pushed := true
			dlID := r.dlID("qb")
			rec := models.TorrentInfo{
				SiteName: "springsunday", TorrentID: "nr", TorrentHash: &h, IsPushed: &pushed,
				DownloaderID: &dlID, DownloaderName: "qb", DownloaderTaskID: h,
			}
			if tc.wasFree {
				end := time.Now().Add(6 * time.Hour).Truncate(time.Second)
				rec.IsFree, rec.FreeLevel, rec.FreeValidity, rec.FreeEndTime = true, "free", string(v2.FreeUntil), &end
			} else {
				ended := time.Now().Add(-time.Hour).Truncate(time.Second)
				rec.FreeValidity, rec.FreeEndedAt = string(v2.FreeNotFree), &ended
			}
			require.NoError(t, r.db.DB.Create(&rec).Error)
			stale := r.record("nr")
			r.dls["qb2"].rejectOnAdd = map[string]bool{h: true}
			r.dls["qb2"].onAdd = func(string) {
				_, err := refreshPushedRecord(&stale, tc.reading(time.Now()), time.Now())
				require.NoError(t, err)
			}
			req := keepPausedNotify(r, "nr", data, "qb2")
			now := time.Now()
			req.Snapshot = untilSnap(now.Add(-time.Second), now.Add(6*time.Hour))

			res, err := PushTorrentToDownloader(context.Background(), req)
			require.NoError(t, err)
			assert.Equal(t, PushStatusFailed, res.Status)
			ti := r.record("nr")
			assert.False(t, ti.PauseOnFreeEnd, "到期策略照旧写回")
			require.NotNil(t, ti.DownloaderID)
			assert.Equal(t, dlID, *ti.DownloaderID)
			if tc.wasFree {
				assert.False(t, ti.IsFree, "留着刷新读到的不免费")
				assert.Equal(t, string(v2.FreeNotFree), ti.FreeValidity)
				assert.NotNil(t, ti.FreeEndedAt, "原来是免费的：照常记下免费结束")
				return
			}
			assert.True(t, ti.IsFree, "留着刷新读到的免费")
			assert.Equal(t, string(v2.FreeUntil), ti.FreeValidity)
			assert.Nil(t, ti.FreeEndedAt, "又免费了：不再算免费期已过")
		})
	}
}

// 推送读到的资格比库里以前那份旧：标记不写它，不把 free_verified_at 改早。加入期间比库里旧的读取（另一条 RSS 的刷新）照旧写不
// 进来，受监控的那一份不会按它排下计划暂停；比库里新的读取照常写进来，没加进去时留着（#986 第 8、9 轮评审）。
func TestPush_MarkerKeepsNewerStoredReading(t *testing.T) {
	for _, tc := range []struct {
		name    string
		refresh time.Duration // 刷新读到的时间相对库里那份
	}{
		{"加入期间的读取比库里旧", -5 * time.Second},
		{"加入期间的读取比库里新", 5 * time.Second},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := pushRig(t, "qb", "qb2")
			data := roundTorrentBytes("stored-reading")
			h := hashOfBytes(t, data)
			pushed := true
			dlID := r.dlID("qb")
			base := time.Now().Truncate(time.Second)
			stored := base
			require.NoError(t, r.db.DB.Create(&models.TorrentInfo{
				SiteName: "springsunday", TorrentID: "sr", TorrentHash: &h, IsPushed: &pushed,
				DownloaderID: &dlID, DownloaderName: "qb", DownloaderTaskID: h, PauseOnFreeEnd: true, FreeEndDelete: true,
				IsFree: true, FreeLevel: "free", FreeValidity: string(v2.FreePermanent), FreeVerifiedAt: &stored,
			}).Error)
			stale := r.record("sr")
			r.dls["qb2"].rejectOnAdd = map[string]bool{h: true}
			var applied bool
			r.dls["qb2"].onAdd = func(string) {
				assert.Equal(t, string(v2.FreePermanent), r.record("sr").FreeValidity, "标记没写比库里旧的读取")
				var err error
				applied, err = refreshPushedRecord(&stale, *untilSnap(base.Add(tc.refresh), base.Add(30*time.Minute)), time.Now())
				require.NoError(t, err)
			}
			req := keepPausedNotify(r, "sr", data, "qb2")
			req.Snapshot = untilSnap(base.Add(-10*time.Second), base.Add(6*time.Hour))

			res, err := PushTorrentToDownloader(context.Background(), req)
			require.NoError(t, err)
			assert.Equal(t, PushStatusFailed, res.Status)
			ti := r.record("sr")
			assert.True(t, ti.PauseOnFreeEnd, "到期策略写回以前的")
			assert.True(t, ti.FreeEndDelete)
			if tc.refresh < 0 {
				assert.False(t, applied, "比库里旧的读取写不进来")
				assert.Equal(t, string(v2.FreePermanent), ti.FreeValidity, "资格照旧是库里那份")
				require.NotNil(t, ti.FreeVerifiedAt)
				assert.True(t, stored.Equal(*ti.FreeVerifiedAt))
				assert.Nil(t, ti.PausePlannedAt, "不按旧读取排计划暂停：长期免费的那一份不会被暂停或删掉")
				return
			}
			assert.True(t, applied, "比库里新的读取照常写进来")
			assert.Equal(t, string(v2.FreeUntil), ti.FreeValidity, "没加进去时留着更新的读取")
			require.NotNil(t, ti.FreeVerifiedAt)
			assert.True(t, base.Add(tc.refresh).Equal(*ti.FreeVerifiedAt))
		})
	}
}

// 库里留着以前那一份较旧的读取（再推以前推过、免费结束时被删掉的种子）：标记写下这次更新的读取，加入超时留给对账时，
// 对账按这次的免费期算，不当成以前那一份的、记成不免费（#986 第 10 轮评审）。
func TestPush_MarkerWritesNewerReadingOverOlderStored(t *testing.T) {
	r := pushRig(t)
	data := roundTorrentBytes("older-stored")
	h := hashOfBytes(t, data)
	pushed := true
	dlID := r.dlID("qb")
	oldEnd := time.Now().Add(-24 * time.Hour).Truncate(time.Second)
	oldRead := time.Now().Add(-48 * time.Hour).Truncate(time.Second)
	require.NoError(t, r.db.DB.Create(&models.TorrentInfo{
		SiteName: "springsunday", TorrentID: "os", TorrentHash: &h, IsPushed: &pushed,
		DownloaderID: &dlID, DownloaderName: "qb", IsPausedBySystem: true, PauseReason: "免费期结束，自动删除（未完成）",
		IsFree: true, FreeLevel: "free", FreeValidity: string(v2.FreeUntil), FreeEndTime: &oldEnd, FreeVerifiedAt: &oldRead,
	}).Error)
	var during models.TorrentInfo
	r.dls["qb"].onAdd = func(string) { during = r.record("os") }
	r.dls["qb"].errOnAdd = map[string]error{h: errors.New("context deadline exceeded")}
	now := time.Now()
	end := now.Add(6 * time.Hour).Truncate(time.Second)
	req := keepPausedNotify(r, "os", data, "qb")
	req.Snapshot = untilSnap(now, end)

	_, err := PushTorrentToDownloader(context.Background(), req)
	require.Error(t, err)
	require.NotNil(t, during.FreeEndTime)
	assert.True(t, end.Equal(*during.FreeEndTime), "标记写下这次读到的免费期")
	after := r.record("os")
	require.NotNil(t, after.PushPendingAt, "标记留给对账")
	assert.Nil(t, StaleFreeColumns(after), "对账按这次的免费期算")
}

// 推送的资格来自调用方带的信息（没有读取时间）：标记不盖掉库里有读取时间的那份（#986 第 9 轮评审）。
func TestPush_UntimedMarkerSnapshotKeepsStoredReading(t *testing.T) {
	r := pushRig(t)
	data := roundTorrentBytes("untimed-marker")
	h := hashOfBytes(t, data)
	pushed := true
	dlID := r.dlID("qb")
	stored := time.Now().Add(-time.Minute).Truncate(time.Second)
	require.NoError(t, r.db.DB.Create(&models.TorrentInfo{
		SiteName: "springsunday", TorrentID: "um", TorrentHash: &h, IsPushed: &pushed,
		DownloaderID: &dlID, DownloaderName: "qb", DownloaderTaskID: h,
		IsFree: true, FreeLevel: "free", FreeValidity: string(v2.FreePermanent), FreeVerifiedAt: &stored,
	}).Error)
	r.dls["qb"].dupOnAdd = map[string]bool{h: true}
	var during models.TorrentInfo
	r.dls["qb"].onAdd = func(string) { during = r.record("um") }
	end := time.Now().Add(6 * time.Hour)
	req := keepPausedNotify(r, "um", data, "qb")
	req.Meta = &PushTorrentMeta{IsFree: true, FreeLevel: string(v2.DiscountFree), FreeEndTime: &end}

	res, err := PushTorrentToDownloader(context.Background(), req)
	require.NoError(t, err)
	assert.Equal(t, PushStatusDuplicate, res.Status)
	require.NotNil(t, during.PushPendingAt, "加入时标记已经写下")
	assert.Equal(t, string(v2.FreePermanent), during.FreeValidity, "没有读取时间的资格不盖掉库里的")
	require.NotNil(t, during.FreeVerifiedAt)
	assert.True(t, stored.Equal(*during.FreeVerifiedAt))
}

// 目标下载器本身不可用（没启用）：推送报错说明这次确定没有加进去。
func TestPush_TargetUnavailableIsNotAdded(t *testing.T) {
	r := pushRig(t)
	off := models.DownloaderSetting{Name: "qb-off", Type: "qbittorrent", URL: "http://127.0.0.1:1", Enabled: true}
	require.NoError(t, r.db.DB.Create(&off).Error)
	require.NoError(t, r.db.DB.Model(&off).Update("enabled", false).Error)
	_, err := PushTorrentToDownloader(context.Background(), PushTorrentRequest{
		SiteID: "springsunday", TorrentID: "off", TorrentData: roundTorrentBytes("target-off"), DownloaderID: off.ID,
		Policy: AdmissionPolicy{SourceKind: SourceKindManual, AttemptStart: time.Now()},
	})
	require.Error(t, err)
	assert.True(t, IsPushNotAdded(err))
	assert.False(t, IsPushNotAdded(errors.New("context deadline exceeded")), "分不清加没加的不算")
}

// 记录上本来就有上一次推送留下的标记（暂停加入以后记账没写成，等对账补上）：这一次加入时下载器说原来就有，标记照旧留着，
// 对账接着补上一次的记账（和预检查到时一样不动它）。
func TestPush_NotAddedKeepsEarlierMarker(t *testing.T) {
	r := pushRig(t)
	data := roundTorrentBytes("earlier-marker")
	h := hashOfBytes(t, data)
	dlID := r.dlID("qb")
	earlier := time.Now().Add(-10 * time.Minute).Truncate(time.Second)
	require.NoError(t, r.db.DB.Create(&models.TorrentInfo{
		SiteName: "springsunday", TorrentID: "em", TorrentHash: &h, DownloaderID: &dlID, DownloaderName: "qb",
		PauseOnFreeEnd: true, PushPendingAt: &earlier,
	}).Error)
	r.dls["qb"].dupOnAdd = map[string]bool{h: true}

	res, err := PushTorrentToDownloader(context.Background(), keepPausedNotify(r, "em", data, "qb"))
	require.NoError(t, err)
	assert.Equal(t, PushStatusDuplicate, res.Status)
	ti := r.record("em")
	require.NotNil(t, ti.PushPendingAt, "上一次的标记留着")
	assert.True(t, earlier.Equal(*ti.PushPendingAt))
	assert.True(t, ti.PauseOnFreeEnd)
	assert.False(t, ti.FreeEndDelete, "上一次的策略照旧")
}

// 预检查报错（下载器接口出错）：承诺到期暂停的推送不加、不写标记，错误说明这次确定没有加进去。种子其实已经在下载器里、加入又
// 按报错返回时（qBittorrent 5.2 以前重复加入回 Fails.），标记写下的策略留在那一份上还原不了。不承诺到期暂停的照旧接着加
// （#986 第 5 轮评审）。
func TestPush_PrecheckErrorStopsPausePromisedPush(t *testing.T) {
	r := pushRig(t)
	data := roundTorrentBytes("precheck-err")
	h := hashOfBytes(t, data)
	seedLiveUnmonitored(t, r, "pe", h)
	r.dls["qb"].existsErr = errors.New("connection reset")

	_, err := PushTorrentToDownloader(context.Background(), keepPausedNotify(r, "pe", data, "qb"))
	require.Error(t, err)
	assert.Contains(t, err.Error(), "检查种子存在失败")
	assert.True(t, IsPushNotAdded(err), "确定没有加进去（等免费不当成自己推送报错）")
	assert.Empty(t, r.dls["qb"].addCalls(), "查不清下载器里有没有就不加")
	ti := r.record("pe")
	assert.Nil(t, ti.PushPendingAt, "没写标记")
	assert.False(t, ti.PauseOnFreeEnd)
	assert.False(t, ti.FreeEndDelete)

	res, err := PushTorrentToDownloader(context.Background(), PushTorrentRequest{
		SiteID: "springsunday", TorrentID: "pe-manual", TorrentData: roundTorrentBytes("precheck-err-manual"), DownloaderID: r.dlID("qb"),
		Policy: AdmissionPolicy{SourceKind: SourceKindManual, AttemptStart: time.Now()},
	})
	require.NoError(t, err)
	assert.True(t, res.Success, "不承诺到期暂停：照旧接着加")
	assert.Len(t, r.dls["qb"].addCalls(), 1)
}
