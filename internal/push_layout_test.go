package internal

import (
	"context"
	"testing"

	"github.com/golang/mock/gomock"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/sunerpy/pt-tools/global"
	sm "github.com/sunerpy/pt-tools/mocks"
	"github.com/sunerpy/pt-tools/models"
	"github.com/sunerpy/pt-tools/thirdpart/downloader"
)

// #933 P0：辅种要求的内容布局（qB 的 contentLayout，另带老版本认的 root_folder）和改名一起经 AdvanceOptions 传下去，互不覆盖；
// 照保存路径放（ForceSavePath）在数据已在盘上的加入里照样生效。
func TestPushTorrent_ContentLayout(t *testing.T) {
	_ = setupDB(t)
	t.Cleanup(func() { global.GlobalDB = nil })
	GetDiskBudget().Reset()
	t.Cleanup(func() { GetDiskBudget().Reset() })
	ds := models.DownloaderSetting{Name: "qb", Type: "qbittorrent", URL: "http://127.0.0.1:1", Enabled: true, AutoStart: true}
	require.NoError(t, global.GlobalDB.DB.Create(&ds).Error)

	ctrl := gomock.NewController(t)
	mockDl := sm.NewMockDownloader(ctrl)
	mockDl.EXPECT().CheckTorrentExists(gomock.Any()).Return(false, nil).AnyTimes()
	mockDl.EXPECT().GetName().Return("qb").AnyTimes()
	mockDl.EXPECT().GetType().Return(downloader.DownloaderQBittorrent).AnyTimes()
	mockDl.EXPECT().GetClientFreeSpace(gomock.Any()).Return(int64(1)<<50, nil).AnyTimes()
	mockDl.EXPECT().GetIncompletePendingBytes(gomock.Any()).Return(int64(0), nil).AnyTimes()
	mockDl.EXPECT().GetAllTorrents().Return(nil, nil).AnyTimes()
	mockDl.EXPECT().Close().Return(nil).AnyTimes()
	var captured []downloader.AddTorrentOptions
	mockDl.EXPECT().AddTorrentFileEx(gomock.Any(), gomock.Any()).
		DoAndReturn(func(_ []byte, opt downloader.AddTorrentOptions) (downloader.AddTorrentResult, error) {
			captured = append(captured, opt)
			return downloader.AddTorrentResult{Success: true}, nil
		}).AnyTimes()
	t.Cleanup(SwapPushDownloaderFactory(func(models.DownloaderSetting) (downloader.Downloader, error) { return mockDl, nil }))

	push := func(id string, req PushTorrentRequest) {
		t.Helper()
		req.SiteID, req.TorrentID, req.DownloaderID = "hdsky", id, ds.ID
		req.TorrentData = makeSizedTorrentBytes(t, "layout-"+id, 1*gb)
		res, err := PushTorrentToDownloader(context.Background(), req)
		require.NoError(t, err)
		require.True(t, res.Success, res.Message)
	}
	reuse := func(layout, rename string) PushTorrentRequest {
		return PushTorrentRequest{ReuseExistingData: true, SavePath: "/data/movies", ForceSavePath: true, ContentLayout: layout, Rename: rename}
	}
	push("1", reuse(downloader.ContentLayoutOriginal, ""))
	push("2", reuse(downloader.ContentLayoutSubfolder, "新名字"))
	push("3", reuse(downloader.ContentLayoutNoSubfolder, ""))
	push("4", reuse("", ""))
	require.Len(t, captured, 4)

	assert.Equal(t, map[string]any{"contentLayout": "Original", "root_folder": "true"}, captured[0].AdvanceOptions)
	assert.True(t, captured[0].ForceSavePath)
	assert.Equal(t, "/data/movies", captured[0].SavePath)
	assert.True(t, captured[0].AddAtPaused, "数据已在盘上：暂停加入，校验完才开始")
	assert.Equal(t, map[string]any{"contentLayout": "Subfolder", "root_folder": "true", "rename": "新名字"}, captured[1].AdvanceOptions, "改名不覆盖内容布局")
	assert.Equal(t, map[string]any{"contentLayout": "NoSubfolder", "root_folder": "false"}, captured[2].AdvanceOptions)
	assert.Nil(t, captured[3].AdvanceOptions, "没给布局时不传，按 qB 的设置")
	assert.True(t, captured[3].ForceSavePath)
	for _, c := range captured {
		assert.False(t, c.SkipHashCheck, "没要求跳过校验")
	}

	// #1033：辅种要求跳过校验时原样交给下载器；数据不在盘上的推送就算带了也不跳过
	skip := reuse(downloader.ContentLayoutOriginal, "")
	skip.SkipHashCheck = true
	push("5", skip)
	push("6", PushTorrentRequest{SkipHashCheck: true})
	require.Len(t, captured, 6)
	assert.True(t, captured[4].SkipHashCheck)
	assert.False(t, captured[5].SkipHashCheck, "新下载的种子从不跳过校验")
}
