package definitions

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/PuerkitoBio/goquery"
	"go.uber.org/zap"

	v2 "github.com/sunerpy/pt-tools/site/v2"
)

// TorrentLeech（torrentleech.org，简称 TL）是站点自己写的程序，不是 NexusPHP、Gazelle 或 Unit3D：
//
//   - 搜索与种子列表走登录后的 JSON 接口 /torrents/browse/list（关键词、分类、免费、分页都是路径段）。
//     返回 torrentList 与 numFound；每行没有磁力链或 info hash。免费看 download_multiplier（0 是免费），
//     不只看 FREELEECH 标签（有免费种不带这个标签）。只看免费时用站点的标签筛选（/facets/tags:FREELEECH），
//     站点只回带这个标签的种子，不带标签的免费种列不出来；本地再按倍率去掉带标签但倍率不是 0 的。
//   - /torrent/{id}：种子详情页。标题 #torrentnameid，下载按钮 a#detailsDownloadButton（有两个同 id 的，
//     另一个是 Download NFO；种子文件那个的地址是 /download/{id}/{文件名}），
//     免费徽章 span.labelfreeleech；体积、分类、发布时间、做种/下载人数、完成数在 td.description 的行里。
//     种子不存在时可能回 HTTP 500，正文写 does not exist，要当作「找不到种子」。
//   - /profile/{username}/view：个人页（顶部也有用户栏），取用户编号、等级、注册日期、最近访问、上传下载与分享率。
//   - /profile/{username}/seeding：做种列表，table#profile-seedingTable 的第 2 列是每个种子的体积
//     （data-sort 是精确字节数，显示的文字只到两位小数）。
//   - 登录走浏览器 Cookie。定点登录、2FA 与 Cloudflare 质询由用户在浏览器里处理；这里只带 Cookie 请求。
//     页面时间按账号的 site timezone 显示，搜索响应会带 userTimeZone（默认 UTC），解析 addedTimestamp 时按它换算。
//
// 列表与详情里的时间都用账号时区显示；这里默认账号时区是 UTC（用户采集时 userTimeZone 为 UTC）。
// 搜索响应带了 userTimeZone 时按它换算；没有或认不出时按 UTC 处理。
var TorrentLeechDefinition = &v2.SiteDefinition{
	ID:          "torrentleech",
	Name:        "TorrentLeech",
	Aka:         []string{"TL"},
	Description: "综合性 PT 站点（英文界面），站点自己写的程序，用 Cookie 访问",
	Schema:      v2.SchemaTorrentLeech,
	AuthMethod:  v2.AuthMethodCookie,
	URLs: []string{
		tlDefaultBaseURL,
		"https://www.torrentleech.me/",
		"https://torrentleech.me/",
		"https://www.torrentleech.cc/",
		"https://www.tleechreload.org/",
		"https://www.tlgetin.cc/",
	},
	TrackerHosts: []string{"tracker.torrentleech.org", "tracker.tleechreload.org"},
	FaviconURL:   "https://www.torrentleech.org/favicon.ico",
	// 站点默认 UTC；响应里给了 userTimeZone 时解析时间按响应换算。
	TimezoneOffset: "+0000",
	RateLimit:      0.24, // 约 4.1 秒一次：Jackett 长期用 4.1 秒间隔避开 429/Cloudflare 质询
	RateBurst:      1,
	// 没有每日签到：TL Points 来自做种，不来自签到（预置的积分页也没有签到入口）。
	Attendance: &v2.AttendanceConfig{Unsupported: "TorrentLeech 没有每日签到，积分按做种计"},
	// 整站 H&R：所有种子（含免费种）都要做种到分享率 1:1 或达到等级最短时长。
	// 最短时长按最高一档 Registered 的 10 天保守保护；可在站点设置里把「H&R 上传量达标（倍）」填成 1，
	// 让下完后上传量达到体积 1 倍的种子按比例路线达标。
	HREnabled:         true,
	HRSeedTimeHours:   240,
	LevelRequirements: tlLevelRequirements,
	CreateDriver:      createTorrentLeechSite,
}

// tlLevelRequirements 按站点用户等级页整理。升级要求注册时长、上传量与分享率；TL Points 加成与 H&R
// 最短做种时长跟着等级走。这里是等级要求本身，H&R 保护时长仍按整站最高的 10 天算。
var tlLevelRequirements = []v2.SiteLevelRequirement{
	{
		ID: 0, Name: "Registered", NameAka: []string{"User"},
		Privilege: "新注册用户的默认等级；TL Points 加成 0%，H&R 最短做种 10 天",
	},
	{
		ID: 1, Name: "Power User", Interval: "P2W", Uploaded: "200GB", Ratio: 1.1,
		Privilege: "TL Points 加成 3%，H&R 最短做种 8 天",
	},
	{
		ID: 2, Name: "Super User", Interval: "P12W", Uploaded: "1TB", Ratio: 2.0,
		Privilege: "TL Points 加成 5%，H&R 最短做种 7 天",
	},
	{
		ID: 3, Name: "Extreme User", Interval: "P24W", Uploaded: "10TB", Ratio: 5.0,
		Privilege: "TL Points 加成 6%，H&R 最短做种 6 天",
	},
	{
		ID: 4, Name: "TL GOD", Interval: "P52W", Uploaded: "50TB", Ratio: 8.0,
		Privilege: "TL Points 加成 8%，H&R 最短做种 4 天",
	},
	{
		ID: 100, Name: "VIP", GroupType: v2.LevelGroupVIP,
		Privilege: "捐赠或管理组授予；TL Points 加成 10%，不受最短做种时长限制",
	},
}

func init() {
	v2.RegisterSiteDefinition(TorrentLeechDefinition)
}

const (
	tlDefaultSiteID  = "torrentleech"
	tlDefaultBaseURL = "https://www.torrentleech.org/"
	tlUserAgent      = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/120.0.0.0 Safari/537.36"
	tlAcceptHTML     = "text/html,application/xhtml+xml,application/xml;q=0.9,*/*;q=0.8"
	tlAcceptJSON     = "application/json, text/javascript, */*; q=0.01"
	tlTimeLayout     = "2006-01-02 15:04:05"
)

// tlPageDelay 是一次操作里两页之间隔多久（个人页、做种页；详情页与种子文件）。测试里调成 0。
var tlPageDelay = 4100 * time.Millisecond

