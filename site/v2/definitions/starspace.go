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

// Star-space（star-space.net，页面上的站名是「影」）是站点自己写的程序 FireFly：每一页的页脚都是「Powered by FireFly.」，
// 帮助页写着保种上传「由于旧 Nexusphp 架构无法区分是否保种上传，因此该值从新架构上线之日开始计算」，站点从 NexusPHP
// 换成了自己的程序，地址、页面结构都和 NexusPHP 不同。没有给第三方用的 API，用登录后的 Cookie（ffid、ff1、ff2 与
// PHPSESSID）读网页。页面结构按 2026-11-30 登录后经浏览器取到的中文界面整理：
//
//   - /p_torrent/video_list_t.php：视频区「种子」模式的列表与搜索。search 是关键词（输入框最多 32 个字），area=name
//     搜标题与副标题，tag_free=2 只看免费，cat 是分类（mo 电影、tv 剧集、an 动画、do 纪录片、mv MV、sp 体育、ot 综艺），
//     page 是页码（从 1 起）。结果在 table#table_tm；没有结果时没有这张表，写着「没有符合条件的种子」
//   - /p_torrent/video_detail.php?tid=、/p_music/music_detail.php?tid=：视频区、音乐区的种子详情。两个区的编号不重叠，
//     拿视频详情页打开音乐区的编号，站点回一页「提示信息：种子不存在」
//   - /p_torrent/download.php?tid=&passkey=：下载链接（两个区共用），只在列表与详情页上，带着账号的 passkey
//   - /p_bonus/bonus_hour.php：页头有自己的用户链接与上传、下载、做种数，正文有合计时魔与按区分开的做种统计
//   - /p_user/user_detail.php?uid=：用户详情，有等级（class{N} 图片）、加入日期、最近访问、魔力、保种积分与传输表
//   - Cookie 失效时跳到 /p_login/login.php?error=cookie（登录表单提交到 login_act.php，要填图片验证码）
//
// 页面上的时间是北京时间（UTC+8）：用户详情的「最近访问」「统计更新于」与取页面时的北京时间对得上；「最近访问」
// 跟着「统计更新于」每小时刷新一次，是这一小时里最后一次打开网页的时间。列表上的发布时间与免费剩余时间都是相对时间
// （「4天10时」「免费剩余1日23时」），只写最大的两级。
var StarSpaceDefinition = &v2.SiteDefinition{
	ID:             "starspace",
	Name:           "Star-space",
	Aka:            []string{"StarSpace", "影"},
	Description:    "影视与音乐 PT 站点，站点自己写的程序 FireFly，用 Cookie 访问",
	Schema:         v2.SchemaFireFly,
	AuthMethod:     v2.AuthMethodCookie,
	URLs:           []string{ssDefaultBaseURL},
	TimezoneOffset: "+0800",
	RateLimit:      0.5,
	RateBurst:      2,
	// 导航与首页都没有签到入口；帮助页的「名词解释」写明魔力只能靠保种获得或他人赠送，积分（保种积分）只能靠保种
	Attendance: &v2.AttendanceConfig{Unsupported: "Star-space 没有每日签到：魔力只能靠保种获得或他人赠送"},
	// 规则页（/page/rules.php）与帮助页（/page/help.php）都没有 H&R 条款，列表与详情页上也没有 H&R 标记：不按 H&R 处理
	LevelRequirements: starSpaceLevelRequirements,
	CreateDriver:      createStarSpaceSite,
}

// starSpaceLevelRequirements 按帮助页的「用户贡献等级」：等级只看贡献分数（系统每小时自动调整），分数由出种上传、保种上传、
// 保种积分与发种四项在全站的占比算出，pt-tools 的等级要求表达不了，这里只写名称与说明。长期不登录的禁用按规则页「账号规则」
// 第 2 条：贡献分数低于 10、30、60 的账号分别在连续 120、240、360 天没登录站点后被禁用，60 分以上（Crazy User 起）不会因此
// 被禁用。音乐区与发种的门槛来自首页公告（2025-05-08、2026-09-10）。
var starSpaceLevelRequirements = []v2.SiteLevelRequirement{
	{ID: 1, Name: "User", NameAka: []string{"新手"}, Privilege: "贡献分数低于 10；连续 120 天没登录站点会被禁用"},
	{
		ID: 2, Name: "Power User", NameAka: []string{"入门"},
		Privilege: "贡献分数 10 到 30（不含 30）；可以访问音乐区，（暂时下调）可以购买限时邀请；连续 240 天没登录站点会被禁用",
	},
	{ID: 3, Name: "Elite User", NameAka: []string{"发烧"}, Privilege: "贡献分数 30 到 60（不含 60）；可以发种；连续 360 天没登录站点会被禁用"},
	{ID: 4, Name: "Crazy User", NameAka: []string{"着迷"}, Privilege: "贡献分数 60 到 100（不含 100）；从这一级起不会因为长期不登录被禁用"},
	{ID: 5, Name: "Insane User", NameAka: []string{"狂热"}, Privilege: "贡献分数 100 到 300（不含 300）"},
	{ID: 6, Name: "Veteran User", NameAka: []string{"资深"}, Privilege: "贡献分数 300 到 600（不含 600）"},
	{ID: 7, Name: "Extreme User", NameAka: []string{"大师"}, Privilege: "贡献分数 600 到 1000（不含 1000）"},
	{ID: 8, Name: "Ultimate User", NameAka: []string{"宗师"}, Privilege: "贡献分数 1000 到 3000（不含 3000）"},
	{ID: 9, Name: "Master User", NameAka: []string{"满级"}, Privilege: "贡献分数 3000 到 6000（不含 6000）"},
	{ID: 10, Name: "Star User", NameAka: []string{"星级"}, Privilege: "贡献分数 6000 到 10000（不含 10000）"},
	{ID: 11, Name: "God User", NameAka: []string{"神级"}, Privilege: "贡献分数一万或以上"},
}

func init() {
	v2.RegisterSiteDefinition(StarSpaceDefinition)
}

func createStarSpaceSite(config v2.SiteConfig, logger *zap.Logger) (v2.Site, error) {
	var opts v2.FireFlyOptions
	if len(config.Options) > 0 {
		if err := json.Unmarshal(config.Options, &opts); err != nil {
			return nil, fmt.Errorf("parse Star-space options: %w", err)
		}
	}
	if strings.TrimSpace(opts.Cookie) == "" {
		return nil, errors.New("Star-space 站点需要配置 Cookie（登录 star-space.net 以后浏览器里的整串 Cookie，含 ffid、ff1、ff2）")
	}

	siteID := config.ID
	if siteID == "" {
		siteID = ssDefaultSiteID
	}
	baseURL := config.BaseURL
	if baseURL == "" {
		baseURL = ssDefaultBaseURL
		if def := v2.GetDefinitionRegistry().GetOrDefault(siteID); def != nil && len(def.URLs) > 0 {
			baseURL = def.URLs[0]
		}
	}
	if logger == nil {
		logger = zap.NewNop()
	}

	driver := newSSDriver(ssDriverConfig{BaseURL: baseURL, Cookie: opts.Cookie, SiteID: siteID})
	return v2.NewBaseSite(driver, v2.BaseSiteConfig{
		ID:        config.ID,
		Name:      config.Name,
		Kind:      v2.SiteFireFly,
		RateLimit: config.RateLimit,
		RateBurst: config.RateBurst,
		Logger:    logger.With(zap.String("site", config.ID)),
	}), nil
}

