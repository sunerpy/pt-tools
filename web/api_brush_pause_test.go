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
	"github.com/sunerpy/pt-tools/internal/schedule"
	"github.com/sunerpy/pt-tools/models"
)

// #932 P1：停刷日期与「不加种的时段里没下完的种子」：规整、没带时保留、空数组清空、写错回 400，视图给状态
func TestBrushAPI_PauseDates(t *testing.T) {
	_, mux, ds := newBrushServer(t)
	w := serveAuthed(mux, http.MethodPost, "/api/brush/tasks", brushBody("过节不刷", ds.ID, func(m map[string]any) {
		m["pause_dates"] = []map[string]any{{"from": "2027-02-10 ", "to": "2027-02-12"}, {"from": "2026-12-24", "to": "2026-12-26"}}
		m["off_hours_incomplete"] = " Remove "
	}))
	require.Equal(t, http.StatusCreated, w.Code, w.Body.String())
	var created BrushTaskView
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &created))
	assert.Equal(t, models.BrushPauseDates{{From: "2026-12-24", To: "2026-12-26"}, {From: "2027-02-10", To: "2027-02-12"}}, created.PauseDates, "去空白、按开始日期排")
	assert.Equal(t, models.BrushOffHoursRemove, created.OffHoursIncomplete)
	require.NotNil(t, created.RunWindowState, "有停刷日期时给当前状态")

	path := fmt.Sprintf("/api/brush/tasks/%d", created.ID)
	get := func() BrushTaskView {
		t.Helper()
		rec := serveAuthed(mux, http.MethodGet, path, "")
		require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
		var v BrushTaskView
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &v))
		return v
	}

	// 旧页面保存（没有这两项）：都还在
	w = serveAuthed(mux, http.MethodPut, path, brushBody("过节不刷", ds.ID, func(m map[string]any) { m["interval_min"] = 20 }))
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	got := get()
	assert.Equal(t, created.PauseDates, got.PauseDates)
	assert.Equal(t, models.BrushOffHoursRemove, got.OffHoursIncomplete)

	// 空数组清空、空串是继续下载
	w = serveAuthed(mux, http.MethodPut, path, brushBody("过节不刷", ds.ID, func(m map[string]any) {
		m["pause_dates"] = []any{}
		m["off_hours_incomplete"] = ""
	}))
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	got = get()
	assert.Empty(t, got.PauseDates)
	assert.Empty(t, got.OffHoursIncomplete)
	assert.Nil(t, got.RunWindowState, "没有时段与停刷日期时不给状态")

	many := make([]schedule.DateRange, schedule.MaxDateRanges+1)
	for i := range many {
		many[i] = schedule.DateRange{From: "2026-12-24", To: "2026-12-24"}
	}
	for name, mod := range map[string]func(map[string]any){
		"日期写错": func(m map[string]any) { m["pause_dates"] = []map[string]any{{"from": "12/24", "to": "2026-12-26"}} },
		"结束早于开始": func(m map[string]any) {
			m["pause_dates"] = []map[string]any{{"from": "2026-12-26", "to": "2026-12-24"}}
		},
		"超过 20 段": func(m map[string]any) { m["pause_dates"] = many },
		"处理方式写错":  func(m map[string]any) { m["off_hours_incomplete"] = "pause-forever" },
	} {
		w = serveAuthed(mux, http.MethodPut, path, brushBody("过节不刷", ds.ID, mod))
		assert.Equal(t, http.StatusBadRequest, w.Code, "%s：%s", name, w.Body.String())
	}
}

// 网关：只改别的字段时停刷日期保留；null 是清空
func TestConfigBrushPauseDates(t *testing.T) {
	srv, _, ds := newBrushServer(t)
	srv.buildHandler()
	task := configRoundTrip(t, srv, "brush_tasks", ConfigChange{Op: "add", Values: map[string]any{
		"name": "过节不刷", "site_name": "hdsky", "downloader_id": ds.ID, "enabled": false, "interval_min": 30, "max_downloading": 2,
		"pause_dates": []any{map[string]any{"from": "2026-12-24", "to": "2026-12-26"}}, "off_hours_incomplete": "remove",
	}})
	require.NotEmpty(t, task.ID)
	task = configRoundTrip(t, srv, "brush_tasks", ConfigChange{Op: "update", ID: task.ID, Values: map[string]any{"interval_min": 15}})
	b, err := json.Marshal(task.Item["pause_dates"])
	require.NoError(t, err)
	assert.JSONEq(t, `[{"from":"2026-12-24","to":"2026-12-26"}]`, string(b))
	assert.Equal(t, "remove", task.Item["off_hours_incomplete"])

	task = configRoundTrip(t, srv, "brush_tasks", ConfigChange{Op: "update", ID: task.ID, Values: map[string]any{"pause_dates": nil, "off_hours_incomplete": nil}})
	b, err = json.Marshal(task.Item["pause_dates"])
	require.NoError(t, err)
	assert.JSONEq(t, `[]`, string(b), "null 清空了停刷日期")
	assert.Equal(t, "", task.Item["off_hours_incomplete"])
}

