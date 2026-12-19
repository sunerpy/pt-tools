package subscribe

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	ptinternal "github.com/sunerpy/pt-tools/internal"
	"github.com/sunerpy/pt-tools/models"
	"github.com/sunerpy/pt-tools/thirdpart/downloader"
)

// stateReseeder 是假的推送前辅种：只回状态（推送本身在测试里是假的，结果由 e.pushRes 给）。
type stateReseeder struct{ st *ptinternal.PushReseedState }

func (r stateReseeder) CheckPushReseed(context.Context, ptinternal.PushReseedQuery) (ptinternal.PushReseedResult, error) {
	return ptinternal.PushReseedResult{}, nil
}

func (r stateReseeder) PushReseedState(context.Context, ptinternal.PushReseedKey) ptinternal.PushReseedState {
	return *r.st
}

func withReseedState(t *testing.T, st *ptinternal.PushReseedState) {
	t.Helper()
	ptinternal.SetPushReseeder(stateReseeder{st: st})
	t.Cleanup(func() { ptinternal.SetPushReseeder(nil) })
}

// 推送前辅种（#933）：推送改为辅种时照常记下种子（下载器是辅种所在的那台、下载中）、算推送了、发通知，
// 数据是全的，不把不缺的集设成不下载，整季包按文件列表记下全部集；推送请求要求查。
func TestSubscribeReseedQueued(t *testing.T) {
	e, sub, hash := packEnv(t, []int{1, 2})
	withReseedState(t, &ptinternal.PushReseedState{})
	e.mu.Lock()
	e.pushRes = &ptinternal.PushTorrentResult{
		Status: ptinternal.PushStatusReseedQueued, TorrentHash: hash, Message: "已改为辅种：下载器 保种 里有……",
		Reseed: &ptinternal.PushReseedResult{Action: ptinternal.PushReseedQueued, DownloaderID: 9, DownloaderName: "保种", Created: true},
	}
	e.mu.Unlock()
	msg, err := e.svc.SearchNow(e.ctx, sub.ID)
	require.NoError(t, err)
	assert.Contains(t, msg, "改为辅种")
	pushes := e.gotPushes()
	require.Len(t, pushes, 1)
	assert.Equal(t, ptinternal.ReseedCheckAuto, pushes[0].ReseedCheck)
	rows := e.linked(sub.ID)
	require.Len(t, rows, 1)
	assert.Equal(t, uint(9), rows[0].DownloaderID)
	assert.Equal(t, models.MediaSubTorrentDownloading, rows[0].Status)
	assert.Equal(t, "[1,2,3,4]", rows[0].CoveredEpisodes, "辅种的数据是全的")
	assert.Contains(t, rows[0].Message, "已改为辅种")
	assert.Empty(t, e.dl.prioCalls(), "不改文件优先级")
	assert.Contains(t, runSteps(e, sub.ID), stepPush+":改为辅种")
	assert.NotEmpty(t, e.notices, "照常发通知")

	// 往辅种所在的下载器加它的任务还在排队、校验：下载器里还没有这个种子，过了 10 分钟也不判失败
	withReseedState(t, &ptinternal.PushReseedState{Result: "active", DownloaderID: 9, Origin: ptinternal.SourceKindSubscribe})
	e.dl.setTorrents(otherTorrent)
	all := e.linked(sub.ID)
	e.svc.dropVanished(e.ctx, all)
	e.advance(11 * time.Minute)
	e.svc.dropVanished(e.ctx, all)
	assert.Equal(t, models.MediaSubTorrentDownloading, e.linked(sub.ID)[0].Status, "辅种进行中不判失败")

	assert.True(t, all[0].Reseeded)

	// 辅种没成：这一行删掉（不再挡住这个种子），这几集重新算缺的，原因写进这次运行；之后照常推送这个种子（#933 订阅评审）
	withReseedState(t, &ptinternal.PushReseedState{Result: "failed", DownloaderID: 9, Message: "校验没到 100%，撤回了"})
	e.svc.dropVanished(e.ctx, all)
	e.advance(11 * time.Minute)
	e.svc.dropVanished(e.ctx, all)
	assert.Empty(t, e.linked(sub.ID), "这一行删掉")
	assert.Contains(t, runSteps(e, sub.ID), "辅种没成（校验没到 100%，撤回了），第 1–4 集重新算缺的")
	e.mu.Lock()
	e.pushRes = nil
	e.mu.Unlock()
	e.advance(2 * time.Minute)
	_, err = e.svc.SearchNow(e.ctx, sub.ID)
	require.NoError(t, err)
	require.Len(t, e.gotPushes(), 2, "照常再推这个种子")
	rows = e.linked(sub.ID)
	require.Len(t, rows, 1)
	assert.False(t, rows[0].Reseeded)
	assert.Equal(t, models.MediaSubTorrentDownloading, rows[0].Status)
}

