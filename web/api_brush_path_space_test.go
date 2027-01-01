package web

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/sunerpy/pt-tools/global"
	ptinternal "github.com/sunerpy/pt-tools/internal"
	"github.com/sunerpy/pt-tools/internal/apitoken"
	"github.com/sunerpy/pt-tools/models"
	"github.com/sunerpy/pt-tools/scheduler"
	"github.com/sunerpy/pt-tools/thirdpart/downloader"
)

type pathSpaceDL struct {
	*fakeDownloader
	checked     []string
	duringProbe func()
	fail        bool
}

func (d *pathSpaceDL) GetFreeSpaceAtPath(_ context.Context, path string) (int64, error) {
	d.checked = append(d.checked, path)
	if d.duringProbe != nil {
		d.duringProbe()
	}
	if d.fail {
		return 0, errors.New("https://private.invalid/?passkey=secret")
	}
	return 150 << 30, nil
}

func (d *pathSpaceDL) PathPendingSnapshot(context.Context) (downloader.PendingSnapshot, error) {
	return downloader.PendingSnapshot{}, nil
}

func newPathSpaceRig(t *testing.T) (*Server, *http.ServeMux, models.DownloaderSetting, *pathSpaceDL) {
	t.Helper()
	srv, mux, ds := newBrushServer(t)
	ptinternal.GetDiskBudget().Reset()
	t.Cleanup(ptinternal.GetDiskBudget().Reset)
	db := global.GlobalDB.DB
	require.NoError(t, db.AutoMigrate(&models.DownloaderDirectory{}))
	require.NoError(t, db.Create(&models.SettingsGlobal{CleanupDiskProtect: true, CleanupMinDiskSpaceGB: 50, BrushDiskHeadroomGB: 30}).Error)
	dl := &pathSpaceDL{fakeDownloader: &fakeDownloader{name: ds.Name, dlType: downloader.DownloaderQBittorrent}}
	dm := srv.mgr.GetDownloaderManager()
	dm.RegisterFactory(downloader.DownloaderQBittorrent, func(downloader.DownloaderConfig, string) (downloader.Downloader, error) { return dl, nil })
	require.NoError(t, dm.RegisterConfig(ds.Name, downloader.NewGenericConfig(downloader.DownloaderQBittorrent, ds.URL, "u", "p", true), true))
	return srv, mux, ds, dl
}

func TestBrushPathSpaceSessionOnly(t *testing.T) {
	_, mux, ds, dl := newPathSpaceRig(t)
	ep := "/api/brush/path-space"
	body := fmt.Sprintf(`{"downloader_id":%d,"save_path":" /medias/brush "}`, ds.ID)
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, httptest.NewRequest(http.MethodPost, ep, strings.NewReader(body)))
	assert.Equal(t, http.StatusUnauthorized, w.Code)
	assert.Equal(t, http.StatusMethodNotAllowed, serveAuthed(mux, http.MethodGet, ep, "").Code)
	for _, bad := range []string{
		"{", body + " {}", `{"downloader_id":1,"save_path":"/media","extra":"x"}`,
		`{"downloader_id":1,"save_path":"relative"}`, `{"downloader_id":0,"save_path":"/data"}`,
		`{"downloader_id":1,"save_path":"/a/../b"}`, `{"downloader_id":101,"save_path":"/data"}`,
	} {
		assert.Equal(t, http.StatusBadRequest, serveAuthed(mux, http.MethodPost, ep, bad).Code, bad)
	}
	assert.Empty(t, dl.checked)
	w = serveAuthed(mux, http.MethodPost, ep, body)
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	assert.JSONEq(t, `{"free_bytes":161061273600,"pending_bytes":0,"reserved_bytes":0,"floor_bytes":85899345920,"available_bytes":75161927680,"volume_group":""}`, w.Body.String())
	assert.Equal(t, []string{"/medias/brush"}, dl.checked)
	dl.fail = true
	w = serveAuthed(mux, http.MethodPost, ep, body)
	assert.Equal(t, http.StatusBadGateway, w.Code)
	assert.NotContains(t, w.Body.String(), "secret")
	assert.NotContains(t, w.Body.String(), "private.invalid")
	require.NoError(t, global.GlobalDB.DB.Model(&ds).Update("enabled", false).Error)
	assert.Equal(t, http.StatusBadRequest, serveAuthed(mux, http.MethodPost, ep, body).Code)
}

