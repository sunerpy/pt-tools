package subscribe

import (
	"encoding/json"
	"fmt"
	"os"
	"slices"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/sunerpy/pt-tools/models"
	"github.com/sunerpy/pt-tools/thirdpart/downloader"
)

func TestDeleteSharedKeepChoiceWins(t *testing.T) {
	for _, tc := range []struct {
		name               string
		reverse, duplicate bool
	}{
		{"先删数据", false, false}, {"先保留数据", true, false}, {"同一请求含冲突的重复键", false, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := newEnv(t)
			fixture := e.delFixture()
			pushed, h4 := true, "h4"
			require.NoError(t, e.db.Create(&models.TorrentInfo{
				SiteName: "ourbits", TorrentID: "42", TorrentHash: &h4, DownloaderID: ptrUint(1), Title: "The.Last.of.Us.S02E02.1080p-HHWEB",
				IsPushed: &pushed, MediaType: models.MediaKindTV, TMDBID: 100088, MediaSeason: 2,
			}).Error)
			torrents := e.dl.torrents
			torrents[2] = downloader.Torrent{
				ID: "id-h4", InfoHash: "h4", Name: "h4", Progress: 1, IsCompleted: true,
				State: downloader.TorrentSeeding, SeedingTime: 864000, DateAdded: 1, SavePath: "/downloads", ContentPath: "/downloads/h2",
			}
			e.dl.setTorrents(torrents...)
			e.dl.onRemove = func(_ string, data bool) {
				if data {
					assert.NoError(t, os.Remove(fixture.e02.SourcePath))
				}
			}
			req := DeleteRequest{DeleteSelector: season2(2), Subscription: DeleteSubKeep, Torrents: []DeleteTorrentReq{
				{TorrentKey: TorrentKey{1, "h2"}, DeleteData: true}, {TorrentKey: TorrentKey{1, "h4"}, DeleteData: false},
			}}
			if tc.duplicate {
				req.Torrents = slices.Insert(req.Torrents, 1, DeleteTorrentReq{TorrentKey: TorrentKey{1, "H4"}, DeleteData: true})
			}
			if tc.reverse {
				slices.Reverse(req.Torrents)
			}
			res, err := e.svc.DeleteItem(e.ctx, req)
			require.NoError(t, err)
			assert.Zero(t, res.Failed)
			assert.ElementsMatch(t, []string{"id-h2:false", "id-h4:false"}, e.dl.removed)
			assert.False(t, torrentStep(t, res, 1, "h2").dataDeleted)
			assert.FileExists(t, fixture.e02.SourcePath)
			assert.FileExists(t, fixture.e02.TargetPath)
		})
	}
}

func TestDeleteSameLibraryAndDownloadPath(t *testing.T) {
	for _, mapped := range []bool{false, true} {
		e := newEnv(t)
		f := e.delFixture()
		require.NoError(t, e.db.AutoMigrate(&models.MediaPathMap{}))
		path := f.e01.TargetPath
		if mapped {
			path = "/remote/show.mkv"
			require.NoError(t, e.db.Create(&models.MediaPathMap{DownloaderID: 1, DownloaderPrefix: path, LocalPrefix: f.e01.TargetPath}).Error)
		}
		dl := e.dl.torrents[0]
		dl.ContentPath = path
		e.dl.setTorrents(dl)
		preview, err := e.svc.PreviewDelete(e.ctx, season2(1))
		require.NoError(t, err)
		raw, err := json.Marshal(torrentsOf(preview)[TorrentKey{1, "h1"}])
		require.NoError(t, err)
		assert.Contains(t, string(raw), fmt.Sprintf(`"library_file_ids":[%d]`, f.e01.ID))
		req := DeleteRequest{
			DeleteSelector: season2(1), Subscription: DeleteSubPause, HistoryIDs: []uint{f.e01.ID},
			Torrents: []DeleteTorrentReq{{TorrentKey: TorrentKey{1, "h1"}, DeleteData: false}},
		}
		_, err = e.svc.DeleteItem(e.ctx, req)
		assert.ErrorIs(t, err, ErrBlocked)
		assert.Empty(t, e.dl.removed)
		assert.Equal(t, models.MediaSubActive, e.subRow(f.sub.ID).Status)
		assert.FileExists(t, f.e01.TargetPath)
	}
}
