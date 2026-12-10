package v2

import (
	"encoding/json"
	"strconv"
	"strings"
	"time"
)

const msTimestampThreshold int64 = 100_000_000_000

var mtorrentCSTZone = time.FixedZone("CST", 8*3600)

func isJSONNumber(s string) bool {
	if s == "" {
		return false
	}
	c := s[0]
	return c == '-' || (c >= '0' && c <= '9')
}

// stringifyJSONFields normalizes ReelCore / M-Team-compatible JSON fields where
// upstream sites may return numeric values, Unix timestamps, or null instead of strings.
func stringifyJSONFields(raw []byte, keys []string, unixKeys map[string]bool) ([]byte, error) {
	var m map[string]json.RawMessage
	if err := json.Unmarshal(raw, &m); err != nil {
		return raw, nil
	}
	changed := false
	for _, k := range keys {
		v, ok := m[k]
		if !ok || len(v) == 0 {
			continue
		}
		s := strings.TrimSpace(string(v))
		if s == "null" {
			delete(m, k)
			changed = true
			continue
		}
		if isJSONNumber(s) {
			if unixKeys[k] {
				if ts, err := strconv.ParseInt(s, 10, 64); err == nil && ts > 1_000_000_000 {
					if ts > msTimestampThreshold {
						ts = ts / 1000
					}
					s = time.Unix(ts, 0).In(mtorrentCSTZone).Format(mteamTimeLayout)
				}
			}
			b, err := json.Marshal(s)
			if err == nil {
				m[k] = b
				changed = true
			}
		}
	}
	if !changed {
		return raw, nil
	}
	return json.Marshal(m)
}

func (u *MTorrentUserInfo) UnmarshalJSON(data []byte) error {
	norm, err := stringifyJSONFields(
		data,
		[]string{"id", "role", "createdDate", "lastModifiedDate"},
		map[string]bool{"createdDate": true, "lastModifiedDate": true},
	)
	if err != nil {
		return err
	}
	type Alias MTorrentUserInfo
	var a Alias
	if err := json.Unmarshal(norm, &a); err != nil {
		return err
	}
	*u = MTorrentUserInfo(a)
	return nil
}

func (c *MTorrentMemberCount) UnmarshalJSON(data []byte) error {
	norm, err := stringifyJSONFields(
		data,
		[]string{"uploaded", "downloaded", "trueUploaded", "trueDownloaded", "bonus", "shareRate", "seedtime", "leechtime"},
		nil,
	)
	if err != nil {
		return err
	}
	type Alias MTorrentMemberCount
	var a Alias
	if err := json.Unmarshal(norm, &a); err != nil {
		return err
	}
	*c = MTorrentMemberCount(a)
	return nil
}

func (r *MTorrentPromotionRule) UnmarshalJSON(data []byte) error {
	norm, err := stringifyJSONFields(
		data,
		[]string{"startTime", "endTime"},
		map[string]bool{"startTime": true, "endTime": true},
	)
	if err != nil {
		return err
	}
	type Alias MTorrentPromotionRule
	var a Alias
	if err := json.Unmarshal(norm, &a); err != nil {
		return err
	}
	*r = MTorrentPromotionRule(a)
	return nil
}

func (t *MTorrentTorrent) UnmarshalJSON(data []byte) error {
	norm, err := stringifyJSONFields(
		data,
		[]string{"id", "size", "category", "createdDate", "imdb", "douban"},
		map[string]bool{"createdDate": true},
	)
	if err != nil {
		return err
	}
	var m map[string]json.RawMessage
	if err := json.Unmarshal(norm, &m); err == nil {
		if stRaw, ok := m["status"]; ok && len(stRaw) > 0 {
			if stNorm, err2 := stringifyJSONFields(stRaw, []string{"discountEndTime"}, map[string]bool{"discountEndTime": true}); err2 == nil {
				m["status"] = stNorm
				if rebuilt, err3 := json.Marshal(m); err3 == nil {
					norm = rebuilt
				}
			}
		}
	}
	type Alias MTorrentTorrent
	var a Alias
	if err := json.Unmarshal(norm, &a); err != nil {
		return err
	}
	*t = MTorrentTorrent(a)
	return nil
}
