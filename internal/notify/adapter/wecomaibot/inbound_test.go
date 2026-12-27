package wecomaibot

import (
	"context"
	"encoding/json"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/sunerpy/pt-tools/internal/notify"
)

const admins = `"admin_users":["zhangsan"],"allowed_users":["lisi"]`

// 单聊文本消息交给 ChatOps：渠道 wecom_aibot、用户是 from.userid、会话是单聊、带回调的 req_id；
// 回复用回复帧 aibot_respond_msg（req_id 与回调相同），发一条结束了的流式消息。
func TestInboundTextAndReply(t *testing.T) {
	isolate(t)
	f := newFakeWeCom(t, false)
	ch, rec, fc := startChannel(t, f, 7, baseConfig(admins))
	logs := captureLogs(ch)
	require.NoError(t, fc.send(textCallback("REQ-1", "MSG-1", "zhangsan", "", " /status ")))
	in := rec.wait(t)
	assert.Equal(t, notify.InboundMessage{
		ChannelType: ChannelType, SourceConfID: 7, ChannelUserID: "zhangsan", Username: "zhangsan",
		ChatID: "zhangsan", MessageType: "private", Text: "/status", MessageID: "REQ-1",
	}, in)
	assert.NotContains(t, allLogs(logs), "/status", "日志不写正文")

	// liveNotifyManager.Reply 发的就是这个样子
	err := ch.Send(context.Background(), notify.Notification{
		Text: "运行中", UserID: in.ChannelUserID, OriginalMessageID: in.MessageID,
		Targets: map[string]string{"chat_id": in.ChatID, "message_type": in.MessageType},
	})
	require.NoError(t, err)
	g := f.waitFrame(t)
	assert.Equal(t, cmdRespondMsg, g.Cmd)
	assert.Equal(t, "REQ-1", g.ReqID)
	content, finish := streamContent(t, g)
	assert.Equal(t, "运行中", content)
	assert.True(t, finish)

	// 同一条消息的第二段回复照样用回复帧（流式消息的 id 不同）
	require.NoError(t, ch.Send(context.Background(), notify.Notification{Text: "第二段", OriginalMessageID: "REQ-1", Targets: map[string]string{"chat_id": "zhangsan"}}))
	g2 := f.waitFrame(t)
	assert.Equal(t, cmdRespondMsg, g2.Cmd)
	assert.NotEqual(t, g.Body["stream"].(map[string]any)["id"], g2.Body["stream"].(map[string]any)["id"])
}

// 回复帧被企业微信拒绝时改用主动推送发到同一个会话。
func TestReplyFallsBackToPush(t *testing.T) {
	isolate(t)
	f := newFakeWeCom(t, false)
	f.set(func(f *fakeWeCom) {
		f.ack = func(g gotFrame) (int, string) {
			if g.Cmd == cmdRespondMsg {
				return 600039, "reply expired"
			}
			return 0, "ok"
		}
	})
	ch, rec, fc := startChannel(t, f, 7, baseConfig(admins))
	require.NoError(t, fc.send(textCallback("REQ-1", "MSG-1", "zhangsan", "", "hi")))
	in := rec.wait(t)
	require.NoError(t, ch.Send(context.Background(), notify.Notification{Text: "答复", OriginalMessageID: in.MessageID, Targets: map[string]string{"chat_id": in.ChatID}}))
	assert.Equal(t, cmdRespondMsg, f.waitFrame(t).Cmd)
	g := f.waitFrame(t)
	assert.Equal(t, cmdSendMsg, g.Cmd)
	assert.Equal(t, "zhangsan", g.Body["chatid"])
	assert.EqualValues(t, chatTypeSingle, g.Body["chat_type"])
	assert.Equal(t, "答复", markdownContent(g))
}

