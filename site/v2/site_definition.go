package v2

import (
	"fmt"
	"net/url"
	"regexp"
	"strings"
	"time"
)

// idPattern enforces lowercase alphanumeric IDs with hyphens/underscores
var idPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]*$`)

// timezonePattern validates timezone offset format like "+0800" or "-0500"
var timezonePattern = regexp.MustCompile(`^[+-]\d{4}$`)

// sizePattern validates size strings like "200GB", "1.5TB", "1TB"
var sizePattern = regexp.MustCompile(`(?i)^[\d.]+\s*[KMGTP]?i?B$`)

// intervalPattern validates ISO 8601 duration like "P5W", "P10W"
var intervalPattern = regexp.MustCompile(`^P\d+[DWMY]$`)

// ValidationError contains structured validation error information
type ValidationError struct {
	SiteID string
	Schema string
	Field  string
	Rule   string
	Detail string
}

func (e *ValidationError) Error() string {
	return fmt.Sprintf("site=%q schema=%s field=%s rule=%s: %s", e.SiteID, e.Schema, e.Field, e.Rule, e.Detail)
}

// ValidationErrors collects multiple validation errors
type ValidationErrors []*ValidationError

func (errs ValidationErrors) Error() string {
	if len(errs) == 0 {
		return ""
	}
	var b strings.Builder
	for i, e := range errs {
		if i > 0 {
			b.WriteString("\n")
		}
		b.WriteString(e.Error())
	}
	return b.String()
}

// Validate checks the SiteDefinition for completeness and correctness.
// Returns nil if valid, or ValidationErrors containing all issues found.
func (d *SiteDefinition) Validate() error {
	var errs ValidationErrors

	addErr := func(field, rule, detail string) {
		errs = append(errs, &ValidationError{
			SiteID: d.ID,
			Schema: string(d.Schema),
			Field:  field,
			Rule:   rule,
			Detail: detail,
		})
	}

	// === Universal rules ===

	if d.ID == "" {
		addErr("ID", "Required", "must not be empty")
	} else {
		if len(d.ID) > 50 {
			addErr("ID", "MaxLength", "must be ≤ 50 characters")
		}
		if !idPattern.MatchString(d.ID) {
			addErr("ID", "Format", "must be lowercase alphanumeric with hyphens/underscores (e.g., \"hdsky\", \"1ptba\", \"my-site\")")
		}
	}

	if d.Name == "" {
		addErr("Name", "Required", "must not be empty")
	}

	if !d.Schema.IsValid() {
		addErr("Schema", "InvalidValue", fmt.Sprintf("%q is not a valid schema; valid values: NexusPHP, mTorrent, Unit3D, Gazelle, HDDolby, Rousi, IPTorrents, FireFly, PigGo, TTG, TorrentLeech", d.Schema))
	}

	if len(d.URLs) == 0 {
		addErr("URLs", "Required", "must have at least one URL")
	} else {
		for i, u := range d.URLs {
			if err := validateURL(u); err != nil {
				addErr(fmt.Sprintf("URLs[%d]", i), "InvalidURL", fmt.Sprintf("%q: %s", u, err))
			}
		}
	}

	for i, u := range d.LegacyURLs {
		if err := validateURL(u); err != nil {
			addErr(fmt.Sprintf("LegacyURLs[%d]", i), "InvalidURL", fmt.Sprintf("%q: %s", u, err))
		}
	}

	if d.FaviconURL != "" {
		if err := validateURL(d.FaviconURL); err != nil {
			addErr("FaviconURL", "InvalidURL", fmt.Sprintf("%q: %s", d.FaviconURL, err))
		}
	}

	if d.AuthMethod != "" && !d.AuthMethod.IsValid() {
		addErr("AuthMethod", "InvalidValue", fmt.Sprintf("%q is not a valid auth method", d.AuthMethod))
	}

	if d.RateLimit < 0 {
		addErr("RateLimit", "InvalidValue", "must be ≥ 0")
	}

	if d.RateBurst < 0 {
		addErr("RateBurst", "InvalidValue", "must be ≥ 0")
	}

	if d.SearchInterval < 0 {
		addErr("SearchInterval", "InvalidValue", "must be ≥ 0")
	}

	if d.TimezoneOffset != "" && !timezonePattern.MatchString(d.TimezoneOffset) {
		addErr("TimezoneOffset", "Format", fmt.Sprintf("%q must match format like \"+0800\" or \"-0500\"", d.TimezoneOffset))
	}

	if d.Unavailable && d.UnavailableReason == "" {
		addErr("UnavailableReason", "Required", "must provide a reason when site is marked unavailable")
	}

	if p := d.PromotionAJAX; p != nil {
		if d.Schema != SchemaNexusPHP {
			addErr("PromotionAJAX", "SchemaUnsupported", "only the NexusPHP driver fills promotion placeholders")
		}
		if !strings.HasPrefix(p.Path, "/") {
			addErr("PromotionAJAX.Path", "Format", fmt.Sprintf("%q must be a site path starting with \"/\"", p.Path))
		}
	}

	if r := d.NexusRoutes; r != nil {
		if d.Schema != SchemaNexusPHP {
			addErr("NexusRoutes", "SchemaUnsupported", "only the NexusPHP driver uses NexusRoutes")
		}
		if r.DetailPath != "" && (!strings.HasPrefix(r.DetailPath, "/") || strings.Count(r.DetailPath, "{id}") != 1 || strings.Contains(r.DetailPath, "?")) {
			addErr("NexusRoutes.DetailPath", "Format", fmt.Sprintf("%q must be a site path with exactly one {id} and no query", r.DetailPath))
		}
		for name, path := range map[string]string{
			"DownloadPath": r.DownloadPath, "SeedingListPath": r.SeedingListPath,
		} {
			if path != "" && (!strings.HasPrefix(path, "/") || strings.Contains(path, "?")) {
				addErr("NexusRoutes."+name, "Format", fmt.Sprintf("%q must be a site path starting with \"/\" and no query", path))
			}
		}
	}
	if d.BrushList != nil {
		d.validateBrushList(addErr)
	}

	// === Schema-specific rules ===
	if d.Schema.IsValid() {
		d.validateSchemaSpecific(addErr)
	}

	// === UserInfo internal consistency ===
	if d.UserInfo != nil {
		d.validateUserInfo(addErr)
	}

	// === HRSeedTimeRules validation ===
	if len(d.HRSeedTimeRules) > 0 {
		d.validateHRSeedTimeRules(addErr)
	}

	// === LevelRequirements validation ===
	if len(d.LevelRequirements) > 0 {
		d.validateLevelRequirements(addErr)
	}

	if len(errs) > 0 {
		return errs
	}
	return nil
}

// validateSchemaSpecific validates schema-dependent requirements
func (d *SiteDefinition) validateSchemaSpecific(addErr func(field, rule, detail string)) {
	switch d.Schema {
	case SchemaNexusPHP:
		if d.Selectors == nil {
			addErr("Selectors", "SchemaRequired", "NexusPHP schema requires Selectors for search page parsing")
		} else {
			if d.Selectors.TableRows == "" {
				addErr("Selectors.TableRows", "SchemaRequired", "NexusPHP schema requires TableRows selector")
			}
			if d.Selectors.Title == "" {
				addErr("Selectors.Title", "SchemaRequired", "NexusPHP schema requires Title selector")
			}
			if d.Selectors.TitleLink == "" {
				addErr("Selectors.TitleLink", "SchemaRequired", "NexusPHP schema requires TitleLink selector")
			}
		}
		if d.UserInfo == nil {
			addErr("UserInfo", "SchemaRequired", "NexusPHP schema requires UserInfo config for user data fetching")
		}

	case SchemaMTorrent:
		if d.UserInfo == nil {
			addErr("UserInfo", "SchemaRequired", "mTorrent schema requires UserInfo config with API process steps")
		}

	case SchemaHDDolby:
		if d.AuthMethod != "" && d.AuthMethod != AuthMethodCookieAndAPIKey {
			addErr("AuthMethod", "SchemaRequired", fmt.Sprintf("HDDolby schema requires AuthMethod=%q, got %q", AuthMethodCookieAndAPIKey, d.AuthMethod))
		}

	case SchemaRousi:
		if d.CreateDriver == nil {
			addErr("CreateDriver", "SchemaRequired", "Rousi schema requires a custom CreateDriver function")
		}

	case SchemaIPTorrents:
		// 没有按架构注册的通用驱动：站点定义自己给驱动
		if d.CreateDriver == nil {
			addErr("CreateDriver", "SchemaRequired", "IPTorrents schema requires a custom CreateDriver function")
		}

	case SchemaFireFly:
		// 同上：FireFly 只有 Star-space 一个站点在用，驱动在站点定义里
		if d.CreateDriver == nil {
			addErr("CreateDriver", "SchemaRequired", "FireFly schema requires a custom CreateDriver function")
		}

	case SchemaPigGo:
		// 同上：猪猪的实验室接口只有这一个站点用，驱动在站点定义里
		if d.CreateDriver == nil {
			addErr("CreateDriver", "SchemaRequired", "PigGo schema requires a custom CreateDriver function")
		}

	case SchemaTTG:
		// 同上：TTG 的程序只有这一个站点用，驱动在站点定义里
		if d.CreateDriver == nil {
			addErr("CreateDriver", "SchemaRequired", "TTG schema requires a custom CreateDriver function")
		}

	case SchemaTorrentLeech:
		// 同上：TorrentLeech 的程序只有这一个站点用，驱动在站点定义里
		if d.CreateDriver == nil {
			addErr("CreateDriver", "SchemaRequired", "TorrentLeech schema requires a custom CreateDriver function")
		}
	}
}

// validateUserInfo checks UserInfo internal consistency
func (d *SiteDefinition) validateUserInfo(addErr func(field, rule, detail string)) {
	ui := d.UserInfo

	if len(ui.Process) == 0 {
		addErr("UserInfo.Process", "Required", "must have at least one process step")
		return
	}

	allProcessFields := make(map[string]bool)
	collectedFields := make(map[string]bool)

	for i, proc := range ui.Process {
		prefix := fmt.Sprintf("UserInfo.Process[%d]", i)

		if proc.RequestConfig.URL == "" {
			addErr(prefix+".RequestConfig.URL", "Required", "must not be empty")
		}

		if len(proc.Fields) == 0 {
			addErr(prefix+".Fields", "Required", "must have at least one field")
		}

		for assertField, assertRef := range proc.Assertion {
			// assertRef format: "params.<fieldName>" → field must be collected in an earlier step
			if _, ok := strings.CutPrefix(assertRef, "params."); ok {
				refField := strings.TrimPrefix(assertRef, "params.")
				if !collectedFields[refField] {
					addErr(prefix+".Assertion", "InvalidReference",
						fmt.Sprintf("assertion %q references field %q via %q, but it has not been collected in a previous process step",
							assertField, refField, assertRef))
				}
			}
		}

		for _, field := range proc.Fields {
			allProcessFields[field] = true
			collectedFields[field] = true
		}
	}

	// Check that every field referenced in Process has a corresponding Selector
	if len(ui.Selectors) > 0 {
		for field := range allProcessFields {
			if _, ok := ui.Selectors[field]; !ok {
				addErr(fmt.Sprintf("UserInfo.Selectors[%q]", field), "Missing",
					fmt.Sprintf("field %q is referenced in Process but has no selector defined", field))
			}
		}
	} else if len(allProcessFields) > 0 {
		addErr("UserInfo.Selectors", "Required", "Process references fields but no Selectors are defined")
	}

	// Check that each FieldSelector has at least one selector path or a default Text
	for name, sel := range ui.Selectors {
		if len(sel.Selector) == 0 && sel.Text == "" {
			addErr(fmt.Sprintf("UserInfo.Selectors[%q]", name), "NoSelector",
				"must have at least one CSS/JSON selector or a default Text value")
		}
	}
}

// validateLevelRequirements checks LevelRequirements data validity
func (d *SiteDefinition) validateLevelRequirements(addErr func(field, rule, detail string)) {
	seenIDs := make(map[int]string)
	seenNames := make(map[string]bool)

	for i, req := range d.LevelRequirements {
		prefix := fmt.Sprintf("LevelRequirements[%d]", i)

		if req.Name == "" {
			addErr(prefix+".Name", "Required", "level name must not be empty")
		}

		if existing, ok := seenIDs[req.ID]; ok {
			addErr(prefix+".ID", "Duplicate", fmt.Sprintf("level ID %d is already used by %q", req.ID, existing))
		}
		seenIDs[req.ID] = req.Name

		if seenNames[req.Name] {
			addErr(prefix+".Name", "Duplicate", fmt.Sprintf("level name %q is already used", req.Name))
		}
		seenNames[req.Name] = true

		if req.Downloaded != "" && !sizePattern.MatchString(req.Downloaded) {
			addErr(prefix+".Downloaded", "Format", fmt.Sprintf("%q is not a valid size string (expected format: \"200GB\", \"1.5TB\")", req.Downloaded))
		}
		if req.Uploaded != "" && !sizePattern.MatchString(req.Uploaded) {
			addErr(prefix+".Uploaded", "Format", fmt.Sprintf("%q is not a valid size string (expected format: \"200GB\", \"1.5TB\")", req.Uploaded))
		}
		if req.SeedingSize != "" && !sizePattern.MatchString(req.SeedingSize) {
			addErr(prefix+".SeedingSize", "Format", fmt.Sprintf("%q is not a valid size string (expected format: \"200GB\", \"1.5TB\")", req.SeedingSize))
		}

		if req.Interval != "" && !intervalPattern.MatchString(req.Interval) {
			addErr(prefix+".Interval", "Format", fmt.Sprintf("%q is not a valid ISO 8601 duration (expected format: \"P5W\", \"P10W\")", req.Interval))
		}

		if req.Ratio < 0 {
			addErr(prefix+".Ratio", "InvalidValue", "ratio must be ≥ 0")
		}

		for j, alt := range req.Alternative {
			altPrefix := fmt.Sprintf("%s.Alternative[%d]", prefix, j)
			if alt.Downloaded != "" && !sizePattern.MatchString(alt.Downloaded) {
				addErr(altPrefix+".Downloaded", "Format", fmt.Sprintf("%q is not a valid size string", alt.Downloaded))
			}
		}
	}
}

// validateHRSeedTimeRules checks HRSeedTimeRules for consistency
func (d *SiteDefinition) validateHRSeedTimeRules(addErr func(field, rule, detail string)) {
	if !d.HREnabled {
		addErr("HRSeedTimeRules", "Consistency", "HRSeedTimeRules defined but HREnabled is false")
	}
	for i, r := range d.HRSeedTimeRules {
		prefix := fmt.Sprintf("HRSeedTimeRules[%d]", i)
		if r.SeedTimeH <= 0 {
			addErr(prefix+".SeedTimeH", "InvalidValue", "must be > 0")
		}
		if r.MinSizeGB < 0 {
			addErr(prefix+".MinSizeGB", "InvalidValue", "must be >= 0")
		}
		if r.MaxSizeGB < 0 {
			addErr(prefix+".MaxSizeGB", "InvalidValue", "must be >= 0")
		}
		if r.MaxSizeGB > 0 && r.MaxSizeGB <= r.MinSizeGB {
			addErr(prefix, "InvalidRange", fmt.Sprintf("MaxSizeGB (%.1f) must be > MinSizeGB (%.1f)", r.MaxSizeGB, r.MinSizeGB))
		}
	}
}

// validateURL checks that a URL is well-formed with http(s) scheme and host
func validateURL(rawURL string) error {
	parsed, err := url.Parse(rawURL)
	if err != nil {
		return fmt.Errorf("failed to parse: %w", err)
	}
	if parsed.Scheme == "" || parsed.Host == "" {
		return fmt.Errorf("must have scheme and host (e.g., \"https://example.com/\")")
	}
	if parsed.Scheme != "http" && parsed.Scheme != "https" {
		return fmt.Errorf("scheme must be http or https, got %q", parsed.Scheme)
	}
	return nil
}

type SiteDefinition struct {
	ID          string   `json:"id"`
	Name        string   `json:"name"`
	Aka         []string `json:"aka,omitempty"`
	Description string   `json:"description,omitempty"`
	Schema      Schema   `json:"schema"`
	URLs        []string `json:"urls"`
	WebURL      string   `json:"webUrl,omitempty"`
	LegacyURLs  []string `json:"legacyUrls,omitempty"`
	// TrackerHosts 是 tracker 用的主机名或可注册域，只在它们与站点地址的可注册域不同时才需要写。
	TrackerHosts      []string      `json:"trackerHosts,omitempty"`
	FaviconURL        string        `json:"faviconUrl,omitempty"`
	Unavailable       bool          `json:"unavailable,omitempty"`
	UnavailableReason string        `json:"unavailableReason,omitempty"`
	AuthMethod        AuthMethod    `json:"authMethod,omitempty"`
	RateLimit         float64       `json:"rateLimit,omitempty"`
	RateBurst         int           `json:"rateBurst,omitempty"`
	RateWindow        time.Duration `json:"-"`
	RateWindowLimit   int           `json:"rateWindowLimit,omitempty"`
	// SearchInterval 是站点要求的两次搜索（打开种子列表或搜索）的最短间隔：同一个站点实例的每一次搜索按它排队，
	// 轮到的时刻超出调用方的时限时不发请求（见 search_gate.go）。只在站点自己限制搜索频率时写（HDSky 60 秒一次，写 61 秒）；0 是不限
	SearchInterval  time.Duration    `json:"-"`
	HREnabled       bool             `json:"hrEnabled,omitempty"`
	HRSeedTimeHours int              `json:"hrSeedTimeHours,omitempty"`
	HRSeedTimeRules []HRSeedTimeRule `json:"hrSeedTimeRules,omitempty"`

	// HRCalcSeedTime is an optional custom function that calculates the required
	// HR seed time (in hours) for a torrent based on its size in bytes.
	// This allows each site to implement its own HR rule logic.
	// If nil, CalcHRSeedTimeH() falls back to HRSeedTimeRules, then HRSeedTimeHours.
	HRCalcSeedTime    func(sizeBytes int64) int `json:"-"`
	TimezoneOffset    string                    `json:"timezoneOffset,omitempty"`
	UserInfo          *UserInfoConfig           `json:"userInfo,omitempty"`
	LevelRequirements []SiteLevelRequirement    `json:"levelRequirements,omitempty"`
	Selectors         *SiteSelectors            `json:"selectors,omitempty"`
	DetailParser      *DetailParserConfig       `json:"detailParser,omitempty"`
	// Attendance 是每日签到配置；为空时 NexusPHP 站点用 DefaultNexusPHPAttendance，其他架构不支持签到。
	Attendance *AttendanceConfig `json:"attendance,omitempty"`

	// ManualCookie 非空表示填入 Cookie 会切换认证模式，只允许在设置中手动配置。
	// 只处理非空的输入，返回可加密保存的部分，错误不得带凭据。其他站点沿用原有同步和保存方式。
	ManualCookie func(raw string) (string, error) `json:"-"`

	// SessionCookies 是站点会续期换发的登录 Cookie（BYR：auth_token 15 分钟过期，过期后站点用 refresh_token 换发一对新的，
	// refresh_token 也换）。写了的 NexusPHP 站点：同一个实例的请求排队发，响应里换了这些 Cookie 就用新值接着请求，
	// 并经 SessionCookieSink 存回站点设置（见 session_cookies.go）。没写的站点照旧只用存着的那组。
	SessionCookies []string `json:"sessionCookies,omitempty"`

	// PromotionAJAX 是优惠状态不在页面里、由页面脚本另取的 NexusPHP 站点（HDWinG）：写了的站点搜索、取详情时
	// 照页面脚本补上优惠图标与结束时间再解析（见 promotion_ajax.go）。没写的站点不受影响。
	PromotionAJAX *PromotionAJAXConfig `json:"promotionAjax,omitempty"`

	// DetailFreeEndFromList：详情页只写「免费」、不写结束时间，结束时间只在种子列表上的站点（PT@KEEPFRDS，#989）。
	// 写了的站点取详情时，免费、没有结束时间的种子到免费列表第一页按 ID 补结束时间（见 free_end_list.go）；
	// 补不到仍是结束时间未知。只对 NexusPHP 驱动有效。
	DetailFreeEndFromList bool `json:"detailFreeEndFromList,omitempty"`

	// BrushList 是核实过的刷流读列表能力：按优惠类型筛选列表的参数、能不能补读第 2 页、两次读列表至少隔多久（见 brush_list.go）。
	// 没写的站点刷流照旧只读第 1 页。
	BrushList *BrushListConfig `json:"brushList,omitempty"`

	// NexusRoutes 是改过地址写法的 NexusPHP 站点（HDCiTY：详情页 /t-<id>、下载 /download、做种列表不带 .php）的地址。
	// 没写的项、没写这一项的站点照上游 NexusPHP 的写法。只对 NexusPHP 驱动与 tracker 地址识别有效。
	NexusRoutes *NexusPHPRoutes `json:"nexusRoutes,omitempty"`

	// CreateDriver is an optional custom driver factory for this site.
	// If nil, the driver is created based on Schema field.
	// This allows sites with unique APIs to provide custom driver logic.
	CreateDriver DriverFactory `json:"-"`
}

// NexusPHPRoutes 是 NexusPHP 站点不同于上游写法的地址（见 SiteDefinition.NexusRoutes）。空的项照上游的写法。
type NexusPHPRoutes struct {
	// DetailPath 是种子详情页的路径，"{id}" 换成种子编号（HDCiTY 是 "/t-{id}"）；空时是 /details.php?id={id}&hit=1。
	// 也按它从列表的标题链接、RSS 的链接与贴进来的种子页地址里认出种子编号
	DetailPath string `json:"detailPath,omitempty"`
	// DownloadPath 是下载地址的路径（HDCiTY 是 "/download"，参数 id 与 cuhash）；空时是 /download.php。
	// 只用来认出贴进来的下载地址（qB 兼容入口、MCP、助手），下载照旧先取详情页再按页面上的链接下
	DownloadPath string `json:"downloadPath,omitempty"`
	// SearchKeyword 是搜索关键字的参数名（HDCiTY 是 iwannaseethis）；空时是 search
	SearchKeyword string `json:"searchKeyword,omitempty"`
	// SearchParams 是搜索时另加的固定参数（HDCiTY 的 notnewword=1：关键字不记进站点的热门搜索）
	SearchParams map[string]string `json:"searchParams,omitempty"`
	// SeedingListPath 是做种列表（个人页「当前做种」由页面脚本另取的那一段）的路径；空时是 /getusertorrentlistajax.php
	SeedingListPath string `json:"seedingListPath,omitempty"`
}

// DetailURLPath 是种子 id 的详情页路径与参数（见 NexusPHPRoutes.DetailPath）。
func (r *NexusPHPRoutes) DetailURLPath(id string) (string, url.Values) {
	if r == nil || !strings.Contains(r.DetailPath, "{id}") {
		return "/details.php", url.Values{"id": {id}, "hit": {"1"}}
	}
	return strings.ReplaceAll(r.DetailPath, "{id}", url.PathEscape(id)), nil
}

// TorrentIDFromPath 按 DetailPath 从链接的路径里认出种子编号（"t-69265"、"/t-69265"、完整地址都认）；
// 没写 DetailPath、认不出时为空。
func (r *NexusPHPRoutes) TorrentIDFromPath(link string) string {
	if r == nil || !strings.Contains(r.DetailPath, "{id}") {
		return ""
	}
	u, err := url.Parse(strings.TrimSpace(link))
	if err != nil {
		return ""
	}
	prefix, suffix, _ := strings.Cut(strings.TrimPrefix(r.DetailPath, "/"), "{id}")
	rest, ok := strings.CutPrefix(strings.TrimPrefix(u.EscapedPath(), "/"), prefix)
	if !ok {
		return ""
	}
	id, ok := strings.CutSuffix(rest, suffix)
	if !ok || !numericID.MatchString(id) {
		return ""
	}
	return id
}

// UserInfoConfig defines how to fetch and parse user info
type UserInfoConfig struct {
	// PickLast specifies fields that should retain last known value
	PickLast []string `json:"pickLast,omitempty"`

	// RequestDelay between multi-step requests (milliseconds)
	RequestDelay int `json:"requestDelay,omitempty"`

	// Process defines multi-step user info fetching
	Process []UserInfoProcess `json:"process,omitempty"`

	// Selectors for parsing user info fields
	Selectors map[string]FieldSelector `json:"selectors,omitempty"`
}

// UserInfoProcess defines a single step in user info fetching
type UserInfoProcess struct {
	// RequestConfig for this step
	RequestConfig RequestConfig `json:"requestConfig"`

	// Assertion for parameter passing (e.g., {"id": "params.id"})
	Assertion map[string]string `json:"assertion,omitempty"`

	// Fields to extract in this step
	Fields []string `json:"fields"`
}

// RequestConfig for HTTP requests
type RequestConfig struct {
	// URL is the request path (e.g., "/index.php")
	URL string `json:"url"`
	// Method is the HTTP method (default: GET)
	Method string `json:"method,omitempty"`
	// Params are query parameters
	Params map[string]string `json:"params,omitempty"`
	// Data is the request body for POST requests
	Data map[string]any `json:"data,omitempty"`
	// ResponseType is "document" for HTML or "json" for JSON
	ResponseType string `json:"responseType,omitempty"`
	// Headers are additional HTTP headers
	Headers map[string]string `json:"headers,omitempty"`
}

// FieldSelector defines how to extract a field value
type FieldSelector struct {
	// Selector is CSS selector(s) for HTML or JSON path for API
	Selector []string `json:"selector,omitempty"`
	// Text is the default value if selector doesn't match
	Text string `json:"text,omitempty"`
	// Attr is the attribute to extract (for HTML elements)
	Attr string `json:"attr,omitempty"`
	// Filters to apply to extracted value
	Filters []Filter `json:"filters,omitempty"`
	// ElementProcess is a custom processing function name
	ElementProcess string `json:"elementProcess,omitempty"`
	// SwitchFilters for different selectors
	SwitchFilters map[string][]Filter `json:"switchFilters,omitempty"`
}

// Filter defines a value transformation
type Filter struct {
	// Name is the filter function name
	Name string `json:"name"`
	// Args are optional arguments
	Args []any `json:"args,omitempty"`
}

// DetailParserConfig defines how to parse torrent detail pages
// Used for RSS detail fetching to extract discount status, size, HR flag, etc.
type DetailParserConfig struct {
	TimeLayout       string                   `json:"timeLayout,omitempty"`
	DiscountMapping  map[string]DiscountLevel `json:"discountMapping,omitempty"`
	HRKeywords       []string                 `json:"hrKeywords,omitempty"`
	TitleSelector    string                   `json:"titleSelector,omitempty"`
	IDSelector       string                   `json:"idSelector,omitempty"`
	DiscountSelector string                   `json:"discountSelector,omitempty"`
	EndTimeSelector  string                   `json:"endTimeSelector,omitempty"`
	SizeSelector     string                   `json:"sizeSelector,omitempty"`
	SizeRegex        string                   `json:"sizeRegex,omitempty"`
	// IMDbRegex、DoubanRegex 在详情页 HTML 里找外部编号（第一个分组是编号，取第一处匹配）；为空时用默认的链接格式。
	IMDbRegex   string `json:"imdbRegex,omitempty"`
	DoubanRegex string `json:"doubanRegex,omitempty"`
}

// DefaultDetailParserConfig returns default config for standard NexusPHP sites
func DefaultDetailParserConfig() *DetailParserConfig {
	return &DetailParserConfig{
		TimeLayout: "2006-01-02 15:04:05",
		DiscountMapping: map[string]DiscountLevel{
			"free":          DiscountFree,
			"twoup":         Discount2xUp,
			"twoupfree":     Discount2xFree,
			"thirtypercent": DiscountPercent30,
			"halfdown":      DiscountPercent50,
			"twouphalfdown": Discount2x50,
			"pro_custom":    DiscountNone,
		},
		HRKeywords:       []string{"hitandrun", "hit_run.gif", "Hit and Run", "Hit & Run"},
		TitleSelector:    "input[name='torrent_name']",
		IDSelector:       "input[name='detail_torrent_id']",
		DiscountSelector: "h1 font",
		EndTimeSelector:  "h1 span[title]",
		SizeSelector:     "td.rowhead:contains('基本信息')",
		SizeRegex:        `大小：[^\d]*([\d.]+)\s*(GB|MB|KB|TB)`,
	}
}

// HRSeedTimeRule defines a size-tiered HR seed time requirement.
// When a torrent's size falls within [MinSizeGB, MaxSizeGB), the required seed time is SeedTimeH hours.
type HRSeedTimeRule struct {
	// MinSizeGB is the lower bound of the size range (inclusive), in GiB
	MinSizeGB float64 `json:"minSizeGB"`
	// MaxSizeGB is the upper bound of the size range (exclusive, 0 = unlimited), in GiB
	MaxSizeGB float64 `json:"maxSizeGB,omitempty"`
	// SeedTimeH is the required seed time in hours for this size tier
	SeedTimeH int `json:"seedTimeH"`
}

// CalcHRSeedTimeH calculates the required HR seed time (hours) for a torrent.
// Priority chain:
//  1. HRCalcSeedTime — custom function (site-specific logic, e.g., ratio-based, tier-based)
//  2. HRSeedTimeRules — built-in size-tiered rules
//  3. HRSeedTimeHours — flat site-wide fallback
//
// ResolveHRSeedTimeH 是一个种子的 H&R 做种要求（小时）：站点定义能算出来时按定义（固定值、按体积分档或自定义规则），
// 算不出时用站点设置里用户填的值 settingH（#727）；都没有时为 0，表示要求未知——刷流不收这类有 H&R 的种子、
// 自动删种保护它们。def 可以为 nil。
func ResolveHRSeedTimeH(def *SiteDefinition, sizeBytes int64, settingH int) int {
	if def != nil {
		if h := def.CalcHRSeedTimeH(sizeBytes); h > 0 {
			return h
		}
	}
	return max(settingH, 0)
}

// HasHRSeedTimeRule 报告站点定义里写了 H&R 做种时长（固定值、按体积分档或自定义规则）。
func (d *SiteDefinition) HasHRSeedTimeRule() bool {
	return d.HRCalcSeedTime != nil || len(d.HRSeedTimeRules) > 0 || d.HRSeedTimeHours > 0
}

func (d *SiteDefinition) CalcHRSeedTimeH(sizeBytes int64) int {
	if d.HRCalcSeedTime != nil {
		return d.HRCalcSeedTime(sizeBytes)
	}
	if len(d.HRSeedTimeRules) > 0 && sizeBytes > 0 {
		sizeGiB := float64(sizeBytes) / (1024 * 1024 * 1024)
		for _, rule := range d.HRSeedTimeRules {
			if sizeGiB >= rule.MinSizeGB && (rule.MaxSizeGB == 0 || sizeGiB < rule.MaxSizeGB) {
				return rule.SeedTimeH
			}
		}
	}
	return d.HRSeedTimeHours
}

// NewSizeTieredHRCalc creates an HRCalcSeedTime function from size-tiered rules.
// windowH is added to each tier's base seedtime (e.g., 168h for a 7-day grace window).
// This is a convenience factory for the common "seedtime by torrent size" pattern.
func NewSizeTieredHRCalc(rules []HRSeedTimeRule, windowH int) func(sizeBytes int64) int {
	return func(sizeBytes int64) int {
		if sizeBytes <= 0 {
			// Unknown size: return the maximum possible seedtime as safe fallback
			var maxH int
			for _, r := range rules {
				if r.SeedTimeH+windowH > maxH {
					maxH = r.SeedTimeH + windowH
				}
			}
			return maxH
		}
		sizeGiB := float64(sizeBytes) / (1024 * 1024 * 1024)
		for _, rule := range rules {
			if sizeGiB >= rule.MinSizeGB && (rule.MaxSizeGB == 0 || sizeGiB < rule.MaxSizeGB) {
				return rule.SeedTimeH + windowH
			}
		}
		// No rule matched: return max as fallback
		var maxH int
		for _, r := range rules {
			if r.SeedTimeH+windowH > maxH {
				maxH = r.SeedTimeH + windowH
			}
		}
		return maxH
	}
}
