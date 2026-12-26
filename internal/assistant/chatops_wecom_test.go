package assistant

import (
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/sunerpy/pt-tools/internal/chatops"
)

func weComMessage(kind, id, text string) chatops.InboundAssistantMessage {
	in := inbound(text, true)
	in.Src.ChannelType, in.Msg.ChannelType = "wecom_aibot", "wecom_aibot"
	in.Src.MessageType, in.Msg.MessageType = kind, kind
	in.Src.ChatID, in.Msg.ChatID = id, id
	return in
}

func TestWeComAssistantPendingStaysInOriginalChat(t *testing.T) {
	for _, tc := range []struct{ kind, id, otherID, text string }{
		{"private", "u-1", "group1", "好的"},
		{"private", "u-1", "u-1", "取消"},
		{"group", "group1", "group2", "确认"},
	} {
		t.Run(tc.kind+"-"+tc.text, func(t *testing.T) {
			e, h, rp := chatopsEnv(t)
			e.svc.confirmUnit = time.Minute
			e.llm.push(call("c1", "pause_torrent", `{"downloader_id":1,"task_id":"abc"}`),
				reply{text: "其他聊天的回复"}, reply{text: "原聊天已处理"})
			ctx := t.Context()
			original := weComMessage(tc.kind, tc.id, "暂停 abc")
			a := h.actor(original.Msg, original.Src)
			_, result := h.Handle(ctx, original)
			require.Equal(t, "success", result)
			rp.waitFor(t, "需要你确认")
			before, ok, err := e.svc.PendingConfirmation(ctx, a)
			require.NoError(t, err)
			require.True(t, ok)

			// 同一成员在另一群的消息既不能确认，也不能取消这里的操作。
			h.Handle(ctx, weComMessage("group", tc.otherID, tc.text))
			after, ok, err := e.svc.PendingConfirmation(ctx, a)
			require.NoError(t, err)
			require.True(t, ok, "原聊天的操作仍应等待确认")
			require.Equal(t, before.ID, after.ID)
			rp.waitFor(t, "其他聊天的回复")
			require.Empty(t, e.backend.writes())

			original.Msg.Text = "确认"
			original.Src.PtAdmin = false
			_, result = h.Handle(ctx, original)
			require.Equal(t, "denied:not_admin", result)
			require.Empty(t, e.backend.writes())
			original.Src.PtAdmin = true
			_, result = h.Handle(ctx, original)
			require.Equal(t, "success", result)
			rp.waitFor(t, "原聊天已处理")
			require.Len(t, e.backend.writes(), 1)
		})
	}
}

func TestWeComAssistantHistoryAndNewChat(t *testing.T) {
	e, h, rp := chatopsEnv(t)
	ctx := t.Context()
	old := e.conversation(chatopsAdmin) // 旧版只有绑定编号，无法区分聊天来源。
	direct := weComMessage("private", "u-1", "单聊内容")
	group := weComMessage("group", "room-A", "群聊内容")
	dm, room := h.actor(direct.Msg, direct.Src), h.actor(group.Msg, group.Src)
	latest := func(a Actor) uint {
		t.Helper()
		conv, ok, err := e.svc.LatestConversation(ctx, a)
		require.NoError(t, err)
		require.True(t, ok)
		return conv.ID
	}
	send := func(in chatops.InboundAssistantMessage, answer string) {
		t.Helper()
		e.llm.push(reply{text: answer})
		_, result := h.Handle(ctx, in)
		require.Equal(t, "success", result)
		rp.waitFor(t, answer)
		id := latest(h.actor(in.Msg, in.Src))
		require.Eventually(t, func() bool { return !e.svc.isRunning(id) }, 5*time.Second, 10*time.Millisecond)
	}
	send(direct, "单聊回答")
	send(group, "群聊回答")
	privateID, groupID := latest(dm), latest(room)
	assert.NotEqual(t, old, privateID)
	assert.NotEqual(t, old, groupID)
	assert.NotEqual(t, privateID, groupID)
	assert.NotContains(t, e.llm.requests()[1].Raw, "单聊内容")

	require.NoError(t, h.NewChat(ctx, group.Src))
	assert.NotEqual(t, groupID, latest(room))
	assert.Equal(t, privateID, latest(dm))
	direct.Msg.Text = "继续"
	send(direct, "继续回答")
	assert.Contains(t, e.llm.requests()[2].Raw, "单聊内容")
	assert.NotContains(t, e.llm.requests()[2].Raw, "群聊内容")
}

func TestWeComAssistantOwner(t *testing.T) {
	src := weComMessage("group", strings.Repeat("g", 128), "问候").Src
	src.BindingID = ^uint(0)
	owner := chatopsOwner(src)
	require.True(t, Actor{Owner: owner}.valid())
	assert.NotContains(t, owner, src.ChatID)
	assert.Equal(t, owner, chatopsOwner(src))
	for _, change := range []func(*chatops.Source){
		func(s *chatops.Source) { s.BindingID-- },
		func(s *chatops.Source) { s.ChannelConfID++ },
		func(s *chatops.Source) { s.ChannelUserID = "U-1" },
		func(s *chatops.Source) { s.ChatID = strings.ToUpper(s.ChatID) },
		func(s *chatops.Source) { s.MessageType = "private" },
	} {
		other := src
		change(&other)
		assert.NotEqual(t, owner, chatopsOwner(other))
	}
	src.ChatID = ""
	assert.False(t, Actor{Owner: chatopsOwner(src)}.valid(), "不能退回可能混用的旧会话")
	for _, channel := range []string{"wecom_app", "telegram", "qq_onebot", "feishu_app"} {
		assert.Equal(t, "chatops:3", chatopsOwner(chatops.Source{ChannelType: channel, BindingID: 3}))
	}
}
