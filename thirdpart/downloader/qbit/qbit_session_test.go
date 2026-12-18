package qbit

import (
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// recordingDoer 记下发出的请求路径与 Close，用来核对退出登录在关连接之前。
type recordingDoer struct {
	inner  requestDoer
	mu     sync.Mutex
	events []string
}

func (d *recordingDoer) Do(req *http.Request) (*http.Response, error) {
	d.mu.Lock()
	d.events = append(d.events, "do "+req.Method+" "+req.URL.Path)
	d.mu.Unlock()
	return d.inner.Do(req)
}

func (d *recordingDoer) Close() error {
	d.mu.Lock()
	d.events = append(d.events, "close")
	d.mu.Unlock()
	return nil
}

func (d *recordingDoer) snapshot() []string {
	d.mu.Lock()
	defer d.mu.Unlock()
	return append([]string(nil), d.events...)
}

// sessionQbitServer 模拟 qBittorrent 的 Cookie 会话：登录发 SID，auth/logout 记下带来的 SID。
type sessionQbitServer struct {
	*httptest.Server
	mu            sync.Mutex
	logouts       []string // 每次退出登录带来的 SID
	logoutMethods []string
	logoutStatus  int
	loginHeader   http.Header
}

func newSessionQbitServer(t *testing.T) *sessionQbitServer {
	t.Helper()
	s := &sessionQbitServer{logoutStatus: http.StatusOK}
	s.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/v2/auth/login":
			s.mu.Lock()
			s.loginHeader = r.Header.Clone()
			s.mu.Unlock()
			http.SetCookie(w, &http.Cookie{Name: "SID", Value: "sid-1", Path: "/"})
			_, _ = w.Write([]byte("Ok."))
		case "/api/v2/app/version":
			_, _ = w.Write([]byte("v5.3.1"))
		case "/api/v2/auth/logout":
			sid := ""
			if c, err := r.Cookie("SID"); err == nil {
				sid = c.Value
			}
			s.mu.Lock()
			s.logouts = append(s.logouts, sid)
			s.logoutMethods = append(s.logoutMethods, r.Method)
			status := s.logoutStatus
			s.mu.Unlock()
			w.WriteHeader(status)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(s.Close)
	return s
}

func (s *sessionQbitServer) logoutCount() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.logouts)
}

// cookieClient 是带 Cookie jar 的测试客户端（和生产的 requests 会话一样会带上 SID），外面包一层 recordingDoer。
func cookieClient(t *testing.T, baseURL string) (*QbitClient, *recordingDoer) {
	t.Helper()
	jar, err := cookiejar.New(nil)
	require.NoError(t, err)
	doer := &recordingDoer{inner: &standardHTTPDoer{client: &http.Client{Jar: jar}}}
	c := newVersionTestClient(baseURL)
	c.client = doer
	return c, doer
}

// qBittorrent 5.3 起 WebUI 会话数默认最多 15 个，满了删掉最久没活动的：推送时每次新建的客户端用完要退出登录，
// 不然一小时推送十几次就会把别的客户端的会话挤掉。退出登录用 POST（5.x 只认 POST），带上这次登录拿到的 SID。
func TestClose_LogsOutOnceThenClosesTransport(t *testing.T) {
	srv := newSessionQbitServer(t)
	c, doer := cookieClient(t, srv.URL)
	require.NoError(t, c.Authenticate())

	require.NoError(t, c.Close())
	assert.False(t, c.IsHealthy())

	srv.mu.Lock()
	assert.Equal(t, []string{"sid-1"}, srv.logouts, "退出的是这次登录的会话")
	assert.Equal(t, []string{http.MethodPost}, srv.logoutMethods)
	srv.mu.Unlock()
	events := doer.snapshot()
	require.GreaterOrEqual(t, len(events), 2)
	assert.Equal(t, []string{"do POST /api/v2/auth/logout", "close"}, events[len(events)-2:], "先退出登录再关连接")

	// 重复 Close 不再退出登录，也不报错
	require.NoError(t, c.Close())
	assert.Equal(t, 1, srv.logoutCount())
}

