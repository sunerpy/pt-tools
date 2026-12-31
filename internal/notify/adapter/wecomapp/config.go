package wecomapp

import (
	"crypto/rand"
	"encoding/base64"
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
	// tokenRe：接收消息的 Token 由英文或数字组成、不超过 32 位（「回调配置」文档）。
	tokenRe = regexp.MustCompile(`^[A-Za-z0-9]{1,32}$`)
	// aesKeyRe：EncodingAESKey 固定 43 个字符，从 a-z、A-Z、0-9 中选取（「加解密方案说明」文档）。
	aesKeyRe = regexp.MustCompile(`^[A-Za-z0-9]{43}$`)
	// callbackKeyRe 是回调地址的随机段：32 个随机字节（256 位）按 base64url（不带 =）编码，43 个字符。
	callbackKeyRe = regexp.MustCompile(`^[A-Za-z0-9_-]{43}$`)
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
	// AdminUsers / AllowedUsers 是能发命令的成员 UserID（小写）；两个都空时谁都不放行
	AdminUsers   []string
	AllowedUsers []string

	// Receive 为 true 时接收消息：企业微信把成员发给应用的消息推到回调地址
	Receive bool
	Token   string
	// AESKey 是 EncodingAESKey 解码出来的 32 字节
	AESKey []byte
	// CallbackKey 是回调地址里的随机段
	CallbackKey string
}

type rawConfig struct {
	CorpID         string          `json:"corp_id"`
	AgentID        json.RawMessage `json:"agent_id"`
	Secret         string          `json:"secret"`
	ToUser         string          `json:"to_user"`
	ToParty        string          `json:"to_party"`
	ToTag          string          `json:"to_tag"`
	MsgType        string          `json:"msg_type"`
	ProxyURL       string          `json:"proxy_url"`
	AdminUsers     json.RawMessage `json:"admin_users"`
	AllowedUsers   json.RawMessage `json:"allowed_users"`
	ReceiveEnabled bool            `json:"receive_enabled"`
	Token          string          `json:"token"`
	EncodingAESKey string          `json:"encoding_aes_key"`
	CallbackKey    string          `json:"callback_key"`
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
		Receive:  rc.ReceiveEnabled,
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
	if cfg.AdminUsers, err = userList(rc.AdminUsers, "管理员 UserID"); err != nil {
		return nil, err
	}
	if cfg.AllowedUsers, err = userList(rc.AllowedUsers, "允许的成员 UserID"); err != nil {
		return nil, err
	}
	if cfg.Receive {
		if err = parseReceive(cfg, rc); err != nil {
			return nil, err
		}
	}
	return cfg, nil
}

// parseReceive 校验「接收消息」的三项：Token、EncodingAESKey 与回调地址的随机段（保存时由 PrepareConfig 生成）。
func parseReceive(cfg *Config, rc rawConfig) error {
	cfg.Token = strings.TrimSpace(rc.Token)
	if cfg.Token == "" {
		return errors.New("打开接收消息时要填 Token")
	}
	if !tokenRe.MatchString(cfg.Token) {
		return errors.New("Token 只能是英文字母与数字，不超过 32 位（和企业微信后台「接收消息」里填的一样）")
	}
	encodingKey := strings.TrimSpace(rc.EncodingAESKey)
	if encodingKey == "" {
		return errors.New("打开接收消息时要填 EncodingAESKey")
	}
	if !aesKeyRe.MatchString(encodingKey) {
		return errors.New("EncodingAESKey 要是 43 个英文字母或数字（和企业微信后台「接收消息」里填的一样）")
	}
	key, err := decodeAESKey(encodingKey)
	if err != nil {
		return err
	}
	cfg.AESKey = key
	cfg.CallbackKey = strings.TrimSpace(rc.CallbackKey)
	if !callbackKeyRe.MatchString(cfg.CallbackKey) {
		return errors.New("回调地址还没有生成：保存一次设置")
	}
	return nil
}

