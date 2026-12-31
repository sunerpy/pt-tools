package subscribe

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/sunerpy/pt-tools/models"
	"github.com/sunerpy/pt-tools/thirdpart/downloader"
)

// 慢种、死种的识别：订阅自己推送的、正在下载的种子，每一拍（约 1 分钟）读一次下载器里的已下载字节。
//   - 停了：连着 stallAfter 已下载字节没涨。
//   - 慢：按最近 slowWindow 的平均速度算，剩下的还要 slowRemain 以上。
//
// 采样只在内存里，重启以后重新攒。暂停的、排队的、校验中的、出错的、下完的不看（采样也丢掉，再开始下时重新计）；
// 认领的（下载器里本来就有的）不看；下载器列不出来时这一拍不判，保持原样。种子行写明现在的情况（SlowNote），
// 第一次这样时记一条运行记录（SlowSince，之后又下得动了也不再记），不发通知。2026-12-04 E26（M-Team，连了 26 个
// 做种只有 0.3 MB/s）是手动换的：这里先让人看得到，自动换源在后面做。
const (
	stallAfter      = 30 * time.Minute
	slowRemain      = 3 * time.Hour
	slowWindow      = 15 * time.Minute
	slowSampleEvery = 5 * time.Minute
)

// speedTrack 是一个种子下得怎么样的采样。
type speedTrack struct {
	// grewAt 是已下载字节上次涨的时刻（第一次看到时是那一刻），done 是上次看到的已下载字节
	grewAt  time.Time
	done    int64
	samples []speedSample
}

type speedSample struct {
	at   time.Time
	done int64
}

// observe 记下 now 时已下载 done 字节：涨了就重新计停了多久；每 slowSampleEvery 记一个采样，只留算速度要用的。
func (tr *speedTrack) observe(now time.Time, done int64) {
	if tr.grewAt.IsZero() || done > tr.done {
		tr.grewAt = now
	}
	tr.done = done
	if n := len(tr.samples); n == 0 || now.Sub(tr.samples[n-1].at) >= slowSampleEvery {
		tr.samples = append(tr.samples, speedSample{at: now, done: done})
	}
	keep := 0
	for keep < len(tr.samples)-1 && now.Sub(tr.samples[keep+1].at) >= slowWindow {
		keep++ // 比 slowWindow 早的只留最晚的一个
	}
	tr.samples = tr.samples[keep:]
}

// note 是 now 时这个种子的情况（还剩 left 字节）：停了、慢的写明，下得动时为空串。
func (tr *speedTrack) note(now time.Time, left int64) string {
	if d := now.Sub(tr.grewAt); d >= stallAfter {
		return fmt.Sprintf("下载停了 %d 分钟", int(d/time.Minute))
	}
	if len(tr.samples) == 0 || left <= 0 {
		return ""
	}
	base := tr.samples[0]
	span := now.Sub(base.at)
	if span < slowWindow {
		return ""
	}
	speed := float64(tr.done-base.done) / span.Seconds()
	if speed <= 0 {
		return ""
	}
	remain := time.Duration(min(float64(left)/speed, float64(1000*time.Hour/time.Second))) * time.Second
	if remain <= slowRemain {
		return ""
	}
	return fmt.Sprintf("下载很慢：按最近 %d 分钟的速度还要约 %s", int(span/time.Minute), remainText(remain))
}

// remainText 把还要多久写成「3 小时 20 分」「2 天 3 小时」。
func remainText(d time.Duration) string {
	switch h := int(d / time.Hour); {
	case h >= 30*24:
		return "超过 30 天"
	case h >= 24:
		if r := h % 24; r > 0 {
			return fmt.Sprintf("%d 天 %d 小时", h/24, r)
		}
		return fmt.Sprintf("%d 天", h/24)
	default:
		if m := int(d/time.Minute) % 60; m > 0 {
			return fmt.Sprintf("%d 小时 %d 分", h, m)
		}
		return fmt.Sprintf("%d 小时", h)
	}
}

