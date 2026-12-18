package commands

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/sunerpy/pt-tools/core"
	"github.com/sunerpy/pt-tools/internal/chatops"
	"github.com/sunerpy/pt-tools/internal/guard"
	"github.com/sunerpy/pt-tools/models"
)

type fakeGuard struct {
	view      guard.StatusView
	err       error
	resumeErr error
	gotSite   string
	gotOpt    guard.ResumeOptions
}

func (f *fakeGuard) Status(context.Context) (guard.StatusView, error) { return f.view, f.err }

func (f *fakeGuard) Resume(_ context.Context, site string, opt guard.ResumeOptions) (guard.ResumeResult, error) {
	f.gotSite, f.gotOpt = site, opt
	if f.resumeErr != nil {
		return guard.ResumeResult{}, f.resumeErr
	}
	return guard.ResumeResult{Site: site, ResumeTorrents: true, Resumed: 2, Message: "HDSky 的分享率保护已恢复，可以新增下载了；已开始保护暂停的 2 个种子"}, nil
}

func setupGuard(t *testing.T, g GuardService) {
	t.Helper()
	prev := getGuardService()
	SetGuardService(g)
	t.Cleanup(func() { SetGuardService(prev) })
}

// /guard 谁都能看（命令本身不是管理员专用），/guard resume 只给管理员，经命令注册表进入 MessageChain 的权限与审计。
func TestGuardCommandRegistered(t *testing.T) {
	spec, ok := chatops.DefaultRegistry().Get("guard")
	require.True(t, ok)
	assert.False(t, spec.AdminOnly)
	_, ok = chatops.DefaultRegistry().Get("分享率保护")
	assert.True(t, ok)
}

func TestGuardHandler_Status(t *testing.T) {
	src := chatops.Source{ReplyLang: "zh"}
	setupGuard(t, nil)
	reply, err := handler(t, "guard")(context.Background(), nil, src)
	require.NoError(t, err)
	assert.True(t, reply.Failed)
	assert.Contains(t, reply.Text, "不可用")

	at := time.Date(2026, 12, 18, 10, 0, 0, 0, time.Local)
	fg := &fakeGuard{view: guard.StatusView{
		Settings: core.DefaultRatioGuardSettings(), Tripped: 1,
		Sites: []guard.SiteStatus{
			{Site: "hdsky", Name: "HDSky", State: models.RatioGuardTripped, SignalLabel: "计费下载异常", Reason: "24 小时内站点计费下载增加 1.40 TiB", TrippedAt: &at, Paused: 3, PausePending: 1},
			{Site: "hdtime", Name: "HDTime", State: models.RatioGuardOK},
			{Site: "mteam", Name: "M-Team - TP", State: models.RatioGuardTripped, SignalLabel: "分享率异常下降", Reason: "分享率从 2.00 降到 1.50", TrippedAt: &at},
			{Site: "ourbits", Name: "OurBits", State: models.RatioGuardOK},
			{Site: "pter", Name: "PTer", State: models.RatioGuardOK, LastCheck: &guard.Check{
				At: at, Skip: guard.SkipLedgerPartial, Metrics: &guard.Metrics{LedgerPartial: true, Missing: []string{"tr", "qb2"}},
			}},
		},
	}}
	setupGuard(t, fg)
	reply, err = handler(t, "guard")(context.Background(), nil, src)
	require.NoError(t, err)
	assert.False(t, reply.Failed)
	for _, want := range []string{"分享率保护：开启", "窗口 24 小时", "计费下载超出预计 50 GiB", "分享率下降 15%", "HDSky：12-18 10:00 触发（计费下载异常）", "暂停了 3 个种子，1 个还没暂停成", "M-Team - TP（mteam）：12-18 10:00 触发（分享率异常下降）", "/guard resume", "其余 2 个站点正常"} {
		assert.Contains(t, reply.Text, want)
	}
	assert.NotContains(t, reply.Text, "HDSky（hdsky）", "名字与 ID 只差大小写时不重复写 ID")
	assert.Contains(t, reply.Text, "PTer：有下载器没读到，这次不判断（没读到：tr、qb2）", "台账不完整、这次没判断的站点单独列出，不算在正常里")
	reply, err = handler(t, "guard")(context.Background(), []string{"status"}, chatops.Source{ReplyLang: "en"})
	require.NoError(t, err)
	assert.Contains(t, reply.Text, "Ratio guard: on")
	assert.Contains(t, reply.Text, "hdsky: tripped")
	assert.Contains(t, reply.Text, "pter: check skipped, downloaders not read (tr, qb2)")
	assert.Contains(t, reply.Text, "2 other site(s) ok")

	fg.err = errors.New("数据库锁住了")
	reply, err = handler(t, "guard")(context.Background(), nil, src)
	require.NoError(t, err)
	assert.True(t, reply.Failed)
	assert.Contains(t, reply.Text, "数据库锁住了")
}