// decodeAESKey 按「加解密方案说明」算出 AESKey = Base64_Decode(EncodingAESKey + "=")，32 字节。
// 不用 Strict：后台随机生成的 EncodingAESKey 最后一个字符的低位常常不是 0（官方示例就是），严格解码会拒绝。
func decodeAESKey(encodingKey string) ([]byte, error) {
	key, err := base64.StdEncoding.DecodeString(encodingKey + "=")
	if err != nil || len(key) != 32 {
		return nil, errors.New("EncodingAESKey 格式不对")
	}
	return key, nil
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

// userList 读名单：字符串数组（或用逗号分开的一个字符串），UserID 一律转成小写（企业微信的 UserID 不分大小写，
// 回调里的 FromUserName 也按小写比对）。格式不对就拒绝保存：静默跳过的话，填错的人保存以后就把自己关在门外了。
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
	return normalizeUsers(items, what)
}

// normalizeUsers 去掉空项、转小写、去重，并校验格式；@all 不能当名单。
func normalizeUsers(items []string, what string) ([]string, error) {
	lower := make([]string, 0, len(items))
	for _, it := range items {
		lower = append(lower, strings.ToLower(strings.TrimSpace(it)))
	}
	out := notify.NormalizeIDs(lower)
	for _, id := range out {
		if !userIDRe.MatchString(id) || id == "@all" {
			return nil, fmt.Errorf("%s格式不对：%q", what, shorten(id, 64))
		}
	}
	return out, nil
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

// permitted 报告这个 UserID（小写）在不在管理员或允许名单里（两个都空时谁都不在）。
func (c *Config) permitted(userID string) bool {
	if userID == "" {
		return false
	}
	return slices.Contains(c.AdminUsers, userID) || slices.Contains(c.AllowedUsers, userID)
}

// scope 是这个应用在进程里的标识：企业 ID + AgentId。去重表、交接队列都按它分开。
func (c *Config) scope() string {
	return c.CorpID + "\x00" + strconv.FormatInt(c.AgentID, 10)
}

// RegenerateCallback 是保存时要求换一个回调地址随机段的标记（布尔，只认 true）：只在这一次保存里有效，不存进配置。
const RegenerateCallback = "regenerate_callback"

// PrepareConfig 在保存前补全配置（实现 notify.ConfigPreparer）：回调地址的随机段只由这里生成，
// 请求里带来的一律不认。库里已经有的保留（关掉再打开接收消息，地址不变，不用回企业微信后台改）；
// 没有、且这次打开了接收消息时新生成一个；带着 RegenerateCallback=true 时换一个新的（旧地址在保存成功时撤销）。
// prev 是库里原有的明文配置（新建时为空）。
func (*Channel) PrepareConfig(prev, next []byte) ([]byte, error) {
	var nextMap map[string]json.RawMessage
	if json.Unmarshal(next, &nextMap) != nil || nextMap == nil {
		// 不是 JSON 对象：原样交回，由随后的 CheckConfig 报格式错误
		return next, nil
	}
	regenerate := string(nextMap[RegenerateCallback]) == "true"
	delete(nextMap, RegenerateCallback)
	existing := ""
	if len(prev) > 0 {
		var prevMap map[string]json.RawMessage
		if json.Unmarshal(prev, &prevMap) == nil {
			var s string
			if json.Unmarshal(prevMap["callback_key"], &s) == nil && callbackKeyRe.MatchString(s) {
				existing = s
			}
		}
	}
	var receive bool
	_ = json.Unmarshal(nextMap["receive_enabled"], &receive)
	switch {
	case existing != "" && !regenerate:
		nextMap["callback_key"], _ = json.Marshal(existing)
	case receive || regenerate:
		key, err := newCallbackKey()
		if err != nil {
			return nil, err
		}
		nextMap["callback_key"], _ = json.Marshal(key)
	default:
		delete(nextMap, "callback_key")
	}
	return json.Marshal(nextMap)
}

// newCallbackKey 生成回调地址的随机段：32 字节（256 位）随机数，base64url 编码。
func newCallbackKey() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", fmt.Errorf("生成回调地址失败: %w", err)
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}

func shorten(s string, n int) string {
	if r := []rune(s); len(r) > n {
		return string(r[:n]) + "…"
	}
	return s
}
