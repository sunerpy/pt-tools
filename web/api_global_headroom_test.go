package web

import (
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/sunerpy/pt-tools/core"
	"github.com/sunerpy/pt-tools/global"
	"github.com/sunerpy/pt-tools/models"
)

// 刷流额外保留空间：没带时不改（别的保存全局设置的入口不会把它清成 0），带了才改，显式 0 保留，超出范围拒绝。
func TestAPIGlobal_BrushDiskHeadroom(t *testing.T) {
	srv := setupServer(t)
	require.NoError(t, srv.store.SaveGlobalSettings(models.SettingsGlobal{DownloadDir: t.TempDir()}))
	got, err := srv.store.GetGlobalSettings()
	require.NoError(t, err)
	assert.Equal(t, models.DefaultBrushDiskHeadroomGB, got.BrushDiskHeadroomGB, "空库第一次保存用默认 30 GB")

	base := func(extra map[string]any) map[string]any {
		m := map[string]any{"default_interval_minutes": 20, "download_dir": t.TempDir(), "cleanup_min_disk_space_gb": 50}
		for k, v := range extra {
			m[k] = v
		}
		return m
	}
	w := postGlobal(t, srv, base(map[string]any{"brush_disk_headroom_gb": 45}))
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	got, err = srv.store.GetGlobalSettings()
	require.NoError(t, err)
	assert.InDelta(t, 45, got.BrushDiskHeadroomGB, 0.001)

	w = postGlobal(t, srv, base(nil))
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	got, err = srv.store.GetGlobalSettings()
	require.NoError(t, err)
	assert.InDelta(t, 45, got.BrushDiskHeadroomGB, 0.001, "没带时不改")

	w = postGlobal(t, srv, base(map[string]any{"brush_disk_headroom_gb": 0}))
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	got, err = srv.store.GetGlobalSettings()
	require.NoError(t, err)
	assert.Zero(t, got.BrushDiskHeadroomGB, "显式 0 是不留")

	for _, bad := range []any{-1, 10001} {
		w = postGlobal(t, srv, base(map[string]any{"brush_disk_headroom_gb": bad}))
		assert.Equal(t, http.StatusBadRequest, w.Code, "值 %v", bad)
		assert.Contains(t, w.Body.String(), "刷流额外保留空间要在 0 到 10000 GB 之间")
	}
	got, err = srv.store.GetGlobalSettings()
	require.NoError(t, err)
	assert.Zero(t, got.BrushDiskHeadroomGB, "拒绝的保存不改")
}

// 空库第一次保存：没带用默认 30，显式 0 也要存成 0（列的默认值是 30，GORM 建行时会把零值换掉）。
func TestSaveGlobalSettings_BrushHeadroomOnInsert(t *testing.T) {
	srv := setupServer(t)
	store := core.NewConfigStore(global.GlobalDB)
	for _, tc := range []struct {
		name  string
		patch *core.GlobalSettingsPatch
		want  float64
	}{
		{"没有 patch", nil, models.DefaultBrushDiskHeadroomGB},
		{"patch 没带", &core.GlobalSettingsPatch{}, models.DefaultBrushDiskHeadroomGB},
		{"显式 0", &core.GlobalSettingsPatch{BrushDiskHeadroomGB: new(float64)}, 0},
		{"显式 12", &core.GlobalSettingsPatch{BrushDiskHeadroomGB: func() *float64 { v := 12.0; return &v }()}, 12},
	} {
		t.Run(tc.name, func(t *testing.T) {
			require.NoError(t, global.GlobalDB.DB.Where("1 = 1").Delete(&models.SettingsGlobal{}).Error)
			require.NoError(t, store.SaveGlobalSettingsWithPatch(models.SettingsGlobal{DownloadDir: t.TempDir(), BrushDiskHeadroomGB: 99}, tc.patch))
			got, err := srv.store.GetGlobalSettings()
			require.NoError(t, err)
			assert.InDelta(t, tc.want, got.BrushDiskHeadroomGB, 0.001, "gs 里带的 99 不算，只认 patch")
		})
	}
}