var (
	tlNumericRe      = regexp.MustCompile(`^\d+$`)
	tlProfileViewRe  = regexp.MustCompile(`/profile/([^/'"?]+)/view`)
	tlUserIDRe       = regexp.MustCompile(`userLogUserID\s*=\s*['"](\d+)['"]`)
	tlCategoryHrefRe = regexp.MustCompile(`/categories/(\d+)`)
	tlParentCatRe    = regexp.MustCompile(`parentCategory\s*=\s*["'](\d+)["']`)
	tlDownloadHrefRe = regexp.MustCompile(`^/download/(\d+)(?:/.*)?$`)
	// tlDownloadButtonRe 是详情页上种子下载按钮的路径：/download/{id}/{文件名}，文件名不能空（tlDownloadHrefRe 还用来从别的
	// 链接里认编号，放得宽，按钮另用这一条）
	tlDownloadButtonRe = regexp.MustCompile(`^/download/(\d+)/[^/]`)
	tlRSSDownloadRe    = regexp.MustCompile(`^/rss/download/(\d+)/[^/]+(?:/.*)?$`)
	tlTorrentPageRe    = regexp.MustCompile(`^/torrent/(\d+)/?$`)
	tlSizeRe           = regexp.MustCompile(`(?i)(\d[\d,]*(?:\.\d+)?)\s*([KMGTP]?i?B)\b`)
	tlIntRe            = regexp.MustCompile(`\d[\d,]*`)
	tlFloatRe          = regexp.MustCompile(`\d[\d,]*(?:\.\d+)?`)
	tlParenIntRe       = regexp.MustCompile(`\((\d[\d,]*)\)`)
	tlPeersRe          = regexp.MustCompile(`(?i)(\d[\d,]*)\s+Seeders?\s+and\s+(\d[\d,]*)\s+leechers?`)
	tlOrdinalRe        = regexp.MustCompile(`(?i)\b(\d{1,2})(?:st|nd|rd|th)\b`)
	tlWeekdayRe        = regexp.MustCompile(`(?i)^(?:Monday|Tuesday|Wednesday|Thursday|Friday|Saturday|Sunday),?\s+`)
	tlOffsetRe         = regexp.MustCompile(`(?i)^(?:UTC|GMT)?\s*([+-])\s*(\d{1,2})(?::?(\d{2}))?$`)
	tlLeadingDashRe    = regexp.MustCompile(`(^|\s)-+`)
)

// tlCategoryNames 是 TorrentLeech 分类编号 → 前端用的分类名。编号来自站点分类筛选（facetswoc.categoryID）；
// 8–50 这组与 Jackett/PT-depiler 一致，49/50 是当前站点已有的 PS5 与 Switch 2。
var tlCategoryNames = map[int]string{
	8: "Movies/Cam", 9: "Movies/TS/TC", 11: "Movies/DVDRip", 12: "Movies/DVD-R",
	13: "Movies/Bluray", 14: "Movies/BlurayRip", 15: "Movies/BoxSets", 29: "Movies/Documentaries",
	36: "Movies/Foreign", 37: "Movies/WEBRip", 43: "Movies/HDRip", 47: "Movies/4K",
	26: "TV/Episodes", 27: "TV/BoxSets", 32: "TV/Episodes HD", 44: "TV/Foreign",
	17: "Games/PC", 18: "Games/XBOX", 19: "Games/XBOX360", 20: "Games/PS2", 21: "Games/PS3",
	22: "Games/PSP", 28: "Games/Wii", 30: "Games/Nintendo DS", 39: "Games/PS4", 40: "Games/XBOXONE",
	42: "Games/Mac", 48: "Games/Nintendo Switch", 49: "Games/PS5", 50: "Games/Nintendo Switch 2",
	23: "Apps/PC-ISO", 24: "Apps/Mac", 25: "Apps/Mobile", 33: "Apps/0-day", 38: "Education",
	34: "Anime/Anime", 35: "Anime/Cartoons",
	45: "Books/EBooks", 46: "Books/Comics",
	31: "Music/Audio", 16: "Music/Music videos",
}

// tlParentCategoryNames 是详情页脚本里 parentCategory 的编号（只用于详情里认不出分类链接时兜底）。
var tlParentCategoryNames = map[string]string{
	"1": "Movies", "2": "TV", "4": "Music", "7": "Anime",
}

type tlKind int

const (
	tlKindJSON tlKind = iota
	tlKindHTML
)

type tlRequest struct {
	Path   string
	Kind   tlKind
	Detail bool
	// FreeOnly 只给 JSON 用：站点按 FREELEECH 标签筛，只回带这个标签的种子；驱动在本地再按 download_multiplier
	// 筛一次，去掉带标签但倍率不是 0 的。没有这个标签的免费种站点不会列出来，这里也补不回来。
	FreeOnly bool
	// TorrentID 是按编号下载时请求的种子编号（PrepareDownload 填）：详情页上只认这个编号的下载按钮。
	TorrentID string
}

type tlResponse struct {
	StatusCode int
	Body       []byte
	Document   *goquery.Document
	Search     *tlSearchResponse
	FreeOnly   bool
	TorrentID  string
}

type tlDriver struct {
	baseURL    string
	cookie     string
	siteID     string
	httpClient *v2.SiteHTTPClient
	now        func() time.Time
	// pause 是两页之间的间隔（默认 tlPause）；测试换成自己的，在某一次间隔里取消 ctx。
	pause func(context.Context) error
}

type tlDriverConfig struct {
	BaseURL    string
	Cookie     string
	SiteID     string
	HTTPClient *v2.SiteHTTPClient
	Now        func() time.Time
}

func createTorrentLeechSite(config v2.SiteConfig, logger *zap.Logger) (v2.Site, error) {
	var opts v2.TorrentLeechOptions
	if len(config.Options) > 0 {
		if err := json.Unmarshal(config.Options, &opts); err != nil {
			return nil, fmt.Errorf("parse TorrentLeech options: %w", err)
		}
	}
	if strings.TrimSpace(opts.Cookie) == "" {
		return nil, errors.New("TorrentLeech 站点需要配置 Cookie（在浏览器登录站点设置里的首选地址，默认 www.torrentleech.org，再同步整串 Cookie）")
	}
	siteID := config.ID
	if siteID == "" {
		siteID = tlDefaultSiteID
	}
	baseURL := strings.TrimSpace(config.BaseURL)
	if baseURL == "" {
		baseURL = tlDefaultBaseURL
		if def := v2.GetDefinitionRegistry().GetOrDefault(siteID); def != nil && len(def.URLs) > 0 {
			baseURL = def.URLs[0]
		}
	}
	if logger == nil {
		logger = zap.NewNop()
	}
	driver := newTLDriver(tlDriverConfig{BaseURL: baseURL, Cookie: opts.Cookie, SiteID: siteID})
	return v2.NewBaseSite(driver, v2.BaseSiteConfig{
		ID:        config.ID,
		Name:      config.Name,
		Kind:      v2.SiteTorrentLeech,
		RateLimit: config.RateLimit,
		RateBurst: config.RateBurst,
		Logger:    logger.With(zap.String("site", config.ID)),
	}), nil
}

