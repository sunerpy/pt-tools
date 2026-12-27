package web

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/sunerpy/pt-tools/global"
	"github.com/sunerpy/pt-tools/internal/app"
)

// 机器人扫码一键创建只允许登录后的网页使用。飞书和企业微信各有一个独立的注册器。
// 每个平台只保留最近一次。另开一次会取消上一次等待，查状态与取消都要带随机编号。
// 取消时上游可能已返回凭证，因此要等后台协程确定结果。已经取到凭证时照常保存，
// 回 saving 或 done，避免丢掉已创建机器人的密钥，也避免让用户误删已接入的机器人。

// 一键创建的状态。
const (
	botRegPending  = "pending"  // 等扫码与确认
	botRegSaving   = "saving"   // 已收到凭证，正在保存通道，这一步不能取消
	botRegDone     = "done"     // 通道建好（message 不为空时是绑定没成之类的提示）
	botRegDenied   = "denied"   // 用户在平台侧取消了
	botRegExpired  = "expired"  // 二维码过期
	botRegCanceled = "canceled" // 网页取消，或被新开始的取代
	botRegFailed   = "failed"   // 其他失败，message 写原因
)

const (
	botRegNameMax     = 64
	msgBotRegGone     = "这个一键创建已经被新的取代或过期"
	msgBotRegNotWired = "这个版本没有接入一键创建"
	msgBotRegUnsettle = "上一个一键创建还没结束，稍等几秒再试"
	msgBotRegCanceled = "已取消"
	msgBotRegReplaced = "开始新的一键创建时取消了这一个"
)

// botReg 是一次一键创建。链接与二维码只在开始接口的回应里给一次，这里不存；凭证也不存。
type botReg struct {
	id        string
	name      string
	state     string
	message   string
	expiresAt time.Time
	appID     string
	confID    uint
	endedAt   time.Time // 到终态的时间：终态留 keep 这么久
	cancel    context.CancelFunc
	// cancelMsg 是取消以后写进 message 的原因（谁先要求取消用谁的）
	cancelMsg string
	// ran 在后台协程知道一键创建的结果、写好随后的状态以后关上：拿到了凭据是 saving，没拿到是终态。
	// 取消与取代等它，回给网页的是定下来的状态
	ran  chan struct{}
	logf func(warn bool, format string, args ...any)
}

// view 是查状态与取消的回应：不带链接与二维码。调用方持有 mu。
func (j *botReg) view() botRegisterStatus {
	return botRegisterStatus{ID: j.id, State: j.state, ExpiresAt: j.expiresAt, AppID: j.appID, ConfID: j.confID, Message: j.message}
}

// botRegisterStatus 是一次一键创建的状态。
type botRegisterStatus struct {
	ID        string    `json:"id"`
	State     string    `json:"state"`
	ExpiresAt time.Time `json:"expires_at"`
	AppID     string    `json:"app_id,omitempty"`
	ConfID    uint      `json:"conf_id,omitempty"`
	Message   string    `json:"message,omitempty"`
}

// botRegisterStart 是开始接口的回应：链接（带一次性的 user_code）与二维码只在这里给一次。
type botRegisterStart struct {
	ID        string    `json:"id"`
	URL       string    `json:"url,omitempty"`
	QRSVG     string    `json:"qr_svg"`
	ExpiresAt time.Time `json:"expires_at"`
	State     string    `json:"state"`
}

type botRegQR struct {
	url      string
	expireIn int
}

// botRegistrar 只管理异步作业。各平台负责获取凭据、保存通道、决定能否绑定扫码人。
// 凭证只传给保存通道的函数，不放进可查询的作业状态。
type botRegistrar[T any] struct {
	mu                sync.Mutex
	cur               *botReg
	path, defaultName string
	noLink, saving    string
	includeLink       bool
	appID             func(*T) string
	run               func(context.Context, func(string, int)) (*T, error)
	create            func(context.Context, app.CreateConfReq) (app.NotificationConfDTO, error)
	persist           func(context.Context, *botReg, *T) (state, msg string, confID uint)
	outcome           func(error) (state, msg string)

	// 等待时长（测试里调小）
	linkWait    time.Duration // 开始接口等链接最多多久
	jobTimeout  time.Duration // 一次一键创建最多多久
	saveTimeout time.Duration // 保存通道、绑定与审计最多多久
	cancelWait  time.Duration // 取消以后最多等多久后台协程知道结果（SDK 的请求与等待都认 ctx，通常几毫秒）
	keep        time.Duration // 终态留多久
	now         func() time.Time

	// jobs 数着还在跑的后台协程（测试等它们退出；进程退出时不专门处理，协程最多 jobTimeout，跟着进程结束）
	jobs sync.WaitGroup
}

