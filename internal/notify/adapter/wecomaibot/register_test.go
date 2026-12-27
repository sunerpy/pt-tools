package wecomaibot

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"runtime"
	"strings"
	"testing"
	"testing/iotest"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// 不改官方地址与 http.DefaultTransport，只换掉本次请求的网络层。虚拟时间覆盖完整的 5 分钟。
type registerTransport func(*http.Request) (*http.Response, error)

func (f registerTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	return f(r)
}

const (
	fakeAuthURL = "https://work.weixin.qq.com/ai/qc/auth?s=qr-private&hide_more_btn=1&for_native=1"
	qrReply     = `{"data":{"scode":"private+code&x=1","auth_url":"` + fakeAuthURL + `"}}`
	botReply    = `{"data":{"status":"success","bot_info":{"botid":"aibBOT01","secret":"private-secret"}}}`
)

func registerJSON(code int, body string) (*http.Response, error) {
	return &http.Response{StatusCode: code, Body: io.NopCloser(strings.NewReader(body))}, nil
}

func TestRegisterPlatform(t *testing.T) {
	for platform, code := range map[string]string{"darwin": "1", "windows": "2", "linux": "3", "other": "0"} {
		assert.Equal(t, code, registerPlatform(platform))
	}
}

func TestRegisterBotConfirm(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		start := time.Now()
		var requests, callbacks int
		rt := registerTransport(func(r *http.Request) (*http.Response, error) {
			requests++
			assert.Equal(t, http.MethodGet, r.Method)
			assert.Equal(t, "https", r.URL.Scheme)
			assert.Equal(t, "work.weixin.qq.com", r.URL.Host)
			assert.Equal(t, time.Duration(requests-1)*3*time.Second, time.Since(start))
			if requests == 1 {
				assert.Equal(t, "/ai/qc/generate", r.URL.Path)
				assert.Equal(t, url.Values{"source": {"pt-tools"}, "plat": {registerPlatform(runtime.GOOS)}}, r.URL.Query())
				return registerJSON(200, qrReply)
			}
			assert.Equal(t, 1, callbacks)
			assert.Equal(t, "/ai/qc/query_result", r.URL.Path)
			assert.Equal(t, url.Values{"scode": {"private+code&x=1"}}, r.URL.Query())
			switch requests {
			case 2:
				return registerJSON(200, `{"data":{"status":"init"}}`)
			case 3:
				return registerJSON(503, "private-secret")
			case 4:
				return nil, errors.New("dial: private-secret")
			case 5:
				return registerJSON(200, `{"data":{"status":"scanned"}}`)
			default:
				return registerJSON(200, botReply)
			}
		})
		bot, err := registerBot(t.Context(), func(link string, expireIn int) {
			callbacks++
			assert.Equal(t, fakeAuthURL, link)
			assert.Equal(t, 300, expireIn)
		}, rt)
		require.NoError(t, err)
		assert.Equal(t, &RegisteredBot{BotID: "aibBOT01", Secret: "private-secret"}, bot)
		b, err := json.Marshal(bot)
		require.NoError(t, err)
		assert.NotContains(t, string(b), "private-secret")
		assert.Equal(t, 6, requests)
		assert.Equal(t, 1, callbacks)
	})
}

func TestRegisterBotRejectInvalidQR(t *testing.T) {
	for name, body := range map[string]string{
		"missing code": `{"data":{"auth_url":"` + fakeAuthURL + `"}}`,
		"missing link": `{"data":{"scode":"private"}}`,
		"plain http":   strings.Replace(qrReply, "https:", "http:", 1),
		"bad host":     strings.Replace(qrReply, "work.weixin.qq.com", "work.weixin.qq.com.invalid", 1),
		"userinfo":     strings.Replace(qrReply, "work.weixin", "private@work.weixin", 1),
		"wrong port":   strings.Replace(qrReply, ".com/", ".com:8080/", 1),
		"broken":       strings.Replace(qrReply, "work.weixin", "work weixin", 1),
		"oversize":     qrReply + strings.Repeat(" ", 64<<10),
		"bad JSON":     qrReply + "private",
	} {
		t.Run(name, func(t *testing.T) {
			rt := registerTransport(func(*http.Request) (*http.Response, error) {
				return registerJSON(200, body)
			})
			bot, err := registerBot(t.Context(), func(string, int) { t.Fatal("无效的二维码不能交给网页") }, rt)
			require.Error(t, err)
			assert.Nil(t, bot)
			assert.NotContains(t, err.Error(), "private")
			assert.NotContains(t, err.Error(), "https:")
		})
	}
}

