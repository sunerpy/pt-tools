package internal

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/golang/mock/gomock"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/sunerpy/pt-tools/core"
	"github.com/sunerpy/pt-tools/global"
	sm "github.com/sunerpy/pt-tools/mocks"
	"github.com/sunerpy/pt-tools/models"
	"github.com/sunerpy/pt-tools/thirdpart/downloader"
)

// fakeReseeder 是假的推送前辅种：记下每次查的种子，按给定的结果回。
type fakeReseeder struct {
	res    PushReseedResult
	err    error
	calls  []PushReseedQuery
	onCall func()
	// state 是 PushReseedState 回的情况
	state PushReseedState
}

// forgetReseeder 记下推送以后让哪台下载器的列表缓存失效。
type forgetReseeder struct {
	fakeReseeder
	forgot []uint
}

func (f *forgetReseeder) ForgetPushList(id uint) { f.forgot = append(f.forgot, id) }

func (f *fakeReseeder) CheckPushReseed(_ context.Context, q PushReseedQuery) (PushReseedResult, error) {
	f.calls = append(f.calls, q)
	if f.onCall != nil {
		f.onCall()
	}
	return f.res, f.err
}

func (f *fakeReseeder) PushReseedState(context.Context, PushReseedKey) PushReseedState {
	return f.state
}

func withReseeder(t *testing.T, r PushReseeder) {
	t.Helper()
	SetPushReseeder(r)
	t.Cleanup(func() { SetPushReseeder(nil) })
}

// pushReseedSetup 建库（开着磁盘保护：推送走到闸门就会读磁盘空间，假下载器没有这个期望，调了就失败）与假下载器。
func pushReseedSetup(t *testing.T, retainHours int) (*models.TorrentDB, uint) {
	t.Helper()
	db := setupDB(t)
	t.Cleanup(func() { global.GlobalDB = nil })
	GetDiskBudget().Reset()
	t.Cleanup(func() { GetDiskBudget().Reset() })
	require.NoError(t, core.NewConfigStore(db).SaveGlobalSettings(models.SettingsGlobal{
		DownloadDir: t.TempDir(), CleanupDiskProtect: true, CleanupMinDiskSpaceGB: 5, RetainHours: retainHours,
	}))
	reuseTestDownloader(t)
	return db, seedQbitDownloader(t, "http://127.0.0.1:9")
}

func freeWatchReq(t *testing.T, dlID uint) PushTorrentRequest {
	return PushTorrentRequest{
		SiteID: "hdsky", TorrentID: "77", TorrentData: makeSizedTorrentBytes(t, "Movie.B", 4*gb), Title: "Movie.B", Tags: "watch",
		DownloaderID: dlID, Source: SourceKindFreeWatch, Meta: &PushTorrentMeta{SizeBytes: 4 * gb, HasHR: true, HRSeedTimeH: 72},
		Policy: AdmissionPolicy{SourceKind: SourceKindFreeWatch}, ReseedCheck: ReseedCheckAuto,
	}
}

// ReseedTargets：给了时推送前辅种按这几台下载器挑（网页推送选了几台时是选的全部）；没给时只有这次推送的下载器。
func TestPushReseed_Targets(t *testing.T) {
	_, dlID := pushReseedSetup(t, 48)
	f := &fakeReseeder{res: PushReseedResult{Action: PushReseedQueued, DownloaderID: 9, DownloaderName: "保种", JobID: 3, Message: "已改为辅种"}}
	withReseeder(t, f)
	req := freeWatchReq(t, dlID)
	req.ReseedTargets = []uint{dlID, 9}
	_, err := PushTorrentToDownloader(context.Background(), req)
	require.NoError(t, err)
	req = freeWatchReq(t, dlID)
	_, err = PushTorrentToDownloader(context.Background(), req)
	require.NoError(t, err)
	require.Len(t, f.calls, 2)
	assert.Equal(t, []uint{dlID, 9}, f.calls[0].TargetDownloaderIDs)
	assert.Equal(t, []uint{dlID}, f.calls[1].TargetDownloaderIDs)
}

