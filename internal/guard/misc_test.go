package guard

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/sunerpy/pt-tools/core"
	"github.com/sunerpy/pt-tools/models"
	"github.com/sunerpy/pt-tools/thirdpart/downloader"
)

// 没装保护（nil）时各方法一律放行或什么也不做；进程里的保护可以换上、换回。
func TestNilGuardAndDefault(t *testing.T) {
	var g *Guard
	ctx := context.Background()
	assert.NoError(t, g.Load(ctx))
	release, err := g.HoldStart(ctx, "hdsky", TorrentRef{DownloaderID: 1, InfoHash: "aa"})
	require.NoError(t, err)
	release()
	assert.Nil(t, g.TrippedSites())
	assert.Equal(t, core.DefaultRatioGuardSettings(), g.Settings())
	_, err = g.Status(ctx)
	assert.Error(t, err)
	_, err = g.Resume(ctx, "hdsky", ResumeOptions{})
	assert.Error(t, err)
	sites, err := g.ActiveSites(ctx)
	assert.NoError(t, err)
	assert.Nil(t, sites)
	_, ok := g.LastSampleAt(ctx, "hdsky")
	assert.False(t, ok)
	assert.NoError(t, g.Prune(ctx))
	g.Reconcile(ctx)

	e := newEnv(t)
	restore := SwapDefault(e.g)
	assert.Same(t, e.g, Default())
	restore()
	assert.Nil(t, Default())
	SetDefault(e.g)
	t.Cleanup(func() { SetDefault(nil) })
	assert.Same(t, e.g, Default())
	_, err = e.g.Resume(ctx, " ", ResumeOptions{})
	assert.Error(t, err, "站点不能为空")
}

func TestSmallHelpers(t *testing.T) {
	assert.Equal(t, "unknown", Actor{}.String())
	assert.Equal(t, "web", Actor{Channel: "web"}.String())
	assert.Equal(t, "admin", Actor{User: "admin"}.String())
	assert.Equal(t, "web:admin", Actor{Channel: "web", User: "admin"}.String())
	assert.Equal(t, "计费下载异常", SignalLabel(SignalBillable))
	assert.Equal(t, "分享率异常下降", SignalLabel(SignalRatioDrop))
	assert.Equal(t, "x", SignalLabel("x"))
	assert.Equal(t, "∞", ratioText(-1))
	assert.Equal(t, "1.50", ratioText(1.5))
	assert.Equal(t, "分享", truncate("分享率", 2))
	assert.Equal(t, "hdsky", DisplayName("hdsky"), "测试里没有注册站点定义：原样返回")
	be := &BlockedError{Site: "hdsky"}
	assert.Equal(t, BlockedMessage("hdsky"), be.Error())
	assert.True(t, errors.Is(be, ErrBlocked))
	assert.Equal(t, "qb: 连不上", DownloaderError{Name: "qb", Err: errors.New("连不上")}.Error())
	assert.Empty(t, parseIDs("坏的"))
	assert.Contains(t, resumeMessage(ResumeResult{Site: "hdsky", ResumeTorrents: true, Pending: 1, Gone: 2}), "2 个种子已不在下载器里")
	assert.Contains(t, resumeMessage(ResumeResult{Site: "hdsky", Kept: 3}), "3 个种子保持暂停")

	// 设置读不出来时按默认设置；没有下载器、删除锁时当作空的
	g := New(Config{Settings: func() (core.RatioGuardSettings, error) { return core.RatioGuardSettings{}, errors.New("坏了") }})
	assert.Equal(t, core.DefaultRatioGuardSettings(), g.Settings())
	dls, failed, err := g.downloaders(context.Background())
	assert.Nil(t, dls)
	assert.Nil(t, failed)
	assert.NoError(t, err)
	unlock, err := g.lockRemoval(context.Background())
	require.NoError(t, err)
	unlock()
}

// 分享率下降触发时，通知里的阈值是百分比；没有通知服务时不发。
func TestTrip_RatioDropNotice(t *testing.T) {
	e := newEnv(t)
	e.save("hdsky", 30*gib, 20*gib)
	e.advance(24 * time.Hour)
	e.save("hdsky", 31*gib, 30*gib)
	notes := e.notifier.all()
	require.Len(t, notes, 1)
	assert.Equal(t, SignalRatioDrop, notes[0].Event.Fields["signal"])
	assert.Equal(t, "15%", notes[0].Event.Fields["threshold"])
	assert.Contains(t, notes[0].Text, "分享率异常下降")
	assert.Contains(t, notes[0].Text, "这个站点没有在下载的种子")

	g := New(Config{DB: e.db})
	g.send(context.Background(), Notice{Kind: NoticeTripped})
	failing := New(Config{DB: e.db, Notifier: errNotifier{}})
	failing.send(context.Background(), Notice{Kind: NoticeTripped, Site: "hdsky"})
}

type errNotifier struct{}

func (errNotifier) Notify(context.Context, Notice) error { return errors.New("通道都停用了") }

