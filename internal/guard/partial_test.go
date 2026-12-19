package guard

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/sunerpy/pt-tools/models"
	"github.com/sunerpy/pt-tools/thirdpart/downloader"
)

// 台账不完整（有启用的下载器没读到）：Δ预计可能偏小，这次不判断；连续不完整超过 6 小时才按读到的数据照常判断。

func partialS(at time.Time, up, down int64) models.RatioGuardSample {
	s := sampleS(at, up, down, 0)
	s.LedgerPartial = true
	return s
}

// 窗口算法：本身能判断、但这次样本不完整时不判断（Skip 写明），数据照算；连续不完整的时长从最近一个完整样本之后的
// 第一个不完整样本算起，超过 6 小时才照常判断并在数据里注明；完整的样本出现以后重新计时。
func TestEvaluate_LedgerPartial(t *testing.T) {
	base := sampleS(t0, 50*tib, 10*tib, 0)

	v := Evaluate([]models.RatioGuardSample{base}, partialS(t0.Add(24*time.Hour), 50*tib+512*gib, 10*tib+1434*gib), time.Time{}, defTh)
	assert.False(t, v.Evaluated)
	assert.Equal(t, "有下载器没读到，这次不判断", v.Skip)
	assert.Empty(t, v.Signal)
	assert.Equal(t, 1434*gib, v.Metrics.BilledBytes, "数据照算，页面上看得到")
	assert.True(t, v.Metrics.LedgerPartial)
	assert.False(t, v.Metrics.PartialJudged)

	// 连续不完整 6 小时整：仍不判断
	hist := []models.RatioGuardSample{base, partialS(t0.Add(18*time.Hour), 50*tib, 10*tib+100*gib)}
	v = Evaluate(hist, partialS(t0.Add(24*time.Hour), 50*tib+512*gib, 10*tib+1434*gib), time.Time{}, defTh)
	assert.False(t, v.Evaluated)
	assert.Equal(t, SkipLedgerPartial, v.Skip)

	// 超过 6 小时：按读到的数据照常判断，注明
	v = Evaluate(hist, partialS(t0.Add(24*time.Hour+time.Minute), 50*tib+512*gib, 10*tib+1434*gib), time.Time{}, defTh)
	require.True(t, v.Evaluated)
	assert.Equal(t, SignalBillable, v.Signal)
	assert.True(t, v.Metrics.PartialJudged)

	// 中间有过一次完整的读取：从它之后重新计时
	hist = []models.RatioGuardSample{
		base, partialS(t0.Add(10*time.Hour), 50*tib, 10*tib+10*gib), sampleS(t0.Add(20*time.Hour), 50*tib, 10*tib+20*gib, 0),
		partialS(t0.Add(21*time.Hour), 50*tib, 10*tib+30*gib),
	}
	v = Evaluate(hist, partialS(t0.Add(26*time.Hour), 50*tib+512*gib, 10*tib+1434*gib), time.Time{}, defTh)
	assert.False(t, v.Evaluated, "完整读取以后只连续不完整 5 小时")
	assert.Equal(t, SkipLedgerPartial, v.Skip)

	// 本身就不判断的（数据不足 6 小时、站点数据回退）保留原来的原因
	v = Evaluate(nil, partialS(t0, 50*tib, 10*tib), time.Time{}, defTh)
	assert.Contains(t, v.Skip, "数据不足 6 小时")
	v = Evaluate([]models.RatioGuardSample{base}, partialS(t0.Add(24*time.Hour), 50*tib, 9*tib), time.Time{}, defTh)
	assert.Contains(t, v.Skip, "站点数据回退")

	// 完整的样本照常判断，不注明
	v = Evaluate([]models.RatioGuardSample{base}, sampleS(t0.Add(24*time.Hour), 50*tib+512*gib, 10*tib+1434*gib, 0), time.Time{}, defTh)
	assert.Equal(t, SignalBillable, v.Signal)
	assert.False(t, v.Metrics.PartialJudged)
}

