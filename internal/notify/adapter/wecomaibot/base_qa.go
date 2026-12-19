//go:build qa

package wecomaibot

import "os"

// qaWSURL 只在 qa 构建里生效：把长连接改连到本地的假企业微信（PT_TOOLS_QA_WECOM_AIBOT_WS_URL，
// 例如 ws://127.0.0.1:18433）。正式构建里没有这个开关。
func qaWSURL() string { return os.Getenv("PT_TOOLS_QA_WECOM_AIBOT_WS_URL") }
