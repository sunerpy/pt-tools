package wecomapp

import (
	"context"
	"errors"
	"fmt"
	"html"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"golang.org/x/time/rate"

	"github.com/sunerpy/pt-tools/internal/notify"
	"github.com/sunerpy/pt-tools/internal/notify/adapter/outbound"
)

const (
	// maxContentBytes：text 与 markdown 的 content 最长 2048 个字节（「发送应用消息」文档，超过会被截断），更长的分几条发。
	maxContentBytes = 2048
	// maxSegments 是一条通知最多分几条发，再多的截断并注明。
	maxSegments   = 8
	truncatedNote = "…（内容过长，已截断）"
	// textcard 的标题不超过 128 个字符、描述不超过 512 个字符、链接最长 2048 字节。
	cardTitleRunes = 128
	cardDescRunes  = 512
	cardURLBytes   = 2048
	// dedupeInterval 是重复消息检查的时间间隔（秒）：盖住 outbox 的三次重试（10 秒、1 分钟、5 分钟）。
	// 一条通知分几条发、发到一半失败时，重试会重发已经送到的那几条，企业微信按内容去掉。
	dedupeInterval = 600
)

// 每个应用对同一个成员每分钟最多 30 条、每小时最多 1000 条，超出的企业微信直接丢掉、不报错（「发送应用消息」文档）。
// 所以自己限速：每个成员每分钟 15 条、桶里最多 10 个令牌，任意一分钟最多 25 条、任意一小时最多 910 条。
const (
	sendPerMinute = 15
	sendBurst     = 10
	// maxLimiters 是令牌桶表的上限：一次发送最多 1000 个成员，要装得下几次这样的发送
	maxLimiters = 4096
)

// recipients 是一次发送的收件人：成员、部门、标签各自用 | 分隔。
type recipients struct {
	user, party, tag string
}

// limitKeys 是一次发送要扣配额的令牌桶（scope 是应用）：明确列出的成员每人一个桶，同一个成员出现在几组收件人里
// 也只有这一份配额；UserID 不分大小写，按小写算。部门、标签与 @all 不知道里面有哪些成员，合起来按整组一个桶。
func (r recipients) limitKeys(scope string) []string {
	var keys []string
	if r.user != "" && r.user != "@all" {
		for _, u := range strings.Split(r.user, "|") {
			if k := scope + "\x00u:" + strings.ToLower(u); !slices.Contains(keys, k) {
				keys = append(keys, k)
			}
		}
	}
	if r.user == "@all" || r.party != "" || r.tag != "" {
		all := ""
		if r.user == "@all" {
			all = "@all"
		}
		keys = append(keys, scope+"\x00g:"+all+"\x00"+r.party+"\x00"+r.tag)
	}
	return keys
}

// resolveRecipients 是收件人：Targets["chat_id"] → UserID → 通道的默认成员、部门与标签。
// 管理员、绑定账号这两级回退在 app 层做（defaultRecipient）。
func resolveRecipients(n notify.Notification, cfg *Config) (recipients, error) {
	for _, v := range []string{n.Targets["chat_id"], n.UserID} {
		if v = strings.TrimSpace(v); v != "" {
			user, err := recipientList(v, "收件人", userIDRe, maxToUser, true)
			if err != nil {
				return recipients{}, fmt.Errorf("企业微信自建应用：%w", err)
			}
			return recipients{user: user}, nil
		}
	}
	r := recipients{user: cfg.ToUser, party: cfg.ToParty, tag: cfg.ToTag}
	if r.user == "" && r.party == "" && r.tag == "" {
		return r, errors.New("企业微信自建应用通道没有收件人：通知没有指定成员，通道也没有填默认的成员、部门或标签")
	}
	return r, nil
}

