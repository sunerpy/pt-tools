package wecomaibot

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/sunerpy/pt-tools/internal/notify"
	"github.com/sunerpy/pt-tools/internal/notify/adapter/outbound"
)

const (
	// maxContentBytes：markdown 与流式消息的 content 最长 20480 个字节（文档「markdown消息」「流式消息回复」），更长的分几条发。
	maxContentBytes = 20480
	// maxSegments 是一条通知最多分几条发，再多的截断并注明。
	maxSegments   = 8
	truncatedNote = "…（内容过长，已截断）"
	// 主动推送的会话类型（文档「主动推送消息」的 chat_type）：1 单聊（chatid 填 userid），2 群聊。
	chatTypeSingle = 1
	chatTypeGroup  = 2
)

// errNoTarget 是没有可推送的会话。
var errNoTarget = errors.New("企业微信智能机器人通道没有可推送的会话：通知没有指定收件人，通道也没有填默认会话（这时机器人只回复消息）")

// target 是推送的目标会话。
type target struct {
	chatID string
	group  bool
}

func (t target) chatType() int {
	if t.group {
		return chatTypeGroup
	}
	return chatTypeSingle
}

/*
 * Send 发一条消息。两条路：
 *   - ChatOps 的回复（OriginalMessageID 是这个机器人 24 小时内收到的消息回调的 req_id，会话也对得上）：
 *     用回复帧 aibot_respond_msg 发一条结束了的流式消息（finish=true）。回复帧被企业微信拒绝时（errcode 不是 0）
 *     改用主动推送发到同一个会话：用户刚在这个会话里发过消息，可以推送。
 *   - 其余的（业务通知、测试消息）：主动推送 aibot_send_msg（只支持 markdown 与模板卡片，这里用 markdown）。
 *     只能推送到给机器人发过消息的会话（chats.go），查不到时不发、说明原因。
 *
 * 按钮与图片不发；链接附在最后。每个会话按 limiters 限速（回复与推送合计）。
 */
func (c *Channel) Send(ctx context.Context, n notify.Notification) error {
	cfg, confID := c.config()
	if cfg == nil || !c.inited.Load() {
		return errors.New("企业微信智能机器人通道没有初始化")
	}
	if c.closed.Load() {
		return errors.New("企业微信智能机器人通道已关闭")
	}
	content := buildContent(n)
	if strings.TrimSpace(content) == "" {
		return nil
	}
	parts := splitBytes(content, maxContentBytes, maxSegments)
	if ref, reqID, ok := replyTarget(cfg, n); ok {
		l, err := c.linkFor(cfg)
		if err != nil {
			return err
		}
		to := target{chatID: ref.chatID, group: ref.group}
		for _, p := range parts {
			if err := c.respond(ctx, l, cfg, confID, reqID, to, p); err != nil {
				return err
			}
		}
		return nil
	}
	to, err := pushTarget(cfg, n)
	if err != nil {
		return err
	}
	l, err := c.linkFor(cfg)
	if err != nil {
		return err
	}
	for _, p := range parts {
		if err := c.push(ctx, l, cfg, to, p); err != nil {
			return err
		}
	}
	return nil
}

// replyTarget 判断这是不是对一条消息回调的回复：req_id 在回复表里（24 小时以内），且收件会话与记下的一致。
func replyTarget(cfg *Config, n notify.Notification) (replyRef, string, bool) {
	reqID := strings.TrimSpace(n.OriginalMessageID)
	if reqID == "" {
		return replyRef{}, "", false
	}
	ref, ok := replies.get(cfg.BotID + "\x00" + reqID)
	if !ok {
		return replyRef{}, "", false
	}
	if want := strings.TrimSpace(n.Targets["chat_id"]); want != "" && want != ref.chatID {
		return replyRef{}, "", false
	}
	return ref, reqID, true
}

// pushTarget 是主动推送的会话：Targets["chat_id"] → UserID（单聊）→ 通道的默认会话；必须给机器人发过消息。
// 管理员、绑定账号这两级回退在 app 层做（defaultRecipient）。
func pushTarget(cfg *Config, n notify.Notification) (target, error) {
	id := ""
	for _, v := range []string{n.Targets["chat_id"], n.UserID, cfg.DefaultChatID} {
		if v = strings.TrimSpace(v); v != "" {
			id = v
			break
		}
	}
	if id == "" {
		return target{}, errNoTarget
	}
	if !validID(id) {
		return target{}, fmt.Errorf("企业微信智能机器人：收件会话格式不对：%q", shorten(id, 64))
	}
	e, ok, err := chats.lookup(cfg.BotID, id)
	if !ok && err != nil {
		// 名单没能从库里读出来：内存里也没有这个会话时才报读库的错误
		return target{}, err
	}
	if !ok {
		return target{}, errors.New("企业微信智能机器人选定的会话还没有给机器人发过消息。请核对收件人，再用该账号单聊机器人发送 /help，或在目标群里 @ 机器人发一条消息，然后重试。")
	}
	return target{chatID: e.ID, group: e.Group}, nil
}

