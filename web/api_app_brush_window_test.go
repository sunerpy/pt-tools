package web

import (
	"encoding/json"
	"net/http"
	"strconv"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/sunerpy/pt-tools/global"
	"github.com/sunerpy/pt-tools/internal/apitoken"
	"github.com/sunerpy/pt-tools/models"
)

// #932：App API 的刷流配置带运行时段；App 整份保存时不带时段也不会清掉；任务列表写明暂停加种。
func TestAppBrushRunWindows(t *testing.T) {
	e := newAppEnv(t)
	db := global.GlobalDB.DB
	require.NoError(t, db.AutoMigrate(&models.BrushTask{}, &models.BrushTorrent{}, &models.BrushTorrentSample{}, &models.BrushDailyStat{}, &models.BrushRun{}))
	require.NoError(t, db.Create(&models.SiteSetting{Name: "hdsky", Enabled: true, AuthMethod: "cookie", Cookie: "c=1", IsBuiltin: true}).Error)
	dl := models.DownloaderSetting{Name: "qb", Type: "qbittorrent", URL: "http://127.0.0.1:1", Enabled: true}
	require.NoError(t, db.Create(&dl).Error)
	read := e.token(apitoken.ScopeAppRead)
	full := e.token(apitoken.ScopeAppRead, apitoken.ScopeAppWrite)

	// 每天的时段占满全天、模式是时段内不加种：任何时候都暂停加种
	body := brushBody("phone", dl.ID, func(m map[string]any) {
		m["enabled"] = true
		m["run_windows"] = []map[string]any{{"days": []int{}, "start": "00:00", "end": "00:00"}}
		m["run_window_mode"] = "outside"
	})
	w := e.do(appReq{method: http.MethodPost, path: appPrefix + "/brush/tasks", body: body, bearer: full})
	require.Equal(t, 200, w.Code, w.Body.String())
	var got map[string]any
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &got))
	id := strconv.Itoa(int(got["id"].(float64)))
	b, err := json.Marshal(got["run_windows"])
	require.NoError(t, err)
	assert.JSONEq(t, `[{"days":[],"start":"00:00","end":"00:00"}]`, string(b))
	assert.Equal(t, "outside", got["run_window_mode"])

	// App 的编辑页整份保存、没带时段：时段还在
	w = e.do(appReq{method: http.MethodPut, path: appPrefix + "/brush/tasks/" + id, body: `{"name":"phone2","interval_min":20}`, bearer: full})
	require.Equal(t, 200, w.Code, w.Body.String())
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &got))
	assert.Equal(t, "phone2", got["name"])
	assert.Equal(t, "outside", got["run_window_mode"])
	assert.Len(t, got["run_windows"], 1)

	w = e.do(appReq{method: http.MethodGet, path: appPrefix + "/brush/tasks", bearer: read})
	require.Equal(t, 200, w.Code, w.Body.String())
	var list []AppBrushTask
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &list))
	require.Len(t, list, 1)
	assert.Equal(t, "暂停加种：运行时段里没有能加种的时间", list[0].AddPaused)

	// 任务关着时不写暂停加种
	w = e.do(appReq{method: http.MethodPost, path: appPrefix + "/brush/tasks/" + id + "/status", body: `{"enabled":false}`, bearer: full})
	require.Equal(t, 200, w.Code, w.Body.String())
	w = e.do(appReq{method: http.MethodGet, path: appPrefix + "/brush/tasks", bearer: read})
	var off []AppBrushTask // 新的变量：解到旧切片里时，没出现的字段会留着上一次的值
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &off))
	require.Len(t, off, 1)
	assert.False(t, off[0].Enabled)
	assert.Empty(t, off[0].AddPaused)
}