// Send 发一条通知。只在没有初始化或已关闭时拒发。按钮与图片不发；链接附在文字最后（textcard 放在卡片上）。
func (c *Channel) Send(ctx context.Context, n notify.Notification) error {
	c.mu.RLock()
	cl, cfg := c.client, c.cfg
	c.mu.RUnlock()
	if cl == nil || cfg == nil {
		return errors.New("企业微信自建应用通道没有初始化")
	}
	if c.closed.Load() {
		return errors.New("企业微信自建应用通道已关闭")
	}
	to, err := resolveRecipients(n, cfg)
	if err != nil {
		return err
	}
	// 业务通知开重复消息检查（见 dedupeInterval）。ChatOps 的回复与测试消息不开：同样的命令半小时里发两次，
	// 回复往往一字不差，开着的话第二次的回复会被企业微信悄悄丢掉。
	dedupe := n.Event != nil && n.Event.Type != notify.EventTest
	for _, p := range buildPayloads(n, cfg.MsgType) {
		if err := c.post(ctx, cl, to, p, dedupe); err != nil {
			return err
		}
	}
	return nil
}

// post 发一条已经组好的消息体：先等限速，access_token 被拒时作废缓存、重换一次。
func (c *Channel) post(ctx context.Context, cl *client, to recipients, body map[string]any, dedupe bool) error {
	if err := limiters.wait(ctx, to.limitKeys(cl.cfg.scope())); err != nil {
		return fmt.Errorf("企业微信自建应用发送失败：等发送配额时超时（每个成员每分钟最多 %d 条）: %w", sendPerMinute, err)
	}
	payload := map[string]any{"agentid": cl.cfg.AgentID}
	for k, v := range body {
		payload[k] = v
	}
	if to.user != "" {
		payload["touser"] = to.user
	}
	if to.party != "" {
		payload["toparty"] = to.party
	}
	if to.tag != "" {
		payload["totag"] = to.tag
	}
	if dedupe {
		payload["enable_duplicate_check"] = 1
		payload["duplicate_check_interval"] = dedupeInterval
	}
	for attempt := 0; ; attempt++ {
		token, err := tokens.get(ctx, cl)
		if err != nil {
			return err
		}
		res, err := cl.sendMessage(ctx, token, payload)
		if err != nil {
			return err
		}
		switch {
		case res.Code == 0:
			if res.InvalidUser != "" || res.InvalidParty != "" || res.InvalidTag != "" || res.Unlicensed != "" {
				// 部分收件人无效时企业微信照常发给其余的人，只在结果里列出无效的
				c.logger().Warnf("企业微信自建应用(%d): 部分收件人没有收到（不在可见范围或不存在） invaliduser=%s invalidparty=%s invalidtag=%s unlicenseduser=%s",
					c.confID, res.InvalidUser, res.InvalidParty, res.InvalidTag, res.Unlicensed)
			}
			return nil
		case tokenRejected(res.Code) && attempt == 0:
			tokens.invalidate(cl, token)
			continue
		default:
			return newAPIError(res.Code, res.Msg, token, cl.cfg.Secret)
		}
	}
}

// buildPayloads 按消息格式组出要发的消息体（不含收件人与 agentid）；文字太长时分成几条。
func buildPayloads(n notify.Notification, msgType string) []map[string]any {
	if msgType == MsgTextCard {
		if card, ok := textCard(n); ok {
			return []map[string]any{{"msgtype": MsgTextCard, MsgTextCard: card}}
		}
		// textcard 必须有链接：没有链接的通知照文本发
		msgType = MsgText
	}
	var content string
	if msgType == MsgMarkdown {
		content = markdownContent(n)
	} else {
		content = neutralize(outbound.Text(n))
	}
	if strings.TrimSpace(content) == "" {
		return nil
	}
	parts := splitBytes(content, maxContentBytes, maxSegments)
	out := make([]map[string]any, 0, len(parts))
	for _, p := range parts {
		out = append(out, map[string]any{"msgtype": msgType, msgType: map[string]string{"content": p}})
	}
	return out
}

