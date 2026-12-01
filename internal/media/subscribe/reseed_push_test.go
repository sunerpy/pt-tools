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

	// 辅种没成：判失败，说明写辅种的原因
	withReseedState(t, &ptinternal.PushReseedState{Result: "failed", DownloaderID: 9, Origin: ptinternal.SourceKindSubscribe, Message: "校验没到 100%，撤回了"})
	e.svc.dropVanished(e.ctx, all)
	e.advance(11 * time.Minute)
	e.svc.dropVanished(e.ctx, all)
	got := e.linked(sub.ID)[0]
	assert.Equal(t, models.MediaSubTorrentFailed, got.Status)
	assert.Contains(t, got.Message, "辅种没成（校验没到 100%，撤回了）")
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
