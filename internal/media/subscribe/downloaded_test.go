package subscribe

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	ptinternal "github.com/sunerpy/pt-tools/internal"
	"github.com/sunerpy/pt-tools/internal/media/organize"
	"github.com/sunerpy/pt-tools/models"
	"github.com/sunerpy/pt-tools/thirdpart/downloader"
)

// #1046：追剧只认整理入库的结果。订阅推送（或认领）的种子在下载器里下完了，可自动整理没开、打开以前就下完了、
// 不在自动整理的范围里、下完被暂停了，或者整理失败了，这几集就一直是「下载中」，7 天以后还变成「缺」。
// 现在订阅自己让整理入库整理下完了的种子（不看自动整理的开关与范围），整理不成时写明原因、给「整理入库」按钮，
// 下完了的不再按 7 天判失败。

// inDownloader 是下载器里的这个订阅种子（进度与状态按给的）。
func inDownloader(tor models.MediaSubscriptionTorrent, progress float64, state downloader.TorrentState) downloader.Torrent {
	return downloader.Torrent{
		ID: tor.InfoHash, InfoHash: tor.InfoHash, Name: tor.Title, Progress: progress, State: state,
		TotalSize: 3 << 30, AmountLeft: int64(float64(3<<30) * (1 - progress)),
	}
}

func (e *env) detail(id uint) *SubscriptionDetail {
	e.t.Helper()
	d, err := e.svc.Subscription(e.ctx, id)
	require.NoError(e.t, err)
	require.NotNil(e.t, d.Progress)
	return d
}

// 自动整理关着（默认关）也整理：下完以后记下下完了、写明等整理；推送满 10 分钟以后订阅让整理入库按订阅的条目整理一次，
// 整理出记录以后标成已入库。下完、等整理的集仍是「下载中」，进度里另外数出来。
func TestDownloadedTorrentOrganizedBySubscription(t *testing.T) {
	e := newEnv(t)
	e.enable(nil)
	tv, tor := followOneEpisode(t, e)

	e.relist(otherTorrent, inDownloader(tor, 1, downloader.TorrentSeeding))
	row := e.linked(tv.ID)[0]
	require.NotNil(t, row.DownloadedAt, "记下下完了")
	assert.Equal(t, models.MediaSubTorrentDownloading, row.Status)
	assert.Equal(t, "已下完，订阅稍后交给整理入库整理", row.Message)
	assert.Empty(t, e.org.organizeCalls(), "推送不到 10 分钟：先不整理")

	d := e.detail(tv.ID)
	assert.Equal(t, 1, d.Progress.Downloading)
	assert.Equal(t, 1, d.Progress.Downloaded, "下完、等整理的集另外数出来")
	assert.Equal(t, []int{1}, d.Progress.DownloadedEpisodes)
	require.NotEmpty(t, d.Progress.Episodes)
	assert.Equal(t, models.MediaEpisodeDownloading, d.Progress.Episodes[0].State, "集的状态还是下载中（不加新的状态）")
	assert.True(t, d.Progress.Episodes[0].Downloaded)
	assert.False(t, d.Progress.Episodes[1].Downloaded)
	require.Len(t, d.TorrentList, 1)
	assert.True(t, d.TorrentList[0].CanOrganize, "下完了、还没有整理记录：能「整理入库」")
	list, err := e.svc.Subscriptions(e.ctx, SubscriptionQuery{})
	require.NoError(t, err)
	require.Len(t, list, 1)
	require.NotNil(t, list[0].Progress)
	assert.Equal(t, 1, list[0].Progress.Downloaded, "列表里也数出来")
	assert.Equal(t, []int{1}, list[0].Progress.DownloadedEpisodes)

	e.org.mu.Lock()
	e.org.onOrganize = func(organize.Request) {
		e.organized(tor.InfoHash, models.MediaKindTV, 100088, 2, 1, "/lib/S02E01.mkv")
	}
	e.org.mu.Unlock()
	e.advance(9 * time.Minute)
	e.svc.refresh(e.ctx)
	assert.Equal(t, []organize.Request{{
		DownloaderID: tor.DownloaderID, Hash: tor.InfoHash, MediaType: models.MediaKindTV, TMDBID: 100088, Auto: true,
	}}, e.org.organizeCalls(), "按订阅的条目与媒体库整理（Auto：已整理的文件不换条目）")
	e.svc.refresh(e.ctx)
	got := e.linked(tv.ID)[0]
	assert.Equal(t, models.MediaSubTorrentDone, got.Status)
	assert.Equal(t, models.MediaEpisodeLibrary, epState(e, tv.ID, 1))
	assert.Zero(t, e.detail(tv.ID).Progress.Downloaded)
	assert.Len(t, e.org.organizeCalls(), 1)
}

