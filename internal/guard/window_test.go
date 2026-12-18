package guard

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/sunerpy/pt-tools/models"
)

var (
	t0      = time.Date(2026, 12, 17, 0, 0, 0, 0, time.UTC)
	defTh   = Thresholds{Window: 24 * time.Hour, BillableEnabled: true, BillableBytes: 50 * gib, RatioDropEnabled: true, RatioDropPct: 15}
	tib     = 1024 * gib
	sampleS = func(at time.Time, up, down, bill int64) models.RatioGuardSample {
		return models.RatioGuardSample{At: at, SiteUploaded: up, SiteDownloaded: down, PTBillableCum: bill}
	}
)

// 基线：最新的、至少窗口长度以前的样本；没有时用最早的，但要至少 6 小时以前；恢复时刻以前的不用。
func TestEvaluate_Baseline(t *testing.T) {
	hist := []models.RatioGuardSample{
		sampleS(t0, 100*gib, 50*gib, 0),
		sampleS(t0.Add(2*time.Hour), 100*gib, 51*gib, 0),
		sampleS(t0.Add(20*time.Hour), 100*gib, 60*gib, 0),
	}
	cur := sampleS(t0.Add(26*time.Hour), 100*gib, 200*gib, 0)
	v := Evaluate(hist, cur, time.Time{}, defTh)
	require.True(t, v.Evaluated)
	assert.Equal(t, t0.Add(2*time.Hour), v.Metrics.BaselineAt, "最新的、至少 24 小时以前的")
	assert.Equal(t, 149*gib, v.Metrics.BilledBytes)
	assert.Equal(t, SignalBillable, v.Signal)

	// 没有 24 小时以前的：用最早的，只要至少 6 小时以前
	cur = sampleS(t0.Add(7*time.Hour), 100*gib, 200*gib, 0)
	v = Evaluate(hist, cur, time.Time{}, defTh)
	require.True(t, v.Evaluated)
	assert.Equal(t, t0, v.Metrics.BaselineAt)
	assert.Contains(t, v.Reason, "数据不满一个窗口")

	cur = sampleS(t0.Add(5*time.Hour), 100*gib, 200*gib, 0)
	v = Evaluate(hist, cur, time.Time{}, defTh)
	assert.False(t, v.Evaluated, "不足 6 小时不判断（新站、新装）")
	assert.Contains(t, v.Skip, "6 小时")

	// 刚恢复：恢复以前的样本不再用作基线，恢复后不足 6 小时不判断
	cur = sampleS(t0.Add(26*time.Hour), 100*gib, 200*gib, 0)
	v = Evaluate(hist, cur, t0.Add(21*time.Hour), defTh)
	assert.False(t, v.Evaluated)
	v = Evaluate(hist, cur, t0.Add(19*time.Hour), defTh)
	require.True(t, v.Evaluated)
	assert.Equal(t, t0.Add(20*time.Hour), v.Metrics.BaselineAt)
}

// 盒子案例：一天计费约 1.4 TiB、pt-tools 下的都是免费种（Δ预计≈0）→ 第一次评估就按计费下载异常触发。
func TestEvaluate_BoxCase(t *testing.T) {
	hist := []models.RatioGuardSample{sampleS(t0, 50*tib, 10*tib, 3*gib)}
	cur := sampleS(t0.Add(24*time.Hour), 50*tib+512*gib, 10*tib+1434*gib, 3*gib)
	v := Evaluate(hist, cur, time.Time{}, defTh)
	require.True(t, v.Evaluated)
	assert.Equal(t, SignalBillable, v.Signal)
	assert.Equal(t, 1434*gib, v.Metrics.UnexplainedBytes)
	assert.Zero(t, v.Metrics.ExpectedBytes)
	assert.InDelta(t, 5.0, v.Metrics.RatioBefore, 1e-9)
	assert.Less(t, v.Metrics.DropPct, 15.0, "大账号的分享率降幅不到 15%，靠第一种信号")
	assert.Contains(t, v.Reason, "1.40 TiB")
}