// 群聊：去掉开头的 @机器人，会话是群的 chatid，回复与推送用群聊（chat_type 2）。
func TestInboundGroup(t *testing.T) {
	isolate(t)
	f := newFakeWeCom(t, false)
	ch, rec, fc := startChannel(t, f, 7, baseConfig(admins))
	require.NoError(t, fc.send(textCallback("REQ-G", "MSG-G", "lisi", "wrkGROUP1", "@pt-tools\u2005/tasks 3")))
	in := rec.wait(t)
	assert.Equal(t, "/tasks 3", in.Text)
	assert.Equal(t, "group", in.MessageType)
	assert.Equal(t, "wrkGROUP1", in.ChatID)
	assert.Equal(t, "lisi", in.ChannelUserID)

	require.NoError(t, ch.Send(context.Background(), notify.Notification{Title: "日报", Text: "今天", Targets: map[string]string{"chat_id": "wrkGROUP1"}}))
	g := f.waitFrame(t)
	assert.Equal(t, cmdSendMsg, g.Cmd)
	assert.EqualValues(t, chatTypeGroup, g.Body["chat_type"])
	assert.Equal(t, "**日报**\n今天", markdownContent(g))
}

// 图文混排：文字项连起来交给 ChatOps，图片丢掉。
func TestInboundMixed(t *testing.T) {
	isolate(t)
	f := newFakeWeCom(t, false)
	_, rec, fc := startChannel(t, f, 7, baseConfig(admins))
	require.NoError(t, fc.send(map[string]any{
		"cmd": cmdMsgCallback, "headers": map[string]string{"req_id": "REQ-M"},
		"body": map[string]any{
			"msgid": "MSG-M", "aibotid": testBotID, "chatid": "wrkG", "chattype": "group",
			"from": map[string]string{"userid": "zhangsan"}, "msgtype": "mixed",
			"mixed": map[string]any{"msg_item": []any{
				map[string]any{"msgtype": "text", "text": map[string]string{"content": "@机器人 这是今日的测试情况"}},
				map[string]any{"msgtype": "image", "image": map[string]string{"url": "URL"}},
				map[string]any{"msgtype": "text", "text": map[string]string{"content": "第二行"}},
			}},
		},
	}))
	in := rec.wait(t)
	assert.Equal(t, "这是今日的测试情况\n第二行", in.Text)
}

// 语音消息：企业微信把语音转成文字放在 voice.content（「接收消息」文档的语音结构体，只在单聊），和文字消息一样交给
// ChatOps；转出来的文字是空的时回一句没听清，不交给 ChatOps。
func TestInboundVoice(t *testing.T) {
	isolate(t)
	f := newFakeWeCom(t, false)
	_, rec, fc := startChannel(t, f, 7, baseConfig(admins))
	voice := func(reqID, msgID, content string) map[string]any {
		return map[string]any{
			"cmd": cmdMsgCallback, "headers": map[string]string{"req_id": reqID},
			"body": map[string]any{
				"msgid": msgID, "aibotid": testBotID, "chattype": "single",
				"from": map[string]string{"userid": "zhangsan"}, "msgtype": "voice",
				"voice": map[string]string{"content": content},
			},
		}
	}
	require.NoError(t, fc.send(voice("REQ-V1", "MSG-V1", " 今天上传了多少 ")))
	in := rec.wait(t)
	assert.Equal(t, "今天上传了多少", in.Text)
	assert.Equal(t, "zhangsan", in.ChannelUserID)
	assert.Equal(t, "private", in.MessageType)
	assert.Equal(t, "REQ-V1", in.MessageID, "回复照样用回复帧回到这个会话")

	require.NoError(t, fc.send(voice("REQ-V2", "MSG-V2", "  ")))
	g := f.waitFrame(t)
	assert.Equal(t, cmdRespondMsg, g.Cmd)
	assert.Equal(t, "REQ-V2", g.ReqID)
	content, _ := streamContent(t, g)
	assert.Equal(t, voiceEmptyText, content)
	rec.none(t, 100*time.Millisecond)
}

