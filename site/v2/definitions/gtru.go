package definitions

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/PuerkitoBio/goquery"
	"go.uber.org/zap"

	v2 "github.com/sunerpy/pt-tools/site/v2"
)

// GayTorrent.ru (#1103). Only public detail URLs and the local download proxy leave the driver.
var GayTorrentDefinition = &v2.SiteDefinition{
	ID:             "gtru",
	Name:           "GayTorrent.ru",
	Description:    "GayTorrent.ru 自有程序",
	Schema:         v2.SchemaGayTorrent,
	URLs:           []string{"https://www.gaytor.rent/"},
	LegacyURLs:     []string{"https://www.gaytorrent.ru/"},
	AuthMethod:     v2.AuthMethodCookie,
	FaviconURL:     "https://www.gaytor.rent/favicon.ico",
	TimezoneOffset: "+0800",
	RateLimit:      0.5,
	RateBurst:      2,
	Attendance:     &v2.AttendanceConfig{Unsupported: "GayTorrent.ru 无需签到"},
	CreateDriver:   createGayTorrentSite,
}

func init() { v2.RegisterSiteDefinition(GayTorrentDefinition) }

type gtruDriver struct {
	base   *url.URL
	cookie string
	client *v2.SiteHTTPClient
}

type gtruResponse struct {
	doc         *goquery.Document
	id          string
	freeOnly    bool
	requestedAt time.Time
}

type gtruRequest struct {
	path, id string
	freeOnly bool
}

type gtruSite struct {
	*v2.BaseSite[gtruRequest, gtruResponse]
	client *v2.SiteHTTPClient
}

func (s *gtruSite) Close() error {
	if err := s.BaseSite.Close(); err != nil {
		return err
	}
	return s.client.Close()
}

func createGayTorrentSite(config v2.SiteConfig, logger *zap.Logger) (v2.Site, error) {
	var opts struct{ Cookie string }
	if err := json.Unmarshal(config.Options, &opts); err != nil {
		return nil, err
	}
	if strings.TrimSpace(opts.Cookie) == "" {
		return nil, v2.ErrInvalidCredentials
	}
	raw := config.BaseURL
	if raw == "" {
		raw = "https://www.gaytor.rent/"
	}
	base, err := url.Parse(raw)
	if err != nil || base.Host == "" || base.User != nil || (base.Scheme != "https" && base.Scheme != "http") {
		return nil, fmt.Errorf("invalid GayTorrent.ru URL")
	}
	cfg := v2.DefaultSiteHTTPClientConfig()
	cfg.SiteID = config.ID
	driver := &gtruDriver{base: base, cookie: opts.Cookie, client: v2.NewSiteHTTPClient(cfg)}
	site := v2.NewBaseSite(driver, v2.BaseSiteConfig{ID: config.ID, Name: config.Name, Kind: v2.SiteGayTorrent,
		RateLimit: config.RateLimit,
		RateBurst: config.RateBurst, Logger: logger})
	return &gtruSite{site, driver.client}, nil
}

// Resolve relative links against the configured origin before attaching credentials.
func (d *gtruDriver) local(href string) (*url.URL, error) {
	u, err := d.base.Parse(strings.TrimSpace(href))
	if err != nil || u.User != nil || u.Scheme != d.base.Scheme || u.Host != d.base.Host || u.Fragment != "" {
		return nil, v2.ErrParseError
	}
	return u, nil
}

func (d *gtruDriver) get(ctx context.Context, href string) ([]byte, error) {
	u, err := d.local(href)
	if err != nil {
		return nil, err
	}
	r, err := d.client.DoRequest(ctx, http.MethodGet, u.String(), nil, map[string]string{"Cookie": d.cookie})
	if err != nil {
		return nil, err
	}
	switch {
	case r.IsCloudflareChallenge():
		return nil, v2.ErrCloudflareChallenge
	case r.StatusCode == 401 || r.StatusCode == 403:
		return nil, v2.ErrInvalidCredentials
	case r.StatusCode == 429:
		return nil, v2.ErrRateLimited
	case r.StatusCode == 404:
		return nil, v2.ErrTorrentNotFound
	case r.StatusCode != 200:
		return nil, &v2.HTTPStatusError{Code: r.StatusCode}
	}
	return r.Body, nil
}

