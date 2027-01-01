// MIT License
// Copyright (c) 2025 pt-tools

package internal

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"github.com/sunerpy/pt-tools/core"
	"github.com/sunerpy/pt-tools/global"
	"github.com/sunerpy/pt-tools/internal/events"
	"github.com/sunerpy/pt-tools/internal/guard"
	"github.com/sunerpy/pt-tools/models"
	v2 "github.com/sunerpy/pt-tools/site/v2"
	"github.com/sunerpy/pt-tools/thirdpart/downloader"
	"github.com/sunerpy/pt-tools/thirdpart/downloader/qbit"
	"github.com/sunerpy/pt-tools/thirdpart/downloader/transmission"
)

// PushTorrentRequest 推送种子请求参数
type PushTorrentRequest struct {
	SiteID      string // 站点ID (如 hdsky, mteam)
	TorrentID   string // 种子ID
	TorrentData []byte // 种子文件数据
	Title       string // 种子标题
	Category    string // 分类
	Tags        string // 标签
	SavePath    string // 保存路径（可选）
	// ForceSavePath 要下载器照 SavePath 放（qBittorrent 另外传 autoTMM=false）：订阅与按条目推送「按条目建子目录」、转移与辅种时用
	ForceSavePath bool
	DownloaderID  uint // 下载器ID
	// Source 写入 TorrentInfo.DownloadSource（如 brush）；为空时是 manual_push。
	Source string
	// Meta 是调用方已经知道的种子信息（刷流从搜索结果里带来）；为空时不覆盖库里已有的值。
	Meta *PushTorrentMeta
	// ManualHR 只有网页搜索的 H&R 信息，不参加免费资格、体积或入场判断。
	ManualHR *ManualPushHR
	// ReuseExistingData 用于转移做种与辅种：数据已经在盘上。强制暂停添加（校验完才开始），
	// 跳过磁盘预留，站点容量闸门照常（辅种记录里的原种子还在这台下载器里时不占容量，见 siteSeedingUsage）；
	// 不写种子记录，成功后由调用方更新。
	ReuseExistingData bool
	// SkipHashCheck 让 qBittorrent 不校验、按完整数据加入（见 downloader.AddTorrentOptions.SkipHashCheck）。
	// 只有辅种任务在设置里开了「辅种跳过校验」时设（#1033）；只和 ReuseExistingData 一起生效，新下载的种子从不跳过
	SkipHashCheck bool
	// IMDbID、DoubanID 是调用方已经知道的外部编号（刷流、订阅从搜索结果带来）；为空的不覆盖库里已有的值。
	IMDbID   string
	DoubanID string
	// Media 是调用方说明的条目（订阅推送、网页上按条目推送）：合法的写进种子记录、覆盖旧值，整理入库按它整理；
	// 为空或不合法时不动库里的值。RSS、刷流、辅种、qB 兼容入口不带
	Media *PushMedia
	// AddPaused 要求以暂停状态添加（qB 兼容入口的 paused/stopped）；下载器本身设成不自动开始时照样暂停。
	AddPaused bool
	// Rename 是加进下载器以后显示的名字（qB 的 rename；Transmission 没有这个选项，忽略）。
	Rename string
	// ContentLayout 是 qBittorrent 加入时用的内容布局（downloader.ContentLayout*）；空的不传，按 qB 设置里的「Torrent 内容布局」。
	// 辅种用：照原种子在下载器里的放法放，文件路径才和原种子一样、能校验到 100%（#933）。Transmission 没有这个选项，一律按原样放
	ContentLayout string
	// UpLimitKBs、DlLimitKBs 是调用方要的限速（KB/s，0 表示不限），和站点设置的限速取更严的。
	UpLimitKBs int
	DlLimitKBs int

	// Policy 是这次推送的入场策略（docs/design/free-expiry-safety.md）。零值是明确的手动推送：不要求免费、不承诺暂停。
	Policy AdmissionPolicy
	// Snapshot 是这次推送依据的资格快照；要求免费时必须是本次尝试取得的（见 CheckAdmission）。
	// 为空时用 Meta 里的优惠信息（只用于记录与是否需要暂停加入，不能当作要求免费的凭据）。
	Snapshot *v2.PromotionSnapshot
	// AdoptExisting：下载器里已经有这个种子时照样记账、按策略登记监控（RSS 暂存推送用）；否则只返回跳过。
	AdoptExisting bool
	// KeepRecord：种子记录由调用方维护（RSS），不覆盖标题、标签、分类与来源。
	KeepRecord bool
	// ReseedCheck 不为空时，推送前先查推送前辅种（#933，见 push_reseed.go）：设置里也开着、这个入口也选了才真的查。
	ReseedCheck ReseedCheckMode
	// ReseedTargets 是推送前辅种当作这次推送目标的下载器（挑原种子时优先这几台，同一个种子在这几台里不算「别处已有」）；
	// 为空时只有 DownloaderID。网页推送选了几台下载器、用户选了改为辅种时是选的全部，和先问时挑的一样
	ReseedTargets []uint
	// ReseedSource 是改为辅种（ReseedCheckForce）时用户在弹窗里同意的原种子（网页先问时报出的）：只核对它，不重新挑
	ReseedSource *PushReseedSource
	// DetailID 是站内种子编号（RSS 的 TorrentID 是条目 GUID）；推送前辅种写进辅种记录，手动重试按它下种子。为空时用 TorrentID
	DetailID string
	// KeepDiskHeadroom 是可以让的推送（刷流）：磁盘空间保护开着时，要在保底之外再留出全局设置的「刷流额外保留空间」，
	// 这一段只给追剧、RSS、手动推送等用（刷流会把保底线上面的空间一直填满）。只差这一段时按空间不足拒绝，不触发紧急清理
	KeepDiskHeadroom bool
	// PathSpace 只用于刷流。按保存路径核算空间，未完成数据也写在这个目录。
	PathSpace bool
	// TakeOverFor 不为空时（追剧用，写追剧的名字），下载器里已经有这个种子、数据在刷流那边（刷流任务在管，或者是刷流种子的辅种）
	// 时从刷流接过来：移到这次的保存路径，改成这次的分类与标签，刷流记录交还，再按这次的策略记账（见 push_takeover.go）。
	// 和别的种子用着同一个文件时不接，推送算没成。为空时照旧只返回跳过（或按 AdoptExisting 记账）
	TakeOverFor string
}

// PushTorrentMeta 是推送时一并写进 TorrentInfo 的种子信息。H&R 与体积会被自动清理的 H&R 保护用到
// （scheduler/cleanup_monitor.go 的 getHRInfoMap 按 has_hr、hr_seed_time_h、torrent_size 判断）。
// IsFree、FreeLevel、FreeEndTime 只在没有 Snapshot 时用来生成记录用的快照。
type PushTorrentMeta struct {
	HRSource    models.HRSource
	SizeBytes   int64
	HasHR       bool
	HRSeedTimeH int
	IsFree      bool
	FreeLevel   string
	FreeEndTime *time.Time
}

// PushMedia 是推送时说明的条目。Type 是 movie 或 tv；Season 是剧集的季（电影不记）。
type PushMedia struct {
	Type   string
	TMDBID int
	Season int
}

// columns 是写进种子记录的三列；条目不合法（类型不对、编号不大于 0）时返回 nil。
func (m *PushMedia) columns() map[string]any {
	if m == nil || m.TMDBID <= 0 || (m.Type != models.MediaKindMovie && m.Type != models.MediaKindTV) {
		return nil
	}
	season := max(m.Season, 0)
	if m.Type == models.MediaKindMovie {
		season = 0
	}
	return map[string]any{"media_type": m.Type, "tmdb_id": m.TMDBID, "media_season": season}
}

// PushTorrentResult 推送种子结果
type PushTorrentResult struct {
	Success     bool
	Skipped     bool // 是否跳过（如已存在）
	TorrentHash string
	Message     string
	// Status 是机器可判定的结果（见 PushStatus*）
	Status PushStatus
	// Reseed 是推送前辅种改了这次推送的结果时查到的情况（数据所在的下载器等），其余时候为空
	Reseed *PushReseedResult
	// TakenOver 是下载器里已经有的这个种子从刷流接了过来（见 PushTorrentRequest.TakeOverFor）：Success、Skipped 也为真
	TakenOver bool
}

// pushTarget 是这次推送的下载器。
type pushTarget struct {
	ID        uint
	Name      string
	AutoStart bool
}

// PushTorrentToDownloader 将种子推送到下载器：资格门禁、磁盘与站点容量闸门、加入、记账与免费结束监控登记都在这里。
// RSS 暂存推送用同一个实现（pushTorrent），只是带着已经连好的下载器。
func PushTorrentToDownloader(ctx context.Context, req PushTorrentRequest) (*PushTorrentResult, error) {
	if global.GlobalDB == nil {
		return nil, errors.New("数据库未初始化")
	}

	// 获取下载器配置
	var dlSetting models.DownloaderSetting
	if err := global.GlobalDB.DB.First(&dlSetting, req.DownloaderID).Error; err != nil {
		return nil, pushTargetError{fmt.Errorf("获取下载器失败: %w", err)}
	}
	if !dlSetting.Enabled {
		return nil, pushTargetError{fmt.Errorf("下载器 %s 未启用", dlSetting.Name)}
	}

	// 下载器实例在门禁放行后才建：每次推送单独建一个，用完关闭，批量推送时不再一路累积会话
	var dl downloader.Downloader
	defer func() {
		if dl != nil {
			_ = dl.Close()
		}
	}()
	connect := func() (downloader.Downloader, error) {
		d, err := newPushDownloader(dlSetting)
		if err != nil {
			return nil, pushTargetError{fmt.Errorf("创建下载器实例失败: %w", err)}
		}
		dl = d
		return d, nil
	}
	return pushTorrent(ctx, pushTarget{ID: dlSetting.ID, Name: dlSetting.Name, AutoStart: dlSetting.AutoStart}, connect, req)
}

