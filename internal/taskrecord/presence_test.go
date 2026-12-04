package taskrecord

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/sunerpy/pt-tools/models"
	"github.com/sunerpy/pt-tools/thirdpart/downloader"
)

// listDL 是只会列种子的下载器。
type listDL struct {
	downloader.Downloader
	torrents []downloader.Torrent
	err      error
}

func (d listDL) GetAllTorrents() ([]downloader.Torrent, error) { return d.torrents, d.err }

type fakeDownloaders map[string]downloader.Downloader

func (f fakeDownloaders) GetDownloaderContext(_ context.Context, name string) (downloader.Downloader, error) {
	if dl, ok := f[name]; ok {
		return dl, nil
	}
	return nil, errors.New("连不上 http://admin:hunter2@192.168.3.9:8080")
}

func TestDownloaderPresence(t *testing.T) {
	db := newDB(t)
	for _, s := range []models.DownloaderSetting{
		{Name: "qb", Type: "qbittorrent", URL: "http://qb", Enabled: true},
		{Name: "tr", Type: "transmission", URL: "http://tr", Enabled: true},
		{Name: "broken", Type: "qbittorrent", URL: "http://x", Enabled: true},
		{Name: "listfail", Type: "qbittorrent", URL: "http://y", Enabled: true},
		{Name: "off", Type: "qbittorrent", URL: "http://z", Enabled: false},
	} {
		require.NoError(t, db.Create(&s).Error)
	}
	var off models.DownloaderSetting
	require.NoError(t, db.Where("name = ?", "off").First(&off).Error)

	dls := fakeDownloaders{
		"qb":       listDL{torrents: []downloader.Torrent{{ID: "AAAA", InfoHash: "AAAA"}}},
		"tr":       listDL{torrents: []downloader.Torrent{{ID: "17", InfoHash: "bbbb"}}},
		"listfail": listDL{err: errors.New("401 token=abcdefabcdefabcdefabcdef1234")},
	}
	p, err := DownloaderPresence(db, dls)(context.Background())
	require.NoError(t, err)

	assert.True(t, p.has("aaaa"), "按小写比")
	assert.True(t, p.has("", "BBBB"))
	assert.True(t, p.has("17"), "任务编号也算")
	assert.False(t, p.has("cccc", ""))
	assert.True(t, p.disabled(&off.ID, ""))
	assert.True(t, p.disabled(nil, "off"), "旧记录没有下载器编号时按名字")
	assert.False(t, p.disabled(nil, ""))
	errs := p.Errors()
	require.Len(t, errs, 2)
	assert.Equal(t, "broken", errs[0].Name)
	assert.Equal(t, "listfail", errs[1].Name)
	for _, e := range errs {
		assert.NotContains(t, e.Error, "hunter2")
		assert.NotContains(t, e.Error, "abcdefabcdefabcdefabcdef1234")
	}

	_, err = DownloaderPresence(db, nil)(context.Background())
	require.Error(t, err, "没有下载器管理器时报错，不当成没有种子")
}