const (
	// ssDefaultSiteID、ssDefaultBaseURL 是站点定义里的 ID 与地址：工厂与驱动没拿到时用它们
	ssDefaultSiteID  = "starspace"
	ssDefaultBaseURL = "https://star-space.net/"
	// ssUserAgent 是请求网页用的浏览器 User-Agent（与 NexusPHP 驱动的默认值一样）
	ssUserAgent  = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/120.0.0.0 Safari/537.36"
	ssAcceptHTML = "text/html,application/xhtml+xml,application/xml;q=0.9,*/*;q=0.8"
	// ssTimeLayout 是用户详情页上日期的写法（北京时间）
	ssTimeLayout = "2006-01-02 15:04:05"

	ssVideoListPath   = "/p_torrent/video_list_t.php"
	ssVideoDetailPath = "/p_torrent/video_detail.php"
	ssMusicDetailPath = "/p_music/music_detail.php"
	ssBonusPath       = "/p_bonus/bonus_hour.php"
	ssUserDetailPath  = "/p_user/user_detail.php"

	// ssKeywordMaxRunes 是搜索框的 maxlength：浏览器最多交 32 个字，这里照样截断
	ssKeywordMaxRunes = 32
	// ssFreeOnlyValue 是列表上「免费」勾选框的值（tag_free=2，不是 1）
	ssFreeOnlyValue = "2"
	// ssNotFoundText 是种子不在这个区（或已删除）时「提示信息」页上的话
	ssNotFoundText = "种子不存在"
	// ssNoResultText 是列表上没有种子时的话
	ssNoResultText = "没有符合条件的种子"
	// ssMaxFreeLeft 是免费剩余时间的上限（年按 365 天）：超过它的剩余时间不可信（多半是写法变了），按结束时间未知处理
	ssMaxFreeLeft = 5 * 365 * 24 * time.Hour
)

// starSpacePageDelay 是一次操作要取几页时两页之间隔多久（用户信息两页；按编号取详情、下载时视频区、音乐区与种子文件）；
// 测试里调成 0。
var starSpacePageDelay = time.Second

var (
	ssLocation  = time.FixedZone("UTC+8", 8*3600)
	ssNumericRe = regexp.MustCompile(`^\d+$`)
	// ssSizeRe 认「37.31 G」「994.68 M」「0.00 K」这类体积（站点只写 K、M、G、T 一个字母），也认带 B 的写法
	ssSizeRe  = regexp.MustCompile(`(?i)(\d[\d,]*(?:\.\d+)?)\s*(?:([KMGTP])(?:i?B)?|B)\b`)
	ssIntRe   = regexp.MustCompile(`\d[\d,]*`)
	ssFloatRe = regexp.MustCompile(`\d[\d,]*(?:\.\d+)?`)
	// ssSpanRe 认相对时间里的每一级：「3年6月」「4天10时」「免费剩余1日23时」「7时16分」「1月1日」
	ssSpanRe = regexp.MustCompile(`(\d+)\s*(年|月|天|日|小时|时|分钟|分|秒)`)
	// ssFreeLeftRe 认免费标记的完整写法「(免费剩余1日23时)」：括号（半角、全角）可有可无，「免费剩余」后面只能是时长
	ssFreeLeftRe = regexp.MustCompile(`^[(（]?\s*免费剩余\s*((?:\d+\s*(?:年|月|天|日|小时|时|分钟|分|秒)\s*)+)[)）]?$`)
	// ssAttrSizeRe 取详情页「属性」一行里「体积」后面的值
	ssAttrSizeRe = regexp.MustCompile(`体积\s*(\d[\d,]*(?:\.\d+)?\s*[KMGTP])`)
	// ssCategories 是列表 cat 参数认的分类
	ssCategories = map[string]bool{"mo": true, "tv": true, "an": true, "do": true, "mv": true, "sp": true, "ot": true}
	// ssLevelNames 是用户等级图片 class{N} 对应的等级名（帮助页的「用户贡献等级」）
	ssLevelNames = map[int]string{
		1: "User", 2: "Power User", 3: "Elite User", 4: "Crazy User", 5: "Insane User", 6: "Veteran User",
		7: "Extreme User", 8: "Ultimate User", 9: "Master User", 10: "Star User", 11: "God User",
	}
	ssClassRe = regexp.MustCompile(`(?i)class(\d+)`)

	errSSNoDownloadLink = errors.New("详情页上没有这个种子的下载链接")
)

// ssSection 是种子所在的区：视频区与音乐区的详情页不同，下载链接共用。
type ssSection int

const (
	ssVideo ssSection = iota
	ssMusic
)

func (s ssSection) detailPath() string {
	if s == ssMusic {
		return ssMusicDetailPath
	}
	return ssVideoDetailPath
}

// ssRequest 是一次网页请求：Path 以 / 开头，Params 是查询参数。
type ssRequest struct {
	Path   string
	Params url.Values
	// Detail 为真时按种子详情页处理：HTTP 404 报 ErrTorrentNotFound
	Detail bool
}

type ssResponse struct {
	// Request 是取这一页的请求：详情页里的相对链接按它的路径补全，按编号下载时据此换到另一个区
	Request    ssRequest
	StatusCode int
	Body       []byte
	Document   *goquery.Document
}

type ssDriver struct {
	baseURL    string
	cookie     string
	siteID     string
	httpClient *v2.SiteHTTPClient
	// now 是换算列表上相对时间（发布时间、免费剩余时间）用的当前时间；测试里固定
	now func() time.Time
}

type ssDriverConfig struct {
	BaseURL string
	Cookie  string
	// SiteID 是站点在 pt-tools 里注册的 ID：搜索结果的代理下载地址按它找站点，全局设置的「站点代理」按它判定
	SiteID     string
	HTTPClient *v2.SiteHTTPClient
	Now        func() time.Time
}

func newSSDriver(cfg ssDriverConfig) *ssDriver {
	siteID := cfg.SiteID
	if siteID == "" {
		siteID = ssDefaultSiteID
	}
	client := cfg.HTTPClient
	if client == nil {
		client = v2.NewSiteHTTPClient(v2.SiteHTTPClientConfig{
			Timeout:   30 * time.Second,
			UserAgent: ssUserAgent,
			SiteID:    siteID,
		})
	}
	now := cfg.Now
	if now == nil {
		now = time.Now
	}
	return &ssDriver{
		baseURL:    strings.TrimRight(strings.TrimSpace(cfg.BaseURL), "/"),
		cookie:     strings.TrimSpace(cfg.Cookie),
		siteID:     siteID,
		httpClient: client,
		now:        now,
	}
}

