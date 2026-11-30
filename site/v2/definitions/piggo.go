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
	"time"
	"unicode/utf8"

	"go.uber.org/zap"

	v2 "github.com/sunerpy/pt-tools/site/v2"
)

// PigGo（猪猪，piggo.me，issue #532 最早按 NexusPHP 适配）2026-11 搬家换了站点自己写的程序，不再是 NexusPHP。
// 下面按 2026-11-30 在登录后的浏览器里看到的前端代码与页面，以及同一天用真实的存取令牌从服务器端调用实验室接口的结果整理：
//
//   - 旧页面没有了：网页改成 /torrents、/detail/{id}、/userdetails/{id}、/calendar 这些前端路由，数据走 /v1/web 接口。
//     在登录后的浏览器里请求 /torrents.php 也只得到 Cloudflare 的质询页（HTTP 403）。前台接口要登录令牌、浏览器指纹
//     和逐个请求的 HMAC 签名，不是给程序用的。
//   - 给程序用的是「实验室接口」，前端的 /lab-api 页是它的文档：地址是 site_url 加 /v1/api。默认地址的出处：2026-11-30
//     在登录后的浏览器里看到前端的 window.__SITE__.site_url 是 https://api.piggo.me，实测 https://api.piggo.me/v1/api 可用。
//     浏览器直接打开 api.piggo.me 会遇到 Cloudflare 的托管质询，服务器端带 Authorization 的请求实测都是 HTTP 200、不被质询。
//     请求头带 Authorization: Bearer <存取令牌>，令牌在「个人中心 → 安全设定 → 存取令牌」建立，32 位小写十六进制，
//     不会过期，等同账号密码。文档写明不要用前台登录态或 HMAC，站点关了存取令牌时实验室接口一律不能用。
//   - 一律 POST，正文是 JSON，没有参数时发 {}。成功时信封是 {"code":0,"data":{…},"msg":"","time":…}（实测成功时 code 是 0，
//     /ping 回 {"ok":true}）；出错时 code 与 HTTP 状态相同、原因在 msg：401 是没带令牌、令牌无效或通道关了，403 是无权，
//     404 是不存在或看不见，422 是参数不对，429 是超限。有必读公告没读时，除 /ping 外一律 HTTP 403，这时信封的 code
//     还是 0，data.code 是 notice_unread，接口不能标已读。
//   - 每分钟上限：/me/torrents 30、/torrents 30、/torrents/{id} 60、/torrents/{id}/download-link 20（/me 没写）。
//   - 下载：/torrents/{id}/download-link 签发约 24 小时有效的种子文件地址（不含 passkey），汇报成功后作废；拿到地址用普通 GET
//     下载，不带令牌。收费种签发时检查余额，真正拉文件时计次、扣饲料（站点的魔力叫「饲料」）。实测签发的地址是
//     https://piggo.me/v1/web/torrents/{id}/dl/{令牌}；拿无效的令牌请求这个路径回 404 网页，不是 Cloudflare 质询。
//     没有实际下载过种子文件。
//
// 2026-11-30 实测：种子列表（/torrents）与详情（/torrents/{id}）的条目只有编号、标题、副标题、体积（字节数）、做种数、
// 下载数、完成数、添加时间（北京时间）、media（豆瓣、IMDb、TMDB 编号）、分区与分类、标签编号、封面和 page_url
// （https://piggo.me/detail/{id}），没有优惠、优惠结束时间、H&R 与收费的字段：最新的种子和网页上显示为免费、有结束时间的
// 种子都是这样；/catalog 里的标签也全是内容标签，没有优惠标签。网页上的优惠来自前台接口 /v1/web（要登录态与 HMAC，文档写明
// 程序不要用），pt-tools 不用它。所以猪猪的种子一律按普通种、不标 H&R：要求免费的 RSS 规则、刷流和等免费都不会选它们，
// 收费种与单种的 H&R 认不出。驱动保留了前台同名的优惠与 H&R 字段的读法（站点以后可能在实验室接口补上），给了、类型也对
// 才用。/me 有用户编号、用户名、等级、加入时间、最近访问和统计，另有 email、ip、location 这些隐私字段，驱动不读、不记日志。
var PigGoDefinition = &v2.SiteDefinition{
	ID:          "piggo",
	Name:        "PigGo",
	Aka:         []string{"猪猪"},
	Description: "猪猪，综合性 PT 站点（站点自己写的程序，用实验室接口的存取令牌访问）",
	Schema:      v2.SchemaPigGo,
	AuthMethod:  v2.AuthMethodAPIKey,
	URLs:        []string{piggoDefaultAPIBase},
	// 网页在 piggo.me，种子详情页是 /detail/{id}；实验室接口在 api.piggo.me
	WebURL:         piggoDefaultWebBase,
	FaviconURL:     "https://piggo.me/favicon.ico",
	TimezoneOffset: "+0800",
	// 站点限速每分钟 18 次（低于实验室接口最紧的签发下载链接，每分钟 20 次）。这是一个站点实例的令牌桶：一次取用户信息、
	// 一次下载只取一个令牌，取用户信息要连发 /me 与做种列表的几页（页间隔 piggoPageDelay），下载要先签发地址再下载种子文件；
	// RSS 取详情另有自己的持久化限速。合起来一分钟可能超过 18 次请求。
	RateLimit: 0.3,
	RateBurst: 2,
	// 签到在网页的「签到/万年历」页（前台接口 POST /v1/web/calendar/attendance）；实验室接口没有签到，
	// 前台接口要登录态与 HMAC 签名，文档写明程序不要用
	Attendance:   &v2.AttendanceConfig{Unsupported: "猪猪的签到只在网页的「签到/万年历」页，实验室接口没有签到"},
	CreateDriver: createPigGoSite,
}

func init() {
	v2.RegisterSiteDefinition(PigGoDefinition)
}

