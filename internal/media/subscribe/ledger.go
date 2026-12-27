package subscribe

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"golang.org/x/sync/singleflight"
	"gorm.io/gorm"

	ptinternal "github.com/sunerpy/pt-tools/internal"
	"github.com/sunerpy/pt-tools/internal/media/cachectl"
	"github.com/sunerpy/pt-tools/internal/media/meta"
	"github.com/sunerpy/pt-tools/internal/media/serverindex"
	"github.com/sunerpy/pt-tools/internal/media/tmdb"
	"github.com/sunerpy/pt-tools/models"
	v2 "github.com/sunerpy/pt-tools/site/v2"
	"github.com/sunerpy/pt-tools/thirdpart/downloader"
)

// 追剧台账：剧集的一季每一集现在的情况，由三种事实按优先级合成——整理记录里已入库的、订阅推送（或认领）的种子在下载的、
// 下载器里别处加的种子（对得上就认领进来，之后和订阅推送的一样看）。台账是派生的缓存，只由 rebuildLedger 写；
// 用户的「跳过这一集」「这一集换版本」只由对应的操作写，重建时保留。

// ledger 是重建出的台账。
type ledger struct {
	// total 是有效总集数，listed 是 TMDB 这一季列出的集数
	total, listed int
	season        *tmdb.Season
	rows          []models.MediaSubscriptionEpisode
	// required 是必需集（起始集以后、没有跳过的），missing 是其中已播、不在库也不在下载的（含等版本的）
	required, missing []int
	// forecast 是按前几集的发布时间算的预测（按播出时间排下次搜索时用，见 forecast.go）；只有 withForecast 带上
	forecast releaseForecast
	// newlyDue 表示后台本次刷新才发现已过正常开搜时刻的缺集。只在日期/状态变化的那一拍成立。
	newlyDue bool
	// aired 是必需集里已经播出的集数
	aired int
	// listErr 不为空时读不到下载器里的种子：这一轮不推缺的集，免得重复下载正在下载的集
	listErr string
	// downloaded 是下载中、在下载器里已经下完的订阅种子（编号，进度里数「下完、等整理」的集用）；重建时带上，读台账时为空
	downloaded map[uint]bool
	// 展示层不把仅靠季名推断的包算作每集都在下载。后台仍按 covered 防止重复推送。
	unconfirmed map[uint]bool
	today       string
	start       int
}

func (lg *ledger) row(n int) *models.MediaSubscriptionEpisode {
	if lg == nil {
		return nil
	}
	i, ok := slices.BinarySearchFunc(lg.rows, n, func(r models.MediaSubscriptionEpisode, n int) int { return r.Episode - n })
	if !ok {
		return nil
	}
	return &lg.rows[i]
}

// addReleasedEarly 把站点上已经有、TMDB 列出了却还没写播出日期的集加进这一轮缺的集，返回加了哪几集。台账里这样的集是
// 「还没播」，追剧不去补：国产剧平台常常先上线，TMDB 的日期跟不上（2026-12-09《此刻的生活》TMDB 只给前 12 集写了日期，
// 站点上已经有 E13、E14，追剧一直显示 12/12）。只看这一轮过了档案、标题写明集号的候选（整季包不算）；写了日期、日期还没到的
// 集照旧等。
func (lg *ledger) addReleasedEarly(ok []scored) []int {
	if lg == nil {
		return nil
	}
	have := make(map[int]bool, len(lg.missing))
	for _, n := range lg.missing {
		have[n] = true
	}
	var added []int
	for _, r := range lg.rows {
		n := r.Episode
		if r.State != models.MediaEpisodeUpcoming || r.AirDate != "" || have[n] {
			continue
		}
		if !slices.ContainsFunc(ok, func(o scored) bool { return !o.sp.Whole && o.sp.covers(n) }) {
			continue
		}
		have[n] = true
		added = append(added, n)
	}
	if len(added) > 0 {
		lg.missing = append(lg.missing, added...)
		slices.Sort(lg.missing)
	}
	return added
}

// airedOn 报告写了播出日期的集到 today 是不是播出了。
func airedOn(airDate, today string) bool {
	return airDate != "" && airDate <= today
}

// requiredAired 报告必需集是不是都播出了，而且 TMDB 已经列出了全部的集（有效总集数大于列出的集数时还有没列出的）。
func (lg *ledger) requiredAired() bool {
	return lg != nil && len(lg.required) > 0 && lg.aired == len(lg.required) && lg.total <= lg.listed
}

// seasonRefresh 是追剧多久问一次 TMDB 这一季现在的集列表（不读缓存）：新的一集、播出日期常常是播出前几天才有。
const seasonRefresh = 6 * time.Hour

