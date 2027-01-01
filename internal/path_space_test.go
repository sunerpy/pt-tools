package internal

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/sunerpy/pt-tools/global"
	"github.com/sunerpy/pt-tools/models"
	"github.com/sunerpy/pt-tools/thirdpart/downloader"
	"github.com/sunerpy/pt-tools/thirdpart/downloader/qbit"
)

type volumeClient struct {
	downloader.Downloader
	free                      int64
	spaceErr, snapErr, addErr error
	snap                      downloader.PendingSnapshot
	asked                     string
	adds                      []downloader.AddTorrentOptions
}

func (v *volumeClient) GetFreeSpaceAtPath(_ context.Context, p string) (int64, error) {
	v.asked = p
	return v.free, v.spaceErr
}

func (v *volumeClient) PathPendingSnapshot(context.Context) (downloader.PendingSnapshot, error) {
	return v.snap, v.snapErr
}
func (*volumeClient) Close() error                            { return nil }
func (*volumeClient) CheckTorrentExists(string) (bool, error) { return false, nil }
func (*volumeClient) GetType() downloader.DownloaderType      { return downloader.DownloaderQBittorrent }

func (v *volumeClient) AddTorrentFileEx(b []byte, opts downloader.AddTorrentOptions) (downloader.AddTorrentResult, error) {
	v.adds = append(v.adds, opts)
	h, err := qbit.ComputeTorrentHash(b)
	if err != nil {
		return downloader.AddTorrentResult{}, err
	}
	return downloader.AddTorrentResult{Hash: h, Success: v.addErr == nil}, v.addErr
}

func volumeFixture(t *testing.T) (*volumeClient, models.DownloaderSetting) {
	t.Helper()
	headroomSetup(t, 50, 30)
	db := global.GlobalDB.DB
	require.NoError(t, db.AutoMigrate(&models.DownloaderDirectory{}))
	id := seedQbitDownloader(t, "http://localhost")
	var d models.DownloaderSetting
	require.NoError(t, db.First(&d, id).Error)
	v := &volumeClient{free: 100 * gb}
	t.Cleanup(SwapPushDownloaderFactory(func(models.DownloaderSetting) (downloader.Downloader, error) { return v, nil }))
	for root, key := range map[string]string{"/data": "HDD", "/data/ssd": "SSD", "/movies": "HDD", "/tmp": "SSD"} {
		require.NoError(t, db.Create(&models.DownloaderDirectory{DownloaderID: id, Path: root, VolumeGroup: key}).Error)
	}
	return v, d
}

func volumeRequest(t *testing.T, id uint, dir, name string, n int64) PushTorrentRequest {
	return PushTorrentRequest{SiteID: "springsunday", TorrentID: name, DownloaderID: id, SavePath: dir, PathSpace: true, KeepDiskHeadroom: true, Policy: AdmissionPolicy{SourceKind: SourceKindBrush}, TorrentData: makeSizedTorrentBytes(t, name, n*gb)}
}

func TestPathSpaceMultiVolume(t *testing.T) {
	v, d := volumeFixture(t)
	v.snap = downloader.PendingSnapshot{Bytes: 38 * gb, Items: []downloader.PendingItem{
		{SavePath: "/data/ssd", Remaining: 30 * gb, Size: 40 * gb},
		{SavePath: "/movies/", Remaining: 2 * gb, Size: 20 * gb},
		{SavePath: "/data/ssd2", DownloadPath: "/tmp", Remaining: gb, Size: 5 * gb},
		{SavePath: "/unknown", Remaining: gb, Size: 6 * gb},
		{SavePath: "/data", DownloadPath: "/movies", Remaining: 4 * gb, Size: 40 * gb},
	}}
	info, err := CheckBrushPathSpace(t.Context(), v, d, "/data/shows")
	require.NoError(t, err)
	assert.Equal(t, "HDD", info.VolumeGroup)
	assert.Equal(t, 12*gb, info.PendingBytes)
	assert.Equal(t, 80*gb, info.FloorBytes)
	assert.Equal(t, 8*gb, info.AvailableBytes)
	assert.Equal(t, "/data/shows", v.asked)
	info, err = CheckBrushPathSpace(t.Context(), v, d, "/tmp")
	require.NoError(t, err)
	assert.Equal(t, 32*gb, info.PendingBytes)
	assert.Zero(t, info.AvailableBytes)
	info, err = CheckBrushPathSpace(t.Context(), v, d, "/unmapped")
	require.NoError(t, err)
	assert.Empty(t, info.VolumeGroup)
	assert.GreaterOrEqual(t, info.PendingBytes, 42*gb)
}

