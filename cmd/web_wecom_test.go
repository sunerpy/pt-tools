package cmd

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/sunerpy/pt-tools/internal/app"
	"github.com/sunerpy/pt-tools/internal/chatops"
	"github.com/sunerpy/pt-tools/internal/crypto"
	"github.com/sunerpy/pt-tools/internal/notify"
	"github.com/sunerpy/pt-tools/internal/notify/adapter/wecomapp"
	"github.com/sunerpy/pt-tools/models"
)

// 企业微信自建应用「重新生成回调地址」：经通知设置的保存接口换上新的随机段，热重载以后旧地址马上回 404，新地址接上。
func TestWeComAppRegenerateCallback_OldURLGoneAfterReload(t *testing.T) {
	db := newReloadDB(t)
	bs := &chatopsBootstrap{
		registry: notify.DefaultRegistry(),
		manager:  newLiveNotifyManager(nil),
		channels: map[uint]notify.Channel{},
		chain:    chatops.NewMessageChain(chatops.DefaultRegistry(), nil, nil, nil, nil, nil, nil),
	}
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		_ = bs.Shutdown(ctx)
	})
	svc := app.NewNotificationService(db, bs.manager, time.Second)
	ctx := context.Background()
	cfg := `{"corp_id":"ww0123456789abcdef","agent_id":1000002,"secret":"s","receive_enabled":true,"token":"QDG6eK",` +
		`"encoding_aes_key":"jWmYm7qr5nMoAUwZRjGtBxmz3KA1tkAj3ykkR6q2B2C","admin_users":["zhangsan"]}`
	dto, err := svc.CreateConf(ctx, app.CreateConfReq{ChannelType: wecomapp.ChannelType, Name: "企业微信", ConfigJSON: []byte(cfg), Enabled: true})
	require.NoError(t, err)

	storedKey := func() string {
		t.Helper()
		var row models.NotificationConf
		require.NoError(t, db.First(&row, dto.ID).Error)
		plain, err := crypto.Decrypt(row.ConfigJSON)
		require.NoError(t, err)
		var m map[string]any
		require.NoError(t, json.Unmarshal(plain, &m))
		_, flagged := m[wecomapp.RegenerateCallback]
		assert.False(t, flagged, "重新生成的标记不存进配置")
		key, _ := m["callback_key"].(string)
		require.Regexp(t, `^[A-Za-z0-9_-]{43}$`, key)
		return key
	}
	status := func(key string) int {
		w := httptest.NewRecorder()
		wecomapp.ServeCallback(w, httptest.NewRequest(http.MethodGet, wecomapp.CallbackPrefix+key, nil), key, "192.0.2.10")
		return w.Code
	}

	require.NoError(t, reloadChatOpsChannels(ctx, db, bs, nil))
	oldKey := storedKey()
	// 随机段对上了才查参数：没带签名参数回 403；随机段不对回 404
	require.Equal(t, http.StatusForbidden, status(oldKey))

	require.NoError(t, svc.UpdateConf(ctx, dto.ID, app.UpdateConfReq{
		ConfigJSON: []byte(`{"` + wecomapp.RegenerateCallback + `":true,"callback_key":"Forged-callback-key_0123456789abcdefghijklm"}`),
	}))
	newKey := storedKey()
	require.NotEqual(t, oldKey, newKey)
	require.NotEqual(t, "Forged-callback-key_0123456789abcdefghijklm", newKey, "随机段只由 pt-tools 生成")

	require.NoError(t, reloadChatOpsChannels(ctx, db, bs, nil))
	assert.Equal(t, http.StatusNotFound, status(oldKey), "旧地址马上失效")
	assert.Equal(t, http.StatusForbidden, status(newKey), "新地址接上")
}
