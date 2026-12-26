package web

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/sunerpy/pt-tools/global"
	"github.com/sunerpy/pt-tools/internal/media/organize"
	"github.com/sunerpy/pt-tools/internal/media/subscribe"
	"github.com/sunerpy/pt-tools/internal/media/transfer"
	"github.com/sunerpy/pt-tools/models"
)

func TestMediaItemAPI_DeleteSubscriptionSnapshot(t *testing.T) {
	srv, mux := newSubscribeEnv(t, func(c *subscribe.Config) {
		c.Deleter = organize.New(organize.Config{DB: c.DB})
		c.Guard = func(context.Context) (subscribe.Guard, error) { return noGuard{}, nil }
	})
	srv.registerMediaItemRoutes(mux)
	db := global.GlobalDB.DB
	add := func(season int) uint {
		row := models.MediaSubscription{MediaType: models.MediaKindTV, TMDBID: 1001, Season: season, Status: models.MediaSubActive}
		require.NoError(t, db.Create(&row).Error)
		return row.ID
	}
	const scope = `"media_type":"tv","tmdb_id":1001,"season":1`
	const endpoint = "/api/media/items/delete"
	old := add(1)
	w := serveAuthed(mux, http.MethodPost, endpoint+"/preview", "{"+scope+"}")
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	var p subscribe.DeletePreview
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &p))
	require.Len(t, p.Subscriptions, 1)
	require.Equal(t, old, p.Subscriptions[0].ID)
	require.NoError(t, srv.subscriber.DeleteSubscription(t.Context(), old))
	current := add(1)
	require.NotEqual(t, old, current)
	second := add(2)

	// 只删订阅和组合删除都要在删种、删文件、改订阅前核对预览中的全部编号。
	for _, tc := range []struct {
		name, action, extra string
		status              int
	}{
		{"只删除旧订阅", "delete", fmt.Sprintf(`,"expected_subscription_ids":[%d]`, old), http.StatusConflict},
		{"预览时无订阅", "delete", `,"expected_subscription_ids":[]`, http.StatusConflict},
		{"缺少编号", "delete", "", http.StatusConflict},
		{"空值不能绕过校验", "delete", `,"expected_subscription_ids":null`, http.StatusConflict},
		{"其他季", "pause", fmt.Sprintf(`,"expected_subscription_ids":[%d]`, second), http.StatusConflict},
		{"省略操作时默认暂停也要核对", "", "", http.StatusConflict},
		{"无效编号", "delete", `,"expected_subscription_ids":[0]`, http.StatusBadRequest},
		{"重复编号", "delete", fmt.Sprintf(`,"expected_subscription_ids":[%d,%d]`, current, current), http.StatusBadRequest},
	} {
		t.Run(tc.name, func(t *testing.T) {
			body := fmt.Sprintf(`{%s,"subscription":%q%s}`, scope, tc.action, tc.extra)
			got := serveAuthed(mux, http.MethodPost, endpoint, body)
			assert.Equal(t, tc.status, got.Code, got.Body.String())
			if tc.status == http.StatusConflict {
				assert.Contains(t, got.Body.String(), "重新预览")
			}
		})
	}
	var count int64
	require.NoError(t, db.Model(&models.MediaSubscription{}).Where("id IN ? AND status = ?", []uint{current, second}, models.MediaSubActive).Count(&count).Error)
	require.Equal(t, int64(2), count)

	// 整部剧的快照不能漏季，编号顺序无关。
	all := func(ids string) int {
		body := fmt.Sprintf(`{"media_type":"tv","tmdb_id":1001,"all_seasons":true,"subscription":"delete","expected_subscription_ids":[%s]}`, ids)
		return serveAuthed(mux, http.MethodPost, endpoint, body).Code
	}
	require.Equal(t, http.StatusConflict, all(fmt.Sprint(current)))
	require.Equal(t, http.StatusOK, all(fmt.Sprintf("%d,%d", second, current)))
	require.NoError(t, db.Model(&models.MediaSubscription{}).Where("tmdb_id = ?", 1001).Count(&count).Error)
	assert.Zero(t, count)
}

func TestMediaItemAPI_DeleteSubscriptionCompatibility(t *testing.T) {
	srv, mux := newSubscribeEnv(t, func(c *subscribe.Config) {
		c.Deleter = organize.New(organize.Config{DB: c.DB})
	})
	srv.registerMediaItemRoutes(mux)
	db := global.GlobalDB.DB
	row := models.MediaSubscription{MediaType: models.MediaKindMovie, TMDBID: 278, Status: models.MediaSubPaused}
	require.NoError(t, db.Create(&row).Error)
	const endpoint = "/api/media/items/delete"
	// 旧页面没有预期编号。原本已暂停的订阅不会发生任何变更，仍可用。
	got := serveAuthed(mux, http.MethodPost, endpoint, `{"media_type":"movie","tmdb_id":278,"subscription":"pause"}`)
	require.Equal(t, http.StatusOK, got.Code, got.Body.String())

	target := filepath.Join(t.TempDir(), "test.mkv")
	require.NoError(t, os.WriteFile(target, []byte("movie"), 0o600))
	fid, err := transfer.FileID(target)
	require.NoError(t, err)
	f := models.MediaTransferHistory{
		SourcePath: "/dl/test.mkv", TargetPath: target, TargetFileID: fid, Mode: models.MediaModeCopy, MediaType: row.MediaType,
		TMDBID: row.TMDBID, Status: models.MediaTransferDone, Size: 5,
	}
	require.NoError(t, db.Create(&f).Error)
	// 用户明确带了空快照，但提交时已经有订阅。即使本次只动文件，也要求重新看清单。
	body := fmt.Sprintf(`{"media_type":"movie","tmdb_id":278,"history_ids":[%d],"subscription":"keep","expected_subscription_ids":[]}`, f.ID)
	got = serveAuthed(mux, http.MethodPost, endpoint, body)
	assert.Equal(t, http.StatusConflict, got.Code, got.Body.String())
	assert.FileExists(t, target)
	// 旧版只删文件的请求不改变订阅，保持可用。
	body = fmt.Sprintf(`{"media_type":"movie","tmdb_id":278,"history_ids":[%d],"subscription":"keep"}`, f.ID)
	got = serveAuthed(mux, http.MethodPost, endpoint, body)
	require.Equal(t, http.StatusOK, got.Code, got.Body.String())
	assert.NoFileExists(t, target)
	var kept models.MediaSubscription
	require.NoError(t, db.First(&kept, row.ID).Error)
	assert.Equal(t, models.MediaSubPaused, kept.Status)
}