func (e *env) siteStatus(site string) SiteStatus {
	e.t.Helper()
	view, err := e.g.Status(context.Background())
	require.NoError(e.t, err)
	for _, st := range view.Sites {
		if st.Site == site {
			return st
		}
	}
	e.t.Fatalf("状态里没有站点 %s", site)
	return SiteStatus{}
}

// 经用户信息保存：有下载器没读到时不触发、不通知，站点状态里写「有下载器没读到，这次不判断」与没读到的下载器；
// 同一站点连续不完整超过 6 小时，按读到的数据照常判断，触发时通知写明。
func TestTrip_LedgerPartialNotJudged(t *testing.T) {
	e := newEnv(t)
	e.dl(2).put(downloader.Torrent{InfoHash: "bbbb", Tracker: tracker("hdsky")})
	e.save("hdsky", 50*tib, 10*tib)
	e.setDown(2, true)
	e.advance(24 * time.Hour)
	e.save("hdsky", 50*tib+512*gib, 10*tib+1434*gib)

	_, tripped := e.g.Tripped("hdsky")
	assert.False(t, tripped, "有下载器没读到：这次不触发")
	assert.Empty(t, e.notifier.all())
	st := e.siteStatus("hdsky")
	assert.Equal(t, models.RatioGuardOK, st.State)
	require.NotNil(t, st.LastCheck)
	assert.False(t, st.LastCheck.Evaluated)
	assert.Equal(t, "有下载器没读到，这次不判断", st.LastCheck.Skip)
	require.NotNil(t, st.LastCheck.Metrics)
	assert.Equal(t, []string{"tr"}, st.LastCheck.Metrics.Missing)

	// 连续不完整 5 小时：还是不判断
	e.advance(5 * time.Hour)
	e.save("hdsky", 50*tib+512*gib, 10*tib+1500*gib)
	_, tripped = e.g.Tripped("hdsky")
	assert.False(t, tripped)
	assert.Equal(t, SkipLedgerPartial, e.siteStatus("hdsky").LastCheck.Skip)

	// 超过 6 小时：按读到的数据照常判断，触发；通知写明
	e.advance(2 * time.Hour)
	e.save("hdsky", 50*tib+512*gib, 10*tib+1600*gib)
	_, tripped = e.g.Tripped("hdsky")
	require.True(t, tripped)
	notes := e.notifier.all()
	require.Len(t, notes, 1)
	assert.Contains(t, notes[0].Text, "有下载器连续 6 小时没读到，按读到的数据判断")
	assert.Contains(t, notes[0].Text, "没读到：tr")
	assert.Equal(t, "tr", notes[0].Event.Fields["missing_downloaders"])
	var m Metrics
	require.NoError(t, json.Unmarshal([]byte(e.state("hdsky").Metrics), &m))
	assert.True(t, m.PartialJudged)
	assert.Equal(t, []string{"tr"}, m.Missing)
}

// 恢复读取以后正常：下一次完整的保存照常判断、触发，通知里没有「没读到」的说明。
func TestTrip_LedgerPartialRecovered(t *testing.T) {
	e := newEnv(t)
	e.dl(2)
	e.save("hdsky", 50*tib, 10*tib)
	e.setDown(2, true)
	e.advance(24 * time.Hour)
	e.save("hdsky", 50*tib+512*gib, 10*tib+1434*gib)
	_, tripped := e.g.Tripped("hdsky")
	require.False(t, tripped)

	e.setDown(2, false)
	e.advance(time.Hour)
	e.save("hdsky", 50*tib+512*gib, 10*tib+1500*gib)
	_, tripped = e.g.Tripped("hdsky")
	require.True(t, tripped, "读到了全部下载器：照常判断")
	notes := e.notifier.all()
	require.Len(t, notes, 1)
	assert.NotContains(t, notes[0].Text, "没读到")
	var m Metrics
	require.NoError(t, json.Unmarshal([]byte(e.state("hdsky").Metrics), &m))
	assert.False(t, m.LedgerPartial)
	assert.False(t, m.PartialJudged)
}
