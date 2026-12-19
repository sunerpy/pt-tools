package definitions

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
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

// TTG（totheglory.im，站内也叫「听听歌」「套套哥」）是站点自己的程序，页面像早年的 TBSource，不是 NexusPHP：
// 没有给第三方用的 API，用登录后的 Cookie 读网页。页面结构按 2026-12-11 登录后的中文界面整理（用户提交的采集包）：
//
//   - /browse.php：种子列表与搜索。search_field 是关键词（站点把分类、免费这些筛选也写进这个字段），c 是区
//     （M 影视&音乐，G 游戏&软件），page 是页码（从 0 起，一页 100 个）。列表是 table#torrent_table，
//     一个种子一行 tr.hover_hr，行的 id 就是种子编号
//   - /t/{id}/：种子详情，一行一项（td.heading 或 td.rowhead 是项名）。「下载种子文件」一行是带 Cookie 下载用的
//     /dl/{id}/{一串数字}（每次打开页面都不同），「种子链接」一行是带个人 passkey 的 /dl/{id}/{passkey}，不用它
//   - 每一页的页头：自己的用户链接、分享率、上传下载（title 里是精确到 0.01 MB 的值）、做种与下载数、积分，以及签到入口
//   - /userdetails.php?id={id}：注册日期、上次访问、等级、积分；「当前上传」是在做种的种子，「HR记录」是 H&R 考核中的种子
//   - /mybonus.php：「总计」一行是每小时的积分。这一页没有采到样本，写法按 PT-depiler（MIT）的 TTG 定义
//   - 签到：页头的「签到」链接由页面脚本 POST /signed.php，两个参数 signed_timestamp、signed_token 写在页面脚本里
//
// 页面上的时间按账号「控制面板 → 时区」显示：采集包的账号是 GMT+8，页头的「当前时间」、列表的「添加于」与免费的
// 「Freeleech将持续到…」都和北京时间对得上。别的时区按页头的「当前时间」和现在的北京时间算出差多少再换算
// （见 ttgTimeShift）；算不出时，免费的结束时间按认不出处理。
var TTGDefinition = &v2.SiteDefinition{
	ID:             "ttg",
	Name:           "TTG",
	Aka:            []string{"ToTheGlory", "To The Glory", "听听歌", "套套哥"},
	Description:    "综合性 PT 站点（影视、音乐、游戏），站点自己的程序，用 Cookie 访问",
	Schema:         v2.SchemaTTG,
	AuthMethod:     v2.AuthMethodCookie,
	URLs:           []string{ttgDefaultBaseURL},
	FaviconURL:     "https://totheglory.im/favicon.ico",
	TimezoneOffset: "+0800",
	RateLimit:      0.5,
	RateBurst:      2,
	// 签到由驱动完成（Attend）：页面上的参数每次都不同，这里写明请求的地址与方法，界面据此显示能签到
	Attendance: &v2.AttendanceConfig{Path: ttgSignedPath, Method: http.MethodPost},
	// H&R 只对标了「Hit and Run」图标的种子（列表上的 hit_run.gif），不是整站；做种要求的时长没有采到站规，
	// 在站点详情的设置里填
	LevelRequirements: ttgLevelRequirements,
	CreateDriver:      createTTGSite,
}

// ttgLevelRequirements 按 PT-depiler（MIT，src/packages/site/definitions/totheglory.ts，2026-12-09 的 76487193）整理，
// 没有采到站点的等级说明页核对；Interval 是注册满多久，Downloaded 与 Ratio 两项都要满足。
var ttgLevelRequirements = []v2.SiteLevelRequirement{
	{ID: 1, Name: "Byte", Privilege: "新注册的初始等级，要过新人考核"},
	{ID: 2, Name: "KiloByte", Interval: "P5W", Downloaded: "60GB", Ratio: 1.1, Privilege: "可以申请种子候选"},
	{ID: 3, Name: "MegaByte", Interval: "P8W", Downloaded: "150GB", Ratio: 2.0},
	{ID: 4, Name: "GigaByte", Interval: "P8W", Downloaded: "250GB", Ratio: 2.0, Privilege: "可以挂起账号，可以进积分商城"},
	{ID: 5, Name: "TeraByte", Interval: "P8W", Downloaded: "500GB", Ratio: 2.5, Privilege: "可以用积分买邀请，可以看全站（含游戏区）与邀请区"},
	{ID: 6, Name: "PetaByte", Interval: "P16W", Downloaded: "750GB", Ratio: 2.5, Privilege: "可以直接发布种子"},
	{ID: 7, Name: "ExaByte", Interval: "P24W", Downloaded: "1TB", Ratio: 3.0, Privilege: "自己挂起的账号不会被清除"},
	{ID: 8, Name: "ZettaByte", Interval: "P24W", Downloaded: "1.5TB", Ratio: 3.5},
	{ID: 9, Name: "YottaByte", Interval: "P24W", Downloaded: "2.5TB", Ratio: 4.0, Privilege: "可以看排行榜"},
	{ID: 10, Name: "BrontoByte", Interval: "P32W", Downloaded: "3.5TB", Ratio: 5.0, Privilege: "账号永久保留"},
	{ID: 11, Name: "NonaByte", Interval: "P48W", Downloaded: "5TB", Uploaded: "50TB", Ratio: 6.0, Privilege: "账号永久保留"},
	{ID: 12, Name: "DoggaByte", Interval: "P48W", Downloaded: "10TB", Uploaded: "100TB", Ratio: 6.0, Privilege: "账号永久保留"},
	{ID: 100, Name: "资深组", GroupType: v2.LevelGroupVIP, Privilege: "元老组：免考核，长期不访问也保留账号"},
	{ID: 101, Name: "VIP", GroupType: v2.LevelGroupVIP, Privilege: "对站点有特殊贡献的用户或合作者：只计上传量，不计下载量"},
}

func init() {
	v2.RegisterSiteDefinition(TTGDefinition)
}

func createTTGSite(config v2.SiteConfig, logger *zap.Logger) (v2.Site, error) {
	var opts v2.TTGOptions
	if len(config.Options) > 0 {
		if err := json.Unmarshal(config.Options, &opts); err != nil {
			return nil, fmt.Errorf("parse TTG options: %w", err)
		}
	}
	if strings.TrimSpace(opts.Cookie) == "" {
		return nil, errors.New("TTG 站点需要配置 Cookie（登录 totheglory.im 以后浏览器里的整串 Cookie）")
	}

	siteID := config.ID
	if siteID == "" {
		siteID = ttgDefaultSiteID
	}
	baseURL := config.BaseURL
	if baseURL == "" {
		baseURL = ttgDefaultBaseURL
		if def := v2.GetDefinitionRegistry().GetOrDefault(siteID); def != nil && len(def.URLs) > 0 {
			baseURL = def.URLs[0]
		}
	}
	if logger == nil {
		logger = zap.NewNop()
	}

	driver := newTTGDriver(ttgDriverConfig{BaseURL: baseURL, Cookie: opts.Cookie, SiteID: siteID})
	return v2.NewBaseSite(driver, v2.BaseSiteConfig{
		ID:        config.ID,
		Name:      config.Name,
		Kind:      v2.SiteTTG,
		RateLimit: config.RateLimit,
		RateBurst: config.RateBurst,
		Logger:    logger.With(zap.String("site", config.ID)),
	}), nil
}

