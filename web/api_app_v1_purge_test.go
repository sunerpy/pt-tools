package web

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/sunerpy/pt-tools/internal/media/hardlink"
	"github.com/sunerpy/pt-tools/internal/media/organize"
	"github.com/sunerpy/pt-tools/internal/media/subscribe"
)

// 查找结果给 App 的样子：只给文件名与根目录的名字；不在下载器里的关联种子不列，读不到文件列表的种子单列；
// 看不到的链接按文件计数；没有整理入库服务时库名留空。
func TestAppPurgeScanView(t *testing.T) {
	v := &subscribe.TorrentPurgeScan{
		ItemLinkScan: subscribe.ItemLinkScan{
			LinkScanView: organize.LinkScanView{
				ID: "s1", Status: organize.LinkDone, Scanned: 12, ExtraBytes: 4096, Error: "读不到 /data/dl/x 下的目录",
				Targets: []hardlink.Target{
					{
						Key: "1:2", Size: 4096,
						Extra: []hardlink.Link{
							{Path: "/data/dl/backup/e01.mkv", Root: "/data/dl"},
							{Path: "/data/media/copy/e01.mkv", Root: "/data/media"},
							{Path: "/data/dl/copies/e01.mkv", Root: "/data/dl"},
							{Path: "/data/dl/Pack/e01.mkv", Root: "/data/dl"},
						},
						Missing: intPtr(2),
					},
					{Key: "1:3", Size: 2048, Missing: intPtr(0)},
					{Key: "1:4", Size: 1024},
				},
				Unknown:     []organize.LinkedTorrent{{DownloaderID: 2, Downloader: "tr", Hash: "u1", Name: "Other", Paths: []string{"/data/dl/Other/e.mkv"}, Reason: "读不到文件列表"}},
				Partial:     []organize.LinkedTorrent{{DownloaderID: 1, Downloader: "qb", Hash: "p1", Name: "Pack", Paths: []string{"/data/dl/Pack/e01.mkv"}, Other: 9, OtherBytes: 9 << 30}},
				Unreachable: []string{"读不到下载器「tr」的种子：Get \"http://tr.home.lan:9091/rpc\": dial tcp 10.0.0.5:9091: connect: connection refused"},
				Notes:       []string{"查找的目录里有同一块盘的重复挂载（/data/media/tv）"},
				Kept:        []organize.KeptLink{{Path: "/data/media/tv/Show/S01E01.mkv", Root: "/data/media/tv", RecordID: 3, Label: "《Show》S01E01"}},
			},
			LinkedTorrents: []subscribe.LinkedView{
				{LinkedTorrent: organize.LinkedTorrent{DownloaderID: 1, Downloader: "qb", Hash: "x9", Name: "e01.mkv", Paths: []string{"/data/dl/copies/e01.mkv"}}, Present: true, Why: "做种不到 /data/dl 的规定"},
				{LinkedTorrent: organize.LinkedTorrent{DownloaderID: 1, Downloader: "qb", Hash: "gone"}, Present: false},
			},
			KeepData: []subscribe.KeepDataNote{{DownloaderID: 1, Hash: "h1", Reason: "数据还有种子「Pack」在用"}},
		},
		Torrent: subscribe.LinkedView{
			LinkedTorrent: organize.LinkedTorrent{DownloaderID: 1, Downloader: "qb", Hash: "h1", Name: "Show.S01E01", Paths: []string{"D:\\dl\\Show.S01E01\\e.mkv"}}, Present: true, Deletable: true,
		},
		Records: []subscribe.TorrentPurgeRecord{
			{ID: 7, TargetPath: "/data/media/tv/Show/S01E01.mkv", LibraryID: 3, Mode: "hardlink", Size: 4096, Season: 1, Episode: 1, Deletable: true},
			{ID: 8, TargetPath: "/data/media/tv/Show/S01E02.mkv", LibraryID: 3, Mode: "move", Size: 1024, Season: 1, Episode: 2, Note: "移动整理的文件是唯一的一份，不在这里删"},
		},
		Subscriptions: []subscribe.TorrentPurgeSubscription{{ID: 5, Title: "Show 第 1 季", Status: "active"}},
	}
	got := (&Server{}).appPurgeScanView(context.Background(), v)
	assert.Equal(t, AppPurgeScan{
		ID: "s1", Status: organize.LinkDone, Scanned: 12, Error: "读不到 x 下的目录",
		Torrent: AppPurgeTorrent{DownloaderID: 1, Downloader: "qb", Hash: "h1", Name: "Show.S01E01", Present: true, Deletable: true, Files: []string{"e.mkv"}, KeepData: "数据还有种子「Pack」在用"},
		Related: []AppPurgeTorrent{{DownloaderID: 1, Downloader: "qb", Hash: "x9", Name: "e01.mkv", Present: true, Why: "做种不到 dl 的规定", Files: []string{"e01.mkv"}}},
		Partial: []AppPurgeTorrent{{DownloaderID: 1, Downloader: "qb", Hash: "p1", Name: "Pack", Present: true, Files: []string{"e01.mkv"}, Other: 9, OtherBytes: 9 << 30}},
		Unknown: []AppPurgeTorrent{{DownloaderID: 2, Downloader: "tr", Hash: "u1", Name: "Other", Present: true, Why: "读不到文件列表", Files: []string{"e.mkv"}}},
		Files: []AppPurgeFile{
			{ID: 7, Name: "S01E01.mkv", Mode: "hardlink", Size: 4096, Season: 1, Episode: 1, Deletable: true},
			{ID: 8, Name: "S01E02.mkv", Mode: "move", Size: 1024, Season: 1, Episode: 2, Note: "移动整理的文件是唯一的一份，不在这里删"},
		},
		Unreachable: []string{"读不到下载器「tr」的种子：Get \"<地址>\": dial tcp <地址>: connect: connection refused"},
		Notes:       []string{"查找的目录里有同一块盘的重复挂载（tv）"},
		Extras: []AppPurgeExtra{
			{Name: "e01.mkv", Root: "dl", Size: 4096, UsedBy: []AppPurgeKey{}},
			{Name: "e01.mkv", Root: "media", Size: 4096, UsedBy: []AppPurgeKey{}},
			{Name: "e01.mkv", Root: "dl", Size: 4096, UsedBy: []AppPurgeKey{{DownloaderID: 1, Hash: "x9"}}},
			{Name: "e01.mkv", Root: "dl", Size: 4096, UsedBy: []AppPurgeKey{{DownloaderID: 1, Hash: "p1"}}},
		},
		Kept:       []AppPurgeKept{{Name: "S01E01.mkv", Root: "tv", Label: "《Show》S01E01"}},
		ExtraBytes: 4096, Unseen: 2, UnseenFiles: 1,
		Subscriptions: []AppPurgeSubscription{{ID: 5, Title: "Show 第 1 季", Status: "active"}},
	}, got)
	raw, err := json.Marshal(got)
	require.NoError(t, err)
	assertNoSecrets(t, raw)
	assert.NotContains(t, string(raw), "/data")
}