// 改为辅种：不加入、不过磁盘闸门（钩子在 PushMutex 外），结果是 reseed_queued（Success 为假）；
// 等免费这类自己不维护记录的入口，记下带 H&R 与体积的种子记录，写原因，不加重试次数。
func TestPushReseed_Queued(t *testing.T) {
	db, dlID := pushReseedSetup(t, 48)
	f := &fakeReseeder{res: PushReseedResult{Action: PushReseedQueued, DownloaderID: 9, DownloaderName: "保种", JobID: 3, Created: true, Message: "已改为辅种：……"}}
	f.onCall = func() {
		mu := PushMutex()
		assert.True(t, mu.TryLock(), "钩子在 PushMutex 之外运行")
		mu.Unlock()
	}
	withReseeder(t, f)
	req := freeWatchReq(t, dlID)
	req.DetailID = "77"
	res, err := PushTorrentToDownloader(context.Background(), req)
	require.NoError(t, err)
	assert.Equal(t, PushStatusReseedQueued, res.Status)
	assert.False(t, res.Success)
	assert.False(t, res.Skipped)
	require.NotNil(t, res.Reseed)
	assert.Equal(t, uint(9), res.Reseed.DownloaderID)
	assert.Equal(t, "已改为辅种：……", res.Message)
	require.Len(t, f.calls, 1)
	q := f.calls[0]
	assert.Equal(t, ReseedCheckAuto, q.Mode)
	assert.Equal(t, SourceKindFreeWatch, q.Source)
	assert.Equal(t, []uint{dlID}, q.TargetDownloaderIDs)
	assert.Equal(t, "77", q.DetailID)
	assert.Equal(t, 48, q.WaitHours, "按暂存种子保留时长")
	assert.Equal(t, res.TorrentHash, q.InfoHash)
	assert.NotEmpty(t, q.TorrentData)

	var rec models.TorrentInfo
	require.NoError(t, db.DB.Where("site_name = ? AND torrent_id = ?", "hdsky", "77").First(&rec).Error)
	assert.True(t, rec.HasHR)
	assert.Equal(t, 72, rec.HRSeedTimeH)
	assert.Equal(t, 4*gb, rec.TorrentSize)
	assert.Equal(t, "已改为辅种：……", rec.LastError)
	assert.Zero(t, rec.RetryCount)
	assert.Nil(t, rec.IsPushed, "辅种成了以后才写成已推送")
	assert.Zero(t, GetDiskBudget().Reserved(), "不占磁盘预算")
}

// 改为辅种以后写种子记录失败：照常回 reseed_queued，不报推送失败（任务已经建好或认领了；报错的话入口会再去推送，
// #973 第八轮评审）。
func TestPushReseed_QueuedRecordWriteFails(t *testing.T) {
	db, dlID := pushReseedSetup(t, 0)
	f := &fakeReseeder{res: PushReseedResult{Action: PushReseedQueued, DownloaderID: 9, DownloaderName: "保种", Created: true, Message: "已改为辅种"}}
	f.onCall = func() { require.NoError(t, db.DB.Migrator().DropColumn(&models.TorrentInfo{}, "hr_seed_time_h")) }
	withReseeder(t, f)
	res, err := PushTorrentToDownloader(context.Background(), freeWatchReq(t, dlID))
	require.NoError(t, err)
	assert.Equal(t, PushStatusReseedQueued, res.Status)
	require.NotNil(t, res.Reseed)
	assert.Equal(t, uint(9), res.Reseed.DownloaderID)
	assert.NotEmpty(t, res.TorrentHash)
}

