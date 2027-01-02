package web

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"

	"github.com/sunerpy/pt-tools/global"
	v2 "github.com/sunerpy/pt-tools/site/v2"
)

// ==== merged from api_search_cov2_test.go ====
func TestUnknownPromotionResponse(t *testing.T) {
	for _, site := range []string{"kelu", "u2dmhy", "skyeysnow", "skyeysnowalt", "gtru"} {
		t.Run(site, func(t *testing.T) {
			item := v2.TorrentItem{SourceSite: site, SizeBytes: 1024, DiscountLevel: v2.DiscountUnknown, DiscountErr: "detail timeout"}
			data, err := json.Marshal(toTorrentItemResponse(item))
			require.NoError(t, err)
			var got map[string]any
			require.NoError(t, json.Unmarshal(data, &got))
			assert.Equal(t, "UNKNOWN", got["discountLevel"])
			assert.Equal(t, false, got["isFree"])
			assert.EqualValues(t, 1024, got["sizeBytes"])
			assert.NotContains(t, got, "estimatedUploadBytes")
			assert.NotContains(t, got, "estimatedDownloadBytes")
			assert.NotContains(t, string(data), "detail timeout")
			item.DiscountLevel = v2.DiscountFree
			item.DiscountEndTime = time.Now().Add(time.Hour)
			cached := toTorrentItemResponse(item)
			assert.False(t, cached.IsFree)
			assert.Equal(t, "UNKNOWN", cached.DiscountLevel)
			assert.Zero(t, cached.DiscountEndTime)
		})
	}
}

func TestApiMultiSiteSearch_WithOrchestrator(t *testing.T) {
	withOrchestrator(t, &fakeV2Site{id: "hdsky", name: "HDSky"})
	server, _ := setupTestServer(t)

	t.Run("method not allowed", func(t *testing.T) {
		w := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/api/v2/search/multi", nil)
		server.apiMultiSiteSearch(w, req)
		assert.Equal(t, http.StatusMethodNotAllowed, w.Code)
	})

	t.Run("bad body", func(t *testing.T) {
		w := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, "/api/v2/search/multi", bytes.NewBufferString(`{bad`))
		server.apiMultiSiteSearch(w, req)
		assert.Equal(t, http.StatusBadRequest, w.Code)
	})

	t.Run("empty keyword", func(t *testing.T) {
		body, _ := json.Marshal(MultiSiteSearchRequest{})
		w := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, "/api/v2/search/multi", bytes.NewReader(body))
		server.apiMultiSiteSearch(w, req)
		assert.Equal(t, http.StatusBadRequest, w.Code)
	})

	t.Run("search executes", func(t *testing.T) {
		body, _ := json.Marshal(MultiSiteSearchRequest{Keyword: "movie", TimeoutSecs: 5})
		w := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, "/api/v2/search/multi", bytes.NewReader(body))
		server.apiMultiSiteSearch(w, req)
		require.Equal(t, http.StatusOK, w.Code)
	})
}

func TestApiSearchSites_WithOrchestrator(t *testing.T) {
	withOrchestrator(t, &fakeV2Site{id: "hdsky", name: "HDSky"})
	server, _ := setupTestServer(t)

	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/v2/search/sites", nil)
	server.apiSearchSites(w, req)
	require.Equal(t, http.StatusOK, w.Code)
}

func TestApiSearchCache_WithOrchestrator(t *testing.T) {
	withOrchestrator(t, &fakeV2Site{id: "hdsky", name: "HDSky"})
	server, _ := setupTestServer(t)

	t.Run("clear cache", func(t *testing.T) {
		w := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, "/api/v2/search/cache/clear", nil)
		server.apiSearchCacheClear(w, req)
		require.Equal(t, http.StatusOK, w.Code)
	})

	t.Run("cache stats", func(t *testing.T) {
		w := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/api/v2/search/cache/stats", nil)
		server.apiSearchCacheStats(w, req)
		require.Equal(t, http.StatusOK, w.Code)
	})
}

var _ = v2.SiteNexusPHP