// 删除结果给 App 的样子：库里的文件只给文件名、消息里的路径换成文件名；其他位置的链接带根目录的名字（查找结果里没有时用上一级目录）；
// 没腾出空间的文件按名字列出（没有名字时用文件编号）；审计结果分全失败、部分失败与成功。
func TestAppPurgeResultView(t *testing.T) {
	res := &subscribe.DeleteResult{
		Steps: []subscribe.DeleteStep{
			{Kind: subscribe.DeleteStepSubscription, Target: "Show 第 1 季", OK: true, Message: "暂停了"},
			{Kind: subscribe.DeleteStepTorrent, Target: "Show.S01E01", OK: true, Message: "连数据删了"},
			{Kind: subscribe.DeleteStepFile, Target: "/data/media/tv/Show/S01E01.mkv", OK: true, Message: "删了"},
		},
		Links: &organize.LinkPurge{
			Steps: []organize.LinkStep{
				{Path: "/data/dl/backup/e01.mkv", OK: true, Message: "删了"},
				{Path: "/data/other/keep/e01.mkv", Message: "删除 /data/other/keep/e01.mkv 失败：permission denied"},
				{Path: "/data/dl/Pack/e01.mkv", Skipped: true, Message: "种子「Pack」还在用它，没有删"},
			},
			Left: []organize.TargetLeft{
				{Key: "1:2", Remaining: []string{}, Missing: intPtr(1)},
				{Key: "1:3", Remaining: []string{"/data/dl/x/e02.mkv"}},
				{Key: "1:4", Remaining: []string{}, Missing: intPtr(0)},
				{Key: "1:5", Remaining: []string{}},
			},
			FreedBytes: 1024, Incomplete: true,
		},
	}
	out, outcome := appPurgeResultView(res, map[string]string{"1:2": "S01E01.mkv"}, map[string]string{"/data/dl/backup/e01.mkv": "dl"}, newAppScrubber())
	assert.Equal(t, "error:partial", outcome)
	assert.Equal(t, AppPurgeResult{
		Steps: []AppPurgeStep{
			{Kind: subscribe.DeleteStepSubscription, Target: "Show 第 1 季", OK: true, Message: "暂停了"},
			{Kind: subscribe.DeleteStepTorrent, Target: "Show.S01E01", OK: true, Message: "连数据删了"},
			{Kind: subscribe.DeleteStepFile, Target: "S01E01.mkv", OK: true, Message: "删了"},
		},
		ExtraSteps: []AppPurgeExtraStep{
			{Name: "e01.mkv", Root: "dl", OK: true, Message: "删了"},
			{Name: "e01.mkv", Root: "keep", Message: "删除 e01.mkv 失败：permission denied"},
			{Name: "e01.mkv", Root: "Pack", Skipped: true, Message: "种子「Pack」还在用它，没有删"},
		},
		FreedBytes: 1024, Incomplete: true,
		Left: []AppPurgeLeft{{Name: "S01E01.mkv", Missing: intPtr(1)}, {Name: "1:3", Remaining: 1}},
	}, out)
	raw, err := json.Marshal(out)
	require.NoError(t, err)
	assertNoSecrets(t, raw)
	assert.NotContains(t, string(raw), "/data")

	fail := &subscribe.DeleteResult{Steps: []subscribe.DeleteStep{{Kind: subscribe.DeleteStepTorrent, Target: "Show.S01E01", Message: "受保护，没有删"}}, Failed: 1}
	out, outcome = appPurgeResultView(fail, nil, nil, newAppScrubber())
	assert.Equal(t, "error:all_failed", outcome)
	assert.Equal(t, 1, out.Failed)
	assert.Empty(t, out.ExtraSteps)
	assert.Empty(t, out.Left)

	_, outcome = appPurgeResultView(&subscribe.DeleteResult{Steps: []subscribe.DeleteStep{{Kind: subscribe.DeleteStepTorrent, OK: true}}}, nil, nil, newAppScrubber())
	assert.Empty(t, outcome)
	_, outcome = appPurgeResultView(&subscribe.DeleteResult{Links: &organize.LinkPurge{Steps: []organize.LinkStep{{Path: "C:\\dl\\a\\e.mkv"}}}}, nil, nil, newAppScrubber())
	assert.Equal(t, "error:all_failed", outcome)
	// 有意不删的链接不算没做成，也不算做了的
	held := organize.LinkStep{Path: "/data/dl/Pack/e01.mkv", Skipped: true, Message: "种子「Pack」还在用它，没有删"}
	_, outcome = appPurgeResultView(&subscribe.DeleteResult{
		Steps: []subscribe.DeleteStep{{Kind: subscribe.DeleteStepTorrent, OK: true}}, Links: &organize.LinkPurge{Steps: []organize.LinkStep{held}},
	}, nil, nil, newAppScrubber())
	assert.Empty(t, outcome)
	_, outcome = appPurgeResultView(&subscribe.DeleteResult{
		Steps: []subscribe.DeleteStep{{Kind: subscribe.DeleteStepTorrent, Message: "受保护，没有删"}}, Failed: 1,
		Links: &organize.LinkPurge{Steps: []organize.LinkStep{held}},
	}, nil, nil, newAppScrubber())
	assert.Equal(t, "error:all_failed", outcome)
}