// pushTargetError 是「这台下载器推不了」的错误：读不到它的设置、没启用、连不上。换一台推可能就成（网页改为辅种按顺序换下一台）。
type pushTargetError struct{ err error }

func (e pushTargetError) Error() string { return e.err.Error() }
func (e pushTargetError) Unwrap() error { return e.err }

// IsPushTargetError 报告推送的错误出在目标下载器本身（读不到设置、没启用、连不上），不是种子、门禁或推送前辅种的问题。
func IsPushTargetError(err error) bool {
	var t pushTargetError
	return errors.As(err, &t)
}

// notAddedError 是这次推送确定没有把种子加进下载器的错误：预检查报错时没有加入，或者下载器明确说一个都没加。
type notAddedError struct{ err error }

func (e notAddedError) Error() string { return e.err.Error() }
func (e notAddedError) Unwrap() error { return e.err }

// IsPushNotAdded 报告推送的错误说明这次确定没有把种子加进下载器（预检查报错没有加入、下载器明确说一个都没加，或者目标
// 下载器本身不可用）：调用方不用当成「推送报错、种子其实可能加进去了」。等免费据此不把下载器里本来就有的那一份记成自己推的。
// 为假时不说明加进去了（分不清的都算假）。
func IsPushNotAdded(err error) bool {
	var n notAddedError
	return errors.As(err, &n) || errors.Is(err, downloader.ErrAddRejected) || IsPushTargetError(err)
}

