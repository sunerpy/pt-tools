package guard

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"github.com/sunerpy/pt-tools/models"
	v2 "github.com/sunerpy/pt-tools/site/v2"
	"github.com/sunerpy/pt-tools/thirdpart/downloader"
)

// 台账（B2）：每台启用的下载器里每个种子的累计下载字节（downloader.Torrent.TotalDownloaded）记一个标记，
// 增量 = 现在的 − 上次的；第一次见到、增量为负（重新加入、下载器重置）记 0 并重设标记，不把以前的下载算进窗口。
// 例外：这台下载器上次读以后才加进来的种子（下载器报的加入时间不早于上次读，见 addedSince），它的下载全发生在
// 上次读以后，第一次见到时按全部累计值算；重新加入（标记记下的加入时间变新了，或者旧标记没记加入时间、
// 增量为负且加入时间在上次见到以后）按新的累计值算。
// 不然两次检测之间推送、下了一大段的付费种会被当成无法解释的计费下载。下载器第一次读（还没有标记）时一律记 0。
// 增量按单站归属记给一个站点，按此刻的优惠分成计费与不计费两份，加进这个站点的累计值。
// 一个事务里推进标记、累加累计值、写样本：事务失败就整体不生效，下次重算同一段增量（可重放，不重复计也不丢）。

// ledgerMinInterval 是两次读下载器的最短间隔：批量同步时各站点的样本共用一次读到的累计值。
const ledgerMinInterval = 60 * time.Second

// addedSkew 是比较下载器报的加入时间与 pt-tools 记的读取时间时容许的时钟差：只用于上次没读到的种子
// （读到过的有标记），放宽只会让少数上次读以前加入、又没读到的种子多算，不会漏算。
const addedSkew = 10 * time.Minute

// addedSince 判断种子是不是在 since 以后才加进下载器的（since 为零或下载器没报加入时间时不算）。
func addedSince(t downloader.Torrent, since time.Time) bool {
	if since.IsZero() || t.DateAdded <= 0 {
		return false
	}
	return !time.Unix(t.DateAdded, 0).Before(since.Add(-addedSkew))
}

// errAllDownloaders 是连下载器列表都没读到。
var errAllDownloaders = errors.New("读取下载器列表失败")

type cumDelta struct{ billable, free int64 }

// ledgerUpdate 是一次读下载器算出的、要在事务里写的内容。
type ledgerUpdate struct {
	marks []models.RatioGuardTorrentMark
	cum   map[string]cumDelta
}

// beforeLedgerCommit 是测试钩子：在台账事务提交以前调用，返回错误时事务回滚（测试重放）。
var beforeLedgerCommit func(tx *gorm.DB) error

// recordSample 更新台账并为 site 写一个样本（同一个事务），返回写下的样本与没读到的下载器。
func (g *Guard) recordSample(ctx context.Context, site string, info v2.UserInfo) (models.RatioGuardSample, []string, error) {
	g.ledgerMu.Lock()
	defer g.ledgerMu.Unlock()
	now := g.now()
	var upd ledgerUpdate
	missing := g.lastMissing
	read := g.lastRead.IsZero() || now.Sub(g.lastRead) >= ledgerMinInterval || now.Before(g.lastRead)
	if read {
		var err error
		upd, missing, err = g.readLedger(ctx, now)
		if err != nil {
			// 记录读不出来时这一次不推进台账（下次重算），样本照写
			g.cfg.Logger.Warnf("[分享率保护] 更新下载字节台账失败，这次只写样本: %v", err)
			upd, read = ledgerUpdate{}, false
			missing = append(missing, "下载字节台账")
		}
	}
	sample := models.RatioGuardSample{
		Site: site, At: now, SiteUploaded: info.Uploaded, SiteDownloaded: info.Downloaded, LedgerPartial: len(missing) > 0,
	}
	err := g.cfg.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if read {
			if err := applyLedger(tx, upd, now); err != nil {
				return err
			}
		}
		var cum models.RatioGuardCum
		if err := tx.Where("site = ?", site).Limit(1).Find(&cum).Error; err != nil {
			return fmt.Errorf("读取累计值失败: %w", err)
		}
		sample.PTBillableCum, sample.PTFreeCum = cum.PTBillableCum, cum.PTFreeCum
		if err := tx.Create(&sample).Error; err != nil {
			return fmt.Errorf("写样本失败: %w", err)
		}
		if hook := beforeLedgerCommit; hook != nil {
			return hook(tx)
		}
		return nil
	})
	if err != nil {
		return sample, missing, fmt.Errorf("写分享率保护样本失败: %w", err)
	}
	if read {
		g.lastRead, g.lastMissing = now, missing
	}
	return sample, missing, nil
}

