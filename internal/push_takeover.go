package internal

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"gorm.io/gorm"

	"github.com/sunerpy/pt-tools/global"
	"github.com/sunerpy/pt-tools/internal/guard"
	"github.com/sunerpy/pt-tools/models"
	v2 "github.com/sunerpy/pt-tools/site/v2"
	"github.com/sunerpy/pt-tools/thirdpart/downloader"
)

// 追剧要用的种子已经在下载器里、数据却在刷流那边时，从刷流接过来（PushTorrentRequest.TakeOverFor）。2026-12-04 生产上
// M-Team 刷流任务先推了《风生水起》E18 的 MWeb 版，追剧 22:00 推同一个种子时下载器回「已经有了」，追剧把它记成自己的，
// 却没改分类与目录，也没告诉刷流；22:03 刷流按自己的规则连数据删了它，追剧判失败以后不再推这个种子，版本锁只要 MWeb，
// 这一集一直等。
//
// 接管的种子：
//   - 刷流任务在管的（这台下载器上有进行中的刷流记录，同自动删种的认法）；
//   - 刷流种子的辅种（辅种记录里的原种子是刷流推的）：数据在刷流的目录里，原种子删了以后也还在那里。
//
// 在删除锁里（刷流删种、暂停也拿它）重新读种子再做：刷流暂停过的先恢复，移到这次的保存路径（空的用下载器的默认保存路径），
// 改成这次的分类与标签、去掉刷流的标签，刷流记录交还（终态，刷流不再删它）；锁外再按这次的策略记账。之后和追剧自己推的
// 种子一样整理入库：分类、标签、目录都和追剧推的一样，在自动整理的范围里。
//
// 和别的种子用着同一个文件（辅种与原种子）时不接：改保存路径会把文件挪走，另一个种子就坏了。推送算没成，追剧接着看别的
// 候选；刷流删掉原种子（只删种子、留着数据）以后剩下的辅种，下次再接。

// takeOverWait 是接管前等删除锁最多等多久：自动删种一轮删很多种子时会拿着锁一阵，等不到这次就不接，下一轮再试。测试里改小。
var takeOverWait = 30 * time.Second

// brushOwn 是下载器里一个种子和刷流的关系。
type brushOwn struct {
	// held 是这台下载器上管着它的刷流记录（进行中的）；为空时不是刷流在管
	held []models.BrushTorrent
	// source 不为空时它是刷流种子的辅种，这是原种子（小写 info hash）
	source string
}

func (o brushOwn) brush() bool { return len(o.held) > 0 || o.source != "" }

// brushOwnership 查下载器 dlID 里的这个种子（小写 info hash）是不是刷流的：刷流在管，或者是刷流种子的辅种。
// links 是这台下载器的辅种记录（辅种 → 原种子，见 ReseedLinks）。
func brushOwnership(db *gorm.DB, dlID uint, hash string, links map[string]string) (brushOwn, error) {
	held, err := models.NewBrushRepository(db).ActiveByHash(dlID, hash)
	if err != nil {
		return brushOwn{}, err
	}
	own := brushOwn{held: held}
	if len(held) > 0 {
		return own, nil
	}
	src := links[hash]
	if src == "" {
		return own, nil
	}
	if brush, err := brushSourced(db, dlID, src); err != nil {
		return brushOwn{}, err
	} else if brush {
		own.source = src
	}
	return own, nil
}

// brushSourced 报告这个种子（小写 info hash）是刷流的：这台下载器上刷流在管，或者种子记录的来源是刷流（交还、删掉以后也算）。
func brushSourced(db *gorm.DB, dlID uint, hash string) (bool, error) {
	if held, err := models.NewBrushRepository(db).HoldsOn(dlID, hash); err != nil || held {
		return held, err
	}
	var n int64
	if err := db.Model(&models.TorrentInfo{}).
		Where("LOWER(torrent_hash) = ? AND download_source = ?", hash, models.DownloadSourceBrush).Count(&n).Error; err != nil {
		return false, fmt.Errorf("读取种子记录失败: %w", err)
	}
	return n > 0, nil
}

// errNotBrush 是删除锁里重新看的时候，这个种子已经不是刷流的了（刚交还给用户）：照旧按下载器里已有的处理。
var errNotBrush = errors.New("不是刷流的种子")