// seasonFor 取订阅这一季的 TMDB 集列表；fresh 为真且上次不读缓存地问过已经超过 seasonRefresh 时，绕过缓存问一次。
func (s *Service) seasonFor(ctx context.Context, sub *models.MediaSubscription, fresh bool) (*tmdb.Season, error) {
	c, err := s.cfg.Recognizer.TMDB(ctx)
	if err != nil {
		return nil, err
	}
	key := sub.ID
	now := s.cfg.Now()
	if fresh {
		s.seasonMu.Lock()
		last, ok := s.seasonAt[key]
		s.seasonMu.Unlock()
		if !ok || now.Sub(last) >= seasonRefresh {
			season, err := c.Season(cachectl.Bypass(ctx), sub.TMDBID, sub.Season)
			if err == nil {
				s.seasonMu.Lock()
				s.seasonAt[key] = now
				s.seasonMu.Unlock()
				return season, nil
			}
			// 问不到现在的就用缓存里的（下面）
		}
	}
	return c.Season(ctx, sub.TMDBID, sub.Season)
}

// genresFor 是剧集的类型编号（判断是不是综艺；TMDB 详情有缓存）。取不到时为空。
func (s *Service) genresFor(ctx context.Context, sub *models.MediaSubscription) []int {
	c, err := s.cfg.Recognizer.TMDB(ctx)
	if err != nil {
		return nil
	}
	d, err := c.Details(ctx, sub.MediaType, sub.TMDBID)
	if err != nil {
		return nil
	}
	return d.GenreIDs
}

// mapperFor 是这个追剧的集号映射（TMDB 这一季的集列表与用户、AI 设的规则，选了剧集组时加上剧集组）。
// season 为空时只有剧集组的换算（没选剧集组时是 nil）。
func (s *Service) mapperFor(ctx context.Context, sub *models.MediaSubscription, season *tmdb.Season) *episodeMapper {
	if sub.MediaType != models.MediaKindTV {
		return nil
	}
	var mp *episodeMapper
	if season != nil {
		var rules []models.MediaEpisodeRule
		if err := s.cfg.DB.WithContext(ctx).Where("subscription_id = ?", sub.ID).Find(&rules).Error; err != nil {
			s.cfg.Logger.Warnf("[订阅] 读取集号规则失败: %v", err)
		}
		mp = newEpisodeMapper(newEpisodeIndex(season, s.genresFor(ctx, sub)), rules)
		mp.today = s.cfg.Now().In(time.Local).Format(time.DateOnly)
		mp.season, mp.total = sub.Season, sub.TotalEpisodes
		if mp.total <= 0 {
			for n := range mp.index.numbers {
				mp.total = max(mp.total, n)
			}
		}
		// 追第 3 季以后、有跨季接着编号的规则时才要各季的集数（见 epoffset.Cross）
		if sub.Season >= 3 && mp.crossRule() {
			mp.counts = s.seasonCounts(ctx, sub)
		}
	}
	if sub.EpisodeGroupID != "" {
		if mp == nil {
			mp = newEpisodeMapper(nil, nil)
		}
		mp.season = sub.Season
		g, err := s.episodeGroupFor(ctx, sub)
		switch {
		case errors.Is(err, tmdb.ErrNotFound):
			mp.groupErr = "TMDB 上找不到追剧选的剧集组（可能被删了）：在追剧的「修改」里换一个剧集组或不用剧集组"
		case err != nil:
			mp.groupErr = "读不到剧集组：" + err.Error()
		}
		mp.group = g
	}
	return mp
}

// seasonCounts 是 TMDB 上这部剧各季的集数（季号 → 集数；剧集详情的季列表，有缓存）。取不到时为空（跨季接着编号时不按集数挡）。
func (s *Service) seasonCounts(ctx context.Context, sub *models.MediaSubscription) map[int]int {
	c, err := s.cfg.Recognizer.TMDB(ctx)
	if err != nil {
		return nil
	}
	list, err := c.Seasons(ctx, sub.TMDBID)
	if err != nil {
		s.cfg.Logger.Warnf("[订阅] 读取「%s」的季列表失败: %v", sub.Title, err)
		return nil
	}
	out := map[int]int{}
	for _, ss := range list {
		if ss.EpisodeCount > 0 {
			out[ss.Number] = ss.EpisodeCount
		}
	}
	return out
}

// libraryRows 是整理记录里这一季已入库的集（一集有几个文件时取最新的那条）。
func (s *Service) libraryRows(ctx context.Context, sub *models.MediaSubscription) (map[int]models.MediaTransferHistory, error) {
	var rows []models.MediaTransferHistory
	if err := s.cfg.DB.WithContext(ctx).Select("id", "episode", "episode_end", "torrent_name", "source_path", "size").
		Where("status = ? AND media_type = ? AND tmdb_id = ? AND season = ?", models.MediaTransferDone, models.MediaKindTV, sub.TMDBID, sub.Season).
		Order("id").Find(&rows).Error; err != nil {
		return nil, fmt.Errorf("读取整理记录失败: %w", err)
	}
	out := map[int]models.MediaTransferHistory{}
	for _, r := range rows {
		for n := r.Episode; n > 0 && n <= max(r.EpisodeEnd, r.Episode); n++ {
			out[n] = r
		}
	}
	return out, nil
}