// linkFor 是发消息用的连接：自己的；自己没连（保存前的检查、outbox 的回退）时借进程里同一个机器人、同一套凭据的那一条。
func (c *Channel) linkFor(cfg *Config) (*link, error) {
	if l := c.cur.Load(); l != nil && l.alive() {
		return l, nil
	}
	if o := bots.owner(cfg.BotID); o != nil && o != c {
		if ocfg, _ := o.config(); ocfg != nil && ocfg.secretFP() == cfg.secretFP() {
			if l := o.cur.Load(); l != nil && l.alive() {
				return l, nil
			}
		}
	}
	reason := c.lastError()
	const problem = "企业微信智能机器人的长连接没有连上。"
	if c.conflict.Load() {
		return nil, errors.New(problem + reason + "。请先停用重复的通道，再等待重连。")
	}
	if c.state.Load() == stateKicked {
		// 被另一条连接顶掉时不会自动重连，lastError 已说明如何恢复。
		return nil, errors.New(problem + reason)
	}
	if reason != "" {
		reason += "。"
	}
	return nil, errors.New(problem + reason + "请等「消息通知」列表显示「已连接」后再试。")
}

// respond 用回复帧回一段；企业微信拒绝回复帧时改用主动推送发到同一个会话。
func (c *Channel) respond(ctx context.Context, l *link, cfg *Config, confID uint, reqID string, to target, content string) error {
	if err := c.waitQuota(ctx, cfg, to); err != nil {
		return err
	}
	body := map[string]any{
		"msgtype": "stream",
		"stream":  map[string]any{"id": newReqID("stream"), "finish": true, "content": content},
	}
	a, err := l.request(ctx, cmdRespondMsg, reqID, body, c.timing(c.ackTimeout, defaultAckTimeout))
	if err != nil {
		return fmt.Errorf("企业微信智能机器人回复失败: %s", c.clean(cfg, err))
	}
	if a.Code == 0 {
		return nil
	}
	c.logger().Infof("企业微信智能机器人(%d): 回复帧被拒（errcode=%d，%s），改用主动推送发到同一个会话",
		confID, a.Code, outbound.Clean(a.Msg, cfg.Secret))
	return c.sendMsg(ctx, l, cfg, to, content)
}

// push 主动推送一段。
func (c *Channel) push(ctx context.Context, l *link, cfg *Config, to target, content string) error {
	if err := c.waitQuota(ctx, cfg, to); err != nil {
		return err
	}
	return c.sendMsg(ctx, l, cfg, to, content)
}

// sendMsg 发 aibot_send_msg（不等限速，调用方已经等过）。
func (c *Channel) sendMsg(ctx context.Context, l *link, cfg *Config, to target, content string) error {
	body := map[string]any{
		"chatid":    to.chatID,
		"chat_type": to.chatType(),
		"msgtype":   "markdown",
		"markdown":  map[string]string{"content": content},
	}
	a, err := l.request(ctx, cmdSendMsg, newReqID(cmdSendMsg), body, c.timing(c.ackTimeout, defaultAckTimeout))
	if err != nil {
		return fmt.Errorf("企业微信智能机器人推送失败: %s", c.clean(cfg, err))
	}
	if a.Code != 0 {
		return fmt.Errorf("企业微信智能机器人推送失败（errcode=%d，%s）", a.Code, outbound.Clean(a.Msg, cfg.Secret))
	}
	return nil
}

// waitQuota 等这个会话的发送配额。
func (c *Channel) waitQuota(ctx context.Context, cfg *Config, to target) error {
	if err := limiters.get(cfg.BotID + "\x00" + to.chatID).Wait(ctx); err != nil {
		return fmt.Errorf("企业微信智能机器人发送失败：等发送配额时超时（每个会话每分钟最多 %d 条）: %w", sendPerMinute, err)
	}
	return nil
}

// buildContent 是 markdown 内容：标题加粗放第一行，链接放最后一行。
func buildContent(n notify.Notification) string {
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

// safeLink 只认 http(s) 链接，且不带空白与括号（放进 markdown 链接不会把语法撑破）；不认时为空串。
func safeLink(raw string) string {
	l := strings.TrimSpace(raw)
	u, err := url.Parse(l)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || strings.ContainsAny(l, " \t\r\n()<>\"") {
		return ""
	}
	return l
}

// tagRe 是会被当成标签的开头：< 后面跟字母、/ 或 !。
var tagRe = regexp.MustCompile(`<([A-Za-z/!])`)

// neutralize 中和发出去的文字（来自站点的种子标题与模型，当成不可信的内容）里会被渲染的写法：
//   - < 加字母、/ 或 ! 换成全角的 ＜：流式消息里的 <think></think> 会被显示成思考过程，种子标题能把正文藏进去；
//     别的标签同样不让它生效；
//   - ]( 换成全角的 ］(：markdown 会把 [文字](链接) 渲染成链接，种子标题能伪造一个看不见真实地址的链接。
//
// 换掉以后原文照样以文字显示。
func neutralize(s string) string {
	s = tagRe.ReplaceAllString(s, "＜$1")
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