// takeOverBrush 在下载器里已经有这个种子、推送带着 TakeOverFor 时，看要不要从刷流接过来。不是刷流的返回 handled 为假，
// 调用方照旧处理（记账或跳过）；是刷流的返回接管的结果：接过来了（Success、Skipped、TakenOver 为真），或者没接成
// （Success 为假，Message 写原因，追剧照常看下一个候选）。
func takeOverBrush(ctx context.Context, dl downloader.Downloader, target pushTarget, req PushTorrentRequest, hash string,
	snap *v2.PromotionSnapshot, decision AdmissionDecision,
) (*PushTorrentResult, bool) {
	db := global.GlobalDB.DB
	hash = strings.ToLower(strings.TrimSpace(hash))
	refuse := func(why string) (*PushTorrentResult, bool) {
		sLogger().Infof("[PushTorrent] 下载器 %s 里已有的种子没有从刷流接过来: site=%s, id=%s, hash=%s: %s",
			target.Name, req.SiteID, req.TorrentID, hash, why)
		return &PushTorrentResult{TorrentHash: hash, Status: PushStatusFailed, Message: why}, true
	}
	links, err := ReseedLinks(db, target.ID)
	if err != nil {
		return refuse("下载器里已经有这个种子，查不出是不是刷流的（" + err.Error() + "），这次没有推送")
	}
	own, err := brushOwnership(db, target.ID, hash, links)
	if err != nil {
		return refuse("下载器里已经有这个种子，查不出是不是刷流的（" + err.Error() + "），这次没有推送")
	}
	if !own.brush() {
		return nil, false
	}
	lctx, cancel := context.WithTimeout(ctx, takeOverWait)
	unlock, err := LockRemoval(lctx)
	cancel()
	if err != nil {
		return refuse("下载器里已经有这个种子，刷流在用它；等删除锁超时，这次没有接过来")
	}
	done, err := takeOverLocked(ctx, db, dl, target, req, hash)
	unlock()
	switch {
	case errors.Is(err, errNotBrush):
		return nil, false
	case err != nil:
		return refuse(err.Error())
	}
	// 记账和追剧自己推的种子一样：来源、分类、标签、体积与 H&R、条目，按这次的策略登记监控；完成状态不动（种子早就在下载器里）。
	// 记不下来时种子已经接过来了，照样报接管成功（刷流记录交还了，不会再删它），记账失败写进日志
	if rerr := recordTakeOver(target, req, hash, snap, decision); rerr != nil {
		sLogger().Errorf("[PushTorrent] 从刷流接过来的种子记账失败: site=%s, id=%s: %v", req.SiteID, req.TorrentID, rerr)
		done += "（种子记录没更新：" + rerr.Error() + "）"
	}
	sLogger().Infof("[PushTorrent] %s: site=%s, id=%s, hash=%s, downloader=%s", done, req.SiteID, req.TorrentID, hash, target.Name)
	return &PushTorrentResult{
		Success: true, Skipped: true, TakenOver: true, TorrentHash: hash, Message: done, Status: PushStatusDuplicate,
	}, true
}

