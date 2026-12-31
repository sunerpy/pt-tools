package guard

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"github.com/sunerpy/pt-tools/core"
	"github.com/sunerpy/pt-tools/models"
	v2 "github.com/sunerpy/pt-tools/site/v2"
)

// 评估、触发与恢复（B3）。状态只在站点写锁里改，库里用条件更新：state='ok' → 'tripped' 只成功一次，
// 恢复是 'tripped' → 'ok'。触发、恢复都写操作审计（channel ratio_guard）。

// onSavedTimeout 是一次用户信息保存以后台账、评估、触发与暂停合起来的时限。
const onSavedTimeout = 2 * time.Minute

// Check 是一个站点最近一次评估的结论（只在内存里）。
type Check struct {
	At        time.Time `json:"at"`
	Evaluated bool      `json:"evaluated"`
	Skip      string    `json:"skip,omitempty"`
	Signal    string    `json:"signal,omitempty"`
	Reason    string    `json:"reason,omitempty"`
	Metrics   *Metrics  `json:"metrics,omitempty"`
}

// OnUserInfoSaved 是 v2.UserInfoServiceConfig.OnSaved：站点用户信息保存成功以后更新台账、写样本并评估，
// 达到阈值就触发（停止新增下载、暂停在下的种子、通知）。partial 为真（上传或下载量是沿用上一次的）时什么也不做。
// 同步执行，有自己的时限，不跟着调用方的 ctx 取消；保护没装（nil）时什么也不做。
func (g *Guard) OnUserInfoSaved(ctx context.Context, site string, info v2.UserInfo, partial bool) {
	if g == nil {
		return
	}
	site = normSite(site)
	if site == "" || partial {
		return
	}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), onSavedTimeout)
	defer cancel()
	sample, missing, err := g.recordSample(ctx, site, info)
	if err != nil {
		g.cfg.Logger.Warnf("[分享率保护] %s: %v", site, err)
		return
	}
	g.evaluate(ctx, site, sample, missing)
}

func (g *Guard) setCheck(site string, c Check) {
	g.mu.Lock()
	g.checks[site] = c
	g.mu.Unlock()
}

func (g *Guard) check(site string) (Check, bool) {
	g.mu.Lock()
	defer g.mu.Unlock()
	c, ok := g.checks[site]
	return c, ok
}

func thresholdsOf(s core.RatioGuardSettings) Thresholds {
	return Thresholds{
		Window: s.Window(), BillableEnabled: s.BillableEnabled, BillableBytes: s.BillableBytes(),
		RatioDropEnabled: s.RatioDropEnabled, RatioDropPct: s.RatioDropPct,
	}
}

func (g *Guard) evaluate(ctx context.Context, site string, cur models.RatioGuardSample, missing []string) {
	now := g.now()
	if _, tripped := g.Tripped(site); tripped {
		// 已经触发的站点不再判断，顺带对账（没暂停成的再暂停、用户手动开了的记下）
		g.setCheck(site, Check{At: now, Skip: "已触发，等待手动恢复"})
		g.reconcile(ctx, []string{site})
		return
	}
	set := g.settings()
	if !set.Enabled {
		g.setCheck(site, Check{At: now, Skip: "分享率保护已关闭"})
		return
	}
	if g.siteDisabled(ctx, site) {
		g.setCheck(site, Check{At: now, Skip: "这个站点关掉了分享率保护"})
		return
	}
	var state models.RatioGuardState
	if err := g.cfg.DB.WithContext(ctx).Where("site = ?", site).Limit(1).Find(&state).Error; err != nil {
		g.cfg.Logger.Warnf("[分享率保护] 读取 %s 的状态失败，这次不判断: %v", site, err)
		return
	}
	var history []models.RatioGuardSample
	if err := g.cfg.DB.WithContext(ctx).Where("site = ? AND id <> ?", site, cur.ID).Order("id").Find(&history).Error; err != nil {
		g.cfg.Logger.Warnf("[分享率保护] 读取 %s 的样本失败，这次不判断: %v", site, err)
		return
	}
	var floor time.Time
	if state.ResumedAt != nil {
		floor = state.ResumedAt.UTC()
	}
	v := Evaluate(history, cur, floor, thresholdsOf(set))
	v.Metrics.Missing = missing
	m := v.Metrics
	g.setCheck(site, Check{At: now, Evaluated: v.Evaluated, Skip: v.Skip, Signal: v.Signal, Reason: v.Reason, Metrics: &m})
	if v.Signal == "" {
		return
	}
	g.trip(ctx, site, v, set)
}

