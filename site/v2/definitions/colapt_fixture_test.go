package definitions

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	v2 "github.com/sunerpy/pt-tools/site/v2"
)

func init() {
	RegisterFixtureSuite(FixtureSuite{
		SiteID:   "colapt",
		Search:   testColaPTSearch,
		Detail:   testColaPTDetail,
		UserInfo: testColaPTUserInfo,
	})
}

// --- Fixtures (anonymized ReelCore / M-Team-compatible API payloads) ---

const colaptSearchFixtureJSON = `{
    "data": [
        {
            "id": 44001,
            "name": "Sample.Anime.2025.1080p.BluRay.x265-GRP",
            "smallDescr": "示例动画 1080p",
            "size": 17179869184,
            "createdDate": 1736908200000,
            "status": {
                "seeders": 42,
                "leechers": 3,
                "timesCompleted": 120,
                "discount": "FREE",
                "discountEndTime": 4076049600000
            },
            "category": 405
        },
        {
            "id": 44002,
            "name": "Sample.Movie.2024.2160p.WEB-DL-GRP",
            "smallDescr": "示例电影 4K",
            "size": 10737418240,
            "createdDate": "2025-01-14 20:00:00",
            "status": {
                "seeders": 18,
                "leechers": 1,
                "timesCompleted": 65,
                "discount": "NORMAL",
                "discountEndTime": null
            },
            "category": 401
        }
    ],
    "total": 2
}`

const colaptUserInfoFixtureJSON = `{
    "id": 10086,
    "username": "sample_cola_user",
    "createdDate": 1710475200000,
    "role": 2,
    "memberCount": {
        "uploaded": 549755813888,
        "downloaded": 10737418240,
        "bonus": 1234.56,
        "shareRate": 51.2
    },
    "memberStatus": {
        "vip": false
    }
}`

const colaptDetailFixtureJSON = `{
    "id": 44001,
    "name": "Sample.Anime.2025.1080p.BluRay.x265-GRP",
    "smallDescr": "示例动画 1080p",
    "size": 17179869184,
    "createdDate": 1736908200000,
    "status": {
        "seeders": 42,
        "leechers": 3,
        "timesCompleted": 120,
        "discount": "FREE",
        "discountEndTime": 4076049600000
    },
    "category": 405
}`

func getColaPTDef(t *testing.T) *v2.SiteDefinition {
	t.Helper()
	def, ok := v2.GetDefinitionRegistry().Get("colapt")
	require.True(t, ok, "colapt definition not found")
	return def
}

func newTestColaPTDriver(def *v2.SiteDefinition) *v2.MTorrentDriver {
	driver := v2.NewMTorrentDriver(v2.MTorrentDriverConfig{
		BaseURL: "https://api.colapt.com",
		APIKey:  "FAKE_COLAPT_API_KEY_12345",
	})
	driver.SetSiteDefinition(def)
	return driver
}

func testColaPTSearch(t *testing.T) {
	RequireNoSecrets(t, "colapt_search", colaptSearchFixtureJSON)
	def := getColaPTDef(t)
	driver := newTestColaPTDriver(def)

	items, err := driver.ParseSearch(v2.MTorrentResponse{
		Code:    "0",
		Message: "success",
		Data:    json.RawMessage(colaptSearchFixtureJSON),
	})
	require.NoError(t, err)
	require.Len(t, items, 2)

	first := items[0]
	assert.Equal(t, "44001", first.ID)
	assert.Equal(t, "Sample.Anime.2025.1080p.BluRay.x265-GRP", first.Title)
	assert.Equal(t, "示例动画 1080p", first.Subtitle)
	assert.Equal(t, int64(17179869184), first.SizeBytes)
	assert.Equal(t, int64(1736908200), first.UploadedAt)
	assert.Equal(t, 42, first.Seeders)
	assert.Equal(t, 3, first.Leechers)
	assert.Equal(t, 120, first.Snatched)
	assert.Equal(t, v2.DiscountFree, first.DiscountLevel)
	assert.Equal(t, v2.FreeUntil, first.Promotion(time.Now()).Validity)

	second := items[1]
	assert.Equal(t, "44002", second.ID)
	assert.Equal(t, v2.DiscountNone, second.DiscountLevel)
	assert.Equal(t, v2.FreeNotFree, second.Promotion(time.Now()).Validity)
}

func testColaPTDetail(t *testing.T) {
	RequireNoSecrets(t, "colapt_detail", colaptDetailFixtureJSON)
	resp := v2.MTorrentResponse{
		Code:    "0",
		Message: "SUCCESS",
		Data:    json.RawMessage(colaptDetailFixtureJSON),
	}
	var detail v2.MTorrentTorrent
	require.NoError(t, json.Unmarshal(resp.Data, &detail))
	assert.Equal(t, "44001", detail.ID)
	assert.Equal(t, "Sample.Anime.2025.1080p.BluRay.x265-GRP", detail.Name)
	assert.Equal(t, "17179869184", detail.Size)
	assert.Equal(t, 42, detail.Status.Seeders.Int())
	assert.Equal(t, "FREE", detail.Status.Discount)
	assert.Equal(t, "405", detail.Category)
}

func testColaPTUserInfo(t *testing.T) {
	RequireNoSecrets(t, "colapt_userinfo", colaptUserInfoFixtureJSON)
	def := getColaPTDef(t)
	driver := newTestColaPTDriver(def)

	info, err := driver.ParseUserInfo(v2.MTorrentResponse{
		Code:    "0",
		Message: "success",
		Data:    json.RawMessage(colaptUserInfoFixtureJSON),
	})
	require.NoError(t, err)
	assert.Equal(t, "10086", info.UserID)
	assert.Equal(t, "sample_cola_user", info.Username)
	assert.Equal(t, int64(549755813888), info.Uploaded)
	assert.Equal(t, int64(10737418240), info.Downloaded)
	assert.InDelta(t, 1234.56, info.Bonus, 0.001)
	assert.InDelta(t, 51.2, info.Ratio, 0.01)
	assert.Equal(t, int64(1710475200), info.JoinDate)
	assert.Equal(t, int64(0), info.LastAccess)
}

func TestColaPT_Fixtures_NoSecrets(t *testing.T) {
	fixtures := map[string]string{
		"search": colaptSearchFixtureJSON,
		"user":   colaptUserInfoFixtureJSON,
		"detail": colaptDetailFixtureJSON,
	}
	for name, data := range fixtures {
		t.Run(name, func(t *testing.T) {
			RequireNoSecrets(t, name, data)
		})
	}
}
