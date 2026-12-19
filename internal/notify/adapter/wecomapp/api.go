package wecomapp

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"golang.org/x/sync/singleflight"

	"github.com/sunerpy/pt-tools/internal/notify/adapter/outbound"
)

// officialBase 是企业微信服务端 API 的地址。
const officialBase = "https://qyapi.weixin.qq.com"

const (
	// httpTimeout 是每个请求（换 access_token、发消息）的时限。
	httpTimeout = 15 * time.Second
	// maxResponse 是响应最多读多少字节。
	maxResponse = 64 << 10
	// tokenFailCache：换 access_token 返回错误码时，同一个应用这段时间里不再去换（Secret 错的时候反复去换，
	// 企业微信会把这个 IP 禁用一小时，见全局错误码 45009 的说明）。网络错误不缓存。
	tokenFailCache = 30 * time.Second
)

// 换 access_token 以后要作废缓存、重换一次的错误码：不合法的 access_token、已过期、缺少 access_token。
const (
	codeTokenInvalid = 40014
	codeTokenExpired = 42001
	codeTokenMissing = 41001
)

// apiError 是企业微信返回的错误码与（脱敏、截短以后的）错误信息。
type apiError struct {
	Code int
	Msg  string
	// FromIP 是 60020（不安全的访问 IP）时错误信息里的来源 IP
	FromIP string
	// token 为 true 时是换 access_token 的错误
	token bool
}

func (e *apiError) Error() string {
	what := "发送失败"
	if e.token {
		what = "获取 access_token 失败"
	}
	msg := fmt.Sprintf("企业微信自建应用%s: errcode=%d, errmsg=%s", what, e.Code, e.Msg)
	if hint := errHint(e); hint != "" {
		msg += "（" + hint + "）"
	}
	return msg
}

// errHints 是常见错误码的中文提示（「全局错误码」文档）。60020 的提示带来源 IP，见 errHint。
var errHints = map[int]string{
	-1:               "企业微信系统繁忙，请稍后再试",
	40001:            "Secret 不对：到应用详情页核对 Secret，重置过的要填新的",
	40091:            "Secret 不对：可能填了别的企业或别的应用的 Secret",
	40013:            "企业 ID 不对：到管理后台「我的企业 → 企业信息」核对企业 ID",
	40056:            "AgentId 不对：到应用详情页核对 AgentId",
	codeTokenInvalid: "access_token 无效：核对企业 ID 与 Secret 是不是同一个企业、同一个应用的",
	codeTokenExpired: "access_token 已过期",
	40003:            "收件人的 UserID 不对",
	40031:            "收件人的 UserID 列表不对，或者不在应用的可见范围里",
	44004:            "消息内容为空",
	45002:            "消息内容超过长度上限",
	45009:            "调用太频繁，被企业微信限制了，请稍后再试",
	48002:            "应用没有调用这个接口的权限",
	60011:            "收件人不在应用的可见范围里：到应用详情页的「可见范围」把他加进去",
	81013:            "收件人全部无效或不在应用的可见范围里：到应用详情页的「可见范围」把收件人加进去",
	82001:            "收件人为空：在通道设置里填默认的成员、部门或标签",
	301002:           "没有权限操作这个应用",
}

func errHint(e *apiError) string {
	if e.Code == 60020 {
		ip := "pt-tools 的出口 IP"
		if e.FromIP != "" {
			ip = "出口 IP " + e.FromIP
		}
		return "企业微信拒绝了这个来源 IP：到管理后台「应用管理 → 这个应用 → 企业可信IP」把" + ip +
			" 加进去（只能填固定的公网 IPv4，约 1 分钟后生效）；出口 IP 会变的，给通道配一个出口固定的代理"
	}
	return errHints[e.Code]
}

var (
	// fromIPRe 取出 60020 错误信息里的来源 IP（errmsg 形如 "not allow to access from your ip, ... from ip: 1.2.3.4, more info at ..."）。
	fromIPRe = regexp.MustCompile(`from ip:\s*([0-9A-Fa-f.:]+)`)
	// moreInfoRe 是 errmsg 末尾的「more info at 地址」，不放进错误里。
	moreInfoRe = regexp.MustCompile(`(?i),?\s*more info at\s+\S+`)
)

// newAPIError 整理一个错误码：错误信息去掉末尾的说明地址、把密钥换成 ***、截短。
func newAPIError(code int, msg string, secrets ...string) *apiError {
	e := &apiError{Code: code}
	if m := fromIPRe.FindStringSubmatch(msg); m != nil {
		e.FromIP = m[1]
	}
	e.Msg = outbound.Clean(moreInfoRe.ReplaceAllString(msg, ""), secrets...)
	return e
}

// client 是一个应用的请求客户端。base 是服务端 API 的地址（测试与 qa 构建换成本地的假服务）。
type client struct {
	base string
	hc   *http.Client
	cfg  *Config
}

