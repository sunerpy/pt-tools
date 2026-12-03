package organize

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/sunerpy/pt-tools/internal/media/epoffset"
	"github.com/sunerpy/pt-tools/models"
	"github.com/sunerpy/pt-tools/thirdpart/downloader"
)

const crossHash = "dddddddddddddddddddddddddddddddddddddddd"

// crossTorrent 是一个组接着第 1 季往下编的种子（TMDB 上第 1 季 9 集）：第 9 集是第 1 季的最后一集，第 10–12 集是第 2 季的第 1–3 集
// （第 10–11 集在一个文件里，第 12 集的文件名只写了集号、没写组）；另有一个写明 S00 的特别篇与一个按 TMDB 编号写成第 2 季的文件。
func (e *env) crossTorrent() {
	name := "The.Last.of.Us.S01E09-E12.1080p.WEB-DL-GRP"
	e.addTorrent(crossHash, name, map[string]int{
		name + "/The.Last.of.Us.S01E09.1080p.WEB-DL-GRP.mkv":     5,
		name + "/The.Last.of.Us.S01E10-E11.1080p.WEB-DL-GRP.mkv": 5,
		name + "/The.Last.of.Us.E12.1080p.mkv":                   5,
		name + "/The.Last.of.Us.S00E12.1080p.WEB-DL-GRP.mkv":     5,
		name + "/The.Last.of.Us.S02E05.1080p.WEB-DL-GRP.mkv":     5,
	}, func(t *downloader.Torrent) { t.Category = "tv" })
}

func (e *env) followHint(h MediaHint) {
	e.svc.SetMediaFor(func(context.Context, uint, string) (MediaHint, bool, error) { return h, true, nil })
}

func previewTargets(t *testing.T, e *env, req Request) (*Plan, map[string]string) {
	t.Helper()
	p, err := e.svc.Preview(e.ctx, req)
	require.NoError(t, err)
	require.Empty(t, p.Problem)
	targets := map[string]string{}
	for _, it := range p.Items {
		targets[filepath.Base(it.Rel)] = filepath.Base(it.Target)
	}
	return p, targets
}

// 追剧给这个组设了跨季接着编号的集号偏移 -9：写的是第 1 季、按偏移算得出第 2 季的集的，整理成第 2 季的集（追剧推送时就是按这个
// 算的，台账才认得出）；算出来不到第 1 集的是第 1 季自己的集，照文件名；写明 S00 的特别篇不跨季；写的就是第 2 季的按同一季的
// 偏移算，不到第 1 集时照文件名、写明原因。
func TestOrganizeCrossSeasonOffset(t *testing.T) {
	e := newEnv(t)
	e.defaultLibraries()
	e.settings(SettingsInput{MinVideoMB: 1})
	e.crossTorrent()
	e.followHint(MediaHint{MediaType: models.MediaKindTV, TMDBID: 100088, Season: 2, Offsets: epoffset.Rules{"grp": {Offset: -9, Cross: true}}})

	p, targets := previewTargets(t, e, Request{DownloaderID: 1, Hash: crossHash})
	assert.Equal(t, map[string]string{
		"The.Last.of.Us.S01E09.1080p.WEB-DL-GRP.mkv":     "最后生还者 - S01E09.mkv",
		"The.Last.of.Us.S01E10-E11.1080p.WEB-DL-GRP.mkv": "最后生还者 - S02E01-E02.mkv",
		"The.Last.of.Us.E12.1080p.mkv":                   "最后生还者 - S02E03.mkv",
		"The.Last.of.Us.S00E12.1080p.WEB-DL-GRP.mkv":     "最后生还者 - S01E12.mkv",
		"The.Last.of.Us.S02E05.1080p.WEB-DL-GRP.mkv":     "最后生还者 - S02E05.mkv",
	}, targets)
	assert.Equal(t, []string{"The.Last.of.Us.S02E05.1080p.WEB-DL-GRP.mkv：S02E05 按集号偏移 -9 不到第 1 集，按文件名里的集号整理"}, p.Notes)

	res, err := e.svc.Organize(e.ctx, Request{DownloaderID: 1, Hash: crossHash})
	require.NoError(t, err)
	assert.Equal(t, 5, res.Created)
	byEp := map[int]models.MediaTransferHistory{}
	for _, r := range e.history() {
		byEp[r.Season*100+r.Episode] = r
	}
	require.Len(t, byEp, 5)
	assert.Equal(t, "S01E10-E11 按集号偏移 -9 是 S02E01-E02", byEp[201].Message)
	assert.Equal(t, 2, byEp[201].EpisodeEnd)
	assert.Equal(t, "S01E12 按集号偏移 -9 是 S02E03", byEp[203].Message, "文件名只写了集号、没写组：按种子标题写的第 1 季与组")
	assert.Equal(t, "S02E05 按集号偏移 -9 不到第 1 集，按文件名里的集号整理", byEp[205].Message)
	assert.Empty(t, byEp[109].Message, "第 1 季自己的集不写说明")
	assert.Empty(t, byEp[112].Message, "特别篇不跨季")
	assert.True(t, exists(filepath.Join(e.tv, "最后生还者 (2023)", "Season 2", "最后生还者 - S02E01-E02.mkv")))
}

