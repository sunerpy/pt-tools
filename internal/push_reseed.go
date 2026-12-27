package internal

import (
	"cmp"
	"context"
	"fmt"
	"strings"
	"sync"
	"time"

	"gorm.io/gorm"

	"github.com/sunerpy/pt-tools/core"
	"github.com/sunerpy/pt-tools/global"
	"github.com/sunerpy/pt-tools/thirdpart/downloader/qbit"
)

// 推送前辅种（#933）：RSS、等免费、订阅推送新种子以前，先在下载器里找同一个种子，或者文件完全相同、已经下完的种子；
// 找到时不再下载，把新种子加进数据所在的那台下载器辅种（暂停加入、校验到 100% 才开始做种）。刷流只查不辅种：别处已有时不收；
// 网页手动推送先只看（PreviewPushReseed），用户选了改为辅种再推一次（ReseedCheckForce）。
// 查找与建任务在 internal/reseed，由 cmd 用 SetPushReseeder 接上；没接上、设置里没开时推送和以前完全一样。

// ReseedCheckMode 是一次推送要不要先查推送前辅种。
type ReseedCheckMode string

const (
	// ReseedCheckOff 不查，推送和以前完全一样
	ReseedCheckOff ReseedCheckMode = ""
	// ReseedCheckAuto 命中就辅种（RSS、等免费、订阅）
	ReseedCheckAuto ReseedCheckMode = "auto"
	// ReseedCheckSkip 只查不辅种：同一个种子在别处、有文件完全相同的种子（已经下完的，或者还在下载、排队、校验中的；
	// 暂停、停止的不算）或者已有进行中的辅种任务时不推（刷流：别处已有的数据不用再刷）
	ReseedCheckSkip ReseedCheckMode = "skip"
	// ReseedCheckAsk 只看不动（网页手动推送先问用户，见 PreviewPushReseed）：找到同一个种子、文件完全相同的种子
	// （同 ReseedCheckSkip）或者进行中的辅种任务时报出来，不建任务、不等、不写记录；选的下载器里都已经有这个种子时
	// 不报（照常推送会报已经有了）。现读种子列表（读不完的那台用缓存里最近一次读到的）。推送请求里设它等于不查
	ReseedCheckAsk ReseedCheckMode = "ask"
	// ReseedCheckForce 是用户选了改为辅种（网页手动推送）：带了先问时报出的原种子（PushReseedQuery.Chosen）时只核对它
	// （按那台下载器的种子列表认它，缓存期里就是先问时读的那份；再问那台有没有新种子、读它的文件列表：还在、下完了、
	// 文件完全相同），不重新挑；
	// 没带时在文件完全相同、已经下完的种子里挑。同一个种子在别的下载器里时不推。不等原种子；核对不上、都没有时这次不推
	// （reseed_missed），不会照常下载
	ReseedCheckForce ReseedCheckMode = "force"
)

// PushReseedAction 是推送前辅种查到的结果。
type PushReseedAction string

const (
	// PushReseedNone 是没找到（或者没开）：照常推送
	PushReseedNone PushReseedAction = ""
	// PushReseedElsewhere 是同一个种子已经在别的下载器里：不推送
	PushReseedElsewhere PushReseedAction = "elsewhere"
	// PushReseedQueued 是已经转为辅种（新建，或者已有进行中的辅种任务）：这次不推送
	PushReseedQueued PushReseedAction = "queued"
	// PushReseedWaiting 是文件完全相同的原种子还没下完，在等它
	PushReseedWaiting PushReseedAction = "waiting"
	// PushReseedSameData 是只查不辅种（ReseedCheckSkip）时下载器里已有这份数据：不推送
	PushReseedSameData PushReseedAction = "same_data"
	// PushReseedFound 是只看（ReseedCheckAsk）时找到了文件完全相同的种子（SourceComplete 是它下完了没有）
	PushReseedFound PushReseedAction = "found"
)

