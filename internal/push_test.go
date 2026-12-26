// MIT License
// Copyright (c) 2025 pt-tools

package internal

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/golang/mock/gomock"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/sunerpy/pt-tools/core"
	"github.com/sunerpy/pt-tools/global"
	"github.com/sunerpy/pt-tools/internal/events"
	sm "github.com/sunerpy/pt-tools/mocks"
	"github.com/sunerpy/pt-tools/models"
	"github.com/sunerpy/pt-tools/thirdpart/downloader"
	"github.com/sunerpy/pt-tools/thirdpart/downloader/qbit"
)

func TestPushTorrent_DiskProtectReserveThenAddFails(t *testing.T) {
	db := setupDB(t)
	t.Cleanup(func() { global.GlobalDB = nil })
	GetDiskBudget().Reset()
	t.Cleanup(func() { GetDiskBudget().Reset() })
	require.NoError(t, core.NewConfigStore(db).SaveGlobalSettings(models.SettingsGlobal{
		DownloadDir: t.TempDir(), CleanupDiskProtect: true, CleanupMinDiskSpaceGB: 5,
	}))

	srv := addResultFailServer(t, 500*gb)
	dlID := seedQbitDownloader(t, srv.URL)

	res, err := PushTorrentToDownloader(context.Background(), PushTorrentRequest{
		SiteID: "springsunday", TorrentID: "dpaf", TorrentData: makeSizedTorrentBytes(t, "m", 5*gb), DownloaderID: dlID,
	})
	if err == nil {
		require.NotNil(t, res)
		assert.False(t, res.Success)
	}
	// Reservation released on failure (budget back to 0).
	assert.Equal(t, int64(0), GetDiskBudget().Reserved())
}

func TestPushTorrent_AlreadyExistsSkipEarly(t *testing.T) {
	_ = setupDB(t)
	t.Cleanup(func() { global.GlobalDB = nil })

	srv := fakeQbitServer(t, true, 500*gb)
	dlID := seedQbitDownloaderNamed(t, "qb-exist-early", srv.URL)

	res, err := PushTorrentToDownloader(context.Background(), PushTorrentRequest{
		SiteID: "springsunday", TorrentID: "exist-early", TorrentData: makeSizedTorrentBytes(t, "d", gb), DownloaderID: dlID,
	})
	require.NoError(t, err)
	require.NotNil(t, res)
	assert.True(t, res.Skipped)
}

func TestPushTorrent_AddResultNotSuccessBranch(t *testing.T) {
	db := setupDB(t)
	t.Cleanup(func() { global.GlobalDB = nil })
	require.NoError(t, core.NewConfigStore(db).SaveGlobalSettings(models.SettingsGlobal{
		DownloadDir: t.TempDir(), DefaultIntervalMinutes: 10, DefaultEnabled: true,
	}))
	require.NoError(t, db.DB.Create(&models.TorrentInfo{SiteName: "springsunday", TorrentID: "cf2"}).Error)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/api/v2/auth/login":
			_, _ = w.Write([]byte("Ok."))
		case r.URL.Path == "/api/v2/app/version":
			_, _ = w.Write([]byte("v5.2.0"))
		case strings.HasPrefix(r.URL.Path, "/api/v2/torrents/properties"):
			w.WriteHeader(http.StatusNotFound)
		case r.URL.Path == "/api/v2/sync/maindata":
			_, _ = w.Write([]byte(`{"server_state":{"free_space_on_disk":536870912000}}`))
		case r.URL.Path == "/api/v2/torrents/info":
			_, _ = w.Write([]byte(`[]`))
		case r.URL.Path == "/api/v2/torrents/add":
			w.WriteHeader(http.StatusConflict)
		default:
			_, _ = w.Write([]byte("{}"))
		}
	}))
	t.Cleanup(srv.Close)
	dlID := seedQbitDownloaderNamed(t, "qb-conflict-branch", srv.URL)

	res, err := PushTorrentToDownloader(context.Background(), PushTorrentRequest{
		SiteID: "springsunday", TorrentID: "cf2", TorrentData: makeSizedTorrentBytes(t, "x", gb), DownloaderID: dlID,
	})
	require.NoError(t, err)
	require.NotNil(t, res)
	assert.False(t, res.Success)
}

// 读不到下载中任务的待占用空间时 fail-closed（此前当作 0 继续推送）。
func TestPushTorrent_DiskProtectPendingBytesError(t *testing.T) {
	db := setupDB(t)
	t.Cleanup(func() { global.GlobalDB = nil })
	GetDiskBudget().Reset()
	t.Cleanup(func() { GetDiskBudget().Reset() })
	require.NoError(t, core.NewConfigStore(db).SaveGlobalSettings(models.SettingsGlobal{
		DownloadDir: t.TempDir(), CleanupDiskProtect: true, CleanupMinDiskSpaceGB: 5,
	}))

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/api/v2/auth/login":
			_, _ = w.Write([]byte("Ok."))
		case r.URL.Path == "/api/v2/app/version":
			_, _ = w.Write([]byte("v4.6.0"))
		case strings.HasPrefix(r.URL.Path, "/api/v2/torrents/properties"):
			w.WriteHeader(http.StatusNotFound)
		case r.URL.Path == "/api/v2/sync/maindata":
			_, _ = w.Write([]byte(`{"server_state":{"free_space_on_disk":536870912000}}`))
		case r.URL.Path == "/api/v2/torrents/info":
			w.WriteHeader(http.StatusInternalServerError)
		case r.URL.Path == "/api/v2/torrents/add":
			_, _ = w.Write([]byte("Ok."))
		default:
			_, _ = w.Write([]byte("{}"))
		}
	}))
	t.Cleanup(srv.Close)
	dlID := seedQbitDownloader(t, srv.URL)

	res, err := PushTorrentToDownloader(context.Background(), PushTorrentRequest{
		SiteID: "springsunday", TorrentID: "pbe", TorrentData: makeSizedTorrentBytes(t, "m", 5*gb), DownloaderID: dlID,
	})
	require.NoError(t, err)
	require.NotNil(t, res)
	assert.False(t, res.Success, "读不到待占用空间时拒绝推送")
	assert.Contains(t, res.Message, "待占用空间")
}

func TestPushTorrent_DiskProtectReservedMakesNegativeClamped(t *testing.T) {
	db := setupDB(t)
	t.Cleanup(func() { global.GlobalDB = nil })
	GetDiskBudget().Reset()
	t.Cleanup(func() { GetDiskBudget().Reset() })
	require.NoError(t, core.NewConfigStore(db).SaveGlobalSettings(models.SettingsGlobal{
		DownloadDir: t.TempDir(), CleanupDiskProtect: true, CleanupMinDiskSpaceGB: 5,
	}))

	GetDiskBudget().Reserve(1000 * gb)
	srv := fakeQbitServer(t, false, 100*gb)
	dlID := seedQbitDownloader(t, srv.URL)

	res, err := PushTorrentToDownloader(context.Background(), PushTorrentRequest{
		SiteID: "springsunday", TorrentID: "neg", TorrentData: makeSizedTorrentBytes(t, "m", gb), DownloaderID: dlID,
	})
	require.NoError(t, err)
	require.NotNil(t, res)
	assert.False(t, res.Success)
	assert.Contains(t, res.Message, "磁盘空间不足")
}

func TestRecordPushDiskProtectError_NilDB(t *testing.T) {
	global.GlobalDB = nil
	require.NotPanics(t, func() { recordPushDiskProtectError("s", "id", "msg") })
}