// markdownContent 是 markdown 消息的内容：标题加粗放第一行，链接放最后一行。
func markdownContent(n notify.Notification) string {
	var b strings.Builder
	if t := strings.TrimSpace(n.Title); t != "" {
		b.WriteString("**" + neutralize(t) + "**\n")
	}
	if t := strings.TrimSpace(n.Text); t != "" {
		b.WriteString(neutralize(t) + "\n")
	}
	if l := safeLink(n.Link); l != "" {
		b.WriteString("[查看详情](" + l + ")\n")
	}
	return strings.TrimRight(b.String(), "\n")
}

// textCard 是文本卡片：标题、描述（HTML，换行写成 <br>）与链接。没有可用的链接时返回 false。
func textCard(n notify.Notification) (map[string]string, bool) {
	link := safeLink(n.Link)
	if link == "" || len(link) > cardURLBytes {
		return nil, false
	}
	title := strings.TrimSpace(n.Title)
	text := strings.TrimSpace(n.Text)
	if title == "" {
		title, text, _ = strings.Cut(text, "\n")
		title, text = strings.TrimSpace(title), strings.TrimSpace(text)
	}
	if title == "" {
		title = "pt-tools 通知"
	}
	// 标题按纯文本显示：尖括号换成全角，免得被当成标签
	title = strings.NewReplacer("<", "＜", ">", "＞").Replace(truncateRunes(title, cardTitleRunes))
	return map[string]string{"title": title, "description": cardDescription(text), "url": link}, true
}

// cardDescription 把文字转义成卡片描述的 HTML（来自站点与模型的文字不能带标签），不超过 512 个字符。
func cardDescription(text string) string {
	escape := func(s string) string {
		return strings.ReplaceAll(html.EscapeString(strings.ReplaceAll(s, "\r", "")), "\n", "<br>")
	}
	if d := escape(text); utf8.RuneCountInString(d) <= cardDescRunes {
		return d
	}
	runes := []rune(text)
	for n := len(runes); n > 0; n = n * 9 / 10 {
		if d := escape(string(runes[:n]) + "…"); utf8.RuneCountInString(d) <= cardDescRunes {
			return d
		}
	}
	return "…"
}

// safeLink 只认 http(s) 链接，且不带空白与括号（放进 markdown 链接不会把语法撑破）；不认时为空串。
func safeLink(raw string) string {
	l := strings.TrimSpace(raw)
	u, err := url.Parse(l)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || strings.ContainsAny(l, " \t\r\n()<>\"") {
		return ""
	}
	return l
}

// aTagRe 是文本消息里会被当成链接的 A 标签开头（不分大小写）。
var aTagRe = regexp.MustCompile(`(?i)<a`)

// neutralize 中和发出去的文字（来自站点的种子标题与模型，当成不可信的内容）里会被企业微信渲染的写法：
//   - <a 换成全角的 ＜a：文本消息支持 A 标签（「发送应用消息」文档），种子标题能伪造一个看不见真实地址的链接；
//   - ]( 换成全角的 ］(：markdown 会把 [文字](链接) 渲染成链接。
//
// 换掉以后链接地址照样以文字显示。
func neutralize(s string) string {
	s = aTagRe.ReplaceAllStringFunc(s, func(m string) string { return "＜" + m[1:] })
	return strings.ReplaceAll(s, "](", "］(")
}

// splitBytes 把 s 切成每段不超过 limit 个字节的几段：不切坏 UTF-8，尽量在换行处切；最多 maxParts 段，
// 再多的截断并在最后一段注明。不是合法 UTF-8 的字节先换成 U+FFFD：一长串续字节里找不到字符边界，切点会是 0、
// 循环不前进；JSON 编码也会把每个坏字节换成 3 个字节，切好的段就超过上限了。
func splitBytes(s string, limit, maxParts int) []string {
	var parts []string
	rest := strings.ToValidUTF8(s, "\uFFFD")
	for len(rest) > limit {
		if len(parts) == maxParts-1 {
			cut := runeBoundary(rest, limit-len(truncatedNote))
			parts = append(parts, strings.TrimRight(rest[:cut], "\n")+truncatedNote)
			return parts
		}
		cut := runeBoundary(rest, limit)
		if i := strings.LastIndexByte(rest[:cut], '\n'); i > cut/2 {
			cut = i + 1
		}
		if p := strings.TrimRight(rest[:cut], "\n"); p != "" {
			parts = append(parts, p)
		}
		rest = strings.TrimLeft(rest[cut:], "\n")
	}
	if rest != "" || len(parts) == 0 {
		parts = append(parts, rest)
	}
	return parts
}

