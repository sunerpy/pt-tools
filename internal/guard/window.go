package guard

import (
	"fmt"
	"time"

	"github.com/sunerpy/pt-tools/models"
	"github.com/sunerpy/pt-tools/utils"
)

// 窗口算法（B2）：基线 = 最新的、至少窗口长度以前的样本；没有时用最早的样本，但它至少要 6 小时以前，否则不判断
// （新站、新装、刚恢复）。恢复时刻以前的样本不再用作基线。
//
// Δ计费 = 现在的站点计费下载量 − 基线的；Δ预计 = 现在的 pt-tools 计费累计 − 基线的；无法解释的计费 = Δ计费 − Δ预计。
// 两种信号，任一触发：
//  1. 计费下载异常：无法解释的计费 ≥ 阈值；
//  2. 分享率异常下降：基线分享率 = 基线上传 / 基线下载，扣掉可解释部分后的现分享率 = 现在上传 / (现在下载 − Δ预计)，
//     后者比前者低阈值以上，且无法解释的计费 > 0。只看下降速度，不看分享率低于某个值（分享率低时正要刷流刷回来）。
//
// 排除：增量为负（站点改数、魔力兑换）、站点下载量为 0、基线分享率是无穷（基线下载量为 0，只排除分享率信号）。
// 台账不完整（这次有启用的下载器没读到）时不判断；同一站点连续不完整超过 6 小时，按读到的数据照常判断。

// MinBaselineAge 是没有窗口长度以前的样本时，最早的样本至少要有多久。
const MinBaselineAge = 6 * time.Hour

// LedgerPartialGrace 是台账连续不完整（有启用的下载器没读到）多久以后按读到的数据照常判断；不超过它时这次不判断。
const LedgerPartialGrace = 6 * time.Hour

// SkipLedgerPartial 是台账不完整、这次不判断时写进状态的原因（站点状态接口与 ChatOps /guard 显示）。
const SkipLedgerPartial = "有下载器没读到，这次不判断"

// Thresholds 是评估用的阈值。
type Thresholds struct {
	Window           time.Duration
	BillableEnabled  bool
	BillableBytes    int64
	RatioDropEnabled bool
	RatioDropPct     float64
}

// Metrics 是一次评估（或触发时）的数据，存进 ratio_guard_states.metrics，接口与通知都用它。
type Metrics struct {
	WindowHours int       `json:"window_hours"`
	BaselineAt  time.Time `json:"baseline_at"`
	At          time.Time `json:"at"`
	// BilledBytes 是站点计费下载的增量（Δ计费），ExpectedBytes 是 pt-tools 预计的计费增量（Δ预计）
	BilledBytes      int64 `json:"billed_bytes"`
	ExpectedBytes    int64 `json:"expected_bytes"`
	UnexplainedBytes int64 `json:"unexplained_bytes"`
	// RatioBefore 是基线分享率，RatioNow 是现在的分享率，RatioAdjusted 是扣掉可解释部分后的现分享率；
	// 下载量为 0（无穷）时为 -1
	RatioBefore   float64 `json:"ratio_before"`
	RatioNow      float64 `json:"ratio_now"`
	RatioAdjusted float64 `json:"ratio_adjusted"`
	// DropPct 是扣掉可解释部分后分享率的降幅（%）
	DropPct        float64 `json:"drop_pct"`
	ThresholdBytes int64   `json:"threshold_bytes"`
	ThresholdPct   float64 `json:"threshold_pct"`
	// LedgerPartial 表示这次有下载器没读到（Δ预计可能偏小），Missing 是它们的名字
	LedgerPartial bool     `json:"ledger_partial"`
	Missing       []string `json:"missing,omitempty"`
	// PartialJudged 表示这次虽然有下载器没读到，但已经连续不完整超过 LedgerPartialGrace，按读到的数据照常判断了
	PartialJudged bool `json:"partial_judged,omitempty"`
	// Paused、PausePending 是触发时暂停成的与还没暂停成的种子数（只在触发的数据里有）
	Paused       int `json:"paused,omitempty"`
	PausePending int `json:"pause_pending,omitempty"`
}

// Verdict 是一次评估的结论。Evaluated 为假时 Skip 写明为什么没判断；Signal 不为空时要触发。
type Verdict struct {
	Evaluated bool
	Skip      string
	Signal    string
	Reason    string
	Metrics   Metrics
}

// ratioOf 是上传 / 下载；下载量为 0 时是 -1（无穷）。
func ratioOf(up, down int64) float64 {
	if down <= 0 {
		return -1
	}
	return float64(up) / float64(down)
}

