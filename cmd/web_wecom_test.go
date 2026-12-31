package cmd

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	"github.com/sunerpy/pt-tools/internal/app"
	"github.com/sunerpy/pt-tools/internal/chatops"
	"github.com/sunerpy/pt-tools/internal/crypto"
	"github.com/sunerpy/pt-tools/internal/notify"
	"github.com/sunerpy/pt-tools/internal/notify/adapter/wecomapp"
	"github.com/sunerpy/pt-tools/models"
)

const weComCallbackConfig = `{"corp_id":"ww0123456789abcdef","agent_id":1000002,"secret":"s","receive_enabled":true,"token":"QDG6eK",` +
	`"encoding_aes_key":"jWmYm7qr5nMoAUwZRjGtBxmz3KA1tkAj3ykkR6q2B2C","admin_users":["zhangsan"]}`

// 企业微信自建应用「重新生成回调地址」：经通知设置的保存接口换上新的随机段，保存时撤下旧地址，热重载后新地址接上。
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
	dto, err := svc.CreateConf(ctx, app.CreateConfReq{ChannelType: wecomapp.ChannelType, Name: "企业微信", ConfigJSON: []byte(weComCallbackConfig), Enabled: true})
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

	require.NoError(t, reloadChatOpsChannels(ctx, db, bs, nil))
	oldKey := storedKey()
	// 随机段对上了才查参数：没带签名参数回 403；随机段不对回 404
	require.Equal(t, http.StatusForbidden, callbackHTTPStatus(oldKey))
	// 保存失败、普通编辑、请求里自行指定地址都不能撤下原入口。
	require.ErrorIs(t, svc.UpdateConf(ctx, dto.ID, app.UpdateConfReq{ConfigJSON: []byte(`{"agent_id":12345,"regenerate_callback":true}`)}), app.ErrInvalidConf)
	assert.Equal(t, http.StatusForbidden, callbackHTTPStatus(oldKey))
	require.NoError(t, svc.UpdateConf(ctx, dto.ID, app.UpdateConfReq{ConfigJSON: []byte(`{"to_user":"user1","callback_key":"unused"}`)}))
	assert.Equal(t, http.StatusForbidden, callbackHTTPStatus(oldKey))

	require.NoError(t, svc.UpdateConf(ctx, dto.ID, app.UpdateConfReq{
		ConfigJSON: []byte(`{"` + wecomapp.RegenerateCallback + `":true,"callback_key":"Forged-callback-key_0123456789abcdefghijklm"}`),
	}))
	assert.Equal(t, http.StatusNotFound, callbackHTTPStatus(oldKey), "保存成功时旧地址就应失效，不能等热重载")
	newKey := storedKey()
	require.NotEqual(t, oldKey, newKey)
	require.NotEqual(t, "Forged-callback-key_0123456789abcdefghijklm", newKey, "随机段只由 pt-tools 生成")

	require.NoError(t, reloadChatOpsChannels(ctx, db, bs, nil))
	assert.Equal(t, http.StatusNotFound, callbackHTTPStatus(oldKey), "旧地址马上失效")
	assert.Equal(t, http.StatusForbidden, callbackHTTPStatus(newKey), "新地址接上")

	require.NoError(t, svc.UpdateConf(ctx, dto.ID, app.UpdateConfReq{ConfigJSON: []byte(`{"receive_enabled":false}`)}))
	assert.Equal(t, http.StatusNotFound, callbackHTTPStatus(newKey), "关闭接收立即撤下")
	require.NoError(t, svc.UpdateConf(ctx, dto.ID, app.UpdateConfReq{ConfigJSON: []byte(`{"receive_enabled":true}`)}))
	require.NoError(t, reloadChatOpsChannels(ctx, db, bs, nil))
	require.Equal(t, http.StatusForbidden, callbackHTTPStatus(newKey), "恢复接收时地址不变")
	off, on := false, true
	require.NoError(t, svc.UpdateConf(ctx, dto.ID, app.UpdateConfReq{Enabled: &off}))
	assert.Equal(t, http.StatusNotFound, callbackHTTPStatus(newKey), "停用立即撤下")
	require.NoError(t, svc.UpdateConf(ctx, dto.ID, app.UpdateConfReq{Enabled: &on}))
	require.NoError(t, reloadChatOpsChannels(ctx, db, bs, nil))
	require.Equal(t, http.StatusForbidden, callbackHTTPStatus(newKey))
	require.NoError(t, svc.DeleteConf(ctx, dto.ID))
	assert.Equal(t, http.StatusNotFound, callbackHTTPStatus(newKey), "删除立即撤下")
}

// 密集重载时，刚登记就能收到交接消息。这里让 OnInbound 同步交给真实 MessageChain，
// 确认它的第一条回复不会被发到旧实例。
type immediateInboundChannel struct {
	stubNotifyChannel
	id         uint
	processErr error
}

func (c *immediateInboundChannel) OnInbound(h notify.InboundHandler) {
	c.processErr = h(context.Background(), notify.InboundMessage{
		SourceConfID: c.id, ChannelType: wecomapp.ChannelType, ChannelUserID: "queued", ChatID: "queued", Text: "/status",
	})
}