func newBotRegistrar[T any](path, name string) *botRegistrar[T] {
	return &botRegistrar[T]{
		path: path, defaultName: name,
		linkWait: 20 * time.Second, jobTimeout: 15 * time.Minute, saveTimeout: 30 * time.Second,
		cancelWait: 5 * time.Second, keep: 30 * time.Minute, now: time.Now,
	}
}

func (r *botRegistrar[T]) register(mux *http.ServeMux, wrap func(http.HandlerFunc) http.Handler) {
	mux.Handle("POST "+r.path, wrap(r.start))
	mux.Handle("GET "+r.path+"/{id}", wrap(r.status))
	mux.Handle("POST "+r.path+"/{id}/cancel", wrap(r.cancelOne))
}

// ready 设好 no-store（开始接口带一次性的链接；查状态是轮询，不能拿到缓存的旧状态），没接上时回 503。
func (r *botRegistrar[T]) ready(w http.ResponseWriter) bool {
	w.Header().Set("Cache-Control", "no-store")
	if r.run == nil {
		writeChatopsErr(w, http.StatusServiceUnavailable, "not_wired", msgBotRegNotWired)
		return false
	}
	return true
}

type botRegisterBody struct {
	Name string `json:"name"`
}

// start 是 POST …/register：取消上一个，起一个新的；等到链接（最多 linkWait）回链接与二维码。
// 上一个在保存通道（或者取消的那一刻拿到了凭据）时回 409，不取代它。
func (r *botRegistrar[T]) start(w http.ResponseWriter, req *http.Request) {
	if !r.ready(w) {
		return
	}
	var body botRegisterBody
	req.Body = http.MaxBytesReader(w, req.Body, 4<<10)
	decoder := json.NewDecoder(req.Body)
	decoder.DisallowUnknownFields()
	err := decoder.Decode(&body)
	if err == nil {
		// 开始创建会取消同一平台上一次等待，拒绝多余的 JSON 和超出大小限制的尾部。
		err = decoder.Decode(new(json.RawMessage))
	}
	if !errors.Is(err, io.EOF) {
		writeChatopsErr(w, http.StatusBadRequest, "invalid_body", "请仅提交一个含通道名称的 JSON 对象")
		return
	}
	name := strings.TrimSpace(body.Name)
	if name == "" {
		name = r.defaultName
	}
	if utf8.RuneCountInString(name) > botRegNameMax {
		writeChatopsErr(w, http.StatusBadRequest, "invalid_argument", fmt.Sprintf("通道名称最长 %d 个字", botRegNameMax))
		return
	}

	ctx, cancel := context.WithTimeout(context.Background(), r.jobTimeout)
	j := &botReg{
		id: newBotRegID(), name: name, state: botRegPending, cancel: cancel,
		ran: make(chan struct{}), logf: regLogger(r.defaultName),
	}
	// 后台协程拿到链接时送进来一次；没拿到链接就结束时关上（见 runJob）
	qr := make(chan botRegQR, 1)

	if msg := r.replace(req.Context(), j); msg != "" {
		cancel()
		writeChatopsErr(w, http.StatusConflict, "busy", msg)
		return
	}
	j.logf(false, "开始 id=%s", shortRegID(j.id))

	r.jobs.Add(1)
	go r.runJob(ctx, j, qr)

	timer := time.NewTimer(r.linkWait)
	defer timer.Stop()
	var link botRegQR
	select {
	case l, ok := <-qr:
		if !ok {
			r.endedBeforeLink(w, j)
			return
		}
		link = l
	case <-timer.C:
		r.abort(j, botRegFailed, r.noLink)
		writeChatopsErr(w, http.StatusGatewayTimeout, "register_timeout", r.noLink)
		return
	case <-req.Context().Done():
		// 网页断开了：链接只在这次回应里给，没人看得到它
		r.abort(j, botRegCanceled, "网页没有等到二维码就断开了")
		return
	}

	svg, err := qrSVG(link.url)
	if err != nil {
		r.abort(j, botRegFailed, "生成二维码失败")
		writeChatopsErr(w, http.StatusInternalServerError, "qr_failed", "生成二维码失败")
		return
	}
	r.mu.Lock()
	j.expiresAt = r.now().Add(time.Duration(link.expireIn) * time.Second)
	out := botRegisterStart{ID: j.id, QRSVG: svg, ExpiresAt: j.expiresAt, State: j.state}
	if r.includeLink {
		out.URL = link.url
	}
	r.mu.Unlock()
	writeJSON(w, out)
}

