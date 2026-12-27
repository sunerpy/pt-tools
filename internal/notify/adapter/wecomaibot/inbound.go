package wecomaibot

import (
	"context"
	"encoding/json"
	"strings"
	"time"
	"unicode"

	"github.com/sunerpy/pt-tools/internal/notify"
	"github.com/sunerpy/pt-tools/internal/notify/adapter/outbound"
)

// expireAfter：发出超过 30 分钟才送到的消息不执行（与飞书、企业微信自建应用一致）。回调里有 create_time 时才判断。
const expireAfter = 30 * time.Minute

// msgBody 是消息回调的 body（文档「接收消息回调」，各消息类型的结构见「接收消息」/document/path/100719）。
type msgBody struct {
	MsgID      string `json:"msgid"`
	AIBotID    string `json:"aibotid"`
	ChatID     string `json:"chatid"`
	ChatType   string `json:"chattype"`
	CreateTime int64  `json:"create_time"`
	From       struct {
		UserID string `json:"userid"`
	} `json:"from"`
	MsgType string `json:"msgtype"`
	Text    *struct {
		Content string `json:"content"`
	} `json:"text"`
	// Voice 是语音消息：企业微信已经把语音转成文字放在 content 里（「接收消息」的语音结构体，只在单聊）
	Voice *struct {
		Content string `json:"content"`
	} `json:"voice"`
	Mixed *struct {
		MsgItem []struct {
			MsgType string `json:"msgtype"`
			Text    *struct {
				Content string `json:"content"`
			} `json:"text"`
		} `json:"msg_item"`
	} `json:"mixed"`
	// CompatInfo 有值时这条回调不是普通用户消息（智能助理调用、频道），回复要带 to_ai_assistant 等字段，这里不处理
	CompatInfo json.RawMessage `json:"compat_info"`
}

// onCallback 处理有 cmd 的帧。在读协程里调用：只做内存操作，要发消息的放进后台协程，命令交给按人排的队列（inbox.go）。
// 断开事件在 link.readLoop 里处理；进入会话事件回欢迎语（onEvent），模板卡片、用户反馈事件不用回，忽略。
func (c *Channel) onCallback(f inFrame) {
	switch f.Cmd {
	case cmdMsgCallback:
		c.onMessage(f)
	case cmdEventCallback:
		c.onEvent(f)
	default:
		_, confID := c.config()
		c.logger().Debugf("企业微信智能机器人(%d): 忽略不认识的帧 cmd=%s", confID, shorten(f.Cmd, 32))
	}
}

// eventBody 是事件回调的 body（文档「接收事件回调」）。
type eventBody struct {
	MsgID      string `json:"msgid"`
	CreateTime int64  `json:"create_time"`
	AIBotID    string `json:"aibotid"`
	ChatType   string `json:"chattype"`
	From       struct {
		UserID string `json:"userid"`
	} `json:"from"`
	Event struct {
		EventType string `json:"eventtype"`
	} `json:"event"`
}

const (
	// welcomeWithin 是回欢迎语的时限：文档要求收到进入会话事件以后 5 秒内回复，超时就发不出去了。
	welcomeWithin = 4 * time.Second
	// welcomeStale：发出超过 1 分钟才送到的进入会话事件不回（早就过了 5 秒的回复期限）。
	welcomeStale = time.Minute
)

// onEvent 处理事件回调。只有进入会话事件（用户当天首次进入单聊）要回：名单里的人回一句欢迎语，名单外的不回
// （他发消息时会收到带 UserID 的提示）。同一个事件只回一次；别的事件忽略。
func (c *Channel) onEvent(f inFrame) {
	cfg, confID := c.config()
	if cfg == nil {
		return
	}
	log := c.logger()
	var e eventBody
	if json.Unmarshal(f.Body, &e) != nil {
		log.Warnf("企业微信智能机器人(%d): 事件回调的格式不对，忽略", confID)
		return
	}
	if e.Event.EventType != eventEnterChat {
		log.Debugf("企业微信智能机器人(%d): 忽略事件 eventtype=%s", confID, shorten(e.Event.EventType, 32))
		return
	}
	reqID := strings.TrimSpace(f.Headers.ReqID)
	user := strings.TrimSpace(e.From.UserID)
	if reqID == "" || !validID(user) || (e.ChatType != "" && e.ChatType != "single") {
		return
	}
	if e.AIBotID != "" && e.AIBotID != cfg.BotID {
		log.Warnf("企业微信智能机器人(%d): 事件不是发给这个机器人的（aibotid 对不上），忽略 msgid=%s", confID, shorten(e.MsgID, 64))
		return
	}
	if e.MsgID != "" && seen.check(cfg.BotID+"\x00event\x00"+e.MsgID) {
		return
	}
	if e.CreateTime > 0 && c.now().Sub(time.Unix(e.CreateTime, 0)) > welcomeStale {
		log.Debugf("企业微信智能机器人(%d): 进入会话事件到得太晚，不回欢迎语 user=%s", confID, user)
		return
	}
	if !cfg.permitted(user) {
		log.Infof("企业微信智能机器人(%d): 名单外的人进入了会话，不回欢迎语 user=%s", confID, user)
		return
	}
	c.sendWelcome(reqID, cfg, confID, user)
}

