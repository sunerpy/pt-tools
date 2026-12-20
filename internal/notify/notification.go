package notify

import "context"

type Button struct {
	Text         string `json:"text"`
	CallbackData string `json:"callback_data,omitempty"`
	URL          string `json:"url,omitempty"`
}

type Notification struct {
	// Event 是这条通知对应的事件（消息模板与 Webhook 请求体用）；没有时照内置的标题与正文发。
	Event             *Event            `json:"event,omitempty"`
	Title             string            `json:"title"`
	Text              string            `json:"text"`
	Image             string            `json:"image,omitempty"`
	Link              string            `json:"link,omitempty"`
	ChannelType       string            `json:"channel_type,omitempty"`
	SourceConfID      uint              `json:"source_conf_id,omitempty"`
	UserID            string            `json:"user_id,omitempty"`
	Targets           map[string]string `json:"targets,omitempty"`
	Buttons           [][]Button        `json:"buttons,omitempty"`
	DisableWebPreview bool              `json:"disable_web_preview,omitempty"`
	// OriginalMessageID 是 ChatOps 回复对应的入站消息的 InboundMessage.MessageID；业务通知没有
	OriginalMessageID string `json:"original_message_id,omitempty"`
}

type InboundHandler func(ctx context.Context, msg InboundMessage) error

type InboundMessage struct {
	ChannelType   string `json:"channel_type"`
	SourceConfID  uint   `json:"source_conf_id"`
	ChannelUserID string `json:"channel_user_id"`
	Username      string `json:"username"`
	ChatID        string `json:"chat_id"`
	MessageType   string `json:"message_type,omitempty"` // "private" | "group" — used by reply routing
	Text          string `json:"text"`
	IsCallback    bool   `json:"is_callback"`
	CallbackData  string `json:"callback_data"`
	// MessageID 是平台给这条消息的回复凭据：ChatOps 的回复经 Notification.OriginalMessageID 原样带回收到它的通道。
	// 企业微信智能机器人放的是消息回调的 req_id（回复帧要用它）；其余通道不填。
	MessageID string `json:"message_id,omitempty"`
}
