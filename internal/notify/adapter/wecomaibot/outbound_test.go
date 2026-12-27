package wecomaibot

import (
	"context"
	"encoding/json"
	"strconv"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/sunerpy/pt-tools/internal/notify"
	"github.com/sunerpy/pt-tools/models"
)

// 主动推送只能发给给机器人发过消息的会话：没发过时不发、写明原因；发过以后照常推送（markdown，单聊 chat_type 1）。
func TestPushOnlyToKnownChats(t *testing.T) {
	isolate(t)
	f := newFakeWeCom(t, false)
	ch, rec, fc := startChannel(t, f, 7, baseConfig(admins))

	n := notify.Notification{Title: "签到", Text: "完成", Link: "https://example.com/a", Targets: map[string]string{"chat_id": "zhangsan"}}
	err := ch.Send(context.Background(), n)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "还没有给机器人发过消息")
	assert.Contains(t, err.Error(), "/help")
	assert.Contains(t, err.Error(), "@")
	assert.NotContains(t, err.Error(), "zhangsan", "排查提示不回显成员账号")
	f.noFrame(t, 50*time.Millisecond)

	require.ErrorIs(t, ch.Send(context.Background(), notify.Notification{Text: "没有收件人"}), errNoTarget)

	require.NoError(t, fc.send(textCallback("R1", "M1", "zhangsan", "", "/help")))
	rec.wait(t)
	require.NoError(t, ch.Send(context.Background(), n))
	g := f.waitFrame(t)
	assert.Equal(t, cmdSendMsg, g.Cmd)
	assert.True(t, strings.HasPrefix(g.ReqID, cmdSendMsg+"_"))
	assert.Equal(t, "zhangsan", g.Body["chatid"])
	assert.EqualValues(t, chatTypeSingle, g.Body["chat_type"])
	assert.Equal(t, "markdown", g.Body["msgtype"])
	assert.Equal(t, "**签到**\n完成\n[查看详情](https://example.com/a)", markdownContent(g))

	// 指定成员（UserID）与默认会话一样要发过消息
	require.NoError(t, ch.Send(context.Background(), notify.Notification{Text: "给张三", UserID: "zhangsan"}))
	assert.Equal(t, "zhangsan", f.waitFrame(t).Body["chatid"])
	err = ch.Send(context.Background(), notify.Notification{Text: "给李四", UserID: "lisi"})
	require.Error(t, err)
}

// 默认会话：通知没有收件人时推送到它。
func TestPushDefaultChat(t *testing.T) {
	isolate(t)
	f := newFakeWeCom(t, false)
	ch, rec, fc := startChannel(t, f, 7, baseConfig(admins+`,"default_chat_id":"wrkGROUP"`))
	require.NoError(t, fc.send(textCallback("R1", "M1", "zhangsan", "wrkGROUP", "@bot /help")))
	rec.wait(t)
	require.NoError(t, ch.Send(context.Background(), notify.Notification{Text: "每日战报"}))
	g := f.waitFrame(t)
	assert.Equal(t, "wrkGROUP", g.Body["chatid"])
	assert.EqualValues(t, chatTypeGroup, g.Body["chat_type"])
}

// 推送被企业微信拒绝：错误里有 errcode 与 errmsg，没有 Secret。
func TestPushRejected(t *testing.T) {
	isolate(t)
	f := newFakeWeCom(t, false)
	f.set(func(f *fakeWeCom) {
		f.ack = func(gotFrame) (int, string) { return 45009, "api freq out of limit " + testSecret }
	})
	ch, rec, fc := startChannel(t, f, 7, baseConfig(admins))
	require.NoError(t, fc.send(textCallback("R1", "M1", "zhangsan", "", "/help")))
	rec.wait(t)
	err := ch.Send(context.Background(), notify.Notification{Text: "x", UserID: "zhangsan"})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "errcode=45009")
	assert.NotContains(t, err.Error(), testSecret)
}

