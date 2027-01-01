package reseed

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	ptinternal "github.com/sunerpy/pt-tools/internal"
	"github.com/sunerpy/pt-tools/internal/transfer"
	"github.com/sunerpy/pt-tools/models"
	"github.com/sunerpy/pt-tools/thirdpart/downloader"
)

// 推送前辅种（#933）：RSS、等免费、订阅推送新种子以前，在下载器里找同一个种子，或者文件完全相同、已经下完的种子 A；
// 刷流只查不辅种（ReseedCheckSkip）；网页手动推送先只看（ReseedCheckAsk），用户选了改为辅种再建任务（ReseedCheckForce）。
// 找到 A 就在 A 所在的下载器里建一个辅种任务（复用 IYUU 辅种的状态机：暂停加入、校验到 100% 才开始做种），
// 这次不推送；记录复用辅种记录，来源写入口。不下载额外的种子文件，不占 IYUU「每站每天」的名额，也不进统计。

const (
	// pushListTTL 是下载器种子列表的缓存时间：一批推送不用每个都读一遍全部种子
	pushListTTL = 90 * time.Second
	// pushCheckTimeout 是一次检查最多等多久：读下载器的种子列表、候选的文件列表都在这个时限里，超时的算没查完
	// （跳过那台下载器、那个候选；没查完时不把在等的记录当成原种子不在了），最坏和以前一样照常推送
	pushCheckTimeout = 30 * time.Second
	// pushMaxCandidates 是最多读几个候选的文件列表
	pushMaxCandidates = 5
)

// pushListTimeout 是读一台下载器的种子列表最多等多久。各台同时读，一台卡住时不拖住别的、也给比对文件列表留出时间；
// 读这一台超时按读失败缓存（pushListTTL），下一次检查不再等它（刷流、订阅每推一个种子都要查，#933 评审）。测试里改小。
var pushListTimeout = 15 * time.Second

// pushList 是一台下载器缓存的种子列表；读失败也缓存（err 不为空），这段时间里不再等它。timedOut 是等这台超时记下的失败，
// late 是这台超时以后才读完的列表（读得慢的下载器）；调用方自己结束了（取消、到期）的不算。
type pushList struct {
	at       time.Time
	torrents []downloader.Torrent
	err      error
	timedOut bool
	late     bool
}

// pushDL 是查找范围里的一台下载器。
type pushDL struct {
	id       uint
	name     string
	dl       downloader.Downloader
	torrents []downloader.Torrent
}

// pushCand 是一个文件可能相同的候选。
type pushCand struct {
	d        *pushDL
	t        downloader.Torrent
	inTarget bool
}

var _ ptinternal.PushReseeder = (*Service)(nil)