// pushTorrent 是推送的唯一实现。connect 在门禁放行后才调用，返回要用的下载器。
func pushTorrent(ctx context.Context, target pushTarget, connect func() (downloader.Downloader, error), req PushTorrentRequest) (*PushTorrentResult, error) {
	record := !req.ReuseExistingData
	snap := req.Snapshot
	if snap == nil && req.Meta != nil {
		snap = snapshotFromMeta(req.Meta)
	}

	// 刷流在这次写种子记录以前被拒绝时不写原因：推过的已经挡在前面，同一个站内编号的记录是别的入口（等免费、订阅等）的，
	// 原因写进刷流自己的运行记录（#933 刷流评审）
	recordReject := record && req.Policy.SourceKind != SourceKindBrush
	// 门禁先于连接下载器：被拒绝的推送不用登录下载器
	decision := CheckAdmission(req.Policy, snap, req.Policy.Now())
	if !decision.Allow {
		return rejectPush(req, recordReject, bestEffortHash(req.TorrentData), decision.Status, decision.Reason), nil
	}
	// 承诺到期暂停的推送（到期受监控，或者结束时间不可信、保持暂停）：暂停加入，加入前写推送标记（见 markPushPending）
	pausePromised := decision.Monitor || decision.KeepPaused
	if record {
		hash := bestEffortHash(req.TorrentData)
		// 同一个种子的推送串行：「看别处有没有受监控的加入 → 加入 → 记账」整段不和另一次推送交错，
		// 否则两边都看不到对方、各加一份，后写的记账盖掉先写的，被盖掉的那一处没有监控
		unlock := placementLocks.lock(req.SiteID + "|" + cmp.Or(hash, "id:"+req.TorrentID))
		defer unlock()
		if other := monitoredElsewhere(req.SiteID, req.TorrentID, hash, target.ID); other != "" {
			return rejectPush(req, recordReject, hash, PushStatusRejectedPlacement,
				fmt.Sprintf("这个种子已在下载器 %s 里并受免费结束监控，不再推到另一个下载器", other)), nil
		}
	}

	dl, err := connect()
	if err != nil {
		return nil, err
	}
	torrentHash, err := qbit.ComputeTorrentHash(req.TorrentData)
	if err != nil {
		return nil, fmt.Errorf("计算种子哈希失败: %w", err)
	}

	// 检查种子是否已存在于下载器中
	exists, err := dl.CheckTorrentExists(torrentHash)
	if err != nil {
		if req.AdoptExisting || (record && pausePromised) {
			// 查不清下载器里有没有就不加。RSS 暂存推送：可能已经加过、只差记账，文件留到下一轮。承诺到期暂停的推送：种子其实已经在
			// 下载器里、加入又按报错返回时（qBittorrent 5.2 以前重复加入回 Fails.），推送标记写下的这一次的到期策略留在那一份的
			// 记录上，对账把它当受监控的管：原来不受到期监控、免费期已过的会被马上暂停或删掉（#986 第 5 轮评审）
			return nil, notAddedError{fmt.Errorf("检查种子存在失败: %w", err)}
		}
		sLogger().Warnf("检查种子存在失败: %v", err)
	}
	if exists && (req.ReseedCheck == ReseedCheckAuto || req.ReseedCheck == ReseedCheckForce) {
		// 推送前辅种（#933）的任务正在把这个种子加进这台下载器（暂停加入，校验到 100% 才开始做种）：不当成已经有了、
		// 不认领（数据就在目标下载器里时会这样）；辅种撤回以后照常推送。只查不辅种（刷流）、只看（推送请求里等于不查）
		// 不看：它们不改为辅种，下载器里已有就照旧是已经有了（跳过这个种子；回 reseed_queued 刷流会当成推送被拒绝、
		// 停下这一轮）
		key := PushReseedKey{Site: req.SiteID, Hash: torrentHash, TorrentID: cmp.Or(req.DetailID, req.TorrentID)}
		if st := PushReseedStateOf(ctx, key); st.Result == "active" && st.DownloaderID == target.ID {
			if req.ReseedCheck == ReseedCheckForce && req.ManualHR != nil && req.ManualHR.HasHR {
				if rerr := upsertPushRecordTx(global.GlobalDB.DB, req, torrentHash, true); rerr != nil {
					return nil, fmt.Errorf("已有辅种任务，补上 H&R 记录失败: %w", rerr)
				}
			}
			msg := cmp.Or(st.Message, "已在下载器 "+target.Name+" 里辅种，这次没有推送")
			return &PushTorrentResult{
				TorrentHash: torrentHash, Status: PushStatusReseedQueued, Message: msg,
				Reseed: &PushReseedResult{Action: PushReseedQueued, DownloaderID: st.DownloaderID, DownloaderName: st.DownloaderName, Message: msg},
			}, nil
		}
	}
	if exists {
		if req.TakeOverFor != "" && record {
			if res, handled := takeOverBrush(ctx, dl, target, req, torrentHash, snap, decision); handled {
				return res, nil
			}
		}
		if req.AdoptExisting && record {
			return adoptExistingTorrent(ctx, dl, target, req, torrentHash, snap, decision, addedByEarlierAttempt(dl, req, target, torrentHash))
		}
		sLogger().Infof("[PushTorrent] 种子已存在于下载器中，跳过: site=%s, id=%s, hash=%s, downloader=%s",
			req.SiteID, req.TorrentID, torrentHash, target.Name)
		if herr := req.verifyExistingHR(ctx, torrentHash); herr != nil {
			return nil, herr
		}
		// 只更新已有的记录：没有记录说明不是经 pt-tools 推送的，不为编号新建一条
		mergeTorrentExternalIDs(req.SiteID, req.TorrentID, req.IMDbID, req.DoubanID, req.Media)
		return &PushTorrentResult{
			Success:     true,
			Skipped:     true,
			TorrentHash: torrentHash,
			Message:     "种子已存在于下载器中",
			Status:      PushStatusDuplicate,
		}, nil
	}

	// 推送前辅种（#933）：同一个种子在别的下载器里就不推；有文件完全相同、已下完的种子就改为辅种。不在 PushMutex 里
	if record && req.ReseedCheck != ReseedCheckOff {
		if res, done, rerr := pushReseedStep(ctx, target, req, torrentHash); rerr != nil || done {
			return res, rerr
		}
	}

	// 分享率保护（internal/guard）：站点已触发时不新增下载。在推送前辅种（不产生下载）之后、磁盘与站点容量闸门（PushMutex）
	// 之前取这个站点的读锁，一直持到加入下载器返回、按设置开始下载以后：触发要等读锁放开才能改状态，已经过了这里的加入
	// 一定在触发以前加完，触发后的暂停扫描看得到它们。转移与辅种复用盘上的数据、不产生下载，不拦。
	// 锁的顺序是删除锁 → 保护读锁 → PushMutex：持着读锁时不再拿删除锁，也不对同一个站点再取读锁
	releaseGuard := func() {}
	if record {
		rel, gerr := guard.Default().Hold(req.SiteID)
		if gerr != nil {
			return rejectPush(req, recordReject, torrentHash, PushStatusBlockedByGuard, GuardBlockedMessage(req.SiteID)), nil
		}
		releaseGuard = rel
		defer rel()
	}

	// 创建或更新数据库记录（RSS 维护的记录不覆盖标题、标签与来源）。免费资格只在加入成功后写：被拒绝的尝试不改资格字段
	if record && !req.KeepRecord {
		if rerr := upsertPushRecord(req, torrentHash); rerr != nil {
			return nil, rerr
		}
	}
	// 外部编号与条目不放进上面的更新列：不带它们的推送（手动、ChatOps）不能清掉已有的值
	mergeTorrentExternalIDs(req.SiteID, req.TorrentID, req.IMDbID, req.DoubanID, req.Media)

	// 构建添加选项。承诺到期暂停的一律先暂停加入：监控记账成功以后才开始，结束时间不可信的就不自动开始
	opts := downloader.AddTorrentOptions{
		AddAtPaused:      !target.AutoStart || req.ReuseExistingData || req.AddPaused || pausePromised,
		SavePath:         req.SavePath,
		ForceSavePath:    (req.ForceSavePath || req.PathSpace) && req.SavePath != "",
		DirectToSavePath: req.PathSpace,
		Category:         req.Category,
		Tags:             req.Tags,
		SkipHashCheck:    req.SkipHashCheck && req.ReuseExistingData,
	}
	startAfter := decision.Monitor && target.AutoStart && !req.AddPaused && !req.ReuseExistingData
	if name := strings.TrimSpace(req.Rename); name != "" {
		setAdvanceOption(&opts, "rename", name)
	}
	if layout := req.ContentLayout; layout != "" {
		setAdvanceOption(&opts, "contentLayout", layout)
		// qBittorrent 4.3.2 以前只认 root_folder（建不建顶层文件夹）；之后的版本不读它
		setAdvanceOption(&opts, "root_folder", strconv.FormatBool(layout != downloader.ContentLayoutNoSubfolder))
	}

	// 按站点应用速度限制（从 SiteSetting 读取），调用方另给了限速时取更严的
	applySiteSpeedLimits(&opts, req.SiteID)
	opts.UploadSpeedLimitKBs = stricterLimit(opts.UploadSpeedLimitKBs, req.UpLimitKBs)
	opts.DownloadSpeedLimitKBs = stricterLimit(opts.DownloadSpeedLimitKBs, req.DlLimitKBs)

	glOnly, glErr := core.NewConfigStore(global.GlobalDB).GetGlobalOnly()
	// 磁盘保护预检（修复 Issue #299）：
	// effective_free = client_free - in_flight_pending - pre_reserved
	// gate           = effective_free - thisTorrentSize >= threshold
	// 用全局互斥锁串行化整个 check + Reserve + push 临界区。pre_reserved 只算还没出现在下载器里的推送（见 PendingForGate）。
	var pushTorrentSize int64
	releaseReservation := func() {}
	// unlockPush 放开下面拿的全局推送锁（没拿时什么也不做，可以重复调用）：下载器说原来就有这个种子时提前放开，
	// 再去接管或记账；记账写成以后也放开，开始并确认（最多几秒）不占着它
	unlockPush := func() {}
	defer func() { unlockPush() }()
	// 保底可能被设为 0，刷流仍须留出额外空间。其他推送只看保底，复用已有数据不再占用空间。
	minGB := max(glOnly.CleanupMinDiskSpaceGB, 0)
	var headroomGB float64
	if req.KeepDiskHeadroom {
		headroomGB = max(glOnly.BrushDiskHeadroomGB, 0)
	}
	diskProtectOn := record && glErr == nil && glOnly.CleanupDiskProtect && (minGB > 0 || headroomGB > 0)
	if req.PathSpace {
		if !record || req.Policy.SourceKind != SourceKindBrush || !req.KeepDiskHeadroom {
			return rejectPush(req, false, torrentHash, PushStatusRejectedDisk, "按目录检查空间只适用于刷流加种"), nil
		}
		diskProtectOn = true
		mu := PushMutex()
		mu.Lock()
		unlockPush = sync.OnceFunc(mu.Unlock)
		pushTorrentSize, _ = qbit.ComputeTorrentSize(req.TorrentData)
		var rejected *PushTorrentResult
		releaseReservation, rejected = reserveBrushPath(ctx, dl, target, req, torrentHash, pushTorrentSize)
		if rejected != nil {
			return rejected, nil
		}
	} else if diskProtectOn {
		mu := PushMutex()
		mu.Lock()
		unlockPush = sync.OnceFunc(mu.Unlock)

		freeSpace, spaceErr := dl.GetClientFreeSpace(ctx)
		if spaceErr != nil {
			sLogger().Warnf("[磁盘保护] %s: 获取磁盘空间失败，磁盘保护启用故拒绝推送: %v", target.Name, spaceErr)
			return &PushTorrentResult{
				Success:     false,
				TorrentHash: torrentHash,
				Message:     fmt.Sprintf("无法读取磁盘空间，已拒绝推送: %v", spaceErr),
				Status:      PushStatusRejectedDisk,
			}, nil
		}

		pendingBytes, pendingErr := PendingForGate(ctx, dl, target.Name)
		if pendingErr != nil {
			// fail-closed：读不到下载中任务的待占用空间时，可用空间会被高估这部分体积
			sLogger().Warnf("[磁盘保护] %s: 查询下载中任务的待占用空间失败，磁盘保护启用故拒绝推送: %v", target.Name, pendingErr)
			return &PushTorrentResult{
				Success:     false,
				TorrentHash: torrentHash,
				Message:     fmt.Sprintf("无法读取下载中任务的待占用空间，已拒绝推送: %v", pendingErr),
				Status:      PushStatusRejectedDisk,
			}, nil
		}
		budget := GetDiskBudget()
		effectiveFreeBytes := freeSpace - pendingBytes - budget.Reserved()
		if effectiveFreeBytes < 0 {
			effectiveFreeBytes = 0
		}
		if size, sizeErr := qbit.ComputeTorrentSize(req.TorrentData); sizeErr == nil {
			pushTorrentSize = size
		}
		if pushTorrentSize <= 0 && req.Meta != nil && req.Meta.SizeBytes > 0 {
			pushTorrentSize = req.Meta.SizeBytes
		}
		minBytes, headroomBytes := int64(minGB*gibiByte), int64(headroomGB*gibiByte)
		effGB := float64(effectiveFreeBytes) / (1024 * 1024 * 1024)
		tGB := float64(pushTorrentSize) / (1024 * 1024 * 1024)
		freeGB := float64(freeSpace) / (1024 * 1024 * 1024)
		pendingGB := float64(pendingBytes) / (1024 * 1024 * 1024)
		reservedGB := float64(budget.Reserved()) / (1024 * 1024 * 1024)
		switch {
		case minBytes > 0 && effectiveFreeBytes <= minBytes:
			sLogger().Warnf("[磁盘保护] %s: 磁盘空间不足 (qBit可用 %.1f GB - 下载中待占用 %.1f GB - 本进程预留 %.1f GB = 有效 %.1f GB <= 保底 %.1f GB)，暂停推送: site=%s, id=%s",
				target.Name, freeGB, pendingGB, reservedGB, effGB, minGB, req.SiteID, req.TorrentID)
			recordPushDiskProtectError(req.SiteID, req.TorrentID, "磁盘空间不足，暂停推送")
			// 让自动删种提前开始一轮（只在打开了「空间低于下限时紧急清理」时）
			if glOnly.CleanupEnabled && glOnly.CleanupEmergency {
				events.Publish(events.Event{Type: events.DiskSpaceLow, Source: "push", At: time.Now()})
			}
			return &PushTorrentResult{
				Success:     false,
				TorrentHash: torrentHash,
				Message:     fmt.Sprintf("磁盘空间不足 (有效 %.1f GB <= %.1f GB)，暂停推送", effGB, minGB),
				Status:      PushStatusRejectedDisk,
			}, nil
		case headroomBytes > 0 && effectiveFreeBytes <= minBytes+headroomBytes:
			// 只是没到刷流该停的线：空间没低于保底，不触发紧急清理
			msg := fmt.Sprintf("有效空间 %.1f GB，刷流要在保底 %.1f GB 之外再留 %.1f GB 给追剧等推送，暂停加种",
				effGB, minGB, headroomGB)
			sLogger().Infof("[磁盘保护] %s: %s: site=%s, id=%s", target.Name, msg, req.SiteID, req.TorrentID)
			recordPushDiskProtectError(req.SiteID, req.TorrentID, msg)
			return &PushTorrentResult{
				Success:     false,
				TorrentHash: torrentHash,
				Message:     msg,
				Status:      PushStatusRejectedDisk,
			}, nil
		case pushTorrentSize <= 0:
			sLogger().Warnf("[磁盘保护] %s: 种子大小未知但有效空间高于保底线，放行推送: site=%s, id=%s", target.Name, req.SiteID, req.TorrentID)
		case headroomBytes > 0 && effectiveFreeBytes-pushTorrentSize < minBytes+headroomBytes:
			msg := fmt.Sprintf("种子体积 %.1f GB、有效空间 %.1f GB，放进去以后会低于保底 %.1f GB 加刷流额外保留 %.1f GB，已跳过",
				tGB, effGB, minGB, headroomGB)
			sLogger().Infof("[磁盘保护] %s: %s: site=%s, id=%s", target.Name, msg, req.SiteID, req.TorrentID)
			recordPushDiskProtectError(req.SiteID, req.TorrentID, msg)
			return &PushTorrentResult{
				Success:     false,
				TorrentHash: torrentHash,
				Message:     msg,
				Status:      PushStatusRejectedTooLarge,
			}, nil
		case effectiveFreeBytes-pushTorrentSize < minBytes:
			sLogger().Warnf("[磁盘保护] %s: 种子体积 %.1f GB 超过当前可用空间 %.1f GB (有效 - 种子 < 保底 %.1f GB)，已跳过: site=%s, id=%s",
				target.Name, tGB, effGB, minGB, req.SiteID, req.TorrentID)
			recordPushDiskProtectError(req.SiteID, req.TorrentID,
				fmt.Sprintf("种子体积 %.1f GB 超过当前可用空间 %.1f GB，已跳过", tGB, effGB))
			return &PushTorrentResult{
				Success:     false,
				TorrentHash: torrentHash,
				Message:     fmt.Sprintf("种子体积 %.1f GB 超过当前可用空间 %.1f GB，已跳过", tGB, effGB),
				Status:      PushStatusRejectedTooLarge,
			}, nil
		default:
			releaseReservation = budget.ReserveTorrent(target.Name, torrentHash, pushTorrentSize)
		}
	}
	release := func() { releaseReservation() }

	// 站点容量闸门（Issue #405）：超过该站点 SeedingCapacityGB 上限则拒绝推送。
	// 接在 disk-protect 之后、AddTorrentFileEx 之前；disk-protect 关闭时本闸门自行加锁。
	if capGB := siteSeedingCapacityGB(req.SiteID); capGB > 0 {
		if !diskProtectOn {
			mu := PushMutex()
			mu.Lock()
			unlockPush = sync.OnceFunc(mu.Unlock)
		}
		capSize := pushTorrentSize
		if capSize == 0 {
			if size, sizeErr := qbit.ComputeTorrentSize(req.TorrentData); sizeErr == nil {
				capSize = size
			}
		}
		if capSize <= 0 && req.Meta != nil && req.Meta.SizeBytes > 0 {
			capSize = req.Meta.SizeBytes
		}
		usage, usedErr := siteSeedingUsage(ctx, req.SiteID, dl, torrentHash)
		if usedErr != nil {
			sLogger().Warnf("[站点容量] %s: 获取站点做种总量失败，容量限制启用故拒绝推送: %v", req.SiteID, usedErr)
			release()
			recordPushDiskProtectError(req.SiteID, req.TorrentID, fmt.Sprintf("无法读取站点做种总量，已拒绝推送: %v", usedErr))
			return &PushTorrentResult{
				Success:     false,
				TorrentHash: torrentHash,
				Message:     fmt.Sprintf("无法读取站点做种总量，已拒绝推送: %v", usedErr),
				Status:      PushStatusRejectedCapacity,
			}, nil
		}
		capBytes, used := int64(capGB*gibiByte), usage.used
		if req.ReuseExistingData && usage.sharedSource != "" {
			// 辅种：和下载器里的原种子共用数据，加进去不多占空间，也不计入站点做种总量
			sLogger().Infof("[站点容量] %s: 辅种的种子与下载器里的 %s 共用数据，不占站点做种容量: id=%s",
				req.SiteID, usage.sharedSource, req.TorrentID)
		} else if used+capSize > capBytes {
			usedGB := float64(used) / gibiByte
			tGB := float64(capSize) / gibiByte
			sLogger().Warnf("[站点容量] %s: 超过容量上限 (当前做种 %.1f GB + 本次种子 %.1f GB > 上限 %.1f GB)，跳过推送: id=%s",
				req.SiteID, usedGB, tGB, capGB, req.TorrentID)
			release()
			msg := fmt.Sprintf("站点容量已满 (当前 %.1f GB + 种子 %.1f GB > %.1f GB)", usedGB, tGB, capGB)
			recordPushDiskProtectError(req.SiteID, req.TorrentID, msg)
			return &PushTorrentResult{
				Success:     false,
				TorrentHash: torrentHash,
				Message:     msg,
				Status:      PushStatusRejectedCapacity,
			}, nil
		}
	}

	// 等锁、读空间的工夫可能跨过免费边界：真正加入前再看一次，跨过了就归还预留、拒绝
	if req.Policy.RequireFree {
		if again := CheckAdmission(req.Policy, snap, req.Policy.Now()); !again.Allow {
			release()
			return rejectPush(req, record, torrentHash, again.Status, again.Reason), nil
		}
	}

	// 承诺到期暂停的推送：加入前写下标记（下载器、策略与快照），加入后记账失败时对账能找回任务。
	// 加入失败、或者下载器说原来就有时，标记改过的列按 undo 写回去（见 markerUndoColumns）
	var undo map[string]any
	if record && pausePromised {
		undo = markerUndoColumns(req.SiteID, req.TorrentID, snap)
		if markErr := markPushPending(req, target, torrentHash, snap); markErr != nil {
			release()
			return nil, fmt.Errorf("写入推送标记失败: %w", markErr)
		}
	}

	// 已知有 H&R 的手动推送：下载器收下以后、记账以前进程中断，自动清理也要能保护它。
	if record && req.ManualHR != nil && req.ManualHR.HasHR {
		res := global.GlobalDB.DB.Model(&models.TorrentInfo{}).
			Where("site_name = ? AND torrent_id = ? AND hr_unverified = ? AND COALESCE(has_hr, 0) = 0", req.SiteID, req.TorrentID, false).
			UpdateColumn("hr_unverified", true)
		if res.Error != nil {
			release()
			return nil, fmt.Errorf("写入 H&R 保护失败: %w", res.Error)
		}
		if res.RowsAffected > 0 {
			if undo == nil {
				undo = map[string]any{}
			}
			undo["hr_unverified"] = false
		}
	}

	// 推送种子到下载器
	// 下载器支持按 ctx 添加时用它：调用方的超时、关闭时的取消能让上传停下
	var result downloader.AddTorrentResult
	if ca, ok := dl.(downloader.ContextAdder); ok {
		result, err = ca.AddTorrentFileExContext(ctx, req.TorrentData, opts)
	} else {
		result, err = dl.AddTorrentFileEx(req.TorrentData, opts)
	}
	// 推送前辅种缓存的这台下载器的种子列表里没有刚加的这个：下一次检查（例如紧接着的另一个刷流任务）现读。报错时也丢：
	// 响应超时但其实加进去了（#933 刷流评审）
	ForgetPushList(target.ID)
	if err != nil {
		// 推送失败：归还预留配额，避免 budget 永久占用。标记留着：响应超时但其实加进去了时，对账按哈希找回（任务是暂停加入的）。
		// 下载器明确说一个都没加的（qBittorrent 的 Fails.：种子无效或已经在下载器里；Transmission 回失败结果）同 !Success：
		// 标记改过的列写回去，不留给对账（不然对账把下载器里本来就有的那一份按这一次的策略管，#986 第 6 轮评审）
		release()
		rejected := errors.Is(err, downloader.ErrAddRejected)
		// 更新推送失败状态
		if record {
			cols := map[string]any{
				"last_error":  err.Error(),
				"retry_count": gorm.Expr("retry_count + 1"),
			}
			if rejected {
				maps.Copy(cols, undo)
			}
			_ = global.GlobalDB.DB.Model(&models.TorrentInfo{}).
				Where("site_name = ? AND torrent_id = ?", req.SiteID, req.TorrentID).
				Updates(cols)
		}
		return nil, fmt.Errorf("推送种子失败: %w", err)
	}

	if !result.Success {
		// 业务层失败也需要归还预留。
		release()
		errMsg := fmt.Sprintf("%v", result.Message)
		if record {
			cols := map[string]any{
				"last_error":      errMsg,
				"retry_count":     gorm.Expr("retry_count + 1"),
				"push_pending_at": nil,
			}
			// 没有加进去：推送标记改过的列写回去
			maps.Copy(cols, undo)
			_ = global.GlobalDB.DB.Model(&models.TorrentInfo{}).
				Where("site_name = ? AND torrent_id = ?", req.SiteID, req.TorrentID).
				Updates(cols)
		}
		return &PushTorrentResult{
			Success:     false,
			TorrentHash: torrentHash,
			Message:     errMsg,
			Status:      PushStatusFailed,
		}, nil
	}
	if result.Duplicate {
		// 下载器说原来就有它（预检没查到：查询失败，或者刚好被别处加进去）：没有新加，归还预留。
		// 没有加入就不用再持 PushMutex 与保护的读锁：下面接管要拿删除锁、补记账可能要开始种子（再取保护读锁）
		release()
		unlockPush()
		releaseGuard()
		switch {
		case record && pausePromised && req.AdoptExisting:
			clearPushPending(req.SiteID, req.TorrentID)
		case record && pausePromised:
			// 不是这次加的：推送标记改过的列写回去，和预检查到时一样不改那一份的记录
			restorePushMarker(req.SiteID, req.TorrentID, undo)
		}
		if req.TakeOverFor != "" && record {
			if res, handled := takeOverBrush(ctx, dl, target, req, torrentHash, snap, decision); handled {
				return res, nil
			}
		}
		if req.AdoptExisting && record {
			// RSS 暂存推送：和预检查到时一样记账、按策略登记监控；不是这次加入的，不改它的运行状态
			return adoptExistingTorrent(ctx, dl, target, req, torrentHash, snap, decision, false)
		}
		sLogger().Infof("[PushTorrent] 下载器里已有这个种子，跳过: site=%s, id=%s, hash=%s, downloader=%s",
			req.SiteID, req.TorrentID, torrentHash, target.Name)
		if herr := req.verifyExistingHR(ctx, torrentHash); herr != nil {
			return nil, herr
		}
		return &PushTorrentResult{
			Success:     true,
			Skipped:     true,
			TorrentHash: torrentHash,
			Message:     "种子已存在于下载器中",
			Status:      PushStatusDuplicate,
		}, nil
	}
	// 推送成功的预留由 scheduler/cleanup_monitor 周期 Reset 归还，避免与
	// downloader.GetIncompletePendingBytes 在 qBit 可见性窗口内双重计数
	// （Issue #299 race，详见 disk_budget.go 顶部注释）。

	if !record {
		sLogger().Infof("[PushTorrent] 种子已暂停加入（复用已有数据）: site=%s, hash=%s, downloader=%s",
			req.SiteID, torrentHash, target.Name)
		return &PushTorrentResult{Success: true, TorrentHash: torrentHash, Status: PushStatusPushed}, nil
	}

	// 推送成功，记账：下载器、任务编号、策略、资格快照与暂停计划在同一条 UPDATE 写入，监控从库里重建
	taskID := result.Hash
	if taskID == "" {
		taskID = torrentHash
	}
	cols := pushedColumns(target, taskID, req.Policy, snap, decision)
	if hr := req.ManualHR; hr != nil && hr.HasHR {
		maps.Copy(cols, hr.columns())
		cols["hr_unverified"] = false
	}
	maps.Copy(cols, FreshAddColumns())
	if snap == nil {
		maps.Copy(cols, staleFreeColumns(req.Policy.Now()))
	}
	err = global.GlobalDB.DB.Model(&models.TorrentInfo{}).
		Where("site_name = ? AND torrent_id = ?", req.SiteID, req.TorrentID).
		Updates(cols).Error
	if err != nil {
		// 种子已经加进下载器，不能报推送失败；把本地记账失败明确告诉调用方。承诺暂停的任务是暂停加入的，保持暂停
		sLogger().Errorf("[PushTorrent] 种子已推送，但更新本地记录失败: site=%s, id=%s, %v", req.SiteID, req.TorrentID, err)
		status := PushStatusPushed
		msg := fmt.Sprintf("已推送到下载器，但本地记录更新失败: %v", err)
		if pausePromised {
			status = PushStatusMonitorDegraded
			msg += "；任务保持暂停，没有自动开始"
		}
		return &PushTorrentResult{Success: true, TorrentHash: result.Hash, Message: msg, Status: status}, nil
	}
	sLogger().Infof("[PushTorrent] 种子推送成功: site=%s, id=%s, hash=%s, downloader=%s, source_kind=%s, require_free=%v, pause_on_free_end=%v",
		req.SiteID, req.TorrentID, torrentHash, target.Name, req.Policy.SourceKind, req.Policy.RequireFree, req.Policy.PauseOnFreeEnd)

	res := &PushTorrentResult{Success: true, TorrentHash: result.Hash, Status: PushStatusPushed}
	switch {
	case decision.KeepPaused:
		res.Status, res.Message = PushStatusPushedPaused, decision.Reason
	case startAfter && pauseDueBy(snap, req.Policy.Now().Add(resumeGuard)):
		res.Status, res.Message = PushStatusPushedPaused, pauseDueMessage
	case startAfter:
		// 加入与记账都做完了：放开全局推送锁，开始并确认最多要几秒，不挡着别的推送。开始仍在加入前取的保护读锁里：
		// 查状态到开始之间不会触发（不另取 HoldStart：读锁不可重入）；触发要等这里放开读锁，暂停扫描会看到它在下载、把它暂停
		unlockPush()
		applyStartOutcome(res, req, startAndConfirm(ctx, dl, taskID, func() bool {
			return !pauseDueBy(snap, req.Policy.Now().Add(resumeGuard))
		}))
	}
	releaseGuard()
	// 记账已在库里（周期对账从库里重建）；内存定时器在开始之后才登记：到期暂停不会抢在开始之前执行、又被开始撤掉
	if decision.Monitor {
		scheduleFromDB(req.SiteID, req.TorrentID)
	}
	return res, nil
}

