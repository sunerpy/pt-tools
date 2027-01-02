package v2

import (
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/PuerkitoBio/goquery"
)

// NexusPHPParserConfig 解析器配置
type NexusPHPParserConfig struct {
	TimeLayout       string
	DiscountMapping  map[string]DiscountLevel
	HRKeywords       []string
	TitleSelector    string
	IDSelector       string
	DiscountSelector string
	EndTimeSelector  string
	SizeSelector     string
	SizeRegex        string
	IMDbRegex        string
	DoubanRegex      string
}

// 详情页里 IMDb 与豆瓣链接的默认格式（链接上或简介正文里，如「◎IMDb链接」「◎豆瓣链接」）
const (
	defaultIMDbRegex   = `imdb\.com/title/(tt\d{5,10})`
	defaultDoubanRegex = `movie\.douban\.com/subject/(\d{4,12})`
)

// DefaultNexusPHPParserConfig 返回默认配置，适用于大多数 NexusPHP 站点
func DefaultNexusPHPParserConfig() NexusPHPParserConfig {
	detailConfig := DefaultDetailParserConfig()
	return NexusPHPParserConfig{
		TimeLayout:       detailConfig.TimeLayout,
		DiscountMapping:  detailConfig.DiscountMapping,
		HRKeywords:       []string{"hitandrun", "hit_run.gif", "Hit and Run", "Hit & Run"},
		TitleSelector:    "input[name='torrent_name']",
		IDSelector:       "input[name='detail_torrent_id']",
		DiscountSelector: "h1 font",
		EndTimeSelector:  "h1 span[title]",
		SizeSelector:     "td.rowhead:contains('基本信息')",
		SizeRegex:        `大小：[^\d]*([\d.]+)\s*(GB|MB|KB|TB)`,
		IMDbRegex:        defaultIMDbRegex,
		DoubanRegex:      defaultDoubanRegex,
	}
}

type NexusPHPParserOption func(*NexusPHPParserConfig)

func WithTimeLayout(layout string) NexusPHPParserOption {
	return func(cfg *NexusPHPParserConfig) {
		cfg.TimeLayout = layout
	}
}

func WithDiscountMapping(mapping map[string]DiscountLevel) NexusPHPParserOption {
	return func(cfg *NexusPHPParserConfig) {
		cfg.DiscountMapping = mapping
	}
}

func WithHRKeywords(keywords []string) NexusPHPParserOption {
	return func(cfg *NexusPHPParserConfig) {
		cfg.HRKeywords = keywords
	}
}

// TorrentDetailInfo 解析后的种子详情
type TorrentDetailInfo struct {
	TorrentID       string
	Title           string
	SizeMB          float64
	DiscountLevel   DiscountLevel
	PromotionRatios *PromotionRatios
	DiscountEnd     time.Time
	// DiscountErr 是读取优惠时遇到的问题：有优惠、结束时间元素也在，但值无法解析（只写字段名与错误类型）
	DiscountErr string
	HasHR       bool
	IMDbID      string
	DoubanID    string
}

// NexusPHPDetailParser 接口定义
type NexusPHPDetailParser interface {
	ParseTitleAndID(doc *goquery.Selection) (title, torrentID string)
	ParseDiscount(doc *goquery.Selection) (DiscountLevel, time.Time)
	ParseHR(doc *goquery.Selection) bool
	ParseSizeMB(doc *goquery.Selection) float64
	ParseAll(doc *goquery.Selection) *TorrentDetailInfo
}

// NexusPHPParser 通用 NexusPHP 详情页解析器
type NexusPHPParser struct {
	ratioDiscount   bool
	strictPromotion bool
	config          NexusPHPParserConfig
	sizeRegex       *regexp.Regexp
	imdbRegex       *regexp.Regexp
	doubanRegex     *regexp.Regexp
}

// NewNexusPHPParser 创建通用解析器
func NewNexusPHPParser(options ...NexusPHPParserOption) *NexusPHPParser {
	config := DefaultNexusPHPParserConfig()
	for _, opt := range options {
		opt(&config)
	}
	return newNexusPHPParser(config)
}