// CheckPushReseed 查这个种子能不能改为辅种（见 ptinternal.PushReseedQuery）。没开、入口没选、没找到时返回 PushReseedNone。
func (s *Service) CheckPushReseed(ctx context.Context, q ptinternal.PushReseedQuery) (ptinternal.PushReseedResult, error) {
	none := ptinternal.PushReseedResult{}
	if q.Mode == ptinternal.ReseedCheckOff {
		return none, nil
	}
	r, err := s.row(ctx)
	if err != nil {
		return none, err
	}
	if !r.PushEnabled || !slices.Contains(pushSourcesOf(r), q.Source) {
		return none, nil
	}
	ctx, cancel := context.WithTimeout(ctx, pushCheckTimeout)
	defer cancel()
	hash := strings.ToLower(strings.TrimSpace(q.InfoHash))
	site := strings.ToLower(strings.TrimSpace(q.SiteID))
	if hash == "" || site == "" {
		return none, nil
	}

	// 已有的记录：任务进行中就不重复建。辅种没成（撤回、取消、核对没过）以后不再自动找原种子，照常推送：
	// 换一份相同的数据多半也对不上，两份轮流试会一直建任务；要再试在「记录」里手动重试。只查不辅种（刷流）照样看同一个种子
	// 在不在别处（在就不收），不再找文件相同的种子（#933 刷流评审）
	rec, result, err := s.pushRecord(ctx, hash, site)
	if err != nil {
		return none, err
	}
	ended := false
	var active *ptinternal.PushReseedResult // 只看时进行中的任务：先看选的下载器里是不是都已经有了
	switch result {
	case RecordActive:
		name := s.downloaderName(ctx, rec.DownloaderID)
		if q.Mode == ptinternal.ReseedCheckSkip {
			return ptinternal.PushReseedResult{
				Action: ptinternal.PushReseedSameData, DownloaderID: rec.DownloaderID, DownloaderName: name,
				Message: fmt.Sprintf("已在下载器 %s 里辅种（任务 %d），不收", name, derefUint(rec.JobID)),
			}, nil
		}
		res := ptinternal.PushReseedResult{
			Action: ptinternal.PushReseedQueued, DownloaderID: rec.DownloaderID, DownloaderName: name, JobID: derefUint(rec.JobID),
			Message: fmt.Sprintf("已在下载器 %s 里辅种（任务 %d），这次没有推送", name, derefUint(rec.JobID)),
		}
		if q.Mode != ptinternal.ReseedCheckAsk {
			return res, nil
		}
		active = &res
	case RecordRolledBack, RecordCanceled:
		ended = true
	case RecordFailed:
		ended = !rec.Retryable
	}
	if ended && q.Mode != ptinternal.ReseedCheckSkip {
		return none, nil
	}
	now := s.cfg.Now()
	// 等原种子下完的时间用完了（还在等、或者后台已经按到期改成了失败）：不再新开一段等待；原种子这时下完了照样辅种
	waitOver := rec.ID != 0 && rec.WaitUntil != nil && !now.Before(*rec.WaitUntil)

	// 网页手动推送先问时现读种子列表：用户在下载器里看到原种子刚下完就再推，缓存里还是旧进度（#933 网页推送评审）；
	// 读失败、超时的照旧 pushListTTL 内不再等，读得慢的用晚到的那份（见 pushTorrents）。用户选了改为辅种（Force）时
	// 用先问时刚读的这份，挑到的原种子和弹窗里说的是同一个，也不再读一遍
	dls, failed := s.pushDownloaders(ctx, r, q.Mode == ptinternal.ReseedCheckAsk)
	// ask 是只看时报出结果前的最后一步：选的下载器里都已经有这个种子（包括辅种任务正往里加的）时不报，照常推送每一台
	// 都会报已经有了，改为辅种也推不进去（#933 网页推送评审）。要报的时候才查，不占找原种子的时间
	ask := func(res ptinternal.PushReseedResult) ptinternal.PushReseedResult {
		if s.targetsHold(ctx, q.TargetDownloaderIDs, hash, dls, failed) {
			return none
		}
		return res
	}
	if active != nil {
		return ask(*active), nil
	}
	targets := map[uint]bool{}
	for _, id := range q.TargetDownloaderIDs {
		targets[id] = true
	}
	// 同一个种子已经在别的下载器里：不推（不记成已推送：那台下载器里的不一定是 pt-tools 加的）。刷流任务正在管的不算：
	// 刷流按自己的规则随时会删（按刷流记录认，同自动删种；交还了的算已有）
	for _, d := range dls {
		if targets[d.id] {
			continue
		}
		for _, t := range d.torrents {
			if strings.EqualFold(t.InfoHash, hash) && !s.brushHolds(ctx, d.id, hash) {
				res := ptinternal.PushReseedResult{
					Action: ptinternal.PushReseedElsewhere, DownloaderID: d.id, DownloaderName: d.name, SourceName: t.Name,
					Message: fmt.Sprintf("同一个种子已经在下载器 %s 里，没有再推", d.name),
				}
				if q.Mode == ptinternal.ReseedCheckAsk {
					res = ask(res)
				}
				return res, nil
			}
		}
	}

	if ended {
		return none, nil // 只查不辅种：辅种没成过的不再找文件相同的种子
	}
	if q.Mode == ptinternal.ReseedCheckForce && q.Chosen != nil && q.Chosen.Hash != "" {
		return s.forceChosen(ctx, q, dls, failed, hash, site, now)
	}
	waiting := rec.ID != 0 && rec.State == models.ReseedWaiting
	var prefer candKey
	if waiting {
		prefer = candKey{rec.DownloaderID, strings.ToLower(rec.SourceHash)}
	}
	full, partial, layout, unchecked := s.findSameFiles(ctx, q, hash, dls, targets, prefer)
	switch q.Mode {
	case ptinternal.ReseedCheckSkip:
		// 只查不辅种（刷流）：下载器里已有这份数据就不收，不建任务、不等，也不动别的入口在等的记录
		switch {
		case full != nil:
			return sameData(full, "已有文件完全相同的种子"), nil
		case partial != nil:
			return sameData(partial, "有文件完全相同、还在下载的种子"), nil
		}
		return none, nil
	case ptinternal.ReseedCheckAsk:
		// 只看（网页手动推送先问用户）：报出找到的，不建任务、不等、不写记录
		switch {
		case full != nil:
			return ask(found(full, true)), nil
		case partial != nil:
			return ask(found(partial, false)), nil
		}
		return none, nil
	}
	switch {
	case full != nil:
		res, err := s.enqueuePushReseed(ctx, q, hash, site, full, layout, now)
		if errors.Is(err, errSourceGone) {
			// 查完候选以后原种子被删了：去掉它再找一次（同一份数据可能还有别的种子留着）
			if again, _, lay, _ := s.findSameFiles(ctx, q, hash, withoutTorrent(dls, full), targets, prefer); again != nil {
				full = again
				res, err = s.enqueuePushReseed(ctx, q, hash, site, again, lay, now)
			}
		}
		if errors.Is(err, errExcluded) {
			if waiting && q.Mode != ptinternal.ReseedCheckForce {
				s.endPushWait(ctx, rec.ID, err.Error()+"，照常推送")
			}
			return ptinternal.PushReseedResult{Message: err.Error()}, nil
		}
		if errors.Is(err, errSourceGone) || errors.Is(err, errSourceUnknown) {
			// 照常推送，在等原种子下完的记录结束等待；用户选了改为辅种时不推、写明原因，也不动别的入口在等的记录
			msg := fmt.Sprintf("下载器 %s 里的「%s」刚删掉了", full.d.name, full.t.Name)
			if errors.Is(err, errSourceUnknown) {
				msg = fmt.Sprintf("确认不了下载器 %s 里还有「%s」（%s）", full.d.name, full.t.Name, unknownCause(err))
			}
			s.cfg.Logger.Infof("[推送前辅种] %s %s：%s，这次没有改为辅种", site, q.TorrentID, msg)
			if waiting && q.Mode != ptinternal.ReseedCheckForce {
				s.endPushWait(ctx, rec.ID, msg+"，照常推送")
			}
			if q.Mode == ptinternal.ReseedCheckForce {
				return ptinternal.PushReseedResult{Message: msg + "，这次没有推送；可以再推一次重新找"}, nil
			}
			return ptinternal.PushReseedResult{Message: msg + "，这次没有改为辅种"}, nil
		}
		return res, err
	case partial != nil && q.Mode == ptinternal.ReseedCheckAuto && pushIncompleteOf(r) == models.ReseedPushWait && !waitOver:
		return s.waitForSource(ctx, q, hash, site, rec, partial, now)
	case q.Mode == ptinternal.ReseedCheckForce:
		// 用户选了改为辅种却没找到：不动别的入口在等的记录
	case waiting && waitOver:
		s.endPushWait(ctx, rec.ID, fmt.Sprintf("等原种子下完等到 %s 还没下完，照常推送", rec.WaitUntil.In(now.Location()).Format("01-02 15:04")))
	case waiting && pushIncompleteOf(r) == models.ReseedPushWait && sourceUnknown(rec, failed, dls, unchecked[prefer]):
		// 在等的那个原种子这次没看清（它所在的下载器读不了、超时，或者读不到它的文件列表）：不当成不在了，接着等
		return ptinternal.PushReseedResult{
			Action: ptinternal.PushReseedWaiting, DownloaderID: rec.DownloaderID, DownloaderName: s.downloaderName(ctx, rec.DownloaderID),
			Message: rec.Message,
		}, nil
	case waiting:
		s.endPushWait(ctx, rec.ID, "文件相同的原种子不在了或者不再下载，照常推送")
	}
	return none, nil
}

