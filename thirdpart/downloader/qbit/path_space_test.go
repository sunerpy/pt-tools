package qbit

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/sunerpy/pt-tools/thirdpart/downloader"
)

func pathClient(t *testing.T, q *QbitClient) downloader.PathSpaceClient {
	t.Helper()
	c, ok := any(q).(downloader.PathSpaceClient)
	require.True(t, ok, "qBittorrent 应能按目录查询空间")
	return c
}

func TestQbitPathSpace(t *testing.T) {
	const dir = "/media/剧集 A+B?x&y=#/test"
	var authorize atomic.Bool
	var dirs, space atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/v2/app/getDirectoryContent":
			assert.Equal(t, http.MethodGet, r.Method)
			assert.Equal(t, dir, r.URL.Query().Get("dirPath"))
			assert.Equal(t, "dirs", r.URL.Query().Get("mode"))
			dirs.Add(1)
			_, _ = w.Write([]byte(`["/media/secret"]`))
		case "/api/v2/app/getFreeSpaceAtPath":
			assert.Equal(t, http.MethodGet, r.Method)
			assert.Equal(t, dir, r.URL.Query().Get("path"))
			assert.Equal(t, int32(1), dirs.Load())
			space.Add(1)
			if !authorize.Load() {
				w.WriteHeader(http.StatusForbidden)
				return
			}
			_, _ = w.Write([]byte("9007199254740993\n"))
		case "/api/v2/auth/login":
			authorize.Store(true)
			_, _ = w.Write([]byte("Ok."))
		case "/api/v2/app/version":
			_, _ = w.Write([]byte("v5.3.2"))
		default:
			t.Errorf("意外请求 %s", r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()
	q := NewQbitClientForTesting(srv.Client(), srv.URL)
	q.username, q.password = "test", "test"
	got, err := pathClient(t, q).GetFreeSpaceAtPath(t.Context(), dir)
	require.NoError(t, err)
	assert.Equal(t, int64(9007199254740993), got)
	assert.Equal(t, int32(2), space.Load())
}

func TestQbitPathSpaceRejectsAmbiguousResponses(t *testing.T) {
	for _, tc := range []struct {
		name, dirs, space string
		code              int
	}{
		{"missing-dir", "", "999999", 404},
		{"wrong-server", "<html>secret</html>", "999999", 200},
		{"not-a-list", "null", "999999", 200},
		{"trailing-list", "[] secret", "999999", 200},
		{"negative", "[]", "-1", 200},
		{"parse", "[]", "x-secret", 200},
		{"html", "[]", "<html>secret</html>", 200},
		{"trailing", "[]", "42\nsecret", 200},
		{"overflow", "[]", "9223372036854775808", 200},
		{"oversized", "[]", strings.Repeat(" ", 80) + "1", 200},
		{"unsupported", "[]", "secret", 404},
		{"unauthorized", "[]", "secret", 401},
	} {
		t.Run(tc.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				switch r.URL.Path {
				case "/api/v2/app/getDirectoryContent":
					if tc.dirs == "" {
						w.WriteHeader(http.StatusNotFound)
					}
					_, _ = w.Write([]byte(tc.dirs))
				case "/api/v2/app/getFreeSpaceAtPath":
					assert.Equal(t, "[]", tc.dirs, "目录无效时不能查询可能来自父目录的空间")
					w.WriteHeader(tc.code)
					_, _ = w.Write([]byte(tc.space))
				default:
					t.Errorf("不能回退默认目录 %s", r.URL.Path)
				}
			}))
			defer srv.Close()
			q := NewQbitClientForTesting(srv.Client(), srv.URL)
			q.appVersion = "v5.3.2"
			_, err := pathClient(t, q).GetFreeSpaceAtPath(t.Context(), "/secret/target")
			require.Error(t, err)
			assert.NotContains(t, err.Error(), "secret")
			if tc.name == "unsupported" {
				assert.ErrorIs(t, err, downloader.ErrCapabilityUnsupported)
			}
		})
	}
}

func TestQbitPathSpaceLegacyAndCancel(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "/api/v2/sync/maindata", r.URL.Path)
		_, _ = w.Write([]byte(`{"server_state":{"free_space_on_disk":1024}}`))
	}))
	defer srv.Close()
	q := NewQbitClientForTesting(srv.Client(), srv.URL)
	q.appVersion = "v5.1.0"
	c := pathClient(t, q)
	_, err := c.GetFreeSpaceAtPath(t.Context(), "/volume")
	require.ErrorIs(t, err, downloader.ErrCapabilityUnsupported)
	got, err := q.GetClientFreeSpace(t.Context())
	require.NoError(t, err)
	assert.Equal(t, int64(1024), got)
	q.appVersion = "v5.3.2"
	_, err = c.GetFreeSpaceAtPath(t.Context(), "/secret/../other")
	require.Error(t, err)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	_, err = c.GetFreeSpaceAtPath(ctx, "/secret")
	require.ErrorIs(t, err, context.Canceled)
	_, err = c.PathPendingSnapshot(ctx)
	require.ErrorIs(t, err, context.Canceled)
	srv.Close()
	_, err = c.GetFreeSpaceAtPath(t.Context(), "/secret")
	require.Error(t, err)
	assert.NotContains(t, err.Error(), "secret")
}