// 偏移规则只在整理追剧那部剧的种子时用：同一季的偏移（正的、负的）也换算，去掉不到第 1 集的部分；没勾跨季的、别的组的、这个组
// 自己的规则不是偏移的、手动指定了别的条目的，都照文件名。
func TestOrganizeEpisodeOffsetScope(t *testing.T) {
	cases := []struct {
		name  string
		hint  MediaHint
		req   Request
		want  map[string]string
		notes int
	}{
		{
			"同一季的偏移",
			MediaHint{MediaType: models.MediaKindTV, TMDBID: 100088, Season: 2, Offsets: epoffset.Rules{"": {Offset: -2}}},
			Request{},
			map[string]string{"The.Last.of.Us.S02E05.1080p.WEB-DL-GRP.mkv": "最后生还者 - S02E03.mkv"},
			0,
		},
		{
			"没勾跨季：写的是第 1 季的照文件名",
			MediaHint{MediaType: models.MediaKindTV, TMDBID: 100088, Season: 2, Offsets: epoffset.Rules{"grp": {Offset: -9}}},
			Request{},
			map[string]string{"The.Last.of.Us.S01E10-E11.1080p.WEB-DL-GRP.mkv": "最后生还者 - S01E10-E11.mkv"},
			1,
		},
		{
			"这个组自己的规则不是偏移",
			MediaHint{MediaType: models.MediaKindTV, TMDBID: 100088, Season: 2, Offsets: epoffset.Rules{"": {Offset: -9, Cross: true}, "grp": {}}},
			Request{},
			map[string]string{"The.Last.of.Us.S01E10-E11.1080p.WEB-DL-GRP.mkv": "最后生还者 - S01E10-E11.mkv", "The.Last.of.Us.S02E05.1080p.WEB-DL-GRP.mkv": "最后生还者 - S02E05.mkv"},
			0,
		},
		{
			"别的组的规则",
			MediaHint{MediaType: models.MediaKindTV, TMDBID: 100088, Season: 2, Offsets: epoffset.Rules{"other": {Offset: -9, Cross: true}}},
			Request{},
			map[string]string{"The.Last.of.Us.S01E10-E11.1080p.WEB-DL-GRP.mkv": "最后生还者 - S01E10-E11.mkv"},
			0,
		},
		{
			"选了剧集组的追剧不跨季",
			MediaHint{MediaType: models.MediaKindTV, TMDBID: 100088, Season: 2, EpisodeGroup: tlouDVD, Offsets: epoffset.Rules{"grp": {Offset: -9, Cross: true}}},
			Request{},
			map[string]string{"The.Last.of.Us.S01E10-E11.1080p.WEB-DL-GRP.mkv": "最后生还者 - S01E10-E11.mkv"},
			-1,
		},
		{
			"手动指定了别的条目",
			MediaHint{MediaType: models.MediaKindTV, TMDBID: 100088, Season: 2, Offsets: epoffset.Rules{"grp": {Offset: -9, Cross: true}}},
			Request{MediaType: models.MediaKindTV, TMDBID: 1396},
			map[string]string{"The.Last.of.Us.S01E10-E11.1080p.WEB-DL-GRP.mkv": "绝命毒师 - S01E10-E11.mkv"},
			0,
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			e := newEnv(t)
			e.defaultLibraries()
			e.settings(SettingsInput{MinVideoMB: 1})
			e.crossTorrent()
			e.followHint(c.hint)
			req := c.req
			req.DownloaderID, req.Hash = 1, crossHash
			p, targets := previewTargets(t, e, req)
			for name, want := range c.want {
				assert.Equal(t, want, targets[name], name)
			}
			if c.notes >= 0 {
				assert.Len(t, p.Notes, c.notes, "%v", p.Notes)
			}
			if c.notes == 0 && c.name != "同一季的偏移" {
				for _, it := range p.Items {
					assert.Empty(t, it.offsetNote, "没换算的文件不写说明：%s", it.Rel)
				}
			}
		})
	}
}