// resumeGuard：计划暂停时刻在这之内（含已经过了）的承诺暂停推送不开始，留给监控器确认暂停。
// 开始了马上又要暂停；到期暂停若先执行，随后的开始会把它撤掉，继续计费下载。
const resumeGuard = time.Minute

const pauseDueMessage = "已到（或马上就到）计划暂停的时间，暂停加入、不开始"

// plannedPauseAt 是免费结束前计划暂停的时刻：结束时间减提前量（0 到 60 分钟），与监控器一致。
func plannedPauseAt(end time.Time) time.Time {
	advance := min(max(time.Duration(freeEndAdvanceMinutes())*time.Minute, 0), maxSafetyMargin)
	return end.Add(-advance)
}

// pauseDueBy 报告快照对应的计划暂停时刻不晚于 t。
func pauseDueBy(snap *v2.PromotionSnapshot, t time.Time) bool {
	return snap != nil && snap.EndsAt != nil && !plannedPauseAt(*snap.EndsAt).After(t)
}

// placementLocks 按站点与种子哈希串行化推送（见 pushTorrent）。
var placementLocks keyedMutex

// LockTorrentPlacement 拿下同一个种子的推送用的放置锁（pushTorrent 从写记录、加入下载器到记账全程拿着它），
// 删除种子记录以前用它等正在进行的推送做完：不然推送加进下载器以后记账时记录已经没了，下载器里多出一个没人管的种子。
// 推送按 site|哈希 拿锁，算不出哈希时按 site|id:编号；这里给了几个就拿几把，按键排序依次拿（推送只拿一把，不会互相等）。
// 返回解锁函数。
func LockTorrentPlacement(site, hash, torrentID string) (unlock func()) {
	keys := make([]string, 0, 2)
	if h := strings.ToLower(strings.TrimSpace(hash)); h != "" {
		keys = append(keys, site+"|"+h)
	}
	if torrentID != "" {
		keys = append(keys, site+"|id:"+torrentID)
	}
	slices.Sort(keys)
	unlocks := make([]func(), 0, len(keys))
	for _, k := range keys {
		unlocks = append(unlocks, placementLocks.lock(k))
	}
	return func() {
		for i := len(unlocks) - 1; i >= 0; i-- {
			unlocks[i]()
		}
	}
}

