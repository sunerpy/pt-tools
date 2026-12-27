package wecomapp

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/xml"
	"io"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/sunerpy/pt-tools/internal/notify"
)

/*
 * 回调入口（「回调配置」https://developer.work.weixin.qq.com/document/path/90930、「接收消息」/90238）。
 *
 * 这是 pt-tools 里不经登录、要放到公网上的入口，所以每一步都按最严的来：
 *   1. 只认 GET（验证 URL）与 POST（推送消息），按来源 IP 限流；
 *   2. 地址里的随机段按常量时间比较，找不到、通道停用、没开接收消息一律回 404，和不存在的地址一样；
 *   3. 按通道限流，再查参数：timestamp 与当前时间差超过 5 分钟拒绝；
 *   4. 签名按常量时间比较；请求体最多 64 KiB；解密严格校验 PKCS#7、长度字段与 receiveid；
 *   5. 同一条消息（MsgId，没有时 nonce + timestamp）10 分钟里只处理一次；
 *   6. 第 3 到 5 步任何一项不对都回 403，不写原因（原因只进日志）。
 *
 * 收下的消息马上回 200（空串），处理放进按成员排的队列异步做（inbox.go）：企业微信 5 秒内收不到响应会重发。
 * 日志里不写消息内容、echostr、密钥与随机段，只写通道编号与结果。
 */

const (
	// maxBody 是回调请求体的上限。
	maxBody = 64 << 10
	// maxSkew 是 timestamp 与当前时间最多差多少。
	maxSkew = 5 * time.Minute
	// expireAfter：发出超过 30 分钟的消息不执行（企业微信的重发都在几秒以内，这只防时钟乱掉以后的旧消息）。
	expireAfter = 30 * time.Minute
	// noticeTimeout 是给名单外的人回提示的时限。
	noticeTimeout = 15 * time.Second
)

// ServeCallback 处理一个回调请求。key 是地址里的随机段，ip 是连接的对端地址（限流用，不读 X-Forwarded-For）。
func ServeCallback(w http.ResponseWriter, r *http.Request, key, ip string) {
	if r.Method != http.MethodGet && r.Method != http.MethodPost {
		http.NotFound(w, r)
		return
	}
	if !ipLimiters.allow(ip) {
		http.Error(w, http.StatusText(http.StatusTooManyRequests), http.StatusTooManyRequests)
		return
	}
	c := receivers.lookup(key)
	if c == nil {
		http.NotFound(w, r)
		return
	}
	c.serveCallback(w, r)
}

// receiverSet 是进程里打开了接收消息、已经登记回调的通道实例。
type receiverSet struct {
	mu   sync.Mutex
	list []*Channel
	// changed 在有通道登记时关闭并换新：等着交接的队列据此醒来（inbox.go）
	changed chan struct{}
}

var receivers = &receiverSet{changed: make(chan struct{})}

func (s *receiverSet) add(c *Channel) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.list = append(s.list, c)
	close(s.changed)
	s.changed = make(chan struct{})
}

func (s *receiverSet) remove(c *Channel) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.list = slices.DeleteFunc(s.list, func(x *Channel) bool { return x == c })
}

// lookup 按随机段找通道：比较的是 SHA-256，每一个都比完（常量时间，耗时不随匹配到第几个变化）。
func (s *receiverSet) lookup(key string) *Channel {
	if key == "" || len(key) > 256 {
		return nil
	}
	h := sha256.Sum256([]byte(key))
	s.mu.Lock()
	defer s.mu.Unlock()
	var found *Channel
	for _, c := range s.list {
		if subtle.ConstantTimeCompare(h[:], c.keyHash[:]) == 1 {
			found = c
		}
	}
	return found
}

// live 是这个通道编号、这个应用的、还在收消息的实例；changed 在下一次有通道登记时关闭。
func (s *receiverSet) live(confID uint, scope string) (*Channel, <-chan struct{}) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, c := range s.list {
		if c.confID == confID && c.cfg.scope() == scope && !c.closed.Load() {
			return c, s.changed
		}
	}
	return nil, s.changed
}

func (s *receiverSet) reset() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.list = nil
}

// envelope 是 POST 的请求体（XML）。
type envelope struct {
	XMLName    xml.Name `xml:"xml"`
	ToUserName string   `xml:"ToUserName"`
	AgentID    string   `xml:"AgentID"`
	Encrypt    string   `xml:"Encrypt"`
}