// ==== merged from api_search_test.go ====
func init() {
	// Initialize global logger for tests
	if global.GlobalLogger == nil {
		zapLogger, _ := zap.NewDevelopment()
		global.GlobalLogger = zapLogger
	}
}

// mockSearchSiteForAPI implements v2.Site for testing
type mockSearchSiteForAPI struct {
	id       string
	name     string
	kind     v2.SiteKind
	items    []v2.TorrentItem
	err      error
	userInfo v2.UserInfo
}

func (m *mockSearchSiteForAPI) ID() string { return m.id }

func (m *mockSearchSiteForAPI) Name() string { return m.name }

func (m *mockSearchSiteForAPI) Kind() v2.SiteKind                                     { return m.kind }
func (m *mockSearchSiteForAPI) Login(ctx context.Context, creds v2.Credentials) error { return nil }
func (m *mockSearchSiteForAPI) GetUserInfo(ctx context.Context) (v2.UserInfo, error) {
	return m.userInfo, nil
}

func (m *mockSearchSiteForAPI) Download(ctx context.Context, torrentID string) ([]byte, error) {
	return nil, nil
}
func (m *mockSearchSiteForAPI) Close() error { return nil }

func (m *mockSearchSiteForAPI) Search(ctx context.Context, query v2.SearchQuery) ([]v2.TorrentItem, error) {
	if m.err != nil {
		return nil, m.err
	}
	return m.items, nil
}

func setupTestSearchOrchestrator() *v2.CachedSearchOrchestrator {
	orchestrator := v2.NewSearchOrchestrator(v2.SearchOrchestratorConfig{})

	site1 := &mockSearchSiteForAPI{
		id:   "site1",
		name: "Site 1",
		kind: v2.SiteNexusPHP,
		items: []v2.TorrentItem{
			{
				ID:            "1",
				Title:         "Test Torrent 1",
				SizeBytes:     1024 * 1024 * 1024,
				Seeders:       10,
				Leechers:      5,
				SourceSite:    "site1",
				DiscountLevel: v2.DiscountFree,
			},
		},
	}
	site2 := &mockSearchSiteForAPI{
		id:   "site2",
		name: "Site 2",
		kind: v2.SiteMTorrent,
		items: []v2.TorrentItem{
			{
				ID:            "2",
				Title:         "Test Torrent 2",
				SizeBytes:     2 * 1024 * 1024 * 1024,
				Seeders:       20,
				Leechers:      10,
				SourceSite:    "site2",
				DiscountLevel: v2.DiscountNone,
			},
		},
	}

	orchestrator.RegisterSite(site1)
	orchestrator.RegisterSite(site2)

	return v2.NewCachedSearchOrchestrator(orchestrator, v2.SearchCacheConfig{
		TTL: 5 * time.Minute,
	})
}

func TestApiMultiSiteSearch(t *testing.T) {
	orchestrator := setupTestSearchOrchestrator()
	InitSearchOrchestrator(orchestrator)
	defer InitSearchOrchestrator(nil)

	server := &Server{}

	req := MultiSiteSearchRequest{
		Keyword: "test",
	}
	body, _ := json.Marshal(req)

	httpReq := httptest.NewRequest(http.MethodPost, "/api/v2/search/multi", bytes.NewReader(body))
	httpReq.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()

	server.apiMultiSiteSearch(w, httpReq)

	assert.Equal(t, http.StatusOK, w.Code)

	var response MultiSiteSearchResponse
	err := json.NewDecoder(w.Body).Decode(&response)
	require.NoError(t, err)

	assert.Len(t, response.Items, 2)
	assert.Equal(t, 2, response.TotalResults)
}

func TestApiMultiSiteSearch_MethodNotAllowed(t *testing.T) {
	orchestrator := setupTestSearchOrchestrator()
	InitSearchOrchestrator(orchestrator)
	defer InitSearchOrchestrator(nil)

	server := &Server{}
	httpReq := httptest.NewRequest(http.MethodGet, "/api/v2/search/multi", nil)
	w := httptest.NewRecorder()

	server.apiMultiSiteSearch(w, httpReq)

	assert.Equal(t, http.StatusMethodNotAllowed, w.Code)
}

