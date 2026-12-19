package organize

import (
	"context"
	"fmt"
	"path"
	"strings"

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
// （和追剧按文件认集一样）；只有一个视频、追剧推送时按标题算集的种子按标题算（见 titleShift）。写的季要在追剧的季前面，
// 文件名写明 S00 的特别篇不算，选了剧集组的追剧没有集号偏移（剧集组自己换算季集）；换不出哪一季的集的（前面的季自己的集、更后面的季的集）
// 照文件名。
func (s *Service) shiftEpisodes(ctx context.Context, p *Plan, it *PlanItem, fm meta.Meta) {
	h := p.follow
	if h == nil || len(h.Follows) == 0 || h.MediaType != tmdb.KindTV || p.Match == nil || h.TMDBID != p.Match.ID {
		return
	}
	if epoffset.Special(path.Base(it.Rel)) {
		return
	}
	sh, ok := s.fileShift(ctx, p, it, fm)
	if len(p.Items) == 1 {
		if rec, has := s.titleShift(ctx, p, it); has {
			switch {
			case ok && sh.same(rec):
				// 按文件名换算出的就是记的集：写换算的说明
			case !ok && rec.same(shift{season: it.Season, from: it.Episode, to: max(it.EpisodeEnd, it.Episode)}):
				return
			default:
				sh, ok = rec, true
			}
		}
	}
	if !ok {
		return
	}
	// 剧集组里没有、按文件名里的季集的说明不再成立；已经整理过、照记录留在文件名的季集上时再写回去（见 keepRowEpisodes）
	it.unshifted, it.groupMiss = [3]int{it.Season, it.Episode, it.EpisodeEnd}, it.groupNote
	p.dropNote(it)
	it.Season, it.Episode, it.EpisodeEnd = sh.season, sh.from, 0
	if sh.to > sh.from {
		it.EpisodeEnd = sh.to
	}
	it.offsetNote = sh.note + transfer.SeasonEpisode(it.Season, it.Episode, it.EpisodeEnd)
}

// shift 是换算出的季集（这一季的第 from 到第 to 集）与说明的前半句（后面接上换算出的季集）。
type shift struct {
	season, from, to int
	note             string
}

func (a shift) same(b shift) bool { return a.season == b.season && a.from == b.from && a.to == b.to }

// fileShift 按文件名与追剧跨季接着编号的规则算一个文件换成哪一季的哪几集（不改 it）：从后面的季的追剧往前试，换得出的用它。
// 换不了时第二个返回值为假。
func (s *Service) fileShift(ctx context.Context, p *Plan, it *PlanItem, fm meta.Meta) (shift, bool) {
	for _, f := range p.follow.Follows {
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
		return shift{season: f.Season, from: from, to: max(to, from), note: fmt.Sprintf("%s 按集号偏移 %+d（跨季接着编号）是 ", written, r.Offset)}, true
	}
	return shift{}, false
}

// titleShift 是只有一个视频、追剧推送时按标题算集的种子按标题该进的季集（不改 it）。追剧推送这样的种子时只看标题（几个文件的种子
// 才按文件认）；标题与文件名的编号方式不同时（标题只写了接着编的集号、文件名写了这一季，或者反过来）照文件名会算出别的集，台账
// 认不出、还会再下。集按这个追剧现在的规则对标题与副标题重算（和追剧对种子的算法一样，见 subscribe 的 crossView 与 crossSeason；
// 推送以后改了规则时跟着新规则）：规则按标题的组选，集号标题里没写时看副标题，季只看标题自己写的（副标题里写的季不算，只写了集号的
// 当作第 1 季），写的是前面的季时按偏移换算，写的就是这一季时按 TMDB 的集号。只在
// 这个追剧记下的是按标题算的（不是按文件认的）、标题的组的规则跨季接着编号、算出的集数和这个文件一样（种子没下完、只整理到一部分
// 时不算）时有，第二个返回值为真。
func (s *Service) titleShift(ctx context.Context, p *Plan, it *PlanItem) (shift, bool) {
	for _, f := range p.follow.Follows {
		if f.Planned || f.Episode <= 0 || f.Season <= 1 || len(f.Offsets) == 0 || epoffset.Special(f.Title) {
			continue
		}
		tm := s.parseTitle(ctx, p, f.Title, f.Subtitle)
		if tm.Season != 0 && strings.TrimSpace(f.Subtitle) != "" && s.followTitle(ctx, p, f.Title).Season == 0 {
			tm.Season, tm.SeasonEnd = 0, 0
		}
		r, ok := f.Offsets.For(tm.Group)
		if !ok || !r.Cross || r.Offset >= 0 || tm.Episode <= 0 || tm.SeasonEnd > max(tm.Season, 1) {
			continue
		}
		from, to := tm.Episode, max(tm.EpisodeEnd, tm.Episode)
		switch {
		case max(tm.Season, 1) == f.Season:
			// 写的就是这一季：正常编号，按 TMDB 的集号
		case r.Crosses(tm.Season, f.Season):
			if from, to, ok = epoffset.Cross(r, tm.Season, f.Season, from, to, f.Total, func(n int) int { return s.seasonCount(ctx, p, n) }); !ok {
				continue
			}
			to = max(to, from)
		default:
			continue
		}
		if to-from != max(it.EpisodeEnd, it.Episode)-it.Episode {
			continue
		}
		written := transfer.SeasonEpisode(it.Season, it.Episode, it.EpisodeEnd)
		return shift{season: f.Season, from: from, to: to, note: written + " 按追剧推送时对的标题（跨季接着编号）算是 "}, true
	}
	return shift{}, false
}

// followTitle 是追剧对这个种子用的标题解析出的（只解析标题，不看副标题；有识别词时同样套用）；没有标题时是下载器里的种子名解析出的。
func (s *Service) followTitle(ctx context.Context, p *Plan, title string) meta.Meta {
	if title == "" {
		return p.meta
	}
	return s.parseTitle(ctx, p, title, "")
}

// parseTitle 解析追剧对这个种子用的标题与副标题（有识别词时同样套用；一次整理里同样的只解析一次）。
func (s *Service) parseTitle(ctx context.Context, p *Plan, title, subtitle string) meta.Meta {
	key := title + "\x00" + subtitle
	if m, ok := p.titleMetas[key]; ok {
		return m
	}
	m, err := s.cfg.Recognizer.Parse(ctx, title, subtitle)
	if err != nil {
		m = meta.Parse(title, subtitle)
	}
	if p.titleMetas == nil {
		p.titleMetas = map[string]meta.Meta{}
	}
	p.titleMetas[key] = m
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
