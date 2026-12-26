package subscribe

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/sunerpy/pt-tools/thirdpart/downloader"
)

// 季包与单集共用下载目录里的同一个文件，两个种子的内容路径却不同。
func TestDeleteItemNestedSharedFile(t *testing.T) {
	for _, tc := range []struct {
		name                  string
		keepPack, missingList bool
	}{
		{"保留单集", false, false}, {"保留季包", true, false}, {"无法核对单集文件", false, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := newEnv(t)
			f := e.delFixture()
			episode, pack := e.dl.torrents[1], e.dl.torrents[3]
			episode.SavePath, episode.ContentPath = filepath.Dir(f.e02.SourcePath), f.e02.SourcePath
			pack.SavePath, pack.ContentPath = filepath.Dir(episode.SavePath), episode.SavePath
			pack.SeedingTime = episode.SeedingTime
			e.dl.setTorrents(pack, episode)
			e.dl.setFiles(pack.ID, downloader.TorrentFile{Name: "h2/e.mkv"}, downloader.TorrentFile{Name: "h2/other.mkv"})
			e.dl.setFiles(episode.ID, downloader.TorrentFile{Name: "e.mkv"})
			if tc.missingList {
				e.dl.filesErr = map[string]error{episode.ID: errors.New("无法取文件清单")}
			}
			p, err := e.svc.PreviewDelete(e.ctx, season2())
			require.NoError(t, err)
			items := torrentsOf(p)
			for _, pair := range [][2]downloader.Torrent{{pack, episode}, {episode, pack}} {
				row := items[TorrentKey{DownloaderID: 1, Hash: pair[0].InfoHash}]
				require.True(t, row.Deletable, row.Reason)
				assert.Equal(t, []ShareRef{{Hash: pair[1].InfoHash, Name: pair[1].Name, Unsure: tc.missingList}}, row.Shares)
			}
			// 直接送来互相矛盾的请求，执行端仍要独立拦下对共用文件的删除。
			e.dl.drop = true
			e.dl.onRemove = func(_ string, withData bool) {
				if withData {
					assert.NoError(t, os.Remove(f.e02.SourcePath))
				}
			}
			res, err := e.svc.DeleteItem(e.ctx, DeleteRequest{
				DeleteSelector: season2(), Subscription: DeleteSubKeep, ExpectedSubscriptionIDs: []uint{f.sub.ID},
				Torrents: []DeleteTorrentReq{
					{TorrentKey: TorrentKey{DownloaderID: 1, Hash: pack.InfoHash}, DeleteData: !tc.keepPack},
					{TorrentKey: TorrentKey{DownloaderID: 1, Hash: episode.InfoHash}, DeleteData: tc.keepPack},
				},
			})
			require.NoError(t, err)
			require.Zero(t, res.Failed)
			assert.ElementsMatch(t, []string{"id-h3:false", "id-h2:false"}, e.dl.removed)
			assert.FileExists(t, f.e02.SourcePath)
			assert.FileExists(t, f.e02.TargetPath)
		})
	}
}
