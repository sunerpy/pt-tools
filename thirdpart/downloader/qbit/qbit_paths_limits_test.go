package qbit

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/sunerpy/pt-tools/thirdpart/downloader"
)

// sync/maindata 的 server_state 在任何版本里都没有 default_save_path；默认保存路径在 app/preferences 的 save_path。
// 媒体库「手动整理」的目录选择器靠 GetDiskInfo().Path 列出下载器的默认保存路径。
func TestQbitGetDiskInfo_PathFromPreferences(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/v2/sync/maindata":
			_, _ = w.Write([]byte(`{"server_state":{"free_space_on_disk":4096,"dl_info_speed":0}}`))
		case "/api/v2/app/preferences":
			_, _ = w.Write([]byte(`{"save_path":"/downloads/","temp_path":"/downloads/temp/"}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	info, err := coverageTestClient(srv.URL, false).GetDiskInfo()
	require.NoError(t, err)
	assert.Equal(t, int64(4096), info.FreeSpace)
	assert.Equal(t, "/downloads/", info.Path)
}

// 读不到 app/preferences 时只是没有路径：剩余空间照样返回（按卷紧急清理会跳过）。
func TestQbitGetDiskInfo_PreferencesFailureKeepsFreeSpace(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/v2/sync/maindata" {
			_, _ = w.Write([]byte(`{"server_state":{"free_space_on_disk":4096}}`))
			return
		}
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer srv.Close()

	info, err := coverageTestClient(srv.URL, false).GetDiskInfo()
	require.NoError(t, err)
	assert.Equal(t, int64(4096), info.FreeSpace)
	assert.Empty(t, info.Path)
}

// transfer/downloadLimit、uploadLimit 回的是当前生效的限速（0 不限）；speedLimitsMode 只是备用限速的开关。
// 只设了全局限速、没开备用限速时也算限了速（qB 兼容入口据 LimitEnabled 报 dl_rate_limit/up_rate_limit）。
func TestQbitGetSpeedLimit_EnabledFollowsEffectiveLimits(t *testing.T) {
	cases := []struct {
		name, mode, dl, ul string
		want               downloader.SpeedLimit
	}{
		{"只设全局下载限速", "0", "1024000", "0", downloader.SpeedLimit{DownloadLimit: 1024000, LimitEnabled: true}},
		{"只设全局上传限速", "0", "0", "512000", downloader.SpeedLimit{UploadLimit: 512000, LimitEnabled: true}},
		{"开着备用限速但备用不限", "1", "0", "0", downloader.SpeedLimit{}},
		{"开着备用限速", "1", "2048", "4096", downloader.SpeedLimit{DownloadLimit: 2048, UploadLimit: 4096, LimitEnabled: true}},
		{"都不限", "0", "0", "0", downloader.SpeedLimit{}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				switch r.URL.Path {
				case "/api/v2/transfer/speedLimitsMode":
					_, _ = w.Write([]byte(tc.mode))
				case "/api/v2/transfer/downloadLimit":
					_, _ = w.Write([]byte(tc.dl))
				case "/api/v2/transfer/uploadLimit":
					_, _ = w.Write([]byte(tc.ul))
				default:
					w.WriteHeader(http.StatusNotFound)
				}
			}))
			defer srv.Close()

			got, err := coverageTestClient(srv.URL, false).GetSpeedLimit()
			require.NoError(t, err)
			assert.Equal(t, tc.want, got)
		})
	}
}

// SetSpeedLimit 的 LimitEnabled 仍然对应备用限速开关：按 speedLimitsMode 判断要不要切换，不受 GetSpeedLimit 的含义影响。
func TestQbitSetSpeedLimit_TogglesByAltModeOnly(t *testing.T) {
	var toggled bool
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/v2/transfer/speedLimitsMode":
			_, _ = w.Write([]byte("0"))
		case "/api/v2/transfer/downloadLimit", "/api/v2/transfer/uploadLimit":
			_, _ = w.Write([]byte("1024")) // 全局限速生效中
		case "/api/v2/transfer/toggleSpeedLimitsMode":
			toggled = true
		default:
			w.WriteHeader(http.StatusOK)
		}
	}))
	defer srv.Close()

	require.NoError(t, coverageTestClient(srv.URL, false).SetSpeedLimit(downloader.SpeedLimit{DownloadLimit: 1024, UploadLimit: 1024}))
	assert.False(t, toggled, "备用限速本来就关着，不用切换")
}

// 默认盘的可用空间用于紧急清理。响应缺失、异常和真实的 0 字节必须分开。
func TestQbitGetDiskInfo_UnknownSpaceIsNotZero(t *testing.T) {
	for _, tc := range []struct {
		value string
		valid bool
		want  int64
	}{
		{"", false, 0},
		{"null", false, 0},
		{"-1", false, 0},
		{"1.5", false, 0},
		{`"bad"`, false, 0},
		{"0", true, 0},
		{"9007199254740993", true, 9007199254740993},
	} {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == "/api/v2/app/preferences" {
				_, _ = w.Write([]byte(`{"save_path":"/d"}`))
				return
			}
			field := ""
			if tc.value != "" {
				field = `"free_space_on_disk":` + tc.value
			}
			_, _ = w.Write([]byte(`{"server_state":{` + field + "}}"))
		}))
		info, err := coverageTestClient(srv.URL, false).GetDiskInfo()
		srv.Close()
		if !tc.valid {
			assert.Error(t, err, tc.value)
			continue
		}
		require.NoError(t, err, tc.value)
		assert.Equal(t, tc.want, info.FreeSpace)
	}
}
