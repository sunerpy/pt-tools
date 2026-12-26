package notify

import (
	"context"

	"github.com/sunerpy/pt-tools/models"
)

/*
 * 连通态取值。
 *
 * 为什么不能直接拿 Healthy() 当「已连接」：这四个适配器里 Healthy() 的含义都只是
 * **构造/启动成功**，不是对端真的接上了 ——
 *   · QQ：监听端口一绑上就 healthy=true，而 NapCat 还没握手时发送会明确失败
 *     （「QQ 通道未连接 (NapCat 尚未握手)」）；适配器自己的测试注释也写了这一点；
 *   · Telegram：bot 造出来就 healthy=true，没做任何网络确认；
 *   · Webhook：只判 config != nil；
 *   · WeCom：恒为 true（它只是个出站 URL，没有长连接可言）。
 * 所以把 Healthy() 映射成「已连接」会在界面上说一件不存在的事。
 */
const (
	// LinkConnected 表示对端确实接上了（只有能判断这件事的适配器才会返回它）。
	LinkConnected = "connected"
	// LinkWaiting 表示实例在跑、但对端还没接上（QQ 绑好端口等 NapCat 握手就是这个态）。
	LinkWaiting = "waiting"
)

// LinkStater 由**能判断对端是否真的接上**的适配器实现，是可选能力。
// 不实现它的适配器，上层只会说「运行中」，不会说「已连接」。
type LinkStater interface {
	LinkState() string
}

// CallbackRevoker 由提供入站回调的适配器实现。撤销后同一实例不能重新登记，
// 包括热重载期间更新配置时，已初始化却还未调用 OnInbound 的实例。
type CallbackRevoker interface {
	RevokeCallback()
}

// ConfigChecker 由能在不做任何 I/O 的前提下检查配置的适配器实现，是可选能力：
// 保存配置前调用，配置有误时直接拒绝保存，不等热重载时才失败。ConfigJSON 是明文。
type ConfigChecker interface {
	CheckConfig(conf *models.NotificationConf) error
}

// ConfigPreparer 由保存前要补全配置的适配器实现，是可选能力：在 ConfigChecker 之前调用，返回要保存的明文配置。
// prev 是库里原有的明文配置（新建时为空），next 是这次要保存的（已经与原有配置合并）。
// 例如企业微信自建应用打开「接收消息」时由它生成回调地址的随机段，请求里带来的不认。
type ConfigPreparer interface {
	PrepareConfig(prev, next []byte) ([]byte, error)
}

type Channel interface {
	Type() string
	Init(ctx context.Context, conf *models.NotificationConf) error
	SupportsInbound() bool
	Send(ctx context.Context, n Notification) error
	OnInbound(handler InboundHandler)
	Close(ctx context.Context) error
	Healthy() bool
}