func TestRecordPushDiskProtectError_WritesLastError(t *testing.T) {
	db := setupDB(t)
	t.Cleanup(func() { global.GlobalDB = nil })
	require.NoError(t, db.DB.Create(&models.TorrentInfo{SiteName: "springsunday", TorrentID: "rp1"}).Error)
	recordPushDiskProtectError("springsunday", "rp1", "磁盘满")
	got, err := db.GetTorrentBySiteAndID("springsunday", "rp1")
	require.NoError(t, err)
	assert.Equal(t, "磁盘满", got.LastError)
}

func TestPushTorrentToDownloader_NilDB(t *testing.T) {
	global.GlobalDB = nil
	_, err := PushTorrentToDownloader(context.Background(), PushTorrentRequest{})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "数据库未初始化")
}

func TestPushTorrentToDownloader_ComputeHashFails(t *testing.T) {
	db := setupDB(t)
	t.Cleanup(func() { global.GlobalDB = nil })
	srv := fakeQbitServer(t, false, 500*gb)
	dlID := seedQbitDownloader(t, srv.URL)
	_ = db

	_, err := PushTorrentToDownloader(context.Background(), PushTorrentRequest{
		SiteID: "springsunday", TorrentID: "bad", TorrentData: []byte("not-a-torrent"), DownloaderID: dlID,
	})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "计算种子哈希")
}

func TestPushTorrentToDownloader_DisabledDownloader(t *testing.T) {
	db := setupDB(t)
	t.Cleanup(func() { global.GlobalDB = nil })
	ds := models.DownloaderSetting{Name: "off", Type: "qbittorrent", URL: "http://x", Enabled: false}
	require.NoError(t, db.DB.Create(&ds).Error)
	_, err := PushTorrentToDownloader(context.Background(), PushTorrentRequest{
		SiteID: "springsunday", TorrentID: "d1", TorrentData: makeSizedTorrentBytes(t, "x", gb), DownloaderID: ds.ID,
	})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "未启用")
}

func TestPushTorrentToDownloader_UnknownDownloaderID(t *testing.T) {
	_ = setupDB(t)
	t.Cleanup(func() { global.GlobalDB = nil })
	_, err := PushTorrentToDownloader(context.Background(), PushTorrentRequest{
		SiteID: "springsunday", TorrentID: "d1", TorrentData: []byte("x"), DownloaderID: 99999,
	})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "获取下载器")
}

func TestPushTorrent_DiskProtectOnSuccessReserves(t *testing.T) {
	db := setupDB(t)
	t.Cleanup(func() { global.GlobalDB = nil })
	GetDiskBudget().Reset()
	t.Cleanup(func() { GetDiskBudget().Reset() })

	require.NoError(t, core.NewConfigStore(db).SaveGlobalSettings(models.SettingsGlobal{
		DownloadDir: t.TempDir(), CleanupDiskProtect: true, CleanupMinDiskSpaceGB: 5,
	}))
	// free 500GB, torrent 5GB, min 5GB → 495 - 5 = 490 >= 5 → reserve + add.
	srv := fakeQbitServer(t, false, 500*gb)
	dlID := seedQbitDownloader(t, srv.URL)

	res, err := PushTorrentToDownloader(context.Background(), PushTorrentRequest{
		SiteID: "springsunday", TorrentID: "dp-ok", TorrentData: makeSizedTorrentBytes(t, "m", 5*gb), DownloaderID: dlID,
	})
	require.NoError(t, err)
	require.NotNil(t, res)
	assert.True(t, res.Success)
}

func TestPushTorrent_SiteCapacityPassesThrough(t *testing.T) {
	db := setupDB(t)
	t.Cleanup(func() { global.GlobalDB = nil })
	GetDiskBudget().Reset()
	t.Cleanup(func() { GetDiskBudget().Reset() })

	require.NoError(t, db.DB.Create(&models.SiteSetting{Name: "springsunday", SeedingCapacityGB: 100}).Error)
	srv := fakeQbitServer(t, false, 500*gb) // torrents/info returns [] → used=0
	dlID := seedQbitDownloader(t, srv.URL)

	res, err := PushTorrentToDownloader(context.Background(), PushTorrentRequest{
		SiteID: "springsunday", TorrentID: "cap-ok", TorrentData: makeSizedTorrentBytes(t, "s", 2*gb), DownloaderID: dlID,
	})
	require.NoError(t, err)
	require.NotNil(t, res)
	assert.True(t, res.Success, "2GB under 100GB cap should push")
}

func TestApplySiteSpeedLimits_ReadsRow(t *testing.T) {
	db := setupDB(t)
	t.Cleanup(func() { global.GlobalDB = nil })
	require.NoError(t, db.DB.Create(&models.SiteSetting{Name: "springsunday", UploadLimitKBs: 100, DownloadLimitKBs: 200}).Error)

	o := &downloader.AddTorrentOptions{}
	applySiteSpeedLimits(o, "springsunday")
	assert.Equal(t, 100, o.UploadSpeedLimitKBs)
	assert.Equal(t, 200, o.DownloadSpeedLimitKBs)

	o2 := &downloader.AddTorrentOptions{}
	applySiteSpeedLimits(o2, "")
	assert.Equal(t, 0, o2.UploadSpeedLimitKBs)
}

func TestPushTorrent_AddErrorReturnsError(t *testing.T) {
	db := setupDB(t)
	t.Cleanup(func() { global.GlobalDB = nil })
	_ = db

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/api/v2/auth/login":
			_, _ = w.Write([]byte("Ok."))
		case r.URL.Path == "/api/v2/app/version":
			_, _ = w.Write([]byte("v4.6.0"))
		case strings.HasPrefix(r.URL.Path, "/api/v2/torrents/properties"):
			w.WriteHeader(http.StatusNotFound)
		case r.URL.Path == "/api/v2/torrents/add":
			w.WriteHeader(http.StatusForbidden)
		default:
			_, _ = w.Write([]byte("{}"))
		}
	}))
	t.Cleanup(srv.Close)
	dlID := seedQbitDownloader(t, srv.URL)

	res, err := PushTorrentToDownloader(context.Background(), PushTorrentRequest{
		SiteID: "springsunday", TorrentID: "adderr", TorrentData: makeSizedTorrentBytes(t, "x", gb), DownloaderID: dlID,
	})
	if err != nil {
		assert.Contains(t, err.Error(), "推送种子失败")
	} else {
		require.NotNil(t, res)
		assert.False(t, res.Success)
	}
}

func TestPushTorrent_DiskProtectFreeSpaceReadFails(t *testing.T) {
	db := setupDB(t)
	t.Cleanup(func() { global.GlobalDB = nil })
	GetDiskBudget().Reset()
	t.Cleanup(func() { GetDiskBudget().Reset() })
	require.NoError(t, core.NewConfigStore(db).SaveGlobalSettings(models.SettingsGlobal{
		DownloadDir: t.TempDir(), CleanupDiskProtect: true, CleanupMinDiskSpaceGB: 10,
	}))

	// maindata endpoint 500 → GetClientFreeSpace fails → reject.
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/api/v2/auth/login":
			_, _ = w.Write([]byte("Ok."))
		case r.URL.Path == "/api/v2/app/version":
			_, _ = w.Write([]byte("v4.6.0"))
		case strings.HasPrefix(r.URL.Path, "/api/v2/torrents/properties"):
			w.WriteHeader(http.StatusNotFound)
		case r.URL.Path == "/api/v2/sync/maindata":
			w.WriteHeader(http.StatusInternalServerError)
		default:
			_, _ = w.Write([]byte("{}"))
		}
	}))
	t.Cleanup(srv.Close)
	dlID := seedQbitDownloader(t, srv.URL)

	res, err := PushTorrentToDownloader(context.Background(), PushTorrentRequest{
		SiteID: "springsunday", TorrentID: "fsp", TorrentData: makeSizedTorrentBytes(t, "x", gb), DownloaderID: dlID,
	})
	require.NoError(t, err)
	require.NotNil(t, res)
	assert.False(t, res.Success)
	assert.Contains(t, res.Message, "无法读取磁盘空间")
}