// replace 把 j 设成当前这一个，成功时返回空串。只取代已经知道结果（ran 已关）的终态：上一个还在等扫码的先取消，
// 开始接口自己结束（abort）但后台协程还没返回的也先等它，最多 cancelWait。取消的那一刻拿到了凭据、或者本来就在
// 保存通道的不取代，返回原因（409），免得那一边的网页按编号查不到它、把建好的通道当成作废；等不到结果的也不取代。
func (r *botRegistrar[T]) replace(ctx context.Context, j *botReg) string {
	for {
		r.mu.Lock()
		old := r.cur
		switch {
		case old == nil || (closed(old.ran) && !old.endedAt.IsZero()):
			r.cur = j
			r.mu.Unlock()
			return ""
		case old.state == botRegSaving:
			r.mu.Unlock()
			return r.saving
		}
		asked := r.requestCancelLocked(old, msgBotRegReplaced)
		r.mu.Unlock()
		if asked {
			old.logf(false, "取消 id=%s：开始了新的一键创建", shortRegID(old.id))
		}
		if !r.awaitRun(ctx, old) {
			return msgBotRegUnsettle
		}
		// 再看一遍：没拿到凭据的已经是终态，取代它；拿到了的是 saving
	}
}

// closed 报告 ch 是不是已经关上。
func closed(ch <-chan struct{}) bool {
	select {
	case <-ch:
		return true
	default:
		return false
	}
}

// requestCancelLocked 让还在等扫码的作业停下（调用方持有 mu），真的要求了取消时返回 true。状态由后台协程
// 按一键创建的结果写：取消的那一刻拿到了凭据就照常保存。
func (r *botRegistrar[T]) requestCancelLocked(j *botReg, msg string) bool {
	if j.state != botRegPending {
		return false
	}
	if j.cancelMsg == "" {
		j.cancelMsg = msg
	}
	j.cancel()
	return true
}

// awaitRun 等后台协程知道一键创建的结果，最多 cancelWait；没等到（或者网页断开）返回 false。
func (r *botRegistrar[T]) awaitRun(ctx context.Context, j *botReg) bool {
	t := time.NewTimer(r.cancelWait)
	defer t.Stop()
	select {
	case <-j.ran:
		return true
	case <-t.C:
	case <-ctx.Done():
	}
	return false
}

// endedBeforeLink 回应拿到链接以前就结束的作业：被取代或取消时 409，其他 502。
func (r *botRegistrar[T]) endedBeforeLink(w http.ResponseWriter, j *botReg) {
	r.mu.Lock()
	state, msg := j.state, j.message
	r.mu.Unlock()
	if state == botRegCanceled {
		writeChatopsErr(w, http.StatusConflict, "canceled", msg)
		return
	}
	writeChatopsErr(w, http.StatusBadGateway, "register_failed", msg)
}

// abort 在作业还在等扫码时把它结束在 state，并取消它。
func (r *botRegistrar[T]) abort(j *botReg, state, msg string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if j.state == botRegPending {
		r.endLocked(j, state, msg)
		j.cancel()
	}
}

func (r *botRegistrar[T]) endLocked(j *botReg, state, msg string) {
	j.state, j.message, j.endedAt = state, msg, r.now()
}

// lookupLocked 找编号对得上的当前这一个；终态留够 keep 的清掉。调用方持有 mu。
func (r *botRegistrar[T]) lookupLocked(id string) *botReg {
	if j := r.cur; j != nil && !j.endedAt.IsZero() && r.now().Sub(j.endedAt) > r.keep {
		r.cur = nil
	}
	if r.cur == nil || id == "" || r.cur.id != id {
		return nil
	}
	return r.cur
}

// status 是 GET …/register/{id}。
func (r *botRegistrar[T]) status(w http.ResponseWriter, req *http.Request) {
	if !r.ready(w) {
		return
	}
	r.mu.Lock()
	j := r.lookupLocked(req.PathValue("id"))
	var out botRegisterStatus
	if j != nil {
		out = j.view()
	}
	r.mu.Unlock()
	if j == nil {
		writeChatopsErr(w, http.StatusNotFound, "not_found", msgBotRegGone)
		return
	}
	writeJSON(w, out)
}