// 超过 20480 字节的内容按字节分几段推送，每段不超过上限、不切坏 UTF-8。
func TestPushSplitsLongContent(t *testing.T) {
	isolate(t)
	f := newFakeWeCom(t, false)
	ch, rec, fc := startChannel(t, f, 7, baseConfig(admins))
	require.NoError(t, fc.send(textCallback("R1", "M1", "zhangsan", "", "/help")))
	rec.wait(t)
	text := strings.Repeat("种子标题一行\n", 3000) // 约 57 KB
	require.NoError(t, ch.Send(context.Background(), notify.Notification{Text: text, UserID: "zhangsan"}))
	var total int
	for i := 0; i < 3; i++ {
		c := markdownContent(f.waitFrame(t))
		assert.LessOrEqual(t, len(c), maxContentBytes)
		assert.True(t, utf8.ValidString(c))
		total += strings.Count(c, "种子标题一行")
	}
	assert.Equal(t, 3000, total)
	f.noFrame(t, 50*time.Millisecond)
}

// 每个会话限速：桶里的配额用完以后等配额，等不到就失败（不会超过企业微信的每分钟 30 条）。
func TestPushRateLimit(t *testing.T) {
	isolate(t)
	f := newFakeWeCom(t, false)
	ch, rec, fc := startChannel(t, f, 7, baseConfig(admins))
	require.NoError(t, fc.send(textCallback("R1", "M1", "zhangsan", "", "/help")))
	rec.wait(t)
	for i := 0; i < sendBurst; i++ {
		require.NoError(t, ch.Send(context.Background(), notify.Notification{Text: "x", UserID: "zhangsan"}))
		f.waitFrame(t)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()
	err := ch.Send(ctx, notify.Notification{Text: "x", UserID: "zhangsan"})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "发送配额")
}

// 保存前的检查与 outbox 的回退只 Init 不 OnInbound：不连第二条，发消息借进程里已经连上的那一条。
func TestSendBorrowsLiveLink(t *testing.T) {
	isolate(t)
	f := newFakeWeCom(t, false)
	_, rec, fc := startChannel(t, f, 7, baseConfig(admins))
	require.NoError(t, fc.send(textCallback("R1", "M1", "zhangsan", "", "/help")))
	rec.wait(t)

	spare := New()
	spare.wsURL = f.url()
	require.NoError(t, spare.Init(context.Background(), &models.NotificationConf{ID: 7, ChannelType: ChannelType, ConfigJSON: baseConfig(admins)}))
	defer func() { _ = spare.Close(context.Background()) }()
	require.NoError(t, spare.Send(context.Background(), notify.Notification{Text: "重试", UserID: "zhangsan"}))
	assert.Equal(t, "重试", markdownContent(f.waitFrame(t)))
	assert.EqualValues(t, 1, f.subscribes.Load(), "没有多连一条")

	// 凭据不同的不借
	other := New()
	require.NoError(t, other.Init(context.Background(), &models.NotificationConf{
		ID: 8, ChannelType: ChannelType,
		ConfigJSON: `{"bot_id":"` + testBotID + `","secret":"another-secret"}`,
	}))
	err := other.Send(context.Background(), notify.Notification{Text: "x", UserID: "zhangsan"})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "长连接没有连上")
	assert.Contains(t, err.Error(), "已连接")
}

func TestDisconnectedSendHints(t *testing.T) {
	isolate(t)
	ch := New()
	cfg := &Config{BotID: testBotID}
	ch.setLastErr("连接企业微信失败")
	ch.setState(stateFailed)
	_, err := ch.linkFor(cfg)
	require.ErrorContains(t, err, "连接企业微信失败")
	assert.ErrorContains(t, err, "已连接")

	ch.conflict.Store(true)
	ch.setLastErr("同一个机器人已被通道 #2 使用")
	_, err = ch.linkFor(cfg)
	require.ErrorContains(t, err, "#2")
	assert.ErrorContains(t, err, "停用重复的通道")

	ch.conflict.Store(false)
	ch.setState(stateKicked)
	ch.setLastErr(errKicked.Error() + "。pt-tools 不自动重连，确认别处停用后重新保存")
	_, err = ch.linkFor(cfg)
	require.ErrorContains(t, err, "不自动重连")
	assert.NotContains(t, err.Error(), "请等")
}

