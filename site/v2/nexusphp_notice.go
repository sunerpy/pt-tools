package v2

import (
	"regexp"
	"strings"
	"time"

	"github.com/PuerkitoBio/goquery"
)

const noticeTimestamp = `([0-9]{4}-[0-9]{2}-[0-9]{2} [0-9]{2}:[0-9]{2}:[0-9]{2})`

var (
	ourBitsNotice   = regexp.MustCompile(`^全局优惠生效中\s*优惠类型：\s*免费\s*开始时间：\s*` + noticeTimestamp + `\s*结束时间：\s*` + noticeTimestamp + `$`)
	audiencesNotice = regexp.MustCompile(`^全局优惠生效：官组FREE\s*优惠开始：\s*` + noticeTimestamp + `\s*\(GMT\+08:00\)\s*优惠截止：\s*` + noticeTimestamp + `\s*\(GMT\+08:00\)$`)
)

// A site-wide notice is display context, not proof of a torrent's free period.
func listCampaignEnd(doc *goquery.Document, site string, now time.Time) int64 {
	var selector string
	var pattern *regexp.Regexp
	switch site {
	case "ourbits":
		selector, pattern = "td#outer > table > tbody > tr > td > b > a > span > center", ourBitsNotice
	case "audiences":
		selector, pattern = "td#outer > div > b", audiencesNotice
	default:
		return 0
	}
	headers := doc.Find(selector).FilterFunction(func(_ int, s *goquery.Selection) bool {
		return strings.HasPrefix(strings.TrimSpace(s.Text()), "全局优惠")
	})
	if headers.Length() != 1 {
		return 0
	}
	matches := pattern.FindStringSubmatch(strings.TrimSpace(headers.Parent().Text()))
	if matches == nil {
		return 0
	}
	start, err := ParseTimeInCST(time.DateTime, matches[1])
	if err != nil || now.Before(start) {
		return 0
	}
	end, err := ParseTimeInCST(time.DateTime, matches[2])
	if err != nil || !now.Before(end) {
		return 0
	}
	return end.Unix()
}

func matchesListCampaign(site string, row, icons *goquery.Selection) bool {
	// The site selector may omit unknown icons or match several classes on one image.
	if icons.Length() != 1 || !icons.Is("table.torrentname img.pro_free") || ambiguousPromotionIcons(row, icons) {
		return false
	}
	if site == "audiences" && row.Find(`table.torrentname .tags.tgf[title^="官方"]`).Length() == 0 {
		return false
	}
	return true
}
