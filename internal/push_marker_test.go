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
)

// seedLiveUnmonitored 记一条下载器 qb 里已有、不受到期监控、免费期已经过了的种子记录（例如 App 按缓存里免费的搜索结果推的）。
func seedLiveUnmonitored(t *testing.T, r *rssRig, id, hash string) models.TorrentInfo {
	t.Helper()
	pushed := true
	dlID := r.dlID("qb")
	ended := time.Now().Add(-2 * time.Hour).Truncate(time.Second)
	rec := models.TorrentInfo{
		SiteName: "springsunday", TorrentID: id, TorrentHash: &hash, IsPushed: &pushed,
		DownloaderID: &dlID, DownloaderName: "qb", DownloaderTaskID: hash,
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

			ti := r.record("live")
			assert.Nil(t, ti.PushPendingAt)
			assert.False(t, ti.PauseOnFreeEnd, "原来不受到期监控：照旧")
			assert.False(t, ti.FreeEndDelete)
			assert.Nil(t, ti.SourceRSSID, "所有者 RSS 照旧（没有）")
			require.NotNil(t, ti.DownloaderID)
			assert.Equal(t, *before.DownloaderID, *ti.DownloaderID, "记录照旧指着原来那一台")
			assert.Equal(t, "qb", ti.DownloaderName)
			assert.Equal(t, before.FreeValidity, ti.FreeValidity, "资格照旧")
			assert.True(t, ti.IsFree)
			require.NotNil(t, ti.FreeEndTime)
			assert.True(t, before.FreeEndTime.Equal(*ti.FreeEndTime))
			assert.Empty(t, ti.FreeStatusSource)
			if tc.reject {
				assert.Contains(t, ti.LastError, "409", "加入失败的原因照常记下")
			}
			var monitored int64
			require.NoError(t, r.db.DB.Model(&models.TorrentInfo{}).Where("id = ? AND pause_on_free_end = ?", ti.ID, true).Count(&monitored).Error)
			assert.Zero(t, monitored, "免费结束的监控不看它")
		})
	}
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

// 预检查报错（下载器接口出错）：承诺到期暂停的推送不加、不写标记。种子其实已经在下载器里、加入又按报错返回时
// （qBittorrent 5.2 以前重复加入回 Fails.），标记写下的策略留在那一份上还原不了。不承诺到期暂停的照旧接着加（#986 第 5 轮评审）。
func TestPush_PrecheckErrorStopsPausePromisedPush(t *testing.T) {
	r := pushRig(t)
	data := roundTorrentBytes("precheck-err")
	h := hashOfBytes(t, data)
	seedLiveUnmonitored(t, r, "pe", h)
	r.dls["qb"].existsErr = errors.New("connection reset")

	_, err := PushTorrentToDownloader(context.Background(), keepPausedNotify(r, "pe", data, "qb"))
	require.Error(t, err)
	assert.Contains(t, err.Error(), "检查种子存在失败")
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
