package definitions

import (
	v2 "github.com/sunerpy/pt-tools/site/v2"
)

var ColaPTDefinition = &v2.SiteDefinition{
	ID:             "colapt",
	Name:           "Cola PT",
	Aka:            []string{"可乐", "可乐PT", "ColaPT", "Cola"},
	Description:    "ReelCore PT 站点（M-Team 兼容 API）",
	Schema:         v2.SchemaMTorrent,
	AuthMethod:     v2.AuthMethodAPIKey,
	RateLimit:      1.0,
	RateBurst:      3,
	URLs:           []string{"https://api.colapt.com"},
	WebURL:         "https://www.colapt.com",
	FaviconURL:     "https://www.colapt.com/favicon.ico",
	TimezoneOffset: "+0800",
	Attendance:     &v2.AttendanceConfig{Unsupported: "Cola PT 为 ReelCore SPA 站点，暂不支持自动签到"},
	UserInfo: &v2.UserInfoConfig{
		PickLast:     []string{"id", "name", "joinTime"},
		RequestDelay: 300,
		Process: []v2.UserInfoProcess{
			{
				RequestConfig: v2.RequestConfig{
					URL:          "/api/member/profile",
					Method:       "POST",
					ResponseType: "json",
				},
				Fields: []string{
					"id", "name", "joinTime", "uploaded", "downloaded",
					"levelName", "levelId", "bonus",
				},
			},
		},
		Selectors: map[string]v2.FieldSelector{
			"id": {
				Selector: []string{"data.id"},
				Filters:  []v2.Filter{{Name: "parseNumber"}},
			},
			"name": {
				Selector: []string{"data.username"},
			},
			"joinTime": {
				Selector: []string{"data.memberStatus.createdDate"},
				Filters:  []v2.Filter{{Name: "parseTime"}},
			},
			"uploaded": {
				Selector: []string{"data.memberCount.uploaded"},
				Filters:  []v2.Filter{{Name: "parseNumber"}},
			},
			"downloaded": {
				Selector: []string{"data.memberCount.downloaded"},
				Filters:  []v2.Filter{{Name: "parseNumber"}},
			},
			"levelName": {
				Selector: []string{"data.role"},
			},
			"levelId": {
				Selector: []string{"data.role"},
				Filters:  []v2.Filter{{Name: "parseNumber"}},
			},
			"bonus": {
				Selector: []string{"data.memberCount.bonus"},
				Filters:  []v2.Filter{{Name: "parseNumber"}},
			},
		},
	},
}

func init() {
	v2.RegisterSiteDefinition(ColaPTDefinition)
}