func TestApiMultiSiteSearch_ServiceNotInitialized(t *testing.T) {
	InitSearchOrchestrator(nil)

	server := &Server{}
	req := MultiSiteSearchRequest{Keyword: "test"}
	body, _ := json.Marshal(req)

	httpReq := httptest.NewRequest(http.MethodPost, "/api/v2/search/multi", bytes.NewReader(body))
	httpReq.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()

	server.apiMultiSiteSearch(w, httpReq)

	assert.Equal(t, http.StatusServiceUnavailable, w.Code)
}

func TestApiMultiSiteSearch_EmptyKeyword(t *testing.T) {
	orchestrator := setupTestSearchOrchestrator()
	InitSearchOrchestrator(orchestrator)
	defer InitSearchOrchestrator(nil)

	server := &Server{}
	req := MultiSiteSearchRequest{Keyword: ""}
	body, _ := json.Marshal(req)

	httpReq := httptest.NewRequest(http.MethodPost, "/api/v2/search/multi", bytes.NewReader(body))
	httpReq.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()

	server.apiMultiSiteSearch(w, httpReq)

	assert.Equal(t, http.StatusBadRequest, w.Code)
}

func TestApiMultiSiteSearch_InvalidJSON(t *testing.T) {
	orchestrator := setupTestSearchOrchestrator()
	InitSearchOrchestrator(orchestrator)
	defer InitSearchOrchestrator(nil)

	server := &Server{}
	httpReq := httptest.NewRequest(http.MethodPost, "/api/v2/search/multi", bytes.NewReader([]byte("invalid")))
	httpReq.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()

	server.apiMultiSiteSearch(w, httpReq)

	assert.Equal(t, http.StatusBadRequest, w.Code)
}

func TestApiMultiSiteSearch_WithFilters(t *testing.T) {
	orchestrator := setupTestSearchOrchestrator()
	InitSearchOrchestrator(orchestrator)
	defer InitSearchOrchestrator(nil)

	server := &Server{}

	req := MultiSiteSearchRequest{
		Keyword:    "test",
		FreeOnly:   true,
		MinSeeders: 5,
	}
	body, _ := json.Marshal(req)

	httpReq := httptest.NewRequest(http.MethodPost, "/api/v2/search/multi", bytes.NewReader(body))
	httpReq.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()

	server.apiMultiSiteSearch(w, httpReq)

	assert.Equal(t, http.StatusOK, w.Code)

	var response MultiSiteSearchResponse
	err := json.NewDecoder(w.Body).Decode(&response)
	require.NoError(t, err)

	// Only free torrents with >= 5 seeders
	for _, item := range response.Items {
		assert.True(t, item.IsFree)
		assert.GreaterOrEqual(t, item.Seeders, 5)
	}
}

func TestApiMultiSiteSearch_SpecificSites(t *testing.T) {
	orchestrator := setupTestSearchOrchestrator()
	InitSearchOrchestrator(orchestrator)
	defer InitSearchOrchestrator(nil)

	server := &Server{}

	req := MultiSiteSearchRequest{
		Keyword: "test",
		Sites:   []string{"site1"},
	}
	body, _ := json.Marshal(req)

	httpReq := httptest.NewRequest(http.MethodPost, "/api/v2/search/multi", bytes.NewReader(body))
	httpReq.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()

	server.apiMultiSiteSearch(w, httpReq)

	assert.Equal(t, http.StatusOK, w.Code)

	var response MultiSiteSearchResponse
	err := json.NewDecoder(w.Body).Decode(&response)
	require.NoError(t, err)

	// Only results from site1
	for _, item := range response.Items {
		assert.Equal(t, "site1", item.SourceSite)
	}
}

func TestApiSearchSites(t *testing.T) {
	orchestrator := setupTestSearchOrchestrator()
	InitSearchOrchestrator(orchestrator)
	defer InitSearchOrchestrator(nil)

	server := &Server{}
	httpReq := httptest.NewRequest(http.MethodGet, "/api/v2/search/sites", nil)
	w := httptest.NewRecorder()

	server.apiSearchSites(w, httpReq)

	assert.Equal(t, http.StatusOK, w.Code)

	var response map[string][]string
	err := json.NewDecoder(w.Body).Decode(&response)
	require.NoError(t, err)

	sites := response["sites"]
	assert.Len(t, sites, 2)
	assert.Contains(t, sites, "site1")
	assert.Contains(t, sites, "site2")
}

