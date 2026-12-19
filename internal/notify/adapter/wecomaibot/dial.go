package wecomaibot

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"net"
	"net/url"
	"strings"

	"github.com/gorilla/websocket"
)

// tlsSettings 是测试用的 TLS 设置：连本地假服务时信任它的证书。
type tlsSettings struct {
	config *tls.Config
}

// endpoint 是长连接的地址：测试里的 wsURL，qa 构建可以改连本地的假服务，其余一律是官方地址。
func (c *Channel) endpoint() string {
	if c.wsURL != "" {
		return c.wsURL
	}
	if u := qaWSURL(); u != "" {
		return u
	}
	return defaultWSURL
}

// dial 建 WebSocket 连接：经通道的代理（或环境变量里的代理），握手有时限。
// 错误里不带代理地址（可能有用户名与密码），也不带响应内容。
func (c *Channel) dial(ctx context.Context, cfg *Config) (*websocket.Conn, error) {
	d := &websocket.Dialer{
		Proxy:            proxyFunc(cfg),
		HandshakeTimeout: c.timing(c.handshakeTimeout, defaultHandshake),
		NetDialContext:   (&net.Dialer{Timeout: c.timing(c.handshakeTimeout, defaultHandshake)}).DialContext,
	}
	if c.dialTLS != nil {
		d.TLSClientConfig = c.dialTLS.config
	}
	ws, resp, err := d.DialContext(ctx, c.endpoint(), nil)
	if resp != nil && resp.Body != nil {
		_ = resp.Body.Close()
	}
	if err != nil {
		if errors.Is(err, websocket.ErrBadHandshake) && resp != nil {
			return nil, fmt.Errorf("连接企业微信失败：握手被拒（HTTP %d）", resp.StatusCode)
		}
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, fmt.Errorf("连接企业微信失败: %s", dialReason(err))
	}
	return ws, nil
}

// dialReason 只留错误最里面的一层（例如 connection refused、i/o timeout），不带地址。
func dialReason(err error) string {
	var oe *net.OpError
	if errors.As(err, &oe) && oe.Err != nil {
		err = oe.Err
	}
	var ue *url.Error
	if errors.As(err, &ue) && ue.Err != nil {
		err = ue.Err
	}
	var de *net.DNSError
	if errors.As(err, &de) {
		return "域名解析失败"
	}
	msg := err.Error()
	if i := strings.LastIndex(msg, ": "); i >= 0 {
		msg = msg[i+2:]
	}
	return msg
}

// proxyPassword 是代理地址里的密码（错误与日志里要去掉）；没有时为空串。
func proxyPassword(raw string) string {
	if raw == "" {
		return ""
	}
	u, err := url.Parse(raw)
	if err != nil || u.User == nil {
		return ""
	}
	p, _ := u.User.Password()
	return p
}
