package app

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"gorm.io/gorm"

	"github.com/sunerpy/pt-tools/models"
)

func weComChannel(typ string) bool {
	return typ == "wecom_app" || typ == "wecom_aibot"
}

// 与接收消息时的身份一致。AgentId 支持数字与数字字符串，Bot ID 区分大小写。
type weComIdentity struct {
	id    string
	agent int64
}

func readWeComIdentity(typ string, raw []byte) (weComIdentity, error) {
	var cfg struct {
		CorpID  string          `json:"corp_id"`
		AgentID json.RawMessage `json:"agent_id"`
		BotID   string          `json:"bot_id"`
	}
	if len(raw) == 0 {
		return weComIdentity{}, nil
	}
	if err := json.Unmarshal(raw, &cfg); err != nil {
		return weComIdentity{}, fmt.Errorf("%w: 无法识别企业微信通道身份，请新建通道并重新绑定", ErrInvalidConf)
	}
	if typ == "wecom_aibot" {
		return weComIdentity{id: strings.TrimSpace(cfg.BotID)}, nil
	}
	out := weComIdentity{id: strings.TrimSpace(cfg.CorpID)}
	value := string(cfg.AgentID)
	var text string
	if json.Unmarshal(cfg.AgentID, &text) == nil {
		value = strings.TrimSpace(text)
	}
	if value != "" {
		n, err := strconv.ParseInt(value, 10, 32)
		if err != nil || n < 0 {
			return weComIdentity{}, fmt.Errorf("%w: 无法识别企业微信 AgentId，请新建通道并重新绑定", ErrInvalidConf)
		}
		out.agent = n
	}
	return out, nil
}

// 绑定、待确认操作和出站任务都引用通道编号。企业微信身份一旦配置，换企业、应用或机器人必须使用新的通道编号。
// 对尚未填完的旧配置只允许补齐空项，并在同一条 UPDATE 中确认没有遗留绑定、配置也未被另一个请求改过。
func guardWeComIdentity(q *gorm.DB, row models.NotificationConf, prev, next []byte) (*gorm.DB, error) {
	old, err := readWeComIdentity(row.ChannelType, prev)
	if err != nil {
		return nil, err
	}
	current, err := readWeComIdentity(row.ChannelType, next)
	if err != nil {
		return nil, err
	}
	if (old.id != "" && old.id != current.id) || (old.agent != 0 && old.agent != current.agent) {
		return nil, fmt.Errorf("%w: 企业 ID、AgentId 或 Bot ID 不能更换，请新建通道并重新绑定", ErrInvalidConf)
	}
	q = q.Where("channel_type = ? AND COALESCE(config_json, '') = ?", row.ChannelType, row.ConfigJSON)
	if old != current {
		q = q.Where("NOT EXISTS (SELECT 1 FROM channel_binding WHERE notification_conf_id = ?)", row.ID)
	}
	return q, nil
}

// 只比较实际保存的接收配置。更改出站收件人或名称不应中断回调。
func weComCallbackChanged(prev, next []byte) bool {
	var a, b struct {
		Receive     bool   `json:"receive_enabled"`
		Key         string `json:"callback_key"`
		Token       string `json:"token"`
		EncodingKey string `json:"encoding_aes_key"`
	}
	return json.Unmarshal(prev, &a) != nil || json.Unmarshal(next, &b) != nil || a != b
}
