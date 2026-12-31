package utils

import (
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// CheckDirectory 检查目录是否存在且为空
// 返回值：
// - exists: 目录是否存在
// - empty: 目录是否为空（如果存在）
// - err: 错误信息（如果存在）
func CheckDirectory(path string) (exists, empty bool, err error) {
	// 判断目录是否存在
	info, err := os.Stat(path)
	if os.IsNotExist(err) {
		return false, false, nil // 目录不存在
	}
	if err != nil {
		return false, false, err // 其他错误
	}
	if !info.IsDir() {
		return false, false, fmt.Errorf("路径不是目录: %s", path)
	}
	// 判断目录是否为空
	files, err := os.ReadDir(path)
	if err != nil {
		return true, false, err // 存在但读取目录失败
	}
	return true, len(files) == 0, nil // 返回是否存在以及是否为空
}

func DirectoryExists(path string) (bool, error) {
	info, err := os.Stat(path)
	if os.IsNotExist(err) {
		return false, nil // 目录不存在
	}
	if err != nil {
		return false, err // 其他错误
	}
	return info.IsDir(), nil // 检查是否为目录
}

func IsDirectoryEmpty(path string) (bool, error) {
	files, err := os.ReadDir(path)
	if err != nil {
		return false, err // 读取目录失败
	}
	return len(files) == 0, nil // 如果文件数为0，则目录为空
}

func ResolveDownloadBase(home, work, dir string) (string, error) {
	d := strings.TrimSpace(dir)
	if d == "" {
		return "", fmt.Errorf("下载目录不能为空")
	}
	var base string
	if filepath.IsAbs(d) {
		base = d
	} else {
		base = filepath.Join(home, work, d)
	}
	if _, err := os.Stat(base); os.IsNotExist(err) {
		if err = os.MkdirAll(base, 0o755); err != nil {
			return "", err
		}
	} else if err != nil {
		return "", err
	}
	return base, nil
}

func SubPathFromTag(tag string) string {
	return strings.TrimSpace(tag)
}

// sensitiveParams 定义需要脱敏的 URL 查询参数名（小写匹配）
var sensitiveParams = map[string]bool{
	"passkey":      true,
	"sign":         true,
	"apikey":       true,
	"api_key":      true,
	"token":        true,
	"secret":       true,
	"key":          true,
	"authkey":      true,
	"auth":         true,
	"password":     true,
	"pwd":          true,
	"rsskey":       true,
	"torrent_pass": true,
	"credential":   true,
	// playload 是 M-Team 签名下载地址跳转到的下载节点地址里加密的下载凭证（拼法照原样）
	"playload": true,
	// cuhash 是 HDCiTY 下载地址（/download?id=&cuhash=）里按用户签的下载凭证
	"cuhash": true,
}

// secretPathSegment 是把 passkey 写在路径里的那一段（TTG 的 /dl/{id}/{passkey}、Unit3D 一类）：16 位以上的字母数字。
var secretPathSegment = regexp.MustCompile(`^[A-Za-z0-9]{16,}$`)

// SanitizeURL 对 URL 中的敏感查询参数与路径里像密钥的长段进行脱敏处理
// 返回脱敏后的 URL 字符串，敏感参数值与路径里 16 位以上的字母数字段会被替换为 "***"
// 如果解析失败，返回 "<invalid-url>"
func SanitizeURL(rawURL string) string {
	parsed, err := url.Parse(rawURL)
	if err != nil {
		return "<invalid-url>"
	}

	modified := redactSecretPath(parsed)

	query := parsed.Query()
	queryModified := false
	for key := range query {
		if sensitiveParams[strings.ToLower(key)] {
			query.Set(key, "***")
			queryModified = true
		}
	}
	if queryModified {
		parsed.RawQuery = query.Encode()
	}

	if !modified && !queryModified {
		return rawURL
	}
	return parsed.String()
}

// redactSecretPath 把路径里像密钥的段换成 ***（写进 RawPath，输出时不转义成 %2A）；有改动时返回 true。
func redactSecretPath(u *url.URL) bool {
	segs := strings.Split(u.EscapedPath(), "/")
	changed := false
	for i, seg := range segs {
		if secretPathSegment.MatchString(seg) {
			segs[i] = "***"
			changed = true
		}
	}
	if !changed {
		return false
	}
	raw := strings.Join(segs, "/")
	path, err := url.PathUnescape(raw)
	if err != nil {
		return false
	}
	u.Path, u.RawPath = path, raw
	return true
}

// RedactURLError 把错误链里 *url.Error 的地址换成脱敏后的地址，返回原错误。
// net/http 的传输错误会把完整请求地址（RSS、种子下载地址常带 passkey）写进错误文本。
// 要在包装之前调用：fmt.Errorf 包装时就把错误文本定下了。
func RedactURLError(err error) error {
	var uerr *url.Error
	if errors.As(err, &uerr) && uerr.URL != "" {
		uerr.URL = SanitizeURL(uerr.URL)
	}
	return err
}