// eventCallback 是一个事件回调（文档「接收事件回调」的形状）。
func eventCallback(reqID, msgID, user, eventType, chatType string, created int64) map[string]any {
	body := map[string]any{
		"msgid": msgID, "create_time": created, "aibotid": testBotID,
		"from": map[string]string{"userid": user}, "msgtype": "event",
		"event": map[string]string{"eventtype": eventType},
	}
	if chatType != "" {
		body["chattype"] = chatType
	}
	return map[string]any{"cmd": cmdEventCallback, "headers": map[string]string{"req_id": reqID}, "body": body}
}

// 进入会话事件（enter_chat，用户当天首次进入单聊）：名单里的人用 aibot_respond_welcome_msg 回一句欢迎语，
// req_id 透传事件的 req_id，消息体是文本（文档「回复欢迎语」）；不交给 ChatOps。
func TestEnterChatWelcome(t *testing.T) {
	isolate(t)
	f := newFakeWeCom(t, false)
	ch, rec, fc := startChannel(t, f, 7, baseConfig(admins))
	now := time.Now().Unix()
	require.NoError(t, fc.send(eventCallback("REQ-E1", "EV-1", "zhangsan", "enter_chat", "single", now)))
	g := f.waitFrame(t)
	assert.Equal(t, cmdRespondWelcome, g.Cmd)
	assert.Equal(t, "REQ-E1", g.ReqID)
	assert.Equal(t, "text", g.Body["msgtype"])
	text, _ := g.Body["text"].(map[string]any)
	assert.Equal(t, welcomeText, text["content"])
	assert.Contains(t, welcomeText, "/help")

	// 同一个事件重推：不再回
	require.NoError(t, fc.send(eventCallback("REQ-E1", "EV-1", "zhangsan", "enter_chat", "single", now)))
	// 名单外的人进来：不回（他发消息时才收到带 UserID 的提示）
	require.NoError(t, fc.send(eventCallback("REQ-E2", "EV-2", "stranger", "enter_chat", "single", now)))
	// 别的事件、群里的事件、发出超过 1 分钟才到的事件（5 秒内才能回）：都不回
	require.NoError(t, fc.send(eventCallback("REQ-E3", "EV-3", "zhangsan", "template_card_event", "single", now)))
	require.NoError(t, fc.send(eventCallback("REQ-E4", "EV-4", "lisi", "enter_chat", "group", now)))
	require.NoError(t, fc.send(eventCallback("REQ-E5", "EV-5", "lisi", "enter_chat", "single", now-120)))
	f.noFrame(t, 200*time.Millisecond)
	rec.none(t, 50*time.Millisecond)
	assert.Equal(t, notify.LinkConnected, ch.LinkState())

	// 允许的成员（不是管理员）也回
	require.NoError(t, fc.send(eventCallback("REQ-E6", "EV-6", "lisi", "enter_chat", "", now)))
	g = f.waitFrame(t)
	assert.Equal(t, cmdRespondWelcome, g.Cmd)
	assert.Equal(t, "REQ-E6", g.ReqID)
}

// 欢迎语被企业微信拒绝（比如超过 5 秒）时只记日志，不重试、不改用推送。
func TestEnterChatWelcomeRejected(t *testing.T) {
	isolate(t)
	f := newFakeWeCom(t, false)
	f.set(func(f *fakeWeCom) {
		f.ack = func(g gotFrame) (int, string) {
			if g.Cmd == cmdRespondWelcome {
				return 40008, "invalid message type"
			}
			return 0, "ok"
		}
	})
	ch, _, fc := startChannel(t, f, 7, baseConfig(admins))
	logs := captureLogs(ch)
	require.NoError(t, fc.send(eventCallback("REQ-E1", "EV-1", "zhangsan", "enter_chat", "single", time.Now().Unix())))
	g := f.waitFrame(t)
	assert.Equal(t, cmdRespondWelcome, g.Cmd)
	f.noFrame(t, 200*time.Millisecond)
	waitFor(t, func() bool { return strings.Contains(allLogs(logs), "40008") }, "记下被拒")
	assert.NotContains(t, allLogs(logs), testSecret)
}

