package freewatch

import (
	"regexp"
	"strings"
	"unicode"
)

// maxWorkKey 是作品键最长几个字节。
const maxWorkKey = 255

// compileWorkKey 编译搜索订阅的作品键正则（前面加 (?i)，不分大小写）；空串返回 nil。
func compileWorkKey(pattern string) (*regexp.Regexp, error) {
	if strings.TrimSpace(pattern) == "" {
		return nil, nil
	}
	return regexp.Compile("(?i)" + pattern)
}

// workKey 是按作品键正则从标题（标题没对上时看副标题）取出的作品键（#935 P3）：有名为 key 的捕获组时取它；
// 没有时把所有捕获组连起来；没有组时取整个匹配。结果只留字母与数字、转成大写、最长 255 字节：
// ABC-123、abc123、ABC_123 都是 ABC123。都没对上时为空，这个种子不参与按作品去重。
func workKey(re *regexp.Regexp, title, subtitle string) string {
	if re == nil {
		return ""
	}
	for _, text := range []string{title, subtitle} {
		if k := normalizeWorkKey(extractWorkKey(re, text)); k != "" {
			return k
		}
	}
	return ""
}

func extractWorkKey(re *regexp.Regexp, text string) string {
	m := re.FindStringSubmatch(text)
	if m == nil {
		return ""
	}
	if i := re.SubexpIndex("key"); i > 0 {
		return m[i]
	}
	if len(m) > 1 {
		return strings.Join(m[1:], "")
	}
	return m[0]
}

func normalizeWorkKey(s string) string {
	var b strings.Builder
	for _, r := range s {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			r = unicode.ToUpper(r)
			if b.Len()+len(string(r)) > maxWorkKey {
				break
			}
			b.WriteRune(r)
		}
	}
	return b.String()
}