// countedEpisodes 是开了「算作已入库」的媒体服务器里这一季有的集（集号 → 第一台有它的服务器与条目）。读不到索引时当作
// 没有（记日志），不挡台账。
func (s *Service) countedEpisodes(ctx context.Context, sub *models.MediaSubscription) map[int]serverindex.SeasonHit {
	if sub.MediaType != models.MediaKindTV {
		return nil
	}
	hits, err := serverindex.SeasonEpisodes(ctx, s.cfg.DB, sub.TMDBID, sub.Season, true)
	if err != nil {
		s.cfg.Logger.Debugf("[订阅] 读取媒体服务器的索引失败（这一轮不算服务器里的集）: %v", err)
		return nil
	}
	return hits
}

// covered 是订阅的一个种子里有的集：整季包推送以后核对过文件列表的按核对的，否则按记下的集数（整季是全部）。
func covered(t models.MediaSubscriptionTorrent) func(n int) bool {
	if t.CoveredEpisodes != "" {
		var eps []int
		if json.Unmarshal([]byte(t.CoveredEpisodes), &eps) == nil {
			return func(n int) bool { return slices.Contains(eps, n) }
		}
	}
	sp := spanOf(t)
	return sp.covers
}

// unconfirmedPack 是只由季名推断的包，下载器中一集一个种子的目录名也可能只写了季号。
// 实际选集优先。未核实选集的包仍参与后台防重，但不能用它的进度填满每张集卡。
func unconfirmedPack(t models.MediaSubscriptionTorrent) bool {
	if !t.Complete {
		return false
	}
	if t.CoveredEpisodes != "" {
		var eps []int
		return json.Unmarshal([]byte(t.CoveredEpisodes), &eps) != nil || len(eps) == 0
	}
	return !meta.ExplicitComplete(t.Title, t.Subtitle)
}

// visibleEpisode 只修改用于展示的副本，台账本身仍按原规则控制补缺与洗版。
func visibleEpisode(r models.MediaSubscriptionEpisode, unconfirmed map[uint]bool, start int, today string) models.MediaSubscriptionEpisode {
	if r.State != models.MediaEpisodeDownloading || !unconfirmed[uint(refID(r.Ref))] {
		return r
	}
	r.Source, r.Ref, r.VersionGroup, r.VersionResolution = "", "", "", ""
	switch {
	case r.ManualSkip || r.Episode < start:
		r.State = models.MediaEpisodeSkipped
	case airedOn(r.AirDate, today):
		r.State = models.MediaEpisodeMissing
	default:
		r.State = models.MediaEpisodeUpcoming
	}
	return r
}

// ---- 下载器里的种子 ----

// listCacheTTL 是下载器的种子列表缓存多久：大客户端列一次要好几秒，每个下载器每分钟最多列一次。
const listCacheTTL = time.Minute

// itemListMaxAge 是条目详情（详情与一季的每一集）用的缓存最多多旧：进度、分享率不能是一分钟以前的；
// 同一次打开的详情与季合成一次列表。
const itemListMaxAge = 10 * time.Second

// recentRecord 是多久以内记下的种子记录算「刚记下的」：缓存的列表（最多 itemListMaxAge 旧）里没有它时，
// 列表可能是推送以前列的，再列一次（见 downloaderTorrentsWithin）。比 itemListMaxAge 多留几秒。
const recentRecord = itemListMaxAge + 5*time.Second

type dlList struct {
	at       time.Time
	torrents []downloader.Torrent
	err      error
}

type dlCache struct {
	mu sync.Mutex
	m  map[uint]dlList
	// group 把同时来的、问同一台下载器的几次列表合成一次
	group singleflight.Group
}

// downloaderTorrents 列出下载器里的种子（缓存 listCacheTTL）。
func (s *Service) downloaderTorrents(ctx context.Context, id uint) ([]downloader.Torrent, error) {
	return s.downloaderTorrentsWithin(ctx, id, listCacheTTL, nil)
}

