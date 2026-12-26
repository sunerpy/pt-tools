package app

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	"github.com/sunerpy/pt-tools/internal/crypto"
	_ "github.com/sunerpy/pt-tools/internal/notify/adapter/wecomaibot"
	_ "github.com/sunerpy/pt-tools/internal/notify/adapter/wecomapp"
	"github.com/sunerpy/pt-tools/models"
)

func TestWeComIdentityCannotChange(t *testing.T) {
	const appConfig = `{"corp_id":"ww1","agent_id":"002","secret":"k","admin_users":["admin"]}`
	const botConfig = `{"bot_id":"Ab","secret":"k","admin_users":["admin"]}`
	for _, tc := range []struct {
		name, typ, cfg, patch, as string
	}{
		{"企业变更", "wecom_app", appConfig, `{"corp_id":"ww2"}`, ""},
		{"应用变更", "wecom_app", appConfig, `{"agent_id":3}`, ""},
		{"机器人区分大小写", "wecom_aibot", botConfig, `{"bot_id":"ab"}`, ""},
		{"不允许改成其他类型", "wecom_aibot", botConfig, `{}`, "webhook"},
		{"不允许通过其他类型切回", "webhook", `{}`, appConfig, "wecom_app"},
		{"不允许互换", "wecom_app", appConfig, botConfig, "wecom_aibot"},
		{"空配置仍有旧绑定", "wecom_app", `{}`, appConfig, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			db := setupBindingChannelsDB(t)
			row := createConf(t, db, tc.typ, "原通道", tc.cfg)
			b := models.ChannelBinding{NotificationConfID: row.ID, ChannelType: tc.typ, ChannelUserID: "admin", Allowed: true, PtAdmin: true}
			require.NoError(t, db.Create(&b).Error)
			req := UpdateConfReq{Name: ptrString("新名称"), ConfigJSON: json.RawMessage(tc.patch)}
			if tc.as != "" {
				req.ChannelType = &tc.as
			}
			svc := NewNotificationService(db, nil, 0)
			err := svc.UpdateConf(context.Background(), row.ID, req)
			require.ErrorIs(t, err, ErrInvalidConf)
			assert.ErrorContains(t, err, "新建通道")
			var saved models.NotificationConf
			require.NoError(t, db.First(&saved, row.ID).Error)
			assert.Equal(t, row.ChannelType, saved.ChannelType)
			assert.Equal(t, row.ConfigJSON, saved.ConfigJSON)
			assert.Equal(t, row.Name, saved.Name)
			var binding models.ChannelBinding
			require.NoError(t, db.First(&binding, b.ID).Error)
			assert.True(t, binding.PtAdmin)
		})
	}
}

func TestWeComIdentityInitialSetupAndRotation(t *testing.T) {
	ctx := context.Background()
	for _, tc := range []struct{ typ, cfg, rotate, other string }{
		{"wecom_app", `{"corp_id":" ww1 ","agent_id":"002","secret":"k"}`, `{"corp_id":"ww1","agent_id":2,"secret":"changed"}`, `{"agent_id":5}`},
		{"wecom_aibot", `{"bot_id":" Bot1 ","secret":"k"}`, `{"bot_id":"Bot1","secret":"changed"}`, `{"bot_id":"Bot2"}`},
	} {
		t.Run(tc.typ, func(t *testing.T) {
			db := setupBindingChannelsDB(t)
			svc := NewNotificationService(db, nil, 0)
			newRow, err := svc.CreateConf(ctx, CreateConfReq{ChannelType: tc.typ, Name: "新建", ConfigJSON: json.RawMessage(tc.cfg), Enabled: true})
			require.NoError(t, err)
			empty := createConf(t, db, tc.typ, "尚未配置", `{}`)
			require.NoError(t, svc.UpdateConf(ctx, empty.ID, UpdateConfReq{ConfigJSON: json.RawMessage(tc.cfg)}))
			for _, id := range []uint{newRow.ID, empty.ID} {
				require.NoError(t, svc.UpdateConf(ctx, id, UpdateConfReq{ConfigJSON: json.RawMessage(tc.rotate)}))
				got, err := svc.GetConf(ctx, id)
				require.NoError(t, err)
				assert.JSONEq(t, tc.rotate, string(got.ConfigJSON))
				require.ErrorIs(t, svc.UpdateConf(ctx, id, UpdateConfReq{ConfigJSON: json.RawMessage(tc.other)}), ErrInvalidConf)
			}
		})
	}
}

func TestWeComIdentityStaleSetup(t *testing.T) {
	db := setupBindingChannelsDB(t)
	row := createConf(t, db, "wecom_aibot", "新通道", `{}`)
	winning, err := crypto.Encrypt([]byte(`{"bot_id":"A","secret":"k"}`))
	require.NoError(t, err)
	// 在读取空配置后、写入前，模拟另一请求先设好身份。
	require.NoError(t, db.Callback().Update().Before("gorm:update").Register("test:setup", func(tx *gorm.DB) {
		if tx.Statement.Table == "notification_conf" {
			_ = tx.AddError(tx.Session(&gorm.Session{NewDB: true}).Exec("UPDATE notification_conf SET config_json = ? WHERE id = ?", winning, row.ID).Error)
		}
	}))
	err = NewNotificationService(db, nil, 0).UpdateConf(context.Background(), row.ID, UpdateConfReq{ConfigJSON: json.RawMessage(`{"bot_id":"B","secret":"k"}`)})
	require.ErrorIs(t, err, ErrInvalidConf)
	var saved models.NotificationConf
	require.NoError(t, db.First(&saved, row.ID).Error)
	assert.Equal(t, winning, saved.ConfigJSON)
}