func newNexusPHPParser(config NexusPHPParserConfig) *NexusPHPParser {
	return &NexusPHPParser{
		config:      config,
		sizeRegex:   regexp.MustCompile(config.SizeRegex),
		imdbRegex:   regexp.MustCompile(config.IMDbRegex),
		doubanRegex: regexp.MustCompile(config.DoubanRegex),
	}
}

// NewNexusPHPParserFromDefinition creates a parser from SiteDefinition
// Falls back to default config if def or def.DetailParser is nil
func NewNexusPHPParserFromDefinition(def *SiteDefinition) *NexusPHPParser {
	if def == nil || def.DetailParser == nil {
		return NewNexusPHPParser()
	}

	dp := def.DetailParser
	config := DefaultNexusPHPParserConfig()

	if dp.TimeLayout != "" {
		config.TimeLayout = dp.TimeLayout
	}
	if dp.DiscountMapping != nil {
		config.DiscountMapping = dp.DiscountMapping
	}
	if len(dp.HRKeywords) > 0 {
		config.HRKeywords = dp.HRKeywords
	}
	if dp.TitleSelector != "" {
		config.TitleSelector = dp.TitleSelector
	}
	if dp.IDSelector != "" {
		config.IDSelector = dp.IDSelector
	}
	if dp.DiscountSelector != "" {
		config.DiscountSelector = dp.DiscountSelector
	}
	if dp.EndTimeSelector != "" {
		config.EndTimeSelector = dp.EndTimeSelector
	}
	if dp.SizeSelector != "" {
		config.SizeSelector = dp.SizeSelector
	}
	if dp.SizeRegex != "" {
		config.SizeRegex = dp.SizeRegex
	}
	if dp.IMDbRegex != "" {
		config.IMDbRegex = dp.IMDbRegex
	}
	if dp.DoubanRegex != "" {
		config.DoubanRegex = dp.DoubanRegex
	}

	p := newNexusPHPParser(config)
	p.strictPromotion = def.Selectors != nil && def.Selectors.StrictPromotion
	p.ratioDiscount = def.Selectors != nil && def.Selectors.RatioDiscount
	return p
}

func (p *NexusPHPParser) ParseTitleAndID(doc *goquery.Selection) (title, torrentID string) {
	title = valueOrText(doc.Find(p.config.TitleSelector), p.config.DiscountMapping)
	torrentID = valueOrText(doc.Find(p.config.IDSelector), nil)
	return title, torrentID
}

func valueOrText(s *goquery.Selection, discountMapping map[string]DiscountLevel) string {
	if value, exists := s.Attr("value"); exists {
		return value
	}

	text := strings.TrimSpace(s.Text())
	if discountMapping == nil {
		return text
	}

	return stripTrailingPromotion(text, discountMapping)
}

// promotionTimeLeftPattern 匹配促销标记后面的剩余时间。上游 NexusPHP 详情页 h1 写成「标题&nbsp;&nbsp;&nbsp;[免费] 剩余时间：1天17时」
// （functions.php 的 get_torrent_promotion_append，text_will_end_in：简体「剩余时间：」、繁体「剩餘時間：」、英文「 will end in 」）；
// 有的站点写「优惠剩余时间」。
var promotionTimeLeftPattern = regexp.MustCompile(`^(?:优惠|優惠)?(?:剩余时间|剩餘時間)|^(?i:will end in)`)

// stripTrailingPromotion 去掉标题文字末尾的促销标记「[免费]」，限时促销时连同后面的剩余时间一起去掉。
func stripTrailingPromotion(text string, discountMapping map[string]DiscountLevel) string {
	runes := []rune(text)
	for start := 0; start < len(runes); {
		if !unicode.IsSpace(runes[start]) {
			start++
			continue
		}

		end := start
		for end < len(runes) && unicode.IsSpace(runes[end]) {
			end++
		}
		suffix := strings.TrimSpace(string(runes[end:]))
		if label, rest, ok := strings.Cut(suffix, "]"); ok && strings.HasPrefix(label, "[") &&
			isKnownPromotionLabel(label[1:], discountMapping) {
			rest = strings.TrimSpace(rest)
			if rest == "" || promotionTimeLeftPattern.MatchString(rest) {
				return strings.TrimSpace(string(runes[:start]))
			}
		}
		start = end
	}

	return text
}