// 下完以后被暂停、停止（qBittorrent 的分享率限制到了就停）或排队的，看进度不看状态，照样算下完；
// 校验中、出错、移动文件中的不算，也不整理。
func TestDownloadedStates(t *testing.T) {
	for _, tc := range []struct {
		state downloader.TorrentState
		done  bool
	}{
		{downloader.TorrentPaused, true},
		{downloader.TorrentStopped, true},
		{downloader.TorrentQueued, true},
		{downloader.TorrentSeeding, true},
		{downloader.TorrentChecking, false},
		{downloader.TorrentError, false},
		// qBittorrent 移动文件中（moving）、分配空间中等认不出的状态：进度不一定作数，这一拍不看
		{downloader.TorrentUnknown, false},
	} {
		t.Run(string(tc.state), func(t *testing.T) {
			e := newEnv(t)
			e.enable(nil)
			tv, tor := followOneEpisode(t, e)
			e.relist(otherTorrent, inDownloader(tor, 1, tc.state))
			e.advance(11 * time.Minute)
			e.svc.refresh(e.ctx)
			row := e.linked(tv.ID)[0]
			if tc.done {
				assert.NotNil(t, row.DownloadedAt)
				assert.Len(t, e.org.organizeCalls(), 1)
				return
			}
			assert.Nil(t, row.DownloadedAt)
			assert.Empty(t, e.org.organizeCalls())
		})
	}
}

// 下完了又没下完（重新校验发现缺数据、又选了别的文件）：清掉下完的时间。
func TestDownloadedClearedWhenIncompleteAgain(t *testing.T) {
	e := newEnv(t)
	e.enable(nil)
	tv, tor := followOneEpisode(t, e)
	e.relist(otherTorrent, inDownloader(tor, 1, downloader.TorrentSeeding))
	require.NotNil(t, e.linked(tv.ID)[0].DownloadedAt)
	e.relist(otherTorrent, inDownloader(tor, 1, downloader.TorrentChecking))
	assert.NotNil(t, e.linked(tv.ID)[0].DownloadedAt, "校验中的这一拍不改")
	e.relist(otherTorrent, inDownloader(tor, 0.6, downloader.TorrentDownloading))
	assert.Nil(t, e.linked(tv.ID)[0].DownloadedAt)
	assert.Zero(t, e.detail(tv.ID).Progress.Downloaded)
}