func TestBrushPathSpaceCRUD(t *testing.T) {
	_, mux, ds, dl := newPathSpaceRig(t)
	ep := "/api/brush/tasks"
	body := func(path string, flag any, enabled bool) string {
		return brushBody("多卷", ds.ID, func(m map[string]any) {
			m["save_path"] = path
			m["enabled"] = enabled
			if flag != nil {
				m["path_space"] = flag
			}
		})
	}
	for _, bad := range []string{"", "abc", "/media/../private"} {
		assert.Equal(t, http.StatusBadRequest, serveAuthed(mux, http.MethodPost, ep, body(bad, true, true)).Code, bad)
	}
	dl.fail = true
	w := serveAuthed(mux, http.MethodPost, ep, body("/medias/brush", true, true))
	require.Equal(t, http.StatusBadGateway, w.Code, w.Body.String())
	assert.NotContains(t, w.Body.String(), "secret")
	dl.fail = false
	w = serveAuthed(mux, http.MethodPost, ep, body("/medias/brush", true, true))
	require.Equal(t, http.StatusCreated, w.Code, w.Body.String())
	var item map[string]any
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &item))
	assert.Equal(t, true, item["path_space"])
	id := fmt.Sprintf("%s/%.0f", ep, item["id"])
	w = serveAuthed(mux, http.MethodPut, id, body("/medias/brush", nil, true))
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	assert.Contains(t, w.Body.String(), `"path_space":true`)
	w = serveAuthed(mux, http.MethodPut, id, body("", nil, true))
	assert.Equal(t, http.StatusBadRequest, w.Code)
	dl.fail = true
	w = serveAuthed(mux, http.MethodPut, id, body("/medias/brush", nil, false))
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	assert.Contains(t, w.Body.String(), `"path_space":true`)
	w = serveAuthed(mux, http.MethodPut, id, body("", false, true))
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	assert.Contains(t, w.Body.String(), `"path_space":false`)
	require.NoError(t, global.GlobalDB.DB.Model(&ds).Update("type", "transmission").Error)
	w = serveAuthed(mux, http.MethodPut, id, body("/medias/brush", true, false))
	assert.Equal(t, http.StatusBadRequest, w.Code)
	assert.Contains(t, w.Body.String(), "qBittorrent")
}

// App v1 的刷流请求和响应没有分卷字段。旧 App 更新其他设置时也不能把分卷关掉。
func TestAppBrushPathSpaceCompatibility(t *testing.T) {
	e := newAppEnv(t)
	db := global.GlobalDB.DB
	require.NoError(t, db.Create(&models.SiteSetting{Name: "hdsky", Enabled: true, AuthMethod: "cookie", Cookie: "secret-cookie", IsBuiltin: true}).Error)
	ds := models.DownloaderSetting{Name: "qb", Enabled: true, Type: "qbittorrent", URL: "http://127.0.0.1:1"}
	require.NoError(t, db.Create(&ds).Error)
	task := models.BrushTask{Name: "原任务", SiteName: "hdsky", DownloaderID: ds.ID, SavePath: "/medias/brush", PathSpace: true, MaxDownloading: 1, IntervalMin: 20}
	require.NoError(t, models.NewBrushRepository(db).SaveTask(&task))
	token := e.token(apitoken.ScopeAppRead, apitoken.ScopeAppWrite)
	assert.Equal(t, http.StatusUnauthorized, e.do(appReq{method: http.MethodPost, path: "/api/brush/path-space", bearer: token, body: `{"downloader_id":1,"save_path":"/medias"}`}).Code)
	path := fmt.Sprintf("%s/brush/tasks/%d", appPrefix, task.ID)
	w := e.do(appReq{method: http.MethodGet, path: path, bearer: token})
	require.Equal(t, 200, w.Code, w.Body.String())
	assert.NotContains(t, w.Body.String(), "path_space")
	w = e.do(appReq{method: http.MethodPut, path: path, bearer: token, body: `{"name":"改名"}`})
	require.Equal(t, 200, w.Code, w.Body.String())
	assert.NotContains(t, w.Body.String(), "path_space")
	w = e.do(appReq{method: http.MethodPost, path: appPrefix + "/brush/tasks/preview", bearer: token, body: fmt.Sprintf(`{"op":"update","id":"%d","values":{"path_space":false}}`, task.ID)})
	assert.Equal(t, 400, w.Code, w.Body.String())
	w = e.do(appReq{method: http.MethodPut, path: path, bearer: token, body: `{"path_space":false}`})
	assert.Equal(t, 400, w.Code, w.Body.String())
	w = e.do(appReq{method: http.MethodPut, path: path, bearer: token, body: `{"save_path":""}`})
	assert.Equal(t, 400, w.Code, w.Body.String())
	saved, err := models.NewBrushRepository(db).GetTask(task.ID)
	require.NoError(t, err)
	assert.True(t, saved.PathSpace)
	assert.Equal(t, "改名", saved.Name)
	assert.Equal(t, task.SavePath, saved.SavePath)
}

