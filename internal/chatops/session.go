package chatops

import (
	"context"
	"sync"
	"time"
)

const (
	defaultSessionTTL    = 5 * time.Minute
	sessionCleanupPeriod = 10 * time.Second
)

type SessionState struct {
	Step      string
	Data      string
	Handler   CommandHandler
	AdminOnly bool
	ExpiresAt time.Time
}

// 一次确认只属于发起它的绑定和聊天。群号和成员号可能相同，不能用分隔符拼接这些外部 ID。
type sessionAddress struct {
	channel, userID, messageType, chatID string
	confID, bindingID                    uint
}

func (src Source) sessionAddress() sessionAddress {
	return sessionAddress{
		channel: src.ChannelType, confID: src.ChannelConfID, userID: src.ChannelUserID,
		messageType: src.MessageType, chatID: src.ChatID, bindingID: src.BindingID,
	}
}

type SessionStore struct {
	mu       sync.RWMutex
	sessions map[sessionAddress]SessionState
	cancel   context.CancelFunc
	done     chan struct{}
	stopOnce sync.Once
}

func NewSessionStore() *SessionStore {
	ctx, cancel := context.WithCancel(context.Background())
	store := &SessionStore{
		sessions: make(map[sessionAddress]SessionState),
		cancel:   cancel,
		done:     make(chan struct{}),
	}
	go store.cleanupLoop(ctx)
	return store
}

func (s *SessionStore) Pending(channel string, confID uint, userID string) (SessionState, bool) {
	return s.lookup(sessionKey(channel, confID, userID), false)
}

func (s *SessionStore) PendingFor(src Source) (SessionState, bool) {
	return s.lookup(src.sessionAddress(), false)
}

// Take 在同一把锁下匹配并取走这一步，避免两条回复重复确认或清除下一步。
func (s *SessionStore) Take(src Source) (SessionState, bool) {
	return s.lookup(src.sessionAddress(), true)
}

func (s *SessionStore) lookup(key sessionAddress, take bool) (SessionState, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	state, ok := s.sessions[key]
	if !ok {
		return SessionState{}, false
	}
	expired := !state.ExpiresAt.IsZero() && !state.ExpiresAt.After(time.Now())
	if expired || take {
		delete(s.sessions, key)
	}
	if expired {
		return SessionState{}, false
	}
	return state, true
}

func (s *SessionStore) Set(channel string, confID uint, userID string, state SessionState, ttl time.Duration) {
	s.SetFor(Source{ChannelType: channel, ChannelConfID: confID, ChannelUserID: userID}, state, ttl)
}

func (s *SessionStore) SetFor(src Source, state SessionState, ttl time.Duration) {
	if ttl <= 0 {
		ttl = defaultSessionTTL
	}
	state.ExpiresAt = time.Now().Add(ttl)

	s.mu.Lock()
	s.sessions[src.sessionAddress()] = state
	s.mu.Unlock()
}

func (s *SessionStore) Clear(channel string, confID uint, userID string) {
	s.mu.Lock()
	delete(s.sessions, sessionKey(channel, confID, userID))
	s.mu.Unlock()
}

func (s *SessionStore) Stop() {
	s.stopOnce.Do(func() {
		s.cancel()
		<-s.done
	})
}

func (s *SessionStore) cleanupLoop(ctx context.Context) {
	defer close(s.done)
	ticker := time.NewTicker(sessionCleanupPeriod)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case now := <-ticker.C:
			s.cleanupExpired(now)
		}
	}
}

func (s *SessionStore) cleanupExpired(now time.Time) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for key, state := range s.sessions {
		if !state.ExpiresAt.IsZero() && !state.ExpiresAt.After(now) {
			delete(s.sessions, key)
		}
	}
}

func sessionKey(channel string, confID uint, userID string) sessionAddress {
	return sessionAddress{channel: channel, confID: confID, userID: userID}
}
