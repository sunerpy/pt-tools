package cmd

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"

	ptinternal "github.com/sunerpy/pt-tools/internal"
)

type stubReseeder struct {
	res ptinternal.PushReseedResult
	err error
	st  ptinternal.PushReseedState
}

func (s stubReseeder) CheckPushReseed(context.Context, ptinternal.PushReseedQuery) (ptinternal.PushReseedResult, error) {
	return s.res, s.err
}

func (s stubReseeder) PushReseedState(context.Context, ptinternal.PushReseedKey) ptinternal.PushReseedState {
	return s.st
}

// 推送前辅种的钩子：新建了辅种任务时让转移后台马上跑一轮；没新建、出错时不唤醒；状态照转。
func TestPushReseederWakesTransfer(t *testing.T) {
	woke := 0
	wake := func() { woke++ }
	p := pushReseeder{svc: stubReseeder{res: ptinternal.PushReseedResult{Action: ptinternal.PushReseedQueued, Created: true}}, wake: wake}
	res, err := p.CheckPushReseed(context.Background(), ptinternal.PushReseedQuery{})
	assert.NoError(t, err)
	assert.True(t, res.Created)
	assert.Equal(t, 1, woke)

	p.svc = stubReseeder{res: ptinternal.PushReseedResult{Action: ptinternal.PushReseedQueued}}
	_, _ = p.CheckPushReseed(context.Background(), ptinternal.PushReseedQuery{})
	p.svc = stubReseeder{err: errors.New("x"), res: ptinternal.PushReseedResult{Created: true}}
	_, err = p.CheckPushReseed(context.Background(), ptinternal.PushReseedQuery{})
	assert.Error(t, err)
	assert.Equal(t, 1, woke, "没新建、出错时不唤醒")

	p.svc = stubReseeder{st: ptinternal.PushReseedState{Result: "active"}}
	assert.True(t, p.PushReseedState(context.Background(), ptinternal.PushReseedKey{}).Pending())
}
