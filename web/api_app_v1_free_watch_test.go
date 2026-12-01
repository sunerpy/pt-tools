package web

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/sunerpy/pt-tools/global"
	"github.com/sunerpy/pt-tools/internal"
	"github.com/sunerpy/pt-tools/internal/apitoken"
	"github.com/sunerpy/pt-tools/internal/freewatch"
	"github.com/sunerpy/pt-tools/models"
	"github.com/sunerpy/pt-tools/scheduler"
	v2 "github.com/sunerpy/pt-tools/site/v2"
)

// freeWatchAppEnv 是 App API 测试环境加上等免费服务：站点 hdtime 能等免费，unit3d 读不了详情。推送记进 pushes（应一直是空的）。
type freeWatchAppEnv struct {
	*appEnv
	dl     models.DownloaderSetting
	pushes int
	svc    *freewatch.Service
}

func newFreeWatchAppEnv(t *testing.T) *freeWatchAppEnv {
	t.Helper()
	e := &freeWatchAppEnv{appEnv: newAppEnv(t)}
	db := global.GlobalDB.DB
	require.NoError(t, db.AutoMigrate(&models.FreeWatch{}, &models.DownloaderSetting{}, &models.SiteSetting{}, &models.TorrentInfo{}, &models.TorrentInfoArchive{},
		&models.MediaTorrentBlock{}, &models.FreeWatchSetting{}, &models.FreeWatchUsage{}))
	e.dl = models.DownloaderSetting{Name: "家里的 qB", Type: "qbittorrent", URL: "http://qb", Enabled: true, IsDefault: true}
	require.NoError(t, db.Create(&e.dl).Error)
	sites := map[string]*detailSite{
		"hdtime": {mockSearchSiteForAPI: mockSearchSiteForAPI{id: "hdtime", name: "HDTime", kind: v2.SiteNexusPHP}, detail: true},
		"unit3d": {mockSearchSiteForAPI: mockSearchSiteForAPI{id: "unit3d", name: "Unit3D", kind: v2.SiteNexusPHP}},
	}
	e.svc = freewatch.New(freewatch.Config{
		DB: db,
		Site: func(name string) v2.Site {
			if s, ok := sites[name]; ok {
				return s
			}
			return nil
		},
		Fresh: func(context.Context, v2.Site, string, string, time.Time) *v2.PromotionSnapshot { return nil },
		Push: func(context.Context, internal.PushTorrentRequest) (*internal.PushTorrentResult, error) {
			e.pushes++
			return nil, fmt.Errorf("不该推送")
		},
		HR: func(string, int64) (bool, int) { return false, 0 },
	})
	e.srv.mgr.SetFreeWatchWorker(scheduler.NewFreeWatchWorker(e.svc, time.Hour))
	return e
}

func (e *freeWatchAppEnv) batch(t *testing.T, bearer, body string) (*AppFreeWatchBatchResult, int, string) {
	t.Helper()
	w := e.do(appReq{method: http.MethodPost, path: appPrefix + "/free-watches/batch", body: body, bearer: bearer})
	if w.Code != http.StatusOK {
		return nil, w.Code, w.Body.String()
	}
	assertNoSecrets(t, w.Body.Bytes())
	var out AppFreeWatchBatchResult
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &out))
	return &out, w.Code, w.Body.String()
}