// Evaluate 按窗口算法评估当前样本。history 是这个站点 cur 以前的样本（按时间从早到晚），floor 是恢复时刻
// （为零表示没有恢复过）。
func Evaluate(history []models.RatioGuardSample, cur models.RatioGuardSample, floor time.Time, th Thresholds) Verdict {
	v := Verdict{Metrics: Metrics{
		WindowHours: int(th.Window / time.Hour), At: cur.At, ThresholdBytes: th.BillableBytes, ThresholdPct: th.RatioDropPct,
		LedgerPartial: cur.LedgerPartial,
	}}
	var base *models.RatioGuardSample
	var earliest *models.RatioGuardSample
	for i := range history {
		s := &history[i]
		if !s.At.Before(cur.At) || (!floor.IsZero() && s.At.Before(floor)) {
			continue
		}
		if earliest == nil || s.At.Before(earliest.At) {
			earliest = s
		}
		if !s.At.After(cur.At.Add(-th.Window)) && (base == nil || s.At.After(base.At)) {
			base = s
		}
	}
	if base == nil {
		if earliest == nil || earliest.At.After(cur.At.Add(-MinBaselineAge)) {
			v.Skip = "数据不足 6 小时，还不判断"
			return v
		}
		base = earliest
	}
	m := &v.Metrics
	m.BaselineAt = base.At
	m.BilledBytes = cur.SiteDownloaded - base.SiteDownloaded
	m.ExpectedBytes = max(cur.PTBillableCum-base.PTBillableCum, 0)
	m.UnexplainedBytes = m.BilledBytes - m.ExpectedBytes
	m.RatioBefore = ratioOf(base.SiteUploaded, base.SiteDownloaded)
	m.RatioNow = ratioOf(cur.SiteUploaded, cur.SiteDownloaded)
	m.RatioAdjusted = ratioOf(cur.SiteUploaded, cur.SiteDownloaded-m.ExpectedBytes)
	switch {
	case cur.SiteDownloaded <= 0:
		v.Skip = "站点下载量为 0"
		return v
	case m.BilledBytes < 0 || cur.SiteUploaded < base.SiteUploaded:
		v.Skip = "站点数据回退（站点改数或魔力兑换），这次不判断"
		return v
	}
	if cur.LedgerPartial {
		// 有下载器没读到：它那份下载量留到下次才记，Δ预计可能偏小，这次不判断；连续不完整超过 LedgerPartialGrace
		// 才按读到的数据判断（下载器长期连不上时不能一直不判断），触发时通知写明
		if partialStreak(history, cur) <= LedgerPartialGrace {
			v.Skip = SkipLedgerPartial
			return v
		}
		m.PartialJudged = true
	}
	v.Evaluated = true
	if m.RatioBefore > 0 && m.RatioAdjusted >= 0 {
		m.DropPct = (m.RatioBefore - m.RatioAdjusted) / m.RatioBefore * 100
	}
	window := fmt.Sprintf("%d 小时", m.WindowHours)
	if base.At.After(cur.At.Add(-th.Window)) {
		window = fmt.Sprintf("%.0f 小时（数据不满一个窗口）", cur.At.Sub(base.At).Hours())
	}
	switch {
	case th.BillableEnabled && th.BillableBytes > 0 && m.UnexplainedBytes >= th.BillableBytes:
		v.Signal = SignalBillable
		v.Reason = fmt.Sprintf("%s内站点计费下载增加 %s，pt-tools 预计 %s，多出 %s（阈值 %s）",
			window, utils.FormatBytes(m.BilledBytes), utils.FormatBytes(m.ExpectedBytes),
			utils.FormatBytes(m.UnexplainedBytes), utils.FormatBytes(th.BillableBytes))
	case th.RatioDropEnabled && m.RatioBefore > 0 && m.RatioAdjusted >= 0 && m.UnexplainedBytes > 0 &&
		m.DropPct >= th.RatioDropPct:
		v.Signal = SignalRatioDrop
		v.Reason = fmt.Sprintf("%s内扣掉 pt-tools 可解释的下载以后，分享率从 %.2f 降到 %.2f（降 %.1f%%，阈值 %.1f%%），无法解释的计费下载 %s",
			window, m.RatioBefore, m.RatioAdjusted, m.DropPct, th.RatioDropPct, utils.FormatBytes(m.UnexplainedBytes))
	}
	return v
}

// partialStreak 是到 cur 为止台账连续不完整的时长：从 cur 往前数连续的不完整样本（history 按时间从早到晚），
// 取最早那一个到 cur 的时间；cur 本身完整时为 0。完整的样本出现以后重新计时。
func partialStreak(history []models.RatioGuardSample, cur models.RatioGuardSample) time.Duration {
	if !cur.LedgerPartial {
		return 0
	}
	since := cur.At
	for i := len(history) - 1; i >= 0; i-- {
		s := history[i]
		if s.At.After(cur.At) {
			continue
		}
		if !s.LedgerPartial {
			break
		}
		since = s.At
	}
	return cur.At.Sub(since)
}

// SignalLabel 是信号的中文名。
func SignalLabel(signal string) string {
	switch signal {
	case SignalBillable:
		return "计费下载异常"
	case SignalRatioDrop:
		return "分享率异常下降"
	}
	return signal
}
