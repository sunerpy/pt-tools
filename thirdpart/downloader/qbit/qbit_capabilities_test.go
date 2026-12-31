package qbit

import (
	"bytes"
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/zeebo/bencode"

	"github.com/sunerpy/pt-tools/thirdpart/downloader"
)

func testTorrentFile(t *testing.T) ([]byte, string) {
	t.Helper()
	var buf bytes.Buffer
	require.NoError(t, bencode.NewEncoder(&buf).Encode(map[string]any{
		"announce": "https://tracker.example.org/announce.php?passkey=x",
		"info":     map[string]any{"name": "a", "length": 10, "piece length": 16384, "pieces": "01234567890123456789"},
	}))
	h, err := ComputeTorrentHash(buf.Bytes())
	require.NoError(t, err)
	return buf.Bytes(), h
}

func TestQbitExportTorrent(t *testing.T) {
	data, hash := testTorrentFile(t)
	var gotHash string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		require.Equal(t, "/api/v2/torrents/export", r.URL.Path)
		gotHash = r.URL.Query().Get("hash")
		switch gotHash {
		case hash:
			w.Header().Set("Content-Type", "application/x-bittorrent")
			_, _ = w.Write(data)
		case "other":
			_, _ = w.Write(data) // 拿到的不是要的那个种子
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	c := coverageTestClient(srv.URL, false)
	c.appVersion = "v4.6.2"
	got, err := c.ExportTorrent(context.Background(), hash)
	require.NoError(t, err)
	assert.Equal(t, data, got)
	assert.Equal(t, hash, gotHash)

	_, err = c.ExportTorrent(context.Background(), "other")
	assert.ErrorContains(t, err, "与请求的种子不符")
	_, err = c.ExportTorrent(context.Background(), "missing")
	assert.ErrorIs(t, err, downloader.ErrTorrentNotFound)

	old := coverageTestClient(srv.URL, false)
	old.appVersion = "v4.4.5"
	_, err = old.ExportTorrent(context.Background(), hash)
	assert.ErrorIs(t, err, downloader.ErrCapabilityUnsupported, "4.5 以前没有 torrents/export")
}

func TestQbitEditTracker(t *testing.T) {
	var form map[string]string
	status := http.StatusOK
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		require.Equal(t, "/api/v2/torrents/editTracker", r.URL.Path)
		require.NoError(t, r.ParseForm())
		form = map[string]string{"hash": r.Form.Get("hash"), "origUrl": r.Form.Get("origUrl"), "url": r.Form.Get("url"), "newUrl": r.Form.Get("newUrl")}
		w.WriteHeader(status)
	}))
	defer srv.Close()

	c := coverageTestClient(srv.URL, false)
	require.NoError(t, c.EditTracker(context.Background(), "abc", "https://old/announce", "https://new/announce"))
	assert.Equal(t, map[string]string{"hash": "abc", "origUrl": "https://old/announce", "url": "https://old/announce", "newUrl": "https://new/announce"}, form,
		"原地址两个名字都传：5.1 及以前认 origUrl，5.2 起认 url")

	status = http.StatusConflict
	err := c.EditTracker(context.Background(), "abc", "https://old/announce", "https://new/announce")
	assert.ErrorIs(t, err, downloader.ErrTrackerNotFound)

	// 别的不是 2xx 的回应（如参数不对的 400、下载器出错的 500）照常报失败，带上状态码
	for _, code := range []int{http.StatusBadRequest, http.StatusInternalServerError} {
		status = code
		err = c.EditTracker(context.Background(), "abc", "https://old/announce", "https://new/announce")
		require.Error(t, err)
		assert.Contains(t, err.Error(), fmt.Sprintf("HTTP %d", code))
		assert.NotErrorIs(t, err, downloader.ErrTrackerNotFound)
	}

	assert.Error(t, c.EditTracker(context.Background(), "abc", "", "https://new/announce"), "地址不能为空")
}

// editTrackerServer 按 qBittorrent 的 torrents/editTracker 回应（照 release-5.1.4 与 release-5.2.0 起的源码）：
// 5.1 及以前必需参数是 hash、origUrl、newUrl，成功回 200；5.2 起原地址参数改名为 url（WebAPI 2.13.0，#22963），
// 成功回 204。必需参数缺了回 400。原地址不在种子里、新地址已经在种子里回 409；种子不存在回 404。
func editTrackerServer(t *testing.T, v52 bool, trackers map[string][]string) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		require.Equal(t, "/api/v2/torrents/editTracker", r.URL.Path)
		require.NoError(t, r.ParseForm())
		origKey, okCode := "origUrl", http.StatusOK
		required := []string{"hash", "origUrl", "newUrl"}
		if v52 {
			origKey, okCode = "url", http.StatusNoContent
			required = []string{"hash", "url"}
		}
		for _, k := range required {
			if _, has := r.Form[k]; !has {
				w.WriteHeader(http.StatusBadRequest)
				_, _ = w.Write([]byte("Missing required parameters"))
				return
			}
		}
		list, ok := trackers[r.Form.Get("hash")]
		if !ok {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		orig, next := r.Form.Get(origKey), r.Form.Get("newUrl")
		at := -1
		for i, u := range list {
			if u == next {
				w.WriteHeader(http.StatusConflict)
				_, _ = w.Write([]byte("New tracker URL already exists"))
				return
			}
			if u == orig {
				at = i
			}
		}
		if at < 0 {
			w.WriteHeader(http.StatusConflict)
			_, _ = w.Write([]byte("Tracker not found"))
			return
		}
		list[at] = next
		w.WriteHeader(okCode)
	}))
	t.Cleanup(srv.Close)
	return srv
}