// 会话名单存进 ChatStore：重启（进程级状态清空）以后照样认得，不用再发一次消息。
func TestChatsPersisted(t *testing.T) {
	isolate(t)
	store := &memStore{}
	SetChatStore(store)
	f := newFakeWeCom(t, false)
	ch, rec, fc := startChannel(t, f, 7, baseConfig(admins))
	require.NoError(t, fc.send(textCallback("R1", "M1", "zhangsan", "", "/help")))
	rec.wait(t)
	waitFor(t, func() bool { return store.saves.Load() == 1 }, "写库")
	require.NoError(t, fc.send(textCallback("R2", "M2", "zhangsan", "", "/help")))
	rec.wait(t)
	time.Sleep(50 * time.Millisecond)
	assert.EqualValues(t, 1, store.saves.Load(), "同一个会话不重复写库")

	raw, _ := store.LoadChats(chatsKey(testBotID))
	var file chatFile
	require.NoError(t, json.Unmarshal([]byte(raw), &file))
	require.Len(t, file.Chats, 1)
	assert.Equal(t, "zhangsan", file.Chats[0].ID)
	assert.False(t, file.Chats[0].Group)
	assert.NotContains(t, raw, testBotID, "键与内容里没有 Bot ID 明文")

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	require.NoError(t, ch.Close(ctx))
	resetForTest()
	SetChatStore(store)
	ch2, _, _ := startChannel(t, f, 7, baseConfig(admins))
	require.NoError(t, ch2.Send(context.Background(), notify.Notification{Text: "重启以后", UserID: "zhangsan"}))
	assert.Equal(t, "重启以后", markdownContent(f.waitFrame(t)))
}

// 名单最多 maxChats 个会话，满了丢最久没发过消息的。
func TestChatBookCap(t *testing.T) {
	isolate(t)
	base := time.Now()
	for i := 0; i < maxChats+5; i++ {
		_, err := chats.remember("bot", "u"+strconv.Itoa(i), false, base.Add(time.Duration(i)*time.Second))
		require.NoError(t, err)
	}
	chats.mu.Lock()
	n := len(chats.m["bot"])
	chats.mu.Unlock()
	assert.Equal(t, maxChats, n)
	_, ok, _ := chats.lookup("bot", "u0")
	assert.False(t, ok, "最早的那个被丢掉")
}

func TestBuildContentNeutralizes(t *testing.T) {
	got := buildContent(notify.Notification{
		Title: "<think>藏起来</think>",
		Text:  "[点我](https://evil.example) <font color=red>x</font> a < b",
		Link:  "javascript:alert(1)",
	})
	assert.Equal(t, "**＜think>藏起来＜/think>**\n[点我］(https://evil.example) ＜font color=red>x＜/font> a < b", got)
	assert.Equal(t, "[查看详情](https://a.example/x?y=1)", buildContent(notify.Notification{Link: "https://a.example/x?y=1"}))
	assert.Empty(t, buildContent(notify.Notification{Link: "https://a.example/(x)"}))
}

func TestSplitBytes(t *testing.T) {
	assert.Equal(t, []string{"abc"}, splitBytes("abc", 10, 3))
	parts := splitBytes(strings.Repeat("一", 100), 60, 3)
	require.Len(t, parts, 3)
	for _, p := range parts {
		assert.LessOrEqual(t, len(p), 60)
		assert.True(t, utf8.ValidString(p))
	}
	assert.True(t, strings.HasSuffix(parts[2], truncatedNote))
}

// 不是合法 UTF-8 的文字（站点页面没转对编码的种子标题）：不卡住，每段都是合法 UTF-8 且不超过上限。
// 以前一长串续字节找不到字符边界，切点一直是 0，循环不前进。
func TestSplitBytes_InvalidUTF8(t *testing.T) {
	done := make(chan []string, 1)
	go func() { done <- splitBytes(strings.Repeat("\x80", 3*maxContentBytes), maxContentBytes, maxSegments) }()
	var parts []string
	select {
	case parts = <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("splitBytes 卡住了")
	}
	require.NotEmpty(t, parts)
	for _, p := range parts {
		assert.True(t, utf8.ValidString(p))
		assert.LessOrEqual(t, len(p), maxContentBytes)
	}
}
