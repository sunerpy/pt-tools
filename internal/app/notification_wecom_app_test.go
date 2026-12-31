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

// 企业微信自建应用：通道填了默认的成员、部门或标签时交给通道自己发（不补 chat_id，免得部门和标签被丢掉）；
// 没填时第一个管理员 UserID，再没有时第一个完成绑定的账号。
func TestPushSync_WeComAppRecipient(t *testing.T) {
	setupTestKey(t)
	cases := []struct {
		name, config, binding string
		want                  map[string]string
		wantFail              string
	}{
		{name: "默认成员", config: `{"corp_id":"ww1","agent_id":1,"secret":"s","to_user":"zhangsan","admin_users":["admin"]}`, want: nil},
		{name: "只有默认部门", config: `{"corp_id":"ww1","agent_id":1,"secret":"s","to_party":"2","admin_users":["admin"]}`, want: nil},
		{name: "没有默认收件人时用第一个管理员", config: `{"corp_id":"ww1","agent_id":1,"secret":"s","admin_users":["Admin","b"]}`, want: map[string]string{"chat_id": "admin"}},
		{name: "没有管理员时用绑定的账号", config: `{"corp_id":"ww1","agent_id":1,"secret":"s","allowed_users":["c"]}`, binding: "bound", want: map[string]string{"chat_id": "bound"}},
		{name: "没有收件人", config: `{"corp_id":"ww1","agent_id":1,"secret":"s","allowed_users":["c"]}`, wantFail: "企业微信自建应用通道无可用收件人"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			db := setupTestDB(t)
			require.NoError(t, db.AutoMigrate(&models.ChannelBinding{}))
			cipher, err := crypto.Encrypt([]byte(tc.config))
			require.NoError(t, err)
			row := models.NotificationConf{ChannelType: "wecom_app", Name: "企业微信", ConfigJSON: cipher, Enabled: true}
			require.NoError(t, db.Create(&row).Error)
			if tc.binding != "" {
				require.NoError(t, db.Create(&models.ChannelBinding{
					NotificationConfID: row.ID, ChannelType: "wecom_app", ChannelUserID: tc.binding, PtAdmin: true, Allowed: true,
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

// 绑定页：企业微信自建应用是能收命令的通道，名单是 UserID（不分大小写，统一小写），通知发给谁照 defaultRecipient。
func TestListChannels_WeComApp(t *testing.T) {
	db := setupBindingChannelsDB(t)
	withUser := createConf(t, db, "wecom_app", "企业微信", `{"corp_id":"ww1","agent_id":1,"secret":"s","to_user":"ZhangSan|lisi","admin_users":["Admin"],"allowed_users":["bob"]}`)
	partyOnly := createConf(t, db, "wecom_app", "企业微信2", `{"corp_id":"ww1","agent_id":2,"secret":"s","to_party":"3","admin_users":["admin"]}`)
	adminOnly := createConf(t, db, "wecom_app", "企业微信3", `{"corp_id":"ww1","agent_id":3,"secret":"s","admin_users":["admin2"]}`)
	none := createConf(t, db, "wecom_app", "企业微信4", `{"corp_id":"ww1","agent_id":4,"secret":"s"}`)
	createConf(t, db, "wecom_webhook", "群机器人", `{"webhook_key":"k"}`)

	views, err := NewBindingService(db, "admin").ListChannels(context.Background())
	require.NoError(t, err)
	require.Len(t, views, 4, "群机器人只出站，不列")
	byID := map[uint]ChannelBindingView{}
	for _, v := range views {
		byID[v.ConfID] = v
	}
	v := byID[withUser.ID]
	assert.Equal(t, "wecom_app", v.ChannelType)
	assert.Equal(t, "ZhangSan|lisi", v.NotifyTarget)
	assert.Equal(t, NotifyViaDefaultChat, v.NotifyVia)
	require.Len(t, v.Users, 2)
	assert.Equal(t, "admin", v.Users[0].UserID)
	assert.Equal(t, []string{RoleAdmin}, v.Users[0].Roles)
	assert.Equal(t, "部门 3", byID[partyOnly.ID].NotifyTarget)
	assert.Equal(t, NotifyViaDefaultChat, byID[partyOnly.ID].NotifyVia)
	assert.Equal(t, "admin2", byID[adminOnly.ID].NotifyTarget)
	assert.Equal(t, NotifyViaAdmin, byID[adminOnly.ID].NotifyVia)
	assert.Contains(t, byID[none.ID].NotifyError, "企业微信自建应用通道无可用收件人")

	svc := NewBindingService(db, "admin")
	got, err := svc.BindDirect(context.Background(), withUser.ID, "admin")
	require.NoError(t, err)
	assert.Equal(t, "wecom_app", got.ChannelType)
	_, err = svc.BindDirect(context.Background(), withUser.ID, "stranger")
	require.ErrorIs(t, err, ErrBindNotInWhitelist)
}
