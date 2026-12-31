package qbitcompat

import (
	"net/http"
	"net/url"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/sunerpy/pt-tools/internal/apitoken"
	"github.com/sunerpy/pt-tools/internal/guard"
	"github.com/sunerpy/pt-tools/models"
)

// heldRow 在暂停表里记一行（这台下载器上的种子）。
func (e *env) heldRow(site, hash, state string) {
	e.t.Helper()
	require.NoError(e.t, e.db.Create(&models.RatioGuardPaused{
		Site: site, DownloaderID: e.dlSet.ID, InfoHash: hash, State: state, CreatedAt: e.now, UpdatedAt: e.now,
	}).Error)
}

// 外部程序经兼容入口开始种子（torrents/start 与 torrents/resume）属于自动化，不算用户手动开始：
// 站点的分享率保护已触发、暂停表里是 pausing 或 paused 的种子跳过不开始，其余照常；按 qB 的语义仍回 200，
// 审计记 denied:ratio_guard，写明跳过了几个与原因。站点没触发、或用户已经手动开过（user_resumed）的照常开始。
func TestResumeSkipsRatioGuardHeld(t *testing.T) {
	e := newEnv(t)
	ck := e.login(e.token(apitoken.ScopeQbitCompat))
	_, err := SaveSettings(t.Context(), e.db, Settings{FullControl: true})
	require.NoError(t, err)
	e.tripForCompat("hdsky")
	e.heldRow("hdsky", hashMovie, models.RatioGuardRowPaused)
	e.heldRow("hdsky", hashDebian, models.RatioGuardRowPausing)
	e.heldRow("hdtime", hashTR, models.RatioGuardRowPaused) // hdtime 没触发

	w := e.do(http.MethodPost, "/api/v2/torrents/start", url.Values{"hashes": {"all"}}, ck)
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	assert.Empty(t, w.Body.String())
	assert.Equal(t, []string{"resume 7"}, e.dl.got(), "保护暂停着的两个不开始，站点没触发的照常")

	// 只给了保护暂停着的：不调下载器，照样回 200
	w = e.do(http.MethodPost, "/api/v2/torrents/resume", url.Values{"hashes": {hashMovie}}, ck)
	require.Equal(t, http.StatusOK, w.Code)
	assert.Empty(t, w.Body.String())
	assert.Len(t, e.dl.got(), 1, "全被跳过时不调下载器")

	a := e.audit.all()
	require.Len(t, a, 2)
	assert.Equal(t, "POST /api/v2/torrents/resume", a[0].Command)
	assert.Equal(t, "denied:ratio_guard", a[0].Result)
	assert.EqualValues(t, 1, a[0].Args["count"], "开始了的个数")
	assert.EqualValues(t, 2, a[0].Args["ratio_guard_held"])
	assert.Equal(t, []string{hashMovie, hashDebian}, a[0].Args["ratio_guard_hashes"])
	assert.Equal(t, []string{guard.BlockedMessage("hdsky")}, a[0].Args["reasons"])
	assert.Equal(t, "denied:ratio_guard", a[1].Result)
	assert.EqualValues(t, 0, a[1].Args["count"])

	// 用户在下载器里手动开过（user_resumed）、或恢复保护时没选恢复种子（kept）的，保护不再管
	require.NoError(t, e.db.Model(&models.RatioGuardPaused{}).Where("info_hash = ?", hashMovie).Update("state", models.RatioGuardRowUserResumed).Error)
	require.NoError(t, e.db.Model(&models.RatioGuardPaused{}).Where("info_hash = ?", hashDebian).Update("state", models.RatioGuardRowKept).Error)
	w = e.do(http.MethodPost, "/api/v2/torrents/resume", url.Values{"hashes": {hashMovie + "|" + hashDebian}}, ck)
	require.Equal(t, http.StatusOK, w.Code)
	assert.Equal(t, "resume "+hashMovie+","+hashDebian, e.dl.got()[1])
	assert.Equal(t, "success", e.audit.all()[2].Result)

	// 暂停（torrents/pause、torrents/stop）不受影响
	require.NoError(t, e.db.Model(&models.RatioGuardPaused{}).Where("info_hash = ?", hashMovie).Update("state", models.RatioGuardRowPaused).Error)
	w = e.do(http.MethodPost, "/api/v2/torrents/stop", url.Values{"hashes": {hashMovie}}, ck)
	require.Equal(t, http.StatusOK, w.Code)
	assert.Equal(t, "pause "+hashMovie, e.dl.got()[2])
	assert.Equal(t, "success", e.audit.all()[3].Result)
}

// 没装分享率保护（或没有站点触发）时开始种子和原来一样；暂停表读不出来时不开始（回 503，不当成没有保护暂停的种子）。
func TestResumeRatioGuardUnavailable(t *testing.T) {
	e := newEnv(t)
	ck := e.login(e.token(apitoken.ScopeQbitCompat))
	e.markCompat(hashMovie)
	t.Cleanup(guard.SwapDefault(nil))
	require.Equal(t, http.StatusOK, e.do(http.MethodPost, "/api/v2/torrents/resume", url.Values{"hashes": {hashMovie}}, ck).Code)
	assert.Equal(t, []string{"resume " + hashMovie}, e.dl.got())

	// 站点已触发，但暂停表这张表没了：读不出来
	e.tripForCompat("hdsky")
	require.NoError(t, e.db.Migrator().DropTable(&models.RatioGuardPaused{}))
	w := e.do(http.MethodPost, "/api/v2/torrents/resume", url.Values{"hashes": {hashMovie}}, ck)
	assert.Equal(t, http.StatusServiceUnavailable, w.Code)
	assert.Len(t, e.dl.got(), 1, "读不出暂停表时不开始")
	a := e.audit.all()
	require.Len(t, a, 2)
	assert.Equal(t, "success", a[0].Result)
	assert.Equal(t, "error:http_503", a[1].Result)
}