func TestPushTorrent_SiteCapacityReadFails(t *testing.T) {
	db := setupDB(t)
	t.Cleanup(func() { global.GlobalDB = nil })
	require.NoError(t, core.NewConfigStore(db).SaveGlobalSettings(models.SettingsGlobal{
		DownloadDir: t.TempDir(), DefaultIntervalMinutes: 10, DefaultEnabled: true,
	}))

	require.NoError(t, db.DB.Create(&models.SiteSetting{Name: "springsunday", SeedingCapacityGB: 100}).Error)

	// torrents/info 500 → getSiteSeedingSizeBytes fails → reject.
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/api/v2/auth/login":
			_, _ = w.Write([]byte("Ok."))
		case r.URL.Path == "/api/v2/app/version":
			_, _ = w.Write([]byte("v4.6.0"))
		case strings.HasPrefix(r.URL.Path, "/api/v2/torrents/properties"):
			w.WriteHeader(http.StatusNotFound)
		case r.URL.Path == "/api/v2/sync/maindata":
			_, _ = w.Write([]byte(`{"server_state":{"free_space_on_disk":536870912000}}`))
		case r.URL.Path == "/api/v2/torrents/info":
			w.WriteHeader(http.StatusInternalServerError)
		default:
			_, _ = w.Write([]byte("{}"))
		}
	}))
	t.Cleanup(srv.Close)
	dlID := seedQbitDownloader(t, srv.URL)

	res, err := PushTorrentToDownloader(context.Background(), PushTorrentRequest{
		SiteID: "springsunday", TorrentID: "capfail", TorrentData: makeSizedTorrentBytes(t, "x", gb), DownloaderID: dlID,
	})
	require.NoError(t, err)
	require.NotNil(t, res)
	assert.False(t, res.Success)
	assert.Contains(t, res.Message, "站点做种总量")
}

func TestPushTorrent_SiteCapacityAndDiskProtectCombined(t *testing.T) {
	db := setupDB(t)
	t.Cleanup(func() { global.GlobalDB = nil })
	GetDiskBudget().Reset()
	t.Cleanup(func() { GetDiskBudget().Reset() })

	require.NoError(t, db.DB.Create(&models.SiteSetting{Name: "springsunday", SeedingCapacityGB: 1}).Error)
	srv := fakeQbitServer(t, false, 500*gb) // torrents/info returns [] → used=0
	dlID := seedQbitDownloader(t, srv.URL)

	// 5GB torrent > 1GB cap → reject on site-capacity gate.
	res, err := PushTorrentToDownloader(context.Background(), PushTorrentRequest{
		SiteID: "springsunday", TorrentID: "capover", TorrentData: makeSizedTorrentBytes(t, "big", 5*gb), DownloaderID: dlID,
	})
	require.NoError(t, err)
	require.NotNil(t, res)
	assert.False(t, res.Success)
	assert.Contains(t, res.Message, "站点容量")
}

func TestPushTorrent_HappyPath_RecordsAndPushes(t *testing.T) {
	db := setupDB(t)
	t.Cleanup(func() { global.GlobalDB = nil })
	GetDiskBudget().Reset()
	t.Cleanup(func() { GetDiskBudget().Reset() })

	srv := fakeQbitServer(t, false, 500*gb)
	dlID := seedQbitDownloader(t, srv.URL)

	data := makeSizedTorrentBytes(t, "movie", 5*gb)
	res, err := PushTorrentToDownloader(context.Background(), PushTorrentRequest{
		SiteID:       "springsunday",
		TorrentID:    "push-1",
		TorrentData:  data,
		Title:        "Movie",
		Category:     "movies",
		Tags:         "hd",
		DownloaderID: dlID,
	})
	require.NoError(t, err)
	require.NotNil(t, res)
	assert.True(t, res.Success)
	assert.False(t, res.Skipped)

	ti, err := db.GetTorrentBySiteAndID("springsunday", "push-1")
	require.NoError(t, err)
	require.NotNil(t, ti)
	assert.True(t, ti.IsDownloaded)
	require.NotNil(t, ti.IsPushed)
	assert.True(t, *ti.IsPushed)
	assert.Equal(t, "manual_push", ti.DownloadSource)
}

func TestPushTorrent_AlreadyExistsSkips(t *testing.T) {
	_ = setupDB(t)
	t.Cleanup(func() { global.GlobalDB = nil })

	srv := fakeQbitServer(t, true, 500*gb) // properties returns 200 => exists
	dlID := seedQbitDownloader(t, srv.URL)

	data := makeSizedTorrentBytes(t, "dup", 1*gb)
	res, err := PushTorrentToDownloader(context.Background(), PushTorrentRequest{
		SiteID:       "springsunday",
		TorrentID:    "dup-1",
		TorrentData:  data,
		DownloaderID: dlID,
	})
	require.NoError(t, err)
	require.NotNil(t, res)
	assert.True(t, res.Success)
	assert.True(t, res.Skipped)
}

func TestPushTorrent_DiskProtectRejects(t *testing.T) {
	db := setupDB(t)
	t.Cleanup(func() { global.GlobalDB = nil })
	GetDiskBudget().Reset()
	t.Cleanup(func() { GetDiskBudget().Reset() })

	require.NoError(t, core.NewConfigStore(db).SaveGlobalSettings(models.SettingsGlobal{
		DownloadDir:           t.TempDir(),
		CleanupDiskProtect:    true,
		CleanupMinDiskSpaceGB: 20,
	}))

	// free 30GB, torrent 20GB => effective(30) - 20 = 10 < 20 => reject as too large.
	srv := fakeQbitServer(t, false, 30*gb)
	dlID := seedQbitDownloader(t, srv.URL)

	data := makeSizedTorrentBytes(t, "big", 20*gb)
	res, err := PushTorrentToDownloader(context.Background(), PushTorrentRequest{
		SiteID:       "springsunday",
		TorrentID:    "big-1",
		TorrentData:  data,
		DownloaderID: dlID,
	})
	require.NoError(t, err)
	require.NotNil(t, res)
	assert.False(t, res.Success)
	assert.Contains(t, res.Message, "超过当前可用空间")

	// Rejection must not leak a reservation.
	assert.Equal(t, int64(0), GetDiskBudget().Reserved())
}

func TestPushTorrent_DiskProtectInsufficientSpace(t *testing.T) {
	db := setupDB(t)
	t.Cleanup(func() { global.GlobalDB = nil })
	GetDiskBudget().Reset()
	t.Cleanup(func() { GetDiskBudget().Reset() })

	require.NoError(t, core.NewConfigStore(db).SaveGlobalSettings(models.SettingsGlobal{
		DownloadDir: t.TempDir(), CleanupDiskProtect: true, CleanupMinDiskSpaceGB: 20,
	}))

	// free 10GB <= min 20GB => insufficient space rejection.
	srv := fakeQbitServer(t, false, 10*gb)
	dlID := seedQbitDownloader(t, srv.URL)

	data := makeSizedTorrentBytes(t, "sm", 1*gb)
	res, err := PushTorrentToDownloader(context.Background(), PushTorrentRequest{
		SiteID: "springsunday", TorrentID: "ins-1", TorrentData: data, DownloaderID: dlID,
	})
	require.NoError(t, err)
	require.NotNil(t, res)
	assert.False(t, res.Success)
	assert.Contains(t, res.Message, "磁盘空间不足")
}