const (
	piggoDefaultSiteID = "piggo"
	// piggoDefaultAPIBase 是前端的 window.__SITE__.site_url（2026-11-30 在登录后的浏览器里看到），实验室接口在它下面
	piggoDefaultAPIBase = "https://api.piggo.me/"
	piggoDefaultWebBase = "https://piggo.me/"
	// piggoAPIPath 是实验室接口在 site_url 下的根路径
	piggoAPIPath = "/v1/api"
	// piggoTimeLayout 是接口里时间的写法（added_at、promotion_until、created_at），不带时区，按北京时间
	piggoTimeLayout = "2006-01-02 15:04:05"
	// piggoSearchPerPage 是搜索每页条数（接口默认 50，最多 100）
	piggoSearchPerPage = 50
	// piggoSeedingPerPage、piggoSeedingMaxPages：做种列表每页 100 条（接口上限），最多读 10 页
	piggoSeedingPerPage  = 100
	piggoSeedingMaxPages = 10
	// piggoMaxQueryRunes 是关键词最多多少字：前端搜索框也只取前 80 个字
	piggoMaxQueryRunes = 80
)

// piggoPageDelay 是读做种列表时两页之间隔多久（/me/torrents 每分钟最多 30 次）；测试里调成 0。
var piggoPageDelay = 2500 * time.Millisecond

var (
	piggoNumericRe = regexp.MustCompile(`^\d+$`)
	// piggoLinkIDRe 从链接的路径里取种子编号：/detail/{id}（网页）、/torrents/{id}（接口）、/v1/web/torrents/{id}/dl/{令牌}（下载）
	piggoLinkIDRe = regexp.MustCompile(`/(?:detail|torrents)/(\d+)(?:[/?#]|$)`)
	piggoIMDbRe   = regexp.MustCompile(`(?i)^tt\d{5,10}$`)
	piggoSizeRe   = regexp.MustCompile(`(?i)^(\d[\d,]*(?:\.\d+)?)\s*([KMGTPE]?)(?:i?B)?$`)
	piggoTimeRe   = regexp.MustCompile(`^\d{4}-\d{2}-\d{2} \d{2}:\d{2}:\d{2}`)
	// piggoURLRe 是错误文本里的地址（net/http 的传输错误会把完整的请求地址写进错误文本）
	piggoURLRe = regexp.MustCompile(`https?://[^\s"'<>\\]+`)
	// errPigGoNoticeUnread 是有必读公告没读：读完前除 /ping 外的接口都拒绝。错误文本不写状态码，登录探测不把它当成凭据失效。
	errPigGoNoticeUnread = errors.New("猪猪有必读公告未读：到网页上读完公告，实验室接口才恢复")
	errPigGoNoDownload   = errors.New("猪猪没有签发下载地址")
	// errPigGoSeedingTruncated 是做种的种子太多、做种列表没读完（每页 100 个，最多读 10 页）
	errPigGoSeedingTruncated = errors.New("做种的种子超过 1000 个，做种列表没有读完")
	// errPigGoSeedingSizeUnknown 是做种列表里有的种子没给体积（或者不是字节数），体积加起来不全
	errPigGoSeedingSizeUnknown = errors.New("做种列表里有的种子没有体积")
	// errPigGoNoTraffic、errPigGoNoBonus 是 /me 里缺统计：按部分结果交回，保存时沿用上一次的，不把 0 当成真实统计
	errPigGoNoTraffic = fmt.Errorf("%w: 实验室接口 /me 里没有上传量与下载量，或者写法认不出", v2.ErrParseError)
	errPigGoNoBonus   = fmt.Errorf("%w: 实验室接口 /me 里没有饲料", v2.ErrParseError)
)

func createPigGoSite(config v2.SiteConfig, logger *zap.Logger) (v2.Site, error) {
	var opts v2.PigGoOptions
	if len(config.Options) > 0 {
		if err := json.Unmarshal(config.Options, &opts); err != nil {
			return nil, fmt.Errorf("parse PigGo options: %w", err)
		}
	}
	token := strings.TrimSpace(opts.APIKey)
	if token == "" {
		return nil, errors.New("猪猪站点要填存取令牌：在猪猪「个人中心 → 安全设定 → 存取令牌」建立，填在 API Key 一栏")
	}

	siteID := config.ID
	if siteID == "" {
		siteID = piggoDefaultSiteID
	}
	def := v2.GetDefinitionRegistry().GetOrDefault(siteID)
	baseURL := config.BaseURL
	if baseURL == "" {
		baseURL = piggoDefaultAPIBase
		if def != nil && len(def.URLs) > 0 {
			baseURL = def.URLs[0]
		}
	}
	webURL := piggoDefaultWebBase
	if def != nil && def.WebURL != "" {
		webURL = def.WebURL
	}
	if logger == nil {
		logger = zap.NewNop()
	}

	driver := newPigGoDriver(piggoDriverConfig{BaseURL: baseURL, WebURL: webURL, Token: token, SiteID: siteID})
	return v2.NewBaseSite(driver, v2.BaseSiteConfig{
		ID:        config.ID,
		Name:      config.Name,
		Kind:      v2.SitePigGo,
		RateLimit: config.RateLimit,
		RateBurst: config.RateBurst,
		Logger:    logger.With(zap.String("site", config.ID)),
	}), nil
}

// piggoRequest 是一次实验室接口请求：Path 是 /v1/api 下的路径（如 /torrents/123），Body 是 JSON 正文（为空时发 {}）。
type piggoRequest struct {
	Path string
	Body map[string]any
	// Detail 为真时 404 按「种子不存在」报（种子详情、下载链接）
	Detail bool
	// FreeOnly 是搜索只要免费种：接口没有按优惠筛选的参数，读回来以后按优惠字段筛
	FreeOnly bool
}

// piggoResponse 是信封里的 data。
type piggoResponse struct {
	StatusCode int
	Data       json.RawMessage
	freeOnly   bool
}

type piggoEnvelope struct {
	Code json.Number     `json:"code"`
	Data json.RawMessage `json:"data"`
	Msg  string          `json:"msg"`
}

type piggoDriver struct {
	baseURL    string // 站点地址，如 https://api.piggo.me
	webURL     string // 网页地址，如 https://piggo.me
	token      string
	siteID     string
	httpClient *v2.SiteHTTPClient
	// now 是判断优惠是否到期用的当前时间；测试里固定
	now func() time.Time
}