// 批量登记：dry_run 只算不写、汇总与正式登记一致；默认下载器；超过 200 条与多出来的字段回 400；
// 写请求记审计（参数不含标题，结果按跳过的原因）；从不推送。
func TestAppFreeWatchBatch(t *testing.T) {
	e := newFreeWatchAppEnv(t)
	full := e.token(apitoken.ScopeAppRead, apitoken.ScopeAppWrite)
	read := e.token(apitoken.ScopeAppRead)
	body := `{"dry_run":true,"days":14,"tags":"free-watch","items":[
		{"site":"hdtime","torrent_id":"912345","title":"Some.Title.2026","size":6442450944},
		{"site":"hdtime","torrent_id":"912346"},
		{"site":"unit3d","torrent_id":"7"}]}`
	_, code, _ := e.batch(t, read, body)
	assert.Equal(t, http.StatusForbidden, code, "dry_run 也要写权限")

	dry, code, raw := e.batch(t, full, body)
	require.Equal(t, http.StatusOK, code, raw)
	assert.True(t, dry.DryRun)
	assert.Equal(t, 2, dry.Created)
	assert.Equal(t, map[string]int{freewatch.SkipSiteUnsupported: 1}, dry.Skipped)
	assert.EqualValues(t, 6442450944, dry.TotalSize)
	assert.Equal(t, 1, dry.UnknownSize)
	assert.Equal(t, e.dl.ID, dry.DownloaderID, "没指定下载器时用默认的")
	assert.Equal(t, "家里的 qB", dry.Downloader)
	assert.Equal(t, freewatch.ResultWouldCreate, dry.Items[0].Result)
	var n int64
	require.NoError(t, global.GlobalDB.DB.Model(&models.FreeWatch{}).Count(&n).Error)
	assert.Zero(t, n)

	real, code, raw := e.batch(t, full, strings.Replace(body, `"dry_run":true`, `"dry_run":false`, 1))
	require.Equal(t, http.StatusOK, code, raw)
	assert.Equal(t, dry.Created, real.Created)
	assert.Equal(t, dry.Skipped, real.Skipped)
	assert.Equal(t, dry.TotalSize, real.TotalSize)
	require.NotZero(t, real.Items[0].ID)
	var row models.FreeWatch
	require.NoError(t, global.GlobalDB.DB.First(&row, real.Items[0].ID).Error)
	assert.Equal(t, freewatch.SourceApp, row.Source)
	assert.Equal(t, "free-watch", row.Tags)

	// 再登记一次：都已经有记录了
	again, _, _ := e.batch(t, full, strings.Replace(body, `"dry_run":true`, `"dry_run":false`, 1))
	assert.Equal(t, 2, again.Skipped[freewatch.SkipExists])
	assert.Contains(t, again.Items[0].Message, "在等")
	assert.Equal(t, real.Items[0].ID, again.Items[0].ID)

	many := make([]string, freewatch.MaxBatchItems+1)
	for i := range many {
		many[i] = fmt.Sprintf(`{"site":"hdtime","torrent_id":"%d"}`, i)
	}
	_, code, _ = e.batch(t, full, `{"items":[`+strings.Join(many, ",")+`]}`)
	assert.Equal(t, http.StatusBadRequest, code)
	_, code, _ = e.batch(t, full, `{"items":[]}`)
	assert.Equal(t, http.StatusBadRequest, code)
	_, code, _ = e.batch(t, full, `{"items":[{"site":"hdtime","torrent_id":"1","url":"x"}]}`)
	assert.Equal(t, http.StatusBadRequest, code, "多出来的字段")
	_, code, _ = e.batch(t, full, `{"downloader_id":999,"items":[{"site":"hdtime","torrent_id":"1"}]}`)
	assert.Equal(t, http.StatusBadRequest, code)

	// 等很久（馒头这类站点的站免）：最长天数改到一年以后，等 200 天能登记；超过设置、超过一年的回 400
	_, code, _ = e.batch(t, full, `{"dry_run":true,"days":200,"items":[{"site":"hdtime","torrent_id":"930001"}]}`)
	assert.Equal(t, http.StatusBadRequest, code, "超过设置里的最长天数")
	_, err := e.svc.SaveSettings(context.Background(), freewatch.SettingsUpdate{MaxDays: intPtr(365)})
	require.NoError(t, err)
	long, code, raw := e.batch(t, full, `{"dry_run":true,"days":200,"items":[{"site":"hdtime","torrent_id":"930001"}]}`)
	require.Equal(t, http.StatusOK, code, raw)
	assert.Equal(t, 1, long.Created)
	_, code, _ = e.batch(t, full, `{"dry_run":true,"days":366,"items":[{"site":"hdtime","torrent_id":"930001"}]}`)
	assert.Equal(t, http.StatusBadRequest, code, "超过一年")

	var results []string
	for _, a := range e.audit.all() {
		if a.Command == "POST /api/app/v1/free-watches/batch" {
			assert.Equal(t, "api_token", a.ChannelType)
			assert.NotContains(t, fmt.Sprint(a.Args), "Some.Title", "审计不放标题")
			results = append(results, a.Result)
		}
	}
	require.GreaterOrEqual(t, len(results), 4)
	assert.Equal(t, []string{"denied:scope", "success", "error:partial", "error:none_created"}, results[:4],
		"只读令牌被拒；试算记 success；有站点不能等时有新增记 partial，没有新增记 none_created")
	assert.Zero(t, e.pushes, "批量登记从不推送")
}

