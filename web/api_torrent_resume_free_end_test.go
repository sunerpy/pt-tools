package web

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/sunerpy/pt-tools/global"
	"github.com/sunerpy/pt-tools/models"
	"github.com/sunerpy/pt-tools/scheduler"
)

// 在「暂停任务」页恢复免费结束暂停的种子（issue #1079）：记下手动恢复过，免费结束的处理不再暂停它；
// 到期暂停的选择与计划暂停时间留着（自动删种按它认出这个种子归免费结束处理，不按「免费过了没下完」删掉）。
// 别的原因暂停的不记
func TestApiResumeTorrent_FreeEndPauseOverridden(t *testing.T) {
	for reason, want := range map[string]bool{
		"免费期结束，下载未完成":                  true,
		"免费期临近结束，已暂停（未完成）":             true,
		"免费期结束，下载未完成（受保护，没有删除：保留标签）":   true,
		scheduler.PauseReasonPeerRatio: false,
		models.PauseReasonRatioGuard:   false,
	} {
		t.Run(reason, func(t *testing.T) {
			server, _ := setupServerWithFakeDownloader(t, &fakeDownloader{})
			require.NoError(t, global.GlobalDB.DB.AutoMigrate(&models.TorrentInfo{}))
			planned := time.Now().Add(-time.Hour)
			ti := models.TorrentInfo{
				SiteName: "s", TorrentID: "r1", IsPausedBySystem: true, PauseReason: reason,
				PauseOnFreeEnd: true, PausePlannedAt: &planned,
				DownloaderTaskID: "task-r1", DownloaderName: "qb1",
			}
			require.NoError(t, global.GlobalDB.DB.Create(&ti).Error)
			w := httptest.NewRecorder()
			req := httptest.NewRequest(http.MethodPost, fmt.Sprintf("/api/torrents/%d/resume", ti.ID), nil)
			server.apiResumeTorrent(w, req)
			require.Equal(t, http.StatusOK, w.Code, w.Body.String())
			var resp ResumeTorrentResponse
			require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
			assert.True(t, resp.Success)

			var got models.TorrentInfo
			require.NoError(t, global.GlobalDB.DB.First(&got, ti.ID).Error)
			assert.False(t, got.IsPausedBySystem)
			assert.Equal(t, want, got.FreeEndPauseOverridden)
			assert.True(t, got.PauseOnFreeEnd, "到期暂停的选择不改")
			assert.NotNil(t, got.PausePlannedAt)
			if want {
				assert.Contains(t, resp.Message, "不再")
			}
		})
	}
}

// 恢复期间记录变了（1.7.0 发布前评审第二轮）：重新推送后又被暂停（暂停时间不同）、或已经不是系统暂停，
// 恢复接口都不把「手动恢复过」写到新的那一次上，并照实说明
func TestApiResumeTorrent_RecordChangedMeanwhile(t *testing.T) {
	type changeCase struct {
		change   func(id uint) map[string]any
		repaused bool // 同一个任务又被系统暂停：恢复让它跑起来了，要停回去
	}
	cases := map[string]changeCase{
		"又暂停了一次": {func(uint) map[string]any {
			later := time.Now().Add(time.Minute)
			return map[string]any{"paused_at": later}
		}, true},
		"已经不是系统暂停": {func(uint) map[string]any {
			return map[string]any{"is_paused_by_system": false, "pause_reason": ""}
		}, false},
		"暂停原因换了": {func(uint) map[string]any {
			return map[string]any{"pause_reason": scheduler.PauseReasonPeerRatio}
		}, true},
		"转移到了别的下载器（暂停时间与原因没变）": {func(uint) map[string]any {
			return map[string]any{"downloader_name": "qb2", "downloader_task_id": "task-moved"}
		}, false},
		"重新推送成了别的任务又被暂停": {func(uint) map[string]any {
			later := time.Now().Add(time.Minute)
			return map[string]any{"paused_at": later, "downloader_task_id": "task-new"}
		}, false},
	}
	for name, c := range cases {
		change := c.change
		t.Run(name, func(t *testing.T) {
			fake := &fakeDownloader{}
			server, _ := setupServerWithFakeDownloader(t, fake)
			require.NoError(t, global.GlobalDB.DB.AutoMigrate(&models.TorrentInfo{}))
			pausedAt := time.Now().Add(-time.Hour)
			ti := models.TorrentInfo{
				SiteName: "s", TorrentID: "r2", IsPausedBySystem: true, PauseReason: "免费期结束，下载未完成",
				PausedAt: &pausedAt, PauseOnFreeEnd: true, DownloaderTaskID: "task-r2", DownloaderName: "qb1",
			}
			require.NoError(t, global.GlobalDB.DB.Create(&ti).Error)
			fake.onResume = func(string) {
				require.NoError(t, global.GlobalDB.DB.Model(&models.TorrentInfo{}).Where("id = ?", ti.ID).Updates(change(ti.ID)).Error)
			}
			w := httptest.NewRecorder()
			req := httptest.NewRequest(http.MethodPost, fmt.Sprintf("/api/torrents/%d/resume", ti.ID), nil)
			server.apiResumeTorrent(w, req)
			require.Equal(t, http.StatusOK, w.Code, w.Body.String())
			var resp ResumeTorrentResponse
			require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
			assert.True(t, resp.Success)
			assert.Contains(t, resp.Message, "没有改动")
			assert.True(t, resp.Warning)
			var got models.TorrentInfo
			require.NoError(t, global.GlobalDB.DB.First(&got, ti.ID).Error)
			assert.False(t, got.FreeEndPauseOverridden, "不写到新的那一次上")
			if c.repaused {
				assert.Equal(t, []string{"task-r2"}, fake.paused, "按新的这次暂停停回去")
				assert.Contains(t, resp.Message, "停回去")
			} else {
				assert.Empty(t, fake.paused, "不是同一个任务的系统暂停时不动下载器")
			}
		})
	}
}