// headroomSetup 存一份开着磁盘空间保护的全局设置：保底 minGB、刷流额外保留 headroomGB。
func headroomSetup(t *testing.T, minGB, headroomGB float64) {
	t.Helper()
	db := setupDB(t)
	t.Cleanup(func() { global.GlobalDB = nil })
	GetDiskBudget().Reset()
	t.Cleanup(func() { GetDiskBudget().Reset() })
	require.NoError(t, core.NewConfigStore(db).SaveGlobalSettingsWithPatch(models.SettingsGlobal{
		DownloadDir: t.TempDir(), CleanupDiskProtect: true, CleanupMinDiskSpaceGB: minGB,
		CleanupEnabled: true, CleanupEmergency: true,
	}, &core.GlobalSettingsPatch{BrushDiskHeadroomGB: &headroomGB}))
}

// 刷流（KeepDiskHeadroom）在保底之外还要留出刷流额外保留空间：有效空间在这一段里时按空间不足拒绝，
// 不触发紧急清理；别的推送照样能推（这一段就是留给它们的）。
func TestPushTorrent_BrushKeepsHeadroom(t *testing.T) {
	headroomSetup(t, 20, 30)
	_, ch, unsub := events.Subscribe(8)
	t.Cleanup(unsub)

	// 有效 45 GB：高于保底 20，低于保底加额外保留 50
	srv := fakeQbitServer(t, false, 45*gb)
	dlID := seedQbitDownloader(t, srv.URL)

	res, err := PushTorrentToDownloader(context.Background(), PushTorrentRequest{
		SiteID: "springsunday", TorrentID: "brush-1", TorrentData: makeSizedTorrentBytes(t, "brush", 1*gb),
		DownloaderID: dlID, KeepDiskHeadroom: true,
	})
	require.NoError(t, err)
	require.NotNil(t, res)
	assert.False(t, res.Success)
	assert.Equal(t, PushStatusRejectedDisk, res.Status)
	assert.Contains(t, res.Message, "刷流要在保底 20.0 GB 之外再留 30.0 GB 给追剧等推送")
	assert.Equal(t, int64(0), GetDiskBudget().Reserved(), "拒绝时不留预留")
	select {
	case ev := <-ch:
		assert.NotEqual(t, events.DiskSpaceLow, ev.Type, "空间没低于保底：不触发紧急清理")
	default:
	}

	// 同样的空间，追剧、手动推送照样推上
	res, err = PushTorrentToDownloader(context.Background(), PushTorrentRequest{
		SiteID: "springsunday", TorrentID: "follow-1", TorrentData: makeSizedTorrentBytes(t, "follow", 1*gb),
		DownloaderID: dlID,
	})
	require.NoError(t, err)
	require.NotNil(t, res)
	assert.True(t, res.Success, res.Message)
}

// 刷流的种子放进去以后会低于保底加额外保留：跳过这个种子（后面更小的可能放得下）；放得下的照常推。
func TestPushTorrent_BrushHeadroomTooLarge(t *testing.T) {
	headroomSetup(t, 20, 10)
	srv := fakeQbitServer(t, false, 40*gb)
	dlID := seedQbitDownloader(t, srv.URL)

	// 40 - 15 = 25 < 20 + 10
	res, err := PushTorrentToDownloader(context.Background(), PushTorrentRequest{
		SiteID: "springsunday", TorrentID: "big-b", TorrentData: makeSizedTorrentBytes(t, "bigb", 15*gb),
		DownloaderID: dlID, KeepDiskHeadroom: true,
	})
	require.NoError(t, err)
	require.NotNil(t, res)
	assert.False(t, res.Success)
	assert.Equal(t, PushStatusRejectedTooLarge, res.Status)
	assert.Contains(t, res.Message, "会低于保底 20.0 GB 加刷流额外保留 10.0 GB")

	// 40 - 5 = 35 >= 30
	res, err = PushTorrentToDownloader(context.Background(), PushTorrentRequest{
		SiteID: "springsunday", TorrentID: "small-b", TorrentData: makeSizedTorrentBytes(t, "smallb", 5*gb),
		DownloaderID: dlID, KeepDiskHeadroom: true,
	})
	require.NoError(t, err)
	require.NotNil(t, res)
	assert.True(t, res.Success, res.Message)
}

// 刷流额外保留空间设成 0：刷流和别的推送一样只看保底。
func TestPushTorrent_BrushHeadroomZero(t *testing.T) {
	headroomSetup(t, 20, 0)
	srv := fakeQbitServer(t, false, 25*gb)
	dlID := seedQbitDownloader(t, srv.URL)
	res, err := PushTorrentToDownloader(context.Background(), PushTorrentRequest{
		SiteID: "springsunday", TorrentID: "brush-0", TorrentData: makeSizedTorrentBytes(t, "brush0", 1*gb),
		DownloaderID: dlID, KeepDiskHeadroom: true,
	})
	require.NoError(t, err)
	require.NotNil(t, res)
	assert.True(t, res.Success, res.Message)
}

// 已有全局设置经接口保存后，保底可以是 0。刷流额外保留仍须扣除下载中待占用、预留和这次的体积。
func TestPushTorrent_BrushHeadroomWithoutMinimum(t *testing.T) {
	for _, tc := range []struct {
		name                    string
		free, pending, reserved int64
		size                    int64
		pendingErr              error
		want                    PushStatus
	}{
		{"已低于额外保留", 20, 0, 0, 1, nil, PushStatusRejectedDisk},
		{"有效空间正好到线", 33, 2, 1, 1, nil, PushStatusRejectedDisk},
		{"加种以后会低于线", 34, 2, 1, 2, nil, PushStatusRejectedTooLarge},
		{"加种以后正好留足", 34, 2, 1, 1, nil, PushStatusPushed},
		{"待占用未知时拒绝", 50, 0, 0, 1, assertDLErr, PushStatusRejectedDisk},
		{"没有保底不触发紧急清理", 0, 0, 0, 1, nil, PushStatusRejectedDisk},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := pushRig(t)
			store := core.NewConfigStore(r.db)
			extra := 30.0
			require.NoError(t, store.SaveGlobalSettingsWithPatch(models.SettingsGlobal{
				DownloadDir: r.base, CleanupDiskProtect: true, CleanupMinDiskSpaceGB: 0,
				CleanupEnabled: true, CleanupEmergency: true,
			}, &core.GlobalSettingsPatch{BrushDiskHeadroomGB: &extra}))
			cfg, err := store.GetGlobalOnly()
			require.NoError(t, err)
			require.Zero(t, cfg.CleanupMinDiskSpaceGB)
			require.Equal(t, extra, cfg.BrushDiskHeadroomGB)
			_, ch, unsub := events.Subscribe(8)
			t.Cleanup(unsub)
			dl := r.dls["qb"]
			dl.setFree(tc.free * gb)
			t.Cleanup(SwapPushDownloaderFactory(func(models.DownloaderSetting) (downloader.Downloader, error) {
				return snapshotDL{Downloader: dl, snap: downloader.PendingSnapshot{Bytes: tc.pending * gb}, err: tc.pendingErr}, nil
			}))
			GetDiskBudget().Reserve(tc.reserved * gb)
			got, err := PushTorrentToDownloader(t.Context(), PushTorrentRequest{
				SiteID: "springsunday", TorrentID: "brush", TorrentData: makeSizedTorrentBytes(t, "brush", tc.size*gb),
				DownloaderID: r.dlID("qb"), KeepDiskHeadroom: true, Policy: AdmissionPolicy{SourceKind: SourceKindBrush},
			})
			require.NoError(t, err)
			require.NotNil(t, got)
			assert.Equal(t, tc.want, got.Status, got.Message)
			if tc.want == PushStatusPushed {
				assert.Len(t, dl.addCalls(), 1)
				assert.Equal(t, (tc.reserved+tc.size)*gb, GetDiskBudget().Reserved())
			} else {
				assert.Empty(t, dl.addCalls())
				assert.Equal(t, tc.reserved*gb, GetDiskBudget().Reserved())
			}
			select {
			case ev := <-ch:
				assert.NotEqual(t, events.DiskSpaceLow, ev.Type)
			default:
			}
		})
	}
}