// takeOverLocked 是删除锁里的那一段：重新读辅种记录、重新查是不是刷流的、重新读种子；有进行中的辅种任务要用它的数据、
// 或者有用着同一个文件的种子就不接；刷流暂停过的先恢复，移到这次的保存路径，改分类与标签，交还刷流记录。
// 返回结果说明；已经不是刷流的返回 errNotBrush。移动成功以后分类、标签没改成只写进说明：种子已经挪进追剧的目录，
// 这时停下反倒把它留给了刷流。
func takeOverLocked(ctx context.Context, db *gorm.DB, dl downloader.Downloader, target pushTarget, req PushTorrentRequest, hash string) (string, error) {
	// 建辅种任务也拿删除锁（确认原种子还在才建）：锁里读到的辅种记录与任务是准的
	links, err := ReseedLinks(db, target.ID)
	if err != nil {
		return "", fmt.Errorf("下载器里已经有这个种子，查不出是不是刷流的（%v），这次没有推送", err)
	}
	own, err := brushOwnership(db, target.ID, hash, links)
	switch {
	case err != nil:
		return "", fmt.Errorf("下载器里已经有这个种子，查不出是不是刷流的（%v），这次没有推送", err)
	case !own.brush():
		return "", errNotBrush
	}
	what := brushWhat(db, own)
	switch busy, berr := reseedBusy(db, target.ID, hash); {
	case berr != nil:
		return "", fmt.Errorf("下载器里已经有这个种子，%s；%v，这次没有接过来", what, berr)
	case busy:
		return "", fmt.Errorf("下载器里已经有这个种子，%s，有进行中的辅种任务在用它，这次没有接过来", what)
	}
	all, err := dl.GetAllTorrents()
	if err != nil {
		return "", fmt.Errorf("下载器里已经有这个种子，刷流在用它；读不到下载器里的种子（%v），这次没有接过来", err)
	}
	t, ok := findByHash(all, hash)
	if !ok {
		return "", errors.New("这个种子刚从下载器里没了（刷流刚删掉），这次没有推送，下一轮再推")
	}
	if n := len(takeOverSharers(dl, all, t, links)); n > 0 {
		return "", fmt.Errorf("下载器里已经有这个种子，%s，和另外 %d 个种子用着同一份数据（辅种与原种子），挪走会弄坏它们，这次没有接过来", what, n)
	}
	repo := models.NewBrushRepository(db)
	// heldNote 是分享率保护挡下了恢复时附在结果说明后面的话
	heldNote := ""
	if len(own.held) > 0 && !downloader.Running(t) {
		// 刷流在不加种的时段里暂停过的：交还以后刷流不再管它，停着的就一直停着了
		paused, perr := repo.PausedByHash(target.ID, hash)
		if perr != nil {
			return "", fmt.Errorf("下载器里已经有这个种子，%s；%v，这次没有接过来", what, perr)
		}
		if paused {
			// 恢复也是新增下载：站点的分享率保护已触发时不恢复，照样接过来，种子保持暂停、记进保护暂停表，恢复保护时一并开始。
			// 这里持着删除锁再取保护读锁（锁的顺序：删除锁 → 保护读锁）
			rel, gerr := guard.Default().HoldStart(ctx, req.SiteID, guard.TorrentRef{DownloaderID: target.ID, InfoHash: hash, Name: t.Name})
			if gerr != nil {
				heldNote = "；" + heldStartNote(req.SiteID)
			} else {
				rerr := dl.ResumeTorrent(t.ID)
				rel()
				if rerr != nil {
					return "", fmt.Errorf("下载器里已经有这个种子，%s；恢复刷流暂停的下载失败（%v），这次没有接过来", what, rerr)
				}
			}
		}
	}
	dest, err := takeOverPath(dl, req.SavePath)
	if err != nil {
		return "", fmt.Errorf("下载器里已经有这个种子，%s；%v，这次没有接过来", what, err)
	}
	// 保存路径一样也照样设一次：qBittorrent 设保存路径时关掉自动管理，下面改分类时不会按分类的路径再挪一次
	if err := dl.SetTorrentSavePath(t.ID, dest); err != nil {
		return "", fmt.Errorf("下载器里已经有这个种子，%s；移到 %s 失败（%v），这次没有接过来", what, dest, err)
	}
	msg := fmt.Sprintf("%s，接了过来：移到 %s", what, dest)
	if c := strings.TrimSpace(req.Category); c != "" {
		msg += "，分类改成「" + c + "」"
	}
	if lerr := setTakeOverLabels(dl, t, brushCategory(db, own), req.Category, req.Tags); lerr != nil {
		msg += "（" + lerr.Error() + "）"
	}
	msg += heldNote
	if len(own.held) > 0 {
		reason := "交给追剧「" + req.TakeOverFor + "」：移到 " + dest
		if _, err := repo.EndActiveByHash(target.ID, hash, reason, time.Now()); err != nil {
			// 刷流的标签已经去掉：刷流下一轮看到没有任务标签会交还，不会删它
			return "", fmt.Errorf("已经把种子移到 %s，刷流记录没改（%v），这次没有记下，下一轮再接", dest, err)
		}
	}
	return msg, nil
}

