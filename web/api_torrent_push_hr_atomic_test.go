package web

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/sunerpy/pt-tools/global"
	"github.com/sunerpy/pt-tools/internal"
	"github.com/sunerpy/pt-tools/models"
	v2 "github.com/sunerpy/pt-tools/site/v2"
	"github.com/sunerpy/pt-tools/thirdpart/downloader/qbit"
)

// 第一台写入已推送时就要有保护，下一台可能要等很久；不能等最后一台返回后才单独补写。
func TestWebHRAtomicPerDownloader(t *testing.T) {
	prev := global.GlobalDB
	t.Cleanup(func() { global.GlobalDB = prev })
	server, db := newHRPushServer(t)
	mock := qbitMockServer(t)
	t.Cleanup(mock.Close)
	require.NoError(t, db.Create(&models.DownloaderSetting{Name: "qb2", Type: "qbittorrent", URL: mock.URL, Enabled: true}).Error)
	require.NoError(t, db.Exec("CREATE TABLE writes (dl INTEGER, hr INTEGER, hours INTEGER)").Error)
	require.NoError(t, db.Exec(`CREATE TRIGGER record_push AFTER UPDATE OF is_pushed ON torrent_infos WHEN NEW.is_pushed
		BEGIN INSERT INTO writes VALUES (NEW.downloader_id, NEW.has_hr, NEW.hr_seed_time_h); END`).Error)
	req := httptest.NewRequest(http.MethodPost, "/api/v2/torrents/push", nil)
	resp := server.processTorrentPush(req, TorrentPushRequest{
		DownloadURL: "/api/site/hdsky/torrent/41/download", DownloaderIDs: []uint{1, 2}, HasHR: true,
	})
	require.True(t, resp.Success, resp.Message)
	var writes []struct{ DL, HR, Hours int }
	require.NoError(t, db.Table("writes").Order("rowid").Find(&writes).Error)
	require.Len(t, writes, 2)
	for i, w := range writes {
		assert.Equal(t, i+1, w.DL)
		assert.Equal(t, 1, w.HR)
		assert.Equal(t, 72, w.Hours)
	}
	got := pushedRecord(t, db, "41")
	assert.Empty(t, got.FreeValidity, "只记 H&R，不生成优惠快照")
	assert.Nil(t, got.FreeVerifiedAt)
}

// 下载器已经收下，写成功记录失败时，也不能把已知有 H&R 的种子当成无考核。
func TestWebHRPendingSurvivesAccountingFailure(t *testing.T) {
	prev := global.GlobalDB
	t.Cleanup(func() { global.GlobalDB = prev })
	server, db := newHRPushServer(t)
	require.NoError(t, db.Exec(`CREATE TRIGGER fail_accounting BEFORE UPDATE OF is_pushed ON torrent_infos
		BEGIN SELECT RAISE(ABORT, 'write failed'); END`).Error)
	req := httptest.NewRequest(http.MethodPost, "/api/v2/torrents/push", nil)
	resp := server.processTorrentPush(req, TorrentPushRequest{
		DownloadURL: "/api/site/hdsky/torrent/43/download", DownloaderIDs: []uint{1}, HasHR: true,
	})
	require.True(t, resp.Success, resp.Message)
	got := pushedRecord(t, db, "43")
	assert.True(t, got.HRUnverified)
	assert.False(t, got.HasHR, "成功记账回滚，不再从网页单独补写")
}

func TestWebHRAtomicReseedRecord(t *testing.T) {
	prev := global.GlobalDB
	t.Cleanup(func() { global.GlobalDB = prev })
	e := newReseedPushEnv(t)
	db := global.GlobalDB.DB
	require.NoError(t, db.Exec(`CREATE TRIGGER check_push_hr BEFORE INSERT ON torrent_infos WHEN NOT NEW.has_hr
		BEGIN SELECT RAISE(ABORT, 'H&R missing at creation'); END`).Error)
	e.f.res = internal.PushReseedResult{Action: internal.PushReseedQueued, DownloaderID: e.dlID, JobID: 15, Message: "已改为辅种"}
	req := httptest.NewRequest(http.MethodPost, "/api/v2/torrents/push", nil)
	out := e.server.processTorrentPush(req, TorrentPushRequest{
		DownloadURL: "/api/site/hdsky/torrent/42/download", DownloaderIDs: []uint{e.dlID}, HasHR: true, Reseed: pushReseedChoose,
	})
	require.True(t, out.Success, out.Message)
	assert.True(t, pushedRecord(t, db, "42").HasHR)
}

