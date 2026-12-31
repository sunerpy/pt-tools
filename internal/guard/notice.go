package guard

import (
	"context"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/sunerpy/pt-tools/core"
	"github.com/sunerpy/pt-tools/internal/notify"
	"github.com/sunerpy/pt-tools/utils"
)

// 通知（B6）：触发与恢复各一条，经 scheduler.MonitorNotifier 投递（去重键 站点 + 触发时间，不受静默时段限制），
// 通道用保护设置里选的（空是全部启用的）。

// 通知的种类（Notice.Kind，也是 MonitorNotificationLog 的 kind）。
const (
	NoticeTripped = "tripped"
	NoticeResumed = "resumed"
)

func ratioText(r float64) string {
	if r < 0 {
		return "∞"
	}
	return strconv.FormatFloat(r, 'f', 2, 64)
}

func localTime(t time.Time) string { return t.Local().Format("2006-01-02 15:04") }

// trippedNotice 是触发的通知。
func trippedNotice(site string, info TripInfo, m Metrics, ent Entrances, out pauseOutcome, set core.RatioGuardSettings) Notice {
	name := DisplayName(site)
	var b strings.Builder
	fmt.Fprintf(&b, "%s 触发了分享率保护（%s）：%s。", name, SignalLabel(info.Signal), info.Reason)
	fmt.Fprintf(&b, "\n· 窗口：%s → %s", localTime(m.BaselineAt), localTime(m.At))
	fmt.Fprintf(&b, "\n· 计费下载：站点增加 %s，pt-tools 预计 %s", utils.FormatBytes(m.BilledBytes), utils.FormatBytes(m.ExpectedBytes))
	fmt.Fprintf(&b, "\n· 分享率：%s → %s（扣掉 pt-tools 可解释的下载后 %s）", ratioText(m.RatioBefore), ratioText(m.RatioNow), ratioText(m.RatioAdjusted))
	fmt.Fprintf(&b, "\n· 已停止新增下载：%s", ent.stoppedText())
	switch {
	case m.Paused > 0 && m.PausePending > 0:
		fmt.Fprintf(&b, "\n· 已暂停这个站点在下载的 %d 个种子；%d 个还没暂停成（下载器连不上等），之后自动重试", m.Paused, m.PausePending)
	case m.Paused > 0:
		fmt.Fprintf(&b, "\n· 已暂停这个站点在下载的 %d 个种子", m.Paused)
	case m.PausePending > 0:
		fmt.Fprintf(&b, "\n· %d 个种子还没暂停成（下载器连不上等），之后自动重试", m.PausePending)
	default:
		b.WriteString("\n· 这个站点没有在下载的种子")
	}
	if len(out.unreachable) > 0 {
		fmt.Fprintf(&b, "\n· 没读到 %s：里面的种子之后补扫暂停", strings.Join(out.unreachable, "、"))
	}
	if m.PartialJudged {
		fmt.Fprintf(&b, "\n· 有下载器连续 %d 小时没读到，按读到的数据判断", int(LedgerPartialGrace/time.Hour))
		if len(m.Missing) > 0 {
			fmt.Fprintf(&b, "（没读到：%s）", strings.Join(m.Missing, "、"))
		}
		b.WriteString("；pt-tools 预计的计费下载可能偏小")
	}
	hint := fmt.Sprintf("确认原因后到「全局设置 → 分享率保护」恢复，或发送 /guard resume %s", site)
	fmt.Fprintf(&b, "\n%s。", hint)
	threshold := utils.FormatBytes(m.ThresholdBytes)
	if info.Signal == SignalRatioDrop {
		threshold = strconv.FormatFloat(m.ThresholdPct, 'f', -1, 64) + "%"
	}
	fields := map[string]any{
		"site": site, "site_name": name, "signal": info.Signal, "signal_label": SignalLabel(info.Signal),
		"reason": info.Reason, "window_hours": m.WindowHours,
		"billed": utils.FormatBytes(m.BilledBytes), "billed_bytes": m.BilledBytes,
		"expected": utils.FormatBytes(m.ExpectedBytes), "expected_bytes": m.ExpectedBytes,
		"unexplained": utils.FormatBytes(m.UnexplainedBytes), "unexplained_bytes": m.UnexplainedBytes,
		"threshold": threshold, "ratio_before": m.RatioBefore, "ratio_now": m.RatioNow, "ratio_adjusted": m.RatioAdjusted,
		"drop_pct": m.DropPct, "stopped_entrances": ent.stoppedText(), "paused": m.Paused, "pause_pending": m.PausePending,
		"missing_downloaders": strings.Join(uniqueNames(m.Missing, out.unreachable), "、"),
		"tripped_at":          info.TrippedAt.Local().Format("2006-01-02 15:04:05"), "resume_hint": hint,
	}
	return Notice{
		Kind: NoticeTripped, Site: site, EventKey: strconv.FormatInt(info.TrippedAt.Unix(), 10),
		Title: fmt.Sprintf("分享率保护：%s 已停止新增下载", name), Text: b.String(),
		Event:      notify.NewEvent(notify.EventRatioGuardTripped, info.TrippedAt, fields),
		ChannelIDs: set.ChannelIDs,
	}
}