// downloaderTorrentsWithin 同 downloaderTorrents，只用不超过 maxAge 的缓存（条目详情用 itemListMaxAge）。want 是刚记下的种子
// （info hash，小写）：缓存的列表里少了其中一个时，列表可能是推送以前列的，再列一次；合进了别人正在列的那一次、还是少时再列一次
// （那一次可能是推送以前开始的）。不按时间先后比：Windows 的时钟粗，列表与记录常常是同一刻。
func (s *Service) downloaderTorrentsWithin(ctx context.Context, id uint, maxAge time.Duration, want []string) ([]downloader.Torrent, error) {
	missing := func(l dlList) bool {
		if l.err != nil || len(want) == 0 {
			return false
		}
		have := make(map[string]bool, len(l.torrents))
		for _, t := range l.torrents {
			have[strings.ToLower(t.InfoHash)] = true
		}
		for _, h := range want {
			if !have[h] {
				return true
			}
		}
		return false
	}
	s.dls.mu.Lock()
	if l, ok := s.dls.m[id]; ok && s.cfg.Now().Sub(l.at) < maxAge && !missing(l) {
		s.dls.mu.Unlock()
		return l.torrents, l.err
	}
	s.dls.mu.Unlock()
	if s.cfg.Downloaders == nil {
		return nil, fmt.Errorf("下载器服务没有启动")
	}
	var l dlList
	for range 2 {
		v, _, shared := s.dls.group.Do(strconv.FormatUint(uint64(id), 10), func() (any, error) {
			got := dlList{at: s.cfg.Now()}
			dl, setting, err := s.cfg.Downloaders.Get(ctx, id)
			if err == nil {
				got.torrents, err = dl.GetAllTorrents()
				if err != nil {
					err = fmt.Errorf("读不到下载器「%s」里的种子：%w", setting.Name, err)
				}
			} else {
				err = fmt.Errorf("连不上下载器：%w", err)
			}
			got.err = err
			s.dls.mu.Lock()
			s.dls.m[id] = got
			s.dls.mu.Unlock()
			return got, nil
		})
		// 自己列的（这次调用以后才开始）还是少：种子不在下载器里了
		if l = v.(dlList); !shared || !missing(l) {
			break
		}
	}
	return l.torrents, l.err
}

// recentHashes 是 refs 里刚记下的种子（info hash，小写），按下载器分开。
func recentHashes[T any](refs []T, of func(T) (uint, string, time.Time)) map[uint][]string {
	out := map[uint][]string{}
	for _, r := range refs {
		// 没记时间的（升级前的归档记录）是零值，离现在很远，不算
		dl, hash, seen := of(r)
		if time.Since(seen) > recentRecord {
			continue
		}
		out[dl] = append(out[dl], strings.ToLower(hash))
	}
	return out
}

// brushPushed 报告下载器里的这个种子（info hash，小写）是刷流任务推送的。读不出来时当作是（不认领：
// 最坏是追剧自己再下一份）。
func (s *Service) brushPushed(ctx context.Context, hash string) bool {
	var n int64
	if err := s.cfg.DB.WithContext(ctx).Model(&models.TorrentInfo{}).
		Where("LOWER(torrent_hash) = ? AND download_source = ?", hash, models.DownloadSourceBrush).Count(&n).Error; err != nil {
		s.cfg.Logger.Warnf("[订阅] 查种子是不是刷流下的失败: %v", err)
		return true
	}
	return n > 0
}

// brushReseed 报告下载器 dlID 里的这个种子（小写 info hash）是刷流种子的辅种：辅种记录（links，见 ptinternal.ReseedLinks）
// 里它的原种子是刷流推的（这台下载器上刷流在管，或者种子记录的来源是刷流，原种子删了也算）。读不出来时当作是（不认领）。
func (s *Service) brushReseed(ctx context.Context, dlID uint, hash string, links map[string]string) bool {
	src := links[hash]
	if src == "" {
		return false
	}
	held, err := models.NewBrushRepository(s.cfg.DB.WithContext(ctx)).HoldsOn(dlID, src)
	if err != nil {
		s.cfg.Logger.Warnf("[订阅] 查辅种的原种子是不是刷流在管失败: %v", err)
		return true
	}
	return held || s.brushPushed(ctx, src)
}

// adoptedSite 是认领的下载器里的种子记在订阅种子表里的站点名。
func adoptedSite(downloaderID uint) string {
	return models.MediaAdoptedSitePrefix + strconv.FormatUint(uint64(downloaderID), 10)
}

