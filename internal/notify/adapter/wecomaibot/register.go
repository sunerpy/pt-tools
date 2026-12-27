package wecomaibot

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"runtime"
	"strings"
	"time"
)

var (
	ErrRegisterDenied    = errors.New("你在企业微信里取消了创建")
	ErrRegisterExpired   = errors.New("企业微信二维码已过期")
	errRegisterTemporary = errors.New("暂时无法连接企业微信扫码服务，请稍后重试")
)

// RegisteredBot 只交给建通道的服务。扫码结果没有用于 ChatOps 绑定的成员身份。
type RegisteredBot struct {
	BotID  string
	Secret string `json:"-"`
}

// RegisterBot 依照企业微信官方 WecomTeam/wecom-cli 的 auth/qrcode.rs 申请二维码，再轮询创建结果。
// 只有 auth_url 交给 onQR 一次。轮询凭证 scode 始终留在本次调用内，不返回给网页。
func RegisterBot(ctx context.Context, onQR func(url string, expireIn int)) (*RegisteredBot, error) {
	return registerBot(ctx, onQR, http.DefaultTransport)
}

const (
	registerBaseURL  = "https://work.weixin.qq.com/ai/qc/"
	registerTTL      = 5 * time.Minute
	registerInterval = 3 * time.Second
)

func registerPlatform(goos string) string {
	switch goos {
	case "darwin":
		return "1"
	case "windows":
		return "2"
	case "linux":
		return "3"
	default:
		return "0"
	}
}

func registerBot(ctx context.Context, onQR func(string, int), transport http.RoundTripper) (*RegisteredBot, error) {
	client := &http.Client{
		Transport:     transport,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	qr, err := registerGet(ctx, client, registerBaseURL+"generate?source=pt-tools&plat="+registerPlatform(runtime.GOOS))
	if err != nil {
		return nil, err
	}
	u, err := url.Parse(qr.AuthURL)
	if err != nil || u.Scheme != "https" || u.Host != "work.weixin.qq.com" || u.User != nil || strings.TrimSpace(qr.SCode) == "" {
		return nil, errors.New("企业微信返回的扫码链接无效，请重新生成二维码")
	}
	pollCtx, cancel := context.WithTimeout(ctx, registerTTL)
	defer cancel()
	if onQR != nil {
		onQR(qr.AuthURL, int(registerTTL/time.Second))
	}
	query := registerBaseURL + "query_result?scode=" + url.QueryEscape(qr.SCode)
	failures := 0
	for {
		select {
		case <-pollCtx.Done():
			return nil, registerContextError(pollCtx)
		case <-time.After(registerInterval):
		}
		result, pollErr := registerGet(pollCtx, client, query)
		if pollErr != nil {
			failures++
			if errors.Is(pollErr, errRegisterTemporary) && failures < 3 {
				continue
			}
			return nil, pollErr
		}
		failures = 0
		switch result.Status {
		case "success":
			// 和手动配置走同样的 Bot ID / Secret 校验。错误中不带响应、原始配置或凭证。
			raw, marshalErr := json.Marshal(rawConfig{BotID: result.BotInfo.BotID, Secret: result.BotInfo.Secret})
			if marshalErr != nil {
				return nil, errors.New("企业微信返回的机器人凭证无法解析")
			}
			cfg, parseErr := parseConfig(string(raw))
			if parseErr != nil {
				return nil, errors.New("企业微信扫码已确认，但未获取到有效的 Bot ID 和 Secret，请检查机器人后手动填写")
			}
			return &RegisteredBot{BotID: cfg.BotID, Secret: cfg.Secret}, nil
		case "denied", "rejected", "cancel", "canceled", "cancelled": //nolint:misspell // 兼容远端取消状态的两种拼写
			return nil, ErrRegisterDenied
		case "expired", "timeout":
			return nil, ErrRegisterExpired
		case "", "failed", "error":
			return nil, errors.New("企业微信未返回有效的扫码结果，请重新生成二维码或手动填写")
		}
		// init 和其他中间状态继续等，最多 5 分钟。
	}
}

type registerData struct {
	SCode   string `json:"scode"`
	AuthURL string `json:"auth_url"`
	Status  string `json:"status"`
	BotInfo struct {
		BotID  string `json:"botid"`
		Secret string `json:"secret"`
	} `json:"bot_info"`
}

func registerContextError(ctx context.Context) error {
	if errors.Is(ctx.Err(), context.DeadlineExceeded) {
		return ErrRegisterExpired
	}
	return ctx.Err()
}

// 请求地址带有轮询凭证，返回内容可能含有 Secret。网络、解析错误均不透传原文。
func registerGet(ctx context.Context, client *http.Client, endpoint string) (*registerData, error) {
	if ctx.Err() != nil {
		return nil, registerContextError(ctx)
	}
	callCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(callCtx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, errors.New("无法创建企业微信扫码请求")
	}
	req.Header.Set("Cache-Control", "no-store")
	req.Header.Set("Accept", "application/json")
	resp, err := client.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return nil, registerContextError(ctx)
		}
		return nil, errRegisterTemporary
	}
	const limit = 64 << 10
	raw, readErr := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	closeErr := resp.Body.Close()
	if readErr != nil || closeErr != nil {
		if ctx.Err() != nil {
			return nil, registerContextError(ctx)
		}
		return nil, errRegisterTemporary
	}
	if resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode == http.StatusRequestTimeout || resp.StatusCode >= 500 {
		return nil, errRegisterTemporary
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("企业微信扫码请求未成功（HTTP %d）", resp.StatusCode)
	}
	var reply struct {
		Data    *registerData `json:"data"`
		ErrCode int           `json:"errcode"`
	}
	if len(raw) > limit || json.Unmarshal(raw, &reply) != nil || reply.ErrCode != 0 || reply.Data == nil {
		return nil, errors.New("企业微信扫码响应无效，请稍后重试或手动填写")
	}
	return reply.Data, nil
}
