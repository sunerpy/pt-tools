package freewatch

import (
	"fmt"
	"strings"
	"time"

	"github.com/sunerpy/pt-tools/internal/notify"
	"github.com/sunerpy/pt-tools/utils"
)

// roundListMax 是一轮汇总的正文里最多列几条。
const roundListMax = 20

// Notice 是一条通知的内置标题、正文与事件（消息模板用）。now 是发出的时间。
func Notice(m Message, now time.Time) (title, text string, ev *notify.Event) {
	if m.Kind == KindRound {
		return roundNotice(m.Round, now)
	}
	w := m.Watch
	name := fmt.Sprintf("「%s」（%s）", w.Title, w.SiteName)
	base := map[string]any{"site": w.SiteName, "torrent_title": w.Title, "torrent_id": w.TorrentID}
	switch m.Kind {
	case KindPushed:
		size := ""
		if w.SizeBytes > 0 {
			size = utils.FormatBytes(w.SizeBytes)
		}
		base["downloader"], base["size"], base["push_error"] = m.Downloader, size, m.PushError
		text = fmt.Sprintf("%s免费了，已推送到 %s。", name, m.Downloader)
		if snap := m.Snapshot; snap != nil && snap.EndsAt != nil && snap.EndsAt.After(now) {
			end, left := snap.EndsAt.In(time.Local).Format(time.DateTime), remaining(snap.EndsAt.Sub(now))
			base["free_end"], base["free_remaining"] = end, left
			text += fmt.Sprintf("\n免费到 %s（还剩 %s），到时候没下完会暂停。", end, left)
		}
		if m.PushError {
			text += "\n推送时下载器报了错，种子可能还暂停着，需要时请到下载器里手动开始。"
		}
		return "等到免费了，已推送", text, notify.NewEvent(notify.EventFreeWatchPushed, now, base)
	case KindExpired:
		days := max(int64(now.Sub(w.CreatedAt).Round(24*time.Hour)/(24*time.Hour)), 1)
		base["days"], base["saw_free"] = days, w.FirstFreeAt != nil
		text = fmt.Sprintf("%s等了 %d 天还没免费，不再等了。", name, days)
		if w.FirstFreeAt != nil {
			text = fmt.Sprintf("%s等了 %d 天，读到过免费但一直没推成，不再等了。", name, days)
		}
		return "等免费到期了", text, notify.NewEvent(notify.EventFreeWatchExpired, now, base)
	default:
		base["fails"], base["error"] = int64(w.Failures), m.Error
		text = fmt.Sprintf("%s连续 %d 次没成，不再等了。最近一次：%s。", name, w.Failures, m.Error)
		return "等免费没成，不再等了", text, notify.NewEvent(notify.EventFreeWatchFailed, now, base)
	}
}

// remaining 是还剩多久的写法（同 RSS 通知：23h59min、45min）。
func remaining(d time.Duration) string {
	h, m := int(d.Hours()), int(d.Minutes())%60
	if h > 0 {
		return fmt.Sprintf("%dh%dmin", h, m)
	}
	return fmt.Sprintf("%dmin", m)
}

// roundNotice 是一轮里批量、接口登记的到期与不再等合成的一条：标题写各有几条（为 0 的不写），正文先写总数，
// 再列最多 20 条，多出来的写还有几条。
func roundNotice(r *Round, now time.Time) (title, text string, ev *notify.Event) {
	if r == nil {
		r = &Round{}
	}
	var parts []string
	if n := len(r.Expired); n > 0 {
		parts = append(parts, fmt.Sprintf("%d 条到期", n))
	}
	if n := len(r.Failed); n > 0 {
		parts = append(parts, fmt.Sprintf("%d 条不再等", n))
	}
	total := len(r.Expired) + len(r.Failed)
	title = "等免费：这一轮 " + strings.Join(parts, "、")
	lines := []string{fmt.Sprintf("这一轮有 %d 条批量、接口或搜索订阅登记的等免费不再等了（%s）。", total, strings.Join(parts, "、"))}
	items := make([]map[string]any, 0, total)
	for _, w := range r.Expired {
		label := "到期了"
		if w.FirstFreeAt != nil {
			label = "到期了（读到过免费但一直没推成）"
		}
		items = append(items, map[string]any{
			"site": w.SiteName, "torrent_title": w.Title, "torrent_id": w.TorrentID, "kind": KindExpired, "kind_label": label, "error": "",
		})
		if len(lines) <= roundListMax {
			lines = append(lines, fmt.Sprintf("·「%s」（%s）%s", w.Title, w.SiteName, label))
		}
	}
	for _, f := range r.Failed {
		w := f.Watch
		items = append(items, map[string]any{
			"site": w.SiteName, "torrent_title": w.Title, "torrent_id": w.TorrentID, "kind": KindFailed, "kind_label": "不再等", "error": f.Error,
		})
		if len(lines) <= roundListMax {
			lines = append(lines, fmt.Sprintf("·「%s」（%s）不再等：%s", w.Title, w.SiteName, f.Error))
		}
	}
	if total > roundListMax {
		lines = append(lines, fmt.Sprintf("还有 %d 条，见「下载 → 等免费」", total-roundListMax))
	}
	ev = notify.NewEvent(notify.EventFreeWatchRound, now, map[string]any{
		"expired": len(r.Expired), "failed": len(r.Failed), "count": total, "items": items,
	})
	return title, strings.Join(lines, "\n"), ev
}
