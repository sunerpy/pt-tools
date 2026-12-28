package web

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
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
