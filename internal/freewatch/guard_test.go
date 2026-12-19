package freewatch

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	ptinternal "github.com/sunerpy/pt-tools/internal"
	"github.com/sunerpy/pt-tools/internal/guard"
	"github.com/sunerpy/pt-tools/models"
	v2 "github.com/sunerpy/pt-tools/site/v2"
)

// setTripped 装上进程里的分享率保护（t.Cleanup 换回原来的），按 tripped 把站点记成已触发或恢复。
func (e *env) setTripped(g *guard.Guard, site string, tripped bool) *guard.Guard {
	e.t.Helper()
	if g == nil {
		require.NoError(e.t, e.db.AutoMigrate(&models.RatioGuardState{}))
		g = guard.New(guard.Config{DB: e.db})
		e.t.Cleanup(guard.SwapDefault(g))
	}
	state := models.RatioGuardOK
	if tripped {
		state = models.RatioGuardTripped
	}
	at := e.Now()
	row := models.RatioGuardState{Site: site}
	require.NoError(e.t, e.db.Where(models.RatioGuardState{Site: site}).FirstOrCreate(&row).Error)
	require.NoError(e.t, e.db.Model(&row).Updates(map[string]any{"state": state, "signal": guard.SignalBillable, "tripped_at": at}).Error)
	require.NoError(e.t, g.Load(e.ctx))
	return g
}

// 站点的分享率保护已触发：不读站点、不推送，按复查间隔照常等，不累计失败次数；推送时才被拦下的也一样。
// 恢复保护以后照常推送。
func TestCheckGuardTrippedKeepsWaiting(t *testing.T) {
	e := newEnv(t)
	w := e.create("1", nil)
	require.NoError(t, e.db.Model(&models.FreeWatch{}).Where("id = ?", w.ID).Update("failures", 2).Error)
	e.setSnap("1", v2.DiscountFree, v2.FreeUntil, 24*time.Hour)
	g := e.setTripped(nil, "hdtime", true)

	e.svc.RunOnce(e.ctx)
	got := e.row(w.ID)
	assert.Equal(t, models.FreeWatchWatching, got.Status)
	assert.Zero(t, got.Failures, "不累计失败次数")
	assert.Equal(t, guard.BlockedMessage("hdtime"), got.Message)
	require.NotNil(t, got.NextCheckAt)
	sameInstant(t, e.Now().Add(NotFreeRetry), *got.NextCheckAt)
	assert.Zero(t, e.reads, "不读站点")
	assert.Empty(t, e.pushes)

	// 读优惠、下种子文件以后才触发：推送入口拦下，照常等
	e.setTripped(g, "hdtime", false)
	e.advance(NotFreeRetry)
	e.pushRes = ptinternal.GuardBlockedResult("hdtime", "")
	e.svc.RunOnce(e.ctx)
	got = e.row(w.ID)
	assert.Equal(t, models.FreeWatchWatching, got.Status)
	assert.Zero(t, got.Failures)
	assert.Equal(t, "免费了，但"+guard.BlockedMessage("hdtime"), got.Message)
	sameInstant(t, e.Now().Add(NotFreeRetry), *got.NextCheckAt)
	assert.Len(t, e.pushes, 1)

	e.advance(NotFreeRetry)
	e.pushRes = nil
	e.svc.RunOnce(e.ctx)
	assert.Equal(t, models.FreeWatchPushed, e.row(w.ID).Status)
	assert.Equal(t, []string{"pushed:1"}, e.kinds())
}