// sendWelcome 在后台用 aibot_respond_welcome_msg 回欢迎语（文本）。限时 welcomeWithin，失败只记日志：
// 欢迎语只能在 5 秒内回，也不能改用推送（这个人还没给机器人发过消息）。
func (c *Channel) sendWelcome(reqID string, cfg *Config, confID uint, user string) {
	c.spawn(func() {
		ctx, cancel := context.WithTimeout(c.lifetime(), welcomeWithin)
		defer cancel()
		l, err := c.linkFor(cfg)
		if err == nil {
			err = c.waitQuota(ctx, cfg, target{chatID: user})
		}
		var a ack
		if err == nil {
			body := map[string]any{"msgtype": "text", "text": map[string]string{"content": welcomeText}}
			a, err = l.request(ctx, cmdRespondWelcome, reqID, body, welcomeWithin)
		}
		switch {
		case err != nil:
			if c.lifetime().Err() == nil {
				c.logger().Infof("企业微信智能机器人(%d): 回欢迎语失败 user=%s: %s", confID, user, c.clean(cfg, err))
			}
		case a.Code != 0:
			c.logger().Infof("企业微信智能机器人(%d): 欢迎语被拒（errcode=%d，%s） user=%s",
				confID, a.Code, outbound.Clean(a.Msg, cfg.Secret), user)
		default:
			c.logger().Infof("企业微信智能机器人(%d): 已回欢迎语 user=%s", confID, user)
		}
	})
}

// onMessage 处理一条消息回调。
func (c *Channel) onMessage(f inFrame) {
	cfg, confID := c.config()
	if cfg == nil {
		return
	}
	log := c.logger()
	var m msgBody
	if json.Unmarshal(f.Body, &m) != nil {
		log.Warnf("企业微信智能机器人(%d): 消息回调的格式不对，忽略", confID)
		return
	}
	reqID := strings.TrimSpace(f.Headers.ReqID)
	user := strings.TrimSpace(m.From.UserID)
	if reqID == "" || !validID(user) {
		return
	}
	if m.AIBotID != "" && m.AIBotID != cfg.BotID {
		log.Warnf("企业微信智能机器人(%d): 消息不是发给这个机器人的（aibotid 对不上），忽略 msgid=%s", confID, shorten(m.MsgID, 64))
		return
	}
	if len(m.CompatInfo) > 0 && string(m.CompatInfo) != "null" {
		log.Infof("企业微信智能机器人(%d): 忽略智能助理或频道发来的回调 msgid=%s", confID, shorten(m.MsgID, 64))
		return
	}
	group := m.ChatType == "group"
	chatID := user
	if group {
		chatID = strings.TrimSpace(m.ChatID)
		if !validID(chatID) {
			return
		}
	}
	if m.MsgID != "" && seen.check(cfg.BotID+"\x00"+m.MsgID) {
		log.Debugf("企业微信智能机器人(%d): 重复的消息回调，不再处理 msgid=%s", confID, shorten(m.MsgID, 64))
		return
	}
	now := c.now()
	// 这个会话从此可以推送（不管发消息的人在不在名单里：企业微信的规则只看会话里有没有人给机器人发过消息）
	if dirty, err := chats.remember(cfg.BotID, chatID, group, now); err != nil {
		log.Warnf("企业微信智能机器人(%d): %v", confID, err)
	} else if dirty {
		c.spawn(func() {
			if err := chats.save(cfg.BotID); err != nil {
				log.Warnf("企业微信智能机器人(%d): %v", confID, err)
			}
		})
	}
	replies.put(cfg.BotID+"\x00"+reqID, replyRef{chatID: chatID, group: group})
	to := target{chatID: chatID, group: group}
	chatType := "single"
	if group {
		chatType = "group"
	}
	if !cfg.permitted(user) {
		log.Infof("企业微信智能机器人(%d): 拒绝名单外的消息 user=%s chattype=%s msgid=%s", confID, user, chatType, shorten(m.MsgID, 64))
		// 群里不回：名单外的人在群里 @ 机器人，回一句提示只会打扰别人
		if len(cfg.AdminUsers) == 0 && m.ChatType == "single" && m.MsgType == "text" && m.Text != nil &&
			strings.TrimSpace(m.Text.Content) == "/help" && (m.CreateTime == 0 || now.Sub(time.Unix(m.CreateTime, 0)) < setupTTL) {
			c.sendSetupNotice(reqID, user, now)
			return
		}
		if !group && denyNotices.allow(cfg.BotID+"\x00"+user) {
			c.sendNotice(reqID, to, denyText(user))
		}
		return
	}
	if m.CreateTime > 0 {
		if age := now.Sub(time.Unix(m.CreateTime, 0)); age > expireAfter {
			log.Infof("企业微信智能机器人(%d): 消息发出已 %s，不执行 user=%s msgid=%s", confID, age.Round(time.Minute), user, shorten(m.MsgID, 64))
			return
		}
	}
	text, ok := messageText(m)
	if !ok {
		log.Infof("企业微信智能机器人(%d): 只处理文字与语音消息，回一句不支持 msgtype=%s user=%s", confID, shorten(m.MsgType, 32), user)
		c.sendNotice(reqID, to, unsupportedText)
		return
	}
	if group {
		text = stripMention(text)
	}
	text = strings.TrimSpace(text)
	if text == "" {
		if m.MsgType == "voice" {
			// 语音转不出文字：回一句没听清，不然发的人不知道这条没有处理
			c.sendNotice(reqID, to, voiceEmptyText)
		}
		return
	}
	in := notify.InboundMessage{
		ChannelType:   ChannelType,
		SourceConfID:  confID,
		ChannelUserID: user,
		Username:      user,
		ChatID:        chatID,
		MessageType:   "private",
		Text:          text,
		MessageID:     reqID,
	}
	if group {
		in.MessageType = "group"
	}
	if !inbox.push(inboxItem{msg: in, botID: cfg.BotID, msgID: m.MsgID}) {
		log.Warnf("企业微信智能机器人(%d): 这个人排队的消息太多，丢掉这一条 user=%s msgid=%s", confID, user, shorten(m.MsgID, 64))
		c.sendNotice(reqID, to, busyText)
		return
	}
	// 不记正文：/addrss 带着 RSS 地址里的 passkey。群的会话 ID 要写：用户只能从这一行拿，填进「默认会话」
	log.Infof("企业微信智能机器人(%d): 收到消息 user=%s chattype=%s chatid=%s msgid=%s len=%d",
		confID, user, chatType, chatID, shorten(m.MsgID, 64), len(text))
}