// fetch 带着 Cookie 取一个地址（rawURL 是完整地址）。
func (d *ssDriver) fetch(ctx context.Context, rawURL, accept string) (*v2.HTTPResponse, error) {
	return d.httpClient.DoRequest(ctx, http.MethodGet, rawURL, nil, map[string]string{
		"Cookie":          d.cookie,
		"Accept":          accept,
		"Accept-Language": "zh-CN,zh;q=0.9",
	})
}

// Execute 取一页网页。登录页（Cookie 失效、没填对）报 ErrSessionExpired，Cloudflare 质询、401/403、429 与别的 HTTP 错误
// 各报各的；req.Detail 时 404 报 ErrTorrentNotFound。
func (d *ssDriver) Execute(ctx context.Context, req ssRequest) (ssResponse, error) {
	fullURL := d.baseURL + req.Path
	if len(req.Params) > 0 {
		fullURL += "?" + req.Params.Encode()
	}
	res := ssResponse{Request: req}
	resp, err := d.fetch(ctx, fullURL, ssAcceptHTML)
	if err != nil {
		return res, fmt.Errorf("请求 %s: %w", req.Path, err)
	}
	res.StatusCode, res.Body = resp.StatusCode, resp.Body
	if err = ssStatusErr(resp, req.Detail); err != nil {
		return res, err
	}
	doc, err := goquery.NewDocumentFromReader(bytes.NewReader(resp.Body))
	if err != nil {
		return res, fmt.Errorf("parse HTML: %w", err)
	}
	res.Document = doc
	if ssIsLoginPage(doc) {
		return res, ssWithTitle(v2.ErrSessionExpired, doc)
	}
	return res, nil
}

