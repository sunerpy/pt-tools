package subscribe

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	ptinternal "github.com/sunerpy/pt-tools/internal"
	"github.com/sunerpy/pt-tools/internal/guard"
	"github.com/sunerpy/pt-tools/models"
)

// tripGuard 装上进程里的分享率保护（t.Cleanup 换回原来的），把这些站点记成已触发。
func (e *env) tripGuard(sites ...string) {
	e.t.Helper()
	require.NoError(e.t, e.db.AutoMigrate(&models.RatioGuardState{}))
	at := e.Now()
	for _, site := range sites {
		require.NoError(e.t, e.db.Create(&models.RatioGuardState{Site: site, State: models.RatioGuardTripped, Signal: guard.SignalBillable, TrippedAt: &at}).Error)
	}
	g := guard.New(guard.Config{DB: e.db})
	require.NoError(e.t, g.Load(e.ctx))
	e.t.Cleanup(guard.SwapDefault(g))
}

func (e *env) lastRun(subID uint) models.MediaSubscriptionRun {
	e.t.Helper()
	var run models.MediaSubscriptionRun
	require.NoError(e.t, e.db.Where("subscription_id = ?", subID).Order("id DESC").First(&run).Error)
	return run
}

// 分享率保护已触发的站点的候选这一轮不用：改选别的站点的（分数低一些也选）；对得上的都在被保护的站点时不下载，
// 这次运行算等待，不算失败。
func TestEvaluateSkipsGuardTrippedSites(t *testing.T) {
	e := newEnv(t)
	e.enable(nil)
	p, err := e.svc.SaveProfile(e.ctx, 0, ProfileInput{Name: "好", Resolutions: []string{"2160p", "1080p"}})
	require.NoError(t, err)
	m := e.sub(SubscriptionInput{MediaType: models.MediaKindMovie, TMDBID: 693134, ProfileID: p.ID})
	e.search.set(
		e.item("hdsky", "12", "Dune.Part.Two.2024.2160p.UHD.BluRay.x265-FRDS", "沙丘2", 60, 20),
		e.item("mteam", "31", "Dune.Part.Two.2024.1080p.WEB-DL.H264-X", "沙丘2", 8, 50),
	)
	e.tripGuard("hdsky")

	msg, err := e.svc.SearchNow(e.ctx, m.ID)
	require.NoError(t, err)
	assert.Contains(t, msg, "下载了 Dune.Part.Two.2024.1080p.WEB-DL")
	pushes := e.gotPushes()
	require.Len(t, pushes, 1)
	assert.Equal(t, "mteam", pushes[0].SiteID, "改选别的站点")
	steps := e.lastRun(m.ID).Steps
	assert.Contains(t, steps, "站点 "+guard.DisplayName("hdsky")+" 的分享率保护已触发：这个站点对得上的 1 个这一轮不用")

	// 对得上的都在被保护的站点：不下载，这次运行算等待
	e2 := newEnv(t)
	e2.enable(nil)
	p2, err := e2.svc.SaveProfile(e2.ctx, 0, ProfileInput{Name: "好", Resolutions: []string{"2160p", "1080p"}})
	require.NoError(t, err)
	m2 := e2.sub(SubscriptionInput{MediaType: models.MediaKindMovie, TMDBID: 693134, ProfileID: p2.ID})
	e2.search.set(e2.item("hdsky", "12", "Dune.Part.Two.2024.2160p.UHD.BluRay.x265-FRDS", "沙丘2", 60, 20))
	e2.tripGuard("hdsky")
	msg, err = e2.svc.SearchNow(e2.ctx, m2.ID)
	require.NoError(t, err)
	assert.Equal(t, "对得上的 1 个都在分享率保护已触发的站点（"+guard.DisplayName("hdsky")+"），这一轮不下载；恢复保护以后照常下载", msg)
	assert.Empty(t, e2.gotPushes(), "不推送")
	assert.Equal(t, models.MediaRunWaiting, e2.lastRun(m2.ID).Status)
}

// 挑完候选以后才触发（推送入口在读锁里拦下）：没有推送，算等待，不算失败，不记下种子。
func TestEvaluateGuardBlockedPushIsWaiting(t *testing.T) {
	e := newEnv(t)
	e.enable(nil)
	p, err := e.svc.SaveProfile(e.ctx, 0, ProfileInput{Name: "好", Resolutions: []string{"2160p"}})
	require.NoError(t, err)
	m := e.sub(SubscriptionInput{MediaType: models.MediaKindMovie, TMDBID: 693134, ProfileID: p.ID})
	e.search.set(e.item("hdsky", "12", "Dune.Part.Two.2024.2160p.UHD.BluRay.x265-FRDS", "沙丘2", 60, 20))
	e.pushRes = ptinternal.GuardBlockedResult("hdsky", "")

	msg, err := e.svc.SearchNow(e.ctx, m.ID)
	require.NoError(t, err)
	assert.Equal(t, guardHeldPrefix+"Dune.Part.Two.2024.2160p.UHD.BluRay.x265-FRDS："+guard.BlockedMessage("hdsky"), msg)
	assert.Empty(t, e.linked(m.ID))
	assert.Equal(t, models.MediaRunWaiting, e.lastRun(m.ID).Status)
	assert.Empty(t, e.notices)
}
