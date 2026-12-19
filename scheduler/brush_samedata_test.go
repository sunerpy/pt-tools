package scheduler

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	ptinternal "github.com/sunerpy/pt-tools/internal"
	"github.com/sunerpy/pt-tools/models"
	v2 "github.com/sunerpy/pt-tools/site/v2"
)

// brushReseedSwitch 是只回答「推送前辅种现在查不查刷流」的假钩子（检查本身由各测试的假推送决定）。
type brushReseedSwitch struct{ on bool }

func (b *brushReseedSwitch) CheckPushReseed(context.Context, ptinternal.PushReseedQuery) (ptinternal.PushReseedResult, error) {
	return ptinternal.PushReseedResult{}, nil
}

func (b *brushReseedSwitch) PushReseedState(context.Context, ptinternal.PushReseedKey) ptinternal.PushReseedState {
	return ptinternal.PushReseedState{}
}

func (b *brushReseedSwitch) PushReseedEnabled(_ context.Context, source string) bool {
	return b.on && source == ptinternal.SourceKindBrush
}

func withBrushReseed(t *testing.T, on bool) *brushReseedSwitch {
	t.Helper()
	sw := &brushReseedSwitch{on: on}
	ptinternal.SetPushReseeder(sw)
	t.Cleanup(func() { ptinternal.SetPushReseeder(nil) })
	return sw
}

// 推送前辅种只查不辅种（#933 P2）：刷流的推送请求带 Skip；推送回下载器里已有这份数据、或者同一个种子在别的下载器里时
// 记跳过，接着下一个；之后 24 小时挑候选时跳过它，不再下它的种子文件，运行记录里写有几个。推送前辅种关掉、或者来源里
// 去掉了刷流以后，记下的不再跳过（#933 刷流评审）。
func TestBrushSkipsSameData(t *testing.T) {
	for _, status := range []ptinternal.PushStatus{ptinternal.PushStatusSkippedSameData, ptinternal.PushStatusSkippedElsewhere} {
		sw := withBrushReseed(t, true)
		r := newBrushRig(t)
		task := r.task(t, func(bt *models.BrushTask) { bt.MaxDownloading = 5 })
		r.addItem(t, "1", func(i *v2.TorrentItem) { i.Leechers = 90 })
		r.addItem(t, "2", func(i *v2.TorrentItem) { i.Leechers = 50 })
		push := r.mon.cfg.Push
		r.mon.cfg.Push = func(ctx context.Context, req ptinternal.PushTorrentRequest) (*ptinternal.PushTorrentResult, error) {
			if req.TorrentID == "1" && sw.on {
				r.pushes = append(r.pushes, req)
				return &ptinternal.PushTorrentResult{Success: true, Skipped: true, Status: status, Message: "下载器 保种 里已有文件完全相同的种子「A」，不收"}, nil
			}
			return push(ctx, req)
		}
		res, err := r.mon.RunTask(context.Background(), task.ID)
		require.NoError(t, err)
		assert.Equal(t, 1, res.Added, status)
		require.Len(t, res.Skipped, 1)
		assert.Contains(t, res.Skipped[0], "下载器 保种 里已有文件完全相同的种子「A」，不收")
		require.Len(t, r.pushes, 2)
		for _, p := range r.pushes {
			assert.Equal(t, ptinternal.ReseedCheckSkip, p.ReseedCheck)
		}
		assert.Equal(t, []string{"1", "2"}, r.site.downloads)

		// 下一轮：不再下 1 的种子文件
		r.clock.Advance(10 * time.Minute)
		res, err = r.mon.RunTask(context.Background(), task.ID)
		require.NoError(t, err)
		assert.Zero(t, res.Added)
		assert.Equal(t, []string{"1", "2"}, r.site.downloads, "24 小时内不再下它的种子文件")
		rows, _, err := models.NewBrushRepository(r.db.DB).ListRuns(task.ID, 10, 0)
		require.NoError(t, err)
		require.NotEmpty(t, rows)
		assert.Contains(t, stepTexts(rows[0], brushStepInfo), "以前加过的 1 个、别处已有相同数据 1 个、符合条件 0 个")

		// 推送前辅种不再查刷流：记下的不再跳过，又下 1 的种子文件、再推一次；记下的清掉，再打开时从头记
		sw.on = false
		r.clock.Advance(10 * time.Minute)
		_, err = r.mon.RunTask(context.Background(), task.ID)
		require.NoError(t, err)
		assert.Equal(t, []string{"1", "2", "1"}, r.site.downloads, "关掉以后照常挑")
		sw.on = true
		assert.False(t, r.mon.sameDataSkip(task.SiteName)("1"), "关着时跑过一轮：记下的清掉了")
	}
}

// 记下的「别处已有相同数据」按站点与编号认，24 小时以后不再跳过，记新的时顺手清掉过期的。
func TestBrushSameDataTTL(t *testing.T) {
	r := newBrushRig(t)
	m := r.mon
	m.noteSameData("HDSky", "1")
	skip := m.sameDataSkip("hdsky")
	assert.True(t, skip("1"))
	assert.False(t, skip("2"))
	assert.False(t, m.sameDataSkip("mteam")("1"), "别的站点的同一个编号不算")
	r.clock.Advance(sameDataTTL - time.Minute)
	assert.True(t, skip("1"))
	r.clock.Advance(time.Minute)
	assert.False(t, skip("1"), "24 小时以后再试")
	m.noteSameData("hdsky", "2")
	m.sameMu.Lock()
	_, kept := m.sameData["hdsky|1"]
	m.sameMu.Unlock()
	assert.False(t, kept, "过期的清掉")
}