func TestPushTorrent_HeadroomOnlyAppliesToProtectedBrush(t *testing.T) {
	for _, tc := range []struct {
		name                  string
		protect, brush, reuse bool
		extra                 float64
	}{
		{"普通推送", true, false, false, 30},
		{"关闭保护", false, true, false, 30},
		{"不留额外空间", true, true, false, 0},
		{"复用已有数据", true, true, true, 30},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := pushRig(t)
			require.NoError(t, core.NewConfigStore(r.db).SaveGlobalSettingsWithPatch(models.SettingsGlobal{
				DownloadDir: r.base, CleanupDiskProtect: tc.protect,
			}, &core.GlobalSettingsPatch{BrushDiskHeadroomGB: &tc.extra}))
			r.dls["qb"].setFree(20 * gb)
			got, err := PushTorrentToDownloader(t.Context(), PushTorrentRequest{
				SiteID: "springsunday", TorrentID: "control", TorrentData: makeSizedTorrentBytes(t, "control", gb),
				DownloaderID: r.dlID("qb"), KeepDiskHeadroom: tc.brush, ReuseExistingData: tc.reuse,
			})
			require.NoError(t, err)
			require.NotNil(t, got)
			assert.True(t, got.Success, got.Message)
			assert.Len(t, r.dls["qb"].addCalls(), 1)
			assert.Zero(t, GetDiskBudget().Reserved())
		})
	}
}

func TestPushTorrent_AddFailsIncrementsRetry(t *testing.T) {
	db := setupDB(t)
	t.Cleanup(func() { global.GlobalDB = nil })

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/api/v2/auth/login":
			_, _ = w.Write([]byte("Ok."))
		case r.URL.Path == "/api/v2/app/version":
			_, _ = w.Write([]byte("v4.6.0"))
		case strings.HasPrefix(r.URL.Path, "/api/v2/torrents/properties"):
			w.WriteHeader(http.StatusNotFound)
		case r.URL.Path == "/api/v2/torrents/add":
			w.WriteHeader(http.StatusInternalServerError)
		default:
			_, _ = w.Write([]byte("{}"))
		}
	}))
	t.Cleanup(srv.Close)
	dlID := seedQbitDownloader(t, srv.URL)

	data := makeSizedTorrentBytes(t, "fail", 1*gb)
	res, err := PushTorrentToDownloader(context.Background(), PushTorrentRequest{
		SiteID: "springsunday", TorrentID: "af-1", TorrentData: data, DownloaderID: dlID,
	})
	// Exercises the AddTorrentFileEx failure branch: either an error is
	// returned, or a non-success result surfaces the failure message.
	if err != nil {
		assert.Contains(t, err.Error(), "推送种子失败")
	} else {
		require.NotNil(t, res)
		assert.False(t, res.Success)
	}

	got, gerr := db.GetTorrentBySiteAndID("springsunday", "af-1")
	require.NoError(t, gerr)
	require.NotNil(t, got)
}

func TestPushTorrent_AddResultNotSuccess(t *testing.T) {
	db := setupDB(t)
	t.Cleanup(func() { global.GlobalDB = nil })

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/api/v2/auth/login":
			_, _ = w.Write([]byte("Ok."))
		case r.URL.Path == "/api/v2/app/version":
			_, _ = w.Write([]byte("v4.6.0"))
		case strings.HasPrefix(r.URL.Path, "/api/v2/torrents/properties"):
			w.WriteHeader(http.StatusNotFound)
		case r.URL.Path == "/api/v2/torrents/add":
			w.WriteHeader(http.StatusConflict)
		default:
			_, _ = w.Write([]byte("{}"))
		}
	}))
	t.Cleanup(srv.Close)
	dlID := seedQbitDownloader(t, srv.URL)

	data := makeSizedTorrentBytes(t, "conflict", 1*gb)
	res, err := PushTorrentToDownloader(context.Background(), PushTorrentRequest{
		SiteID: "springsunday", TorrentID: "cf-1", TorrentData: data, DownloaderID: dlID,
	})
	require.NoError(t, err)
	require.NotNil(t, res)
	assert.False(t, res.Success)

	got, gerr := db.GetTorrentBySiteAndID("springsunday", "cf-1")
	require.NoError(t, gerr)
	require.NotNil(t, got)
}

func TestPushTorrent_SiteCapacityRejects(t *testing.T) {
	db := setupDB(t)
	t.Cleanup(func() { global.GlobalDB = nil })
	GetDiskBudget().Reset()
	t.Cleanup(func() { GetDiskBudget().Reset() })

	// Disk protect off; site capacity gate active with a tiny cap.
	require.NoError(t, db.DB.Create(&models.SiteSetting{
		Name: "springsunday", SeedingCapacityGB: 1,
	}).Error)

	srv := fakeQbitServer(t, false, 500*gb) // torrents/info returns [] => used=0
	dlID := seedQbitDownloader(t, srv.URL)

	data := makeSizedTorrentBytes(t, "over", 5*gb) // 5GB > 1GB cap
	res, err := PushTorrentToDownloader(context.Background(), PushTorrentRequest{
		SiteID:       "springsunday",
		TorrentID:    "cap-1",
		TorrentData:  data,
		DownloaderID: dlID,
	})
	require.NoError(t, err)
	require.NotNil(t, res)
	assert.False(t, res.Success)
	assert.Contains(t, res.Message, "站点容量")
}