// 正常下付费种的 pt-tools 推送都算在 Δ预计里：不误报（两种信号都不触发）。
func TestEvaluate_PaidDownloadsNotFlagged(t *testing.T) {
	hist := []models.RatioGuardSample{sampleS(t0, 100*gib, 50*gib, 10*gib)}
	cur := sampleS(t0.Add(24*time.Hour), 110*gib, 90*gib, 50*gib)
	v := Evaluate(hist, cur, time.Time{}, defTh)
	require.True(t, v.Evaluated)
	assert.Empty(t, v.Signal)
	assert.Zero(t, v.Metrics.UnexplainedBytes)
	assert.InDelta(t, 2.2, v.Metrics.RatioAdjusted, 1e-9)

	// tracker 汇报滞后：站点暂时少计了一点（无法解释的为负），不触发
	cur = sampleS(t0.Add(24*time.Hour), 110*gib, 80*gib, 50*gib)
	assert.Empty(t, Evaluate(hist, cur, time.Time{}, defTh).Signal)
}

// 账号小、50 GiB 太大时靠分享率下降：降幅达到阈值且有无法解释的计费下载才触发。
func TestEvaluate_RatioDrop(t *testing.T) {
	hist := []models.RatioGuardSample{sampleS(t0, 30*gib, 20*gib, 0)}
	cur := sampleS(t0.Add(24*time.Hour), 31*gib, 30*gib, 0)
	v := Evaluate(hist, cur, time.Time{}, defTh)
	require.True(t, v.Evaluated)
	assert.Equal(t, SignalRatioDrop, v.Signal)
	assert.InDelta(t, 1.5, v.Metrics.RatioBefore, 1e-9)
	assert.InDelta(t, 31.0/30.0, v.Metrics.RatioAdjusted, 1e-9)
	assert.Greater(t, v.Metrics.DropPct, 15.0)

	// 同样的降幅，但都是 pt-tools 下的付费种（可解释）：不触发
	cur = sampleS(t0.Add(24*time.Hour), 31*gib, 30*gib, 10*gib)
	assert.Empty(t, Evaluate(hist, cur, time.Time{}, defTh).Signal)

	// 关掉这种信号以后不触发
	th := defTh
	th.RatioDropEnabled = false
	cur = sampleS(t0.Add(24*time.Hour), 31*gib, 30*gib, 0)
	assert.Empty(t, Evaluate(hist, cur, time.Time{}, th).Signal)
}

// 排除：增量为负（站点改数、魔力兑换）、下载量为 0、无穷分享率（基线下载为 0，只排除分享率信号）。
func TestEvaluate_Exclusions(t *testing.T) {
	hist := []models.RatioGuardSample{sampleS(t0, 100*gib, 500*gib, 0)}
	v := Evaluate(hist, sampleS(t0.Add(24*time.Hour), 100*gib, 400*gib, 0), time.Time{}, defTh)
	assert.False(t, v.Evaluated)
	assert.Contains(t, v.Skip, "回退")
	v = Evaluate(hist, sampleS(t0.Add(24*time.Hour), 90*gib, 600*gib, 0), time.Time{}, defTh)
	assert.False(t, v.Evaluated, "上传回退也不判断")

	zero := []models.RatioGuardSample{sampleS(t0, 100*gib, 0, 0)}
	v = Evaluate(zero, sampleS(t0.Add(24*time.Hour), 120*gib, 0, 0), time.Time{}, defTh)
	assert.False(t, v.Evaluated)
	assert.Contains(t, v.Skip, "下载量为 0")

	// 基线分享率是无穷：不按分享率判断；计费下载异常照样判断
	v = Evaluate(zero, sampleS(t0.Add(24*time.Hour), 120*gib, 10*gib, 0), time.Time{}, defTh)
	require.True(t, v.Evaluated)
	assert.Empty(t, v.Signal)
	assert.InDelta(t, -1.0, v.Metrics.RatioBefore, 1e-9)
	v = Evaluate(zero, sampleS(t0.Add(24*time.Hour), 120*gib, 60*gib, 0), time.Time{}, defTh)
	assert.Equal(t, SignalBillable, v.Signal)
}
