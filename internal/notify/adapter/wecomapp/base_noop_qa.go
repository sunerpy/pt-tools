//go:build !qa

package wecomapp

// qaBaseURL 在正式构建里恒为空：只连企业微信的官方地址。
func qaBaseURL() string { return "" }