// keyedMutex 是按键的互斥锁；没人用的键会被清掉。
type keyedMutex struct {
	mu    sync.Mutex
	locks map[string]*keyedEntry
}

type keyedEntry struct {
	mu   sync.Mutex
	refs int
}

func (k *keyedMutex) lock(key string) (unlock func()) {
	k.mu.Lock()
	if k.locks == nil {
		k.locks = map[string]*keyedEntry{}
	}
	e := k.locks[key]
	if e == nil {
		e = &keyedEntry{}
		k.locks[key] = e
	}
	e.refs++
	k.mu.Unlock()
	e.mu.Lock()
	return func() {
		e.mu.Unlock()
		k.mu.Lock()
		e.refs--
		if e.refs == 0 {
			delete(k.locks, key)
		}
		k.mu.Unlock()
	}
}

// upsertPushRecord 建或更新这次推送的种子记录（站点 + 编号）：标题、标签、分类、来源，调用方给了的体积与 H&R。
// 不写推送状态与免费资格：那些在加入成功以后写。
func upsertPushRecord(req PushTorrentRequest, torrentHash string) error {
	return global.GlobalDB.WithTransaction(func(tx *gorm.DB) error {
		return upsertPushRecordTx(tx, req, torrentHash, false)
	})
}

func upsertPushRecordTx(tx *gorm.DB, req PushTorrentRequest, torrentHash string, onlyHR bool) error {
	now := time.Now()
	source := req.Source
	if source == "" {
		source = "manual_push"
	}
	torrentInfo := &models.TorrentInfo{
		SiteName:       req.SiteID,
		TorrentID:      req.TorrentID,
		TorrentHash:    &torrentHash,
		Title:          req.Title,
		Tag:            req.Tags,
		Category:       req.Category,
		IsDownloaded:   true,
		LastCheckTime:  &now,
		DownloadSource: source,
	}
	updateCols := []string{"torrent_hash", "title", "tag", "category", "is_downloaded", "last_check_time", "download_source"}
	if m := req.Meta; m != nil {
		torrentInfo.TorrentSize = m.SizeBytes
		torrentInfo.HRSource = m.HRSource
		torrentInfo.HasHR = m.HasHR
		torrentInfo.HRSeedTimeH = m.HRSeedTimeH
		updateCols = append(updateCols, "torrent_size")
	}
	updates := clause.AssignmentColumns(updateCols)
	// 新任务保存当次判定。已有记录只能补强，不能因切换策略或后一次搜索漏标而解除保护。
	if m := req.Meta; m != nil && m.HasHR {
		hr := ManualPushHR{Source: m.HRSource, HasHR: true, SeedTimeH: m.HRSeedTimeH}
		updates = append(updates, clause.Assignments(hr.columns())...)
	}
	if hr := req.ManualHR; hr != nil && !hr.HasHR {
		torrentInfo.HRSource = hr.Source
	}
	// 改为辅种：登记任务时就记下标记，后续不会走普通推送的成功记账。
	if hr := req.ManualHR; req.ReseedCheck == ReseedCheckForce && hr != nil && hr.HasHR {
		torrentInfo.HRSource = hr.Source
		torrentInfo.HasHR, torrentInfo.HRSeedTimeH = true, hr.SeedTimeH
		if onlyHR {
			// 任务已经在进行，只补标，保留原来的标题、来源等。
			updates = nil
		}
		cols := hr.columns()
		cols["hr_unverified"] = false
		updates = append(updates, clause.Assignments(cols)...)
	}
	err := tx.Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "site_name"}, {Name: "torrent_id"}},
		DoUpdates: updates,
	}).Create(torrentInfo).Error
	if err != nil {
		return fmt.Errorf("保存种子记录失败: %w", err)
	}
	return nil
}

// bestEffortHash 是被拒绝时结果里带的哈希；种子文件解析不了时为空。
func bestEffortHash(data []byte) string {
	h, err := qbit.ComputeTorrentHash(data)
	if err != nil {
		return ""
	}
	return h
}