// doneLeft 是下载器里的种子已经下了、还剩多少字节（只下一部分文件时只算选了的）。
func doneLeft(dt downloader.Torrent) (done, left int64) {
	left = dt.AmountLeft
	if left <= 0 && dt.TotalSize > 0 && dt.Progress < 1 {
		left = int64(float64(dt.TotalSize) * (1 - dt.Progress))
	}
	return dt.TotalSize - left, left
}

// watchSlow 看订阅下载中的种子（rows 是这一拍刷新以前读到的）下得动不动，写进种子行（见本文件开头）。
func (s *Service) watchSlow(ctx context.Context, rows []models.MediaSubscriptionTorrent) {
	if s.cfg.Downloaders == nil {
		return
	}
	now := s.cfg.Now()
	lists := map[uint]map[string]downloader.Torrent{}
	current := make(map[uint]bool, len(rows))
	for i := range rows {
		t := &rows[i]
		current[t.ID] = true
		if t.Adopted || t.InfoHash == "" || t.DownloaderID == 0 {
			continue
		}
		have, ok := lists[t.DownloaderID]
		if !ok {
			have = s.presentHashes(ctx, t.DownloaderID)
			lists[t.DownloaderID] = have
		}
		if have == nil {
			continue // 列不出来：这一拍不判
		}
		dt, found := have[strings.ToLower(t.InfoHash)]
		if !found {
			continue // 不在下载器里的交给 dropVanished
		}
		note := ""
		s.goneMu.Lock()
		if dt.State == downloader.TorrentDownloading && dt.Progress < 1 {
			tr := s.speed[t.ID]
			if tr == nil {
				tr = &speedTrack{}
				s.speed[t.ID] = tr
			}
			done, left := doneLeft(dt)
			tr.observe(now, done)
			note = tr.note(now, left)
		} else {
			delete(s.speed, t.ID)
		}
		s.goneMu.Unlock()
		s.noteSlow(ctx, t, note, now)
	}
	s.goneMu.Lock()
	for id := range s.speed {
		if !current[id] {
			delete(s.speed, id)
		}
	}
	s.goneMu.Unlock()
}

// noteSlow 把种子现在的情况写进种子行；第一次停了或慢了时记一条运行记录。不改种子行的更新时间：7 天的规则从推送
// （或重新整理）那时算，以前每写一次说明就往后推一次。
func (s *Service) noteSlow(ctx context.Context, t *models.MediaSubscriptionTorrent, note string, now time.Time) {
	if note == t.SlowNote {
		return
	}
	db := s.cfg.DB.WithContext(ctx).Model(&models.MediaSubscriptionTorrent{})
	if err := db.Where("id = ? AND status = ?", t.ID, models.MediaSubTorrentDownloading).UpdateColumn("slow_note", note).Error; err != nil {
		s.cfg.Logger.Warnf("[订阅] 记下「%s」下得怎么样失败: %v", t.Title, err)
		return
	}
	if note == "" || t.SlowSince != nil {
		return
	}
	res := s.cfg.DB.WithContext(ctx).Model(&models.MediaSubscriptionTorrent{}).
		Where("id = ? AND slow_since IS NULL", t.ID).UpdateColumn("slow_since", now)
	if res.Error != nil || res.RowsAffected != 1 {
		return
	}
	sub, err := s.subRow(ctx, t.SubscriptionID)
	if err != nil || sub.Status != models.MediaSubActive {
		return
	}
	eps := ""
	if list := rowEpisodes(*t); len(list) > 0 {
		eps = episodesText(list)
	}
	msg := fmt.Sprintf("「%s」%s%s", t.Title, eps, note)
	s.cfg.Logger.Infof("[订阅] %s", msg)
	rctx, run := s.startRun(ctx, &sub, models.MediaRunSchedule)
	step(rctx, stepInfo, "%s", msg)
	s.finishRun(rctx, &sub, run, msg, false)
}
