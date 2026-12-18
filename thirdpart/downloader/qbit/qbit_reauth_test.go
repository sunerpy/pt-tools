package qbit

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/sunerpy/pt-tools/thirdpart/downloader"
)

// expiringQbitServer 模拟会话过期或被挤掉：target 第一次回 403，登录以后再回 okStatus/okBody。
type expiringQbitServer struct {
	*httptest.Server
	mu     sync.Mutex
	logins int
	bodies [][]byte // target 每次收到的 body
	types  []string // target 每次收到的 Content-Type
}

func newExpiringQbitServer(t *testing.T, target string, okStatus int, okBody string, extra map[string]int) *expiringQbitServer {
	t.Helper()
	s := &expiringQbitServer{}
	s.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		switch r.URL.Path {
		case "/api/v2/auth/login":
			s.mu.Lock()
			s.logins++
			s.mu.Unlock()
			_, _ = w.Write([]byte("Ok."))
		case "/api/v2/app/version":
			w.WriteHeader(http.StatusNotFound) // 版本探测不到，按旧版处理
		case target:
			s.mu.Lock()
			s.bodies = append(s.bodies, body)
			s.types = append(s.types, r.Header.Get("Content-Type"))
			first := len(s.bodies) == 1
			s.mu.Unlock()
			if first {
				w.WriteHeader(http.StatusForbidden)
				return
			}
			w.WriteHeader(okStatus)
			_, _ = w.Write([]byte(okBody))
		default:
			if code, ok := extra[r.URL.Path]; ok {
				w.WriteHeader(code)
				return
			}
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(s.Close)
	return s
}

// runWithin 在 d 之内跑完 fn；重新登录时在锁里再拿锁会卡死，这里用超时把它当失败报出来。
func runWithin(t *testing.T, d time.Duration, fn func() error) error {
	t.Helper()
	done := make(chan error, 1)
	go func() { done <- fn() }()
	select {
	case err := <-done:
		return err
	case <-time.After(d):
		t.Fatal("调用没有按时返回（重新登录时卡在锁上？）")
		return nil
	}
}

// 会话过期或被别的客户端挤掉以后，第一次写操作也要能成：回 403 时重新登录，再用同样的内容重发一次。
func TestWritePaths_ReauthOn403AndResendSameBody(t *testing.T) {
	cases := []struct {
		name     string
		target   string
		okStatus int
		okBody   string
		call     func(c *QbitClient) error
	}{
		{"delete", "/api/v2/torrents/delete", http.StatusOK, "", func(c *QbitClient) error {
			return c.RemoveTorrents([]string{"h1"}, false)
		}},
		{"setCategory", "/api/v2/torrents/setCategory", http.StatusOK, "", func(c *QbitClient) error {
			return c.SetTorrentCategory("h1", "movies")
		}},
		{"removeTags", "/api/v2/torrents/removeTags", http.StatusOK, "", func(c *QbitClient) error {
			return c.RemoveTorrentTags([]string{"h1"}, "t1")
		}},
		{"stop", "/api/v2/torrents/stop", http.StatusOK, "", func(c *QbitClient) error {
			return c.PauseTorrents([]string{"h1", "h2"})
		}},
		{"start", "/api/v2/torrents/start", http.StatusOK, "", func(c *QbitClient) error {
			return c.ResumeTorrents([]string{"h1"})
		}},
		{"createCategory", "/api/v2/torrents/createCategory", http.StatusOK, "", func(c *QbitClient) error {
			return c.CreateCategory("movies", "/dl/movies")
		}},
		{"addURL", "/api/v2/torrents/add", http.StatusOK, "Ok.", func(c *QbitClient) error {
			res, err := c.AddTorrentEx("https://example.invalid/t.torrent", downloader.AddTorrentOptions{Category: "movies"})
			if err == nil && !res.Success {
				t.Errorf("加入结果应为成功: %+v", res)
			}
			return err
		}},
		{"addFile", "/api/v2/torrents/add", http.StatusOK, "Ok.", func(c *QbitClient) error {
			res, err := c.AddTorrentFileEx(fixtureTorrentBytes(), downloader.AddTorrentOptions{SavePath: "/dl"})
			if err == nil && !res.Success {
				t.Errorf("加入结果应为成功: %+v", res)
			}
			return err
		}},
		{"addFileLegacy", "/api/v2/torrents/add", http.StatusOK, "Ok.", func(c *QbitClient) error {
			return c.AddTorrentWithPath(fixtureTorrentBytes(), "movies", "t1", "/dl")
		}},
		{"diskSpace", "/api/v2/sync/maindata", http.StatusOK, `{"server_state":{"free_space_on_disk":123}}`, func(c *QbitClient) error {
			got, err := c.GetDiskSpace(context.Background())
			if err == nil {
				assert.Equal(t, int64(123), got)
			}
			return err
		}},
		{"pendingSnapshot", "/api/v2/torrents/info", http.StatusOK, `[{"hash":"AB","state":"downloading","amount_left":10}]`, func(c *QbitClient) error {
			snap, err := c.IncompletePendingSnapshot(context.Background())
			if err == nil {
				assert.Equal(t, int64(10), snap.Bytes)
			}
			return err
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			srv := newExpiringQbitServer(t, tc.target, tc.okStatus, tc.okBody, nil)
			c := newVersionTestClient(srv.URL)

			err := runWithin(t, 5*time.Second, func() error { return tc.call(c) })
			require.NoError(t, err)

			srv.mu.Lock()
			defer srv.mu.Unlock()
			assert.Equal(t, 1, srv.logins, "403 后重新登录一次")
			require.Len(t, srv.bodies, 2, "重新登录后重发一次")
			assert.Equal(t, srv.bodies[0], srv.bodies[1], "重发的 body 与第一次相同")
			assert.Equal(t, srv.types[0], srv.types[1], "重发的 Content-Type（含 multipart 边界）与第一次相同")
			assert.True(t, c.IsHealthy())
		})
	}
}

// 5.0 以前没有 torrents/stop、start（回 404）时退回 pause、resume：退回的这一次同样会在 403 时重新登录后重发。
func TestPauseResume_LegacyFallbackReauthOn403(t *testing.T) {
	srv := newExpiringQbitServer(t, "/api/v2/torrents/resume", http.StatusOK, "",
		map[string]int{"/api/v2/torrents/start": http.StatusNotFound})
	c := newVersionTestClient(srv.URL)

	require.NoError(t, runWithin(t, 5*time.Second, func() error { return c.ResumeTorrents([]string{"h1"}) }))
	srv.mu.Lock()
	defer srv.mu.Unlock()
	assert.Equal(t, 1, srv.logins)
	require.Len(t, srv.bodies, 2)
	assert.Equal(t, srv.bodies[0], srv.bodies[1])
}

// 重新登录失败（例如 IP 被封，登录也回 403）时报出重新登录失败，不重发。
func TestWritePaths_ReauthFailureReported(t *testing.T) {
	var calls int
	var mu sync.Mutex
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/v2/torrents/delete" {
			mu.Lock()
			calls++
			mu.Unlock()
		}
		w.WriteHeader(http.StatusForbidden)
	}))
	defer srv.Close()
	c := newVersionTestClient(srv.URL)

	err := runWithin(t, 5*time.Second, func() error { return c.RemoveTorrents([]string{"h1"}, true) })
	require.Error(t, err)
	assert.Contains(t, err.Error(), "re-authentication failed")
	mu.Lock()
	assert.Equal(t, 1, calls)
	mu.Unlock()
}