// adopt 把下载器里别处加的、对得上这个追剧、有还缺的必需集的种子认领进订阅的种子表（Adopted），之后和订阅推送的种子一样
// 参与入库判定、卡住检查、版本锁与媒体库路由；洗版时不删。种子里有哪几集按下载器里选中的文件认（见 selectedEpisodes），
// 先加的先认领（没有锁住的版本时，锁跟着第一个下载的版本）。返回认领的种子；读不到下载器时返回错误（这一轮不推缺的集）。
func (s *Service) adopt(ctx context.Context, sub *models.MediaSubscription, set Settings, mp *episodeMapper, need func(n int) bool, linked []models.MediaSubscriptionTorrent) ([]models.MediaSubscriptionTorrent, error) {
	dlID, err := s.downloaderFor(ctx, sub, set)
	if err != nil {
		return nil, err
	}
	list, err := s.downloaderTorrents(ctx, dlID)
	if err != nil {
		return nil, err
	}
	known := map[string]bool{}
	for _, t := range linked {
		if t.InfoHash != "" {
			known[strings.ToLower(t.InfoHash)] = true
		}
	}
	var dl downloader.Downloader
	if got, _, gerr := s.cfg.Downloaders.Get(ctx, dlID); gerr == nil {
		dl = got
	}
	list = slices.Clone(list)
	slices.SortStableFunc(list, func(a, b downloader.Torrent) int { return cmp.Compare(a.DateAdded, b.DateAdded) })
	mt := newMatcher(*sub).withMapper(mp)
	profile := s.profileFor(ctx, sub, set)
	// taken 是这一轮已经认领的种子里有的集（两个种子都有同一集时只认领先加的）
	taken := map[int]bool{}
	// links 是这台下载器的辅种记录（辅种 → 原种子），用到时才读
	var links map[string]string
	still := func(n int) bool { return need(n) && !taken[n] }
	var out []models.MediaSubscriptionTorrent
	for _, t := range list {
		hash := strings.ToLower(t.InfoHash)
		if hash == "" || known[hash] {
			continue
		}
		m := s.parse(ctx, t.Name, "")
		sp, ok, _ := mt.matchMapped(m, v2.TorrentItem{Title: t.Name})
		if !ok {
			continue
		}
		// 先按种子名看有没有可能用得上，用得上再读文件列表
		useful := false
		for n := 1; n <= max(sub.TotalEpisodes, sp.End); n++ {
			if sp.covers(n) && still(n) {
				useful = true
				break
			}
		}
		if !useful {
			continue
		}
		// 刷流下的种子按刷流的规则随时会删（免费快到期、上传慢），认领了就挡住这几集、种子删了还要等很久才重新找
		// （2026-11-04 刷流的季包被认领成第 44 集的来源，几小时后删了，这一集一直没下）
		if s.brushPushed(ctx, hash) {
			step(ctx, stepInfo, "%s 是刷流下的种子，刷流会按自己的规则删掉，不认领", t.Name)
			continue
		}
		// 刷流种子的辅种：数据在刷流的目录里（原种子删了也还在那里），整理入库看不到、自动整理的分类也对不上，认领了要等 7 天
		// 才算失败（2026-12-02 织梦的辅种被认领成《风生水起》E15–E16）。辅种记录用到时才读，一轮读一次
		if links == nil {
			if links, err = ptinternal.ReseedLinks(s.cfg.DB.WithContext(ctx), dlID); err != nil {
				s.cfg.Logger.Warnf("[订阅] 读取辅种记录失败，这一轮不再认领: %v", err)
				return out, nil
			}
		}
		if s.brushReseed(ctx, dlID, hash, links) {
			step(ctx, stepInfo, "%s 是刷流种子的辅种，数据在刷流的目录里，不认领", t.Name)
			continue
		}
		eps, sure := s.selectedEpisodes(ctx, mp.forTorrent(m), dl, t, sp)
		if !sure {
			step(ctx, stepInfo, "%s：种子名写的是整季，读不到下载器里的文件列表，认不出有哪几集，这次不认领", t.Name)
			continue
		}
		if !slices.ContainsFunc(eps, still) {
			continue
		}
		b, _ := json.Marshal(eps)
		now := s.cfg.Now()
		row := models.MediaSubscriptionTorrent{
			SubscriptionID: sub.ID, SiteName: adoptedSite(dlID), TorrentID: hash, InfoHash: hash, Title: truncate(t.Name, 512),
			Score: profile.points(m), Episode: eps[0], EpisodeEnd: eps[len(eps)-1], Complete: sp.Whole && len(eps) >= max(sub.TotalEpisodes, 1),
			CoveredEpisodes: string(b), SizeBytes: t.TotalSize,
			DownloaderID: dlID, Adopted: true, Status: models.MediaSubTorrentDownloading,
			Message: "下载器里已经有这个种子（不是订阅推送的，认领进来）", CreatedAt: now, UpdatedAt: now,
		}
		if err := s.cfg.DB.WithContext(ctx).Create(&row).Error; err != nil {
			s.cfg.Logger.Warnf("[订阅] 认领下载器里的种子 %s 失败: %v", t.Name, err)
			continue
		}
		known[hash] = true
		for _, n := range eps {
			taken[n] = true
		}
		step(ctx, stepAdopt, "认领了下载器里已有的 %s（%s）", t.Name, episodeList(eps))
		out = append(out, row)
	}
	return out, nil
}