// message 是解密以后的消息（「消息格式」/90239、「事件格式」/90240）。
type message struct {
	XMLName      xml.Name `xml:"xml"`
	ToUserName   string   `xml:"ToUserName"`
	FromUserName string   `xml:"FromUserName"`
	CreateTime   int64    `xml:"CreateTime"`
	MsgType      string   `xml:"MsgType"`
	Content      string   `xml:"Content"`
	MsgID        string   `xml:"MsgId"`
	AgentID      string   `xml:"AgentID"`
	Event        string   `xml:"Event"`
}

func (c *Channel) serveCallback(w http.ResponseWriter, r *http.Request) {
	c.mu.RLock()
	cfg, crypt, revoked := c.cfg, c.crypt, c.callbackRevoked
	c.mu.RUnlock()
	if cfg == nil || crypt == nil || revoked || c.closed.Load() {
		http.NotFound(w, r)
		return
	}
	if !c.callbacks.Allow() {
		c.logger().Warnf("企业微信自建应用(%d): 回调太频繁，限流", c.confID)
		http.Error(w, http.StatusText(http.StatusTooManyRequests), http.StatusTooManyRequests)
		return
	}
	q := r.URL.Query()
	sig, ts, nonce := q.Get("msg_signature"), q.Get("timestamp"), q.Get("nonce")
	if len(sig) != 40 || ts == "" || len(ts) > 20 || nonce == "" || len(nonce) > 64 {
		c.reject(w, "缺少参数或参数格式不对")
		return
	}
	if !c.fresh(ts) {
		c.reject(w, "timestamp 与当前时间相差超过 5 分钟")
		return
	}
	if r.Method == http.MethodGet {
		c.verifyURL(w, crypt, sig, ts, nonce, q.Get("echostr"))
		return
	}
	c.receive(w, r, cfg, crypt, sig, ts, nonce)
}

// reject 回 403，不写原因；原因只进日志。
func (c *Channel) reject(w http.ResponseWriter, reason string) {
	c.logger().Infof("企业微信自建应用(%d): 拒绝回调：%s", c.confID, reason)
	http.Error(w, http.StatusText(http.StatusForbidden), http.StatusForbidden)
}

func (c *Channel) fresh(ts string) bool {
	n, err := strconv.ParseInt(ts, 10, 64)
	if err != nil {
		return false
	}
	d := c.now().Sub(time.Unix(n, 0))
	return d <= maxSkew && d >= -maxSkew
}

// verifyURL 处理验证 URL 的 GET：解密 echostr，原样回明文（不加引号、不带换行）。
func (c *Channel) verifyURL(w http.ResponseWriter, crypt *msgCrypt, sig, ts, nonce, echostr string) {
	// 参数里的 + 被当成空格解码时换回来：Base64 里没有空格
	echostr = strings.ReplaceAll(echostr, " ", "+")
	if echostr == "" || len(echostr) > 4096 {
		c.reject(w, "echostr 为空或太长")
		return
	}
	if err := crypt.verify(sig, ts, nonce, echostr); err != nil {
		c.reject(w, err.Error())
		return
	}
	plain, err := crypt.decrypt(echostr)
	if err != nil {
		c.reject(w, err.Error())
		return
	}
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(plain)
	c.logger().Infof("企业微信自建应用(%d): 回调地址验证通过", c.confID)
}

// receive 处理推送消息的 POST。
func (c *Channel) receive(w http.ResponseWriter, r *http.Request, cfg *Config, crypt *msgCrypt, sig, ts, nonce string) {
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxBody))
	if err != nil {
		c.reject(w, "请求体超过 64 KiB 或读取失败")
		return
	}
	var env envelope
	if xml.Unmarshal(body, &env) != nil || strings.TrimSpace(env.Encrypt) == "" {
		c.reject(w, "请求体不是接收消息的 XML（企业微信后台的数据格式要选 XML）")
		return
	}
	encrypt := strings.TrimSpace(env.Encrypt)
	if err = crypt.verify(sig, ts, nonce, encrypt); err != nil {
		c.reject(w, err.Error())
		return
	}
	plain, err := crypt.decrypt(encrypt)
	if err != nil {
		c.reject(w, err.Error())
		return
	}
	var m message
	if xml.Unmarshal(plain, &m) != nil {
		c.reject(w, "解密出来的不是消息 XML")
		return
	}
	if m.ToUserName != cfg.CorpID || (m.AgentID != "" && m.AgentID != strconv.FormatInt(cfg.AgentID, 10)) {
		c.reject(w, "消息不是发给这个应用的（企业 ID 或 AgentId 对不上）")
		return
	}
	key := cfg.scope() + "\x00"
	if m.MsgID != "" {
		key += "m:" + m.MsgID
	} else {
		key += "n:" + nonce + "\x00" + ts
	}
	w.WriteHeader(c.acceptOnce(cfg, m, key))
}