// 下完以后在下载器里出错了（文件不在了、磁盘没挂上）：不整理，说明里写明要在下载器里处理；下完的时间留着，
// 8 天以后也不判失败（不会悄悄卡在「已下完 · 等整理入库」）。处理好以后接着整理。
func TestDownloadedThenErrorNoted(t *testing.T) {
	e := newEnv(t)
	e.enable(nil)
	tv, tor := followOneEpisode(t, e)
	e.relist(otherTorrent, inDownloader(tor, 1, downloader.TorrentSeeding))
	require.NotNil(t, e.linked(tv.ID)[0].DownloadedAt)
	e.relist(otherTorrent, inDownloader(tor, 1, downloader.TorrentError))
	e.advance(11 * time.Minute)
	e.svc.refresh(e.ctx)
	row := e.linked(tv.ID)[0]
	assert.NotNil(t, row.DownloadedAt)
	assert.Equal(t, "已下完，下载器里这个种子出错了（例如文件不在了）：在下载器里重新校验，或者删掉它让订阅重新找", row.Message)
	assert.Empty(t, e.org.organizeCalls(), "出错的不整理")
	e.advance(8 * 24 * time.Hour)
	e.svc.refresh(e.ctx)
	assert.Equal(t, models.MediaSubTorrentDownloading, e.linked(tv.ID)[0].Status)

	e.org.mu.Lock()
	e.org.onOrganize = func(organize.Request) {
		e.organized(tor.InfoHash, models.MediaKindTV, 100088, 2, 1, "/lib/S02E01.mkv")
	}
	e.org.mu.Unlock()
	e.relist(otherTorrent, inDownloader(tor, 1, downloader.TorrentSeeding))
	assert.Len(t, e.org.organizeCalls(), 1, "处理好以后接着整理")
	e.svc.refresh(e.ctx)
	assert.Equal(t, models.MediaSubTorrentDone, e.linked(tv.ID)[0].Status)
}

// 整理失败（路径映射缺失、库目录不可写）：说明写整理没有成功，原因在每个文件的整理记录里（详情里种子说明下面就是这些文件，
// 不再重复写一遍），能「整理入库」；有了失败的记录以后订阅不再自己整理（整理入库按自己的规则重试），8 天以后这几集还是下载中，
// 不变成缺的。
func TestDownloadedOrganizeFailureNoted(t *testing.T) {
	e := newEnv(t)
	e.enable(nil)
	tv, tor := followOneEpisode(t, e)
	const problem = "pt-tools 里找不到 /downloads/qa/S02E01.mkv：下载器与 pt-tools 看到的路径不同时（例如在 Docker 里），在「路径映射」里添加对应关系"
	e.org.mu.Lock()
	e.org.orgRes = &organize.Result{Failed: 1, Plan: &organize.Plan{Problem: problem}}
	e.org.onOrganize = func(organize.Request) {
		require.NoError(t, e.db.Create(&models.MediaTransferHistory{
			InfoHash: tor.InfoHash, SourcePath: "/downloads/qa/S02E01.mkv", MediaType: models.MediaKindTV, TMDBID: 100088,
			Season: 2, Episode: 1, Status: models.MediaTransferFailed, Message: problem,
		}).Error)
	}
	e.org.mu.Unlock()
	e.relist(otherTorrent, inDownloader(tor, 1, downloader.TorrentSeeding))
	e.advance(9 * time.Minute)
	e.svc.refresh(e.ctx)
	require.Len(t, e.org.organizeCalls(), 1)
	row := e.linked(tv.ID)[0]
	assert.Equal(t, "已下完，整理入库没有成功，原因见每个文件的说明", row.Message, "整理写了记录：原因不重复写进种子的说明")
	d := e.detail(tv.ID)
	require.Len(t, d.TorrentList, 1)
	assert.True(t, d.TorrentList[0].CanOrganize)
	require.Len(t, d.TorrentList[0].Files, 1)
	assert.Equal(t, problem, d.TorrentList[0].Files[0].Message, "原因在文件的整理记录里")

	e.advance(8 * 24 * time.Hour)
	e.svc.refresh(e.ctx)
	row = e.linked(tv.ID)[0]
	assert.Equal(t, models.MediaSubTorrentDownloading, row.Status, "下完了的不按 7 天判失败")
	assert.Equal(t, "已下完，整理入库没有成功，原因见每个文件的说明", row.Message)
	assert.Len(t, e.org.organizeCalls(), 1, "有了失败的记录：订阅不再自己整理")
	d = e.detail(tv.ID)
	assert.NotContains(t, d.Progress.Missing, 1)
	assert.Equal(t, models.MediaEpisodeDownloading, d.Progress.Episodes[0].State)
	assert.Equal(t, 1, d.Progress.Downloaded)
	assert.True(t, d.TorrentList[0].CanOrganize)

	// 整理入库在自动重试：写明会重试
	retry := e.Now().Add(10 * time.Minute)
	require.NoError(t, e.db.Model(&models.MediaTransferHistory{}).Where("info_hash = ?", tor.InfoHash).Update("next_retry_at", retry).Error)
	e.advance(2 * time.Minute)
	e.svc.refresh(e.ctx)
	assert.Equal(t, "已下完，整理入库没有成功，会自动重试，原因见每个文件的说明", e.linked(tv.ID)[0].Message)
}