func TestApiSearchSites_MethodNotAllowed(t *testing.T) {
	orchestrator := setupTestSearchOrchestrator()
	InitSearchOrchestrator(orchestrator)
	defer InitSearchOrchestrator(nil)

	server := &Server{}
	httpReq := httptest.NewRequest(http.MethodPost, "/api/v2/search/sites", nil)
	w := httptest.NewRecorder()

	server.apiSearchSites(w, httpReq)

	assert.Equal(t, http.StatusMethodNotAllowed, w.Code)
}

func TestApiSearchCacheClear(t *testing.T) {
	orchestrator := setupTestSearchOrchestrator()
	InitSearchOrchestrator(orchestrator)
	defer InitSearchOrchestrator(nil)

	server := &Server{}
	httpReq := httptest.NewRequest(http.MethodPost, "/api/v2/search/cache/clear", nil)
	w := httptest.NewRecorder()

	server.apiSearchCacheClear(w, httpReq)

	assert.Equal(t, http.StatusOK, w.Code)

	var response map[string]string
	err := json.NewDecoder(w.Body).Decode(&response)
	require.NoError(t, err)

	assert.Equal(t, "ok", response["status"])
}

func TestApiSearchCacheClear_MethodNotAllowed(t *testing.T) {
	orchestrator := setupTestSearchOrchestrator()
	InitSearchOrchestrator(orchestrator)
	defer InitSearchOrchestrator(nil)

	server := &Server{}
	httpReq := httptest.NewRequest(http.MethodGet, "/api/v2/search/cache/clear", nil)
	w := httptest.NewRecorder()

	server.apiSearchCacheClear(w, httpReq)

	assert.Equal(t, http.StatusMethodNotAllowed, w.Code)
}

func TestApiSearchCacheStats(t *testing.T) {
	orchestrator := setupTestSearchOrchestrator()
	InitSearchOrchestrator(orchestrator)
	defer InitSearchOrchestrator(nil)

	server := &Server{}
	httpReq := httptest.NewRequest(http.MethodGet, "/api/v2/search/cache/stats", nil)
	w := httptest.NewRecorder()

	server.apiSearchCacheStats(w, httpReq)

	assert.Equal(t, http.StatusOK, w.Code)

	var response map[string]int
	err := json.NewDecoder(w.Body).Decode(&response)
	require.NoError(t, err)

	assert.GreaterOrEqual(t, response["size"], 0)
}

func TestApiSearchCacheStats_MethodNotAllowed(t *testing.T) {
	orchestrator := setupTestSearchOrchestrator()
	InitSearchOrchestrator(orchestrator)
	defer InitSearchOrchestrator(nil)

	server := &Server{}
	httpReq := httptest.NewRequest(http.MethodPost, "/api/v2/search/cache/stats", nil)
	w := httptest.NewRecorder()

	server.apiSearchCacheStats(w, httpReq)

	assert.Equal(t, http.StatusMethodNotAllowed, w.Code)
}