func (d *gtruDriver) Execute(ctx context.Context, r gtruRequest) (gtruResponse, error) {
	if err := ctx.Err(); err != nil {
		return gtruResponse{}, err
	}
	requestedAt := time.Now()
	data, err := d.get(ctx, r.path)
	if err != nil {
		return gtruResponse{}, err
	}
	doc, err := goquery.NewDocumentFromReader(bytes.NewReader(data))
	if err != nil {
		return gtruResponse{}, v2.ErrParseError
	}
	if doc.Find("form input[type=password]").Length() > 0 && doc.Find(".ud-profile-name,.dc-search-grid,.dc-details-page").Length() == 0 {
		return gtruResponse{}, v2.ErrSessionExpired
	}
	return gtruResponse{doc: doc, id: r.id, freeOnly: r.freeOnly, requestedAt: requestedAt}, nil
}

var gtruValid = regexp.MustCompile(`^[A-Za-z0-9_-]{1,128}$`)
var gtruSizeRE = regexp.MustCompile(`(?i)([0-9.,]+)\s*([KMGTPE]?)i?B\b`)

func gtruNumber(s string) float64 {
	x, _ := strconv.ParseFloat(strings.ReplaceAll(strings.TrimSpace(s), ",", ""), 64)
	return x
}

func gtruSize(s string) int64 {
	m := gtruSizeRE.FindStringSubmatch(s)
	if m == nil {
		return 0
	}
	power := strings.Index("BKMGTPE", strings.ToUpper(m[2]))
	return int64(gtruNumber(m[1]) * float64(int64(1)<<(10*power)))
}

var gtruDateRE = regexp.MustCompile(`\d{4}-\d\d-\d\d(?:\s*\d\d:\d\d(?::\d\d)?)?`)

func gtruTime(s string) int64 {
	date := strings.Join(strings.Fields(gtruDateRE.FindString(s)), "")
	for _, layout := range []string{"2006-01-0215:04:05", "2006-01-0215:04", "2006-01-02"} {
		if t, e := v2.ParseTimeInCST(layout, date); e == nil {
			return t.Unix()
		}
	}
	return 0
}

func (d *gtruDriver) PrepareSearch(q v2.SearchQuery) (gtruRequest, error) {
	params := url.Values{"search": {q.Keyword}, "incldead": {"1"}}
	if q.FreeOnly {
		params.Set("infl", "1")
	}
	if q.Page > 1 {
		params.Set("page", strconv.Itoa(q.Page))
	}
	return gtruRequest{path: "/search.php?" + params.Encode(), freeOnly: q.FreeOnly}, nil
}

// A zero-hit search omits the grid but keeps the empty result pane and both pagers.
func gtruEmptySearch(doc *goquery.Document) bool {
	root := doc.Find("#main_search_container")
	if root.Length() != 1 || doc.Find("nav a[href*='userdetails.php?id=']").Length() == 0 ||
		root.Find("input[name=search]").Length() == 0 || root.Find("h2").Length() == 0 ||
		root.Find(".dc-grid-card, .alert-danger, [role=alert]").Length() != 0 {
		return false
	}
	for _, selector := range []string{"#search-results-pane", "#search-pager-top", "#search-pager-bottom"} {
		part := root.Find(selector)
		if part.Length() != 1 || part.Children().Length() != 0 || strings.TrimSpace(part.Text()) != "" {
			return false
		}
	}
	return true
}

