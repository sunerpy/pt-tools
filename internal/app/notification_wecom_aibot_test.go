package app

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/sunerpy/pt-tools/internal/crypto"
	"github.com/sunerpy/pt-tools/models"
)

// 企业微信智能机器人：没有指定收件人的通知发到默认会话，没有时第一个管理员 UserID，再没有时第一个完成绑定的账号
// （单聊的会话 ID 就是 UserID）。都没有时说明原因。UserID 不转小写（加密的 userid 区分大小写）。
func TestPushSync_WeComAIBotRecipient(t *testing.T) {
	setupTestKey(t)
	cases := []struct {
		name, config, binding string
		want                  map[string]string
		wantFail              string
	}{
		{name: "默认会话", config: `{"bot_id":"aib1","secret":"s","default_chat_id":"wrkGROUP","admin_users":["admin"]}`, want: map[string]string{"chat_id": "wrkGROUP"}},
		{name: "没有默认会话时用第一个管理员", config: `{"bot_id":"aib1","secret":"s","admin_users":[" Admin ","b"]}`, want: map[string]string{"chat_id": "Admin"}},
		{name: "没有管理员时用绑定的账号", config: `{"bot_id":"aib1","secret":"s","allowed_users":["c"]}`, binding: "Bound", want: map[string]string{"chat_id": "Bound"}},
		{name: "没有收件人", config: `{"bot_id":"aib1","secret":"s","allowed_users":["c"]}`, wantFail: "企业微信智能机器人通道无可用收件人"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			db := setupTestDB(t)
			require.NoError(t, db.AutoMigrate(&models.ChannelBinding{}))
			cipher, err := crypto.Encrypt([]byte(tc.config))
			require.NoError(t, err)
			row := models.NotificationConf{ChannelType: "wecom_aibot", Name: "智能机器人", ConfigJSON: cipher, Enabled: true}
			require.NoError(t, db.Create(&row).Error)
			if tc.binding != "" {
				require.NoError(t, db.Create(&models.ChannelBinding{
					NotificationConfID: row.ID, ChannelType: "wecom_aibot", ChannelUserID: tc.binding, PtAdmin: true, Allowed: true,
				}).Error)
			}
			mgr := &mockNotifyManager{}
			svc := NewNotificationService(db, mgr, time.Second)
			err = svc.PushSync(context.Background(), Notification{Title: "每日战报", Text: "今日上传 1 GB", SourceConfID: row.ID})
			if tc.wantFail != "" {
				require.Error(t, err)
				assert.Contains(t, err.Error(), tc.wantFail)
				return
			}
			require.NoError(t, err)
			require.Len(t, mgr.sent, 1)
			assert.Equal(t, tc.want, mgr.sent[0].Targets)
		})
	}
}

// 绑定页：企业微信智能机器人是能收命令的通道，名单按原样（不转小写），通知发给谁照 defaultRecipient。
func TestListChannels_WeComAIBot(t *testing.T) {
	db := setupBindingChannelsDB(t)
	withChat := createConf(t, db, "wecom_aibot", "智能机器人", `{"bot_id":"aib1","secret":"s","default_chat_id":"wrkGROUP","admin_users":["ZhangSan"],"allowed_users":["bob"]}`)
	adminOnly := createConf(t, db, "wecom_aibot", "智能机器人2", `{"bot_id":"aib2","secret":"s","admin_users":["ZhangSan"]}`)
	none := createConf(t, db, "wecom_aibot", "智能机器人3", `{"bot_id":"aib3","secret":"s"}`)

	views, err := NewBindingService(db, "admin").ListChannels(context.Background())
	require.NoError(t, err)
	require.Len(t, views, 3)
	byID := map[uint]ChannelBindingView{}
	for _, v := range views {
		byID[v.ConfID] = v
	}
	v := byID[withChat.ID]
	assert.Equal(t, "wecom_aibot", v.ChannelType)
	assert.Equal(t, "wrkGROUP", v.NotifyTarget)
	assert.Equal(t, NotifyViaDefaultChat, v.NotifyVia)
	require.Len(t, v.Users, 2)
	assert.Equal(t, "ZhangSan", v.Users[0].UserID, "不转小写")
	assert.Equal(t, []string{RoleAdmin}, v.Users[0].Roles)
	assert.Equal(t, "ZhangSan", byID[adminOnly.ID].NotifyTarget)
	assert.Equal(t, NotifyViaAdmin, byID[adminOnly.ID].NotifyVia)
	assert.Contains(t, byID[none.ID].NotifyError, "企业微信智能机器人通道无可用收件人")

	svc := NewBindingService(db, "admin")
	got, err := svc.BindDirect(context.Background(), withChat.ID, "ZhangSan")
	require.NoError(t, err)
	assert.Equal(t, "wecom_aibot", got.ChannelType)
	_, err = svc.BindDirect(context.Background(), withChat.ID, "zhangsan")
	require.ErrorIs(t, err, ErrBindNotInWhitelist, "区分大小写")
}