func TestGuardHandler_Resume(t *testing.T) {
	fg := &fakeGuard{}
	setupGuard(t, fg)
	h := handler(t, "guard")

	reply, err := h(context.Background(), []string{"resume", "hdsky"}, chatops.Source{ReplyLang: "zh"})
	require.NoError(t, err)
	assert.True(t, reply.Failed)
	assert.Contains(t, reply.Text, "需管理员权限")
	assert.Empty(t, fg.gotSite, "非管理员没有恢复")

	admin := chatops.Source{ReplyLang: "zh", IsAdmin: true, ChannelType: "telegram", ChannelUserID: "42"}
	reply, err = h(context.Background(), []string{"resume"}, admin)
	require.NoError(t, err)
	assert.True(t, reply.Failed)
	assert.Contains(t, reply.Text, "用法")

	reply, err = h(context.Background(), []string{"resume", "hdsky"}, admin)
	require.NoError(t, err)
	assert.False(t, reply.Failed)
	assert.Equal(t, "hdsky", fg.gotSite)
	assert.True(t, fg.gotOpt.ResumeTorrents, "ChatOps 恢复时同时开始保护暂停的种子")
	assert.Equal(t, guard.Actor{Channel: "telegram", User: "42"}, fg.gotOpt.By, "记下恢复者的通道与身份")
	assert.Contains(t, reply.Text, "已开始保护暂停的 2 个种子")

	fg.resumeErr = guard.ErrNotTripped
	reply, err = h(context.Background(), []string{"resume", "hdtime"}, admin)
	require.NoError(t, err)
	assert.True(t, reply.Failed)
	assert.Contains(t, reply.Text, "没有触发")
	fg.resumeErr = errors.New("站点不能为空")
	reply, err = h(context.Background(), []string{"resume", "x"}, admin)
	require.NoError(t, err)
	assert.Contains(t, reply.Text, "恢复失败")

	// 显示名与 ID 不同的站点：按 /guard 里显示的名字（不分大小写、可以带空格）认成 ID 再恢复
	fg.resumeErr = nil
	fg.view = guard.StatusView{Sites: []guard.SiteStatus{
		{Site: "hdsky", Name: "HDSky", State: models.RatioGuardOK},
		{Site: "mteam", Name: "M-Team - TP", State: models.RatioGuardTripped},
	}}
	reply, err = h(context.Background(), []string{"resume", "m-team", "-", "tp"}, admin)
	require.NoError(t, err)
	assert.False(t, reply.Failed)
	assert.Equal(t, "mteam", fg.gotSite, "按显示名认成站点 ID")
	_, err = h(context.Background(), []string{"resume", "MTEAM"}, admin)
	require.NoError(t, err)
	assert.Equal(t, "mteam", fg.gotSite, "站点 ID 不分大小写")
	_, err = h(context.Background(), []string{"resume", "unknown"}, admin)
	require.NoError(t, err)
	assert.Equal(t, "unknown", fg.gotSite, "认不出时原样交给 Resume")
	fg.err = errors.New("读不到状态")
	_, err = h(context.Background(), []string{"resume", "M-Team"}, admin)
	require.NoError(t, err)
	assert.Equal(t, "M-Team", fg.gotSite, "读不到状态时原样交给 Resume")
	fg.err = nil

	reply, err = h(context.Background(), []string{"nope"}, admin)
	require.NoError(t, err)
	assert.True(t, reply.Failed)
	assert.Contains(t, reply.Text, "用法")
}
