package commands

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"

	"github.com/sunerpy/pt-tools/internal/chatops"
	"github.com/sunerpy/pt-tools/internal/guard"
	"github.com/sunerpy/pt-tools/models"
)

// 分享率保护：/guard 看各站点的状态（谁都能看），/guard resume <站点> 手动恢复（管理员，同时开始保护暂停的种子）。

// GuardService 是 /guard 用到的分享率保护能力（生产是 *guard.Guard）。
type GuardService interface {
	Status(ctx context.Context) (guard.StatusView, error)
	Resume(ctx context.Context, site string, opt guard.ResumeOptions) (guard.ResumeResult, error)
}

var (
	guardMu  sync.RWMutex
	guardSvc GuardService
)

// SetGuardService 装上 /guard 用的分享率保护（cmd 接线时调用；测试换掉后用 t.Cleanup 换回）。
func SetGuardService(s GuardService) {
	guardMu.Lock()
	defer guardMu.Unlock()
	guardSvc = s
}

func getGuardService() GuardService {
	guardMu.RLock()
	defer guardMu.RUnlock()
	return guardSvc
}

func init() {
	chatops.RegisterCommand(chatops.CommandSpec{
		Name:        "guard",
		Aliases:     []string{"分享率保护"},
		Description: "分享率保护：/guard 看各站点的状态，/guard resume 站点 恢复（管理员） (Ratio guard status; resume a site)",
		Handler:     guardHandler,
	})
}

func guardHandler(ctx context.Context, args []string, src chatops.Source) (chatops.Reply, error) {
	svc := getGuardService()
	if svc == nil {
		return errReply(src.ReplyLang, "分享率保护不可用", "ratio guard unavailable"), nil
	}
	if len(args) == 0 || strings.EqualFold(args[0], "status") {
		view, err := svc.Status(ctx)
		if err != nil {
			return errReply(src.ReplyLang, "读取分享率保护状态失败: %v", "failed to read ratio guard status: %v", err), nil
		}
		return okReply(guardStatusText(src.ReplyLang, view)), nil
	}
	if !strings.EqualFold(args[0], "resume") {
		return errReply(src.ReplyLang, "用法：/guard 看状态，/guard resume 站点 恢复", "usage: /guard, or /guard resume <site>"), nil
	}
	if !src.IsAdmin {
		return errReply(src.ReplyLang, "需管理员权限", "admin only"), nil
	}
	arg := strings.TrimSpace(strings.Join(args[1:], " "))
	if arg == "" {
		return errReply(src.ReplyLang, "用法：/guard resume 站点（站点 ID 或名称，见 /guard）", "usage: /guard resume <site>"), nil
	}
	site := resolveGuardSite(ctx, svc, arg)
	res, err := svc.Resume(ctx, site, guard.ResumeOptions{
		ResumeTorrents: true, By: guard.Actor{Channel: src.ChannelType, User: src.ChannelUserID},
	})
	switch {
	case errors.Is(err, guard.ErrNotTripped):
		return errReply(src.ReplyLang, "%s 的分享率保护没有触发，不用恢复", "ratio guard of %s is not tripped", site), nil
	case err != nil:
		return errReply(src.ReplyLang, "恢复失败: %v", "resume failed: %v", err), nil
	}
	if strings.EqualFold(src.ReplyLang, "en") {
		return okReply(fmt.Sprintf("%s resumed: %d torrent(s) started, %d pending, %d gone", res.Site, res.Resumed, res.Pending, res.Gone)), nil
	}
	return okReply(res.Message), nil
}

// resolveGuardSite 把 /guard resume 后面的参数认成站点 ID：可以是站点 ID，也可以是 /guard 里显示的站点名
// （不分大小写，名字里可以有空格，例如「M-Team - TP」）。保护按站点 ID 记状态，显示名与 ID 不同的站点只给名字会认不出。
// 读不到状态或认不出时原样返回，由 Resume 判断。
func resolveGuardSite(ctx context.Context, svc GuardService, arg string) string {
	view, err := svc.Status(ctx)
	if err != nil {
		return arg
	}
	for _, st := range view.Sites {
		if strings.EqualFold(st.Site, arg) {
			return st.Site
		}
	}
	for _, st := range view.Sites {
		if st.Name != "" && strings.EqualFold(st.Name, arg) {
			return st.Site
		}
	}
	return arg
}