var gtruRemaining = regexp.MustCompile(`^([0-9]{1,5})h:([0-5]?[0-9])m left$`)

// The listing gives a relative countdown, not a permanent discount.
// Anchor it to the start of the request so network latency cannot extend it.
func gtruFreeUntil(row *goquery.Selection, start time.Time) (time.Time, bool) {
	badge := row.Find("span.dc-grid-card-fl")
	if badge.Length() == 0 {
		return time.Time{}, row.Find(".dc-grid-ribbon-fl").Length() == 0
	}
	if badge.Length() == 1 && strings.EqualFold(strings.TrimSpace(badge.Text()), "expired") {
		return time.Time{}, true
	}
	if badge.Length() != 1 || !strings.HasPrefix(badge.AttrOr("title", ""), "Freeleech ") || start.IsZero() {
		return time.Time{}, false
	}
	m := gtruRemaining.FindStringSubmatch(strings.TrimSpace(badge.Text()))
	if m == nil {
		return time.Time{}, false
	}
	hours, _ := strconv.Atoi(m[1])
	minutes, _ := strconv.Atoi(m[2])
	if hours == 0 && minutes == 0 {
		return time.Time{}, true
	}
	return start.Add(time.Duration(hours*60+minutes) * time.Minute), true
}

func (d *gtruDriver) ParseSearch(r gtruResponse) ([]v2.TorrentItem, error) {
	if r.doc == nil {
		return nil, nil
	}
	list := r.doc.Find("div.dc-search-grid")
	if list.Length() == 0 {
		if gtruEmptySearch(r.doc) {
			return nil, nil
		}
		return nil, v2.ErrParseError
	}
	var items []v2.TorrentItem
	rows := list.Find("article.dc-grid-card")
	rows.Each(func(_ int, row *goquery.Selection) {
		a := row.Find("a.dc-grid-card-title").First()
		u, e := d.local(a.AttrOr("href", ""))
		if e != nil || u.Path != "/details.php" {
			return
		}
		id := u.Query().Get("id")
		title := strings.TrimSpace(a.AttrOr("title", a.Text()))
		if !gtruValid.MatchString(id) || title == "" {
			return
		}
		item := v2.TorrentItem{ID: id, Title: title, SourceSite: "gtru", URL: d.base.Scheme + "://" + d.base.Host + "/details.php?id=" + id,
			DownloadURL: "/api/site/gtru/torrent/" + id + "/download", DiscountLevel: v2.DiscountNone}
		if end, known := gtruFreeUntil(row, r.requestedAt); !known {
			item.DiscountLevel = v2.DiscountUnknown
			item.DiscountErr = "invalid freeleech countdown"
		} else if end.After(time.Now()) {
			item.DiscountLevel = v2.DiscountFree
			item.DiscountEndTime = end
		}
		field := func(key string) string { return row.Find(".dc-grid-card-" + key).First().Text() }
		item.SizeBytes = gtruSize(field("size"))
		item.Seeders = int(gtruNumber(field("seeders")))
		item.Leechers = int(gtruNumber(field("leechers")))
		item.Snatched = int(gtruNumber(field("snat")))
		item.Category = row.Find(".dc-grid-main-cat").AttrOr("title", "")
		item.UploadedAt = gtruTime(row.Find(".dc-grid-card-age").AttrOr("title", ""))
		items = append(items, item)
	})
	if rows.Length() > 0 && len(items) == 0 {
		return nil, v2.ErrParseError
	}
	if r.freeOnly {
		free := items[:0]
		for _, item := range items {
			if item.IsFree() {
				free = append(free, item)
			}
		}
		items = free
	}
	return items, nil
}

func (d *gtruDriver) PrepareDownload(id string) (gtruRequest, error) {
	if !gtruValid.MatchString(id) {
		return gtruRequest{}, v2.ErrParseError
	}
	return gtruRequest{path: "/details.php?id=" + id, id: id}, nil
}