// 删除锁拿不到、下载器列表读不出来、某台下载器列不出种子：这次不暂停（留到对账），通知写明没读到。
func TestPause_LockAndListFailures(t *testing.T) {
	e := newEnv(t)
	dl := e.dl(1)
	dl.put(downloader.Torrent{InfoHash: "aaaa", Tracker: tracker("hdsky")})
	e.tripBox()
	require.Equal(t, models.RatioGuardRowPaused, e.pausedRows("hdsky")["aaaa"])

	lockFail := New(Config{DB: e.db, LockRemoval: func(context.Context) (func(), error) { return nil, context.DeadlineExceeded }})
	out := lockFail.pauseSite(context.Background(), "hdsky")
	assert.Equal(t, []string{"删除锁"}, out.unreachable)
	assert.Equal(t, 1, out.paused, "照暂停表数")
	lockFail.reconcile(context.Background(), []string{"hdsky"})
	res := lockFail.resumeSite(context.Background(), "hdsky")
	assert.Zero(t, res.resumed)

	listFail := New(Config{DB: e.db, Downloaders: func(context.Context) ([]Downloader, []DownloaderError, error) {
		return nil, nil, errors.New("库坏了")
	}})
	out = listFail.pauseSite(context.Background(), "hdsky")
	assert.Equal(t, []string{"全部下载器"}, out.unreachable)
	listFail.reconcile(context.Background(), []string{"hdsky"})
	listFail.resumeSite(context.Background(), "hdsky")
	upd, missing, err := listFail.readLedger(context.Background(), e.clock())
	require.NoError(t, err)
	assert.Empty(t, upd.marks)
	assert.Equal(t, []string{"全部下载器"}, missing)

	// 下载器列不出种子：扫描留到对账；台账这台不推进（连续不完整超过 6 小时以后才按读到的数据判断、触发）
	e2 := newEnv(t)
	broken := e2.dl(1)
	broken.put(downloader.Torrent{InfoHash: "bbbb", Tracker: tracker("hdsky")})
	e2.save("hdsky", 50*tib, 10*tib)
	broken.listErr = errors.New("401")
	e2.advance(17 * time.Hour)
	e2.save("hdsky", 50*tib, 10*tib+100*gib)
	e2.advance(7 * time.Hour)
	e2.save("hdsky", 50*tib, 10*tib+1434*gib)
	assert.Empty(t, e2.pausedRows("hdsky"))
	notes := e2.notifier.all()
	require.Len(t, notes, 1)
	assert.Contains(t, notes[0].Text, "没读到 qb")
	assert.Contains(t, notes[0].Text, "有下载器连续 6 小时没读到，按读到的数据判断（没读到：qb）")
	assert.Equal(t, "[]", e2.state("hdsky").PauseScanned)

	// 对账时下载器连不上：暂停表的行保持原样，写明原因
	broken.mu.Lock()
	broken.listErr = nil
	broken.mu.Unlock()
	e2.g.Reconcile(context.Background())
	assert.Equal(t, models.RatioGuardRowPaused, e2.pausedRows("hdsky")["bbbb"])
	e2.setDown(1, true)
	broken.setState("bbbb", downloader.TorrentDownloading)
	require.NoError(t, e2.db.Model(&models.RatioGuardPaused{}).Where("info_hash = ?", "bbbb").Update("state", models.RatioGuardRowPausing).Error)
	e2.g.Reconcile(context.Background())
	var row models.RatioGuardPaused
	require.NoError(t, e2.db.Where("info_hash = ?", "bbbb").First(&row).Error)
	assert.Equal(t, models.RatioGuardRowPausing, row.State)
	assert.Equal(t, unreachableText, row.LastError)
	_, err = e2.g.Resume(context.Background(), "hdsky", ResumeOptions{ResumeTorrents: true})
	require.NoError(t, err)
	require.NoError(t, e2.db.Where("info_hash = ?", "bbbb").First(&row).Error)
	assert.Equal(t, models.RatioGuardRowResuming, row.State, "下载器连不上：留到对账再开始")
}

