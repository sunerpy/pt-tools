package organize

import (
	"fmt"
	"path"

	"github.com/sunerpy/pt-tools/internal/media/epoffset"
	"github.com/sunerpy/pt-tools/internal/media/meta"
	"github.com/sunerpy/pt-tools/internal/media/tmdb"
	"github.com/sunerpy/pt-tools/internal/media/transfer"
)

// 集号偏移：追剧给制作组设了集号偏移（TMDB 的集号 = 写的集号 + 偏移）时，订阅推送或认领的种子整理入库前，每个文件的集号先按它
// 换成 TMDB 的集号（选了剧集组时在剧集组换算之后），再命名与刮削。规则和订阅对种子时相同（见 internal/media/epoffset），整理记录
// 里的季集就是追剧推送时算的那几集，追剧台账认得出，不会当作还缺、再下一份。

// shiftEpisodes 按追剧的集号偏移换算一个文件的季集（planItems 算好的：文件名里的，没写季时是种子标题的，都没写时是第 1 季）。
// fm 是文件名解析出的。规则按制作组选：种子标题里的组（推送时按它选的规则），认不出时看文件名里的。
//   - 写的季是追剧的季：加上偏移，不到第 1 集的部分去掉；整段都不到第 1 集时照文件名里的集号整理，写明原因；
//   - 规则勾了跨季接着编号、写的是前面的季（写明 S00 的特别篇不算）、追剧没选剧集组：加上偏移以后算作追剧这一季的集；整段都不到
//     第 1 集的是前面那一季的集，照文件名整理。
func (p *Plan) shiftEpisodes(it *PlanItem, fm meta.Meta) {
	f := p.follow
	if f == nil || len(f.Offsets) == 0 || f.Season <= 0 || f.MediaType != tmdb.KindTV || p.Match == nil || f.TMDBID != p.Match.ID {
		return
	}
	r, ok := f.Offsets.For(firstNonEmpty(p.meta.Group, fm.Group))
	if !ok || r.Offset == 0 {
		return
	}
	name := path.Base(it.Rel)
	written := transfer.SeasonEpisode(it.Season, it.Episode, it.EpisodeEnd)
	season := it.Season
	switch {
	case it.Season == f.Season:
	case f.EpisodeGroup == "" && r.Crosses(it.Season, f.Season) && !epoffset.Special(name):
		season = f.Season
	default:
		return
	}
	from, to, ok := epoffset.Shift(r.Offset, it.Episode, it.EpisodeEnd)
	if !ok {
		if season == it.Season {
			p.noteOffset(it, fmt.Sprintf("%s 按集号偏移 %+d 不到第 1 集，按文件名里的集号整理", written, r.Offset), name)
		}
		return
	}
	it.Season, it.Episode, it.EpisodeEnd = season, from, 0
	if to > from {
		it.EpisodeEnd = to
	}
	it.offsetNote = fmt.Sprintf("%s 按集号偏移 %+d 是 %s", written, r.Offset, transfer.SeasonEpisode(it.Season, it.Episode, it.EpisodeEnd))
}

// noteOffset 记下一个文件没按集号偏移换算的原因：写进它的整理记录，也写进这次整理的说明。
func (p *Plan) noteOffset(it *PlanItem, note, name string) {
	it.offsetNote = note
	p.Notes = append(p.Notes, name+"："+note)
}
