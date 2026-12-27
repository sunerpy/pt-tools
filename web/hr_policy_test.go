package web

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/sunerpy/pt-tools/global"
	"github.com/sunerpy/pt-tools/models"
	v2 "github.com/sunerpy/pt-tools/site/v2"
)

func TestSiteHRMarkOnly(t *testing.T) {
	srv := setupServer(t)
	require.NoError(t, global.GlobalDB.DB.AutoMigrate(&models.SiteTemplate{}))
	const path = "/api/sites/btschool"
	post := func(option string) {
		w := httptest.NewRecorder()
		srv.apiSiteDetail(w, httptest.NewRequest(http.MethodPost, path, bytes.NewBufferString(`{"enabled":true,"auth_method":"cookie","cookie":"c=1","rss":[]`+option+`}`)))
		require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	}
	check := func(want bool) {
		w := httptest.NewRecorder()
		srv.apiSiteDetail(w, httptest.NewRequest(http.MethodGet, path, nil))
		require.Equal(t, http.StatusOK, w.Code)
		var got map[string]any
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &got))
		require.Equal(t, true, got["hr_site"])
		require.Equal(t, want, got["hr_mark_only"])
	}
	post("")
	check(false)
	post(`,"hr_mark_only":true`)
	check(true)
	post("")
	check(true)
	post(`,"hr_mark_only":false`)
	check(false)
}

func TestSiteHRMarkOnlyConfig(t *testing.T) {
	e := newConfigEnv(t)
	require.NoError(t, global.GlobalDB.DB.Create(&models.SiteSetting{Name: "btschool", AuthMethod: "cookie", IsBuiltin: true}).Error)
	apply := func(v any) error {
		_, err := e.srv.ConfigApply(t.Context(), "sites", ConfigChange{Op: "update", ID: "btschool", Values: map[string]any{"hr_mark_only": v}})
		return err
	}
	require.NoError(t, apply(true))
	require.Error(t, apply("unknown"))
	st, err := e.srv.ConfigRead(t.Context(), "sites", "btschool")
	require.NoError(t, err)
	require.Len(t, st.Items, 1)
	require.Equal(t, true, st.Items[0]["hr_mark_only"])
}

func TestHRMarkOnlySearchAndAppPush(t *testing.T) {
	prev := global.GlobalDB
	t.Cleanup(func() { global.GlobalDB = prev })
	setupServer(t)
	db := global.GlobalDB.DB
	site := models.SiteSetting{Name: "btschool", AuthMethod: "cookie", HRMarkOnly: true}
	require.NoError(t, db.Create(&site).Error)
	it := v2.TorrentItem{SourceSite: site.Name, ID: "hrmarkonly", SizeBytes: 1 << 30}
	rememberHit(it)
	m := pushMeta(site.Name, it.ID, nil)
	require.NotNil(t, m)
	require.False(t, m.HasHR)
	require.Equal(t, models.NewHRSource(true, false), m.HRSource)
	body, err := json.Marshal(toMultiSiteSearchResponse(&v2.MultiSiteSearchResult{Items: []v2.TorrentItem{it}}))
	require.NoError(t, err)
	for _, field := range []string{`"hr_site":true`, `"hasHR":false`, `"hr_mark_only":true`} {
		require.Contains(t, string(body), field)
	}
	it.HasHR = true
	rememberHit(it)
	m = pushMeta(site.Name, it.ID, nil)
	require.True(t, m.HasHR)
	require.Equal(t, models.NewHRSource(true, true), m.HRSource)
	require.Positive(t, m.HRSeedTimeH)
}

func TestManualSiteHRMarkOnly(t *testing.T) {
	prev := global.GlobalDB
	t.Cleanup(func() { global.GlobalDB = prev })
	srv, db := newHRPushServer(t)
	require.NoError(t, db.Create(&models.SiteSetting{Name: "btschool", AuthMethod: "cookie", Enabled: true, HRMarkOnly: true}).Error)
	site := &ourBitsHRSearch{fakeV2Site: &fakeV2Site{id: "btschool", name: "BTSchool", data: minimalTorrentBytes(4096)}}
	site.results = []v2.TorrentItem{{ID: "67", SourceSite: "btschool", Title: "test"}, {ID: "68", SourceSite: "btschool", Title: "test", HasHR: true}}
	withOrchestrator(t, site)
	req := httptest.NewRequest(http.MethodPost, "/api/v2/search/multi", bytes.NewBufferString(`{"keyword":"test","sites":["btschool"]}`))
	out := httptest.NewRecorder()
	srv.apiMultiSiteSearch(out, req)
	require.Equal(t, http.StatusOK, out.Code)
	for _, id := range []string{"67", "68", "69"} {
		r := srv.processTorrentPush(httptest.NewRequest(http.MethodPost, "/api/v2/torrents/push", nil), TorrentPushRequest{DownloadURL: "/api/site/btschool/torrent/" + id + "/download", TorrentTitle: "test", DownloaderIDs: []uint{1}})
		require.True(t, r.Success, r.Message)
		var info models.TorrentInfo
		require.NoError(t, db.Where("site_name = ? AND torrent_id = ?", "btschool", id).First(&info).Error)
		require.True(t, info.HRSite)
		if id == "69" {
			require.Nil(t, info.HRMarked, "缺少服务端证据不能证明没有标记")
			require.True(t, info.HasHR)
			continue
		}
		require.Equal(t, models.NewHRSource(true, id == "68"), info.HRSource)
		require.Equal(t, id == "68", info.HasHR)
	}
}

// 整站 H&R 即使列表未标也需按实际体积计算，不能用客户端或搜索缓存里较小的体积。
func TestPushHRUsesTorrentSizeForTiers(t *testing.T) {
	prev := global.GlobalDB
	t.Cleanup(func() { global.GlobalDB = prev })
	newHRPushServer(t)
	const reported, actual = 9 << 30, 25 << 30
	data := minimalTorrentBytes(actual)
	hr := manualPushHR(searchOrchestrator, TorrentPushRequest{SizeBytes: reported}, "tjupt", "tier1", data)
	require.NotNil(t, hr)
	require.True(t, hr.HasHR)
	require.Equal(t, 72, hr.SeedTimeH)
	rememberHit(v2.TorrentItem{SourceSite: "tjupt", ID: "tier2", SizeBytes: reported})
	meta := pushMeta("tjupt", "tier2", data)
	require.NotNil(t, meta)
	require.Equal(t, int64(actual), meta.SizeBytes)
	require.Equal(t, 72, meta.HRSeedTimeH)
}
