package subscribe

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"gorm.io/gorm"

	ptinternal "github.com/sunerpy/pt-tools/internal"
	"github.com/sunerpy/pt-tools/models"
	"github.com/sunerpy/pt-tools/thirdpart/downloader"
)

// 下载中的订阅种子从下载器里没了（刷流、手动或别的工具删掉了）：以前要等 7 天才判失败，这几集一直显示「在下载」、
// 也不去找别的种子（2026-11-09 刷流的季包被认领成第 54 集的来源，几小时后删了）。现在连着 vanishGrace 都看不到就判失败，
// 这几集马上重新算缺的，这个订阅马上搜一次。
//
// 还在下载器里的种子顺带看下完了没有：下完了、还没整理入库的由订阅自己让整理入库整理（见 downloaded.go）。

// vanishGrace 是下载中的订阅种子在下载器里连着看不到多久才判失败：下载器一时列不全（刚重启、刚推送）的不判。
// 推送（或再推）以后过了这么久还没有整理记录、在下载器里已经下完的种子，订阅自己让整理入库整理。
const vanishGrace = 10 * time.Minute

// reorgEvery 是订阅让整理入库整理同一个下完了的种子的最短间隔。
const reorgEvery = time.Hour

// dropVanished 把下载器里已经没有了的下载中的订阅种子判成失败（rows 是这一拍刷新以前读到的下载中的种子；
// 刷新时已经标成入库或失败的，条件更新不会再改）。下载器列不出来、列出来是空的不判；第一次看不到时只记下时间，
// 连着 vanishGrace 都看不到、记录也已经记下 vanishGrace 以上才判。还在下载器里的看下完了没有（见 watchDownloaded）。
func (s *Service) dropVanished(ctx context.Context, rows []models.MediaSubscriptionTorrent) {
	if s.cfg.Downloaders == nil {
		return
	}
	now := s.cfg.Now()
	lists := map[uint]map[string]downloader.Torrent{}
	current := make(map[uint]bool, len(rows))
	for i := range rows {
		t := &rows[i]
		current[t.ID] = true
		if t.InfoHash == "" || t.DownloaderID == 0 {
			continue
		}
		have, ok := lists[t.DownloaderID]
		if !ok {
			have = s.presentHashes(ctx, t.DownloaderID)
			lists[t.DownloaderID] = have
		}
		if have == nil {
			continue
		}
		if dt, found := have[strings.ToLower(t.InfoHash)]; found {
			s.forgetGone(t.ID)
			s.watchDownloaded(ctx, t, dt, now)
			continue
		}
		// 推送前辅种（#933）：往这台下载器加它的辅种任务还在排队、校验时下载器里还没有这个种子，不判失败；
		// 订阅改为辅种的种子辅种没成时说明写辅种（别的入口以前留下的辅种记录不算）
		st := ptinternal.PushReseedStateOf(ctx, ptinternal.PushReseedKey{Site: t.SiteName, Hash: t.InfoHash})
		ours := st.DownloaderID == t.DownloaderID
		if st.Result == "active" && ours {
			s.forgetGone(t.ID)
			continue
		}
		first := s.noteGone(t.ID, now)
		if now.Sub(first) < vanishGrace || now.Sub(laterOf(t.CreatedAt, t.UpdatedAt)) < vanishGrace {
			continue
		}
		why := ""
		if t.Reseeded && st.Result == "failed" && ours {
			why = cmp.Or(st.Message, "辅种没成") // 也包括借用别的入口进行中的辅种任务的
		}
		s.failVanished(ctx, t, now, why)
	}
	s.goneMu.Lock()
	for id := range s.gone {
		if !current[id] {
			delete(s.gone, id)
		}
	}
	for id := range s.reorg {
		if !current[id] {
			delete(s.reorg, id)
		}
	}
	s.goneMu.Unlock()
}

// presentHashes 是下载器里现在的种子（按小写的 info hash）；列不出来或是空的时返回 nil（看不出种子在不在）。
func (s *Service) presentHashes(ctx context.Context, dlID uint) map[string]downloader.Torrent {
	list, err := s.downloaderTorrents(ctx, dlID)
	if err != nil || len(list) == 0 {
		return nil
	}
	have := make(map[string]downloader.Torrent, len(list))
	for _, d := range list {
		have[strings.ToLower(d.InfoHash)] = d
	}
	return have
}

