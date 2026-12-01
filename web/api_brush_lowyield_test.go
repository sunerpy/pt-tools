package web

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/sunerpy/pt-tools/global"
	"github.com/sunerpy/pt-tools/internal/apitoken"
	"github.com/sunerpy/pt-tools/models"
)

var lowYieldSample = []map[string]any{
	{"name": " 大包慢种 ", "window_min": 20, "max_upload_kbs": 1024, "min_size_gb": 40, "progress": "Downloading"},
	{"name": "人多", "window_min": 30, "max_upload_kbs": 50, "min_seeds": 10},
}

// #934：低收益规则组随任务保存、读回规整过的样子；没带的保存保留原来的（旧页面、旧 App），带了空数组才清空；写错回 400。
func TestBrushAPI_LowYieldRules(t *testing.T) {
	_, mux, ds := newBrushServer(t)
	w := serveAuthed(mux, http.MethodPost, "/api/brush/tasks", brushBody("低收益", ds.ID, func(m map[string]any) {
		m["low_yield_rules"] = lowYieldSample
	}))
	require.Equal(t, http.StatusCreated, w.Code, w.Body.String())
	var created BrushTaskView
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &created))
	require.Len(t, created.LowYieldRules, 2)
	assert.Equal(t, "大包慢种", created.LowYieldRules[0].Name)
	assert.Equal(t, models.BrushProgressDownloading, created.LowYieldRules[0].Progress)
	assert.Equal(t, 10, created.LowYieldRules[1].MinSeeds)

	path := fmt.Sprintf("/api/brush/tasks/%d", created.ID)
	get := func() BrushTaskView {
		t.Helper()
		rec := serveAuthed(mux, http.MethodGet, path, "")
		require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
		var v BrushTaskView
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &v))
		return v
	}

	w = serveAuthed(mux, http.MethodPut, path, brushBody("低收益", ds.ID, func(m map[string]any) { m["interval_min"] = 20 }))
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	assert.Equal(t, created.LowYieldRules, get().LowYieldRules, "没带规则组的保存不清掉它")

	w = serveAuthed(mux, http.MethodPut, path, brushBody("低收益", ds.ID, func(m map[string]any) { m["low_yield_rules"] = []any{} }))
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	assert.Contains(t, w.Body.String(), `"low_yield_rules":[]`)
	assert.Empty(t, get().LowYieldRules)

	for name, rule := range map[string]map[string]any{
		"没有平均上传": {"window_min": 20, "min_size_gb": 40},
		"时间窗太短":  {"window_min": 1, "max_upload_kbs": 10},
		"不认识的进度": {"window_min": 20, "max_upload_kbs": 10, "progress": "paused"},
	} {
		w = serveAuthed(mux, http.MethodPut, path, brushBody("低收益", ds.ID, func(m map[string]any) { m["low_yield_rules"] = []any{rule} }))
		assert.Equal(t, http.StatusBadRequest, w.Code, "%s：%s", name, w.Body.String())
	}
	six := make([]map[string]any, models.MaxBrushLowYieldRules+1)
	for i := range six {
		six[i] = map[string]any{"window_min": 20, "max_upload_kbs": 10}
	}
	w = serveAuthed(mux, http.MethodPut, path, brushBody("低收益", ds.ID, func(m map[string]any) { m["low_yield_rules"] = six }))
	assert.Equal(t, http.StatusBadRequest, w.Code)
	assert.Contains(t, w.Body.String(), "最多 5 组")
}

// 配置网关（MCP、AI 助手、App）拿列表的当前值合并改动再整份提交：只改间隔时，规则组原样保留。
func TestConfigBrushKeepsLowYieldRules(t *testing.T) {
	srv, _, ds := newBrushServer(t)
	srv.buildHandler()
	task := configRoundTrip(t, srv, "brush_tasks", ConfigChange{Op: "add", Values: map[string]any{
		"name": "低收益", "site_name": "hdsky", "downloader_id": ds.ID, "enabled": false, "interval_min": 30, "max_downloading": 2,
		"low_yield_rules": []any{map[string]any{"name": "慢种", "window_min": 30, "max_upload_kbs": 50}},
	}})
	require.NotEmpty(t, task.ID)
	task = configRoundTrip(t, srv, "brush_tasks", ConfigChange{Op: "update", ID: task.ID, Values: map[string]any{"interval_min": 15}})
	assert.Equal(t, json.Number("15"), task.Item["interval_min"])
	b, err := json.Marshal(task.Item["low_yield_rules"])
	require.NoError(t, err)
	assert.JSONEq(t, `[{"name":"慢种","window_min":30,"max_upload_kbs":50,"min_seeds":0,"min_size_gb":0,"max_size_gb":0,"progress":""}]`, string(b))
}

