package wecomaibot

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"unicode"

	"github.com/sunerpy/pt-tools/internal/notify"
)

// maxIDBytes 是 BotID、UserID 与会话 ID 的长度上限。官方文档没有写这几种 ID 的字符集与长度，这里只挡明显不对的：
// 空白、控制字符、非 ASCII 与名单的分隔符（逗号、分号、|）。
const maxIDBytes = 128

// Config 是 NotificationConf.ConfigJSON 解密后的配置，已经校验、规整过。
type Config struct {
	BotID  string
	Secret string
	// DefaultChatID 是没有指定收件人的通知推送到哪个会话：单聊是成员的 UserID，群聊是群的会话 ID（chatid）。
	// 为空时 app 层退到第一个管理员与第一个绑定的账号；都没有时只回复、不推送
	DefaultChatID string
	// ProxyURL 是通道级代理（http 或 socks5）；为空时跟环境变量 HTTPS_PROXY / NO_PROXY
	ProxyURL string
	// AdminUsers / AllowedUsers 是能发命令的成员 UserID，按收到的原样比对（区分大小写）；两个都空时谁都不放行
	AdminUsers   []string
	AllowedUsers []string
}

type rawConfig struct {
	BotID         string          `json:"bot_id"`
	Secret        string          `json:"secret"`
	DefaultChatID string          `json:"default_chat_id"`
	ProxyURL      string          `json:"proxy_url"`
	AdminUsers    json.RawMessage `json:"admin_users"`
	AllowedUsers  json.RawMessage `json:"allowed_users"`
}

// parseConfig 解析并校验明文配置，不做任何 I/O：Init 与 CheckConfig（保存前）用同一套规则。
func parseConfig(raw string) (*Config, error) {
	if strings.TrimSpace(raw) == "" {
		return nil, errors.New("配置为空：要填 Bot ID 与 Secret")
	}
	var rc rawConfig
	if err := json.Unmarshal([]byte(raw), &rc); err != nil {
		return nil, fmt.Errorf("配置不是合法的 JSON: %w", err)
	}
	cfg := &Config{
		BotID:         strings.TrimSpace(rc.BotID),
		Secret:        strings.TrimSpace(rc.Secret),
		DefaultChatID: strings.TrimSpace(rc.DefaultChatID),
		ProxyURL:      strings.TrimSpace(rc.ProxyURL),
	}
	if cfg.BotID == "" {
		return nil, errors.New("Bot ID 不能为空")
	}
	if !validID(cfg.BotID) {
		return nil, errors.New("Bot ID 格式不对：只能是英文字母、数字与符号，中间不能有空白")
	}
	if cfg.Secret == "" {
		return nil, errors.New("Secret 不能为空")
	}
	if len(cfg.Secret) > 512 || strings.IndexFunc(cfg.Secret, func(r rune) bool { return unicode.IsSpace(r) || unicode.IsControl(r) }) >= 0 {
		return nil, errors.New("Secret 中间不能有空白")
	}
	if cfg.DefaultChatID != "" && !validID(cfg.DefaultChatID) {
		return nil, errors.New("默认会话格式不对：单聊填成员的 UserID，群聊填群的会话 ID，只填一个")
	}
	if cfg.ProxyURL != "" {
		if err := checkProxyURL(cfg.ProxyURL); err != nil {
			return nil, err
		}
	}
	var err error
	if cfg.AdminUsers, err = userList(rc.AdminUsers, "管理员 UserID"); err != nil {
		return nil, err
	}
	if cfg.AllowedUsers, err = userList(rc.AllowedUsers, "允许的成员 UserID"); err != nil {
		return nil, err
	}
	return cfg, nil
}

// validID 报告 s 能不能当 BotID、UserID 或会话 ID：1 到 128 个可见的 ASCII 字符，不含名单的分隔符。
func validID(s string) bool {
	if s == "" || len(s) > maxIDBytes {
		return false
	}
	for i := 0; i < len(s); i++ {
		b := s[i]
		if b <= ' ' || b > '~' || b == ',' || b == ';' || b == '|' {
			return false
		}
	}
	return true
}

// userList 读名单：字符串数组（或用逗号分开的一个字符串），按 notify.NormalizeIDs 规整（去掉首尾空白、空项与重复）。
// 不转小写：机器人的创建者不是企业超级管理员时，回调里的 userid 是加密过的，大小写不能改。
// 格式不对就拒绝保存：静默跳过的话，填错的人保存以后就把自己关在门外了。
func userList(raw json.RawMessage, what string) ([]string, error) {
	if len(raw) == 0 || string(raw) == "null" {
		return nil, nil
	}
	var items []string
	if err := json.Unmarshal(raw, &items); err != nil {
		var s string
		if json.Unmarshal(raw, &s) != nil {
			return nil, fmt.Errorf("%s要是字符串数组", what)
		}
		items = splitIDs(s)
	}
	out := notify.NormalizeIDs(items)
	for _, id := range out {
		if !validID(id) {
			return nil, fmt.Errorf("%s格式不对：%q", what, shorten(id, 64))
		}
	}
	return out, nil
}

// splitIDs 按逗号、分号、| 与空白拆开。
func splitIDs(s string) []string {
	return strings.FieldsFunc(s, func(r rune) bool {
		return r == '|' || r == ',' || r == '，' || r == ';' || r == '；' || unicode.IsSpace(r)
	})
}

// checkProxyURL 只认 http 与 socks5：长连接用的 gorilla/websocket 只支持这两种代理（proxy.go 的 proxyFromURL，
// socks5 经 golang.org/x/net/proxy），不支持 https 协议的代理。端口必须写：gorilla 把 socks5 的地址原样交给拨号，
// 没有端口时报 missing port in address。地址里可能带用户名与密码，所以错误里不写它。
func checkProxyURL(raw string) error {
	bad := errors.New("代理地址要以 http:// 或 socks5:// 开头，并带上主机与端口")
	u, err := url.Parse(raw)
	if err != nil || u.Hostname() == "" || u.Port() == "" {
		return bad
	}
	switch u.Scheme {
	case "http", "socks5", "socks5h":
		return nil
	default:
		return bad
	}
}

// proxyFunc 是长连接的代理：通道填了 proxy_url 就用它，否则跟环境变量。
func proxyFunc(cfg *Config) func(*http.Request) (*url.URL, error) {
	if cfg.ProxyURL == "" {
		return http.ProxyFromEnvironment
	}
	u, err := url.Parse(cfg.ProxyURL)
	if err != nil {
		return http.ProxyFromEnvironment
	}
	return http.ProxyURL(u)
}

// permitted 报告这个 UserID 在不在管理员或允许名单里（两个都空时谁都不在）。
func (c *Config) permitted(userID string) bool {
	if userID == "" {
		return false
	}
	return slices.Contains(c.AdminUsers, userID) || slices.Contains(c.AllowedUsers, userID)
}

// secretFP 是 Secret 的指纹：判断两个实例是不是同一套凭据，不在内存里多存一份明文比较。
func (c *Config) secretFP() string {
	sum := sha256.Sum256([]byte(c.BotID + "\x00" + c.Secret))
	return hex.EncodeToString(sum[:8])
}

func shorten(s string, n int) string {
	if r := []rune(s); len(r) > n {
		return string(r[:n]) + "…"
	}
	return s
}