func newTLDriver(cfg tlDriverConfig) *tlDriver {
	client := cfg.HTTPClient
	if client == nil {
		client = v2.NewSiteHTTPClient(v2.SiteHTTPClientConfig{
			Timeout:   30 * time.Second,
			UserAgent: tlUserAgent,
			SiteID:    cfg.SiteID,
		})
	}
	now := cfg.Now
	if now == nil {
		now = time.Now
	}
	siteID := cfg.SiteID
	if siteID == "" {
		siteID = tlDefaultSiteID
	}
	return &tlDriver{
		baseURL:    strings.TrimRight(strings.TrimSpace(cfg.BaseURL), "/"),
		cookie:     strings.TrimSpace(cfg.Cookie),
		siteID:     siteID,
		httpClient: client,
		now:        now,
		pause:      tlPause,
	}
}

// tlFlexString 接受 JSON 字符串或数字（fid 现在看到的是字符串，站点以后改成数字也照样读）。
type tlFlexString string

func (s *tlFlexString) UnmarshalJSON(b []byte) error {
	b = bytes.TrimSpace(b)
	if bytes.Equal(b, []byte("null")) {
		*s = ""
		return nil
	}
	if len(b) > 0 && b[0] == '"' {
		var v string
		if err := json.Unmarshal(b, &v); err != nil {
			return err
		}
		*s = tlFlexString(v)
		return nil
	}
	var n json.Number
	if err := json.Unmarshal(b, &n); err != nil {
		return fmt.Errorf("fid: %w", err)
	}
	*s = tlFlexString(n.String())
	return nil
}

// tlTags 接受字符串数组、单个字符串（空串当作没有标签）或 null。
type tlTags []string

func (t *tlTags) UnmarshalJSON(b []byte) error {
	b = bytes.TrimSpace(b)
	if bytes.Equal(b, []byte("null")) {
		*t = nil
		return nil
	}
	if len(b) > 0 && b[0] == '"' {
		var s string
		if err := json.Unmarshal(b, &s); err != nil {
			return err
		}
		s = strings.TrimSpace(s)
		if s == "" {
			*t = nil
		} else {
			*t = []string{s}
		}
		return nil
	}
	var vals []string
	if err := json.Unmarshal(b, &vals); err != nil {
		return err
	}
	*t = vals
	return nil
}

type tlTorrent struct {
	FID                tlFlexString `json:"fid"`
	Filename           string       `json:"filename"`
	Name               *string      `json:"name"`
	AddedTimestamp     string       `json:"addedTimestamp"`
	CategoryID         int          `json:"categoryID"`
	Size               int64        `json:"size"`
	Completed          int          `json:"completed"`
	Seeders            int          `json:"seeders"`
	Leechers           int          `json:"leechers"`
	Tags               tlTags       `json:"tags"`
	IMDbID             string       `json:"imdbID"`
	DownloadMultiplier *float64     `json:"download_multiplier"`
}

type tlSearchResponse struct {
	NumFound     int         `json:"numFound"`
	TorrentList  []tlTorrent `json:"torrentList"`
	UserTimeZone string      `json:"userTimeZone"`
	Page         int         `json:"page"`
	PerPage      int         `json:"perPage"`
}

func (d *tlDriver) fetch(ctx context.Context, rawURL, accept string, jsonRequest bool) (*v2.HTTPResponse, error) {
	headers := map[string]string{
		"Cookie":          d.cookie,
		"Accept":          accept,
		"Accept-Language": "en-US,en;q=0.9",
		"Referer":         d.baseURL + "/",
	}
	if jsonRequest {
		headers["X-Requested-With"] = "XMLHttpRequest"
	}
	return d.httpClient.DoRequest(ctx, http.MethodGet, rawURL, nil, headers)
}

func (d *tlDriver) fullURL(path string) string {
	if strings.HasPrefix(path, "http://") || strings.HasPrefix(path, "https://") {
		return path
	}
	return d.baseURL + path
}

// Execute 取一页 JSON 或 HTML。登录页报 ErrSessionExpired，Cloudflare 质询、401/403、429 与别的 HTTP 错误
// 各报各的；req.Detail 时 404/500（正文写 does not exist）报 ErrTorrentNotFound。
func (d *tlDriver) Execute(ctx context.Context, req tlRequest) (tlResponse, error) {
	fullURL := d.fullURL(req.Path)
	accept := tlAcceptHTML
	jsonRequest := req.Kind == tlKindJSON
	if jsonRequest {
		accept = tlAcceptJSON
	}
	resp, err := d.fetch(ctx, fullURL, accept, jsonRequest)
	if err != nil {
		return tlResponse{}, fmt.Errorf("请求 %s: %w", req.Path, err)
	}
	res := tlResponse{StatusCode: resp.StatusCode, Body: resp.Body, FreeOnly: req.FreeOnly, TorrentID: req.TorrentID}
	if err = tlResponseError(resp, req.Detail); err != nil {
		return res, err
	}
	if jsonRequest {
		if tlIsLoginBody(resp.Body) {
			return res, fmt.Errorf("%w: 站点回了登录页", v2.ErrSessionExpired)
		}
		if !bytes.Contains(resp.Body, []byte(`"torrentList"`)) {
			return res, fmt.Errorf("%w: JSON 里没有 torrentList", v2.ErrParseError)
		}
		var parsed tlSearchResponse
		if err = json.Unmarshal(resp.Body, &parsed); err != nil {
			return res, fmt.Errorf("%w: 解析搜索 JSON: %v", v2.ErrParseError, err)
		}
		res.Search = &parsed
		return res, nil
	}
	doc, err := goquery.NewDocumentFromReader(bytes.NewReader(resp.Body))
	if err != nil {
		return res, fmt.Errorf("parse HTML: %w", err)
	}
	res.Document = doc
	if tlIsLoginPage(doc) {
		return res, tlWithTitle(fmt.Errorf("%w: 站点回了登录页", v2.ErrSessionExpired), doc)
	}
	return res, nil
}

func tlResponseError(resp *v2.HTTPResponse, detail bool) error {
	body := bytes.ToLower(resp.Body)
	notFound := bytes.Contains(body, []byte("does not exist"))
	switch {
	case resp.IsCloudflareChallenge():
		return fmt.Errorf("HTTP %d: %w", resp.StatusCode, v2.ErrCloudflareChallenge)
	case resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden:
		return fmt.Errorf("HTTP %d: %w", resp.StatusCode, v2.ErrInvalidCredentials)
	case resp.StatusCode == http.StatusTooManyRequests:
		return fmt.Errorf("HTTP 429: %w", v2.ErrRateLimited)
	case detail && (resp.StatusCode == http.StatusNotFound || (resp.StatusCode >= 500 && notFound)):
		return fmt.Errorf("HTTP %d: %w", resp.StatusCode, v2.ErrTorrentNotFound)
	case resp.StatusCode != http.StatusOK:
		return &v2.HTTPStatusError{Code: resp.StatusCode}
	}
	return nil
}