// 下载器里没了的订阅种子：别的入口留下的辅种记录（或者辅种在别的下载器里）不算这个种子的辅种，照常按被删掉了判。
func TestVanishedIgnoresOtherReseeds(t *testing.T) {
	for _, mk := range []func(dl uint) ptinternal.PushReseedState{
		func(dl uint) ptinternal.PushReseedState {
			return ptinternal.PushReseedState{Result: "failed", DownloaderID: dl, Origin: ptinternal.SourceKindRSS, Message: "RSS 那次没成"}
		},
		func(dl uint) ptinternal.PushReseedState {
			return ptinternal.PushReseedState{Result: "failed", DownloaderID: dl + 7, Origin: ptinternal.SourceKindSubscribe, Message: "在别的下载器"}
		},
		func(dl uint) ptinternal.PushReseedState {
			return ptinternal.PushReseedState{Result: "active", DownloaderID: dl + 7, Origin: ptinternal.SourceKindSubscribe}
		},
	} {
		e := newEnv(t)
		e.enable(nil)
		tv, tor := followOneEpisode(t, e)
		st := mk(tor.DownloaderID)
		withReseedState(t, &st)
		e.relist(otherTorrent)
		e.advance(10 * time.Minute)
		e.svc.refresh(e.ctx)
		got := e.linked(tv.ID)[0]
		assert.Equal(t, models.MediaSubTorrentFailed, got.Status, st)
		assert.Equal(t, "种子已经不在下载器里了（被删掉了），第 1 集重新算缺的", got.Message, st)
	}
}

// 在等原种子下完：记为等待、不算失败、不记下种子；等待期间不再下种子文件。
func TestSubscribeReseedWaiting(t *testing.T) {
	e, sub, hash := packEnv(t, []int{1, 2})
	st := ptinternal.PushReseedState{}
	withReseedState(t, &st)
	e.mu.Lock()
	e.pushRes = &ptinternal.PushTorrentResult{Status: ptinternal.PushStatusReseedWaiting, TorrentHash: hash, Message: "还没下完，等它"}
	e.mu.Unlock()
	msg, err := e.svc.SearchNow(e.ctx, sub.ID)
	require.NoError(t, err)
	assert.Contains(t, msg, "等辅种")
	assert.Empty(t, e.linked(sub.ID))
	steps := runSteps(e, sub.ID)
	assert.Contains(t, steps, stepWait+":等辅种")
	assert.NotContains(t, steps, stepFail+":")
	assert.NotContains(t, steps, stepPush+":", "没有推送（#933 订阅评审）")
	assert.Equal(t, models.MediaRunWaiting, e.runs(sub.ID)[0].Status, "这次算等待")
	downloads := 0
	e.site.onDownload = func(string) { downloads++ }

	st = ptinternal.PushReseedState{Result: "waiting", Message: "在等原种子下完"}
	e.advance(2 * time.Minute)
	_, err = e.svc.SearchNow(e.ctx, sub.ID)
	require.NoError(t, err)
	assert.Zero(t, downloads, "等待期间不再下种子文件")
	assert.Len(t, e.gotPushes(), 1)
}

// 同一个种子已经在别的下载器里：按那台记下（认领），说明写明在哪台。
func TestSubscribeReseedElsewhere(t *testing.T) {
	e, sub, hash := packEnv(t, []int{1, 2})
	withReseedState(t, &ptinternal.PushReseedState{})
	e.mu.Lock()
	e.pushRes = &ptinternal.PushTorrentResult{
		Success: true, Skipped: true, Status: ptinternal.PushStatusSkippedElsewhere, TorrentHash: hash,
		Message: "同一个种子已经在下载器 保种 里，没有再推",
		Reseed:  &ptinternal.PushReseedResult{Action: ptinternal.PushReseedElsewhere, DownloaderID: 9, DownloaderName: "保种"},
	}
	e.mu.Unlock()
	_, err := e.svc.SearchNow(e.ctx, sub.ID)
	require.NoError(t, err)
	rows := e.linked(sub.ID)
	require.Len(t, rows, 1)
	assert.Equal(t, uint(9), rows[0].DownloaderID)
	assert.True(t, rows[0].Adopted)
	assert.Equal(t, "同一个种子已经在下载器 保种 里，没有再推", rows[0].Message)
}