// 同一个种子在别的下载器里：skipped_elsewhere（同「已经有了」）；只改已有记录的原因，不为它新建记录。
// 在等原种子：reseed_waiting。钩子出错：推送返回错误，不写库。
func TestPushReseed_OtherActions(t *testing.T) {
	db, dlID := pushReseedSetup(t, 0)
	f := &fakeReseeder{res: PushReseedResult{Action: PushReseedElsewhere, DownloaderID: 9, Message: "同一个种子已经在下载器 保种 里，没有再推"}}
	withReseeder(t, f)
	res, err := PushTorrentToDownloader(context.Background(), freeWatchReq(t, dlID))
	require.NoError(t, err)
	assert.Equal(t, PushStatusSkippedElsewhere, res.Status)
	assert.True(t, res.Success)
	assert.True(t, res.Skipped)
	assert.Equal(t, 24, f.calls[0].WaitHours, "没设置保留时长时等 24 小时")
	var n int64
	require.NoError(t, db.DB.Model(&models.TorrentInfo{}).Count(&n).Error)
	assert.Zero(t, n, "不新建记录")

	f.res = PushReseedResult{Action: PushReseedWaiting, Message: "还没下完，等它"}
	res, err = PushTorrentToDownloader(context.Background(), freeWatchReq(t, dlID))
	require.NoError(t, err)
	assert.Equal(t, PushStatusReseedWaiting, res.Status)
	assert.False(t, res.Success)

	f.res, f.err = PushReseedResult{}, errors.New("读不到设置")
	_, err = PushTorrentToDownloader(context.Background(), freeWatchReq(t, dlID))
	assert.ErrorContains(t, err, "推送前辅种失败: 读不到设置")
	require.NoError(t, db.DB.Model(&models.TorrentInfo{}).Count(&n).Error)
	assert.Zero(t, n)
}

// 没要求查、门禁不放行、目标里已经有、没找到时：不改推送的结果。
func TestPushReseed_NotUsed(t *testing.T) {
	setupDB(t)
	t.Cleanup(func() { global.GlobalDB = nil })
	f := &fakeReseeder{}
	withReseeder(t, f)
	dl := reuseTestDownloader(t)
	// 照常推送：过磁盘闸门（空间足够）、加入
	dl.EXPECT().GetClientFreeSpace(gomock.Any()).Return(int64(1<<50), nil).AnyTimes()
	dl.EXPECT().GetIncompletePendingBytes(gomock.Any()).Return(int64(0), nil).AnyTimes()
	dl.EXPECT().GetAllTorrents().Return(nil, nil).AnyTimes()
	dl.EXPECT().AddTorrentFileEx(gomock.Any(), gomock.Any()).Return(downloader.AddTorrentResult{Success: true, Hash: "h"}, nil).Times(2)
	dlID := seedQbitDownloader(t, "http://127.0.0.1:9")

	req := freeWatchReq(t, dlID)
	req.ReseedCheck = ReseedCheckOff
	res, err := PushTorrentToDownloader(context.Background(), req)
	require.NoError(t, err)
	assert.True(t, res.Success, res.Message)
	assert.Empty(t, f.calls, "没要求查时不调用")

	req = freeWatchReq(t, dlID)
	req.TorrentID = "78"
	req.Policy.RequireFree = true // 没有快照：门禁不放行
	res, err = PushTorrentToDownloader(context.Background(), req)
	require.NoError(t, err)
	assert.False(t, res.Success)
	assert.Empty(t, f.calls, "门禁不放行时不查")

	req = freeWatchReq(t, dlID)
	req.TorrentID = "79"
	res, err = PushTorrentToDownloader(context.Background(), req)
	require.NoError(t, err)
	assert.True(t, res.Success, "没找到：照常推送")
	assert.Len(t, f.calls, 1)
}