type piggoDriverConfig struct {
	BaseURL string
	WebURL  string
	Token   string
	// SiteID 是站点在 pt-tools 里注册的 ID：搜索结果的代理下载地址按它找站点，全局设置的「站点代理」按它判定
	SiteID     string
	HTTPClient *v2.SiteHTTPClient
	Now        func() time.Time
}

func newPigGoDriver(cfg piggoDriverConfig) *piggoDriver {
	client := cfg.HTTPClient
	if client == nil {
		client = v2.NewSiteHTTPClient(v2.SiteHTTPClientConfig{
			Timeout:   30 * time.Second,
			UserAgent: "pt-tools/1.0",
			SiteID:    cfg.SiteID,
		})
	}
	now := cfg.Now
	if now == nil {
		now = time.Now
	}
	siteID := cfg.SiteID
	if siteID == "" {
		siteID = piggoDefaultSiteID
	}
	base := strings.TrimRight(strings.TrimSpace(cfg.BaseURL), "/")
	// 填的是接口根路径（…/v1/api）时去掉，下面统一补上
	base = strings.TrimSuffix(base, piggoAPIPath)
	web := strings.TrimRight(strings.TrimSpace(cfg.WebURL), "/")
	if web == "" {
		web = strings.TrimRight(piggoDefaultWebBase, "/")
	}
	return &piggoDriver{
		baseURL:    base,
		webURL:     web,
		token:      strings.TrimSpace(cfg.Token),
		siteID:     siteID,
		httpClient: client,
		now:        now,
	}
}

// Execute 发一次实验室接口请求，成功时返回信封里的 data。401 报 ErrInvalidCredentials，必读公告没读报 errPigGoNoticeUnread，
// 429 报 ErrRateLimited，req.Detail 时 404 报 ErrTorrentNotFound；Cloudflare 质询与别的 HTTP 错误各报各的。
func (d *piggoDriver) Execute(ctx context.Context, req piggoRequest) (piggoResponse, error) {
	body := req.Body
	if body == nil {
		body = map[string]any{}
	}
	payload, err := json.Marshal(body)
	if err != nil {
		return piggoResponse{}, fmt.Errorf("encode request: %w", err)
	}
	resp, err := d.httpClient.DoRequest(ctx, http.MethodPost, d.baseURL+piggoAPIPath+req.Path, bytes.NewReader(payload), map[string]string{
		"Authorization": "Bearer " + d.token,
		"Accept":        "application/json",
		"Content-Type":  "application/json",
	})
	if err != nil {
		return piggoResponse{}, fmt.Errorf("请求 %s: %w", req.Path, err)
	}
	res := piggoResponse{StatusCode: resp.StatusCode, freeOnly: req.FreeOnly}
	if resp.IsCloudflareChallenge() {
		return res, fmt.Errorf("HTTP %d: %w", resp.StatusCode, v2.ErrCloudflareChallenge)
	}

	var env piggoEnvelope
	envErr := json.Unmarshal(resp.Body, &env)
	msg := strings.TrimSpace(env.Msg)
	switch {
	case resp.StatusCode == http.StatusUnauthorized:
		return res, fmt.Errorf("%w: 猪猪不认这个存取令牌（令牌无效、没填，或站点关了存取令牌）%s", v2.ErrInvalidCredentials, piggoMsgSuffix(msg))
	case resp.StatusCode == http.StatusForbidden && piggoNoticeGate(env.Data):
		return res, errPigGoNoticeUnread
	case resp.StatusCode == http.StatusForbidden:
		return res, fmt.Errorf("猪猪拒绝了这次请求（无权）%s", piggoMsgSuffix(msg))
	case resp.StatusCode == http.StatusTooManyRequests:
		return res, fmt.Errorf("HTTP 429: %w", v2.ErrRateLimited)
	case req.Detail && resp.StatusCode == http.StatusNotFound:
		return res, fmt.Errorf("HTTP 404: %w", v2.ErrTorrentNotFound)
	case resp.StatusCode < 200 || resp.StatusCode >= 300:
		if msg != "" {
			return res, fmt.Errorf("%w: %s", &v2.HTTPStatusError{Code: resp.StatusCode}, msg)
		}
		return res, &v2.HTTPStatusError{Code: resp.StatusCode}
	case envErr != nil:
		return res, fmt.Errorf("%w: 实验室接口回的不是 JSON", v2.ErrParseError)
	case env.Code.String() != "0":
		return res, fmt.Errorf("猪猪实验室接口出错（code=%s）%s", env.Code.String(), piggoMsgSuffix(msg))
	}
	res.Data = env.Data
	return res, nil
}

func piggoMsgSuffix(msg string) string {
	if msg == "" {
		return ""
	}
	return "：" + msg
}

// piggoNoticeGate 报告 403 是不是必读公告没读（data.code 是 notice_unread）。
func piggoNoticeGate(data json.RawMessage) bool {
	var gate struct {
		Code string `json:"code"`
	}
	return len(data) > 0 && json.Unmarshal(data, &gate) == nil && gate.Code == "notice_unread"
}

// piggoOptional 是实验室接口文档里没有写的字段：给了、类型也对才用（Valid）；没给或为 null 时当作没给，类型对不上时
// 记下 Invalid、同样不用。只丢掉这一项，不让整份回包作废（搜索、详情、用户信息照样能用）。
type piggoOptional[T any] struct {
	Value   T
	Valid   bool
	Invalid bool
}

func (o *piggoOptional[T]) UnmarshalJSON(b []byte) error {
	*o = piggoOptional[T]{}
	if bytes.Equal(bytes.TrimSpace(b), []byte("null")) {
		return nil
	}
	var v T
	if err := json.Unmarshal(b, &v); err != nil {
		o.Invalid = true
		return nil
	}
	o.Value, o.Valid = v, true
	return nil
}