func TestQbitPathPendingSnapshot(t *testing.T) {
	const data = `[
		{"hash":"AAAA","state":"downloading","amount_left":100,"size":400,"save_path":"/m","download_path":"/d","content_path":"/d/a"},
		{"hash":"Bbbb","state":"stoppedDL","amount_left":9007199254740993,"total_size":9007199254740993,"save_path":"/n","download_path":""},
		{"hash":"moving","state":"moving","amount_left":0,"size":512,"save_path":"/t","download_path":"/tmp"},
		{"hash":"done","state":"uploading","amount_left":0},
		{"hash":"error","state":"error","amount_left":20}
	]`
	srv := newExpiringQbitServer(t, "/api/v2/torrents/info", 200, data, nil)
	q := NewQbitClientForTesting(srv.Client(), srv.URL)
	q.username, q.password = "test", "test"
	got, err := pathClient(t, q).PathPendingSnapshot(t.Context())
	require.NoError(t, err)
	assert.Equal(t, int64(9007199254741093), got.Bytes)
	assert.Equal(t, map[string]struct{}{"aaaa": {}, "bbbb": {}, "moving": {}, "done": {}, "error": {}}, got.Hashes)
	assert.Equal(t, []downloader.PendingItem{
		{SavePath: "/m", DownloadPath: "/d", ContentPath: "/d/a", Remaining: 100, Size: 400},
		{SavePath: "/n", Remaining: 9007199254740993, Size: 9007199254740993},
		{SavePath: "/t", DownloadPath: "/tmp", Remaining: 0, Size: 512, Moving: true},
	}, got.Items)
	srv.mu.Lock()
	defer srv.mu.Unlock()
	assert.Len(t, srv.bodies, 2, "一次 403，一次成功")
}

func TestQbitPathPendingSnapshotRejectsPartial(t *testing.T) {
	const good = `{"hash":"A","state":"downloading","amount_left":125,"size":125,"save_path":"/secret","download_path":""}`
	for _, body := range []string{
		"null", "<html>secret</html>", "[] {}", "[{}]",
		"[" + strings.Replace(good, `"A"`, `""`, 1) + "]",
		"[" + strings.Replace(good, `"downloading"`, `""`, 1) + "]",
		"[" + strings.Replace(good, `"downloading"`, `"unknown"`, 1) + "]",
		"[" + strings.Replace(good, `"amount_left":125`, `"amount_left":null`, 1) + "]",
		"[" + strings.Replace(good, `"amount_left":125`, `"amount_left":-1`, 1) + "]",
		"[" + strings.Replace(good, `"size":125`, `"size":0`, 1) + "]",
		"[" + strings.Replace(good, `"download_path":""`, `"something":1`, 1) + "]",
		"[" + strings.Replace(good, `"/secret"`, `""`, 1) + "]",
		fmt.Sprintf("[%s,%s]", good, strings.ReplaceAll(good, "125", "9223372036854775807")),
	} {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			_, _ = w.Write([]byte(body))
		}))
		got, err := pathClient(t, NewQbitClientForTesting(srv.Client(), srv.URL)).PathPendingSnapshot(t.Context())
		srv.Close()
		require.Error(t, err, body)
		assert.NotContains(t, err.Error(), "secret")
		assert.Empty(t, got)
	}
}

func TestQbitDirectToSavePath(t *testing.T) {
	var added atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "/api/v2/torrents/add", r.URL.Path)
		assert.NoError(t, r.ParseMultipartForm(1<<20))
		form := r.MultipartForm.Value
		assert.Equal(t, []string{"/media/剧集"}, form["savepath"])
		assert.Equal(t, []string{"false"}, form["autoTMM"])
		if added.Add(1) == 1 {
			assert.Equal(t, []string{"false"}, form["useDownloadPath"])
			assert.NotContains(t, form, "downloadPath")
		} else {
			assert.NotContains(t, form, "useDownloadPath")
		}
		_, _ = w.Write([]byte("Ok."))
	}))
	defer srv.Close()
	q := NewQbitClientForTesting(srv.Client(), srv.URL)
	opt := downloader.AddTorrentOptions{DirectToSavePath: true, SavePath: "/media/剧集", AdvanceOptions: map[string]any{"autoTMM": true, "savepath": "/other", "downloadPath": "/tmp", "useDownloadPath": true}}
	_, err := q.AddTorrentFileEx(fixtureTorrentBytes(), opt)
	require.NoError(t, err)
	_, err = q.AddTorrentEx("magnet:?x", downloader.AddTorrentOptions{SavePath: opt.SavePath, ForceSavePath: true})
	require.NoError(t, err)
	for _, bad := range []string{"", "  ", "sub", "/a/../b"} {
		_, err = q.AddTorrentFileEx(fixtureTorrentBytes(), downloader.AddTorrentOptions{DirectToSavePath: true, SavePath: bad})
		require.Error(t, err)
	}
	q.appVersion = "v5.1.0"
	_, err = q.AddTorrentFileEx(fixtureTorrentBytes(), opt)
	assert.ErrorIs(t, err, downloader.ErrCapabilityUnsupported)
	assert.Equal(t, int32(2), added.Load())
}