// guardSiteLabel 是状态里站点的写法：显示名与 ID 只差大小写时只写名字，否则名字后面括上 ID（/guard resume 用 ID）。
func guardSiteLabel(st guard.SiteStatus) string {
	if st.Name == "" || strings.EqualFold(st.Name, st.Site) {
		return cmp.Or(st.Name, st.Site)
	}
	return fmt.Sprintf("%s（%s）", st.Name, st.Site)
}

// guardStatusText 是 /guard 的回复：总开关与阈值，已触发的站点逐个写原因与暂停的种子数，有下载器没读到、
// 这次没判断的站点写明没读到哪些，其余站点只写个数。
func guardStatusText(lang string, view guard.StatusView) string {
	var b strings.Builder
	s := view.Settings
	if strings.EqualFold(lang, "en") {
		state := "on"
		if !s.Enabled {
			state = "off"
		}
		fmt.Fprintf(&b, "Ratio guard: %s (window %dh, check every %d min)", state, s.WindowHours, s.IntervalMin)
	} else {
		state := "开启"
		if !s.Enabled {
			state = "关闭"
		}
		var signals []string
		if s.BillableEnabled {
			signals = append(signals, fmt.Sprintf("计费下载超出预计 %g GiB", s.BillableGiB))
		}
		if s.RatioDropEnabled {
			signals = append(signals, fmt.Sprintf("分享率下降 %g%%", s.RatioDropPct))
		}
		fmt.Fprintf(&b, "分享率保护：%s（窗口 %d 小时，每 %d 分钟检测；%s）", state, s.WindowHours, s.IntervalMin, strings.Join(signals, "、"))
	}
	ok := 0
	for _, st := range view.Sites {
		if st.State != models.RatioGuardTripped {
			if c := st.LastCheck; c != nil && c.Skip == guard.SkipLedgerPartial {
				// 台账不完整、这次没判断的站点单独列出（不算在「正常」里），写明没读到的下载器
				var missing []string
				if c.Metrics != nil {
					missing = c.Metrics.Missing
				}
				if strings.EqualFold(lang, "en") {
					fmt.Fprintf(&b, "\n· %s: check skipped, downloaders not read (%s)", st.Site, strings.Join(missing, ", "))
					continue
				}
				fmt.Fprintf(&b, "\n· %s：%s", guardSiteLabel(st), guard.SkipLedgerPartial)
				if len(missing) > 0 {
					fmt.Fprintf(&b, "（没读到：%s）", strings.Join(missing, "、"))
				}
				continue
			}
			ok++
			continue
		}
		when := ""
		if st.TrippedAt != nil {
			when = st.TrippedAt.Local().Format("01-02 15:04")
		}
		if strings.EqualFold(lang, "en") {
			fmt.Fprintf(&b, "\n· %s: tripped at %s (%s), %d torrent(s) paused", st.Site, when, st.Signal, st.Paused)
			continue
		}
		fmt.Fprintf(&b, "\n· %s：%s 触发（%s）：%s；暂停了 %d 个种子", guardSiteLabel(st), when, st.SignalLabel, truncate(st.Reason, 120), st.Paused)
		if st.PausePending > 0 {
			fmt.Fprintf(&b, "，%d 个还没暂停成", st.PausePending)
		}
	}
	if view.Tripped > 0 {
		b.WriteString(tr(lang, "\n确认原因后发送 /guard resume 站点 恢复（站点写 ID 或名称）", "\nSend /guard resume <site> after checking the cause"))
	}
	fmt.Fprint(&b, tr(lang, fmt.Sprintf("\n其余 %d 个站点正常", ok), fmt.Sprintf("\n%d other site(s) ok", ok)))
	return b.String()
}