// models 里的入口值都在 SourceKind* 里（models 不能引用 internal，只能写字面量）。
func TestReseedPushSourcesAreSourceKinds(t *testing.T) {
	kinds := []string{
		SourceKindRSS, SourceKindRSSNotify, SourceKindManual, SourceKindApp, SourceKindSubscribe, SourceKindBrush,
		SourceKindQbitCompat, SourceKindTransfer, SourceKindDownloaderAdd, SourceKindFreeWatch,
	}
	for _, s := range append(append([]string{}, models.ReseedPushSources...), models.ReseedPushDefaultSources...) {
		assert.True(t, slices.Contains(kinds, s), s)
	}
	for _, s := range models.ReseedPushDefaultSources {
		assert.True(t, slices.Contains(models.ReseedPushSources, s), "默认的来源都允许："+s)
	}
}

// 等原种子下完最多几个小时：按保留时长，没设置时 24，最多 7 天。
func TestPushReseedWaitHours(t *testing.T) {
	db := setupDB(t)
	t.Cleanup(func() { global.GlobalDB = nil })
	for _, c := range []struct{ retain, want int }{{0, 24}, {48, 48}, {1000, 168}} {
		require.NoError(t, db.DB.Model(&models.SettingsGlobal{}).Where("1 = 1").Update("retain_hours", c.retain).Error)
		assert.Equal(t, c.want, PushReseedWaitHours(), c.retain)
	}
	assert.True(t, PushReseedState{Result: "active"}.Pending())
	assert.True(t, PushReseedState{Result: "waiting"}.Pending())
	assert.False(t, PushReseedState{Result: "waiting", Ready: true}.Pending())
	assert.False(t, PushReseedState{Result: "done"}.Pending())
	assert.False(t, PushReseedStateOf(context.Background(), PushReseedKey{Site: "hdsky", Hash: "h"}).Pending(), "没接上时是零值")
}

// 只查不辅种（刷流）查到已有这份数据：skipped_same_data（同「已经有了」，Success、Skipped 为真），不加入、不写记录。
func TestPushReseed_SameData(t *testing.T) {
	db, dlID := pushReseedSetup(t, 0)
	f := &fakeReseeder{res: PushReseedResult{Action: PushReseedSameData, DownloaderID: 9, Message: "下载器 保种 里已有文件完全相同的种子「A」，不收"}}
	withReseeder(t, f)
	req := freeWatchReq(t, dlID)
	req.Policy.SourceKind, req.Source, req.ReseedCheck = SourceKindBrush, SourceKindBrush, ReseedCheckSkip
	res, err := PushTorrentToDownloader(context.Background(), req)
	require.NoError(t, err)
	assert.Equal(t, PushStatusSkippedSameData, res.Status)
	assert.True(t, res.Success)
	assert.True(t, res.Skipped)
	assert.Equal(t, "下载器 保种 里已有文件完全相同的种子「A」，不收", res.Message)
	require.Len(t, f.calls, 1)
	assert.Equal(t, ReseedCheckSkip, f.calls[0].Mode)
	var n int64
	require.NoError(t, db.DB.Model(&models.TorrentInfo{}).Count(&n).Error)
	assert.Zero(t, n, "不新建记录")

	// 同一个站内编号已经有别的入口（订阅）推过的记录：刷流不收时不把原因写进它（#933 刷流评审）
	pushed := true
	other := models.TorrentInfo{SiteName: "hdsky", TorrentID: "77", Title: "订阅推的", DownloadSource: SourceKindSubscribe, IsPushed: &pushed}
	require.NoError(t, db.DB.Create(&other).Error)
	f.res = PushReseedResult{Action: PushReseedElsewhere, DownloaderID: 9, Message: "同一个种子已经在下载器 保种 里，没有再推"}
	res, err = PushTorrentToDownloader(context.Background(), req)
	require.NoError(t, err)
	assert.Equal(t, PushStatusSkippedElsewhere, res.Status)
	var got models.TorrentInfo
	require.NoError(t, db.DB.First(&got, other.ID).Error)
	assert.Empty(t, got.LastError, "别的入口的记录不写")
}