// PushReseedQuery 是推送前辅种要查的种子。
type PushReseedQuery struct {
	Mode ReseedCheckMode
	// Source 是推送入口（AdmissionPolicy.SourceKind）：设置里没选的入口不查
	Source string
	// SiteID、TorrentID 是种子记录的键（RSS 的 TorrentID 是条目 GUID）；DetailID 是站内编号，为空时用 TorrentID
	SiteID, TorrentID, DetailID string
	Title, Category, Tags       string
	// InfoHash 是新种子的 info hash（小写）
	InfoHash    string
	TorrentData []byte
	// TargetDownloaderIDs 是这次推送原本的下载器：查同一个种子时不看它们，挑文件相同的种子时它们里的优先
	TargetDownloaderIDs []uint
	// WaitHours 是最多等原种子下完几个小时
	WaitHours int
	// Chosen 是改为辅种（ReseedCheckForce）时用户在弹窗里同意的那个原种子（先问时报出的）；为空时自己挑
	Chosen *PushReseedSource
	// OnEnqueue 在新建任务的事务里登记种子，确保任务一旦可见就有 H&R 保护。只看、不建任务时不调用。
	OnEnqueue func(tx *gorm.DB) error
}

// PushReseedSource 认一个原种子：所在的下载器与它的 info hash（网页先问时报出，用户选了改为辅种时带回来）。
type PushReseedSource struct {
	DownloaderID uint
	Hash         string
}

// PushReseedResult 是推送前辅种的结果。
type PushReseedResult struct {
	Action PushReseedAction
	// DownloaderID、DownloaderName 是命中的那台下载器（数据或同一个种子所在的）
	DownloaderID   uint
	DownloaderName string
	// SourceName、SourceHash 是文件相同的原种子（SourceHash 只在只看找到了时有，改为辅种时带回来）
	SourceName string
	SourceHash string
	JobID      uint
	// Created 是这次新建了辅种任务（cmd 据此让转移后台马上跑一轮）
	Created bool
	// SourceComplete、SourceProgress 是只看（ReseedCheckAsk）时找到的原种子下完了没有、进度（0–1）
	SourceComplete bool
	SourceProgress float64
	// Message 是给日志、种子记录的 last_error 与页面的中文说明，不含地址与密钥
	Message string
}

// PushReseedKey 认一个种子的推送前辅种状态：站点加 info hash 或种子记录的编号。
type PushReseedKey struct{ Site, Hash, TorrentID string }

// PushReseedState 是一个种子推送前辅种现在的情况。
type PushReseedState struct {
	// Result 是空串（没有记录）、active（辅种任务进行中）、waiting（在等原种子下完）、done（辅种成功）、failed（没成）
	Result string
	// Ready 只对 waiting 有意义：原种子下完了、不在了，或者等到期了，可以再推一次
	Ready          bool
	DownloaderID   uint
	DownloaderName string
	Message        string
	// Origin 是记录的来源：空串是 IYUU 辅种，推送前辅种是推送的入口（SourceKind*）
	Origin string
	// WaitUntil 是等原种子下完最晚等到的时间（等过才有；结束了以后也留着）
	WaitUntil *time.Time
}

// Pending 报告这个种子的推送前辅种还没有结果：辅种任务进行中，或者还在等原种子下完。这期间不用再下种子文件、不用再推。
func (s PushReseedState) Pending() bool {
	return s.Result == "active" || (s.Result == "waiting" && !s.Ready)
}

// PreviewPushReseed 只看这个种子能不能改为辅种（网页手动推送先问用户，#933）：不建任务、不等、不写记录。
// q.InfoHash 为空时按 q.TorrentData 算；没接上时是零值（照常推送）。
func PreviewPushReseed(ctx context.Context, q PushReseedQuery) (PushReseedResult, error) {
	r := pushReseeder()
	if r == nil {
		return PushReseedResult{}, nil
	}
	if q.InfoHash == "" {
		h, err := qbit.ComputeTorrentHash(q.TorrentData)
		if err != nil {
			return PushReseedResult{}, fmt.Errorf("种子文件无法解析: %w", err)
		}
		q.InfoHash = strings.ToLower(h)
	}
	q.Mode = ReseedCheckAsk
	return r.CheckPushReseed(ctx, q)
}

