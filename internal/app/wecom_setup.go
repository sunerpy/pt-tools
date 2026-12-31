package app

import (
	"context"
	"encoding/json"
	"errors"

	"gorm.io/gorm"

	"github.com/sunerpy/pt-tools/internal/crypto"
	"github.com/sunerpy/pt-tools/models"
)

// WeComSetupState 仅供登录后的机器人设置页使用。凭证只交给长连接适配器核实通道身份。
type WeComSetupState struct {
	HasAdmin     bool            `json:"has_admin"`
	HasRecipient bool            `json:"has_recipient"`
	RuntimeState string          `json:"runtime_state,omitempty"`
	Enabled      bool            `json:"-"`
	ConfigJSON   json.RawMessage `json:"-"`
	encrypted    string
}

// WeComSetup 只读取指定通道，不枚举其他机器人的配置、会话或绑定。
func (s *notificationService) WeComSetup(ctx context.Context, id uint) (WeComSetupState, error) {
	var out WeComSetupState
	var row models.NotificationConf
	err := s.db.WithContext(ctx).Where("id = ? AND channel_type = ?", id, "wecom_aibot").First(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return out, ErrConfNotFound
	}
	if err != nil {
		return out, err
	}
	plain, err := crypto.Decrypt(row.ConfigJSON)
	if err != nil {
		return out, err
	}
	var cfg map[string]json.RawMessage
	if err = json.Unmarshal(plain, &cfg); err != nil {
		return out, err
	}
	lists, err := parseWeComAIBotLists(cfg)
	if err != nil {
		return out, err
	}
	out.HasAdmin = len(lists.admins) > 0
	out.HasRecipient = out.HasAdmin || lists.defaultChat != ""
	if !out.HasRecipient {
		user, err := firstBindingUser(ctx, s.db, id)
		if err != nil {
			return out, err
		}
		out.HasRecipient = user != ""
	}
	out.RuntimeState = s.confRuntimeState(row.Enabled, id)
	out.Enabled = row.Enabled
	out.encrypted = row.ConfigJSON
	out.ConfigJSON = plain
	return out, nil
}

// AdminUpdate 只补第一个管理员。保留默认收件人、其他成员和凭证，不产生 ChatOps 绑定。
func (v WeComSetupState) AdminUpdate(user string) (UpdateConfReq, error) {
	if user == "" || !v.Enabled || v.HasAdmin || v.encrypted == "" {
		return UpdateConfReq{}, ErrInvalidConf
	}
	raw, err := json.Marshal(map[string][]string{"admin_users": {user}})
	if err != nil {
		return UpdateConfReq{}, err
	}
	return UpdateConfReq{ConfigJSON: raw, setupSnapshot: v.encrypted}, nil
}