const (
	// ttgDefaultSiteID、ttgDefaultBaseURL 是站点定义里的 ID 与地址：工厂与驱动没拿到时用它们
	ttgDefaultSiteID  = "ttg"
	ttgDefaultBaseURL = "https://totheglory.im/"
	ttgUserAgent      = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/120.0.0.0 Safari/537.36"
	ttgAcceptHTML     = "text/html,application/xhtml+xml,application/xml;q=0.9,*/*;q=0.8"
	// ttgPanelPath 是控制面板：页头有用户链接、统计与签到参数，取用户信息与签到都从它开始
	ttgPanelPath      = "/my.php"
	ttgUserDetailPath = "/userdetails.php"
	ttgBonusPath      = "/mybonus.php"
	ttgSignedPath     = "/signed.php"
	ttgTimeLayout     = "2006-01-02 15:04:05"
	// ttgSectionMedia 是默认搜的区（影视&音乐）；另一个区 G 是游戏&软件
	ttgSectionMedia = "M"
	ttgSectionGames = "G"
)

// ttgPageDelay 是一次操作里两页之间隔多久（取用户信息三页、签到三次请求）；测试里调成 0。
var ttgPageDelay = 500 * time.Millisecond

// ttgNow 是驱动没给 Now 时用的当前时间（和页头的「当前时间」比，算出账号的时区）；测试里换成固定的时间。
var ttgNow = time.Now

var (
	ttgNumericRe = regexp.MustCompile(`^\d+$`)
	ttgPageRe    = regexp.MustCompile(`^/t/(\d+)/?$`)
	// ttgDownloadRe 是下载地址 /dl/{id}/{数字或 passkey}；打包下载 /dl/{id}/zip/{…} 不认
	ttgDownloadRe = regexp.MustCompile(`^/dl/(\d+)/[^/]+/?$`)
	ttgIMDbRe     = regexp.MustCompile(`(?i)^tt(\d{5,})$`)
	ttgSizeRe     = regexp.MustCompile(`(?i)(\d[\d,]*(?:\.\d+)?)\s*([KMGTP]?i?B)\b`)
	ttgBytesRe    = regexp.MustCompile(`\(([\d,]+)\s*字节\)`)
	ttgIntRe      = regexp.MustCompile(`\d[\d,]*`)
	ttgFloatRe    = regexp.MustCompile(`\d[\d,]*(?:\.\d+)?`)
	// ttgTimeRe 是「2026-12-10 21:49:50」；列表上日期和时间之间是 <br>，读成文字时可能连在一起
	ttgTimeRe = regexp.MustCompile(`(\d{4}-\d{2}-\d{2})\s*(\d{1,2}:\d{2}:\d{2})`)
	ttgBrRe   = regexp.MustCompile(`(?i)<br\s*/?>`)
	// ttgFreeMsgRe 是列表上免费的结束时间：<span data-freeleech-msg="Freeleech将持续到2026年12月12日21点23分,加油呀~">
	ttgFreeMsgRe = regexp.MustCompile(`(\d{4})年(\d{1,2})月(\d{1,2})日\s*(\d{1,2})点(\d{1,2})分`)
	// ttgPromoEndRe 是详情页简述末尾站点加的一句：「…离过期时间还有5 小时 ，到期时间为2026-12-11 22:08」
	ttgPromoEndRe = regexp.MustCompile(`到期时间为\s*(\d{4}-\d{2}-\d{2}\s+\d{1,2}:\d{2}(?::\d{2})?)`)
	ttgRatioRe    = regexp.MustCompile(`分享率\s*[:：]\s*([\d.,]+|Inf\.?|∞)`)
	// ttgClockRe 是页头右边的「当前时间 : 16:55」：账号时区的时钟，只到分钟
	ttgClockRe    = regexp.MustCompile(`当前时间\s*[:：]\s*(\d{1,2}):(\d{2})`)
	ttgPeersRe    = regexp.MustCompile(`(\d[\d,]*)\s*做种者\D+(\d[\d,]*)\s*下载者`)
	ttgSnatchedRe = regexp.MustCompile(`完成下载[：:]\s*(\d[\d,]*)`)
	// ttgSignedRe 取页面脚本里的签到参数：$.post("/signed.php", {signed_timestamp: "…", signed_token: "…"}, …)
	ttgSignedRe = regexp.MustCompile(`signed_timestamp:\s*["'](\d+)["']\s*,\s*signed_token:\s*["']([0-9A-Za-z_-]+)["']`)

	errTTGNoDownloadLink = errors.New("详情页上没有下载种子文件的链接")
)

type ttgRequest struct {
	Path   string
	Params url.Values
	// Detail 为真时 404 按「种子不存在」报（种子详情页、按编号下载的第一步）
	Detail bool
	// FreeOnly 是只要免费种子：站点的「免费」筛选写在关键词里、写法没有核实，所以照常搜，读列表时再挑出免费的
	FreeOnly bool
}

type ttgResponse struct {
	StatusCode int
	Body       []byte
	Document   *goquery.Document
	FreeOnly   bool
}

type ttgDriver struct {
	baseURL    string
	cookie     string
	siteID     string
	httpClient *v2.SiteHTTPClient
	now        func() time.Time
}

type ttgDriverConfig struct {
	BaseURL string
	Cookie  string
	// SiteID 是站点在 pt-tools 里注册的 ID：搜索结果的代理下载地址按它找站点，全局设置的「站点代理」按它判定
	SiteID     string
	HTTPClient *v2.SiteHTTPClient
	Now        func() time.Time
}

func newTTGDriver(cfg ttgDriverConfig) *ttgDriver {
	client := cfg.HTTPClient
	if client == nil {
		client = v2.NewSiteHTTPClient(v2.SiteHTTPClientConfig{
			Timeout:   30 * time.Second,
			UserAgent: ttgUserAgent,
			SiteID:    cfg.SiteID,
		})
	}
	now := cfg.Now
	if now == nil {
		now = func() time.Time { return ttgNow() }
	}
	siteID := cfg.SiteID
	if siteID == "" {
		siteID = ttgDefaultSiteID
	}
	return &ttgDriver{
		baseURL:    strings.TrimRight(strings.TrimSpace(cfg.BaseURL), "/"),
		cookie:     strings.TrimSpace(cfg.Cookie),
		siteID:     siteID,
		httpClient: client,
		now:        now,
	}
}

func (d *ttgDriver) headers(accept string) map[string]string {
	return map[string]string{
		"Cookie":          d.cookie,
		"Accept":          accept,
		"Accept-Language": "zh-CN,zh;q=0.9",
	}
}

// Execute 取一页网页。登录页（Cookie 失效、没填对）报 ErrSessionExpired，Cloudflare 质询、401/403、429 与别的 HTTP 错误
// 各报各的；req.Detail 时 404 报 ErrTorrentNotFound。
func (d *ttgDriver) Execute(ctx context.Context, req ttgRequest) (ttgResponse, error) {
	fullURL := d.baseURL + req.Path
	if len(req.Params) > 0 {
		fullURL += "?" + req.Params.Encode()
	}
	resp, err := d.httpClient.DoRequest(ctx, http.MethodGet, fullURL, nil, d.headers(ttgAcceptHTML))
	if err != nil {
		return ttgResponse{}, fmt.Errorf("请求 %s: %w", req.Path, err)
	}
	res := ttgResponse{StatusCode: resp.StatusCode, Body: resp.Body, FreeOnly: req.FreeOnly}
	if err = ttgStatusErr(resp, req.Detail); err != nil {
		return res, err
	}
	doc, err := goquery.NewDocumentFromReader(bytes.NewReader(resp.Body))
	if err != nil {
		return res, fmt.Errorf("parse HTML: %w", err)
	}
	res.Document = doc
	if ttgIsLoginPage(doc) {
		return res, ttgWithTitle(v2.ErrSessionExpired, doc)
	}
	return res, nil
}