// forceChosen 是用户在弹窗里同意了改为辅种：只核对弹窗里的那个原种子，不重新挑（缓存在先问以后会变：读得慢的那台晚到的列表、
// 别的推送让缓存失效，重挑可能加进弹窗没说的那台）。原种子按查找范围里那台下载器的种子列表认：那台的列表还在缓存期里时就是
// 先问时读到的那份（读得慢的那台也不用再等）；过期了或者被丢掉了就重读，读得慢的那台这时会读不到、这次不推。还在、下完了、
// 不在校验、没有进行中的任务、文件和新种子完全相同、那台里还没有新种子，对得上就建辅种任务，对不上就这次不推、写明原因
// （#933 网页推送评审）。同一个种子在别的下载器里的情况调用方已经查过。
func (s *Service) forceChosen(ctx context.Context, q ptinternal.PushReseedQuery, dls []*pushDL, failed map[uint]bool,
	hash, site string, now time.Time,
) (ptinternal.PushReseedResult, error) {
	missed := func(format string, args ...any) (ptinternal.PushReseedResult, error) {
		return ptinternal.PushReseedResult{Message: fmt.Sprintf(format, args...) + "，这次没有推送；可以再推一次重新找"}, nil
	}
	id, src := q.Chosen.DownloaderID, strings.ToLower(strings.TrimSpace(q.Chosen.Hash))
	var d *pushDL
	for _, x := range dls {
		if x.id == id {
			d = x
			break
		}
	}
	if d == nil {
		name := s.downloaderName(ctx, id)
		if failed[id] || failed[allDownloaders] {
			return missed("读不了下载器 %s 的种子列表", name)
		}
		return missed("下载器 %s 已经停用，或者不在推送前辅种的查找范围里了", name)
	}
	var t *downloader.Torrent
	for i := range d.torrents {
		switch h := strings.ToLower(d.torrents[i].InfoHash); h {
		case hash:
			return elsewhereIn(d), nil
		case src:
			t = &d.torrents[i]
		}
	}
	dctx, cancel := context.WithTimeout(ctx, pushListTimeout)
	defer cancel()
	// 列表是先问时读的：那以后新种子进了这台的话，辅种任务加不进去，问一下（问不清就不推）
	has, err := withCtx(dctx, func() (bool, error) { return d.dl.CheckTorrentExists(hash) })
	if err != nil {
		return missed("问不了下载器 %s 里有没有这个种子（%v）", d.name, err)
	}
	if has {
		return elsewhereIn(d), nil
	}
	if t == nil {
		return missed("下载器 %s 里已经没有弹窗里的那个种子", d.name)
	}
	files, err := TorrentFiles(q.TorrentData)
	if err != nil || len(files) == 0 {
		return missed("新种子的文件列表读不出来")
	}
	var total int64
	for _, f := range files {
		total += f.Size
	}
	if !(t.IsCompleted || t.Progress >= 1) || t.State == downloader.TorrentChecking || t.State == downloader.TorrentError {
		return missed("下载器 %s 里的「%s」现在不是下完的状态", d.name, t.Name)
	}
	var active int64
	if jErr := s.cfg.DB.WithContext(ctx).Model(&models.TorrentTransferJob{}).
		Where("info_hash = ? AND state IN ?", src, models.TransferActiveStates).Count(&active).Error; jErr != nil {
		return ptinternal.PushReseedResult{}, fmt.Errorf("读取进行中的任务失败: %w", jErr)
	}
	if active > 0 {
		return missed("下载器 %s 里的「%s」正在转移或辅种", d.name, t.Name)
	}
	got, err := withCtx(dctx, func() ([]downloader.TorrentFile, error) { return d.dl.GetTorrentFiles(t.ID) })
	if err != nil {
		return missed("读不到下载器 %s 里「%s」的文件列表（%v）", d.name, t.Name, err)
	}
	lay, ok, _ := MatchLayout(files, DownloaderFiles(got))
	ok = ok && t.TotalSize == total && (lay == downloader.ContentLayoutOriginal || d.dl.GetType() == downloader.DownloaderQBittorrent)
	for _, f := range got {
		ok = ok && f.Priority > 0 && f.Progress >= 1
	}
	if !ok {
		return missed("下载器 %s 里的「%s」和新种子的文件对不上，或者没有下全", d.name, t.Name)
	}
	res, err := s.enqueuePushReseed(ctx, q, hash, site, &pushCand{d: d, t: *t}, lay, now)
	switch {
	case errors.Is(err, errExcluded):
		return missed("%s", err)
	case errors.Is(err, errSourceGone):
		return missed("下载器 %s 里已经没有弹窗里的那个种子", d.name)
	case errors.Is(err, errSourceUnknown):
		return missed("确认不了下载器 %s 里还有「%s」（%s）", d.name, t.Name, unknownCause(err))
	}
	return res, err
}

// withoutTorrent 是去掉了候选 a 那个种子的 dls：复制一份，不改缓存里的种子列表。
func withoutTorrent(dls []*pushDL, a *pushCand) []*pushDL {
	out := make([]*pushDL, len(dls))
	for i, d := range dls {
		if d != a.d {
			out[i] = d
			continue
		}
		cp := *d
		cp.torrents = slices.DeleteFunc(slices.Clone(d.torrents), func(t downloader.Torrent) bool {
			return strings.EqualFold(t.InfoHash, a.t.InfoHash)
		})
		out[i] = &cp
	}
	return out
}

// elsewhereIn 是「同一个种子已经在这台下载器里」的结果。
func elsewhereIn(d *pushDL) ptinternal.PushReseedResult {
	return ptinternal.PushReseedResult{
		Action: ptinternal.PushReseedElsewhere, DownloaderID: d.id, DownloaderName: d.name,
		Message: fmt.Sprintf("同一个种子已经在下载器 %s 里，没有再推", d.name),
	}
}

// found 是只看时「找到了文件完全相同的种子」的结果。
func found(a *pushCand, complete bool) ptinternal.PushReseedResult {
	what := "已有文件完全相同的种子"
	if !complete {
		what = fmt.Sprintf("有文件完全相同、还没下完（%.0f%%）的种子", a.t.Progress*100)
	}
	return ptinternal.PushReseedResult{
		Action: ptinternal.PushReseedFound, DownloaderID: a.d.id, DownloaderName: a.d.name, SourceName: a.t.Name,
		SourceHash: strings.ToLower(a.t.InfoHash), SourceComplete: complete, SourceProgress: a.t.Progress,
		Message: fmt.Sprintf("下载器 %s 里%s「%s」", a.d.name, what, a.t.Name),
	}
}

// sameData 是只查不辅种时「下载器里已有这份数据」的结果。
func sameData(a *pushCand, what string) ptinternal.PushReseedResult {
	return ptinternal.PushReseedResult{
		Action: ptinternal.PushReseedSameData, DownloaderID: a.d.id, DownloaderName: a.d.name, SourceName: a.t.Name,
		Message: fmt.Sprintf("下载器 %s 里%s「%s」，不收", a.d.name, what, a.t.Name),
	}
}

// brushHolds 报告这台下载器上刷流任务正在管这个种子（按刷流记录认，同自动删种；交还了的不算）。查不了时按不是算：
// 下载器里的同一个种子算已有，不推。
func (s *Service) brushHolds(ctx context.Context, dlID uint, hash string) bool {
	held, err := models.NewBrushRepository(s.cfg.DB.WithContext(ctx)).HoldsOn(dlID, hash)
	if err != nil {
		if !strings.Contains(err.Error(), "no such table") {
			s.cfg.Logger.Warnf("[推送前辅种] 读取刷流记录失败，按已有算: %v", err)
		}
		return false
	}
	return held
}

// targetsHold 报告这次推送选的下载器里都已经有这个种子（只看时用）。不在查找范围里的那几台只问这一个种子在不在
// （不读全部种子，最多等 targetCheckTimeout）；有一台问不了时按不知道算（返回假，照旧问）。
func (s *Service) targetsHold(ctx context.Context, ids []uint, hash string, dls []*pushDL, failed map[uint]bool) bool {
	if len(ids) == 0 || failed[allDownloaders] {
		return false
	}
	byID := make(map[uint]*pushDL, len(dls))
	for _, d := range dls {
		byID[d.id] = d
	}
	for _, id := range ids {
		d := byID[id]
		if d == nil {
			if failed[id] {
				return false
			}
			if !s.targetHas(ctx, id, hash) {
				return false
			}
			continue
		}
		if !slices.ContainsFunc(d.torrents, func(t downloader.Torrent) bool { return strings.EqualFold(t.InfoHash, hash) }) {
			return false
		}
	}
	return true
}

