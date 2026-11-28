package web

import (
	"context"
	"encoding/json"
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
						Extra:   []hardlink.Link{{Path: "/data/dl/backup/e01.mkv", Root: "/data/dl"}, {Path: "/data/media/copy/e01.mkv", Root: "/data/media"}},
						Missing: intPtr(2),
					},
					{Key: "1:3", Size: 2048, Missing: intPtr(0)},
					{Key: "1:4", Size: 1024},
				},
				Unknown: []organize.LinkedTorrent{{DownloaderID: 2, Downloader: "tr", Hash: "u1", Name: "Other", Paths: []string{"/data/dl/Other/e.mkv"}}},
				Kept:    []organize.KeptLink{{Path: "/data/media/tv/Show/S01E01.mkv", Root: "/data/media/tv", RecordID: 3, Label: "《Show》S01E01"}},
			},
			LinkedTorrents: []subscribe.LinkedView{
				{LinkedTorrent: organize.LinkedTorrent{DownloaderID: 1, Downloader: "qb", Hash: "x9", Name: "e01.mkv", Paths: []string{"/data/dl/copies/e01.mkv"}}, Present: true, Why: "做种不到 /data/dl 的规定"},
				{LinkedTorrent: organize.LinkedTorrent{DownloaderID: 1, Downloader: "qb", Hash: "gone"}, Present: false},
			},
		},
		Torrent: subscribe.LinkedView{
			LinkedTorrent: organize.LinkedTorrent{DownloaderID: 1, Downloader: "qb", Hash: "h1", Name: "Show.S01E01", Paths: []string{"D:\\dl\\Show.S01E01\\e.mkv"}}, Present: true, Deletable: true,
		},
		Records:       []subscribe.TorrentPurgeRecord{{ID: 7, TargetPath: "/data/media/tv/Show/S01E01.mkv", LibraryID: 3, Mode: "hardlink", Size: 4096, Season: 1, Episode: 1}},
		Subscriptions: []subscribe.TorrentPurgeSubscription{{ID: 5, Title: "Show 第 1 季", Status: "active"}},
	}
	got := (&Server{}).appPurgeScanView(context.Background(), v)
	assert.Equal(t, AppPurgeScan{
		ID: "s1", Status: organize.LinkDone, Scanned: 12, Error: "读不到 x 下的目录",
		Torrent: AppPurgeTorrent{DownloaderID: 1, Downloader: "qb", Hash: "h1", Name: "Show.S01E01", Present: true, Deletable: true, Files: []string{"e.mkv"}},
		Related: []AppPurgeTorrent{{DownloaderID: 1, Downloader: "qb", Hash: "x9", Name: "e01.mkv", Present: true, Why: "做种不到 dl 的规定", Files: []string{"e01.mkv"}}},
		Unknown: []AppPurgeTorrent{{DownloaderID: 2, Downloader: "tr", Hash: "u1", Name: "Other", Files: []string{"e.mkv"}}},
		Files:   []AppPurgeFile{{ID: 7, Name: "S01E01.mkv", Mode: "hardlink", Size: 4096, Season: 1, Episode: 1}},
		Extras: []AppPurgeExtra{
			{Name: "e01.mkv", Root: "dl", Size: 4096},
			{Name: "e01.mkv", Root: "media", Size: 4096},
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
	out, outcome := appPurgeResultView(res, map[string]string{"1:2": "S01E01.mkv"}, map[string]string{"/data/dl/backup/e01.mkv": "dl"})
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
		},
		FreedBytes: 1024, Incomplete: true,
		Left: []AppPurgeLeft{{Name: "S01E01.mkv", Missing: intPtr(1)}, {Name: "1:3", Remaining: 1}},
	}, out)
	raw, err := json.Marshal(out)
	require.NoError(t, err)
	assertNoSecrets(t, raw)
	assert.NotContains(t, string(raw), "/data")

	fail := &subscribe.DeleteResult{Steps: []subscribe.DeleteStep{{Kind: subscribe.DeleteStepTorrent, Target: "Show.S01E01", Message: "受保护，没有删"}}, Failed: 1}
	out, outcome = appPurgeResultView(fail, nil, nil)
	assert.Equal(t, "error:all_failed", outcome)
	assert.Equal(t, 1, out.Failed)
	assert.Empty(t, out.ExtraSteps)
	assert.Empty(t, out.Left)

	_, outcome = appPurgeResultView(&subscribe.DeleteResult{Steps: []subscribe.DeleteStep{{Kind: subscribe.DeleteStepTorrent, OK: true}}}, nil, nil)
	assert.Empty(t, outcome)
	_, outcome = appPurgeResultView(&subscribe.DeleteResult{Links: &organize.LinkPurge{Steps: []organize.LinkStep{{Path: "C:\\dl\\a\\e.mkv"}}}}, nil, nil)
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