// 清理：7 天以前就结束了的暂停表行删掉，还在进行的不删；7 天没见到的台账标记删掉。
func TestPrune_PausedRowsAndMarks(t *testing.T) {
	e := newEnv(t)
	old := e.clock().Add(-8 * 24 * time.Hour)
	recent := e.clock().Add(-time.Hour)
	for i, r := range []models.RatioGuardPaused{
		{Site: "hdsky", DownloaderID: 1, InfoHash: "a1", State: models.RatioGuardRowResumed, UpdatedAt: old},
		{Site: "hdsky", DownloaderID: 1, InfoHash: "a2", State: models.RatioGuardRowGone, UpdatedAt: recent},
		{Site: "hdsky", DownloaderID: 1, InfoHash: "a3", State: models.RatioGuardRowPaused, UpdatedAt: old},
	} {
		require.NoError(t, e.db.Create(&r).Error, i)
		require.NoError(t, e.db.Model(&models.RatioGuardPaused{}).Where("id = ?", r.ID).UpdateColumn("updated_at", r.UpdatedAt).Error)
	}
	require.NoError(t, e.db.Create(&models.RatioGuardTorrentMark{DownloaderID: 1, InfoHash: "m1", SeenAt: old}).Error)
	require.NoError(t, e.db.Create(&models.RatioGuardTorrentMark{DownloaderID: 1, InfoHash: "m2", SeenAt: recent}).Error)
	require.NoError(t, e.g.Prune(context.Background()))
	rows := e.pausedRows("hdsky")
	assert.NotContains(t, rows, "a1")
	assert.Contains(t, rows, "a2")
	assert.Contains(t, rows, "a3", "还在暂停的不删")
	var n int64
	require.NoError(t, e.db.Model(&models.RatioGuardTorrentMark{}).Count(&n).Error)
	assert.EqualValues(t, 1, n)
}

// 在等的等免费也算下载入口。
func TestActiveSites_FreeWatch(t *testing.T) {
	e := newEnv(t)
	require.NoError(t, e.db.Create(&models.FreeWatch{SiteName: "mteam", TorrentID: "1", Status: models.FreeWatchWatching}).Error)
	require.NoError(t, e.db.Create(&models.FreeWatch{SiteName: "hdtime", TorrentID: "2", Status: models.FreeWatchPushed}).Error)
	sites, err := e.g.ActiveSites(context.Background())
	require.NoError(t, err)
	assert.Equal(t, []string{"mteam"}, sites)
}

// HeldHashes 只给这台下载器里保护暂停着的种子（pausing、paused），哈希转小写；没装保护或下载器编号为 0 时为空。
func TestHeldHashes(t *testing.T) {
	ctx := context.Background()
	var nilGuard *Guard
	assert.Empty(t, nilGuard.HeldHashes(ctx, 1))
	e := newEnv(t)
	for _, r := range []models.RatioGuardPaused{
		{Site: "hdsky", DownloaderID: 1, InfoHash: "AAAA", State: models.RatioGuardRowPaused},
		{Site: "hdsky", DownloaderID: 1, InfoHash: "bbbb", State: models.RatioGuardRowPausing},
		{Site: "hdsky", DownloaderID: 1, InfoHash: "cccc", State: models.RatioGuardRowUserResumed},
		{Site: "hdsky", DownloaderID: 1, InfoHash: "dddd", State: models.RatioGuardRowResumed},
		{Site: "hdsky", DownloaderID: 2, InfoHash: "eeee", State: models.RatioGuardRowPaused},
	} {
		require.NoError(t, e.db.Create(&r).Error)
	}
	assert.Equal(t, map[string]bool{"aaaa": true, "bbbb": true}, e.g.HeldHashes(ctx, 1))
	assert.Equal(t, map[string]bool{"eeee": true}, e.g.HeldHashes(ctx, 2))
	assert.Empty(t, e.g.HeldHashes(ctx, 0))
}

// HeldTripped 只给站点仍处于已触发状态、这台下载器里保护暂停着的种子（pausing、paused），值是站点；
// 没有站点触发时不读库；读不到暂停表时报错。
func TestHeldTripped(t *testing.T) {
	ctx := context.Background()
	var nilGuard *Guard
	held, err := nilGuard.HeldTripped(ctx, 1)
	require.NoError(t, err)
	assert.Empty(t, held)
	e := newEnv(t)
	for _, r := range []models.RatioGuardPaused{
		{Site: "hdsky", DownloaderID: 1, InfoHash: "AAAA", State: models.RatioGuardRowPaused},
		{Site: "hdsky", DownloaderID: 1, InfoHash: "bbbb", State: models.RatioGuardRowPausing},
		{Site: "hdsky", DownloaderID: 1, InfoHash: "cccc", State: models.RatioGuardRowKept},
		{Site: "hdtime", DownloaderID: 1, InfoHash: "dddd", State: models.RatioGuardRowPaused},
		{Site: "hdsky", DownloaderID: 2, InfoHash: "eeee", State: models.RatioGuardRowPaused},
	} {
		require.NoError(t, e.db.Create(&r).Error)
	}
	held, err = e.g.HeldTripped(ctx, 1)
	require.NoError(t, err)
	assert.Empty(t, held, "没有站点触发")

	e.tripBox()
	held, err = e.g.HeldTripped(ctx, 1)
	require.NoError(t, err)
	assert.Equal(t, map[string]string{"aaaa": "hdsky", "bbbb": "hdsky"}, held, "hdtime 没触发、kept 的不算")
	held, err = e.g.HeldTripped(ctx, 0)
	require.NoError(t, err)
	assert.Empty(t, held)

	require.NoError(t, e.db.Migrator().DropTable(&models.RatioGuardPaused{}))
	_, err = e.g.HeldTripped(ctx, 1)
	assert.Error(t, err)
}