// noteGone 记下种子第一次看不到的时间（已经记过的不改），返回第一次看不到的时间。
func (s *Service) noteGone(id uint, now time.Time) time.Time {
	s.goneMu.Lock()
	defer s.goneMu.Unlock()
	if at, ok := s.gone[id]; ok {
		return at
	}
	s.gone[id] = now
	return now
}

func (s *Service) forgetGone(id uint) {
	s.goneMu.Lock()
	delete(s.gone, id)
	s.goneMu.Unlock()
}

// failVanished 把一个已经不在下载器里的下载中的订阅种子判成失败；判成了的话订阅马上搜一次（追剧记一条运行记录）。
// reseedWhy 不为空时这个种子是推送前辅种（#933）加的、辅种没成：说明写辅种的原因。
func (s *Service) failVanished(ctx context.Context, t *models.MediaSubscriptionTorrent, now time.Time, reseedWhy string) {
	eps := "这些集"
	if list := rowEpisodes(*t); len(list) > 0 {
		eps = episodesText(list)
	}
	rowMsg := "种子已经不在下载器里了（被删掉了），" + eps + "重新算缺的"
	q := s.cfg.DB.WithContext(ctx).Where("id = ? AND status = ?", t.ID, models.MediaSubTorrentDownloading)
	var res *gorm.DB
	if reseedWhy != "" {
		// 辅种没成：这一行删掉，这个种子不再被它挡住，下次搜索照常推送（推送前辅种不再找原种子）；原因写进这次运行
		res = q.Delete(&models.MediaSubscriptionTorrent{})
	} else {
		res = q.Model(&models.MediaSubscriptionTorrent{}).Updates(map[string]any{
			"status": models.MediaSubTorrentFailed, "message": truncate(rowMsg, 1024), "updated_at": now,
		})
	}
	if res.Error != nil {
		s.cfg.Logger.Warnf("[订阅] 标记不在下载器里的种子 %s 失败: %v", t.Title, res.Error)
		return
	}
	s.forgetGone(t.ID)
	if res.RowsAffected != 1 {
		return
	}
	what := "「" + t.Title + "」"
	if t.Adopted && strings.HasPrefix(t.SiteName, models.MediaAdoptedSitePrefix) {
		what = "认领的" + what
	}
	msg := fmt.Sprintf("%s已经不在下载器里了（可能被刷流或手动删掉），%s重新算缺的，马上重新找", what, eps)
	if reseedWhy != "" {
		msg = fmt.Sprintf("%s辅种没成（%s），%s重新算缺的，马上重新找", what, reseedWhy, eps)
	}
	s.cfg.Logger.Infof("[订阅] %s", msg)
	sub, err := s.subRow(ctx, t.SubscriptionID)
	if err != nil || sub.Status != models.MediaSubActive {
		return
	}
	if err := s.cfg.DB.WithContext(ctx).Model(&models.MediaSubscription{}).Where("id = ?", sub.ID).
		Update("next_search_at", now).Error; err != nil {
		s.cfg.Logger.Warnf("[订阅] 提前「%s」的下次搜索失败: %v", subTitle(&sub), err)
	}
	rctx, run := s.startRun(ctx, &sub, models.MediaRunSchedule)
	step(rctx, stepInfo, "%s", msg)
	markRun(rctx, func(rl *runLog) { rl.changed = true })
	s.finishRun(rctx, &sub, run, msg, false)
}

// rowEpisodes 是订阅的一个种子里的集：核对过文件列表的按核对的，否则按记下的集数；整季包、电影为空。
func rowEpisodes(t models.MediaSubscriptionTorrent) []int {
	if t.CoveredEpisodes != "" {
		var eps []int
		if json.Unmarshal([]byte(t.CoveredEpisodes), &eps) == nil && len(eps) > 0 {
			return eps
		}
	}
	if t.Complete || t.Episode <= 0 {
		return nil
	}
	out := make([]int, 0, max(t.EpisodeEnd, t.Episode)-t.Episode+1)
	for n := t.Episode; n <= max(t.EpisodeEnd, t.Episode); n++ {
		out = append(out, n)
	}
	return out
}
