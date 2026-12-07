package v2

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestMTorrentFlex_NumericAndTimestampUnmarshal(t *testing.T) {
	t.Run("UserInfo numeric fields and ms timestamp in CST", func(t *testing.T) {
		raw := `{
			"id": 12345,
			"username": "alice",
			"role": 3,
			"createdDate": 1710475200000,
			"lastModifiedDate": null,
			"memberCount": {
				"uploaded": 1073741824,
				"downloaded": 0,
				"bonus": 987.65,
				"shareRate": 12.34
			}
		}`
		var u MTorrentUserInfo
		require.NoError(t, json.Unmarshal([]byte(raw), &u))
		assert.Equal(t, "12345", u.ID)
		assert.Equal(t, "3", u.Role)
		assert.Equal(t, "2024-03-15 12:00:00", u.CreatedDate)
		assert.Equal(t, "", u.LastModifiedDate)
		assert.Equal(t, "1073741824", u.MemberCount.Uploaded)
		assert.Equal(t, "987.65", u.MemberCount.Bonus)

		// Round-trip through ParseTimeInCST must match original Unix timestamp regardless of host TZ.
		parsed, err := ParseTimeInCST(mteamTimeLayout, u.CreatedDate)
		require.NoError(t, err)
		assert.Equal(t, int64(1710475200), parsed.Unix())
	})

	t.Run("Torrent numeric fields and status discountEndTime", func(t *testing.T) {
		raw := `{
			"id": 999,
			"name": "Test.Release",
			"size": 2147483648,
			"category": 405,
			"createdDate": 1736908200,
			"status": {
				"discount": "FREE",
				"discountEndTime": 1736994600000
			}
		}`
		var tr MTorrentTorrent
		require.NoError(t, json.Unmarshal([]byte(raw), &tr))
		assert.Equal(t, "999", tr.ID)
		assert.Equal(t, "2147483648", tr.Size)
		assert.Equal(t, "405", tr.Category)
		assert.Equal(t, "2025-01-15 10:30:00", tr.CreatedDate)
		assert.Equal(t, "2025-01-16 10:30:00", tr.Status.DiscountEndTime)
	})

	t.Run("Non-numeric values are not stringified", func(t *testing.T) {
		raw := []byte(`{"id": true, "extra": {"a": 1}}`)
		out, err := stringifyJSONFields(raw, []string{"id", "extra"}, nil)
		require.NoError(t, err)
		assert.Equal(t, string(raw), string(out))
	})
}

func TestMTorrentDriver_OptionalPeerAndSeedingFields(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/api/tracker/myPeerStatus":
			// ReelCore omits leecher
			_, _ = w.Write([]byte(`{"code":"0","message":"SUCCESS","data":{"seeder":"12"}}`))
		case "/api/member/getUserTorrentList":
			// ReelCore omits totalPages and total
			_, _ = w.Write([]byte(`{"code":"0","message":"SUCCESS","data":{"data":[{"torrent":{"size":"1000"}},{"torrent":{"size":"2500"}}]}}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	driver := NewMTorrentDriver(MTorrentDriverConfig{
		BaseURL: srv.URL,
		APIKey:  "FAKE_KEY",
	})

	s, l, err := driver.GetPeerStatus(context.Background())
	require.NoError(t, err)
	assert.Equal(t, 12, s)
	assert.Equal(t, 0, l)

	count, size, err := driver.GetSeedingSize(context.Background(), "10086")
	require.NoError(t, err)
	assert.Equal(t, 2, count)
	assert.Equal(t, int64(3500), size)
}