// 记录没变时照常写上（暂停时间从库里读出来再比，时区与精度不影响）
func TestApiResumeTorrent_SamePauseStillWrites(t *testing.T) {
	server, _ := setupServerWithFakeDownloader(t, &fakeDownloader{})
	require.NoError(t, global.GlobalDB.DB.AutoMigrate(&models.TorrentInfo{}))
	pausedAt := time.Now().Add(-90 * time.Minute)
	ti := models.TorrentInfo{
		SiteName: "s", TorrentID: "r3", IsPausedBySystem: true, PauseReason: "免费期结束，下载未完成",
		PausedAt: &pausedAt, PauseOnFreeEnd: true, DownloaderTaskID: "task-r3", DownloaderName: "qb1",
	}
	require.NoError(t, global.GlobalDB.DB.Create(&ti).Error)
	w := httptest.NewRecorder()
	server.apiResumeTorrent(w, httptest.NewRequest(http.MethodPost, fmt.Sprintf("/api/torrents/%d/resume", ti.ID), nil))
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	var got models.TorrentInfo
	require.NoError(t, global.GlobalDB.DB.First(&got, ti.ID).Error)
	assert.True(t, got.FreeEndPauseOverridden)
	assert.False(t, got.IsPausedBySystem)
}

// 下载器恢复了、记录没写成：照样返回成功，提示可能再被暂停，不说「不再暂停」
func TestApiResumeTorrent_RecordWriteFails(t *testing.T) {
	fake := &fakeDownloader{}
	server, _ := setupServerWithFakeDownloader(t, fake)
	require.NoError(t, global.GlobalDB.DB.AutoMigrate(&models.TorrentInfo{}))
	ti := models.TorrentInfo{
		SiteName: "s", TorrentID: "r4", IsPausedBySystem: true, PauseReason: "免费期结束，下载未完成",
		PauseOnFreeEnd: true, DownloaderTaskID: "task-r4", DownloaderName: "qb1",
	}
	require.NoError(t, global.GlobalDB.DB.Create(&ti).Error)
	fake.onResume = func(string) {
		require.NoError(t, global.GlobalDB.DB.Migrator().DropTable(&models.TorrentInfo{}))
	}
	w := httptest.NewRecorder()
	server.apiResumeTorrent(w, httptest.NewRequest(http.MethodPost, fmt.Sprintf("/api/torrents/%d/resume", ti.ID), nil))
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	var resp ResumeTorrentResponse
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
	assert.True(t, resp.Success)
	assert.Contains(t, resp.Message, "没有写成")
	assert.True(t, resp.Warning)
	assert.NotContains(t, resp.Message, "不再暂停")
}

// 恢复期间同一个任务又被暂停、停回去也失败了：提示到下载器里手动暂停
func TestApiResumeTorrent_RepauseFails(t *testing.T) {
	fake := &fakeDownloader{pauseErr: fmt.Errorf("qb 不通")}
	server, _ := setupServerWithFakeDownloader(t, fake)
	require.NoError(t, global.GlobalDB.DB.AutoMigrate(&models.TorrentInfo{}))
	pausedAt := time.Now().Add(-time.Hour)
	ti := models.TorrentInfo{
		SiteName: "s", TorrentID: "r5", IsPausedBySystem: true, PauseReason: "免费期结束，下载未完成",
		PausedAt: &pausedAt, PauseOnFreeEnd: true, DownloaderTaskID: "task-r5", DownloaderName: "qb1",
	}
	require.NoError(t, global.GlobalDB.DB.Create(&ti).Error)
	fake.onResume = func(string) {
		require.NoError(t, global.GlobalDB.DB.Model(&models.TorrentInfo{}).Where("id = ?", ti.ID).
			Update("paused_at", time.Now().Add(time.Minute)).Error)
	}
	w := httptest.NewRecorder()
	server.apiResumeTorrent(w, httptest.NewRequest(http.MethodPost, fmt.Sprintf("/api/torrents/%d/resume", ti.ID), nil))
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	var resp ResumeTorrentResponse
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
	assert.True(t, resp.Warning)
	assert.Contains(t, resp.Message, "手动暂停")
}

