package wecomaibot

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"math/big"
	"slices"
	"sync"
	"time"

	"github.com/sunerpy/pt-tools/internal/notify"
)

// SetupCandidate 是网页登录者可以核对的一次私聊。Code 只用来对照，不是授权凭据。
// Ticket 只交给网页登录者，不能通过它读到私聊者的 UserID。
type SetupCandidate struct {
	Code      string    `json:"code"`
	Ticket    string    `json:"ticket"`
	ExpiresAt time.Time `json:"expires_at"`
}

const (
	setupTTL           = 5 * time.Minute
	maxSetupCandidates = 16
	setupResend        = 30 * time.Second
)

type setupEntry struct {
	SetupCandidate
	userID    string
	sentAt    time.Time
	delivered bool
}

// 私聊候选只保留在当前通道实例中。停用、换凭证、重载后不能拿旧票据设置管理员。
type setupBook struct {
	mu      sync.Mutex
	entries []setupEntry
}

func (b *setupBook) prune(now time.Time) {
	b.entries = slices.DeleteFunc(b.entries, func(e setupEntry) bool { return !now.Before(e.ExpiresAt) })
}

// reserve 给同一个人的重复 /help 回同一个码。每个通道内同时有效的码不重复。
func (b *setupBook) reserve(user string, now time.Time) (SetupCandidate, bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.prune(now)
	for i, e := range b.entries {
		if e.userID == user {
			if now.Sub(e.sentAt) < setupResend {
				return e.SetupCandidate, false
			}
			b.entries[i].sentAt = now
			return e.SetupCandidate, true
		}
	}
	if len(b.entries) >= maxSetupCandidates {
		return SetupCandidate{}, false
	}

	var token [16]byte
	_, _ = rand.Read(token[:])
	// 短码只用于比较两端显示的数字。
	n, err := rand.Int(rand.Reader, big.NewInt(1_000_000))
	if err != nil {
		return SetupCandidate{}, false
	}
	code := int(n.Int64())
	for {
		text := fmt.Sprintf("%06d", code)
		if !slices.ContainsFunc(b.entries, func(e setupEntry) bool { return e.Code == text }) {
			candidate := SetupCandidate{Code: text, Ticket: hex.EncodeToString(token[:]), ExpiresAt: now.Add(setupTTL)}
			b.entries = append(b.entries, setupEntry{SetupCandidate: candidate, userID: user, sentAt: now})
			return candidate, true
		}
		code = (code + 1) % 1_000_000
	}
}

// 企业微信确认收到回复后，网页才出现核对码。发送失败时允许立即重试。
func (b *setupBook) finish(ticket string, delivered bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	for i, e := range b.entries {
		if e.Ticket == ticket {
			if delivered {
				b.entries[i].delivered = true
			} else if !e.delivered {
				b.entries = slices.Delete(b.entries, i, i+1)
			}
			return
		}
	}
}

func (b *setupBook) list(now time.Time) []SetupCandidate {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.prune(now)
	out := make([]SetupCandidate, 0, len(b.entries))
	for _, e := range b.entries {
		if e.delivered {
			out = append(out, e.SetupCandidate)
		}
	}
	return out
}

func (b *setupBook) take(ticket string, now time.Time) (string, bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.prune(now)
	for _, e := range b.entries {
		if e.delivered && e.Ticket == ticket {
			// 首次设置只允许选一个人，并发提交其他候选同样不能再用。
			b.entries = nil
			return e.userID, true
		}
	}
	return "", false
}

func setupChannel(id uint, raw []byte) *Channel {
	cfg, err := parseConfig(string(raw))
	if err != nil || len(cfg.AdminUsers) > 0 {
		return nil
	}
	c, _ := bots.live(cfg.BotID, id)
	if c == nil {
		return nil
	}
	live, _ := c.config()
	if live == nil || live.Secret != cfg.Secret || len(live.AdminUsers) > 0 {
		return nil
	}
	return c
}

// SetupCandidates 只提供当前配置对应的在线通道收到的核对码。
func SetupCandidates(id uint, raw []byte) []SetupCandidate {
	if c := setupChannel(id, raw); c != nil {
		return c.setup.list(c.now())
	}
	return []SetupCandidate{}
}

// TakeSetupUser 仅供已通过网页登录鉴权的设置接口使用。不能从请求正文指定收件人。
func TakeSetupUser(id uint, raw []byte, ticket string) (string, bool) {
	if c := setupChannel(id, raw); c != nil {
		return c.setup.take(ticket, c.now())
	}
	return "", false
}

// sendSetupNotice 沿用名单外的私聊提示，不执行命令、不绑定、不修改配置。
func (c *Channel) sendSetupNotice(reqID, user string, now time.Time) {
	candidate, send := c.setup.reserve(user, now)
	if !send {
		// 同一个人短时间内重复发 /help 时不再回复。候选已满仍可手动填写 UserID。
		if candidate.Ticket == "" {
			cfg, _ := c.config()
			if cfg != nil && denyNotices.allow(cfg.BotID+"\x00"+user) {
				c.sendNotice(reqID, target{chatID: user}, denyText(user))
			}
		}
		return
	}
	c.spawn(func() {
		ctx, cancel := context.WithTimeout(c.lifetime(), noticeTimeout)
		defer cancel()
		text := "你的核对码是 " + candidate.Code + "，从首次生成起 5 分钟内有效。请勿转发。\n请在 pt-tools 通道详情核对相同的码，再点「设为管理员」。\n手动设置时，你的 UserID 是 " + user + "。"
		err := c.Send(ctx, notify.Notification{Text: text, OriginalMessageID: reqID, Targets: map[string]string{"chat_id": user}})
		c.setup.finish(candidate.Ticket, err == nil)
		if err != nil && c.lifetime().Err() == nil {
			_, id := c.config()
			c.logger().Warnf("企业微信智能机器人(%d): 发送核对码失败，请稍后重新私聊 /help", id)
		}
	})
}