func tlIsLoginBody(body []byte) bool {
	return bytes.Contains(body, []byte(`name="login-form"`)) ||
		bytes.Contains(body, []byte(`name='login-form'`)) ||
		bytes.Contains(body, []byte(`/user/account/login`))
}

func tlIsLoginPage(doc *goquery.Document) bool {
	if doc == nil {
		return false
	}
	if doc.Find("form[name='login-form']").Length() > 0 {
		return true
	}
	return doc.Find("input[type='password']").Length() > 0 && doc.Find("a[href*='/user/account/logout'], [onclick*='/user/account/logout']").Length() == 0
}

func tlWithTitle(err error, doc *goquery.Document) error {
	if doc == nil {
		return err
	}
	title := []rune(strings.Join(strings.Fields(doc.Find("title").First().Text()), " "))
	if len(title) == 0 {
		return err
	}
	if len(title) > 60 {
		title = append(title[:60], '…')
	}
	return fmt.Errorf("%w（页面标题：%s）", err, string(title))
}

func tlPause(ctx context.Context) error {
	if tlPageDelay <= 0 {
		return ctx.Err()
	}
	t := time.NewTimer(tlPageDelay)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}

func tlCleanKeyword(kw string) string {
	kw = tlLeadingDashRe.ReplaceAllString(kw, "$1")
	return strings.TrimSpace(kw)
}

func tlCategoryIDs(raw string) []string {
	seen := make(map[string]bool)
	var out []string
	for _, part := range strings.Split(raw, ",") {
		id := strings.TrimSpace(part)
		if !tlNumericRe.MatchString(id) || seen[id] {
			continue
		}
		seen[id] = true
		out = append(out, id)
	}
	return out
}

// PrepareSearch 拼 JSON 列表地址。关键词搜索用 /exact/1/query/{kw}；没有关键词看 /newfilter/2。
// 只看免费时加 /facets/tags:FREELEECH：站点只回带 FREELEECH 标签的种子，解析时再按 download_multiplier
// 去掉标签与倍率对不上的（倍率不是 0 的）。
func (d *tlDriver) PrepareSearch(query v2.SearchQuery) (tlRequest, error) {
	path := "/torrents/browse/list"
	if cats := tlCategoryIDs(query.Category); len(cats) > 0 {
		path += "/categories/" + strings.Join(cats, ",")
	}
	if query.FreeOnly {
		path += "/facets/tags:FREELEECH"
	}
	kw := tlCleanKeyword(query.Keyword)
	if kw != "" {
		path += "/exact/1/query/" + url.PathEscape(kw)
	} else {
		path += "/newfilter/2"
	}
	if query.Page > 1 {
		path += "/page/" + strconv.Itoa(query.Page)
	}
	return tlRequest{Path: path, Kind: tlKindJSON, FreeOnly: query.FreeOnly}, nil
}

// ParseSearch 读 torrentList。空列表是没有结果；有行却一行也认不出报 ErrParseError。
func (d *tlDriver) ParseSearch(res tlResponse) ([]v2.TorrentItem, error) {
	if res.Search == nil {
		return nil, fmt.Errorf("%w: 搜索响应为空", v2.ErrParseError)
	}
	rows := res.Search.TorrentList
	loc := tlLocation(res.Search.UserTimeZone)
	items := make([]v2.TorrentItem, 0, len(rows))
	for _, row := range rows {
		item, ok := d.parseSearchRow(row, loc)
		if !ok {
			continue
		}
		if res.FreeOnly && item.DiscountLevel != v2.DiscountFree {
			continue
		}
		items = append(items, item)
	}
	if len(rows) > 0 && len(items) == 0 && !res.FreeOnly {
		return nil, fmt.Errorf("%w: 种子列表有 %d 行，一行也没认出来", v2.ErrParseError, len(rows))
	}
	return items, nil
}

func (d *tlDriver) parseSearchRow(row tlTorrent, loc *time.Location) (v2.TorrentItem, bool) {
	id := strings.TrimSpace(string(row.FID))
	if !tlNumericRe.MatchString(id) {
		return v2.TorrentItem{}, false
	}
	title := ""
	if row.Name != nil {
		title = strings.TrimSpace(*row.Name)
	}
	if title == "" {
		title = strings.TrimSpace(strings.TrimSuffix(row.Filename, ".torrent"))
	}
	if title == "" {
		return v2.TorrentItem{}, false
	}
	level := tlDiscountFromMultiplier(row.DownloadMultiplier)
	item := v2.TorrentItem{
		ID:            id,
		URL:           d.detailURL(id),
		Title:         title,
		SizeBytes:     row.Size,
		Seeders:       row.Seeders,
		Leechers:      row.Leechers,
		Snatched:      row.Completed,
		UploadedAt:    tlParseTimestamp(row.AddedTimestamp, loc),
		Tags:          append([]string(nil), row.Tags...),
		Category:      tlCategoryNames[row.CategoryID],
		DiscountLevel: level,
		// 整站 H&R：列表不逐个标，所有种子都按 H&R 保护
		HasHR:       true,
		IMDbID:      v2.NormalizeIMDbID(row.IMDbID),
		DownloadURL: d.proxyDownloadURL(id),
		SourceSite:  d.siteID,
	}
	if level == v2.DiscountFree {
		// 列表不提供免费结束时间；按结束时间未知处理，不能当作长期免费
		item.DiscountValidity = v2.FreeUnknown
	}
	return item, true
}

func tlDiscountFromMultiplier(m *float64) v2.DiscountLevel {
	if m == nil {
		return v2.DiscountNone
	}
	switch *m {
	case 0:
		return v2.DiscountFree
	case 0.5:
		return v2.DiscountPercent50
	case 0.3:
		return v2.DiscountPercent30
	case 0.7:
		return v2.DiscountPercent70
	default:
		return v2.DiscountNone
	}
}

func (d *tlDriver) detailURL(id string) string {
	return d.baseURL + "/torrent/" + id
}

func (d *tlDriver) proxyDownloadURL(id string) string {
	return fmt.Sprintf("/api/site/%s/torrent/%s/download", d.siteID, id)
}

func tlTorrentID(torrentID string) (string, error) {
	id := strings.TrimSpace(torrentID)
	if !tlNumericRe.MatchString(id) {
		return "", fmt.Errorf("%w: %q", v2.ErrInvalidTorrentID, torrentID)
	}
	return id, nil
}

