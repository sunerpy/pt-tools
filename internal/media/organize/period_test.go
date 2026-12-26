package organize

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/sunerpy/pt-tools/internal/media/epoffset"
	"github.com/sunerpy/pt-tools/internal/media/transfer"
	"github.com/sunerpy/pt-tools/models"
)

const varietyID = 303333

func varietyEnv(t *testing.T) *env {
	t.Helper()
	e := newEnv(t)
	e.library(LibraryInput{Name: "综艺", Kind: models.MediaKindTV, Path: e.tv})
	e.settings(SettingsInput{MinVideoMB: 1})
	return e
}

func TestOrganizeVarietyParts(t *testing.T) {
	e := varietyEnv(t)
	// 同一季四个独立的种子，先下两期的 Part1，再下两期的 Part2。
	for i, n := range []int{1, 3, 2, 4} {
		name := fmt.Sprintf("[喜人奇妙夜 第3季].Amazing.Night.2026.S03E%02d.Part%d.2160p.60fps.WEB-DL-ADWeb", i%2+1, i/2+1)
		hash := fmt.Sprintf("%040x", i+1)
		e.addTorrent(hash, name, map[string]int{name + ".mkv": 2}, nil)
		e.followHint(MediaHint{MediaType: models.MediaKindTV, TMDBID: varietyID, Follows: []FollowSeason{{
			Title: name, Season: 3, Episode: n, EpisodeEnd: n,
		}}})
		req := Request{DownloaderID: 1, Hash: hash}
		plan, err := e.svc.Preview(e.ctx, req)
		require.NoError(t, err)
		require.Len(t, plan.Items, 1)
		it := plan.Items[0]
		assert.Equal(t, n, it.Episode)
		assert.Contains(t, it.Target, fmt.Sprintf("S03E%02d", n))
		assert.Equal(t, []string{"第1期上", "第1期下", "第2期（上）", "第2期（下）"}[n-1], it.EpisodeTitle)
		got, err := e.svc.Organize(e.ctx, req)
		require.NoError(t, err)
		assert.Equal(t, 1, got.Created)
	}
	rows := e.history()
	require.Len(t, rows, 4)
	for i, n := range []int{1, 3, 2, 4} {
		r := rows[i]
		assert.Equal(t, models.MediaTransferDone, r.Status)
		assert.Equal(t, n, r.Episode)
		assert.Zero(t, r.EpisodeEnd)
		src, err := os.Stat(r.SourcePath)
		require.NoError(t, err)
		dst, err := os.Stat(r.TargetPath)
		require.NoError(t, err)
		assert.True(t, os.SameFile(src, dst))
	}
}

func TestOrganizeVarietyPackByFile(t *testing.T) {
	e := varietyEnv(t)
	name := "Amazing.Night.S03"
	files := map[string]int{
		"Show.S3E1.Part1.2160p.mkv":  2,
		"Show.S3E1.Part2.2160p.mkv":  2,
		"Show.S3E3.Part.2.2160p.mkv": 2,
		"Show.S3E3.part 3.2160p.mkv": 2,
		"喜人奇妙夜.第2期（下）.mkv":           2,
		"Sub.S3E1.Part2.chs.srt":     0,
	}
	e.addTorrent(crossHash, name, files, nil)
	req := Request{DownloaderID: 1, Hash: crossHash, MediaType: models.MediaKindTV, TMDBID: varietyID}
	plan, err := e.svc.Preview(e.ctx, req)
	require.NoError(t, err)
	require.Len(t, plan.Items, 5)
	for _, it := range plan.Items {
		want := map[string]int{"Show.S3E1.Part1.2160p.mkv": 1, "Show.S3E1.Part2.2160p.mkv": 2, "Show.S3E3.Part.2.2160p.mkv": 6, "Show.S3E3.part 3.2160p.mkv": 7, "喜人奇妙夜.第2期（下）.mkv": 4}[it.Rel]
		assert.Equal(t, want, it.Episode, it.Rel)
		assert.Contains(t, it.Target, fmt.Sprintf("S03E%02d", want))
		if want == 2 {
			require.Len(t, it.Subtitles, 1)
			assert.Contains(t, it.Subtitles[0].Target, "S03E02")
		} else {
			assert.Empty(t, it.Subtitles)
		}
	}
	res, err := e.svc.Organize(e.ctx, req)
	require.NoError(t, err)
	assert.Equal(t, 5, res.Created)
}