// 列表：分页、筛选、非法参数 400、各状态的条数、说明里的地址遮住；取消：200、404、409，原因写进说明，空请求体可以。
func TestAppFreeWatchListAndCancel(t *testing.T) {
	e := newFreeWatchAppEnv(t)
	full := e.token(apitoken.ScopeAppRead, apitoken.ScopeAppWrite)
	res, code, raw := e.batch(t, full, `{"items":[{"site":"hdtime","torrent_id":"1","title":"Alpha"},{"site":"hdtime","torrent_id":"2","title":"Beta 100%"},{"site":"hdtime","torrent_id":"3","title":"Gamma"}]}`)
	require.Equal(t, http.StatusOK, code, raw)
	require.NoError(t, global.GlobalDB.DB.Model(&models.FreeWatch{}).Where("id = ?", res.Items[2].ID).
		Update("message", "读不到 http://192.168.1.10:8080/details.php?id=3").Error)

	list := func(q string) (AppFreeWatchPage, int) {
		w := e.do(appReq{method: http.MethodGet, path: appPrefix + "/free-watches" + q, bearer: full})
		var out AppFreeWatchPage
		if w.Code == http.StatusOK {
			assertNoSecrets(t, w.Body.Bytes())
			require.NoError(t, json.Unmarshal(w.Body.Bytes(), &out))
		}
		return out, w.Code
	}
	page, code := list("?page=1&page_size=2")
	require.Equal(t, http.StatusOK, code)
	assert.Equal(t, 3, page.Total)
	assert.Len(t, page.Items, 2)
	assert.EqualValues(t, 3, page.Counts[models.FreeWatchWatching])
	assert.Equal(t, freewatch.SourceApp, page.Items[0].Source)
	assert.Equal(t, "家里的 qB", page.Items[0].Downloader)
	page, _ = list("?q=" + "100%25")
	require.Equal(t, 1, page.Total)
	assert.Equal(t, "2", page.Items[0].TorrentID)
	page, _ = list("?site=HDTIME&torrent_id=3&status=watching&source=app")
	require.Equal(t, 1, page.Total)
	assert.NotContains(t, page.Items[0].Message, "192.168.1.10", "说明里的地址遮住")
	for _, q := range []string{"?status=nope", "?source=rss", "?page_size=101", "?page=0"} {
		_, code = list(q)
		assert.Equal(t, http.StatusBadRequest, code, q)
	}

	cancel := func(id uint, body string) (int, AppFreeWatch) {
		w := e.do(appReq{method: http.MethodPost, path: fmt.Sprintf("%s/free-watches/%d/cancel", appPrefix, id), body: body, bearer: full})
		var out AppFreeWatch
		if w.Code == http.StatusOK {
			require.NoError(t, json.Unmarshal(w.Body.Bytes(), &out))
		}
		return w.Code, out
	}
	code, got := cancel(res.Items[0].ID, `{"reason":"已入库"}`)
	require.Equal(t, http.StatusOK, code)
	assert.Equal(t, models.FreeWatchCanceled, got.Status)
	assert.Equal(t, models.FreeWatchEndUser, got.EndReason)
	assert.Equal(t, "取消了：已入库", got.Message)
	code, _ = cancel(res.Items[0].ID, "")
	assert.Equal(t, http.StatusConflict, code, "已经不在等了")
	code, _ = cancel(res.Items[1].ID, "")
	assert.Equal(t, http.StatusOK, code, "可以不带请求体")
	code, _ = cancel(9999, "{}")
	assert.Equal(t, http.StatusNotFound, code)
	code, _ = cancel(res.Items[2].ID, `{"reason":"x","extra":1}`)
	assert.Equal(t, http.StatusBadRequest, code, "多出来的字段")
	code, _ = cancel(res.Items[2].ID, `{"reason":"`+strings.Repeat("长", 101)+`"}`)
	assert.Equal(t, http.StatusBadRequest, code)
	assert.Zero(t, e.pushes)
	// 超长的原因回 400，审计照样记一行，但只记前 100 个字
	var reasons []string
	for _, a := range e.audit.all() {
		if strings.HasSuffix(a.Command, "/cancel") {
			r, _ := a.Args["reason"].(string)
			reasons = append(reasons, r)
		}
	}
	require.NotEmpty(t, reasons)
	assert.Equal(t, strings.Repeat("长", 100), reasons[len(reasons)-1])
}

// App 搜索的分区：不认识的回 400；成人区照传给站点。
func TestAppSearchSection(t *testing.T) {
	e := newAppEnv(t)
	read := e.token(apitoken.ScopeAppRead)
	w := e.do(appReq{method: http.MethodPost, path: appPrefix + "/search", body: `{"keyword":"x","section":"vip"}`, bearer: read})
	assert.Equal(t, http.StatusBadRequest, w.Code)
	site := &sectionRecordingSite{mockSearchSiteForAPI: mockSearchSiteForAPI{id: "mteam", name: "M-Team", kind: v2.SiteMTorrent}}
	orch := v2.NewSearchOrchestrator(v2.SearchOrchestratorConfig{})
	orch.RegisterSite(site)
	prev := searchOrchestrator
	InitSearchOrchestrator(v2.NewCachedSearchOrchestrator(orch, v2.SearchCacheConfig{TTL: time.Minute}))
	t.Cleanup(func() { InitSearchOrchestrator(prev) })
	w = e.do(appReq{method: http.MethodPost, path: appPrefix + "/search", body: `{"keyword":"x","section":"adult"}`, bearer: read})
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	assert.Equal(t, []string{"adult"}, site.sections)
}

type sectionRecordingSite struct {
	mockSearchSiteForAPI
	sections []string
}

func (s *sectionRecordingSite) Search(_ context.Context, q v2.SearchQuery) ([]v2.TorrentItem, error) {
	s.sections = append(s.sections, q.Section)
	return nil, nil
}