// ensureState 保证站点有一行状态（ok），条件更新才有行可改。
func ensureState(ctx context.Context, db *gorm.DB, site string) error {
	return db.WithContext(ctx).Clauses(clause.OnConflict{DoNothing: true}).
		Create(&models.RatioGuardState{Site: site, State: models.RatioGuardOK}).Error
}

// trip 触发：写锁里条件更新、改内存、放锁，再暂停在下的种子并通知。返回是否由这一次触发。
func (g *Guard) trip(ctx context.Context, site string, v Verdict, set core.RatioGuardSettings) bool {
	db := g.cfg.DB.WithContext(ctx)
	if err := ensureState(ctx, g.cfg.DB, site); err != nil {
		g.cfg.Logger.Warnf("[分享率保护] 写入 %s 的状态失败，这次没有触发: %v", site, err)
		return false
	}
	now := g.now()
	raw, _ := json.Marshal(v.Metrics)
	e := g.entry(site)
	e.mu.Lock()
	res := db.Model(&models.RatioGuardState{}).Where("site = ? AND state = ?", site, models.RatioGuardOK).Updates(map[string]any{
		"state": models.RatioGuardTripped, "signal": v.Signal, "reason": truncate(v.Reason, 512), "metrics": string(raw),
		"tripped_at": now, "pause_scanned": "[]", "updated_at": now,
	})
	if res.Error != nil {
		e.mu.Unlock()
		g.cfg.Logger.Warnf("[分享率保护] 写入 %s 的触发状态失败，这次没有触发: %v", site, res.Error)
		return false
	}
	if res.RowsAffected == 0 {
		// 别的刷新路径刚触发过：内存照库里的
		var row models.RatioGuardState
		if err := db.Where("site = ?", site).Limit(1).Find(&row).Error; err == nil && row.ID != 0 {
			e.set(row.State == models.RatioGuardTripped, tripInfoOf(row))
		}
		e.mu.Unlock()
		return false
	}
	info := TripInfo{Site: site, TrippedAt: now, Signal: v.Signal, Reason: v.Reason}
	e.set(true, info)
	e.mu.Unlock()

	g.cfg.Logger.Warnf("[分享率保护] %s 已触发（%s）：%s；已停止新增下载，暂停在下的种子", site, SignalLabel(v.Signal), v.Reason)
	g.audit(ctx, "ratio_guard:tripped", "", map[string]any{
		"site": site, "signal": v.Signal, "reason": v.Reason, "billed_bytes": v.Metrics.BilledBytes,
		"expected_bytes": v.Metrics.ExpectedBytes, "unexplained_bytes": v.Metrics.UnexplainedBytes,
		"ratio_before": v.Metrics.RatioBefore, "ratio_now": v.Metrics.RatioNow, "window_hours": v.Metrics.WindowHours,
		"partial_judged": v.Metrics.PartialJudged, "missing_downloaders": v.Metrics.Missing,
	})

	out := g.pauseSite(ctx, site)
	m := v.Metrics
	m.Paused, m.PausePending = out.paused, out.pending
	if raw, err := json.Marshal(m); err == nil {
		db.Model(&models.RatioGuardState{}).Where("site = ? AND state = ?", site, models.RatioGuardTripped).Update("metrics", string(raw))
	}
	g.notifyTripped(ctx, site, info, m, out, set)
	return true
}

// Actor 是谁恢复的：通道（web、api_token、remote_device、telegram 等 ChatOps 通道）与身份（用户名、令牌编号、通道用户）。
type Actor struct {
	Channel string
	User    string
}

func (a Actor) String() string {
	switch {
	case a.Channel == "" && a.User == "":
		return "unknown"
	case a.User == "":
		return a.Channel
	case a.Channel == "":
		return a.User
	}
	return a.Channel + ":" + a.User
}

// ResumeOptions 是恢复的选项。ResumeTorrents 为真时同时开始保护暂停的种子（网页、App、ChatOps 默认都是真）；
// 为假时这些种子保持暂停（记为 kept），保护不再管它们。
type ResumeOptions struct {
	ResumeTorrents bool
	By             Actor
}

// ResumeResult 是恢复的结果。Resumed 是读回确认已开始的种子，Pending 是还没确认的（下载器连不上等，之后对账再试），
// Gone 是下载器里已经没有的，Kept 是选了不恢复、保持暂停的。
type ResumeResult struct {
	Site           string `json:"site"`
	ResumeTorrents bool   `json:"resume_torrents"`
	Resumed        int    `json:"resumed"`
	Pending        int    `json:"pending"`
	Gone           int    `json:"gone"`
	Kept           int    `json:"kept"`
	Message        string `json:"message"`
}