// 旧版 qBittorrent 成功只回 200，新版会回 204；没探测到版本时也认 2xx。
func TestWritePaths_Accept2xxWithoutVersion(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))
	defer srv.Close()
	c := coverageTestClient(srv.URL, false)

	require.NoError(t, c.RemoveTorrents([]string{"h1"}, false))
	require.NoError(t, c.PauseTorrents([]string{"h1"}))
	require.NoError(t, c.SetTorrentSavePath("h1", "/dl"))
	require.NoError(t, c.CreateCategory("movies", ""))
}

// torrents/add 的结果按状态码与 body 判断，不看探测到的版本：版本探测失败的 5.2+ 也不能把 409 当成别的错误
// （推送的 undo 认「明确没加」）、把 202 当成失败。
func TestAddTorrent_ResultIndependentOfVersion(t *testing.T) {
	type want struct {
		success  bool
		err      bool
		rejected bool
		hash     string
		msg      string
	}
	fileHash, err := ComputeTorrentHash(fixtureTorrentBytes())
	require.NoError(t, err)
	jsonBody := func(success, pending, failure int, ids ...string) string {
		b, _ := json.Marshal(map[string]any{
			"success_count": success, "pending_count": pending, "failure_count": failure, "added_torrent_ids": ids,
		})
		return string(b)
	}
	cases := []struct {
		name   string
		status int
		body   string
		file   want
		url    want
	}{
		{"409 已存在", http.StatusConflict, "", want{msg: "已存在"}, want{msg: "已存在"}},
		{"202 等待中", http.StatusAccepted, "", want{success: true, hash: fileHash}, want{success: true}},
		{
			"202 JSON 等待中", http.StatusAccepted, jsonBody(0, 1, 0, "hash-pending"),
			want{success: true, hash: "hash-pending", msg: "待定 1"},
			want{success: true, hash: "hash-pending", msg: "待定 1"},
		},
		{"200 JSON 全部失败", http.StatusOK, jsonBody(0, 0, 1), want{msg: "失败 1"}, want{msg: "失败 1"}},
		{
			"200 JSON 成功", http.StatusOK, jsonBody(1, 0, 0, "hash-ok"),
			want{success: true, hash: "hash-ok"},
			want{success: true, hash: "hash-ok"},
		},
		{"200 Fails.", http.StatusOK, "Fails.", want{err: true, rejected: true}, want{err: true, rejected: true}},
		{"200 Fails. 带换行", http.StatusOK, "Fails.\n", want{err: true, rejected: true}, want{err: true, rejected: true}},
		{"200 Ok.", http.StatusOK, "Ok.", want{success: true, hash: fileHash}, want{success: true}},
		{"204", http.StatusNoContent, "", want{success: true, hash: fileHash}, want{success: true}},
		{"500", http.StatusInternalServerError, "boom", want{err: true}, want{err: true}},
		{"400", http.StatusBadRequest, "", want{err: true}, want{err: true}},
	}
	check := func(t *testing.T, w want, res downloader.AddTorrentResult, err error) {
		t.Helper()
		if w.err {
			require.Error(t, err)
			assert.Equal(t, w.rejected, errors.Is(err, downloader.ErrAddRejected), "ErrAddRejected 只在明确一个都没加时")
		} else {
			require.NoError(t, err)
		}
		assert.Equal(t, w.success, res.Success)
		if w.hash != "" {
			assert.Equal(t, w.hash, res.Hash)
		}
		if w.msg != "" {
			assert.Contains(t, res.Message, w.msg)
		}
	}
	for _, tc := range cases {
		for _, v520 := range []bool{false, true} {
			name := tc.name + "/版本未知"
			if v520 {
				name = tc.name + "/5.2+"
			}
			t.Run(name, func(t *testing.T) {
				srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					w.WriteHeader(tc.status)
					_, _ = w.Write([]byte(tc.body))
				}))
				defer srv.Close()
				c := coverageTestClient(srv.URL, v520)

				res, err := c.AddTorrentFileEx(fixtureTorrentBytes(), downloader.AddTorrentOptions{})
				check(t, tc.file, res, err)
				res, err = c.AddTorrentEx("magnet:?xt=urn:btih:abc", downloader.AddTorrentOptions{})
				check(t, tc.url, res, err)
			})
		}
	}
}