// cancelOne 是 POST …/register/{id}/cancel：只在 pending 时起作用。回的是定下来的状态：
// 没拿到凭据是 canceled；取消的那一刻拿到了凭据是 saving 或 done（取消不起作用）；最多等 cancelWait，
// 等不到结果时回 pending，网页接着按编号查。
func (r *botRegistrar[T]) cancelOne(w http.ResponseWriter, req *http.Request) {
	if !r.ready(w) {
		return
	}
	r.mu.Lock()
	j := r.lookupLocked(req.PathValue("id"))
	if j != nil {
		r.requestCancelLocked(j, msgBotRegCanceled)
	}
	r.mu.Unlock()
	if j == nil {
		writeChatopsErr(w, http.StatusNotFound, "not_found", msgBotRegGone)
		return
	}
	r.awaitRun(req.Context(), j)
	r.mu.Lock()
	out := j.view()
	r.mu.Unlock()
	writeJSON(w, out)
}

// runJob 是一次一键创建的后台协程：等平台返回凭证，再保存通道。
// 链接只往 qr 送一次（SDK 本来也只给一次）；没给链接就结束时，先写好状态再关上 qr，开始接口按状态回应。
// 知道结果、写好随后的状态（终态或 saving）以后关上 ran。
func (r *botRegistrar[T]) runJob(ctx context.Context, j *botReg, qr chan<- botRegQR) {
	defer r.jobs.Done()
	defer j.cancel()

	var once sync.Once
	noLink := func() { once.Do(func() { close(qr) }) }
	a, err := r.run(ctx, func(url string, expireIn int) {
		once.Do(func() { qr <- botRegQR{url: url, expireIn: expireIn} })
	})
	if a == nil && err == nil {
		err = errors.New("未返回机器人凭证")
	}
	if err != nil {
		r.mu.Lock()
		if j.state == botRegPending {
			state, msg := r.outcome(err)
			if state == botRegCanceled && j.cancelMsg != "" {
				msg = j.cancelMsg
			}
			r.endLocked(j, state, msg)
		}
		state, msg := j.state, j.message
		r.mu.Unlock()
		close(j.ran)
		noLink()
		j.logf(false, "结束 id=%s state=%s message=%q", shortRegID(j.id), state, msg)
		return
	}

	// 平台已发放凭据：之后的取消与「被新的取代」都不再影响它，丢掉凭据反而留下一个没人管的机器人
	r.mu.Lock()
	late := j.state != botRegPending || j.cancelMsg != "" || r.cur != j
	j.state, j.message, j.endedAt = botRegSaving, "", time.Time{}
	if r.appID != nil {
		j.appID = r.appID(a)
	}
	r.mu.Unlock()
	close(j.ran)
	noLink()
	if late {
		j.logf(false, "id=%s 已经要求取消，但平台已经发放凭证，照常建完通道", shortRegID(j.id))
	}

	saveCtx, cancelSave := context.WithTimeout(context.WithoutCancel(ctx), r.saveTimeout)
	defer cancelSave()
	state, msg, confID := r.persist(saveCtx, j, a)
	var zero T
	*a = zero

	r.mu.Lock()
	r.endLocked(j, state, msg)
	j.confID = confID
	r.mu.Unlock()
	j.logf(state != botRegDone, "结束 id=%s state=%s app_id=%s conf_id=%d message=%q", shortRegID(j.id), state, j.appID, confID, msg)
}

// newBotRegID 是 16 字节的随机编号（hex）。crypto/rand.Read 从 Go 1.24 起不返回错误。
func newBotRegID() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

// shortRegID 是日志里写的编号前 8 位：够对上同一次的开始与结束。
func shortRegID(id string) string { return id[:8] }

// regLogger 取开始这一刻的日志器（后台协程不再读全局变量）。日志写状态、App ID 与通道编号，
// 不写链接（带一次性的 user_code）与 App Secret。
func regLogger(channel string) func(warn bool, format string, args ...any) {
	l := global.GetSloggerSafe()
	prefix := "[" + channel + "一键创建] "
	return func(warn bool, format string, args ...any) {
		if l == nil {
			return
		}
		if warn {
			l.Warnf(prefix+format, args...)
			return
		}
		l.Infof(prefix+format, args...)
	}
}