// 整理入库回了错误（例如队列满了），或者没有整理出文件（没有可用的媒体库、文件还在写）、也没写记录：原因写进说明，
// 每个种子每小时最多再让整理入库整理一次。
func TestDownloadedOrganizeAtMostHourly(t *testing.T) {
	e := newEnv(t)
	e.enable(nil)
	tv, tor := followOneEpisode(t, e)
	e.org.mu.Lock()
	e.org.orgErr = errors.New("整理队列已满，稍后再试")
	e.org.mu.Unlock()
	e.relist(otherTorrent, inDownloader(tor, 1, downloader.TorrentSeeding))
	e.advance(9 * time.Minute)
	e.svc.refresh(e.ctx)
	require.Len(t, e.org.organizeCalls(), 1)
	assert.Equal(t, "已下完，整理入库没有成功：整理队列已满，稍后再试", e.linked(tv.ID)[0].Message)

	e.org.mu.Lock()
	e.org.orgErr = nil
	e.org.orgRes = &organize.Result{Plan: &organize.Plan{Problem: "没有启用的剧集媒体库：先在「媒体库」里添加"}}
	e.org.mu.Unlock()
	e.advance(30 * time.Minute)
	e.svc.refresh(e.ctx)
	assert.Len(t, e.org.organizeCalls(), 1, "一小时内不再整理")
	e.advance(31 * time.Minute)
	e.svc.refresh(e.ctx)
	assert.Len(t, e.org.organizeCalls(), 2)
	assert.Equal(t, "已下完，整理入库没有成功：没有启用的剧集媒体库：先在「媒体库」里添加", e.linked(tv.ID)[0].Message)

	// 没有整理出文件、也没写原因
	e.org.mu.Lock()
	e.org.orgRes = &organize.Result{}
	e.org.mu.Unlock()
	e.advance(61 * time.Minute)
	e.svc.refresh(e.ctx)
	assert.Len(t, e.org.organizeCalls(), 3)
	assert.Equal(t, "已下完，整理入库没有成功：没有整理出文件", e.linked(tv.ID)[0].Message)

	// 排上队了：结果稍后在整理历史里看
	e.org.mu.Lock()
	e.org.orgRes = &organize.Result{Queued: true}
	e.org.mu.Unlock()
	e.advance(61 * time.Minute)
	e.svc.refresh(e.ctx)
	assert.Len(t, e.org.organizeCalls(), 4)
	assert.Equal(t, "已下完，整理入库在后台整理，稍后在整理历史里看结果", e.linked(tv.ID)[0].Message)
}

// 真正没下完的种子照旧 7 天判失败，这些集重新算缺的；订阅不让整理入库整理。
func TestNotDownloadedStillFailsAfter7Days(t *testing.T) {
	e := newEnv(t)
	e.enable(nil)
	tv, tor := followOneEpisode(t, e)
	e.relist(otherTorrent, inDownloader(tor, 0.4, downloader.TorrentDownloading))
	e.advance(8 * 24 * time.Hour)
	e.svc.refresh(e.ctx)
	row := e.linked(tv.ID)[0]
	assert.Equal(t, models.MediaSubTorrentFailed, row.Status)
	assert.Equal(t, "7 天仍未下完，这些集重新算缺的", row.Message)
	assert.Contains(t, e.detail(tv.ID).Progress.Missing, 1)
	assert.Empty(t, e.org.organizeCalls())
}