type ourBitsHRSearch struct {
	*fakeV2Site
	results []v2.TorrentItem
}

type activeHRReseeder struct{ fakePushReseeder }

func (*activeHRReseeder) PushReseedState(context.Context, internal.PushReseedKey) internal.PushReseedState {
	return internal.PushReseedState{Result: "active", DownloaderID: 1}
}

func TestWebHRActiveReseed(t *testing.T) {
	prev := global.GlobalDB
	t.Cleanup(func() { global.GlobalDB = prev })
	server, db := newHRPushServer(t)
	mock := qbitStateServer(t, true, false)
	t.Cleanup(mock.Close)
	require.NoError(t, db.Model(&models.DownloaderSetting{}).Where("id = 1").Update("url", mock.URL).Error)
	internal.SetPushReseeder(&activeHRReseeder{})
	t.Cleanup(func() { internal.SetPushReseeder(nil) })
	hash, err := qbit.ComputeTorrentHash(minimalTorrentBytes(4096))
	require.NoError(t, err)
	require.NoError(t, db.Create(&models.TorrentInfo{SiteName: "hdsky", TorrentID: "21", TorrentHash: &hash, Title: "原任务", DownloadSource: "rss"}).Error)
	push := func() TorrentPushResponse {
		return server.processTorrentPush(httptest.NewRequest(http.MethodPost, "/api/v2/torrents/push", nil), TorrentPushRequest{
			DownloadURL: "/api/site/hdsky/torrent/21/download", DownloaderIDs: []uint{1}, HasHR: true, Reseed: pushReseedChoose,
		})
	}
	require.True(t, push().Success)
	assert.True(t, pushedRecord(t, db, "21").HasHR)
	assert.Equal(t, 72, pushedRecord(t, db, "21").HRSeedTimeH)
	assert.Equal(t, "rss", pushedRecord(t, db, "21").DownloadSource)
	assert.Equal(t, "原任务", pushedRecord(t, db, "21").Title)
	require.NoError(t, db.Model(&models.TorrentInfo{}).Where("torrent_id = '21'").UpdateColumn("hr_seed_time_h", 168).Error)
	require.True(t, push().Success)
	assert.Equal(t, 168, pushedRecord(t, db, "21").HRSeedTimeH, "已知保护时长不能缩短")
	require.NoError(t, db.Model(&models.TorrentInfo{}).Where("torrent_id = '21'").UpdateColumn("has_hr", false).Error)
	require.NoError(t, db.Exec(`CREATE TRIGGER fail_mark BEFORE UPDATE OF has_hr ON torrent_infos
		BEGIN SELECT RAISE(ABORT, 'write failed'); END`).Error)
	assert.False(t, push().Success, "已有辅种任务补标失败不能返回成功")
}

func (s *ourBitsHRSearch) Search(context.Context, v2.SearchQuery) ([]v2.TorrentItem, error) {
	return s.results, nil
}