func (d *gtruDriver) ParseDownload(r gtruResponse) ([]byte, error) {
	return d.ParseDownloadContext(context.Background(), r)
}

func (d *gtruDriver) ParseDownloadContext(ctx context.Context, r gtruResponse) ([]byte, error) {
	if r.doc == nil || !gtruValid.MatchString(r.id) {
		return nil, v2.ErrParseError
	}
	links := r.doc.Find(".dc-details-actions a[href*='download.php/']")
	var target string
	for i := 0; i < links.Length(); i++ {
		u, e := d.local(links.Eq(i).AttrOr("href", ""))
		if e != nil || !strings.HasPrefix(u.EscapedPath(), "/download.php/"+r.id+"/") || strings.Contains(strings.TrimPrefix(u.Path, "/download.php/"+r.id+"/"), "/") {
			return nil, v2.ErrParseError
		}
		if target != "" && target != u.String() {
			return nil, v2.ErrParseError
		}
		target = u.String()
	}
	if target == "" {
		return nil, v2.ErrParseError
	}
	b, e := d.get(ctx, target)
	if e != nil {
		return nil, e
	}
	if e = v2.CheckTorrentFile(b); e != nil {
		return nil, e
	}
	return b, nil
}

func (d *gtruDriver) GetUserInfo(ctx context.Context) (v2.UserInfo, error) {
	info := v2.UserInfo{Site: "gtru"}
	p, e := d.Execute(ctx, gtruRequest{path: "/userdetails.php"})
	if e != nil {
		return info, e
	}
	info.Username = strings.TrimSpace(p.doc.Find(".ud-profile-name").First().Text())
	// Profile navigation identifies the account even when badges change the displayed name.
	a := p.doc.Find(".dc-profile-nav a.dc-btn-active[href*='userdetails.php?id=']").First()
	if a.Length() == 0 {
		a = p.doc.Find("nav a[href*='userdetails.php?id=']").First()
	}
	if u, err := d.local(a.AttrOr("href", "")); err == nil && u.Path == "/userdetails.php" && gtruValid.MatchString(u.Query().Get("id")) {
		info.UserID = u.Query().Get("id")
	}
	var hasUp, hasDown bool
	p.doc.Find(".ud-stat-row").Each(func(_ int, row *goquery.Selection) {
		value := strings.TrimSpace(row.Find(".ud-stat-value").Text())
		switch strings.TrimSuffix(strings.ToLower(strings.TrimSpace(row.Find(".ud-stat-label").Text())), ":") {
		case "uploaded", "已上传":
			info.Uploaded = gtruSize(value)
			hasUp = gtruSizeRE.MatchString(value)
		case "downloaded", "已下载":
			info.Downloaded = gtruSize(value)
			hasDown = gtruSizeRE.MatchString(value)
		case "share ratio", "份额ratio":
			info.Ratio = gtruNumber(value)
		case "total seed bonus", "总种子奖励":
			info.Bonus = gtruNumber(value)
		}
	})
	info.Seeding = int(gtruNumber(p.doc.Find("#activeseed").Text()))
	info.Leeching = int(gtruNumber(p.doc.Find("#activeleech").Text()))
	meta := p.doc.Find(".ud-profile-meta")
	info.Rank = strings.TrimSpace(meta.Find("gt-rank[title]").First().AttrOr("title", ""))
	info.JoinDate = gtruTime(meta.Find(".fa-calendar-o").Parent().Text())
	info.LastAccess = gtruTime(meta.Find(".fa-clock-o").Parent().Text())
	if info.Username == "" || !hasUp || !hasDown {
		return v2.UserInfo{}, v2.ErrParseError
	}
	if info.Ratio == 0 && info.Downloaded > 0 {
		info.Ratio = float64(info.Uploaded) / float64(info.Downloaded)
	}
	info.LastUpdate = time.Now().Unix()
	return info, nil
}