// piggoTorrent 是搜索与详情里的种子条目。前面几项是文档示例里有的（2026-11-30 实测也是这些，另有封面、分区、分类、
// 标签编号与 page_url，用不上），照文档的类型读；后面几项是前台接口的同名字段，按 piggoOptional 读：实验室接口实测
// 不返回它们，站点以后补上时给了、类型也对才用。
type piggoTorrent struct {
	ID             int64      `json:"id"`
	Name           string     `json:"name"`
	SmallDescr     string     `json:"small_descr"`
	Size           int64      `json:"size"`
	Media          piggoMedia `json:"media"`
	Seeders        int        `json:"seeders"`
	Leechers       int        `json:"leechers"`
	TimesCompleted int        `json:"times_completed"`
	AddedAt        string     `json:"added_at"`

	// 前台接口（/v1/web）的优惠：sp_state 是优惠编号，前台只收 0 到 7，对应关系按 NexusPHP（1 普通、2 免费、3 2X、4 2X 免费、5 50%、
	// 6 2X 50%、7 30%；前台各编号的名称没有采到），promotion_active 是优惠在不在生效（到期了 sp_state 还留着，
	// 前台显示「已到期，按普通种结算」），
	// promotion.down / promotion.up 是下载、上传的计算倍率（前台按 down 不大于 0 判断免费），promotion_until 是结束时间（空是长期）。
	SPState         piggoOptional[int]            `json:"sp_state"`
	PromotionActive piggoOptional[bool]           `json:"promotion_active"`
	PromotionUntil  piggoOptional[string]         `json:"promotion_until"`
	Promotion       piggoOptional[piggoPromotion] `json:"promotion"`
	// HREffectiveHours 是这个种子生效的 H&R 做种要求（小时，跟随分区或单种设置）；大于 0 是考核种
	HREffectiveHours piggoOptional[float64] `json:"hr_effective_hours"`
}

type piggoMedia struct {
	Douban string `json:"douban"`
	IMDb   string `json:"imdb"`
}

type piggoPromotion struct {
	Down piggoOptional[float64] `json:"down"`
	Up   piggoOptional[float64] `json:"up"`
}

// piggoList 是 /torrents 与 /me/torrents 的 data（另有 page、per_page，搜索还有 total_capped）。
type piggoList[T any] struct {
	Items *[]T `json:"items"`
	Pages int  `json:"pages"`
	Total int  `json:"total"`
}

// piggoSeedingItem 是「我的种子」（/me/torrents）里的一条：做种统计只看体积（字节数）。
type piggoSeedingItem struct {
	Size piggoOptional[int64] `json:"size"`
}

// PrepareSearch 拼 /torrents 的正文：关键词 q（IMDb 编号或链接写进 imdb_id，豆瓣链接写进 douban_id），页码 page（从 1 起），
// 每页 per_page，分类编号 category_id。接口没有按优惠筛选的参数，只看免费时读回来再筛。
func (d *piggoDriver) PrepareSearch(query v2.SearchQuery) (piggoRequest, error) {
	body := map[string]any{}
	kw := strings.TrimSpace(query.Keyword)
	switch {
	case kw == "":
	case piggoIMDbRe.MatchString(kw) || strings.Contains(strings.ToLower(kw), "imdb.com/title/"):
		if id := v2.NormalizeIMDbID(kw); id != "" {
			body["imdb_id"] = id
			break
		}
		body["q"] = piggoTruncate(kw)
	case strings.Contains(strings.ToLower(kw), "douban.com/"):
		if id := v2.NormalizeDoubanID(kw); id != "" {
			body["douban_id"] = id
			break
		}
		body["q"] = piggoTruncate(kw)
	default:
		body["q"] = piggoTruncate(kw)
	}
	var cats []int
	for _, c := range strings.Split(query.Category, ",") {
		if c = strings.TrimSpace(c); piggoNumericRe.MatchString(c) {
			if n, err := strconv.Atoi(c); err == nil && n > 0 {
				cats = append(cats, n)
			}
		}
	}
	if len(cats) > 0 {
		body["category_id"] = cats
	}
	page := query.Page
	if page < 1 {
		page = 1
	}
	perPage := query.PageSize
	if perPage <= 0 {
		perPage = piggoSearchPerPage
	}
	body["page"] = page
	body["per_page"] = min(perPage, 100)
	return piggoRequest{Path: "/torrents", Body: body, FreeOnly: query.FreeOnly}, nil
}

func piggoTruncate(s string) string {
	if utf8.RuneCountInString(s) <= piggoMaxQueryRunes {
		return s
	}
	return string([]rune(s)[:piggoMaxQueryRunes])
}

// ParseSearch 读 /torrents 的 data.items。data 里没有 items 时报 ErrParseError，不当成没有结果。
func (d *piggoDriver) ParseSearch(res piggoResponse) ([]v2.TorrentItem, error) {
	list, err := piggoDecodeList[piggoTorrent](res.Data)
	if err != nil {
		return nil, err
	}
	now := d.now()
	items := make([]v2.TorrentItem, 0, len(*list.Items))
	for _, t := range *list.Items {
		item, ok := d.toItem(t, now)
		if !ok {
			continue
		}
		if res.freeOnly && !item.IsFree() {
			continue
		}
		items = append(items, item)
	}
	if len(items) == 0 && len(*list.Items) > 0 && !res.freeOnly {
		return nil, fmt.Errorf("%w: 搜索结果里的种子都没有编号", v2.ErrParseError)
	}
	return items, nil
}

func piggoDecodeList[T any](data json.RawMessage) (piggoList[T], error) {
	var list piggoList[T]
	if err := json.Unmarshal(data, &list); err != nil || list.Items == nil {
		return piggoList[T]{}, fmt.Errorf("%w: 实验室接口回的不是种子列表", v2.ErrParseError)
	}
	return list, nil
}

