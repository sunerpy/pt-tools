package internal

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

// LockTorrentPlacement 拿的是推送用的同一把锁：pushTorrent 按「站点|哈希」（算不出哈希时「站点|id:编号」）拿着时，删除要等它放开。
func TestLockTorrentPlacement_SharesPushLocks(t *testing.T) {
	for _, pushKey := range []string{"hdsky|abc", "hdsky|id:42"} {
		t.Run(pushKey, func(t *testing.T) {
			unlockPush := placementLocks.lock(pushKey)
			got := make(chan struct{})
			released := make(chan struct{})
			go func() {
				unlock := LockTorrentPlacement("hdsky", " ABC ", "42")
				close(got)
				unlock()
				close(released)
			}()
			select {
			case <-got:
				t.Fatal("推送还拿着锁时不该拿到")
			case <-time.After(50 * time.Millisecond):
			}
			unlockPush()
			select {
			case <-got:
			case <-time.After(5 * time.Second):
				t.Fatal("推送放锁以后应该拿到")
			}
			<-released
		})
	}

	// 没给哈希与编号时什么都不锁；用完的键清掉。只看这个测试用的键：同包并行的推送测试会同时拿着别的键
	LockTorrentPlacement("hdsky", "", "")()
	placementLocks.mu.Lock()
	defer placementLocks.mu.Unlock()
	for _, k := range []string{"hdsky|abc", "hdsky|id:42", "hdsky|", "hdsky|id:"} {
		_, held := placementLocks.locks[k]
		assert.False(t, held, k)
	}
}
