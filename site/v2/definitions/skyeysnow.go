package definitions

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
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

// SkyeySnow (#1102). Only public detail URLs and the local download proxy leave the driver.
var SkyeySnowDefinition = &v2.SiteDefinition{
	ID:             "skyeysnow",
	Name:           "SkyeySnow",
	Description:    "天雪 Discuz",
	Schema:         v2.SchemaSkyeySnow,
	URLs:           []string{"https://www.skyey2.com/"},
	Aka:            []string{"天雪"},
	AuthMethod:     v2.AuthMethodCookie,
	FaviconURL:     "https://www.skyey2.com/favicon.ico",
	TimezoneOffset: "+0800",
	RateLimit:      0.5,
	RateBurst:      2,
	Attendance:     &v2.AttendanceConfig{Unsupported: "SkyeySnow 无需签到"},
	CreateDriver:   createSkyeySnowSite,
}

// Each host has its own login session and credential record.
var SkyeySnowAltDefinition = &v2.SiteDefinition{
	ID:             "skyeysnowalt",
	Name:           "SkyeySnow (skyeysnow.com)",
	Description:    "天雪 Discuz 备用入口",
	Schema:         v2.SchemaSkyeySnow,
	URLs:           []string{"https://skyeysnow.com/"},
	AuthMethod:     v2.AuthMethodCookie,
	FaviconURL:     "https://skyeysnow.com/favicon.ico",
	TimezoneOffset: "+0800",
	RateLimit:      0.5,
	RateBurst:      2,
	Attendance:     &v2.AttendanceConfig{Unsupported: "SkyeySnow 无需签到"},
	CreateDriver:   createSkyeySnowSite,
}

func init() {
	v2.RegisterSiteDefinition(SkyeySnowDefinition)
	v2.RegisterSiteDefinition(SkyeySnowAltDefinition)
}

type skyeysnowDriver struct {
	siteID string
	base   *url.URL
	cookie string
	client *v2.SiteHTTPClient
}

type skyeysnowResponse struct {
	doc *goquery.Document
	id  string
}

type skyeysnowRequest struct {
	path, id string
}

type skyeysnowSite struct {
	*v2.BaseSite[skyeysnowRequest, skyeysnowResponse]
	client *v2.SiteHTTPClient
}

func (s *skyeysnowSite) Close() error {
	if err := s.BaseSite.Close(); err != nil {
		return err
	}
	return s.client.Close()
}

func createSkyeySnowSite(config v2.SiteConfig, logger *zap.Logger) (v2.Site, error) {
	var opts struct{ Cookie string }
	if err := json.Unmarshal(config.Options, &opts); err != nil {
		return nil, err
	}
	if strings.TrimSpace(opts.Cookie) == "" {
		return nil, v2.ErrInvalidCredentials
	}
	origin := "https://www.skyey2.com/"
	if config.ID == "skyeysnowalt" {
		origin = "https://skyeysnow.com/"
	}
	raw := config.BaseURL
	if raw == "" {
		raw = origin
	}
	base, err := url.Parse(raw)
	if err != nil || base.Host == "" || base.User != nil || (base.Scheme != "https" && base.Scheme != "http") {
		return nil, fmt.Errorf("invalid SkyeySnow URL")
	}
	if base.Scheme+"://"+base.Host+"/" != origin {
		return nil, fmt.Errorf("SkyeySnow host does not match site ID")
	}
	return newSkyeySnowSite(config, logger, base, opts.Cookie), nil
}

func newSkyeySnowSite(config v2.SiteConfig, logger *zap.Logger, base *url.URL, cookie string) v2.Site {
	cfg := v2.DefaultSiteHTTPClientConfig()
	cfg.SiteID = config.ID
	driver := &skyeysnowDriver{siteID: config.ID, base: base, cookie: cookie, client: v2.NewSiteHTTPClient(cfg)}
	site := v2.NewBaseSite(driver, v2.BaseSiteConfig{ID: config.ID,
		Name: config.Name, Kind: v2.SiteSkyeySnow,
		RateLimit: config.RateLimit,
		RateBurst: config.RateBurst, Logger: logger})
	return &skyeysnowSite{site, driver.client}
}

// Resolve relative links against the configured origin before attaching credentials.
func (d *skyeysnowDriver) local(href string) (*url.URL, error) {
	u, err := d.base.Parse(strings.TrimSpace(href))
	if err != nil || u.User != nil || u.Scheme != d.base.Scheme || u.Host != d.base.Host || u.Fragment != "" {
		return nil, v2.ErrParseError
	}
	return u, nil
}

