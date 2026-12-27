package wecomaibot

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestPrivateSetupHelp(t *testing.T) {
	isolate(t)
	f := newFakeWeCom(t, false)
	ch, rec, fc := startChannel(t, f, 7, baseConfig(""))
	logs := captureLogs(ch)
	require.NoError(t, fc.send(textCallback("first", "m1", "MemberAbC", "", "/help")))
	got := f.waitFrame(t)
	content, _ := streamContent(t, got)
	assert.Regexp(t, "核对码[^0-9]*[0-9]{6}", content)
	assert.Contains(t, content, "MemberAbC")
	assert.Contains(t, content, "管理员")
	assert.Contains(t, content, "5 分钟")
	rec.none(t, 50*time.Millisecond)
	assert.NotContains(t, allLogs(logs), content)
}

// 只有实际收到私聊核对码的账号可以由网页选取，且密钥、用户和票据各在自己的边界内。
func TestSetupChannelIsolationAndConfirmation(t *testing.T) {
	isolate(t)
	f := newFakeWeCom(t, false)
	cfg := []byte(baseConfig(""))
	ch, rec, fc := startChannel(t, f, 7, string(cfg))
	logs := captureLogs(ch)
	require.NoError(t, fc.send(textCallback("hello", "first", "AbC", "", "hi")))
	f.waitFrame(t)
	require.NoError(t, fc.send(textCallback("req1", "m1", "AbC", "", " /help ")))
	frame := f.waitFrame(t)
	text, _ := streamContent(t, frame)
	waitFor(t, func() bool { return len(SetupCandidates(7, cfg)) == 1 }, "核对码送达")
	member := SetupCandidates(7, cfg)[0]
	require.Len(t, member.Ticket, 32)
	assert.Contains(t, text, member.Code)
	assert.NotContains(t, text, member.Ticket)
	require.NoError(t, fc.send(textCallback("req2", "m2", "Zyx", "", "/help")))
	f.waitFrame(t)
	waitFor(t, func() bool { return len(SetupCandidates(7, cfg)) == 2 }, "两个不同的私聊")
	candidates := SetupCandidates(7, cfg)
	assert.NotEqual(t, candidates[1].Code, member.Code)
	assert.Equal(t, member, candidates[0])
	data, err := json.Marshal(candidates)
	require.NoError(t, err)
	assert.NotContains(t, string(data), "AbC")
	assert.NotContains(t, allLogs(logs), member.Ticket)
	assert.NotContains(t, allLogs(logs), member.Code)
	assert.Empty(t, SetupCandidates(8, cfg))
	wrongSecret := []byte(strings.Replace(string(cfg), testSecret, "other", 1))
	assert.Empty(t, SetupCandidates(7, wrongSecret))
	assert.Empty(t, SetupCandidates(7, []byte(baseConfig(admins))))
	_, ok := TakeSetupUser(8, cfg, member.Ticket)
	assert.False(t, ok)
	_, ok = TakeSetupUser(7, wrongSecret, member.Ticket)
	assert.False(t, ok)
	_, ok = TakeSetupUser(7, cfg, member.Code)
	assert.False(t, ok)
	user, ok := TakeSetupUser(7, cfg, member.Ticket)
	assert.True(t, ok)
	assert.Equal(t, "AbC", user)
	assert.Empty(t, SetupCandidates(7, cfg))
	for _, item := range candidates {
		_, ok = TakeSetupUser(7, cfg, item.Ticket)
		assert.False(t, ok)
	}
	assert.Empty(t, ch.cfg.AdminUsers)
	rec.none(t, 50*time.Millisecond)
}

func TestSetupOnlyPrivateHelp(t *testing.T) {
	isolate(t)
	f := newFakeWeCom(t, false)
	cfg := baseConfig("")
	_, rec, fc := startChannel(t, f, 7, cfg)
	require.NoError(t, fc.send(textCallback("r-g", "m-g", "Other", "room", "/help")))
	for i, kind := range []string{"text", "stale", "foreign", "mixed", "unknown", "compat"} {
		key := fmt.Sprint(i)
		msg := textCallback("r"+key, "m"+key, "Sender"+key, "", "/help")
		body := msg["body"].(map[string]any)
		switch kind {
		case "text":
			body["text"] = map[string]string{"content": "/help other"}
		case "stale":
			body["create_time"] = time.Now().Add(-7 * time.Minute).Unix()
		case "foreign":
			body["aibotid"] = "another"
		case "mixed":
			body["msgtype"] = "mixed"
		case "unknown":
			body["chattype"] = "other"
		case "compat":
			body["compat_info"] = map[string]string{"source": "assistant"}
		}
		require.NoError(t, fc.send(msg))
		if kind != "foreign" && kind != "compat" {
			text, _ := streamContent(t, f.waitFrame(t))
			assert.NotContains(t, text, "核对码")
		}
	}
	rec.none(t, 60*time.Millisecond)
	assert.Empty(t, SetupCandidates(7, []byte(cfg)))
}

func TestSetupBookLifetime(t *testing.T) {
	var b setupBook
	now := time.Now()
	first, ok := b.reserve("alice", now)
	require.True(t, ok)
	assert.Empty(t, b.list(now))
	_, ok = b.take(first.Ticket, now)
	assert.False(t, ok, "送达前不能选")
	b.finish(first.Ticket, false)
	assert.Empty(t, b.list(now))
	next, ok := b.reserve("alice", now)
	require.True(t, ok)
	b.finish(next.Ticket, true)
	_, ok = b.reserve("alice", now)
	assert.False(t, ok)
	again, ok := b.reserve("alice", now.Add(setupResend))
	assert.True(t, ok)
	assert.Equal(t, next, again)
	assert.Equal(t, now.Add(5*time.Minute), next.ExpiresAt)
	_, ok = b.take(next.Ticket, next.ExpiresAt)
	assert.False(t, ok)
	assert.Empty(t, b.list(next.ExpiresAt))
	for i := range maxSetupCandidates {
		item, fresh := b.reserve(strconv.Itoa(i), now)
		require.True(t, fresh)
		b.finish(item.Ticket, true)
	}
	full, ok := b.reserve("overflow", now)
	assert.False(t, ok)
	assert.Empty(t, full.Ticket)
	require.Len(t, b.list(now), maxSetupCandidates)
	assert.Empty(t, b.list(now.Add(setupTTL)))
}