func TestConfigBrushPathSpace(t *testing.T) {
	s, _, ds, dl := newPathSpaceRig(t)
	s.buildHandler()
	task := configRoundTrip(t, s, "brush_tasks", ConfigChange{Op: "add", Values: map[string]any{
		"name": "卷组任务", "site_name": "hdsky", "downloader_id": ds.ID, "save_path": "/storage/tv", "path_space": true,
		"enabled": false, "max_downloading": 3, "interval_min": 30,
	}})
	require.Equal(t, true, task.Item["path_space"])
	assert.Empty(t, dl.checked)
	dl.fail = true
	_, err := s.ConfigApply(t.Context(), "brush_tasks", ConfigChange{Op: "update", ID: task.ID, Values: map[string]any{"enabled": true}})
	require.Error(t, err)
	assert.NotContains(t, err.Error(), "secret")
	var row models.BrushTask
	require.NoError(t, global.GlobalDB.DB.First(&row, task.ID).Error)
	assert.False(t, row.Enabled)
	assert.True(t, row.PathSpace)
	dl.fail = false
	task = configRoundTrip(t, s, "brush_tasks", ConfigChange{Op: "update", ID: task.ID, Values: map[string]any{"enabled": true}})
	assert.Equal(t, true, task.Item["path_space"])
	task = configRoundTrip(t, s, "brush_tasks", ConfigChange{Op: "update", ID: task.ID, Values: map[string]any{"path_space": nil}})
	assert.Equal(t, false, task.Item["path_space"])
	assert.Len(t, dl.checked, 2)
}

func TestBrushPathSpaceUnavailable(t *testing.T) {
	s, mux, ds := newBrushServer(t)
	check := func(status int) {
		t.Helper()
		body := fmt.Sprintf(`{"downloader_id":%d,"save_path":"/existing"}`, ds.ID)
		assert.Equal(t, status, serveAuthed(mux, http.MethodPost, "/api/brush/path-space", body).Code)
	}
	check(http.StatusBadGateway)
	s.mgr = nil
	check(http.StatusServiceUnavailable)
	db := global.GlobalDB
	t.Cleanup(func() { global.GlobalDB = db })
	global.GlobalDB = nil
	check(http.StatusServiceUnavailable)
	global.GlobalDB = db
	require.NoError(t, db.DB.Migrator().DropTable(&models.DownloaderSetting{}))
	check(http.StatusInternalServerError)
}

func TestBrushPathSpaceSaveConflict(t *testing.T) {
	s, mux, ds, dl := newPathSpaceRig(t)
	s.mgr.SetBrushMonitor(scheduler.NewBrushMonitor(scheduler.BrushMonitorConfig{DB: global.GlobalDB.DB}))
	task := createBrushTask(t, mux, "分卷", ds.ID)
	other := createBrushTask(t, mux, "另一卷", ds.ID)
	var checked bool
	dl.duringProbe = func() {
		checked = true
		// 下载器正在响应一次编辑请求。另一份编辑不能在探测期间抢先保存又被覆盖。
		assert.Equal(t, http.StatusConflict, serveAuthed(mux, http.MethodPut, task, brushBody("分卷", ds.ID, nil)).Code)
		assert.Equal(t, http.StatusOK, serveAuthed(mux, http.MethodPut, other, brushBody("另一卷", ds.ID, nil)).Code)
	}
	body := brushBody("分卷", ds.ID, func(m map[string]any) { m["enabled"], m["save_path"], m["path_space"] = true, "/medias/brush", true })
	w := serveAuthed(mux, http.MethodPut, task, body)
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	assert.True(t, checked)
}