// PushReseeder 是推送前辅种的实现（internal/reseed）。
type PushReseeder interface {
	CheckPushReseed(ctx context.Context, q PushReseedQuery) (PushReseedResult, error)
	PushReseedState(ctx context.Context, k PushReseedKey) PushReseedState
}

var (
	pushReseederMu sync.RWMutex
	pushReseederR  PushReseeder
)

// SetPushReseeder 登记推送前辅种（启动时由 cmd 接上；为 nil 时推送前不查）。
func SetPushReseeder(r PushReseeder) {
	pushReseederMu.Lock()
	defer pushReseederMu.Unlock()
	pushReseederR = r
}

func pushReseeder() PushReseeder {
	pushReseederMu.RLock()
	defer pushReseederMu.RUnlock()
	return pushReseederR
}

// pushListForgetter 是推送前辅种的可选能力：推送成功加进一个种子以后，让那台下载器的种子列表缓存失效，
// 下一次检查（例如紧接着的另一个刷流任务）现读，看得到刚加的这份数据。
type pushListForgetter interface {
	ForgetPushList(downloaderID uint)
}

// ForgetPushList 让推送前辅种下一次现读这台下载器的种子列表（往它里面加了种子以后调用，包括下载器页面直接加的）；
// 没接上或不支持时什么也不做。
func ForgetPushList(downloaderID uint) {
	if f, ok := pushReseeder().(pushListForgetter); ok {
		f.ForgetPushList(downloaderID)
	}
}

// pushReseedSourceChecker 是推送前辅种的可选能力：这个入口现在查不查推送前辅种（设置开着、来源里选了它）。
type pushReseedSourceChecker interface {
	PushReseedEnabled(ctx context.Context, source string) bool
}

// PushReseedEnabledFor 报告这个入口现在查不查推送前辅种：没接上时为假；接上了、但说不清（不支持）时为真。
func PushReseedEnabledFor(ctx context.Context, source string) bool {
	r := pushReseeder()
	if r == nil {
		return false
	}
	if c, ok := r.(pushReseedSourceChecker); ok {
		return c.PushReseedEnabled(ctx, source)
	}
	return true
}

// PushReseedStateOf 是一个种子推送前辅种现在的情况；没接上时返回零值。
func PushReseedStateOf(ctx context.Context, k PushReseedKey) PushReseedState {
	r := pushReseeder()
	if r == nil {
		return PushReseedState{}
	}
	return r.PushReseedState(ctx, k)
}

// pushReseedMaxWaitHours 是最多等原种子下完几个小时。
const pushReseedMaxWaitHours = 7 * 24

// PushReseedWaitHours 是等原种子下完最多等几个小时：按全局设置的「暂存种子保留时长」，没设置时 24 小时，最多 7 天。
func PushReseedWaitHours() int {
	h := 0
	if global.GlobalDB != nil {
		if gl, err := core.NewConfigStore(global.GlobalDB).GetGlobalOnly(); err == nil {
			h = gl.RetainHours
		}
	}
	if h <= 0 {
		h = 24
	}
	return min(h, pushReseedMaxWaitHours)
}