// toItem 把接口的种子条目换成 TorrentItem；没有编号的条目返回 false。
func (d *piggoDriver) toItem(t piggoTorrent, now time.Time) (v2.TorrentItem, bool) {
	if t.ID <= 0 {
		return v2.TorrentItem{}, false
	}
	id := strconv.FormatInt(t.ID, 10)
	item := v2.TorrentItem{
		ID:            id,
		URL:           d.webURL + "/detail/" + id,
		Title:         strings.TrimSpace(t.Name),
		Subtitle:      strings.TrimSpace(t.SmallDescr),
		SizeBytes:     t.Size,
		Seeders:       t.Seeders,
		Leechers:      t.Leechers,
		Snatched:      t.TimesCompleted,
		SourceSite:    d.siteID,
		DiscountLevel: v2.DiscountNone,
		// 下载走 pt-tools 的代理地址，由服务端带着令牌签发下载地址（见 Download），令牌不随搜索结果下发给浏览器
		DownloadURL: fmt.Sprintf("/api/site/%s/torrent/%s/download", d.siteID, id),
		IMDbID:      v2.NormalizeIMDbID(t.Media.IMDb),
		DoubanID:    v2.NormalizeDoubanID(t.Media.Douban),
	}
	if ts, ok := piggoParseTime(t.AddedAt); ok {
		item.UploadedAt = ts.Unix()
	}
	piggoApplyPromotion(&item, t, now)
	if t.HREffectiveHours.Valid && t.HREffectiveHours.Value > 0 {
		item.HasHR = true
	}
	return item, true
}

// piggoApplyPromotion 按前台接口的优惠字段写优惠：只有 promotion_active 为真才算有优惠（没有这个字段、或者不是布尔值时
// 当作不知道、按普通种算）；级别先看 promotion 的倍率，没有倍率时看 sp_state（只补非免费的级别）。结束时间给了却读不了（不是文本、
// 文本解析不了）时记下，免费按「结束时间未知」处理。
func piggoApplyPromotion(item *v2.TorrentItem, t piggoTorrent, now time.Time) {
	if !t.PromotionActive.Valid || !t.PromotionActive.Value {
		return
	}
	level := v2.DiscountNone
	promo := t.Promotion.Value
	switch {
	case t.Promotion.Valid && promo.Down.Valid:
		up := 1.0
		if promo.Up.Valid {
			up = promo.Up.Value
		}
		level = piggoLevelFromRates(promo.Down.Value, up)
	case t.SPState.Valid:
		level = piggoLevelFromSPState(t.SPState.Value)
	}
	if level == v2.DiscountNone {
		return
	}
	item.DiscountLevel = level
	if t.PromotionUntil.Invalid {
		v2.NoteDiscountTimeUnparsable(item, "promotion_until")
		return
	}
	if until := strings.TrimSpace(t.PromotionUntil.Value); until != "" {
		end, ok := piggoParseTime(until)
		if !ok {
			v2.NoteDiscountTimeUnparsable(item, "promotion_until")
			return
		}
		if !end.After(now) {
			// 结束时间已过而接口还说在生效：按到期算，不当成还有优惠
			item.DiscountLevel = v2.DiscountNone
			return
		}
		item.DiscountEndTime = end
	}
}

// piggoLevelFromRates 按下载、上传倍率定优惠级别（前台按 down 不大于 0 判断免费）。
func piggoLevelFromRates(down, up float64) v2.DiscountLevel {
	twoUp := up >= 2
	switch {
	case down <= 0 && twoUp:
		return v2.Discount2xFree
	case down <= 0:
		return v2.DiscountFree
	case down <= 0.31 && down >= 0.29:
		return v2.DiscountPercent30
	case down <= 0.51 && down >= 0.49 && twoUp:
		return v2.Discount2x50
	case down <= 0.51 && down >= 0.49:
		return v2.DiscountPercent50
	case down <= 0.71 && down >= 0.69:
		return v2.DiscountPercent70
	case twoUp:
		return v2.Discount2xUp
	}
	return v2.DiscountNone
}

// piggoLevelFromSPState 在接口没给倍率时按优惠编号补级别（前台的优惠编号是 0 到 7，各编号的名称没有采到，按 NexusPHP 的
// 编号猜）。只补非免费的级别：编号的含义没有核实，判成免费时要求免费的 RSS 规则和刷流会把普通种、收费种当成免费下载；
// 2（NexusPHP 的免费）不算优惠，4（2X 免费）只算 2X。判免费只看 promotion.down（前台也是这样判断）。
func piggoLevelFromSPState(sp int) v2.DiscountLevel {
	switch sp {
	case 3, 4:
		return v2.Discount2xUp
	case 5:
		return v2.DiscountPercent50
	case 6:
		return v2.Discount2x50
	case 7:
		return v2.DiscountPercent30
	}
	return v2.DiscountNone
}

// piggoParseTime 读接口里的时间：「2026-11-08 12:00:00」按北京时间，后面跟着的「(< 9分钟前)」这类相对时间不看；也认 RFC 3339。
func piggoParseTime(s string) (time.Time, bool) {
	s = strings.TrimSpace(s)
	if s == "" {
		return time.Time{}, false
	}
	if m := piggoTimeRe.FindString(s); m != "" {
		t, err := v2.ParseTimeInCST(piggoTimeLayout, m)
		return t, err == nil
	}
	t, err := time.Parse(time.RFC3339, s)
	return t, err == nil
}

// piggoTorrentID 检查种子编号：猪猪的是数字。
func piggoTorrentID(torrentID string) (string, error) {
	id := strings.TrimSpace(torrentID)
	if !piggoNumericRe.MatchString(id) {
		return "", fmt.Errorf("%w: %q", v2.ErrInvalidTorrentID, torrentID)
	}
	return id, nil
}

// piggoTorrentIDFromLink 从 RSS 条目或别的入口给的链接里取种子编号：/detail/{id}、/torrents/{id}、
// /v1/web/torrents/{id}/dl/{令牌}，以及带 id= 的旧链接（details.php?id=，推送前重新验证资格时也这样拼）。认不出时为空串。
func piggoTorrentIDFromLink(link string) string {
	link = strings.TrimSpace(link)
	if link == "" {
		return ""
	}
	u, err := url.Parse(link)
	if err != nil {
		return ""
	}
	if m := piggoLinkIDRe.FindStringSubmatch(u.EscapedPath()); m != nil {
		return m[1]
	}
	if id := u.Query().Get("id"); piggoNumericRe.MatchString(id) {
		return id
	}
	return ""
}