func TestRegisterBotPollFailure(t *testing.T) {
	for _, tc := range []struct {
		name   string
		status int
		body   string
		want   error
	}{
		{"denied", 200, `{"data":{"status":"denied"}}`, ErrRegisterDenied},
		{"cancelled", 200, `{"data":{"status":"cancelled"}}`, ErrRegisterDenied},
		{"expired", 200, `{"data":{"status":"expired"}}`, ErrRegisterExpired},
		{"missing id", 200, `{"data":{"status":"success","bot_info":{"secret":"private"}}}`, nil},
		{"missing secret", 200, `{"data":{"status":"success","bot_info":{"botid":"private"}}}`, nil},
		{"invalid id", 200, strings.Replace(botReply, "aibBOT01", "bot id", 1), nil},
		{"invalid secret", 200, strings.Replace(botReply, "private-secret", "private secret", 1), nil},
		{"invalid JSON", 200, "private", nil},
		{"missing status", 200, `{"errmsg":"private"}`, nil},
		{"rejected", 403, "private", nil},
		{"network", 0, "", nil},
		{"redirect", 302, "", nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				var calls int
				rt := registerTransport(func(r *http.Request) (*http.Response, error) {
					calls++
					if calls == 1 {
						return registerJSON(200, qrReply)
					}
					if tc.status == 0 {
						return nil, errors.New("private data " + r.URL.String())
					}
					if tc.status == 302 {
						resp, err := registerJSON(302, "private")
						resp.Header = http.Header{"Location": {"https://example.invalid/?private"}}
						return resp, err
					}
					return registerJSON(tc.status, tc.body)
				})
				bot, err := registerBot(t.Context(), nil, rt)
				require.Error(t, err)
				assert.Nil(t, bot)
				assert.NotContains(t, err.Error(), "private")
				assert.NotContains(t, err.Error(), "https:")
				if tc.want != nil {
					assert.ErrorIs(t, err, tc.want)
				}
				if tc.status == 0 {
					assert.Equal(t, 4, calls, "连续 3 次网络错误后停止轮询")
				} else {
					assert.Equal(t, 2, calls)
				}
			})
		})
	}
}

func TestRegisterBotPerRequestTimeout(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		start := time.Now()
		rt := registerTransport(func(r *http.Request) (*http.Response, error) {
			<-r.Context().Done()
			return nil, r.Context().Err()
		})
		_, err := registerBot(t.Context(), nil, rt)
		require.ErrorIs(t, err, errRegisterTemporary)
		assert.Equal(t, 10*time.Second, time.Since(start))
	})
}

func TestRegisterBotReadError(t *testing.T) {
	for _, interrupt := range []bool{true, false} {
		ctx, cancel := context.WithCancel(t.Context())
		rt := registerTransport(func(r *http.Request) (*http.Response, error) {
			if interrupt {
				cancel()
			}
			body := iotest.ErrReader(errors.New("private"))
			return &http.Response{StatusCode: 200, Body: io.NopCloser(body)}, nil
		})
		_, err := registerBot(ctx, nil, rt)
		cancel()
		require.Error(t, err)
		assert.NotContains(t, err.Error(), "private")
		if interrupt {
			assert.ErrorIs(t, err, context.Canceled)
		} else {
			assert.ErrorIs(t, err, errRegisterTemporary)
		}
	}
}

func TestRegisterBotStop(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	_, err := RegisterBot(ctx, nil)
	require.ErrorIs(t, err, context.Canceled)
	for _, tc := range []struct {
		name  string
		after time.Duration
		want  error
	}{
		{"cancel while waiting", time.Second, context.Canceled},
		{"cancel during query", 4 * time.Second, context.Canceled},
		{"expired", 5 * time.Minute, ErrRegisterExpired},
	} {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				start := time.Now()
				waitCtx, stop := context.WithCancel(t.Context())
				defer stop()
				if tc.want == context.Canceled {
					time.AfterFunc(tc.after, stop)
				}
				rt := registerTransport(func(r *http.Request) (*http.Response, error) {
					if r.URL.Path == "/ai/qc/generate" {
						return registerJSON(200, qrReply)
					}
					if tc.want == context.Canceled || time.Since(start) > 295*time.Second {
						<-r.Context().Done()
						return nil, r.Context().Err()
					}
					return registerJSON(200, `{"data":{"status":"init"}}`)
				})
				bot, regErr := registerBot(waitCtx, nil, rt)
				assert.ErrorIs(t, regErr, tc.want)
				assert.Nil(t, bot)
				assert.Equal(t, tc.after, time.Since(start))
			})
		})
	}
}