// 别的消息类型（图片、文件、视频）回一句不支持，不交给 ChatOps。
func TestInboundUnsupported(t *testing.T) {
	isolate(t)
	f := newFakeWeCom(t, false)
	_, rec, fc := startChannel(t, f, 7, baseConfig(admins))
	for i, typ := range []string{"image", "file", "video"} {
		reqID := "REQ-U" + string(rune('0'+i))
		require.NoError(t, fc.send(map[string]any{
			"cmd": cmdMsgCallback, "headers": map[string]string{"req_id": reqID},
			"body": map[string]any{
				"msgid": "MSG-U" + string(rune('0'+i)), "aibotid": testBotID, "chattype": "single",
				"from": map[string]string{"userid": "zhangsan"}, "msgtype": typ,
				typ: map[string]string{"url": "URL", "aeskey": "K"},
			},
		}))
		g := f.waitFrame(t)
		assert.Equal(t, cmdRespondMsg, g.Cmd, typ)
		assert.Equal(t, reqID, g.ReqID)
		content, _ := streamContent(t, g)
		assert.Equal(t, unsupportedText, content)
	}
	rec.none(t, 100*time.Millisecond)
}

// 名单外的人：单聊回一条带 UserID 的提示（10 分钟一次），群里不回；都不交给 ChatOps。
func TestInboundNotPermitted(t *testing.T) {
	isolate(t)
	f := newFakeWeCom(t, false)
	_, rec, fc := startChannel(t, f, 7, baseConfig(admins))
	require.NoError(t, fc.send(textCallback("REQ-S1", "MSG-S1", "Stranger", "", "/status")))
	g := f.waitFrame(t)
	assert.Equal(t, cmdRespondMsg, g.Cmd)
	content, _ := streamContent(t, g)
	assert.Contains(t, content, "Stranger")
	require.NoError(t, fc.send(textCallback("REQ-S2", "MSG-S2", "Stranger", "", "/status")))
	require.NoError(t, fc.send(textCallback("REQ-S3", "MSG-S3", "Stranger", "wrkG", "@bot /status")))
	f.noFrame(t, 150*time.Millisecond)
	rec.none(t, 50*time.Millisecond)

	// 名单区分大小写
	require.NoError(t, fc.send(textCallback("REQ-S4", "MSG-S4", "ZhangSan", "", "/status")))
	rec.none(t, 100*time.Millisecond)
}

// 同一个 msgid 只处理一次；aibotid 不是这个机器人、带 compat_info 的回调不处理。
func TestInboundDedupeAndForeign(t *testing.T) {
	isolate(t)
	f := newFakeWeCom(t, false)
	_, rec, fc := startChannel(t, f, 7, baseConfig(admins))
	for i := 0; i < 3; i++ {
		require.NoError(t, fc.send(textCallback("REQ-D"+string(rune('0'+i)), "MSG-D", "zhangsan", "", "/help")))
	}
	rec.wait(t)
	rec.none(t, 150*time.Millisecond)

	foreign := textCallback("REQ-F", "MSG-F", "zhangsan", "", "/help")
	foreign["body"].(map[string]any)["aibotid"] = "other-bot"
	require.NoError(t, fc.send(foreign))
	compat := textCallback("REQ-C", "MSG-C", "zhangsan", "", "/help")
	compat["body"].(map[string]any)["compat_info"] = map[string]string{"source": "ai_assistant"}
	require.NoError(t, fc.send(compat))
	rec.none(t, 150*time.Millisecond)
	f.noFrame(t, 50*time.Millisecond)
}

// 同一个人的消息一条处理完才处理下一条；不同的人并行。
func TestInboundSerialPerUser(t *testing.T) {
	isolate(t)
	f := newFakeWeCom(t, false)
	_, rec, fc := startChannel(t, f, 7, baseConfig(admins))
	rec.block = make(chan struct{})
	require.NoError(t, fc.send(textCallback("R1", "M1", "zhangsan", "", "/delete 1")))
	first := rec.wait(t)
	assert.Equal(t, "/delete 1", first.Text)
	require.NoError(t, fc.send(textCallback("R2", "M2", "zhangsan", "", "确认")))
	rec.none(t, 100*time.Millisecond)
	require.NoError(t, fc.send(textCallback("R3", "M3", "lisi", "", "/status")))
	assert.Equal(t, "lisi", rec.wait(t).ChannelUserID, "别人的消息不用等")
	close(rec.block)
	assert.Equal(t, "确认", rec.wait(t).Text)
}