func ttgStatusErr(resp *v2.HTTPResponse, detail bool) error {
	switch {
	case resp.IsCloudflareChallenge():
		return fmt.Errorf("HTTP %d: %w", resp.StatusCode, v2.ErrCloudflareChallenge)
	case resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden:
		return fmt.Errorf("HTTP %d: %w", resp.StatusCode, v2.ErrInvalidCredentials)
	case resp.StatusCode == http.StatusTooManyRequests:
		return fmt.Errorf("HTTP 429: %w", v2.ErrRateLimited)
	case detail && resp.StatusCode == http.StatusNotFound:
		return fmt.Errorf("HTTP 404: %w", v2.ErrTorrentNotFound)
	case resp.StatusCode != http.StatusOK:
		return &v2.HTTPStatusError{Code: resp.StatusCode}
	}
	return nil
}

// ttgSignedIn 报告页面是不是登录以后的：页头有退出链接（/logout.php）。
func ttgSignedIn(doc *goquery.Document) bool {
	return doc.Find("a[href*='logout.php']").Length() > 0
}

// ttgIsLoginPage 报告页面是不是登录页：有提交到 takelogin.php 的表单，或者有密码框又不是登录以后的页面。
// 登录页没有采到样本，按这一系程序的登录表单认。
func ttgIsLoginPage(doc *goquery.Document) bool {
	if doc.Find("form[action*='takelogin']").Length() > 0 {
		return true
	}
	return doc.Find("input[type='password']").Length() > 0 && !ttgSignedIn(doc)
}

// ttgIsLoginBody 是 ttgIsLoginPage 的字节版：下载种子、签到时站点回的是不是登录页。
func ttgIsLoginBody(body []byte) bool {
	return bytes.Contains(body, []byte("takelogin")) && !bytes.Contains(body, []byte("logout.php"))
}