func TestOrganizeVarietySingleTitle(t *testing.T) {
	e := varietyEnv(t)
	name := "Amazing.Night.S03E02.Part2"
	e.addTorrent(crossHash, "Amazing.Night", map[string]int{"EP02.mkv": 2}, nil)
	e.followHint(MediaHint{MediaType: models.MediaKindTV, TMDBID: varietyID, Follows: []FollowSeason{{Season: 3, Title: name, Episode: 4}}})
	plan, _ := previewTargets(t, e, Request{DownloaderID: 1, Hash: crossHash})
	require.Len(t, plan.Items, 1)
	assert.Equal(t, 3, plan.Items[0].Season)
	assert.Equal(t, 4, plan.Items[0].Episode)
}

func TestOrganizeVarietyRetryOldLinks(t *testing.T) {
	e := varietyEnv(t)
	name := "Amazing.Night.S03E02.Part1.2160p"
	e.addTorrent(crossHash, name, map[string]int{name + ".mkv": 2}, nil)
	req := Request{DownloaderID: 1, Hash: crossHash, MediaType: models.MediaKindTV, TMDBID: varietyID}
	plan, _ := previewTargets(t, e, req)
	it := plan.Items[0]
	old := filepath.Join(e.tv, "喜人奇妙夜 (2024)", "Season 3", "喜人奇妙夜 - S03E02 - 第1期下.mkv")
	require.NoError(t, os.MkdirAll(filepath.Dir(old), 0o755))
	require.NoError(t, os.Link(it.Source, old))
	fileID, err := transfer.FileID(old)
	require.NoError(t, err)
	r := models.MediaTransferHistory{
		DownloaderID: 1, InfoHash: crossHash, LibraryID: plan.Library.ID, MediaType: models.MediaKindTV, TMDBID: varietyID,
		Season: 3, Episode: 2, SourcePath: it.Source, TorrentName: name, TargetPath: old, TargetFileID: fileID, RootPath: e.tv,
		Mode: models.MediaModeHardlink, Status: models.MediaTransferDone, MatchSource: sourceSubscription,
	}
	require.NoError(t, e.db.Create(&r).Error)
	other := strings.Repeat("e", 40)
	e.addTorrent(other, "Amazing.Night.S03E01.Part2", map[string]int{"Amazing.Night.S03E01.Part2.mkv": 2}, nil)
	e.followHint(MediaHint{MediaType: models.MediaKindTV, TMDBID: varietyID})
	res, err := e.svc.Organize(e.ctx, Request{DownloaderID: 1, Hash: other})
	require.NoError(t, err)
	assert.Equal(t, 1, res.Skipped)
	automatic, err := e.svc.Organize(e.ctx, Request{DownloaderID: 1, Hash: crossHash, Auto: true})
	require.NoError(t, err)
	assert.Zero(t, automatic.Changed)
	require.FileExists(t, old)
	rows := e.history()
	require.Len(t, rows, 2)
	assert.Equal(t, 2, rows[0].Episode)
	// 旧记录没有文件编号，或旧链接已被用户换过时，即使同路径也不纠正。
	for _, id := range []string{"", "stale"} {
		require.NoError(t, e.db.Model(&r).Update("target_file_id", id).Error)
		res, err = e.svc.Retry(e.ctx, r.ID)
		require.NoError(t, err)
		assert.Zero(t, res.Changed)
		require.FileExists(t, old)
		assert.Equal(t, 2, e.history()[0].Episode)
	}
	require.NoError(t, e.db.Model(&r).Update("target_file_id", fileID).Error)
	// 整理历史里已成功的记录走「重新整理」预览；只有跳过的记录点「重试」。
	manual := Request{DownloaderID: 1, Hash: crossHash}
	correction, _ := previewTargets(t, e, manual)
	assert.Equal(t, ItemChange, correction.Items[0].Status)
	assert.Equal(t, old, correction.Items[0].PriorTarget)
	assert.Contains(t, correction.Items[0].Target, "S03E03")
	res, err = e.svc.Organize(e.ctx, manual)
	require.NoError(t, err)
	require.Equal(t, 1, res.Changed, "%v", res.Messages)
	assert.NoFileExists(t, old)
	res, err = e.svc.Retry(e.ctx, rows[1].ID)
	require.NoError(t, err)
	require.Equal(t, 1, res.Created)
	rows = e.history()
	require.Len(t, rows, 2)
	assert.Equal(t, 3, rows[0].Episode)
	assert.Equal(t, 2, rows[1].Episode)
	for _, h := range rows {
		assert.Equal(t, models.MediaTransferDone, h.Status)
		assert.FileExists(t, h.TargetPath)
		assert.FileExists(t, h.SourcePath)
	}
}

