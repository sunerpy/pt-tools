package internal

import (
	"context"
	"sync"
)

// globalRemovalMutex 串行化「自动删除或暂停种子」与「网页给种子加、去保留标签」。
var globalRemovalMutex sync.Mutex

// RemovalMutex 返回删除锁。自动删种、做种竞争度、刷流删种、免费结束时的删除持锁后重新读下载器里的种子，按最新的标签复查保护才执行；
// 网页的「保留 / 取消保留」持锁加、去标签。所以保留先完成时，之后的删除一定看得到标签；删除先完成时，保留会发现种子已经不在。
// 建辅种任务（IYUU 辅种与推送前辅种）持锁确认原种子还在才建，自动删种在锁里重读进行中的辅种任务：任务先建成时自动删种不删它的原种子，
// 自动删种先删时不会再给它建任务。
// 与 PushMutex 不嵌套持有（持着一把时不去拿另一把），锁里只做「重新读 → 复查 → 执行」这一段。
func RemovalMutex() *sync.Mutex { return &globalRemovalMutex }

// LockRemoval 拿删除锁，等的时候看 ctx：ctx 先结束时不拿锁，返回它的错误（等着的那一下之后拿到锁会马上放掉）。
// 拿到时返回放锁的函数。给有时限的调用方用（推送前辅种的检查有总时限，等不到就照常推送）。
func LockRemoval(ctx context.Context) (func(), error) {
	if globalRemovalMutex.TryLock() {
		return globalRemovalMutex.Unlock, nil
	}
	got := make(chan struct{})
	go func() {
		globalRemovalMutex.Lock()
		close(got)
	}()
	if hook := beforeRemovalWait; hook != nil {
		hook()
	}
	select {
	case <-got:
		return globalRemovalMutex.Unlock, nil
	case <-ctx.Done():
		hook := afterAbandonedLock
		go func() {
			<-got
			globalRemovalMutex.Unlock()
			if hook != nil {
				hook()
			}
		}()
		return nil, ctx.Err()
	}
}

// 测试钩子：beforeRemovalWait 在 LockRemoval 开始等锁（没能直接拿到）时调用；afterAbandonedLock 在放弃以后，
// 等着的那一下拿到锁、马上放掉之后调用（放弃时就读出来，之后改它不影响这一次）。
var beforeRemovalWait, afterAbandonedLock func()