// targetCheckTimeout 是只看时问一台不在查找范围里的下载器有没有这个种子最多等多久（给比对文件列表留出时间）。测试里改小。
var targetCheckTimeout = 5 * time.Second

// targetHas 问这台下载器有没有这个种子；取不到下载器、问不了、超时时返回假。
func (s *Service) targetHas(ctx context.Context, id uint, hash string) bool {
	dctx, cancel := context.WithTimeout(ctx, targetCheckTimeout)
	defer cancel()
	dl, _, err := s.downloader(dctx, id)
	if err != nil {
		return false
	}
	has, err := withCtx(dctx, func() (bool, error) { return dl.CheckTorrentExists(hash) })
	return err == nil && has
}

// allDownloaders 是 failed 里「哪台都没读到」（读不了下载器设置）的键；下载器的编号从 1 开始。
const allDownloaders uint = 0

// candKey 认一个候选：下载器与小写 info hash。
type candKey struct {
	dlID uint
	hash string
}

// sourceUnknown 报告在等的那个原种子这次没看清：它所在的下载器在查找范围里却读不了（不可用、读失败、超时），
// 或者它还在那台的列表里、还在下，但这次没比对到（读不到文件列表、超时）。别的下载器读不了不算。
func sourceUnknown(rec models.ReseedRecord, failed map[uint]bool, dls []*pushDL, unchecked bool) bool {
	if failed[rec.DownloaderID] || failed[allDownloaders] {
		return true
	}
	for _, d := range dls {
		if d.id != rec.DownloaderID {
			continue
		}
		for _, t := range d.torrents {
			if strings.EqualFold(t.InfoHash, rec.SourceHash) {
				return unchecked && stillComing(t)
			}
		}
	}
	return false
}

// stillComing 报告种子还在下（下载、排队）或者在校验：值得等它。暂停、停止、出错的不知道什么时候下完，不等。
func stillComing(t downloader.Torrent) bool {
	switch t.State {
	case downloader.TorrentChecking:
		return true
	case downloader.TorrentDownloading, downloader.TorrentQueued:
		return !(t.IsCompleted || t.Progress >= 1)
	}
	return false
}

// pushRecord 读这个站点这个种子的辅种记录与它现在的结果；没有时 rec.ID 为 0。
func (s *Service) pushRecord(ctx context.Context, hash, site string) (models.ReseedRecord, string, error) {
	var rec models.ReseedRecord
	if err := s.cfg.DB.WithContext(ctx).Where("info_hash = ? AND site_name = ?", hash, site).Limit(1).Find(&rec).Error; err != nil {
		return rec, "", fmt.Errorf("读取辅种记录失败: %w", err)
	}
	if rec.ID == 0 {
		return rec, "", nil
	}
	result, err := s.resultOf(ctx, rec)
	return rec, result, err
}

// resultOf 是一条记录的结果（看任务现在的状态，规则同 recordResult）。
func (s *Service) resultOf(ctx context.Context, rec models.ReseedRecord) (string, error) {
	var job models.TorrentTransferJob
	exists := false
	if rec.JobID != nil {
		if err := s.cfg.DB.WithContext(ctx).Select("id", "state").Where("id = ?", *rec.JobID).Limit(1).Find(&job).Error; err != nil {
			return "", fmt.Errorf("读取辅种任务失败: %w", err)
		}
		exists = job.ID != 0
	}
	return recordResult(rec.State, exists, job.State), nil
}

// pushDownloaders 是查找范围里的下载器（设置里选的，空是全部启用的；按 id），带缓存的种子列表。读不到的跳过，
// 记进 failed（这次没看清那台）。
func (s *Service) pushDownloaders(ctx context.Context, r models.ReseedSetting, fresh bool) (out []*pushDL, failed map[uint]bool) {
	db := s.cfg.DB.WithContext(ctx).Where("enabled = ?", true)
	if ids := decodeUints(r.PushDownloaderIDs); len(ids) > 0 {
		db = db.Where("id IN ?", ids)
	}
	var rows []models.DownloaderSetting
	failed = map[uint]bool{}
	if err := db.Order("id").Find(&rows).Error; err != nil {
		s.cfg.Logger.Warnf("[推送前辅种] 读取下载器失败: %v", err)
		failed[allDownloaders] = true
		return nil, failed
	}
	// 各台同时读（见 pushListTimeout），结果按下载器编号排
	got := make([]*pushDL, len(rows))
	var wg sync.WaitGroup
	for i, row := range rows {
		wg.Add(1)
		go func() {
			defer wg.Done()
			got[i] = s.pushDownloader(ctx, row, fresh)
		}()
	}
	wg.Wait()
	out = make([]*pushDL, 0, len(rows))
	for i, d := range got {
		if d == nil {
			failed[rows[i].ID] = true
			continue
		}
		out = append(out, d)
	}
	return out, failed
}

// pushDownloader 读一台下载器：取下载器（可能在等重连）和读种子列表一共最多等 pushListTimeout，读不到时返回 nil。
// 上一次读失败、超时还在缓存期里的不再等它；fresh 为真时不用缓存里读成功的列表（见 pushTorrents）。
func (s *Service) pushDownloader(ctx context.Context, row models.DownloaderSetting, fresh bool) *pushDL {
	if l, ok := s.cachedPushList(row.ID); ok && l.err != nil {
		s.cfg.Logger.Warnf("[推送前辅种] 读取 %s 的种子失败，跳过: %v", row.Name, l.err)
		return nil
	}
	dctx, cancel := context.WithTimeout(ctx, pushListTimeout)
	defer cancel()
	start, gen := s.cfg.Now(), s.pushListGen(row.ID)
	dl, set, err := s.downloader(dctx, row.ID)
	if err != nil {
		if dctx.Err() != nil && ctx.Err() == nil {
			// 等这台下载器（例如在等重连）超时：和读种子列表超时一样缓存，下一次检查不再等它
			s.storePushList(row.ID, pushList{at: start, err: fmt.Errorf("等下载器超时: %w", err), timedOut: true}, gen)
		}
		s.cfg.Logger.Warnf("[推送前辅种] 下载器 %s 不可用，跳过: %v", row.Name, err)
		return nil
	}
	torrents, err := s.pushTorrents(ctx, dctx, row.ID, dl, fresh)
	if err != nil {
		s.cfg.Logger.Warnf("[推送前辅种] 读取 %s 的种子失败，跳过: %v", set.Name, err)
		return nil
	}
	return &pushDL{id: row.ID, name: set.Name, dl: dl, torrents: torrents}
}