// pushReseedStep 在 pushTorrent 里、写种子记录与磁盘闸门以前查推送前辅种（不在 PushMutex 里）。
// done 为真时推送到此为止，按返回的结果；为假时照常推送。都不加推送的重试次数。
func pushReseedStep(ctx context.Context, target pushTarget, req PushTorrentRequest, hash string) (*PushTorrentResult, bool, error) {
	if req.ReseedCheck == ReseedCheckOff || req.ReseedCheck == ReseedCheckAsk {
		return nil, false, nil
	}
	r := pushReseeder()
	if r == nil {
		if req.ReseedCheck == ReseedCheckForce {
			return &PushTorrentResult{TorrentHash: hash, Status: PushStatusReseedMissed, Message: "推送前辅种没有启动，这次没有推送"}, true, nil
		}
		return nil, false, nil
	}
	targets := []uint{target.ID}
	if len(req.ReseedTargets) > 0 {
		targets = req.ReseedTargets
	}
	q := PushReseedQuery{
		Mode: req.ReseedCheck, Source: req.Policy.SourceKind, SiteID: req.SiteID, TorrentID: req.TorrentID, DetailID: req.DetailID,
		Title: req.Title, Category: req.Category, Tags: req.Tags, InfoHash: hash, TorrentData: req.TorrentData,
		TargetDownloaderIDs: targets, WaitHours: PushReseedWaitHours(), Chosen: req.ReseedSource,
	}
	if !req.KeepRecord && req.ReseedCheck == ReseedCheckForce && req.ManualHR != nil && req.ManualHR.HasHR {
		q.OnEnqueue = func(tx *gorm.DB) error { return upsertPushRecordTx(tx, req, hash, false) }
	}
	res, err := r.CheckPushReseed(ctx, q)
	if err != nil {
		return nil, true, fmt.Errorf("推送前辅种失败: %w", err)
	}
	out := &PushTorrentResult{TorrentHash: hash, Message: res.Message, Reseed: &res}
	switch res.Action {
	case PushReseedElsewhere:
		if err := req.verifyExistingHR(ctx, hash); err != nil {
			return nil, true, err
		}
		out.Success, out.Skipped, out.Status = true, true, PushStatusSkippedElsewhere
	case PushReseedSameData:
		out.Success, out.Skipped, out.Status = true, true, PushStatusSkippedSameData
	case PushReseedQueued:
		// 等免费、订阅这类入口的 H&R、体积、条目要记下来：辅种成了以后按这条记录认种子。写不进去时只记日志、照常回改为辅种：
		// 任务已经建好（或认领了进行中的），报错的话入口会当成推送失败、再去推送（#973 第八轮评审）；辅种收尾时记录不在
		// 会照 IYUU 辅种新建一条
		if q.OnEnqueue != nil && !res.Created {
			if rerr := upsertPushRecordTx(global.GlobalDB.DB, req, hash, true); rerr != nil {
				return nil, true, fmt.Errorf("已有辅种任务，补上 H&R 记录失败: %w", rerr)
			}
		} else if !req.KeepRecord && q.OnEnqueue == nil {
			if err := upsertPushRecord(req, hash); err != nil {
				sLogger().Warnf("[推送前辅种] 改为辅种以后写种子记录失败: site=%s torrent_id=%s: %v", req.SiteID, req.TorrentID, err)
			}
		}
		mergeTorrentExternalIDs(req.SiteID, req.TorrentID, req.IMDbID, req.DoubanID, req.Media)
		out.Status = PushStatusReseedQueued
	case PushReseedWaiting:
		out.Status = PushStatusReseedWaiting
	default:
		if req.ReseedCheck == ReseedCheckForce {
			// 用户选了改为辅种：找不到就不推，不会悄悄照常下载
			out.Status, out.Reseed = PushStatusReseedMissed, nil
			out.Message = cmp.Or(res.Message, "没有找到文件完全相同、已经下完的种子（可能已经删掉、改了位置，或者推送前辅种关掉了），"+
				"这次没有推送；可以选照常下载再推一次")
			return out, true, nil
		}
		return nil, false, nil
	}
	// 只查不辅种（刷流）不写：刷流没有自己的种子记录（推过的已经挡在前面），同一个站内编号的记录是别的入口的，
	// 原因写进刷流自己的运行记录（#933 刷流评审）
	if req.ReseedCheck != ReseedCheckSkip {
		recordPushDiskProtectError(req.SiteID, req.TorrentID, res.Message)
	}
	sLogger().Infof("[推送前辅种] site=%s torrent_id=%s source_kind=%s status=%s: %s",
		req.SiteID, req.TorrentID, req.Policy.SourceKind, out.Status, res.Message)
	return out, true, nil
}
