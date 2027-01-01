package web

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/sunerpy/pt-tools/global"
	"github.com/sunerpy/pt-tools/models"
)

func TestDownloaderDirectoryVolumeGroup(t *testing.T) {
	s, id := setupDirServer(t)
	mux := http.NewServeMux()
	mux.HandleFunc("/api/downloaders/", s.auth(s.apiDownloaderRouter))
	mux.HandleFunc("/api/downloaders/all-directories", s.auth(s.apiAllDownloaderDirectories))
	s.sessions.put("sess-test", "admin")
	base := fmt.Sprintf("/api/downloaders/%d/directories", id)
	post := func(path, group string) int {
		b, err := json.Marshal(map[string]any{"path": path, "volume_group": group})
		require.NoError(t, err)
		return serveAuthed(mux, http.MethodPost, base, string(b)).Code
	}
	assert.Equal(t, 400, post("relative", "HDD"))
	assert.Equal(t, 400, post("/a", strings.Repeat("甲", 65)))
	assert.Equal(t, 400, post("/a", "bad\nname"))
	w := serveAuthed(mux, http.MethodPost, base, `{"path":"/data","alias":"原目录","volume_group":"  HDD "}`)
	require.Equal(t, 200, w.Code, w.Body.String())
	var got models.DownloaderDirectory
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &got))
	require.True(t, got.IsDefault)
	ep := fmt.Sprintf("%s/%d", base, got.ID)
	for _, uri := range []string{base, "/api/downloaders/all-directories"} {
		w = serveAuthed(mux, http.MethodGet, uri, "")
		require.Equal(t, http.StatusOK, w.Code)
		assert.Contains(t, w.Body.String(), `"volume_group":"HDD"`)
	}
	w = serveAuthed(mux, http.MethodPost, ep+"/set-default", "")
	require.Equal(t, http.StatusOK, w.Code)
	assert.Contains(t, w.Body.String(), `"volume_group":"HDD"`)
	for _, tc := range []struct{ body, want string }{
		{`{"is_default":true,"path":"/data","alias":"新别名"}`, "HDD"},
		{`{"is_default":true,"path":"/media"}`, ""},
		{`{"is_default":true,"path":"/media","volume_group":"新组"}`, "新组"},
		{`{"is_default":true,"path":"/media","volume_group":""}`, ""},
	} {
		w = serveAuthed(mux, http.MethodPut, ep, tc.body)
		require.Equal(t, 200, w.Code, w.Body.String())
		assert.Contains(t, w.Body.String(), `"volume_group":"`+tc.want+`"`)
	}
	require.NoError(t, global.GlobalDB.DB.Model(&models.DownloaderSetting{}).Where("id=?", id).Update("type", "transmission").Error)
	assert.Equal(t, 400, post("/b", "HDD"))
	assert.Equal(t, 400, serveAuthed(mux, http.MethodPut, ep, `{"is_default":true,"volume_group":"HDD"}`).Code)
	assert.Equal(t, 200, post("/b", ""))
}