func TestChannelReloadPublishesBeforeFirstInbound(t *testing.T) {
	db := newReloadDB(t)
	require.NoError(t, db.AutoMigrate(&models.ChannelBinding{}))
	row := models.NotificationConf{ChannelType: wecomapp.ChannelType, Name: "本机测试", Enabled: true}
	require.NoError(t, db.Create(&row).Error)
	old := &closeRecordingChannel{}
	channels := map[uint]notify.Channel{row.ID: old}
	live := newLiveNotifyManager(channels)
	chain := chatops.NewMessageChain(chatops.DefaultRegistry(), &dbBindingLookup{db: db}, nil, nil, nil, nil, live)
	next := &immediateInboundChannel{id: row.ID}
	reg := notify.NewRegistry()
	reg.Register(wecomapp.ChannelType, func() notify.Channel { return next })
	bs := &chatopsBootstrap{registry: reg, manager: live, channels: channels, chain: chain}
	t.Cleanup(func() { require.NoError(t, bs.Shutdown(context.Background())) })
	require.NoError(t, reloadChatOpsChannels(t.Context(), db, bs, nil))
	require.NoError(t, next.processErr)
	assert.Equal(t, 1, old.closeCalls)
	assert.Empty(t, old.recorded)
	require.Len(t, next.recorded, 1)
	assert.Contains(t, next.recorded[0].Text, "/bind")
}

// 多轮重跑不共享来源限流桶。这里直接调用 httptest 的接收入口，不发 HTTP 请求。
var weComTestClient atomic.Uint32

func callbackHTTPStatus(key string) int {
	w := httptest.NewRecorder()
	wecomapp.ServeCallback(w, httptest.NewRequest(http.MethodGet, wecomapp.CallbackPrefix+key, nil), key, fmt.Sprintf("192.0.2.%d", weComTestClient.Add(1)%254+1))
	return w.Code
}

// 在读到旧配置、正在建新实例的时间点，通知服务保存了新地址。
type rotatingWeComApp struct {
	*wecomapp.Channel
	onInit func(string)
}

func (c *rotatingWeComApp) Init(ctx context.Context, conf *models.NotificationConf) error {
	if err := c.Channel.Init(ctx, conf); err != nil {
		return err
	}
	c.onInit(conf.ConfigJSON)
	return nil
}

func TestWeComAppRotateDuringInitDoesNotRestoreOldURL(t *testing.T) {
	ctx := t.Context()
	db := newReloadDB(t)
	live := newLiveNotifyManager(nil)
	svc := app.NewNotificationService(db, live, time.Second)
	dto, err := svc.CreateConf(ctx, app.CreateConfReq{ChannelType: wecomapp.ChannelType, Name: "并发重载", ConfigJSON: []byte(weComCallbackConfig), Enabled: true})
	require.NoError(t, err)
	reg := notify.NewRegistry()
	var keys []string
	reg.Register(wecomapp.ChannelType, func() notify.Channel {
		return &rotatingWeComApp{Channel: wecomapp.New(), onInit: func(raw string) {
			var cfg struct {
				Key string `json:"callback_key"`
			}
			require.NoError(t, json.Unmarshal([]byte(raw), &cfg))
			require.NotEmpty(t, cfg.Key)
			keys = append(keys, cfg.Key)
			if len(keys) == 1 {
				require.NoError(t, svc.UpdateConf(ctx, dto.ID, app.UpdateConfReq{ConfigJSON: []byte(`{"regenerate_callback":true}`)}))
			}
		}}
	})
	bs := &chatopsBootstrap{registry: reg, manager: live, chain: chatops.NewMessageChain(chatops.DefaultRegistry(), nil, nil, nil, nil, nil, live)}
	t.Cleanup(func() { require.NoError(t, bs.Shutdown(context.Background())) })
	require.NoError(t, reloadChatOpsChannels(ctx, db, bs, nil))
	require.Len(t, keys, 1)
	assert.Equal(t, http.StatusNotFound, callbackHTTPStatus(keys[0]), "不能再登记热重载期间已经失效的旧回调")
	require.NoError(t, reloadChatOpsChannels(ctx, db, bs, nil))
	require.Len(t, keys, 2)
	assert.NotEqual(t, keys[0], keys[1])
	assert.Equal(t, http.StatusNotFound, callbackHTTPStatus(keys[0]))
	assert.Equal(t, http.StatusForbidden, callbackHTTPStatus(keys[1]))
}

// 配置核对短暂读失败时重试。若仍无法确认，禁止接收并向界面报异常。
func TestWeComAppCallbackSnapshotReadError(t *testing.T) {
	for _, fails := range []int{1, 10} {
		db := newReloadDB(t)
		ctx := t.Context()
		m := newLiveNotifyManager(nil)
		svc := app.NewNotificationService(db, m, time.Second)
		dto, err := svc.CreateConf(ctx, app.CreateConfReq{ChannelType: wecomapp.ChannelType, Name: "回调重试", Enabled: true, ConfigJSON: []byte(weComCallbackConfig)})
		require.NoError(t, err)
		queries := 0
		require.NoError(t, db.Callback().Query().Before("gorm:query").Register("test:read_config", func(q *gorm.DB) {
			if len(q.Statement.Selects) == 1 && q.Statement.Selects[0] == "config_json" {
				queries++
				if queries <= fails {
					_ = q.AddError(errors.New("test configuration busy"))
				}
			}
		}))
		b := &chatopsBootstrap{registry: notify.DefaultRegistry(), manager: m, chain: chatops.NewMessageChain(chatops.DefaultRegistry(), nil, nil, nil, nil, nil, m)}
		require.NoError(t, reloadChatOpsChannels(ctx, db, b, nil))
		assert.Equal(t, 2, queries, "仅在读失败时再查一次")
		if fails == 1 {
			assert.Equal(t, app.ChannelStateRunning, m.ChannelState(dto.ID))
		} else {
			assert.Equal(t, app.ChannelStateError, m.ChannelState(dto.ID))
		}
		require.NoError(t, b.Shutdown(context.Background()))
	}
}