// rejectPush 记下拒绝原因（不累加推送重试次数，拒绝不是种子本身的问题）并返回结果。
func rejectPush(req PushTorrentRequest, record bool, hash string, status PushStatus, reason string) *PushTorrentResult {
	if record {
		recordPushDiskProtectError(req.SiteID, req.TorrentID, reason)
	}
	rssID := "-"
	if req.Policy.SourceRSSID != nil {
		rssID = fmt.Sprint(*req.Policy.SourceRSSID)
	}
	sLogger().Infof("[推送门禁] 拒绝推送: site=%s torrent_id=%s source_kind=%s source_rss_id=%s status=%s reason=%s",
		req.SiteID, req.TorrentID, req.Policy.SourceKind, rssID, status, reason)
	return &PushTorrentResult{Success: false, TorrentHash: hash, Message: reason, Status: status}
}

// addedByEarlierAttempt 报告下载器里的这个任务是之前一次暂停加入、记账没写成的：记录上留着加到这个下载器的推送标记，
// 而且任务的加入时间晚于标记所在的那一秒（标记也可能是没清掉的旧标记——加入时下载器说原本就有、清标记又失败了——那时任务早就在了）。
// 下载器的加入时间只到秒：和标记在同一秒的分不清先后，按不是算；下载器时钟偏慢时自己加的任务也会被当成不是。
// 这些情况和读不到任务、加入时间时一样，结果只是保持暂停、不自动开始，不改已有任务的运行状态。
func addedByEarlierAttempt(dl downloader.Downloader, req PushTorrentRequest, target pushTarget, hash string) bool {
	var cur models.TorrentInfo
	if err := global.GlobalDB.DB.Where("site_name = ? AND torrent_id = ?", req.SiteID, req.TorrentID).First(&cur).Error; err != nil {
		return false
	}
	if cur.PushPendingAt == nil || cur.DownloaderID == nil || *cur.DownloaderID != target.ID {
		return false
	}
	info, err := dl.GetTorrent(hash)
	if err != nil || info.DateAdded <= 0 {
		return false
	}
	return info.DateAdded > cur.PushPendingAt.Unix()
}

// adoptExistingTorrent 处理下载器里已经有这个种子的 RSS 推送：记账、按策略登记监控。
// ours 为真（上次暂停加入后记账失败）时补上记账并按设置开始；否则是下载器里原本就有的，不改它的运行状态。
// 开始以前查分享率保护（guard.HoldStart）：调用方不能持着这个站点的保护读锁或 PushMutex。
func adoptExistingTorrent(ctx context.Context, dl downloader.Downloader, target pushTarget, req PushTorrentRequest, hash string, snap *v2.PromotionSnapshot, decision AdmissionDecision, ours bool) (*PushTorrentResult, error) {
	cols := pushedColumns(target, hash, req.Policy, snap, decision)
	if ours {
		// 是上一次自己加进去的：和新加进下载器的一样（见 FreshAddColumns），不然下面开始下载以后免费结束的监控不看它
		maps.Copy(cols, FreshAddColumns())
	}
	if err := global.GlobalDB.DB.Model(&models.TorrentInfo{}).
		Where("site_name = ? AND torrent_id = ?", req.SiteID, req.TorrentID).
		Updates(cols).Error; err != nil {
		return nil, fmt.Errorf("更新数据库状态失败: %w", err)
	}
	res := &PushTorrentResult{Success: true, Skipped: true, TorrentHash: hash, Message: "种子已存在于下载器中，已记账", Status: PushStatusDuplicate}
	if ours && decision.Monitor && target.AutoStart && !req.AddPaused && !pauseDueBy(snap, req.Policy.Now().Add(resumeGuard)) {
		// 开始已加入的种子也是新增下载：站点的分享率保护已触发时不开始，种子保持暂停、记进保护暂停表，恢复保护时一并开始
		rel, gerr := guard.Default().HoldStart(ctx, req.SiteID, guard.TorrentRef{DownloaderID: target.ID, InfoHash: hash, Name: req.Title})
		if gerr != nil {
			sLogger().Infof("[PushTorrent] 补记账后没有开始下载（分享率保护已触发）: site=%s, id=%s, hash=%s", req.SiteID, req.TorrentID, hash)
			res.Message += "；" + heldStartNote(req.SiteID)
		} else {
			// 补上记账的是上一次自己暂停加入的任务：同样开始以后读回状态（见 startAndConfirm）；跳过的结果仍按已存在报
			out := startAndConfirm(ctx, dl, hash, func() bool { return !pauseDueBy(snap, req.Policy.Now().Add(resumeGuard)) })
			rel()
			if msg := startFailureMessage(out); msg != "" {
				sLogger().Warnf("[PushTorrent] 补记账后开始下载没有生效: site=%s, id=%s, %s", req.SiteID, req.TorrentID, msg)
				recordStartFailure(req.SiteID, req.TorrentID, msg)
				res.Message += "；" + msg
			}
		}
	}
	if decision.Monitor {
		scheduleFromDB(req.SiteID, req.TorrentID)
	}
	sLogger().Infof("[PushTorrent] 种子已存在于下载器 %s，已记账: site=%s, id=%s, hash=%s, 补上次的记账=%v", target.Name, req.SiteID, req.TorrentID, hash, ours)
	return res, nil
}

// FreshAddColumns 是新加进下载器的种子另外要写的列：还没下完，也不算系统暂停。以前下完过、删掉以后再推的也要等这一次下完——
// 不清掉的话进度监控不再看它，完成事件不发，整理入库不整理这一次下的文件。免费结束时被系统删掉（或者暂停以后被删掉）、
// 再推进来的同理：暂停标记不清的话免费结束的监控不看它，过了免费期接着下，暂停任务页还把它当暂停的列出。
// 上一次自己暂停加入、记账没写成的（补记账、对账补上）也算新加的；下载器里本来就有的不清。
// 「免费期过了」的时间（free_ended_at）也是以前那一份的：不清的话「免费到期没下完就删」会删掉刚推进来的种子。
// 以前那一份在「暂停任务」页手动恢复过（free_end_pause_overridden）的也清掉：这一次按新的推送重新受免费结束的处理。
func FreshAddColumns() map[string]any {
	return map[string]any{
		"is_completed": false, "completed_at": nil, "progress": 0,
		"is_paused_by_system": false, "paused_at": nil, "pause_reason": "", "free_ended_at": nil,
		"free_end_pause_overridden": false,
	}
}

// staleFreeColumns 是确认新加进下载器、这次推送又没有资格快照时写的资格列：记录上的免费结束时间在 now 以前就过了，
// 说的是以前那一份的免费期，按已经不免费记（结束时间清掉）。不然新加进来的种子马上按「免费到期」暂停或删掉，RSS 刷新读到
// 不免费时也会按「原来免费」记下免费结束、被「免费到期没下完就删」删掉。还没到的照旧。只在确认是新加的以后用：
// 加入以前就改的话，下载器里本来就有、靠这个时间受监控的那一份会没人管。
func staleFreeColumns(now time.Time) map[string]any {
	const stale = "free_end_time IS NOT NULL AND julianday(free_end_time) <= julianday(?)"
	at := DBTime(now)
	return map[string]any{
		"free_end_time": gorm.Expr("CASE WHEN "+stale+" THEN NULL ELSE free_end_time END", at),
		"is_free":       gorm.Expr("CASE WHEN "+stale+" THEN ? ELSE is_free END", at, false),
		"free_validity": gorm.Expr("CASE WHEN "+stale+" THEN ? ELSE free_validity END", at, string(v2.FreeNotFree)),
	}
}

// StaleFreeColumns 是对账补上记账（确认是这一次推送加进去的）时写的资格列：记录上的免费结束时间不晚于推送标记的，按已经
// 不免费记；不是时为 nil。这个时间多半是以前那一份的，也可能是这一次读到、门禁放行以后写标记以前刚结束的免费期（门禁只保证
// 放行那一刻还没结束），同样已经不免费。对账不开始任务，它一直暂停着；正常记账时监控器会按这个时间马上暂停或删掉它。
func StaleFreeColumns(rec models.TorrentInfo) map[string]any {
	if rec.FreeEndTime == nil || rec.PushPendingAt == nil || rec.FreeEndTime.After(*rec.PushPendingAt) {
		return nil
	}
	return map[string]any{"free_end_time": nil, "is_free": false, "free_validity": string(v2.FreeNotFree)}
}

// pushedColumns 是加入成功后写进种子记录的列：下载器与任务编号、策略、资格快照与暂停计划。
func pushedColumns(target pushTarget, taskID string, policy AdmissionPolicy, snap *v2.PromotionSnapshot, decision AdmissionDecision) map[string]any {
	pushed := true
	dlID := target.ID
	cols := map[string]any{
		"is_pushed":           &pushed,
		"push_time":           time.Now(),
		"last_error":          nil,
		"downloader_id":       &dlID,
		"downloader_name":     target.Name,
		"downloader_task_id":  taskID,
		"push_pending_at":     nil,
		"pause_on_free_end":   policy.PauseOnFreeEnd,
		"free_end_delete":     policy.freeEndDelete(),
		"require_free":        policy.RequireFree,
		"pause_planned_at":    nil,
		"free_end_failures":   0,
		"free_end_alerted_at": nil,
	}
	if policy.SourceRSSID != nil {
		// 已经有所有者 RSS 的不改（通知按钮推的是另一条 RSS 暂存过的种子时，暂存文件仍由所有者清理）
		cols["source_rss_id"] = gorm.Expr("COALESCE(source_rss_id, ?)", *policy.SourceRSSID)
	}
	cols["pushed_filter_rule_id"] = pushedRule(policy)
	if snap != nil {
		maps.Copy(cols, SnapshotColumns(*snap))
	}
	if decision.Monitor && snap != nil && snap.EndsAt != nil {
		cols["pause_planned_at"] = DBTime(plannedPauseAt(*snap.EndsAt))
	}
	return cols
}

