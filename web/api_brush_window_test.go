package web

import (
	"encoding/json"
	"fmt"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/sunerpy/pt-tools/internal/schedule"
	"github.com/sunerpy/pt-tools/models"
)

// #932：运行时段随任务保存、读回原样（钟点补零、星期排好）；没带这两项的保存保留原来的（旧页面、旧 App 不会清掉时段），
// 带了空数组才清空；任务视图给只读的当前状态。
func TestBrushAPI_RunWindows(t *testing.T) {
	_, mux, ds := newBrushServer(t)
	windows := []map[string]any{{"days": []int{5, 1, 2, 3, 4}, "start": "17:30", "end": "2:00"}}
	w := serveAuthed(mux, http.MethodPost, "/api/brush/tasks", brushBody("晚上刷", ds.ID, func(m map[string]any) {
		m["run_windows"], m["run_window_mode"] = windows, " Inside "
	}))
	require.Equal(t, http.StatusCreated, w.Code, w.Body.String())
	var created BrushTaskView
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &created))
	assert.Equal(t, models.BrushRunWindows{{Days: []int{1, 2, 3, 4, 5}, Start: "17:30", End: "02:00"}}, created.RunWindows)
	assert.Equal(t, models.BrushWindowInside, created.RunWindowMode)
	require.NotNil(t, created.RunWindowState, "有时段时给当前状态")
	assert.NotNil(t, created.RunWindowState.NextChange)
	if !created.RunWindowState.CanAdd {
		assert.Contains(t, created.RunWindowState.Reason, "暂停加种")
	}

	path := fmt.Sprintf("/api/brush/tasks/%d", created.ID)
	get := func() BrushTaskView {
		t.Helper()
		rec := serveAuthed(mux, http.MethodGet, path, "")
		require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
		var v BrushTaskView
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &v))
		return v
	}

	// 旧页面保存（没有这两项）：时段与模式都还在
	w = serveAuthed(mux, http.MethodPut, path, brushBody("晚上刷", ds.ID, func(m map[string]any) { m["interval_min"] = 20 }))
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	got := get()
	assert.Equal(t, 20, got.IntervalMin)
	assert.Equal(t, created.RunWindows, got.RunWindows, "没带时段的保存不清掉时段")
	assert.Equal(t, models.BrushWindowInside, got.RunWindowMode)

	// 带了空数组：清空，视图里是 []、没有状态
	w = serveAuthed(mux, http.MethodPut, path, brushBody("晚上刷", ds.ID, func(m map[string]any) { m["run_windows"] = []any{} }))
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	assert.Contains(t, w.Body.String(), `"run_windows":[]`)
	got = get()
	assert.Empty(t, got.RunWindows)
	assert.Nil(t, got.RunWindowState, "没有时段时不给状态")

	for name, mod := range map[string]func(map[string]any){
		"时段写错": func(m map[string]any) { m["run_windows"] = []map[string]any{{"start": "25:00", "end": "02:00"}} },
		"星期写错": func(m map[string]any) {
			m["run_windows"] = []map[string]any{{"days": []int{7}, "start": "17:30", "end": "02:00"}}
		},
		"模式写错": func(m map[string]any) { m["run_window_mode"] = "always" },
	} {
		w = serveAuthed(mux, http.MethodPut, path, brushBody("晚上刷", ds.ID, mod))
		assert.Equal(t, http.StatusBadRequest, w.Code, "%s：%s", name, w.Body.String())
	}
	many := make([]schedule.Window, schedule.MaxWindows+1)
	for i := range many {
		many[i] = schedule.Window{Start: "10:00", End: "11:00"}
	}
	w = serveAuthed(mux, http.MethodPut, path, brushBody("晚上刷", ds.ID, func(m map[string]any) { m["run_windows"] = many }))
	assert.Equal(t, http.StatusBadRequest, w.Code)
	assert.Contains(t, w.Body.String(), "最多 14 段")
}

// 配置网关（MCP、AI 助手、App）拿列表的当前值合并改动再整份提交：只改间隔时，时段原样保留。
func TestConfigBrushKeepsRunWindows(t *testing.T) {
	srv, _, ds := newBrushServer(t)
	srv.buildHandler()
	task := configRoundTrip(t, srv, "brush_tasks", ConfigChange{Op: "add", Values: map[string]any{
		"name": "晚上刷", "site_name": "hdsky", "downloader_id": ds.ID, "enabled": false, "interval_min": 30, "max_downloading": 2,
		"run_windows": []any{map[string]any{"days": []any{6, 0}, "start": "09:00", "end": "23:00"}}, "run_window_mode": "outside",
	}})
	require.NotEmpty(t, task.ID)
	task = configRoundTrip(t, srv, "brush_tasks", ConfigChange{Op: "update", ID: task.ID, Values: map[string]any{"interval_min": 15}})
	assert.Equal(t, json.Number("15"), task.Item["interval_min"])
	b, err := json.Marshal(task.Item["run_windows"])
	require.NoError(t, err)
	assert.JSONEq(t, `[{"days":[0,6],"start":"09:00","end":"23:00"}]`, string(b))
	assert.Equal(t, "outside", task.Item["run_window_mode"])
}

// 网关里 null 是清空：预览和结果写的清空，保存的也是清空（接口本身把 null 当成保留原值，网关先换成清空的写法）
func TestConfigBrushNullClearsRunWindows(t *testing.T) {
	srv, _, ds := newBrushServer(t)
	srv.buildHandler()
	task := configRoundTrip(t, srv, "brush_tasks", ConfigChange{Op: "add", Values: map[string]any{
		"name": "晚上刷", "site_name": "hdsky", "downloader_id": ds.ID, "enabled": false, "interval_min": 30, "max_downloading": 2,
		"run_windows": []any{map[string]any{"days": []any{1}, "start": "17:30", "end": "02:00"}}, "run_window_mode": "outside",
	}})
	require.NotEmpty(t, task.ID)
	task = configRoundTrip(t, srv, "brush_tasks", ConfigChange{Op: "update", ID: task.ID, Values: map[string]any{"run_windows": nil, "run_window_mode": nil}})
	b, err := json.Marshal(task.Item["run_windows"])
	require.NoError(t, err)
	assert.JSONEq(t, `[]`, string(b), "null 清空了时段")
	assert.Equal(t, "", task.Item["run_window_mode"])
}
