//go:build !qa

package wecomaibot

// qaWSURL 在正式构建里恒为空：只连企业微信的官方地址。
func qaWSURL() string { return "" }