func isKnownPromotionLabel(label string, discountMapping map[string]DiscountLevel) bool {
	normalized := normalizePromotionLabel(label)
	for key, level := range discountMapping {
		if level == DiscountNone {
			continue
		}
		if normalized == normalizePromotionLabel(key) {
			return true
		}
		for _, alias := range renderedPromotionAliases(level) {
			if normalized == normalizePromotionLabel(alias) {
				return true
			}
		}
	}
	return false
}

func normalizePromotionLabel(label string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsSpace(r) {
			return -1
		}
		return unicode.ToLower(r)
	}, label)
}

// renderedPromotionAliases maps configured discount semantics to their common visible labels.
// CSS class names remain sourced from DiscountMapping; these aliases cover rendered human text.
func renderedPromotionAliases(level DiscountLevel) []string {
	switch level {
	case DiscountFree:
		return []string{"免费", "free"}
	case Discount2xUp:
		return []string{"2x", "2xup"}
	case Discount2xFree:
		return []string{"2x免费", "2xfree"}
	case DiscountPercent50:
		return []string{"50%"}
	case DiscountPercent30:
		return []string{"30%"}
	case Discount2x50:
		return []string{"2x50%", "2x50"}
	default:
		return nil
	}
}

func (p *NexusPHPParser) ParseDiscount(doc *goquery.Selection) (DiscountLevel, time.Time) {
	discount, _, endTime, _ := p.parseDiscount(doc)
	return discount, endTime
}

// parseDiscount 返回优惠级别、结束时间与读取问题。有优惠、结束时间元素的 title 非空却无法解析时，
// 结束时间留空并返回诊断说明——不能悄悄当成「没有结束时间」。没有优惠时结束时间无关，不记问题。
func (p *NexusPHPParser) parseDiscount(doc *goquery.Selection) (DiscountLevel, *PromotionRatios, time.Time, string) {
	var ratios *PromotionRatios
	discount := DiscountNone
	doc.Find(p.config.DiscountSelector).EachWithBreak(func(_ int, el *goquery.Selection) bool {
		if p.ratioDiscount && el.Is("img.pro_custom") {
			ratios = parseRatioDiscount(el)
			discount = ratios.level()
			return false
		}
		class, exists := el.Attr("class")
		if exists {
			// Handle multiple classes and whitespace: class="free highlight" or class="free "
			for _, cls := range strings.Fields(class) {
				if level, ok := p.config.DiscountMapping[cls]; ok {
					discount = level
					return false
				}
			}
		}
		return true
	})

	if p.strictPromotion {
		icons := doc.Find(p.config.DiscountSelector)
		if icons.Length() > 1 || discount == DiscountUnknown || (icons.Length() > 0 && discount == DiscountNone && ratios == nil) {
			return DiscountUnknown, nil, time.Time{}, "unverified promotion"
		}
	}
	value := strings.TrimSpace(doc.Find(p.config.EndTimeSelector).First().AttrOr("title", ""))
	if value == "" {
		return discount, ratios, time.Time{}, ""
	}
	endTime, err := ParseTimeInCST(p.config.TimeLayout, value)
	if err != nil {
		if p.strictPromotion {
			return DiscountUnknown, nil, time.Time{}, DiscountTimeParseNote("discountEndTime")
		}
		if discount == DiscountNone {
			return discount, ratios, time.Time{}, ""
		}
		return discount, ratios, time.Time{}, DiscountTimeParseNote("discountEndTime")
	}
	return discount, ratios, endTime, ""
}

func (p *NexusPHPParser) ParseHR(doc *goquery.Selection) bool {
	html, _ := doc.Html()
	for _, keyword := range p.config.HRKeywords {
		if strings.Contains(html, keyword) {
			return true
		}
	}
	return false
}