func TestPathSpaceReservesAndReconciles(t *testing.T) {
	v, d := volumeFixture(t)
	push := func(dir, key string, size int64) *PushTorrentResult {
		res, err := PushTorrentToDownloader(t.Context(), volumeRequest(t, d.ID, dir, key, size))
		require.NoError(t, err)
		return res
	}
	r := push("/data/new", "movie1", 15)
	require.True(t, r.Success, r.Message)
	require.Len(t, v.adds, 1)
	assert.True(t, v.adds[0].DirectToSavePath)
	assert.Equal(t, "/data/new", v.adds[0].SavePath)
	assert.Equal(t, PushStatusRejectedTooLarge, push("/movies", "movie2", 6).Status)
	require.True(t, push("/tmp", "movie3", 20).Success)
	assert.Equal(t, PushStatusRejectedDisk, push("/data/ssd", "movie4", 1).Status)
	assert.Equal(t, 35*gb, GetDiskBudget().Reserved())
	v.snap = downloader.PendingSnapshot{Hashes: map[string]struct{}{r.TorrentHash: {}}, Items: []downloader.PendingItem{{SavePath: "/data/new", Remaining: gb, Size: 15 * gb}}, Bytes: gb}
	require.True(t, push("/movies", "movie5", 19).Success)
	assert.Equal(t, 39*gb, GetDiskBudget().Reserved())
}

func TestPathSpaceReadFailure(t *testing.T) {
	v, d := volumeFixture(t)
	for _, stage := range []string{"unsupported", "space", "negative", "snapshot", "invalid"} {
		v.spaceErr, v.snapErr, v.free = nil, nil, 100*gb
		dir := "/data"
		switch stage {
		case "unsupported":
			v.spaceErr = downloader.ErrCapabilityUnsupported
		case "negative":
			v.free = -1
		case "space":
			v.spaceErr = errors.New("do not leak my token")
		case "snapshot":
			v.snapErr = errors.New("do not leak my token")
		case "invalid":
			dir = "../data"
		}
		res, err := PushTorrentToDownloader(t.Context(), volumeRequest(t, d.ID, dir, stage, 1))
		require.NoError(t, err)
		assert.Equal(t, PushStatusRejectedDisk, res.Status)
		assert.NotContains(t, res.Message, "my token")
	}
	assert.Empty(t, v.adds)
	assert.Zero(t, GetDiskBudget().Reserved())
}

func TestPathSpaceConcurrent(t *testing.T) {
	v, d := volumeFixture(t)
	requests := make([]PushTorrentRequest, 4)
	for i := range requests {
		requests[i] = volumeRequest(t, d.ID, []string{"/data", "/movies"}[i%2], fmt.Sprint(i), 12)
	}
	var wg sync.WaitGroup
	for _, req := range requests {
		wg.Go(func() {
			_, err := PushTorrentToDownloader(t.Context(), req)
			assert.NoError(t, err)
		})
	}
	wg.Wait()
	assert.Len(t, v.adds, 1)
	assert.Equal(t, 12*gb, GetDiskBudget().Reserved())
}

func (v *volumeClient) IsHealthy() bool { return true }
func (v *volumeClient) GetName() string { return "other" }