// ttgWithTitle 在 err 后面写上页面标题，看得出站点回的是哪一页；errors.Is 照样认 err。
func ttgWithTitle(err error, doc *goquery.Document) error {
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

// PrepareSearch 拼 /browse.php 的查询：关键词 search_field（IMDb 编号 tt1234567 写成站点认的 IMDB1234567）、
// 区 c（分类写 M 或 G，不写时搜影视&音乐）、页码 page（从 0 起）。
func (d *ttgDriver) PrepareSearch(query v2.SearchQuery) (ttgRequest, error) {
	keyword := strings.TrimSpace(query.Keyword)
	if m := ttgIMDbRe.FindStringSubmatch(keyword); m != nil {
		keyword = "IMDB" + m[1]
	}
	section := ttgSectionMedia
	if c := strings.ToUpper(strings.TrimSpace(query.Category)); c == ttgSectionGames {
		section = c
	}
	params := url.Values{}
	params.Set("search_field", keyword)
	params.Set("c", section)
	if query.Page > 1 {
		params.Set("page", strconv.Itoa(query.Page-1))
	}
	return ttgRequest{Path: "/browse.php", Params: params, FreeOnly: query.FreeOnly}, nil
}

// ttgColumns 是种子列表里添加于、大小、完成数、做种/下载这几列的位置：按表头的文字找，认不出时用 2026-12 的十列布局
// （类别、名称、文件、评论、添加于、TTL、大小、完成、做种/下载、上传者）。
type ttgColumns struct {
	added, size, snatched, peers int
}

func ttgFindColumns(table *goquery.Selection) ttgColumns {
	cols := ttgColumns{added: 4, size: 6, snatched: 7, peers: 8}
	table.Find("tr").First().ChildrenFiltered("td").Each(func(i int, td *goquery.Selection) {
		switch label := ttgText(td); {
		case strings.Contains(label, "添加"):
			cols.added = i
		case label == "大小" || label == "尺寸":
			cols.size = i
		case label == "完成":
			cols.snatched = i
		case strings.HasPrefix(label, "做种"):
			cols.peers = i
		}
	})
	return cols
}

// ParseSearch 读种子列表。登录以后的页面上没有种子表时（搜不到东西）是空列表；不是登录以后的页面报 ErrUnexpectedPage；
// 列表上有行却一行也认不出（站点改了页面）报 ErrParseError，不当成没有结果。搜索时要了只看免费，这里挑出免费的。
func (d *ttgDriver) ParseSearch(res ttgResponse) ([]v2.TorrentItem, error) {
	doc := res.Document
	if doc == nil {
		return nil, v2.ErrParseError
	}
	table := doc.Find("table#torrent_table").First()
	if table.Length() == 0 {
		if ttgSignedIn(doc) && doc.Find("form[action*='browse.php']").Length() > 0 {
			return []v2.TorrentItem{}, nil
		}
		return nil, ttgWithTitle(v2.ErrUnexpectedPage, doc)
	}
	cols := ttgFindColumns(table)
	clock := ttgPageClock(doc, d.now())
	rows := table.Find("tr.hover_hr")
	items := make([]v2.TorrentItem, 0, rows.Length())
	parsed := 0
	rows.Each(func(_ int, row *goquery.Selection) {
		item, ok := d.parseRow(row, cols, clock)
		if !ok {
			return
		}
		parsed++
		if res.FreeOnly && item.DiscountLevel != v2.DiscountFree && item.DiscountLevel != v2.Discount2xFree {
			return
		}
		items = append(items, item)
	})
	if rows.Length() > 0 && parsed == 0 {
		return nil, fmt.Errorf("%w: 种子列表有 %d 行，一行也没认出来", v2.ErrParseError, rows.Length())
	}
	return items, nil
}

// parseRow 读列表上的一行：类别图标、名称（div.name_left 里的 /t/{id}/ 链接，<b> 里 <br> 前是标题、后面是副标题；
// 后面跟着优惠图标、免费的结束时间与 H&R 图标）、文件数、评论数、添加于、TTL、大小、完成数、做种/下载、上传者。
func (d *ttgDriver) parseRow(row *goquery.Selection, cols ttgColumns, clock ttgClock) (v2.TorrentItem, bool) {
	cells := row.ChildrenFiltered("td")
	nameBox := row.Find("div.name_left").First()
	link := nameBox.Find("a[href*='/t/']").First()
	id := ttgTorrentIDFromLink(link.AttrOr("href", ""))
	if id == "" {
		id = strings.TrimSpace(row.AttrOr("id", ""))
	}
	title, subtitle := ttgSplitName(link.Find("b").First())
	if !ttgNumericRe.MatchString(id) || title == "" {
		return v2.TorrentItem{}, false
	}
	item := v2.TorrentItem{
		ID:          id,
		URL:         d.detailURL(id),
		Title:       title,
		Subtitle:    subtitle,
		SizeBytes:   ttgParseSize(ttgCellText(cells, cols.size)),
		Snatched:    ttgParseInt(ttgCellText(cells, cols.snatched)),
		UploadedAt:  clock.unix(ttgParseTime(ttgCellText(cells, cols.added))),
		Category:    strings.TrimSpace(cells.First().Find("img[alt]").AttrOr("alt", "")),
		IMDbID:      v2.NormalizeIMDbID(row.Find("span.imdb_rate a[href*='imdb.com/title/']").First().AttrOr("href", "")),
		HasHR:       ttgHasHR(nameBox),
		DownloadURL: d.proxyDownloadURL(id),
		SourceSite:  d.siteID,
	}
	if peers := cells.Eq(cols.peers); peers.Length() > 0 {
		item.Seeders = ttgParseInt(ttgText(peers.Find("a[href*='toseeders']").First()))
		item.Leechers = ttgParseInt(ttgText(peers.Find("a[href*='todlers']").First()))
		if parts := strings.SplitN(ttgText(peers), "/", 2); len(parts) == 2 && item.Seeders == 0 && item.Leechers == 0 {
			item.Seeders, item.Leechers = ttgParseInt(parts[0]), ttgParseInt(parts[1])
		}
	}
	if nameBox.Find("span.excl").Length() > 0 {
		item.Tags = []string{"禁转"}
	}
	item.DiscountLevel = ttgDiscountOf(nameBox)
	if item.DiscountLevel != v2.DiscountNone {
		if msg, ok := nameBox.Find("span[data-freeleech-msg]").First().Attr("data-freeleech-msg"); ok {
			end, err := ttgParseFreeMsg(msg)
			switch {
			case err != nil:
				v2.NoteDiscountTimeUnparsable(&item, "data-freeleech-msg")
			case !clock.ok:
				v2.NoteDiscountTimeUnparsable(&item, "当前时间")
			default:
				item.DiscountEndTime = end.Add(-clock.shift)
			}
		}
	}
	return item, true
}

// ttgSplitName 把名称链接里的 <b> 拆成标题（<br> 前面）和副标题（<br> 后面，是一个 <span> 加上跟在后面的文字）。
func ttgSplitName(b *goquery.Selection) (title, subtitle string) {
	if b == nil || b.Length() == 0 {
		return "", ""
	}
	inner, err := b.Html()
	if err != nil {
		return ttgText(b), ""
	}
	parts := ttgBrRe.Split(inner, 2)
	title = ttgFragmentText(parts[0])
	if len(parts) == 2 {
		subtitle = ttgFragmentText(parts[1])
	}
	return title, subtitle
}

// ttgFragmentText 是一段 HTML 的文字（合并空白）。
func ttgFragmentText(fragment string) string {
	doc, err := goquery.NewDocumentFromReader(strings.NewReader("<div>" + fragment + "</div>"))
	if err != nil {
		return ""
	}
	return strings.Join(strings.Fields(doc.Find("div").First().Text()), " ")
}

// ttgDiscountOf 按 sel 里的优惠图标认优惠（见 ttgImgDiscount）；没有优惠图标时是没有优惠。
func ttgDiscountOf(sel *goquery.Selection) v2.DiscountLevel {
	level := v2.DiscountNone
	sel.Find("img").EachWithBreak(func(_ int, img *goquery.Selection) bool {
		level = ttgImgDiscount(img)
		return level == v2.DiscountNone
	})
	return level
}

// ttgImgDiscount 认一个优惠图标：ico_free.gif（alt="free"）免费、ico_half.gif（alt="50%"）下载算一半、
// ico_30.gif（alt="30%"）下载算 30%。站点的筛选里还有「200%上传」，它的图标没有采到，认不出时按没有优惠。
func ttgImgDiscount(img *goquery.Selection) v2.DiscountLevel {
	src := strings.ToLower(img.AttrOr("src", ""))
	alt := strings.ToLower(strings.TrimSpace(img.AttrOr("alt", "")))
	switch {
	case strings.HasSuffix(src, "/ico_free.gif") || alt == "free":
		return v2.DiscountFree
	case strings.HasSuffix(src, "/ico_half.gif") || alt == "50%":
		return v2.DiscountPercent50
	case strings.HasSuffix(src, "/ico_30.gif") || alt == "30%":
		return v2.DiscountPercent30
	}
	return v2.DiscountNone
}

// ttgHasHR 报告这里有没有 H&R 图标：<img title="Hit and Run" src="/pic/hit_run.gif">。
func ttgHasHR(sel *goquery.Selection) bool {
	return sel.Find("img[src*='hit_run'], img[title='Hit and Run']").Length() > 0
}

// ttgParseFreeMsg 读列表上免费的结束时间「Freeleech将持续到2026年12月12日21点23分」（北京时间，到分钟）。
func ttgParseFreeMsg(msg string) (time.Time, error) {
	m := ttgFreeMsgRe.FindStringSubmatch(msg)
	if m == nil {
		return time.Time{}, fmt.Errorf("认不出免费的结束时间: %q", msg)
	}
	n := make([]int, 5)
	for i := range n {
		v, err := strconv.Atoi(m[i+1])
		if err != nil {
			return time.Time{}, err
		}
		n[i] = v
	}
	return time.Date(n[0], time.Month(n[1]), n[2], n[3], n[4], 0, 0, v2.CSTLocation), nil
}

// ttgParseTime 取文字里第一个「2026-12-10 21:49:50」（北京时间）换成 Unix 秒；认不出时为 0。
func ttgParseTime(s string) int64 {
	s = strings.TrimSpace(s)
	m := ttgTimeRe.FindStringSubmatch(s)
	if m == nil {
		return 0
	}
	t, err := v2.ParseTimeInCST(ttgTimeLayout, m[1]+" "+m[2])
	if err != nil {
		return 0
	}
	return t.Unix()
}

// ttgClock 是一页上的时间与北京时间差多少：shift 是账号时区比北京时间快多少（页面上的时间减去它是北京时间）；
// ok 为假时算不出来（页头的「当前时间」和现在差的不是半小时的整数倍），这一页的时间不可信。
type ttgClock struct {
	shift time.Duration
	ok    bool
}

// unix 把按北京时间读出的 Unix 秒换算成真实的时间；0（没读出来）照旧是 0，算不出时差时按北京时间。
func (c ttgClock) unix(ts int64) int64 {
	if ts == 0 || !c.ok {
		return ts
	}
	return ts - int64(c.shift/time.Second)
}

// ttgPageClock 比较页头的「当前时间 : 16:55」和 now 的北京时间：差值取最近的半小时整数倍（时区都是整点或半点），
// 和它相差超过 5 分钟时算不出来。页头没有「当前时间」时按北京时间。
func ttgPageClock(doc *goquery.Document, now time.Time) ttgClock {
	if doc == nil {
		return ttgClock{ok: true}
	}
	m := ttgClockRe.FindStringSubmatch(ttgText(doc.Find("td.bottom")))
	if m == nil {
		return ttgClock{ok: true}
	}
	h, errH := strconv.Atoi(m[1])
	mi, errM := strconv.Atoi(m[2])
	if errH != nil || errM != nil || h > 23 || mi > 59 {
		return ttgClock{}
	}
	cst := now.In(v2.CSTLocation)
	page := time.Date(cst.Year(), cst.Month(), cst.Day(), h, mi, 0, 0, v2.CSTLocation)
	diff := page.Sub(time.Date(cst.Year(), cst.Month(), cst.Day(), cst.Hour(), cst.Minute(), 0, 0, v2.CSTLocation))
	for diff <= -12*time.Hour {
		diff += 24 * time.Hour
	}
	for diff > 14*time.Hour {
		diff -= 24 * time.Hour
	}
	const step = 30 * time.Minute
	shift := time.Duration(math.Round(float64(diff)/float64(step))) * step
	if off := diff - shift; off > 5*time.Minute || off < -5*time.Minute {
		return ttgClock{}
	}
	return ttgClock{shift: shift, ok: true}
}

// ttgText 是元素的文字（合并空白）。
func ttgText(sel *goquery.Selection) string {
	if sel == nil || sel.Length() == 0 {
		return ""
	}
	return strings.Join(strings.Fields(sel.Text()), " ")
}

// ttgCellText 是第 i 格的文字；<br> 换成空格（列表上「5.90<br>GB」「2026-12-10<br>21:49:50」）。
func ttgCellText(cells *goquery.Selection, i int) string {
	if i < 0 || i >= cells.Length() {
		return ""
	}
	inner, err := cells.Eq(i).Html()
	if err != nil {
		return ttgText(cells.Eq(i))
	}
	return ttgFragmentText(ttgBrRe.ReplaceAllString(inner, " "))
}

// ttgParseSize 取文字里第一个体积（「5.90 GB」「60,418,715.84 MB」「0.00 kB」），按 1024 进位换成字节：
// 站点就是这样算的（详情页「41.70 GB (44,773,061,281 字节)」）。认不出时为 0。
func ttgParseSize(s string) int64 {
	m := ttgSizeRe.FindStringSubmatch(s)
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

// ttgParseInt 取文字里第一个整数（可以带千分位逗号）；没有时为 0。
func ttgParseInt(s string) int {
	m := ttgIntRe.FindString(s)
	if m == "" {
		return 0
	}
	n, err := strconv.Atoi(strings.ReplaceAll(m, ",", ""))
	if err != nil {
		return 0
	}
	return n
}

// ttgParseFloat 取文字里第一个数（可以带千分位逗号）；没有时 ok 为假。
func ttgParseFloat(s string) (float64, bool) {
	m := ttgFloatRe.FindString(s)
	if m == "" {
		return 0, false
	}
	v, err := strconv.ParseFloat(strings.ReplaceAll(m, ",", ""), 64)
	return v, err == nil
}

func (d *ttgDriver) detailURL(id string) string { return d.baseURL + "/t/" + id + "/" }

// proxyDownloadURL 是搜索结果的下载地址：走 pt-tools 的代理，由服务端带着 Cookie 去下（见 Download）。
func (d *ttgDriver) proxyDownloadURL(id string) string {
	return fmt.Sprintf("/api/site/%s/torrent/%s/download", d.siteID, id)
}

func ttgPause(ctx context.Context) error {
	if ttgPageDelay <= 0 {
		return ctx.Err()
	}
	t := time.NewTimer(ttgPageDelay)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}

// ttgRows 是详情页（种子详情、用户详情）上「项名 → 值那一格」。
type ttgRows map[string]*goquery.Selection

// get 是这一项的值；页面上没有这一项时是空的选择，不是 nil。
func (r ttgRows) get(label string) *goquery.Selection {
	if s, ok := r[label]; ok && s != nil {
		return s
	}
	return &goquery.Selection{}
}

// ttgDetailRows 把一行一项的表收进 map：项名是 td.heading 或 td.rowhead 的文字（「文件数 [完整列表]」这类去掉方括号后面的），
// 值是它的下一格；同名的只取第一行。
func ttgDetailRows(doc *goquery.Document) ttgRows {
	rows := ttgRows{}
	if doc == nil {
		return rows
	}
	doc.Find("td.heading, td.rowhead").Each(func(_ int, td *goquery.Selection) {
		label := ttgText(td)
		if i := strings.Index(label, "["); i > 0 {
			label = strings.TrimSpace(label[:i])
		}
		if label == "" {
			return
		}
		if _, seen := rows[label]; seen {
			return
		}
		if value := td.Next(); value.Length() > 0 {
			rows[label] = value
		}
	})
	return rows
}

// GetUserInfo 依次取控制面板（页头有自己的用户编号、用户名、分享率、上传下载、做种与下载数、积分）、用户详情页（注册日期、
// 上次访问、等级、在做种的种子与 H&R 记录）与积分页（每小时的积分）。用户详情页上的「上次访问」是站点记的时间，
// 登录探测按它判断。积分页一时没取到时回取到的部分，时魔沿用上一次的。
func (d *ttgDriver) GetUserInfo(ctx context.Context) (v2.UserInfo, error) {
	panel, err := d.Execute(ctx, ttgRequest{Path: ttgPanelPath})
	if err != nil {
		return v2.UserInfo{}, fmt.Errorf("打开控制面板: %w", err)
	}
	header := ttgHeaderCell(panel.Document)
	userID, username := ttgHeaderUser(header)
	if userID == "" {
		return v2.UserInfo{}, ttgWithTitle(fmt.Errorf("%w: 页头没有找到自己的用户链接", v2.ErrParseError), panel.Document)
	}
	info := v2.UserInfo{Site: d.siteID, UserID: userID, Username: username}
	headerTransfer := ttgApplyHeader(&info, header)

	if err = ttgPause(ctx); err != nil {
		return v2.UserInfo{}, err
	}
	detail, err := d.Execute(ctx, ttgRequest{Path: ttgUserDetailPath, Params: url.Values{"id": {userID}}})
	if err != nil {
		return v2.UserInfo{}, fmt.Errorf("打开用户详情页: %w", err)
	}
	if err = ttgApplyUserDetail(&info, detail.Document, headerTransfer, ttgPageClock(detail.Document, d.now())); err != nil {
		return v2.UserInfo{}, err
	}

	partial := func(err error) (v2.UserInfo, error) {
		return info, &v2.PartialUserInfoError{Missing: []string{"bonusPerHour"}, Err: err}
	}
	if err = ttgPause(ctx); err != nil {
		return partial(err)
	}
	bonus, err := d.Execute(ctx, ttgRequest{Path: ttgBonusPath})
	if err != nil {
		err = fmt.Errorf("打开积分页: %w", err)
		if errors.Is(err, v2.ErrSessionExpired) || errors.Is(err, v2.ErrInvalidCredentials) {
			return v2.UserInfo{}, err
		}
		return partial(err)
	}
	perHour, ok := ttgBonusPerHour(bonus.Document)
	if !ok {
		return partial(ttgWithTitle(fmt.Errorf("%w: 积分页上没有认出每小时的积分", v2.ErrParseError), bonus.Document))
	}
	info.BonusPerHour = perHour
	return info, nil
}

// ttgHeaderCell 是页头写着「欢迎回来」的那一格：<td class="bottom"> 里有自己的用户链接与各项统计。
func ttgHeaderCell(doc *goquery.Document) *goquery.Selection {
	if doc == nil {
		return &goquery.Selection{}
	}
	return doc.Find("td.bottom").FilterFunction(func(_ int, td *goquery.Selection) bool {
		return td.Find("a[href*='userdetails.php?id=']").Length() > 0
	}).First()
}

// ttgHeaderUser 读页头自己的用户链接：欢迎回来，<b><a href="/userdetails.php?id={id}">用户名</a></b>。
func ttgHeaderUser(header *goquery.Selection) (id, name string) {
	a := header.Find("a[href*='userdetails.php?id=']").First()
	u, err := url.Parse(a.AttrOr("href", ""))
	if err != nil {
		return "", ""
	}
	id = strings.TrimSpace(u.Query().Get("id"))
	if !ttgNumericRe.MatchString(id) {
		return "", ""
	}
	return id, ttgText(a)
}

// ttgApplyHeader 读页头的统计：分享率（没下载过时写 Inf.）、上传量与下载量（<a title="60,418,715.84 MB">57.620 TB</a>，
// 按 title 里更精确的值）、做种中与下载中的数目（arrowup.gif、arrowdown.gif 后面的数）、积分（链到 mybonus.php）。
// 页头上认出了上传量与下载量两项时返回 true（没下载过时下载量是 0.00 kB，也算认出了）。
func ttgApplyHeader(info *v2.UserInfo, header *goquery.Selection) bool {
	var hasUp, hasDown bool
	header.Find("font").Each(func(_ int, f *goquery.Selection) {
		label := ttgText(f)
		value := f.Next().Find("a").First()
		size := ttgParseSize(value.AttrOr("title", ""))
		if size == 0 {
			size = ttgParseSize(ttgText(value))
		}
		if value.Length() == 0 {
			return
		}
		switch {
		case strings.HasPrefix(label, "上传量"):
			info.Uploaded, hasUp = size, true
		case strings.HasPrefix(label, "下载量"):
			info.Downloaded, hasDown = size, true
		}
	})
	if img := header.Find("img[src*='arrowup']").First(); img.Length() > 0 {
		n := ttgParseInt(ttgText(img.Next()))
		info.Seeding, info.SeederCount = n, n
	}
	if img := header.Find("img[src*='arrowdown']").First(); img.Length() > 0 {
		n := ttgParseInt(ttgText(img.Next()))
		info.Leeching, info.LeecherCount = n, n
	}
	if v, ok := ttgParseFloat(ttgText(header.Find("a[href*='mybonus.php']").First())); ok {
		info.Bonus = v
	}
	ratio := ""
	if m := ttgRatioRe.FindStringSubmatch(ttgText(header)); m != nil {
		ratio = m[1]
	}
	info.Ratio = ttgRatio(ratio, info.Uploaded, info.Downloaded)
	return hasUp && hasDown
}

// ttgRatio 读分享率：页面写的数优先；写的是 Inf.（没下载过）或者没写时按上传、下载算，没下载过有上传记成无穷。
func ttgRatio(text string, uploaded, downloaded int64) float64 {
	if v, ok := ttgParseFloat(text); ok {
		return v
	}
	switch {
	case downloaded > 0:
		return float64(uploaded) / float64(downloaded)
	case uploaded > 0:
		return v2.InfiniteRatio
	}
	return 0
}

// ttgApplyUserDetail 读用户详情页：注册日期、上次访问（按 clock 换算成真实时间）、等级、积分；「当前上传」（div#ka2）的每一行是一个
// 在做种的种子，第四列是体积；「HR记录」（div#ka5）的每一行是一个 H&R 考核中的种子，记作未达标的 H&R 数
// （样本里是空表，考核通过的种子还在不在表里没有核实）。页头上没认出上传下载（headerTransfer 为假）时用这一页的。
func ttgApplyUserDetail(info *v2.UserInfo, doc *goquery.Document, headerTransfer bool, clock ttgClock) error {
	rows := ttgDetailRows(doc)
	_, hasJoin := rows["注册日期"]
	_, hasAccess := rows["上次访问"]
	if !hasJoin && !hasAccess {
		return ttgWithTitle(fmt.Errorf("%w: 用户详情页上没有认出用户资料（站点界面要用中文）", v2.ErrParseError), doc)
	}
	info.JoinDate = clock.unix(ttgParseTime(ttgText(rows.get("注册日期"))))
	info.LastAccess = clock.unix(ttgParseTime(ttgText(rows.get("上次访问"))))
	if level := ttgText(rows.get("等级")); level != "" {
		info.LevelName, info.Rank = level, level
	}
	if v, ok := ttgParseFloat(ttgText(rows.get("积分"))); ok {
		info.Bonus = v
	}
	if !headerTransfer {
		info.Uploaded = ttgParseSize(ttgText(rows.get("上传量")))
		info.Downloaded = ttgParseSize(ttgText(rows.get("下载量")))
		info.Ratio = ttgRatio("", info.Uploaded, info.Downloaded)
	}
	if seeding := doc.Find("div#ka2 table").First(); seeding.Length() > 0 {
		var count int
		var total int64
		sizeCol := ttgListColumn(seeding, "尺寸", 3)
		seeding.Find("tr").Each(func(_ int, tr *goquery.Selection) {
			cells := tr.ChildrenFiltered("td")
			if cells.First().HasClass("colhead") || cells.Length() <= sizeCol {
				return
			}
			count++
			total += ttgParseSize(ttgCellText(cells, sizeCol))
		})
		info.Seeding, info.SeederCount, info.SeederSize = count, count, total
	}
	if hr := doc.Find("div#ka5 table").First(); hr.Length() > 0 {
		count := 0
		hr.Find("tr").Each(func(_ int, tr *goquery.Selection) {
			cells := tr.ChildrenFiltered("td")
			if cells.Length() > 0 && !cells.First().HasClass("colhead") {
				count++
			}
		})
		info.HnRUnsatisfied = count
	}
	return nil
}

// ttgListColumn 是列表表头里叫 label 的那一列；认不出时用 fallback。
func ttgListColumn(table *goquery.Selection, label string, fallback int) int {
	col := fallback
	table.Find("tr").First().ChildrenFiltered("td").EachWithBreak(func(i int, td *goquery.Selection) bool {
		if ttgText(td) == label {
			col = i
			return false
		}
		return true
	})
	return col
}

// ttgBonusPerHour 读积分页「总计」一行的分数（每小时得到的积分）。
func ttgBonusPerHour(doc *goquery.Document) (float64, bool) {
	cell := ttgDetailRows(doc).get("总计")
	return ttgParseFloat(ttgText(cell))
}

// ttgTorrentID 检查种子编号：TTG 的是数字。
func ttgTorrentID(torrentID string) (string, error) {
	id := strings.TrimSpace(torrentID)
	if !ttgNumericRe.MatchString(id) {
		return "", fmt.Errorf("%w: %q", v2.ErrInvalidTorrentID, torrentID)
	}
	return id, nil
}

// ttgTorrentIDFromLink 从链接里取种子编号：种子页 /t/{id}/、下载地址 /dl/{id}/…（不认打包下载），以及 details.php?id=
// （列表与推送前重新验证资格时用）。可以是相对地址。认不出时为空串。
func ttgTorrentIDFromLink(link string) string {
	link = strings.TrimSpace(link)
	if link == "" {
		return ""
	}
	u, err := url.Parse(link)
	if err != nil {
		return ""
	}
	path := u.EscapedPath()
	if m := ttgPageRe.FindStringSubmatch(path); m != nil {
		return m[1]
	}
	if m := ttgDownloadRe.FindStringSubmatch(path); m != nil {
		return m[1]
	}
	if path == "details.php" || strings.HasSuffix(path, "/details.php") {
		if id := strings.TrimSpace(u.Query().Get("id")); ttgNumericRe.MatchString(id) {
			return id
		}
	}
	return ""
}

// PrepareDownload 是按编号下载的第一步：打开种子详情页（/t/{id}/），下载链接在详情页上（见 ParseDownloadContext）。
func (d *ttgDriver) PrepareDownload(torrentID string) (ttgRequest, error) {
	id, err := ttgTorrentID(torrentID)
	if err != nil {
		return ttgRequest{}, err
	}
	return ttgRequest{Path: "/t/" + id + "/", Detail: true}, nil
}

func (d *ttgDriver) ParseDownload(res ttgResponse) ([]byte, error) {
	return d.ParseDownloadContext(context.Background(), res)
}

// ParseDownloadContext 取详情页「下载种子文件」一行的链接（<a class="index" href="/dl/{id}/{数字}">，不是打包下载
// /dl/{id}/zip/…，也不是「种子链接」一行带 passkey 的地址），带着 Cookie 下载。下回来的不是种子文件时报错：
// 登录页报 ErrSessionExpired，别的页面见 v2.CheckTorrentFile。
func (d *ttgDriver) ParseDownloadContext(ctx context.Context, res ttgResponse) ([]byte, error) {
	if res.Document == nil {
		return nil, v2.ErrParseError
	}
	href := ""
	res.Document.Find("a.index[href*='/dl/']").EachWithBreak(func(_ int, a *goquery.Selection) bool {
		h := strings.TrimSpace(a.AttrOr("href", ""))
		if ttgTorrentIDFromLink(h) != "" {
			href = h
			return false
		}
		return true
	})
	if href == "" {
		return nil, ttgWithTitle(errTTGNoDownloadLink, res.Document)
	}
	target, err := d.siteURL(href)
	if err != nil {
		return nil, err
	}
	resp, err := d.httpClient.DoRequest(ctx, http.MethodGet, target, nil, d.headers("application/x-bittorrent,*/*"))
	if err != nil {
		return nil, fmt.Errorf("下载种子文件: %w", ttgRedactFetchErr(err))
	}
	if err := ttgStatusErr(resp, true); err != nil {
		return nil, fmt.Errorf("下载种子文件: %w", err)
	}
	// 种子文件是 bencode 的字典（以 d 开头），里面的文件名什么字都可能有；不是种子文件时才看是不是登录页
	if (len(resp.Body) == 0 || resp.Body[0] != 'd') && ttgIsLoginBody(resp.Body) {
		return nil, fmt.Errorf("%w: 站点回了登录页: %w", v2.ErrNotTorrentFile, v2.ErrSessionExpired)
	}
	if err := v2.CheckTorrentFile(resp.Body); err != nil {
		return nil, err
	}
	return resp.Body, nil
}

// Download 按种子编号下载（搜索结果、RSS、辅种这些入口都只给编号）：先打开详情页取下载链接，再下载种子文件。
// BaseSite 下载时交给它，一时的错误（网络、5xx）由 BaseSite 按退避重试整个过程。
func (d *ttgDriver) Download(ctx context.Context, torrentID string) ([]byte, error) {
	req, err := d.PrepareDownload(torrentID)
	if err != nil {
		return nil, err
	}
	res, err := d.Execute(ctx, req)
	if err != nil {
		return nil, fmt.Errorf("打开种子详情页: %w", err)
	}
	if err = ttgPause(ctx); err != nil {
		return nil, err
	}
	return d.ParseDownloadContext(ctx, res)
}

// ttgRedactFetchErr 去掉请求错误里的地址（net/http 的错误会写出完整的请求地址），只留操作与原因；网络错误、取消与超时
// 照样认得出（BaseSite 据此重试或停下）。
func ttgRedactFetchErr(err error) error {
	var uerr *url.Error
	if errors.As(err, &uerr) {
		if errors.Is(err, v2.ErrNetworkError) {
			return fmt.Errorf("%w: %s: %w", v2.ErrNetworkError, uerr.Op, uerr.Err)
		}
		return fmt.Errorf("%s: %w", uerr.Op, uerr.Err)
	}
	for _, keep := range []error{context.Canceled, context.DeadlineExceeded, v2.ErrNetworkError} {
		if errors.Is(err, keep) {
			return fmt.Errorf("请求下载链接失败: %w", keep)
		}
	}
	return errors.New("请求下载链接失败")
}

// siteURL 把详情页里的链接补成站点上的完整地址。不在站点域名上的链接不去请求（请求要带 Cookie）。
func (d *ttgDriver) siteURL(href string) (string, error) {
	base, err := url.Parse(d.baseURL + "/")
	if err != nil {
		return "", fmt.Errorf("站点地址不对: %w", err)
	}
	ref, err := url.Parse(href)
	if err != nil {
		return "", errors.New("下载链接的格式不对")
	}
	u := base.ResolveReference(ref)
	if !strings.EqualFold(u.Hostname(), base.Hostname()) {
		return "", fmt.Errorf("下载链接不在站点的域名上（%s），不带 Cookie 去请求", u.Hostname())
	}
	return u.String(), nil
}

// GetTorrentDetail 读一个种子的详情页（RSS 取详情、推送前核对免费）：标题、体积、做种与下载人数、完成数、添加时间、
// 优惠与结束时间、分类、H&R、IMDb 编号。种子不在了报 ErrTorrentNotFound。
func (d *ttgDriver) GetTorrentDetail(ctx context.Context, guid, link, _ string) (*v2.TorrentItem, error) {
	id := ttgTorrentIDFromLink(link)
	if id == "" {
		id = ttgTorrentIDFromLink(guid)
	}
	if id == "" && ttgNumericRe.MatchString(strings.TrimSpace(guid)) {
		id = strings.TrimSpace(guid)
	}
	if id == "" {
		// 错误里不带链接：RSS 链接可能带着 passkey
		return nil, fmt.Errorf("%w: %w: 认不出种子编号", v2.ErrTorrentDetailUnavailable, v2.ErrInvalidTorrentID)
	}
	res, err := d.Execute(ctx, ttgRequest{Path: "/t/" + id + "/", Detail: true})
	if err != nil {
		if errors.Is(err, v2.ErrTorrentNotFound) {
			return nil, fmt.Errorf("TTG 详情返回 HTTP 404: %w: %w", v2.ErrTorrentDetailUnavailable, v2.ErrTorrentNotFound)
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

// parseDetail 读种子详情页：h1 是名称（「标题 [副标题] …」，原样作为标题）；一行一项的表里有「尺寸」（括号里是字节数）、
// 「类型」、「IMDb」、「做种活动」（第一个时间是添加时间，与列表的「添加于」相同）、「下载/查看数」（完成下载的次数）、
// 「活跃用户」（做种者、下载者）。优惠写在「简述」末尾站点加的一句里：优惠图标后面「…到期时间为2026-12-11 22:08」。
func (d *ttgDriver) parseDetail(doc *goquery.Document, id string) (*v2.TorrentItem, error) {
	if doc == nil {
		return nil, v2.ErrParseError
	}
	rows := ttgDetailRows(doc)
	title := ttgText(doc.Find("h1").First())
	sizeCell, ok := rows["尺寸"]
	if !ok || title == "" {
		return nil, ttgWithTitle(fmt.Errorf("%w: 页面上没有种子详情", v2.ErrParseError), doc)
	}
	item := &v2.TorrentItem{
		ID:            id,
		URL:           d.detailURL(id),
		Title:         title,
		Category:      ttgText(rows.get("类型")),
		DiscountLevel: v2.DiscountNone,
		DownloadURL:   d.proxyDownloadURL(id),
		SourceSite:    d.siteID,
		IMDbID:        v2.NormalizeIMDbID(rows.get("IMDb").Find("a[href*='imdb.com/title/']").First().AttrOr("href", "")),
		HasHR:         ttgHasHR(doc.Selection),
	}
	sizeText := ttgText(sizeCell)
	if m := ttgBytesRe.FindStringSubmatch(sizeText); m != nil {
		if n, err := strconv.ParseInt(strings.ReplaceAll(m[1], ",", ""), 10, 64); err == nil {
			item.SizeBytes = n
		}
	}
	if item.SizeBytes == 0 {
		item.SizeBytes = ttgParseSize(sizeText)
	}
	clock := ttgPageClock(doc, d.now())
	item.UploadedAt = clock.unix(ttgParseTime(ttgText(rows.get("做种活动"))))
	if m := ttgPeersRe.FindStringSubmatch(ttgText(rows.get("活跃用户"))); m != nil {
		item.Seeders, item.Leechers = ttgParseInt(m[1]), ttgParseInt(m[2])
	}
	if m := ttgSnatchedRe.FindStringSubmatch(ttgText(rows.get("下载/查看数"))); m != nil {
		item.Snatched = ttgParseInt(m[1])
	}
	ttgApplyDetailPromotion(item, rows.get("简述"), clock)
	return item, nil
}

// ttgApplyDetailPromotion 读简述末尾站点加的优惠说明：<img src="/pic/ico_free.gif"> <font color="red">本种子限时不计流量
// （Freeleech）下载！…到期时间为2026-12-11 22:08</font>。优惠按简述里最后一个优惠图标认（站点的说明加在末尾，见
// ttgImgDiscount），结束时间取紧跟在图标后面那句里的「到期时间为…」，到分钟，按 clock 换算。有图标、那句没写到期时间时
// 是这种优惠、结束时间未知；没有优惠图标、只有「不计流量」的说明时按免费认。都没有时按没有优惠。样本里只有免费的写法，
// 下载算一半、30% 的说明没有采到。
func ttgApplyDetailPromotion(item *v2.TorrentItem, desc *goquery.Selection, clock ttgClock) {
	level, text := v2.DiscountNone, ""
	icons := desc.Find("img[src*='/pic/ico_']")
	for i := icons.Length() - 1; i >= 0; i-- {
		icon := icons.Eq(i)
		if lv := ttgImgDiscount(icon); lv != v2.DiscountNone {
			level = lv
			if next := icon.Next(); next.Is("font") {
				text = ttgText(next)
			}
			break
		}
	}
	if level == v2.DiscountNone {
		desc.Find("font").EachWithBreak(func(_ int, f *goquery.Selection) bool {
			if t := ttgText(f); strings.Contains(t, "不计流量") {
				level, text = v2.DiscountFree, t
				return false
			}
			return true
		})
	}
	if level == v2.DiscountNone {
		return
	}
	item.DiscountLevel = level
	m := ttgPromoEndRe.FindStringSubmatch(text)
	if m == nil {
		return
	}
	value := strings.Join(strings.Fields(m[1]), " ")
	layout := "2006-01-02 15:04"
	if strings.Count(value, ":") == 2 {
		layout = ttgTimeLayout
	}
	end, err := v2.ParseTimeInCST(layout, value)
	switch {
	case err != nil:
		v2.NoteDiscountTimeUnparsable(item, "到期时间")
	case !clock.ok:
		v2.NoteDiscountTimeUnparsable(item, "当前时间")
	default:
		item.DiscountEndTime = end.Add(-clock.shift)
	}
}

// Attend 签到一次：打开控制面板，页头还是「签到」链接时取页面脚本里的 signed_timestamp、signed_token，POST /signed.php，
// 再打开一次控制面板确认页头不再是「签到」链接。站点对签到的回复（页面上用 alert 显示的那段文字）没有采到样本，
// 结果按页头的状态判断，回复原样写进提示。页头本来就不是「签到」链接时是今天已经签过。
func (d *ttgDriver) Attend(ctx context.Context) (v2.AttendResult, error) {
	panel, err := d.Execute(ctx, ttgRequest{Path: ttgPanelPath})
	if err != nil {
		return v2.AttendResult{}, fmt.Errorf("打开控制面板: %w", err)
	}
	signed, state, err := ttgSignState(panel.Document)
	if err != nil {
		return v2.AttendResult{}, err
	}
	if signed {
		return v2.AttendResult{Status: v2.AttendAlready, Message: ttgShort(state, "今天已经签到过")}, nil
	}
	m := ttgSignedRe.FindSubmatch(panel.Body)
	if m == nil {
		return v2.AttendResult{}, ttgWithTitle(fmt.Errorf("%w: 页面脚本里没有签到参数", v2.ErrAttendanceUnrecognized), panel.Document)
	}
	if err = ttgPause(ctx); err != nil {
		return v2.AttendResult{}, err
	}
	form := url.Values{"signed_timestamp": {string(m[1])}, "signed_token": {string(m[2])}}
	headers := d.headers("*/*")
	headers["Content-Type"] = "application/x-www-form-urlencoded; charset=UTF-8"
	headers["X-Requested-With"] = "XMLHttpRequest"
	headers["Referer"] = d.baseURL + ttgPanelPath
	resp, err := d.httpClient.DoRequest(ctx, http.MethodPost, d.baseURL+ttgSignedPath, strings.NewReader(form.Encode()), headers)
	if err != nil {
		return v2.AttendResult{}, fmt.Errorf("签到请求: %w", err)
	}
	switch {
	case resp.StatusCode == http.StatusNotFound || resp.StatusCode == http.StatusGone:
		return v2.AttendResult{}, fmt.Errorf("HTTP %d: %w", resp.StatusCode, v2.ErrAttendancePageNotFound)
	case ttgIsLoginBody(resp.Body):
		return v2.AttendResult{}, fmt.Errorf("签到时站点回了登录页: %w", v2.ErrSessionExpired)
	}
	if err = ttgStatusErr(resp, false); err != nil {
		return v2.AttendResult{}, fmt.Errorf("签到请求: %w", err)
	}
	reply := ttgReplyText(resp.Body)

	if err = ttgPause(ctx); err != nil {
		return v2.AttendResult{}, err
	}
	after, err := d.Execute(ctx, ttgRequest{Path: ttgPanelPath})
	if err != nil {
		return v2.AttendResult{}, fmt.Errorf("签到以后打开控制面板: %w", err)
	}
	signed, _, err = ttgSignState(after.Document)
	if err != nil {
		return v2.AttendResult{}, err
	}
	if !signed {
		return v2.AttendResult{}, fmt.Errorf("%w: 签到以后页头仍是「签到」链接，站点回复「%s」", v2.ErrAttendanceUnrecognized, ttgShort(reply, "（空）"))
	}
	if strings.Contains(reply, "已经签到") || strings.Contains(reply, "已签到过") {
		return v2.AttendResult{Status: v2.AttendAlready, Message: ttgShort(reply, "今天已经签到过")}, nil
	}
	return v2.AttendResult{Status: v2.AttendSigned, Message: ttgShort(reply, "签到成功")}, nil
}

// ttgSignState 读页头签到那一格（span#sp_signed）：里面是 <a data-signed="1">签到</a> 时还没签；写着「已签到」这类字样
// （「已签」「签到已得」「已经签到」）时签过了，state 是那一格的文字。别的内容（空着、别的提示）与页头没有这一格时报
// ErrAttendanceUnrecognized，不当成签过了。签过以后的页头没有采到样本，「已签到」是页面脚本签到成功后写进去的字样。
func ttgSignState(doc *goquery.Document) (signed bool, state string, err error) {
	if doc == nil {
		return false, "", v2.ErrParseError
	}
	box := doc.Find("span#sp_signed").First()
	if box.Length() == 0 {
		return false, "", ttgWithTitle(fmt.Errorf("%w: 页头没有签到那一格", v2.ErrAttendanceUnrecognized), doc)
	}
	state = ttgText(box)
	if box.Find("a[data-signed]").Length() > 0 {
		return false, state, nil
	}
	for _, mark := range []string{"已签", "签到已得", "已经签到"} {
		if strings.Contains(state, mark) {
			return true, state, nil
		}
	}
	return false, state, fmt.Errorf("%w: 页头签到那一格是「%s」，看不出签没签", v2.ErrAttendanceUnrecognized, ttgShort(state, "（空）"))
}

// ttgReplyText 是签到回复的文字（去掉标签、合并空白）。
func ttgReplyText(body []byte) string {
	text := string(body)
	if doc, err := goquery.NewDocumentFromReader(bytes.NewReader(body)); err == nil {
		text = doc.Text()
	}
	return strings.Join(strings.Fields(text), " ")
}

// ttgShort 是一句提示：太长时截到 60 个字，空的时候用 fallback。
func ttgShort(s, fallback string) string {
	r := []rune(strings.TrimSpace(s))
	if len(r) == 0 {
		return fallback
	}
	if len(r) > 60 {
		r = append(r[:60], '…')
	}
	return string(r)
}