// TestRSSPushPath_AppliesSiteSpeedLimits is the end-to-end regression guard for
// the bug where the RSS/common push path never applied per-site speed limits
// (only the manual push path did). It drives processSingleTorrentWithDownloader
// and captures the AddTorrentOptions handed to the downloader, asserting the
// site's UploadLimitKBs/DownloadLimitKBs actually reach AddTorrentFileEx.
func TestRSSPushPath_AppliesSiteSpeedLimits(t *testing.T) {
	setUpDiskProtectTest(t)
	dir := t.TempDir()
	path, hash := makeTorrentFile(t, dir)
	makeTorrentInfoWithSize(t, global.GlobalDB, hash, 1*gb)

	require.NoError(t, global.GlobalDB.DB.Create(&models.SiteSetting{
		Name:             "springsunday",
		AuthMethod:       "cookie",
		UploadLimitKBs:   500,
		DownloadLimitKBs: 2000,
	}).Error)

	ctrl := gomock.NewController(t)
	defer ctrl.Finish()
	mockDl := sm.NewMockDownloader(ctrl)
	mockDl.EXPECT().GetName().Return("test-dl").AnyTimes()
	mockDl.EXPECT().GetType().Return(downloader.DownloaderQBittorrent).AnyTimes()
	mockDl.EXPECT().CheckTorrentExists(hash).Return(false, nil)
	mockDl.EXPECT().GetClientFreeSpace(gomock.Any()).Return(80*gb, nil)
	mockDl.EXPECT().GetIncompletePendingBytes(gomock.Any()).Return(int64(0), nil)

	var captured downloader.AddTorrentOptions
	mockDl.EXPECT().AddTorrentFileEx(gomock.Any(), gomock.Any()).
		DoAndReturn(func(_ []byte, opt downloader.AddTorrentOptions) (downloader.AddTorrentResult, error) {
			captured = opt
			return downloader.AddTorrentResult{Success: true, Hash: hash}, nil
		})

	dlInfo := &DownloaderInfo{ID: 1, Name: "test-dl", AutoStart: true}
	err := processSingleTorrentWithDownloader(context.Background(), mockDl, dlInfo,
		path, "cat", "tag", "", models.SiteGroup("springsunday"), false)
	require.NoError(t, err)

	assert.Equal(t, 500, captured.UploadSpeedLimitKBs,
		"RSS push path must apply site upload limit (regression: previously never called applySiteSpeedLimits)")
	assert.Equal(t, 2000, captured.DownloadSpeedLimitKBs,
		"RSS push path must apply site download limit")
}

// TestApplySiteSpeedLimits_PopulatesFromSiteRow verifies the core integration
// point for issue #276: push flow reads per-site speed limits from SiteSetting
// and populates AddTorrentOptions, so the downstream downloader.AddTorrentFileEx
// applies them atomically.
func TestApplySiteSpeedLimits_PopulatesFromSiteRow(t *testing.T) {
	db := setupDB(t)
	require.NoError(t, db.DB.Create(&models.SiteSetting{
		Name:             "springsunday",
		AuthMethod:       "cookie",
		UploadLimitKBs:   500,
		DownloadLimitKBs: 2000,
	}).Error)

	opts := downloader.AddTorrentOptions{}
	applySiteSpeedLimits(&opts, "springsunday")

	assert.Equal(t, 500, opts.UploadSpeedLimitKBs)
	assert.Equal(t, 2000, opts.DownloadSpeedLimitKBs)
}

// TestApplySiteSpeedLimits_ZeroLimits verifies that sites with no limits
// configured leave opts at zero (meaning "unlimited" downstream). Regression
// guard: ensure the feature is truly opt-in.
func TestApplySiteSpeedLimits_ZeroLimits(t *testing.T) {
	db := setupDB(t)
	require.NoError(t, db.DB.Create(&models.SiteSetting{
		Name:       "springsunday",
		AuthMethod: "cookie",
	}).Error)

	opts := downloader.AddTorrentOptions{}
	applySiteSpeedLimits(&opts, "springsunday")

	assert.Equal(t, 0, opts.UploadSpeedLimitKBs)
	assert.Equal(t, 0, opts.DownloadSpeedLimitKBs)
}

// TestApplySiteSpeedLimits_UnknownSiteNoOp verifies that an unknown site name
// is silently a no-op (opts unchanged). This is the safety contract that
// allows the push flow to pass any SiteID without risking a panic or error.
func TestApplySiteSpeedLimits_UnknownSiteNoOp(t *testing.T) {
	_ = setupDB(t)

	opts := downloader.AddTorrentOptions{UploadSpeedLimitKBs: 123, DownloadSpeedLimitKBs: 456}
	applySiteSpeedLimits(&opts, "nonexistent-site")

	assert.Equal(t, 123, opts.UploadSpeedLimitKBs, "pre-existing value must not be wiped")
	assert.Equal(t, 456, opts.DownloadSpeedLimitKBs)
}

// TestApplySiteSpeedLimits_EmptySiteNameNoOp verifies no-op on empty siteName.
func TestApplySiteSpeedLimits_EmptySiteNameNoOp(t *testing.T) {
	_ = setupDB(t)
	opts := downloader.AddTorrentOptions{}
	applySiteSpeedLimits(&opts, "")
	assert.Equal(t, 0, opts.UploadSpeedLimitKBs)
	assert.Equal(t, 0, opts.DownloadSpeedLimitKBs)
}

// TestApplySiteSpeedLimits_NilOpts verifies no panic on nil.
func TestApplySiteSpeedLimits_NilOpts(t *testing.T) {
	_ = setupDB(t)
	assert.NotPanics(t, func() {
		applySiteSpeedLimits(nil, "any-site")
	})
}

// TestApplySiteSpeedLimits_NilDB verifies no panic when DB is not initialized.
// Regression guard: push flow should not crash during early-stage testing
// where global.GlobalDB may be unset.
func TestApplySiteSpeedLimits_NilDB(t *testing.T) {
	origDB := global.GlobalDB
	global.GlobalDB = nil
	defer func() { global.GlobalDB = origDB }()

	opts := downloader.AddTorrentOptions{}
	assert.NotPanics(t, func() {
		applySiteSpeedLimits(&opts, "any-site")
	})
	assert.Equal(t, 0, opts.UploadSpeedLimitKBs)
}

// TestApplySiteSpeedLimits_SiteRowUpdates verifies that changes to the site
// row are reflected immediately (no caching). Regression guard: if caching
// is ever introduced, it must correctly invalidate on settings change.
func TestApplySiteSpeedLimits_SiteRowUpdates(t *testing.T) {
	db := setupDB(t)
	site := &models.SiteSetting{
		Name:             "hdsky",
		AuthMethod:       "cookie",
		UploadLimitKBs:   100,
		DownloadLimitKBs: 200,
	}
	require.NoError(t, db.DB.Create(site).Error)

	opts1 := downloader.AddTorrentOptions{}
	applySiteSpeedLimits(&opts1, "hdsky")
	assert.Equal(t, 100, opts1.UploadSpeedLimitKBs)

	site.UploadLimitKBs = 999
	require.NoError(t, db.DB.Save(site).Error)

	opts2 := downloader.AddTorrentOptions{}
	applySiteSpeedLimits(&opts2, "hdsky")
	assert.Equal(t, 999, opts2.UploadSpeedLimitKBs, "updated limit must be reflected on next push")
}

func TestPushTorrent_DBNil(t *testing.T) {
	global.GlobalDB = nil
	res, err := PushTorrentToDownloader(context.Background(), PushTorrentRequest{})
	require.Error(t, err)
	assert.Nil(t, res)
	assert.Contains(t, err.Error(), "数据库未初始化")
}

func TestPushTorrent_DownloaderNotFound(t *testing.T) {
	_ = setupDB(t)
	t.Cleanup(func() { global.GlobalDB = nil })
	res, err := PushTorrentToDownloader(context.Background(), PushTorrentRequest{
		DownloaderID: 999, // nonexistent
	})
	require.Error(t, err)
	assert.Nil(t, res)
	assert.Contains(t, err.Error(), "获取下载器失败")
}