// GetTorrentDetail 读 /torrent/{id}：标题、下载链接、分类、体积、发布时间、做种/下载人数、完成数与免费徽章。
// 找不到种子时返回包着 ErrTorrentDetailUnavailable 与 ErrTorrentNotFound 的错误。
func (d *tlDriver) GetTorrentDetail(ctx context.Context, guid, link, _ string) (*v2.TorrentItem, error) {
	id := tlTorrentIDFromLinks(guid, link)
	if id == "" {
		return nil, fmt.Errorf("%w: %w: 认不出种子编号", v2.ErrTorrentDetailUnavailable, v2.ErrInvalidTorrentID)
	}
	res, err := d.Execute(ctx, tlRequest{Path: "/torrent/" + id, Kind: tlKindHTML, Detail: true})
	if err != nil {
		if errors.Is(err, v2.ErrTorrentNotFound) {
			return nil, fmt.Errorf("TorrentLeech 详情返回不存在: %w: %w", v2.ErrTorrentDetailUnavailable, v2.ErrTorrentNotFound)
		}
		return nil, fmt.Errorf("取种子详情: %w", err)
	}
	item, err := d.parseDetail(res.Document, id)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", v2.ErrTorrentDetailUnavailable, err)
	}
	item.FetchedAt = d.now().UTC()
	return item, nil
}

func tlTorrentIDFromLinks(guid, link string) string {
	for _, raw := range []string{strings.TrimSpace(guid), strings.TrimSpace(link)} {
		if raw == "" {
			continue
		}
		if tlNumericRe.MatchString(raw) {
			return raw
		}
		if id := tlTorrentIDFromLink(raw); id != "" {
			return id
		}
	}
	return ""
}

func tlTorrentIDFromLink(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" || tlNumericRe.MatchString(raw) {
		return strings.TrimSpace(raw)
	}
	u, err := url.Parse(raw)
	if err != nil {
		return ""
	}
	path := u.EscapedPath()
	for _, re := range []*regexp.Regexp{tlTorrentPageRe, tlDownloadHrefRe, tlRSSDownloadRe} {
		if m := re.FindStringSubmatch(path); m != nil {
			return m[1]
		}
	}
	return ""
}

// tlCategoryFromDetail 读详情页 Category 一行：先认分类链接里的编号；认不出时用这一行的文字，前面补上
// parentCategory 的大类名（parentCategory 由调用方按整页只取一次）。
func tlCategoryFromDetail(value *goquery.Selection, rowHref, parentCategory func() string) string {
	href := ""
	if value != nil {
		href = value.Find("a[href*='/categories/']").First().AttrOr("href", "")
	}
	if href == "" && rowHref != nil {
		href = rowHref()
	}
	if m := tlCategoryHrefRe.FindStringSubmatch(href); m != nil {
		if id, err := strconv.Atoi(m[1]); err == nil {
			if name := tlCategoryNames[id]; name != "" {
				return name
			}
		}
	}
	label := tlText(value)
	if label == "" {
		return ""
	}
	if parent := parentCategory(); parent != "" {
		return parent + "/" + label
	}
	return label
}

// tlParentCategory 读详情页脚本里的 parentCategory（大类编号），换成大类名；没有或认不出时回空串。
func tlParentCategory(doc *goquery.Document) string {
	if doc == nil {
		return ""
	}
	if m := tlParentCatRe.FindStringSubmatch(doc.Text()); m != nil {
		return tlParentCategoryNames[m[1]]
	}
	return ""
}

func (d *tlDriver) parseDetail(doc *goquery.Document, id string) (*v2.TorrentItem, error) {
	if doc == nil {
		return nil, v2.ErrParseError
	}
	heading := doc.Find("#torrentnameid, #torrentName").First()
	if heading.Length() == 0 {
		return nil, tlWithTitle(fmt.Errorf("%w: 页面上没有种子详情", v2.ErrParseError), doc)
	}
	titleSel := heading.Clone()
	titleSel.Find("span.new, span.label, span.labelfreeleech").Remove()
	title := tlText(titleSel)
	if title == "" {
		return nil, tlWithTitle(fmt.Errorf("%w: 详情页没有标题", v2.ErrParseError), doc)
	}
	if v := strings.TrimSpace(doc.Find("input[name='torrentID']").First().AttrOr("value", "")); tlNumericRe.MatchString(v) {
		id = v
	}
	item := &v2.TorrentItem{
		ID:            id,
		URL:           d.detailURL(id),
		Title:         title,
		DiscountLevel: v2.DiscountNone,
		HasHR:         true,
		DownloadURL:   d.proxyDownloadURL(id),
		SourceSite:    d.siteID,
	}
	free := heading.Find("span.labelfreeleech").Length() > 0
	// 整页文本最多取一次：每行 Category 都取一遍整页文本再扫正则，行数一多耗时按行数的平方增长
	parentCategory := sync.OnceValue(func() string { return tlParentCategory(doc) })
	// 同一行里的分类链接也每行只找一次：一行里有好几组 Category 时，每组都去找一遍整行也会按平方增长
	rowHrefs := map[any]string{}
	doc.Find("td.description").Each(func(_ int, td *goquery.Selection) {
		label := strings.ToLower(strings.TrimSpace(td.Text()))
		value := td.Next()
		if value.Length() == 0 || value.Is("td.description") {
			return
		}
		text := tlText(value)
		switch label {
		case "category":
			row := td.Parent()
			item.Category = tlCategoryFromDetail(value, func() string {
				if row.Length() == 0 {
					return ""
				}
				key := any(row.Get(0))
				if href, ok := rowHrefs[key]; ok {
					return href
				}
				href := row.Find("a[href*='/categories/']").First().AttrOr("href", "")
				rowHrefs[key] = href
				return href
			}, parentCategory)
		case "added":
			item.UploadedAt = tlParseDateTime(text, time.UTC)
		case "size":
			item.SizeBytes = tlParseSize(text)
		case "peers":
			if m := tlPeersRe.FindStringSubmatch(text); m != nil {
				item.Seeders = tlAtoi(m[1])
				item.Leechers = tlAtoi(m[2])
			}
		case "downloaded":
			item.Snatched = tlParseInt(text)
		case "seeders":
			item.Seeders = tlParseInt(text)
		case "leechers":
			item.Leechers = tlParseInt(text)
		case "tags":
			tags := tlRowTags(value)
			if len(tags) > 0 {
				item.Tags = tags
			}
			for _, tag := range tags {
				if strings.EqualFold(tag, "FREELEECH") {
					free = true
				}
			}
		}
	})
	if imdb := strings.TrimSpace(doc.Find("input[name='imdbID']").First().AttrOr("value", "")); imdb != "" {
		item.IMDbID = v2.NormalizeIMDbID(imdb)
	}
	if item.IMDbID == "" {
		item.IMDbID = v2.NormalizeIMDbID(doc.Find("a[href*='imdb.com/title/']").First().AttrOr("href", ""))
	}
	if free {
		item.DiscountLevel = v2.DiscountFree
		// 详情页没有可用的免费结束时间；按未知处理
		item.DiscountValidity = v2.FreeUnknown
	}
	return item, nil
}