// 热重载交接：排着队、还没开始处理的消息交给重建的实例；正在处理的那条随旧实例取消。
func TestInboundHandoffOnReload(t *testing.T) {
	isolate(t)
	f := newFakeWeCom(t, false)
	old, rec, fc := startChannel(t, f, 7, baseConfig(admins))
	rec.block = make(chan struct{}) // 一直不收尾，只有 ctx 取消才返回
	require.NoError(t, fc.send(textCallback("R1", "M1", "zhangsan", "", "第一条")))
	rec.wait(t)
	require.NoError(t, fc.send(textCallback("R2", "M2", "zhangsan", "", "第二条")))
	time.Sleep(50 * time.Millisecond)

	next := newTestChannel(t, f, 7, baseConfig(admins))
	rec2 := newRecorder()
	next.OnInbound(rec2.handler)
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	require.NoError(t, old.Close(ctx))
	f.waitSubscribed(t)
	got := rec2.wait(t)
	assert.Equal(t, "第二条", got.Text)
	assert.Equal(t, "R2", got.MessageID)
	rec.none(t, 50*time.Millisecond)
}

// 热重载时新实例登记了 BotID、长连接还没订阅成功：排着队的消息等它连上再交过去。登记以后马上交的话，
// 命令执行了，回复却因为「长连接没有连上」发不出去。
func TestInboundHandoffWaitsForConnectedLink(t *testing.T) {
	isolate(t)
	f := newFakeWeCom(t, false)
	old, rec, fc := startChannel(t, f, 7, baseConfig(admins))
	rec.block = make(chan struct{}) // 一直不收尾，只有 ctx 取消才返回
	require.NoError(t, fc.send(textCallback("R1", "M1", "zhangsan", "", "/status")))
	rec.wait(t)
	require.NoError(t, fc.send(textCallback("R2", "M2", "zhangsan", "", "/pause 1")))
	time.Sleep(50 * time.Millisecond)

	hold := make(chan struct{})
	release := sync.OnceFunc(func() { close(hold) })
	t.Cleanup(release) // 断言失败提前结束时也放开假服务
	f.set(func(f *fakeWeCom) { f.holdSubscribe = hold })
	next := newTestChannel(t, f, 7, baseConfig(admins))
	rec2 := newRecorder()
	next.OnInbound(rec2.handler)
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	require.NoError(t, old.Close(ctx))
	waitFor(t, func() bool { return bots.owner(testBotID) == next }, "新实例登记 BotID")
	rec2.none(t, 200*time.Millisecond)

	release()
	f.waitSubscribed(t)
	got := rec2.wait(t)
	assert.Equal(t, "/pause 1", got.Text)
	require.Equal(t, notify.LinkConnected, next.LinkState(), "交过来的时候已经能回复")
	require.NoError(t, next.Send(ctx, notify.Notification{Text: "已暂停", OriginalMessageID: got.MessageID, Targets: map[string]string{"chat_id": got.ChatID}}))
	g := f.waitFrame(t)
	assert.Equal(t, "R2", g.ReqID)
}