// selectedEpisodes 是下载器里一个种子实际要下的集：按文件列表里选中的视频文件认——种子名常写成整季（M-Team 上 HHWEB
// 一集一个种子，种子名却是季的目录名），季包也可能只选了几集。文件对不出集时按种子名；种子名写的是整季的认不出（返回假）。
func (s *Service) selectedEpisodes(ctx context.Context, mp *episodeMapper, dl downloader.Downloader, t downloader.Torrent, sp span) ([]int, bool) {
	if dl != nil {
		if files, err := dl.GetTorrentFiles(t.ID); err == nil {
			paths := make([]string, 0, len(files))
			for _, f := range files {
				// 优先级 0 是不下载
				if f.Priority != 0 {
					paths = append(paths, f.Name)
				}
			}
			if eps := s.fileEpisodes(ctx, mp, paths); len(eps) > 0 {
				return eps, true
			}
		}
	}
	if sp.Whole || sp.Start <= 0 {
		return nil, false
	}
	eps := make([]int, 0, max(sp.End, sp.Start)-sp.Start+1)
	for n := sp.Start; n <= max(sp.End, sp.Start); n++ {
		eps = append(eps, n)
	}
	return eps, true
}

// ---- 重建 ----

type rebuildOpts struct {
	set Settings
	// adopt：认领下载器里的种子（只在后台刷新与评估时，订阅在找资源时）
	adopt bool
	// fresh：按 seasonRefresh 绕过缓存问 TMDB
	fresh bool
}

