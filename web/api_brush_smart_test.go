package web

import (
	"encoding/json"
	"fmt"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// 择优刷流随任务保存：打开时没填的两个数按默认值（24 小时、50 MB/GB·h）存；没设任务总体积上限时不能打开；
// 没带这三项的保存保留原来的；数值超出范围回 400。
func TestBrushAPI_SmartReplace(t *testing.T) {
	_, mux, ds := newBrushServer(t)
	w := serveAuthed(mux, http.MethodPost, "/api/brush/tasks", brushBody("择优", ds.ID, func(m map[string]any) {
		m["smart_replace"] = true
	}))
	require.Equal(t, http.StatusBadRequest, w.Code, w.Body.String())
	assert.Contains(t, w.Body.String(), "任务总体积")

	w = serveAuthed(mux, http.MethodPost, "/api/brush/tasks", brushBody("择优", ds.ID, func(m map[string]any) {
		m["smart_replace"], m["max_total_size_gb"] = true, 500
	}))
	require.Equal(t, http.StatusCreated, w.Code, w.Body.String())
	var created BrushTaskView
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &created))
	assert.True(t, created.SmartReplace)
	assert.InDelta(t, 24, created.SmartMinKeepH, 0)
	assert.InDelta(t, 50, created.SmartMaxMBPerGBH, 0)

	path := fmt.Sprintf("/api/brush/tasks/%d", created.ID)
	w = serveAuthed(mux, http.MethodPut, path, brushBody("择优", ds.ID, func(m map[string]any) {
		m["max_total_size_gb"], m["smart_min_keep_h"], m["smart_max_mb_per_gb_h"] = 500, 48, 20
	}))
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	var got BrushTaskView
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &got))
	assert.True(t, got.SmartReplace, "没带开关的保存保留原来的")
	assert.InDelta(t, 48, got.SmartMinKeepH, 0)
	assert.InDelta(t, 20, got.SmartMaxMBPerGBH, 0)

	w = serveAuthed(mux, http.MethodPut, path, brushBody("择优", ds.ID, func(m map[string]any) {
		m["max_total_size_gb"] = 0
	}))
	assert.Equal(t, http.StatusBadRequest, w.Code, "开着择优刷流时去掉总体积上限：%s", w.Body.String())

	for name, mod := range map[string]func(map[string]any){
		"做种时长为负": func(m map[string]any) { m["smart_min_keep_h"] = -1 },
		"做种时长太长": func(m map[string]any) { m["smart_min_keep_h"] = 721 },
		"效率为负":   func(m map[string]any) { m["smart_max_mb_per_gb_h"] = -5 },
	} {
		w = serveAuthed(mux, http.MethodPut, path, brushBody("择优", ds.ID, func(m map[string]any) {
			m["max_total_size_gb"] = 500
			mod(m)
		}))
		assert.Equal(t, http.StatusBadRequest, w.Code, "%s：%s", name, w.Body.String())
	}

	w = serveAuthed(mux, http.MethodPut, path, brushBody("择优", ds.ID, func(m map[string]any) {
		m["smart_replace"], m["max_total_size_gb"] = false, 0
	}))
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &got))
	assert.False(t, got.SmartReplace, "关掉以后可以去掉总体积上限")
}
