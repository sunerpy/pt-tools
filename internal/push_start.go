package internal

import (
	"context"
	"errors"
	"time"

	"github.com/sunerpy/pt-tools/global"
	"github.com/sunerpy/pt-tools/models"
	"github.com/sunerpy/pt-tools/thirdpart/downloader"
)

// pushStartChecks 是暂停加入、记账以后发出开始命令，再读回任务状态的时刻（从发出第一次开始命令算起依次等这么久，共约 7.5 秒）。
// qBittorrent 的 torrents/add 把种子排进会话就返回：它先在 IO 线程查已有的文件，再交给 libtorrent，收到回调才登记进会话。
// 这期间发的 torrents/start 找不到这个哈希，站点照样回 200、什么也不做（#1000，qBittorrent 5.3.1 源码 torrentscontroller.cpp
// applyToTorrents 跳过找不到的任务）。所以开始以后要读回状态，没开始就再发。测试里调短。
var pushStartChecks = []time.Duration{0, 500 * time.Millisecond, time.Second, 2 * time.Second, 4 * time.Second}

// pushStartMaxSends 是一次推送最多发几次开始命令（含第一次）。
const pushStartMaxSends = 5

// pushStartOutcome 是开始并确认的结果。
type pushStartOutcome struct {
	// Started：读回来的状态明确在跑（下载、做种或排队，见 downloader.Running）
	Started bool
	// Stopped：最后一次读回来仍是停着的（暂停、停止），或者下载器里看不到这个任务：开始命令没有生效
	Stopped bool
	// PauseDue：确认的过程中到了（或马上就到）计划暂停的时刻，不再发开始命令
	PauseDue bool
	// Sends 是发了几次开始命令
	Sends int
	// Err 是第一次开始命令就报的错（下载器拒绝或连不上）
	Err error
}

// startAndConfirm 对刚暂停加入、记好账的任务发开始命令，按 pushStartChecks 读回状态：明确在跑就结束；仍是停着的（或者
// 下载器里还看不到它），而且一个字节都还没下、还没到计划暂停的时刻（stillAllowed），就再发一次开始。校验中、出错、读不到状态
// 这些情况不重发，接着等下一次读；到最后都不是明确停着的，不当成开始失败（Started、Stopped 都为假）。
// 只用于这一次推送自己加进去的任务：下载器里本来就有的、用户手动暂停的不会走到这里。
func startAndConfirm(ctx context.Context, dl downloader.Downloader, taskID string, stillAllowed func() bool) pushStartOutcome {
	var out pushStartOutcome
	out.Sends = 1
	if err := dl.ResumeTorrent(taskID); err != nil {
		out.Err = err
		return out
	}
	start := time.Now()
	for _, at := range pushStartChecks {
		if wait := time.Until(start.Add(at)); wait > 0 {
			timer := time.NewTimer(wait)
			select {
			case <-ctx.Done():
				timer.Stop()
				return out
			case <-timer.C:
			}
		}
		t, err := dl.GetTorrent(taskID)
		switch {
		case err == nil && downloader.Running(t):
			out.Started, out.Stopped = true, false
			return out
		case err == nil && (t.State == downloader.TorrentPaused || t.State == downloader.TorrentStopped):
			out.Stopped = true
			if t.TotalDownloaded > 0 {
				// 已经下过东西：不是这一次刚加的空任务，不替用户再开始
				return out
			}
		case errors.Is(err, downloader.ErrTorrentNotFound):
			// 还没登记进下载器的会话：开始命令被跳过了
			out.Stopped = true
		default:
			// 校验中、出错、读不到状态：看不出开始命令有没有生效，接着等
			out.Stopped = false
			continue
		}
		if !stillAllowed() {
			out.PauseDue = true
			return out
		}
		if out.Sends >= pushStartMaxSends {
			continue
		}
		out.Sends++
		if err := dl.ResumeTorrent(taskID); err != nil {
			return out
		}
	}
	return out
}

// pushStartNotTakenMessage 是开始命令发了几次、下载器里仍是停着时写进推送结果与种子记录的原因。
const pushStartNotTakenMessage = "已暂停加入，开始命令没有生效（下载器里仍是停止），请在下载器里手动开始"

// startFailureMessage 是开始没成功时的原因：第一次开始命令就报错、发了几次仍是停着的、确认途中到了计划暂停的时刻；
// 开始了或者看不出结果时为空。
func startFailureMessage(out pushStartOutcome) string {
	switch {
	case out.Err != nil:
		return "已暂停加入，开始下载失败: " + out.Err.Error()
	case out.PauseDue:
		return pauseDueMessage
	case out.Stopped && !out.Started:
		return pushStartNotTakenMessage
	}
	return ""
}

// applyStartOutcome 把开始并确认的结果写进推送结果：没开始时状态是 pushed_paused、带上原因，原因也写进种子记录的
// last_error（任务列表与 App 上看得到）；开始了的照旧是 pushed。
func applyStartOutcome(res *PushTorrentResult, req PushTorrentRequest, out pushStartOutcome) {
	msg := startFailureMessage(out)
	if msg == "" {
		if !out.Started {
			sLogger().Warnf("[PushTorrent] 发了开始命令，但没能确认种子开始了（下载器在校验或读不到状态）: site=%s, id=%s", req.SiteID, req.TorrentID)
		}
		return
	}
	sLogger().Warnf("[PushTorrent] 种子已暂停加入并登记了免费结束监控，但没有开始下载: site=%s, id=%s, 开始命令 %d 次, %s",
		req.SiteID, req.TorrentID, out.Sends, msg)
	res.Status, res.Message = PushStatusPushedPaused, msg
	if !out.PauseDue {
		recordStartFailure(req.SiteID, req.TorrentID, msg)
	}
}

// recordStartFailure 把开始没成功的原因写进种子记录的 last_error（记账时清空过）。
func recordStartFailure(siteID, torrentID, msg string) {
	if global.GlobalDB == nil {
		return
	}
	if err := global.GlobalDB.DB.Model(&models.TorrentInfo{}).
		Where("site_name = ? AND torrent_id = ?", siteID, torrentID).
		Update("last_error", msg).Error; err != nil {
		sLogger().Warnf("[PushTorrent] 写入开始失败的原因失败: site=%s, id=%s, %v", siteID, torrentID, err)
	}
}