// uniqueNames 合并几份名字，去掉重复的（台账没读到与暂停时没读到的常是同一台下载器），保持先后顺序。
func uniqueNames(lists ...[]string) []string {
	var out []string
	for _, l := range lists {
		for _, n := range l {
			if !slices.Contains(out, n) {
				out = append(out, n)
			}
		}
	}
	return out
}

// resumedNotice 是恢复的通知。
func resumedNotice(site string, trippedAt time.Time, by Actor, res ResumeResult, at time.Time, set core.RatioGuardSettings) Notice {
	name := DisplayName(site)
	text := res.Message + "。\n· 恢复人：" + by.String() + "\n· 基线从现在重新开始，6 小时以后才会再判断"
	key := strconv.FormatInt(trippedAt.Unix(), 10)
	tripped := ""
	if !trippedAt.IsZero() {
		tripped = trippedAt.Local().Format("2006-01-02 15:04:05")
	}
	return Notice{
		Kind: NoticeResumed, Site: site, EventKey: key,
		Title: fmt.Sprintf("分享率保护：%s 已恢复", name), Text: text,
		Event: notify.NewEvent(notify.EventRatioGuardResumed, at, map[string]any{
			"site": site, "site_name": name, "tripped_at": tripped, "resumed_by": by.String(),
			"resume_torrents": res.ResumeTorrents, "resumed": res.Resumed, "resume_pending": res.Pending,
			"gone": res.Gone, "kept": res.Kept,
		}),
		ChannelIDs: set.ChannelIDs,
	}
}

func (g *Guard) send(ctx context.Context, n Notice) {
	if g.cfg.Notifier == nil {
		return
	}
	if err := g.cfg.Notifier.Notify(context.WithoutCancel(ctx), n); err != nil {
		g.cfg.Logger.Warnf("[分享率保护] %s 的%s通知没写进投递表: %v", n.Site, map[string]string{NoticeTripped: "触发", NoticeResumed: "恢复"}[n.Kind], err)
	}
}

func (g *Guard) siteEntrances(ctx context.Context, site string) Entrances {
	enabled, _, err := g.enabledSites(ctx)
	if err != nil {
		return Entrances{}
	}
	ent, err := g.entrances(ctx, enabled)
	if err != nil || ent[site] == nil {
		return Entrances{}
	}
	return *ent[site]
}

func (g *Guard) notifyTripped(ctx context.Context, site string, info TripInfo, m Metrics, out pauseOutcome, set core.RatioGuardSettings) {
	g.send(ctx, trippedNotice(site, info, m, g.siteEntrances(ctx, site), out, set))
}

func (g *Guard) notifyResumed(ctx context.Context, site string, trippedAt time.Time, by Actor, res ResumeResult) {
	g.send(ctx, resumedNotice(site, trippedAt, by, res, g.now(), g.settings()))
}