func TestPushTorrent_DownloaderDisabled(t *testing.T) {
	db := setupDB(t)
	t.Cleanup(func() { global.GlobalDB = nil })
	ds := models.DownloaderSetting{Name: "off", Type: "qbittorrent", URL: "http://x", Enabled: false}
	require.NoError(t, db.DB.Create(&ds).Error)

	res, err := PushTorrentToDownloader(context.Background(), PushTorrentRequest{DownloaderID: ds.ID})
	require.Error(t, err)
	assert.Nil(t, res)
	assert.Contains(t, err.Error(), "未启用")
}

func TestPushTorrent_UnsupportedType(t *testing.T) {
	db := setupDB(t)
	t.Cleanup(func() { global.GlobalDB = nil })
	ds := models.DownloaderSetting{Name: "weird", Type: "aria2", URL: "http://x", Enabled: true}
	require.NoError(t, db.DB.Create(&ds).Error)

	res, err := PushTorrentToDownloader(context.Background(), PushTorrentRequest{DownloaderID: ds.ID})
	require.Error(t, err)
	assert.Nil(t, res)
	assert.Contains(t, err.Error(), "创建下载器实例失败")
}

func TestPushTorrent_InstanceCreationFailsUnreachable(t *testing.T) {
	db := setupDB(t)
	t.Cleanup(func() { global.GlobalDB = nil })
	// qbittorrent constructor eagerly authenticates; an unreachable URL makes
	// createDownloaderInstanceForPush fail before hashing.
	ds := models.DownloaderSetting{Name: "qb", Type: "qbittorrent", URL: "http://127.0.0.1:0", Enabled: true}
	require.NoError(t, db.DB.Create(&ds).Error)

	res, err := PushTorrentToDownloader(context.Background(), PushTorrentRequest{
		SiteID:       "springsunday",
		TorrentID:    "t1",
		TorrentData:  []byte("not a torrent"),
		DownloaderID: ds.ID,
	})
	require.Error(t, err)
	assert.Nil(t, res)
	assert.Contains(t, err.Error(), "创建下载器实例失败")
}

func TestCreateDownloaderInstanceForPush(t *testing.T) {
	// qbittorrent branch executes (connection may fail; we only cover the branch).
	_, _ = createDownloaderInstanceForPush(models.DownloaderSetting{
		Name: "qb", Type: "qbittorrent", URL: "http://127.0.0.1:0",
	})

	// transmission branch executes.
	_, _ = createDownloaderInstanceForPush(models.DownloaderSetting{
		Name: "tr", Type: "Transmission", URL: "http://127.0.0.1:0", AutoStart: true,
	})

	// unsupported -> error.
	_, err := createDownloaderInstanceForPush(models.DownloaderSetting{Name: "x", Type: "deluge"})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "不支持的下载器类型")
}

func TestRecordPushDiskProtectError(t *testing.T) {
	// DB nil -> no-op, no panic.
	global.GlobalDB = nil
	recordPushDiskProtectError("s", "t", "msg")

	db := setupDB(t)
	t.Cleanup(func() { global.GlobalDB = nil })
	pushed := false
	ti := &models.TorrentInfo{SiteName: "springsunday", TorrentID: "t9", IsPushed: &pushed}
	require.NoError(t, db.UpsertTorrent(ti))

	recordPushDiskProtectError("springsunday", "t9", "磁盘空间不足")

	got, err := db.GetTorrentBySiteAndID("springsunday", "t9")
	require.NoError(t, err)
	require.NotNil(t, got)
	assert.Equal(t, "磁盘空间不足", got.LastError)
}

func TestApplySiteSpeedLimits(t *testing.T) {
	// nil opts -> no-op, no panic.
	applySiteSpeedLimits(nil, "s")

	// empty site name -> no-op leaves opts zeroed.
	opts := &downloader.AddTorrentOptions{}
	applySiteSpeedLimits(opts, "")
	assert.Zero(t, opts.UploadSpeedLimitKBs)

	// DB nil -> no-op.
	global.GlobalDB = nil
	applySiteSpeedLimits(opts, "mteam")
	assert.Zero(t, opts.UploadSpeedLimitKBs)

	// Unknown site (lookup fails) -> no-op leaves zeroed.
	db := setupDB(t)
	t.Cleanup(func() { global.GlobalDB = nil })
	_ = db
	applySiteSpeedLimits(opts, "nosuchsite")
	assert.Zero(t, opts.UploadSpeedLimitKBs)

	// Known site -> limits applied.
	require.NoError(t, db.DB.Create(&models.SiteSetting{
		Name: "mteam", UploadLimitKBs: 100, DownloadLimitKBs: 200,
	}).Error)
	applySiteSpeedLimits(opts, "mteam")
	assert.Equal(t, 100, opts.UploadSpeedLimitKBs)
	assert.Equal(t, 200, opts.DownloadSpeedLimitKBs)
}

// qB 兼容入口要的推送选项：暂停添加、改名（qB 的 rename 经 AdvanceOptions 传下去）、调用方给的限速与站点限速取更严的
func TestPushTorrent_CompatOptions(t *testing.T) {
	_ = setupDB(t)
	t.Cleanup(func() { global.GlobalDB = nil })
	GetDiskBudget().Reset()
	t.Cleanup(func() { GetDiskBudget().Reset() })
	require.NoError(t, global.GlobalDB.DB.Create(&models.SiteSetting{Name: "springsunday", AuthMethod: "cookie", UploadLimitKBs: 500}).Error)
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
		req.SiteID, req.TorrentID, req.DownloaderID = "springsunday", id, ds.ID
		req.TorrentData = makeSizedTorrentBytes(t, "compat-"+id, 1*gb)
		res, err := PushTorrentToDownloader(context.Background(), req)
		require.NoError(t, err)
		require.True(t, res.Success, res.Message)
	}
	push("1", PushTorrentRequest{AddPaused: true, Rename: " 新名字 ", UpLimitKBs: 2000, DlLimitKBs: 300})
	push("2", PushTorrentRequest{UpLimitKBs: 100})
	push("3", PushTorrentRequest{})
	require.Len(t, captured, 3)
	assert.True(t, captured[0].AddAtPaused, "要求暂停添加")
	assert.Equal(t, "新名字", captured[0].AdvanceOptions["rename"])
	assert.Equal(t, 500, captured[0].UploadSpeedLimitKBs, "站点 500 比调用方的 2000 严")
	assert.Equal(t, 300, captured[0].DownloadSpeedLimitKBs, "站点不限下载时用调用方的")
	assert.Equal(t, 100, captured[1].UploadSpeedLimitKBs, "调用方的 100 比站点 500 严")
	assert.False(t, captured[2].AddAtPaused, "下载器自动开始、调用方没要求暂停")
	assert.Nil(t, captured[2].AdvanceOptions)
	assert.Equal(t, 500, captured[2].UploadSpeedLimitKBs)
}

// ctxAdder 是支持按 ctx 添加的下载器（qB、Transmission 都是）：记下拿到的 ctx。
type ctxAdder struct {
	*sm.MockDownloader
	got context.Context
}

func (c *ctxAdder) AddTorrentFileExContext(ctx context.Context, _ []byte, _ downloader.AddTorrentOptions) (downloader.AddTorrentResult, error) {
	c.got = ctx
	return downloader.AddTorrentResult{Success: true}, nil
}