// SnapshotColumns 是一份资格快照对应的种子记录列（每次读到站点详情都整套写入，不留旧值）。
func SnapshotColumns(s v2.PromotionSnapshot) map[string]any {
	f := snapshotFieldsOf(s)
	cols := map[string]any{
		"is_free":            f.isFree,
		"free_level":         f.level,
		"free_end_time":      f.end,
		"free_validity":      f.validity,
		"free_verified_at":   f.verified,
		"free_status_source": f.source,
		"free_status_error":  f.errText,
	}
	// 站点后来才补上标记时，RSS 复查、暂存重验和已推送记录都要补强；缺失时不清除。
	if s.HRMarked {
		cols["hr_marked"], cols["has_hr"] = true, true
	}
	return cols
}

// snapshotFields 是快照落到种子记录上的取值：is_free 包括结束时间未知的免费（是否放行看 free_validity），
// 结束时间只记免费级别的（半价、2X 的结束不触发免费结束处理）。
type snapshotFields struct {
	isFree   bool
	level    string
	end      *time.Time
	validity string
	verified *time.Time
	source   string
	errText  string
}

func snapshotFieldsOf(s v2.PromotionSnapshot) snapshotFields {
	f := snapshotFields{
		isFree:   s.Validity == v2.FreeUntil || s.Validity == v2.FreePermanent || s.Validity == v2.FreeUnknown,
		level:    string(s.Level),
		validity: string(s.Validity),
		source:   s.Source,
		errText:  s.Err,
	}
	if f.level == "" {
		f.level = string(v2.DiscountNone)
	}
	if v2.IsFreeTorrent(s.Level) && s.EndsAt != nil {
		e := DBTime(*s.EndsAt)
		f.end = &e
	}
	if !s.VerifiedAt.IsZero() {
		v := DBTime(s.VerifiedAt)
		f.verified = &v
	}
	if len(f.errText) > 250 {
		f.errText = truncateUTF8(f.errText, 250)
	}
	return f
}

// DBTime 是写进库里、会在 SQL 里和别的时间比较的时间：一律换成进程本地时区。SQLite 按文本存时间、
// 带各自的时区，文本比较不认时区，同一列混着 UTC 与本地时间会差出几个小时（与 time.Now() 写的列保持一致）。
func DBTime(t time.Time) time.Time { return t.In(time.Local) }

// truncateUTF8 截到不超过 n 字节，不截断多字节字符。
func truncateUTF8(s string, n int) string {
	if len(s) <= n {
		return s
	}
	for n > 0 && !utf8.RuneStart(s[n]) {
		n--
	}
	return s[:n]
}

// setAdvanceOption 往加入选项的高级选项里加一项，不覆盖已有的别的项。
func setAdvanceOption(opts *downloader.AddTorrentOptions, key string, value any) {
	if opts.AdvanceOptions == nil {
		opts.AdvanceOptions = map[string]any{}
	}
	opts.AdvanceOptions[key] = value
}

// snapshotFromMeta 把调用方给的优惠信息整理成记录用的快照；没有取得时间，不能当作要求免费的凭据。
func snapshotFromMeta(m *PushTorrentMeta) *v2.PromotionSnapshot {
	level := v2.DiscountLevel(m.FreeLevel)
	if level == "" {
		level = v2.DiscountNone
		if m.IsFree {
			level = v2.DiscountFree
		}
	}
	item := v2.TorrentItem{DiscountLevel: level}
	if m.FreeEndTime != nil {
		item.DiscountEndTime = *m.FreeEndTime
	}
	s := item.Promotion(time.Now())
	s.VerifiedAt = time.Time{}
	s.Source = "caller"
	return &s
}

// monitoredElsewhere 返回这个种子正在另一个下载器里受免费结束监控时那个下载器的名字。
// 同一个种子可能有两条记录（RSS 按条目编号、通知按钮与手动推送按详情编号），所以也按哈希找。
func monitoredElsewhere(siteID, torrentID, hash string, downloaderID uint) string {
	q := global.GlobalDB.DB.Where("site_name = ?", siteID)
	if hash != "" {
		q = q.Where("(torrent_id = ? OR torrent_hash = ?)", torrentID, hash)
	} else {
		q = q.Where("torrent_id = ?", torrentID)
	}
	var rows []models.TorrentInfo
	if err := q.Find(&rows).Error; err != nil {
		return ""
	}
	for _, cur := range rows {
		if cur.DownloaderID == nil || *cur.DownloaderID == downloaderID {
			continue
		}
		if cur.PushPendingAt != nil {
			// 另一个下载器的加入还在补记账（暂停加入以后记账没写成）：也算一处受监控的加入，
			// 直到免费结束监控的对账补上记账或确认那次加入没发生、清掉标记为止（下载器连不上时一直保留）
			return cur.DownloaderName
		}
		pushed := cur.IsPushed != nil && *cur.IsPushed
		if pushed && cur.PauseOnFreeEnd && cur.DownloaderTaskID != "" && !cur.IsCompleted && !cur.IsPausedBySystem &&
			cur.FreeValidity == string(v2.FreeUntil) {
			return cur.DownloaderName
		}
	}
	return ""
}

// markPushPending 在承诺到期暂停的推送加入前写下标记、下载器与策略（任务编号等加入后补）。
func markPushPending(req PushTorrentRequest, target pushTarget, hash string, snap *v2.PromotionSnapshot) error {
	dlID := target.ID
	cols := map[string]any{
		"push_pending_at":   time.Now(),
		"torrent_hash":      hash,
		"downloader_id":     &dlID,
		"downloader_name":   target.Name,
		"pause_on_free_end": req.Policy.PauseOnFreeEnd,
		"free_end_delete":   req.Policy.freeEndDelete(),
		"require_free":      req.Policy.RequireFree,
		// 对账补记账时不知道是哪个入口推的：把它推进下载器的规则随标记一起写下
		"pushed_filter_rule_id": pushedRule(req.Policy),
	}
	if req.Policy.SourceRSSID != nil {
		cols["source_rss_id"] = gorm.Expr("COALESCE(source_rss_id, ?)", *req.Policy.SourceRSSID)
	}
	if snap != nil {
		maps.Copy(cols, markerSnapshotColumns(*snap))
	}
	return global.GlobalDB.DB.Model(&models.TorrentInfo{}).
		Where("site_name = ? AND torrent_id = ?", req.SiteID, req.TorrentID).Updates(cols).Error
}

// markerSnapshotColumns 是推送标记写下的资格快照：只在不比库里的读取旧时写（同 RSS 刷新的 notOlderSnapshot），没有读取时间的
// 不盖掉有读取时间的。不管新旧都写的话会把 free_verified_at 改早，加入期间比库里旧的读取（另一条 RSS 的刷新）就写得进来，
// 连同它给受监控的那一份排下的计划暂停，没加进去时写回也去不掉（#986 第 9 轮评审）。对账照旧用库里的资格：两份里读取时间较新的，
// 这次的读取更新时就是它。
// UPDATE 里各列的 CASE 读到的都是改以前的 free_verified_at，要么全写要么全不写。
func markerSnapshotColumns(snap v2.PromotionSnapshot) map[string]any {
	cond, args := "free_verified_at IS NULL", []any{}
	if v := snapshotFieldsOf(snap).verified; v != nil {
		cond, args = "(free_verified_at IS NULL OR julianday(free_verified_at) <= julianday(?))", []any{*v}
	}
	cols := SnapshotColumns(snap)
	for col, val := range cols {
		cols[col] = gorm.Expr("CASE WHEN "+cond+" THEN ? ELSE "+col+" END", append(append([]any{}, args...), val)...)
	}
	return cols
}

// pushedRule 是写进 pushed_filter_rule_id 的值：RSS 暂存推送时就是记录上这一轮命中的规则（之后 filter_rule_id 每轮刷新，
// 这一列不改）；别的入口推的没有。
func pushedRule(policy AdmissionPolicy) any {
	if policy.SourceKind == SourceKindRSS {
		return gorm.Expr("filter_rule_id")
	}
	return nil
}

func clearPushPending(siteID, torrentID string) {
	if err := global.GlobalDB.DB.Model(&models.TorrentInfo{}).
		Where("site_name = ? AND torrent_id = ?", siteID, torrentID).Update("push_pending_at", nil).Error; err != nil {
		sLogger().Warnf("[PushTorrent] 清除推送标记失败: site=%s, id=%s: %v", siteID, torrentID, err)
	}
}

