package internal

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// freeNow 报告删除锁现在没人拿着（试拿一下，拿到了马上放掉）。
func freeNow() bool {
	if globalRemovalMutex.TryLock() {
		globalRemovalMutex.Unlock()
		return true
	}
	return false
}

// LockRemoval：没人拿着时直接拿到；别人拿着时等，ctx 先结束就不拿、返回 ctx 的错误，之后别人放锁时锁不会留在半路
// （等着的那一下拿到以后马上放掉）。
func TestLockRemoval(t *testing.T) {
	unlock, err := LockRemoval(context.Background())
	require.NoError(t, err)
	assert.False(t, freeNow())
	unlock()
	assert.True(t, freeNow())

	globalRemovalMutex.Lock()
	released := make(chan struct{})
	afterAbandonedLock = func() { close(released) }
	t.Cleanup(func() { afterAbandonedLock = nil })
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	_, err = LockRemoval(ctx)
	assert.ErrorIs(t, err, context.DeadlineExceeded)
	globalRemovalMutex.Unlock()
	select {
	case <-released:
	case <-time.After(5 * time.Second):
		t.Fatal("放弃以后，等着的那一下拿到锁没有放掉")
	}
	assert.True(t, freeNow(), "放弃以后锁不会留在半路")
	afterAbandonedLock = nil

	// 等的时候别人放了锁：拿到（确认已经在等了才放锁，走的是等锁这一支）
	globalRemovalMutex.Lock()
	waiting := make(chan struct{})
	beforeRemovalWait = func() { close(waiting) }
	t.Cleanup(func() { beforeRemovalWait = nil })
	got := make(chan func(), 1)
	go func() {
		u, lerr := LockRemoval(context.Background())
		if lerr == nil {
			got <- u
		}
	}()
	select {
	case <-waiting:
	case <-time.After(5 * time.Second):
		t.Fatal("没有开始等锁")
	}
	globalRemovalMutex.Unlock()
	select {
	case u := <-got:
		assert.False(t, freeNow(), "拿到的锁还拿着")
		u()
	case <-time.After(5 * time.Second):
		t.Fatal("等到锁放了也没拿到")
	}
	assert.True(t, freeNow(), "放锁的函数真的放了锁")
}
