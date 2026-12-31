package organize

import (
	"context"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"strings"

	"github.com/sunerpy/pt-tools/internal/media/epoffset"
	"github.com/sunerpy/pt-tools/internal/media/epperiod"
	"github.com/sunerpy/pt-tools/internal/media/tmdb"
	"github.com/sunerpy/pt-tools/internal/media/transfer"
	"github.com/sunerpy/pt-tools/models"
)

// periodPart 是一期里明确标出的一个部分。只有一个视频时，文件名省掉的 Part 可以从种子标题补。
type periodPart struct {
	number int
	part   string
}

func partOf(name string) periodPart {
	n, part := epperiod.Parse(name)
	if n <= 0 || part == "" {
		return periodPart{}
	}
	return periodPart{n, part}
}

func (v periodPart) String() string {
	if strings.HasPrefix(v.part, "#") {
		return fmt.Sprintf("第 %d 期 Part %s", v.number, v.part[1:])
	}
	return fmt.Sprintf("第 %d 期%s", v.number, v.part)
}

// mapPart 与搜索、按文件选集使用同一份期号索引。剧集组、明确指定的其他编号规则与跨季换算都优先。
func (s *Service) mapPart(ctx context.Context, p *Plan, it *PlanItem, index func(int) epperiod.Index) {
	name := path.Base(it.Rel)
	if p.group != nil || it.offsetNote != "" || it.EpisodeEnd > it.Episode || epoffset.Special(name) {
		return
	}
	v := partOf(name)
	filePart := v.number != 0
	single := len(p.Items) == 1
	var follow *FollowSeason
	if h := p.follow; h != nil && h.MediaType == tmdb.KindTV && h.TMDBID == p.Match.ID {
		// 下载器和文件名可能只写了 EP01，追剧用的站点标题才写明 S03E01.Part2。
		if single && len(h.Follows) == 1 && it.meta.Season == 0 && p.meta.Season == 0 && !epoffset.Special(p.Name) {
			f := h.Follows[0]
			if !f.Planned && f.Season > 0 && f.Episode > 0 && f.EpisodeEnd <= f.Episode && (filePart || partOf(f.Title).number > 0) &&
				s.followTitle(ctx, p, f.Title).Season == f.Season {
				it.Season = f.Season
			}
		}
		for i := range h.Follows {
			if h.Follows[i].Season == it.Season {
				follow = &h.Follows[i]
				break
			}
		}
	}
	var titlePart periodPart
	if single {
		if follow != nil && !follow.Planned {
			titlePart = partOf(follow.Title)
		}
		if v.number == 0 {
			v = titlePart
			if v.number == 0 {
				v = partOf(p.Name)
			}
			if v.number == 0 {
				v = partOf(p.siteTitle)
			}
		}
	}
	if v.number == 0 {
		return
	}
	forced := false
	if follow != nil {
		group := firstNonEmpty(s.followTitle(ctx, p, follow.Title).Group, it.meta.Group)
		if rule, ok := follow.Offsets.For(group); ok {
			if !rule.PeriodPart {
				return
			}
			forced = true
		}
	}
	ix := index(it.Season)
	if !ix.Variety && !forced {
		return
	}
	// 同时核对文件分段、单集标题和追剧已记录的集号。TMDB 的集名可能在推送后才补全或更改。
	// 发现冲突时不把期号当成集号写进库，也不改写已经成功的整理记录。
	reject := func(reason string) {
		if it.row == nil || it.row.Status != models.MediaTransferDone || !ours(it.row) {
			it.fail(models.MediaFailRecognize, reason)
		}
	}
	n, ok := ix.ByPart(v.number, v.part)
	if !ok {
		reject(fmt.Sprintf("集号对不上：TMDB 上无法唯一确认%s，请核对分集信息后重试", v))
		return
	}
	// 只有文件名写了 Part 时，追剧按标题确认的单集仍须一致。反过来，文件名省略了 Part
	// 时允许写原始期号或换算后的 TMDB 集号，不能用标题把另一个明确集号改掉。
	mismatch := !filePart && it.meta.Episode > 0 && it.meta.Episode != v.number && it.meta.Episode != n
	if single && follow != nil && !follow.Planned && follow.Episode > 0 && follow.EpisodeEnd <= follow.Episode && follow.Episode != n {
		mismatch = true
	}
	if titlePart.number > 0 {
		fromTitle, found := ix.ByPart(titlePart.number, titlePart.part)
		mismatch = mismatch || !found || fromTitle != n
	}
	if mismatch {
		reject(fmt.Sprintf("种子标题、文件名或追剧记录与 TMDB 分集不一致，无法确认%s，请核对后重试", v))
		return
	}
	it.part = v
	it.Episode, it.EpisodeEnd = n, 0
	it.offsetNote = fmt.Sprintf("%s 对应 %s", v, transfer.SeasonEpisode(it.Season, n, 0))
}

// retryPart 只允许手动重试纠正旧版按期号入库的同一集硬链接。自动整理、换库、其他集号规则和用户换过的文件沿用原位置。
func (p *Plan) retryPart(it *PlanItem) bool {
	r := it.row
	if !p.retryParts || it.part.number == 0 || r.Episode != it.part.number || r.Episode == it.Episode ||
		r.Season != it.Season || r.EpisodeEnd > r.Episode || r.MediaType != tmdb.KindTV || r.TMDBID != p.Match.ID ||
		r.LibraryID != p.Library.ID || r.Mode != models.MediaModeHardlink || p.Mode != models.MediaModeHardlink ||
		r.TargetFileID == "" || !transfer.Within(p.Library.Path, r.TargetPath) || sameEntry(it.Source, r.TargetPath) || sameEntry(it.Target, r.TargetPath) {
		return false
	}
	id, err := transfer.FileID(r.TargetPath)
	if err != nil || id != r.TargetFileID {
		return false
	}
	old, err := os.Lstat(r.TargetPath)
	if err != nil || !old.Mode().IsRegular() {
		return false
	}
	src, err := os.Lstat(it.Source)
	return err == nil && os.SameFile(src, old)
}

// protectOldPart 防止「用更大的文件替换」覆盖旧版占错集号的另一段。
// 旧记录只存下载器显示名和文件路径，可能都缺少当初站点标题里的 Part，不能单凭目标集号判定同一段。
func protectOldPart(it *PlanItem, old *models.MediaTransferHistory) bool {
	if it.part.number == 0 {
		return false
	}
	prev := partOf(filepath.Base(old.SourcePath))
	if prev.number == 0 {
		prev = partOf(old.TorrentName)
	}
	return prev != it.part
}