// 没登录过（登录失败或者测试里直接建的客户端）不发退出登录。
func TestClose_SkipsLogoutWhenNotLoggedIn(t *testing.T) {
	srv := newSessionQbitServer(t)

	c := coverageTestClient(srv.URL, false)
	require.NoError(t, c.Close())

	failing := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/v2/auth/logout" {
			t.Errorf("登录失败的客户端不该退出登录")
		}
		_, _ = w.Write([]byte("Fails."))
	}))
	defer failing.Close()
	bad := newVersionTestClient(failing.URL)
	require.Error(t, bad.Authenticate())
	require.NoError(t, bad.Close())

	assert.Equal(t, 0, srv.logoutCount())
}

// 退出登录失败（回错误状态、连不上）不影响 Close：照样返回 nil、关掉连接。
func TestClose_LogoutFailureDoesNotFailClose(t *testing.T) {
	t.Run("error status", func(t *testing.T) {
		srv := newSessionQbitServer(t)
		srv.logoutStatus = http.StatusInternalServerError
		c, doer := cookieClient(t, srv.URL)
		require.NoError(t, c.Authenticate())

		require.NoError(t, c.Close())
		assert.Equal(t, 1, srv.logoutCount())
		assert.Contains(t, doer.snapshot(), "close")
	})

	t.Run("unreachable", func(t *testing.T) {
		srv := newSessionQbitServer(t)
		c, doer := cookieClient(t, srv.URL)
		require.NoError(t, c.Authenticate())
		srv.Close()

		require.NoError(t, c.Close())
		assert.Contains(t, doer.snapshot(), "do POST /api/v2/auth/logout")
		assert.Contains(t, doer.snapshot(), "close")
	})
}

// 退出登录是网络请求：等它的时候不占着锁，别的调用（这里是 IsHealthy）照常返回；下载器不回时最多等 logoutTimeout。
func TestClose_LogoutDoesNotHoldLockAndIsBounded(t *testing.T) {
	old := logoutTimeout
	logoutTimeout = 300 * time.Millisecond
	t.Cleanup(func() { logoutTimeout = old })

	entered := make(chan struct{}, 1)
	release := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/v2/auth/login":
			_, _ = w.Write([]byte("Ok."))
		case "/api/v2/auth/logout":
			entered <- struct{}{}
			select {
			case <-release:
			case <-r.Context().Done():
			}
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(srv.Close)
	t.Cleanup(func() { close(release) })

	c := newVersionTestClient(srv.URL)
	require.NoError(t, c.Authenticate())

	closed := make(chan error, 1)
	start := time.Now()
	go func() { closed <- c.Close() }()

	select {
	case <-entered:
	case <-time.After(5 * time.Second):
		t.Fatal("Close 没有发退出登录")
	}
	healthy := make(chan bool, 1)
	go func() { healthy <- c.IsHealthy() }()
	select {
	case h := <-healthy:
		assert.False(t, h)
	case <-time.After(time.Second):
		t.Fatal("退出登录期间 IsHealthy 被锁住了")
	}

	select {
	case err := <-closed:
		require.NoError(t, err)
	case <-time.After(5 * time.Second):
		t.Fatal("下载器不回退出登录时 Close 没有按时返回")
	}
	assert.Less(t, time.Since(start), 3*time.Second)
}

// qBittorrent 只在请求带 Origin 或 Referer 时才拿它和 Host 比，两个都没有就放行；反向代理改写了 Host 时，
// 固定带 Referer=baseURL 反而让登录回 401。登录不带这两个头。
func TestAuthenticate_SendsNoRefererOrOrigin(t *testing.T) {
	srv := newSessionQbitServer(t)
	c := newVersionTestClient(srv.URL)
	require.NoError(t, c.Authenticate())

	srv.mu.Lock()
	defer srv.mu.Unlock()
	require.NotNil(t, srv.loginHeader)
	assert.Empty(t, srv.loginHeader.Get("Referer"))
	assert.Empty(t, srv.loginHeader.Get("Origin"))
}

// 401 既可能是用户名密码不对，也可能是 qBittorrent 的 CSRF/Host 头校验没过（端口映射、反向代理改写 Host）：提示两种都说。
func TestWrapStatusCodeError_401MentionsHostCheck(t *testing.T) {
	msg := (&QbitClient{}).wrapStatusCodeError(http.StatusUnauthorized).Error()
	assert.Contains(t, msg, "认证失败(401)")
	assert.Contains(t, msg, "用户名或密码")
	assert.Contains(t, msg, "Host")
	assert.Contains(t, msg, "端口")
}