// markerUndoColumns 是 markPushPending 要改的列在写标记以前的值（snap 是标记要写的资格快照，为 nil 时不写资格）。推送没有
// 新加进下载器时（加入失败，或者预检查没查到、加入时下载器才说原来就有）按它写回去，和预检查到时一样不改那一份的记录：不然
// 下载器里已有的那一份带着这一次的到期策略，原来不受到期监控的会被按免费到期暂停或删掉（#986 第 5 轮评审）。读不到记录时只清标记。
func markerUndoColumns(siteID, torrentID string, snap *v2.PromotionSnapshot) map[string]any {
	var cur models.TorrentInfo
	if err := global.GlobalDB.DB.Where("site_name = ? AND torrent_id = ?", siteID, torrentID).First(&cur).Error; err != nil {
		return map[string]any{"push_pending_at": nil}
	}
	undo := map[string]any{
		"push_pending_at":       dbTimePtr(cur.PushPendingAt),
		"torrent_hash":          cur.TorrentHash,
		"downloader_id":         cur.DownloaderID,
		"downloader_name":       cur.DownloaderName,
		"pause_on_free_end":     cur.PauseOnFreeEnd,
		"free_end_delete":       cur.FreeEndDelete,
		"require_free":          cur.RequireFree,
		"pushed_filter_rule_id": cur.PushedFilterRuleID,
		"source_rss_id":         cur.SourceRSSID,
	}
	if snap != nil {
		maps.Copy(undo, snapshotUndoColumns(cur, *snap))
	}
	return undo
}

// snapshotUndoColumns 是写回标记写下的资格快照的列。资格还是标记写下的那份时写回以前的；加入期间 RSS 刷新写下了更新的
// 读取（free_verified_at 比标记的晚，刷新只写不比库里旧的读取）时留着它：写回旧的会盖掉站点刚给的免费或刚取消的免费，
// 例如又给了免费、写回以后又变成「免费期已过」，原来那一份被「免费到期没下完就删」删掉（#986 第 7 轮评审）。
// 「免费期过了」（free_ended_at）跟着写回：刷新按标记写下的临时资格（免费）记下的免费结束，在以前不免费时也要去掉，
// 不然原来那一份同样被删掉（#986 第 6 轮评审）。UPDATE 里 CASE 读到的都是改以前的值。
func snapshotUndoColumns(cur models.TorrentInfo, snap v2.PromotionSnapshot) map[string]any {
	// 「更新的读取」按标记写下的读取与写标记以前库里的读取里较晚的那个比。标记只写不比库里旧的读取（见 markerSnapshotColumns），
	// 加入期间库里的 free_verified_at 本来就不早于这两个；别处写进来的更早或没有读取时间的资格不当成更新的留着（#986 第 8、9 轮评审）
	ref := snapshotFieldsOf(snap).verified
	if before := dbTimePtr(cur.FreeVerifiedAt); before != nil && (ref == nil || before.After(*ref)) {
		ref = before
	}
	newer, args := "free_verified_at IS NOT NULL", []any{}
	if ref != nil {
		newer, args = "(free_verified_at IS NOT NULL AND julianday(free_verified_at) > julianday(?))", []any{*ref}
	}
	with := func(extra ...any) []any { return append(append([]any{}, args...), extra...) }
	keepNewer := func(col string, before any) clause.Expr {
		return gorm.Expr("CASE WHEN "+newer+" THEN "+col+" ELSE ? END", with(before)...)
	}
	ended := dbTimePtr(cur.FreeEndedAt)
	return map[string]any{
		"is_free":            keepNewer("is_free", cur.IsFree),
		"free_level":         keepNewer("free_level", cur.FreeLevel),
		"free_end_time":      keepNewer("free_end_time", dbTimePtr(cur.FreeEndTime)),
		"free_validity":      keepNewer("free_validity", cur.FreeValidity),
		"free_verified_at":   keepNewer("free_verified_at", dbTimePtr(cur.FreeVerifiedAt)),
		"free_status_source": keepNewer("free_status_source", cur.FreeStatusSource),
		"free_status_error":  keepNewer("free_status_error", cur.FreeStatusError),
		"free_ended_at": gorm.Expr("CASE WHEN NOT "+newer+" THEN ? WHEN free_validity = ? AND ? = 0 THEN ? ELSE free_ended_at END",
			with(ended, string(v2.FreeNotFree), boolInt(cur.IsFree), ended)...),
	}
}

// boolInt 是 SQL 里和整数比较用的布尔值（SQLite 按 0/1 存布尔）。
func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

// restorePushMarker 写回推送标记改过的列（undo 见 markerUndoColumns）。
func restorePushMarker(siteID, torrentID string, undo map[string]any) {
	if err := global.GlobalDB.DB.Model(&models.TorrentInfo{}).
		Where("site_name = ? AND torrent_id = ?", siteID, torrentID).Updates(undo).Error; err != nil {
		sLogger().Warnf("[PushTorrent] 写回推送标记改过的列失败: site=%s, id=%s: %v", siteID, torrentID, err)
	}
}

// dbTimePtr 是写回库里的可空时间（换成进程本地时区，见 DBTime）。
func dbTimePtr(t *time.Time) *time.Time {
	if t == nil {
		return nil
	}
	v := DBTime(*t)
	return &v
}

// scheduleFromDB 按库里的记录登记免费结束监控（内存定时器只是加速，周期对账同样从库里重建）。
func scheduleFromDB(siteID, torrentID string) {
	var ti models.TorrentInfo
	if err := global.GlobalDB.DB.Where("site_name = ? AND torrent_id = ?", siteID, torrentID).First(&ti).Error; err != nil {
		sLogger().Warnf("[PushTorrent] 读取记录登记监控失败（周期对账会补上）: site=%s, id=%s: %v", siteID, torrentID, err)
		return
	}
	ScheduleTorrentForMonitoring(ti)
}

// freeEndAdvanceMinutes 读全局设置里的免费结束提前量（读不到时按 0）。
func freeEndAdvanceMinutes() int {
	if global.GlobalDB == nil {
		return 0
	}
	gl, err := core.NewConfigStore(global.GlobalDB).GetGlobalOnly()
	if err != nil {
		return 0
	}
	return gl.FreeEndAdvanceMinutes
}

// newPushDownloader 创建手动推送用的下载器实例；测试里替换为假实现。
var newPushDownloader = createDownloaderInstanceForPush

// SwapPushDownloaderFactory 只给其他包的测试用：把推送用的下载器实例换成假实现，返回还原函数。
// 刷流等调用 PushTorrentToDownloader 的后台任务靠它在测试里走真实的磁盘与站点容量闸门。
func SwapPushDownloaderFactory(f func(models.DownloaderSetting) (downloader.Downloader, error)) (restore func()) {
	orig := newPushDownloader
	newPushDownloader = f
	return func() { newPushDownloader = orig }
}

// recordPushDiskProtectError 将手动推送的磁盘保护拒绝原因写入 last_error，
// 与 RSS 路径记账口径一致；不累加 retry_count（拒绝非本种子之过）。
func recordPushDiskProtectError(siteID, torrentID, msg string) {
	if global.GlobalDB == nil {
		return
	}
	if err := global.GlobalDB.DB.Model(&models.TorrentInfo{}).
		Where("site_name = ? AND torrent_id = ?", siteID, torrentID).
		Update("last_error", msg).Error; err != nil {
		sLogger().Errorf("记录磁盘保护状态失败: site=%s, id=%s, %v", siteID, torrentID, err)
	}
}

// createDownloaderInstanceForPush 根据配置创建下载器实例
func createDownloaderInstanceForPush(config models.DownloaderSetting) (downloader.Downloader, error) {
	switch strings.ToLower(config.Type) {
	case "qbittorrent":
		dlConfig := qbit.NewQBitConfig(config.URL, config.Username, config.Password)
		return qbit.NewQbitClient(dlConfig, config.Name)
	case "transmission":
		dlConfig := transmission.NewTransmissionConfigWithAutoStart(config.URL, config.Username, config.Password, config.AutoStart)
		return transmission.NewTransmissionClient(dlConfig, config.Name)
	default:
		return nil, fmt.Errorf("不支持的下载器类型: %s", config.Type)
	}
}

// applySiteSpeedLimits fills opts.UploadSpeedLimitKBs / DownloadSpeedLimitKBs
// from the SiteSetting row keyed by siteName. No-op when siteName is empty
// or the lookup fails (e.g. unknown site or DB error) — the torrent is added
// with unlimited speed in that case, matching pre-v0.26 behavior.
func applySiteSpeedLimits(opts *downloader.AddTorrentOptions, siteName string) {
	if opts == nil || siteName == "" || global.GlobalDB == nil {
		return
	}
	var site models.SiteSetting
	if err := global.GlobalDB.DB.Where("name = ?", siteName).First(&site).Error; err != nil {
		return
	}
	opts.UploadSpeedLimitKBs = site.UploadLimitKBs
	opts.DownloadSpeedLimitKBs = site.DownloadLimitKBs
}

// stricterLimit 是两个限速（KB/s，0 表示不限）里更严的那个。
func stricterLimit(a, b int) int {
	switch {
	case a <= 0:
		return max(b, 0)
	case b <= 0:
		return a
	default:
		return min(a, b)
	}
}

// mergeTorrentExternalIDs 把非空的外部编号与合法的条目写进已有的种子记录；没有记录时什么也不做（不为编号新建记录）。
func mergeTorrentExternalIDs(siteID, torrentID, imdbID, doubanID string, media *PushMedia) {
	updates := media.columns()
	if updates == nil {
		updates = map[string]any{}
	}
	if id := v2.NormalizeIMDbID(imdbID); id != "" {
		updates["imdb_id"] = id
	}
	if id := v2.NormalizeDoubanID(doubanID); id != "" {
		updates["douban_id"] = id
	}
	if len(updates) == 0 || global.GlobalDB == nil {
		return
	}
	if err := global.GlobalDB.DB.Model(&models.TorrentInfo{}).
		Where("site_name = ? AND torrent_id = ?", siteID, torrentID).Updates(updates).Error; err != nil {
		sLogger().Warnf("[PushTorrent] 写入外部编号失败: site=%s, id=%s: %v", siteID, torrentID, err)
	}
}