func TestOrganizeVarietyRulesAndUnknown(t *testing.T) {
	for _, tc := range []struct {
		title    string
		rules    epoffset.Rules
		expected int
	}{
		{"Amazing.Night.S03E02.Part2.2160p-GRP", epoffset.Rules{"grp": {}}, 2},
		{"Amazing.Night.S03E02.Part2.2160p-GRP", epoffset.Rules{"": {}, "grp": {PeriodPart: true}}, 4},
		{"Amazing.Night.S03E02.Part2.2160p-GRP", epoffset.Rules{"other": {}}, 4},
		{"Amazing.Night.S03E02.2160p-GRP", nil, 2},
		{"Amazing.Night.S03E02.Part3.2160p-GRP", nil, 0},
	} {
		t.Run(tc.title, func(t *testing.T) {
			e := varietyEnv(t)
			e.addTorrent(crossHash, tc.title, map[string]int{tc.title + ".mkv": 2}, nil)
			e.followHint(MediaHint{MediaType: models.MediaKindTV, TMDBID: varietyID, Follows: []FollowSeason{{Season: 3, Title: tc.title, Planned: true, Offsets: tc.rules}}})
			p, _ := previewTargets(t, e, Request{DownloaderID: 1, Hash: crossHash})
			it := p.Items[0]
			if tc.expected == 0 {
				assert.Equal(t, ItemFailed, it.Status)
				assert.Empty(t, it.Target)
				assert.Contains(t, it.Message, "集号对不上")
			} else {
				assert.Equal(t, tc.expected, it.Episode)
				assert.Equal(t, ItemPending, it.Status)
			}
		})
	}
}

func TestVarietyMissingSeasonMetadata(t *testing.T) {
	e := varietyEnv(t)
	name := "Amazing.Night.S04E01.Part2"
	e.addTorrent(crossHash, name, map[string]int{name + ".mkv": 2}, nil)
	p, _ := previewTargets(t, e, Request{DownloaderID: 1, Hash: crossHash, MediaType: models.MediaKindTV, TMDBID: varietyID})
	require.Len(t, p.Items, 1)
	assert.Equal(t, ItemFailed, p.Items[0].Status)
	assert.Empty(t, p.Items[0].Target)
	assert.Contains(t, p.Items[0].Message, "集号对不上")
}

func TestRetryPartNeverRemovesSource(t *testing.T) {
	e := varietyEnv(t)
	name := "Amazing.Night.S03E02.Part1"
	e.addTorrent(crossHash, name, map[string]int{name + ".mkv": 2}, nil)
	p, _ := previewTargets(t, e, Request{DownloaderID: 1, Hash: crossHash, MediaType: models.MediaKindTV, TMDBID: varietyID})
	source := filepath.Join(e.tv, "S03E02.mkv")
	require.NoError(t, os.WriteFile(source, []byte("original"), 0o600))
	id, err := transfer.FileID(source)
	require.NoError(t, err)
	it := &p.Items[0]
	it.Source = source
	p.retryParts = true
	it.row = &models.MediaTransferHistory{
		SourcePath: source, TargetPath: source, TargetFileID: id, Mode: models.MediaModeHardlink, LibraryID: p.Library.ID,
		TMDBID: varietyID, MediaType: models.MediaKindTV, Season: 3, Episode: 2, Status: models.MediaTransferDone,
	}
	assert.False(t, p.retryPart(it), "源文件本身就在库里时，不能把它当成多余硬链接清理")
}