// readLedger 读一遍启用的下载器，算出各种子的增量。连不上的下载器不更新它的标记（增量留到下次），名字放进 missing。
func (g *Guard) readLedger(ctx context.Context, now time.Time) (ledgerUpdate, []string, error) {
	upd := ledgerUpdate{cum: map[string]cumDelta{}}
	var missing []string
	dls, failed, err := g.downloaders(ctx)
	if err != nil {
		g.cfg.Logger.Warnf("[分享率保护] %v: %v", errAllDownloaders, err)
		return upd, []string{"全部下载器"}, nil
	}
	for _, f := range failed {
		missing = append(missing, f.Name)
	}
	type seen struct {
		dlID uint
		t    downloader.Torrent
		hash string
	}
	var all []seen
	var ids []uint
	for _, d := range dls {
		if d.DL == nil {
			missing = append(missing, d.Name)
			continue
		}
		torrents, lerr := d.DL.GetAllTorrents()
		if lerr != nil {
			g.cfg.Logger.Warnf("[分享率保护] 读取下载器 %s 的种子列表失败，这台的下载量留到下次: %v", d.Name, lerr)
			missing = append(missing, d.Name)
			continue
		}
		ids = append(ids, d.ID)
		for _, t := range torrents {
			if h := strings.ToLower(strings.TrimSpace(t.InfoHash)); h != "" {
				all = append(all, seen{dlID: d.ID, t: t, hash: h})
			}
		}
	}
	if len(ids) == 0 {
		return upd, missing, nil
	}
	db := g.cfg.DB.WithContext(ctx)
	var marks []models.RatioGuardTorrentMark
	if merr := db.Where("downloader_id IN ?", ids).Find(&marks).Error; merr != nil {
		return upd, missing, fmt.Errorf("读取台账失败: %w", merr)
	}
	markBy := make(map[string]models.RatioGuardTorrentMark, len(marks))
	// lastRead 是每台下载器上一次读到的时间（它的标记里最晚的 seen_at）；没有标记的下载器是第一次读
	lastRead := make(map[uint]time.Time, len(ids))
	for _, m := range marks {
		markBy[markKey(m.DownloaderID, m.InfoHash)] = m
		if m.SeenAt.After(lastRead[m.DownloaderID]) {
			lastRead[m.DownloaderID] = m.SeenAt
		}
	}
	// 第一次见到的与有增量的才要归属（归属变了从这次的增量起记到新站点，以前的不挪）
	type pending struct {
		idx   int
		delta int64
	}
	var need []pending
	var hashes []string
	hashSeen := map[string]bool{}
	for i, s := range all {
		prev, ok := markBy[markKey(s.dlID, s.hash)]
		mark := models.RatioGuardTorrentMark{DownloaderID: s.dlID, InfoHash: s.hash, Site: prev.Site, LastDownloaded: s.t.TotalDownloaded, AddedOn: max(s.t.DateAdded, 0), SeenAt: now}
		upd.marks = append(upd.marks, mark)
		delta := int64(0)
		if ok {
			delta = s.t.TotalDownloaded - prev.LastDownloaded
		}
		switch {
		case !ok && addedSince(s.t, lastRead[s.dlID]):
			delta = s.t.TotalDownloaded // 上次读以后才加进来：下载全在上次读以后
		case ok && prev.AddedOn > 0 && s.t.DateAdded > prev.AddedOn:
			delta = s.t.TotalDownloaded // 加入时间变新了：删掉后重新加入，下载器的累计值从头算
		case ok && prev.AddedOn == 0 && delta < 0 && addedSince(s.t, prev.SeenAt):
			delta = s.t.TotalDownloaded // 旧标记没记加入时间：上次见到以后重新加入，从新的累计值算
		}
		if !ok || delta > 0 {
			need = append(need, pending{idx: i, delta: max(delta, 0)})
			if !hashSeen[s.hash] {
				hashSeen[s.hash] = true
				hashes = append(hashes, s.hash)
			}
		}
	}
	// 每台读到的下载器另记一行 info_hash 为空的标记，只为留下这次读的时间：下载器里一个种子都没有时也知道读过，
	// 下次新加进来的种子才能按 addedSince 算（不然空下载器上第一次推送的付费种会漏算）
	for _, id := range ids {
		upd.marks = append(upd.marks, models.RatioGuardTorrentMark{DownloaderID: id, InfoHash: "", SeenAt: now})
	}
	if len(need) == 0 {
		return upd, missing, nil
	}
	set, err := loadRecords(ctx, g.cfg.DB, hashes)
	if err != nil {
		return upd, missing, err
	}
	resolver := g.cfg.Resolver()
	for _, p := range need {
		s := all[p.idx]
		recs := set.byHash[s.hash]
		site := attribute(s.t, recs, resolver)
		upd.marks[p.idx].Site = site
		if p.delta <= 0 || site == "" {
			continue
		}
		bill, free := splitBillable(p.delta, billingRate(site, recs, set, now))
		c := upd.cum[site]
		c.billable += bill
		c.free += free
		upd.cum[site] = c
	}
	return upd, missing, nil
}

func markKey(dlID uint, hash string) string { return fmt.Sprintf("%d|%s", dlID, strings.ToLower(hash)) }

// applyLedger 在事务里推进标记、累加各站点的累计值。
func applyLedger(tx *gorm.DB, upd ledgerUpdate, now time.Time) error {
	if len(upd.marks) > 0 {
		if err := tx.Clauses(clause.OnConflict{
			Columns:   []clause.Column{{Name: "downloader_id"}, {Name: "info_hash"}},
			DoUpdates: clause.AssignmentColumns([]string{"site", "last_downloaded", "added_on", "seen_at"}),
		}).CreateInBatches(upd.marks, 200).Error; err != nil {
			return fmt.Errorf("更新台账失败: %w", err)
		}
	}
	for site, c := range upd.cum {
		if c.billable == 0 && c.free == 0 {
			continue
		}
		row := models.RatioGuardCum{Site: site, PTBillableCum: c.billable, PTFreeCum: c.free, UpdatedAt: now}
		if err := tx.Clauses(clause.OnConflict{
			Columns: []clause.Column{{Name: "site"}},
			DoUpdates: clause.Assignments(map[string]any{
				"pt_billable_cum": gorm.Expr("pt_billable_cum + ?", c.billable),
				"pt_free_cum":     gorm.Expr("pt_free_cum + ?", c.free),
				"updated_at":      now,
			}),
		}).Create(&row).Error; err != nil {
			return fmt.Errorf("累加 %s 的累计值失败: %w", site, err)
		}
	}
	return nil
}