func (p *NexusPHPParser) ParseSizeMB(doc *goquery.Selection) float64 {
	var sizeMB float64
	doc.Find(p.config.SizeSelector).Each(func(_ int, s *goquery.Selection) {
		text := s.Next().Text()
		matches := p.sizeRegex.FindStringSubmatch(text)
		if len(matches) < 3 {
			return
		}
		size, err := strconv.ParseFloat(matches[1], 64)
		if err != nil {
			return
		}
		switch strings.ToUpper(matches[2]) {
		case "TB", "TIB":
			size *= 1024 * 1024
		case "GB", "GIB":
			size *= 1024
		case "KB", "KIB":
			size /= 1024
		}
		sizeMB = size
	})
	return sizeMB
}

// ParseExternalIDs 在详情页 HTML 里找 IMDb 与豆瓣编号（各取第一处匹配），并规整成 tt… 与数字编号。
func (p *NexusPHPParser) ParseExternalIDs(doc *goquery.Selection) (imdbID, doubanID string) {
	html, err := doc.Html()
	if err != nil {
		return "", ""
	}
	if m := p.imdbRegex.FindStringSubmatch(html); len(m) > 1 {
		imdbID = NormalizeIMDbID(m[1])
	}
	if m := p.doubanRegex.FindStringSubmatch(html); len(m) > 1 {
		doubanID = NormalizeDoubanID(m[1])
	}
	return imdbID, doubanID
}

func (p *NexusPHPParser) ParseAll(doc *goquery.Selection) *TorrentDetailInfo {
	title, torrentID := p.ParseTitleAndID(doc)
	discount, ratios, endTime, discountErr := p.parseDiscount(doc)
	imdbID, doubanID := p.ParseExternalIDs(doc)
	return &TorrentDetailInfo{
		TorrentID:       torrentID,
		Title:           title,
		SizeMB:          p.ParseSizeMB(doc),
		DiscountLevel:   discount,
		PromotionRatios: ratios,
		DiscountEnd:     endTime,
		DiscountErr:     discountErr,
		HasHR:           p.ParseHR(doc),
		IMDbID:          imdbID,
		DoubanID:        doubanID,
	}
}

// 兼容旧代码的别名
var (
	NewHDSkyParser        = NewNexusPHPParser
	NewSpringSundayParser = NewNexusPHPParser
)

// 兼容旧代码的类型别名
type (
	HDSkyParser        = NexusPHPParser
	SpringSundayParser = NexusPHPParser
)

// 兼容旧选项函数
func WithParserTimeLayout(layout string) NexusPHPParserOption {
	return WithTimeLayout(layout)
}

var ratioLabel = regexp.MustCompile(`^[0-9]+[.][0-9]{2}X$`)

func parseRatioDiscount(icon *goquery.Selection) *PromotionRatios {
	up := icon.Next()
	down := up.Next().Next()
	if !up.Is("img.arrowup") || !up.Next().Is("b") || !down.Is("img.arrowdown") || !down.Next().Is("b") {
		return nil
	}
	u, d := strings.TrimSpace(up.Next().Text()), strings.TrimSpace(down.Next().Text())
	if !ratioLabel.MatchString(u) || !ratioLabel.MatchString(d) {
		return nil
	}
	upload, eu := strconv.ParseFloat(strings.TrimSuffix(u, "X"), 64)
	download, ed := strconv.ParseFloat(strings.TrimSuffix(d, "X"), 64)
	if eu != nil || ed != nil {
		return nil
	}
	return &PromotionRatios{Upload: upload, Download: download}
}

// Keep the existing discount categories for filtering and older clients.
func (r *PromotionRatios) level() DiscountLevel {
	if r == nil {
		return DiscountUnknown
	}
	switch r.Download {
	case 0:
		if r.Upload == 2 {
			return Discount2xFree
		}
		return DiscountFree
	case 0.30:
		return DiscountPercent30
	case 0.50:
		if r.Upload == 2 {
			return Discount2x50
		}
		return DiscountPercent50
	case 0.70:
		return DiscountPercent70
	case 1:
		if r.Upload == 2 {
			return Discount2xUp
		}
	}
	return DiscountNone
}