// 订阅总开关关着时什么都不做：不记下完、不整理。
func TestDownloadedIgnoredWhenDisabled(t *testing.T) {
	e := newEnv(t)
	e.enable(nil)
	tv, tor := followOneEpisode(t, e)
	_, err := e.svc.SaveSettings(e.ctx, Settings{Enabled: false})
	require.NoError(t, err)
	e.dl.setTorrents(otherTorrent, inDownloader(tor, 1, downloader.TorrentSeeding))
	e.advance(11 * time.Minute)
	e.svc.Tick(e.ctx)
	assert.Nil(t, e.linked(tv.ID)[0].DownloadedAt)
	assert.Empty(t, e.org.organizeCalls())
}

// 认领的下载器里已有的种子（不是 pt-tools 推送的，站点名是 downloader:<编号>）下完了订阅不自己整理：那是用户自己加的种子，
// 媒体库用「移动」时整理会把它移出下载目录、不能再做种。说明里写明，详情里给「整理入库」。
func TestAdoptedFromDownloaderNotOrganized(t *testing.T) {
	e := newEnv(t)
	sub := e.follow(func(in *SubscriptionInput) { in.LockVersion = off() })
	e.enable(nil)
	h := "cccc0000000000000000000000000000000000e3"
	e.dl.setTorrents(downloader.Torrent{ID: h, InfoHash: h, Name: "Natural.High.S04E03.2023.1080p.TX.WEB-DL.H.264.DDP2.0-HHWEB", Progress: 1, State: downloader.TorrentPaused})
	require.Equal(t, models.MediaEpisodeDownloading, e.ledger(sub).row(3).State)
	e.advance(11 * time.Minute)
	e.svc.refresh(e.ctx)
	assert.Empty(t, e.org.organizeCalls())
	row := e.linkOf(sub.ID, h)
	require.True(t, row.Adopted)
	require.True(t, strings.HasPrefix(row.SiteName, models.MediaAdoptedSitePrefix), row.SiteName)
	assert.NotNil(t, row.DownloadedAt)
	assert.Equal(t, noteDownloadedAdopted, row.Message)
	// 下完了的不按 7 天判失败
	e.advance(8 * 24 * time.Hour)
	e.svc.refresh(e.ctx)
	assert.Equal(t, models.MediaSubTorrentDownloading, e.linkOf(sub.ID, h).Status)
	assert.Empty(t, e.org.organizeCalls())
}

// 电影：下完、等整理时进度里数出来。
func TestMovieDownloadedProgress(t *testing.T) {
	e := newEnv(t)
	e.enable(nil)
	m := e.sub(SubscriptionInput{MediaType: models.MediaKindMovie, TMDBID: 693134})
	e.search.set(e.item("hdsky", "21", "Dune.Part.Two.2024.1080p.WEB-DL.H264-X", "沙丘2", 8, 50))
	_, err := e.svc.SearchNow(e.ctx, m.ID)
	require.NoError(t, err)
	tor := e.linked(m.ID)[0]
	e.relist(otherTorrent, inDownloader(tor, 1, downloader.TorrentPaused))
	p := e.detail(m.ID).Progress
	assert.Equal(t, 1, p.Downloading)
	assert.Equal(t, 1, p.Downloaded)
}

// 7 天到了、这一拍看不出下没下完（下载器列不出来、校验中、出错）：先不判失败，说明写明（kirocodex 评审 #1050）；
// 下载器恢复、这个种子下完了以后照常交给整理入库。
func TestStuckUnknownNotFailed(t *testing.T) {
	for _, tc := range []struct {
		name string
		set  func(e *env, tor models.MediaSubscriptionTorrent)
	}{
		{"下载器列不出来", func(e *env, _ models.MediaSubscriptionTorrent) {
			e.dl.mu.Lock()
			e.dl.listErr = errors.New("connection refused")
			e.dl.mu.Unlock()
		}},
		{"校验中", func(e *env, tor models.MediaSubscriptionTorrent) {
			e.relist(otherTorrent, inDownloader(tor, 0.5, downloader.TorrentChecking))
		}},
		{"出错", func(e *env, tor models.MediaSubscriptionTorrent) {
			e.relist(otherTorrent, inDownloader(tor, 0.5, downloader.TorrentError))
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := newEnv(t)
			e.enable(nil)
			tv, tor := followOneEpisode(t, e)
			tc.set(e, tor)
			e.advance(8 * 24 * time.Hour)
			e.svc.refresh(e.ctx)
			row := e.linked(tv.ID)[0]
			assert.Equal(t, models.MediaSubTorrentDownloading, row.Status)
			assert.Equal(t, noteStuckUnknown, row.Message)
			assert.Empty(t, e.org.organizeCalls())

			e.dl.mu.Lock()
			e.dl.listErr = nil
			e.dl.mu.Unlock()
			e.relist(otherTorrent, inDownloader(tor, 1, downloader.TorrentSeeding))
			e.advance(time.Minute)
			e.svc.refresh(e.ctx)
			assert.NotNil(t, e.linked(tv.ID)[0].DownloadedAt)
			assert.Len(t, e.org.organizeCalls(), 1)
		})
	}
}