// 升级后只有确实搜索了同一个种子、推送到已有它的下载器，才用站点结果解除待核实。
func TestWebHRVerifyLegacyOnDuplicate(t *testing.T) {
	prev := global.GlobalDB
	t.Cleanup(func() { global.GlobalDB = prev })
	server, db := newHRPushServer(t)
	mock := qbitStateServer(t, true, false)
	t.Cleanup(mock.Close)
	require.NoError(t, db.Model(&models.DownloaderSetting{}).Where("id = 1").Update("url", mock.URL).Error)
	require.NoError(t, db.AutoMigrate(&models.TorrentInfoArchive{}, &models.RSSSubscription{}))
	require.NoError(t, db.Create(&models.SiteSetting{Name: "ourbits", AuthMethod: "cookie", Enabled: true}).Error)
	data := minimalTorrentBytes(4096)
	hash, err := qbit.ComputeTorrentHash(data)
	require.NoError(t, err)
	site := &ourBitsHRSearch{fakeV2Site: &fakeV2Site{id: "ourbits", name: "OurBits", data: data}}
	withOrchestrator(t, site)
	pushed, other := true, "another"
	require.NoError(t, db.Create(&models.TorrentInfo{SiteName: "ourbits", TorrentID: "17", TorrentHash: &hash, IsPushed: &pushed}).Error)
	for _, h := range []string{hash, other} {
		require.NoError(t, db.Create(&models.TorrentInfoArchive{SiteName: "ourbits", TorrentID: "17", TorrentHash: &h, IsPushed: &pushed}).Error)
	}
	previous := "previous"
	require.NoError(t, db.Create(&models.TorrentInfoArchive{
		SiteName: "ourbits", TorrentID: "17", TorrentHash: &previous, IsPushed: &pushed, HasHR: true, HRSeedTimeH: 168,
	}).Error)
	sm := models.NewSchemaManager(db, "test")
	require.NoError(t, sm.EnsureSchemaVersionTable())
	require.NoError(t, sm.RecordVersion(17, "v1.5.0"))
	require.NoError(t, sm.RunMigrations())
	push := func() {
		t.Helper()
		req := httptest.NewRequest(http.MethodPost, "/api/v2/torrents/push", strings.NewReader(
			`{"downloadUrl":"/api/site/ourbits/torrent/17/download","downloaderIds":[1]}`,
		))
		out := httptest.NewRecorder()
		server.apiTorrentPush(out, req)
		require.Equal(t, http.StatusOK, out.Code)
		var resp TorrentPushResponse
		require.NoError(t, json.Unmarshal(out.Body.Bytes(), &resp))
		require.True(t, resp.Success, resp.Message)
		require.Len(t, resp.Results, 1)
		require.True(t, resp.Results[0].Skipped)
	}
	check := func(unverified bool) {
		t.Helper()
		for _, m := range []any{&models.TorrentInfo{}, &models.TorrentInfoArchive{}} {
			var count int64
			require.NoError(t, db.Model(m).Where("torrent_hash = ? AND hr_unverified = ?", hash, unverified).Count(&count).Error)
			assert.EqualValues(t, 1, count)
		}
	}
	push()
	check(true)
	search := func(h string, hr bool) {
		t.Helper()
		searchOrchestrator.ClearCache()
		site.results = []v2.TorrentItem{{ID: "17", SourceSite: "ourbits", Title: "test", InfoHash: h, HasHR: hr}}
		req := httptest.NewRequest(http.MethodPost, "/api/v2/search/multi", strings.NewReader(`{"keyword":"test","sites":["ourbits"]}`))
		out := httptest.NewRecorder()
		server.apiMultiSiteSearch(out, req)
		require.Equal(t, http.StatusOK, out.Code)
		require.Contains(t, out.Body.String(), `"id":"17"`)
		_, hit := searchOrchestrator.CachedTorrent("ourbits", "17")
		require.True(t, hit)
	}
	search(other, false)
	push()
	check(true)
	search("", false) // NexusPHP 列表没有 hash，核对实际下载的种子文件
	push()
	check(false)
	var mismatch int64
	require.NoError(t, db.Model(&models.TorrentInfoArchive{}).Where("torrent_hash = ? AND hr_unverified", other).Count(&mismatch).Error)
	assert.EqualValues(t, 1, mismatch)
	search(hash, true)
	push()
	var kept models.TorrentInfoArchive
	require.NoError(t, db.Where("torrent_hash = ?", previous).First(&kept).Error)
	assert.Equal(t, 168, kept.HRSeedTimeH, "不同哈希的已知保护不改")
	search(hash, false)
	push()
	var marked int64
	require.NoError(t, db.Model(&models.TorrentInfo{}).Where("torrent_hash = ? AND has_hr", hash).Count(&marked).Error)
	assert.EqualValues(t, 1, marked, "缓存未标不能清掉已经确认的 H&R")
	// 同编号换种，归档有当前哈希时只补归档，不能把另一份活动记录当成同一份。
	require.NoError(t, db.Model(&models.TorrentInfo{}).Where("torrent_id = ?", "17").
		Updates(map[string]any{"torrent_hash": "another-task", "has_hr": false}).Error)
	search(hash, true)
	push()
	var active models.TorrentInfo
	require.NoError(t, db.First(&active).Error)
	assert.False(t, active.HasHR)
}