// App API：刷流配置带上停刷日期与处理方式（回应按合同校验）；App 整份保存时不带或带 null 都不清掉
func TestAppBrushPauseDates(t *testing.T) {
	e := newAppEnv(t)
	db := global.GlobalDB.DB
	require.NoError(t, db.AutoMigrate(&models.BrushTask{}, &models.BrushTorrent{}, &models.BrushTorrentSample{}, &models.BrushDailyStat{}, &models.BrushRun{}))
	require.NoError(t, db.Create(&models.SiteSetting{Name: "hdsky", Enabled: true, AuthMethod: "cookie", Cookie: "c=1", IsBuiltin: true}).Error)
	dl := models.DownloaderSetting{Name: "qb", Type: "qbittorrent", URL: "http://127.0.0.1:1", Enabled: true}
	require.NoError(t, db.Create(&dl).Error)
	full := e.token(apitoken.ScopeAppRead, apitoken.ScopeAppWrite)

	body := brushBody("phone-pause", dl.ID, func(m map[string]any) {
		m["pause_dates"] = []map[string]any{{"from": "2026-12-24", "to": "2026-12-26"}}
		m["off_hours_incomplete"] = "remove"
	})
	w := e.do(appReq{method: http.MethodPost, path: appPrefix + "/brush/tasks", body: body, bearer: full})
	require.Equal(t, 200, w.Code, w.Body.String())
	var got map[string]any
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &got))
	id := strconv.Itoa(int(got["id"].(float64)))
	assert.Len(t, got["pause_dates"], 1)
	assert.Equal(t, "remove", got["off_hours_incomplete"])

	w = e.do(appReq{method: http.MethodPut, path: appPrefix + "/brush/tasks/" + id, body: `{"name":"phone-pause2","interval_min":20,"pause_dates":null,"off_hours_incomplete":null}`, bearer: full})
	require.Equal(t, 200, w.Code, w.Body.String())
	var after map[string]any
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &after))
	assert.Len(t, after["pause_dates"], 1, "App 的 null 是不改")
	assert.Equal(t, "remove", after["off_hours_incomplete"])
}

// 节假日日历（#932 P2）：接口写明内置了哪几年、出自哪份通知；时段可以按日子类型选，选了类型就不能再选星期
func TestBrushAPI_CalendarAndDayTypes(t *testing.T) {
	_, mux, ds := newBrushServer(t)
	w := serveAuthed(mux, http.MethodGet, "/api/brush/calendar", "")
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	var cal BrushCalendarView
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &cal))
	assert.Equal(t, []int{2025, 2026, 2027}, cal.Years)
	require.Len(t, cal.Notices, 3)
	assert.Contains(t, cal.Notices[0].URL, "https://www.gov.cn/")

	w = serveAuthed(mux, http.MethodPost, "/api/brush/tasks", brushBody("节假日刷", ds.ID, func(m map[string]any) {
		m["run_windows"] = []map[string]any{
			{"days": []int{}, "day_type": " Workday ", "start": "17:30", "end": "02:00"},
			{"days": []int{}, "day_type": "holiday", "start": "00:00", "end": "00:00"},
		}
	}))
	require.Equal(t, http.StatusCreated, w.Code, w.Body.String())
	var created BrushTaskView
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &created))
	require.Len(t, created.RunWindows, 2)
	assert.Equal(t, "workday", created.RunWindows[0].DayType, "规整成小写")
	assert.Equal(t, "holiday", created.RunWindows[1].DayType)

	for name, win := range map[string]map[string]any{
		"类型不认识":   {"days": []int{}, "day_type": "festival", "start": "10:00", "end": "11:00"},
		"类型和星期都选": {"days": []int{6}, "day_type": "weekend", "start": "10:00", "end": "11:00"},
	} {
		w = serveAuthed(mux, http.MethodPost, "/api/brush/tasks", brushBody(name, ds.ID, func(m map[string]any) {
			m["run_windows"] = []map[string]any{win}
		}))
		assert.Equal(t, http.StatusBadRequest, w.Code, "%s：%s", name, w.Body.String())
	}
}

// App API：按日子类型的时段照合同返回（e.do 按合同校验回应），App 保存时不带时段就不变
func TestAppBrushDayTypes(t *testing.T) {
	e := newAppEnv(t)
	db := global.GlobalDB.DB
	require.NoError(t, db.AutoMigrate(&models.BrushTask{}, &models.BrushTorrent{}, &models.BrushTorrentSample{}, &models.BrushDailyStat{}, &models.BrushRun{}))
	require.NoError(t, db.Create(&models.SiteSetting{Name: "hdsky", Enabled: true, AuthMethod: "cookie", Cookie: "c=1", IsBuiltin: true}).Error)
	dl := models.DownloaderSetting{Name: "qb", Type: "qbittorrent", URL: "http://127.0.0.1:1", Enabled: true}
	require.NoError(t, db.Create(&dl).Error)
	full := e.token(apitoken.ScopeAppRead, apitoken.ScopeAppWrite)

	body := brushBody("phone-holiday", dl.ID, func(m map[string]any) {
		m["run_windows"] = []map[string]any{{"days": []int{}, "day_type": "weekend", "start": "09:00", "end": "18:00"}}
	})
	w := e.do(appReq{method: http.MethodPost, path: appPrefix + "/brush/tasks", body: body, bearer: full})
	require.Equal(t, 200, w.Code, w.Body.String())
	var got map[string]any
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &got))
	id := strconv.Itoa(int(got["id"].(float64)))
	ws := got["run_windows"].([]any)
	require.Len(t, ws, 1)
	assert.Equal(t, "weekend", ws[0].(map[string]any)["day_type"])

	w = e.do(appReq{method: http.MethodPut, path: appPrefix + "/brush/tasks/" + id, body: `{"name":"phone-holiday2","interval_min":20}`, bearer: full})
	require.Equal(t, 200, w.Code, w.Body.String())
	var after map[string]any
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &after))
	assert.Equal(t, "weekend", after["run_windows"].([]any)[0].(map[string]any)["day_type"])
}