// 批量替换 tracker 在 qBittorrent 5.2 及以后失败（#1004：原地址参数改名为 url，只传 origUrl 回 400）：两个名字都传，
// 新旧版本都能改；5.2 起成功回 204，版本探测没成（按旧版处理）时也算成功。
func TestQbitEditTrackerAcrossVersions(t *testing.T) {
	for _, c := range []struct {
		name string
		v52  bool
		// detected 是客户端探测到了 5.2 以后的版本（没探测成时按旧版处理）
		detected bool
	}{
		{name: "5.1 及以前", v52: false, detected: false},
		{name: "5.2 及以后", v52: true, detected: true},
		{name: "5.2 及以后，版本没探测成", v52: true, detected: false},
	} {
		t.Run(c.name, func(t *testing.T) {
			trackers := map[string][]string{"abc": {"https://old/announce?passkey=x", "udp://other:80/announce"}}
			cl := coverageTestClient(editTrackerServer(t, c.v52, trackers).URL, c.detected)

			require.NoError(t, cl.EditTracker(context.Background(), "abc", "https://old/announce?passkey=x", "https://new/announce?passkey=x"))
			assert.Equal(t, []string{"https://new/announce?passkey=x", "udp://other:80/announce"}, trackers["abc"])

			err := cl.EditTracker(context.Background(), "abc", "https://gone/announce", "https://new2/announce")
			assert.ErrorIs(t, err, downloader.ErrTrackerNotFound, "原地址不在种子里")
			err = cl.EditTracker(context.Background(), "abc", "udp://other:80/announce", "https://new/announce?passkey=x")
			assert.ErrorIs(t, err, downloader.ErrTrackerNotFound, "新地址已经在种子里")
			err = cl.EditTracker(context.Background(), "missing", "https://old/announce", "https://new/announce")
			assert.ErrorIs(t, err, downloader.ErrTorrentNotFound)
		})
	}
}

func TestQbitGetTorrentTrackersContext(t *testing.T) {
	block := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("hash") == "slow" {
			<-block
			return
		}
		_, _ = w.Write([]byte(`[{"url":"https://t.example/announce","status":4,"msg":"Unregistered torrent"}]`))
	}))
	defer srv.Close()
	defer close(block)

	c := coverageTestClient(srv.URL, false)
	var r downloader.TrackerReader = c
	trs, err := r.GetTorrentTrackersContext(context.Background(), "abc")
	require.NoError(t, err)
	require.Len(t, trs, 1)
	assert.Equal(t, "Unregistered torrent", trs[0].Message)

	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	_, err = c.GetTorrentTrackersContext(ctx, "slow")
	assert.ErrorIs(t, err, context.DeadlineExceeded, "ctx 到期时底层请求一起取消")
}

// 会话过期（403）后的重新登录也受请求的 ctx 约束：下载器卡在登录上时不会一直占着请求。
func TestQbitReauthHonorsContext(t *testing.T) {
	release := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/v2/auth/login" {
			select {
			case <-r.Context().Done():
			case <-release:
			case <-time.After(5 * time.Second): // 不受 ctx 约束时也别把测试挂住
			}
			return
		}
		w.WriteHeader(http.StatusForbidden)
	}))
	defer srv.Close()
	defer close(release)
	c := coverageTestClient(srv.URL, false)

	for name, call := range map[string]func(context.Context) error{
		"trackers": func(ctx context.Context) error {
			_, err := c.GetTorrentTrackersContext(ctx, "abc")
			return err
		},
		"editTracker": func(ctx context.Context) error {
			return c.EditTracker(ctx, "abc", "https://old/announce", "https://new/announce")
		},
	} {
		ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
		start := time.Now()
		err := call(ctx)
		cancel()
		assert.ErrorIs(t, err, context.DeadlineExceeded, name)
		assert.Less(t, time.Since(start), 3*time.Second, name)
		assert.True(t, c.IsHealthy(), "%s：调用方取消不算下载器出了问题", name)
	}
}