// 文件给人看的名字：库里的文件名，没有时用记着的第一个路径的文件名，都没有时用文件编号；路径按 / 与 \ 都能取文件名。
func TestAppPurgeNames(t *testing.T) {
	assert.Equal(t, "S01E01.mkv", targetName(hardlink.Target{Key: "1:2", Sources: []hardlink.Source{
		{Kind: hardlink.SourceTorrent, Path: "/data/dl/h1/e.mkv"}, {Kind: hardlink.SourceRecord, Path: "/data/media/S01E01.mkv"},
	}}))
	assert.Equal(t, "e.mkv", targetName(hardlink.Target{Key: "1:2", Sources: []hardlink.Source{{Kind: hardlink.SourceTorrent, Path: "/data/dl/h1/e.mkv"}}, Known: []string{"/data/dl/h1/e.mkv"}}))
	assert.Equal(t, "1:2", targetName(hardlink.Target{Key: "1:2"}))
	assert.Empty(t, baseOf(""))
	assert.Equal(t, "e.mkv", baseOf(`D:\dl\h1\e.mkv`))
}

// 去路径：先去地址（URL 不会被拆开漏出主机名），已知的完整路径（带空格、括号）整段换成文件名，剩下的绝对路径与 Windows 路径也换。
func TestAppScrubber(t *testing.T) {
	sc := newAppScrubber("/mnt/user/media/TV Shows/Show (2008)/Season 01/Show - S01E01.mkv", "/", "")
	assert.Equal(t, "删除 Show - S01E01.mkv 失败：permission denied",
		sc.scrub("删除 /mnt/user/media/TV Shows/Show (2008)/Season 01/Show - S01E01.mkv 失败：permission denied"))
	assert.Equal(t, `连不上下载器：Get "<地址>": dial tcp <地址>: connect: connection refused`,
		sc.scrub(`连不上下载器：Get "http://admin@qb.home.lan:8080/api/v2/torrents/info": dial tcp 10.0.0.5:8080: connect: connection refused`))
	assert.Equal(t, "remove S01E01.mkv: Access is denied.", sc.scrub(`remove D:\Media\TV\Show\S01E01.mkv: Access is denied.`))
	assert.Equal(t, "读不到 e.mkv", appBaseNames("读不到 /data/dl/x/e.mkv"))
	assert.Equal(t, "读不到 x 下的目录；dl 也读不到", newAppScrubber("/data/dl").scrub("读不到 /data/dl/x 下的目录；/data/dl 也读不到"), "已知的根目录是更长路径的开头时不先换")
	assert.Equal(t, "重复挂载（media、watch）", appBaseNames("重复挂载（/media、/data/watch）"), "用「、」连着的几个路径分开换")
	assert.Empty(t, sc.scrub(""))
}

