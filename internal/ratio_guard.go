package internal

import (
	"errors"

	"github.com/sunerpy/pt-tools/internal/guard"
)

// 分享率保护（internal/guard）在推送这一层的约定：被拦下的推送回 PushStatusBlockedByGuard，Message 是 GuardBlockedMessage。
// internal 依赖 guard，guard 不依赖 internal（删除锁等由 cmd 经 guard.Config 注入）。

// GuardBlockedMessage 是新增下载被分享率保护拦下时的统一文字：写明站点与恢复方式（「全局设置 → 分享率保护」）。
func GuardBlockedMessage(site string) string { return guard.BlockedMessage(site) }

// IsGuardBlocked 报告错误是不是分享率保护拦下的（guard.Hold、guard.HoldStart 返回的 *guard.BlockedError）。
func IsGuardBlocked(err error) bool { return errors.Is(err, guard.ErrBlocked) }

// GuardBlockedResult 是推送被分享率保护拦下时的结果：Success 为假，状态 PushStatusBlockedByGuard，消息写明站点与恢复方式。
func GuardBlockedResult(site, torrentHash string) *PushTorrentResult {
	return &PushTorrentResult{TorrentHash: torrentHash, Status: PushStatusBlockedByGuard, Message: GuardBlockedMessage(site)}
}
