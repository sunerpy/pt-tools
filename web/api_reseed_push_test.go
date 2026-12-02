package web

import (
	"encoding/json"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/sunerpy/pt-tools/global"
	"github.com/sunerpy/pt-tools/models"
)

// 推送前辅种（#933）的设置：默认值与最多等几个小时（只读）；只带要改的项，没带的保留；来源、做法不对回 400；
// 不要 IYUU token；记录按来源筛，来源不对回 400。
func TestReseedAPI_PushSettings(t *testing.T) {
	_, mux := newReseedServer(t)
	w := serveAuthed(mux, http.MethodGet, "/api/reseed/settings", "")
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	var got ReseedSettingsView
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &got))
	assert.False(t, got.PushEnabled)
	assert.Equal(t, []string{"rss", "free_watch"}, got.PushSources)
	assert.Empty(t, got.PushDownloaderIDs)
	assert.Equal(t, "wait", got.PushIncomplete)
	assert.Equal(t, 24, got.PushWaitHours)

	w = serveAuthed(mux, http.MethodPut, "/api/reseed/settings",
		`{"push_enabled":true,"push_sources":["free_watch"],"push_downloader_ids":[2],"push_incomplete":"download"}`)
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &got))
	assert.True(t, got.PushEnabled, "不要 token")
	assert.Equal(t, []string{"free_watch"}, got.PushSources)
	assert.Equal(t, []uint{2}, got.PushDownloaderIDs)
	assert.Equal(t, "download", got.PushIncomplete)

	w = serveAuthed(mux, http.MethodPut, "/api/reseed/settings", `{"interval_hours":6}`)
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &got))
	assert.True(t, got.PushEnabled, "旧页面不带推送项：保留")
	assert.Equal(t, []string{"free_watch"}, got.PushSources)

	for _, body := range []string{
		`{"push_sources":["bogus"]}`, `{"push_incomplete":"later"}`, `{"push_sources":[]}`, `{"push_enabled":"yes"}`,
	} {
		assert.Equal(t, http.StatusBadRequest, serveAuthed(mux, http.MethodPut, "/api/reseed/settings", body).Code, body)
	}

	db := global.GlobalDB.DB
	require.NoError(t, db.Create(&models.ReseedRecord{InfoHash: "a", SiteName: "hdsky", State: models.ReseedFailed}).Error)
	require.NoError(t, db.Create(&models.ReseedRecord{InfoHash: "b", SiteName: "hdsky", State: models.ReseedWaiting, Origin: "rss"}).Error)
	w = serveAuthed(mux, http.MethodGet, "/api/reseed/records?origin=push", "")
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	var page struct {
		Items []struct {
			InfoHash string `json:"info_hash"`
			Origin   string `json:"origin"`
			Result   string `json:"result"`
		} `json:"items"`
	}
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &page))
	require.Len(t, page.Items, 1)
	assert.Equal(t, "b", page.Items[0].InfoHash)
	assert.Equal(t, "rss", page.Items[0].Origin)
	assert.Equal(t, "waiting", page.Items[0].Result)
	w = serveAuthed(mux, http.MethodGet, "/api/reseed/records?origin=iyuu", "")
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &page))
	require.Len(t, page.Items, 1)
	assert.Equal(t, "a", page.Items[0].InfoHash)
	assert.Equal(t, http.StatusBadRequest, serveAuthed(mux, http.MethodGet, "/api/reseed/records?origin=bogus", "").Code)
}