// 去掉任务独有的标签：deleteTags 连标签列表里的一起删掉。
func TestQbitRemoveTag(t *testing.T) {
	var path, tags string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		require.NoError(t, r.ParseForm())
		path, tags = r.URL.Path, r.Form.Get("tags")
	}))
	defer srv.Close()

	c := coverageTestClient(srv.URL, false)
	var _ downloader.TagRemover = c
	require.NoError(t, c.RemoveTag("abc", "pt-tools-reseed-12"))
	assert.Equal(t, "/api/v2/torrents/deleteTags", path)
	assert.Equal(t, "pt-tools-reseed-12", tags)
}

// 从指定的种子上去掉标签：removeTags 只动这些种子（tags 为空时去掉全部）
func TestQbitRemoveTorrentTags(t *testing.T) {
	var path, hashes, tags string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		require.NoError(t, r.ParseForm())
		path, hashes, tags = r.URL.Path, r.Form.Get("hashes"), r.Form.Get("tags")
	}))
	defer srv.Close()

	c := coverageTestClient(srv.URL, false)
	var _ downloader.TorrentTagRemover = c
	require.NoError(t, c.RemoveTorrentTags([]string{"aa", "bb"}, "x,y"))
	assert.Equal(t, "/api/v2/torrents/removeTags", path)
	assert.Equal(t, "aa|bb", hashes)
	assert.Equal(t, "x,y", tags)
}

// 建分类：createCategory；已经有了（409）不算失败
func TestQbitCreateCategory(t *testing.T) {
	var path, name, save string
	status := http.StatusOK
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		require.NoError(t, r.ParseForm())
		path, name, save = r.URL.Path, r.Form.Get("category"), r.Form.Get("savePath")
		w.WriteHeader(status)
	}))
	defer srv.Close()

	c := coverageTestClient(srv.URL, false)
	var _ downloader.CategoryCreator = c
	require.NoError(t, c.CreateCategory("sonarr", "/tv"))
	assert.Equal(t, "/api/v2/torrents/createCategory", path)
	assert.Equal(t, "sonarr", name)
	assert.Equal(t, "/tv", save)
	status = http.StatusConflict
	require.NoError(t, c.CreateCategory("sonarr", "/tv"), "已经有了")
	status = http.StatusBadRequest
	require.Error(t, c.CreateCategory("", ""))
}

// 按 ctx 添加种子文件：ctx 取消时请求跟着结束，不等下载器回应
func TestQbitAddTorrentFileExContextCancels(t *testing.T) {
	release := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-r.Context().Done():
		case <-release:
		}
	}))
	defer srv.Close()
	defer close(release) // 先放走处理函数，srv.Close 才不会等它
	c := coverageTestClient(srv.URL, false)
	var _ downloader.ContextAdder = c
	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()
	start := time.Now()
	_, err := c.AddTorrentFileExContext(ctx, []byte("d8:announce3:abc4:infod6:lengthi1e4:name1:a12:piece lengthi16384e6:pieces20:xxxxxxxxxxxxxxxxxxxxee"), downloader.AddTorrentOptions{})
	require.Error(t, err)
	assert.Less(t, time.Since(start), 3*time.Second)
}

// 只下种子里的部分文件：torrents/filePrio，id 是文件列表里的 index，用 | 分隔；没有文件时不发请求
func TestQbitSetFilePriority(t *testing.T) {
	var path, hash, ids, prio string
	calls := 0
	status := http.StatusOK
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		require.NoError(t, r.ParseForm())
		calls++
		path, hash, ids, prio = r.URL.Path, r.Form.Get("hash"), r.Form.Get("id"), r.Form.Get("priority")
		w.WriteHeader(status)
	}))
	defer srv.Close()

	c := coverageTestClient(srv.URL, false)
	var _ downloader.FileSelector = c
	require.NoError(t, c.SetFilePriority(context.Background(), "abc", []int{0, 3, 7}, 0))
	assert.Equal(t, "/api/v2/torrents/filePrio", path)
	assert.Equal(t, "abc", hash)
	assert.Equal(t, "0|3|7", ids)
	assert.Equal(t, "0", prio)

	require.NoError(t, c.SetFilePriority(context.Background(), "abc", nil, 0))
	assert.Equal(t, 1, calls, "没有文件时不发请求")

	status = http.StatusNotFound
	assert.ErrorIs(t, c.SetFilePriority(context.Background(), "gone", []int{1}, 0), downloader.ErrTorrentNotFound)
	status = http.StatusConflict
	assert.ErrorContains(t, c.SetFilePriority(context.Background(), "abc", []int{99}, 0), "文件编号")
	status = http.StatusBadRequest
	assert.Error(t, c.SetFilePriority(context.Background(), "abc", []int{1}, 0))
}
