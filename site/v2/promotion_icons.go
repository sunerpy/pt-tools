package v2

import (
	"strings"

	"github.com/PuerkitoBio/goquery"
)

// A missing badge is ordinary. A new or conflicting promotion class is not.
func ambiguousPromotionIcons(row, selected *goquery.Selection) bool {
	icons := row.Find("img[class*='pro_']")
	count := 0
	icons.Each(func(_ int, icon *goquery.Selection) {
		for _, class := range strings.Fields(icon.AttrOr("class", "")) {
			if strings.HasPrefix(class, "pro_") {
				count++
			}
		}
	})
	return count > 1 || (count == 1 && selected.Length() != 1)
}