// 读取和校验请求体时配置可能已被撤销。只在核对、去重和入队时持锁，不锁网络读写。
func (c *Channel) acceptOnce(cfg *Config, m message, key string) int {
	c.mu.RLock()
	defer c.mu.RUnlock()
	if c.callbackRevoked || c.closed.Load() {
		return http.StatusNotFound
	}
	if seen.check(key) {
		// 企业微信的重发或重放：已经收下过，回 200 让它不再重发，不再处理
		c.logger().Debugf("企业微信自建应用(%d): 重复的回调，不再处理 msg_id=%s", c.confID, m.MsgID)
		return http.StatusOK
	}
	status := c.accept(cfg, m)
	if status != http.StatusOK {
		seen.forget(key)
	}
	return status
}

// accept 决定一条已经验证过的消息怎么处理，返回要回的状态码。只有文本消息交给 ChatOps，事件与别的消息类型忽略。
func (c *Channel) accept(cfg *Config, m message) int {
	switch m.MsgType {
	case "text":
	case "event":
		c.logger().Debugf("企业微信自建应用(%d): 忽略事件 event=%s", c.confID, shorten(m.Event, 32))
		return http.StatusOK
	default:
		c.logger().Infof("企业微信自建应用(%d): 只处理文字消息，忽略 msg_type=%s", c.confID, shorten(m.MsgType, 32))
		return http.StatusOK
	}
	user := strings.ToLower(strings.TrimSpace(m.FromUserName))
	text := strings.TrimSpace(m.Content)
	if !userIDRe.MatchString(user) || text == "" {
		return http.StatusOK
	}
	if m.CreateTime > 0 {
		if age := c.now().Sub(time.Unix(m.CreateTime, 0)); age > expireAfter {
			c.logger().Infof("企业微信自建应用(%d): 消息发出已 %s，不执行 user=%s msg_id=%s", c.confID, age.Round(time.Minute), user, m.MsgID)
			return http.StatusOK
		}
	}
	if !cfg.permitted(user) {
		c.logger().Infof("企业微信自建应用(%d): 拒绝名单外的消息 user=%s msg_id=%s", c.confID, user, m.MsgID)
		if denyNotices.allow(cfg.scope() + "\x00" + user) {
			c.sendNotice(user, denyText(user))
		}
		return http.StatusOK
	}
	in := notify.InboundMessage{
		ChannelType:   ChannelType,
		SourceConfID:  c.confID,
		ChannelUserID: user,
		Username:      user,
		ChatID:        user,
		MessageType:   "private",
		Text:          text,
	}
	if !inbox.push(inboxItem{msg: in, scope: cfg.scope(), msgID: m.MsgID}) {
		c.logger().Warnf("企业微信自建应用(%d): 处理不过来，请企业微信重发 user=%s msg_id=%s", c.confID, user, m.MsgID)
		return http.StatusServiceUnavailable
	}
	// 不记正文：/addrss 带着 RSS 地址里的 passkey
	c.logger().Infof("企业微信自建应用(%d): 收到消息 user=%s msg_id=%s len=%d", c.confID, user, m.MsgID, len(text))
	return http.StatusOK
}

// denyText 是名单外的人发消息时的回复：管理员从这里拿到要填进名单的 UserID。
func denyText(user string) string {
	return "你不在这个 pt-tools 应用的名单里，发来的消息没有处理。\n你的 UserID 是 " + user +
		"\n请 pt-tools 的管理员在通道设置里把它填进「管理员 UserID」或「允许的成员 UserID」。"
}

// sendNotice 在后台发一条提示（受生命周期 ctx 管，Close 时取消），不拖慢回调的响应。
func (c *Channel) sendNotice(user, text string) {
	c.spawn(func() {
		ctx, cancel := context.WithTimeout(c.ctx, noticeTimeout)
		defer cancel()
		err := c.Send(ctx, notify.Notification{Text: text, UserID: user, Targets: map[string]string{"chat_id": user}})
		if err != nil && c.ctx.Err() == nil {
			c.logger().Warnf("企业微信自建应用(%d): 发送提示失败: %v", c.confID, err)
		}
	})
}