// 用户选了改为辅种（Force）：改为辅种时 reseed_queued；没找到时 reseed_missed（不推、不过磁盘闸门）；没接上时也是 reseed_missed。
func TestPushReseed_Force(t *testing.T) {
	_, dlID := pushReseedSetup(t, 0)
	f := &fakeReseeder{res: PushReseedResult{Action: PushReseedQueued, DownloaderID: 9, DownloaderName: "保种", Created: true, Message: "已改为辅种：……"}}
	withReseeder(t, f)
	req := freeWatchReq(t, dlID)
	req.Policy.SourceKind, req.Source, req.ReseedCheck = SourceKindManual, "", ReseedCheckForce
	res, err := PushTorrentToDownloader(context.Background(), req)
	require.NoError(t, err)
	assert.Equal(t, PushStatusReseedQueued, res.Status)
	require.Len(t, f.calls, 1)
	assert.Equal(t, ReseedCheckForce, f.calls[0].Mode)

	f.res = PushReseedResult{}
	req.TorrentID = "78"
	res, err = PushTorrentToDownloader(context.Background(), req)
	require.NoError(t, err)
	assert.Equal(t, PushStatusReseedMissed, res.Status)
	assert.False(t, res.Success)
	assert.Nil(t, res.Reseed)
	assert.Contains(t, res.Message, "没有找到文件完全相同、已经下完的种子")
	assert.Zero(t, GetDiskBudget().Reserved(), "没过磁盘闸门")

	SetPushReseeder(nil)
	req.TorrentID = "79"
	res, err = PushTorrentToDownloader(context.Background(), req)
	require.NoError(t, err)
	assert.Equal(t, PushStatusReseedMissed, res.Status)
	assert.Equal(t, "推送前辅种没有启动，这次没有推送", res.Message)
}

// 只看（Ask）：PreviewPushReseed 按种子文件算 info hash、模式是 Ask；种子文件坏了报错；没接上时是零值。
// 推送请求里带 Ask 等于不查（推送照常走，不调钩子）。
func TestPreviewPushReseed(t *testing.T) {
	setupDB(t)
	t.Cleanup(func() { global.GlobalDB = nil })
	res, err := PreviewPushReseed(context.Background(), PushReseedQuery{TorrentData: []byte("x")})
	require.NoError(t, err)
	assert.Equal(t, PushReseedNone, res.Action, "没接上")

	f := &fakeReseeder{res: PushReseedResult{Action: PushReseedFound, SourceComplete: true}}
	withReseeder(t, f)
	data := makeSizedTorrentBytes(t, "Movie.C", gb)
	res, err = PreviewPushReseed(context.Background(), PushReseedQuery{Source: SourceKindManual, SiteID: "hdsky", TorrentData: data})
	require.NoError(t, err)
	assert.Equal(t, PushReseedFound, res.Action)
	require.Len(t, f.calls, 1)
	assert.Equal(t, ReseedCheckAsk, f.calls[0].Mode)
	assert.Len(t, f.calls[0].InfoHash, 40)
	assert.Equal(t, strings.ToLower(f.calls[0].InfoHash), f.calls[0].InfoHash)
	_, err = PreviewPushReseed(context.Background(), PushReseedQuery{TorrentData: []byte("not a torrent")})
	assert.ErrorContains(t, err, "种子文件无法解析")
}

// 推送请求里带只看（Ask）等于不查：照常推送，不调钩子。
func TestPushReseed_AskInPushIsOff(t *testing.T) {
	setupDB(t)
	t.Cleanup(func() { global.GlobalDB = nil })
	f := &fakeReseeder{res: PushReseedResult{Action: PushReseedFound}}
	withReseeder(t, f)
	dl := reuseTestDownloader(t)
	dl.EXPECT().GetClientFreeSpace(gomock.Any()).Return(int64(1<<50), nil).AnyTimes()
	dl.EXPECT().GetIncompletePendingBytes(gomock.Any()).Return(int64(0), nil).AnyTimes()
	dl.EXPECT().GetAllTorrents().Return(nil, nil).AnyTimes()
	dl.EXPECT().AddTorrentFileEx(gomock.Any(), gomock.Any()).Return(downloader.AddTorrentResult{Success: true, Hash: "h"}, nil).Times(1)
	dlID := seedQbitDownloader(t, "http://127.0.0.1:9")
	req := freeWatchReq(t, dlID)
	req.ReseedCheck = ReseedCheckAsk
	res, err := PushTorrentToDownloader(context.Background(), req)
	require.NoError(t, err)
	assert.True(t, res.Success, res.Message)
	assert.Empty(t, f.calls)
}