// samePause：同一个下载器上的同一个任务、暂停原因与时间都一样才算同一次暂停
func TestSamePause(t *testing.T) {
	at := time.Date(2026, 12, 29, 8, 0, 0, 0, time.UTC)
	base := models.TorrentInfo{
		IsPausedBySystem: true, PauseReason: "免费期结束，下载未完成", PausedAt: &at,
		DownloaderName: "qb1", DownloaderTaskID: "h1",
	}
	same := base
	local := at.In(time.FixedZone("CST", 8*3600))
	same.PausedAt = &local
	assert.True(t, samePause(base, same), "同一时刻换了时区")
	for name, mut := range map[string]func(*models.TorrentInfo){
		"不是系统暂停": func(c *models.TorrentInfo) { c.IsPausedBySystem = false },
		"原因不同":   func(c *models.TorrentInfo) { c.PauseReason = "做种竞争度过高" },
		"时间不同":   func(c *models.TorrentInfo) { later := at.Add(time.Second); c.PausedAt = &later },
		"一边没有时间": func(c *models.TorrentInfo) { c.PausedAt = nil },
		"下载器不同":  func(c *models.TorrentInfo) { c.DownloaderName = "qb2" },
		"任务不同":   func(c *models.TorrentInfo) { c.DownloaderTaskID = "h2" },
	} {
		cur := base
		mut(&cur)
		assert.False(t, samePause(base, cur), name)
	}
	bothNil, bothNilCur := base, base
	bothNil.PausedAt, bothNilCur.PausedAt = nil, nil
	assert.True(t, samePause(bothNil, bothNilCur))
}

// 恢复的锁：同一条记录排队，不同记录互不等待；等锁时请求取消了就不再等；用完的锁从表里删掉
func TestResumeKeyedLock(t *testing.T) {
	k := &keyedLock{m: map[uint64]*keyedEntry{}}
	unlock5, err := k.lock(context.Background(), 5)
	require.NoError(t, err)

	unlock69, err := k.lock(context.Background(), 69) // 69 % 64 == 5：不同记录不等
	require.NoError(t, err)
	unlock69()

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	_, err = k.lock(ctx, 5)
	require.ErrorIs(t, err, context.DeadlineExceeded, "同一条记录在用：等到取消就放弃")

	got := make(chan struct{})
	go func() {
		u, lerr := k.lock(context.Background(), 5)
		if lerr == nil {
			u()
		}
		close(got)
	}()
	unlock5()
	unlock5() // 重复调用无害
	select {
	case <-got:
	case <-time.After(2 * time.Second):
		t.Fatal("放开以后排着的请求拿得到锁")
	}
	k.mu.Lock()
	defer k.mu.Unlock()
	assert.Empty(t, k.m, "用完的锁删掉")
}

// 同一条记录的上一个恢复还没做完、这次请求已经取消：不再等，返回 503，也不去恢复下载器
func TestApiResumeTorrent_CancelledWhileWaiting(t *testing.T) {
	resumed := 0
	fake := &fakeDownloader{onResume: func(string) { resumed++ }}
	server, _ := setupServerWithFakeDownloader(t, fake)
	require.NoError(t, global.GlobalDB.DB.AutoMigrate(&models.TorrentInfo{}))
	ti := models.TorrentInfo{
		SiteName: "s", TorrentID: "r6", IsPausedBySystem: true, PauseReason: "免费期结束，下载未完成",
		DownloaderTaskID: "task-r6", DownloaderName: "qb1",
	}
	require.NoError(t, global.GlobalDB.DB.Create(&ti).Error)
	unlock, err := resumeLocks.lock(context.Background(), uint64(ti.ID))
	require.NoError(t, err)
	defer unlock()

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, fmt.Sprintf("/api/torrents/%d/resume", ti.ID), nil).WithContext(ctx)
	server.apiResumeTorrent(w, req)
	assert.Equal(t, http.StatusServiceUnavailable, w.Code)
	assert.Zero(t, resumed)
}