func TestPathSpaceAcrossDownloaders(t *testing.T) {
	v, d := volumeFixture(t)
	db := global.GlobalDB.DB
	other := seedQbitDownloaderNamed(t, "other", "http://localhost")
	require.NoError(t, db.Create(&models.DownloaderDirectory{DownloaderID: other, Path: "/archive", VolumeGroup: "HDD"}).Error)
	prev := GetGlobalDownloaderManager()
	SetGlobalDownloaderManager(nil)
	t.Cleanup(func() { SetGlobalDownloaderManager(prev) })
	_, err := CheckBrushPathSpace(t.Context(), v, d, "/data/tv")
	require.ErrorContains(t, err, "同卷")
	peer := &volumeClient{snap: downloader.PendingSnapshot{Hashes: map[string]struct{}{"same": {}}, Items: []downloader.PendingItem{{SavePath: "/archive", Remaining: 7 * gb, Size: 12 * gb}}, Bytes: 7 * gb}}
	m := downloader.NewDownloaderManager()
	t.Cleanup(m.CloseAll)
	m.RegisterFactory(downloader.DownloaderQBittorrent, func(downloader.DownloaderConfig, string) (downloader.Downloader, error) { return peer, nil })
	require.NoError(t, m.RegisterConfig("other", qbit.NewQBitConfig("http://localhost", "admin", "pw"), false))
	SetGlobalDownloaderManager(m)
	b := GetDiskBudget()
	b.ReserveTorrent("qb", "same", gb)
	b.reservePath("other", "same", 10*gb, other, "/archive")
	info, err := CheckBrushPathSpace(t.Context(), v, d, "/data")
	require.NoError(t, err)
	assert.Equal(t, 7*gb, info.PendingBytes)
	assert.Equal(t, gb, info.ReservedBytes)
	assert.Equal(t, 11*gb, b.Reserved(), "预览不能释放预留")
	push, err := PushTorrentToDownloader(t.Context(), volumeRequest(t, d.ID, "/movies", "new", 13))
	require.NoError(t, err)
	assert.Equal(t, PushStatusRejectedTooLarge, push.Status)
	assert.Equal(t, gb, b.Reserved(), "不丢同一 hash 另一台的预留")
	peer.snapErr = errors.New("endpoint secrets")
	_, err = CheckBrushPathSpace(t.Context(), v, d, "/data")
	require.Error(t, err)
	assert.NotContains(t, err.Error(), "secrets")
	_, err = CheckBrushPathSpace(t.Context(), v, d, "/tmp")
	require.NoError(t, err, "不同卷不等另一台")
}

func TestPathSpaceDisabledGuardAndUnknownSize(t *testing.T) {
	v, d := volumeFixture(t)
	disableDiskProtect(t, global.GlobalDB)
	v.free = gb
	info, err := CheckBrushPathSpace(t.Context(), v, d, "/movies")
	require.NoError(t, err)
	assert.Zero(t, info.FloorBytes)
	assert.Equal(t, gb, info.AvailableBytes)
	for _, sz := range []int64{0, 2} {
		p, pushErr := PushTorrentToDownloader(t.Context(), volumeRequest(t, d.ID, "/movies", fmt.Sprint(sz), sz))
		require.NoError(t, pushErr)
		assert.False(t, p.Success)
	}
	assert.Empty(t, v.adds)
	v.addErr = downloader.ErrAddRejected
	_, err = PushTorrentToDownloader(t.Context(), volumeRequest(t, d.ID, "/movies", "fail", 1))
	require.Error(t, err)
	assert.Zero(t, GetDiskBudget().Reserved(), "拒绝后释放预留")
}

func TestPathSpaceUnknownAndMoving(t *testing.T) {
	v, d := volumeFixture(t)
	v.snap = downloader.PendingSnapshot{Items: []downloader.PendingItem{
		{SavePath: "/tmp/v", DownloadPath: "/tmp", Size: gb, Moving: true},
		{SavePath: "/data/tv", DownloadPath: "/unmapped", Remaining: gb, Size: 8 * gb},
		{SavePath: "/tmp", ContentPath: "/movies/title", Remaining: 3 * gb, Size: 4 * gb},
	}}
	info, err := CheckBrushPathSpace(t.Context(), v, d, "/movies")
	require.NoError(t, err)
	assert.Equal(t, 12*gb, info.PendingBytes)
	require.NoError(t, global.GlobalDB.DB.Migrator().DropTable(&models.DownloaderDirectory{}))
	_, err = CheckBrushPathSpace(t.Context(), v, d, "/movies")
	require.Error(t, err)
}