// GetTorrentDetail 用 /torrents/{id} 读一个种子（RSS 取详情、推送前核对免费）。编号先从链接取，取不到时用 guid。
// 种子不存在或看不见时报 ErrTorrentNotFound。
func (d *piggoDriver) GetTorrentDetail(ctx context.Context, guid, link, _ string) (*v2.TorrentItem, error) {
	id := piggoTorrentIDFromLink(link)
	if id == "" {
		if g := strings.TrimSpace(guid); piggoNumericRe.MatchString(g) {
			id = g
		} else {
			id = piggoTorrentIDFromLink(g)
		}
	}
	if id == "" {
		// 错误里不带链接：RSS 链接可能带着密钥
		return nil, fmt.Errorf("%w: %w: 认不出种子编号", v2.ErrTorrentDetailUnavailable, v2.ErrInvalidTorrentID)
	}
	res, err := d.Execute(ctx, piggoRequest{Path: "/torrents/" + id, Detail: true})
	if err != nil {
		if errors.Is(err, v2.ErrTorrentNotFound) {
			return nil, fmt.Errorf("猪猪详情返回 HTTP 404: %w: %w", v2.ErrTorrentDetailUnavailable, v2.ErrTorrentNotFound)
		}
		return nil, fmt.Errorf("取种子详情: %w", err)
	}
	var t piggoTorrent
	if err := json.Unmarshal(res.Data, &t); err != nil {
		return nil, fmt.Errorf("%w: %w: 详情不是种子条目", v2.ErrTorrentDetailUnavailable, v2.ErrParseError)
	}
	now := d.now()
	item, ok := d.toItem(t, now)
	if !ok {
		return nil, fmt.Errorf("%w: %w: 详情里没有种子编号", v2.ErrTorrentDetailUnavailable, v2.ErrParseError)
	}
	// RSS 的过滤规则与过滤规则测试按 GetSubTitle（读 Tags）匹配副标题：和 M-Team 的详情一样把副标题放进 Tags
	if item.Subtitle != "" {
		item.Tags = []string{item.Subtitle}
	}
	item.FetchedAt = now.UTC()
	return &item, nil
}

// PrepareDownload 是按编号下载的第一步：签发下载地址（/torrents/{id}/download-link）。
func (d *piggoDriver) PrepareDownload(torrentID string) (piggoRequest, error) {
	id, err := piggoTorrentID(torrentID)
	if err != nil {
		return piggoRequest{}, err
	}
	return piggoRequest{Path: "/torrents/" + id + "/download-link", Detail: true}, nil
}

func (d *piggoDriver) ParseDownload(res piggoResponse) ([]byte, error) {
	return d.ParseDownloadContext(context.Background(), res)
}

// ParseDownloadContext 读签发的下载地址（data.url），用普通 GET 下载种子文件（不带令牌）。下回来的不是种子文件时报错（见 v2.CheckTorrentFile）。
func (d *piggoDriver) ParseDownloadContext(ctx context.Context, res piggoResponse) ([]byte, error) {
	var link struct {
		URL string `json:"url"`
	}
	if err := json.Unmarshal(res.Data, &link); err != nil || strings.TrimSpace(link.URL) == "" {
		return nil, errPigGoNoDownload
	}
	target, err := d.downloadTarget(link.URL)
	if err != nil {
		return nil, err
	}
	resp, err := d.httpClient.DoRequest(ctx, http.MethodGet, target, nil, map[string]string{
		"Accept": "application/x-bittorrent,*/*",
	})
	if err != nil {
		// 传输层错误会带出完整地址：地址整段都当凭证，只留主机与种子编号
		return nil, fmt.Errorf("下载种子文件: %w", piggoRedactURLs(err))
	}
	switch {
	case resp.StatusCode == http.StatusNotFound:
		return nil, fmt.Errorf("下载种子文件: HTTP 404: %w", v2.ErrTorrentNotFound)
	case resp.StatusCode == http.StatusTooManyRequests:
		return nil, fmt.Errorf("下载种子文件: HTTP 429: %w", v2.ErrRateLimited)
	case resp.StatusCode != http.StatusOK:
		return nil, fmt.Errorf("下载种子文件: %w", &v2.HTTPStatusError{Code: resp.StatusCode})
	}
	if err := v2.CheckTorrentFile(resp.Body); err != nil {
		return nil, err
	}
	return resp.Body, nil
}

// Download 按种子编号下载（搜索结果、RSS 重新下载、辅种、qB 兼容入口都只给编号）：先签发下载地址，再下载种子文件。
// BaseSite 下载时交给它，一时的错误（网络、5xx）由 BaseSite 按退避重试整个过程。
func (d *piggoDriver) Download(ctx context.Context, torrentID string) ([]byte, error) {
	req, err := d.PrepareDownload(torrentID)
	if err != nil {
		return nil, err
	}
	res, err := d.Execute(ctx, req)
	if err != nil {
		return nil, fmt.Errorf("签发下载地址: %w", err)
	}
	return d.ParseDownloadContext(ctx, res)
}

// downloadTarget 检查签发的下载地址：只认 http(s)，主机要是站点自己的（接口与网页的主机，或 piggo.me 下的子域名），
// 不是时不去请求。地址整段都是凭证（路径里的下载令牌，可能还有查询参数），错误文本里用 piggoRedactURLs 隐去。
func (d *piggoDriver) downloadTarget(raw string) (string, error) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Hostname() == "" {
		return "", fmt.Errorf("%w: 下载地址不对", errPigGoNoDownload)
	}
	host := strings.ToLower(u.Hostname())
	if !d.siteHost(host) {
		return "", fmt.Errorf("%w: 下载地址不在站点的域名上（%s），不去请求", errPigGoNoDownload, host)
	}
	return u.String(), nil
}

func (d *piggoDriver) siteHost(host string) bool {
	for _, raw := range []string{d.baseURL, d.webURL} {
		u, err := url.Parse(raw)
		if err != nil || u.Hostname() == "" {
			continue
		}
		h := strings.ToLower(u.Hostname())
		if host == h || strings.HasSuffix(host, "."+h) {
			return true
		}
	}
	return false
}