// messageText 取出交给 ChatOps 的文字：text 是全文，voice 是企业微信转好的文字（可能是空串），mixed 是其中文字项
// 连起来（图片丢掉）。其余类型返回 false。
func messageText(m msgBody) (string, bool) {
	switch m.MsgType {
	case "text":
		if m.Text == nil {
			return "", false
		}
		return m.Text.Content, true
	case "voice":
		if m.Voice == nil {
			return "", true
		}
		return m.Voice.Content, true
	case "mixed":
		if m.Mixed == nil {
			return "", false
		}
		var parts []string
		for _, it := range m.Mixed.MsgItem {
			if it.MsgType == "text" && it.Text != nil {
				if t := strings.TrimSpace(it.Text.Content); t != "" {
					parts = append(parts, t)
				}
			}
		}
		if len(parts) == 0 {
			return "", false
		}
		return strings.Join(parts, "\n"), true
	default:
		return "", false
	}
}

// stripMention 去掉群消息开头的 @机器人。文档的示例是「@RobotA hello robot」：@ 加机器人的名字，后面跟空白
// （企业微信常用 U+2005）。只去掉开头的第一个 @ 词。
func stripMention(s string) string {
	t := strings.TrimLeftFunc(s, unicode.IsSpace)
	if !strings.HasPrefix(t, "@") {
		return s
	}
	i := strings.IndexFunc(t, unicode.IsSpace)
	if i < 0 {
		return ""
	}
	return t[i:]
}

const (
	unsupportedText = "pt-tools 暂时只处理文字与语音消息：请把命令或问题用文字或语音发过来。"
	voiceEmptyText  = "pt-tools 没有听清这条语音（转出来的文字是空的）：请再说一遍，或者用文字发过来。"
	welcomeText     = "pt-tools 已连接：发 /help 查看命令，也可以直接用文字或语音提问。"
	busyText        = "你发得太快了，pt-tools 还在处理前面的消息，这一条没有处理：请稍后重新发送。"
)

// denyText 是名单外的人发消息时的回复：管理员从这里拿到要填进名单的 UserID。
func denyText(user string) string {
	return "你不在这个 pt-tools 机器人的名单里，发来的消息没有处理。\n你的 UserID 是 " + user +
		"\n请 pt-tools 的管理员在通道设置里把它原样填进「管理员 UserID」或「允许的成员 UserID」（区分大小写）。"
}

// sendNotice 在后台用回复帧回一条提示（受生命周期 ctx 管，Close 时取消），不拖慢读协程。
func (c *Channel) sendNotice(reqID string, to target, text string) {
	c.spawn(func() {
		ctx, cancel := context.WithTimeout(c.lifetime(), noticeTimeout)
		defer cancel()
		err := c.Send(ctx, notify.Notification{Text: text, OriginalMessageID: reqID, Targets: map[string]string{"chat_id": to.chatID}})
		if err != nil && c.lifetime().Err() == nil {
			_, confID := c.config()
			c.logger().Warnf("企业微信智能机器人(%d): 发送提示失败: %v", confID, err)
		}
	})
}
