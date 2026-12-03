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

// shiftEpisodes 按追剧跨季接着编号的规则换算一个文件的季集（planItems 算好的：文件名里的，没写季时是种子标题的，都没写时是
// 第 1 季）。fm 是文件名解析出的。规则按制作组选：种子标题里的组（推送时按它选的规则），认不出时看文件名里的。写的季要在追剧的
// 季前面，文件名写明 S00 的特别篇不算，追剧选了剧集组的不换算（剧集组自己换算季集）；前面那一季自己的集、后面的季的集照文件名。
func (s *Service) shiftEpisodes(ctx context.Context, p *Plan, it *PlanItem, fm meta.Meta) {
	f := p.follow
	if f == nil || len(f.Offsets) == 0 || f.Season <= 1 || f.EpisodeGroup != "" || f.MediaType != tmdb.KindTV || p.Match == nil || f.TMDBID != p.Match.ID {
		return
	}
	r, ok := f.Offsets.For(firstNonEmpty(p.meta.Group, fm.Group))
	if !ok || !r.Crosses(it.Season, f.Season) || epoffset.Special(path.Base(it.Rel)) {
		return
	}
	written := transfer.SeasonEpisode(it.Season, it.Episode, it.EpisodeEnd)
	from, to, ok := epoffset.Cross(r, it.Season, f.Season, it.Episode, it.EpisodeEnd, f.Total, func(n int) int { return s.seasonCount(ctx, p, n) })
	if !ok {
		return
	}
	it.Season, it.Episode, it.EpisodeEnd = f.Season, from, 0
	if to > from {
		it.EpisodeEnd = to
	}
	it.offsetNote = fmt.Sprintf("%s 按集号偏移 %+d（跨季接着编号）是 %s", written, r.Offset, transfer.SeasonEpisode(it.Season, it.Episode, it.EpisodeEnd))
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