// piggoRedactURLs 把错误文本里的每个地址都换成 piggoSafeURL 的样子（跳转以后的地址也一样），原错误链保留
// （errors.Is 照样可用）。
func piggoRedactURLs(err error) error {
	if err == nil || !piggoURLRe.MatchString(err.Error()) {
		return err
	}
	return &piggoURLRedactedError{err: err}
}

type piggoURLRedactedError struct{ err error }

func (e *piggoURLRedactedError) Error() string {
	return piggoURLRe.ReplaceAllStringFunc(e.err.Error(), piggoSafeURL)
}

func (e *piggoURLRedactedError) Unwrap() error { return e.err }

// piggoSafeURL 是地址脱敏以后的样子：只留协议、主机和种子编号以前的路径（如 …/v1/web/torrents/{id}），后面的路径
// （下载令牌）、查询参数与锚点换成 ***；认不出种子编号时路径整段换成 ***。
func piggoSafeURL(raw string) string {
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" {
		return "***"
	}
	path := u.EscapedPath()
	keep := ""
	if loc := piggoLinkIDRe.FindStringSubmatchIndex(path); loc != nil {
		keep = path[:loc[3]]
	}
	safe := u.Scheme + "://" + u.Host + keep
	if rest := strings.TrimPrefix(path, keep); (rest != "" && rest != "/") || u.RawQuery != "" || u.Fragment != "" {
		safe += "/***"
	}
	return safe
}

// piggoMe 是 /me 的 data。user 里 id、username、class、stats.bonus/uploaded/downloaded 是文档示例里有的；别的字段文档
// 示例里没有，2026-11-30 实测都有（加入时间、最近访问，stats 里的实际上传下载、分享率、做种积分、每小时的饲料与积分、
// 做种与下载数），按 piggoOptional、piggoSize、piggoRatio 读，类型对不上时当作没给。user 里的 email、ip、location
// 是隐私字段，这里不声明、不读。
type piggoMe struct {
	User *struct {
		ID       int64  `json:"id"`
		Username string `json:"username"`
		Class    *struct {
			ID   int    `json:"id"`
			Name string `json:"name"`
		} `json:"class"`
		Stats *struct {
			Bonus      *float64  `json:"bonus"`
			Uploaded   piggoSize `json:"uploaded"`
			Downloaded piggoSize `json:"downloaded"`
			// 以下文档示例里没有，体积按 piggoSize 读，分享率是数字或文本（见 piggoRatio），别的按 piggoOptional 读：
			// 类型对不上时当作没给
			TrueUploaded      piggoSize              `json:"true_uploaded"`
			TrueDownloaded    piggoSize              `json:"true_downloaded"`
			Ratio             json.RawMessage        `json:"ratio"`
			SeedPoints        piggoOptional[float64] `json:"seed_points"`
			SeedbonusPerHour  piggoOptional[float64] `json:"seedbonus_per_hour"`
			SeedPointsPerHour piggoOptional[float64] `json:"seed_points_per_hour"`
			Seeding           piggoOptional[float64] `json:"seeding"`
			Leeching          piggoOptional[float64] `json:"leeching"`
		} `json:"stats"`
		// 以下文档示例里没有：加入时间与最近访问（前台写成「2026-11-30 10:52:00 (< 9分钟前)」），不是文本时当作没给
		CreatedAt  piggoOptional[string] `json:"created_at"`
		LastAccess piggoOptional[string] `json:"last_access"`
	} `json:"user"`
}

// piggoSize 是 /me 里的体积：写成「1.00 GB」这样的文本（文档与实测都是），也认字节数。没给、为 null、写法认不出或类型
// 对不上时 Set 为 false（不报错，不让整份回包作废）：上传下载认不出时 GetUserInfo 按部分结果交回，不把 0 当成真实统计。
type piggoSize struct {
	Bytes int64
	Set   bool
}

func (s *piggoSize) UnmarshalJSON(b []byte) error {
	*s = piggoSize{}
	var text string
	if json.Unmarshal(b, &text) == nil {
		s.Bytes, s.Set = piggoParseSize(text)
		return nil
	}
	var n float64
	if json.Unmarshal(b, &n) == nil && n >= 0 {
		s.Bytes, s.Set = int64(n), true
	}
	return nil
}

// piggoParseSize 读「1.00 GB」「999.99 GB」「9.99 TB」这类体积，按 1024 进位（NexusPHP 的写法，GB 即 GiB）。
func piggoParseSize(text string) (int64, bool) {
	m := piggoSizeRe.FindStringSubmatch(strings.TrimSpace(text))
	if m == nil {
		return 0, false
	}
	v, err := strconv.ParseFloat(strings.ReplaceAll(m[1], ",", ""), 64)
	if err != nil {
		return 0, false
	}
	if unit := strings.ToUpper(m[2]); unit != "" {
		for range strings.Index("KMGTPE", unit) + 1 {
			v *= 1024
		}
	}
	return int64(v), true
}

// piggoRatio 读分享率：数字或「1.234」这类文本；「Inf.」「∞」是无穷（记成 v2.InfiniteRatio）。认不出时 ok 为 false。
func piggoRatio(raw json.RawMessage) (float64, bool) {
	text := strings.TrimSpace(string(raw))
	if text == "" || text == "null" {
		return 0, false
	}
	if text[0] == '"' {
		if err := json.Unmarshal(raw, &text); err != nil {
			return 0, false
		}
	}
	text = strings.TrimSpace(strings.ReplaceAll(text, ",", ""))
	switch strings.ToLower(strings.TrimSuffix(text, ".")) {
	case "inf", "∞", "infinity":
		return v2.InfiniteRatio, true
	}
	v, err := strconv.ParseFloat(text, 64)
	return v, err == nil
}