func tlRowTags(value *goquery.Selection) []string {
	seen := make(map[string]bool)
	var tags []string
	value.Find("span.tag, span.label").Each(func(_ int, s *goquery.Selection) {
		tag := strings.TrimSpace(s.Text())
		if tag == "" || seen[tag] {
			return
		}
		seen[tag] = true
		tags = append(tags, tag)
	})
	return tags
}

// PrepareDownload 是按编号下载的第一步：打开详情页，下载按钮的链接在 ParseDownloadContext 里取。
// 请求记下种子编号，详情页上只认这个编号的下载按钮。
func (d *tlDriver) PrepareDownload(torrentID string) (tlRequest, error) {
	id, err := tlTorrentID(torrentID)
	if err != nil {
		return tlRequest{}, err
	}
	return tlRequest{Path: "/torrent/" + id, Kind: tlKindHTML, Detail: true, TorrentID: id}, nil
}

func (d *tlDriver) ParseDownload(res tlResponse) ([]byte, error) {
	return d.ParseDownloadContext(context.Background(), res)
}

// ParseDownloadContext 取详情页上种子文件的下载按钮，带 Cookie 下载。下载地址必须和站点地址同源（见 siteURL），
// 不同源的不发请求。
func (d *tlDriver) ParseDownloadContext(ctx context.Context, res tlResponse) ([]byte, error) {
	if res.Document == nil {
		return nil, v2.ErrParseError
	}
	href := tlDownloadButtonHref(res.Document, res.TorrentID)
	if href == "" {
		return nil, tlWithTitle(errors.New("详情页上没有种子下载链接"), res.Document)
	}
	target, err := d.siteURL(href)
	if err != nil {
		return nil, err
	}
	resp, err := d.fetch(ctx, target, "application/x-bittorrent,*/*", false)
	if err != nil {
		return nil, fmt.Errorf("下载种子文件: %w", err)
	}
	if err := tlResponseError(resp, true); err != nil {
		return nil, fmt.Errorf("下载种子文件: %w", err)
	}
	if (len(resp.Body) == 0 || resp.Body[0] != 'd') && tlIsLoginBody(resp.Body) {
		return nil, fmt.Errorf("%w: 站点回了登录页: %w", v2.ErrNotTorrentFile, v2.ErrSessionExpired)
	}
	if err := v2.CheckTorrentFile(resp.Body); err != nil {
		return nil, err
	}
	return resp.Body, nil
}

func (d *tlDriver) Download(ctx context.Context, torrentID string) ([]byte, error) {
	req, err := d.PrepareDownload(torrentID)
	if err != nil {
		return nil, err
	}
	res, err := d.Execute(ctx, req)
	if err != nil {
		return nil, fmt.Errorf("打开种子详情页: %w", err)
	}
	// 详情页与种子文件之间也留出请求间隔，避免连续请求触发限流
	if err = d.pause(ctx); err != nil {
		return nil, err
	}
	return d.ParseDownloadContext(ctx, res)
}