// 热重载把这个人移出了名单：排着队的消息交给新实例时按新实例的名单再查一次，不在名单里就不交给 ChatOps。
// 否则管理员刚撤掉的人，排在队里的命令照样执行。
func TestInboundHandoffRechecksAllowlist(t *testing.T) {
	isolate(t)
	f := newFakeWeCom(t, false)
	old, rec, fc := startChannel(t, f, 7, baseConfig(admins))
	rec.block = make(chan struct{}) // 一直不收尾，只有 ctx 取消才返回
	require.NoError(t, fc.send(textCallback("R1", "M1", "zhangsan", "", "/status")))
	rec.wait(t)
	require.NoError(t, fc.send(textCallback("R2", "M2", "zhangsan", "", "/delete 1")))
	time.Sleep(50 * time.Millisecond)

	// 新配置的名单里没有 zhangsan 了
	next := newTestChannel(t, f, 7, baseConfig(`"admin_users":["wangwu"]`))
	logs := captureLogs(next)
	rec2 := newRecorder()
	next.OnInbound(rec2.handler)
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	require.NoError(t, old.Close(ctx))
	f.waitSubscribed(t)
	waitFor(t, func() bool {
		inbox.mu.Lock()
		defer inbox.mu.Unlock()
		return len(inbox.queues) == 0
	}, "排着的消息被取走")
	rec2.none(t, 100*time.Millisecond)
	assert.Contains(t, allLogs(logs), "不在名单里")
}

// 实例在登记了要等的协程以后马上关掉：处理槽与 Done 同时就绪，select 随机选一个。选中处理槽时也不能把消息
// 交给已经取消的实例（它的 handle 看到 ctx 取消就不处理，消息就丢了），要接着等重建的实例。循环多次：
// 旧代码每一轮都有一半的机会丢消息。
func TestInboundClosedRightAfterTrackWaitsForReplacement(t *testing.T) {
	isolate(t)
	f := newFakeWeCom(t, false)
	for i := range 20 {
		old, rec, fc := startChannel(t, f, 7, baseConfig(admins))
		hooked := make(chan struct{})
		inbox.setAfterTrack(func(c *Channel) {
			if c != old {
				return
			}
			// Close 会等这个已经登记的协程，所以放到后台；等到生命周期取消，两个分支就都就绪了
			go func() { _ = old.Close(context.Background()) }()
			<-old.lifetime().Done()
			close(hooked)
		})
		id := strconv.Itoa(i)
		require.NoError(t, fc.send(textCallback("R"+id, "M"+id, "zhangsan", "", "第"+id+"条")))
		select {
		case <-hooked:
		case <-time.After(5 * time.Second):
			t.Fatal("消息没有交到实例上")
		}

		next, rec2, _ := startChannel(t, f, 7, baseConfig(admins))
		got := rec2.wait(t)
		require.Equal(t, "第"+id+"条", got.Text, "第 %d 轮", i)
		rec.mu.Lock()
		handled := len(rec.msgs)
		rec.mu.Unlock()
		require.Zero(t, handled, "第 %d 轮：消息交给了已经关掉的实例", i)
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		require.NoError(t, next.Close(ctx))
		cancel()
	}
}

// 交接等不到新实例（通道停用）时丢掉并记一条 Warn。
func TestInboundHandoffTimeout(t *testing.T) {
	isolate(t)
	inbox.setWait(100 * time.Millisecond)
	f := newFakeWeCom(t, false)
	old, rec, fc := startChannel(t, f, 7, baseConfig(admins))
	rec.block = make(chan struct{})
	require.NoError(t, fc.send(textCallback("R1", "M1", "zhangsan", "", "第一条")))
	rec.wait(t)
	require.NoError(t, fc.send(textCallback("R2", "M2", "zhangsan", "", "第二条")))
	time.Sleep(30 * time.Millisecond)
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	require.NoError(t, old.Close(ctx))
	waitFor(t, func() bool {
		inbox.mu.Lock()
		defer inbox.mu.Unlock()
		return len(inbox.queues) == 0
	}, "丢掉排队的消息")
	rec.none(t, 50*time.Millisecond)
}