// 推送满 7 天那一拍下载器列表是空的或暂时没有这个种子（下载器刚重启）：先不判失败，宽限期内恢复的照常处理；
// 连着 10 分钟都看不到才判失败（kirocodex 第二轮评审 #1050）。
func TestStuckMissingFromListWaitsGrace(t *testing.T) {
	t.Run("宽限期内恢复", func(t *testing.T) {
		e := newEnv(t)
		e.enable(nil)
		tv, tor := followOneEpisode(t, e)
		e.relist() // 空列表
		e.advance(8 * 24 * time.Hour)
		e.svc.refresh(e.ctx)
		row := e.linked(tv.ID)[0]
		assert.Equal(t, models.MediaSubTorrentDownloading, row.Status)
		assert.Equal(t, noteStuckUnknown, row.Message)
		e.relist(otherTorrent, inDownloader(tor, 1, downloader.TorrentSeeding))
		e.advance(2 * time.Minute)
		e.svc.refresh(e.ctx)
		row = e.linked(tv.ID)[0]
		assert.Equal(t, models.MediaSubTorrentDownloading, row.Status)
		assert.NotNil(t, row.DownloadedAt)
	})
	t.Run("一直看不到", func(t *testing.T) {
		e := newEnv(t)
		e.enable(nil)
		tv, _ := followOneEpisode(t, e)
		e.relist()
		e.advance(8 * 24 * time.Hour)
		e.svc.refresh(e.ctx)
		assert.Equal(t, models.MediaSubTorrentDownloading, e.linked(tv.ID)[0].Status)
		e.advance(11 * time.Minute)
		e.svc.refresh(e.ctx)
		assert.Equal(t, models.MediaSubTorrentFailed, e.linked(tv.ID)[0].Status)
	})
}

// refreshPastGrace 刷新一拍，过 vanishGrace 再刷新一拍：推送满 7 天、下载器列表里没有这个种子时，
// 连着 vanishGrace 都看不到才判失败（见 refreshTorrent）。
func (e *env) refreshPastGrace() {
	e.svc.refresh(e.ctx)
	e.advance(vanishGrace + time.Minute)
	e.svc.refresh(e.ctx)
}

// 推送满 7 天、下载器列表是空的、这台下载器上推送前辅种还在进行（种子还没加进下载器）：不判失败，过了宽限期也不判
// （同 dropVanished：辅种任务在排队、校验时下载器里还没有这个种子）。kirocodex 第三轮评审 #1050。
func TestStuckMissingWhileReseedActive(t *testing.T) {
	e := newEnv(t)
	e.enable(nil)
	tv, tor := followOneEpisode(t, e)
	withReseedState(t, &ptinternal.PushReseedState{Result: "active", DownloaderID: tor.DownloaderID})
	e.relist()
	e.advance(8 * 24 * time.Hour)
	e.refreshPastGrace()
	e.advance(vanishGrace + time.Minute)
	e.svc.refresh(e.ctx)
	row := e.linked(tv.ID)[0]
	assert.Equal(t, models.MediaSubTorrentDownloading, row.Status)
	assert.Equal(t, noteStuckUnknown, row.Message)
}