func TestVarietyPartMappingRequiresAgreement(t *testing.T) {
	for _, tc := range []struct {
		name, title, file string
		episode           int
		want              int
	}{
		{"种子标题和文件名分段冲突", "Amazing.Night.S03E01.Part1", "Amazing.Night.S03E01.Part2.mkv", 1, 0},
		{"订阅记录与季详情冲突", "Amazing.Night.S03E02.Part2", "Amazing.Night.S03E02.Part2.mkv", 2, 0},
		{"只有文件名写分段，追剧确认的是另一集", "Amazing.Night.S03E01", "Amazing.Night.S03E01.Part2.mkv", 1, 0},
		{"只有文件名写分段，追剧已确认同一集", "Amazing.Night.S03E02", "Amazing.Night.S03E01.Part2.mkv", 2, 2},
		{"只有标题写分段，文件名写了其他集号", "Amazing.Night.S03E01.Part2", "Amazing.Night.S03E04.mkv", 2, 0},
		{"只有标题写分段，文件名写了期号", "Amazing.Night.S03E01.Part2", "Amazing.Night.S03E01.mkv", 2, 2},
		{"只有标题写分段，文件名写了目标集号", "Amazing.Night.S03E01.Part2", "Amazing.Night.S03E02.mkv", 2, 2},
		{"标题分段与文件名中文相同", "Amazing.Night.S03E01.Part2", "喜人奇妙夜.第1期下.mkv", 2, 2},
		{"订阅已确认分段", "Amazing.Night.S03E02.Part2", "Amazing.Night.S03E02.Part2.mkv", 4, 4},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := varietyEnv(t)
			e.addTorrent(crossHash, tc.title, map[string]int{tc.file: 2}, nil)
			e.followHint(MediaHint{MediaType: models.MediaKindTV, TMDBID: varietyID, Follows: []FollowSeason{{Season: 3, Title: tc.title, Episode: tc.episode}}})
			req := Request{DownloaderID: 1, Hash: crossHash}
			p, _ := previewTargets(t, e, req)
			require.Len(t, p.Items, 1)
			it := p.Items[0]
			if tc.want == 0 {
				assert.Equal(t, ItemFailed, it.Status)
				assert.Empty(t, it.Target)
				assert.Contains(t, it.Message, "不一致")
				req.Auto = true
				res, err := e.svc.Organize(e.ctx, req)
				require.NoError(t, err)
				assert.Equal(t, 1, res.Failed)
				assert.Zero(t, res.Created)
				assert.Empty(t, e.rowOf(crossHash).TargetPath)
			} else {
				assert.Equal(t, tc.want, it.Episode)
				assert.Contains(t, it.Message, "第")
				assert.Contains(t, it.Message, fmt.Sprintf("S03E%02d", tc.want))
			}
		})
	}
}

// 旧版可能仅按下载器的 E02 整理，第二期 Part1 只有追剧收到的站点标题才写明。
// 此时不允许更大的第一期 Part2 覆盖它，用户仍可先手动整理旧记录。
func TestVarietyLargerRequiresSamePart(t *testing.T) {
	for _, tc := range []struct {
		name, oldName string
		same          bool
	}{
		{"旧文件没有分段标记", "Amazing.Night.S03E02", false},
		{"旧文件明确是同一段", "Amazing.Night.S03E01.Part2", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := newEnv(t)
			e.library(LibraryInput{Name: "综艺", Kind: models.MediaKindTV, Path: e.tv, OverwriteMode: OverwriteLarger})
			e.settings(SettingsInput{MinVideoMB: 1})
			e.addTorrent(ep1Old, tc.oldName, map[string]int{tc.oldName + ".mkv": 2}, nil)
			oldReq := Request{DownloaderID: 1, Hash: ep1Old, MediaType: models.MediaKindTV, TMDBID: varietyID}
			created, err := e.svc.Organize(e.ctx, oldReq)
			require.NoError(t, err)
			require.Equal(t, 1, created.Created)
			old := e.rowOf(ep1Old)
			require.Equal(t, 2, old.Episode)
			incoming := "Amazing.Night.S03E01.Part2.2160p"
			e.addTorrent(ep1New, incoming, map[string]int{incoming + ".mkv": 3}, nil)
			req := Request{DownloaderID: 1, Hash: ep1New, MediaType: models.MediaKindTV, TMDBID: varietyID, Auto: true}
			p, _ := previewTargets(t, e, req)
			require.Equal(t, old.TargetPath, p.Items[0].Target)
			res, err := e.svc.Organize(e.ctx, req)
			require.NoError(t, err)
			if tc.same {
				assert.Equal(t, ItemReplace, p.Items[0].Status)
				assert.Equal(t, 1, res.Created)
				assert.True(t, sameFile(t, e.rowOf(ep1New).SourcePath, old.TargetPath))
				return
			}
			assert.Equal(t, ItemExists, p.Items[0].Status)
			assert.Contains(t, p.Items[0].Message, "不会覆盖")
			require.Equal(t, 1, res.Skipped)
			require.True(t, sameFile(t, old.SourcePath, old.TargetPath))
			require.Equal(t, models.MediaTransferDone, e.rowOf(ep1Old).Status)

			e.followHint(MediaHint{MediaType: models.MediaKindTV, TMDBID: varietyID, Follows: []FollowSeason{{
				Season: 3, Title: "Amazing.Night.S03E02.Part1", Episode: 3,
			}}})
			fix, _ := previewTargets(t, e, oldReq)
			require.Equal(t, ItemChange, fix.Items[0].Status)
			require.Equal(t, 3, fix.Items[0].Episode)
			corrected, err := e.svc.Organize(e.ctx, oldReq)
			require.NoError(t, err)
			require.Equal(t, 1, corrected.Changed)
			assert.True(t, sameFile(t, old.SourcePath, e.rowOf(ep1Old).TargetPath))
			assert.NoFileExists(t, old.TargetPath)
		})
	}
}