func ssStatusErr(resp *v2.HTTPResponse, detail bool) error {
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

// ssSignedIn 报告页面是不是登录以后的：导航的「用户面板」下面有退出链接（../p_login/logout.php）。
func ssSignedIn(doc *goquery.Document) bool {
	return doc != nil && doc.Find("a[href*='logout.php']").Length() > 0
}

// ssIsLoginPage 报告页面是不是登录页（/p_login/login.php，表单提交到 login_act.php）。
func ssIsLoginPage(doc *goquery.Document) bool {
	if doc == nil {
		return false
	}
	if doc.Find("form[action*='login_act']").Length() > 0 {
		return true
	}
	return doc.Find("input[type='password']").Length() > 0 && !ssSignedIn(doc)
}

// ssIsLoginBody 是 ssIsLoginPage 的字节版：下载种子时站点回的是不是登录页。
func ssIsLoginBody(body []byte) bool {
	return bytes.Contains(body, []byte("login_act")) && !bytes.Contains(body, []byte("logout.php"))
}

// ssMessage 读「提示信息」页：站点报错、种子不存在时回的单独一页（没有导航），表头是「提示信息：」，下面一格是提示的话。
func ssMessage(doc *goquery.Document) (string, bool) {
	if doc == nil || ssSignedIn(doc) {
		return "", false
	}
	table := doc.Find("table.table_detail").First()
	if !strings.HasPrefix(ssText(table.Find("th").First()), "提示信息") {
		return "", false
	}
	return ssText(table.Find("td").First()), true
}

// ssWithTitle 在 err 后面写上页面标题，看得出站点回的是哪一页；errors.Is 照样认 err。
func ssWithTitle(err error, doc *goquery.Document) error {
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

// PrepareSearch 拼视频区列表的查询：关键词 search（截到 32 个字）与 area=name、只看免费 tag_free=2、分类 cat（站点只认一个，
// 取第一个认得的）、页码 page（从 1 起，第 1 页不写）。
func (d *ssDriver) PrepareSearch(query v2.SearchQuery) (ssRequest, error) {
	params := url.Values{}
	if kw := strings.TrimSpace(query.Keyword); kw != "" {
		if r := []rune(kw); len(r) > ssKeywordMaxRunes {
			kw = strings.TrimSpace(string(r[:ssKeywordMaxRunes]))
		}
		params.Set("search", kw)
		params.Set("area", "name")
	}
	if query.FreeOnly {
		params.Set("tag_free", ssFreeOnlyValue)
	}
	for _, c := range strings.Split(query.Category, ",") {
		if c = strings.ToLower(strings.TrimSpace(c)); ssCategories[c] {
			params.Set("cat", c)
			break
		}
	}
	if query.Page > 1 {
		params.Set("page", strconv.Itoa(query.Page))
	}
	return ssRequest{Path: ssVideoListPath, Params: params}, nil
}

// ParseSearch 读种子列表（table#table_tm 里 class 为 tm_tr_top0、置顶的为 tm_tr_top1 的行）。登录着、写着「没有符合条件的种子」
// 是没有结果；不是种子列表的页面报 ErrUnexpectedPage；列表上有行却一行也认不出（站点改了页面）报 ErrParseError。
func (d *ssDriver) ParseSearch(res ssResponse) ([]v2.TorrentItem, error) {
	doc := res.Document
	if doc == nil {
		return nil, v2.ErrParseError
	}
	table := doc.Find("table#table_tm").First()
	if table.Length() == 0 {
		if ssSignedIn(doc) && strings.Contains(doc.Find("td.corner_all").Text(), ssNoResultText) {
			return []v2.TorrentItem{}, nil
		}
		if msg, ok := ssMessage(doc); ok {
			return nil, fmt.Errorf("%w：站点提示「%s」", v2.ErrUnexpectedPage, msg)
		}
		return nil, ssWithTitle(v2.ErrUnexpectedPage, doc)
	}
	now := d.now()
	rows := table.Find("tr[class^='tm_tr_top']")
	items := make([]v2.TorrentItem, 0, rows.Length())
	rows.Each(func(_ int, row *goquery.Selection) {
		if item, ok := d.parseRow(row, now); ok {
			items = append(items, item)
		}
	})
	if rows.Length() > 0 && len(items) == 0 {
		return nil, fmt.Errorf("%w: 种子列表有 %d 行，一行也没认出来", v2.ErrParseError, rows.Length())
	}
	return items, nil
}

// parseRow 读列表上的一行：分类、媒介与分辨率，标题（#tm_div_name 的链接）与副标题（#tm_div_desc），标签（span.tag），
// 免费（span#free，写着剩余时间），豆瓣与 IMDb 链接，体积，做种、下载、完成数，发布时间（相对时间）与发布者。
// 站点只有免费一种优惠（没免费的种子详情页上是「置顶和免费」的购买入口），没有 H&R。
func (d *ssDriver) parseRow(row *goquery.Selection, now time.Time) (v2.TorrentItem, bool) {
	link := row.Find("#tm_div_name a[href*='tid=']").First()
	href := link.AttrOr("href", "")
	id := ssTorrentIDFromLink(href)
	title := ssText(link)
	if id == "" || title == "" {
		return v2.TorrentItem{}, false
	}
	info := row.Find("td#tm_td_info").First()
	score := row.Find("td#tm_td_score").First()
	item := v2.TorrentItem{
		ID:            id,
		URL:           d.detailURL(ssSectionOfLink(href), id),
		Title:         title,
		Subtitle:      ssText(row.Find("#tm_div_desc").First()),
		SizeBytes:     ssParseSize(ssText(row.Find("td#tm_td_size").First())),
		Seeders:       ssParseInt(ssText(row.Find("td#tm_td_seed").First())),
		Leechers:      ssParseInt(ssText(row.Find("td#tm_td_dl").First())),
		Snatched:      ssParseInt(ssText(row.Find("td#tm_td_complete").First())),
		UploadedAt:    ssParseAgo(ssUploaderAge(row.Find("td#tm_td_uploader").First()), now),
		Tags:          ssTags(info),
		Category:      ssText(row.Find("td#table_cat_td2").First()),
		DiscountLevel: v2.DiscountNone,
		IMDbID:        v2.NormalizeIMDbID(score.Find("a[href*='imdb.com/title/']").First().AttrOr("href", "")),
		DoubanID:      v2.NormalizeDoubanID(score.Find("a[href*='douban.com/subject/']").First().AttrOr("href", "")),
		DownloadURL:   d.proxyDownloadURL(id),
		SourceSite:    d.siteID,
	}
	ssApplyFree(&item, info.Find("span#free").First(), now)
	return item, true
}

// ssApplyFree 读免费标记 <span id='free'>(免费剩余1日23时)</span>：剩余时间按 now 换成结束时间。站点只写最大的两级
// （1 天以上不写分，1 个月以上不写时），算出的结束时间不会晚于站点的。实测页面上只有「免费剩余」加时长一种写法：
// 写着「免费」、写法却不是这样（绝对日期、2X 免费、没写时长）或者剩余时间超过 ssMaxFreeLeft 时，按免费、结束时间未知处理；
// 标记里没写「免费」时看不出是什么优惠，按普通种子处理（不当免费），两种都记下原因。不确定的种子都不能当免费放行。
func ssApplyFree(item *v2.TorrentItem, free *goquery.Selection, now time.Time) {
	if free == nil || free.Length() == 0 {
		return
	}
	text := ssText(free)
	if !strings.Contains(text, "免费") {
		v2.NoteDiscountFormatUnparsable(item, "free")
		return
	}
	item.DiscountLevel = v2.DiscountFree
	if left, ok := ssParseFreeLeft(text); ok {
		item.DiscountEndTime = now.Add(left).UTC()
		return
	}
	v2.NoteDiscountTimeUnparsable(item, "discountEndTime")
}

// ssParseFreeLeft 读免费标记里的剩余时间：整段文字只能是「免费剩余」加一级或几级时长（括号可有可无），合计不超过
// ssMaxFreeLeft（时长都不是负数，合计不超过就是每一级都不超过）。认不出时 ok 为假。
func ssParseFreeLeft(text string) (time.Duration, bool) {
	m := ssFreeLeftRe.FindStringSubmatch(text)
	if m == nil {
		return 0, false
	}
	left, ok := ssParseSpan(m[1])
	if !ok || left > ssMaxFreeLeft {
		return 0, false
	}
	return left, true
}

// ssUploaderAge 取发布者一格里 <br> 前面的发布时间（「4天10时<br><span>匿名</span>」）。
func ssUploaderAge(td *goquery.Selection) string {
	if td == nil || td.Length() == 0 {
		return ""
	}
	html, err := td.Html()
	if err != nil {
		return ""
	}
	if i := strings.Index(strings.ToLower(html), "<br"); i >= 0 {
		html = html[:i]
	}
	frag, err := goquery.NewDocumentFromReader(strings.NewReader(html))
	if err != nil {
		return ""
	}
	return strings.TrimSpace(frag.Text())
}

// ssTags 是标题下面的标签（官方、中字、完结、禁转……）。
func ssTags(sel *goquery.Selection) []string {
	var tags []string
	sel.Find("span.tag").Each(func(_ int, s *goquery.Selection) {
		if t := ssText(s); t != "" {
			tags = append(tags, t)
		}
	})
	return tags
}

// ssParseSpan 把「4天10时」「1日23时」「7时16分」「1月1日」这类时长换成 time.Duration：年按 365 天、月按 30 天算
// （站点只写到这两级，本来就是约数）。一级也认不出，或者大到 time.Duration 放不下（约 292 年）时 ok 为假。
func ssParseSpan(s string) (time.Duration, bool) {
	matches := ssSpanRe.FindAllStringSubmatch(s, -1)
	if len(matches) == 0 {
		return 0, false
	}
	var total time.Duration
	for _, m := range matches {
		n, err := strconv.Atoi(m[1])
		if err != nil {
			return 0, false
		}
		var unit time.Duration
		switch m[2] {
		case "年":
			unit = 365 * 24 * time.Hour
		case "月":
			unit = 30 * 24 * time.Hour
		case "天", "日":
			unit = 24 * time.Hour
		case "小时", "时":
			unit = time.Hour
		case "分钟", "分":
			unit = time.Minute
		default: // 秒
			unit = time.Second
		}
		if time.Duration(n) > (time.Duration(math.MaxInt64)-total)/unit {
			return 0, false
		}
		total += time.Duration(n) * unit
	}
	return total, true
}

// ssParseAgo 把列表上的发布时间（多久以前）按 now 换成 Unix 秒；认不出时为 0（发布时间未知）。
func ssParseAgo(s string, now time.Time) int64 {
	d, ok := ssParseSpan(s)
	if !ok {
		return 0
	}
	return now.Add(-d).Unix()
}

// ssText 是元素的文字（合并空白）。
func ssText(sel *goquery.Selection) string {
	if sel == nil || sel.Length() == 0 {
		return ""
	}
	return strings.Join(strings.Fields(sel.Text()), " ")
}

// ssParseSize 取文字里第一个体积（「37.31 G」「994.68 M」「0.00 K」），按 1024 进位换成字节：站点就是这样算的
// （详情页文件列表里精确到字节的 1612742987 显示成 1.50 G）。认不出时为 0。
func ssParseSize(s string) int64 {
	v, ok := ssParseSizeOK(s)
	if !ok {
		return 0
	}
	return v
}

func ssParseSizeOK(s string) (int64, bool) {
	m := ssSizeRe.FindStringSubmatch(s)
	if m == nil {
		return 0, false
	}
	v, err := strconv.ParseFloat(strings.ReplaceAll(m[1], ",", ""), 64)
	if err != nil {
		return 0, false
	}
	mult := float64(1)
	switch strings.ToUpper(m[2]) {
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
	return int64(v * mult), true
}

// ssParseInt 取文字里第一个整数（可以带千分位逗号）；没有时为 0。
func ssParseInt(s string) int {
	v, _ := ssParseIntOK(s)
	return v
}

func ssParseIntOK(s string) (int, bool) {
	m := ssIntRe.FindString(s)
	if m == "" {
		return 0, false
	}
	n, err := strconv.Atoi(strings.ReplaceAll(m, ",", ""))
	if err != nil {
		return 0, false
	}
	return n, true
}

// ssParseFloat 取文字里第一个数（可以带千分位逗号）；没有时 ok 为假。
func ssParseFloat(s string) (float64, bool) {
	m := ssFloatRe.FindString(s)
	if m == "" {
		return 0, false
	}
	v, err := strconv.ParseFloat(strings.ReplaceAll(m, ",", ""), 64)
	return v, err == nil
}

// ssParseTime 读「2006-01-02 15:04:05」（北京时间）；认不出时为 0。
func ssParseTime(s string) int64 {
	t, err := time.ParseInLocation(ssTimeLayout, strings.TrimSpace(s), ssLocation)
	if err != nil {
		return 0
	}
	return t.Unix()
}

func (d *ssDriver) detailURL(section ssSection, id string) string {
	return d.baseURL + section.detailPath() + "?tid=" + id
}

// proxyDownloadURL 是搜索结果的下载地址：走 pt-tools 的代理，由服务端带着 Cookie 打开详情页取下载链接再下（见 Download）。
// 站点的下载链接带着 passkey，不放进搜索结果。
func (d *ssDriver) proxyDownloadURL(id string) string {
	return fmt.Sprintf("/api/site/%s/torrent/%s/download", d.siteID, id)
}

// GetUserInfo 依次取魔力页（页头有自己的用户编号、用户名、上传、下载与做种数，正文有合计时魔与做种统计）与用户详情页
// （等级、加入日期、最近访问、魔力、保种积分与传输表）。用户详情页上的「最近访问」是站点记的时间，登录探测按它判断。
func (d *ssDriver) GetUserInfo(ctx context.Context) (v2.UserInfo, error) {
	bonus, err := d.Execute(ctx, ssRequest{Path: ssBonusPath})
	if err != nil {
		return v2.UserInfo{}, fmt.Errorf("打开魔力页: %w", err)
	}
	userID, username := ssHeaderUser(bonus.Document)
	if userID == "" {
		return v2.UserInfo{}, ssWithTitle(fmt.Errorf("%w: 页头没有找到自己的用户链接", v2.ErrParseError), bonus.Document)
	}
	info := v2.UserInfo{Site: d.siteID, UserID: userID, Username: username}
	ssApplyHeader(&info, bonus.Document)
	ssApplyBonus(&info, bonus.Document)

	if err = ssPause(ctx); err != nil {
		return v2.UserInfo{}, err
	}
	detail, err := d.Execute(ctx, ssRequest{Path: ssUserDetailPath, Params: url.Values{"uid": {userID}}})
	if err != nil {
		return v2.UserInfo{}, fmt.Errorf("打开用户详情页: %w", err)
	}
	if err = ssApplyUserDetail(&info, detail.Document); err != nil {
		return v2.UserInfo{}, err
	}
	return info, nil
}

func ssPause(ctx context.Context) error {
	if starSpacePageDelay <= 0 {
		return ctx.Err()
	}
	t := time.NewTimer(starSpacePageDelay)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}

// ssHeaderUser 读页头自己的用户链接：<span id='user_info'>欢迎：<a href='../p_user/user_detail.php?uid={id}'>
// <span class='uc2'>用户名</span></a></span>，是页头第一个带用户链接的一格。
func ssHeaderUser(doc *goquery.Document) (id, name string) {
	if doc == nil {
		return "", ""
	}
	a := doc.Find("span#user_info a[href*='user_detail.php']").First()
	id = ssQueryParam(a.AttrOr("href", ""), "uid")
	if !ssNumericRe.MatchString(id) {
		return "", ""
	}
	return id, ssText(a)
}

// ssApplyHeader 读页头的统计：上传（链到 user_upload.php，是实际上传量）、下载（计费的下载量）、发种数，
// 做种数与下载数（链到 torrent_user.php?pop=8、pop=9）。
func ssApplyHeader(info *v2.UserInfo, doc *goquery.Document) {
	header := doc.Find("span#user_info, span#user_info_no_hover")
	if v, ok := ssParseSizeOK(ssText(header.Find("a[href*='user_upload.php']").First())); ok {
		info.Uploaded = v
	}
	header.Each(func(_ int, s *goquery.Selection) {
		if s.Is("#user_info_no_hover") && strings.HasPrefix(ssText(s), "下载") {
			if v, ok := ssParseSizeOK(ssText(s)); ok {
				info.Downloaded = v
			}
		}
	})
	count := func(pop string) (int, bool) {
		return ssParseIntOK(ssText(header.Find("a[href*='torrent_user.php?pop=" + pop + "']").First()))
	}
	if n, ok := count("8"); ok {
		info.Seeding, info.SeederCount = n, n
	}
	if n, ok := count("9"); ok {
		info.Leeching, info.LeecherCount = n, n
	}
	if n, ok := count("7"); ok {
		info.Uploads = n
	}
}

// ssApplyBonus 读魔力页的「时魔和保种积分」表：「合计时魔/保种积分」一行的分数是每小时得到的魔力（保种积分同样多）；
// 「合计体积」一行是视频区做种的体积（官种、无改动原盘与其他三类加起来）。音乐区的种子只按个数计分、不统计体积，
// 站点也没有音乐区的做种列表，所以只有音乐区没在做种（「做种人数-音乐」是 0）时才记做种体积。
func ssApplyBonus(info *v2.UserInfo, doc *goquery.Document) {
	musicSeeds, videoSize := -1, int64(-1)
	doc.Find("table.table_detail tr").Each(func(_ int, tr *goquery.Selection) {
		cells := tr.ChildrenFiltered("td")
		if cells.Length() < 5 {
			return
		}
		switch label := ssText(cells.Eq(0)); {
		case strings.HasPrefix(label, "合计时魔"):
			if v, ok := ssParseFloat(ssText(cells.Eq(4))); ok {
				info.BonusPerHour, info.SeedingBonusPerHour = v, v
			}
		case label == "合计体积":
			if v, ok := ssParseSizeOK(ssText(cells.Eq(2))); ok {
				videoSize = v
			}
		case label == "做种人数-音乐":
			if n, ok := ssParseIntOK(ssText(cells.Eq(2))); ok {
				musicSeeds = n
			}
		}
	})
	if musicSeeds == 0 && videoSize >= 0 {
		info.SeederSize = videoSize
	}
}

// ssApplyUserDetail 读用户详情页：一行一项（td.nowrap 是项名，下一格是值）。用户名、等级（class{N} 图片）、加入日期与
// 最近访问（北京时间）、魔力与保种积分；传输表按表头认列：出种上传 + 保种上传 = 实际上传，分享率 = 实际上传 / 下载
// （计费的下载量），另有实际下载与实际分享率。
func ssApplyUserDetail(info *v2.UserInfo, doc *goquery.Document) error {
	rows := ssDetailRows(doc)
	if _, ok := rows["用户ID"]; !ok {
		return ssWithTitle(fmt.Errorf("%w: 用户详情页上没有认出用户资料（站点界面要用中文）", v2.ErrParseError), doc)
	}
	if name := ssText(rows.get("用户名称").Find("a").First()); name != "" {
		info.Username = name
	}
	if level, ok := rows["用户等级"]; ok {
		img := level.Find("img").First()
		raw := strings.TrimSpace(img.AttrOr("alt", ""))
		if raw == "" {
			raw = strings.TrimSpace(img.AttrOr("title", ""))
		}
		if m := ssClassRe.FindStringSubmatch(raw + " " + img.AttrOr("src", "")); m != nil {
			if n, err := strconv.Atoi(m[1]); err == nil {
				if name, known := ssLevelNames[n]; known {
					info.LevelID, info.LevelName = n, name
				}
			}
		}
		if info.LevelName == "" {
			info.LevelName = raw
		}
		info.Rank = info.LevelName
	}
	info.JoinDate = ssParseTime(ssText(rows.get("加入日期")))
	info.LastAccess = ssParseTime(ssText(rows.get("最近访问")))
	if v, ok := ssParseFloat(ssText(rows.get("魔力"))); ok {
		info.Bonus = v
	}
	if v, ok := ssParseFloat(ssText(rows.get("保种积分"))); ok {
		info.SeedingBonus = v
	}
	transfer, ok := rows["传输"]
	if !ok {
		return ssWithTitle(fmt.Errorf("%w: 用户详情页上没有传输表", v2.ErrParseError), doc)
	}
	return ssApplyTransfer(info, transfer)
}

// ssApplyTransfer 读传输表（表头与数值各一行）。
func ssApplyTransfer(info *v2.UserInfo, cell *goquery.Selection) error {
	headers := cell.Find("tr").First().Find("th")
	values := cell.Find("tr#tr_item_min").First().Find("td")
	if headers.Length() == 0 || headers.Length() != values.Length() {
		return fmt.Errorf("%w: 传输表的表头与数值对不上", v2.ErrParseError)
	}
	col := map[string]string{}
	headers.Each(func(i int, th *goquery.Selection) {
		col[ssText(th)] = ssText(values.Eq(i))
	})
	up, upOK := ssParseSizeOK(col["实际上传"])
	down, downOK := ssParseSizeOK(col["下载"])
	if !upOK || !downOK {
		return fmt.Errorf("%w: 传输表里没有认出实际上传与下载", v2.ErrParseError)
	}
	info.Uploaded, info.TrueUploaded, info.Downloaded = up, up, down
	if v, ok := ssParseSizeOK(col["实际下载"]); ok {
		info.TrueDownloaded = v
	}
	info.Ratio = ssRatio(col["分享率"], up, down)
	return nil
}

// ssRatio 读分享率：页面写的数优先；写的不是数（没下载过时）按上传、下载算，没下载过有上传记成无穷（v2.InfiniteRatio）。
func ssRatio(text string, uploaded, downloaded int64) float64 {
	if v, ok := ssParseFloat(text); ok {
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

// ssRows 是详情页上「项名 → 值那一格」。
type ssRows map[string]*goquery.Selection

// get 是这一项的值；页面上没有这一项时是空的选择（取文字为空、再往下找也找不到），不是 nil。
func (r ssRows) get(label string) *goquery.Selection {
	if s, ok := r[label]; ok && s != nil {
		return s
	}
	return &goquery.Selection{}
}

// ssDetailRows 把详情页（用户详情、种子详情）的「项名 | 值」各行收进 map：项名是 td.nowrap 的文字，「文件(8)」这类
// 去掉括号里的个数；同名的只取第一行。封面那一格（td.nowrap 里只有图片）没有文字，不收。
func ssDetailRows(doc *goquery.Document) ssRows {
	rows := ssRows{}
	if doc == nil {
		return rows
	}
	doc.Find("td.nowrap").Each(func(_ int, td *goquery.Selection) {
		label := ssText(td)
		if i := strings.Index(label, "("); i > 0 {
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

func ssQueryParam(link, key string) string {
	u, err := url.Parse(strings.TrimSpace(link))
	if err != nil {
		return ""
	}
	return strings.TrimSpace(u.Query().Get(key))
}

// ssTorrentID 检查种子编号：Star-space 的是数字。
func ssTorrentID(torrentID string) (string, error) {
	id := strings.TrimSpace(torrentID)
	if !ssNumericRe.MatchString(id) {
		return "", fmt.Errorf("%w: %q", v2.ErrInvalidTorrentID, torrentID)
	}
	return id, nil
}

// ssTorrentIDFromLink 从链接里取种子编号：下载链接与两个区的详情页（tid=，可以是相对地址），以及推送前重新验证资格时
// pt-tools 拼的 details.php?id=。认不出时为空串。
func ssTorrentIDFromLink(link string) string {
	link = strings.TrimSpace(link)
	if link == "" {
		return ""
	}
	u, err := url.Parse(link)
	if err != nil {
		return ""
	}
	path := strings.ToLower(u.Path)
	key := "tid"
	switch {
	case strings.HasSuffix(path, "download.php"), strings.HasSuffix(path, "video_detail.php"),
		strings.HasSuffix(path, "music_detail.php"):
	case strings.HasSuffix(path, "details.php"):
		key = "id"
	default:
		return ""
	}
	if id := strings.TrimSpace(u.Query().Get(key)); ssNumericRe.MatchString(id) {
		return id
	}
	return ""
}

// ssSectionOfLink 按链接认种子所在的区：音乐区详情页的链接是音乐区，别的按视频区。
func ssSectionOfLink(link string) ssSection {
	if strings.Contains(strings.ToLower(link), "music_detail.php") {
		return ssMusic
	}
	return ssVideo
}

// detailPage 按编号打开种子详情页：先打开 first 这个区，站点说「种子不存在」（或 404）时再打开另一个区。
// 两个区都没有时报 ErrTorrentNotFound；别的「提示信息」（例如账号等级不够进音乐区）报 ErrUnexpectedPage 并带上提示。
func (d *ssDriver) detailPage(ctx context.Context, id string, first ssSection) (ssResponse, error) {
	sections := []ssSection{ssVideo, ssMusic}
	if first == ssMusic {
		sections = []ssSection{ssMusic, ssVideo}
	}
	var notFound error
	for i, s := range sections {
		if i > 0 {
			if err := ssPause(ctx); err != nil {
				return ssResponse{}, err
			}
		}
		res, err := d.Execute(ctx, ssRequest{Path: s.detailPath(), Params: url.Values{"tid": {id}}, Detail: true})
		if errors.Is(err, v2.ErrTorrentNotFound) {
			notFound = err
			continue
		}
		if err != nil {
			return res, err
		}
		if msg, ok := ssMessage(res.Document); ok {
			if strings.Contains(msg, ssNotFoundText) {
				notFound = fmt.Errorf("%s: %w", msg, v2.ErrTorrentNotFound)
				continue
			}
			return res, fmt.Errorf("%w：站点提示「%s」", v2.ErrUnexpectedPage, msg)
		}
		return res, nil
	}
	return ssResponse{}, fmt.Errorf("种子 %s 在视频区与音乐区都不存在: %w", id, notFound)
}

// PrepareDownload 是按编号下载的第一步：打开视频区的详情页，下载链接在详情页上（见 ParseDownloadContext）。
func (d *ssDriver) PrepareDownload(torrentID string) (ssRequest, error) {
	id, err := ssTorrentID(torrentID)
	if err != nil {
		return ssRequest{}, err
	}
	return ssRequest{Path: ssVideoDetailPath, Params: url.Values{"tid": {id}}, Detail: true}, nil
}

func (d *ssDriver) ParseDownload(res ssResponse) ([]byte, error) {
	return d.ParseDownloadContext(context.Background(), res)
}

// ParseDownloadContext 从详情页取下载链接再下载种子文件；视频区说「种子不存在」时换到音乐区的详情页再取。
func (d *ssDriver) ParseDownloadContext(ctx context.Context, res ssResponse) ([]byte, error) {
	id := res.Request.Params.Get("tid")
	if msg, ok := ssMessage(res.Document); ok && strings.Contains(msg, ssNotFoundText) && res.Request.Path == ssVideoDetailPath {
		if err := ssPause(ctx); err != nil {
			return nil, err
		}
		music, err := d.detailPage(ctx, id, ssMusic)
		if err != nil {
			return nil, fmt.Errorf("打开种子详情页: %w", err)
		}
		res = music
	}
	return d.downloadFrom(ctx, res, id)
}

// Download 按种子编号下载（搜索结果、RSS、辅种这些入口都只给编号）：先打开详情页取下载链接，再下载种子文件。
// BaseSite 下载时交给它，一时的错误（网络、5xx）由 BaseSite 按退避重试整个过程。
func (d *ssDriver) Download(ctx context.Context, torrentID string) ([]byte, error) {
	id, err := ssTorrentID(torrentID)
	if err != nil {
		return nil, err
	}
	page, err := d.detailPage(ctx, id, ssVideo)
	if err != nil {
		return nil, fmt.Errorf("打开种子详情页: %w", err)
	}
	return d.downloadFrom(ctx, page, id)
}

// downloadFrom 取详情页上这个种子的下载链接（../p_torrent/download.php?tid={id}&passkey=…，相对详情页补全），带着 Cookie
// 下载。下载链接带着 passkey：错误里不写地址。下回来的不是种子文件时报错：登录页报 ErrSessionExpired，别的页面见
// v2.CheckTorrentFile。
func (d *ssDriver) downloadFrom(ctx context.Context, page ssResponse, id string) ([]byte, error) {
	if page.Document == nil {
		return nil, v2.ErrParseError
	}
	if msg, ok := ssMessage(page.Document); ok {
		if strings.Contains(msg, ssNotFoundText) {
			return nil, fmt.Errorf("%s: %w", msg, v2.ErrTorrentNotFound)
		}
		return nil, fmt.Errorf("%w：站点提示「%s」", v2.ErrUnexpectedPage, msg)
	}
	href := ""
	page.Document.Find("a[href*='download.php']").EachWithBreak(func(_ int, a *goquery.Selection) bool {
		if h := a.AttrOr("href", ""); ssTorrentIDFromLink(h) == id {
			href = h
			return false
		}
		return true
	})
	if href == "" {
		return nil, ssWithTitle(errSSNoDownloadLink, page.Document)
	}
	target, err := d.resolveLink(page.Request.Path, href)
	if err != nil {
		return nil, err
	}
	if err = ssPause(ctx); err != nil {
		return nil, err
	}
	resp, err := d.fetch(ctx, target, "application/x-bittorrent,*/*")
	if err != nil {
		return nil, fmt.Errorf("下载种子文件: %w", ssRedactFetchErr(err))
	}
	if err = ssStatusErr(resp, true); err != nil {
		return nil, fmt.Errorf("下载种子文件: %w", err)
	}
	// 种子文件是 bencode 的字典（以 d 开头），里面的文件名什么字都可能有；不是种子文件时才看是登录页还是「提示信息」页
	if len(resp.Body) == 0 || resp.Body[0] != 'd' {
		if ssIsLoginBody(resp.Body) {
			return nil, fmt.Errorf("%w: 站点回了登录页: %w", v2.ErrNotTorrentFile, v2.ErrSessionExpired)
		}
		if doc, perr := goquery.NewDocumentFromReader(bytes.NewReader(resp.Body)); perr == nil {
			if msg, ok := ssMessage(doc); ok {
				if strings.Contains(msg, ssNotFoundText) {
					return nil, fmt.Errorf("%w：站点提示「%s」: %w", v2.ErrNotTorrentFile, msg, v2.ErrTorrentNotFound)
				}
				return nil, fmt.Errorf("%w：站点提示「%s」", v2.ErrNotTorrentFile, msg)
			}
		}
	}
	if err = v2.CheckTorrentFile(resp.Body); err != nil {
		return nil, err
	}
	return resp.Body, nil
}

// ssRedactFetchErr 去掉请求错误里的地址（net/http 的错误会写出完整的请求地址，下载链接带着 passkey），只留操作与原因；
// 网络错误、取消与超时照样认得出（BaseSite 据此重试或停下）。
func ssRedactFetchErr(err error) error {
	var uerr *url.Error
	if errors.As(err, &uerr) {
		if errors.Is(err, v2.ErrNetworkError) {
			return fmt.Errorf("%w: %s: %w", v2.ErrNetworkError, uerr.Op, uerr.Err)
		}
		return fmt.Errorf("%s: %w", uerr.Op, uerr.Err)
	}
	// 认不出错误的结构：不用它的文字（可能带着地址），只留分类
	for _, keep := range []error{context.Canceled, context.DeadlineExceeded, v2.ErrNetworkError} {
		if errors.Is(err, keep) {
			return fmt.Errorf("请求下载链接失败: %w", keep)
		}
	}
	return errors.New("请求下载链接失败")
}

// resolveLink 把详情页里的链接（相对 pagePath）补成站点上的完整地址。不在站点域名上的链接不去请求（请求要带 Cookie）。
func (d *ssDriver) resolveLink(pagePath, href string) (string, error) {
	page, err := url.Parse(d.baseURL + pagePath)
	if err != nil {
		return "", fmt.Errorf("站点地址不对: %w", err)
	}
	ref, err := url.Parse(strings.TrimSpace(href))
	if err != nil {
		return "", errors.New("下载链接的格式不对")
	}
	u := page.ResolveReference(ref)
	if !strings.EqualFold(u.Hostname(), page.Hostname()) {
		return "", fmt.Errorf("下载链接不在站点的域名上（%s），不带 Cookie 去请求", u.Hostname())
	}
	return u.String(), nil
}

// GetTorrentDetail 读一个种子的详情页（RSS 取详情、推送前核对免费）：标题、副标题、体积、做种与下载人数、免费与结束时间、
// 分类、标签、IMDb 与豆瓣编号。编号从链接（下载链接、两个区的详情页、details.php?id=）或 guid 取；链接是音乐区详情页时
// 先看音乐区。详情页上没有发布时间。种子不在了报 ErrTorrentNotFound。
func (d *ssDriver) GetTorrentDetail(ctx context.Context, guid, link, _ string) (*v2.TorrentItem, error) {
	id := ssTorrentIDFromLink(link)
	if id == "" {
		id = ssTorrentIDFromLink(guid)
	}
	if id == "" && ssNumericRe.MatchString(strings.TrimSpace(guid)) {
		id = strings.TrimSpace(guid)
	}
	if id == "" {
		// 错误里不带链接：RSS 链接可能带着 passkey
		return nil, fmt.Errorf("%w: %w: 认不出种子编号", v2.ErrTorrentDetailUnavailable, v2.ErrInvalidTorrentID)
	}
	first := ssSectionOfLink(link)
	if strings.TrimSpace(link) == "" {
		first = ssSectionOfLink(guid)
	}
	page, err := d.detailPage(ctx, id, first)
	if err != nil {
		if errors.Is(err, v2.ErrTorrentNotFound) {
			return nil, fmt.Errorf("%w: %w", v2.ErrTorrentDetailUnavailable, err)
		}
		return nil, fmt.Errorf("取种子详情: %w", err)
	}
	now := d.now()
	item, err := d.parseDetail(page, id, now)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", v2.ErrTorrentDetailUnavailable, err)
	}
	item.FetchedAt = now.UTC()
	return item, nil
}

// parseDetail 读种子详情页的「种子详情」表（一行一项）：
//
//   - 视频区：标题、副标题、种子（下载链接，文字是种子文件名）、标签、分类 / 制作组、属性（媒介、编码……体积）、行为
//     （下载链接与免费剩余时间）、豆瓣、IMDB、做种情况、文件（文件不多时列出每个文件精确到字节的体积，多时只有「查看文件」）
//   - 音乐区：种子（文字是种子标题）、标签、标题（艺术家 / 专辑 / … / 年份）、格式、行为、做种情况、文件；没有「属性」一行
//
// 体积优先按文件列表的字节数加总，没有列表时用「属性」里的体积；音乐区没有列表时体积未知（0）。
func (d *ssDriver) parseDetail(page ssResponse, id string, now time.Time) (*v2.TorrentItem, error) {
	doc := page.Document
	if doc == nil {
		return nil, v2.ErrParseError
	}
	rows := ssDetailRows(doc)
	torrentCell, ok := rows["种子"]
	heading := doc.Find("table.table_detail th").FilterFunction(func(_ int, th *goquery.Selection) bool {
		return ssText(th) == "种子详情"
	})
	if !ok || heading.Length() == 0 {
		return nil, ssWithTitle(fmt.Errorf("%w: 页面上没有种子详情", v2.ErrParseError), doc)
	}
	section := ssVideo
	if page.Request.Path == ssMusicDetailPath {
		section = ssMusic
	}
	if linkID := ssTorrentIDFromLink(torrentCell.Find("a[href*='download.php']").First().AttrOr("href", "")); linkID != "" {
		id = linkID
	}
	item := &v2.TorrentItem{
		ID:            id,
		URL:           d.detailURL(section, id),
		Title:         ssText(rows.get("标题")),
		Subtitle:      ssText(rows.get("副标题")),
		Tags:          ssTags(rows.get("标签")),
		DiscountLevel: v2.DiscountNone,
		DownloadURL:   d.proxyDownloadURL(id),
		SourceSite:    d.siteID,
	}
	if section == ssMusic {
		// 音乐区的「标题」是「艺术家 / 专辑 / … / 年份」，种子标题在「种子」一行（与列表上的一样）
		item.Title, item.Subtitle, item.Category = ssText(torrentCell), "", "音乐"
	} else {
		category := ssText(rows.get("分类 / 制作组"))
		if i := strings.Index(category, " / "); i >= 0 {
			category = category[:i]
		}
		item.Category = strings.TrimSpace(category)
	}
	if item.Title == "" {
		item.Title = ssText(torrentCell)
	}
	if item.Title == "" {
		return nil, ssWithTitle(fmt.Errorf("%w: 详情页上没有标题", v2.ErrParseError), doc)
	}
	item.SizeBytes = ssFilesSize(rows.get("文件"))
	if item.SizeBytes == 0 {
		if m := ssAttrSizeRe.FindStringSubmatch(ssText(rows.get("属性"))); m != nil {
			item.SizeBytes = ssParseSize(m[1])
		}
	}
	rows.get("做种情况").Find("span#user_info").Each(func(_ int, s *goquery.Selection) {
		alt := s.Find("img").First().AttrOr("alt", "")
		switch {
		case strings.Contains(alt, "做种"):
			item.Seeders = ssParseInt(ssText(s))
		case strings.Contains(alt, "下载"):
			item.Leechers = ssParseInt(ssText(s))
		}
	})
	item.IMDbID = v2.NormalizeIMDbID(rows.get("IMDB").Find("a[href]").First().AttrOr("href", ""))
	item.DoubanID = v2.NormalizeDoubanID(rows.get("豆瓣").Find("a[href]").First().AttrOr("href", ""))
	ssApplyFree(item, rows.get("行为").Find("span#free").First(), now)
	return item, nil
}

// ssFilesSize 把详情页文件列表里每个文件精确到字节的体积（第二列）加起来；没有列表（文件多时只有「查看文件」）时为 0。
func ssFilesSize(cell *goquery.Selection) int64 {
	if cell == nil || cell.Length() == 0 {
		return 0
	}
	var total int64
	cell.Find("tr#tr_item_min").Each(func(_ int, tr *goquery.Selection) {
		bytesText := strings.ReplaceAll(ssText(tr.Find("td").Eq(1)), ",", "")
		if n, err := strconv.ParseInt(bytesText, 10, 64); err == nil && n > 0 {
			total += n
		}
	})
	return total
}
