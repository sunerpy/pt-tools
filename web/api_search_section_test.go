package web

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/sunerpy/pt-tools/models"
	v2 "github.com/sunerpy/pt-tools/site/v2"
)

// sectionSearchSite 记下每次搜索带的分区，按分区回不同的种子。
type sectionSearchSite struct {
	fakeV2Site
	mu       sync.Mutex
	sections []string
}

func (s *sectionSearchSite) Search(_ context.Context, q v2.SearchQuery) ([]v2.TorrentItem, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.sections = append(s.sections, q.Section)
	id := "n1"
	if q.Section == v2.MTeamSectionAdult {
		id = "a1"
	}
	return []v2.TorrentItem{{ID: id, Title: "T " + id, SourceSite: s.id}}, nil
}

func (s *sectionSearchSite) seen() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]string(nil), s.sections...)
}

// #935 P0：网页搜索可以选 M-Team 的分区。section 只认空、normal、adult，写进搜索条件交给站点；
// 两个分区的结果分开缓存，不会串；别的值回 400。
func TestApiMultiSiteSearch_MTeamSection(t *testing.T) {
	writeWebTestSecretKey(t)
	srv := setupServer(t)
	enabled := true
	require.NoError(t, srv.store.UpsertSiteWithRSS(models.SiteGroup("mteam"), models.SiteConfig{
		Enabled: &enabled, AuthMethod: "api_key", APIKey: "k",
	}))
	mt := &sectionSearchSite{fakeV2Site: fakeV2Site{id: "mteam", name: "M-Team"}}
	withOrchestrator(t, mt)

	search := func(section string) (int, MultiSiteSearchResponse) {
		t.Helper()
		body, _ := json.Marshal(MultiSiteSearchRequest{Keyword: "demo", Sites: []string{"mteam"}, Section: section, TimeoutSecs: 5})
		w := httptest.NewRecorder()
		srv.apiMultiSiteSearch(w, httptest.NewRequest(http.MethodPost, "/api/v2/search/multi", bytes.NewReader(body)))
		var resp MultiSiteSearchResponse
		if w.Code == http.StatusOK {
			require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
		}
		return w.Code, resp
	}
	ids := func(resp MultiSiteSearchResponse) []string {
		out := make([]string, 0, len(resp.Items))
		for _, it := range resp.Items {
			out = append(out, it.ID)
		}
		return out
	}

	code, resp := search("")
	require.Equal(t, http.StatusOK, code)
	assert.Equal(t, []string{"n1"}, ids(resp), "不选分区时和以前一样")
	code, resp = search("adult")
	require.Equal(t, http.StatusOK, code)
	assert.Equal(t, []string{"a1"}, ids(resp), "成人区不拿综合区的缓存")
	code, resp = search("normal")
	require.Equal(t, http.StatusOK, code)
	assert.Equal(t, []string{"n1"}, ids(resp))
	assert.Equal(t, []string{"", "adult", "normal"}, mt.seen(), "分区写进了搜索条件")

	code, _ = search("all")
	assert.Equal(t, http.StatusBadRequest, code, "只认 normal、adult")
	assert.Len(t, mt.seen(), 3, "非法的分区不发起搜索")
}