// cachedPushList 是这台下载器还在缓存期里的种子列表（或读失败的结果）。
func (s *Service) cachedPushList(id uint) (pushList, bool) {
	s.pushMu.Lock()
	defer s.pushMu.Unlock()
	now := s.cfg.Now()
	l, ok := s.pushLists[id]
	if !ok || !listFresh(l, now) {
		return pushList{}, false
	}
	return l, true
}

// listFresh 报告缓存的这一条还在缓存期里。
func listFresh(l pushList, now time.Time) bool {
	return now.Sub(l.at) < pushListTTL && !now.Before(l.at)
}

// pushListGen 是这台下载器的列表缓存现在的代数（见 Service.pushGen）。
func (s *Service) pushListGen(id uint) uint64 {
	s.pushMu.Lock()
	defer s.pushMu.Unlock()
	return s.pushGen[id]
}

// storePushList 缓存一次读的结果；已经有更新的结果（at 更晚）、或者这次读开始以后缓存被丢掉过（gen 变了）时不存。
// 等这台超时的结果不看 gen：它不带列表，存下它不会把缺刚加种子的列表当新的用，不存的话读得慢的下载器每次都要重新等满时限
// （#933 刷流评审）。
func (s *Service) storePushList(id uint, l pushList, gen uint64) {
	s.pushMu.Lock()
	defer s.pushMu.Unlock()
	if s.pushGen[id] != gen && !l.timedOut {
		return
	}
	if s.pushLists == nil {
		s.pushLists = map[uint]pushList{}
	}
	if old, ok := s.pushLists[id]; ok && old.at.After(l.at) {
		return
	}
	s.pushLists[id] = l
}

// pushTorrents 是一台下载器的全部种子（缓存 pushListTTL；读失败、读这一台超时也缓存这么久）。读下载器的方法不收 ctx，
// 放在协程里等，等到 dctx（这一台的时限）到期为止。超时以后那次读照样读完：读完时把结果存进缓存（时间记读完的时候），
// 种子多、要读十几秒以上的下载器下一次检查就用这份，不会每次都超时。这次检查本身到期了、调用方取消了时不缓存超时。
// fresh 为真时不用缓存、现读一次（读的结果照样存进缓存）：只有超时以后才读完的列表（读得慢的下载器，现读多半也读不完）
// 照用；现读超时时用缓存里还没过期的列表，不拿超时盖掉它。读失败、超时还在缓存期里的那台，pushDownloader 已经跳过了。
func (s *Service) pushTorrents(ctx, dctx context.Context, id uint, dl downloader.Downloader, fresh bool) ([]downloader.Torrent, error) {
	cached, hasCached := s.cachedPushList(id)
	if hasCached && (!fresh || cached.late) {
		return cached.torrents, cached.err
	}
	start, gen := s.cfg.Now(), s.pushListGen(id)
	type result struct {
		torrents []downloader.Torrent
		err      error
	}
	ch := make(chan result, 1)
	var timedOut atomic.Bool // 这台自己超时了（调用方还没结束）：读完的列表算晚到
	go func() {
		torrents, err := dl.GetAllTorrents()
		s.storePushList(id, pushList{at: s.cfg.Now(), torrents: torrents, err: err, late: timedOut.Load()}, gen)
		ch <- result{torrents, err}
	}()
	select {
	case r := <-ch:
		return r.torrents, r.err
	case <-dctx.Done():
		if ctx.Err() == nil {
			timedOut.Store(true)
		}
		if hasCached && cached.err == nil {
			return cached.torrents, nil // 现读超时：用缓存里的，不拿超时盖掉它
		}
		err := fmt.Errorf("等下载器超时: %w", dctx.Err())
		if ctx.Err() == nil {
			s.storePushList(id, pushList{at: start, err: err, timedOut: true}, gen)
		}
		return nil, err
	}
}

// withCtx 在协程里调用不看 ctx 的 fn，ctx 到期就不再等它（fn 自己跑完后结果丢掉）。
func withCtx[T any](ctx context.Context, fn func() (T, error)) (T, error) {
	type result struct {
		v   T
		err error
	}
	ch := make(chan result, 1)
	go func() {
		v, err := fn()
		ch <- result{v, err}
	}()
	select {
	case r := <-ch:
		return r.v, r.err
	case <-ctx.Done():
		var zero T
		return zero, fmt.Errorf("等下载器超时: %w", ctx.Err())
	}
}

// ForgetPushList 让这台下载器下一次重读种子列表（推送往它里面加了种子以后，见 internal.ForgetPushList）；已经开始的读的结果
// 也不再存。缓存期里是等这台超时的结果、或者超时以后才读完的列表时不动：那台读得慢，丢掉的话下一次检查又要等满时限、
// 还是读不到；晚到的列表照旧存、照旧用（缺刚加的这几个，和以前一样）。很快就报错的失败（连不上等）、过了缓存期的照常丢
// （#933 刷流评审）。
func (s *Service) ForgetPushList(downloaderID uint) {
	s.pushMu.Lock()
	defer s.pushMu.Unlock()
	now := s.cfg.Now() // 拿到锁以后再读时钟：拿锁前刚存进来的条目不会被当成过期
	if l, ok := s.pushLists[downloaderID]; ok && (l.timedOut || l.late) && listFresh(l, now) {
		return
	}
	s.dropPushListLocked(downloaderID)
}

// PushReseedEnabled 报告这个入口现在查不查推送前辅种：设置开着、来源里选了它。读不到设置时按查（宁可不重下）。
func (s *Service) PushReseedEnabled(ctx context.Context, source string) bool {
	r, err := s.row(ctx)
	if err != nil {
		return true
	}
	return r.PushEnabled && slices.Contains(pushSourcesOf(r), source)
}

// skipCheck 定下新建的辅种任务加入时跳不跳过校验（#1033）：设置里开着、原种子所在的下载器是 qBittorrent
// （只有它认跳过校验），而且原种子每个文件都要下载、都下完了（files 是下载器里原种子的文件列表）。
// 读不到设置、读不到文件时一律不跳过，照常校验。
func (s *Service) skipCheck(ctx context.Context, dl downloader.Downloader, files []downloader.TorrentFile) bool {
	return allFilesDone(files) && s.skipCheckEnabled(ctx, dl)
}

// skipCheckEnabled 报告设置里开了辅种跳过校验、下载器是 qBittorrent；读不到设置时按没开
func (s *Service) skipCheckEnabled(ctx context.Context, dl downloader.Downloader) bool {
	if dl == nil || dl.GetType() != downloader.DownloaderQBittorrent {
		return false
	}
	r, err := s.row(ctx)
	return err == nil && r.SkipHashCheck
}

// allFilesDone 报告文件列表里每个文件都要下载（优先级不是 0）、都下完了；空列表不算
func allFilesDone(files []downloader.TorrentFile) bool {
	if len(files) == 0 {
		return false
	}
	for _, f := range files {
		if f.Priority <= 0 || f.Progress < 1 {
			return false
		}
	}
	return true
}