// GetUserInfo 先取 /me（用户编号、用户名、等级、上传下载与饲料），再读「我的种子」里正在做种的那些（/me/torrents，kind=seeding）
// 算做种数与做种体积。缺的统计按部分结果（*v2.PartialUserInfoError）交回，保存时沿用上一次的、没有上一次的不保存：
// /me 里没有上传下载（或写法认不出）时缺上传、下载与分享率，没有饲料时缺饲料；做种列表一时没取到（限流、网络错误）时
// 缺做种数与体积，没读完、有种子没给体积时缺体积。
func (d *piggoDriver) GetUserInfo(ctx context.Context) (v2.UserInfo, error) {
	res, err := d.Execute(ctx, piggoRequest{Path: "/me"})
	if err != nil {
		return v2.UserInfo{}, fmt.Errorf("取当前用户: %w", err)
	}
	var me piggoMe
	if jerr := json.Unmarshal(res.Data, &me); jerr != nil || me.User == nil || me.User.ID <= 0 || strings.TrimSpace(me.User.Username) == "" {
		return v2.UserInfo{}, fmt.Errorf("%w: 实验室接口 /me 里没有用户编号与用户名", v2.ErrParseError)
	}
	u := me.User
	info := v2.UserInfo{
		Site:     d.siteID,
		UserID:   strconv.FormatInt(u.ID, 10),
		Username: strings.TrimSpace(u.Username),
	}
	if u.Class != nil && strings.TrimSpace(u.Class.Name) != "" {
		info.LevelName = strings.TrimSpace(u.Class.Name)
		info.Rank = info.LevelName
		info.LevelID = u.Class.ID
	}
	ratioKnown := false
	if st := u.Stats; st != nil {
		info.Uploaded, info.Downloaded = st.Uploaded.Bytes, st.Downloaded.Bytes
		info.TrueUploaded, info.TrueDownloaded = st.TrueUploaded.Bytes, st.TrueDownloaded.Bytes
		if st.Bonus != nil {
			info.Bonus = *st.Bonus
		}
		info.SeedingBonus = st.SeedPoints.Value
		info.BonusPerHour = st.SeedbonusPerHour.Value
		info.SeedingBonusPerHour = st.SeedPointsPerHour.Value
		if st.Seeding.Valid {
			info.Seeding = int(st.Seeding.Value)
			info.SeederCount = info.Seeding
		}
		if st.Leeching.Valid {
			info.Leeching = int(st.Leeching.Value)
			info.LeecherCount = info.Leeching
		}
		info.Ratio, ratioKnown = piggoRatio(st.Ratio)
	}
	if !ratioKnown {
		switch {
		case info.Downloaded > 0:
			info.Ratio = float64(info.Uploaded) / float64(info.Downloaded)
		case info.Uploaded > 0:
			info.Ratio = v2.InfiniteRatio
		}
	}
	if t, ok := piggoParseTime(u.CreatedAt.Value); ok {
		info.JoinDate = t.Unix()
	}
	// 最近访问是站点自己记的时间；接口没给时留 0，登录探测按解析失败报，不拿这次探测的时间顶替
	if t, ok := piggoParseTime(u.LastAccess.Value); ok {
		info.LastAccess = t.Unix()
	}

	var missing []string
	var reason error
	if st := u.Stats; st == nil || !st.Uploaded.Set || !st.Downloaded.Set {
		// 上传下载缺一个也整组不用（分享率跟着它们）
		missing, reason = append(missing, "uploaded", "downloaded", "ratio"), errPigGoNoTraffic
	}
	if u.Stats == nil || u.Stats.Bonus == nil {
		missing = append(missing, "bonus")
		if reason == nil {
			reason = errPigGoNoBonus
		}
	}

	count, size, err := d.seedingStats(ctx)
	switch {
	case errors.Is(err, v2.ErrInvalidCredentials) || errors.Is(err, errPigGoNoticeUnread):
		return v2.UserInfo{}, err
	case errors.Is(err, errPigGoSeedingTruncated), errors.Is(err, errPigGoSeedingSizeUnknown):
		// 做种数是接口给的总数；体积不全（只加了前几页、有种子没给体积），不当成做种体积
		info.Seeding, info.SeederCount = count, count
		missing = append(missing, "seederSize")
	case err != nil:
		missing = append(missing, "seeding", "seederSize")
	default:
		info.Seeding, info.SeederCount, info.SeederSize = count, count, size
	}
	if len(missing) > 0 {
		if reason == nil {
			reason = err
		}
		return info, &v2.PartialUserInfoError{Missing: missing, Err: reason}
	}
	return info, nil
}

// seedingStats 读「我的种子」里正在做种的种子（kind=seeding），返回总数与体积之和。最多读 piggoSeedingMaxPages 页，
// 没读完时返回总数与 errPigGoSeedingTruncated，有种子没给体积时返回总数与 errPigGoSeedingSizeUnknown（这两种体积不全，
// 不能当成做种体积）。
func (d *piggoDriver) seedingStats(ctx context.Context) (int, int64, error) {
	var size int64
	sizeKnown := true
	for page := 1; ; page++ {
		if page > 1 {
			if err := piggoPause(ctx); err != nil {
				return 0, 0, err
			}
		}
		res, err := d.Execute(ctx, piggoRequest{Path: "/me/torrents", Body: map[string]any{
			"kind": "seeding", "page": page, "per_page": piggoSeedingPerPage,
		}})
		if err != nil {
			return 0, 0, fmt.Errorf("读做种列表第 %d 页: %w", page, err)
		}
		list, err := piggoDecodeList[piggoSeedingItem](res.Data)
		if err != nil {
			return 0, 0, fmt.Errorf("读做种列表第 %d 页: %w", page, err)
		}
		for _, it := range *list.Items {
			if !it.Size.Valid || it.Size.Value < 0 {
				sizeKnown = false
				continue
			}
			size += it.Size.Value
		}
		if len(*list.Items) == 0 || page >= list.Pages {
			total := list.Total
			if total == 0 && page == 1 {
				total = len(*list.Items)
			}
			if !sizeKnown {
				return total, 0, errPigGoSeedingSizeUnknown
			}
			return total, size, nil
		}
		if page >= piggoSeedingMaxPages {
			return list.Total, 0, errPigGoSeedingTruncated
		}
	}
}

func piggoPause(ctx context.Context) error {
	if piggoPageDelay <= 0 {
		return ctx.Err()
	}
	t := time.NewTimer(piggoPageDelay)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}