// 排队满了：回一句发得太快，不交给 ChatOps。
func TestInboundQueueFull(t *testing.T) {
	isolate(t)
	f := newFakeWeCom(t, false)
	_, rec, fc := startChannel(t, f, 7, baseConfig(admins))
	rec.block = make(chan struct{})
	require.NoError(t, fc.send(textCallback("R0", "M0", "zhangsan", "", "处理中")))
	rec.wait(t)
	for i := 1; i <= userQueueSize; i++ {
		require.NoError(t, fc.send(textCallback("R"+strings.Repeat("x", i), "M"+strings.Repeat("x", i), "zhangsan", "", "排队")))
	}
	require.NoError(t, fc.send(textCallback("R-full", "M-full", "zhangsan", "", "满了")))
	g := f.waitFrame(t)
	assert.Equal(t, "R-full", g.ReqID)
	content, _ := streamContent(t, g)
	assert.Equal(t, busyText, content)
	// 收尾：排着的 8 条都处理完，不留给下一个测试
	close(rec.block)
	for i := 0; i < userQueueSize; i++ {
		assert.Equal(t, "排队", rec.wait(t).Text)
	}
}

// 发出超过 30 分钟的消息（带 create_time 时）不执行。
func TestInboundExpired(t *testing.T) {
	isolate(t)
	f := newFakeWeCom(t, false)
	_, rec, fc := startChannel(t, f, 7, baseConfig(admins))
	old := textCallback("R1", "M1", "zhangsan", "", "/delete 1")
	old["body"].(map[string]any)["create_time"] = time.Now().Add(-time.Hour).Unix()
	require.NoError(t, fc.send(old))
	rec.none(t, 150*time.Millisecond)
}

func TestStripMention(t *testing.T) {
	for in, want := range map[string]string{
		"@RobotA hello robot": " hello robot",
		"  @pt\u2005/status":  "\u2005/status",
		"@机器人 这是今日的测试情况":      " 这是今日的测试情况",
		"/status":             "/status",
		"@onlymention":        "",
		"hello @RobotA":       "hello @RobotA",
	} {
		assert.Equal(t, want, stripMention(in), in)
	}
}

// 重建时若 Bot ID 不同，即使通道编号、群聊和成员都相同，旧队列超时也不能带走新消息。
func TestInboxBotIdentitySurvivesOtherBotTimeout(t *testing.T) {
	isolate(t)
	inbox.setWait(300 * time.Millisecond)
	f := newFakeWeCom(t, false)
	active, rec, _ := startChannel(t, f, 7, baseConfig(admins))
	previous := newTestChannel(t, f, 7, strings.Replace(baseConfig(admins), testBotID, "aibPreviousBot", 1))
	send := func(c *Channel, id string) {
		t.Helper()
		m := textCallback("R"+id, "M"+id, "zhangsan", "same-chat", id)
		m["body"].(map[string]any)["aibotid"] = c.cfg.BotID
		raw, err := json.Marshal(m)
		require.NoError(t, err)
		var frame inFrame
		require.NoError(t, json.Unmarshal(raw, &frame))
		c.onCallback(frame)
	}
	send(previous, "old")
	send(active, "new-1")
	send(active, "new-2")
	waitFor(t, func() bool {
		inbox.mu.Lock()
		defer inbox.mu.Unlock()
		return len(inbox.queues) == 0
	}, "交接队列清空")
	require.Len(t, rec.ch, 2, "旧机器人超时不应清空新机器人的队列")
	assert.Equal(t, "new-1", rec.wait(t).Text)
	assert.Equal(t, "new-2", rec.wait(t).Text)
}

// 旧队首刚等到超时，同一身份的新实例已上线，且在清队列之前已有新消息入队。
func TestInboxTimeoutKeepsMessagesOfReconnectedInstance(t *testing.T) {
	isolate(t)
	active, _, _ := startChannel(t, newFakeWeCom(t, false), 7, baseConfig(admins))
	b := newInbox()
	key := inboxKey{conf: 7, botID: active.cfg.BotID, user: "zhangsan", chat: "same-chat"}
	b.queues[key] = []inboxItem{{msgID: "new"}}
	b.dropAll(key, inboxItem{msgID: "old"})
	require.Len(t, b.queues[key], 1, "不清空已经恢复接收的同一身份的队列")
	assert.Equal(t, "new", b.queues[key][0].msgID)
}