// dropPushList 让这台下载器下一次重读种子列表，总是丢（不管是不是读得慢的那台）；已经开始的读的结果也不再存。
func (s *Service) dropPushList(id uint) {
	s.pushMu.Lock()
	defer s.pushMu.Unlock()
	s.dropPushListLocked(id)
}

// dropPushListLocked 是 dropPushList 的本体，调用方持有 pushMu。
func (s *Service) dropPushListLocked(id uint) {
	delete(s.pushLists, id)
	if s.pushGen == nil {
		s.pushGen = map[uint]uint64{}
	}
	s.pushGen[id]++
}

// findSameFiles 在范围里找文件和新种子完全相同的种子：返回已经下完的（full，带内容布局），没有时返回第一个还在下的（partial）。
// 候选是总大小相同、不出错、没有进行中的任务的种子，prefer（在等的那个原种子）最先，其次目标下载器里的，最多读
// pushMaxCandidates 个候选的文件列表。unchecked 是这次没比对到的候选（有进行中的任务、读不到文件列表、超出上限、超时，
// 或者读不了进行中的任务时全部）：没找到不等于没有。
func (s *Service) findSameFiles(ctx context.Context, q ptinternal.PushReseedQuery, hash string, dls []*pushDL,
	targets map[uint]bool, prefer candKey,
) (full, partial *pushCand, layout string, unchecked map[candKey]bool) {
	unchecked = map[candKey]bool{}
	files, err := TorrentFiles(q.TorrentData)
	if err != nil || len(files) == 0 {
		return nil, nil, "", unchecked
	}
	var total int64
	for _, f := range files {
		total += f.Size
	}
	// 已经有这个种子的下载器里不挑原种子：辅种加不进去（同一个种子已经在那台里，例如刷流在管的、网页推送选的另一台），
	// 建了任务也只会失败，还会改写那条辅种记录
	holds := map[uint]bool{}
	for _, d := range dls {
		for _, t := range d.torrents {
			if strings.EqualFold(t.InfoHash, hash) {
				holds[d.id] = true
				break
			}
		}
	}
	var cands []pushCand
	var hashes []string
	for _, d := range dls {
		if holds[d.id] {
			continue
		}
		var filter sourceFilter
		checked := false
		var checkErr error
		for _, t := range d.torrents {
			h := strings.ToLower(t.InfoHash)
			if h == "" || h == hash || t.TotalSize != total || t.State == downloader.TorrentError {
				continue
			}
			// 刷流推送前只查重，排除目录里的相同文件也不能重复下载。
			if q.Mode != ptinternal.ReseedCheckSkip {
				if !checked {
					filter, checkErr = loadSourceFilter(s.cfg.DB.WithContext(ctx), d.id)
					checked = true
					if checkErr != nil {
						s.cfg.Logger.Warnf("[推送前辅种] 核实 %s 的辅种来源失败: %v", d.name, checkErr)
					}
				}
				if checkErr != nil {
					unchecked[candKey{d.id, h}] = true
					continue
				}
				if filter.reason(h, t.SavePath) != "" {
					continue
				}
			}
			cands = append(cands, pushCand{d: d, t: t, inTarget: targets[d.id]})
			hashes = append(hashes, h)
		}
	}
	if len(cands) == 0 {
		return nil, nil, "", unchecked
	}
	keyOf := func(c *pushCand) candKey { return candKey{c.d.id, strings.ToLower(c.t.InfoHash)} }
	busy := map[string]bool{}
	var active []string
	if err := s.cfg.DB.WithContext(ctx).Model(&models.TorrentTransferJob{}).
		Where("info_hash IN ? AND state IN ?", hashes, models.TransferActiveStates).Pluck("info_hash", &active).Error; err != nil {
		s.cfg.Logger.Warnf("[推送前辅种] 读取进行中的任务失败，照常推送: %v", err)
		for i := range cands {
			unchecked[keyOf(&cands[i])] = true
		}
		return nil, nil, "", unchecked
	}
	for _, h := range active {
		busy[strings.ToLower(h)] = true
	}
	sort.SliceStable(cands, func(i, j int) bool {
		a, b := cands[i], cands[j]
		if pa, pb := keyOf(&a) == prefer, keyOf(&b) == prefer; pa != pb {
			return pa
		}
		if a.inTarget != b.inTarget {
			return a.inTarget
		}
		if a.d.id != b.d.id {
			return a.d.id < b.d.id
		}
		if a.t.DateAdded != b.t.DateAdded {
			return a.t.DateAdded < b.t.DateAdded
		}
		return strings.ToLower(a.t.InfoHash) < strings.ToLower(b.t.InfoHash)
	})
	read := 0
	for i := range cands {
		c := &cands[i]
		if busy[strings.ToLower(c.t.InfoHash)] {
			unchecked[keyOf(c)] = true
			continue
		}
		if read >= pushMaxCandidates || ctx.Err() != nil {
			for j := i; j < len(cands); j++ { // 后面的候选没有看
				unchecked[keyOf(&cands[j])] = true
			}
			return nil, partial, "", unchecked
		}
		read++
		got, err := withCtx(ctx, func() ([]downloader.TorrentFile, error) { return c.d.dl.GetTorrentFiles(c.t.ID) })
		if err != nil {
			s.cfg.Logger.Warnf("[推送前辅种] 读取「%s」的文件列表失败，跳过: %v", c.t.Name, err)
			unchecked[keyOf(c)] = true
			continue
		}
		lay, ok, _ := MatchLayout(files, DownloaderFiles(got))
		// 只有 qBittorrent 认内容布局；Transmission 一律按种子原样放
		if !ok || (lay != downloader.ContentLayoutOriginal && c.d.dl.GetType() != downloader.DownloaderQBittorrent) {
			continue
		}
		done := true
		skipped := false
		for _, f := range got {
			if f.Priority <= 0 {
				skipped = true // 有不下载的文件：数据不全
				break
			}
			if f.Progress < 1 {
				done = false
			}
		}
		if skipped {
			continue
		}
		if done && (c.t.IsCompleted || c.t.Progress >= 1) && c.t.State != downloader.TorrentChecking {
			return c, nil, lay, unchecked
		}
		// 还在下的才等；暂停、停止的不知道什么时候下完，不等
		if partial == nil && stillComing(c.t) {
			partial = c
		}
	}
	return nil, partial, "", unchecked
}

