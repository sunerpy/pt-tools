package commands

import (
	"context"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/sunerpy/pt-tools/internal/chatops"
	"github.com/sunerpy/pt-tools/internal/notify"
)

func confirmationChain(t *testing.T) (*chatops.MessageChain, *mockTorrentService, *addrssBindingLookup) {
	t.Helper()
	sessions := chatops.NewSessionStore()
	t.Cleanup(sessions.Stop)
	svc := &mockTorrentService{}
	setupServices(t, &Services{Torrent: svc, Sessions: sessions})
	bindings := &addrssBindingLookup{ok: true, info: chatops.BindingInfo{ID: 1, ConfID: 7, Allowed: true, PtAdmin: true}}
	return chatops.NewMessageChain(chatops.DefaultRegistry(), bindings, nil, addrssAuditRecorder{}, addrssAllowAllRateLimiter{}, sessions, &addrssReplyRecorder{}), svc, bindings
}

func confirmMessage(kind, chat, text string) notify.InboundMessage {
	return notify.InboundMessage{SourceConfID: 7, ChannelType: "wecom_aibot", ChannelUserID: "alice", ChatID: chat, MessageType: kind, Text: text}
}

func TestWeComSessionIsolation(t *testing.T) {
	for _, other := range []notify.InboundMessage{
		confirmMessage("group", "team", "YES"),
		confirmMessage("group", "team", "no"),
		confirmMessage("group", "alice", "YES"),
	} {
		t.Run(other.ChatID+"-"+other.Text, func(t *testing.T) {
			chain, svc, _ := confirmationChain(t)
			require.NoError(t, chain.Process(t.Context(), confirmMessage("private", "alice", "/delete one --with-data")))
			require.NoError(t, chain.Process(t.Context(), other))
			require.Empty(t, svc.deleteCalls, "另一个会话不能代为确认")
			require.NoError(t, chain.Process(t.Context(), confirmMessage("private", "alice", "YES")))
			require.Equal(t, []deleteCall{{id: "one", removeData: true}}, svc.deleteCalls, "另一个会话的消息不能取消原确认")
		})
	}
}

func TestWeComSessionsInTwoGroups(t *testing.T) {
	chain, svc, _ := confirmationChain(t)
	for _, msg := range []notify.InboundMessage{
		confirmMessage("group", "A", "/delete one"),
		confirmMessage("group", "B", "/delete two"),
		confirmMessage("group", "B", "YES"),
		confirmMessage("group", "A", "YES"),
	} {
		require.NoError(t, chain.Process(t.Context(), msg))
	}
	assert.Equal(t, []deleteCall{{id: "two"}, {id: "one"}}, svc.deleteCalls)
}

func TestWeComSessionCannotSurviveBindingChange(t *testing.T) {
	for _, change := range []string{"重新绑定", "不再是管理员"} {
		t.Run(change, func(t *testing.T) {
			chain, svc, b := confirmationChain(t)
			require.NoError(t, chain.Process(t.Context(), confirmMessage("private", "alice", "/delete one")))
			if change == "重新绑定" {
				b.info.ID++
			} else {
				b.info.PtAdmin = false
			}
			require.NoError(t, chain.Process(t.Context(), confirmMessage("private", "alice", "YES")))
			assert.Empty(t, svc.deleteCalls)
		})
	}
}

func TestWeComSessionConcurrentConfirmation(t *testing.T) {
	chain, svc, _ := confirmationChain(t)
	ctx := context.Background()
	require.NoError(t, chain.Process(ctx, confirmMessage("group", "A", "/delete one")))
	start := make(chan struct{})
	var wg sync.WaitGroup
	for range 32 {
		wg.Go(func() {
			<-start
			assert.NoError(t, chain.Process(ctx, confirmMessage("group", "A", "YES")))
		})
	}
	close(start)
	wg.Wait()
	assert.Equal(t, []deleteCall{{id: "one"}}, svc.deleteCalls)
}