// rebuildLedger 重建一个追剧的台账并写回（只改变了的行）。电影没有台账，返回 nil。
func (s *Service) rebuildLedger(ctx context.Context, sub *models.MediaSubscription, opt rebuildOpts) (*ledger, error) {
	if sub.MediaType != models.MediaKindTV {
		return nil, nil
	}
	season, err := s.seasonFor(ctx, sub, opt.fresh)
	if err != nil {
		return nil, err
	}
	lg := &ledger{season: season, listed: len(season.Episodes)}
	lg.total = sub.TotalEpisodes
	if !sub.TotalEpisodesManual {
		lg.total = max(lg.listed, sub.TotalEpisodes)
		if lg.total != sub.TotalEpisodes {
			if err = s.cfg.DB.WithContext(ctx).Model(&models.MediaSubscription{}).Where("id = ? AND total_episodes_manual = ?", sub.ID, false).
				Update("total_episodes", lg.total).Error; err == nil {
				sub.TotalEpisodes = lg.total
			}
		}
	}
	var existing []models.MediaSubscriptionEpisode
	if err = s.cfg.DB.WithContext(ctx).Where("subscription_id = ?", sub.ID).Order("episode").Find(&existing).Error; err != nil {
		return nil, fmt.Errorf("读取追剧台账失败: %w", err)
	}
	old := map[int]models.MediaSubscriptionEpisode{}
	for _, r := range existing {
		old[r.Episode] = r
	}
	lib, err := s.libraryRows(ctx, sub)
	if err != nil {
		return nil, err
	}
	onServer := s.countedEpisodes(ctx, sub)
	linked, err := s.torrents(ctx, sub.ID)
	if err != nil {
		return nil, err
	}
	start := max(sub.StartEpisode, 1)
	lg.start, lg.today = start, s.cfg.Now().In(time.Local).Format(time.DateOnly)
	lg.unconfirmed = map[uint]bool{}
	for _, t := range linked {
		if t.Status == models.MediaSubTorrentDownloading && unconfirmedPack(t) {
			lg.unconfirmed[t.ID] = true
		}
	}
	required := func(n int) bool { return n >= start && n <= lg.total && !old[n].ManualSkip }
	downloadingAt := func(n int) *models.MediaSubscriptionTorrent {
		var fallback *models.MediaSubscriptionTorrent
		for i := range linked {
			if linked[i].Status == models.MediaSubTorrentDownloading && covered(linked[i])(n) {
				if !lg.unconfirmed[linked[i].ID] {
					return &linked[i]
				}
				if fallback == nil {
					fallback = &linked[i]
				}
			}
		}
		return fallback
	}
	if opt.adopt && sub.Status == models.MediaSubActive && s.cfg.Downloaders != nil {
		need := func(n int) bool {
			_, in := lib[n]
			_, srv := onServer[n]
			return required(n) && !in && !srv && downloadingAt(n) == nil
		}
		adopted, aerr := s.adopt(ctx, sub, opt.set, s.mapperFor(ctx, sub, season), need, linked)
		if aerr != nil {
			lg.listErr = aerr.Error()
		}
		linked = append(linked, adopted...)
	}
	lg.downloaded = map[uint]bool{}
	for _, t := range linked {
		if t.Status == models.MediaSubTorrentDownloading && t.DownloadedAt != nil {
			lg.downloaded[t.ID] = true
		}
	}
	today := lg.today
	now := s.cfg.Now()
	lockG, lockR, locked := lockOf(sub)
	seen := lockText(lockG, lockR)
	window := airWindow(sub)
	lg.rows = make([]models.MediaSubscriptionEpisode, 0, lg.total)
	for n := 1; n <= lg.total; n++ {
		r := models.MediaSubscriptionEpisode{SubscriptionID: sub.ID, Episode: n}
		if o, ok := old[n]; ok {
			r = o
		}
		r.AirDate, r.Name = "", ""
		if e := season.Episode(n); e != nil {
			r.AirDate, r.Name = e.AirDate, truncate(e.Name, 255)
		}
		r.Source, r.Ref, r.VersionGroup, r.VersionResolution = "", "", "", ""
		h, inLib := lib[n]
		hit, inServer := onServer[n]
		t := downloadingAt(n)
		// TMDB 没写播出日期、已经入库或在下载的集也算播出了（站点上先有了，见 addReleasedEarly），进度照样数上；
		// 写了以后日期的集提前入库了也不算（Sonarr 的百分比到 100 为止）
		aired := airedOn(r.AirDate, today) || (r.AirDate == "" && (inLib || inServer || t != nil))
		switch {
		case inLib:
			r.State, r.Source, r.Ref = models.MediaEpisodeLibrary, models.MediaEpisodeFromLibrary, strconv.FormatUint(uint64(h.ID), 10)
			title := h.TorrentName
			if title == "" {
				title = h.SourcePath
			}
			m := s.parse(ctx, title, "")
			r.VersionGroup, r.VersionResolution = truncate(m.Group, 64), m.Resolution
		case inServer:
			// 整理记录里没有、开了「算作已入库」的媒体服务器里有：版本不知道
			r.State, r.Source, r.Ref = models.MediaEpisodeLibrary, models.MediaEpisodeFromServer, truncate(serverindex.Ref(hit), 64)
		case t != nil:
			r.State, r.Source, r.Ref = models.MediaEpisodeDownloading, models.MediaEpisodeFromSubscription, strconv.FormatUint(uint64(t.ID), 10)
			if t.Adopted && strings.HasPrefix(t.SiteName, models.MediaAdoptedSitePrefix) {
				r.Source = models.MediaEpisodeFromDownloader
			}
			m := s.parse(ctx, t.Title, t.Subtitle)
			r.VersionGroup, r.VersionResolution = truncate(m.Group, 64), m.Resolution
		case !required(n):
			// 起始集以前的与跳过的：已经入库或在下载的照样显示（上面），其余不追
			r.State = models.MediaEpisodeSkipped
		case aired:
			// 播出很久还没有锁住的版本才算等版本；站点上找到过锁住的版本（种子文件没下载下来）的按缺的接着找
			r.State = models.MediaEpisodeMissing
			if at, ok := airTime(sub, r.AirDate); ok && locked && !r.ManualUnlock && r.VersionSeen != seen && now.Sub(at) >= window {
				r.State = models.MediaEpisodeWaitingVersion
			}
		default:
			r.State = models.MediaEpisodeUpcoming
		}
		if r.State == models.MediaEpisodeWaitingVersion {
			if r.WaitingSince == nil {
				r.WaitingSince = &now
			}
		} else {
			r.WaitingSince, r.WaitingNotifiedAt = nil, nil
		}
		if opt.fresh && sub.ScheduleKind == models.MediaScheduleAirtime && r.State == models.MediaEpisodeMissing {
			prev := old[n]
			if prev.AirDate != r.AirDate || prev.State != r.State {
				if at, ok := airTime(sub, r.AirDate); ok && !now.Before(at.Add(hoursOr(sub.AirDelayHours, defaultAirDelay))) {
					lg.newlyDue = true
				}
			}
		}
		trackMissing(&r, sub, opt.set.Enabled && lg.listErr == "", now)
		if required(n) {
			lg.required = append(lg.required, n)
			if aired {
				lg.aired++
			}
			if r.State == models.MediaEpisodeMissing || r.State == models.MediaEpisodeWaitingVersion {
				lg.missing = append(lg.missing, n)
			}
		}
		lg.rows = append(lg.rows, r)
	}
	if err := s.saveLedger(ctx, sub.ID, old, lg.rows, lg.total); err != nil {
		return nil, err
	}
	return lg, nil
}