func TestToTorrentItemResponse(t *testing.T) {
	now := time.Now()
	item := v2.TorrentItem{
		ID:              "123",
		URL:             "http://example.com/torrent/123",
		Title:           "Test Torrent",
		InfoHash:        "abc123",
		Magnet:          "magnet:?xt=urn:btih:abc123",
		SizeBytes:       1024 * 1024 * 1024,
		Seeders:         10,
		Leechers:        5,
		Snatched:        100,
		UploadedAt:      now.Unix(),
		Tags:            []string{"action", "movie"},
		SourceSite:      "site1",
		DiscountLevel:   v2.DiscountFree,
		DiscountEndTime: now.Add(24 * time.Hour),
		HasHR:           true,
		DownloadURL:     "http://example.com/download/123",
		Category:        "movies",
	}

	response := toTorrentItemResponse(item)

	assert.Equal(t, item.ID, response.ID)
	assert.Equal(t, item.URL, response.URL)
	assert.Equal(t, item.Title, response.Title)
	assert.Equal(t, item.InfoHash, response.InfoHash)
	assert.Equal(t, item.Magnet, response.Magnet)
	assert.Equal(t, item.SizeBytes, response.SizeBytes)
	assert.Equal(t, item.Seeders, response.Seeders)
	assert.Equal(t, item.Leechers, response.Leechers)
	assert.Equal(t, item.Snatched, response.Snatched)
	assert.Equal(t, item.UploadedAt, response.UploadedAt)
	assert.Equal(t, item.Tags, response.Tags)
	assert.Equal(t, item.SourceSite, response.SourceSite)
	assert.Equal(t, string(item.DiscountLevel), response.DiscountLevel)
	assert.Equal(t, item.DiscountEndTime.Unix(), response.DiscountEndTime)
	assert.Equal(t, item.HasHR, response.HasHR)
	assert.Equal(t, item.DownloadURL, response.DownloadURL)
	assert.Equal(t, item.Category, response.Category)
	assert.True(t, response.IsFree)
}

func TestToTorrentItemResponse_ZeroDiscountEndTime(t *testing.T) {
	item := v2.TorrentItem{
		ID:            "123",
		DiscountLevel: v2.DiscountFree,
		// DiscountEndTime is zero
	}

	response := toTorrentItemResponse(item)

	assert.Equal(t, int64(0), response.DiscountEndTime)
}

func TestToTorrentItemResponse_PromotionRatios(t *testing.T) {
	for _, pair := range []*v2.PromotionRatios{nil, {Upload: 2.33, Download: 0}, {Upload: 2, Download: 0.3}, {Upload: 0, Download: 1}} {
		item := v2.TorrentItem{PromotionRatios: pair}
		data, err := json.Marshal(toTorrentItemResponse(item))
		require.NoError(t, err)
		var result map[string]json.RawMessage
		require.NoError(t, json.Unmarshal(data, &result))
		if pair == nil {
			require.NotContains(t, result, "promotionRatios")
			continue
		}
		var values map[string]float64
		require.NoError(t, json.Unmarshal(result["promotionRatios"], &values))
		assert.Equal(t, map[string]float64{"upload": pair.Upload, "download": pair.Download}, values)
	}
}

func TestToTorrentItemResponse_BillingEstimates(t *testing.T) {
	for _, tc := range []struct {
		pair     *v2.PromotionRatios
		up, down int64
	}{
		{&v2.PromotionRatios{Upload: 2.33, Download: 0}, 2330, 0},
		{&v2.PromotionRatios{Upload: 2, Download: 0.3}, 2000, 300},
		{nil, 1000, 1000},
	} {
		item := v2.TorrentItem{SizeBytes: 1000, PromotionRatios: tc.pair}
		data, err := json.Marshal(toTorrentItemResponse(item))
		require.NoError(t, err)
		var result map[string]any
		require.NoError(t, json.Unmarshal(data, &result))
		assert.EqualValues(t, tc.up, result["estimatedUploadBytes"])
		assert.EqualValues(t, tc.down, result["estimatedDownloadBytes"])
		assert.EqualValues(t, 1000, result["sizeBytes"])
	}
}

func TestToTorrentItemResponse_ExpiredOffer(t *testing.T) {
	end := time.Now().Add(-time.Minute)
	for _, pair := range []*v2.PromotionRatios{nil, {Upload: 2.33, Download: 0}} {
		item := v2.TorrentItem{SizeBytes: 1000, DiscountLevel: v2.DiscountFree, DiscountEndTime: end, PromotionRatios: pair}
		got := toTorrentItemResponse(item)
		assert.False(t, got.IsFree)
		assert.Nil(t, got.PromotionRatios)
		assert.Equal(t, string(v2.DiscountNone), got.DiscountLevel)
		assert.Equal(t, end.Unix(), got.DiscountEndTime)
		assert.EqualValues(t, 1000, got.EstimatedUploadBytes)
		assert.EqualValues(t, 1000, got.EstimatedDownloadBytes)
	}
}
