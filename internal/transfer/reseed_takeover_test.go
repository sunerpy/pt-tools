package transfer

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/sunerpy/pt-tools/models"
	"github.com/sunerpy/pt-tools/thirdpart/downloader/qbit"
)

// 辅种收尾写种子记录时，不接管同一个站内编号推到别的下载器、还没下完的记录：那边还要靠它做免费结束的监控与进度
// （改到这台的话，过了免费期那边接着下，计费）。这个辅种就不写记录。下完了的、本来就是这台下载器的、没有编号但名字是这台的，
// 照常改到辅种上。
func TestReseedRecordKeepsLiveRecordOnOtherDownloader(t *testing.T) {
	ctx := context.Background()
	pushed := true
	other, target := uint(srcID), uint(dstID)
	existing := func(dlID *uint, name string, completed bool) func(e *env) {
		return func(e *env) {
			h := "1111111111111111111111111111111111111111"
			require.NoError(t, e.db.Create(&models.TorrentInfo{
				SiteName: "hdsky", TorrentID: "321", Title: "RSS 推的", TorrentHash: &h, IsPushed: &pushed, IsCompleted: completed,
				DownloaderID: dlID, DownloaderName: name, DownloaderTaskID: h, PauseOnFreeEnd: true,
			}).Error)
		}
	}
	cases := []struct {
		name  string
		seed  func(e *env)
		taken bool
	}{
		{name: "别的下载器、还没下完", seed: existing(&other, "qb-src", false)},
		{name: "没有编号、名字是别的下载器、还没下完", seed: existing(nil, "qb-src", false)},
		{name: "别的下载器、下完了", seed: existing(&other, "qb-src", true), taken: true},
		{name: "这台下载器、还没下完", seed: existing(&target, "tr-dst", false), taken: true},
		{name: "没有编号、名字是这台、还没下完", seed: existing(nil, "tr-dst", false), taken: true},
		{name: "没有记录", seed: func(*env) {}, taken: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			e := newEnv(t)
			tc.seed(e)
			data := torrentFile(t, "Movie.Takeover")
			h, err := qbit.ComputeTorrentHash(data)
			require.NoError(t, err)
			j := models.TorrentTransferJob{
				TargetDownloaderID: dstID, InfoHash: h, Name: "Movie.Takeover", TotalSize: 1 << 30,
				SiteName: "hdsky", TorrentID: "321", TargetSavePath: "/data/movies", SourceSavePath: "/data/movies", TorrentData: data,
			}
			require.NoError(t, e.svc.EnqueueReseed(ctx, &j, nil))
			e.svc.RunOnce(ctx) // 加入
			e.svc.RunOnce(ctx) // 校验
			e.dst.finishCheck(h)
			e.svc.RunOnce(ctx)
			e.svc.RunOnce(ctx)
			require.Equal(t, models.TransferDone, e.job(j.ID).State, e.job(j.ID).Message)

			var rec models.TorrentInfo
			require.NoError(t, e.db.Where("site_name = ? AND torrent_id = ?", "hdsky", "321").First(&rec).Error)
			require.NotNil(t, rec.TorrentHash)
			if tc.taken {
				assert.Equal(t, h, *rec.TorrentHash)
				require.NotNil(t, rec.DownloaderID)
				assert.Equal(t, target, *rec.DownloaderID)
				assert.True(t, rec.IsCompleted)
				assert.Equal(t, ReseedSource, rec.DownloadSource)
				return
			}
			assert.Equal(t, "1111111111111111111111111111111111111111", *rec.TorrentHash, "那边的记录不动")
			assert.Equal(t, "qb-src", rec.DownloaderName)
			assert.False(t, rec.IsCompleted, "那边还没下完，免费结束的监控照旧")
			assert.Equal(t, "RSS 推的", rec.Title)
		})
	}
}