// Resume 手动恢复一个已触发的站点：写锁里 tripped → ok（同一个事务里把保护暂停表的行改成 resuming 或 kept），
// 之后按需开始保护暂停的种子；基线从恢复时重新开始。站点没触发时返回 ErrNotTripped。
func (g *Guard) Resume(ctx context.Context, site string, opt ResumeOptions) (ResumeResult, error) {
	if g == nil {
		return ResumeResult{}, errors.New("分享率保护未初始化")
	}
	site = normSite(site)
	res := ResumeResult{Site: site, ResumeTorrents: opt.ResumeTorrents}
	if site == "" {
		return res, errors.New("站点不能为空")
	}
	now := g.now()
	target := models.RatioGuardRowResuming
	if !opt.ResumeTorrents {
		target = models.RatioGuardRowKept
	}
	e := g.entry(site)
	e.mu.Lock()
	var row models.RatioGuardState
	err := g.cfg.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("site = ?", site).Limit(1).Find(&row).Error; err != nil {
			return fmt.Errorf("读取状态失败: %w", err)
		}
		up := tx.Model(&models.RatioGuardState{}).Where("site = ? AND state = ?", site, models.RatioGuardTripped).Updates(map[string]any{
			"state": models.RatioGuardOK, "resumed_at": now, "resumed_by": truncate(opt.By.String(), 128), "updated_at": now,
		})
		if up.Error != nil {
			return fmt.Errorf("写入恢复状态失败: %w", up.Error)
		}
		if up.RowsAffected == 0 {
			return ErrNotTripped
		}
		pr := tx.Model(&models.RatioGuardPaused{}).Where("site = ? AND state IN ?", site,
			[]string{models.RatioGuardRowPausing, models.RatioGuardRowPaused}).Updates(map[string]any{"state": target, "updated_at": now})
		if pr.Error != nil {
			return fmt.Errorf("更新保护暂停的种子失败: %w", pr.Error)
		}
		if target == models.RatioGuardRowKept {
			res.Kept = int(pr.RowsAffected)
		}
		return nil
	})
	if err != nil {
		if errors.Is(err, ErrNotTripped) && e.tripped {
			e.set(false, TripInfo{Site: site})
		}
		e.mu.Unlock()
		return res, err
	}
	e.set(false, TripInfo{Site: site})
	e.mu.Unlock()

	g.cfg.Logger.Infof("[分享率保护] %s 已由 %s 恢复（恢复种子=%v）", site, opt.By.String(), opt.ResumeTorrents)
	g.audit(ctx, "ratio_guard:resumed", opt.By.String(), map[string]any{
		"site": site, "resume_torrents": opt.ResumeTorrents, "by_channel": opt.By.Channel, "by_user": opt.By.User,
	})
	if opt.ResumeTorrents {
		out := g.resumeSite(ctx, site)
		res.Resumed, res.Pending, res.Gone = out.resumed, out.pending, out.gone
	}
	res.Message = resumeMessage(res)
	var trippedAt time.Time
	if row.TrippedAt != nil {
		trippedAt = row.TrippedAt.UTC()
	}
	g.notifyResumed(ctx, site, trippedAt, opt.By, res)
	return res, nil
}

func resumeMessage(r ResumeResult) string {
	var b strings.Builder
	fmt.Fprintf(&b, "%s 的分享率保护已恢复，可以新增下载了", DisplayName(r.Site))
	switch {
	case !r.ResumeTorrents && r.Kept > 0:
		fmt.Fprintf(&b, "；保护暂停的 %d 个种子保持暂停", r.Kept)
	case r.ResumeTorrents:
		if r.Resumed > 0 {
			fmt.Fprintf(&b, "；已开始保护暂停的 %d 个种子", r.Resumed)
		}
		if r.Pending > 0 {
			fmt.Fprintf(&b, "；%d 个种子还没开始成（下载器连不上等），之后自动重试", r.Pending)
		}
		if r.Gone > 0 {
			fmt.Fprintf(&b, "；%d 个种子已不在下载器里", r.Gone)
		}
	}
	return b.String()
}

// audit 把触发与恢复写进操作审计（channel ratio_guard）。写不进只记日志。
func (g *Guard) audit(ctx context.Context, command, user string, args map[string]any) {
	raw, _ := json.Marshal(args)
	row := models.ActionAudit{
		ChannelType: "ratio_guard", ChannelUserID: user, Command: command, ArgsJSON: string(raw), Result: "success",
		CreatedAt: g.cfg.Now(),
	}
	if err := g.cfg.DB.WithContext(context.WithoutCancel(ctx)).Create(&row).Error; err != nil {
		g.cfg.Logger.Warnf("[分享率保护] 写操作审计失败 command=%s: %v", command, err)
	}
}

func truncate(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n])
}
