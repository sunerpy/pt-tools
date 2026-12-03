package organize

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/sunerpy/pt-tools/internal/media/epoffset"
	"github.com/sunerpy/pt-tools/models"
	"github.com/sunerpy/pt-tools/thirdpart/downloader"
)

const crossHash = "dddddddddddddddddddddddddddddddddddddddd"

// crossTorrent 是一个组接着第 1 季往下编的种子（TMDB 上第 1 季 9 集、第 2 季 3 集）：第 9 集是第 1 季的最后一集，第 10–12 集是第 2 季的
// 第 1–3 集（第 10–11 集在一个文件里，第 12 集的文件名只写了集号、没写组），第 13 集在第 2 季的总集数以后；另有一个写明 S00 的
// 特别篇与一个写成第 2 季的（这个组正常编号的）文件。
func (e *env) crossTorrent() {
	name := "The.Last.of.Us.S01E09-E13.1080p.WEB-DL-GRP"
	e.addTorrent(crossHash, name, map[string]int{
		name + "/The.Last.of.Us.S01E09.1080p.WEB-DL-GRP.mkv":     5,
		name + "/The.Last.of.Us.S01E10-E11.1080p.WEB-DL-GRP.mkv": 5,
		name + "/The.Last.of.Us.E12.1080p.mkv":                   5,
		name + "/The.Last.of.Us.S01E13.1080p.WEB-DL-GRP.mkv":     5,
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

// crossHint 是第 2 季的追剧（3 集）给 GRP 设了跨季接着编号的偏移 -9，对种子用的标题是 crossTorrent 的名字。
func crossHint() MediaHint {
	return MediaHint{MediaType: models.MediaKindTV, TMDBID: 100088, Follows: []FollowSeason{{
		Season: 2, Total: 3, Offsets: epoffset.Rules{"grp": {Offset: -9, Cross: true}}, Title: "The.Last.of.Us.S01E09-E13.1080p.WEB-DL-GRP",
	}}}
}

// 追剧给这个组设了跨季接着编号的集号偏移 -9：写的是第 1 季、按偏移算得出第 2 季的集的，整理成第 2 季的集（追剧推送时就是按这个
// 算的，台账才认得出），文件名没写组时按种子标题的组；第 1 季自己的集、在第 2 季总集数以后的、写明 S00 的特别篇照文件名；写成第 2 季的
// 是这个组正常编号的集，照文件名。
func TestOrganizeCrossSeasonOffset(t *testing.T) {
	e := newEnv(t)
	e.defaultLibraries()
	e.settings(SettingsInput{MinVideoMB: 1})
	e.crossTorrent()
	e.followHint(crossHint())

	p, targets := previewTargets(t, e, Request{DownloaderID: 1, Hash: crossHash})
	assert.Equal(t, map[string]string{
		"The.Last.of.Us.S01E09.1080p.WEB-DL-GRP.mkv":     "最后生还者 - S01E09.mkv",
		"The.Last.of.Us.S01E10-E11.1080p.WEB-DL-GRP.mkv": "最后生还者 - S02E01-E02.mkv",
		"The.Last.of.Us.E12.1080p.mkv":                   "最后生还者 - S02E03.mkv",
		"The.Last.of.Us.S01E13.1080p.WEB-DL-GRP.mkv":     "最后生还者 - S01E13.mkv",
		"The.Last.of.Us.S00E12.1080p.WEB-DL-GRP.mkv":     "最后生还者 - S01E12.mkv",
		"The.Last.of.Us.S02E05.1080p.WEB-DL-GRP.mkv":     "最后生还者 - S02E05.mkv",
	}, targets)
	assert.Empty(t, p.Notes)

	res, err := e.svc.Organize(e.ctx, Request{DownloaderID: 1, Hash: crossHash})
	require.NoError(t, err)
	assert.Equal(t, 6, res.Created)
	byEp := map[int]models.MediaTransferHistory{}
	for _, r := range e.history() {
		byEp[r.Season*100+r.Episode] = r
	}
	require.Len(t, byEp, 6)
	assert.Equal(t, "S01E10-E11 按集号偏移 -9（跨季接着编号）是 S02E01-E02", byEp[201].Message)
	assert.Equal(t, 2, byEp[201].EpisodeEnd)
	assert.Zero(t, byEp[203].EpisodeEnd, "一集的不写结束的集（和照文件名整理的一样）")
	assert.Equal(t, "S01E12 按集号偏移 -9（跨季接着编号）是 S02E03", byEp[203].Message, "文件名只写了集号、没写组：按种子标题写的第 1 季与组")
	for _, k := range []int{109, 113, 112, 205} {
		assert.Empty(t, byEp[k].Message, "照文件名的不写说明（%d）", k)
	}
	assert.True(t, exists(filepath.Join(e.tv, "最后生还者 (2023)", "Season 2", "最后生还者 - S02E01-E02.mkv")))
}

// 只在整理追剧那部剧的种子、规则勾了跨季接着编号时换算：没勾跨季的集号偏移照文件名（和以前一样）；别的组、这个组自己的规则不是偏移、
// 追剧选了剧集组、追第 1 季、手动指定了别的条目的都照文件名；不知道这一季有几集时不按总集数挡。
func TestOrganizeEpisodeOffsetScope(t *testing.T) {
	hint := func(mod func(*MediaHint)) MediaHint {
		h := crossHint()
		mod(&h)
		return h
	}
	cases := []struct {
		name string
		hint MediaHint
		req  Request
		want map[string]string
	}{
		{
			"没勾跨季的集号偏移照文件名",
			hint(func(h *MediaHint) { h.Follows[0].Offsets = epoffset.Rules{"": {Offset: -2}} }),
			Request{},
			map[string]string{"The.Last.of.Us.S02E05.1080p.WEB-DL-GRP.mkv": "最后生还者 - S02E05.mkv", "The.Last.of.Us.S01E10-E11.1080p.WEB-DL-GRP.mkv": "最后生还者 - S01E10-E11.mkv"},
		},
		{
			"没勾跨季：写的是第 1 季的照文件名",
			hint(func(h *MediaHint) { h.Follows[0].Offsets = epoffset.Rules{"grp": {Offset: -9}} }),
			Request{},
			map[string]string{"The.Last.of.Us.S01E10-E11.1080p.WEB-DL-GRP.mkv": "最后生还者 - S01E10-E11.mkv"},
		},
		{
			"这个组自己的规则不是偏移",
			hint(func(h *MediaHint) { h.Follows[0].Offsets = epoffset.Rules{"": {Offset: -9, Cross: true}, "grp": {}} }),
			Request{},
			map[string]string{"The.Last.of.Us.S01E10-E11.1080p.WEB-DL-GRP.mkv": "最后生还者 - S01E10-E11.mkv"},
		},
		{
			"别的组的规则",
			hint(func(h *MediaHint) { h.Follows[0].Offsets = epoffset.Rules{"other": {Offset: -9, Cross: true}} }),
			Request{},
			map[string]string{"The.Last.of.Us.S01E10-E11.1080p.WEB-DL-GRP.mkv": "最后生还者 - S01E10-E11.mkv"},
		},
		{
			"选了剧集组的追剧不跨季（MediaFor 不给它集号偏移）",
			hint(func(h *MediaHint) { h.EpisodeGroup, h.Follows[0].Offsets = tlouDVD, nil }),
			Request{},
			map[string]string{"The.Last.of.Us.S01E10-E11.1080p.WEB-DL-GRP.mkv": "最后生还者 - S01E10-E11.mkv"},
		},
		{
			"追第 1 季",
			hint(func(h *MediaHint) { h.Follows[0].Season = 1 }),
			Request{},
			map[string]string{"The.Last.of.Us.S01E10-E11.1080p.WEB-DL-GRP.mkv": "最后生还者 - S01E10-E11.mkv"},
		},
		{
			"手动指定了别的条目",
			crossHint(),
			Request{MediaType: models.MediaKindTV, TMDBID: 1396},
			map[string]string{"The.Last.of.Us.S01E10-E11.1080p.WEB-DL-GRP.mkv": "绝命毒师 - S01E10-E11.mkv"},
		},
		{
			"不知道这一季有几集时不按总集数挡",
			hint(func(h *MediaHint) { h.Follows[0].Total = 0 }),
			Request{},
			map[string]string{"The.Last.of.Us.S01E13.1080p.WEB-DL-GRP.mkv": "最后生还者 - S02E04.mkv"},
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
			if c.hint.Follows[0].Total != 0 && c.hint.EpisodeGroup == "" {
				for _, it := range p.Items {
					assert.Empty(t, it.offsetNote, "没换算的文件不写说明：%s", it.Rel)
				}
			}
		})
	}
}

// 规则按种子标题的制作组选（推送时按它选的），文件名里写了别的组时也是：OTHER 的规则没勾跨季，照样按 GRP 的换算。
func TestOrganizeCrossSeasonTorrentGroup(t *testing.T) {
	e := newEnv(t)
	e.defaultLibraries()
	e.settings(SettingsInput{MinVideoMB: 1})
	const h = "abababababababababababababababababababab"
	name := "The.Last.of.Us.S01E10.1080p.WEB-DL-GRP"
	e.addTorrent(h, name, map[string]int{name + "/The.Last.of.Us.S01E10.1080p.WEB-DL-OTHER.mkv": 5}, func(t *downloader.Torrent) { t.Category = "tv" })
	hint := crossHint()
	hint.Follows[0].Offsets = epoffset.Rules{"grp": {Offset: -9, Cross: true}, "other": {Offset: -9}}
	hint.Follows[0].Title = name
	e.followHint(hint)
	_, targets := previewTargets(t, e, Request{DownloaderID: 1, Hash: h})
	assert.Equal(t, map[string]string{"The.Last.of.Us.S01E10.1080p.WEB-DL-OTHER.mkv": "最后生还者 - S02E01.mkv"}, targets)
}

// 追第 3 季、这个组从第 2 季才接着编（第 3 季第 1 集写成 S02E13，偏移 -3 是第 2 季的 3 集）：写的是第 1 季、集号在 TMDB 上第 1 季的集数
// （9）以内的是第 1 季自己的集，照文件名；比它大的照偏移算。
func TestOrganizeCrossSeasonEarlierSeasons(t *testing.T) {
	e := newEnv(t)
	e.defaultLibraries()
	e.settings(SettingsInput{MinVideoMB: 1})
	const h = "eeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeee"
	name := "The.Last.of.Us.S01E05-E13.1080p.WEB-DL-GRP"
	e.addTorrent(h, name, map[string]int{
		name + "/The.Last.of.Us.S01E05.1080p.WEB-DL-GRP.mkv": 5,
		name + "/The.Last.of.Us.S01E13.1080p.WEB-DL-GRP.mkv": 5,
		name + "/The.Last.of.Us.S02E05.1080p.WEB-DL-GRP.mkv": 5,
	}, func(t *downloader.Torrent) { t.Category = "tv" })
	e.followHint(MediaHint{MediaType: models.MediaKindTV, TMDBID: 100088, Follows: []FollowSeason{{
		Season: 3, Total: 12, Offsets: epoffset.Rules{"": {Offset: -3, Cross: true}}, Title: name,
	}}})
	_, targets := previewTargets(t, e, Request{DownloaderID: 1, Hash: h})
	assert.Equal(t, map[string]string{
		"The.Last.of.Us.S01E05.1080p.WEB-DL-GRP.mkv": "最后生还者 - S01E05.mkv",
		"The.Last.of.Us.S01E13.1080p.WEB-DL-GRP.mkv": "最后生还者 - S03E10.mkv",
		"The.Last.of.Us.S02E05.1080p.WEB-DL-GRP.mkv": "最后生还者 - S03E02.mkv",
	}, targets)
}

// 追剧自己的「重新整理」、补整理带着订阅的条目与媒体库，也按追剧跨季接着编号的规则换算（和自动整理一样）；指定的库照用。
func TestOrganizeCrossSeasonExplicitRequest(t *testing.T) {
	e := newEnv(t)
	e.defaultLibraries()
	e.settings(SettingsInput{MinVideoMB: 1})
	e.crossTorrent()
	variety := filepath.Join(e.root, "media", "variety")
	require.NoError(t, os.MkdirAll(variety, 0o755))
	lib := e.library(LibraryInput{Name: "综艺", Kind: models.MediaKindTV, Path: variety})
	e.followHint(crossHint())
	p, targets := previewTargets(t, e, Request{DownloaderID: 1, Hash: crossHash, MediaType: models.MediaKindTV, TMDBID: 100088, LibraryID: lib.ID, Auto: true})
	assert.Equal(t, lib.ID, p.Library.ID)
	assert.Equal(t, "最后生还者 - S02E01-E02.mkv", targets["The.Last.of.Us.S01E10-E11.1080p.WEB-DL-GRP.mkv"])
}

// 已经整理好的文件照旧在记录的位置上：后来设了跨季接着编号的规则，再整理（补放字幕）时记录的季集也照旧，不写成换算以后的集，
// 免得记录和库里的文件名对不上。
func TestOrganizeKeepsRecordEpisodes(t *testing.T) {
	e := newEnv(t)
	e.defaultLibraries()
	e.settings(SettingsInput{MinVideoMB: 1})
	const h = "ffffffffffffffffffffffffffffffffffffffff"
	name := "The.Last.of.Us.S01E10.1080p.WEB-DL-GRP"
	e.addTorrent(h, name, map[string]int{name + "/" + name + ".mkv": 5, name + "/" + name + ".chs.srt": 0}, func(t *downloader.Torrent) { t.Category = "tv" })
	e.followHint(MediaHint{MediaType: models.MediaKindTV, TMDBID: 100088, Follows: []FollowSeason{{Season: 2, Title: name}}})
	_, err := e.svc.Organize(e.ctx, Request{DownloaderID: 1, Hash: h})
	require.NoError(t, err)
	row := e.history()[0]
	require.Equal(t, []int{1, 10}, []int{row.Season, row.Episode})
	// 库里的字幕没了：再整理时补上，记录重写
	for _, ex := range rowExtras(&row) {
		if ex.Kind == "" {
			require.NoError(t, os.Remove(ex.Target))
		}
	}
	e.followHint(crossHint())
	_, err = e.svc.Organize(e.ctx, Request{DownloaderID: 1, Hash: h})
	require.NoError(t, err)
	after := e.history()[0]
	assert.Equal(t, row.TargetPath, after.TargetPath)
	assert.Equal(t, []int{1, 10}, []int{after.Season, after.Episode}, "库里的文件还是 S01E10")
	assert.NotContains(t, after.Message, "跨季")
}

// 规则与季按追剧对种子用的标题（站点上的标题）选：下载器里的种子名和文件名都没写组、没写季时，照样按标题的 GRP 与第 1 季换算，
// 和推送时一样。
func TestOrganizeCrossSeasonFollowTitle(t *testing.T) {
	e := newEnv(t)
	e.defaultLibraries()
	e.settings(SettingsInput{MinVideoMB: 1})
	const h = "acacacacacacacacacacacacacacacacacacacac"
	name := "最后生还者.第10-11集"
	e.addTorrent(h, name, map[string]int{name + "/The.Last.of.Us.E10.1080p.mkv": 5, name + "/The.Last.of.Us.E11.1080p.mkv": 5}, func(t *downloader.Torrent) { t.Category = "tv" })
	hint := crossHint()
	hint.Follows[0].Title = "The.Last.of.Us.S01E10-E11.1080p.WEB-DL-GRP"
	e.followHint(hint)
	_, targets := previewTargets(t, e, Request{DownloaderID: 1, Hash: h})
	assert.Equal(t, map[string]string{"The.Last.of.Us.E10.1080p.mkv": "最后生还者 - S02E01.mkv", "The.Last.of.Us.E11.1080p.mkv": "最后生还者 - S02E02.mkv"}, targets)

	// 站点标题只写了接着编的集号（副标题写的第几季不记）：当作第 1 季跨季，和推送时一样
	const h2 = "adadadadadadadadadadadadadadadadadadadad"
	name2 := "[GRP] The Last of Us - 12 [1080p]"
	e.addTorrent(h2, name2, map[string]int{name2 + "/" + name2 + ".mkv": 5}, func(t *downloader.Torrent) { t.Category = "tv" })
	hint.Follows[0].Title = name2
	e.followHint(hint)
	p2, targets := previewTargets(t, e, Request{DownloaderID: 1, Hash: h2})
	assert.Equal(t, map[string]string{name2 + ".mkv": "最后生还者 - S02E03.mkv"}, targets)
	require.Len(t, p2.Items, 1)
	assert.Equal(t, "S01E12 按集号偏移 -9（跨季接着编号）是 S02E03", p2.Items[0].offsetNote, "没写季的写成第 1 季")

	// 下载器里的种子名写了季、追剧对的站点标题没写：按站点标题（推送时就是按它算成第 3 集的）
	const h3 = "afafafafafafafafafafafafafafafafafafafaf"
	name3 := "[GRP] The Last of Us S2 - 12 [1080p]"
	e.addTorrent(h3, name3, map[string]int{name3 + "/[GRP] The Last of Us - 12 [1080p].mkv": 5}, func(t *downloader.Torrent) { t.Category = "tv" })
	_, targets = previewTargets(t, e, Request{DownloaderID: 1, Hash: h3})
	assert.Equal(t, map[string]string{"[GRP] The Last of Us - 12 [1080p].mkv": "最后生还者 - S02E03.mkv"}, targets)

	// 追剧没记对种子用的标题：按下载器里的种子名（写着 GRP 与第 1 季），没写组的文件照样换算
	e.crossTorrent()
	hint = crossHint()
	hint.Follows[0].Title = ""
	e.followHint(hint)
	_, targets = previewTargets(t, e, Request{DownloaderID: 1, Hash: crossHash})
	assert.Equal(t, "最后生还者 - S02E03.mkv", targets["The.Last.of.Us.E12.1080p.mkv"])
}

// 接着编号的合集跨了两季（第 10–12 集是第 2 季，第 13–15 集是第 3 季），两季的追剧都有这个种子：从后面的季往前试，各自换进各自的季；
// 只按其中一季的规则时另一季的集会留在第 1 季。
func TestOrganizeCrossSeasonSeveralFollows(t *testing.T) {
	e := newEnv(t)
	e.defaultLibraries()
	e.settings(SettingsInput{MinVideoMB: 1})
	const h = "aeaeaeaeaeaeaeaeaeaeaeaeaeaeaeaeaeaeaeae"
	name := "The.Last.of.Us.S01E10-E15.1080p.WEB-DL-GRP"
	files := map[string]int{}
	for n := 10; n <= 15; n++ {
		files[fmt.Sprintf("%s/The.Last.of.Us.S01E%02d.1080p.WEB-DL-GRP.mkv", name, n)] = 5
	}
	e.addTorrent(h, name, files, func(t *downloader.Torrent) { t.Category = "tv" })
	e.followHint(MediaHint{MediaType: models.MediaKindTV, TMDBID: 100088, Follows: []FollowSeason{
		{Season: 3, Total: 3, Offsets: epoffset.Rules{"grp": {Offset: -12, Cross: true}}, Title: name},
		{Season: 2, Total: 3, Offsets: epoffset.Rules{"grp": {Offset: -9, Cross: true}}, Title: name},
	}})
	_, targets := previewTargets(t, e, Request{DownloaderID: 1, Hash: h})
	assert.Equal(t, map[string]string{
		"The.Last.of.Us.S01E10.1080p.WEB-DL-GRP.mkv": "最后生还者 - S02E01.mkv",
		"The.Last.of.Us.S01E11.1080p.WEB-DL-GRP.mkv": "最后生还者 - S02E02.mkv",
		"The.Last.of.Us.S01E12.1080p.WEB-DL-GRP.mkv": "最后生还者 - S02E03.mkv",
		"The.Last.of.Us.S01E13.1080p.WEB-DL-GRP.mkv": "最后生还者 - S03E01.mkv",
		"The.Last.of.Us.S01E14.1080p.WEB-DL-GRP.mkv": "最后生还者 - S03E02.mkv",
		"The.Last.of.Us.S01E15.1080p.WEB-DL-GRP.mkv": "最后生还者 - S03E03.mkv",
	}, targets)
}

// 只有一个视频、追剧推送时按标题算集的种子：照追剧记下的集整理（标题与文件名的编号方式不同也和台账一致）。按文件认的（整季包只下
// 缺的集、认领）、记的集数和文件不一样（没下完）、追剧没有跨季的规则时照文件名。
func TestOrganizeCrossSeasonSingleVideo(t *testing.T) {
	cases := []struct {
		name, title, subtitle string
		files                 map[string]int
		torrent               string
		rec                   [2]int
		planned               bool
		rules                 epoffset.Rules
		total                 int
		want                  map[string]string
		// note 是那个文件的换算说明（"-" 是不该有说明）；为空时不查
		note string
	}{
		{
			name: "标题只写了接着编的集号、文件名写了这一季", title: "[GRP] The Last of Us - 12 [1080p]", torrent: "[GRP] The Last of Us S2 - 12 [1080p].mkv",
			files: map[string]int{"[GRP] The Last of Us S2 - 12 [1080p].mkv": 5}, rec: [2]int{3, 3},
			want: map[string]string{"[GRP] The Last of Us S2 - 12 [1080p].mkv": "最后生还者 - S02E03.mkv"},
			note: "S02E12 按追剧推送时对的标题（跨季接着编号）算是 S02E03",
		},
		{
			// 推送时偏移是 -9（记的第 3 集），整理以前改成了 -10：按现在的规则对标题重算，是第 2 集
			name: "推送以后改了规则：按现在的规则", title: "[GRP] The Last of Us - 12 [1080p]", torrent: "[GRP] The Last of Us S2 - 12 [1080p].mkv",
			files: map[string]int{"[GRP] The Last of Us S2 - 12 [1080p].mkv": 5}, rec: [2]int{3, 3}, rules: epoffset.Rules{"grp": {Offset: -10, Cross: true}},
			want: map[string]string{"[GRP] The Last of Us S2 - 12 [1080p].mkv": "最后生还者 - S02E02.mkv"},
		},
		{
			// 标题没写集号，集号在副标题里，副标题写的季不算（和追剧对种子时一样）：当作第 1 季第 10 集，跨季是第 1 集
			name: "集号在副标题里", title: "[GRP] The Last of Us [1080p]", subtitle: "最后生还者 第二季 第10集",
			torrent: "The.Last.of.Us.S02E10.1080p.WEB-DL-GRP.mkv", files: map[string]int{"The.Last.of.Us.S02E10.1080p.WEB-DL-GRP.mkv": 5}, rec: [2]int{1, 1},
			want: map[string]string{"The.Last.of.Us.S02E10.1080p.WEB-DL-GRP.mkv": "最后生还者 - S02E01.mkv"},
			note: "S02E10 按追剧推送时对的标题（跨季接着编号）算是 S02E01",
		},
		{
			// 标题自己写了这一季：按 TMDB 的集号（文件名只写了集号，照文件名会进第 1 季）
			name: "标题写了季、副标题也写了", title: "The.Last.of.Us.S02E02.1080p.WEB-DL-GRP", subtitle: "最后生还者 第二季",
			torrent: "The.Last.of.Us.E02.1080p.WEB-DL-GRP.mkv", files: map[string]int{"The.Last.of.Us.E02.1080p.WEB-DL-GRP.mkv": 5}, rec: [2]int{2, 2},
			want: map[string]string{"The.Last.of.Us.E02.1080p.WEB-DL-GRP.mkv": "最后生还者 - S02E02.mkv"},
			note: "S01E02 按追剧推送时对的标题（跨季接着编号）算是 S02E02",
		},
		{
			// 标题写明 S00（特别篇）：追剧不会按跨季收它，记的是以前没有跨季规则时的第 10 集；不按标题重算，照文件名
			name: "标题写明 S00", title: "[GRP] The Last of Us S00E10 [1080p]", subtitle: "最后生还者 第二季",
			torrent: "[GRP] The Last of Us S2 - 10 [1080p].mkv", files: map[string]int{"[GRP] The Last of Us S2 - 10 [1080p].mkv": 5}, rec: [2]int{10, 10},
			want: map[string]string{"[GRP] The Last of Us S2 - 10 [1080p].mkv": "最后生还者 - S02E10.mkv"},
			note: "-",
		},
		{
			name: "推送以后改了规则、文件名也只写了集号", title: "[GRP] The Last of Us - 12 [1080p]", torrent: "[GRP] The Last of Us - 12 [1080p].mkv",
			files: map[string]int{"[GRP] The Last of Us - 12 [1080p].mkv": 5}, rec: [2]int{3, 3}, rules: epoffset.Rules{"grp": {Offset: -10, Cross: true}},
			want: map[string]string{"[GRP] The Last of Us - 12 [1080p].mkv": "最后生还者 - S02E02.mkv"},
			note: "S01E12 按集号偏移 -10（跨季接着编号）是 S02E02",
		},
		{
			name: "标题写这一季、文件名接着编号", title: "The.Last.of.Us.S02E01.1080p.WEB-DL-GRP", torrent: "The.Last.of.Us.S01E10.1080p.WEB-DL-GRP.mkv",
			files: map[string]int{"The.Last.of.Us.S01E10.1080p.WEB-DL-GRP.mkv": 5}, rec: [2]int{1, 1},
			want: map[string]string{"The.Last.of.Us.S01E10.1080p.WEB-DL-GRP.mkv": "最后生还者 - S02E01.mkv"},
			note: "S01E10 按集号偏移 -9（跨季接着编号）是 S02E01",
		},
		{
			name: "文件名就是记的集", title: "The.Last.of.Us.S02E03.1080p.WEB-DL-GRP", torrent: "The.Last.of.Us.S02E03.1080p.WEB-DL-GRP.mkv",
			files: map[string]int{"The.Last.of.Us.S02E03.1080p.WEB-DL-GRP.mkv": 5}, rec: [2]int{3, 3},
			want: map[string]string{"The.Last.of.Us.S02E03.1080p.WEB-DL-GRP.mkv": "最后生还者 - S02E03.mkv"},
			note: "-",
		},
		{
			name: "标题接着编号、文件名写这一季", title: "The.Last.of.Us.S01E21.1080p.WEB-DL-GRP", torrent: "The.Last.of.Us.S02E12.1080p.WEB-DL-GRP.mkv",
			files: map[string]int{"The.Last.of.Us.S02E12.1080p.WEB-DL-GRP.mkv": 5}, rec: [2]int{12, 12}, total: 24,
			want: map[string]string{"The.Last.of.Us.S02E12.1080p.WEB-DL-GRP.mkv": "最后生还者 - S02E12.mkv"},
		},
		{
			name: "标题写了这一季、文件名没写季", title: "[GRP] The Last of Us S2 - 03 [1080p]", torrent: "[GRP] The Last of Us - 03 [1080p].mkv",
			files: map[string]int{"[GRP] The Last of Us - 03 [1080p].mkv": 5}, rec: [2]int{3, 3},
			want: map[string]string{"[GRP] The Last of Us - 03 [1080p].mkv": "最后生还者 - S02E03.mkv"},
		},
		{
			name: "带样片：样片不整理，正片照记的集", title: "[GRP] The Last of Us - 12 [1080p]", torrent: "[GRP] The Last of Us S2 - 12 [1080p]",
			files: map[string]int{
				"[GRP] The Last of Us S2 - 12 [1080p]/[GRP] The Last of Us S2 - 12 [1080p].mkv":               5,
				"[GRP] The Last of Us S2 - 12 [1080p]/Sample/[GRP] The Last of Us S2 - 12 [1080p].sample.mkv": 1,
			},
			rec:  [2]int{3, 3},
			want: map[string]string{"[GRP] The Last of Us S2 - 12 [1080p].mkv": "最后生还者 - S02E03.mkv"},
		},
		{
			name: "文件名里没有集号：照记的", title: "The.Last.of.Us.S01E11.1080p.WEB-DL-GRP", torrent: "The.Last.of.Us.S01E11.1080p.WEB-DL-GRP",
			files: map[string]int{"The.Last.of.Us.S01E11.1080p.WEB-DL-GRP/tlou-1080p.mkv": 5}, rec: [2]int{2, 2},
			want: map[string]string{"tlou-1080p.mkv": "最后生还者 - S02E02.mkv"},
		},
		{
			name: "几集一起的单个文件", title: "The.Last.of.Us.S01E10-E11.1080p.WEB-DL-GRP", torrent: "The.Last.of.Us.S02E10-E11.1080p.WEB-DL-GRP.mkv",
			files: map[string]int{"The.Last.of.Us.S02E10-E11.1080p.WEB-DL-GRP.mkv": 5}, rec: [2]int{1, 2},
			want: map[string]string{"The.Last.of.Us.S02E10-E11.1080p.WEB-DL-GRP.mkv": "最后生还者 - S02E01-E02.mkv"},
		},
		{
			name: "两个视频：照文件名，不按记的", title: "The.Last.of.Us.S01E10.1080p.WEB-DL-GRP", torrent: "The.Last.of.Us.S01E10.1080p.WEB-DL-GRP",
			files: map[string]int{
				"The.Last.of.Us.S01E10.1080p.WEB-DL-GRP/The.Last.of.Us.S01E10.1080p.WEB-DL-GRP.mkv": 5,
				"The.Last.of.Us.S01E10.1080p.WEB-DL-GRP/The.Last.of.Us.S01E05.1080p.WEB-DL-GRP.mkv": 5,
			},
			rec: [2]int{1, 1},
			want: map[string]string{
				"The.Last.of.Us.S01E10.1080p.WEB-DL-GRP.mkv": "最后生还者 - S02E01.mkv",
				"The.Last.of.Us.S01E05.1080p.WEB-DL-GRP.mkv": "最后生还者 - S01E05.mkv",
			},
		},
		{
			name: "按文件认的（认领）照文件名", title: "[GRP] The Last of Us S2 - 12 [1080p].mkv", torrent: "[GRP] The Last of Us S2 - 12 [1080p].mkv",
			files: map[string]int{"[GRP] The Last of Us S2 - 12 [1080p].mkv": 5}, rec: [2]int{12, 12}, planned: true,
			want: map[string]string{"[GRP] The Last of Us S2 - 12 [1080p].mkv": "最后生还者 - S02E12.mkv"},
		},
		{
			// 认领时按文件认的是第 5 集（记录有 covered_episodes）：照文件名，不按种子名「- 12」重算
			name: "按文件认的、种子名和文件名不一样", title: "[GRP] The Last of Us - 12 [1080p]", torrent: "[GRP] The Last of Us - 12 [1080p]",
			files: map[string]int{"[GRP] The Last of Us - 12 [1080p]/The.Last.of.Us.S02E05.1080p.WEB-DL-GRP.mkv": 5}, rec: [2]int{5, 5}, planned: true,
			want: map[string]string{"The.Last.of.Us.S02E05.1080p.WEB-DL-GRP.mkv": "最后生还者 - S02E05.mkv"},
		},
		{
			name: "没有跨季的规则、标题写这一季：照文件名", title: "The.Last.of.Us.S02E03.1080p.WEB-DL-GRP", torrent: "The.Last.of.Us.S01E12.1080p.WEB-DL-GRP.mkv",
			files: map[string]int{"The.Last.of.Us.S01E12.1080p.WEB-DL-GRP.mkv": 5}, rec: [2]int{3, 3}, rules: epoffset.Rules{"grp": {Offset: -9}},
			want: map[string]string{"The.Last.of.Us.S01E12.1080p.WEB-DL-GRP.mkv": "最后生还者 - S01E12.mkv"},
		},
		{
			name: "没有跨季的规则照文件名", title: "[GRP] The Last of Us - 12 [1080p]", torrent: "[GRP] The Last of Us S2 - 12 [1080p].mkv",
			files: map[string]int{"[GRP] The Last of Us S2 - 12 [1080p].mkv": 5}, rec: [2]int{3, 3}, rules: epoffset.Rules{"grp": {Offset: -9}},
			want: map[string]string{"[GRP] The Last of Us S2 - 12 [1080p].mkv": "最后生还者 - S02E12.mkv"},
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			e := newEnv(t)
			e.defaultLibraries()
			e.settings(SettingsInput{MinVideoMB: 2})
			const h = "babababababababababababababababababababa"
			e.addTorrent(h, c.torrent, c.files, func(t *downloader.Torrent) { t.Category = "tv" })
			hint := crossHint()
			f := &hint.Follows[0]
			f.Title, f.Subtitle, f.Episode, f.EpisodeEnd, f.Planned = c.title, c.subtitle, c.rec[0], c.rec[1], c.planned
			if c.total > 0 {
				f.Total = c.total
			}
			if c.rules != nil {
				f.Offsets = c.rules
			}
			e.followHint(hint)
			p, targets := previewTargets(t, e, Request{DownloaderID: 1, Hash: h})
			assert.Equal(t, c.want, targets)
			if c.note != "" {
				require.Len(t, p.Items, 1)
				want := c.note
				if want == "-" {
					want = ""
				}
				assert.Equal(t, want, p.Items[0].offsetNote)
			}
		})
	}

	// 只下了一集的季包：按文件认的（只下缺的集）、记的集数和文件不一样（洗版时整个下、只下完一集）都照文件名，和全下完时一样
	for _, rec := range []struct {
		ep, end int
		planned bool
	}{{3, 3, true}, {1, 3, false}, {2, 2, true}} {
		e := newEnv(t)
		e.defaultLibraries()
		e.settings(SettingsInput{MinVideoMB: 1})
		const h = "bcbcbcbcbcbcbcbcbcbcbcbcbcbcbcbcbcbcbcbc"
		name := "The.Last.of.Us.S02E01-E03.1080p.WEB-DL-GRP"
		e.addTorrent(h, name, map[string]int{
			name + "/The.Last.of.Us.S01E10.1080p.WEB-DL-GRP.mkv": 5,
			name + "/The.Last.of.Us.S01E11.1080p.WEB-DL-GRP.mkv": 5,
			name + "/The.Last.of.Us.S01E12.1080p.WEB-DL-GRP.mkv": 5,
		}, func(t *downloader.Torrent) { t.Category = "tv" })
		e.dl.mu.Lock()
		for i := range e.dl.files[h] {
			if !strings.HasSuffix(e.dl.files[h][i].Name, "S01E12.1080p.WEB-DL-GRP.mkv") {
				e.dl.files[h][i].Progress = 0
			}
		}
		e.dl.mu.Unlock()
		hint := crossHint()
		f := &hint.Follows[0]
		f.Title, f.Episode, f.EpisodeEnd, f.Planned = name, rec.ep, rec.end, rec.planned
		e.followHint(hint)
		p, targets := previewTargets(t, e, Request{DownloaderID: 1, Hash: h})
		require.Len(t, p.Items, 1, "只下了第 3 集")
		assert.Equal(t, map[string]string{"The.Last.of.Us.S01E12.1080p.WEB-DL-GRP.mkv": "最后生还者 - S02E03.mkv"}, targets, "%+v", rec)
	}
}

// 已经按文件名的季集整理过的文件（那时还没有跨季的规则，剧集组里没有这一集）：再整理时照记录留着，剧集组的说明也照旧写。
func TestOrganizeCrossSeasonKeepsGroupNote(t *testing.T) {
	e := newEnv(t)
	e.defaultLibraries()
	e.settings(SettingsInput{MinVideoMB: 1})
	e.crossTorrent()
	title := crossHint().Follows[0].Title
	e.followHint(MediaHint{MediaType: models.MediaKindTV, TMDBID: 100088, EpisodeGroup: tlouDVD, Follows: []FollowSeason{{Season: 1, Title: title}}})
	_, err := e.svc.Organize(e.ctx, Request{DownloaderID: 1, Hash: crossHash})
	require.NoError(t, err)
	const file = "The.Last.of.Us.S01E10-E11.1080p.WEB-DL-GRP.mkv"
	const miss = "里没有第 1 组第 10–11 集，按文件名里的季集整理"

	hint := crossHint()
	hint.EpisodeGroup = tlouDVD
	hint.Follows = append(hint.Follows, FollowSeason{Season: 1, Title: title})
	e.followHint(hint)
	p, targets := previewTargets(t, e, Request{DownloaderID: 1, Hash: crossHash})
	assert.Equal(t, "最后生还者 - S01E10-E11.mkv", targets[file], "照记录留在原来的位置")
	found := false
	for _, it := range p.Items {
		if filepath.Base(it.Rel) == file {
			found = true
			assert.Equal(t, ItemDone, it.Status)
			assert.Contains(t, it.groupNote, miss)
			assert.Empty(t, it.offsetNote)
		}
	}
	require.True(t, found)
	assert.True(t, slices.ContainsFunc(p.Notes, func(n string) bool { return strings.HasPrefix(n, file+"：") && strings.Contains(n, miss) }), p.Notes)

	// 后来去掉了跨季的规则：照记录留在换算过的位置，「剧集组里没有、按文件名」的说明不写（文件没按文件名放）
	e3 := newEnv(t)
	e3.defaultLibraries()
	e3.settings(SettingsInput{MinVideoMB: 1})
	e3.crossTorrent()
	e3.followHint(hint)
	_, err = e3.svc.Organize(e3.ctx, Request{DownloaderID: 1, Hash: crossHash})
	require.NoError(t, err)
	e3.followHint(MediaHint{MediaType: models.MediaKindTV, TMDBID: 100088, EpisodeGroup: tlouDVD, Follows: []FollowSeason{{Season: 1, Title: title}}})
	p3, targets3 := previewTargets(t, e3, Request{DownloaderID: 1, Hash: crossHash})
	assert.Equal(t, "最后生还者 - S02E01-E02.mkv", targets3[file])
	assert.False(t, slices.ContainsFunc(p3.Notes, func(n string) bool { return strings.HasPrefix(n, file+"：") }), p3.Notes)

	// 记录是按别的偏移换算过的（不是文件名的季集）：照记录留着，剧集组的说明不写
	e2 := newEnv(t)
	e2.defaultLibraries()
	e2.settings(SettingsInput{MinVideoMB: 1})
	e2.crossTorrent()
	hint8 := crossHint()
	hint8.EpisodeGroup = tlouDVD
	hint8.Follows[0].Offsets = epoffset.Rules{"grp": {Offset: -8, Cross: true}}
	e2.followHint(hint8)
	_, err = e2.svc.Organize(e2.ctx, Request{DownloaderID: 1, Hash: crossHash})
	require.NoError(t, err)
	e2.followHint(hint)
	p2, targets2 := previewTargets(t, e2, Request{DownloaderID: 1, Hash: crossHash})
	assert.Equal(t, "最后生还者 - S02E02-E03.mkv", targets2[file])
	for _, it := range p2.Items {
		if filepath.Base(it.Rel) == file {
			assert.Empty(t, it.groupNote)
		}
	}
}

// 最新那条记录的追剧选了剧集组（第 1 季，DVD），第 2 季的追剧跨季接着编号：剧集组里没有的文件照样按第 2 季的规则换算，
// 「剧集组里没有」的说明去掉；剧集组换算了的不再跨季。
func TestOrganizeCrossSeasonGroupedPrimary(t *testing.T) {
	e := newEnv(t)
	e.defaultLibraries()
	e.settings(SettingsInput{MinVideoMB: 1})
	e.crossTorrent()
	hint := crossHint()
	hint.EpisodeGroup = tlouDVD
	hint.Follows = append(hint.Follows, FollowSeason{Season: 1, Title: hint.Follows[0].Title})
	e.followHint(hint)
	p, targets := previewTargets(t, e, Request{DownloaderID: 1, Hash: crossHash})
	assert.Equal(t, "最后生还者 - S02E01-E02.mkv", targets["The.Last.of.Us.S01E10-E11.1080p.WEB-DL-GRP.mkv"])
	assert.Equal(t, "最后生还者 - S02E03.mkv", targets["The.Last.of.Us.E12.1080p.mkv"])
	for _, it := range p.Items {
		if filepath.Base(it.Rel) == "The.Last.of.Us.S01E10-E11.1080p.WEB-DL-GRP.mkv" {
			assert.Empty(t, it.groupNote)
			assert.Equal(t, "S01E10-E11 按集号偏移 -9（跨季接着编号）是 S02E01-E02", it.offsetNote)
		}
	}
	for _, n := range p.Notes {
		assert.NotContains(t, n, "S01E10-E11.1080p.WEB-DL-GRP.mkv：", "换算了的文件不留「剧集组里没有」的说明")
	}

	// 剧集组换算了的（DVD 第 1 组第 2 集是第 1 季第 2 集）不再按别的追剧跨季：第 2 季的偏移是 -1 时也照剧集组
	const h = "bdbdbdbdbdbdbdbdbdbdbdbdbdbdbdbdbdbdbdbd"
	name := "The.Last.of.Us.S01E02.1080p.WEB-DL-GRP"
	e.addTorrent(h, name, map[string]int{name + "/" + name + ".mkv": 5}, func(t *downloader.Torrent) { t.Category = "tv" })
	hint.Follows[0].Offsets, hint.Follows[0].Title = epoffset.Rules{"grp": {Offset: -1, Cross: true}}, name
	e.followHint(hint)
	_, targets = previewTargets(t, e, Request{DownloaderID: 1, Hash: h})
	assert.Equal(t, map[string]string{name + ".mkv": "最后生还者 - S01E02 - 感染.mkv"}, targets)
}