// cloningJarDoer 带 Cookie jar，发请求前先复制一份请求：和生产的 requests 会话一样不改调用方的请求
// （http.Client 会把 jar 里的 Cookie 加进传进来的那个请求，重发 Clone 出来的请求时会多带一个旧 SID）。
type cloningJarDoer struct{ client *http.Client }

func (d *cloningJarDoer) Do(req *http.Request) (*http.Response, error) {
	return d.client.Do(req.Clone(req.Context()))
}

// qBittorrent 每登录一次就多一个会话（5.3 起默认最多 15 个，满了删掉最久没活动的）。会话被挤掉以后几个请求
// 同时收到 403 时只重新登录一次，其余的用新会话重发；不然每个请求各登录一次，多出来的会话用不上、也不会退出，
// 反过来又去挤别的客户端。
func TestReauth_ConcurrentForbiddenLogsInOnce(t *testing.T) {
	const n = 4
	var (
		mu      sync.Mutex
		logins  int
		evicted = map[string]bool{}
		stale   int
	)
	allStale := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/v2/auth/login":
			mu.Lock()
			logins++
			sid := fmt.Sprintf("sid-%d", logins)
			mu.Unlock()
			http.SetCookie(w, &http.Cookie{Name: "SID", Value: sid, Path: "/"})
			_, _ = w.Write([]byte("Ok."))
		case "/api/v2/app/version":
			_, _ = w.Write([]byte("v5.3.1"))
		case "/api/v2/torrents/info":
			sid := ""
			if c, err := r.Cookie("SID"); err == nil {
				sid = c.Value
			}
			mu.Lock()
			gone := evicted[sid]
			if gone {
				stale++
				if stale == n {
					close(allStale)
				}
			}
			mu.Unlock()
			if gone {
				// 等 n 个请求都带着被挤掉的会话到了再一起回 403，保证它们是同时收到的
				select {
				case <-allStale:
				case <-time.After(5 * time.Second):
				}
				w.WriteHeader(http.StatusForbidden)
				return
			}
			_, _ = w.Write([]byte("[]"))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(srv.Close)

	jar, err := cookiejar.New(nil)
	require.NoError(t, err)
	c := newVersionTestClient(srv.URL)
	c.client = &cloningJarDoer{client: &http.Client{Jar: jar}}
	require.NoError(t, c.Authenticate())
	mu.Lock()
	evicted["sid-1"] = true // 这个会话被别的客户端挤掉了
	mu.Unlock()

	errs := make(chan error, n)
	var wg sync.WaitGroup
	for range n {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := c.GetAllTorrents()
			errs <- err
		}()
	}
	require.NoError(t, runWithin(t, 10*time.Second, func() error { wg.Wait(); return nil }))
	close(errs)
	for err := range errs {
		require.NoError(t, err)
	}

	mu.Lock()
	defer mu.Unlock()
	assert.Equal(t, n, stale, "几个请求都带着被挤掉的会话收到了 403")
	assert.Equal(t, 2, logins, "最初登录一次，同时收到 403 以后只重新登录一次")
}
