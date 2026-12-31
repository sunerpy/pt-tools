package internal

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/golang/mock/gomock"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	"github.com/sunerpy/pt-tools/global"
	"github.com/sunerpy/pt-tools/internal/guard"
	sm "github.com/sunerpy/pt-tools/mocks"
	"github.com/sunerpy/pt-tools/models"
	v2 "github.com/sunerpy/pt-tools/site/v2"
	"github.com/sunerpy/pt-tools/thirdpart/downloader/qbit"
)

// installStagedGuard 装上进程里的分享率保护（t.Cleanup 换回原来的），返回把站点记成已触发的函数。
func installStagedGuard(t *testing.T, db *gorm.DB) (trip func(site string)) {
	t.Helper()
	g := guard.New(guard.Config{DB: db})
	require.NoError(t, g.Load(context.Background()))
	t.Cleanup(guard.SwapDefault(g))
	return func(site string) {
		at := time.Now().UTC()
		require.NoError(t, db.Create(&models.RatioGuardState{Site: site, State: models.RatioGuardTripped, Signal: guard.SignalBillable, TrippedAt: &at}).Error)
		require.NoError(t, g.Load(context.Background()))
	}
}

// stageGuardFiles 在暂存目录里放两个这个站点的种子文件（<站点>-<编号>.torrent）并写好没推送的记录，返回文件路径。
func stageGuardFiles(t *testing.T, db *models.TorrentDB, dir string) []string {
	t.Helper()
	future := time.Now().Add(48 * time.Hour)
	var paths []string
	for _, id := range []string{"101", "102"} {
		data := makeSizedTorrentBytes(t, "guard-"+id, gb)
		path := filepath.Join(dir, "springsunday-"+id+".torrent")
		require.NoError(t, os.WriteFile(path, data, 0o600))
		hash, err := qbit.ComputeTorrentHash(data)
		require.NoError(t, err)
		hash = strings.ToLower(hash)
		pushed := false
		require.NoError(t, db.DB.Create(&models.TorrentInfo{
			SiteName: "springsunday", TorrentID: id, TorrentHash: &hash, IsPushed: &pushed, FreeEndTime: &future,
			TorrentSize: gb, IsDownloaded: true, Title: "guard " + id,
		}).Error)
		paths = append(paths, path)
	}
	return paths
}

func assertGuardHeld(t *testing.T, db *models.TorrentDB, result pushLoopResult, paths []string) {
	t.Helper()
	assert.True(t, result.guardBlocked)
	assert.Zero(t, result.success)
	assert.Zero(t, result.failed, "不算失败")
	for _, p := range paths {
		_, err := os.Stat(p)
		assert.NoError(t, err, "暂存文件保留: %s", p)
	}
	var rows []models.TorrentInfo
	require.NoError(t, db.DB.Where("site_name = ?", "springsunday").Order("torrent_id").Find(&rows).Error)
	require.Len(t, rows, 2)
	assert.Equal(t, guard.BlockedMessage("springsunday"), rows[0].LastError, "原因写进记录")
	assert.Zero(t, rows[0].RetryCount, "不加重试次数")
	assert.Empty(t, rows[1].LastError, "第二个文件这一轮没有再处理")
}

// RSS 暂存推送遇到分享率保护：文件留着、这一轮停下，不算失败，也不加重试次数（达到上限会删文件）。
// 一种是这一轮开始以后才触发、推送前不取锁的判断就看到了（不再读站点复查资格）；另一种是复查资格的时候才触发，
// 由推送入口在读锁里拦下（PushStatusBlockedByGuard）。
func TestRunPushLoop_GuardKeepsStagedFiles(t *testing.T) {
	t.Run("推送前已触发", func(t *testing.T) {
		db := setupDB(t)
		t.Cleanup(func() { global.GlobalDB = nil })
		disableDiskProtect(t, db)
		trip := installStagedGuard(t, db.DB)
		dir := t.TempDir()
		paths := stageGuardFiles(t, db, dir)
		trip("springsunday")

		ctrl := gomock.NewController(t)
		dl := sm.NewMockDownloader(ctrl)
		dl.EXPECT().GetName().Return("qb").AnyTimes()
		revalidated := 0
		sp := &stagedPush{
			rss: models.RSSConfig{PauseOnFreeEnd: true}, dl: dl, dlInfo: &DownloaderInfo{ID: 1, Name: "qb"},
			siteName: "springsunday", attemptStart: time.Now(),
			revalidate: func(context.Context, models.TorrentInfo) (*v2.TorrentItem, error) {
				revalidated++
				return nil, nil
			},
		}
		result := runPushLoop(context.Background(), sp, dir, paths, 0)
		assertGuardHeld(t, db, result, paths)
		assert.Zero(t, revalidated, "不再读站点复查资格")
	})
	t.Run("推送时被拦下", func(t *testing.T) {
		db := setupDB(t)
		t.Cleanup(func() { global.GlobalDB = nil })
		disableDiskProtect(t, db)
		trip := installStagedGuard(t, db.DB)
		dir := t.TempDir()
		paths := stageGuardFiles(t, db, dir)

		ctrl := gomock.NewController(t)
		dl := sm.NewMockDownloader(ctrl)
		dl.EXPECT().GetName().Return("qb").AnyTimes()
		dl.EXPECT().CheckTorrentExists(gomock.Any()).Return(false, nil).AnyTimes()
		// 复查资格时触发：之后的推送在保护的读锁里被拦下，AddTorrentFileEx 不应被调用
		sp := &stagedPush{
			rss: models.RSSConfig{PauseOnFreeEnd: true}, dl: dl, dlInfo: &DownloaderInfo{ID: 1, Name: "qb"},
			siteName: "springsunday", attemptStart: time.Now().Add(-time.Minute),
			revalidate: func(_ context.Context, rec models.TorrentInfo) (*v2.TorrentItem, error) {
				trip("springsunday")
				return &v2.TorrentItem{
					ID: rec.TorrentID, DiscountLevel: v2.DiscountFree, DiscountEndTime: time.Now().Add(48 * time.Hour), FetchedAt: time.Now(),
				}, nil
			},
		}
		result := runPushLoop(context.Background(), sp, dir, paths, 0)
		assertGuardHeld(t, db, result, paths)
	})
}
