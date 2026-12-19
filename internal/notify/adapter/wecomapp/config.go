package wecomapp

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"github.com/sunerpy/pt-tools/internal/notify"
)

// 消息格式。微信插件里看不到 markdown（只显示文本），默认用 text。
const (
	MsgText     = "text"
	MsgMarkdown = "markdown"
	MsgTextCard = "textcard"
)

// 收件人个数的上限（「发送应用消息」文档）：touser 最多 1000 个，toparty、totag 各 100 个。
const (
	maxToUser  = 1000
	maxToParty = 100
	maxToTag   = 100
)

var (
	// corpIDRe：企业 ID 是字母与数字（ww 或 wx 开头的 18 位），这里只限字符集与长度。
	corpIDRe = regexp.MustCompile(`^[A-Za-z0-9]{1,64}$`)
	// userIDRe：成员账号（UserID）由字母、数字与 _ - @ . 组成，1 到 64 个字符。
	userIDRe = regexp.MustCompile(`^[A-Za-z0-9_.@-]{1,64}$`)
	// numIDRe：部门 ID 与标签 ID 是整数。
	numIDRe = regexp.MustCompile(`^[0-9]{1,20}$`)
)

// Config 是 NotificationConf.ConfigJSON 解密后的配置，已经校验、规整过。
type Config struct {
	CorpID  string
	AgentID int64
	Secret  string
	// ToUser / ToParty / ToTag 是默认收件人，已经规整成 | 分隔；三个都空时只能发给指定的成员
	ToUser  string
	ToParty string
	ToTag   string
	MsgType string
	// ProxyURL 是通道级代理（http、https 或 socks5）；为空时跟 HTTPS_PROXY / NO_PROXY
	ProxyURL string
}

type rawConfig struct {
	CorpID   string          `json:"corp_id"`
	AgentID  json.RawMessage `json:"agent_id"`
	Secret   string          `json:"secret"`
	ToUser   string          `json:"to_user"`
	ToParty  string          `json:"to_party"`
	ToTag    string          `json:"to_tag"`
	MsgType  string          `json:"msg_type"`
	ProxyURL string          `json:"proxy_url"`
}

// parseConfig 解析并校验明文配置，不做任何 I/O：Init 与 CheckConfig（保存前）用同一套规则。
func parseConfig(raw string) (*Config, error) {
	if strings.TrimSpace(raw) == "" {
		return nil, errors.New("配置为空：要填企业 ID、AgentId 与 Secret")
	}
	var rc rawConfig
	if err := json.Unmarshal([]byte(raw), &rc); err != nil {
		return nil, fmt.Errorf("配置不是合法的 JSON: %w", err)
	}
	cfg := &Config{
		CorpID:   strings.TrimSpace(rc.CorpID),
		Secret:   strings.TrimSpace(rc.Secret),
		MsgType:  strings.ToLower(strings.TrimSpace(rc.MsgType)),
		ProxyURL: strings.TrimSpace(rc.ProxyURL),
	}
	if cfg.CorpID == "" {
		return nil, errors.New("企业 ID 不能为空")
	}
	if !corpIDRe.MatchString(cfg.CorpID) {
		return nil, errors.New("企业 ID 只能是字母与数字（在管理后台「我的企业 → 企业信息」最下面）")
	}
	agentID, err := parseAgentID(rc.AgentID)
	if err != nil {
		return nil, err
	}
	cfg.AgentID = agentID
	if cfg.Secret == "" {
		return nil, errors.New("Secret 不能为空")
	}
	if strings.IndexFunc(cfg.Secret, unicode.IsSpace) >= 0 {
		return nil, errors.New("Secret 中间不能有空白")
	}
	switch cfg.MsgType {
	case "":
		cfg.MsgType = MsgText
	case MsgText, MsgMarkdown, MsgTextCard:
	default:
		return nil, errors.New("消息格式只能是 text（文本）、markdown 或 textcard（文本卡片）")
	}
	if cfg.ToUser, err = recipientList(rc.ToUser, "默认成员", userIDRe, maxToUser, true); err != nil {
		return nil, err
	}
	if cfg.ToParty, err = recipientList(rc.ToParty, "默认部门", numIDRe, maxToParty, false); err != nil {
		return nil, err
	}
	if cfg.ToTag, err = recipientList(rc.ToTag, "默认标签", numIDRe, maxToTag, false); err != nil {
		return nil, err
	}
	if cfg.ProxyURL != "" {
		if err = checkProxyURL(cfg.ProxyURL); err != nil {
			return nil, err
		}
	}
	return cfg, nil
}

func parseAgentID(raw json.RawMessage) (int64, error) {
	bad := errors.New("AgentId 要是正整数（在应用详情页）")
	s := strings.TrimSpace(string(raw))
	if s == "" || s == "null" || s == `""` {
		return 0, errors.New("AgentId 不能为空")
	}
	var str string
	if json.Unmarshal(raw, &str) == nil {
		s = strings.TrimSpace(str)
	}
	n, err := strconv.ParseInt(s, 10, 64)
	if err != nil || n <= 0 || n > 1<<31-1 {
		return 0, bad
	}
	return n, nil
}

// splitIDs 按 |、逗号、分号与空白拆开，去掉空项、去重，保持原来的顺序。
func splitIDs(s string) []string {
	parts := strings.FieldsFunc(s, func(r rune) bool {
		return r == '|' || r == ',' || r == '，' || r == ';' || r == '；' || unicode.IsSpace(r)
	})
	return notify.NormalizeIDs(parts)
}

// recipientList 规整一组收件人：拆开、校验每一项，再用 | 连起来。allowAll 时可以写 @all（发给应用可见范围里的全部成员）。
func recipientList(s, what string, re *regexp.Regexp, limit int, allowAll bool) (string, error) {
	ids := splitIDs(s)
	if len(ids) == 0 {
		return "", nil
	}
	if allowAll && slices.Contains(ids, "@all") {
		if len(ids) > 1 {
			return "", fmt.Errorf("%s写了 @all 就不能再写别的成员", what)
		}
		return "@all", nil
	}
	if len(ids) > limit {
		return "", fmt.Errorf("%s最多 %d 个", what, limit)
	}
	for _, id := range ids {
		if !re.MatchString(id) {
			return "", fmt.Errorf("%s格式不对：%q", what, shorten(id, 64))
		}
	}
	return strings.Join(ids, "|"), nil
}

// checkProxyURL 认 http、https 与 socks5（net/http 都支持），要带主机与端口。地址里可能带用户名与密码，错误里不写它。
func checkProxyURL(raw string) error {
	bad := errors.New("代理地址要以 http://、https:// 或 socks5:// 开头，并带上主机与端口")
	u, err := url.Parse(raw)
	if err != nil || u.Hostname() == "" || u.Port() == "" {
		return bad
	}
	switch u.Scheme {
	case "http", "https", "socks5", "socks5h":
		return nil
	default:
		return bad
	}
}

// scope 是这个应用在进程里的标识：企业 ID + AgentId。限速按它分开。
func (c *Config) scope() string {
	return c.CorpID + "\x00" + strconv.FormatInt(c.AgentID, 10)
}

func shorten(s string, n int) string {
	if r := []rune(s); len(r) > n {
		return string(r[:n]) + "…"
	}
	return s
}