// 洗版删旧种子（#933）：同一台下载器里还有别的种子用着这份数据（推送前辅种加进来的订阅种子就是这样）时只删种子、数据留着；
// 不共用时连数据删；种子已经不在了、读不到下载器里的种子时不删。
func TestDeleteOldKeepsSharedData(t *testing.T) {
	e := newEnv(t)
	h := strings.Repeat("ab", 20)
	require.NoError(t, e.db.Create(&models.TorrentInfo{SiteName: "hdsky", TorrentID: "61", TorrentHash: &h}).Error)
	row := models.MediaSubscriptionTorrent{SiteName: "hdsky", TorrentID: "61", InfoHash: strings.ToUpper(h), DownloaderID: 1}
	old := downloader.Torrent{ID: h, InfoHash: h, Name: "Dune.1080p", SavePath: "/dl", ContentPath: "/dl/Dune"}
	e.dl.setTorrents(old, downloader.Torrent{ID: "x", InfoHash: "x", Name: "Dune.1080p.other", SavePath: "/dl", ContentPath: "/dl/Dune"})
	assert.Equal(t, "旧种子和下载器里的 1 个种子（「Dune.1080p.other」）共用数据：只删了种子，数据留着", e.svc.deleteOld(e.ctx, &row))
	assert.Equal(t, []string{h + ":false"}, e.dl.removed)

	e.dl.removed = nil
	e.dl.setTorrents(old, downloader.Torrent{ID: "y", InfoHash: "y", Name: "Other", SavePath: "/dl", ContentPath: "/dl/Other"})
	assert.Equal(t, "旧种子连数据删掉了", e.svc.deleteOld(e.ctx, &row))
	assert.Equal(t, []string{h + ":true"}, e.dl.removed)

	// 平铺的多文件种子（内容路径就是保存路径）读不到文件列表：没法确认，只删种子，写明原因（#933 订阅第二轮评审）
	e.dl.removed = nil
	flatOld := downloader.Torrent{ID: h, InfoHash: h, Name: "Dune.1080p", SavePath: "/dl", ContentPath: "/dl"}
	e.dl.setTorrents(flatOld, downloader.Torrent{ID: "z", InfoHash: "z", Name: "Pack", SavePath: "/dl", ContentPath: "/dl"})
	e.dl.mu.Lock()
	e.dl.filesErr = map[string]error{h: errors.New("读不了"), "z": errors.New("读不了")}
	e.dl.mu.Unlock()
	assert.Equal(t, "读不到文件列表，没法确认旧种子是不是和下载器里的 1 个种子（「Pack」）共用数据：只删了种子，数据留着",
		e.svc.deleteOld(e.ctx, &row))
	assert.Equal(t, []string{h + ":false"}, e.dl.removed)
	e.dl.mu.Lock()
	e.dl.filesErr = nil
	e.dl.mu.Unlock()

	e.dl.removed = nil
	e.dl.setTorrents(downloader.Torrent{ID: "y", InfoHash: "y", Name: "Other", SavePath: "/dl", ContentPath: "/dl/Other"})
	assert.Equal(t, "旧种子已经不在下载器里了", e.svc.deleteOld(e.ctx, &row))
	e.dl.setTorrents()
	assert.Equal(t, "旧种子没有删（读不到下载器里的种子，没法确认是不是和别的种子共用数据）", e.svc.deleteOld(e.ctx, &row))
	e.dl.mu.Lock()
	e.dl.listErr = errors.New("连接超时")
	e.dl.mu.Unlock()
	assert.Equal(t, "旧种子没有删（读不到下载器里的种子，没法确认是不是和别的种子共用数据）", e.svc.deleteOld(e.ctx, &row))
	assert.Empty(t, e.dl.removed)
}

