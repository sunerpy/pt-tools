package app

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/sunerpy/pt-tools/internal/notify"
)

// preparingChannel 在保存前补一个 generated 字段：prevs 记下每次拿到的库里原有配置。
type preparingChannel struct {
	checkedChannel
	prevs *[]string
}

func (c *preparingChannel) PrepareConfig(prev, next []byte) ([]byte, error) {
	*c.prevs = append(*c.prevs, string(prev))
	var m map[string]any
	if err := json.Unmarshal(next, &m); err != nil {
		return next, nil
	}
	var old map[string]any
	_ = json.Unmarshal(prev, &old)
	if v, ok := old["generated"]; ok {
		m["generated"] = v
	} else {
		m["generated"] = "g1"
	}
	return json.Marshal(m)
}

// 适配器实现了 ConfigPreparer 时，新建与修改都先经它补全再检查、加密：请求里带来的 generated 不认，库里已有的保留。
func TestConfPreparerRunsBeforeCheck(t *testing.T) {
	setupTestKey(t)
	seen, prevs := &[]string{}, &[]string{}
	reg := notify.NewRegistry()
	reg.Register("prep", func() notify.Channel {
		return &preparingChannel{checkedChannel: checkedChannel{plainSeen: seen}, prevs: prevs}
	})
	svc := NewNotificationService(setupTestDB(t), &mockNotifyManager{}, 0).(*notificationService)
	svc.registry = reg
	ctx := context.Background()

	dto, err := svc.CreateConf(ctx, CreateConfReq{ChannelType: "prep", Name: "a", ConfigJSON: []byte(`{"key":"k","generated":"evil"}`), Enabled: true})
	require.NoError(t, err)
	_, plain := storedConfig(t, svc, dto.ID)
	assert.JSONEq(t, `{"key":"k","generated":"g1"}`, plain)
	assert.JSONEq(t, `{"key":"k","generated":"g1"}`, (*seen)[len(*seen)-1], "检查的是补全以后的配置")
	assert.Equal(t, "", (*prevs)[0], "新建时没有原有配置")

	require.NoError(t, svc.UpdateConf(ctx, dto.ID, UpdateConfReq{ConfigJSON: []byte(`{"key":"k2","generated":"evil2"}`)}))
	_, plain = storedConfig(t, svc, dto.ID)
	assert.JSONEq(t, `{"key":"k2","generated":"g1"}`, plain)
	assert.JSONEq(t, `{"key":"k","generated":"g1"}`, (*prevs)[1], "修改时拿到的是库里原有的明文")

	// 只改名称、不改配置：不经过补全
	require.NoError(t, svc.UpdateConf(ctx, dto.ID, UpdateConfReq{Name: ptrString("b")}))
	assert.Len(t, *prevs, 2)
}

func ptrString(s string) *string { return &s }
