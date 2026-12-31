package subscribe

import (
	"context"

	"github.com/sunerpy/pt-tools/models"
)

// 订阅记下的种子从下载器里没了，判失败以后这个种子不再推：用户删掉的多半是不要它（太慢、版本不对，2026-11-22 换掉的
// zmpt 种子就是这样）。刷流任务删掉的不一样：2026-12-04 刷流先推了《风生水起》E18 的 MWeb 版，订阅推同一个种子时记成了
// 自己的，22:03 刷流按自己的规则删了它，版本锁只要这个版本，这一集就一直等。现在推送时会从刷流接过来（见
// internal/push_takeover.go）；以前留下的、接管没成而刷流后来删掉的，每次评估前看一眼：失败的订阅种子在记下（或再推）
// 以后被刷流删掉，这一行删掉，这个种子不再挡着，照常可以再推。再推以后记下的是新的一行，刷流以前那次删除不再算，
// 不会反复推（刷流也不会再加同一个种子：同一个站点的种子刷流只加一次）。

// releaseBrushRemoved 删掉这个订阅里被刷流任务删掉的失败种子（见上），每删一行记一步。认领的下载器里的种子（站点名是
// MediaAdoptedSitePrefix 开头的）不看：它们对不上站点上的候选，挡不住推送。读不了刷流记录时这一轮不删。
func (s *Service) releaseBrushRemoved(ctx context.Context, sub *models.MediaSubscription) {
	var rows []models.MediaSubscriptionTorrent
	if err := s.cfg.DB.WithContext(ctx).
		Where("subscription_id = ? AND status = ? AND info_hash <> '' AND downloader_id <> 0 AND site_name NOT LIKE ?",
			sub.ID, models.MediaSubTorrentFailed, models.MediaAdoptedSitePrefix+"%").
		Find(&rows).Error; err != nil {
		s.cfg.Logger.Warnf("[订阅] 读取「%s」失败的种子失败: %v", subTitle(sub), err)
		return
	}
	if len(rows) == 0 {
		return
	}
	repo := models.NewBrushRepository(s.cfg.DB.WithContext(ctx))
	for _, t := range rows {
		since := t.CreatedAt
		if t.RepushedAt != nil {
			since = *t.RepushedAt
		}
		removed, err := repo.RemovedSince(t.DownloaderID, t.InfoHash, since)
		if err != nil {
			s.cfg.Logger.Warnf("[订阅] 查「%s」是不是刷流删掉的失败: %v", t.Title, err)
			return
		}
		if !removed {
			continue
		}
		res := s.cfg.DB.WithContext(ctx).Where("id = ? AND status = ?", t.ID, models.MediaSubTorrentFailed).
			Delete(&models.MediaSubscriptionTorrent{})
		if res.Error != nil {
			s.cfg.Logger.Warnf("[订阅] 删掉被刷流删掉的种子 %s 失败: %v", t.Title, res.Error)
			continue
		}
		if res.RowsAffected == 1 {
			s.cfg.Logger.Infof("[订阅] 「%s」的 %s 是被刷流任务删掉的，不再挡着这个种子", subTitle(sub), t.Title)
			step(ctx, stepInfo, "%s 是被刷流任务删掉的（不是手动删的），不再挡着这个种子，这次可以再推", t.Title)
		}
	}
}
