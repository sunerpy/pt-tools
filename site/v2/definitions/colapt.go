package definitions

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"go.uber.org/zap"

	v2 "github.com/sunerpy/pt-tools/site/v2"
	"github.com/sunerpy/pt-tools/utils/httpclient"
)

const (
	colaAPI = "https://api.colapt.com"
	colaWeb = "https://www.colapt.com"
)

// ColaPT 有两套互不通用的接口。#1005 提供了 mTorrent 兼容响应的结构；#1066 的
// read + download Key 调 profile 被拒绝，成功样本来自网页会话（ReelCore /api/v1）。
// 明确配置会话后只用原生只读接口，不在任何请求失败后换一组凭据重试。
var ColaPTDefinition = &v2.SiteDefinition{
	ID: "colapt", Name: "ColaPT", Aka: []string{"可乐", "可乐PT", "Cola PT"},
	Description: "可乐 PT（ReelCore）。API Key 使用兼容接口；另填会话 Cookie 切换到只读搜索与统计。",
	Schema:      v2.SchemaMTorrent, AuthMethod: v2.AuthMethodCookieAndAPIKey,
	URLs: []string{colaAPI + "/"}, WebURL: colaWeb + "/",
	RateLimit: 0.5, RateBurst: 2,
	Attendance:   &v2.AttendanceConfig{Unsupported: "ColaPT 的签到方式尚未核实，暂不支持自动签到"},
	CreateDriver: createColaPTSite,
	ManualCookie: colaSessionCookie,
	UserInfo: &v2.UserInfoConfig{
		Process: []v2.UserInfoProcess{{
			RequestConfig: v2.RequestConfig{URL: "/api/member/profile", Method: http.MethodPost, ResponseType: "json"},
			Fields:        []string{"id", "name", "uploaded", "downloaded", "bonus", "lastAccessAt"},
		}},
		Selectors: map[string]v2.FieldSelector{
			"id": {Selector: []string{"data.id"}}, "name": {Selector: []string{"data.username"}},
			"uploaded":     {Selector: []string{"data.memberCount.uploaded"}},
			"downloaded":   {Selector: []string{"data.memberCount.downloaded"}},
			"bonus":        {Selector: []string{"data.memberCount.bonus"}},
			"lastAccessAt": {Selector: []string{"data.lastModifiedDate", "data.memberStatus.lastBrowse"}},
		},
	},
}

func init() { v2.RegisterSiteDefinition(ColaPTDefinition) }

type colaDriver struct {
	base, key, session string
	client             *v2.RetryableHTTPClient
}

func colaSessionCookie(raw string) (string, error) {
	req := http.Request{Header: http.Header{"Cookie": {raw}}}
	sessions := req.CookiesNamed("reelcore_session")
	if v2.ValidateCookie(raw) != nil || len(sessions) != 1 || strings.TrimSpace(sessions[0].Value) == "" {
		return "", errors.New("ColaPT 的 Cookie 须包含唯一且非空的 reelcore_session")
	}
	return sessions[0].String(), nil
}

// 原生会话没有按种子编号取详情的契约，不向调用方暴露详情抓取能力。
type colaReadOnlySite struct {
	*v2.BaseSite[v2.MTorrentRequest, json.RawMessage]
}

func (*colaReadOnlySite) GetDetailFetcher() v2.TorrentDetailFetcher { return nil }
func (*colaReadOnlySite) SearchMode() string                        { return "reelcore-media" }

func createColaPTSite(c v2.SiteConfig, log *zap.Logger) (v2.Site, error) {
	var opts v2.MTorrentOptions
	if json.Unmarshal(c.Options, &opts) != nil || strings.TrimSpace(opts.APIKey) == "" {
		return nil, errors.New("ColaPT 需要填写 API Key")
	}
	base := strings.TrimRight(c.BaseURL, "/")
	if base == "" {
		base = colaAPI
	}
	// X-API-Key、X-CSRF-Token 不是 net/http 自动隔离的请求头。禁止跟随重定向，
	// 包括领取下载地址后的 GET。重试由 BaseSite 统一限速，客户端不重复提交。
	client := v2.NewRetryableHTTPClient(&http.Client{
		Timeout: 30 * time.Second, Transport: httpclient.SiteTransport(),
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}, v2.RetryConfig{}, nil)
	d := &colaDriver{base: base, client: client}
	if strings.TrimSpace(opts.Cookie) == "" {
		d.key = strings.TrimSpace(opts.APIKey)
	} else {
		session, err := colaSessionCookie(opts.Cookie)
		if err != nil {
			return nil, err
		}
		d.session = session
		if base == colaAPI {
			d.base = colaWeb
		}
	}
	site := v2.NewBaseSite(d, v2.BaseSiteConfig{
		ID: c.ID, Name: c.Name, Kind: v2.SiteMTorrent, RateLimit: c.RateLimit, RateBurst: c.RateBurst, Logger: log,
	})
	if d.session != "" {
		return &colaReadOnlySite{site}, nil
	}
	return site, nil
}