// enqueuePushReseed 在原种子 A 所在的下载器里建辅种任务，同一个事务里写辅种记录（来源是入口）。
func (s *Service) enqueuePushReseed(ctx context.Context, q ptinternal.PushReseedQuery, hash, site string, a *pushCand,
	layout string, now time.Time,
) (ptinternal.PushReseedResult, error) {
	src := a.t
	job := models.TorrentTransferJob{
		TargetDownloaderID: a.d.id, InfoHash: hash, Name: cmp.Or(q.Title, src.Name), TotalSize: src.TotalSize,
		// 种子记录的键：收尾时改的是入口建的那条记录
		SiteName: site, TorrentID: q.TorrentID,
		SourceSavePath: src.SavePath, TargetSavePath: src.SavePath, ContentLayout: layout,
		Category: cmp.Or(q.Category, src.Category), Tags: joinTags(q.Tags, site),
		TorrentData: q.TorrentData, Origin: models.JobOriginPush,
	}
	// 挑原种子时已经要求每个文件都下完；跳过校验前按下载器里现在的文件列表再核对一次
	if s.skipCheckEnabled(ctx, a.d.dl) {
		if files, ferr := withCtx(ctx, func() ([]downloader.TorrentFile, error) { return a.d.dl.GetTorrentFiles(src.ID) }); ferr == nil {
			job.SkipCheck = allFilesDone(files)
		}
	}
	check := "校验到 100% 才开始做种"
	if job.SkipCheck {
		check = "不校验、马上开始做种（设置里开了辅种跳过校验）"
	}
	msg := fmt.Sprintf("已改为辅种：下载器 %s 里有文件完全相同的种子「%s」，新种子加进 %s，%s，不再下载",
		a.d.name, src.Name, a.d.name, check)
	err := s.enqueueHeld(ctx, a.d.dl, src.InfoHash, &job, func(tx *gorm.DB) error {
		// 查完候选以后原种子才开始转移的，在建任务的事务里再挡一次（同 IYUU 辅种）
		if terr := transfer.CheckSourceNotTransferring(tx, a.d.id, src.InfoHash); terr != nil {
			return terr
		}
		// 入口提供了 H&R 保护时，和辅种任务一起提交；失败则整笔回滚，后台不会先拿到任务。
		if q.OnEnqueue != nil {
			if err := q.OnEnqueue(tx); err != nil {
				return err
			}
		}
		return upsertPushRecord(tx, &models.ReseedRecord{
			InfoHash: hash, SiteName: site, TorrentID: cmp.Or(q.DetailID, q.TorrentID), SourceHash: strings.ToLower(src.InfoHash),
			DownloaderID: a.d.id, Name: cmp.Or(q.Title, src.Name), State: models.ReseedQueued, Message: msg, JobID: &job.ID,
			Origin: q.Source,
		}, now)
	})
	res := ptinternal.PushReseedResult{
		Action: ptinternal.PushReseedQueued, DownloaderID: a.d.id, DownloaderName: a.d.name, SourceName: src.Name,
	}
	switch {
	case errors.Is(err, transfer.ErrJobActive):
		res.Message = fmt.Sprintf("这个种子已经有进行中的任务（下载器 %s），这次没有推送", a.d.name)
		return res, nil
	case errors.Is(err, errExcluded):
		return ptinternal.PushReseedResult{}, err
	case errors.Is(err, transfer.ErrSourceTransferring):
		// 原种子正在转移：拿它辅种，新种子会和转走或撤回的那份跨下载器共用数据。照常推送
		s.cfg.Logger.Infof("[推送前辅种] %s %s：原种子「%s」正在转移，照常推送", site, q.TorrentID, src.Name)
		return ptinternal.PushReseedResult{}, nil
	case errors.Is(err, errSourceGone), errors.Is(err, errSourceUnknown):
		// 原种子这时用不了（查完候选以后被删了、问不了下载器）：调用方决定换一个原种子、照常推送还是不推
		return ptinternal.PushReseedResult{}, err
	case err != nil:
		return ptinternal.PushReseedResult{}, err
	}
	// 辅种任务会往这台加种子：下一次检查重读（读得慢的那台照 ForgetPushList 的规则留着缓存期里的超时、晚到列表）
	s.ForgetPushList(a.d.id)
	res.JobID, res.Created, res.Message = job.ID, true, fmt.Sprintf("%s（任务 %d）", msg, job.ID)
	s.cfg.Logger.Infof("[推送前辅种] %s %s：%s", site, q.TorrentID, res.Message)
	return res, nil
}

// waitForSource 记下在等文件相同的原种子下完：第一次写最晚等到什么时候，以后不改（中间结束过、又找到在下的原种子也一样）；
// 过了那个时间就不等，照常推送。
func (s *Service) waitForSource(ctx context.Context, q ptinternal.PushReseedQuery, hash, site string, rec models.ReseedRecord,
	a *pushCand, now time.Time,
) (ptinternal.PushReseedResult, error) {
	until := now.Add(time.Duration(max(q.WaitHours, 1)) * time.Hour)
	if rec.ID != 0 && rec.WaitUntil != nil {
		until = *rec.WaitUntil // 调用方保证还没到（到了的不再等）
	}
	msg := fmt.Sprintf("下载器 %s 里有文件完全相同的种子「%s」，还没下完（%.0f%%），等它下完再辅种，最晚等到 %s",
		a.d.name, a.t.Name, a.t.Progress*100, until.In(now.Location()).Format("01-02 15:04"))
	row := models.ReseedRecord{
		InfoHash: hash, SiteName: site, TorrentID: cmp.Or(q.DetailID, q.TorrentID), SourceHash: strings.ToLower(a.t.InfoHash),
		DownloaderID: a.d.id, Name: cmp.Or(q.Title, a.t.Name), State: models.ReseedWaiting, Message: msg, Origin: q.Source,
		WaitUntil: &until,
	}
	err := s.cfg.DB.WithContext(context.WithoutCancel(ctx)).Transaction(func(tx *gorm.DB) error {
		filter, err := loadSourceFilter(tx, a.d.id)
		if err != nil {
			return err
		}
		if why := filter.reason(row.SourceHash, a.t.SavePath); why != "" {
			return fmt.Errorf("%w：%s", errExcluded, why)
		}
		return upsertPushRecord(tx, &row, now)
	})
	if errors.Is(err, errExcluded) {
		if rec.State == models.ReseedWaiting {
			s.endPushWait(ctx, rec.ID, err.Error()+"，照常推送")
		}
		return ptinternal.PushReseedResult{Message: err.Error()}, nil
	}
	if err != nil {
		return ptinternal.PushReseedResult{}, fmt.Errorf("记录推送前辅种失败: %w", err)
	}
	return ptinternal.PushReseedResult{
		Action: ptinternal.PushReseedWaiting, DownloaderID: a.d.id, DownloaderName: a.d.name, SourceName: a.t.Name, Message: msg,
	}, nil
}

// endPushWait 把在等的记录改成没成（可以重试），说明写原因。
func (s *Service) endPushWait(ctx context.Context, id uint, msg string) {
	if err := s.cfg.DB.WithContext(context.WithoutCancel(ctx)).Model(&models.ReseedRecord{}).
		Where("id = ? AND state = ?", id, models.ReseedWaiting).
		Updates(map[string]any{"state": models.ReseedFailed, "retryable": true, "message": msg, "updated_at": s.cfg.Now()}).Error; err != nil {
		s.cfg.Logger.Warnf("[推送前辅种] 更新记录 %d 失败: %v", id, err)
	}
}