// reseedBusy 报告这台下载器上有没有进行中的辅种任务用到这个种子（小写 info hash）：要用它的数据（它是原种子；任务排队时
// 辅种还没加进下载器，看不出共用数据，挪走以后辅种校验不过），或者正在把它加进来校验。和 transfer.PendingReseedSources 认法
// 一样（那个包引用了这个包，这里自己查）。
func reseedBusy(db *gorm.DB, dlID uint, hash string) (bool, error) {
	var n int64
	if err := db.Table("reseed_records AS r").
		Joins("JOIN torrent_transfer_jobs AS j ON j.id = r.job_id").
		Where("j.state IN ? AND j.kind = ? AND j.target_downloader_id = ?", models.TransferActiveStates, models.JobKindReseed, dlID).
		Where("LOWER(r.source_hash) = ? OR LOWER(r.info_hash) = ?", hash, hash).
		Count(&n).Error; err != nil {
		return false, fmt.Errorf("读取进行中的辅种任务失败: %w", err)
	}
	return n > 0, nil
}

// brushWhat 是结果说明里这个种子和刷流的关系：哪个刷流任务在做它，或者它是刷流种子的辅种。
func brushWhat(db *gorm.DB, own brushOwn) string {
	if len(own.held) == 0 {
		return "这个种子是刷流种子的辅种"
	}
	var names []string
	repo := models.NewBrushRepository(db)
	for _, bt := range own.held {
		if task, err := repo.GetTask(bt.TaskID); err == nil && task != nil && task.Name != "" {
			names = append(names, "「"+task.Name+"」")
		}
	}
	if len(names) == 0 {
		return "刷流任务在做这个种子"
	}
	return "刷流任务" + strings.Join(names, "、") + "在做这个种子"
}

// brushCategory 是管着这个种子的刷流任务的分类（第一个设了分类的任务）；刷流种子的辅种、任务都没设分类、读不到任务时为空。
func brushCategory(db *gorm.DB, own brushOwn) string {
	repo := models.NewBrushRepository(db)
	for _, bt := range own.held {
		if task, err := repo.GetTask(bt.TaskID); err == nil && task != nil {
			if c := strings.TrimSpace(task.Category); c != "" {
				return c
			}
		}
	}
	return ""
}

// takeOverSharers 是和 t 用着同一个文件的种子：数据路径相同、文件有重叠（见 DataSharing.FileSharers），
// 或者辅种记录连着（t 是它的原种子、它是 t 的原种子）。
func takeOverSharers(dl downloader.Downloader, all []downloader.Torrent, t downloader.Torrent, links map[string]string) []downloader.Torrent {
	out := downloader.NewDataSharing(all, downloader.FilesOf(dl)).FileSharers(t)
	seen := map[string]bool{downloader.TorrentKey(t): true}
	for _, o := range out {
		seen[downloader.TorrentKey(o)] = true
	}
	self := strings.ToLower(t.InfoHash)
	for _, o := range all {
		h := strings.ToLower(o.InfoHash)
		if h == "" || seen[h] {
			continue
		}
		if links[h] == self || links[self] == h {
			seen[h] = true
			out = append(out, o)
		}
	}
	return out
}

// takeOverPath 是接过来以后放的位置：这次推送的保存路径，空的用下载器的默认保存路径。
func takeOverPath(dl downloader.Downloader, savePath string) (string, error) {
	if p := strings.TrimSpace(savePath); p != "" {
		return p, nil
	}
	paths, err := dl.GetClientPaths()
	if err != nil {
		return "", fmt.Errorf("读不到下载器的默认保存路径（%w）", err)
	}
	if len(paths) == 0 || strings.TrimSpace(paths[0]) == "" {
		return "", errors.New("下载器没有默认保存路径")
	}
	return strings.TrimSpace(paths[0]), nil
}