// 可选的组号和同位置标记仅用于联动确认，不给 App 完整路径。
// 同一目标下两个额外链接留一个时大小只算一次，独立目标全部保留则不计入待删大小。
func TestAppPurgeRetentionProjection(t *testing.T) {
	const dir = "/test/private volume"
	const inLib = dir + "/library/movie.mkv"
	const parked = dir + "/disabled/e01.mkv"
	const other = dir + "/old/e02.mkv"
	const used = dir + "/cross/e01.mkv"
	mk := func(path string) hardlink.Link { return hardlink.Link{Path: path, Root: dir + "/local"} }
	t1 := subscribe.LinkedView{LinkedTorrent: organize.LinkedTorrent{DownloaderID: 1, Hash: "a", Name: "主任务"}, Present: true, Deletable: true}
	t2 := subscribe.LinkedView{LinkedTorrent: organize.LinkedTorrent{DownloaderID: 2, Hash: "b", Name: "辅种", Paths: []string{used, inLib}}, Present: true}
	v := &subscribe.TorrentPurgeScan{
		Torrent: t1,
		ItemLinkScan: subscribe.ItemLinkScan{
			LinkScanView: organize.LinkScanView{
				Status:     organize.LinkDone,
				ExtraBytes: 8192,
				Targets: []hardlink.Target{
					{Key: "one", Size: 4096, Extra: []hardlink.Link{mk(parked), mk(used)}, Sources: []hardlink.Source{{Kind: hardlink.SourceRecord, Path: inLib, RecordID: 7}}},
					{Key: "two", Size: 4096, Extra: []hardlink.Link{mk(other)}},
				},
				RetainedPaths: []organize.RetainedPath{{Path: parked, Reason: "在停用的下载器里 " + parked}, {Path: other, Reason: "任务已变化"}},
			},
			LinkedTorrents:  []subscribe.LinkedView{t2},
			LibraryPaths:    map[string]bool{inLib: true},
			UsesLibraryPath: map[string]bool{organize.TorrentUseKey(2, "b"): true},
			SharedData:      [][]subscribe.TorrentKey{{{DownloaderID: 1, Hash: "a"}, {DownloaderID: 2, Hash: "b"}}},
		},
		Records: []subscribe.TorrentPurgeRecord{{ID: 7, TargetPath: inLib, Deletable: true}},
	}
	project := func() AppPurgeScan {
		got := (&Server{}).appPurgeScanView(t.Context(), v)
		raw, err := json.Marshal(got)
		require.NoError(t, err)
		assertNoSecrets(t, raw)
		assert.NotContains(t, string(raw), "/test/")
		assert.NotContains(t, string(raw), "private volume")
		return got
	}
	got := project()
	assert.Equal(t, int64(4096), got.ExtraBytes)
	assert.Equal(t, []AppPurgeExtra{{Name: "e01.mkv", Root: "local", Size: 4096, UsedBy: []AppPurgeKey{{DownloaderID: 2, Hash: "b"}}}}, got.Extras)
	assert.Empty(t, got.Kept, "停用目录不能伪装成其他入库记录")
	assert.Contains(t, strings.Join(got.Notes, " "), "停用")
	assert.Contains(t, strings.Join(got.Notes, " "), "e02.mkv")
	var fields struct {
		Torrent struct {
			Group int `json:"data_group"`
		} `json:"torrent"`
		Related []struct {
			Group     int  `json:"data_group"`
			InLibrary bool `json:"uses_library_path"`
		} `json:"related"`
	}
	raw, err := json.Marshal(got)
	require.NoError(t, err)
	require.NoError(t, json.Unmarshal(raw, &fields))
	require.Len(t, fields.Related, 1)
	assert.Positive(t, fields.Torrent.Group)
	assert.Equal(t, fields.Torrent.Group, fields.Related[0].Group)
	assert.True(t, fields.Related[0].InLibrary)
	assert.Empty(t, got.Unreachable, "勾选保护任务可以解决时不能直接封锁")
	v.KeepData = []subscribe.KeepDataNote{{DownloaderID: 1, Hash: "a", Reason: "种子另有数据必须保留"}}
	got = project()
	assert.NotEmpty(t, got.Related[0].KeepData)
	assert.Zero(t, got.ExtraBytes)
	assert.Empty(t, got.Extras)
	assert.NotEmpty(t, got.Unreachable, "保留数据与删除库文件同一位置时，在预览中阻止")
	v.KeepData = nil
	v.RetainedPaths = append(v.RetainedPaths, organize.RetainedPath{Path: inLib, Reason: "停用下载器中的文件"})
	got = project()
	assert.NotEmpty(t, got.Unreachable)
}