// 改为辅种的种子辅种成了：任务收尾不发下载完成的事件、整理入库的补查也不排它，订阅自己让整理入库整理一次
// （按订阅的条目与媒体库，Auto）；辅种还没成（校验中）时不整理（#933 订阅评审）。
func TestSubscribeReseededOrganized(t *testing.T) {
	e, sub, hash := packEnv(t, []int{1, 2})
	st := ptinternal.PushReseedState{}
	withReseedState(t, &st)
	e.mu.Lock()
	e.pushRes = &ptinternal.PushTorrentResult{
		Status: ptinternal.PushStatusReseedQueued, TorrentHash: hash, Message: "已改为辅种",
		Reseed: &ptinternal.PushReseedResult{Action: ptinternal.PushReseedQueued, DownloaderID: 9, DownloaderName: "保种", Created: true},
	}
	e.mu.Unlock()
	_, err := e.svc.SearchNow(e.ctx, sub.ID)
	require.NoError(t, err)
	rows := e.linked(sub.ID)
	require.Len(t, rows, 1)
	// 数据所在的下载器里：新种子校验到 100%
	e.dl.setTorrents(downloader.Torrent{ID: hash, InfoHash: hash, Name: "pack", Progress: 1, IsCompleted: true, State: downloader.TorrentPaused})
	st = ptinternal.PushReseedState{Result: "active", DownloaderID: 9}
	e.advance(11 * time.Minute)
	e.svc.dropVanished(e.ctx, rows)
	e.org.mu.Lock()
	assert.Empty(t, e.org.organized, "辅种还没成：不整理")
	e.org.mu.Unlock()
	assert.Nil(t, e.linked(sub.ID)[0].DownloadedAt, "辅种还没成：校验的进度不算下完")

	st = ptinternal.PushReseedState{Result: "done", DownloaderID: 9}
	e.svc.dropVanished(e.ctx, rows)
	e.org.mu.Lock()
	require.Len(t, e.org.organized, 1)
	req := e.org.organized[0]
	e.org.mu.Unlock()
	assert.Equal(t, uint(9), req.DownloaderID)
	assert.Equal(t, hash, req.Hash)
	assert.Equal(t, sub.TMDBID, req.TMDBID)
	assert.True(t, req.Auto)
	e.svc.dropVanished(e.ctx, rows)
	e.org.mu.Lock()
	assert.Len(t, e.org.organized, 1, "一小时内不再让它整理")
	e.org.mu.Unlock()
}

// 一集一集补时改为辅种算这次下载了：这一集不再推别的候选；在等原种子下完的这一集这一轮也不推别的候选（#933 订阅评审）。
func TestSubscribeReseedStopsOtherCandidates(t *testing.T) {
	for _, status := range []ptinternal.PushStatus{ptinternal.PushStatusReseedQueued, ptinternal.PushStatusReseedWaiting} {
		e := newEnv(t)
		e.enable(nil)
		withReseedState(t, &ptinternal.PushReseedState{})
		tv := e.sub(SubscriptionInput{MediaType: models.MediaKindTV, TMDBID: 100088, Season: 2})
		e.organized("e1hash", models.MediaKindTV, 100088, 2, 1, "/lib/tlou/s02e01.mkv")
		e.search.set(
			e.item("hdsky", "42", "The.Last.of.Us.S02E02.1080p.WEB-DL.H264-X", "", 3, 10),
			e.item("hdsky", "43", "The.Last.of.Us.S02E02.2160p.WEB-DL.H265-X", "", 8, 10),
		)
		e.mu.Lock()
		e.pushRes = &ptinternal.PushTorrentResult{
			Status: status, TorrentHash: "abc", Message: "辅种",
			Reseed: &ptinternal.PushReseedResult{Action: ptinternal.PushReseedQueued, DownloaderID: 9, DownloaderName: "保种"},
		}
		e.mu.Unlock()
		_, err := e.svc.SearchNow(e.ctx, tv.ID)
		require.NoError(t, err)
		pushes := e.gotPushes()
		require.Len(t, pushes, 1, "%s：这一集不再推别的种子", status)
		assert.Equal(t, "43", pushes[0].TorrentID)
	}
}