// sameRow 报告台账的一行有没有变（不看更新时间与编号）。
func sameRow(a, b models.MediaSubscriptionEpisode) bool {
	tm := func(t *time.Time) int64 {
		if t == nil {
			return 0
		}
		return t.Unix()
	}
	return a.AirDate == b.AirDate && a.Name == b.Name && a.State == b.State && a.Source == b.Source && a.Ref == b.Ref &&
		a.VersionGroup == b.VersionGroup && a.VersionResolution == b.VersionResolution && a.ManualSkip == b.ManualSkip &&
		a.ManualUnlock == b.ManualUnlock && tm(a.WaitingSince) == tm(b.WaitingSince) && tm(a.WaitingNotifiedAt) == tm(b.WaitingNotifiedAt) &&
		tm(a.MissingSince) == tm(b.MissingSince)
}

// checkMissingStart 只在有集要开始计时时复核一次。读取分集期间订阅可能已暂停或关闭，
// 不能用旧的开关把刚清空的计时写回去。
func checkMissingStart(tx *gorm.DB, subID uint, old map[int]models.MediaSubscriptionEpisode, rows []models.MediaSubscriptionEpisode) error {
	if !slices.ContainsFunc(rows, func(r models.MediaSubscriptionEpisode) bool {
		return r.MissingSince != nil && r.MissingSince != old[r.Episode].MissingSince
	}) {
		return nil
	}
	enabled := tx.Model(&models.MediaSubscribeSetting{}).Select("1").Where("id = 1 AND enabled = ?", true)
	var count int64
	if err := tx.Model(&models.MediaSubscription{}).
		Where("id = ? AND status = ? AND schedule_kind <> '' AND EXISTS (?)", subID, models.MediaSubActive, enabled).
		Count(&count).Error; err != nil {
		return fmt.Errorf("检查缺集计时状态失败: %w", err)
	}
	if count == 0 {
		for i := range rows {
			rows[i].MissingSince, rows[i].MissingNotifiedAt = nil, nil
		}
	}
	return nil
}

// saveLedger 写回台账：只写变了的行，删掉超出总集数的行。
func (s *Service) saveLedger(ctx context.Context, subID uint, old map[int]models.MediaSubscriptionEpisode, rows []models.MediaSubscriptionEpisode, total int) error {
	now := s.cfg.Now()
	return s.cfg.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := checkMissingStart(tx, subID, old, rows); err != nil {
			return err
		}
		for i := range rows {
			r := &rows[i]
			o, ok := old[r.Episode]
			if ok && sameRow(o, *r) {
				continue
			}
			r.UpdatedAt = now
			if !ok {
				if err := tx.Create(r).Error; err != nil {
					return fmt.Errorf("保存追剧台账失败: %w", err)
				}
				continue
			}
			changes := map[string]any{
				"air_date": r.AirDate, "name": r.Name, "state": r.State, "source": r.Source, "ref": r.Ref,
				"version_group": r.VersionGroup, "version_resolution": r.VersionResolution,
				"waiting_since": r.WaitingSince, "waiting_notified_at": r.WaitingNotifiedAt, "updated_at": now,
			}
			// 同一段缺集的重建不能把并发入队刚写的提醒时间覆盖回去。
			if r.MissingSince != o.MissingSince {
				changes["missing_since"], changes["missing_notified_at"] = r.MissingSince, nil
			}
			if err := tx.Model(&models.MediaSubscriptionEpisode{}).Where("id = ?", o.ID).Updates(changes).Error; err != nil {
				return fmt.Errorf("保存追剧台账失败: %w", err)
			}
		}
		if err := tx.Where("subscription_id = ? AND episode > ?", subID, total).Delete(&models.MediaSubscriptionEpisode{}).Error; err != nil {
			return fmt.Errorf("保存追剧台账失败: %w", err)
		}
		return nil
	})
}

// ledgerRows 读台账（没有时重建一次，不认领下载器里的种子）。
func (s *Service) ledgerRows(ctx context.Context, sub *models.MediaSubscription) (*ledger, error) {
	var rows []models.MediaSubscriptionEpisode
	if err := s.cfg.DB.WithContext(ctx).Where("subscription_id = ?", sub.ID).Order("episode").Find(&rows).Error; err != nil {
		return nil, fmt.Errorf("读取追剧台账失败: %w", err)
	}
	if len(rows) == 0 {
		return s.rebuildLedger(ctx, sub, rebuildOpts{})
	}
	lg := &ledger{total: sub.TotalEpisodes, listed: sub.TotalEpisodes, rows: rows}
	today := s.cfg.Now().In(time.Local).Format(time.DateOnly)
	for _, r := range rows {
		if r.State == models.MediaEpisodeSkipped {
			continue
		}
		lg.required = append(lg.required, r.Episode)
		if airedOn(r.AirDate, today) || (r.AirDate == "" && (r.State == models.MediaEpisodeLibrary || r.State == models.MediaEpisodeDownloading)) {
			lg.aired++
		}
		if r.State == models.MediaEpisodeMissing || r.State == models.MediaEpisodeWaitingVersion {
			lg.missing = append(lg.missing, r.Episode)
		}
	}
	return lg, nil
}