// runeBoundary 是不超过 n 的、落在字符边界上的最大切点。
func runeBoundary(s string, n int) int {
	if n >= len(s) {
		return len(s)
	}
	for n > 0 && !utf8.RuneStart(s[n]) {
		n--
	}
	return n
}

func truncateRunes(s string, n int) string {
	if r := []rune(s); len(r) > n {
		return string(r[:n-1]) + "…"
	}
	return s
}

// limiterSet 是进程级的令牌桶表，按「应用 + 成员」或「应用 + 部门、标签」分开：热重载重建实例以后照样有效。
// 桶只经 wait 使用，取令牌在 mu 里做：一次发送要的几个桶要么都扣一个，要么都不扣。
type limiterSet struct {
	mu sync.Mutex
	m  map[string]*rate.Limiter
}

var limiters = &limiterSet{m: map[string]*rate.Limiter{}}

// wait 等到 keys 里每个桶都有令牌，再一起各扣一个。等不到（ctx 取消，或者要等的时间超过 ctx 的时限）时谁的都不扣。
// 一次发给几个成员时，只要有一个人的配额用完了就整条等：企业微信会把超出的那个人的消息悄悄丢掉，不报错。
func (s *limiterSet) wait(ctx context.Context, keys []string) error {
	for {
		delay := s.take(keys)
		if delay == 0 {
			return nil
		}
		if dl, ok := ctx.Deadline(); ok && time.Until(dl) < delay {
			return fmt.Errorf("要等 %s，超过了时限: %w", delay.Round(time.Second), context.DeadlineExceeded)
		}
		timer := time.NewTimer(delay)
		select {
		case <-timer.C:
		case <-ctx.Done():
			timer.Stop()
			return ctx.Err()
		}
	}
}

// take 在每个桶都有令牌时各扣一个、返回 0；否则什么都不扣，返回最慢的那个桶还要等多久。
func (s *limiterSet) take(keys []string) time.Duration {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now()
	s.makeRoom(now, len(keys))
	ls := make([]*rate.Limiter, 0, len(keys))
	var delay time.Duration
	for _, k := range keys {
		l := s.m[k]
		if l == nil {
			l = rate.NewLimiter(rate.Limit(float64(sendPerMinute)/60), sendBurst)
			s.m[k] = l
		}
		ls = append(ls, l)
		if tokens := l.TokensAt(now); tokens < 1 {
			if d := time.Duration((1 - tokens) * 60 / sendPerMinute * float64(time.Second)); d > delay {
				delay = d
			}
		}
	}
	if delay > 0 {
		// 至少等 10 毫秒：算出来的时间四舍五入以后可能是 0，不能空转
		return max(delay, 10*time.Millisecond)
	}
	for _, l := range ls {
		l.AllowN(now, 1)
	}
	return 0
}

// makeRoom 在表快满时先去掉已经攒满令牌的桶（和新建的一样，去掉不丢状态），还不够时整表重来。
func (s *limiterSet) makeRoom(now time.Time, need int) {
	if len(s.m)+need <= maxLimiters {
		return
	}
	for k, l := range s.m {
		if l.TokensAt(now) >= sendBurst {
			delete(s.m, k)
		}
	}
	if len(s.m)+need > maxLimiters {
		s.m = map[string]*rate.Limiter{}
	}
}

func (s *limiterSet) reset() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.m = map[string]*rate.Limiter{}
}