// App API 的刷流配置带上规则组；App 整份保存时不带也不会清掉。
func TestAppBrushLowYieldRules(t *testing.T) {
	e := newAppEnv(t)
	db := global.GlobalDB.DB
	require.NoError(t, db.AutoMigrate(&models.BrushTask{}, &models.BrushTorrent{}, &models.BrushTorrentSample{}, &models.BrushDailyStat{}, &models.BrushRun{}))
	require.NoError(t, db.Create(&models.SiteSetting{Name: "hdsky", Enabled: true, AuthMethod: "cookie", Cookie: "c=1", IsBuiltin: true}).Error)
	dl := models.DownloaderSetting{Name: "qb", Type: "qbittorrent", URL: "http://127.0.0.1:1", Enabled: true}
	require.NoError(t, db.Create(&dl).Error)
	full := e.token(apitoken.ScopeAppRead, apitoken.ScopeAppWrite)

	body := brushBody("phone-ly", dl.ID, func(m map[string]any) { m["low_yield_rules"] = lowYieldSample })
	w := e.do(appReq{method: http.MethodPost, path: appPrefix + "/brush/tasks", body: body, bearer: full})
	require.Equal(t, 200, w.Code, w.Body.String())
	var got map[string]any
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &got))
	id := strconv.Itoa(int(got["id"].(float64)))
	assert.Len(t, got["low_yield_rules"], 2)

	w = e.do(appReq{method: http.MethodPut, path: appPrefix + "/brush/tasks/" + id, body: `{"name":"phone-ly2","interval_min":20}`, bearer: full})
	require.Equal(t, 200, w.Code, w.Body.String())
	var after map[string]any
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &after))
	assert.Equal(t, "phone-ly2", after["name"])
	assert.Len(t, after["low_yield_rules"], 2, "App 没带规则组的保存不清掉它")

	// 生成的客户端没设这一项时发 null：也是不变
	w = e.do(appReq{method: http.MethodPut, path: appPrefix + "/brush/tasks/" + id, body: `{"name":"phone-ly3","interval_min":20,"low_yield_rules":null}`, bearer: full})
	require.Equal(t, 200, w.Code, w.Body.String())
	var nulled map[string]any
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &nulled))
	assert.Len(t, nulled["low_yield_rules"], 2, "null 不清掉规则组")

	// MCP 的 change_brush_task 先经 /brush/tasks/preview 预览、再经 PUT 保存：两边对 null 的说法要一样（#967 评审）
	for _, key := range []string{"low_yield_rules", "run_windows", "run_window_mode"} {
		w = e.do(appReq{
			method: http.MethodPost, path: appPrefix + "/brush/tasks/preview",
			body: `{"op":"update","id":"` + id + `","values":{"interval_min":30,"` + key + `":null}}`, bearer: full,
		})
		require.Equal(t, 200, w.Code, w.Body.String())
		var preview ConfigChangeResult
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &preview))
		for _, c := range preview.Changes {
			assert.NotEqual(t, key, c.Field, "预览里 %s 写成了改动，保存时却不改", key)
		}
	}
	w = e.do(appReq{method: http.MethodPut, path: appPrefix + "/brush/tasks/" + id, body: `{"interval_min":30,"low_yield_rules":null}`, bearer: full})
	require.Equal(t, 200, w.Code, w.Body.String())
	var saved map[string]any
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &saved))
	assert.Len(t, saved["low_yield_rules"], 2, "按预览保存：规则组保持不变")
}

// 网关里 null 是清空（预览、结果、保存的都是清空）
func TestConfigBrushNullClearsLowYieldRules(t *testing.T) {
	srv, _, ds := newBrushServer(t)
	srv.buildHandler()
	task := configRoundTrip(t, srv, "brush_tasks", ConfigChange{Op: "add", Values: map[string]any{
		"name": "低收益", "site_name": "hdsky", "downloader_id": ds.ID, "enabled": false, "interval_min": 30, "max_downloading": 2,
		"low_yield_rules": []any{map[string]any{"window_min": 30, "max_upload_kbs": 50}},
	}})
	task = configRoundTrip(t, srv, "brush_tasks", ConfigChange{Op: "update", ID: task.ID, Values: map[string]any{"low_yield_rules": nil}})
	b, err := json.Marshal(task.Item["low_yield_rules"])
	require.NoError(t, err)
	assert.JSONEq(t, `[]`, string(b))
}