// newTransport 建 HTTP 传输：通道填了 proxy_url 就走它，否则跟环境变量（HTTPS_PROXY / NO_PROXY）。
// 不用 outbound.Default()：它不走代理，而出口 IP 要固定在企业可信IP 里时，经代理是常见的做法。
func newTransport(cfg *Config) *http.Transport {
	proxy := http.ProxyFromEnvironment
	if cfg.ProxyURL != "" {
		if u, err := url.Parse(cfg.ProxyURL); err == nil {
			proxy = http.ProxyURL(u)
		}
	}
	return &http.Transport{
		Proxy:                 proxy,
		DialContext:           (&net.Dialer{Timeout: 10 * time.Second, KeepAlive: 30 * time.Second}).DialContext,
		ForceAttemptHTTP2:     true,
		MaxIdleConns:          10,
		IdleConnTimeout:       90 * time.Second,
		TLSHandshakeTimeout:   10 * time.Second,
		ExpectContinueTimeout: time.Second,
	}
}

func newClient(base string, cfg *Config) *client {
	return &client{
		base: strings.TrimRight(base, "/"),
		hc: &http.Client{
			Timeout:   httpTimeout,
			Transport: newTransport(cfg),
			// 官方接口不会跳转；跳转多半是代理或网络劫持，不跟
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		},
		cfg: cfg,
	}
}

// baseURL 是服务端 API 的地址：正式构建只连官方地址，qa 构建可以改连本地的假服务。
func baseURL() string {
	if u := qaBaseURL(); u != "" {
		return u
	}
	return officialBase
}

// do 发一个请求，返回响应体。错误里不带请求地址：Secret 与 access_token 都在查询参数里。
func (c *client) do(ctx context.Context, method, path string, query url.Values, body any) ([]byte, error) {
	var reader io.Reader
	if body != nil {
		data, err := json.Marshal(body)
		if err != nil {
			return nil, fmt.Errorf("序列化请求失败: %w", err)
		}
		reader = bytes.NewReader(data)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.base+path+"?"+query.Encode(), reader)
	if err != nil {
		return nil, errors.New("请求地址格式不对")
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := c.hc.Do(req)
	if err != nil {
		var ue *url.Error
		if errors.As(err, &ue) {
			err = ue.Err
		}
		return nil, fmt.Errorf("请求企业微信失败: %s", outbound.Clean(err.Error(), c.cfg.Secret))
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxResponse+1))
	if err != nil {
		return nil, errors.New("读取企业微信的响应失败")
	}
	if len(data) > maxResponse {
		return nil, errors.New("企业微信的响应超过 64 KiB")
	}
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return nil, fmt.Errorf("请求企业微信失败: HTTP %d", resp.StatusCode)
	}
	return data, nil
}

// fetchToken 调 gettoken 换 access_token。
func (c *client) fetchToken(ctx context.Context) (string, time.Duration, error) {
	q := url.Values{"corpid": {c.cfg.CorpID}, "corpsecret": {c.cfg.Secret}}
	data, err := c.do(ctx, http.MethodGet, "/cgi-bin/gettoken", q, nil)
	if err != nil {
		return "", 0, err
	}
	var res struct {
		ErrCode     *int   `json:"errcode"`
		ErrMsg      string `json:"errmsg"`
		AccessToken string `json:"access_token"`
		ExpiresIn   int64  `json:"expires_in"`
	}
	if json.Unmarshal(data, &res) != nil || res.ErrCode == nil {
		return "", 0, errors.New("企业微信自建应用获取 access_token 失败：响应里没有 errcode")
	}
	if *res.ErrCode != 0 {
		e := newAPIError(*res.ErrCode, res.ErrMsg, c.cfg.Secret)
		e.token = true
		return "", 0, e
	}
	if res.AccessToken == "" || res.ExpiresIn <= 0 {
		return "", 0, errors.New("企业微信自建应用获取 access_token 失败：响应里没有 access_token")
	}
	return res.AccessToken, time.Duration(res.ExpiresIn) * time.Second, nil
}

// sendResult 是 message/send 的结果。
type sendResult struct {
	Code         int
	Msg          string
	InvalidUser  string
	InvalidParty string
	InvalidTag   string
	Unlicensed   string
}

// sendMessage 调 message/send。返回的 sendResult.Code 不为 0 时是业务错误（交给调用方判断要不要重换 token）。
func (c *client) sendMessage(ctx context.Context, token string, payload map[string]any) (sendResult, error) {
	data, err := c.do(ctx, http.MethodPost, "/cgi-bin/message/send", url.Values{"access_token": {token}}, payload)
	if err != nil {
		return sendResult{}, errors.New(outbound.Clean(err.Error(), token, c.cfg.Secret))
	}
	var res struct {
		ErrCode      *int   `json:"errcode"`
		ErrMsg       string `json:"errmsg"`
		InvalidUser  string `json:"invaliduser"`
		InvalidParty string `json:"invalidparty"`
		InvalidTag   string `json:"invalidtag"`
		Unlicensed   string `json:"unlicenseduser"`
	}
	if json.Unmarshal(data, &res) != nil || res.ErrCode == nil {
		return sendResult{}, errors.New("企业微信自建应用发送失败：响应里没有 errcode")
	}
	return sendResult{
		Code: *res.ErrCode, Msg: res.ErrMsg,
		InvalidUser: res.InvalidUser, InvalidParty: res.InvalidParty, InvalidTag: res.InvalidTag, Unlicensed: res.Unlicensed,
	}, nil
}