// 锁是空的、请求已经取消：select 可能挑到拿锁，拿到了也要放回去并返回取消（第六轮评审）；handler 不恢复下载器
func TestResumeKeyedLock_CancelledButFree(t *testing.T) {
	k := &keyedLock{m: map[uint64]*keyedEntry{}}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	for range 50 { // select 在两边都就绪时随机挑，多试几次两条路都会走到
		_, err := k.lock(ctx, 9)
		require.ErrorIs(t, err, context.Canceled)
	}
	k.mu.Lock()
	assert.Empty(t, k.m, "没有留下锁")
	k.mu.Unlock()
	unlock, err := k.lock(context.Background(), 9)
	require.NoError(t, err, "锁没有被漏掉")
	unlock()
}

func TestApiResumeTorrent_CancelledBeforeResume(t *testing.T) {
	resumed := 0
	fake := &fakeDownloader{onResume: func(string) { resumed++ }}
	server, _ := setupServerWithFakeDownloader(t, fake)
	require.NoError(t, global.GlobalDB.DB.AutoMigrate(&models.TorrentInfo{}))
	ti := models.TorrentInfo{
		SiteName: "s", TorrentID: "r7", IsPausedBySystem: true, PauseReason: "免费期结束，下载未完成",
		DownloaderTaskID: "task-r7", DownloaderName: "qb1",
	}
	require.NoError(t, global.GlobalDB.DB.Create(&ti).Error)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, fmt.Sprintf("/api/torrents/%d/resume", ti.ID), nil).WithContext(ctx)
	server.apiResumeTorrent(w, req)
	assert.Equal(t, http.StatusServiceUnavailable, w.Code)
	assert.Zero(t, resumed, "请求已经取消：不恢复下载器")
	var got models.TorrentInfo
	require.NoError(t, global.GlobalDB.DB.First(&got, ti.ID).Error)
	assert.True(t, got.IsPausedBySystem, "记录不动")
}

// lateCancelCtx 前几次问 Err 都说没取消，之后说已取消：模拟拿到锁以后、发给下载器之前请求被取消
type lateCancelCtx struct {
	context.Context
	calls atomic.Int32
	after int32
}

func (c *lateCancelCtx) Err() error {
	if c.calls.Add(1) > c.after {
		return context.Canceled
	}
	return nil
}

// 拿到锁、取到下载器以后请求才取消：发给下载器之前再看一次，不恢复（第七轮评审：上一条测试到不了这一步）。
// 依次让第 1、2、3……次问 Err 时才说已取消，每次一条新记录；直到不取消的那次走完为止，之前每次都不恢复、记录不动
func TestApiResumeTorrent_CancelledAfterLock(t *testing.T) {
	resumed := 0
	fake := &fakeDownloader{onResume: func(string) { resumed++ }}
	server, _ := setupServerWithFakeDownloader(t, fake)
	require.NoError(t, global.GlobalDB.DB.AutoMigrate(&models.TorrentInfo{}))
	cancelled, succeeded := 0, false
	for after := int32(0); after <= 10; after++ {
		ti := models.TorrentInfo{
			SiteName: "s", TorrentID: fmt.Sprintf("r8-%d", after), IsPausedBySystem: true, PauseReason: "免费期结束，下载未完成",
			DownloaderTaskID: "task-r8", DownloaderName: "qb1",
		}
		require.NoError(t, global.GlobalDB.DB.Create(&ti).Error)
		ctx := &lateCancelCtx{Context: context.Background(), after: after}
		w := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, fmt.Sprintf("/api/torrents/%d/resume", ti.ID), nil).WithContext(ctx)
		server.apiResumeTorrent(w, req)
		if w.Code == http.StatusOK {
			assert.Equal(t, 1, resumed, "不取消时照常恢复")
			succeeded = true
			break
		}
		cancelled++
		assert.Equal(t, http.StatusServiceUnavailable, w.Code, "after=%d", after)
		assert.Contains(t, w.Body.String(), "没有恢复", "after=%d", after)
		assert.Zero(t, resumed, "after=%d：不恢复下载器", after)
		var got models.TorrentInfo
		require.NoError(t, global.GlobalDB.DB.First(&got, ti.ID).Error)
		assert.True(t, got.IsPausedBySystem, "after=%d：记录不动", after)
	}
	assert.GreaterOrEqual(t, cancelled, 2, "拿锁之后的检查也走到了")
	assert.True(t, succeeded, "问 Err 的次数有限：最后一次不取消时走完了恢复")
	resumeLocks.mu.Lock()
	assert.Empty(t, resumeLocks.m, "锁都放回去了")
	resumeLocks.mu.Unlock()
}
