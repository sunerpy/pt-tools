package scheduler

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"

	"github.com/sunerpy/pt-tools/core"
	"github.com/sunerpy/pt-tools/global"
	"github.com/sunerpy/pt-tools/models"
)

// 站点的分享率保护已触发：RSS 这一轮整个跳过（不读 RSS、不推暂存的种子），不算出错；恢复保护以后照常运行。
func TestProcessRSSUnified_SkipsGuardTrippedSite(t *testing.T) {
	db, err := core.OpenTestDB(t)
	require.NoError(t, err)
	global.GlobalDB = db
	global.InitLogger(zap.NewNop())
	t.Cleanup(func() { global.GlobalDB = nil })
	require.NoError(t, core.NewConfigStore(db).SaveGlobalSettings(models.SettingsGlobal{
		DownloadDir: t.TempDir(), DefaultIntervalMinutes: 10, DefaultEnabled: true,
	}))
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		hits.Add(1)
		w.Header().Set("Content-Type", "application/rss+xml")
		_, _ = w.Write([]byte(`<?xml version="1.0"?><rss version="2.0"><channel><title>t</title><link>http://x</link><description>d</description></channel></rss>`))
	}))
	t.Cleanup(srv.Close)
	g := installGuard(t, db.DB, "springsunday")

	stub := &procRSSStub{}
	cfg := models.RSSConfig{Name: "r", URL: srv.URL}
	require.NoError(t, processRSSUnified(context.Background(), cfg, stub))
	assert.Zero(t, hits.Load(), "不读 RSS")
	assert.Zero(t, stub.sends, "不推暂存的种子")

	setGuardTripped(t, db.DB, g, "springsunday", false)
	require.NoError(t, processRSSUnified(context.Background(), cfg, stub))
	assert.EqualValues(t, 1, hits.Load())
	assert.Equal(t, 1, stub.sends)
}

// RSS 任务状态写明哪些站点的 RSS 因为分享率保护每一轮都跳过：按站点数在运行的任务（订阅名里有「|」也认得站点）。
func TestRSSStatus_GuardBlockedSites(t *testing.T) {
	db, err := core.OpenTestDB(t)
	require.NoError(t, err)
	m := newTestManager(t)
	for _, j := range []struct{ site, rss string }{{"hdsky", "r1"}, {"hdsky", "a|b"}, {"ourbits", "r1"}} {
		m.Start(models.SiteGroup(j.site), models.RSSConfig{Name: j.rss}, func(ctx context.Context) { <-ctx.Done() })
	}
	st := m.RSSStatus(statusGlobal(false), oneRSS)
	assert.Empty(t, st.GuardBlocked, "没装保护")

	installGuard(t, db.DB, "hdsky")
	st = m.RSSStatus(statusGlobal(false), oneRSS)
	assert.Equal(t, RSSRunning, st.State)
	require.Len(t, st.GuardBlocked, 1)
	assert.Equal(t, "hdsky", st.GuardBlocked[0].Site)
	assert.Equal(t, 2, st.GuardBlocked[0].Jobs)
	assert.False(t, st.GuardBlocked[0].TrippedAt.IsZero())
}
