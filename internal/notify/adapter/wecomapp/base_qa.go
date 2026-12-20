//go:build qa

package wecomapp

import "os"

// qaBaseURL 只在 qa 构建里生效：把服务端 API 的地址改连到本地的假企业微信（PT_TOOLS_QA_WECOM_BASE_URL，
// 例如 http://127.0.0.1:18432）。正式构建里没有这个开关。
func qaBaseURL() string { return os.Getenv("PT_TOOLS_QA_WECOM_BASE_URL") }