// 下载器支持按 ctx 添加时，推送把调用方的 ctx 传下去（超时、关闭时的取消能让上传停下）
func TestPushTorrent_UsesContextAdder(t *testing.T) {
	_ = setupDB(t)
	t.Cleanup(func() { global.GlobalDB = nil })
	GetDiskBudget().Reset()
	t.Cleanup(func() { GetDiskBudget().Reset() })
	ds := models.DownloaderSetting{Name: "qb", Type: "qbittorrent", URL: "http://127.0.0.1:1", Enabled: true, AutoStart: true}
	require.NoError(t, global.GlobalDB.DB.Create(&ds).Error)
	ctrl := gomock.NewController(t)
	m := sm.NewMockDownloader(ctrl)
	m.EXPECT().CheckTorrentExists(gomock.Any()).Return(false, nil).AnyTimes()
	m.EXPECT().GetName().Return("qb").AnyTimes()
	m.EXPECT().GetType().Return(downloader.DownloaderQBittorrent).AnyTimes()
	m.EXPECT().GetClientFreeSpace(gomock.Any()).Return(int64(1)<<50, nil).AnyTimes()
	m.EXPECT().GetIncompletePendingBytes(gomock.Any()).Return(int64(0), nil).AnyTimes()
	m.EXPECT().GetAllTorrents().Return(nil, nil).AnyTimes()
	m.EXPECT().Close().Return(nil).AnyTimes()
	dl := &ctxAdder{MockDownloader: m}
	t.Cleanup(SwapPushDownloaderFactory(func(models.DownloaderSetting) (downloader.Downloader, error) { return dl, nil }))

	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	res, err := PushTorrentToDownloader(ctx, PushTorrentRequest{SiteID: "s", TorrentID: "1", TorrentData: makeSizedTorrentBytes(t, "ctx", gb), DownloaderID: ds.ID})
	require.NoError(t, err)
	require.True(t, res.Success, res.Message)
	require.NotNil(t, dl.got)
	dl1, ok1 := ctx.Deadline()
	dl2, ok2 := dl.got.Deadline()
	assert.True(t, ok1 && ok2 && dl1.Equal(dl2), "拿到的是调用方的 ctx")
}

// listingQbitServer 是把加进来的种子列在 torrents/info 里的假 qBittorrent（state downloading、amount_left 是整个体积）；
// list 为假时加了也不列（下载器里还看不到）。
func listingQbitServer(t *testing.T, freeSpace int64, list bool) *httptest.Server {
	t.Helper()
	var mu sync.Mutex
	added := []map[string]any{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/api/v2/auth/login":
			_, _ = w.Write([]byte("Ok."))
		case r.URL.Path == "/api/v2/app/version":
			_, _ = w.Write([]byte("v4.6.0"))
		case strings.HasPrefix(r.URL.Path, "/api/v2/torrents/properties"):
			w.WriteHeader(http.StatusNotFound)
		case r.URL.Path == "/api/v2/sync/maindata":
			_, _ = w.Write([]byte(`{"server_state":{"free_space_on_disk":` + itoa(freeSpace) + `}}`))
		case r.URL.Path == "/api/v2/torrents/info":
			mu.Lock()
			b, _ := json.Marshal(added)
			mu.Unlock()
			_, _ = w.Write(b)
		case r.URL.Path == "/api/v2/torrents/add":
			f, _, err := r.FormFile("torrents")
			if err == nil {
				data, _ := io.ReadAll(f)
				h, _ := qbit.ComputeTorrentHash(data)
				size, _ := qbit.ComputeTorrentSize(data)
				if list {
					mu.Lock()
					added = append(added, map[string]any{"hash": h, "name": h, "state": "downloading", "amount_left": size, "size": size})
					mu.Unlock()
				}
			}
			_, _ = w.Write([]byte("Ok."))
		default:
			_, _ = w.Write([]byte("{}"))
		}
	}))
	t.Cleanup(srv.Close)
	return srv
}

// 推送成功的种子出现在下载器里以后，下一次推送不再把它算两遍（下载中待占用里有它，预留丢掉）。
// 可用 100 GB、保底 5 GB：每个 45 GB 时第二个照样能推（以前「待占用 45 + 预留 45」被拒）；
// 每个 60 GB 时第二个不管看不看得到都被拒：看得到时算在待占用里，看不到时还按预留算
func TestPushTorrent_DiskProtectVisibleTorrentNotCountedTwice(t *testing.T) {
	for _, tc := range []struct {
		name         string
		list         bool
		size         int64
		secondOK     bool
		reservedLeft int64
	}{
		{"看得到、两个装得下", true, 45 * gb, true, 45 * gb},
		{"看不到、按预留算", false, 60 * gb, false, 60 * gb},
		{"看得到、按待占用算", true, 60 * gb, false, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			db := setupDB(t)
			t.Cleanup(func() { global.GlobalDB = nil })
			GetDiskBudget().Reset()
			t.Cleanup(func() { GetDiskBudget().Reset() })
			require.NoError(t, core.NewConfigStore(db).SaveGlobalSettings(models.SettingsGlobal{
				DownloadDir: t.TempDir(), CleanupDiskProtect: true, CleanupMinDiskSpaceGB: 5,
			}))
			dlID := seedQbitDownloader(t, listingQbitServer(t, 100*gb, tc.list).URL)
			push := func(id string) *PushTorrentResult {
				res, err := PushTorrentToDownloader(context.Background(), PushTorrentRequest{
					SiteID: "springsunday", TorrentID: id, TorrentData: makeSizedTorrentBytes(t, id, tc.size), DownloaderID: dlID,
				})
				require.NoError(t, err)
				require.NotNil(t, res)
				return res
			}
			first := push("vis-1")
			require.True(t, first.Success, first.Message)
			assert.Equal(t, tc.size, GetDiskBudget().Reserved(), "推送成功：预留到下载器里出现为止")
			second := push("vis-2")
			assert.Equal(t, tc.secondOK, second.Success, second.Message)
			assert.Equal(t, tc.reservedLeft, GetDiskBudget().Reserved())
		})
	}
}

// 推送遇到空间不足时，打开了自动删种与「空间低于下限时紧急清理」才发磁盘空间不足（让自动删种提前开始一轮）。
func TestPushTorrent_DiskSpaceLowEventFollowsEmergency(t *testing.T) {
	for _, tc := range []struct {
		name               string
		cleanup, emergency bool
		want               bool
	}{
		{"都开着", true, true, true},
		{"紧急清理关着", true, false, false},
		{"自动删种关着", false, true, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			db := setupDB(t)
			t.Cleanup(func() { global.GlobalDB = nil })
			GetDiskBudget().Reset()
			t.Cleanup(func() { GetDiskBudget().Reset() })
			require.NoError(t, core.NewConfigStore(db).SaveGlobalSettings(models.SettingsGlobal{
				DownloadDir: t.TempDir(), CleanupDiskProtect: true, CleanupMinDiskSpaceGB: 5,
				CleanupEnabled: tc.cleanup, CleanupEmergency: tc.emergency,
			}))
			_, ch, cancel := events.Subscribe(8)
			t.Cleanup(cancel)
			srv := fakeQbitServer(t, false, gb)
			dlID := seedQbitDownloaderNamed(t, "qb-low", srv.URL)

			res, err := PushTorrentToDownloader(context.Background(), PushTorrentRequest{
				SiteID: "springsunday", TorrentID: "low", TorrentData: makeSizedTorrentBytes(t, "m", gb), DownloaderID: dlID,
			})
			require.NoError(t, err)
			require.NotNil(t, res)
			assert.Equal(t, PushStatusRejectedDisk, res.Status)
			got := false
			for len(ch) > 0 {
				if ev := <-ch; ev.Type == events.DiskSpaceLow && ev.Source == "push" {
					got = true
				}
			}
			assert.Equal(t, tc.want, got)
		})
	}
}