// setTakeOverLabels 把接过来的种子改成这次推送的分类与标签，去掉刷流的标签（见 models.IsBrushTag）。
// qBittorrent：分类先建（已经有了不算失败）再改；加上这次的标签，去掉刷流的。Transmission 没有分类，labels 只能整份改写：
// 这次的分类在前、这次的标签跟上，原来的 labels 去掉刷流的分类（oldCategory）和刷流的标签以后接在后面。
// 返回没改成的部分（不中断：保存路径已经改了）。
func setTakeOverLabels(dl downloader.Downloader, t downloader.Torrent, oldCategory, category, tags string) error {
	category = strings.TrimSpace(category)
	if dl.GetType() == downloader.DownloaderTransmission {
		if err := dl.SetTorrentTags(t.ID, strings.Join(takeOverLabels(t, oldCategory, category, tags), ",")); err != nil {
			return fmt.Errorf("分类与标签没改成：%w", err)
		}
		return nil
	}
	var errs []string
	if cc, ok := dl.(downloader.CategoryCreator); ok && category != "" {
		if err := cc.CreateCategory(category, ""); err != nil {
			errs = append(errs, "建分类「"+category+"」失败："+err.Error())
		}
	}
	if t.Category != category {
		if err := dl.SetTorrentCategory(t.ID, category); err != nil {
			errs = append(errs, "分类没改成："+err.Error())
		}
	}
	if add := strings.Join(splitTags(tags), ","); add != "" {
		if err := dl.SetTorrentTags(t.ID, add); err != nil {
			errs = append(errs, "标签没加上："+err.Error())
		}
	}
	var brush []string
	for _, tag := range splitTags(t.Tags) {
		if models.IsBrushTag(tag) {
			brush = append(brush, tag)
		}
	}
	if len(brush) > 0 {
		if tr, ok := dl.(downloader.TorrentTagRemover); ok {
			if err := tr.RemoveTorrentTags([]string{t.ID}, strings.Join(brush, ",")); err != nil {
				errs = append(errs, "刷流的标签没去掉："+err.Error())
			}
		}
	}
	if len(errs) > 0 {
		return errors.New(strings.Join(errs, "；"))
	}
	return nil
}

// takeOverLabels 是 Transmission 上接过来以后的 labels（见 setTakeOverLabels），去掉空的和重复的（不分大小写）。
// 原来的第一个 label 只在它就是刷流任务的分类（oldCategory，不分大小写）时去掉：刷流任务没设分类时加种的 labels 第一个是
// 站点名（见 transmission 的 addLabels），刷流种子的辅种不知道原来的分类，这两种都留着，追剧的分类照样排第一个。
func takeOverLabels(t downloader.Torrent, oldCategory, category, tags string) []string {
	var out []string
	seen := map[string]bool{}
	add := func(l string) {
		l = strings.TrimSpace(l)
		if l == "" || seen[strings.ToLower(l)] || models.IsBrushTag(l) {
			return
		}
		seen[strings.ToLower(l)] = true
		out = append(out, l)
	}
	add(category)
	for _, l := range splitTags(tags) {
		add(l)
	}
	old := splitTags(t.Tags)
	if oc := strings.TrimSpace(oldCategory); oc != "" && len(old) > 0 && strings.EqualFold(old[0], oc) {
		old = old[1:] // 第一个是刷流的分类
	}
	for _, l := range old {
		add(l)
	}
	return out
}

// splitTags 把逗号分隔的标签拆开，去掉空的，顺序不变。
func splitTags(s string) []string {
	var out []string
	for tag := range strings.SplitSeq(s, ",") {
		if tag = strings.TrimSpace(tag); tag != "" {
			out = append(out, tag)
		}
	}
	return out
}

// findByHash 在 all 里按 info hash 找种子（不分大小写）。
func findByHash(all []downloader.Torrent, hash string) (downloader.Torrent, bool) {
	for _, t := range all {
		if strings.EqualFold(t.InfoHash, hash) {
			return t, true
		}
	}
	return downloader.Torrent{}, false
}

// recordTakeOver 给接过来的种子记账：种子记录改成这次推送的（来源、标题、分类、标签、体积与 H&R），按这次的策略写推送状态与
// 资格快照、登记监控，写上条目与外部编号。不写 FreshAddColumns：种子不是新加的，完成状态照旧。
func recordTakeOver(target pushTarget, req PushTorrentRequest, hash string, snap *v2.PromotionSnapshot, decision AdmissionDecision) error {
	if err := upsertPushRecord(req, hash); err != nil {
		return err
	}
	if err := global.GlobalDB.DB.Model(&models.TorrentInfo{}).
		Where("site_name = ? AND torrent_id = ?", req.SiteID, req.TorrentID).
		Updates(pushedColumns(target, hash, req.Policy, snap, decision)).Error; err != nil {
		return fmt.Errorf("更新数据库状态失败: %w", err)
	}
	if decision.Monitor {
		scheduleFromDB(req.SiteID, req.TorrentID)
	}
	mergeTorrentExternalIDs(req.SiteID, req.TorrentID, req.IMDbID, req.DoubanID, req.Media)
	return nil
}