// do 不把原始错误、URL、正文或签名带出驱动。下载地址请求不携带任何认证头。
func (d *colaDriver) do(ctx context.Context, method, endpoint string, body []byte, headers http.Header) ([]byte, error) {
	req, err := http.NewRequestWithContext(httpclient.WithSiteID(ctx, "colapt"), method, endpoint, bytes.NewReader(body))
	if err != nil {
		return nil, errors.New("ColaPT 请求地址无效")
	}
	req.Header = headers
	resp, err := d.client.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, v2.ErrNetworkError
	}
	defer resp.Body.Close()
	const maxBody = 16 << 20
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxBody+1))
	if err != nil {
		return nil, v2.ErrNetworkError
	}
	if len(data) > maxBody {
		return nil, fmt.Errorf("ColaPT 响应过大: %w", v2.ErrParseError)
	}
	result := v2.HTTPResponse{Body: data, StatusCode: resp.StatusCode, Headers: resp.Header}
	if result.IsCloudflareChallenge() {
		return nil, v2.ErrCloudflareChallenge
	}
	switch resp.StatusCode {
	case http.StatusOK:
		return data, nil
	case http.StatusUnauthorized, http.StatusForbidden:
		if d.session != "" {
			return nil, v2.ErrSessionExpired
		}
		if bytes.Contains(data, []byte(`"api_key_scope_denied"`)) {
			return nil, fmt.Errorf("ColaPT 兼容接口权限不足（api_key_scope_denied），请检查 API Key 权限或配置只读 Cookie: %w", v2.ErrInvalidCredentials)
		}
		return nil, v2.ErrInvalidCredentials
	case http.StatusTooManyRequests:
		return nil, v2.ErrRateLimited
	default:
		return nil, &v2.HTTPStatusError{Code: resp.StatusCode}
	}
}

// 只从已登录会话读取 CSRF，不持久化或自动登录。只转发这一项会话 Cookie。
func (d *colaDriver) nativeGet(ctx context.Context, path string) ([]byte, error) {
	header := http.Header{"Accept": {"application/json"}, "Cookie": {d.session}}
	data, err := d.do(ctx, http.MethodGet, d.base+"/api/v1/me", nil, header)
	if err != nil {
		return nil, err
	}
	var me struct {
		Session struct {
			CSRF string `json:"csrf_token"`
		}
	}
	if json.Unmarshal(data, &me) != nil || me.Session.CSRF == "" {
		return nil, fmt.Errorf("ColaPT 会话响应缺少 CSRF: %w", v2.ErrParseError)
	}
	header.Set("X-CSRF-Token", me.Session.CSRF)
	return d.do(ctx, http.MethodGet, d.base+path, nil, header)
}

// 兼容接口只读 mTorrent 的 code 和 data。错误内容可能带有令牌或签名。
func (d *colaDriver) Execute(ctx context.Context, req v2.MTorrentRequest) (json.RawMessage, error) {
	if d.session != "" {
		if req.Method != http.MethodGet {
			return nil, v2.ErrNotImplemented
		}
		return d.nativeGet(ctx, req.Endpoint)
	}
	body, err := json.Marshal(req.Body)
	if err != nil {
		return nil, err
	}
	contentType := "application/json"
	if form, ok := req.Body.(string); ok {
		contentType = "application/x-www-form-urlencoded"
		body = []byte(form)
	}
	data, err := d.do(ctx, http.MethodPost, d.base+req.Endpoint, body, http.Header{
		"X-Api-Key": {d.key}, "Content-Type": {contentType}, "Accept": {"application/json"},
	})
	if err != nil {
		return nil, err
	}
	var envelope v2.MTorrentResponse
	if json.Unmarshal(data, &envelope) != nil || len(envelope.Data) == 0 && envelope.Code == "" {
		return nil, v2.ErrParseError
	}
	if !envelope.Code.IsSuccess() {
		return nil, errors.New("ColaPT 兼容接口拒绝了请求，请检查权限")
	}
	return envelope.Data, nil
}