func TestAppPurgePreviewRelatedFiles(t *testing.T) {
	v := &subscribe.TorrentPurgeScan{Records: []subscribe.TorrentPurgeRecord{
		{ID: 1, TargetPath: "/private/home/Show/E01.mkv", Deletable: true, RelatedFiles: []organize.RelatedFile{
			{Kind: "subtitle", Path: "/private/other folder/Show/E01.zh.srt", State: organize.FileOurs},
			{Kind: "meta", Path: "/private/other folder/Show/poster.jpg", State: organize.FileOurs, Conditional: true},
			{Kind: "meta", Path: "/private/other folder/Show/changed.jpg", State: organize.FileChanged},
			{Kind: "subtitle", Path: "/private/other folder/Show/absent.srt", State: organize.FileMissing},
			{Kind: "disc", Path: "C:\\Private Folder\\disc\\00002.m2ts", State: organize.FileUnknown},
		}},
		{ID: 2, TargetPath: "/private/home/Show/E02.mkv", Deletable: true, RelatedFiles: []organize.RelatedFile{
			{Kind: "meta", Path: "/private/other folder/Show/poster.jpg", State: organize.FileOurs, Conditional: true},
		}},
		{ID: 3, TargetPath: "/private/home/Show/E03.mkv", Deletable: false, RelatedFiles: []organize.RelatedFile{
			{Kind: "subtitle", Path: "/private/E03.zh.srt", State: organize.FileOurs},
		}},
	}}
	v.Notes = []string{"复查 /private/other folder/Show/changed.jpg"}
	got := (&Server{}).appPurgeScanView(context.Background(), v)
	body, err := json.Marshal(got)
	require.NoError(t, err)
	assertNoSecrets(t, body)
	for _, b := range []string{"private", "other folder", "Private Folder", "E03.zh.srt"} {
		assert.NotContains(t, string(body), b)
	}
	assert.Contains(t, got.Notes, "随库记录删除 E01.zh.srt")
	assert.Contains(t, got.Notes, "目录中没有视频时才删除 poster.jpg")
	assert.Contains(t, got.Notes, "文件已更换，保留 changed.jpg")
	assert.Contains(t, got.Notes, "文件已不存在 absent.srt")
	assert.Contains(t, got.Notes, "无法核实，保留 00002.m2ts")
	assert.Contains(t, got.Notes, "复查 changed.jpg")
	assert.Equal(t, 1, strings.Count(strings.Join(got.Notes, " "), "poster.jpg"))
}