// 同一个种子已在别的下载器里并受免费结束监控（放置闸门拒绝）：刷流跳过它、接着下一个，不再整轮停下；不管推送前辅种开没开
// 都记下，之后 24 小时不再下它的种子文件，运行记录里写有几个（#933 刷流评审）。
func TestBrushSkipsPlacementRejection(t *testing.T) {
	withBrushReseed(t, true)
	r := newBrushRig(t)
	task := r.task(t, func(bt *models.BrushTask) { bt.MaxDownloading = 5 })
	r.addItem(t, "1", func(i *v2.TorrentItem) { i.Leechers = 90 })
	r.addItem(t, "2", func(i *v2.TorrentItem) { i.Leechers = 50 })
	push := r.mon.cfg.Push
	r.mon.cfg.Push = func(ctx context.Context, req ptinternal.PushTorrentRequest) (*ptinternal.PushTorrentResult, error) {
		if req.TorrentID == "1" {
			return &ptinternal.PushTorrentResult{Status: ptinternal.PushStatusRejectedPlacement, Message: "这个种子已在下载器 qb2 里并受免费结束监控，不再推到另一个下载器"}, nil
		}
		return push(ctx, req)
	}
	res, err := r.mon.RunTask(context.Background(), task.ID)
	require.NoError(t, err)
	assert.Equal(t, 1, res.Added, "接着推下一个")
	require.Len(t, res.Skipped, 1)
	assert.Contains(t, res.Skipped[0], "并受免费结束监控")
	assert.Empty(t, res.Stopped, "不整轮停下")

	r.clock.Advance(10 * time.Minute)
	_, err = r.mon.RunTask(context.Background(), task.ID)
	require.NoError(t, err)
	assert.Equal(t, []string{"1", "2"}, r.site.downloads, "24 小时内不再下它的种子文件")
	rows, _, err := models.NewBrushRepository(r.db.DB).ListRuns(task.ID, 10, 0)
	require.NoError(t, err)
	require.NotEmpty(t, rows)
	assert.Contains(t, stepTexts(rows[0], brushStepInfo), "以前加过的 1 个、已在别的下载器里受免费结束监控 1 个、符合条件 0 个")

	// 推送前辅种没开、来源里没选刷流时照样记下：放置闸门和推送前辅种无关
	sw := withBrushReseed(t, false)
	o := newBrushRig(t)
	otask := o.task(t, func(bt *models.BrushTask) { bt.MaxDownloading = 5 })
	o.addItem(t, "1", func(i *v2.TorrentItem) { i.Leechers = 90 })
	o.mon.cfg.Push = func(context.Context, ptinternal.PushTorrentRequest) (*ptinternal.PushTorrentResult, error) {
		return &ptinternal.PushTorrentResult{Status: ptinternal.PushStatusRejectedPlacement, Message: "受免费结束监控"}, nil
	}
	ores, err := o.mon.RunTask(context.Background(), otask.ID)
	require.NoError(t, err)
	assert.Len(t, ores.Skipped, 1)
	assert.True(t, o.mon.placedSkip(otask.SiteName, otask.DownloaderID)("1"), "没查刷流时也记下")
	o.clock.Advance(10 * time.Minute)
	_, err = o.mon.RunTask(context.Background(), otask.ID)
	require.NoError(t, err)
	assert.Equal(t, []string{"1"}, o.site.downloads, "24 小时内不再下它的种子文件")
	// 推送前辅种开开关关（清掉记下的别处已有相同数据）不影响它
	sw.on = true
	_, err = o.mon.RunTask(context.Background(), otask.ID)
	require.NoError(t, err)
	sw.on = false
	_, err = o.mon.RunTask(context.Background(), otask.ID)
	require.NoError(t, err)
	assert.True(t, o.mon.placedSkip(otask.SiteName, otask.DownloaderID)("1"))
	assert.False(t, o.mon.sameDataSkip(otask.SiteName)("1"), "两种分开记")
}

// 记下的「已在别的下载器里受免费结束监控」按站点、推往的下载器与编号认，24 小时以后不再跳过，记新的时顺手清掉过期的。
func TestBrushPlacedTTL(t *testing.T) {
	r := newBrushRig(t)
	m := r.mon
	m.notePlaced("HDSky", 1, "1")
	skip := m.placedSkip("hdsky", 1)
	assert.True(t, skip("1"))
	assert.False(t, skip("2"))
	assert.False(t, m.placedSkip("mteam", 1)("1"), "别的站点的同一个编号不算")
	assert.False(t, m.placedSkip("hdsky", 2)("1"), "推往别的下载器的不算：闸门只拦推往别处的")
	r.clock.Advance(placedTTL - time.Minute)
	assert.True(t, skip("1"))
	r.clock.Advance(time.Minute)
	assert.False(t, skip("1"), "24 小时以后再试")
	m.notePlaced("hdsky", 1, "2")
	m.sameMu.Lock()
	_, kept := m.placed[placedKey("hdsky", 1, "1")]
	m.sameMu.Unlock()
	assert.False(t, kept, "过期的清掉")
}