func (d *colaDriver) PrepareSearch(q v2.SearchQuery) (v2.MTorrentRequest, error) {
	if d.session == "" {
		return (&v2.MTorrentDriver{}).PrepareSearch(q)
	}
	size := q.PageSize
	if size <= 0 {
		size = 50
	}
	params := url.Values{"q": {q.Keyword}, "page": {strconv.Itoa(max(1, q.Page))}, "page_size": {strconv.Itoa(size)}}
	return v2.MTorrentRequest{Method: http.MethodGet, Endpoint: "/api/v1/media?" + params.Encode()}, nil
}

func (d *colaDriver) ParseSearch(data json.RawMessage) ([]v2.TorrentItem, error) {
	if d.session != "" {
		return colaMedia(data)
	}
	var result struct{ Data []colaTorrent }
	if json.Unmarshal(data, &result) != nil || result.Data == nil {
		return nil, v2.ErrParseError
	}
	items := make([]v2.TorrentItem, 0, len(result.Data))
	for _, row := range result.Data {
		item, err := row.item()
		if err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, nil
}

// ReelCore 一条媒体记录有多个版本。版本 ID 不保证等于兼容接口的种子 ID，
// 加前缀避免切换凭据后重用历史搜索结果下载错种。样本里 accounting_applied=false，
// best_promotion 或 download.num=0 都不能证明这个版本按免费计费。
func colaMedia(data []byte) ([]v2.TorrentItem, error) {
	var page struct {
		Items []struct {
			Media struct {
				Category string
				IMDb     string `json:"imdb_id"`
				Douban   string `json:"douban_id"`
			}
			Versions []struct {
				ID                             int64
				Title                          string `json:"release_name"`
				Subtitle                       string
				Size                           json.Number `json:"size_bytes"`
				Seeders, Leechers, Completions int
				Published                      time.Time `json:"published_at"`
				DownloadAllowed                bool      `json:"download_allowed"`
			}
		}
	}
	if json.Unmarshal(data, &page) != nil || page.Items == nil {
		return nil, v2.ErrParseError
	}
	var items []v2.TorrentItem
	for _, m := range page.Items {
		if m.Versions == nil {
			return nil, v2.ErrParseError
		}
		for _, v := range m.Versions {
			if !v.DownloadAllowed {
				continue
			}
			size, err := v.Size.Int64()
			if err != nil || size <= 0 || v.ID <= 0 || v.Title == "" {
				return nil, v2.ErrParseError
			}
			item := v2.TorrentItem{
				ID: fmt.Sprintf("version-%d", v.ID), Title: v.Title, Subtitle: v.Subtitle,
				SizeBytes: size, Seeders: v.Seeders, Leechers: v.Leechers, Snatched: v.Completions,
				IMDbID: v2.NormalizeIMDbID(m.Media.IMDb), DoubanID: v2.NormalizeDoubanID(m.Media.Douban),
				Category: m.Media.Category, DiscountLevel: v2.DiscountNone,
			}
			if !v.Published.IsZero() {
				item.UploadedAt = v.Published.Unix()
			}
			items = append(items, item)
		}
	}
	return items, nil
}

// #1005 的编号、体积、时间、计数会是 JSON 数字。只在本驱动转换，不改变 M-Team。
type colaTorrent struct {
	ID, Size, Category json.Number
	Name, SmallDescr   string
	CreatedDate        json.RawMessage
	Status             struct {
		Seeders, Leechers, TimesCompleted v2.FlexInt
		Discount                          string
		DiscountEndTime                   json.RawMessage
	}
}

func colaTime(raw json.RawMessage) int64 {
	s := strings.Trim(string(raw), `"`)
	if n, err := strconv.ParseInt(s, 10, 64); err == nil && n > 0 {
		switch len(s) {
		case 10:
			return n
		case 13:
			return n / 1000
		}
	}
	for _, layout := range []string{time.RFC3339, "2006-01-02T15:04:05.000-0700", "2006-01-02 15:04:05"} {
		if t, err := v2.ParseTimeInCST(layout, s); err == nil {
			return t.Unix()
		}
	}
	return 0
}

func (row *colaTorrent) item() (v2.TorrentItem, error) {
	id, err := row.ID.Int64()
	size, sizeErr := row.Size.Int64()
	if err != nil || id <= 0 || sizeErr != nil || size <= 0 || row.Name == "" {
		return v2.TorrentItem{}, v2.ErrParseError
	}
	item := v2.TorrentItem{
		ID: row.ID.String(), Title: row.Name, Subtitle: row.SmallDescr, SizeBytes: size,
		Seeders: row.Status.Seeders.Int(), Leechers: row.Status.Leechers.Int(), Snatched: row.Status.TimesCompleted.Int(),
		SourceSite: "colapt", Category: row.Category.String(), FetchedAt: time.Now().UTC(), UploadedAt: colaTime(row.CreatedDate),
		DownloadURL: "/api/site/colapt/torrent/" + row.ID.String() + "/download", DiscountLevel: v2.DiscountNone,
	}
	if row.SmallDescr != "" {
		item.Tags = []string{row.SmallDescr}
	}
	if end := colaTime(row.Status.DiscountEndTime); end > 0 {
		item.DiscountEndTime = time.Unix(end, 0).UTC()
	}
	if item.DiscountEndTime.IsZero() || item.DiscountEndTime.After(item.FetchedAt) {
		switch level := v2.DiscountLevel(row.Status.Discount); level {
		case v2.DiscountFree, v2.Discount2xFree, v2.Discount2xUp, v2.Discount2x50, v2.DiscountPercent30, v2.DiscountPercent50, v2.DiscountPercent70:
			item.DiscountLevel = level
		}
	}
	return item, nil
}

func (d *colaDriver) GetTorrentDetail(ctx context.Context, id, _, _ string) (*v2.TorrentItem, error) {
	if d.session != "" {
		return nil, fmt.Errorf("ColaPT 原生接口暂不支持按编号取详情: %w", v2.ErrTorrentDetailUnavailable)
	}
	req, err := d.PrepareDownload(id)
	if err != nil {
		return nil, err
	}
	req.Endpoint = "/api/torrent/detail"
	raw, err := d.Execute(ctx, req)
	if err != nil {
		return nil, err
	}
	var row colaTorrent
	if json.Unmarshal(raw, &row) != nil || row.ID.String() != id {
		return nil, v2.ErrParseError
	}
	item, err := row.item()
	if err != nil {
		return nil, err
	}
	return &item, nil
}

func (d *colaDriver) PrepareDownload(id string) (v2.MTorrentRequest, error) {
	if d.session != "" {
		return v2.MTorrentRequest{}, fmt.Errorf("ColaPT 原生接口仅支持搜索和统计，暂不支持下载: %w", v2.ErrNotImplemented)
	}
	if n, err := strconv.ParseInt(id, 10, 64); err != nil || n <= 0 || strconv.FormatInt(n, 10) != id {
		return v2.MTorrentRequest{}, v2.ErrInvalidTorrentID
	}
	return (&v2.MTorrentDriver{}).PrepareDownload(id)
}

func (d *colaDriver) ParseDownload(raw json.RawMessage) ([]byte, error) {
	return d.ParseDownloadContext(context.Background(), raw)
}

func (d *colaDriver) ParseDownloadContext(ctx context.Context, raw json.RawMessage) ([]byte, error) {
	var target string
	if d.session != "" || json.Unmarshal(raw, &target) != nil {
		return nil, v2.ErrParseError
	}
	u, err := url.Parse(target)
	if err != nil || u.User != nil || u.Host == "" || u.Fragment != "" {
		return nil, v2.ErrParseError
	}
	// 兼容接口签发的绝对地址才可用，不拼接路径、不转发 Key，不接受第三方站点。
	origin := u.Scheme + "://" + u.Host
	if origin != d.base && (d.base != colaAPI || origin != colaWeb) {
		return nil, errors.New("ColaPT 下载地址不属于当前站点")
	}
	data, err := d.do(ctx, http.MethodGet, target, nil, http.Header{"Accept": {"application/x-bittorrent"}})
	if err != nil {
		return nil, err
	}
	if err = v2.ValidateTorrentFile(data); err != nil {
		return nil, fmt.Errorf("ColaPT 未返回种子文件: %w", v2.ErrParseError)
	}
	return data, nil
}

// 两种接口都用计费流量算分享率，实际流量另存。计费字段缺失时整次失败，
// 防止发布错误的 0 值或把实际下载量送进分享率保护。
func colaStats(id json.Number, username string, up, down, ratio, bonus json.Number) (v2.UserInfo, error) {
	uid, uidErr := id.Int64()
	uploaded, upErr := up.Int64()
	downloaded, downErr := down.Int64()
	if uidErr != nil || uid <= 0 || strings.TrimSpace(username) == "" || upErr != nil || downErr != nil || uploaded < 0 || downloaded < 0 {
		return v2.UserInfo{}, fmt.Errorf("ColaPT 账户或计费流量字段不完整: %w", v2.ErrParseError)
	}
	info := v2.UserInfo{Username: username, UserID: id.String(), Uploaded: uploaded, Downloaded: downloaded}
	if r, err := ratio.Float64(); err == nil && r >= 0 {
		info.Ratio = r
	} else if downloaded > 0 {
		info.Ratio = float64(uploaded) / float64(downloaded)
	}
	if bonus != "" {
		points, err := bonus.Float64()
		if err != nil {
			return v2.UserInfo{}, v2.ErrParseError
		}
		info.Bonus = points
	}
	return info, nil
}

func (d *colaDriver) nativeStats(ctx context.Context) (v2.UserInfo, error) {
	data, err := d.nativeGet(ctx, "/api/v1/me/stats")
	if err != nil {
		return v2.UserInfo{}, err
	}
	var stats struct {
		User struct {
			ID       json.Number
			Username string
		}
		Rank              string          `json:"class_name"`
		Joined            json.RawMessage `json:"joined_at"`
		Upload            json.Number     `json:"billed_uploaded_bytes"`
		Download          json.Number     `json:"billed_downloaded_bytes"`
		RawUpload         json.Number     `json:"raw_uploaded_bytes"`
		RawDownload       json.Number     `json:"raw_downloaded_bytes"`
		Ratio             json.Number
		Points            json.Number `json:"points_balance"`
		Seeding, Leeching int
		Size              json.Number `json:"seeding_bytes"`
		Unread            int         `json:"unread_messages"`
	}
	if json.Unmarshal(data, &stats) != nil {
		return v2.UserInfo{}, v2.ErrParseError
	}
	info, err := colaStats(stats.User.ID, stats.User.Username, stats.Upload, stats.Download, stats.Ratio, stats.Points)
	if err != nil {
		return v2.UserInfo{}, err
	}
	info.TrueUploaded, _ = stats.RawUpload.Int64()
	info.TrueDownloaded, _ = stats.RawDownload.Int64()
	info.Rank, info.LevelName = stats.Rank, stats.Rank
	info.JoinDate = colaTime(stats.Joined)
	info.Seeding, info.SeederCount = stats.Seeding, stats.Seeding
	info.Leeching, info.LeecherCount = stats.Leeching, stats.Leeching
	info.UnreadMessageCount = stats.Unread
	if stats.Seeding > 0 {
		info.SeederSize, err = stats.Size.Int64()
		if err != nil || info.SeederSize <= 0 {
			return info, &v2.PartialUserInfoError{Missing: []string{"seederSize"}, Err: v2.ErrSeedingSizeUnknown}
		}
	}
	return info, nil
}

func (d *colaDriver) compat(ctx context.Context, path string, body, out any) error {
	data, err := d.Execute(ctx, v2.MTorrentRequest{Method: http.MethodPost, Endpoint: path, Body: body})
	if err != nil {
		return err
	}
	if json.Unmarshal(data, out) != nil {
		return v2.ErrParseError
	}
	return nil
}

func (d *colaDriver) GetUserInfo(ctx context.Context) (v2.UserInfo, error) {
	if d.session != "" {
		return d.nativeStats(ctx)
	}
	var profile struct {
		ID                            json.Number
		Username                      string
		Role                          json.Number
		CreatedDate, LastModifiedDate json.RawMessage
		MemberStatus                  struct{ LastBrowse, LastLogin json.RawMessage }
		MemberCount                   struct{ Uploaded, Downloaded, TrueUploaded, TrueDownloaded, ShareRate, Bonus json.Number }
	}
	if err := d.compat(ctx, "/api/member/profile", struct{}{}, &profile); err != nil {
		return v2.UserInfo{}, err
	}
	c := profile.MemberCount
	info, err := colaStats(profile.ID, profile.Username, c.Uploaded, c.Downloaded, c.ShareRate, c.Bonus)
	if err != nil {
		return v2.UserInfo{}, err
	}
	info.TrueUploaded, _ = c.TrueUploaded.Int64()
	info.TrueDownloaded, _ = c.TrueDownloaded.Int64()
	info.LevelID, _ = strconv.Atoi(profile.Role.String())
	info.JoinDate = colaTime(profile.CreatedDate)
	info.LastAccess = colaTime(profile.LastModifiedDate)
	if info.LastAccess == 0 {
		info.LastAccess = colaTime(profile.MemberStatus.LastBrowse)
	}
	info.LastLogin = colaTime(profile.MemberStatus.LastLogin)

	// 与 M-Team 一样，只有补充信息取不到时返回部分结果。无时魔就标缺失，
	// 不拿积分增量推算，签到与发布奖励会污染估算。
	partial := &v2.PartialUserInfoError{}
	miss := func(reason error, fields ...string) {
		partial.Missing = append(partial.Missing, fields...)
		if partial.Err == nil {
			partial.Err = reason
		}
	}
	var bonus struct{ FormulaParams struct{ FinalBs json.Number } }
	if err = d.compat(ctx, "/api/tracker/mybonus", struct{}{}, &bonus); err != nil {
		miss(err, "bonusPerHour")
	} else if value, e := bonus.FormulaParams.FinalBs.Float64(); e == nil {
		info.BonusPerHour = value
	} else {
		miss(v2.ErrBonusInfoUnavailable, "bonusPerHour")
	}

	var peers struct{ Seeder, Leecher json.Number }
	peerErr := d.compat(ctx, "/api/tracker/myPeerStatus", struct{}{}, &peers)
	leeching, leechErr := strconv.Atoi(peers.Leecher.String())
	if peerErr != nil || leechErr != nil || leeching < 0 {
		miss(v2.ErrPeerStatsUnavailable, "leeching")
	} else {
		info.Leeching, info.LeecherCount = leeching, leeching
	}
	seeding, seedErr := strconv.Atoi(peers.Seeder.String())
	known := peerErr == nil && seedErr == nil && seeding >= 0
	if known {
		info.Seeding, info.SeederCount = seeding, seeding
	}
	if !known || seeding > 0 {
		count, size, readErr := d.seeding(ctx, profile.ID)
		switch {
		case readErr != nil && !known:
			miss(readErr, "seeding", "seederSize")
		case readErr != nil:
			miss(readErr, "seederSize")
		case known && count != seeding:
			miss(v2.ErrSeedingSizeUnknown, "seederSize")
		default:
			info.Seeding, info.SeederCount, info.SeederSize = count, count, size
		}
	}
	if ctx.Err() != nil {
		return v2.UserInfo{}, ctx.Err()
	}
	if len(partial.Missing) > 0 {
		return info, partial
	}
	return info, nil
}

// ReelCore 的兼容列表可能不给 totalPages 和 total。只有最后一页和已知总数
// 一致时才报告总体积。超出保护上限或中途失败，保留上次的统计。
func (d *colaDriver) seeding(ctx context.Context, id json.Number) (int, int64, error) {
	const pageSize = 100
	count, size := 0, int64(0)
	for page := 1; page <= 20; page++ {
		if page > 1 {
			select {
			case <-ctx.Done():
				return 0, 0, ctx.Err()
			case <-time.After(time.Second):
			}
		}
		var list struct {
			Total, TotalPages *json.Number
			Data              []struct{ Torrent struct{ Size json.Number } }
		}
		body := map[string]any{"userid": id, "type": "SEEDING", "pageNumber": page, "pageSize": pageSize}
		if err := d.compat(ctx, "/api/member/getUserTorrentList", body, &list); err != nil {
			return 0, 0, err
		}
		if list.Data == nil {
			return 0, 0, v2.ErrSeedingSizeUnknown
		}
		for _, row := range list.Data {
			n, err := row.Torrent.Size.Int64()
			if err != nil || n <= 0 || size+n < size {
				return 0, 0, v2.ErrSeedingSizeUnknown
			}
			size += n
			count++
		}
		last := len(list.Data) < pageSize
		if list.TotalPages != nil {
			pages, err := strconv.Atoi(list.TotalPages.String())
			if err != nil || pages < 0 || pages > 20 {
				return 0, 0, v2.ErrSeedingSizeUnknown
			}
			last = page >= pages
		}
		if list.Total != nil {
			n, err := strconv.Atoi(list.Total.String())
			if err != nil || count > n || last && n != count {
				return 0, 0, v2.ErrSeedingSizeUnknown
			}
			last = n == count
		}
		if last {
			return count, size, nil
		}
		if len(list.Data) == 0 {
			return 0, 0, v2.ErrSeedingSizeUnknown
		}
	}
	return 0, 0, v2.ErrSeedingSizeUnknown
}