// ExpirePushWaits 把等到期还没有人再推的等待记录改成没成（RSS 的暂存文件已被清掉等）。辅种后台每一拍调用。
func (s *Service) ExpirePushWaits(ctx context.Context) {
	now := s.cfg.Now()
	if err := s.cfg.DB.WithContext(ctx).Model(&models.ReseedRecord{}).
		Where("state = ? AND wait_until IS NOT NULL AND julianday(wait_until) <= julianday(?)", models.ReseedWaiting, now).
		Updates(map[string]any{
			"state": models.ReseedFailed, "retryable": true, "message": "等原种子下完到期了，没有再推", "updated_at": now,
		}).Error; err != nil {
		s.cfg.Logger.Warnf("[推送前辅种] 处理到期的等待失败: %v", err)
	}
}

// PushReseedState 是一个种子推送前辅种现在的情况（按站点加 info hash 或种子记录的编号找最近的一条记录）。
func (s *Service) PushReseedState(ctx context.Context, k ptinternal.PushReseedKey) ptinternal.PushReseedState {
	site := strings.ToLower(strings.TrimSpace(k.Site))
	hash := strings.ToLower(strings.TrimSpace(k.Hash))
	id := strings.TrimSpace(k.TorrentID)
	if site == "" || (hash == "" && id == "") {
		return ptinternal.PushReseedState{}
	}
	db := s.cfg.DB.WithContext(ctx).Where("site_name = ?", site)
	switch {
	case hash != "" && id != "":
		db = db.Where("(info_hash = ? OR torrent_id = ?)", hash, id)
	case hash != "":
		db = db.Where("info_hash = ?", hash)
	default:
		db = db.Where("torrent_id = ?", id)
	}
	var rec models.ReseedRecord
	if err := db.Order("updated_at DESC").Order("id DESC").Limit(1).Find(&rec).Error; err != nil || rec.ID == 0 {
		if err != nil {
			s.cfg.Logger.Warnf("[推送前辅种] 读取辅种记录失败: %v", err)
		}
		return ptinternal.PushReseedState{}
	}
	result, err := s.resultOf(ctx, rec)
	if err != nil {
		s.cfg.Logger.Warnf("[推送前辅种] %v", err)
		return ptinternal.PushReseedState{}
	}
	st := ptinternal.PushReseedState{
		DownloaderID: rec.DownloaderID, DownloaderName: s.downloaderName(ctx, rec.DownloaderID), Message: rec.Message,
		Origin:    rec.Origin,
		WaitUntil: rec.WaitUntil,
	}
	switch result {
	case RecordActive:
		st.Result = "active"
	case RecordDone:
		st.Result = "done"
	case RecordWaiting:
		st.Result = "waiting"
		st.Ready = s.waitReady(ctx, rec)
	default:
		st.Result = "failed"
		// 任务没成（撤回、失败、取消）时原因在任务上：记录还停在建任务时的说明（「已改为辅种……」），清理任务时才抄进记录
		if rec.JobID != nil {
			var job models.TorrentTransferJob
			if err := s.cfg.DB.WithContext(ctx).Select("id", "state", "message").Where("id = ?", *rec.JobID).Limit(1).
				Find(&job).Error; err == nil && job.ID != 0 && slices.Contains(finalJobStates, job.State) && job.Message != "" {
				st.Message = job.Message
			}
		}
	}
	return st
}

// waitReady 报告在等的记录可以再推一次了：等到期了、原种子不在了、不再下载（暂停、停止、出错），或者下完了。
// 规则同 CheckPushReseed：原种子所在的下载器暂时读不了时接着等，删掉或者停用了算不在了。
func (s *Service) waitReady(ctx context.Context, rec models.ReseedRecord) bool {
	if rec.WaitUntil == nil || !s.cfg.Now().Before(*rec.WaitUntil) {
		return true
	}
	dctx, cancel := context.WithTimeout(ctx, pushListTimeout)
	defer cancel()
	dl, _, err := s.downloader(dctx, rec.DownloaderID)
	if err != nil {
		var n int64
		if cerr := s.cfg.DB.WithContext(ctx).Model(&models.DownloaderSetting{}).
			Where("id = ? AND enabled = ?", rec.DownloaderID, true).Count(&n).Error; cerr == nil && n == 0 {
			return true
		}
		return false // 下载器暂时不可用：接着等
	}
	torrents, err := s.pushTorrents(ctx, dctx, rec.DownloaderID, dl, false)
	if err != nil {
		return false
	}
	for _, t := range torrents {
		if strings.EqualFold(t.InfoHash, rec.SourceHash) {
			if !stillComing(t) {
				return true
			}
			filter, err := loadSourceFilter(s.cfg.DB.WithContext(ctx), rec.DownloaderID)
			return err == nil && filter.reason(t.InfoHash, t.SavePath) != ""
		}
	}
	return true
}

// downloaderName 是下载器的名字，读不到时写编号。
func (s *Service) downloaderName(ctx context.Context, id uint) string {
	var row models.DownloaderSetting
	if err := s.cfg.DB.WithContext(ctx).Select("id", "name").Where("id = ?", id).Limit(1).Find(&row).Error; err == nil && row.Name != "" {
		return row.Name
	}
	return fmt.Sprintf("#%d", id)
}

// entryTorrentID 是这个站点、这个 hash 的种子记录的编号（推送前辅种的入口建的那条，RSS 是条目 GUID）；没有时用 fallback。
func (s *Service) entryTorrentID(ctx context.Context, site, hash, fallback string) string {
	var row models.TorrentInfo
	if err := s.cfg.DB.WithContext(ctx).Select("torrent_id").Where("site_name = ? AND lower(torrent_hash) = ?", site, strings.ToLower(hash)).
		Order("id DESC").Limit(1).Find(&row).Error; err == nil && row.TorrentID != "" {
		return row.TorrentID
	}
	return fallback
}

// upsertPushRecord 写入推送前辅种的记录；冲突时连来源、最晚等到什么时候一起更新（IYUU 的 upsertRecord 不动这两列）。
func upsertPushRecord(db *gorm.DB, rec *models.ReseedRecord, now time.Time) error {
	rec.CreatedAt, rec.UpdatedAt = now, now
	return db.Clauses(clause.OnConflict{
		Columns: []clause.Column{{Name: "info_hash"}, {Name: "site_name"}},
		DoUpdates: clause.AssignmentColumns([]string{
			"torrent_id", "source_hash", "downloader_id", "name", "state", "message", "retryable", "job_id", "origin", "wait_until",
			"updated_at",
		}),
	}).Create(rec).Error
}

// joinTags 是入口的标签加上站点名（去重，逗号分隔）。
func joinTags(tags, site string) string {
	out := []string{}
	for _, t := range append(strings.Split(tags, ","), site) {
		if t = strings.TrimSpace(t); t != "" && !slices.Contains(out, t) {
			out = append(out, t)
		}
	}
	return strings.Join(out, ",")
}

func derefUint(p *uint) uint {
	if p == nil {
		return 0
	}
	return *p
}