/*
 * access_token 的进程级缓存。
 *
 * 不放在通道实例里：改任何一条通知设置都会关掉全部通道再重建（cmd 的热重载），outbox 重试的回退路径也会新建实例，
 * 放在实例里每次都要重新换，而 gettoken 不能频繁调用（「获取 access_token」文档）。
 * 按「API 地址 + 企业 ID + AgentId + Secret 的指纹」分键；同一个键同时只有一个请求去换（singleflight）；
 * 到期前 5 分钟（有效期不到 10 分钟时到一半）就换新的，换新失败时旧的还没过期就接着用。
 */
type tokenCache struct {
	mu  sync.Mutex
	m   map[string]*tokenEntry
	sf  singleflight.Group
	now func() time.Time
}

type tokenEntry struct {
	token     string
	refreshAt time.Time
	expireAt  time.Time
	// err 是最近一次换 token 返回的错误码，errUntil 之前不再去换
	err      error
	errUntil time.Time
}

var tokens = &tokenCache{m: map[string]*tokenEntry{}, now: time.Now}

func (c *client) tokenKey() string {
	sum := sha256.Sum256([]byte(c.cfg.Secret))
	return c.base + "\x00" + c.cfg.CorpID + "\x00" + strconv.FormatInt(c.cfg.AgentID, 10) + "\x00" + hex.EncodeToString(sum[:8])
}

// get 取 access_token：缓存里有、还不用换新时直接用，否则去换。
func (t *tokenCache) get(ctx context.Context, c *client) (string, error) {
	key := c.tokenKey()
	t.mu.Lock()
	now := t.now()
	e := t.m[key]
	if e != nil && e.token != "" && now.Before(e.refreshAt) {
		token := e.token
		t.mu.Unlock()
		return token, nil
	}
	if e != nil && e.err != nil && now.Before(e.errUntil) {
		// 刚换失败过：旧的还没过期就接着用，过期了直接报上次的错误，不再去换
		token, err := e.token, e.err
		if token != "" && now.Before(e.expireAt) {
			err = nil
		}
		t.mu.Unlock()
		return token, err
	}
	t.mu.Unlock()

	ch := t.sf.DoChan(key, func() (any, error) {
		// 不跟第一个调用方的 ctx：它超时了，排在后面等同一次结果的调用方也会跟着失败
		fctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), httpTimeout)
		defer cancel()
		token, ttl, err := c.fetchToken(fctx)
		t.store(key, token, ttl, err)
		if err != nil {
			return "", err
		}
		return token, nil
	})
	select {
	case <-ctx.Done():
		return "", ctx.Err()
	case r := <-ch:
		if r.Err != nil {
			// 换新失败、旧的还没过期：接着用旧的
			t.mu.Lock()
			old, at := t.m[key], t.now()
			var token string
			if old != nil && old.token != "" && at.Before(old.expireAt) {
				token = old.token
			}
			t.mu.Unlock()
			if token != "" {
				return token, nil
			}
			return "", r.Err
		}
		return r.Val.(string), nil
	}
}

func (t *tokenCache) store(key, token string, ttl time.Duration, err error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	now := t.now()
	e := t.m[key]
	if e == nil {
		e = &tokenEntry{}
		t.m[key] = e
	}
	if err != nil {
		var ae *apiError
		if errors.As(err, &ae) {
			e.err, e.errUntil = err, now.Add(tokenFailCache)
		}
		return
	}
	early := 5 * time.Minute
	if ttl < 10*time.Minute {
		early = ttl / 2
	}
	e.token, e.refreshAt, e.expireAt = token, now.Add(ttl-early), now.Add(ttl)
	e.err, e.errUntil = nil, time.Time{}
}

// invalidate 作废缓存里的这个 token（企业微信说它无效或过期了）；已经换成新的就不动。
func (t *tokenCache) invalidate(c *client, token string) {
	key := c.tokenKey()
	t.mu.Lock()
	defer t.mu.Unlock()
	if e := t.m[key]; e != nil && e.token == token {
		delete(t.m, key)
	}
}

// setClock 换掉取当前时间的函数（测试用）。
func (t *tokenCache) setClock(now func() time.Time) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.now = now
}

func (t *tokenCache) reset() {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.m = map[string]*tokenEntry{}
	t.now = time.Now
}

// tokenRejected 报告这个错误码是不是 access_token 不能用了（作废缓存、重换一次）。
func tokenRejected(code int) bool {
	return code == codeTokenInvalid || code == codeTokenExpired || code == codeTokenMissing
}
