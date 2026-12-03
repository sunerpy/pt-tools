package organize

import (
	"context"
	"fmt"
	"path"

	"github.com/sunerpy/pt-tools/internal/media/epoffset"
	"github.com/sunerpy/pt-tools/internal/media/meta"
	"github.com/sunerpy/pt-tools/internal/media/tmdb"
	"github.com/sunerpy/pt-tools/internal/media/transfer"
)

// 跨季接着编号：追剧给制作组设了勾着「跨季接着编号」的集号偏移（这个组把这一季接着前面的季往下编，第 2 季第 1 集写成 S01E171）
// 时，订阅推送或认领的种子整理入库前，写的是前面的季的文件按偏移换成追剧这一季的集再命名与刮削。规则和订阅对种子、按文件认集时
// 相同（见 internal/media/epoffset），整理记录里的季集就是追剧推送时算的那几集，追剧台账认得出，不会当作还缺、再下一份。
// 只有这种规则换算：没勾跨季的集号偏移整理时照文件名里的集号（和以前一样）。

// shiftEpisodes 按追剧跨季接着编号的规则换算一个文件的季集（planItems 算好的季集：文件名里的，没写季时是种子名的，都没写时是
// 第 1 季；按剧集组换算了的不到这里）。fm 是文件名解析出的。几个追剧（同一部剧的几季）都有这个种子时从后面的季往前试，换得出
// 那一季的集的用它：接着编号时后面的季的偏移更大，换得出的集不会落在前面的季里。每个追剧按它对这个种子用的标题（见
// FollowSeason.Title）选规则、认季：规则先按标题里的组，认不出时看文件名；季按文件名里写的，没写时按标题自己写的，都没写是第 1 季
// （和追剧按文件认集一样；种子里只有一个视频时，追剧推送前核对过文件名算出的集和标题的一样）。写的季要在追剧的季前面，文件名写明
// S00 的特别篇不算，选了剧集组的追剧没有集号偏移（剧集组自己换算季集）；换不出哪一季的集的（前面的季自己的集、更后面的季的集）照文件名。
func (s *Service) shiftEpisodes(ctx context.Context, p *Plan, it *PlanItem, fm meta.Meta) {
	h := p.follow
	if h == nil || len(h.Follows) == 0 || h.MediaType != tmdb.KindTV || p.Match == nil || h.TMDBID != p.Match.ID {
		return
	}
	if epoffset.Special(path.Base(it.Rel)) {
		return
	}
	for _, f := range h.Follows {
		if len(f.Offsets) == 0 || f.Season <= 1 {
			continue
		}
		tm := s.followTitle(ctx, p, f.Title)
		r, ok := f.Offsets.For(firstNonEmpty(tm.Group, fm.Group))
		season := fm.Season
		if season == 0 {
			season = tm.Season
		}
		if !ok || !r.Crosses(season, f.Season) {
			continue
		}
		from, to, ok := epoffset.Cross(r, season, f.Season, it.Episode, it.EpisodeEnd, f.Total, func(n int) int { return s.seasonCount(ctx, p, n) })
		if !ok {
			continue
		}
		written := transfer.SeasonEpisode(max(season, 1), it.Episode, it.EpisodeEnd)
		// 剧集组里没有、按文件名里的季集的说明不再成立；已经整理过、照记录留在文件名的季集上时再写回去（见 keepRowEpisodes）
		it.unshifted, it.groupMiss = [3]int{it.Season, it.Episode, it.EpisodeEnd}, it.groupNote
		p.dropNote(it)
		it.Season, it.Episode, it.EpisodeEnd = f.Season, from, 0
		if to > from {
			it.EpisodeEnd = to
		}
		it.offsetNote = fmt.Sprintf("%s 按集号偏移 %+d（跨季接着编号）是 %s", written, r.Offset, transfer.SeasonEpisode(it.Season, it.Episode, it.EpisodeEnd))
		return
	}
}

// followTitle 是追剧对这个种子用的标题解析出的（只解析标题，不看副标题；有识别词时同样套用）；没有标题时是下载器里的种子名解析出的。
func (s *Service) followTitle(ctx context.Context, p *Plan, title string) meta.Meta {
	if title == "" {
		return p.meta
	}
	if m, ok := p.titleMetas[title]; ok {
		return m
	}
	m, err := s.cfg.Recognizer.Parse(ctx, title, "")
	if err != nil {
		m = meta.Parse(title, "")
	}
	if p.titleMetas == nil {
		p.titleMetas = map[string]meta.Meta{}
	}
	p.titleMetas[title] = m
	return m
}

// seasonCount 是 TMDB 上这部剧第 n 季的集数（剧集详情的季列表，有缓存；一次整理只读一次），取不到时为 0。
func (s *Service) seasonCount(ctx context.Context, p *Plan, n int) int {
	if p.seasonCounts == nil {
		p.seasonCounts = map[int]int{}
		if p.tmdbClient != nil && p.Match != nil {
			if list, err := p.tmdbClient.Seasons(ctx, p.Match.ID); err == nil {
				for _, ss := range list {
					p.seasonCounts[ss.Number] = ss.EpisodeCount
				}
			}
		}
	}
	return p.seasonCounts[n]
}