func (d *skyeysnowDriver) get(ctx context.Context, href string) ([]byte, error) {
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

func (d *skyeysnowDriver) Execute(ctx context.Context, r skyeysnowRequest) (skyeysnowResponse, error) {
	if err := ctx.Err(); err != nil {
		return skyeysnowResponse{}, err
	}
	data, err := d.get(ctx, r.path)
	if err != nil {
		return skyeysnowResponse{}, err
	}
	doc, err := goquery.NewDocumentFromReader(bytes.NewReader(data))
	if err != nil {
		return skyeysnowResponse{}, v2.ErrParseError
	}
	if doc.Find("form input[type=password]").Length() > 0 && doc.Find("#um strong.vwmy").Length() == 0 {
		return skyeysnowResponse{}, v2.ErrSessionExpired
	}
	return skyeysnowResponse{doc, r.id}, nil
}

var skyeysnowValid = regexp.MustCompile(`^[0-9]+$`)
var skyeysnowRatioRE = regexp.MustCompile(`分享率[：:\s]*([0-9]+(?:,[0-9]{3})*(?:\.[0-9]+)?)`)
var skyeysnowSizeRE = regexp.MustCompile(`(?i)([0-9.,]+)\s*([KMGTPE]?)i?B\b`)

func skyeysnowNumber(s string) float64 {
	x, _ := strconv.ParseFloat(strings.ReplaceAll(strings.TrimSpace(s), ",", ""), 64)
	return x
}

func skyeysnowSize(s string) int64 {
	m := skyeysnowSizeRE.FindStringSubmatch(s)
	if m == nil {
		return 0
	}
	power := strings.Index("BKMGTPE", strings.ToUpper(m[2]))
	return int64(skyeysnowNumber(m[1]) * float64(int64(1)<<(10*power)))
}

var skyeysnowDateRE = regexp.MustCompile(`\d{4}-\d\d-\d\d(?:\s*\d\d:\d\d(?::\d\d)?)?`)

func skyeysnowTime(s string) int64 {
	date := strings.Join(strings.Fields(skyeysnowDateRE.FindString(s)), "")
	for _, layout := range []string{"2006-01-0215:04:05", "2006-01-0215:04", "2006-01-02"} {
		if t, e := v2.ParseTimeInCST(layout, date); e == nil {
			return t.Unix()
		}
	}
	return 0
}

var errSkyeySnowPromotion = errors.New("skyeysnow: ambiguous promotion")
var skyeysnowToggleSuffix = regexp.MustCompile(`\[显示做种列表\]\s*\[隐藏做种列表\]$`)
var skyeysnowFreeRE = regexp.MustCompile(`^\[FREE,直到\s+([0-9]{2}-[0-9]{2} [0-9]{2}:[0-9]{2}:[0-9]{2})\]$`)

// Only trust the first post's tracker metadata, never a title or reply.
// The timestamp omits the year. Only December -> January implies rollover.
func skyeysnowPromotion(doc *goquery.Document, now time.Time) (v2.DiscountLevel, time.Time, error) {
	if doc.Find("#um strong.vwmy").Length() == 0 {
		return v2.DiscountUnknown, time.Time{}, v2.ErrSessionExpired
	}
	meta := doc.Find("#postlist .pct").First().Find(".pi").FilterFunction(func(_ int, s *goquery.Selection) bool {
		return s.Find("a[href*='download.php?id=']").Length() > 0
	}).First()
	if meta.Length() == 0 {
		return v2.DiscountUnknown, time.Time{}, v2.ErrParseError
	}
	// A badge can share a bold element with the two seeder toggles.
	// Strip only a verified pair of links, never arbitrary trailing text.
	var label string
	for _, b := range meta.ChildrenFiltered("b").EachIter() {
		text := strings.TrimSpace(b.Text())
		compact := strings.Join(strings.Fields(text), "")
		links := b.Find("a")
		switch compact {
		case "[HTTPS]", "[搜索萌百][搜索字幕]":
			if links.Length() > 0 {
				continue
			}
		}
		if links.Length() == 2 &&
			strings.Trim(strings.TrimSpace(links.Eq(0).Text()), "[]") == "显示做种列表" &&
			strings.Trim(strings.TrimSpace(links.Eq(1).Text()), "[]") == "隐藏做种列表" {
			text = strings.TrimSpace(skyeysnowToggleSuffix.ReplaceAllString(text, ""))
		}
		if text == "" {
			continue
		}
		if label != "" {
			return v2.DiscountUnknown, time.Time{}, errSkyeySnowPromotion
		}
		label = text
	}
	switch label {
	case "":
		return v2.DiscountNone, time.Time{}, nil
	case "[FREE]":
		return v2.DiscountFree, time.Time{}, nil
	case "[70%下载]":
		return v2.DiscountPercent70, time.Time{}, nil
	}
	match := skyeysnowFreeRE.FindStringSubmatch(label)
	if match == nil {
		return v2.DiscountUnknown, time.Time{}, errSkyeySnowPromotion
	}
	local := now.In(v2.CSTLocation)
	year := local.Year()
	if local.Month() == time.December && strings.HasPrefix(match[1], "01-") {
		year++
	}
	end, err := v2.ParseTimeInCST("2006-01-02 15:04:05", strconv.Itoa(year)+"-"+match[1])
	if err != nil || end.Sub(now) > 31*24*time.Hour {
		return v2.DiscountUnknown, time.Time{}, errSkyeySnowPromotion
	}
	if !end.After(now) {
		return v2.DiscountNone, time.Time{}, nil
	}
	return v2.DiscountFree, end, nil
}

// The list has no reliable promotion badge. Both modes read the first post
// under the site's rate limit. Keep time for returning ordinary search rows.
func (s *skyeysnowSite) Search(ctx context.Context, q v2.SearchQuery) ([]v2.TorrentItem, error) {
	items, err := s.BaseSite.Search(ctx, q)
	if err != nil || len(items) == 0 {
		return items, err
	}
	detailCtx := ctx
	if !q.FreeOnly {
		if q.PageSize > 0 && q.PageSize < len(items) {
			items = items[:q.PageSize]
		}
		deadline := time.Now().Add(30 * time.Second)
		if until, ok := ctx.Deadline(); ok {
			reserve := min(time.Second, time.Until(until)/10)
			if until.Add(-reserve).Before(deadline) {
				deadline = until.Add(-reserve)
			}
		}
		var cancel context.CancelFunc
		detailCtx, cancel = context.WithDeadline(ctx, deadline)
		defer cancel()
	}
	results := items[:0]
	for i, item := range items {
		level, end, err := s.threadPromotion(detailCtx, item.ID)
		if err != nil {
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
			if q.FreeOnly && errors.Is(err, errSkyeySnowPromotion) {
				continue
			}
			var timeout net.Error
			if !q.FreeOnly && (detailCtx.Err() != nil || errors.Is(err, context.DeadlineExceeded) || (errors.As(err, &timeout) && timeout.Timeout())) {
				for j := i; j < len(items); j++ {
					items[j].DiscountLevel = v2.DiscountUnknown
					items[j].DiscountErr = "skyeysnow: detail timeout"
				}
				return items, nil
			}
			if q.FreeOnly || (!errors.Is(err, v2.ErrParseError) && !errors.Is(err, v2.ErrTorrentNotFound) && !errors.Is(err, errSkyeySnowPromotion)) {
				return nil, err
			}
			item.DiscountLevel = v2.DiscountUnknown
			item.DiscountErr = "skyeysnow: unavailable promotion metadata"
		} else {
			if q.FreeOnly && level != v2.DiscountFree {
				continue
			}
			item.DiscountLevel = level
			item.DiscountEndTime = end.UTC()
			if level == v2.DiscountFree && end.IsZero() {
				// Current search result only. Never authorize automation as permanent freeleech.
				item.DiscountValidity = v2.FreeUnknown
			}
		}
		results = append(results, item)
		if q.PageSize > 0 && len(results) >= q.PageSize {
			break
		}
	}
	return results, nil
}

func (s *skyeysnowSite) threadPromotion(ctx context.Context, id string) (v2.DiscountLevel, time.Time, error) {
	if err := s.GetRateLimiter().Wait(ctx); err != nil {
		// Wait can reject a reservation before the deadline actually expires.
		if _, ok := ctx.Deadline(); ok && ctx.Err() == nil {
			return v2.DiscountUnknown, time.Time{}, context.DeadlineExceeded
		}
		return v2.DiscountUnknown, time.Time{}, err
	}
	detail, err := s.GetDriver().Execute(ctx, skyeysnowRequest{path: "/forum.php?mod=viewthread&tid=" + id})
	if err != nil {
		return v2.DiscountUnknown, time.Time{}, err
	}
	return skyeysnowPromotion(detail.doc, time.Now())
}

func (d *skyeysnowDriver) PrepareSearch(q v2.SearchQuery) (skyeysnowRequest, error) {
	params := url.Values{"search": {q.Keyword}, "mod": {"torrents"}}
	if q.Page > 1 {
		params.Set("page", strconv.Itoa(q.Page))
	}
	return skyeysnowRequest{path: "/forum.php?" + params.Encode()}, nil
}

// Discuz can return a login prompt, an error message or an empty search
// with HTTP 200. Only inspect the message panel for login instructions.
var skyeysnowLoginPrompt = regexp.MustCompile(`(?:未|需要先?|[請请](?:先|重新)?)\s*登[录錄入]|登[录錄入](?:状态|狀態)?已?(?:失效|过期|過期)`)

// Both domains render a standalone "Nothing Find" div instead of the table.
// Missing markup alone is not evidence of an empty result.
func skyeysnowEmptySearch(doc *goquery.Document) bool {
	if doc.Find("#um strong.vwmy").Length() == 0 || doc.Find("#ct input[name=search]").Length() == 0 ||
		doc.Find("table.torrents, td.torrent_title, table.torrentname, #ct a[href*='mod=viewthread'][href*='tid=']").Length() != 0 {
		return false
	}
	return doc.Find("#ct div").FilterFunction(func(_ int, el *goquery.Selection) bool {
		return strings.TrimSpace(el.Text()) == "Nothing Find"
	}).Length() > 0
}

func (d *skyeysnowDriver) ParseSearch(r skyeysnowResponse) ([]v2.TorrentItem, error) {
	if r.doc == nil {
		return nil, nil
	}
	if panel := r.doc.Find("#messagetext"); panel.Length() > 0 {
		if skyeysnowLoginPrompt.MatchString(panel.Text()) {
			return nil, v2.ErrSessionExpired
		}
		return nil, fmt.Errorf("SkyeySnow: unexpected search message: %w", v2.ErrParseError)
	}
	list := r.doc.Find("table.torrents")
	rows := list.Find("td.torrent_title")
	if rows.Length() == 0 {
		if skyeysnowEmptySearch(r.doc) {
			return []v2.TorrentItem{}, nil
		}
		return nil, fmt.Errorf("SkyeySnow: unrecognized search layout: %w", v2.ErrParseError)
	}
	var items []v2.TorrentItem
	rows.Each(func(_ int, row *goquery.Selection) {
		a := row.Find("a[title]").First()
		u, e := d.local(a.AttrOr("href", ""))
		if e != nil || u.Path != "/forum.php" || u.Query().Get("mod") != "viewthread" {
			return
		}
		id := u.Query().Get("tid")
		title := strings.TrimSpace(a.AttrOr("title", a.Text()))
		if !skyeysnowValid.MatchString(id) || title == "" {
			return
		}
		item := v2.TorrentItem{ID: id, Title: title, SourceSite: d.siteID, URL: d.base.Scheme + "://" + d.base.Host + "/forum.php?mod=viewthread&tid=" + id,
			DownloadURL: "/api/site/skyeysnow/torrent/" + id + "/download", DiscountLevel: v2.DiscountNone}
		// The nested title table belongs to one outer torrent row. Column 5 counts cloud downloads.
		cells := row.Closest("table.torrentname").Closest("tr").ChildrenFiltered("td")
		if cells.Length() < 7 {
			return
		}
		item.Category = strings.TrimSpace(cells.Eq(0).Text())
		item.UploadedAt = skyeysnowTime(cells.Eq(2).Text())
		item.SizeBytes = skyeysnowSize(cells.Eq(3).Text())
		item.Leechers = max(0, int(skyeysnowNumber(cells.Eq(5).Text())))
		item.Seeders = max(0, int(skyeysnowNumber(cells.Eq(6).Text())))
		items = append(items, item)
	})
	if len(items) == 0 {
		return nil, v2.ErrParseError
	}
	return items, nil
}

func (d *skyeysnowDriver) PrepareDownload(id string) (skyeysnowRequest, error) {
	if !skyeysnowValid.MatchString(id) {
		return skyeysnowRequest{}, v2.ErrParseError
	}
	return skyeysnowRequest{path: "/forum.php?mod=viewthread&tid=" + id, id: id}, nil
}

func (d *skyeysnowDriver) ParseDownload(r skyeysnowResponse) ([]byte, error) {
	return d.ParseDownloadContext(context.Background(), r)
}

func (d *skyeysnowDriver) ParseDownloadContext(ctx context.Context, r skyeysnowResponse) ([]byte, error) {
	if r.doc == nil || !skyeysnowValid.MatchString(r.id) {
		return nil, v2.ErrParseError
	}
	links := r.doc.Find("div.pi a[href*='download.php?id=']")
	var target, attachment string
	for i := 0; i < links.Length(); i++ {
		u, e := d.local(links.Eq(i).AttrOr("href", ""))
		if e != nil || u.Path != "/download.php" || !skyeysnowValid.MatchString(u.Query().Get("id")) {
			return nil, v2.ErrParseError
		}
		// The same attachment appears with and without a personalized key.
		// Keep the cookie-only route. Never treat two attachment IDs as one.
		q, err := url.ParseQuery(u.RawQuery)
		if err != nil || len(q["id"]) != 1 || (attachment != "" && attachment != q.Get("id")) {
			return nil, v2.ErrParseError
		}
		attachment = q.Get("id")
		if len(q) == 1 {
			target = u.String()
		}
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

func (d *skyeysnowDriver) GetUserInfo(ctx context.Context) (v2.UserInfo, error) {
	info := v2.UserInfo{Site: d.siteID}
	home, e := d.Execute(ctx, skyeysnowRequest{path: "/"})
	if e != nil {
		return info, e
	}
	a := home.doc.Find("#um strong.vwmy a[href*='uid=']").First()
	u, e := d.local(a.AttrOr("href", ""))
	if e != nil || u.Path != "/home.php" {
		return info, v2.ErrParseError
	}
	info.UserID = u.Query().Get("uid")
	if !skyeysnowValid.MatchString(info.UserID) {
		return info, v2.ErrParseError
	}
	info.Username = strings.TrimSpace(a.Text())
	p, e := d.Execute(ctx, skyeysnowRequest{path: "/home.php?mod=space&uid=" + info.UserID})
	if e != nil {
		return info, e
	}
	var hasUp, hasDown bool
	p.doc.Find("#psts li,#pbbs li").Each(func(_ int, li *goquery.Selection) {
		label := strings.TrimSpace(li.Find("em").First().Text())
		value := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(li.Text()), label))
		_, volume, _ := strings.Cut(value, "/")
		switch label {
		case "上传积分/上传量":
			info.Uploaded = skyeysnowSize(volume)
			hasUp = skyeysnowSizeRE.MatchString(volume)
		case "下载积分/下载量":
			info.Downloaded = skyeysnowSize(volume)
			hasDown = skyeysnowSizeRE.MatchString(volume)
		case "做种数估计":
			info.Seeding = int(skyeysnowNumber(value))
		case "保种积分":
			// The profile may append a G unit after the grouped points value.
			info.Bonus = skyeysnowNumber(strings.TrimSuffix(value, "G"))
		case "注册时间":
			info.JoinDate = skyeysnowTime(value)
		case "最后访问":
			info.LastAccess = skyeysnowTime(value)
		}
	})
	info.Rank = strings.TrimSpace(strings.TrimPrefix(p.doc.Find(".u_profile a[href*='usergroup']").First().Text(), "用户组:"))
	if info.Username == "" || !hasUp || !hasDown {
		return v2.UserInfo{}, v2.ErrParseError
	}
	// Prefer the displayed ratio, including zero. Transfer volumes are rounded.
	// Discuz may render the label inline with other account statistics.
	var displayed string
	p.doc.Find(".u_profile li").EachWithBreak(func(_ int, li *goquery.Selection) bool {
		if m := skyeysnowRatioRE.FindStringSubmatch(li.Text()); m != nil {
			displayed = m[1]
			return false
		}
		return true
	})
	if displayed != "" {
		info.Ratio = skyeysnowNumber(displayed)
	} else if info.Downloaded > 0 {
		info.Ratio = float64(info.Uploaded) / float64(info.Downloaded)
	}
	info.LastUpdate = time.Now().Unix()
	return info, nil
}