// 推送前辅种的任务正在把这个种子加进目标下载器（数据就在目标里，校验中）：目标里看到它不当成已经有了、不认领，回 reseed_queued；
// 任务在别的下载器、不在进行中，或者入口没要求查时照旧按已经有了处理（#933 第二轮评审）。
func TestPushReseed_TargetHasJobTorrent(t *testing.T) {
	_, dlID := pushReseedSetup(t, 0)
	dl := sm.NewMockDownloader(gomock.NewController(t))
	dl.EXPECT().Close().Return(nil).AnyTimes()
	dl.EXPECT().CheckTorrentExists(gomock.Any()).Return(true, nil).AnyTimes()
	t.Cleanup(SwapPushDownloaderFactory(func(models.DownloaderSetting) (downloader.Downloader, error) { return dl, nil }))
	f := &fakeReseeder{state: PushReseedState{Result: "active", DownloaderID: dlID, DownloaderName: "qb", Message: "已在下载器 qb 里辅种（任务 3）"}}
	withReseeder(t, f)

	res, err := PushTorrentToDownloader(context.Background(), freeWatchReq(t, dlID))
	require.NoError(t, err)
	assert.Equal(t, PushStatusReseedQueued, res.Status)
	assert.False(t, res.Success)
	assert.Equal(t, "已在下载器 qb 里辅种（任务 3）", res.Message)
	require.NotNil(t, res.Reseed)
	assert.Equal(t, dlID, res.Reseed.DownloaderID)
	assert.Empty(t, f.calls, "不用再查")

	// 网页上选了改为辅种（Force）也一样
	force := freeWatchReq(t, dlID)
	force.Policy.SourceKind, force.Source, force.ReseedCheck = SourceKindManual, "", ReseedCheckForce
	res, err = PushTorrentToDownloader(context.Background(), force)
	require.NoError(t, err)
	assert.Equal(t, PushStatusReseedQueued, res.Status)

	for name, mod := range map[string]func(r *PushTorrentRequest){
		"任务在别的下载器": func(*PushTorrentRequest) { f.state.DownloaderID = dlID + 100 },
		"任务结束了":    func(*PushTorrentRequest) { f.state = PushReseedState{Result: "failed", DownloaderID: dlID} },
		"入口没要求查":   func(r *PushTorrentRequest) { f.state.Result, r.ReseedCheck = "active", ReseedCheckOff },
		// 刷流只查不辅种：照旧是「已经有了」（跳过这个种子），不回 reseed_queued（刷流会当成推送被拒绝、停下这一轮）
		"刷流只查不辅种": func(r *PushTorrentRequest) {
			r.Policy.SourceKind, r.Source, r.ReseedCheck = SourceKindBrush, SourceKindBrush, ReseedCheckSkip
		},
		"推送请求里只看等于不查": func(r *PushTorrentRequest) { r.ReseedCheck = ReseedCheckAsk },
	} {
		f.state = PushReseedState{Result: "active", DownloaderID: dlID}
		req := freeWatchReq(t, dlID)
		mod(&req)
		res, err := PushTorrentToDownloader(context.Background(), req)
		require.NoError(t, err, name)
		assert.Equal(t, PushStatusDuplicate, res.Status, name)
		assert.True(t, res.Skipped, name)
	}
}