// tlDownloadButtonHref 找详情页上种子文件的下载按钮。页面上有两个 id 都是 detailsDownloadButton 的按钮
// （另一个是 Download NFO），只认地址的路径是 /download/{编号}/… 的那个；带个人 RSS key 的
// /rss/download/… 不是详情页的按钮，不认。wantID 不为空时编号还要和请求的种子一致。
func tlDownloadButtonHref(doc *goquery.Document, wantID string) string {
	if doc == nil {
		return ""
	}
	href := ""
	doc.Find("a#detailsDownloadButton[href]").EachWithBreak(func(_ int, a *goquery.Selection) bool {
		candidate := strings.TrimSpace(a.AttrOr("href", ""))
		// 转义的点、斜杠、反斜杠（%2e、%2f、%5c）和反斜杠本身都不认：有的服务器会先解码再当路径分隔或 ../ 处理，
		// 按原样核对的编号就不是实际请求的那个。在原始的 href 上查：url 包重新编码路径时会把 %2E 还原成点
		lower := strings.ToLower(candidate)
		if strings.Contains(lower, "%2e") || strings.Contains(lower, "%2f") || strings.Contains(lower, "%5c") ||
			strings.Contains(candidate, `\`) {
			return true
		}
		u, err := url.Parse(candidate)
		// 只认从站点根写起的地址（/download/…）或完整地址；download/… 这种相对写法按详情页的位置补全是另一个地址。
		// 带查询参数或 # 片段的也不认：详情页的按钮本来都没有，里面可能是 rsskey 这类凭据，请求失败时会跟着地址进错误
		if err != nil || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" || strings.Contains(candidate, "#") ||
			(u.Host == "" && !strings.HasPrefix(u.Path, "/")) {
			return true
		}
		// 按去掉 ./ 与 ../ 以后的路径核对：siteURL 补全地址时会去掉它们，实际请求的是去掉以后的地址
		// （/download/{id}/../{别的编号}/… 按原样看编号对得上，请求的却是别的种子）
		resolved := (&url.URL{Path: "/"}).ResolveReference(u)
		m := tlDownloadButtonRe.FindStringSubmatch(resolved.EscapedPath())
		if m == nil || (wantID != "" && m[1] != wantID) {
			return true
		}
		href = candidate
		return false
	})
	return href
}

// siteURL 把详情页上的下载链接按站点地址补全，只放行和站点地址同源的：协议相同（站点是 https 时不能降成 http，
// 站点是 http 时也只认 http）、主机相同、端口相同（没写端口按协议的默认端口算），且不带用户名密码。
// 不同源的链接报错，不带 Cookie 去请求。
func (d *tlDriver) siteURL(href string) (string, error) {
	base, err := url.Parse(d.baseURL + "/")
	if err != nil {
		return "", fmt.Errorf("站点地址不对: %w", err)
	}
	if base.Scheme != "https" && base.Scheme != "http" {
		return "", fmt.Errorf("站点地址不是 http 或 https（%q）", base.Scheme)
	}
	ref, err := url.Parse(href)
	if err != nil {
		return "", fmt.Errorf("下载链接不对: %w", err)
	}
	u := base.ResolveReference(ref)
	switch {
	case u.User != nil:
		return "", errors.New("下载链接里带了用户名或密码，不带 Cookie 去请求")
	case !strings.EqualFold(u.Hostname(), base.Hostname()):
		return "", fmt.Errorf("下载链接不在站点的域名上（%s），不带 Cookie 去请求", u.Hostname())
	case u.Scheme != base.Scheme:
		return "", fmt.Errorf("下载链接的协议（%s）和站点地址的（%s）不一样，不带 Cookie 去请求", u.Scheme, base.Scheme)
	case tlEffectivePort(u) != tlEffectivePort(base):
		return "", fmt.Errorf("下载链接的端口（%s）和站点地址的（%s）不一样，不带 Cookie 去请求", tlEffectivePort(u), tlEffectivePort(base))
	}
	return u.String(), nil
}

// tlEffectivePort 是地址实际连的端口：写了端口用写的，没写按协议的默认端口（https 443、http 80）。
func tlEffectivePort(u *url.URL) string {
	if p := u.Port(); p != "" {
		// 按数比较：:0443 和 443 是同一个端口
		if n, err := strconv.ParseUint(p, 10, 16); err == nil {
			return strconv.FormatUint(n, 10)
		}
		return p
	}
	switch u.Scheme {
	case "https":
		return "443"
	case "http":
		return "80"
	}
	return ""
}

// GetUserInfo 取首页顶部栏、个人页与做种列表。个人页失败或登录失效直接报错；做种列表取不到时（包括去取
// 做种页前 ctx 被取消）回部分信息，错误里包着原因，取消仍能用 errors.Is(err, context.Canceled) 认出来。
func (d *tlDriver) GetUserInfo(ctx context.Context) (v2.UserInfo, error) {
	home, err := d.Execute(ctx, tlRequest{Path: "/", Kind: tlKindHTML})
	if err != nil {
		return v2.UserInfo{}, fmt.Errorf("打开首页: %w", err)
	}
	info := v2.UserInfo{Site: d.siteID}
	if !tlApplyTopBar(&info, home.Document) {
		return v2.UserInfo{}, tlWithTitle(fmt.Errorf("%w: 页头没有找到自己的用户链接", v2.ErrParseError), home.Document)
	}
	if err = d.pause(ctx); err != nil {
		return v2.UserInfo{}, err
	}
	profilePath := "/profile/" + url.PathEscape(info.Username) + "/view"
	profile, err := d.Execute(ctx, tlRequest{Path: profilePath, Kind: tlKindHTML})
	if err != nil {
		return v2.UserInfo{}, fmt.Errorf("打开资料页: %w", err)
	}
	if err = tlApplyProfile(&info, profile.Document); err != nil {
		return v2.UserInfo{}, err
	}
	if err = d.pause(ctx); err != nil {
		return info, &v2.PartialUserInfoError{Missing: []string{"seederSize"}, Err: fmt.Errorf("打开做种页前: %w", err)}
	}
	seedingPath := "/profile/" + url.PathEscape(info.Username) + "/seeding"
	seeding, err := d.Execute(ctx, tlRequest{Path: seedingPath, Kind: tlKindHTML})
	if err != nil {
		if errors.Is(err, v2.ErrSessionExpired) || errors.Is(err, v2.ErrInvalidCredentials) {
			return v2.UserInfo{}, err
		}
		return info, &v2.PartialUserInfoError{Missing: []string{"seederSize"}, Err: fmt.Errorf("打开做种页: %w", err)}
	}
	if !tlApplySeeding(&info, seeding.Document) {
		return info, &v2.PartialUserInfoError{
			Missing: []string{"seederSize"},
			Err:     tlWithTitle(fmt.Errorf("%w: 做种页上没有认出做种列表", v2.ErrParseError), seeding.Document),
		}
	}
	return info, nil
}

func tlApplyTopBar(info *v2.UserInfo, doc *goquery.Document) bool {
	if info == nil || doc == nil {
		return false
	}
	username := ""
	doc.Find("span.centerTopBar span.link[onclick], a[href*='/profile/']").EachWithBreak(func(_ int, s *goquery.Selection) bool {
		for _, raw := range []string{s.AttrOr("onclick", ""), s.AttrOr("href", "")} {
			if m := tlProfileViewRe.FindStringSubmatch(raw); m != nil {
				name, err := url.PathUnescape(m[1])
				if err == nil {
					username = name
				} else {
					username = m[1]
				}
				return false
			}
		}
		return true
	})
	if username == "" {
		if name := tlText(doc.Find(".profile-username").First()); name != "" {
			username = name
		}
	}
	if username == "" {
		return false
	}
	info.Username = username
	var ratioText string
	doc.Find("div.div-menu-item[title]").Each(func(_ int, s *goquery.Selection) {
		title := strings.ToLower(strings.TrimSpace(s.AttrOr("title", "")))
		text := tlText(s)
		switch {
		case strings.HasPrefix(title, "uploaded"):
			info.Uploaded = tlParseSize(text)
			if n, ok := tlParenInt(text); ok {
				info.Seeding = n
				info.SeederCount = n
			}
		case strings.HasPrefix(title, "downloaded"):
			info.Downloaded = tlParseSize(text)
			if n, ok := tlParenInt(text); ok {
				info.Leeching = n
				info.LeecherCount = n
			}
		case title == "ratio":
			ratioText = text
		case title == "hit and run":
			info.HnRUnsatisfied = tlParseInt(text)
		}
	})
	if v, ok := tlParseFloat(tlText(doc.Find("span.total-TL-points").First())); ok {
		info.Bonus = v
	}
	info.Ratio = tlRatio(ratioText, info.Uploaded, info.Downloaded)
	return true
}

func tlApplyProfile(info *v2.UserInfo, doc *goquery.Document) error {
	if info == nil || doc == nil {
		return v2.ErrParseError
	}
	if name := tlText(doc.Find(".profile-username").First()); name != "" {
		info.Username = name
	}
	if level := tlText(doc.Find(".label-user-class").First()); level != "" {
		info.LevelName, info.Rank = level, level
	}
	if info.LevelName == "" {
		doc.Find("table.profileViewTable tr").EachWithBreak(func(_ int, tr *goquery.Selection) bool {
			tds := tr.Find("td")
			if tds.Length() >= 2 && strings.EqualFold(tlText(tds.Eq(0)), "Class") {
				level := tlText(tds.Eq(1))
				info.LevelName, info.Rank = level, level
				return false
			}
			return true
		})
	}
	if m := tlUserIDRe.FindStringSubmatch(doc.Text()); m != nil {
		info.UserID = m[1]
	}
	doc.Find("table.profileViewTable tr").Each(func(_ int, tr *goquery.Selection) {
		tds := tr.Find("td")
		if tds.Length() < 2 {
			return
		}
		label := strings.ToLower(tlText(tds.Eq(0)))
		switch {
		case strings.Contains(label, "registration date"):
			info.JoinDate = tlParseDate(tlText(tds.Eq(1)), time.UTC)
		case strings.Contains(label, "last visit"):
			info.LastAccess = tlParseDateTime(tlText(tds.Eq(1)), time.UTC)
		}
	})
	if v := tlText(doc.Find(".profile-uploaded .profile-info-details, .profile-uploaded-details").First()); v != "" {
		info.Uploaded = tlParseSize(v)
	}
	if v := tlText(doc.Find(".profile-downloaded .profile-info-details, .profile-downloaded-details").First()); v != "" {
		info.Downloaded = tlParseSize(v)
	}
	ratioText := tlText(doc.Find(".profile-ratio-details").First())
	if ratioText == "" {
		ratioText = tlText(doc.Find(".profile-ratio .profile-info-details").First())
	}
	info.Ratio = tlRatio(ratioText, info.Uploaded, info.Downloaded)
	if strings.TrimSpace(info.Username) == "" {
		return tlWithTitle(fmt.Errorf("%w: 资料页没有用户名", v2.ErrParseError), doc)
	}
	return nil
}

func tlApplySeeding(info *v2.UserInfo, doc *goquery.Document) bool {
	if info == nil || doc == nil {
		return false
	}
	table := doc.Find("table#profile-seedingTable").First()
	if table.Length() == 0 {
		return false
	}
	var total int64
	table.Find("tbody > tr").Each(func(_ int, tr *goquery.Selection) {
		td := tr.Find("td")
		if td.Length() < 2 {
			return
		}
		size := td.Eq(1)
		// 体积一格的 data-sort 是精确的字节数；显示的文字（如 1.25 GB）只到两位小数，取不到 data-sort 时才用它
		if n, ok := tlSortBytes(size); ok {
			total += n
			return
		}
		total += tlParseSize(tlText(size))
	})
	info.SeederSize = total
	return true
}

// tlSortBytes 读体积一格 data-sort 里的字节数；没有或不是整数时回 false。
func tlSortBytes(sel *goquery.Selection) (int64, bool) {
	v := strings.TrimSpace(sel.AttrOr("data-sort", ""))
	if !tlNumericRe.MatchString(v) {
		return 0, false
	}
	n, err := strconv.ParseInt(v, 10, 64)
	return n, err == nil
}

func tlText(sel *goquery.Selection) string {
	if sel == nil || sel.Length() == 0 {
		return ""
	}
	return strings.Join(strings.Fields(sel.Text()), " ")
}

func tlParseSize(s string) int64 {
	m := tlSizeRe.FindStringSubmatch(s)
	if m == nil {
		return 0
	}
	v, err := strconv.ParseFloat(strings.ReplaceAll(m[1], ",", ""), 64)
	if err != nil {
		return 0
	}
	mult := float64(1)
	switch strings.ToUpper(m[2][:1]) {
	case "K":
		mult = 1 << 10
	case "M":
		mult = 1 << 20
	case "G":
		mult = 1 << 30
	case "T":
		mult = 1 << 40
	case "P":
		mult = 1 << 50
	}
	return int64(v * mult)
}

func tlParseInt(s string) int {
	m := tlIntRe.FindString(s)
	if m == "" {
		return 0
	}
	n, err := strconv.Atoi(strings.ReplaceAll(m, ",", ""))
	if err != nil {
		return 0
	}
	return n
}

func tlAtoi(s string) int {
	n, _ := strconv.Atoi(strings.ReplaceAll(strings.TrimSpace(s), ",", ""))
	return n
}

func tlParenInt(s string) (int, bool) {
	m := tlParenIntRe.FindStringSubmatch(s)
	if m == nil {
		return 0, false
	}
	n, err := strconv.Atoi(strings.ReplaceAll(m[1], ",", ""))
	return n, err == nil
}

func tlParseFloat(s string) (float64, bool) {
	m := tlFloatRe.FindString(s)
	if m == "" {
		return 0, false
	}
	v, err := strconv.ParseFloat(strings.ReplaceAll(m, ",", ""), 64)
	return v, err == nil
}

func tlRatio(text string, uploaded, downloaded int64) float64 {
	s := strings.ToLower(strings.TrimSpace(text))
	switch s {
	case "∞", "inf", "inf.", "infinite", "无限":
		return v2.InfiniteRatio
	}
	if v, ok := tlParseFloat(s); ok {
		return v
	}
	switch {
	case downloaded > 0:
		return float64(uploaded) / float64(downloaded)
	case uploaded > 0:
		return v2.InfiniteRatio
	default:
		return 0
	}
}

// tlLocation 读搜索响应里的 userTimeZone。支持 UTC/GMT、常见固定偏移（UTC+8、+0800）与 IANA 名称；
// 认不出时按 UTC（站点默认时区）。
func tlLocation(raw string) *time.Location {
	s := strings.TrimSpace(raw)
	if s == "" || strings.EqualFold(s, "UTC") || strings.EqualFold(s, "GMT") {
		return time.UTC
	}
	if m := tlOffsetRe.FindStringSubmatch(s); m != nil {
		h, _ := strconv.Atoi(m[2])
		mins := 0
		if m[3] != "" {
			mins, _ = strconv.Atoi(m[3])
		}
		offset := h*3600 + mins*60
		if m[1] == "-" {
			offset = -offset
		}
		return time.FixedZone(s, offset)
	}
	if loc, err := time.LoadLocation(s); err == nil {
		return loc
	}
	return time.UTC
}

func tlParseTimestamp(s string, loc *time.Location) int64 {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0
	}
	if loc == nil {
		loc = time.UTC
	}
	t, err := time.ParseInLocation(tlTimeLayout, s, loc)
	if err != nil {
		return 0
	}
	return t.Unix()
}

// tlParseDateTime 解析页面上的英文时间：「Saturday 26th December 2026 01:04:21 PM (18 minutes ago)」与
// 「Saturday 26th December 2026 12:42:34 PM」。去掉星期、序数词后缀与括号里的相对时间，再按 loc 解析。
func tlParseDateTime(s string, loc *time.Location) int64 {
	s = strings.TrimSpace(s)
	if i := strings.Index(s, "("); i > 0 {
		s = strings.TrimSpace(s[:i])
	}
	s = tlWeekdayRe.ReplaceAllString(s, "")
	s = tlOrdinalRe.ReplaceAllString(s, "$1")
	if loc == nil {
		loc = time.UTC
	}
	for _, layout := range []string{"2 January 2006 3:04:05 PM", "2 January 2006 3:04 PM", "2 January 2006 15:04:05"} {
		if t, err := time.ParseInLocation(layout, s, loc); err == nil {
			return t.Unix()
		}
	}
	return 0
}

func tlParseDate(s string, loc *time.Location) int64 {
	s = strings.TrimSpace(s)
	s = tlWeekdayRe.ReplaceAllString(s, "")
	s = tlOrdinalRe.ReplaceAllString(s, "$1")
	if loc == nil {
		loc = time.UTC
	}
	t, err := time.ParseInLocation("2 January 2006", s, loc)
	if err != nil {
		return 0
	}
	return t.Unix()
}