// 借用别的入口进行中的辅种任务（Created=false）也算这一行的辅种：没成时说明写辅种的原因，不写「被删掉了」（#933 订阅评审）。
func TestSubscribeBorrowedReseedFailure(t *testing.T) {
	e, sub, hash := packEnv(t, []int{1, 2})
	withReseedState(t, &ptinternal.PushReseedState{})
	e.mu.Lock()
	e.pushRes = &ptinternal.PushTorrentResult{
		Status: ptinternal.PushStatusReseedQueued, TorrentHash: hash, Message: "已在下载器 保种 里辅种（任务 3）",
		Reseed: &ptinternal.PushReseedResult{Action: ptinternal.PushReseedQueued, DownloaderID: 9, DownloaderName: "保种"},
	}
	e.mu.Unlock()
	_, err := e.svc.SearchNow(e.ctx, sub.ID)
	require.NoError(t, err)
	all := e.linked(sub.ID)
	require.Len(t, all, 1)
	withReseedState(t, &ptinternal.PushReseedState{Result: "failed", DownloaderID: 9, Origin: ptinternal.SourceKindRSS, Message: "RSS 建的辅种撤回了"})
	e.dl.setTorrents(otherTorrent)
	e.svc.dropVanished(e.ctx, all)
	e.advance(11 * time.Minute)
	e.svc.dropVanished(e.ctx, all)
	assert.Empty(t, e.linked(sub.ID))
	steps := runSteps(e, sub.ID)
	assert.Contains(t, steps, "辅种没成（RSS 建的辅种撤回了）")
	assert.NotContains(t, steps, "被删掉了")
}

// 开着版本锁、还没锁住时，整季包改为辅种也算这一轮推送了：锁成这个版本（#933 订阅评审）。
func TestSubscribeReseedPackWritesLock(t *testing.T) {
	e, sub, hash := packEnv(t, nil)
	require.NoError(t, e.db.Model(&models.MediaSubscription{}).Where("id = ?", sub.ID).
		Updates(map[string]any{"lock_version": true, "lock_group": "", "lock_resolution": ""}).Error)
	withReseedState(t, &ptinternal.PushReseedState{})
	e.mu.Lock()
	e.pushRes = &ptinternal.PushTorrentResult{
		Status: ptinternal.PushStatusReseedQueued, TorrentHash: hash, Message: "已改为辅种",
		Reseed: &ptinternal.PushReseedResult{Action: ptinternal.PushReseedQueued, DownloaderID: 9, DownloaderName: "保种", Created: true},
	}
	e.mu.Unlock()
	msg, err := e.svc.SearchNow(e.ctx, sub.ID)
	require.NoError(t, err)
	assert.Contains(t, msg, "改为辅种")
	var got models.MediaSubscription
	require.NoError(t, e.db.First(&got, sub.ID).Error)
	assert.True(t, got.LockGroup != "" || got.LockResolution != "", "锁成了这个版本：%+v", got)
}

// 认领别的入口（或 IYUU）辅种成了的同一个种子：这一行照改为辅种的算，订阅自己让整理入库整理一次；辅种在别的下载器里的
// 不算辅种（#933 订阅第二轮评审），可种子在认领的这台下载器里已经下完了，订阅照样整理一次（#1046：下完了的都由订阅整理）。
func TestSubscribeAdoptsFinishedReseed(t *testing.T) {
	for _, tc := range []struct {
		name     string
		dl       uint
		reseeded bool
	}{{"辅种就在认领的这台", 9, true}, {"辅种在别的下载器", 7, false}} {
		t.Run(tc.name, func(t *testing.T) {
			e, sub, hash := packEnv(t, []int{1, 2})
			withReseedState(t, &ptinternal.PushReseedState{Result: "done", DownloaderID: tc.dl, Origin: ptinternal.SourceKindRSS})
			e.mu.Lock()
			e.pushRes = &ptinternal.PushTorrentResult{
				Success: true, Skipped: true, Status: ptinternal.PushStatusSkippedElsewhere, TorrentHash: hash,
				Message: "同一个种子已经在下载器 保种 里，没有再推",
				Reseed:  &ptinternal.PushReseedResult{Action: ptinternal.PushReseedElsewhere, DownloaderID: 9, DownloaderName: "保种"},
			}
			e.mu.Unlock()
			_, err := e.svc.SearchNow(e.ctx, sub.ID)
			require.NoError(t, err)
			rows := e.linked(sub.ID)
			require.Len(t, rows, 1)
			assert.True(t, rows[0].Adopted)
			assert.Equal(t, tc.reseeded, rows[0].Reseeded)

			e.dl.setTorrents(downloader.Torrent{ID: hash, InfoHash: hash, Name: "pack", Progress: 1, IsCompleted: true, State: downloader.TorrentSeeding})
			e.advance(11 * time.Minute)
			e.svc.dropVanished(e.ctx, rows)
			e.org.mu.Lock()
			n := len(e.org.organized)
			e.org.mu.Unlock()
			assert.Equal(t, 1, n, "订阅自己整理一次")
		})
	}
}
