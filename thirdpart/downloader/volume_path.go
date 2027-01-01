package downloader

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

// ValidVolumePath 检查下载器上的绝对路径，不随 pt-tools 所在系统改变。
// 路径直接用于卷分组和下载器的保存目录，不接受会改变目录层级的缩写或重复分隔符。
func ValidVolumePath(path string) bool {
	if path == "" || !utf8.ValidString(path) || strings.TrimSpace(path) != path || strings.IndexFunc(path, unicode.IsControl) >= 0 {
		return false
	}
	unc := strings.HasPrefix(path, `\\`)
	drive := len(path) >= 3 && 'a' <= path[0]|0x20 && path[0]|0x20 <= 'z' && path[1] == ':' && (path[2] == '/' || path[2] == '\\')
	switch {
	case unc:
		path = path[2:]
	case drive:
		path = path[3:]
	case strings.HasPrefix(path, "/") && !strings.Contains(path, `\`):
		path = path[1:]
	default:
		return false
	}
	if path == "" {
		return !unc
	}
	if drive || unc {
		path = strings.ReplaceAll(path, `\`, "/")
	}
	parts := strings.Split(strings.TrimSuffix(path, "/"), "/")
	if unc && len(parts) < 2 {
		return false
	}
	for _, part := range parts {
		if part == "" || part == "." || part == ".." {
			return false
		}
		if (drive || unc) && (strings.ContainsAny(part, `<>:"|?*`) || strings.HasSuffix(part, ".") || strings.HasSuffix(part, " ")) {
			return false
		}
	}
	return true
}
